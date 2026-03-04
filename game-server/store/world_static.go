package store

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

const (
	npcEntityIDBase          = 0x2900
	mobEntityIDBase          = 0x0100
	npcCaptureHeadingEpsilon = 0.0001
	// When a map has this many direct 0x2724 hints, treat it as fully captured
	// and suppress legacy scene-only fallbacks that are absent from capture data.
	npcCaptureStrictMapMinHints = 100
)

type worldMapRecord struct {
	MapIndex          int
	MapID             int
	MapName           string
	MonsterConfigPath string
	AddressPath       string
	MapMode           int
	SafeAreaRaw       string
}

type npcTemplateRecord struct {
	NPCKey             string
	DisplayName        string
	Sex                int
	AvatarBody         int
	AvatarBoots        int
	AvatarGloves       int
	AvatarHair         int
	AvatarHead         int
	AvatarCap          int
	AvatarCircle       int
	AvatarLeggings     int
	AvatarSleeves      int
	AvatarTwoHand      int
	AvatarBow          int
	AvatarMainHand     int
	AvatarShield       int
	AvatarAssistant    int
	AvatarEffectBody   int
	AvatarEffectWeapon int
	AvatarEffectMain   int
	AvatarEffectAssist int
	VisualRange        float64
	Shadow             float64
	MeshName           string
	TextureName        string
}

type npcSpawnRecord struct {
	EntityID   uint32
	MapID      int
	MapIndex   int
	NPCKey     string
	SpawnName  string
	X          float32
	Y          float32
	Z          float32
	Heading    float32
	RespawnSec int
	Source     string
}

type mobTemplateRecord struct {
	TemplateKey string
	MapIndex    int
	MapName     string
	DisplayName string
	FileName    string
	TextureName string
	AttackType  int
	VisualRange float64
	Shadow      float64
	Scale       float64
}

type mobSpawnRecord struct {
	EntityID    uint32
	MapID       int
	MapIndex    int
	TemplateKey string
	SpawnName   string
	X           float32
	Y           float32
	Z           float32
	Radius      float64
	RespawnSec  int
	Source      string
}

type worldStaticDataset struct {
	Maps         []worldMapRecord
	NPCTemplates []npcTemplateRecord
	NPCSpawns    []npcSpawnRecord
	MobTemplates []mobTemplateRecord
	MobSpawns    []mobSpawnRecord
}

type questXML struct {
	Entries []questEntry `xml:",any"`
}

type questEntry struct {
	ID             string `xml:"ID,attr"`
	GiverMapID     string `xml:"GiverMapID,attr"`
	ResponderMapID string `xml:"ResponderMapID,attr"`
	CreatureMapID  string `xml:"CreatureMapID,attr"`
	Giver          string `xml:"Giver,attr"`
	Responder      string `xml:"Responder,attr"`
	CreatureMapPos string `xml:"CreatureMapPos,attr"`
	GiverName      string `xml:"GiverName,attr"`
	ResponderName  string `xml:"ResponderName,attr"`
}

func (s *SQLiteStore) EnsureWorldStaticData(ctx context.Context, clientRoot string) (*WorldImportSummary, error) {
	root, err := normalizeClientRoot(clientRoot)
	if err != nil {
		return nil, err
	}
	data, err := loadWorldStaticDataset(root)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin world static tx: %w", err)
	}
	defer tx.Rollback()

	for _, stmt := range []string{
		`DELETE FROM npc_spawns`,
		`DELETE FROM mob_spawns`,
		`DELETE FROM npc_templates`,
		`DELETE FROM mob_templates`,
		`DELETE FROM world_maps`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return nil, fmt.Errorf("clear world static tables: %w", err)
		}
	}

	mapStmt, err := tx.PrepareContext(ctx, `INSERT INTO world_maps(
		map_index, map_id, map_name, monster_config_path, address_path, map_mode, safe_area_raw, updated_at
	) VALUES(?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`)
	if err != nil {
		return nil, fmt.Errorf("prepare world_maps insert: %w", err)
	}
	defer mapStmt.Close()
	for _, m := range data.Maps {
		if _, err := mapStmt.ExecContext(ctx,
			m.MapIndex, m.MapID, m.MapName, m.MonsterConfigPath, m.AddressPath, m.MapMode, m.SafeAreaRaw); err != nil {
			return nil, fmt.Errorf("insert world_map idx=%d id=%d: %w", m.MapIndex, m.MapID, err)
		}
	}

	npcTemplateStmt, err := tx.PrepareContext(ctx, `INSERT INTO npc_templates(
		npc_key, display_name, sex,
		avatar_body, avatar_boots, avatar_gloves, avatar_hair, avatar_head, avatar_cap, avatar_circle,
		avatar_leggings, avatar_sleeves, avatar_twohand, avatar_bow, avatar_mainhand, avatar_shield, avatar_assistant,
		avatar_effect_body, avatar_effect_weapon, avatar_effect_main, avatar_effect_assist,
		visual_range, shadow, mesh_name, texture_name, updated_at
	) VALUES(
		?, ?, ?,
		?, ?, ?, ?, ?, ?, ?,
		?, ?, ?, ?, ?, ?, ?,
		?, ?, ?, ?,
		?, ?, ?, ?, CURRENT_TIMESTAMP
	)`)
	if err != nil {
		return nil, fmt.Errorf("prepare npc_templates insert: %w", err)
	}
	defer npcTemplateStmt.Close()
	for _, npc := range data.NPCTemplates {
		if _, err := npcTemplateStmt.ExecContext(ctx,
			npc.NPCKey, npc.DisplayName, npc.Sex,
			npc.AvatarBody, npc.AvatarBoots, npc.AvatarGloves, npc.AvatarHair, npc.AvatarHead, npc.AvatarCap, npc.AvatarCircle,
			npc.AvatarLeggings, npc.AvatarSleeves, npc.AvatarTwoHand, npc.AvatarBow, npc.AvatarMainHand, npc.AvatarShield, npc.AvatarAssistant,
			npc.AvatarEffectBody, npc.AvatarEffectWeapon, npc.AvatarEffectMain, npc.AvatarEffectAssist,
			npc.VisualRange, npc.Shadow, npc.MeshName, npc.TextureName); err != nil {
			return nil, fmt.Errorf("insert npc_template %q: %w", npc.NPCKey, err)
		}
	}

	npcSpawnStmt, err := tx.PrepareContext(ctx, `INSERT INTO npc_spawns(
		entity_id, map_id, map_index, npc_key, spawn_name, x, y, z, heading, respawn_sec, source, updated_at
	) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`)
	if err != nil {
		return nil, fmt.Errorf("prepare npc_spawns insert: %w", err)
	}
	defer npcSpawnStmt.Close()
	for _, npc := range data.NPCSpawns {
		if _, err := npcSpawnStmt.ExecContext(ctx,
			npc.EntityID, npc.MapID, npc.MapIndex, npc.NPCKey, npc.SpawnName, npc.X, npc.Y, npc.Z, npc.Heading, npc.RespawnSec, npc.Source); err != nil {
			return nil, fmt.Errorf("insert npc_spawn entity=%d: %w", npc.EntityID, err)
		}
	}

	mobTemplateStmt, err := tx.PrepareContext(ctx, `INSERT INTO mob_templates(
		template_key, map_index, map_name, display_name, file_name, texture_name,
		attack_type, visual_range, shadow, scale, updated_at
	) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`)
	if err != nil {
		return nil, fmt.Errorf("prepare mob_templates insert: %w", err)
	}
	defer mobTemplateStmt.Close()
	for _, mob := range data.MobTemplates {
		if _, err := mobTemplateStmt.ExecContext(ctx,
			mob.TemplateKey, mob.MapIndex, mob.MapName, mob.DisplayName, mob.FileName, mob.TextureName,
			mob.AttackType, mob.VisualRange, mob.Shadow, mob.Scale); err != nil {
			return nil, fmt.Errorf("insert mob_template %q: %w", mob.TemplateKey, err)
		}
	}

	mobSpawnStmt, err := tx.PrepareContext(ctx, `INSERT INTO mob_spawns(
		entity_id, map_id, map_index, template_key, spawn_name, x, y, z, radius, respawn_sec, source, updated_at
	) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`)
	if err != nil {
		return nil, fmt.Errorf("prepare mob_spawns insert: %w", err)
	}
	defer mobSpawnStmt.Close()
	for _, mob := range data.MobSpawns {
		if _, err := mobSpawnStmt.ExecContext(ctx,
			mob.EntityID, mob.MapID, mob.MapIndex, mob.TemplateKey, mob.SpawnName,
			mob.X, mob.Y, mob.Z, mob.Radius, mob.RespawnSec, mob.Source); err != nil {
			return nil, fmt.Errorf("insert mob_spawn entity=%d: %w", mob.EntityID, err)
		}
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO world_static_meta(key, value, updated_at)
		 VALUES('client_root', ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(key) DO UPDATE SET
		   value = excluded.value,
		   updated_at = CURRENT_TIMESTAMP`,
		root); err != nil {
		return nil, fmt.Errorf("upsert world_static_meta client_root: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO world_static_meta(key, value, updated_at)
		 VALUES('import_counts', ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(key) DO UPDATE SET
		   value = excluded.value,
		   updated_at = CURRENT_TIMESTAMP`,
		fmt.Sprintf("maps=%d;npc_templates=%d;npc_spawns=%d;mob_templates=%d;mob_spawns=%d",
			len(data.Maps), len(data.NPCTemplates), len(data.NPCSpawns), len(data.MobTemplates), len(data.MobSpawns))); err != nil {
		return nil, fmt.Errorf("upsert world_static_meta import_counts: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit world static import: %w", err)
	}

	return &WorldImportSummary{
		Maps:         len(data.Maps),
		NPCTemplates: len(data.NPCTemplates),
		NPCSpawns:    len(data.NPCSpawns),
		MobTemplates: len(data.MobTemplates),
		MobSpawns:    len(data.MobSpawns),
	}, nil
}

func (s *SQLiteStore) ListOpenViewMapIDs(ctx context.Context) ([]int, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT DISTINCT map_id
		 FROM world_maps
		 WHERE map_id >= 0
		 ORDER BY map_index ASC`)
	if err != nil {
		return nil, fmt.Errorf("list open view map ids: %w", err)
	}
	defer rows.Close()

	out := make([]int, 0, 64)
	for rows.Next() {
		var mapID int
		if err := rows.Scan(&mapID); err != nil {
			return nil, fmt.Errorf("scan open view map id: %w", err)
		}
		out = append(out, mapID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate open view map ids: %w", err)
	}
	return out, nil
}

func (s *SQLiteStore) ListNPCSpawnsByMap(ctx context.Context, mapID int, limit int) ([]WorldNPCSpawn, error) {
	if limit <= 0 {
		limit = 32
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT s.entity_id, s.map_id, s.map_index, s.npc_key, s.spawn_name,
		        COALESCE(t.display_name, ''), COALESCE(t.sex, 0), COALESCE(t.mesh_name, ''), s.x, s.y, s.z, s.heading,
		        COALESCE(t.avatar_mainhand, 0), COALESCE(t.avatar_twohand, 0)
		 FROM npc_spawns s
		 LEFT JOIN npc_templates t ON t.npc_key = s.npc_key
		 WHERE s.map_id = ?
		 ORDER BY s.entity_id ASC
		 LIMIT ?`,
		mapID, limit)
	if err != nil {
		return nil, fmt.Errorf("list npc spawns map=%d: %w", mapID, err)
	}
	defer rows.Close()

	out := make([]WorldNPCSpawn, 0, limit)
	for rows.Next() {
		var rec WorldNPCSpawn
		var entityID int64
		if err := rows.Scan(
			&entityID, &rec.MapID, &rec.MapIndex, &rec.NPCKey, &rec.SpawnName,
			&rec.DisplayName, &rec.Sex, &rec.ModelName, &rec.X, &rec.Y, &rec.Z, &rec.Heading, &rec.MainHandID, &rec.TwoHandID,
		); err != nil {
			return nil, fmt.Errorf("scan npc spawn: %w", err)
		}
		rec.EntityID = uint32(entityID)
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate npc spawns: %w", err)
	}
	return out, nil
}

func (s *SQLiteStore) ListMobSpawnsByMap(ctx context.Context, mapID int, limit int) ([]WorldMobSpawn, error) {
	if limit <= 0 {
		limit = 64
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT s.entity_id, s.map_id, s.map_index, s.template_key, s.spawn_name,
		        COALESCE(t.display_name, ''), s.x, s.y, s.z, COALESCE(t.attack_type, 0)
		 FROM mob_spawns s
		 LEFT JOIN mob_templates t ON t.template_key = s.template_key
		 WHERE s.map_id = ?
		 ORDER BY s.entity_id ASC
		 LIMIT ?`,
		mapID, limit)
	if err != nil {
		return nil, fmt.Errorf("list mob spawns map=%d: %w", mapID, err)
	}
	defer rows.Close()

	out := make([]WorldMobSpawn, 0, limit)
	for rows.Next() {
		var rec WorldMobSpawn
		var entityID int64
		if err := rows.Scan(
			&entityID, &rec.MapID, &rec.MapIndex, &rec.TemplateKey, &rec.SpawnName,
			&rec.DisplayName, &rec.X, &rec.Y, &rec.Z, &rec.AttackType,
		); err != nil {
			return nil, fmt.Errorf("scan mob spawn: %w", err)
		}
		rec.EntityID = uint32(entityID)
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate mob spawns: %w", err)
	}
	return out, nil
}

func normalizeClientRoot(clientRoot string) (string, error) {
	root := strings.TrimSpace(clientRoot)
	if root == "" {
		root = "."
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve client root %q: %w", root, err)
	}

	if stat, err := os.Stat(filepath.Join(absRoot, "Localization")); err == nil && stat.IsDir() {
		return absRoot, nil
	}
	return "", fmt.Errorf("client root %q does not contain Localization/", absRoot)
}

func loadWorldStaticDataset(clientRoot string) (*worldStaticDataset, error) {
	mapCfg, err := parseINIFile(filepath.Join(clientRoot, "Localization/en_us/Settings/Sys/MapIdToNameConfig.ini"))
	if err != nil {
		return nil, fmt.Errorf("parse MapIdToNameConfig.ini: %w", err)
	}
	addressCfg, err := parseINIFile(filepath.Join(clientRoot, "Localization/en_us/Settings/Sys/AddressConfig.ini"))
	if err != nil {
		return nil, fmt.Errorf("parse AddressConfig.ini: %w", err)
	}
	monsterCfg, err := parseINIFile(filepath.Join(clientRoot, "Localization/en_us/Settings/Sys/MonsterConfig.ini"))
	if err != nil {
		return nil, fmt.Errorf("parse MonsterConfig.ini: %w", err)
	}
	npcCfg, err := parseINIFile(filepath.Join(clientRoot, "Localization/zh_cn/Settings/Sys/NPC.INI"))
	if err != nil {
		return nil, fmt.Errorf("parse NPC.INI: %w", err)
	}
	npcNames, err := parseNameMap(filepath.Join(clientRoot, "Localization/en_us/Text/NpcName.dat"))
	if err != nil {
		return nil, fmt.Errorf("parse NpcName.dat: %w", err)
	}
	quests, err := parseQuestXML(filepath.Join(clientRoot, "Localization/zh_cn/Settings/Sys/Quest.xml"))
	if err != nil {
		return nil, fmt.Errorf("parse Quest.xml: %w", err)
	}

	mapRecords := parseMapRecords(mapCfg, addressCfg, monsterCfg)
	mapByIndex := make(map[int]worldMapRecord, len(mapRecords))
	mapNameByIndex := make(map[int]string, len(mapRecords))
	for _, m := range mapRecords {
		mapByIndex[m.MapIndex] = m
		mapNameByIndex[m.MapIndex] = m.MapName
	}
	overridesByMapID, err := loadNPCSpawnOverrides(clientRoot)
	if err != nil {
		return nil, fmt.Errorf("load npc spawn overrides: %w", err)
	}
	npcSpawnOverridesByMapID = overridesByMapID

	npcTemplateByKey := parseNPCTemplates(npcCfg, npcNames)
	mobTemplates, mapDefaultMobTemplate := parseMobTemplates(clientRoot, mapRecords)
	questNPCSpawns := parseNPCSpawnsFromQuests(quests, mapByIndex, npcTemplateByKey)
	sceneNPCSpawns := parseNPCSpawnsFromScenes(clientRoot, mapRecords, npcTemplateByKey)
	npcSpawns := mergeNPCSpawnsUsingQuestCoords(questNPCSpawns, sceneNPCSpawns)
	npcSpawns = appendCaptureHintOnlyNPCSpawns(npcSpawns, mapRecords, npcTemplateByKey)
	mobSpawns := parseMobSpawnsFromQuestsAndAddresses(clientRoot, quests, mapRecords, mapDefaultMobTemplate)

	ensureNPCTemplatesForSpawns(npcTemplateByKey, npcSpawns)

	npcTemplates := make([]npcTemplateRecord, 0, len(npcTemplateByKey))
	for _, rec := range npcTemplateByKey {
		npcTemplates = append(npcTemplates, rec)
	}

	sort.Slice(mapRecords, func(i, j int) bool {
		return mapRecords[i].MapIndex < mapRecords[j].MapIndex
	})
	sort.Slice(npcTemplates, func(i, j int) bool {
		return npcTemplates[i].NPCKey < npcTemplates[j].NPCKey
	})
	sort.Slice(mobTemplates, func(i, j int) bool {
		if mobTemplates[i].MapIndex != mobTemplates[j].MapIndex {
			return mobTemplates[i].MapIndex < mobTemplates[j].MapIndex
		}
		return mobTemplates[i].TemplateKey < mobTemplates[j].TemplateKey
	})
	sort.Slice(npcSpawns, func(i, j int) bool {
		if npcSpawns[i].MapID != npcSpawns[j].MapID {
			return npcSpawns[i].MapID < npcSpawns[j].MapID
		}
		if npcSpawns[i].NPCKey != npcSpawns[j].NPCKey {
			return npcSpawns[i].NPCKey < npcSpawns[j].NPCKey
		}
		if npcSpawns[i].X != npcSpawns[j].X {
			return npcSpawns[i].X < npcSpawns[j].X
		}
		return npcSpawns[i].Y < npcSpawns[j].Y
	})
	sort.Slice(mobSpawns, func(i, j int) bool {
		if mobSpawns[i].MapID != mobSpawns[j].MapID {
			return mobSpawns[i].MapID < mobSpawns[j].MapID
		}
		if mobSpawns[i].TemplateKey != mobSpawns[j].TemplateKey {
			return mobSpawns[i].TemplateKey < mobSpawns[j].TemplateKey
		}
		if mobSpawns[i].X != mobSpawns[j].X {
			return mobSpawns[i].X < mobSpawns[j].X
		}
		return mobSpawns[i].Y < mobSpawns[j].Y
	})

	assignEntityIDs(npcSpawns, mobSpawns)

	return &worldStaticDataset{
		Maps:         mapRecords,
		NPCTemplates: npcTemplates,
		NPCSpawns:    npcSpawns,
		MobTemplates: mobTemplates,
		MobSpawns:    mobSpawns,
	}, nil
}

func assignEntityIDs(npcSpawns []npcSpawnRecord, mobSpawns []mobSpawnRecord) {
	nextNPC := uint32(npcEntityIDBase)
	for i := range npcSpawns {
		npcSpawns[i].EntityID = nextNPC
		nextNPC++
	}
	nextMob := uint32(mobEntityIDBase)
	for i := range mobSpawns {
		mobSpawns[i].EntityID = nextMob
		nextMob++
	}
}

func parseMapRecords(mapCfg, addressCfg, monsterCfg map[string]map[string]string) []worldMapRecord {
	mapValues := mapCfg["config"]
	addressValues := addressCfg["Address"]
	monsterValues := monsterCfg["config"]

	out := make([]worldMapRecord, 0, len(mapValues))
	for key, val := range mapValues {
		mapIndex, ok := parsePrefixedInt(key, "MapID")
		if !ok {
			continue
		}
		parts := splitCSVN(val, 2)
		if len(parts) < 2 {
			continue
		}
		mapName := strings.TrimSpace(parts[0])
		mapID := parseIntDefault(parts[1], mapIndex)
		addressPath := normalizeClientRelativePath(addressValues[fmt.Sprintf("Address%d", mapIndex)])
		monsterPath := normalizeClientRelativePath(monsterValues[fmt.Sprintf("MonsterCon%d", mapIndex)])
		configSection := fmt.Sprintf("AddressConfig%d", mapIndex)
		mapMode := parseIntDefault(addressCfg[configSection]["MapMode"], 0)
		safeArea := buildSafeAreaRaw(addressCfg[configSection])

		out = append(out, worldMapRecord{
			MapIndex:          mapIndex,
			MapID:             mapID,
			MapName:           mapName,
			MonsterConfigPath: monsterPath,
			AddressPath:       addressPath,
			MapMode:           mapMode,
			SafeAreaRaw:       safeArea,
		})
	}
	return out
}

func buildSafeAreaRaw(section map[string]string) string {
	if len(section) == 0 {
		return ""
	}
	keys := make([]string, 0, len(section))
	for key := range section {
		if strings.HasPrefix(key, "SafeArea") {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		val := strings.TrimSpace(section[key])
		if val != "" {
			parts = append(parts, key+"="+trimConfigValue(val))
		}
	}
	return strings.Join(parts, ";")
}

func parseNPCTemplates(npcCfg map[string]map[string]string, npcNames map[string]string) map[string]npcTemplateRecord {
	out := map[string]npcTemplateRecord{}
	for sectionName, values := range npcCfg {
		if strings.EqualFold(sectionName, "default") {
			continue
		}
		npcKey := deriveNPCKey(sectionName)
		display := strings.TrimSpace(values["name"])
		if friendly, ok := npcNames[npcKey]; ok && strings.TrimSpace(friendly) != "" {
			display = friendly
		}
		if display == "" {
			display = npcKey
		}
		// For world-entity spawn packets (0x2724), the client expects the full
		// NPC section key (e.g. "Athens_021_FemMale3"), not raw mesh filenames.
		// Some templates ship MeshName values like "*.jcs" that crash rendering
		// when used as entity names.
		meshName := strings.TrimSpace(sectionName)
		if meshName == "" {
			meshName = strings.TrimSpace(values["MeshName"])
		}
		out[npcKey] = npcTemplateRecord{
			NPCKey:             npcKey,
			DisplayName:        display,
			Sex:                parseIntDefault(values["sex"], 0),
			AvatarBody:         parseIntDefault(values["avatar_body"], 0),
			AvatarBoots:        parseIntDefault(values["avatar_boots"], 0),
			AvatarGloves:       parseIntDefault(values["avatar_gloves"], 0),
			AvatarHair:         parseIntDefault(values["avatar_hair"], 0),
			AvatarHead:         parseIntDefault(values["avatar_head"], 0),
			AvatarCap:          parseIntDefault(values["avatar_cap"], 0),
			AvatarCircle:       parseIntDefault(values["avatar_circle"], 0),
			AvatarLeggings:     parseIntDefault(values["avatar_leggings"], 0),
			AvatarSleeves:      parseIntDefault(values["avatar_sleeves"], 0),
			AvatarTwoHand:      parseIntDefault(values["avatar_twohand"], 0),
			AvatarBow:          parseIntDefault(values["avatar_bow"], 0),
			AvatarMainHand:     parseIntDefault(values["avatar_mainhand"], 0),
			AvatarShield:       parseIntDefault(values["avatar_shield"], 0),
			AvatarAssistant:    parseIntDefault(values["avatar_assistant"], 0),
			AvatarEffectBody:   parseIntDefault(values["avatar_effect_body"], 0),
			AvatarEffectWeapon: parseIntDefault(values["avatar_effect_weapon"], 0),
			AvatarEffectMain:   parseIntDefault(values["avatar_effect_mainweapon"], 0),
			AvatarEffectAssist: parseIntDefault(values["avatar_effect_assistantweapon"], 0),
			VisualRange:        parseFloatDefault(values["Range"], 0),
			Shadow:             parseFloatDefault(values["Shadow"], 0),
			MeshName:           meshName,
			TextureName:        strings.TrimSpace(values["TextureName"]),
		}
	}
	return out
}

func deriveNPCKey(sectionName string) string {
	section := strings.TrimSpace(sectionName)
	if section == "" {
		return section
	}
	parts := strings.Split(section, "_")
	if len(parts) < 2 {
		return section
	}
	if _, err := strconv.Atoi(parts[1]); err == nil {
		return parts[0] + "_" + parts[1]
	}
	return section
}

func ensureNPCTemplatesForSpawns(templates map[string]npcTemplateRecord, spawns []npcSpawnRecord) {
	for _, spawn := range spawns {
		if _, ok := templates[spawn.NPCKey]; ok {
			continue
		}
		templates[spawn.NPCKey] = npcTemplateRecord{
			NPCKey:      spawn.NPCKey,
			DisplayName: spawn.NPCKey,
		}
	}
}

func parseMobTemplates(clientRoot string, maps []worldMapRecord) ([]mobTemplateRecord, map[int]string) {
	out := make([]mobTemplateRecord, 0, 1024)
	defaultByMapIndex := map[int]string{}
	for _, mapRec := range maps {
		if mapRec.MonsterConfigPath == "" {
			continue
		}
		fullPath := filepath.Join(clientRoot, mapRec.MonsterConfigPath)
		cfg, err := parseINIFile(fullPath)
		if err != nil {
			continue
		}

		sectionNames := make([]string, 0, len(cfg))
		for section := range cfg {
			if strings.EqualFold(section, "default") {
				continue
			}
			sectionNames = append(sectionNames, section)
		}
		sort.Strings(sectionNames)
		for _, section := range sectionNames {
			values := cfg[section]
			templateKey := fmt.Sprintf("%d:%s", mapRec.MapIndex, section)
			rec := mobTemplateRecord{
				TemplateKey: templateKey,
				MapIndex:    mapRec.MapIndex,
				MapName:     mapRec.MapName,
				DisplayName: nonEmptyOr(values["Name"], section),
				FileName:    strings.TrimSpace(values["FileName"]),
				TextureName: strings.TrimSpace(values["TextureName"]),
				AttackType:  parseIntDefault(values["AttackType"], 0),
				VisualRange: parseFloatDefault(values["Range"], 0),
				Shadow:      parseFloatDefault(values["Shadow"], 0),
				Scale:       parseFloatDefault(values["Scale"], 1),
			}
			out = append(out, rec)
			if _, ok := defaultByMapIndex[mapRec.MapIndex]; !ok {
				defaultByMapIndex[mapRec.MapIndex] = templateKey
			}
		}
	}
	return out, defaultByMapIndex
}

func mergeNPCSpawnsUsingQuestCoords(questSpawns, sceneSpawns []npcSpawnRecord) []npcSpawnRecord {
	if len(sceneSpawns) == 0 {
		return dedupeNPCSpawnsByMapAndKeyWithHints(questSpawns)
	}
	type mk struct {
		MapID  int
		NPCKey string
	}
	sceneByKey := make(map[mk]npcSpawnRecord, len(sceneSpawns))
	for _, rec := range sceneSpawns {
		key := mk{MapID: rec.MapID, NPCKey: rec.NPCKey}
		if _, exists := sceneByKey[key]; !exists {
			sceneByKey[key] = rec
		}
	}

	out := make([]npcSpawnRecord, 0, len(questSpawns)+len(sceneSpawns)/4)
	covered := make(map[mk]struct{}, len(questSpawns))
	for _, rec := range questSpawns {
		key := mk{MapID: rec.MapID, NPCKey: rec.NPCKey}
		covered[key] = struct{}{}
		sceneRec, hasScene := sceneByKey[key]
		if hint, ok := lookupNPCSpawnHint(rec.MapID, rec.NPCKey); ok {
			rec.X = hint.X
			rec.Y = hint.Y
			rec.Z = hint.Z
			if shouldApplyCaptureHeading(hint.Heading) {
				rec.Heading = hint.Heading
			} else if hasScene {
				rec.Heading = sceneRec.Heading
			}
			rec.Source = "capture_npc_hint"
		} else if hasScene {
			// Keep quest/live-build coordinates authoritative when no
			// direct capture hint exists; use scene only for heading.
			rec.Heading = sceneRec.Heading
		}
		out = append(out, rec)
	}

	// Add scene-only NPC keys as fallback so maps with sparse quest anchors
	// can still expose additional static actors.
	for key, rec := range sceneByKey {
		if _, ok := covered[key]; ok {
			continue
		}
		if shouldSuppressSceneOnlyFallbackForMap(key.MapID, key.NPCKey) {
			continue
		}
		if hint, ok := lookupNPCSpawnHint(rec.MapID, rec.NPCKey); ok {
			rec.X = hint.X
			rec.Y = hint.Y
			rec.Z = hint.Z
			if shouldApplyCaptureHeading(hint.Heading) {
				rec.Heading = hint.Heading
			}
			rec.Source = "capture_npc_hint"
		} else {
			rec.Source = "scene_npc_fallback"
		}
		out = append(out, rec)
	}
	return dedupeNPCSpawnsByMapAndKeyWithHints(out)
}

func shouldSuppressSceneOnlyFallbackForMap(mapID int, npcKey string) bool {
	hintsByKey, ok := npcSpawnHintsByMapID[mapID]
	if !ok {
		return false
	}
	if len(hintsByKey) < npcCaptureStrictMapMinHints {
		return false
	}
	_, hasDirectHint := hintsByKey[npcKey]
	return !hasDirectHint
}

func lookupNPCSpawnHint(mapID int, npcKey string) (npcSpawnHint, bool) {
	if hintsByKey, ok := npcSpawnHintsByMapID[mapID]; ok {
		if hint, ok := hintsByKey[npcKey]; ok {
			return hint, true
		}
	}
	return npcSpawnHint{}, false
}

type npcSpawnOverride struct {
	X           float32
	Y           float32
	Z           float32
	SetPosition bool
	Heading     float32
	SetHeading  bool
}

type npcSpawnOverrideFile struct {
	Overrides []npcSpawnOverrideJSON `json:"overrides"`
}

type npcSpawnOverrideJSON struct {
	MapID   int      `json:"map_id"`
	NPCKey  string   `json:"npc_key"`
	X       *float32 `json:"x,omitempty"`
	Y       *float32 `json:"y,omitempty"`
	Z       *float32 `json:"z,omitempty"`
	Heading *float32 `json:"heading,omitempty"`
}

var npcSpawnOverridesByMapID = map[int]map[string]npcSpawnOverride{}

func loadNPCSpawnOverrides(clientRoot string) (map[int]map[string]npcSpawnOverride, error) {
	candidates := []string{
		// Local stack layout (default in run_local_stack.sh): repo root + this file.
		filepath.Join(clientRoot, "my_server", "stack", "data", "npc_spawn_overrides.json"),
		// Alternate layouts where clientRoot is already inside my_server/stack.
		filepath.Join(clientRoot, "stack", "data", "npc_spawn_overrides.json"),
		filepath.Join(clientRoot, "data", "npc_spawn_overrides.json"),
	}
	seen := map[string]struct{}{}
	for _, candidate := range candidates {
		clean := filepath.Clean(candidate)
		if _, ok := seen[clean]; ok {
			continue
		}
		seen[clean] = struct{}{}

		raw, err := os.ReadFile(clean)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("read %s: %w", clean, err)
		}
		var doc npcSpawnOverrideFile
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("parse %s: %w", clean, err)
		}

		out := map[int]map[string]npcSpawnOverride{}
		for idx, entry := range doc.Overrides {
			npcKey := strings.TrimSpace(entry.NPCKey)
			if npcKey == "" {
				continue
			}
			byKey, ok := out[entry.MapID]
			if !ok {
				byKey = map[string]npcSpawnOverride{}
				out[entry.MapID] = byKey
			}
			override := npcSpawnOverride{}
			hasAnyPos := entry.X != nil || entry.Y != nil || entry.Z != nil
			if hasAnyPos {
				if entry.X == nil || entry.Y == nil || entry.Z == nil {
					return nil, fmt.Errorf("parse %s: override[%d] map=%d npc=%s requires x,y,z together", clean, idx, entry.MapID, npcKey)
				}
				override.X = *entry.X
				override.Y = *entry.Y
				override.Z = *entry.Z
				override.SetPosition = true
			}
			if entry.Heading != nil {
				override.Heading = *entry.Heading
				override.SetHeading = true
			}
			if !override.SetPosition && !override.SetHeading {
				continue
			}
			byKey[npcKey] = override
		}
		return out, nil
	}
	return map[int]map[string]npcSpawnOverride{}, nil
}

func shouldApplyCaptureHeading(heading float32) bool {
	return heading > npcCaptureHeadingEpsilon || heading < -npcCaptureHeadingEpsilon
}

func lookupNPCSpawnOverride(mapID int, npcKey string) (npcSpawnOverride, bool) {
	if overridesByKey, ok := npcSpawnOverridesByMapID[mapID]; ok {
		if override, ok := overridesByKey[npcKey]; ok {
			return override, true
		}
	}
	return npcSpawnOverride{}, false
}

func dedupeNPCSpawnsByMapAndKeyWithHints(spawns []npcSpawnRecord) []npcSpawnRecord {
	type mk struct {
		MapID  int
		NPCKey string
	}
	byKey := make(map[mk]npcSpawnRecord, len(spawns))
	order := make([]mk, 0, len(spawns))

	priority := func(source string) int {
		switch source {
		case "manual_npc_override":
			return 4
		case "capture_npc_hint":
			return 3
		case "quest_giver", "quest_responder":
			return 2
		case "scene_npc_fallback":
			return 1
		default:
			return 0
		}
	}

	for _, rec := range spawns {
		key := mk{MapID: rec.MapID, NPCKey: rec.NPCKey}
		if override, ok := lookupNPCSpawnOverride(rec.MapID, rec.NPCKey); ok {
			if override.SetPosition {
				rec.X = override.X
				rec.Y = override.Y
				rec.Z = override.Z
			}
			if override.SetHeading {
				rec.Heading = override.Heading
			}
			rec.Source = "manual_npc_override"
		} else if hint, ok := lookupNPCSpawnHint(rec.MapID, rec.NPCKey); ok {
			rec.X = hint.X
			rec.Y = hint.Y
			rec.Z = hint.Z
			if shouldApplyCaptureHeading(hint.Heading) {
				rec.Heading = hint.Heading
			}
			rec.Source = "capture_npc_hint"
		}
		existing, ok := byKey[key]
		if !ok {
			byKey[key] = rec
			order = append(order, key)
			continue
		}
		if priority(rec.Source) > priority(existing.Source) {
			byKey[key] = rec
		}
	}

	out := make([]npcSpawnRecord, 0, len(order))
	for _, key := range order {
		out = append(out, byKey[key])
	}
	return out
}

func appendCaptureHintOnlyNPCSpawns(
	spawns []npcSpawnRecord,
	maps []worldMapRecord,
	npcTemplates map[string]npcTemplateRecord,
) []npcSpawnRecord {
	if len(npcSpawnHintsByMapID) == 0 {
		return spawns
	}

	type mk struct {
		MapID  int
		NPCKey string
	}

	mapByID := make(map[int]worldMapRecord, len(maps))
	for _, rec := range maps {
		if _, ok := mapByID[rec.MapID]; !ok {
			mapByID[rec.MapID] = rec
		}
	}

	existing := make(map[mk]struct{}, len(spawns))
	for _, rec := range spawns {
		existing[mk{MapID: rec.MapID, NPCKey: rec.NPCKey}] = struct{}{}
	}

	out := make([]npcSpawnRecord, 0, len(spawns)+64)
	out = append(out, spawns...)
	for mapID, hintsByKey := range npcSpawnHintsByMapID {
		mapRec, ok := mapByID[mapID]
		if !ok {
			continue
		}
		for npcKey, hint := range hintsByKey {
			key := mk{MapID: mapID, NPCKey: npcKey}
			if _, ok := existing[key]; ok {
				continue
			}
			tpl, ok := npcTemplates[npcKey]
			if !ok {
				continue
			}
			spawnName := strings.TrimSpace(tpl.DisplayName)
			if spawnName == "" {
				spawnName = npcKey
			}
			out = append(out, npcSpawnRecord{
				MapID:     mapID,
				MapIndex:  mapRec.MapIndex,
				NPCKey:    npcKey,
				SpawnName: spawnName,
				X:         hint.X,
				Y:         hint.Y,
				Z:         hint.Z,
				Heading:   hint.Heading,
				Source:    "capture_only_hint",
			})
			existing[key] = struct{}{}
		}
	}
	return dedupeNPCSpawnsByMapAndKeyWithHints(out)
}

func parseNPCSpawnsFromScenes(
	clientRoot string,
	maps []worldMapRecord,
	npcTemplates map[string]npcTemplateRecord,
) []npcSpawnRecord {
	roots := discoverSceneRoots(clientRoot)
	if len(roots) == 0 {
		return nil
	}

	best := []npcSpawnRecord(nil)
	for _, root := range roots {
		spawns := parseNPCSpawnsFromSceneRoot(root, maps, npcTemplates)
		if len(spawns) > len(best) {
			best = spawns
		}
	}
	return best
}

func discoverSceneRoots(clientRoot string) []string {
	candidates := []string{
		filepath.Join(clientRoot, "Scene"),
		filepath.Join(clientRoot, "scene"),
		filepath.Join(clientRoot, "gw-og", "Server Files (Compiled)", "gameserver", "Scene"),
		filepath.Join(clientRoot, "Server Files (Compiled)", "gameserver", "Scene"),
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		clean := filepath.Clean(candidate)
		if _, ok := seen[clean]; ok {
			continue
		}
		stat, err := os.Stat(clean)
		if err != nil || !stat.IsDir() {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	return out
}

func parseNPCSpawnsFromSceneRoot(
	sceneRoot string,
	maps []worldMapRecord,
	npcTemplates map[string]npcTemplateRecord,
) []npcSpawnRecord {
	type key struct {
		MapID  int
		NPCKey string
		X      float32
		Y      float32
	}
	seen := map[key]npcSpawnRecord{}

	for _, mapRec := range maps {
		npcFiles := collectSceneNPCFiles(sceneRoot, mapRec.MapName)
		for _, npcFile := range npcFiles {
			cfg, err := parseINIFile(npcFile)
			if err != nil {
				continue
			}
			sections := orderedSceneNPCSections(cfg)
			if sectionCount := parseIntDefault(cfg["default"]["count"], 0); sectionCount > 0 && sectionCount < len(sections) {
				sections = sections[:sectionCount]
			}
			for _, section := range sections {
				values := cfg[section]
				npcKey, ok := parseNPCKeyFromSceneScript(values["Script"])
				if !ok {
					continue
				}
				x := float32(parseFloatDefault(values["X"], 0))
				y := float32(parseFloatDefault(values["Z"], 0))
				z := float32(parseFloatDefault(values["Y"], 0))
				heading := float32(parseFloatDefault(values["Atan2"], 0))
				name := npcKey
				if tmpl, ok := npcTemplates[npcKey]; ok && strings.TrimSpace(tmpl.DisplayName) != "" {
					name = strings.TrimSpace(tmpl.DisplayName)
				}

				rec := npcSpawnRecord{
					MapID:      mapRec.MapID,
					MapIndex:   mapRec.MapIndex,
					NPCKey:     npcKey,
					SpawnName:  name,
					X:          x,
					Y:          y,
					Z:          z,
					Heading:    heading,
					RespawnSec: 0,
					Source:     "scene_npc",
				}
				seen[key{MapID: rec.MapID, NPCKey: rec.NPCKey, X: rec.X, Y: rec.Y}] = rec
			}
		}
	}

	out := make([]npcSpawnRecord, 0, len(seen))
	for _, rec := range seen {
		out = append(out, rec)
	}
	return out
}

func collectSceneNPCFiles(sceneRoot string, mapName string) []string {
	sceneMapDir := resolveSceneMapDir(sceneRoot, mapName)
	if sceneMapDir == "" {
		return nil
	}
	entries, err := os.ReadDir(sceneMapDir)
	if err != nil {
		return nil
	}
	out := make([]string, 0, 10)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(strings.ToLower(name), ".ini") {
			continue
		}
		if !strings.HasPrefix(strings.ToUpper(name), "NPC") {
			continue
		}
		out = append(out, filepath.Join(sceneMapDir, name))
	}
	sort.Strings(out)
	return out
}

func resolveSceneMapDir(sceneRoot string, mapName string) string {
	exact := filepath.Join(sceneRoot, mapName)
	if stat, err := os.Stat(exact); err == nil && stat.IsDir() {
		return exact
	}
	entries, err := os.ReadDir(sceneRoot)
	if err != nil {
		return ""
	}
	target := strings.ToLower(strings.TrimSpace(mapName))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if strings.ToLower(strings.TrimSpace(entry.Name())) == target {
			return filepath.Join(sceneRoot, entry.Name())
		}
	}
	return ""
}

func orderedSceneNPCSections(cfg map[string]map[string]string) []string {
	sections := make([]string, 0, len(cfg))
	for section := range cfg {
		if strings.EqualFold(section, "default") {
			continue
		}
		sections = append(sections, section)
	}
	sort.Slice(sections, func(i, j int) bool {
		ni, okI := parseSceneNPCSectionIndex(sections[i])
		nj, okJ := parseSceneNPCSectionIndex(sections[j])
		if okI && okJ && ni != nj {
			return ni < nj
		}
		if okI != okJ {
			return okI
		}
		return sections[i] < sections[j]
	})
	return sections
}

func parseSceneNPCSectionIndex(section string) (int, bool) {
	section = strings.TrimSpace(section)
	if len(section) < 4 {
		return 0, false
	}
	if !strings.EqualFold(section[:3], "NPC") {
		return 0, false
	}
	n, err := strconv.Atoi(section[3:])
	if err != nil {
		return 0, false
	}
	return n, true
}

func parseNPCKeyFromSceneScript(script string) (string, bool) {
	script = strings.TrimSpace(script)
	if script == "" {
		return "", false
	}
	parts := strings.Split(script, ".")
	last := strings.TrimSpace(parts[len(parts)-1])
	if last == "" {
		return "", false
	}
	key := deriveNPCKey(last)
	if key == "" {
		return "", false
	}
	return key, true
}

func parseNPCSpawnsFromQuests(
	quests []questEntry,
	mapByIndex map[int]worldMapRecord,
	npcTemplates map[string]npcTemplateRecord,
) []npcSpawnRecord {
	type key struct {
		MapID  int
		NPCKey string
		X      float32
		Y      float32
	}
	seen := map[key]npcSpawnRecord{}
	push := func(mapIndex int, npcKey string, coords string, source string) {
		if mapIndex < 0 || strings.TrimSpace(npcKey) == "" {
			return
		}
		x, y, ok := parseCoordPair(coords)
		if !ok {
			return
		}
		mapRec, ok := mapByIndex[mapIndex]
		if !ok {
			mapRec = worldMapRecord{MapIndex: mapIndex, MapID: mapIndex, MapName: fmt.Sprintf("Map_%d", mapIndex)}
		}
		name := strings.TrimSpace(npcKey)
		if tmpl, ok := npcTemplates[name]; ok && tmpl.DisplayName != "" {
			name = tmpl.DisplayName
		}
		rec := npcSpawnRecord{
			MapID:      mapRec.MapID,
			MapIndex:   mapRec.MapIndex,
			NPCKey:     strings.TrimSpace(npcKey),
			SpawnName:  name,
			X:          x,
			Y:          y,
			Z:          0,
			Heading:    0,
			RespawnSec: 0,
			Source:     source,
		}
		seen[key{MapID: rec.MapID, NPCKey: rec.NPCKey, X: rec.X, Y: rec.Y}] = rec
	}

	for _, q := range quests {
		giverMapIndex := parseIntDefault(q.GiverMapID, -1)
		respMapIndex := parseIntDefault(q.ResponderMapID, -1)
		push(giverMapIndex, strings.TrimSpace(q.GiverName), q.Giver, "quest_giver")
		push(respMapIndex, strings.TrimSpace(q.ResponderName), q.Responder, "quest_responder")
	}

	out := make([]npcSpawnRecord, 0, len(seen))
	for _, rec := range seen {
		out = append(out, rec)
	}
	return out
}

func parseMobSpawnsFromQuestsAndAddresses(
	clientRoot string,
	quests []questEntry,
	maps []worldMapRecord,
	defaultTemplateByMapIndex map[int]string,
) []mobSpawnRecord {
	type key struct {
		MapID       int
		TemplateKey string
		X           float32
		Y           float32
	}
	mapByIndex := make(map[int]worldMapRecord, len(maps))
	for _, m := range maps {
		mapByIndex[m.MapIndex] = m
	}
	seen := map[key]mobSpawnRecord{}

	push := func(mapIndex int, coords string, source string) {
		templateKey := defaultTemplateByMapIndex[mapIndex]
		if templateKey == "" {
			return
		}
		mapRec, ok := mapByIndex[mapIndex]
		if !ok {
			return
		}
		x, y, ok := parseCoordPair(coords)
		if !ok {
			return
		}
		rec := mobSpawnRecord{
			MapID:       mapRec.MapID,
			MapIndex:    mapRec.MapIndex,
			TemplateKey: templateKey,
			SpawnName:   fmt.Sprintf("%s_mob", mapRec.MapName),
			X:           x,
			Y:           y,
			Z:           0,
			Radius:      6,
			RespawnSec:  20,
			Source:      source,
		}
		seen[key{MapID: rec.MapID, TemplateKey: rec.TemplateKey, X: rec.X, Y: rec.Y}] = rec
	}

	for _, q := range quests {
		mapIndex := parseIntDefault(q.CreatureMapID, -1)
		if mapIndex < 0 {
			continue
		}
		push(mapIndex, q.CreatureMapPos, "quest_creature")
	}

	// Fallback spawns from map address anchors if quest data has no creature points for a map.
	for _, m := range maps {
		templateKey := defaultTemplateByMapIndex[m.MapIndex]
		if templateKey == "" || m.AddressPath == "" {
			continue
		}
		hasQuestSpawn := false
		for _, rec := range seen {
			if rec.MapID == m.MapID {
				hasQuestSpawn = true
				break
			}
		}
		if hasQuestSpawn {
			continue
		}
		addressFile := filepath.Join(clientRoot, m.AddressPath)
		coords := parseAddressCoordinates(addressFile, 8)
		for _, coord := range coords {
			push(m.MapIndex, coord, "address_anchor")
		}
	}

	out := make([]mobSpawnRecord, 0, len(seen))
	for _, rec := range seen {
		out = append(out, rec)
	}
	return out
}

func parseAddressCoordinates(path string, limit int) []string {
	cfg, err := parseINIFile(path)
	if err != nil {
		return nil
	}
	sections := make([]string, 0, len(cfg))
	for section := range cfg {
		sections = append(sections, section)
	}
	sort.Slice(sections, func(i, j int) bool {
		ai := parseIntDefault(sections[i], 9999)
		aj := parseIntDefault(sections[j], 9999)
		if ai != aj {
			return ai < aj
		}
		return sections[i] < sections[j]
	})
	out := make([]string, 0, limit)
	for _, section := range sections {
		values := cfg[section]
		keys := make([]string, 0, len(values))
		for key := range values {
			if strings.HasPrefix(key, "Coordinate") {
				keys = append(keys, key)
			}
		}
		sort.Slice(keys, func(i, j int) bool {
			ni := parseIntDefault(strings.TrimPrefix(keys[i], "Coordinate"), 9999)
			nj := parseIntDefault(strings.TrimPrefix(keys[j], "Coordinate"), 9999)
			if ni != nj {
				return ni < nj
			}
			return keys[i] < keys[j]
		})
		for _, key := range keys {
			val := trimConfigValue(values[key])
			if val == "" {
				continue
			}
			out = append(out, val)
			if limit > 0 && len(out) >= limit {
				return out
			}
		}
	}
	return out
}

func parseQuestXML(path string) ([]questEntry, error) {
	text, err := readClientTextFile(path)
	if err != nil {
		return nil, err
	}
	var root questXML
	if err := xml.Unmarshal([]byte(text), &root); err != nil {
		return nil, err
	}
	return root.Entries, nil
}

func parseNameMap(path string) (map[string]string, error) {
	text, err := readClientTextFile(path)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		if key == "" || val == "" {
			continue
		}
		out[key] = val
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func parseINIFile(path string) (map[string]map[string]string, error) {
	text, err := readClientTextFile(path)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]string{}
	current := ""
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			closeIdx := strings.IndexByte(line, ']')
			if closeIdx <= 1 {
				continue
			}
			current = strings.TrimSpace(line[1:closeIdx])
			if _, ok := out[current]; !ok {
				out[current] = map[string]string{}
			}
			continue
		}
		if current == "" {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		if key == "" {
			continue
		}
		out[current][key] = trimConfigValue(val)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func readClientTextFile(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		return decodeUTF16LE(raw[2:]), nil
	}
	// Heuristic: many client files are UTF-16LE without BOM.
	if looksLikeUTF16LE(raw) {
		return decodeUTF16LE(raw), nil
	}
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		raw = raw[3:]
	}
	return string(raw), nil
}

func looksLikeUTF16LE(raw []byte) bool {
	if len(raw) < 4 {
		return false
	}
	check := len(raw)
	if check > 512 {
		check = 512
	}
	zeroOdd := 0
	oddCount := 0
	for i := 1; i < check; i += 2 {
		oddCount++
		if raw[i] == 0 {
			zeroOdd++
		}
	}
	return oddCount > 0 && zeroOdd*100/oddCount > 50
}

func decodeUTF16LE(raw []byte) string {
	if len(raw)%2 != 0 {
		raw = raw[:len(raw)-1]
	}
	u16 := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		u16 = append(u16, binary.LittleEndian.Uint16(raw[i:i+2]))
	}
	return string(utf16.Decode(u16))
}

func parsePrefixedInt(key, prefix string) (int, bool) {
	if !strings.HasPrefix(key, prefix) {
		return 0, false
	}
	raw := strings.TrimSpace(strings.TrimPrefix(key, prefix))
	if raw == "" {
		return 0, false
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, false
	}
	return n, true
}

func parseCoordPair(raw string) (float32, float32, bool) {
	parts := splitCSVN(trimConfigValue(raw), 2)
	if len(parts) < 2 {
		return 0, 0, false
	}
	x64, err := strconv.ParseFloat(normalizeNumericToken(parts[0]), 32)
	if err != nil {
		return 0, 0, false
	}
	y64, err := strconv.ParseFloat(normalizeNumericToken(parts[1]), 32)
	if err != nil {
		return 0, 0, false
	}
	return float32(x64), float32(y64), true
}

func splitCSVN(raw string, n int) []string {
	parts := strings.SplitN(raw, ",", n)
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

func parseIntDefault(raw string, fallback int) int {
	n, err := strconv.Atoi(normalizeNumericToken(raw))
	if err != nil {
		return fallback
	}
	return n
}

func parseFloatDefault(raw string, fallback float64) float64 {
	f, err := strconv.ParseFloat(normalizeNumericToken(raw), 64)
	if err != nil {
		return fallback
	}
	return f
}

func normalizeNumericToken(raw string) string {
	out := strings.TrimSpace(raw)
	out = strings.TrimSuffix(out, ";")
	out = strings.TrimSuffix(out, "f")
	out = strings.TrimSuffix(out, "F")
	return strings.TrimSpace(out)
}

func trimConfigValue(raw string) string {
	out := strings.TrimSpace(raw)
	return strings.TrimSuffix(out, ";")
}

func normalizeClientRelativePath(path string) string {
	out := strings.TrimSpace(path)
	out = strings.Trim(out, "\"")
	out = strings.TrimPrefix(out, "./")
	out = strings.TrimPrefix(out, "/")
	return filepath.Clean(out)
}

func nonEmptyOr(value, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return fallback
}
