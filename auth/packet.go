package main

import "godswar-common/gwproto"

const (
	HeaderSize    = gwproto.HeaderSize
	MaxPacketSize = gwproto.MaxPacketSize
)

type Packet = gwproto.Packet

// PacketReader buffers a decrypted TCP stream and extracts complete packets.
type PacketReader struct {
	inner gwproto.Reader
}

func (r *PacketReader) ensureStrict() {
	r.inner.StrictMsgType = true
}

// Write appends decrypted data to the internal buffer.
func (r *PacketReader) Write(data []byte) {
	r.ensureStrict()
	r.inner.Write(data)
}

// Next extracts the next complete packet from the buffer, if available.
func (r *PacketReader) Next() (*Packet, bool) {
	r.ensureStrict()
	return r.inner.Next()
}

// BuildPacket constructs a complete plaintext packet from a message type and payload.
// Returns [uint16 length][uint16 msgType][payload] in little-endian.
func BuildPacket(msgType uint16, payload []byte) []byte {
	return gwproto.BuildPacket(msgType, payload)
}
