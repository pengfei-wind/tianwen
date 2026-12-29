package app

import (
	"fmt"
	"time"

	"tw_wind/lib/economy"
	"tw_wind/lib/fuben"
	"tw_wind/lib/fuben/tower"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

// 玲珑妖塔副本桥梁实现，具体领域与对话逻辑位于 lib/fuben/tower
const (
	TowerMinTeamMembers = tower.MinTeamMembers
	TowerEarthGodNPCID  = tower.EarthGodNPCID
	TowerBossIDBase     = tower.BossIDBase
	TowerMobIDBase      = tower.MobIDBase
	TowerMinionName     = tower.MinionName
	TowerEarthGodName   = tower.EarthGodName
)

type (
	TowerMonsterKind   = tower.MonsterKind
	TowerFloorStats    = tower.FloorStats
	TowerEntity        = tower.Entity
	TowerFloorInstance = tower.FloorInstance
	towerBattleHook    = fuben.BattleHook
)

const (
	TowerMonsterEarthGod    = tower.MonsterEarthGod
	TowerMonsterAttackBoss  = tower.MonsterAttackBoss
	TowerMonsterDefenseBoss = tower.MonsterDefenseBoss
	TowerMonsterMinion      = tower.MonsterMinion
)

func SetTowerRandIntnForTest(fn func(int) int) func() {
	return tower.SetRandIntnForTest(fn)
}

func SetTowerWanderIntervalForTest(d time.Duration) func() {
	return tower.SetWanderIntervalForTest(d)
}

func CalcTowerFloorStats(floor int32, avgLevel ...int16) TowerFloorStats {
	return tower.CalcFloorStats(floor, avgLevel...)
}

func toBattleEnemies(specs []fuben.EnemySpec) []BattleEnemyCombatant {
	enemies := make([]BattleEnemyCombatant, len(specs))
	for i, sp := range specs {
		var skillNames []string
		if len(sp.SkillNames) > 0 {
			skillNames = make([]string, len(sp.SkillNames))
			copy(skillNames, sp.SkillNames)
		}
		enemies[i] = BattleEnemyCombatant{
			ID:              sp.ID,
			NPCID:           sp.NPCID,
			Position:        sp.Position,
			Name:            sp.Name,
			Title:           sp.Title,
			Level:           sp.Level,
			Sect:            sp.Sect,
			ModelID:         sp.ModelID,
			HP:              sp.HP,
			MaxHP:           sp.MaxHP,
			MP:              sp.MP,
			MaxMP:           sp.MaxMP,
			PhysAtk:         sp.PhysAtk,
			MagAtk:          sp.MagAtk,
			PhysDef:         sp.PhysDef,
			MagDef:          sp.MagDef,
			Speed:           sp.Speed,
			SkillName:       sp.SkillName,
			SkillNames:      skillNames,
			SkillCastChance: sp.SkillCastChance,
		}
	}
	return enemies
}

func BuildTowerMinionEnemies(floor int32, npcID int32, avgLevel ...int16) []BattleEnemyCombatant {
	return toBattleEnemies(tower.BuildMinionSpecs(floor, npcID, trialEnemyUnitID, avgLevel...))
}

func BuildTowerBossEnemies(floor int32, entity *TowerEntity, avgLevel ...int16) []BattleEnemyCombatant {
	return toBattleEnemies(tower.BuildBossSpecs(floor, entity, trialEnemyUnitID, avgLevel...))
}

func calcPartyAverageLevel(leader *GameSession, followers []*GameSession) int16 {
	var total, count int64
	addSession := func(sess *GameSession) {
		if sess == nil || sess.isClosed() {
			return
		}
		sess.mu.Lock()
		if sess.player != nil {
			lv := int64(sess.player.Level)
			if lv < 1 {
				lv = 1
			} else if lv > 120 {
				lv = 120
			}
			total += lv
			count++
		}
		sess.mu.Unlock()
	}
	addSession(leader)
	for _, fs := range followers {
		addSession(fs)
	}
	if count == 0 {
		return tower.DefaultAvgLevel
	}
	avg := total / count
	if avg < 1 {
		return 1
	}
	if avg > 120 {
		return 120
	}
	return int16(avg)
}

// TowerHub 负责将 lib/fuben/tower 的妖塔实例状态与在线会话、场景广播及战斗系统对接
type TowerHub struct {
	mgr *tower.Manager
}

// GlobalTowerHub 全局妖塔副本调度器
var GlobalTowerHub = NewTowerHub()

func NewTowerHub() *TowerHub {
	return &TowerHub{mgr: tower.NewManager()}
}

func (h *TowerHub) Reset() {
	if h == nil || h.mgr == nil {
		return
	}
	for _, mapID := range h.mgr.Reset() {
		GlobalMaps.Unregister(mapID)
	}
	fuben.ResetInstanceMapIDForTest()
}

func (h *TowerHub) GetInstance(mapID int32) (*TowerFloorInstance, bool) {
	if h == nil || h.mgr == nil {
		return nil, false
	}
	return h.mgr.GetInstance(mapID)
}

func (h *TowerHub) GetInstanceFloor(mapID int32) (int32, bool) {
	if h == nil || h.mgr == nil {
		return 0, false
	}
	return h.mgr.GetInstanceFloor(mapID)
}

func (h *TowerHub) TeamActiveMapID(teamID int32) int32 {
	if h == nil || h.mgr == nil {
		return 0
	}
	return h.mgr.TeamActiveMapID(teamID)
}

func (h *TowerHub) RemainingCounts(mapID int32) (mobs int, bosses int, floor int32, ok bool) {
	if h == nil || h.mgr == nil {
		return 0, 0, 0, false
	}
	return h.mgr.RemainingCounts(mapID)
}

func (h *TowerHub) GetEntitySnapshot(mapID, entityID int32) (TowerEntity, int32, bool) {
	if h == nil || h.mgr == nil {
		return TowerEntity{}, 0, false
	}
	return h.mgr.GetEntitySnapshot(mapID, entityID)
}

func (h *TowerHub) CreateFloorInstance(teamID, leaderID, floor int32, avgLevel ...int16) *TowerFloorInstance {
	inst := h.mgr.CreateFloorInstance(teamID, leaderID, floor, nil, avgLevel...)
	GlobalMaps.Register(inst.Scene)
	h.mgr.StartWander(inst.MapID, func(mapID int32) bool {
		return h.StepWanderOnce(mapID)
	})
	return inst
}

func (h *TowerHub) DestroyInstance(mapID int32) {
	if h == nil || h.mgr == nil {
		return
	}
	if h.mgr.DestroyInstance(mapID) {
		GlobalMaps.Unregister(mapID)
	}
}

func (h *TowerHub) StepWanderOnce(mapID int32) bool {
	_, aggroLeaderID, aggroMobID, active := h.mgr.StepWander(mapID, func(leaderID int32) (bool, int16, int16) {
		leaderSnap, hasLeader := GlobalSceneHub.GetSnapshot(leaderID)
		if !hasLeader || leaderSnap.MapID != mapID || leaderSnap.InBattle || leaderSnap.Spectating {
			return false, 0, 0
		}
		return true, leaderSnap.X, leaderSnap.Y
	})
	if !active {
		return false
	}

	if aggroLeaderID > 0 && aggroMobID > 0 {
		if leaderSess, exists := GlobalSceneHub.GetSession(aggroLeaderID); exists && leaderSess != nil && !leaderSess.isClosed() {
			h.TriggerEntityBattle(leaderSess, mapID, aggroMobID)
		}
	}
	return true
}

func (h *TowerHub) TriggerEntityBattle(leader *GameSession, mapID, entityID int32) bool {
	if leader == nil || !fuben.IsFubenMapID(mapID) {
		return false
	}

	leader.mu.Lock()
	if leader.closed.Load() || leader.stage != StageInWorld || leader.player == nil ||
		leader.InBattle() || leader.IsSpectatingLocked() {
		leader.mu.Unlock()
		return false
	}
	charID := leader.player.CharID
	leader.mu.Unlock()

	if GlobalTeamHub.IsFollowingMember(charID) {
		leader.SendNotice("组队状态下只有队长才能打怪。")
		return false
	}

	entCopy, floor, ok := h.mgr.TryLockEntityForBattle(mapID, entityID)
	if !ok {
		return false
	}

	avgLevel := h.mgr.GetInstanceAvgLevel(mapID)
	var enemies []BattleEnemyCombatant
	if entCopy.Kind == TowerMonsterMinion {
		enemies = BuildTowerMinionEnemies(floor, entCopy.ID, avgLevel)
	} else {
		enemies = BuildTowerBossEnemies(floor, &entCopy, avgLevel)
	}
	npcDef := tower.BuildNPCDef(floor, &entCopy, avgLevel)
	hook := &towerBattleHook{
		FubenID:  tower.FubenID,
		MapID:    mapID,
		Floor:    floor,
		EntityID: entCopy.ID,
		Kind:     int8(entCopy.Kind),
	}

	if !leader.startBattleWithEnemiesAndHook(npcDef, enemies, hook) {
		h.ReleaseEntityBattleLock(mapID, entityID)
		return false
	}
	return true
}

func (h *TowerHub) ReleaseEntityBattleLock(mapID, entityID int32) {
	if h == nil || h.mgr == nil {
		return
	}
	h.mgr.ReleaseEntityBattleLock(mapID, entityID)
}

func (h *TowerHub) ResolveEntityBattleOutcomeForTest(mapID, entityID int32, outcome int8, leader *GameSession) {
	var kind int8
	var floor int32
	if ent, fl, ok := h.GetEntitySnapshot(mapID, entityID); ok {
		kind = int8(ent.Kind)
		floor = fl
	}
	h.HandleBattleFinished(&towerBattleHook{
		FubenID:  tower.FubenID,
		MapID:    mapID,
		Floor:    floor,
		EntityID: entityID,
		Kind:     kind,
	}, outcome, leader)
}

func (h *TowerHub) HandleBattleFinished(hook *towerBattleHook, outcome int8, leaderSess *GameSession) {
	if h == nil || h.mgr == nil || hook == nil || !fuben.IsFubenMapID(hook.MapID) {
		return
	}
	res := h.mgr.FinishBattleState(hook.MapID, hook.EntityID, outcome == BattleOutcomeVictory)
	if !res.Valid {
		return
	}

	if outcome == BattleOutcomeVictory {
		sessions := GlobalSceneHub.ListOtherSessions(hook.MapID, 0)
		leavePkt := newPlayerLeavePacket(hook.EntityID)
		for _, sess := range sessions {
			if sess == nil || sess.isClosed() {
				continue
			}
			_ = sess.SendPacket(leavePkt)
			if res.ClearedAll {
				sess.SendNotice(fmt.Sprintf("已击败本层全部妖魔（最后击败：%s），可前往北端传送阵进入下一层！", res.DefeatedName))
			} else {
				sess.SendSysMsg(fmt.Sprintf("击败【%s】！本层剩余巡逻随从 %d 队、镇层妖王 %d 位。", res.DefeatedName, res.RemainingMobs, res.RemainingBosses))
			}
		}
		return
	}

	if outcome == BattleOutcomeDefeat || (outcome == BattleOutcomeFled && TowerMonsterKind(hook.Kind) == TowerMonsterMinion) {
		h.repositionPartyToEntrance(hook.MapID, leaderSess)
	}
}

func (s *GameSession) sendTowerWanderingMobs() {
	// 巡逻随从已统一走 OpNPCData (2030) 原生巡逻 NPC 通道，由 sendMapNPCs 下发
}

func (s *GameSession) sendTowerWanderingMobByID(mapID, entityID int32) bool {
	return false
}

func (h *TowerHub) repositionPartyToEntrance(mapID int32, leader *GameSession) {
	sessions := GlobalSceneHub.ListOtherSessions(mapID, 0)
	if len(sessions) == 0 && leader != nil {
		sessions = []*GameSession{leader}
	}
	for _, sess := range sessions {
		if sess == nil || sess.isClosed() {
			continue
		}
		sess.mu.Lock()
		if !sess.closed.Load() && sess.player != nil && sess.player.MapID == mapID {
			sess.player.X = tw_map.TowerSpawnX
			sess.player.Y = tw_map.TowerSpawnY
			charID := sess.player.CharID
			sess.sendMovement(charID, tw_map.TowerSpawnX, tw_map.TowerSpawnY, mapID)
			sess.mu.Unlock()
			GlobalSceneHub.UpdatePosition(charID, mapID, tw_map.TowerSpawnX, tw_map.TowerSpawnY)
			continue
		}
		sess.mu.Unlock()
	}
}

func (h *TowerHub) CheckWanderingAggro(leader *GameSession, mapID int32, x, y int16) bool {
	if leader == nil || !fuben.IsFubenMapID(mapID) {
		return false
	}
	leader.mu.Lock()
	if leader.closed.Load() || leader.player == nil || leader.InBattle() || leader.IsSpectatingLocked() {
		leader.mu.Unlock()
		return false
	}
	charID := leader.player.CharID
	leader.mu.Unlock()

	if GlobalTeamHub.IsFollowingMember(charID) {
		return false
	}

	mobID := h.mgr.FindAggroMob(mapID, x, y)
	if mobID == 0 {
		return false
	}
	return h.TriggerEntityBattle(leader, mapID, mobID)
}

func switchSessionsToMap(leader *GameSession, followers []*GameSession, targetMapID int32, targetX, targetY int16) bool {
	if leader == nil {
		return false
	}
	leader.mu.Lock()
	if leader.closed.Load() || leader.stage != StageInWorld || leader.player == nil {
		leader.mu.Unlock()
		return false
	}
	switched := leader.switchMap(targetMapID, targetX, targetY)
	leader.mu.Unlock()
	if !switched {
		return false
	}

	for _, fs := range followers {
		if fs == nil || fs == leader || fs.isClosed() {
			continue
		}
		fs.mu.Lock()
		memberSwitched := false
		memberID := int32(0)
		if !fs.closed.Load() && fs.stage == StageInWorld && fs.player != nil &&
			!fs.InBattle() && !fs.IsSpectatingLocked() {
			memberID = fs.player.CharID
			memberSwitched = fs.switchMap(targetMapID, targetX, targetY)
		}
		fs.mu.Unlock()
		if memberSwitched && memberID > 0 {
			enableTeamFollow(memberID)
		}
	}
	return true
}

func (h *TowerHub) EnterTowerFromLiJing(leader *GameSession) bool {
	if leader == nil {
		return false
	}
	leader.mu.Lock()
	if leader.closed.Load() || leader.stage != StageInWorld || leader.player == nil {
		leader.mu.Unlock()
		return false
	}
	if leader.InBattle() {
		leader.mu.Unlock()
		leader.SendNotice("战斗中无法进入玲珑妖塔。")
		return false
	}
	charID := leader.player.CharID
	srcMapID := leader.player.MapID
	leader.mu.Unlock()

	teamID := GlobalTeamHub.TeamID(charID)
	if teamID == 0 {
		leader.SendNotice("进入玲珑妖塔必须先组队！请与道友组队后再由队长前来开启。")
		return false
	}
	if GlobalTeamHub.Leader(charID) != charID {
		leader.SendNotice("只有队长才能带领队伍进入玲珑妖塔副本。")
		return false
	}

	followerIDs := GlobalTeamHub.Followers(charID)
	readyFollowers := make([]*GameSession, 0, len(followerIDs))
	for _, fid := range followerIDs {
		fs, ok := GlobalSceneHub.GetSession(fid)
		if !ok || fs == nil || fs == leader || fs.isClosed() {
			continue
		}
		fs.mu.Lock()
		eligible := !fs.closed.Load() && fs.stage == StageInWorld && fs.player != nil &&
			fs.player.MapID == srcMapID && !fs.InBattle() && !fs.IsSpectatingLocked()
		fs.mu.Unlock()
		if eligible {
			readyFollowers = append(readyFollowers, fs)
		}
	}
	if 1+len(readyFollowers) < TowerMinTeamMembers {
		leader.SendNotice("玲珑妖塔凶险万分，请先结成队伍再由队长开启。")
		return false
	}

	now := time.Now()
	boundary := EffectiveFubenBoundary(now)
	leader.mu.Lock()
	leaderEntered := leader.player != nil && leader.player.HasEnteredTowerSince(boundary)
	leader.mu.Unlock()
	if leaderEntered {
		leader.SendNotice("今日已进入过玲珑妖塔，请明日再来。")
		return false
	}
	for _, fs := range readyFollowers {
		fs.mu.Lock()
		memberEntered := fs.player != nil && fs.player.HasEnteredTowerSince(boundary)
		memberName := ""
		if fs.player != nil {
			memberName = fs.player.Name
		}
		fs.mu.Unlock()
		if memberEntered {
			leader.SendNotice(fmt.Sprintf("队员【%s】今日已进入过玲珑妖塔，无法重复进入。", memberName))
			fs.SendNotice("今日已进入过玲珑妖塔，无法重复进入。")
			return false
		}
	}

	oldMapID := h.mgr.TeamActiveMapID(teamID)
	avgLevel := calcPartyAverageLevel(leader, readyFollowers)
	inst := h.CreateFloorInstance(teamID, charID, 1, avgLevel)
	if !switchSessionsToMap(leader, readyFollowers, inst.MapID, tw_map.TowerSpawnX, tw_map.TowerSpawnY) {
		h.DestroyInstance(inst.MapID)
		return false
	}
	if oldMapID > 0 && oldMapID != inst.MapID {
		h.DestroyInstance(oldMapID)
	}

	leader.mu.Lock()
	if leader.player != nil {
		leader.player.MarkTowerEntered(now)
		_ = leader.SavePlayer()
	}
	leader.mu.Unlock()
	for _, fs := range readyFollowers {
		fs.mu.Lock()
		if fs.player != nil {
			fs.player.MarkTowerEntered(now)
			_ = fs.SavePlayer()
		}
		fs.mu.Unlock()
	}

	enterMsg := "已踏入【玲珑妖塔·第1层】，沿塔道绕行可抵北端传送阵前往下一层，如需返回长安可与入口旁土地公对话。"
	leader.SendNotice(enterMsg)
	for _, fs := range readyFollowers {
		fs.SendNotice(enterMsg)
	}
	return true
}

func (h *TowerHub) AdvanceTowerFloor(leader *GameSession, curMapID int32) bool {
	if leader == nil || !fuben.IsFubenMapID(curMapID) {
		return false
	}
	leader.mu.Lock()
	if leader.closed.Load() || leader.stage != StageInWorld || leader.player == nil {
		leader.mu.Unlock()
		return false
	}
	charID := leader.player.CharID
	if leader.InBattle() {
		leader.mu.Unlock()
		leader.SendNotice("战斗中无法进入下一层。")
		return false
	}
	leader.mu.Unlock()

	if GlobalTeamHub.IsFollowingMember(charID) {
		leader.SendNotice("请由队长踏入北端传送阵前往下一层。")
		return false
	}

	inst, ok := h.mgr.GetInstance(curMapID)
	if !ok || inst == nil {
		return false
	}
	remMobs, remBosses, curFloor, remOK := h.mgr.RemainingCounts(curMapID)
	if !remOK {
		return false
	}
	cleared := remMobs == 0 && remBosses == 0
	teamID := inst.TeamID

	if teamID > 0 && GlobalTeamHub.Leader(charID) != charID {
		leader.SendNotice("请由队长踏入北端传送阵前往下一层。")
		return false
	}

	followers := make([]*GameSession, 0)
	for _, fid := range GlobalTeamHub.Followers(charID) {
		fs, ok := GlobalSceneHub.GetSession(fid)
		if !ok || fs == nil || fs == leader || fs.isClosed() {
			continue
		}
		fs.mu.Lock()
		eligible := !fs.closed.Load() && fs.stage == StageInWorld && fs.player != nil &&
			fs.player.MapID == curMapID && !fs.InBattle() && !fs.IsSpectatingLocked()
		fs.mu.Unlock()
		if eligible {
			followers = append(followers, fs)
		}
	}

	avgLevel := calcPartyAverageLevel(leader, followers)
	nextInst := h.CreateFloorInstance(teamID, charID, curFloor+1, avgLevel)
	if !switchSessionsToMap(leader, followers, nextInst.MapID, tw_map.TowerSpawnX, tw_map.TowerSpawnY) {
		h.DestroyInstance(nextInst.MapID)
		return false
	}
	h.DestroyInstance(curMapID)

	var msg string
	if cleared {
		msg = fmt.Sprintf("全灭第%d层妖魔，神威赫赫！已踏入【%s】！", curFloor, nextInst.Scene.MapName)
	} else {
		msg = fmt.Sprintf("已踏入【%s】，此层妖气更盛，诸位道友务必小心。", nextInst.Scene.MapName)
	}
	leader.SendNotice(msg)
	for _, fs := range followers {
		fs.SendNotice(msg)
	}
	return true
}

func (h *TowerHub) ExitTowerToChangan(actor *GameSession, curMapID int32) bool {
	if actor == nil || !fuben.IsFubenMapID(curMapID) {
		return false
	}
	actor.mu.Lock()
	if actor.closed.Load() || actor.player == nil {
		actor.mu.Unlock()
		return false
	}
	charID := actor.player.CharID
	actor.mu.Unlock()

	if _, ok := h.mgr.GetInstance(curMapID); !ok {
		return false
	}

	followers := make([]*GameSession, 0)
	if GlobalTeamHub.Leader(charID) == charID {
		for _, fid := range GlobalTeamHub.Followers(charID) {
			if fs, exists := GlobalSceneHub.GetSession(fid); exists && fs != nil && fs != actor && !fs.isClosed() {
				followers = append(followers, fs)
			}
		}
	}

	switchSessionsToMap(actor, followers, tw_map.ChanganMapID, 24, 21)
	if len(GlobalSceneHub.ListOtherSessions(curMapID, 0)) == 0 {
		h.DestroyInstance(curMapID)
	}
	actor.SendNotice("已离开玲珑妖塔，返回长安城李靖元神处。")
	for _, fs := range followers {
		fs.SendNotice("队长已带领队伍离开玲珑妖塔，返回长安城。")
	}
	return true
}

func (h *TowerHub) OnTeamMembershipChanged(departedIDs []int32, remainingIDs []int32, disbanded bool) {
	if h == nil || h.mgr == nil {
		return
	}
	checkedMaps := make(map[int32]struct{})
	evictMembers := func(ids []int32, notice string) {
		for _, cid := range ids {
			sess, ok := GlobalSceneHub.GetSession(cid)
			if !ok || sess == nil || sess.isClosed() {
				continue
			}
			sess.mu.Lock()
			var curMap int32
			if sess.player != nil {
				if _, isTower := h.mgr.GetInstance(sess.player.MapID); isTower {
					curMap = sess.player.MapID
					if !sess.InBattle() {
						sess.switchMap(tw_map.ChanganMapID, 24, 21)
					}
				}
			}
			sess.mu.Unlock()
			if curMap > 0 {
				checkedMaps[curMap] = struct{}{}
				sess.SendNotice(notice)
			}
		}
	}

	evictMembers(departedIDs, "已脱离妖塔队伍，传送回长安城。")
	if disbanded {
		evictMembers(remainingIDs, "队伍已解散，已传送回长安城。")
	} else if len(remainingIDs) > 0 {
		if newLeader := GlobalTeamHub.Leader(remainingIDs[0]); newLeader > 0 {
			affected := h.mgr.UpdateLeaderOnMaps(func(mapID int32) bool {
				for _, rid := range remainingIDs {
					if snap, ok := GlobalSceneHub.GetSnapshot(rid); ok && snap.MapID == mapID {
						return true
					}
				}
				return false
			}, newLeader)
			for _, mapID := range affected {
				checkedMaps[mapID] = struct{}{}
			}
		}
	}

	for mapID := range checkedMaps {
		if len(GlobalSceneHub.ListOtherSessions(mapID, 0)) == 0 {
			h.DestroyInstance(mapID)
		}
	}
}

var (
	_ npc.TowerEntryBridge = (*GameSession)(nil)
	_ tower.SessionBridge  = (*towerSessionAdapter)(nil)
)

type towerSessionAdapter struct {
	s *GameSession
}

func (a *towerSessionAdapter) SendPacket(pkt *protocol.Packet) error {
	return a.s.SendPacket(pkt)
}

func (a *towerSessionAdapter) SendTaskDialogPacket(npcID int16, idxTask int8, status int8, text string) {
	a.s.sendTaskDialogPacket(npcID, idxTask, status, text)
}

func (a *towerSessionAdapter) ClearOtherTaskDialogsForTower() {
	a.s.ClearOtherTaskDialogsForTower()
}

func (s *GameSession) ClearOtherTaskDialogsForTower() {
	s.synthUI.PendingDialog = economy.SynthDialogNone
	s.synthUI.PendingBatchConsumableID = 0
	s.warehouseUI.Reset()
	s.yunyouUI.reset()
	s.panelUI.ClearPendingDialogs(false)
	s.fabaoMasterUI.ClearPendingDialog()
	s.sixiangUI.Reset()
	s.clearSilverFallbackConfirm()
}

func (s *GameSession) OpenTowerEntryMenu(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	tower.OpenEntryMenu(&towerSessionAdapter{s: s}, &s.towerUI, npcID)
}

func (s *GameSession) handleTowerDialogUnlocked(state tower.PanelState, idxTask int8) {
	switch state.PendingDialog {
	case tower.DialogEntry:
		switch idxTask {
		case 1:
			GlobalTowerHub.EnterTowerFromLiJing(s)
		case 2:
			GlobalSixiangHub.EnterFromLiJing(s)
		}
	case tower.DialogEarthGod:
		if idxTask == 1 {
			GlobalTowerHub.ExitTowerToChangan(s, state.MapID)
		}
	case tower.DialogBoss:
		if idxTask == 1 {
			GlobalTowerHub.TriggerEntityBattle(s, state.MapID, state.EntityID)
		}
	}
}

func (s *GameSession) handleTowerNPCInteract(mapID, npcID int32) (handled bool, triggerMobID int32) {
	if s == nil {
		return false, 0
	}
	return tower.HandleNPCInteract(GlobalTowerHub.mgr, &towerSessionAdapter{s: s}, &s.towerUI, mapID, npcID)
}
