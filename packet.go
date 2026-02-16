package main

import (
	"encoding/binary"
	"fmt"
)

const (
	HeaderSize    = 4
	MaxPacketSize = 2048
)

// Packet represents one decoded packet in the stream.
type Packet struct {
	Length  uint16
	MsgType uint16
	Payload []byte
}

func (p *Packet) Name() string {
	if name, ok := MsgNames[p.MsgType]; ok {
		return name
	}
	return fmt.Sprintf("UNKNOWN_%04X", p.MsgType)
}

// PacketReader accumulates bytes and emits complete packets.
type PacketReader struct {
	buf []byte
}

func (r *PacketReader) Write(data []byte) {
	r.buf = append(r.buf, data...)
}

func (r *PacketReader) Buffered() int {
	return len(r.buf)
}

func (r *PacketReader) Next() (*Packet, bool) {
	if len(r.buf) < 2 {
		return nil, false
	}

	length := binary.LittleEndian.Uint16(r.buf[0:2])
	if length < HeaderSize || length > MaxPacketSize {
		return nil, false
	}
	if len(r.buf) < int(length) {
		return nil, false
	}

	pkt := &Packet{
		Length:  length,
		MsgType: binary.LittleEndian.Uint16(r.buf[2:4]),
	}
	if length > HeaderSize {
		pkt.Payload = make([]byte, length-HeaderSize)
		copy(pkt.Payload, r.buf[HeaderSize:length])
	}

	r.buf = r.buf[length:]
	return pkt, true
}

func BuildPacket(msgType uint16, payload []byte) []byte {
	length := uint16(HeaderSize + len(payload))
	buf := make([]byte, length)
	binary.LittleEndian.PutUint16(buf[0:2], length)
	binary.LittleEndian.PutUint16(buf[2:4], msgType)
	if len(payload) > 0 {
		copy(buf[HeaderSize:], payload)
	}
	return buf
}

var MsgNames = map[uint16]string{
	0x2710: "AUTH_GAME_LOGIN",
	0x2712: "AUTH_PLAYER_INFO",
	0x2713: "MSG_ROLE_CREATE_REQ",
	0x2715: "LOGIN_COMPLETE",
	0x2716: "AUTH_GAME_TOKEN",
	0x2717: "AUTH_POST_LOGIN_REQ",
	0x271f: "MSG_HEARTBEAT_TICK",
	0x2723: "MSG_PLAYER_FULL_DATA",
	0x2731: "MSG_NPC_ENTITY_DATA",
	0x2733: "MSG_ROLE_SELECT_TEXT",
	0x2736: "MSG_ROLE_SELECT_TICK",
	0x2748: "MSG_ENTITY_RENDER",
	0x276a: "MSG_UNKNOWN_276A",
	0x27d4: "MSG_UNKNOWN_27D4",
	0x27d8: "MSG_UNKNOWN_27D8",
	0x27da: "MSG_UNKNOWN_27DA",
	0x27fd: "MSG_GUILD_RANGE",
	0x27b4: "MSG_ROLE_CREATE_RESP",
	0x2847: "MSG_UNKNOWN_2847",
	0x2859: "MSG_OPEN_VIEWMAP_ID",
	0x2875: "MSG_UNKNOWN_2875",
	0x2876: "MSG_RESOURCE_HASH",
}
