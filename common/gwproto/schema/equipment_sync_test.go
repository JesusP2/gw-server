package schema

import "testing"

func TestEquipmentSyncWrapAndPatch(t *testing.T) {
	msg := NewEquipmentSyncPayload(36)
	msg.SetSlot(2)
	msg.SetItemID(9001)
	msg.SetToken(0x973622B1)
	msg.SetAck(0x12345678, 0x00064AF4)

	if got := msg.Slot(); got != 2 {
		t.Fatalf("slot mismatch: got %d want 2", got)
	}
	if got := msg.ItemID(); got != 9001 {
		t.Fatalf("item id mismatch: got %d want 9001", got)
	}
	if got := msg.Token(); got != 0x973622B1 {
		t.Fatalf("token mismatch: got 0x%08X want 0x973622B1", got)
	}
	if got, ok := msg.AckMarker(); !ok || got != 0x12345678 {
		t.Fatalf("ack marker mismatch: got=0x%08X ok=%v", got, ok)
	}
	if got, ok := msg.AckSession(); !ok || got != 0x00064AF4 {
		t.Fatalf("ack session mismatch: got=0x%08X ok=%v", got, ok)
	}
}

func TestEquipmentSyncEmptyMarkerRoundtrip(t *testing.T) {
	msg := NewEquipmentSyncPayload(36)
	msg.SetSlot(7)
	msg.SetItemID(0)

	if got := msg.ItemRaw(); got != ^uint32(0) {
		t.Fatalf("empty marker mismatch: got 0x%08X want 0xFFFFFFFF", got)
	}
	if got := msg.ItemID(); got != 0 {
		t.Fatalf("item id mismatch: got %d want 0", got)
	}
}
