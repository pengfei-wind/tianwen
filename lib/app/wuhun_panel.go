package app

import (
	"bytes"
	"fmt"
	"math"
	"math/rand"
	"strings"

	"tw_wind/lib/protocol"
)

// 人物武魂窗体（Form 365）及控件、消耗与概率常量
const (
	WuhunFormID       int32 = 365
	WuhunFormBase     int32 = 365000
	WuhunMenuResource int32 = 365099

	WuhunSlotTableBase int32 = 365001
	WuhunAvatarWidget  int32 = 365014
	WuhunNameLabel     int32 = 365015
	WuhunSetLabel      int32 = 365016

	WuhunBtnSetInfo      int32 = 365021
	WuhunBtnStarInfo     int32 = 365022
	WuhunBtnSoulInfo     int32 = 365023
	WuhunBtnActivateInfo int32 = 365024

	WuhunSubBody int32 = 365030

	WuhunSoftLeft  int32 = 365097
	WuhunSoftRight int32 = 365098

	WuhunSlotCount                 = 13
	WuhunMaxLevel            int16 = 125
	WuhunBaseCostSilver      int64 = 1000
	WuhunCostGrowth                = 1.08
	WuhunSafeSuccessMaxLevel int16 = 40
	WuhunProtectStep         int16 = 5
	WuhunSetStep             int16 = 10
	WuhunBatchUpgradeCount         = 10

	wuhunSubViewMain       = 0
	wuhunSubViewSetInfo    = 1
	wuhunSubViewStarInfo   = 2
	wuhunSubViewSoulInfo   = 3
	wuhunSubViewActInfo    = 4
	wuhunSubViewSlotDetail = 5

	wuhunSilverUnconfirmed int8 = 0
	wuhunSilverWarned      int8 = 1
	wuhunSilverApproved    int8 = 2

	wuhunSlotPopupMenuSpec = "升级@1_连升10级@3_查看属性@2"
	wuhunTableNoGridFlag   = 256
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

func wuhunRel(id int32) int8 {
	return int8(id - WuhunFormBase)
}

func isWuhunFormResource(resourceID int32) bool {
	return resourceID == WuhunFormID || (resourceID >= WuhunFormBase && resourceID < WuhunFormBase+1000)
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

// BuildWuhunMainUI 构建人物武魂（Form 365）主界面布局
func BuildWuhunMainUI(focusSlot int) []byte {
	if focusSlot < 0 || focusSlot >= WuhunSlotCount {
		focusSlot = 0
	}

	type slotNeighbors struct {
		left, right, up, down int8
	}
	nav := [WuhunSlotCount]slotNeighbors{
		0:  {uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 1), uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 4)},
		1:  {wuhunRel(WuhunSlotTableBase + 0), wuhunRel(WuhunSlotTableBase + 2), uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 5)},
		2:  {wuhunRel(WuhunSlotTableBase + 1), wuhunRel(WuhunSlotTableBase + 3), uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 6)},
		3:  {wuhunRel(WuhunSlotTableBase + 2), uiNoNeighbor, uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 7)},
		4:  {uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 5), wuhunRel(WuhunSlotTableBase + 0), wuhunRel(WuhunSlotTableBase + 8)},
		5:  {wuhunRel(WuhunSlotTableBase + 4), wuhunRel(WuhunSlotTableBase + 10), wuhunRel(WuhunSlotTableBase + 1), wuhunRel(WuhunSlotTableBase + 9)},
		6:  {wuhunRel(WuhunSlotTableBase + 10), wuhunRel(WuhunSlotTableBase + 7), wuhunRel(WuhunSlotTableBase + 2), wuhunRel(WuhunSlotTableBase + 11)},
		7:  {wuhunRel(WuhunSlotTableBase + 6), uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 3), wuhunRel(WuhunSlotTableBase + 12)},
		8:  {uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 9), wuhunRel(WuhunSlotTableBase + 4), wuhunRel(WuhunBtnSetInfo)},
		9:  {wuhunRel(WuhunSlotTableBase + 8), wuhunRel(WuhunSlotTableBase + 10), wuhunRel(WuhunSlotTableBase + 5), wuhunRel(WuhunBtnSetInfo)},
		10: {wuhunRel(WuhunSlotTableBase + 9), wuhunRel(WuhunSlotTableBase + 11), uiNoNeighbor, wuhunRel(WuhunBtnSetInfo)},
		11: {wuhunRel(WuhunSlotTableBase + 10), wuhunRel(WuhunSlotTableBase + 12), wuhunRel(WuhunSlotTableBase + 6), wuhunRel(WuhunBtnStarInfo)},
		12: {wuhunRel(WuhunSlotTableBase + 11), uiNoNeighbor, wuhunRel(WuhunSlotTableBase + 7), wuhunRel(WuhunBtnStarInfo)},
	}

	body := new(bytes.Buffer)
	var widgetCount byte

	for i := 0; i < WuhunSlotCount; i++ {
		def := WuhunSlotDefs[i]
		n := nav[i]
		writeUITable(body, WuhunSlotTableBase+int32(i), n.left, n.right, n.up, n.down, def.PosX, def.PosY, 20, 20, []int16{20}, []int8{20}, uiFlagButton)
		widgetCount++
	}

	writeUILabel(body, WuhunAvatarWidget, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 96, 34, 48, 58, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, WuhunNameLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 24, 130, 192, 18, uiFlagVisible, "名称:")
	widgetCount++
	writeUILabel(body, WuhunSetLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 24, 152, 192, 18, uiFlagVisible, "当前套装:")
	widgetCount++

	writeUILabel(body, WuhunBtnSetInfo, uiNoNeighbor, wuhunRel(WuhunBtnStarInfo), wuhunRel(WuhunSlotTableBase+9), wuhunRel(WuhunBtnSoulInfo), 28, 180, 86, 26, uiFlagButton, "套装说明")
	widgetCount++
	writeUILabel(body, WuhunBtnStarInfo, wuhunRel(WuhunBtnSetInfo), uiNoNeighbor, wuhunRel(WuhunSlotTableBase+11), wuhunRel(WuhunBtnActivateInfo), 126, 180, 86, 26, uiFlagButton, "升星说明")
	widgetCount++
	writeUILabel(body, WuhunBtnSoulInfo, uiNoNeighbor, wuhunRel(WuhunBtnActivateInfo), wuhunRel(WuhunBtnSetInfo), uiNoNeighbor, 28, 212, 86, 26, uiFlagButton, "武魂说明")
	widgetCount++
	writeUILabel(body, WuhunBtnActivateInfo, wuhunRel(WuhunBtnSoulInfo), uiNoNeighbor, wuhunRel(WuhunBtnStarInfo), uiNoNeighbor, 126, 212, 86, 26, uiFlagButton, "激活说明")
	widgetCount++

	writeUILabel(body, WuhunSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, WuhunSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	focusOffset := wuhunRel(WuhunSlotTableBase + int32(focusSlot))
	writeUIFormHeader(out, WuhunFormBase, 1, SkillFormWidth, SkillFormHeight, focusOffset, wuhunRel(WuhunSoftLeft), wuhunRel(WuhunSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// BuildWuhunSubPageUI 构建武魂说明或单槽位属性子页面（Form 365）
func BuildWuhunSubPageUI(bodyText string) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	writeUIRichText(body, WuhunSubBody, 16, 28, 208, 232, uiFlagVisible, bodyText)
	widgetCount++

	writeUILabel(body, WuhunSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, WuhunSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	writeUIFormHeader(out, WuhunFormBase, 1, SkillFormWidth, SkillFormHeight, wuhunRel(WuhunSubBody), wuhunRel(WuhunSoftLeft), wuhunRel(WuhunSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

func wuhunMainFlagsPacket() *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(WuhunFormID)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)

	flagCount := int8(3 + 2 + WuhunSlotCount)
	pkt.AddByte(flagCount)
	for _, id := range []int32{WuhunAvatarWidget, WuhunNameLabel, WuhunSetLabel} {
		pkt.AddInt(id)
		pkt.AddInt(skillPlainTextFlag)
		pkt.AddInt(1)
	}
	for _, id := range []int32{WuhunNameLabel, WuhunSetLabel} {
		pkt.AddInt(id)
		pkt.AddInt(skillCenterAlignFlag)
		pkt.AddInt(0)
	}
	for i := 0; i < WuhunSlotCount; i++ {
		pkt.AddInt(WuhunSlotTableBase + int32(i))
		pkt.AddInt(wuhunTableNoGridFlag)
		pkt.AddInt(1)
	}
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

func formatWuhunStatPairs(stats CombatStats) string {
	parts := make([]string, 0, 8)
	appendPart := func(label string, val int32) {
		if val > 0 {
			parts = append(parts, fmt.Sprintf("%s+%d", label, val))
		}
	}
	appendPart("生命", stats.MaxHP)
	appendPart("法力", stats.MaxMP)
	appendPart("物攻", stats.PhysAtk)
	appendPart("法攻", stats.MagAtk)
	appendPart("物防", stats.PhysDef)
	appendPart("法防", stats.MagDef)
	appendPart("速度", int32(stats.Speed))
	appendPart("命中", int32(stats.Hit))
	appendPart("闪避", int32(stats.Dodge))
	if stats.PhysCrit > 0 {
		parts = append(parts, fmt.Sprintf("暴击+%d.%02d%%", stats.PhysCrit/100, stats.PhysCrit%100))
	}
	if len(parts) == 0 {
		return "暂无"
	}
	return strings.Join(parts, " ")
}

func wuhunExplanationContent(subView int, p *Player) (title string, body string) {
	var ms *MartialSoul
	var equip *Inventory
	if p != nil {
		ms = p.EnsureMartialSoul()
		equip = p.Equipment
	}

	switch subView {
	case wuhunSubViewSetInfo:
		var curTier int16
		if ms != nil {
			curTier = WuhunSetTier(ms.SlotStars)
		}
		curPct := WuhunSetBonusPercent(curTier)
		lines := []string{
			fmt.Sprintf("*9武魂套装(%d)", curTier),
			fmt.Sprintf("*3攻击+%.1f%%_法攻+%.1f%%_生命+%.1f%%_防御+%.1f%%_法防+%.1f%%", curPct, curPct, curPct, curPct, curPct),
			"*0全身十三星宿武魂共同提升至一定境界后，可激活并逐步强化武魂套装效果，全方位增幅角色攻防与生命。",
		}
		return "套装说明", strings.Join(lines, "_")
	case wuhunSubViewStarInfo:
		lines := []string{
			"*9【武魂升级】",
			"*0消耗银两可对星宿武魂逐级淬炼，每次成功提升 1 级，对应部位穿戴的装备将获得更强的属性增幅。",
			"*0武魂境界越高，淬炼难度与消耗越高；高阶淬炼失败时存在等级回落风险，部分境界节点受星宿庇护，不会跌破当前节点。",
		}
		return "升星说明", strings.Join(lines, "_")
	case wuhunSubViewSoulInfo:
		var bonus CombatStats
		if ms != nil {
			bonus = ComputeWuhunEquipmentBonus(equip, ms.SlotStars)
		}
		lines := []string{
			"*9【十三星宿部位与品阶】",
			"*0武魂每提升 1 级，对应栏位已穿戴装备的属性将额外获得提升。",
			"*0随着等级提升，武魂将依次显现 *0凡品(白)_*3良品(绿)_*4上品(蓝)_*7精品(紫)_*5仙品(橙) *0五重品阶。",
			"*9当前穿戴装备武魂增幅：*3" + formatWuhunStatPairs(bonus),
		}
		return "武魂说明", strings.Join(lines, "_")
	default:
		lines := []string{
			"*9【武魂激活与培养指南】",
			"*0选中任意星宿槽位并点击【升级】，消耗银两即可开启该星宿武魂的淬炼与部位增幅。",
			"*0均衡提升全身十三星宿武魂，达成境界共鸣即可激活强力武魂套装。",
		}
		return "激活说明", strings.Join(lines, "_")
	}
}

func (s *GameSession) sendWuhunNotice(msg string) {
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
}

func (s *GameSession) sendWuhunText(widgetID int32, text string) {
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(widgetID)
	pkt.AddShort(1)
	pkt.AddString(text)
	_ = s.SendPacket(pkt)
}

// OpenWuhunPanel 打开人物武魂界面（Form 365，菜单 365099）
func (s *GameSession) OpenWuhunPanel() bool {
	return s.openWuhunPanel(true)
}

func (s *GameSession) openWuhunPanel(resetSilverConfirm bool) bool {
	if s == nil || s.player == nil {
		return false
	}

	if resetSilverConfirm || !s.wuhunUI.pageOpen {
		s.wuhunUI.silverConfirmState = wuhunSilverUnconfirmed
	}
	s.closeMutuallyExclusivePanels()
	s.wuhunUI.pageOpen = true
	s.wuhunUI.subView = wuhunSubViewMain
	if s.wuhunUI.selectedSlot < 0 || s.wuhunUI.selectedSlot >= WuhunSlotCount {
		s.wuhunUI.selectedSlot = 0
	}

	s.player.EnsureMartialSoul()

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(WuhunFormID)
	_ = s.SendPacket(closeOld)

	uiBytes := BuildWuhunMainUI(s.wuhunUI.selectedSlot)
	zipBytes := ZipStoredBytes("365.ui", uiBytes)

	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(WuhunFormID)
	openPkt.AddByte(1)
	openPkt.AddString(wuhunSlotPopupMenuSpec)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(wuhunMainFlagsPacket())
	s.refreshWuhunMainInPlace()
	return true
}

func (s *GameSession) refreshWuhunMainInPlace() {
	if s.player == nil {
		return
	}
	ms := s.player.EnsureMartialSoul()
	if s.wuhunUI.selectedSlot < 0 || s.wuhunUI.selectedSlot >= WuhunSlotCount {
		s.wuhunUI.selectedSlot = 0
	}

	s.sendWuhunText(WuhunFormBase, "人物武魂_@操作_@返回")
	s.sendWuhunText(WuhunAvatarWidget, "^0@0@0@1")

	for i := 0; i < WuhunSlotCount; i++ {
		s.sendWuhunText(WuhunSlotTableBase+int32(i), WuhunSlotCellSpec(i, ms.SlotStars[i]))
	}

	s.refreshWuhunSummaryLabels(ms)
}

func (s *GameSession) refreshWuhunSummaryLabels(ms *MartialSoul) {
	if ms == nil {
		return
	}
	selDef := WuhunSlotDefs[s.wuhunUI.selectedSlot]
	selLevel := ms.SlotStars[s.wuhunUI.selectedSlot]
	_, _, colorDigit := WuhunQualityTier(selLevel)
	nameLine := fmt.Sprintf("%c名称:%s%d星", colorDigit, selDef.StarName, selLevel)
	s.sendWuhunText(WuhunNameLabel, nameLine)

	setTier := WuhunSetTier(ms.SlotStars)
	setLine := "9当前套装:未激活"
	if setTier >= WuhunSetStep {
		setLine = fmt.Sprintf("9当前套装:%d星", setTier)
	}
	s.sendWuhunText(WuhunSetLabel, setLine)
}

func (s *GameSession) openWuhunExplanationSubPage(subView int) {
	if s.player == nil {
		return
	}
	s.clearSilverFallbackConfirm()
	s.wuhunUI.subView = subView
	title, bodyText := wuhunExplanationContent(subView, s.player)

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(WuhunFormID)
	_ = s.SendPacket(closeOld)

	zipBytes := ZipStoredBytes("365.ui", BuildWuhunSubPageUI(bodyText))
	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(WuhunFormID)
	openPkt.AddByte(0)
	_ = s.SendPacket(openPkt)

	s.sendWuhunText(WuhunFormBase, title+"_@_@返回")
}

func (s *GameSession) openWuhunSlotDetailSubPage(slotIdx int) {
	if s.player == nil || slotIdx < 0 || slotIdx >= WuhunSlotCount {
		return
	}
	s.clearSilverFallbackConfirm()
	ms := s.player.EnsureMartialSoul()
	s.wuhunUI.selectedSlot = slotIdx
	s.wuhunUI.subView = wuhunSubViewSlotDetail

	def := WuhunSlotDefs[slotIdx]
	level := ms.SlotStars[slotIdx]
	_, _, colorDigit := WuhunQualityTier(level)
	curBonus := WuhunSlotEquipmentBonus(s.player.Equipment, slotIdx, level)
	equipped := s.player.Equipment.GetSlotItem(def.EquipSlot)

	equipDesc := "未穿戴对应部位装备"
	if equipped != nil {
		equipDesc = fmt.Sprintf("%s (+%d%%)", equipped.Name, level)
	}

	var statusLine string
	if level < WuhunMaxLevel {
		cost := WuhunUpgradeCostSilver(level)
		statusLine = fmt.Sprintf("*9升级消耗：*6%d（优先扣储备金）", cost)
	} else {
		statusLine = "*9状态：*5已臻化境"
	}

	bodyText := strings.Join([]string{
		fmt.Sprintf("*9星宿武魂：*%c%s%d星（%s）", colorDigit, def.StarName, level, def.PartName),
		fmt.Sprintf("*9对应装备：*0%s", equipDesc),
		"*9当前装备增幅：*3" + formatWuhunStatPairs(curBonus),
		statusLine,
		fmt.Sprintf("*9当前储备金：*0%d", s.player.GetReserveCoins()),
		fmt.Sprintf("*9当前银两：*0%d 两", s.player.GetSilver()),
	}, "_")

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(WuhunFormID)
	_ = s.SendPacket(closeOld)

	zipBytes := ZipStoredBytes("365.ui", BuildWuhunSubPageUI(bodyText))
	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(WuhunFormID)
	openPkt.AddByte(0)
	_ = s.SendPacket(openPkt)

	s.sendWuhunText(WuhunFormBase, fmt.Sprintf("%s武魂_@_@返回", def.StarName))
}

func (s *GameSession) closeWuhunPanel() {
	s.wuhunUI.close()
	s.wuhunUI.silverConfirmState = wuhunSilverUnconfirmed
	s.clearSilverFallbackConfirm()
	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(5)
	closePkt.AddInt(WuhunFormID)
	_ = s.SendPacket(closePkt)
}

func (s *GameSession) performWuhunUpgrade(slotIdx int, reopenDetail bool) {
	if slotIdx < 0 || slotIdx >= WuhunSlotCount {
		s.sendWuhunNotice(fmt.Sprintf("无效的武魂槽位: %d", slotIdx))
		return
	}
	allowFallback := s.wuhunUI.silverConfirmState != wuhunSilverUnconfirmed

	res, usedReserve, usedSilver, needConfirm, err := s.player.UpgradeWuhunSlotWithRollConfirm(slotIdx, rollWuhunChance(), rollWuhunChance(), allowFallback)
	if needConfirm {
		curReserve := s.player.GetReserveCoins()
		if curReserve < 0 {
			curReserve = 0
		}
		needSilver := res.CostSilver - curReserve
		if needSilver < 0 {
			needSilver = 0
		}
		s.wuhunUI.silverConfirmState = wuhunSilverWarned
		var msg string
		if curReserve > 0 {
			msg = fmt.Sprintf("储备金不足（需 %d，当前仅有 %d），再次点击升级%s武魂将使用 %d 储备金与 %d 银两替代抵扣，退出武魂页面前不再重复提示！", res.CostSilver, curReserve, res.Slot.StarName, curReserve, needSilver)
		} else {
			msg = fmt.Sprintf("储备金不足（需 %d，当前储备金为 0），再次点击升级%s武魂将直接使用 %d 银两替代抵扣，退出武魂页面前不再重复提示！", res.CostSilver, res.Slot.StarName, needSilver)
		}
		s.sendWuhunNotice(msg)
		if !reopenDetail {
			s.refreshWuhunMainInPlace()
		}
		return
	}
	if err != nil {
		s.sendWuhunNotice(err.Error())
		if !reopenDetail {
			s.refreshWuhunMainInPlace()
		}
		return
	}
	if usedSilver > 0 || allowFallback {
		s.wuhunUI.silverConfirmState = wuhunSilverApproved
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()

	costDesc := formatCoinSpendDesc(usedReserve, usedSilver)
	var msg string
	switch {
	case res.Succeeded:
		msg = fmt.Sprintf("%s武魂(%s)升级成功！%s，当前 %d 星", res.Slot.StarName, res.Slot.PartName, costDesc, res.NewLevel)
	case res.Dropped == 0:
		msg = fmt.Sprintf("%s武魂(%s)升级失败，%s，当前仍为 %d 星", res.Slot.StarName, res.Slot.PartName, costDesc, res.NewLevel)
	default:
		msg = fmt.Sprintf("%s武魂(%s)升级失败，%s，武魂回落至 %d 星", res.Slot.StarName, res.Slot.PartName, costDesc, res.NewLevel)
	}
	s.sendWuhunNotice(msg)

	if reopenDetail {
		s.openWuhunSlotDetailSubPage(slotIdx)
		return
	}
	s.refreshWuhunMainInPlace()
}

func (s *GameSession) performWuhunUpgradeBatch(slotIdx int, times int) {
	if slotIdx < 0 || slotIdx >= WuhunSlotCount {
		s.sendWuhunNotice(fmt.Sprintf("无效的武魂槽位: %d", slotIdx))
		return
	}
	if times <= 0 {
		return
	}

	ms := s.player.EnsureMartialSoul()
	def := WuhunSlotDefs[slotIdx]
	startLevel := ms.SlotStars[slotIdx]
	allowFallback := s.wuhunUI.silverConfirmState != wuhunSilverUnconfirmed

	var (
		attemptsDone     int
		successCount     int
		failCount        int
		totalReserve     int64
		totalSilver      int64
		stoppedByConfirm bool
		stoppedByMax     bool
		stoppedByFunds   bool
	)

	for i := 0; i < times; i++ {
		res, usedRes, usedSil, needConfirm, err := s.player.UpgradeWuhunSlotWithRollConfirm(slotIdx, rollWuhunChance(), rollWuhunChance(), allowFallback)
		if needConfirm {
			curReserve := s.player.GetReserveCoins()
			if curReserve < 0 {
				curReserve = 0
			}
			needSilver := res.CostSilver - curReserve
			if needSilver < 0 {
				needSilver = 0
			}
			s.wuhunUI.silverConfirmState = wuhunSilverWarned
			if attemptsDone == 0 {
				var msg string
				if curReserve > 0 {
					msg = fmt.Sprintf("储备金不足（需 %d，当前仅有 %d），再次点击连升10级%s武魂将使用 %d 储备金与 %d 银两替代抵扣，退出武魂页面前不再重复提示！", res.CostSilver, curReserve, def.StarName, curReserve, needSilver)
				} else {
					msg = fmt.Sprintf("储备金不足（需 %d，当前储备金为 0），再次点击连升10级%s武魂将直接使用 %d 银两替代抵扣，退出武魂页面前不再重复提示！", res.CostSilver, def.StarName, needSilver)
				}
				s.sendWuhunNotice(msg)
				s.refreshWuhunMainInPlace()
				return
			}
			stoppedByConfirm = true
			break
		}
		if err != nil {
			if attemptsDone == 0 {
				s.sendWuhunNotice(err.Error())
				s.refreshWuhunMainInPlace()
				return
			}
			if ms.SlotStars[slotIdx] >= WuhunMaxLevel {
				stoppedByMax = true
			} else {
				stoppedByFunds = true
			}
			break
		}

		attemptsDone++
		totalReserve += usedRes
		totalSilver += usedSil
		if usedSil > 0 {
			s.wuhunUI.silverConfirmState = wuhunSilverApproved
		}
		if res.Succeeded {
			successCount++
		} else {
			failCount++
		}
		if res.NewLevel >= WuhunMaxLevel {
			stoppedByMax = true
			break
		}
	}

	if attemptsDone == 0 {
		s.refreshWuhunMainInPlace()
		return
	}
	if totalSilver > 0 || allowFallback {
		s.wuhunUI.silverConfirmState = wuhunSilverApproved
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.refreshWuhunMainInPlace()

	finalLevel := ms.SlotStars[slotIdx]
	costDesc := formatCoinSpendDesc(totalReserve, totalSilver)
	msg := fmt.Sprintf("%s武魂(%s)连升%d次结束：成功 %d 次，失败 %d 次，%d 星 -> %d 星（%s）",
		def.StarName, def.PartName, attemptsDone, successCount, failCount, startLevel, finalLevel, costDesc)
	switch {
	case stoppedByMax:
		msg += "，已达满级上限"
	case stoppedByConfirm:
		msg += "，储备金不足，再次点击【连升10级】将使用银两补足！"
	case stoppedByFunds:
		msg += "，资金不足已中止剩余强化"
	}
	s.sendWuhunNotice(msg)
}

func (s *GameSession) handleWuhunUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}

	if subCmd == 5 {
		s.wuhunUI.close()
		s.wuhunUI.silverConfirmState = wuhunSilverUnconfirmed
		s.clearSilverFallbackConfirm()
		return
	}

	if resourceID == WuhunSoftRight {
		if s.wuhunUI.subView != wuhunSubViewMain {
			s.openWuhunPanel(false)
			return
		}
		s.closeWuhunPanel()
		return
	}

	if resourceID >= WuhunSlotTableBase && resourceID < WuhunSlotTableBase+WuhunSlotCount {
		slotIdx := int(resourceID - WuhunSlotTableBase)
		if len(pkt.Elements) >= 4 {
			if slotExtra, ok := pkt.GetInteger(3); ok && slotExtra >= 0 && slotExtra < WuhunSlotCount {
				slotIdx = int(slotExtra)
			}
		}
		s.wuhunUI.selectedSlot = slotIdx

		menuAction := int32(0)
		if len(pkt.Elements) >= 7 {
			if actVal, ok := pkt.GetInteger(6); ok {
				menuAction = int32(actVal)
			}
		}

		switch menuAction {
		case 1:
			s.performWuhunUpgrade(slotIdx, false)
		case 2:
			s.openWuhunSlotDetailSubPage(slotIdx)
		case 3:
			s.performWuhunUpgradeBatch(slotIdx, WuhunBatchUpgradeCount)
		default:
			s.clearSilverFallbackConfirm()
			ms := s.player.EnsureMartialSoul()
			s.refreshWuhunSummaryLabels(ms)
		}
		return
	}

	switch resourceID {
	case WuhunBtnSetInfo:
		s.openWuhunExplanationSubPage(wuhunSubViewSetInfo)
	case WuhunBtnStarInfo:
		s.openWuhunExplanationSubPage(wuhunSubViewStarInfo)
	case WuhunBtnSoulInfo:
		s.openWuhunExplanationSubPage(wuhunSubViewSoulInfo)
	case WuhunBtnActivateInfo:
		s.openWuhunExplanationSubPage(wuhunSubViewActInfo)
	}
}
