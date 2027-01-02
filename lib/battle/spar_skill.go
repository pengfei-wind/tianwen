package battle

import (
	"fmt"

	"tw_wind/config"
	"tw_wind/lib/player"
	"tw_wind/lib/skill"
)

func (sb *SparBattle) executeSparSkillLocked(out *[]battleOutboundPacket, actor, target *sparFighter, targetPet *battlePetCombatant, sub *battleSubmittedCommand) bool {
	logic := sub.logic
	if logic == nil || logic.ShouldFallbackToNormalAttack() {
		return false
	}
	if blocked, notice := isSkillSealedByBuffs(actor.buffs, logic); blocked {
		if actor.session != nil && !actor.session.IsClosed() {
			*out = append(*out, battleOutboundPacket{
				dst: actor.session,
				pkt: newSystemNoticePacket(notice),
			})
		}
		return false
	}
	if logic.RequiresShadowStep && !hasShadowStepBuff(actor.buffs) {
		if actor.session != nil && !actor.session.IsClosed() {
			*out = append(*out, battleOutboundPacket{
				dst: actor.session,
				pkt: newSystemNoticePacket(fmt.Sprintf("当前未处于残影诀状态，无法施放%s，改用普通攻击。", sub.skillName)),
			})
		}
		return false
	}
	if rem := getSkillCooldownRemaining(actor.cooldowns, logic.ClientID); rem > 0 {
		if actor.session != nil && !actor.session.IsClosed() {
			*out = append(*out, battleOutboundPacket{
				dst: actor.session,
				pkt: newSystemNoticePacket(fmt.Sprintf("技能【%s】尚在冷却中（剩余 %d 回合），改用普通攻击。", sub.skillName, rem)),
			})
		}
		return false
	}
	if blocked, notice := checkFabaoSkillCastLimit(actor.player, actor.fabaoCastCounts, logic); blocked {
		if actor.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: actor.session,
				pkt: newSystemNoticePacket(notice),
			})
		}
		return false
	}
	if logic.TargetOwnPet && (actor.pet == nil || actor.pet.HP <= 0) {
		if actor.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: actor.session,
				pkt: newSystemNoticePacket("当前没有存活的出战宠物，改用普通攻击。"),
			})
		}
		return false
	}
	var charmTargetPet *battlePetCombatant
	if logic.TargetEnemyPet {
		if pOwner, p := sb.findPetByUnitIDLocked(sub.cmd.TargetID); pOwner != nil && pOwner.camp != actor.camp && p != nil && sb.canActPet(pOwner) {
			charmTargetPet = p
		}
		if charmTargetPet == nil {
			if actor.session != nil {
				*out = append(*out, battleOutboundPacket{
					dst: actor.session,
					pkt: newSystemNoticePacket(fmt.Sprintf("%s仅对敌方宠物生效，改用普通攻击。", sub.skillName)),
				})
			}
			return false
		}
	}
	costMP := defaultBattleSkillMPCost
	consumeAllSP := logic.ConsumeAllSP
	if consumeAllSP {
		costMP = 0
		if actor.sp < actor.maxSP {
			if actor.session != nil {
				*out = append(*out, battleOutboundPacket{
					dst: actor.session,
					pkt: newSystemNoticePacket(fmt.Sprintf("怒气不足，无法施放%s，改用普通攻击。", sub.skillName)),
				})
			}
			return false
		}
	} else if logic.CostMaxHPRate > 0 && logic.CostMP == 0 {
		costMP = 0
	} else if skill.IsToggleable(sub.skillName) && logic.CostMP == 0 {
		costMP = 0
	} else if logic.EffectiveCostMP(int32(sub.skillLvl)) > 0 {
		costMP = logic.EffectiveCostMP(int32(sub.skillLvl))
	}
	var costHP int32
	effMaxHP := effectiveBattleMaxHP(actor.maxHP, actor.buffs)
	if logic.CostMaxHPRate > 0 {
		costHP = logic.CalcHPCost(effMaxHP)
	}
	if !logic.MeetsMinHPRequirement(actor.hp, effMaxHP) || (!logic.AllowLowHPCast && costHP > 0 && actor.hp <= costHP) {
		if actor.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: actor.session,
				pkt: newSystemNoticePacket(fmt.Sprintf("气血不足，无法施放%s，改用普通攻击。", sub.skillName)),
			})
		}
		return false
	}
	if actor.mp < costMP {
		return false
	}

	var spentSP int32
	if consumeAllSP {
		spentSP = int32(actor.sp)
		actor.sp = 0
	} else {
		actor.mp -= costMP
	}
	if costHP > 0 {
		if logic.AllowLowHPCast && costHP >= actor.hp {
			costHP = actor.hp - 1
			if costHP < 0 {
				costHP = 0
			}
		}
		actor.hp -= costHP
	}

	isMagical := logic.Formula.EffectType != config.EffectTypePhysicalDamage
	caster := actor.toCombatStats(isMagical)
	caster.DamageBonus += calcSkillDamageBonusFromBuffs(actor.buffs, logic)
	applySkillElementBonusToCaster(&caster, actor.baseStats, logic.Element)

	var candidates []config.BattleStats
	primaryTarget := target
	primaryPet := targetPet
	var primaryID int32
	if logic.TargetOwnPet {
		primaryTarget = nil
		primaryPet = actor.pet
		primaryID = actor.pet.ID
		candidates = append(candidates, buildPetConfigBattleStats(actor.pet, isMagical))
	} else if logic.TargetEnemyPet {
		primaryTarget = nil
		primaryPet = charmTargetPet
		primaryID = charmTargetPet.ID
		candidates = append(candidates, buildPetConfigBattleStats(charmTargetPet, isMagical))
	} else {
		switch logic.Scope {
		case config.SkillScopeSelf:
			primaryTarget = actor
			primaryPet = nil
			primaryID = actor.unitID
			candidates = append(candidates, caster)
		case config.SkillScopeAlly:
			if logic.IsRevive {
				if sub.isAuto || !sub.cmd.Manual {
					primaryTarget, primaryPet = sb.pickSparPlayerReviveTargetLocked(actor)
				} else {
					primaryTarget, primaryPet = sb.resolveAllyReviveTargetLocked(actor, sub.cmd.TargetID)
				}
				if primaryTarget != nil {
					primaryID = primaryTarget.unitID
				} else if primaryPet != nil {
					primaryID = primaryPet.ID
				}
				candidates = append(candidates, caster)
				if actor.pet != nil {
					candidates = append(candidates, buildPetConfigBattleStats(actor.pet, isMagical))
				}
				for _, f := range sb.fighters {
					if f != nil && f.camp == actor.camp && f.unitID != actor.unitID && sb.isActiveFighter(f) {
						candidates = append(candidates, f.toCombatStats(isMagical))
						if f.pet != nil {
							candidates = append(candidates, buildPetConfigBattleStats(f.pet, isMagical))
						}
					}
				}
			} else {
				primaryTarget = sb.firstLivingAllyOrSelfLocked(actor, sub.cmd.TargetID)
				primaryPet = nil
				primaryID = primaryTarget.unitID
				candidates = append(candidates, caster)
				canTargetAllyPet := logic.TargetMode == config.SkillTargetSingle || logic.IsDispel
				includeAllyPets := logic.SelectLowestHPPercent || logic.TargetMode == config.SkillTargetAll || canTargetAllyPet
				if includeAllyPets && sb.canActPet(actor) {
					candidates = append(candidates, buildPetConfigBattleStats(actor.pet, isMagical))
					if canTargetAllyPet && sub.cmd.TargetID == actor.pet.ID {
						primaryTarget = nil
						primaryPet = actor.pet
						primaryID = actor.pet.ID
					}
				}
				for _, f := range sb.fighters {
					if f != nil && f.camp == actor.camp && f.unitID != actor.unitID && sb.canActFighter(f) {
						candidates = append(candidates, f.toCombatStats(isMagical))
					}
					if includeAllyPets && f != nil && f.camp == actor.camp && f.unitID != actor.unitID && sb.canActPet(f) {
						candidates = append(candidates, buildPetConfigBattleStats(f.pet, isMagical))
						if canTargetAllyPet && sub.cmd.TargetID == f.pet.ID {
							primaryTarget = nil
							primaryPet = f.pet
							primaryID = f.pet.ID
						}
					}
				}
			}
		default:
			primaryTarget, primaryPet = sb.resolveEnemyTargetLocked(actor.camp, sub.cmd.TargetID)
			if primaryTarget == nil && primaryPet == nil {
				return false
			}
			if primaryTarget != nil {
				primaryID = primaryTarget.unitID
			} else {
				primaryID = primaryPet.ID
			}
			for _, f := range sb.fighters {
				if f != nil && f.camp != actor.camp && sb.canActFighter(f) {
					cs := f.toCombatStats(isMagical)
					applySkillElementResistToTarget(&cs, f.baseStats, logic.Element)
					player.ApplyFabaoSectModifiers(
						&caster, actor.player, isFabaoEffectActive(actor.fabaoEffect),
						&cs, f.player, isFabaoEffectActive(f.fabaoEffect),
					)
					player.ApplyFabaoRandomAttackModifiers(&cs, actor.player, isMagical, true, isBackRowBattlePos(f.position))
					player.ApplyFabaoRandomDefendModifiers(&cs, f.player, isMagical, true, isBackRowBattlePos(actor.position))
					candidates = append(candidates, cs)
				}
				if f != nil && f.camp != actor.camp && sb.canActPet(f) {
					ps := buildPetConfigBattleStats(f.pet, isMagical)
					applySkillElementResistToTarget(&ps, petCombatantStatsSnap(f.pet), logic.Element)
					player.ApplyFabaoAttackPetModifiers(&ps, actor.player, isFabaoEffectActive(actor.fabaoEffect))
					player.ApplyFabaoRandomAttackModifiers(&ps, actor.player, isMagical, false, isBackRowBattlePos(f.pet.Position))
					candidates = append(candidates, ps)
				}
			}
		}
	}

	skillLevel := sub.skillLvl
	if skillLevel <= 0 {
		skillLevel = 1
	}
	if len(logic.HitRates) > 1 && logic.Scope == config.SkillScopeEnemy {
		if logic.ContinuousMeleeCombo {
			type comboGuardBlock struct {
				guardID  int32
				targetID int32
			}
			var guardBlocks []comboGuardBlock
			seenGuardBlock := make(map[comboGuardBlock]bool)
			var magicTargets []*sparFighter
			seenMagicTarget := make(map[int32]bool)
			steps := make([][]BattleEffect, 0, len(logic.HitRates))
			var landedTargets []sparFollowUpTarget
			var parrySpec parryCounterSpec
			targetParried := false
			for hitIdx := range logic.HitRates {
				var curHP *int32
				var curDefending bool
				var curCamp int16
				var defender config.BattleStats
				if primaryTarget != nil {
					if primaryTarget.hp <= 0 {
						break
					}
					curHP = &primaryTarget.hp
					curDefending = primaryTarget.defending
					curCamp = primaryTarget.camp
					defender = primaryTarget.toCombatStats(isMagical)
					player.ApplyFabaoSectModifiers(
						&caster, actor.player, isFabaoEffectActive(actor.fabaoEffect),
						&defender, primaryTarget.player, isFabaoEffectActive(primaryTarget.fabaoEffect),
					)
					player.ApplyFabaoRandomAttackModifiers(&defender, actor.player, isMagical, true, isBackRowBattlePos(primaryTarget.position))
					player.ApplyFabaoRandomDefendModifiers(&defender, primaryTarget.player, isMagical, true, isBackRowBattlePos(actor.position))
				} else if primaryPet != nil {
					if primaryPet.HP <= 0 {
						break
					}
					curHP = &primaryPet.HP
					curDefending = primaryPet.defending
					curCamp = primaryPet.Camp
					defender = buildPetConfigBattleStats(primaryPet, isMagical)
					player.ApplyFabaoAttackPetModifiers(&defender, actor.player, isFabaoEffectActive(actor.fabaoEffect))
					player.ApplyFabaoRandomAttackModifiers(&defender, actor.player, isMagical, false, isBackRowBattlePos(primaryPet.Position))
				} else {
					break
				}
				hit, _ := calcMultiHitStepDamage(logic, hitIdx, caster, defender, int32(skillLevel))
				var stepEffects []BattleEffect
				if hit.IsDodged {
					stepEffects = append(stepEffects, textBattleEffect(primaryID, "闪避"))
				} else if primaryTarget != nil {
					if spec, ok := tryRollSparSkillParry(logic, primaryTarget.player, primaryTarget.skills, primaryTarget.buffs, primaryTarget.hp); ok {
						targetParried = true
						parrySpec = spec
						stepEffects = append(stepEffects, textBattleEffect(primaryID, "招架"))
						steps = append(steps, stepEffects)
						continue
					}
					landedTargets = append(landedTargets, sparFollowUpTarget{fighter: primaryTarget})
					ignoreDef := hitIdx > 0 && logic.BreakGuardAfterFirstHit
					guard, guarded := sb.findActiveGuardForTargetLocked(curCamp, primaryID, hitIdx, logic.BreakGuardAfterFirstHit)
					targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, curDefending, !ignoreDef && guarded && guard.hp != nil, ignoreDef)
					stepEffects = append(stepEffects, sb.applySparFighterDamageLocked(primaryTarget, targetDmg, false, true)...)
					if isMagical && !seenMagicTarget[primaryTarget.unitID] {
						seenMagicTarget[primaryTarget.unitID] = true
						magicTargets = append(magicTargets, primaryTarget)
					}
					if !ignoreDef && guarded && guard.hp != nil {
						pair := comboGuardBlock{guardID: guard.unitID, targetID: primaryID}
						if !seenGuardBlock[pair] {
							seenGuardBlock[pair] = true
							guardBlocks = append(guardBlocks, pair)
						}
						stepEffects = append(stepEffects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
						if isMagical && guard.fighter != nil && !seenMagicTarget[guard.fighter.unitID] {
							seenMagicTarget[guard.fighter.unitID] = true
							magicTargets = append(magicTargets, guard.fighter)
						}
					}
				} else {
					landedTargets = append(landedTargets, sparFollowUpTarget{pet: primaryPet})
					ignoreDef := hitIdx > 0 && logic.BreakGuardAfterFirstHit
					guard, guarded := sb.findActiveGuardForTargetLocked(curCamp, primaryID, hitIdx, logic.BreakGuardAfterFirstHit)
					targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, curDefending, !ignoreDef && guarded && guard.hp != nil, ignoreDef)
					if primaryPet != nil {
						stepEffects = append(stepEffects, applyBattleDamageToPetWithBuffs(primaryPet, targetDmg)...)
					} else {
						stepEffects = append(stepEffects, applyBattleDamageToPet(primaryID, curHP, targetDmg)...)
					}
					if !ignoreDef && guarded && guard.hp != nil {
						pair := comboGuardBlock{guardID: guard.unitID, targetID: primaryID}
						if !seenGuardBlock[pair] {
							seenGuardBlock[pair] = true
							guardBlocks = append(guardBlocks, pair)
						}
						stepEffects = append(stepEffects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
						if isMagical && guard.fighter != nil && !seenMagicTarget[guard.fighter.unitID] {
							seenMagicTarget[guard.fighter.unitID] = true
							magicTargets = append(magicTargets, guard.fighter)
						}
					}
				}
				steps = append(steps, stepEffects)
			}
			applySkillCooldown(&actor.cooldowns, logic)
			recordFabaoSkillCast(&actor.fabaoCastCounts, &actor.fabaoEffect, logic)

			var costEffects []BattleEffect
			hpEff, hasHP := resourceBattleEffect(actor.unitID, "HP", costHP)
			mpEff, hasMP := resourceBattleEffect(actor.unitID, "MP", costMP)
			if hasHP || hasMP {
				// 先置 caster.h=true，使紧随其后的扣血或扣蓝效果立刻同步刷新头顶状态条
				costEffects = append(costEffects, battleBusyUnlockEffect(actor.unitID))
				if hasHP {
					costEffects = append(costEffects, hpEff)
				}
				if hasMP {
					costEffects = append(costEffects, mpEff)
				}
				appendSkillCooldownApplyEffect(&costEffects, actor.unitID, logic)
				sb.queueActionWithHitsAndEffectsLocked(
					out, actor.unitID, battleActionClientFloat, 0, 0, 0, 0, sub.skillName, costEffects...,
				)
			}
			for _, pair := range guardBlocks {
				sb.queueGuardInterceptLocked(out, pair.guardID, pair.targetID)
			}
			if len(steps) > 0 {
				if len(landedTargets) > 0 && logic.Buff != nil && logic.Buff.BuffType == config.BuffTypeDotDamage {
					if primaryTarget != nil && primaryTarget.hp > 0 {
						var dotBuff ActiveBuff
						var hasDot bool
						if logic.Buff.DotUsesCasterMagicDamage {
							dotBuff, hasDot = buildCasterMagicDotBuff(actor.baseStats, actor.buffs, primaryTarget.toCombatStats(true), &primaryTarget.baseStats, logic, skillLevel)
						} else {
							dotBuff, hasDot = buildSkillDotBuffWithBonus(logic, int32(skillLevel), actor.baseStats.PoisonDamageBonus)
						}
						if hasDot {
							steps[len(steps)-1] = append(steps[len(steps)-1], applyStackableDotBuffWithVisual(primaryTarget.unitID, &primaryTarget.buffs, dotBuff))
						}
					} else if primaryPet != nil && primaryPet.HP > 0 {
						var dotBuff ActiveBuff
						var hasDot bool
						if logic.Buff.DotUsesCasterMagicDamage {
							petSnap := petCombatantStatsSnap(primaryPet)
							dotBuff, hasDot = buildCasterMagicDotBuff(actor.baseStats, actor.buffs, buildPetConfigBattleStats(primaryPet, true), &petSnap, logic, skillLevel)
						} else {
							dotBuff, hasDot = buildSkillDotBuffWithBonus(logic, int32(skillLevel), actor.baseStats.PoisonDamageBonus)
						}
						if hasDot {
							steps[len(steps)-1] = append(steps[len(steps)-1], applyStackableDotBuffWithVisual(primaryPet.ID, &primaryPet.Buffs, dotBuff))
						}
					}
				}
				if !hasHP && !hasMP {
					appendSkillCooldownApplyEffect(&steps[0], actor.unitID, logic)
				}
				emitContinuousComboWaves(actor.unitID, primaryID, sub.skillName, steps, logic.ContinuousMeleeComboWaveSize, func(attackerID, actionType, hitCount, attackerEffect, targetID, targetEffect int32, actionName string, effects ...BattleEffect) {
					sb.queueActionWithHitsAndEffectsLocked(out, attackerID, actionType, hitCount, attackerEffect, targetID, targetEffect, actionName, effects...)
				})
			}
			var postEffects []BattleEffect
			if restEff, ok := applyRestAfterCastIfNeeded(&actor.buffs, actor.unitID, logic, int32(skillLevel)); ok {
				postEffects = append(postEffects, restEff)
			}
			if logic.ConsumesShadowStep {
				if clearEff, ok := consumeShadowStepBuff(actor.unitID, &actor.buffs); ok {
					postEffects = append(postEffects, clearEff)
				}
			}
			if len(postEffects) > 0 {
				label := "休息"
				if logic.RestAfterCastTurns <= 0 {
					label = sub.skillName
				}
				sb.queueActionWithHitsAndEffectsLocked(
					out, actor.unitID, battleActionClientFloat, 0, 0, 0, 0, label, postEffects...,
				)
			}
			for _, defender := range magicTargets {
				sb.trySparMagicDamageHealLocked(out, defender)
			}
			anyHitLanded := len(landedTargets) > 0
			if targetParried && primaryTarget != nil && primaryTarget.hp > 0 && actor.hp > 0 && !isIncapacitatedBuffs(primaryTarget.buffs) {
				sb.emitSparParryCounterLocked(out, primaryTarget, actor, nil, parrySpec)
			}
			if anyHitLanded {
				sb.trySparAttackFollowUpLocked(out, actor, landedTargets, false)
			}
			if anyHitLanded && !targetParried && primaryTarget != nil && primaryTarget.hp > 0 && !isIncapacitatedBuffs(primaryTarget.buffs) {
				sb.maybeTriggerSparCounterLocked(out, primaryTarget, actor)
			}
			return true
		}
		hitsExecuted := 0
		var landedTargets []sparFollowUpTarget
		var multiParrySpec parryCounterSpec
		multiTargetParried := false
		for hitIdx := range logic.HitRates {
			var curHP *int32
			var curDefending bool
			var curCamp int16
			var defender config.BattleStats
			if primaryTarget != nil {
				if primaryTarget.hp <= 0 {
					break
				}
				curHP = &primaryTarget.hp
				curDefending = primaryTarget.defending
				curCamp = primaryTarget.camp
				defender = primaryTarget.toCombatStats(isMagical)
				player.ApplyFabaoSectModifiers(
					&caster, actor.player, isFabaoEffectActive(actor.fabaoEffect),
					&defender, primaryTarget.player, isFabaoEffectActive(primaryTarget.fabaoEffect),
				)
				player.ApplyFabaoRandomAttackModifiers(&defender, actor.player, isMagical, true, isBackRowBattlePos(primaryTarget.position))
				player.ApplyFabaoRandomDefendModifiers(&defender, primaryTarget.player, isMagical, true, isBackRowBattlePos(actor.position))
			} else if primaryPet != nil {
				if primaryPet.HP <= 0 {
					break
				}
				curHP = &primaryPet.HP
				curDefending = primaryPet.defending
				curCamp = primaryPet.Camp
				defender = buildPetConfigBattleStats(primaryPet, isMagical)
				player.ApplyFabaoAttackPetModifiers(&defender, actor.player, isFabaoEffectActive(actor.fabaoEffect))
				player.ApplyFabaoRandomAttackModifiers(&defender, actor.player, isMagical, false, isBackRowBattlePos(primaryPet.Position))
			} else {
				break
			}
			hitsExecuted++
			hit, stepTargetEffect := calcMultiHitStepDamage(logic, hitIdx, caster, defender, int32(skillLevel))
			var stepEffects []BattleEffect
			var stepMagicTargets []*sparFighter
			if hit.IsDodged {
				stepEffects = append(stepEffects, textBattleEffect(primaryID, "闪避"))
			} else if primaryTarget != nil {
				if spec, ok := tryRollSparSkillParry(logic, primaryTarget.player, primaryTarget.skills, primaryTarget.buffs, primaryTarget.hp); ok {
					multiTargetParried = true
					multiParrySpec = spec
					stepEffects = append(stepEffects, textBattleEffect(primaryID, "招架"))
				} else {
					landedTargets = append(landedTargets, sparFollowUpTarget{fighter: primaryTarget})
					ignoreDef := hitIdx > 0 && logic.BreakGuardAfterFirstHit
					guard, guarded := sb.findActiveGuardForTargetLocked(curCamp, primaryID, hitIdx, logic.BreakGuardAfterFirstHit)
					targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, curDefending, !ignoreDef && guarded && guard.hp != nil, ignoreDef)
					stepEffects = append(stepEffects, sb.applySparFighterDamageLocked(primaryTarget, targetDmg, false, true)...)
					if isMagical {
						stepMagicTargets = append(stepMagicTargets, primaryTarget)
					}
					if !ignoreDef && guarded && guard.hp != nil {
						sb.queueGuardInterceptLocked(out, guard.unitID, primaryID)
						stepEffects = append(stepEffects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
						if isMagical && guard.fighter != nil && (primaryTarget == nil || guard.fighter.unitID != primaryTarget.unitID) {
							stepMagicTargets = append(stepMagicTargets, guard.fighter)
						}
					}
				}
			} else {
				landedTargets = append(landedTargets, sparFollowUpTarget{pet: primaryPet})
				ignoreDef := hitIdx > 0 && logic.BreakGuardAfterFirstHit
				guard, guarded := sb.findActiveGuardForTargetLocked(curCamp, primaryID, hitIdx, logic.BreakGuardAfterFirstHit)
				targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, curDefending, !ignoreDef && guarded && guard.hp != nil, ignoreDef)
				if primaryPet != nil {
					stepEffects = append(stepEffects, applyBattleDamageToPetWithBuffs(primaryPet, targetDmg)...)
				} else {
					stepEffects = append(stepEffects, applyBattleDamageToPet(primaryID, curHP, targetDmg)...)
				}
				if !ignoreDef && guarded && guard.hp != nil {
					sb.queueGuardInterceptLocked(out, guard.unitID, primaryID)
					stepEffects = append(stepEffects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
					if isMagical && guard.fighter != nil && (primaryTarget == nil || guard.fighter.unitID != primaryTarget.unitID) {
						stepMagicTargets = append(stepMagicTargets, guard.fighter)
					}
				}
			}
			if hitIdx == 0 {
				if hpEffect, ok := resourceBattleEffect(actor.unitID, "HP", costHP); ok {
					stepEffects = append(stepEffects, hpEffect)
				}
				if mpEffect, ok := resourceBattleEffect(actor.unitID, "MP", costMP); ok {
					stepEffects = append(stepEffects, mpEffect)
				}
				applySkillCooldown(&actor.cooldowns, logic)
				appendSkillCooldownApplyEffect(&stepEffects, actor.unitID, logic)
				recordFabaoSkillCast(&actor.fabaoCastCounts, &actor.fabaoEffect, logic)
			}
			if hitIdx == len(logic.HitRates)-1 && hitsExecuted == len(logic.HitRates) {
				if fatigueEff, ok := applyPostCastSelfDebuff(&actor.buffs, actor.unitID, logic, int32(skillLevel)); ok {
					stepEffects = append(stepEffects, fatigueEff)
				}
			}
			targetDead := (primaryTarget != nil && primaryTarget.hp <= 0) || (primaryPet != nil && primaryPet.HP <= 0)
			if hitIdx == len(logic.HitRates)-1 || targetDead {
				if len(landedTargets) > 0 && logic.Buff != nil && logic.Buff.BuffType == config.BuffTypeDotDamage {
					if primaryTarget != nil && primaryTarget.hp > 0 {
						var dotBuff ActiveBuff
						var hasDot bool
						if logic.Buff.DotUsesCasterMagicDamage {
							dotBuff, hasDot = buildCasterMagicDotBuff(actor.baseStats, actor.buffs, primaryTarget.toCombatStats(true), &primaryTarget.baseStats, logic, skillLevel)
						} else {
							dotBuff, hasDot = buildSkillDotBuffWithBonus(logic, int32(skillLevel), actor.baseStats.PoisonDamageBonus)
						}
						if hasDot {
							stepEffects = append(stepEffects, applyStackableDotBuffWithVisual(primaryTarget.unitID, &primaryTarget.buffs, dotBuff))
						}
					} else if primaryPet != nil && primaryPet.HP > 0 {
						var dotBuff ActiveBuff
						var hasDot bool
						if logic.Buff.DotUsesCasterMagicDamage {
							petSnap := petCombatantStatsSnap(primaryPet)
							dotBuff, hasDot = buildCasterMagicDotBuff(actor.baseStats, actor.buffs, buildPetConfigBattleStats(primaryPet, true), &petSnap, logic, skillLevel)
						} else {
							dotBuff, hasDot = buildSkillDotBuffWithBonus(logic, int32(skillLevel), actor.baseStats.PoisonDamageBonus)
						}
						if hasDot {
							stepEffects = append(stepEffects, applyStackableDotBuffWithVisual(primaryPet.ID, &primaryPet.Buffs, dotBuff))
						}
					}
				}
				if restEff, ok := applyRestAfterCastIfNeeded(&actor.buffs, actor.unitID, logic, int32(skillLevel)); ok {
					stepEffects = append(stepEffects, restEff)
				}
				if logic.ConsumesShadowStep {
					if clearEff, ok := consumeShadowStepBuff(actor.unitID, &actor.buffs); ok {
						stepEffects = append(stepEffects, clearEff)
					}
				}
			}
			sb.queueActionWithEffectsLocked(
				out,
				actor.unitID,
				battleActionSkill,
				logic.ClientAttackerEffect(),
				primaryID,
				stepTargetEffect,
				sub.skillName,
				stepEffects...,
			)
			for _, defender := range stepMagicTargets {
				sb.trySparMagicDamageHealLocked(out, defender)
			}
		}
		anyHitLanded := len(landedTargets) > 0
		if multiTargetParried && primaryTarget != nil && primaryTarget.hp > 0 && actor.hp > 0 && !isIncapacitatedBuffs(primaryTarget.buffs) {
			sb.emitSparParryCounterLocked(out, primaryTarget, actor, nil, multiParrySpec)
		}
		if anyHitLanded {
			sb.trySparAttackFollowUpLocked(out, actor, landedTargets, false)
		}
		if anyHitLanded && !multiTargetParried && primaryTarget != nil && primaryTarget.hp > 0 && !isIncapacitatedBuffs(primaryTarget.buffs) {
			sb.maybeTriggerSparCounterLocked(out, primaryTarget, actor)
		}
		return true
	}

	plan := logic.Execute(caster, int32(skillLevel), primaryID, candidates)
	hitTargets := collectSkillHitTargetSet(plan.Hits, primaryID)
	isGroupAttack := isGroupSkillAttack(logic, hitTargets)

	var effects []BattleEffect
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
	affectedTargets := make([]*sparFighter, 0, len(plan.Hits))
	seenTarget := make(map[int32]bool, len(plan.Hits))
	recordTarget := func(t *sparFighter) {
		if t == nil || seenTarget[t.unitID] {
			return
		}
		seenTarget[t.unitID] = true
		affectedTargets = append(affectedTargets, t)
	}
	affectedPets := make([]*battlePetCombatant, 0, len(plan.Hits))
	seenPet := make(map[int32]bool, len(plan.Hits))
	recordPet := func(p *battlePetCombatant) {
		if p == nil || seenPet[p.ID] {
			return
		}
		seenPet[p.ID] = true
		affectedPets = append(affectedPets, p)
	}

	dodgedTargets := make(map[int32]bool)
	isMagicDamage := logic.Formula.EffectType == config.EffectTypeMagicalDamage
	var magicHitFighters []*sparFighter
	seenMagicFighter := make(map[int32]bool)
	recordMagicHit := func(tf *sparFighter) {
		if !isMagicDamage || tf == nil || seenMagicFighter[tf.unitID] {
			return
		}
		seenMagicFighter[tf.unitID] = true
		magicHitFighters = append(magicHitFighters, tf)
	}
	type sparParryEntry struct {
		fighter *sparFighter
		spec    parryCounterSpec
	}
	var parriedFighters []sparParryEntry
	seenParryFighter := make(map[int32]bool)
	for _, hit := range plan.Hits {
		ht := sb.findFighterByUnitIDLocked(hit.TargetID)
		var hpPet *battlePetCombatant
		if ht == nil {
			if _, pet := sb.findPetByUnitIDLocked(hit.TargetID); pet != nil {
				hpPet = pet
			} else if primaryTarget != nil {
				ht = primaryTarget
			} else {
				hpPet = primaryPet
			}
		}
		if ht != nil {
			recordTarget(ht)
			if hit.IsHeal {
				if logic.Formula.EffectType == config.EffectTypeHealMP {
					actual := applyBattleHealToHP(&ht.mp, ht.maxMP, hit.Amount)
					effects = append(effects, manaRestoreBattleEffect(ht.unitID, actual))
				} else if logic.IsRevive {
					revEff, revived := applySkillReviveOrHealEffects(ht.unitID, &ht.hp, ht.maxHP, &ht.buffs, hit.Amount)
					effects = append(effects, revEff...)
					if revived {
						ht.defending = false
						ht.guardTargetID = 0
					}
				} else {
					actual := applyBattleHealToHP(&ht.hp, effectiveBattleMaxHP(ht.maxHP, ht.buffs), hit.Amount)
					effects = append(effects, healingBattleEffect(ht.unitID, actual))
				}
				continue
			}
			if hit.IsDodged {
				dodgedTargets[ht.unitID] = true
				effects = append(effects, textBattleEffect(ht.unitID, "闪避"))
				continue
			}
			if logic.Formula.EffectType != 0 {
				if spec, ok := tryRollSparSkillParry(logic, ht.player, ht.skills, ht.buffs, ht.hp); ok {
					effects = append(effects, textBattleEffect(ht.unitID, "招架"))
					if !seenParryFighter[ht.unitID] {
						seenParryFighter[ht.unitID] = true
						parriedFighters = append(parriedFighters, sparParryEntry{fighter: ht, spec: spec})
					}
					continue
				}
				guard, guarded := sb.findGuardWithExclusionsLocked(ht.camp, ht.unitID, 0, false, isGroupAttack, hitTargets)
				targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, ht.defending, guarded && guard.hp != nil, false)
				effects = append(effects, sb.applySparFighterDamageLocked(ht, targetDmg, false, true)...)
				recordMagicHit(ht)
				if guarded && guard.hp != nil {
					recordGuardBlock(guard.unitID, ht.unitID)
					effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
					recordMagicHit(guard.fighter)
				}
				applyPostHitMaxHPWeaken(logic, actor.unitID, ht.unitID, &ht.hp, ht.maxHP, &ht.buffs, int32(skillLevel), &effects)
				effects = append(effects, applyPostHitStunAndSilence(logic, ht.unitID, ht.hp, &ht.buffs, sb.roundActedUnits[ht.unitID])...)
				effects = append(effects, applyPostHitPhysSealWithMastery(logic, skillLevel, ht.unitID, ht.hp, actor.baseStats.SealHit, ht.curseResist, ht.baseStats.SealResist, &ht.buffs, sb.roundActedUnits[ht.unitID])...)
				if dispEff, ok := tryDispelPositiveBuffOnHit(logic, ht.unitID, ht.hp, &ht.buffs); ok {
					effects = append(effects, dispEff)
				}
			}
			continue
		}
		if hpPet != nil {
			recordPet(hpPet)
			if hit.IsHeal {
				if logic.Formula.EffectType == config.EffectTypeHealMP {
					actual := applyBattleHealToHP(&hpPet.MP, hpPet.MaxMP, hit.Amount)
					effects = append(effects, manaRestoreBattleEffect(hpPet.ID, actual))
				} else if logic.IsRevive {
					revEff, revived := applySkillReviveOrHealEffects(hpPet.ID, &hpPet.HP, hpPet.MaxHP, &hpPet.Buffs, hit.Amount)
					effects = append(effects, revEff...)
					if revived {
						hpPet.defending = false
						hpPet.guardTargetID = 0
					}
				} else {
					actual := applyBattleHealToHP(&hpPet.HP, effectiveBattleMaxHP(hpPet.MaxHP, hpPet.Buffs), hit.Amount)
					effects = append(effects, healingBattleEffect(hpPet.ID, actual))
				}
				continue
			}
			if hit.IsDodged {
				dodgedTargets[hpPet.ID] = true
				effects = append(effects, textBattleEffect(hpPet.ID, "闪避"))
				continue
			}
			if logic.Formula.EffectType != 0 {
				guard, guarded := sb.findGuardWithExclusionsLocked(hpPet.Camp, hpPet.ID, 0, false, isGroupAttack, hitTargets)
				targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, hpPet.defending, guarded && guard.hp != nil, false)
				effects = append(effects, applyBattleDamageToPetWithBuffs(hpPet, targetDmg)...)
				if guarded && guard.hp != nil {
					recordGuardBlock(guard.unitID, hpPet.ID)
					effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
					recordMagicHit(guard.fighter)
				}
				applyPostHitMaxHPWeaken(logic, actor.unitID, hpPet.ID, &hpPet.HP, hpPet.MaxHP, &hpPet.Buffs, int32(skillLevel), &effects)
				effects = append(effects, applyPostHitStunAndSilence(logic, hpPet.ID, hpPet.HP, &hpPet.Buffs, sb.roundActedUnits[hpPet.ID])...)
				effects = append(effects, applyPostHitPhysSealWithMastery(logic, skillLevel, hpPet.ID, hpPet.HP, actor.baseStats.SealHit, 0, 0, &hpPet.Buffs, sb.roundActedUnits[hpPet.ID])...)
				if dispEff, ok := tryDispelPositiveBuffOnHit(logic, hpPet.ID, hpPet.HP, &hpPet.Buffs); ok {
					effects = append(effects, dispEff)
				}
			}
		}
	}

	if logic.IsDispel && logic.Scope == config.SkillScopeAlly {
		dispelMode := resolveSkillDispelMode(logic)
		dispelTargets := affectedTargets
		if len(dispelTargets) == 0 && primaryTarget != nil {
			dispelTargets = []*sparFighter{primaryTarget}
		}
		for _, bt := range dispelTargets {
			if bt == nil || bt.hp <= 0 {
				continue
			}
			effects = append(effects, dispelTargetBattleEffect(bt.unitID))
			effects = append(effects, dispelBuffsFromTarget(bt.unitID, &bt.hp, bt.maxHP, &bt.buffs, dispelMode)...)
		}
		for _, pt := range affectedPets {
			if pt == nil || pt.HP <= 0 {
				continue
			}
			effects = append(effects, dispelTargetBattleEffect(pt.ID))
			effects = append(effects, dispelBuffsFromTarget(pt.ID, &pt.HP, pt.MaxHP, &pt.Buffs, dispelMode)...)
		}
	}

	if logic.Buff != nil {
		if isToggleBattleSkill(logic, sub.skillName) {
			ab := buildActiveBuffFromSkill(logic, sub.skillName, skillLevel)
			ab.IsToggleBuff = true
			ab.SourceUnitID = actor.unitID
			ab.SkillID = logic.ClientID
			if isTeamWideToggleLogic(logic) {
				for _, ally := range sb.fighters {
					if ally == nil || ally.camp != actor.camp || !sb.isActiveFighter(ally) {
						continue
					}
					if sb.canActFighter(ally) {
						effects = append(effects, applyActiveToggleBuffWithMaxHP(ally.unitID, actor.unitID, &ally.hp, ally.maxHP, &ally.buffs, &ab)...)
					}
					if ally.pet != nil && ally.pet.HP > 0 {
						effects = append(effects, applyActiveToggleBuffWithMaxHP(ally.pet.ID, actor.unitID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs, &ab)...)
					}
				}
			} else {
				for _, ally := range sb.fighters {
					if ally == nil || ally.camp != actor.camp || !sb.isActiveFighter(ally) {
						continue
					}
					if ally.unitID != actor.unitID {
						effects = append(effects, applyOrClearToggleBuffWithMaxHP(ally.unitID, actor.unitID, &ally.hp, ally.maxHP, &ally.buffs, nil, false)...)
					}
					if ally.pet != nil {
						effects = append(effects, applyOrClearToggleBuffWithMaxHP(ally.pet.ID, actor.unitID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs, nil, false)...)
					}
				}
				effects = append(effects, applyActiveToggleBuffWithMaxHP(actor.unitID, actor.unitID, &actor.hp, actor.maxHP, &actor.buffs, &ab)...)
			}
			actor.toggleSkill = sub.skillName
			if actor.session != nil {
				actor.skillAvail.reset()
				sb.pendingToggleSyncs = append(sb.pendingToggleSyncs, pendingToggleSync{session: actor.session, skillName: sub.skillName})
			}
			if plan.TargetEffect <= 0 {
				plan.TargetEffect = config.VisualCrescent
			}
		} else if logic.Buff.BuffType == config.BuffTypeShadowStep {
			effects = append(effects, applyShadowStepBuff(actor.unitID, &actor.buffs, skillLevel))
		} else if logic.Buff.TargetSelf || logic.Scope == config.SkillScopeSelf {
			ab := buildActiveBuffFromSkill(logic, sub.skillName, skillLevel)
			if ab.BuffType == config.BuffTypeDefenseMod {
				ab.SkipNextTick = true
			}
			markSelfDebuffUndispellable(&ab)
			effects = append(effects, applyTimedBuffWithVisual(actor.unitID, &actor.buffs, ab, ab.DisplayText))
		} else if logic.Buff.BuffType == config.BuffTypeCharm {
			petTargets := affectedPets
			if len(petTargets) == 0 && primaryPet != nil {
				petTargets = []*battlePetCombatant{primaryPet}
			}
			for _, pt := range petTargets {
				if pt == nil || pt.HP <= 0 {
					continue
				}
				effects = append(effects, applyCharmBuffToTargetWithMastery(pt.ID, &pt.Buffs, actor.baseStats.SealHit, 0, 0, logic, sub.skillName, skillLevel))
			}
		} else if logic.Buff.BuffType == config.BuffTypeDotDamage && logic.Scope == config.SkillScopeEnemy {
			if dotBuff, ok := buildSkillDotBuffWithBonus(logic, int32(skillLevel), actor.baseStats.PoisonDamageBonus); ok {
				for _, bt := range affectedTargets {
					if bt == nil || bt.hp <= 0 || dodgedTargets[bt.unitID] {
						continue
					}
					effects = append(effects, applyStackableDotBuffWithVisual(bt.unitID, &bt.buffs, dotBuff))
				}
				for _, pt := range affectedPets {
					if pt == nil || pt.HP <= 0 || dodgedTargets[pt.ID] {
						continue
					}
					effects = append(effects, applyStackableDotBuffWithVisual(pt.ID, &pt.Buffs, dotBuff))
				}
			}
		} else if logic.Buff.BuffType == config.BuffTypeSleep && logic.Scope == config.SkillScopeEnemy {
			buffTargets := affectedTargets
			if len(buffTargets) == 0 && primaryTarget != nil {
				buffTargets = []*sparFighter{primaryTarget}
			}
			for _, bt := range buffTargets {
				if bt == nil || bt.hp <= 0 {
					continue
				}
				effects = append(effects, applySleepBuffToTargetWithMastery(bt.unitID, &bt.buffs, actor.baseStats.SealHit, bt.curseResist, bt.baseStats.SealResist, logic, sub.skillName, skillLevel))
			}
			for _, pt := range affectedPets {
				if pt == nil || pt.HP <= 0 {
					continue
				}
				effects = append(effects, applySleepBuffToTargetWithMastery(pt.ID, &pt.Buffs, actor.baseStats.SealHit, 0, 0, logic, sub.skillName, skillLevel))
			}
		} else if logic.Buff.BuffType == config.BuffTypeSpeedMod && logic.Scope == config.SkillScopeEnemy {
			for _, bt := range affectedTargets {
				if bt == nil || bt.hp <= 0 || dodgedTargets[bt.unitID] {
					continue
				}
				if spdEff, ok := applySpeedDebuffToTarget(bt.unitID, &bt.buffs, logic, sub.skillName, skillLevel); ok {
					effects = append(effects, spdEff)
				}
			}
			for _, pt := range affectedPets {
				if pt == nil || pt.HP <= 0 || dodgedTargets[pt.ID] {
					continue
				}
				if spdEff, ok := applySpeedDebuffToTarget(pt.ID, &pt.Buffs, logic, sub.skillName, skillLevel); ok {
					effects = append(effects, spdEff)
				}
			}
		} else if logic.Buff.BuffType == config.BuffTypeDefenseMod && logic.Scope == config.SkillScopeEnemy {
			for _, bt := range affectedTargets {
				if bt == nil || bt.hp <= 0 || dodgedTargets[bt.unitID] {
					continue
				}
				if defEff, ok := applyDefenseDebuffToTarget(bt.unitID, &bt.buffs, logic, sub.skillName, skillLevel); ok {
					effects = append(effects, defEff)
				}
			}
			for _, pt := range affectedPets {
				if pt == nil || pt.HP <= 0 || dodgedTargets[pt.ID] {
					continue
				}
				if defEff, ok := applyDefenseDebuffToTarget(pt.ID, &pt.Buffs, logic, sub.skillName, skillLevel); ok {
					effects = append(effects, defEff)
				}
			}
		} else if logic.Scope == config.SkillScopeAlly && !logic.Buff.IsPermanent && (logic.Buff.BuffType == config.BuffTypeSpeedMod || logic.Buff.BuffType == config.BuffTypeDamageBonus) {
			buffTargets := affectedTargets
			if len(buffTargets) == 0 && primaryTarget != nil {
				buffTargets = []*sparFighter{primaryTarget}
			}
			for _, bt := range buffTargets {
				if bt == nil || bt.hp <= 0 {
					continue
				}
				effects = append(effects, applyAllyTimedBuffToTarget(bt.unitID, &bt.buffs, logic, sub.skillName, skillLevel))
			}
			for _, pt := range affectedPets {
				if pt == nil || pt.HP <= 0 {
					continue
				}
				effects = append(effects, applyAllyTimedBuffToTarget(pt.ID, &pt.Buffs, logic, sub.skillName, skillLevel))
			}
		} else {
			buffTargets := affectedTargets
			if len(buffTargets) == 0 && primaryTarget != nil {
				buffTargets = []*sparFighter{primaryTarget}
			}
			for _, bt := range buffTargets {
				if bt == nil || bt.hp <= 0 {
					continue
				}
				if logic.Buff.BuffType == config.BuffTypeFreeze && logic.Scope == config.SkillScopeEnemy {
					effects = append(effects, applyFreezeBuffToTargetWithMastery(bt.unitID, &bt.buffs, actor.baseStats.SealHit, bt.curseResist, bt.baseStats.SealResist, logic, sub.skillName, skillLevel))
				} else {
					ab := buildActiveBuffFromSkill(logic, sub.skillName, skillLevel)
					effects = append(effects, applyTimedBuffWithVisual(bt.unitID, &bt.buffs, ab, ab.DisplayText))
				}
			}
			if logic.Scope == config.SkillScopeAlly {
				ab := buildActiveBuffFromSkill(logic, sub.skillName, skillLevel)
				for _, pt := range affectedPets {
					if pt == nil || pt.HP <= 0 {
						continue
					}
					effects = append(effects, applyTimedBuffWithVisual(pt.ID, &pt.Buffs, ab, ab.DisplayText))
				}
			}
		}
	}

	appendSelfExtraBuffEffects(&effects, actor.unitID, &actor.buffs, logic, sub.skillName, skillLevel)
	if logic.ConsumesShadowStep {
		if clearEff, ok := consumeShadowStepBuff(actor.unitID, &actor.buffs); ok {
			effects = append(effects, clearEff)
		}
	}
	if restEff, ok := applyRestAfterCastIfNeeded(&actor.buffs, actor.unitID, logic, int32(skillLevel)); ok {
		effects = append(effects, restEff)
	}
	if hpEffect, ok := resourceBattleEffect(actor.unitID, "HP", costHP); ok {
		effects = append(effects, hpEffect)
	}
	if spEffect, ok := resourceBattleEffect(actor.unitID, "SP", spentSP); ok {
		effects = append(effects, spEffect)
	}
	if mpEffect, ok := resourceBattleEffect(actor.unitID, "MP", costMP); ok {
		effects = append(effects, mpEffect)
	}
	applySkillCooldown(&actor.cooldowns, logic)
	appendSkillCooldownApplyEffect(&effects, actor.unitID, logic)
	recordFabaoSkillCast(&actor.fabaoCastCounts, &actor.fabaoEffect, logic)
	appendFabaoCastGrayEffect(&effects, actor.unitID, logic)

	for _, pair := range guardBlocks {
		sb.queueGuardInterceptLocked(out, pair.guardID, pair.targetID)
	}
	actionTarget := primaryID
	if len(plan.Hits) > 0 {
		actionTarget = plan.Hits[0].TargetID
	}
	var ownPetID int32
	if actor.pet != nil {
		ownPetID = actor.pet.ID
	}
	actType := battleActionSkill
	if hasReviveBattleEffect(effects) {
		actType = battleActionClientInstant
	}
	origEffects := effects
	var helperID int32
	var helperNeedsUnlock bool
	if ownPetID > 0 {
		helperID = ownPetID
		helperNeedsUnlock = true
	}
	if helperID <= 0 {
		for _, other := range sb.fighters {
			if other != nil && other.unitID != actor.unitID && other.camp == actor.camp && !other.fled && other.hp > 0 {
				helperID = other.unitID
				helperNeedsUnlock = true
				break
			}
		}
	}
	if helperID <= 0 {
		for _, other := range sb.fighters {
			if other != nil && other.camp != actor.camp && !other.fled && other.hp > 0 {
				helperID = other.unitID
				helperNeedsUnlock = false
				break
			}
		}
	}
	if helperID <= 0 {
		for _, other := range sb.fighters {
			if other == nil || other.fled {
				continue
			}
			if other.unitID != actor.unitID {
				helperID = other.unitID
				helperNeedsUnlock = true
				break
			}
			if other.pet != nil && other.pet.ID > 0 && other.pet.ID != actor.unitID {
				helperID = other.pet.ID
				helperNeedsUnlock = true
				break
			}
		}
	}
	attEff, tgtEff, sendEffects, extraUnlock := prepareSelfCastActionVisual(
		actType, actor.unitID, plan.AttackerEffect, plan.TargetEffect, effects, helperID, helperNeedsUnlock,
	)
	sb.queueActionWithEffectsLocked(
		out,
		actor.unitID,
		actType,
		attEff,
		actionTarget,
		tgtEff,
		sub.skillName,
		sendEffects...,
	)
	if actType == battleActionSkill {
		unlocks := collectSameOwnerUnlockEffects(actor.unitID, actor.unitID, ownPetID, origEffects)
		if extraUnlock > 0 {
			unlocks = appendUniqueUnlockEffect(unlocks, extraUnlock)
		}
		if len(unlocks) > 0 {
			sb.queueActionWithEffectsLocked(out, 0, battleActionClientFloat, 0, 0, 0, sub.skillName, unlocks...)
		}
	}
	for _, pe := range parriedFighters {
		if actor.hp <= 0 {
			break
		}
		if pe.fighter == nil || pe.fighter.hp <= 0 || isIncapacitatedBuffs(pe.fighter.buffs) {
			continue
		}
		sb.emitSparParryCounterLocked(out, pe.fighter, actor, nil, pe.spec)
	}
	for _, defender := range magicHitFighters {
		sb.trySparMagicDamageHealLocked(out, defender)
	}
	if logic.Formula.EffectType != 0 && logic.Scope == config.SkillScopeEnemy {
		var followUpTargets []sparFollowUpTarget
		seenFollowUp := make(map[int32]bool, len(plan.Hits))
		for _, hit := range plan.Hits {
			if hit.IsDodged || hit.IsHeal || seenFollowUp[hit.TargetID] || seenParryFighter[hit.TargetID] {
				continue
			}
			if ht := sb.findFighterByUnitIDLocked(hit.TargetID); ht != nil {
				seenFollowUp[ht.unitID] = true
				followUpTargets = append(followUpTargets, sparFollowUpTarget{fighter: ht})
				continue
			}
			if _, pet := sb.findPetByUnitIDLocked(hit.TargetID); pet != nil {
				seenFollowUp[pet.ID] = true
				followUpTargets = append(followUpTargets, sparFollowUpTarget{pet: pet})
			}
		}
		if len(followUpTargets) > 0 {
			sb.trySparAttackFollowUpLocked(out, actor, followUpTargets, isGroupFollowUpSkill(logic))
		}
	}
	if logic.Formula.EffectType != 0 && logic.Scope == config.SkillScopeEnemy && primaryTarget != nil && !seenParryFighter[primaryTarget.unitID] && primaryTarget.hp > 0 && !isIncapacitatedBuffs(primaryTarget.buffs) {
		sb.maybeTriggerSparCounterLocked(out, primaryTarget, actor)
	}
	return true
}

type sparFollowUpTarget struct {
	fighter *sparFighter
	pet     *battlePetCombatant
}

func (sb *SparBattle) trySparAttackFollowUpLocked(out *[]battleOutboundPacket, actor *sparFighter, targets []sparFollowUpTarget, isGroup bool) {
	if actor == nil || actor.hp <= 0 || len(targets) == 0 {
		return
	}
	ok, rate, atkRate, flatBonus, fName, fLvl, fVis := resolveEffectiveAttackFollowUpSpec(actor.player, actor.skills, actor.buffs)
	if !ok {
		return
	}
	collectEligibleLiving := func() []sparFollowUpTarget {
		var res []sparFollowUpTarget
		for _, opp := range sb.fighters {
			if opp != nil && opp.camp != actor.camp && sb.canActFighter(opp) && !sb.followUpHitThisRound[opp.unitID] {
				res = append(res, sparFollowUpTarget{fighter: opp})
			}
		}
		for _, opp := range sb.fighters {
			if opp != nil && opp.camp != actor.camp && sb.canActPet(opp) && !sb.followUpHitThisRound[opp.pet.ID] {
				res = append(res, sparFollowUpTarget{pet: opp.pet})
			}
		}
		return res
	}
	var fEffects []BattleEffect
	firstTargetID := int32(0)
	strikeTarget := func(chosen sparFollowUpTarget) {
		if sb.followUpHitThisRound == nil {
			sb.followUpHitThisRound = make(map[int32]bool)
		}
		if chosen.fighter != nil {
			tf := chosen.fighter
			sb.followUpHitThisRound[tf.unitID] = true
			casterStats := actor.toCombatStats(false)
			defStats := tf.toCombatStats(false)
			player.ApplyFabaoSectModifiers(
				&casterStats, actor.player, isFabaoEffectActive(actor.fabaoEffect),
				&defStats, tf.player, isFabaoEffectActive(tf.fabaoEffect),
			)
			player.ApplyFabaoRandomAttackModifiers(&defStats, actor.player, false, true, isBackRowBattlePos(tf.position))
			player.ApplyFabaoRandomDefendModifiers(&defStats, tf.player, false, true, isBackRowBattlePos(actor.position))
			fHit := config.ResolveDamageHit(casterStats, defStats, config.CounterAttackSpec(atkRate, flatBonus, int32(fLvl)))
			if fHit.IsDodged {
				fEffects = append(fEffects, textBattleEffect(tf.unitID, "闪避"))
			} else {
				fEffects = append(fEffects, sb.applySparFighterDamageLocked(tf, fHit.Amount, false, true)...)
			}
			if firstTargetID == 0 {
				firstTargetID = tf.unitID
			}
			return
		}
		tp := chosen.pet
		sb.followUpHitThisRound[tp.ID] = true
		casterStats := actor.toCombatStats(false)
		petStats := buildPetConfigBattleStats(tp, false)
		player.ApplyFabaoAttackPetModifiers(&petStats, actor.player, isFabaoEffectActive(actor.fabaoEffect))
		player.ApplyFabaoRandomAttackModifiers(&petStats, actor.player, false, false, isBackRowBattlePos(tp.Position))
		fHit := config.ResolveDamageHit(casterStats, petStats, config.CounterAttackSpec(atkRate, flatBonus, int32(fLvl)))
		if fHit.IsDodged {
			fEffects = append(fEffects, textBattleEffect(tp.ID, "闪避"))
		} else {
			fEffects = append(fEffects, applyBattleDamageToPetWithBuffs(tp, fHit.Amount)...)
		}
		if firstTargetID == 0 {
			firstTargetID = tp.ID
		}
	}
	runFollowUpTargetLoop(
		len(targets),
		isGroup,
		rate,
		collectEligibleLiving,
		func(idx int) (sparFollowUpTarget, bool, bool) {
			t := targets[idx]
			if t.fighter != nil && sb.canActFighter(t.fighter) {
				return t, true, sb.followUpHitThisRound[t.fighter.unitID]
			}
			if t.pet != nil && t.pet.HP > 0 {
				return t, true, sb.followUpHitThisRound[t.pet.ID]
			}
			return sparFollowUpTarget{}, false, false
		},
		strikeTarget,
	)
	if len(fEffects) == 0 || firstTargetID == 0 {
		return
	}
	sb.queueActionWithEffectsLocked(
		out,
		actor.unitID,
		battleActionSkill,
		0,
		firstTargetID,
		fVis,
		fName,
		fEffects...,
	)
}

func (sb *SparBattle) trySparMagicDamageHealLocked(out *[]battleOutboundPacket, defender *sparFighter) {
	if defender == nil || defender.hp <= 0 {
		return
	}
	healAmt, healName, healVis, triggered := tryTriggerMagicDamageHeal(defender.player, defender.skills, defender.buffs, &defender.hp, defender.maxHP)
	if !triggered {
		return
	}
	sb.queueActionWithEffectsLocked(
		out,
		defender.unitID,
		battleActionSkill,
		0,
		defender.unitID,
		healVis,
		healName,
		healingBattleEffect(defender.unitID, healAmt),
	)
}

func (sb *SparBattle) maybeTriggerSparCounterLocked(out *[]battleOutboundPacket, defender, attacker *sparFighter) {
	if defender == nil || attacker == nil || defender.hp <= 0 || attacker.hp <= 0 {
		return
	}
	ok, cRate, atkRate, flatBonus, cName, cLvl, cVis := resolveEffectiveCounterSpec(defender.player, defender.skills, defender.buffs)
	if !ok || battleRandFloat() >= cRate {
		return
	}
	defStats := defender.toCombatStats(false)
	atkStats := attacker.toCombatStats(false)
	player.ApplyFabaoSectModifiers(
		&defStats, defender.player, isFabaoEffectActive(defender.fabaoEffect),
		&atkStats, attacker.player, isFabaoEffectActive(attacker.fabaoEffect),
	)
	player.ApplyFabaoRandomAttackModifiers(&atkStats, defender.player, false, true, isBackRowBattlePos(attacker.position))
	player.ApplyFabaoRandomDefendModifiers(&atkStats, attacker.player, false, true, isBackRowBattlePos(defender.position))
	cHit := config.ResolveDamageHit(defStats, atkStats, config.CounterAttackSpec(atkRate, flatBonus, int32(cLvl)))
	var cEffects []BattleEffect
	if cHit.IsDodged {
		cEffects = append(cEffects, textBattleEffect(attacker.unitID, "闪避"))
	} else {
		cEffects = append(cEffects, sb.applySparFighterDamageLocked(attacker, cHit.Amount, false, true)...)
	}
	cActType, cAttEff, cTgtEff := resolveCounterAttackVisuals(defender.player, cVis)
	sb.queueActionWithEffectsLocked(
		out,
		defender.unitID,
		cActType,
		cAttEff,
		attacker.unitID,
		cTgtEff,
		cName,
		cEffects...,
	)
}

func (sb *SparBattle) emitSparParryCounterLocked(out *[]battleOutboundPacket, defender *sparFighter, attackerFighter *sparFighter, attackerPet *battlePetCombatant, spec parryCounterSpec) {
	if defender == nil || defender.hp <= 0 {
		return
	}
	defStats := defender.toCombatStats(true)
	applySkillElementBonusToCaster(&defStats, defender.baseStats, spec.Element)
	if attackerFighter != nil && attackerFighter.hp > 0 {
		atkStats := attackerFighter.toCombatStats(true)
		applySkillElementResistToTarget(&atkStats, attackerFighter.baseStats, spec.Element)
		player.ApplyFabaoSectModifiers(
			&defStats, defender.player, isFabaoEffectActive(defender.fabaoEffect),
			&atkStats, attackerFighter.player, isFabaoEffectActive(attackerFighter.fabaoEffect),
		)
		player.ApplyFabaoRandomAttackModifiers(&atkStats, defender.player, true, true, isBackRowBattlePos(attackerFighter.position))
		player.ApplyFabaoRandomDefendModifiers(&atkStats, attackerFighter.player, true, true, isBackRowBattlePos(defender.position))
		cHit := config.ResolveDamageHit(defStats, atkStats, config.MagicCounterAttackSpec(spec.AtkRate, spec.FlatBonus, int32(spec.SkillLevel)))
		var cEffects []BattleEffect
		if cHit.IsDodged {
			cEffects = append(cEffects, textBattleEffect(attackerFighter.unitID, "闪避"))
		} else {
			cEffects = append(cEffects, sb.applySparFighterDamageLocked(attackerFighter, cHit.Amount, false, true)...)
		}
		sb.queueActionWithEffectsLocked(
			out,
			defender.unitID,
			battleActionSkill,
			0,
			attackerFighter.unitID,
			spec.TargetEffect,
			spec.SkillName,
			cEffects...,
		)
		if !cHit.IsDodged && attackerFighter.hp > 0 {
			sb.trySparMagicDamageHealLocked(out, attackerFighter)
		}
		return
	}
	if attackerPet != nil && attackerPet.HP > 0 {
		atkStats := buildPetConfigBattleStats(attackerPet, true)
		applySkillElementResistToTarget(&atkStats, petCombatantStatsSnap(attackerPet), spec.Element)
		player.ApplyFabaoAttackPetModifiers(&atkStats, defender.player, isFabaoEffectActive(defender.fabaoEffect))
		player.ApplyFabaoRandomAttackModifiers(&atkStats, defender.player, true, false, isBackRowBattlePos(attackerPet.Position))
		cHit := config.ResolveDamageHit(defStats, atkStats, config.MagicCounterAttackSpec(spec.AtkRate, spec.FlatBonus, int32(spec.SkillLevel)))
		var cEffects []BattleEffect
		if cHit.IsDodged {
			cEffects = append(cEffects, textBattleEffect(attackerPet.ID, "闪避"))
		} else {
			cEffects = append(cEffects, applyBattleDamageToPetWithBuffs(attackerPet, cHit.Amount)...)
		}
		sb.queueActionWithEffectsLocked(
			out,
			defender.unitID,
			battleActionSkill,
			0,
			attackerPet.ID,
			spec.TargetEffect,
			spec.SkillName,
			cEffects...,
		)
	}
}

func (sb *SparBattle) executeSparNormalAttackLocked(out *[]battleOutboundPacket, actor, target *sparFighter, targetPet *battlePetCombatant) {
	if target == nil && targetPet == nil {
		return
	}
	var sectCode int8
	if actor.player != nil {
		sectCode = actor.player.SectCode
	}
	isMagical := config.IsMagicSect(sectCode)
	spec := config.NormalAttackSpecFor(isMagical)
	attacker := actor.toCombatStats(isMagical)
	attacker.DamageBonus += calcNormalAttackDamageBonusFromBuffs(actor.buffs, isMagical)

	weaponClass, _, _ := player.ResolvePlayerWeaponAppearance(actor.player)
	actType, attEff, tgtEff := resolveNormalAttackVisuals(sectCode, weaponClass)

	if target != nil {
		defender := target.toCombatStats(isMagical)
		player.ApplyFabaoSectModifiers(
			&attacker, actor.player, isFabaoEffectActive(actor.fabaoEffect),
			&defender, target.player, isFabaoEffectActive(target.fabaoEffect),
		)
		player.ApplyFabaoRandomAttackModifiers(&defender, actor.player, isMagical, true, isBackRowBattlePos(target.position))
		player.ApplyFabaoRandomDefendModifiers(&defender, target.player, isMagical, true, isBackRowBattlePos(actor.position))
		hit := config.ResolveDamageHit(attacker, defender, spec)
		var effects []BattleEffect
		var guardFighter *sparFighter
		var parrySpec parryCounterSpec
		parried := false
		if hit.IsDodged {
			effects = append(effects, textBattleEffect(target.unitID, "闪避"))
		} else if !isMagical {
			if pSpec, ok := tryRollSparParry(target.player, target.skills, target.buffs, target.hp); ok {
				parried = true
				parrySpec = pSpec
				effects = append(effects, textBattleEffect(target.unitID, "招架"))
			}
		}
		if !hit.IsDodged && !parried {
			guard, guarded := sb.findActiveGuardForTargetLocked(target.camp, target.unitID, 0, false)
			targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, target.defending, guarded && guard.hp != nil, false)
			effects = append(effects, sb.applySparFighterDamageLocked(target, targetDmg, false, true)...)
			if guarded && guard.hp != nil {
				guardFighter = guard.fighter
				sb.queueGuardInterceptLocked(out, guard.unitID, target.unitID)
				effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
				actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
			}
		}
		sb.queueActionWithEffectsLocked(
			out,
			actor.unitID,
			actType,
			attEff,
			target.unitID,
			tgtEff,
			trialNormalAttackName,
			effects...,
		)
		if parried && target.hp > 0 && actor.hp > 0 && !isIncapacitatedBuffs(target.buffs) {
			sb.emitSparParryCounterLocked(out, target, actor, nil, parrySpec)
		}
		if isMagical && !hit.IsDodged && !parried {
			if target.hp > 0 {
				sb.trySparMagicDamageHealLocked(out, target)
			}
			if guardFighter != nil && guardFighter != target && guardFighter.hp > 0 {
				sb.trySparMagicDamageHealLocked(out, guardFighter)
			}
		}
		if !hit.IsDodged && !parried {
			sb.trySparAttackFollowUpLocked(out, actor, []sparFollowUpTarget{{fighter: target}}, false)
		}
		if !hit.IsDodged && !parried && target.hp > 0 && !isIncapacitatedBuffs(target.buffs) {
			sb.maybeTriggerSparCounterLocked(out, target, actor)
		}
		return
	}
	if targetPet != nil {
		defender := buildPetConfigBattleStats(targetPet, isMagical)
		player.ApplyFabaoAttackPetModifiers(&defender, actor.player, isFabaoEffectActive(actor.fabaoEffect))
		player.ApplyFabaoRandomAttackModifiers(&defender, actor.player, isMagical, false, isBackRowBattlePos(targetPet.Position))
		hit := config.ResolveDamageHit(attacker, defender, spec)
		var effects []BattleEffect
		var guardFighter *sparFighter
		if hit.IsDodged {
			effects = append(effects, textBattleEffect(targetPet.ID, "闪避"))
		} else {
			guard, guarded := sb.findActiveGuardForTargetLocked(targetPet.Camp, targetPet.ID, 0, false)
			targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, targetPet.defending, guarded && guard.hp != nil, false)
			effects = append(effects, applyBattleDamageToPetWithBuffs(targetPet, targetDmg)...)
			if guarded && guard.hp != nil {
				guardFighter = guard.fighter
				sb.queueGuardInterceptLocked(out, guard.unitID, targetPet.ID)
				effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
				actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
			}
		}
		sb.queueActionWithEffectsLocked(
			out,
			actor.unitID,
			actType,
			attEff,
			targetPet.ID,
			tgtEff,
			trialNormalAttackName,
			effects...,
		)
		if isMagical && !hit.IsDodged && guardFighter != nil && guardFighter.hp > 0 {
			sb.trySparMagicDamageHealLocked(out, guardFighter)
		}
		if !hit.IsDodged {
			sb.trySparAttackFollowUpLocked(out, actor, []sparFollowUpTarget{{pet: targetPet}}, false)
		}
	}
}

func (sb *SparBattle) executeCharmedSparPetAttackLocked(out *[]battleOutboundPacket, owner *sparFighter) {
	if owner == nil || owner.pet == nil || owner.pet.HP <= 0 {
		return
	}
	pet := owner.pet
	var allies []*sparFighter
	for _, f := range sb.fighters {
		if f != nil && f.camp == owner.camp && sb.canActFighter(f) {
			allies = append(allies, f)
		}
	}
	if len(allies) == 0 {
		sb.queueActionWithEffectsLocked(
			out,
			pet.ID,
			battleActionClientInstant,
			0,
			pet.ID,
			0,
			"魅惑",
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
	attacker := buildPetConfigBattleStats(pet, false)
	defender := target.toCombatStats(false)
	player.ApplyFabaoDefendPetModifiers(&defender, target.player, isFabaoEffectActive(target.fabaoEffect))
	hit := config.ResolveDamageHit(attacker, defender, config.NormalAttackSpec())
	var effects []BattleEffect
	actType, attEff := battleActionNormal, int32(0)
	var parrySpec parryCounterSpec
	parried := false
	if hit.IsDodged {
		effects = append(effects, textBattleEffect(target.unitID, "闪避"))
	} else if spec, ok := tryRollSparParry(target.player, target.skills, target.buffs, target.hp); ok {
		parried = true
		parrySpec = spec
		effects = append(effects, textBattleEffect(target.unitID, "招架"))
	} else {
		guard, guarded := sb.findActiveGuardForTargetLocked(target.camp, target.unitID, 0, false)
		targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, target.defending, guarded && guard.hp != nil, false)
		effects = append(effects, sb.applySparFighterDamageLocked(target, targetDmg, false, true)...)
		if guarded && guard.hp != nil {
			sb.queueGuardInterceptLocked(out, guard.unitID, target.unitID)
			effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
			actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
		}
	}
	sb.queueActionWithEffectsLocked(
		out,
		pet.ID,
		actType,
		attEff,
		target.unitID,
		0,
		trialNormalAttackName,
		effects...,
	)
	if unlocks := collectSameOwnerUnlockEffects(pet.ID, owner.unitID, pet.ID, effects); len(unlocks) > 0 {
		sb.queueActionWithEffectsLocked(out, 0, battleActionClientFloat, 0, 0, 0, trialNormalAttackName, unlocks...)
	}
	if parried && target.hp > 0 && pet.HP > 0 && !isIncapacitatedBuffs(target.buffs) {
		sb.emitSparParryCounterLocked(out, target, nil, pet, parrySpec)
	}
}

func (sb *SparBattle) tickFighterEndOfRoundLocked(out *[]battleOutboundPacket, f *sparFighter) {
	if f == nil {
		return
	}
	tickEffects, cdTickEffects, diedNow := tickCombatantUnitEndOfRound(combatantRoundTickUnit{
		UnitID:       f.unitID,
		HP:           &f.hp,
		MaxHP:        f.maxHP,
		MP:           &f.mp,
		MaxMP:        f.maxMP,
		Buffs:        &f.buffs,
		Cooldowns:    f.cooldowns,
		FabaoEffect:  &f.fabaoEffect,
		EquipEffects: f.baseStats.EquipEffects,
		GodBlessUsed: &f.godBlessUsed,
		Pet:          f.pet,
		MinDotDamage: sparMinDotDamage,
	}, true)
	if diedNow {
		f.diedThisRound = true
	}

	if len(tickEffects) > 0 {
		tickEffects = append(tickEffects, cdTickEffects...)
		oppID := f.unitID
		if opp := sb.firstLivingEnemyLocked(f.camp); opp != nil {
			oppID = opp.unitID
		} else if oppLead := sb.campLeaderLocked(oppositeSparCamp(f.camp)); oppLead != nil {
			oppID = oppLead.unitID
		}
		sb.queueActionWithEffectsLocked(
			out,
			f.unitID,
			battleActionClientInstant,
			0,
			oppID,
			0,
			"状态结算",
			tickEffects...,
		)
	} else if len(cdTickEffects) > 0 {
		sb.queueRawSyncActionLocked(out, f.unitID, cdTickEffects...)
	}
}

func (sb *SparBattle) stopAckTimerLocked() {
	if sb != nil {
		sb.ackCtrl.stopLocked()
	}
}

func (sb *SparBattle) scheduleAckTimeoutLocked(expectedRound int32) {
	if sb == nil {
		return
	}
	sb.ackCtrl.scheduleForActionsLocked(!sb.finished && sb.awaitingAck, sb.roundActionCount, func() {
		sb.handleAckTimeout(expectedRound)
	})
}
