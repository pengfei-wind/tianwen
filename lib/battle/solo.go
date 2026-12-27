package battle

import (
	"fmt"
	"log"
	"math"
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

// BattleSession 单场回合制战斗状态
type BattleSession struct {
	active               bool
	round                int32
	nextEffectKey        int16
	followUpHitThisRound map[int32]bool
	npcDef           *npc.Definition
	playerUnitID     int32
	playerPosition   int16
	enemyUnitID      int32
	enemyNPCID       int32
	enemyName        string
	enemyTitle       string
	enemyLevel       int16
	enemySect        int16
	enemyModelID     int32
	enemyHP          int32
	enemyMaxHP       int32
	enemyMP          int32
	enemyMaxMP       int32
	enemies          []BattleEnemyCombatant
	playerBuffs      []ActiveBuff
	pet              *battlePetCombatant
	pendingPlayerCmd *BattleCommand
	pendingPetCmd    *BattleCommand
	autoPlayerCmd    *BattleCommand
	autoPetCmd       *BattleCommand
	playerGuardPet   bool
	playerDefending  bool
	godBlessUsed     bool
	autoTurnTimer    *time.Timer
	manualTurnCtrl   battleAckController
	ackCtrl          battleAckController
	turnOpenedAt     time.Time
	awaitingAck      bool
	needTurnReopen   bool
	roundActionCount int
	roundSync        battleRoundSyncTracker
	pendingEnd              bool
	outcome                 int8
	autoBattle              bool
	restoreClientAuto       bool
	preserveRestoredPetAuto bool
	autoSkillState          battleAutoSkillState
	cooldowns        map[int32]*skillCooldownState
	skillAvail       battleSkillAvailState
	fabaoCastCounts  map[int32]int32
	fabaoEffect      fabaoEffectState
	isSpar           bool
	sparPeerSession  Session
	spar             *SparBattle
	team             *TeamBattle
	towerHook        *fuben.BattleHook
	specMu           sync.Mutex
	spectators       []*spectateSession
	specClosed       bool
}

func (b *BattleSession) stopAutoTurnTimer() {
	if b != nil && b.autoTurnTimer != nil {
		b.autoTurnTimer.Stop()
		b.autoTurnTimer = nil
	}
}

func (b *BattleSession) stopManualTurnTimer() {
	if b != nil {
		b.manualTurnCtrl.stopLocked()
	}
}

func (b *BattleSession) takeEffectKey() int16 {
	if b == nil {
		return 1
	}
	return nextBattleEffectKey(&b.nextEffectKey)
}

func (b *BattleSession) firstLivingEnemy() *BattleEnemyCombatant {
	if b == nil {
		return nil
	}
	return firstLivingBattleEnemy(b.enemies)
}

func (b *BattleSession) findEnemy(id int32) *BattleEnemyCombatant {
	if b == nil {
		return nil
	}
	return findLivingBattleEnemy(b.enemies, id)
}

func (b *BattleSession) syncPrimaryEnemy() {
	if b == nil || len(b.enemies) == 0 {
		return
	}
	if alive := b.firstLivingEnemy(); alive != nil {
		b.enemyUnitID = alive.ID
		b.enemyNPCID = alive.NPCID
		b.enemyName = alive.Name
		b.enemyTitle = alive.Title
		b.enemyLevel = alive.Level
		b.enemyModelID = alive.ModelID
		b.enemyHP = alive.HP
		b.enemyMaxHP = alive.MaxHP
		b.enemyMP = alive.MP
		b.enemyMaxMP = alive.MaxMP
		return
	}
	b.enemyHP = 0
}

func (b *BattleSession) allEnemiesDead() bool {
	return b == nil || b.firstLivingEnemy() == nil
}

// soloSideAllDead 判断单人战斗中主角与出战宠物是否全部阵亡
func (e *Env) soloSideAllDead(s Session) bool {
	if s == nil || s.Player() == nil {
		return true
	}
	if s.Player().HP > 0 {
		return false
	}
	if s.BattleState().Battle != nil && s.BattleState().Battle.pet != nil && s.BattleState().Battle.pet.HP > 0 {
		return false
	}
	return true
}

func (b *BattleSession) addOrRefreshBuff(isAlly bool, targetID int32, buff ActiveBuff) {
	if b == nil {
		return
	}
	if isAlly {
		if targetID == b.playerUnitID {
			addOrRefreshBuffInSlice(&b.playerBuffs, buff)
		} else if b.pet != nil && targetID == b.pet.ID {
			addOrRefreshBuffInSlice(&b.pet.Buffs, buff)
		}
		return
	}

	for i := range b.enemies {
		if b.enemies[i].ID == targetID {
			addOrRefreshBuffInSlice(&b.enemies[i].Buffs, buff)
			return
		}
	}
}

// syncConsumedBagItem 扣减消耗品后更新背包格或移除空叠堆
func (e *Env) syncConsumedBagItem(s Session, item *player.Item, remaining, gridSlot int16) {
	if s == nil || item == nil {
		return
	}
	if remaining == 0 {
		s.SendInventoryRemove(item.InstanceID)
		return
	}
	s.SendItemSync(item, 0, gridSlot)
}

func (e *Env) buildSoloBattleCombatantPacketsLocked(s Session) []*protocol.Packet {
	if s.BattleState().Battle == nil || s.Player() == nil {
		return nil
	}
	b := s.BattleState().Battle
	p := s.Player()

	playerModel := p.SpriteID
	if playerModel <= 0 {
		playerModel = trialPlayerModelID
	}
	weaponClass, _, _ := player.ResolvePlayerWeaponAppearance(p)
	battleModel := player.ResolveBattleSpriteID(playerModel, weaponClass, p.SectCode)
	playerName := p.Name
	if playerName == "" {
		playerName = "玩家"
	}

	playerPos := b.playerPosition
	if playerPos < 1 {
		playerPos = 1
	}
	var packets []*protocol.Packet
	appendBattlePlayerPackets(
		&packets,
		b.playerUnitID,
		battleModel,
		int16(p.Level),
		player.ResolvePlayerAvatarID(p.SpriteID, p.RaceCode, p.Gender),
		1,
		p.HP,
		p.TotalStats.MaxHP,
		p.MP,
		p.TotalStats.MaxMP,
		playerName,
		p.SP,
		playerPos,
		p,
	)
	if b.pet != nil {
		packets = append(packets, newBattlePetCombatantPacket(b.pet))
	}
	for i, enemy := range b.enemies {
		packets = append(packets, newBattleEnemyCombatantPacket(enemy, int16(i+1)))
	}
	return packets
}

func (e *Env) sendBattleCombatants(s Session) {
	for _, pkt := range e.buildSoloBattleCombatantPacketsLocked(s) {
		_ = s.SendPacket(pkt)
	}
}

func (b *BattleSession) isEnemyUnitID(unitID int32) bool {
	if b == nil || unitID <= 0 {
		return false
	}
	for i := range b.enemies {
		if b.enemies[i].ID == unitID {
			return true
		}
	}
	return false
}

func (e *Env) sendBattleRawSyncAction(s Session, attackerID int32, effects ...BattleEffect) {
	b := s.BattleState().Battle
	if b == nil || attackerID <= 0 || len(effects) == 0 {
		return
	}
	effectKey := b.takeEffectKey()
	effPkt := newBattleEffectsPacket(effectKey, effects...)
	_ = s.SendPacket(effPkt)
	b.deliverToSpectators(effPkt)
	pkt := newBattleActionPacket(
		b.round,
		attackerID,
		0,
		battleActionClientInstant,
		0,
		0,
		effectKey,
		"",
	)
	_ = s.SendPacket(pkt)
	b.deliverToSpectators(pkt)
}

func (e *Env) sendBattleActionWithEffects(s Session, 
	attackerID int32,
	actionType int32,
	attackerEffect int32,
	targetID int32,
	targetEffect int32,
	actionName string,
	effects ...BattleEffect,
) {
	e.sendBattleActionWithHitsAndEffects(s,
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

func (e *Env) sendBattleActionWithHitsAndEffects(s Session,
	attackerID int32,
	actionType int32,
	hitCount int32,
	attackerEffect int32,
	targetID int32,
	targetEffect int32,
	actionName string,
	effects ...BattleEffect,
) {
	b := s.BattleState().Battle
	if b == nil {
		return
	}
	actionType, actionName = normalizeBattleActionMeta(actionType, targetEffect, actionName)
	targetID = resolveBattleActionTargetID(actionType, targetID, effects)
	isMonster := b.isEnemyUnitID(attackerID)
	if pacerID := b.roundSync.pacerActorForNextAction(attackerID, actionType, isMonster, effects); pacerID > 0 {
		e.sendBattleRawSyncAction(s, pacerID, battleBusyUnlockEffect(pacerID))
	}
	effectKey := b.takeEffectKey()
	if len(effects) > 0 {
		effPkt := newBattleEffectsPacket(effectKey, effects...)
		_ = s.SendPacket(effPkt)
		b.deliverToSpectators(effPkt)
	}
	b.roundActionCount++
	pkt := newBattleActionPacketWithHits(
		b.round,
		attackerID,
		targetID,
		actionType,
		hitCount,
		attackerEffect,
		targetEffect,
		effectKey,
		actionName,
	)
	_ = s.SendPacket(pkt)
	b.deliverToSpectators(pkt)
	b.roundSync.recordAction(attackerID, actionType, targetEffect, isMonster, effects)
}

// sendBattleGuardIntercept 在敌方攻击出手瞬间下发护卫者奔至目标身前格挡的同步动作
func (e *Env) sendBattleGuardIntercept(s Session, guardID, targetID int32) {
	if s.BattleState().Battle == nil || guardID <= 0 || targetID <= 0 {
		return
	}
	e.sendBattleActionWithEffects(s, 
		guardID,
		battleActionClientInstant,
		2,
		targetID,
		0,
		"护卫",
		guardBlockBattleEffects(guardID, targetID)...,
	)
}

func (e *Env) applyStartOfBattleToggleSkill(s Session) {
	if s.BattleState().Battle == nil || s.Player() == nil {
		return
	}
	toggleName := e.resolveToggleSkillNameLocked(s)
	if toggleName == "" {
		clearEffects := applyOrClearToggleBuffWithMaxHP(s.BattleState().Battle.playerUnitID, s.BattleState().Battle.playerUnitID, &s.Player().HP, s.Player().TotalStats.MaxHP, &s.BattleState().Battle.playerBuffs, nil, false)
		if s.BattleState().Battle.pet != nil {
			clearEffects = append(clearEffects, applyOrClearToggleBuffWithMaxHP(s.BattleState().Battle.pet.ID, s.BattleState().Battle.playerUnitID, &s.BattleState().Battle.pet.HP, s.BattleState().Battle.pet.MaxHP, &s.BattleState().Battle.pet.Buffs, nil, false)...)
		}
		if len(clearEffects) > 0 {
			immPkt := newBattleImmediateEffectsPacket(clearEffects...)
			_ = s.SendPacket(immPkt)
			s.BattleState().Battle.deliverToSpectators(immPkt)
		}
		return
	}

	logic := config.GetSkillLogic(toggleName)
	if logic == nil || logic.Buff == nil {
		return
	}

	lvl, _ := e.LookupLearnedSkillLevel(s, toggleName, logic.ClientID)
	if lvl <= 0 {
		lvl = 1
	}

	ab := buildActiveBuffFromSkill(logic, toggleName, lvl)
	introEffects := applyOrClearToggleBuffWithMaxHP(s.BattleState().Battle.playerUnitID, s.BattleState().Battle.playerUnitID, &s.Player().HP, s.Player().TotalStats.MaxHP, &s.BattleState().Battle.playerBuffs, &ab, false)
	if s.BattleState().Battle.pet != nil {
		if isTeamWideToggleLogic(logic) && s.BattleState().Battle.pet.HP > 0 {
			introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(s.BattleState().Battle.pet.ID, s.BattleState().Battle.playerUnitID, &s.BattleState().Battle.pet.HP, s.BattleState().Battle.pet.MaxHP, &s.BattleState().Battle.pet.Buffs, &ab, false)...)
		} else {
			introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(s.BattleState().Battle.pet.ID, s.BattleState().Battle.playerUnitID, &s.BattleState().Battle.pet.HP, s.BattleState().Battle.pet.MaxHP, &s.BattleState().Battle.pet.Buffs, nil, false)...)
		}
	}
	introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(
		s.BattleState().Battle.playerUnitID,
		s.Player().HP,
		&s.Player().MP,
		s.Player().TotalStats.MaxMP,
		s.BattleState().Battle.playerBuffs,
		player.CollectPlayerEquipEffects(s.Player()),
	)...)
	if s.BattleState().Battle.pet != nil && s.BattleState().Battle.pet.HP > 0 {
		introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(
			s.BattleState().Battle.pet.ID,
			s.BattleState().Battle.pet.HP,
			&s.BattleState().Battle.pet.MP,
			s.BattleState().Battle.pet.MaxMP,
			s.BattleState().Battle.pet.Buffs,
			battleEquipEffects{},
		)...)
	}

	immPkt := newBattleImmediateEffectsPacket(introEffects...)
	_ = s.SendPacket(immPkt)
	s.BattleState().Battle.deliverToSpectators(immPkt)
	s.SendSystemNotice(fmt.Sprintf("系统：【%s】已在进入战斗时启动，永久增益已生效！", toggleName))
}

// resolveTrialEnemyLevel 计算试炼怪等级：单人取角色等级，组队取参战成员平均等级（调用方不应持有 s.mu）
func (e *Env) resolveTrialEnemyLevel(s Session) int16 {
	if s == nil {
		return 1
	}
	s.SessionLock()
	if s.IsClosed() || s.Player() == nil {
		s.SessionUnlock()
		return 1
	}
	leaderLevel := int16(s.Player().Level)
	leaderCharID := s.Player().CharID
	leaderMapID := s.Player().MapID
	if mid := s.SceneMapID(); mid > 0 {
		leaderMapID = mid
	}
	s.SessionUnlock()

	if leaderLevel < 1 {
		leaderLevel = 1
	}
	if e.teamLeader(leaderCharID) != leaderCharID {
		return leaderLevel
	}
	followers := e.teamFollowers(leaderCharID)
	if len(followers) == 0 {
		return leaderLevel
	}

	candidates := make([]Session, 0, len(followers))
	for _, memberID := range followers {
		member, ok := e.getSceneSession(memberID)
		if !ok || member == nil || member == s || member.IsClosed() {
			continue
		}
		candidates = append(candidates, member)
	}
	if len(candidates) == 0 {
		return leaderLevel
	}

	// 按 session.id 升序锁定队员会话读取实时等级，避免场景快照陈旧或 AB-BA 死锁
	locked := lockSessionsInOrderSlice(candidates)
	totalLevel := int32(leaderLevel)
	count := int32(1)
	for _, member := range candidates {
		if count >= 5 {
			break
		}
		if member.IsClosed() || !member.IsInWorld() || member.Player() == nil ||
			(member.BattleState().Battle != nil && member.BattleState().Battle.active) {
			continue
		}
		memberMapID := member.Player().MapID
		if mid := member.SceneMapID(); mid > 0 {
			memberMapID = mid
	}
		if memberMapID == leaderMapID {
			lvl := member.Player().Level
			if lvl < 1 {
				lvl = 1
			}
			totalLevel += int32(lvl)
			count++
		}
	}
	unlockSessionsInOrderSlice(locked)

	avg := int16(math.Round(float64(totalLevel) / float64(count)))
	if avg < 1 {
		return 1
	}
	return avg
}

// StartTrialBattle 启动指定试炼 NPC 的回合制战斗（调用方不应持有 s.mu）
func (e *Env) StartTrialBattle(s Session, npcDef *npc.Definition) bool {
	if s == nil || npcDef == nil {
		return false
	}
	s.SessionLock()
	if s.IsClosed() || s.Player() == nil {
		s.SessionUnlock()
		return false
	}
	if s.BattleState().Battle != nil && s.BattleState().Battle.active {
		s.SessionUnlock()
		return true
	}
	charID := s.Player().CharID
	s.SessionUnlock()

	if e.teamIsFollowingMember(charID) {
		s.SendNotice("组队状态下只有队长才能打怪。")
		return false
	}

	enemyName := npcDef.Name
	if enemyName == "" {
		enemyName = "试炼剑客"
	}
	enemyLevel := e.resolveTrialEnemyLevel(s)
	baseMaxHP := npcDef.Stats.MaxHP
	if baseMaxHP <= 0 {
		baseMaxHP = 600
	}
	enemyMaxHP := scaleTrialMonsterStat(baseMaxHP, enemyLevel, trialMonsterHPPercentPerLevel)
	enemyHP := enemyMaxHP
	enemyMaxMP := npcDef.Stats.MaxMP
	if enemyMaxMP <= 0 {
		enemyMaxMP = 300
	}
	enemyMP := npcDef.Stats.MP
	if enemyMP <= 0 {
		enemyMP = enemyMaxMP
	}
	basePhysAtk := npcDef.Stats.PhysAtk
	if basePhysAtk <= 0 {
		basePhysAtk = 80
	}
	physAtk := scaleTrialMonsterStat(basePhysAtk, enemyLevel, trialMonsterAtkPercentPerLevel)
	baseMagAtk := npcDef.Stats.MagAtk
	if baseMagAtk <= 0 {
		baseMagAtk = 60
	}
	magAtk := scaleTrialMonsterStat(baseMagAtk, enemyLevel, trialMonsterAtkPercentPerLevel)
	physDef := npcDef.Stats.PhysDef
	if physDef <= 0 {
		physDef = 50
	}
	magDef := npcDef.Stats.MagDef
	if magDef <= 0 {
		magDef = 50
	}

	const enemyCount = 10
	enemies := make([]BattleEnemyCombatant, enemyCount)
	for i := 0; i < enemyCount; i++ {
		name := enemyName
		if i > 0 {
			name = fmt.Sprintf("%s%d", enemyName, i+1)
		}
		enemies[i] = BattleEnemyCombatant{
			ID:       trialEnemyUnitID + int32(i),
			NPCID:    npcDef.ID,
			Position: int16(i + 1),
			Name:     name,
			Title:    npcDef.Title,
			Level:    enemyLevel,
			Sect:     41,
			ModelID:  trialPlayerModelID,
			HP:       enemyHP,
			MaxHP:    enemyMaxHP,
			MP:       enemyMP,
			MaxMP:    enemyMaxMP,
			PhysAtk:  physAtk,
			MagAtk:   magAtk,
			PhysDef:  physDef,
			MagDef:   magDef,
			Speed:    npcDef.Stats.Speed,
		}
	}

	return e.StartBattleWithEnemies(s, npcDef, enemies)
}

// StartBattleWithEnemies 使用指定敌方阵容开战（调用方不应持有 s.mu）
func (e *Env) StartBattleWithEnemies(s Session, npcDef *npc.Definition, enemies []BattleEnemyCombatant) bool {
	return e.startBattleWithEnemiesAndHook(s, npcDef, enemies, nil)
}

func (e *Env) startBattleWithEnemiesAndHook(s Session, npcDef *npc.Definition, enemies []BattleEnemyCombatant, hook *fuben.BattleHook) bool {
	if s == nil || len(enemies) == 0 {
		return false
	}
	s.SessionLock()
	if s.IsClosed() || s.Player() == nil || s.BattleState().Spectating != nil || (s.BattleState().Battle != nil && s.BattleState().Battle.active) {
		s.SessionUnlock()
		return false
	}
	charID := s.Player().CharID
	s.SessionUnlock()

	if e.teamIsFollowingMember(charID) {
		s.SendNotice("组队状态下只有队长才能打怪。")
		return false
	}

	if e.teamLeader(charID) == charID {
		if followers := e.teamFollowers(charID); len(followers) > 0 {
			if e.startTeamBattleWithEnemiesAndHook(s, npcDef, enemies, followers, hook) {
				return true
			}
		}
	}

	config.CheckAndReloadIfModified()

	s.SessionLock()
	if s.IsClosed() || s.Player() == nil || s.BattleState().Spectating != nil || (s.BattleState().Battle != nil && s.BattleState().Battle.active) {
		s.SessionUnlock()
		return false
	}

	s.EnsureCharacterSkills()
	s.SendCharacterSkillList()

	p := s.Player()
	p.RecalculateStats()
	if p.HP <= 0 {
		p.HP = p.TotalStats.MaxHP
	}
	if p.MP < 0 {
		p.MP = 0
	}

	normalizeBattleEnemies(enemies)

	primary := enemies[0]
	playerPos, _ := resolvePlayerAndPetBattlePositions(p, 1)
	petUnit := newBattlePetCombatantFromPlayer(p, 1, 1, false)
	s.BattleState().Battle = &BattleSession{
		active:         true,
		round:          1,
		nextEffectKey:  1,
		npcDef:         npcDef,
		playerUnitID:   p.CharID,
		playerPosition: playerPos,
		pet:            petUnit,
		enemyUnitID:    primary.ID,
		enemyNPCID:     primary.NPCID,
		enemyName:      primary.Name,
		enemyTitle:     primary.Title,
		enemyLevel:     primary.Level,
		enemySect:      primary.Sect,
		enemyModelID:   primary.ModelID,
		enemyHP:        primary.HP,
		enemyMaxHP:     primary.MaxHP,
		enemyMP:        primary.MP,
		enemyMaxMP:     primary.MaxMP,
		enemies:        enemies,
		cooldowns:      make(map[int32]*skillCooldownState),
		turnOpenedAt:   time.Now(),
		towerHook:      hook,
	}
	s.Player().State = player.StateWaitingCommand
	s.SetSuppressNextBattleMapReload(false)
	playerName := p.Name
	playerCharID := p.CharID

	_ = s.SendPacket(newBattleResetPacket(playerCharID))
	e.sendBattleCombatants(s)
	e.applyStartOfBattleToggleSkill(s)
	if b := s.BattleState().Battle; b != nil {
		for _, availPkt := range buildBattleSkillAvailabilityPackets(&b.skillAvail, battleSkillAvailContext{
			Player:          s.Player(),
			HP:              s.Player().HP,
			MaxHP:           effectiveBattleMaxHP(s.Player().TotalStats.MaxHP, b.playerBuffs),
			MP:              s.Player().MP,
			SP:              s.Player().SP,
			Cooldowns:       b.cooldowns,
			FabaoUsedCounts: b.fabaoCastCounts,
			OwnPet:          b.pet,
		}) {
			_ = s.SendPacket(availPkt)
		}
	}
	_ = s.SendPacket(newBattleEnterTurnPacket(playerCharID, s.BattleState().Battle.round))
	e.scheduleManualTurnTimeoutLocked(s, s.BattleState().Battle.round)
	s.SessionUnlock()

	e.broadcastCombatFlag(playerCharID, true)

	log.Printf("[Battle] %s(%d) 开战: vs %s(Lv%d HP:%d/%d)",
		playerName, playerCharID, primary.Name, primary.Level, primary.HP, primary.MaxHP)
	return true
}

func parseBattleCommandPacket(pkt *protocol.Packet, battle *BattleSession) (BattleCommand, bool) {
	if pkt == nil || battle == nil || pkt.OpCode != protocol.OpBattleCommand || len(pkt.Elements) == 0 {
		return BattleCommand{}, false
	}

	if len(pkt.Elements) == 1 {
		action, ok := pkt.GetInteger(0)
		if !ok {
			return BattleCommand{}, false
		}
		return BattleCommand{
			Action:         int32(action),
			ActorID:        battle.playerUnitID,
			ActorPosition:  1,
			TargetID:       battle.enemyUnitID,
			TargetPosition: 4,
			Confirmed:      1,
			Legacy:         true,
		}, true
	}

	if len(pkt.Elements) == 2 {
		sub, ok0 := pkt.GetInteger(0)
		if ok0 && sub == 101 {
			return BattleCommand{IsReady101: true}, true
		}
		return BattleCommand{}, false
	}

	if len(pkt.Elements) == 3 {
		action, ok0 := pkt.GetInteger(0)
		side, ok1 := pkt.GetInteger(1)
		actorID, ok2 := pkt.GetInteger(2)
		if !ok0 || !ok1 || !ok2 {
			return BattleCommand{}, false
		}
		resolvedActorID := int32(actorID)
		var actorPos int32
		if (battle.pet != nil && resolvedActorID == battle.pet.ID) || resolvedActorID == pet.DefaultUnitID(battle.playerUnitID) {
			actorPos = 2
		} else if resolvedActorID == battle.playerUnitID {
			actorPos = 1
		}
		return BattleCommand{
			Action:        int32(action),
			Side:          int8(side),
			ActorID:       resolvedActorID,
			ActorPosition: actorPos,
		}, true
	}

	// 兼容 7 字段测试封包：[SubCmd, Round, ActorID, Action, TargetID, Param, Extra]
	if len(pkt.Elements) == 7 {
		_, ok0 := pkt.GetInteger(0)
		round, ok1 := pkt.GetInteger(1)
		actorID, ok2 := pkt.GetInteger(2)
		action, ok3 := pkt.GetInteger(3)
		targetID, ok4 := pkt.GetInteger(4)
		param, ok5 := pkt.GetInteger(5)
		_, ok6 := pkt.GetInteger(6)
		if !ok0 || !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
			return BattleCommand{}, false
		}
		act := int32(action)
		if act == 4 {
			act = battleActionSkill
		}
		actorPos := int32(1)
		resolvedActor := battle.playerUnitID
		if int32(actorID) == 200 {
			actorPos = 2
		}
		resolvedTarget := int32(targetID)
		if resolvedTarget == 300 || resolvedTarget == 70001 {
			resolvedTarget = battle.enemyUnitID
		}
		return BattleCommand{
			Action:         act,
			Side:           int8(round),
			ActorID:        resolvedActor,
			ActorPosition:  actorPos,
			TargetID:       resolvedTarget,
			TargetPosition: 4,
			SkillID:        int32(param),
			SkillLevel:     1,
			Confirmed:      1,
			Manual:         true,
			Legacy:         true,
		}, true
	}

	if len(pkt.Elements) != 9 && len(pkt.Elements) != 10 {
		return BattleCommand{}, false
	}

	vals := make([]int32, len(pkt.Elements))
	for i := range pkt.Elements {
		v, ok := pkt.GetInteger(i)
		if !ok {
			return BattleCommand{}, false
		}
		vals[i] = int32(v)
	}

	manual := len(pkt.Elements) == 10
	trailing := int32(0)
	if manual {
		trailing = vals[9]
	}

	action := vals[0]
	// 客户端手动点选背包药品参战时发出的动作码为 4 且携带物品流水号，统一归并为道具使用动作 3；
	// 9 字段自动战斗封包不会使用物品，动作码 3 为客户端触发“捕捉宝宝”时携带原本已选技能发出的自动捕捉指令
	if action == battleActionClientInstant && vals[6] > 0 {
		action = battleActionUseItem
	} else if !manual && action == battleActionUseItem {
		if vals[6] > 0 {
			action = battleActionSkill
		} else {
			action = battleActionNormal
		}
	}

	return BattleCommand{
		Action:         action,
		Side:           int8(vals[1]),
		ActorID:        vals[2],
		ActorPosition:  vals[3],
		TargetID:       vals[4],
		TargetPosition: vals[5],
		SkillID:        vals[6],
		SkillLevel:     vals[7],
		Confirmed:      1,
		Manual:         manual,
		Trailing:       trailing,
	}, true
}

func (e *Env) resolveBattleSkill(s Session, cmd BattleCommand) (*config.SkillLogic, string, int16) {
	if logic := config.GetSkillLogicByID(cmd.SkillID); logic != nil {
		lvl, _ := e.LookupLearnedSkillLevel(s, logic.Name, cmd.SkillID)
		if lvl <= 0 {
			lvl = 1
		}
		return logic, logic.Name, lvl
	}
	if s.Player() != nil && s.Player().Skills.Skills != nil {
		if sk, ok := s.Player().Skills.Skills[cmd.SkillID]; ok && sk != nil {
			logic := config.GetSkillLogic(sk.Name)
			lvl := sk.Level
			if lvl <= 0 {
				lvl = 1
			}
			return logic, sk.Name, lvl
		}
	}
	logic := config.GetSkillLogic("御剑诀")
	lvl, _ := e.LookupLearnedSkillLevel(s, "御剑诀", 111081)
	if lvl <= 0 {
		lvl = 1
	}
	return logic, "御剑诀", lvl
}

func (e *Env) markSoloClientAutoRestoreOnDeathLocked(s Session) {
	if s == nil || s.BattleState().Battle == nil {
		return
	}
	b := s.BattleState().Battle
	b.stopAutoTurnTimer()
	if b.autoBattle {
		b.restoreClientAuto = true
		b.preserveRestoredPetAuto = b.autoPetCmd != nil && b.autoPetCmd.Action == battleActionSkill && b.autoPetCmd.SkillID > 0
		return
	}
	b.restoreClientAuto = false
	b.preserveRestoredPetAuto = false
}

func (e *Env) applySoloPlayerDamageLocked(s Session, dmg int32, equipEffects battleEquipEffects, applyLowHP bool) []BattleEffect {
	if s == nil || s.BattleState().Battle == nil || s.Player() == nil {
		return nil
	}
	p := s.Player()
	b := s.BattleState().Battle
	prevHP := p.HP
	effects := applyBattleDamageToPlayer(dmg, playerDamageOptions{
		TargetID:     b.playerUnitID,
		HP:           &p.HP,
		MaxHP:        p.TotalStats.MaxHP,
		SP:           &p.SP,
		MaxSP:        resolvePlayerMaxSP(p),
		EquipEffects: equipEffects,
		GodBlessUsed: &b.godBlessUsed,
		ApplyLowHP:   applyLowHP,
		GrantHitSP:   true,
	})
	if prevHP > 0 && p.HP <= 0 {
		effects = append(effects, clearNonPermanentBuffs(b.playerUnitID, &b.playerBuffs)...)
		e.markSoloClientAutoRestoreOnDeathLocked(s)
	} else if p.HP > 0 {
		effects = append(effects, wakeSleepingBuffs(b.playerUnitID, &b.playerBuffs)...)
	}
	return effects
}

func (e *Env) handleSoloFleeFailureLocked(s Session, cmd BattleCommand) {
	if s == nil || s.BattleState().Battle == nil || s.Player() == nil {
		return
	}
	b := s.BattleState().Battle
	b.autoBattle = false
	b.restoreClientAuto = false
	b.preserveRestoredPetAuto = false
	b.autoPlayerCmd = nil
	b.autoPetCmd = nil
	if b.awaitingAck || b.pendingEnd {
		s.SendSystemNotice("逃跑失败！")
		return
	}
	fleeCmd := cmd
	fleeCmd.Action = battleActionClientFlee
	fleeCmd.ActorID = b.playerUnitID
	fleeCmd.ActorPosition = 1
	e.completeBattleRound(s, fleeCmd, b.pendingPetCmd)
}

func (e *Env) executePlayerBattleCommand(s Session, cmd BattleCommand) (bool, int8) {
	p := s.Player()
	b := s.BattleState().Battle

	if isIncapacitatedBuffs(b.playerBuffs) {
		e.sendBattleActionWithEffects(s, 
			b.playerUnitID,
			battleActionClientInstant,
			0,
			0,
			0,
			incapacitatedActionName(b.playerBuffs),
			actionMarkerBattleEffect(b.playerUnitID),
		)
		return false, BattleOutcomeContinue
	}

	switch cmd.Action {
	case battleActionDefend:
		b.playerDefending = true
		p.SP = clampInt16(int32(p.SP)+int32(defaultBattleDefendSPGain), 0, int32(resolvePlayerMaxSP(p)))
		e.sendBattleActionWithEffects(s, 
			b.playerUnitID,
			battleActionClientFloat,
			0,
			0,
			0,
			"防御",
			defendBattleEffect(b.playerUnitID, defaultBattleDefendSPGain),
		)
		return true, BattleOutcomeContinue

	case battleActionClientFlee, battleActionFlee:
		s.SendSystemNotice("逃跑失败！")
		e.sendBattleActionWithEffects(s, 
			b.playerUnitID,
			battleActionClientFloat,
			0,
			0,
			0,
			"逃跑失败",
			fleeFailedBattleEffect(b.playerUnitID),
		)
		return false, BattleOutcomeContinue

	case battleActionGuard:
		return false, BattleOutcomeContinue

	case battleActionUseItem:
		var (
			item      *player.Item
			remaining int16
			gridSlot  int16
			ok        bool
		)
		if cmd.SkillID > 0 {
			item, remaining, gridSlot, ok = p.ConsumeBagConsumableWithSync(int64(cmd.SkillID))
		}
		if !ok || item == nil {
			s.SendSystemNotice("随身背包中没有可用的战斗药品。")
			return false, BattleOutcomeContinue
		}
		e.syncConsumedBagItem(s, item, remaining, gridSlot)
		healAmount, manaAmount := resolveBattleConsumableEffects(item)
		isRevive := isReviveConsumable(item)
		casterHealRate := player.CollectPlayerEquipEffects(p).HealBonusRate()
		targetID := b.playerUnitID
		var effects []BattleEffect
		if b.pet != nil && cmd.TargetID == b.pet.ID {
			targetID = b.pet.ID
			wasDead := b.pet.HP <= 0
			effects = applyConsumableReviveOrRestoreEffects(targetID, &b.pet.HP, b.pet.MaxHP, &b.pet.MP, b.pet.MaxMP, &b.pet.Buffs, healAmount, manaAmount, isRevive, casterHealRate, 0)
			if isRevive && wasDead && b.pet.HP > 0 {
				b.pet.defending = false
				b.pet.guardTargetID = 0
			}
		} else {
			wasDead := p.HP <= 0
			effects = applyConsumableReviveOrRestoreEffects(targetID, &p.HP, p.TotalStats.MaxHP, &p.MP, p.TotalStats.MaxMP, &b.playerBuffs, healAmount, manaAmount, isRevive, casterHealRate, casterHealRate)
			if isRevive && wasDead && p.HP > 0 {
				b.playerDefending = false
				b.playerGuardPet = false
			}
		}

		actType, targetEff := resolveBattleConsumableActionVisual(isRevive, hasReviveBattleEffect(effects))
		e.sendBattleActionWithEffects(s, 
			b.playerUnitID,
			actType,
			0,
			targetID,
			targetEff,
			item.Name,
			effects...,
		)
		if actType == battleActionSkill {
			var ownPetID int32
			if b.pet != nil {
				ownPetID = b.pet.ID
			}
			if unlocks := collectSameOwnerUnlockEffects(b.playerUnitID, b.playerUnitID, ownPetID, effects); len(unlocks) > 0 {
				e.sendBattleActionWithEffects(s, 0, battleActionClientFloat, 0, 0, 0, item.Name, unlocks...)
			}
		}
		return false, BattleOutcomeContinue

	case battleActionSkill:
		logic, skillName, skillLevel := e.resolveBattleSkill(s, cmd)
		costMP := defaultBattleSkillMPCost
		consumeAllSP := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.ConsumeAllSP
		if consumeAllSP || (logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.CostMaxHPRate > 0 && logic.CostMP == 0) || (logic != nil && !logic.ShouldFallbackToNormalAttack() && skill.IsToggleable(skillName) && logic.CostMP == 0) {
			costMP = 0
		} else if logic != nil && logic.CostMP > 0 {
			costMP = logic.CostMP
		}
		var costHP int32
		effMaxHP := effectiveBattleMaxHP(p.TotalStats.MaxHP, b.playerBuffs)
		if logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.CostMaxHPRate > 0 {
			costHP = logic.CalcHPCost(effMaxHP)
		}
		var cooldownRemaining int32
		if logic != nil && !logic.ShouldFallbackToNormalAttack() {
			cooldownRemaining = getSkillCooldownRemaining(b.cooldowns, logic.ClientID)
		}
		fabaoBlocked, fabaoNotice := checkFabaoSkillCastLimit(p, b.fabaoCastCounts, logic)
		if fabaoBlocked {
			s.SendSystemNotice(fabaoNotice)
		} else if cooldownRemaining > 0 {
			s.SendSystemNotice(fmt.Sprintf("技能【%s】尚在冷却中（剩余 %d 回合），改用普通攻击。", skillName, cooldownRemaining))
		}
		insufficientSP := consumeAllSP && p.SP <= 0
		if !fabaoBlocked && cooldownRemaining == 0 && insufficientSP {
			s.SendSystemNotice(fmt.Sprintf("怒气不足，无法施放%s，改用普通攻击。", skillName))
		}
		insufficientHP := (logic != nil && !logic.ShouldFallbackToNormalAttack() && !logic.MeetsMinHPRequirement(p.HP, effMaxHP)) || (costHP > 0 && p.HP <= costHP)
		if !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && insufficientHP {
			s.SendSystemNotice(fmt.Sprintf("气血不足，无法施放%s，改用普通攻击。", skillName))
		}
		missingOwnPet := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.TargetOwnPet && (b.pet == nil || b.pet.HP <= 0)
		missingEnemyPet := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.TargetEnemyPet
		if !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && !insufficientHP && missingOwnPet {
			s.SendSystemNotice("当前没有存活的出战宠物，改用普通攻击。")
		} else if !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && !insufficientHP && missingEnemyPet {
			s.SendSystemNotice(fmt.Sprintf("%s仅对敌方宠物生效，改用普通攻击。", skillName))
		}
		if !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && !insufficientHP && !missingOwnPet && !missingEnemyPet && p.MP >= costMP && logic != nil && !logic.ShouldFallbackToNormalAttack() {
			var spentSP int32
			if consumeAllSP {
				spentSP = int32(p.SP)
				p.SP = 0
			} else {
				p.MP -= costMP
				p.SP = clampInt16(int32(p.SP)+int32(defaultBattleSkillSPGain), 0, int32(resolvePlayerMaxSP(p)))
			}
			if costHP > 0 {
				p.HP -= costHP
			}

			isMagical := logic.Formula.EffectType != config.EffectTypePhysicalDamage
			casterSnap := capturePlayerCombatantStats(p, b.playerUnitID)
			caster := buildConfigBattleStats(casterSnap, b.playerBuffs, isMagical)
			caster.DamageBonus += calcSkillDamageBonusFromBuffs(b.playerBuffs, logic)
			applySkillElementBonusToCaster(&caster, casterSnap, logic.Element)

			var candidates []config.BattleStats
			primaryTargetID := cmd.TargetID
			if logic.TargetOwnPet {
				primaryTargetID = b.pet.ID
				candidates = append(candidates, buildPetConfigBattleStats(b.pet, isMagical))
			} else if logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf {
				if logic.Scope == config.SkillScopeAlly && logic.IsRevive {
					candidates = append(candidates, caster)
					if b.pet != nil {
						candidates = append(candidates, buildPetConfigBattleStats(b.pet, isMagical))
					}
					if b.autoBattle || !cmd.Manual {
						if b.pet != nil && b.pet.HP <= 0 {
							primaryTargetID = b.pet.ID
						} else {
							primaryTargetID = b.playerUnitID
						}
					} else if b.pet != nil && cmd.TargetID == b.pet.ID {
						primaryTargetID = b.pet.ID
					} else if cmd.TargetID == b.playerUnitID {
						primaryTargetID = b.playerUnitID
					} else if b.pet != nil && b.pet.HP <= 0 {
						primaryTargetID = b.pet.ID
					} else {
						primaryTargetID = b.playerUnitID
					}
				} else {
					primaryTargetID = b.playerUnitID
					candidates = append(candidates, caster)
					includeAllyPets := logic.Scope == config.SkillScopeAlly && (logic.SelectLowestHPPercent || logic.TargetMode == config.SkillTargetAll || logic.IsDispel)
					if includeAllyPets && b.pet != nil && b.pet.HP > 0 {
						candidates = append(candidates, buildPetConfigBattleStats(b.pet, isMagical))
						if logic.IsDispel && cmd.TargetID == b.pet.ID {
							primaryTargetID = b.pet.ID
						}
					}
				}
			} else {
				enemy := b.findEnemy(primaryTargetID)
				if enemy != nil {
					primaryTargetID = enemy.ID
				}
				for _, e := range b.enemies {
					if e.HP <= 0 {
						continue
					}
					es := buildEnemyConfigBattleStats(e, isMagical)
					player.ApplyFabaoRandomAttackModifiers(&es, p, isMagical, false, isBackRowBattlePos(e.Position))
					candidates = append(candidates, es)
				}
			}

			if len(logic.HitRates) > 1 && logic.Scope == config.SkillScopeEnemy {
				enemy := b.findEnemy(primaryTargetID)
				if enemy == nil {
					return false, BattleOutcomeContinue
				}
				if logic.ContinuousMeleeCombo {
					steps := make([][]BattleEffect, 0, len(logic.HitRates))
					var landedTargets []int32
					for hitIdx := range logic.HitRates {
						if enemy.HP <= 0 {
							break
						}
						targetStats := buildEnemyConfigBattleStats(*enemy, isMagical)
						player.ApplyFabaoRandomAttackModifiers(&targetStats, p, isMagical, false, isBackRowBattlePos(enemy.Position))
						hit, _ := calcMultiHitStepDamage(logic, hitIdx, caster, targetStats, int32(skillLevel))
						var stepEffects []BattleEffect
						if hit.IsDodged {
							stepEffects = append(stepEffects, textBattleEffect(enemy.ID, "闪避"))
						} else {
							landedTargets = append(landedTargets, enemy.ID)
							stepEffects = append(stepEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, hit.Amount, &enemy.Buffs)...)
						}
						steps = append(steps, stepEffects)
					}
					b.syncPrimaryEnemy()
					applySkillCooldown(&b.cooldowns, logic)
					recordFabaoSkillCast(&b.fabaoCastCounts, &b.fabaoEffect, logic)

					var costEffects []BattleEffect
					hpEff, hasHP := resourceBattleEffect(b.playerUnitID, "HP", costHP)
					mpEff, hasMP := resourceBattleEffect(b.playerUnitID, "MP", costMP)
					if hasHP || hasMP {
						// 先置 caster.h=true，使紧随其后的扣血或扣蓝效果立刻同步刷新头顶状态条
						costEffects = append(costEffects, battleBusyUnlockEffect(b.playerUnitID))
						if hasHP {
							costEffects = append(costEffects, hpEff)
						}
						if hasMP {
							costEffects = append(costEffects, mpEff)
						}
						appendSkillCooldownApplyEffect(&costEffects, b.playerUnitID, logic)
						e.sendBattleActionWithHitsAndEffects(s,
							b.playerUnitID,
							battleActionClientFloat,
							0,
							0,
							0,
							0,
							skillName,
							costEffects...,
						)
					}
					if len(steps) > 0 {
						firstEffects := steps[0]
						if !hasHP && !hasMP {
							appendSkillCooldownApplyEffect(&firstEffects, b.playerUnitID, logic)
						}
						e.sendBattleActionWithHitsAndEffects(s,
							b.playerUnitID,
							battleActionNormal,
							continuousComboHitCount(len(steps)),
							0,
							enemy.ID,
							0,
							skillName,
							firstEffects...,
						)
						for i := 1; i < len(steps); i++ {
							e.sendBattleActionWithHitsAndEffects(s,
								0,
								battleActionClientFloat,
								0,
								0,
								enemy.ID,
								0,
								skillName,
								steps[i]...,
							)
						}
					}
					if restEff, ok := applyRestAfterCastIfNeeded(&b.playerBuffs, b.playerUnitID, logic, int32(skillLevel)); ok {
						e.sendBattleActionWithHitsAndEffects(s,
							b.playerUnitID,
							battleActionClientFloat,
							0,
							0,
							0,
							0,
							"休息",
							restEff,
						)
					}
					if len(landedTargets) > 0 {
						e.maybeTriggerSoloAttackFollowUpLocked(s, landedTargets, false)
					}
					if b.allEnemiesDead() {
						return false, BattleOutcomeVictory
					}
					return false, BattleOutcomeContinue
				}
				hitsExecuted := 0
				var landedTargets []int32
				for hitIdx := range logic.HitRates {
					if enemy.HP <= 0 {
						break
					}
					hitsExecuted++
					targetStats := buildEnemyConfigBattleStats(*enemy, isMagical)
					player.ApplyFabaoRandomAttackModifiers(&targetStats, p, isMagical, false, isBackRowBattlePos(enemy.Position))
					hit, stepTargetEffect := calcMultiHitStepDamage(logic, hitIdx, caster, targetStats, int32(skillLevel))
					var stepEffects []BattleEffect
					if hit.IsDodged {
						stepEffects = append(stepEffects, textBattleEffect(enemy.ID, "闪避"))
					} else {
						landedTargets = append(landedTargets, enemy.ID)
						stepEffects = append(stepEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, hit.Amount, &enemy.Buffs)...)
					}
					if hitIdx == 0 {
						if hpEffect, ok := resourceBattleEffect(b.playerUnitID, "HP", costHP); ok {
							stepEffects = append(stepEffects, hpEffect)
						}
						if mpEffect, ok := resourceBattleEffect(b.playerUnitID, "MP", costMP); ok {
							stepEffects = append(stepEffects, mpEffect)
						}
						applySkillCooldown(&b.cooldowns, logic)
						appendSkillCooldownApplyEffect(&stepEffects, b.playerUnitID, logic)
						recordFabaoSkillCast(&b.fabaoCastCounts, &b.fabaoEffect, logic)
					}
					if hitIdx == len(logic.HitRates)-1 && hitsExecuted == len(logic.HitRates) {
						if fatigueEff, ok := applyShuanglongFatigueIfNeeded(&b.playerBuffs, b.playerUnitID, logic, int32(skillLevel)); ok {
							stepEffects = append(stepEffects, fatigueEff)
						}
					}
					if hitIdx == len(logic.HitRates)-1 || enemy.HP <= 0 {
						if restEff, ok := applyRestAfterCastIfNeeded(&b.playerBuffs, b.playerUnitID, logic, int32(skillLevel)); ok {
							stepEffects = append(stepEffects, restEff)
						}
					}
					b.syncPrimaryEnemy()
					e.sendBattleActionWithEffects(s, 
						b.playerUnitID,
						battleActionSkill,
						logic.ClientAttackerEffect(),
						enemy.ID,
						stepTargetEffect,
						skillName,
						stepEffects...,
					)
				}
				if len(landedTargets) > 0 {
					e.maybeTriggerSoloAttackFollowUpLocked(s, landedTargets, false)
				}
				if b.allEnemiesDead() {
					return false, BattleOutcomeVictory
				}
				return false, BattleOutcomeContinue
			}

			plan := logic.Execute(caster, int32(skillLevel), primaryTargetID, candidates)

			var effects []BattleEffect
			dodgedTargets := make(map[int32]bool)

			for _, hit := range plan.Hits {
				if hit.IsHeal {
					if logic.Formula.EffectType == config.EffectTypeHealMP {
						if b.pet != nil && hit.TargetID == b.pet.ID {
							actual := applyBattleHealToHP(&b.pet.MP, b.pet.MaxMP, hit.Amount)
							effects = append(effects, manaRestoreBattleEffect(b.pet.ID, actual))
						} else {
							actual := applyBattleHealToHP(&p.MP, p.TotalStats.MaxMP, hit.Amount)
							effects = append(effects, manaRestoreBattleEffect(b.playerUnitID, actual))
						}
					} else if logic.IsRevive {
						if b.pet != nil && hit.TargetID == b.pet.ID {
							revEff, revived := applySkillReviveOrHealEffects(b.pet.ID, &b.pet.HP, b.pet.MaxHP, &b.pet.Buffs, hit.Amount)
							effects = append(effects, revEff...)
							if revived {
								b.pet.defending = false
								b.pet.guardTargetID = 0
							}
						} else {
							revEff, revived := applySkillReviveOrHealEffects(b.playerUnitID, &p.HP, p.TotalStats.MaxHP, &b.playerBuffs, hit.Amount)
							effects = append(effects, revEff...)
							if revived {
								b.playerDefending = false
								b.playerGuardPet = false
							}
						}
					} else if b.pet != nil && hit.TargetID == b.pet.ID {
						actual := applyBattleHealToHP(&b.pet.HP, effectiveBattleMaxHP(b.pet.MaxHP, b.pet.Buffs), hit.Amount)
						effects = append(effects, healingBattleEffect(b.pet.ID, actual))
					} else {
						actual := applyBattleHealToHP(&p.HP, effectiveBattleMaxHP(p.TotalStats.MaxHP, b.playerBuffs), hit.Amount)
						effects = append(effects, healingBattleEffect(b.playerUnitID, actual))
					}
				} else if hit.IsDodged {
					dodgedTargets[hit.TargetID] = true
					effects = append(effects, textBattleEffect(hit.TargetID, "闪避"))
				} else if logic.Formula.EffectType != 0 {
					for i := range b.enemies {
						if b.enemies[i].ID == hit.TargetID && b.enemies[i].HP > 0 {
							effects = append(effects, applyBattleDamageToHPWithBuffs(hit.TargetID, &b.enemies[i].HP, hit.Amount, &b.enemies[i].Buffs)...)
							applyTianshuangPostHitDamageAndWeak(logic, b.playerUnitID, b.enemies[i].ID, &b.enemies[i].HP, b.enemies[i].MaxHP, &b.enemies[i].Buffs, int32(skillLevel), &effects)
							if dispEff, ok := tryDispelRandomPositiveBuffOnHit(logic, b.enemies[i].ID, b.enemies[i].HP, &b.enemies[i].Buffs); ok {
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
					if b.pet != nil && hit.TargetID == b.pet.ID {
						effects = append(effects, dispelTargetBattleEffect(b.pet.ID))
						effects = append(effects, dispelBuffsFromTarget(b.pet.ID, &b.pet.HP, b.pet.MaxHP, &b.pet.Buffs, dispelMode)...)
					} else {
						effects = append(effects, dispelTargetBattleEffect(b.playerUnitID))
						effects = append(effects, dispelBuffsFromTarget(b.playerUnitID, &p.HP, p.TotalStats.MaxHP, &b.playerBuffs, dispelMode)...)
					}
				}
			}

			if logic.Buff != nil {
				if logic.Buff.BuffType == config.BuffTypeFreeze && logic.Scope == config.SkillScopeEnemy {
					for _, hit := range plan.Hits {
						var enemyPtr *BattleEnemyCombatant
						for i := range b.enemies {
							if b.enemies[i].ID == hit.TargetID {
								enemyPtr = &b.enemies[i]
								break
							}
						}
						var curseResist int16
						var targetBuffs *[]ActiveBuff
						if enemyPtr != nil {
							curseResist = enemyPtr.CurseResist
							targetBuffs = &enemyPtr.Buffs
						}
						effects = append(effects, applyFreezeBuffToTarget(hit.TargetID, targetBuffs, curseResist, logic, skillName, skillLevel))
					}
				} else if logic.Buff.BuffType == config.BuffTypeSleep && logic.Scope == config.SkillScopeEnemy {
					for _, hit := range plan.Hits {
						var enemyPtr *BattleEnemyCombatant
						for i := range b.enemies {
							if b.enemies[i].ID == hit.TargetID {
								enemyPtr = &b.enemies[i]
								break
							}
						}
						var curseResist int16
						var targetBuffs *[]ActiveBuff
						if enemyPtr != nil {
							curseResist = enemyPtr.CurseResist
							targetBuffs = &enemyPtr.Buffs
						}
						effects = append(effects, applySleepBuffToTarget(hit.TargetID, targetBuffs, curseResist, logic, skillName, skillLevel))
					}
				} else if logic.Buff.BuffType == config.BuffTypeDotDamage && logic.Scope == config.SkillScopeEnemy {
					if dotBuff, ok := buildSkillDotBuff(logic, int32(skillLevel)); ok {
						for _, hit := range plan.Hits {
							if dodgedTargets[hit.TargetID] {
								continue
							}
							for i := range b.enemies {
								if b.enemies[i].ID == hit.TargetID && b.enemies[i].HP > 0 {
									effects = append(effects, applyTimedBuffWithVisual(hit.TargetID, &b.enemies[i].Buffs, dotBuff, dotBuff.DisplayText))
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
						for i := range b.enemies {
							if b.enemies[i].ID == hit.TargetID && b.enemies[i].HP > 0 {
								if spdEff, ok := applySpeedDebuffToTarget(hit.TargetID, &b.enemies[i].Buffs, logic, skillName, skillLevel); ok {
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
						for i := range b.enemies {
							if b.enemies[i].ID == hit.TargetID && b.enemies[i].HP > 0 {
								if defEff, ok := applyDefenseDebuffToTarget(hit.TargetID, &b.enemies[i].Buffs, logic, skillName, skillLevel); ok {
									effects = append(effects, defEff)
								}
								break
							}
						}
					}
				} else if isToggleBattleSkill(logic, skillName) {
					ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
					ab.IsToggleBuff = true
					ab.SourceUnitID = b.playerUnitID
					ab.SkillID = logic.ClientID
					effects = append(effects, applyActiveToggleBuffWithMaxHP(b.playerUnitID, b.playerUnitID, &p.HP, p.TotalStats.MaxHP, &b.playerBuffs, &ab)...)
					if b.pet != nil {
						if isTeamWideToggleLogic(logic) && b.pet.HP > 0 {
							effects = append(effects, applyActiveToggleBuffWithMaxHP(b.pet.ID, b.playerUnitID, &b.pet.HP, b.pet.MaxHP, &b.pet.Buffs, &ab)...)
						} else {
							effects = append(effects, applyOrClearToggleBuffWithMaxHP(b.pet.ID, b.playerUnitID, &b.pet.HP, b.pet.MaxHP, &b.pet.Buffs, nil, false)...)
						}
					}
					syncActiveToggleSkillLocked(s, skillName)
					b.skillAvail.reset()
					if plan.TargetEffect <= 0 {
						plan.TargetEffect = config.VisualCrescent
					}
				} else if logic.Scope == config.SkillScopeAlly && !logic.Buff.IsPermanent && (logic.Buff.BuffType == config.BuffTypeSpeedMod || logic.Buff.BuffType == config.BuffTypeDamageBonus) {
					for _, hit := range plan.Hits {
						if b.pet != nil && hit.TargetID == b.pet.ID {
							effects = append(effects, applyAllyTimedBuffToTarget(b.pet.ID, &b.pet.Buffs, logic, skillName, skillLevel))
						} else if hit.TargetID == b.playerUnitID {
							effects = append(effects, applyAllyTimedBuffToTarget(b.playerUnitID, &b.playerBuffs, logic, skillName, skillLevel))
						}
					}
				} else {
					ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
					if ab.BuffType == config.BuffTypeDefenseMod {
						ab.SkipNextTick = true
					}

					if logic.Buff.TargetSelf || logic.Scope == config.SkillScopeSelf {
						effects = append(effects, applyTimedBuffWithVisual(b.playerUnitID, &b.playerBuffs, ab, ab.DisplayText))
					} else if logic.Scope == config.SkillScopeAlly {
						for _, hit := range plan.Hits {
							if b.pet != nil && hit.TargetID == b.pet.ID && b.pet.HP > 0 {
								effects = append(effects, applyTimedBuffWithVisual(b.pet.ID, &b.pet.Buffs, ab, ab.DisplayText))
							} else if hit.TargetID == b.playerUnitID && p.HP > 0 {
								effects = append(effects, applyTimedBuffWithVisual(b.playerUnitID, &b.playerBuffs, ab, ab.DisplayText))
							}
						}
					} else {
						for _, hit := range plan.Hits {
							var targetBuffs *[]ActiveBuff
							for i := range b.enemies {
								if b.enemies[i].ID == hit.TargetID {
									targetBuffs = &b.enemies[i].Buffs
									break
								}
							}
							effects = append(effects, applyTimedBuffWithVisual(hit.TargetID, targetBuffs, ab, ab.DisplayText))
						}
					}
				}
			}

			appendSelfExtraBuffEffects(&effects, b.playerUnitID, &b.playerBuffs, logic, skillName, skillLevel)
			if restEff, ok := applyRestAfterCastIfNeeded(&b.playerBuffs, b.playerUnitID, logic, int32(skillLevel)); ok {
				effects = append(effects, restEff)
			}
			if hpEffect, ok := resourceBattleEffect(b.playerUnitID, "HP", costHP); ok {
				effects = append(effects, hpEffect)
			}
			if spEffect, ok := resourceBattleEffect(b.playerUnitID, "SP", spentSP); ok {
				effects = append(effects, spEffect)
			}
			if mpEffect, ok := resourceBattleEffect(b.playerUnitID, "MP", costMP); ok {
				effects = append(effects, mpEffect)
			}
			applySkillCooldown(&b.cooldowns, logic)
			appendSkillCooldownApplyEffect(&effects, b.playerUnitID, logic)
			recordFabaoSkillCast(&b.fabaoCastCounts, &b.fabaoEffect, logic)
			appendFabaoCastGrayEffect(&effects, b.playerUnitID, logic)

			actionTarget := primaryTargetID
			if len(plan.Hits) > 0 {
				actionTarget = plan.Hits[0].TargetID
			}
			b.syncPrimaryEnemy()
			var ownPetID int32
			if b.pet != nil {
				ownPetID = b.pet.ID
			}
			actType := battleActionSkill
			if hasReviveBattleEffect(effects) {
				actType = battleActionClientInstant
			}
			e.sendBattleActionWithEffects(s, 
				b.playerUnitID,
				actType,
				plan.AttackerEffect,
				actionTarget,
				plan.TargetEffect,
				skillName,
				effects...,
			)
			if actType == battleActionSkill {
				if unlocks := collectSameOwnerUnlockEffects(b.playerUnitID, b.playerUnitID, ownPetID, effects); len(unlocks) > 0 {
					e.sendBattleActionWithEffects(s, 0, battleActionClientFloat, 0, 0, 0, skillName, unlocks...)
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
					e.maybeTriggerSoloAttackFollowUpLocked(s, hitEnemyIDs, isGroupFollowUpSkill(logic))
				}
			}
			if b.allEnemiesDead() {
				return false, BattleOutcomeVictory
			}
			return false, BattleOutcomeContinue
		}
		fallthrough

	default:
		enemy := b.findEnemy(cmd.TargetID)
		if enemy == nil {
			return false, BattleOutcomeVictory
		}
		snap := capturePlayerCombatantStats(p, b.playerUnitID)
		isMagical := config.IsMagicSect(p.SectCode)
		buffed := buildConfigBattleStats(snap, b.playerBuffs, isMagical)
		enemyStats := buildEnemyConfigBattleStats(*enemy, isMagical)
		player.ApplyFabaoRandomAttackModifiers(&enemyStats, p, isMagical, false, isBackRowBattlePos(enemy.Position))
		hit := config.ResolveDamageHit(buffed, enemyStats, config.NormalAttackSpecFor(isMagical))
		var dmgEffects []BattleEffect
		if hit.IsDodged {
			dmgEffects = append(dmgEffects, textBattleEffect(enemy.ID, "闪避"))
		} else {
			dmgEffects = append(dmgEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, hit.Amount, &enemy.Buffs)...)
		}
		b.syncPrimaryEnemy()
		weaponClass, _, _ := player.ResolvePlayerWeaponAppearance(p)
		actType, attEff, tgtEff := resolveNormalAttackVisuals(p.SectCode, weaponClass)
		e.sendBattleActionWithEffects(s, 
			b.playerUnitID,
			actType,
			attEff,
			enemy.ID,
			tgtEff,
			trialNormalAttackName,
			dmgEffects...,
		)
		if !hit.IsDodged {
			e.maybeTriggerSoloAttackFollowUpLocked(s, []int32{enemy.ID}, false)
		}
		if b.allEnemiesDead() {
			return false, BattleOutcomeVictory
		}
		return false, BattleOutcomeContinue
	}
}

func (e *Env) maybeTriggerSoloAttackFollowUpLocked(s Session, targetEnemyIDs []int32, isGroup bool) {
	p := s.Player()
	b := s.BattleState().Battle
	if p == nil || b == nil || p.HP <= 0 || len(targetEnemyIDs) == 0 {
		return
	}
	ok, rate, atkRate, flatBonus, fName, fLvl, fVis := resolveEffectiveAttackFollowUpSpec(p, nil, b.playerBuffs)
	if !ok {
		return
	}
	collectEligibleLiving := func() []*BattleEnemyCombatant {
		var out []*BattleEnemyCombatant
		for i := range b.enemies {
			if b.enemies[i].HP > 0 && !b.followUpHitThisRound[b.enemies[i].ID] {
				out = append(out, &b.enemies[i])
			}
		}
		return out
	}
	casterStats := buildConfigBattleStats(capturePlayerCombatantStats(p, b.playerUnitID), b.playerBuffs, false)
	var fEffects []BattleEffect
	firstTargetID := int32(0)
	strikeEnemy := func(enemy *BattleEnemyCombatant) {
		if b.followUpHitThisRound == nil {
			b.followUpHitThisRound = make(map[int32]bool)
		}
		b.followUpHitThisRound[enemy.ID] = true
		enemyStats := buildEnemyConfigBattleStats(*enemy, false)
		player.ApplyFabaoRandomAttackModifiers(&enemyStats, p, false, false, isBackRowBattlePos(enemy.Position))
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
			for i := range b.enemies {
				if b.enemies[i].ID == id && b.enemies[i].HP > 0 {
					return &b.enemies[i]
				}
			}
			return nil
		}
		for _, eid := range targetEnemyIDs {
			enemy := findExactLiving(eid)
			if enemy != nil {
				if b.followUpHitThisRound[enemy.ID] {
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
	b.syncPrimaryEnemy()
	e.sendBattleActionWithEffects(s,
		b.playerUnitID,
		battleActionSkill,
		0,
		firstTargetID,
		fVis,
		fName,
		fEffects...,
	)
}

// executePetBattleCommand 执行单人战斗中出战宠物的回合指令
func (e *Env) executePetBattleCommand(s Session, petCmd *BattleCommand) int8 {
	b := s.BattleState().Battle
	p := s.Player()
	if b == nil || p == nil || b.pet == nil || b.pet.HP <= 0 {
		return BattleOutcomeContinue
	}
	pet := b.pet
	if isIncapacitatedBuffs(pet.Buffs) {
		e.sendBattleActionWithEffects(s, 
			pet.ID,
			battleActionClientInstant,
			0,
			0,
			0,
			incapacitatedActionName(pet.Buffs),
			actionMarkerBattleEffect(pet.ID),
		)
		return BattleOutcomeContinue
	}
	if isCharmedActionActive(pet.Buffs) {
		if p.HP <= 0 {
			e.sendBattleActionWithEffects(s, 
				pet.ID,
				battleActionClientInstant,
				0,
				pet.ID,
				0,
				"魅惑",
				actionMarkerBattleEffect(pet.ID),
			)
			return BattleOutcomeContinue
		}
		petStats := buildPetConfigBattleStats(pet, false)
		ownerSnap := capturePlayerCombatantStats(p, b.playerUnitID)
		ownerStats := buildConfigBattleStats(ownerSnap, b.playerBuffs, false)
		hit := config.ResolveDamageHit(petStats, ownerStats, config.NormalAttackSpec())
		var dmgEffects []BattleEffect
		if hit.IsDodged {
			dmgEffects = append(dmgEffects, textBattleEffect(b.playerUnitID, "闪避"))
		} else {
			dmgAmt := hit.Amount
			if b.playerDefending {
				dmgAmt = config.ApplyDefendReduction(dmgAmt)
			}
			dmgEffects = append(dmgEffects, e.applySoloPlayerDamageLocked(s, dmgAmt, ownerSnap.EquipEffects, false)...)
		}
		e.sendBattleActionWithEffects(s, 
			pet.ID,
			battleActionNormal,
			0,
			b.playerUnitID,
			0,
			trialNormalAttackName,
			dmgEffects...,
		)
		if unlocks := collectSameOwnerUnlockEffects(pet.ID, b.playerUnitID, pet.ID, dmgEffects); len(unlocks) > 0 {
			e.sendBattleActionWithEffects(s, 0, battleActionClientFloat, 0, 0, 0, trialNormalAttackName, unlocks...)
		}
		if e.soloSideAllDead(s) {
			return BattleOutcomeDefeat
		}
		return BattleOutcomeContinue
	}

	action := battleActionNormal
	targetID := b.enemyUnitID
	skillID := int32(0)
	if petCmd != nil {
		action = petCmd.Action
		targetID = petCmd.TargetID
		skillID = petCmd.SkillID
	}

	switch action {
	case battleActionDefend:
		pet.defending = true
		e.sendBattleActionWithEffects(s, 
			pet.ID,
			battleActionClientFloat,
			0,
			0,
			0,
			"防御",
			defendBattleEffect(pet.ID, 0),
		)
		return BattleOutcomeContinue

	case battleActionGuard:
		return BattleOutcomeContinue

	case battleActionUseItem:
		var (
			item      *player.Item
			remaining int16
			gridSlot  int16
			ok        bool
		)
		if skillID > 0 {
			item, remaining, gridSlot, ok = p.ConsumeBagConsumableWithSync(int64(skillID))
		}
		if !ok || item == nil {
			s.SendSystemNotice("随身背包中没有可用的战斗药品。")
			return BattleOutcomeContinue
		}
		e.syncConsumedBagItem(s, item, remaining, gridSlot)
		healAmount, manaAmount := resolveBattleConsumableEffects(item)
		isRevive := isReviveConsumable(item)
		resolvedTarget := b.playerUnitID
		var effects []BattleEffect
		if targetID == pet.ID {
			resolvedTarget = pet.ID
			wasDead := pet.HP <= 0
			effects = applyConsumableReviveOrRestoreEffects(resolvedTarget, &pet.HP, pet.MaxHP, &pet.MP, pet.MaxMP, &pet.Buffs, healAmount, manaAmount, isRevive, 0, 0)
			if isRevive && wasDead && pet.HP > 0 {
				pet.defending = false
				pet.guardTargetID = 0
			}
		} else {
			wasDead := p.HP <= 0
			targetHealRate := player.CollectPlayerEquipEffects(p).HealBonusRate()
			effects = applyConsumableReviveOrRestoreEffects(resolvedTarget, &p.HP, p.TotalStats.MaxHP, &p.MP, p.TotalStats.MaxMP, &b.playerBuffs, healAmount, manaAmount, isRevive, 0, targetHealRate)
			if isRevive && wasDead && p.HP > 0 {
				b.playerDefending = false
				b.playerGuardPet = false
			}
		}
		actType, targetEff := resolveBattleConsumableActionVisual(isRevive, hasReviveBattleEffect(effects))
		e.sendBattleActionWithEffects(s, 
			pet.ID,
			actType,
			0,
			resolvedTarget,
			targetEff,
			item.Name,
			effects...,
		)
		if actType == battleActionSkill {
			if unlocks := collectSameOwnerUnlockEffects(pet.ID, b.playerUnitID, pet.ID, effects); len(unlocks) > 0 {
				e.sendBattleActionWithEffects(s, 0, battleActionClientFloat, 0, 0, 0, item.Name, unlocks...)
			}
		}
		return BattleOutcomeContinue

	case battleActionSkill:
		if logic := config.GetPetSkillLogicByID(skillID); logic != nil {
			if !config.PetOwnsSkill(pet.ModelID, logic.ClientID) {
				return e.executePetNormalAttack(s, pet, targetID)
			}
			rem := getSkillCooldownRemaining(pet.Cooldowns, logic.ClientID)
			if rem > 0 {
				s.SendSystemNotice(fmt.Sprintf("宠物技能【%s】尚在冷却中（剩余 %d 回合），已改为普通攻击。", logic.Name, rem))
				return e.executePetNormalAttack(s, pet, targetID)
			}
			if pet.MP < logic.CostMP {
				s.SendSystemNotice(fmt.Sprintf("宠物真气不足（需 %d，当前 %d），已改为普通攻击。", logic.CostMP, pet.MP))
				return e.executePetNormalAttack(s, pet, targetID)
			}

			if logic.Scope == config.SkillScopeEnemy {
				isMagical := logic.Formula.EffectType == config.EffectTypeMagicalDamage
				caster := buildPetConfigBattleStats(pet, isMagical)
				var candidates []config.BattleStats
				for i := range b.enemies {
					if b.enemies[i].HP > 0 {
						candidates = append(candidates, buildEnemyConfigBattleStats(b.enemies[i], isMagical))
					}
				}
				primaryEnemy := b.findEnemy(targetID)
				if primaryEnemy == nil || primaryEnemy.HP <= 0 {
					primaryEnemy = b.firstLivingEnemy()
				}
				if primaryEnemy == nil {
					return BattleOutcomeVictory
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
					te := b.findEnemy(hit.TargetID)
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
				b.syncPrimaryEnemy()
				e.sendBattleActionWithEffects(s,
					pet.ID,
					battleActionSkill,
					plan.AttackerEffect,
					actionTarget,
					plan.TargetEffect,
					logic.Name,
					effects...,
				)
				if b.allEnemiesDead() {
					return BattleOutcomeVictory
				}
				return BattleOutcomeContinue
			}

			caster := buildPetConfigBattleStats(pet, true)
			var candidates []config.BattleStats
			primaryTargetID := b.playerUnitID

			if logic.IsRevive {
				candidates = append(candidates, buildConfigBattleStats(capturePlayerCombatantStats(p, b.playerUnitID), b.playerBuffs, true))
				candidates = append(candidates, caster)
				if b.autoBattle || (petCmd != nil && !petCmd.Manual) || (targetID != pet.ID && targetID != b.playerUnitID) {
					primaryTargetID = b.playerUnitID
				} else if targetID == pet.ID {
					primaryTargetID = pet.ID
				} else {
					primaryTargetID = b.playerUnitID
				}
			} else {
				if p.HP > 0 {
					candidates = append(candidates, buildConfigBattleStats(capturePlayerCombatantStats(p, b.playerUnitID), b.playerBuffs, true))
				}
				candidates = append(candidates, caster)
				if targetID == pet.ID {
					primaryTargetID = pet.ID
				} else if p.HP > 0 {
					primaryTargetID = b.playerUnitID
				} else {
					primaryTargetID = pet.ID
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
					if hit.TargetID == pet.ID {
						revEff, revived := applySkillReviveOrHealEffects(pet.ID, &pet.HP, pet.MaxHP, &pet.Buffs, hit.Amount)
						effects = append(effects, revEff...)
						if revived {
							pet.defending = false
							pet.guardTargetID = 0
						}
					} else {
						revEff, revived := applySkillReviveOrHealEffects(b.playerUnitID, &p.HP, p.TotalStats.MaxHP, &b.playerBuffs, hit.Amount)
						effects = append(effects, revEff...)
						if revived {
							b.playerDefending = false
							b.playerGuardPet = false
						}
					}
					continue
				}
				if hit.TargetID == pet.ID {
					if logic.IsDispel {
						effects = append(effects, dispelNegativeBuffsFromTarget(pet.ID, &pet.HP, pet.MaxHP, &pet.Buffs)...)
					}
					actual := applyBattleHealToHP(&pet.HP, effectiveBattleMaxHP(pet.MaxHP, pet.Buffs), hit.Amount)
					effects = append(effects, healingBattleEffect(pet.ID, actual))
				} else if p.HP > 0 {
					if logic.IsDispel {
						effects = append(effects, dispelNegativeBuffsFromTarget(b.playerUnitID, &p.HP, p.TotalStats.MaxHP, &b.playerBuffs)...)
					}
					actual := applyBattleHealToHP(&p.HP, effectiveBattleMaxHP(p.TotalStats.MaxHP, b.playerBuffs), hit.Amount)
					effects = append(effects, healingBattleEffect(b.playerUnitID, actual))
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
			e.sendBattleActionWithEffects(s, 
				pet.ID,
				actType,
				plan.AttackerEffect,
				actionTarget,
				plan.TargetEffect,
				logic.Name,
				effects...,
			)
			if actType == battleActionSkill {
				if unlocks := collectSameOwnerUnlockEffects(pet.ID, b.playerUnitID, pet.ID, effects); len(unlocks) > 0 {
					e.sendBattleActionWithEffects(s, 0, battleActionClientFloat, 0, 0, 0, logic.Name, unlocks...)
				}
			}
			return BattleOutcomeContinue
		}
		fallthrough

	default:
		return e.executePetNormalAttack(s, pet, targetID)
	}
}

func (e *Env) executePetNormalAttack(s Session, pet *battlePetCombatant, targetID int32) int8 {
	b := s.BattleState().Battle
	enemy := b.findEnemy(targetID)
	if enemy == nil {
		enemy = b.firstLivingEnemy()
	}
	if enemy == nil {
		return BattleOutcomeVictory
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
	b.syncPrimaryEnemy()
	e.sendBattleActionWithEffects(s, 
		pet.ID,
		battleActionNormal,
		0,
		enemy.ID,
		0,
		trialNormalAttackName,
		dmgEffects...,
	)
	if b.allEnemiesDead() {
		return BattleOutcomeVictory
	}
	return BattleOutcomeContinue
}

// executeEnemySkillInSoloBattle 执行单人战斗中敌方的单体或群体技能，群体攻击若已波及护卫者则不触发护卫
func (e *Env) executeEnemySkillInSoloBattle(s Session, enemy *BattleEnemyCombatant, logic *config.SkillLogic, playerDefending bool) int8 {
	b := s.BattleState().Battle
	p := s.Player()
	if b == nil || p == nil || enemy == nil || logic == nil {
		return BattleOutcomeContinue
	}
	isMagical := logic.Formula.EffectType != config.EffectTypePhysicalDamage
	caster := buildEnemyConfigBattleStats(*enemy, isMagical)

	var candidates []config.BattleStats
	var primaryPool []int32
	playerEquipEffects := player.CollectPlayerEquipEffects(p)
	if p.HP > 0 {
		playerSnap := capturePlayerCombatantStats(p, b.playerUnitID)
		playerEquipEffects = playerSnap.EquipEffects
		buffedPlayer := buildConfigBattleStats(playerSnap, b.playerBuffs, isMagical)
		applySkillElementResistToTarget(&buffedPlayer, playerSnap, logic.Element)
		candidates = append(candidates, buffedPlayer)
		primaryPool = append(primaryPool, b.playerUnitID)
	}
	if b.pet != nil && b.pet.HP > 0 {
		buffedPet := buildPetConfigBattleStats(b.pet, isMagical)
		applySkillElementResistToTarget(&buffedPet, petCombatantStatsSnap(b.pet), logic.Element)
		candidates = append(candidates, buffedPet)
		primaryPool = append(primaryPool, b.pet.ID)
	}
	if len(candidates) == 0 || len(primaryPool) == 0 {
		return BattleOutcomeDefeat
	}
	primaryTargetID := primaryPool[rollBattleEnemyTargetIntn(len(primaryPool))]

	plan := logic.Execute(caster, 1, primaryTargetID, candidates)
	hitTargets := collectSkillHitTargetSet(plan.Hits, primaryTargetID)
	isGroupAttack := isGroupSkillAttack(logic, hitTargets)

	type guardBlockPair struct {
		guardID  int32
		targetID int32
	}
	var guardBlocks []guardBlockPair
	var effects []BattleEffect
	playerTookMagicDamage := false
	isMagicDamage := logic.Formula.EffectType == config.EffectTypeMagicalDamage
	for _, hit := range plan.Hits {
		tid := hit.TargetID
		if tid == 0 {
			tid = b.playerUnitID
		}
		if hit.IsDodged {
			effects = append(effects, textBattleEffect(tid, "闪避"))
			continue
		}
		if b.pet != nil && tid == b.pet.ID {
			guardedByPlayer := b.playerGuardPet && p.HP > 0 && !isIncapacitatedBuffs(b.playerBuffs) &&
				canGuardApplyToHit(isGroupAttack, hitTargets, b.playerUnitID)
			petDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, b.pet.defending, guardedByPlayer, false)
			if guardedByPlayer {
				guardBlocks = append(guardBlocks, guardBlockPair{guardID: b.playerUnitID, targetID: b.pet.ID})
				effects = append(effects, applyBattleDamageToPetWithBuffs(b.pet, petDmg)...)
				effects = append(effects, e.applySoloPlayerDamageLocked(s, guardDmg, playerEquipEffects, true)...)
				if isMagicDamage {
					playerTookMagicDamage = true
				}
			} else {
				effects = append(effects, applyBattleDamageToPetWithBuffs(b.pet, petDmg)...)
			}
			applyTianshuangPostHitDamageAndWeak(logic, enemy.ID, b.pet.ID, &b.pet.HP, b.pet.MaxHP, &b.pet.Buffs, 1, &effects)
			if dispEff, ok := tryDispelRandomPositiveBuffOnHit(logic, b.pet.ID, b.pet.HP, &b.pet.Buffs); ok {
				effects = append(effects, dispEff)
			}
			if logic.Buff != nil && logic.Buff.BuffType == config.BuffTypeSpeedMod && logic.Scope == config.SkillScopeEnemy && b.pet.HP > 0 {
				if spdEff, ok := applySpeedDebuffToTarget(b.pet.ID, &b.pet.Buffs, logic, logic.Name, 1); ok {
					effects = append(effects, spdEff)
				}
			}
			if logic.Buff != nil && logic.Buff.BuffType == config.BuffTypeDefenseMod && logic.Scope == config.SkillScopeEnemy && b.pet.HP > 0 {
				if defEff, ok := applyDefenseDebuffToTarget(b.pet.ID, &b.pet.Buffs, logic, logic.Name, 1); ok {
					effects = append(effects, defEff)
				}
			}
			continue
		}

		guardedByPet := b.pet != nil && b.pet.HP > 0 && b.pet.guardTargetID == b.playerUnitID && !isIncapacitatedBuffs(b.pet.Buffs) && !isCharmedActionActive(b.pet.Buffs) &&
			canGuardApplyToHit(isGroupAttack, hitTargets, b.pet.ID)
		playerDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, playerDefending, guardedByPet, false)
		if guardedByPet {
			guardBlocks = append(guardBlocks, guardBlockPair{guardID: b.pet.ID, targetID: b.playerUnitID})
			effects = append(effects, e.applySoloPlayerDamageLocked(s, playerDmg, playerEquipEffects, false)...)
			effects = append(effects, applyBattleDamageToPetWithBuffs(b.pet, guardDmg)...)
		} else {
			effects = append(effects, e.applySoloPlayerDamageLocked(s, playerDmg, playerEquipEffects, false)...)
		}
		if isMagicDamage {
			playerTookMagicDamage = true
		}
		applyTianshuangPostHitDamageAndWeak(logic, enemy.ID, b.playerUnitID, &p.HP, p.TotalStats.MaxHP, &b.playerBuffs, 1, &effects)
		if dispEff, ok := tryDispelRandomPositiveBuffOnHit(logic, b.playerUnitID, p.HP, &b.playerBuffs); ok {
			effects = append(effects, dispEff)
		}
		if logic.Buff != nil && logic.Buff.BuffType == config.BuffTypeSpeedMod && logic.Scope == config.SkillScopeEnemy && p.HP > 0 {
			if spdEff, ok := applySpeedDebuffToTarget(b.playerUnitID, &b.playerBuffs, logic, logic.Name, 1); ok {
				effects = append(effects, spdEff)
			}
		}
		if logic.Buff != nil && logic.Buff.BuffType == config.BuffTypeDefenseMod && logic.Scope == config.SkillScopeEnemy && p.HP > 0 {
			if defEff, ok := applyDefenseDebuffToTarget(b.playerUnitID, &b.playerBuffs, logic, logic.Name, 1); ok {
				effects = append(effects, defEff)
			}
		}
	}

	for _, pair := range guardBlocks {
		e.sendBattleGuardIntercept(s, pair.guardID, pair.targetID)
	}
	actionTarget := primaryTargetID
	if len(plan.Hits) > 0 && plan.Hits[0].TargetID != 0 {
		actionTarget = plan.Hits[0].TargetID
	}
	e.sendBattleActionWithEffects(s, 
		enemy.ID,
		battleActionSkill,
		plan.AttackerEffect,
		actionTarget,
		plan.TargetEffect,
		logic.Name,
		effects...,
	)
	if playerTookMagicDamage && p.HP > 0 {
		if healAmt, healName, healVis, triggered := tryTriggerMagicDamageHeal(p, nil, b.playerBuffs, &p.HP, p.TotalStats.MaxHP); triggered {
			e.sendBattleActionWithEffects(s, 
				b.playerUnitID,
				battleActionSkill,
				0,
				b.playerUnitID,
				healVis,
				healName,
				healingBattleEffect(b.playerUnitID, healAmt),
			)
		}
	}
	if e.soloSideAllDead(s) {
		return BattleOutcomeDefeat
	}
	return BattleOutcomeContinue
}

func (e *Env) tickSoloEndOfTurnEffectsLocked(s Session) int8 {
	b := s.BattleState().Battle
	p := s.Player()
	if b == nil || p == nil {
		return BattleOutcomeContinue
	}
	tickFabaoEffectEndOfRound(&b.fabaoEffect)
	var tickEffects []BattleEffect
	var cdTickEffects []BattleEffect
	if p.HP > 0 {
		prevHP := p.HP
		tickEffects = append(tickEffects, tickBuffsEndOfRound(&b.playerBuffs, buffTickOptions{
			UnitID:          b.playerUnitID,
			HP:              &p.HP,
			MaxHP:           p.TotalStats.MaxHP,
			MP:              &p.MP,
			MaxMP:           p.TotalStats.MaxMP,
			AllowTypedRegen: true,
			EquipEffects:    player.CollectPlayerEquipEffects(p),
			GodBlessUsed:    &b.godBlessUsed,
		})...)
		if prevHP > 0 && p.HP <= 0 {
			e.markSoloClientAutoRestoreOnDeathLocked(s)
		}
		cdTickEffects = append(cdTickEffects, tickSkillCooldownsEndOfRound(b.playerUnitID, b.cooldowns)...)
	}
	if b.pet != nil && b.pet.HP > 0 {
		if len(b.pet.Buffs) > 0 {
			tickEffects = append(tickEffects, tickBuffsEndOfRound(&b.pet.Buffs, buffTickOptions{
				UnitID:          b.pet.ID,
				HP:              &b.pet.HP,
				MaxHP:           b.pet.MaxHP,
				MP:              &b.pet.MP,
				MaxMP:           b.pet.MaxMP,
				AllowTypedRegen: true,
			})...)
		}
		cdTickEffects = append(cdTickEffects, tickSkillCooldownsEndOfRound(b.pet.ID, b.pet.Cooldowns)...)
	}
	for ei := range b.enemies {
		if b.enemies[ei].HP <= 0 || len(b.enemies[ei].Buffs) == 0 {
			continue
		}
		tickEffects = append(tickEffects, tickBuffsEndOfRound(&b.enemies[ei].Buffs, buffTickOptions{
			UnitID:          b.enemies[ei].ID,
			HP:              &b.enemies[ei].HP,
			MaxHP:           b.enemies[ei].MaxHP,
			SkipEffectRegen: true,
		})...)
	}
	if len(tickEffects) > 0 {
		tickEffects = append(tickEffects, cdTickEffects...)
		b.syncPrimaryEnemy()
		e.sendBattleActionWithEffects(s, 
			b.playerUnitID,
			battleActionClientInstant,
			0,
			0,
			0,
			"状态结算",
			tickEffects...,
		)
	} else if len(cdTickEffects) > 0 {
		e.sendBattleRawSyncAction(s, b.playerUnitID, cdTickEffects...)
	}
	if e.soloSideAllDead(s) {
		return BattleOutcomeDefeat
	}
	if b.allEnemiesDead() {
		return BattleOutcomeVictory
	}
	return BattleOutcomeContinue
}

func (e *Env) executeSingleEnemyActionInSoloBattle(s Session, enemy *BattleEnemyCombatant, playerDefending bool) int8 {
	b := s.BattleState().Battle
	p := s.Player()
	if b == nil || p == nil || enemy == nil || enemy.HP <= 0 {
		return BattleOutcomeContinue
	}
	if e.soloSideAllDead(s) {
		return BattleOutcomeDefeat
	}
	if isIncapacitatedBuffs(enemy.Buffs) {
		return BattleOutcomeContinue
	}

	if skillName := resolveEnemyActionSkillName(enemy, b.round); skillName != "" {
		if enemyLogic := config.GetSkillLogic(skillName); enemyLogic != nil &&
			enemyLogic.Scope == config.SkillScopeEnemy && enemyLogic.Formula.EffectType != 0 && len(enemyLogic.HitRates) <= 1 {
			return e.executeEnemySkillInSoloBattle(s, enemy, enemyLogic, playerDefending)
		}
	}

	enemyStats := buildEnemyConfigBattleStats(*enemy, false)
	targetPet := b.pet != nil && b.pet.HP > 0 && (p.HP <= 0 || battleRandFloat() < 0.35)
	if targetPet {
		pet := b.pet
		buffedPet := buildPetConfigBattleStats(pet, false)
		hit := config.ResolveDamageHit(enemyStats, buffedPet, config.NormalAttackSpec())
		var effects []BattleEffect
		actType, attEff := battleActionNormal, int32(0)
		if hit.IsDodged {
			effects = append(effects, textBattleEffect(pet.ID, "闪避"))
		} else {
			guardedByPlayer := b.playerGuardPet && p.HP > 0 && !isIncapacitatedBuffs(b.playerBuffs)
			petDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, pet.defending, guardedByPlayer, false)
			if guardedByPlayer {
				e.sendBattleGuardIntercept(s, b.playerUnitID, pet.ID)
				effects = append(effects, applyBattleDamageToPetWithBuffs(pet, petDmg)...)
				effects = append(effects, e.applySoloPlayerDamageLocked(s, guardDmg, player.CollectPlayerEquipEffects(p), true)...)
				actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
			} else {
				effects = append(effects, applyBattleDamageToPetWithBuffs(pet, petDmg)...)
			}
		}
		e.sendBattleActionWithEffects(s, 
			enemy.ID,
			actType,
			attEff,
			pet.ID,
			0,
			trialNormalAttackName,
			effects...,
		)
		if e.soloSideAllDead(s) {
			return BattleOutcomeDefeat
		}
		return BattleOutcomeContinue
	}

	playerSnap := capturePlayerCombatantStats(p, b.playerUnitID)
	buffedPlayer := buildConfigBattleStats(playerSnap, b.playerBuffs, false)
	hit := config.ResolveDamageHit(enemyStats, buffedPlayer, config.NormalAttackSpec())
	var effects []BattleEffect
	actType, attEff := battleActionNormal, int32(0)
	if hit.IsDodged {
		effects = append(effects, textBattleEffect(b.playerUnitID, "闪避"))
	} else {
		guardedByPet := b.pet != nil && b.pet.HP > 0 && b.pet.guardTargetID == b.playerUnitID && !isIncapacitatedBuffs(b.pet.Buffs)
		playerDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, playerDefending, guardedByPet, false)
		if guardedByPet {
			e.sendBattleGuardIntercept(s, b.pet.ID, b.playerUnitID)
			effects = append(effects, e.applySoloPlayerDamageLocked(s, playerDmg, playerSnap.EquipEffects, false)...)
			effects = append(effects, applyBattleDamageToPetWithBuffs(b.pet, guardDmg)...)
			actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
		} else {
			effects = append(effects, e.applySoloPlayerDamageLocked(s, playerDmg, playerSnap.EquipEffects, false)...)
		}
	}

	e.sendBattleActionWithEffects(s, 
		enemy.ID,
		actType,
		attEff,
		b.playerUnitID,
		0,
		trialNormalAttackName,
		effects...,
	)

	if e.soloSideAllDead(s) {
		return BattleOutcomeDefeat
	}

	if !hit.IsDodged && p.HP > 0 && !isIncapacitatedBuffs(b.playerBuffs) {
		if ok, cRate, atkRate, flatBonus, cName, cLvl, cVis := resolveEffectiveCounterSpec(p, nil, b.playerBuffs); ok && battleRandFloat() < cRate {
			cHit := config.ResolveDamageHit(buffedPlayer, enemyStats, config.CounterAttackSpec(atkRate, flatBonus, int32(cLvl)))
			var cEffects []BattleEffect
			if cHit.IsDodged {
				cEffects = append(cEffects, textBattleEffect(enemy.ID, "闪避"))
			} else {
				cEffects = append(cEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, cHit.Amount, &enemy.Buffs)...)
			}
			b.syncPrimaryEnemy()
			cActType, cAttEff, cTgtEff := resolveCounterAttackVisuals(p, cVis)
			e.sendBattleActionWithEffects(s, 
				b.playerUnitID,
				cActType,
				cAttEff,
				enemy.ID,
				cTgtEff,
				cName,
				cEffects...,
			)
			if b.allEnemiesDead() {
				return BattleOutcomeVictory
			}
		}
	}
	return BattleOutcomeContinue
}

func (e *Env) buildSoloRevivedPlayerAttackCommandLocked(s Session) (BattleCommand, bool) {
	b := s.BattleState().Battle
	if b == nil {
		return BattleCommand{}, false
	}
	enemy := b.firstLivingEnemy()
	if enemy == nil {
		return BattleCommand{}, false
	}
	cmd := BattleCommand{
		Action:         battleActionNormal,
		Side:           int8(b.round),
		ActorID:        b.playerUnitID,
		ActorPosition:  1,
		TargetID:       enemy.ID,
		TargetPosition: 4,
		Confirmed:      1,
	}
	if b.autoBattle {
		if b.autoPlayerCmd != nil && (b.autoPlayerCmd.Action == battleActionNormal || b.autoPlayerCmd.Action == battleActionSkill) {
			cmd = *b.autoPlayerCmd
			cmd.Side = int8(b.round)
			cmd.ActorID = b.playerUnitID
			cmd.ActorPosition = 1
			cmd.TargetID = enemy.ID
			cmd.TargetPosition = 4
		}
		e.applyConfiguredAutoSkillToCommand(s, &cmd)
	}
	return cmd, true
}

func (e *Env) buildSoloRevivedPetAttackCommandLocked(s Session) (BattleCommand, bool) {
	b := s.BattleState().Battle
	if b == nil || b.pet == nil {
		return BattleCommand{}, false
	}
	enemy := b.firstLivingEnemy()
	if enemy == nil {
		return BattleCommand{}, false
	}
	return BattleCommand{
		Action:         battleActionNormal,
		Side:           int8(b.round),
		ActorID:        b.pet.ID,
		ActorPosition:  2,
		TargetID:       enemy.ID,
		TargetPosition: 4,
		Confirmed:      1,
	}, true
}

// tickSoloStartOfRoundPeriodicBuffsLocked 在回合最开始优先结算持续回血与持续伤害
func (e *Env) tickSoloStartOfRoundPeriodicBuffsLocked(s Session) {
	b := s.BattleState().Battle
	p := s.Player()
	if b == nil || p == nil {
		return
	}
	var startEffects []BattleEffect
	if p.HP > 0 {
		prevHP := p.HP
		startEffects = append(startEffects, tickBuffsStartOfRound(&b.playerBuffs, buffTickOptions{
			UnitID:          b.playerUnitID,
			HP:              &p.HP,
			MaxHP:           p.TotalStats.MaxHP,
			MP:              &p.MP,
			MaxMP:           p.TotalStats.MaxMP,
			AllowTypedRegen: true,
			EquipEffects:    player.CollectPlayerEquipEffects(p),
			GodBlessUsed:    &b.godBlessUsed,
		})...)
		if prevHP > 0 && p.HP <= 0 {
			e.markSoloClientAutoRestoreOnDeathLocked(s)
		}
	}
	if b.pet != nil && b.pet.HP > 0 && len(b.pet.Buffs) > 0 {
		startEffects = append(startEffects, tickBuffsStartOfRound(&b.pet.Buffs, buffTickOptions{
			UnitID:          b.pet.ID,
			HP:              &b.pet.HP,
			MaxHP:           b.pet.MaxHP,
			MP:              &b.pet.MP,
			MaxMP:           b.pet.MaxMP,
			AllowTypedRegen: true,
		})...)
	}
	for ei := range b.enemies {
		if b.enemies[ei].HP <= 0 || len(b.enemies[ei].Buffs) == 0 {
			continue
		}
		startEffects = append(startEffects, tickBuffsStartOfRound(&b.enemies[ei].Buffs, buffTickOptions{
			UnitID:          b.enemies[ei].ID,
			HP:              &b.enemies[ei].HP,
			MaxHP:           b.enemies[ei].MaxHP,
			SkipEffectRegen: true,
		})...)
	}
	if len(startEffects) > 0 {
		b.syncPrimaryEnemy()
		e.sendBattleActionWithEffects(s,
			b.playerUnitID,
			battleActionClientInstant,
			0,
			0,
			0,
			"状态结算",
			startEffects...,
		)
	}
}

func (e *Env) completeBattleRound(s Session, playerCmd BattleCommand, petCmd *BattleCommand) {
	if s.BattleState().Battle == nil || !s.BattleState().Battle.active {
		return
	}
	b := s.BattleState().Battle
	b.stopAutoTurnTimer()
	b.stopManualTurnTimer()
	s.Player().State = player.StateExecutingAction
	b.pendingPlayerCmd = nil
	b.pendingPetCmd = nil
	b.roundActionCount = 0
	b.roundSync.reset()
	b.needTurnReopen = false
	b.playerGuardPet = false
	b.playerDefending = false
	if b.pet != nil {
		b.pet.defending = false
		b.pet.guardTargetID = 0
	}

	e.tickSoloStartOfRoundPeriodicBuffsLocked(s)

	playerActed := false
	petActed := false
	if !b.allEnemiesDead() && !e.soloSideAllDead(s) {
		if s.Player().HP > 0 && playerCmd.Action == battleActionGuard && b.pet != nil && b.pet.HP > 0 && !isIncapacitatedBuffs(b.playerBuffs) {
			b.playerGuardPet = true
			playerActed = true
		}
		if petCmd != nil && petCmd.Action == battleActionGuard && b.pet != nil && b.pet.HP > 0 && !isIncapacitatedBuffs(b.pet.Buffs) && !isCharmedActionActive(b.pet.Buffs) {
			b.pet.guardTargetID = b.playerUnitID
			petActed = true
		}
	}

	playerQueued := !b.allEnemiesDead() && !e.soloSideAllDead(s) && s.Player().HP > 0 && !playerActed && playerCmd.Action != battleActionGuard
	petQueued := !b.allEnemiesDead() && !e.soloSideAllDead(s) && b.pet != nil && b.pet.HP > 0 && !petActed && (petCmd == nil || petCmd.Action != battleActionGuard)

	// 防御在回合出手前立即生效，确保先手敌人攻击时也能触发防御减伤
	if playerQueued && playerCmd.Action == battleActionDefend && !isIncapacitatedBuffs(b.playerBuffs) {
		b.playerDefending = true
		s.Player().SP = clampInt16(int32(s.Player().SP)+int32(defaultBattleDefendSPGain), 0, int32(resolvePlayerMaxSP(s.Player())))
		e.sendBattleActionWithEffects(s,
			b.playerUnitID,
			battleActionClientFloat,
			0,
			0,
			0,
			"防御",
			defendBattleEffect(b.playerUnitID, defaultBattleDefendSPGain),
		)
		playerQueued = false
		playerActed = true
	}
	if petQueued && petCmd != nil && petCmd.Action == battleActionDefend && !isIncapacitatedBuffs(b.pet.Buffs) && !isCharmedActionActive(b.pet.Buffs) {
		b.pet.defending = true
		e.sendBattleActionWithEffects(s,
			b.pet.ID,
			battleActionClientFloat,
			0,
			0,
			0,
			"防御",
			defendBattleEffect(b.pet.ID, 0),
		)
		petQueued = false
		petActed = true
	}

	playerHasCmd := playerCmd.Action != 0
	petHasCmd := petCmd != nil && petCmd.Action != 0

	type soloActionEntry struct {
		kind     int // 0 人物，1 宠物，2 敌方
		enemyIdx int
		speed    int32
		pos      int16
	}
	entries := make([]soloActionEntry, 0, 2+len(b.enemies))
	if playerQueued {
		baseSpd := s.Player().TotalStats.Speed
		if baseSpd <= 0 {
			baseSpd = 100
		}
		playerPos := b.playerPosition
		if playerPos < 1 {
			playerPos = 1
		}
		entries = append(entries, soloActionEntry{
			kind:  0,
			speed: effectiveBattleSpeed(int32(baseSpd), b.playerBuffs),
			pos:   playerPos,
		})
	}
	if petQueued {
		entries = append(entries, soloActionEntry{
			kind:  1,
			speed: effectiveBattleSpeed(int32(b.pet.Stats.Speed), b.pet.Buffs),
			pos:   b.pet.Position,
		})
	}
	if !b.allEnemiesDead() && !e.soloSideAllDead(s) {
		for i := range b.enemies {
			if b.enemies[i].HP > 0 {
				entries = append(entries, soloActionEntry{
					kind:     2,
					enemyIdx: i,
					speed:    effectiveBattleSpeed(int32(b.enemies[i].Speed), b.enemies[i].Buffs),
					pos:      b.enemies[i].Position,
				})
			}
		}
	}
	currentSoloEntrySpeed := func(entry soloActionEntry) int32 {
		switch entry.kind {
		case 0:
			baseSpd := s.Player().TotalStats.Speed
			if baseSpd <= 0 {
				baseSpd = 100
			}
			return effectiveBattleSpeed(int32(baseSpd), b.playerBuffs)
		case 1:
			if b.pet == nil {
				return 0
			}
			return effectiveBattleSpeed(int32(b.pet.Stats.Speed), b.pet.Buffs)
		default:
			return effectiveBattleSpeed(int32(b.enemies[entry.enemyIdx].Speed), b.enemies[entry.enemyIdx].Buffs)
		}
	}

	playerEntryIdx, petEntryIdx := -1, -1
	for i, entry := range entries {
		if entry.kind == 0 {
			playerEntryIdx = i
		} else if entry.kind == 1 {
			petEntryIdx = i
		}
	}

	// 按实时速度动态选取下一个存活且尚未出手的单位；若友方被复活且本回合未出手，则无视速度立即紧随复活者出手
	acted := make([]bool, len(entries))
	for {
		nextIdx := -1
		var bestSpeed int32
		for idx, entry := range entries {
			if acted[idx] {
				continue
			}
			eligible := false
			switch entry.kind {
			case 0:
				eligible = !playerActed && s.Player().HP > 0
			case 1:
				eligible = !petActed && b.pet != nil && b.pet.HP > 0
			case 2:
				eligible = !e.soloSideAllDead(s) && !b.allEnemiesDead() && b.enemies[entry.enemyIdx].HP > 0
			}
			if !eligible {
				continue
			}
			spd := currentSoloEntrySpeed(entry)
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
		switch entry.kind {
		case 0:
			playerActed = true
			if b.allEnemiesDead() {
				var pLogic *config.SkillLogic
				if playerCmd.Action == battleActionSkill {
					pLogic, _, _ = e.resolveBattleSkill(s, playerCmd)
				}
				if shouldExecuteActionAfterAllEnemiesDead(playerCmd, pLogic) && !isIncapacitatedBuffs(b.playerBuffs) {
					if playerCmd.Action != battleActionSkill || canCastAllySkillPostVictory(pLogic, s.Player().MP, b.cooldowns, b.pet, s.Player(), b.fabaoCastCounts) {
						_, _ = e.executePlayerBattleCommand(s, playerCmd)
					}
				}
				continue
			}
			petWasDead := b.pet != nil && b.pet.HP <= 0
			_, _ = e.executePlayerBattleCommand(s, playerCmd)
			if petWasDead && b.pet != nil && b.pet.HP > 0 && !petActed && !b.allEnemiesDead() {
				petActed = true
				if petEntryIdx >= 0 {
					acted[petEntryIdx] = true
				}
				var revCmd BattleCommand
				ok := false
				if petHasCmd && petCmd != nil {
					revCmd = *petCmd
					ok = true
				} else {
					revCmd, ok = e.buildSoloRevivedPetAttackCommandLocked(s)
				}
				if ok {
					_ = e.executePetBattleCommand(s, &revCmd)
				}
			}
		case 1:
			petActed = true
			if b.allEnemiesDead() {
				if petCmd != nil && !isIncapacitatedBuffs(b.pet.Buffs) && !isCharmedActionActive(b.pet.Buffs) {
					var petLogic *config.SkillLogic
					if petCmd.Action == battleActionSkill {
						petLogic = config.GetPetSkillLogicByID(petCmd.SkillID)
					}
					if shouldExecuteActionAfterAllEnemiesDead(*petCmd, petLogic) {
						if petCmd.Action != battleActionSkill || canCastAllySkillPostVictory(petLogic, b.pet.MP, b.pet.Cooldowns, b.pet, nil, nil) {
							_ = e.executePetBattleCommand(s, petCmd)
						}
					}
				}
				continue
			}
			playerWasDead := s.Player().HP <= 0
			_ = e.executePetBattleCommand(s, petCmd)
			if playerWasDead && s.Player().HP > 0 && !playerActed && !b.allEnemiesDead() {
				playerActed = true
				if playerEntryIdx >= 0 {
					acted[playerEntryIdx] = true
				}
				var revCmd BattleCommand
				ok := false
				if playerHasCmd {
					revCmd = playerCmd
					ok = true
				} else {
					revCmd, ok = e.buildSoloRevivedPlayerAttackCommandLocked(s)
				}
				if ok {
					_, _ = e.executePlayerBattleCommand(s, revCmd)
				}
			}
		case 2:
			_ = e.executeSingleEnemyActionInSoloBattle(s, &b.enemies[entry.enemyIdx], b.playerDefending)
		}
	}

	outcome := BattleOutcomeContinue
	if b.allEnemiesDead() {
		outcome = BattleOutcomeVictory
	} else if e.soloSideAllDead(s) {
		outcome = BattleOutcomeDefeat
	} else {
		outcome = e.tickSoloEndOfTurnEffectsLocked(s)
	}

	if outcome != BattleOutcomeContinue {
		b.pendingEnd = true
		b.outcome = outcome
	}

	if actorID, syncEffects, ok := b.roundSync.buildRoundEndBarrier(b.playerUnitID); ok {
		e.sendBattleRawSyncAction(s, actorID, syncEffects...)
	}
	playPkt := newBattleRoundPlayPacket(b.round)
	_ = s.SendPacket(playPkt)
	b.deliverToSpectators(playPkt)
	b.awaitingAck = true
	targetBattle := b
	expectedRound := b.round
	b.ackCtrl.scheduleForActionsLocked(b.active, b.roundActionCount, func() {
		e.handleSoloAckTimeout(s, targetBattle, expectedRound)
	})
}

func (e *Env) handleSoloAckTimeout(s Session, targetBattle *BattleSession, expectedRound int32) {
	if s == nil || targetBattle == nil {
		return
	}
	s.SessionLock()
	b := s.BattleState().Battle
	if b != targetBattle || !b.active || !b.awaitingAck || b.round != expectedRound {
		s.SessionUnlock()
		return
	}
	drainedSpectators := e.handleBattleTurnAck(s, true)
	s.SessionUnlock()
	if len(drainedSpectators) > 0 {
		finishSpectators(drainedSpectators, "观战的战斗已结束。")
	}
}

func (e *Env) scheduleManualTurnTimeoutLocked(s Session, expectedRound int32) {
	b := s.BattleState().Battle
	if b == nil || !b.active || b.spar != nil || b.team != nil || b.awaitingAck || b.pendingEnd {
		return
	}
	targetBattle := b
	b.manualTurnCtrl.scheduleAfterLocked(true, getBattleManualTurnTimeout(), func() {
		e.handleSoloManualTurnTimeout(s, targetBattle, expectedRound)
	})
}

func (e *Env) handleSoloManualTurnTimeout(s Session, targetBattle *BattleSession, expectedRound int32) {
	if s == nil || targetBattle == nil {
		return
	}
	s.SessionLock()
	defer s.SessionUnlock()

	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		return
	}
	b := s.BattleState().Battle
	if b == nil || b != targetBattle || !b.active || b.spar != nil || b.team != nil || b.awaitingAck || b.pendingEnd || b.round != expectedRound {
		return
	}
	b.stopManualTurnTimer()
	b.stopAutoTurnTimer()
	b.autoBattle = true

	var autoCmd BattleCommand
	if b.pendingPlayerCmd != nil {
		autoCmd = *b.pendingPlayerCmd
	} else if b.autoPlayerCmd != nil {
		autoCmd = *b.autoPlayerCmd
	} else {
		enemyID := b.enemyUnitID
		if enemy := b.firstLivingEnemy(); enemy != nil {
			enemyID = enemy.ID
		}
		autoCmd = BattleCommand{
			Action:         battleActionNormal,
			ActorID:        b.playerUnitID,
			ActorPosition:  1,
			TargetID:       enemyID,
			TargetPosition: 4,
			Confirmed:      1,
		}
	}
	autoCmd.Side = int8(b.round)
	autoCmd.ActorID = b.playerUnitID
	autoCmd.ActorPosition = 1
	autoCmd.Manual = false
	autoCmd.Legacy = false
	e.applyConfiguredAutoSkillToCommand(s, &autoCmd)
	if autoCmd.Action == battleActionNormal || autoCmd.Action == battleActionSkill {
		targetAlive := false
		if autoCmd.TargetID != 0 && autoCmd.TargetID != b.playerUnitID {
			for i := range b.enemies {
				if b.enemies[i].ID == autoCmd.TargetID && b.enemies[i].HP > 0 {
					targetAlive = true
					break
				}
			}
		}
		if !targetAlive {
			if enemy := b.firstLivingEnemy(); enemy != nil {
				autoCmd.TargetID = enemy.ID
				autoCmd.TargetPosition = 4
			}
		}
	}
	autoCopy := autoCmd
	b.autoPlayerCmd = &autoCopy

	var autoPet *BattleCommand
	if b.pet != nil && b.pet.HP > 0 {
		if b.pendingPetCmd != nil {
			cp := *b.pendingPetCmd
			autoPet = &cp
		} else if b.autoPetCmd != nil {
			cp := *b.autoPetCmd
			autoPet = &cp
		} else {
			enemyID := b.enemyUnitID
			if enemy := b.firstLivingEnemy(); enemy != nil {
				enemyID = enemy.ID
			}
			autoPet = &BattleCommand{
				Action:         battleActionNormal,
				Side:           int8(b.round),
				ActorID:        b.pet.ID,
				ActorPosition:  2,
				TargetID:       enemyID,
				TargetPosition: 4,
				Confirmed:      1,
			}
		}
		autoPet.Side = int8(b.round)
		autoPet.ActorID = b.pet.ID
		autoPet.ActorPosition = 2
		petCopy := *autoPet
		b.autoPetCmd = &petCopy
	}
	e.completeBattleRound(s, autoCmd, autoPet)
}

func (e *Env) scheduleAutoBattleTurnLocked(s Session, expectedRound int32) {
	b := s.BattleState().Battle
	if b == nil || !b.active || b.spar != nil || !b.autoBattle || b.awaitingAck || b.pendingEnd {
		return
	}
	b.stopAutoTurnTimer()
	delay := getAutoBattleTurnDelay()
	if b.restoreClientAuto {
		delay = getClientAutoRestoreDelay()
	}
	targetBattle := b
	b.autoTurnTimer = time.AfterFunc(delay, func() {
		e.executeScheduledAutoTurn(s, targetBattle, expectedRound)
	})
}

func (e *Env) executeScheduledAutoTurn(s Session, targetBattle *BattleSession, expectedRound int32) {
	if s == nil || targetBattle == nil {
		return
	}
	s.SessionLock()
	defer s.SessionUnlock()

	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		return
	}
	b := s.BattleState().Battle
	if b == nil || b != targetBattle || !b.active || b.spar != nil || b.awaitingAck || b.pendingEnd || !b.autoBattle || b.round != expectedRound {
		return
	}
	b.stopAutoTurnTimer()

	var autoCmd BattleCommand
	if b.pendingPlayerCmd != nil {
		autoCmd = *b.pendingPlayerCmd
	} else if b.autoPlayerCmd != nil {
		autoCmd = *b.autoPlayerCmd
	} else {
		autoCmd = BattleCommand{
			Action:         battleActionNormal,
			ActorID:        b.playerUnitID,
			ActorPosition:  1,
			TargetID:       b.enemyUnitID,
			TargetPosition: 4,
			Confirmed:      1,
		}
	}
	autoCmd.Side = int8(b.round)
	autoCmd.ActorID = b.playerUnitID
	autoCmd.Manual = false
	autoCmd.Legacy = false
	e.applyConfiguredAutoSkillToCommand(s, &autoCmd)

	if autoCmd.Action == battleActionNormal || autoCmd.Action == battleActionSkill {
		targetAlive := false
		if autoCmd.TargetID != 0 && autoCmd.TargetID != b.playerUnitID {
			for i := range b.enemies {
				if b.enemies[i].ID == autoCmd.TargetID && b.enemies[i].HP > 0 {
					targetAlive = true
					break
				}
			}
		}
		if !targetAlive {
			if enemy := b.firstLivingEnemy(); enemy != nil {
				autoCmd.TargetID = enemy.ID
				autoCmd.TargetPosition = 4
			}
		}
	}
	autoCopy := autoCmd
	b.autoPlayerCmd = &autoCopy

	var autoPet *BattleCommand
	if b.pet != nil && b.pet.HP > 0 {
		if b.pendingPetCmd != nil {
			cp := *b.pendingPetCmd
			autoPet = &cp
		} else if b.autoPetCmd != nil {
			cp := *b.autoPetCmd
			autoPet = &cp
		} else {
			autoPet = &BattleCommand{
				Action:        battleActionNormal,
				Side:          int8(b.round),
				ActorID:       b.pet.ID,
				ActorPosition: 2,
				TargetID:      autoCmd.TargetID,
				Confirmed:     1,
			}
		}
		autoPet.Side = int8(b.round)
		autoPet.ActorID = b.pet.ID
		petCopy := *autoPet
		b.autoPetCmd = &petCopy
	}

	e.completeBattleRound(s, autoCmd, autoPet)
}

func (e *Env) dispatchSparCommandLocked(s Session, pkt *protocol.Packet, b *BattleSession) {
	spar := b.spar
	cmd, ok := parseBattleCommandPacket(pkt, b)
	if !ok {
		s.SessionUnlock()
		spar.ReopenTurnForAutoCancel(s)
		return
	}
	if cmd.IsReady101 {
		s.SessionUnlock()
		return
	}

	if cmd.Action == battleActionClientFlee {
		s.SessionUnlock()
		spar.SubmitCommand(s, &battleSubmittedCommand{cmd: cmd})
		return
	}

	isPetCmd := cmd.ActorPosition == 2 || cmd.ActorID == pet.DefaultUnitID(b.playerUnitID) || spar.isBattlePetUnitForSession(s, cmd.ActorID)

	if cmd.Action == battleActionFlee {
		if cmd.Manual || cmd.Legacy || cmd.TargetID < 0 {
			s.SessionUnlock()
			spar.SubmitCommand(s, &battleSubmittedCommand{cmd: cmd})
			return
		}
		if isPetCmd {
			s.SessionUnlock()
			return
		}
		b.pendingPlayerCmd = nil
		b.pendingPetCmd = nil
		b.autoBattle = false
		b.restoreClientAuto = false
		b.preserveRestoredPetAuto = false
		b.autoPlayerCmd = nil
		b.autoPetCmd = nil
		s.SessionUnlock()
		spar.ReopenTurnForAutoCancel(s)
		return
	}

	if isPetCmd {
		if !spar.hasBattlePetForSession(s) {
			s.SessionUnlock()
			return
		}
		cmd.ActorPosition = 2
		isAuto := !cmd.Manual && !cmd.Legacy
		if isAuto {
			b.autoBattle = true
			autoCopy := cmd
			b.autoPetCmd = &autoCopy
		} else if cmd.Manual {
			b.autoBattle = false
			b.restoreClientAuto = false
			b.preserveRestoredPetAuto = false
			b.autoPetCmd = nil
		}
		sub := e.buildBattleSubmittedCommandWithIgnoreItemLocked(s, cmd, spar.isPetCharmedForSession(s))
		sub.isAuto = isAuto
		s.SessionUnlock()
		spar.SubmitPetCommand(s, sub)
		return
	}

	cmd.ActorID = b.playerUnitID
	cmd.ActorPosition = 1
	if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill) && (cmd.TargetID == b.playerUnitID || cmd.TargetID == 0) {
		if enemy := b.firstLivingEnemy(); enemy != nil {
			cmd.TargetID = enemy.ID
			cmd.TargetPosition = 1
		}
	}
	isAuto := !cmd.Manual && !cmd.Legacy
	if isAuto {
		e.recordAutoClientSelection(s, cmd)
		e.applyConfiguredAutoSkillToCommand(s, &cmd)
		b.autoBattle = true
		autoCopy := cmd
		b.autoPlayerCmd = &autoCopy
	} else if cmd.Manual {
		b.autoBattle = false
		b.restoreClientAuto = false
		b.preserveRestoredPetAuto = false
		b.autoPlayerCmd = nil
	}

	sub := e.buildBattleSubmittedCommandLocked(s, cmd)
	sub.isAuto = isAuto
	s.SessionUnlock()
	spar.SubmitCommand(s, sub)
}

// handleBattleCommandPacket 处理回合战斗操作指令（OpCode 1041）
func (e *Env) handleBattleCommandPacket(s Session, pkt *protocol.Packet) {
	s.SessionLock()
	if !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	if s.BattleState().Spectating != nil {
		shouldExit := pkt != nil && len(pkt.Elements) == 1
		if shouldExit {
			if action, ok := pkt.GetInteger(0); !ok || int32(action) != battleActionExitSpectate {
				shouldExit = false
			}
		}
		s.SessionUnlock()
		if shouldExit {
			e.exitSpectate(s, true)
		}
		return
	}
	if s.BattleState().Battle == nil || !s.BattleState().Battle.active {
		s.SessionUnlock()
		return
	}
	b := s.BattleState().Battle
	if b.spar != nil {
		e.dispatchSparCommandLocked(s, pkt, b)
		return
	}
	if b.team != nil {
		e.dispatchTeamBattleCommandLocked(s, pkt, b)
		return
	}
	var drainedSpectators []*spectateSession
	defer func() {
		s.SessionUnlock()
		if len(drainedSpectators) > 0 {
			finishSpectators(drainedSpectators, "观战的战斗已结束。")
		}
	}()

	cmd, ok := parseBattleCommandPacket(pkt, b)
	if !ok {
		_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
		return
	}
	if cmd.IsReady101 {
		return
	}

	if cmd.Action == battleActionClientFlee {
		b.stopAutoTurnTimer()
		if rollBattleFleeSuccess(s.Player()) {
			drainedSpectators = e.finishBattle(s, BattleOutcomeFled)
			return
		}
		e.handleSoloFleeFailureLocked(s, cmd)
		return
	}

	if cmd.Action == battleActionFlee {
		b.stopAutoTurnTimer()
		// 手动 10 字段逃跑指令、旧版单字段逃跑或 TargetID < 0 撤退指令执行逃跑判定
		if cmd.Manual || cmd.Legacy || cmd.TargetID < 0 {
			if rollBattleFleeSuccess(s.Player()) {
				drainedSpectators = e.finishBattle(s, BattleOutcomeFled)
				return
			}
			e.handleSoloFleeFailureLocked(s, cmd)
			return
		}
		// 3 字段 [201, side, actorID] 为取消自动战斗通知
		if isPetCmd := cmd.ActorPosition == 2 || (b.pet != nil && cmd.ActorID == b.pet.ID) || cmd.ActorID == pet.DefaultUnitID(b.playerUnitID); isPetCmd {
			return
		}
		b.autoBattle = false
		b.restoreClientAuto = false
		b.preserveRestoredPetAuto = false
		b.autoPlayerCmd = nil
		b.autoPetCmd = nil
		if b.awaitingAck || b.pendingEnd {
			return
		}
		b.pendingPlayerCmd = nil
		b.pendingPetCmd = nil
		b.needTurnReopen = false
		_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
		e.scheduleManualTurnTimeoutLocked(s, b.round)
		return
	}

	if b.pendingEnd {
		return
	}

	isPetCmd := cmd.ActorPosition == 2 || (b.pet != nil && cmd.ActorID == b.pet.ID) || cmd.ActorID == pet.DefaultUnitID(b.playerUnitID)

	if b.awaitingAck {
		// 动画播放期间在自动设定窗口修改配置，客户端只会上报一次 9 字段自动包并清空 ao.g，需保留到下一回合生效
		if !cmd.Manual && !cmd.Legacy {
			if b.restoreClientAuto {
				b.restoreClientAuto = false
				_ = s.SendPacket(newBattleShowAutoBoxPacket())
			}
			if isPetCmd && b.preserveRestoredPetAuto {
				b.preserveRestoredPetAuto = false
				restorePetAutoCmdIfClientReset(&cmd, b.autoPetCmd)
			}
			if s.Player().HP > 0 {
				if isPetCmd {
					if b.pet != nil && b.pet.HP > 0 {
						if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill || cmd.Action == 0) &&
							!shouldSkipPetEnemyTargetRewrite(cmd) &&
							(cmd.TargetID == b.playerUnitID || cmd.TargetID == b.pet.ID || cmd.TargetID == 0) {
							if enemy := b.firstLivingEnemy(); enemy != nil {
								cmd.TargetID = enemy.ID
								cmd.TargetPosition = 4
							}
						}
						cmd.ActorID = b.pet.ID
						cmd.ActorPosition = 2
						b.autoBattle = true
						autoPetCopy := cmd
						b.autoPetCmd = &autoPetCopy
					}
				} else {
					if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill) &&
						(cmd.TargetID == b.playerUnitID || cmd.TargetID == 0) {
						if enemy := b.firstLivingEnemy(); enemy != nil {
							cmd.TargetID = enemy.ID
							cmd.TargetPosition = 4
						}
					}
					cmd.ActorID = b.playerUnitID
					cmd.ActorPosition = 1
					e.recordAutoClientSelection(s, cmd)
					e.applyConfiguredAutoSkillToCommand(s, &cmd)
					b.autoBattle = true
					autoCopy := cmd
					b.autoPlayerCmd = &autoCopy
				}
			}
		}
		return
	}

	if isPetCmd {
		if b.pet == nil {
			return
		}
		b.needTurnReopen = false
		if !cmd.Manual && !cmd.Legacy {
			if b.restoreClientAuto {
				b.restoreClientAuto = false
				_ = s.SendPacket(newBattleShowAutoBoxPacket())
			}
			if b.preserveRestoredPetAuto {
				b.preserveRestoredPetAuto = false
				restorePetAutoCmdIfClientReset(&cmd, b.autoPetCmd)
			}
		}
		if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill || cmd.Action == 0) &&
			!shouldSkipPetEnemyTargetRewrite(cmd) &&
			(cmd.TargetID == b.playerUnitID || cmd.TargetID == b.pet.ID || cmd.TargetID == 0) {
			if enemy := b.firstLivingEnemy(); enemy != nil {
				cmd.TargetID = enemy.ID
				cmd.TargetPosition = 4
			}
		}
		cmd.ActorID = b.pet.ID
		cmd.ActorPosition = 2
		petCopy := cmd
		b.pendingPetCmd = &petCopy
		if !cmd.Manual && !cmd.Legacy {
			b.autoBattle = true
			autoPetCopy := cmd
			b.autoPetCmd = &autoPetCopy
		} else if cmd.Manual {
			b.stopAutoTurnTimer()
			b.autoBattle = false
			b.restoreClientAuto = false
			b.preserveRestoredPetAuto = false
			b.autoPlayerCmd = nil
			b.autoPetCmd = nil
		}
		if b.pendingPlayerCmd != nil || s.Player().HP <= 0 {
			var pCmd BattleCommand
			if b.pendingPlayerCmd != nil {
				pCmd = *b.pendingPlayerCmd
			}
			e.completeBattleRound(s, pCmd, b.pendingPetCmd)
		} else {
			readyPkt := newBattleReadyPacket(b.pet.ID)
			_ = s.SendPacket(readyPkt)
			b.deliverToSpectators(readyPkt)
		}
		return
	}

	// 自动战斗下客户端可能把自身作占位目标，修正为当前存活敌方
	if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill) &&
		(cmd.TargetID == b.playerUnitID || cmd.TargetID == 0) {
		if enemy := b.firstLivingEnemy(); enemy != nil {
			cmd.TargetID = enemy.ID
			cmd.TargetPosition = 4
		}
	}

	cmd.ActorID = b.playerUnitID
	cmd.ActorPosition = 1
	if !cmd.Manual && !cmd.Legacy && b.restoreClientAuto {
		b.restoreClientAuto = false
		_ = s.SendPacket(newBattleShowAutoBoxPacket())
	}
	if s.Player().HP <= 0 {
		if !cmd.Manual && !cmd.Legacy {
			e.recordAutoClientSelection(s, cmd)
			e.applyConfiguredAutoSkillToCommand(s, &cmd)
			b.autoBattle = true
			autoCopy := cmd
			b.autoPlayerCmd = &autoCopy
			b.needTurnReopen = false
			if b.pet != nil && b.pet.HP > 0 && b.pendingPetCmd == nil {
				e.scheduleAutoBattleTurnLocked(s, b.round)
				return
			}
			if b.pendingPetCmd != nil {
				e.completeBattleRound(s, cmd, b.pendingPetCmd)
			}
			return
		}
		if cmd.Manual {
			b.stopAutoTurnTimer()
			b.autoBattle = false
			b.restoreClientAuto = false
			b.preserveRestoredPetAuto = false
			b.autoPlayerCmd = nil
			b.autoPetCmd = nil
		}
		return
	}
	if !cmd.Manual && !cmd.Legacy {
		e.recordAutoClientSelection(s, cmd)
		e.applyConfiguredAutoSkillToCommand(s, &cmd)
		b.autoBattle = true
		autoCopy := cmd
		b.autoPlayerCmd = &autoCopy
	} else if cmd.Manual {
		b.stopAutoTurnTimer()
		b.autoBattle = false
		b.restoreClientAuto = false
		b.preserveRestoredPetAuto = false
		b.autoPlayerCmd = nil
		b.autoPetCmd = nil
	}
	b.needTurnReopen = false
	b.pendingPlayerCmd = &cmd

	if b.pet != nil && b.pet.HP > 0 && b.pendingPetCmd == nil {
		readyPkt := newBattleReadyPacket(b.playerUnitID)
		_ = s.SendPacket(readyPkt)
		b.deliverToSpectators(readyPkt)
		// 重置自动计时器，避免人物与宠物两条 1041 更新包之间被 500ms 定时器打断拆成两回合
		if b.autoBattle && !cmd.Manual && !cmd.Legacy {
			e.scheduleAutoBattleTurnLocked(s, b.round)
		}
		return
	}
	playerCmd := *b.pendingPlayerCmd
	e.completeBattleRound(s, playerCmd, b.pendingPetCmd)
}

// handleBattleControlPacket 处理回合动画播放完成确认（OpCode 1040 SubCmd 2）
func (e *Env) handleBattleControlPacket(s Session, pkt *protocol.Packet) {
	s.SessionLock()

	if !s.IsInWorld() || s.Player() == nil || pkt == nil || len(pkt.Elements) == 0 {
		s.SessionUnlock()
		return
	}
	subCmd, ok := pkt.GetInteger(0)
	if !ok || int8(subCmd) != battleSubCmdPlayRound {
		s.SessionUnlock()
		return
	}
	if s.BattleState().Spectating != nil {
		s.SessionUnlock()
		return
	}
	if s.BattleState().Battle != nil && s.BattleState().Battle.active && s.BattleState().Battle.spar != nil {
		spar := s.BattleState().Battle.spar
		s.SessionUnlock()
		spar.HandleAck(s)
		return
	}
	if s.BattleState().Battle != nil && s.BattleState().Battle.active && s.BattleState().Battle.team != nil {
		tb := s.BattleState().Battle.team
		s.SessionUnlock()
		tb.HandleAck(s)
		return
	}
	if s.BattleState().Battle != nil && s.BattleState().Battle.active && !s.BattleState().Battle.awaitingAck {
		b := s.BattleState().Battle
		if b.needTurnReopen && !b.pendingEnd {
			b.needTurnReopen = false
			if b.pendingPlayerCmd == nil && !b.autoBattle {
				_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
				e.scheduleManualTurnTimeoutLocked(s, b.round)
			}
		}
		s.SessionUnlock()
		return
	}
	drainedSpectators := e.handleBattleTurnAck(s, false)
	s.SessionUnlock()
	if len(drainedSpectators) > 0 {
		finishSpectators(drainedSpectators, "观战的战斗已结束。")
	}
}

func (e *Env) handleBattleTurnAck(s Session, fromTimeout bool) []*spectateSession {
	b := s.BattleState().Battle
	if b == nil || !b.active {
		return nil
	}
	b.ackCtrl.stopLocked()
	b.awaitingAck = false
	if b.pendingEnd {
		b.needTurnReopen = false
		return e.finishBattle(s, b.outcome)
	}
	b.needTurnReopen = fromTimeout

	b.round++
	b.followUpHitThisRound = nil
	b.pendingPlayerCmd = nil
	b.pendingPetCmd = nil
	b.turnOpenedAt = time.Now()
	s.Player().State = player.StateWaitingCommand
	startEffects := collectStartOfRoundManaRegenEffects(
		b.playerUnitID,
		s.Player().HP,
		&s.Player().MP,
		s.Player().TotalStats.MaxMP,
		b.playerBuffs,
		player.CollectPlayerEquipEffects(s.Player()),
	)
	if b.pet != nil && b.pet.HP > 0 {
		startEffects = append(startEffects, collectStartOfRoundManaRegenEffects(
			b.pet.ID,
			b.pet.HP,
			&b.pet.MP,
			b.pet.MaxMP,
			b.pet.Buffs,
			battleEquipEffects{},
		)...)
	}
	if len(startEffects) > 0 {
		immPkt := newBattleImmediateEffectsPacket(startEffects...)
		_ = s.SendPacket(immPkt)
		b.deliverToSpectators(immPkt)
	}
	for _, availPkt := range buildBattleSkillAvailabilityPackets(&b.skillAvail, battleSkillAvailContext{
		Player:          s.Player(),
		HP:              s.Player().HP,
		MaxHP:           effectiveBattleMaxHP(s.Player().TotalStats.MaxHP, b.playerBuffs),
		MP:              s.Player().MP,
		SP:              s.Player().SP,
		Cooldowns:       b.cooldowns,
		FabaoUsedCounts: b.fabaoCastCounts,
		OwnPet:          b.pet,
	}) {
		_ = s.SendPacket(availPkt)
	}
	if b.autoBattle && b.restoreClientAuto {
		_ = s.SendPacket(newBattleEnterTurnPacketWithCountdown(b.playerUnitID, b.round, 1))
	} else {
		_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
	}
	b.deliverEnterTurnToSpectators(b.round)
	if b.autoBattle {
		e.scheduleAutoBattleTurnLocked(s, b.round)
	} else {
		e.scheduleManualTurnTimeoutLocked(s, b.round)
	}
	return nil
}

// getConfiguredAutoBattleSkill 获取面板勾选的自动主动技能
func getConfiguredAutoBattleSkill(s Session) (*player.LearnedSkill, *config.SkillLogic) {
	if s.Player() == nil || s.Player().Skills.Skills == nil {
		return nil, nil
	}
	for _, sk := range s.Player().Skills.Skills {
		if sk != nil && sk.AutoCast && !skill.IsToggleable(sk.Name) {
			logic := config.GetSkillLogic(sk.Name)
			if logic == nil && sk.SkillID > 0 {
				logic = config.GetSkillLogicByID(sk.SkillID)
			}
			if logic != nil && logic.IsPassive {
				continue
			}
			return sk, logic
		}
	}
	return nil, nil
}

// recordAutoClientSelection 记录客户端自动战斗选中的招式
func (e *Env) recordAutoClientSelection(s Session, cmd BattleCommand) {
	if s.BattleState().Battle == nil {
		return
	}
	s.BattleState().Battle.autoSkillState.recordClientSelection(cmd)
}

// applyConfiguredAutoSkillToCommand 将面板勾选的自动招式应用到当前战斗指令
func (e *Env) applyConfiguredAutoSkillToCommand(s Session, cmd *BattleCommand) {
	if cmd == nil || s.BattleState().Battle == nil {
		return
	}
	var enemyID int32
	if enemy := s.BattleState().Battle.firstLivingEnemy(); enemy != nil {
		enemyID = enemy.ID
	}
	s.BattleState().Battle.autoSkillState.applyConfiguredSkill(s, cmd, s.BattleState().Battle.playerUnitID, enemyID)
}

// onBattleAutoSkillUpdated 战中响应自动招式或常驻开关技能变更
func (e *Env) onBattleAutoSkillUpdated(s Session, clientID int32, enabled bool) {
	if s.BattleState().Battle == nil || !s.BattleState().Battle.active {
		return
	}
	b := s.BattleState().Battle

	if logic := config.GetSkillLogicByID(clientID); logic != nil && skill.IsToggleable(logic.Name) {
		if enabled {
			if b.spar != nil {
				lvl, _ := e.LookupLearnedSkillLevel(s, logic.Name, logic.ClientID)
				if lvl <= 0 {
					lvl = 1
				}
				b.spar.ApplyToggleSkill(s, logic.Name, logic, lvl)
			} else if b.team != nil {
				lvl, _ := e.LookupLearnedSkillLevel(s, logic.Name, logic.ClientID)
				if lvl <= 0 {
					lvl = 1
				}
				b.team.ApplyToggleSkill(s, logic.Name, logic, lvl)
			} else {
				e.applyStartOfBattleToggleSkill(s)
			}
		} else {
			if b.spar != nil {
				b.spar.ClearToggleSkill(s)
			} else if b.team != nil {
				b.team.ClearToggleSkill(s)
			} else {
				e.applyStartOfBattleToggleSkill(s)
			}
		}
		return
	}

	if b.team != nil {
		b.team.UpdateAutoSkillPreference(s, enabled)
		return
	}

	b.autoSkillState.autoSkillCleared = !enabled
	b.autoSkillState.preferPanelAutoSkill = true
	if b.autoPlayerCmd != nil {
		e.applyConfiguredAutoSkillToCommand(s, b.autoPlayerCmd)
	}
	if b.pendingPlayerCmd != nil && !b.pendingPlayerCmd.Manual && !b.pendingPlayerCmd.Legacy {
		e.applyConfiguredAutoSkillToCommand(s, b.pendingPlayerCmd)
	}
}

func (e *Env) finishBattle(s Session, outcome int8) []*spectateSession {
	if s.BattleState().Battle == nil {
		return nil
	}
	b := s.BattleState().Battle
	b.stopAutoTurnTimer()
	b.stopManualTurnTimer()
	playerUnitID := b.playerUnitID
	enemyName := b.enemyName
	npcDef := b.npcDef
	towerHook := b.towerHook
	b.towerHook = nil
	b.active = false
	b.pendingEnd = false
	b.awaitingAck = false
	b.needTurnReopen = false
	b.roundActionCount = 0
	b.pendingPlayerCmd = nil
	b.pendingPetCmd = nil
	b.autoPlayerCmd = nil
	b.autoPetCmd = nil
	b.autoBattle = false
	b.stopAutoTurnTimer()
	b.ackCtrl.stopLocked()
	petUnit := b.pet
	b.pet = nil
	drainedSpectators := b.drainSpectators()
	s.BattleState().Battle = nil
	if s.Player() != nil {
		s.Player().State = player.StateNone
		if s.Player().HP <= 0 {
			s.Player().HP = 1
		}
		if s.Player().MP < 0 {
			s.Player().MP = 0
		}
		s.Player().RecalculateStats()
		if petUnit != nil {
			s.Player().RestoreActivePetVitalsAfterBattle(petUnit.HP, petUnit.MP, false)
		}
	}
	s.SetSuppressNextBattleMapReload(true)

	var rewardRes pveVictoryRewardResult
	if outcome == BattleOutcomeVictory && s.Player() != nil {
		rewardRes = applyPvEVictoryRewards(s.Player(), npcDef, towerHook, 0, false, true)
		e.sendPvEVictoryRewardBanner(s, rewardRes)
	}

	_ = s.SendPacket(newBattleFinishPacket(playerUnitID))
	var petModelID int32
	if petUnit != nil {
		petModelID = petUnit.ModelID
	}
	for _, resetPkt := range buildBattleSkillAvailabilityResetPackets(&b.skillAvail, s.Player(), petModelID) {
		_ = s.SendPacket(resetPkt)
	}
	e.broadcastCombatFlag(playerUnitID, false)

	if outcome == BattleOutcomeVictory {
		e.sendPvEVictoryDropSyncs(s, rewardRes)
	}
	var autoRestore player.PostBattleAutoRestoreResult
	if s.Player() != nil {
		autoRestore = s.Player().ApplyPostBattleAutoRestore()
	}
	e.sendPvEBattleOutcomeNotices(s, outcome, enemyName, npcDef)
	s.SendPostBattleAutoRestoreNotice(autoRestore)

	s.SyncVitals()
	if petUnit != nil {
		s.SyncActivePetVitals()
	}
	_ = s.SavePlayer()
	if towerHook != nil {
		go e.notifyTowerBattleFinished(towerHook, outcome, s)
	}
	return drainedSpectators
}

// LookupLearnedSkillLevel 查询已学技能等级
func (e *Env) LookupLearnedSkillLevel(s Session, skillName string, skillID int32) (int16, bool) {
	if s.Player() == nil || s.Player().Skills.Skills == nil {
		return 1, false
	}
	if skillID > 0 {
		if sk, ok := s.Player().Skills.Skills[skillID]; ok && sk != nil && sk.Level > 0 {
			return sk.Level, true
		}
	}
	for _, sk := range s.Player().Skills.Skills {
		if sk != nil && sk.Name == skillName && sk.Level > 0 {
			return sk.Level, true
		}
	}
	return 1, false
}
