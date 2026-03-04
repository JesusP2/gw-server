package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	gwschema "godswar-common/gwproto/schema"
	"godswar-game/store"
)

func loadBaselineCaptureRecords(t *testing.T) []captureRecord {
	t.Helper()
	baseCapture := filepath.Clean("../captures/baseline_20260216/capture_20260216_115942.gwpk")
	if _, err := os.Stat(baseCapture); err != nil {
		t.Skipf("baseline capture not found: %v", err)
	}
	recs, err := readCapture(baseCapture)
	if err != nil {
		t.Fatalf("read baseline capture: %v", err)
	}
	if len(recs) == 0 {
		t.Fatalf("baseline capture has no records")
	}
	return recs
}

func firstGamePayload(
	recs []captureRecord,
	msgType uint16,
	match func([]byte) bool,
) ([]byte, bool) {
	for _, rec := range recs {
		if rec.ConnType != connGame {
			continue
		}
		if rec.MsgType != msgType {
			continue
		}
		if match != nil && !match(rec.Payload) {
			continue
		}
		out := make([]byte, len(rec.Payload))
		copy(out, rec.Payload)
		return out, true
	}
	return nil, false
}

func firstDiffOffset(a, b []byte) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	if len(a) != len(b) {
		return n
	}
	return -1
}

func assertByteEqual(t *testing.T, got []byte, want []byte, label string) {
	t.Helper()
	if bytes.Equal(got, want) {
		return
	}
	off := firstDiffOffset(got, want)
	if off < 0 {
		off = 0
	}
	t.Fatalf("%s roundtrip mismatch at offset=%d got_len=%d want_len=%d", label, off, len(got), len(want))
}

func TestBaselineGoldenRoundtrip2748EquipmentSync(t *testing.T) {
	recs := loadBaselineCaptureRecords(t)
	orig, ok := firstGamePayload(recs, MsgEquipmentSync, func(payload []byte) bool {
		return len(payload) >= gwschema.EquipmentSyncAckPayloadLen
	})
	if !ok {
		t.Skip("baseline capture has no 0x2748 payload with ack tail")
	}

	inMsg, err := gwschema.WrapEquipmentSync(orig)
	if err != nil {
		t.Fatalf("wrap 0x2748: %v", err)
	}
	out := append([]byte(nil), orig...)
	outMsg, err := gwschema.WrapEquipmentSync(out)
	if err != nil {
		t.Fatalf("wrap 0x2748 out: %v", err)
	}
	outMsg.SetSlot(inMsg.Slot())
	outMsg.SetItemID(inMsg.ItemID())
	outMsg.SetToken(inMsg.Token())
	if marker, ok := inMsg.AckMarker(); ok {
		session, ok := inMsg.AckSession()
		if !ok {
			t.Fatalf("expected 0x2748 ack session word")
		}
		outMsg.SetAck(marker, session)
	}
	assertByteEqual(t, out, orig, "0x2748")
}

func TestBaselineGoldenRoundtrip2731NPCEntityData(t *testing.T) {
	recs := loadBaselineCaptureRecords(t)
	orig, ok := firstGamePayload(recs, MsgNPCEntityData, func(payload []byte) bool {
		return len(payload) == gwschema.NPCEntityDataPayloadLen
	})
	if !ok {
		t.Skip("baseline capture has no 0x2731 payload")
	}

	msg, err := gwschema.DecodeNPCEntityData(orig)
	if err != nil {
		t.Fatalf("decode 0x2731: %v", err)
	}
	out := msg.Encode()
	assertByteEqual(t, out, orig, "0x2731")
}

func TestBaselineGoldenRoundtrip272DNPCEntityDetail(t *testing.T) {
	recs := loadBaselineCaptureRecords(t)
	orig, ok := firstGamePayload(recs, MsgEntityData, func(payload []byte) bool {
		return len(payload) == gwschema.NPCEntityDetailPayloadLen
	})
	if !ok {
		t.Skip("baseline capture has no 0x272D payload")
	}

	inMsg, err := gwschema.WrapNPCEntityDetail(orig)
	if err != nil {
		t.Fatalf("wrap 0x272D: %v", err)
	}
	out := append([]byte(nil), orig...)
	outMsg, err := gwschema.WrapNPCEntityDetail(out)
	if err != nil {
		t.Fatalf("wrap 0x272D out: %v", err)
	}
	outMsg.SetEntityID(inMsg.EntityID())
	outMsg.SetGroupCount(inMsg.GroupCount())
	outMsg.SetTemplateHint(inMsg.TemplateHint())
	outMsg.SetStyleMarker(inMsg.StyleMarker())
	sigLo, sigHi := inMsg.Signature()
	outMsg.SetSignature(sigLo, sigHi)
	assertByteEqual(t, out, orig, "0x272D")
}

func TestBaselineGoldenRoundtrip27D9EquipmentDelta(t *testing.T) {
	recs := loadBaselineCaptureRecords(t)
	orig, ok := firstGamePayload(recs, MsgEquipmentDelta, func(payload []byte) bool {
		return len(payload) == gwschema.EquipmentDeltaPayloadLen
	})
	if !ok {
		t.Skip("baseline capture has no 0x27D9 payload")
	}

	inMsg, err := gwschema.WrapEquipmentDelta(orig)
	if err != nil {
		t.Fatalf("wrap 0x27D9: %v", err)
	}
	out := append([]byte(nil), orig...)
	outMsg, err := gwschema.WrapEquipmentDelta(out)
	if err != nil {
		t.Fatalf("wrap 0x27D9 out: %v", err)
	}
	outMsg.SetEntityID(inMsg.EntityID())
	outMsg.SetOpcode(inMsg.Opcode())
	outMsg.SetMode(inMsg.Mode())
	outMsg.SetAnchorA(inMsg.AnchorA())
	outMsg.SetAnchorB(inMsg.AnchorB())
	outMsg.SetItemID(int(inMsg.ItemID()))
	assertByteEqual(t, out, orig, "0x27D9")
}

func TestBaselineGoldenRoundtrip27DAEquipmentDeltaAck(t *testing.T) {
	recs := loadBaselineCaptureRecords(t)
	orig, ok := firstGamePayload(recs, MsgEquipmentDeltaAck, func(payload []byte) bool {
		return len(payload) == gwschema.EquipmentDeltaAckPayloadLen
	})
	if !ok {
		t.Skip("baseline capture has no 0x27DA payload")
	}

	inMsg, err := gwschema.WrapEquipmentDeltaAck(orig)
	if err != nil {
		t.Fatalf("wrap 0x27DA: %v", err)
	}
	out := append([]byte(nil), orig...)
	outMsg, err := gwschema.WrapEquipmentDeltaAck(out)
	if err != nil {
		t.Fatalf("wrap 0x27DA out: %v", err)
	}
	outMsg.SetEntityID(inMsg.EntityID())
	assertByteEqual(t, out, orig, "0x27DA")
}

func TestRuntimeBuildersUseTypedSchemaDefaults(t *testing.T) {
	tests := []struct {
		name   string
		msg    uint16
		build  func() []byte
		verify func([]byte) error
	}{
		{
			name:  "0x27D9",
			msg:   MsgEquipmentDelta,
			build: func() []byte { return buildEquipmentDeltaPayload(9001) },
			verify: func(payload []byte) error {
				msg, err := gwschema.WrapEquipmentDelta(payload)
				if err != nil {
					return err
				}
				if got := msg.ItemID(); got != 9001 {
					return fmt.Errorf("item mismatch: got=%d want=9001", got)
				}
				return nil
			},
		},
		{
			name:  "0x27DA",
			msg:   MsgEquipmentDeltaAck,
			build: buildEquipmentDeltaAckPayload,
			verify: func(payload []byte) error {
				msg, err := gwschema.WrapEquipmentDeltaAck(payload)
				if err != nil {
					return err
				}
				if got := msg.EntityID(); got != 0x458 {
					return fmt.Errorf("entity mismatch: got=0x%08X want=0x00000458", got)
				}
				return nil
			},
		},
		{
			name: "0x272D",
			msg:  MsgEntityData,
			build: func() []byte {
				return buildNPCEntityDetailPayload(10525, store.WorldNPCSpawn{
					NPCKey: "Athens_001",
					Sex:    1,
				})
			},
			verify: func(payload []byte) error {
				msg, err := gwschema.WrapNPCEntityDetail(payload)
				if err != nil {
					return err
				}
				if got := msg.EntityID(); got != 10525 {
					return fmt.Errorf("entity mismatch: got=%d want=10525", got)
				}
				return nil
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			payload := tc.build()
			if err := tc.verify(payload); err != nil {
				t.Fatalf("msg 0x%04X verify: %v", tc.msg, err)
			}
		})
	}
}
