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
	pendingCmd      *battleSubmittedCommand
	pendingPetCmd   *battleSubmittedCommand
	ackReceived     bool
	fighterAutoState
	defending     bool
	godBlessUsed  bool
	guardTargetID int32
	pet           *battlePetCombatant
	fled          bool
	disconnected  bool
	restored      bool
	diedThisRound bool
}

// SparBattle 单人或组队玩家同步回合制切磋状态
type SparBattle struct {
	env                  *Env
	mu                   sync.Mutex
	fighters             []*sparFighter
	round                int32
	nextEffectKey        int16
	followUpHitThisRound map[int32]bool
	roundActedUnits      map[int32]bool
	turnOpenedAt         time.Time
	awaitingAck          bool
	ackCtrl              battleAckController
	manualTurnCtrl       battleAckController
	roundActionCount     int
	roundSync            battleRoundSyncTracker
	pendingEnd           bool
	winnerCamp           int16
	fledUnitID           int32
	fledName             string
	finished             bool
	spectators           []*spectateSession
	pendingToggleSyncs   []pendingToggleSync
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

	initialSP := clampInt16(int32(sparInitialSP), 0, int32(snap.maxSP))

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
		env:           e,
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
			introEffects = append(introEffects, applyStartOfBattleShadowHeart(f.unitID, f.hp, f.player, &f.buffs)...)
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
				MaxSP:             viewer.maxSP,
				Cooldowns:         viewer.cooldowns,
				FabaoUsedCounts:   viewer.fabaoCastCounts,
				OwnPet:            viewer.pet,
				HasLivingEnemyPet: sb.hasLivingEnemyPetLocked(viewer.camp),
				Buffs:             viewer.buffs,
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

func (sb *SparBattle) buildCampReviveSlotsLocked(camp int16) []reviveCandidateSlot {
	slots := make([]reviveCandidateSlot, 0, len(sb.fighters))
	for _, f := range sb.fighters {
		if f == nil || f.camp != camp || !sb.isActiveFighter(f) {
			continue
		}
		slot := reviveCandidateSlot{PlayerID: f.unitID, PlayerHP: f.hp}
		if f.pet != nil {
			slot.HasPet = true
			slot.PetID = f.pet.ID
			slot.PetHP = f.pet.HP
		}
		slots = append(slots, slot)
	}
	return slots
}

// pickSparPetReviveTargetLocked 宠物自动复活优先拉起倒地主人，其次其他倒地队友与宠物，全员存活时治疗主人
func (sb *SparBattle) pickSparPetReviveTargetLocked(owner *sparFighter) int32 {
	if owner == nil {
		return 0
	}
	return pickPetAutoReviveTargetID(owner.unitID, sb.isActiveFighter(owner) && owner.hp <= 0, sb.buildCampReviveSlotsLocked(owner.camp))
}

// pickSparPlayerReviveTargetLocked 角色自动复活优先拉起倒地队友，其次倒地宠物，全员存活时治疗自身
func (sb *SparBattle) pickSparPlayerReviveTargetLocked(actor *sparFighter) (*sparFighter, *battlePetCombatant) {
	if actor == nil {
		return nil, nil
	}
	tid := pickPlayerAutoReviveTargetID(actor.unitID, actor.pet, sb.buildCampReviveSlotsLocked(actor.camp))
	if tf := sb.findFighterByUnitIDLocked(tid); tf != nil {
		return tf, nil
	}
	if _, pet := sb.findPetByUnitIDLocked(tid); pet != nil {
		return nil, pet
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
		manualOpen := !f.autoBattle && !f.session.IsClosed()
		if (f.hp > 0 || manualOpen) && f.pendingCmd == nil {
			return false
		}
		if f.pet != nil && (f.pet.HP > 0 || manualOpen) && f.pendingPetCmd == nil {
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

func (sb *SparBattle) buildCampToggleMembersLocked(camp int16) []toggleCampMember {
	members := make([]toggleCampMember, 0, len(sb.fighters))
	for _, target := range sb.fighters {
		if !sb.isActiveFighter(target) || target.camp != camp {
			continue
		}
		members = append(members, toggleCampMember{
			UnitID:       target.unitID,
			HP:           &target.hp,
			MaxHP:        target.maxHP,
			MP:           &target.mp,
			MaxMP:        target.maxMP,
			Buffs:        &target.buffs,
			EquipEffects: target.baseStats.EquipEffects,
			Pet:          target.pet,
		})
	}
	return members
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
	selfMember := toggleCampMember{
		UnitID: f.unitID, HP: &f.hp, MaxHP: f.maxHP, MP: &f.mp, MaxMP: f.maxMP,
		Buffs: &f.buffs, EquipEffects: f.baseStats.EquipEffects, Pet: f.pet,
	}
	introEffects := buildCampToggleApplyEffects(f.unitID, logic, ab, selfMember, sb.buildCampToggleMembersLocked(f.camp))
	var out []battleOutboundPacket
	if len(introEffects) > 0 {
		sb.emitAllActiveLocked(&out, newBattleImmediateEffectsPacket(introEffects...))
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
	clearEffects := buildCampToggleClearEffects(f.unitID, sb.buildCampToggleMembersLocked(f.camp))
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
	f.clearManualAuto()
	if sb.awaitingAck || sb.pendingEnd {
		sb.mu.Unlock()
		return
	}
	var out []battleOutboundPacket
	refundSubmittedBattleConsumable(f.session, f.pendingCmd, &out)
	refundSubmittedBattleConsumable(f.session, f.pendingPetCmd, &out)
	f.pendingCmd = nil
	f.pendingPetCmd = nil
	f.needTurnReopen = false
	out = append(out, battleOutboundPacket{dst: s, pkt: newBattleEnterTurnPacket(f.unitID, sb.round)})
	sb.scheduleManualTurnTimeoutLocked(sb.round)
	sb.mu.Unlock()
	flushBattleOutboundPackets(out)
}

func (sb *SparBattle) markAutoRestoreOnDeathLocked(f *sparFighter) {
	if f != nil {
		f.markAutoRestoreOnDeath()
	}
}

func (sb *SparBattle) scheduleManualTurnTimeoutLocked(expectedRound int32) {
	if sb == nil || sb.finished || sb.awaitingAck || sb.pendingEnd {
		return
	}
	sb.manualTurnCtrl.scheduleAfterLocked(true, getBattleManualTurnTimeout(), func() {
		sb.handleManualTurnTimeout(expectedRound)
	})
}
