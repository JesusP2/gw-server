package main

import (
	"context"
	"fmt"
	"log"
	"time"
)

func (h *GameHandler) runLoginPhase() (*loginPhaseResult, error) {
	h.conn.SetReadDeadline(time.Now().Add(30 * time.Second))

	loginPkt, err := h.recvPacket()
	if err != nil {
		return nil, fmt.Errorf("recv initial packet: %w", err)
	}
	if loginPkt.MsgType != MsgAuthGameLogin {
		return nil, fmt.Errorf("expected 0x%04X in login phase, got 0x%04X", MsgAuthGameLogin, loginPkt.MsgType)
	}

	username, token, tail, err := parseGameAuthPayload(loginPkt.Payload)
	if err != nil {
		return nil, fmt.Errorf("parse 0x2710 payload: %w", err)
	}

	ctx := context.Background()
	session, ok, err := h.store.ConsumeSession(ctx, token, username)
	if err != nil {
		return nil, fmt.Errorf("validate session token: %w", err)
	}
	if !ok {
		return nil, fmt.Errorf("invalid/expired/consumed token for username=%q", username)
	}

	h.state.AccountID = session.AccountID
	h.state.AccountUsername = username
	h.state.SessionToken = token
	log.Printf("[GAME] 0x2710 accepted user=%q token=%q tail=0x%02X account_id=%d", username, token, tail, session.AccountID)

	latestChar, latestErr := h.store.GetLatestCharacterByAccount(ctx, session.AccountID)
	if latestErr != nil {
		return nil, fmt.Errorf("probe existing characters account_id=%d: %w", session.AccountID, latestErr)
	}

	noCharActive := latestChar == nil
	if noCharActive {
		log.Printf("[GAME] account_id=%d has no characters; entering create-role discovery flow", session.AccountID)
	} else {
		log.Printf("[GAME] account_id=%d has character name=%q; entering normal character flow",
			session.AccountID, latestChar.Name)
	}

	if noCharActive {
		payload := buildNoCharPlayerInfoPayload(h.opts.NoCharFaction)
		if err := h.sendRaw(BuildPacket(MsgAuthPlayerInfo, payload)); err != nil {
			return nil, fmt.Errorf("send AUTH_PLAYER_INFO no-character: %w", err)
		}
		log.Printf("[GAME] S→C login 0x%04X %s (%d bytes) mode=no-character faction=%d",
			MsgAuthPlayerInfo, packetName(MsgAuthPlayerInfo), len(payload), h.opts.NoCharFaction)
	} else {
		payload := buildCharacterPlayerInfoPayload(latestChar)
		if err := h.sendRaw(BuildPacket(MsgAuthPlayerInfo, payload)); err != nil {
			return nil, fmt.Errorf("send AUTH_PLAYER_INFO character: %w", err)
		}
		log.Printf("[GAME] S→C login 0x%04X %s (%d bytes) character=%q",
			MsgAuthPlayerInfo, packetName(MsgAuthPlayerInfo), len(payload), latestChar.Name)
	}

	return &loginPhaseResult{
		session:           session,
		username:          username,
		token:             token,
		noCharActive:      noCharActive,
		accountLatestChar: latestChar,
	}, nil
}
