package config

import (
	"fmt"
	"strings"
)

// 龙角开孔材料模板编号，位于客户端无使用菜单区间（-1934967296 至 -1924967297），不参与材料合成，图标对应 5211616.png 第 9 帧
const (
	DragonHornTier1ID int32 = -1934155187 // 无符号 2360812109，一等龙角
	DragonHornTier2ID int32 = -1934145187 // 无符号 2360822109，二等龙角
	DragonHornTier3ID int32 = -1934135187 // 无符号 2360832109，三等龙角
	DragonHornTier4ID int32 = -1934125187 // 无符号 2360842109，四等龙角
	DragonHornTier5ID int32 = -1934115187 // 无符号 2360852109，五等龙角
	DragonHornTier6ID int32 = -1934105187 // 无符号 2360862109，六等龙角

	// 兼容旧存档与旧目录的龙角模板编号
	legacyDragonHornTier1ID int32 = -1994155187 // 无符号 2300812109
	legacyDragonHornTier2ID int32 = -1994145187 // 无符号 2300822109
	legacyDragonHornTier3ID int32 = -1994135187 // 无符号 2300832109
	legacyDragonHornTier4ID int32 = -1994125187 // 无符号 2300842109
	legacyDragonHornTier5ID int32 = -1994115187 // 无符号 2300852109
	legacyDragonHornTier6ID int32 = -1994105187 // 无符号 2300862109

	DragonHornPriceStepCrystal int32 = 20 // 仙晶商店龙角每档递增售价
)

// DragonHornSpec 装备开孔龙角模板配置
type DragonHornSpec struct {
	// TemplateID 龙角物品模板编号
	TemplateID int32
	// Tier 对应的装备凹槽序号，取值范围为 1 至 6
	Tier int8
	// Name 龙角展示名称
	Name string
	// PriceCrystal 仙晶商店单件售价
	PriceCrystal int32
	// Description 物品基础用途描述
	Description string
}

var dragonHornSpecs = []*DragonHornSpec{
	{
		TemplateID:   DragonHornTier1ID,
		Tier:         1,
		Name:         "一等龙角",
		PriceCrystal: DragonHornPriceStepCrystal * 1,
		Description:  "可用于为装备开启第 1 个凹槽。",
	},
	{
		TemplateID:   DragonHornTier2ID,
		Tier:         2,
		Name:         "二等龙角",
		PriceCrystal: DragonHornPriceStepCrystal * 2,
		Description:  "可用于为装备开启第 2 个凹槽。",
	},
	{
		TemplateID:   DragonHornTier3ID,
		Tier:         3,
		Name:         "三等龙角",
		PriceCrystal: DragonHornPriceStepCrystal * 3,
		Description:  "可用于为装备开启第 3 个凹槽。",
	},
	{
		TemplateID:   DragonHornTier4ID,
		Tier:         4,
		Name:         "四等龙角",
		PriceCrystal: DragonHornPriceStepCrystal * 4,
		Description:  "可用于为装备开启第 4 个凹槽。",
	},
	{
		TemplateID:   DragonHornTier5ID,
		Tier:         5,
		Name:         "五等龙角",
		PriceCrystal: DragonHornPriceStepCrystal * 5,
		Description:  "可用于为装备开启第 5 个凹槽。",
	},
	{
		TemplateID:   DragonHornTier6ID,
		Tier:         6,
		Name:         "六等龙角",
		PriceCrystal: DragonHornPriceStepCrystal * 6,
		Description:  "可用于为装备开启第 6 个凹槽。",
	},
}

var (
	dragonHornByIDMap   map[int32]*DragonHornSpec
	dragonHornByTierMap map[int8]*DragonHornSpec
	legacyDragonHornMap = map[int32]int32{
		legacyDragonHornTier1ID: DragonHornTier1ID,
		legacyDragonHornTier2ID: DragonHornTier2ID,
		legacyDragonHornTier3ID: DragonHornTier3ID,
		legacyDragonHornTier4ID: DragonHornTier4ID,
		legacyDragonHornTier5ID: DragonHornTier5ID,
		legacyDragonHornTier6ID: DragonHornTier6ID,
	}
)

func init() {
	dragonHornByIDMap = make(map[int32]*DragonHornSpec, len(dragonHornSpecs))
	dragonHornByTierMap = make(map[int8]*DragonHornSpec, len(dragonHornSpecs))
	for _, spec := range dragonHornSpecs {
		dragonHornByIDMap[spec.TemplateID] = spec
		dragonHornByTierMap[spec.Tier] = spec
	}
}

// NormalizeDragonHornID 将旧号段龙角模板编号迁移至无使用菜单的新号段
func NormalizeDragonHornID(templateID int32) int32 {
	if mapped, ok := legacyDragonHornMap[templateID]; ok {
		return mapped
	}
	return templateID
}

// GetDragonHornSpec 按模板编号查询龙角配置（兼容旧号段）
func GetDragonHornSpec(templateID int32) (*DragonHornSpec, bool) {
	spec, ok := dragonHornByIDMap[NormalizeDragonHornID(templateID)]
	return spec, ok
}

// GetDragonHornSpecByTier 按凹槽序号（1 至 6）查询对应龙角配置
func GetDragonHornSpecByTier(tier int8) (*DragonHornSpec, bool) {
	spec, ok := dragonHornByTierMap[tier]
	return spec, ok
}

// IsDragonHornID 判断模板编号是否属于一至六等龙角（兼容旧号段）
func IsDragonHornID(templateID int32) bool {
	_, ok := dragonHornByIDMap[NormalizeDragonHornID(templateID)]
	return ok
}

// AllDragonHornSpecs 返回按一至六等排序的龙角模板副本
func AllDragonHornSpecs() []*DragonHornSpec {
	out := make([]*DragonHornSpec, len(dragonHornSpecs))
	copy(out, dragonHornSpecs)
	return out
}

// FormatDragonHornDetailDescription 生成龙角在商店或背包中的详情文本（OpCode 1032）
func FormatDragonHornDetailDescription(spec *DragonHornSpec, count int32) string {
	if spec == nil {
		return ""
	}
	lines := []string{
		spec.Name,
		"*9位置：*0随身",
	}
	if count > 0 {
		lines = append(lines, fmt.Sprintf("*9数量：*0%d", count))
	}
	lines = append(lines, "*9描述：*0"+spec.Description)
	return strings.Join(lines, "_")
}
