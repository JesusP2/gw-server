package schema

import "fmt"

const (
	EquipmentSyncMinPayloadLen = 20
	EquipmentSyncAckPayloadLen = 36

	equipmentSyncSlotOffset       = 12
	equipmentSyncItemOffset       = 16
	equipmentSyncTokenOffset      = 20
	equipmentSyncAckMarkerOffset  = 28
	equipmentSyncAckSessionOffset = 32
)

// EquipmentSync is a mutable typed view over 0x2748 payload bytes.
// It keeps unknown fields in-place and only touches known offsets.
type EquipmentSync struct {
	buf []byte
}

func WrapEquipmentSync(payload []byte) (EquipmentSync, error) {
	if len(payload) < EquipmentSyncMinPayloadLen {
		return EquipmentSync{}, fmt.Errorf("0x2748 payload too short: got=%d want>=%d", len(payload), EquipmentSyncMinPayloadLen)
	}
	return EquipmentSync{buf: payload}, nil
}

func NewEquipmentSyncPayload(size int) EquipmentSync {
	if size < EquipmentSyncAckPayloadLen {
		size = EquipmentSyncAckPayloadLen
	}
	return EquipmentSync{buf: make([]byte, size)}
}

func (m EquipmentSync) Bytes() []byte {
	return m.buf
}

func (m EquipmentSync) Len() int {
	return len(m.buf)
}

func (m *EquipmentSync) EnsureLen(size int) {
	if size <= len(m.buf) {
		return
	}
	next := make([]byte, size)
	copy(next, m.buf)
	m.buf = next
}

func (m EquipmentSync) Slot() int {
	v, err := NewCursor(m.buf).U32(equipmentSyncSlotOffset)
	if err != nil {
		return 0
	}
	return int(v)
}

func (m *EquipmentSync) SetSlot(slot int) {
	if slot < 0 {
		slot = 0
	}
	if err := NewCursor(m.buf).PutU32(equipmentSyncSlotOffset, uint32(slot)); err != nil {
		return
	}
}

func (m EquipmentSync) ItemRaw() uint32 {
	v, err := NewCursor(m.buf).U32(equipmentSyncItemOffset)
	if err != nil {
		return 0
	}
	return v
}

func (m *EquipmentSync) SetItemRaw(raw uint32) {
	_ = NewCursor(m.buf).PutU32(equipmentSyncItemOffset, raw)
}

func (m EquipmentSync) ItemID() int {
	raw := m.ItemRaw()
	if raw == ^uint32(0) {
		return 0
	}
	return int(raw)
}

func (m *EquipmentSync) SetItemID(itemID int) {
	if itemID <= 0 {
		_ = NewCursor(m.buf).PutU32(equipmentSyncItemOffset, ^uint32(0))
		return
	}
	_ = NewCursor(m.buf).PutU32(equipmentSyncItemOffset, uint32(itemID))
}

func (m EquipmentSync) Token() uint32 {
	v, err := NewCursor(m.buf).U32(equipmentSyncTokenOffset)
	if err != nil {
		return 0
	}
	return v
}

func (m *EquipmentSync) SetToken(token uint32) {
	_ = NewCursor(m.buf).PutU32(equipmentSyncTokenOffset, token)
}

func (m EquipmentSync) AckMarker() (uint32, bool) {
	if len(m.buf) < equipmentSyncAckMarkerOffset+4 {
		return 0, false
	}
	v, err := NewCursor(m.buf).U32(equipmentSyncAckMarkerOffset)
	if err != nil {
		return 0, false
	}
	return v, true
}

func (m EquipmentSync) AckSession() (uint32, bool) {
	if len(m.buf) < equipmentSyncAckSessionOffset+4 {
		return 0, false
	}
	v, err := NewCursor(m.buf).U32(equipmentSyncAckSessionOffset)
	if err != nil {
		return 0, false
	}
	return v, true
}

func (m *EquipmentSync) SetAck(marker uint32, session uint32) {
	m.EnsureLen(EquipmentSyncAckPayloadLen)
	_ = NewCursor(m.buf).PutU32(equipmentSyncAckMarkerOffset, marker)
	_ = NewCursor(m.buf).PutU32(equipmentSyncAckSessionOffset, session)
}
