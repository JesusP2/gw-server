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
	// Quest position should win.
	if got[0].X != 126 || got[0].Y != -201 {
		t.Fatalf("quest coords overwritten unexpectedly: %+v", got[0])
	}
	// Heading should be enriched from scene.
	if math.Abs(float64(got[0].Heading-1.7)) > 0.0001 {
		t.Fatalf("heading not enriched: %+v", got[0])
	}

	if got[1].NPCKey != "Athens_999" || got[1].Source != "scene_npc_fallback" {
		t.Fatalf("scene fallback missing: %+v", got[1])
	}
}
