package wuhun

import (
	"fmt"
	"math"
	"math/rand"
	"sync"
)

// 人物武魂消耗、等级与概率常量
const (
	SlotCount                 = 13
	MaxLevel            int16 = 125
	BaseCostSilver      int64 = 1000
	CostGrowth                = 1.08
	SafeSuccessMaxLevel int16 = 40
	ProtectStep         int16 = 5
	SetStep             int16 = 10
	BatchUpgradeCount         = 10
)

var (
	upgradeRollMu   sync.RWMutex
	upgradeRollFunc func() int
)

// SetUpgradeRollForTest 替换武魂强化随机源并返回恢复函数，供测试注入确定性随机值
func SetUpgradeRollForTest(fn func() int) func() {
	upgradeRollMu.Lock()
	prev := upgradeRollFunc
	upgradeRollFunc = fn
	upgradeRollMu.Unlock()
	return func() {
		upgradeRollMu.Lock()
		upgradeRollFunc = prev
		upgradeRollMu.Unlock()
	}
}

// RollChance 生成单次武魂强化随机判定值（0 至 99）
func RollChance() int {
	upgradeRollMu.RLock()
	fn := upgradeRollFunc
	upgradeRollMu.RUnlock()
	if fn != nil {
		return fn()
	}
	return rand.Intn(100)
}

// StatVector 武魂计算使用的扁平战斗属性集合
type StatVector struct {
	MaxHP         int32
	MaxMP         int32
	PhysAtk       int32
	MagAtk        int32
	PhysDef       int32
	MagDef        int32
	Speed         int16
	Hit           int16
	Dodge         int16
	PhysCrit      int16
	MagCrit       int16
	LightningCrit int8
	WindCrit      int8
	FireCrit      int8
	WaterCrit     int8
	EarthCrit     int8
	MaxHPPercent  int32
	MaxMPPercent  int16
}

// Add 将另一组属性增量累加到当前属性集合
func (v *StatVector) Add(other StatVector) {
	v.MaxHP += other.MaxHP
	v.MaxMP += other.MaxMP
	v.PhysAtk += other.PhysAtk
	v.MagAtk += other.MagAtk
	v.PhysDef += other.PhysDef
	v.MagDef += other.MagDef
	v.Speed += other.Speed
	v.Hit += other.Hit
	v.Dodge += other.Dodge
	v.PhysCrit += other.PhysCrit
	v.MagCrit += other.MagCrit
	v.LightningCrit += other.LightningCrit
	v.WindCrit += other.WindCrit
	v.FireCrit += other.FireCrit
	v.WaterCrit += other.WaterCrit
	v.EarthCrit += other.EarthCrit
	v.MaxHPPercent += other.MaxHPPercent
	v.MaxMPPercent += other.MaxMPPercent
}

// SlotDef 单个星宿武魂槽位配置
type SlotDef struct {
	SlotIndex     int
	PartName      string
	StarName      string
	EquipSlot     int8
	ClientProtoID int32
	PosX          int16
	PosY          int16
}

// SlotDefs 13 个星宿武魂槽位，对应 5731616 图集 0-12 帧与装备栏位
var SlotDefs = [SlotCount]SlotDef{
	{SlotIndex: 0, PartName: "护肩", StarName: "天梁", EquipSlot: 2, ClientProtoID: -9996, PosX: 24, PosY: 38},
	{SlotIndex: 1, PartName: "头盔", StarName: "紫微", EquipSlot: 1, ClientProtoID: -9995, PosX: 54, PosY: 38},
	{SlotIndex: 2, PartName: "项链", StarName: "天机", EquipSlot: 6, ClientProtoID: -9994, PosX: 166, PosY: 38},
	{SlotIndex: 3, PartName: "披风", StarName: "天同", EquipSlot: 7, ClientProtoID: -9993, PosX: 196, PosY: 38},
	{SlotIndex: 4, PartName: "武器", StarName: "破军", EquipSlot: 13, ClientProtoID: -9992, PosX: 24, PosY: 66},
	{SlotIndex: 5, PartName: "衣服", StarName: "天府", EquipSlot: 3, ClientProtoID: -9991, PosX: 54, PosY: 66},
	{SlotIndex: 6, PartName: "护腿", StarName: "天相", EquipSlot: 5, ClientProtoID: -9990, PosX: 166, PosY: 66},
	{SlotIndex: 7, PartName: "腰带", StarName: "巨门", EquipSlot: 4, ClientProtoID: -9989, PosX: 196, PosY: 66},
	{SlotIndex: 8, PartName: "护腕", StarName: "廉贞", EquipSlot: 8, ClientProtoID: -9988, PosX: 24, PosY: 94},
	{SlotIndex: 9, PartName: "手套", StarName: "武曲", EquipSlot: 9, ClientProtoID: -9987, PosX: 54, PosY: 94},
	{SlotIndex: 10, PartName: "鞋子", StarName: "贪狼", EquipSlot: 10, ClientProtoID: -9986, PosX: 110, PosY: 94},
	{SlotIndex: 11, PartName: "戒指", StarName: "七杀", EquipSlot: 11, ClientProtoID: -9985, PosX: 166, PosY: 94},
	{SlotIndex: 12, PartName: "饰品", StarName: "太阳", EquipSlot: 12, ClientProtoID: -9984, PosX: 196, PosY: 94},
}

// UpgradeResult 单次武魂强化结果
type UpgradeResult struct {
	Slot        SlotDef
	OldLevel    int16
	NewLevel    int16
	Dropped     int16
	CostSilver  int64
	SuccessRate int
	Succeeded   bool
	Protected   bool
}

// QualityTier 按武魂等级返回品质、品阶名和文本色号
func QualityTier(level int16) (quality int8, tierName string, colorDigit byte) {
	switch {
	case level >= 100:
		return 5, "仙品", '5'
	case level >= 79:
		return 4, "精品", '7'
	case level >= 59:
		return 3, "上品", '4'
	case level >= 39:
		return 2, "良品", '3'
	default:
		return 1, "凡品", '0'
	}
}

// GlowCode 返回图标边框流光编码（0=无，50=绿，70=蓝，90=紫，110=橙）
func GlowCode(level int16) int {
	switch {
	case level >= 100:
		return 110
	case level >= 79:
		return 90
	case level >= 59:
		return 70
	case level >= 39:
		return 50
	default:
		return 0
	}
}

// SlotCellSpec 生成武魂表格单元格渲染串
func SlotCellSpec(slotIdx int, level int16) string {
	if slotIdx < 0 || slotIdx >= SlotCount {
		return ""
	}
	// 客户端对 #proto 模式小于 40 的流光值会回落为蓝色框，凡品需走 %5731616@frame 加载无色框图标
	if level < 39 {
		return fmt.Sprintf("%%5731616@%d@0@%d", slotIdx, slotIdx)
	}
	return fmt.Sprintf("#%d@%d@0@%d", SlotDefs[slotIdx].ClientProtoID, GlowCode(level), slotIdx)
}

// UpgradeIconCellSpec 生成武魂升星页槽位图标渲染串（tag 设为 25 避免误弹主界面菜单）
func UpgradeIconCellSpec(slotIdx int, level int16) string {
	if slotIdx < 0 || slotIdx >= SlotCount {
		return ""
	}
	if level < 39 {
		return fmt.Sprintf("%%5731616@%d@25@%d", slotIdx, slotIdx)
	}
	return fmt.Sprintf("#%d@%d@25@%d", SlotDefs[slotIdx].ClientProtoID, GlowCode(level), slotIdx)
}

func scaleStatPercentInt32(val int32, rate float64) int32 {
	if val <= 0 || rate <= 0 {
		return 0
	}
	return int32(math.Round(float64(val) * rate))
}

func scaleStatPercentInt16(val int16, rate float64) int16 {
	if val <= 0 || rate <= 0 {
		return 0
	}
	return int16(math.Round(float64(val) * rate))
}

func scaleStatPercentInt8(val int8, rate float64) int8 {
	if val <= 0 || rate <= 0 {
		return 0
	}
	return int8(math.Round(float64(val) * rate))
}

// SlotBonusFromStats 根据指定装备基础属性与武魂等级计算增幅属性（每级 +1%）
func SlotBonusFromStats(base StatVector, level int16) StatVector {
	if level <= 0 {
		return StatVector{}
	}
	if level > MaxLevel {
		level = MaxLevel
	}
	rate := float64(level) / 100.0
	return StatVector{
		MaxHP:         scaleStatPercentInt32(base.MaxHP, rate),
		MaxMP:         scaleStatPercentInt32(base.MaxMP, rate),
		PhysAtk:       scaleStatPercentInt32(base.PhysAtk, rate),
		MagAtk:        scaleStatPercentInt32(base.MagAtk, rate),
		PhysDef:       scaleStatPercentInt32(base.PhysDef, rate),
		MagDef:        scaleStatPercentInt32(base.MagDef, rate),
		Speed:         scaleStatPercentInt16(base.Speed, rate),
		Hit:           scaleStatPercentInt16(base.Hit, rate),
		Dodge:         scaleStatPercentInt16(base.Dodge, rate),
		PhysCrit:      scaleStatPercentInt16(base.PhysCrit, rate),
		MagCrit:       scaleStatPercentInt16(base.MagCrit, rate),
		LightningCrit: scaleStatPercentInt8(base.LightningCrit, rate),
		WindCrit:      scaleStatPercentInt8(base.WindCrit, rate),
		FireCrit:      scaleStatPercentInt8(base.FireCrit, rate),
		WaterCrit:     scaleStatPercentInt8(base.WaterCrit, rate),
		EarthCrit:     scaleStatPercentInt8(base.EarthCrit, rate),
		MaxHPPercent:  scaleStatPercentInt32(base.MaxHPPercent, rate),
		MaxMPPercent:  scaleStatPercentInt16(base.MaxMPPercent, rate),
	}
}

// SetTier 返回十三件武魂全部达成后的套装档位（10 级起激活，每 10 级一档）
func SetTier(slotLevels []int16) int16 {
	if len(slotLevels) < SlotCount {
		return 0
	}
	minLevel := slotLevels[0]
	for i := 1; i < SlotCount; i++ {
		if slotLevels[i] < minLevel {
			minLevel = slotLevels[i]
		}
	}
	if minLevel < SetStep {
		return 0
	}
	return (minLevel / SetStep) * SetStep
}

// SetBonusPercent 返回武魂套装档位对五项主属性的增幅百分比（10级=1.0%）
func SetBonusPercent(setTier int16) float64 {
	if setTier < SetStep {
		return 0
	}
	return float64(setTier) * 0.1
}

// ApplySetBonus 将武魂套装百分比加成应用到五项主属性
func ApplySetBonus(stats *StatVector, setTier int16) {
	if stats == nil || setTier < SetStep {
		return
	}
	rate := SetBonusPercent(setTier) / 100.0
	if rate <= 0 {
		return
	}
	stats.PhysAtk += scaleStatPercentInt32(stats.PhysAtk, rate)
	stats.MagAtk += scaleStatPercentInt32(stats.MagAtk, rate)
	stats.MaxHP += scaleStatPercentInt32(stats.MaxHP, rate)
	stats.PhysDef += scaleStatPercentInt32(stats.PhysDef, rate)
	stats.MagDef += scaleStatPercentInt32(stats.MagDef, rate)
}

// UpgradeCostSilver 返回武魂升到下一级的银两消耗（按原版视频 76-79 星采样分段线性计算）
func UpgradeCostSilver(curLevel int16) int64 {
	if curLevel < 0 {
		curLevel = 0
	}
	if curLevel > MaxLevel {
		curLevel = MaxLevel
	}
	cur := int64(curLevel)
	switch {
	case cur < 10:
		return 10000 + cur*2000
	case cur < 20:
		return 30000 + (cur-10)*5000
	case cur < 30:
		return 80000 + (cur-20)*12000
	case cur < 40:
		return 200000 + (cur-30)*30000
	case cur < 50:
		return 500000 + (cur-40)*70000
	case cur < 60:
		return 1200000 + (cur-50)*130000
	case cur < 70:
		return 2500000 + (cur-60)*184800
	default:
		return 4348000 + (cur-70)*222000
	}
}

// UpgradeSuccessRate 返回武魂升级成功率（0-20 星每星降 1%，20 星起每 2 星降 1%，最低 1%）
func UpgradeSuccessRate(curLevel int16) int {
	if curLevel <= 0 {
		return 100
	}
	if curLevel <= 20 {
		return 100 - int(curLevel)
	}
	rate := 90 - int(curLevel/2)
	if rate < 1 {
		return 1
	}
	return rate
}

// ProtectFloor 返回当前等级每 5 级的保护下限
func ProtectFloor(curLevel int16) int16 {
	if curLevel <= 0 {
		return 0
	}
	return (curLevel / ProtectStep) * ProtectStep
}

// RollFailureDrop 根据 [0,99] 随机值决定失败掉级数（50%不掉、25%掉1、20%掉2、5%掉3）
func RollFailureDrop(roll int) int16 {
	if roll < 50 {
		return 0
	}
	if roll < 75 {
		return 1
	}
	if roll < 95 {
		return 2
	}
	return 3
}

// ResolveUpgradeRoll 计算单次强化的目标等级、失败掉级数与保护标志，并更新槽位等级
func ResolveUpgradeRoll(slot int, slotStars []int16, costSilver int64, successRoll, dropRoll int) UpgradeResult {
	def := SlotDefs[slot]
	cur := slotStars[slot]
	successRate := UpgradeSuccessRate(cur)
	res := UpgradeResult{
		Slot:        def,
		OldLevel:    cur,
		NewLevel:    cur,
		CostSilver:  costSilver,
		SuccessRate: successRate,
	}

	if successRate >= 100 || successRoll < successRate {
		slotStars[slot] = cur + 1
		res.NewLevel = cur + 1
		res.Succeeded = true
		return res
	}

	floor := ProtectFloor(cur)
	if cur%ProtectStep == 0 {
		res.Protected = true
		res.NewLevel = cur
		return res
	}

	rawDrop := RollFailureDrop(dropRoll)
	target := cur - rawDrop
	if target < floor {
		target = floor
		res.Protected = true
	}
	res.Dropped = cur - target
	res.NewLevel = target
	slotStars[slot] = target
	return res
}
