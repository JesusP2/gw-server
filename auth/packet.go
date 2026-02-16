package main

import "godswar-common/gwproto"

const (
	HeaderSize    = gwproto.HeaderSize
	MaxPacketSize = gwproto.MaxPacketSize
)

// Packet represents a single decoded game protocol message.
type Packet struct {
	Length  uint16 // total packet size including header
	MsgType uint16 // message type
	Payload []byte // raw payload bytes (length - 4)
}

// PacketReader buffers a decrypted TCP stream and extracts complete packets.
type PacketReader struct {
	inner gwproto.Reader
}

// Write appends decrypted data to the internal buffer.
func (r *PacketReader) Write(data []byte) {
	r.inner.Write(data)
}

// Next extracts the next complete packet from the buffer, if available.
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

// BuildPacket constructs a complete plaintext packet from a message type and payload.
// Returns [uint16 length][uint16 msgType][payload] in little-endian.
func BuildPacket(msgType uint16, payload []byte) []byte {
	return gwproto.BuildPacket(msgType, payload)
}
