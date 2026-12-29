package config

import (
	"math"
	"math/rand"
	"sync"
)

var (
	skillRandMu    sync.RWMutex
	skillRandFloat = rand.Float64
)

// SetSkillRandFloatForTest 替换技能随机源并返回恢复函数，供单元测试使用
func SetSkillRandFloatForTest(fn func() float64) func() {
	skillRandMu.Lock()
	prev := skillRandFloat
	if fn != nil {
		skillRandFloat = fn
	} else {
		skillRandFloat = rand.Float64
	}
	skillRandMu.Unlock()
	return func() {
		skillRandMu.Lock()
		skillRandFloat = prev
		skillRandMu.Unlock()
	}
}

func rollSkillRandFloat() float64 {
	skillRandMu.RLock()
	fn := skillRandFloat
	skillRandMu.RUnlock()
	if fn == nil {
		return rand.Float64()
	}
	return fn()
}

// BattleStats 技能与战斗结算用的单位属性
type BattleStats struct {
	ID                   int32 // 参战单位编号
	Position             int16 // 参战单位阵位（1..5 后排，6..10 前排）
	Level                int32
	HP                   int32
	MaxHP                int32
	MP                   int32
	MaxMP                int32
	PhysicalAttack       int32
	MagicalAttack        int32
	PhysicalDefense      int32
	MagicalDefense       int32
	CritRate             float64 // 暴击几率（0.0~1.0）
	CritResist           float64 // 免爆几率（0.0~1.0）
	DodgeRate            float64 // 闪避几率（0.0~1.0）
	DamageBonus          float64 // 附加伤害加成比例
	IncomingDamageBonus  float64 // 攻方针对当前目标门派的附加增伤比例（如法宝祭宝后门派增伤特效）
	DefenseBonus         float64 // 附加减伤比例
	MagicDefenseBonus    float64 // 法术伤害专属减免比例（如绝影身法）
	CritDamageBonus      float64 // 暴击伤害倍率加成
	CritDamageResist     float64 // 暴击伤害回避比例
	PhysCritDamageResist float64 // 物理暴击伤害回避比例
	CurseResist          float64 // 诅咒控制抗性比例（0.0~1.0）
	FlatDamage           int32   // 附加固定伤害点数
	EnhanceBonus         float64 // 攻强增伤比例
	EnhanceReduction     float64 // 防强减伤比例
	ElementAttack        int32   // 对应技能元素的属性攻击力
	ElementDefense       int32   // 对应技能元素的属性抗性值
	Penetrate            float64 // 物理或法术穿透比例（0.0~0.8）
	FabaoPenetrate       float64 // 法宝提供的物理或法术穿透比例（暴击时不参与暴击倍率放大）
	FabaoEnhanceBonus    float64 // 法宝提供的物理或法术增伤比例（暴击时不参与暴击倍率放大）
	DefEnhance           float64 // 防御强化或法防强化比例（战斗结算时与攻方穿透加减抵消后作用于防御）
	MustHit              bool    // 必中：无视目标闪避必定命中
	MagicCritDamageBonus float64 // 法怒：法术暴击时附加暴击伤害加成比例
	LowHPDamageReduce    float64 // 逆转：生命值低于 30% 时受到伤害降低比例
	HealBonusRate        float64 // 神农：使用或受到回复效果时回复量提升比例
}

// SkillHitResult 单次技能对单个目标的结算结果
type SkillHitResult struct {
	TargetID   int32
	Amount     int32 // 伤害量或恢复量
	IsHeal     bool
	IsCrit     bool
	IsDodged   bool
	RemainHP   int32
	RemainMP   int32
	TargetDead bool
}

// EffectiveCritRate 根据暴击率与免爆率计算最终暴击几率
func EffectiveCritRate(critRate, critResist float64) float64 {
	eff := critRate - critResist
	if eff < 0 {
		return 0
	}
	if eff > 1 {
		return 1
	}
	return eff
}

const (
	// DefaultDefenseRate 物理与法术统一防御系数
	DefaultDefenseRate = 1.0
	// DamageBreakCoeff 破防差值放大系数
	DamageBreakCoeff = 1.3
	// DamageFloorAtkRatio 按攻击力比例计算的基础保底系数
	DamageFloorAtkRatio = 0.10
	// DefaultDamageVariance 统一伤害随机波动比例
	DefaultDamageVariance = 0.05
	// BaseCritMultiplier 全游戏统一基础暴击倍率
	BaseCritMultiplier = 1.5
	// DefendDamageMultiplier 防御状态承伤比例
	DefendDamageMultiplier = 0.50
	// GuardShareMultiplier 护卫者分摊原始伤害比例
	GuardShareMultiplier = 0.30
	// MaxBuffDefenseReduction 状态减伤比例上限
	MaxBuffDefenseReduction = 0.80
	// MinDamageMultiplier 状态增伤与攻防强化倍率下限
	MinDamageMultiplier = 0.10
	// MaxPenetrateRate 防御穿透比例上限
	MaxPenetrateRate = 0.80
	// MaxDefEnhanceRate 防御强化与法防强化比例上限（与防御穿透对称封顶）
	MaxDefEnhanceRate = 0.80
)

// HitSpec 描述一次统一伤害或治疗结算的参数规格
type HitSpec struct {
	EffectType            SkillEffectType
	BaseAmount            int32
	AttackRate            float64
	TargetMaxHPRate       float64
	TargetMaxHPRateGrowth float64
	TargetMaxMPRate       float64
	TargetMaxMPRateGrowth float64
	TargetCurrentHPRate   float64
	LevelScaling          int32
	SkillLevel            int32
	Variance              float64
	CanCrit               bool
	FixedAmount           bool
}

// NormalAttackSpec 返回普通攻击的统一结算规格
func NormalAttackSpec() HitSpec {
	return HitSpec{
		EffectType: EffectTypePhysicalDamage,
		AttackRate: 1.0,
		SkillLevel: 1,
		Variance:   DefaultDamageVariance,
		CanCrit:    true,
	}
}

// NormalAttackSpecFor 按是否法系职业返回普通攻击的统一结算规格
func NormalAttackSpecFor(isMagical bool) HitSpec {
	spec := NormalAttackSpec()
	if isMagical {
		spec.EffectType = EffectTypeMagicalDamage
	}
	return spec
}

// CounterAttackSpec 返回被动反击的统一结算规格
func CounterAttackSpec(atkRate float64, flatBonus int32, skillLevel int32) HitSpec {
	if atkRate <= 0 {
		atkRate = 0.30
	}
	if skillLevel < 1 {
		skillLevel = 1
	}
	return HitSpec{
		EffectType: EffectTypePhysicalDamage,
		BaseAmount: flatBonus,
		AttackRate: atkRate,
		SkillLevel: skillLevel,
		Variance:   DefaultDamageVariance,
		CanCrit:    true,
	}
}

// MagicCounterAttackSpec 返回法术招架还击（如心剑回锋）的统一结算规格
func MagicCounterAttackSpec(atkRate float64, flatBonus int32, skillLevel int32) HitSpec {
	if atkRate <= 0 {
		atkRate = 0.30
	}
	if skillLevel < 1 {
		skillLevel = 1
	}
	return HitSpec{
		EffectType: EffectTypeMagicalDamage,
		BaseAmount: flatBonus,
		AttackRate: atkRate,
		SkillLevel: skillLevel,
		Variance:   DefaultDamageVariance,
		CanCrit:    true,
	}
}

// SkillHitSpec 将技能公式配置与施法等级转换为统一结算规格
func SkillHitSpec(f SkillFormula, skillLevel int32) HitSpec {
	if skillLevel < 1 {
		skillLevel = 1
	}
	return HitSpec{
		EffectType:            f.EffectType,
		BaseAmount:            f.BaseAmount,
		AttackRate:            f.AttackRate,
		TargetMaxHPRate:       f.TargetMaxHPRate,
		TargetMaxHPRateGrowth: f.TargetMaxHPRateGrowth,
		TargetMaxMPRate:       f.TargetMaxMPRate,
		TargetMaxMPRateGrowth: f.TargetMaxMPRateGrowth,
		TargetCurrentHPRate:   f.TargetCurrentHPRate,
		LevelScaling:          f.LevelScaling,
		SkillLevel:            skillLevel,
		Variance:              f.Variance,
		CanCrit:               f.CanCrit,
		FixedAmount:           f.FixedAmount,
	}
}

// EffectiveCritMultiplier 根据暴击加强与暴击伤害回避计算最终暴击倍率
func EffectiveCritMultiplier(critDmgBonus, critDmgResist float64) float64 {
	bonus := critDmgBonus
	if bonus < 0 {
		bonus = 0
	}
	resist := critDmgResist
	if resist < 0 {
		resist = 0
	}
	return 1.0 + (BaseCritMultiplier-1.0)*((1.0+bonus)/(1.0+resist))
}

// ApplyEnhanceRatio 按攻防强化比值调整最终伤害
func ApplyEnhanceRatio(raw, enhanceBonus, enhanceReduction float64) float64 {
	if enhanceBonus == 0 && enhanceReduction == 0 {
		return raw
	}
	num := 1.0 + enhanceBonus
	if num < MinDamageMultiplier {
		num = MinDamageMultiplier
	}
	den := 1.0 + enhanceReduction
	if den < MinDamageMultiplier {
		den = MinDamageMultiplier
	}
	return raw * (num / den)
}

// ApplyDefendReduction 计算防御姿态下减伤 50% 后的承伤值
func ApplyDefendReduction(rawDamage int32) int32 {
	if rawDamage < 1 {
		rawDamage = 1
	}
	dmg := int32(math.Round(float64(rawDamage) * DefendDamageMultiplier))
	if dmg < 1 {
		return 1
	}
	return dmg
}

// CalcGuardShareDamage 计算护卫者分摊的 30% 原始伤害
func CalcGuardShareDamage(rawDamage int32) int32 {
	if rawDamage < 1 {
		rawDamage = 1
	}
	share := int32(math.Round(float64(rawDamage) * GuardShareMultiplier))
	if share < 1 {
		return 1
	}
	return share
}

// ApplyLowHPDamageReduce 当目标生命值低于最大生命 30% 时按比例降低受到的伤害（逆转特效）
func ApplyLowHPDamageReduce(dmg, hp, maxHP int32, reduceRate float64) int32 {
	if dmg <= 0 || reduceRate <= 0 || maxHP <= 0 || hp <= 0 {
		return dmg
	}
	if int64(hp)*100 >= int64(maxHP)*30 {
		return dmg
	}
	if reduceRate >= 1.0 {
		return 1
	}
	reduced := int32(math.Round(float64(dmg) * (1.0 - reduceRate)))
	if reduced < 1 {
		return 1
	}
	return reduced
}

// ApplyHealBonus 计算回复量加成，施法方与受疗方取较大值避免自身回复重复叠加（神农特效）
func ApplyHealBonus(amount int32, casterRate, targetRate float64) int32 {
	if amount <= 0 {
		return amount
	}
	bonus := math.Max(casterRate, targetRate)
	if bonus <= 0 {
		return amount
	}
	boosted := int32(math.Round(float64(amount) * (1.0 + bonus)))
	if boosted <= amount {
		return amount + 1
	}
	return boosted
}

// ResolveDefenseAndGuard 统一结算目标防御姿态与护卫分摊后的最终承伤
func ResolveDefenseAndGuard(rawDamage int32, defending, guarded, ignoreDefense bool) (targetDamage, guardDamage int32) {
	if rawDamage < 1 {
		rawDamage = 1
	}
	if ignoreDefense {
		return rawDamage, 0
	}
	if guarded {
		return ApplyDefendReduction(rawDamage), CalcGuardShareDamage(rawDamage)
	}
	if defending {
		return ApplyDefendReduction(rawDamage), 0
	}
	return rawDamage, 0
}

// ResolveDamageHit 使用全场景统一公式结算单次技能、普攻或反击命中结果
func ResolveDamageHit(caster, target BattleStats, spec HitSpec) SkillHitResult {
	res := SkillHitResult{
		TargetID: target.ID,
		RemainHP: target.HP,
		RemainMP: target.MP,
	}

	if spec.EffectType == 0 {
		return res
	}

	skillLevel := spec.SkillLevel
	if skillLevel < 1 {
		skillLevel = 1
	}

	if spec.EffectType == EffectTypeHealHP || spec.EffectType == EffectTypeHealMP {
		res.IsHeal = true
		if spec.FixedAmount {
			amount := spec.BaseAmount
			if amount < 1 {
				amount = 1
			}
			res.Amount = amount
			if spec.EffectType == EffectTypeHealHP {
				res.RemainHP = target.HP + amount
				if target.MaxHP > 0 && res.RemainHP > target.MaxHP {
					res.RemainHP = target.MaxHP
				}
			} else {
				res.RemainMP = target.MP + amount
				if target.MaxMP > 0 && res.RemainMP > target.MaxMP {
					res.RemainMP = target.MaxMP
				}
			}
			return res
		}
		atk := float64(caster.MagicalAttack)
		raw := float64(spec.BaseAmount) + atk*spec.AttackRate + float64(spec.LevelScaling*(skillLevel-1))
		if spec.EffectType == EffectTypeHealHP && target.MaxHP > 0 {
			hpRate := spec.TargetMaxHPRate + spec.TargetMaxHPRateGrowth*float64(skillLevel-1)
			if hpRate > 0 {
				raw += float64(target.MaxHP) * hpRate
			}
		}
		if spec.EffectType == EffectTypeHealMP && target.MaxMP > 0 {
			mpRate := spec.TargetMaxMPRate + spec.TargetMaxMPRateGrowth*float64(skillLevel-1)
			if mpRate > 1.0 {
				mpRate = 1.0
			}
			if mpRate > 0 {
				raw += float64(target.MaxMP) * mpRate
			}
		}
		if spec.Variance > 0 {
			factor := 1.0 - spec.Variance + rollSkillRandFloat()*(2*spec.Variance)
			raw *= factor
		}
		if spec.EffectType == EffectTypeHealHP {
			effCrit := EffectiveCritRate(caster.CritRate, 0)
			if spec.CanCrit && effCrit > 0 && rollSkillRandFloat() < effCrit {
				res.IsCrit = true
				critDmgBonus := caster.CritDamageBonus
				if caster.MagicCritDamageBonus > 0 {
					critDmgBonus += caster.MagicCritDamageBonus
				}
				raw *= EffectiveCritMultiplier(critDmgBonus, 0)
			}
			if caster.DamageBonus != 0 {
				mult := 1.0 + caster.DamageBonus
				if mult < MinDamageMultiplier {
					mult = MinDamageMultiplier
				}
				raw *= mult
			}
			raw = ApplyEnhanceRatio(raw, caster.EnhanceBonus, 0)
		}
		amount := int32(math.Round(raw))
		if amount < 1 {
			amount = 1
		}
		amount = ApplyHealBonus(amount, caster.HealBonusRate, target.HealBonusRate)
		res.Amount = amount
		if spec.EffectType == EffectTypeHealHP {
			res.RemainHP = target.HP + amount
			if target.MaxHP > 0 && res.RemainHP > target.MaxHP {
				res.RemainHP = target.MaxHP
			}
		} else {
			res.RemainMP = target.MP + amount
			if target.MaxMP > 0 && res.RemainMP > target.MaxMP {
				res.RemainMP = target.MaxMP
			}
		}
		return res
	}

	if !caster.MustHit && target.DodgeRate > 0 && rollSkillRandFloat() < target.DodgeRate {
		res.IsDodged = true
		return res
	}

	var atk, def float64
	switch spec.EffectType {
	case EffectTypePhysicalDamage:
		if caster.PhysicalAttack > 0 {
			atk = float64(caster.PhysicalAttack)
		}
		if target.PhysicalDefense > 0 {
			def = float64(target.PhysicalDefense)
		}
	case EffectTypeMagicalDamage:
		if caster.MagicalAttack > 0 {
			atk = float64(caster.MagicalAttack)
		}
		if target.MagicalDefense > 0 {
			def = float64(target.MagicalDefense)
		}
	case EffectTypeTrueDamage:
		maxAtk := caster.MagicalAttack
		if caster.PhysicalAttack > maxAtk {
			maxAtk = caster.PhysicalAttack
		}
		if maxAtk > 0 {
			atk = float64(maxAtk)
		}
		def = 0
	}

	rate := spec.AttackRate
	if rate <= 0 {
		rate = 1.0
	}
	skillPower := float64(spec.BaseAmount) + float64(spec.LevelScaling*(skillLevel-1))

	varianceFactor := 1.0
	if spec.Variance > 0 {
		varianceFactor = 1.0 - spec.Variance + rollSkillRandFloat()*(2*spec.Variance)
	}

	evalNonCrit := func(pen, enhBonus, incomingDmgBonus float64) float64 {
		var coreBase float64
		if spec.EffectType == EffectTypeTrueDamage {
			coreBase = atk
		} else {
			if pen < 0 {
				pen = 0
			} else if pen > MaxPenetrateRate {
				pen = MaxPenetrateRate
			}
			defEnh := target.DefEnhance
			if defEnh < 0 {
				defEnh = 0
			} else if defEnh > MaxDefEnhanceRate {
				defEnh = MaxDefEnhanceRate
			}
			defFactor := 1.0 + defEnh - pen
			minDefFactor := 1.0 - MaxPenetrateRate
			if defFactor < minDefFactor {
				defFactor = minDefFactor
			}
			effDef := def * DefaultDefenseRate * defFactor
			diff := atk - effDef
			if diff < 0 {
				diff = 0
			}
			coreBase = diff*DamageBreakCoeff + atk*DamageFloorAtkRatio
		}

		r := (coreBase + skillPower + float64(caster.FlatDamage)) * rate
		if r < 1.0 {
			r = 1.0
		}
		r *= varianceFactor

		totalDmgBonus := caster.DamageBonus + incomingDmgBonus
		if totalDmgBonus != 0 {
			mult := 1.0 + totalDmgBonus
			if mult < MinDamageMultiplier {
				mult = MinDamageMultiplier
			}
			r *= mult
		}

		totalReduce := target.DefenseBonus
		if spec.EffectType == EffectTypeMagicalDamage && target.MagicDefenseBonus > 0 {
			totalReduce += target.MagicDefenseBonus
		}
		if totalReduce > 0 {
			if totalReduce > MaxBuffDefenseReduction {
				totalReduce = MaxBuffDefenseReduction
			}
			r *= (1.0 - totalReduce)
		}

		return ApplyEnhanceRatio(r, enhBonus, target.EnhanceReduction)
	}

	rawFull := evalNonCrit(caster.Penetrate, caster.EnhanceBonus, target.IncomingDamageBonus)
	raw := rawFull

	effCrit := EffectiveCritRate(caster.CritRate, target.CritResist)
	if spec.CanCrit && effCrit > 0 && rollSkillRandFloat() < effCrit {
		res.IsCrit = true
		critDmgBonus := caster.CritDamageBonus
		if spec.EffectType == EffectTypeMagicalDamage && caster.MagicCritDamageBonus > 0 {
			critDmgBonus += caster.MagicCritDamageBonus
		}
		critDmgResist := target.CritDamageResist
		if spec.EffectType == EffectTypePhysicalDamage && target.PhysCritDamageResist > 0 {
			critDmgResist += target.PhysCritDamageResist
		}
		critMult := EffectiveCritMultiplier(critDmgBonus, critDmgResist)
		if caster.FabaoPenetrate > 0 || caster.FabaoEnhanceBonus > 0 || target.IncomingDamageBonus > 0 {
			basePen := caster.Penetrate - caster.FabaoPenetrate
			if basePen < 0 {
				basePen = 0
			}
			baseEnh := caster.EnhanceBonus - caster.FabaoEnhanceBonus
			rawNoFabao := evalNonCrit(basePen, baseEnh, 0)
			fabaoBonus := rawFull - rawNoFabao
			if fabaoBonus < 0 {
				fabaoBonus = 0
			}
			raw = rawNoFabao*critMult + fabaoBonus
		} else {
			raw = rawFull * critMult
		}
	}

	dmg := int32(math.Round(raw))
	if dmg < 1 {
		dmg = 1
	}
	dmg = ApplyLowHPDamageReduce(dmg, target.HP, target.MaxHP, target.LowHPDamageReduce)
	if elemBonus := caster.ElementAttack - target.ElementDefense; elemBonus > 0 {
		dmg += elemBonus
	}
	if spec.TargetCurrentHPRate > 0 && target.HP > 0 {
		hpBonus := int32(math.Round(float64(target.HP) * spec.TargetCurrentHPRate))
		if hpBonus > 0 {
			dmg += hpBonus
		}
	}

	res.Amount = dmg
	if dmg >= target.HP {
		res.RemainHP = 0
		res.TargetDead = true
	} else {
		res.RemainHP = target.HP - dmg
	}

	return res
}
