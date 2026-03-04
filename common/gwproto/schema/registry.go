package schema

import "godswar-common/gwproto"

// MessageSchema captures lightweight payload-shape metadata for high-impact
// message IDs. It is intentionally incomplete and expanded incrementally.
type MessageSchema struct {
	MsgType  uint16
	Name     string
	MinLen   int
	FixedLen int
	Variable bool
	Notes    string
}

var messageSchemas = map[uint16]MessageSchema{
	gwproto.MsgCharacterSync: {
		MsgType:  gwproto.MsgCharacterSync,
		Name:     "MSG_CHARACTER_SYNC",
		MinLen:   12,
		FixedLen: -1,
		Variable: true,
		Notes:    "Client sync requests: compact and full variants.",
	},
	0x2731: {
		MsgType:  0x2731,
		Name:     "MSG_NPC_ENTITY_DATA",
		MinLen:   NPCEntityDataPayloadLen,
		FixedLen: NPCEntityDataPayloadLen,
		Variable: false,
		Notes:    "Bootstrap slab with 12 NPC entries per packet.",
	},
	0x2720: {
		MsgType:  0x2720,
		Name:     "MSG_CORE_STATE_A",
		MinLen:   CoreStatePayloadLen,
		FixedLen: CoreStatePayloadLen,
		Variable: false,
		Notes:    "Entity+HP+MP snapshot.",
	},
	0x2721: {
		MsgType:  0x2721,
		Name:     "MSG_CORE_STATE_B",
		MinLen:   CoreStatePayloadLen,
		FixedLen: CoreStatePayloadLen,
		Variable: false,
		Notes:    "Position vector snapshot (float32 bits).",
	},
	0x2729: {
		MsgType:  0x2729,
		Name:     "MSG_CORE_STATE_C",
		MinLen:   CoreStatePayloadLen,
		FixedLen: CoreStatePayloadLen,
		Variable: false,
		Notes:    "General triplet state payload.",
	},
	0x272D: {
		MsgType:  0x272D,
		Name:     "MSG_ENTITY_DATA",
		MinLen:   NPCEntityDetailPayloadLen,
		FixedLen: NPCEntityDetailPayloadLen,
		Variable: false,
		Notes:    "NPC entity detail payload used for interaction probes.",
	},
	0x2852: {
		MsgType:  0x2852,
		Name:     "MSG_ENTITY_ATTR",
		MinLen:   EntityAttrPayloadLen,
		FixedLen: EntityAttrPayloadLen,
		Variable: false,
		Notes:    "Entity attribute/state update packet.",
	},
	0x2748: {
		MsgType:  0x2748,
		Name:     "MSG_EQUIPMENT_SYNC",
		MinLen:   EquipmentSyncMinPayloadLen,
		FixedLen: -1,
		Variable: true,
		Notes:    "Slot+item sync; 36-byte variant carries ack tail marker/session.",
	},
	0x27D9: {
		MsgType:  0x27D9,
		Name:     "MSG_EQUIPMENT_DELTA",
		MinLen:   EquipmentDeltaPayloadLen,
		FixedLen: EquipmentDeltaPayloadLen,
		Variable: false,
		Notes:    "Equipment state delta envelope carrying item id at offset 52.",
	},
	0x27D2: {
		MsgType:  0x27D2,
		Name:     "MSG_MOVE_UPDATE",
		MinLen:   MoveUpdateMinPayloadLen,
		FixedLen: -1,
		Variable: true,
		Notes:    "Movement update with entity+xyz prefix and optional tail.",
	},
	0x27DA: {
		MsgType:  0x27DA,
		Name:     "MSG_EQUIPMENT_DELTA_ACK",
		MinLen:   EquipmentDeltaAckPayloadLen,
		FixedLen: EquipmentDeltaAckPayloadLen,
		Variable: false,
		Notes:    "Short ack packet after equipment delta.",
	},
}

// LookupMessageSchema returns known schema metadata for msgType.
func LookupMessageSchema(msgType uint16) (MessageSchema, bool) {
	s, ok := messageSchemas[msgType]
	return s, ok
}
