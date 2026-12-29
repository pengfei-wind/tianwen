package social

import (
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
)

// 聊天、好友、组队与场景广播对外暴露的统一协议与状态接口

func ParseChatChannelToggle(pkt *protocol.Packet) (channel int16, enabled bool, ok bool) {
	return parseChatChannelToggle(pkt)
}

func (e *Env[S]) HandleChatPacket(s S, pkt *protocol.Packet) {
	e.handleChatPacket(s, pkt)
}

func (e *Env[S]) HandleFriendPacket(s S, pkt *protocol.Packet) {
	e.handleFriendPacket(s, pkt)
}

func (e *Env[S]) HandleFriendRequest(s S, targetID int32, targetName string) {
	e.handleFriendRequest(s, targetID, targetName)
}

func (e *Env[S]) HandleQuickMatchFriends(s S) {
	e.handleQuickMatchFriends(s)
}

func (e *Env[S]) SendFriendNotice(s S, msg string) {
	e.sendFriendNotice(s, msg)
}

func (e *Env[S]) SyncFriendsAndBlacklistOnLogin(s S) {
	e.syncFriendsAndBlacklistOnLogin(s)
}

func NewFriendSyncPacket(subCmd int8, entries []FriendSyncEntry) *protocol.Packet {
	return newFriendSyncPacket(subCmd, entries)
}

func NewFriendRemovePacket(charID int32) *protocol.Packet {
	return newFriendRemovePacket(charID)
}

func NewFriendIntimacyPacket(charID, intimacy int32) *protocol.Packet {
	return newFriendIntimacyPacket(charID, intimacy)
}

const (
	ChatChannelWorld        = chatChannelWorld
	FriendPushAddFriends    = friendPushAddFriends
	FriendPushAddBlack      = friendPushAddBlack
	FriendGiftIntimacyDelta = friendGiftIntimacyDelta
	SceneDespawnCoord       = sceneDespawnCoord
	MaxTeamMembers          = maxTeamMembers
)

// Session 返回场景条目的在线会话
func (e sceneEntry[S]) Session() S {
	return e.session
}

// Snapshot 返回场景条目的玩家快照
func (e sceneEntry[S]) Snapshot() ScenePlayerSnapshot {
	return e.snapshot
}

func (e *Env[S]) HandleTeamPacket(s S, pkt *protocol.Packet) {
	e.handleTeamPacket(s, pkt)
}

func (e *Env[S]) HandleTeamInvite(s S, selfID, targetID int32) {
	e.handleTeamInvite(s, selfID, targetID)
}

func (e *Env[S]) BroadcastTeamLeave(s S, charID int32, charName string) {
	e.broadcastTeamLeave(s, charID, charName)
}

func (e *Env[S]) HandleTeamDisconnect(s S, charID int32, charName string) {
	e.handleTeamDisconnect(s, charID, charName)
}

func (e *Env[S]) TryReconnectTeam(s S, charID int32, charName string) bool {
	return e.tryReconnectTeam(s, charID, charName)
}

func (e *Env[S]) SyncExistingTeamOnLogin(s S, charID int32) bool {
	return e.syncExistingTeamOnLogin(s, charID)
}

func (e *Env[S]) ResyncTeamState(charID int32) {
	e.resyncTeamState(charID)
}

func (e *Env[S]) SelfStatusFlags(charID int32) int32 {
	return e.computeScenePlayerFlags(charID, false, false)
}

func (e *Env[S]) SyncSelfStatusFlags(charID int32) {
	e.syncSelfStatusFlags(charID)
}

func (e *Env[S]) BroadcastTeamVitals(s S, charID int32, pkt *protocol.Packet) {
	e.broadcastTeamVitals(s, charID, pkt)
}

func (e *Env[S]) EnableTeamFollow(charID int32) {
	e.enableTeamFollow(charID)
}

func (e *Env[S]) LeadTeamFollow(s S, leaderID, mapID int32, oldX, oldY, newX, newY int16) {
	e.leadTeamFollow(s, leaderID, mapID, oldX, oldY, newX, newY)
}

func (e *Env[S]) LeadTeamThroughPortal(s S, leaderID, targetMapID int32, targetX, targetY int16) {
	e.leadTeamThroughPortal(s, leaderID, targetMapID, targetX, targetY)
}

func (e *Env[S]) SnapshotFromPlayer(s S) (ScenePlayerSnapshot, bool) {
	return e.snapshotFromPlayer(s)
}

func (e *Env[S]) BroadcastPlayerAppearance(s S, extraClearClasses ...int8) {
	e.broadcastPlayerAppearance(s, extraClearClasses...)
}

func (e *Env[S]) BroadcastPlayerAppearanceWithFullReset(s S, forceFullArmor bool, extraClearClasses ...int8) {
	e.broadcastPlayerAppearanceWithFullReset(s, forceFullArmor, extraClearClasses...)
}

func (e *Env[S]) BroadcastSceneMovementWithSnapshot(s S, mapID, charID int32, oldX, oldY, x, y int16, selfSnap ScenePlayerSnapshot, hasSelf bool) {
	e.broadcastSceneMovementWithSnapshot(s, mapID, charID, oldX, oldY, x, y, selfSnap, hasSelf)
}

func (e *Env[S]) HandleOtherPlayerAppearanceQuery(s S, pkt *protocol.Packet) {
	e.handleOtherPlayerAppearanceQuery(s, pkt)
}

func (e *Env[S]) RegisterAndSyncSceneEntry(s S) {
	e.registerAndSyncSceneEntry(s)
}

func (e *Env[S]) SyncExistingScenePlayersToSelf(s S) {
	e.syncExistingScenePlayersToSelf(s)
}

func (e *Env[S]) SyncSceneEntryBroadcast(s S, snap ScenePlayerSnapshot) {
	e.syncSceneEntryBroadcast(s, snap)
}

func (e *Env[S]) SyncSceneRealmBadge(s S) {
	e.syncSceneRealmBadge(s)
}

func NewPlayerWingAppearancePacket(charID int32, equipped bool, mainID, mirrorID, accentID int32) *protocol.Packet {
	return newPlayerWingAppearancePacket(charID, equipped, mainID, mirrorID, accentID)
}

func BuildPlayerWeaponAppearancePackets(charID, spriteID int32, weaponClass int8, weaponImageID, weaponEffectID int32, wingEquipped bool, extraClearClasses ...int8) []*protocol.Packet {
	return buildPlayerWeaponAppearancePackets(charID, spriteID, weaponClass, weaponImageID, weaponEffectID, wingEquipped, extraClearClasses...)
}

func NewPlayerArmorAppearancePacket(charID int32, visual player.PlayerArmorAppearance, wingEquipped bool) *protocol.Packet {
	return newPlayerArmorAppearancePacket(charID, visual, wingEquipped)
}

func NewPlayerPlacementPacket(charID int32, x, y int16, mapID int32, mode int8) *protocol.Packet {
	return newPlayerPlacementPacket(charID, x, y, mapID, mode)
}

func NewPlayerLeavePacket(charID int32) *protocol.Packet {
	return newPlayerLeavePacket(charID)
}

func NewRealmBadgeUpdatePacket(charID int32, badge int8) *protocol.Packet {
	return newRealmBadgeUpdatePacket(charID, badge)
}
