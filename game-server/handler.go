package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"time"
	"unicode/utf16"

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
}

// HandlerOptions controls startup replay behavior for debugging.
type HandlerOptions struct {
	PreLimit         int
	PostLimit        int
	SendDelay        time.Duration
	NoCharFaction    byte
	DumpPayloadBytes int
}

const (
	noCharTickInterval         = 3300 * time.Millisecond
	noCharPollStep             = 500 * time.Millisecond
	noCharBootstrapInitialWait = 120 * time.Millisecond
	noCharBootstrapTextWait    = 120 * time.Millisecond
)

func (h *GameHandler) Handle() error {
	h.conn.SetReadDeadline(time.Now().Add(30 * time.Second))

	loginPkt, err := h.recvPacket()
	if err != nil {
		return fmt.Errorf("recv initial packet: %w", err)
	}
	if loginPkt.MsgType != MsgAuthGameLogin {
		return fmt.Errorf("expected 0x%04X, got 0x%04X", MsgAuthGameLogin, loginPkt.MsgType)
	}

	username, token, tail, err := parseGameAuthPayload(loginPkt.Payload)
	if err != nil {
		return fmt.Errorf("parse 0x2710 payload: %w", err)
	}

	ctx := context.Background()
	session, ok, err := h.store.ConsumeSession(ctx, token, username)
	if err != nil {
		return fmt.Errorf("validate session token: %w", err)
	}
	if !ok {
		return fmt.Errorf("invalid/expired/consumed token for username=%q", username)
	}

	log.Printf("[GAME] 0x2710 accepted user=%q token=%q tail=0x%02X account_id=%d", username, token, tail, session.AccountID)

	latestChar, latestErr := h.store.GetLatestCharacterByAccount(ctx, session.AccountID)
	if latestErr != nil {
		return fmt.Errorf("probe existing characters account_id=%d: %w", session.AccountID, latestErr)
	}

	noCharActive := latestChar == nil
	var accountLatestChar *store.Character
	if noCharActive {
		log.Printf("[GAME] account_id=%d has no characters; entering create-role discovery flow", session.AccountID)
	} else {
		accountLatestChar = latestChar
		log.Printf("[GAME] account_id=%d has character name=%q; entering normal character flow",
			session.AccountID, accountLatestChar.Name)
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
	} else if accountLatestChar != nil {
		var replaced bool
		prePackets, replaced = h.patchPreScriptForCharacter(accountLatestChar)
		if replaced {
			log.Printf("[GAME] patched pre-0x2716 AUTH_PLAYER_INFO name from DB character name=%q", accountLatestChar.Name)
		}
	}

	if err := h.sendScript("pre-0x2716", prePackets, h.opts.PreLimit); err != nil {
		return fmt.Errorf("send pre-0x2716 script: %w", err)
	}

	if noCharActive {
		log.Printf("[GAME] no-character discovery mode active; logging client packets for create-role RE")
		return h.discoveryLoop(session, username, token)
	}

	h.conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	tokenPkt, err := h.recvPacket()
	if err != nil {
		return fmt.Errorf("recv 0x2716: %w", err)
	}
	if tokenPkt.MsgType != MsgAuthGameToken {
		return fmt.Errorf("expected 0x%04X, got 0x%04X", MsgAuthGameToken, tokenPkt.MsgType)
	}

	username2, token2, tail2, err := parseGameAuthPayload(tokenPkt.Payload)
	if err != nil {
		return fmt.Errorf("parse 0x2716 payload: %w", err)
	}
	if token2 != token {
		return fmt.Errorf("0x2716 token mismatch: got=%q expected=%q", token2, token)
	}
	if username2 != username {
		log.Printf("[GAME] 0x2716 selected character=%q (account=%q)", username2, username)
	}

	log.Printf("[GAME] 0x2716 accepted user=%q token=%q tail=0x%02X", username2, token2, tail2)

	postPackets := h.script.PostToken
	charData, charErr := h.store.GetCharacterByAccountAndName(ctx, session.AccountID, username2)
	if charErr != nil {
		log.Printf("[GAME] failed to load character from DB account_id=%d name=%q: %v", session.AccountID, username2, charErr)
	}
	if charData == nil && accountLatestChar != nil {
		charData = accountLatestChar
		log.Printf("[GAME] 0x2716 character %q not found in DB, falling back to latest account character %q",
			username2, accountLatestChar.Name)
	}
	if charData != nil {
		postPackets = h.patchPostScriptForCharacter(postPackets, charData)
		log.Printf("[GAME] patched post-0x2716 packets from DB character name=%q class=%d faction=%d level=%d",
			charData.Name, charData.Class, charData.Faction, charData.Level)
	}

	if err := h.sendScript("post-0x2716", postPackets, h.opts.PostLimit); err != nil {
		return fmt.Errorf("send post-0x2716 script: %w", err)
	}

	log.Printf("[GAME] startup replay complete for %q", username)
	return h.mainLoop()
}

func (h *GameHandler) mainLoop() error {
	for {
		h.conn.SetReadDeadline(time.Now().Add(5 * time.Minute))
		pkt, err := h.recvPacket()
		if err != nil {
			return fmt.Errorf("recv main loop packet: %w", err)
		}
		h.logClientPacket("main", pkt)
	}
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

func (h *GameHandler) discoveryLoop(session *store.Session, username string, token string) error {
	var createdChar *store.Character
	if err := h.sendNoCharBootstrapPackets(); err != nil {
		return fmt.Errorf("send no-character bootstrap packets: %w", err)
	}

	nextTick := time.Now().Add(noCharTickInterval)

	for {
		wait := time.Until(nextTick)
		if wait <= 0 {
			if err := h.sendNoCharTick("periodic"); err != nil {
				return fmt.Errorf("send periodic 0x2736: %w", err)
			}
			nextTick = time.Now().Add(noCharTickInterval)
			continue
		}
		if wait > noCharPollStep {
			wait = noCharPollStep
		}

		h.conn.SetReadDeadline(time.Now().Add(wait))
		pkt, err := h.recvPacket()
		if err != nil {
			if isTimeoutError(err) {
				continue
			}
			return fmt.Errorf("recv discovery packet: %w", err)
		}

		h.logClientPacket("discovery", pkt)
		if pkt.MsgType == MsgRoleCreateReq {
			charData, err := h.handleRoleCreate(session, pkt)
			if err != nil {
				log.Printf("[GAME] role-create handling failed: %v", err)
			} else if charData != nil {
				createdChar = charData
				if tickErr := h.sendNoCharTick("post-0x2713"); tickErr != nil {
					return fmt.Errorf("send post-create 0x2736: %w", tickErr)
				}
				nextTick = time.Now().Add(noCharTickInterval)
			}
			continue
		}
		if pkt.MsgType != MsgAuthGameToken {
			continue
		}

		username2, token2, tail2, parseErr := parseGameAuthPayload(pkt.Payload)
		if parseErr != nil {
			log.Printf("[GAME] 0x2716 parse error: %v", parseErr)
			continue
		}
		if token2 != token {
			log.Printf("[GAME] 0x2716 token mismatch in discovery mode: got=%q expected=%q", token2, token)
			continue
		}
		if username2 != username {
			log.Printf("[GAME] 0x2716 selected character=%q (account=%q) tail=0x%02X", username2, username, tail2)
		} else {
			log.Printf("[GAME] 0x2716 accepted in discovery mode user=%q token=%q tail=0x%02X", username2, token2, tail2)
		}

		postPackets := h.script.PostToken
		selected := createdChar
		if selected == nil {
			ctx := context.Background()
			lookedUp, lookupErr := h.store.GetCharacterByAccountAndName(ctx, session.AccountID, username2)
			if lookupErr != nil {
				log.Printf("[GAME] character lookup failed account_id=%d name=%q: %v", session.AccountID, username2, lookupErr)
			} else {
				selected = lookedUp
			}
		}
		if selected != nil {
			postPackets = h.patchPostScriptForCharacter(postPackets, selected)
			log.Printf("[GAME] patched post-0x2716 packets from DB character name=%q class=%d faction=%d level=%d",
				selected.Name, selected.Class, selected.Faction, selected.Level)
		}

		if err := h.sendScript("post-0x2716", postPackets, h.opts.PostLimit); err != nil {
			return fmt.Errorf("send post-0x2716 script: %w", err)
		}
		log.Printf("[GAME] discovery -> main loop transition after post-0x2716 replay")
		return h.mainLoop()
	}
}

func isTimeoutError(err error) bool {
	ne, ok := err.(net.Error)
	return ok && ne.Timeout()
}

func (h *GameHandler) handleRoleCreate(session *store.Session, pkt *Packet) (*store.Character, error) {
	req, err := parseRoleCreatePayload(pkt.Payload)
	if err != nil {
		return nil, fmt.Errorf("parse 0x2713 payload: %w", err)
	}

	// From live capture/decomp, byte[0x20] is faction-ish (0..1) and byte[0x21] is class-ish (0..3).
	faction := int(req.FieldA)
	class := int(req.FieldB)

	ctx := context.Background()
	created, createErr := h.store.CreateCharacter(ctx, session.AccountID, req.Name, class, faction)
	status := uint32(1)
	if createErr != nil {
		// Remote behavior indicates non-1 status for failures; use 2 for name conflict/validation.
		status = 2
		log.Printf("[GAME] role-create rejected name=%q account_id=%d: %v", req.Name, session.AccountID, createErr)
	} else {
		log.Printf("[GAME] role-create success account_id=%d char_id=%d name=%q class=%d faction=%d appearance=[%d,%d,%d,%d] motto=%q",
			session.AccountID, created.ID, created.Name, created.Class, created.Faction,
			req.FieldC, req.FieldD, req.FieldE, req.FieldF, req.ExtraText)
	}

	respPayload := buildRoleCreateRespPayload(MsgRoleCreateReq, status)
	if err := h.sendRaw(BuildPacket(MsgRoleCreateResp, respPayload)); err != nil {
		return nil, fmt.Errorf("send 0x27B4 response: %w", err)
	}
	log.Printf("[GAME] S→C discovery 0x%04X %s (%d bytes) status=%d",
		MsgRoleCreateResp, packetName(MsgRoleCreateResp), len(respPayload), status)
	if status != 1 {
		return nil, nil
	}
	return created, nil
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
		writeFixedCString(payload[1:33], ch.Name)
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

func (h *GameHandler) patchPostScriptForCharacter(packets []scriptedPacket, ch *store.Character) []scriptedPacket {
	out := cloneScriptPackets(packets)
	for i := range out {
		switch out[i].MsgType {
		case MsgPlayerFullData:
			patchPlayerFullDataPayload(out[i].Payload, ch)
		case MsgPlayerBrief:
			patchPlayerBriefPayload(out[i].Payload, ch)
		}
	}
	return out
}

func patchPlayerFullDataPayload(payload []byte, ch *store.Character) {
	if len(payload) < 36 {
		return
	}

	writeFixedCString(payload[4:36], ch.Name)
	if len(payload) > 0x24 {
		payload[0x24] = byte(clampInt(ch.Level, 1, 255))
	}
	if len(payload) > 0x25 {
		payload[0x25] = byte(clampInt(ch.Class, 0, 3))
	}
	if len(payload) > 0x26 {
		payload[0x26] = byte(clampInt(ch.Faction, 0, 1))
	}
}

func patchPlayerBriefPayload(payload []byte, ch *store.Character) {
	if len(payload) < 32 {
		return
	}

	writeFixedCString(payload[0:32], ch.Name)
	if len(payload) > 0x20 {
		payload[0x20] = byte(clampInt(ch.Faction, 0, 1))
	}
	if len(payload) > 0x21 {
		payload[0x21] = byte(clampInt(ch.Class, 0, 3))
	}
	if len(payload) >= 0x60 {
		binary.LittleEndian.PutUint32(payload[0x5C:0x60], uint32(clampInt(ch.Level, 1, 255)))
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

	name := trimNullString(payload[:32])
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
		ExtraText: decodeUTF16LEZ(payload[38:]),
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
	n := len(raw)
	if n < 2 {
		return ""
	}
	if n%2 != 0 {
		n--
	}

	u16 := make([]uint16, 0, n/2)
	for i := 0; i+1 < n; i += 2 {
		v := binary.LittleEndian.Uint16(raw[i : i+2])
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	if len(u16) == 0 {
		return ""
	}
	return string(utf16.Decode(u16))
}

func writeFixedCString(dst []byte, value string) {
	for i := range dst {
		dst[i] = 0
	}
	copy(dst, value)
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

	username = trimNullString(payload[0:32])
	token = trimNullString(payload[32:57])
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
	if name, ok := MsgNames[msgType]; ok {
		return name
	}
	return fmt.Sprintf("UNKNOWN_%04X", msgType)
}
