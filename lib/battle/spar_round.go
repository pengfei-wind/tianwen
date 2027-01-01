package battle

import (
	"fmt"
	"time"

	"tw_wind/config"
	"tw_wind/lib/player"
)

func (sb *SparBattle) completeRoundLocked() ([]battleOutboundPacket, []*sparFighter) {
	sb.manualTurnCtrl.stopLocked()
	sb.roundActionCount = 0
	sb.roundSync.reset()
	var roundFledFighters []*sparFighter
	out := make([]battleOutboundPacket, 0, len(sb.fighters)*6)
	for _, f := range sb.fighters {
		if f == nil {
			continue
		}
		f.defending = false
		f.guardTargetID = 0
		f.diedThisRound = false
		f.needTurnReopen = false
		if f.pet != nil {
			f.pet.defending = false
			f.pet.guardTargetID = 0
		}
	}

	sb.tickStartOfRoundPeriodicBuffsLocked(&out)

	fighterActed := make(map[*sparFighter]bool, len(sb.fighters))
	petActed := make(map[*battlePetCombatant]bool, len(sb.fighters))
	sb.roundActedUnits = make(map[int32]bool, len(sb.fighters)*2)

	if !sb.pendingEnd {
		for _, f := range sb.fighters {
			if f == nil {
				continue
			}
			if sb.canActFighter(f) && f.pendingCmd != nil && f.pendingCmd.cmd.Action == battleActionGuard && !isIncapacitatedBuffs(f.buffs) {
				var fallbackID int32
				if f.pet != nil && f.pet.HP > 0 {
					fallbackID = f.pet.ID
				}
				if tgtID := sb.resolveSparGuardTargetLocked(f.camp, f.unitID, f.pendingCmd.cmd.TargetID, fallbackID); tgtID != 0 {
					f.guardTargetID = tgtID
				}
				fighterActed[f] = true
				sb.roundActedUnits[f.unitID] = true
				f.pendingCmd = nil
			}
			if sb.canActPet(f) && f.pendingPetCmd != nil && f.pendingPetCmd.cmd.Action == battleActionGuard && !isIncapacitatedBuffs(f.pet.Buffs) && !isCharmedActionActive(f.pet.Buffs) {
				if tgtID := sb.resolveSparGuardTargetLocked(f.camp, f.pet.ID, f.pendingPetCmd.cmd.TargetID, f.unitID); tgtID != 0 {
					f.pet.guardTargetID = tgtID
				}
				petActed[f.pet] = true
				sb.roundActedUnits[f.pet.ID] = true
				f.pendingPetCmd = nil
			}
		}

		for _, f := range sb.fighters {
			if f == nil {
				continue
			}
			if sb.canActFighter(f) && f.pendingCmd != nil && f.pendingCmd.cmd.Action == battleActionDefend && !isIncapacitatedBuffs(f.buffs) {
				f.defending = true
				fighterActed[f] = true
				sb.roundActedUnits[f.unitID] = true
				spGain := applyBattleDefendSPGain(&f.sp, f.maxSP)
				sb.queueActionWithEffectsLocked(
					&out,
					f.unitID,
					battleActionClientFloat,
					0,
					0,
					0,
					"防御",
					defendBattleEffect(f.unitID, spGain),
				)
				f.pendingCmd = nil
			}
			if sb.canActPet(f) && f.pendingPetCmd != nil && f.pendingPetCmd.cmd.Action == battleActionDefend && !isIncapacitatedBuffs(f.pet.Buffs) && !isCharmedActionActive(f.pet.Buffs) {
				f.pet.defending = true
				petActed[f.pet] = true
				sb.roundActedUnits[f.pet.ID] = true
				sb.queueActionWithEffectsLocked(
					&out,
					f.pet.ID,
					battleActionClientFloat,
					0,
					0,
					0,
					"防御",
					defendBattleEffect(f.pet.ID, 0),
				)
				f.pendingPetCmd = nil
			}
		}
	}

	order := make([]sparActorEntry, 0, len(sb.fighters)*2)
	if !sb.pendingEnd {
		for i, f := range sb.fighters {
			if sb.canActFighter(f) && f.pendingCmd != nil {
				order = append(order, sparActorEntry{
					fighterIdx: i,
					isPet:      false,
					speed:      f.effectiveSpeed(),
				})
			}
			if sb.canActPet(f) && f.pendingPetCmd != nil {
				order = append(order, sparActorEntry{
					fighterIdx: i,
					isPet:      true,
					speed:      effectiveBattleSpeed(int32(f.pet.Stats.Speed), f.pet.Buffs),
				})
			}
		}
	}
	currentSparEntrySpeed := func(entry sparActorEntry) int32 {
		candidate := sb.fighters[entry.fighterIdx]
		if entry.isPet {
			if candidate == nil || candidate.pet == nil {
				return 0
			}
			return effectiveBattleSpeed(int32(candidate.pet.Stats.Speed), candidate.pet.Buffs)
		}
		if candidate == nil {
			return 0
		}
		return candidate.effectiveSpeed()
	}

	type sparRevivedActor struct {
		fighter *sparFighter
		isPet   bool
	}
	var immediateRevived []sparRevivedActor
	queuedReviveFighter := make(map[*sparFighter]bool)
	queuedRevivePet := make(map[*battlePetCombatant]bool)

	snapshotDeadCamp := func(camp int16) (map[*sparFighter]bool, map[*battlePetCombatant]bool) {
		deadF := make(map[*sparFighter]bool)
		deadP := make(map[*battlePetCombatant]bool)
		for _, cf := range sb.fighters {
			if cf == nil || cf.fled || cf.disconnected || cf.camp != camp {
				continue
			}
			if cf.hp <= 0 {
				deadF[cf] = true
			}
			if cf.pet != nil && cf.pet.HP <= 0 {
				deadP[cf.pet] = true
			}
		}
		return deadF, deadP
	}
	enqueueRevivedCamp := func(camp int16, deadF map[*sparFighter]bool, deadP map[*battlePetCombatant]bool) {
		for _, cf := range sb.fighters {
			if cf == nil || cf.fled || cf.disconnected || cf.camp != camp {
				continue
			}
			if deadF[cf] && cf.hp > 0 && !fighterActed[cf] && !queuedReviveFighter[cf] {
				queuedReviveFighter[cf] = true
				immediateRevived = append(immediateRevived, sparRevivedActor{fighter: cf, isPet: false})
			}
			if cf.pet != nil && deadP[cf.pet] && cf.pet.HP > 0 && !petActed[cf.pet] && !queuedRevivePet[cf.pet] {
				queuedRevivePet[cf.pet] = true
				immediateRevived = append(immediateRevived, sparRevivedActor{fighter: cf, isPet: true})
			}
		}
	}

	// 优先执行刚被复活且本回合尚未出手的同阵营单位（复用复活者速度位），其次按实时速度执行其余存活单位
	acted := make([]bool, len(order))
actionLoop:
	for {
		var (
			actor      *sparFighter
			isPet      bool
			fromRevive bool
		)
		if len(immediateRevived) > 0 {
			rv := immediateRevived[0]
			immediateRevived = immediateRevived[1:]
			actor = rv.fighter
			isPet = rv.isPet
			fromRevive = true
		} else {
			nextIdx := -1
			var bestSpeed int32
			for idx, entry := range order {
				if acted[idx] {
					continue
				}
				candidate := sb.fighters[entry.fighterIdx]
				eligible := false
				if entry.isPet {
					eligible = sb.canActPet(candidate) && !petActed[candidate.pet] && candidate.pendingPetCmd != nil
				} else {
					eligible = sb.canActFighter(candidate) && !fighterActed[candidate] && candidate.pendingCmd != nil
				}
				if !eligible {
					continue
				}
				spd := currentSparEntrySpeed(entry)
				if nextIdx < 0 || spd > bestSpeed {
					nextIdx = idx
					bestSpeed = spd
				}
			}
			if nextIdx < 0 {
				break
			}
			acted[nextIdx] = true
			entry := order[nextIdx]
			actor = sb.fighters[entry.fighterIdx]
			isPet = entry.isPet
		}

		if isPet {
			if !sb.canActPet(actor) || petActed[actor.pet] {
				continue
			}
			sub := actor.pendingPetCmd
			actor.pendingPetCmd = nil
			oppCamp := oppositeSparCamp(actor.camp)
			oppDead := sb.pendingEnd || sb.campAliveCountLocked(oppCamp) == 0
			if sub == nil && fromRevive && !oppDead {
				sub = sb.buildSparRevivedPetAttackCmdLocked(actor)
			}
			if sub == nil {
				continue
			}

			if oppDead {
				if !sb.pendingEnd {
					sb.pendingEnd = true
					sb.winnerCamp = actor.camp
				}
				if !canActAfterEnemiesDead(sub.cmd, sub.logic) || isIncapacitatedBuffs(actor.pet.Buffs) || isCharmedActionActive(actor.pet.Buffs) {
					refundSubmittedBattleConsumable(actor.session, sub, &out)
					continue
				}
				if sub.cmd.Action == battleActionSkill && !canCastAllySkillPostVictory(sub.logic, actor.pet.MP, actor.pet.Cooldowns, actor.pet, nil, nil) {
					continue
				}
				petActed[actor.pet] = true
				deadF, deadP := snapshotDeadCamp(actor.camp)
				sb.executeSparPetActionLocked(&out, actor, sub)
				enqueueRevivedCamp(actor.camp, deadF, deadP)
				continue
			}
			petActed[actor.pet] = true
			sb.roundActedUnits[actor.pet.ID] = true
			if isIncapacitatedBuffs(actor.pet.Buffs) {
				sb.queueActionWithEffectsLocked(
					&out,
					actor.pet.ID,
					battleActionClientInstant,
					0,
					actor.pet.ID,
					0,
					incapacitatedActionName(actor.pet.Buffs),
					actionMarkerBattleEffect(actor.pet.ID),
				)
				continue
			}
			deadF, deadP := snapshotDeadCamp(actor.camp)
			if isCharmedActionActive(actor.pet.Buffs) {
				refundSubmittedBattleConsumable(actor.session, sub, &out)
				sb.executeCharmedSparPetAttackLocked(&out, actor)
			} else {
				sb.executeSparPetActionLocked(&out, actor, sub)
			}
			enqueueRevivedCamp(actor.camp, deadF, deadP)
			if !sb.pendingEnd && sb.campAliveCountLocked(oppCamp) == 0 {
				sb.pendingEnd = true
				sb.winnerCamp = actor.camp
			} else if !sb.pendingEnd && sb.campAliveCountLocked(actor.camp) == 0 {
				sb.pendingEnd = true
				sb.winnerCamp = oppCamp
			}
			continue
		}

		if !sb.canActFighter(actor) || fighterActed[actor] {
			continue
		}
		sub := actor.pendingCmd
		actor.pendingCmd = nil

		oppCamp := oppositeSparCamp(actor.camp)
		var target *sparFighter
		var targetPet *battlePetCombatant
		oppDead := sb.pendingEnd || sb.campAliveCountLocked(oppCamp) == 0
		if sub == nil && fromRevive && !oppDead {
			sub = sb.buildSparRevivedPlayerCmdLocked(actor)
		}
		if sub == nil {
			continue
		}
		if !oppDead {
			target, targetPet = sb.resolveEnemyTargetLocked(actor.camp, sub.cmd.TargetID)
			oppDead = target == nil && targetPet == nil
		}
		if oppDead {
			if !sb.pendingEnd {
				sb.pendingEnd = true
				sb.winnerCamp = actor.camp
			}
			if !canActAfterEnemiesDead(sub.cmd, sub.logic) || isIncapacitatedBuffs(actor.buffs) {
				refundSubmittedBattleConsumable(actor.session, sub, &out)
				continue
			}
			if sub.cmd.Action == battleActionSkill && !canCastAllySkillPostVictory(sub.logic, actor.mp, actor.cooldowns, actor.pet, actor.player, actor.fabaoCastCounts) {
				continue
			}
			fighterActed[actor] = true
			deadF, deadP := snapshotDeadCamp(actor.camp)
			sb.executeFighterActionLocked(&out, actor, nil, nil, sub)
			enqueueRevivedCamp(actor.camp, deadF, deadP)
			continue
		}

		fighterActed[actor] = true
		sb.roundActedUnits[actor.unitID] = true
		if isIncapacitatedBuffs(actor.buffs) {
			markerTarget := actor.unitID
			if target != nil {
				markerTarget = target.unitID
			} else if targetPet != nil {
				markerTarget = targetPet.ID
			}
			sb.queueActionWithEffectsLocked(
				&out,
				actor.unitID,
				battleActionClientInstant,
				0,
				markerTarget,
				0,
				incapacitatedActionName(actor.buffs),
				actionMarkerBattleEffect(actor.unitID),
			)
			continue
		}

		deadF, deadP := snapshotDeadCamp(actor.camp)
		fledNow := sb.executeFighterActionLocked(&out, actor, target, targetPet, sub)
		if fledNow {
			remainingAlive := 0
			for _, cf := range sb.fighters {
				if cf == nil || cf == actor || cf.camp != actor.camp {
					continue
				}
				if sb.canActFighter(cf) || sb.canActPet(cf) {
					remainingAlive++
				}
			}
			if remainingAlive == 0 {
				sb.pendingEnd = true
				sb.winnerCamp = oppositeSparCamp(actor.camp)
				sb.fledUnitID = actor.unitID
				sb.fledName = actor.name
				break actionLoop
			}
			actor.fled = true
			actor.restored = true
			actor.clearManualAuto()
			refundSubmittedBattleConsumable(actor.session, actor.pendingPetCmd, &out)
			actor.pendingCmd = nil
			actor.pendingPetCmd = nil
			sb.emitAllActiveLocked(&out, newBattleUnitFledPacket(actor.unitID))
			if actor.pet != nil {
				sb.emitAllActiveLocked(&out, newBattleUnitFledPacket(actor.pet.ID))
			}
			roundFledFighters = append(roundFledFighters, actor)
			continue
		}
		enqueueRevivedCamp(actor.camp, deadF, deadP)
		if !sb.pendingEnd && sb.campAliveCountLocked(oppCamp) == 0 {
			sb.pendingEnd = true
			sb.winnerCamp = actor.camp
		} else if !sb.pendingEnd && sb.campAliveCountLocked(actor.camp) == 0 {
			sb.pendingEnd = true
			sb.winnerCamp = oppCamp
		}
	}

	// 清理本回合倒地且未被复活的残留指令，避免跨回合残留并退还预输入药品
	for _, f := range sb.fighters {
		if f != nil {
			refundSubmittedBattleConsumable(f.session, f.pendingCmd, &out)
			refundSubmittedBattleConsumable(f.session, f.pendingPetCmd, &out)
			f.pendingCmd = nil
			f.pendingPetCmd = nil
		}
	}

	if !sb.pendingEnd {
		for _, f := range sb.fighters {
			if f == nil || f.fled || f.disconnected {
				continue
			}
			sb.tickFighterEndOfRoundLocked(&out, f)
			if sb.campAliveCountLocked(f.camp) == 0 && !sb.pendingEnd {
				sb.pendingEnd = true
				sb.winnerCamp = oppositeSparCamp(f.camp)
			}
		}
	}

	sb.awaitingAck = true
	for _, f := range sb.fighters {
		if f != nil {
			f.ackReceived = false
			if f.diedThisRound {
				sb.markAutoRestoreOnDeathLocked(f)
			}
		}
	}
	var fallbackActorID int32
	for _, f := range sb.fighters {
		if sb.isActiveFighter(f) {
			fallbackActorID = f.unitID
			break
		}
	}
	if fallbackActorID == 0 && len(sb.fighters) > 0 && sb.fighters[0] != nil {
		fallbackActorID = sb.fighters[0].unitID
	}
	if actorID, syncEffects, ok := sb.roundSync.buildRoundEndBarrier(fallbackActorID); ok {
		sb.queueRawSyncActionLocked(&out, actorID, syncEffects...)
	}
	sb.scheduleAckTimeoutLocked(sb.round)
	sb.emitAllActiveLocked(&out, newBattleRoundPlayPacket(sb.round))
	return out, roundFledFighters
}

func (sb *SparBattle) resolveEnemyTargetLocked(myCamp int16, desiredTargetID int32) (*sparFighter, *battlePetCombatant) {
	if desiredTargetID > 0 {
		if tf := sb.findFighterByUnitIDLocked(desiredTargetID); tf != nil && tf.camp != myCamp && sb.canActFighter(tf) {
			return tf, nil
		}
		if pOwner, pet := sb.findPetByUnitIDLocked(desiredTargetID); pOwner != nil && pOwner.camp != myCamp && pet != nil && sb.canActPet(pOwner) {
			return nil, pet
		}
	}
	if opp := sb.firstLivingEnemyLocked(myCamp); opp != nil {
		return opp, nil
	}
	if _, oppPet := sb.firstLivingEnemyPetLocked(myCamp); oppPet != nil {
		return nil, oppPet
	}
	return nil, nil
}

func (sb *SparBattle) executeFighterActionLocked(out *[]battleOutboundPacket, actor, target *sparFighter, targetPet *battlePetCombatant, sub *battleSubmittedCommand) bool {
	cmd := sub.cmd
	switch cmd.Action {
	case battleActionDefend:
		actor.defending = true
		spGain := applyBattleDefendSPGain(&actor.sp, actor.maxSP)
		sb.queueActionWithEffectsLocked(
			out,
			actor.unitID,
			battleActionClientFloat,
			0,
			0,
			0,
			"防御",
			defendBattleEffect(actor.unitID, spGain),
		)

	case battleActionClientFlee, battleActionFlee:
		if rollBattleFleeSuccess(actor.player) {
			sb.queueActionWithEffectsLocked(
				out,
				actor.unitID,
				battleActionClientFloat,
				0,
				0,
				0,
				"逃跑成功",
				fleeSuccessBattleEffect(actor.unitID),
			)
			return true
		}
		if actor.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: actor.session,
				pkt: newSystemNoticePacket("逃跑失败！"),
			})
		}
		sb.queueActionWithEffectsLocked(
			out,
			actor.unitID,
			battleActionClientFloat,
			0,
			0,
			0,
			"逃跑失败",
			fleeFailedBattleEffect(actor.unitID),
		)

	case battleCmdSummonPet, battleCmdRecallPet:
		if actor.session != nil {
			*out = append(*out, battleOutboundPacket{
				dst: actor.session,
				pkt: newSystemNoticePacket("当前战斗暂不支持中途更换出战宠物。"),
			})
		}
		sb.queueActionWithEffectsLocked(
			out,
			actor.unitID,
			battleActionClientInstant,
			0,
			0,
			0,
			"召唤",
			actionMarkerBattleEffect(actor.unitID),
		)

	case battleActionUseItem:
		sb.applySparConsumableLocked(out, actor.camp, actor.unitID, actor.baseStats.EquipEffects.HealBonusRate(), actor, &actor.hp, actor.maxHP, &actor.mp, actor.maxMP, &actor.buffs, sub)

	case battleActionSkill:
		if sb.executeSparSkillLocked(out, actor, target, targetPet, sub) {
			return false
		}
		sb.executeSparNormalAttackLocked(out, actor, target, targetPet)

	default:
		sb.executeSparNormalAttackLocked(out, actor, target, targetPet)
	}
	return false
}

func (sb *SparBattle) executeSparPetActionLocked(out *[]battleOutboundPacket, owner *sparFighter, sub *battleSubmittedCommand) {
	if owner == nil || owner.pet == nil || owner.pet.HP <= 0 {
		return
	}
	pet := owner.pet
	switch sub.cmd.Action {
	case battleActionDefend:
		pet.defending = true
		sb.queueActionWithEffectsLocked(
			out,
			pet.ID,
			battleActionClientFloat,
			0,
			0,
			0,
			"防御",
			defendBattleEffect(pet.ID, 0),
		)
	case battleActionGuard:
		if tgtID := sb.resolveSparGuardTargetLocked(owner.camp, pet.ID, sub.cmd.TargetID, owner.unitID); tgtID != 0 {
			pet.guardTargetID = tgtID
		}
	case battleActionUseItem:
		sb.applySparConsumableLocked(out, owner.camp, pet.ID, 0, nil, &pet.HP, pet.MaxHP, &pet.MP, pet.MaxMP, &pet.Buffs, sub)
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
				sb.executeSparPetNormalAttackLocked(out, owner, pet, sub.cmd.TargetID)
				return
			}
			if !config.PetOwnsSkill(pet.ModelID, logic.ClientID) {
				sb.executeSparPetNormalAttackLocked(out, owner, pet, sub.cmd.TargetID)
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
				sb.executeSparPetNormalAttackLocked(out, owner, pet, sub.cmd.TargetID)
				return
			}
			if pet.MP < logic.CostMP {
				if owner.session != nil && !owner.session.IsClosed() {
					*out = append(*out, battleOutboundPacket{
						dst: owner.session,
						pkt: newSystemNoticePacket(fmt.Sprintf("宠物真气不足（需 %d，当前 %d），已改为普通攻击。", logic.CostMP, pet.MP)),
					})
				}
				sb.executeSparPetNormalAttackLocked(out, owner, pet, sub.cmd.TargetID)
				return
			}

			if logic.Scope == config.SkillScopeEnemy {
				isMagical := logic.Formula.EffectType == config.EffectTypeMagicalDamage
				caster := buildPetConfigBattleStats(pet, isMagical)
				primaryFighter, primaryPet := sb.resolveEnemyTargetLocked(owner.camp, sub.cmd.TargetID)
				if primaryFighter == nil && primaryPet == nil {
					return
				}
				primaryID := int32(0)
				if primaryFighter != nil {
					primaryID = primaryFighter.unitID
				} else {
					primaryID = primaryPet.ID
				}
				var candidates []config.BattleStats
				for _, opp := range sb.fighters {
					if opp == nil || opp.camp == owner.camp || !sb.canActFighter(opp) {
						continue
					}
					st := opp.toCombatStats(isMagical)
					player.ApplyFabaoDefendPetModifiers(&st, opp.player, isFabaoEffectActive(opp.fabaoEffect))
					candidates = append(candidates, st)
				}
				for _, opp := range sb.fighters {
					if opp == nil || opp.camp == owner.camp || opp.pet == nil || !sb.canActPet(opp) {
						continue
					}
					candidates = append(candidates, buildPetConfigBattleStats(opp.pet, isMagical))
				}
				pet.MP -= logic.CostMP
				if pet.MP < 0 {
					pet.MP = 0
				}
				plan := logic.Execute(caster, 1, primaryID, candidates)
				isGroupAttack := isGroupSkillAttack(logic, collectSkillHitTargetSet(plan.Hits, primaryID))
				var effects []BattleEffect
				if mpEff, ok := resourceBattleEffect(pet.ID, "MP", logic.CostMP); ok {
					effects = append(effects, mpEff)
				}
				dotBuff, hasDot := buildSkillDotBuff(logic, 1)
				var magicHitFighters []*sparFighter
				seenMagicFighter := make(map[int32]bool)
				type petSkillParryEntry struct {
					fighter *sparFighter
					spec    parryCounterSpec
				}
				var parriedFighters []petSkillParryEntry
				seenParryFighter := make(map[int32]bool)
				for _, hit := range plan.Hits {
					tf := sb.findFighterByUnitIDLocked(hit.TargetID)
					if tf != nil && tf.camp != owner.camp && sb.canActFighter(tf) {
						if hit.IsDodged {
							effects = append(effects, textBattleEffect(tf.unitID, "闪避"))
							continue
						}
						if spec, ok := tryRollSparSkillParry(logic, tf.player, tf.skills, tf.buffs, tf.hp); ok {
							effects = append(effects, textBattleEffect(tf.unitID, "招架"))
							if !seenParryFighter[tf.unitID] {
								seenParryFighter[tf.unitID] = true
								parriedFighters = append(parriedFighters, petSkillParryEntry{fighter: tf, spec: spec})
							}
							continue
						}
						var guard sparGuardRef
						guarded := false
						if !isGroupAttack {
							guard, guarded = sb.findActiveGuardForTargetLocked(tf.camp, tf.unitID, 0, false)
						}
						targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, tf.defending, guarded && guard.hp != nil, false)
						effects = append(effects, sb.applySparFighterDamageLocked(tf, targetDmg, false, true)...)
						if guarded && guard.hp != nil {
							sb.queueGuardInterceptLocked(out, guard.unitID, tf.unitID)
							effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
						}
						if isMagical && !seenMagicFighter[tf.unitID] {
							seenMagicFighter[tf.unitID] = true
							magicHitFighters = append(magicHitFighters, tf)
						}
						if tf.hp > 0 && hasDot {
							effects = append(effects, applyTimedBuffWithVisual(tf.unitID, &tf.buffs, dotBuff, dotBuff.DisplayText))
						}
						continue
					}
					pOwner, tp := sb.findPetByUnitIDLocked(hit.TargetID)
					if pOwner != nil && pOwner.camp != owner.camp && tp != nil && sb.canActPet(pOwner) {
						if hit.IsDodged {
							effects = append(effects, textBattleEffect(tp.ID, "闪避"))
							continue
						}
						targetDmg, _ := config.ResolveDefenseAndGuard(hit.Amount, tp.defending, false, false)
						effects = append(effects, applyBattleDamageToPetWithBuffs(tp, targetDmg)...)
						if tp.HP > 0 && hasDot {
							effects = append(effects, applyTimedBuffWithVisual(tp.ID, &tp.Buffs, dotBuff, dotBuff.DisplayText))
						}
					}
				}
				applySkillCooldown(&pet.Cooldowns, logic)
				appendSkillCooldownApplyEffect(&effects, pet.ID, logic)
				actionTarget := primaryID
				if len(plan.Hits) > 0 {
					actionTarget = plan.Hits[0].TargetID
				}
				sb.queueActionWithEffectsLocked(
					out,
					pet.ID,
					battleActionSkill,
					plan.AttackerEffect,
					actionTarget,
					plan.TargetEffect,
					logic.Name,
					effects...,
				)
				for _, pe := range parriedFighters {
					if pet.HP <= 0 {
						break
					}
					if pe.fighter == nil || pe.fighter.hp <= 0 || isIncapacitatedBuffs(pe.fighter.buffs) {
						continue
					}
					sb.emitSparParryCounterLocked(out, pe.fighter, nil, pet, pe.spec)
				}
				for _, mf := range magicHitFighters {
					sb.trySparMagicDamageHealLocked(out, mf)
				}
				return
			}

			caster := buildPetConfigBattleStats(pet, true)
			var candidates []config.BattleStats
			primaryTargetID := owner.unitID
			hasTarget := false

			if logic.IsRevive {
				for _, ally := range sb.fighters {
					if ally == nil || ally.camp != owner.camp || !sb.isActiveFighter(ally) {
						continue
					}
					candidates = append(candidates, ally.toCombatStats(true))
					if ally.unitID == sub.cmd.TargetID {
						primaryTargetID = ally.unitID
						hasTarget = true
					}
				}
				for _, ally := range sb.fighters {
					if ally == nil || ally.camp != owner.camp || !sb.isActiveFighter(ally) || ally.pet == nil {
						continue
					}
					candidates = append(candidates, buildPetConfigBattleStats(ally.pet, true))
					if ally.pet.ID == sub.cmd.TargetID {
						primaryTargetID = ally.pet.ID
						hasTarget = true
					}
				}
				if sub.isAuto || !sub.cmd.Manual || !hasTarget {
					primaryTargetID = sb.pickSparPetReviveTargetLocked(owner)
				}
			} else {
				for _, ally := range sb.fighters {
					if ally == nil || ally.camp != owner.camp || !sb.isActiveFighter(ally) || ally.hp <= 0 {
						continue
					}
					candidates = append(candidates, ally.toCombatStats(true))
					if ally.unitID == sub.cmd.TargetID {
						primaryTargetID = ally.unitID
						hasTarget = true
					}
				}
				for _, ally := range sb.fighters {
					if ally == nil || ally.camp != owner.camp || !sb.isActiveFighter(ally) || ally.pet == nil || ally.pet.HP <= 0 {
						continue
					}
					candidates = append(candidates, buildPetConfigBattleStats(ally.pet, true))
					if ally.pet.ID == sub.cmd.TargetID {
						primaryTargetID = ally.pet.ID
						hasTarget = true
					}
				}
				if !hasTarget {
					if owner.hp > 0 {
						primaryTargetID = owner.unitID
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
					sb.applySparAllyReviveOrHealLocked(&effects, owner.camp, hit.TargetID, hit.Amount)
				} else {
					sb.applySparAllyHealWithDispelLocked(&effects, owner.camp, hit.TargetID, hit.Amount, logic.IsDispel)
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
				actType, pet.ID, plan.AttackerEffect, plan.TargetEffect, effects, owner.unitID, true,
			)
			sb.queueActionWithEffectsLocked(
				out,
				pet.ID,
				actType,
				attEff,
				actionTarget,
				tgtEff,
				logic.Name,
				sendEffects...,
			)
			if actType == battleActionSkill {
				unlocks := collectSameOwnerUnlockEffects(pet.ID, owner.unitID, pet.ID, origEffects)
				if extraUnlock > 0 {
					unlocks = appendUniqueUnlockEffect(unlocks, extraUnlock)
				}
				if len(unlocks) > 0 {
					sb.queueActionWithEffectsLocked(out, 0, battleActionClientFloat, 0, 0, 0, logic.Name, unlocks...)
				}
			}
			return
		}
		sb.executeSparPetNormalAttackLocked(out, owner, pet, sub.cmd.TargetID)
	default:
		sb.executeSparPetNormalAttackLocked(out, owner, pet, sub.cmd.TargetID)
	}
}

func (sb *SparBattle) applySparAllyHealLocked(effects *[]BattleEffect, camp int16, targetID, amount int32) {
	sb.applySparAllyHealWithDispelLocked(effects, camp, targetID, amount, false)
}

func (sb *SparBattle) applySparAllyHealWithDispelLocked(effects *[]BattleEffect, camp int16, targetID, amount int32, dispel bool) {
	for _, ally := range sb.fighters {
		if ally == nil || ally.camp != camp || !sb.isActiveFighter(ally) {
			continue
		}
		if ally.unitID == targetID && ally.hp > 0 {
			if dispel {
				*effects = append(*effects, dispelNegativeBuffsFromTarget(ally.unitID, &ally.hp, ally.maxHP, &ally.buffs)...)
			}
			actual := applyBattleHealToHP(&ally.hp, effectiveBattleMaxHP(ally.maxHP, ally.buffs), amount)
			*effects = append(*effects, healingBattleEffect(ally.unitID, actual))
			return
		}
		if ally.pet != nil && ally.pet.ID == targetID && ally.pet.HP > 0 {
			if dispel {
				*effects = append(*effects, dispelNegativeBuffsFromTarget(ally.pet.ID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs)...)
			}
			actual := applyBattleHealToHP(&ally.pet.HP, effectiveBattleMaxHP(ally.pet.MaxHP, ally.pet.Buffs), amount)
			*effects = append(*effects, healingBattleEffect(ally.pet.ID, actual))
			return
		}
	}
}

func (sb *SparBattle) applySparAllyReviveOrHealLocked(effects *[]BattleEffect, camp int16, targetID, amount int32) {
	for _, ally := range sb.fighters {
		if ally == nil || ally.camp != camp || !sb.isActiveFighter(ally) {
			continue
		}
		if ally.unitID == targetID {
			revEff, revived := applySkillReviveOrHealEffects(ally.unitID, &ally.hp, ally.maxHP, &ally.buffs, amount)
			*effects = append(*effects, revEff...)
			if revived {
				ally.defending = false
				ally.guardTargetID = 0
			}
			return
		}
		if ally.pet != nil && ally.pet.ID == targetID {
			revEff, revived := applySkillReviveOrHealEffects(ally.pet.ID, &ally.pet.HP, ally.pet.MaxHP, &ally.pet.Buffs, amount)
			*effects = append(*effects, revEff...)
			if revived {
				ally.pet.defending = false
				ally.pet.guardTargetID = 0
			}
			return
		}
	}
}

func (sb *SparBattle) executeSparPetNormalAttackLocked(out *[]battleOutboundPacket, owner *sparFighter, pet *battlePetCombatant, targetID int32) {
	target, targetPet := sb.resolveEnemyTargetLocked(owner.camp, targetID)
	if target == nil && targetPet == nil {
		return
	}
	attacker := buildPetConfigBattleStats(pet, false)
	if target != nil {
		defender := target.toCombatStats(false)
		player.ApplyFabaoDefendPetModifiers(&defender, target.player, isFabaoEffectActive(target.fabaoEffect))
		player.ApplyFabaoRandomDefendModifiers(&defender, target.player, false, false, isBackRowBattlePos(pet.Position))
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
		if parried && target.hp > 0 && pet.HP > 0 && !isIncapacitatedBuffs(target.buffs) {
			sb.emitSparParryCounterLocked(out, target, nil, pet, parrySpec)
		}
		return
	}
	defender := buildPetConfigBattleStats(targetPet, false)
	hit := config.ResolveDamageHit(attacker, defender, config.NormalAttackSpec())
	var effects []BattleEffect
	actType, attEff := battleActionNormal, int32(0)
	if hit.IsDodged {
		effects = append(effects, textBattleEffect(targetPet.ID, "闪避"))
	} else {
		guard, guarded := sb.findActiveGuardForTargetLocked(targetPet.Camp, targetPet.ID, 0, false)
		targetDmg, guardDmg := config.ResolveDefenseAndGuard(hit.Amount, targetPet.defending, guarded && guard.hp != nil, false)
		effects = append(effects, applyBattleDamageToPetWithBuffs(targetPet, targetDmg)...)
		if guarded && guard.hp != nil {
			sb.queueGuardInterceptLocked(out, guard.unitID, targetPet.ID)
			effects = append(effects, sb.applySparGuardDamageLocked(guard, guardDmg)...)
			actType, attEff = resolveGuardedAttackVisuals(actType, attEff)
		}
	}
	sb.queueActionWithEffectsLocked(
		out,
		pet.ID,
		actType,
		attEff,
		targetPet.ID,
		0,
		trialNormalAttackName,
		effects...,
	)
}

// queueGuardInterceptLocked 在切磋受击瞬间下发护卫者冲向目标身前格挡的同步动作
func (sb *SparBattle) queueGuardInterceptLocked(out *[]battleOutboundPacket, guardID, targetID int32) {
	if guardID <= 0 || targetID <= 0 {
		return
	}
	sb.queueActionWithEffectsLocked(
		out,
		guardID,
		battleActionClientInstant,
		2,
		targetID,
		0,
		"护卫",
		guardBlockBattleEffects(guardID, targetID)...,
	)
}

func (sb *SparBattle) advanceNextRoundLocked() []battleOutboundPacket {
	sb.awaitingAck = false
	sb.round++
	sb.followUpHitThisRound = nil
	for _, f := range sb.fighters {
		if f != nil {
			f.pendingCmd = nil
			f.pendingPetCmd = nil
			f.defending = false
			f.guardTargetID = 0
			f.ackReceived = false
			if f.pet != nil {
				f.pet.defending = false
				f.pet.guardTargetID = 0
			}
		}
	}
	sb.turnOpenedAt = time.Now()
	out := make([]battleOutboundPacket, 0, len(sb.fighters)+len(sb.spectators)+1)
	var startEffects []BattleEffect
	for _, f := range sb.fighters {
		if sb.isActiveFighter(f) {
			startEffects = append(startEffects, collectStartOfRoundManaRegenEffects(f.unitID, f.hp, &f.mp, f.maxMP, f.buffs, f.baseStats.EquipEffects)...)
			if f.pet != nil && f.pet.HP > 0 {
				startEffects = append(startEffects, collectStartOfRoundManaRegenEffects(f.pet.ID, f.pet.HP, &f.pet.MP, f.pet.MaxMP, f.pet.Buffs, battleEquipEffects{})...)
			}
		}
	}
	if len(startEffects) > 0 {
		sb.emitAllActiveLocked(&out, newBattleImmediateEffectsPacket(startEffects...))
	}
	for i, f := range sb.fighters {
		if sb.isActiveFighter(f) && !f.session.IsClosed() {
			for _, availPkt := range buildBattleSkillAvailabilityPackets(&f.skillAvail, battleSkillAvailContext{
				Player:            f.player,
				HP:                f.hp,
				MaxHP:             effectiveBattleMaxHP(f.maxHP, f.buffs),
				MP:                f.mp,
				SP:                f.sp,
				MaxSP:             f.maxSP,
				Cooldowns:         f.cooldowns,
				FabaoUsedCounts:   f.fabaoCastCounts,
				OwnPet:            f.pet,
				HasLivingEnemyPet: sb.hasLivingEnemyPetLocked(f.camp),
				Buffs:             f.buffs,
			}) {
				out = append(out, battleOutboundPacket{dst: f.session, pkt: availPkt})
			}
			enterCountdown := int32(30)
			if f.autoBattle && f.restoreClientAuto {
				enterCountdown = 1
			}
			out = append(out, battleOutboundPacket{dst: f.session, pkt: newEnterTurnCountdownPacket(f.unitID, sb.round, enterCountdown)})
			if f.autoBattle {
				sb.scheduleFighterAutoTurnLocked(i, sb.round)
			}
		}
	}
	sb.scheduleManualTurnTimeoutLocked(sb.round)
	appendSpectatorEnterTurn(&out, sb.spectators, sb.round)
	return out
}

func (sb *SparBattle) handleAckTimeout(expectedRound int32) {
	if sb == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished || !sb.awaitingAck || sb.round != expectedRound {
		sb.mu.Unlock()
		return
	}
	sb.stopAckTimerLocked()
	if sb.pendingEnd {
		sb.stopAllAutoTimersLocked()
		sb.finished = true
		winnerCamp := sb.winnerCamp
		fledUnitID := sb.fledUnitID
		fledName := sb.fledName
		sb.mu.Unlock()
		sb.finishWithOutcome(winnerCamp, fledUnitID, fledName, "")
		return
	}
	for _, f := range sb.fighters {
		if sb.isActiveFighter(f) && !f.ackReceived {
			f.needTurnReopen = true
		}
	}
	out := sb.advanceNextRoundLocked()
	sb.mu.Unlock()

	flushBattleOutboundPackets(out)
}

// HandleAck 记录动画播放确认，在线参战方全员确认后推进或结束切磋
func (sb *SparBattle) HandleAck(s Session) {
	if sb == nil || s == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished {
		sb.mu.Unlock()
		return
	}
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		sb.mu.Unlock()
		return
	}
	f := sb.fighters[idx]
	if !sb.isActiveFighter(f) {
		sb.mu.Unlock()
		return
	}
	if !sb.awaitingAck {
		var out []battleOutboundPacket
		if f.needTurnReopen && !sb.pendingEnd {
			f.needTurnReopen = false
			if f.pendingCmd == nil && !f.autoBattle && !f.session.IsClosed() {
				out = append(out, battleOutboundPacket{dst: f.session, pkt: newBattleEnterTurnPacket(f.unitID, sb.round)})
				sb.scheduleManualTurnTimeoutLocked(sb.round)
			}
		}
		sb.mu.Unlock()
		flushBattleOutboundPackets(out)
		return
	}
	f.ackReceived = true
	if !sb.allActiveAckedLocked() {
		sb.mu.Unlock()
		return
	}

	sb.stopAckTimerLocked()
	if sb.pendingEnd {
		sb.stopAllAutoTimersLocked()
		sb.finished = true
		winnerCamp := sb.winnerCamp
		fledUnitID := sb.fledUnitID
		fledName := sb.fledName
		sb.mu.Unlock()
		sb.finishWithOutcome(winnerCamp, fledUnitID, fledName, "")
		return
	}

	out := sb.advanceNextRoundLocked()
	sb.mu.Unlock()

	flushBattleOutboundPackets(out)
}

// HandleDisconnect 参战方掉线时清理其状态，同阵营全灭时结束切磋
func (sb *SparBattle) HandleDisconnect(s Session) {
	if sb == nil || s == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished {
		sb.mu.Unlock()
		return
	}
	dcIdx := sb.fighterIndexLocked(s)
	if dcIdx < 0 {
		sb.mu.Unlock()
		return
	}
	dc := sb.fighters[dcIdx]
	if dc == nil || dc.disconnected || dc.fled {
		sb.mu.Unlock()
		return
	}
	dc.disconnected = true
	dc.clearManualAuto()
	dc.pendingCmd = nil
	dc.pendingPetCmd = nil
	dc.needTurnReopen = false
	dc.stopAutoTimer()

	if sb.campAliveCountLocked(dc.camp) == 0 {
		sb.stopAckTimerLocked()
		sb.stopAllAutoTimersLocked()
		sb.finished = true
		winnerCamp := oppositeSparCamp(dc.camp)
		dcName := dc.name
		sb.mu.Unlock()
		sb.finishWithOutcome(winnerCamp, 0, "", dcName)
		return
	}

	dc.restored = true
	var out []battleOutboundPacket
	var finishNow bool
	var endWinnerCamp int16
	var endFledID int32
	var endFledName string
	appendSpectatorPacket(&out, sb.spectators, newBattleUnitFledPacket(dc.unitID))
	if dc.pet != nil {
		appendSpectatorPacket(&out, sb.spectators, newBattleUnitFledPacket(dc.pet.ID))
	}
	var fledFighters []*sparFighter
	if sb.awaitingAck && sb.allActiveAckedLocked() {
		sb.stopAckTimerLocked()
		if sb.pendingEnd {
			sb.stopAllAutoTimersLocked()
			sb.finished = true
			finishNow = true
			endWinnerCamp = sb.winnerCamp
			endFledID = sb.fledUnitID
			endFledName = sb.fledName
		} else {
			out = append(out, sb.advanceNextRoundLocked()...)
		}
	} else if !sb.awaitingAck && !sb.pendingEnd && sb.allLivingReadyLocked() {
		var roundOut []battleOutboundPacket
		roundOut, fledFighters = sb.completeRoundLocked()
		out = append(out, roundOut...)
	}
	toggleSyncs := sb.drainPendingToggleSyncsLocked()
	sb.mu.Unlock()

	sb.releaseSingleSparFighter(dc, "")
	if finishNow {
		sb.finishWithOutcome(endWinnerCamp, endFledID, endFledName, "")
		return
	}
	flushBattleOutboundPackets(out)
	flushPendingToggleSyncs(toggleSyncs)
	for _, ff := range fledFighters {
		sb.releaseSingleSparFighter(ff, "你在切磋中逃跑（判负），已主动撤离切磋，状态已恢复。")
	}
}

func (sb *SparBattle) finishWithOutcome(winnerCamp int16, fledUnitID int32, fledName, disconnectedName string) {
	sb.mu.Lock()
	sb.stopAckTimerLocked()
	sb.stopAllAutoTimersLocked()
	toRestore := make([]*sparFighter, 0, len(sb.fighters))
	sessions := make([]Session, 0, len(sb.fighters))
	var camp1Leader, camp2Leader *sparFighter
	var camp1Count, camp2Count int
	for _, f := range sb.fighters {
		if f == nil {
			continue
		}
		if f.camp == 1 {
			camp1Count++
			if camp1Leader == nil {
				camp1Leader = f
			}
		}
		if f.camp == 2 {
			camp2Count++
			if camp2Leader == nil {
				camp2Leader = f
			}
		}
		if !f.restored {
			f.restored = true
			toRestore = append(toRestore, f)
			if f.session != nil {
				sessions = append(sessions, f.session)
			}
		}
	}
	drainedSpectators := drainBattleSpectators(&sb.spectators)
	sb.mu.Unlock()

	locked := lockSessionsInOrderSlice(sessions)
	aliveMap := make(map[*sparFighter]bool, len(toRestore))
	for _, f := range toRestore {
		if f.session == nil || f.player == nil {
			continue
		}
		f.player.HP = clampPositiveInt32(f.savedHP, 1, f.player.TotalStats.MaxHP)
		f.player.MP = clampNonNegativeInt32(f.savedMP, f.player.TotalStats.MaxMP)
		f.player.SP = clampInt16(int32(f.savedSP), 0, int32(resolvePlayerMaxSP(f.player)))
		f.player.State = player.StateNone
		if f.pet != nil {
			f.player.RestoreActivePetAfterBattle(0, true)
		}
		f.session.BattleState().Battle = nil
		f.session.SetSuppressNextBattleMapReload(true)
		aliveMap[f] = !f.session.IsClosed()
	}
	unlockSessionsInOrderSlice(locked)

	for _, f := range toRestore {
		sb.env.broadcastCombatFlag(f.unitID, false)
	}
	if len(drainedSpectators) > 0 {
		finishSpectators(drainedSpectators, "观战的切磋已结束。")
	}

	for _, f := range toRestore {
		if !aliveMap[f] || f.session == nil {
			continue
		}
		oppLead := camp2Leader
		if f.camp == 2 {
			oppLead = camp1Leader
		}
		oppName := ""
		if oppLead != nil {
			oppName = oppLead.name
		}

		_ = f.session.SendPacket(newBattleFinishPacket(f.unitID))
		var petModelID int32
		if f.pet != nil {
			petModelID = f.pet.ModelID
		}
		for _, resetPkt := range buildSkillAvailResetPackets(&f.skillAvail, f.player, petModelID) {
			_ = f.session.SendPacket(resetPkt)
		}
		f.session.SessionLock()
		f.session.SyncVitals()
		f.session.SyncWealth()
		if disconnectedName != "" && f.camp == winnerCamp {
			msg := fmt.Sprintf("对手【%s】已离开游戏，切磋自动结束，双方状态已恢复。", disconnectedName)
			f.session.SendSystemNotice(msg)
			f.session.SendFloatingNotice(msg)
		} else if fledUnitID > 0 {
			if f.unitID == fledUnitID {
				msg := fmt.Sprintf("你在与【%s】的切磋中主动撤离（逃跑判负），状态已恢复。", oppName)
				f.session.SendSystemNotice(msg)
				f.session.SendFloatingNotice(msg)
			} else if f.camp == winnerCamp {
				loserName := fledName
				if loserName == "" {
					loserName = oppName
				}
				msg := fmt.Sprintf("【%s】在切磋中主动撤退（逃跑判负），你获胜了！双方状态已恢复。", loserName)
				f.session.SendSystemNotice(msg)
				f.session.SendFloatingNotice(msg)
			} else {
				msg := fmt.Sprintf("己方【%s】在切磋中主动撤离（逃跑判负），本次切磋落败，状态已恢复。", fledName)
				f.session.SendSystemNotice(msg)
				f.session.SendFloatingNotice(msg)
			}
		} else if f.camp == winnerCamp {
			f.session.SendSystemNotice(fmt.Sprintf("切磋大捷！你成功击败了【%s】，双方气血与状态已恢复。", oppName))
			f.session.SendFloatingNotice(fmt.Sprintf("在与%s切磋中,你技高一筹胜出", oppName))
		} else {
			f.session.SendSystemNotice(fmt.Sprintf("切磋惜败：不敌【%s】，已为你自动恢复切磋前全部状态。", oppName))
			f.session.SendFloatingNotice(fmt.Sprintf("在与%s切磋中,你技不如人落败", oppName))
		}
		f.session.SessionUnlock()
		if f.pet != nil {
			f.session.SyncActivePetVitals()
		}
	}

	if disconnectedName == "" && (winnerCamp == 1 || winnerCamp == 2) {
		winnerLead := camp1Leader
		loserLead := camp2Leader
		winnerCount := camp1Count
		loserCount := camp2Count
		if winnerCamp == 2 {
			winnerLead = camp2Leader
			loserLead = camp1Leader
			winnerCount = camp2Count
			loserCount = camp1Count
		}
		if winnerLead != nil && loserLead != nil {
			sb.env.broadcastSparGeneralNotice(winnerLead.name, loserLead.name, winnerCount, loserCount, sessions...)
		}
	}
}

// FormatSparBroadcastMessage 生成单挑或组队切磋全服综合频道播报文本
func FormatSparBroadcastMessage(winnerName, loserName string, winnerCount, loserCount int) string {
	switch {
	case winnerCount > 1 && loserCount <= 1:
		return fmt.Sprintf("*0经过一番龙争虎斗，%s寡不敌众，惜败%s带领的队伍。", loserName, winnerName)
	case winnerCount <= 1 && loserCount > 1:
		return fmt.Sprintf("*0经过一番龙争虎斗，%s以少胜多，击败%s带领的队伍。", winnerName, loserName)
	case winnerCount > 1 && loserCount > 1:
		return fmt.Sprintf("*0%s带领的队伍在与%s带领的队伍PK中大获全胜", winnerName, loserName)
	default:
		return fmt.Sprintf("*0经过一番龙争虎斗，玩家%s趁对手破绽一出，攻其不备，将玩家%s击败，大获全胜！", winnerName, loserName)
	}
}

// broadcastSparGeneralNotice 向综合频道（2000）发送切磋胜负系统白字播报
func (e *Env) broadcastSparGeneralNotice(winnerName, loserName string, winnerCount, loserCount int, participants ...Session) {
	msg := FormatSparBroadcastMessage(winnerName, loserName, winnerCount, loserCount)
	e.broadcastGeneralNotice(msg, participants...)
}

// GetSparFighterVitals 获取切磋双方当前的生命、法力与怒气
func (e *Env) GetSparFighterVitals(s Session) (selfHP, selfMP int32, selfSP int16, oppHP, oppMP int32, ok bool) {
	s.SessionLock()
	var spar *SparBattle
	if s.BattleState().Battle != nil {
		spar = s.BattleState().Battle.spar
	}
	s.SessionUnlock()
	if spar == nil {
		return 0, 0, 0, 0, 0, false
	}

	spar.mu.Lock()
	defer spar.mu.Unlock()
	if spar.finished {
		return 0, 0, 0, 0, 0, false
	}
	idx := spar.fighterIndexLocked(s)
	if idx < 0 {
		return 0, 0, 0, 0, 0, false
	}
	me := spar.fighters[idx]
	opp := spar.firstLivingEnemyLocked(me.camp)
	if opp == nil {
		opp = spar.campLeaderLocked(oppositeSparCamp(me.camp))
	}
	if opp == nil {
		return me.hp, me.mp, me.sp, 0, 0, true
	}
	return me.hp, me.mp, me.sp, opp.hp, opp.mp, true
}
