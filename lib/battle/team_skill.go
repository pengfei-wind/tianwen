package battle

import (
	"fmt"
	"log"
	"strings"
	"time"

	"tw_wind/config"
	"tw_wind/lib/player"
	"tw_wind/lib/skill"
)

func (tb *TeamBattle) executeFighterCommandLocked(out *[]battleOutboundPacket, f *teamFighter, sub *battleSubmittedCommand) bool {
	if isIncapacitatedBuffs(f.buffs) {
		tb.emitActionWithEffectsLocked(
			out, f.charID, battleActionClientInstant, 0, 0, 0, incapacitatedActionName(f.buffs),
			actionMarkerBattleEffect(f.charID),
		)
		return false
	}
	cmd := sub.cmd
	switch cmd.Action {
	case battleActionDefend:
		f.defending = true
		spGain := applyBattleDefendSPGain(&f.sp, f.maxSP)
		tb.emitActionWithEffectsLocked(
			out, f.charID, battleActionClientFloat, 0, 0, 0, "防御",
			defendBattleEffect(f.charID, spGain),
		)

	case battleActionClientFlee, battleActionFlee:
		if rollBattleFleeSuccess(f.player) {
			tb.emitActionWithEffectsLocked(
				out, f.charID, battleActionClientFloat, 0, 0, 0, "逃跑成功",
				fleeSuccessBattleEffect(f.charID),
			)
			return true
		}
		if f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket("逃跑失败！"),
			})
		}
		tb.emitActionWithEffectsLocked(
			out, f.charID, battleActionClientFloat, 0, 0, 0, "逃跑失败",
			fleeFailedBattleEffect(f.charID),
		)

	case battleCmdSummonPet, battleCmdRecallPet:
		if f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket("当前战斗暂不支持中途更换出战宠物。"),
			})
		}
		tb.emitActionWithEffectsLocked(
			out, f.charID, battleActionClientInstant, 0, 0, 0, "召唤",
			actionMarkerBattleEffect(f.charID),
		)

	case battleActionUseItem:
		tb.applyTeamItemConsumableLocked(out, f.charID, cmd.TargetID, f.baseStats.EquipEffects.HealBonusRate(), f, sub)

	case battleActionSkill:
		logic := sub.logic
		skillName := sub.skillName
		costMP := defaultBattleSkillMPCost
		consumeAllSP := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.ConsumeAllSP
		if consumeAllSP || (logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.CostMaxHPRate > 0 && logic.CostMP == 0) || (logic != nil && !logic.ShouldFallbackToNormalAttack() && skill.IsToggleable(skillName) && logic.CostMP == 0) {
			costMP = 0
		} else if logic != nil && logic.EffectiveCostMP(int32(sub.skillLvl)) > 0 {
			costMP = logic.EffectiveCostMP(int32(sub.skillLvl))
		}
		var costHP int32
		effMaxHP := effectiveBattleMaxHP(f.maxHP, f.buffs)
		if logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.CostMaxHPRate > 0 {
			costHP = logic.CalcHPCost(effMaxHP)
		}
		var cooldownRemaining int32
		if logic != nil && !logic.ShouldFallbackToNormalAttack() {
			cooldownRemaining = getSkillCooldownRemaining(f.cooldowns, logic.ClientID)
		}
		silencedBlocked, sealNotice := isSkillSealedByBuffs(f.buffs, logic)
		shadowStepBlocked := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.RequiresShadowStep && !hasShadowStepBuff(f.buffs)
		fabaoBlocked, fabaoNotice := checkFabaoSkillCastLimit(f.player, f.fabaoCastCounts, logic)
		if silencedBlocked && f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket(sealNotice),
			})
		} else if shadowStepBlocked && f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket(fmt.Sprintf("当前未处于残影诀状态，无法施放%s，改用普通攻击。", skillName)),
			})
		} else if fabaoBlocked && f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket(fabaoNotice),
			})
		} else if cooldownRemaining > 0 && f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket(fmt.Sprintf("技能【%s】尚在冷却中（剩余 %d 回合），改用普通攻击。", skillName, cooldownRemaining)),
			})
		}
		insufficientSP := consumeAllSP && f.sp < f.maxSP
		if !silencedBlocked && !shadowStepBlocked && !fabaoBlocked && cooldownRemaining == 0 && insufficientSP && f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket(fmt.Sprintf("怒气不足，无法施放%s，改用普通攻击。", skillName)),
			})
		}
		insufficientHP := (logic != nil && !logic.ShouldFallbackToNormalAttack() && !logic.MeetsMinHPRequirement(f.hp, effMaxHP)) || (logic != nil && !logic.AllowLowHPCast && costHP > 0 && f.hp <= costHP)
		if !silencedBlocked && !shadowStepBlocked && !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && insufficientHP && f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket(fmt.Sprintf("气血不足，无法施放%s，改用普通攻击。", skillName)),
			})
		}
		missingOwnPet := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.TargetOwnPet && (f.pet == nil || f.pet.HP <= 0)
		missingEnemyPet := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.TargetEnemyPet
		if !silencedBlocked && !shadowStepBlocked && !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && !insufficientHP && missingOwnPet && f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket("当前没有存活的出战宠物，改用普通攻击。"),
			})
		} else if !silencedBlocked && !shadowStepBlocked && !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && !insufficientHP && missingEnemyPet && f.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: f.session,
				pkt: newSystemNoticePacket(fmt.Sprintf("%s仅对敌方宠物生效，改用普通攻击。", skillName)),
			})
		}
		if !silencedBlocked && !shadowStepBlocked && !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && !insufficientHP && !missingOwnPet && !missingEnemyPet && logic != nil && !logic.ShouldFallbackToNormalAttack() && f.mp >= costMP {
			var spentSP int32
			if consumeAllSP {
				spentSP = int32(f.sp)
				f.sp = 0
			} else {
				f.mp -= costMP
			}
			if costHP > 0 {
				if logic.AllowLowHPCast && costHP >= f.hp {
					costHP = f.hp - 1
					if costHP < 0 {
						costHP = 0
					}
				}
				f.hp -= costHP
			}

			isMagical := logic.Formula.EffectType != config.EffectTypePhysicalDamage
			caster := f.toCombatStats(isMagical)
			caster.DamageBonus += calcSkillDamageBonusFromBuffs(f.buffs, logic)
			applySkillElementBonusToCaster(&caster, f.baseStats, logic.Element)

			var candidates []config.BattleStats
			primaryTargetID := cmd.TargetID
			if logic.TargetOwnPet {
				primaryTargetID = f.pet.ID
				candidates = append(candidates, buildPetConfigBattleStats(f.pet, isMagical))
			} else if logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf {
				candidates = append(candidates, caster)
				if logic.Scope == config.SkillScopeAlly && logic.IsRevive {
					if f.pet != nil {
						candidates = append(candidates, buildPetConfigBattleStats(f.pet, isMagical))
					}
					targetValid := false
					for _, ally := range tb.activeFightersLocked() {
						if ally.charID != f.charID {
							candidates = append(candidates, ally.toCombatStats(isMagical))
						}
						if ally.charID != f.charID && ally.pet != nil {
							candidates = append(candidates, buildPetConfigBattleStats(ally.pet, isMagical))
						}
						if ally.charID == primaryTargetID || (ally.pet != nil && ally.pet.ID == primaryTargetID) {
							targetValid = true
						}
					}
					if sub.isAuto || !cmd.Manual || !targetValid {
						primaryTargetID = tb.pickTeamPlayerReviveTargetLocked(f)
					}
				} else {
					canTargetAllyPet := logic.Scope == config.SkillScopeAlly && (logic.TargetMode == config.SkillTargetSingle || logic.IsDispel)
					includeAllyPets := logic.Scope == config.SkillScopeAlly && (logic.SelectLowestHPPercent || logic.TargetMode == config.SkillTargetAll || canTargetAllyPet)
					targetValid := false
					if includeAllyPets && f.pet != nil && f.pet.HP > 0 {
						candidates = append(candidates, buildPetConfigBattleStats(f.pet, isMagical))
						if canTargetAllyPet && f.pet.ID == primaryTargetID {
							targetValid = true
						}
					}
					for _, ally := range tb.activeFightersLocked() {
						if ally.hp > 0 && ally.charID != f.charID {
							candidates = append(candidates, ally.toCombatStats(isMagical))
						}
						if includeAllyPets && ally.charID != f.charID && ally.pet != nil && ally.pet.HP > 0 {
							candidates = append(candidates, buildPetConfigBattleStats(ally.pet, isMagical))
							if canTargetAllyPet && ally.pet.ID == primaryTargetID {
								targetValid = true
							}
						}
						if ally.hp > 0 && ally.charID == primaryTargetID {
							targetValid = true
						}
					}
					if !targetValid || logic.Scope == config.SkillScopeSelf {
						primaryTargetID = f.charID
					}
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
					es := buildEnemyConfigBattleStats(e, isMagical)
					player.ApplyFabaoRandomAttackModifiers(&es, f.player, isMagical, false, isBackRowBattlePos(e.Position))
					candidates = append(candidates, es)
				}
			}

			if len(logic.HitRates) > 1 && logic.Scope == config.SkillScopeEnemy {
				enemy := tb.findEnemyLocked(primaryTargetID)
				if enemy == nil {
					return false
				}
				landedTargets := executePvEMultiHitEnemySkill(
					f.player, f.charID, caster, &f.buffs, &f.cooldowns, &f.fabaoCastCounts, &f.fabaoEffect,
					enemy, logic, skillName, sub.skillLvl, isMagical, costHP, costMP,
					nil,
					func(actorID, actionType, hitCount, attackerEff, targetID, targetEff int32, name string, effects ...BattleEffect) {
						tb.emitActionWithHitsAndEffectsLocked(out, actorID, actionType, hitCount, attackerEff, targetID, targetEff, name, effects...)
					},
				)
				if len(landedTargets) > 0 {
					tb.tryTeamAttackFollowUpLocked(out, f, landedTargets, false)
				}
				return false
			}

			plan := logic.Execute(caster, int32(sub.skillLvl), primaryTargetID, candidates)

			var effects []BattleEffect
			dodgedTargets := make(map[int32]bool)

			for _, hit := range plan.Hits {
				if hit.IsHeal {
					if logic.Formula.EffectType == config.EffectTypeHealMP {
						tb.applyAllyManaHealLocked(&effects, hit.TargetID, hit.Amount)
					} else if logic.IsRevive {
						tb.applyAllyReviveOrHealLocked(&effects, hit.TargetID, hit.Amount)
					} else {
						tb.applyAllyHealLocked(&effects, hit.TargetID, hit.Amount)
					}
				} else if hit.IsDodged {
					dodgedTargets[hit.TargetID] = true
					effects = append(effects, textBattleEffect(hit.TargetID, "闪避"))
				} else if logic.Formula.EffectType != 0 {
					applyPvEEnemyHitDamage(&effects, tb.enemies, logic, f.charID, int32(sub.skillLvl), hit)
					if logic.PostHitStunTurns > 0 || logic.PostHitSilenceTurns > 0 || logic.PostHitPhysSealTurns > 0 {
						for i := range tb.enemies {
							if tb.enemies[i].ID == hit.TargetID && tb.enemies[i].HP > 0 {
								effects = append(effects, applyPostHitStunAndSilence(logic, tb.enemies[i].ID, tb.enemies[i].HP, &tb.enemies[i].Buffs, tb.roundActedUnits[tb.enemies[i].ID])...)
								effects = append(effects, applyPostHitPhysSealWithMastery(logic, sub.skillLvl, tb.enemies[i].ID, tb.enemies[i].HP, f.baseStats.SealHit, tb.enemies[i].CurseResist, 0, &tb.enemies[i].Buffs, tb.roundActedUnits[tb.enemies[i].ID])...)
								break
							}
						}
					}
				}
			}

			if logic.IsDispel && logic.Scope == config.SkillScopeAlly {
				dispelMode := resolveSkillDispelMode(logic)
				for _, hit := range plan.Hits {
					for _, ally := range tb.fighters {
						if ally.charID == hit.TargetID {
							effects = append(effects, dispelTargetBattleEffect(ally.charID))
							effects = append(effects, dispelBuffsFromTarget(ally.charID, &ally.hp, ally.maxHP, &ally.buffs, dispelMode)...)
							break
						}
						if ally.pet != nil && ally.pet.ID == hit.TargetID {
							effects = append(effects, dispelTargetBattleEffect(ally.pet.ID))
							effects = append(effects, dispelBuffsFromTarget(ally.pet.ID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs, dispelMode)...)
							break
						}
					}
				}
			}

			if logic.Buff != nil {
				if debuffEffs, handled := tryApplyPvEEnemySkillDebuffs(logic, skillName, sub.skillLvl, plan.Hits, dodgedTargets, tb.enemies, f.baseStats.SealHit, f.baseStats.PoisonDamageBonus); handled {
					effects = append(effects, debuffEffs...)
				} else if isToggleBattleSkill(logic, skillName) {
					ab := buildActiveBuffFromSkill(logic, skillName, sub.skillLvl)
					ab.IsToggleBuff = true
					ab.SourceUnitID = f.charID
					ab.SkillID = logic.ClientID
					if isTeamWideToggleLogic(logic) {
						for _, ally := range tb.activeFightersLocked() {
							if ally.hp > 0 {
								effects = append(effects, applyActiveToggleBuffWithMaxHP(ally.charID, f.charID, &ally.hp, ally.maxHP, &ally.buffs, &ab)...)
							}
							if ally.pet != nil && ally.pet.HP > 0 {
								effects = append(effects, applyActiveToggleBuffWithMaxHP(ally.pet.ID, f.charID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs, &ab)...)
							}
						}
					} else {
						for _, ally := range tb.activeFightersLocked() {
							if ally.charID != f.charID {
								effects = append(effects, applyOrClearToggleBuffWithMaxHP(ally.charID, f.charID, &ally.hp, ally.maxHP, &ally.buffs, nil, false)...)
							}
							if ally.pet != nil {
								effects = append(effects, applyOrClearToggleBuffWithMaxHP(ally.pet.ID, f.charID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs, nil, false)...)
							}
						}
						effects = append(effects, applyActiveToggleBuffWithMaxHP(f.charID, f.charID, &f.hp, f.maxHP, &f.buffs, &ab)...)
					}
					if f.session != nil {
						f.skillAvail.reset()
						tb.pendingToggleSyncs = append(tb.pendingToggleSyncs, pendingToggleSync{session: f.session, skillName: skillName})
					}
					if plan.TargetEffect <= 0 {
						plan.TargetEffect = config.VisualCrescent
					}
				} else if logic.Buff.BuffType == config.BuffTypeShadowStep {
					effects = append(effects, applyShadowStepBuff(f.charID, &f.buffs, sub.skillLvl))
				} else if logic.Scope == config.SkillScopeAlly && !logic.Buff.IsPermanent && (logic.Buff.BuffType == config.BuffTypeSpeedMod || logic.Buff.BuffType == config.BuffTypeDamageBonus) {
					for _, hit := range plan.Hits {
						for _, ally := range tb.fighters {
							if ally.charID == hit.TargetID {
								effects = append(effects, applyAllyTimedBuffToTarget(ally.charID, &ally.buffs, logic, skillName, sub.skillLvl))
								break
							}
							if ally.pet != nil && ally.pet.ID == hit.TargetID {
								effects = append(effects, applyAllyTimedBuffToTarget(ally.pet.ID, &ally.pet.Buffs, logic, skillName, sub.skillLvl))
								break
							}
						}
					}
				} else {
					ab := buildActiveBuffFromSkill(logic, skillName, sub.skillLvl)
					if ab.BuffType == config.BuffTypeDefenseMod {
						ab.SkipNextTick = true
					}
					if logic.Buff.TargetSelf || logic.Scope == config.SkillScopeSelf {
						markSelfDebuffUndispellable(&ab)
						effects = append(effects, applyTimedBuffWithVisual(f.charID, &f.buffs, ab, ab.DisplayText))
					} else if logic.Scope == config.SkillScopeAlly {
						for _, hit := range plan.Hits {
							var targetBuffs *[]ActiveBuff
							alive := false
							for _, ally := range tb.fighters {
								if ally.charID == hit.TargetID {
									targetBuffs = &ally.buffs
									alive = ally.hp > 0
									break
								}
								if ally.pet != nil && ally.pet.ID == hit.TargetID {
									targetBuffs = &ally.pet.Buffs
									alive = ally.pet.HP > 0
									break
								}
							}
							if alive {
								effects = append(effects, applyTimedBuffWithVisual(hit.TargetID, targetBuffs, ab, ab.DisplayText))
							}
						}
					} else {
						for _, hit := range plan.Hits {
							var targetBuffs *[]ActiveBuff
							for i := range tb.enemies {
								if tb.enemies[i].ID == hit.TargetID {
									targetBuffs = &tb.enemies[i].Buffs
									break
								}
							}
							effects = append(effects, applyTimedBuffWithVisual(hit.TargetID, targetBuffs, ab, ab.DisplayText))
						}
					}
				}
			}

			appendSelfExtraBuffEffects(&effects, f.charID, &f.buffs, logic, skillName, sub.skillLvl)
			if logic.ConsumesShadowStep {
				if clearEff, ok := consumeShadowStepBuff(f.charID, &f.buffs); ok {
					effects = append(effects, clearEff)
				}
			}
			if restEff, ok := applyRestAfterCastIfNeeded(&f.buffs, f.charID, logic, int32(sub.skillLvl)); ok {
				effects = append(effects, restEff)
			}
			if hpEff, ok := resourceBattleEffect(f.charID, "HP", costHP); ok {
				effects = append(effects, hpEff)
			}
			if spEff, ok := resourceBattleEffect(f.charID, "SP", spentSP); ok {
				effects = append(effects, spEff)
			}
			if mpEff, ok := resourceBattleEffect(f.charID, "MP", costMP); ok {
				effects = append(effects, mpEff)
			}
			applySkillCooldown(&f.cooldowns, logic)
			appendSkillCooldownApplyEffect(&effects, f.charID, logic)
			recordFabaoSkillCast(&f.fabaoCastCounts, &f.fabaoEffect, logic)
			appendFabaoCastGrayEffect(&effects, f.charID, logic)
			actionTarget := primaryTargetID
			if len(plan.Hits) > 0 {
				actionTarget = plan.Hits[0].TargetID
			}
			var ownPetID int32
			if f.pet != nil {
				ownPetID = f.pet.ID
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
				for _, ally := range tb.fighters {
					if ally != nil && ally.charID != f.charID && !ally.fled && ally.hp > 0 {
						helperID = ally.charID
						helperNeedsUnlock = true
						break
					}
				}
			}
			if helperID <= 0 {
				for _, ally := range tb.fighters {
					if ally == nil || ally.fled {
						continue
					}
					if ally.charID != f.charID {
						helperID = ally.charID
						helperNeedsUnlock = true
						break
					}
					if ally.pet != nil && ally.pet.ID > 0 && ally.pet.ID != f.charID {
						helperID = ally.pet.ID
						helperNeedsUnlock = true
						break
					}
				}
			}
			if helperID <= 0 {
				for i := range tb.enemies {
					if tb.enemies[i].HP > 0 {
						helperID = tb.enemies[i].ID
						helperNeedsUnlock = false
						break
					}
				}
			}
			if helperID <= 0 && len(tb.enemies) > 0 {
				helperID = tb.enemies[0].ID
				helperNeedsUnlock = true
			}
			attEff, tgtEff, sendEffects, extraUnlock := prepareSelfCastActionVisual(
				actType, f.charID, plan.AttackerEffect, plan.TargetEffect, effects, helperID, helperNeedsUnlock,
			)
			tb.emitActionWithEffectsLocked(
				out, f.charID, actType, attEff, actionTarget, tgtEff, skillName, sendEffects...,
			)
			if actType == battleActionSkill {
				unlocks := collectSameOwnerUnlockEffects(f.charID, f.charID, ownPetID, origEffects)
				if extraUnlock > 0 {
					unlocks = appendUniqueUnlockEffect(unlocks, extraUnlock)
				}
				if len(unlocks) > 0 {
					tb.emitActionWithEffectsLocked(out, 0, battleActionClientFloat, 0, 0, 0, skillName, unlocks...)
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
					tb.tryTeamAttackFollowUpLocked(out, f, hitEnemyIDs, isGroupFollowUpSkill(logic))
				}
			}
			return false
		}
		fallthrough

	default:
		enemy := tb.findEnemyLocked(cmd.TargetID)
		if enemy == nil {
			return false
		}
		var sectCode int8
		if f.player != nil {
			sectCode = f.player.SectCode
		}
		isMagical := config.IsMagicSect(sectCode)
		buffed := f.toCombatStats(isMagical)
		buffed.DamageBonus += calcNormalAttackDamageBonusFromBuffs(f.buffs, isMagical)
		enemyStats := buildEnemyConfigBattleStats(*enemy, isMagical)
		player.ApplyFabaoRandomAttackModifiers(&enemyStats, f.player, isMagical, false, isBackRowBattlePos(enemy.Position))
		hit := config.ResolveDamageHit(buffed, enemyStats, config.NormalAttackSpecFor(isMagical))
		var dmgEffects []BattleEffect
		if hit.IsDodged {
			dmgEffects = append(dmgEffects, textBattleEffect(enemy.ID, "闪避"))
		} else {
			dmgEffects = append(dmgEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, hit.Amount, &enemy.Buffs)...)
		}
		weaponClass, _, _ := player.ResolvePlayerWeaponAppearance(f.player)
		actType, attEff, tgtEff := resolveNormalAttackVisuals(sectCode, weaponClass)
		tb.emitActionWithEffectsLocked(
			out, f.charID, actType, attEff, enemy.ID, tgtEff, trialNormalAttackName,
			dmgEffects...,
		)
		if !hit.IsDodged {
			tb.tryTeamAttackFollowUpLocked(out, f, []int32{enemy.ID}, false)
		}
	}
	return false
}

func (tb *TeamBattle) tryTeamAttackFollowUpLocked(out *[]battleOutboundPacket, f *teamFighter, targetEnemyIDs []int32, isGroup bool) {
	if f == nil || f.hp <= 0 || len(targetEnemyIDs) == 0 {
		return
	}
	firstTargetID, fVis, fName, fEffects, triggered := executePvEAttackFollowUp(
		f.player, f.toCombatStats(false), f.buffs, tb.enemies, &tb.followUpHitThisRound, targetEnemyIDs, isGroup,
	)
	if !triggered {
		return
	}
	tb.emitActionWithEffectsLocked(out, f.charID, battleActionSkill, 0, firstTargetID, fVis, fName, fEffects...)
}

func (tb *TeamBattle) applyAllyManaHealLocked(effects *[]BattleEffect, targetID, amount int32) {
	for _, ally := range tb.fighters {
		if ally.charID == targetID {
			actual := applyBattleHealToHP(&ally.mp, ally.maxMP, amount)
			*effects = append(*effects, manaRestoreBattleEffect(targetID, actual))
			return
		}
		if ally.pet != nil && ally.pet.ID == targetID && ally.pet.HP > 0 {
			actual := applyBattleHealToHP(&ally.pet.MP, ally.pet.MaxMP, amount)
			*effects = append(*effects, manaRestoreBattleEffect(targetID, actual))
			return
		}
	}
}

func (tb *TeamBattle) applyAllyHealLocked(effects *[]BattleEffect, targetID, amount int32) {
	tb.applyAllyHealWithDispelLocked(effects, targetID, amount, false)
}

func (tb *TeamBattle) applyAllyHealWithDispelLocked(effects *[]BattleEffect, targetID, amount int32, dispel bool) {
	for _, ally := range tb.fighters {
		if ally.charID == targetID && ally.hp > 0 {
			if dispel {
				*effects = append(*effects, dispelNegativeBuffsFromTarget(ally.charID, &ally.hp, ally.maxHP, &ally.buffs)...)
			}
			actual := applyBattleHealToHP(&ally.hp, effectiveBattleMaxHP(ally.maxHP, ally.buffs), amount)
			*effects = append(*effects, healingBattleEffect(targetID, actual))
			return
		}
		if ally.pet != nil && ally.pet.ID == targetID && ally.pet.HP > 0 {
			if dispel {
				*effects = append(*effects, dispelNegativeBuffsFromTarget(ally.pet.ID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs)...)
			}
			actual := applyBattleHealToHP(&ally.pet.HP, effectiveBattleMaxHP(ally.pet.MaxHP, ally.pet.Buffs), amount)
			*effects = append(*effects, healingBattleEffect(targetID, actual))
			return
		}
	}
}

// applyAllyReviveOrHealLocked 对组队战友方角色或宠物结算复活技能，起身时重置防御与护卫状态
func (tb *TeamBattle) applyAllyReviveOrHealLocked(effects *[]BattleEffect, targetID, amount int32) {
	for _, ally := range tb.fighters {
		if ally.charID == targetID {
			revEff, revived := applySkillReviveOrHealEffects(targetID, &ally.hp, ally.maxHP, &ally.buffs, amount)
			*effects = append(*effects, revEff...)
			if revived {
				ally.defending = false
				ally.guardTargetID = 0
			}
			return
		}
		if ally.pet != nil && ally.pet.ID == targetID {
			revEff, revived := applySkillReviveOrHealEffects(targetID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs, amount)
			*effects = append(*effects, revEff...)
			if revived {
				ally.pet.defending = false
				ally.pet.guardTargetID = 0
			}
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
		if ally.pet != nil && ally.pet.ID == targetID {
			addOrRefreshBuffInSlice(&ally.pet.Buffs, buff)
			return
		}
	}
}

type teamEnemyTarget struct {
	fighter *teamFighter
	pet     *battlePetCombatant
}

func (t teamEnemyTarget) unitID() int32 {
	if t.fighter != nil {
		return t.fighter.charID
	}
	if t.pet != nil {
		return t.pet.ID
	}
	return 0
}

func (tb *TeamBattle) executeSingleEnemyActionLocked(out *[]battleOutboundPacket, enemy *BattleEnemyCombatant, idx int) {
	if enemy == nil || enemy.HP <= 0 || isIncapacitatedBuffs(enemy.Buffs) {
		return
	}
	active := tb.activeFightersLocked()
	targets := make([]teamEnemyTarget, 0, len(active)*2)
	// 先放存活人物再放存活宠物，保证既有固定随机数测试按原有索引命中人物
	for _, f := range active {
		if f.hp > 0 {
			targets = append(targets, teamEnemyTarget{fighter: f})
		}
	}
	for _, f := range active {
		if f.pet != nil && f.pet.HP > 0 {
			targets = append(targets, teamEnemyTarget{pet: f.pet})
		}
	}
	if len(targets) == 0 {
		return
	}
	chosen := targets[rollBattleEnemyTargetIntn(len(targets))]
	if skillName := resolveEnemyActionSkillName(enemy, tb.round); skillName != "" {
		if enemyLogic := config.GetSkillLogic(skillName); enemyLogic != nil {
			if blocked, _ := isSkillSealedByBuffs(enemy.Buffs, enemyLogic); !blocked {
				if enemyLogic.Scope == config.SkillScopeAlly && enemyLogic.Formula.EffectType == config.EffectTypeHealHP {
					if primaryID, healEffs := resolveEnemyAllyHeal(tb.enemies, enemy, enemyLogic); len(healEffs) > 0 {
						tb.emitActionWithEffectsLocked(
							out,
							enemy.ID,
							battleActionSkill,
							enemyLogic.ClientAttackerEffect(),
							primaryID,
							enemyLogic.Visuals.TargetEffect,
							enemyLogic.Name,
							healEffs...,
						)
						return
					}
				}
				isMagical := enemyLogic.Formula.EffectType != config.EffectTypePhysicalDamage
				casterStats := buildEnemyConfigBattleStats(*enemy, isMagical)
				if len(enemyLogic.HitRates) > 1 {
					if chosen.fighter != nil {
						tb.ApplyGuardedMultiHitSkillLocked(out, enemy.ID, enemyLogic, casterStats, chosen.fighter, 1)
					} else if chosen.pet != nil {
						tb.applyGuardedMultiHitPetLocked(out, enemy.ID, enemyLogic, casterStats, chosen.pet, 1)
					}
					return
				}
				if enemyLogic.Scope == config.SkillScopeEnemy && enemyLogic.Formula.EffectType != 0 {
					tb.applyEnemyGroupOrSingleSkillLocked(out, enemy.ID, enemyLogic, casterStats, chosen.unitID(), isMagical)
					return
				}
			}
		}
	}
	enemyStats := buildEnemyConfigBattleStats(*enemy, false)
	if chosen.pet != nil {
		pet := chosen.pet
		buffedPet := buildPetConfigBattleStats(pet, false)
		hit := config.ResolveDamageHit(enemyStats, buffedPet, config.NormalAttackSpec())
		var effects []BattleEffect
		actType, attEff := battleActionNormal, int32(0)
		if hit.IsDodged {
			effects = append(effects, textBattleEffect(pet.ID, "闪避"))
		} else {
			guard, guarded := tb.findActiveGuardForTargetLocked(pet.ID, 0, false)
			petDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, pet.defending, guarded && guard.hp != nil, false)
			effects = append(effects, applyBattleDamageToPetWithBuffs(pet, petDmg)...)
			if guarded && guard.hp != nil {
				tb.emitGuardInterceptLocked(out, guard.unitID, pet.ID)
				effects = append(effects, tb.applyTeamGuardDamageLocked(guard, guardDmg)...)
				actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
			}
		}
		tb.emitActionWithEffectsLocked(
			out, enemy.ID, actType, attEff, pet.ID, 0, trialNormalAttackName, effects...,
		)
		return
	}
	rawTarget := chosen.fighter
	buffedTarget := rawTarget.toCombatStats(false)
	hit := config.ResolveDamageHit(enemyStats, buffedTarget, config.NormalAttackSpec())
	var effects []BattleEffect
	actType, attEff := battleActionNormal, int32(0)
	var parrySpec parryCounterSpec
	parried := false
	if hit.IsDodged {
		effects = append(effects, textBattleEffect(rawTarget.charID, "闪避"))
	} else if spec, ok := tryRollParry(rawTarget.player, nil, rawTarget.buffs, rawTarget.hp); ok {
		parried = true
		parrySpec = spec
		effects = append(effects, textBattleEffect(rawTarget.charID, "招架"))
	} else {
		guard, guarded := tb.findActiveGuardForTargetLocked(rawTarget.charID, 0, false)
		playerDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, rawTarget.defending, guarded && guard.hp != nil, false)
		effects = append(effects, tb.applyTeamFighterDamageLocked(rawTarget, playerDmg, false, true)...)
		if guarded && guard.hp != nil {
			tb.emitGuardInterceptLocked(out, guard.unitID, rawTarget.charID)
			effects = append(effects, tb.applyTeamGuardDamageLocked(guard, guardDmg)...)
			actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
		}
	}

	tb.emitActionWithEffectsLocked(
		out, enemy.ID, actType, attEff, rawTarget.charID, 0, trialNormalAttackName, effects...,
	)

	if parried && rawTarget.hp > 0 && enemy.HP > 0 && !isIncapacitatedBuffs(rawTarget.buffs) {
		tb.emitTeamParryCounterLocked(out, rawTarget, enemy, parrySpec)
	}
	if !hit.IsDodged && !parried && rawTarget.hp > 0 && !isIncapacitatedBuffs(rawTarget.buffs) {
		if ok, cRate, atkRate, flatBonus, cName, cLvl, cVis := resolveEffectiveCounterSpec(rawTarget.player, nil, rawTarget.buffs); ok && battleRandFloat() < cRate {
			cHit := config.ResolveDamageHit(buffedTarget, enemyStats, config.CounterAttackSpec(atkRate, flatBonus, int32(cLvl)))
			var cEffects []BattleEffect
			if cHit.IsDodged {
				cEffects = append(cEffects, textBattleEffect(enemy.ID, "闪避"))
			} else {
				cEffects = append(cEffects, applyBattleDamageToHPWithBuffs(enemy.ID, &enemy.HP, cHit.Amount, &enemy.Buffs)...)
			}
			cActType, cAttEff, cTgtEff := resolveCounterAttackVisuals(rawTarget.player, cVis)
			tb.emitActionWithEffectsLocked(
				out, rawTarget.charID, cActType, cAttEff, enemy.ID, cTgtEff, cName,
				cEffects...,
			)
		}
	}
}

func (tb *TeamBattle) tickEndOfTurnBuffsLocked(out *[]battleOutboundPacket) {
	var tickEffects []BattleEffect
	var cdTickEffects []BattleEffect
	tb.tickFightersEndOfTurnBuffsLocked(&tickEffects, &cdTickEffects)
	tb.tickEnemiesEndOfTurnBuffsLocked(&tickEffects)
	if len(tickEffects) > 0 || len(cdTickEffects) > 0 {
		var tickActorID int32
		for _, af := range tb.activeFightersLocked() {
			tickActorID = af.charID
			break
		}
		if tickActorID == 0 && len(tb.fighters) > 0 && tb.fighters[0] != nil {
			tickActorID = tb.fighters[0].charID
		}
		if tickActorID != 0 {
			if len(tickEffects) > 0 {
				tickEffects = append(tickEffects, cdTickEffects...)
				tb.emitActionWithEffectsLocked(
					out, tickActorID, battleActionClientInstant, 0, 0, 0, "状态结算", tickEffects...,
				)
			} else {
				tb.emitRawSyncActionLocked(out, tickActorID, cdTickEffects...)
			}
		}
	}
}

func (tb *TeamBattle) tickEnemiesEndOfTurnBuffsLocked(effects *[]BattleEffect) {
	*effects = append(*effects, tickEnemiesEndOfRound(tb.enemies)...)
}

func (tb *TeamBattle) tickFightersEndOfTurnBuffsLocked(effects *[]BattleEffect, cdEffects *[]BattleEffect) {
	for _, f := range tb.activeFightersLocked() {
		tEffs, cEffs, diedNow := tickCombatantUnitEndOfRound(combatantRoundTickUnit{
			UnitID:       f.charID,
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
		}, false)
		*effects = append(*effects, tEffs...)
		*cdEffects = append(*cdEffects, cEffs...)
		if diedNow {
			f.diedThisRound = true
		}
	}
}

func (tb *TeamBattle) stopAckTimerLocked() {
	if tb != nil {
		tb.ackCtrl.stopLocked()
	}
}

func (tb *TeamBattle) scheduleAckTimeoutLocked(expectedRound int32) {
	if tb == nil {
		return
	}
	tb.ackCtrl.scheduleForActionsLocked(!tb.finished && tb.awaitingAck, tb.roundActionCount, func() {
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
	actionCount := tb.roundActionCount
	var missing []string
	for _, af := range tb.activeFightersLocked() {
		if !af.ackReceived {
			missing = append(missing, fmt.Sprintf("%s(%d)", af.name, af.charID))
			if !tb.pendingEnd {
				af.needTurnReopen = true
			}
		}
	}
	if tb.pendingEnd {
		finishedOutcome = tb.outcome
		participants = tb.finishLocked(&out, finishedOutcome)
		tb.mu.Unlock()
		if len(missing) > 0 {
			log.Printf("[Battle] 组队战动画确认超时(第%d回合, 动作数=%d, 结束阶段): %s", expectedRound, actionCount, strings.Join(missing, ", "))
		}
		flushBattleOutboundPackets(out)
		tb.postFinishRewardAndCleanup(finishedOutcome, participants)
		return
	}
	tb.advanceRoundLocked(&out)
	tb.mu.Unlock()
	if len(missing) > 0 {
		log.Printf("[Battle] 组队战动画确认超时(第%d回合, 动作数=%d): %s", expectedRound, actionCount, strings.Join(missing, ", "))
	}
	flushBattleOutboundPackets(out)
}

func (tb *TeamBattle) HandleAck(sess Session) {
	if tb == nil || sess == nil {
		return
	}
	var out []battleOutboundPacket
	var finishedOutcome int8
	var participants []*teamFighter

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
	if !tb.awaitingAck {
		// 超时提前开回合会打断尚未播完的客户端动画，收到迟到确认后补发一次进入回合以恢复操作输入框
		if f.needTurnReopen && !tb.pendingEnd {
			f.needTurnReopen = false
			if f.pendingCmd == nil && !f.autoBattle && f.session != nil && !f.session.IsClosed() {
				out = append(out, battleOutboundPacket{dst: f.session, pkt: newBattleEnterTurnPacket(f.charID, tb.round)})
				tb.scheduleManualTurnTimeoutLocked(tb.round)
			}
		}
		tb.mu.Unlock()
		flushBattleOutboundPackets(out)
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
	tb.followUpHitThisRound = nil
	tb.turnOpenedAt = time.Now()
	var startEffects []BattleEffect
	for _, f := range tb.fighters {
		if !f.fled && !f.disconnected {
			startEffects = append(startEffects, collectStartOfRoundManaRegenEffects(f.charID, f.hp, &f.mp, f.maxMP, f.buffs, f.baseStats.EquipEffects)...)
			if f.pet != nil && f.pet.HP > 0 {
				startEffects = append(startEffects, collectStartOfRoundManaRegenEffects(f.pet.ID, f.pet.HP, &f.pet.MP, f.pet.MaxMP, f.pet.Buffs, battleEquipEffects{})...)
			}
		}
	}
	if len(startEffects) > 0 {
		tb.emitAllLocked(out, newBattleImmediateEffectsPacket(startEffects...))
	}
	for i, f := range tb.fighters {
		f.pendingCmd = nil
		f.pendingPetCmd = nil
		f.defending = false
		f.guardTargetID = 0
		f.ackReceived = false
		if f.pet != nil {
			f.pet.defending = false
			f.pet.guardTargetID = 0
		}
		if !f.fled && !f.disconnected && f.session != nil && !f.session.IsClosed() {
			for _, availPkt := range buildBattleSkillAvailabilityPackets(&f.skillAvail, battleSkillAvailContext{
				Player:          f.player,
				HP:              f.hp,
				MaxHP:           effectiveBattleMaxHP(f.maxHP, f.buffs),
				MP:              f.mp,
				SP:              f.sp,
				MaxSP:           f.maxSP,
				Cooldowns:       f.cooldowns,
				FabaoUsedCounts: f.fabaoCastCounts,
				OwnPet:          f.pet,
				Buffs:           f.buffs,
			}) {
				*out = append(*out, battleOutboundPacket{dst: f.session, pkt: availPkt})
			}
			enterCountdown := int32(30)
			if f.autoBattle && f.restoreClientAuto {
				enterCountdown = 1
			}
			*out = append(*out, battleOutboundPacket{dst: f.session, pkt: newEnterTurnCountdownPacket(f.charID, tb.round, enterCountdown)})
			if f.autoBattle {
				tb.scheduleFighterAutoTurnLocked(i, tb.round)
			}
		}
	}
	tb.scheduleManualTurnTimeoutLocked(tb.round)
	appendSpectatorEnterTurn(out, tb.spectators, tb.round)
}

func (tb *TeamBattle) HandleDisconnect(sess Session) {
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
	f.pendingPetCmd = nil
	f.autoBattle = false
	f.restoreClientAuto = false
	f.preserveRestoredPetAuto = false
	f.autoPetCmd = nil
	f.needTurnReopen = false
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
	if dcFighter.pet != nil {
		appendSpectatorPacket(&out, tb.spectators, newBattleUnitFledPacket(dcFighter.pet.ID))
	}

	var fledFighters []*teamFighter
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
		fledFighters = tb.resolveRoundLocked(&out)
	}
	toggleSyncs := tb.drainPendingToggleSyncsLocked()
	tb.mu.Unlock()

	flushBattleOutboundPackets(out)
	flushPendingToggleSyncs(toggleSyncs)
	tb.releaseSingleFighterSession(dcFighter)
	for _, ff := range fledFighters {
		tb.releaseSingleFighterSession(ff)
	}
}

func (tb *TeamBattle) finishLocked(out *[]battleOutboundPacket, outcome int8) []*teamFighter {
	if tb.finished {
		return nil
	}
	tb.stopAckTimerLocked()
	tb.manualTurnCtrl.stopLocked()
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
		f.pendingPetCmd = nil
		f.autoBattle = false
		f.autoPetCmd = nil
		f.needTurnReopen = false
		if !f.fled {
			participants = append(participants, f)
		}
	}
	return participants
}

func (tb *TeamBattle) releaseSingleFighterSession(f *teamFighter) {
	if f == nil || f.session == nil {
		return
	}
	tb.mu.Lock()
	if f.restored {
		tb.mu.Unlock()
		return
	}
	f.restored = true
	tb.mu.Unlock()

	sess := f.session
	sess.SessionLock()
	if sess.BattleState().Battle != nil && sess.BattleState().Battle.team == tb {
		sess.BattleState().Battle.active = false
		sess.BattleState().Battle = nil
	}
	var autoRestore player.PostBattleAutoRestoreResult
	if sess.Player() != nil {
		sess.Player().State = player.StateNone
		if f.hp > 0 {
			sess.Player().HP = clampPositiveInt32(f.hp, 1, sess.Player().TotalStats.MaxHP)
		} else {
			sess.Player().HP = 1
		}
		sess.Player().MP = f.mp
		sess.Player().SP = f.sp
		if f.pet != nil {
			sess.Player().RestoreActivePetVitalsAfterBattle(f.pet.HP, f.pet.MP, false)
		}
		autoRestore = sess.Player().ApplyPostBattleAutoRestore()
	}
	sess.SetSuppressNextBattleMapReload(true)
	closed := sess.IsClosed()
	if !closed {
		var petModelID int32
		if f.pet != nil {
			petModelID = f.pet.ModelID
		}
		for _, resetPkt := range buildSkillAvailResetPackets(&f.skillAvail, sess.Player(), petModelID) {
			_ = sess.SendPacket(resetPkt)
		}
		sess.SendPostBattleAutoRestoreNotice(autoRestore)
		sess.SyncWealth()
		sess.SyncVitals()
		if f.pet != nil {
			sess.SyncActivePetVitals()
		}
		_ = sess.SavePlayer()
		if f.fled {
			sess.SendSystemNotice(fmt.Sprintf("已脱离与【%s】的战斗。", tb.enemies[0].Name))
		}
	}
	sess.SessionUnlock()
	tb.env.broadcastCombatFlag(f.charID, false)
}

func (tb *TeamBattle) postFinishRewardAndCleanup(outcome int8, participants []*teamFighter) {
	tb.mu.Lock()
	drainedSpectators := drainBattleSpectators(&tb.spectators)
	towerHook := tb.towerHook
	tb.towerHook = nil
	tb.mu.Unlock()

	enemyName := "敌方目标"
	if len(tb.enemies) > 0 && tb.enemies[0].Name != "" {
		enemyName = tb.enemies[0].Name
	}

	var sharedFireTier int8
	var hasSharedFireDrop bool
	if outcome == BattleOutcomeVictory && isTrialBattleNPC(tb.npcDef) {
		sharedFireTier, hasSharedFireDrop = rollTrialFireEssenceDrop()
	}

	for _, f := range participants {
		if f == nil || f.session == nil {
			continue
		}
		tb.mu.Lock()
		if f.restored {
			tb.mu.Unlock()
			continue
		}
		f.restored = true
		tb.mu.Unlock()

		sess := f.session
		var rewardRes pveVictoryRewardResult
		var autoRestore player.PostBattleAutoRestoreResult
		sess.SessionLock()
		if sess.BattleState().Battle != nil && sess.BattleState().Battle.team == tb {
			sess.BattleState().Battle.active = false
			sess.BattleState().Battle = nil
		}
		if sess.Player() != nil {
			sess.Player().State = player.StateNone
			if f.hp > 0 {
				sess.Player().HP = clampPositiveInt32(f.hp, 1, sess.Player().TotalStats.MaxHP)
			} else {
				sess.Player().HP = 1
			}
			sess.Player().MP = f.mp
			sess.Player().SP = f.sp
			if f.pet != nil {
				sess.Player().RestoreActivePetVitalsAfterBattle(f.pet.HP, f.pet.MP, false)
			}
			if outcome == BattleOutcomeVictory {
				rewardRes = applyPvEVictoryRewards(sess.Player(), tb.npcDef, towerHook, sharedFireTier, hasSharedFireDrop && !f.disconnected && !sess.IsClosed(), false)
			}
			autoRestore = sess.Player().ApplyPostBattleAutoRestore()
		}
		sess.SetSuppressNextBattleMapReload(true)
		closed := sess.IsClosed()
		if !closed && !f.disconnected {
			if outcome == BattleOutcomeVictory {
				tb.env.sendPvEVictoryRewardBanner(sess, rewardRes)
			}
			_ = sess.SendPacket(newBattleFinishPacket(f.charID))
			var petModelID int32
			if f.pet != nil {
				petModelID = f.pet.ModelID
			}
			for _, resetPkt := range buildSkillAvailResetPackets(&f.skillAvail, sess.Player(), petModelID) {
				_ = sess.SendPacket(resetPkt)
			}
			if outcome == BattleOutcomeVictory {
				tb.env.sendPvEVictoryDropSyncs(sess, rewardRes)
			}
			tb.env.sendPvEBattleOutcomeNotices(sess, outcome, enemyName, tb.npcDef)
			sess.SendPostBattleAutoRestoreNotice(autoRestore)
			sess.SyncVitals()
			if f.pet != nil {
				sess.SyncActivePetVitals()
			}
			_ = sess.SavePlayer()
		}
		sess.SessionUnlock()
		if tb.env != nil {
			tb.env.broadcastCombatFlag(f.charID, false)
		}
	}

	if len(drainedSpectators) > 0 {
		finishSpectators(drainedSpectators, "观战的战斗已结束。")
	}

	if towerHook != nil {
		leaderSess, _ := tb.env.getSceneSession(tb.leaderID)
		tb.env.notifyTowerBattleFinished(towerHook, outcome, leaderSess)
	}
}

func (tb *TeamBattle) buildToggleCampMembersLocked() []toggleCampMember {
	members := make([]toggleCampMember, 0, len(tb.fighters))
	for _, target := range tb.fighters {
		if target == nil || target.fled || target.disconnected {
			continue
		}
		members = append(members, toggleCampMember{
			UnitID:       target.charID,
			HP:           &target.hp,
			MaxHP:        target.maxHP,
			MP:           &target.mp,
			MaxMP:        target.maxMP,
			Buffs:        &target.buffs,
			EquipEffects: target.baseStats.EquipEffects,
			Pet:          target.pet,
		})
	}
	return members
}

func (tb *TeamBattle) ApplyToggleSkill(sess Session, skillName string, logic *config.SkillLogic, skillLevel int16) {
	if tb == nil || sess == nil || logic == nil || logic.Buff == nil {
		return
	}
	var out []battleOutboundPacket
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
	f.toggleSkill = skillName
	ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
	selfMember := toggleCampMember{
		UnitID: f.charID, HP: &f.hp, MaxHP: f.maxHP, MP: &f.mp, MaxMP: f.maxMP,
		Buffs: &f.buffs, EquipEffects: f.baseStats.EquipEffects, Pet: f.pet,
	}
	introEffects := buildCampToggleApplyEffects(f.charID, logic, ab, selfMember, tb.buildToggleCampMembersLocked())
	if len(introEffects) > 0 {
		tb.emitAllLocked(&out, newBattleImmediateEffectsPacket(introEffects...))
	}
	tb.mu.Unlock()

	flushBattleOutboundPackets(out)
	sess.SendSystemNotice(fmt.Sprintf("系统：【%s】已在进入战斗时启动，永久增益已生效！", skillName))
}

// ClearToggleSkill 组队战中关闭常驻开关技并同步清除旧状态图标
func (tb *TeamBattle) ClearToggleSkill(sess Session) {
	if tb == nil || sess == nil {
		return
	}
	var out []battleOutboundPacket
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
	f.toggleSkill = ""
	clearEffects := buildCampToggleClearEffects(f.charID, tb.buildToggleCampMembersLocked())
	if len(clearEffects) > 0 {
		tb.emitAllLocked(&out, newBattleImmediateEffectsPacket(clearEffects...))
	}
	tb.mu.Unlock()
	flushBattleOutboundPackets(out)
}

func (tb *TeamBattle) UpdateAutoSkillPreference(sess Session, enabled bool) {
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
