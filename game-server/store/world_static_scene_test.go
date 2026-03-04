package store

import (
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestParseNPCSpawnsFromSceneRootParsesHeading(t *testing.T) {
	root := t.TempDir()
	sceneDir := filepath.Join(root, "Scene", "Athens")
	if err := os.MkdirAll(sceneDir, 0o755); err != nil {
		t.Fatalf("mkdir scene dir: %v", err)
	}

	content := `[default]
count=2

[NPC000]
Script=Script.Athens.Athens_001
X=19.0f
Y=0.0f
Z=-32.0f
Atan2=1.7f

[NPC001]
Script=Script.Athens.Athens_002
X=4.0f
Y=0.0f
Z=-50.0f
Atan2=3.0f
`
	if err := os.WriteFile(filepath.Join(sceneDir, "NPC00.ini"), []byte(content), 0o644); err != nil {
		t.Fatalf("write NPC00.ini: %v", err)
	}

	maps := []worldMapRecord{
		{MapIndex: 0, MapID: 0, MapName: "Athens"},
	}
	templates := map[string]npcTemplateRecord{
		"Athens_001": {NPCKey: "Athens_001", DisplayName: "Athenian Civilian 1"},
		"Athens_002": {NPCKey: "Athens_002", DisplayName: "Athenian General 1"},
	}
	got := parseNPCSpawnsFromSceneRoot(filepath.Join(root, "Scene"), maps, templates)
	if len(got) != 2 {
		t.Fatalf("scene spawn count: got %d want 2", len(got))
	}
	sort.Slice(got, func(i, j int) bool {
		return got[i].NPCKey < got[j].NPCKey
	})

	if got[0].NPCKey != "Athens_001" || got[0].MapID != 0 || got[0].MapIndex != 0 {
		t.Fatalf("spawn0 identity mismatch: %+v", got[0])
	}
	if got[0].X != 19 || got[0].Y != -32 || got[0].Z != 0 {
		t.Fatalf("spawn0 position mismatch: %+v", got[0])
	}
	if math.Abs(float64(got[0].Heading-1.7)) > 0.0001 {
		t.Fatalf("spawn0 heading: got %v want 1.7", got[0].Heading)
	}
	if got[0].SpawnName != "Athenian Civilian 1" {
		t.Fatalf("spawn0 name: got %q", got[0].SpawnName)
	}

	if got[1].NPCKey != "Athens_002" || got[1].X != 4 || got[1].Y != -50 || math.Abs(float64(got[1].Heading-3)) > 0.0001 {
		t.Fatalf("spawn1 mismatch: %+v", got[1])
	}
}

func TestMergeNPCSpawnsUsingQuestCoords(t *testing.T) {
	quest := []npcSpawnRecord{
		{
			MapID: 0, MapIndex: 0, NPCKey: "Athens_020",
			X: 126, Y: -201, Z: 0, Heading: 0, Source: "quest_responder",
		},
	}
	scene := []npcSpawnRecord{
		{
			MapID: 0, MapIndex: 0, NPCKey: "Athens_020",
			X: 176, Y: -46, Z: 0, Heading: 1.7, Source: "scene_npc",
		},
		{
			MapID: 0, MapIndex: 0, NPCKey: "Athens_999",
			X: 10, Y: 20, Z: 0, Heading: 3.1, Source: "scene_npc",
		},
	}
	got := mergeNPCSpawnsUsingQuestCoords(quest, scene)
	if len(got) != 2 {
		t.Fatalf("merged count: got %d want 2", len(got))
	}
	sort.Slice(got, func(i, j int) bool {
		if got[i].NPCKey != got[j].NPCKey {
			return got[i].NPCKey < got[j].NPCKey
		}
		return got[i].Source < got[j].Source
	})

	if got[0].NPCKey != "Athens_020" {
		t.Fatalf("expected Athens_020 first, got %+v", got[0])
	}
	// Capture hint should win for keys known from remote packets.
	if math.Abs(float64(got[0].X-125.0)) > 0.01 || math.Abs(float64(got[0].Y-(-200.0))) > 0.01 {
		t.Fatalf("capture hint coords not applied: %+v", got[0])
	}
	if got[0].Source != "capture_npc_hint" {
		t.Fatalf("expected capture_npc_hint source: %+v", got[0])
	}

	if got[1].NPCKey != "Athens_999" || got[1].Source != "scene_npc_fallback" {
		t.Fatalf("scene fallback missing: %+v", got[1])
	}
}

func TestMergeNPCSpawnsUsingQuestCoordsAppliesCaptureHintToFallback(t *testing.T) {
	quest := []npcSpawnRecord{}
	scene := []npcSpawnRecord{
		{
			MapID: 0, MapIndex: 0, NPCKey: "Athens_021",
			X: 141, Y: -146, Z: 0, Heading: 3.0, Source: "scene_npc",
		},
	}
	got := mergeNPCSpawnsUsingQuestCoords(quest, scene)
	if len(got) != 1 {
		t.Fatalf("merged count: got %d want 1", len(got))
	}
	if got[0].Source != "capture_npc_hint" {
		t.Fatalf("expected capture hint source, got %+v", got[0])
	}
	// From remote capture hints (Athens_021_FemMale3 near 97,-155).
	if math.Abs(float64(got[0].X-97.0)) > 0.01 || math.Abs(float64(got[0].Y-(-155.0))) > 0.01 {
		t.Fatalf("capture hint coords not applied: %+v", got[0])
	}
}

func TestDedupeNPCSpawnsByMapAndKeyWithHintsCollapsesQuestOffsets(t *testing.T) {
	in := []npcSpawnRecord{
		{
			MapID: 0, MapIndex: 0, NPCKey: "Athens_062",
			X: 174, Y: -59, Z: 0, Heading: 0, Source: "quest_responder",
		},
		{
			MapID: 0, MapIndex: 0, NPCKey: "Athens_062",
			X: 174, Y: -58, Z: 0, Heading: 0, Source: "quest_responder",
		},
	}
	got := dedupeNPCSpawnsByMapAndKeyWithHints(in)
	if len(got) != 1 {
		t.Fatalf("expected deduped single Athens_062 entry, got %d", len(got))
	}
	if got[0].Source != "capture_npc_hint" {
		t.Fatalf("expected capture hint to win, got %+v", got[0])
	}
	// Capture hint for Athens_062 from remote packets.
	if math.Abs(float64(got[0].X-173.0)) > 0.01 || math.Abs(float64(got[0].Y-(-57.0))) > 0.01 {
		t.Fatalf("unexpected deduped coords: %+v", got[0])
	}
}

func TestAppendCaptureHintOnlyNPCSpawnsAddsMissingTemplateBackedHints(t *testing.T) {
	in := []npcSpawnRecord{
		{
			MapID: 0, MapIndex: 0, NPCKey: "Athens_020",
			X: 125, Y: -200, Z: 1.7, Heading: 0, Source: "capture_npc_hint",
		},
	}
	maps := []worldMapRecord{
		{MapIndex: 0, MapID: 0, MapName: "Athens"},
	}
	templates := map[string]npcTemplateRecord{
		"Athens_020": {NPCKey: "Athens_020", DisplayName: "Gideon"},
		"Athens_056": {NPCKey: "Athens_056", DisplayName: "Battlefield Transporter"},
		"Athens_069": {NPCKey: "Athens_069", DisplayName: "Teaching Manager"},
	}

	got := appendCaptureHintOnlyNPCSpawns(in, maps, templates)
	byKey := map[string]npcSpawnRecord{}
	for _, rec := range got {
		byKey[rec.NPCKey] = rec
	}

	if _, ok := byKey["Athens_020"]; !ok {
		t.Fatalf("expected existing Athens_020 to remain")
	}
	battlefield, ok := byKey["Athens_056"]
	if !ok {
		t.Fatalf("missing hint-only Athens_056 spawn")
	}
	if math.Abs(float64(battlefield.X-174.0)) > 0.01 || math.Abs(float64(battlefield.Y-(-39.0))) > 0.01 {
		t.Fatalf("unexpected Athens_056 coords: %+v", battlefield)
	}
	if battlefield.MapIndex != 0 || battlefield.MapID != 0 {
		t.Fatalf("unexpected Athens_056 map identity: %+v", battlefield)
	}
	if battlefield.SpawnName != "Battlefield Transporter" {
		t.Fatalf("unexpected Athens_056 spawn name: %+v", battlefield)
	}

	teacher, ok := byKey["Athens_069"]
	if !ok {
		t.Fatalf("missing hint-only Athens_069 spawn")
	}
	if math.Abs(float64(teacher.X-151.0)) > 0.01 || math.Abs(float64(teacher.Y-(-137.0))) > 0.01 {
		t.Fatalf("unexpected Athens_069 coords: %+v", teacher)
	}
	if teacher.SpawnName != "Teaching Manager" {
		t.Fatalf("unexpected Athens_069 spawn name: %+v", teacher)
	}
}

func TestDedupeNPCSpawnsByMapAndKeyWithHintsAppliesManualOverrides(t *testing.T) {
	in := []npcSpawnRecord{
		{
			MapID: 0, MapIndex: 0, NPCKey: "Athens_001",
			X: 17, Y: -33, Z: 0, Heading: 1.7, Source: "quest_responder",
		},
		{
			MapID: 0, MapIndex: 0, NPCKey: "Athens_017",
			X: 21, Y: -23, Z: 0, Heading: 1.7, Source: "quest_giver",
		},
		{
			MapID: 0, MapIndex: 0, NPCKey: "Athens_030",
			X: 165, Y: -93, Z: 0, Heading: 6.1, Source: "scene_npc_fallback",
		},
		{
			MapID: 0, MapIndex: 0, NPCKey: "Athens_038",
			X: 54, Y: -96, Z: 0, Heading: 1.7, Source: "quest_giver",
		},
	}

	got := dedupeNPCSpawnsByMapAndKeyWithHints(in)
	if len(got) != 4 {
		t.Fatalf("expected 4 records, got %d", len(got))
	}

	byKey := map[string]npcSpawnRecord{}
	for _, rec := range got {
		byKey[rec.NPCKey] = rec
	}

	meletiou := byKey["Athens_001"]
	if math.Abs(float64(meletiou.X-16.0)) > 0.01 || math.Abs(float64(meletiou.Y-(-31.0))) > 0.01 {
		t.Fatalf("Athens_001 override mismatch: %+v", meletiou)
	}
	if math.Abs(float64(meletiou.Z-1.5707964)) > 0.01 {
		t.Fatalf("Athens_001 z/facing override mismatch: %+v", meletiou)
	}
	if math.Abs(float64(meletiou.Heading-1.5707964)) > 0.01 {
		t.Fatalf("Athens_001 heading override mismatch: %+v", meletiou)
	}
	if meletiou.Source != "manual_npc_override" {
		t.Fatalf("Athens_001 source mismatch: %+v", meletiou)
	}

	europa := byKey["Athens_017"]
	if math.Abs(float64(europa.X-20.0)) > 0.01 || math.Abs(float64(europa.Y-(-21.0))) > 0.01 {
		t.Fatalf("Athens_017 override mismatch: %+v", europa)
	}
	if math.Abs(float64(europa.Z-3.1415927)) > 0.01 {
		t.Fatalf("Athens_017 z/facing override mismatch: %+v", europa)
	}
	if math.Abs(float64(europa.Heading-3.1415927)) > 0.01 {
		t.Fatalf("Athens_017 heading override mismatch: %+v", europa)
	}
	if europa.Source != "manual_npc_override" {
		t.Fatalf("Athens_017 source mismatch: %+v", europa)
	}

	instanceSupervisor := byKey["Athens_030"]
	if math.Abs(float64(instanceSupervisor.X-53.0)) > 0.01 || math.Abs(float64(instanceSupervisor.Y-(-93.0))) > 0.01 {
		t.Fatalf("Athens_030 position override mismatch: %+v", instanceSupervisor)
	}
	if instanceSupervisor.Source != "manual_npc_override" {
		t.Fatalf("Athens_030 source mismatch: %+v", instanceSupervisor)
	}

	questSupervisor := byKey["Athens_038"]
	if math.Abs(float64(questSupervisor.Z-1.7)) > 0.01 || math.Abs(float64(questSupervisor.Heading-1.7)) > 0.01 {
		t.Fatalf("Athens_038 facing override mismatch: %+v", questSupervisor)
	}
	if questSupervisor.Source != "manual_npc_override" {
		t.Fatalf("Athens_038 source mismatch: %+v", questSupervisor)
	}
}
