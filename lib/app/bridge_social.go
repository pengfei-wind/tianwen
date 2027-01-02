package app

import (
	"sync/atomic"
	"time"

	"tw_wind/lib/protocol"
	"tw_wind/lib/social"
)

// 社交、聊天、好友、组队与场景广播桥接，具体实现位于 lib/social
type (
	SceneBroadcastHub   = social.SceneHub[*GameSession]
	TeamHub             = social.TeamHub
	FriendHub           = social.FriendHub
	chatItemLinkStore   = social.ChatItemLinkStore
	scenePlayerSnapshot = social.ScenePlayerSnapshot
	friendSyncEntry     = social.FriendSyncEntry
)

const (
	chatChannelWorld        = social.ChatChannelWorld
	friendPushAddFriends    = social.FriendPushAddFriends
	friendPushAddBlack      = social.FriendPushAddBlack
	friendGiftIntimacyDelta = social.FriendGiftIntimacyDelta
	sceneDespawnCoord       = social.SceneDespawnCoord
	maxTeamMembers          = social.MaxTeamMembers
	MaxFriends              = social.MaxFriends
	MaxBlacklist            = social.MaxBlacklist
)

var (
	socialEnv           = social.NewEnv[*GameSession]()
	GlobalSceneHub      = socialEnv.Scene
	GlobalTeamHub       = socialEnv.Team
	GlobalFriendHub     = socialEnv.Friend
	GlobalChatItemLinks = socialEnv.ChatLinks
)

func init() {
	socialEnv.GetStore = getGlobalStore
	socialEnv.FindOnlineByCharID = func(charID int32) (*GameSession, bool) {
		if OnlinePlayers == nil {
			return nil, false
		}
		OnlinePlayers.mu.RLock()
		defer OnlinePlayers.mu.RUnlock()
		for _, sess := range OnlinePlayers.sessions {
			if sess != nil && !sess.isClosed() && sess.player != nil && sess.player.CharID == charID {
				return sess, true
			}
		}
		return nil, false
	}
	socialEnv.FindOnlineByName = func(name string) (*GameSession, bool) {
		if OnlinePlayers == nil {
			return nil, false
		}
		OnlinePlayers.mu.RLock()
		defer OnlinePlayers.mu.RUnlock()
		for _, sess := range OnlinePlayers.sessions {
			if sess != nil && !sess.isClosed() && sess.player != nil && sess.player.Name == name {
				return sess, true
			}
		}
		return nil, false
	}
	socialEnv.FindOnlinePlayerByID = func(charID int32) (*Player, bool) {
		if OnlinePlayers == nil {
			return nil, false
		}
		return OnlinePlayers.FindPlayerByCharID(charID)
	}
	socialEnv.ListOnlineSessions = func() []*GameSession {
		if OnlinePlayers == nil {
			return nil
		}
		OnlinePlayers.mu.RLock()
		defer OnlinePlayers.mu.RUnlock()
		out := make([]*GameSession, 0, len(OnlinePlayers.sessions))
		for _, sess := range OnlinePlayers.sessions {
			out = append(out, sess)
		}
		return out
	}
	socialEnv.OnTeamMembershipChanged = func(removed, remaining []int32, disbanded bool) {
		GlobalTowerHub.OnTeamMembershipChanged(removed, remaining, disbanded)
		GlobalSixiangHub.OnTeamMembershipChanged(removed, remaining, disbanded)
	}
}

func (s *GameSession) IsNil() bool { return s == nil }

// SessionOrderID 返回会话唯一递增序号，未经过构造函数初始化时惰性分配，供多会话按序加锁
func (s *GameSession) SessionOrderID() uint64 {
	if s == nil {
		return 0
	}
	for {
		if id := atomic.LoadUint64(&s.id); id != 0 {
			return id
		}
		next := atomic.AddUint64(&nextGameSessionID, 1)
		if atomic.CompareAndSwapUint64(&s.id, 0, next) {
			return next
		}
	}
}

func (s *GameSession) SessionLock()             { s.mu.Lock() }
func (s *GameSession) SessionUnlock()           { s.mu.Unlock() }
func (s *GameSession) IsClosed() bool           { return s == nil || s.closed.Load() }
func (s *GameSession) IsInWorld() bool          { return s.stage == StageInWorld }
func (s *GameSession) IsInWorldAtomic() bool    { return s != nil && s.inWorld.Load() }
func (s *GameSession) Player() *Player          { return s.player }
func (s *GameSession) PlayerAtomic() *Player {
	if s == nil {
		return nil
	}
	return s.playerPtr.Load()
}
func (s *GameSession) AccountStatus() int8      { return s.accountStatus }
func (s *GameSession) VipLevel() int8           { return s.vipLevel }
func (s *GameSession) InBattle() bool           { return s.battleState.IsInBattle() }
func (s *GameSession) IsSpectatingLocked() bool { return s.battleState.IsSpectatingLocked() }
func (s *GameSession) MutedChatChannels() map[int16]bool {
	return s.mutedChatChannels
}
func (s *GameSession) IsChatChannelMuted(channel int16) bool {
	if s == nil {
		return false
	}
	s.chatPrefMu.RLock()
	muted := s.mutedChatChannels[channel]
	s.chatPrefMu.RUnlock()
	return muted
}
func (s *GameSession) LastWorldChatAt() time.Time     { return s.lastWorldChatAt }
func (s *GameSession) SetLastWorldChatAt(t time.Time) { s.lastWorldChatAt = t }
func (s *GameSession) SceneMapID() int32 {
	if s.scene != nil {
		return s.scene.MapID
	}
	return 0
}
func (s *GameSession) SendEncodedFrame(frame []byte) error {
	return s.sendEncodedFrame(frame)
}
func (s *GameSession) HandlePlayerTrumpetChat(msg string) {
	s.handlePlayerTrumpetChat(msg)
}
func (s *GameSession) SendTowerWanderingMobByID(mapID, entityID int32) bool {
	return s.sendTowerWanderingMobByID(mapID, entityID)
}
func (s *GameSession) SwitchMap(mapID int32, x, y int16) bool {
	return s.switchMap(mapID, x, y)
}
func (s *GameSession) isClosed() bool {
	return s == nil || s.closed.Load()
}

func NewTeamHub() *TeamHub {
	return social.NewTeamHub()
}

func FormatLoginBroadcastMessage(playerName string, rank int) string {
	return social.FormatLoginBroadcastMessage(playerName, rank)
}

// LookupPlayerPowerRank 查询角色当前在实力排行榜中的名次（从 1 开始，未上榜返回 0）
func LookupPlayerPowerRank(charID int32) int {
	return panelEnv.LookupPlayerPowerRank(charID)
}

// InvalidatePowerRankCache 清空实力排行榜缓存，供后台改档等场景触发刷新
func InvalidatePowerRankCache() {
	panelEnv.InvalidatePowerRankCache()
}

func OnlineSceneSessionCount(mapID int32) int {
	return GlobalSceneHub.OnlineCount(mapID)
}

func ResetMultiplayerStateForTest() {
	GlobalSceneHub.Reset()
	GlobalTeamHub.Reset()
	GlobalSparHub.Reset()
	panelEnv.InvalidatePowerRankCache()
}

func parseChatChannelToggle(pkt *protocol.Packet) (channel int16, enabled bool, ok bool) {
	return social.ParseChatChannelToggle(pkt)
}

func broadcastGeneralSystemNotice(msg string, extraSessions ...*GameSession) {
	socialEnv.BroadcastGeneralSystemNotice(msg, extraSessions...)
}

func (s *GameSession) handleChatPacket(pkt *protocol.Packet) {
	socialEnv.HandleChatPacket(s, pkt)
}

func (s *GameSession) SendFloatingNotice(msg string) {
	socialEnv.SendFloatingNotice(s, msg)
}

func (s *GameSession) SendPrivateSystemNotice(sender, msg string) {
	socialEnv.SendPrivateSystemNotice(s, sender, msg)
}

func (s *GameSession) SendPlayerTrumpetNotice(sender string, vipLevel int8, msg string) {
	socialEnv.SendPlayerTrumpetNotice(s, sender, vipLevel, msg)
}

func (s *GameSession) SendTrumpetNotice(sender, msg string) {
	socialEnv.SendTrumpetNotice(s, sender, msg)
}

func (s *GameSession) SendMarqueeNotice(msg string) {
	socialEnv.SendMarqueeNotice(s, msg)
}

func (s *GameSession) SendConfiguredNotice(message, mode string) {
	socialEnv.SendConfiguredNotice(s, message, mode)
}

func (s *GameSession) handleFriendPacket(pkt *protocol.Packet) {
	socialEnv.HandleFriendPacket(s, pkt)
}

func (s *GameSession) handleFriendRequest(targetID int32, targetName string) {
	socialEnv.HandleFriendRequest(s, targetID, targetName)
}

func (s *GameSession) handleQuickMatchFriends() {
	socialEnv.HandleQuickMatchFriends(s)
}

func (s *GameSession) sendFriendNotice(msg string) {
	socialEnv.SendFriendNotice(s, msg)
}

func (s *GameSession) syncFriendsAndBlacklistOnLogin() {
	socialEnv.SyncFriendsAndBlacklistOnLogin(s)
}

func notifyFriendsOnlineStatus(charID int32, charName string, online bool) {
	socialEnv.NotifyFriendsOnlineStatus(charID, charName, online)
}

func removeFriendFromOfflineRecord(targetID, selfID int32) {
	socialEnv.RemoveFriendFromOfflineRecord(targetID, selfID)
}

func buildFriendEntryForPlayer(p *Player, online bool, intimacy int32) friendSyncEntry {
	return social.BuildFriendEntryForPlayer(p, online, intimacy)
}

func newFriendSyncPacket(subCmd int8, entries []friendSyncEntry) *protocol.Packet {
	return social.NewFriendSyncPacket(subCmd, entries)
}

func newFriendRemovePacket(charID int32) *protocol.Packet {
	return social.NewFriendRemovePacket(charID)
}

func newFriendIntimacyPacket(charID, intimacy int32) *protocol.Packet {
	return social.NewFriendIntimacyPacket(charID, intimacy)
}

func (s *GameSession) handleTeamPacket(pkt *protocol.Packet) {
	socialEnv.HandleTeamPacket(s, pkt)
}

func (s *GameSession) handleTeamInvite(selfID, targetID int32) {
	socialEnv.HandleTeamInvite(s, selfID, targetID)
}

func (s *GameSession) broadcastTeamLeave(charID int32, charName string) {
	socialEnv.BroadcastTeamLeave(s, charID, charName)
}

func (s *GameSession) handleTeamDisconnect(charID int32, charName string) {
	socialEnv.HandleTeamDisconnect(s, charID, charName)
}

func (s *GameSession) tryReconnectTeam(charID int32, charName string) bool {
	return socialEnv.TryReconnectTeam(s, charID, charName)
}

func (s *GameSession) syncExistingTeamOnLogin(charID int32) bool {
	return socialEnv.SyncExistingTeamOnLogin(s, charID)
}

func (s *GameSession) resyncTeamState(charID int32) {
	socialEnv.ResyncTeamState(charID)
}

func (s *GameSession) syncSelfTeamStatusFlags(charID int32) {
	socialEnv.SyncSelfStatusFlags(charID)
}

func (s *GameSession) broadcastTeamVitals(charID int32, pkt *protocol.Packet) {
	socialEnv.BroadcastTeamVitals(s, charID, pkt)
}

func enableTeamFollow(charID int32) {
	socialEnv.EnableTeamFollow(charID)
}

func (s *GameSession) leadTeamFollow(leaderID, mapID int32, oldX, oldY, newX, newY int16) {
	socialEnv.LeadTeamFollow(s, leaderID, mapID, oldX, oldY, newX, newY)
}

func (s *GameSession) leadTeamThroughPortal(leaderID, targetMapID int32, targetX, targetY int16) {
	socialEnv.LeadTeamThroughPortal(s, leaderID, targetMapID, targetX, targetY)
}

func (s *GameSession) SyncSceneForTest() {
	socialEnv.SyncSceneForTest(s)
}

func (s *GameSession) snapshotFromPlayer() (scenePlayerSnapshot, bool) {
	return socialEnv.SnapshotFromPlayer(s)
}

func (s *GameSession) broadcastPlayerAppearance(extraClearClasses ...int8) {
	socialEnv.BroadcastPlayerAppearance(s, extraClearClasses...)
}

func (s *GameSession) broadcastPlayerAppearanceWithFullReset(forceFullArmor bool, extraClearClasses ...int8) {
	socialEnv.BroadcastPlayerAppearanceWithFullReset(s, forceFullArmor, extraClearClasses...)
}

func (s *GameSession) broadcastSceneMovementWithSnapshot(mapID, charID int32, oldX, oldY, x, y int16, selfSnap scenePlayerSnapshot, hasSelf bool) {
	socialEnv.BroadcastSceneMovementWithSnapshot(s, mapID, charID, oldX, oldY, x, y, selfSnap, hasSelf)
}

func (s *GameSession) handleOtherPlayerAppearanceQuery(pkt *protocol.Packet) {
	socialEnv.HandleOtherPlayerAppearanceQuery(s, pkt)
}

func (s *GameSession) registerAndSyncSceneEntry() {
	socialEnv.RegisterAndSyncSceneEntry(s)
}

func (s *GameSession) syncExistingScenePlayersToSelf() {
	socialEnv.SyncExistingScenePlayersToSelf(s)
}

func (s *GameSession) syncSceneEntryBroadcast(snap scenePlayerSnapshot) {
	socialEnv.SyncSceneEntryBroadcast(s, snap)
}

func (s *GameSession) syncSceneRealmBadge() {
	socialEnv.SyncSceneRealmBadge(s)
}

func broadcastPlayerCombatFlag(charID int32, inBattle bool) {
	socialEnv.BroadcastPlayerCombatFlag(charID, inBattle)
}

func broadcastPlayerSpectateFlag(charID int32, spectating bool) {
	socialEnv.BroadcastPlayerSpectateFlag(charID, spectating)
}

func broadcastPlayerLeaveToSessions(recipients []*GameSession, charID, mapID int32) {
	socialEnv.BroadcastPlayerLeaveToSessions(recipients, charID, mapID)
}

func newPlayerWingAppearancePacket(charID int32, equipped bool, mainID, mirrorID, accentID int32) *protocol.Packet {
	return social.NewPlayerWingAppearancePacket(charID, equipped, mainID, mirrorID, accentID)
}

func buildPlayerWeaponAppearancePackets(charID, spriteID int32, weaponClass int8, weaponImageID, weaponEffectID int32, wingEquipped bool, extraClearClasses ...int8) []*protocol.Packet {
	return social.BuildPlayerWeaponAppearancePackets(charID, spriteID, weaponClass, weaponImageID, weaponEffectID, wingEquipped, extraClearClasses...)
}

func newPlayerArmorAppearancePacket(charID int32, visual PlayerArmorAppearance, wingEquipped bool) *protocol.Packet {
	return social.NewPlayerArmorAppearancePacket(charID, visual, wingEquipped)
}

func newPlayerPlacementPacket(charID int32, x, y int16, mapID int32, mode int8) *protocol.Packet {
	return social.NewPlayerPlacementPacket(charID, x, y, mapID, mode)
}

func newPlayerLeavePacket(charID int32) *protocol.Packet {
	return social.NewPlayerLeavePacket(charID)
}

func newRealmBadgeUpdatePacket(charID int32, badge int8) *protocol.Packet {
	return social.NewRealmBadgeUpdatePacket(charID, badge)
}
