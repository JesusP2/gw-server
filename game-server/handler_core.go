package main

import (
	"fmt"
	"log"
	"net"
	"time"

	"godswar-game/store"
)

// GameHandler executes the login and world bootstrap flow for one TCP session.
type GameHandler struct {
	conn       net.Conn
	recvCipher *Cipher
	sendCipher *Cipher
	reader     *PacketReader
	store      store.Store
	script     *StartupScript // legacy capture helper retained for tests/tools
	opts       HandlerOptions
	state      *connectionState
}

// HandlerOptions controls runtime behavior for one game session.
type HandlerOptions struct {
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
	Phase                     connectionPhase
	ConnectedAt               time.Time
	AccountID                 int64
	AccountUsername           string
	SessionToken              string
	SelectedCharacterID       int64
	SelectedCharacterName     string
	PlayerEntityID            uint32
	LastHeartbeat             time.Time
	LastMovement              time.Time
	LastEquipSyncHint         time.Time
	LastEquipSyncHintCode     uint32
	EquipSyncNeedDelta        bool
	EquippedBySlot            map[int]int
	LastCharacterSyncMoveFrom int
	LastCharacterSyncMoveTo   int
	LastCharacterSyncMoveAt   time.Time
	LastEquipSyncPayload      []byte
	ProbeCandidateSlot        int
	ProbeCandidateItem        int
	ProbeCandidateAt          time.Time
	LastClearProbeSlot        int
	LastClearProbeAt          time.Time
	OpenViewMapIDs            []int
	WorldNPCByEntityID        map[uint32]store.WorldNPCSpawn
	WorldMobByEntityID        map[uint32]store.WorldMobSpawn
	VisibleNPCEntityIDs       map[uint32]struct{}
	SentNPCEntityDataIDs      map[uint32]struct{}
}

func newConnectionState() *connectionState {
	return &connectionState{
		Phase:                     phaseInit,
		ConnectedAt:               time.Now(),
		EquippedBySlot:            make(map[int]int),
		LastCharacterSyncMoveFrom: -1,
		LastCharacterSyncMoveTo:   -1,
		ProbeCandidateSlot:        -1,
		LastClearProbeSlot:        -1,
		WorldNPCByEntityID:        make(map[uint32]store.WorldNPCSpawn),
		WorldMobByEntityID:        make(map[uint32]store.WorldMobSpawn),
		VisibleNPCEntityIDs:       make(map[uint32]struct{}),
		SentNPCEntityDataIDs:      make(map[uint32]struct{}),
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
	charRes, err := h.characterDomain().runCharacterPhase(loginRes)
	if err != nil {
		return err
	}

	if err := h.transition(phaseWorldBootstrap); err != nil {
		return err
	}
	if err := h.characterDomain().runWorldBootstrapPhase(loginRes, charRes); err != nil {
		return err
	}

	if err := h.transition(phaseWorldLoop); err != nil {
		return err
	}
	return h.worldDomain().mainLoop(charRes.selectedChar)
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

func (h *GameHandler) sendScript(phase string, packets []scriptedPacket) error {
	for i, p := range packets {
		if err := h.sendRaw(BuildPacket(p.MsgType, p.Payload)); err != nil {
			return fmt.Errorf("send script packet #%d 0x%04X: %w", i+1, p.MsgType, err)
		}
		log.Printf("[GAME] S→C %s #%d 0x%04X %s (%d bytes)",
			phase, i+1, p.MsgType, packetName(p.MsgType), len(p.Payload))
	}
	return nil
}

func (h *GameHandler) playerEntityID(ch *store.Character) uint32 {
	if h != nil && h.state != nil && h.state.PlayerEntityID != 0 {
		return h.state.PlayerEntityID
	}

	candidate := uint32(0)
	if ch != nil && ch.ID > 0 && ch.ID <= int64(^uint32(0)) {
		candidate = uint32(ch.ID)
	} else if h != nil && h.state != nil && h.state.SelectedCharacterID > 0 && h.state.SelectedCharacterID <= int64(^uint32(0)) {
		candidate = uint32(h.state.SelectedCharacterID)
	}
	if candidate == 0 {
		candidate = 1
	}

	if h != nil && h.state != nil {
		h.state.PlayerEntityID = candidate
	}
	return candidate
}
