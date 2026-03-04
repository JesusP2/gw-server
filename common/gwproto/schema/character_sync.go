package schema

import "fmt"

const CharacterSyncMoveHintMinPayloadLen = 12

type CharacterSync struct {
	buf []byte
}

func WrapCharacterSync(payload []byte) (CharacterSync, error) {
	if len(payload) < CharacterSyncMoveHintMinPayloadLen {
		return CharacterSync{}, fmt.Errorf("0x2744 payload too short: got=%d want>=%d", len(payload), CharacterSyncMoveHintMinPayloadLen)
	}
	return CharacterSync{buf: payload}, nil
}

func (m CharacterSync) RequestKind() uint32 {
	v, err := NewCursor(m.buf).U32(0)
	if err != nil {
		return 0
	}
	return v
}

func (m CharacterSync) RequestWordA() uint32 {
	v, err := NewCursor(m.buf).U32(4)
	if err != nil {
		return 0
	}
	return v
}

func (m CharacterSync) RequestWordB() uint32 {
	v, err := NewCursor(m.buf).U32(8)
	if err != nil {
		return 0
	}
	return v
}

// MoveHint decodes the move hint layout used by inventory-drag follow-up flows.
func (m CharacterSync) MoveHint() (fromSlot int, toSlot int, ok bool) {
	if len(m.buf) < CharacterSyncMoveHintMinPayloadLen {
		return -1, -1, false
	}
	if m.RequestKind() != 0 {
		return -1, -1, false
	}
	from, err := NewCursor(m.buf).I16(6)
	if err != nil {
		return -1, -1, false
	}
	to, err := NewCursor(m.buf).I16(10)
	if err != nil {
		return -1, -1, false
	}
	fromSlot = int(from)
	toSlot = int(to)
	if toSlot < 0 {
		return fromSlot, toSlot, false
	}
	return fromSlot, toSlot, true
}
