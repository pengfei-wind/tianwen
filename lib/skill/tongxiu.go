package skill

import (
	"fmt"
	"math"
)

// TongXiuSpec 通用修炼（通修）条目配置
type TongXiuSpec struct {
	SkillID                 int32
	Name                    string
	Tab                     int // 所属页签，零值默认为通修（TabTongXiu）
	Page                    int
	Slot                    int
	MaxLevel                int16
	PowerPerLevels          int // 每升多少级增加 1 点普通修炼实力
	IconID                  int32
	EffectUnitLabel         string
	EffectPerLevel          int32
	PhysAtkPerLevel         int32
	MagAtkPerLevel          int32
	PhysDefPerLevel         int32
	MagDefPerLevel          int32
	MaxHPPerLevel           int32
	MaxHPPercentPerLevel    int32 // 生命上限万分比（10 代表 0.1%）
	MaxMPPer2Levels         int32 // 每升 2 级增加的魔法值上限（向下取整）
	MaxStaminaPerLevel      int16
	MaxVitalityPerLevel     int16
	LightningAtkPerLevel    int32
	WindResistPerLevel      int16
	LightningResistPerLevel int16
	WaterResistPerLevel     int16
	FireResistPerLevel      int16
	EarthResistPerLevel     int16
	SealHitPerLevel         int16
	SealResistPerLevel      int16
	PoisonDmgBonusPerLevel  int32
	PoisonDmgReducePerLevel int32
	EquipPercentPerLevel    int16
	EquipSlots              []int8
	CustomDesc              string
	CustomLevelDesc         func(level int32) string
}

// EffectiveTab 返回技能实际所属的技能面板页签
func (s TongXiuSpec) EffectiveTab() int {
	if s.Tab != 0 {
		return s.Tab
	}
	return TabTongXiu
}

// CalcMaxMPBonus 计算指定等级提供的魔法值上限加成（向下取整）
func (s TongXiuSpec) CalcMaxMPBonus(level int16) int32 {
	if level <= 0 || s.MaxMPPer2Levels <= 0 {
		return 0
	}
	return int32(level) * s.MaxMPPer2Levels / 2
}

var tongXiuSpecs = []TongXiuSpec{
	{
		SkillID:         119001,
		Name:            "攻击修炼",
		Page:            0,
		Slot:            0,
		MaxLevel:        150,
		PowerPerLevels:  5,
		IconID:          IconID(5871616, 34),
		EffectUnitLabel: "攻击力",
		EffectPerLevel:  5,
		PhysAtkPerLevel: 5,
	},
	{
		SkillID:         119002,
		Name:            "防御修炼",
		Page:            0,
		Slot:            1,
		MaxLevel:        150,
		PowerPerLevels:  5,
		IconID:          IconID(5511616, 24),
		EffectUnitLabel: "防御力",
		EffectPerLevel:  5,
		PhysDefPerLevel: 5,
	},
	{
		SkillID:         119003,
		Name:            "抗法修炼",
		Page:            0,
		Slot:            2,
		MaxLevel:        150,
		PowerPerLevels:  5,
		IconID:          IconID(5511616, 25),
		EffectUnitLabel: "法术防御",
		EffectPerLevel:  5,
		MagDefPerLevel:  5,
	},
	{
		SkillID:              119004,
		Name:                 "雷灵修炼",
		Page:                 0,
		Slot:                 3,
		MaxLevel:             150,
		PowerPerLevels:       5,
		IconID:               IconID(5511616, 1),
		EffectUnitLabel:      "雷系伤害",
		EffectPerLevel:       5,
		LightningAtkPerLevel: 5,
	},
	{
		SkillID:            119005,
		Name:               "抗风修炼",
		Page:               0,
		Slot:               4,
		MaxLevel:           150,
		PowerPerLevels:     5,
		IconID:             IconID(5871616, 32),
		EffectUnitLabel:    "风系防御",
		EffectPerLevel:     5,
		WindResistPerLevel: 5,
	},
	{
		SkillID:                 119006,
		Name:                    "抗雷修炼",
		Page:                    1,
		Slot:                    0,
		MaxLevel:                150,
		PowerPerLevels:          5,
		IconID:                  IconID(5511616, 0),
		EffectUnitLabel:         "雷系防御",
		EffectPerLevel:          5,
		LightningResistPerLevel: 5,
	},
	{
		SkillID:             119007,
		Name:                "抗水修炼",
		Page:                1,
		Slot:                1,
		MaxLevel:            150,
		PowerPerLevels:      5,
		IconID:              IconID(5511616, 7),
		EffectUnitLabel:     "水系防御",
		EffectPerLevel:      5,
		WaterResistPerLevel: 5,
	},
	{
		SkillID:            119008,
		Name:               "抗火修炼",
		Page:               1,
		Slot:               2,
		MaxLevel:           150,
		PowerPerLevels:     5,
		IconID:             IconID(5511616, 22),
		EffectUnitLabel:    "火系防御",
		EffectPerLevel:     5,
		FireResistPerLevel: 5,
	},
	{
		SkillID:             119009,
		Name:                "抗土修炼",
		Page:                1,
		Slot:                3,
		MaxLevel:            150,
		PowerPerLevels:      5,
		IconID:              IconID(5871616, 10),
		EffectUnitLabel:     "土系防御",
		EffectPerLevel:      5,
		EarthResistPerLevel: 5,
	},
	{
		SkillID:         119011,
		Name:            "法术掌控",
		Page:            1,
		Slot:            4,
		MaxLevel:        150,
		PowerPerLevels:  5,
		IconID:          IconID(5871616, 7),
		EffectUnitLabel: "法术攻击力",
		EffectPerLevel:  5,
		MagAtkPerLevel:  5,
		MaxMPPer2Levels: 3,
		CustomDesc:      "永久提升自身法术攻击力与魔法值上限，每级提升5点法术攻击力与1.5点魔法值上限。",
		CustomLevelDesc: func(level int32) string {
			return fmt.Sprintf("法术攻击力提升%d点，魔法值上限增加%d点。", level*5, level*3/2)
		},
	},
	{
		SkillID:         119012,
		Name:            "诅咒掌控",
		Page:            2,
		Slot:            0,
		MaxLevel:        150,
		PowerPerLevels:  5,
		IconID:          IconID(5871616, 8),
		SealHitPerLevel: 10,
		CustomDesc:      "永久提升自身封印与控制命中，每级提升0.1%。",
		CustomLevelDesc: func(level int32) string {
			return fmt.Sprintf("封印与控制命中提升%.1f%%。", float64(level)*0.1)
		},
	},
	{
		SkillID:            119013,
		Name:               "坚韧掌控",
		Page:               2,
		Slot:               1,
		MaxLevel:           150,
		PowerPerLevels:     5,
		IconID:             IconID(5871616, 20),
		SealResistPerLevel: 10,
		CustomDesc:         "永久提升自身抗封与抗控制，每级提升0.1%。",
		CustomLevelDesc: func(level int32) string {
			return fmt.Sprintf("抗封与抗控制提升%.1f%%。", float64(level)*0.1)
		},
	},
	{
		SkillID:                 119014,
		Name:                    "毒系掌控",
		Page:                    2,
		Slot:                    2,
		MaxLevel:                150,
		PowerPerLevels:          5,
		IconID:                  IconID(5871616, 14),
		PoisonDmgBonusPerLevel:  5,
		PoisonDmgReducePerLevel: 5,
		CustomDesc:              "永久提升自身毒系伤害并降低所受毒系伤害，每级各5点。",
		CustomLevelDesc: func(level int32) string {
			v := level * 5
			return fmt.Sprintf("毒系伤害提升%d点，所受毒系伤害降低%d点。", v, v)
		},
	},
	{
		SkillID:              119015,
		Name:                 "归元护体",
		Page:                 2,
		Slot:                 3,
		MaxLevel:             12,
		PowerPerLevels:       1,
		IconID:               IconID(5871616, 11),
		EquipPercentPerLevel: 1,
		EquipSlots:           []int8{3, 2, 4, 5, 10},
		CustomDesc:           "永久提升穿戴防具（盔甲、肩甲、腰带、裤子、鞋子）属性，每级提升1%。",
		CustomLevelDesc: func(level int32) string {
			return fmt.Sprintf("防具属性提升%d%%。", level)
		},
	},
	{
		SkillID:              119016,
		Name:                 "灵力精通",
		Page:                 2,
		Slot:                 4,
		MaxLevel:             12,
		PowerPerLevels:       1,
		IconID:               IconID(5871616, 34),
		EquipPercentPerLevel: 1,
		EquipSlots:           []int8{7, 12, 6, 11},
		CustomDesc:           "永久提升穿戴饰品（披风、饰品、项链、戒指）属性，每级提升1%。",
		CustomLevelDesc: func(level int32) string {
			return fmt.Sprintf("饰品属性提升%d%%。", level)
		},
	},
	{
		SkillID:              119017,
		Name:                 "人兵合一",
		Page:                 3,
		Slot:                 0,
		MaxLevel:             12,
		PowerPerLevels:       1,
		IconID:               IconID(5511616, 12),
		EquipPercentPerLevel: 1,
		EquipSlots:           []int8{13},
		CustomDesc:           "永久提升穿戴武器属性，每级提升1%。",
		CustomLevelDesc: func(level int32) string {
			return fmt.Sprintf("武器属性提升%d%%。", level)
		},
	},
	{
		SkillID:              119018,
		Name:                 "金钟罡气",
		Page:                 3,
		Slot:                 1,
		MaxLevel:             12,
		PowerPerLevels:       1,
		IconID:               IconID(5871616, 20),
		EquipPercentPerLevel: 1,
		EquipSlots:           []int8{1, 8, 9},
		CustomDesc:           "永久提升穿戴兵甲（头盔、护腕、手套）属性，每级提升1%。",
		CustomLevelDesc: func(level int32) string {
			return fmt.Sprintf("兵甲属性提升%d%%。", level)
		},
	},
	{
		SkillID:         119010,
		Name:            "生命修炼",
		Page:            3,
		Slot:            2,
		MaxLevel:        150,
		PowerPerLevels:  5,
		IconID:          IconID(5871616, 6),
		EffectUnitLabel: "生命上限",
		EffectPerLevel:  5,
		MaxHPPerLevel:   5,
	},
	{
		SkillID:              119019,
		Name:                 "健身之术",
		Tab:                  TabLife,
		Page:                 0,
		Slot:                 0,
		MaxLevel:             120,
		IconID:               IconID(5781616, 2),
		MaxStaminaPerLevel:   10,
		MaxHPPercentPerLevel: 10,
		CustomDesc:           "永久提升自身体力上限与生命上限，每级提升10点体力上限与0.1%生命上限。",
		CustomLevelDesc: func(level int32) string {
			return fmt.Sprintf("体力上限提升%d点，生命上限提升%.1f%%。", level*10, float64(level)*0.1)
		},
	},
	{
		SkillID:              119020,
		Name:                 "养生之道",
		Tab:                  TabLife,
		Page:                 0,
		Slot:                 1,
		MaxLevel:             120,
		IconID:               IconID(5781616, 2),
		MaxVitalityPerLevel:  10,
		MaxHPPercentPerLevel: 10,
		CustomDesc:           "永久提升自身活力上限与生命上限，每级提升10点活力上限与0.1%生命上限。",
		CustomLevelDesc: func(level int32) string {
			return fmt.Sprintf("活力上限提升%d点，生命上限提升%.1f%%。", level*10, float64(level)*0.1)
		},
	},
}

var tongXiuSpecByName = func() map[string]TongXiuSpec {
	m := make(map[string]TongXiuSpec, len(tongXiuSpecs))
	for _, spec := range tongXiuSpecs {
		m[spec.Name] = spec
	}
	return m
}()

// AllTongXiuSpecs 返回所有已实现的通修条目副本
func AllTongXiuSpecs() []TongXiuSpec {
	out := make([]TongXiuSpec, len(tongXiuSpecs))
	copy(out, tongXiuSpecs)
	return out
}

// LookupTongXiuSpec 按技能名称查找通修配置
func LookupTongXiuSpec(name string) (TongXiuSpec, bool) {
	spec, ok := tongXiuSpecByName[name]
	return spec, ok
}

// TongXiuPowerForCap 按等级上限换算普通修炼实力（12 级上限每级 1 点，150 级上限每 5 级 1 点）
func TongXiuPowerForCap(level, maxLevel int16) int {
	if level <= 0 {
		return 0
	}
	if maxLevel > 0 && maxLevel <= 12 {
		return int(level)
	}
	return int(level) / 5
}

// TongXiuPower 返回指定通修技能在当前等级提供的普通修炼实力
func TongXiuPower(name string, level int16) int {
	if level <= 0 {
		return 0
	}
	spec, ok := LookupTongXiuSpec(name)
	if !ok || spec.EffectiveTab() == TabLife {
		return 0
	}
	if spec.PowerPerLevels > 0 {
		return int(level) / spec.PowerPerLevels
	}
	return TongXiuPowerForCap(level, spec.MaxLevel)
}

// TongXiuEffectiveCap 返回指定通修在当前角色等级下实际允许学习到的最高等级
func TongXiuEffectiveCap(spec TongXiuSpec, playerLevel int) int16 {
	maxLv := spec.MaxLevel
	if maxLv <= 0 {
		maxLv = 150
	}
	if playerLevel < 0 {
		return 0
	}
	if maxLv <= 12 {
		capByLevel := int16(playerLevel / 10)
		if capByLevel > maxLv {
			return maxLv
		}
		return capByLevel
	}
	if playerLevel < int(maxLv) {
		return int16(playerLevel)
	}
	return maxLv
}

// NormalTongXiuCoinAndCultCost 按普通通修升级目标等级计算银两（储备金）与修为消耗
func NormalTongXiuCoinAndCultCost(nextLevel int) int64 {
	if nextLevel < 1 {
		nextLevel = 1
	}
	k := float64(nextLevel - 1)
	raw := 500.0 + 0.575*k*k*k + 0.12*k*k
	rounded := int64(math.Round(raw/50.0)) * 50
	floorVal := int64(500) + int64(nextLevel-1)*50
	if rounded < floorVal {
		return floorVal
	}
	return rounded
}

func normalTongXiuStepCost(nextLevel int) (cultCost int32, expCost int64, reserveCost int64) {
	cost := NormalTongXiuCoinAndCultCost(nextLevel)
	cultCost = int32(cost)
	expCost = int64(nextLevel)*500 + 500
	reserveCost = cost
	return cultCost, expCost, reserveCost
}

// TongXiuUpgradeStepCost 返回指定通修从 curLevel 升至下一级所需的等级、修为、经验与储备金
func TongXiuUpgradeStepCost(spec TongXiuSpec, curLevel int16) (reqLevel int, cultCost int32, expCost int64, reserveCost int64) {
	nextLevel := int(curLevel) + 1
	if nextLevel < 1 {
		nextLevel = 1
	}
	if spec.MaxLevel > 0 && spec.MaxLevel <= 12 {
		reqLevel = nextLevel * 10
		startLv := (nextLevel-1)*10 + 1
		endLv := nextLevel * 10
		for lv := startLv; lv <= endLv; lv++ {
			stepCult, stepExp, stepReserve := normalTongXiuStepCost(lv)
			cultCost += stepCult
			expCost += stepExp
			reserveCost += stepReserve
		}
		return reqLevel, cultCost, expCost, reserveCost
	}
	reqLevel = nextLevel
	cultCost, expCost, reserveCost = normalTongXiuStepCost(nextLevel)
	return reqLevel, cultCost, expCost, reserveCost
}

// TongXiuMaxAffordableLevels 计算角色按当前等级上限与资源最多可连续提升的通修级数与总消耗
func TongXiuMaxAffordableLevels(spec TongXiuSpec, curLevel int16, playerLevel int, cult int32, exp, totalCoins int64) (levels int16, cultCost int32, expCost int64, coinCost int64) {
	if curLevel < 0 {
		curLevel = 0
	}
	maxLv := TongXiuEffectiveCap(spec, playerLevel)
	if curLevel >= maxLv {
		return 0, 0, 0, 0
	}
	for lv := curLevel; lv < maxLv; lv++ {
		_, stepCult, stepExp, stepCoin := TongXiuUpgradeStepCost(spec, lv)
		if int64(cultCost)+int64(stepCult) > int64(cult) {
			break
		}
		if expCost+stepExp > exp {
			break
		}
		if coinCost+stepCoin > totalCoins {
			break
		}
		cultCost += stepCult
		expCost += stepExp
		coinCost += stepCoin
		levels++
	}
	return levels, cultCost, expCost, coinCost
}
