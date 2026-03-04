package schema

import "testing"

func TestNPCEntityDataEncodeDecode(t *testing.T) {
	msg := NewNPCEntityData(1112, 4, 0, 0)
	msg.Slots[0] = NPCEntitySlot{
		EntityID: 10525,
		Style:    [4]byte{0x01, 0x01, 0x01, 0x01},
		Anchor:   0x00064AF400000000 | 10525,
	}
	msg.Slots[1] = NPCEntitySlot{
		EntityID: 10526,
		Style:    [4]byte{0x01, 0x01, 0x00, 0x02},
		Anchor:   0x00064AF400000000 | 10526,
	}

	payload := msg.Encode()
	if len(payload) != NPCEntityDataPayloadLen {
		t.Fatalf("payload len mismatch: got %d want %d", len(payload), NPCEntityDataPayloadLen)
	}

	decoded, err := DecodeNPCEntityData(payload)
	if err != nil {
		t.Fatalf("decode 0x2731: %v", err)
	}
	if decoded.SelfEntityID != 1112 || decoded.GroupCount != 4 || decoded.GroupIndex != 0 || decoded.SlotStart != 0 {
		t.Fatalf("header mismatch: %+v", decoded)
	}
	if decoded.Slots[0].EntityID != 10525 || decoded.Slots[1].EntityID != 10526 {
		t.Fatalf("slot entity mismatch: slot0=%d slot1=%d", decoded.Slots[0].EntityID, decoded.Slots[1].EntityID)
	}
	if decoded.Slots[0].Anchor != (0x00064AF400000000 | 10525) {
		t.Fatalf("slot0 anchor mismatch: got 0x%X", decoded.Slots[0].Anchor)
	}
	if decoded.Slots[2].EntityID != ^uint32(0) {
		t.Fatalf("empty slot sentinel mismatch: got 0x%08X", decoded.Slots[2].EntityID)
	}
}
