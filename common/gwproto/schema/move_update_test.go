package schema

import "testing"

func TestMoveUpdateReadWritePrefix(t *testing.T) {
	payload := make([]byte, 24)
	msg, err := WrapMoveUpdate(payload)
	if err != nil {
		t.Fatalf("wrap move update: %v", err)
	}

	msg.SetEntityID(1112)
	msg.SetXBits(0x41200000)
	msg.SetYBits(0xC2480000)
	msg.SetZBits(0x3F800000)

	if got := msg.EntityID(); got != 1112 {
		t.Fatalf("entity mismatch: got %d want 1112", got)
	}
	if got := msg.XBits(); got != 0x41200000 {
		t.Fatalf("x mismatch: got 0x%08X", got)
	}
	if got := msg.YBits(); got != 0xC2480000 {
		t.Fatalf("y mismatch: got 0x%08X", got)
	}
	if got := msg.ZBits(); got != 0x3F800000 {
		t.Fatalf("z mismatch: got 0x%08X", got)
	}
}
