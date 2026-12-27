package battle

import (
	"sort"

	"tw_wind/lib/fuben"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/social"
)

// Session 回合制战斗与观战子系统依赖的在线会话接口
type Session interface {
	IsNil() bool
	SessionPtrID() uintptr
	SessionLock()
	SessionUnlock()
	IsClosed() bool
	IsInWorld() bool
	Player() *player.Player
	SceneMapID() int32
	SnapshotFromPlayer() (social.ScenePlayerSnapshot, bool)
	BattleState() *SessionState
	ActiveToggleSkill() string
	SetActiveToggleSkill(name string)
	IsBattleJoinReadyLocked() bool
	SetSuppressNextBattleMapReload(v bool)

	SendPacket(pkt *protocol.Packet) error
	SendNotice(msg string)
	SendSystemNotice(msg string)
	SendFloatingNotice(msg string)
	SendItemSync(item *player.Item, slotTag int8, gridSlot int16)
	BuildItemSyncPacket(subCmd int8, item *player.Item, slotTag int8, gridSlot int16, priceOverride int32, useReserve *bool) *protocol.Packet
	SendInventoryRemove(instanceID int64)
	SendCharacterSkillList()
	EnsureCharacterSkills()
	SendPostBattleAutoRestoreNotice(res player.PostBattleAutoRestoreResult)
	SyncVitals()
	SyncWealth()
	SyncExperience()
	SyncActivePetVitals()
	SavePlayer() error
}

// SessionState 挂载在单个会话上的战斗与观战运行态指针
type SessionState struct {
	Battle     *BattleSession
	Spectating *spectateSession
}

// IsInBattle 判断会话当前是否处于激活的战斗中（调用方已持有会话锁）
func (st *SessionState) IsInBattle() bool {
	return st != nil && st.Battle != nil && st.Battle.active
}

// IsSpectatingLocked 判断会话当前是否处于观战中（调用方已持有会话锁）
func (st *SessionState) IsSpectatingLocked() bool {
	return st != nil && st.Spectating != nil
}

// ResetForTest 停止当前单人战斗定时器和状态（测试清理用）
func (st *SessionState) ResetForTest() {
	if st == nil || st.Battle == nil {
		return
	}
	st.Battle.stopAutoTurnTimer()
	st.Battle.stopManualTurnTimer()
	st.Battle.ackCtrl.stopLocked()
	st.Battle.active = false
	st.Battle = nil
}

// Env 战斗子系统运行时环境，持有切磋邀请中心及社交/副本外部回调
type Env struct {
	SparHub *SparInviteHub

	GetSceneSession        func(charID int32) (Session, bool)
	UpdateSceneInBattle    func(charID int32, inBattle bool)
	UpdateScenePosition    func(charID, mapID int32, x, y int16)
	TeamMembers            func(charID int32) []int32
	TeamFollowers          func(charID int32) []int32
	TeamLeader             func(charID int32) int32
	TeamIsAway             func(charID int32) bool
	TeamIsFollowingMember  func(charID int32) bool
	BroadcastCombatFlag    func(charID int32, inBattle bool)
	BroadcastSpectateFlag  func(charID int32, spectating bool)
	BroadcastGeneralNotice func(msg string, extra ...Session)
	OnTowerBattleFinished  func(hook *fuben.BattleHook, outcome int8, leader Session)
}

// NewEnv 创建战斗子系统运行时环境
func NewEnv() *Env {
	return &Env{
		SparHub: NewSparInviteHub(),
	}
}

func isNilSession(s Session) bool {
	return s == nil || s.IsNil()
}

func (e *Env) getSceneSession(charID int32) (Session, bool) {
	if e != nil && e.GetSceneSession != nil {
		return e.GetSceneSession(charID)
	}
	return nil, false
}

func (e *Env) teamMembers(charID int32) []int32 {
	if e != nil && e.TeamMembers != nil {
		return e.TeamMembers(charID)
	}
	return nil
}

func (e *Env) teamLeader(charID int32) int32 {
	if e != nil && e.TeamLeader != nil {
		return e.TeamLeader(charID)
	}
	return 0
}

func (e *Env) teamIsAway(charID int32) bool {
	if e != nil && e.TeamIsAway != nil {
		return e.TeamIsAway(charID)
	}
	return false
}

func (e *Env) teamFollowers(charID int32) []int32 {
	if e != nil && e.TeamFollowers != nil {
		return e.TeamFollowers(charID)
	}
	return nil
}

func (e *Env) teamIsFollowingMember(charID int32) bool {
	if e != nil && e.TeamIsFollowingMember != nil {
		return e.TeamIsFollowingMember(charID)
	}
	return false
}

func (e *Env) updateSceneInBattle(charID int32, inBattle bool) {
	if e != nil && e.UpdateSceneInBattle != nil {
		e.UpdateSceneInBattle(charID, inBattle)
	}
}

func (e *Env) broadcastCombatFlag(charID int32, inBattle bool) {
	if e != nil && e.BroadcastCombatFlag != nil {
		e.BroadcastCombatFlag(charID, inBattle)
	}
}

func (e *Env) broadcastSpectateFlag(charID int32, spectating bool) {
	if e != nil && e.BroadcastSpectateFlag != nil {
		e.BroadcastSpectateFlag(charID, spectating)
	}
}

func (e *Env) broadcastGeneralNotice(msg string, extra ...Session) {
	if e != nil && e.BroadcastGeneralNotice != nil {
		e.BroadcastGeneralNotice(msg, extra...)
	}
}

func (e *Env) notifyTowerBattleFinished(hook *fuben.BattleHook, outcome int8, leader Session) {
	if e != nil && e.OnTowerBattleFinished != nil {
		e.OnTowerBattleFinished(hook, outcome, leader)
	}
}

func (e *Env) updateScenePosition(charID, mapID int32, x, y int16) {
	if e != nil && e.UpdateScenePosition != nil {
		e.UpdateScenePosition(charID, mapID, x, y)
	}
}

func lockSessionsInOrderSlice(sessions []Session) []Session {
	unique := make([]Session, 0, len(sessions))
	seen := make(map[uintptr]bool, len(sessions))
	for _, s := range sessions {
		if isNilSession(s) {
			continue
		}
		ptr := s.SessionPtrID()
		if seen[ptr] {
			continue
		}
		seen[ptr] = true
		unique = append(unique, s)
	}
	sort.Slice(unique, func(i, j int) bool {
		return unique[i].SessionPtrID() < unique[j].SessionPtrID()
	})
	for _, s := range unique {
		s.SessionLock()
	}
	return unique
}

func unlockSessionsInOrderSlice(locked []Session) {
	for i := len(locked) - 1; i >= 0; i-- {
		locked[i].SessionUnlock()
	}
}
