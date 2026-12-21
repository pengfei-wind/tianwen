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
	"tw_wind/lib/pet"
	"tw_wind/lib/protocol"
	"tw_wind/lib/skill"
)

// BattleSession 单场回合制战斗状态
type BattleSession struct {
	active           bool
	round            int32
	nextEffectKey    int16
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
	pendingEnd       bool
	outcome          int8
	autoBattle       bool
	autoSkillState   battleAutoSkillState
	cooldowns        map[int32]*skillCooldownState
	isSpar           bool
	sparPeerSession  *GameSession
	spar             *SparBattle
	team             *TeamBattle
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
func (s *GameSession) soloSideAllDead() bool {
	if s == nil || s.player == nil {
		return true
	}
	if s.player.HP > 0 {
		return false
	}
	if s.battle != nil && s.battle.pet != nil && s.battle.pet.HP > 0 {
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
func (s *GameSession) syncConsumedBagItem(item *Item, remaining, gridSlot int16) {
	if s == nil || item == nil {
		return
	}
	if remaining == 0 {
		s.sendInventoryRemovePacket(item.InstanceID)
		return
	}
	s.sendItemSyncPacket(item, 0, gridSlot)
}

func (s *GameSession) buildSoloBattleCombatantPacketsLocked() []*protocol.Packet {
	if s.battle == nil || s.player == nil {
		return nil
	}
	b := s.battle
	p := s.player

	playerModel := p.SpriteID
	if playerModel <= 0 {
		playerModel = trialPlayerModelID
	}
	weaponClass, _, _ := resolvePlayerWeaponAppearance(p)
	battleModel := resolveBattleSpriteID(playerModel, weaponClass, p.SectCode)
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
		ResolvePlayerAvatarID(p.SpriteID, p.RaceCode, p.Gender),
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

func (s *GameSession) sendBattleCombatants() {
	for _, pkt := range s.buildSoloBattleCombatantPacketsLocked() {
		_ = s.SendPacket(pkt)
	}
}

func (s *GameSession) sendBattleActionWithEffects(
	attackerID int32,
	actionType int32,
	attackerEffect int32,
	targetID int32,
	targetEffect int32,
	actionName string,
	effects ...BattleEffect,
) {
	if s.battle == nil {
		return
	}
	effectKey := s.battle.takeEffectKey()
	if len(effects) > 0 {
		effPkt := newBattleEffectsPacket(effectKey, effects...)
		_ = s.SendPacket(effPkt)
		s.battle.deliverToSpectators(effPkt)
	}
	actionType, actionName = normalizeBattleActionMeta(actionType, targetEffect, actionName)
	pkt := newBattleActionPacket(
		s.battle.round,
		attackerID,
		targetID,
		actionType,
		attackerEffect,
		targetEffect,
		effectKey,
		actionName,
	)
	_ = s.SendPacket(pkt)
	s.battle.deliverToSpectators(pkt)
}

// sendBattleGuardIntercept 在敌方攻击出手瞬间下发护卫者奔至目标身前格挡的同步动作
func (s *GameSession) sendBattleGuardIntercept(guardID, targetID int32) {
	if s.battle == nil || guardID <= 0 || targetID <= 0 {
		return
	}
	s.sendBattleActionWithEffects(
		guardID,
		battleActionClientInstant,
		2,
		targetID,
		0,
		"护卫",
		guardBlockBattleEffects(guardID, targetID)...,
	)
}

func (s *GameSession) applyStartOfBattleToggleSkill() {
	if s.battle == nil || s.player == nil {
		return
	}
	toggleName := s.resolveToggleSkillNameLocked()
	if toggleName == "" {
		clearEffects := applyOrClearToggleBuffInSlice(s.battle.playerUnitID, s.battle.playerUnitID, &s.battle.playerBuffs, nil)
		if s.battle.pet != nil {
			clearEffects = append(clearEffects, applyOrClearToggleBuffInSlice(s.battle.pet.ID, s.battle.playerUnitID, &s.battle.pet.Buffs, nil)...)
		}
		if len(clearEffects) > 0 {
			immPkt := newBattleImmediateEffectsPacket(clearEffects...)
			_ = s.SendPacket(immPkt)
			s.battle.deliverToSpectators(immPkt)
		}
		return
	}

	logic := config.GetSkillLogic(toggleName)
	if logic == nil || logic.Buff == nil {
		return
	}

	lvl, _ := s.LookupLearnedSkillLevel(toggleName, logic.ClientID)
	if lvl <= 0 {
		lvl = 1
	}

	ab := buildActiveBuffFromSkill(logic, toggleName, lvl)
	introEffects := applyOrClearToggleBuffInSlice(s.battle.playerUnitID, s.battle.playerUnitID, &s.battle.playerBuffs, &ab)
	if s.battle.pet != nil {
		if isTeamWideToggleLogic(logic) && s.battle.pet.HP > 0 {
			introEffects = append(introEffects, applyOrClearToggleBuffInSlice(s.battle.pet.ID, s.battle.playerUnitID, &s.battle.pet.Buffs, &ab)...)
		} else {
			introEffects = append(introEffects, applyOrClearToggleBuffInSlice(s.battle.pet.ID, s.battle.playerUnitID, &s.battle.pet.Buffs, nil)...)
		}
	}
	introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(
		s.battle.playerUnitID,
		s.player.HP,
		&s.player.MP,
		s.player.TotalStats.MaxMP,
		s.battle.playerBuffs,
		collectPlayerEquipEffects(s.player),
	)...)
	if s.battle.pet != nil && s.battle.pet.HP > 0 {
		introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(
			s.battle.pet.ID,
			s.battle.pet.HP,
			&s.battle.pet.MP,
			s.battle.pet.MaxMP,
			s.battle.pet.Buffs,
			battleEquipEffects{},
		)...)
	}

	immPkt := newBattleImmediateEffectsPacket(introEffects...)
	_ = s.SendPacket(immPkt)
	s.battle.deliverToSpectators(immPkt)
	s.SendSystemNotice(fmt.Sprintf("系统：【%s】已在进入战斗时启动，永久增益已生效！", toggleName))
}

// resolveTrialEnemyLevel 计算试炼怪等级：单人取角色等级，组队取参战成员平均等级（调用方不应持有 s.mu）
func (s *GameSession) resolveTrialEnemyLevel() int16 {
	if s == nil {
		return 1
	}
	s.mu.Lock()
	if s.closed.Load() || s.player == nil {
		s.mu.Unlock()
		return 1
	}
	leaderLevel := int16(s.player.Level)
	leaderCharID := s.player.CharID
	leaderMapID := s.player.MapID
	if s.scene != nil && s.scene.MapID > 0 {
		leaderMapID = s.scene.MapID
	}
	s.mu.Unlock()

	if leaderLevel < 1 {
		leaderLevel = 1
	}
	if GlobalTeamHub.Leader(leaderCharID) != leaderCharID {
		return leaderLevel
	}
	followers := GlobalTeamHub.Followers(leaderCharID)
	if len(followers) == 0 {
		return leaderLevel
	}

	candidates := make([]*GameSession, 0, len(followers))
	for _, memberID := range followers {
		member, ok := GlobalSceneHub.GetSession(memberID)
		if !ok || member == nil || member == s || member.isClosed() {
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
		if count >= maxTeamMembers {
			break
		}
		if member.closed.Load() || member.stage != StageInWorld || member.player == nil ||
			(member.battle != nil && member.battle.active) {
			continue
		}
		memberMapID := member.player.MapID
		if member.scene != nil && member.scene.MapID > 0 {
			memberMapID = member.scene.MapID
		}
		if memberMapID == leaderMapID {
			lvl := member.player.Level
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
func (s *GameSession) StartTrialBattle(npcDef *npc.Definition) bool {
	if s == nil || npcDef == nil {
		return false
	}
	s.mu.Lock()
	if s.closed.Load() || s.player == nil {
		s.mu.Unlock()
		return false
	}
	if s.battle != nil && s.battle.active {
		s.mu.Unlock()
		return true
	}
	charID := s.player.CharID
	s.mu.Unlock()

	if GlobalTeamHub.IsFollowingMember(charID) {
		s.SendNotice("组队状态下只有队长才能打怪。")
		return false
	}

	enemyName := npcDef.Name
	if enemyName == "" {
		enemyName = "试炼剑客"
	}
	enemyLevel := s.resolveTrialEnemyLevel()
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

	return s.StartBattleWithEnemies(npcDef, enemies)
}

// StartBattleWithEnemies 使用指定敌方阵容开战（调用方不应持有 s.mu）
func (s *GameSession) StartBattleWithEnemies(npcDef *npc.Definition, enemies []BattleEnemyCombatant) bool {
	if s == nil || len(enemies) == 0 {
		return false
	}
	s.mu.Lock()
	if s.closed.Load() || s.player == nil || s.spectating != nil || (s.battle != nil && s.battle.active) {
		s.mu.Unlock()
		return false
	}
	charID := s.player.CharID
	s.mu.Unlock()

	if GlobalTeamHub.IsFollowingMember(charID) {
		s.SendNotice("组队状态下只有队长才能打怪。")
		return false
	}

	if GlobalTeamHub.Leader(charID) == charID {
		if followers := GlobalTeamHub.Followers(charID); len(followers) > 0 {
			if s.startTeamBattleWithEnemies(npcDef, enemies, followers) {
				return true
			}
		}
	}

	config.CheckAndReloadIfModified()

	s.mu.Lock()
	if s.closed.Load() || s.player == nil || s.spectating != nil || (s.battle != nil && s.battle.active) {
		s.mu.Unlock()
		return false
	}

	s.ensureCharacterSkills()
	s.sendCharacterSkillList()

	p := s.player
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
	s.battle = &BattleSession{
		active:         true,
		round:          1,
		nextEffectKey:  1,
		npcDef:         npcDef,
		playerUnitID:   p.CharID,
		playerPosition: playerPos,
		pet:            petUnit,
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
		enemies:       enemies,
		cooldowns:     make(map[int32]*skillCooldownState),
		turnOpenedAt:  time.Now(),
	}
	s.player.State = StateWaitingCommand
	s.suppressNextBattleMapReload = false
	playerName := p.Name
	playerCharID := p.CharID

	_ = s.SendPacket(newBattleResetPacket(playerCharID))
	s.sendBattleCombatants()
	s.applyStartOfBattleToggleSkill()
	_ = s.SendPacket(newBattleEnterTurnPacket(playerCharID, s.battle.round))
	s.scheduleManualTurnTimeoutLocked(s.battle.round)
	s.mu.Unlock()

	broadcastPlayerCombatFlag(playerCharID, true)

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

func (s *GameSession) resolveBattleSkill(cmd BattleCommand) (*config.SkillLogic, string, int16) {
	if logic := config.GetSkillLogicByID(cmd.SkillID); logic != nil {
		lvl, _ := s.LookupLearnedSkillLevel(logic.Name, cmd.SkillID)
		if lvl <= 0 {
			lvl = 1
		}
		return logic, logic.Name, lvl
	}
	if s.player != nil && s.player.Skills.Skills != nil {
		if sk, ok := s.player.Skills.Skills[cmd.SkillID]; ok && sk != nil {
			logic := config.GetSkillLogic(sk.Name)
			lvl := sk.Level
			if lvl <= 0 {
				lvl = 1
			}
			return logic, sk.Name, lvl
		}
	}
	logic := config.GetSkillLogic("御剑诀")
	lvl, _ := s.LookupLearnedSkillLevel("御剑诀", 111081)
	if lvl <= 0 {
		lvl = 1
	}
	return logic, "御剑诀", lvl
}

func (s *GameSession) cancelSoloAutoBattleOnDeathLocked() {
	if s == nil || s.battle == nil {
		return
	}
	b := s.battle
	b.stopAutoTurnTimer()
	wasAuto := b.autoBattle
	b.autoBattle = false
	b.autoPlayerCmd = nil
	b.autoPetCmd = nil
	if wasAuto && !s.closed.Load() {
		_ = s.SendPacket(newBattleCancelAutoPacket(b.playerUnitID))
	}
}

func (s *GameSession) applySoloPlayerDamageLocked(dmg int32, equipEffects battleEquipEffects, applyLowHP bool) []BattleEffect {
	if s == nil || s.battle == nil || s.player == nil {
		return nil
	}
	p := s.player
	b := s.battle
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
		s.cancelSoloAutoBattleOnDeathLocked()
	}
	return effects
}

func (s *GameSession) handleSoloFleeFailureLocked(cmd BattleCommand) {
	if s == nil || s.battle == nil || s.player == nil {
		return
	}
	b := s.battle
	b.autoBattle = false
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
	s.completeBattleRound(fleeCmd, b.pendingPetCmd)
}

func (s *GameSession) executePlayerBattleCommand(cmd BattleCommand) (bool, int8) {
	p := s.player
	b := s.battle

	if isFrozenBuffs(b.playerBuffs) {
		s.sendBattleActionWithEffects(
			b.playerUnitID,
			battleActionClientInstant,
			0,
			0,
			0,
			"冰冻",
			actionMarkerBattleEffect(b.playerUnitID),
		)
		return false, BattleOutcomeContinue
	}

	switch cmd.Action {
	case battleActionDefend:
		b.playerDefending = true
		p.SP = clampInt16(int32(p.SP)+int32(defaultBattleDefendSPGain), 0, int32(resolvePlayerMaxSP(p)))
		s.sendBattleActionWithEffects(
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
		s.sendBattleActionWithEffects(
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
			item      *Item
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
		s.syncConsumedBagItem(item, remaining, gridSlot)
		healAmount, manaAmount := resolveBattleConsumableEffects(item)
		isRevive := isReviveConsumable(item)
		casterHealRate := collectPlayerEquipEffects(p).healBonusRate()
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
		s.sendBattleActionWithEffects(
			b.playerUnitID,
			actType,
			0,
			targetID,
			targetEff,
			item.Name,
			effects...,
		)
		return false, BattleOutcomeContinue

	case battleActionSkill:
		logic, skillName, skillLevel := s.resolveBattleSkill(cmd)
		costMP := defaultBattleSkillMPCost
		consumeAllSP := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.ConsumeAllSP
		if consumeAllSP || (logic != nil && !logic.ShouldFallbackToNormalAttack() && skill.IsToggleable(skillName) && logic.CostMP == 0) {
			costMP = 0
		} else if logic != nil && logic.CostMP > 0 {
			costMP = logic.CostMP
		}
		var cooldownRemaining int32
		if logic != nil && !logic.ShouldFallbackToNormalAttack() {
			cooldownRemaining = getSkillCooldownRemaining(b.cooldowns, logic.ClientID)
		}
		insufficientSP := consumeAllSP && p.SP <= 0
		if cooldownRemaining == 0 && insufficientSP {
			s.SendSystemNotice(fmt.Sprintf("怒气不足，无法施放%s，改用普通攻击。", skillName))
		}
		missingOwnPet := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.TargetOwnPet && (b.pet == nil || b.pet.HP <= 0)
		missingEnemyPet := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.TargetEnemyPet
		if cooldownRemaining == 0 && !insufficientSP && missingOwnPet {
			s.SendSystemNotice("当前没有存活的出战宠物，改用普通攻击。")
		} else if cooldownRemaining == 0 && !insufficientSP && missingEnemyPet {
			s.SendSystemNotice(fmt.Sprintf("%s仅对敌方宠物生效，改用普通攻击。", skillName))
		}
		if cooldownRemaining == 0 && !insufficientSP && !missingOwnPet && !missingEnemyPet && p.MP >= costMP && logic != nil && !logic.ShouldFallbackToNormalAttack() {
			var spentSP int32
			if consumeAllSP {
				spentSP = int32(p.SP)
				p.SP = 0
			} else {
				p.MP -= costMP
				p.SP = clampInt16(int32(p.SP)+int32(defaultBattleSkillSPGain), 0, int32(resolvePlayerMaxSP(p)))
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
					if b.pet != nil && cmd.TargetID == b.pet.ID {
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
					if logic.Scope == config.SkillScopeAlly && (logic.SelectLowestHPPercent || logic.TargetMode == config.SkillTargetAll) && b.pet != nil && b.pet.HP > 0 {
						candidates = append(candidates, buildPetConfigBattleStats(b.pet, isMagical))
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
					candidates = append(candidates, buildEnemyConfigBattleStats(e, isMagical))
				}
			}

			if len(logic.HitRates) > 1 && logic.Scope == config.SkillScopeEnemy {
				enemy := b.findEnemy(primaryTargetID)
				if enemy == nil {
					return false, BattleOutcomeContinue
				}
				hitsExecuted := 0
				for hitIdx := range logic.HitRates {
					if enemy.HP <= 0 {
						break
					}
					hitsExecuted++
					targetStats := buildEnemyConfigBattleStats(*enemy, isMagical)
					hit, stepTargetEffect := calcMultiHitStepDamage(logic, hitIdx, caster, targetStats, int32(skillLevel))
					var stepEffects []BattleEffect
					if hit.IsDodged {
						stepEffects = append(stepEffects, textBattleEffect(enemy.ID, "闪避"))
					} else {
						stepEffects = append(stepEffects, applyBattleDamageToHP(enemy.ID, &enemy.HP, hit.Amount))
					}
					if hitIdx == 0 {
						if mpEffect, ok := resourceBattleEffect(b.playerUnitID, "MP", costMP); ok {
							stepEffects = append(stepEffects, mpEffect)
						}
						applySkillCooldown(&b.cooldowns, logic)
					}
					if hitIdx == len(logic.HitRates)-1 && hitsExecuted == len(logic.HitRates) {
						if fatigueEff, ok := applyShuanglongFatigueIfNeeded(&b.playerBuffs, b.playerUnitID, logic, int32(skillLevel)); ok {
							stepEffects = append(stepEffects, fatigueEff)
						}
					}
					b.syncPrimaryEnemy()
					s.sendBattleActionWithEffects(
						b.playerUnitID,
						battleActionSkill,
						logic.ClientAttackerEffect(),
						enemy.ID,
						stepTargetEffect,
						skillName,
						stepEffects...,
					)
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
					if logic.IsRevive {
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
							effects = append(effects, applyBattleDamageToHP(hit.TargetID, &b.enemies[i].HP, hit.Amount))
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
				for _, hit := range plan.Hits {
					if b.pet != nil && hit.TargetID == b.pet.ID {
						effects = append(effects, dispelTargetBattleEffect(b.pet.ID))
						effects = append(effects, dispelNegativeBuffsFromTarget(b.pet.ID, &b.pet.HP, b.pet.MaxHP, &b.pet.Buffs)...)
					} else {
						effects = append(effects, dispelTargetBattleEffect(b.playerUnitID))
						effects = append(effects, dispelNegativeBuffsFromTarget(b.playerUnitID, &p.HP, p.TotalStats.MaxHP, &b.playerBuffs)...)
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
				} else if isToggleBattleSkill(logic, skillName) {
					ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
					ab.IsToggleBuff = true
					ab.SourceUnitID = b.playerUnitID
					ab.SkillID = logic.ClientID
					effects = append(effects, applyActiveToggleBuffInSlice(b.playerUnitID, b.playerUnitID, &b.playerBuffs, &ab)...)
					if b.pet != nil {
						if isTeamWideToggleLogic(logic) && b.pet.HP > 0 {
							effects = append(effects, applyActiveToggleBuffInSlice(b.pet.ID, b.playerUnitID, &b.pet.Buffs, &ab)...)
						} else {
							effects = append(effects, applyOrClearToggleBuffInSlice(b.pet.ID, b.playerUnitID, &b.pet.Buffs, nil)...)
						}
					}
					s.syncActiveToggleSkillLocked(skillName)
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

					if logic.Buff.TargetSelf || logic.Scope == config.SkillScopeSelf {
						b.addOrRefreshBuff(true, b.playerUnitID, ab)
						effects = append(effects, buffBattleEffect(b.playerUnitID, ab, ab.DisplayText))
					} else if logic.Scope == config.SkillScopeAlly {
						for _, hit := range plan.Hits {
							b.addOrRefreshBuff(true, hit.TargetID, ab)
							effects = append(effects, buffBattleEffect(hit.TargetID, ab, ab.DisplayText))
						}
					} else {
						for _, hit := range plan.Hits {
							b.addOrRefreshBuff(false, hit.TargetID, ab)
							effects = append(effects, buffBattleEffect(hit.TargetID, ab, ab.DisplayText))
						}
					}
				}
			}

			if spEffect, ok := resourceBattleEffect(b.playerUnitID, "SP", spentSP); ok {
				effects = append(effects, spEffect)
			}
			if mpEffect, ok := resourceBattleEffect(b.playerUnitID, "MP", costMP); ok {
				effects = append(effects, mpEffect)
			}
			applySkillCooldown(&b.cooldowns, logic)

			actionTarget := primaryTargetID
			if len(plan.Hits) > 0 {
				actionTarget = plan.Hits[0].TargetID
			}
			b.syncPrimaryEnemy()
			actType := battleActionSkill
			if hasReviveBattleEffect(effects) {
				actType = battleActionClientInstant
			}
			s.sendBattleActionWithEffects(
				b.playerUnitID,
				actType,
				plan.AttackerEffect,
				actionTarget,
				plan.TargetEffect,
				skillName,
				effects...,
			)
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
		hit := config.ResolveDamageHit(buffed, enemyStats, config.NormalAttackSpecFor(isMagical))
		var dmgEff BattleEffect
		if hit.IsDodged {
			dmgEff = textBattleEffect(enemy.ID, "闪避")
		} else {
			dmgEff = applyBattleDamageToHP(enemy.ID, &enemy.HP, hit.Amount)
		}
		b.syncPrimaryEnemy()
		weaponClass, _, _ := resolvePlayerWeaponAppearance(p)
		actType, attEff, tgtEff := resolveNormalAttackVisuals(p.SectCode, weaponClass)
		s.sendBattleActionWithEffects(
			b.playerUnitID,
			actType,
			attEff,
			enemy.ID,
			tgtEff,
			trialNormalAttackName,
			dmgEff,
		)
		if b.allEnemiesDead() {
			return false, BattleOutcomeVictory
		}
		return false, BattleOutcomeContinue
	}
}

// executePetBattleCommand 执行单人战斗中出战宠物的回合指令
func (s *GameSession) executePetBattleCommand(petCmd *BattleCommand) int8 {
	b := s.battle
	p := s.player
	if b == nil || p == nil || b.pet == nil || b.pet.HP <= 0 {
		return BattleOutcomeContinue
	}
	pet := b.pet
	if isFrozenBuffs(pet.Buffs) {
		s.sendBattleActionWithEffects(
			pet.ID,
			battleActionClientInstant,
			0,
			0,
			0,
			"冰冻",
			actionMarkerBattleEffect(pet.ID),
		)
		return BattleOutcomeContinue
	}
	if isCharmedActionActive(pet.Buffs) {
		if p.HP <= 0 {
			s.sendBattleActionWithEffects(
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
			dmgEffects = append(dmgEffects, s.applySoloPlayerDamageLocked(dmgAmt, ownerSnap.EquipEffects, false)...)
		}
		s.sendBattleActionWithEffects(
			pet.ID,
			battleActionNormal,
			0,
			b.playerUnitID,
			0,
			trialNormalAttackName,
			dmgEffects...,
		)
		if s.soloSideAllDead() {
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
		s.sendBattleActionWithEffects(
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
			item      *Item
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
		s.syncConsumedBagItem(item, remaining, gridSlot)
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
			targetHealRate := collectPlayerEquipEffects(p).healBonusRate()
			effects = applyConsumableReviveOrRestoreEffects(resolvedTarget, &p.HP, p.TotalStats.MaxHP, &p.MP, p.TotalStats.MaxMP, &b.playerBuffs, healAmount, manaAmount, isRevive, 0, targetHealRate)
			if isRevive && wasDead && p.HP > 0 {
				b.playerDefending = false
				b.playerGuardPet = false
			}
		}
		actType, targetEff := resolveBattleConsumableActionVisual(isRevive, hasReviveBattleEffect(effects))
		s.sendBattleActionWithEffects(
			pet.ID,
			actType,
			0,
			resolvedTarget,
			targetEff,
			item.Name,
			effects...,
		)
		return BattleOutcomeContinue

	case battleActionSkill:
		if logic := config.GetPetSkillLogicByID(skillID); logic != nil {
			rem := getSkillCooldownRemaining(pet.Cooldowns, logic.ClientID)
			if rem > 0 {
				s.SendSystemNotice(fmt.Sprintf("宠物技能【%s】尚在冷却中（剩余 %d 回合），已改为普通攻击。", logic.Name, rem))
				return s.executePetNormalAttack(pet, targetID)
			}
			if pet.MP < logic.CostMP {
				s.SendSystemNotice(fmt.Sprintf("宠物真气不足（需 %d，当前 %d），已改为普通攻击。", logic.CostMP, pet.MP))
				return s.executePetNormalAttack(pet, targetID)
			}

			caster := buildPetConfigBattleStats(pet, true)
			var candidates []config.BattleStats
			primaryTargetID := b.playerUnitID

			if logic.IsRevive {
				candidates = append(candidates, buildConfigBattleStats(capturePlayerCombatantStats(p, b.playerUnitID), b.playerBuffs, true))
				candidates = append(candidates, caster)
				if targetID == pet.ID {
					primaryTargetID = pet.ID
				} else if targetID == b.playerUnitID {
					primaryTargetID = b.playerUnitID
				} else if p.HP <= 0 {
					primaryTargetID = b.playerUnitID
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
					actual := applyBattleHealToHP(&pet.HP, effectiveBattleMaxHP(pet.MaxHP, pet.Buffs), hit.Amount)
					effects = append(effects, healingBattleEffect(pet.ID, actual))
				} else if p.HP > 0 {
					actual := applyBattleHealToHP(&p.HP, effectiveBattleMaxHP(p.TotalStats.MaxHP, b.playerBuffs), hit.Amount)
					effects = append(effects, healingBattleEffect(b.playerUnitID, actual))
				}
			}
			applySkillCooldown(&pet.Cooldowns, logic)
			actionTarget := primaryTargetID
			if len(plan.Hits) > 0 {
				actionTarget = plan.Hits[0].TargetID
			}
			actType := battleActionSkill
			if hasReviveBattleEffect(effects) {
				actType = battleActionClientInstant
			}
			s.sendBattleActionWithEffects(
				pet.ID,
				actType,
				plan.AttackerEffect,
				actionTarget,
				plan.TargetEffect,
				logic.Name,
				effects...,
			)
			return BattleOutcomeContinue
		}
		fallthrough

	default:
		return s.executePetNormalAttack(pet, targetID)
	}
}

func (s *GameSession) executePetNormalAttack(pet *battlePetCombatant, targetID int32) int8 {
	b := s.battle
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
	var dmgEff BattleEffect
	if hit.IsDodged {
		dmgEff = textBattleEffect(enemy.ID, "闪避")
	} else {
		dmgEff = applyBattleDamageToHP(enemy.ID, &enemy.HP, hit.Amount)
	}
	b.syncPrimaryEnemy()
	s.sendBattleActionWithEffects(
		pet.ID,
		battleActionNormal,
		0,
		enemy.ID,
		0,
		trialNormalAttackName,
		dmgEff,
	)
	if b.allEnemiesDead() {
		return BattleOutcomeVictory
	}
	return BattleOutcomeContinue
}

// executeEnemySkillInSoloBattle 执行单人战斗中敌方的单体或群体技能，群体攻击若已波及护卫者则不触发护卫
func (s *GameSession) executeEnemySkillInSoloBattle(enemy *BattleEnemyCombatant, logic *config.SkillLogic, playerDefending bool) int8 {
	b := s.battle
	p := s.player
	if b == nil || p == nil || enemy == nil || logic == nil {
		return BattleOutcomeContinue
	}
	isMagical := logic.Formula.EffectType != config.EffectTypePhysicalDamage
	caster := buildEnemyConfigBattleStats(*enemy, isMagical)

	var candidates []config.BattleStats
	primaryTargetID := b.playerUnitID
	playerEquipEffects := collectPlayerEquipEffects(p)
	if p.HP > 0 {
		playerSnap := capturePlayerCombatantStats(p, b.playerUnitID)
		playerEquipEffects = playerSnap.EquipEffects
		buffedPlayer := buildConfigBattleStats(playerSnap, b.playerBuffs, isMagical)
		applySkillElementResistToTarget(&buffedPlayer, playerSnap, logic.Element)
		candidates = append(candidates, buffedPlayer)
	} else if b.pet != nil && b.pet.HP > 0 {
		primaryTargetID = b.pet.ID
	}
	if b.pet != nil && b.pet.HP > 0 {
		buffedPet := buildPetConfigBattleStats(b.pet, isMagical)
		applySkillElementResistToTarget(&buffedPet, petCombatantStatsSnap(b.pet), logic.Element)
		candidates = append(candidates, buffedPet)
	}
	if len(candidates) == 0 {
		return BattleOutcomeDefeat
	}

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
			guardedByPlayer := b.playerGuardPet && p.HP > 0 && !isFrozenBuffs(b.playerBuffs) &&
				canGuardApplyToHit(isGroupAttack, hitTargets, b.playerUnitID)
			petDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, b.pet.defending, guardedByPlayer, false)
			if guardedByPlayer {
				guardBlocks = append(guardBlocks, guardBlockPair{guardID: b.playerUnitID, targetID: b.pet.ID})
				effects = append(effects, applyBattleDamageToPet(b.pet.ID, &b.pet.HP, petDmg)...)
				effects = append(effects, s.applySoloPlayerDamageLocked(guardDmg, playerEquipEffects, true)...)
				if isMagicDamage {
					playerTookMagicDamage = true
				}
			} else {
				effects = append(effects, applyBattleDamageToPet(b.pet.ID, &b.pet.HP, petDmg)...)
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
			continue
		}

		guardedByPet := b.pet != nil && b.pet.HP > 0 && b.pet.guardTargetID == b.playerUnitID && !isFrozenBuffs(b.pet.Buffs) && !isCharmedActionActive(b.pet.Buffs) &&
			canGuardApplyToHit(isGroupAttack, hitTargets, b.pet.ID)
		playerDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, playerDefending, guardedByPet, false)
		if guardedByPet {
			guardBlocks = append(guardBlocks, guardBlockPair{guardID: b.pet.ID, targetID: b.playerUnitID})
			effects = append(effects, s.applySoloPlayerDamageLocked(playerDmg, playerEquipEffects, false)...)
			effects = append(effects, applyBattleDamageToPet(b.pet.ID, &b.pet.HP, guardDmg)...)
		} else {
			effects = append(effects, s.applySoloPlayerDamageLocked(playerDmg, playerEquipEffects, false)...)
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
	}

	for _, pair := range guardBlocks {
		s.sendBattleGuardIntercept(pair.guardID, pair.targetID)
	}
	actionTarget := primaryTargetID
	if len(plan.Hits) > 0 && plan.Hits[0].TargetID != 0 {
		actionTarget = plan.Hits[0].TargetID
	}
	s.sendBattleActionWithEffects(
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
			s.sendBattleActionWithEffects(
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
	if s.soloSideAllDead() {
		return BattleOutcomeDefeat
	}
	return BattleOutcomeContinue
}

func (s *GameSession) tickSoloEndOfTurnEffectsLocked() int8 {
	b := s.battle
	p := s.player
	if b == nil || p == nil {
		return BattleOutcomeContinue
	}
	var tickEffects []BattleEffect
	if p.HP > 0 {
		prevHP := p.HP
		tickEffects = append(tickEffects, tickBuffsEndOfRound(&b.playerBuffs, buffTickOptions{
			UnitID:       b.playerUnitID,
			HP:           &p.HP,
			MaxHP:        p.TotalStats.MaxHP,
			MP:           &p.MP,
			MaxMP:        p.TotalStats.MaxMP,
			EquipEffects: collectPlayerEquipEffects(p),
			GodBlessUsed: &b.godBlessUsed,
		})...)
		if prevHP > 0 && p.HP <= 0 {
			s.cancelSoloAutoBattleOnDeathLocked()
		}
		tickSkillCooldownsEndOfRound(b.cooldowns)
	}
	if b.pet != nil && b.pet.HP > 0 {
		if len(b.pet.Buffs) > 0 {
			tickEffects = append(tickEffects, tickBuffsEndOfRound(&b.pet.Buffs, buffTickOptions{
				UnitID: b.pet.ID,
				HP:     &b.pet.HP,
				MaxHP:  b.pet.MaxHP,
				MP:     &b.pet.MP,
				MaxMP:  b.pet.MaxMP,
			})...)
		}
		tickSkillCooldownsEndOfRound(b.pet.Cooldowns)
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
		b.syncPrimaryEnemy()
		s.sendBattleActionWithEffects(
			b.playerUnitID,
			battleActionClientInstant,
			0,
			0,
			0,
			"状态结算",
			tickEffects...,
		)
	}
	if s.soloSideAllDead() {
		return BattleOutcomeDefeat
	}
	if b.allEnemiesDead() {
		return BattleOutcomeVictory
	}
	return BattleOutcomeContinue
}

func (s *GameSession) executeSingleEnemyActionInSoloBattle(enemy *BattleEnemyCombatant, playerDefending bool) int8 {
	b := s.battle
	p := s.player
	if b == nil || p == nil || enemy == nil || enemy.HP <= 0 {
		return BattleOutcomeContinue
	}
	if s.soloSideAllDead() {
		return BattleOutcomeDefeat
	}
	if isFrozenBuffs(enemy.Buffs) {
		return BattleOutcomeContinue
	}

	if enemy.SkillName != "" {
		if enemyLogic := config.GetSkillLogic(enemy.SkillName); enemyLogic != nil &&
			enemyLogic.Scope == config.SkillScopeEnemy && enemyLogic.Formula.EffectType != 0 && len(enemyLogic.HitRates) <= 1 {
			return s.executeEnemySkillInSoloBattle(enemy, enemyLogic, playerDefending)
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
			guardedByPlayer := b.playerGuardPet && p.HP > 0 && !isFrozenBuffs(b.playerBuffs)
			petDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, pet.defending, guardedByPlayer, false)
			if guardedByPlayer {
				s.sendBattleGuardIntercept(b.playerUnitID, pet.ID)
				effects = append(effects, applyBattleDamageToPet(pet.ID, &pet.HP, petDmg)...)
				effects = append(effects, s.applySoloPlayerDamageLocked(guardDmg, collectPlayerEquipEffects(p), true)...)
				actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
			} else {
				effects = append(effects, applyBattleDamageToPet(pet.ID, &pet.HP, petDmg)...)
			}
		}
		s.sendBattleActionWithEffects(
			enemy.ID,
			actType,
			attEff,
			pet.ID,
			0,
			trialNormalAttackName,
			effects...,
		)
		if s.soloSideAllDead() {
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
		guardedByPet := b.pet != nil && b.pet.HP > 0 && b.pet.guardTargetID == b.playerUnitID && !isFrozenBuffs(b.pet.Buffs)
		playerDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, playerDefending, guardedByPet, false)
		if guardedByPet {
			s.sendBattleGuardIntercept(b.pet.ID, b.playerUnitID)
			effects = append(effects, s.applySoloPlayerDamageLocked(playerDmg, playerSnap.EquipEffects, false)...)
			effects = append(effects, applyBattleDamageToPet(b.pet.ID, &b.pet.HP, guardDmg)...)
			actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
		} else {
			effects = append(effects, s.applySoloPlayerDamageLocked(playerDmg, playerSnap.EquipEffects, false)...)
		}
	}

	s.sendBattleActionWithEffects(
		enemy.ID,
		actType,
		attEff,
		b.playerUnitID,
		0,
		trialNormalAttackName,
		effects...,
	)

	if s.soloSideAllDead() {
		return BattleOutcomeDefeat
	}

	if !hit.IsDodged && p.HP > 0 && !isFrozenBuffs(b.playerBuffs) {
		if ok, cRate, atkRate, flatBonus, cName, cLvl, cVis := resolveEffectiveCounterSpec(p, nil, b.playerBuffs); ok && battleRandFloat() < cRate {
			cHit := config.ResolveDamageHit(buffedPlayer, enemyStats, config.CounterAttackSpec(atkRate, flatBonus, int32(cLvl)))
			var cEff BattleEffect
			if cHit.IsDodged {
				cEff = textBattleEffect(enemy.ID, "闪避")
			} else {
				cEff = applyBattleDamageToHP(enemy.ID, &enemy.HP, cHit.Amount)
			}
			b.syncPrimaryEnemy()
			cActType, cAttEff, cTgtEff := resolveCounterAttackVisuals(p, cVis)
			s.sendBattleActionWithEffects(
				b.playerUnitID,
				cActType,
				cAttEff,
				enemy.ID,
				cTgtEff,
				cName,
				cEff,
			)
			if b.allEnemiesDead() {
				return BattleOutcomeVictory
			}
		}
	}
	return BattleOutcomeContinue
}

func (s *GameSession) buildSoloRevivedPlayerAttackCommandLocked() (BattleCommand, bool) {
	b := s.battle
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
		s.applyConfiguredAutoSkillToCommand(&cmd)
	}
	return cmd, true
}

func (s *GameSession) buildSoloRevivedPetAttackCommandLocked() (BattleCommand, bool) {
	b := s.battle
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

func (s *GameSession) completeBattleRound(playerCmd BattleCommand, petCmd *BattleCommand) {
	if s.battle == nil || !s.battle.active {
		return
	}
	b := s.battle
	b.stopAutoTurnTimer()
	b.stopManualTurnTimer()
	s.player.State = StateExecutingAction
	b.pendingPlayerCmd = nil
	b.pendingPetCmd = nil
	b.playerGuardPet = false
	b.playerDefending = false
	if b.pet != nil {
		b.pet.defending = false
		b.pet.guardTargetID = 0
	}

	playerActed := false
	petActed := false
	if s.player.HP > 0 && playerCmd.Action == battleActionGuard && b.pet != nil && b.pet.HP > 0 && !isFrozenBuffs(b.playerBuffs) {
		b.playerGuardPet = true
		playerActed = true
	}
	if petCmd != nil && petCmd.Action == battleActionGuard && b.pet != nil && b.pet.HP > 0 && !isFrozenBuffs(b.pet.Buffs) && !isCharmedActionActive(b.pet.Buffs) {
		b.pet.guardTargetID = b.playerUnitID
		petActed = true
	}

	playerQueued := s.player.HP > 0 && !playerActed && playerCmd.Action != battleActionGuard
	petQueued := b.pet != nil && b.pet.HP > 0 && !petActed && (petCmd == nil || petCmd.Action != battleActionGuard)

	// 防御在回合出手前立即生效，确保先手敌人攻击时也能触发防御减伤
	if playerQueued && playerCmd.Action == battleActionDefend && !isFrozenBuffs(b.playerBuffs) {
		b.playerDefending = true
		s.player.SP = clampInt16(int32(s.player.SP)+int32(defaultBattleDefendSPGain), 0, int32(resolvePlayerMaxSP(s.player)))
		s.sendBattleActionWithEffects(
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
	if petQueued && petCmd != nil && petCmd.Action == battleActionDefend && !isFrozenBuffs(b.pet.Buffs) && !isCharmedActionActive(b.pet.Buffs) {
		b.pet.defending = true
		s.sendBattleActionWithEffects(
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
		baseSpd := s.player.TotalStats.Speed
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
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].speed != entries[j].speed {
			return entries[i].speed > entries[j].speed
		}
		if entries[i].kind != entries[j].kind {
			return entries[i].kind < entries[j].kind
		}
		return entries[i].pos < entries[j].pos
	})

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
		for idx, entry := range entries {
			if acted[idx] {
				continue
			}
			switch entry.kind {
			case 0:
				if !playerActed && s.player.HP > 0 {
					nextIdx = idx
				}
			case 1:
				if !petActed && b.pet != nil && b.pet.HP > 0 {
					nextIdx = idx
				}
			case 2:
				if !s.soloSideAllDead() && !b.allEnemiesDead() && b.enemies[entry.enemyIdx].HP > 0 {
					nextIdx = idx
				}
			}
			if nextIdx >= 0 {
				break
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
					pLogic, _, _ = s.resolveBattleSkill(playerCmd)
				}
				if shouldExecuteActionAfterAllEnemiesDead(playerCmd, pLogic) && !isFrozenBuffs(b.playerBuffs) {
					if playerCmd.Action != battleActionSkill || canCastAllySkillPostVictory(pLogic, s.player.MP, b.cooldowns, b.pet) {
						_, _ = s.executePlayerBattleCommand(playerCmd)
					}
				}
				continue
			}
			petWasDead := b.pet != nil && b.pet.HP <= 0
			_, _ = s.executePlayerBattleCommand(playerCmd)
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
					revCmd, ok = s.buildSoloRevivedPetAttackCommandLocked()
				}
				if ok {
					_ = s.executePetBattleCommand(&revCmd)
				}
			}
		case 1:
			petActed = true
			if b.allEnemiesDead() {
				if petCmd != nil && !isFrozenBuffs(b.pet.Buffs) && !isCharmedActionActive(b.pet.Buffs) {
					var petLogic *config.SkillLogic
					if petCmd.Action == battleActionSkill {
						petLogic = config.GetPetSkillLogicByID(petCmd.SkillID)
					}
					if shouldExecuteActionAfterAllEnemiesDead(*petCmd, petLogic) {
						if petCmd.Action != battleActionSkill || canCastAllySkillPostVictory(petLogic, b.pet.MP, b.pet.Cooldowns, b.pet) {
							_ = s.executePetBattleCommand(petCmd)
						}
					}
				}
				continue
			}
			playerWasDead := s.player.HP <= 0
			_ = s.executePetBattleCommand(petCmd)
			if playerWasDead && s.player.HP > 0 && !playerActed && !b.allEnemiesDead() {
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
					revCmd, ok = s.buildSoloRevivedPlayerAttackCommandLocked()
				}
				if ok {
					_, _ = s.executePlayerBattleCommand(revCmd)
				}
			}
		case 2:
			_ = s.executeSingleEnemyActionInSoloBattle(&b.enemies[entry.enemyIdx], b.playerDefending)
		}
	}

	outcome := BattleOutcomeContinue
	if b.allEnemiesDead() {
		outcome = BattleOutcomeVictory
	} else if s.soloSideAllDead() {
		outcome = BattleOutcomeDefeat
	} else {
		outcome = s.tickSoloEndOfTurnEffectsLocked()
	}

	if outcome != BattleOutcomeContinue {
		b.pendingEnd = true
		b.outcome = outcome
	}

	playPkt := newBattleRoundPlayPacket(b.round)
	_ = s.SendPacket(playPkt)
	b.deliverToSpectators(playPkt)
	b.awaitingAck = true
	targetBattle := b
	expectedRound := b.round
	b.ackCtrl.scheduleLocked(b.active, func() {
		s.handleSoloAckTimeout(targetBattle, expectedRound)
	})
}

func (s *GameSession) handleSoloAckTimeout(targetBattle *BattleSession, expectedRound int32) {
	if s == nil || targetBattle == nil {
		return
	}
	s.mu.Lock()
	b := s.battle
	if b != targetBattle || !b.active || !b.awaitingAck || b.round != expectedRound {
		s.mu.Unlock()
		return
	}
	drainedSpectators := s.handleBattleTurnAck()
	s.mu.Unlock()
	if len(drainedSpectators) > 0 {
		finishSpectators(drainedSpectators, "观战的战斗已结束。")
	}
}

func (s *GameSession) scheduleManualTurnTimeoutLocked(expectedRound int32) {
	b := s.battle
	if b == nil || !b.active || b.spar != nil || b.team != nil || b.awaitingAck || b.pendingEnd {
		return
	}
	targetBattle := b
	b.manualTurnCtrl.scheduleAfterLocked(true, getBattleManualTurnTimeout(), func() {
		s.handleSoloManualTurnTimeout(targetBattle, expectedRound)
	})
}

func (s *GameSession) handleSoloManualTurnTimeout(targetBattle *BattleSession, expectedRound int32) {
	if s == nil || targetBattle == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed.Load() || s.stage != StageInWorld || s.player == nil {
		return
	}
	b := s.battle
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
	s.applyConfiguredAutoSkillToCommand(&autoCmd)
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
	if b.pet != nil {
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
	s.completeBattleRound(autoCmd, autoPet)
}

func (s *GameSession) scheduleAutoBattleTurnLocked(expectedRound int32) {
	b := s.battle
	if b == nil || !b.active || b.spar != nil || !b.autoBattle || b.awaitingAck || b.pendingEnd {
		return
	}
	b.stopAutoTurnTimer()
	delay := getAutoBattleTurnDelay()
	targetBattle := b
	b.autoTurnTimer = time.AfterFunc(delay, func() {
		s.executeScheduledAutoTurn(targetBattle, expectedRound)
	})
}

func (s *GameSession) executeScheduledAutoTurn(targetBattle *BattleSession, expectedRound int32) {
	if s == nil || targetBattle == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed.Load() || s.stage != StageInWorld || s.player == nil {
		return
	}
	b := s.battle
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
	s.applyConfiguredAutoSkillToCommand(&autoCmd)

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

	s.completeBattleRound(autoCmd, autoPet)
}

func (s *GameSession) dispatchSparCommandLocked(pkt *protocol.Packet, b *BattleSession) {
	spar := b.spar
	cmd, ok := parseBattleCommandPacket(pkt, b)
	if !ok {
		s.mu.Unlock()
		spar.ReopenTurnForAutoCancel(s)
		return
	}
	if cmd.IsReady101 {
		s.mu.Unlock()
		return
	}

	if cmd.Action == battleActionClientFlee {
		s.mu.Unlock()
		spar.SubmitCommand(s, &battleSubmittedCommand{cmd: cmd})
		return
	}

	isPetCmd := cmd.ActorPosition == 2 || cmd.ActorID == pet.DefaultUnitID(b.playerUnitID)

	if cmd.Action == battleActionFlee {
		if cmd.Manual || cmd.Legacy || cmd.TargetID < 0 {
			s.mu.Unlock()
			spar.SubmitCommand(s, &battleSubmittedCommand{cmd: cmd})
			return
		}
		if spar.IsTurnTimedOut() {
			b.autoBattle = true
			round := spar.currentRound()
			if round <= 0 {
				round = b.round
			}
			autoCmd := BattleCommand{
				Action:         battleActionNormal,
				Side:           int8(round),
				ActorID:        b.playerUnitID,
				ActorPosition:  1,
				TargetID:       b.enemyUnitID,
				TargetPosition: 1,
				Confirmed:      1,
			}
			s.applyConfiguredAutoSkillToCommand(&autoCmd)
			b.autoPlayerCmd = &autoCmd
			sub := s.buildBattleSubmittedCommandLocked(autoCmd)
			sub.isAuto = true
			var petSub *battleSubmittedCommand
			if spar.hasBattlePetForSession(s) {
				autoPet := BattleCommand{
					Action:         battleActionNormal,
					Side:           int8(b.round),
					ActorPosition:  2,
					TargetID:       b.enemyUnitID,
					TargetPosition: 1,
					Confirmed:      1,
				}
				b.autoPetCmd = &autoPet
				petSub = s.buildBattleSubmittedCommandWithIgnoreItemLocked(autoPet, spar.isPetCharmedForSession(s))
				petSub.isAuto = true
			}
			s.mu.Unlock()
			spar.SubmitCommand(s, sub)
			if petSub != nil {
				spar.SubmitPetCommand(s, petSub)
			}
			return
		}
		if isPetCmd {
			s.mu.Unlock()
			return
		}
		b.pendingPlayerCmd = nil
		b.pendingPetCmd = nil
		b.autoBattle = false
		b.autoPlayerCmd = nil
		b.autoPetCmd = nil
		s.mu.Unlock()
		spar.ReopenTurnForAutoCancel(s)
		return
	}

	if isPetCmd {
		if !spar.hasBattlePetForSession(s) {
			s.mu.Unlock()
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
			b.autoPetCmd = nil
		}
		sub := s.buildBattleSubmittedCommandWithIgnoreItemLocked(cmd, spar.isPetCharmedForSession(s))
		sub.isAuto = isAuto
		s.mu.Unlock()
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
		s.recordAutoClientSelection(cmd)
		s.applyConfiguredAutoSkillToCommand(&cmd)
		b.autoBattle = true
		autoCopy := cmd
		b.autoPlayerCmd = &autoCopy
	} else if cmd.Manual {
		b.autoBattle = false
		b.autoPlayerCmd = nil
	}

	sub := s.buildBattleSubmittedCommandLocked(cmd)
	sub.isAuto = isAuto
	s.mu.Unlock()
	spar.SubmitCommand(s, sub)
}

// handleBattleCommandPacket 处理回合战斗操作指令（OpCode 1041）
func (s *GameSession) handleBattleCommandPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	if s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	if s.spectating != nil {
		shouldExit := pkt != nil && len(pkt.Elements) == 1
		if shouldExit {
			if action, ok := pkt.GetInteger(0); !ok || int32(action) != battleActionExitSpectate {
				shouldExit = false
			}
		}
		s.mu.Unlock()
		if shouldExit {
			s.exitSpectate(true)
		}
		return
	}
	if s.battle == nil || !s.battle.active {
		s.mu.Unlock()
		return
	}
	b := s.battle
	if b.spar != nil {
		s.dispatchSparCommandLocked(pkt, b)
		return
	}
	if b.team != nil {
		s.dispatchTeamBattleCommandLocked(pkt, b)
		return
	}
	var drainedSpectators []*spectateSession
	defer func() {
		s.mu.Unlock()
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
		if rollBattleFleeSuccess(s.player) {
			drainedSpectators = s.finishBattle(BattleOutcomeFled)
			return
		}
		s.handleSoloFleeFailureLocked(cmd)
		return
	}

	if cmd.Action == battleActionFlee {
		b.stopAutoTurnTimer()
		// 手动 10 字段逃跑指令、旧版单字段逃跑或 TargetID < 0 撤退指令执行逃跑判定
		if cmd.Manual || cmd.Legacy || cmd.TargetID < 0 {
			if rollBattleFleeSuccess(s.player) {
				drainedSpectators = s.finishBattle(BattleOutcomeFled)
				return
			}
			s.handleSoloFleeFailureLocked(cmd)
			return
		}
		// 3 字段 [201, side, actorID] 为取消自动战斗或回合超时通知
		if !b.awaitingAck && !b.turnOpenedAt.IsZero() && time.Since(b.turnOpenedAt) >= battleAutoTimeout {
			b.autoBattle = true
			enemyID := b.enemyUnitID
			if enemy := b.firstLivingEnemy(); enemy != nil {
				enemyID = enemy.ID
			}
			autoCmd := BattleCommand{
				Action:         battleActionNormal,
				Side:           int8(b.round),
				ActorID:        b.playerUnitID,
				ActorPosition:  1,
				TargetID:       enemyID,
				TargetPosition: 4,
				Confirmed:      1,
			}
			s.applyConfiguredAutoSkillToCommand(&autoCmd)
			b.autoPlayerCmd = &autoCmd
			var autoPet *BattleCommand
			if b.pet != nil {
				autoPet = &BattleCommand{
					Action:         battleActionNormal,
					Side:           int8(b.round),
					ActorID:        b.pet.ID,
					ActorPosition:  2,
					TargetID:       enemyID,
					TargetPosition: 4,
					Confirmed:      1,
				}
				petCopy := *autoPet
				b.autoPetCmd = &petCopy
			}
			s.completeBattleRound(autoCmd, autoPet)
			return
		}
		if isPetCmd := cmd.ActorPosition == 2 || (b.pet != nil && cmd.ActorID == b.pet.ID) || cmd.ActorID == pet.DefaultUnitID(b.playerUnitID); isPetCmd {
			return
		}
		b.autoBattle = false
		b.autoPlayerCmd = nil
		b.autoPetCmd = nil
		if b.awaitingAck || b.pendingEnd {
			return
		}
		b.pendingPlayerCmd = nil
		b.pendingPetCmd = nil
		_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
		s.scheduleManualTurnTimeoutLocked(b.round)
		return
	}

	if b.pendingEnd {
		return
	}

	isPetCmd := cmd.ActorPosition == 2 || (b.pet != nil && cmd.ActorID == b.pet.ID) || cmd.ActorID == pet.DefaultUnitID(b.playerUnitID)

	if b.awaitingAck {
		// 动画播放期间在自动设定窗口修改配置，客户端只会上报一次 9 字段自动包并清空 ao.g，需保留到下一回合生效
		if !cmd.Manual && !cmd.Legacy && s.player.HP > 0 {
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
				s.recordAutoClientSelection(cmd)
				s.applyConfiguredAutoSkillToCommand(&cmd)
				b.autoBattle = true
				autoCopy := cmd
				b.autoPlayerCmd = &autoCopy
			}
		}
		return
	}

	if isPetCmd {
		if b.pet == nil {
			return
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
			b.autoPetCmd = nil
		}
		if b.pendingPlayerCmd != nil {
			s.completeBattleRound(*b.pendingPlayerCmd, b.pendingPetCmd)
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
	if !cmd.Manual && !cmd.Legacy {
		s.recordAutoClientSelection(cmd)
		s.applyConfiguredAutoSkillToCommand(&cmd)
		b.autoBattle = true
		autoCopy := cmd
		b.autoPlayerCmd = &autoCopy
	} else if cmd.Manual {
		b.stopAutoTurnTimer()
		b.autoBattle = false
		b.autoPlayerCmd = nil
		b.autoPetCmd = nil
	}
	b.pendingPlayerCmd = &cmd

	if b.pet != nil && b.pendingPetCmd == nil {
		// 重置自动计时器，避免人物与宠物两条 1041 更新包之间被 500ms 定时器打断拆成两回合
		if b.autoBattle && !cmd.Manual && !cmd.Legacy {
			s.scheduleAutoBattleTurnLocked(b.round)
		}
		return
	}
	playerCmd := *b.pendingPlayerCmd
	s.completeBattleRound(playerCmd, b.pendingPetCmd)
}

// handleBattleControlPacket 处理回合动画播放完成确认（OpCode 1040 SubCmd 2）
func (s *GameSession) handleBattleControlPacket(pkt *protocol.Packet) {
	s.mu.Lock()

	if s.stage != StageInWorld || s.player == nil || pkt == nil || len(pkt.Elements) == 0 {
		s.mu.Unlock()
		return
	}
	subCmd, ok := pkt.GetInteger(0)
	if !ok || int8(subCmd) != battleSubCmdPlayRound {
		s.mu.Unlock()
		return
	}
	if s.spectating != nil {
		s.mu.Unlock()
		return
	}
	if s.battle != nil && s.battle.active && s.battle.spar != nil {
		spar := s.battle.spar
		s.mu.Unlock()
		spar.HandleAck(s)
		return
	}
	if s.battle != nil && s.battle.active && s.battle.team != nil {
		tb := s.battle.team
		s.mu.Unlock()
		tb.HandleAck(s)
		return
	}
	drainedSpectators := s.handleBattleTurnAck()
	s.mu.Unlock()
	if len(drainedSpectators) > 0 {
		finishSpectators(drainedSpectators, "观战的战斗已结束。")
	}
}

func (s *GameSession) handleBattleTurnAck() []*spectateSession {
	b := s.battle
	if b == nil || !b.active {
		return nil
	}
	b.ackCtrl.stopLocked()
	b.awaitingAck = false
	if b.pendingEnd {
		return s.finishBattle(b.outcome)
	}

	b.round++
	b.pendingPlayerCmd = nil
	b.pendingPetCmd = nil
	b.turnOpenedAt = time.Now()
	s.player.State = StateWaitingCommand
	startEffects := collectStartOfRoundManaRegenEffects(
		b.playerUnitID,
		s.player.HP,
		&s.player.MP,
		s.player.TotalStats.MaxMP,
		b.playerBuffs,
		collectPlayerEquipEffects(s.player),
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
	_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
	b.deliverEnterTurnToSpectators(b.round)
	if b.autoBattle {
		s.scheduleAutoBattleTurnLocked(b.round)
	} else {
		s.scheduleManualTurnTimeoutLocked(b.round)
	}
	return nil
}

// getConfiguredAutoBattleSkill 获取面板勾选的自动主动技能
func (s *GameSession) getConfiguredAutoBattleSkill() (*LearnedSkill, *config.SkillLogic) {
	if s.player == nil || s.player.Skills.Skills == nil {
		return nil, nil
	}
	for _, sk := range s.player.Skills.Skills {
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
func (s *GameSession) recordAutoClientSelection(cmd BattleCommand) {
	if s.battle == nil {
		return
	}
	s.battle.autoSkillState.recordClientSelection(cmd)
}

// applyConfiguredAutoSkillToCommand 将面板勾选的自动招式应用到当前战斗指令
func (s *GameSession) applyConfiguredAutoSkillToCommand(cmd *BattleCommand) {
	if cmd == nil || s.battle == nil {
		return
	}
	var enemyID int32
	if enemy := s.battle.firstLivingEnemy(); enemy != nil {
		enemyID = enemy.ID
	}
	s.battle.autoSkillState.applyConfiguredSkill(s, cmd, s.battle.playerUnitID, enemyID)
}

// onBattleAutoSkillUpdated 战中响应自动招式或常驻开关技能变更
func (s *GameSession) onBattleAutoSkillUpdated(clientID int32, enabled bool) {
	if s.battle == nil || !s.battle.active {
		return
	}
	b := s.battle

	if logic := config.GetSkillLogicByID(clientID); logic != nil && skill.IsToggleable(logic.Name) {
		if enabled {
			if b.spar != nil {
				lvl, _ := s.LookupLearnedSkillLevel(logic.Name, logic.ClientID)
				if lvl <= 0 {
					lvl = 1
				}
				b.spar.ApplyToggleSkill(s, logic.Name, logic, lvl)
			} else if b.team != nil {
				lvl, _ := s.LookupLearnedSkillLevel(logic.Name, logic.ClientID)
				if lvl <= 0 {
					lvl = 1
				}
				b.team.ApplyToggleSkill(s, logic.Name, logic, lvl)
			} else {
				s.applyStartOfBattleToggleSkill()
			}
		} else {
			if b.spar != nil {
				b.spar.ClearToggleSkill(s)
			} else if b.team != nil {
				b.team.ClearToggleSkill(s)
			} else {
				s.applyStartOfBattleToggleSkill()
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
		s.applyConfiguredAutoSkillToCommand(b.autoPlayerCmd)
	}
	if b.pendingPlayerCmd != nil && !b.pendingPlayerCmd.Manual && !b.pendingPlayerCmd.Legacy {
		s.applyConfiguredAutoSkillToCommand(b.pendingPlayerCmd)
	}
}

func (s *GameSession) finishBattle(outcome int8) []*spectateSession {
	if s.battle == nil {
		return nil
	}
	b := s.battle
	b.stopAutoTurnTimer()
	b.stopManualTurnTimer()
	playerUnitID := b.playerUnitID
	enemyName := b.enemyName
	npcDef := b.npcDef
	b.active = false
	b.pendingEnd = false
	b.awaitingAck = false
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
	s.battle = nil
	if s.player != nil {
		s.player.State = StateNone
		if s.player.HP <= 0 {
			s.player.HP = 1
		}
		if s.player.MP < 0 {
			s.player.MP = 0
		}
		s.player.RecalculateStats()
		if petUnit != nil {
			s.player.RestoreActivePetVitalsAfterBattle(petUnit.HP, petUnit.MP, false)
		}
	}
	s.suppressNextBattleMapReload = true

	_ = s.SendPacket(newBattleFinishPacket(playerUnitID))
	broadcastPlayerCombatFlag(playerUnitID, false)

	if outcome == BattleOutcomeVictory && npcDef != nil && npcDef.Battle != nil && s.player != nil {
		if npcDef.Battle.WinExp > 0 {
			s.player.AddExp(npcDef.Battle.WinExp)
		}
		if npcDef.Battle.WinSilver > 0 {
			s.player.AddSilver(npcDef.Battle.WinSilver)
		}
		s.grantTrialFireEssenceDrop(npcDef)
	}
	var autoRestore PostBattleAutoRestoreResult
	if s.player != nil {
		autoRestore = s.player.ApplyPostBattleAutoRestore()
	}
	s.sendPvEBattleOutcomeNotices(outcome, enemyName, npcDef)
	s.sendPostBattleAutoRestoreNotice(autoRestore)

	s.SyncVitals()
	if petUnit != nil {
		s.syncActivePetVitals()
	}
	_ = s.SavePlayer()
	return drainedSpectators
}

// LookupLearnedSkillLevel 查询已学技能等级
func (s *GameSession) LookupLearnedSkillLevel(skillName string, skillID int32) (int16, bool) {
	if s.player == nil || s.player.Skills.Skills == nil {
		return 1, false
	}
	if skillID > 0 {
		if sk, ok := s.player.Skills.Skills[skillID]; ok && sk != nil && sk.Level > 0 {
			return sk.Level, true
		}
	}
	for _, sk := range s.player.Skills.Skills {
		if sk != nil && sk.Name == skillName && sk.Level > 0 {
			return sk.Level, true
		}
	}
	return 1, false
}
