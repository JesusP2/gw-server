package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"time"

	"godswar-common/gwproto"
	"godswar-game/store"
)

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

func buildCharacterPlayerInfoPayload(ch *store.Character) []byte {
	const payloadLen = 184
	payload := make([]byte, payloadLen)
	if ch == nil {
		return payload
	}
	patchAuthPlayerInfoPayload(payload, ch)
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
