package main

import (
	"context"
	"encoding/binary"
	"fmt"

	"godswar-game/store"
)

type questDomain struct {
	handler *GameHandler
}

func (d *questDomain) handleQuestNPC(activeChar *store.Character, payload []byte) error {
	h := d.handler
	if activeChar == nil {
		return nil
	}

	if len(payload) >= 4 {
		entityID := binary.LittleEndian.Uint32(payload[0:4])
		if npc, ok := h.state.WorldNPCByEntityID[entityID]; ok {
			if err := d.sendNPCEntityData(npc); err != nil {
				return fmt.Errorf("send 0x272D npc entity data for entity=%d: %w", entityID, err)
			}
			if err := sendUint32Packet(h, MsgQuestNPC,
				uint32(clampInt(int(activeChar.ID), 0, 0x7FFFFFFF)),
				entityID,
				0); err != nil {
				return fmt.Errorf("send 0x2742 npc interaction: %w", err)
			}
			return nil
		}
	}

	// Fallback legacy quest progression path for synthetic test payloads where the
	// first DWORD is a quest id instead of a world entity id.
	questID := 1
	if len(payload) >= 4 {
		questID = int(binary.LittleEndian.Uint32(payload[0:4]))
		if questID <= 0 {
			questID = 1
		}
	}
	progress := 1
	if len(payload) > 4 {
		progress = int(payload[4])
	}
	rewarded := progress >= 3

	ctx := context.Background()
	if err := h.store.UpsertQuestState(ctx, store.QuestState{
		CharacterID: activeChar.ID,
		QuestID:     questID,
		State:       "active",
		Progress:    progress,
		Rewarded:    rewarded,
	}); err != nil {
		return fmt.Errorf("upsert quest state: %w", err)
	}

	if rewarded {
		stats, err := h.store.GetCharacterStats(ctx, activeChar.ID)
		if err != nil {
			return fmt.Errorf("load stats for quest reward: %w", err)
		}
		stats.XP += 20
		if err := h.store.SaveCharacterStats(ctx, stats); err != nil {
			return fmt.Errorf("save stats for quest reward: %w", err)
		}
	}

	rewardedFlag := uint32(0)
	if rewarded {
		rewardedFlag = 1
	}
	if err := sendUint32Packet(h, MsgQuestNPC,
		uint32(questID),
		uint32(progress),
		rewardedFlag); err != nil {
		return fmt.Errorf("send 0x2742: %w", err)
	}
	return nil
}

func (d *questDomain) sendNPCEntityData(npc store.WorldNPCSpawn) error {
	h := d.handler
	payload := buildNPCEntityDetailPayload(npc.EntityID, npc)
	return h.sendRaw(BuildPacket(MsgEntityData, payload))
}
