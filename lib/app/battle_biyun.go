package app

import (
	"math"
	"math/rand"
	"tw_wind/config"
)

var battleRandFloat = rand.Float64

// SetBattleRandFloatForTest 替换战斗随机源并返回恢复函数（测试用）
func SetBattleRandFloatForTest(fn func() float64) func() {
	prev := battleRandFloat
	if fn != nil {
		battleRandFloat = fn
	} else {
		battleRandFloat = rand.Float64
	}
	restoreConfig := config.SetSkillRandFloatForTest(fn)
	return func() {
		battleRandFloat = prev
		restoreConfig()
	}
}

func resolveCurseResist(val int16) int16 {
	if val <= 0 {
		return DefaultCurseResist
	}
	return val
}

func isFrozenBuffs(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeFreeze && bf.RemainingTurns > 0 {
			return true
		}
	}
	return false
}

func resolveFreezeBaseChance(logic *config.SkillLogic) float64 {
	if logic != nil && logic.Buff != nil {
		for _, eff := range logic.Buff.Effects {
			if eff.EffectKey == "冰冻率" {
				if v := eff.Calc(1); v > 0 {
					return v
				}
			}
		}
		if logic.Buff.Rate > 0 {
			return logic.Buff.Rate
		}
	}
	return 0.80
}

// rollFreezeByCurseResist 按基础冰冻率与诅咒抗性判定冰冻命中与持续回合数
func rollFreezeByCurseResist(baseChance float64, targetCurseResist int16) (frozen bool, turns int) {
	if baseChance <= 0 {
		baseChance = 0.80
	}
	resist := resolveCurseResist(targetCurseResist)
	effective := baseChance - float64(resist)/10000.0
	if effective < 0.05 {
		effective = 0.05
	} else if effective > 0.95 {
		effective = 0.95
	}
	if battleRandFloat() >= effective {
		return false, 0
	}

	r := battleRandFloat()
	switch {
	case r < 0.50:
		return true, 3
	case r < 0.80:
		return true, 2
	default:
		return true, 1
	}
}

func resolveCounterParamsFromEffects(effects []config.BuffEffectStat, lvl int32, name string, customVisual int32) (rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	if lvl < 1 {
		lvl = 1
	}
	hasRate, hasAtkRate, hasFlat := false, false, false
	for _, eff := range effects {
		switch eff.EffectKey {
		case "反击率":
			rate = eff.Calc(lvl)
			hasRate = true
		case "反击系数":
			atkRate = eff.Calc(lvl)
			hasAtkRate = true
		case "反击提成":
			flatBonus = int32(math.Round(eff.Calc(lvl)))
			hasFlat = true
		}
	}
	if !hasRate {
		rate = 0.45 + 0.02*float64(lvl-1)
	}
	if rate > 0.85 {
		rate = 0.85
	}
	if !hasAtkRate {
		atkRate = 0.30
	}
	if !hasFlat {
		flatBonus = 40 + 15*int32(lvl-1)
	}
	if name == "" {
		name = "神龙摆尾"
	}
	return rate, atkRate, flatBonus, name, int16(lvl), customVisual
}

func resolveCounterSpec(buffs []ActiveBuff) (ok bool, rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	for _, bf := range buffs {
		if bf.BuffType != config.BuffTypeCounter {
			continue
		}
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		name := "神龙摆尾"
		var customVis int32
		if bf.SkillID > 0 {
			if logic := config.GetSkillLogicByID(bf.SkillID); logic != nil {
				name = logic.Name
				customVis = logic.Visuals.TargetEffect
			}
		} else if logic := config.GetSkillLogic(name); logic != nil {
			customVis = logic.Visuals.TargetEffect
		}
		rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveCounterParamsFromEffects(bf.Effects, bf.SkillLevel, name, customVis)
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	return false, 0, 0, 0, "", 0, 0
}

// resolveEffectiveCounterSpec 优先读取身上的反击状态，未挂时查找已学被动反击技能（如神龙摆尾）
func resolveEffectiveCounterSpec(p *Player, skills map[int32]*LearnedSkill, buffs []ActiveBuff) (ok bool, rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	if ok, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveCounterSpec(buffs); ok {
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	if skills == nil && p != nil {
		skills = p.Skills.Skills
	}
	for _, sk := range skills {
		if sk == nil || sk.Level <= 0 {
			continue
		}
		logic := config.GetSkillLogic(sk.Name)
		if logic == nil && sk.SkillID > 0 {
			logic = config.GetSkillLogicByID(sk.SkillID)
		}
		if logic == nil || !logic.IsPassive || logic.Buff == nil || logic.Buff.BuffType != config.BuffTypeCounter {
			continue
		}
		name := logic.Name
		if name == "" {
			name = sk.Name
		}
		rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveCounterParamsFromEffects(logic.Buff.Effects, int32(sk.Level), name, logic.Visuals.TargetEffect)
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	return false, 0, 0, 0, "", 0, 0
}

// resolveCounterAttackVisuals 返回反击动作编码与特效，未单独配置时复用普攻
func resolveCounterAttackVisuals(p *Player, customTargetEffect int32) (actionType, attackerEffect, targetEffect int32) {
	var sectCode, weaponClass int8
	if p != nil {
		sectCode = p.SectCode
		weaponClass, _, _ = resolvePlayerWeaponAppearance(p)
	}
	actionType, attackerEffect, targetEffect = resolveNormalAttackVisuals(sectCode, weaponClass)
	if customTargetEffect > 0 {
		targetEffect = customTargetEffect
	}
	return actionType, attackerEffect, targetEffect
}

// calcCounterAttackDamage 计算神龙摆尾反击伤害（先算攻防差加固定提成，再乘反击系数并独立判定暴击与减伤）
func calcCounterAttackDamage(defenderStats, attackerStats config.BattleStats, atkRate float64, flatBonus int32, skillLevel int16) (damage int32, isCrit bool) {
	if atkRate <= 0 {
		atkRate = 0.30
	}
	if skillLevel < 1 {
		skillLevel = 1
	}
	baseDiff := float64(defenderStats.PhysicalAttack) - float64(attackerStats.PhysicalDefense)
	if baseDiff < 0 {
		baseDiff = 0
	}
	raw := (baseDiff + float64(flatBonus) + float64(defenderStats.FlatDamage)) * atkRate
	minFloor := float64(20+int32(skillLevel)*5) * atkRate
	if minFloor < 1.0 {
		minFloor = 1.0
	}
	if raw < minFloor {
		raw = minFloor
	}
	effCrit := config.EffectiveCritRate(defenderStats.CritRate, attackerStats.CritResist)
	if effCrit > 0 && battleRandFloat() < effCrit {
		isCrit = true
		mult := 1.5
		if defenderStats.CritDamageBonus > 0 {
			mult += defenderStats.CritDamageBonus
		}
		raw *= mult
	}
	if attackerStats.DefenseBonus > 0 {
		reduce := attackerStats.DefenseBonus
		if reduce > 0.80 {
			reduce = 0.80
		}
		raw *= (1.0 - reduce)
	}
	raw = config.ApplyFinalEnhanceDiff(raw, defenderStats.EnhanceBonus, attackerStats.EnhanceReduction)
	damage = int32(math.Round(raw))
	if damage < 1 {
		damage = 1
	}
	return damage, isCrit
}

// calcMultiHitStepDamage 计算多段连击技能（如双龙之箭）单段的命中、暴击、伤害与特效
func calcMultiHitStepDamage(logic *config.SkillLogic, hitIdx int, caster, target config.BattleStats, skillLevel int32) (config.SkillHitResult, int32) {
	rate, baseAmount, levelScaling, targetEffect := logic.MultiHitStepParams(hitIdx)
	stepLogic := *logic
	stepLogic.Formula.AttackRate = rate
	stepLogic.Formula.BaseAmount = baseAmount
	stepLogic.Formula.LevelScaling = levelScaling
	return stepLogic.CalculateSingleHit(caster, target, skillLevel), targetEffect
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

const (
	shuanglongFatigueBuffName      = "双龙疲惫"
	shuanglongFatigueDisplayText   = "*2弱*3"
	shuanglongFatigueDamagePenalty = -0.20
	shuanglongFatigueDuration      = 3
	shuanglongFatigueDisplayVisual = 20
)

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
	if bf.BuffType == config.BuffTypeFreeze || bf.Name == shuanglongFatigueBuffName {
		return bf.RemainingTurns <= 0
	}
	return true
}

// applyShuanglongFatigueIfNeeded 双龙之箭打完两段后附加或刷新三回合不可叠加减益
func applyShuanglongFatigueIfNeeded(buffs *[]ActiveBuff, casterID int32, logic *config.SkillLogic, skillLevel int32) (BattleEffect, bool) {
	if buffs == nil || logic == nil || logic.Name != "双龙之箭" {
		return BattleEffect{}, false
	}
	if skillLevel < 1 {
		skillLevel = 1
	}
	for i := range *buffs {
		if (*buffs)[i].Name == shuanglongFatigueBuffName && ((*buffs)[i].RemainingTurns > 0 || (*buffs)[i].IsPermanent) {
			(*buffs)[i].RemainingTurns = shuanglongFatigueDuration
			(*buffs)[i].SkipNextTick = true
			(*buffs)[i].SkillLevel = skillLevel
			return BattleEffect{}, false
		}
	}
	ab := ActiveBuff{
		SkillID:        logic.ClientID,
		Name:           shuanglongFatigueBuffName,
		BuffType:       config.BuffTypeDamageBonus,
		TargetSkills:   []string{"双龙之箭"},
		Rate:           shuanglongFatigueDamagePenalty,
		RemainingTurns: shuanglongFatigueDuration,
		SkipNextTick:   true,
		DisplayText:    shuanglongFatigueDisplayText,
		DisplayVisual:  shuanglongFatigueDisplayVisual,
		SkillLevel:     skillLevel,
	}
	*buffs = append(*buffs, ab)
	return selfDebuffBattleEffect(casterID, ab), true
}
