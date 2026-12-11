package config

import (
	"fmt"
	"math/rand/v2"
	"sort"
)

// 青铜锻造等级、等阶与附加属性点参数
const (
	BronzeMinTier          int8  = 1
	BronzeMaxTier          int8  = 6
	BronzeCraftMinLevel    int16 = 30
	BronzeBonusLevelOffset int16 = 25
	BronzeShopPriceCrystal int32 = 5
)

// CraftPartTab 装备锻造配方列表中的单个部位页签
type CraftPartTab struct {
	Label string
	Slot  int8
}

// CraftCategoryGroup 装备锻造大师的三大工艺目录分组
type CraftCategoryGroup struct {
	Name string
	Tabs []CraftPartTab
}

// CraftCategoryGroups 对应兵甲锻造、防具裁制与饰品工艺三大目录及其部位页签
var CraftCategoryGroups = []CraftCategoryGroup{
	{
		Name: "兵甲锻造",
		Tabs: []CraftPartTab{
			{Label: "武器", Slot: 13},
			{Label: "护腕", Slot: 8},
			{Label: "手套", Slot: 9},
			{Label: "头盔", Slot: 1},
		},
	},
	{
		Name: "防具裁制",
		Tabs: []CraftPartTab{
			{Label: "盔甲", Slot: 3},
			{Label: "肩甲", Slot: 2},
			{Label: "腰带", Slot: 4},
			{Label: "裤子", Slot: 5},
			{Label: "鞋子", Slot: 10},
		},
	},
	{
		Name: "饰品工艺",
		Tabs: []CraftPartTab{
			{Label: "披风", Slot: 7},
			{Label: "饰品", Slot: 12},
			{Label: "项链", Slot: 6},
			{Label: "戒指", Slot: 11},
		},
	},
}

// BronzeCostForLevel 计算锻造指定等级装备所需的青铜数量
// 30-39 级消耗 2 个，40-49 级消耗 3 个，50-59 级消耗 4 个，每提升 10 级递增 1 个
func BronzeCostForLevel(reqLevel int16) int32 {
	if reqLevel < BronzeCraftMinLevel {
		return 1
	}
	cost := int32(reqLevel/10) - 1
	if cost < 1 {
		cost = 1
	}
	return cost
}

// BronzeSingleLineBonusPoints 计算青铜锻造单条附加五维属性点数（(等级 - 25) / 4）
func BronzeSingleLineBonusPoints(reqLevel int16) int16 {
	if reqLevel < BronzeCraftMinLevel {
		return 0
	}
	pts := (reqLevel - BronzeBonusLevelOffset) / 4
	if pts < 1 {
		pts = 1
	}
	return pts
}

// BronzeMaxBonusStatPoints 计算青铜锻造双条附加五维属性合计点数（(等级 - 25) / 2）
func BronzeMaxBonusStatPoints(reqLevel int16) int16 {
	if reqLevel < BronzeCraftMinLevel {
		return 0
	}
	pts := (reqLevel - BronzeBonusLevelOffset) / 2
	if pts < 2 {
		pts = 2
	}
	return pts
}

// BronzeBonusStatPointsForLevel 返回青铜锻造附加五维属性最高合计点数（双条合计 (等级 - 25) / 2）
func BronzeBonusStatPointsForLevel(reqLevel int16) int16 {
	return BronzeMaxBonusStatPoints(reqLevel)
}

// RollBronzeCraftQualityWithRand 按青铜等阶抽取锻造装备品质（r 为 nil 时使用全局随机源）
// 一等 100% 良品；二等 30% 上品 / 70% 良品；三等按 60:20:10 权重抽取上品 / 良品 / 精品；
// 四等 100% 精品；五等 100% 仙品；六等 100% 仙品
func RollBronzeCraftQualityWithRand(bronzeTier int8, r *rand.Rand) int8 {
	switch bronzeTier {
	case 1:
		return QualityGood
	case 2:
		if intNWithRand(r, 100) < 30 {
			return QualityFine
		}
		return QualityGood
	case 3:
		roll := intNWithRand(r, 90)
		switch {
		case roll < 60:
			return QualityFine
		case roll < 80:
			return QualityGood
		default:
			return QualityExquisite
		}
	case 4:
		return QualityExquisite
	case 5, 6:
		return QualityImmortal
	default:
		if bronzeTier > BronzeMaxTier {
			return QualityImmortal
		}
		return QualityGood
	}
}

// RollBronzeCraftQuality 按青铜等阶抽取锻造装备品质
func RollBronzeCraftQuality(bronzeTier int8) int8 {
	return RollBronzeCraftQualityWithRand(bronzeTier, nil)
}

// RollBronzeCraftQualificationsWithRand 按青铜等阶与品质生成锻造装备资质词条
// 六等青铜 100% 产出完美资质，其余等阶与现有装备资质概率规则保持一致
func RollBronzeCraftQualificationsWithRand(tpl *EquipmentTemplate, bronzeTier int8, qualityTier int8, r *rand.Rand) []QualificationEntry {
	if tpl == nil || !tpl.CanAppraise() {
		return nil
	}
	if bronzeTier >= BronzeMaxTier {
		return tpl.RollPerfectQualificationsWithRand(qualityTier, r)
	}
	return tpl.RollQualificationsWithRand(qualityTier, r)
}

func addBonusPointByIndex(bp *EquipmentBonusPoints, idx int, val int16) {
	switch idx {
	case 0:
		bp.Strength += val
	case 1:
		bp.Defense += val
	case 2:
		bp.Vitality += val
	case 3:
		bp.Intellect += val
	default:
		bp.Agility += val
	}
}

func scaleQuarterMinOne(v int16) int16 {
	if v <= 0 {
		return 0
	}
	v /= 4
	if v < 1 {
		v = 1
	}
	return v
}

func scaleBonusPointsQuarter(bp *EquipmentBonusPoints) {
	bp.Strength = scaleQuarterMinOne(bp.Strength)
	bp.Defense = scaleQuarterMinOne(bp.Defense)
	bp.Vitality = scaleQuarterMinOne(bp.Vitality)
	bp.Intellect = scaleQuarterMinOne(bp.Intellect)
	bp.Agility = scaleQuarterMinOne(bp.Agility)
}

// RollBronzeCraftBonusPointsWithRand 为青铜锻造装备随机生成附加五维属性点
func RollBronzeCraftBonusPointsWithRand(reqLevel int16, r *rand.Rand) EquipmentBonusPoints {
	maxSingle := BronzeSingleLineBonusPoints(reqLevel)
	if maxSingle <= 0 {
		return EquipmentBonusPoints{}
	}
	roll := intNWithRand(r, 100)
	if roll < 30 {
		return EquipmentBonusPoints{}
	}
	var bp EquipmentBonusPoints
	firstIdx := intNWithRand(r, 5)
	val1 := int16(1 + intNWithRand(r, int(maxSingle)))
	if roll < 65 {
		addBonusPointByIndex(&bp, firstIdx, val1)
	} else {
		maxDouble := BronzeMaxBonusStatPoints(reqLevel)
		maxSecond := maxDouble - maxSingle
		if maxSecond < 1 {
			maxSecond = 1
		}
		val2 := int16(1 + intNWithRand(r, int(maxSecond)))
		secondIdx := (firstIdx + 1 + intNWithRand(r, 4)) % 5
		addBonusPointByIndex(&bp, firstIdx, val1)
		addBonusPointByIndex(&bp, secondIdx, val2)
	}

	attenuateRoll := intNWithRand(r, 100)
	if attenuateRoll < 30 {
		scaleBonusPointsQuarter(&bp)
	} else if attenuateRoll < 60 {
		scaleBonusPointsQuarter(&bp)
	}
	return bp
}

// RollBronzeCraftBonusPoints 为青铜锻造装备随机生成附加五维属性点
func RollBronzeCraftBonusPoints(reqLevel int16) EquipmentBonusPoints {
	return RollBronzeCraftBonusPointsWithRand(reqLevel, nil)
}

// BronzeTierRuleSummary 返回指定青铜等阶的简短名称说明
func BronzeTierRuleSummary(bronzeTier int8) string {
	if bt, ok := GetBronzeTemplateByTier(bronzeTier); ok && bt != nil {
		return bt.Name
	}
	return "青铜"
}

// IsCraftableEquipmentTemplate 判断装备模板是否属于装备锻造大师可锻造范围
func IsCraftableEquipmentTemplate(tpl *EquipmentTemplate) bool {
	if tpl == nil {
		return false
	}
	if tpl.RequiredLevel < BronzeCraftMinLevel {
		return false
	}
	if tpl.Slot == 15 || tpl.Slot == 17 || IsWingTemplate(tpl) {
		return false
	}
	if tpl.PriceCrystal > 0 || ParseQualityTier(tpl.Quality) != QualityCommon {
		return false
	}
	return isCraftableSlot(tpl.Slot)
}

func isCraftableSlot(slot int8) bool {
	for _, group := range CraftCategoryGroups {
		for _, tab := range group.Tabs {
			if tab.Slot == slot {
				return true
			}
		}
	}
	return false
}

// GetCraftRecipesForSlot 返回指定装备槽位的可锻造模板列表，本门派可用装备排在前列，同组内按等级降序排列
func GetCraftRecipesForSlot(slot int8, playerSect int8) []*EquipmentTemplate {
	all := GetAllEquipmentTemplates()
	recipes := make([]*EquipmentTemplate, 0, 24)
	for _, tpl := range all {
		if tpl == nil || tpl.Slot != slot || !IsCraftableEquipmentTemplate(tpl) {
			continue
		}
		recipes = append(recipes, tpl)
	}

	sort.Slice(recipes, func(i, j int) bool {
		a, b := recipes[i], recipes[j]
		aCompat := playerSect > 0 && CanSectEquip(ParseSectCode(a.RequiredSect), playerSect)
		bCompat := playerSect > 0 && CanSectEquip(ParseSectCode(b.RequiredSect), playerSect)
		if aCompat != bCompat {
			return aCompat
		}
		if a.RequiredLevel != b.RequiredLevel {
			return a.RequiredLevel > b.RequiredLevel
		}
		return a.TemplateID < b.TemplateID
	})
	return recipes
}

// FormatCraftRecipePreviewDescription 生成配方预览详情文本（仅展示装备基础属性与青铜消耗数量）
func FormatCraftRecipePreviewDescription(tpl *EquipmentTemplate, viewerSect int8) string {
	if tpl == nil {
		return ""
	}
	baseDesc := tpl.FormatDetailDescriptionForViewer(QualityGood, 0, tpl.MaxDurability, false, nil, 0, nil, viewerSect)
	bronzeCost := BronzeCostForLevel(tpl.RequiredLevel)
	return baseDesc + "_" + fmt.Sprintf("*9所需材料：*0青铜 x%d", bronzeCost)
}

// ShortSectLabel 返回用于在锻造列表中展示的门派简称
func ShortSectLabel(requiredSect string) string {
	code := ParseSectCode(requiredSect)
	switch code {
	case 0:
		return "通用"
	case SectGroupPhysical:
		return "物理"
	case SectGroupMagic:
		return "法术"
	case 1:
		return "无双"
	case 2:
		return "影舞"
	case 3:
		return "碧云"
	case 4:
		return "蜀山"
	case 5:
		return "昆仑"
	case 6:
		return "蓬莱"
	case 7:
		return "星魂"
	case 8:
		return "天玄"
	default:
		return "通用"
	}
}
