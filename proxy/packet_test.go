package main

import (
	"encoding/binary"
	"testing"
)

func buildTestPacket(msgType uint16, payload []byte) []byte {
	buf := make([]byte, HeaderSize+len(payload))
	binary.LittleEndian.PutUint16(buf[0:2], uint16(len(buf)))
	binary.LittleEndian.PutUint16(buf[2:4], msgType)
	copy(buf[4:], payload)
	return buf
}

func buildRoutedTestPacket(routeID uint16, msgType uint16, payload []byte) []byte {
	buf := make([]byte, 2+HeaderSize+len(payload))
	binary.LittleEndian.PutUint16(buf[0:2], routeID)
	binary.LittleEndian.PutUint16(buf[2:4], uint16(HeaderSize+len(payload)))
	binary.LittleEndian.PutUint16(buf[4:6], msgType)
	copy(buf[6:], payload)
	return buf
}

func TestPacketName(t *testing.T) {
	p := &Packet{MsgType: 0x2711}
	if got := p.Name(); got != "AUTH_GAME_REDIRECT" {
		t.Fatalf("known msg name: got %q", got)
	}

	p.MsgType = 0xFFFF
	if got := p.Name(); got != "UNKNOWN_FFFF" {
		t.Fatalf("unknown msg name: got %q want %q", got, "UNKNOWN_FFFF")
	}
}

func TestPacketReaderSingleAndBuffered(t *testing.T) {
	pr := &PacketReader{}
	raw := buildTestPacket(0x2711, []byte{1, 2, 3})
	pr.Write(raw)

	if pr.Buffered() != len(raw) {
		t.Fatalf("buffered bytes: got %d want %d", pr.Buffered(), len(raw))
	}

	pkt, ok := pr.Next()
	if !ok {
		t.Fatalf("expected one packet")
	}
	if pkt.MsgType != 0x2711 || pkt.Length != uint16(len(raw)) {
		t.Fatalf("unexpected packet decoded: %+v", pkt)
	}
	if pr.Buffered() != 0 {
		t.Fatalf("expected empty buffer after read, got %d", pr.Buffered())
	}
}

func TestPacketReaderFragmentedAndMultiple(t *testing.T) {
	p1 := buildTestPacket(0x2711, []byte{0xAA})
	p2 := buildTestPacket(0x2712, []byte{0xBB, 0xCC})
	stream := append(append([]byte{}, p1...), p2...)

	pr := &PacketReader{}
	pr.Write(stream[:2])
	if _, ok := pr.Next(); ok {
		t.Fatalf("packet should be incomplete after first fragment")
	}

	pr.Write(stream[2 : len(p1)-1])
	if _, ok := pr.Next(); ok {
		t.Fatalf("packet should still be incomplete")
	}

	pr.Write(stream[len(p1)-1:])
	first, ok := pr.Next()
	if !ok || first.MsgType != 0x2711 {
		t.Fatalf("expected first packet, ok=%v pkt=%+v", ok, first)
	}
	second, ok := pr.Next()
	if !ok || second.MsgType != 0x2712 {
		t.Fatalf("expected second packet, ok=%v pkt=%+v", ok, second)
	}
}

func TestPacketReaderRejectsInvalidLength(t *testing.T) {
	pr := &PacketReader{}

	tooSmall := []byte{0x03, 0x00, 0x00, 0x00}
	pr.Write(tooSmall)
	if _, ok := pr.Next(); ok {
		t.Fatalf("expected invalid too-small length to fail")
	}

	pr = &PacketReader{}
	tooLarge := make([]byte, 4)
	binary.LittleEndian.PutUint16(tooLarge[0:2], MaxPacketSize+1)
	pr.Write(tooLarge)
	if _, ok := pr.Next(); ok {
		t.Fatalf("expected invalid too-large length to fail")
	}
}

func TestPacketReaderRoutePrefixed(t *testing.T) {
	pr := &PacketReader{}
	raw := buildRoutedTestPacket(0x0002, 0x2725, []byte{1, 2, 3, 4})
	pr.Write(raw)

	pkt, ok := pr.Next()
	if !ok {
		t.Fatalf("expected routed packet")
	}
	if !pkt.HasRoute {
		t.Fatalf("expected routed flag")
	}
	if pkt.RouteID != 0x0002 {
		t.Fatalf("route id: got 0x%X want 0x0002", pkt.RouteID)
	}
	if pkt.MsgType != 0x2725 {
		t.Fatalf("msg type: got 0x%X want 0x2725", pkt.MsgType)
	}
	if len(pkt.Payload) != 4 {
		t.Fatalf("payload len: got %d want 4", len(pkt.Payload))
	}
}

func TestPacketReaderResyncDropsGarbage(t *testing.T) {
	pr := &PacketReader{}
	garbage := []byte{0x88, 0x77}
	raw := buildTestPacket(0x2715, []byte{0xAA, 0xBB})
	pr.Write(append(garbage, raw...))

	pkt, ok := pr.Next()
	if !ok {
		t.Fatalf("expected packet after resync")
	}
	if pkt.MsgType != 0x2715 {
		t.Fatalf("msg type: got 0x%X want 0x2715", pkt.MsgType)
	}
	if pr.ResyncDrops() == 0 {
		t.Fatalf("expected resync drops > 0")
	}
}
