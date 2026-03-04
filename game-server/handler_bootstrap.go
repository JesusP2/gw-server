package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"godswar-common/gwproto"
	gwschema "godswar-common/gwproto/schema"
	"godswar-game/store"
)

const (
	bootstrapPlayerFullDataPayloadLen = 1620
	bootstrapEquipmentSyncPayloadLen  = 36
	bootstrapNPCEntityDataPayloadLen  = gwschema.NPCEntityDataPayloadLen
	bootstrapNPCEntityBlockSpan       = gwschema.NPCEntitySlotSpan
	bootstrapNPCEntitySlotsPerPacket  = gwschema.NPCEntitySlotCount
	bootstrapNPCEntityGroupCount      = 4
	bootstrapNPCEntityPacketsPerGroup = 2
	bootstrapNPCEntityAnchorBase      = uint64(0x00064AF400000000)
	bootstrapWorldSpawnFetchLimit     = 512

	bootstrapOpenViewMapIDsCSV = "0,1,2,4,38,44,207,6,7,9,10,15,16,17,18,19,20,21,22,27,42,57"
)

var (
	bootstrapOpenViewMapTail = []byte{
		0x59, 0x00, 0xA0, 0x50, 0xBB, 0x77, 0xF4, 0xF5, 0x19, 0x00, 0xF8, 0x6C,
		0x5F, 0x5E, 0x18, 0xF6, 0x19, 0x00, 0x03, 0x00, 0x00, 0x00, 0x74, 0xF5,
		0x19, 0x00, 0xF8, 0x6C, 0x5F, 0x5E, 0x98, 0xCC, 0x71, 0x58, 0x00, 0x00,
		0x00, 0x00, 0x50, 0xF0, 0x5E, 0x5E, 0x29, 0x05, 0x00, 0x00, 0x64, 0x00,
		0x00, 0x00, 0xA0, 0x0A, 0x5B, 0x03, 0x00, 0x00, 0x00, 0x00, 0x04, 0x5A,
		0x82, 0x88, 0xF4, 0xF5, 0x19, 0x00, 0x38, 0x50, 0x3B, 0x57, 0xF8, 0xF5,
		0x19, 0x00, 0x74, 0x3F, 0x59, 0x00, 0x00, 0x00, 0xC9, 0x03, 0x00, 0x00,
		0x00, 0x00, 0x93, 0x3F, 0x59, 0x00, 0x4C, 0x5A, 0x82, 0x88, 0xF4, 0xF5,
		0x19, 0x00, 0x38, 0x50, 0x3B, 0x57, 0x18, 0xF6, 0x19, 0x00, 0xA4, 0xFD,
		0x19, 0x00, 0xCC, 0xF5, 0x19, 0x00, 0x00, 0x06, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x1C, 0xF6, 0x19, 0x00, 0x22, 0xB5, 0x5A, 0x00, 0x00, 0x03,
		0x61, 0x15, 0x40, 0xA3, 0x0A, 0x01, 0x00, 0x06, 0x00, 0x00, 0xF8, 0x6C,
		0x5F, 0x5E, 0x58, 0x00, 0x00, 0x00, 0x40, 0xA9, 0x0A, 0x01, 0x00, 0x09,
		0x61, 0x15, 0x8C, 0x57, 0x92, 0x0F, 0x74, 0x57, 0x92, 0x0F, 0x58, 0x06,
		0x00, 0x00, 0xF4, 0x56, 0x92, 0x0F, 0xAB, 0x8C, 0x58, 0x00, 0xF4, 0x56,
		0x92, 0x0F, 0xC8, 0x8C, 0x58, 0x00, 0x8C, 0x57, 0x92, 0x0F, 0xD8, 0x56,
		0x92, 0x0F, 0xF4, 0x56, 0x92, 0x0F, 0xD8, 0x56, 0x92, 0x0F, 0x74, 0x57,
		0x92, 0x0F, 0x01, 0x06, 0x00, 0x00, 0x0C, 0x57, 0x92, 0x0F, 0xF8, 0x59,
		0x82, 0x88, 0xBC, 0xB5, 0x23, 0x1E, 0x40, 0xFE, 0x19, 0x00, 0xAB, 0x48,
		0x5C, 0x00, 0xE8, 0x59, 0x82, 0x88, 0x7C, 0x00, 0x00, 0x00,
	}
)

func (h *GameHandler) primeWorldState(mapID int) (int, error) {
	if h == nil || h.state == nil {
		return mapID, nil
	}
	ctx := context.Background()
	openMaps, err := h.store.ListOpenViewMapIDs(ctx)
	if err != nil {
		return mapID, fmt.Errorf("list open view maps: %w", err)
	}
	if len(openMaps) == 0 {
		openMaps = defaultOpenViewMapIDs()
	}
	openMapSet := make(map[int]struct{}, len(openMaps))
	for _, id := range openMaps {
		openMapSet[id] = struct{}{}
	}
	resolvedMapID := mapID
	_, mapKnown := openMapSet[resolvedMapID]
	if !mapKnown && (resolvedMapID < 0 || resolvedMapID > 0xFF) {
		// Legacy DB rows may contain startup-payload map ids (e.g. 1112 / 0x458)
		// that are outside static world map ids (0..256).
		if _, hasAthens := openMapSet[0]; hasAthens {
			resolvedMapID = 0
		} else if _, hasSparta := openMapSet[50]; hasSparta {
			resolvedMapID = 50
		} else if len(openMaps) > 0 {
			resolvedMapID = openMaps[0]
		}
	}

	candidates := []int{resolvedMapID}
	if resolvedMapID != 0 {
		candidates = append(candidates, 0)
	}
	if resolvedMapID != 50 {
		candidates = append(candidates, 50)
	}

	var (
		npcSpawns []store.WorldNPCSpawn
		mobSpawns []store.WorldMobSpawn
	)
	for i, candidateMapID := range candidates {
		npcs, err := h.store.ListNPCSpawnsByMap(ctx, candidateMapID, bootstrapWorldSpawnFetchLimit)
		if err != nil {
			return resolvedMapID, fmt.Errorf("list npc spawns map=%d: %w", candidateMapID, err)
		}
		mobs, err := h.store.ListMobSpawnsByMap(ctx, candidateMapID, bootstrapWorldSpawnFetchLimit)
		if err != nil {
			return resolvedMapID, fmt.Errorf("list mob spawns map=%d: %w", candidateMapID, err)
		}
		npcSpawns = npcs
		mobSpawns = mobs
		if len(npcSpawns) > 0 || len(mobSpawns) > 0 || i == len(candidates)-1 {
			break
		}
	}

	h.state.OpenViewMapIDs = append(h.state.OpenViewMapIDs[:0], openMaps...)
	clear(h.state.WorldNPCByEntityID)
	clear(h.state.WorldMobByEntityID)
	clear(h.state.VisibleNPCEntityIDs)
	clear(h.state.SentNPCEntityDataIDs)
	for _, npc := range npcSpawns {
		h.state.WorldNPCByEntityID[npc.EntityID] = npc
	}
	for _, mob := range mobSpawns {
		h.state.WorldMobByEntityID[mob.EntityID] = mob
	}
	return resolvedMapID, nil
}

func defaultOpenViewMapIDs() []int {
	raw := strings.Split(bootstrapOpenViewMapIDsCSV, ",")
	out := make([]int, 0, len(raw))
	for _, token := range raw {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		n, err := strconv.Atoi(token)
		if err != nil {
			continue
		}
		out = append(out, n)
	}
	return out
}

func (h *GameHandler) buildCharacterBootstrapPackets(
	ch *store.Character,
	stats *store.CharacterStats,
	equipmentSlots []store.EquipmentSlot,
) []scriptedPacket {
	if ch == nil {
		return []scriptedPacket{{MsgType: MsgLoginComplete, Payload: nil}}
	}

	equipmentBySlot := indexEquipmentSlots(equipmentSlots)
	h.primeEquippedStateFromSlots(equipmentBySlot)

	out := []scriptedPacket{
		{MsgType: MsgPlayerFullData, Payload: buildPlayerFullDataBootstrapPayload(ch, stats)},
	}
	sortedNPCs := sortedNPCSpawns(h.state.WorldNPCByEntityID)
	playerEntityID := h.playerEntityID(ch)
	out = append(out, buildNPCEntityDataBootstrapPackets(
		playerEntityID,
		sortedNPCs)...)
	out = append(out, buildNPCEntitySyncBootstrapPackets(sortedNPCs)...)
	// Keep minimal DB-authoritative equipment sync for critical hand slots.
	out = append(out, buildEquipmentBootstrapPacketsForSlots(equipmentBySlot, []int{2, 7})...)
	out = append(out, scriptedPacket{
		MsgType: MsgOpenViewMapID,
		Payload: buildOpenViewMapBootstrapPayload(h.state.OpenViewMapIDs),
	})
	out = append(out, buildStartupCompatibilityPackets()...)
	out = append(out, buildStartupPostLoginPackets()...)
	out = append(out, scriptedPacket{MsgType: MsgLoginComplete, Payload: nil})
	return out
}

func buildPlayerFullDataBootstrapPayload(ch *store.Character, stats *store.CharacterStats) []byte {
	payload := make([]byte, bootstrapPlayerFullDataPayloadLen)
	seedPlayerFullDataDefaults(payload)
	patchPlayerFullDataPayload(payload, ch, stats)
	return payload
}

func buildOpenViewMapBootstrapPayload(mapIDs []int) []byte {
	if len(mapIDs) == 0 {
		mapIDs = defaultOpenViewMapIDs()
	}
	// Keep startup payload shape aligned with live captures.
	// Large DB map lists (> default open-view set) can destabilize client world bootstrap.
	if len(mapIDs) > len(defaultOpenViewMapIDs()) {
		mapIDs = defaultOpenViewMapIDs()
	}
	parts := make([]string, 0, len(mapIDs))
	for _, mapID := range mapIDs {
		if mapID < 0 {
			continue
		}
		parts = append(parts, strconv.Itoa(mapID))
	}
	csv := bootstrapOpenViewMapIDsCSV
	if len(parts) > 0 {
		csv = strings.Join(parts, ",")
	}
	payload := make([]byte, 0, len(csv)+1+len(bootstrapOpenViewMapTail))
	payload = append(payload, csv...)
	payload = append(payload, 0x00)
	payload = append(payload, bootstrapOpenViewMapTail...)
	return payload
}

func buildStartupCompatibilityPackets() []scriptedPacket {
	out := make([]scriptedPacket, 0, 7)
	out = append(out,
		scriptedPacket{MsgType: MsgUnknown2746, Payload: append([]byte(nil), startupCompatMsg2746Payload...)},
		scriptedPacket{MsgType: MsgGuildRange, Payload: append([]byte(nil), startupCompatMsg27FDPayload...)},
		scriptedPacket{MsgType: MsgUnknown27D4, Payload: append([]byte(nil), startupCompatMsg27D4Payload...)},
	)
	for _, payload := range startupCompatMsg276APayloads {
		out = append(out, scriptedPacket{
			MsgType: MsgUnknown276A,
			Payload: append([]byte(nil), payload...),
		})
	}
	return out
}

func buildStartupPostLoginPackets() []scriptedPacket {
	return []scriptedPacket{
		{
			MsgType: MsgRoleSelectText,
			Payload: append([]byte(nil), startupCompatMsg2733PostLoginPayload...),
		},
	}
}

func buildNPCEntityDataBootstrapPackets(selfEntityID uint32, npcs []store.WorldNPCSpawn) []scriptedPacket {
	const totalPackets = bootstrapNPCEntityGroupCount * bootstrapNPCEntityPacketsPerGroup

	out := make([]scriptedPacket, 0, totalPackets)
	for group := 0; group < bootstrapNPCEntityGroupCount; group++ {
		for packetInGroup := 0; packetInGroup < bootstrapNPCEntityPacketsPerGroup; packetInGroup++ {
			slotStart := byte(packetInGroup * bootstrapNPCEntitySlotsPerPacket)
			msg := gwschema.NewNPCEntityData(
				selfEntityID,
				uint32(bootstrapNPCEntityGroupCount),
				byte(group),
				slotStart,
			)

			baseSlot := (group*bootstrapNPCEntityPacketsPerGroup + packetInGroup) * bootstrapNPCEntitySlotsPerPacket
			for slot := 0; slot < bootstrapNPCEntitySlotsPerPacket; slot++ {
				idIndex := baseSlot + slot
				if idIndex >= len(npcs) {
					break
				}
				npc := npcs[idIndex]
				entityID := npc.EntityID
				style := deriveNPCBootstrapStyle(npc)
				msg.Slots[slot] = gwschema.NPCEntitySlot{
					EntityID: entityID,
					Style:    style,
					Anchor:   bootstrapNPCEntityAnchorBase | uint64(entityID),
				}
			}

			out = append(out, scriptedPacket{
				MsgType: MsgNPCEntityData,
				Payload: msg.Encode(),
			})
		}
	}
	return out
}

func buildNPCEntitySyncBootstrapPackets(npcs []store.WorldNPCSpawn) []scriptedPacket {
	_ = npcs
	const (
		groupCount           = bootstrapNPCEntityGroupCount
		slotsPerGroup        = 24
		payloadLen           = bootstrapEquipmentSyncPayloadLen
		ackVectorLo   uint32 = 0x0019FCC4
		ackVectorHi   uint32 = 0x007FE49B
	)
	out := make([]scriptedPacket, 0, groupCount*slotsPerGroup)
	for group := 0; group < groupCount; group++ {
		for slot := 0; slot < slotsPerGroup; slot++ {
			msg := gwschema.NewEquipmentSyncPayload(payloadLen)
			payload := msg.Bytes()
			binary.LittleEndian.PutUint32(payload[0:4], ^uint32(0))
			binary.LittleEndian.PutUint32(payload[4:8], 1)
			binary.LittleEndian.PutUint32(payload[8:12], uint32(group))
			msg.SetSlot(slot)
			// Startup 0x2748 sync uses slot index mirror (0..23) per group, not entity ids.
			msg.SetItemRaw(uint32(slot))
			msg.SetToken(0x973622B1)
			msg.SetAck(ackVectorLo, ackVectorHi)
			out = append(out, scriptedPacket{MsgType: MsgEquipmentSync, Payload: payload})
		}
	}
	return out
}

func sortedNPCSpawns(worldNPCs map[uint32]store.WorldNPCSpawn) []store.WorldNPCSpawn {
	if len(worldNPCs) == 0 {
		return nil
	}
	out := make([]store.WorldNPCSpawn, 0, len(worldNPCs))
	for entityID, npc := range worldNPCs {
		if entityID == 0 {
			continue
		}
		npc.EntityID = entityID
		out = append(out, npc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].EntityID < out[j].EntityID })
	return out
}

func sortedNPCEntityIDs(worldNPCs map[uint32]store.WorldNPCSpawn) []uint32 {
	if len(worldNPCs) == 0 {
		return nil
	}
	ids := make([]uint32, 0, len(worldNPCs))
	for entityID := range worldNPCs {
		if entityID == 0 {
			continue
		}
		ids = append(ids, entityID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func deriveNPCBootstrapStyle(npc store.WorldNPCSpawn) [4]byte {
	styleTail := byte(0x01)
	if id, ok := parseNPCStyleIDFromKey(npc.NPCKey); ok {
		styleTail = byte(id)
	}
	sexByte := byte(0x01)
	if npc.Sex == 2 {
		sexByte = 0x00
	}
	return [4]byte{0x01, 0x01, sexByte, styleTail}
}

func parseNPCStyleIDFromKey(npcKey string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(npcKey), "_")
	if len(parts) < 2 {
		return 0, false
	}
	id, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil || id <= 0 || id > 0xFF {
		return 0, false
	}
	return id, true
}

func buildNPCEntityDetailPayload(entityID uint32, npc store.WorldNPCSpawn) []byte {
	msg := gwschema.NewNPCEntityDetailPayload()
	msg.SetEntityID(entityID)
	msg.SetTemplateHint(uint32(clampInt(deriveNPCTemplateHint(npc), 0, 0x7FFFFFFF)))
	return msg.Bytes()
}

func deriveNPCTemplateHint(npc store.WorldNPCSpawn) int {
	parts := strings.Split(strings.TrimSpace(npc.NPCKey), "_")
	if len(parts) > 1 {
		if suffix, err := strconv.Atoi(parts[len(parts)-1]); err == nil && suffix >= 0 && suffix <= 0x0FFF {
			return 0x1000 + suffix
		}
	}
	if npc.MainHandID > 0 {
		return npc.MainHandID
	}
	if npc.TwoHandID > 0 {
		return npc.TwoHandID
	}
	return 0x1036
}

func seedPlayerFullDataDefaults(payload []byte) {
	if len(payload) < bootstrapPlayerFullDataPayloadLen {
		return
	}

	copy(payload[0x000:], []byte{0x75, 0x29})
	copy(payload[0x004:], []byte{0x74, 0x65, 0x73, 0x74, 0x31})
	copy(payload[0x024:], []byte{0x01, 0x01, 0x01, 0x01, 0x35})
	copy(payload[0x02A:], []byte{0x01})
	copy(payload[0x02C:], []byte{0x48, 0x04})
	copy(payload[0x030:], []byte{0x58, 0x04})
	copy(payload[0x036:], []byte{0x25, 0x43})
	copy(payload[0x03E:], []byte{0xC2, 0xC2, 0x33, 0x05})
	copy(payload[0x044:], []byte{0x7C, 0x01})
	copy(payload[0x048:], []byte{0x33, 0x05})
	copy(payload[0x04C:], []byte{0xFA})
	copy(payload[0x054:], []byte{0xC8})
	copy(payload[0x060:], []byte{0x08, 0x07})
	copy(payload[0x064:], []byte{0x34, 0x08})
	seedPlayerFullDataEquipmentStub(payload, 0x068, [7]byte{0x10, 0xDB, 0xB7, 0xBE, 0xF4, 0x4A, 0x06}, 0x0B54)
	seedPlayerFullDataEquipmentStub(payload, 0x0B0, [7]byte{0x13, 0xDB, 0xB7, 0xBE, 0xF4, 0x4A, 0x06}, 0x0578)
	seedPlayerFullDataEquipmentStub(payload, 0x0F8, [7]byte{0x18, 0xDB, 0xB7, 0xBE, 0xF4, 0x4A, 0x06}, 0x0000)
	copy(payload[0x64C:], []byte{0x08, 0x07})
	copy(payload[0x650:], []byte{0x08, 0x07})
}

func seedPlayerFullDataEquipmentStub(payload []byte, offset int, anchor [7]byte, stat uint16) {
	if offset < 0 || offset+70 > len(payload) {
		return
	}
	fillByteRange(payload, offset, offset+20, 0xFF)
	copy(payload[offset+20:offset+24], []byte{0x01, 0x01, 0x01, 0x01})
	copy(payload[offset+60:offset+67], anchor[:])
	binary.LittleEndian.PutUint16(payload[offset+68:offset+70], stat)
}

func fillByteRange(payload []byte, start int, end int, value byte) {
	if start < 0 {
		start = 0
	}
	if end > len(payload) {
		end = len(payload)
	}
	if start >= end {
		return
	}
	for i := start; i < end; i++ {
		payload[i] = value
	}
}

func buildEquipmentBootstrapPacketsForSlots(
	equipmentBySlot map[int]store.EquipmentSlot,
	slots []int,
) []scriptedPacket {
	out := make([]scriptedPacket, 0, len(slots))
	for _, slot := range slots {
		if slot < 0 {
			continue
		}
		out = append(out, buildEquipmentBootstrapPacket(slot, equipmentBySlot))
	}
	return out
}

func buildEquipmentBootstrapPacket(slot int, equipmentBySlot map[int]store.EquipmentSlot) scriptedPacket {
	msg := gwschema.NewEquipmentSyncPayload(bootstrapEquipmentSyncPayloadLen)
	payload := msg.Bytes()
	binary.LittleEndian.PutUint32(payload[0:4], ^uint32(0))
	binary.LittleEndian.PutUint32(payload[4:8], 1)
	msg.SetSlot(slot)
	itemID := 0
	if equipped, ok := equipmentBySlot[slot]; ok && equipped.ItemID > 0 {
		itemID = equipped.ItemID
	}
	msg.SetItemID(itemID)
	msg.SetToken(0x973622B1)
	patchEquipmentSyncResponseTail(payload, slot, itemID)
	return scriptedPacket{MsgType: MsgEquipmentSync, Payload: payload}
}

func (h *GameHandler) primeEquippedStateFromSlots(equipmentBySlot map[int]store.EquipmentSlot) {
	if h == nil || h.state == nil {
		return
	}
	for slot, equipped := range equipmentBySlot {
		itemID := equipped.ItemID
		if itemID < 0 {
			itemID = 0
		}
		h.state.EquippedBySlot[slot] = itemID
	}
}

func indexEquipmentSlots(slots []store.EquipmentSlot) map[int]store.EquipmentSlot {
	bySlot := make(map[int]store.EquipmentSlot, len(slots))
	for _, slot := range slots {
		if slot.Slot < 0 {
			continue
		}
		bySlot[slot.Slot] = slot
	}
	return bySlot
}

func patchPlayerFullDataPayload(payload []byte, ch *store.Character, stats *store.CharacterStats) {
	if len(payload) < 36 {
		return
	}

	if len(payload) >= 4 {
		binary.LittleEndian.PutUint32(payload[0:4], uint32(ch.ID))
	}
	gwproto.WriteFixedCString(payload[4:36], ch.Name)

	level := clampInt(ch.Level, 1, 255)
	if stats != nil {
		level = clampInt(stats.Level, 1, 255)
	}
	if len(payload) > 0x24 {
		payload[0x24] = byte(level)
	}
	if len(payload) > 0x25 {
		payload[0x25] = byte(clampInt(ch.Class, 0, 3))
	}
	if len(payload) > 0x26 {
		payload[0x26] = byte(clampInt(ch.Faction, 0, 1))
	}
	// Observed captures carry level in this secondary byte as well.
	if len(payload) > 0x2A {
		payload[0x2A] = byte(level)
	}
	if len(payload) > 0x2B {
		payload[0x2B] = 0
	}
	if stats != nil && len(payload) >= 0x58 {
		hp := uint32(clampInt(stats.HP, 0, 1_000_000_000))
		maxHP := uint32(clampInt(stats.MaxHP, 0, 1_000_000_000))
		mp := uint32(clampInt(stats.MP, 0, 1_000_000_000))
		maxMP := uint32(clampInt(stats.MaxMP, 0, 1_000_000_000))
		xp := uint32(clampInt(stats.XP, 0, 1_000_000_000))
		nextXP := uint32(clampInt(stats.NextLevelXP, 0, 1_000_000_000))

		// These fields are part of the early player stat block consumed by the client HUD.
		binary.LittleEndian.PutUint32(payload[0x40:0x44], hp)
		binary.LittleEndian.PutUint32(payload[0x44:0x48], mp)
		binary.LittleEndian.PutUint32(payload[0x48:0x4C], maxHP)
		binary.LittleEndian.PutUint32(payload[0x4C:0x50], maxMP)
		binary.LittleEndian.PutUint32(payload[0x50:0x54], xp)
		binary.LittleEndian.PutUint32(payload[0x54:0x58], nextXP)
	}
	if len(payload) >= 0x40 {
		mapID := ch.MapID
		if mapID < 0 {
			mapID = 0
		}
		binary.LittleEndian.PutUint32(payload[0x30:0x34], uint32(mapID))
		binary.LittleEndian.PutUint32(payload[0x34:0x38], mathFloat32Bits(ch.X))
		// Spawn/teleport uses Z as the horizontal Y-axis in client world coords.
		// Keep DB as-is and swap Y/Z when writing 0x2723 bootstrap world fields.
		binary.LittleEndian.PutUint32(payload[0x38:0x3C], mathFloat32Bits(ch.Z))
		binary.LittleEndian.PutUint32(payload[0x3C:0x40], mathFloat32Bits(ch.Y))
	}
}

func patchPlayerBriefPayload(payload []byte, ch *store.Character, stats *store.CharacterStats) {
	if len(payload) < 32 {
		return
	}

	gwproto.WriteFixedCString(payload[0:32], ch.Name)
	if len(payload) > 0x20 {
		payload[0x20] = byte(clampInt(ch.Faction, 0, 1))
	}
	if len(payload) > 0x21 {
		payload[0x21] = byte(clampInt(ch.Class, 0, 3))
	}
	if len(payload) >= 0x60 {
		level := clampInt(ch.Level, 1, 255)
		if stats != nil {
			level = clampInt(stats.Level, 1, 255)
		}
		binary.LittleEndian.PutUint32(payload[0x5C:0x60], uint32(level))
	}
}

type roleSelectRequest struct {
	AccountName   string
	CharacterName string
}

func parseRoleSelectPayload(payload []byte) *roleSelectRequest {
	req := &roleSelectRequest{}
	if len(payload) > 0 {
		req.AccountName = trimNullString(payload[:minInt(len(payload), 32)])
	}
	if len(payload) > 32 {
		req.CharacterName = trimNullString(payload[32:minInt(len(payload), 64)])
	}
	if req.CharacterName == "" {
		req.CharacterName = req.AccountName
	}
	return req
}

func clampInt(v int, min int, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}
