package schema

import "testing"

func TestEquipmentDeltaDefaultsAndItemMutation(t *testing.T) {
	msg := NewEquipmentDeltaPayload()
	if got := msg.EntityID(); got != 0x458 {
		t.Fatalf("entity id mismatch: got 0x%08X want 0x00000458", got)
	}
	if got := msg.Opcode(); got != 0x35 {
		t.Fatalf("opcode mismatch: got 0x%08X want 0x00000035", got)
	}
	if got := msg.Mode(); got != 0x2 {
		t.Fatalf("mode mismatch: got 0x%08X want 0x00000002", got)
	}
	if got := msg.AnchorA(); got != 0x834 {
		t.Fatalf("anchor A mismatch: got 0x%08X want 0x00000834", got)
	}
	if got := msg.AnchorB(); got != 0x0B54 {
		t.Fatalf("anchor B mismatch: got 0x%08X want 0x00000B54", got)
	}
	if got := msg.ItemID(); got != 0 {
		t.Fatalf("item should default to 0, got %d", got)
	}

	msg.SetItemID(9001)
	if got := msg.ItemID(); got != 9001 {
		t.Fatalf("item id mismatch after set: got %d want 9001", got)
	}
	msg.SetItemID(0)
	if got := msg.ItemID(); got != 0 {
		t.Fatalf("item id mismatch after clear: got %d want 0", got)
	}
}

func TestEquipmentDeltaAckDefaults(t *testing.T) {
	msg := NewEquipmentDeltaAckPayload()
	if got := msg.EntityID(); got != 0x458 {
		t.Fatalf("ack entity id mismatch: got 0x%08X want 0x00000458", got)
	}
}
