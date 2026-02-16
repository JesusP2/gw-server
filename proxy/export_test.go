package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func TestExportCaptureJSONIncludesRouteAndSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture.gwpk")
	rec, err := NewRecorder(path)
	if err != nil {
		t.Fatalf("NewRecorder: %v", err)
	}
	rec.Record(&Packet{MsgType: 0x0001, Payload: []byte{1, 2, 3}}, true, "AUTH")
	rec.Record(&Packet{MsgType: 0x2725, RouteID: 0x0002, HasRoute: true, Payload: []byte{9, 8}}, false, "GAME")
	if err := rec.Close(); err != nil {
		t.Fatalf("Close recorder: %v", err)
	}

	raw, err := exportCaptureJSON(path)
	if err != nil {
		t.Fatalf("exportCaptureJSON: %v", err)
	}

	var out []packetJSONRecord
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal export json: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("record count: got %d want 2", len(out))
	}
	if out[0].MsgTypeHex != "0x0001" || out[0].Size != 7 || out[0].HasRoute {
		t.Fatalf("first record mismatch: %+v", out[0])
	}
	if out[1].MsgTypeHex != "0x2725" || !out[1].HasRoute || out[1].RouteID != 0x0002 || out[1].Size != 6 {
		t.Fatalf("second record mismatch: %+v", out[1])
	}
}

func TestExportRawCaptureJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture.gwraw")
	rec, err := NewRawRecorder(path)
	if err != nil {
		t.Fatalf("NewRawRecorder: %v", err)
	}
	rec.RecordChunk([]byte{0xAA, 0xBB}, true, "AUTH")
	rec.RecordChunk([]byte{0x01, 0x02, 0x03}, false, "GAME")
	if err := rec.Close(); err != nil {
		t.Fatalf("Close raw recorder: %v", err)
	}

	raw, err := exportRawCaptureJSON(path)
	if err != nil {
		t.Fatalf("exportRawCaptureJSON: %v", err)
	}

	var out []rawJSONRecord
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal raw export json: %v", err)
	}
	if len(out) != 2 {
		t.Fatalf("record count: got %d want 2", len(out))
	}
	if out[0].Direction != "C2S" || out[0].Size != 2 {
		t.Fatalf("first raw record mismatch: %+v", out[0])
	}
	if out[1].Direction != "S2C" || out[1].Size != 3 {
		t.Fatalf("second raw record mismatch: %+v", out[1])
	}
}

func TestBuildTimelineMergesNearbyEvents(t *testing.T) {
	base := time.Unix(0, 0)
	records := []captureRecord{
		{Timestamp: base, MsgType: 0x0001, ConnType: ConnAuth, Direction: DirC2S},
		{Timestamp: base.Add(1 * time.Second), MsgType: 0x0003, ConnType: ConnAuth, Direction: DirS2C},
		{Timestamp: base.Add(5 * time.Second), MsgType: 0x272A, ConnType: ConnGame, Direction: DirC2S},
		{Timestamp: base.Add(6 * time.Second), MsgType: 0x273D, ConnType: ConnGame, Direction: DirS2C},
	}

	out := buildTimeline(records)
	if len(out) != 2 {
		t.Fatalf("timeline event count: got %d want 2", len(out))
	}
	if out[0].Event != "auth_handshake" || out[0].PacketCount != 2 {
		t.Fatalf("auth timeline event mismatch: %+v", out[0])
	}
	if out[1].Event != "combat" || out[1].PacketCount != 2 {
		t.Fatalf("combat timeline event mismatch: %+v", out[1])
	}
}

func TestBuildProtocolCatalogConfidence(t *testing.T) {
	records := make([]captureRecord, 0, 12)
	for i := 0; i < 10; i++ {
		d := DirC2S
		if i%2 == 0 {
			d = DirS2C
		}
		records = append(records, captureRecord{MsgType: 0x2710, Direction: d, ConnType: ConnGame, Payload: []byte{1}})
	}
	records = append(records,
		captureRecord{MsgType: 0xF123, Direction: DirC2S, ConnType: ConnGame},
		captureRecord{MsgType: 0xF123, Direction: DirS2C, ConnType: ConnGame},
	)

	cat := buildProtocolCatalog("test", records)
	if len(cat.Entries) != 2 {
		t.Fatalf("catalog entries: got %d want 2", len(cat.Entries))
	}

	var known, unknown protocolCatalogEntry
	for _, e := range cat.Entries {
		if e.MsgType == 0x2710 {
			known = e
		}
		if e.MsgType == 0xF123 {
			unknown = e
		}
	}

	if known.Confidence != "high" {
		t.Fatalf("known confidence: got %q want %q", known.Confidence, "high")
	}
	if unknown.Confidence != "low" {
		t.Fatalf("unknown confidence: got %q want %q", unknown.Confidence, "low")
	}
}

func TestAnalyzeCapture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "capture.gwpk")
	rec, err := NewRecorder(path)
	if err != nil {
		t.Fatalf("NewRecorder: %v", err)
	}
	rec.Record(&Packet{MsgType: 0x2710, Payload: []byte{1, 2}}, true, "GAME")
	time.Sleep(2 * time.Millisecond)
	rec.Record(&Packet{MsgType: 0xF123, Payload: []byte{1, 2, 3}}, false, "GAME")
	if err := rec.Close(); err != nil {
		t.Fatalf("Close recorder: %v", err)
	}

	logPath := filepath.Join(t.TempDir(), "proxy.log")
	if err := os.WriteFile(logPath, []byte("a parser resync dropped 7 bytes\nb parser resync dropped 5 bytes\n"), 0o644); err != nil {
		t.Fatalf("write log: %v", err)
	}

	report, err := analyzeCapture(path, logPath)
	if err != nil {
		t.Fatalf("analyzeCapture: %v", err)
	}
	if report.Packets != 2 {
		t.Fatalf("packets: got %d want 2", report.Packets)
	}
	if report.UnknownCount != 1 {
		t.Fatalf("unknown count: got %d want 1", report.UnknownCount)
	}
	if report.ResyncDropsFromLogs != 12 {
		t.Fatalf("resync drops: got %d want 12", report.ResyncDropsFromLogs)
	}
}

type baselineExportGolden struct {
	Packets            int    `json:"packets"`
	UnknownCount       int    `json:"unknown_count"`
	FirstPacket        string `json:"first_packet"`
	LastPacket         string `json:"last_packet"`
	TimelineEventCount int    `json:"timeline_event_count"`
	CatalogEntryCount  int    `json:"catalog_entry_count"`
	TopCatalogMessage  string `json:"top_catalog_message"`
	TopCatalogCount    int    `json:"top_catalog_count"`
}

func TestBaselineExportGolden(t *testing.T) {
	baseCapture := filepath.Clean("../captures/baseline_20260216/capture_20260216_115942.gwpk")
	if _, err := os.Stat(baseCapture); err != nil {
		t.Skipf("baseline capture not found: %v", err)
	}

	expRaw, err := exportCaptureJSON(baseCapture)
	if err != nil {
		t.Fatalf("exportCaptureJSON baseline: %v", err)
	}
	var packets []packetJSONRecord
	if err := json.Unmarshal(expRaw, &packets); err != nil {
		t.Fatalf("unmarshal exported packets: %v", err)
	}
	if len(packets) == 0 {
		t.Fatalf("baseline export has no packets")
	}

	timelineRaw, err := exportTimelineJSON(baseCapture)
	if err != nil {
		t.Fatalf("exportTimelineJSON baseline: %v", err)
	}
	var timeline []timelineEvent
	if err := json.Unmarshal(timelineRaw, &timeline); err != nil {
		t.Fatalf("unmarshal timeline: %v", err)
	}

	catalogRaw, err := exportProtocolCatalogJSON(baseCapture)
	if err != nil {
		t.Fatalf("exportProtocolCatalogJSON baseline: %v", err)
	}
	var catalog protocolCatalog
	if err := json.Unmarshal(catalogRaw, &catalog); err != nil {
		t.Fatalf("unmarshal catalog: %v", err)
	}

	report, err := analyzeCapture(baseCapture, "")
	if err != nil {
		t.Fatalf("analyzeCapture baseline: %v", err)
	}

	sort.Slice(catalog.Entries, func(i, j int) bool {
		if catalog.Entries[i].Count == catalog.Entries[j].Count {
			return catalog.Entries[i].MsgType < catalog.Entries[j].MsgType
		}
		return catalog.Entries[i].Count > catalog.Entries[j].Count
	})

	got := baselineExportGolden{
		Packets:            report.Packets,
		UnknownCount:       report.UnknownCount,
		FirstPacket:        packets[0].MsgTypeHex + " " + packets[0].MsgName,
		LastPacket:         packets[len(packets)-1].MsgTypeHex + " " + packets[len(packets)-1].MsgName,
		TimelineEventCount: len(timeline),
		CatalogEntryCount:  len(catalog.Entries),
		TopCatalogMessage:  catalog.Entries[0].MsgTypeHex + " " + catalog.Entries[0].Name,
		TopCatalogCount:    catalog.Entries[0].Count,
	}

	goldenPath := filepath.Join("testdata", "baseline_export_golden.json")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		payload, err := json.MarshalIndent(got, "", "  ")
		if err != nil {
			t.Fatalf("marshal golden: %v", err)
		}
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatalf("mkdir golden dir: %v", err)
		}
		if err := os.WriteFile(goldenPath, append(payload, '\n'), 0o644); err != nil {
			t.Fatalf("write golden: %v", err)
		}
	}

	rawGolden, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("read golden file %s: %v", goldenPath, err)
	}
	var want baselineExportGolden
	if err := json.Unmarshal(rawGolden, &want); err != nil {
		t.Fatalf("unmarshal golden: %v", err)
	}
	if got != want {
		t.Fatalf("baseline export summary mismatch:\n got:  %+v\n want: %+v", got, want)
	}
}
