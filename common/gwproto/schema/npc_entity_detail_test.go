package schema

import "testing"

func TestNPCEntityDetailDefaultsAndSetters(t *testing.T) {
	msg := NewNPCEntityDetailPayload()
	msg.SetEntityID(10525)
	msg.SetTemplateHint(0x1036)

	if got := msg.EntityID(); got != 10525 {
		t.Fatalf("entity id mismatch: got %d want 10525", got)
	}
	if got := msg.GroupCount(); got != 1 {
		t.Fatalf("group count mismatch: got %d want 1", got)
	}
	if got := msg.TemplateHint(); got != 0x1036 {
		t.Fatalf("template hint mismatch: got 0x%08X want 0x00001036", got)
	}
	if got := msg.StyleMarker(); got != 0x01000101 {
		t.Fatalf("style marker mismatch: got 0x%08X want 0x01000101", got)
	}
	lo, hi := msg.Signature()
	if lo != 0xC61508BF || hi != 0x00064AF4 {
		t.Fatalf("signature mismatch: got lo=0x%08X hi=0x%08X", lo, hi)
	}

	raw := msg.Bytes()
	if len(raw) != NPCEntityDetailPayloadLen {
		t.Fatalf("payload len mismatch: got %d want %d", len(raw), NPCEntityDetailPayloadLen)
	}
	for i := 12; i < 32; i++ {
		if raw[i] != 0xFF {
			t.Fatalf("mask byte mismatch at %d: got 0x%02X want 0xFF", i, raw[i])
		}
	}
}
