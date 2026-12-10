package app

import (
	"fmt"
	"log"
	"math"
	"sort"
	"sync"
	"time"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

type teamFighter struct {
	session        *GameSession
	player         *Player
	charID         int32
	position       int16
	name           string
	sectID         int16
	avatarID       int16
	level          int16
	modelID        int32
	hp             int32
	maxHP          int32
	mp             int32
	maxMP          int32
	sp             int16
	maxSP          int16
	baseStats      battleCombatantStats
	speed          int16
	curseResist    int16
	guardedBy      *teamFighter
	buffs          []ActiveBuff
	cooldowns      map[int32]*skillCooldownState
	toggleSkill    string
	pendingCmd     *battleSubmittedCommand
	autoBattle     bool
	autoCmd        *BattleCommand
	autoTimer      *time.Timer
	ackReceived    bool
	defending      bool
	fled           bool
	disconnected   bool
	autoSkillState battleAutoSkillState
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
	mu            sync.Mutex
	leaderID      int32
	npcDef        *npc.Definition
	fighters      []*teamFighter
	enemies       []BattleEnemyCombatant
	round         int32
	nextEffectKey int16
	turnOpenedAt  time.Time
	awaitingAck   bool
	ackTimer      *time.Timer
	pendingEnd    bool
	outcome       int8
	finished      bool
	spectators    []*spectateSession
}

func newTeamFighterFromPlayer(sess *GameSession, p *Player, pos int16) *teamFighter {
	p.RecalculateStats()
	if p.HP <= 0 {
		p.HP = p.TotalStats.MaxHP
	}
	if p.MP < 0 {
		p.MP = 0
	}

	modelID := p.SpriteID
	if modelID <= 0 {
		modelID = trialPlayerModelID
	}
	weaponClass, _, _ := resolvePlayerWeaponAppearance(p)
	modelID = resolveBattleSpriteID(modelID, weaponClass, p.SectCode)
	name := p.Name
	if name == "" {
		name = "玩家"
	}
	maxSP := p.TotalStats.MaxSP
	if maxSP <= 0 {
		maxSP = 100
	}
	speed := p.TotalStats.Speed
	if speed <= 0 {
		speed = 100
	}
	baseStats := capturePlayerCombatantStats(p, p.CharID, true)

	return &teamFighter{
		session:     sess,
		player:      p,
		charID:      p.CharID,
		position:    pos,
		name:        name,
		sectID:      p.SectID,
		avatarID:    ResolvePlayerAvatarID(p.SpriteID, p.RaceCode, p.Gender),
		level:       int16(p.Level),
		modelID:     modelID,
		hp:          p.HP,
		maxHP:       p.TotalStats.MaxHP,
		mp:          p.MP,
		maxMP:       p.TotalStats.MaxMP,
		sp:          p.SP,
		maxSP:       maxSP,
		baseStats:   baseStats,
		speed:       speed,
		curseResist: p.TotalStats.CurseResist,
		cooldowns:   make(map[int32]*skillCooldownState),
	}
}

func (s *GameSession) startTeamBattleWithEnemies(npcDef *npc.Definition, enemies []BattleEnemyCombatant, followerIDs []int32) bool {
	if s == nil || s.player == nil || len(enemies) == 0 || len(followerIDs) == 0 {
		return false
	}

	config.CheckAndReloadIfModified()
	p := s.player
	leaderMapID := p.MapID
	if s.scene != nil && s.scene.MapID > 0 {
		leaderMapID = s.scene.MapID
	}
	leaderX, leaderY := p.X, p.Y

	s.ensureCharacterSkills()
	s.sendCharacterSkillList()
	leaderFighter := newTeamFighterFromPlayer(s, p, 1)
	leaderFighter.toggleSkill = s.resolveToggleSkillNameLocked()

	fighters := make([]*teamFighter, 0, maxTeamMembers)
	fighters = append(fighters, leaderFighter)
	followers := make([]*teamFighter, 0, len(followerIDs))

	for _, memberID := range followerIDs {
		if len(fighters) >= maxTeamMembers {
			break
		}
		member, ok := GlobalSceneHub.GetSession(memberID)
		if !ok || member == nil || member == s || member.isClosed() {
			continue
		}

		member.mu.Lock()
		if member.closed.Load() || member.stage != StageInWorld || member.player == nil ||
			(member.battle != nil && member.battle.active) || member.spectating != nil {
			member.mu.Unlock()
			continue
		}
		memberMapID := member.player.MapID
		if member.scene != nil && member.scene.MapID > 0 {
			memberMapID = member.scene.MapID
		}
		if memberMapID != leaderMapID {
			member.mu.Unlock()
			continue
		}

		member.player.X = leaderX
		member.player.Y = leaderY
		member.ensureCharacterSkills()
		member.sendCharacterSkillList()
		pos := int16(len(fighters) + 1)
		tf := newTeamFighterFromPlayer(member, member.player, pos)
		tf.toggleSkill = member.resolveToggleSkillNameLocked()
		member.mu.Unlock()

		GlobalSceneHub.UpdatePosition(memberID, leaderMapID, leaderX, leaderY)
		fighters = append(fighters, tf)
		followers = append(followers, tf)
	}

	if len(fighters) <= 1 {
		return false
	}

	normEnemies := make([]BattleEnemyCombatant, len(enemies))
	copy(normEnemies, enemies)
	normalizeBattleEnemies(normEnemies)

	tb := &TeamBattle{
		leaderID:      p.CharID,
		npcDef:        npcDef,
		fighters:      fighters,
		enemies:       normEnemies,
		round:         1,
		nextEffectKey: 1,
		turnOpenedAt:  time.Now(),
	}

	attachSessionBattle := func(sess *GameSession, tf *teamFighter) {
		primary := normEnemies[0]
		bsEnemies := make([]BattleEnemyCombatant, len(normEnemies))
		copy(bsEnemies, normEnemies)
		sess.battle = &BattleSession{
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
		}
		if sess.player != nil {
			sess.player.State = StateWaitingCommand
		}
		sess.suppressNextBattleMapReload = false
	}

	attachSessionBattle(s, leaderFighter)
	for _, tf := range followers {
		tf.session.mu.Lock()
		attachSessionBattle(tf.session, tf)
		tf.session.mu.Unlock()
	}

	var unitPackets []*protocol.Packet
	for _, tf := range fighters {
		appendBattlePlayerPackets(
			&unitPackets,
			tf.charID, tf.modelID, tf.level, tf.avatarID, 1,
			tf.hp, tf.maxHP, tf.mp, tf.maxMP,
			tf.name, tf.sp, tf.position, tf.player,
		)
	}
	for i, enemy := range normEnemies {
		unitPackets = append(unitPackets, newBattleEnemyCombatantPacket(enemy, int16(i+1)))
	}

	introEffects := tb.computeStartToggleEffects()
	var introPkt *protocol.Packet
	if len(introEffects) > 0 {
		introPkt = newBattleImmediateEffectsPacket(introEffects...)
	}

	for _, tf := range fighters {
		if tf.session == nil || tf.session.isClosed() {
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
		_ = tf.session.SendPacket(newBattleEnterTurnPacket(tf.charID, 1))
		broadcastPlayerCombatFlag(tf.charID, true)
	}

	log.Printf("[Battle] 队伍战: 队长 %s(%d) 共%d人 vs %s(Lv%d HP:%d/%d)",
		p.Name, p.CharID, len(fighters), normEnemies[0].Name, normEnemies[0].Level, normEnemies[0].HP, normEnemies[0].MaxHP)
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
		addOrRefreshBuffInSlice(&tf.buffs, ab)
		out = append(out, buffBattleEffect(tf.charID, ab, ab.DisplayText))
	}
	return out
}

func (tb *TeamBattle) takeEffectKey() int16 {
	return nextBattleEffectKey(&tb.nextEffectKey)
}

func (tb *TeamBattle) fighterBySessionLocked(sess *GameSession) (int, *teamFighter) {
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
	}
	return true
}

func (tb *TeamBattle) allLivingReadyLocked() bool {
	hasActiveLiving := false
	for _, f := range tb.activeFightersLocked() {
		if f.hp <= 0 {
			continue
		}
		hasActiveLiving = true
		if f.pendingCmd == nil {
			return false
		}
	}
	return hasActiveLiving
}

func (tb *TeamBattle) emitAllLocked(out *[]battleOutboundPacket, pkt *protocol.Packet) {
	if pkt == nil {
		return
	}
	for _, f := range tb.activeFightersLocked() {
		if f.session != nil && !f.session.isClosed() {
			*out = append(*out, battleOutboundPacket{dst: f.session, pkt: pkt})
		}
	}
	appendSpectatorPacket(out, tb.spectators, pkt)
}

func (tb *TeamBattle) emitActionWithEffectsLocked(
	out *[]battleOutboundPacket,
	attackerID, actionType, attackerEffect, targetID, targetEffect int32,
	actionName string,
	effects ...BattleEffect,
) {
	effectKey := tb.takeEffectKey()
	if len(effects) > 0 {
		tb.emitAllLocked(out, newBattleEffectsPacket(effectKey, effects...))
	}
	actionType, actionName = normalizeBattleActionMeta(actionType, targetEffect, actionName)
	tb.emitAllLocked(out, newBattleActionPacket(
		tb.round, attackerID, targetID, actionType, attackerEffect, targetEffect, effectKey, actionName,
	))
}

func (tb *TeamBattle) IsTurnTimedOut() bool {
	if tb == nil {
		return false
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	return !tb.awaitingAck && !tb.turnOpenedAt.IsZero() && time.Since(tb.turnOpenedAt) >= battleAutoTimeout
}

func (tb *TeamBattle) ReopenTurnForAutoCancel(sess *GameSession) {
	if tb == nil || sess == nil {
		return
	}
	var out []battleOutboundPacket
	tb.mu.Lock()
	_, f := tb.fighterBySessionLocked(sess)
	if f != nil && !f.fled && !f.disconnected {
		f.stopAutoTimer()
		f.autoBattle = false
		f.autoCmd = nil
		if !tb.finished && !tb.awaitingAck && !tb.pendingEnd {
			f.pendingCmd = nil
			out = append(out, battleOutboundPacket{dst: sess, pkt: newBattleEnterTurnPacket(f.charID, tb.round)})
		}
	}
	tb.mu.Unlock()
	flushBattleOutboundPackets(out)
}

func (s *GameSession) applyAutoConfigForTeamFighterLocked(tb *TeamBattle, cmd *BattleCommand) {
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

	autoState.applyConfiguredSkill(s, cmd, s.player.CharID, enemyID)
}

func (s *GameSession) dispatchTeamBattleCommandLocked(pkt *protocol.Packet, b *BattleSession) {
	tb := b.team
	cmd, ok := parseBattleCommandPacket(pkt, b)
	if !ok {
		s.mu.Unlock()
		tb.ReopenTurnForAutoCancel(s)
		return
	}
	if cmd.IsReady101 {
		s.mu.Unlock()
		return
	}

	if cmd.Action == battleActionFlee {
		if cmd.Manual || cmd.Legacy || cmd.TargetID < 0 {
			s.mu.Unlock()
			tb.SubmitPlayerCommand(s, &battleSubmittedCommand{cmd: cmd})
			return
		}
		if tb.IsTurnTimedOut() {
			autoCmd := BattleCommand{
				Action:         battleActionNormal,
				Side:           int8(tb.round),
				ActorID:        b.playerUnitID,
				ActorPosition:  1,
				TargetID:       b.enemyUnitID,
				TargetPosition: 4,
				Confirmed:      1,
			}
			s.applyAutoConfigForTeamFighterLocked(tb, &autoCmd)
			sub := s.buildBattleSubmittedCommandLocked(autoCmd)
			sub.isAuto = true
			s.mu.Unlock()
			tb.SubmitPlayerCommand(s, sub)
			return
		}
		if cmd.ActorPosition == 2 {
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
		tb.ReopenTurnForAutoCancel(s)
		return
	}

	if cmd.ActorPosition == 2 {
		s.mu.Unlock()
		return
	}

	cmd.ActorID = b.playerUnitID
	cmd.ActorPosition = 1
	isAuto := !cmd.Manual && !cmd.Legacy
	if isAuto {
		tb.RecordClientAutoSelection(s, cmd)
		s.applyAutoConfigForTeamFighterLocked(tb, &cmd)
	}
	sub := s.buildBattleSubmittedCommandLocked(cmd)
	sub.isAuto = isAuto
	s.mu.Unlock()
	tb.SubmitPlayerCommand(s, sub)
}

func (tb *TeamBattle) RecordClientAutoSelection(sess *GameSession, cmd BattleCommand) {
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

func (tb *TeamBattle) scheduleFighterAutoTurnLocked(idx int, expectedRound int32) {
	if tb == nil || idx < 0 || idx >= len(tb.fighters) || tb.finished || tb.awaitingAck || tb.pendingEnd {
		return
	}
	f := tb.fighters[idx]
	if f == nil || f.fled || f.disconnected || f.hp <= 0 || !f.autoBattle || f.session == nil || f.session.isClosed() {
		return
	}
	f.stopAutoTimer()
	delay := autoBattleTurnDelay
	if delay <= 0 {
		delay = 500 * time.Millisecond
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
	if f == nil || f.fled || f.disconnected || f.hp <= 0 || !f.autoBattle || f.session == nil || f.session.isClosed() {
		tb.mu.Unlock()
		return
	}
	f.stopAutoTimer()

	needPlayer := f.pendingCmd == nil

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
	sess := f.session
	tb.mu.Unlock()

	if !needPlayer {
		return
	}

	sess.mu.Lock()
	if sess.closed.Load() || sess.player == nil || sess.battle == nil || sess.battle.team != tb {
		sess.mu.Unlock()
		return
	}
	sess.applyAutoConfigForTeamFighterLocked(tb, &autoCmd)
	sub := sess.buildBattleSubmittedCommandLocked(autoCmd)
	sub.isAuto = true
	sess.mu.Unlock()
	tb.SubmitPlayerCommand(sess, sub)
}

func (tb *TeamBattle) SubmitPlayerCommand(sess *GameSession, sub *battleSubmittedCommand) {
	if tb == nil || sess == nil || sub == nil {
		return
	}

	var out []battleOutboundPacket
	var finishedOutcome int8
	var participants []*teamFighter
	var fledFighter *teamFighter

	tb.mu.Lock()
	if tb.finished || tb.awaitingAck || tb.pendingEnd {
		tb.mu.Unlock()
		return
	}
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil || f.fled || f.disconnected {
		tb.mu.Unlock()
		return
	}

	if sub.cmd.Action == battleActionFlee {
		f.stopAutoTimer()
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
		f.autoCmd = nil
		f.pendingCmd = nil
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
		if tb.allLivingReadyLocked() {
			tb.resolveRoundLocked(&out)
		}
		tb.mu.Unlock()
		flushBattleOutboundPackets(out)
		tb.releaseSingleFighterSession(fledFighter)
		return
	}

	if f.hp <= 0 {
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

	if sub.isAuto {
		f.autoBattle = true
		cp := cmd
		f.autoCmd = &cp
	} else if cmd.Manual {
		f.stopAutoTimer()
		f.autoBattle = false
		f.autoCmd = nil
	}

	f.pendingCmd = sub
	tb.emitAllLocked(&out, newBattleReadyPacket(f.charID))

	if tb.allLivingReadyLocked() {
		tb.resolveRoundLocked(&out)
	}
	tb.mu.Unlock()

	flushBattleOutboundPackets(out)
}

func (tb *TeamBattle) resolveRoundLocked(out *[]battleOutboundPacket) {
	for _, f := range tb.fighters {
		f.stopAutoTimer()
		f.defending = false
		f.guardedBy = nil
	}

	// 护卫在回合伤害结算前建立保护关系（被冰冻跳过）
	for _, f := range tb.activeFightersLocked() {
		if f.hp <= 0 || f.pendingCmd == nil || f.pendingCmd.cmd.Action != battleActionGuard {
			continue
		}
		if isFrozenBuffs(f.buffs) {
			f.pendingCmd = nil
			tb.emitActionWithEffectsLocked(
				out, f.charID, battleActionClientInstant, 0, 0, 0, "冰冻",
				actionMarkerBattleEffect(f.charID),
			)
			continue
		}
		target := tb.findFighterByCharIDLocked(f.pendingCmd.cmd.TargetID)
		if target != nil && target.hp > 0 && target != f {
			target.guardedBy = f
			tb.emitActionWithEffectsLocked(
				out, f.charID, battleActionClientInstant, 0, target.charID, 0, "护卫",
				actionMarkerBattleEffect(target.charID),
			)
		}
		f.pendingCmd = nil
	}

	// 防御在双方攻击前立即生效并播放姿态与飘字
	for _, f := range tb.activeFightersLocked() {
		if f.hp <= 0 || f.pendingCmd == nil || f.pendingCmd.cmd.Action != battleActionDefend || isFrozenBuffs(f.buffs) {
			continue
		}
		f.defending = true
		f.sp = clampInt16(int32(f.sp)+int32(defaultBattleDefendSPGain), 0, int32(f.maxSP))
		tb.emitActionWithEffectsLocked(
			out, f.charID, battleActionClientFloat, 0, 0, 0, "防御",
			defendBattleEffect(f.charID, defaultBattleDefendSPGain),
		)
		f.pendingCmd = nil
	}

	actors := make([]*teamFighter, 0, len(tb.fighters))
	for _, f := range tb.activeFightersLocked() {
		if f.hp > 0 && f.pendingCmd != nil {
			actors = append(actors, f)
		}
	}
	sort.SliceStable(actors, func(i, j int) bool {
		if actors[i].speed != actors[j].speed {
			return actors[i].speed > actors[j].speed
		}
		return actors[i].position < actors[j].position
	})

	for _, f := range actors {
		if tb.allEnemiesDeadLocked() {
			break
		}
		if f.hp <= 0 || f.pendingCmd == nil {
			continue
		}
		tb.executeFighterCommandLocked(out, f, f.pendingCmd)
		f.pendingCmd = nil
	}

	if !tb.allEnemiesDeadLocked() && !tb.allPlayersDeadLocked() {
		tb.executeEnemiesTurnLocked(out)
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
	}
	tb.emitAllLocked(out, newBattleRoundPlayPacket(tb.round))
	tb.awaitingAck = true
	tb.scheduleAckTimeoutLocked(tb.round)
}

func (tb *TeamBattle) findFighterByCharIDLocked(charID int32) *teamFighter {
	for _, f := range tb.activeFightersLocked() {
		if f.charID == charID {
			return f
		}
	}
	return nil
}

func (tb *TeamBattle) resolveGuardReceiverLocked(target *teamFighter, hitIndex int, breakGuardAfterFirst bool) *teamFighter {
	if target == nil {
		return nil
	}
	if hitIndex > 0 && breakGuardAfterFirst {
		return target
	}
	guard := target.guardedBy
	if guard != nil && guard.hp > 0 && !guard.fled && !guard.disconnected && !isFrozenBuffs(guard.buffs) {
		return guard
	}
	return target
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
		receiver := tb.resolveGuardReceiverLocked(target, hitIdx, logic.BreakGuardAfterFirstHit)
		if receiver == nil || receiver.hp <= 0 {
			break
		}
		defenderStats := receiver.toCombatStats(isMagical)
		hit, stepTargetEffect := calcMultiHitStepDamage(logic, hitIdx, caster, defenderStats, skillLevel)
		var stepEffects []BattleEffect
		if hit.IsDodged {
			stepEffects = append(stepEffects, textBattleEffect(receiver.charID, "闪避"))
		} else {
			dmg := hit.Amount
			if hitIdx == 0 || !logic.BreakGuardAfterFirstHit {
				if receiver.defending {
					dmg = int32(math.Max(1, math.Round(float64(dmg)*0.3)))
				}
			}
			if dmg < 1 {
				dmg = 1
			}
			stepEffects = append(stepEffects, applyBattleDamageToHP(receiver.charID, &receiver.hp, dmg))
		}
		tb.emitActionWithEffectsLocked(
			out, attackerID, battleActionSkill, logic.ClientAttackerEffect(), receiver.charID, stepTargetEffect, logic.Name, stepEffects...,
		)
	}
}

func (tb *TeamBattle) executeFighterCommandLocked(out *[]battleOutboundPacket, f *teamFighter, sub *battleSubmittedCommand) {
	if isFrozenBuffs(f.buffs) {
		tb.emitActionWithEffectsLocked(
			out, f.charID, battleActionClientInstant, 0, 0, 0, "冰冻",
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

	case battleActionUseItem:
		if sub.itemName == "" {
			return
		}
		targetID := f.charID
		effects := applyConsumableRestoreEffects(targetID, &f.hp, f.maxHP, &f.mp, f.maxMP, sub.itemHeal, sub.itemMana)
		tb.emitActionWithEffectsLocked(
			out, f.charID, battleActionClientInstant, 0, targetID, 0, sub.itemName,
			effects...,
		)

	case battleActionSkill:
		logic := sub.logic
		skillName := sub.skillName
		costMP := defaultBattleSkillMPCost
		if logic != nil && logic.CostMP > 0 {
			costMP = logic.CostMP
		}
		var cooldownRemaining int32
		if logic != nil && !logic.IsPassive {
			cooldownRemaining = getSkillCooldownRemaining(f.cooldowns, logic.ClientID)
			if cooldownRemaining > 0 && f.session != nil {
				*out = append(*out, battleOutboundPacket{
					dst: f.session,
					pkt: newSystemNoticePacket(fmt.Sprintf("%s冷却中，还需 %d 回合后才能继续使用。", skillName, cooldownRemaining)),
				})
			}
		}
		if cooldownRemaining == 0 && logic != nil && !logic.IsPassive && f.mp >= costMP {
			f.mp -= costMP
			f.sp = clampInt16(int32(f.sp)+int32(defaultBattleSkillSPGain), 0, int32(f.maxSP))

			isMagical := logic.Formula.EffectType != config.EffectTypePhysicalDamage
			caster := f.toCombatStats(isMagical)
			caster.DamageBonus += calcSkillDamageBonusFromBuffs(f.buffs, logic)

			var candidates []config.BattleStats
			primaryTargetID := cmd.TargetID
			if logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf {
				candidates = append(candidates, caster)
				targetValid := false
				for _, ally := range tb.activeFightersLocked() {
					if ally.hp > 0 && ally.charID != f.charID {
						candidates = append(candidates, config.BattleStats{
							ID:    ally.charID,
							Level: int32(ally.level),
							HP:    ally.hp,
							MaxHP: ally.maxHP,
							MP:    ally.mp,
							MaxMP: ally.maxMP,
						})
					}
					if ally.hp > 0 && ally.charID == primaryTargetID {
						targetValid = true
					}
				}
				if !targetValid || logic.Scope == config.SkillScopeSelf {
					primaryTargetID = f.charID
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
					candidates = append(candidates, buildEnemyConfigBattleStats(e, isMagical))
				}
			}

			if len(logic.HitRates) > 1 && logic.Scope == config.SkillScopeEnemy {
				enemy := tb.findEnemyLocked(primaryTargetID)
				if enemy == nil {
					return
				}
				hitsExecuted := 0
				for hitIdx := range logic.HitRates {
					if enemy.HP <= 0 {
						break
					}
					hitsExecuted++
					targetStats := buildEnemyConfigBattleStats(*enemy, isMagical)
					hit, stepTargetEffect := calcMultiHitStepDamage(logic, hitIdx, caster, targetStats, int32(sub.skillLvl))
					var stepEffects []BattleEffect
					if hit.IsDodged {
						stepEffects = append(stepEffects, textBattleEffect(enemy.ID, "闪避"))
					} else {
						dmg := hit.Amount
						if dmg <= 0 {
							dmg = defaultBattleSkillHitDamage
						}
						stepEffects = append(stepEffects, applyBattleDamageToHP(enemy.ID, &enemy.HP, dmg))
					}
					if hitIdx == 0 {
						if mpEff, ok := resourceBattleEffect(f.charID, "MP", costMP); ok {
							stepEffects = append(stepEffects, mpEff)
						}
						if cdEff, ok := applySkillCooldown(&f.cooldowns, f.charID, logic); ok {
							stepEffects = append(stepEffects, cdEff)
						}
					}
					if hitIdx == len(logic.HitRates)-1 && hitsExecuted == len(logic.HitRates) {
						if fatigueEff, ok := applyShuanglongFatigueIfNeeded(&f.buffs, f.charID, logic, int32(sub.skillLvl)); ok {
							stepEffects = append(stepEffects, fatigueEff)
						}
					}
					tb.emitActionWithEffectsLocked(
						out, f.charID, battleActionSkill, logic.ClientAttackerEffect(), enemy.ID, stepTargetEffect, skillName, stepEffects...,
					)
				}
				return
			}

			plan := logic.Execute(caster, int32(sub.skillLvl), primaryTargetID, candidates)

			var effects []BattleEffect

			for _, hit := range plan.Hits {
				if hit.IsHeal {
					tb.applyAllyHealLocked(&effects, hit.TargetID, hit.Amount)
				} else if logic.Formula.EffectType != 0 {
					dmg := hit.Amount
					if dmg <= 0 {
						dmg = defaultBattleSkillHitDamage
					}
					for i := range tb.enemies {
						if tb.enemies[i].ID == hit.TargetID && tb.enemies[i].HP > 0 {
							effects = append(effects, applyBattleDamageToHP(hit.TargetID, &tb.enemies[i].HP, dmg))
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
				} else {
					ab := buildActiveBuffFromSkill(logic, skillName, sub.skillLvl)
					if logic.Buff.TargetSelf || logic.Scope == config.SkillScopeSelf {
						addOrRefreshBuffInSlice(&f.buffs, ab)
						effects = append(effects, buffBattleEffect(f.charID, ab, ab.DisplayText))
					} else if logic.Scope == config.SkillScopeAlly {
						for _, hit := range plan.Hits {
							tb.applyAllyBuffLocked(hit.TargetID, ab)
							effects = append(effects, buffBattleEffect(hit.TargetID, ab, ab.DisplayText))
						}
					} else {
						for _, hit := range plan.Hits {
							for i := range tb.enemies {
								if tb.enemies[i].ID == hit.TargetID {
									addOrRefreshBuffInSlice(&tb.enemies[i].Buffs, ab)
									break
								}
							}
							effects = append(effects, buffBattleEffect(hit.TargetID, ab, ab.DisplayText))
						}
					}
				}
			}

			if mpEff, ok := resourceBattleEffect(f.charID, "MP", costMP); ok {
				effects = append(effects, mpEff)
			}
			if cdEff, ok := applySkillCooldown(&f.cooldowns, f.charID, logic); ok {
				effects = append(effects, cdEff)
			}
			actionTarget := primaryTargetID
			if len(plan.Hits) > 0 {
				actionTarget = plan.Hits[0].TargetID
			}
			tb.emitActionWithEffectsLocked(
				out, f.charID, battleActionSkill, plan.AttackerEffect, actionTarget, plan.TargetEffect, skillName, effects...,
			)
			return
		}
		fallthrough

	default:
		enemy := tb.findEnemyLocked(cmd.TargetID)
		if enemy == nil {
			return
		}
		buffed := f.toCombatStats(false)
		dmg := calcPvENormalAttackDamage(buffed, f.level, f.baseStats.PhysFlatDamage, enemy)
		dmgEff := applyBattleDamageToHP(enemy.ID, &enemy.HP, dmg)
		weaponClass, _, _ := resolvePlayerWeaponAppearance(f.player)
		var sectCode int8
		if f.player != nil {
			sectCode = f.player.SectCode
		}
		actType, attEff, tgtEff := resolveNormalAttackVisuals(sectCode, weaponClass)
		tb.emitActionWithEffectsLocked(
			out, f.charID, actType, attEff, enemy.ID, tgtEff, trialNormalAttackName,
			dmgEff,
		)
	}
}

func (tb *TeamBattle) applyAllyHealLocked(effects *[]BattleEffect, targetID, amount int32) {
	for _, ally := range tb.fighters {
		if ally.charID == targetID {
			actual := applyBattleHealToHP(&ally.hp, ally.maxHP, amount)
			*effects = append(*effects, healingBattleEffect(targetID, actual))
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
	}
}

func (tb *TeamBattle) executeEnemiesTurnLocked(out *[]battleOutboundPacket) {
	var livingEnemies []*BattleEnemyCombatant
	for i := range tb.enemies {
		if tb.enemies[i].HP > 0 {
			livingEnemies = append(livingEnemies, &tb.enemies[i])
		}
	}
	if len(livingEnemies) == 0 {
		return
	}

	for idx, enemy := range livingEnemies {
		if isFrozenBuffs(enemy.Buffs) {
			continue
		}
		var livingTargets []*teamFighter
		for _, f := range tb.activeFightersLocked() {
			if f.hp > 0 {
				livingTargets = append(livingTargets, f)
			}
		}
		if len(livingTargets) == 0 {
			return
		}
		rawTarget := livingTargets[idx%len(livingTargets)]
		if enemy.SkillName != "" {
			if enemyLogic := config.GetSkillLogic(enemy.SkillName); enemyLogic != nil && len(enemyLogic.HitRates) > 1 {
				casterStats := buildEnemyConfigBattleStats(*enemy, enemyLogic.Formula.EffectType != config.EffectTypePhysicalDamage)
				tb.ApplyGuardedMultiHitSkillLocked(out, enemy.ID, enemyLogic, casterStats, rawTarget, 1)
				continue
			}
		}
		target := tb.resolveGuardReceiverLocked(rawTarget, 0, false)
		buffedTarget := target.toCombatStats(false)
		playerDmg := calcEnemyNormalAttackDamage(
			enemy.PhysAtk,
			buffedTarget,
			target.defending,
			target.baseStats.PhysDamageReduce,
			target.baseStats.DamageReduce,
		)
		dmgEff := applyBattleDamageToHP(target.charID, &target.hp, playerDmg)

		tb.emitActionWithEffectsLocked(
			out, enemy.ID, battleActionNormal, 0, target.charID, 0, trialNormalAttackName, dmgEff,
		)

		if target.hp > 0 && !isFrozenBuffs(target.buffs) {
			if ok, cRate, atkRate, flatBonus, cName, cLvl, cVis := resolveEffectiveCounterSpec(target.player, nil, target.buffs); ok && battleRandFloat() < cRate {
				enemyStats := buildEnemyConfigBattleStats(*enemy, false)
				cDmg, _ := calcCounterAttackDamage(buffedTarget, enemyStats, atkRate, flatBonus, cLvl)
				cEff := applyBattleDamageToHP(enemy.ID, &enemy.HP, cDmg)
				cActType, cAttEff, cTgtEff := resolveCounterAttackVisuals(target.player, cVis)
				tb.emitActionWithEffectsLocked(
					out, target.charID, cActType, cAttEff, enemy.ID, cTgtEff, cName,
					cEff,
				)
				if tb.allEnemiesDeadLocked() {
					return
				}
			}
		}
	}

	if !tb.allEnemiesDeadLocked() && !tb.allPlayersDeadLocked() {
		var tickEffects []BattleEffect
		tb.tickFightersEndOfTurnBuffsLocked(&tickEffects)
		tb.tickEnemiesEndOfTurnBuffsLocked(&tickEffects)
		if len(tickEffects) > 0 {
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
					out, tickActorID, battleActionClientInstant, 0, 0, 0, "状态结算", tickEffects...,
				)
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
			SkipEffectRegen: true,
		})...)
	}
}

func (tb *TeamBattle) tickFightersEndOfTurnBuffsLocked(effects *[]BattleEffect) {
	for _, f := range tb.activeFightersLocked() {
		if f.hp <= 0 {
			continue
		}
		*effects = append(*effects, tickBuffsEndOfRound(&f.buffs, buffTickOptions{
			UnitID: f.charID,
			HP:     &f.hp,
			MaxHP:  f.maxHP,
			MP:     &f.mp,
			MaxMP:  f.maxMP,
		})...)
		*effects = append(*effects, tickSkillCooldownsEndOfRound(f.cooldowns, f.charID)...)
	}
}

func (tb *TeamBattle) stopAckTimerLocked() {
	if tb != nil && tb.ackTimer != nil {
		tb.ackTimer.Stop()
		tb.ackTimer = nil
	}
}

func (tb *TeamBattle) scheduleAckTimeoutLocked(expectedRound int32) {
	if tb == nil || tb.finished || !tb.awaitingAck {
		return
	}
	tb.stopAckTimerLocked()
	timeout := battleAckTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	tb.ackTimer = time.AfterFunc(timeout, func() {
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

func (tb *TeamBattle) HandleAck(sess *GameSession) {
	if tb == nil || sess == nil {
		return
	}
	var out []battleOutboundPacket
	var finishedOutcome int8
	var participants []*teamFighter

	tb.mu.Lock()
	if tb.finished || !tb.awaitingAck {
		tb.mu.Unlock()
		return
	}
	_, f := tb.fighterBySessionLocked(sess)
	if f == nil || f.fled || f.disconnected {
		tb.mu.Unlock()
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
	tb.turnOpenedAt = time.Now()
	for i, f := range tb.fighters {
		f.pendingCmd = nil
		f.defending = false
		f.ackReceived = false
		if !f.fled && !f.disconnected && f.session != nil && !f.session.isClosed() {
			*out = append(*out, battleOutboundPacket{dst: f.session, pkt: newBattleEnterTurnPacket(f.charID, tb.round)})
			if f.autoBattle && f.hp > 0 {
				tb.scheduleFighterAutoTurnLocked(i, tb.round)
			}
		}
	}
	appendSpectatorEnterTurn(out, tb.spectators, tb.round)
}

func (tb *TeamBattle) HandleDisconnect(sess *GameSession) {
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
	f.autoBattle = false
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
	tb.mu.Unlock()

	flushBattleOutboundPackets(out)
	tb.releaseSingleFighterSession(dcFighter)
}

func (tb *TeamBattle) finishLocked(out *[]battleOutboundPacket, outcome int8) []*teamFighter {
	if tb.finished {
		return nil
	}
	tb.stopAckTimerLocked()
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
		f.autoBattle = false
		if !f.fled {
			participants = append(participants, f)
			if !f.disconnected && f.session != nil && !f.session.isClosed() {
				*out = append(*out, battleOutboundPacket{dst: f.session, pkt: newBattleFinishPacket(f.charID)})
			}
		}
	}
	return participants
}

func (tb *TeamBattle) releaseSingleFighterSession(f *teamFighter) {
	if f == nil || f.session == nil {
		return
	}
	sess := f.session
	sess.mu.Lock()
	if sess.battle != nil && sess.battle.team == tb {
		sess.battle.active = false
		sess.battle = nil
	}
	if sess.player != nil {
		sess.player.State = StateNone
		if f.hp > 0 {
			sess.player.HP = f.hp
		} else {
			sess.player.HP = 1
		}
		sess.player.MP = f.mp
		sess.player.SP = f.sp
	}
	sess.suppressNextBattleMapReload = true
	closed := sess.closed.Load()
	sess.mu.Unlock()
	broadcastPlayerCombatFlag(f.charID, false)

	if !closed {
		sess.SyncWealth()
		sess.SyncVitals()
		_ = sess.SavePlayer()
		if f.fled {
			sess.SendSystemNotice(fmt.Sprintf("已脱离与【%s】的战斗。", tb.enemies[0].Name))
		}
	}
}

func (tb *TeamBattle) postFinishRewardAndCleanup(outcome int8, participants []*teamFighter) {
	tb.mu.Lock()
	drainedSpectators := drainBattleSpectators(&tb.spectators)
	tb.mu.Unlock()

	enemyName := "敌方目标"
	if len(tb.enemies) > 0 && tb.enemies[0].Name != "" {
		enemyName = tb.enemies[0].Name
	}

	for _, f := range participants {
		if f == nil || f.session == nil {
			continue
		}
		sess := f.session
		sess.mu.Lock()
		if sess.battle != nil && sess.battle.team == tb {
			sess.battle.active = false
			sess.battle = nil
		}
		if sess.player != nil {
			sess.player.State = StateNone
			if f.hp > 0 {
				sess.player.HP = f.hp
			} else {
				sess.player.HP = 1
			}
			sess.player.MP = f.mp
			sess.player.SP = f.sp
			if outcome == BattleOutcomeVictory && tb.npcDef != nil && tb.npcDef.Battle != nil {
				if tb.npcDef.Battle.WinExp > 0 {
					sess.player.AddExp(tb.npcDef.Battle.WinExp)
				}
				if tb.npcDef.Battle.WinSilver > 0 {
					sess.player.AddSilver(tb.npcDef.Battle.WinSilver)
				}
			}
		}
		sess.suppressNextBattleMapReload = true
		closed := sess.closed.Load()
		sess.mu.Unlock()
		broadcastPlayerCombatFlag(f.charID, false)

		if closed || f.disconnected {
			continue
		}

		sess.sendPvEBattleOutcomeNotices(outcome, enemyName, tb.npcDef)
		sess.SyncVitals()
		_ = sess.SavePlayer()
	}

	if len(drainedSpectators) > 0 {
		finishSpectators(drainedSpectators, "观战的战斗已结束。")
	}
}

func (tb *TeamBattle) ApplyToggleSkill(sess *GameSession, skillName string, logic *config.SkillLogic, skillLevel int16) {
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
	ab = buildActiveBuffFromSkill(logic, skillName, skillLevel)
	addOrRefreshBuffInSlice(&f.buffs, ab)
	introEffects := []BattleEffect{buffBattleEffect(f.charID, ab, ab.DisplayText)}
	tb.emitAllLocked(&out, newBattleImmediateEffectsPacket(introEffects...))
	tb.mu.Unlock()

	flushBattleOutboundPackets(out)
	sess.SendSystemNotice(fmt.Sprintf("系统：【%s】已在进入战斗时启动，永久增益已生效！", skillName))
}

func (tb *TeamBattle) UpdateAutoSkillPreference(sess *GameSession, enabled bool) {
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
