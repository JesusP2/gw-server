package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"time"

	"godswar-game/store"
)

type worldDomain struct {
	handler *GameHandler
}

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
		return nil

	case MsgMoveUpdate:
		if err := d.handleMoveUpdate(activeChar, pkt.Payload); err != nil {
			return err
		}
		if err := d.emitCoreStateUpdates(activeChar); err != nil {
			return fmt.Errorf("emit core state updates on movement: %w", err)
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
	ctx := context.Background()
	stats, err := h.store.GetCharacterStats(ctx, activeChar.ID)
	if err != nil {
		return fmt.Errorf("load stats for core updates: %w", err)
	}

	if err := sendUint32Packet(h, MsgCoreStateA,
		uint32(activeChar.ID),
		uint32(stats.HP),
		uint32(stats.MP)); err != nil {
		return fmt.Errorf("send 0x2720: %w", err)
	}

	if err := sendUint32Packet(h, MsgCoreStateB,
		mathFloat32Bits(activeChar.X),
		mathFloat32Bits(activeChar.Y),
		mathFloat32Bits(activeChar.Z)); err != nil {
		return fmt.Errorf("send 0x2721: %w", err)
	}

	if err := sendUint32Packet(h, MsgCoreStateC,
		uint32(activeChar.ID),
		uint32(stats.Level),
		uint32(stats.XP)); err != nil {
		return fmt.Errorf("send 0x2729: %w", err)
	}
	return nil
}

func (d *worldDomain) handleMoveUpdate(activeChar *store.Character, payload []byte) error {
	h := d.handler
	if activeChar == nil || len(payload) < 16 {
		return nil
	}

	x := mathFloat32FromBits(binary.LittleEndian.Uint32(payload[4:8]))
	y := mathFloat32FromBits(binary.LittleEndian.Uint32(payload[8:12]))
	z := mathFloat32FromBits(binary.LittleEndian.Uint32(payload[12:16]))
	activeChar.X, activeChar.Y, activeChar.Z = x, y, z
	h.state.LastMovement = time.Now()

	ctx := context.Background()
	if err := h.store.UpdateCharacterPosition(ctx, activeChar.ID, activeChar.MapID, x, y, z); err != nil {
		return fmt.Errorf("persist movement 0x27D2: %w", err)
	}
	return nil
}
