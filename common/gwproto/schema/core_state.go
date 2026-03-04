package schema

import "fmt"

const CoreStatePayloadLen = 12

// CoreStateA is a typed view over 0x2720 payload bytes.
// Layout: [entity_id][hp][mp]
type CoreStateA struct {
	buf []byte
}

func WrapCoreStateA(payload []byte) (CoreStateA, error) {
	if len(payload) < CoreStatePayloadLen {
		return CoreStateA{}, fmt.Errorf("0x2720 payload too short: got=%d want>=%d", len(payload), CoreStatePayloadLen)
	}
	return CoreStateA{buf: payload}, nil
}

func NewCoreStateAPayload() CoreStateA {
	return CoreStateA{buf: make([]byte, CoreStatePayloadLen)}
}

func (m CoreStateA) Bytes() []byte {
	return m.buf
}

func (m CoreStateA) EntityID() uint32 {
	v, err := NewCursor(m.buf).U32(0)
	if err != nil {
		return 0
	}
	return v
}

func (m *CoreStateA) SetEntityID(v uint32) {
	_ = NewCursor(m.buf).PutU32(0, v)
}

func (m CoreStateA) HP() uint32 {
	v, err := NewCursor(m.buf).U32(4)
	if err != nil {
		return 0
	}
	return v
}

func (m *CoreStateA) SetHP(v uint32) {
	_ = NewCursor(m.buf).PutU32(4, v)
}

func (m CoreStateA) MP() uint32 {
	v, err := NewCursor(m.buf).U32(8)
	if err != nil {
		return 0
	}
	return v
}

func (m *CoreStateA) SetMP(v uint32) {
	_ = NewCursor(m.buf).PutU32(8, v)
}

// CoreStateB is a typed view over 0x2721 payload bytes.
// Layout: [x_bits][y_bits][z_bits]
type CoreStateB struct {
	buf []byte
}

func WrapCoreStateB(payload []byte) (CoreStateB, error) {
	if len(payload) < CoreStatePayloadLen {
		return CoreStateB{}, fmt.Errorf("0x2721 payload too short: got=%d want>=%d", len(payload), CoreStatePayloadLen)
	}
	return CoreStateB{buf: payload}, nil
}

func NewCoreStateBPayload() CoreStateB {
	return CoreStateB{buf: make([]byte, CoreStatePayloadLen)}
}

func (m CoreStateB) Bytes() []byte {
	return m.buf
}

func (m CoreStateB) XBits() uint32 {
	v, err := NewCursor(m.buf).U32(0)
	if err != nil {
		return 0
	}
	return v
}

func (m *CoreStateB) SetXBits(v uint32) {
	_ = NewCursor(m.buf).PutU32(0, v)
}

func (m CoreStateB) YBits() uint32 {
	v, err := NewCursor(m.buf).U32(4)
	if err != nil {
		return 0
	}
	return v
}

func (m *CoreStateB) SetYBits(v uint32) {
	_ = NewCursor(m.buf).PutU32(4, v)
}

func (m CoreStateB) ZBits() uint32 {
	v, err := NewCursor(m.buf).U32(8)
	if err != nil {
		return 0
	}
	return v
}

func (m *CoreStateB) SetZBits(v uint32) {
	_ = NewCursor(m.buf).PutU32(8, v)
}

// CoreStateC is a typed view over 0x2729 payload bytes.
// Layout: [value_a][value_b][value_c]
type CoreStateC struct {
	buf []byte
}

func WrapCoreStateC(payload []byte) (CoreStateC, error) {
	if len(payload) < CoreStatePayloadLen {
		return CoreStateC{}, fmt.Errorf("0x2729 payload too short: got=%d want>=%d", len(payload), CoreStatePayloadLen)
	}
	return CoreStateC{buf: payload}, nil
}

func NewCoreStateCPayload() CoreStateC {
	return CoreStateC{buf: make([]byte, CoreStatePayloadLen)}
}

func (m CoreStateC) Bytes() []byte {
	return m.buf
}

func (m CoreStateC) ValueA() uint32 {
	v, err := NewCursor(m.buf).U32(0)
	if err != nil {
		return 0
	}
	return v
}

func (m *CoreStateC) SetValueA(v uint32) {
	_ = NewCursor(m.buf).PutU32(0, v)
}

func (m CoreStateC) ValueB() uint32 {
	v, err := NewCursor(m.buf).U32(4)
	if err != nil {
		return 0
	}
	return v
}

func (m *CoreStateC) SetValueB(v uint32) {
	_ = NewCursor(m.buf).PutU32(4, v)
}

func (m CoreStateC) ValueC() uint32 {
	v, err := NewCursor(m.buf).U32(8)
	if err != nil {
		return 0
	}
	return v
}

func (m *CoreStateC) SetValueC(v uint32) {
	_ = NewCursor(m.buf).PutU32(8, v)
}
