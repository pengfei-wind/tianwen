package app

import (
	"fmt"
	"time"

	"tw_wind/config"
	"tw_wind/lib/economy"
	"tw_wind/lib/fuben"
	"tw_wind/lib/fuben/sixiang"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/protocol"
)

// SixiangHub 负责将 lib/fuben/sixiang 实例状态与在线会话、场景广播及战斗结算对接
type SixiangHub struct {
	mgr *sixiang.Manager
}

// GlobalSixiangHub 全局太虚四象阵副本调度器
var GlobalSixiangHub = NewSixiangHub()

// NewSixiangHub 创建太虚四象阵调度器
func NewSixiangHub() *SixiangHub {
	return &SixiangHub{mgr: sixiang.NewManager()}
}

// Reset 清空全部活跃实例并注销对应动态地图
func (h *SixiangHub) Reset() {
	if h == nil || h.mgr == nil {
		return
	}
	for _, mapID := range h.mgr.Reset() {
		GlobalMaps.Unregister(mapID)
	}
}

// HasInstance 判断地图编号是否为活跃的太虚四象阵实例
func (h *SixiangHub) HasInstance(mapID int32) bool {
	if h == nil || h.mgr == nil {
		return false
	}
	return h.mgr.HasInstance(mapID)
}

// GetInstance 获取指定地图的太虚四象阵实例
func (h *SixiangHub) GetInstance(mapID int32) (*sixiang.Instance, bool) {
	if h == nil || h.mgr == nil {
		return nil, false
	}
	return h.mgr.GetInstance(mapID)
}

// TeamActiveMapID 返回队伍当前活跃的太虚四象阵地图编号
func (h *SixiangHub) TeamActiveMapID(teamID int32) int32 {
	if h == nil || h.mgr == nil {
		return 0
	}
	return h.mgr.TeamActiveMapID(teamID)
}

// GetEntitySnapshot 获取阵内指定存活实体的快照
func (h *SixiangHub) GetEntitySnapshot(mapID, entityID int32) (sixiang.Entity, sixiang.InstanceSnapshot, bool) {
	if h == nil || h.mgr == nil {
		return sixiang.Entity{}, sixiang.InstanceSnapshot{}, false
	}
	return h.mgr.GetEntitySnapshot(mapID, entityID)
}

// CreateInstance 创建太虚四象阵实例并注册场景地图
func (h *SixiangHub) CreateInstance(teamID, leaderID int32, avgLevel ...int16) *sixiang.Instance {
	inst := h.mgr.CreateInstance(teamID, leaderID, avgLevel...)
	GlobalMaps.Register(inst.Scene)
	return inst
}

// DestroyInstance 销毁实例并从全局地图表移除
func (h *SixiangHub) DestroyInstance(mapID int32) {
	if h == nil || h.mgr == nil {
		return
	}
	if h.mgr.DestroyInstance(mapID) {
		GlobalMaps.Unregister(mapID)
	}
}

// EnterFromLiJing 由长安城李靖元神引导队伍进入太虚四象阵
func (h *SixiangHub) EnterFromLiJing(leader *GameSession) bool {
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
		leader.SendNotice("战斗中无法进入太虚四象阵。")
		return false
	}
	charID := leader.player.CharID
	srcMapID := leader.player.MapID
	leader.mu.Unlock()

	teamID := GlobalTeamHub.TeamID(charID)
	if teamID == 0 {
		leader.SendNotice("进入太虚四象阵必须先组队！请与道友组队后再由队长前来开启。")
		return false
	}
	if GlobalTeamHub.Leader(charID) != charID {
		leader.SendNotice("只有队长才能带领队伍进入太虚四象阵。")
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
	if 1+len(readyFollowers) < sixiang.MinTeamMembers {
		leader.SendNotice("太虚四象阵凶险莫测，请先结成队伍再由队长开启。")
		return false
	}

	now := time.Now()
	boundary := EffectiveFubenBoundary(now)
	leader.mu.Lock()
	leaderEntered := leader.player != nil && leader.player.HasEnteredSixiangSince(boundary)
	leader.mu.Unlock()
	if leaderEntered {
		leader.SendNotice("今日已进入过太虚四象阵，请明日再来。")
		return false
	}
	for _, fs := range readyFollowers {
		fs.mu.Lock()
		memberEntered := fs.player != nil && fs.player.HasEnteredSixiangSince(boundary)
		memberName := ""
		if fs.player != nil {
			memberName = fs.player.Name
		}
		fs.mu.Unlock()
		if memberEntered {
			leader.SendNotice(fmt.Sprintf("队员【%s】今日已进入过太虚四象阵，无法重复进入。", memberName))
			fs.SendNotice("今日已进入过太虚四象阵，无法重复进入。")
			return false
		}
	}

	oldMapID := h.mgr.TeamActiveMapID(teamID)
	avgLevel := calcPartyAverageLevel(leader, readyFollowers)
	inst := h.CreateInstance(teamID, charID, avgLevel)
	if !switchSessionsToMap(leader, readyFollowers, inst.MapID, tw_map.SixiangSpawnX, tw_map.SixiangSpawnY) {
		h.DestroyInstance(inst.MapID)
		return false
	}
	if oldMapID > 0 && oldMapID != inst.MapID {
		h.DestroyInstance(oldMapID)
	}

	leader.mu.Lock()
	if leader.player != nil {
		leader.player.MarkSixiangEntered(now)
		_ = leader.SavePlayer()
	}
	leader.mu.Unlock()
	for _, fs := range readyFollowers {
		fs.mu.Lock()
		if fs.player != nil {
			fs.player.MarkSixiangEntered(now)
			_ = fs.SavePlayer()
		}
		fs.mu.Unlock()
	}

	enterMsg := "已踏入【太虚四象阵】，可先破四方灵将削弱封印，亦可径赴中坛直面九天幻尊。"
	leader.SendNotice(enterMsg)
	for _, fs := range readyFollowers {
		fs.SendNotice(enterMsg)
	}
	return true
}

// TriggerEntityBattle 锁定阵内目标并发起战斗，同时将当场封印与赐福状态快照注入掉落回调
func (h *SixiangHub) TriggerEntityBattle(leader *GameSession, mapID, entityID int32) bool {
	if leader == nil || !h.HasInstance(mapID) {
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
		leader.SendNotice("组队状态下只有队长才能发起挑战。")
		return false
	}

	entCopy, specs, remainingSeals, greedStacks, avgLevel, ok := h.mgr.TryLockEntityForBattle(mapID, entityID, trialEnemyUnitID)
	if !ok {
		return false
	}

	enemies := toBattleEnemies(specs)
	npcDef := sixiang.BuildNPCDef(&entCopy, avgLevel, remainingSeals)
	capturedKind := entCopy.Kind
	capturedSeals := remainingSeals
	capturedGreed := greedStacks
	hook := &fuben.BattleHook{
		FubenID:  sixiang.FubenID,
		MapID:    mapID,
		EntityID: entCopy.ID,
		Kind:     int8(entCopy.Kind),
		RollDrops: func() []fuben.DropItem {
			switch {
			case capturedKind.IsGuardian():
				return sixiang.RollGuardianDrops(capturedGreed)
			case capturedKind == sixiang.EntityFinalBoss:
				return sixiang.RollFinalBossDrops(capturedSeals, capturedGreed)
			case capturedKind == sixiang.EntityHeartDemon:
				return sixiang.RollHeartDemonDrops(capturedGreed)
			default:
				return nil
			}
		},
	}

	if !leader.startBattleWithEnemiesAndHook(npcDef, enemies, hook) {
		h.ReleaseEntityBattleLock(mapID, entityID)
		return false
	}
	return true
}

// ReleaseEntityBattleLock 释放阵内实体战斗锁
func (h *SixiangHub) ReleaseEntityBattleLock(mapID, entityID int32) {
	if h == nil || h.mgr == nil {
		return
	}
	h.mgr.ReleaseEntityBattleLock(mapID, entityID)
}

// ResolveEntityBattleOutcomeForTest 仅供单元测试模拟战斗结算结果
func (h *SixiangHub) ResolveEntityBattleOutcomeForTest(mapID, entityID int32, outcome int8, leader *GameSession) {
	var kind int8
	if ent, _, ok := h.GetEntitySnapshot(mapID, entityID); ok {
		kind = int8(ent.Kind)
	}
	h.HandleBattleFinished(&fuben.BattleHook{
		FubenID:  sixiang.FubenID,
		MapID:    mapID,
		EntityID: entityID,
		Kind:     kind,
	}, outcome, leader)
}

// HandleBattleFinished 处理太虚四象阵战斗结束后的消隐、灵匣生成、隐藏心魔与赐福触发
func (h *SixiangHub) HandleBattleFinished(hook *fuben.BattleHook, outcome int8, leaderSess *GameSession) {
	if h == nil || h.mgr == nil || hook == nil || !h.HasInstance(hook.MapID) {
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
			for _, spawned := range res.SpawnedNPCs {
				_ = sess.SendPacket(newMapNPCDataPacket(spawned))
			}
			switch {
			case res.DefeatedKind.IsGuardian():
				sess.SendNotice(fmt.Sprintf("已击败【%s】，【%s】应声破碎！", res.DefeatedName, res.DefeatedKind.SealName()))
			case res.BossDefeated && res.HeartDemonUnlocked:
				sess.SendNotice("九天幻尊已伏诛！太虚灵匣现世，同时一股心魔魔气凝聚于主坛北侧！")
			case res.BossDefeated:
				sess.SendNotice("九天幻尊已伏诛！太虚灵匣现世于主坛南侧，诸位道友快去开启吧。")
			default:
				sess.SendNotice(fmt.Sprintf("已击败【%s】！", res.DefeatedName))
			}
		}

		if res.BossDefeated && res.BossClearedSeals == 4 {
			leaderName := ""
			if leaderSess != nil {
				leaderSess.mu.Lock()
				if leaderSess.player != nil {
					leaderName = leaderSess.player.Name
				}
				leaderSess.mu.Unlock()
			}
			if leaderName != "" {
				broadcastGeneralSystemNotice(fmt.Sprintf("神威赫赫！【%s】率队未破一印直取【太虚四象阵】九天幻尊，名震三界！", leaderName))
			}
		}

		if res.TriggeredBlessing && leaderSess != nil && !leaderSess.isClosed() {
			leaderSess.mu.Lock()
			if !leaderSess.closed.Load() && leaderSess.player != nil && leaderSess.player.MapID == hook.MapID {
				leaderSess.OpenSixiangBlessingDialog(hook.MapID)
			}
			leaderSess.mu.Unlock()
		}
		return
	}

	if outcome == BattleOutcomeDefeat {
		h.repositionPartyToEntrance(hook.MapID, leaderSess)
	}
}

func (h *SixiangHub) repositionPartyToEntrance(mapID int32, leader *GameSession) {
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
			sess.player.X = tw_map.SixiangSpawnX
			sess.player.Y = tw_map.SixiangSpawnY
			charID := sess.player.CharID
			sess.sendMovement(charID, tw_map.SixiangSpawnX, tw_map.SixiangSpawnY, mapID)
			sess.mu.Unlock()
			GlobalSceneHub.UpdatePosition(charID, mapID, tw_map.SixiangSpawnX, tw_map.SixiangSpawnY)
			continue
		}
		sess.mu.Unlock()
	}
}

// ApplyBlessingChoice 由队长敲定灵坛天机赐福并在灵泉回春时治愈全队
func (h *SixiangHub) ApplyBlessingChoice(leader *GameSession, mapID int32, choice sixiang.BlessingKind) bool {
	if h == nil || h.mgr == nil || leader == nil || !h.HasInstance(mapID) {
		return false
	}
	res, ok := h.mgr.ApplyBlessing(mapID, choice)
	if !ok {
		return false
	}

	sessions := GlobalSceneHub.ListOtherSessions(mapID, 0)
	if len(sessions) == 0 {
		sessions = []*GameSession{leader}
	}

	var notice string
	switch res.Choice {
	case sixiang.BlessingHeal:
		notice = "天机降临：【灵泉回春】生效，全队气血法力尽数恢复，并获四象护佑！"
	case sixiang.BlessingFury:
		notice = "天机降临：【破军战意】生效，阵中敌势守御削弱，然攻势愈厉！"
	case sixiang.BlessingGreed:
		notice = "天机降临：【天机贪婪】生效，阵中敌势更盛，霓裳灵晶机缘随之大增！"
	}

	for _, sess := range sessions {
		if sess == nil || sess.isClosed() {
			continue
		}
		if res.Choice == sixiang.BlessingHeal {
			sess.mu.Lock()
			if !sess.closed.Load() && sess.player != nil {
				sess.player.RecalculateStats()
				sess.player.RecalculatePetStats()
				sess.player.HP = sess.player.TotalStats.MaxHP
				sess.player.MP = sess.player.TotalStats.MaxMP
				for _, pet := range sess.player.Pets {
					if pet != nil {
						pet.HP = pet.MaxHP
						pet.MP = pet.MaxMP
					}
				}
				sess.SyncVitals()
				sess.syncActivePetVitals()
				_ = sess.SavePlayer()
			}
			sess.mu.Unlock()
		}
		sess.SendNotice(notice)
	}
	return true
}

// OpenChestForPlayer 为阵内角色开启一次太虚灵匣，背包满时回滚领取标记避免奖励丢失
func (h *SixiangHub) OpenChestForPlayer(s *GameSession, mapID int32) bool {
	if h == nil || h.mgr == nil || s == nil || !h.HasInstance(mapID) {
		return false
	}
	s.mu.Lock()
	if s.closed.Load() || s.player == nil {
		s.mu.Unlock()
		return false
	}
	charID := s.player.CharID
	s.mu.Unlock()

	claim, err := h.mgr.ClaimChest(mapID, charID)
	if err != nil {
		s.SendNotice(err.Error())
		return false
	}

	s.mu.Lock()
	if s.closed.Load() || s.player == nil {
		s.mu.Unlock()
		h.mgr.UnclaimChest(mapID, charID)
		return false
	}
	syncs, addErr := s.player.AddBagStackWithBind(config.CostumeReforgeCrystalID, config.CostumeReforgeCrystalName, claim.Count, false)
	if addErr != nil {
		s.mu.Unlock()
		h.mgr.UnclaimChest(mapID, charID)
		s.SendNotice("随身背包空间不足，请先清理背包后再开启太虚灵匣。")
		return false
	}
	for _, entry := range syncs {
		if entry.Item != nil {
			s.sendItemSyncPacket(entry.Item, 0, entry.GridSlot)
		}
	}
	_ = s.SavePlayer()
	s.mu.Unlock()

	if claim.CritMult >= 3 {
		s.SendNotice(fmt.Sprintf("灵匣大放祥光！喜获【%s】×%d！", config.CostumeReforgeCrystalName, claim.Count))
	} else if claim.CritMult == 2 {
		s.SendNotice(fmt.Sprintf("灵匣宝光盈盈！获得【%s】×%d！", config.CostumeReforgeCrystalName, claim.Count))
	} else {
		s.SendNotice(fmt.Sprintf("开启太虚灵匣，获得【%s】×%d。", config.CostumeReforgeCrystalName, claim.Count))
	}
	return true
}

// ExitToChangan 带领队伍或单人退出太虚四象阵返回长安城李靖元神处
func (h *SixiangHub) ExitToChangan(actor *GameSession, curMapID int32) bool {
	if actor == nil || !h.HasInstance(curMapID) {
		return false
	}
	actor.mu.Lock()
	if actor.closed.Load() || actor.player == nil {
		actor.mu.Unlock()
		return false
	}
	charID := actor.player.CharID
	actor.mu.Unlock()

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
	actor.SendNotice("已离开太虚四象阵，返回长安城李靖元神处。")
	for _, fs := range followers {
		fs.SendNotice("队长已带领队伍离开太虚四象阵，返回长安城。")
	}
	return true
}

// OnTeamMembershipChanged 仅处理身处太虚四象阵实例内的成员离队、解散与队长移交
func (h *SixiangHub) OnTeamMembershipChanged(departedIDs []int32, remainingIDs []int32, disbanded bool) {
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
			if sess.player != nil && h.HasInstance(sess.player.MapID) {
				curMap = sess.player.MapID
				if !sess.InBattle() {
					sess.switchMap(tw_map.ChanganMapID, 24, 21)
				}
			}
			sess.mu.Unlock()
			if curMap > 0 {
				checkedMaps[curMap] = struct{}{}
				sess.SendNotice(notice)
			}
		}
	}

	evictMembers(departedIDs, "已脱离四象阵队伍，传送回长安城。")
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

var _ sixiang.SessionBridge = (*sixiangSessionAdapter)(nil)

type sixiangSessionAdapter struct {
	s *GameSession
}

func (a *sixiangSessionAdapter) SendPacket(pkt *protocol.Packet) error {
	return a.s.SendPacket(pkt)
}

func (a *sixiangSessionAdapter) SendTaskDialogPacket(npcID int16, idxTask int8, status int8, text string) {
	a.s.sendTaskDialogPacket(npcID, idxTask, status, text)
}

func (a *sixiangSessionAdapter) ClearOtherTaskDialogsForSixiang() {
	a.s.ClearOtherTaskDialogsForSixiang()
}

// ClearOtherTaskDialogsForSixiang 清空除太虚四象阵外的待确认任务弹窗状态
func (s *GameSession) ClearOtherTaskDialogsForSixiang() {
	s.synthUI.PendingDialog = economy.SynthDialogNone
	s.synthUI.PendingBatchConsumableID = 0
	s.warehouseUI.Reset()
	s.yunyouUI.reset()
	s.panelUI.ClearPendingDialogs(false)
	s.fabaoMasterUI.ClearPendingDialog()
	s.towerUI.Reset()
	s.clearSilverFallbackConfirm()
}

// OpenSixiangBlessingDialog 打开灵坛天机三选一赐福弹窗
func (s *GameSession) OpenSixiangBlessingDialog(mapID int32) {
	if s == nil || s.player == nil {
		return
	}
	sixiang.OpenBlessingDialog(GlobalSixiangHub.mgr, &sixiangSessionAdapter{s: s}, &s.sixiangUI, mapID)
}

func (s *GameSession) handleSixiangDialogUnlocked(state sixiang.PanelState, idxTask int8) {
	switch state.PendingDialog {
	case sixiang.DialogGuide:
		if state.GuideHasBlessing {
			switch idxTask {
			case 1:
				s.mu.Lock()
				s.OpenSixiangBlessingDialog(state.MapID)
				s.mu.Unlock()
			case 2:
				GlobalSixiangHub.ExitToChangan(s, state.MapID)
			}
			return
		}
		if idxTask == 1 {
			GlobalSixiangHub.ExitToChangan(s, state.MapID)
		}
	case sixiang.DialogChallenge:
		if idxTask == 1 {
			GlobalSixiangHub.TriggerEntityBattle(s, state.MapID, state.EntityID)
		}
	case sixiang.DialogBlessing:
		switch idxTask {
		case 1:
			GlobalSixiangHub.ApplyBlessingChoice(s, state.MapID, sixiang.BlessingHeal)
		case 2:
			GlobalSixiangHub.ApplyBlessingChoice(s, state.MapID, sixiang.BlessingFury)
		case 3:
			GlobalSixiangHub.ApplyBlessingChoice(s, state.MapID, sixiang.BlessingGreed)
		}
	case sixiang.DialogChest:
		if idxTask == 1 {
			GlobalSixiangHub.OpenChestForPlayer(s, state.MapID)
		}
	}
}

func (s *GameSession) handleSixiangNPCInteract(mapID, npcID int32) bool {
	if s == nil {
		return false
	}
	return sixiang.HandleNPCInteract(GlobalSixiangHub.mgr, &sixiangSessionAdapter{s: s}, &s.sixiangUI, mapID, npcID)
}
