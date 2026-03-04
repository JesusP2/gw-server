package schema

import "fmt"

const EntityAttrPayloadLen = 8

// EntityAttr is a typed view over 0x2852 payload bytes.
// Layout: [entity_id][attr_state]
type EntityAttr struct {
	buf []byte
}

func WrapEntityAttr(payload []byte) (EntityAttr, error) {
	if len(payload) < EntityAttrPayloadLen {
		return EntityAttr{}, fmt.Errorf("0x2852 payload too short: got=%d want>=%d", len(payload), EntityAttrPayloadLen)
	}
	return EntityAttr{buf: payload}, nil
}

func NewEntityAttrPayload() EntityAttr {
	return EntityAttr{buf: make([]byte, EntityAttrPayloadLen)}
}

func (m EntityAttr) Bytes() []byte {
	return m.buf
}

func (m EntityAttr) EntityID() uint32 {
	v, err := NewCursor(m.buf).U32(0)
	if err != nil {
		return 0
	}
	return v
}

func (m *EntityAttr) SetEntityID(v uint32) {
	_ = NewCursor(m.buf).PutU32(0, v)
}

func (m EntityAttr) State() uint32 {
	v, err := NewCursor(m.buf).U32(4)
	if err != nil {
		return 0
	}
	return v
}

func (m *EntityAttr) SetState(v uint32) {
	_ = NewCursor(m.buf).PutU32(4, v)
}
