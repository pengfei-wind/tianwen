package app

import (
	"fmt"
	"math"
	"math/rand"
)

// 人物武魂消耗、等级与概率常量
const (
	WuhunSlotCount                 = 13
	WuhunMaxLevel            int16 = 125
	WuhunBaseCostSilver      int64 = 1000
	WuhunCostGrowth                = 1.08
	WuhunSafeSuccessMaxLevel int16 = 40
	WuhunProtectStep         int16 = 5
	WuhunSetStep             int16 = 10
	WuhunBatchUpgradeCount         = 10
)

// WuhunUpgradeRollFunc 武魂强化随机钩子（默认 rand.Intn(100)），测试用
var WuhunUpgradeRollFunc func() int

func rollWuhunChance() int {
	if WuhunUpgradeRollFunc != nil {
		return WuhunUpgradeRollFunc()
	}
	return rand.Intn(100)
}

// WuhunSlotDef 单个星宿武魂槽位配置
type WuhunSlotDef struct {
	SlotIndex     int
	PartName      string
	StarName      string
	EquipSlot     EquipSlot
	ClientProtoID int32
	PosX          int16
	PosY          int16
}

// WuhunSlotDefs 13 个星宿武魂槽位，对应 5731616 图集 0-12 帧与装备栏位
var WuhunSlotDefs = [WuhunSlotCount]WuhunSlotDef{
	{SlotIndex: 0, PartName: "护肩", StarName: "天梁", EquipSlot: EquipSlotShoulder, ClientProtoID: -9996, PosX: 24, PosY: 38},
	{SlotIndex: 1, PartName: "头盔", StarName: "紫微", EquipSlot: EquipSlotHelmet, ClientProtoID: -9995, PosX: 54, PosY: 38},
	{SlotIndex: 2, PartName: "项链", StarName: "天机", EquipSlot: EquipSlotNecklace, ClientProtoID: -9994, PosX: 166, PosY: 38},
	{SlotIndex: 3, PartName: "披风", StarName: "天同", EquipSlot: EquipSlotCloak, ClientProtoID: -9993, PosX: 196, PosY: 38},
	{SlotIndex: 4, PartName: "武器", StarName: "破军", EquipSlot: EquipSlotWeapon, ClientProtoID: -9992, PosX: 24, PosY: 66},
	{SlotIndex: 5, PartName: "衣服", StarName: "天府", EquipSlot: EquipSlotArmor, ClientProtoID: -9991, PosX: 54, PosY: 66},
	{SlotIndex: 6, PartName: "护腿", StarName: "天相", EquipSlot: EquipSlotPants, ClientProtoID: -9990, PosX: 166, PosY: 66},
	{SlotIndex: 7, PartName: "腰带", StarName: "巨门", EquipSlot: EquipSlotBelt, ClientProtoID: -9989, PosX: 196, PosY: 66},
	{SlotIndex: 8, PartName: "护腕", StarName: "廉贞", EquipSlot: EquipSlotBracer, ClientProtoID: -9988, PosX: 24, PosY: 94},
	{SlotIndex: 9, PartName: "手套", StarName: "武曲", EquipSlot: EquipSlotGloves, ClientProtoID: -9987, PosX: 54, PosY: 94},
	{SlotIndex: 10, PartName: "鞋子", StarName: "贪狼", EquipSlot: EquipSlotShoes, ClientProtoID: -9986, PosX: 110, PosY: 94},
	{SlotIndex: 11, PartName: "戒指", StarName: "七杀", EquipSlot: EquipSlotRingLeft, ClientProtoID: -9985, PosX: 166, PosY: 94},
	{SlotIndex: 12, PartName: "饰品", StarName: "太阳", EquipSlot: EquipSlotRingRgt, ClientProtoID: -9984, PosX: 196, PosY: 94},
}

// WuhunUpgradeResult 单次武魂强化结果
type WuhunUpgradeResult struct {
	Slot        WuhunSlotDef
	OldLevel    int16
	NewLevel    int16
	Dropped     int16
	CostSilver  int64
	SuccessRate int
	Succeeded   bool
	Protected   bool
}

// WuhunQualityTier 按武魂等级返回品质、品阶名和文本色号
func WuhunQualityTier(level int16) (quality int8, tierName string, colorDigit byte) {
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

// WuhunGlowCode 返回图标边框流光编码（0=无，50=绿，70=蓝，90=紫，110=橙）
func WuhunGlowCode(level int16) int {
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

// WuhunSlotCellSpec 生成武魂表格单元格渲染串
func WuhunSlotCellSpec(slotIdx int, level int16) string {
	if slotIdx < 0 || slotIdx >= WuhunSlotCount {
		return ""
	}
	// 客户端 s.java 对 #proto 模式小于 40 的流光值会回落为蓝色框，凡品需走 %5731616@frame 加载无色框图标
	if level < 39 {
		return fmt.Sprintf("%%5731616@%d@0@%d", slotIdx, slotIdx)
	}
	return fmt.Sprintf("#%d@%d@0@%d", WuhunSlotDefs[slotIdx].ClientProtoID, WuhunGlowCode(level), slotIdx)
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

// WuhunSlotEquipmentBonus 计算单个武魂槽位对对应穿戴装备的属性加成（每级 +1%）
func WuhunSlotEquipmentBonus(equip *Inventory, slot int, level int16) CombatStats {
	if equip == nil || slot < 0 || slot >= WuhunSlotCount || level <= 0 {
		return CombatStats{}
	}
	if level > WuhunMaxLevel {
		level = WuhunMaxLevel
	}
	item := equip.GetSlotItem(WuhunSlotDefs[slot].EquipSlot)
	if item == nil {
		return CombatStats{}
	}
	base := item.GetTotalStats()
	rate := float64(level) / 100.0
	return CombatStats{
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
		MaxHPPercent:  scaleStatPercentInt16(base.MaxHPPercent, rate),
		MaxMPPercent:  scaleStatPercentInt16(base.MaxMPPercent, rate),
	}
}

// ComputeWuhunEquipmentBonus 汇总 13 个武魂槽位对穿戴装备的增幅属性
func ComputeWuhunEquipmentBonus(equip *Inventory, slotLevels []int16) CombatStats {
	var total CombatStats
	if equip == nil {
		return total
	}
	for i := 0; i < WuhunSlotCount && i < len(slotLevels); i++ {
		total.Add(WuhunSlotEquipmentBonus(equip, i, slotLevels[i]))
	}
	return total
}

// WuhunSetTier 返回十三件武魂全部达成后的套装档位（10 级起激活，每 10 级一档）
func WuhunSetTier(slotLevels []int16) int16 {
	if len(slotLevels) < WuhunSlotCount {
		return 0
	}
	minLevel := slotLevels[0]
	for i := 1; i < WuhunSlotCount; i++ {
		if slotLevels[i] < minLevel {
			minLevel = slotLevels[i]
		}
	}
	if minLevel < WuhunSetStep {
		return 0
	}
	return (minLevel / WuhunSetStep) * WuhunSetStep
}

// WuhunSetBonusPercent 返回武魂套装档位对五项主属性的增幅百分比（10级=1.0%）
func WuhunSetBonusPercent(setTier int16) float64 {
	if setTier < WuhunSetStep {
		return 0
	}
	return float64(setTier) * 0.1
}

// ApplyWuhunSetBonus 将武魂套装百分比加成应用到五项主属性
func ApplyWuhunSetBonus(stats *CombatStats, setTier int16) {
	if stats == nil || setTier < WuhunSetStep {
		return
	}
	rate := WuhunSetBonusPercent(setTier) / 100.0
	if rate <= 0 {
		return
	}
	stats.PhysAtk += scaleStatPercentInt32(stats.PhysAtk, rate)
	stats.MagAtk += scaleStatPercentInt32(stats.MagAtk, rate)
	stats.MaxHP += scaleStatPercentInt32(stats.MaxHP, rate)
	stats.PhysDef += scaleStatPercentInt32(stats.PhysDef, rate)
	stats.MagDef += scaleStatPercentInt32(stats.MagDef, rate)
}

// WuhunUpgradeCostSilver 返回武魂升到下一级的银两消耗（1级起 1000，每级乘 1.08）
func WuhunUpgradeCostSilver(curLevel int16) int64 {
	if curLevel < 0 {
		curLevel = 0
	}
	if curLevel > WuhunMaxLevel {
		curLevel = WuhunMaxLevel
	}
	val := float64(WuhunBaseCostSilver) * math.Pow(WuhunCostGrowth, float64(curLevel))
	const safeMax = float64(math.MaxInt64 / 2)
	if math.IsNaN(val) || math.IsInf(val, 0) || val >= safeMax {
		return math.MaxInt64 / 2
	}
	return int64(math.Round(val))
}

// WuhunUpgradeSuccessRate 返回武魂升级成功率（0-40 级 100%，之后每级降 1%）
func WuhunUpgradeSuccessRate(curLevel int16) int {
	if curLevel <= WuhunSafeSuccessMaxLevel {
		return 100
	}
	rate := 100 - int(curLevel-WuhunSafeSuccessMaxLevel)
	if rate < 1 {
		return 1
	}
	return rate
}

// WuhunProtectFloor 返回当前等级每 5 级的保护下限
func WuhunProtectFloor(curLevel int16) int16 {
	if curLevel <= 0 {
		return 0
	}
	return (curLevel / WuhunProtectStep) * WuhunProtectStep
}

// WuhunRollFailureDrop 根据 [0,99] 随机值决定失败掉级数（50%不掉、25%掉1、20%掉2、5%掉3）
func WuhunRollFailureDrop(roll int) int16 {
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

// UpgradeWuhunSlotWithRollConfirm 执行一次武魂单级强化，优先扣储备金，不足时支持银两二次确认补足
func (p *Player) UpgradeWuhunSlotWithRollConfirm(slot int, successRoll, dropRoll int, allowSilverFallback bool) (res WuhunUpgradeResult, usedReserve, usedSilver int64, needConfirm bool, err error) {
	if p == nil {
		return WuhunUpgradeResult{}, 0, 0, false, fmt.Errorf("角色实例为空")
	}
	if slot < 0 || slot >= WuhunSlotCount {
		return WuhunUpgradeResult{}, 0, 0, false, fmt.Errorf("无效的武魂槽位: %d", slot)
	}

	def := WuhunSlotDefs[slot]
	ms := p.EnsureMartialSoul()
	cur := ms.SlotStars[slot]
	if cur >= WuhunMaxLevel {
		return WuhunUpgradeResult{Slot: def, OldLevel: cur, NewLevel: cur}, 0, 0, false, fmt.Errorf("%s武魂(%s)已达 %d 级上限", def.StarName, def.PartName, WuhunMaxLevel)
	}

	cost := WuhunUpgradeCostSilver(cur)
	var coinOK bool
	usedReserve, usedSilver, needConfirm, coinOK = p.SpendCoinWithReserveFirst(cost, allowSilverFallback)
	if needConfirm {
		return WuhunUpgradeResult{Slot: def, OldLevel: cur, NewLevel: cur, CostSilver: cost}, 0, 0, true, nil
	}
	if !coinOK {
		return WuhunUpgradeResult{Slot: def, OldLevel: cur, NewLevel: cur}, 0, 0, false, fmt.Errorf("储备金与银两合计不足，%s武魂(%s)升至 %d 级需要 %d", def.StarName, def.PartName, cur+1, cost)
	}

	successRate := WuhunUpgradeSuccessRate(cur)
	res = WuhunUpgradeResult{
		Slot:        def,
		OldLevel:    cur,
		NewLevel:    cur,
		CostSilver:  cost,
		SuccessRate: successRate,
	}

	if successRate >= 100 || successRoll < successRate {
		ms.SlotStars[slot] = cur + 1
		res.NewLevel = cur + 1
		res.Succeeded = true
	} else {
		floor := WuhunProtectFloor(cur)
		if cur%WuhunProtectStep == 0 {
			res.Protected = true
			res.NewLevel = cur
		} else {
			rawDrop := WuhunRollFailureDrop(dropRoll)
			target := cur - rawDrop
			if target < floor {
				target = floor
				res.Protected = true
			}
			res.Dropped = cur - target
			res.NewLevel = target
			ms.SlotStars[slot] = target
		}
	}

	p.SyncMartialSoulSummary()
	p.RecalculateStats()
	return res, usedReserve, usedSilver, false, nil
}

// UpgradeWuhunSlotWithRoll 执行一次武魂单级强化，默认允许银两补足
func (p *Player) UpgradeWuhunSlotWithRoll(slot int, successRoll, dropRoll int) (WuhunUpgradeResult, error) {
	res, _, _, _, err := p.UpgradeWuhunSlotWithRollConfirm(slot, successRoll, dropRoll, true)
	return res, err
}

// UpgradeWuhunSlot 对指定槽位执行一次随机单级强化
func (p *Player) UpgradeWuhunSlot(slot int) (WuhunUpgradeResult, error) {
	return p.UpgradeWuhunSlotWithRoll(slot, rollWuhunChance(), rollWuhunChance())
}
