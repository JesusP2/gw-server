package main

import (
	"encoding/binary"
	"testing"
)

func TestProbeSignalsSlotClear_LegacyLayout(t *testing.T) {
	payload := make([]byte, 52)
	binary.LittleEndian.PutUint32(payload[4:8], 2)
	binary.LittleEndian.PutUint32(payload[8:12], ^uint32(3))
	binary.LittleEndian.PutUint32(payload[12:16], ^uint32(0))
	binary.LittleEndian.PutUint32(payload[16:20], 0x01010101)
	binary.LittleEndian.PutUint32(payload[20:24], 0)
	binary.LittleEndian.PutUint32(payload[24:28], 0)
	if !probeSignalsSlotClear(payload) {
		t.Fatalf("expected legacy clear layout to be detected")
	}
}

func TestProbeSignalsSlotClear_ShiftedLiveLayout(t *testing.T) {
	payload := make([]byte, 52)
	binary.LittleEndian.PutUint32(payload[4:8], 2)
	binary.LittleEndian.PutUint32(payload[8:12], ^uint32(3))
	binary.LittleEndian.PutUint32(payload[12:16], ^uint32(0))
	binary.LittleEndian.PutUint32(payload[16:20], ^uint32(0))
	binary.LittleEndian.PutUint32(payload[20:24], 0x01010101)
	binary.LittleEndian.PutUint32(payload[24:28], 0)
	if !probeSignalsSlotClear(payload) {
		t.Fatalf("expected shifted clear layout to be detected")
	}
}

func TestProbeSignalsSlotClear_PositiveProbeIsNotClear(t *testing.T) {
	payload := make([]byte, 52)
	binary.LittleEndian.PutUint32(payload[4:8], 1)
	binary.LittleEndian.PutUint32(payload[8:12], 0x578)
	binary.LittleEndian.PutUint32(payload[12:16], 1)
	binary.LittleEndian.PutUint32(payload[16:20], 1)
	binary.LittleEndian.PutUint32(payload[20:24], 1)
	binary.LittleEndian.PutUint32(payload[24:28], 1)
	if probeSignalsSlotClear(payload) {
		t.Fatalf("did not expect positive probe to match clear layout")
	}
}
