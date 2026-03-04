package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"godswar-game/store"
)

type characterDomain struct {
	handler *GameHandler
}

func (d *characterDomain) runCharacterPhase(loginRes *loginPhaseResult) (*characterPhaseResult, error) {
	h := d.handler
	if loginRes.noCharActive {
		log.Printf("[GAME] no-character discovery mode active; logging client packets for create-role RE")
		return d.discoveryLoop(loginRes.session, loginRes.username, loginRes.token)
	}

	h.conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	var selectedBy2714 string

	for {
		pkt, err := h.recvPacket()
		if err != nil {
			return nil, fmt.Errorf("recv character-phase packet: %w", err)
		}
		h.logClientPacket("character", pkt)

		if pkt.MsgType == MsgRoleSelectReq {
			parsed := parseRoleSelectPayload(pkt.Payload)
			selectedBy2714 = parsed.CharacterName
			if selectedBy2714 != "" {
				log.Printf("[GAME] 0x2714 selected account=%q character=%q",
					parsed.AccountName, parsed.CharacterName)
			}
			continue
		}
		if pkt.MsgType != MsgAuthGameToken {
			return nil, fmt.Errorf("expected 0x%04X or 0x%04X in character phase, got 0x%04X", MsgRoleSelectReq, MsgAuthGameToken, pkt.MsgType)
		}

		username2, token2, tail2, err := parseGameAuthPayload(pkt.Payload)
		if err != nil {
			return nil, fmt.Errorf("parse 0x2716 payload: %w", err)
		}
		if token2 != loginRes.token {
			return nil, fmt.Errorf("0x2716 token mismatch: got=%q expected=%q", token2, loginRes.token)
		}
		if username2 != loginRes.username {
			log.Printf("[GAME] 0x2716 selected character=%q (account=%q)", username2, loginRes.username)
		}
		log.Printf("[GAME] 0x2716 accepted user=%q token=%q tail=0x%02X", username2, token2, tail2)

		selectedName := username2
		if selectedBy2714 != "" {
			selectedName = selectedBy2714
		}

		ctx := context.Background()
		charData, charErr := h.store.GetCharacterByAccountAndName(ctx, loginRes.session.AccountID, selectedName)
		if charErr != nil {
			log.Printf("[GAME] failed to load character from DB account_id=%d name=%q: %v", loginRes.session.AccountID, selectedName, charErr)
		}
		if charData == nil && loginRes.accountLatestChar != nil {
			charData = loginRes.accountLatestChar
			selectedName = charData.Name
			log.Printf("[GAME] character %q not found in DB, falling back to latest account character %q",
				username2, charData.Name)
		}

		return &characterPhaseResult{
			selectedName: selectedName,
			selectedChar: charData,
		}, nil
	}
}

func (d *characterDomain) runWorldBootstrapPhase(loginRes *loginPhaseResult, charRes *characterPhaseResult) error {
	h := d.handler
	if charRes.selectedChar != nil {
		ctx := context.Background()
		stats, err := h.store.GetCharacterStats(ctx, charRes.selectedChar.ID)
		if err != nil {
			return fmt.Errorf("load selected character stats: %w", err)
		}
		equipmentSlots, err := h.store.ListEquipmentSlots(ctx, charRes.selectedChar.ID)
		if err != nil {
			return fmt.Errorf("list selected character equipment slots: %w", err)
		}
		resolvedMapID, err := h.primeWorldState(charRes.selectedChar.MapID)
		if err != nil {
			return fmt.Errorf("prime world state map=%d: %w", charRes.selectedChar.MapID, err)
		}
		if resolvedMapID != charRes.selectedChar.MapID {
			if err := h.store.UpdateCharacterPosition(ctx, charRes.selectedChar.ID, resolvedMapID,
				charRes.selectedChar.X, charRes.selectedChar.Y, charRes.selectedChar.Z); err != nil {
				return fmt.Errorf("normalize character map id character=%d from=%d to=%d: %w",
					charRes.selectedChar.ID, charRes.selectedChar.MapID, resolvedMapID, err)
			}
			log.Printf("[GAME] normalized character map id character=%d from=%d to=%d",
				charRes.selectedChar.ID, charRes.selectedChar.MapID, resolvedMapID)
			charRes.selectedChar.MapID = resolvedMapID
		}
		log.Printf("[GAME] world state primed map=%d open_maps=%d npcs=%d mobs=%d",
			charRes.selectedChar.MapID, len(h.state.OpenViewMapIDs), len(h.state.WorldNPCByEntityID), len(h.state.WorldMobByEntityID))

		h.state.SelectedCharacterID = charRes.selectedChar.ID
		h.state.SelectedCharacterName = charRes.selectedChar.Name
		h.state.PlayerEntityID = h.playerEntityID(charRes.selectedChar)
		packets := h.buildCharacterBootstrapPackets(charRes.selectedChar, stats, equipmentSlots)
		if err := h.sendScript("db-bootstrap", packets); err != nil {
			return fmt.Errorf("send character bootstrap packets: %w", err)
		}
		log.Printf("[GAME] DB bootstrap complete for user=%q character=%q class=%d faction=%d level=%d",
			loginRes.username, charRes.selectedChar.Name, charRes.selectedChar.Class, charRes.selectedChar.Faction, stats.Level)
		return nil
	}

	if charRes.selectedName != "" {
		h.state.SelectedCharacterName = charRes.selectedName
	}
	if err := h.sendRaw(BuildPacket(MsgLoginComplete, nil)); err != nil {
		return fmt.Errorf("send fallback login-complete packet: %w", err)
	}
	log.Printf("[GAME] fallback bootstrap complete for user=%q selected=%q", loginRes.username, h.state.SelectedCharacterName)
	return nil
}

func (d *characterDomain) discoveryLoop(session *store.Session, username string, token string) (*characterPhaseResult, error) {
	h := d.handler
	var createdChar *store.Character
	if err := h.sendNoCharBootstrapPackets(); err != nil {
		return nil, fmt.Errorf("send no-character bootstrap packets: %w", err)
	}

	nextTick := time.Now().Add(noCharTickInterval)

	for {
		wait := time.Until(nextTick)
		if wait <= 0 {
			if err := h.sendNoCharTick("periodic"); err != nil {
				return nil, fmt.Errorf("send periodic 0x2736: %w", err)
			}
			nextTick = time.Now().Add(noCharTickInterval)
			continue
		}
		if wait > noCharPollStep {
			wait = noCharPollStep
		}

		h.conn.SetReadDeadline(time.Now().Add(wait))
		pkt, err := h.recvPacket()
		if err != nil {
			if isTimeoutError(err) {
				continue
			}
			return nil, fmt.Errorf("recv discovery packet: %w", err)
		}

		h.logClientPacket("discovery", pkt)
		if pkt.MsgType == MsgRoleCreateReq {
			charData, err := d.handleRoleCreate(session, pkt)
			if err != nil {
				log.Printf("[GAME] role-create handling failed: %v", err)
			} else if charData != nil {
				createdChar = charData
				if tickErr := h.sendNoCharTick("post-0x2713"); tickErr != nil {
					return nil, fmt.Errorf("send post-create 0x2736: %w", tickErr)
				}
				nextTick = time.Now().Add(noCharTickInterval)
			}
			continue
		}
		if pkt.MsgType != MsgAuthGameToken {
			continue
		}

		username2, token2, tail2, parseErr := parseGameAuthPayload(pkt.Payload)
		if parseErr != nil {
			log.Printf("[GAME] 0x2716 parse error: %v", parseErr)
			continue
		}
		if token2 != token {
			log.Printf("[GAME] 0x2716 token mismatch in discovery mode: got=%q expected=%q", token2, token)
			continue
		}
		if username2 != username {
			log.Printf("[GAME] 0x2716 selected character=%q (account=%q) tail=0x%02X", username2, username, tail2)
		} else {
			log.Printf("[GAME] 0x2716 accepted in discovery mode user=%q token=%q tail=0x%02X", username2, token2, tail2)
		}

		selected := createdChar
		if selected == nil {
			ctx := context.Background()
			lookedUp, lookupErr := h.store.GetCharacterByAccountAndName(ctx, session.AccountID, username2)
			if lookupErr != nil {
				log.Printf("[GAME] character lookup failed account_id=%d name=%q: %v", session.AccountID, username2, lookupErr)
			} else {
				selected = lookedUp
			}
		}
		selectedName := username2
		if selected != nil {
			selectedName = selected.Name
		}
		log.Printf("[GAME] discovery selected character=%q", selectedName)
		return &characterPhaseResult{
			selectedName: selectedName,
			selectedChar: selected,
		}, nil
	}
}

func (d *characterDomain) handleRoleCreate(session *store.Session, pkt *Packet) (*store.Character, error) {
	h := d.handler
	req, err := parseRoleCreatePayload(pkt.Payload)
	if err != nil {
		return nil, fmt.Errorf("parse 0x2713 payload: %w", err)
	}

	// Client create-role fieldA is inverse-faction encoded (0=Athens, 1=Sparta UI).
	// Internal server model uses Sparta=0, Athens=1.
	faction := mapFactionFromCreateField(req.FieldA)
	class := clampInt(int(req.FieldB), 0, 3)

	ctx := context.Background()
	created, createErr := h.store.CreateCharacter(ctx, session.AccountID, req.Name, class, faction)
	status := uint32(1)
	if createErr != nil {
		// Remote behavior indicates non-1 status for failures; use 2 for name conflict/validation.
		status = 2
		log.Printf("[GAME] role-create rejected name=%q account_id=%d: %v", req.Name, session.AccountID, createErr)
	} else {
		log.Printf("[GAME] role-create success account_id=%d char_id=%d name=%q class=%d faction=%d appearance=[%d,%d,%d,%d] motto=%q",
			session.AccountID, created.ID, created.Name, created.Class, created.Faction,
			req.FieldC, req.FieldD, req.FieldE, req.FieldF, req.ExtraText)
	}

	respPayload := buildRoleCreateRespPayload(MsgRoleCreateReq, status)
	if err := h.sendRaw(BuildPacket(MsgRoleCreateResp, respPayload)); err != nil {
		return nil, fmt.Errorf("send 0x27B4 response: %w", err)
	}
	log.Printf("[GAME] S→C discovery 0x%04X %s (%d bytes) status=%d",
		MsgRoleCreateResp, packetName(MsgRoleCreateResp), len(respPayload), status)
	if status != 1 {
		return nil, nil
	}
	return created, nil
}

func mapFactionFromCreateField(raw byte) int {
	switch raw {
	case 0:
		return 1
	case 1:
		return 0
	default:
		return clampInt(int(raw), 0, 1)
	}
}
