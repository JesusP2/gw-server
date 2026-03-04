package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"time"

	gwschema "godswar-common/gwproto/schema"
	"godswar-game/store"
)

type worldDomain struct {
	handler *GameHandler
}

const (
	npcVisibilityRadius      = 80.0
	npcVisibilityCap         = 24
	npcVisibilitySpawnBurst  = 6
	npcVisibilityRadiusSq    = npcVisibilityRadius * npcVisibilityRadius
	npcVisibilityFallbackCap = 12
)

func (d *worldDomain) mainLoop(activeChar *store.Character) error {
	h := d.handler
	for {
		h.conn.SetReadDeadline(time.Now().Add(h.opts.IdleTimeout))
		pkt, err := h.recvPacket()
		if err != nil {
			if isTimeoutError(err) {
				return fmt.Errorf("world loop idle timeout after %s", h.opts.IdleTimeout)
			}
			return fmt.Errorf("recv world-loop packet: %w", err)
		}
		if err := d.handleWorldLoopPacket(activeChar, pkt); err != nil {
			return err
		}
	}
}

func (d *worldDomain) handleWorldLoopPacket(activeChar *store.Character, pkt *Packet) error {
	h := d.handler
	h.logClientPacket("world", pkt)

	switch pkt.MsgType {
	case MsgHeartbeatTick, MsgHeartbeatAlt:
		h.state.LastHeartbeat = time.Now()
		if err := d.emitCoreStateUpdates(activeChar); err != nil {
			return fmt.Errorf("emit core state updates on heartbeat: %w", err)
		}
		if err := d.syncNPCVisibility(activeChar); err != nil {
			return fmt.Errorf("sync npc visibility on heartbeat: %w", err)
		}
		return nil

	case MsgMoveUpdate:
		if err := d.handleMoveUpdate(activeChar, pkt.Payload); err != nil {
			return err
		}
		if err := d.emitCoreStateUpdates(activeChar); err != nil {
			return fmt.Errorf("emit core state updates on movement: %w", err)
		}
		if err := d.syncNPCVisibility(activeChar); err != nil {
			return fmt.Errorf("sync npc visibility on movement: %w", err)
		}
		return nil

	case MsgCombatUpdate:
		return h.combatDomain().handleCombatUpdate(activeChar, pkt.Payload)

	case MsgSkillUpgrade:
		return h.combatDomain().handleSkillUpgrade(activeChar, pkt.Payload)

	case MsgQuestNPC:
		return h.questDomain().handleQuestNPC(activeChar, pkt.Payload)

	case 0x2753, 0x2754, 0x277D, 0x277E:
		return h.inventoryDomain().handleEquipmentUpgrade(activeChar, pkt.MsgType, pkt.Payload)

	case MsgEquipmentSyncHint:
		// Client emits this shortly before equipment probe/sync bursts.
		// Keep a short-lived hint so 0x2748 can mirror remote 0x27D9/0x27DA sequencing.
		h.state.LastEquipSyncHint = time.Now()
		if len(pkt.Payload) >= 4 {
			h.state.LastEquipSyncHintCode = binary.LittleEndian.Uint32(pkt.Payload[0:4])
		}
		h.state.EquipSyncNeedDelta = true
		return nil

	case 0x2782:
		return h.inventoryDomain().handleEquipmentProbe(activeChar, pkt.Payload)

	case 0x2785:
		// Real captures show this as a one-way client notification in the common path.
		return nil

	case MsgCharacterSync:
		return h.inventoryDomain().handleCharacterSync(activeChar, pkt.Payload)

	case MsgEquipmentSync:
		return h.inventoryDomain().handleEquipmentSync(activeChar, pkt.Payload)

	default:
		return nil
	}
}

func (d *worldDomain) emitCoreStateUpdates(activeChar *store.Character) error {
	h := d.handler
	if activeChar == nil {
		return nil
	}
	playerEntityID := h.playerEntityID(activeChar)
	ctx := context.Background()
	stats, err := h.store.GetCharacterStats(ctx, activeChar.ID)
	if err != nil {
		return fmt.Errorf("load stats for core updates: %w", err)
	}

	if err := h.sendRaw(BuildPacket(MsgCoreStateA, buildCoreStateAPayload(
		playerEntityID,
		uint32(stats.HP),
		uint32(stats.MP),
	))); err != nil {
		return fmt.Errorf("send 0x2720: %w", err)
	}

	if err := h.sendRaw(BuildPacket(MsgCoreStateB, buildCoreStateBPayload(
		mathFloat32Bits(activeChar.X),
		mathFloat32Bits(activeChar.Y),
		mathFloat32Bits(activeChar.Z),
	))); err != nil {
		return fmt.Errorf("send 0x2721: %w", err)
	}

	if err := h.sendRaw(BuildPacket(MsgCoreStateC, buildCoreStateCPayload(
		playerEntityID,
		uint32(stats.Level),
		uint32(stats.XP),
	))); err != nil {
		return fmt.Errorf("send 0x2729: %w", err)
	}
	return nil
}

func (d *worldDomain) handleMoveUpdate(activeChar *store.Character, payload []byte) error {
	h := d.handler
	if activeChar == nil {
		return nil
	}
	move, err := gwschema.WrapMoveUpdate(payload)
	if err != nil {
		return nil
	}

	x := mathFloat32FromBits(move.XBits())
	y := mathFloat32FromBits(move.YBits())
	z := mathFloat32FromBits(move.ZBits())
	activeChar.X, activeChar.Y, activeChar.Z = x, y, z
	h.state.LastMovement = time.Now()

	ctx := context.Background()
	if err := h.store.UpdateCharacterPosition(ctx, activeChar.ID, activeChar.MapID, x, y, z); err != nil {
		return fmt.Errorf("persist movement 0x27D2: %w", err)
	}
	return nil
}

type npcDistanceCandidate struct {
	EntityID uint32
	DistSq   float64
}

func (d *worldDomain) syncNPCVisibility(activeChar *store.Character) error {
	h := d.handler
	if h == nil || h.state == nil || activeChar == nil {
		return nil
	}
	if len(h.state.WorldNPCByEntityID) == 0 {
		for entityID := range h.state.VisibleNPCEntityIDs {
			delete(h.state.VisibleNPCEntityIDs, entityID)
		}
		return nil
	}

	playerEntityID := h.playerEntityID(activeChar)
	candidates := make([]npcDistanceCandidate, 0, len(h.state.WorldNPCByEntityID))
	for entityID, npc := range h.state.WorldNPCByEntityID {
		distSq := npcDistSq(activeChar, npc)
		if distSq <= npcVisibilityRadiusSq {
			candidates = append(candidates, npcDistanceCandidate{EntityID: entityID, DistSq: distSq})
		}
	}
	if len(candidates) == 0 {
		// Fallback for sparse/approximate spawn coords from quest anchors.
		for entityID, npc := range h.state.WorldNPCByEntityID {
			candidates = append(candidates, npcDistanceCandidate{EntityID: entityID, DistSq: npcDistSq(activeChar, npc)})
		}
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].DistSq == candidates[j].DistSq {
			return candidates[i].EntityID < candidates[j].EntityID
		}
		return candidates[i].DistSq < candidates[j].DistSq
	})

	targetCap := npcVisibilityCap
	if len(candidates) > 0 && candidates[0].DistSq > npcVisibilityRadiusSq {
		targetCap = npcVisibilityFallbackCap
	}
	if len(candidates) > targetCap {
		candidates = candidates[:targetCap]
	}

	target := make(map[uint32]struct{}, len(candidates))
	for _, cand := range candidates {
		target[cand.EntityID] = struct{}{}
	}

	for entityID := range h.state.VisibleNPCEntityIDs {
		if _, keep := target[entityID]; keep {
			continue
		}
		if err := d.sendNPCVisibilityPair(playerEntityID, entityID, 0); err != nil {
			return err
		}
		log.Printf("[GAME] NPC leave player_entity=%d npc_entity=%d", playerEntityID, entityID)
		delete(h.state.VisibleNPCEntityIDs, entityID)
	}

	sent := 0
	for _, cand := range candidates {
		entityID := cand.EntityID
		if _, alreadyVisible := h.state.VisibleNPCEntityIDs[entityID]; alreadyVisible {
			continue
		}
		npc, ok := h.state.WorldNPCByEntityID[entityID]
		if !ok {
			continue
		}
		if _, sentDetail := h.state.SentNPCEntityDataIDs[entityID]; !sentDetail {
			if err := h.sendRaw(BuildPacket(MsgEntityData, buildNPCEntityDetailPayload(entityID, npc))); err != nil {
				return fmt.Errorf("send 0x272D npc entity detail entity=%d: %w", entityID, err)
			}
			h.state.SentNPCEntityDataIDs[entityID] = struct{}{}
		}
		if err := h.sendRaw(BuildPacket(MsgEntityVisual, buildNPCVisualPayload(entityID, npc))); err != nil {
			return fmt.Errorf("send 0x2724 npc visual entity=%d: %w", entityID, err)
		}
		if err := d.sendNPCVisibilityPair(playerEntityID, entityID, 1); err != nil {
			return err
		}
		if err := h.sendRaw(BuildPacket(MsgEntityAttr, buildEntityAttrPayload(entityID, 1))); err != nil {
			return fmt.Errorf("send 0x2852 npc entity attr entity=%d: %w", entityID, err)
		}
		log.Printf("[GAME] NPC enter player_entity=%d npc_entity=%d", playerEntityID, entityID)
		h.state.VisibleNPCEntityIDs[entityID] = struct{}{}
		sent++
		if sent >= npcVisibilitySpawnBurst {
			break
		}
	}
	return nil
}

func (d *worldDomain) sendNPCVisibilityPair(playerEntityID uint32, npcEntityID uint32, state uint32) error {
	h := d.handler
	if err := h.sendRaw(BuildPacket(MsgCoreStateC, buildCoreStateCPayload(playerEntityID, npcEntityID, state))); err != nil {
		return fmt.Errorf("send 0x2729 player->npc visibility state=%d player=%d npc=%d: %w",
			state, playerEntityID, npcEntityID, err)
	}
	if err := h.sendRaw(BuildPacket(MsgCoreStateC, buildCoreStateCPayload(npcEntityID, playerEntityID, state))); err != nil {
		return fmt.Errorf("send 0x2729 npc->player visibility state=%d npc=%d player=%d: %w",
			state, npcEntityID, playerEntityID, err)
	}
	return nil
}

func buildCoreStateAPayload(entityID uint32, hp uint32, mp uint32) []byte {
	msg := gwschema.NewCoreStateAPayload()
	msg.SetEntityID(entityID)
	msg.SetHP(hp)
	msg.SetMP(mp)
	return msg.Bytes()
}

func buildCoreStateBPayload(xBits uint32, yBits uint32, zBits uint32) []byte {
	msg := gwschema.NewCoreStateBPayload()
	msg.SetXBits(xBits)
	msg.SetYBits(yBits)
	msg.SetZBits(zBits)
	return msg.Bytes()
}

func buildCoreStateCPayload(a uint32, b uint32, c uint32) []byte {
	msg := gwschema.NewCoreStateCPayload()
	msg.SetValueA(a)
	msg.SetValueB(b)
	msg.SetValueC(c)
	return msg.Bytes()
}

func buildEntityAttrPayload(entityID uint32, state uint32) []byte {
	msg := gwschema.NewEntityAttrPayload()
	msg.SetEntityID(entityID)
	msg.SetState(state)
	return msg.Bytes()
}

func buildNPCVisualPayload(entityID uint32, npc store.WorldNPCSpawn) []byte {
	const payloadLen = 104
	const npcMapType = 1521

	payload := make([]byte, payloadLen)
	payload[0] = 0x11
	payload[1] = 0x01
	payload[2] = 0x01
	// payload[3] = 0x00
	binary.LittleEndian.PutUint32(payload[4:8], entityID)
	binary.LittleEndian.PutUint32(payload[8:12], 1)
	// payload[12:20] remain zero for static NPCs.
	binary.LittleEndian.PutUint32(payload[20:24], npcMapType)
	binary.LittleEndian.PutUint32(payload[24:28], mathFloat32Bits(npc.X))
	binary.LittleEndian.PutUint32(payload[28:32], mathFloat32Bits(npc.Heading))
	binary.LittleEndian.PutUint32(payload[32:36], mathFloat32Bits(npc.Y))
	binary.LittleEndian.PutUint32(payload[36:40], mathFloat32Bits(npc.Z))

	model := strings.TrimSpace(npc.ModelName)
	if model == "" || strings.EqualFold(model, "null") {
		model = strings.TrimSpace(npc.NPCKey)
	}
	if model == "" {
		model = strings.TrimSpace(npc.SpawnName)
	}
	if model != "" {
		copy(payload[40:], []byte(model))
	}
	return payload
}

func npcDistSq(activeChar *store.Character, npc store.WorldNPCSpawn) float64 {
	if activeChar == nil {
		return math.MaxFloat64
	}
	dx := float64(activeChar.X) - float64(npc.X)
	dy := float64(activeChar.Y) - float64(npc.Y)
	dz := float64(activeChar.Z) - float64(npc.Z)
	distXY := dx*dx + dy*dy
	distXZ := dx*dx + dz*dz
	if distXZ < distXY {
		return distXZ
	}
	return distXY
}

func buildEntityStateAPayload(entityID uint32, npc store.WorldNPCSpawn, state uint32) []byte {
	payload := make([]byte, 36)
	binary.LittleEndian.PutUint32(payload[0:4], entityID)
	binary.LittleEndian.PutUint32(payload[4:8], 1)
	binary.LittleEndian.PutUint32(payload[8:12], state)
	binary.LittleEndian.PutUint32(payload[12:16], mathFloat32Bits(npc.X))
	binary.LittleEndian.PutUint32(payload[16:20], 0)
	binary.LittleEndian.PutUint32(payload[20:24], mathFloat32Bits(npc.Y))
	binary.LittleEndian.PutUint32(payload[24:28], mathFloat32Bits(npc.Z))
	binary.LittleEndian.PutUint32(payload[28:32], 0)
	binary.LittleEndian.PutUint32(payload[32:36], 0)
	return payload
}

func buildEntityStateBPayload(entityID uint32, npc store.WorldNPCSpawn, action uint32) []byte {
	payload := make([]byte, 30)
	binary.LittleEndian.PutUint32(payload[0:4], entityID)
	binary.LittleEndian.PutUint32(payload[4:8], 1)
	binary.LittleEndian.PutUint32(payload[8:12], action)
	binary.LittleEndian.PutUint32(payload[12:16], mathFloat32Bits(npc.X))
	binary.LittleEndian.PutUint32(payload[16:20], 0)
	binary.LittleEndian.PutUint32(payload[20:24], mathFloat32Bits(npc.Y))
	binary.LittleEndian.PutUint32(payload[24:28], mathFloat32Bits(npc.Z))
	binary.LittleEndian.PutUint16(payload[28:30], 0)
	return payload
}
