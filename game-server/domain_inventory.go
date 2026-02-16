package main

import (
	"context"
	"encoding/binary"
	"fmt"

	"godswar-game/store"
)

type inventoryDomain struct {
	handler *GameHandler
}

func (d *inventoryDomain) handleEquipmentUpgrade(activeChar *store.Character, msgType uint16, payload []byte) error {
	h := d.handler
	if activeChar == nil {
		return nil
	}
	slot := int(msgType % 16)
	itemID := int(msgType)
	if len(payload) >= 4 {
		itemID = int(binary.LittleEndian.Uint32(payload[0:4]))
	}
	upgrade := 1
	if len(payload) >= 8 {
		upgrade = int(binary.LittleEndian.Uint32(payload[4:8])) + 1
	}
	if upgrade < 1 {
		upgrade = 1
	}
	if upgrade > 10 {
		upgrade = 10
	}

	ctx := context.Background()
	if err := h.store.UpsertInventoryItem(ctx, store.InventoryItem{
		CharacterID:  activeChar.ID,
		Slot:         slot,
		ItemID:       itemID,
		Quantity:     1,
		UpgradeLevel: upgrade,
	}); err != nil {
		return fmt.Errorf("upsert inventory item: %w", err)
	}
	if err := h.store.UpsertEquipmentSlot(ctx, activeChar.ID, slot, itemID, upgrade); err != nil {
		return fmt.Errorf("upsert equipment slot: %w", err)
	}

	if err := sendUint32Packet(h, msgType,
		uint32(slot),
		uint32(itemID),
		uint32(upgrade)); err != nil {
		return fmt.Errorf("send 0x%04X: %w", msgType, err)
	}
	return nil
}

func (d *inventoryDomain) handleCharacterSync(activeChar *store.Character, payload []byte) error {
	h := d.handler
	if activeChar == nil {
		return nil
	}
	ctx := context.Background()
	stats, err := h.store.GetCharacterStats(ctx, activeChar.ID)
	if err != nil {
		return fmt.Errorf("load stats for character sync: %w", err)
	}

	_ = payload
	resp := buildUint32Payload(
		uint32(activeChar.ID),
		uint32(stats.Level),
		uint32(stats.HP),
		mathFloat32Bits(activeChar.X),
		mathFloat32Bits(activeChar.Y),
		mathFloat32Bits(activeChar.Z),
	)
	if err := h.sendRaw(BuildPacket(MsgCharacterSync, resp)); err != nil {
		return fmt.Errorf("send 0x2744: %w", err)
	}
	return nil
}
