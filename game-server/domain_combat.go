package main

import (
	"context"
	"encoding/binary"
	"fmt"

	"godswar-game/store"
)

type combatDomain struct {
	handler *GameHandler
}

func (d *combatDomain) handleCombatUpdate(activeChar *store.Character, payload []byte) error {
	h := d.handler
	if activeChar == nil {
		return nil
	}
	ctx := context.Background()
	stats, err := h.store.GetCharacterStats(ctx, activeChar.ID)
	if err != nil {
		return fmt.Errorf("load stats for combat: %w", err)
	}

	damage := 5
	if len(payload) > 0 {
		damage += int(payload[0] % 6)
	}
	stats.HP -= damage
	if stats.HP < 1 {
		stats.HP = 1
	}
	stats.XP += 10
	if stats.XP >= stats.NextLevelXP {
		stats.XP -= stats.NextLevelXP
		stats.Level++
		stats.NextLevelXP *= 2
		stats.MaxHP += 20
		stats.HP = stats.MaxHP
	}
	activeChar.Level = stats.Level

	if err := h.store.SaveCharacterStats(ctx, stats); err != nil {
		return fmt.Errorf("save stats after combat: %w", err)
	}

	if err := sendUint32Packet(h, MsgCombatDamage,
		uint32(activeChar.ID),
		uint32(damage),
		uint32(stats.HP)); err != nil {
		return fmt.Errorf("send 0x273D: %w", err)
	}
	if err := sendUint32Packet(h, MsgCombatPerform,
		uint32(activeChar.ID),
		1); err != nil {
		return fmt.Errorf("send 0x273E: %w", err)
	}
	if err := sendUint32Packet(h, MsgCombatCluster,
		uint32(activeChar.ID),
		uint32(stats.XP),
		uint32(stats.Level)); err != nil {
		return fmt.Errorf("send 0x273F: %w", err)
	}
	return nil
}

func (d *combatDomain) handleSkillUpgrade(activeChar *store.Character, payload []byte) error {
	h := d.handler
	if activeChar == nil {
		return nil
	}
	skillID := 1
	if len(payload) >= 2 {
		skillID = int(binary.LittleEndian.Uint16(payload[0:2]))
		if skillID <= 0 {
			skillID = 1
		}
	}

	ctx := context.Background()
	stats, err := h.store.GetCharacterStats(ctx, activeChar.ID)
	if err != nil {
		return fmt.Errorf("load stats for skill upgrade: %w", err)
	}

	status := uint32(1)
	nextLevel := 1
	if stats.XP < 5 || stats.Level < 1 {
		status = 2
	} else {
		stats.XP -= 5
		nextLevel = 2
		if err := h.store.UpsertSkill(ctx, store.SkillState{
			CharacterID: activeChar.ID,
			SkillID:     skillID,
			Level:       nextLevel,
		}); err != nil {
			return fmt.Errorf("upsert skill: %w", err)
		}
		if err := h.store.SaveCharacterStats(ctx, stats); err != nil {
			return fmt.Errorf("save stats after skill upgrade: %w", err)
		}
	}

	if err := sendUint32Packet(h, MsgSkillUpgrade,
		uint32(skillID),
		uint32(nextLevel),
		status); err != nil {
		return fmt.Errorf("send 0x2741: %w", err)
	}
	return nil
}
