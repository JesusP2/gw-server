package main

import (
	"fmt"

	"godswar-common/gwproto"
)

const (
	HeaderSize    = gwproto.HeaderSize
	MaxPacketSize = gwproto.MaxPacketSize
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
	inner gwproto.Reader
}

func (r *PacketReader) Write(data []byte) {
	r.inner.Write(data)
}

func (r *PacketReader) Buffered() int {
	return r.inner.Buffered()
}

func (r *PacketReader) Peek(n int) []byte {
	return r.inner.Peek(n)
}

func (r *PacketReader) Next() (*Packet, bool) {
	pkt, ok := r.inner.Next()
	if !ok {
		return nil, false
	}
	return &Packet{
		Length:  pkt.Length,
		MsgType: pkt.MsgType,
		Payload: pkt.Payload,
	}, true
}

func BuildPacket(msgType uint16, payload []byte) []byte {
	return gwproto.BuildPacket(msgType, payload)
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
