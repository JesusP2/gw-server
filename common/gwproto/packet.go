package gwproto

import (
	"encoding/binary"
	"fmt"
)

const (
	HeaderSize    = 4
	MaxPacketSize = 2048
)

// Packet is a protocol frame decoded from stream bytes.
//
// Canonical wire format:
//   [len(2)][msg_type(2)][payload...]
//
// Route-prefixed variant seen on some S->C streams:
//   [route_id(2)][len(2)][msg_type(2)][payload...]
//
// Length always refers to canonical size (header + payload), excluding route_id.
type Packet struct {
	Length   uint16
	MsgType  uint16
	RouteID  uint16
	HasRoute bool
	Payload  []byte
}

func (p *Packet) Name() string {
	return MessageName(p.MsgType)
}

// Reader buffers stream data and emits full packets.
// It supports canonical and optional route-prefixed framing and can resync
// by dropping bytes when framing looks invalid.
type Reader struct {
	buf         []byte
	resyncDrops uint64
	// StrictMsgType gates packet extraction on IsLikelyMsgType.
	// Keep false for permissive decode (tests/auth/game), true for proxy streams.
	StrictMsgType bool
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

func (r *Reader) ResyncDrops() uint64 {
	return r.resyncDrops
}

func (r *Reader) Next() (*Packet, bool) {
	for {
		if len(r.buf) < 4 {
			return nil, false
		}

		// Canonical: [len][msg]
		length := binary.LittleEndian.Uint16(r.buf[0:2])
		if isValidLength(length) {
			msgType := binary.LittleEndian.Uint16(r.buf[2:4])
			if !r.StrictMsgType || IsLikelyMsgType(msgType) {
				if len(r.buf) < int(length) {
					return nil, false
				}
				payload := make([]byte, int(length)-HeaderSize)
				copy(payload, r.buf[HeaderSize:int(length)])
				r.buf = r.buf[int(length):]
				return &Packet{
					Length:  length,
					MsgType: msgType,
					Payload: payload,
				}, true
			}
		}

		// Route-prefixed: [route][len][msg]
		if len(r.buf) >= 6 {
			routeID := binary.LittleEndian.Uint16(r.buf[0:2])
			length = binary.LittleEndian.Uint16(r.buf[2:4])
			if IsLikelyRouteID(routeID) && isValidLength(length) {
				msgType := binary.LittleEndian.Uint16(r.buf[4:6])
				if !r.StrictMsgType || IsLikelyMsgType(msgType) {
					total := int(length) + 2
					if len(r.buf) < total {
						return nil, false
					}
					payload := make([]byte, int(length)-HeaderSize)
					copy(payload, r.buf[6:total])
					r.buf = r.buf[total:]
					return &Packet{
						Length:   length,
						MsgType:  msgType,
						RouteID:  routeID,
						HasRoute: true,
						Payload:  payload,
					}, true
				}
			}
		}

		// Resync by dropping a byte and continue scanning.
		r.buf = r.buf[1:]
		r.resyncDrops++
	}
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

func BuildRoutePacket(routeID uint16, msgType uint16, payload []byte) []byte {
	raw := BuildPacket(msgType, payload)
	out := make([]byte, len(raw)+2)
	binary.LittleEndian.PutUint16(out[0:2], routeID)
	copy(out[2:], raw)
	return out
}

func isValidLength(length uint16) bool {
	return length >= HeaderSize && length <= MaxPacketSize
}

func ParseCanonicalHeader(raw []byte) (length uint16, msgType uint16, err error) {
	if len(raw) < HeaderSize {
		return 0, 0, fmt.Errorf("need at least %d bytes, got %d", HeaderSize, len(raw))
	}
	length = binary.LittleEndian.Uint16(raw[0:2])
	msgType = binary.LittleEndian.Uint16(raw[2:4])
	return length, msgType, nil
}
