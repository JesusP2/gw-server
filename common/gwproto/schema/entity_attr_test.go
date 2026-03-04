package schema

import "testing"

func TestEntityAttrSetters(t *testing.T) {
	msg := NewEntityAttrPayload()
	msg.SetEntityID(10525)
	msg.SetState(1)

	if got := msg.EntityID(); got != 10525 {
		t.Fatalf("entity mismatch: got %d want 10525", got)
	}
	if got := msg.State(); got != 1 {
		t.Fatalf("state mismatch: got %d want 1", got)
	}
}
