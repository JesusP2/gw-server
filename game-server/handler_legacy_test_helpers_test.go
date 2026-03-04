package main

import (
	"godswar-common/gwproto"
	gwschema "godswar-common/gwproto/schema"
	"godswar-game/store"
)

func cloneScriptPackets(in []scriptedPacket) []scriptedPacket {
	out := make([]scriptedPacket, len(in))
	for i, p := range in {
		out[i] = scriptedPacket{
			MsgType: p.MsgType,
			Payload: append([]byte(nil), p.Payload...),
		}
	}
	return out
}

func (h *GameHandler) patchPreScriptForNoChar() ([]scriptedPacket, bool) {
	out := cloneScriptPackets(h.script.PreToken)
	for i := range out {
		if out[i].MsgType != MsgAuthPlayerInfo {
			continue
		}
		out[i].Payload = buildNoCharPlayerInfoPayload(h.opts.NoCharFaction)
		return out, true
	}

	out = append(out, scriptedPacket{
		MsgType: MsgAuthPlayerInfo,
		Payload: buildNoCharPlayerInfoPayload(h.opts.NoCharFaction),
	})
	return out, false
}

func (h *GameHandler) patchPreScriptForCharacter(ch *store.Character) ([]scriptedPacket, bool) {
	out := cloneScriptPackets(h.script.PreToken)
	for i := range out {
		if out[i].MsgType != MsgAuthPlayerInfo {
			continue
		}
		patchAuthPlayerInfoPayload(out[i].Payload, ch)
		return out, true
	}
	return out, false
}

func filterPreBootstrapPackets(packets []scriptedPacket) []scriptedPacket {
	filtered := make([]scriptedPacket, 0, len(packets))
	for _, pkt := range packets {
		switch pkt.MsgType {
		case MsgAuthPlayerInfo, 0x2876: // AUTH_PLAYER_INFO + MSG_RESOURCE_HASH
			filtered = append(filtered, pkt)
		}
	}
	if len(filtered) == 0 {
		return packets
	}
	return filtered
}

func (h *GameHandler) patchPostScriptForCharacter(
	packets []scriptedPacket,
	ch *store.Character,
	stats *store.CharacterStats,
	equipmentSlots []store.EquipmentSlot,
) []scriptedPacket {
	useStarterProfile := shouldUseStarterProfile(ch, stats)
	if useStarterProfile {
		packets = filterStarterPostPackets(packets)
	}
	out := cloneScriptPackets(packets)
	equipmentBySlot := indexEquipmentSlots(equipmentSlots)
	for i := range out {
		switch out[i].MsgType {
		case MsgPlayerFullData:
			if useStarterProfile {
				normalizeStarterPlayerFullDataPayload(out[i].Payload)
			}
			patchPlayerFullDataPayload(out[i].Payload, ch, stats)
		case MsgPlayerBrief:
			if useStarterProfile {
				normalizeStarterPlayerBriefPayload(out[i].Payload)
			}
			patchPlayerBriefPayload(out[i].Payload, ch, stats)
		case MsgEquipmentSync:
			patchBootstrapEquipmentSyncPayload(out[i].Payload, equipmentBySlot)
		}
	}
	h.primeEquippedStateFromSlots(equipmentBySlot)
	return out
}

func shouldUseStarterProfile(ch *store.Character, stats *store.CharacterStats) bool {
	if ch == nil || stats == nil {
		return false
	}
	if stats.Level != 1 || ch.Level > 1 {
		return false
	}
	// Keep level-1 starters local-authoritative instead of inheriting replayed remote state.
	return stats.XP == 0
}

func filterStarterPostPackets(packets []scriptedPacket) []scriptedPacket {
	filtered := make([]scriptedPacket, 0, len(packets))
	for _, pkt := range packets {
		switch pkt.MsgType {
		// Keep protocol-critical world-enter packets and only strip replayed
		// inventory slab packets that leak remote-character state.
		case 0x276A, 0x2731:
			continue
		default:
			filtered = append(filtered, pkt)
		}
	}
	if len(filtered) == 0 {
		return packets
	}
	return filtered
}

func patchBootstrapEquipmentSyncPayload(payload []byte, equipmentBySlot map[int]store.EquipmentSlot) {
	msg, err := gwschema.WrapEquipmentSync(payload)
	if err != nil {
		return
	}
	slot := msg.Slot()
	itemID := 0
	if equipped, ok := equipmentBySlot[slot]; ok && equipped.ItemID > 0 {
		itemID = equipped.ItemID
	}

	msg.SetItemID(itemID)
	patchEquipmentSyncResponseTail(payload, slot, itemID)
}

func normalizeStarterPlayerFullDataPayload(payload []byte) {
	// Only normalize full-sized player blobs. Tiny fixtures are unit-test templates.
	if len(payload) < 0x200 {
		return
	}

	// Sanitize tail sections that carry remote-derived progression/loadout state.
	start := 0x140
	end := len(payload)
	if end > 8 {
		end -= 8 // keep trailer bytes untouched
	}
	if start > len(payload) {
		return
	}
	for i := start; i < end; i++ {
		payload[i] = 0
	}
}

func normalizeStarterPlayerBriefPayload(payload []byte) {
	if len(payload) < 0x24 {
		return
	}
	for i := 0x24; i < len(payload); i++ {
		payload[i] = 0
	}
}

func decodeUTF16LEZ(raw []byte) string {
	return gwproto.DecodeUTF16LEZ(raw)
}
