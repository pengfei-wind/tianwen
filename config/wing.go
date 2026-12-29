package config

import (
	"fmt"
	"strings"
)

// WingType 羽翼战斗流派类型
type WingType int8

const (
	WingTypeNone     WingType = 0 // 非羽翼装备
	WingTypePhysical WingType = 1 // 物理输出向（冥血翼）
	WingTypeMagical  WingType = 2 // 法术输出向（凰焰翼）
	WingTypeDefense  WingType = 3 // 气血双防回避向（寒灵翼）
)

const (
	WingMinLayer int8 = 1 // 境界内初始层数
	WingMaxLayer int8 = 5 // 境界内最高层数，满层可突破至下一境界
)

// WingComputedStats 按境界、层数与品质折算后的羽翼属性
type WingComputedStats struct {
	WingType               WingType
	RealmIndex             int // 境界序号（0~5 依次对应天星至冥皇境）
	RealmName              string
	Layer                  int8 // 当前境界层数（1~5）
	TotalLayer             int  // 累计总层数（1~30）
	PhysAtk                int32
	MagAtk                 int32
	MaxHP                  int32
	PhysEnhanceTenths      int32 // 攻击强化十分比（210 代表 +21.0%）
	MagEnhanceTenths       int32 // 法攻强化十分比（210 代表 +21.0%）
	PhysDefEnhanceTenths   int32 // 防御强化十分比（60 代表 +6.0%）
	MagDefEnhanceTenths    int32 // 法防强化十分比（60 代表 +6.0%）
	PhysCritPermille       int32 // 必杀攻击千分比（260 代表 26.0%）
	PhysCritResistPermille int32 // 必杀回避千分比（260 代表 26.0%）
	MagCritPermille        int32 // 法术暴击千分比（260 代表 26.0%）
	MagCritResistPermille  int32 // 法暴回避千分比（260 代表 26.0%）
	AllCritResistPermille  int32 // 暴击回避千分比（同时降低物理与法术暴击）
}

// IsWingTemplate 判断模板是否属于羽翼槽位（槽位 17 或羽毛/羽翼部位）
func IsWingTemplate(tpl *EquipmentTemplate) bool {
	if tpl == nil {
		return false
	}
	if tpl.Slot == 17 {
		return true
	}
	part := strings.TrimSpace(tpl.PartName)
	return part == "羽毛" || part == "羽翼"
}

// ResolveWingType 根据模板编号尾号与名称识别羽翼流派
func ResolveWingType(templateID int32, name string) WingType {
	if templateID >= 1900000000 && templateID <= 1999999999 {
		suffix := templateID % 100
		switch suffix {
		case 0:
			return WingTypePhysical
		case 1:
			return WingTypeMagical
		case 2, 4:
			return WingTypeDefense
		}
	}
	switch {
	case strings.Contains(name, "冥血"), strings.Contains(name, "曜崩"):
		return WingTypePhysical
	case strings.Contains(name, "凰焰"), strings.Contains(name, "罗象"):
		return WingTypeMagical
	case strings.Contains(name, "寒灵"), strings.Contains(name, "寒冰"), strings.Contains(name, "影彩"):
		return WingTypeDefense
	default:
		return WingTypeNone
	}
}

// NormalizeWingLayer 将羽翼层数限制在 1..5 区间
func NormalizeWingLayer(layer int8) int8 {
	if layer < WingMinLayer {
		return WingMinLayer
	}
	if layer > WingMaxLayer {
		return WingMaxLayer
	}
	return layer
}

// WingRealmInfo 根据穿戴等级返回境界序号（0~5）与境界名
func WingRealmInfo(requiredLevel int16) (int, string) {
	switch {
	case requiredLevel < 59:
		return 0, "天星境"
	case requiredLevel < 79:
		return 1, "映月境"
	case requiredLevel < 100:
		return 2, "炽阳境"
	case requiredLevel < 110:
		return 3, "浩宇境"
	case requiredLevel < 120:
		return 4, "冥王境"
	default:
		return 5, "冥皇境"
	}
}

// WingRealmLayerText 返回如“天星境第一层”格式的境界层数文本
func WingRealmLayerText(requiredLevel int16, layer int8) string {
	_, realmName := WingRealmInfo(requiredLevel)
	normLayer := NormalizeWingLayer(layer)
	layerNames := [...]string{"第一层", "第二层", "第三层", "第四层", "第五层"}
	return fmt.Sprintf("%s%s", realmName, layerNames[int(normLayer)-1])
}

// WingTotalLayer 计算累计总层数（1~30）
func WingTotalLayer(requiredLevel int16, layer int8) int {
	realmIdx, _ := WingRealmInfo(requiredLevel)
	normLayer := int(NormalizeWingLayer(layer))
	return realmIdx*int(WingMaxLayer) + normLayer
}

// WingQualityTierName 返回羽翼五阶品质对应的原版名称（荧彩/辉金/耀烨/炽焰/煌仙）
func WingQualityTierName(tier int8) string {
	switch tier {
	case QualityGood:
		return "辉金"
	case QualityFine:
		return "耀烨"
	case QualityExquisite:
		return "炽焰"
	case QualityImmortal:
		return "煌仙"
	default:
		return "荧彩"
	}
}

// WingQualityPrefix 返回羽翼五阶品质对应的名称前缀与中点
func WingQualityPrefix(tier int8) string {
	switch tier {
	case QualityGood:
		return "辉·"
	case QualityFine:
		return "耀·"
	case QualityExquisite:
		return "炽·"
	case QualityImmortal:
		return "煌·"
	default:
		return "荧·"
	}
}

// StripWingQualityPrefix 去除羽翼名称开头可能存在的五阶品质前缀与中点
func StripWingQualityPrefix(name string) string {
	for _, prefix := range []string{"荧·", "辉·", "耀·", "炽·", "煌·"} {
		if strings.HasPrefix(name, prefix) {
			return strings.TrimPrefix(name, prefix)
		}
	}
	return name
}

// FormatWingDisplayName 按品质阶位为羽翼基础名拼接对应单字前缀与中点
func FormatWingDisplayName(baseName string, qualityTier int8) string {
	if baseName == "" {
		return ""
	}
	return WingQualityPrefix(qualityTier) + StripWingQualityPrefix(baseName)
}

// WingQualityBonusTenths 返回不同品质附带的羽翼强化十分比加成
func WingQualityBonusTenths(qualityTier int8) int32 {
	switch qualityTier {
	case QualityCommon:
		return 0
	case QualityGood:
		return 10
	case QualityFine:
		return 30
	case QualityExquisite:
		return 60
	case QualityImmortal:
		return 100
	default:
		if qualityTier < QualityCommon {
			return 0
		}
		return 100
	}
}

// WingLayerUpgradeCost 计算当前境界升下一层所需的银两
func WingLayerUpgradeCost(requiredLevel int16, currentLayer int8) int64 {
	realmIdx, _ := WingRealmInfo(requiredLevel)
	layer := int64(NormalizeWingLayer(currentLayer))
	realmBase := [...]int64{2500, 6000, 12000, 22000, 35000, 50000}
	if realmIdx < 0 {
		realmIdx = 0
	} else if realmIdx >= len(realmBase) {
		realmIdx = len(realmBase) - 1
	}
	return realmBase[realmIdx] + (layer-1)*500
}

// ComputeWingStatsByMeta 按流派、需求等级、品质与层数计算羽翼属性
func ComputeWingStatsByMeta(wType WingType, requiredLevel int16, qualityTier int8, layer int8) WingComputedStats {
	if wType == WingTypeNone {
		return WingComputedStats{}
	}
	realmIdx, realmName := WingRealmInfo(requiredLevel)
	normLayer := NormalizeWingLayer(layer)
	totalLayer := realmIdx*int(WingMaxLayer) + int(normLayer)

	enhanceTenths := int32(totalLayer)*10 + WingQualityBonusTenths(qualityTier)
	critPermille := enhanceTenths + 50

	out := WingComputedStats{
		WingType:   wType,
		RealmIndex: realmIdx,
		RealmName:  realmName,
		Layer:      normLayer,
		TotalLayer: totalLayer,
	}

	switch wType {
	case WingTypePhysical:
		out.PhysAtk = 50 + (enhanceTenths*3)/2
		out.PhysEnhanceTenths = enhanceTenths
		out.PhysCritPermille = critPermille
		out.PhysCritResistPermille = critPermille
	case WingTypeMagical:
		out.MagAtk = 50 + (enhanceTenths*3)/2
		out.MagEnhanceTenths = enhanceTenths
		out.MagCritPermille = critPermille
		out.MagCritResistPermille = critPermille
	case WingTypeDefense:
		out.MaxHP = 200 + enhanceTenths*6
		out.PhysDefEnhanceTenths = enhanceTenths
		out.MagDefEnhanceTenths = enhanceTenths
		out.AllCritResistPermille = critPermille
	}

	return out
}

// ComputeWingStats 计算当前羽翼模板在指定品质与层数下的属性
func (t *EquipmentTemplate) ComputeWingStats(qualityTier int8, wingLayer int8) WingComputedStats {
	if !IsWingTemplate(t) {
		return WingComputedStats{}
	}
	wType := ResolveWingType(t.TemplateID, t.Name)
	if wType == WingTypeNone {
		return WingComputedStats{}
	}
	if qualityTier < QualityCommon {
		qualityTier = ParseQualityTier(t.Quality)
	}
	return ComputeWingStatsByMeta(wType, t.RequiredLevel, qualityTier, wingLayer)
}
