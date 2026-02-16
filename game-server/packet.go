package main

import "godswar-common/gwproto"

const (
	HeaderSize    = gwproto.HeaderSize
	MaxPacketSize = gwproto.MaxPacketSize
)

type Packet = gwproto.Packet

// PacketReader accumulates bytes and emits complete packets.
type PacketReader struct {
	inner gwproto.Reader
}

func (r *PacketReader) ensureStrict() {
	r.inner.StrictMsgType = true
}

func (r *PacketReader) Write(data []byte) {
	r.ensureStrict()
	r.inner.Write(data)
}

func (r *PacketReader) Buffered() int {
	return r.inner.Buffered()
}

func (r *PacketReader) Peek(n int) []byte {
	return r.inner.Peek(n)
}

func (r *PacketReader) ResyncDrops() uint64 {
	return r.inner.ResyncDrops()
}

func (r *PacketReader) Next() (*Packet, bool) {
	r.ensureStrict()
	return r.inner.Next()
}

func BuildPacket(msgType uint16, payload []byte) []byte {
	return gwproto.BuildPacket(msgType, payload)
}
