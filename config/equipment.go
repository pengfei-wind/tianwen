package config

import (
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 装备品质阶位（1~5 依次对应凡品至仙品）
const (
	QualityCommon    int8 = 1
	QualityGood      int8 = 2
	QualityFine      int8 = 3
	QualityExquisite int8 = 4
	QualityImmortal  int8 = 5

	DefaultQualityPctPerStep  = 7.0
	DefaultUpgradePctPerLevel = 13.0

	// 鉴定资质档位名称
	QualTierFine      = "精良"
	QualTierGood      = "优质"
	QualTierExcellent = "卓越"
	QualTierPerfect   = "完美"

	// 物理与法术职业组编码，用于区分四物理派与四法术派共享装备
	SectGroupPhysical int8 = 101
	SectGroupMagic    int8 = 102
)

// QualificationEntry 装备鉴定后单条属性的资质档位与百分比加成
type QualificationEntry struct {
	StatKey  string `json:"stat_key"`  // 属性键（phys_atk, mag_atk, phys_def, mag_def, max_hp, max_mp, speed, hit, dodge, crit）
	StatName string `json:"stat_name"` // 面板展示名
	TierName string `json:"tier_name"` // 资质档位（精良、优质、卓越、完美）
	Percent  int16  `json:"percent"`   // 百分比数值，如 18 表示 +18%
}

// EquipmentBonusPoints 装备附加五维属性点（力量、防御、体力、智力、敏捷）
type EquipmentBonusPoints struct {
	Strength  int16
	Defense   int16
	Vitality  int16
	Intellect int16
	Agility   int16
}

// HasAny 返回是否包含任意非零附加五维属性点
func (b EquipmentBonusPoints) HasAny() bool {
	return b.Strength != 0 || b.Defense != 0 || b.Vitality != 0 || b.Intellect != 0 || b.Agility != 0
}

// FormatDetailLines 将附加五维属性格式化为详情文本行（如“力量+5”）
func (b EquipmentBonusPoints) FormatDetailLines() []string {
	entries := []struct {
		name string
		val  int16
	}{
		{name: "力量", val: b.Strength},
		{name: "防御", val: b.Defense},
		{name: "体力", val: b.Vitality},
		{name: "智力", val: b.Intellect},
		{name: "敏捷", val: b.Agility},
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.val == 0 {
			continue
		}
		if e.val > 0 {
			out = append(out, fmt.Sprintf("%s+%d", e.name, e.val))
		} else {
			out = append(out, fmt.Sprintf("%s%d", e.name, e.val))
		}
	}
	return out
}

// EquipmentComputedStats 按品质与强化折算后的装备战斗属性
type EquipmentComputedStats struct {
	PhysAtk                int32
	MagAtk                 int32
	PhysDef                int32
	MagDef                 int32
	MaxHP                  int32
	MaxMP                  int32
	Speed                  int32
	Hit                    int32
	Dodge                  int32
	Crit                   int32
	PhysEnhanceTenths      int32
	MagEnhanceTenths       int32
	PhysDefEnhanceTenths   int32
	MagDefEnhanceTenths    int32
	PhysCritPermille       int32
	PhysCritResistPermille int32
	MagCritPermille        int32
	MagCritResistPermille  int32
	AllCritResistPermille  int32
}

// EquipmentTemplate 装备基础配置与成长参数
type EquipmentTemplate struct {
	TemplateID         int32
	Name               string
	PartName           string
	Slot               int8 // 客户端穿戴槽位
	RequiredLevel      int16
	RequiredSect       string // 门派限制，空或“通用”表示不限
	Quality            string // 默认品质（凡品、良品、上品、精品、仙品）
	MaxDurability      int16
	PhysAtk            int32  // 凡品基准物攻
	MagAtk             int32  // 凡品基准法攻
	PhysDef            int32  // 凡品基准物防
	MagDef             int32  // 凡品基准法防
	MaxHP              int32  // 凡品基准生命
	MaxMP              int32  // 凡品基准法力
	Speed              int32  // 凡品基准速度
	Hit                int32  // 凡品基准命中
	Dodge              int32  // 凡品基准闪避
	Crit               int32  // 凡品基准暴击
	SpecialEffects     string // 特效标签，逗号分隔
	SpecialSkills      string // 特技标签，逗号分隔
	PriceCrystal       int32
	PriceSilver        int64
	Description        string
	NextTemplateID     int32   // 升阶至下一等级段的模板编号
	QualityPctPerStep  float64 // 每升一阶品质增加的百分比
	QualityFlatAtkDef  int32   // 每升一阶品质增加的固定攻防
	QualityFlatHPMP    int32   // 每升一阶品质增加的固定血蓝
	QualityFlatSub     int32   // 每升一阶品质增加的固定副属性
	UpgradePctPerLevel float64 // 每次强化（+1）增加的百分比
	UpgradeFlatAtkDef  int32   // 每次强化增加的固定攻防
	UpgradeFlatHPMP    int32   // 每次强化增加的固定血蓝
	UpgradeFlatSub     int32   // 每次强化增加的固定副属性
}

var (
	equipMu               sync.RWMutex
	equipmentTemplates    = make(map[int32]*EquipmentTemplate)
	equipmentTemplateList []*EquipmentTemplate
	lastLoadedEquipCSV    string
	lastLoadedEquipMod    time.Time
	lastLoadedEquipCount  int
)

// ParseQualityTier 将品质中文名称或数字文本解析为标准品质阶位（1 至 5）
func ParseQualityTier(quality string) int8 {
	q := strings.TrimSpace(quality)
	switch q {
	case "凡品", "1":
		return QualityCommon
	case "良品", "2":
		return QualityGood
	case "上品", "3":
		return QualityFine
	case "精品", "极品", "4":
		return QualityExquisite
	case "仙品", "神品", "5":
		return QualityImmortal
	default:
		return QualityCommon
	}
}

// QualityTierName 返回品质阶位中文名称
func QualityTierName(tier int8) string {
	switch tier {
	case QualityGood:
		return "良品"
	case QualityFine:
		return "上品"
	case QualityExquisite:
		return "精品"
	case QualityImmortal:
		return "仙品"
	default:
		return "凡品"
	}
}

// QualityColorTag 返回客户端富文本中与品质匹配的配色控制符
func QualityColorTag(tier int8) string {
	switch tier {
	case QualityGood:
		return "*3"
	case QualityFine:
		return "*4"
	case QualityExquisite:
		return "*7"
	case QualityImmortal:
		return "*5"
	default:
		return "*0"
	}
}

func intNWithRand(r *rand.Rand, n int) int {
	if r != nil {
		return r.IntN(n)
	}
	return rand.IntN(n)
}

// RollQualificationTierWithRand 按品质抽取单次鉴定的统一资质档位（r 为 nil 时使用全局随机源）
func RollQualificationTierWithRand(qualityTier int8, r *rand.Rand) string {
	roll := intNWithRand(r, 100)
	if qualityTier >= QualityImmortal {
		if roll < 30 {
			return QualTierPerfect
		}
		if roll < 80 {
			return QualTierExcellent
		}
		return QualTierGood
	}
	if qualityTier == QualityExquisite {
		if roll < 5 {
			return QualTierExcellent
		}
		if roll < 75 {
			return QualTierGood
		}
		return QualTierFine
	}
	if roll < 50 {
		return QualTierGood
	}
	return QualTierFine
}

// RollQualificationTier 根据装备品质抽取单次鉴定的资质档位（同件装备共用该档位）
func RollQualificationTier(qualityTier int8) string {
	return RollQualificationTierWithRand(qualityTier, nil)
}

// RollQualificationPercentForTierWithRand 在指定资质档位区间内抽取加成百分比（r 为 nil 时使用全局随机源）
func RollQualificationPercentForTierWithRand(tierName string, r *rand.Rand) int16 {
	switch tierName {
	case QualTierPerfect:
		return int16(17 + intNWithRand(r, 4))
	case QualTierExcellent:
		return int16(13 + intNWithRand(r, 4))
	case QualTierGood:
		return int16(9 + intNWithRand(r, 4))
	default:
		return int16(5 + intNWithRand(r, 4))
	}
}

// RollQualificationPercentForTier 在指定资质档位区间内抽取加成百分比
func RollQualificationPercentForTier(tierName string) int16 {
	return RollQualificationPercentForTierWithRand(tierName, nil)
}

// QualTierRange 资质档位百分比区间定义
type QualTierRange struct {
	Name string
	Min  int16
	Max  int16
}

// QualificationTierRanges 返回精良至完美四档资质的百分比区间定义
func QualificationTierRanges() []QualTierRange {
	return []QualTierRange{
		{Name: QualTierFine, Min: 5, Max: 8},
		{Name: QualTierGood, Min: 9, Max: 12},
		{Name: QualTierExcellent, Min: 13, Max: 16},
		{Name: QualTierPerfect, Min: 17, Max: 20},
	}
}

// LookupQualificationTierRange 按档位名称查询对应的百分比区间
func LookupQualificationTierRange(tierName string) (QualTierRange, bool) {
	target := strings.TrimSpace(tierName)
	for _, r := range QualificationTierRanges() {
		if r.Name == target {
			return r, true
		}
	}
	return QualTierRange{}, false
}

func isValidQualificationPercentForTier(tierName string, pct int16) bool {
	r, ok := LookupQualificationTierRange(tierName)
	return ok && pct >= r.Min && pct <= r.Max
}

// RollSingleQualification 根据品质抽取单条属性的资质档位与百分比
func RollSingleQualification(qualityTier int8) (string, int16) {
	tierName := RollQualificationTier(qualityTier)
	return tierName, RollQualificationPercentForTier(tierName)
}

// QualStatOption 可参与资质鉴定的属性键与展示名
type QualStatOption struct {
	Key  string
	Name string
}

type qualStatDescriptor struct {
	key  string
	name string
	val  int32
}

// CollectEquipmentQualStats 返回指定装备计算属性中所有大于零的可鉴定属性列表
func CollectEquipmentQualStats(stats EquipmentComputedStats) []QualStatOption {
	descs := collectQualBaseStats(stats)
	out := make([]QualStatOption, 0, len(descs))
	for _, d := range descs {
		out = append(out, QualStatOption{Key: d.key, Name: d.name})
	}
	return out
}

// NormalizeItemTemplateID 依次归一化灵石、消耗品、旧版打造材料与霓裳灵晶模板编号
func NormalizeItemTemplateID(id int32) int32 {
	return NormalizeDragonHornID(NormalizeCostumeReforgeCrystalID(NormalizeMaterialTemplateID(NormalizeConsumableTemplateID(NormalizeGemTemplateID(id)))))
}

func collectQualBaseStats(stats EquipmentComputedStats) []qualStatDescriptor {
	candidates := []qualStatDescriptor{
		{key: "phys_atk", name: "攻击", val: stats.PhysAtk},
		{key: "mag_atk", name: "法攻", val: stats.MagAtk},
		{key: "phys_def", name: "物防", val: stats.PhysDef},
		{key: "mag_def", name: "法防", val: stats.MagDef},
		{key: "max_hp", name: "气血", val: stats.MaxHP},
		{key: "max_mp", name: "法力", val: stats.MaxMP},
		{key: "speed", name: "速度", val: stats.Speed},
		{key: "hit", name: "命中", val: stats.Hit},
		{key: "dodge", name: "闪避", val: stats.Dodge},
		{key: "crit", name: "暴击", val: stats.Crit},
	}
	out := make([]qualStatDescriptor, 0, len(candidates))
	for _, c := range candidates {
		if c.val > 0 {
			out = append(out, c)
		}
	}
	return out
}

// CanAppraise 判断装备是否支持资质鉴定（羽翼类不参与）
func (t *EquipmentTemplate) CanAppraise() bool {
	if t == nil {
		return false
	}
	if t.Slot == 17 {
		return false
	}
	part := strings.TrimSpace(t.PartName)
	return part != "羽毛" && part != "羽翼"
}

// CanAppend 判断装备是否支持属性追加（羽翼类不参与）
func (t *EquipmentTemplate) CanAppend() bool {
	if t == nil {
		return false
	}
	if t.Slot == 17 {
		return false
	}
	part := strings.TrimSpace(t.PartName)
	return part != "羽毛" && part != "羽翼"
}

// CanWingAppend 判断装备是否为可进行羽翼追加的羽翼
func (t *EquipmentTemplate) CanWingAppend() bool {
	return t != nil && IsWingTemplate(t)
}

// AvailableAppendStats 返回装备在指定品质下可供追加的非零属性列表
func (t *EquipmentTemplate) AvailableAppendStats(qualityTier int8) []EquipAppendStatDef {
	if !t.CanAppend() {
		return nil
	}
	return AvailableAppendStatsFromComputed(t.ComputeStats(qualityTier, 0))
}

// RollQualifications 为装备的所有非零基础属性抽取同一档位的鉴定资质
func (t *EquipmentTemplate) RollQualifications(qualityTier int8) []QualificationEntry {
	return t.RollQualificationsWithRand(qualityTier, nil)
}

// RollQualificationsWithRand 按指定随机源为装备非零基础属性抽取同一档位的鉴定资质
func (t *EquipmentTemplate) RollQualificationsWithRand(qualityTier int8, r *rand.Rand) []QualificationEntry {
	if !t.CanAppraise() {
		return nil
	}
	descriptors := collectQualBaseStats(t.ComputeStats(qualityTier, 0))
	if len(descriptors) == 0 {
		return nil
	}
	sharedTier := RollQualificationTierWithRand(qualityTier, r)
	result := make([]QualificationEntry, 0, len(descriptors))
	for _, desc := range descriptors {
		result = append(result, QualificationEntry{
			StatKey:  desc.key,
			StatName: desc.name,
			TierName: sharedTier,
			Percent:  RollQualificationPercentForTierWithRand(sharedTier, r),
		})
	}
	return result
}

// RollPerfectQualificationsWithRand 为装备的所有非零基础属性生成完美档位资质（17%~20%）
func (t *EquipmentTemplate) RollPerfectQualificationsWithRand(qualityTier int8, r *rand.Rand) []QualificationEntry {
	if !t.CanAppraise() {
		return nil
	}
	descriptors := collectQualBaseStats(t.ComputeStats(qualityTier, 0))
	if len(descriptors) == 0 {
		return nil
	}
	result := make([]QualificationEntry, 0, len(descriptors))
	for _, desc := range descriptors {
		result = append(result, QualificationEntry{
			StatKey:  desc.key,
			StatName: desc.name,
			TierName: QualTierPerfect,
			Percent:  RollQualificationPercentForTierWithRand(QualTierPerfect, r),
		})
	}
	return result
}

// AdaptQualifications 装备升阶后保持已有属性在同一资质档位，并为新增属性补全资质
func (t *EquipmentTemplate) AdaptQualifications(qualityTier int8, existing []QualificationEntry) []QualificationEntry {
	if !t.CanAppraise() {
		return nil
	}
	descriptors := collectQualBaseStats(t.ComputeStats(qualityTier, 0))
	if len(descriptors) == 0 {
		return nil
	}

	sharedTier := ""
	existingByKey := make(map[string]QualificationEntry, len(existing))
	for _, entry := range existing {
		if sharedTier == "" && isValidQualificationPercentForTier(entry.TierName, entry.Percent) {
			sharedTier = entry.TierName
		}
		if entry.StatKey != "" && entry.Percent > 0 {
			existingByKey[entry.StatKey] = entry
		}
	}
	if sharedTier == "" {
		sharedTier = RollQualificationTier(qualityTier)
	}

	result := make([]QualificationEntry, 0, len(descriptors))
	for _, desc := range descriptors {
		if prev, ok := existingByKey[desc.key]; ok {
			prev.StatName = desc.name
			prev.TierName = sharedTier
			if !isValidQualificationPercentForTier(sharedTier, prev.Percent) {
				prev.Percent = RollQualificationPercentForTier(sharedTier)
			}
			result = append(result, prev)
			continue
		}
		result = append(result, QualificationEntry{
			StatKey:  desc.key,
			StatName: desc.name,
			TierName: sharedTier,
			Percent:  RollQualificationPercentForTier(sharedTier),
		})
	}
	return result
}

// FindWeaponTemplateForSect 根据当前武器模板查找目标门派同需求等级的对应武器模板
// 若存在多把同级武器（如 1 级仙晶与银两武器），优先匹配仙晶/银两档位与默认品质
func FindWeaponTemplateForSect(tpl *EquipmentTemplate, targetSect int8) (*EquipmentTemplate, bool) {
	if tpl == nil || tpl.Slot != 13 || targetSect < 1 || targetSect > 8 {
		return nil, false
	}

	wantCrystal := tpl.PriceCrystal > 0
	wantQuality := ParseQualityTier(tpl.Quality)

	equipMu.RLock()
	defer equipMu.RUnlock()

	var best *EquipmentTemplate
	bestRank := -1
	for _, cand := range equipmentTemplateList {
		if cand == nil || cand.Slot != 13 {
			continue
		}
		if ParseSectCode(cand.RequiredSect) != targetSect {
			continue
		}
		if cand.RequiredLevel != tpl.RequiredLevel {
			continue
		}

		rank := 0
		if (cand.PriceCrystal > 0) == wantCrystal {
			rank += 2
		}
		if ParseQualityTier(cand.Quality) == wantQuality {
			rank += 1
		}
		if best == nil || rank > bestRank || (rank == bestRank && cand.TemplateID < best.TemplateID) {
			best = cand
			bestRank = rank
		}
	}
	if best == nil {
		return nil, false
	}
	return best, true
}

// AdaptQualificationsForSectSwitch 在门派转换更换武器模板时调整鉴定资质词条
// 跨物理与法术切换时将 phys_atk 与 mag_atk 互映射并保留原有档位与百分比，再按目标模板补全或裁剪词条
func AdaptQualificationsForSectSwitch(targetTpl *EquipmentTemplate, qualityTier int8, existing []QualificationEntry, crossAttackType bool) []QualificationEntry {
	if targetTpl == nil || !targetTpl.CanAppraise() {
		return nil
	}

	remapped := existing
	if crossAttackType && len(existing) > 0 {
		targetIsMagic := IsMagicSect(ParseSectCode(targetTpl.RequiredSect))
		remapped = make([]QualificationEntry, len(existing))
		for i, entry := range existing {
			cp := entry
			if targetIsMagic && cp.StatKey == "phys_atk" {
				cp.StatKey = "mag_atk"
				cp.StatName = "法攻"
			} else if !targetIsMagic && cp.StatKey == "mag_atk" {
				cp.StatKey = "phys_atk"
				cp.StatName = "攻击"
			}
			remapped[i] = cp
		}
	}
	return targetTpl.AdaptQualifications(qualityTier, remapped)
}

// IsPhysicalSect 判断门派或职业组编号是否属于物理职业（无双城、影舞门、碧云宫、蜀山派及物理职业组）
func IsPhysicalSect(sectCode int8) bool {
	return (sectCode >= 1 && sectCode <= 4) || sectCode == SectGroupPhysical
}

// IsMagicSect 判断门派或职业组编号是否属于法术职业（昆仑派、蓬莱派、星魂殿、天玄宗及法术职业组）
func IsMagicSect(sectCode int8) bool {
	return (sectCode >= 5 && sectCode <= 8) || sectCode == SectGroupMagic
}

// ParseSectCode 将门派名称解析为服务端内部门派编码（0 表示通用，1 至 8 为单门派，101/102 为物理/法术职业组）
func ParseSectCode(sect string) int8 {
	s := strings.TrimSpace(sect)
	if s == "" || s == "通用" || s == "不限" {
		return 0
	}

	physHits := 0
	for _, kw := range []string{"无双", "影舞", "碧云", "蜀山"} {
		if strings.Contains(s, kw) {
			physHits++
		}
	}
	magHits := 0
	for _, kw := range []string{"昆仑", "蓬莱", "星魂", "天玄"} {
		if strings.Contains(s, kw) {
			magHits++
		}
	}
	if strings.Contains(s, "物理") || (physHits >= 2 && magHits == 0) {
		return SectGroupPhysical
	}
	if strings.Contains(s, "法术") || strings.Contains(s, "法系") || (magHits >= 2 && physHits == 0) {
		return SectGroupMagic
	}

	switch {
	case strings.Contains(s, "无双"):
		return 1
	case strings.Contains(s, "影舞"):
		return 2
	case strings.Contains(s, "碧云"):
		return 3
	case strings.Contains(s, "蜀山"):
		return 4
	case strings.Contains(s, "昆仑"):
		return 5
	case strings.Contains(s, "蓬莱"):
		return 6
	case strings.Contains(s, "星魂"):
		return 7
	case strings.Contains(s, "天玄"):
		return 8
	default:
		if v, err := strconv.Atoi(s); err == nil {
			if (v >= 0 && v <= 8) || v == int(SectGroupPhysical) || v == int(SectGroupMagic) {
				return int8(v)
			}
		}
		return 0
	}
}

// CanSectEquip 判断角色门派能否穿戴目标装备
func CanSectEquip(requiredSect int8, playerSect int8) bool {
	if requiredSect == 0 || playerSect == 0 {
		return true
	}
	if requiredSect == SectGroupPhysical {
		return IsPhysicalSect(playerSect)
	}
	if requiredSect == SectGroupMagic {
		return IsMagicSect(playerSect)
	}
	return requiredSect == playerSect
}

// SectShortName 根据门派编码（1..8）返回两字门派简称
func SectShortName(sectCode int8) string {
	switch sectCode {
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
		return ""
	}
}

// SectDisplayName 根据门派或职业组编码返回规范展示名称
func SectDisplayName(sectCode int8) string {
	switch sectCode {
	case 1:
		return "无双城"
	case 2:
		return "影舞门"
	case 3:
		return "碧云宫"
	case 4:
		return "蜀山派"
	case 5:
		return "昆仑派"
	case 6:
		return "蓬莱派"
	case 7:
		return "星魂殿"
	case 8:
		return "天玄宗"
	case SectGroupPhysical:
		return "物理门派（无双城/影舞门/碧云宫/蜀山派）"
	case SectGroupMagic:
		return "法术门派（昆仑派/蓬莱派/星魂殿/天玄宗）"
	default:
		return "通用"
	}
}

// RequiredSectDetailText 返回物品详情界面展示的门派限制文案，通用装备返回空字符串
func RequiredSectDetailText(requiredSect string) string {
	code := ParseSectCode(requiredSect)
	switch code {
	case 0:
		return ""
	case SectGroupPhysical:
		return "无双城 影舞门 碧云宫 蜀山派"
	case SectGroupMagic:
		return "昆仑派 蓬莱派 星魂殿 天玄宗"
	default:
		trimmed := strings.TrimSpace(requiredSect)
		if trimmed != "" && trimmed != "通用" && trimmed != "不限" {
			return trimmed
		}
		return SectDisplayName(code)
	}
}

// SectDetailColorTag 返回物品详情中门派限制文案的颜色控制符（本门派可穿戴为白色 *0，跨门派禁止穿戴为红色 *2）
func SectDetailColorTag(requiredSect int8, viewerSect int8) string {
	if requiredSect > 0 && viewerSect > 0 && !CanSectEquip(requiredSect, viewerSect) {
		return "*2"
	}
	return "*0"
}

// FormatSectDetailValueForViewer 按查看者门派将装备门派限制中的各个门派名分别着色，所属门派标白 (*0)，其余门派标红 (*2)
func FormatSectDetailValueForViewer(requiredSect string, viewerSect int8) string {
	sectText := RequiredSectDetailText(requiredSect)
	if sectText == "" {
		return ""
	}
	if viewerSect <= 0 {
		return "*0" + sectText
	}
	parts := strings.Fields(sectText)
	if len(parts) == 0 {
		return "*0" + sectText
	}
	var b strings.Builder
	curTag := ""
	for i, name := range parts {
		if i > 0 {
			b.WriteByte(' ')
		}
		partCode := ParseSectCode(name)
		tag := "*2"
		if partCode == 0 || partCode == viewerSect {
			tag = "*0"
		}
		if tag != curTag {
			b.WriteString(tag)
			curTag = tag
		}
		b.WriteString(name)
	}
	return b.String()
}

// ApplyViewerSectColor 按查看者门派将已格式化的物品详情中的门派颜色控制符切换为逐门派标白或标红
func ApplyViewerSectColor(desc string, requiredSect int8, viewerSect int8) string {
	if desc == "" || requiredSect <= 0 {
		return desc
	}
	const prefix = "*9门派："
	idx := strings.Index(desc, prefix)
	if idx == -1 {
		return desc
	}
	sectVal := FormatSectDetailValueForViewer(SectDisplayName(requiredSect), viewerSect)
	if sectVal == "" {
		return desc
	}
	end := len(desc)
	if nextSep := strings.IndexByte(desc[idx:], '_'); nextSep != -1 {
		end = idx + nextSep
	}
	return desc[:idx] + prefix + sectVal + desc[end:]
}

// ClientPrototypeID 将标准装备模板编号与当前品质合成为客户端识别的品质外观编号
// 天问客户端依据万位数字 5 至 9 绘制白、绿、蓝、紫、橙金边框
func ClientPrototypeID(templateID int32, qualityTier int8) int32 {
	if templateID < 10000000 {
		return templateID
	}
	if qualityTier < QualityCommon {
		qualityTier = QualityCommon
	}
	if qualityTier > QualityImmortal {
		qualityTier = QualityImmortal
	}
	curDigit := (templateID / 10000) % 10
	if curDigit < 5 || curDigit > 9 {
		return templateID
	}
	targetDigit := int32(4 + qualityTier)
	return templateID + (targetDigit-curDigit)*10000
}

// ComputeStats 根据指定品质阶位与强化等级计算装备的最终战斗属性（羽翼装备按境界、品质与层数计算）
func (t *EquipmentTemplate) ComputeStats(qualityTier int8, enhanceLevel int16) EquipmentComputedStats {
	if t == nil {
		return EquipmentComputedStats{}
	}

	baseTier := ParseQualityTier(t.Quality)
	if qualityTier < QualityCommon {
		qualityTier = baseTier
	}
	if qualityTier > QualityImmortal {
		qualityTier = QualityImmortal
	}

	if IsWingTemplate(t) {
		wingLayer := NormalizeWingLayer(int8(enhanceLevel))
		ws := t.ComputeWingStats(qualityTier, wingLayer)
		return EquipmentComputedStats{
			PhysAtk:                ws.PhysAtk,
			MagAtk:                 ws.MagAtk,
			MaxHP:                  ws.MaxHP,
			PhysEnhanceTenths:      ws.PhysEnhanceTenths,
			MagEnhanceTenths:       ws.MagEnhanceTenths,
			PhysDefEnhanceTenths:   ws.PhysDefEnhanceTenths,
			MagDefEnhanceTenths:    ws.MagDefEnhanceTenths,
			PhysCritPermille:       ws.PhysCritPermille,
			PhysCritResistPermille: ws.PhysCritResistPermille,
			MagCritPermille:        ws.MagCritPermille,
			MagCritResistPermille:  ws.MagCritResistPermille,
			AllCritResistPermille:  ws.AllCritResistPermille,
		}
	}

	if enhanceLevel < 0 {
		enhanceLevel = 0
	}

	qSteps := int(qualityTier) - int(baseTier)
	qRate := 1.0 + float64(qSteps)*(t.QualityPctPerStep/100.0)
	if qRate < 0.1 {
		qRate = 0.1
	}

	uRate := 1.0 + float64(enhanceLevel)*(t.UpgradePctPerLevel/100.0)
	if uRate < 0.1 {
		uRate = 0.1
	}

	calcAttr := func(base int32, qFlat int32, uFlat int32) int32 {
		if base <= 0 {
			return 0
		}
		qVal := int32(math.Round(float64(base)*qRate)) + int32(qSteps)*qFlat
		if qVal < 1 {
			qVal = 1
		}
		if enhanceLevel == 0 {
			return qVal
		}
		finalVal := int32(math.Round(float64(qVal)*uRate)) + int32(enhanceLevel)*uFlat
		if finalVal < 1 {
			finalVal = 1
		}
		return finalVal
	}

	return EquipmentComputedStats{
		PhysAtk: calcAttr(t.PhysAtk, t.QualityFlatAtkDef, t.UpgradeFlatAtkDef),
		MagAtk:  calcAttr(t.MagAtk, t.QualityFlatAtkDef, t.UpgradeFlatAtkDef),
		PhysDef: calcAttr(t.PhysDef, t.QualityFlatAtkDef, t.UpgradeFlatAtkDef),
		MagDef:  calcAttr(t.MagDef, t.QualityFlatAtkDef, t.UpgradeFlatAtkDef),
		MaxHP:   calcAttr(t.MaxHP, t.QualityFlatHPMP, t.UpgradeFlatHPMP),
		MaxMP:   calcAttr(t.MaxMP, t.QualityFlatHPMP, t.UpgradeFlatHPMP),
		Speed:   calcAttr(t.Speed, t.QualityFlatSub, t.UpgradeFlatSub),
		Hit:     calcAttr(t.Hit, t.QualityFlatSub, t.UpgradeFlatSub),
		Dodge:   calcAttr(t.Dodge, t.QualityFlatSub, t.UpgradeFlatSub),
		Crit:    calcAttr(t.Crit, t.QualityFlatSub, t.UpgradeFlatSub),
	}
}

// EquipmentDetailOptions 封装生成装备详情文本（OpCode 1032）时的全部可选展示参数
type EquipmentDetailOptions struct {
	QualityTier       int8
	EnhanceLevel      int16
	CurrentDurability int16
	IsIdentified      bool
	Qualifications    []QualificationEntry
	SocketCount       int8
	Sockets           []SocketEntry
	ViewerSect        int8
	WingLayer         int8
	BonusPoints       EquipmentBonusPoints
	CreatorName       string
	AppendStatKey     string
	AppendLevel       int8
	SpecialEffects    []string // 为 nil 时回退读取模板默认 SpecialEffects
}

// FormatDetailDescription 生成默认品质与指定强化的详情文本（OpCode 1032）
func (t *EquipmentTemplate) FormatDetailDescription(enhanceLevel int16, currentDurability int16) string {
	return t.FormatDetailDescriptionForItem(ParseQualityTier(t.Quality), enhanceLevel, currentDurability)
}

// FormatDetailDescriptionForItem 按品质与强化等级生成详情文本（OpCode 1032）
func (t *EquipmentTemplate) FormatDetailDescriptionForItem(qualityTier int8, enhanceLevel int16, currentDurability int16) string {
	return t.FormatDetailDescriptionWithOptions(EquipmentDetailOptions{
		QualityTier:       qualityTier,
		EnhanceLevel:      enhanceLevel,
		CurrentDurability: currentDurability,
		IsIdentified:      true,
		WingLayer:         WingMinLayer,
	})
}

// FormatDetailDescriptionFull 生成包含基础属性与资质词条的详情文本（OpCode 1032）
func (t *EquipmentTemplate) FormatDetailDescriptionFull(qualityTier int8, enhanceLevel int16, currentDurability int16, isIdentified bool, qualifications []QualificationEntry) string {
	return t.FormatDetailDescriptionWithOptions(EquipmentDetailOptions{
		QualityTier:       qualityTier,
		EnhanceLevel:      enhanceLevel,
		CurrentDurability: currentDurability,
		IsIdentified:      isIdentified,
		Qualifications:    qualifications,
		WingLayer:         WingMinLayer,
	})
}

// FormatDetailDescriptionWithSockets 生成包含基础属性、资质与凹槽宝石的详情文本（OpCode 1032）
func (t *EquipmentTemplate) FormatDetailDescriptionWithSockets(qualityTier int8, enhanceLevel int16, currentDurability int16, isIdentified bool, qualifications []QualificationEntry, socketCount int8, sockets []SocketEntry) string {
	return t.FormatDetailDescriptionWithOptions(EquipmentDetailOptions{
		QualityTier:       qualityTier,
		EnhanceLevel:      enhanceLevel,
		CurrentDurability: currentDurability,
		IsIdentified:      isIdentified,
		Qualifications:    qualifications,
		SocketCount:       socketCount,
		Sockets:           sockets,
		WingLayer:         WingMinLayer,
	})
}

// FormatDetailDescriptionForViewer 按查看者门派生成详情文本，匹配门派标白，其余标红
func (t *EquipmentTemplate) FormatDetailDescriptionForViewer(qualityTier int8, enhanceLevel int16, currentDurability int16, isIdentified bool, qualifications []QualificationEntry, socketCount int8, sockets []SocketEntry, viewerSect int8) string {
	return t.FormatDetailDescriptionWithOptions(EquipmentDetailOptions{
		QualityTier:       qualityTier,
		EnhanceLevel:      enhanceLevel,
		CurrentDurability: currentDurability,
		IsIdentified:      isIdentified,
		Qualifications:    qualifications,
		SocketCount:       socketCount,
		Sockets:           sockets,
		ViewerSect:        viewerSect,
		WingLayer:         WingMinLayer,
	})
}

// FormatDetailDescriptionForViewerWithWingLayer 按查看者门派与羽翼层数生成详情文本
func (t *EquipmentTemplate) FormatDetailDescriptionForViewerWithWingLayer(qualityTier int8, enhanceLevel int16, currentDurability int16, isIdentified bool, qualifications []QualificationEntry, socketCount int8, sockets []SocketEntry, viewerSect int8, wingLayer int8) string {
	return t.FormatDetailDescriptionWithOptions(EquipmentDetailOptions{
		QualityTier:       qualityTier,
		EnhanceLevel:      enhanceLevel,
		CurrentDurability: currentDurability,
		IsIdentified:      isIdentified,
		Qualifications:    qualifications,
		SocketCount:       socketCount,
		Sockets:           sockets,
		ViewerSect:        viewerSect,
		WingLayer:         wingLayer,
	})
}

// FormatDetailDescriptionComplete 按查看者门派、羽翼层数、附加五维属性与制造者生成完整详情文本
func (t *EquipmentTemplate) FormatDetailDescriptionComplete(qualityTier int8, enhanceLevel int16, currentDurability int16, isIdentified bool, qualifications []QualificationEntry, socketCount int8, sockets []SocketEntry, viewerSect int8, wingLayer int8, bonusPoints EquipmentBonusPoints, creatorName string) string {
	return t.FormatDetailDescriptionWithOptions(EquipmentDetailOptions{
		QualityTier:       qualityTier,
		EnhanceLevel:      enhanceLevel,
		CurrentDurability: currentDurability,
		IsIdentified:      isIdentified,
		Qualifications:    qualifications,
		SocketCount:       socketCount,
		Sockets:           sockets,
		ViewerSect:        viewerSect,
		WingLayer:         wingLayer,
		BonusPoints:       bonusPoints,
		CreatorName:       creatorName,
	})
}

// FormatDetailDescriptionWithAppend 在完整详情文本基础上包含装备追加属性行
func (t *EquipmentTemplate) FormatDetailDescriptionWithAppend(qualityTier int8, enhanceLevel int16, currentDurability int16, isIdentified bool, qualifications []QualificationEntry, socketCount int8, sockets []SocketEntry, viewerSect int8, wingLayer int8, bonusPoints EquipmentBonusPoints, creatorName string, appendStatKey string, appendLevel int8) string {
	return t.FormatDetailDescriptionWithOptions(EquipmentDetailOptions{
		QualityTier:       qualityTier,
		EnhanceLevel:      enhanceLevel,
		CurrentDurability: currentDurability,
		IsIdentified:      isIdentified,
		Qualifications:    qualifications,
		SocketCount:       socketCount,
		Sockets:           sockets,
		ViewerSect:        viewerSect,
		WingLayer:         wingLayer,
		BonusPoints:       bonusPoints,
		CreatorName:       creatorName,
		AppendStatKey:     appendStatKey,
		AppendLevel:       appendLevel,
	})
}

// FormatDetailDescriptionWithEffects 在完整详情文本基础上支持实例级装备特效展示
// specialEffects 为 nil 时回退读取模板配置的 SpecialEffects；非 nil 时以传入实例特效列表为准
func (t *EquipmentTemplate) FormatDetailDescriptionWithEffects(qualityTier int8, enhanceLevel int16, currentDurability int16, isIdentified bool, qualifications []QualificationEntry, socketCount int8, sockets []SocketEntry, viewerSect int8, wingLayer int8, bonusPoints EquipmentBonusPoints, creatorName string, appendStatKey string, appendLevel int8, specialEffects []string) string {
	return t.FormatDetailDescriptionWithOptions(EquipmentDetailOptions{
		QualityTier:       qualityTier,
		EnhanceLevel:      enhanceLevel,
		CurrentDurability: currentDurability,
		IsIdentified:      isIdentified,
		Qualifications:    qualifications,
		SocketCount:       socketCount,
		Sockets:           sockets,
		ViewerSect:        viewerSect,
		WingLayer:         wingLayer,
		BonusPoints:       bonusPoints,
		CreatorName:       creatorName,
		AppendStatKey:     appendStatKey,
		AppendLevel:       appendLevel,
		SpecialEffects:    specialEffects,
	})
}

// FormatDetailDescriptionWithOptions 使用选项结构生成完整装备详情文本（OpCode 1032）
func (t *EquipmentTemplate) FormatDetailDescriptionWithOptions(opts EquipmentDetailOptions) string {
	qualityTier := opts.QualityTier
	enhanceLevel := opts.EnhanceLevel
	currentDurability := opts.CurrentDurability
	isIdentified := opts.IsIdentified
	qualifications := opts.Qualifications
	socketCount := opts.SocketCount
	sockets := opts.Sockets
	viewerSect := opts.ViewerSect
	wingLayer := opts.WingLayer
	bonusPoints := opts.BonusPoints
	creatorName := opts.CreatorName
	appendStatKey := opts.AppendStatKey
	appendLevel := opts.AppendLevel
	specialEffects := opts.SpecialEffects
	if qualityTier < QualityCommon {
		qualityTier = ParseQualityTier(t.Quality)
	}
	if qualityTier > QualityImmortal {
		qualityTier = QualityImmortal
	}

	isWing := IsWingTemplate(t)
	lines := make([]string, 0, 24)
	colorTag := QualityColorTag(qualityTier)
	qualityName := QualityTierName(qualityTier)

	title := t.Name
	if isWing {
		qualityName = WingQualityTierName(qualityTier)
		title = FormatWingDisplayName(t.Name, qualityTier)
	} else if enhanceLevel > 0 {
		title = fmt.Sprintf("+%d %s", enhanceLevel, t.Name)
	}
	lines = append(lines, title)

	if isWing {
		lines = append(lines, "*9位置：*0羽翼")
		lines = append(lines, "*9境界：*0"+WingRealmLayerText(t.RequiredLevel, wingLayer))
	} else {
		lines = append(lines, "*9位置：*0"+t.PartName)
	}
	lines = append(lines, "*9品质："+colorTag+qualityName)
	lines = append(lines, fmt.Sprintf("*9等级：*0%d", t.RequiredLevel))

	if sectVal := FormatSectDetailValueForViewer(t.RequiredSect, viewerSect); sectVal != "" {
		lines = append(lines, "*9门派："+sectVal)
	}

	dur := currentDurability
	if dur <= 0 {
		dur = t.MaxDurability
	}
	if !isWing {
		lines = append(lines, fmt.Sprintf("*9耐久：*0%d/%d", dur, t.MaxDurability))
	} else if t.MaxDurability > 0 {
		lines = append(lines, fmt.Sprintf("*9耐久：*0%d/%d", dur, t.MaxDurability))
	}

	hasAttrHeader := false
	appendAttrText := func(expr string) {
		if expr == "" {
			return
		}
		if !hasAttrHeader {
			lines = append(lines, "*9属性：*3"+expr)
			hasAttrHeader = true
		} else {
			lines = append(lines, "　　　*3"+expr)
		}
	}
	appendAttribute := func(name string, val int32) {
		if val == 0 {
			return
		}
		sign := "+"
		if val < 0 {
			sign = ""
		}
		appendAttrText(fmt.Sprintf("%s %s%d", name, sign, val))
	}
	appendTenthsPercent := func(name string, tenths int32) {
		if tenths <= 0 {
			return
		}
		appendAttrText(fmt.Sprintf("%s +%.1f%%", name, float64(tenths)/10.0))
	}

	if isWing {
		ws := t.ComputeWingStats(qualityTier, wingLayer)
		switch ws.WingType {
		case WingTypePhysical:
			appendAttribute("攻击", ws.PhysAtk)
			appendTenthsPercent("攻击强化", ws.PhysEnhanceTenths)
			appendAttribute("必杀攻击", ws.PhysCritPermille)
			appendAttribute("必杀回避", ws.PhysCritResistPermille)
		case WingTypeMagical:
			appendAttribute("法攻", ws.MagAtk)
			appendTenthsPercent("法攻强化", ws.MagEnhanceTenths)
			appendAttribute("法术暴击", ws.MagCritPermille)
			appendAttribute("法暴回避", ws.MagCritResistPermille)
		case WingTypeDefense:
			appendAttribute("生命", ws.MaxHP)
			appendTenthsPercent("防御强化", ws.PhysDefEnhanceTenths)
			appendTenthsPercent("法防强化", ws.MagDefEnhanceTenths)
			appendAttribute("暴击回避", ws.AllCritResistPermille)
		}
	} else {
		stats := t.ComputeStats(qualityTier, enhanceLevel)
		appendAttribute("攻击", stats.PhysAtk)
		appendAttribute("法攻", stats.MagAtk)
		appendAttribute("物防", stats.PhysDef)
		appendAttribute("法防", stats.MagDef)
		appendAttribute("气血", stats.MaxHP)
		appendAttribute("法力", stats.MaxMP)
		appendAttribute("速度", stats.Speed)
		appendAttribute("命中", stats.Hit)
		appendAttribute("闪避", stats.Dodge)
		appendAttribute("暴击", stats.Crit)
	}

	if t.CanAppraise() {
		if !isIdentified {
			lines = append(lines, "*9资质：*0未鉴定")
		} else if len(qualifications) > 0 {
			for i, q := range qualifications {
				if i == 0 {
					lines = append(lines, fmt.Sprintf("*9资质：*6%s %s +%d%%", q.StatName, q.TierName, q.Percent))
				} else {
					lines = append(lines, fmt.Sprintf("　　　*6%s %s +%d%%", q.StatName, q.TierName, q.Percent))
				}
			}
		}
	}

	displaySocketCount := socketCount
	if isWing && displaySocketCount < MaxEquipmentSockets {
		displaySocketCount = MaxEquipmentSockets
	}
	lines = AppendSocketDetailLines(lines, displaySocketCount, sockets)

	appendLine := ""
	if isWing {
		appendLine = FormatWingAppendDetailLine(appendStatKey, appendLevel)
	} else {
		appendLine = FormatEquipAppendDetailLine(appendStatKey, appendLevel)
	}
	if appendLine != "" {
		lines = append(lines, appendLine)
	}

	effectNames := specialEffects
	if effectNames == nil && t.SpecialEffects != "" {
		effectNames = strings.Split(t.SpecialEffects, ",")
	}
	hasEffectHeader := false
	for _, eff := range effectNames {
		eff = strings.TrimSpace(eff)
		if eff == "" {
			continue
		}
		if !hasEffectHeader {
			lines = append(lines, "*9特效：*4"+eff)
			hasEffectHeader = true
		} else {
			lines = append(lines, "　　　*4"+eff)
		}
	}

	if !isWing && t.SpecialSkills != "" {
		skills := strings.Split(t.SpecialSkills, ",")
		for i, sk := range skills {
			sk = strings.TrimSpace(sk)
			if sk == "" {
				continue
			}
			if i == 0 {
				lines = append(lines, "*9特技：*4"+sk)
			} else {
				lines = append(lines, "　　　*4"+sk)
			}
		}
	}

	if bonusLines := bonusPoints.FormatDetailLines(); len(bonusLines) > 0 {
		for i, bl := range bonusLines {
			if i == 0 {
				lines = append(lines, "*9附加属性：*4"+bl)
			} else {
				lines = append(lines, "　　　　　*4"+bl)
			}
		}
	}

	if t.Description != "" {
		descText := t.Description
		if qualityTier != QualityCommon && strings.Contains(descText, "凡品") {
			descText = strings.ReplaceAll(descText, "凡品", qualityName)
		}
		if isWing && t.RequiredLevel < 59 && !strings.Contains(descText, "映月境") {
			descText += "_*0羽翼升级至映月境后外观会变化。"
		}
		lines = append(lines, "*9描述：*0"+descText)
	}

	if creator := strings.TrimSpace(creatorName); creator != "" {
		lines = append(lines, "*5由"+creator+"制造")
	}

	if t.PriceCrystal > 0 || qualityTier >= QualityImmortal {
		lines = append(lines, "*2可仙晶寄售")
	}

	return strings.Join(lines, "_")
}

// RegisterEquipmentTemplate 注册或覆盖单个装备配置模板
func RegisterEquipmentTemplate(tpl *EquipmentTemplate) {
	equipMu.Lock()
	defer equipMu.Unlock()
	registerEquipmentTemplateLocked(tpl)
}

func registerEquipmentTemplateLocked(tpl *EquipmentTemplate) {
	if tpl == nil || tpl.TemplateID <= 0 {
		return
	}
	if tpl.Quality == "" {
		tpl.Quality = "凡品"
	}

	if _, exists := equipmentTemplates[tpl.TemplateID]; !exists {
		equipmentTemplateList = append(equipmentTemplateList, tpl)
	} else {
		for i, item := range equipmentTemplateList {
			if item.TemplateID == tpl.TemplateID {
				equipmentTemplateList[i] = tpl
				break
			}
		}
	}
	equipmentTemplates[tpl.TemplateID] = tpl
}

// GetEquipmentTemplate 按模板编号查询装备配置，兼容客户端品质染色后的万位变体编号
func GetEquipmentTemplate(templateID int32) (*EquipmentTemplate, bool) {
	equipMu.RLock()
	defer equipMu.RUnlock()

	if tpl, ok := equipmentTemplates[templateID]; ok {
		return tpl, true
	}

	if templateID >= 10000000 {
		curDigit := (templateID / 10000) % 10
		if curDigit >= 5 && curDigit <= 9 {
			for _, targetDigit := range []int32{5, 9, 6, 7, 8} {
				altID := templateID + (targetDigit-curDigit)*10000
				if tpl, ok := equipmentTemplates[altID]; ok {
					return tpl, true
				}
			}
		}
	}
	return nil, false
}

// FindEquipmentTemplateByMeta 根据装备名称、槽位与需求等级检索最新装备模板，用于修复历史存档的过期模板编号
func FindEquipmentTemplateByMeta(name string, slot int8, reqLevel int16) (*EquipmentTemplate, bool) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil, false
	}

	equipMu.RLock()
	defer equipMu.RUnlock()

	var matched *EquipmentTemplate
	for _, tpl := range equipmentTemplates {
		if tpl == nil || tpl.Name != trimmed {
			continue
		}
		if slot > 0 && tpl.Slot != slot {
			continue
		}
		if reqLevel > 0 && tpl.RequiredLevel != reqLevel {
			continue
		}
		if matched == nil || tpl.TemplateID < matched.TemplateID {
			matched = tpl
		}
	}
	if matched != nil {
		return matched, true
	}
	return nil, false
}

// FindNextLevelTemplate 根据当前装备模板检索下一穿戴等级段的装备模板
func FindNextLevelTemplate(tpl *EquipmentTemplate, playerSectCode int8) (*EquipmentTemplate, bool) {
	if tpl == nil {
		return nil, false
	}
	if tpl.NextTemplateID > 0 {
		if nextTpl, ok := GetEquipmentTemplate(tpl.NextTemplateID); ok && nextTpl != nil {
			return nextTpl, true
		}
	}

	targetSect := ParseSectCode(tpl.RequiredSect)
	equipMu.RLock()
	defer equipMu.RUnlock()

	var best *EquipmentTemplate
	for _, cand := range equipmentTemplateList {
		if cand == nil || cand.Slot != tpl.Slot || cand.RequiredLevel <= tpl.RequiredLevel {
			continue
		}
		candSect := ParseSectCode(cand.RequiredSect)
		if targetSect != 0 {
			if candSect != targetSect {
				continue
			}
		} else if tpl.Slot == 13 && playerSectCode > 0 {
			if candSect != 0 && candSect != playerSectCode {
				continue
			}
		} else if candSect != 0 {
			continue
		}

		if best == nil || cand.RequiredLevel < best.RequiredLevel {
			best = cand
			continue
		}
		if cand.RequiredLevel == best.RequiredLevel && ParseQualityTier(cand.Quality) == QualityCommon && ParseQualityTier(best.Quality) != QualityCommon {
			best = cand
		}
	}
	if best != nil {
		return best, true
	}
	return nil, false
}

// FindPrevLevelTemplate 根据当前装备模板检索上一穿戴等级段（降级目标）的装备模板
func FindPrevLevelTemplate(tpl *EquipmentTemplate, playerSectCode int8) (*EquipmentTemplate, bool) {
	if tpl == nil {
		return nil, false
	}

	targetSect := ParseSectCode(tpl.RequiredSect)
	isWing := IsWingTemplate(tpl)
	wingType := WingTypeNone
	if isWing {
		wingType = ResolveWingType(tpl.TemplateID, tpl.Name)
	}

	matchesCandidate := func(cand *EquipmentTemplate) bool {
		if cand == nil || cand.Slot != tpl.Slot || cand.RequiredLevel >= tpl.RequiredLevel {
			return false
		}
		if isWing {
			if !IsWingTemplate(cand) || ResolveWingType(cand.TemplateID, cand.Name) != wingType {
				return false
			}
		}
		candSect := ParseSectCode(cand.RequiredSect)
		if targetSect != 0 {
			return candSect == targetSect
		}
		if tpl.Slot == 13 && playerSectCode > 0 {
			return candSect == 0 || candSect == playerSectCode
		}
		return candSect == 0
	}

	isPreferredCommon := func(cand *EquipmentTemplate) bool {
		return cand != nil && ParseQualityTier(cand.Quality) == QualityCommon && cand.PriceCrystal == 0
	}

	equipMu.RLock()
	defer equipMu.RUnlock()

	var linkedBest *EquipmentTemplate
	for _, cand := range equipmentTemplateList {
		if !matchesCandidate(cand) || cand.NextTemplateID != tpl.TemplateID {
			continue
		}
		if linkedBest == nil {
			linkedBest = cand
			continue
		}
		if cand.RequiredLevel > linkedBest.RequiredLevel {
			linkedBest = cand
			continue
		}
		if cand.RequiredLevel == linkedBest.RequiredLevel && isPreferredCommon(cand) && !isPreferredCommon(linkedBest) {
			linkedBest = cand
		}
	}
	if linkedBest != nil {
		return linkedBest, true
	}

	var best *EquipmentTemplate
	for _, cand := range equipmentTemplateList {
		if !matchesCandidate(cand) {
			continue
		}
		if best == nil || cand.RequiredLevel > best.RequiredLevel {
			best = cand
			continue
		}
		if cand.RequiredLevel == best.RequiredLevel && isPreferredCommon(cand) && !isPreferredCommon(best) {
			best = cand
		}
	}
	if best != nil {
		return best, true
	}
	return nil, false
}

// GetAllEquipmentTemplates 返回已注册装备模板列表副本
func GetAllEquipmentTemplates() []*EquipmentTemplate {
	equipMu.RLock()
	defer equipMu.RUnlock()
	result := make([]*EquipmentTemplate, len(equipmentTemplateList))
	copy(result, equipmentTemplateList)
	return result
}

// GetSectStarterTemplates 返回指定门派及通用可用的初始与锻造器胚模板列表
func GetSectStarterTemplates(sectCode int8, maxReqLevel int16) []*EquipmentTemplate {
	equipMu.RLock()
	defer equipMu.RUnlock()

	result := make([]*EquipmentTemplate, 0, 16)
	for _, tpl := range equipmentTemplateList {
		if tpl == nil {
			continue
		}
		if ParseQualityTier(tpl.Quality) != QualityCommon {
			continue
		}
		if maxReqLevel > 0 && tpl.RequiredLevel > maxReqLevel {
			continue
		}
		reqSect := ParseSectCode(tpl.RequiredSect)
		if !CanSectEquip(reqSect, sectCode) {
			continue
		}
		result = append(result, tpl)
	}
	return result
}

// FindEquipmentCSVPath 查找装备 CSV 文件路径
func FindEquipmentCSVPath() string {
	candidates := []string{
		filepath.Join("config", "equipment.csv"),
		filepath.Join("..", "config", "equipment.csv"),
		filepath.Join("..", "..", "config", "equipment.csv"),
		"equipment.csv",
	}
	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c
		}
	}
	return filepath.Join("config", "equipment.csv")
}

// LoadEquipmentFromCSV 从 CSV 加载装备模板与成长规则（支持 UTF-8/UTF-16/GB18030 及逗号/制表符/分号）
func LoadEquipmentFromCSV(filePath string) (int, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return 0, err
	}

	records, _, _, err := readTabularRecords(raw)
	if err != nil {
		return 0, err
	}

	if len(records) <= 1 {
		return 0, fmt.Errorf("equipment csv has no data rows: %s", filePath)
	}

	colIndex := make(map[string]int, len(records[0]))
	for i, header := range records[0] {
		name := strings.TrimSpace(header)
		name = strings.TrimPrefix(name, "\uFEFF")
		if name != "" {
			colIndex[name] = i
		}
	}

	fieldByHeader := func(record []string, fallbackIdx int, names ...string) string {
		for _, name := range names {
			if idx, ok := colIndex[name]; ok {
				return getCSVField(record, idx)
			}
		}
		if len(colIndex) == 0 || fallbackIdx < len(record) {
			if _, hasKnownHeader := colIndex["模板编号"]; !hasKnownHeader {
				return getCSVField(record, fallbackIdx)
			}
			if fallbackIdx < 23 {
				return getCSVField(record, fallbackIdx)
			}
		}
		return ""
	}

	parseFloatOrDefault := func(rawVal string, def float64) float64 {
		if v, ok := parseFlexibleFloat64(rawVal, true); ok {
			return v
		}
		return def
	}

	parseInt32Field := func(rawVal string) int32 {
		if v, ok := parseFlexibleInt64(rawVal); ok {
			return int32(v)
		}
		return 0
	}

	loadedTemplates := make([]*EquipmentTemplate, 0, len(records)-1)
	for lineIdx, record := range records[1:] {
		idStr := fieldByHeader(record, 0, "模板编号")
		if len(record) < 4 || idStr == "" {
			continue
		}

		tplID, ok := parseFlexibleInt64(idStr)
		if !ok {
			log.Printf("[EquipmentConfig] invalid template id at line %d: %q", lineIdx+2, idStr)
			continue
		}

		slotVal := parseInt32Field(fieldByHeader(record, 3, "槽位"))
		reqLevelVal := parseInt32Field(fieldByHeader(record, 4, "需求等级"))
		maxDurVal := parseInt32Field(fieldByHeader(record, 7, "耐久上限"))
		physAtkVal := parseInt32Field(fieldByHeader(record, 8, "物理攻击", "凡品物攻"))
		magAtkVal := parseInt32Field(fieldByHeader(record, 9, "法术攻击", "凡品法攻"))
		physDefVal := parseInt32Field(fieldByHeader(record, 10, "物理防御", "凡品物防"))
		magDefVal := parseInt32Field(fieldByHeader(record, 11, "法术防御", "凡品法防"))
		maxHPVal := parseInt32Field(fieldByHeader(record, 12, "生命上限", "凡品气血"))
		maxMPVal := parseInt32Field(fieldByHeader(record, 13, "法力上限", "凡品法力"))
		speedVal := parseInt32Field(fieldByHeader(record, 14, "出手速度", "凡品速度"))
		hitVal := parseInt32Field(fieldByHeader(record, 15, "命中", "凡品命中"))
		dodgeVal := parseInt32Field(fieldByHeader(record, 16, "闪避", "凡品闪避"))
		critVal := parseInt32Field(fieldByHeader(record, 17, "暴击", "凡品暴击"))
		crystalVal := parseInt32Field(fieldByHeader(record, 20, "仙晶价格"))
		silverVal, _ := parseFlexibleInt64(fieldByHeader(record, 21, "银两价格"))
		nextIDVal := parseInt32Field(fieldByHeader(record, 23, "下一阶模板编号"))
		qFlatAtkDef := parseInt32Field(fieldByHeader(record, 25, "品质每阶固定攻防"))
		qFlatHPMP := parseInt32Field(fieldByHeader(record, 26, "品质每阶固定气血"))
		qFlatSub := parseInt32Field(fieldByHeader(record, 27, "品质每阶固定副属性"))
		uFlatAtkDef := parseInt32Field(fieldByHeader(record, 29, "升级每级固定攻防"))
		uFlatHPMP := parseInt32Field(fieldByHeader(record, 30, "升级每级固定气血"))
		uFlatSub := parseInt32Field(fieldByHeader(record, 31, "升级每级固定副属性"))

		qualityPct := parseFloatOrDefault(fieldByHeader(record, 24, "品质每阶百分比"), DefaultQualityPctPerStep)
		upgradePct := parseFloatOrDefault(fieldByHeader(record, 28, "升级每级百分比"), DefaultUpgradePctPerLevel)

		qualityStr := fieldByHeader(record, 6, "品质", "默认品质")
		if qualityStr == "" {
			qualityStr = "凡品"
		}

		loadedTemplates = append(loadedTemplates, &EquipmentTemplate{
			TemplateID:         int32(tplID),
			Name:               fieldByHeader(record, 1, "装备名称"),
			PartName:           fieldByHeader(record, 2, "部位"),
			Slot:               int8(slotVal),
			RequiredLevel:      int16(reqLevelVal),
			RequiredSect:       fieldByHeader(record, 5, "门派限制"),
			Quality:            qualityStr,
			MaxDurability:      int16(maxDurVal),
			PhysAtk:            physAtkVal,
			MagAtk:             magAtkVal,
			PhysDef:            physDefVal,
			MagDef:             magDefVal,
			MaxHP:              maxHPVal,
			MaxMP:              maxMPVal,
			Speed:              speedVal,
			Hit:                hitVal,
			Dodge:              dodgeVal,
			Crit:               critVal,
			SpecialEffects:     fieldByHeader(record, 18, "特效"),
			SpecialSkills:      fieldByHeader(record, 19, "特技"),
			PriceCrystal:       crystalVal,
			PriceSilver:        silverVal,
			Description:        fieldByHeader(record, 22, "描述"),
			NextTemplateID:     nextIDVal,
			QualityPctPerStep:  qualityPct,
			QualityFlatAtkDef:  qFlatAtkDef,
			QualityFlatHPMP:    qFlatHPMP,
			QualityFlatSub:     qFlatSub,
			UpgradePctPerLevel: upgradePct,
			UpgradeFlatAtkDef:  uFlatAtkDef,
			UpgradeFlatHPMP:    uFlatHPMP,
			UpgradeFlatSub:     uFlatSub,
		})
	}

	if len(loadedTemplates) == 0 {
		return 0, fmt.Errorf("equipment csv has no valid templates: %s", filePath)
	}

	equipMu.Lock()
	if lastLoadedEquipCSV != "" && filepath.Clean(lastLoadedEquipCSV) == filepath.Clean(filePath) && lastLoadedEquipCount >= 50 && len(loadedTemplates) < 10 {
		prevCount := lastLoadedEquipCount
		equipMu.Unlock()
		return 0, fmt.Errorf("equipment csv count dropped abnormally (%d -> %d), keep existing data", prevCount, len(loadedTemplates))
	}
	for _, tpl := range loadedTemplates {
		registerEquipmentTemplateLocked(tpl)
	}
	lastLoadedEquipCSV = filePath
	lastLoadedEquipCount = len(loadedTemplates)
	if fi, err := os.Stat(filePath); err == nil {
		lastLoadedEquipMod = fi.ModTime()
	}
	equipMu.Unlock()

	return len(loadedTemplates), nil
}

// ReloadEquipment 重新载入装备配置
func ReloadEquipment() (int, error) {
	equipMu.RLock()
	path := lastLoadedEquipCSV
	equipMu.RUnlock()
	if path == "" {
		path = FindEquipmentCSVPath()
	}
	return LoadEquipmentFromCSV(path)
}

func getCSVField(record []string, idx int) string {
	if idx < len(record) {
		return strings.TrimSpace(record[idx])
	}
	return ""
}

// DefaultEquipmentTemplates 内置默认装备模板，无外部 CSV 时使用
var DefaultEquipmentTemplates = []*EquipmentTemplate{
	{
		TemplateID:         1600090030,
		Name:               "桃木剑",
		PartName:           "武器",
		Slot:               13,
		RequiredLevel:      1,
		RequiredSect:       "蜀山派",
		Quality:            "仙品",
		MaxDurability:      140,
		PhysAtk:            45,
		Hit:                6,
		SpecialEffects:     "珍宝",
		SpecialSkills:      "必中",
		PriceCrystal:       50,
		Description:        "百年桃木削制而成的入门长剑，轻灵趁手。",
		NextTemplateID:     1601050030,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         1600090000,
		Name:               "红缨枪",
		PartName:           "武器",
		Slot:               13,
		RequiredLevel:      1,
		RequiredSect:       "无双城",
		Quality:            "仙品",
		MaxDurability:      140,
		PhysAtk:            45,
		Hit:                6,
		PriceCrystal:       50,
		Description:        "白蜡木杆配精铁枪尖，红缨随风轻扬。",
		NextTemplateID:     1601050000,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         1600090010,
		Name:               "柳叶刃",
		PartName:           "武器",
		Slot:               13,
		RequiredLevel:      1,
		RequiredSect:       "影舞门",
		Quality:            "仙品",
		MaxDurability:      140,
		PhysAtk:            45,
		Hit:                6,
		PriceCrystal:       50,
		Description:        "刃身狭长如柳叶，轻巧锋锐，便于贴身施展。",
		NextTemplateID:     1601050010,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         1600090020,
		Name:               "檀木弓",
		PartName:           "武器",
		Slot:               13,
		RequiredLevel:      1,
		RequiredSect:       "碧云宫",
		Quality:            "仙品",
		MaxDurability:      140,
		PhysAtk:            45,
		Hit:                6,
		PriceCrystal:       50,
		Description:        "坚韧檀木弯制而成的猎弓，弓弦柔韧精准。",
		NextTemplateID:     1601050020,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         13590000,
		Name:               "精钢战盔",
		PartName:           "头部",
		Slot:               1,
		RequiredLevel:      35,
		RequiredSect:       "无双城 影舞门 碧云宫 蜀山派",
		Quality:            "仙品",
		MaxDurability:      160,
		PhysAtk:            21,
		MaxHP:              44,
		MaxMP:              126,
		PriceCrystal:       50,
		Description:        "精钢铸就，坚韧异常，百刃不侵。",
		NextTemplateID:     14550001,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         200090000,
		Name:               "轻皮甲",
		PartName:           "衣服",
		Slot:               3,
		RequiredLevel:      1,
		RequiredSect:       "通用",
		Quality:            "仙品",
		MaxDurability:      140,
		PhysDef:            18,
		Dodge:              6,
		SpecialEffects:     "神佑",
		PriceCrystal:       50,
		Description:        "韧皮缀合而成的贴身轻甲，扎实耐用。",
		NextTemplateID:     201050000,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         600090020,
		Name:               "青布鞋",
		PartName:           "鞋子",
		Slot:               10,
		RequiredLevel:      1,
		RequiredSect:       "通用",
		Quality:            "仙品",
		MaxDurability:      140,
		MagDef:             11,
		Speed:              1,
		PriceCrystal:       50,
		Description:        "千层底青布快鞋，轻便耐行。",
		NextTemplateID:     601050020,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         800090130,
		Name:               "青玉挂坠",
		PartName:           "项链",
		Slot:               6,
		RequiredLevel:      1,
		RequiredSect:       "昆仑派 蓬莱派 星魂殿 天玄宗",
		Quality:            "仙品",
		MaxDurability:      140,
		MagAtk:             3,
		MaxHP:              16,
		Hit:                9,
		PriceCrystal:       50,
		Description:        "山中青玉磨制的法系随身挂坠，触手生凉。",
		NextTemplateID:     801050130,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         1903953300,
		Name:               "冥血翼",
		PartName:           "羽毛",
		Slot:               17,
		RequiredLevel:      39,
		RequiredSect:       "通用",
		Quality:            "凡品",
		MaxDurability:      200,
		PhysAtk:            52,
		PriceCrystal:       50,
		Description:        "血苍穹，夜鬼祭，赤月晃。",
		NextTemplateID:     1905953300,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         1602050030,
		Name:               "吴越剑",
		PartName:           "武器",
		Slot:               13,
		RequiredLevel:      20,
		RequiredSect:       "蜀山派",
		Quality:            "凡品",
		MaxDurability:      160,
		PhysAtk:            127,
		Hit:                23,
		PriceSilver:        1200,
		Description:        "吴越之地名剑，极其锐利",
		NextTemplateID:     1603050030,
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
	{
		TemplateID:         1612550039,
		Name:               "无极镇妖",
		PartName:           "武器",
		Slot:               13,
		RequiredLevel:      125,
		RequiredSect:       "蜀山派",
		Quality:            "凡品",
		MaxDurability:      380,
		PhysAtk:            771,
		Hit:                145,
		PriceSilver:        75000,
		Description:        "神界流落人间利器，蜀山镇派至宝",
		QualityPctPerStep:  DefaultQualityPctPerStep,
		UpgradePctPerLevel: DefaultUpgradePctPerLevel,
	},
}

func init() {
	for _, tpl := range DefaultEquipmentTemplates {
		RegisterEquipmentTemplate(tpl)
	}

	csvPath := FindEquipmentCSVPath()
	if _, err := os.Stat(csvPath); err == nil {
		if count, err := LoadEquipmentFromCSV(csvPath); err == nil {
			log.Printf("[EquipmentConfig] loaded %s (%d templates)", csvPath, count)
		}
	}
}
