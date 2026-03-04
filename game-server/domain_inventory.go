package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"time"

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
	if fromSlot, toSlot, ok := parseCharacterSyncMoveHint(payload); ok {
		h.state.LastCharacterSyncMoveFrom = fromSlot
		h.state.LastCharacterSyncMoveTo = toSlot
		h.state.LastCharacterSyncMoveAt = time.Now()
	}

	// Live captures show full client sync requests (len=80) expecting a short
	// 0x2744 echo with a specific header shape, not the synthetic stat payload
	// used by the replay harness.
	if resp, ok := buildCapturedCharacterSyncResponse(payload); ok {
		if err := h.sendRaw(BuildPacket(MsgCharacterSync, resp)); err != nil {
			return fmt.Errorf("send 0x2744 capture-shape: %w", err)
		}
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

func buildCapturedCharacterSyncResponse(payload []byte) ([]byte, bool) {
	if len(payload) < 12 {
		return nil, false
	}

	reqKind := binary.LittleEndian.Uint32(payload[0:4])
	reqA := binary.LittleEndian.Uint32(payload[4:8])
	reqB := binary.LittleEndian.Uint32(payload[8:12])

	// For compact requests, remote servers answer with 3 DWORDs.
	if reqKind != 0 {
		resp := make([]byte, 12)
		binary.LittleEndian.PutUint32(resp[0:4], 0x458)
		binary.LittleEndian.PutUint32(resp[4:8], reqA)
		binary.LittleEndian.PutUint32(resp[8:12], reqB)
		return resp, true
	}

	// For full sync requests, remote captures include an extended zero tail.
	resp := make([]byte, 38)
	binary.LittleEndian.PutUint32(resp[0:4], 0x458)
	binary.LittleEndian.PutUint32(resp[4:8], reqA)
	binary.LittleEndian.PutUint32(resp[8:12], reqB)
	binary.LittleEndian.PutUint32(resp[12:16], ^uint32(0))
	return resp, true
}

func (d *inventoryDomain) handleEquipmentSync(activeChar *store.Character, payload []byte) error {
	h := d.handler
	resp := append([]byte(nil), payload...)
	slot := 0
	itemID := 0
	hasSyncFields := len(payload) >= 20

	if hasSyncFields {
		h.state.LastEquipSyncPayload = append([]byte(nil), payload...)
		clearProbePairState(h.state)

		slot = int(binary.LittleEndian.Uint32(payload[12:16]))
		itemRaw := binary.LittleEndian.Uint32(payload[16:20])
		itemID = int(itemRaw)
		if itemRaw == ^uint32(0) {
			itemID = 0 // unequip marker from client
		}
		if itemID < 0 {
			itemID = 0
		}
		if slot < 0 {
			slot = 0
		}

		if itemID > 0 {
			if err := d.clearOtherSlotsForItem(activeChar, slot, itemID); err != nil {
				return fmt.Errorf("dedupe equipment slots for 0x2748: %w", err)
			}
			if err := d.applyCharacterSyncMoveHint(activeChar, slot, itemID); err != nil {
				return fmt.Errorf("apply character-sync move hint for 0x2748: %w", err)
			}
		}
		h.state.EquippedBySlot[slot] = itemID

		patchEquipmentSyncResponseTail(resp, slot, itemID)

		if err := d.persistSyncedSlot(activeChar, slot, itemID); err != nil {
			return fmt.Errorf("persist sync slot: %w", err)
		}

		if d.shouldEmitEquipmentDeltaForSync(itemID) {
			if err := h.sendRaw(BuildPacket(MsgEquipmentDelta, buildEquipmentDeltaPayload(itemID))); err != nil {
				return fmt.Errorf("send 0x27D9 sync: %w", err)
			}
			if err := h.sendRaw(BuildPacket(MsgEquipmentDeltaAck, buildEquipmentDeltaAckPayload())); err != nil {
				return fmt.Errorf("send 0x27DA sync: %w", err)
			}
			h.state.EquipSyncNeedDelta = false
		}
	}

	if err := h.sendRaw(BuildPacket(MsgEquipmentSync, resp)); err != nil {
		return fmt.Errorf("send 0x2748: %w", err)
	}
	return nil
}

func (d *inventoryDomain) handleEquipmentProbe(activeChar *store.Character, payload []byte) error {
	h := d.handler
	if activeChar == nil {
		return nil
	}

	if probeSignalsSlotClear(payload) {
		synthSlot := h.state.ProbeCandidateSlot
		synthItem := h.state.ProbeCandidateItem
		synthAt := h.state.ProbeCandidateAt
		slot := probeSlot(payload)
		if slot >= 0 {
			h.state.EquippedBySlot[slot] = 0
			if err := d.persistSyncedSlot(activeChar, slot, 0); err != nil {
				return fmt.Errorf("clear equipment slot from probe: %w", err)
			}
		}
		if err := h.sendRaw(BuildPacket(MsgEquipmentDelta, buildEquipmentDeltaPayload(0))); err != nil {
			return fmt.Errorf("send 0x27D9 clear probe: %w", err)
		}
		if err := h.sendRaw(BuildPacket(MsgEquipmentDeltaAck, buildEquipmentDeltaAckPayload())); err != nil {
			return fmt.Errorf("send 0x27DA clear probe: %w", err)
		}
		h.state.EquipSyncNeedDelta = false
		if shouldEmitSyntheticSyncAfterProbePair(synthSlot, synthItem, synthAt) {
			resp := buildSyntheticEquipmentSyncPayload(
				h.state.LastEquipSyncPayload,
				synthSlot,
				synthItem,
				h.state.LastEquipSyncHintCode,
			)
			patchEquipmentSyncResponseTail(resp, synthSlot, synthItem)
			if synthSlot >= 0 {
				h.state.EquippedBySlot[synthSlot] = synthItem
				if err := d.persistSyncedSlot(activeChar, synthSlot, synthItem); err != nil {
					return fmt.Errorf("persist synthetic sync slot after probe pair: %w", err)
				}
			}
			if err := h.sendRaw(BuildPacket(MsgEquipmentSync, resp)); err != nil {
				return fmt.Errorf("send synthetic 0x2748 after probe pair: %w", err)
			}
			clearProbePairState(h.state)
			return nil
		}
		h.state.LastClearProbeSlot = slot
		h.state.LastClearProbeAt = time.Now()
		clearProbeCandidate(h.state)
		return nil
	}

	candidate := probeItemCandidate(payload)
	if candidate > 0 {
		slot := probeSlot(payload)
		if err := d.clearOtherSlotsForItem(activeChar, slot, candidate); err != nil {
			return fmt.Errorf("dedupe equipment slots for 0x2782: %w", err)
		}
		if err := d.applyCharacterSyncMoveHint(activeChar, slot, candidate); err != nil {
			return fmt.Errorf("apply character-sync move hint for 0x2782: %w", err)
		}
		if shouldEmitSyntheticSyncAfterClearProbe(slot, candidate, h.state.LastClearProbeSlot, h.state.LastClearProbeAt) {
			resp := buildSyntheticEquipmentSyncPayload(
				h.state.LastEquipSyncPayload,
				slot,
				candidate,
				h.state.LastEquipSyncHintCode,
			)
			patchEquipmentSyncResponseTail(resp, slot, candidate)
			if slot >= 0 {
				h.state.EquippedBySlot[slot] = candidate
				if err := d.persistSyncedSlot(activeChar, slot, candidate); err != nil {
					return fmt.Errorf("persist synthetic sync slot after clear probe: %w", err)
				}
			}
			if err := h.sendRaw(BuildPacket(MsgEquipmentSync, resp)); err != nil {
				return fmt.Errorf("send synthetic 0x2748 after clear probe: %w", err)
			}
			clearProbePairState(h.state)
			return nil
		}
		h.state.ProbeCandidateSlot = slot
		h.state.ProbeCandidateItem = candidate
		h.state.ProbeCandidateAt = time.Now()
		// Positive-item probe updates are followed by 0x2748 in live equip flows.
		// Avoid duplicate 0x27D9/0x27DA bursts by letting 0x2748 own the ack path.
		return nil
	}

	itemID := resolveEquipmentProbeItem(h.state.EquippedBySlot, payload)
	if itemID <= 0 {
		return nil
	}

	if err := h.sendRaw(BuildPacket(MsgEquipmentDelta, buildEquipmentDeltaPayload(itemID))); err != nil {
		return fmt.Errorf("send 0x27D9 probe: %w", err)
	}
	if err := h.sendRaw(BuildPacket(MsgEquipmentDeltaAck, buildEquipmentDeltaAckPayload())); err != nil {
		return fmt.Errorf("send 0x27DA probe: %w", err)
	}
	h.state.EquipSyncNeedDelta = false
	clearProbePairState(h.state)
	return nil
}

func (d *inventoryDomain) persistSyncedSlot(activeChar *store.Character, slot, itemID int) error {
	if activeChar == nil || slot < 0 {
		return nil
	}
	if itemID < 0 {
		itemID = 0
	}
	ctx := context.Background()
	if err := d.handler.store.UpsertEquipmentSlot(ctx, activeChar.ID, slot, itemID, 0); err != nil {
		return err
	}
	return nil
}

func (d *inventoryDomain) applyCharacterSyncMoveHint(activeChar *store.Character, destinationSlot, itemID int) error {
	h := d.handler
	if h == nil || h.state == nil {
		return nil
	}
	if !shouldApplyCharacterSyncMoveHint(
		h.state.LastCharacterSyncMoveFrom,
		h.state.LastCharacterSyncMoveTo,
		destinationSlot,
		h.state.LastCharacterSyncMoveAt,
	) {
		return nil
	}

	fromSlot := d.resolveMoveSourceSlot(destinationSlot, itemID, h.state.LastCharacterSyncMoveFrom)
	clearCharacterSyncMoveHint(h.state)
	if fromSlot < 0 || fromSlot == destinationSlot {
		return nil
	}

	h.state.EquippedBySlot[fromSlot] = 0
	if err := d.persistSyncedSlot(activeChar, fromSlot, 0); err != nil {
		return err
	}
	return nil
}

func (d *inventoryDomain) clearOtherSlotsForItem(activeChar *store.Character, keepSlot, itemID int) error {
	if activeChar == nil || itemID <= 0 {
		return nil
	}
	h := d.handler
	if h == nil || h.state == nil {
		return nil
	}

	for slot, equipped := range h.state.EquippedBySlot {
		if slot == keepSlot || equipped != itemID {
			continue
		}
		h.state.EquippedBySlot[slot] = 0
		if err := d.persistSyncedSlot(activeChar, slot, 0); err != nil {
			return err
		}
	}
	return nil
}

func (d *inventoryDomain) resolveMoveSourceSlot(destinationSlot, itemID, hintedSource int) int {
	h := d.handler
	if h == nil || h.state == nil {
		return hintedSource
	}
	if hintedSource >= 0 && hintedSource != destinationSlot {
		if itemID <= 0 {
			return hintedSource
		}
		if h.state.EquippedBySlot[hintedSource] == itemID {
			return hintedSource
		}
	}
	if itemID <= 0 {
		return hintedSource
	}

	matches := 0
	source := -1
	for slot, equipped := range h.state.EquippedBySlot {
		if slot == destinationSlot || equipped != itemID {
			continue
		}
		matches++
		source = slot
	}
	if matches == 1 {
		return source
	}
	return hintedSource
}

const (
	equipmentSyncAckTailSeed    = uint32(0xBEB7DB18)
	equipmentSyncAckSessionTag  = uint32(0x00064AF4)
	equipmentSyncHintTokenXor   = uint32(0x0000121C)
	equipmentSyncHintWindow     = 2 * time.Second
	probePairSyncWindow         = 1500 * time.Millisecond
	characterSyncMoveHintWindow = 1500 * time.Millisecond
)

func (d *inventoryDomain) shouldEmitEquipmentDeltaForSync(itemID int) bool {
	h := d.handler
	if h == nil || h.state == nil {
		return false
	}
	if itemID <= 0 || !h.state.EquipSyncNeedDelta || h.state.LastEquipSyncHint.IsZero() {
		return false
	}
	return time.Since(h.state.LastEquipSyncHint) <= equipmentSyncHintWindow
}

func patchEquipmentSyncResponseTail(payload []byte, slot, itemID int) {
	if len(payload) < 36 {
		return
	}
	marker := equipmentSyncAckTailSeed ^ uint32(slot<<16) ^ uint32(itemID)
	if marker == binary.LittleEndian.Uint32(payload[28:32]) {
		marker ^= 0x13572468
	}
	binary.LittleEndian.PutUint32(payload[28:32], marker)
	binary.LittleEndian.PutUint32(payload[32:36], equipmentSyncAckSessionTag)
}

func buildEquipmentDeltaPayload(itemID int) []byte {
	payload := make([]byte, 60)
	binary.LittleEndian.PutUint32(payload[0:4], 0x458)
	binary.LittleEndian.PutUint32(payload[4:8], 0x35)
	binary.LittleEndian.PutUint32(payload[8:12], 0x2)
	binary.LittleEndian.PutUint32(payload[24:28], 0x834)
	binary.LittleEndian.PutUint32(payload[36:40], 0x0B54)
	if itemID > 0 {
		binary.LittleEndian.PutUint32(payload[52:56], uint32(itemID))
	}
	return payload
}

func buildEquipmentDeltaAckPayload() []byte {
	payload := make([]byte, 8)
	binary.LittleEndian.PutUint32(payload[0:4], 0x458)
	return payload
}

func buildSyntheticEquipmentSyncPayload(template []byte, slot, itemID int, hintCode uint32) []byte {
	resp := make([]byte, 36)
	if len(template) >= 24 {
		copy(resp[:24], template[:24])
	}
	if binary.LittleEndian.Uint32(resp[4:8]) == 0 {
		binary.LittleEndian.PutUint32(resp[4:8], 1)
	}
	if slot < 0 {
		slot = 0
	}
	if itemID < 0 {
		itemID = 0
	}
	binary.LittleEndian.PutUint32(resp[12:16], uint32(slot))
	binary.LittleEndian.PutUint32(resp[16:20], uint32(itemID))
	token := binary.LittleEndian.Uint32(resp[20:24])
	if hintCode != 0 {
		token = deriveEquipmentSyncTokenFromHint(hintCode)
	}
	if token == 0 {
		token = 0x4060CD75
	}
	binary.LittleEndian.PutUint32(resp[20:24], token)
	return resp
}

func deriveEquipmentSyncTokenFromHint(hintCode uint32) uint32 {
	return hintCode ^ equipmentSyncHintTokenXor
}

func resolveEquipmentProbeItem(equippedBySlot map[int]int, payload []byte) int {
	if candidate := probeItemCandidate(payload); candidate > 0 {
		return candidate
	}
	if len(payload) >= 8 {
		slot := int(int32(binary.LittleEndian.Uint32(payload[4:8])))
		if itemID, ok := equippedBySlot[slot]; ok && itemID > 0 {
			return itemID
		}
	}
	found := false
	bestSlot := 0
	bestItemID := 0
	for slot, itemID := range equippedBySlot {
		if itemID <= 0 {
			continue
		}
		if !found || slot < bestSlot {
			found = true
			bestSlot = slot
			bestItemID = itemID
		}
	}
	if found {
		return bestItemID
	}
	return 0
}

func probeItemCandidate(payload []byte) int {
	if len(payload) < 12 {
		return 0
	}
	return int(int32(binary.LittleEndian.Uint32(payload[8:12])))
}

func probeSlot(payload []byte) int {
	if len(payload) < 8 {
		return -1
	}
	return int(int32(binary.LittleEndian.Uint32(payload[4:8])))
}

func probeSignalsSlotClear(payload []byte) bool {
	if len(payload) < 28 {
		return false
	}
	if probeItemCandidate(payload) >= 0 {
		return false
	}

	w12 := binary.LittleEndian.Uint32(payload[12:16])
	w16 := binary.LittleEndian.Uint32(payload[16:20])
	w20 := binary.LittleEndian.Uint32(payload[20:24])
	w24 := binary.LittleEndian.Uint32(payload[24:28])
	if w12 != ^uint32(0) || w24 != 0 {
		return false
	}

	// Live traces show two close clear-probe layouts:
	// A: [12:16]=FFFFFFFF [16:20]=01010101 [20:24]=00000000 [24:28]=00000000
	// B: [12:16]=FFFFFFFF [16:20]=FFFFFFFF [20:24]=01010101 [24:28]=00000000
	return (w16 == 0x01010101 && w20 == 0) ||
		(w16 == ^uint32(0) && w20 == 0x01010101)
}

func shouldEmitSyntheticSyncAfterProbePair(slot, itemID int, at time.Time) bool {
	if slot < 0 || itemID <= 0 || at.IsZero() {
		return false
	}
	return time.Since(at) <= probePairSyncWindow
}

func shouldEmitSyntheticSyncAfterClearProbe(slot, itemID, clearSlot int, clearAt time.Time) bool {
	if slot < 0 || itemID <= 0 || clearSlot < 0 || clearAt.IsZero() {
		return false
	}
	return time.Since(clearAt) <= probePairSyncWindow
}

func parseCharacterSyncMoveHint(payload []byte) (fromSlot, toSlot int, ok bool) {
	if len(payload) < 12 {
		return -1, -1, false
	}
	if binary.LittleEndian.Uint32(payload[0:4]) != 0 {
		return -1, -1, false
	}

	fromSlot = int(int16(binary.LittleEndian.Uint16(payload[6:8])))
	toSlot = int(int16(binary.LittleEndian.Uint16(payload[10:12])))
	if toSlot < 0 {
		return fromSlot, toSlot, false
	}
	return fromSlot, toSlot, true
}

func shouldApplyCharacterSyncMoveHint(fromSlot, toSlot, destinationSlot int, at time.Time) bool {
	if fromSlot < -1 || toSlot < 0 || destinationSlot < 0 || toSlot != destinationSlot || at.IsZero() {
		return false
	}
	return time.Since(at) <= characterSyncMoveHintWindow
}

func clearProbeCandidate(state *connectionState) {
	if state == nil {
		return
	}
	state.ProbeCandidateSlot = -1
	state.ProbeCandidateItem = 0
	state.ProbeCandidateAt = time.Time{}
}

func clearLastClearProbe(state *connectionState) {
	if state == nil {
		return
	}
	state.LastClearProbeSlot = -1
	state.LastClearProbeAt = time.Time{}
}

func clearProbePairState(state *connectionState) {
	clearProbeCandidate(state)
	clearLastClearProbe(state)
}

func clearCharacterSyncMoveHint(state *connectionState) {
	if state == nil {
		return
	}
	state.LastCharacterSyncMoveFrom = -1
	state.LastCharacterSyncMoveTo = -1
	state.LastCharacterSyncMoveAt = time.Time{}
}
