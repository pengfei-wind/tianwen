package config

import (
	"fmt"
	"strings"
)

// 装备追加等级上限、火精等阶范围与单级银两步长
const (
	MaxEquipmentAppendLevel int8  = 12
	FireEssenceMinTier      int8  = 1
	FireEssenceMaxTier      int8  = 5
	EquipAppendCoinStep     int64 = 2000
)

// EquipAppendStatDef 装备可追加属性定义与每级属性增量
type EquipAppendStatDef struct {
	Key           string
	Name          string
	ValuePerLevel int32
}

var equipAppendStatDefs = []EquipAppendStatDef{
	{Key: "speed", Name: "速度", ValuePerLevel: 1},
	{Key: "phys_atk", Name: "攻击", ValuePerLevel: 2},
	{Key: "mag_atk", Name: "法攻", ValuePerLevel: 2},
	{Key: "phys_def", Name: "物防", ValuePerLevel: 2},
	{Key: "mag_def", Name: "法防", ValuePerLevel: 2},
	{Key: "max_hp", Name: "生命", ValuePerLevel: 10},
	{Key: "max_mp", Name: "法力", ValuePerLevel: 10},
	{Key: "hit", Name: "命中", ValuePerLevel: 2},
	{Key: "dodge", Name: "闪避", ValuePerLevel: 2},
}

// 羽翼追加相对普通装备追加的属性倍率、消耗倍率及每级灵气与修为步长
const (
	WingAppendStatMultiplier  int32 = 8
	WingAppendCostMultiplier  int32 = 3
	WingAppendAuraStep        int32 = 5000
	WingAppendCultivationStep int32 = 20000
)

// wingAppendStatDefs 羽翼可追加的八种灵石属性，每级增量为普通装备追加的八倍
var wingAppendStatDefs = []EquipAppendStatDef{
	{Key: "speed", Name: "速度", ValuePerLevel: 1 * WingAppendStatMultiplier},
	{Key: "phys_atk", Name: "攻击", ValuePerLevel: 2 * WingAppendStatMultiplier},
	{Key: "mag_atk", Name: "法攻", ValuePerLevel: 2 * WingAppendStatMultiplier},
	{Key: "phys_def", Name: "物防", ValuePerLevel: 2 * WingAppendStatMultiplier},
	{Key: "mag_def", Name: "法防", ValuePerLevel: 2 * WingAppendStatMultiplier},
	{Key: "max_hp", Name: "生命", ValuePerLevel: 10 * WingAppendStatMultiplier},
	{Key: "hit", Name: "命中", ValuePerLevel: 2 * WingAppendStatMultiplier},
	{Key: "dodge", Name: "闪避", ValuePerLevel: 2 * WingAppendStatMultiplier},
}

var (
	equipAppendStatDefMap map[string]EquipAppendStatDef
	wingAppendStatDefMap  map[string]EquipAppendStatDef
)

func init() {
	equipAppendStatDefMap = make(map[string]EquipAppendStatDef, len(equipAppendStatDefs))
	for _, def := range equipAppendStatDefs {
		equipAppendStatDefMap[def.Key] = def
	}
	wingAppendStatDefMap = make(map[string]EquipAppendStatDef, len(wingAppendStatDefs))
	for _, def := range wingAppendStatDefs {
		wingAppendStatDefMap[def.Key] = def
	}
}

// GetEquipAppendStatDef 按属性键查询装备追加属性定义
func GetEquipAppendStatDef(statKey string) (EquipAppendStatDef, bool) {
	def, ok := equipAppendStatDefMap[strings.TrimSpace(statKey)]
	return def, ok
}

// EquipAppendStatValue 计算指定追加属性在对应等级下的加成数值
func EquipAppendStatValue(statKey string, level int8) int32 {
	if level <= 0 {
		return 0
	}
	def, ok := GetEquipAppendStatDef(statKey)
	if !ok {
		return 0
	}
	return def.ValuePerLevel * int32(level)
}

// EquipAppendCost 计算装备从当前追加等级提升一级所需的火精等阶、数量与银两
func EquipAppendCost(currentLevel int8) (fireTier int8, fireCount int32, coinCost int64, ok bool) {
	if currentLevel < 0 || currentLevel >= MaxEquipmentAppendLevel {
		return 0, 0, 0, false
	}
	next := currentLevel + 1
	coinCost = int64(next) * EquipAppendCoinStep
	switch {
	case next <= 3:
		return 3, int32(next), coinCost, true
	case next <= 6:
		return 4, int32(next - 3), coinCost, true
	default:
		return 5, int32(next - 6), coinCost, true
	}
}

// EquipAppendSwitchCost 计算装备保留当前追加等级切换目标属性所需的火精等阶、数量与银两
// 满级以 11 升 12 为基准；货币与火精均按基准折半，火精奇数颗按 1 个高阶折算 4 个低一阶计算
func EquipAppendSwitchCost(currentLevel int8) (fireTier int8, fireCount int32, coinCost int64, ok bool) {
	if currentLevel < 1 || currentLevel > MaxEquipmentAppendLevel {
		return 0, 0, 0, false
	}
	baseLevel := currentLevel
	if baseLevel >= MaxEquipmentAppendLevel {
		baseLevel = MaxEquipmentAppendLevel - 1
	}
	baseTier, baseCount, baseCoin, ok := EquipAppendCost(baseLevel)
	if !ok {
		return 0, 0, 0, false
	}
	coinCost = baseCoin / 2
	if baseCount%2 == 0 {
		return baseTier, baseCount / 2, coinCost, true
	}
	if baseTier > FireEssenceMinTier {
		return baseTier - 1, baseCount * 2, coinCost, true
	}
	return 0, 0, 0, false
}

// AvailableAppendStatsFromComputed 按固定顺序收集装备非零属性中支持追加的词条
func AvailableAppendStatsFromComputed(stats EquipmentComputedStats) []EquipAppendStatDef {
	values := map[string]int32{
		"speed":    stats.Speed,
		"phys_atk": stats.PhysAtk,
		"mag_atk":  stats.MagAtk,
		"phys_def": stats.PhysDef,
		"mag_def":  stats.MagDef,
		"max_hp":   stats.MaxHP,
		"max_mp":   stats.MaxMP,
		"hit":      stats.Hit,
		"dodge":    stats.Dodge,
	}
	out := make([]EquipAppendStatDef, 0, len(equipAppendStatDefs))
	for _, def := range equipAppendStatDefs {
		if values[def.Key] > 0 {
			out = append(out, def)
		}
	}
	return out
}

// FormatEquipAppendDetailLine 生成装备详情中的追加属性展示行
func FormatEquipAppendDetailLine(statKey string, level int8) string {
	if level <= 0 {
		return ""
	}
	def, ok := GetEquipAppendStatDef(statKey)
	if !ok {
		return ""
	}
	val := EquipAppendStatValue(statKey, level)
	return fmt.Sprintf("*9追加：*0%s追加%d级(+%d)", def.Name, level, val)
}

// AllWingAppendStats 返回羽翼全部可追加属性定义的切片副本
func AllWingAppendStats() []EquipAppendStatDef {
	out := make([]EquipAppendStatDef, len(wingAppendStatDefs))
	copy(out, wingAppendStatDefs)
	return out
}

// GetWingAppendStatDef 按属性键查询羽翼追加属性定义
func GetWingAppendStatDef(statKey string) (EquipAppendStatDef, bool) {
	def, ok := wingAppendStatDefMap[strings.TrimSpace(statKey)]
	return def, ok
}

// WingAppendStatValue 计算羽翼指定追加属性在对应等级下的加成数值
func WingAppendStatValue(statKey string, level int8) int32 {
	if level <= 0 {
		return 0
	}
	def, ok := GetWingAppendStatDef(statKey)
	if !ok {
		return 0
	}
	return def.ValuePerLevel * int32(level)
}

// WingAppendCost 计算羽翼从当前追加等级提升一级所需的火精等阶、火精数量、银两、灵气与修为
func WingAppendCost(currentLevel int8) (fireTier int8, fireCount int32, coinCost int64, auraCost int32, cultCost int32, ok bool) {
	baseTier, baseCount, baseCoin, valid := EquipAppendCost(currentLevel)
	if !valid {
		return 0, 0, 0, 0, 0, false
	}
	next := int32(currentLevel + 1)
	fireTier = baseTier
	fireCount = baseCount * WingAppendCostMultiplier
	coinCost = baseCoin * int64(WingAppendCostMultiplier)
	auraCost = next * WingAppendAuraStep
	cultCost = next * WingAppendCultivationStep
	return fireTier, fireCount, coinCost, auraCost, cultCost, true
}

// WingAppendSwitchCost 计算羽翼保留当前追加等级切换目标属性所需的火精、银两、灵气与修为
// 满级以 11 升 12 为基准；各项消耗折半，奇数颗火精按 1 个高阶折算 4 个低一阶计算
func WingAppendSwitchCost(currentLevel int8) (fireTier int8, fireCount int32, coinCost int64, auraCost int32, cultCost int32, ok bool) {
	if currentLevel < 1 || currentLevel > MaxEquipmentAppendLevel {
		return 0, 0, 0, 0, 0, false
	}
	baseLevel := currentLevel
	if baseLevel >= MaxEquipmentAppendLevel {
		baseLevel = MaxEquipmentAppendLevel - 1
	}
	baseTier, baseCount, baseCoin, baseAura, baseCult, valid := WingAppendCost(baseLevel)
	if !valid {
		return 0, 0, 0, 0, 0, false
	}
	coinCost = baseCoin / 2
	auraCost = baseAura / 2
	cultCost = baseCult / 2
	if baseCount%2 == 0 {
		return baseTier, baseCount / 2, coinCost, auraCost, cultCost, true
	}
	if baseTier > FireEssenceMinTier {
		return baseTier - 1, baseCount * 2, coinCost, auraCost, cultCost, true
	}
	return 0, 0, 0, 0, 0, false
}

// FormatWingAppendDetailLine 生成羽翼详情中的追加属性展示行
func FormatWingAppendDetailLine(statKey string, level int8) string {
	if level <= 0 {
		return ""
	}
	def, ok := GetWingAppendStatDef(statKey)
	if !ok {
		return ""
	}
	val := WingAppendStatValue(statKey, level)
	return fmt.Sprintf("*9追加：*0%s追加%d级(+%d)", def.Name, level, val)
}
