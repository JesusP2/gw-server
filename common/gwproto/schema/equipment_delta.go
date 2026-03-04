package schema

import "fmt"

const (
	EquipmentDeltaPayloadLen    = 60
	EquipmentDeltaAckPayloadLen = 8

	equipmentDeltaEntityIDOffset = 0
	equipmentDeltaOpcodeOffset   = 4
	equipmentDeltaModeOffset     = 8
	equipmentDeltaAnchorAOffset  = 24
	equipmentDeltaAnchorBOffset  = 36
	equipmentDeltaItemIDOffset   = 52

	equipmentDeltaDefaultEntityID = uint32(0x458)
	equipmentDeltaDefaultOpcode   = uint32(0x35)
	equipmentDeltaDefaultMode     = uint32(0x2)
	equipmentDeltaDefaultAnchorA  = uint32(0x834)
	equipmentDeltaDefaultAnchorB  = uint32(0x0B54)
)

// EquipmentDelta is a mutable typed view over 0x27D9 bytes.
type EquipmentDelta struct {
	buf []byte
}

func WrapEquipmentDelta(payload []byte) (EquipmentDelta, error) {
	if len(payload) != EquipmentDeltaPayloadLen {
		return EquipmentDelta{}, fmt.Errorf("0x27D9 payload len mismatch: got=%d want=%d", len(payload), EquipmentDeltaPayloadLen)
	}
	return EquipmentDelta{buf: payload}, nil
}

func NewEquipmentDeltaPayload() EquipmentDelta {
	msg := EquipmentDelta{buf: make([]byte, EquipmentDeltaPayloadLen)}
	msg.SetEntityID(equipmentDeltaDefaultEntityID)
	msg.SetOpcode(equipmentDeltaDefaultOpcode)
	msg.SetMode(equipmentDeltaDefaultMode)
	msg.SetAnchorA(equipmentDeltaDefaultAnchorA)
	msg.SetAnchorB(equipmentDeltaDefaultAnchorB)
	return msg
}

func (m EquipmentDelta) Bytes() []byte {
	return m.buf
}

func (m EquipmentDelta) EntityID() uint32 {
	v, err := NewCursor(m.buf).U32(equipmentDeltaEntityIDOffset)
	if err != nil {
		return 0
	}
	return v
}

func (m *EquipmentDelta) SetEntityID(v uint32) {
	_ = NewCursor(m.buf).PutU32(equipmentDeltaEntityIDOffset, v)
}

func (m EquipmentDelta) Opcode() uint32 {
	v, err := NewCursor(m.buf).U32(equipmentDeltaOpcodeOffset)
	if err != nil {
		return 0
	}
	return v
}

func (m *EquipmentDelta) SetOpcode(v uint32) {
	_ = NewCursor(m.buf).PutU32(equipmentDeltaOpcodeOffset, v)
}

func (m EquipmentDelta) Mode() uint32 {
	v, err := NewCursor(m.buf).U32(equipmentDeltaModeOffset)
	if err != nil {
		return 0
	}
	return v
}

func (m *EquipmentDelta) SetMode(v uint32) {
	_ = NewCursor(m.buf).PutU32(equipmentDeltaModeOffset, v)
}

func (m EquipmentDelta) AnchorA() uint32 {
	v, err := NewCursor(m.buf).U32(equipmentDeltaAnchorAOffset)
	if err != nil {
		return 0
	}
	return v
}

func (m *EquipmentDelta) SetAnchorA(v uint32) {
	_ = NewCursor(m.buf).PutU32(equipmentDeltaAnchorAOffset, v)
}

func (m EquipmentDelta) AnchorB() uint32 {
	v, err := NewCursor(m.buf).U32(equipmentDeltaAnchorBOffset)
	if err != nil {
		return 0
	}
	return v
}

func (m *EquipmentDelta) SetAnchorB(v uint32) {
	_ = NewCursor(m.buf).PutU32(equipmentDeltaAnchorBOffset, v)
}

func (m EquipmentDelta) ItemID() uint32 {
	v, err := NewCursor(m.buf).U32(equipmentDeltaItemIDOffset)
	if err != nil {
		return 0
	}
	return v
}

func (m *EquipmentDelta) SetItemID(itemID int) {
	if itemID <= 0 {
		_ = NewCursor(m.buf).PutU32(equipmentDeltaItemIDOffset, 0)
		return
	}
	_ = NewCursor(m.buf).PutU32(equipmentDeltaItemIDOffset, uint32(itemID))
}

// EquipmentDeltaAck is a mutable typed view over 0x27DA bytes.
type EquipmentDeltaAck struct {
	buf []byte
}

func WrapEquipmentDeltaAck(payload []byte) (EquipmentDeltaAck, error) {
	if len(payload) != EquipmentDeltaAckPayloadLen {
		return EquipmentDeltaAck{}, fmt.Errorf("0x27DA payload len mismatch: got=%d want=%d", len(payload), EquipmentDeltaAckPayloadLen)
	}
	return EquipmentDeltaAck{buf: payload}, nil
}

func NewEquipmentDeltaAckPayload() EquipmentDeltaAck {
	msg := EquipmentDeltaAck{buf: make([]byte, EquipmentDeltaAckPayloadLen)}
	msg.SetEntityID(equipmentDeltaDefaultEntityID)
	return msg
}

func (m EquipmentDeltaAck) Bytes() []byte {
	return m.buf
}

func (m EquipmentDeltaAck) EntityID() uint32 {
	v, err := NewCursor(m.buf).U32(0)
	if err != nil {
		return 0
	}
	return v
}

func (m *EquipmentDeltaAck) SetEntityID(v uint32) {
	_ = NewCursor(m.buf).PutU32(0, v)
}
