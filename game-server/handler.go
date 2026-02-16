package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"log"
	"math"
	"net"
	"sync"
	"time"

	"godswar-common/gwproto"
	"godswar-game/store"
)

// GameHandler executes the minimal login/world bootstrap flow.
type GameHandler struct {
	conn       net.Conn
	recvCipher *Cipher
	sendCipher *Cipher
	reader     *PacketReader
	store      store.Store
	script     *StartupScript
	opts       HandlerOptions
	state      *connectionState
}

// HandlerOptions controls startup replay behavior for debugging.
type HandlerOptions struct {
	PreLimit         int
	PostLimit        int
	SendDelay        time.Duration
	NoCharFaction    byte
	DumpPayloadBytes int
	IdleTimeout      time.Duration
}

type connectionPhase uint8

const (
	phaseInit connectionPhase = iota
	phaseLogin
	phaseCharacterPath
	phaseWorldBootstrap
	phaseWorldLoop
)

func (p connectionPhase) String() string {
	switch p {
	case phaseInit:
		return "init"
	case phaseLogin:
		return "login"
	case phaseCharacterPath:
		return "character_path"
	case phaseWorldBootstrap:
		return "world_bootstrap"
	case phaseWorldLoop:
		return "world_loop"
	default:
		return "unknown"
	}
}

type connectionState struct {
	Phase                 connectionPhase
	ConnectedAt           time.Time
	AccountID             int64
	AccountUsername       string
	SessionToken          string
	SelectedCharacterID   int64
	SelectedCharacterName string
	LastHeartbeat         time.Time
	LastMovement          time.Time
}

func newConnectionState() *connectionState {
	return &connectionState{
		Phase:       phaseInit,
		ConnectedAt: time.Now(),
	}
}

func (h *GameHandler) characterDomain() *characterDomain {
	return &characterDomain{handler: h}
}

func (h *GameHandler) worldDomain() *worldDomain {
	return &worldDomain{handler: h}
}

func (h *GameHandler) combatDomain() *combatDomain {
	return &combatDomain{handler: h}
}

func (h *GameHandler) questDomain() *questDomain {
	return &questDomain{handler: h}
}

func (h *GameHandler) inventoryDomain() *inventoryDomain {
	return &inventoryDomain{handler: h}
}

func (h *GameHandler) transition(to connectionPhase) error {
	from := h.state.Phase
	allowed := false
	switch from {
	case phaseInit:
		allowed = to == phaseLogin
	case phaseLogin:
		allowed = to == phaseCharacterPath
	case phaseCharacterPath:
		allowed = to == phaseWorldBootstrap
	case phaseWorldBootstrap:
		allowed = to == phaseWorldLoop
	case phaseWorldLoop:
		allowed = to == phaseWorldLoop
	}
	if !allowed {
		return fmt.Errorf("invalid phase transition: %s -> %s", from, to)
	}
	h.state.Phase = to
	return nil
}

const (
	noCharTickInterval         = 3300 * time.Millisecond
	noCharPollStep             = 500 * time.Millisecond
	noCharBootstrapInitialWait = 120 * time.Millisecond
	noCharBootstrapTextWait    = 120 * time.Millisecond
)

func (h *GameHandler) Handle() error {
	h.state = newConnectionState()
	if h.opts.IdleTimeout <= 0 {
		h.opts.IdleTimeout = 5 * time.Minute
	}

	if err := h.transition(phaseLogin); err != nil {
		return err
	}
	loginRes, err := h.runLoginPhase()
	if err != nil {
		return err
	}

	if err := h.transition(phaseCharacterPath); err != nil {
		return err
	}
	charRes, err := h.runCharacterPhase(loginRes)
	if err != nil {
		return err
	}

	if err := h.transition(phaseWorldBootstrap); err != nil {
		return err
	}
	if err := h.runWorldBootstrapPhase(loginRes, charRes); err != nil {
		return err
	}

	if err := h.transition(phaseWorldLoop); err != nil {
		return err
	}
	return h.mainLoop(charRes.selectedChar)
}

type loginPhaseResult struct {
	session           *store.Session
	username          string
	token             string
	noCharActive      bool
	accountLatestChar *store.Character
}

type characterPhaseResult struct {
	selectedName string
	selectedChar *store.Character
}

func (h *GameHandler) runLoginPhase() (*loginPhaseResult, error) {
	h.conn.SetReadDeadline(time.Now().Add(30 * time.Second))

	loginPkt, err := h.recvPacket()
	if err != nil {
		return nil, fmt.Errorf("recv initial packet: %w", err)
	}
	if loginPkt.MsgType != MsgAuthGameLogin {
		return nil, fmt.Errorf("expected 0x%04X in login phase, got 0x%04X", MsgAuthGameLogin, loginPkt.MsgType)
	}

	username, token, tail, err := parseGameAuthPayload(loginPkt.Payload)
	if err != nil {
		return nil, fmt.Errorf("parse 0x2710 payload: %w", err)
	}

	ctx := context.Background()
	session, ok, err := h.store.ConsumeSession(ctx, token, username)
	if err != nil {
		return nil, fmt.Errorf("validate session token: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("invalid/expired/consumed token for username=%q", username)
	}

	h.state.AccountID = session.AccountID
	h.state.AccountUsername = username
	h.state.SessionToken = token
	log.Printf("[GAME] 0x2710 accepted user=%q token=%q tail=0x%02X account_id=%d", username, token, tail, session.AccountID)

	latestChar, latestErr := h.store.GetLatestCharacterByAccount(ctx, session.AccountID)
	if latestErr != nil {
		return nil, fmt.Errorf("probe existing characters account_id=%d: %w", session.AccountID, latestErr)
	}

	noCharActive := latestChar == nil
	if noCharActive {
		log.Printf("[GAME] account_id=%d has no characters; entering create-role discovery flow", session.AccountID)
	} else {
		log.Printf("[GAME] account_id=%d has character name=%q; entering normal character flow",
			session.AccountID, latestChar.Name)
	}

	prePackets := h.script.PreToken
	if noCharActive {
		var replaced bool
		prePackets, replaced = h.patchPreScriptForNoChar()
		if replaced {
			log.Printf("[GAME] patched pre-0x2716 AUTH_PLAYER_INFO for no-character flow (faction=%d)", h.opts.NoCharFaction)
		} else {
			log.Printf("[GAME] pre-0x2716 capture had no AUTH_PLAYER_INFO; appended synthetic no-character packet")
		}
	} else if latestChar != nil {
		var replaced bool
		prePackets, replaced = h.patchPreScriptForCharacter(latestChar)
		if replaced {
			log.Printf("[GAME] patched pre-0x2716 AUTH_PLAYER_INFO name from DB character name=%q", latestChar.Name)
		}
	}

	if err := h.sendScript("pre-0x2716", prePackets, h.opts.PreLimit); err != nil {
		return nil, fmt.Errorf("send pre-0x2716 script: %w", err)
	}

	return &loginPhaseResult{
		session:           session,
		username:          username,
		token:             token,
		noCharActive:      noCharActive,
		accountLatestChar: latestChar,
	}, nil
}

func (h *GameHandler) runCharacterPhase(loginRes *loginPhaseResult) (*characterPhaseResult, error) {
	return h.characterDomain().runCharacterPhase(loginRes)
}

func (h *GameHandler) runWorldBootstrapPhase(loginRes *loginPhaseResult, charRes *characterPhaseResult) error {
	return h.characterDomain().runWorldBootstrapPhase(loginRes, charRes)
}

func (h *GameHandler) mainLoop(activeChar *store.Character) error {
	return h.worldDomain().mainLoop(activeChar)
}

func (h *GameHandler) handleWorldLoopPacket(activeChar *store.Character, pkt *Packet) error {
	return h.worldDomain().handleWorldLoopPacket(activeChar, pkt)
}

func (h *GameHandler) emitCoreStateUpdates(activeChar *store.Character) error {
	return h.worldDomain().emitCoreStateUpdates(activeChar)
}

func (h *GameHandler) handleMoveUpdate(activeChar *store.Character, payload []byte) error {
	return h.worldDomain().handleMoveUpdate(activeChar, payload)
}

func (h *GameHandler) handleCombatUpdate(activeChar *store.Character, payload []byte) error {
	return h.combatDomain().handleCombatUpdate(activeChar, payload)
}

func (h *GameHandler) handleSkillUpgrade(activeChar *store.Character, payload []byte) error {
	return h.combatDomain().handleSkillUpgrade(activeChar, payload)
}

func (h *GameHandler) handleQuestNPC(activeChar *store.Character, payload []byte) error {
	return h.questDomain().handleQuestNPC(activeChar, payload)
}

func (h *GameHandler) handleEquipmentUpgrade(activeChar *store.Character, msgType uint16, payload []byte) error {
	return h.inventoryDomain().handleEquipmentUpgrade(activeChar, msgType, payload)
}

func (h *GameHandler) handleCharacterSync(activeChar *store.Character, payload []byte) error {
	return h.inventoryDomain().handleCharacterSync(activeChar, payload)
}

func (h *GameHandler) sendScript(phase string, packets []scriptedPacket, limit int) error {
	count := len(packets)
	if limit > 0 && limit < count {
		count = limit
	}

	for i := 0; i < count; i++ {
		p := packets[i]
		if err := h.sendRaw(BuildPacket(p.MsgType, p.Payload)); err != nil {
			return fmt.Errorf("send script packet #%d 0x%04X: %w", i+1, p.MsgType, err)
		}
		log.Printf("[GAME] S→C %s #%d 0x%04X %s (%d bytes)", phase, i+1, p.MsgType, packetName(p.MsgType), len(p.Payload))
		if h.opts.SendDelay > 0 {
			time.Sleep(h.opts.SendDelay)
		}
	}
	if count < len(packets) {
		log.Printf("[GAME] S→C %s limited to %d/%d packets by flag", phase, count, len(packets))
	}
	return nil
}

func (h *GameHandler) discoveryLoop(session *store.Session, username string, token string) (*characterPhaseResult, error) {
	return h.characterDomain().discoveryLoop(session, username, token)
}

func isTimeoutError(err error) bool {
	ne, ok := err.(net.Error)
	return ok && ne.Timeout()
}

func (h *GameHandler) handleRoleCreate(session *store.Session, pkt *Packet) (*store.Character, error) {
	return h.characterDomain().handleRoleCreate(session, pkt)
}

func (h *GameHandler) logClientPacket(phase string, pkt *Packet) {
	log.Printf("[GAME] C→S %s 0x%04X %s (%d bytes)", phase, pkt.MsgType, pkt.Name(), len(pkt.Payload))
	if !h.shouldDumpPayload(pkt) {
		return
	}

	dumpLen := len(pkt.Payload)
	if h.opts.DumpPayloadBytes > 0 && dumpLen > h.opts.DumpPayloadBytes {
		dumpLen = h.opts.DumpPayloadBytes
	}
	log.Printf("[GAME] C→S %s 0x%04X payload first %d bytes:\n%s",
		phase, pkt.MsgType, dumpLen, hex.Dump(pkt.Payload[:dumpLen]))
}

func (h *GameHandler) shouldDumpPayload(pkt *Packet) bool {
	if len(pkt.Payload) == 0 || h.opts.DumpPayloadBytes <= 0 {
		return false
	}
	switch pkt.MsgType {
	case MsgHeartbeatTick, 0x27d2:
		return false
	default:
		return true
	}
}

func (h *GameHandler) patchPreScriptForNoChar() ([]scriptedPacket, bool) {
	out := cloneScriptPackets(h.script.PreToken)
	for i := range out {
		if out[i].MsgType != MsgAuthPlayerInfo {
			continue
		}
		out[i].Payload = buildNoCharPlayerInfoPayload(h.opts.NoCharFaction)
		return out, true
	}

	out = append(out, scriptedPacket{
		MsgType: MsgAuthPlayerInfo,
		Payload: buildNoCharPlayerInfoPayload(h.opts.NoCharFaction),
	})
	return out, false
}

func (h *GameHandler) patchPreScriptForCharacter(ch *store.Character) ([]scriptedPacket, bool) {
	out := cloneScriptPackets(h.script.PreToken)
	for i := range out {
		if out[i].MsgType != MsgAuthPlayerInfo {
			continue
		}
		patchAuthPlayerInfoPayload(out[i].Payload, ch)
		return out, true
	}
	return out, false
}

func (h *GameHandler) sendNoCharBootstrapPackets() error {
	// Remote no-character flow emits one 0x2736 payload + one 0x2733 text packet
	// before the client sends 0x2713 create-role.
	time.Sleep(noCharBootstrapInitialWait)

	if err := h.sendNoCharPacket(MsgRoleSelectTick, buildNoCharIntroTickPayload(), "bootstrap"); err != nil {
		return err
	}
	time.Sleep(noCharBootstrapTextWait)

	if err := h.sendNoCharPacket(MsgRoleSelectText, buildNoCharRoleTextPayload(), "bootstrap"); err != nil {
		return err
	}
	return nil
}

func (h *GameHandler) sendNoCharTick(reason string) error {
	return h.sendNoCharPacket(MsgRoleSelectTick, buildNoCharPeriodicTickPayload(), reason)
}

func (h *GameHandler) sendNoCharPacket(msgType uint16, payload []byte, reason string) error {
	if err := h.sendRaw(BuildPacket(msgType, payload)); err != nil {
		return err
	}
	log.Printf("[GAME] S→C discovery 0x%04X %s (%d bytes) reason=%s",
		msgType, packetName(msgType), len(payload), reason)
	return nil
}

func cloneScriptPackets(in []scriptedPacket) []scriptedPacket {
	out := make([]scriptedPacket, len(in))
	for i, p := range in {
		out[i] = scriptedPacket{
			MsgType: p.MsgType,
			Payload: append([]byte(nil), p.Payload...),
		}
	}
	return out
}

func buildNoCharPlayerInfoPayload(faction byte) []byte {
	const payloadLen = 184
	payload := make([]byte, payloadLen)
	if faction > 1 {
		faction = 1
	}
	// Client no-role branch reads one faction-like byte; set both candidate offsets.
	payload[0x29] = faction
	if len(payload) > 0xA4 {
		payload[0xA4] = faction
	}

	return payload
}

func patchAuthPlayerInfoPayload(payload []byte, ch *store.Character) {
	if len(payload) == 0 {
		return
	}
	payload[0] = 1
	if len(payload) >= 33 {
		gwproto.WriteFixedCString(payload[1:33], ch.Name)
	}
	// Offsets inferred from captures: level/class are adjacent bytes in header block.
	if len(payload) > 0x23 {
		payload[0x23] = byte(clampInt(ch.Level, 1, 255))
	}
	if len(payload) > 0x24 {
		payload[0x24] = byte(clampInt(ch.Class, 0, 3))
	}
	if len(payload) > 0x29 {
		payload[0x29] = byte(clampInt(ch.Faction, 0, 1))
	}
	if len(payload) > 0xA4 {
		payload[0xA4] = byte(clampInt(ch.Faction, 0, 1))
	}
}

func buildNoCharIntroTickPayload() []byte {
	payload := make([]byte, 133)
	binary.LittleEndian.PutUint32(payload[0:4], 0x19)
	copy(payload[5:], "uncrownd")
	copy(payload[0x45:], "8888")
	return payload
}

func buildNoCharPeriodicTickPayload() []byte {
	payload := make([]byte, 133)
	copy(payload[5:], "#001")
	copy(payload[0x45:], "1003#1000#5428")
	return payload
}

func buildNoCharRoleTextPayload() []byte {
	return []byte{
		0x6c, 0x00, 0x00, 0x00,
		0x16, 0x00, 0x00, 0x00,
		0x82, 0x08, 0x00, 0x00,
		0x4d, 0x00, 0x61, 0x00,
		0x78, 0x00, 0x55, 0x00,
		0x6c, 0x00, 0x74, 0x00,
		0x6f, 0x00, 0x72, 0x00,
		0x3a, 0x00, 0x61, 0x00,
	}
}

func (h *GameHandler) patchPostScriptForCharacter(packets []scriptedPacket, ch *store.Character, stats *store.CharacterStats) []scriptedPacket {
	out := cloneScriptPackets(packets)
	useStarterProfile := shouldUseStarterProfile(ch, stats)
	appliedBootstrapWorld := false
	for i := range out {
		switch out[i].MsgType {
		case MsgPlayerFullData:
			if useStarterProfile {
				normalizeStarterPlayerFullDataPayload(out[i].Payload)
			}
			patchPlayerFullDataPayload(out[i].Payload, ch, stats)
			if !appliedBootstrapWorld {
				applyBootstrapWorldFromFullData(ch, out[i].Payload)
				appliedBootstrapWorld = true
			}
		case MsgPlayerBrief:
			if useStarterProfile {
				normalizeStarterPlayerBriefPayload(out[i].Payload)
			}
			patchPlayerBriefPayload(out[i].Payload, ch, stats)
		}
	}
	return out
}

func shouldUseStarterProfile(ch *store.Character, stats *store.CharacterStats) bool {
	if ch == nil || stats == nil {
		return false
	}
	if stats.Level != 1 || ch.Level > 1 {
		return false
	}
	// Keep level-1 starters local-authoritative instead of inheriting replayed remote state.
	return stats.XP == 0
}

func patchPlayerFullDataPayload(payload []byte, ch *store.Character, stats *store.CharacterStats) {
	if len(payload) < 36 {
		return
	}

	if len(payload) >= 4 {
		binary.LittleEndian.PutUint32(payload[0:4], uint32(ch.ID))
	}
	gwproto.WriteFixedCString(payload[4:36], ch.Name)

	level := clampInt(ch.Level, 1, 255)
	if stats != nil {
		level = clampInt(stats.Level, 1, 255)
	}
	if len(payload) > 0x24 {
		payload[0x24] = byte(level)
	}
	if len(payload) > 0x25 {
		payload[0x25] = byte(clampInt(ch.Class, 0, 3))
	}
	if len(payload) > 0x26 {
		payload[0x26] = byte(clampInt(ch.Faction, 0, 1))
	}
	// Observed captures carry level in this secondary byte as well.
	if len(payload) > 0x2A {
		payload[0x2A] = byte(level)
	}
	if len(payload) > 0x2B {
		payload[0x2B] = 0
	}
}

func patchPlayerBriefPayload(payload []byte, ch *store.Character, stats *store.CharacterStats) {
	if len(payload) < 32 {
		return
	}

	gwproto.WriteFixedCString(payload[0:32], ch.Name)
	if len(payload) > 0x20 {
		payload[0x20] = byte(clampInt(ch.Faction, 0, 1))
	}
	if len(payload) > 0x21 {
		payload[0x21] = byte(clampInt(ch.Class, 0, 3))
	}
	if len(payload) >= 0x60 {
		level := clampInt(ch.Level, 1, 255)
		if stats != nil {
			level = clampInt(stats.Level, 1, 255)
		}
		binary.LittleEndian.PutUint32(payload[0x5C:0x60], uint32(level))
	}
}

type roleSelectRequest struct {
	AccountName   string
	CharacterName string
}

func parseRoleSelectPayload(payload []byte) *roleSelectRequest {
	req := &roleSelectRequest{}
	if len(payload) > 0 {
		req.AccountName = trimNullString(payload[:minInt(len(payload), 32)])
	}
	if len(payload) > 32 {
		req.CharacterName = trimNullString(payload[32:minInt(len(payload), 64)])
	}
	if req.CharacterName == "" {
		req.CharacterName = req.AccountName
	}
	return req
}

func applyBootstrapWorldFromFullData(ch *store.Character, payload []byte) {
	if ch == nil || len(payload) < 0x40 {
		return
	}

	mapID := int(binary.LittleEndian.Uint32(payload[0x30:0x34]))
	ch.MapID = mapID
	ch.X = mathFloat32FromBits(binary.LittleEndian.Uint32(payload[0x34:0x38]))
	ch.Y = mathFloat32FromBits(binary.LittleEndian.Uint32(payload[0x38:0x3C]))
	ch.Z = mathFloat32FromBits(binary.LittleEndian.Uint32(payload[0x3C:0x40]))
}

var (
	starterFullDataOnce sync.Once
	starterFullData     []byte
)

func loadStarterFullDataTemplate() []byte {
	starterFullDataOnce.Do(func() {
		candidates := []string{
			"../captures/baseline_20260216/capture_20260216_115942.gwpk",
			"captures/baseline_20260216/capture_20260216_115942.gwpk",
		}
		for _, path := range candidates {
			recs, err := readCapture(path)
			if err != nil {
				continue
			}
			for _, rec := range recs {
				if rec.ConnType != connGame || rec.Direction != dirS2C || rec.MsgType != MsgPlayerFullData {
					continue
				}
				starterFullData = append([]byte(nil), rec.Payload...)
				return
			}
		}
	})
	if len(starterFullData) == 0 {
		return nil
	}
	return append([]byte(nil), starterFullData...)
}

func normalizeStarterPlayerFullDataPayload(payload []byte) {
	// Only normalize full-sized player blobs. Tiny fixtures are unit-test templates.
	if len(payload) < 0x200 {
		return
	}

	world := make([]byte, 0)
	if len(payload) >= 0x40 {
		world = append(world, payload[0x30:0x40]...)
	}

	if template := loadStarterFullDataTemplate(); len(template) > 0 {
		n := minInt(len(payload), len(template))
		copy(payload[:n], template[:n])
		for i := n; i < len(payload); i++ {
			payload[i] = 0
		}
		if len(world) == 0 {
			return
		}
		copy(payload[0x30:0x40], world)
		return
	}

	// Fallback sanitization when starter template capture is unavailable.
	start := 0x140
	end := len(payload)
	if end > 8 {
		end -= 8 // keep trailer bytes untouched
	}
	if start > len(payload) {
		return
	}
	for i := start; i < end; i++ {
		payload[i] = 0
	}
}

func normalizeStarterPlayerBriefPayload(payload []byte) {
	if len(payload) < 0x24 {
		return
	}
	for i := 0x24; i < len(payload); i++ {
		payload[i] = 0
	}
}

type roleCreateRequest struct {
	Name      string
	FieldA    byte
	FieldB    byte
	FieldC    byte
	FieldD    byte
	FieldE    byte
	FieldF    byte
	ExtraText string
}

func parseRoleCreatePayload(payload []byte) (*roleCreateRequest, error) {
	if len(payload) < 38 {
		return nil, fmt.Errorf("payload too short: %d", len(payload))
	}

	name := gwproto.ReadFixedCString(payload[:32])
	if name == "" {
		return nil, fmt.Errorf("empty character name")
	}

	req := &roleCreateRequest{
		Name:      name,
		FieldA:    payload[32],
		FieldB:    payload[33],
		FieldC:    payload[34],
		FieldD:    payload[35],
		FieldE:    payload[36],
		FieldF:    payload[37],
		ExtraText: gwproto.DecodeUTF16LEZ(payload[38:]),
	}
	return req, nil
}

func buildRoleCreateRespPayload(requestMsg uint16, status uint32) []byte {
	payload := make([]byte, 8)
	binary.LittleEndian.PutUint32(payload[0:4], uint32(requestMsg))
	binary.LittleEndian.PutUint32(payload[4:8], status)
	return payload
}

func decodeUTF16LEZ(raw []byte) string {
	return gwproto.DecodeUTF16LEZ(raw)
}

func writeFixedCString(dst []byte, value string) {
	gwproto.WriteFixedCString(dst, value)
}

func clampInt(v int, min int, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func minInt(a int, b int) int {
	if a < b {
		return a
	}
	return b
}

func mathFloat32Bits(v float32) uint32 {
	return math.Float32bits(v)
}

func mathFloat32FromBits(v uint32) float32 {
	return math.Float32frombits(v)
}

func (h *GameHandler) recvPacket() (*Packet, error) {
	buf := make([]byte, 4096)
	for {
		if pkt, ok := h.reader.Next(); ok {
			return pkt, nil
		}

		n, err := h.conn.Read(buf)
		if n > 0 {
			decrypted := make([]byte, n)
			copy(decrypted, buf[:n])
			h.recvCipher.DecryptClient(decrypted)
			h.reader.Write(decrypted)
		}
		if err != nil {
			if buffered := h.reader.Buffered(); buffered > 0 {
				dumpLen := buffered
				if dumpLen > 64 {
					dumpLen = 64
				}
				head := h.reader.Peek(dumpLen)
				log.Printf("[GAME] recv error with %d buffered decrypted bytes (first %d):\n%s",
					buffered, dumpLen, hex.Dump(head))
			}
			return nil, err
		}
	}
}

func (h *GameHandler) sendRaw(plaintext []byte) error {
	encrypted := make([]byte, len(plaintext))
	copy(encrypted, plaintext)
	h.sendCipher.DecryptClient(encrypted)

	written := 0
	for written < len(encrypted) {
		n, err := h.conn.Write(encrypted[written:])
		if err != nil {
			return err
		}
		written += n
	}
	return nil
}

func parseGameAuthPayload(payload []byte) (username string, token string, tail byte, err error) {
	if len(payload) < 58 {
		return "", "", 0, fmt.Errorf("payload too short: %d", len(payload))
	}

	username = gwproto.ReadFixedCString(payload[0:32])
	token = gwproto.ReadFixedCString(payload[32:57])
	tail = payload[57]
	if username == "" {
		return "", "", 0, fmt.Errorf("empty username")
	}
	if token == "" {
		return "", "", 0, fmt.Errorf("empty token")
	}
	return username, token, tail, nil
}

func trimNullString(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

func packetName(msgType uint16) string {
	return gwproto.MessageName(msgType)
}
