package config

import (
	"fmt"
	"strings"
)

// 回血与回蓝药品模板编号，对应客户端 5261616.png 帧索引
const (
	PotionSmallHPID  int32 = 2001002618 // 5261616 第 18 帧红色药罐，金创药
	PotionMediumHPID int32 = 2001002621 // 5261616 第 21 帧红粉药罐，大金创药
	PotionLargeHPID  int32 = 2001002620 // 5261616 第 20 帧红色药罐，九转回春丹
	PotionSmallMPID  int32 = 2001002622 // 5261616 第 22 帧蓝色药罐，回气丹
	PotionLargeMPID  int32 = 2001002623 // 5261616 第 23 帧深蓝药罐，大回气丹
	PotionReviveID   int32 = 2001003106 // 5311616 第 6 帧金色灵珠，复活丹

	LegacyPotionHPID int32 = 1000001
	LegacyPotionMPID int32 = 1000002

	CultivationPillID       int32 = -1994958568 // 无符号 2300008728，ITEMID_FUNCTOR 区间，5871616 第 28 帧金橙丹珠，修为丹
	AuraStoneID             int32 = -1994962170 // 无符号 2300005126，ITEMID_FUNCTOR 区间，5511616 第 26 帧湛蓝旋珠，灵气石
	LegacyCultivationPillID int32 = 2001008728
	LegacyAuraStoneID       int32 = 2001005126

	AutoHPPoolItemID       int32 = -1994964195 // 无符号 2300003101，ITEMID_FUNCTOR 区间，5311616 第 1 帧红袋，大红药包
	AutoMPPoolItemID       int32 = -1994964196 // 无符号 2300003100，ITEMID_FUNCTOR 区间，5311616 第 0 帧蓝袋，大蓝药包
	LegacyAutoHPPoolItemID int32 = -1994964887
	LegacyAutoMPPoolItemID int32 = -1994964889

	// MedusaEggID 小蛇怪宠物蛋模板编号（无符号 2300003004，对应 5301616.png 第 5 帧紫色灵卵）
	MedusaEggID           int32 = -1994964292
	MedusaEggName               = "小蛇怪"
	MedusaEggPriceCrystal int32 = 100
)

// PotionSpec 消耗品模板配置
type PotionSpec struct {
	TemplateID      int32
	Name            string
	RestoreHP       int32
	RestoreMP       int32
	IsRevive        bool
	GainCultivation int32
	GainAura        int32
	AutoHPPool      int64
	AutoMPPool      int64
	PriceSilver     int32
	PriceCrystal    int32
	Description     string
}

// PotionCatalog 长安药铺在售红蓝药品目录
var PotionCatalog = []PotionSpec{
	{
		TemplateID:  PotionSmallHPID,
		Name:        "金创药",
		RestoreHP:   500,
		PriceSilver: 100,
		Description: "外伤灵药，使用后恢复 500 点气血",
	},
	{
		TemplateID:  PotionMediumHPID,
		Name:        "大金创药",
		RestoreHP:   2000,
		PriceSilver: 300,
		Description: "上等疗伤丹药，使用后恢复 2000 点气血",
	},
	{
		TemplateID:  PotionLargeHPID,
		Name:        "九转回春丹",
		RestoreHP:   5000,
		PriceSilver: 600,
		Description: "仙家回春妙药，使用后恢复 5000 点气血",
	},
	{
		TemplateID:  PotionSmallMPID,
		Name:        "回气丹",
		RestoreMP:   500,
		PriceSilver: 100,
		Description: "凝神回元丹药，使用后恢复 500 点法力",
	},
	{
		TemplateID:  PotionLargeMPID,
		Name:        "大回气丹",
		RestoreMP:   2000,
		PriceSilver: 300,
		Description: "高纯聚灵宝丹，使用后恢复 2000 点法力",
	},
	{
		TemplateID:  PotionReviveID,
		Name:        "复活丹",
		RestoreHP:   400,
		IsRevive:    true,
		PriceSilver: 1500,
		Description: "起死回生之仙丹，战斗中可复活倒地队友或宠物并恢复 400 点气血与一半法力",
	},
}

// CultivationShopCatalog 金铃侍女商店售卖的修为丹与灵气石目录
var CultivationShopCatalog = []PotionSpec{
	{
		TemplateID:      CultivationPillID,
		Name:            "修为丹",
		GainCultivation: 100000,
		PriceSilver:     10000,
		Description:     "凝聚仙家修为精华的宝丹，使用后增加 100000 点修为",
	},
	{
		TemplateID:  AuraStoneID,
		Name:        "灵气石",
		GainAura:    10000,
		PriceSilver: 5000,
		Description: "蕴含精纯天地灵气的灵石，使用后增加 10000 点灵气",
	},
}

// AutoRestorePoolCatalog 自动回血与回蓝药包目录
var AutoRestorePoolCatalog = []PotionSpec{
	{
		TemplateID:  AutoHPPoolItemID,
		Name:        "大红药包",
		AutoHPPool:  100000,
		PriceSilver: 100000,
		Description: "自动回血药包，使用后获得 10 万点自动回血储备，使用时与每次战斗结束自动补满人物及出战宠物气血，累计消耗完毕后失效",
	},
	{
		TemplateID:  AutoMPPoolItemID,
		Name:        "大蓝药包",
		AutoMPPool:  30000,
		PriceSilver: 100000,
		Description: "自动回蓝药包，使用后获得 3 万点自动回蓝储备，使用时与每次战斗结束自动补满人物及出战宠物法力，累计消耗完毕后失效",
	},
}

var potionSpecMap = func() map[int32]*PotionSpec {
	m := make(map[int32]*PotionSpec, len(PotionCatalog)+len(CultivationShopCatalog)+len(AutoRestorePoolCatalog)+6)
	for i := range PotionCatalog {
		spec := &PotionCatalog[i]
		m[spec.TemplateID] = spec
	}
	for i := range CultivationShopCatalog {
		spec := &CultivationShopCatalog[i]
		m[spec.TemplateID] = spec
	}
	for i := range AutoRestorePoolCatalog {
		spec := &AutoRestorePoolCatalog[i]
		m[spec.TemplateID] = spec
	}
	m[LegacyCultivationPillID] = &CultivationShopCatalog[0]
	m[LegacyAuraStoneID] = &CultivationShopCatalog[1]
	m[LegacyAutoHPPoolItemID] = &AutoRestorePoolCatalog[0]
	m[LegacyAutoMPPoolItemID] = &AutoRestorePoolCatalog[1]
	m[LegacyPotionHPID] = &PotionSpec{
		TemplateID:  LegacyPotionHPID,
		Name:        "金创药",
		RestoreHP:   300,
		PriceSilver: 100,
		Description: "疗伤圣药，使用后恢复 300 点气血",
	}
	m[LegacyPotionMPID] = &PotionSpec{
		TemplateID:  LegacyPotionMPID,
		Name:        "回气丹",
		RestoreMP:   150,
		PriceSilver: 150,
		Description: "聚气凝神，使用后恢复 150 点法力",
	}
	return m
}()

// NormalizeConsumableTemplateID 将旧版消耗品编号转为当前客户端兼容编号
func NormalizeConsumableTemplateID(templateID int32) int32 {
	switch templateID {
	case LegacyCultivationPillID:
		return CultivationPillID
	case LegacyAuraStoneID:
		return AuraStoneID
	case LegacyAutoHPPoolItemID:
		return AutoHPPoolItemID
	case LegacyAutoMPPoolItemID:
		return AutoMPPoolItemID
	default:
		return templateID
	}
}

// GetPotionSpec 按模板编号查询药品配置，兼容新版 5261616 编号与旧版编号
func GetPotionSpec(templateID int32) (*PotionSpec, bool) {
	spec, ok := potionSpecMap[templateID]
	return spec, ok
}

// IsCurrencyConsumable 判断道具是否为使用后直接加修为或灵气的消耗品
func IsCurrencyConsumable(templateID int32) bool {
	spec, ok := GetPotionSpec(templateID)
	if !ok || spec == nil {
		return false
	}
	return spec.RestoreHP <= 0 && spec.RestoreMP <= 0 && (spec.GainCultivation > 0 || spec.GainAura > 0)
}

// IsAutoRestorePoolConsumable 判断道具是否为战后自动回血或回蓝储备消耗品
func IsAutoRestorePoolConsumable(templateID int32) bool {
	spec, ok := GetPotionSpec(templateID)
	if !ok || spec == nil {
		return false
	}
	return spec.AutoHPPool > 0 || spec.AutoMPPool > 0
}

// IsMedusaEggID 判断模板编号是否为小蛇怪宠物蛋
func IsMedusaEggID(templateID int32) bool {
	return templateID == MedusaEggID
}

// FormatMedusaEggDetailDescription 生成小蛇怪宠物蛋详情文本（OpCode 1032）
func FormatMedusaEggDetailDescription(count int32) string {
	lines := []string{
		MedusaEggName,
		"*9位置：*0随身",
	}
	if count > 0 {
		lines = append(lines, fmt.Sprintf("*9数量：*0%d", count))
	}
	lines = append(lines, "*9描述：*0蕴含神秘蛇灵气息的灵卵，使用后可获得宠物美杜莎")
	return strings.Join(lines, "_")
}

// FormatPotionDetailDescription 生成药品详情文本（OpCode 1032）
func FormatPotionDetailDescription(spec *PotionSpec, count int32) string {
	if spec == nil {
		return ""
	}
	lines := []string{
		spec.Name,
		"*9位置：*0随身",
	}
	if spec.IsRevive {
		lines = append(lines, fmt.Sprintf("*9功效：*2战斗中复活目标并恢复气血 +%d", spec.RestoreHP))
	} else if spec.RestoreHP > 0 {
		lines = append(lines, fmt.Sprintf("*9功效：*2恢复气血 +%d", spec.RestoreHP))
	}
	if spec.RestoreMP > 0 {
		lines = append(lines, fmt.Sprintf("*9功效：*3恢复法力 +%d", spec.RestoreMP))
	}
	if spec.GainCultivation > 0 {
		lines = append(lines, fmt.Sprintf("*9功效：*6增加修为 +%d", spec.GainCultivation))
	}
	if spec.GainAura > 0 {
		lines = append(lines, fmt.Sprintf("*9功效：*4增加灵气 +%d", spec.GainAura))
	}
	if spec.AutoHPPool > 0 {
		lines = append(lines, fmt.Sprintf("*9功效：*2战后自动回血储备 +%d", spec.AutoHPPool))
	}
	if spec.AutoMPPool > 0 {
		lines = append(lines, fmt.Sprintf("*9功效：*3战后自动回蓝储备 +%d", spec.AutoMPPool))
	}
	if count > 0 {
		lines = append(lines, fmt.Sprintf("*9数量：*0%d", count))
	}
	if spec.Description != "" {
		lines = append(lines, "*9描述：*0"+spec.Description)
	}
	return strings.Join(lines, "_")
}
