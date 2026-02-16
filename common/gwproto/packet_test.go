package gwproto

import (
	"encoding/binary"
	"testing"
)

func TestBuildPacket(t *testing.T) {
	p := BuildPacket(0x2711, []byte{1, 2, 3})
	if got := binary.LittleEndian.Uint16(p[0:2]); got != uint16(len(p)) {
		t.Fatalf("length header: got %d want %d", got, len(p))
	}
	if got := binary.LittleEndian.Uint16(p[2:4]); got != 0x2711 {
		t.Fatalf("msg type: got 0x%04X want 0x2711", got)
	}
}

func TestReader(t *testing.T) {
	r := &Reader{}
	p1 := BuildPacket(0x1001, []byte{0xAA})
	p2 := BuildPacket(0x1002, []byte{0xBB, 0xCC})
	stream := append(append([]byte{}, p1...), p2...)

	r.Write(stream[:len(p1)-1])
	if _, ok := r.Next(); ok {
		t.Fatalf("expected incomplete first packet")
	}
	if r.Buffered() != len(p1)-1 {
		t.Fatalf("buffered mismatch")
	}

	r.Write(stream[len(p1)-1:])
	got1, ok := r.Next()
	if !ok || got1.MsgType != 0x1001 {
		t.Fatalf("expected first packet, got ok=%v type=0x%04X", ok, got1.MsgType)
	}
	got2, ok := r.Next()
	if !ok || got2.MsgType != 0x1002 {
		t.Fatalf("expected second packet, got ok=%v type=0x%04X", ok, got2.MsgType)
	}
}

func TestReaderPeek(t *testing.T) {
	r := &Reader{}
	r.Write([]byte{1, 2, 3, 4})
	head := r.Peek(2)
	if len(head) != 2 || head[0] != 1 || head[1] != 2 {
		t.Fatalf("peek mismatch: %v", head)
	}
	head[0] = 9
	head2 := r.Peek(2)
	if head2[0] != 1 {
		t.Fatalf("peek should return a copy")
	}
}
