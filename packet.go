package main

import "encoding/binary"

const (
	HeaderSize    = 4    // 2 (length) + 2 (msg_type)
	MaxPacketSize = 2048 // enforced by client
)

// Packet represents a single decoded game protocol message.
type Packet struct {
	Length  uint16 // total packet size including header
	MsgType uint16 // message type
	Payload []byte // raw payload bytes (length - 4)
}

// PacketReader buffers a decrypted TCP stream and extracts complete packets.
type PacketReader struct {
	buf []byte
}

// Write appends decrypted data to the internal buffer.
func (r *PacketReader) Write(data []byte) {
	r.buf = append(r.buf, data...)
}

// Next extracts the next complete packet from the buffer, if available.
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

// BuildPacket constructs a complete plaintext packet from a message type and payload.
// Returns [uint16 length][uint16 msgType][payload] in little-endian.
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
