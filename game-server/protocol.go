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

	MsgHeartbeatTick = gwproto.MsgHeartbeatTick
	MsgHeartbeatAlt  = gwproto.MsgHeartbeatAlt
	MsgMoveUpdate    = 0x27D2
	MsgCoreStateA    = 0x2720
	MsgCoreStateB    = 0x2721
	MsgCoreStateC    = 0x2729
	MsgCombatUpdate  = gwproto.MsgCombatUpdate
	MsgSkillUpgrade  = gwproto.MsgSkillUpgrade
	MsgQuestNPC      = gwproto.MsgQuestNPC
	MsgCharacterSync = gwproto.MsgCharacterSync
	MsgCombatDamage  = 0x273D
	MsgCombatPerform = 0x273E
	MsgCombatCluster = 0x273F
)
