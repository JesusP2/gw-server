package schema

import "fmt"

const MoveUpdateMinPayloadLen = 16

// MoveUpdate is a typed view over 0x27D2 movement payload bytes.
// Known layout prefix: [entity_id][x_bits][y_bits][z_bits] + optional tail.
type MoveUpdate struct {
	buf []byte
}

func WrapMoveUpdate(payload []byte) (MoveUpdate, error) {
	if len(payload) < MoveUpdateMinPayloadLen {
		return MoveUpdate{}, fmt.Errorf("0x27D2 payload too short: got=%d want>=%d", len(payload), MoveUpdateMinPayloadLen)
	}
	return MoveUpdate{buf: payload}, nil
}

func (m MoveUpdate) Bytes() []byte {
	return m.buf
}

func (m MoveUpdate) EntityID() uint32 {
	v, err := NewCursor(m.buf).U32(0)
	if err != nil {
		return 0
	}
	return v
}

func (m *MoveUpdate) SetEntityID(v uint32) {
	_ = NewCursor(m.buf).PutU32(0, v)
}

func (m MoveUpdate) XBits() uint32 {
	v, err := NewCursor(m.buf).U32(4)
	if err != nil {
		return 0
	}
	return v
}

func (m *MoveUpdate) SetXBits(v uint32) {
	_ = NewCursor(m.buf).PutU32(4, v)
}

func (m MoveUpdate) YBits() uint32 {
	v, err := NewCursor(m.buf).U32(8)
	if err != nil {
		return 0
	}
	return v
}

func (m *MoveUpdate) SetYBits(v uint32) {
	_ = NewCursor(m.buf).PutU32(8, v)
}

func (m MoveUpdate) ZBits() uint32 {
	v, err := NewCursor(m.buf).U32(12)
	if err != nil {
		return 0
	}
	return v
}

func (m *MoveUpdate) SetZBits(v uint32) {
	_ = NewCursor(m.buf).PutU32(12, v)
}
