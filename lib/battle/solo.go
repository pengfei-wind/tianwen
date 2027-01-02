package battle

import (
	"fmt"
	"log"
	"math"
	"sync"
	"time"

	"tw_wind/config"
	"tw_wind/lib/fuben"
	"tw_wind/lib/npc"
	"tw_wind/lib/pet"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
)

// BattleSession 单场回合制战斗状态
type BattleSession struct {
	active               bool
	round                int32
	nextEffectKey        int16
	followUpHitThisRound map[int32]bool
	roundActedUnits      map[int32]bool
	npcDef               *npc.Definition
	playerUnitID         int32
	playerPosition       int16
	enemyUnitID          int32
	enemyNPCID           int32
	enemyName            string
	enemyTitle           string
	enemyLevel           int16
	enemySect            int16
	enemyModelID         int32
	enemyHP              int32
	enemyMaxHP           int32
	enemyMP              int32
	enemyMaxMP           int32
	enemies              []BattleEnemyCombatant
	playerBuffs          []ActiveBuff
	pet                  *battlePetCombatant
	pendingPlayerCmd     *BattleCommand
	pendingPetCmd        *BattleCommand
	playerGuardPet       bool
	playerDefending      bool
	godBlessUsed         bool
	manualTurnCtrl       battleAckController
	ackCtrl              battleAckController
	turnOpenedAt         time.Time
	awaitingAck          bool
	roundActionCount     int
	roundSync            battleRoundSyncTracker
	pendingEnd           bool
	outcome              int8
	fighterAutoState
	autoSkillState  battleAutoSkillState
	cooldowns       map[int32]*skillCooldownState
	skillAvail      battleSkillAvailState
	fabaoCastCounts map[int32]int32
	fabaoEffect     fabaoEffectState
	isSpar          bool
	sparPeerSession Session
	spar            *SparBattle
	team            *TeamBattle
	towerHook       *fuben.BattleHook
	specMu          sync.Mutex
	spectators      []*spectateSession
	specClosed      bool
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

func (e *Env) buildSoloCombatantPacketsLocked(s Session) []*protocol.Packet {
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
	for _, pkt := range e.buildSoloCombatantPacketsLocked(s) {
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

	enemyModelID := trialPlayerModelID
	if npcDef.ModelID >= 410000 && npcDef.ModelID < 420000 {
		enemyModelID = 300000 + ((npcDef.ModelID%100000)/100)*100 + 5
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
			ModelID:  enemyModelID,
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
		if shadowEffs := applyStartOfBattleShadowHeart(b.playerUnitID, s.Player().HP, s.Player(), &b.playerBuffs); len(shadowEffs) > 0 {
			immPkt := newBattleImmediateEffectsPacket(shadowEffs...)
			_ = s.SendPacket(immPkt)
			b.deliverToSpectators(immPkt)
		}
		for _, availPkt := range buildBattleSkillAvailabilityPackets(&b.skillAvail, battleSkillAvailContext{
			Player:          s.Player(),
			HP:              s.Player().HP,
			MaxHP:           effectiveBattleMaxHP(s.Player().TotalStats.MaxHP, b.playerBuffs),
			MP:              s.Player().MP,
			SP:              s.Player().SP,
			MaxSP:           resolvePlayerMaxSP(s.Player()),
			Cooldowns:       b.cooldowns,
			FabaoUsedCounts: b.fabaoCastCounts,
			OwnPet:          b.pet,
			Buffs:           b.playerBuffs,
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
		if resolvedTarget == 300 || resolvedTarget == 70001 || resolvedTarget == npc.TrialSkeletonNPCID {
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

	if len(pkt.Elements) == 8 {
		vals := make([]int32, 8)
		for i := range pkt.Elements {
			v, ok := pkt.GetInteger(i)
			if !ok {
				return BattleCommand{}, false
			}
			vals[i] = int32(v)
		}
		if vals[0] == battleCmdSummonPet || vals[0] == battleCmdRecallPet {
			return BattleCommand{
				Action:        vals[0],
				Side:          int8(vals[1]),
				ActorID:       vals[2],
				ActorPosition: vals[3],
				TargetID:      vals[4],
				Confirmed:     1,
				Manual:        true,
			}, true
		}
		return BattleCommand{}, false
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
	logic := config.GetSkillLogic("万剑归宗")
	lvl, _ := e.LookupLearnedSkillLevel(s, "万剑归宗", 111082)
	if lvl <= 0 {
		lvl = 1
	}
	return logic, "万剑归宗", lvl
}

func (e *Env) markSoloAutoRestoreOnDeathLocked(s Session) {
	if s == nil || s.BattleState().Battle == nil {
		return
	}
	s.BattleState().Battle.markAutoRestoreOnDeath()
}

func (e *Env) applySoloPlayerDamageLocked(s Session, dmg int32, equipEffects battleEquipEffects, applyLowHP bool) []BattleEffect {
	if s == nil || s.BattleState().Battle == nil || s.Player() == nil {
		return nil
	}
	p := s.Player()
	b := s.BattleState().Battle
	effects, diedNow := applyCombatantPlayerDamage(dmg, playerDamageOptions{
		TargetID:     b.playerUnitID,
		HP:           &p.HP,
		MaxHP:        p.TotalStats.MaxHP,
		SP:           &p.SP,
		MaxSP:        resolvePlayerMaxSP(p),
		EquipEffects: equipEffects,
		GodBlessUsed: &b.godBlessUsed,
		ApplyLowHP:   applyLowHP,
		GrantHitSP:   true,
	}, &b.playerBuffs)
	if diedNow {
		b.markAutoRestoreOnDeath()
	}
	return effects
}
