package schema

import "testing"

func TestCoreStateASetters(t *testing.T) {
	msg := NewCoreStateAPayload()
	msg.SetEntityID(1112)
	msg.SetHP(100)
	msg.SetMP(50)

	if got := msg.EntityID(); got != 1112 {
		t.Fatalf("entity mismatch: got %d want 1112", got)
	}
	if got := msg.HP(); got != 100 {
		t.Fatalf("hp mismatch: got %d want 100", got)
	}
	if got := msg.MP(); got != 50 {
		t.Fatalf("mp mismatch: got %d want 50", got)
	}
}

func TestCoreStateBSetters(t *testing.T) {
	msg := NewCoreStateBPayload()
	msg.SetXBits(0x3F800000)
	msg.SetYBits(0x40000000)
	msg.SetZBits(0x40400000)

	if got := msg.XBits(); got != 0x3F800000 {
		t.Fatalf("x mismatch: got 0x%08X want 0x3F800000", got)
	}
	if got := msg.YBits(); got != 0x40000000 {
		t.Fatalf("y mismatch: got 0x%08X want 0x40000000", got)
	}
	if got := msg.ZBits(); got != 0x40400000 {
		t.Fatalf("z mismatch: got 0x%08X want 0x40400000", got)
	}
}

func TestCoreStateCSetters(t *testing.T) {
	msg := NewCoreStateCPayload()
	msg.SetValueA(1)
	msg.SetValueB(2)
	msg.SetValueC(3)

	if got := msg.ValueA(); got != 1 {
		t.Fatalf("a mismatch: got %d want 1", got)
	}
	if got := msg.ValueB(); got != 2 {
		t.Fatalf("b mismatch: got %d want 2", got)
	}
	if got := msg.ValueC(); got != 3 {
		t.Fatalf("c mismatch: got %d want 3", got)
	}
}
