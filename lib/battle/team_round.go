package battle

import (
	"fmt"

	"tw_wind/config"
)

func (tb *TeamBattle) resolveRoundLocked(out *[]battleOutboundPacket) []*teamFighter {
	tb.manualTurnCtrl.stopLocked()
	tb.roundActionCount = 0
	tb.roundSync.reset()
	var roundFledFighters []*teamFighter
	teamFled := false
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
	tb.roundActedUnits = make(map[int32]bool, len(tb.fighters)*2+len(tb.enemies))

	if !tb.allEnemiesDeadLocked() && !tb.allPlayersDeadLocked() {
		// 护卫在回合伤害结算前建立保护关系（支持队友或宠物护卫任一己方存活单位，被冰冻或昏睡跳过）
		for _, f := range tb.activeFightersLocked() {
			if f.hp > 0 && f.pendingCmd != nil && f.pendingCmd.cmd.Action == battleActionGuard {
				fighterActed[f] = true
				tb.roundActedUnits[f.charID] = true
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
					tb.roundActedUnits[f.pet.ID] = true
					f.pendingPetCmd = nil
					tb.emitActionWithEffectsLocked(
						out, f.pet.ID, battleActionClientInstant, 0, 0, 0, incapacitatedActionName(f.pet.Buffs),
						actionMarkerBattleEffect(f.pet.ID),
					)
				} else if isCharmedActionActive(f.pet.Buffs) {
					// 被魅惑的宠物无视主人护卫指令
				} else {
					petActed[f.pet] = true
					tb.roundActedUnits[f.pet.ID] = true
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
				tb.roundActedUnits[f.charID] = true
				spGain := applyBattleDefendSPGain(&f.sp, f.maxSP)
				tb.emitActionWithEffectsLocked(
					out, f.charID, battleActionClientFloat, 0, 0, 0, "防御",
					defendBattleEffect(f.charID, spGain),
				)
				f.pendingCmd = nil
			}
			if f.pet != nil && f.pet.HP > 0 && f.pendingPetCmd != nil && f.pendingPetCmd.cmd.Action == battleActionDefend && !isIncapacitatedBuffs(f.pet.Buffs) && !isCharmedActionActive(f.pet.Buffs) {
				f.pet.defending = true
				petActed[f.pet] = true
				tb.roundActedUnits[f.pet.ID] = true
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
actionLoop:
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
			tb.roundActedUnits[tb.enemies[enemyIdx].ID] = true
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
				if !canActAfterEnemiesDead(sub.cmd, sub.logic) || isIncapacitatedBuffs(f.pet.Buffs) || isCharmedActionActive(f.pet.Buffs) {
					refundSubmittedBattleConsumable(f.session, sub, out)
					continue
				}
				if sub.cmd.Action == battleActionSkill && !canCastAllySkillPostVictory(sub.logic, f.pet.MP, f.pet.Cooldowns, f.pet, nil, nil) {
					continue
				}
			}
			petActed[f.pet] = true
			tb.roundActedUnits[f.pet.ID] = true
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
			if !canActAfterEnemiesDead(sub.cmd, sub.logic) || isIncapacitatedBuffs(f.buffs) {
				refundSubmittedBattleConsumable(f.session, sub, out)
				continue
			}
			if sub.cmd.Action == battleActionSkill && !canCastAllySkillPostVictory(sub.logic, f.mp, f.cooldowns, f.pet, f.player, f.fabaoCastCounts) {
				continue
			}
		}
		fighterActed[f] = true
		tb.roundActedUnits[f.charID] = true
		deadF, deadP := snapshotDeadAllies()
		fledNow := tb.executeFighterCommandLocked(out, f, sub)
		if fledNow {
			if f.charID == tb.leaderID {
				teamFled = true
				break actionLoop
			}
			f.fled = true
			f.clearManualAuto()
			refundSubmittedBattleConsumable(f.session, f.pendingPetCmd, out)
			f.pendingCmd = nil
			f.pendingPetCmd = nil
			if len(tb.activeFightersLocked()) == 0 {
				teamFled = true
				break actionLoop
			}
			if f.session != nil && !f.session.IsClosed() {
				*out = append(*out, battleOutboundPacket{dst: f.session, pkt: newBattleFinishPacket(f.charID)})
			}
			tb.emitAllLocked(out, newBattleUnitFledPacket(f.charID))
			if f.pet != nil {
				tb.emitAllLocked(out, newBattleUnitFledPacket(f.pet.ID))
			}
			roundFledFighters = append(roundFledFighters, f)
			continue
		}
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

	if !teamFled && !tb.allEnemiesDeadLocked() && !tb.allPlayersDeadLocked() {
		tb.tickEndOfTurnBuffsLocked(out)
	}

	outcome := BattleOutcomeContinue
	if teamFled {
		outcome = BattleOutcomeFled
	} else if tb.allEnemiesDeadLocked() {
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
			tb.markAutoRestoreOnDeathLocked(f)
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
	return roundFledFighters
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
	effects, diedNow := applyCombatantPlayerDamage(dmg, playerDamageOptions{
		TargetID:     target.charID,
		HP:           &target.hp,
		MaxHP:        target.maxHP,
		SP:           &target.sp,
		MaxSP:        target.maxSP,
		EquipEffects: target.baseStats.EquipEffects,
		GodBlessUsed: &target.godBlessUsed,
		ApplyLowHP:   applyLowHP,
		GrantHitSP:   grantHitSP,
	}, &target.buffs)
	if diedNow {
		target.diedThisRound = true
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
	return tb.findGuardWithExclusionsLocked(targetID, hitIndex, breakGuardAfterFirst, false, nil)
}

func (tb *TeamBattle) findGuardWithExclusionsLocked(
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
	var parrySpec parryCounterSpec
	anyParried := false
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
		} else if spec, ok := tryRollSkillParry(logic, target.player, nil, target.buffs, target.hp); ok {
			anyParried = true
			parrySpec = spec
			stepEffects = append(stepEffects, textBattleEffect(target.charID, "招架"))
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
	if anyParried && target.hp > 0 && !isIncapacitatedBuffs(target.buffs) {
		if enemy := tb.findEnemyLocked(attackerID); enemy != nil && enemy.HP > 0 {
			tb.emitTeamParryCounterLocked(out, target, enemy, parrySpec)
		}
	}
}

// applyGuardedMultiHitPetLocked 组队战中对宠物目标执行支持护卫挡首段的多段连击
func (tb *TeamBattle) applyGuardedMultiHitPetLocked(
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
	type teamParryEntry struct {
		fighter *teamFighter
		spec    parryCounterSpec
	}
	var parriedFighters []teamParryEntry
	seenParryFighter := make(map[int32]bool)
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
			if spec, ok := tryRollSkillParry(logic, ht.player, nil, ht.buffs, ht.hp); ok {
				effects = append(effects, textBattleEffect(ht.charID, "招架"))
				if !seenParryFighter[ht.charID] {
					seenParryFighter[ht.charID] = true
					parriedFighters = append(parriedFighters, teamParryEntry{fighter: ht, spec: spec})
				}
				continue
			}
			guard, guarded := tb.findGuardWithExclusionsLocked(ht.charID, 0, false, isGroupAttack, hitTargets)
			defendedDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, ht.defending, guarded && guard.hp != nil, false)
			effects = append(effects, tb.applyTeamFighterDamageLocked(ht, defendedDmg, false, true)...)
			recordMagicHit(ht)
			if guarded && guard.hp != nil {
				recordGuardBlock(guard.unitID, ht.charID)
				effects = append(effects, tb.applyTeamGuardDamageLocked(guard, guardDmg)...)
				recordMagicHit(guard.fighter)
			}
			applyPostHitMaxHPWeaken(logic, attackerID, ht.charID, &ht.hp, ht.maxHP, &ht.buffs, 1, &effects)
			if dispEff, ok := tryDispelPositiveBuffOnHit(logic, ht.charID, ht.hp, &ht.buffs); ok {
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
			guard, guarded := tb.findGuardWithExclusionsLocked(hpPet.ID, 0, false, isGroupAttack, hitTargets)
			defendedDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, hpPet.defending, guarded && guard.hp != nil, false)
			effects = append(effects, applyBattleDamageToPetWithBuffs(hpPet, defendedDmg)...)
			if guarded && guard.hp != nil {
				recordGuardBlock(guard.unitID, hpPet.ID)
				effects = append(effects, tb.applyTeamGuardDamageLocked(guard, guardDmg)...)
				recordMagicHit(guard.fighter)
			}
			applyPostHitMaxHPWeaken(logic, attackerID, hpPet.ID, &hpPet.HP, hpPet.MaxHP, &hpPet.Buffs, 1, &effects)
			if dispEff, ok := tryDispelPositiveBuffOnHit(logic, hpPet.ID, hpPet.HP, &hpPet.Buffs); ok {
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
	if len(parriedFighters) > 0 {
		if enemy := tb.findEnemyLocked(attackerID); enemy != nil {
			for _, pe := range parriedFighters {
				if enemy.HP <= 0 {
					break
				}
				if pe.fighter == nil || pe.fighter.hp <= 0 || isIncapacitatedBuffs(pe.fighter.buffs) {
					continue
				}
				tb.emitTeamParryCounterLocked(out, pe.fighter, enemy, pe.spec)
			}
		}
	}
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

func (tb *TeamBattle) emitTeamParryCounterLocked(out *[]battleOutboundPacket, defender *teamFighter, enemy *BattleEnemyCombatant, spec parryCounterSpec) {
	if defender == nil || enemy == nil || defender.hp <= 0 || enemy.HP <= 0 {
		return
	}
	caster := defender.toCombatStats(true)
	applySkillElementBonusToCaster(&caster, defender.baseStats, spec.Element)
	enemyStats := buildEnemyConfigBattleStats(*enemy, true)
	cHit := config.ResolveDamageHit(caster, enemyStats, config.MagicCounterAttackSpec(spec.AtkRate, spec.FlatBonus, int32(spec.SkillLevel)))
	var cEffects []BattleEffect
	if cHit.IsDodged {
		cEffects = append(cEffects, textBattleEffect(enemy.ID, "闪避"))
	} else {
		cEffects = append(cEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, cHit.Amount, &enemy.Buffs)...)
	}
	tb.emitActionWithEffectsLocked(
		out, defender.charID, battleActionSkill, 0, enemy.ID, spec.TargetEffect, spec.SkillName, cEffects...,
	)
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
	effects := applyConsumableRestoreEffects(resolvedID, hpPtr, maxHP, mpPtr, maxMP, targetBuffs, sub.itemHeal, sub.itemMana, sub.itemIsRevive, actorHealRate, targetHealRate)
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

func (tb *TeamBattle) buildReviveCandidateSlotsLocked() []reviveCandidateSlot {
	active := tb.activeFightersLocked()
	slots := make([]reviveCandidateSlot, 0, len(active))
	for _, ally := range active {
		slot := reviveCandidateSlot{PlayerID: ally.charID, PlayerHP: ally.hp}
		if ally.pet != nil {
			slot.HasPet = true
			slot.PetID = ally.pet.ID
			slot.PetHP = ally.pet.HP
		}
		slots = append(slots, slot)
	}
	return slots
}

// pickTeamPetReviveTargetLocked 宠物自动复活优先拉起倒地主人，其次拉起其他倒地队友与宠物，全员存活时治疗主人
func (tb *TeamBattle) pickTeamPetReviveTargetLocked(owner *teamFighter) int32 {
	if owner == nil {
		return 0
	}
	return pickPetAutoReviveTargetID(owner.charID, owner.hp <= 0, tb.buildReviveCandidateSlotsLocked())
}

// pickTeamPlayerReviveTargetLocked 角色自动复活优先拉起倒地队友，其次倒地宠物，全员存活时治疗自身
func (tb *TeamBattle) pickTeamPlayerReviveTargetLocked(caster *teamFighter) int32 {
	if caster == nil {
		return 0
	}
	return pickPlayerAutoReviveTargetID(caster.charID, caster.pet, tb.buildReviveCandidateSlotsLocked())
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
	case battleActionDefend:
		pet.defending = true
		tb.emitActionWithEffectsLocked(
			out, pet.ID, battleActionClientFloat, 0, 0, 0, "防御",
			defendBattleEffect(pet.ID, 0),
		)
		return
	case battleActionGuard:
		targetID := sub.cmd.TargetID
		if targetID == 0 || targetID == pet.ID {
			targetID = owner.charID
		}
		if targetID != pet.ID && tb.isLivingAllyUnitLocked(targetID) {
			pet.guardTargetID = targetID
		}
		return
	case battleActionUseItem:
		tb.applyTeamItemConsumableLocked(out, pet.ID, sub.cmd.TargetID, 0, owner, sub)
		return
	case battleActionSkill:
		if logic := config.GetPetSkillLogicByID(sub.cmd.SkillID); logic != nil {
			if blocked, _ := isSkillSealedByBuffs(pet.Buffs, logic); blocked {
				if owner.session != nil && !owner.session.IsClosed() {
					msg := "宠物处于封法状态，无法使用技能，已改为普通攻击。"
					if isPhysSealedBuffs(pet.Buffs) && logic.Formula.EffectType == config.EffectTypePhysicalDamage {
						msg = "宠物处于物理封印状态，无法使用物理技能，已改为普通攻击。"
					}
					*out = append(*out, battleOutboundPacket{
						dst: owner.session,
						pkt: newSystemNoticePacket(msg),
					})
				}
				tb.executePetNormalAttackLocked(out, pet, sub.cmd.TargetID)
				return
			}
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
				actionTarget, attEff, tgtEff, effects, noEnemy := executePvEPetEnemySkill(pet, logic, sub.cmd.TargetID, tb.enemies)
				if noEnemy {
					return
				}
				tb.emitActionWithEffectsLocked(
					out, pet.ID, battleActionSkill, attEff, actionTarget, tgtEff, logic.Name, effects...,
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
					primaryTargetID = tb.pickTeamPetReviveTargetLocked(owner)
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
			origEffects := effects
			attEff, tgtEff, sendEffects, extraUnlock := prepareSelfCastActionVisual(
				actType, pet.ID, plan.AttackerEffect, plan.TargetEffect, effects, owner.charID, true,
			)
			tb.emitActionWithEffectsLocked(
				out, pet.ID, actType, attEff, actionTarget, tgtEff, logic.Name, sendEffects...,
			)
			if actType == battleActionSkill {
				unlocks := collectSameOwnerUnlockEffects(pet.ID, owner.charID, pet.ID, origEffects)
				if extraUnlock > 0 {
					unlocks = appendUniqueUnlockEffect(unlocks, extraUnlock)
				}
				if len(unlocks) > 0 {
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
