package main

import (
	"encoding/binary"
	"testing"

	"godswar-game/store"
)

func TestBuildNPCVisualPayloadUsesModelName(t *testing.T) {
	npc := store.WorldNPCSpawn{
		EntityID:  10512,
		NPCKey:    "Athens_017",
		ModelName: "Athens_017_MaleSage2",
		X:         123.5,
		Y:         -77.25,
		Z:         3.5,
		Heading:   1.7,
	}

	payload := buildNPCVisualPayload(npc.EntityID, npc)
	if got := len(payload); got != 104 {
		t.Fatalf("payload len: got %d want 104", got)
	}
	if payload[0] != 0x11 || payload[1] != 0x01 || payload[2] != 0x01 {
		t.Fatalf("unexpected visual header: % X", payload[:4])
	}
	if got := binary.LittleEndian.Uint32(payload[4:8]); got != npc.EntityID {
		t.Fatalf("entity id: got %d want %d", got, npc.EntityID)
	}
	if got := binary.LittleEndian.Uint32(payload[8:12]); got != 1 {
		t.Fatalf("spawn flag: got %d want 1", got)
	}
	if got := binary.LittleEndian.Uint32(payload[20:24]); got != 1521 {
		t.Fatalf("map type: got %d want 1521", got)
	}
	if got := binary.LittleEndian.Uint32(payload[24:28]); got != mathFloat32Bits(npc.X) {
		t.Fatalf("x bits: got 0x%08X want 0x%08X", got, mathFloat32Bits(npc.X))
	}
	if got := binary.LittleEndian.Uint32(payload[28:32]); got != mathFloat32Bits(npc.Heading) {
		t.Fatalf("heading bits: got 0x%08X want 0x%08X", got, mathFloat32Bits(npc.Heading))
	}
	if got := binary.LittleEndian.Uint32(payload[32:36]); got != mathFloat32Bits(npc.Y) {
		t.Fatalf("y bits: got 0x%08X want 0x%08X", got, mathFloat32Bits(npc.Y))
	}
	if got := binary.LittleEndian.Uint32(payload[36:40]); got != mathFloat32Bits(npc.Z) {
		t.Fatalf("z bits: got 0x%08X want 0x%08X", got, mathFloat32Bits(npc.Z))
	}
	if got := trimNullTerminatedString(payload[40:]); got != npc.ModelName {
		t.Fatalf("model name: got %q want %q", got, npc.ModelName)
	}
}

func TestBuildNPCVisualPayloadFallsBackToNPCKey(t *testing.T) {
	npc := store.WorldNPCSpawn{
		EntityID: 10601,
		NPCKey:   "Athens_104",
		X:        121,
		Y:        -106,
	}
	payload := buildNPCVisualPayload(npc.EntityID, npc)
	if got := trimNullTerminatedString(payload[40:]); got != npc.NPCKey {
		t.Fatalf("fallback model key: got %q want %q", got, npc.NPCKey)
	}
}

func trimNullTerminatedString(raw []byte) string {
	end := 0
	for end < len(raw) && raw[end] != 0 {
		end++
	}
	return string(raw[:end])
}
