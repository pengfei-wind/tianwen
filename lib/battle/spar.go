package battle

import (
	"fmt"
	"log"
	"sync"
	"time"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/social"
	"tw_wind/lib/skill"
)

const (
	sparSubInvite  int8 = 1 // 服务端推送切磋确认弹窗
	sparSubApply   int8 = 2 // 发起切磋
	sparSubConfirm int8 = 3 // 组队切磋二次确认
	sparSubReject  int8 = 4 // 拒绝切磋
	sparSubAccept  int8 = 5 // 接受切磋并开战

	sparMinDotDamage int32 = 10
)

// SparInviteHub 在线玩家切磋邀请记录
type SparInviteHub struct {
	mu      sync.Mutex
	pending map[int32]int32
}

// e.SparHub 全局切磋邀请管理
func NewSparInviteHub() *SparInviteHub {
	return &SparInviteHub{
		pending: make(map[int32]int32),
	}
}

func (h *SparInviteHub) Reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pending = make(map[int32]int32)
}

func (h *SparInviteHub) SetPending(targetID, inviterID int32) {
	if targetID <= 0 || inviterID <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pending[targetID] = inviterID
}

// ConsumePending 校验并消费双方的切磋邀请
func (h *SparInviteHub) ConsumePending(targetID, inviterID int32) bool {
	if targetID <= 0 || inviterID <= 0 {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	recorded, ok := h.pending[targetID]
	if !ok || recorded != inviterID {
		return false
	}
	delete(h.pending, targetID)
	return true
}

func (h *SparInviteHub) ClearMatching(targetID, inviterID int32) bool {
	return h.ConsumePending(targetID, inviterID)
}

// ClearCharacter 清理某角色作为邀请方或受邀方的未决切磋邀请
func (h *SparInviteHub) ClearCharacter(charID int32) {
	if charID <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.pending, charID)
	for targetID, inviterID := range h.pending {
		if inviterID == charID {
			delete(h.pending, targetID)
		}
	}
}

type sparFighter struct {
	session         Session
	player          *player.Player
	unitID          int32
	camp            int16
	position        int16
	name            string
	modelID         int32
	sectID          int16
	avatarID        int16
	level           int16
	hp              int32
	maxHP           int32
	mp              int32
	maxMP           int32
	sp              int16
	maxSP           int16
	baseStats       battleCombatantStats
	speed           int16
	curseResist     int16
	savedHP         int32
	savedMP         int32
	savedSP         int16
	toggleSkill     string
	skills          map[int32]*player.LearnedSkill
	buffs           []ActiveBuff
	cooldowns       map[int32]*skillCooldownState
	skillAvail      battleSkillAvailState
	fabaoCastCounts map[int32]int32
	fabaoEffect     fabaoEffectState
	pendingCmd              *battleSubmittedCommand
	pendingPetCmd           *battleSubmittedCommand
	autoBattle              bool
	restoreClientAuto       bool
	preserveRestoredPetAuto bool
	autoCmd                 *BattleCommand
	autoPetCmd      *BattleCommand
	autoTimer       *time.Timer
	ackReceived     bool
	needTurnReopen  bool
	defending       bool
	godBlessUsed    bool
	guardTargetID   int32
	pet             *battlePetCombatant
	fled            bool
	disconnected    bool
	restored        bool
	diedThisRound   bool
}

func (f *sparFighter) stopAutoTimer() {
	if f != nil && f.autoTimer != nil {
		f.autoTimer.Stop()
		f.autoTimer = nil
	}
}

// SparBattle 单人或组队玩家同步回合制切磋状态
type SparBattle struct {
	env *Env
	mu                 sync.Mutex
	fighters           []*sparFighter
	round                int32
	nextEffectKey        int16
	followUpHitThisRound map[int32]bool
	turnOpenedAt       time.Time
	awaitingAck        bool
	ackCtrl            battleAckController
	manualTurnCtrl     battleAckController
	roundActionCount   int
	roundSync          battleRoundSyncTracker
	pendingEnd         bool
	winnerCamp         int16
	fledUnitID         int32
	fledName           string
	finished           bool
	spectators         []*spectateSession
	pendingToggleSyncs []pendingToggleSync
}

func (sb *SparBattle) drainPendingToggleSyncsLocked() []pendingToggleSync {
	if len(sb.pendingToggleSyncs) == 0 {
		return nil
	}
	syncs := sb.pendingToggleSyncs
	sb.pendingToggleSyncs = nil
	return syncs
}


func newSparInvitePacket(inviterID int32, members []social.ScenePlayerSnapshot) *protocol.Packet {
	if len(members) == 0 {
		return nil
	}
	pkt := protocol.NewPacket(protocol.OpSparPacket).
		AddByte(sparSubInvite).
		AddInt(inviterID).
		AddInt(inviterID).
		AddByte(int8(len(members)))
	for _, m := range members {
		level := int16(m.Level)
		if level <= 0 {
			level = 1
		}
		sectCode := m.SectCode
		if sectCode <= 0 || sectCode > 8 {
			sectCode = 1
		}
		pkt.AddString(m.Name).
			AddShort(level).
			AddShort(int16(sectCode))
	}
	return pkt
}

// handleSparPacket 处理切磋子协议（OpCode 1157）
func (e *Env) handleSparPacket(s Session, pkt *protocol.Packet) {
	if pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	subCmdVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	subCmd := int8(subCmdVal)

	if len(pkt.Elements) < 2 {
		return
	}

	switch subCmd {
	case sparSubApply, sparSubConfirm:
		peerIdx := 1
		if len(pkt.Elements) >= 3 {
			peerIdx = 2
		}
		targetVal, ok := pkt.GetInteger(peerIdx)
		if !ok {
			return
		}
		e.handleSparApply(s, int32(targetVal))
	case sparSubReject, sparSubAccept:
		inviterVal, ok := pkt.GetInteger(1)
		if !ok {
			return
		}
		inviterID := int32(inviterVal)
		if subCmd == sparSubReject {
			e.handleSparReject(s, inviterID)
		} else {
			e.handleSparAccept(s, inviterID)
		}
	}
}

func (e *Env) handleSparApply(s Session, targetID int32) {
	s.SessionLock()
	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	if (s.BattleState().Battle != nil && s.BattleState().Battle.active) || s.BattleState().Spectating != nil {
		s.SessionUnlock()
		s.SendSystemNotice("正在战斗或观战中，无法发起切磋。")
		return
	}
	if def, found := npc.GetNPC(targetID); found {
		s.SessionUnlock()
		e.StartTrialBattle(s, def)
		return
	}
	if targetID <= 0 || targetID == s.Player().CharID {
		s.SessionUnlock()
		s.SendSystemNotice("无法对自己发起切磋。")
		return
	}
	fromSnap, ok := s.SnapshotFromPlayer()
	s.SessionUnlock()
	if !ok {
		return
	}

	fromLeader := e.teamLeader(fromSnap.CharID)
	fromAway := e.teamIsAway(fromSnap.CharID)
	if fromLeader > 0 && fromLeader != fromSnap.CharID && !fromAway {
		s.SendSystemNotice("你在队伍中不是队长，只有队长才能发起组队切磋。")
		return
	}

	targetLeader := e.teamLeader(targetID)
	targetAway := e.teamIsAway(targetID)
	if fromLeader > 0 && !fromAway && targetLeader == fromLeader && !targetAway {
		s.SendSystemNotice("同一队伍的队友之间无法切磋。")
		return
	}
	if targetLeader > 0 && targetLeader != targetID && !targetAway {
		targetID = targetLeader
	}
	if targetID == fromSnap.CharID {
		s.SendSystemNotice("无法对自己发起切磋。")
		return
	}

	targetSession, found := e.getSceneSession(targetID)
	if !found || targetSession == nil {
		s.SendSystemNotice("对方当前不在线，无法切磋。")
		return
	}

	targetSession.SessionLock()
	if targetSession.IsClosed() || !targetSession.IsInWorld() || targetSession.Player() == nil {
		targetSession.SessionUnlock()
		s.SendSystemNotice("对方当前不在线，无法切磋。")
		return
	}
	if (targetSession.BattleState().Battle != nil && targetSession.BattleState().Battle.active) || targetSession.BattleState().Spectating != nil {
		targetSession.SessionUnlock()
		s.SendSystemNotice("对方正在战斗或观战中，请稍后再试。")
		return
	}
	targetMapID := targetSession.Player().MapID
	targetName := targetSession.Player().Name
	targetSession.SessionUnlock()

	if targetMapID != fromSnap.MapID {
		s.SendSystemNotice("对方与你不在同一场景，无法面对面切磋。")
		return
	}

	inviteMembers := []social.ScenePlayerSnapshot{fromSnap}
	if fromLeader == fromSnap.CharID && !fromAway {
		for _, followerID := range e.teamFollowers(fromSnap.CharID) {
			if len(inviteMembers) >= 5 {
				break
			}
			followerSess, okFollower := e.getSceneSession(followerID)
			if !okFollower || followerSess == nil || followerSess == s {
				continue
			}
			followerSess.SessionLock()
			if !followerSess.IsClosed() &&
				followerSess.IsInWorld() &&
				followerSess.Player() != nil &&
				(followerSess.BattleState().Battle == nil || !followerSess.BattleState().Battle.active) &&
				followerSess.BattleState().Spectating == nil &&
				followerSess.Player().MapID == fromSnap.MapID {
				if snap, okSnap := followerSess.SnapshotFromPlayer(); okSnap {
					inviteMembers = append(inviteMembers, snap)
				}
			}
			followerSess.SessionUnlock()
		}
	}

	e.SparHub.SetPending(targetID, fromSnap.CharID)
	_ = targetSession.SendPacket(newSparInvitePacket(fromSnap.CharID, inviteMembers))
	s.SendSystemNotice(fmt.Sprintf("已向【%s】发出切磋邀请，等待对方回应。", targetName))
}

func (e *Env) handleSparReject(s Session, inviterID int32) {
	s.SessionLock()
	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	selfID := s.Player().CharID
	selfName := s.Player().Name
	s.SessionUnlock()

	if !e.SparHub.ClearMatching(selfID, inviterID) {
		return
	}

	if inviterSession, ok := e.getSceneSession(inviterID); ok && inviterSession != nil {
		inviterName := ""
		inviterSession.SessionLock()
		if inviterSession.Player() != nil {
			inviterName = inviterSession.Player().Name
		}
		inviterSession.SessionUnlock()
		inviterSession.SendSystemNotice(fmt.Sprintf("【%s】拒绝了你的切磋邀请。", selfName))
		if inviterName != "" {
			s.SendSystemNotice(fmt.Sprintf("你已拒绝【%s】的切磋邀请。", inviterName))
			return
		}
	}
	s.SendSystemNotice("你已拒绝切磋邀请。")
}

func (e *Env) handleSparAccept(s Session, inviterID int32) {
	s.SessionLock()
	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	if (s.BattleState().Battle != nil && s.BattleState().Battle.active) || s.BattleState().Spectating != nil {
		s.SessionUnlock()
		s.SendSystemNotice("正在战斗或观战中，无法接受切磋。")
		return
	}
	selfID := s.Player().CharID
	s.SessionUnlock()

	if inviterID <= 0 || inviterID == selfID {
		return
	}
	if !e.SparHub.ConsumePending(selfID, inviterID) {
		s.SendSystemNotice("切磋邀请已过期或已被取消。")
		return
	}

	inviterSession, ok := e.getSceneSession(inviterID)
	if !ok || inviterSession == nil {
		s.SendSystemNotice("发起切磋的玩家已下线。")
		return
	}

	e.startPvPSparBattle(inviterSession, s)
}

func (e *Env) buildSparFighter(s Session, camp, position int16) *sparFighter {
	s.EnsureCharacterSkills()
	p := s.Player()
	p.RecalculateStats()

	snap := captureBattleFighterSnapshot(p, camp, position, true)
	savedHP, savedMP, savedSP := p.HP, p.MP, p.SP
	maxHP := snap.maxHP
	if maxHP <= 0 {
		maxHP = 100
	}
	battleHP := maxHP

	maxMP := snap.maxMP
	if maxMP < 0 {
		maxMP = 0
	}
	battleMP := maxMP

	initialSP := snap.maxSP / 2

	toggleSkill := e.resolveToggleSkillNameLocked(s)

	skillsCopy := make(map[int32]*player.LearnedSkill, len(p.Skills.Skills))
	for k, sk := range p.Skills.Skills {
		if sk != nil {
			cp := *sk
			skillsCopy[k] = &cp
		}
	}

	baseStats := snap.baseStats
	baseStats.HP = battleHP
	baseStats.MaxHP = maxHP
	baseStats.MP = battleMP
	baseStats.MaxMP = maxMP

	return &sparFighter{
		session:     s,
		player:      p,
		unitID:      p.CharID,
		camp:        camp,
		position:    snap.position,
		name:        snap.name,
		modelID:     snap.modelID,
		sectID:      snap.sectID,
		avatarID:    snap.avatarID,
		level:       snap.level,
		hp:          battleHP,
		maxHP:       maxHP,
		mp:          battleMP,
		maxMP:       maxMP,
		sp:          initialSP,
		maxSP:       snap.maxSP,
		baseStats:   baseStats,
		speed:       snap.speed,
		curseResist: snap.curseResist,
		savedHP:     savedHP,
		savedMP:     savedMP,
		savedSP:     savedSP,
		toggleSkill: toggleSkill,
		skills:      skillsCopy,
		cooldowns:   make(map[int32]*skillCooldownState),
		pet:         snap.pet,
	}
}

func (e *Env) collectSparSideCandidateSessions(leader Session) (int32, []Session) {
	if leader == nil {
		return 0, nil
	}
	leader.SessionLock()
	if leader.IsClosed() || !leader.IsInWorld() || leader.Player() == nil {
		leader.SessionUnlock()
		return 0, nil
	}
	leaderID := leader.Player().CharID
	leader.SessionUnlock()

	candidates := []Session{leader}
	if e.teamLeader(leaderID) == leaderID && !e.teamIsAway(leaderID) {
		for _, followerID := range e.teamFollowers(leaderID) {
			if len(candidates) >= 5 {
				break
			}
			if fs, ok := e.getSceneSession(followerID); ok && fs != nil && fs != leader && !fs.IsClosed() {
				candidates = append(candidates, fs)
			}
		}
	}
	return leaderID, candidates
}

func buildSparEnemyList(opps []*sparFighter) []BattleEnemyCombatant {
	enemies := make([]BattleEnemyCombatant, 0, len(opps))
	for _, opp := range opps {
		if opp == nil {
			continue
		}
		enemies = append(enemies, BattleEnemyCombatant{
			ID:       opp.unitID,
			Position: opp.position,
			Name:     opp.name,
			Level:    opp.level,
			Sect:     opp.sectID,
			ModelID:  opp.modelID,
			HP:       opp.hp,
			MaxHP:    opp.maxHP,
			MP:       opp.mp,
			MaxMP:    opp.maxMP,
			PhysAtk:  opp.baseStats.PhysAtk,
			MagAtk:   opp.baseStats.MagAtk,
			PhysDef:  opp.baseStats.PhysDef,
			MagDef:   opp.baseStats.MagDef,
			Speed:    opp.speed,
		})
	}
	return enemies
}

func (e *Env) startPvPSparBattle(host, guest Session) {
	if host == nil || guest == nil || host == guest {
		return
	}

	hostLeaderID, hostCandidates := e.collectSparSideCandidateSessions(host)
	guestLeaderID, guestCandidates := e.collectSparSideCandidateSessions(guest)
	if len(hostCandidates) == 0 {
		guest.SendSystemNotice("发起切磋的玩家已离开。")
		return
	}
	if len(guestCandidates) == 0 {
		host.SendSystemNotice("接受切磋的玩家已离开。")
		return
	}

	hostTeamLeader := e.teamLeader(hostLeaderID)
	guestTeamLeader := e.teamLeader(guestLeaderID)
	if hostTeamLeader > 0 && !e.teamIsAway(hostLeaderID) &&
		guestTeamLeader == hostTeamLeader && !e.teamIsAway(guestLeaderID) {
		host.SendSystemNotice("同一队伍的队友之间无法切磋。")
		guest.SendSystemNotice("同一队伍的队友之间无法切磋。")
		return
	}

	allCandidates := make([]Session, 0, len(hostCandidates)+len(guestCandidates))
	allCandidates = append(allCandidates, hostCandidates...)
	allCandidates = append(allCandidates, guestCandidates...)
	locked := lockSessionsInOrderSlice(allCandidates)

	if host.IsClosed() || !host.IsInWorld() || host.Player() == nil {
		unlockSessionsInOrderSlice(locked)
		guest.SendSystemNotice("发起切磋的玩家已离开。")
		return
	}
	if guest.IsClosed() || !guest.IsInWorld() || guest.Player() == nil {
		unlockSessionsInOrderSlice(locked)
		host.SendSystemNotice("接受切磋的玩家已离开。")
		return
	}
	if (host.BattleState().Battle != nil && host.BattleState().Battle.active) || host.BattleState().Spectating != nil || (guest.BattleState().Battle != nil && guest.BattleState().Battle.active) || guest.BattleState().Spectating != nil {
		unlockSessionsInOrderSlice(locked)
		host.SendSystemNotice("其中一方已进入战斗或观战，无法开始切磋。")
		guest.SendSystemNotice("其中一方已进入战斗或观战，无法开始切磋。")
		return
	}
	if host.Player().MapID != guest.Player().MapID {
		unlockSessionsInOrderSlice(locked)
		host.SendSystemNotice("双方不在同一场景，无法开启切磋。")
		guest.SendSystemNotice("双方不在同一场景，无法开启切磋。")
		return
	}

	sharedMapID := host.Player().MapID
	assigned := make(map[Session]bool, len(allCandidates))
	assigned[host] = true
	assigned[guest] = true

	filterFollowers := func(leaderSess Session, leaderID int32, candidates []Session) []Session {
		out := []Session{leaderSess}
		if e.teamLeader(leaderID) != leaderID || e.teamIsAway(leaderID) {
			return out
		}
		for _, cs := range candidates {
			if len(out) >= 5 {
				break
			}
			if cs == nil || cs == leaderSess || assigned[cs] {
				continue
			}
			if cs.IsClosed() || !cs.IsInWorld() || cs.Player() == nil {
				continue
			}
			if (cs.BattleState().Battle != nil && cs.BattleState().Battle.active) || cs.BattleState().Spectating != nil {
				continue
			}
			if cs.Player().MapID != sharedMapID {
				continue
			}
			if e.teamLeader(cs.Player().CharID) != leaderID || e.teamIsAway(cs.Player().CharID) {
				continue
			}
			assigned[cs] = true
			out = append(out, cs)
		}
		return out
	}

	hostSessions := filterFollowers(host, hostLeaderID, hostCandidates)
	guestSessions := filterFollowers(guest, guestLeaderID, guestCandidates)

	camp1 := make([]*sparFighter, 0, len(hostSessions))
	for i, sess := range hostSessions {
		camp1 = append(camp1, e.buildSparFighter(sess, 1, int16(i+1)))
	}
	camp2 := make([]*sparFighter, 0, len(guestSessions))
	for i, sess := range guestSessions {
		camp2 = append(camp2, e.buildSparFighter(sess, 2, int16(i+1)))
	}
	allFighters := make([]*sparFighter, 0, len(camp1)+len(camp2))
	allFighters = append(allFighters, camp1...)
	allFighters = append(allFighters, camp2...)

	now := time.Now()
	sb := &SparBattle{
		env: e,
		fighters:      allFighters,
		round:         1,
		nextEffectKey: 1,
		turnOpenedAt:  now,
	}

	camp1Enemies := buildSparEnemyList(camp2)
	camp2Enemies := buildSparEnemyList(camp1)
	attachBattle := func(f *sparFighter, enemies []BattleEnemyCombatant, peerSess Session, oppLeader *sparFighter) {
		enemiesCopy := make([]BattleEnemyCombatant, len(enemies))
		copy(enemiesCopy, enemies)
		f.session.BattleState().Battle = &BattleSession{
			active:          true,
			round:           1,
			nextEffectKey:   1,
			playerUnitID:    f.unitID,
			enemyUnitID:     oppLeader.unitID,
			enemyName:       oppLeader.name,
			enemies:         enemiesCopy,
			cooldowns:       make(map[int32]*skillCooldownState),
			turnOpenedAt:    now,
			isSpar:          true,
			sparPeerSession: peerSess,
			spar:            sb,
		}
		f.player.State = player.StateWaitingCommand
		f.session.SetSuppressNextBattleMapReload(false)
		e.SparHub.ClearCharacter(f.unitID)
	}

	for _, f := range camp1 {
		attachBattle(f, camp1Enemies, guest, camp2[0])
	}
	for _, f := range camp2 {
		attachBattle(f, camp2Enemies, host, camp1[0])
	}

	unlockSessionsInOrderSlice(locked)

	for _, f := range allFighters {
		f.session.SendCharacterSkillList()
	}

	sb.start()
	for _, f := range allFighters {
		if f != nil {
			e.broadcastCombatFlag(f.unitID, true)
		}
	}
	log.Printf("[Spar] 切磋: %s(%d,%d人) vs %s(%d,%d人)",
		camp1[0].name, camp1[0].unitID, len(camp1), camp2[0].name, camp2[0].unitID, len(camp2))
}

func (sb *SparBattle) start() {
	sb.mu.Lock()
	var unitPackets []*protocol.Packet
	for _, f := range sb.fighters {
		if f == nil {
			continue
		}
		appendBattlePlayerPackets(
			&unitPackets,
			f.unitID, f.modelID, f.level, f.avatarID, f.camp,
			f.hp, f.maxHP, f.mp, f.maxMP,
			f.name, f.sp, f.position, f.player,
		)
		if f.pet != nil {
			unitPackets = append(unitPackets, newBattlePetCombatantPacket(f.pet))
		}
	}
	out := make([]battleOutboundPacket, 0, len(sb.fighters)*(len(unitPackets)+3))
	for _, viewer := range sb.fighters {
		if !sb.isActiveFighter(viewer) {
			continue
		}
		out = append(out, battleOutboundPacket{dst: viewer.session, pkt: newBattleResetPacket(viewer.unitID)})
		for _, pkt := range unitPackets {
			out = append(out, battleOutboundPacket{dst: viewer.session, pkt: pkt})
		}
	}

	var introEffects []BattleEffect
	for _, f := range sb.fighters {
		if f == nil || f.toggleSkill == "" {
			continue
		}
		logic := config.GetSkillLogic(f.toggleSkill)
		if logic == nil || logic.Buff == nil {
			continue
		}
		lvl := int16(1)
		if sk, ok := f.skills[logic.ClientID]; ok && sk != nil && sk.Level > 0 {
			lvl = sk.Level
		}
		ab := buildActiveBuffFromSkill(logic, f.toggleSkill, lvl)
		if isTeamWideToggleLogic(logic) {
			for _, target := range sb.fighters {
				if !sb.isActiveFighter(target) || target.camp != f.camp {
					continue
				}
				if target.hp > 0 {
					introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(target.unitID, f.unitID, &target.hp, target.maxHP, &target.buffs, &ab, false)...)
				}
				if target.pet != nil && target.pet.HP > 0 {
					introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(target.pet.ID, f.unitID, &target.pet.HP, target.pet.MaxHP, &target.pet.Buffs, &ab, false)...)
				}
			}
		} else {
			introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(f.unitID, f.unitID, &f.hp, f.maxHP, &f.buffs, &ab, false)...)
		}
	}
	for _, f := range sb.fighters {
		if sb.isActiveFighter(f) {
			introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(f.unitID, f.hp, &f.mp, f.maxMP, f.buffs, f.baseStats.EquipEffects)...)
			if f.pet != nil && f.pet.HP > 0 {
				introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(f.pet.ID, f.pet.HP, &f.pet.MP, f.pet.MaxMP, f.pet.Buffs, battleEquipEffects{})...)
			}
		}
	}
	if len(introEffects) > 0 {
		immPkt := newBattleImmediateEffectsPacket(introEffects...)
		sb.emitAllActiveLocked(&out, immPkt)
	}

	for _, viewer := range sb.fighters {
		if sb.isActiveFighter(viewer) {
			for _, availPkt := range buildBattleSkillAvailabilityPackets(&viewer.skillAvail, battleSkillAvailContext{
				Player:            viewer.player,
				HP:                viewer.hp,
				MaxHP:             effectiveBattleMaxHP(viewer.maxHP, viewer.buffs),
				MP:                viewer.mp,
				SP:                viewer.sp,
				Cooldowns:         viewer.cooldowns,
				FabaoUsedCounts:   viewer.fabaoCastCounts,
				OwnPet:            viewer.pet,
				HasLivingEnemyPet: sb.hasLivingEnemyPetLocked(viewer.camp),
			}) {
				out = append(out, battleOutboundPacket{dst: viewer.session, pkt: availPkt})
			}
			out = append(out, battleOutboundPacket{dst: viewer.session, pkt: newBattleEnterTurnPacket(viewer.unitID, sb.round)})
		}
	}
	sb.scheduleManualTurnTimeoutLocked(sb.round)
	sb.mu.Unlock()

	flushBattleOutboundPackets(out)
}

func (sb *SparBattle) takeEffectKeyLocked() int16 {
	return nextBattleEffectKey(&sb.nextEffectKey)
}

func (sb *SparBattle) isActiveFighter(f *sparFighter) bool {
	return f != nil && !f.fled && !f.disconnected && f.session != nil
}

func (sb *SparBattle) canActFighter(f *sparFighter) bool {
	return sb.isActiveFighter(f) && f.hp > 0
}

func (sb *SparBattle) canActPet(f *sparFighter) bool {
	return sb.isActiveFighter(f) && f.pet != nil && f.pet.HP > 0
}

func (sb *SparBattle) hasLivingEnemyPetLocked(myCamp int16) bool {
	for _, opp := range sb.fighters {
		if opp != nil && opp.camp != myCamp && sb.canActPet(opp) {
			return true
		}
	}
	return false
}

func (sb *SparBattle) hasBattlePetForSession(s Session) bool {
	if sb == nil || s == nil {
		return false
	}
	sb.mu.Lock()
	defer sb.mu.Unlock()
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		return false
	}
	return sb.isActiveFighter(sb.fighters[idx]) && sb.fighters[idx].pet != nil
}

func (sb *SparBattle) hasLivingPetForSession(s Session) bool {
	if sb == nil || s == nil {
		return false
	}
	sb.mu.Lock()
	defer sb.mu.Unlock()
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		return false
	}
	return sb.canActPet(sb.fighters[idx])
}

func (sb *SparBattle) isPetCharmedForSession(s Session) bool {
	if sb == nil || s == nil {
		return false
	}
	sb.mu.Lock()
	defer sb.mu.Unlock()
	idx := sb.fighterIndexLocked(s)
	if idx < 0 || !sb.canActPet(sb.fighters[idx]) {
		return false
	}
	return isCharmedActionActive(sb.fighters[idx].pet.Buffs)
}

func oppositeSparCamp(camp int16) int16 {
	if camp == 1 {
		return 2
	}
	return 1
}

func (sb *SparBattle) fighterIndexLocked(s Session) int {
	for i, f := range sb.fighters {
		if f != nil && f.session == s {
			return i
		}
	}
	return -1
}

func (sb *SparBattle) findFighterByUnitIDLocked(unitID int32) *sparFighter {
	for _, f := range sb.fighters {
		if f != nil && f.unitID == unitID {
			return f
		}
	}
	return nil
}

func (sb *SparBattle) campLeaderLocked(camp int16) *sparFighter {
	var fallback *sparFighter
	for _, f := range sb.fighters {
		if f != nil && f.camp == camp {
			if fallback == nil {
				fallback = f
			}
			if !f.fled && !f.disconnected {
				return f
			}
		}
	}
	return fallback
}

func (sb *SparBattle) findPetByUnitIDLocked(unitID int32) (*sparFighter, *battlePetCombatant) {
	if unitID <= 0 {
		return nil, nil
	}
	for _, f := range sb.fighters {
		if f != nil && f.pet != nil && f.pet.ID == unitID {
			return f, f.pet
		}
	}
	return nil, nil
}

func (sb *SparBattle) firstLivingEnemyPetLocked(myCamp int16) (*sparFighter, *battlePetCombatant) {
	for _, f := range sb.fighters {
		if f != nil && f.camp != myCamp && sb.canActPet(f) {
			return f, f.pet
		}
	}
	return nil, nil
}

func (sb *SparBattle) campAliveCountLocked(camp int16) int {
	count := 0
	for _, f := range sb.fighters {
		if f == nil || f.camp != camp {
			continue
		}
		if sb.canActFighter(f) {
			count++
		}
		if sb.canActPet(f) {
			count++
		}
	}
	return count
}

func (sb *SparBattle) firstLivingEnemyLocked(myCamp int16) *sparFighter {
	for _, f := range sb.fighters {
		if f != nil && f.camp != myCamp && sb.canActFighter(f) {
			return f
		}
	}
	return nil
}

func (sb *SparBattle) firstLivingAllyOrSelfLocked(actor *sparFighter, targetID int32) *sparFighter {
	for _, f := range sb.fighters {
		if f != nil && f.camp == actor.camp && sb.canActFighter(f) && f.unitID == targetID {
			return f
		}
	}
	return actor
}

// pickSparPetAutoReviveTargetLocked 宠物自动复活优先拉起倒地主人，其次其他倒地队友与宠物，全员存活时治疗主人
func (sb *SparBattle) pickSparPetAutoReviveTargetLocked(owner *sparFighter) int32 {
	if owner == nil {
		return 0
	}
	if sb.isActiveFighter(owner) && owner.hp <= 0 {
		return owner.unitID
	}
	for _, f := range sb.fighters {
		if f != nil && f.camp == owner.camp && sb.isActiveFighter(f) && f.unitID != owner.unitID && f.hp <= 0 {
			return f.unitID
		}
	}
	for _, f := range sb.fighters {
		if f != nil && f.camp == owner.camp && sb.isActiveFighter(f) && f.pet != nil && f.pet.HP <= 0 {
			return f.pet.ID
		}
	}
	return owner.unitID
}

// pickSparPlayerAutoReviveTargetLocked 角色自动复活优先拉起倒地队友，其次倒地宠物，全员存活时治疗自身
func (sb *SparBattle) pickSparPlayerAutoReviveTargetLocked(actor *sparFighter) (*sparFighter, *battlePetCombatant) {
	if actor == nil {
		return nil, nil
	}
	for _, f := range sb.fighters {
		if f != nil && f.camp == actor.camp && sb.isActiveFighter(f) && f.hp <= 0 {
			return f, nil
		}
	}
	if actor.pet != nil && actor.pet.HP <= 0 {
		return nil, actor.pet
	}
	for _, f := range sb.fighters {
		if f != nil && f.camp == actor.camp && sb.isActiveFighter(f) && f.pet != nil && f.pet.HP <= 0 {
			return nil, f.pet
		}
	}
	return actor, nil
}

// resolveAllyReviveTargetLocked 查找复活技能目标，优先匹配指定的同阵营角色或宠物（无论存活或倒地），未命中时优先选取倒地友方
func (sb *SparBattle) resolveAllyReviveTargetLocked(actor *sparFighter, requestedID int32) (*sparFighter, *battlePetCombatant) {
	if requestedID > 0 {
		if tf := sb.findFighterByUnitIDLocked(requestedID); tf != nil && tf.camp == actor.camp && sb.isActiveFighter(tf) {
			return tf, nil
		}
		if owner, pet := sb.findPetByUnitIDLocked(requestedID); owner != nil && owner.camp == actor.camp && sb.isActiveFighter(owner) && pet != nil {
			return nil, pet
		}
	}
	for _, f := range sb.fighters {
		if f != nil && f.camp == actor.camp && sb.isActiveFighter(f) && f.hp <= 0 {
			return f, nil
		}
	}
	for _, f := range sb.fighters {
		if f != nil && f.camp == actor.camp && sb.isActiveFighter(f) && f.pet != nil && f.pet.HP <= 0 {
			return nil, f.pet
		}
	}
	return actor, nil
}

func (sb *SparBattle) isBattlePetUnitForSession(s Session, actorID int32) bool {
	if sb == nil || s == nil || actorID <= 0 {
		return false
	}
	sb.mu.Lock()
	defer sb.mu.Unlock()
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		return false
	}
	f := sb.fighters[idx]
	return sb.isActiveFighter(f) && f.pet != nil && f.pet.ID == actorID
}

func (sb *SparBattle) allLivingReadyLocked() bool {
	for _, f := range sb.fighters {
		if !sb.isActiveFighter(f) {
			continue
		}
		if f.hp > 0 && f.pendingCmd == nil {
			return false
		}
		if f.pet != nil && f.pet.HP > 0 && f.pendingPetCmd == nil {
			return false
		}
	}
	return true
}

func (sb *SparBattle) allActiveAckedLocked() bool {
	for _, f := range sb.fighters {
		if sb.isActiveFighter(f) && !f.session.IsClosed() && !f.ackReceived {
			return false
		}
	}
	return true
}

func (sb *SparBattle) stopAllAutoTimersLocked() {
	sb.manualTurnCtrl.stopLocked()
	for _, f := range sb.fighters {
		f.stopAutoTimer()
	}
}

func (sb *SparBattle) emitAllActiveLocked(out *[]battleOutboundPacket, pkt *protocol.Packet) {
	if pkt == nil {
		return
	}
	for _, viewer := range sb.fighters {
		if sb.isActiveFighter(viewer) && !viewer.session.IsClosed() {
			*out = append(*out, battleOutboundPacket{dst: viewer.session, pkt: pkt})
		}
	}
	appendSpectatorPacket(out, sb.spectators, pkt)
}

// ApplyToggleSkill 切磋中开启常驻开关技并同步给双方客户端
func (sb *SparBattle) ApplyToggleSkill(s Session, skillName string, logic *config.SkillLogic, lvl int16) {
	if sb == nil || s == nil || logic == nil || logic.Buff == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished {
		sb.mu.Unlock()
		return
	}
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		sb.mu.Unlock()
		return
	}
	f := sb.fighters[idx]
	f.toggleSkill = skillName
	ab := buildActiveBuffFromSkill(logic, skillName, lvl)
	var introEffects []BattleEffect
	for _, target := range sb.fighters {
		if !sb.isActiveFighter(target) || target.camp != f.camp {
			continue
		}
		introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(target.unitID, f.unitID, &target.hp, target.maxHP, &target.buffs, nil, false)...)
		if target.pet != nil {
			introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(target.pet.ID, f.unitID, &target.pet.HP, target.pet.MaxHP, &target.pet.Buffs, nil, false)...)
		}
	}
	if isTeamWideToggleLogic(logic) {
		for _, target := range sb.fighters {
			if !sb.isActiveFighter(target) || target.camp != f.camp {
				continue
			}
			if target.hp > 0 {
				introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(target.unitID, f.unitID, &target.hp, target.maxHP, &target.buffs, &ab, false)...)
				introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(target.unitID, target.hp, &target.mp, target.maxMP, []ActiveBuff{ab}, target.baseStats.EquipEffects)...)
			}
			if target.pet != nil && target.pet.HP > 0 {
				introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(target.pet.ID, f.unitID, &target.pet.HP, target.pet.MaxHP, &target.pet.Buffs, &ab, false)...)
				introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(target.pet.ID, target.pet.HP, &target.pet.MP, target.pet.MaxMP, []ActiveBuff{ab}, battleEquipEffects{})...)
			}
		}
	} else {
		introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(f.unitID, f.unitID, &f.hp, f.maxHP, &f.buffs, &ab, false)...)
		introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(f.unitID, f.hp, &f.mp, f.maxMP, []ActiveBuff{ab}, f.baseStats.EquipEffects)...)
	}
	var out []battleOutboundPacket
	if len(introEffects) > 0 {
		immPkt := newBattleImmediateEffectsPacket(introEffects...)
		sb.emitAllActiveLocked(&out, immPkt)
	}
	sb.mu.Unlock()

	flushBattleOutboundPackets(out)
}

// ClearToggleSkill 切磋中关闭常驻开关技并同步清除旧状态图标
func (sb *SparBattle) ClearToggleSkill(s Session) {
	if sb == nil || s == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished {
		sb.mu.Unlock()
		return
	}
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		sb.mu.Unlock()
		return
	}
	f := sb.fighters[idx]
	f.toggleSkill = ""
	var clearEffects []BattleEffect
	for _, target := range sb.fighters {
		if !sb.isActiveFighter(target) || target.camp != f.camp {
			continue
		}
		clearEffects = append(clearEffects, applyOrClearToggleBuffWithMaxHP(target.unitID, f.unitID, &target.hp, target.maxHP, &target.buffs, nil, false)...)
		if target.pet != nil {
			clearEffects = append(clearEffects, applyOrClearToggleBuffWithMaxHP(target.pet.ID, f.unitID, &target.pet.HP, target.pet.MaxHP, &target.pet.Buffs, nil, false)...)
		}
	}
	var out []battleOutboundPacket
	if len(clearEffects) > 0 {
		sb.emitAllActiveLocked(&out, newBattleImmediateEffectsPacket(clearEffects...))
	}
	sb.mu.Unlock()
	flushBattleOutboundPackets(out)
}

func (sb *SparBattle) queueRawSyncActionLocked(out *[]battleOutboundPacket, attackerID int32, effects ...BattleEffect) {
	if attackerID <= 0 || len(effects) == 0 {
		return
	}
	effectKey := sb.takeEffectKeyLocked()
	effPkt := newBattleEffectsPacket(effectKey, effects...)
	actPkt := newBattleActionPacket(sb.round, attackerID, 0, battleActionClientInstant, 0, 0, effectKey, "")
	for _, viewer := range sb.fighters {
		if !sb.isActiveFighter(viewer) || viewer.session.IsClosed() {
			continue
		}
		*out = append(*out, battleOutboundPacket{dst: viewer.session, pkt: effPkt})
		*out = append(*out, battleOutboundPacket{dst: viewer.session, pkt: actPkt})
	}
	appendSpectatorPacket(out, sb.spectators, effPkt)
	appendSpectatorPacket(out, sb.spectators, actPkt)
}

func (sb *SparBattle) queueActionWithEffectsLocked(
	out *[]battleOutboundPacket,
	attackerID int32,
	actionType int32,
	attackerEffect int32,
	targetID int32,
	targetEffect int32,
	actionName string,
	effects ...BattleEffect,
) {
	sb.queueActionWithHitsAndEffectsLocked(
		out,
		attackerID,
		actionType,
		1,
		attackerEffect,
		targetID,
		targetEffect,
		actionName,
		effects...,
	)
}

func (sb *SparBattle) queueActionWithHitsAndEffectsLocked(
	out *[]battleOutboundPacket,
	attackerID int32,
	actionType int32,
	hitCount int32,
	attackerEffect int32,
	targetID int32,
	targetEffect int32,
	actionName string,
	effects ...BattleEffect,
) {
	actionType, actionName = normalizeBattleActionMeta(actionType, targetEffect, actionName)
	targetID = resolveBattleActionTargetID(actionType, targetID, effects)
	sb.roundActionCount++
	effectKey := sb.takeEffectKeyLocked()
	var effPkt *protocol.Packet
	if len(effects) > 0 {
		effPkt = newBattleEffectsPacket(effectKey, effects...)
	}
	actPkt := newBattleActionPacketWithHits(sb.round, attackerID, targetID, actionType, hitCount, attackerEffect, targetEffect, effectKey, actionName)
	for _, viewer := range sb.fighters {
		if !sb.isActiveFighter(viewer) || viewer.session.IsClosed() {
			continue
		}
		if effPkt != nil {
			*out = append(*out, battleOutboundPacket{dst: viewer.session, pkt: effPkt})
		}
		*out = append(*out, battleOutboundPacket{dst: viewer.session, pkt: actPkt})
	}
	if effPkt != nil {
		appendSpectatorPacket(out, sb.spectators, effPkt)
	}
	appendSpectatorPacket(out, sb.spectators, actPkt)
	sb.roundSync.recordAction(attackerID, actionType, targetEffect, false, effects)
}

func (sb *SparBattle) ReopenTurnForAutoCancel(s Session) {
	if sb == nil || s == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished {
		sb.mu.Unlock()
		return
	}
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		sb.mu.Unlock()
		return
	}
	f := sb.fighters[idx]
	if !sb.isActiveFighter(f) {
		sb.mu.Unlock()
		return
	}
	f.stopAutoTimer()
	f.autoBattle = false
	f.restoreClientAuto = false
	f.preserveRestoredPetAuto = false
	f.autoCmd = nil
	f.autoPetCmd = nil
	if sb.awaitingAck || sb.pendingEnd {
		sb.mu.Unlock()
		return
	}
	f.pendingCmd = nil
	f.pendingPetCmd = nil
	f.needTurnReopen = false
	pkt := newBattleEnterTurnPacket(f.unitID, sb.round)
	sb.scheduleManualTurnTimeoutLocked(sb.round)
	sb.mu.Unlock()
	_ = s.SendPacket(pkt)
}

func (sb *SparBattle) markFighterClientAutoRestoreOnDeathLocked(f *sparFighter) {
	if f == nil {
		return
	}
	f.stopAutoTimer()
	if f.autoBattle {
		f.restoreClientAuto = true
		f.preserveRestoredPetAuto = f.autoPetCmd != nil && f.autoPetCmd.Action == battleActionSkill && f.autoPetCmd.SkillID > 0
		return
	}
	f.restoreClientAuto = false
	f.preserveRestoredPetAuto = false
}

func (sb *SparBattle) scheduleManualTurnTimeoutLocked(expectedRound int32) {
	if sb == nil || sb.finished || sb.awaitingAck || sb.pendingEnd {
		return
	}
	sb.manualTurnCtrl.scheduleAfterLocked(true, getBattleManualTurnTimeout(), func() {
		sb.handleManualTurnTimeout(expectedRound)
	})
}

func (sb *SparBattle) handleManualTurnTimeout(expectedRound int32) {
	if sb == nil {
		return
	}
	type timeoutEntry struct {
		sess       Session
		needPlayer bool
		needPet    bool
		playerCmd  BattleCommand
		petCmd     BattleCommand
	}
	var entries []timeoutEntry

	sb.mu.Lock()
	if sb.finished || sb.awaitingAck || sb.pendingEnd || sb.round != expectedRound {
		sb.mu.Unlock()
		return
	}
	sb.manualTurnCtrl.stopLocked()
	for _, f := range sb.fighters {
		if !sb.isActiveFighter(f) || f.session.IsClosed() {
			continue
		}
		needPlayer := f.hp > 0 && f.pendingCmd == nil
		needPet := f.pet != nil && f.pet.HP > 0 && f.pendingPetCmd == nil
		if !needPlayer && !needPet {
			continue
		}
		opp := sb.firstLivingEnemyLocked(f.camp)
		var oppID int32
		var oppPos int16
		if opp != nil {
			oppID = opp.unitID
			oppPos = opp.position
		} else if _, oppPet := sb.firstLivingEnemyPetLocked(f.camp); oppPet != nil {
			oppID = oppPet.ID
			oppPos = oppPet.Position
		}
		f.stopAutoTimer()
		f.autoBattle = true
		entry := timeoutEntry{
			sess:       f.session,
			needPlayer: needPlayer,
			needPet:    needPet,
		}
		if needPlayer {
			if f.autoCmd != nil {
				entry.playerCmd = *f.autoCmd
			} else {
				entry.playerCmd = BattleCommand{
					Action:         battleActionNormal,
					ActorID:        f.unitID,
					ActorPosition:  1,
					TargetID:       oppID,
					TargetPosition: int32(oppPos),
					Confirmed:      1,
				}
			}
			entry.playerCmd.Side = int8(sb.round)
			entry.playerCmd.ActorID = f.unitID
			entry.playerCmd.ActorPosition = 1
			entry.playerCmd.Manual = false
			entry.playerCmd.Legacy = false
		}
		if needPet {
			if f.autoPetCmd != nil {
				entry.petCmd = *f.autoPetCmd
			} else {
				entry.petCmd = BattleCommand{
					Action:         battleActionNormal,
					ActorID:        f.pet.ID,
					ActorPosition:  2,
					TargetID:       oppID,
					TargetPosition: int32(oppPos),
					Confirmed:      1,
				}
			}
			entry.petCmd.Side = int8(sb.round)
			entry.petCmd.ActorID = f.pet.ID
			entry.petCmd.ActorPosition = 2
			entry.petCmd.Manual = false
			entry.petCmd.Legacy = false
		}
		entries = append(entries, entry)
	}
	sb.mu.Unlock()

	for _, ent := range entries {
		ent.sess.SessionLock()
		if ent.sess.IsClosed() || ent.sess.BattleState().Battle == nil || !ent.sess.BattleState().Battle.active || ent.sess.BattleState().Battle.spar != sb {
			ent.sess.SessionUnlock()
			continue
		}
		var playerSub, petSub *battleSubmittedCommand
		if ent.needPlayer {
			sb.env.applyConfiguredAutoSkillToCommand(ent.sess, &ent.playerCmd)
			playerSub = sb.env.buildBattleSubmittedCommandLocked(ent.sess, ent.playerCmd)
			playerSub.isAuto = true
			playerSub.fromServerTimer = true
		}
		if ent.needPet {
			petSub = sb.env.buildBattleSubmittedCommandWithIgnoreItemLocked(ent.sess, ent.petCmd, sb.isPetCharmedForSession(ent.sess))
			petSub.isAuto = true
			petSub.fromServerTimer = true
		}
		ent.sess.SessionUnlock()
		if playerSub != nil {
			sb.SubmitCommand(ent.sess, playerSub)
		}
		if petSub != nil {
			sb.SubmitPetCommand(ent.sess, petSub)
		}
	}
}

func (sb *SparBattle) scheduleFighterAutoTurnLocked(idx int, expectedRound int32) {
	if sb == nil || idx < 0 || idx >= len(sb.fighters) {
		return
	}
	f := sb.fighters[idx]
	if !sb.isActiveFighter(f) || !f.autoBattle || sb.finished || sb.awaitingAck || sb.pendingEnd {
		return
	}
	f.stopAutoTimer()
	delay := getAutoBattleTurnDelay()
	if f.restoreClientAuto {
		delay = getClientAutoRestoreDelay()
	}
	f.autoTimer = time.AfterFunc(delay, func() {
		sb.executeScheduledAutoTurn(idx, expectedRound)
	})
}

func (sb *SparBattle) executeScheduledAutoTurn(idx int, expectedRound int32) {
	if sb == nil || idx < 0 {
		return
	}
	sb.mu.Lock()
	if sb.finished || sb.awaitingAck || sb.pendingEnd || sb.round != expectedRound || idx >= len(sb.fighters) {
		sb.mu.Unlock()
		return
	}
	f := sb.fighters[idx]
	opp := sb.firstLivingEnemyLocked(f.camp)
	var oppID int32
	var oppPos int16
	if opp != nil {
		oppID = opp.unitID
		oppPos = opp.position
	} else if _, oppPet := sb.firstLivingEnemyPetLocked(f.camp); oppPet != nil {
		oppID = oppPet.ID
		oppPos = oppPet.Position
	}
	needPlayer := f.hp > 0 && f.pendingCmd == nil
	needPet := f.pet != nil && f.pet.HP > 0 && f.pendingPetCmd == nil
	if !sb.isActiveFighter(f) || (!needPlayer && !needPet) || oppID == 0 || !f.autoBattle {
		sb.mu.Unlock()
		return
	}
	f.stopAutoTimer()
	var autoCmd BattleCommand
	if needPlayer {
		if f.autoCmd != nil {
			autoCmd = *f.autoCmd
		} else {
			autoCmd = BattleCommand{
				Action:         battleActionNormal,
				ActorID:        f.unitID,
				ActorPosition:  1,
				TargetID:       oppID,
				TargetPosition: int32(oppPos),
				Confirmed:      1,
			}
		}
	}
	var autoPet BattleCommand
	if needPet {
		if f.autoPetCmd != nil {
			autoPet = *f.autoPetCmd
		} else {
			autoPet = BattleCommand{
				Action:         battleActionNormal,
				ActorID:        f.pet.ID,
				ActorPosition:  2,
				TargetID:       oppID,
				TargetPosition: int32(oppPos),
				Confirmed:      1,
			}
		}
	}
	sess := f.session
	sb.mu.Unlock()

	if sess == nil || sess.IsClosed() {
		return
	}
	sess.SessionLock()
	if sess.IsClosed() || sess.BattleState().Battle == nil || !sess.BattleState().Battle.active || sess.BattleState().Battle.spar != sb {
		sess.SessionUnlock()
		return
	}
	var sub *battleSubmittedCommand
	if needPlayer {
		autoCmd.Side = int8(expectedRound)
		autoCmd.ActorID = sess.BattleState().Battle.playerUnitID
		if autoCmd.TargetID == 0 || autoCmd.TargetID == autoCmd.ActorID {
			autoCmd.TargetID = oppID
			autoCmd.TargetPosition = int32(oppPos)
		}
		autoCmd.Manual = false
		autoCmd.Legacy = false
		sb.env.applyConfiguredAutoSkillToCommand(sess, &autoCmd)
		autoCopy := autoCmd
		sess.BattleState().Battle.autoBattle = true
		sess.BattleState().Battle.autoPlayerCmd = &autoCopy
		sub = sb.env.buildBattleSubmittedCommandLocked(sess, autoCmd)
		sub.isAuto = true
		sub.fromServerTimer = true
	}
	var petSub *battleSubmittedCommand
	if needPet {
		autoPet.Side = int8(expectedRound)
		autoPet.ActorPosition = 2
		if autoPet.TargetID == 0 {
			autoPet.TargetID = oppID
			autoPet.TargetPosition = int32(oppPos)
		}
		autoPet.Manual = false
		autoPet.Legacy = false
		petCopy := autoPet
		sess.BattleState().Battle.autoBattle = true
		sess.BattleState().Battle.autoPetCmd = &petCopy
		petSub = sb.env.buildBattleSubmittedCommandWithIgnoreItemLocked(sess, autoPet, sb.isPetCharmedForSession(sess))
		petSub.isAuto = true
		petSub.fromServerTimer = true
	}
	sess.SessionUnlock()

	if sub != nil {
		sb.SubmitCommand(sess, sub)
	}
	if petSub != nil {
		sb.SubmitPetCommand(sess, petSub)
	}
}

func (sb *SparBattle) releaseSingleSparFighter(f *sparFighter, notice string) {
	if f == nil || f.session == nil {
		return
	}
	sess := f.session
	sess.SessionLock()
	if f.player != nil {
		f.player.HP = clampPositiveInt32(f.savedHP, 1, f.player.TotalStats.MaxHP)
		f.player.MP = clampNonNegativeInt32(f.savedMP, f.player.TotalStats.MaxMP)
		f.player.SP = clampInt16(int32(f.savedSP), 0, int32(resolvePlayerMaxSP(f.player)))
		f.player.State = player.StateNone
		if f.pet != nil {
			f.player.RestoreActivePetAfterBattle(0, true)
		}
	}
	sess.BattleState().Battle = nil
	sess.SetSuppressNextBattleMapReload(true)
	alive := !sess.IsClosed()
	sess.SessionUnlock()
	sb.env.broadcastCombatFlag(f.unitID, false)

	if !alive {
		return
	}
	_ = sess.SendPacket(newBattleFinishPacket(f.unitID))
	var petModelID int32
	if f.pet != nil {
		petModelID = f.pet.ModelID
	}
	for _, resetPkt := range buildBattleSkillAvailabilityResetPackets(&f.skillAvail, f.player, petModelID) {
		_ = sess.SendPacket(resetPkt)
	}
	sess.SessionLock()
	sess.SyncVitals()
	sess.SyncWealth()
	if notice != "" {
		sess.SendSystemNotice(notice)
		sess.SendFloatingNotice(notice)
	}
	sess.SessionUnlock()
	if f.pet != nil {
		sess.SyncActivePetVitals()
	}
}

// SubmitCommand 提交切磋回合指令，全员就绪后结算整回合
func (sb *SparBattle) SubmitCommand(s Session, sub *battleSubmittedCommand) {
	if sb == nil || s == nil || sub == nil {
		return
	}

	sb.mu.Lock()
	if sb.finished {
		sb.mu.Unlock()
		return
	}
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		sb.mu.Unlock()
		return
	}
	actor := sb.fighters[idx]
	if !sb.isActiveFighter(actor) {
		sb.mu.Unlock()
		return
	}
	actor.stopAutoTimer()

	if isBattleFleeAction(sub.cmd.Action) {
		if !rollBattleFleeSuccess(actor.player) {
			if sb.pendingEnd || sb.awaitingAck {
				var noticeOut []battleOutboundPacket
				if actor.session != nil {
					noticeOut = append(noticeOut, battleOutboundPacket{
						dst: actor.session,
						pkt: newSystemNoticePacket("逃跑失败！"),
					})
				}
				sb.mu.Unlock()
				flushBattleOutboundPackets(noticeOut)
				return
			}
			var readyOut []battleOutboundPacket
			if actor.hp <= 0 && actor.session != nil {
				readyOut = append(readyOut, battleOutboundPacket{
					dst: actor.session,
					pkt: newSystemNoticePacket("逃跑失败！"),
				})
			}
			actor.needTurnReopen = false
			actor.autoBattle = false
			actor.restoreClientAuto = false
			actor.preserveRestoredPetAuto = false
			actor.autoCmd = nil
			actor.autoPetCmd = nil
			if actor.pendingCmd != nil {
				sb.mu.Unlock()
				flushBattleOutboundPackets(readyOut)
				return
			}
			fleeSub := &battleSubmittedCommand{
				cmd: BattleCommand{
					Action:        battleActionClientFlee,
					Side:          int8(sb.round),
					ActorID:       actor.unitID,
					ActorPosition: 1,
					Confirmed:     1,
					Manual:        true,
				},
			}
			actor.pendingCmd = fleeSub

			sb.emitAllActiveLocked(&readyOut, newBattleReadyPacket(actor.unitID))
			if actor.hp > 0 && sb.canActPet(actor) && actor.pendingPetCmd == nil {
				petSub := &battleSubmittedCommand{
					cmd: BattleCommand{
						Action:        battleActionNormal,
						Side:          int8(sb.round),
						ActorID:       actor.pet.ID,
						ActorPosition: 2,
						Confirmed:     1,
					},
				}
				sb.normalizePetCommandLocked(actor, petSub)
				actor.pendingPetCmd = petSub
				sb.emitAllActiveLocked(&readyOut, newBattleReadyPacket(actor.pet.ID))
			}

			if !sb.allLivingReadyLocked() {
				sb.mu.Unlock()
				flushBattleOutboundPackets(readyOut)
				return
			}
			roundOut := sb.completeRoundLocked()
			out := make([]battleOutboundPacket, 0, len(readyOut)+len(roundOut))
			out = append(out, readyOut...)
			out = append(out, roundOut...)
			toggleSyncs := sb.drainPendingToggleSyncsLocked()
			sb.mu.Unlock()
			flushBattleOutboundPackets(out)
			flushPendingToggleSyncs(toggleSyncs)
			return
		}

		actor.fled = true
		actor.autoBattle = false
		actor.restoreClientAuto = false
		actor.preserveRestoredPetAuto = false
		actor.autoCmd = nil
		actor.autoPetCmd = nil
		actor.pendingCmd = nil
		actor.pendingPetCmd = nil

		if sb.campAliveCountLocked(actor.camp) == 0 {
			sb.stopAckTimerLocked()
			sb.stopAllAutoTimersLocked()
			sb.finished = true
			winnerCamp := oppositeSparCamp(actor.camp)
			sb.winnerCamp = winnerCamp
			sb.fledUnitID = actor.unitID
			sb.fledName = actor.name
			sb.mu.Unlock()
			sb.finishWithOutcome(winnerCamp, actor.unitID, actor.name, "")
			return
		}

		actor.restored = true
		var out []battleOutboundPacket
		var finishNow bool
		var endWinnerCamp int16
		var endFledID int32
		var endFledName string
		appendSpectatorPacket(&out, sb.spectators, newBattleUnitFledPacket(actor.unitID))
		if actor.pet != nil {
			appendSpectatorPacket(&out, sb.spectators, newBattleUnitFledPacket(actor.pet.ID))
		}

		if sb.awaitingAck && sb.allActiveAckedLocked() {
			sb.stopAckTimerLocked()
			if sb.pendingEnd {
				sb.stopAllAutoTimersLocked()
				sb.finished = true
				finishNow = true
				endWinnerCamp = sb.winnerCamp
				endFledID = sb.fledUnitID
				endFledName = sb.fledName
			} else {
				out = append(out, sb.advanceNextRoundLocked()...)
			}
		} else if !sb.awaitingAck && !sb.pendingEnd && sb.allLivingReadyLocked() {
			out = append(out, sb.completeRoundLocked()...)
		}
		toggleSyncs := sb.drainPendingToggleSyncsLocked()
		sb.mu.Unlock()

		sb.releaseSingleSparFighter(actor, "你已主动撤离切磋，状态已恢复。")
		if finishNow {
			sb.finishWithOutcome(endWinnerCamp, endFledID, endFledName, "")
			return
		}
		flushBattleOutboundPackets(out)
		flushPendingToggleSyncs(toggleSyncs)
		return
	}

	if sb.pendingEnd {
		sb.mu.Unlock()
		return
	}

	sb.normalizeFighterCommandLocked(actor, sub)

	if sb.awaitingAck {
		// 动画播放期间在自动设定窗口修改配置时保留新指令到下一回合生效
		var out []battleOutboundPacket
		if sub.isAuto {
			if !sub.fromServerTimer && actor.restoreClientAuto && actor.session != nil && !actor.session.IsClosed() {
				actor.restoreClientAuto = false
				out = append(out, battleOutboundPacket{dst: actor.session, pkt: newBattleShowAutoBoxPacket()})
			}
			if actor.hp > 0 {
				actor.autoBattle = true
				cmdCopy := sub.cmd
				actor.autoCmd = &cmdCopy
			}
		}
		sb.mu.Unlock()
		flushBattleOutboundPackets(out)
		return
	}

	var readyOut []battleOutboundPacket
	if sub.isAuto && !sub.fromServerTimer && actor.restoreClientAuto && actor.session != nil && !actor.session.IsClosed() {
		actor.restoreClientAuto = false
		readyOut = append(readyOut, battleOutboundPacket{dst: actor.session, pkt: newBattleShowAutoBoxPacket()})
	}

	if actor.hp <= 0 {
		if sub.isAuto {
			actor.autoBattle = true
			cmdCopy := sub.cmd
			actor.autoCmd = &cmdCopy
		} else if sub.cmd.Manual {
			actor.stopAutoTimer()
			actor.autoBattle = false
			actor.restoreClientAuto = false
			actor.preserveRestoredPetAuto = false
			actor.autoCmd = nil
			actor.autoPetCmd = nil
		}
		sb.mu.Unlock()
		flushBattleOutboundPackets(readyOut)
		return
	}

	actor.needTurnReopen = false
	if actor.pendingCmd != nil {
		if sub.isAuto {
			actor.autoBattle = true
			cmdCopy := sub.cmd
			actor.autoCmd = &cmdCopy
			actor.pendingCmd = sub
			if sb.allLivingReadyLocked() {
				roundOut := sb.completeRoundLocked()
				out := make([]battleOutboundPacket, 0, len(readyOut)+len(roundOut))
				out = append(out, readyOut...)
				out = append(out, roundOut...)
				toggleSyncs := sb.drainPendingToggleSyncsLocked()
				sb.mu.Unlock()
				flushBattleOutboundPackets(out)
				flushPendingToggleSyncs(toggleSyncs)
				return
			}
		}
		sb.mu.Unlock()
		flushBattleOutboundPackets(readyOut)
		return
	}

	if sub.isAuto {
		actor.autoBattle = true
		cmdCopy := sub.cmd
		actor.autoCmd = &cmdCopy
	} else if sub.cmd.Manual {
		actor.stopAutoTimer()
		actor.autoBattle = false
		actor.restoreClientAuto = false
		actor.preserveRestoredPetAuto = false
		actor.autoCmd = nil
		actor.autoPetCmd = nil
	}
	actor.pendingCmd = sub

	sb.emitAllActiveLocked(&readyOut, newBattleReadyPacket(actor.unitID))

	if !sb.allLivingReadyLocked() {
		sb.mu.Unlock()
		flushBattleOutboundPackets(readyOut)
		return
	}

	roundOut := sb.completeRoundLocked()
	out := make([]battleOutboundPacket, 0, len(readyOut)+len(roundOut))
	out = append(out, readyOut...)
	out = append(out, roundOut...)
	toggleSyncs := sb.drainPendingToggleSyncsLocked()
	sb.mu.Unlock()

	flushBattleOutboundPackets(out)
	flushPendingToggleSyncs(toggleSyncs)
}

func (sb *SparBattle) normalizeFighterCommandLocked(actor *sparFighter, sub *battleSubmittedCommand) {
	if actor == nil || sub == nil {
		return
	}
	sub.cmd.ActorID = actor.unitID
	sub.cmd.ActorPosition = 1
	if sub.cmd.Action == battleActionSkill && sub.logic != nil &&
		!sub.logic.ShouldFallbackToNormalAttack() &&
		(sub.logic.Scope == config.SkillScopeSelf || sub.logic.Scope == config.SkillScopeAlly) {
		if sub.logic.TargetOwnPet {
			if actor.pet != nil && actor.pet.HP > 0 {
				sub.cmd.TargetID = actor.pet.ID
				return
			}
		} else if sub.logic.Scope == config.SkillScopeSelf {
			sub.cmd.TargetID = actor.unitID
			return
		} else if sub.logic.IsRevive {
			var rt *sparFighter
			var rp *battlePetCombatant
			if sub.isAuto || !sub.cmd.Manual {
				rt, rp = sb.pickSparPlayerAutoReviveTargetLocked(actor)
			} else {
				rt, rp = sb.resolveAllyReviveTargetLocked(actor, sub.cmd.TargetID)
			}
			if rt != nil {
				sub.cmd.TargetID = rt.unitID
			} else if rp != nil {
				sub.cmd.TargetID = rp.ID
			}
			return
		} else {
			if sub.logic.IsDispel && sub.cmd.TargetID > 0 {
				if pOwner, tPet := sb.findPetByUnitIDLocked(sub.cmd.TargetID); pOwner != nil && pOwner.camp == actor.camp && tPet != nil && tPet.HP > 0 {
					sub.cmd.TargetID = tPet.ID
					return
				}
			}
			ally := sb.firstLivingAllyOrSelfLocked(actor, sub.cmd.TargetID)
			sub.cmd.TargetID = ally.unitID
			return
		}
	}
	if sub.cmd.Action == battleActionSkill && sub.logic != nil &&
		!sub.logic.ShouldFallbackToNormalAttack() &&
		sub.logic.TargetEnemyPet {
		if sub.cmd.TargetID == 0 {
			if _, oppPet := sb.firstLivingEnemyPetLocked(actor.camp); oppPet != nil {
				sub.cmd.TargetID = oppPet.ID
			}
		}
		return
	}
	if sub.cmd.Action == battleActionNormal || sub.cmd.Action == battleActionSkill {
		t := sb.findFighterByUnitIDLocked(sub.cmd.TargetID)
		pOwner, tPet := sb.findPetByUnitIDLocked(sub.cmd.TargetID)
		validEnemyFighter := t != nil && t.camp != actor.camp && sb.canActFighter(t)
		validEnemyPet := pOwner != nil && pOwner.camp != actor.camp && tPet != nil && sb.canActPet(pOwner)
		if !validEnemyFighter && !validEnemyPet {
			if opp := sb.firstLivingEnemyLocked(actor.camp); opp != nil {
				sub.cmd.TargetID = opp.unitID
			} else if _, oppPet := sb.firstLivingEnemyPetLocked(actor.camp); oppPet != nil {
				sub.cmd.TargetID = oppPet.ID
			}
		}
	}
}

func (sb *SparBattle) normalizePetCommandLocked(actor *sparFighter, sub *battleSubmittedCommand) {
	if actor == nil || actor.pet == nil || sub == nil {
		return
	}
	sub.cmd.ActorID = actor.pet.ID
	sub.cmd.ActorPosition = 2
	if sub.cmd.Action == battleActionNormal || sub.cmd.Action == battleActionSkill || sub.cmd.Action == 0 {
		if shouldSkipPetEnemyTargetRewrite(sub.cmd) {
			logic := config.GetPetSkillLogicByID(sub.cmd.SkillID)
			tf := sb.findFighterByUnitIDLocked(sub.cmd.TargetID)
			pOwner, tPet := sb.findPetByUnitIDLocked(sub.cmd.TargetID)
			validAllyFighter := tf != nil && tf.camp == actor.camp && sb.isActiveFighter(tf) && (logic.IsRevive || tf.hp > 0)
			validAllyPet := pOwner != nil && pOwner.camp == actor.camp && sb.isActiveFighter(pOwner) && tPet != nil && (logic.IsRevive || tPet.HP > 0)
			if logic.IsRevive && (sub.isAuto || !sub.cmd.Manual || (!validAllyFighter && !validAllyPet)) {
				sub.cmd.TargetID = sb.pickSparPetAutoReviveTargetLocked(actor)
			} else if !validAllyFighter && !validAllyPet {
				if actor.hp > 0 {
					sub.cmd.TargetID = actor.unitID
				} else {
					sub.cmd.TargetID = actor.pet.ID
				}
			}
			return
		}
		t := sb.findFighterByUnitIDLocked(sub.cmd.TargetID)
		pOwner, tPet := sb.findPetByUnitIDLocked(sub.cmd.TargetID)
		validEnemyFighter := t != nil && t.camp != actor.camp && sb.canActFighter(t)
		validEnemyPet := pOwner != nil && pOwner.camp != actor.camp && tPet != nil && sb.canActPet(pOwner)
		if !validEnemyFighter && !validEnemyPet {
			if opp := sb.firstLivingEnemyLocked(actor.camp); opp != nil {
				sub.cmd.TargetID = opp.unitID
			} else if _, oppPet := sb.firstLivingEnemyPetLocked(actor.camp); oppPet != nil {
				sub.cmd.TargetID = oppPet.ID
			}
		}
	}
}

// SubmitPetCommand 提交切磋中出战宠物的回合指令
func (sb *SparBattle) SubmitPetCommand(s Session, sub *battleSubmittedCommand) {
	if sb == nil || s == nil || sub == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished || sb.pendingEnd {
		sb.mu.Unlock()
		return
	}
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		sb.mu.Unlock()
		return
	}
	actor := sb.fighters[idx]
	if actor.pet == nil {
		sb.mu.Unlock()
		return
	}
	if sub.isAuto && !sub.fromServerTimer && actor.preserveRestoredPetAuto {
		actor.preserveRestoredPetAuto = false
		restorePetAutoCmdIfClientReset(&sub.cmd, actor.autoPetCmd)
	}
	sb.normalizePetCommandLocked(actor, sub)

	if sb.awaitingAck {
		var out []battleOutboundPacket
		if sub.isAuto {
			if !sub.fromServerTimer && actor.restoreClientAuto && actor.session != nil && !actor.session.IsClosed() {
				actor.restoreClientAuto = false
				out = append(out, battleOutboundPacket{dst: actor.session, pkt: newBattleShowAutoBoxPacket()})
			}
			if actor.hp > 0 {
				actor.autoBattle = true
				cmdCopy := sub.cmd
				actor.autoPetCmd = &cmdCopy
			}
		}
		sb.mu.Unlock()
		flushBattleOutboundPackets(out)
		return
	}
	var readyOut []battleOutboundPacket
	if sub.isAuto && !sub.fromServerTimer && actor.restoreClientAuto && actor.session != nil && !actor.session.IsClosed() {
		actor.restoreClientAuto = false
		readyOut = append(readyOut, battleOutboundPacket{dst: actor.session, pkt: newBattleShowAutoBoxPacket()})
	}
	actor.needTurnReopen = false
	if actor.pendingPetCmd != nil {
		if sub.isAuto {
			actor.autoBattle = true
			cmdCopy := sub.cmd
			actor.autoPetCmd = &cmdCopy
			actor.pendingPetCmd = sub
			if sb.allLivingReadyLocked() {
				roundOut := sb.completeRoundLocked()
				out := make([]battleOutboundPacket, 0, len(readyOut)+len(roundOut))
				out = append(out, readyOut...)
				out = append(out, roundOut...)
				toggleSyncs := sb.drainPendingToggleSyncsLocked()
				sb.mu.Unlock()
				flushBattleOutboundPackets(out)
				flushPendingToggleSyncs(toggleSyncs)
				return
			}
		}
		sb.mu.Unlock()
		flushBattleOutboundPackets(readyOut)
		return
	}
	if sub.isAuto {
		actor.autoBattle = true
		cmdCopy := sub.cmd
		actor.autoPetCmd = &cmdCopy
	} else if sub.cmd.Manual {
		actor.stopAutoTimer()
		actor.autoBattle = false
		actor.restoreClientAuto = false
		actor.preserveRestoredPetAuto = false
		actor.autoCmd = nil
		actor.autoPetCmd = nil
	}
	actor.pendingPetCmd = sub

	sb.emitAllActiveLocked(&readyOut, newBattleReadyPacket(actor.pet.ID))
	if !sb.allLivingReadyLocked() {
		sb.mu.Unlock()
		flushBattleOutboundPackets(readyOut)
		return
	}

	roundOut := sb.completeRoundLocked()
	out := make([]battleOutboundPacket, 0, len(readyOut)+len(roundOut))
	out = append(out, readyOut...)
	out = append(out, roundOut...)
	toggleSyncs := sb.drainPendingToggleSyncsLocked()
	sb.mu.Unlock()
	flushBattleOutboundPackets(out)
	flushPendingToggleSyncs(toggleSyncs)
}

func (f *sparFighter) toCombatStats(isMagical bool) config.BattleStats {
	snap := f.baseStats
	snap.HP = f.hp
	snap.MP = f.mp
	return buildConfigBattleStats(snap, f.buffs, isMagical)
}

func (f *sparFighter) effectiveSpeed() int32 {
	return effectiveBattleSpeed(int32(f.speed), f.buffs)
}

type sparActorEntry struct {
	fighterIdx int
	isPet      bool
	speed      int32
}

func (sb *SparBattle) resolveSparGuardTargetLocked(camp int16, selfUnitID, desiredTargetID, fallbackTargetID int32) int32 {
	checkCandidate := func(targetID int32) bool {
		if targetID <= 0 || targetID == selfUnitID {
			return false
		}
		if tf := sb.findFighterByUnitIDLocked(targetID); tf != nil && tf.camp == camp && sb.canActFighter(tf) {
			return true
		}
		if pOwner, pet := sb.findPetByUnitIDLocked(targetID); pOwner != nil && pOwner.camp == camp && pet != nil && sb.canActPet(pOwner) {
			return true
		}
		return false
	}
	if checkCandidate(desiredTargetID) {
		return desiredTargetID
	}
	if checkCandidate(fallbackTargetID) {
		return fallbackTargetID
	}
	for _, f := range sb.fighters {
		if f != nil && f.camp == camp && sb.canActFighter(f) && f.unitID != selfUnitID {
			return f.unitID
		}
		if f != nil && f.camp == camp && sb.canActPet(f) && f.pet.ID != selfUnitID {
			return f.pet.ID
		}
	}
	return 0
}

type sparGuardRef struct {
	unitID  int32
	hp      *int32
	fighter *sparFighter
	pet     *battlePetCombatant
}

func (sb *SparBattle) applySparFighterDamageLocked(target *sparFighter, dmg int32, applyLowHP, grantHitSP bool) []BattleEffect {
	if target == nil {
		return nil
	}
	prevHP := target.hp
	effects := applyBattleDamageToPlayer(dmg, playerDamageOptions{
		TargetID:     target.unitID,
		HP:           &target.hp,
		MaxHP:        target.maxHP,
		SP:           &target.sp,
		MaxSP:        target.maxSP,
		EquipEffects: target.baseStats.EquipEffects,
		GodBlessUsed: &target.godBlessUsed,
		ApplyLowHP:   applyLowHP,
		GrantHitSP:   grantHitSP,
	})
	if prevHP > 0 && target.hp <= 0 {
		target.diedThisRound = true
		effects = append(effects, clearNonPermanentBuffs(target.unitID, &target.buffs)...)
	} else if target.hp > 0 {
		effects = append(effects, wakeSleepingBuffs(target.unitID, &target.buffs)...)
	}
	return effects
}

func (sb *SparBattle) applySparGuardDamageLocked(guard sparGuardRef, guardDmg int32) []BattleEffect {
	if guard.fighter != nil {
		return sb.applySparFighterDamageLocked(guard.fighter, guardDmg, true, true)
	}
	if guard.pet != nil {
		return applyBattleDamageToPetWithBuffs(guard.pet, guardDmg)
	}
	if guard.hp == nil {
		return nil
	}
	return applyBattleDamageToPet(guard.unitID, guard.hp, guardDmg)
}

func (sb *SparBattle) findActiveGuardForTargetLocked(camp int16, targetID int32, hitIdx int, breakGuardAfterFirst bool) (sparGuardRef, bool) {
	return sb.findActiveGuardForTargetWithExclusionsLocked(camp, targetID, hitIdx, breakGuardAfterFirst, false, nil)
}

func (sb *SparBattle) currentRound() int32 {
	if sb == nil {
		return 0
	}
	sb.mu.Lock()
	r := sb.round
	sb.mu.Unlock()
	return r
}

func (sb *SparBattle) findActiveGuardForTargetWithExclusionsLocked(
	camp int16,
	targetID int32,
	hitIdx int,
	breakGuardAfterFirst bool,
	isGroupAttack bool,
	hitTargets map[int32]bool,
) (sparGuardRef, bool) {
	candidates := make([]battleGuardCandidate, 0, len(sb.fighters))
	for _, f := range sb.fighters {
		if f == nil || f.camp != camp || f.fled || f.disconnected {
			continue
		}
		candidates = append(candidates, battleGuardCandidate{
			unitID:        f.unitID,
			hp:            &f.hp,
			guardTargetID: &f.guardTargetID,
			buffs:         f.buffs,
			pet:           f.pet,
			ref:           f,
		})
	}
	gid, ghp, ownerRef, found := findActiveBattleGuard(candidates, targetID, hitIdx, breakGuardAfterFirst, isGroupAttack, hitTargets)
	if !found {
		return sparGuardRef{}, false
	}
	owner, _ := ownerRef.(*sparFighter)
	var guardPet *battlePetCombatant
	if owner == nil {
		for _, f := range sb.fighters {
			if f != nil && f.pet != nil && f.pet.ID == gid {
				guardPet = f.pet
				break
			}
		}
	}
	return sparGuardRef{unitID: gid, hp: ghp, fighter: owner, pet: guardPet}, true
}

func (sb *SparBattle) applySparConsumableLocked(
	out *[]battleOutboundPacket,
	camp int16,
	actorID int32,
	actorHealRate float64,
	defaultFighter *sparFighter,
	defaultHP *int32,
	defaultMaxHP int32,
	defaultMP *int32,
	defaultMaxMP int32,
	defaultBuffs *[]ActiveBuff,
	sub *battleSubmittedCommand,
) {
	if sub.itemHeal <= 0 && sub.itemMana <= 0 {
		sb.queueActionWithEffectsLocked(
			out,
			actorID,
			battleActionClientInstant,
			0,
			actorID,
			0,
			"空包",
			actionMarkerBattleEffect(actorID),
		)
		return
	}
	targetID := actorID
	targetHP := defaultHP
	targetMaxHP := defaultMaxHP
	targetMP := defaultMP
	targetMaxMP := defaultMaxMP
	targetBuffs := defaultBuffs
	targetFighter := defaultFighter
	var targetPet *battlePetCombatant

	desired := sub.cmd.TargetID
	resolved := false
	if desired > 0 {
		if tf := sb.findFighterByUnitIDLocked(desired); tf != nil && tf.camp == camp && sb.isActiveFighter(tf) {
			if sub.itemIsRevive || tf.hp > 0 {
				targetID = tf.unitID
				targetHP = &tf.hp
				targetMaxHP = tf.maxHP
				targetMP = &tf.mp
				targetMaxMP = tf.maxMP
				targetBuffs = &tf.buffs
				targetFighter = tf
				resolved = true
			}
		} else if pOwner, pet := sb.findPetByUnitIDLocked(desired); pOwner != nil && pOwner.camp == camp && sb.isActiveFighter(pOwner) && pet != nil {
			if sub.itemIsRevive || pet.HP > 0 {
				targetID = pet.ID
				targetHP = &pet.HP
				targetMaxHP = pet.MaxHP
				targetMP = &pet.MP
				targetMaxMP = pet.MaxMP
				targetBuffs = &pet.Buffs
				targetFighter = nil
				targetPet = pet
				resolved = true
			}
		}
	}
	if !resolved && sub.itemIsRevive {
		for _, f := range sb.fighters {
			if f == nil || f.camp != camp || !sb.isActiveFighter(f) {
				continue
			}
			if f.hp <= 0 {
				targetID = f.unitID
				targetHP = &f.hp
				targetMaxHP = f.maxHP
				targetMP = &f.mp
				targetMaxMP = f.maxMP
				targetBuffs = &f.buffs
				targetFighter = f
				resolved = true
				break
			}
			if f.pet != nil && f.pet.HP <= 0 {
				targetID = f.pet.ID
				targetHP = &f.pet.HP
				targetMaxHP = f.pet.MaxHP
				targetMP = &f.pet.MP
				targetMaxMP = f.pet.MaxMP
				targetBuffs = &f.pet.Buffs
				targetFighter = nil
				targetPet = f.pet
				resolved = true
				break
			}
		}
	}

	targetHealRate := 0.0
	if targetFighter != nil {
		targetHealRate = targetFighter.baseStats.EquipEffects.HealBonusRate()
	}
	wasDead := targetHP != nil && *targetHP <= 0
	effects := applyConsumableReviveOrRestoreEffects(targetID, targetHP, targetMaxHP, targetMP, targetMaxMP, targetBuffs, sub.itemHeal, sub.itemMana, sub.itemIsRevive, actorHealRate, targetHealRate)
	if sub.itemIsRevive && wasDead && targetHP != nil && *targetHP > 0 {
		if targetFighter != nil {
			targetFighter.defending = false
			targetFighter.guardTargetID = 0
		} else if targetPet != nil {
			targetPet.defending = false
			targetPet.guardTargetID = 0
		}
	}
	itemName := sub.itemName
	if itemName == "" {
		itemName = "金创药"
	}
	actType, targetEff := resolveBattleConsumableActionVisual(sub.itemIsRevive, hasReviveBattleEffect(effects))
	sb.queueActionWithEffectsLocked(
		out,
		actorID,
		actType,
		0,
		targetID,
		targetEff,
		itemName,
		effects...,
	)
	if actType == battleActionSkill {
		var ownerID, ownPetID int32
		if f := sb.findFighterByUnitIDLocked(actorID); f != nil {
			ownerID = f.unitID
			if f.pet != nil {
				ownPetID = f.pet.ID
			}
		} else if owner, pet := sb.findPetByUnitIDLocked(actorID); owner != nil && pet != nil {
			ownerID = owner.unitID
			ownPetID = pet.ID
		}
		if unlocks := collectSameOwnerUnlockEffects(actorID, ownerID, ownPetID, effects); len(unlocks) > 0 {
			sb.queueActionWithEffectsLocked(out, 0, battleActionClientFloat, 0, 0, 0, itemName, unlocks...)
		}
	}
}

func (sb *SparBattle) buildSparRevivedFighterAttackCmdLocked(f *sparFighter) *battleSubmittedCommand {
	if f == nil {
		return nil
	}
	target, targetPet := sb.resolveEnemyTargetLocked(f.camp, 0)
	var targetID int32
	var targetPos int32 = 4
	if target != nil {
		targetID = target.unitID
		targetPos = 1
	} else if targetPet != nil {
		targetID = targetPet.ID
		targetPos = 2
	} else {
		return nil
	}
	cmd := BattleCommand{
		Action:         battleActionNormal,
		Side:           int8(sb.round),
		ActorID:        f.unitID,
		ActorPosition:  1,
		TargetID:       targetID,
		TargetPosition: targetPos,
		Confirmed:      1,
	}
	if f.autoBattle && f.autoCmd != nil && f.autoCmd.Action == battleActionSkill && f.autoCmd.SkillID > 0 {
		if logic := config.GetSkillLogicByID(f.autoCmd.SkillID); logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.Scope == config.SkillScopeEnemy {
			cmd.Action = battleActionSkill
			cmd.SkillID = logic.ClientID
			skillLvl := int16(1)
			if f.skills != nil {
				if sk, ok := f.skills[logic.ClientID]; ok && sk != nil && sk.Level > 0 {
					skillLvl = sk.Level
				}
			}
			cmd.SkillLevel = int32(skillLvl)
			return &battleSubmittedCommand{
				cmd:       cmd,
				logic:     logic,
				skillName: logic.Name,
				skillLvl:  skillLvl,
				isAuto:    true,
			}
		}
	}
	return &battleSubmittedCommand{cmd: cmd, isAuto: true}
}

func (sb *SparBattle) buildSparRevivedPetAttackCmdLocked(f *sparFighter) *battleSubmittedCommand {
	if f == nil || f.pet == nil {
		return nil
	}
	target, targetPet := sb.resolveEnemyTargetLocked(f.camp, 0)
	var targetID int32
	var targetPos int32 = 4
	if target != nil {
		targetID = target.unitID
		targetPos = 1
	} else if targetPet != nil {
		targetID = targetPet.ID
		targetPos = 2
	} else {
		return nil
	}
	return &battleSubmittedCommand{
		cmd: BattleCommand{
			Action:         battleActionNormal,
			Side:           int8(sb.round),
			ActorID:        f.pet.ID,
			ActorPosition:  2,
			TargetID:       targetID,
			TargetPosition: targetPos,
			Confirmed:      1,
		},
		isAuto: true,
	}
}

func (sb *SparBattle) tickStartOfRoundPeriodicBuffsLocked(out *[]battleOutboundPacket) {
	var startEffects []BattleEffect
	for _, f := range sb.fighters {
		if f == nil || f.fled || f.disconnected {
			continue
		}
		if f.hp > 0 && len(f.buffs) > 0 {
			prevHP := f.hp
			startEffects = append(startEffects, tickBuffsStartOfRound(&f.buffs, buffTickOptions{
				UnitID:          f.unitID,
				HP:              &f.hp,
				MaxHP:           f.maxHP,
				MP:              &f.mp,
				MaxMP:           f.maxMP,
				MinDotDamage:    sparMinDotDamage,
				AllowTypedRegen: true,
				SkipEffectRegen: false,
				EquipEffects:    f.baseStats.EquipEffects,
				GodBlessUsed:    &f.godBlessUsed,
			})...)
			if prevHP > 0 && f.hp <= 0 {
				f.diedThisRound = true
			}
		}
		if f.pet != nil && f.pet.HP > 0 && len(f.pet.Buffs) > 0 {
			startEffects = append(startEffects, tickBuffsStartOfRound(&f.pet.Buffs, buffTickOptions{
				UnitID:          f.pet.ID,
				HP:              &f.pet.HP,
				MaxHP:           f.pet.MaxHP,
				MP:              &f.pet.MP,
				MaxMP:           f.pet.MaxMP,
				MinDotDamage:    sparMinDotDamage,
				AllowTypedRegen: true,
				SkipEffectRegen: false,
			})...)
		}
	}
	if len(startEffects) > 0 {
		var tickActor *sparFighter
		for _, f := range sb.fighters {
			if sb.isActiveFighter(f) {
				tickActor = f
				break
			}
		}
		if tickActor == nil {
			for _, f := range sb.fighters {
				if f != nil {
					tickActor = f
					break
				}
			}
		}
		if tickActor != nil {
			oppID := tickActor.unitID
			if opp := sb.firstLivingEnemyLocked(tickActor.camp); opp != nil {
				oppID = opp.unitID
			} else if oppLead := sb.campLeaderLocked(oppositeSparCamp(tickActor.camp)); oppLead != nil {
				oppID = oppLead.unitID
			}
			sb.queueActionWithEffectsLocked(
				out,
				tickActor.unitID,
				battleActionClientInstant,
				0,
				oppID,
				0,
				"状态结算",
				startEffects...,
			)
		}
	}
	camp1Alive := sb.campAliveCountLocked(1)
	camp2Alive := sb.campAliveCountLocked(2)
	if !sb.pendingEnd && (camp1Alive == 0 || camp2Alive == 0) {
		sb.pendingEnd = true
		switch {
		case camp1Alive == 0 && camp2Alive == 0:
			sb.winnerCamp = 0
		case camp1Alive == 0:
			sb.winnerCamp = 2
		default:
			sb.winnerCamp = 1
		}
	}
}

func (sb *SparBattle) completeRoundLocked() []battleOutboundPacket {
	sb.manualTurnCtrl.stopLocked()
	sb.roundActionCount = 0
	sb.roundSync.reset()
	out := make([]battleOutboundPacket, 0, len(sb.fighters)*6)
	for _, f := range sb.fighters {
		if f == nil {
			continue
		}
		f.defending = false
		f.guardTargetID = 0
		f.diedThisRound = false
		f.needTurnReopen = false
		if f.pet != nil {
			f.pet.defending = false
			f.pet.guardTargetID = 0
		}
	}

	sb.tickStartOfRoundPeriodicBuffsLocked(&out)

	fighterActed := make(map[*sparFighter]bool, len(sb.fighters))
	petActed := make(map[*battlePetCombatant]bool, len(sb.fighters))

	if !sb.pendingEnd {
		for _, f := range sb.fighters {
			if f == nil {
				continue
			}
			if sb.canActFighter(f) && f.pendingCmd != nil && f.pendingCmd.cmd.Action == battleActionGuard && !isIncapacitatedBuffs(f.buffs) {
				var fallbackID int32
				if f.pet != nil && f.pet.HP > 0 {
					fallbackID = f.pet.ID
				}
				if tgtID := sb.resolveSparGuardTargetLocked(f.camp, f.unitID, f.pendingCmd.cmd.TargetID, fallbackID); tgtID != 0 {
					f.guardTargetID = tgtID
				}
				fighterActed[f] = true
				f.pendingCmd = nil
			}
			if sb.canActPet(f) && f.pendingPetCmd != nil && f.pendingPetCmd.cmd.Action == battleActionGuard && !isIncapacitatedBuffs(f.pet.Buffs) && !isCharmedActionActive(f.pet.Buffs) {
				if tgtID := sb.resolveSparGuardTargetLocked(f.camp, f.pet.ID, f.pendingPetCmd.cmd.TargetID, f.unitID); tgtID != 0 {
					f.pet.guardTargetID = tgtID
				}
				petActed[f.pet] = true
				f.pendingPetCmd = nil
			}
		}

		for _, f := range sb.fighters {
			if f == nil {
				continue
			}
			if sb.canActFighter(f) && f.pendingCmd != nil && f.pendingCmd.cmd.Action == battleActionDefend && !isIncapacitatedBuffs(f.buffs) {
				f.defending = true
				fighterActed[f] = true
				f.sp = clampInt16(int32(f.sp)+int32(defaultBattleDefendSPGain), 0, int32(f.maxSP))
				sb.queueActionWithEffectsLocked(
					&out,
					f.unitID,
					battleActionClientFloat,
					0,
					0,
					0,
					"防御",
					defendBattleEffect(f.unitID, defaultBattleDefendSPGain),
				)
				f.pendingCmd = nil
			}
			if sb.canActPet(f) && f.pendingPetCmd != nil && f.pendingPetCmd.cmd.Action == battleActionDefend && !isIncapacitatedBuffs(f.pet.Buffs) && !isCharmedActionActive(f.pet.Buffs) {
				f.pet.defending = true
				petActed[f.pet] = true
				sb.queueActionWithEffectsLocked(
					&out,
					f.pet.ID,
					battleActionClientFloat,
					0,
					0,
					0,
					"防御",
					defendBattleEffect(f.pet.ID, 0),
				)
				f.pendingPetCmd = nil
			}
		}
	}

	order := make([]sparActorEntry, 0, len(sb.fighters)*2)
	if !sb.pendingEnd {
		for i, f := range sb.fighters {
			if sb.canActFighter(f) && f.pendingCmd != nil {
				order = append(order, sparActorEntry{
					fighterIdx: i,
					isPet:      false,
					speed:      f.effectiveSpeed(),
				})
			}
			if sb.canActPet(f) && f.pendingPetCmd != nil {
				order = append(order, sparActorEntry{
					fighterIdx: i,
					isPet:      true,
					speed:      effectiveBattleSpeed(int32(f.pet.Stats.Speed), f.pet.Buffs),
				})
			}
		}
	}
	currentSparEntrySpeed := func(entry sparActorEntry) int32 {
		candidate := sb.fighters[entry.fighterIdx]
		if entry.isPet {
			if candidate == nil || candidate.pet == nil {
				return 0
			}
			return effectiveBattleSpeed(int32(candidate.pet.Stats.Speed), candidate.pet.Buffs)
		}
		if candidate == nil {
			return 0
		}
		return candidate.effectiveSpeed()
	}

	type sparRevivedActor struct {
		fighter *sparFighter
		isPet   bool
	}
	var immediateRevived []sparRevivedActor
	queuedReviveFighter := make(map[*sparFighter]bool)
	queuedRevivePet := make(map[*battlePetCombatant]bool)

	snapshotDeadCamp := func(camp int16) (map[*sparFighter]bool, map[*battlePetCombatant]bool) {
		deadF := make(map[*sparFighter]bool)
		deadP := make(map[*battlePetCombatant]bool)
		for _, cf := range sb.fighters {
			if cf == nil || cf.fled || cf.disconnected || cf.camp != camp {
				continue
			}
			if cf.hp <= 0 {
				deadF[cf] = true
			}
			if cf.pet != nil && cf.pet.HP <= 0 {
				deadP[cf.pet] = true
			}
		}
		return deadF, deadP
	}
	enqueueRevivedCamp := func(camp int16, deadF map[*sparFighter]bool, deadP map[*battlePetCombatant]bool) {
		for _, cf := range sb.fighters {
			if cf == nil || cf.fled || cf.disconnected || cf.camp != camp {
				continue
			}
			if deadF[cf] && cf.hp > 0 && !fighterActed[cf] && !queuedReviveFighter[cf] {
				queuedReviveFighter[cf] = true
				immediateRevived = append(immediateRevived, sparRevivedActor{fighter: cf, isPet: false})
			}
			if cf.pet != nil && deadP[cf.pet] && cf.pet.HP > 0 && !petActed[cf.pet] && !queuedRevivePet[cf.pet] {
				queuedRevivePet[cf.pet] = true
				immediateRevived = append(immediateRevived, sparRevivedActor{fighter: cf, isPet: true})
			}
		}
	}

	// 优先执行刚被复活且本回合尚未出手的同阵营单位（复用复活者速度位），其次按实时速度执行其余存活单位
	acted := make([]bool, len(order))
	for {
		var (
			actor      *sparFighter
			isPet      bool
			fromRevive bool
		)
		if len(immediateRevived) > 0 {
			rv := immediateRevived[0]
			immediateRevived = immediateRevived[1:]
			actor = rv.fighter
			isPet = rv.isPet
			fromRevive = true
		} else {
			nextIdx := -1
			var bestSpeed int32
			for idx, entry := range order {
				if acted[idx] {
					continue
				}
				candidate := sb.fighters[entry.fighterIdx]
				eligible := false
				if entry.isPet {
					eligible = sb.canActPet(candidate) && !petActed[candidate.pet] && candidate.pendingPetCmd != nil
				} else {
					eligible = sb.canActFighter(candidate) && !fighterActed[candidate] && candidate.pendingCmd != nil
				}
				if !eligible {
					continue
				}
				spd := currentSparEntrySpeed(entry)
				if nextIdx < 0 || spd > bestSpeed {
					nextIdx = idx
					bestSpeed = spd
				}
			}
			if nextIdx < 0 {
				break
			}
			acted[nextIdx] = true
			entry := order[nextIdx]
			actor = sb.fighters[entry.fighterIdx]
			isPet = entry.isPet
		}

		if isPet {
			if !sb.canActPet(actor) || petActed[actor.pet] {
				continue
			}
			sub := actor.pendingPetCmd
			actor.pendingPetCmd = nil
			oppCamp := oppositeSparCamp(actor.camp)
			oppDead := sb.pendingEnd || sb.campAliveCountLocked(oppCamp) == 0
			if sub == nil && fromRevive && !oppDead {
				sub = sb.buildSparRevivedPetAttackCmdLocked(actor)
			}
			if sub == nil {
				continue
			}

			if oppDead {
				if !sb.pendingEnd {
					sb.pendingEnd = true
					sb.winnerCamp = actor.camp
				}
				if !shouldExecuteActionAfterAllEnemiesDead(sub.cmd, sub.logic) || isIncapacitatedBuffs(actor.pet.Buffs) || isCharmedActionActive(actor.pet.Buffs) {
					refundSubmittedBattleConsumable(actor.session, sub, &out)
					continue
				}
				if sub.cmd.Action == battleActionSkill && !canCastAllySkillPostVictory(sub.logic, actor.pet.MP, actor.pet.Cooldowns, actor.pet, nil, nil) {
					continue
				}
				petActed[actor.pet] = true
				deadF, deadP := snapshotDeadCamp(actor.camp)
				sb.executeSparPetActionLocked(&out, actor, sub)
				enqueueRevivedCamp(actor.camp, deadF, deadP)
				continue
			}
			petActed[actor.pet] = true
			if isIncapacitatedBuffs(actor.pet.Buffs) {
				sb.queueActionWithEffectsLocked(
					&out,
					actor.pet.ID,
					battleActionClientInstant,
					0,
					actor.pet.ID,
					0,
					incapacitatedActionName(actor.pet.Buffs),
					actionMarkerBattleEffect(actor.pet.ID),
				)
				continue
			}
			deadF, deadP := snapshotDeadCamp(actor.camp)
			if isCharmedActionActive(actor.pet.Buffs) {
				refundSubmittedBattleConsumable(actor.session, sub, &out)
				sb.executeCharmedSparPetAttackLocked(&out, actor)
			} else {
				sb.executeSparPetActionLocked(&out, actor, sub)
			}
			enqueueRevivedCamp(actor.camp, deadF, deadP)
			if !sb.pendingEnd && sb.campAliveCountLocked(oppCamp) == 0 {
				sb.pendingEnd = true
				sb.winnerCamp = actor.camp
			} else if !sb.pendingEnd && sb.campAliveCountLocked(actor.camp) == 0 {
				sb.pendingEnd = true
				sb.winnerCamp = oppCamp
			}
			continue
		}

		if !sb.canActFighter(actor) || fighterActed[actor] {
			continue
		}
		sub := actor.pendingCmd
		actor.pendingCmd = nil

		oppCamp := oppositeSparCamp(actor.camp)
		var target *sparFighter
		var targetPet *battlePetCombatant
		oppDead := sb.pendingEnd || sb.campAliveCountLocked(oppCamp) == 0
		if sub == nil && fromRevive && !oppDead {
			sub = sb.buildSparRevivedFighterAttackCmdLocked(actor)
		}
		if sub == nil {
			continue
		}
		if !oppDead {
			target, targetPet = sb.resolveEnemyTargetLocked(actor.camp, sub.cmd.TargetID)
			oppDead = target == nil && targetPet == nil
		}
		if oppDead {
			if !sb.pendingEnd {
				sb.pendingEnd = true
				sb.winnerCamp = actor.camp
			}
			if !shouldExecuteActionAfterAllEnemiesDead(sub.cmd, sub.logic) || isIncapacitatedBuffs(actor.buffs) {
				refundSubmittedBattleConsumable(actor.session, sub, &out)
				continue
			}
			if sub.cmd.Action == battleActionSkill && !canCastAllySkillPostVictory(sub.logic, actor.mp, actor.cooldowns, actor.pet, actor.player, actor.fabaoCastCounts) {
				continue
			}
			fighterActed[actor] = true
			deadF, deadP := snapshotDeadCamp(actor.camp)
			sb.executeFighterActionLocked(&out, actor, nil, nil, sub)
			enqueueRevivedCamp(actor.camp, deadF, deadP)
			continue
		}

		fighterActed[actor] = true
		if isIncapacitatedBuffs(actor.buffs) {
			markerTarget := actor.unitID
			if target != nil {
				markerTarget = target.unitID
			} else if targetPet != nil {
				markerTarget = targetPet.ID
			}
			sb.queueActionWithEffectsLocked(
				&out,
				actor.unitID,
				battleActionClientInstant,
				0,
				markerTarget,
				0,
				incapacitatedActionName(actor.buffs),
				actionMarkerBattleEffect(actor.unitID),
			)
			continue
		}

		deadF, deadP := snapshotDeadCamp(actor.camp)
		sb.executeFighterActionLocked(&out, actor, target, targetPet, sub)
		enqueueRevivedCamp(actor.camp, deadF, deadP)
		if !sb.pendingEnd && sb.campAliveCountLocked(oppCamp) == 0 {
			sb.pendingEnd = true
			sb.winnerCamp = actor.camp
		} else if !sb.pendingEnd && sb.campAliveCountLocked(actor.camp) == 0 {
			sb.pendingEnd = true
			sb.winnerCamp = oppCamp
		}
	}

	// 清理本回合倒地且未被复活的残留指令，避免跨回合残留并退还预输入药品
	for _, f := range sb.fighters {
		if f != nil {
			refundSubmittedBattleConsumable(f.session, f.pendingCmd, &out)
			refundSubmittedBattleConsumable(f.session, f.pendingPetCmd, &out)
			f.pendingCmd = nil
			f.pendingPetCmd = nil
		}
	}

	if !sb.pendingEnd {
		for _, f := range sb.fighters {
			if f == nil || f.fled || f.disconnected {
				continue
			}
			sb.tickFighterEndOfRoundLocked(&out, f)
			if sb.campAliveCountLocked(f.camp) == 0 && !sb.pendingEnd {
				sb.pendingEnd = true
				sb.winnerCamp = oppositeSparCamp(f.camp)
			}
		}
	}

	sb.awaitingAck = true
	for _, f := range sb.fighters {
		if f != nil {
			f.ackReceived = false
			if f.diedThisRound {
				sb.markFighterClientAutoRestoreOnDeathLocked(f)
			}
		}
	}
	var fallbackActorID int32
	for _, f := range sb.fighters {
		if sb.isActiveFighter(f) {
			fallbackActorID = f.unitID
			break
		}
	}
	if fallbackActorID == 0 && len(sb.fighters) > 0 && sb.fighters[0] != nil {
		fallbackActorID = sb.fighters[0].unitID
	}
	if actorID, syncEffects, ok := sb.roundSync.buildRoundEndBarrier(fallbackActorID); ok {
		sb.queueRawSyncActionLocked(&out, actorID, syncEffects...)
	}
	sb.scheduleAckTimeoutLocked(sb.round)
	sb.emitAllActiveLocked(&out, newBattleRoundPlayPacket(sb.round))
	return out
}

func (sb *SparBattle) resolveEnemyTargetLocked(myCamp int16, desiredTargetID int32) (*sparFighter, *battlePetCombatant) {
	if desiredTargetID > 0 {
		if tf := sb.findFighterByUnitIDLocked(desiredTargetID); tf != nil && tf.camp != myCamp && sb.canActFighter(tf) {
			return tf, nil
		}
		if pOwner, pet := sb.findPetByUnitIDLocked(desiredTargetID); pOwner != nil && pOwner.camp != myCamp && pet != nil && sb.canActPet(pOwner) {
			return nil, pet
		}
	}
	if opp := sb.firstLivingEnemyLocked(myCamp); opp != nil {
		return opp, nil
	}
	if _, oppPet := sb.firstLivingEnemyPetLocked(myCamp); oppPet != nil {
		return nil, oppPet
	}
	return nil, nil
}

func (sb *SparBattle) executeFighterActionLocked(out *[]battleOutboundPacket, actor, target *sparFighter, targetPet *battlePetCombatant, sub *battleSubmittedCommand) {
	cmd := sub.cmd
	switch cmd.Action {
	case battleActionDefend:
		actor.sp = clampInt16(int32(actor.sp)+int32(defaultBattleDefendSPGain), 0, int32(actor.maxSP))
		sb.queueActionWithEffectsLocked(
			out,
			actor.unitID,
			battleActionClientFloat,
			0,
			0,
			0,
			"防御",
			defendBattleEffect(actor.unitID, defaultBattleDefendSPGain),
		)

	case battleActionClientFlee, battleActionFlee:
		if actor.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: actor.session,
				pkt: newSystemNoticePacket("逃跑失败！"),
			})
		}
		sb.queueActionWithEffectsLocked(
			out,
			actor.unitID,
			battleActionClientFloat,
			0,
			0,
			0,
			"逃跑失败",
			fleeFailedBattleEffect(actor.unitID),
		)

	case battleActionUseItem:
		sb.applySparConsumableLocked(out, actor.camp, actor.unitID, actor.baseStats.EquipEffects.HealBonusRate(), actor, &actor.hp, actor.maxHP, &actor.mp, actor.maxMP, &actor.buffs, sub)

	case battleActionSkill:
		if sb.executeSparSkillLocked(out, actor, target, targetPet, sub) {
			return
		}
		sb.executeSparNormalAttackLocked(out, actor, target, targetPet)

	default:
		sb.executeSparNormalAttackLocked(out, actor, target, targetPet)
	}
}

func (sb *SparBattle) executeSparPetActionLocked(out *[]battleOutboundPacket, owner *sparFighter, sub *battleSubmittedCommand) {
	if owner == nil || owner.pet == nil || owner.pet.HP <= 0 {
		return
	}
	pet := owner.pet
	switch sub.cmd.Action {
	case battleActionDefend:
		pet.defending = true
		sb.queueActionWithEffectsLocked(
			out,
			pet.ID,
			battleActionClientFloat,
			0,
			0,
			0,
			"防御",
			defendBattleEffect(pet.ID, 0),
		)
	case battleActionUseItem:
		sb.applySparConsumableLocked(out, owner.camp, pet.ID, 0, nil, &pet.HP, pet.MaxHP, &pet.MP, pet.MaxMP, &pet.Buffs, sub)
	case battleActionSkill:
		if logic := config.GetPetSkillLogicByID(sub.cmd.SkillID); logic != nil {
			if !config.PetOwnsSkill(pet.ModelID, logic.ClientID) {
				sb.executeSparPetNormalAttackLocked(out, owner, pet, sub.cmd.TargetID)
				return
			}
			rem := getSkillCooldownRemaining(pet.Cooldowns, logic.ClientID)
			if rem > 0 {
				if owner.session != nil && !owner.session.IsClosed() {
					*out = append(*out, battleOutboundPacket{
						dst: owner.session,
						pkt: newSystemNoticePacket(fmt.Sprintf("宠物技能【%s】尚在冷却中（剩余 %d 回合），已改为普通攻击。", logic.Name, rem)),
					})
				}
				sb.executeSparPetNormalAttackLocked(out, owner, pet, sub.cmd.TargetID)
				return
			}
			if pet.MP < logic.CostMP {
				if owner.session != nil && !owner.session.IsClosed() {
					*out = append(*out, battleOutboundPacket{
						dst: owner.session,
						pkt: newSystemNoticePacket(fmt.Sprintf("宠物真气不足（需 %d，当前 %d），已改为普通攻击。", logic.CostMP, pet.MP)),
					})
				}
				sb.executeSparPetNormalAttackLocked(out, owner, pet, sub.cmd.TargetID)
				return
			}

			if logic.Scope == config.SkillScopeEnemy {
				isMagical := logic.Formula.EffectType == config.EffectTypeMagicalDamage
				caster := buildPetConfigBattleStats(pet, isMagical)
				primaryFighter, primaryPet := sb.resolveEnemyTargetLocked(owner.camp, sub.cmd.TargetID)
				if primaryFighter == nil && primaryPet == nil {
					return
				}
				primaryID := int32(0)
				if primaryFighter != nil {
					primaryID = primaryFighter.unitID
				} else {
					primaryID = primaryPet.ID
				}
				var candidates []config.BattleStats
				for _, opp := range sb.fighters {
					if opp == nil || opp.camp == owner.camp || !sb.canActFighter(opp) {
						continue
					}
					st := opp.toCombatStats(isMagical)
					player.ApplyFabaoDefendPetModifiers(&st, opp.player, isFabaoEffectActive(opp.fabaoEffect))
					candidates = append(candidates, st)
				}
				for _, opp := range sb.fighters {
					if opp == nil || opp.camp == owner.camp || opp.pet == nil || !sb.canActPet(opp) {
						continue
					}
					candidates = append(candidates, buildPetConfigBattleStats(opp.pet, isMagical))
				}
				pet.MP -= logic.CostMP
				if pet.MP < 0 {
					pet.MP = 0
				}
				plan := logic.Execute(caster, 1, primaryID, candidates)
				isGroupAttack := isGroupSkillAttack(logic, collectSkillHitTargetSet(plan.Hits, primaryID))
				var effects []BattleEffect
				if mpEff, ok := resourceBattleEffect(pet.ID, "MP", logic.CostMP); ok {
					effects = append(effects, mpEff)
				}
				dotBuff, hasDot := buildSkillDotBuff(logic, 1)
				var magicHitFighters []*sparFighter
				seenMagicFighter := make(map[int32]bool)
				for _, hit := range plan.Hits {
					tf := sb.findFighterByUnitIDLocked(hit.TargetID)
					if tf != nil && tf.camp != owner.camp && sb.canActFighter(tf) {
						if hit.IsDodged {
							effects = append(effects, textBattleEffect(tf.unitID, "闪避"))
							continue
						}
						var guard sparGuardRef
						guarded := false
						if !isGroupAttack {
							guard, guarded = sb.findActiveGuardForTargetLocked(tf.camp, tf.unitID, 0, false)
						}
						targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, tf.defending, guarded && guard.hp != nil, false)
						effects = append(effects, sb.applySparFighterDamageLocked(tf, targetDmg, false, true)...)
						if guarded && guard.hp != nil {
							sb.queueGuardInterceptLocked(out, guard.unitID, tf.unitID)
							effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
						}
						if isMagical && !seenMagicFighter[tf.unitID] {
							seenMagicFighter[tf.unitID] = true
							magicHitFighters = append(magicHitFighters, tf)
						}
						if tf.hp > 0 && hasDot {
							effects = append(effects, applyTimedBuffWithVisual(tf.unitID, &tf.buffs, dotBuff, dotBuff.DisplayText))
						}
						continue
					}
					pOwner, tp := sb.findPetByUnitIDLocked(hit.TargetID)
					if pOwner != nil && pOwner.camp != owner.camp && tp != nil && sb.canActPet(pOwner) {
						if hit.IsDodged {
							effects = append(effects, textBattleEffect(tp.ID, "闪避"))
							continue
						}
						targetDmg, _ := config.ResolveDefenseAndGuard(hit.Amount, tp.defending, false, false)
						effects = append(effects, applyBattleDamageToPetWithBuffs(tp, targetDmg)...)
						if tp.HP > 0 && hasDot {
							effects = append(effects, applyTimedBuffWithVisual(tp.ID, &tp.Buffs, dotBuff, dotBuff.DisplayText))
						}
					}
				}
				applySkillCooldown(&pet.Cooldowns, logic)
				appendSkillCooldownApplyEffect(&effects, pet.ID, logic)
				actionTarget := primaryID
				if len(plan.Hits) > 0 {
					actionTarget = plan.Hits[0].TargetID
				}
				sb.queueActionWithEffectsLocked(
					out,
					pet.ID,
					battleActionSkill,
					plan.AttackerEffect,
					actionTarget,
					plan.TargetEffect,
					logic.Name,
					effects...,
				)
				for _, mf := range magicHitFighters {
					sb.maybeTriggerSparMagicDamageHealLocked(out, mf)
				}
				return
			}

			caster := buildPetConfigBattleStats(pet, true)
			var candidates []config.BattleStats
			primaryTargetID := owner.unitID
			hasTarget := false

			if logic.IsRevive {
				for _, ally := range sb.fighters {
					if ally == nil || ally.camp != owner.camp || !sb.isActiveFighter(ally) {
						continue
					}
					candidates = append(candidates, ally.toCombatStats(true))
					if ally.unitID == sub.cmd.TargetID {
						primaryTargetID = ally.unitID
						hasTarget = true
					}
				}
				for _, ally := range sb.fighters {
					if ally == nil || ally.camp != owner.camp || !sb.isActiveFighter(ally) || ally.pet == nil {
						continue
					}
					candidates = append(candidates, buildPetConfigBattleStats(ally.pet, true))
					if ally.pet.ID == sub.cmd.TargetID {
						primaryTargetID = ally.pet.ID
						hasTarget = true
					}
				}
				if sub.isAuto || !sub.cmd.Manual || !hasTarget {
					primaryTargetID = sb.pickSparPetAutoReviveTargetLocked(owner)
				}
			} else {
				for _, ally := range sb.fighters {
					if ally == nil || ally.camp != owner.camp || !sb.isActiveFighter(ally) || ally.hp <= 0 {
						continue
					}
					candidates = append(candidates, ally.toCombatStats(true))
					if ally.unitID == sub.cmd.TargetID {
						primaryTargetID = ally.unitID
						hasTarget = true
					}
				}
				for _, ally := range sb.fighters {
					if ally == nil || ally.camp != owner.camp || !sb.isActiveFighter(ally) || ally.pet == nil || ally.pet.HP <= 0 {
						continue
					}
					candidates = append(candidates, buildPetConfigBattleStats(ally.pet, true))
					if ally.pet.ID == sub.cmd.TargetID {
						primaryTargetID = ally.pet.ID
						hasTarget = true
					}
				}
				if !hasTarget {
					if owner.hp > 0 {
						primaryTargetID = owner.unitID
					} else {
						primaryTargetID = pet.ID
					}
				}
			}

			pet.MP -= logic.CostMP
			if pet.MP < 0 {
				pet.MP = 0
			}
			plan := logic.Execute(caster, 1, primaryTargetID, candidates)
			var effects []BattleEffect
			if mpEff, ok := resourceBattleEffect(pet.ID, "MP", logic.CostMP); ok {
				effects = append(effects, mpEff)
			}
			for _, hit := range plan.Hits {
				if !hit.IsHeal {
					continue
				}
				if logic.IsRevive {
					sb.applySparAllyReviveOrHealLocked(&effects, owner.camp, hit.TargetID, hit.Amount)
				} else {
					sb.applySparAllyHealWithDispelLocked(&effects, owner.camp, hit.TargetID, hit.Amount, logic.IsDispel)
				}
			}
			applySkillCooldown(&pet.Cooldowns, logic)
			appendSkillCooldownApplyEffect(&effects, pet.ID, logic)
			actionTarget := primaryTargetID
			if len(plan.Hits) > 0 {
				actionTarget = plan.Hits[0].TargetID
			}
			actType := battleActionSkill
			if hasReviveBattleEffect(effects) {
				actType = battleActionClientInstant
			}
			sb.queueActionWithEffectsLocked(
				out,
				pet.ID,
				actType,
				plan.AttackerEffect,
				actionTarget,
				plan.TargetEffect,
				logic.Name,
				effects...,
			)
			if actType == battleActionSkill {
				if unlocks := collectSameOwnerUnlockEffects(pet.ID, owner.unitID, pet.ID, effects); len(unlocks) > 0 {
					sb.queueActionWithEffectsLocked(out, 0, battleActionClientFloat, 0, 0, 0, logic.Name, unlocks...)
				}
			}
			return
		}
		sb.executeSparPetNormalAttackLocked(out, owner, pet, sub.cmd.TargetID)
	default:
		sb.executeSparPetNormalAttackLocked(out, owner, pet, sub.cmd.TargetID)
	}
}

func (sb *SparBattle) applySparAllyHealLocked(effects *[]BattleEffect, camp int16, targetID, amount int32) {
	sb.applySparAllyHealWithDispelLocked(effects, camp, targetID, amount, false)
}

func (sb *SparBattle) applySparAllyHealWithDispelLocked(effects *[]BattleEffect, camp int16, targetID, amount int32, dispel bool) {
	for _, ally := range sb.fighters {
		if ally == nil || ally.camp != camp || !sb.isActiveFighter(ally) {
			continue
		}
		if ally.unitID == targetID && ally.hp > 0 {
			if dispel {
				*effects = append(*effects, dispelNegativeBuffsFromTarget(ally.unitID, &ally.hp, ally.maxHP, &ally.buffs)...)
			}
			actual := applyBattleHealToHP(&ally.hp, effectiveBattleMaxHP(ally.maxHP, ally.buffs), amount)
			*effects = append(*effects, healingBattleEffect(ally.unitID, actual))
			return
		}
		if ally.pet != nil && ally.pet.ID == targetID && ally.pet.HP > 0 {
			if dispel {
				*effects = append(*effects, dispelNegativeBuffsFromTarget(ally.pet.ID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs)...)
			}
			actual := applyBattleHealToHP(&ally.pet.HP, effectiveBattleMaxHP(ally.pet.MaxHP, ally.pet.Buffs), amount)
			*effects = append(*effects, healingBattleEffect(ally.pet.ID, actual))
			return
		}
	}
}

func (sb *SparBattle) applySparAllyReviveOrHealLocked(effects *[]BattleEffect, camp int16, targetID, amount int32) {
	for _, ally := range sb.fighters {
		if ally == nil || ally.camp != camp || !sb.isActiveFighter(ally) {
			continue
		}
		if ally.unitID == targetID {
			revEff, revived := applySkillReviveOrHealEffects(ally.unitID, &ally.hp, ally.maxHP, &ally.buffs, amount)
			*effects = append(*effects, revEff...)
			if revived {
				ally.defending = false
				ally.guardTargetID = 0
			}
			return
		}
		if ally.pet != nil && ally.pet.ID == targetID {
			revEff, revived := applySkillReviveOrHealEffects(ally.pet.ID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs, amount)
			*effects = append(*effects, revEff...)
			if revived {
				ally.pet.defending = false
				ally.pet.guardTargetID = 0
			}
			return
		}
	}
}

func (sb *SparBattle) executeSparPetNormalAttackLocked(out *[]battleOutboundPacket, owner *sparFighter, pet *battlePetCombatant, targetID int32) {
	target, targetPet := sb.resolveEnemyTargetLocked(owner.camp, targetID)
	if target == nil && targetPet == nil {
		return
	}
	attacker := buildPetConfigBattleStats(pet, false)
	if target != nil {
		defender := target.toCombatStats(false)
		player.ApplyFabaoDefendPetModifiers(&defender, target.player, isFabaoEffectActive(target.fabaoEffect))
		player.ApplyFabaoRandomDefendModifiers(&defender, target.player, false, false, isBackRowBattlePos(pet.Position))
		hit := config.ResolveDamageHit(attacker, defender, config.NormalAttackSpec())
		var effects []BattleEffect
		actType, attEff := battleActionNormal, int32(0)
		if hit.IsDodged {
			effects = append(effects, textBattleEffect(target.unitID, "闪避"))
		} else {
			guard, guarded := sb.findActiveGuardForTargetLocked(target.camp, target.unitID, 0, false)
			targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, target.defending, guarded && guard.hp != nil, false)
			effects = append(effects, sb.applySparFighterDamageLocked(target, targetDmg, false, true)...)
			if guarded && guard.hp != nil {
				sb.queueGuardInterceptLocked(out, guard.unitID, target.unitID)
				effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
				actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
			}
		}
		sb.queueActionWithEffectsLocked(
			out,
			pet.ID,
			actType,
			attEff,
			target.unitID,
			0,
			trialNormalAttackName,
			effects...,
		)
		return
	}
	defender := buildPetConfigBattleStats(targetPet, false)
	hit := config.ResolveDamageHit(attacker, defender, config.NormalAttackSpec())
	var effects []BattleEffect
	actType, attEff := battleActionNormal, int32(0)
	if hit.IsDodged {
		effects = append(effects, textBattleEffect(targetPet.ID, "闪避"))
	} else {
		guard, guarded := sb.findActiveGuardForTargetLocked(targetPet.Camp, targetPet.ID, 0, false)
		targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, targetPet.defending, guarded && guard.hp != nil, false)
		effects = append(effects, applyBattleDamageToPetWithBuffs(targetPet, targetDmg)...)
		if guarded && guard.hp != nil {
			sb.queueGuardInterceptLocked(out, guard.unitID, targetPet.ID)
			effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
			actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
		}
	}
	sb.queueActionWithEffectsLocked(
		out,
		pet.ID,
		actType,
		attEff,
		targetPet.ID,
		0,
		trialNormalAttackName,
		effects...,
	)
}

// queueGuardInterceptLocked 在切磋受击瞬间下发护卫者冲向目标身前格挡的同步动作
func (sb *SparBattle) queueGuardInterceptLocked(out *[]battleOutboundPacket, guardID, targetID int32) {
	if guardID <= 0 || targetID <= 0 {
		return
	}
	sb.queueActionWithEffectsLocked(
		out,
		guardID,
		battleActionClientInstant,
		2,
		targetID,
		0,
		"护卫",
		guardBlockBattleEffects(guardID, targetID)...,
	)
}

func (sb *SparBattle) executeSparSkillLocked(out *[]battleOutboundPacket, actor, target *sparFighter, targetPet *battlePetCombatant, sub *battleSubmittedCommand) bool {
	logic := sub.logic
	if logic == nil || logic.ShouldFallbackToNormalAttack() {
		return false
	}
	if rem := getSkillCooldownRemaining(actor.cooldowns, logic.ClientID); rem > 0 {
		if actor.session != nil && !actor.session.IsClosed() {
			*out = append(*out, battleOutboundPacket{
				dst: actor.session,
				pkt: newSystemNoticePacket(fmt.Sprintf("技能【%s】尚在冷却中（剩余 %d 回合），改用普通攻击。", sub.skillName, rem)),
			})
		}
		return false
	}
	if blocked, notice := checkFabaoSkillCastLimit(actor.player, actor.fabaoCastCounts, logic); blocked {
		if actor.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: actor.session,
				pkt: newSystemNoticePacket(notice),
			})
		}
		return false
	}
	if logic.TargetOwnPet && (actor.pet == nil || actor.pet.HP <= 0) {
		if actor.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: actor.session,
				pkt: newSystemNoticePacket("当前没有存活的出战宠物，改用普通攻击。"),
			})
		}
		return false
	}
	var charmTargetPet *battlePetCombatant
	if logic.TargetEnemyPet {
		if pOwner, p := sb.findPetByUnitIDLocked(sub.cmd.TargetID); pOwner != nil && pOwner.camp != actor.camp && p != nil && sb.canActPet(pOwner) {
			charmTargetPet = p
		}
		if charmTargetPet == nil {
			if actor.session != nil {
				*out = append(*out, battleOutboundPacket{
					dst: actor.session,
					pkt: newSystemNoticePacket(fmt.Sprintf("%s仅对敌方宠物生效，改用普通攻击。", sub.skillName)),
				})
			}
			return false
		}
	}
	costMP := defaultBattleSkillMPCost
	consumeAllSP := logic.ConsumeAllSP
	if consumeAllSP {
		costMP = 0
		if actor.sp <= 0 {
			if actor.session != nil {
				*out = append(*out, battleOutboundPacket{
					dst: actor.session,
					pkt: newSystemNoticePacket(fmt.Sprintf("怒气不足，无法施放%s，改用普通攻击。", sub.skillName)),
				})
			}
			return false
		}
	} else if logic.CostMaxHPRate > 0 && logic.CostMP == 0 {
		costMP = 0
	} else if skill.IsToggleable(sub.skillName) && logic.CostMP == 0 {
		costMP = 0
	} else if logic.CostMP > 0 {
		costMP = logic.CostMP
	}
	var costHP int32
	effMaxHP := effectiveBattleMaxHP(actor.maxHP, actor.buffs)
	if logic.CostMaxHPRate > 0 {
		costHP = logic.CalcHPCost(effMaxHP)
	}
	if !logic.MeetsMinHPRequirement(actor.hp, effMaxHP) || (costHP > 0 && actor.hp <= costHP) {
		if actor.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: actor.session,
				pkt: newSystemNoticePacket(fmt.Sprintf("气血不足，无法施放%s，改用普通攻击。", sub.skillName)),
			})
		}
		return false
	}
	if actor.mp < costMP {
		return false
	}

	var spentSP int32
	if consumeAllSP {
		spentSP = int32(actor.sp)
		actor.sp = 0
	} else {
		actor.mp -= costMP
		actor.sp = clampInt16(int32(actor.sp)+int32(defaultBattleSkillSPGain), 0, int32(actor.maxSP))
	}
	if costHP > 0 {
		actor.hp -= costHP
	}

	isMagical := logic.Formula.EffectType != config.EffectTypePhysicalDamage
	caster := actor.toCombatStats(isMagical)
	caster.DamageBonus += calcSkillDamageBonusFromBuffs(actor.buffs, logic)
	applySkillElementBonusToCaster(&caster, actor.baseStats, logic.Element)

	var candidates []config.BattleStats
	primaryTarget := target
	primaryPet := targetPet
	var primaryID int32
	if logic.TargetOwnPet {
		primaryTarget = nil
		primaryPet = actor.pet
		primaryID = actor.pet.ID
		candidates = append(candidates, buildPetConfigBattleStats(actor.pet, isMagical))
	} else if logic.TargetEnemyPet {
		primaryTarget = nil
		primaryPet = charmTargetPet
		primaryID = charmTargetPet.ID
		candidates = append(candidates, buildPetConfigBattleStats(charmTargetPet, isMagical))
	} else {
		switch logic.Scope {
		case config.SkillScopeSelf:
			primaryTarget = actor
			primaryPet = nil
			primaryID = actor.unitID
			candidates = append(candidates, caster)
		case config.SkillScopeAlly:
			if logic.IsRevive {
				if sub.isAuto || !sub.cmd.Manual {
					primaryTarget, primaryPet = sb.pickSparPlayerAutoReviveTargetLocked(actor)
				} else {
					primaryTarget, primaryPet = sb.resolveAllyReviveTargetLocked(actor, sub.cmd.TargetID)
				}
				if primaryTarget != nil {
					primaryID = primaryTarget.unitID
				} else if primaryPet != nil {
					primaryID = primaryPet.ID
				}
				candidates = append(candidates, caster)
				if actor.pet != nil {
					candidates = append(candidates, buildPetConfigBattleStats(actor.pet, isMagical))
				}
				for _, f := range sb.fighters {
					if f != nil && f.camp == actor.camp && f.unitID != actor.unitID && sb.isActiveFighter(f) {
						candidates = append(candidates, f.toCombatStats(isMagical))
						if f.pet != nil {
							candidates = append(candidates, buildPetConfigBattleStats(f.pet, isMagical))
						}
					}
				}
			} else {
				primaryTarget = sb.firstLivingAllyOrSelfLocked(actor, sub.cmd.TargetID)
				primaryPet = nil
				primaryID = primaryTarget.unitID
				candidates = append(candidates, caster)
				includeAllyPets := logic.SelectLowestHPPercent || logic.TargetMode == config.SkillTargetAll || logic.IsDispel
				if includeAllyPets && sb.canActPet(actor) {
					candidates = append(candidates, buildPetConfigBattleStats(actor.pet, isMagical))
					if logic.IsDispel && sub.cmd.TargetID == actor.pet.ID {
						primaryTarget = nil
						primaryPet = actor.pet
						primaryID = actor.pet.ID
					}
				}
				for _, f := range sb.fighters {
					if f != nil && f.camp == actor.camp && f.unitID != actor.unitID && sb.canActFighter(f) {
						candidates = append(candidates, f.toCombatStats(isMagical))
					}
					if includeAllyPets && f != nil && f.camp == actor.camp && f.unitID != actor.unitID && sb.canActPet(f) {
						candidates = append(candidates, buildPetConfigBattleStats(f.pet, isMagical))
						if logic.IsDispel && sub.cmd.TargetID == f.pet.ID {
							primaryTarget = nil
							primaryPet = f.pet
							primaryID = f.pet.ID
						}
					}
				}
			}
		default:
			primaryTarget, primaryPet = sb.resolveEnemyTargetLocked(actor.camp, sub.cmd.TargetID)
			if primaryTarget == nil && primaryPet == nil {
				return false
			}
			if primaryTarget != nil {
				primaryID = primaryTarget.unitID
			} else {
				primaryID = primaryPet.ID
			}
			for _, f := range sb.fighters {
				if f != nil && f.camp != actor.camp && sb.canActFighter(f) {
					cs := f.toCombatStats(isMagical)
					applySkillElementResistToTarget(&cs, f.baseStats, logic.Element)
					player.ApplyFabaoSectModifiers(
						&caster, actor.player, isFabaoEffectActive(actor.fabaoEffect),
						&cs, f.player, isFabaoEffectActive(f.fabaoEffect),
					)
					player.ApplyFabaoRandomAttackModifiers(&cs, actor.player, isMagical, true, isBackRowBattlePos(f.position))
					player.ApplyFabaoRandomDefendModifiers(&cs, f.player, isMagical, true, isBackRowBattlePos(actor.position))
					candidates = append(candidates, cs)
				}
				if f != nil && f.camp != actor.camp && sb.canActPet(f) {
					ps := buildPetConfigBattleStats(f.pet, isMagical)
					applySkillElementResistToTarget(&ps, petCombatantStatsSnap(f.pet), logic.Element)
					player.ApplyFabaoAttackPetModifiers(&ps, actor.player, isFabaoEffectActive(actor.fabaoEffect))
					player.ApplyFabaoRandomAttackModifiers(&ps, actor.player, isMagical, false, isBackRowBattlePos(f.pet.Position))
					candidates = append(candidates, ps)
				}
			}
		}
	}

	skillLevel := sub.skillLvl
	if skillLevel <= 0 {
		skillLevel = 1
	}
	if len(logic.HitRates) > 1 && logic.Scope == config.SkillScopeEnemy {
		if logic.ContinuousMeleeCombo {
			type comboGuardBlock struct {
				guardID  int32
				targetID int32
			}
			var guardBlocks []comboGuardBlock
			seenGuardBlock := make(map[comboGuardBlock]bool)
			var magicTargets []*sparFighter
			seenMagicTarget := make(map[int32]bool)
			steps := make([][]BattleEffect, 0, len(logic.HitRates))
			var landedTargets []sparFollowUpTarget
			for hitIdx := range logic.HitRates {
				var curHP *int32
				var curDefending bool
				var curCamp int16
				var defender config.BattleStats
				if primaryTarget != nil {
					if primaryTarget.hp <= 0 {
						break
					}
					curHP = &primaryTarget.hp
					curDefending = primaryTarget.defending
					curCamp = primaryTarget.camp
					defender = primaryTarget.toCombatStats(isMagical)
					player.ApplyFabaoSectModifiers(
						&caster, actor.player, isFabaoEffectActive(actor.fabaoEffect),
						&defender, primaryTarget.player, isFabaoEffectActive(primaryTarget.fabaoEffect),
					)
					player.ApplyFabaoRandomAttackModifiers(&defender, actor.player, isMagical, true, isBackRowBattlePos(primaryTarget.position))
					player.ApplyFabaoRandomDefendModifiers(&defender, primaryTarget.player, isMagical, true, isBackRowBattlePos(actor.position))
				} else if primaryPet != nil {
					if primaryPet.HP <= 0 {
						break
					}
					curHP = &primaryPet.HP
					curDefending = primaryPet.defending
					curCamp = primaryPet.Camp
					defender = buildPetConfigBattleStats(primaryPet, isMagical)
					player.ApplyFabaoAttackPetModifiers(&defender, actor.player, isFabaoEffectActive(actor.fabaoEffect))
					player.ApplyFabaoRandomAttackModifiers(&defender, actor.player, isMagical, false, isBackRowBattlePos(primaryPet.Position))
				} else {
					break
				}
				hit, _ := calcMultiHitStepDamage(logic, hitIdx, caster, defender, int32(skillLevel))
				var stepEffects []BattleEffect
				if hit.IsDodged {
					stepEffects = append(stepEffects, textBattleEffect(primaryID, "闪避"))
				} else {
					if primaryTarget != nil {
						landedTargets = append(landedTargets, sparFollowUpTarget{fighter: primaryTarget})
					} else if primaryPet != nil {
						landedTargets = append(landedTargets, sparFollowUpTarget{pet: primaryPet})
					}
					ignoreDef := hitIdx > 0 && logic.BreakGuardAfterFirstHit
					guard, guarded := sb.findActiveGuardForTargetLocked(curCamp, primaryID, hitIdx, logic.BreakGuardAfterFirstHit)
					targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, curDefending, !ignoreDef && guarded && guard.hp != nil, ignoreDef)
					if primaryTarget != nil {
						stepEffects = append(stepEffects, sb.applySparFighterDamageLocked(primaryTarget, targetDmg, false, true)...)
						if isMagical && !seenMagicTarget[primaryTarget.unitID] {
							seenMagicTarget[primaryTarget.unitID] = true
							magicTargets = append(magicTargets, primaryTarget)
						}
					} else if primaryPet != nil {
						stepEffects = append(stepEffects, applyBattleDamageToPetWithBuffs(primaryPet, targetDmg)...)
					} else {
						stepEffects = append(stepEffects, applyBattleDamageToPet(primaryID, curHP, targetDmg)...)
					}
					if !ignoreDef && guarded && guard.hp != nil {
						pair := comboGuardBlock{guardID: guard.unitID, targetID: primaryID}
						if !seenGuardBlock[pair] {
							seenGuardBlock[pair] = true
							guardBlocks = append(guardBlocks, pair)
						}
						stepEffects = append(stepEffects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
						if isMagical && guard.fighter != nil && !seenMagicTarget[guard.fighter.unitID] {
							seenMagicTarget[guard.fighter.unitID] = true
							magicTargets = append(magicTargets, guard.fighter)
						}
					}
				}
				steps = append(steps, stepEffects)
			}
			applySkillCooldown(&actor.cooldowns, logic)
			recordFabaoSkillCast(&actor.fabaoCastCounts, &actor.fabaoEffect, logic)

			var costEffects []BattleEffect
			hpEff, hasHP := resourceBattleEffect(actor.unitID, "HP", costHP)
			mpEff, hasMP := resourceBattleEffect(actor.unitID, "MP", costMP)
			if hasHP || hasMP {
				// 先置 caster.h=true，使紧随其后的扣血或扣蓝效果立刻同步刷新头顶状态条
				costEffects = append(costEffects, battleBusyUnlockEffect(actor.unitID))
				if hasHP {
					costEffects = append(costEffects, hpEff)
				}
				if hasMP {
					costEffects = append(costEffects, mpEff)
				}
				appendSkillCooldownApplyEffect(&costEffects, actor.unitID, logic)
				sb.queueActionWithHitsAndEffectsLocked(
					out, actor.unitID, battleActionClientFloat, 0, 0, 0, 0, sub.skillName, costEffects...,
				)
			}
			for _, pair := range guardBlocks {
				sb.queueGuardInterceptLocked(out, pair.guardID, pair.targetID)
			}
			if len(steps) > 0 {
				firstEffects := steps[0]
				if !hasHP && !hasMP {
					appendSkillCooldownApplyEffect(&firstEffects, actor.unitID, logic)
				}
				sb.queueActionWithHitsAndEffectsLocked(
					out, actor.unitID, battleActionNormal, continuousComboHitCount(len(steps)), 0, primaryID, 0, sub.skillName, firstEffects...,
				)
				for i := 1; i < len(steps); i++ {
					sb.queueActionWithHitsAndEffectsLocked(
						out, 0, battleActionClientFloat, 0, 0, primaryID, 0, sub.skillName, steps[i]...,
					)
				}
			}
			if restEff, ok := applyRestAfterCastIfNeeded(&actor.buffs, actor.unitID, logic, int32(skillLevel)); ok {
				sb.queueActionWithHitsAndEffectsLocked(
					out, actor.unitID, battleActionClientFloat, 0, 0, 0, 0, "休息", restEff,
				)
			}
			for _, defender := range magicTargets {
				sb.maybeTriggerSparMagicDamageHealLocked(out, defender)
			}
			anyHitLanded := len(landedTargets) > 0
			if anyHitLanded {
				sb.maybeTriggerSparAttackFollowUpLocked(out, actor, landedTargets, false)
			}
			if anyHitLanded && primaryTarget != nil && primaryTarget.hp > 0 && !isIncapacitatedBuffs(primaryTarget.buffs) {
				sb.maybeTriggerSparCounterLocked(out, primaryTarget, actor)
			}
			return true
		}
		hitsExecuted := 0
		var landedTargets []sparFollowUpTarget
		for hitIdx := range logic.HitRates {
			var curHP *int32
			var curDefending bool
			var curCamp int16
			var defender config.BattleStats
			if primaryTarget != nil {
				if primaryTarget.hp <= 0 {
					break
				}
				curHP = &primaryTarget.hp
				curDefending = primaryTarget.defending
				curCamp = primaryTarget.camp
				defender = primaryTarget.toCombatStats(isMagical)
				player.ApplyFabaoSectModifiers(
					&caster, actor.player, isFabaoEffectActive(actor.fabaoEffect),
					&defender, primaryTarget.player, isFabaoEffectActive(primaryTarget.fabaoEffect),
				)
				player.ApplyFabaoRandomAttackModifiers(&defender, actor.player, isMagical, true, isBackRowBattlePos(primaryTarget.position))
				player.ApplyFabaoRandomDefendModifiers(&defender, primaryTarget.player, isMagical, true, isBackRowBattlePos(actor.position))
			} else if primaryPet != nil {
				if primaryPet.HP <= 0 {
					break
				}
				curHP = &primaryPet.HP
				curDefending = primaryPet.defending
				curCamp = primaryPet.Camp
				defender = buildPetConfigBattleStats(primaryPet, isMagical)
				player.ApplyFabaoAttackPetModifiers(&defender, actor.player, isFabaoEffectActive(actor.fabaoEffect))
				player.ApplyFabaoRandomAttackModifiers(&defender, actor.player, isMagical, false, isBackRowBattlePos(primaryPet.Position))
			} else {
				break
			}
			hitsExecuted++
			hit, stepTargetEffect := calcMultiHitStepDamage(logic, hitIdx, caster, defender, int32(skillLevel))
			var stepEffects []BattleEffect
			var stepMagicTargets []*sparFighter
			if hit.IsDodged {
				stepEffects = append(stepEffects, textBattleEffect(primaryID, "闪避"))
			} else {
				if primaryTarget != nil {
					landedTargets = append(landedTargets, sparFollowUpTarget{fighter: primaryTarget})
				} else if primaryPet != nil {
					landedTargets = append(landedTargets, sparFollowUpTarget{pet: primaryPet})
				}
				ignoreDef := hitIdx > 0 && logic.BreakGuardAfterFirstHit
				guard, guarded := sb.findActiveGuardForTargetLocked(curCamp, primaryID, hitIdx, logic.BreakGuardAfterFirstHit)
				targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, curDefending, !ignoreDef && guarded && guard.hp != nil, ignoreDef)
				if primaryTarget != nil {
					stepEffects = append(stepEffects, sb.applySparFighterDamageLocked(primaryTarget, targetDmg, false, true)...)
					if isMagical {
						stepMagicTargets = append(stepMagicTargets, primaryTarget)
					}
				} else if primaryPet != nil {
					stepEffects = append(stepEffects, applyBattleDamageToPetWithBuffs(primaryPet, targetDmg)...)
				} else {
					stepEffects = append(stepEffects, applyBattleDamageToPet(primaryID, curHP, targetDmg)...)
				}
				if !ignoreDef && guarded && guard.hp != nil {
					sb.queueGuardInterceptLocked(out, guard.unitID, primaryID)
					stepEffects = append(stepEffects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
					if isMagical && guard.fighter != nil && (primaryTarget == nil || guard.fighter.unitID != primaryTarget.unitID) {
						stepMagicTargets = append(stepMagicTargets, guard.fighter)
					}
				}
			}
			if hitIdx == 0 {
				if hpEffect, ok := resourceBattleEffect(actor.unitID, "HP", costHP); ok {
					stepEffects = append(stepEffects, hpEffect)
				}
				if mpEffect, ok := resourceBattleEffect(actor.unitID, "MP", costMP); ok {
					stepEffects = append(stepEffects, mpEffect)
				}
				applySkillCooldown(&actor.cooldowns, logic)
				appendSkillCooldownApplyEffect(&stepEffects, actor.unitID, logic)
				recordFabaoSkillCast(&actor.fabaoCastCounts, &actor.fabaoEffect, logic)
			}
			if hitIdx == len(logic.HitRates)-1 && hitsExecuted == len(logic.HitRates) {
				if fatigueEff, ok := applyShuanglongFatigueIfNeeded(&actor.buffs, actor.unitID, logic, int32(skillLevel)); ok {
					stepEffects = append(stepEffects, fatigueEff)
				}
			}
			targetDead := (primaryTarget != nil && primaryTarget.hp <= 0) || (primaryPet != nil && primaryPet.HP <= 0)
			if hitIdx == len(logic.HitRates)-1 || targetDead {
				if restEff, ok := applyRestAfterCastIfNeeded(&actor.buffs, actor.unitID, logic, int32(skillLevel)); ok {
					stepEffects = append(stepEffects, restEff)
				}
			}
			sb.queueActionWithEffectsLocked(
				out,
				actor.unitID,
				battleActionSkill,
				logic.ClientAttackerEffect(),
				primaryID,
				stepTargetEffect,
				sub.skillName,
				stepEffects...,
			)
			for _, defender := range stepMagicTargets {
				sb.maybeTriggerSparMagicDamageHealLocked(out, defender)
			}
		}
		anyHitLanded := len(landedTargets) > 0
		if anyHitLanded {
			sb.maybeTriggerSparAttackFollowUpLocked(out, actor, landedTargets, false)
		}
		if anyHitLanded && primaryTarget != nil && primaryTarget.hp > 0 && !isIncapacitatedBuffs(primaryTarget.buffs) {
			sb.maybeTriggerSparCounterLocked(out, primaryTarget, actor)
		}
		return true
	}

	plan := logic.Execute(caster, int32(skillLevel), primaryID, candidates)
	hitTargets := collectSkillHitTargetSet(plan.Hits, primaryID)
	isGroupAttack := isGroupSkillAttack(logic, hitTargets)

	var effects []BattleEffect
	type guardBlockPair struct {
		guardID  int32
		targetID int32
	}
	var guardBlocks []guardBlockPair
	seenGuardBlock := make(map[guardBlockPair]bool)
	recordGuardBlock := func(guardID, targetID int32) {
		pair := guardBlockPair{guardID: guardID, targetID: targetID}
		if seenGuardBlock[pair] {
			return
		}
		seenGuardBlock[pair] = true
		guardBlocks = append(guardBlocks, pair)
	}
	affectedTargets := make([]*sparFighter, 0, len(plan.Hits))
	seenTarget := make(map[int32]bool, len(plan.Hits))
	recordTarget := func(t *sparFighter) {
		if t == nil || seenTarget[t.unitID] {
			return
		}
		seenTarget[t.unitID] = true
		affectedTargets = append(affectedTargets, t)
	}
	affectedPets := make([]*battlePetCombatant, 0, len(plan.Hits))
	seenPet := make(map[int32]bool, len(plan.Hits))
	recordPet := func(p *battlePetCombatant) {
		if p == nil || seenPet[p.ID] {
			return
		}
		seenPet[p.ID] = true
		affectedPets = append(affectedPets, p)
	}

	dodgedTargets := make(map[int32]bool)
	isMagicDamage := logic.Formula.EffectType == config.EffectTypeMagicalDamage
	var magicHitFighters []*sparFighter
	seenMagicFighter := make(map[int32]bool)
	recordMagicHit := func(tf *sparFighter) {
		if !isMagicDamage || tf == nil || seenMagicFighter[tf.unitID] {
			return
		}
		seenMagicFighter[tf.unitID] = true
		magicHitFighters = append(magicHitFighters, tf)
	}
	for _, hit := range plan.Hits {
		ht := sb.findFighterByUnitIDLocked(hit.TargetID)
		var hpPet *battlePetCombatant
		if ht == nil {
			if _, pet := sb.findPetByUnitIDLocked(hit.TargetID); pet != nil {
				hpPet = pet
			} else if primaryTarget != nil {
				ht = primaryTarget
			} else {
				hpPet = primaryPet
			}
		}
		if ht != nil {
			recordTarget(ht)
			if hit.IsHeal {
				if logic.Formula.EffectType == config.EffectTypeHealMP {
					actual := applyBattleHealToHP(&ht.mp, ht.maxMP, hit.Amount)
					effects = append(effects, manaRestoreBattleEffect(ht.unitID, actual))
				} else if logic.IsRevive {
					revEff, revived := applySkillReviveOrHealEffects(ht.unitID, &ht.hp, ht.maxHP, &ht.buffs, hit.Amount)
					effects = append(effects, revEff...)
					if revived {
						ht.defending = false
						ht.guardTargetID = 0
					}
				} else {
					actual := applyBattleHealToHP(&ht.hp, effectiveBattleMaxHP(ht.maxHP, ht.buffs), hit.Amount)
					effects = append(effects, healingBattleEffect(ht.unitID, actual))
				}
				continue
			}
			if hit.IsDodged {
				dodgedTargets[ht.unitID] = true
				effects = append(effects, textBattleEffect(ht.unitID, "闪避"))
				continue
			}
			if logic.Formula.EffectType != 0 {
				guard, guarded := sb.findActiveGuardForTargetWithExclusionsLocked(ht.camp, ht.unitID, 0, false, isGroupAttack, hitTargets)
				targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, ht.defending, guarded && guard.hp != nil, false)
				effects = append(effects, sb.applySparFighterDamageLocked(ht, targetDmg, false, true)...)
				recordMagicHit(ht)
				if guarded && guard.hp != nil {
					recordGuardBlock(guard.unitID, ht.unitID)
					effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
					recordMagicHit(guard.fighter)
				}
				applyTianshuangPostHitDamageAndWeak(logic, actor.unitID, ht.unitID, &ht.hp, ht.maxHP, &ht.buffs, int32(skillLevel), &effects)
				if dispEff, ok := tryDispelRandomPositiveBuffOnHit(logic, ht.unitID, ht.hp, &ht.buffs); ok {
					effects = append(effects, dispEff)
				}
			}
			continue
		}
		if hpPet != nil {
			recordPet(hpPet)
			if hit.IsHeal {
				if logic.Formula.EffectType == config.EffectTypeHealMP {
					actual := applyBattleHealToHP(&hpPet.MP, hpPet.MaxMP, hit.Amount)
					effects = append(effects, manaRestoreBattleEffect(hpPet.ID, actual))
				} else if logic.IsRevive {
					revEff, revived := applySkillReviveOrHealEffects(hpPet.ID, &hpPet.HP, hpPet.MaxHP, &hpPet.Buffs, hit.Amount)
					effects = append(effects, revEff...)
					if revived {
						hpPet.defending = false
						hpPet.guardTargetID = 0
					}
				} else {
					actual := applyBattleHealToHP(&hpPet.HP, effectiveBattleMaxHP(hpPet.MaxHP, hpPet.Buffs), hit.Amount)
					effects = append(effects, healingBattleEffect(hpPet.ID, actual))
				}
				continue
			}
			if hit.IsDodged {
				dodgedTargets[hpPet.ID] = true
				effects = append(effects, textBattleEffect(hpPet.ID, "闪避"))
				continue
			}
			if logic.Formula.EffectType != 0 {
				guard, guarded := sb.findActiveGuardForTargetWithExclusionsLocked(hpPet.Camp, hpPet.ID, 0, false, isGroupAttack, hitTargets)
				targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, hpPet.defending, guarded && guard.hp != nil, false)
				effects = append(effects, applyBattleDamageToPetWithBuffs(hpPet, targetDmg)...)
				if guarded && guard.hp != nil {
					recordGuardBlock(guard.unitID, hpPet.ID)
					effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
					recordMagicHit(guard.fighter)
				}
				applyTianshuangPostHitDamageAndWeak(logic, actor.unitID, hpPet.ID, &hpPet.HP, hpPet.MaxHP, &hpPet.Buffs, int32(skillLevel), &effects)
				if dispEff, ok := tryDispelRandomPositiveBuffOnHit(logic, hpPet.ID, hpPet.HP, &hpPet.Buffs); ok {
					effects = append(effects, dispEff)
				}
			}
		}
	}

	if logic.IsDispel && logic.Scope == config.SkillScopeAlly {
		dispelMode := resolveSkillDispelMode(logic)
		dispelTargets := affectedTargets
		if len(dispelTargets) == 0 && primaryTarget != nil {
			dispelTargets = []*sparFighter{primaryTarget}
		}
		for _, bt := range dispelTargets {
			if bt == nil || bt.hp <= 0 {
				continue
			}
			effects = append(effects, dispelTargetBattleEffect(bt.unitID))
			effects = append(effects, dispelBuffsFromTarget(bt.unitID, &bt.hp, bt.maxHP, &bt.buffs, dispelMode)...)
		}
		for _, pt := range affectedPets {
			if pt == nil || pt.HP <= 0 {
				continue
			}
			effects = append(effects, dispelTargetBattleEffect(pt.ID))
			effects = append(effects, dispelBuffsFromTarget(pt.ID, &pt.HP, pt.MaxHP, &pt.Buffs, dispelMode)...)
		}
	}

	if logic.Buff != nil {
		if isToggleBattleSkill(logic, sub.skillName) {
			ab := buildActiveBuffFromSkill(logic, sub.skillName, skillLevel)
			ab.IsToggleBuff = true
			ab.SourceUnitID = actor.unitID
			ab.SkillID = logic.ClientID
			if isTeamWideToggleLogic(logic) {
				for _, ally := range sb.fighters {
					if ally == nil || ally.camp != actor.camp || !sb.isActiveFighter(ally) {
						continue
					}
					if sb.canActFighter(ally) {
						effects = append(effects, applyActiveToggleBuffWithMaxHP(ally.unitID, actor.unitID, &ally.hp, ally.maxHP, &ally.buffs, &ab)...)
					}
					if ally.pet != nil && ally.pet.HP > 0 {
						effects = append(effects, applyActiveToggleBuffWithMaxHP(ally.pet.ID, actor.unitID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs, &ab)...)
					}
				}
			} else {
				for _, ally := range sb.fighters {
					if ally == nil || ally.camp != actor.camp || !sb.isActiveFighter(ally) {
						continue
					}
					if ally.unitID != actor.unitID {
						effects = append(effects, applyOrClearToggleBuffWithMaxHP(ally.unitID, actor.unitID, &ally.hp, ally.maxHP, &ally.buffs, nil, false)...)
					}
					if ally.pet != nil {
						effects = append(effects, applyOrClearToggleBuffWithMaxHP(ally.pet.ID, actor.unitID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs, nil, false)...)
					}
				}
				effects = append(effects, applyActiveToggleBuffWithMaxHP(actor.unitID, actor.unitID, &actor.hp, actor.maxHP, &actor.buffs, &ab)...)
			}
			actor.toggleSkill = sub.skillName
			if actor.session != nil {
				actor.skillAvail.reset()
				sb.pendingToggleSyncs = append(sb.pendingToggleSyncs, pendingToggleSync{session: actor.session, skillName: sub.skillName})
			}
			if plan.TargetEffect <= 0 {
				plan.TargetEffect = config.VisualCrescent
			}
		} else if logic.Buff.TargetSelf || logic.Scope == config.SkillScopeSelf {
			ab := buildActiveBuffFromSkill(logic, sub.skillName, skillLevel)
			if ab.BuffType == config.BuffTypeDefenseMod {
				ab.SkipNextTick = true
			}
			effects = append(effects, applyTimedBuffWithVisual(actor.unitID, &actor.buffs, ab, ab.DisplayText))
		} else if logic.Buff.BuffType == config.BuffTypeCharm {
			petTargets := affectedPets
			if len(petTargets) == 0 && primaryPet != nil {
				petTargets = []*battlePetCombatant{primaryPet}
			}
			for _, pt := range petTargets {
				if pt == nil || pt.HP <= 0 {
					continue
				}
				effects = append(effects, applyCharmBuffToTarget(pt.ID, &pt.Buffs, 0, logic, sub.skillName, skillLevel))
			}
		} else if logic.Buff.BuffType == config.BuffTypeDotDamage && logic.Scope == config.SkillScopeEnemy {
			if dotBuff, ok := buildSkillDotBuff(logic, int32(skillLevel)); ok {
				for _, bt := range affectedTargets {
					if bt == nil || bt.hp <= 0 || dodgedTargets[bt.unitID] {
						continue
					}
					effects = append(effects, applyTimedBuffWithVisual(bt.unitID, &bt.buffs, dotBuff, dotBuff.DisplayText))
				}
				for _, pt := range affectedPets {
					if pt == nil || pt.HP <= 0 || dodgedTargets[pt.ID] {
						continue
					}
					effects = append(effects, applyTimedBuffWithVisual(pt.ID, &pt.Buffs, dotBuff, dotBuff.DisplayText))
				}
			}
		} else if logic.Buff.BuffType == config.BuffTypeSleep && logic.Scope == config.SkillScopeEnemy {
			buffTargets := affectedTargets
			if len(buffTargets) == 0 && primaryTarget != nil {
				buffTargets = []*sparFighter{primaryTarget}
			}
			for _, bt := range buffTargets {
				if bt == nil || bt.hp <= 0 {
					continue
				}
				effects = append(effects, applySleepBuffToTarget(bt.unitID, &bt.buffs, bt.curseResist, logic, sub.skillName, skillLevel))
			}
			for _, pt := range affectedPets {
				if pt == nil || pt.HP <= 0 {
					continue
				}
				effects = append(effects, applySleepBuffToTarget(pt.ID, &pt.Buffs, 0, logic, sub.skillName, skillLevel))
			}
		} else if logic.Buff.BuffType == config.BuffTypeSpeedMod && logic.Scope == config.SkillScopeEnemy {
			for _, bt := range affectedTargets {
				if bt == nil || bt.hp <= 0 || dodgedTargets[bt.unitID] {
					continue
				}
				if spdEff, ok := applySpeedDebuffToTarget(bt.unitID, &bt.buffs, logic, sub.skillName, skillLevel); ok {
					effects = append(effects, spdEff)
				}
			}
			for _, pt := range affectedPets {
				if pt == nil || pt.HP <= 0 || dodgedTargets[pt.ID] {
					continue
				}
				if spdEff, ok := applySpeedDebuffToTarget(pt.ID, &pt.Buffs, logic, sub.skillName, skillLevel); ok {
					effects = append(effects, spdEff)
				}
			}
		} else if logic.Buff.BuffType == config.BuffTypeDefenseMod && logic.Scope == config.SkillScopeEnemy {
			for _, bt := range affectedTargets {
				if bt == nil || bt.hp <= 0 || dodgedTargets[bt.unitID] {
					continue
				}
				if defEff, ok := applyDefenseDebuffToTarget(bt.unitID, &bt.buffs, logic, sub.skillName, skillLevel); ok {
					effects = append(effects, defEff)
				}
			}
			for _, pt := range affectedPets {
				if pt == nil || pt.HP <= 0 || dodgedTargets[pt.ID] {
					continue
				}
				if defEff, ok := applyDefenseDebuffToTarget(pt.ID, &pt.Buffs, logic, sub.skillName, skillLevel); ok {
					effects = append(effects, defEff)
				}
			}
		} else if logic.Scope == config.SkillScopeAlly && !logic.Buff.IsPermanent && (logic.Buff.BuffType == config.BuffTypeSpeedMod || logic.Buff.BuffType == config.BuffTypeDamageBonus) {
			buffTargets := affectedTargets
			if len(buffTargets) == 0 && primaryTarget != nil {
				buffTargets = []*sparFighter{primaryTarget}
			}
			for _, bt := range buffTargets {
				if bt == nil || bt.hp <= 0 {
					continue
				}
				effects = append(effects, applyAllyTimedBuffToTarget(bt.unitID, &bt.buffs, logic, sub.skillName, skillLevel))
			}
			for _, pt := range affectedPets {
				if pt == nil || pt.HP <= 0 {
					continue
				}
				effects = append(effects, applyAllyTimedBuffToTarget(pt.ID, &pt.Buffs, logic, sub.skillName, skillLevel))
			}
		} else {
			buffTargets := affectedTargets
			if len(buffTargets) == 0 && primaryTarget != nil {
				buffTargets = []*sparFighter{primaryTarget}
			}
			for _, bt := range buffTargets {
				if bt == nil || bt.hp <= 0 {
					continue
				}
				if logic.Buff.BuffType == config.BuffTypeFreeze && logic.Scope == config.SkillScopeEnemy {
					effects = append(effects, applyFreezeBuffToTarget(bt.unitID, &bt.buffs, bt.curseResist, logic, sub.skillName, skillLevel))
				} else {
					ab := buildActiveBuffFromSkill(logic, sub.skillName, skillLevel)
					effects = append(effects, applyTimedBuffWithVisual(bt.unitID, &bt.buffs, ab, ab.DisplayText))
				}
			}
			if logic.Scope == config.SkillScopeAlly {
				ab := buildActiveBuffFromSkill(logic, sub.skillName, skillLevel)
				for _, pt := range affectedPets {
					if pt == nil || pt.HP <= 0 {
						continue
					}
					effects = append(effects, applyTimedBuffWithVisual(pt.ID, &pt.Buffs, ab, ab.DisplayText))
				}
			}
		}
	}

	appendSelfExtraBuffEffects(&effects, actor.unitID, &actor.buffs, logic, sub.skillName, skillLevel)
	if restEff, ok := applyRestAfterCastIfNeeded(&actor.buffs, actor.unitID, logic, int32(skillLevel)); ok {
		effects = append(effects, restEff)
	}
	if hpEffect, ok := resourceBattleEffect(actor.unitID, "HP", costHP); ok {
		effects = append(effects, hpEffect)
	}
	if spEffect, ok := resourceBattleEffect(actor.unitID, "SP", spentSP); ok {
		effects = append(effects, spEffect)
	}
	if mpEffect, ok := resourceBattleEffect(actor.unitID, "MP", costMP); ok {
		effects = append(effects, mpEffect)
	}
	applySkillCooldown(&actor.cooldowns, logic)
	appendSkillCooldownApplyEffect(&effects, actor.unitID, logic)
	recordFabaoSkillCast(&actor.fabaoCastCounts, &actor.fabaoEffect, logic)
	appendFabaoCastGrayEffect(&effects, actor.unitID, logic)

	for _, pair := range guardBlocks {
		sb.queueGuardInterceptLocked(out, pair.guardID, pair.targetID)
	}
	actionTarget := primaryID
	if len(plan.Hits) > 0 {
		actionTarget = plan.Hits[0].TargetID
	}
	var ownPetID int32
	if actor.pet != nil {
		ownPetID = actor.pet.ID
	}
	actType := battleActionSkill
	if hasReviveBattleEffect(effects) {
		actType = battleActionClientInstant
	}
	sb.queueActionWithEffectsLocked(
		out,
		actor.unitID,
		actType,
		plan.AttackerEffect,
		actionTarget,
		plan.TargetEffect,
		sub.skillName,
		effects...,
	)
	if actType == battleActionSkill {
		if unlocks := collectSameOwnerUnlockEffects(actor.unitID, actor.unitID, ownPetID, effects); len(unlocks) > 0 {
			sb.queueActionWithEffectsLocked(out, 0, battleActionClientFloat, 0, 0, 0, sub.skillName, unlocks...)
		}
	}
	for _, defender := range magicHitFighters {
		sb.maybeTriggerSparMagicDamageHealLocked(out, defender)
	}
	if logic.Formula.EffectType != 0 && logic.Scope == config.SkillScopeEnemy {
		var followUpTargets []sparFollowUpTarget
		seenFollowUp := make(map[int32]bool, len(plan.Hits))
		for _, hit := range plan.Hits {
			if hit.IsDodged || hit.IsHeal || seenFollowUp[hit.TargetID] {
				continue
			}
			if ht := sb.findFighterByUnitIDLocked(hit.TargetID); ht != nil {
				seenFollowUp[ht.unitID] = true
				followUpTargets = append(followUpTargets, sparFollowUpTarget{fighter: ht})
				continue
			}
			if _, pet := sb.findPetByUnitIDLocked(hit.TargetID); pet != nil {
				seenFollowUp[pet.ID] = true
				followUpTargets = append(followUpTargets, sparFollowUpTarget{pet: pet})
			}
		}
		if len(followUpTargets) > 0 {
			sb.maybeTriggerSparAttackFollowUpLocked(out, actor, followUpTargets, isGroupFollowUpSkill(logic))
		}
	}
	if logic.Formula.EffectType != 0 && logic.Scope == config.SkillScopeEnemy && primaryTarget != nil && primaryTarget.hp > 0 && !isIncapacitatedBuffs(primaryTarget.buffs) {
		sb.maybeTriggerSparCounterLocked(out, primaryTarget, actor)
	}
	return true
}

type sparFollowUpTarget struct {
	fighter *sparFighter
	pet     *battlePetCombatant
}

func (sb *SparBattle) maybeTriggerSparAttackFollowUpLocked(out *[]battleOutboundPacket, actor *sparFighter, targets []sparFollowUpTarget, isGroup bool) {
	if actor == nil || actor.hp <= 0 || len(targets) == 0 {
		return
	}
	ok, rate, atkRate, flatBonus, fName, fLvl, fVis := resolveEffectiveAttackFollowUpSpec(actor.player, actor.skills, actor.buffs)
	if !ok {
		return
	}
	collectEligibleLiving := func() []sparFollowUpTarget {
		var res []sparFollowUpTarget
		for _, opp := range sb.fighters {
			if opp != nil && opp.camp != actor.camp && sb.canActFighter(opp) && !sb.followUpHitThisRound[opp.unitID] {
				res = append(res, sparFollowUpTarget{fighter: opp})
			}
		}
		for _, opp := range sb.fighters {
			if opp != nil && opp.camp != actor.camp && sb.canActPet(opp) && !sb.followUpHitThisRound[opp.pet.ID] {
				res = append(res, sparFollowUpTarget{pet: opp.pet})
			}
		}
		return res
	}
	var fEffects []BattleEffect
	firstTargetID := int32(0)
	strikeTarget := func(chosen sparFollowUpTarget) {
		if sb.followUpHitThisRound == nil {
			sb.followUpHitThisRound = make(map[int32]bool)
		}
		if chosen.fighter != nil {
			tf := chosen.fighter
			sb.followUpHitThisRound[tf.unitID] = true
			casterStats := actor.toCombatStats(false)
			defStats := tf.toCombatStats(false)
			player.ApplyFabaoSectModifiers(
				&casterStats, actor.player, isFabaoEffectActive(actor.fabaoEffect),
				&defStats, tf.player, isFabaoEffectActive(tf.fabaoEffect),
			)
			player.ApplyFabaoRandomAttackModifiers(&defStats, actor.player, false, true, isBackRowBattlePos(tf.position))
			player.ApplyFabaoRandomDefendModifiers(&defStats, tf.player, false, true, isBackRowBattlePos(actor.position))
			fHit := config.ResolveDamageHit(casterStats, defStats, config.CounterAttackSpec(atkRate, flatBonus, int32(fLvl)))
			if fHit.IsDodged {
				fEffects = append(fEffects, textBattleEffect(tf.unitID, "闪避"))
			} else {
				fEffects = append(fEffects, sb.applySparFighterDamageLocked(tf, fHit.Amount, false, true)...)
			}
			if firstTargetID == 0 {
				firstTargetID = tf.unitID
			}
			return
		}
		tp := chosen.pet
		sb.followUpHitThisRound[tp.ID] = true
		casterStats := actor.toCombatStats(false)
		petStats := buildPetConfigBattleStats(tp, false)
		player.ApplyFabaoAttackPetModifiers(&petStats, actor.player, isFabaoEffectActive(actor.fabaoEffect))
		player.ApplyFabaoRandomAttackModifiers(&petStats, actor.player, false, false, isBackRowBattlePos(tp.Position))
		fHit := config.ResolveDamageHit(casterStats, petStats, config.CounterAttackSpec(atkRate, flatBonus, int32(fLvl)))
		if fHit.IsDodged {
			fEffects = append(fEffects, textBattleEffect(tp.ID, "闪避"))
		} else {
			fEffects = append(fEffects, applyBattleDamageToPetWithBuffs(tp, fHit.Amount)...)
		}
		if firstTargetID == 0 {
			firstTargetID = tp.ID
		}
	}
	if isGroup {
		eligible := collectEligibleLiving()
		if len(eligible) == 0 || battleRandFloat() >= rate {
			return
		}
		for _, idx := range sampleFollowUpIndices(len(targets), len(eligible)) {
			strikeTarget(eligible[idx])
		}
	} else {
		for _, t := range targets {
			var chosen sparFollowUpTarget
			var aliveID int32
			if t.fighter != nil && sb.canActFighter(t.fighter) {
				aliveID = t.fighter.unitID
				chosen = t
			} else if t.pet != nil && t.pet.HP > 0 {
				aliveID = t.pet.ID
				chosen = t
			}
			if aliveID != 0 {
				if sb.followUpHitThisRound[aliveID] {
					continue
				}
			} else {
				eligible := collectEligibleLiving()
				if len(eligible) == 0 {
					break
				}
				chosen = eligible[0]
			}
			if battleRandFloat() >= rate {
				continue
			}
			strikeTarget(chosen)
		}
	}
	if len(fEffects) == 0 || firstTargetID == 0 {
		return
	}
	sb.queueActionWithEffectsLocked(
		out,
		actor.unitID,
		battleActionSkill,
		0,
		firstTargetID,
		fVis,
		fName,
		fEffects...,
	)
}

func (sb *SparBattle) maybeTriggerSparMagicDamageHealLocked(out *[]battleOutboundPacket, defender *sparFighter) {
	if defender == nil || defender.hp <= 0 {
		return
	}
	healAmt, healName, healVis, triggered := tryTriggerMagicDamageHeal(defender.player, defender.skills, defender.buffs, &defender.hp, defender.maxHP)
	if !triggered {
		return
	}
	sb.queueActionWithEffectsLocked(
		out,
		defender.unitID,
		battleActionSkill,
		0,
		defender.unitID,
		healVis,
		healName,
		healingBattleEffect(defender.unitID, healAmt),
	)
}

func (sb *SparBattle) maybeTriggerSparCounterLocked(out *[]battleOutboundPacket, defender, attacker *sparFighter) {
	if defender == nil || attacker == nil || defender.hp <= 0 || attacker.hp <= 0 {
		return
	}
	ok, cRate, atkRate, flatBonus, cName, cLvl, cVis := resolveEffectiveCounterSpec(defender.player, defender.skills, defender.buffs)
	if !ok || battleRandFloat() >= cRate {
		return
	}
	defStats := defender.toCombatStats(false)
	atkStats := attacker.toCombatStats(false)
	player.ApplyFabaoSectModifiers(
		&defStats, defender.player, isFabaoEffectActive(defender.fabaoEffect),
		&atkStats, attacker.player, isFabaoEffectActive(attacker.fabaoEffect),
	)
	player.ApplyFabaoRandomAttackModifiers(&atkStats, defender.player, false, true, isBackRowBattlePos(attacker.position))
	player.ApplyFabaoRandomDefendModifiers(&atkStats, attacker.player, false, true, isBackRowBattlePos(defender.position))
	cHit := config.ResolveDamageHit(defStats, atkStats, config.CounterAttackSpec(atkRate, flatBonus, int32(cLvl)))
	var cEffects []BattleEffect
	if cHit.IsDodged {
		cEffects = append(cEffects, textBattleEffect(attacker.unitID, "闪避"))
	} else {
		cEffects = append(cEffects, sb.applySparFighterDamageLocked(attacker, cHit.Amount, false, true)...)
	}
	cActType, cAttEff, cTgtEff := resolveCounterAttackVisuals(defender.player, cVis)
	sb.queueActionWithEffectsLocked(
		out,
		defender.unitID,
		cActType,
		cAttEff,
		attacker.unitID,
		cTgtEff,
		cName,
		cEffects...,
	)
}

func (sb *SparBattle) executeSparNormalAttackLocked(out *[]battleOutboundPacket, actor, target *sparFighter, targetPet *battlePetCombatant) {
	if target == nil && targetPet == nil {
		return
	}
	var sectCode int8
	if actor.player != nil {
		sectCode = actor.player.SectCode
	}
	isMagical := config.IsMagicSect(sectCode)
	spec := config.NormalAttackSpecFor(isMagical)
	attacker := actor.toCombatStats(isMagical)
	actor.sp = clampInt16(int32(actor.sp)+int32(defaultBattleAttackSPGain), 0, int32(actor.maxSP))

	weaponClass, _, _ := player.ResolvePlayerWeaponAppearance(actor.player)
	actType, attEff, tgtEff := resolveNormalAttackVisuals(sectCode, weaponClass)

	if target != nil {
		defender := target.toCombatStats(isMagical)
		player.ApplyFabaoSectModifiers(
			&attacker, actor.player, isFabaoEffectActive(actor.fabaoEffect),
			&defender, target.player, isFabaoEffectActive(target.fabaoEffect),
		)
		player.ApplyFabaoRandomAttackModifiers(&defender, actor.player, isMagical, true, isBackRowBattlePos(target.position))
		player.ApplyFabaoRandomDefendModifiers(&defender, target.player, isMagical, true, isBackRowBattlePos(actor.position))
		hit := config.ResolveDamageHit(attacker, defender, spec)
		var effects []BattleEffect
		var guardFighter *sparFighter
		if hit.IsDodged {
			effects = append(effects, textBattleEffect(target.unitID, "闪避"))
		} else {
			guard, guarded := sb.findActiveGuardForTargetLocked(target.camp, target.unitID, 0, false)
			targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, target.defending, guarded && guard.hp != nil, false)
			effects = append(effects, sb.applySparFighterDamageLocked(target, targetDmg, false, true)...)
			if guarded && guard.hp != nil {
				guardFighter = guard.fighter
				sb.queueGuardInterceptLocked(out, guard.unitID, target.unitID)
				effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
				actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
			}
		}
		sb.queueActionWithEffectsLocked(
			out,
			actor.unitID,
			actType,
			attEff,
			target.unitID,
			tgtEff,
			trialNormalAttackName,
			effects...,
		)
		if isMagical && !hit.IsDodged {
			if target.hp > 0 {
				sb.maybeTriggerSparMagicDamageHealLocked(out, target)
			}
			if guardFighter != nil && guardFighter != target && guardFighter.hp > 0 {
				sb.maybeTriggerSparMagicDamageHealLocked(out, guardFighter)
			}
		}
		if !hit.IsDodged {
			sb.maybeTriggerSparAttackFollowUpLocked(out, actor, []sparFollowUpTarget{{fighter: target}}, false)
		}
		if !hit.IsDodged && target.hp > 0 && !isIncapacitatedBuffs(target.buffs) {
			sb.maybeTriggerSparCounterLocked(out, target, actor)
		}
		return
	}
	if targetPet != nil {
		defender := buildPetConfigBattleStats(targetPet, isMagical)
		player.ApplyFabaoAttackPetModifiers(&defender, actor.player, isFabaoEffectActive(actor.fabaoEffect))
		player.ApplyFabaoRandomAttackModifiers(&defender, actor.player, isMagical, false, isBackRowBattlePos(targetPet.Position))
		hit := config.ResolveDamageHit(attacker, defender, spec)
		var effects []BattleEffect
		var guardFighter *sparFighter
		if hit.IsDodged {
			effects = append(effects, textBattleEffect(targetPet.ID, "闪避"))
		} else {
			guard, guarded := sb.findActiveGuardForTargetLocked(targetPet.Camp, targetPet.ID, 0, false)
			targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, targetPet.defending, guarded && guard.hp != nil, false)
			effects = append(effects, applyBattleDamageToPetWithBuffs(targetPet, targetDmg)...)
			if guarded && guard.hp != nil {
				guardFighter = guard.fighter
				sb.queueGuardInterceptLocked(out, guard.unitID, targetPet.ID)
				effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
				actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
			}
		}
		sb.queueActionWithEffectsLocked(
			out,
			actor.unitID,
			actType,
			attEff,
			targetPet.ID,
			tgtEff,
			trialNormalAttackName,
			effects...,
		)
		if isMagical && !hit.IsDodged && guardFighter != nil && guardFighter.hp > 0 {
			sb.maybeTriggerSparMagicDamageHealLocked(out, guardFighter)
		}
		if !hit.IsDodged {
			sb.maybeTriggerSparAttackFollowUpLocked(out, actor, []sparFollowUpTarget{{pet: targetPet}}, false)
		}
	}
}

func (sb *SparBattle) executeCharmedSparPetAttackLocked(out *[]battleOutboundPacket, owner *sparFighter) {
	if owner == nil || owner.pet == nil || owner.pet.HP <= 0 {
		return
	}
	pet := owner.pet
	var allies []*sparFighter
	for _, f := range sb.fighters {
		if f != nil && f.camp == owner.camp && sb.canActFighter(f) {
			allies = append(allies, f)
		}
	}
	if len(allies) == 0 {
		sb.queueActionWithEffectsLocked(
			out,
			pet.ID,
			battleActionClientInstant,
			0,
			pet.ID,
			0,
			"魅惑",
			actionMarkerBattleEffect(pet.ID),
		)
		return
	}
	idx := int(battleRandFloat() * float64(len(allies)))
	if idx < 0 {
		idx = 0
	} else if idx >= len(allies) {
		idx = len(allies) - 1
	}
	target := allies[idx]
	attacker := buildPetConfigBattleStats(pet, false)
	defender := target.toCombatStats(false)
	player.ApplyFabaoDefendPetModifiers(&defender, target.player, isFabaoEffectActive(target.fabaoEffect))
	hit := config.ResolveDamageHit(attacker, defender, config.NormalAttackSpec())
	var effects []BattleEffect
	actType, attEff := battleActionNormal, int32(0)
	if hit.IsDodged {
		effects = append(effects, textBattleEffect(target.unitID, "闪避"))
	} else {
		guard, guarded := sb.findActiveGuardForTargetLocked(target.camp, target.unitID, 0, false)
		targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, target.defending, guarded && guard.hp != nil, false)
		effects = append(effects, sb.applySparFighterDamageLocked(target, targetDmg, false, true)...)
		if guarded && guard.hp != nil {
			sb.queueGuardInterceptLocked(out, guard.unitID, target.unitID)
			effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
			actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
		}
	}
	sb.queueActionWithEffectsLocked(
		out,
		pet.ID,
		actType,
		attEff,
		target.unitID,
		0,
		trialNormalAttackName,
		effects...,
	)
	if unlocks := collectSameOwnerUnlockEffects(pet.ID, owner.unitID, pet.ID, effects); len(unlocks) > 0 {
		sb.queueActionWithEffectsLocked(out, 0, battleActionClientFloat, 0, 0, 0, trialNormalAttackName, unlocks...)
	}
}

func (sb *SparBattle) tickFighterEndOfRoundLocked(out *[]battleOutboundPacket, f *sparFighter) {
	if f == nil {
		return
	}
	tickFabaoEffectEndOfRound(&f.fabaoEffect)
	var tickEffects []BattleEffect
	var cdTickEffects []BattleEffect
	if f.hp > 0 {
		cdTickEffects = append(cdTickEffects, tickSkillCooldownsEndOfRound(f.unitID, f.cooldowns)...)
		if len(f.buffs) > 0 {
			prevHP := f.hp
			tickEffects = append(tickEffects, tickBuffsEndOfRound(&f.buffs, buffTickOptions{
				UnitID:          f.unitID,
				HP:              &f.hp,
				MaxHP:           f.maxHP,
				MP:              &f.mp,
				MaxMP:           f.maxMP,
				MinDotDamage:    sparMinDotDamage,
				AllowTypedRegen: true,
				SkipEffectRegen: false,
				EquipEffects:    f.baseStats.EquipEffects,
				GodBlessUsed:    &f.godBlessUsed,
			})...)
			if prevHP > 0 && f.hp <= 0 {
				f.diedThisRound = true
			}
		}
	}
	if f.pet != nil && f.pet.HP > 0 {
		if len(f.pet.Buffs) > 0 {
			tickEffects = append(tickEffects, tickBuffsEndOfRound(&f.pet.Buffs, buffTickOptions{
				UnitID:          f.pet.ID,
				HP:              &f.pet.HP,
				MaxHP:           f.pet.MaxHP,
				MP:              &f.pet.MP,
				MaxMP:           f.pet.MaxMP,
				MinDotDamage:    sparMinDotDamage,
				AllowTypedRegen: true,
				SkipEffectRegen: false,
			})...)
		}
		cdTickEffects = append(cdTickEffects, tickSkillCooldownsEndOfRound(f.pet.ID, f.pet.Cooldowns)...)
	}

	if len(tickEffects) > 0 {
		tickEffects = append(tickEffects, cdTickEffects...)
		oppID := f.unitID
		if opp := sb.firstLivingEnemyLocked(f.camp); opp != nil {
			oppID = opp.unitID
		} else if oppLead := sb.campLeaderLocked(oppositeSparCamp(f.camp)); oppLead != nil {
			oppID = oppLead.unitID
		}
		sb.queueActionWithEffectsLocked(
			out,
			f.unitID,
			battleActionClientInstant,
			0,
			oppID,
			0,
			"状态结算",
			tickEffects...,
		)
	} else if len(cdTickEffects) > 0 {
		sb.queueRawSyncActionLocked(out, f.unitID, cdTickEffects...)
	}
}

func (sb *SparBattle) stopAckTimerLocked() {
	if sb != nil {
		sb.ackCtrl.stopLocked()
	}
}

func (sb *SparBattle) scheduleAckTimeoutLocked(expectedRound int32) {
	if sb == nil {
		return
	}
	sb.ackCtrl.scheduleForActionsLocked(!sb.finished && sb.awaitingAck, sb.roundActionCount, func() {
		sb.handleAckTimeout(expectedRound)
	})
}

func (sb *SparBattle) advanceNextRoundLocked() []battleOutboundPacket {
	sb.awaitingAck = false
	sb.round++
	sb.followUpHitThisRound = nil
	for _, f := range sb.fighters {
		if f != nil {
			f.pendingCmd = nil
			f.pendingPetCmd = nil
			f.defending = false
			f.guardTargetID = 0
			f.ackReceived = false
			if f.pet != nil {
				f.pet.defending = false
				f.pet.guardTargetID = 0
			}
		}
	}
	sb.turnOpenedAt = time.Now()
	out := make([]battleOutboundPacket, 0, len(sb.fighters)+len(sb.spectators)+1)
	var startEffects []BattleEffect
	for _, f := range sb.fighters {
		if sb.isActiveFighter(f) {
			startEffects = append(startEffects, collectStartOfRoundManaRegenEffects(f.unitID, f.hp, &f.mp, f.maxMP, f.buffs, f.baseStats.EquipEffects)...)
			if f.pet != nil && f.pet.HP > 0 {
				startEffects = append(startEffects, collectStartOfRoundManaRegenEffects(f.pet.ID, f.pet.HP, &f.pet.MP, f.pet.MaxMP, f.pet.Buffs, battleEquipEffects{})...)
			}
		}
	}
	if len(startEffects) > 0 {
		sb.emitAllActiveLocked(&out, newBattleImmediateEffectsPacket(startEffects...))
	}
	for i, f := range sb.fighters {
		if sb.isActiveFighter(f) && !f.session.IsClosed() {
			for _, availPkt := range buildBattleSkillAvailabilityPackets(&f.skillAvail, battleSkillAvailContext{
				Player:            f.player,
				HP:                f.hp,
				MaxHP:             effectiveBattleMaxHP(f.maxHP, f.buffs),
				MP:                f.mp,
				SP:                f.sp,
				Cooldowns:         f.cooldowns,
				FabaoUsedCounts:   f.fabaoCastCounts,
				OwnPet:            f.pet,
				HasLivingEnemyPet: sb.hasLivingEnemyPetLocked(f.camp),
			}) {
				out = append(out, battleOutboundPacket{dst: f.session, pkt: availPkt})
			}
			enterCountdown := int32(30)
			if f.autoBattle && f.restoreClientAuto {
				enterCountdown = 1
			}
			out = append(out, battleOutboundPacket{dst: f.session, pkt: newBattleEnterTurnPacketWithCountdown(f.unitID, sb.round, enterCountdown)})
			if f.autoBattle {
				sb.scheduleFighterAutoTurnLocked(i, sb.round)
			}
		}
	}
	sb.scheduleManualTurnTimeoutLocked(sb.round)
	appendSpectatorEnterTurn(&out, sb.spectators, sb.round)
	return out
}

func (sb *SparBattle) handleAckTimeout(expectedRound int32) {
	if sb == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished || !sb.awaitingAck || sb.round != expectedRound {
		sb.mu.Unlock()
		return
	}
	sb.stopAckTimerLocked()
	if sb.pendingEnd {
		sb.stopAllAutoTimersLocked()
		sb.finished = true
		winnerCamp := sb.winnerCamp
		fledUnitID := sb.fledUnitID
		fledName := sb.fledName
		sb.mu.Unlock()
		sb.finishWithOutcome(winnerCamp, fledUnitID, fledName, "")
		return
	}
	for _, f := range sb.fighters {
		if sb.isActiveFighter(f) && !f.ackReceived {
			f.needTurnReopen = true
		}
	}
	out := sb.advanceNextRoundLocked()
	sb.mu.Unlock()

	flushBattleOutboundPackets(out)
}

// HandleAck 记录动画播放确认，在线参战方全员确认后推进或结束切磋
func (sb *SparBattle) HandleAck(s Session) {
	if sb == nil || s == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished {
		sb.mu.Unlock()
		return
	}
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		sb.mu.Unlock()
		return
	}
	f := sb.fighters[idx]
	if !sb.isActiveFighter(f) {
		sb.mu.Unlock()
		return
	}
	if !sb.awaitingAck {
		var out []battleOutboundPacket
		if f.needTurnReopen && !sb.pendingEnd {
			f.needTurnReopen = false
			if f.pendingCmd == nil && !f.autoBattle && !f.session.IsClosed() {
				out = append(out, battleOutboundPacket{dst: f.session, pkt: newBattleEnterTurnPacket(f.unitID, sb.round)})
				sb.scheduleManualTurnTimeoutLocked(sb.round)
			}
		}
		sb.mu.Unlock()
		flushBattleOutboundPackets(out)
		return
	}
	f.ackReceived = true
	if !sb.allActiveAckedLocked() {
		sb.mu.Unlock()
		return
	}

	sb.stopAckTimerLocked()
	if sb.pendingEnd {
		sb.stopAllAutoTimersLocked()
		sb.finished = true
		winnerCamp := sb.winnerCamp
		fledUnitID := sb.fledUnitID
		fledName := sb.fledName
		sb.mu.Unlock()
		sb.finishWithOutcome(winnerCamp, fledUnitID, fledName, "")
		return
	}

	out := sb.advanceNextRoundLocked()
	sb.mu.Unlock()

	flushBattleOutboundPackets(out)
}

// HandleDisconnect 参战方掉线时清理其状态，同阵营全灭时结束切磋
func (sb *SparBattle) HandleDisconnect(s Session) {
	if sb == nil || s == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished {
		sb.mu.Unlock()
		return
	}
	dcIdx := sb.fighterIndexLocked(s)
	if dcIdx < 0 {
		sb.mu.Unlock()
		return
	}
	dc := sb.fighters[dcIdx]
	if dc == nil || dc.disconnected || dc.fled {
		sb.mu.Unlock()
		return
	}
	dc.disconnected = true
	dc.autoBattle = false
	dc.restoreClientAuto = false
	dc.preserveRestoredPetAuto = false
	dc.autoCmd = nil
	dc.autoPetCmd = nil
	dc.pendingCmd = nil
	dc.pendingPetCmd = nil
	dc.needTurnReopen = false
	dc.stopAutoTimer()

	if sb.campAliveCountLocked(dc.camp) == 0 {
		sb.stopAckTimerLocked()
		sb.stopAllAutoTimersLocked()
		sb.finished = true
		winnerCamp := oppositeSparCamp(dc.camp)
		dcName := dc.name
		sb.mu.Unlock()
		sb.finishWithOutcome(winnerCamp, 0, "", dcName)
		return
	}

	dc.restored = true
	var out []battleOutboundPacket
	var finishNow bool
	var endWinnerCamp int16
	var endFledID int32
	var endFledName string
	appendSpectatorPacket(&out, sb.spectators, newBattleUnitFledPacket(dc.unitID))
	if dc.pet != nil {
		appendSpectatorPacket(&out, sb.spectators, newBattleUnitFledPacket(dc.pet.ID))
	}
	if sb.awaitingAck && sb.allActiveAckedLocked() {
		sb.stopAckTimerLocked()
		if sb.pendingEnd {
			sb.stopAllAutoTimersLocked()
			sb.finished = true
			finishNow = true
			endWinnerCamp = sb.winnerCamp
			endFledID = sb.fledUnitID
			endFledName = sb.fledName
		} else {
			out = append(out, sb.advanceNextRoundLocked()...)
		}
	} else if !sb.awaitingAck && !sb.pendingEnd && sb.allLivingReadyLocked() {
		out = append(out, sb.completeRoundLocked()...)
	}
	toggleSyncs := sb.drainPendingToggleSyncsLocked()
	sb.mu.Unlock()

	sb.releaseSingleSparFighter(dc, "")
	if finishNow {
		sb.finishWithOutcome(endWinnerCamp, endFledID, endFledName, "")
		return
	}
	flushBattleOutboundPackets(out)
	flushPendingToggleSyncs(toggleSyncs)
}

func (sb *SparBattle) finishWithOutcome(winnerCamp int16, fledUnitID int32, fledName, disconnectedName string) {
	sb.mu.Lock()
	sb.stopAckTimerLocked()
	sb.stopAllAutoTimersLocked()
	toRestore := make([]*sparFighter, 0, len(sb.fighters))
	sessions := make([]Session, 0, len(sb.fighters))
	var camp1Leader, camp2Leader *sparFighter
	var camp1Count, camp2Count int
	for _, f := range sb.fighters {
		if f == nil {
			continue
		}
		if f.camp == 1 {
			camp1Count++
			if camp1Leader == nil {
				camp1Leader = f
			}
		}
		if f.camp == 2 {
			camp2Count++
			if camp2Leader == nil {
				camp2Leader = f
			}
		}
		if !f.restored {
			f.restored = true
			toRestore = append(toRestore, f)
			if f.session != nil {
				sessions = append(sessions, f.session)
			}
		}
	}
	drainedSpectators := drainBattleSpectators(&sb.spectators)
	sb.mu.Unlock()

	locked := lockSessionsInOrderSlice(sessions)
	aliveMap := make(map[*sparFighter]bool, len(toRestore))
	for _, f := range toRestore {
		if f.session == nil || f.player == nil {
			continue
		}
		f.player.HP = clampPositiveInt32(f.savedHP, 1, f.player.TotalStats.MaxHP)
		f.player.MP = clampNonNegativeInt32(f.savedMP, f.player.TotalStats.MaxMP)
		f.player.SP = clampInt16(int32(f.savedSP), 0, int32(resolvePlayerMaxSP(f.player)))
		f.player.State = player.StateNone
		if f.pet != nil {
			f.player.RestoreActivePetAfterBattle(0, true)
		}
		f.session.BattleState().Battle = nil
		f.session.SetSuppressNextBattleMapReload(true)
		aliveMap[f] = !f.session.IsClosed()
	}
	unlockSessionsInOrderSlice(locked)

	for _, f := range toRestore {
		sb.env.broadcastCombatFlag(f.unitID, false)
	}
	if len(drainedSpectators) > 0 {
		finishSpectators(drainedSpectators, "观战的切磋已结束。")
	}

	for _, f := range toRestore {
		if !aliveMap[f] || f.session == nil {
			continue
		}
		oppLead := camp2Leader
		if f.camp == 2 {
			oppLead = camp1Leader
		}
		oppName := ""
		if oppLead != nil {
			oppName = oppLead.name
		}

		_ = f.session.SendPacket(newBattleFinishPacket(f.unitID))
		var petModelID int32
		if f.pet != nil {
			petModelID = f.pet.ModelID
		}
		for _, resetPkt := range buildBattleSkillAvailabilityResetPackets(&f.skillAvail, f.player, petModelID) {
			_ = f.session.SendPacket(resetPkt)
		}
		f.session.SessionLock()
		f.session.SyncVitals()
		f.session.SyncWealth()
		if disconnectedName != "" && f.camp == winnerCamp {
			msg := fmt.Sprintf("对手【%s】已离开游戏，切磋自动结束，双方状态已恢复。", disconnectedName)
			f.session.SendSystemNotice(msg)
			f.session.SendFloatingNotice(msg)
		} else if fledUnitID > 0 {
			if f.unitID == fledUnitID {
				msg := fmt.Sprintf("你已主动撤离与【%s】的切磋，状态已恢复。", oppName)
				f.session.SendSystemNotice(msg)
				f.session.SendFloatingNotice(msg)
			} else if f.camp == winnerCamp {
				loserName := fledName
				if loserName == "" {
					loserName = oppName
				}
				msg := fmt.Sprintf("【%s】在切磋中主动撤退，你获胜了！双方状态已恢复。", loserName)
				f.session.SendSystemNotice(msg)
				f.session.SendFloatingNotice(msg)
			} else {
				msg := fmt.Sprintf("己方【%s】已主动撤离与【%s】的切磋，状态已恢复。", fledName, oppName)
				f.session.SendSystemNotice(msg)
				f.session.SendFloatingNotice(msg)
			}
		} else if f.camp == winnerCamp {
			f.session.SendSystemNotice(fmt.Sprintf("切磋大捷！你成功击败了【%s】，双方气血与状态已恢复。", oppName))
			f.session.SendFloatingNotice(fmt.Sprintf("在与%s切磋中,你技高一筹胜出", oppName))
		} else {
			f.session.SendSystemNotice(fmt.Sprintf("切磋惜败：不敌【%s】，已为你自动恢复切磋前全部状态。", oppName))
			f.session.SendFloatingNotice(fmt.Sprintf("在与%s切磋中,你技不如人落败", oppName))
		}
		f.session.SessionUnlock()
		if f.pet != nil {
			f.session.SyncActivePetVitals()
		}
	}

	if disconnectedName == "" && fledUnitID == 0 && (winnerCamp == 1 || winnerCamp == 2) {
		winnerLead := camp1Leader
		loserLead := camp2Leader
		winnerCount := camp1Count
		loserCount := camp2Count
		if winnerCamp == 2 {
			winnerLead = camp2Leader
			loserLead = camp1Leader
			winnerCount = camp2Count
			loserCount = camp1Count
		}
		if winnerLead != nil && loserLead != nil {
			sb.env.broadcastSparGeneralNotice(winnerLead.name, loserLead.name, winnerCount, loserCount, sessions...)
		}
	}
}

// FormatSparBroadcastMessage 生成单挑或组队切磋全服综合频道播报文本
func FormatSparBroadcastMessage(winnerName, loserName string, winnerCount, loserCount int) string {
	switch {
	case winnerCount > 1 && loserCount <= 1:
		return fmt.Sprintf("*0经过一番龙争虎斗，%s寡不敌众，惜败%s带领的队伍。", loserName, winnerName)
	case winnerCount <= 1 && loserCount > 1:
		return fmt.Sprintf("*0经过一番龙争虎斗，%s以少胜多，击败%s带领的队伍。", winnerName, loserName)
	case winnerCount > 1 && loserCount > 1:
		return fmt.Sprintf("*0经过一番龙争虎斗，%s带领的队伍配合默契，击败%s带领的队伍，大获全胜！", winnerName, loserName)
	default:
		return fmt.Sprintf("*0经过一番龙争虎斗，玩家%s趁对手破绽一出，攻其不备，将玩家%s击败，大获全胜！", winnerName, loserName)
	}
}

// broadcastSparGeneralNotice 向综合频道（2000）发送切磋胜负系统白字播报
func (e *Env) broadcastSparGeneralNotice(winnerName, loserName string, winnerCount, loserCount int, participants ...Session) {
	msg := FormatSparBroadcastMessage(winnerName, loserName, winnerCount, loserCount)
	e.broadcastGeneralNotice(msg, participants...)
}

// GetSparFighterVitals 获取切磋双方当前的生命、法力与怒气
func (e *Env) GetSparFighterVitals(s Session) (selfHP, selfMP int32, selfSP int16, oppHP, oppMP int32, ok bool) {
	s.SessionLock()
	var spar *SparBattle
	if s.BattleState().Battle != nil {
		spar = s.BattleState().Battle.spar
	}
	s.SessionUnlock()
	if spar == nil {
		return 0, 0, 0, 0, 0, false
	}

	spar.mu.Lock()
	defer spar.mu.Unlock()
	if spar.finished {
		return 0, 0, 0, 0, 0, false
	}
	idx := spar.fighterIndexLocked(s)
	if idx < 0 {
		return 0, 0, 0, 0, 0, false
	}
	me := spar.fighters[idx]
	opp := spar.firstLivingEnemyLocked(me.camp)
	if opp == nil {
		opp = spar.campLeaderLocked(oppositeSparCamp(me.camp))
	}
	if opp == nil {
		return me.hp, me.mp, me.sp, 0, 0, true
	}
	return me.hp, me.mp, me.sp, opp.hp, opp.mp, true
}
