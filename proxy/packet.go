package main

import (
	"encoding/binary"
	"fmt"

	"godswar-common/gwproto"
)

const (
	HeaderSize    = gwproto.HeaderSize    // 2 (length) + 2 (msg_type)
	MaxPacketSize = gwproto.MaxPacketSize // enforced by client
)

// Packet represents a single decoded game protocol message.
type Packet struct {
	Length   uint16 // total packet size including canonical 4-byte header
	MsgType  uint16 // message type (0x271f-0x2875 for game, small values for auth)
	RouteID  uint16 // optional route/channel prefix observed on some server streams
	HasRoute bool   // true when packet decoded from route-prefixed frame
	Payload  []byte // raw payload bytes (length - 4)
}

// Name returns the human-readable name for this message type.
func (p *Packet) Name() string {
	if name, ok := MsgNames[p.MsgType]; ok {
		return name
	}
	return fmt.Sprintf("UNKNOWN_%04X", p.MsgType)
}

// PacketReader buffers a decrypted TCP stream and extracts complete packets.
type PacketReader struct {
	buf         []byte
	resyncDrops uint64
}

// Write appends decrypted data to the internal buffer.
func (r *PacketReader) Write(data []byte) {
	r.buf = append(r.buf, data...)
}

// Peek returns up to the first n buffered bytes (copy).
func (r *PacketReader) Peek(n int) []byte {
	if n <= 0 || len(r.buf) == 0 {
		return nil
	}
	if n > len(r.buf) {
		n = len(r.buf)
	}
	out := make([]byte, n)
	copy(out, r.buf[:n])
	return out
}

// Next extracts the next complete packet from the buffer, if available.
// Returns nil, false if insufficient data for a complete packet.
func (r *PacketReader) Next() (*Packet, bool) {
	for {
		if len(r.buf) < 4 {
			return nil, false
		}

		// Primary format: [len(2)][msg(2)][payload...]
		length := binary.LittleEndian.Uint16(r.buf[0:2])
		if length >= HeaderSize && length <= MaxPacketSize {
			msgType := binary.LittleEndian.Uint16(r.buf[2:4])
			if !isLikelyMsgType(msgType) {
				// Keep scanning; this is likely a false header while desynced.
				goto tryRoute
			}
			if len(r.buf) < int(length) {
				return nil, false
			}
			payload := make([]byte, int(length)-HeaderSize)
			copy(payload, r.buf[HeaderSize:int(length)])
			r.buf = r.buf[int(length):]
			return &Packet{
				Length:  length,
				MsgType: msgType,
				Payload: payload,
			}, true
		}

		// Fallback format observed in live S→C streams:
		// [route(2)][len(2)][msg(2)][payload...]
		// where len keeps canonical semantics (4-byte header + payload).
	tryRoute:
		if len(r.buf) < 6 {
			// Could still be a fragmented route-prefixed frame.
			return nil, false
		}
		routeID := binary.LittleEndian.Uint16(r.buf[0:2])
		length = binary.LittleEndian.Uint16(r.buf[2:4])
		if isLikelyRouteID(routeID) && length >= HeaderSize && length <= MaxPacketSize {
			msgType := binary.LittleEndian.Uint16(r.buf[4:6])
			if !isLikelyMsgType(msgType) {
				goto resync
			}
			total := int(length) + 2 // extra 2-byte route prefix
			if len(r.buf) < total {
				return nil, false
			}
			payload := make([]byte, int(length)-HeaderSize)
			copy(payload, r.buf[6:total])
			r.buf = r.buf[total:]
			return &Packet{
				Length:   length,
				MsgType:  msgType,
				RouteID:  routeID,
				HasRoute: true,
				Payload:  payload,
			}, true
		}

		// Resync: drop one byte and keep scanning for a valid header.
	resync:
		r.buf = r.buf[1:]
		r.resyncDrops++
	}
}

// Buffered returns the number of bytes waiting in the buffer.
func (r *PacketReader) Buffered() int {
	return len(r.buf)
}

// ResyncDrops returns how many bytes were discarded to recover framing.
func (r *PacketReader) ResyncDrops() uint64 {
	return r.resyncDrops
}

func isLikelyRouteID(routeID uint16) bool {
	// Observed values are small (e.g. 0x0002). Keep this narrow to avoid
	// false positives when recovering from corrupted/decrypted noise.
	return routeID <= 0x0010
}

func isLikelyMsgType(msgType uint16) bool {
	if msgType >= 0x2700 && msgType <= 0x2900 {
		return true
	}
	switch msgType {
	case 0x0001, 0x0003, 0x0004, 0x0006, 0x0007:
		return true
	default:
		return false
	}
}

// MsgNames maps message type IDs to human-readable names.
// Sourced from message_protocol.md, symbols_messages.txt, and live traffic analysis.
var MsgNames = map[uint16]string{
	// Auth protocol (observed from live traffic on port 5999)
	0x0001: "AUTH_LOGIN_REQ",   // C→S: auth request (contains "he" sub-cmd + hash)
	0x0003: "AUTH_ACK",         // S→C: auth acknowledgement
	0x0004: "AUTH_LOGIN_DATA",  // C→S: login data (contains "ol" sub-cmd + account)
	0x0006: "AUTH_SESSION_REQ", // C→S: session request with token
	0x0007: "AUTH_SERVER_INFO", // S→C: server details

	// Auth protocol — game-range IDs used during auth
	0x2710: "AUTH_GAME_LOGIN",    // C→S: username + session token to game server
	0x2711: "AUTH_GAME_REDIRECT", // S→C: game server IP + port + session token
	0x2712: "AUTH_PLAYER_INFO",   // S→C: player name + stats summary
	0x2715: "AUTH_UNKNOWN_2715",
	0x2716: "AUTH_GAME_TOKEN", // C→S: username + session token (game verify)
	0x2717: "AUTH_UNKNOWN_2717",

	// Main dispatch — handshake / login / core
	0x271c: "MSG_INVITER_TIP",
	0x271e: "MSG_INVITER_CHECK",
	0x271f: "MSG_HEARTBEAT_TICK", // C→S keepalive every ~2sec, 4 bytes [5B 16 81 00]
	0x2729: "MSG_ENTITY_STATE",
	0x272a: "MSG_COMBAT_UPDATE",
	0x272b: "MSG_PLAYER_FULL_SYNC",
	0x272d: "MSG_ENTITY_DATA",
	0x272f: "MSG_PLAYER_ID",
	0x2730: "MSG_PASSWORD_UPDATE",
	0x2732: "MSG_CHARACTER_STATS",
	0x2723: "MSG_PLAYER_FULL_DATA", // S→C: full character state (1624 bytes)
	0x2725: "MSG_UNKNOWN_2725",
	0x2731: "MSG_NPC_ENTITY_DATA", // S→C: NPC/entity records (888 bytes each)
	0x2733: "MSG_UNKNOWN_2733",
	0x2735: "MSG_UNKNOWN_2735",
	0x273b: "MSG_UNKNOWN_273B",

	// Skills / combat
	0x2738: "MSG_SKILL",
	0x2739: "MSG_ACTIVESKILL_INFO",
	0x273a: "MSG_PASSIVESKILL_INFO",
	0x273c: "MSG_EFFECT",
	0x273d: "MSG_MAGIC_DAMAGE",
	0x273e: "MSG_MAGIC_PERFORM",
	0x273f: "MSG_MAGIC_CLUSTER_DAMAGE",
	0x2740: "MSG_LEARN",
	0x2741: "MSG_SKILL_UPGRADE",

	// Quest / NPC
	0x2742: "MSG_QUEST_NPC",
	0x2743: "MSG_COMPLEX_HANDLER",
	0x2744: "MSG_CHARACTER_DATA",
	0x2745: "MSG_UNKNOWN_2745",
	0x2746: "MSG_UNKNOWN_2746",
	0x2747: "MSG_UNKNOWN_2747",
	0x2748: "MSG_UNKNOWN_2748",
	0x2749: "MSG_UNKNOWN_2749",
	0x274a: "MSG_UNKNOWN_274A",
	0x274b: "MSG_UNKNOWN_274B",
	0x274c: "MSG_UNKNOWN_274C",
	0x274d: "MSG_UNKNOWN_274D",
	0x274e: "MSG_UNKNOWN_274E",
	0x274f: "MSG_UNKNOWN_274F",
	0x2751: "MSG_UNKNOWN_2751",
	0x2752: "MSG_UNKNOWN_2752",
	0x2753: "MSG_UNKNOWN_2753",
	0x2756: "MSG_UNKNOWN_2756",
	0x2757: "MSG_UNKNOWN_2757",
	0x2758: "MSG_UNKNOWN_2758",
	0x2759: "MSG_UNKNOWN_2759",
	0x275a: "MSG_UNKNOWN_275A",
	0x275b: "MSG_UNKNOWN_275B",
	0x275c: "MSG_UNKNOWN_275C",
	0x275d: "MSG_UNKNOWN_275D",
	0x275e: "MSG_UNKNOWN_275E",
	0x275f: "MSG_UNKNOWN_275F",
	0x2760: "MSG_UNKNOWN_2760",
	0x2761: "MSG_UNKNOWN_2761",
	0x2762: "MSG_UNKNOWN_2762",
	0x2763: "MSG_UNKNOWN_2763",
	0x2764: "MSG_UNKNOWN_2764",
	0x2765: "MSG_UNKNOWN_2765",
	0x2766: "MSG_UNKNOWN_2766",
	0x2767: "MSG_UNKNOWN_2767",
	0x2768: "MSG_UNKNOWN_2768",
	0x2769: "MSG_UNKNOWN_2769",
	0x276a: "MSG_UNKNOWN_276A",
	0x276c: "MSG_UNKNOWN_276C",
	0x276d: "MSG_UNKNOWN_276D",
	0x276e: "MSG_UNKNOWN_276E",
	0x276f: "MSG_UNKNOWN_276F",
	0x2770: "MSG_UNKNOWN_2770",
	0x2778: "MSG_UNKNOWN_2778",
	0x2779: "MSG_UNKNOWN_2779",
	0x277a: "MSG_UNKNOWN_277A",
	0x277c: "MSG_UNKNOWN_277C",
	0x277d: "MSG_UNKNOWN_277D",
	0x2780: "MSG_UNKNOWN_2780",
	0x2781: "MSG_UNKNOWN_2781",
	0x2783: "MSG_UNKNOWN_2783",
	0x2784: "MSG_UNKNOWN_2784",
	0x2788: "MSG_UNKNOWN_2788",
	0x2789: "MSG_UNKNOWN_2789",
	0x278a: "MSG_UNKNOWN_278A",

	// Team / party
	0x278b: "MSG_TEAM_INVITE",
	0x278c: "MSG_TEAM_REQUEST",
	0x278d: "MSG_TEAMINFO",
	0x278f: "MSG_TEAM_DELETE",
	0x2793: "MSG_TEAM_TIP",
	0x2795: "MSG_TEAM_REFLASH",
	0x2796: "MSG_TEAM_DESTROY",

	// Instance / dungeon
	0x27a9: "MSG_UNKNOWN_27A9",
	0x27b5: "MSG_SKILLPOINT_UPGRADE",
	0x27b6: "MSG_SYN_GAMEDATA",
	0x27b7: "MSG_STATUS",
	0x27ba: "MSG_UNKNOWN_27BA",
	0x27bb: "MSG_SKILL_INTERRUPT",

	0x27a0: "MSG_UNKNOWN_27A0",

	// More unknowns
	0x27c2: "MSG_UNKNOWN_27C2",
	0x27c3: "MSG_UNKNOWN_27C3",
	0x27c4: "MSG_UNKNOWN_27C4",
	0x27c5: "MSG_UNKNOWN_27C5",
	0x27c6: "MSG_UNKNOWN_27C6",
	0x27c8: "MSG_UNKNOWN_27C8",
	0x27c9: "MSG_UNKNOWN_27C9",
	0x27ca: "MSG_UNKNOWN_27CA",
	0x27cb: "MSG_UNKNOWN_27CB",
	0x27cc: "MSG_UNKNOWN_27CC",
	0x27cd: "MSG_UNKNOWN_27CD",
	0x27cf: "MSG_TARGETINFO",
	0x27d2: "MSG_MOVE_UPDATE", // C→S: position update (16 bytes: sub-type + x/y/z floats)
	0x27d3: "MSG_UNKNOWN_27D3",
	0x27d4: "MSG_UNKNOWN_27D4",
	0x27d5: "MSG_UNKNOWN_27D5",
	0x27d6: "MSG_UNKNOWN_27D6",
	0x27d7: "MSG_GUILD_NAME", // S→C: guild name + info
	0x27d8: "MSG_UNKNOWN_27D8",
	0x27d9: "MSG_UNKNOWN_27D9",
	0x27da: "MSG_UNKNOWN_27DA",
	0x27db: "MSG_UNKNOWN_27DB",
	0x27dc: "MSG_UNKNOWN_27DC",
	0x27dd: "MSG_UNKNOWN_27DD",
	0x27de: "MSG_UNKNOWN_27DE",

	// Instance system
	0x27e8: "MSG_REPETITION_NOTICE",
	0x27ea: "MSG_REPETITION_REFLASH",
	0x27ec: "MSG_REPETITION_LEADER_CHECK",
	0x27ee: "MSG_REPETITION_CODE",
	0x27ef: "MSG_REPETITION_QUE_INFO",
	0x27f0: "MSG_REPETITION_INVITE_OK",
	0x27f1: "MSG_REPETITION_SEPARATE",
	0x27f2: "MSG_REPETITION_PLAYER_RETURN",
	0x27f3: "MSG_REPETITION_RESULT",
	0x27f5: "MSG_REPETITION_FIGHT_INFO",
	0x27f6: "MSG_REPETITION_REWARD",
	0x27f7: "MSG_REPETITION_RESET",
	0x27f8: "MSG_REPETITION_SYN",
	0x27f9: "MSG_REPETITION_INVITE_OK2",

	// Apprentice / mentor
	0x27fa: "MSG_PRENTICE",
	0x27fb: "MSG_PRENTICELIST",
	0x27fc: "MSG_PRENITCE_TIP",

	// Guild / consortia
	0x27fd: "MSG_GUILD_RANGE",
	0x2839: "MSG_GUILD_DATA",
	0x283b: "MSG_FACTIONBUILDINGLIST",
	0x283c: "MSG_FACTIONBUILDING",
	0x283d: "MSG_FACTIONBUILDING_TIP",

	// Pet system
	0x2840: "MSG_PET_1",
	0x2841: "MSG_PET_2",
	0x2842: "MSG_PET_3",
	0x2843: "MSG_PET_4",

	// Social / misc
	0x2844: "MSG_UI_DATA",
	0x2847: "MSG_UNKNOWN_2847",
	0x2808: "MSG_UNKNOWN_2808",
	0x2848: "MSG_HEARTBEAT",
	0x2849: "MSG_INSTANCE_GROUP",
	0x284a: "MSG_MARRIAGE",
	0x284b: "MSG_SYN_MARRIAGE",
	0x284c: "MSG_UNKNOWN_284C",
	0x284d: "MSG_UNKNOWN_284D",
	0x284e: "MSG_UNKNOWN_284E",
	0x284f: "MSG_UNKNOWN_284F",
	0x2851: "MSG_CHANGE_CLASS",
	0x2852: "MSG_ENTITY_ATTR",
	0x2853: "MSG_TIME_PRIZE",
	0x2854: "MSG_TIME_PRIZE_RETURN",
	0x2855: "MSG_OFFLINE_PRIZE",
	0x2856: "MSG_PRIZE_1",
	0x2857: "MSG_PRIZE_2",
	0x2859: "MSG_OPEN_VIEWMAP_ID",
	0x285a: "MSG_UNKNOWN_285A",
	0x285b: "MSG_UNKNOWN_285B",

	// Entity messages
	0x285e: "MSG_ENTITY_UPDATE_1",
	0x285f: "MSG_ENTITY_UPDATE_2",
	0x2860: "MSG_ENTITY_UPDATE_3",
	0x2861: "MSG_ENTITY_UPDATE_4",
	0x2862: "MSG_ENTITY_UPDATE_5",
	0x2863: "MSG_ENTITY_UPDATE_6",
	0x2864: "MSG_ENTITY_UPDATE_7",
	0x2865: "MSG_ENTITY_UPDATE_8",
	0x2866: "MSG_ENTITY_HANDLER_1",
	0x2869: "MSG_ENTITY_HANDLER_2",
	0x2873: "MSG_HANDLER_2873",
	0x2874: "MSG_HANDLER_2874",
	0x2875: "MSG_HANDLER_2875",
	0x2876: "MSG_RESOURCE_HASH", // S→C: resource file MD5 hashes during game init
}

// RekeyMsgTypes lists message types that trigger ChangeCode rekeying.
var RekeyMsgTypes = map[uint16]bool{
	0x272b: true, // MSG_PLAYER_FULL_SYNC
	0x2730: true, // MSG_PASSWORD_UPDATE
	0x2744: true, // MSG_CHARACTER_DATA
}
