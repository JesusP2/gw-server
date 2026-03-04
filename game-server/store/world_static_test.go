package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func findClientRootForTest(t *testing.T) string {
	t.Helper()
	candidates := []string{
		"../../../../",
		"../../../",
		"../../",
		"../",
		".",
	}
	for _, rel := range candidates {
		p, err := filepath.Abs(rel)
		if err != nil {
			continue
		}
		if st, err := os.Stat(filepath.Join(p, "Localization")); err == nil && st.IsDir() {
			return p
		}
	}
	t.Fatalf("failed to find client root with Localization/ from cwd")
	return ""
}

func TestEnsureWorldStaticDataImportsAndQueries(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	root := findClientRootForTest(t)
	summary, err := s.EnsureWorldStaticData(ctx, root)
	if err != nil {
		t.Fatalf("EnsureWorldStaticData: %v", err)
	}
	if summary.Maps < 50 {
		t.Fatalf("expected many maps, got %d", summary.Maps)
	}
	if summary.NPCTemplates == 0 || summary.NPCSpawns == 0 {
		t.Fatalf("expected npc templates/spawns, got templates=%d spawns=%d", summary.NPCTemplates, summary.NPCSpawns)
	}
	if summary.MobTemplates == 0 || summary.MobSpawns == 0 {
		t.Fatalf("expected mob templates/spawns, got templates=%d spawns=%d", summary.MobTemplates, summary.MobSpawns)
	}

	mapIDs, err := s.ListOpenViewMapIDs(ctx)
	if err != nil {
		t.Fatalf("ListOpenViewMapIDs: %v", err)
	}
	if len(mapIDs) == 0 {
		t.Fatalf("expected open-view map ids")
	}

	npcs, err := s.ListNPCSpawnsByMap(ctx, 0, 8)
	if err != nil {
		t.Fatalf("ListNPCSpawnsByMap: %v", err)
	}
	if len(npcs) == 0 {
		t.Fatalf("expected npc spawns for map 0")
	}
	if npcs[0].ModelName == "" {
		t.Fatalf("expected npc model name for map 0 spawn, got empty")
	}

	mobs, err := s.ListMobSpawnsByMap(ctx, 0, 8)
	if err != nil {
		t.Fatalf("ListMobSpawnsByMap: %v", err)
	}
	if len(mobs) == 0 {
		t.Fatalf("expected mob spawns for map 0")
	}
}

func TestEnsureWorldStaticDataIsDeterministic(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	root := findClientRootForTest(t)

	first, err := s.EnsureWorldStaticData(ctx, root)
	if err != nil {
		t.Fatalf("first EnsureWorldStaticData: %v", err)
	}
	second, err := s.EnsureWorldStaticData(ctx, root)
	if err != nil {
		t.Fatalf("second EnsureWorldStaticData: %v", err)
	}
	if *first != *second {
		t.Fatalf("import summary changed across runs: first=%+v second=%+v", *first, *second)
	}

	npcs, err := s.ListNPCSpawnsByMap(ctx, 0, 1)
	if err != nil {
		t.Fatalf("ListNPCSpawnsByMap: %v", err)
	}
	if len(npcs) == 0 {
		t.Fatalf("expected at least one npc spawn")
	}
	if npcs[0].EntityID < npcEntityIDBase {
		t.Fatalf("expected npc entity id base >= 0x%X, got 0x%X", npcEntityIDBase, npcs[0].EntityID)
	}
}
