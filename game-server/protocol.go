package main

import "godswar-common/gwproto"

const (
	MsgAuthGameLogin  = gwproto.MsgAuthGameLogin
	MsgRoleCreateReq  = gwproto.MsgRoleCreateReq
	MsgRoleSelectReq  = gwproto.MsgRoleSelectReq
	MsgAuthPlayerInfo = gwproto.MsgAuthPlayerInfo
	MsgLoginComplete  = gwproto.MsgLoginComplete
	MsgAuthGameToken  = gwproto.MsgAuthGameToken
	MsgRoleSelectText = gwproto.MsgRoleSelectText
	MsgRoleSelectTick = gwproto.MsgRoleSelectTick
	MsgRoleCreateResp = gwproto.MsgRoleCreateResp
	MsgPlayerFullData = gwproto.MsgPlayerFullData
	MsgPlayerBrief    = 0x273B
	MsgOpenViewMapID  = 0x2859
	MsgEntityVisual   = 0x2724
	MsgNPCEntityData  = 0x2731
	MsgEntityData     = 0x272D
	MsgUnknown2746    = 0x2746
	MsgUnknown276A    = 0x276A

	MsgHeartbeatTick     = gwproto.MsgHeartbeatTick
	MsgHeartbeatAlt      = gwproto.MsgHeartbeatAlt
	MsgMoveUpdate        = 0x27D2
	MsgUnknown27D4       = 0x27D4
	MsgGuildRange        = 0x27FD
	MsgCoreStateA        = 0x2720
	MsgCoreStateB        = 0x2721
	MsgCoreStateC        = 0x2729
	MsgEntityAttr        = 0x2852
	MsgCombatUpdate      = gwproto.MsgCombatUpdate
	MsgSkillUpgrade      = gwproto.MsgSkillUpgrade
	MsgQuestNPC          = gwproto.MsgQuestNPC
	MsgCharacterSync     = gwproto.MsgCharacterSync
	MsgCombatDamage      = 0x273D
	MsgCombatPerform     = 0x273E
	MsgCombatCluster     = 0x273F
	MsgEquipmentSyncHint = 0x27D8
	MsgEquipmentDelta    = 0x27D9
	MsgEquipmentDeltaAck = 0x27DA
	MsgEquipmentSync     = 0x2748
)
