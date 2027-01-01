package battle

import (
	"tw_wind/config"
	"tw_wind/lib/player"
)

// applyCombatantPlayerDamage 统一结算玩家角色承伤、阵亡清除非常驻状态及受击唤醒昏睡
func applyCombatantPlayerDamage(dmg int32, opts playerDamageOptions, buffs *[]ActiveBuff) (effects []BattleEffect, diedNow bool) {
	if opts.HP == nil {
		return nil, false
	}
	prevHP := *opts.HP
	effects = applyBattleDamageToPlayer(dmg, opts)
	if prevHP > 0 && *opts.HP <= 0 {
		diedNow = true
		if buffs != nil {
			effects = append(effects, clearNonPermanentBuffs(opts.TargetID, buffs)...)
		}
	} else if *opts.HP > 0 && buffs != nil {
		effects = append(effects, wakeSleepingBuffs(opts.TargetID, buffs)...)
	}
	return effects, diedNow
}

// runFollowUpTargetLoop 执行追击（如回马枪）在群攻与单攻模式下的统一目标筛选与触发判定
func runFollowUpTargetLoop[T any](
	requestedCount int,
	isGroup bool,
	rate float64,
	collectEligible func() []T,
	resolveSingle func(idx int) (target T, alive bool, alreadyHit bool),
	strike func(target T),
) {
	if requestedCount <= 0 {
		return
	}
	if isGroup {
		eligible := collectEligible()
		if len(eligible) == 0 || battleRandFloat() >= rate {
			return
		}
		for _, idx := range sampleFollowUpIndices(requestedCount, len(eligible)) {
			strike(eligible[idx])
		}
		return
	}
	for i := 0; i < requestedCount; i++ {
		target, alive, alreadyHit := resolveSingle(i)
		if alive {
			if alreadyHit {
				continue
			}
		} else {
			eligible := collectEligible()
			if len(eligible) == 0 {
				break
			}
			target = eligible[0]
		}
		if battleRandFloat() >= rate {
			continue
		}
		strike(target)
	}
}

// executePvEAttackFollowUp 结算单人战与组队战对敌方怪物的物理追击效果
func executePvEAttackFollowUp(
	casterPlayer *player.Player,
	casterStats config.BattleStats,
	casterBuffs []ActiveBuff,
	enemies []BattleEnemyCombatant,
	hitThisRound *map[int32]bool,
	targetEnemyIDs []int32,
	isGroup bool,
) (firstTargetID int32, visual int32, skillName string, effects []BattleEffect, triggered bool) {
	if casterPlayer == nil || len(targetEnemyIDs) == 0 || len(enemies) == 0 || hitThisRound == nil {
		return 0, 0, "", nil, false
	}
	ok, rate, atkRate, flatBonus, fName, fLvl, fVis := resolveEffectiveAttackFollowUpSpec(casterPlayer, nil, casterBuffs)
	if !ok {
		return 0, 0, "", nil, false
	}

	isHit := func(id int32) bool {
		return *hitThisRound != nil && (*hitThisRound)[id]
	}
	collectEligible := func() []*BattleEnemyCombatant {
		var out []*BattleEnemyCombatant
		for i := range enemies {
			if enemies[i].HP > 0 && !isHit(enemies[i].ID) {
				out = append(out, &enemies[i])
			}
		}
		return out
	}
	findExactLiving := func(id int32) *BattleEnemyCombatant {
		for i := range enemies {
			if enemies[i].ID == id && enemies[i].HP > 0 {
				return &enemies[i]
			}
		}
		return nil
	}
	strikeEnemy := func(enemy *BattleEnemyCombatant) {
		if enemy == nil {
			return
		}
		if *hitThisRound == nil {
			*hitThisRound = make(map[int32]bool)
		}
		(*hitThisRound)[enemy.ID] = true
		enemyStats := buildEnemyConfigBattleStats(*enemy, false)
		player.ApplyFabaoRandomAttackModifiers(&enemyStats, casterPlayer, false, false, isBackRowBattlePos(enemy.Position))
		fHit := config.ResolveDamageHit(casterStats, enemyStats, config.CounterAttackSpec(atkRate, flatBonus, int32(fLvl)))
		if fHit.IsDodged {
			effects = append(effects, textBattleEffect(enemy.ID, "闪避"))
		} else {
			effects = append(effects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, fHit.Amount, &enemy.Buffs)...)
		}
		if firstTargetID == 0 {
			firstTargetID = enemy.ID
		}
	}

	runFollowUpTargetLoop(
		len(targetEnemyIDs),
		isGroup,
		rate,
		collectEligible,
		func(idx int) (*BattleEnemyCombatant, bool, bool) {
			enemy := findExactLiving(targetEnemyIDs[idx])
			if enemy == nil {
				return nil, false, false
			}
			return enemy, true, isHit(enemy.ID)
		},
		strikeEnemy,
	)

	if len(effects) == 0 || firstTargetID == 0 {
		return 0, 0, "", nil, false
	}
	return firstTargetID, fVis, fName, effects, true
}

// executePvEPetEnemySkill 结算单人战与组队战中宠物对敌方怪物的进攻技能（如毒牙）
func executePvEPetEnemySkill(
	pet *battlePetCombatant,
	logic *config.SkillLogic,
	requestedTargetID int32,
	enemies []BattleEnemyCombatant,
) (actionTarget, attackerEff, targetEff int32, effects []BattleEffect, noLivingEnemy bool) {
	if pet == nil || logic == nil {
		return 0, 0, 0, nil, false
	}
	isMagical := logic.Formula.EffectType == config.EffectTypeMagicalDamage
	caster := buildPetConfigBattleStats(pet, isMagical)
	var candidates []config.BattleStats
	var primaryEnemy *BattleEnemyCombatant
	var firstLiving *BattleEnemyCombatant
	for i := range enemies {
		if enemies[i].HP <= 0 {
			continue
		}
		if firstLiving == nil {
			firstLiving = &enemies[i]
		}
		if enemies[i].ID == requestedTargetID {
			primaryEnemy = &enemies[i]
		}
		candidates = append(candidates, buildEnemyConfigBattleStats(enemies[i], isMagical))
	}
	if primaryEnemy == nil {
		primaryEnemy = firstLiving
	}
	if primaryEnemy == nil {
		return 0, 0, 0, nil, true
	}

	pet.MP -= logic.CostMP
	if pet.MP < 0 {
		pet.MP = 0
	}
	plan := logic.Execute(caster, 1, primaryEnemy.ID, candidates)
	if mpEff, ok := resourceBattleEffect(pet.ID, "MP", logic.CostMP); ok {
		effects = append(effects, mpEff)
	}
	dotBuff, hasDot := buildSkillDotBuff(logic, 1)
	for _, hit := range plan.Hits {
		var te *BattleEnemyCombatant
		for i := range enemies {
			if enemies[i].ID == hit.TargetID && enemies[i].HP > 0 {
				te = &enemies[i]
				break
			}
		}
		if te == nil {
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
	actionTarget = primaryEnemy.ID
	if len(plan.Hits) > 0 {
		actionTarget = plan.Hits[0].TargetID
	}
	return actionTarget, plan.AttackerEffect, plan.TargetEffect, effects, false
}

// combatantRoundTickUnit 参与回合初与回合末状态及冷却结算的角色与宠物单元引用
type combatantRoundTickUnit struct {
	UnitID       int32
	HP           *int32
	MaxHP        int32
	MP           *int32
	MaxMP        int32
	Buffs        *[]ActiveBuff
	Cooldowns    map[int32]*skillCooldownState
	FabaoEffect  *fabaoEffectState
	EquipEffects battleEquipEffects
	GodBlessUsed *bool
	Pet                *battlePetCombatant
	MinDotDamage       int32
	PoisonDamageReduce int32
}

// tickCombatantUnitStartOfRound 结算单个友方或切磋参战角色及其宠物的回合初状态效果
func tickCombatantUnitStartOfRound(u combatantRoundTickUnit) (effects []BattleEffect, playerDiedNow bool) {
	if u.HP != nil && *u.HP > 0 && u.Buffs != nil && len(*u.Buffs) > 0 {
		prevHP := *u.HP
		effects = append(effects, tickBuffsStartOfRound(u.Buffs, buffTickOptions{
			UnitID:             u.UnitID,
			HP:                 u.HP,
			MaxHP:              u.MaxHP,
			MP:                 u.MP,
			MaxMP:              u.MaxMP,
			MinDotDamage:       u.MinDotDamage,
			PoisonDamageReduce: u.PoisonDamageReduce,
			AllowTypedRegen:    true,
			EquipEffects:       u.EquipEffects,
			GodBlessUsed:       u.GodBlessUsed,
		})...)
		if prevHP > 0 && *u.HP <= 0 {
			playerDiedNow = true
		}
	}
	if u.Pet != nil && u.Pet.HP > 0 && len(u.Pet.Buffs) > 0 {
		effects = append(effects, tickBuffsStartOfRound(&u.Pet.Buffs, buffTickOptions{
			UnitID:          u.Pet.ID,
			HP:              &u.Pet.HP,
			MaxHP:           u.Pet.MaxHP,
			MP:              &u.Pet.MP,
			MaxMP:           u.Pet.MaxMP,
			MinDotDamage:    u.MinDotDamage,
			AllowTypedRegen: true,
		})...)
	}
	return effects, playerDiedNow
}

// tickEnemiesStartOfRound 结算敌方怪物列表的回合初持续伤害状态
func tickEnemiesStartOfRound(enemies []BattleEnemyCombatant) []BattleEffect {
	var effects []BattleEffect
	for i := range enemies {
		if enemies[i].HP <= 0 || len(enemies[i].Buffs) == 0 {
			continue
		}
		effects = append(effects, tickBuffsStartOfRound(&enemies[i].Buffs, buffTickOptions{
			UnitID:          enemies[i].ID,
			HP:              &enemies[i].HP,
			MaxHP:           enemies[i].MaxHP,
			SkipEffectRegen: true,
		})...)
	}
	return effects
}

// tickCombatantUnitEndOfRound 结算单个参战角色及其宠物的回合末法宝衰减、状态跳秒与技能冷却扣减
func tickCombatantUnitEndOfRound(u combatantRoundTickUnit, cdBeforeBuff bool) (tickEffects []BattleEffect, cdEffects []BattleEffect, playerDiedNow bool) {
	if u.FabaoEffect != nil {
		tickFabaoEffectEndOfRound(u.FabaoEffect)
	}
	if u.HP != nil && *u.HP > 0 {
		if cdBeforeBuff {
			cdEffects = append(cdEffects, tickSkillCooldownsEndOfRound(u.UnitID, u.Cooldowns)...)
		}
		if u.Buffs != nil && len(*u.Buffs) > 0 {
			prevHP := *u.HP
			tickEffects = append(tickEffects, tickBuffsEndOfRound(u.Buffs, buffTickOptions{
				UnitID:          u.UnitID,
				HP:              u.HP,
				MaxHP:           u.MaxHP,
				MP:              u.MP,
				MaxMP:           u.MaxMP,
				MinDotDamage:    u.MinDotDamage,
				AllowTypedRegen: true,
				EquipEffects:    u.EquipEffects,
				GodBlessUsed:    u.GodBlessUsed,
			})...)
			if prevHP > 0 && *u.HP <= 0 {
				playerDiedNow = true
			}
		}
	}
	if u.Pet != nil && u.Pet.HP > 0 {
		if len(u.Pet.Buffs) > 0 {
			tickEffects = append(tickEffects, tickBuffsEndOfRound(&u.Pet.Buffs, buffTickOptions{
				UnitID:          u.Pet.ID,
				HP:              &u.Pet.HP,
				MaxHP:           u.Pet.MaxHP,
				MP:              &u.Pet.MP,
				MaxMP:           u.Pet.MaxMP,
				MinDotDamage:    u.MinDotDamage,
				AllowTypedRegen: true,
			})...)
		}
		cdEffects = append(cdEffects, tickSkillCooldownsEndOfRound(u.Pet.ID, u.Pet.Cooldowns)...)
	}
	if !cdBeforeBuff && u.HP != nil && *u.HP > 0 {
		cdEffects = append(cdEffects, tickSkillCooldownsEndOfRound(u.UnitID, u.Cooldowns)...)
	}
	return tickEffects, cdEffects, playerDiedNow
}

// tickEnemiesEndOfRound 结算敌方怪物列表的回合末状态扣减
func tickEnemiesEndOfRound(enemies []BattleEnemyCombatant) []BattleEffect {
	var effects []BattleEffect
	for i := range enemies {
		if enemies[i].HP <= 0 || len(enemies[i].Buffs) == 0 {
			continue
		}
		effects = append(effects, tickBuffsEndOfRound(&enemies[i].Buffs, buffTickOptions{
			UnitID:          enemies[i].ID,
			HP:              &enemies[i].HP,
			MaxHP:           enemies[i].MaxHP,
			SkipEffectRegen: true,
		})...)
	}
	return effects
}

// toggleCampMember 参与常驻开关技同步的同阵营成员引用
type toggleCampMember struct {
	UnitID       int32
	HP           *int32
	MaxHP        int32
	MP           *int32
	MaxMP        int32
	Buffs        *[]ActiveBuff
	EquipEffects battleEquipEffects
	Pet          *battlePetCombatant
}

// buildCampToggleApplyEffects 先清理同源旧常驻增益，再按全队或个人范围挂载新常驻开关技与即时回蓝效果
func buildCampToggleApplyEffects(
	sourceID int32,
	logic *config.SkillLogic,
	ab ActiveBuff,
	self toggleCampMember,
	camp []toggleCampMember,
) []BattleEffect {
	introEffects := buildCampToggleClearEffects(sourceID, camp)
	if isTeamWideToggleLogic(logic) {
		for _, target := range camp {
			if target.HP != nil && *target.HP > 0 {
				introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(target.UnitID, sourceID, target.HP, target.MaxHP, target.Buffs, &ab, false)...)
				introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(target.UnitID, *target.HP, target.MP, target.MaxMP, []ActiveBuff{ab}, target.EquipEffects)...)
			}
			if target.Pet != nil && target.Pet.HP > 0 {
				introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(target.Pet.ID, sourceID, &target.Pet.HP, target.Pet.MaxHP, &target.Pet.Buffs, &ab, false)...)
				introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(target.Pet.ID, target.Pet.HP, &target.Pet.MP, target.Pet.MaxMP, []ActiveBuff{ab}, battleEquipEffects{})...)
			}
		}
		return introEffects
	}
	if self.HP != nil {
		introEffects = append(introEffects, applyOrClearToggleBuffWithMaxHP(self.UnitID, sourceID, self.HP, self.MaxHP, self.Buffs, &ab, false)...)
		introEffects = append(introEffects, collectStartOfRoundManaRegenEffects(self.UnitID, *self.HP, self.MP, self.MaxMP, []ActiveBuff{ab}, self.EquipEffects)...)
	}
	return introEffects
}

// buildCampToggleClearEffects 清除指定施法者在同阵营全体角色与宠物身上挂载的常驻开关技效果
func buildCampToggleClearEffects(sourceID int32, camp []toggleCampMember) []BattleEffect {
	var clearEffects []BattleEffect
	for _, target := range camp {
		if target.HP != nil && target.Buffs != nil {
			clearEffects = append(clearEffects, applyOrClearToggleBuffWithMaxHP(target.UnitID, sourceID, target.HP, target.MaxHP, target.Buffs, nil, false)...)
		}
		if target.Pet != nil {
			clearEffects = append(clearEffects, applyOrClearToggleBuffWithMaxHP(target.Pet.ID, sourceID, &target.Pet.HP, target.Pet.MaxHP, &target.Pet.Buffs, nil, false)...)
		}
	}
	return clearEffects
}

// reviveCandidateSlot 参与自动复活目标优先级挑选的友方单位快照
type reviveCandidateSlot struct {
	PlayerID int32
	PlayerHP int32
	PetID    int32
	HasPet   bool
	PetHP    int32
}

// pickPetAutoReviveTargetID 宠物自动复活优先拉起倒地主人，其次其他倒地队友与宠物，全员存活时回退主人
func pickPetAutoReviveTargetID(ownerID int32, ownerDead bool, allies []reviveCandidateSlot) int32 {
	if ownerDead {
		return ownerID
	}
	for _, ally := range allies {
		if ally.PlayerID != ownerID && ally.PlayerHP <= 0 {
			return ally.PlayerID
		}
	}
	for _, ally := range allies {
		if ally.HasPet && ally.PetHP <= 0 {
			return ally.PetID
		}
	}
	return ownerID
}

// pickPlayerAutoReviveTargetID 角色自动复活优先拉起倒地友方角色，其次自身倒地宠物与其他倒地宠物，全员存活时回退自身
func pickPlayerAutoReviveTargetID(casterID int32, casterPet *battlePetCombatant, allies []reviveCandidateSlot) int32 {
	for _, ally := range allies {
		if ally.PlayerHP <= 0 {
			return ally.PlayerID
		}
	}
	if casterPet != nil && casterPet.HP <= 0 {
		return casterPet.ID
	}
	for _, ally := range allies {
		if ally.HasPet && ally.PetHP <= 0 {
			return ally.PetID
		}
	}
	return casterID
}

// pveActionHitsEmitter PvE 动作与多段命中同步发射回调
type pveActionHitsEmitter func(actorID, actionType, hitCount, attackerEff, targetID, targetEff int32, name string, effects ...BattleEffect)

// executePvEMultiHitEnemySkill 统一结算单人战与组队战对敌方单体的连续冲刺多段连击与独立多段技能
func executePvEMultiHitEnemySkill(
	casterPlayer *player.Player,
	casterID int32,
	caster config.BattleStats,
	casterBuffs *[]ActiveBuff,
	cooldowns *map[int32]*skillCooldownState,
	fabaoCastCounts *map[int32]int32,
	fabaoEffect *fabaoEffectState,
	enemy *BattleEnemyCombatant,
	logic *config.SkillLogic,
	skillName string,
	skillLevel int16,
	isMagical bool,
	costHP, costMP int32,
	onStepSync func(),
	emit pveActionHitsEmitter,
) (landedTargets []int32) {
	if enemy == nil || logic == nil || emit == nil {
		return nil
	}
	if logic.ContinuousMeleeCombo {
		steps := make([][]BattleEffect, 0, len(logic.HitRates))
		for hitIdx := range logic.HitRates {
			if enemy.HP <= 0 {
				break
			}
			targetStats := buildEnemyConfigBattleStats(*enemy, isMagical)
			player.ApplyFabaoRandomAttackModifiers(&targetStats, casterPlayer, isMagical, false, isBackRowBattlePos(enemy.Position))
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
		if onStepSync != nil {
			onStepSync()
		}
		applySkillCooldown(cooldowns, logic)
		recordFabaoSkillCast(fabaoCastCounts, fabaoEffect, logic)

		var costEffects []BattleEffect
		hpEff, hasHP := resourceBattleEffect(casterID, "HP", costHP)
		mpEff, hasMP := resourceBattleEffect(casterID, "MP", costMP)
		if hasHP || hasMP {
			costEffects = append(costEffects, battleBusyUnlockEffect(casterID))
			if hasHP {
				costEffects = append(costEffects, hpEff)
			}
			if hasMP {
				costEffects = append(costEffects, mpEff)
			}
			appendSkillCooldownApplyEffect(&costEffects, casterID, logic)
			emit(casterID, battleActionClientFloat, 0, 0, 0, 0, skillName, costEffects...)
		}
		if len(steps) > 0 {
			if len(landedTargets) > 0 && enemy.HP > 0 && logic.Buff != nil && logic.Buff.BuffType == config.BuffTypeDotDamage {
				var dotBuff ActiveBuff
				var hasDot bool
				var poisonBonus int32
				if casterPlayer != nil {
					poisonBonus = casterPlayer.TotalStats.PoisonDamageBonus
				}
				if logic.Buff.DotUsesCasterMagicDamage {
					casterSnap := capturePlayerCombatantStats(casterPlayer, casterID)
					dotBuff, hasDot = buildCasterMagicDotBuff(casterSnap, *casterBuffs, buildEnemyConfigBattleStats(*enemy, true), nil, logic, skillLevel)
				} else {
					dotBuff, hasDot = buildSkillDotBuffWithBonus(logic, int32(skillLevel), poisonBonus)
				}
				if hasDot {
					steps[len(steps)-1] = append(steps[len(steps)-1], applyStackableDotBuffWithVisual(enemy.ID, &enemy.Buffs, dotBuff))
				}
			}
			if !hasHP && !hasMP {
				appendSkillCooldownApplyEffect(&steps[0], casterID, logic)
			}
			emitContinuousComboWaves(casterID, enemy.ID, skillName, steps, logic.ContinuousMeleeComboWaveSize, emit)
		}
		var postEffects []BattleEffect
		if restEff, ok := applyRestAfterCastIfNeeded(casterBuffs, casterID, logic, int32(skillLevel)); ok {
			postEffects = append(postEffects, restEff)
		}
		if logic.ConsumesShadowStep {
			if clearEff, ok := consumeShadowStepBuff(casterID, casterBuffs); ok {
				postEffects = append(postEffects, clearEff)
			}
		}
		if len(postEffects) > 0 {
			label := "休息"
			if logic.RestAfterCastTurns <= 0 {
				label = skillName
			}
			emit(casterID, battleActionClientFloat, 0, 0, 0, 0, label, postEffects...)
		}
		return landedTargets
	}

	hitsExecuted := 0
	for hitIdx := range logic.HitRates {
		if enemy.HP <= 0 {
			break
		}
		hitsExecuted++
		targetStats := buildEnemyConfigBattleStats(*enemy, isMagical)
		player.ApplyFabaoRandomAttackModifiers(&targetStats, casterPlayer, isMagical, false, isBackRowBattlePos(enemy.Position))
		hit, stepTargetEffect := calcMultiHitStepDamage(logic, hitIdx, caster, targetStats, int32(skillLevel))
		var stepEffects []BattleEffect
		if hit.IsDodged {
			stepEffects = append(stepEffects, textBattleEffect(enemy.ID, "闪避"))
		} else {
			landedTargets = append(landedTargets, enemy.ID)
			stepEffects = append(stepEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, hit.Amount, &enemy.Buffs)...)
		}
		if hitIdx == 0 {
			if hpEff, ok := resourceBattleEffect(casterID, "HP", costHP); ok {
				stepEffects = append(stepEffects, hpEff)
			}
			if mpEff, ok := resourceBattleEffect(casterID, "MP", costMP); ok {
				stepEffects = append(stepEffects, mpEff)
			}
			applySkillCooldown(cooldowns, logic)
			appendSkillCooldownApplyEffect(&stepEffects, casterID, logic)
			recordFabaoSkillCast(fabaoCastCounts, fabaoEffect, logic)
		}
		if hitIdx == len(logic.HitRates)-1 && hitsExecuted == len(logic.HitRates) {
			if fatigueEff, ok := applyPostCastSelfDebuff(casterBuffs, casterID, logic, int32(skillLevel)); ok {
				stepEffects = append(stepEffects, fatigueEff)
			}
		}
		if hitIdx == len(logic.HitRates)-1 || enemy.HP <= 0 {
			if len(landedTargets) > 0 && enemy.HP > 0 && logic.Buff != nil && logic.Buff.BuffType == config.BuffTypeDotDamage {
				var dotBuff ActiveBuff
				var hasDot bool
				var poisonBonus int32
				if casterPlayer != nil {
					poisonBonus = casterPlayer.TotalStats.PoisonDamageBonus
				}
				if logic.Buff.DotUsesCasterMagicDamage {
					casterSnap := capturePlayerCombatantStats(casterPlayer, casterID)
					dotBuff, hasDot = buildCasterMagicDotBuff(casterSnap, *casterBuffs, buildEnemyConfigBattleStats(*enemy, true), nil, logic, skillLevel)
				} else {
					dotBuff, hasDot = buildSkillDotBuffWithBonus(logic, int32(skillLevel), poisonBonus)
				}
				if hasDot {
					stepEffects = append(stepEffects, applyStackableDotBuffWithVisual(enemy.ID, &enemy.Buffs, dotBuff))
				}
			}
			if restEff, ok := applyRestAfterCastIfNeeded(casterBuffs, casterID, logic, int32(skillLevel)); ok {
				stepEffects = append(stepEffects, restEff)
			}
			if logic.ConsumesShadowStep {
				if clearEff, ok := consumeShadowStepBuff(casterID, casterBuffs); ok {
					stepEffects = append(stepEffects, clearEff)
				}
			}
		}
		if onStepSync != nil {
			onStepSync()
		}
		emit(casterID, battleActionSkill, 0, logic.ClientAttackerEffect(), enemy.ID, stepTargetEffect, skillName, stepEffects...)
	}
	return landedTargets
}

// applyPvEEnemyHitDamage 结算 PvE 技能单次命中敌方怪物的伤害、最大生命削减与正面状态随机驱散
func applyPvEEnemyHitDamage(
	effects *[]BattleEffect,
	enemies []BattleEnemyCombatant,
	logic *config.SkillLogic,
	casterID int32,
	skillLevel int32,
	hit config.SkillHitResult,
) {
	if effects == nil || logic == nil || logic.Formula.EffectType == 0 {
		return
	}
	for i := range enemies {
		if enemies[i].ID == hit.TargetID && enemies[i].HP > 0 {
			*effects = append(*effects, applyBattleDamageToHPWithBuffs(hit.TargetID, &enemies[i].HP, hit.Amount, &enemies[i].Buffs)...)
			applyPostHitMaxHPWeaken(logic, casterID, enemies[i].ID, &enemies[i].HP, enemies[i].MaxHP, &enemies[i].Buffs, skillLevel, effects)
			if dispEff, ok := tryDispelPositiveBuffOnHit(logic, enemies[i].ID, enemies[i].HP, &enemies[i].Buffs); ok {
				*effects = append(*effects, dispEff)
			}
			return
		}
	}
}

// tryApplyPvEEnemySkillDebuffs 结算对敌方怪物施加的控制或减益状态（冰冻、昏睡、持续掉血、减速、破防）
func tryApplyPvEEnemySkillDebuffs(
	logic *config.SkillLogic,
	skillName string,
	skillLevel int16,
	hits []config.SkillHitResult,
	dodgedTargets map[int32]bool,
	enemies []BattleEnemyCombatant,
	casterSealHit int16,
	casterPoisonBonus int32,
) (effects []BattleEffect, handled bool) {
	if logic == nil || logic.Buff == nil || logic.Scope != config.SkillScopeEnemy {
		return nil, false
	}
	findEnemy := func(id int32) *BattleEnemyCombatant {
		for i := range enemies {
			if enemies[i].ID == id {
				return &enemies[i]
			}
		}
		return nil
	}

	switch logic.Buff.BuffType {
	case config.BuffTypeFreeze:
		for _, hit := range hits {
			var curseResist int16
			var targetBuffs *[]ActiveBuff
			if ep := findEnemy(hit.TargetID); ep != nil {
				curseResist = ep.CurseResist
				targetBuffs = &ep.Buffs
			}
			effects = append(effects, applyFreezeBuffToTargetWithMastery(hit.TargetID, targetBuffs, casterSealHit, curseResist, 0, logic, skillName, skillLevel))
		}
		return effects, true

	case config.BuffTypeSleep:
		for _, hit := range hits {
			var curseResist int16
			var targetBuffs *[]ActiveBuff
			if ep := findEnemy(hit.TargetID); ep != nil {
				curseResist = ep.CurseResist
				targetBuffs = &ep.Buffs
			}
			effects = append(effects, applySleepBuffToTargetWithMastery(hit.TargetID, targetBuffs, casterSealHit, curseResist, 0, logic, skillName, skillLevel))
		}
		return effects, true

	case config.BuffTypeDotDamage:
		if dotBuff, ok := buildSkillDotBuffWithBonus(logic, int32(skillLevel), casterPoisonBonus); ok {
			for _, hit := range hits {
				if dodgedTargets[hit.TargetID] {
					continue
				}
				if ep := findEnemy(hit.TargetID); ep != nil && ep.HP > 0 {
					effects = append(effects, applyStackableDotBuffWithVisual(hit.TargetID, &ep.Buffs, dotBuff))
				}
			}
		}
		return effects, true

	case config.BuffTypeSpeedMod:
		for _, hit := range hits {
			if dodgedTargets[hit.TargetID] {
				continue
			}
			if ep := findEnemy(hit.TargetID); ep != nil && ep.HP > 0 {
				if spdEff, ok := applySpeedDebuffToTarget(hit.TargetID, &ep.Buffs, logic, skillName, skillLevel); ok {
					effects = append(effects, spdEff)
				}
			}
		}
		return effects, true

	case config.BuffTypeDefenseMod:
		for _, hit := range hits {
			if dodgedTargets[hit.TargetID] {
				continue
			}
			if ep := findEnemy(hit.TargetID); ep != nil && ep.HP > 0 {
				if defEff, ok := applyDefenseDebuffToTarget(hit.TargetID, &ep.Buffs, logic, skillName, skillLevel); ok {
					effects = append(effects, defEff)
				}
			}
		}
		return effects, true
	}
	return nil, false
}
