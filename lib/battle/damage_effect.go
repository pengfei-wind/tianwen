package battle

import (
	"fmt"
	"math"

	"tw_wind/config"
	"tw_wind/lib/player"
)

func damageBattleEffect(targetID, damage, effectCode int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       effectCode,
		EffectType: battleEffectCurrentHP,
		Delta:      -damage,
		Text:       fmt.Sprintf("-%d", damage),
		Trailing:   1,
	}
}

func healingBattleEffect(targetID, heal int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       0,
		EffectType: battleEffectCurrentHP,
		Delta:      heal,
		Text:       fmt.Sprintf("+%d", heal),
		Trailing:   1,
	}
}

// reviveBattleEffect 构造客户端倒地复活飘字与起身效果（EffectType = 7）
func reviveBattleEffect(targetID, heal int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       0,
		EffectType: battleEffectRevive,
		Delta:      heal,
		Text:       fmt.Sprintf("+%d", heal),
		Trailing:   1,
	}
}

// hasReviveBattleEffect 判断本次动作结算效果中是否包含真实的复活起身
func hasReviveBattleEffect(effects []BattleEffect) bool {
	for _, eff := range effects {
		if eff.EffectType == battleEffectRevive {
			return true
		}
	}
	return false
}

// isBattleFleeAction 判断是否为客户端或兼容测试提交的撤退指令
func isBattleFleeAction(action int32) bool {
	return action == battleActionClientFlee || action == battleActionFlee
}

// resolveBattleConsumableActionVisual 返回战斗中使用药品的动作类型与目标特效编号
// 真实触发复活起身时改用瞬时动作类型 4，避免客户端 m.java 在 n12==7 且 n5==99 分支残留忙碌标记导致卡顿
func resolveBattleConsumableActionVisual(isRevive, revived bool) (actionType, targetEffect int32) {
	if isRevive && revived {
		return battleActionClientInstant, config.VisualCrescent
	}
	if isRevive {
		return battleActionSkill, config.VisualCrescent
	}
	return battleActionClientInstant, 0
}

// isReviveConsumable 判断物品是否为战斗复活道具
func isReviveConsumable(item *player.Item) bool {
	if item == nil {
		return false
	}
	spec, ok := config.GetPotionSpec(item.TemplateID)
	return ok && spec != nil && spec.IsRevive
}

func manaRestoreBattleEffect(targetID, amount int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       0,
		EffectType: battleEffectCurrentMP,
		Delta:      amount,
		Text:       fmt.Sprintf("+%d", amount),
		Trailing:   1,
	}
}

func manaTickBattleEffect(targetID, amount int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       0,
		EffectType: battleEffectCurrentMP,
		Delta:      amount,
		Text:       fmt.Sprintf("+%d", amount),
		Trailing:   0,
	}
}

func textBattleEffect(targetID int32, text string) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		EffectType: battleEffectCurrentHP,
		Text:       text,
		Trailing:   1,
	}
}

type playerDamageOptions struct {
	TargetID     int32
	HP           *int32
	MaxHP        int32
	SP           *int16
	MaxSP        int16
	EquipEffects battleEquipEffects
	GodBlessUsed *bool
	ApplyLowHP   bool
	GrantHitSP   bool
}

// calcHitSPGain 计算玩家受击后应获得的怒气增量（基础固定 25 点，佩戴愤怒腰带为 50 点）
func calcHitSPGain(hasFenNu bool) int32 {
	if hasFenNu {
		return battleFenNuHitSPGain
	}
	return battleHitSPGain
}

// applyBattleDefendSPGain 结算防御回复怒气并返回实际增量，避免满怒时双端飘字与数值漂移
func applyBattleDefendSPGain(sp *int16, maxSP int16) int16 {
	if sp == nil {
		return 0
	}
	if maxSP <= 0 {
		maxSP = defaultBattleMaxSP
	}
	before := *sp
	after := clampInt16(int32(before)+int32(defaultBattleDefendSPGain), 0, int32(maxSP))
	*sp = after
	return after - before
}

// godBlessTextBattleEffect 构造神佑免死飘字效果，使用 SP 类型 33 且 Delta=0 避免客户端弹出 0 伤害数字
func godBlessTextBattleEffect(targetID int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      0,
		Text:       "神佑",
		Trailing:   0,
	}
}

// hitSPGainBattleEffect 构造受击增加怒气的客户端同步效果（EffectType = 33）
func hitSPGainBattleEffect(targetID int32, gain int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      gain,
		Text:       "",
		Trailing:   0,
	}
}

// fleeFailedBattleEffect 构造逃跑失败飘字效果，使用 SP 类型 33 且 Delta=0 避免触发 0 伤害数字
func fleeFailedBattleEffect(targetID int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      0,
		Text:       "逃跑失败",
		Trailing:   0,
	}
}

// fleeSuccessBattleEffect 构造逃跑成功飘字效果，使用 SP 类型 33 且 Delta=0 避免触发 0 伤害数字
func fleeSuccessBattleEffect(targetID int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      0,
		Text:       "逃跑成功",
		Trailing:   0,
	}
}

// applyBattleDamageToPlayer 统一结算玩家承伤、逆转兜底减伤、神佑免死与受击增怒
func applyBattleDamageToPlayer(dmg int32, opts playerDamageOptions) []BattleEffect {
	if opts.HP == nil || dmg <= 0 {
		return nil
	}
	if opts.ApplyLowHP && opts.EquipEffects.HasNiZhuan {
		dmg = config.ApplyLowHPDamageReduce(dmg, *opts.HP, opts.MaxHP, battleNiZhuanDamageReduce)
	}

	prevHP := *opts.HP
	triggeredGodBless := false
	if prevHP > 0 && dmg >= prevHP && opts.EquipEffects.HasShenYou && opts.GodBlessUsed != nil && !*opts.GodBlessUsed {
		if rollBattleGodBlessFloat() < battleGodBlessTriggerRate {
			triggeredGodBless = true
			*opts.GodBlessUsed = true
		}
	}

	effects := make([]BattleEffect, 0, 4)
	if triggeredGodBless {
		actualDmg := prevHP - 1
		*opts.HP = 1
		if actualDmg > 0 {
			effects = append(effects, damageBattleEffect(opts.TargetID, actualDmg, battleNormalEffectCode))
		} else {
			effects = append(effects, BattleEffect{
				EntityID:   opts.TargetID,
				Display:    0,
				Code:       battleNormalEffectCode,
				EffectType: battleEffectCurrentHP,
				Delta:      0,
				Text:       "0",
				Trailing:   1,
			})
		}
		effects = append(effects, godBlessTextBattleEffect(opts.TargetID))
		if opts.MaxHP > 0 {
			heal := int32(math.Round(float64(opts.MaxHP) * battleGodBlessHealRate))
			if heal < 1 {
				heal = 1
			}
			if actualHeal := applyBattleHealToHP(opts.HP, opts.MaxHP, heal); actualHeal > 0 {
				effects = append(effects, healingBattleEffect(opts.TargetID, actualHeal))
			}
		}
	} else {
		effects = append(effects, applyBattleDamageToHP(opts.TargetID, opts.HP, dmg))
	}

	if opts.GrantHitSP && opts.SP != nil && *opts.HP > 0 {
		maxSP := opts.MaxSP
		if maxSP <= 0 {
			maxSP = defaultBattleMaxSP
		}
		gain := calcHitSPGain(opts.EquipEffects.HasFenNu)
		before := *opts.SP
		after := clampInt16(int32(before)+gain, 0, int32(maxSP))
		*opts.SP = after
		if actualGain := int32(after - before); actualGain > 0 {
			effects = append(effects, hitSPGainBattleEffect(opts.TargetID, actualGain))
		}
	}
	return effects
}

func applyBattleDamageToHP(targetID int32, hp *int32, dmg int32) BattleEffect {
	*hp -= dmg
	effCode := battleNormalEffectCode
	if *hp <= 0 {
		*hp = 0
		effCode = battleLethalEffectCode
	}
	return damageBattleEffect(targetID, dmg, effCode)
}

// applyBattleDamageToPet 结算宠物承伤，不下发 232 状态锁以保持倒地宠物的操作状态栏可用
func applyBattleDamageToPet(targetID int32, hp *int32, dmg int32) []BattleEffect {
	if hp == nil || dmg <= 0 {
		return nil
	}
	return []BattleEffect{applyBattleDamageToHP(targetID, hp, dmg)}
}

// applyBattleDamageToHPWithBuffs 结算生命伤害并在目标阵亡时移除非永久状态图标，存活时唤醒昏睡
func applyBattleDamageToHPWithBuffs(targetID int32, hp *int32, dmg int32, buffs *[]ActiveBuff) []BattleEffect {
	if hp == nil || dmg <= 0 {
		return nil
	}
	prevHP := *hp
	effects := []BattleEffect{applyBattleDamageToHP(targetID, hp, dmg)}
	if prevHP > 0 && *hp <= 0 {
		effects = append(effects, clearNonPermanentBuffs(targetID, buffs)...)
	} else if *hp > 0 {
		effects = append(effects, wakeSleepingBuffs(targetID, buffs)...)
	}
	return effects
}

// applyBattleDamageToPetWithBuffs 结算宠物承伤并在宠物阵亡时清理头顶与身上的非永久状态，存活时唤醒昏睡
func applyBattleDamageToPetWithBuffs(pet *battlePetCombatant, dmg int32) []BattleEffect {
	if pet == nil || dmg <= 0 {
		return nil
	}
	prevHP := pet.HP
	effects := applyBattleDamageToPet(pet.ID, &pet.HP, dmg)
	if prevHP > 0 && pet.HP <= 0 {
		effects = append(effects, clearNonPermanentBuffs(pet.ID, &pet.Buffs)...)
	} else if pet.HP > 0 {
		effects = append(effects, wakeSleepingBuffs(pet.ID, &pet.Buffs)...)
	}
	return effects
}

func applyBattleHealToHP(val *int32, maxVal, amount int32) int32 {
	actual := amount
	if *val+actual > maxVal {
		actual = maxVal - *val
	}
	if actual < 0 {
		actual = 0
	}
	*val += actual
	return actual
}

// applySkillReviveOrHealEffects 对单个友方目标结算复活技能效果：倒地目标触发起身并清理非永久状态，存活目标按常规治疗回血
func applySkillReviveOrHealEffects(targetID int32, hp *int32, maxHP int32, targetBuffs *[]ActiveBuff, healAmount int32) (effects []BattleEffect, revived bool) {
	if hp == nil {
		return nil, false
	}
	if *hp <= 0 {
		heal := healAmount
		if maxHP > 0 && heal > maxHP {
			heal = maxHP
		}
		if heal < 1 {
			heal = 1
		}
		*hp = heal
		effects = append(effects, reviveBattleEffect(targetID, heal))
		effects = append(effects, clearNonPermanentBuffs(targetID, targetBuffs)...)
		return effects, true
	}
	effMaxHP := maxHP
	if targetBuffs != nil {
		effMaxHP = effectiveBattleMaxHP(maxHP, *targetBuffs)
	}
	actual := applyBattleHealToHP(hp, effMaxHP, healAmount)
	return []BattleEffect{healingBattleEffect(targetID, actual)}, false
}

func resolveBattleConsumableEffects(item *player.Item) (healAmount, manaAmount int32) {
	hpGain, mpGain := player.ResolveConsumableRestore(item)
	if hpGain <= 0 && mpGain <= 0 {
		return defaultBattleHealAmount, 0
	}
	return hpGain, mpGain
}

// clearExpiredVisuals 按图标与编码去重生成清除效果，避免重复下发 Delta=0 导致客户端重挂状态动画
func clearExpiredVisuals(targetID int32, removed []ActiveBuff, remaining []ActiveBuff) []BattleEffect {
	if len(removed) == 0 {
		return nil
	}
	var out []BattleEffect
	emitted := make(map[buffVisualKey]bool, len(removed))
	for _, bf := range removed {
		key := activeBuffVisualKey(bf)
		if emitted[key] || hasActiveBuffVisualKey(remaining, key) {
			continue
		}
		emitted[key] = true
		out = append(out, buffTickBattleEffect(targetID, bf))
	}
	return out
}

func clearNonPermanentBuffsExcluding(targetID int32, buffs *[]ActiveBuff, alreadyEmitted []ActiveBuff) []BattleEffect {
	if buffs == nil || len(*buffs) == 0 {
		return nil
	}
	emitted := make(map[buffVisualKey]bool, len(alreadyEmitted))
	for _, bf := range alreadyEmitted {
		emitted[activeBuffVisualKey(bf)] = true
	}
	var removed []ActiveBuff
	kept := make([]ActiveBuff, 0, len(*buffs))
	for _, bf := range *buffs {
		if bf.IsPermanent || bf.BuffType == config.BuffTypeShadowStep {
			kept = append(kept, bf)
			continue
		}
		if bf.RemainingTurns > 0 && !emitted[activeBuffVisualKey(bf)] {
			removed = append(removed, bf)
		}
	}
	*buffs = kept
	return clearExpiredVisuals(targetID, removed, kept)
}

// clearNonPermanentBuffs 清理倒地或阵亡目标身上的非永久状态，并按唯一图标生成 Delta=0 的移除效果
func clearNonPermanentBuffs(targetID int32, buffs *[]ActiveBuff) []BattleEffect {
	return clearNonPermanentBuffsExcluding(targetID, buffs, nil)
}

// applyConsumableRestoreEffects 根据道具类型执行战斗内复活或回血回蓝结算，并应用神农回复加成
func applyConsumableRestoreEffects(targetID int32, hp *int32, maxHP int32, mp *int32, maxMP int32, targetBuffs *[]ActiveBuff, itemHeal, itemMana int32, isRevive bool, casterHealRate, targetHealRate float64) []BattleEffect {
	if itemHeal <= 0 && itemMana <= 0 {
		itemHeal = defaultBattleHealAmount
	}
	if itemHeal > 0 {
		itemHeal = config.ApplyHealBonus(itemHeal, casterHealRate, targetHealRate)
	}
	if itemMana > 0 {
		itemMana = config.ApplyHealBonus(itemMana, casterHealRate, targetHealRate)
	}
	if isRevive {
		if *hp <= 0 {
			heal := itemHeal
			if maxHP > 0 && heal > maxHP {
				heal = maxHP
			}
			if heal < 1 {
				heal = 1
			}
			*hp = heal
			effects := make([]BattleEffect, 0, 2)
			effects = append(effects, reviveBattleEffect(targetID, heal))
			if mp != nil && maxMP > 0 {
				halfMP := config.ApplyHealBonus(maxMP/2, casterHealRate, targetHealRate)
				if halfMP > 0 {
					mana := applyBattleHealToHP(mp, maxMP, halfMP)
					if mana > 0 {
						effects = append(effects, manaRestoreBattleEffect(targetID, mana))
					}
				}
			}
			effects = append(effects, clearNonPermanentBuffs(targetID, targetBuffs)...)
			return effects
		}
		if itemHeal > 0 {
			heal := applyBattleHealToHP(hp, maxHP, itemHeal)
			return []BattleEffect{healingBattleEffect(targetID, heal)}
		}
		return []BattleEffect{textBattleEffect(targetID, "目标未倒地")}
	}
	if *hp <= 0 {
		return []BattleEffect{textBattleEffect(targetID, "目标已倒地")}
	}
	effects := make([]BattleEffect, 0, 2)
	if itemHeal > 0 {
		effMaxHP := maxHP
		if targetBuffs != nil {
			effMaxHP = effectiveBattleMaxHP(maxHP, *targetBuffs)
		}
		heal := applyBattleHealToHP(hp, effMaxHP, itemHeal)
		effects = append(effects, healingBattleEffect(targetID, heal))
	}
	if itemMana > 0 {
		mana := applyBattleHealToHP(mp, maxMP, itemMana)
		effects = append(effects, manaRestoreBattleEffect(targetID, mana))
	}
	return effects
}

func resourceBattleEffect(targetID int32, resourceType string, cost int32) (BattleEffect, bool) {
	if cost <= 0 {
		return BattleEffect{}, false
	}
	effectType := battleEffectCurrentMP
	switch resourceType {
	case "HP":
		effectType = battleEffectCurrentHP
	case "MP":
		effectType = battleEffectCurrentMP
	case "SP":
		effectType = battleEffectCurrentSP
	default:
		return BattleEffect{}, false
	}
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       0,
		EffectType: effectType,
		Delta:      -cost,
		Text:       fmt.Sprintf("-%d", cost),
		Trailing:   0,
	}, true
}

func buffBattleEffect(targetID int32, buff ActiveBuff, displayText string) BattleEffect {
	trailing := int32(0)
	if !buff.IsPermanent && !buff.IsToggleBuff {
		trailing = 1
	}
	if displayText == "" {
		displayText = buff.DisplayText
	}
	if displayText == "" {
		displayText = buff.Name
	}
	return BattleEffect{
		EntityID:   targetID,
		Display:    buffDisplay(buff),
		Code:       buffCode(buff),
		EffectType: battleEffectStatus,
		Delta:      10,
		Text:       displayText,
		Trailing:   trailing,
	}
}

func buffTickBattleEffect(targetID int32, buff ActiveBuff) BattleEffect {
	text := ""
	if buff.BuffType == config.BuffTypeRest {
		text = "休息"
	}
	return BattleEffect{
		EntityID:   targetID,
		Display:    buffDisplay(buff),
		Code:       buffCode(buff),
		EffectType: battleEffectStatus,
		Delta:      0,
		Text:       text,
		Trailing:   0,
	}
}
