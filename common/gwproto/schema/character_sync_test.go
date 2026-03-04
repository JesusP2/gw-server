package schema

import (
	"encoding/binary"
	"testing"
)

func TestCharacterSyncMoveHint(t *testing.T) {
	payload := make([]byte, 12)
	binary.LittleEndian.PutUint32(payload[0:4], 0)
	binary.LittleEndian.PutUint16(payload[6:8], uint16(3))
	binary.LittleEndian.PutUint16(payload[10:12], uint16(9))

	msg, err := WrapCharacterSync(payload)
	if err != nil {
		t.Fatalf("wrap 0x2744: %v", err)
	}
	from, to, ok := msg.MoveHint()
	if !ok {
		t.Fatalf("expected move hint")
	}
	if from != 3 || to != 9 {
		t.Fatalf("move hint mismatch: got from=%d to=%d", from, to)
	}
}

func TestCharacterSyncMoveHintRejectsNonZeroKind(t *testing.T) {
	payload := make([]byte, 12)
	binary.LittleEndian.PutUint32(payload[0:4], 0x458)
	msg, err := WrapCharacterSync(payload)
	if err != nil {
		t.Fatalf("wrap 0x2744: %v", err)
	}
	if _, _, ok := msg.MoveHint(); ok {
		t.Fatalf("expected non-zero kind to reject move hint")
	}
}
