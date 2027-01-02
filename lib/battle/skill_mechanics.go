package battle

import (
	"fmt"
	"math"

	"tw_wind/config"
)

// calcMultiHitStepDamage 计算多段连击技能（如双龙之箭）单段的命中、暴击、伤害与特效
func calcMultiHitStepDamage(logic *config.SkillLogic, hitIdx int, caster, target config.BattleStats, skillLevel int32) (config.SkillHitResult, int32) {
	rate, baseAmount, levelScaling, targetEffect := logic.MultiHitStepParams(hitIdx)
	spec := config.SkillHitSpec(logic.Formula, skillLevel)
	spec.AttackRate = rate
	spec.BaseAmount = baseAmount
	spec.LevelScaling = levelScaling
	return config.ResolveDamageHit(caster, target, spec), targetEffect
}

func resolveBuffFreezeEffect(logic *config.SkillLogic, skillName string, skillLevel int16, turns int) ActiveBuff {
	ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
	ab.BuffType = config.BuffTypeFreeze
	ab.IsPermanent = false
	ab.RemainingTurns = turns
	ab.DisplayVisual = 47
	ab.DisplayText = "冰冻"
	return ab
}

func selfDebuffBattleEffect(targetID int32, buff ActiveBuff) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    buffDisplay(buff),
		Code:       buffCode(buff),
		EffectType: battleEffectStatus,
		Delta:      10,
		Text:       buff.DisplayText,
		Trailing:   0,
	}
}

// shouldEmitBuffTick 判断持续状态回合末扣减后是否下发 Delta=0 同步包
func shouldEmitBuffTick(bf ActiveBuff) bool {
	return bf.RemainingTurns <= 0
}

func hasNegativeBuffEffect(bf ActiveBuff) bool {
	if bf.Rate < 0 || bf.Value < 0 {
		return true
	}
	for _, eff := range bf.Effects {
		if eff.Calc(bf.SkillLevel) < 0 {
			return true
		}
	}
	return false
}

// isNegativeBuff 判断状态是否为可被净化驱散的负面状态
func isNegativeBuff(bf ActiveBuff) bool {
	if bf.IsPermanent || bf.IsToggleBuff {
		return false
	}
	switch bf.BuffType {
	case config.BuffTypeDotDamage,
		config.BuffTypeFreeze,
		config.BuffTypeSleep,
		config.BuffTypeCharm,
		config.BuffTypeMaxHPWeaken,
		config.BuffTypeStun,
		config.BuffTypeSilence,
		config.BuffTypePhysSeal:
		return true
	case config.BuffTypeDefenseBonus:
		if bf.Rate >= 0 {
			for _, eff := range bf.Effects {
				if eff.EffectKey == "减伤" && eff.Calc(bf.SkillLevel) < 0 {
					return true
				}
			}
			return false
		}
		return true
	case config.BuffTypeDefenseMod:
		if hasNegativeBuffEffect(bf) {
			return true
		}
	case config.BuffTypeSpeedMod:
		if isSpeedDebuff(bf) {
			return true
		}
	}
	if hasNegativeBuffEffect(bf) {
		return true
	}
	return false
}

type negBuffCategory int

const (
	negBuffCategorySpell  negBuffCategory = 1
	negBuffCategoryCurse  negBuffCategory = 2
	negBuffCategoryPoison negBuffCategory = 3
)

func classifyNegativeBuff(bf ActiveBuff) negBuffCategory {
	switch bf.BuffType {
	case config.BuffTypeDotDamage:
		return negBuffCategoryPoison
	case config.BuffTypeFreeze, config.BuffTypeSleep, config.BuffTypeCharm, config.BuffTypeStun, config.BuffTypeSilence, config.BuffTypePhysSeal:
		return negBuffCategoryCurse
	default:
		return negBuffCategorySpell
	}
}

func resolveSkillDispelMode(logic *config.SkillLogic) config.SkillDispelMode {
	if logic == nil {
		return config.DispelModeNone
	}
	if logic.DispelMode != config.DispelModeNone {
		return logic.DispelMode
	}
	if logic.IsDispel {
		return config.DispelModeAll
	}
	return config.DispelModeNone
}

// dispelBuffsFromTarget 按指定净化模式清除目标身上的可驱散负面状态，绝不清除不可清除状态
func dispelBuffsFromTarget(targetID int32, hp *int32, maxHP int32, buffs *[]ActiveBuff, mode config.SkillDispelMode) []BattleEffect {
	if buffs == nil || len(*buffs) == 0 || mode == config.DispelModeNone {
		return nil
	}
	var weakRestore int32
	var removed []ActiveBuff
	var removedSpell, removedCurse, removedPoison bool
	kept := make([]ActiveBuff, 0, len(*buffs))
	for _, bf := range *buffs {
		if bf.Undispellable || !isNegativeBuff(bf) {
			kept = append(kept, bf)
			continue
		}
		shouldRemove := false
		switch mode {
		case config.DispelModeAll:
			shouldRemove = true
		case config.DispelModeSealOnly:
			shouldRemove = classifyNegativeBuff(bf) == negBuffCategoryCurse
		case config.DispelModeCategorizedOneEach:
			switch classifyNegativeBuff(bf) {
			case negBuffCategorySpell:
				if !removedSpell {
					removedSpell = true
					shouldRemove = true
				}
			case negBuffCategoryCurse:
				if !removedCurse {
					removedCurse = true
					shouldRemove = true
				}
			case negBuffCategoryPoison:
				if !removedPoison {
					removedPoison = true
					shouldRemove = true
				}
			}
		}
		if !shouldRemove {
			kept = append(kept, bf)
			continue
		}
		if bf.BuffType == config.BuffTypeMaxHPWeaken {
			weakRestore += bf.Value
		}
		if bf.RemainingTurns > 0 {
			removed = append(removed, bf)
		}
	}
	*buffs = kept
	effects := clearExpiredVisuals(targetID, removed, kept)
	if weakRestore > 0 && hp != nil && *hp > 0 {
		if actual := applyBattleHealToHP(hp, effectiveBattleMaxHP(maxHP, kept), weakRestore); actual > 0 {
			effects = append(effects, healingBattleEffect(targetID, actual))
		}
	}
	return effects
}

// dispelNegativeBuffsFromTarget 清除目标身上的所有可驱散负面状态，天霜虚弱被净化时同时恢复气血上限对应的生命值
func dispelNegativeBuffsFromTarget(targetID int32, hp *int32, maxHP int32, buffs *[]ActiveBuff) []BattleEffect {
	return dispelBuffsFromTarget(targetID, hp, maxHP, buffs, config.DispelModeAll)
}

// dispelTargetBattleEffect 构造净化目标光效触发项，使用 SP 零变动配合 Trailing=1 通知客户端播放技能特效
func dispelTargetBattleEffect(targetID int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      0,
		Text:       "",
		Trailing:   1,
	}
}

// applyAllyTimedBuffToTarget 对友方目标施加限时增益状态，以单字绿色箭头显示且 Trailing=1 触发客户端技能光效
func applyAllyTimedBuffToTarget(targetID int32, targetBuffs *[]ActiveBuff, logic *config.SkillLogic, skillName string, skillLevel int16) BattleEffect {
	ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
	ab.SkipNextTick = true
	return applyTimedBuffWithVisual(targetID, targetBuffs, ab, ab.DisplayText)
}

// markSelfDebuffUndispellable 标记施法者自身技能产生的负面状态免疫净化与驱散，保留复合增益的可驱散语义
func markSelfDebuffUndispellable(ab *ActiveBuff) {
	if ab != nil && isNegativeBuff(*ab) {
		ab.Undispellable = true
	}
}

// applyPostCastSelfDebuff 完整打出多段连击后按技能配置对施法者附加或刷新不可叠加且不可净化的自身减益状态
func applyPostCastSelfDebuff(buffs *[]ActiveBuff, casterID int32, logic *config.SkillLogic, skillLevel int32) (BattleEffect, bool) {
	if buffs == nil || logic == nil || logic.PostCastSelfDebuff == nil {
		return BattleEffect{}, false
	}
	spec := logic.PostCastSelfDebuff
	if skillLevel < 1 {
		skillLevel = 1
	}
	for i := range *buffs {
		if (*buffs)[i].Name == spec.Name && ((*buffs)[i].RemainingTurns > 0 || (*buffs)[i].IsPermanent) {
			(*buffs)[i].RemainingTurns = spec.Duration
			(*buffs)[i].SkipNextTick = true
			(*buffs)[i].SkillLevel = skillLevel
			(*buffs)[i].Undispellable = true
			return BattleEffect{}, false
		}
	}
	var targetSkills []string
	if len(spec.TargetSkills) > 0 {
		targetSkills = append([]string(nil), spec.TargetSkills...)
	}
	ab := ActiveBuff{
		SkillID:        logic.ClientID,
		Name:           spec.Name,
		BuffType:       spec.BuffType,
		TargetSkills:   targetSkills,
		Rate:           spec.Rate,
		Value:          spec.Value,
		RemainingTurns: spec.Duration,
		SkipNextTick:   true,
		DisplayText:    spec.DisplayText,
		DisplayVisual:  spec.DisplayVisual,
		SkillLevel:     skillLevel,
		Undispellable:  true,
	}
	*buffs = append(*buffs, ab)
	return selfDebuffBattleEffect(casterID, ab), true
}

// applyRestAfterCastIfNeeded 为施放后需要休息的技能附加不可驱散的休息状态
func applyRestAfterCastIfNeeded(buffs *[]ActiveBuff, casterID int32, logic *config.SkillLogic, skillLevel int32) (BattleEffect, bool) {
	if buffs == nil || logic == nil || logic.RestAfterCastTurns <= 0 {
		return BattleEffect{}, false
	}
	if skillLevel < 1 {
		skillLevel = 1
	}
	for i := range *buffs {
		if (*buffs)[i].BuffType == config.BuffTypeRest && (*buffs)[i].RemainingTurns > 0 {
			(*buffs)[i].RemainingTurns = logic.RestAfterCastTurns
			(*buffs)[i].SkipNextTick = true
			(*buffs)[i].SkillLevel = skillLevel
			(*buffs)[i].Undispellable = true
			return BattleEffect{}, false
		}
	}
	ab := ActiveBuff{
		SkillID:        logic.ClientID,
		Name:           "休息",
		BuffType:       config.BuffTypeRest,
		RemainingTurns: logic.RestAfterCastTurns,
		SkipNextTick:   true,
		Undispellable:  true,
		DisplayText:    "休息",
		DisplayVisual:  20,
		SkillLevel:     skillLevel,
	}
	*buffs = append(*buffs, ab)
	// Delta=11 让客户端同时上浮“休息”并在角色头顶常驻显示，直至过期或阵亡下发 Delta=0 且 Text="休息" 时清除
	eff := selfDebuffBattleEffect(casterID, ab)
	eff.Delta = 11
	return eff, true
}

func hasAnyActiveMaxHPWeaken(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeMaxHPWeaken && (bf.RemainingTurns > 0 || bf.IsPermanent) {
			return true
		}
	}
	return false
}

// applyPostHitMaxHPWeaken 在常规伤害结算后按技能配置扣除目标最大生命比例真伤（最低保留1点生命）并按施法者独立叠加虚弱
func applyPostHitMaxHPWeaken(
	logic *config.SkillLogic,
	sourceUnitID, targetID int32,
	targetHP *int32,
	targetMaxHP int32,
	targetBuffs *[]ActiveBuff,
	skillLevel int32,
	dmgEffects *[]BattleEffect,
) {
	if logic == nil || logic.PostHitMaxHPWeaken == nil || targetHP == nil || *targetHP <= 0 || targetMaxHP <= 0 || targetBuffs == nil {
		return
	}
	spec := logic.PostHitMaxHPWeaken
	if spec.Rate <= 0 || spec.Duration <= 0 {
		return
	}
	if skillLevel < 1 {
		skillLevel = 1
	}
	for i := range *targetBuffs {
		if (*targetBuffs)[i].BuffType == config.BuffTypeMaxHPWeaken &&
			(*targetBuffs)[i].SourceUnitID == sourceUnitID &&
			((*targetBuffs)[i].RemainingTurns > 0 || (*targetBuffs)[i].IsPermanent) {
			(*targetBuffs)[i].RemainingTurns = spec.Duration
			(*targetBuffs)[i].SkipNextTick = true
			(*targetBuffs)[i].SkillLevel = skillLevel
			return
		}
	}

	rawSap := int32(math.Round(float64(targetMaxHP) * spec.Rate))
	if rawSap < 1 {
		rawSap = 1
	}
	actualSap := rawSap
	if actualSap >= *targetHP {
		actualSap = *targetHP - 1
	}
	if actualSap < 0 {
		actualSap = 0
	}
	*targetHP -= actualSap

	if actualSap > 0 && dmgEffects != nil {
		merged := false
		for i := len(*dmgEffects) - 1; i >= 0; i-- {
			eff := &(*dmgEffects)[i]
			if eff.EntityID == targetID && eff.EffectType == battleEffectCurrentHP && eff.Delta < 0 && eff.Code != battleLethalEffectCode {
				eff.Delta -= actualSap
				eff.Text = fmt.Sprintf("-%d", -eff.Delta)
				merged = true
				break
			}
		}
		if !merged {
			*dmgEffects = append(*dmgEffects, damageBattleEffect(targetID, actualSap, battleNormalEffectCode))
		}
	}

	hadAnyWeak := hasAnyActiveMaxHPWeaken(*targetBuffs)
	ab := ActiveBuff{
		SkillID:        logic.ClientID,
		SourceUnitID:   sourceUnitID,
		Name:           spec.Name,
		BuffType:       config.BuffTypeMaxHPWeaken,
		Rate:           -spec.Rate,
		Value:          actualSap,
		RemainingTurns: spec.Duration,
		SkipNextTick:   true,
		DisplayText:    spec.DisplayText,
		DisplayVisual:  spec.DisplayVisual,
		SkillLevel:     skillLevel,
		Undispellable:  spec.Undispellable,
	}
	*targetBuffs = append(*targetBuffs, ab)
	if !hadAnyWeak && dmgEffects != nil {
		*dmgEffects = append(*dmgEffects, selfDebuffBattleEffect(targetID, ab))
	}
}

// isSpecialStuntSkill 判断技能是否属于封法状态仍可施放的法宝祭宝特技或装备特技
func isSpecialStuntSkill(logic *config.SkillLogic) bool {
	if logic == nil {
		return false
	}
	if _, _, ok := config.BaseFabaoSkillID(logic.ClientID); ok {
		return true
	}
	return false
}

func isDispellablePositiveBuff(bf ActiveBuff) bool {
	if bf.RemainingTurns <= 0 && !bf.IsPermanent {
		return false
	}
	if bf.Undispellable {
		return false
	}
	if isNegativeBuff(bf) {
		return false
	}
	if bf.BuffType == config.BuffTypeMagicDamageHeal || bf.BuffType == config.BuffTypeAttackFollowUp || bf.BuffType == config.BuffTypeParryCounter || bf.BuffType == config.BuffTypeRest || bf.BuffType == config.BuffTypeShadowStep {
		return false
	}
	return true
}

// tryDispelPositiveBuffOnHit 在命中存活目标时按技能配置的触发几率随机驱散一个正面增益状态
func tryDispelPositiveBuffOnHit(logic *config.SkillLogic, targetID, targetHP int32, targetBuffs *[]ActiveBuff) (BattleEffect, bool) {
	if logic == nil || logic.DispelPositiveRate <= 0 || targetHP <= 0 || targetBuffs == nil || len(*targetBuffs) == 0 {
		return BattleEffect{}, false
	}
	candidates := make([]int, 0, len(*targetBuffs))
	for i := range *targetBuffs {
		if isDispellablePositiveBuff((*targetBuffs)[i]) {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return BattleEffect{}, false
	}
	if battleRandFloat() >= logic.DispelPositiveRate {
		return BattleEffect{}, false
	}
	pick := int(battleRandFloat() * float64(len(candidates)))
	if pick < 0 {
		pick = 0
	} else if pick >= len(candidates) {
		pick = len(candidates) - 1
	}
	idx := candidates[pick]
	removed := (*targetBuffs)[idx]
	*targetBuffs = append((*targetBuffs)[:idx], (*targetBuffs)[idx+1:]...)
	if hasActiveBuffVisualKey(*targetBuffs, activeBuffVisualKey(removed)) {
		return BattleEffect{}, false
	}
	return buffTickBattleEffect(targetID, removed), true
}

// effectiveBattleMaxHP 返回叠加生命上限增益并扣除虚弱削减后的当前有效最大生命值
func effectiveBattleMaxHP(baseMaxHP int32, buffs []ActiveBuff) int32 {
	if baseMaxHP <= 0 {
		return 0
	}
	effMax := baseMaxHP
	var pctBonus float64
	for _, bf := range buffs {
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		for _, eff := range bf.Effects {
			if eff.EffectKey != "生命上限" {
				continue
			}
			v := eff.Calc(bf.SkillLevel)
			if eff.IsPercent {
				pctBonus += v
			} else {
				effMax += int32(math.Round(v))
			}
		}
	}
	if pctBonus != 0 {
		effMax += int32(math.Round(float64(baseMaxHP) * pctBonus))
	}
	for _, bf := range buffs {
		if bf.BuffType != config.BuffTypeMaxHPWeaken || (bf.RemainingTurns <= 0 && !bf.IsPermanent) {
			continue
		}
		if bf.Rate < 0 {
			cut := int32(math.Round(float64(baseMaxHP) * (-bf.Rate)))
			if cut < 1 {
				cut = 1
			}
			effMax -= cut
		} else if bf.Value > 0 {
			effMax -= bf.Value
		}
	}
	if effMax < 1 {
		return 1
	}
	return effMax
}

func isSpeedDebuff(buff ActiveBuff) bool {
	for _, eff := range buff.Effects {
		if eff.EffectKey == "速度" && eff.Calc(buff.SkillLevel) < 0 {
			return true
		}
	}
	return buff.Value < 0 || buff.Rate < 0
}

// effectiveBattleSpeed 计算叠加所有生效中速度增益与减益后的单位行动速度
func effectiveBattleSpeed(baseSpeed int32, buffs []ActiveBuff) int32 {
	spd := baseSpeed
	for _, bf := range buffs {
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		matchedEffect := false
		for _, eff := range bf.Effects {
			if eff.EffectKey != "速度" {
				continue
			}
			matchedEffect = true
			v := eff.Calc(bf.SkillLevel)
			if eff.IsPercent {
				spd += int32(math.Round(float64(baseSpeed) * v))
			} else {
				spd += int32(math.Round(v))
			}
		}
		if !matchedEffect && bf.BuffType == config.BuffTypeSpeedMod {
			if bf.Value != 0 {
				spd += bf.Value
			} else if bf.Rate != 0 {
				spd += int32(math.Round(float64(baseSpeed) * bf.Rate))
			}
		}
	}
	if spd < 1 {
		return 1
	}
	return spd
}

// applySpeedDebuffToTarget 对目标施加或刷新速度减益，新施加时下发单层状态提示
func applySpeedDebuffToTarget(targetID int32, targetBuffs *[]ActiveBuff, logic *config.SkillLogic, skillName string, skillLevel int16) (BattleEffect, bool) {
	if targetBuffs == nil || logic == nil || logic.Buff == nil {
		return BattleEffect{}, false
	}
	ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
	ab.SkipNextTick = true
	for i := range *targetBuffs {
		if (*targetBuffs)[i].Name == ab.Name && ((*targetBuffs)[i].RemainingTurns > 0 || (*targetBuffs)[i].IsPermanent) {
			(*targetBuffs)[i].RemainingTurns = ab.RemainingTurns
			(*targetBuffs)[i].SkipNextTick = true
			(*targetBuffs)[i].SkillLevel = ab.SkillLevel
			(*targetBuffs)[i].Effects = ab.Effects
			(*targetBuffs)[i].Rate = ab.Rate
			(*targetBuffs)[i].Value = ab.Value
			return BattleEffect{}, false
		}
	}
	*targetBuffs = append(*targetBuffs, ab)
	return selfDebuffBattleEffect(targetID, ab), true
}

// applyDefenseDebuffToTarget 对目标施加或刷新防御减益，新施加时下发单层状态提示
func applyDefenseDebuffToTarget(targetID int32, targetBuffs *[]ActiveBuff, logic *config.SkillLogic, skillName string, skillLevel int16) (BattleEffect, bool) {
	if targetBuffs == nil || logic == nil || logic.Buff == nil {
		return BattleEffect{}, false
	}
	ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
	ab.SkipNextTick = true
	for i := range *targetBuffs {
		if (*targetBuffs)[i].Name == ab.Name && ((*targetBuffs)[i].RemainingTurns > 0 || (*targetBuffs)[i].IsPermanent) {
			(*targetBuffs)[i].RemainingTurns = ab.RemainingTurns
			(*targetBuffs)[i].SkipNextTick = true
			(*targetBuffs)[i].SkillLevel = ab.SkillLevel
			(*targetBuffs)[i].Effects = ab.Effects
			(*targetBuffs)[i].Rate = ab.Rate
			(*targetBuffs)[i].Value = ab.Value
			return BattleEffect{}, false
		}
	}
	*targetBuffs = append(*targetBuffs, ab)
	return selfDebuffBattleEffect(targetID, ab), true
}
