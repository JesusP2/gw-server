package main

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"

	"godswar-game/store"
)

func utf16LEZ(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, 0, len(u)*2+2)
	for _, v := range u {
		var b [2]byte
		binary.LittleEndian.PutUint16(b[:], v)
		out = append(out, b[:]...)
	}
	out = append(out, 0, 0)
	return out
}

func TestParseGameAuthPayload(t *testing.T) {
	payload := make([]byte, 58)
	copy(payload[0:32], "lotuz")
	copy(payload[32:57], "TOKEN_123")
	payload[57] = 0x01

	user, token, tail, err := parseGameAuthPayload(payload)
	if err != nil {
		t.Fatalf("parseGameAuthPayload: %v", err)
	}
	if user != "lotuz" || token != "TOKEN_123" || tail != 0x01 {
		t.Fatalf("unexpected parsed values user=%q token=%q tail=0x%02X", user, token, tail)
	}
}

func TestParseGameAuthPayloadErrors(t *testing.T) {
	if _, _, _, err := parseGameAuthPayload(make([]byte, 57)); err == nil {
		t.Fatalf("expected short payload error")
	}

	noUser := make([]byte, 58)
	copy(noUser[32:57], "token")
	if _, _, _, err := parseGameAuthPayload(noUser); err == nil {
		t.Fatalf("expected empty username error")
	}

	noToken := make([]byte, 58)
	copy(noToken[0:32], "user")
	if _, _, _, err := parseGameAuthPayload(noToken); err == nil {
		t.Fatalf("expected empty token error")
	}
}

func TestParseRoleCreatePayload(t *testing.T) {
	payload := make([]byte, 38)
	copy(payload[0:32], "NewHero")
	payload[32] = 1
	payload[33] = 2
	payload[34] = 3
	payload[35] = 4
	payload[36] = 5
	payload[37] = 6
	payload = append(payload, utf16LEZ("For Sparta")...)

	req, err := parseRoleCreatePayload(payload)
	if err != nil {
		t.Fatalf("parseRoleCreatePayload: %v", err)
	}
	if req.Name != "NewHero" {
		t.Fatalf("name: got %q want %q", req.Name, "NewHero")
	}
	if req.FieldA != 1 || req.FieldB != 2 || req.FieldC != 3 || req.FieldD != 4 || req.FieldE != 5 || req.FieldF != 6 {
		t.Fatalf("unexpected fields: %+v", req)
	}
	if req.ExtraText != "For Sparta" {
		t.Fatalf("extra text: got %q want %q", req.ExtraText, "For Sparta")
	}
}

func TestParseRoleCreatePayloadErrors(t *testing.T) {
	if _, err := parseRoleCreatePayload(make([]byte, 10)); err == nil {
		t.Fatalf("expected short payload error")
	}
	emptyName := make([]byte, 38)
	if _, err := parseRoleCreatePayload(emptyName); err == nil {
		t.Fatalf("expected empty name error")
	}
}

func TestBuildRoleCreateRespPayload(t *testing.T) {
	payload := buildRoleCreateRespPayload(0x2713, 2)
	if len(payload) != 8 {
		t.Fatalf("payload len: got %d want 8", len(payload))
	}
	if got := binary.LittleEndian.Uint32(payload[0:4]); got != 0x2713 {
		t.Fatalf("request msg: got 0x%X want 0x2713", got)
	}
	if got := binary.LittleEndian.Uint32(payload[4:8]); got != 2 {
		t.Fatalf("status: got %d want 2", got)
	}
}

func TestDecodeUTF16LEZ(t *testing.T) {
	if got := decodeUTF16LEZ(nil); got != "" {
		t.Fatalf("nil decode: got %q want empty", got)
	}
	if got := decodeUTF16LEZ([]byte{0x41, 0x00, 0x00}); got != "A" {
		t.Fatalf("odd length decode: got %q want %q", got, "A")
	}
	if got := decodeUTF16LEZ(utf16LEZ("Athens")); got != "Athens" {
		t.Fatalf("decode: got %q want %q", got, "Athens")
	}
}

func TestPatchAuthPlayerInfoPayload(t *testing.T) {
	payload := make([]byte, 184)
	for i := range payload {
		payload[i] = 0xFF
	}
	ch := &store.Character{Name: "Hero", Level: 500, Class: -3, Faction: 5}

	patchAuthPlayerInfoPayload(payload, ch)

	if payload[0] != 1 {
		t.Fatalf("status byte not patched")
	}
	if got := trimNullString(payload[1:33]); got != "Hero" {
		t.Fatalf("name patch: got %q", got)
	}
	if got := payload[0x23]; got != 255 {
		t.Fatalf("level clamp: got %d want 255", got)
	}
	if got := payload[0x24]; got != 0 {
		t.Fatalf("class clamp: got %d want 0", got)
	}
	if got := payload[0x29]; got != 1 {
		t.Fatalf("faction clamp: got %d want 1", got)
	}
	if got := payload[0xA4]; got != 1 {
		t.Fatalf("faction mirror: got %d want 1", got)
	}
}

func TestPatchPlayerPayloads(t *testing.T) {
	ch := &store.Character{
		ID:      42,
		Name:    "DBName",
		Level:   89,
		Class:   2,
		Faction: 1,
		MapID:   321,
		X:       15.5,
		Y:       -42.25,
		Z:       3.0,
	}
	stats := &store.CharacterStats{Level: 12}

	full := make([]byte, 100)
	patchPlayerFullDataPayload(full, ch, stats)
	if got := binary.LittleEndian.Uint32(full[0:4]); got != 42 {
		t.Fatalf("full-data id patch: got %d want 42", got)
	}
	if got := trimNullString(full[4:36]); got != "DBName" {
		t.Fatalf("full-data name patch: got %q", got)
	}
	if full[0x24] != 12 || full[0x25] != 2 || full[0x26] != 1 {
		t.Fatalf("full-data stats patch mismatch: level=%d class=%d faction=%d", full[0x24], full[0x25], full[0x26])
	}
	if got := full[0x2A]; got != 12 {
		t.Fatalf("full-data secondary level mismatch: got %d want 12", got)
	}
	if got := binary.LittleEndian.Uint32(full[0x30:0x34]); got != 321 {
		t.Fatalf("full-data map mismatch: got %d want 321", got)
	}
	if x := mathFloat32FromBits(binary.LittleEndian.Uint32(full[0x34:0x38])); x != 15.5 {
		t.Fatalf("full-data x mismatch: got %v want 15.5", x)
	}
	if y := mathFloat32FromBits(binary.LittleEndian.Uint32(full[0x38:0x3C])); y != 3.0 {
		t.Fatalf("full-data y mismatch: got %v want 3.0", y)
	}
	if z := mathFloat32FromBits(binary.LittleEndian.Uint32(full[0x3C:0x40])); z != -42.25 {
		t.Fatalf("full-data z mismatch: got %v want -42.25", z)
	}

	brief := make([]byte, 0x60)
	patchPlayerBriefPayload(brief, ch, stats)
	if got := trimNullString(brief[0:32]); got != "DBName" {
		t.Fatalf("brief name patch: got %q", got)
	}
	if brief[0x20] != 1 || brief[0x21] != 2 {
		t.Fatalf("brief class/faction mismatch: faction=%d class=%d", brief[0x20], brief[0x21])
	}
	if lvl := binary.LittleEndian.Uint32(brief[0x5C:0x60]); lvl != 12 {
		t.Fatalf("brief level mismatch: got %d want 12", lvl)
	}
}

func TestPatchPreScriptForNoChar(t *testing.T) {
	h := &GameHandler{
		script: &StartupScript{
			PreToken: []scriptedPacket{
				{MsgType: MsgAuthPlayerInfo, Payload: make([]byte, 184)},
			},
		},
		opts: HandlerOptions{NoCharFaction: 1},
	}

	patched, replaced := h.patchPreScriptForNoChar()
	if !replaced {
		t.Fatalf("expected replacement when AUTH_PLAYER_INFO exists")
	}
	if len(patched) != 1 || patched[0].MsgType != MsgAuthPlayerInfo {
		t.Fatalf("unexpected patched pre script: %+v", patched)
	}
	if patched[0].Payload[0x29] != 1 || patched[0].Payload[0xA4] != 1 {
		t.Fatalf("no-char payload faction not patched")
	}

	h.script = &StartupScript{PreToken: []scriptedPacket{{MsgType: 0x2876, Payload: []byte{1}}}}
	patched, replaced = h.patchPreScriptForNoChar()
	if replaced {
		t.Fatalf("expected append path when AUTH_PLAYER_INFO is missing")
	}
	if len(patched) != 2 || patched[1].MsgType != MsgAuthPlayerInfo {
		t.Fatalf("expected appended AUTH_PLAYER_INFO packet")
	}
}

func TestPatchPreAndPostScriptForCharacter(t *testing.T) {
	ch := &store.Character{Name: "Chosen", Level: 77, Class: 3, Faction: 0}
	h := &GameHandler{
		script: &StartupScript{
			PreToken: []scriptedPacket{
				{MsgType: MsgAuthPlayerInfo, Payload: make([]byte, 184)},
			},
			PostToken: []scriptedPacket{
				{MsgType: MsgPlayerFullData, Payload: make([]byte, 100)},
				{MsgType: MsgPlayerBrief, Payload: make([]byte, 0x60)},
			},
		},
	}

	pre, replaced := h.patchPreScriptForCharacter(ch)
	if !replaced {
		t.Fatalf("expected AUTH_PLAYER_INFO replacement")
	}
	if got := trimNullString(pre[0].Payload[1:33]); got != "Chosen" {
		t.Fatalf("pre script name patch: got %q", got)
	}

	post := h.patchPostScriptForCharacter(h.script.PostToken, ch, &store.CharacterStats{Level: 77}, nil)
	if got := trimNullString(post[0].Payload[4:36]); got != "Chosen" {
		t.Fatalf("post full-data name patch: got %q", got)
	}
	if got := trimNullString(post[1].Payload[:32]); got != "Chosen" {
		t.Fatalf("post brief name patch: got %q", got)
	}
}

func TestBuildNoCharPayloads(t *testing.T) {
	intro := buildNoCharIntroTickPayload()
	if len(intro) != 133 {
		t.Fatalf("intro len: got %d want 133", len(intro))
	}
	if got := binary.LittleEndian.Uint32(intro[0:4]); got != 0x19 {
		t.Fatalf("intro header: got 0x%X want 0x19", got)
	}

	tick := buildNoCharPeriodicTickPayload()
	if len(tick) != 133 {
		t.Fatalf("periodic len: got %d want 133", len(tick))
	}

	text := buildNoCharRoleTextPayload()
	if len(text) == 0 {
		t.Fatalf("role text payload should not be empty")
	}
}

func TestParseRoleSelectPayload(t *testing.T) {
	payload := make([]byte, 64)
	copy(payload[0:32], "account_name")
	copy(payload[32:64], "selected_char")

	req := parseRoleSelectPayload(payload)
	if req.AccountName != "account_name" {
		t.Fatalf("account parse mismatch: got %q", req.AccountName)
	}
	if req.CharacterName != "selected_char" {
		t.Fatalf("character parse mismatch: got %q", req.CharacterName)
	}

	fallback := parseRoleSelectPayload([]byte("only_one_field\x00"))
	if fallback.CharacterName != "only_one_field" {
		t.Fatalf("fallback character mismatch: got %q", fallback.CharacterName)
	}
}

func TestMapFactionFromCreateField(t *testing.T) {
	if got := mapFactionFromCreateField(0); got != 1 {
		t.Fatalf("field=0 faction mismatch: got %d want 1", got)
	}
	if got := mapFactionFromCreateField(1); got != 0 {
		t.Fatalf("field=1 faction mismatch: got %d want 0", got)
	}
}

func TestBuildCapturedCharacterSyncResponseFull(t *testing.T) {
	req := make([]byte, 80)
	binary.LittleEndian.PutUint32(req[0:4], 0)
	binary.LittleEndian.PutUint32(req[4:8], 0xFFFF000A)
	binary.LittleEndian.PutUint32(req[8:12], 1)

	resp, ok := buildCapturedCharacterSyncResponse(req)
	if !ok {
		t.Fatalf("expected capture-shape response")
	}
	if len(resp) != 38 {
		t.Fatalf("response len mismatch: got %d want 38", len(resp))
	}
	if got := binary.LittleEndian.Uint32(resp[0:4]); got != 0x458 {
		t.Fatalf("response id mismatch: got 0x%X want 0x458", got)
	}
	if got := binary.LittleEndian.Uint32(resp[4:8]); got != 0xFFFF000A {
		t.Fatalf("response fieldA mismatch: got 0x%X", got)
	}
	if got := binary.LittleEndian.Uint32(resp[8:12]); got != 1 {
		t.Fatalf("response fieldB mismatch: got 0x%X", got)
	}
	if got := binary.LittleEndian.Uint32(resp[12:16]); got != ^uint32(0) {
		t.Fatalf("response marker mismatch: got 0x%X", got)
	}
}

func TestBuildCapturedCharacterSyncResponseCompact(t *testing.T) {
	req := make([]byte, 16)
	binary.LittleEndian.PutUint32(req[0:4], 0x01D11544)
	binary.LittleEndian.PutUint32(req[4:8], 0x00010000)
	binary.LittleEndian.PutUint32(req[8:12], ^uint32(0))

	resp, ok := buildCapturedCharacterSyncResponse(req)
	if !ok {
		t.Fatalf("expected compact capture-shape response")
	}
	if len(resp) != 12 {
		t.Fatalf("response len mismatch: got %d want 12", len(resp))
	}
	if got := binary.LittleEndian.Uint32(resp[0:4]); got != 0x458 {
		t.Fatalf("response id mismatch: got 0x%X want 0x458", got)
	}
	if got := binary.LittleEndian.Uint32(resp[4:8]); got != 0x00010000 {
		t.Fatalf("response fieldA mismatch: got 0x%X", got)
	}
	if got := binary.LittleEndian.Uint32(resp[8:12]); got != ^uint32(0) {
		t.Fatalf("response fieldB mismatch: got 0x%X", got)
	}
}

func TestFilterStarterPostPackets(t *testing.T) {
	in := []scriptedPacket{
		{MsgType: MsgPlayerFullData, Payload: []byte{1}},
		{MsgType: 0x2859, Payload: []byte{2}},
		{MsgType: 0x2731, Payload: []byte{3}}, // should be removed for starter path
		{MsgType: 0x276A, Payload: []byte{4}}, // should be removed for starter path
		{MsgType: 0x27FD, Payload: []byte{5}},
		{MsgType: 0x27D4, Payload: []byte{7}},
		{MsgType: 0x2746, Payload: []byte{8}},
		{MsgType: 0x2748, Payload: []byte{6}},
		{MsgType: MsgLoginComplete, Payload: []byte{}},
	}
	got := filterStarterPostPackets(in)
	if len(got) != 7 {
		t.Fatalf("filtered packet count: got %d want 7", len(got))
	}
	for _, pkt := range got {
		if pkt.MsgType == 0x276A || pkt.MsgType == 0x2731 {
			t.Fatalf("unexpected retained packet type 0x%04X", pkt.MsgType)
		}
	}
}

func TestFilterPreBootstrapPackets(t *testing.T) {
	in := []scriptedPacket{
		{MsgType: 0x2876, Payload: []byte{1}},
		{MsgType: MsgAuthPlayerInfo, Payload: []byte{2}},
		{MsgType: MsgRoleSelectTick, Payload: []byte{3}}, // should be removed
		{MsgType: MsgRoleCreateResp, Payload: []byte{4}}, // should be removed
	}
	got := filterPreBootstrapPackets(in)
	if len(got) != 2 {
		t.Fatalf("filtered packet count: got %d want 2", len(got))
	}
	if got[0].MsgType != 0x2876 || got[1].MsgType != MsgAuthPlayerInfo {
		t.Fatalf("unexpected retained pre packet types: 0x%04X 0x%04X", got[0].MsgType, got[1].MsgType)
	}
}

func TestPatchBootstrapEquipmentSyncPayload(t *testing.T) {
	payload := make([]byte, 36)
	binary.LittleEndian.PutUint32(payload[12:16], 2)
	binary.LittleEndian.PutUint32(payload[16:20], 7777)

	equipmentBySlot := map[int]store.EquipmentSlot{
		2: {Slot: 2, ItemID: 9001},
	}
	patchBootstrapEquipmentSyncPayload(payload, equipmentBySlot)

	if got := binary.LittleEndian.Uint32(payload[16:20]); got != 9001 {
		t.Fatalf("equipment slot item mismatch: got %d want 9001", got)
	}
	if got := binary.LittleEndian.Uint32(payload[32:36]); got != equipmentSyncAckSessionTag {
		t.Fatalf("equipment sync session tag mismatch: got 0x%08X want 0x%08X", got, equipmentSyncAckSessionTag)
	}

	// Slots missing in DB should bootstrap as empty.
	binary.LittleEndian.PutUint32(payload[12:16], 5)
	binary.LittleEndian.PutUint32(payload[16:20], 9001)
	patchBootstrapEquipmentSyncPayload(payload, equipmentBySlot)
	if got := binary.LittleEndian.Uint32(payload[16:20]); got != ^uint32(0) {
		t.Fatalf("missing slot should become empty marker, got 0x%08X", got)
	}
}

func TestBuildNPCEntityDataBootstrapPacketsUsesEntityIDs(t *testing.T) {
	npcs := []store.WorldNPCSpawn{
		{EntityID: 10525, NPCKey: "Athens_001", Sex: 1},
		{EntityID: 10526, NPCKey: "Athens_002", Sex: 1},
		{EntityID: 10527, NPCKey: "Athens_003", Sex: 1},
		{EntityID: 10528, NPCKey: "Athens_004", Sex: 1},
		{EntityID: 10529, NPCKey: "Athens_005", Sex: 2},
		{EntityID: 10530, NPCKey: "Athens_006", Sex: 1},
		{EntityID: 10531, NPCKey: "Athens_007", Sex: 1},
		{EntityID: 10532, NPCKey: "Athens_008", Sex: 1},
		{EntityID: 10533, NPCKey: "Athens_009", Sex: 1},
		{EntityID: 10534, NPCKey: "Athens_010", Sex: 2},
		{EntityID: 10535, NPCKey: "Athens_011", Sex: 2},
		{EntityID: 10536, NPCKey: "Athens_012", Sex: 1},
		{EntityID: 10537, NPCKey: "Athens_013", Sex: 1},
	}

	packets := buildNPCEntityDataBootstrapPackets(1112, npcs)
	if len(packets) != bootstrapNPCEntityGroupCount*bootstrapNPCEntityPacketsPerGroup {
		t.Fatalf("packet count: got %d want %d", len(packets), bootstrapNPCEntityGroupCount*bootstrapNPCEntityPacketsPerGroup)
	}
	for i, pkt := range packets {
		if pkt.MsgType != MsgNPCEntityData {
			t.Fatalf("packet %d type: got 0x%04X want 0x%04X", i, pkt.MsgType, MsgNPCEntityData)
		}
		if len(pkt.Payload) != bootstrapNPCEntityDataPayloadLen {
			t.Fatalf("packet %d payload len: got %d want %d", i, len(pkt.Payload), bootstrapNPCEntityDataPayloadLen)
		}
	}

	first := packets[0].Payload
	if got := binary.LittleEndian.Uint32(first[0:4]); got != 1112 {
		t.Fatalf("first packet self entity: got %d want 1112", got)
	}
	if got := binary.LittleEndian.Uint32(first[4:8]); got != bootstrapNPCEntityGroupCount {
		t.Fatalf("first packet group count: got %d want %d", got, bootstrapNPCEntityGroupCount)
	}
	if first[12] != 0 || first[13] != 0 || first[14] != 0x58 {
		t.Fatalf("first packet tags mismatch: [%d %d %d]", first[12], first[13], first[14])
	}

	// Packet #0 should carry first 12 IDs.
	for slot := 0; slot < bootstrapNPCEntitySlotsPerPacket; slot++ {
		off := 20 + slot*bootstrapNPCEntityBlockSpan
		got := binary.LittleEndian.Uint32(first[off : off+4])
		if got != npcs[slot].EntityID {
			t.Fatalf("packet0 slot%d id: got %d want %d", slot, got, npcs[slot].EntityID)
		}
		anchor := binary.LittleEndian.Uint64(first[off+64 : off+72])
		wantAnchor := bootstrapNPCEntityAnchorBase | uint64(npcs[slot].EntityID)
		if anchor != wantAnchor {
			t.Fatalf("packet0 slot%d anchor: got 0x%X want 0x%X", slot, anchor, wantAnchor)
		}
	}
	if got := first[20+24 : 20+28]; got[0] != 0x01 || got[1] != 0x01 || got[2] != 0x01 || got[3] != 0x01 {
		t.Fatalf("packet0 slot0 style mismatch: got % X", got)
	}
	if got := first[(20+4*bootstrapNPCEntityBlockSpan)+24 : (20+4*bootstrapNPCEntityBlockSpan)+28]; got[0] != 0x01 || got[1] != 0x01 || got[2] != 0x00 || got[3] != 0x05 {
		t.Fatalf("packet0 slot4 style mismatch: got % X", got)
	}

	// Packet #1 should carry only the 13th ID then empty sentinels.
	second := packets[1].Payload
	if second[12] != 0 || second[13] != 12 || second[14] != 0x58 {
		t.Fatalf("second packet tags mismatch: [%d %d %d]", second[12], second[13], second[14])
	}
	if got := binary.LittleEndian.Uint32(second[20:24]); got != npcs[12].EntityID {
		t.Fatalf("packet1 slot0 id: got %d want %d", got, npcs[12].EntityID)
	}
	for slot := 1; slot < bootstrapNPCEntitySlotsPerPacket; slot++ {
		off := 20 + slot*bootstrapNPCEntityBlockSpan
		got := binary.LittleEndian.Uint32(second[off : off+4])
		if got != ^uint32(0) {
			t.Fatalf("packet1 slot%d expected empty marker, got 0x%08X", slot, got)
		}
	}
}

func TestBuildNPCEntitySyncBootstrapPacketsUsesSlotIndices(t *testing.T) {
	packets := buildNPCEntitySyncBootstrapPackets(nil)
	want := bootstrapNPCEntityGroupCount * 24
	if len(packets) != want {
		t.Fatalf("packet count: got %d want %d", len(packets), want)
	}

	first := packets[0]
	if first.MsgType != MsgEquipmentSync {
		t.Fatalf("packet type mismatch: got 0x%04X want 0x%04X", first.MsgType, MsgEquipmentSync)
	}
	if len(first.Payload) != bootstrapEquipmentSyncPayloadLen {
		t.Fatalf("packet payload len mismatch: got %d want %d", len(first.Payload), bootstrapEquipmentSyncPayloadLen)
	}
	if got := binary.LittleEndian.Uint32(first.Payload[8:12]); got != 0 {
		t.Fatalf("packet group mismatch: got %d want 0", got)
	}
	if got := binary.LittleEndian.Uint32(first.Payload[12:16]); got != 0 {
		t.Fatalf("packet slot mismatch: got %d want 0", got)
	}
	if got := binary.LittleEndian.Uint32(first.Payload[16:20]); got != 0 {
		t.Fatalf("packet item mismatch: got %d want 0", got)
	}
	if got := binary.LittleEndian.Uint32(first.Payload[28:32]); got != 0x0019FCC4 {
		t.Fatalf("packet ack lo mismatch: got 0x%08X want 0x0019FCC4", got)
	}
	if got := binary.LittleEndian.Uint32(first.Payload[32:36]); got != 0x007FE49B {
		t.Fatalf("packet ack hi mismatch: got 0x%08X want 0x007FE49B", got)
	}

	lastFirstGroup := packets[23]
	if got := binary.LittleEndian.Uint32(lastFirstGroup.Payload[16:20]); got != 23 {
		t.Fatalf("last slot item mismatch: got %d want 23", got)
	}
}

func TestSortedNPCEntityIDs(t *testing.T) {
	npcs := map[uint32]store.WorldNPCSpawn{
		10530: {},
		0:     {},
		10525: {},
		10528: {},
	}
	ids := sortedNPCEntityIDs(npcs)
	want := []uint32{10525, 10528, 10530}
	if len(ids) != len(want) {
		t.Fatalf("sorted ids len: got %d want %d", len(ids), len(want))
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("sorted ids[%d]: got %d want %d", i, ids[i], want[i])
		}
	}
}

func TestSortedNPCSpawns(t *testing.T) {
	npcs := map[uint32]store.WorldNPCSpawn{
		10530: {NPCKey: "Athens_030"},
		0:     {NPCKey: "Athens_000"},
		10525: {NPCKey: "Athens_025"},
		10528: {NPCKey: "Athens_028"},
	}
	out := sortedNPCSpawns(npcs)
	if len(out) != 3 {
		t.Fatalf("sorted spawns len: got %d want 3", len(out))
	}
	if out[0].EntityID != 10525 || out[1].EntityID != 10528 || out[2].EntityID != 10530 {
		t.Fatalf("sorted spawns entity order mismatch: got [%d,%d,%d]", out[0].EntityID, out[1].EntityID, out[2].EntityID)
	}
}

func TestDeriveNPCBootstrapStyle(t *testing.T) {
	if got := deriveNPCBootstrapStyle(store.WorldNPCSpawn{NPCKey: "Athens_045", Sex: 1}); got != [4]byte{0x01, 0x01, 0x01, 0x2D} {
		t.Fatalf("style for male npc mismatch: got % X", got)
	}
	if got := deriveNPCBootstrapStyle(store.WorldNPCSpawn{NPCKey: "Athens_010", Sex: 2}); got != [4]byte{0x01, 0x01, 0x00, 0x0A} {
		t.Fatalf("style for female npc mismatch: got % X", got)
	}
	if got := deriveNPCBootstrapStyle(store.WorldNPCSpawn{NPCKey: "Athens", Sex: 1}); got != [4]byte{0x01, 0x01, 0x01, 0x01} {
		t.Fatalf("style fallback mismatch: got % X", got)
	}
}

func TestShouldDumpPayload(t *testing.T) {
	h := &GameHandler{opts: HandlerOptions{DumpPayloadBytes: 32}}
	if h.shouldDumpPayload(&Packet{MsgType: MsgHeartbeatTick, Payload: []byte{1}}) {
		t.Fatalf("heartbeat should not be dumped")
	}
	if h.shouldDumpPayload(&Packet{MsgType: 0x27d2, Payload: []byte{1}}) {
		t.Fatalf("movement should not be dumped")
	}
	if !h.shouldDumpPayload(&Packet{MsgType: MsgRoleCreateReq, Payload: []byte{1, 2}}) {
		t.Fatalf("expected non-heartbeat packet to be dumped")
	}

	h.opts.DumpPayloadBytes = 0
	if h.shouldDumpPayload(&Packet{MsgType: MsgRoleCreateReq, Payload: []byte{1}}) {
		t.Fatalf("dump-bytes=0 should disable payload dump")
	}
}

func TestClampInt(t *testing.T) {
	if got := clampInt(-1, 0, 10); got != 0 {
		t.Fatalf("clamp low: got %d", got)
	}
	if got := clampInt(11, 0, 10); got != 10 {
		t.Fatalf("clamp high: got %d", got)
	}
	if got := clampInt(3, 0, 10); got != 3 {
		t.Fatalf("clamp in-range: got %d", got)
	}
}

func TestPlayerEntityIDPrefersSelectedCharacter(t *testing.T) {
	h := &GameHandler{state: newConnectionState()}
	ch := &store.Character{ID: 42}
	if got := h.playerEntityID(ch); got != 42 {
		t.Fatalf("entity id: got %d want 42", got)
	}
	if h.state.PlayerEntityID != 42 {
		t.Fatalf("state entity id: got %d want 42", h.state.PlayerEntityID)
	}
}

func TestPlayerEntityIDFallsBackToOne(t *testing.T) {
	h := &GameHandler{state: newConnectionState()}
	if got := h.playerEntityID(nil); got != 1 {
		t.Fatalf("entity id fallback: got %d want 1", got)
	}
}

func TestConnectionPhaseTransitionGuards(t *testing.T) {
	h := &GameHandler{state: newConnectionState()}

	if err := h.transition(phaseWorldLoop); err == nil {
		t.Fatalf("expected init->world_loop transition to fail")
	}
	if h.state.Phase != phaseInit {
		t.Fatalf("phase mutated on invalid transition: %s", h.state.Phase)
	}

	sequence := []connectionPhase{
		phaseLogin,
		phaseCharacterPath,
		phaseWorldBootstrap,
		phaseWorldLoop,
	}
	for _, next := range sequence {
		if err := h.transition(next); err != nil {
			t.Fatalf("expected transition to %s, got err: %v", next, err)
		}
	}

	if err := h.transition(phaseCharacterPath); err == nil {
		t.Fatalf("expected world_loop->character_path transition to fail")
	}
	if h.state.Phase != phaseWorldLoop {
		t.Fatalf("phase mutated on invalid backward transition: %s", h.state.Phase)
	}
}
