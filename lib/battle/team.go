package battle

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/pet"
	"tw_wind/lib/fuben"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/skill"
)

type teamFighter struct {
	session         Session
	player          *player.Player
	charID          int32
	position        int16
	name            string
	sectID          int16
	avatarID        int16
	level           int16
	modelID         int32
	hp              int32
	maxHP           int32
	mp              int32
	maxMP           int32
	sp              int16
	maxSP           int16
	baseStats       battleCombatantStats
	speed           int16
	curseResist     int16
	guardTargetID   int32
	pet             *battlePetCombatant
	buffs           []ActiveBuff
	cooldowns       map[int32]*skillCooldownState
	skillAvail      battleSkillAvailState
	fabaoCastCounts map[int32]int32
	fabaoEffect     fabaoEffectState
	toggleSkill     string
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
	fled            bool
	disconnected    bool
	restored        bool
	diedThisRound   bool
	autoSkillState  battleAutoSkillState
}

func (f *teamFighter) stopAutoTimer() {
	if f != nil && f.autoTimer != nil {
		f.autoTimer.Stop()
		f.autoTimer = nil
	}
}

func (f *teamFighter) toCombatStats(isMagical bool) config.BattleStats {
	snap := f.baseStats
	snap.HP = f.hp
	snap.MP = f.mp
	return buildConfigBattleStats(snap, f.buffs, isMagical)
}

// TeamBattle 组队回合制 PvE 战斗状态
type TeamBattle struct {
	env                *Env
	mu                 sync.Mutex
	leaderID           int32
	npcDef             *npc.Definition
	towerHook          *fuben.BattleHook
	fighters           []*teamFighter
	enemies            []BattleEnemyCombatant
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
	outcome            int8
	finished           bool
	spectators         []*spectateSession
	pendingToggleSyncs []pendingToggleSync
}

func (tb *TeamBattle) drainPendingToggleSyncsLocked() []pendingToggleSync {
	if len(tb.pendingToggleSyncs) == 0 {
		return nil
	}
	syncs := tb.pendingToggleSyncs
	tb.pendingToggleSyncs = nil
	return syncs
}

func newTeamFighterFromPlayer(sess Session, p *player.Player, pos int16) *teamFighter {
	if p.HP <= 0 {
		p.RecalculateStats()
		p.HP = p.TotalStats.MaxHP
	}
	if p.MP < 0 {
		p.MP = 0
	}
	snap := captureBattleFighterSnapshot(p, 1, pos, false)

	return &teamFighter{
		session:     sess,
		player:      p,
		charID:      p.CharID,
		position:    snap.position,
		name:        snap.name,
		sectID:      snap.sectID,
		avatarID:    snap.avatarID,
		level:       snap.level,
		modelID:     snap.modelID,
		hp:          p.HP,
		maxHP:       snap.maxHP,
		mp:          p.MP,
		maxMP:       snap.maxMP,
		sp:          p.SP,
		maxSP:       snap.maxSP,
		baseStats:   snap.baseStats,
		speed:       snap.speed,
		curseResist: snap.curseResist,
		pet:         snap.pet,
		cooldowns:   make(map[int32]*skillCooldownState),
	}
}

// startTeamBattleWithEnemies 按 session.id 升序锁定队长与跟随队员后开启组队战斗（调用方不应持有 s.mu）
func (e *Env) startTeamBattleWithEnemies(s Session, npcDef *npc.Definition, enemies []BattleEnemyCombatant, followerIDs []int32) bool {
	return e.startTeamBattleWithEnemiesAndHook(s, npcDef, enemies, followerIDs, nil)
}

func (e *Env) startTeamBattleWithEnemiesAndHook(s Session, npcDef *npc.Definition, enemies []BattleEnemyCombatant, followerIDs []int32, hook *fuben.BattleHook) bool {
	if s == nil || len(enemies) == 0 || len(followerIDs) == 0 {
		return false
	}

	config.CheckAndReloadIfModified()

	// 先收集候选会话并按 session.id 统一升序加锁，防止组队开战与并发交互出现 AB-BA 死锁
	candidates := make([]Session, 0, 1+len(followerIDs))
	candidates = append(candidates, s)
	for _, memberID := range followerIDs {
		member, ok := e.getSceneSession(memberID)
		if !ok || member == nil || member == s || member.IsClosed() {
			continue
		}
		candidates = append(candidates, member)
	}
	if len(candidates) <= 1 {
		return false
	}

	locked := lockSessionsInOrderSlice(candidates)

	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil ||
		(s.BattleState().Battle != nil && s.BattleState().Battle.active) || s.BattleState().Spectating != nil {
		unlockSessionsInOrderSlice(locked)
		return false
	}

	p := s.Player()
	leaderMapID := p.MapID
	if mid := s.SceneMapID(); mid > 0 {
		leaderMapID = mid
	}
	leaderX, leaderY := p.X, p.Y

	s.EnsureCharacterSkills()
	s.SendCharacterSkillList()
	leaderFighter := newTeamFighterFromPlayer(s, p, 1)
	leaderFighter.toggleSkill = e.resolveToggleSkillNameLocked(s)

	fighters := make([]*teamFighter, 0, 5)
	fighters = append(fighters, leaderFighter)
	followers := make([]*teamFighter, 0, len(candidates)-1)
	positionUpdates := make([]struct {
		charID int32
		mapID  int32
		x, y   int16
	}, 0, len(candidates)-1)

	for _, member := range candidates[1:] {
		if len(fighters) >= 5 {
			break
		}
		if member.IsClosed() || !member.IsInWorld() || member.Player() == nil ||
			!member.IsBattleJoinReadyLocked() ||
			(member.BattleState().Battle != nil && member.BattleState().Battle.active) || member.BattleState().Spectating != nil {
			continue
		}
		memberMapID := member.Player().MapID
		if mid := member.SceneMapID(); mid > 0 {
			memberMapID = mid
	}
		if memberMapID != leaderMapID {
			continue
		}

		member.Player().X = leaderX
		member.Player().Y = leaderY
		member.EnsureCharacterSkills()
		member.SendCharacterSkillList()
		pos := int16(len(fighters) + 1)
		tf := newTeamFighterFromPlayer(member, member.Player(), pos)
		tf.toggleSkill = e.resolveToggleSkillNameLocked(member)
		fighters = append(fighters, tf)
		followers = append(followers, tf)
		positionUpdates = append(positionUpdates, struct {
			charID int32
			mapID  int32
			x, y   int16
		}{charID: member.Player().CharID, mapID: leaderMapID, x: leaderX, y: leaderY})
	}

	if len(fighters) <= 1 {
		unlockSessionsInOrderSlice(locked)
		return false
	}

	normEnemies := make([]BattleEnemyCombatant, len(enemies))
	copy(normEnemies, enemies)
	normalizeBattleEnemies(normEnemies)

	tb := &TeamBattle{
		env:           e,
		leaderID:      p.CharID,
		npcDef:        npcDef,
		towerHook:     hook,
		fighters:      fighters,
		enemies:       normEnemies,
		round:         1,
		nextEffectKey: 1,
		turnOpenedAt:  time.Now(),
	}

	attachSessionBattle := func(sess Session, tf *teamFighter) {
		primary := normEnemies[0]
		bsEnemies := make([]BattleEnemyCombatant, len(normEnemies))
		copy(bsEnemies, normEnemies)
		sess.BattleState().Battle = &BattleSession{
			active:        true,
			round:         1,
			nextEffectKey: 1,
			npcDef:        npcDef,
			playerUnitID:  tf.charID,
			enemyUnitID:   primary.ID,
			enemyNPCID:    primary.NPCID,
			enemyName:     primary.Name,
			enemyTitle:    primary.Title,
			enemyLevel:    primary.Level,
			enemySect:     primary.Sect,
			enemyModelID:  primary.ModelID,
			enemyHP:       primary.HP,
			enemyMaxHP:    primary.MaxHP,
			enemyMP:       primary.MP,
			enemyMaxMP:    primary.MaxMP,
			enemies:       bsEnemies,
			cooldowns:     make(map[int32]*skillCooldownState),
			turnOpenedAt:  tb.turnOpenedAt,
			team:          tb,
			towerHook:     hook,
		}
		if sess.Player() != nil {
			sess.Player().State = player.StateWaitingCommand
		}
		sess.SetSuppressNextBattleMapReload(false)
	}

	attachSessionBattle(s, leaderFighter)
	for _, tf := range followers {
		attachSessionBattle(tf.session, tf)
	}
	leaderName := p.Name
	leaderCharID := p.CharID

	var unitPackets []*protocol.Packet
	for _, tf := range fighters {
		appendBattlePlayerPackets(
			&unitPackets,
			tf.charID, tf.modelID, tf.level, tf.avatarID, 1,
			tf.hp, tf.maxHP, tf.mp, tf.maxMP,
			tf.name, tf.sp, tf.position, tf.player,
		)
		if tf.pet != nil {
			unitPackets = append(unitPackets, newBattlePetCombatantPacket(tf.pet))
		}
	}
	for i, enemy := range normEnemies {
		unitPackets = append(unitPackets, newBattleEnemyCombatantPacket(enemy, int16(i+1)))
	}

	introEffects := tb.computeStartToggleEffects()
	var introPkt *protocol.Packet
	if len(introEffects) > 0 {
		introPkt = newBattleImmediateEffectsPacket(introEffects...)
	}

	unlockSessionsInOrderSlice(locked)

	for _, pu := range positionUpdates {
		e.updateScenePosition(pu.charID, pu.mapID, pu.x, pu.y)
	}

	for _, tf := range fighters {
		if tf.session == nil || tf.session.IsClosed() {
			continue
		}
		_ = tf.session.SendPacket(newBattleResetPacket(tf.charID))
		for _, pkt := range unitPackets {
			_ = tf.session.SendPacket(pkt)
		}
		if introPkt != nil {
			_ = tf.session.SendPacket(introPkt)
		}
		if tf.toggleSkill != "" {
			tf.session.SendSystemNotice(fmt.Sprintf("系统：【%s】已在进入战斗时启动，永久增益已生效！", tf.toggleSkill))
		}
		for _, availPkt := range buildBattleSkillAvailabilityPackets(&tf.skillAvail, battleSkillAvailContext{
			Player:          tf.player,
			HP:              tf.hp,
			MaxHP:           effectiveBattleMaxHP(tf.maxHP, tf.buffs),
			MP:              tf.mp,
			SP:              tf.sp,
			Cooldowns:       tf.cooldowns,
			FabaoUsedCounts: tf.fabaoCastCounts,
			OwnPet:          tf.pet,
		}) {
			_ = tf.session.SendPacket(availPkt)
		}
		_ = tf.session.SendPacket(newBattleEnterTurnPacket(tf.charID, 1))
		e.broadcastCombatFlag(tf.charID, true)
	}
	tb.mu.Lock()
	tb.scheduleManualTurnTimeoutLocked(tb.round)
	tb.mu.Unlock()

	log.Printf("[Battle] 队伍战: 队长 %s(%d) 共%d人 vs %s(Lv%d HP:%d/%d)",
		leaderName, leaderCharID, len(fighters), normEnemies[0].Name, normEnemies[0].Level, normEnemies[0].HP, normEnemies[0].MaxHP)
	return true
}

func (tb *TeamBattle) computeStartToggleEffects() []BattleEffect {
	var out []BattleEffect
	for _, tf := range tb.fighters {
		if tf.toggleSkill == "" {
			continue
		}
		logic := config.GetSkillLogic(tf.toggleSkill)
		if logic == nil || logic.Buff == nil {
			continue
		}
		lvl := int16(1)
		if tf.player != nil && tf.player.Skills.Skills != nil {
			if sk, ok := tf.player.Skills.Skills[logic.ClientID]; ok && sk != nil && sk.Level > 0 {
				lvl = sk.Level
			}
		}
		ab := buildActiveBuffFromSkill(logic, tf.toggleSkill, lvl)
		if isTeamWideToggleLogic(logic) {
			for _, target := range tb.fighters {
				if target == nil || target.fled || target.disconnected {
					continue
				}
				if target.hp > 0 {
					out = append(out, applyOrClearToggleBuffWithMaxHP(target.charID, tf.charID, &target.hp, target.maxHP, &target.buffs, &ab, false)...)
				}
				if target.pet != nil && target.pet.HP > 0 {
					out = append(out, applyOrClearToggleBuffWithMaxHP(target.pet.ID, tf.charID, &target.pet.HP, target.pet.MaxHP, &target.pet.Buffs, &ab, false)...)
				}
			}
		} else {
			out = append(out, applyOrClearToggleBuffWithMaxHP(tf.charID, tf.charID, &tf.hp, tf.maxHP, &tf.buffs, &ab, false)...)
		}
	}
	for _, tf := range tb.fighters {
		if tf == nil || tf.fled || tf.disconnected {
			continue
		}
		out = append(out, collectStartOfRoundManaRegenEffects(tf.charID, tf.hp, &tf.mp, tf.maxMP, tf.buffs, tf.baseStats.EquipEffects)...)
		if tf.pet != nil && tf.pet.HP > 0 {
			out = append(out, collectStartOfRoundManaRegenEffects(tf.pet.ID, tf.pet.HP, &tf.pet.MP, tf.pet.MaxMP, tf.pet.Buffs, battleEquipEffects{})...)
		}
	}
	return out
}

func (tb *TeamBattle) takeEffectKey() int16 {
	return nextBattleEffectKey(&tb.nextEffectKey)
}

func (tb *TeamBattle) fighterBySessionLocked(sess Session) (int, *teamFighter) {
	if tb == nil || sess == nil {
		return -1, nil
	}
	for i, f := range tb.fighters {
		if f.session == sess {
			return i, f
		}
	}
	return -1, nil
}

func (tb *TeamBattle) firstLivingEnemyLocked() *BattleEnemyCombatant {
	return firstLivingBattleEnemy(tb.enemies)
}

func (tb *TeamBattle) findEnemyLocked(id int32) *BattleEnemyCombatant {
	return findLivingBattleEnemy(tb.enemies, id)
}

func (tb *TeamBattle) allEnemiesDeadLocked() bool {
	return tb.firstLivingEnemyLocked() == nil
}

func (tb *TeamBattle) activeFightersLocked() []*teamFighter {
	out := make([]*teamFighter, 0, len(tb.fighters))
	for _, f := range tb.fighters {
		if f != nil && !f.fled && !f.disconnected {
			out = append(out, f)
		}
	}
	return out
}

func (tb *TeamBattle) allPlayersDeadLocked() bool {
	for _, f := range tb.activeFightersLocked() {
		if f.hp > 0 {
			return false
		}
		if f.pet != nil && f.pet.HP > 0 {
			return false
		}
	}
	return true
}

func (tb *TeamBattle) allLivingReadyLocked() bool {
	activeCount := 0
	for _, f := range tb.activeFightersLocked() {
		activeCount++
		if f.hp > 0 && f.pendingCmd == nil {
			return false
		}
		if f.pet != nil && f.pet.HP > 0 && f.pendingPetCmd == nil {
			return false
		}
	}
	return activeCount > 0
}

func (tb *TeamBattle) isBattlePetUnitForSession(sess Session, actorID int32) bool {
	if tb == nil || sess == nil || actorID <= 0 {
		return false
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	_, f := tb.fighterBySessionLocked(sess)
	return f != nil && !f.fled && !f.disconnected && f.pet != nil && f.pet.ID == actorID
}

func (tb *TeamBattle) hasBattlePetForSession(sess Session) bool {
	if tb == nil || sess == nil {
		return false
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	_, f := tb.fighterBySessionLocked(sess)
	return f != nil && !f.fled && !f.disconnected && f.pet != nil
}

func (tb *TeamBattle) hasLivingPetForSession(sess Session) bool {
	if tb == nil || sess == nil {
		return false
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	_, f := tb.fighterBySessionLocked(sess)
	return f != nil && !f.fled && !f.disconnected && f.pet != nil && f.pet.HP > 0
}

func (tb *TeamBattle) isPetCharmedForSession(sess Session) bool {
	if tb == nil || sess == nil {
		return false
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	_, f := tb.fighterBySessionLocked(sess)
	return f != nil && !f.fled && !f.disconnected && f.pet != nil && f.pet.HP > 0 && isCharmedActionActive(f.pet.Buffs)
}

func (tb *TeamBattle) emitAllLocked(out *[]battleOutboundPacket, pkt *protocol.Packet) {
	if pkt == nil {
		return
	}
	for _, f := range tb.activeFightersLocked() {
		if f.session != nil && !f.session.IsClosed() {
			*out = append(*out, battleOutboundPacket{dst: f.session, pkt: pkt})
		}
	}
	appendSpectatorPacket(out, tb.spectators, pkt)
}

func (tb *TeamBattle) isEnemyUnitIDLocked(unitID int32) bool {
	if tb == nil || unitID <= 0 {
		return false
	}
	for i := range tb.enemies {
		if tb.enemies[i].ID == unitID {
			return true
		}
	}
	return false
}

func (tb *TeamBattle) emitRawSyncActionLocked(out *[]battleOutboundPacket, attackerID int32, effects ...BattleEffect) {
	if attackerID <= 0 || len(effects) == 0 {
		return
	}
	effectKey := tb.takeEffectKey()
	tb.emitAllLocked(out, newBattleEffectsPacket(effectKey, effects...))
	tb.emitAllLocked(out, newBattleActionPacket(
		tb.round, attackerID, 0, battleActionClientInstant, 0, 0, effectKey, "",
	))
}

func (tb *TeamBattle) emitActionWithEffectsLocked(
	out *[]battleOutboundPacket,
	attackerID, actionType, attackerEffect, targetID, targetEffect int32,
	actionName string,
	effects ...BattleEffect,
) {
	tb.emitActionWithHitsAndEffectsLocked(
		out, attackerID, actionType, 1, attackerEffect, targetID, targetEffect, actionName, effects...,
	)
}

func (tb *TeamBattle) emitActionWithHitsAndEffectsLocked(
	out *[]battleOutboundPacket,
	attackerID, actionType, hitCount, attackerEffect, targetID, targetEffect int32,
	actionName string,
	effects ...BattleEffect,
) {
	actionType, actionName = normalizeBattleActionMeta(actionType, targetEffect, actionName)
	targetID = resolveBattleActionTargetID(actionType, targetID, effects)
	isMonster := tb.isEnemyUnitIDLocked(attackerID)
	if pacerID := tb.roundSync.pacerActorForNextAction(attackerID, actionType, isMonster, effects); pacerID > 0 {
		tb.emitRawSyncActionLocked(out, pacerID, battleBusyUnlockEffect(pacerID))
	}
	effectKey := tb.takeEffectKey()
	if len(effects) > 0 {
		tb.emitAllLocked(out, newBattleEffectsPacket(effectKey, effects...))
	}
	tb.roundActionCount++
	tb.emitAllLocked(out, newBattleActionPacketWithHits(
		tb.round, attackerID, targetID, actionType, hitCount, attackerEffect, targetEffect, effectKey, actionName,
	))
	tb.roundSync.recordAction(attackerID, actionType, targetEffect, isMonster, effects)
}

func (tb *TeamBattle) ReopenTurnForAutoCancel(sess Session) {
	if tb == nil || sess == nil {
		return
	}
	var out []battleOutboundPacket
	tb.mu.Lock()
	_, f := tb.fighterBySessionLocked(sess)
	if f != nil && !f.fled && !f.disconnected {
		f.stopAutoTimer()
		f.autoBattle = false
		f.restoreClientAuto = false
		f.preserveRestoredPetAuto = false
		f.autoCmd = nil
		f.autoPetCmd = nil
		if !tb.finished && !tb.awaitingAck && !tb.pendingEnd {
			f.pendingCmd = nil
			f.pendingPetCmd = nil
			f.needTurnReopen = false
			out = append(out, battleOutboundPacket{dst: sess, pkt: newBattleEnterTurnPacket(f.charID, tb.round)})
			tb.scheduleManualTurnTimeoutLocked(tb.round)
		}
	}
	tb.mu.Unlock()
	flushBattleOutboundPackets(out)
}

func (e *Env) applyAutoConfigForTeamFighterLocked(s Session, tb *TeamBattle, cmd *BattleCommand) {
	if s == nil || tb == nil || cmd == nil {
		return
	}
	tb.mu.Lock()
	_, f := tb.fighterBySessionLocked(s)
	var autoState battleAutoSkillState
	var enemyID int32
	if e := tb.firstLivingEnemyLocked(); e != nil {
		enemyID = e.ID
	}
	if f != nil {
		autoState = f.autoSkillState
	}
	tb.mu.Unlock()

	autoState.applyConfiguredSkill(s, cmd, s.Player().CharID, enemyID)
}

func (e *Env) dispatchTeamBattleCommandLocked(s Session, pkt *protocol.Packet, b *BattleSession) {
	tb := b.team
	cmd, ok := parseBattleCommandPacket(pkt, b)
	if !ok {
		s.SessionUnlock()
		tb.ReopenTurnForAutoCancel(s)
		return
	}
	if cmd.IsReady101 {
		s.SessionUnlock()
		return
	}

	if cmd.Action == battleActionClientFlee {
		s.SessionUnlock()
		tb.SubmitPlayerCommand(s, &battleSubmittedCommand{cmd: cmd})
		return
	}

	isPetCmd := cmd.ActorPosition == 2 || cmd.ActorID == pet.DefaultUnitID(b.playerUnitID) || tb.isBattlePetUnitForSession(s, cmd.ActorID)

	if cmd.Action == battleActionFlee {
		if cmd.Manual || cmd.Legacy || cmd.TargetID < 0 {
			s.SessionUnlock()
			tb.SubmitPlayerCommand(s, &battleSubmittedCommand{cmd: cmd})
			return
		}
		if isPetCmd {
			s.SessionUnlock()
			return
		}
		s.SessionUnlock()
		tb.ReopenTurnForAutoCancel(s)
		return
	}

	if isPetCmd {
		if !tb.hasBattlePetForSession(s) {
			s.SessionUnlock()
			return
		}
		cmd.ActorPosition = 2
		isAuto := !cmd.Manual && !cmd.Legacy
		sub := e.buildBattleSubmittedCommandWithIgnoreItemLocked(s, cmd, tb.isPetCharmedForSession(s))
		sub.isAuto = isAuto
		s.SessionUnlock()
		tb.SubmitPetCommand(s, sub)
		return
	}

	cmd.ActorID = b.playerUnitID
	cmd.ActorPosition = 1
	isAuto := !cmd.Manual && !cmd.Legacy
	if isAuto {
		tb.RecordClientAutoSelection(s, cmd)
		e.applyAutoConfigForTeamFighterLocked(s, tb, &cmd)
	}
	sub := e.buildBattleSubmittedCommandLocked(s, cmd)
	sub.isAuto = isAuto
	s.SessionUnlock()
	tb.SubmitPlayerCommand(s, sub)
}

func (tb *TeamBattle) RecordClientAutoSelection(sess Session, cmd BattleCommand) {
	if tb == nil || sess == nil {
		return
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil {
		return
	}
	f.autoSkillState.recordClientSelection(cmd)
}

func (tb *TeamBattle) markFighterClientAutoRestoreOnDeathLocked(f *teamFighter) {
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

func (tb *TeamBattle) scheduleManualTurnTimeoutLocked(expectedRound int32) {
	if tb == nil || tb.finished || tb.awaitingAck || tb.pendingEnd {
		return
	}
	tb.manualTurnCtrl.scheduleAfterLocked(true, getBattleManualTurnTimeout(), func() {
		tb.handleManualTurnTimeout(expectedRound)
	})
}

func (tb *TeamBattle) handleManualTurnTimeout(expectedRound int32) {
	if tb == nil {
		return
	}
	type timeoutEntry struct {
		sess       Session
		charID     int32
		name       string
		needPlayer bool
		needPet    bool
		playerCmd  BattleCommand
		petCmd     BattleCommand
	}
	var entries []timeoutEntry

	tb.mu.Lock()
	if tb.finished || tb.awaitingAck || tb.pendingEnd || tb.round != expectedRound {
		tb.mu.Unlock()
		return
	}
	tb.manualTurnCtrl.stopLocked()
	enemyID := int32(0)
	if e := tb.firstLivingEnemyLocked(); e != nil {
		enemyID = e.ID
	}
	for _, f := range tb.activeFightersLocked() {
		if f.session == nil || f.session.IsClosed() {
			continue
		}
		needPlayer := f.hp > 0 && f.pendingCmd == nil
		needPet := f.pet != nil && f.pet.HP > 0 && f.pendingPetCmd == nil
		if !needPlayer && !needPet {
			continue
		}
		f.stopAutoTimer()
		f.autoBattle = true
		entry := timeoutEntry{
			sess:       f.session,
			charID:     f.charID,
			name:       f.name,
			needPlayer: needPlayer,
			needPet:    needPet,
		}
		if needPlayer {
			if f.autoCmd != nil {
				entry.playerCmd = *f.autoCmd
			} else {
				entry.playerCmd = BattleCommand{
					Action:         battleActionNormal,
					Side:           int8(tb.round),
					ActorID:        f.charID,
					ActorPosition:  1,
					TargetID:       enemyID,
					TargetPosition: 4,
					Confirmed:      1,
				}
			}
			entry.playerCmd.Side = int8(tb.round)
			entry.playerCmd.ActorID = f.charID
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
					Side:           int8(tb.round),
					ActorID:        f.pet.ID,
					ActorPosition:  2,
					TargetID:       enemyID,
					TargetPosition: 4,
					Confirmed:      1,
				}
			}
			entry.petCmd.Side = int8(tb.round)
			entry.petCmd.ActorID = f.pet.ID
			entry.petCmd.ActorPosition = 2
			entry.petCmd.Manual = false
			entry.petCmd.Legacy = false
		}
		entries = append(entries, entry)
	}
	tb.mu.Unlock()

	if len(entries) > 0 {
		waiting := make([]string, 0, len(entries))
		for _, ent := range entries {
			waiting = append(waiting, fmt.Sprintf("%s(%d)", ent.name, ent.charID))
		}
		log.Printf("[Battle] 组队战指令超时(第%d回合): %s", expectedRound, strings.Join(waiting, ", "))
	}

	for _, ent := range entries {
		if ent.needPlayer {
			ent.sess.SessionLock()
			if ent.sess.IsClosed() || ent.sess.Player() == nil || ent.sess.BattleState().Battle == nil || ent.sess.BattleState().Battle.team != tb {
				ent.sess.SessionUnlock()
				continue
			}
			tb.env.applyAutoConfigForTeamFighterLocked(ent.sess, tb, &ent.playerCmd)
			sub := tb.env.buildBattleSubmittedCommandLocked(ent.sess, ent.playerCmd)
			sub.isAuto = true
			sub.fromServerTimer = true
			ent.sess.SessionUnlock()
			tb.SubmitPlayerCommand(ent.sess, sub)
		}
		if ent.needPet {
			tb.SubmitPetCommand(ent.sess, &battleSubmittedCommand{cmd: ent.petCmd, isAuto: true, fromServerTimer: true})
		}
	}
}

func (tb *TeamBattle) scheduleFighterAutoTurnLocked(idx int, expectedRound int32) {
	if tb == nil || idx < 0 || idx >= len(tb.fighters) || tb.finished || tb.awaitingAck || tb.pendingEnd {
		return
	}
	f := tb.fighters[idx]
	if f == nil || f.fled || f.disconnected || !f.autoBattle || f.session == nil || f.session.IsClosed() {
		return
	}
	f.stopAutoTimer()
	delay := getAutoBattleTurnDelay()
	if f.restoreClientAuto {
		delay = getClientAutoRestoreDelay()
	}
	f.autoTimer = time.AfterFunc(delay, func() {
		tb.executeScheduledAutoTurn(idx, expectedRound)
	})
}

func (tb *TeamBattle) executeScheduledAutoTurn(idx int, expectedRound int32) {
	if tb == nil || idx < 0 {
		return
	}
	tb.mu.Lock()
	if tb.finished || tb.awaitingAck || tb.pendingEnd || tb.round != expectedRound || idx >= len(tb.fighters) {
		tb.mu.Unlock()
		return
	}
	f := tb.fighters[idx]
	if f == nil || f.fled || f.disconnected || !f.autoBattle || f.session == nil || f.session.IsClosed() {
		tb.mu.Unlock()
		return
	}
	f.stopAutoTimer()

	needPlayer := f.hp > 0 && f.pendingCmd == nil
	needPet := f.pet != nil && f.pet.HP > 0 && f.pendingPetCmd == nil

	var autoCmd BattleCommand
	if f.pendingCmd != nil {
		autoCmd = f.pendingCmd.cmd
	} else if f.autoCmd != nil {
		autoCmd = *f.autoCmd
	} else {
		autoCmd = BattleCommand{
			Action:         battleActionNormal,
			Side:           int8(tb.round),
			ActorID:        f.charID,
			ActorPosition:  1,
			TargetPosition: 4,
			Confirmed:      1,
		}
	}
	autoCmd.Side = int8(tb.round)
	autoCmd.ActorID = f.charID
	autoCmd.ActorPosition = 1
	autoCmd.Manual = false
	autoCmd.Legacy = false

	var autoPetCmd BattleCommand
	if needPet {
		if f.autoPetCmd != nil {
			autoPetCmd = *f.autoPetCmd
		} else {
			autoPetCmd = BattleCommand{
				Action:         battleActionNormal,
				Side:           int8(tb.round),
				ActorID:        f.pet.ID,
				ActorPosition:  2,
				TargetPosition: 4,
				Confirmed:      1,
			}
		}
		autoPetCmd.Side = int8(tb.round)
		autoPetCmd.ActorID = f.pet.ID
		autoPetCmd.ActorPosition = 2
	}
	sess := f.session
	tb.mu.Unlock()

	if !needPlayer && !needPet {
		return
	}

	if needPlayer {
		sess.SessionLock()
		if sess.IsClosed() || sess.Player() == nil || sess.BattleState().Battle == nil || sess.BattleState().Battle.team != tb {
			sess.SessionUnlock()
			return
		}
		tb.env.applyAutoConfigForTeamFighterLocked(sess, tb, &autoCmd)
		sub := tb.env.buildBattleSubmittedCommandLocked(sess, autoCmd)
		sub.isAuto = true
		sub.fromServerTimer = true
		sess.SessionUnlock()
		tb.SubmitPlayerCommand(sess, sub)
	}
	if needPet {
		tb.SubmitPetCommand(sess, &battleSubmittedCommand{cmd: autoPetCmd, isAuto: true, fromServerTimer: true})
	}
}

func (tb *TeamBattle) SubmitPlayerCommand(sess Session, sub *battleSubmittedCommand) {
	if tb == nil || sess == nil || sub == nil {
		return
	}

	var out []battleOutboundPacket
	var finishedOutcome int8
	var participants []*teamFighter
	var fledFighter *teamFighter

	tb.mu.Lock()
	if tb.finished {
		tb.mu.Unlock()
		return
	}
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil || f.fled || f.disconnected {
		tb.mu.Unlock()
		return
	}

	if isBattleFleeAction(sub.cmd.Action) {
		f.stopAutoTimer()
		if !rollBattleFleeSuccess(f.player) {
			if tb.pendingEnd || tb.awaitingAck {
				if sess != nil {
					out = append(out, battleOutboundPacket{
						dst: sess,
						pkt: newSystemNoticePacket("逃跑失败！"),
					})
				}
				tb.mu.Unlock()
				flushBattleOutboundPackets(out)
				return
			}
			if f.hp <= 0 && sess != nil {
				out = append(out, battleOutboundPacket{
					dst: sess,
					pkt: newSystemNoticePacket("逃跑失败！"),
				})
			}
			f.needTurnReopen = false
			f.autoBattle = false
			f.restoreClientAuto = false
			f.preserveRestoredPetAuto = false
			f.autoCmd = nil
			f.autoPetCmd = nil
			if f.pendingCmd != nil {
				tb.mu.Unlock()
				flushBattleOutboundPackets(out)
				return
			}
			f.pendingCmd = &battleSubmittedCommand{
				cmd: BattleCommand{
					Action:        battleActionClientFlee,
					Side:          int8(tb.round),
					ActorID:       f.charID,
					ActorPosition: 1,
					Confirmed:     1,
					Manual:        true,
				},
			}
			tb.emitAllLocked(&out, newBattleReadyPacket(f.charID))
			if f.hp > 0 && f.pet != nil && f.pet.HP > 0 && f.pendingPetCmd == nil {
				targetID := int32(0)
				if enemy := tb.firstLivingEnemyLocked(); enemy != nil {
					targetID = enemy.ID
				}
				f.pendingPetCmd = &battleSubmittedCommand{
					cmd: BattleCommand{
						Action:         battleActionNormal,
						Side:           int8(tb.round),
						ActorID:        f.pet.ID,
						ActorPosition:  2,
						TargetID:       targetID,
						TargetPosition: 4,
						Confirmed:      1,
					},
				}
				tb.emitAllLocked(&out, newBattleReadyPacket(f.pet.ID))
			}
			if tb.allLivingReadyLocked() {
				tb.resolveRoundLocked(&out)
			}
			toggleSyncs := tb.drainPendingToggleSyncsLocked()
			tb.mu.Unlock()
			flushBattleOutboundPackets(out)
			flushPendingToggleSyncs(toggleSyncs)
			return
		}
		if f.charID == tb.leaderID {
			finishedOutcome = BattleOutcomeFled
			participants = tb.finishLocked(&out, BattleOutcomeFled)
			tb.mu.Unlock()
			flushBattleOutboundPackets(out)
			tb.postFinishRewardAndCleanup(finishedOutcome, participants)
			return
		}

		f.fled = true
		f.autoBattle = false
		f.restoreClientAuto = false
		f.preserveRestoredPetAuto = false
		f.autoCmd = nil
		f.autoPetCmd = nil
		f.pendingCmd = nil
		f.pendingPetCmd = nil
		fledFighter = f
		out = append(out, battleOutboundPacket{dst: sess, pkt: newBattleFinishPacket(f.charID)})

		active := tb.activeFightersLocked()
		if len(active) == 0 {
			finishedOutcome = BattleOutcomeFled
			participants = tb.finishLocked(&out, BattleOutcomeFled)
			tb.mu.Unlock()
			flushBattleOutboundPackets(out)
			tb.releaseSingleFighterSession(fledFighter)
			tb.postFinishRewardAndCleanup(finishedOutcome, participants)
			return
		}
		appendSpectatorPacket(&out, tb.spectators, newBattleUnitFledPacket(f.charID))
		if f.pet != nil {
			tb.emitAllLocked(&out, newBattleUnitFledPacket(f.pet.ID))
		}
		if tb.awaitingAck {
			allAcked := true
			for _, af := range active {
				if !af.ackReceived {
					allAcked = false
					break
				}
			}
			if allAcked {
				tb.stopAckTimerLocked()
				tb.awaitingAck = false
				if tb.pendingEnd {
					finishedOutcome = tb.outcome
					participants = tb.finishLocked(&out, finishedOutcome)
					tb.mu.Unlock()
					flushBattleOutboundPackets(out)
					tb.releaseSingleFighterSession(fledFighter)
					tb.postFinishRewardAndCleanup(finishedOutcome, participants)
					return
				}
				tb.advanceRoundLocked(&out)
			}
		} else if !tb.pendingEnd && tb.allLivingReadyLocked() {
			tb.resolveRoundLocked(&out)
		}
		toggleSyncs := tb.drainPendingToggleSyncsLocked()
		tb.mu.Unlock()
		flushBattleOutboundPackets(out)
		flushPendingToggleSyncs(toggleSyncs)
		tb.releaseSingleFighterSession(fledFighter)
		return
	}

	if tb.pendingEnd {
		tb.mu.Unlock()
		return
	}

	cmd := sub.cmd
	if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill) &&
		(cmd.TargetID == f.charID || cmd.TargetID == 0) {
		if enemy := tb.firstLivingEnemyLocked(); enemy != nil {
			cmd.TargetID = enemy.ID
			cmd.TargetPosition = 4
		}
	}
	sub.cmd = cmd

	if tb.awaitingAck {
		// 动画播放期间在自动设定窗口修改配置时保留新指令到下一回合生效
		if sub.isAuto {
			if !sub.fromServerTimer && f.restoreClientAuto && f.session != nil && !f.session.IsClosed() {
				f.restoreClientAuto = false
				out = append(out, battleOutboundPacket{dst: f.session, pkt: newBattleShowAutoBoxPacket()})
			}
			if f.hp > 0 {
				f.autoBattle = true
				cp := cmd
				f.autoCmd = &cp
			}
		}
		tb.mu.Unlock()
		flushBattleOutboundPackets(out)
		return
	}

	if sub.isAuto && !sub.fromServerTimer && f.restoreClientAuto && f.session != nil && !f.session.IsClosed() {
		f.restoreClientAuto = false
		out = append(out, battleOutboundPacket{dst: f.session, pkt: newBattleShowAutoBoxPacket()})
	}

	if f.hp <= 0 {
		if sub.isAuto {
			f.autoBattle = true
			cp := cmd
			f.autoCmd = &cp
		} else if cmd.Manual {
			f.stopAutoTimer()
			f.autoBattle = false
			f.restoreClientAuto = false
			f.preserveRestoredPetAuto = false
			f.autoCmd = nil
			f.autoPetCmd = nil
		}
		tb.mu.Unlock()
		flushBattleOutboundPackets(out)
		return
	}

	f.needTurnReopen = false
	if f.pendingCmd != nil {
		if sub.isAuto {
			f.autoBattle = true
			cp := cmd
			f.autoCmd = &cp
			f.pendingCmd = sub
			if tb.allLivingReadyLocked() {
				tb.resolveRoundLocked(&out)
			}
			toggleSyncs := tb.drainPendingToggleSyncsLocked()
			tb.mu.Unlock()
			flushBattleOutboundPackets(out)
			flushPendingToggleSyncs(toggleSyncs)
			return
		}
		tb.mu.Unlock()
		flushBattleOutboundPackets(out)
		return
	}

	if sub.isAuto {
		f.autoBattle = true
		cp := cmd
		f.autoCmd = &cp
	} else if cmd.Manual {
		f.stopAutoTimer()
		f.autoBattle = false
		f.restoreClientAuto = false
		f.preserveRestoredPetAuto = false
		f.autoCmd = nil
		f.autoPetCmd = nil
	}

	f.pendingCmd = sub
	tb.emitAllLocked(&out, newBattleReadyPacket(f.charID))

	if tb.allLivingReadyLocked() {
		tb.resolveRoundLocked(&out)
	}
	toggleSyncs := tb.drainPendingToggleSyncsLocked()
	tb.mu.Unlock()

	flushBattleOutboundPackets(out)
	flushPendingToggleSyncs(toggleSyncs)
}

// SubmitPetCommand 提交组队战斗中出战宠物的回合指令
func (tb *TeamBattle) SubmitPetCommand(sess Session, sub *battleSubmittedCommand) {
	if tb == nil || sess == nil || sub == nil {
		return
	}
	var out []battleOutboundPacket

	tb.mu.Lock()
	if tb.finished || tb.pendingEnd {
		tb.mu.Unlock()
		return
	}
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil || f.fled || f.disconnected || f.pet == nil {
		tb.mu.Unlock()
		return
	}

	cmd := sub.cmd
	if sub.isAuto && !sub.fromServerTimer && f.preserveRestoredPetAuto {
		f.preserveRestoredPetAuto = false
		restorePetAutoCmdIfClientReset(&cmd, f.autoPetCmd)
		sub.cmd = cmd
	}
	if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill || cmd.Action == 0) &&
		!shouldSkipPetEnemyTargetRewrite(cmd) &&
		(cmd.TargetID == f.charID || cmd.TargetID == f.pet.ID || cmd.TargetID == 0) {
		if enemy := tb.firstLivingEnemyLocked(); enemy != nil {
			cmd.TargetID = enemy.ID
			cmd.TargetPosition = 4
		}
	}
	cmd.ActorID = f.pet.ID
	cmd.ActorPosition = 2
	sub.cmd = cmd

	if tb.awaitingAck {
		if sub.isAuto {
			if !sub.fromServerTimer && f.restoreClientAuto && f.session != nil && !f.session.IsClosed() {
				f.restoreClientAuto = false
				out = append(out, battleOutboundPacket{dst: f.session, pkt: newBattleShowAutoBoxPacket()})
			}
			if f.hp > 0 {
				f.autoBattle = true
				cp := cmd
				f.autoPetCmd = &cp
			}
		}
		tb.mu.Unlock()
		flushBattleOutboundPackets(out)
		return
	}

	if sub.isAuto && !sub.fromServerTimer && f.restoreClientAuto && f.session != nil && !f.session.IsClosed() {
		f.restoreClientAuto = false
		out = append(out, battleOutboundPacket{dst: f.session, pkt: newBattleShowAutoBoxPacket()})
	}

	f.needTurnReopen = false
	if sub.isAuto {
		f.autoBattle = true
		cp := cmd
		f.autoPetCmd = &cp
	} else if cmd.Manual {
		f.stopAutoTimer()
		f.autoBattle = false
		f.restoreClientAuto = false
		f.preserveRestoredPetAuto = false
		f.autoCmd = nil
		f.autoPetCmd = nil
	}
	wasReady := f.pendingPetCmd != nil
	f.pendingPetCmd = sub
	if !wasReady {
		tb.emitAllLocked(&out, newBattleReadyPacket(f.pet.ID))
	}

	if tb.allLivingReadyLocked() {
		tb.resolveRoundLocked(&out)
	}
	toggleSyncs := tb.drainPendingToggleSyncsLocked()
	tb.mu.Unlock()

	flushBattleOutboundPackets(out)
	flushPendingToggleSyncs(toggleSyncs)
}

func (tb *TeamBattle) buildRevivedFighterAttackCmdLocked(f *teamFighter) *battleSubmittedCommand {
	if f == nil {
		return nil
	}
	enemy := tb.firstLivingEnemyLocked()
	if enemy == nil {
		return nil
	}
	cmd := BattleCommand{
		Action:         battleActionNormal,
		Side:           int8(tb.round),
		ActorID:        f.charID,
		ActorPosition:  1,
		TargetID:       enemy.ID,
		TargetPosition: 4,
		Confirmed:      1,
	}
	if f.autoBattle && f.autoCmd != nil && f.autoCmd.Action == battleActionSkill && f.autoCmd.SkillID > 0 {
		if logic := config.GetSkillLogicByID(f.autoCmd.SkillID); logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.Scope == config.SkillScopeEnemy {
			cmd.Action = battleActionSkill
			cmd.SkillID = logic.ClientID
			skillLvl := int16(1)
			if f.player != nil {
				f.player.RLock()
				if f.player.Skills.Skills != nil {
					if sk, ok := f.player.Skills.Skills[logic.ClientID]; ok && sk != nil && sk.Level > 0 {
						skillLvl = sk.Level
					}
				}
				f.player.RUnlock()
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

func (tb *TeamBattle) buildRevivedPetAttackCmdLocked(f *teamFighter) *battleSubmittedCommand {
	if f == nil || f.pet == nil {
		return nil
	}
	enemy := tb.firstLivingEnemyLocked()
	if enemy == nil {
		return nil
	}
	return &battleSubmittedCommand{
		cmd: BattleCommand{
			Action:         battleActionNormal,
			Side:           int8(tb.round),
			ActorID:        f.pet.ID,
			ActorPosition:  2,
			TargetID:       enemy.ID,
			TargetPosition: 4,
			Confirmed:      1,
		},
		isAuto: true,
	}
}

func (tb *TeamBattle) tickStartOfRoundPeriodicBuffsLocked(out *[]battleOutboundPacket) {
	var startEffects []BattleEffect
	for _, f := range tb.activeFightersLocked() {
		if f.hp > 0 && len(f.buffs) > 0 {
			prevHP := f.hp
			startEffects = append(startEffects, tickBuffsStartOfRound(&f.buffs, buffTickOptions{
				UnitID:          f.charID,
				HP:              &f.hp,
				MaxHP:           f.maxHP,
				MP:              &f.mp,
				MaxMP:           f.maxMP,
				AllowTypedRegen: true,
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
				AllowTypedRegen: true,
			})...)
		}
	}
	for i := range tb.enemies {
		if tb.enemies[i].HP <= 0 || len(tb.enemies[i].Buffs) == 0 {
			continue
		}
		startEffects = append(startEffects, tickBuffsStartOfRound(&tb.enemies[i].Buffs, buffTickOptions{
			UnitID:          tb.enemies[i].ID,
			HP:              &tb.enemies[i].HP,
			MaxHP:           tb.enemies[i].MaxHP,
			SkipEffectRegen: true,
		})...)
	}
	if len(startEffects) == 0 {
		return
	}
	var tickActorID int32
	for _, af := range tb.activeFightersLocked() {
		tickActorID = af.charID
		break
	}
	if tickActorID == 0 && len(tb.fighters) > 0 && tb.fighters[0] != nil {
		tickActorID = tb.fighters[0].charID
	}
	if tickActorID != 0 {
		tb.emitActionWithEffectsLocked(
			out, tickActorID, battleActionClientInstant, 0, 0, 0, "状态结算", startEffects...,
		)
	}
}

func (tb *TeamBattle) resolveRoundLocked(out *[]battleOutboundPacket) {
	tb.manualTurnCtrl.stopLocked()
	tb.roundActionCount = 0
	tb.roundSync.reset()
	for _, f := range tb.fighters {
		f.stopAutoTimer()
		f.defending = false
		f.guardTargetID = 0
		f.diedThisRound = false
		f.needTurnReopen = false
		if f.pet != nil {
			f.pet.defending = false
			f.pet.guardTargetID = 0
		}
	}

	tb.tickStartOfRoundPeriodicBuffsLocked(out)

	fighterActed := make(map[*teamFighter]bool, len(tb.fighters))
	petActed := make(map[*battlePetCombatant]bool, len(tb.fighters))

	if !tb.allEnemiesDeadLocked() && !tb.allPlayersDeadLocked() {
		// 护卫在回合伤害结算前建立保护关系（支持队友或宠物护卫任一己方存活单位，被冰冻或昏睡跳过）
		for _, f := range tb.activeFightersLocked() {
			if f.hp > 0 && f.pendingCmd != nil && f.pendingCmd.cmd.Action == battleActionGuard {
				fighterActed[f] = true
				if isIncapacitatedBuffs(f.buffs) {
					f.pendingCmd = nil
					tb.emitActionWithEffectsLocked(
						out, f.charID, battleActionClientInstant, 0, 0, 0, incapacitatedActionName(f.buffs),
						actionMarkerBattleEffect(f.charID),
					)
				} else {
					targetID := f.pendingCmd.cmd.TargetID
					if targetID != f.charID && tb.isLivingAllyUnitLocked(targetID) {
						f.guardTargetID = targetID
					}
					f.pendingCmd = nil
				}
			}
			if f.pet != nil && f.pet.HP > 0 && f.pendingPetCmd != nil && f.pendingPetCmd.cmd.Action == battleActionGuard {
				if isIncapacitatedBuffs(f.pet.Buffs) {
					petActed[f.pet] = true
					f.pendingPetCmd = nil
					tb.emitActionWithEffectsLocked(
						out, f.pet.ID, battleActionClientInstant, 0, 0, 0, incapacitatedActionName(f.pet.Buffs),
						actionMarkerBattleEffect(f.pet.ID),
					)
				} else if isCharmedActionActive(f.pet.Buffs) {
					// 被魅惑的宠物无视主人护卫指令
				} else {
					petActed[f.pet] = true
					targetID := f.pendingPetCmd.cmd.TargetID
					if targetID == 0 || targetID == f.pet.ID {
						targetID = f.charID
					}
					if targetID != f.pet.ID && tb.isLivingAllyUnitLocked(targetID) {
						f.pet.guardTargetID = targetID
					}
					f.pendingPetCmd = nil
				}
			}
		}

		// 防御在双方攻击前立即生效并播放姿态与飘字
		for _, f := range tb.activeFightersLocked() {
			if f.hp > 0 && f.pendingCmd != nil && f.pendingCmd.cmd.Action == battleActionDefend && !isIncapacitatedBuffs(f.buffs) {
				f.defending = true
				fighterActed[f] = true
				f.sp = clampInt16(int32(f.sp)+int32(defaultBattleDefendSPGain), 0, int32(f.maxSP))
				tb.emitActionWithEffectsLocked(
					out, f.charID, battleActionClientFloat, 0, 0, 0, "防御",
					defendBattleEffect(f.charID, defaultBattleDefendSPGain),
				)
				f.pendingCmd = nil
			}
			if f.pet != nil && f.pet.HP > 0 && f.pendingPetCmd != nil && f.pendingPetCmd.cmd.Action == battleActionDefend && !isIncapacitatedBuffs(f.pet.Buffs) && !isCharmedActionActive(f.pet.Buffs) {
				f.pet.defending = true
				petActed[f.pet] = true
				tb.emitActionWithEffectsLocked(
					out, f.pet.ID, battleActionClientFloat, 0, 0, 0, "防御",
					defendBattleEffect(f.pet.ID, 0),
				)
				f.pendingPetCmd = nil
			}
		}
	}

	type teamActionEntry struct {
		kind     int // 0 人物，1 宠物，2 敌方
		fighter  *teamFighter
		enemyIdx int
		speed    int32
		pos      int16
	}
	entries := make([]teamActionEntry, 0, len(tb.fighters)*2+len(tb.enemies))
	if !tb.allEnemiesDeadLocked() && !tb.allPlayersDeadLocked() {
		for _, f := range tb.activeFightersLocked() {
			if f.hp > 0 && f.pendingCmd != nil {
				entries = append(entries, teamActionEntry{kind: 0, fighter: f, speed: effectiveBattleSpeed(int32(f.speed), f.buffs), pos: f.position})
			}
			if f.pet != nil && f.pet.HP > 0 && f.pendingPetCmd != nil {
				entries = append(entries, teamActionEntry{kind: 1, fighter: f, speed: effectiveBattleSpeed(int32(f.pet.Stats.Speed), f.pet.Buffs), pos: f.pet.Position})
			}
		}
		for i := range tb.enemies {
			if tb.enemies[i].HP > 0 {
				entries = append(entries, teamActionEntry{kind: 2, enemyIdx: i, speed: effectiveBattleSpeed(int32(tb.enemies[i].Speed), tb.enemies[i].Buffs), pos: tb.enemies[i].Position})
			}
		}
	}
	currentTeamEntrySpeed := func(entry teamActionEntry) int32 {
		switch entry.kind {
		case 0:
			return effectiveBattleSpeed(int32(entry.fighter.speed), entry.fighter.buffs)
		case 1:
			if entry.fighter.pet == nil {
				return 0
			}
			return effectiveBattleSpeed(int32(entry.fighter.pet.Stats.Speed), entry.fighter.pet.Buffs)
		default:
			return effectiveBattleSpeed(int32(tb.enemies[entry.enemyIdx].Speed), tb.enemies[entry.enemyIdx].Buffs)
		}
	}

	type teamRevivedActor struct {
		fighter *teamFighter
		isPet   bool
	}
	var immediateRevived []teamRevivedActor
	queuedReviveFighter := make(map[*teamFighter]bool)
	queuedRevivePet := make(map[*battlePetCombatant]bool)

	snapshotDeadAllies := func() (map[*teamFighter]bool, map[*battlePetCombatant]bool) {
		deadF := make(map[*teamFighter]bool)
		deadP := make(map[*battlePetCombatant]bool)
		for _, af := range tb.activeFightersLocked() {
			if af.hp <= 0 {
				deadF[af] = true
			}
			if af.pet != nil && af.pet.HP <= 0 {
				deadP[af.pet] = true
			}
		}
		return deadF, deadP
	}
	enqueueRevivedAllies := func(deadF map[*teamFighter]bool, deadP map[*battlePetCombatant]bool) {
		for _, af := range tb.activeFightersLocked() {
			if deadF[af] && af.hp > 0 && !fighterActed[af] && !queuedReviveFighter[af] {
				queuedReviveFighter[af] = true
				immediateRevived = append(immediateRevived, teamRevivedActor{fighter: af, isPet: false})
			}
			if af.pet != nil && deadP[af.pet] && af.pet.HP > 0 && !petActed[af.pet] && !queuedRevivePet[af.pet] {
				queuedRevivePet[af.pet] = true
				immediateRevived = append(immediateRevived, teamRevivedActor{fighter: af, isPet: true})
			}
		}
	}

	// 优先执行刚被复活且本回合尚未出手的友方单位（复用复活者速度位），其次按实时速度执行其余存活单位
	acted := make([]bool, len(entries))
	enemyActionIdx := 0
	for {
		var (
			f          *teamFighter
			entryKind  int
			enemyIdx   int
			fromRevive bool
		)
		if len(immediateRevived) > 0 {
			rv := immediateRevived[0]
			immediateRevived = immediateRevived[1:]
			f = rv.fighter
			fromRevive = true
			if rv.isPet {
				entryKind = 1
			} else {
				entryKind = 0
			}
		} else {
			nextIdx := -1
			var bestSpeed int32
			for idx, entry := range entries {
				if acted[idx] {
					continue
				}
				eligible := false
				switch entry.kind {
				case 0:
					eligible = !fighterActed[entry.fighter] && entry.fighter.hp > 0 && entry.fighter.pendingCmd != nil
				case 1:
					eligible = entry.fighter.pet != nil && !petActed[entry.fighter.pet] && entry.fighter.pet.HP > 0 && entry.fighter.pendingPetCmd != nil
				case 2:
					eligible = !tb.allPlayersDeadLocked() && tb.enemies[entry.enemyIdx].HP > 0
				}
				if !eligible {
					continue
				}
				spd := currentTeamEntrySpeed(entry)
				if nextIdx < 0 ||
					spd > bestSpeed ||
					(spd == bestSpeed && entry.kind < entries[nextIdx].kind) ||
					(spd == bestSpeed && entry.kind == entries[nextIdx].kind && entry.pos < entries[nextIdx].pos) {
					nextIdx = idx
					bestSpeed = spd
				}
			}
			if nextIdx < 0 {
				break
			}
			acted[nextIdx] = true
			entry := entries[nextIdx]
			entryKind = entry.kind
			f = entry.fighter
			enemyIdx = entry.enemyIdx
		}

		if entryKind == 2 {
			if tb.allPlayersDeadLocked() || tb.enemies[enemyIdx].HP <= 0 {
				continue
			}
			tb.executeSingleEnemyActionLocked(out, &tb.enemies[enemyIdx], enemyActionIdx)
			enemyActionIdx++
			continue
		}

		enemiesDead := tb.allEnemiesDeadLocked()
		if entryKind == 1 {
			if f.pet == nil || f.pet.HP <= 0 || petActed[f.pet] {
				continue
			}
			sub := f.pendingPetCmd
			f.pendingPetCmd = nil
			if sub == nil && fromRevive && !enemiesDead {
				sub = tb.buildRevivedPetAttackCmdLocked(f)
			}
			if sub == nil {
				continue
			}
			if enemiesDead {
				if !shouldExecuteActionAfterAllEnemiesDead(sub.cmd, sub.logic) || isIncapacitatedBuffs(f.pet.Buffs) || isCharmedActionActive(f.pet.Buffs) {
					refundSubmittedBattleConsumable(f.session, sub, out)
					continue
				}
				if sub.cmd.Action == battleActionSkill && !canCastAllySkillPostVictory(sub.logic, f.pet.MP, f.pet.Cooldowns, f.pet, nil, nil) {
					continue
				}
			}
			petActed[f.pet] = true
			deadF, deadP := snapshotDeadAllies()
			tb.executePetCommandLocked(out, f, sub)
			enqueueRevivedAllies(deadF, deadP)
			continue
		}

		if f.hp <= 0 || fighterActed[f] {
			continue
		}
		sub := f.pendingCmd
		f.pendingCmd = nil
		if sub == nil && fromRevive && !enemiesDead {
			sub = tb.buildRevivedFighterAttackCmdLocked(f)
		}
		if sub == nil {
			continue
		}
		if enemiesDead {
			if !shouldExecuteActionAfterAllEnemiesDead(sub.cmd, sub.logic) || isIncapacitatedBuffs(f.buffs) {
				refundSubmittedBattleConsumable(f.session, sub, out)
				continue
			}
			if sub.cmd.Action == battleActionSkill && !canCastAllySkillPostVictory(sub.logic, f.mp, f.cooldowns, f.pet, f.player, f.fabaoCastCounts) {
				continue
			}
		}
		fighterActed[f] = true
		deadF, deadP := snapshotDeadAllies()
		tb.executeFighterCommandLocked(out, f, sub)
		enqueueRevivedAllies(deadF, deadP)
	}
	for _, f := range tb.fighters {
		if f != nil {
			refundSubmittedBattleConsumable(f.session, f.pendingCmd, out)
			refundSubmittedBattleConsumable(f.session, f.pendingPetCmd, out)
			f.pendingCmd = nil
			f.pendingPetCmd = nil
		}
	}

	if !tb.allEnemiesDeadLocked() && !tb.allPlayersDeadLocked() {
		tb.tickEndOfTurnBuffsLocked(out)
	}

	outcome := BattleOutcomeContinue
	if tb.allEnemiesDeadLocked() {
		outcome = BattleOutcomeVictory
	} else if tb.allPlayersDeadLocked() {
		outcome = BattleOutcomeDefeat
	}
	if outcome != BattleOutcomeContinue {
		tb.pendingEnd = true
		tb.outcome = outcome
	}

	for _, f := range tb.fighters {
		f.ackReceived = false
		if f.diedThisRound {
			tb.markFighterClientAutoRestoreOnDeathLocked(f)
		}
	}
	var fallbackActorID int32
	for _, af := range tb.activeFightersLocked() {
		fallbackActorID = af.charID
		break
	}
	if fallbackActorID == 0 && len(tb.fighters) > 0 && tb.fighters[0] != nil {
		fallbackActorID = tb.fighters[0].charID
	}
	if actorID, syncEffects, ok := tb.roundSync.buildRoundEndBarrier(fallbackActorID); ok {
		tb.emitRawSyncActionLocked(out, actorID, syncEffects...)
	}
	tb.emitAllLocked(out, newBattleRoundPlayPacket(tb.round))
	tb.awaitingAck = true
	tb.scheduleAckTimeoutLocked(tb.round)
}

func (tb *TeamBattle) isLivingAllyUnitLocked(unitID int32) bool {
	if unitID <= 0 {
		return false
	}
	for _, f := range tb.activeFightersLocked() {
		if f.charID == unitID && f.hp > 0 {
			return true
		}
		if f.pet != nil && f.pet.ID == unitID && f.pet.HP > 0 {
			return true
		}
	}
	return false
}

type teamGuardRef struct {
	unitID  int32
	hp      *int32
	fighter *teamFighter
	pet     *battlePetCombatant
}

func (tb *TeamBattle) applyTeamFighterDamageLocked(target *teamFighter, dmg int32, applyLowHP, grantHitSP bool) []BattleEffect {
	if target == nil {
		return nil
	}
	prevHP := target.hp
	effects := applyBattleDamageToPlayer(dmg, playerDamageOptions{
		TargetID:     target.charID,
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
		effects = append(effects, clearNonPermanentBuffs(target.charID, &target.buffs)...)
	} else if target.hp > 0 {
		effects = append(effects, wakeSleepingBuffs(target.charID, &target.buffs)...)
	}
	return effects
}

func (tb *TeamBattle) applyTeamGuardDamageLocked(guard teamGuardRef, guardDmg int32) []BattleEffect {
	if guard.fighter != nil {
		return tb.applyTeamFighterDamageLocked(guard.fighter, guardDmg, true, true)
	}
	if guard.pet != nil {
		return applyBattleDamageToPetWithBuffs(guard.pet, guardDmg)
	}
	if guard.hp == nil {
		return nil
	}
	return applyBattleDamageToPet(guard.unitID, guard.hp, guardDmg)
}

// findActiveGuardForTargetLocked 查找正在护卫目标且存活未冰冻的己方单位（队友或宠物）
func (tb *TeamBattle) findActiveGuardForTargetLocked(targetID int32, hitIndex int, breakGuardAfterFirst bool) (teamGuardRef, bool) {
	return tb.findActiveGuardForTargetWithExclusionsLocked(targetID, hitIndex, breakGuardAfterFirst, false, nil)
}

func (tb *TeamBattle) findActiveGuardForTargetWithExclusionsLocked(
	targetID int32,
	hitIndex int,
	breakGuardAfterFirst bool,
	isGroupAttack bool,
	hitTargets map[int32]bool,
) (teamGuardRef, bool) {
	active := tb.activeFightersLocked()
	candidates := make([]battleGuardCandidate, 0, len(active))
	for _, f := range active {
		candidates = append(candidates, battleGuardCandidate{
			unitID:        f.charID,
			hp:            &f.hp,
			guardTargetID: &f.guardTargetID,
			buffs:         f.buffs,
			pet:           f.pet,
			ref:           f,
		})
	}
	gid, ghp, ownerRef, found := findActiveBattleGuard(candidates, targetID, hitIndex, breakGuardAfterFirst, isGroupAttack, hitTargets)
	if !found {
		return teamGuardRef{}, false
	}
	owner, _ := ownerRef.(*teamFighter)
	var guardPet *battlePetCombatant
	if owner == nil {
		for _, f := range active {
			if f.pet != nil && f.pet.ID == gid {
				guardPet = f.pet
				break
			}
		}
	}
	return teamGuardRef{unitID: gid, hp: ghp, fighter: owner, pet: guardPet}, true
}

// emitGuardInterceptLocked 在组队战受击瞬间下发护卫者冲到目标身前格挡的同步动作
func (tb *TeamBattle) emitGuardInterceptLocked(out *[]battleOutboundPacket, guardID, targetID int32) {
	if guardID <= 0 || targetID <= 0 {
		return
	}
	tb.emitActionWithEffectsLocked(
		out, guardID, battleActionClientInstant, 2, targetID, 0, "护卫",
		guardBlockBattleEffects(guardID, targetID)...,
	)
}

// ApplyGuardedMultiHitSkillLocked 组队战中执行支持护卫挡首段、后续无视护卫与防御的多段连击
func (tb *TeamBattle) ApplyGuardedMultiHitSkillLocked(
	out *[]battleOutboundPacket,
	attackerID int32,
	logic *config.SkillLogic,
	caster config.BattleStats,
	target *teamFighter,
	skillLevel int32,
) {
	if target == nil || logic == nil || len(logic.HitRates) == 0 {
		return
	}
	isMagical := logic.Formula.EffectType != config.EffectTypePhysicalDamage
	for hitIdx := range logic.HitRates {
		if target.hp <= 0 {
			break
		}
		guard, guarded := tb.findActiveGuardForTargetLocked(target.charID, hitIdx, logic.BreakGuardAfterFirstHit)
		defenderStats := target.toCombatStats(isMagical)
		hit, stepTargetEffect := calcMultiHitStepDamage(logic, hitIdx, caster, defenderStats, skillLevel)
		var stepEffects []BattleEffect
		var stepMagicTargets []*teamFighter
		if hit.IsDodged {
			stepEffects = append(stepEffects, textBattleEffect(target.charID, "闪避"))
		} else {
			ignoreDef := hitIdx > 0 && logic.BreakGuardAfterFirstHit
			targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, target.defending, guarded && guard.hp != nil, ignoreDef)
			stepEffects = append(stepEffects, tb.applyTeamFighterDamageLocked(target, targetDmg, false, true)...)
			if isMagical {
				stepMagicTargets = append(stepMagicTargets, target)
			}
			if !ignoreDef && guarded && guard.hp != nil {
				tb.emitGuardInterceptLocked(out, guard.unitID, target.charID)
				stepEffects = append(stepEffects, tb.applyTeamGuardDamageLocked(guard, guardDmg)...)
				if isMagical && guard.fighter != nil && guard.fighter.charID != target.charID {
					stepMagicTargets = append(stepMagicTargets, guard.fighter)
				}
			}
		}
		tb.emitActionWithEffectsLocked(
			out, attackerID, battleActionSkill, logic.ClientAttackerEffect(), target.charID, stepTargetEffect, logic.Name, stepEffects...,
		)
		for _, defender := range stepMagicTargets {
			if defender == nil || defender.hp <= 0 {
				continue
			}
			if healAmt, healName, healVis, triggered := tryTriggerMagicDamageHeal(defender.player, nil, defender.buffs, &defender.hp, defender.maxHP); triggered {
				tb.emitActionWithEffectsLocked(
					out, defender.charID, battleActionSkill, 0, defender.charID, healVis, healName, healingBattleEffect(defender.charID, healAmt),
				)
			}
		}
	}
}

// applyGuardedMultiHitSkillOnPetLocked 组队战中对宠物目标执行支持护卫挡首段的多段连击
func (tb *TeamBattle) applyGuardedMultiHitSkillOnPetLocked(
	out *[]battleOutboundPacket,
	attackerID int32,
	logic *config.SkillLogic,
	caster config.BattleStats,
	target *battlePetCombatant,
	skillLevel int32,
) {
	if target == nil || logic == nil || len(logic.HitRates) == 0 {
		return
	}
	isMagical := logic.Formula.EffectType != config.EffectTypePhysicalDamage
	for hitIdx := range logic.HitRates {
		if target.HP <= 0 {
			break
		}
		guard, guarded := tb.findActiveGuardForTargetLocked(target.ID, hitIdx, logic.BreakGuardAfterFirstHit)
		defenderStats := buildPetConfigBattleStats(target, isMagical)
		hit, stepTargetEffect := calcMultiHitStepDamage(logic, hitIdx, caster, defenderStats, skillLevel)
		var stepEffects []BattleEffect
		var stepMagicTargets []*teamFighter
		if hit.IsDodged {
			stepEffects = append(stepEffects, textBattleEffect(target.ID, "闪避"))
		} else {
			ignoreDef := hitIdx > 0 && logic.BreakGuardAfterFirstHit
			targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, target.defending, guarded && guard.hp != nil, ignoreDef)
			stepEffects = append(stepEffects, applyBattleDamageToPetWithBuffs(target, targetDmg)...)
			if !ignoreDef && guarded && guard.hp != nil {
				tb.emitGuardInterceptLocked(out, guard.unitID, target.ID)
				stepEffects = append(stepEffects, tb.applyTeamGuardDamageLocked(guard, guardDmg)...)
				if isMagical && guard.fighter != nil {
					stepMagicTargets = append(stepMagicTargets, guard.fighter)
				}
			}
		}
		tb.emitActionWithEffectsLocked(
			out, attackerID, battleActionSkill, logic.ClientAttackerEffect(), target.ID, stepTargetEffect, logic.Name, stepEffects...,
		)
		for _, defender := range stepMagicTargets {
			if defender == nil || defender.hp <= 0 {
				continue
			}
			if healAmt, healName, healVis, triggered := tryTriggerMagicDamageHeal(defender.player, nil, defender.buffs, &defender.hp, defender.maxHP); triggered {
				tb.emitActionWithEffectsLocked(
					out, defender.charID, battleActionSkill, 0, defender.charID, healVis, healName, healingBattleEffect(defender.charID, healAmt),
				)
			}
		}
	}
}

// applyEnemyGroupOrSingleSkillLocked 组队战中执行怪物单体或群体攻击技能并按群攻波及规则判定护卫
func (tb *TeamBattle) applyEnemyGroupOrSingleSkillLocked(
	out *[]battleOutboundPacket,
	attackerID int32,
	logic *config.SkillLogic,
	caster config.BattleStats,
	primaryTargetID int32,
	isMagical bool,
) {
	if primaryTargetID == 0 || logic == nil {
		return
	}
	var primaryFighter *teamFighter
	var primaryPet *battlePetCombatant
	var candidates []config.BattleStats
	for _, f := range tb.activeFightersLocked() {
		if f.hp > 0 {
			if f.charID == primaryTargetID {
				primaryFighter = f
			}
			cs := f.toCombatStats(isMagical)
			applySkillElementResistToTarget(&cs, f.baseStats, logic.Element)
			candidates = append(candidates, cs)
		}
		if f.pet != nil && f.pet.HP > 0 {
			if f.pet.ID == primaryTargetID {
				primaryPet = f.pet
			}
			ps := buildPetConfigBattleStats(f.pet, isMagical)
			applySkillElementResistToTarget(&ps, petCombatantStatsSnap(f.pet), logic.Element)
			candidates = append(candidates, ps)
		}
	}
	if len(candidates) == 0 {
		return
	}
	// 多目标与随机技能先打乱候选队列，避免除主目标外总是按队伍顺序波及队长侧单位
	if (logic.TargetMode == config.SkillTargetMulti || logic.TargetMode == config.SkillTargetRandom) && len(candidates) > 1 {
		for i := len(candidates) - 1; i > 0; i-- {
			j := rollBattleEnemyTargetIntn(i + 1)
			candidates[i], candidates[j] = candidates[j], candidates[i]
		}
	}
	plan := logic.Execute(caster, 1, primaryTargetID, candidates)
	hitTargets := collectSkillHitTargetSet(plan.Hits, primaryTargetID)
	isGroupAttack := isGroupSkillAttack(logic, hitTargets)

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

	var effects []BattleEffect
	isMagicDamage := logic.Formula.EffectType == config.EffectTypeMagicalDamage
	var magicHitFighters []*teamFighter
	seenMagicFighter := make(map[int32]bool)
	recordMagicHit := func(tf *teamFighter) {
		if !isMagicDamage || tf == nil || seenMagicFighter[tf.charID] {
			return
		}
		seenMagicFighter[tf.charID] = true
		magicHitFighters = append(magicHitFighters, tf)
	}
	for _, hit := range plan.Hits {
		var ht *teamFighter
		var hpPet *battlePetCombatant
		for _, f := range tb.activeFightersLocked() {
			if f.charID == hit.TargetID {
				ht = f
				break
			}
			if f.pet != nil && f.pet.ID == hit.TargetID {
				hpPet = f.pet
				break
			}
		}
		if ht == nil && hpPet == nil {
			ht = primaryFighter
			hpPet = primaryPet
		}
		if hit.IsDodged {
			tid := primaryTargetID
			if ht != nil {
				tid = ht.charID
			} else if hpPet != nil {
				tid = hpPet.ID
			}
			effects = append(effects, textBattleEffect(tid, "闪避"))
			continue
		}
		if ht != nil {
			guard, guarded := tb.findActiveGuardForTargetWithExclusionsLocked(ht.charID, 0, false, isGroupAttack, hitTargets)
			defendedDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, ht.defending, guarded && guard.hp != nil, false)
			effects = append(effects, tb.applyTeamFighterDamageLocked(ht, defendedDmg, false, true)...)
			recordMagicHit(ht)
			if guarded && guard.hp != nil {
				recordGuardBlock(guard.unitID, ht.charID)
				effects = append(effects, tb.applyTeamGuardDamageLocked(guard, guardDmg)...)
				recordMagicHit(guard.fighter)
			}
			applyTianshuangPostHitDamageAndWeak(logic, attackerID, ht.charID, &ht.hp, ht.maxHP, &ht.buffs, 1, &effects)
			if dispEff, ok := tryDispelRandomPositiveBuffOnHit(logic, ht.charID, ht.hp, &ht.buffs); ok {
				effects = append(effects, dispEff)
			}
			if logic.Buff != nil && logic.Buff.BuffType == config.BuffTypeSpeedMod && logic.Scope == config.SkillScopeEnemy && ht.hp > 0 {
				if spdEff, ok := applySpeedDebuffToTarget(ht.charID, &ht.buffs, logic, logic.Name, 1); ok {
					effects = append(effects, spdEff)
				}
			}
			if logic.Buff != nil && logic.Buff.BuffType == config.BuffTypeDefenseMod && logic.Scope == config.SkillScopeEnemy && ht.hp > 0 {
				if defEff, ok := applyDefenseDebuffToTarget(ht.charID, &ht.buffs, logic, logic.Name, 1); ok {
					effects = append(effects, defEff)
				}
			}
		} else if hpPet != nil {
			guard, guarded := tb.findActiveGuardForTargetWithExclusionsLocked(hpPet.ID, 0, false, isGroupAttack, hitTargets)
			defendedDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, hpPet.defending, guarded && guard.hp != nil, false)
			effects = append(effects, applyBattleDamageToPetWithBuffs(hpPet, defendedDmg)...)
			if guarded && guard.hp != nil {
				recordGuardBlock(guard.unitID, hpPet.ID)
				effects = append(effects, tb.applyTeamGuardDamageLocked(guard, guardDmg)...)
				recordMagicHit(guard.fighter)
			}
			applyTianshuangPostHitDamageAndWeak(logic, attackerID, hpPet.ID, &hpPet.HP, hpPet.MaxHP, &hpPet.Buffs, 1, &effects)
			if dispEff, ok := tryDispelRandomPositiveBuffOnHit(logic, hpPet.ID, hpPet.HP, &hpPet.Buffs); ok {
				effects = append(effects, dispEff)
			}
			if logic.Buff != nil && logic.Buff.BuffType == config.BuffTypeSpeedMod && logic.Scope == config.SkillScopeEnemy && hpPet.HP > 0 {
				if spdEff, ok := applySpeedDebuffToTarget(hpPet.ID, &hpPet.Buffs, logic, logic.Name, 1); ok {
					effects = append(effects, spdEff)
				}
			}
			if logic.Buff != nil && logic.Buff.BuffType == config.BuffTypeDefenseMod && logic.Scope == config.SkillScopeEnemy && hpPet.HP > 0 {
				if defEff, ok := applyDefenseDebuffToTarget(hpPet.ID, &hpPet.Buffs, logic, logic.Name, 1); ok {
					effects = append(effects, defEff)
				}
			}
		}
	}

	for _, pair := range guardBlocks {
		tb.emitGuardInterceptLocked(out, pair.guardID, pair.targetID)
	}
	actionTarget := primaryTargetID
	if len(plan.Hits) > 0 && plan.Hits[0].TargetID != 0 {
		actionTarget = plan.Hits[0].TargetID
	}
	tb.emitActionWithEffectsLocked(
		out, attackerID, battleActionSkill, plan.AttackerEffect, actionTarget, plan.TargetEffect, logic.Name, effects...,
	)
	for _, defender := range magicHitFighters {
		if defender == nil || defender.hp <= 0 {
			continue
		}
		if healAmt, healName, healVis, triggered := tryTriggerMagicDamageHeal(defender.player, nil, defender.buffs, &defender.hp, defender.maxHP); triggered {
			tb.emitActionWithEffectsLocked(
				out, defender.charID, battleActionSkill, 0, defender.charID, healVis, healName, healingBattleEffect(defender.charID, healAmt),
			)
		}
	}
}

// applyTeamItemConsumableLocked 组队战中对指定己方角色或宠物执行回血、回蓝或复活丹结算
func (tb *TeamBattle) applyTeamItemConsumableLocked(out *[]battleOutboundPacket, actorID, requestedTargetID int32, actorHealRate float64, fallbackFighter *teamFighter, sub *battleSubmittedCommand) {
	if sub == nil || sub.itemName == "" {
		return
	}
	var (
		resolvedID    int32
		hpPtr         *int32
		maxHP         int32
		mpPtr         *int32
		maxMP         int32
		targetBuffs   *[]ActiveBuff
		targetFighter *teamFighter
		targetPet     *battlePetCombatant
	)
	for _, ally := range tb.activeFightersLocked() {
		if ally.charID == requestedTargetID {
			resolvedID = ally.charID
			hpPtr, maxHP = &ally.hp, ally.maxHP
			mpPtr, maxMP = &ally.mp, ally.maxMP
			targetBuffs = &ally.buffs
			targetFighter = ally
			break
		}
		if ally.pet != nil && ally.pet.ID == requestedTargetID {
			resolvedID = ally.pet.ID
			hpPtr, maxHP = &ally.pet.HP, ally.pet.MaxHP
			mpPtr, maxMP = &ally.pet.MP, ally.pet.MaxMP
			targetBuffs = &ally.pet.Buffs
			targetPet = ally.pet
			break
		}
	}
	if hpPtr == nil && sub.itemIsRevive {
		for _, ally := range tb.activeFightersLocked() {
			if ally.hp <= 0 {
				resolvedID = ally.charID
				hpPtr, maxHP = &ally.hp, ally.maxHP
				mpPtr, maxMP = &ally.mp, ally.maxMP
				targetBuffs = &ally.buffs
				targetFighter = ally
				break
			}
			if ally.pet != nil && ally.pet.HP <= 0 {
				resolvedID = ally.pet.ID
				hpPtr, maxHP = &ally.pet.HP, ally.pet.MaxHP
				mpPtr, maxMP = &ally.pet.MP, ally.pet.MaxMP
				targetBuffs = &ally.pet.Buffs
				targetPet = ally.pet
				break
			}
		}
	}
	if hpPtr == nil && fallbackFighter != nil {
		resolvedID = fallbackFighter.charID
		hpPtr, maxHP = &fallbackFighter.hp, fallbackFighter.maxHP
		mpPtr, maxMP = &fallbackFighter.mp, fallbackFighter.maxMP
		targetBuffs = &fallbackFighter.buffs
		targetFighter = fallbackFighter
	}
	if hpPtr == nil {
		return
	}
	targetHealRate := 0.0
	if targetFighter != nil {
		targetHealRate = targetFighter.baseStats.EquipEffects.HealBonusRate()
	}
	wasDead := *hpPtr <= 0
	effects := applyConsumableReviveOrRestoreEffects(resolvedID, hpPtr, maxHP, mpPtr, maxMP, targetBuffs, sub.itemHeal, sub.itemMana, sub.itemIsRevive, actorHealRate, targetHealRate)
	if sub.itemIsRevive && wasDead && *hpPtr > 0 {
		if targetFighter != nil {
			targetFighter.defending = false
			targetFighter.guardTargetID = 0
		} else if targetPet != nil {
			targetPet.defending = false
			targetPet.guardTargetID = 0
		}
	}
	actType, targetEff := resolveBattleConsumableActionVisual(sub.itemIsRevive, hasReviveBattleEffect(effects))
	tb.emitActionWithEffectsLocked(
		out, actorID, actType, 0, resolvedID, targetEff, sub.itemName,
		effects...,
	)
	if actType == battleActionSkill && fallbackFighter != nil {
		var ownPetID int32
		if fallbackFighter.pet != nil {
			ownPetID = fallbackFighter.pet.ID
		}
		if unlocks := collectSameOwnerUnlockEffects(actorID, fallbackFighter.charID, ownPetID, effects); len(unlocks) > 0 {
			tb.emitActionWithEffectsLocked(out, 0, battleActionClientFloat, 0, 0, 0, sub.itemName, unlocks...)
		}
	}
}

// executePetCommandLocked 执行组队战中出战宠物的单回合指令
// pickTeamPetAutoReviveTargetLocked 宠物自动复活优先拉起倒地主人，其次拉起其他倒地队友与宠物，全员存活时治疗主人
func (tb *TeamBattle) pickTeamPetAutoReviveTargetLocked(owner *teamFighter) int32 {
	if owner == nil {
		return 0
	}
	if owner.hp <= 0 {
		return owner.charID
	}
	for _, ally := range tb.activeFightersLocked() {
		if ally.charID != owner.charID && ally.hp <= 0 {
			return ally.charID
		}
	}
	for _, ally := range tb.activeFightersLocked() {
		if ally.pet != nil && ally.pet.HP <= 0 {
			return ally.pet.ID
		}
	}
	return owner.charID
}

// pickTeamPlayerAutoReviveTargetLocked 角色自动复活优先拉起倒地队友，其次倒地宠物，全员存活时治疗自身
func (tb *TeamBattle) pickTeamPlayerAutoReviveTargetLocked(caster *teamFighter) int32 {
	if caster == nil {
		return 0
	}
	for _, ally := range tb.activeFightersLocked() {
		if ally.hp <= 0 {
			return ally.charID
		}
	}
	if caster.pet != nil && caster.pet.HP <= 0 {
		return caster.pet.ID
	}
	for _, ally := range tb.activeFightersLocked() {
		if ally.pet != nil && ally.pet.HP <= 0 {
			return ally.pet.ID
		}
	}
	return caster.charID
}

func (tb *TeamBattle) executePetCommandLocked(out *[]battleOutboundPacket, owner *teamFighter, sub *battleSubmittedCommand) {
	if owner == nil || owner.pet == nil || owner.pet.HP <= 0 || sub == nil {
		return
	}
	pet := owner.pet
	if isIncapacitatedBuffs(pet.Buffs) {
		tb.emitActionWithEffectsLocked(
			out, pet.ID, battleActionClientInstant, 0, 0, 0, incapacitatedActionName(pet.Buffs),
			actionMarkerBattleEffect(pet.ID),
		)
		return
	}
	if isCharmedActionActive(pet.Buffs) {
		refundSubmittedBattleConsumable(owner.session, sub, out)
		var allies []*teamFighter
		for _, f := range tb.activeFightersLocked() {
			if f != nil && f.hp > 0 {
				allies = append(allies, f)
			}
		}
		if len(allies) == 0 {
			tb.emitActionWithEffectsLocked(
				out, pet.ID, battleActionClientInstant, 0, pet.ID, 0, "魅惑",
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
		petStats := buildPetConfigBattleStats(pet, false)
		targetStats := target.toCombatStats(false)
		hit := config.ResolveDamageHit(petStats, targetStats, config.NormalAttackSpec())
		var effects []BattleEffect
		actType, attEff := battleActionNormal, int32(0)
		if hit.IsDodged {
			effects = append(effects, textBattleEffect(target.charID, "闪避"))
		} else {
			guard, guarded := tb.findActiveGuardForTargetLocked(target.charID, 0, false)
			targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, target.defending, guarded && guard.hp != nil, false)
			effects = append(effects, tb.applyTeamFighterDamageLocked(target, targetDmg, false, true)...)
			if guarded && guard.hp != nil {
				tb.emitGuardInterceptLocked(out, guard.unitID, target.charID)
				effects = append(effects, tb.applyTeamGuardDamageLocked(guard, guardDmg)...)
				actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
			}
		}
		tb.emitActionWithEffectsLocked(
			out, pet.ID, actType, attEff, target.charID, 0, trialNormalAttackName, effects...,
		)
		if unlocks := collectSameOwnerUnlockEffects(pet.ID, owner.charID, pet.ID, effects); len(unlocks) > 0 {
			tb.emitActionWithEffectsLocked(out, 0, battleActionClientFloat, 0, 0, 0, trialNormalAttackName, unlocks...)
		}
		return
	}

	switch sub.cmd.Action {
	case battleActionDefend, battleActionGuard:
		return
	case battleActionUseItem:
		tb.applyTeamItemConsumableLocked(out, pet.ID, sub.cmd.TargetID, 0, owner, sub)
		return
	case battleActionSkill:
		if logic := config.GetPetSkillLogicByID(sub.cmd.SkillID); logic != nil {
			if !config.PetOwnsSkill(pet.ModelID, logic.ClientID) {
				tb.executePetNormalAttackLocked(out, pet, sub.cmd.TargetID)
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
				tb.executePetNormalAttackLocked(out, pet, sub.cmd.TargetID)
				return
			}
			if pet.MP < logic.CostMP {
				if owner.session != nil && !owner.session.IsClosed() {
					*out = append(*out, battleOutboundPacket{
						dst: owner.session,
						pkt: newSystemNoticePacket(fmt.Sprintf("宠物真气不足（需 %d，当前 %d），已改为普通攻击。", logic.CostMP, pet.MP)),
					})
				}
				tb.executePetNormalAttackLocked(out, pet, sub.cmd.TargetID)
				return
			}

			if logic.Scope == config.SkillScopeEnemy {
				isMagical := logic.Formula.EffectType == config.EffectTypeMagicalDamage
				caster := buildPetConfigBattleStats(pet, isMagical)
				var candidates []config.BattleStats
				for i := range tb.enemies {
					if tb.enemies[i].HP > 0 {
						candidates = append(candidates, buildEnemyConfigBattleStats(tb.enemies[i], isMagical))
					}
				}
				primaryEnemy := tb.findEnemyLocked(sub.cmd.TargetID)
				if primaryEnemy == nil || primaryEnemy.HP <= 0 {
					primaryEnemy = tb.firstLivingEnemyLocked()
				}
				if primaryEnemy == nil {
					return
				}
				pet.MP -= logic.CostMP
				if pet.MP < 0 {
					pet.MP = 0
				}
				plan := logic.Execute(caster, 1, primaryEnemy.ID, candidates)
				var effects []BattleEffect
				if mpEff, ok := resourceBattleEffect(pet.ID, "MP", logic.CostMP); ok {
					effects = append(effects, mpEff)
				}
				dotBuff, hasDot := buildSkillDotBuff(logic, 1)
				for _, hit := range plan.Hits {
					te := tb.findEnemyLocked(hit.TargetID)
					if te == nil || te.HP <= 0 {
						continue
					}
					if hit.IsDodged {
						effects = append(effects, textBattleEffect(te.ID, "闪避"))
						continue
					}
					effects = append(effects, applyBattleDamageToHPWithBuffs(te.ID, &te.HP, hit.Amount, &te.Buffs)...)
					if te.HP > 0 && hasDot {
						effects = append(effects, applyTimedBuffWithVisual(te.ID, &te.Buffs, dotBuff, dotBuff.DisplayText))
					}
				}
				applySkillCooldown(&pet.Cooldowns, logic)
				appendSkillCooldownApplyEffect(&effects, pet.ID, logic)
				actionTarget := primaryEnemy.ID
				if len(plan.Hits) > 0 {
					actionTarget = plan.Hits[0].TargetID
				}
				tb.emitActionWithEffectsLocked(
					out, pet.ID, battleActionSkill, plan.AttackerEffect, actionTarget, plan.TargetEffect, logic.Name, effects...,
				)
				return
			}

			caster := buildPetConfigBattleStats(pet, true)
			var candidates []config.BattleStats
			primaryTargetID := owner.charID
			hasTarget := false

			if logic.IsRevive {
				for _, ally := range tb.activeFightersLocked() {
					candidates = append(candidates, ally.toCombatStats(true))
					if ally.charID == sub.cmd.TargetID {
						primaryTargetID = ally.charID
						hasTarget = true
					}
				}
				for _, ally := range tb.activeFightersLocked() {
					if ally.pet == nil {
						continue
					}
					candidates = append(candidates, buildPetConfigBattleStats(ally.pet, true))
					if ally.pet.ID == sub.cmd.TargetID {
						primaryTargetID = ally.pet.ID
						hasTarget = true
					}
				}
				if sub.isAuto || !sub.cmd.Manual || !hasTarget {
					primaryTargetID = tb.pickTeamPetAutoReviveTargetLocked(owner)
				}
			} else {
				for _, ally := range tb.activeFightersLocked() {
					if ally.hp > 0 {
						candidates = append(candidates, ally.toCombatStats(true))
						if ally.charID == sub.cmd.TargetID {
							primaryTargetID = ally.charID
							hasTarget = true
						}
					}
				}
				for _, ally := range tb.activeFightersLocked() {
					if ally.pet != nil && ally.pet.HP > 0 {
						candidates = append(candidates, buildPetConfigBattleStats(ally.pet, true))
						if ally.pet.ID == sub.cmd.TargetID {
							primaryTargetID = ally.pet.ID
							hasTarget = true
						}
					}
				}
				if !hasTarget {
					if owner.hp > 0 {
						primaryTargetID = owner.charID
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
					tb.applyAllyReviveOrHealLocked(&effects, hit.TargetID, hit.Amount)
				} else {
					tb.applyAllyHealWithDispelLocked(&effects, hit.TargetID, hit.Amount, logic.IsDispel)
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
			tb.emitActionWithEffectsLocked(
				out, pet.ID, actType, plan.AttackerEffect, actionTarget, plan.TargetEffect, logic.Name, effects...,
			)
			if actType == battleActionSkill {
				if unlocks := collectSameOwnerUnlockEffects(pet.ID, owner.charID, pet.ID, effects); len(unlocks) > 0 {
					tb.emitActionWithEffectsLocked(out, 0, battleActionClientFloat, 0, 0, 0, logic.Name, unlocks...)
				}
			}
			return
		}
		fallthrough
	default:
		tb.executePetNormalAttackLocked(out, pet, sub.cmd.TargetID)
	}
}

func (tb *TeamBattle) executePetNormalAttackLocked(out *[]battleOutboundPacket, pet *battlePetCombatant, targetID int32) {
	enemy := tb.findEnemyLocked(targetID)
	if enemy == nil {
		enemy = tb.firstLivingEnemyLocked()
	}
	if enemy == nil {
		return
	}
	petStats := buildPetConfigBattleStats(pet, false)
	enemyStats := buildEnemyConfigBattleStats(*enemy, false)
	hit := config.ResolveDamageHit(petStats, enemyStats, config.NormalAttackSpec())
	var dmgEffects []BattleEffect
	if hit.IsDodged {
		dmgEffects = append(dmgEffects, textBattleEffect(enemy.ID, "闪避"))
	} else {
		dmgEffects = append(dmgEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, hit.Amount, &enemy.Buffs)...)
	}
	tb.emitActionWithEffectsLocked(
		out, pet.ID, battleActionNormal, 0, enemy.ID, 0, trialNormalAttackName, dmgEffects...,
	)
}

func (tb *TeamBattle) executeFighterCommandLocked(out *[]battleOutboundPacket, f *teamFighter, sub *battleSubmittedCommand) {
	if isIncapacitatedBuffs(f.buffs) {
		tb.emitActionWithEffectsLocked(
			out, f.charID, battleActionClientInstant, 0, 0, 0, incapacitatedActionName(f.buffs),
			actionMarkerBattleEffect(f.charID),
		)
		return
	}
	cmd := sub.cmd
	switch cmd.Action {
	case battleActionDefend:
		f.defending = true
		f.sp = clampInt16(int32(f.sp)+int32(defaultBattleDefendSPGain), 0, int32(f.maxSP))
		tb.emitActionWithEffectsLocked(
			out, f.charID, battleActionClientFloat, 0, 0, 0, "防御",
			defendBattleEffect(f.charID, defaultBattleDefendSPGain),
		)

	case battleActionClientFlee, battleActionFlee:
		if f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket("逃跑失败！"),
			})
		}
		tb.emitActionWithEffectsLocked(
			out, f.charID, battleActionClientFloat, 0, 0, 0, "逃跑失败",
			fleeFailedBattleEffect(f.charID),
		)

	case battleActionUseItem:
		tb.applyTeamItemConsumableLocked(out, f.charID, cmd.TargetID, f.baseStats.EquipEffects.HealBonusRate(), f, sub)

	case battleActionSkill:
		logic := sub.logic
		skillName := sub.skillName
		costMP := defaultBattleSkillMPCost
		consumeAllSP := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.ConsumeAllSP
		if consumeAllSP || (logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.CostMaxHPRate > 0 && logic.CostMP == 0) || (logic != nil && !logic.ShouldFallbackToNormalAttack() && skill.IsToggleable(skillName) && logic.CostMP == 0) {
			costMP = 0
		} else if logic != nil && logic.CostMP > 0 {
			costMP = logic.CostMP
		}
		var costHP int32
		effMaxHP := effectiveBattleMaxHP(f.maxHP, f.buffs)
		if logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.CostMaxHPRate > 0 {
			costHP = logic.CalcHPCost(effMaxHP)
		}
		var cooldownRemaining int32
		if logic != nil && !logic.ShouldFallbackToNormalAttack() {
			cooldownRemaining = getSkillCooldownRemaining(f.cooldowns, logic.ClientID)
		}
		fabaoBlocked, fabaoNotice := checkFabaoSkillCastLimit(f.player, f.fabaoCastCounts, logic)
		if fabaoBlocked && f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket(fabaoNotice),
			})
		} else if cooldownRemaining > 0 && f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket(fmt.Sprintf("技能【%s】尚在冷却中（剩余 %d 回合），改用普通攻击。", skillName, cooldownRemaining)),
			})
		}
		insufficientSP := consumeAllSP && f.sp <= 0
		if !fabaoBlocked && cooldownRemaining == 0 && insufficientSP && f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket(fmt.Sprintf("怒气不足，无法施放%s，改用普通攻击。", skillName)),
			})
		}
		insufficientHP := (logic != nil && !logic.ShouldFallbackToNormalAttack() && !logic.MeetsMinHPRequirement(f.hp, effMaxHP)) || (costHP > 0 && f.hp <= costHP)
		if !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && insufficientHP && f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket(fmt.Sprintf("气血不足，无法施放%s，改用普通攻击。", skillName)),
			})
		}
		missingOwnPet := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.TargetOwnPet && (f.pet == nil || f.pet.HP <= 0)
		missingEnemyPet := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.TargetEnemyPet
		if !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && !insufficientHP && missingOwnPet && f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket("当前没有存活的出战宠物，改用普通攻击。"),
			})
		} else if !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && !insufficientHP && missingEnemyPet && f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket(fmt.Sprintf("%s仅对敌方宠物生效，改用普通攻击。", skillName)),
			})
		}
		if !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && !insufficientHP && !missingOwnPet && !missingEnemyPet && logic != nil && !logic.ShouldFallbackToNormalAttack() && f.mp >= costMP {
			var spentSP int32
			if consumeAllSP {
				spentSP = int32(f.sp)
				f.sp = 0
			} else {
				f.mp -= costMP
				f.sp = clampInt16(int32(f.sp)+int32(defaultBattleSkillSPGain), 0, int32(f.maxSP))
			}
			if costHP > 0 {
				f.hp -= costHP
			}

			isMagical := logic.Formula.EffectType != config.EffectTypePhysicalDamage
			caster := f.toCombatStats(isMagical)
			caster.DamageBonus += calcSkillDamageBonusFromBuffs(f.buffs, logic)
			applySkillElementBonusToCaster(&caster, f.baseStats, logic.Element)

			var candidates []config.BattleStats
			primaryTargetID := cmd.TargetID
			if logic.TargetOwnPet {
				primaryTargetID = f.pet.ID
				candidates = append(candidates, buildPetConfigBattleStats(f.pet, isMagical))
			} else if logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf {
				candidates = append(candidates, caster)
				if logic.Scope == config.SkillScopeAlly && logic.IsRevive {
					if f.pet != nil {
						candidates = append(candidates, buildPetConfigBattleStats(f.pet, isMagical))
					}
					targetValid := false
					for _, ally := range tb.activeFightersLocked() {
						if ally.charID != f.charID {
							candidates = append(candidates, ally.toCombatStats(isMagical))
						}
						if ally.charID != f.charID && ally.pet != nil {
							candidates = append(candidates, buildPetConfigBattleStats(ally.pet, isMagical))
						}
						if ally.charID == primaryTargetID || (ally.pet != nil && ally.pet.ID == primaryTargetID) {
							targetValid = true
						}
					}
					if sub.isAuto || !cmd.Manual || !targetValid {
						primaryTargetID = tb.pickTeamPlayerAutoReviveTargetLocked(f)
					}
				} else {
					includeAllyPets := logic.Scope == config.SkillScopeAlly && (logic.SelectLowestHPPercent || logic.TargetMode == config.SkillTargetAll || logic.IsDispel)
					targetValid := false
					if includeAllyPets && f.pet != nil && f.pet.HP > 0 {
						candidates = append(candidates, buildPetConfigBattleStats(f.pet, isMagical))
						if logic.IsDispel && f.pet.ID == primaryTargetID {
							targetValid = true
						}
					}
					for _, ally := range tb.activeFightersLocked() {
						if ally.hp > 0 && ally.charID != f.charID {
							candidates = append(candidates, ally.toCombatStats(isMagical))
						}
						if includeAllyPets && ally.charID != f.charID && ally.pet != nil && ally.pet.HP > 0 {
							candidates = append(candidates, buildPetConfigBattleStats(ally.pet, isMagical))
							if logic.IsDispel && ally.pet.ID == primaryTargetID {
								targetValid = true
							}
						}
						if ally.hp > 0 && ally.charID == primaryTargetID {
							targetValid = true
						}
					}
					if !targetValid || logic.Scope == config.SkillScopeSelf {
						primaryTargetID = f.charID
					}
				}
			} else {
				enemy := tb.findEnemyLocked(primaryTargetID)
				if enemy != nil {
					primaryTargetID = enemy.ID
				}
				for _, e := range tb.enemies {
					if e.HP <= 0 {
						continue
					}
					es := buildEnemyConfigBattleStats(e, isMagical)
					player.ApplyFabaoRandomAttackModifiers(&es, f.player, isMagical, false, isBackRowBattlePos(e.Position))
					candidates = append(candidates, es)
				}
			}

			if len(logic.HitRates) > 1 && logic.Scope == config.SkillScopeEnemy {
				enemy := tb.findEnemyLocked(primaryTargetID)
				if enemy == nil {
					return
				}
				if logic.ContinuousMeleeCombo {
					steps := make([][]BattleEffect, 0, len(logic.HitRates))
					var landedTargets []int32
					for hitIdx := range logic.HitRates {
						if enemy.HP <= 0 {
							break
						}
						targetStats := buildEnemyConfigBattleStats(*enemy, isMagical)
						player.ApplyFabaoRandomAttackModifiers(&targetStats, f.player, isMagical, false, isBackRowBattlePos(enemy.Position))
						hit, _ := calcMultiHitStepDamage(logic, hitIdx, caster, targetStats, int32(sub.skillLvl))
						var stepEffects []BattleEffect
						if hit.IsDodged {
							stepEffects = append(stepEffects, textBattleEffect(enemy.ID, "闪避"))
						} else {
							landedTargets = append(landedTargets, enemy.ID)
							stepEffects = append(stepEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, hit.Amount, &enemy.Buffs)...)
						}
						steps = append(steps, stepEffects)
					}
					applySkillCooldown(&f.cooldowns, logic)
					recordFabaoSkillCast(&f.fabaoCastCounts, &f.fabaoEffect, logic)

					var costEffects []BattleEffect
					hpEff, hasHP := resourceBattleEffect(f.charID, "HP", costHP)
					mpEff, hasMP := resourceBattleEffect(f.charID, "MP", costMP)
					if hasHP || hasMP {
						// 先置 caster.h=true，使紧随其后的扣血或扣蓝效果立刻同步刷新头顶状态条
						costEffects = append(costEffects, battleBusyUnlockEffect(f.charID))
						if hasHP {
							costEffects = append(costEffects, hpEff)
						}
						if hasMP {
							costEffects = append(costEffects, mpEff)
						}
						appendSkillCooldownApplyEffect(&costEffects, f.charID, logic)
						tb.emitActionWithHitsAndEffectsLocked(
							out, f.charID, battleActionClientFloat, 0, 0, 0, 0, skillName, costEffects...,
						)
					}
					if len(steps) > 0 {
						firstEffects := steps[0]
						if !hasHP && !hasMP {
							appendSkillCooldownApplyEffect(&firstEffects, f.charID, logic)
						}
						tb.emitActionWithHitsAndEffectsLocked(
							out, f.charID, battleActionNormal, continuousComboHitCount(len(steps)), 0, enemy.ID, 0, skillName, firstEffects...,
						)
						for i := 1; i < len(steps); i++ {
							tb.emitActionWithHitsAndEffectsLocked(
								out, 0, battleActionClientFloat, 0, 0, enemy.ID, 0, skillName, steps[i]...,
							)
						}
					}
					if restEff, ok := applyRestAfterCastIfNeeded(&f.buffs, f.charID, logic, int32(sub.skillLvl)); ok {
						tb.emitActionWithHitsAndEffectsLocked(
							out, f.charID, battleActionClientFloat, 0, 0, 0, 0, "休息", restEff,
						)
					}
					if len(landedTargets) > 0 {
						tb.maybeTriggerTeamAttackFollowUpLocked(out, f, landedTargets, false)
					}
					return
				}
				hitsExecuted := 0
				var landedTargets []int32
				for hitIdx := range logic.HitRates {
					if enemy.HP <= 0 {
						break
					}
					hitsExecuted++
					targetStats := buildEnemyConfigBattleStats(*enemy, isMagical)
					player.ApplyFabaoRandomAttackModifiers(&targetStats, f.player, isMagical, false, isBackRowBattlePos(enemy.Position))
					hit, stepTargetEffect := calcMultiHitStepDamage(logic, hitIdx, caster, targetStats, int32(sub.skillLvl))
					var stepEffects []BattleEffect
					if hit.IsDodged {
						stepEffects = append(stepEffects, textBattleEffect(enemy.ID, "闪避"))
					} else {
						landedTargets = append(landedTargets, enemy.ID)
						stepEffects = append(stepEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, hit.Amount, &enemy.Buffs)...)
					}
					if hitIdx == 0 {
						if hpEff, ok := resourceBattleEffect(f.charID, "HP", costHP); ok {
							stepEffects = append(stepEffects, hpEff)
						}
						if mpEff, ok := resourceBattleEffect(f.charID, "MP", costMP); ok {
							stepEffects = append(stepEffects, mpEff)
						}
						applySkillCooldown(&f.cooldowns, logic)
						appendSkillCooldownApplyEffect(&stepEffects, f.charID, logic)
						recordFabaoSkillCast(&f.fabaoCastCounts, &f.fabaoEffect, logic)
					}
					if hitIdx == len(logic.HitRates)-1 && hitsExecuted == len(logic.HitRates) {
						if fatigueEff, ok := applyShuanglongFatigueIfNeeded(&f.buffs, f.charID, logic, int32(sub.skillLvl)); ok {
							stepEffects = append(stepEffects, fatigueEff)
						}
					}
					if hitIdx == len(logic.HitRates)-1 || enemy.HP <= 0 {
						if restEff, ok := applyRestAfterCastIfNeeded(&f.buffs, f.charID, logic, int32(sub.skillLvl)); ok {
							stepEffects = append(stepEffects, restEff)
						}
					}
					tb.emitActionWithEffectsLocked(
						out, f.charID, battleActionSkill, logic.ClientAttackerEffect(), enemy.ID, stepTargetEffect, skillName, stepEffects...,
					)
				}
				if len(landedTargets) > 0 {
					tb.maybeTriggerTeamAttackFollowUpLocked(out, f, landedTargets, false)
				}
				return
			}

			plan := logic.Execute(caster, int32(sub.skillLvl), primaryTargetID, candidates)

			var effects []BattleEffect
			dodgedTargets := make(map[int32]bool)

			for _, hit := range plan.Hits {
				if hit.IsHeal {
					if logic.Formula.EffectType == config.EffectTypeHealMP {
						tb.applyAllyManaHealLocked(&effects, hit.TargetID, hit.Amount)
					} else if logic.IsRevive {
						tb.applyAllyReviveOrHealLocked(&effects, hit.TargetID, hit.Amount)
					} else {
						tb.applyAllyHealLocked(&effects, hit.TargetID, hit.Amount)
					}
				} else if hit.IsDodged {
					dodgedTargets[hit.TargetID] = true
					effects = append(effects, textBattleEffect(hit.TargetID, "闪避"))
				} else if logic.Formula.EffectType != 0 {
					for i := range tb.enemies {
						if tb.enemies[i].ID == hit.TargetID && tb.enemies[i].HP > 0 {
							effects = append(effects, applyBattleDamageToHPWithBuffs(hit.TargetID, &tb.enemies[i].HP, hit.Amount, &tb.enemies[i].Buffs)...)
							applyTianshuangPostHitDamageAndWeak(logic, f.charID, tb.enemies[i].ID, &tb.enemies[i].HP, tb.enemies[i].MaxHP, &tb.enemies[i].Buffs, int32(sub.skillLvl), &effects)
							if dispEff, ok := tryDispelRandomPositiveBuffOnHit(logic, tb.enemies[i].ID, tb.enemies[i].HP, &tb.enemies[i].Buffs); ok {
								effects = append(effects, dispEff)
							}
							break
						}
					}
				}
			}

			if logic.IsDispel && logic.Scope == config.SkillScopeAlly {
				dispelMode := resolveSkillDispelMode(logic)
				for _, hit := range plan.Hits {
					for _, ally := range tb.fighters {
						if ally.charID == hit.TargetID {
							effects = append(effects, dispelTargetBattleEffect(ally.charID))
							effects = append(effects, dispelBuffsFromTarget(ally.charID, &ally.hp, ally.maxHP, &ally.buffs, dispelMode)...)
							break
						}
						if ally.pet != nil && ally.pet.ID == hit.TargetID {
							effects = append(effects, dispelTargetBattleEffect(ally.pet.ID))
							effects = append(effects, dispelBuffsFromTarget(ally.pet.ID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs, dispelMode)...)
							break
						}
					}
				}
			}

			if logic.Buff != nil {
				if logic.Buff.BuffType == config.BuffTypeFreeze && logic.Scope == config.SkillScopeEnemy {
					for _, hit := range plan.Hits {
						var enemyPtr *BattleEnemyCombatant
						for i := range tb.enemies {
							if tb.enemies[i].ID == hit.TargetID {
								enemyPtr = &tb.enemies[i]
								break
							}
						}
						var curseResist int16
						var targetBuffs *[]ActiveBuff
						if enemyPtr != nil {
							curseResist = enemyPtr.CurseResist
							targetBuffs = &enemyPtr.Buffs
						}
						effects = append(effects, applyFreezeBuffToTarget(hit.TargetID, targetBuffs, curseResist, logic, skillName, sub.skillLvl))
					}
				} else if logic.Buff.BuffType == config.BuffTypeSleep && logic.Scope == config.SkillScopeEnemy {
					for _, hit := range plan.Hits {
						var enemyPtr *BattleEnemyCombatant
						for i := range tb.enemies {
							if tb.enemies[i].ID == hit.TargetID {
								enemyPtr = &tb.enemies[i]
								break
							}
						}
						var curseResist int16
						var targetBuffs *[]ActiveBuff
						if enemyPtr != nil {
							curseResist = enemyPtr.CurseResist
							targetBuffs = &enemyPtr.Buffs
						}
						effects = append(effects, applySleepBuffToTarget(hit.TargetID, targetBuffs, curseResist, logic, skillName, sub.skillLvl))
					}
				} else if logic.Buff.BuffType == config.BuffTypeDotDamage && logic.Scope == config.SkillScopeEnemy {
					if dotBuff, ok := buildSkillDotBuff(logic, int32(sub.skillLvl)); ok {
						for _, hit := range plan.Hits {
							if dodgedTargets[hit.TargetID] {
								continue
							}
							for i := range tb.enemies {
								if tb.enemies[i].ID == hit.TargetID && tb.enemies[i].HP > 0 {
									effects = append(effects, applyTimedBuffWithVisual(hit.TargetID, &tb.enemies[i].Buffs, dotBuff, dotBuff.DisplayText))
									break
								}
							}
						}
					}
				} else if logic.Buff.BuffType == config.BuffTypeSpeedMod && logic.Scope == config.SkillScopeEnemy {
					for _, hit := range plan.Hits {
						if dodgedTargets[hit.TargetID] {
							continue
						}
						for i := range tb.enemies {
							if tb.enemies[i].ID == hit.TargetID && tb.enemies[i].HP > 0 {
								if spdEff, ok := applySpeedDebuffToTarget(hit.TargetID, &tb.enemies[i].Buffs, logic, skillName, sub.skillLvl); ok {
									effects = append(effects, spdEff)
								}
								break
							}
						}
					}
				} else if logic.Buff.BuffType == config.BuffTypeDefenseMod && logic.Scope == config.SkillScopeEnemy {
					for _, hit := range plan.Hits {
						if dodgedTargets[hit.TargetID] {
							continue
						}
						for i := range tb.enemies {
							if tb.enemies[i].ID == hit.TargetID && tb.enemies[i].HP > 0 {
								if defEff, ok := applyDefenseDebuffToTarget(hit.TargetID, &tb.enemies[i].Buffs, logic, skillName, sub.skillLvl); ok {
									effects = append(effects, defEff)
								}
								break
							}
						}
					}
				} else if isToggleBattleSkill(logic, skillName) {
					ab := buildActiveBuffFromSkill(logic, skillName, sub.skillLvl)
					ab.IsToggleBuff = true
					ab.SourceUnitID = f.charID
					ab.SkillID = logic.ClientID
					if isTeamWideToggleLogic(logic) {
						for _, ally := range tb.activeFightersLocked() {
							if ally.hp > 0 {
								effects = append(effects, applyActiveToggleBuffWithMaxHP(ally.charID, f.charID, &ally.hp, ally.maxHP, &ally.buffs, &ab)...)
							}
							if ally.pet != nil && ally.pet.HP > 0 {
								effects = append(effects, applyActiveToggleBuffWithMaxHP(ally.pet.ID, f.charID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs, &ab)...)
							}
						}
					} else {
						for _, ally := range tb.activeFightersLocked() {
							if ally.charID != f.charID {
								effects = append(effects, applyOrClearToggleBuffWithMaxHP(ally.charID, f.charID, &ally.hp, ally.maxHP, &ally.buffs, nil, false)...)
							}
							if ally.pet != nil {
								effects = append(effects, applyOrClearToggleBuffWithMaxHP(ally.pet.ID, f.charID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs, nil, false)...)
							}
						}
						effects = append(effects, applyActiveToggleBuffWithMaxHP(f.charID, f.charID, &f.hp, f.maxHP, &f.buffs, &ab)...)
					}
					if f.session != nil {
						f.skillAvail.reset()
						tb.pendingToggleSyncs = append(tb.pendingToggleSyncs, pendingToggleSync{session: f.session, skillName: skillName})
					}
					if plan.TargetEffect <= 0 {
						plan.TargetEffect = config.VisualCrescent
					}
				} else if logic.Scope == config.SkillScopeAlly && !logic.Buff.IsPermanent && (logic.Buff.BuffType == config.BuffTypeSpeedMod || logic.Buff.BuffType == config.BuffTypeDamageBonus) {
					for _, hit := range plan.Hits {
						for _, ally := range tb.fighters {
							if ally.charID == hit.TargetID {
								effects = append(effects, applyAllyTimedBuffToTarget(ally.charID, &ally.buffs, logic, skillName, sub.skillLvl))
								break
							}
							if ally.pet != nil && ally.pet.ID == hit.TargetID {
								effects = append(effects, applyAllyTimedBuffToTarget(ally.pet.ID, &ally.pet.Buffs, logic, skillName, sub.skillLvl))
								break
							}
						}
					}
				} else {
					ab := buildActiveBuffFromSkill(logic, skillName, sub.skillLvl)
					if ab.BuffType == config.BuffTypeDefenseMod {
						ab.SkipNextTick = true
					}
					if logic.Buff.TargetSelf || logic.Scope == config.SkillScopeSelf {
						effects = append(effects, applyTimedBuffWithVisual(f.charID, &f.buffs, ab, ab.DisplayText))
					} else if logic.Scope == config.SkillScopeAlly {
						for _, hit := range plan.Hits {
							var targetBuffs *[]ActiveBuff
							alive := false
							for _, ally := range tb.fighters {
								if ally.charID == hit.TargetID {
									targetBuffs = &ally.buffs
									alive = ally.hp > 0
									break
								}
								if ally.pet != nil && ally.pet.ID == hit.TargetID {
									targetBuffs = &ally.pet.Buffs
									alive = ally.pet.HP > 0
									break
								}
							}
							if alive {
								effects = append(effects, applyTimedBuffWithVisual(hit.TargetID, targetBuffs, ab, ab.DisplayText))
							}
						}
					} else {
						for _, hit := range plan.Hits {
							var targetBuffs *[]ActiveBuff
							for i := range tb.enemies {
								if tb.enemies[i].ID == hit.TargetID {
									targetBuffs = &tb.enemies[i].Buffs
									break
								}
							}
							effects = append(effects, applyTimedBuffWithVisual(hit.TargetID, targetBuffs, ab, ab.DisplayText))
						}
					}
				}
			}

			appendSelfExtraBuffEffects(&effects, f.charID, &f.buffs, logic, skillName, sub.skillLvl)
			if restEff, ok := applyRestAfterCastIfNeeded(&f.buffs, f.charID, logic, int32(sub.skillLvl)); ok {
				effects = append(effects, restEff)
			}
			if hpEff, ok := resourceBattleEffect(f.charID, "HP", costHP); ok {
				effects = append(effects, hpEff)
			}
			if spEff, ok := resourceBattleEffect(f.charID, "SP", spentSP); ok {
				effects = append(effects, spEff)
			}
			if mpEff, ok := resourceBattleEffect(f.charID, "MP", costMP); ok {
				effects = append(effects, mpEff)
			}
			applySkillCooldown(&f.cooldowns, logic)
			appendSkillCooldownApplyEffect(&effects, f.charID, logic)
			recordFabaoSkillCast(&f.fabaoCastCounts, &f.fabaoEffect, logic)
			appendFabaoCastGrayEffect(&effects, f.charID, logic)
			actionTarget := primaryTargetID
			if len(plan.Hits) > 0 {
				actionTarget = plan.Hits[0].TargetID
			}
			var ownPetID int32
			if f.pet != nil {
				ownPetID = f.pet.ID
			}
			actType := battleActionSkill
			if hasReviveBattleEffect(effects) {
				actType = battleActionClientInstant
			}
			tb.emitActionWithEffectsLocked(
				out, f.charID, actType, plan.AttackerEffect, actionTarget, plan.TargetEffect, skillName, effects...,
			)
			if actType == battleActionSkill {
				if unlocks := collectSameOwnerUnlockEffects(f.charID, f.charID, ownPetID, effects); len(unlocks) > 0 {
					tb.emitActionWithEffectsLocked(out, 0, battleActionClientFloat, 0, 0, 0, skillName, unlocks...)
				}
			}
			if logic.Scope == config.SkillScopeEnemy && logic.Formula.EffectType != 0 {
				var hitEnemyIDs []int32
				seenHitEnemy := make(map[int32]bool, len(plan.Hits))
				for _, hit := range plan.Hits {
					if hit.IsDodged || hit.IsHeal || seenHitEnemy[hit.TargetID] {
						continue
					}
					seenHitEnemy[hit.TargetID] = true
					hitEnemyIDs = append(hitEnemyIDs, hit.TargetID)
				}
				if len(hitEnemyIDs) > 0 {
					tb.maybeTriggerTeamAttackFollowUpLocked(out, f, hitEnemyIDs, isGroupFollowUpSkill(logic))
				}
			}
			return
		}
		fallthrough

	default:
		enemy := tb.findEnemyLocked(cmd.TargetID)
		if enemy == nil {
			return
		}
		var sectCode int8
		if f.player != nil {
			sectCode = f.player.SectCode
		}
		isMagical := config.IsMagicSect(sectCode)
		buffed := f.toCombatStats(isMagical)
		enemyStats := buildEnemyConfigBattleStats(*enemy, isMagical)
		player.ApplyFabaoRandomAttackModifiers(&enemyStats, f.player, isMagical, false, isBackRowBattlePos(enemy.Position))
		hit := config.ResolveDamageHit(buffed, enemyStats, config.NormalAttackSpecFor(isMagical))
		var dmgEffects []BattleEffect
		if hit.IsDodged {
			dmgEffects = append(dmgEffects, textBattleEffect(enemy.ID, "闪避"))
		} else {
			dmgEffects = append(dmgEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, hit.Amount, &enemy.Buffs)...)
		}
		weaponClass, _, _ := player.ResolvePlayerWeaponAppearance(f.player)
		actType, attEff, tgtEff := resolveNormalAttackVisuals(sectCode, weaponClass)
		tb.emitActionWithEffectsLocked(
			out, f.charID, actType, attEff, enemy.ID, tgtEff, trialNormalAttackName,
			dmgEffects...,
		)
		if !hit.IsDodged {
			tb.maybeTriggerTeamAttackFollowUpLocked(out, f, []int32{enemy.ID}, false)
		}
	}
}

func (tb *TeamBattle) maybeTriggerTeamAttackFollowUpLocked(out *[]battleOutboundPacket, f *teamFighter, targetEnemyIDs []int32, isGroup bool) {
	if f == nil || f.hp <= 0 || len(targetEnemyIDs) == 0 {
		return
	}
	ok, rate, atkRate, flatBonus, fName, fLvl, fVis := resolveEffectiveAttackFollowUpSpec(f.player, nil, f.buffs)
	if !ok {
		return
	}
	collectEligibleLiving := func() []*BattleEnemyCombatant {
		var res []*BattleEnemyCombatant
		for i := range tb.enemies {
			if tb.enemies[i].HP > 0 && !tb.followUpHitThisRound[tb.enemies[i].ID] {
				res = append(res, &tb.enemies[i])
			}
		}
		return res
	}
	casterStats := f.toCombatStats(false)
	var fEffects []BattleEffect
	firstTargetID := int32(0)
	strikeEnemy := func(enemy *BattleEnemyCombatant) {
		if tb.followUpHitThisRound == nil {
			tb.followUpHitThisRound = make(map[int32]bool)
		}
		tb.followUpHitThisRound[enemy.ID] = true
		enemyStats := buildEnemyConfigBattleStats(*enemy, false)
		player.ApplyFabaoRandomAttackModifiers(&enemyStats, f.player, false, false, isBackRowBattlePos(enemy.Position))
		fHit := config.ResolveDamageHit(casterStats, enemyStats, config.CounterAttackSpec(atkRate, flatBonus, int32(fLvl)))
		if fHit.IsDodged {
			fEffects = append(fEffects, textBattleEffect(enemy.ID, "闪避"))
		} else {
			fEffects = append(fEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, fHit.Amount, &enemy.Buffs)...)
		}
		if firstTargetID == 0 {
			firstTargetID = enemy.ID
		}
	}
	if isGroup {
		eligible := collectEligibleLiving()
		if len(eligible) == 0 || battleRandFloat() >= rate {
			return
		}
		for _, idx := range sampleFollowUpIndices(len(targetEnemyIDs), len(eligible)) {
			strikeEnemy(eligible[idx])
		}
	} else {
		findExactLiving := func(id int32) *BattleEnemyCombatant {
			for i := range tb.enemies {
				if tb.enemies[i].ID == id && tb.enemies[i].HP > 0 {
					return &tb.enemies[i]
				}
			}
			return nil
		}
		for _, eid := range targetEnemyIDs {
			enemy := findExactLiving(eid)
			if enemy != nil {
				if tb.followUpHitThisRound[enemy.ID] {
					continue
				}
			} else {
				eligible := collectEligibleLiving()
				if len(eligible) == 0 {
					break
				}
				enemy = eligible[0]
			}
			if battleRandFloat() >= rate {
				continue
			}
			strikeEnemy(enemy)
		}
	}
	if len(fEffects) == 0 || firstTargetID == 0 {
		return
	}
	tb.emitActionWithEffectsLocked(
		out, f.charID, battleActionSkill, 0, firstTargetID, fVis, fName, fEffects...,
	)
}

func (tb *TeamBattle) applyAllyManaHealLocked(effects *[]BattleEffect, targetID, amount int32) {
	for _, ally := range tb.fighters {
		if ally.charID == targetID {
			actual := applyBattleHealToHP(&ally.mp, ally.maxMP, amount)
			*effects = append(*effects, manaRestoreBattleEffect(targetID, actual))
			return
		}
		if ally.pet != nil && ally.pet.ID == targetID && ally.pet.HP > 0 {
			actual := applyBattleHealToHP(&ally.pet.MP, ally.pet.MaxMP, amount)
			*effects = append(*effects, manaRestoreBattleEffect(targetID, actual))
			return
		}
	}
}

func (tb *TeamBattle) applyAllyHealLocked(effects *[]BattleEffect, targetID, amount int32) {
	tb.applyAllyHealWithDispelLocked(effects, targetID, amount, false)
}

func (tb *TeamBattle) applyAllyHealWithDispelLocked(effects *[]BattleEffect, targetID, amount int32, dispel bool) {
	for _, ally := range tb.fighters {
		if ally.charID == targetID && ally.hp > 0 {
			if dispel {
				*effects = append(*effects, dispelNegativeBuffsFromTarget(ally.charID, &ally.hp, ally.maxHP, &ally.buffs)...)
			}
			actual := applyBattleHealToHP(&ally.hp, effectiveBattleMaxHP(ally.maxHP, ally.buffs), amount)
			*effects = append(*effects, healingBattleEffect(targetID, actual))
			return
		}
		if ally.pet != nil && ally.pet.ID == targetID && ally.pet.HP > 0 {
			if dispel {
				*effects = append(*effects, dispelNegativeBuffsFromTarget(ally.pet.ID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs)...)
			}
			actual := applyBattleHealToHP(&ally.pet.HP, effectiveBattleMaxHP(ally.pet.MaxHP, ally.pet.Buffs), amount)
			*effects = append(*effects, healingBattleEffect(targetID, actual))
			return
		}
	}
}

// applyAllyReviveOrHealLocked 对组队战友方角色或宠物结算复活技能，起身时重置防御与护卫状态
func (tb *TeamBattle) applyAllyReviveOrHealLocked(effects *[]BattleEffect, targetID, amount int32) {
	for _, ally := range tb.fighters {
		if ally.charID == targetID {
			revEff, revived := applySkillReviveOrHealEffects(targetID, &ally.hp, ally.maxHP, &ally.buffs, amount)
			*effects = append(*effects, revEff...)
			if revived {
				ally.defending = false
				ally.guardTargetID = 0
			}
			return
		}
		if ally.pet != nil && ally.pet.ID == targetID {
			revEff, revived := applySkillReviveOrHealEffects(targetID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs, amount)
			*effects = append(*effects, revEff...)
			if revived {
				ally.pet.defending = false
				ally.pet.guardTargetID = 0
			}
			return
		}
	}
}

func (tb *TeamBattle) applyAllyBuffLocked(targetID int32, buff ActiveBuff) {
	for _, ally := range tb.fighters {
		if ally.charID == targetID {
			addOrRefreshBuffInSlice(&ally.buffs, buff)
			return
		}
		if ally.pet != nil && ally.pet.ID == targetID {
			addOrRefreshBuffInSlice(&ally.pet.Buffs, buff)
			return
		}
	}
}

type teamEnemyTarget struct {
	fighter *teamFighter
	pet     *battlePetCombatant
}

func (t teamEnemyTarget) unitID() int32 {
	if t.fighter != nil {
		return t.fighter.charID
	}
	if t.pet != nil {
		return t.pet.ID
	}
	return 0
}

func (tb *TeamBattle) executeSingleEnemyActionLocked(out *[]battleOutboundPacket, enemy *BattleEnemyCombatant, idx int) {
	if enemy == nil || enemy.HP <= 0 || isIncapacitatedBuffs(enemy.Buffs) {
		return
	}
	active := tb.activeFightersLocked()
	targets := make([]teamEnemyTarget, 0, len(active)*2)
	// 先放存活人物再放存活宠物，保证既有固定随机数测试按原有索引命中人物
	for _, f := range active {
		if f.hp > 0 {
			targets = append(targets, teamEnemyTarget{fighter: f})
		}
	}
	for _, f := range active {
		if f.pet != nil && f.pet.HP > 0 {
			targets = append(targets, teamEnemyTarget{pet: f.pet})
		}
	}
	if len(targets) == 0 {
		return
	}
	chosen := targets[rollBattleEnemyTargetIntn(len(targets))]
	if skillName := resolveEnemyActionSkillName(enemy, tb.round); skillName != "" {
		if enemyLogic := config.GetSkillLogic(skillName); enemyLogic != nil {
			isMagical := enemyLogic.Formula.EffectType != config.EffectTypePhysicalDamage
			casterStats := buildEnemyConfigBattleStats(*enemy, isMagical)
			if len(enemyLogic.HitRates) > 1 {
				if chosen.fighter != nil {
					tb.ApplyGuardedMultiHitSkillLocked(out, enemy.ID, enemyLogic, casterStats, chosen.fighter, 1)
				} else if chosen.pet != nil {
					tb.applyGuardedMultiHitSkillOnPetLocked(out, enemy.ID, enemyLogic, casterStats, chosen.pet, 1)
				}
				return
			}
			if enemyLogic.Scope == config.SkillScopeEnemy && enemyLogic.Formula.EffectType != 0 {
				tb.applyEnemyGroupOrSingleSkillLocked(out, enemy.ID, enemyLogic, casterStats, chosen.unitID(), isMagical)
				return
			}
		}
	}
	enemyStats := buildEnemyConfigBattleStats(*enemy, false)
	if chosen.pet != nil {
		pet := chosen.pet
		buffedPet := buildPetConfigBattleStats(pet, false)
		hit := config.ResolveDamageHit(enemyStats, buffedPet, config.NormalAttackSpec())
		var effects []BattleEffect
		actType, attEff := battleActionNormal, int32(0)
		if hit.IsDodged {
			effects = append(effects, textBattleEffect(pet.ID, "闪避"))
		} else {
			guard, guarded := tb.findActiveGuardForTargetLocked(pet.ID, 0, false)
			petDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, pet.defending, guarded && guard.hp != nil, false)
			effects = append(effects, applyBattleDamageToPetWithBuffs(pet, petDmg)...)
			if guarded && guard.hp != nil {
				tb.emitGuardInterceptLocked(out, guard.unitID, pet.ID)
				effects = append(effects, tb.applyTeamGuardDamageLocked(guard, guardDmg)...)
				actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
			}
		}
		tb.emitActionWithEffectsLocked(
			out, enemy.ID, actType, attEff, pet.ID, 0, trialNormalAttackName, effects...,
		)
		return
	}
	rawTarget := chosen.fighter
	buffedTarget := rawTarget.toCombatStats(false)
	hit := config.ResolveDamageHit(enemyStats, buffedTarget, config.NormalAttackSpec())
	var effects []BattleEffect
	actType, attEff := battleActionNormal, int32(0)
	if hit.IsDodged {
		effects = append(effects, textBattleEffect(rawTarget.charID, "闪避"))
	} else {
		guard, guarded := tb.findActiveGuardForTargetLocked(rawTarget.charID, 0, false)
		playerDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, rawTarget.defending, guarded && guard.hp != nil, false)
		effects = append(effects, tb.applyTeamFighterDamageLocked(rawTarget, playerDmg, false, true)...)
		if guarded && guard.hp != nil {
			tb.emitGuardInterceptLocked(out, guard.unitID, rawTarget.charID)
			effects = append(effects, tb.applyTeamGuardDamageLocked(guard, guardDmg)...)
			actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
		}
	}

	tb.emitActionWithEffectsLocked(
		out, enemy.ID, actType, attEff, rawTarget.charID, 0, trialNormalAttackName, effects...,
	)

	if !hit.IsDodged && rawTarget.hp > 0 && !isIncapacitatedBuffs(rawTarget.buffs) {
		if ok, cRate, atkRate, flatBonus, cName, cLvl, cVis := resolveEffectiveCounterSpec(rawTarget.player, nil, rawTarget.buffs); ok && battleRandFloat() < cRate {
			cHit := config.ResolveDamageHit(buffedTarget, enemyStats, config.CounterAttackSpec(atkRate, flatBonus, int32(cLvl)))
			var cEffects []BattleEffect
			if cHit.IsDodged {
				cEffects = append(cEffects, textBattleEffect(enemy.ID, "闪避"))
			} else {
				cEffects = append(cEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, cHit.Amount, &enemy.Buffs)...)
			}
			cActType, cAttEff, cTgtEff := resolveCounterAttackVisuals(rawTarget.player, cVis)
			tb.emitActionWithEffectsLocked(
				out, rawTarget.charID, cActType, cAttEff, enemy.ID, cTgtEff, cName,
				cEffects...,
			)
		}
	}
}

func (tb *TeamBattle) tickEndOfTurnBuffsLocked(out *[]battleOutboundPacket) {
	var tickEffects []BattleEffect
	var cdTickEffects []BattleEffect
	tb.tickFightersEndOfTurnBuffsLocked(&tickEffects, &cdTickEffects)
	tb.tickEnemiesEndOfTurnBuffsLocked(&tickEffects)
	if len(tickEffects) > 0 || len(cdTickEffects) > 0 {
		var tickActorID int32
		for _, af := range tb.activeFightersLocked() {
			tickActorID = af.charID
			break
		}
		if tickActorID == 0 && len(tb.fighters) > 0 && tb.fighters[0] != nil {
			tickActorID = tb.fighters[0].charID
		}
		if tickActorID != 0 {
			if len(tickEffects) > 0 {
				tickEffects = append(tickEffects, cdTickEffects...)
				tb.emitActionWithEffectsLocked(
					out, tickActorID, battleActionClientInstant, 0, 0, 0, "状态结算", tickEffects...,
				)
			} else {
				tb.emitRawSyncActionLocked(out, tickActorID, cdTickEffects...)
			}
		}
	}
}

func (tb *TeamBattle) tickEnemiesEndOfTurnBuffsLocked(effects *[]BattleEffect) {
	for i := range tb.enemies {
		if tb.enemies[i].HP <= 0 || len(tb.enemies[i].Buffs) == 0 {
			continue
		}
		*effects = append(*effects, tickBuffsEndOfRound(&tb.enemies[i].Buffs, buffTickOptions{
			UnitID:          tb.enemies[i].ID,
			HP:              &tb.enemies[i].HP,
			MaxHP:           tb.enemies[i].MaxHP,
			SkipEffectRegen: true,
		})...)
	}
}

func (tb *TeamBattle) tickFightersEndOfTurnBuffsLocked(effects *[]BattleEffect, cdEffects *[]BattleEffect) {
	for _, f := range tb.activeFightersLocked() {
		tickFabaoEffectEndOfRound(&f.fabaoEffect)
		if f.hp > 0 {
			prevHP := f.hp
			*effects = append(*effects, tickBuffsEndOfRound(&f.buffs, buffTickOptions{
				UnitID:          f.charID,
				HP:              &f.hp,
				MaxHP:           f.maxHP,
				MP:              &f.mp,
				MaxMP:           f.maxMP,
				AllowTypedRegen: true,
				EquipEffects:    f.baseStats.EquipEffects,
				GodBlessUsed:    &f.godBlessUsed,
			})...)
			if prevHP > 0 && f.hp <= 0 {
				f.diedThisRound = true
			}
		}
		if f.pet != nil && f.pet.HP > 0 {
			if len(f.pet.Buffs) > 0 {
				*effects = append(*effects, tickBuffsEndOfRound(&f.pet.Buffs, buffTickOptions{
					UnitID:          f.pet.ID,
					HP:              &f.pet.HP,
					MaxHP:           f.pet.MaxHP,
					MP:              &f.pet.MP,
					MaxMP:           f.pet.MaxMP,
					AllowTypedRegen: true,
				})...)
			}
			*cdEffects = append(*cdEffects, tickSkillCooldownsEndOfRound(f.pet.ID, f.pet.Cooldowns)...)
		}
		if f.hp > 0 {
			*cdEffects = append(*cdEffects, tickSkillCooldownsEndOfRound(f.charID, f.cooldowns)...)
		}
	}
}

func (tb *TeamBattle) stopAckTimerLocked() {
	if tb != nil {
		tb.ackCtrl.stopLocked()
	}
}

func (tb *TeamBattle) scheduleAckTimeoutLocked(expectedRound int32) {
	if tb == nil {
		return
	}
	tb.ackCtrl.scheduleForActionsLocked(!tb.finished && tb.awaitingAck, tb.roundActionCount, func() {
		tb.handleAckTimeout(expectedRound)
	})
}

func (tb *TeamBattle) handleAckTimeout(expectedRound int32) {
	if tb == nil {
		return
	}
	var out []battleOutboundPacket
	var finishedOutcome int8
	var participants []*teamFighter

	tb.mu.Lock()
	if tb.finished || !tb.awaitingAck || tb.round != expectedRound {
		tb.mu.Unlock()
		return
	}
	tb.stopAckTimerLocked()
	tb.awaitingAck = false
	actionCount := tb.roundActionCount
	var missing []string
	for _, af := range tb.activeFightersLocked() {
		if !af.ackReceived {
			missing = append(missing, fmt.Sprintf("%s(%d)", af.name, af.charID))
			if !tb.pendingEnd {
				af.needTurnReopen = true
			}
		}
	}
	if tb.pendingEnd {
		finishedOutcome = tb.outcome
		participants = tb.finishLocked(&out, finishedOutcome)
		tb.mu.Unlock()
		if len(missing) > 0 {
			log.Printf("[Battle] 组队战动画确认超时(第%d回合, 动作数=%d, 结束阶段): %s", expectedRound, actionCount, strings.Join(missing, ", "))
		}
		flushBattleOutboundPackets(out)
		tb.postFinishRewardAndCleanup(finishedOutcome, participants)
		return
	}
	tb.advanceRoundLocked(&out)
	tb.mu.Unlock()
	if len(missing) > 0 {
		log.Printf("[Battle] 组队战动画确认超时(第%d回合, 动作数=%d): %s", expectedRound, actionCount, strings.Join(missing, ", "))
	}
	flushBattleOutboundPackets(out)
}

func (tb *TeamBattle) HandleAck(sess Session) {
	if tb == nil || sess == nil {
		return
	}
	var out []battleOutboundPacket
	var finishedOutcome int8
	var participants []*teamFighter

	tb.mu.Lock()
	if tb.finished {
		tb.mu.Unlock()
		return
	}
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil || f.fled || f.disconnected {
		tb.mu.Unlock()
		return
	}
	if !tb.awaitingAck {
		// 超时提前开回合会打断尚未播完的客户端动画，收到迟到确认后补发一次进入回合以恢复操作输入框
		if f.needTurnReopen && !tb.pendingEnd {
			f.needTurnReopen = false
			if f.pendingCmd == nil && !f.autoBattle && f.session != nil && !f.session.IsClosed() {
				out = append(out, battleOutboundPacket{dst: f.session, pkt: newBattleEnterTurnPacket(f.charID, tb.round)})
				tb.scheduleManualTurnTimeoutLocked(tb.round)
			}
		}
		tb.mu.Unlock()
		flushBattleOutboundPackets(out)
		return
	}
	f.ackReceived = true

	allAcked := true
	for _, af := range tb.activeFightersLocked() {
		if !af.ackReceived {
			allAcked = false
			break
		}
	}
	if !allAcked {
		tb.mu.Unlock()
		return
	}

	tb.stopAckTimerLocked()
	tb.awaitingAck = false
	if tb.pendingEnd {
		finishedOutcome = tb.outcome
		participants = tb.finishLocked(&out, finishedOutcome)
		tb.mu.Unlock()
		flushBattleOutboundPackets(out)
		tb.postFinishRewardAndCleanup(finishedOutcome, participants)
		return
	}

	tb.advanceRoundLocked(&out)
	tb.mu.Unlock()
	flushBattleOutboundPackets(out)
}

func (tb *TeamBattle) advanceRoundLocked(out *[]battleOutboundPacket) {
	tb.round++
	tb.followUpHitThisRound = nil
	tb.turnOpenedAt = time.Now()
	var startEffects []BattleEffect
	for _, f := range tb.fighters {
		if !f.fled && !f.disconnected {
			startEffects = append(startEffects, collectStartOfRoundManaRegenEffects(f.charID, f.hp, &f.mp, f.maxMP, f.buffs, f.baseStats.EquipEffects)...)
			if f.pet != nil && f.pet.HP > 0 {
				startEffects = append(startEffects, collectStartOfRoundManaRegenEffects(f.pet.ID, f.pet.HP, &f.pet.MP, f.pet.MaxMP, f.pet.Buffs, battleEquipEffects{})...)
			}
		}
	}
	if len(startEffects) > 0 {
		tb.emitAllLocked(out, newBattleImmediateEffectsPacket(startEffects...))
	}
	for i, f := range tb.fighters {
		f.pendingCmd = nil
		f.pendingPetCmd = nil
		f.defending = false
		f.guardTargetID = 0
		f.ackReceived = false
		if f.pet != nil {
			f.pet.defending = false
			f.pet.guardTargetID = 0
		}
		if !f.fled && !f.disconnected && f.session != nil && !f.session.IsClosed() {
			for _, availPkt := range buildBattleSkillAvailabilityPackets(&f.skillAvail, battleSkillAvailContext{
				Player:          f.player,
				HP:              f.hp,
				MaxHP:           effectiveBattleMaxHP(f.maxHP, f.buffs),
				MP:              f.mp,
				SP:              f.sp,
				Cooldowns:       f.cooldowns,
				FabaoUsedCounts: f.fabaoCastCounts,
				OwnPet:          f.pet,
			}) {
				*out = append(*out, battleOutboundPacket{dst: f.session, pkt: availPkt})
			}
			enterCountdown := int32(30)
			if f.autoBattle && f.restoreClientAuto {
				enterCountdown = 1
			}
			*out = append(*out, battleOutboundPacket{dst: f.session, pkt: newBattleEnterTurnPacketWithCountdown(f.charID, tb.round, enterCountdown)})
			if f.autoBattle {
				tb.scheduleFighterAutoTurnLocked(i, tb.round)
			}
		}
	}
	tb.scheduleManualTurnTimeoutLocked(tb.round)
	appendSpectatorEnterTurn(out, tb.spectators, tb.round)
}

func (tb *TeamBattle) HandleDisconnect(sess Session) {
	if tb == nil || sess == nil {
		return
	}
	var out []battleOutboundPacket
	var finishedOutcome int8
	var participants []*teamFighter
	var dcFighter *teamFighter

	tb.mu.Lock()
	if tb.finished {
		tb.mu.Unlock()
		return
	}
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil || f.disconnected {
		tb.mu.Unlock()
		return
	}
	f.disconnected = true
	f.stopAutoTimer()
	f.pendingCmd = nil
	f.pendingPetCmd = nil
	f.autoBattle = false
	f.restoreClientAuto = false
	f.preserveRestoredPetAuto = false
	f.autoPetCmd = nil
	f.needTurnReopen = false
	dcFighter = f

	active := tb.activeFightersLocked()
	if len(active) == 0 {
		finishedOutcome = BattleOutcomeFled
		participants = tb.finishLocked(&out, BattleOutcomeFled)
		tb.mu.Unlock()
		flushBattleOutboundPackets(out)
		tb.releaseSingleFighterSession(dcFighter)
		tb.postFinishRewardAndCleanup(finishedOutcome, participants)
		return
	}
	appendSpectatorPacket(&out, tb.spectators, newBattleUnitFledPacket(dcFighter.charID))
	if dcFighter.pet != nil {
		appendSpectatorPacket(&out, tb.spectators, newBattleUnitFledPacket(dcFighter.pet.ID))
	}

	if tb.awaitingAck {
		allAcked := true
		for _, af := range active {
			if !af.ackReceived {
				allAcked = false
				break
			}
		}
		if allAcked {
			tb.stopAckTimerLocked()
			tb.awaitingAck = false
			if tb.pendingEnd {
				finishedOutcome = tb.outcome
				participants = tb.finishLocked(&out, finishedOutcome)
				tb.mu.Unlock()
				flushBattleOutboundPackets(out)
				tb.releaseSingleFighterSession(dcFighter)
				tb.postFinishRewardAndCleanup(finishedOutcome, participants)
				return
			}
			tb.advanceRoundLocked(&out)
		}
	} else if !tb.pendingEnd && tb.allLivingReadyLocked() {
		tb.resolveRoundLocked(&out)
	}
	toggleSyncs := tb.drainPendingToggleSyncsLocked()
	tb.mu.Unlock()

	flushBattleOutboundPackets(out)
	flushPendingToggleSyncs(toggleSyncs)
	tb.releaseSingleFighterSession(dcFighter)
}

func (tb *TeamBattle) finishLocked(out *[]battleOutboundPacket, outcome int8) []*teamFighter {
	if tb.finished {
		return nil
	}
	tb.stopAckTimerLocked()
	tb.manualTurnCtrl.stopLocked()
	tb.finished = true
	tb.awaitingAck = false
	tb.pendingEnd = false
	tb.outcome = outcome

	var participants []*teamFighter
	for _, f := range tb.fighters {
		if f == nil {
			continue
		}
		f.stopAutoTimer()
		f.pendingCmd = nil
		f.pendingPetCmd = nil
		f.autoBattle = false
		f.autoPetCmd = nil
		f.needTurnReopen = false
		if !f.fled {
			participants = append(participants, f)
		}
	}
	return participants
}

func (tb *TeamBattle) releaseSingleFighterSession(f *teamFighter) {
	if f == nil || f.session == nil {
		return
	}
	tb.mu.Lock()
	if f.restored {
		tb.mu.Unlock()
		return
	}
	f.restored = true
	tb.mu.Unlock()

	sess := f.session
	sess.SessionLock()
	if sess.BattleState().Battle != nil && sess.BattleState().Battle.team == tb {
		sess.BattleState().Battle.active = false
		sess.BattleState().Battle = nil
	}
	var autoRestore player.PostBattleAutoRestoreResult
	if sess.Player() != nil {
		sess.Player().State = player.StateNone
		if f.hp > 0 {
			sess.Player().HP = clampPositiveInt32(f.hp, 1, sess.Player().TotalStats.MaxHP)
		} else {
			sess.Player().HP = 1
		}
		sess.Player().MP = f.mp
		sess.Player().SP = f.sp
		if f.pet != nil {
			sess.Player().RestoreActivePetVitalsAfterBattle(f.pet.HP, f.pet.MP, false)
		}
		autoRestore = sess.Player().ApplyPostBattleAutoRestore()
	}
	sess.SetSuppressNextBattleMapReload(true)
	closed := sess.IsClosed()
	if !closed {
		var petModelID int32
		if f.pet != nil {
			petModelID = f.pet.ModelID
		}
		for _, resetPkt := range buildBattleSkillAvailabilityResetPackets(&f.skillAvail, sess.Player(), petModelID) {
			_ = sess.SendPacket(resetPkt)
		}
		sess.SendPostBattleAutoRestoreNotice(autoRestore)
		sess.SyncWealth()
		sess.SyncVitals()
		if f.pet != nil {
			sess.SyncActivePetVitals()
		}
		_ = sess.SavePlayer()
		if f.fled {
			sess.SendSystemNotice(fmt.Sprintf("已脱离与【%s】的战斗。", tb.enemies[0].Name))
		}
	}
	sess.SessionUnlock()
	tb.env.broadcastCombatFlag(f.charID, false)
}

func (tb *TeamBattle) postFinishRewardAndCleanup(outcome int8, participants []*teamFighter) {
	tb.mu.Lock()
	drainedSpectators := drainBattleSpectators(&tb.spectators)
	towerHook := tb.towerHook
	tb.towerHook = nil
	tb.mu.Unlock()

	enemyName := "敌方目标"
	if len(tb.enemies) > 0 && tb.enemies[0].Name != "" {
		enemyName = tb.enemies[0].Name
	}

	var sharedFireTier int8
	var hasSharedFireDrop bool
	if outcome == BattleOutcomeVictory && isTrialBattleNPC(tb.npcDef) {
		sharedFireTier, hasSharedFireDrop = rollTrialFireEssenceDrop()
	}

	for _, f := range participants {
		if f == nil || f.session == nil {
			continue
		}
		tb.mu.Lock()
		if f.restored {
			tb.mu.Unlock()
			continue
		}
		f.restored = true
		tb.mu.Unlock()

		sess := f.session
		var rewardRes pveVictoryRewardResult
		var autoRestore player.PostBattleAutoRestoreResult
		sess.SessionLock()
		if sess.BattleState().Battle != nil && sess.BattleState().Battle.team == tb {
			sess.BattleState().Battle.active = false
			sess.BattleState().Battle = nil
		}
		if sess.Player() != nil {
			sess.Player().State = player.StateNone
			if f.hp > 0 {
				sess.Player().HP = clampPositiveInt32(f.hp, 1, sess.Player().TotalStats.MaxHP)
			} else {
				sess.Player().HP = 1
			}
			sess.Player().MP = f.mp
			sess.Player().SP = f.sp
			if f.pet != nil {
				sess.Player().RestoreActivePetVitalsAfterBattle(f.pet.HP, f.pet.MP, false)
			}
			if outcome == BattleOutcomeVictory {
				rewardRes = applyPvEVictoryRewards(sess.Player(), tb.npcDef, towerHook, sharedFireTier, hasSharedFireDrop && !f.disconnected && !sess.IsClosed(), false)
			}
			autoRestore = sess.Player().ApplyPostBattleAutoRestore()
		}
		sess.SetSuppressNextBattleMapReload(true)
		closed := sess.IsClosed()
		if !closed && !f.disconnected {
			if outcome == BattleOutcomeVictory {
				tb.env.sendPvEVictoryRewardBanner(sess, rewardRes)
			}
			_ = sess.SendPacket(newBattleFinishPacket(f.charID))
			var petModelID int32
			if f.pet != nil {
				petModelID = f.pet.ModelID
			}
			for _, resetPkt := range buildBattleSkillAvailabilityResetPackets(&f.skillAvail, sess.Player(), petModelID) {
				_ = sess.SendPacket(resetPkt)
			}
			if outcome == BattleOutcomeVictory {
				tb.env.sendPvEVictoryDropSyncs(sess, rewardRes)
			}
			tb.env.sendPvEBattleOutcomeNotices(sess, outcome, enemyName, tb.npcDef)
			sess.SendPostBattleAutoRestoreNotice(autoRestore)
			sess.SyncVitals()
			if f.pet != nil {
				sess.SyncActivePetVitals()
			}
			_ = sess.SavePlayer()
		}
		sess.SessionUnlock()
		if tb.env != nil {
			tb.env.broadcastCombatFlag(f.charID, false)
		}
	}

	if len(drainedSpectators) > 0 {
		finishSpectators(drainedSpectators, "观战的战斗已结束。")
	}

	if towerHook != nil {
		leaderSess, _ := tb.env.getSceneSession(tb.leaderID)
		tb.env.notifyTowerBattleFinished(towerHook, outcome, leaderSess)
	}
}

func (tb *TeamBattle) ApplyToggleSkill(sess Session, skillName string, logic *config.SkillLogic, skillLevel int16) {
	if tb == nil || sess == nil || logic == nil || logic.Buff == nil {
		return
	}
	var out []battleOutboundPacket
	var ab ActiveBuff
	tb.mu.Lock()
	if tb.finished {
		tb.mu.Unlock()
		return
	}
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil || f.fled || f.disconnected {
		tb.mu.Unlock()
		return
	}
	f.toggleSkill = skillName
	ab = buildActiveBuffFromSkill(logic, skillName, skillLevel)
	var introEffects []BattleEffect
	for _, target := range tb.fighters {
		if target == nil || target.fled || target.disconnected {
			continue
		}
		introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(target.charID, f.charID, &target.hp, target.maxHP, &target.buffs, nil, false)...)
		if target.pet != nil {
			introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(target.pet.ID, f.charID, &target.pet.HP, target.pet.MaxHP, &target.pet.Buffs, nil, false)...)
		}
	}
	if isTeamWideToggleLogic(logic) {
		for _, target := range tb.fighters {
			if target == nil || target.fled || target.disconnected {
				continue
			}
			if target.hp > 0 {
				introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(target.charID, f.charID, &target.hp, target.maxHP, &target.buffs, &ab, false)...)
				introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(target.charID, target.hp, &target.mp, target.maxMP, []ActiveBuff{ab}, target.baseStats.EquipEffects)...)
			}
			if target.pet != nil && target.pet.HP > 0 {
				introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(target.pet.ID, f.charID, &target.pet.HP, target.pet.MaxHP, &target.pet.Buffs, &ab, false)...)
				introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(target.pet.ID, target.pet.HP, &target.pet.MP, target.pet.MaxMP, []ActiveBuff{ab}, battleEquipEffects{})...)
			}
		}
	} else {
		introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(f.charID, f.charID, &f.hp, f.maxHP, &f.buffs, &ab, false)...)
		introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(f.charID, f.hp, &f.mp, f.maxMP, []ActiveBuff{ab}, f.baseStats.EquipEffects)...)
	}
	if len(introEffects) > 0 {
		tb.emitAllLocked(&out, newBattleImmediateEffectsPacket(introEffects...))
	}
	tb.mu.Unlock()

	flushBattleOutboundPackets(out)
	sess.SendSystemNotice(fmt.Sprintf("系统：【%s】已在进入战斗时启动，永久增益已生效！", skillName))
}

// ClearToggleSkill 组队战中关闭常驻开关技并同步清除旧状态图标
func (tb *TeamBattle) ClearToggleSkill(sess Session) {
	if tb == nil || sess == nil {
		return
	}
	var out []battleOutboundPacket
	tb.mu.Lock()
	if tb.finished {
		tb.mu.Unlock()
		return
	}
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil || f.fled || f.disconnected {
		tb.mu.Unlock()
		return
	}
	f.toggleSkill = ""
	var clearEffects []BattleEffect
	for _, target := range tb.fighters {
		if target == nil || target.fled || target.disconnected {
			continue
		}
		clearEffects = append(clearEffects, applyOrClearToggleBuffWithMaxHP(target.charID, f.charID, &target.hp, target.maxHP, &target.buffs, nil, false)...)
		if target.pet != nil {
			clearEffects = append(clearEffects, applyOrClearToggleBuffWithMaxHP(target.pet.ID, f.charID, &target.pet.HP, target.pet.MaxHP, &target.pet.Buffs, nil, false)...)
		}
	}
	if len(clearEffects) > 0 {
		tb.emitAllLocked(&out, newBattleImmediateEffectsPacket(clearEffects...))
	}
	tb.mu.Unlock()
	flushBattleOutboundPackets(out)
}

func (tb *TeamBattle) UpdateAutoSkillPreference(sess Session, enabled bool) {
	if tb == nil || sess == nil {
		return
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	if tb.finished {
		return
	}
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil {
		return
	}
	f.autoSkillState.autoSkillCleared = !enabled
	f.autoSkillState.preferPanelAutoSkill = true
}
