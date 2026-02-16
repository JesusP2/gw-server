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
	p1 := BuildPacket(0x2710, []byte{0xAA})
	p2 := BuildPacket(0x2711, []byte{0xBB, 0xCC})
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
	if !ok || got1.MsgType != 0x2710 {
		t.Fatalf("expected first packet, got ok=%v type=0x%04X", ok, got1.MsgType)
	}
	got2, ok := r.Next()
	if !ok || got2.MsgType != 0x2711 {
		t.Fatalf("expected second packet, got ok=%v type=0x%04X", ok, got2.MsgType)
	}
}

func TestReaderRoutePrefixed(t *testing.T) {
	r := &Reader{}
	raw := BuildRoutePacket(0x0002, 0x2725, []byte{1, 2, 3, 4})
	r.Write(raw)

	pkt, ok := r.Next()
	if !ok {
		t.Fatalf("expected routed packet")
	}
	if !pkt.HasRoute {
		t.Fatalf("expected HasRoute")
	}
	if pkt.RouteID != 0x0002 {
		t.Fatalf("route id: got 0x%X want 0x0002", pkt.RouteID)
	}
	if pkt.MsgType != 0x2725 {
		t.Fatalf("msg type: got 0x%X want 0x2725", pkt.MsgType)
	}
}

func TestReaderResyncDropsGarbage(t *testing.T) {
	r := &Reader{StrictMsgType: true}
	garbage := []byte{0x88, 0x77}
	raw := BuildPacket(0x2715, []byte{0xAA, 0xBB})
	r.Write(append(garbage, raw...))

	pkt, ok := r.Next()
	if !ok {
		t.Fatalf("expected packet after resync")
	}
	if pkt.MsgType != 0x2715 {
		t.Fatalf("msg type: got 0x%X want 0x2715", pkt.MsgType)
	}
	if r.ResyncDrops() == 0 {
		t.Fatalf("expected resync drops > 0")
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

func TestParseCanonicalHeader(t *testing.T) {
	raw := BuildPacket(0x2710, []byte{1, 2, 3})
	length, msg, err := ParseCanonicalHeader(raw)
	if err != nil {
		t.Fatalf("ParseCanonicalHeader: %v", err)
	}
	if length != uint16(len(raw)) {
		t.Fatalf("length: got %d want %d", length, len(raw))
	}
	if msg != 0x2710 {
		t.Fatalf("msg: got 0x%X want 0x2710", msg)
	}
	if _, _, err := ParseCanonicalHeader([]byte{0x01}); err == nil {
		t.Fatalf("expected short header error")
	}
}
