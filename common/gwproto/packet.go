package gwproto

import "encoding/binary"

const (
	HeaderSize    = 4
	MaxPacketSize = 2048
)

// Packet is a protocol frame decoded from stream bytes.
type Packet struct {
	Length  uint16
	MsgType uint16
	Payload []byte
}

// Reader buffers stream data and emits full packets.
type Reader struct {
	buf []byte
}

func (r *Reader) Write(data []byte) {
	r.buf = append(r.buf, data...)
}

func (r *Reader) Buffered() int {
	return len(r.buf)
}

// Peek returns a copy of the first n buffered bytes (or less if unavailable).
func (r *Reader) Peek(n int) []byte {
	if n <= 0 || len(r.buf) == 0 {
		return nil
	}
	if n > len(r.buf) {
		n = len(r.buf)
	}
	out := make([]byte, n)
	copy(out, r.buf[:n])
	return out
}

func (r *Reader) Next() (*Packet, bool) {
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
		pkt.Payload = make([]byte, int(length)-HeaderSize)
		copy(pkt.Payload, r.buf[HeaderSize:int(length)])
	}

	r.buf = r.buf[int(length):]
	return pkt, true
}

func BuildPacket(msgType uint16, payload []byte) []byte {
	length := HeaderSize + len(payload)
	buf := make([]byte, length)
	binary.LittleEndian.PutUint16(buf[0:2], uint16(length))
	binary.LittleEndian.PutUint16(buf[2:4], msgType)
	if len(payload) > 0 {
		copy(buf[HeaderSize:], payload)
	}
	return buf
}
