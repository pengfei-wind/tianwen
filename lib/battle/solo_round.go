package battle

import (
	"tw_wind/config"
	"tw_wind/lib/player"
)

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
	var parrySpec parryCounterSpec
	playerParried := false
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
			applyPostHitMaxHPWeaken(logic, enemy.ID, b.pet.ID, &b.pet.HP, b.pet.MaxHP, &b.pet.Buffs, 1, &effects)
			if dispEff, ok := tryDispelPositiveBuffOnHit(logic, b.pet.ID, b.pet.HP, &b.pet.Buffs); ok {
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

		if spec, ok := tryRollSkillParry(logic, p, nil, b.playerBuffs, p.HP); ok {
			playerParried = true
			parrySpec = spec
			effects = append(effects, textBattleEffect(b.playerUnitID, "招架"))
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
		applyPostHitMaxHPWeaken(logic, enemy.ID, b.playerUnitID, &p.HP, p.TotalStats.MaxHP, &b.playerBuffs, 1, &effects)
		if dispEff, ok := tryDispelPositiveBuffOnHit(logic, b.playerUnitID, p.HP, &b.playerBuffs); ok {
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
	if playerParried && p.HP > 0 && enemy.HP > 0 && !isIncapacitatedBuffs(b.playerBuffs) {
		if e.emitSoloParryCounterLocked(s, enemy, parrySpec) {
			return BattleOutcomeVictory
		}
	}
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
	tickEffects, cdTickEffects, diedNow := tickCombatantUnitEndOfRound(combatantRoundTickUnit{
		UnitID:       b.playerUnitID,
		HP:           &p.HP,
		MaxHP:        p.TotalStats.MaxHP,
		MP:           &p.MP,
		MaxMP:        p.TotalStats.MaxMP,
		Buffs:        &b.playerBuffs,
		Cooldowns:    b.cooldowns,
		FabaoEffect:  &b.fabaoEffect,
		EquipEffects: player.CollectPlayerEquipEffects(p),
		GodBlessUsed: &b.godBlessUsed,
		Pet:          b.pet,
	}, false)
	if diedNow {
		b.markAutoRestoreOnDeath()
	}
	tickEffects = append(tickEffects, tickEnemiesEndOfRound(b.enemies)...)
	if len(tickEffects) > 0 {
		tickEffects = append(tickEffects, cdTickEffects...)
		b.syncPrimaryEnemy()
		e.sendBattleActionWithEffects(s, b.playerUnitID, battleActionClientInstant, 0, 0, 0, "状态结算", tickEffects...)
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

func (e *Env) runSoloEnemyActionLocked(s Session, enemy *BattleEnemyCombatant, playerDefending bool) int8 {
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
		if enemyLogic := config.GetSkillLogic(skillName); enemyLogic != nil {
			if blocked, _ := isSkillSealedByBuffs(enemy.Buffs, enemyLogic); !blocked {
				if enemyLogic.Scope == config.SkillScopeAlly && enemyLogic.Formula.EffectType == config.EffectTypeHealHP {
					if primaryID, healEffs := resolveEnemyAllyHeal(b.enemies, enemy, enemyLogic); len(healEffs) > 0 {
						b.syncPrimaryEnemy()
						e.sendBattleActionWithEffects(s,
							enemy.ID,
							battleActionSkill,
							enemyLogic.ClientAttackerEffect(),
							primaryID,
							enemyLogic.Visuals.TargetEffect,
							enemyLogic.Name,
							healEffs...,
						)
						return BattleOutcomeContinue
					}
				}
				if enemyLogic.Scope == config.SkillScopeEnemy && enemyLogic.Formula.EffectType != 0 && len(enemyLogic.HitRates) <= 1 {
					return e.executeEnemySkillInSoloBattle(s, enemy, enemyLogic, playerDefending)
				}
			}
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
	var parrySpec parryCounterSpec
	playerParried := false
	if hit.IsDodged {
		effects = append(effects, textBattleEffect(b.playerUnitID, "闪避"))
	} else if spec, ok := tryRollParry(p, nil, b.playerBuffs, p.HP); ok {
		playerParried = true
		parrySpec = spec
		effects = append(effects, textBattleEffect(b.playerUnitID, "招架"))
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

	if playerParried && p.HP > 0 && enemy.HP > 0 && !isIncapacitatedBuffs(b.playerBuffs) {
		if e.emitSoloParryCounterLocked(s, enemy, parrySpec) {
			return BattleOutcomeVictory
		}
	}
	if !hit.IsDodged && !playerParried && p.HP > 0 && !isIncapacitatedBuffs(b.playerBuffs) {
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

func (e *Env) emitSoloParryCounterLocked(s Session, enemy *BattleEnemyCombatant, spec parryCounterSpec) bool {
	b := s.BattleState().Battle
	p := s.Player()
	if b == nil || p == nil || enemy == nil || enemy.HP <= 0 || p.HP <= 0 {
		return b != nil && b.allEnemiesDead()
	}
	playerSnap := capturePlayerCombatantStats(p, b.playerUnitID)
	caster := buildConfigBattleStats(playerSnap, b.playerBuffs, true)
	applySkillElementBonusToCaster(&caster, playerSnap, spec.Element)
	enemyStats := buildEnemyConfigBattleStats(*enemy, true)
	cHit := config.ResolveDamageHit(caster, enemyStats, config.MagicCounterAttackSpec(spec.AtkRate, spec.FlatBonus, int32(spec.SkillLevel)))
	var cEffects []BattleEffect
	if cHit.IsDodged {
		cEffects = append(cEffects, textBattleEffect(enemy.ID, "闪避"))
	} else {
		cEffects = append(cEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, cHit.Amount, &enemy.Buffs)...)
	}
	b.syncPrimaryEnemy()
	e.sendBattleActionWithEffects(s,
		b.playerUnitID,
		battleActionSkill,
		0,
		enemy.ID,
		spec.TargetEffect,
		spec.SkillName,
		cEffects...,
	)
	return b.allEnemiesDead()
}

func (e *Env) buildSoloRevivedPlayerCmdLocked(s Session) (BattleCommand, bool) {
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
		if b.autoCmd != nil && b.autoCmd.Action == battleActionDefend {
			cmd.Action = battleActionDefend
			cmd.TargetID = b.playerUnitID
			cmd.TargetPosition = 1
			return cmd, true
		}
		if b.autoCmd != nil && (b.autoCmd.Action == battleActionNormal || b.autoCmd.Action == battleActionSkill) {
			cmd = *b.autoCmd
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

func (e *Env) buildSoloRevivedPetCmdLocked(s Session) (BattleCommand, bool) {
	b := s.BattleState().Battle
	if b == nil || b.pet == nil {
		return BattleCommand{}, false
	}
	enemy := b.firstLivingEnemy()
	if enemy == nil {
		return BattleCommand{}, false
	}
	cmd := BattleCommand{
		Action:         battleActionNormal,
		Side:           int8(b.round),
		ActorID:        b.pet.ID,
		ActorPosition:  2,
		TargetID:       enemy.ID,
		TargetPosition: 4,
		Confirmed:      1,
	}
	if b.autoBattle && b.autoPetCmd != nil && b.autoPetCmd.Action == battleActionDefend {
		cmd.Action = battleActionDefend
		cmd.TargetID = b.pet.ID
		cmd.TargetPosition = 2
		return cmd, true
	}
	if b.autoBattle && b.autoPetCmd != nil && b.autoPetCmd.Action == battleActionSkill && b.autoPetCmd.SkillID > 0 {
		if logic := config.GetPetSkillLogicByID(b.autoPetCmd.SkillID); logic != nil && config.PetOwnsSkill(b.pet.ModelID, logic.ClientID) {
			cmd = *b.autoPetCmd
			cmd.Side = int8(b.round)
			cmd.ActorID = b.pet.ID
			cmd.ActorPosition = 2
			cmd.Manual = false
			cmd.Legacy = false
			if logic.Scope == config.SkillScopeEnemy {
				cmd.TargetID = enemy.ID
				cmd.TargetPosition = 4
			}
		}
	}
	return cmd, true
}

// tickSoloRoundStartBuffsLocked 在回合最开始优先结算持续回血与持续伤害
func (e *Env) tickSoloRoundStartBuffsLocked(s Session) {
	b := s.BattleState().Battle
	p := s.Player()
	if b == nil || p == nil {
		return
	}
	startEffects, diedNow := tickCombatantUnitStartOfRound(combatantRoundTickUnit{
		UnitID:       b.playerUnitID,
		HP:           &p.HP,
		MaxHP:        p.TotalStats.MaxHP,
		MP:           &p.MP,
		MaxMP:        p.TotalStats.MaxMP,
		Buffs:        &b.playerBuffs,
		EquipEffects: player.CollectPlayerEquipEffects(p),
		GodBlessUsed:       &b.godBlessUsed,
		Pet:                b.pet,
		PoisonDamageReduce: p.TotalStats.PoisonDamageReduce,
	})
	if diedNow {
		b.markAutoRestoreOnDeath()
	}
	startEffects = append(startEffects, tickEnemiesStartOfRound(b.enemies)...)
	if len(startEffects) > 0 {
		b.syncPrimaryEnemy()
		e.sendBattleActionWithEffects(s, b.playerUnitID, battleActionClientInstant, 0, 0, 0, "状态结算", startEffects...)
	}
}

func (e *Env) completeBattleRound(s Session, playerCmd BattleCommand, petCmd *BattleCommand) {
	if s.BattleState().Battle == nil || !s.BattleState().Battle.active {
		return
	}
	b := s.BattleState().Battle
	b.stopAutoTimer()
	b.stopManualTurnTimer()
	s.Player().State = player.StateExecutingAction
	b.pendingPlayerCmd = nil
	b.pendingPetCmd = nil
	b.roundActionCount = 0
	b.roundSync.reset()
	b.needTurnReopen = false
	b.roundActedUnits = make(map[int32]bool)
	b.playerGuardPet = false
	b.playerDefending = false
	if b.pet != nil {
		b.pet.defending = false
		b.pet.guardTargetID = 0
	}

	e.tickSoloRoundStartBuffsLocked(s)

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
		spGain := applyBattleDefendSPGain(&s.Player().SP, resolvePlayerMaxSP(s.Player()))
		e.sendBattleActionWithEffects(s,
			b.playerUnitID,
			battleActionClientFloat,
			0,
			0,
			0,
			"防御",
			defendBattleEffect(b.playerUnitID, spGain),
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
	roundOutcome := BattleOutcomeContinue
	acted := make([]bool, len(entries))
actionLoop:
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
			b.roundActedUnits[b.playerUnitID] = true
			playerActed = true
			if b.allEnemiesDead() {
				var pLogic *config.SkillLogic
				if playerCmd.Action == battleActionSkill {
					pLogic, _, _ = e.resolveBattleSkill(s, playerCmd)
				}
				if canActAfterEnemiesDead(playerCmd, pLogic) && !isIncapacitatedBuffs(b.playerBuffs) {
					if playerCmd.Action != battleActionSkill || canCastAllySkillPostVictory(pLogic, s.Player().MP, b.cooldowns, b.pet, s.Player(), b.fabaoCastCounts) {
						_, _ = e.executePlayerBattleCommand(s, playerCmd)
					}
				}
				continue
			}
			petWasDead := b.pet != nil && b.pet.HP <= 0
			_, pOutcome := e.executePlayerBattleCommand(s, playerCmd)
			if pOutcome == BattleOutcomeFled {
				roundOutcome = BattleOutcomeFled
				break actionLoop
			}
			if petWasDead && b.pet != nil && b.pet.HP > 0 && !petActed && !b.allEnemiesDead() {
				petActed = true
				b.roundActedUnits[b.pet.ID] = true
				if petEntryIdx >= 0 {
					acted[petEntryIdx] = true
				}
				var revCmd BattleCommand
				ok := false
				if petHasCmd && petCmd != nil {
					revCmd = *petCmd
					ok = true
				} else {
					revCmd, ok = e.buildSoloRevivedPetCmdLocked(s)
				}
				if ok {
					_ = e.executePetBattleCommand(s, &revCmd)
				}
			}
		case 1:
			if b.pet != nil {
				b.roundActedUnits[b.pet.ID] = true
			}
			petActed = true
			if b.allEnemiesDead() {
				if petCmd != nil && !isIncapacitatedBuffs(b.pet.Buffs) && !isCharmedActionActive(b.pet.Buffs) {
					var petLogic *config.SkillLogic
					if petCmd.Action == battleActionSkill {
						petLogic = config.GetPetSkillLogicByID(petCmd.SkillID)
					}
					if canActAfterEnemiesDead(*petCmd, petLogic) {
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
					revCmd, ok = e.buildSoloRevivedPlayerCmdLocked(s)
				}
				if ok {
					_, pOutcome := e.executePlayerBattleCommand(s, revCmd)
					if pOutcome == BattleOutcomeFled {
						roundOutcome = BattleOutcomeFled
						break actionLoop
					}
				}
			}
		case 2:
			b.roundActedUnits[b.enemies[entry.enemyIdx].ID] = true
			_ = e.runSoloEnemyActionLocked(s, &b.enemies[entry.enemyIdx], b.playerDefending)
		}
	}

	outcome := BattleOutcomeContinue
	if roundOutcome == BattleOutcomeFled {
		outcome = BattleOutcomeFled
	} else if b.allEnemiesDead() {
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
