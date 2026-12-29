package app

import (
	"time"

	"tw_wind/lib/battle"
	"tw_wind/lib/fuben"
	"tw_wind/lib/fuben/sixiang"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
	"tw_wind/lib/social"
)

// 回合制战斗、组队战、切磋与观战桥接，具体实现位于 lib/battle
type (
	BattleSession        = battle.BattleSession
	TeamBattle           = battle.TeamBattle
	SparBattle           = battle.SparBattle
	SparInviteHub        = battle.SparInviteHub
	BattleEnemyCombatant = battle.BattleEnemyCombatant
)

const (
	BattleOutcomeContinue = battle.BattleOutcomeContinue
	BattleOutcomeVictory  = battle.BattleOutcomeVictory
	BattleOutcomeDefeat   = battle.BattleOutcomeDefeat
	BattleOutcomeFled     = battle.BattleOutcomeFled
	trialEnemyUnitID      = int32(70901)
)

var (
	battleEnv     = battle.NewEnv()
	GlobalSparHub = battleEnv.SparHub
)

func init() {
	battleEnv.GetSceneSession = func(charID int32) (battle.Session, bool) {
		sess, ok := GlobalSceneHub.GetSession(charID)
		if !ok || sess == nil {
			return nil, false
		}
		return sess, true
	}
	battleEnv.UpdateSceneInBattle = func(charID int32, inBattle bool) {
		GlobalSceneHub.UpdateInBattle(charID, inBattle)
	}
	battleEnv.UpdateScenePosition = func(charID, mapID int32, x, y int16) {
		GlobalSceneHub.UpdatePosition(charID, mapID, x, y)
	}
	battleEnv.TeamMembers = func(charID int32) []int32 {
		return GlobalTeamHub.Members(charID)
	}
	battleEnv.TeamFollowers = func(charID int32) []int32 {
		return GlobalTeamHub.Followers(charID)
	}
	battleEnv.TeamLeader = func(charID int32) int32 {
		return GlobalTeamHub.Leader(charID)
	}
	battleEnv.TeamIsAway = func(charID int32) bool {
		return GlobalTeamHub.IsAway(charID)
	}
	battleEnv.TeamIsFollowingMember = func(charID int32) bool {
		return GlobalTeamHub.IsFollowingMember(charID)
	}
	battleEnv.BroadcastCombatFlag = broadcastPlayerCombatFlag
	battleEnv.BroadcastSpectateFlag = broadcastPlayerSpectateFlag
	battleEnv.BroadcastGeneralNotice = func(msg string, extra ...battle.Session) {
		sessions := make([]*GameSession, 0, len(extra))
		for _, s := range extra {
			if gs, ok := s.(*GameSession); ok && gs != nil {
				sessions = append(sessions, gs)
			}
		}
		broadcastGeneralSystemNotice(msg, sessions...)
	}
	battleEnv.OnTowerBattleFinished = func(hook *fuben.BattleHook, outcome int8, leader battle.Session) {
		gs, _ := leader.(*GameSession)
		if hook != nil && hook.FubenID == sixiang.FubenID {
			GlobalSixiangHub.HandleBattleFinished(hook, outcome, gs)
			return
		}
		GlobalTowerHub.HandleBattleFinished(hook, outcome, gs)
	}
}

var _ battle.Session = (*GameSession)(nil)

func (s *GameSession) BattleState() *battle.SessionState { return &s.battleState }
func (s *GameSession) ActiveToggleSkill() string         { return s.skillUI.ActiveToggleSkill }
func (s *GameSession) SetActiveToggleSkill(name string)  { s.skillUI.ActiveToggleSkill = name }
func (s *GameSession) IsBattleJoinReadyLocked() bool {
	if s == nil {
		return false
	}
	if s.sceneReady {
		return true
	}
	if s.pendingTeamReconnectSync && !s.reconnectLoadingUntil.IsZero() && time.Now().Before(s.reconnectLoadingUntil) {
		return false
	}
	return true
}

func (s *GameSession) SetSuppressNextBattleMapReload(v bool) {
	if v && s.deferredSceneReadySync {
		s.deferredSceneReadySync = false
		s.suppressNextBattleMapReload = false
		return
	}
	s.suppressNextBattleMapReload = v
}
func (s *GameSession) SendCharacterSkillList() { s.sendCharacterSkillList() }
func (s *GameSession) EnsureCharacterSkills()  { s.ensureCharacterSkills() }
func (s *GameSession) SyncActivePetVitals()    { s.syncActivePetVitals() }
func (s *GameSession) SendPostBattleAutoRestoreNotice(res PostBattleAutoRestoreResult) {
	s.sendPostBattleAutoRestoreNotice(res)
}
func (s *GameSession) SnapshotFromPlayer() (social.ScenePlayerSnapshot, bool) {
	return s.snapshotFromPlayer()
}

func (s *GameSession) IsSpectating() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.battleState.IsSpectatingLocked()
}

func (s *GameSession) StartTrialBattle(npcDef *npc.Definition) bool {
	return battleEnv.StartTrialBattle(s, npcDef)
}

func (s *GameSession) StartBattleWithEnemies(npcDef *npc.Definition, enemies []BattleEnemyCombatant) bool {
	return battleEnv.StartBattleWithEnemies(s, npcDef, enemies)
}

func (s *GameSession) StartTeamBattleWithEnemies(npcDef *npc.Definition, enemies []BattleEnemyCombatant, followerIDs []int32) bool {
	return battleEnv.StartTeamBattleWithEnemiesAndHook(s, npcDef, enemies, followerIDs, nil)
}

func (s *GameSession) startBattleWithEnemiesAndHook(npcDef *npc.Definition, enemies []BattleEnemyCombatant, hook *towerBattleHook) bool {
	return battleEnv.StartBattleWithEnemiesAndHook(s, npcDef, enemies, hook)
}

func (s *GameSession) startTeamBattleWithEnemiesAndHook(npcDef *npc.Definition, enemies []BattleEnemyCombatant, followerIDs []int32, hook *towerBattleHook) bool {
	return battleEnv.StartTeamBattleWithEnemiesAndHook(s, npcDef, enemies, followerIDs, hook)
}

func (s *GameSession) handleBattleControlPacket(pkt *protocol.Packet) {
	battleEnv.HandleBattleControlPacket(s, pkt)
}

func (s *GameSession) handleBattleCommandPacket(pkt *protocol.Packet) {
	battleEnv.HandleBattleCommandPacket(s, pkt)
}

func (s *GameSession) handleSparPacket(pkt *protocol.Packet) {
	battleEnv.HandleSparPacket(s, pkt)
}

func (s *GameSession) handleBattleInteractPacket(pkt *protocol.Packet) {
	battleEnv.HandleBattleInteractPacket(s, pkt)
}

func (s *GameSession) LookupLearnedSkillLevel(skillName string, skillID int32) (int16, bool) {
	return battleEnv.LookupLearnedSkillLevel(s, skillName, skillID)
}

func (s *GameSession) GetSparFighterVitals() (selfHP, selfMP int32, selfSP int16, oppHP, oppMP int32, ok bool) {
	return battleEnv.GetSparFighterVitals(s)
}

func (s *GameSession) resolveToggleSkillNameLocked() string {
	return battleEnv.ResolveToggleSkillNameLocked(s)
}

func FormatSparBroadcastMessage(winnerName, loserName string, winnerCount, loserCount int) string {
	return battle.FormatSparBroadcastMessage(winnerName, loserName, winnerCount, loserCount)
}

func SetBattleAckTimeoutForTest(d time.Duration) func() {
	return battle.SetBattleAckTimeoutForTest(d)
}

func SetBattleManualTurnTimeoutForTest(d time.Duration) func() {
	return battle.SetBattleManualTurnTimeoutForTest(d)
}

func SetAutoBattleTurnDelayForTest(d time.Duration) func() {
	return battle.SetAutoBattleTurnDelayForTest(d)
}

func SetClientAutoRestoreDelayForTest(d time.Duration) func() {
	return battle.SetClientAutoRestoreDelayForTest(d)
}

func SetBattleRandFloatForTest(fn func() float64) func() {
	return battle.SetBattleRandFloatForTest(fn)
}

func SetBattleGodBlessRandFloat(fn func() float64) func() {
	return battle.SetBattleGodBlessRandFloat(fn)
}

func SetBattleFleeRandFloat(fn func() float64) func() {
	return battle.SetBattleFleeRandFloat(fn)
}

func SetBattleEnemySkillRandFloat(fn func() float64) func() {
	return battle.SetBattleEnemySkillRandFloat(fn)
}

func SetBattleEnemyTargetRandIntn(fn func(n int) int) func() {
	return battle.SetBattleEnemyTargetRandIntn(fn)
}

func SetTrialFireEssenceRollForTest(fn func() (dropRoll float64, tierRoll int)) func() {
	return battle.SetTrialFireEssenceRollForTest(fn)
}
