package battle

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"tw_wind/config"
	"tw_wind/lib/fuben"
	"tw_wind/lib/npc"
	"tw_wind/lib/pet"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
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
	pendingCmd      *battleSubmittedCommand
	pendingPetCmd   *battleSubmittedCommand
	ackReceived     bool
	fighterAutoState
	defending      bool
	godBlessUsed   bool
	fled           bool
	disconnected   bool
	restored       bool
	diedThisRound  bool
	autoSkillState battleAutoSkillState
}

func (f *teamFighter) toCombatStats(isMagical bool) config.BattleStats {
	snap := f.baseStats
	snap.Position = f.position
	snap.HP = f.hp
	snap.MP = f.mp
	return buildConfigBattleStats(snap, f.buffs, isMagical)
}

// TeamBattle 组队回合制 PvE 战斗状态
type TeamBattle struct {
	env                  *Env
	mu                   sync.Mutex
	leaderID             int32
	npcDef               *npc.Definition
	towerHook            *fuben.BattleHook
	fighters             []*teamFighter
	enemies              []BattleEnemyCombatant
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
	outcome              int8
	finished             bool
	spectators           []*spectateSession
	pendingToggleSyncs   []pendingToggleSync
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
			Buffs:           tf.buffs,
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
		out = append(out, applyStartOfBattleShadowHeart(tf.charID, tf.hp, tf.player, &tf.buffs)...)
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
		f.clearManualAuto()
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
		sub := e.buildSubmittedCmdOptLocked(s, cmd, tb.isPetCharmedForSession(s))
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
	sub := e.buildSubmittedCmdLocked(s, cmd)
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

func (tb *TeamBattle) markAutoRestoreOnDeathLocked(f *teamFighter) {
	if f != nil {
		f.markAutoRestoreOnDeath()
	}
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
			sub := tb.env.buildSubmittedCmdLocked(ent.sess, ent.playerCmd)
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
		sub := tb.env.buildSubmittedCmdLocked(sess, autoCmd)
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
			f.clearManualAuto()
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
		f.clearManualAuto()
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
		f.handleAwaitingAckSubmit(sub, f.hp, f.session, false, &out)
		tb.mu.Unlock()
		flushBattleOutboundPackets(out)
		return
	}

	if pkt, ok := f.consumeClientAutoRestore(sub.isAuto, sub.fromServerTimer, f.session); ok {
		out = append(out, battleOutboundPacket{dst: f.session, pkt: pkt})
	}

	if f.hp <= 0 {
		if f.handleDeadPlayerPreSubmit(sub, f.session, &f.pendingCmd, &out) {
			tb.emitAllLocked(&out, newBattleReadyPacket(f.charID))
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
		f.clearManualAuto()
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

	f.consumePreservedPetAuto(sub.isAuto, sub.fromServerTimer, &sub.cmd)
	cmd := sub.cmd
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
		f.handleAwaitingAckSubmit(sub, f.hp, f.session, true, &out)
		tb.mu.Unlock()
		flushBattleOutboundPackets(out)
		return
	}

	if pkt, ok := f.consumeClientAutoRestore(sub.isAuto, sub.fromServerTimer, f.session); ok {
		out = append(out, battleOutboundPacket{dst: f.session, pkt: pkt})
	}

	f.needTurnReopen = false
	if sub.isAuto {
		f.recordPetAuto(cmd)
	} else if cmd.Manual {
		f.clearManualAuto()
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
		effs, diedNow := tickCombatantUnitStartOfRound(combatantRoundTickUnit{
			UnitID:       f.charID,
			HP:           &f.hp,
			MaxHP:        f.maxHP,
			MP:           &f.mp,
			MaxMP:        f.maxMP,
			Buffs:        &f.buffs,
			EquipEffects: f.baseStats.EquipEffects,
			GodBlessUsed: &f.godBlessUsed,
			Pet:          f.pet,
		})
		startEffects = append(startEffects, effs...)
		if diedNow {
			f.diedThisRound = true
		}
	}
	startEffects = append(startEffects, tickEnemiesStartOfRound(tb.enemies)...)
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
