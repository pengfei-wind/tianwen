package battle

import (
	"fmt"

	"tw_wind/config"
	"tw_wind/lib/player"
	"tw_wind/lib/skill"
)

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
		spGain := applyBattleDefendSPGain(&p.SP, resolvePlayerMaxSP(p))
		e.sendBattleActionWithEffects(s,
			b.playerUnitID,
			battleActionClientFloat,
			0,
			0,
			0,
			"防御",
			defendBattleEffect(b.playerUnitID, spGain),
		)
		return true, BattleOutcomeContinue

	case battleActionClientFlee, battleActionFlee:
		if rollBattleFleeSuccess(p) {
			e.sendBattleActionWithEffects(s,
				b.playerUnitID,
				battleActionClientFloat,
				0,
				0,
				0,
				"逃跑成功",
				fleeSuccessBattleEffect(b.playerUnitID),
			)
			return false, BattleOutcomeFled
		}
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

	case battleCmdSummonPet, battleCmdRecallPet:
		s.SendSystemNotice("当前战斗暂不支持中途更换出战宠物。")
		e.sendBattleActionWithEffects(s, b.playerUnitID, battleActionClientInstant, 0, 0, 0, "召唤", actionMarkerBattleEffect(b.playerUnitID))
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
			effects = applyConsumableRestoreEffects(targetID, &b.pet.HP, b.pet.MaxHP, &b.pet.MP, b.pet.MaxMP, &b.pet.Buffs, healAmount, manaAmount, isRevive, casterHealRate, 0)
			if isRevive && wasDead && b.pet.HP > 0 {
				b.pet.defending = false
				b.pet.guardTargetID = 0
			}
		} else {
			wasDead := p.HP <= 0
			effects = applyConsumableRestoreEffects(targetID, &p.HP, p.TotalStats.MaxHP, &p.MP, p.TotalStats.MaxMP, &b.playerBuffs, healAmount, manaAmount, isRevive, casterHealRate, casterHealRate)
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
		} else if logic != nil && logic.EffectiveCostMP(int32(skillLevel)) > 0 {
			costMP = logic.EffectiveCostMP(int32(skillLevel))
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
		silencedBlocked, sealNotice := isSkillSealedByBuffs(b.playerBuffs, logic)
		shadowStepBlocked := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.RequiresShadowStep && !hasShadowStepBuff(b.playerBuffs)
		fabaoBlocked, fabaoNotice := checkFabaoSkillCastLimit(p, b.fabaoCastCounts, logic)
		if silencedBlocked {
			s.SendSystemNotice(sealNotice)
		} else if shadowStepBlocked {
			s.SendSystemNotice(fmt.Sprintf("当前未处于残影诀状态，无法施放%s，改用普通攻击。", skillName))
		} else if fabaoBlocked {
			s.SendSystemNotice(fabaoNotice)
		} else if cooldownRemaining > 0 {
			s.SendSystemNotice(fmt.Sprintf("技能【%s】尚在冷却中（剩余 %d 回合），改用普通攻击。", skillName, cooldownRemaining))
		}
		insufficientSP := consumeAllSP && p.SP < resolvePlayerMaxSP(p)
		if !silencedBlocked && !shadowStepBlocked && !fabaoBlocked && cooldownRemaining == 0 && insufficientSP {
			s.SendSystemNotice(fmt.Sprintf("怒气不足，无法施放%s，改用普通攻击。", skillName))
		}
		insufficientHP := (logic != nil && !logic.ShouldFallbackToNormalAttack() && !logic.MeetsMinHPRequirement(p.HP, effMaxHP)) || (logic != nil && !logic.AllowLowHPCast && costHP > 0 && p.HP <= costHP)
		if !silencedBlocked && !shadowStepBlocked && !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && insufficientHP {
			s.SendSystemNotice(fmt.Sprintf("气血不足，无法施放%s，改用普通攻击。", skillName))
		}
		missingOwnPet := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.TargetOwnPet && (b.pet == nil || b.pet.HP <= 0)
		missingEnemyPet := logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.TargetEnemyPet
		if !silencedBlocked && !shadowStepBlocked && !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && !insufficientHP && missingOwnPet {
			s.SendSystemNotice("当前没有存活的出战宠物，改用普通攻击。")
		} else if !silencedBlocked && !shadowStepBlocked && !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && !insufficientHP && missingEnemyPet {
			s.SendSystemNotice(fmt.Sprintf("%s仅对敌方宠物生效，改用普通攻击。", skillName))
		}
		if !silencedBlocked && !shadowStepBlocked && !fabaoBlocked && cooldownRemaining == 0 && !insufficientSP && !insufficientHP && !missingOwnPet && !missingEnemyPet && p.MP >= costMP && logic != nil && !logic.ShouldFallbackToNormalAttack() {
			var spentSP int32
			if consumeAllSP {
				spentSP = int32(p.SP)
				p.SP = 0
			} else {
				p.MP -= costMP
			}
			if costHP > 0 {
				if logic.AllowLowHPCast && costHP >= p.HP {
					costHP = p.HP - 1
					if costHP < 0 {
						costHP = 0
					}
				}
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
					canTargetAllyPet := logic.Scope == config.SkillScopeAlly && (logic.TargetMode == config.SkillTargetSingle || logic.IsDispel)
					includeAllyPets := logic.Scope == config.SkillScopeAlly && (logic.SelectLowestHPPercent || logic.TargetMode == config.SkillTargetAll || canTargetAllyPet)
					if includeAllyPets && b.pet != nil && b.pet.HP > 0 {
						candidates = append(candidates, buildPetConfigBattleStats(b.pet, isMagical))
						if canTargetAllyPet && cmd.TargetID == b.pet.ID {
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
				landedTargets := executePvEMultiHitEnemySkill(
					p, b.playerUnitID, caster, &b.playerBuffs, &b.cooldowns, &b.fabaoCastCounts, &b.fabaoEffect,
					enemy, logic, skillName, skillLevel, isMagical, costHP, costMP,
					b.syncPrimaryEnemy,
					func(actorID, actionType, hitCount, attackerEff, targetID, targetEff int32, name string, effects ...BattleEffect) {
						e.sendBattleActionWithHitsAndEffects(s, actorID, actionType, hitCount, attackerEff, targetID, targetEff, name, effects...)
					},
				)
				if len(landedTargets) > 0 {
					e.trySoloAttackFollowUpLocked(s, landedTargets, false)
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
					applyPvEEnemyHitDamage(&effects, b.enemies, logic, b.playerUnitID, int32(skillLevel), hit)
					if logic.PostHitStunTurns > 0 || logic.PostHitSilenceTurns > 0 || logic.PostHitPhysSealTurns > 0 {
						for i := range b.enemies {
							if b.enemies[i].ID == hit.TargetID && b.enemies[i].HP > 0 {
								effects = append(effects, applyPostHitStunAndSilence(logic, b.enemies[i].ID, b.enemies[i].HP, &b.enemies[i].Buffs, b.roundActedUnits[b.enemies[i].ID])...)
								effects = append(effects, applyPostHitPhysSealWithMastery(logic, skillLevel, b.enemies[i].ID, b.enemies[i].HP, p.TotalStats.SealHit, b.enemies[i].CurseResist, 0, &b.enemies[i].Buffs, b.roundActedUnits[b.enemies[i].ID])...)
								break
							}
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
				if debuffEffs, handled := tryApplyPvEEnemySkillDebuffs(logic, skillName, skillLevel, plan.Hits, dodgedTargets, b.enemies, p.TotalStats.SealHit, p.TotalStats.PoisonDamageBonus); handled {
					effects = append(effects, debuffEffs...)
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
				} else if logic.Buff.BuffType == config.BuffTypeShadowStep {
					effects = append(effects, applyShadowStepBuff(b.playerUnitID, &b.playerBuffs, skillLevel))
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
						markSelfDebuffUndispellable(&ab)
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
			if logic.ConsumesShadowStep {
				if clearEff, ok := consumeShadowStepBuff(b.playerUnitID, &b.playerBuffs); ok {
					effects = append(effects, clearEff)
				}
			}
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
			origEffects := effects
			helperID := ownPetID
			helperNeedsUnlock := helperID > 0
			if helperID <= 0 {
				for i := range b.enemies {
					if b.enemies[i].HP > 0 {
						helperID = b.enemies[i].ID
						helperNeedsUnlock = false
						break
					}
				}
			}
			if helperID <= 0 && len(b.enemies) > 0 {
				helperID = b.enemies[0].ID
				helperNeedsUnlock = true
			}
			attEff, tgtEff, sendEffects, extraUnlock := prepareSelfCastActionVisual(
				actType, b.playerUnitID, plan.AttackerEffect, plan.TargetEffect, effects, helperID, helperNeedsUnlock,
			)
			e.sendBattleActionWithEffects(s,
				b.playerUnitID,
				actType,
				attEff,
				actionTarget,
				tgtEff,
				skillName,
				sendEffects...,
			)
			if actType == battleActionSkill {
				unlocks := collectSameOwnerUnlockEffects(b.playerUnitID, b.playerUnitID, ownPetID, origEffects)
				if extraUnlock > 0 {
					unlocks = appendUniqueUnlockEffect(unlocks, extraUnlock)
				}
				if len(unlocks) > 0 {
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
					e.trySoloAttackFollowUpLocked(s, hitEnemyIDs, isGroupFollowUpSkill(logic))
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
		buffed.DamageBonus += calcNormalAttackDamageBonusFromBuffs(b.playerBuffs, isMagical)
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
			e.trySoloAttackFollowUpLocked(s, []int32{enemy.ID}, false)
		}
		if b.allEnemiesDead() {
			return false, BattleOutcomeVictory
		}
		return false, BattleOutcomeContinue
	}
}

func (e *Env) trySoloAttackFollowUpLocked(s Session, targetEnemyIDs []int32, isGroup bool) {
	p := s.Player()
	b := s.BattleState().Battle
	if p == nil || b == nil || p.HP <= 0 || len(targetEnemyIDs) == 0 {
		return
	}
	casterStats := buildConfigBattleStats(capturePlayerCombatantStats(p, b.playerUnitID), b.playerBuffs, false)
	firstTargetID, fVis, fName, fEffects, triggered := executePvEAttackFollowUp(
		p, casterStats, b.playerBuffs, b.enemies, &b.followUpHitThisRound, targetEnemyIDs, isGroup,
	)
	if !triggered {
		return
	}
	b.syncPrimaryEnemy()
	e.sendBattleActionWithEffects(s, b.playerUnitID, battleActionSkill, 0, firstTargetID, fVis, fName, fEffects...)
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
		if p.HP > 0 {
			pet.guardTargetID = b.playerUnitID
		}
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
			effects = applyConsumableRestoreEffects(resolvedTarget, &pet.HP, pet.MaxHP, &pet.MP, pet.MaxMP, &pet.Buffs, healAmount, manaAmount, isRevive, 0, 0)
			if isRevive && wasDead && pet.HP > 0 {
				pet.defending = false
				pet.guardTargetID = 0
			}
		} else {
			wasDead := p.HP <= 0
			targetHealRate := player.CollectPlayerEquipEffects(p).HealBonusRate()
			effects = applyConsumableRestoreEffects(resolvedTarget, &p.HP, p.TotalStats.MaxHP, &p.MP, p.TotalStats.MaxMP, &b.playerBuffs, healAmount, manaAmount, isRevive, 0, targetHealRate)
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
			if blocked, _ := isSkillSealedByBuffs(pet.Buffs, logic); blocked {
				if isPhysSealedBuffs(pet.Buffs) && logic.Formula.EffectType == config.EffectTypePhysicalDamage {
					s.SendSystemNotice("宠物处于物理封印状态，无法使用物理技能，已改为普通攻击。")
				} else {
					s.SendSystemNotice("宠物处于封法状态，无法使用技能，已改为普通攻击。")
				}
				return e.executePetNormalAttack(s, pet, targetID)
			}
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
				actionTarget, attEff, tgtEff, effects, noEnemy := executePvEPetEnemySkill(pet, logic, targetID, b.enemies)
				if noEnemy {
					return BattleOutcomeVictory
				}
				b.syncPrimaryEnemy()
				e.sendBattleActionWithEffects(s, pet.ID, battleActionSkill, attEff, actionTarget, tgtEff, logic.Name, effects...)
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
			origEffects := effects
			attEff, tgtEff, sendEffects, extraUnlock := prepareSelfCastActionVisual(
				actType, pet.ID, plan.AttackerEffect, plan.TargetEffect, effects, b.playerUnitID, true,
			)
			e.sendBattleActionWithEffects(s,
				pet.ID,
				actType,
				attEff,
				actionTarget,
				tgtEff,
				logic.Name,
				sendEffects...,
			)
			if actType == battleActionSkill {
				unlocks := collectSameOwnerUnlockEffects(pet.ID, b.playerUnitID, pet.ID, origEffects)
				if extraUnlock > 0 {
					unlocks = appendUniqueUnlockEffect(unlocks, extraUnlock)
				}
				if len(unlocks) > 0 {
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
