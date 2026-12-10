package app

import (
	"fmt"
	"log"
	"math"
	"sync"
	"time"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

// BattleSession 单场回合制战斗状态
type BattleSession struct {
	active           bool
	round            int32
	nextEffectKey    int16
	npcDef           *npc.Definition
	playerUnitID     int32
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
	allies           []BattleAllyCombatant
	enemies          []BattleEnemyCombatant
	playerBuffs      []ActiveBuff
	pendingPlayerCmd *BattleCommand
	autoPlayerCmd    *BattleCommand
	autoTurnTimer    *time.Timer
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

func (b *BattleSession) takeEffectKey() int16 {
	if b == nil {
		return 1
	}
	return nextBattleEffectKey(&b.nextEffectKey)
}

func (b *BattleSession) aliveEnemies() []BattleEnemyCombatant {
	if b == nil {
		return nil
	}
	out := make([]BattleEnemyCombatant, 0, len(b.enemies))
	for _, e := range b.enemies {
		if e.HP > 0 {
			out = append(out, e)
		}
	}
	return out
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

func (b *BattleSession) addOrRefreshBuff(isAlly bool, targetID int32, buff ActiveBuff) {
	if b == nil {
		return
	}
	if isAlly {
		if targetID == b.playerUnitID {
			addOrRefreshBuffInSlice(&b.playerBuffs, buff)
		}
		for i := range b.allies {
			if b.allies[i].ID == targetID {
				addOrRefreshBuffInSlice(&b.allies[i].Buffs, buff)
				return
			}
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

func (b *BattleSession) getDamageBonusForSkill(actorID int32, logic *config.SkillLogic) float64 {
	if b == nil || logic == nil {
		return 0
	}
	var buffs []ActiveBuff
	if actorID == b.playerUnitID {
		buffs = b.playerBuffs
	} else {
		for _, a := range b.allies {
			if a.ID == actorID {
				buffs = a.Buffs
				break
			}
		}
	}
	return calcSkillDamageBonusFromBuffs(buffs, logic)
}

func (b *BattleSession) getBuffedCombatStats(unitID int32, base config.BattleStats, isMagical bool) config.BattleStats {
	if b == nil {
		return base
	}
	var buffs []ActiveBuff
	if unitID == b.playerUnitID {
		buffs = b.playerBuffs
	} else {
		for _, e := range b.enemies {
			if e.ID == unitID {
				buffs = e.Buffs
				break
			}
		}
	}
	return applyBuffsToCombatStats(buffs, base, isMagical)
}

// syncConsumedBagItem 扣减消耗品后更新背包格或移除空叠堆
func (s *GameSession) syncConsumedBagItem(item *Item, remaining, gridSlot int16) {
	if s == nil || item == nil {
		return
	}
	if remaining == 0 {
		ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
		ackPkt.AddShort(3)
		ackPkt.AddInt(int32(item.InstanceID))
		_ = s.SendPacket(ackPkt)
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
		1,
		p,
	)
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

func (s *GameSession) applyStartOfBattleToggleSkill() {
	if s.battle == nil || s.player == nil {
		return
	}
	toggleName := s.resolveToggleSkillNameLocked()
	if toggleName == "" {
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

	s.battle.addOrRefreshBuff(true, s.battle.playerUnitID, ab)
	introEffects := []BattleEffect{
		buffBattleEffect(s.battle.playerUnitID, ab, ab.DisplayText),
	}

	immPkt := newBattleImmediateEffectsPacket(introEffects...)
	_ = s.SendPacket(immPkt)
	s.battle.deliverToSpectators(immPkt)
	s.SendSystemNotice(fmt.Sprintf("系统：【%s】已在进入战斗时启动，永久增益已生效！", toggleName))
}

// resolveTrialEnemyLevel 计算试炼怪等级：单人取角色等级，组队取参战成员平均等级
func (s *GameSession) resolveTrialEnemyLevel() int16 {
	if s == nil || s.player == nil {
		return 1
	}
	leaderLevel := int16(s.player.Level)
	if leaderLevel < 1 {
		leaderLevel = 1
	}
	if GlobalTeamHub.Leader(s.player.CharID) != s.player.CharID {
		return leaderLevel
	}
	followers := GlobalTeamHub.Followers(s.player.CharID)
	if len(followers) == 0 {
		return leaderLevel
	}

	leaderMapID := s.player.MapID
	if s.scene != nil && s.scene.MapID > 0 {
		leaderMapID = s.scene.MapID
	}

	totalLevel := int32(leaderLevel)
	count := int32(1)
	for _, memberID := range followers {
		if count >= maxTeamMembers {
			break
		}
		member, ok := GlobalSceneHub.GetSession(memberID)
		if !ok || member == nil || member == s || member.isClosed() {
			continue
		}
		member.mu.Lock()
		eligible := !member.closed.Load() && member.stage == StageInWorld && member.player != nil &&
			(member.battle == nil || !member.battle.active)
		if eligible {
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
		member.mu.Unlock()
	}

	avg := int16(math.Round(float64(totalLevel) / float64(count)))
	if avg < 1 {
		return 1
	}
	return avg
}

// StartTrialBattle 启动指定试炼 NPC 的回合制战斗
func (s *GameSession) StartTrialBattle(npcDef *npc.Definition) bool {
	if s.player == nil || npcDef == nil {
		return false
	}
	if s.battle != nil && s.battle.active {
		return true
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

// StartBattleWithEnemies 使用指定敌方阵容开战
func (s *GameSession) StartBattleWithEnemies(npcDef *npc.Definition, enemies []BattleEnemyCombatant) bool {
	if s.player == nil || len(enemies) == 0 || s.spectating != nil {
		return false
	}
	if GlobalTeamHub.Leader(s.player.CharID) == s.player.CharID {
		if followers := GlobalTeamHub.Followers(s.player.CharID); len(followers) > 0 {
			if s.startTeamBattleWithEnemies(npcDef, enemies, followers) {
				return true
			}
		}
	}

	config.CheckAndReloadIfModified()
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
	s.battle = &BattleSession{
		active:        true,
		round:         1,
		nextEffectKey: 1,
		npcDef:        npcDef,
		playerUnitID:  p.CharID,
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

	_ = s.SendPacket(newBattleResetPacket(p.CharID))
	s.sendBattleCombatants()
	s.applyStartOfBattleToggleSkill()
	_ = s.SendPacket(newBattleEnterTurnPacket(p.CharID, s.battle.round))
	broadcastPlayerCombatFlag(p.CharID, true)

	log.Printf("[Battle] %s(%d) 开战: vs %s(Lv%d HP:%d/%d)",
		p.Name, p.CharID, primary.Name, primary.Level, primary.HP, primary.MaxHP)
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
		return BattleCommand{
			Action:  int32(action),
			Side:    int8(side),
			ActorID: int32(actorID),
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

	return BattleCommand{
		Action:         vals[0],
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

func (s *GameSession) calculatePlayerNormalAttackDamage(enemy *BattleEnemyCombatant) int32 {
	if s.player == nil {
		return defaultBattlePlayerHitDamage
	}
	snap := capturePlayerCombatantStats(s.player, s.battle.playerUnitID, false)
	buffed := buildConfigBattleStats(snap, s.battle.playerBuffs, false)
	return calcPvENormalAttackDamage(buffed, int16(s.player.Level), s.player.TotalStats.PhysFlatDamage, enemy)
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
		p.SP = clampInt16(int32(p.SP)+int32(defaultBattleDefendSPGain), 0, int32(p.TotalStats.MaxSP))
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
		targetID := b.playerUnitID
		effects := applyConsumableRestoreEffects(targetID, &p.HP, p.TotalStats.MaxHP, &p.MP, p.TotalStats.MaxMP, healAmount, manaAmount)

		s.sendBattleActionWithEffects(
			b.playerUnitID,
			battleActionClientInstant,
			0,
			targetID,
			0,
			item.Name,
			effects...,
		)
		return false, BattleOutcomeContinue

	case battleActionSkill:
		logic, skillName, skillLevel := s.resolveBattleSkill(cmd)
		costMP := defaultBattleSkillMPCost
		if logic != nil && logic.CostMP > 0 {
			costMP = logic.CostMP
		}
		var cooldownRemaining int32
		if logic != nil && !logic.IsPassive {
			cooldownRemaining = getSkillCooldownRemaining(b.cooldowns, logic.ClientID)
			if cooldownRemaining > 0 {
				s.SendSystemNotice(fmt.Sprintf("%s冷却中，还需 %d 回合后才能继续使用。", skillName, cooldownRemaining))
			}
		}
		if cooldownRemaining == 0 && p.MP >= costMP && logic != nil && !logic.IsPassive {
			p.MP -= costMP
			p.SP = clampInt16(int32(p.SP)+int32(defaultBattleSkillSPGain), 0, int32(p.TotalStats.MaxSP))

			isMagical := logic.Formula.EffectType != config.EffectTypePhysicalDamage
			casterSnap := capturePlayerCombatantStats(p, b.playerUnitID, true)
			caster := buildConfigBattleStats(casterSnap, b.playerBuffs, isMagical)
			caster.DamageBonus += b.getDamageBonusForSkill(b.playerUnitID, logic)

			var candidates []config.BattleStats
			primaryTargetID := cmd.TargetID
			if logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf {
				primaryTargetID = b.playerUnitID
				candidates = append(candidates, caster)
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
						dmg := hit.Amount
						if dmg <= 0 {
							dmg = defaultBattleSkillHitDamage
						}
						stepEffects = append(stepEffects, applyBattleDamageToHP(enemy.ID, &enemy.HP, dmg))
					}
					if hitIdx == 0 {
						if mpEffect, ok := resourceBattleEffect(b.playerUnitID, "MP", costMP); ok {
							stepEffects = append(stepEffects, mpEffect)
						}
						if cdEffect, ok := applySkillCooldown(&b.cooldowns, b.playerUnitID, logic); ok {
							stepEffects = append(stepEffects, cdEffect)
						}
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

			for _, hit := range plan.Hits {
				if hit.IsHeal {
					actual := applyBattleHealToHP(&p.HP, p.TotalStats.MaxHP, hit.Amount)
					effects = append(effects, healingBattleEffect(b.playerUnitID, actual))
				} else if logic.Formula.EffectType != 0 {
					dmg := hit.Amount
					if dmg <= 0 {
						dmg = defaultBattleSkillHitDamage
					}
					for i := range b.enemies {
						if b.enemies[i].ID == hit.TargetID && b.enemies[i].HP > 0 {
							effects = append(effects, applyBattleDamageToHP(hit.TargetID, &b.enemies[i].HP, dmg))
							break
						}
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

			if mpEffect, ok := resourceBattleEffect(b.playerUnitID, "MP", costMP); ok {
				effects = append(effects, mpEffect)
			}
			if cdEffect, ok := applySkillCooldown(&b.cooldowns, b.playerUnitID, logic); ok {
				effects = append(effects, cdEffect)
			}

			actionTarget := primaryTargetID
			if len(plan.Hits) > 0 {
				actionTarget = plan.Hits[0].TargetID
			}
			b.syncPrimaryEnemy()
			s.sendBattleActionWithEffects(
				b.playerUnitID,
				battleActionSkill,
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
		dmg := s.calculatePlayerNormalAttackDamage(enemy)
		dmgEff := applyBattleDamageToHP(enemy.ID, &enemy.HP, dmg)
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

func (s *GameSession) executeEnemyBattleTurn(playerDefending bool) int8 {
	b := s.battle
	p := s.player
	if b == nil || p == nil || b.allEnemiesDead() {
		return BattleOutcomeVictory
	}

	var livingEnemies []*BattleEnemyCombatant
	for i := range b.enemies {
		if b.enemies[i].HP > 0 {
			livingEnemies = append(livingEnemies, &b.enemies[i])
		}
	}
	if len(livingEnemies) == 0 {
		return BattleOutcomeVictory
	}

	playerSnap := capturePlayerCombatantStats(p, b.playerUnitID, false)
	buffedPlayer := buildConfigBattleStats(playerSnap, b.playerBuffs, false)

	collectEndOfTurnTickEffects := func() []BattleEffect {
		var tickEffects []BattleEffect
		if p.HP > 0 {
			tickEffects = append(tickEffects, tickBuffsEndOfRound(&b.playerBuffs, buffTickOptions{
				UnitID: b.playerUnitID,
				HP:     &p.HP,
				MaxHP:  p.TotalStats.MaxHP,
				MP:     &p.MP,
				MaxMP:  p.TotalStats.MaxMP,
			})...)
			tickEffects = append(tickEffects, tickSkillCooldownsEndOfRound(b.cooldowns, b.playerUnitID)...)
		}
		for ei := range b.enemies {
			if b.enemies[ei].HP <= 0 || len(b.enemies[ei].Buffs) == 0 {
				continue
			}
			tickEffects = append(tickEffects, tickBuffsEndOfRound(&b.enemies[ei].Buffs, buffTickOptions{
				UnitID:          b.enemies[ei].ID,
				SkipEffectRegen: true,
			})...)
		}
		return tickEffects
	}

	for _, enemy := range livingEnemies {
		if isFrozenBuffs(enemy.Buffs) {
			continue
		}
		playerDmg := calcEnemyNormalAttackDamage(
			enemy.PhysAtk,
			buffedPlayer,
			playerDefending,
			p.TotalStats.PhysDamageReduce,
			p.TotalStats.DamageReduce,
		)
		dmgEff := applyBattleDamageToHP(b.playerUnitID, &p.HP, playerDmg)

		s.sendBattleActionWithEffects(
			enemy.ID,
			battleActionNormal,
			0,
			b.playerUnitID,
			0,
			trialNormalAttackName,
			dmgEff,
		)

		if p.HP <= 0 {
			p.HP = 1
			return BattleOutcomeDefeat
		}

		if !isFrozenBuffs(b.playerBuffs) {
			if ok, cRate, atkRate, flatBonus, cName, cLvl, cVis := resolveEffectiveCounterSpec(p, nil, b.playerBuffs); ok && battleRandFloat() < cRate {
				enemyStats := buildEnemyConfigBattleStats(*enemy, false)
				cDmg, _ := calcCounterAttackDamage(buffedPlayer, enemyStats, atkRate, flatBonus, cLvl)
				cEff := applyBattleDamageToHP(enemy.ID, &enemy.HP, cDmg)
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
	}

	if tickEffects := collectEndOfTurnTickEffects(); len(tickEffects) > 0 {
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

	return BattleOutcomeContinue
}

func (s *GameSession) completeBattleRound(playerCmd BattleCommand) {
	if s.battle == nil || !s.battle.active {
		return
	}
	s.battle.stopAutoTurnTimer()
	s.player.State = StateExecutingAction
	s.battle.pendingPlayerCmd = nil

	playerDefending, outcome := s.executePlayerBattleCommand(playerCmd)
	if outcome == BattleOutcomeContinue && !s.battle.allEnemiesDead() {
		outcome = s.executeEnemyBattleTurn(playerDefending)
	}

	if outcome != BattleOutcomeContinue {
		s.battle.pendingEnd = true
		s.battle.outcome = outcome
	}

	playPkt := newBattleRoundPlayPacket(s.battle.round)
	_ = s.SendPacket(playPkt)
	s.battle.deliverToSpectators(playPkt)
	s.battle.awaitingAck = true
}

func (s *GameSession) scheduleAutoBattleTurnLocked(expectedRound int32) {
	b := s.battle
	if b == nil || !b.active || b.spar != nil || !b.autoBattle || b.awaitingAck || b.pendingEnd {
		return
	}
	b.stopAutoTurnTimer()
	delay := autoBattleTurnDelay
	if delay <= 0 {
		delay = 500 * time.Millisecond
	}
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

	s.completeBattleRound(autoCmd)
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

	if cmd.Action == battleActionFlee {
		if cmd.Manual || cmd.Legacy || cmd.TargetID < 0 {
			s.mu.Unlock()
			spar.SubmitCommand(s, &battleSubmittedCommand{cmd: cmd})
			return
		}
		if spar.IsTurnTimedOut() {
			b.autoBattle = true
			autoCmd := BattleCommand{
				Action:         battleActionNormal,
				Side:           int8(b.round),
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
			s.mu.Unlock()
			spar.SubmitCommand(s, sub)
			return
		}
		b.pendingPlayerCmd = nil
		b.autoBattle = false
		b.autoPlayerCmd = nil
		if cmd.ActorPosition == 2 {
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
		spar.ReopenTurnForAutoCancel(s)
		return
	}

	if cmd.ActorPosition == 2 {
		s.mu.Unlock()
		return
	}

	cmd.ActorID = b.playerUnitID
	if cmd.Action == battleActionNormal && (cmd.TargetID == b.playerUnitID || cmd.TargetID == 0) {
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

	if cmd.Action == battleActionFlee {
		b.stopAutoTurnTimer()
		// 手动 10 字段逃跑指令、旧版单字段逃跑或 TargetID < 0 撤退指令直接结束战斗
		if cmd.Manual || cmd.Legacy || cmd.TargetID < 0 {
			drainedSpectators = s.finishBattle(BattleOutcomeFled)
			return
		}
		// 3 字段 [201, side, actorID] 为取消自动战斗或回合超时通知
		if !b.awaitingAck && !b.turnOpenedAt.IsZero() && time.Since(b.turnOpenedAt) >= battleAutoTimeout {
			b.autoBattle = true
			autoCmd := BattleCommand{
				Action:         battleActionNormal,
				Side:           int8(b.round),
				ActorID:        b.playerUnitID,
				ActorPosition:  1,
				TargetID:       b.enemyUnitID,
				TargetPosition: 4,
				Confirmed:      1,
			}
			s.applyConfiguredAutoSkillToCommand(&autoCmd)
			b.autoPlayerCmd = &autoCmd
			s.completeBattleRound(autoCmd)
			return
		}
		if cmd.ActorPosition == 2 {
			return
		}
		b.autoBattle = false
		b.autoPlayerCmd = nil
		if b.awaitingAck || b.pendingEnd {
			return
		}
		b.pendingPlayerCmd = nil
		_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
		return
	}

	if b.awaitingAck || b.pendingEnd {
		return
	}
	if cmd.ActorPosition == 2 {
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
	}
	b.pendingPlayerCmd = &cmd

	if b.pendingPlayerCmd == nil {
		return
	}
	playerCmd := *b.pendingPlayerCmd
	s.completeBattleRound(playerCmd)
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
	b.awaitingAck = false
	if b.pendingEnd {
		return s.finishBattle(b.outcome)
	}

	b.round++
	b.pendingPlayerCmd = nil
	b.turnOpenedAt = time.Now()
	s.player.State = StateWaitingCommand
	_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
	b.deliverEnterTurnToSpectators(b.round)
	if b.autoBattle {
		s.scheduleAutoBattleTurnLocked(b.round)
	}
	return nil
}

// getConfiguredAutoBattleSkill 获取面板勾选的自动主动技能
func (s *GameSession) getConfiguredAutoBattleSkill() (*LearnedSkill, *config.SkillLogic) {
	if s.player == nil || s.player.Skills.Skills == nil {
		return nil, nil
	}
	for _, sk := range s.player.Skills.Skills {
		if sk != nil && sk.AutoCast && !IsSkillToggleable(sk.Name) {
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

	if logic := config.GetSkillLogicByID(clientID); logic != nil && IsSkillToggleable(logic.Name) {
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
	playerUnitID := b.playerUnitID
	enemyName := b.enemyName
	npcDef := b.npcDef
	b.active = false
	b.pendingEnd = false
	b.awaitingAck = false
	b.pendingPlayerCmd = nil
	b.autoPlayerCmd = nil
	b.autoBattle = false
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
	}
	s.sendPvEBattleOutcomeNotices(outcome, enemyName, npcDef)

	s.SyncVitals()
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
