package config

import "math"

// EquipSetCategory 装备套装大类
type EquipSetCategory int8

const (
	EquipSetNone   EquipSetCategory = 0
	EquipSetCommon EquipSetCategory = 1
	EquipSetSect   EquipSetCategory = 2
)

// EquipSetBonus 激活套装提供的属性加成（暴击类为万分比，如 1000 代表 10.0%）
type EquipSetBonus struct {
	PhysAtk   int32
	MagAtk    int32
	PhysDef   int32
	MagDef    int32
	MaxHP     int32
	CritBP    int16
	CritDmgBP int16
}

// EquipSetEntry 已激活的套装条目
type EquipSetEntry struct {
	Category       EquipSetCategory
	RequiredLevel  int16
	EffectiveLevel int16
	Tier           int8
	Quality        int8
	PieceCount     int
	Bonus          EquipSetBonus
}

// EquipSetEffectiveLevel 计算套装需求等级对应的等效档位（35~85 尾数为 5 跨至下一 10 级档位，95 独立，100 及以上按 2 倍递进）
func EquipSetEffectiveLevel(reqLevel int16) int16 {
	if reqLevel <= 0 {
		return reqLevel
	}
	if reqLevel >= 100 {
		return 100 + (reqLevel-100)*2
	}
	if reqLevel <= 85 && reqLevel%10 == 5 {
		return reqLevel + 5
	}
	return reqLevel
}

// EquipSetQualityRatio 返回品质激活套装时的倍率（仅仙品和精品生效）
func EquipSetQualityRatio(quality int8) float64 {
	switch quality {
	case QualityImmortal:
		return 1.0
	case QualityExquisite:
		return 0.7
	default:
		return 0.0
	}
}

func commonSetDefenseBase(effLvl int16) int32 {
	switch {
	case effLvl >= 60:
		return (int32(effLvl) - 50) * 4
	case effLvl >= 50:
		return 30
	case effLvl >= 40:
		return 25
	case effLvl >= 30:
		return 20
	case effLvl >= 20:
		return 15
	case effLvl >= 10:
		return 10
	default:
		return 5
	}
}

func commonSetHPBase(effLvl int16) int32 {
	switch {
	case effLvl >= 60:
		return (int32(effLvl) - 50) * 10
	case effLvl >= 50:
		return 80
	case effLvl >= 40:
		return 70
	case effLvl >= 30:
		return 50
	case effLvl >= 20:
		return 40
	case effLvl >= 10:
		return 25
	default:
		return 15
	}
}

func sectSetAtkBase(effLvl int16) int32 {
	switch {
	case effLvl >= 60:
		return (int32(effLvl) - 50) * 6
	case effLvl >= 50:
		return 40
	case effLvl >= 40:
		return 30
	case effLvl >= 30:
		return 20
	case effLvl >= 20:
		return 15
	case effLvl >= 10:
		return 10
	default:
		return 5
	}
}

func scaleSetInt(base int32, ratio float64) int32 {
	return int32(math.Round(float64(base) * ratio))
}

func scaleSetBP(bp int16, ratio float64) int16 {
	return int16(math.Round(float64(bp)*ratio/10.0)) * 10
}

// ComputeEquipSetTierBonus 计算套装阶位加成
func ComputeEquipSetTierBonus(category EquipSetCategory, reqLevel int16, tier int8, quality int8) EquipSetBonus {
	ratio := EquipSetQualityRatio(quality)
	if ratio <= 0 || reqLevel <= 0 {
		return EquipSetBonus{}
	}
	effLvl := EquipSetEffectiveLevel(reqLevel)

	switch category {
	case EquipSetCommon:
		switch tier {
		case 2:
			return EquipSetBonus{PhysDef: scaleSetInt(commonSetDefenseBase(effLvl), ratio)}
		case 4:
			return EquipSetBonus{MagDef: scaleSetInt(commonSetDefenseBase(effLvl), ratio)}
		case 6:
			return EquipSetBonus{MaxHP: scaleSetInt(commonSetHPBase(effLvl), ratio)}
		}
	case EquipSetSect:
		critBP := int16(effLvl) * 10
		if critBP < 100 {
			critBP = 100
		}
		switch tier {
		case 2:
			atk := scaleSetInt(sectSetAtkBase(effLvl), ratio)
			return EquipSetBonus{PhysAtk: atk, MagAtk: atk}
		case 4:
			return EquipSetBonus{CritBP: scaleSetBP(critBP, ratio)}
		case 6:
			return EquipSetBonus{CritDmgBP: scaleSetBP(critBP*2, ratio)}
		}
	}
	return EquipSetBonus{}
}
