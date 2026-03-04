package schema

import "fmt"

const (
	NPCEntityDataPayloadLen  = 884
	NPCEntitySlotCount       = 12
	NPCEntitySlotSpan        = 72
	NPCEntityBaseOffset      = 20
	NPCEntityStyleOffset     = 24
	NPCEntityAnchorOffset    = 64
	NPCEntitySlotsTotalCount = 24
)

type NPCEntitySlot struct {
	EntityID uint32
	Style    [4]byte
	Anchor   uint64
}

type NPCEntityData struct {
	SelfEntityID uint32
	GroupCount   uint32
	GroupIndex   byte
	SlotStart    byte
	Slots        [NPCEntitySlotCount]NPCEntitySlot
}

func NewNPCEntityData(selfEntityID uint32, groupCount uint32, groupIndex byte, slotStart byte) NPCEntityData {
	msg := NPCEntityData{
		SelfEntityID: selfEntityID,
		GroupCount:   groupCount,
		GroupIndex:   groupIndex,
		SlotStart:    slotStart,
	}
	for i := range msg.Slots {
		msg.Slots[i] = NPCEntitySlot{
			EntityID: ^uint32(0),
			Style:    [4]byte{0x01, 0x01, 0x00, 0x01},
			Anchor:   ^uint64(0),
		}
	}
	return msg
}

func DecodeNPCEntityData(payload []byte) (NPCEntityData, error) {
	if len(payload) != NPCEntityDataPayloadLen {
		return NPCEntityData{}, fmt.Errorf("0x2731 payload len mismatch: got=%d want=%d", len(payload), NPCEntityDataPayloadLen)
	}
	cur := NewCursor(payload)
	selfEntityID, err := cur.U32(0)
	if err != nil {
		return NPCEntityData{}, err
	}
	groupCount, err := cur.U32(4)
	if err != nil {
		return NPCEntityData{}, err
	}
	groupIndex, err := cur.U8(12)
	if err != nil {
		return NPCEntityData{}, err
	}
	slotStart, err := cur.U8(13)
	if err != nil {
		return NPCEntityData{}, err
	}
	out := NewNPCEntityData(selfEntityID, groupCount, groupIndex, slotStart)
	for i := 0; i < NPCEntitySlotCount; i++ {
		slotOff := NPCEntityBaseOffset + i*NPCEntitySlotSpan
		entityID, err := cur.U32(slotOff)
		if err != nil {
			return NPCEntityData{}, err
		}
		style, err := cur.Slice(slotOff+NPCEntityStyleOffset, 4)
		if err != nil {
			return NPCEntityData{}, err
		}
		anchor, err := cur.U64(slotOff + NPCEntityAnchorOffset)
		if err != nil {
			return NPCEntityData{}, err
		}
		out.Slots[i] = NPCEntitySlot{
			EntityID: entityID,
			Style:    [4]byte{style[0], style[1], style[2], style[3]},
			Anchor:   anchor,
		}
	}
	return out, nil
}

func (m NPCEntityData) Encode() []byte {
	payload := make([]byte, NPCEntityDataPayloadLen)
	cur := NewCursor(payload)
	_ = cur.PutU32(0, m.SelfEntityID)
	_ = cur.PutU32(4, m.GroupCount)
	_ = cur.PutU8(12, m.GroupIndex)
	_ = cur.PutU8(13, m.SlotStart)
	_ = cur.PutU8(14, 0x58)

	for i := 0; i < NPCEntitySlotCount; i++ {
		slotOff := NPCEntityBaseOffset + i*NPCEntitySlotSpan
		slot := m.Slots[i]
		_ = cur.PutU32(slotOff, slot.EntityID)

		// Legacy packet shape defaults.
		fillByte(payload, slotOff+4, slotOff+24, 0xFF)
		copy(payload[slotOff+NPCEntityStyleOffset:slotOff+NPCEntityStyleOffset+4], slot.Style[:])
		fillByte(payload, slotOff+28, slotOff+64, 0x00)
		_ = cur.PutU64(slotOff+NPCEntityAnchorOffset, slot.Anchor)
	}
	return payload
}

func fillByte(dst []byte, start int, end int, v byte) {
	if start < 0 {
		start = 0
	}
	if end > len(dst) {
		end = len(dst)
	}
	if start >= end {
		return
	}
	for i := start; i < end; i++ {
		dst[i] = v
	}
}
