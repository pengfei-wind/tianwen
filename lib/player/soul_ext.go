package player

import (
	"fmt"
	"math/rand"

	"tw_wind/lib/mohun"
	"tw_wind/lib/skill"
	"tw_wind/lib/wuhun"
)

func init() {
	mohun.NextInstanceIDFunc = NextItemInstanceID
}

// 武魂系统常量与类型重导出，底层实现位于 lib/wuhun
const (
	WuhunSlotCount                 = wuhun.SlotCount
	WuhunMaxLevel            int16 = wuhun.MaxLevel
	WuhunBaseCostSilver      int64 = wuhun.BaseCostSilver
	WuhunCostGrowth                = wuhun.CostGrowth
	WuhunSafeSuccessMaxLevel int16 = wuhun.SafeSuccessMaxLevel
	WuhunProtectStep         int16 = wuhun.ProtectStep
	WuhunSetStep             int16 = wuhun.SetStep
	WuhunBatchUpgradeCount         = wuhun.BatchUpgradeCount
)

// WuhunUpgradeRollFunc 武魂强化随机钩子（默认 rand.Intn(100)），测试用
var WuhunUpgradeRollFunc func() int

// RollWuhunChance 返回一次武魂强化的 0~99 随机值
func RollWuhunChance() int {
	if WuhunUpgradeRollFunc != nil {
		return WuhunUpgradeRollFunc()
	}
	return wuhun.RollChance()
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

// WuhunSlotDefs 13 个星宿武魂槽位定义
var WuhunSlotDefs = func() [WuhunSlotCount]WuhunSlotDef {
	var out [WuhunSlotCount]WuhunSlotDef
	for i, d := range wuhun.SlotDefs {
		out[i] = WuhunSlotDef{
			SlotIndex:     d.SlotIndex,
			PartName:      d.PartName,
			StarName:      d.StarName,
			EquipSlot:     EquipSlot(d.EquipSlot),
			ClientProtoID: d.ClientProtoID,
			PosX:          d.PosX,
			PosY:          d.PosY,
		}
	}
	return out
}()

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

// ToWuhunStatVector 将 CombatStats 转为武魂计算向量
func ToWuhunStatVector(c CombatStats) wuhun.StatVector {
	return toWuhunStatVector(c)
}

func toWuhunStatVector(c CombatStats) wuhun.StatVector {
	return wuhun.StatVector{
		MaxHP:         c.MaxHP,
		MaxMP:         c.MaxMP,
		PhysAtk:       c.PhysAtk,
		MagAtk:        c.MagAtk,
		PhysDef:       c.PhysDef,
		MagDef:        c.MagDef,
		Speed:         c.Speed,
		Hit:           c.Hit,
		Dodge:         c.Dodge,
		PhysCrit:      c.PhysCrit,
		MagCrit:       c.MagCrit,
		LightningCrit: c.LightningCrit,
		WindCrit:      c.WindCrit,
		FireCrit:      c.FireCrit,
		WaterCrit:     c.WaterCrit,
		EarthCrit:     c.EarthCrit,
		MaxHPPercent:  c.MaxHPPercent,
		MaxMPPercent:  c.MaxMPPercent,
	}
}

func fromWuhunStatVector(v wuhun.StatVector) CombatStats {
	return CombatStats{
		MaxHP:         v.MaxHP,
		MaxMP:         v.MaxMP,
		PhysAtk:       v.PhysAtk,
		MagAtk:        v.MagAtk,
		PhysDef:       v.PhysDef,
		MagDef:        v.MagDef,
		Speed:         v.Speed,
		Hit:           v.Hit,
		Dodge:         v.Dodge,
		PhysCrit:      v.PhysCrit,
		MagCrit:       v.MagCrit,
		LightningCrit: v.LightningCrit,
		WindCrit:      v.WindCrit,
		FireCrit:      v.FireCrit,
		WaterCrit:     v.WaterCrit,
		EarthCrit:     v.EarthCrit,
		MaxHPPercent:  v.MaxHPPercent,
		MaxMPPercent:  v.MaxMPPercent,
	}
}

// WuhunQualityTier 按武魂等级返回品质、品阶名和文本色号
func WuhunQualityTier(level int16) (quality int8, tierName string, colorDigit byte) {
	return wuhun.QualityTier(level)
}

// WuhunGlowCode 返回图标边框流光编码
func WuhunGlowCode(level int16) int {
	return wuhun.GlowCode(level)
}

// WuhunSlotCellSpec 生成武魂表格单元格渲染串
func WuhunSlotCellSpec(slotIdx int, level int16) string {
	return wuhun.SlotCellSpec(slotIdx, level)
}

// WuhunSlotEquipmentBonus 计算单个武魂槽位对对应穿戴装备的属性加成
func WuhunSlotEquipmentBonus(equip *Inventory, slot int, level int16) CombatStats {
	if equip == nil || slot < 0 || slot >= WuhunSlotCount || level <= 0 {
		return CombatStats{}
	}
	item := equip.GetSlotItem(WuhunSlotDefs[slot].EquipSlot)
	if item == nil {
		return CombatStats{}
	}
	return fromWuhunStatVector(wuhun.SlotBonusFromStats(toWuhunStatVector(item.GetTotalStats()), level))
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

// WuhunSetTier 返回十三件武魂全部达成后的套装档位
func WuhunSetTier(slotLevels []int16) int16 {
	return wuhun.SetTier(slotLevels)
}

// WuhunSetBonusPercent 返回武魂套装档位对五项主属性的增幅百分比
func WuhunSetBonusPercent(setTier int16) float64 {
	return wuhun.SetBonusPercent(setTier)
}

// ApplyWuhunSetBonus 将武魂套装百分比加成应用到五项主属性
func ApplyWuhunSetBonus(stats *CombatStats, setTier int16) {
	if stats == nil || setTier < WuhunSetStep {
		return
	}
	v := toWuhunStatVector(*stats)
	wuhun.ApplySetBonus(&v, setTier)
	stats.PhysAtk = v.PhysAtk
	stats.MagAtk = v.MagAtk
	stats.MaxHP = v.MaxHP
	stats.PhysDef = v.PhysDef
	stats.MagDef = v.MagDef
}

// WuhunUpgradeCostSilver 返回武魂升到下一级的银两消耗
func WuhunUpgradeCostSilver(curLevel int16) int64 {
	return wuhun.UpgradeCostSilver(curLevel)
}

// WuhunUpgradeSuccessRate 返回武魂升级成功率
func WuhunUpgradeSuccessRate(curLevel int16) int {
	return wuhun.UpgradeSuccessRate(curLevel)
}

// WuhunProtectFloor 返回当前等级每 5 级的保护下限
func WuhunProtectFloor(curLevel int16) int16 {
	return wuhun.ProtectFloor(curLevel)
}

// WuhunRollFailureDrop 根据随机值决定失败掉级数
func WuhunRollFailureDrop(roll int) int16 {
	return wuhun.RollFailureDrop(roll)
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

	wRes := wuhun.ResolveUpgradeRoll(slot, ms.SlotStars, cost, successRoll, dropRoll)
	res = WuhunUpgradeResult{
		Slot:        def,
		OldLevel:    wRes.OldLevel,
		NewLevel:    wRes.NewLevel,
		Dropped:     wRes.Dropped,
		CostSilver:  wRes.CostSilver,
		SuccessRate: wRes.SuccessRate,
		Succeeded:   wRes.Succeeded,
		Protected:   wRes.Protected,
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
	return p.UpgradeWuhunSlotWithRoll(slot, RollWuhunChance(), RollWuhunChance())
}

// 魔魂系统常量、类型别名与玩家操作方法，底层实现位于 lib/mohun
const (
	MohunEquipSlotCount         = mohun.EquipSlotCount
	MohunBagCols                = mohun.BagCols
	MohunHuntBagRows            = mohun.HuntBagRows
	MohunHuntBagCapacity        = mohun.HuntBagCapacity
	MohunExPageSize             = mohun.ExPageSize
	MohunHuntBatchCount         = mohun.HuntBatchCount
	MohunHuntRollBase           = mohun.HuntRollBase
	MohunMaxExpandCount   int8  = mohun.MaxExpandCount
	MohunMaxLevel         int16 = mohun.MaxLevel
	MohunFragMaxStack     int32 = mohun.FragMaxStack
	MohunKindExpPill      int32 = mohun.KindExpPill
	MohunExpPillValue     int32 = mohun.ExpPillValue
	MohunImmortalLv1UpExp int32 = mohun.ImmortalLv1UpExp
	MohunImmortalBaseSell int32 = mohun.ImmortalBaseSell
	MohunExCostExquisite  int32 = mohun.ExCostExquisite
	MohunExCostImmortal   int32 = mohun.ExCostImmortal
	MohunExCostExpPill    int32 = mohun.ExCostExpPill
)

type (
	MohunKindDef         = mohun.KindDef
	MohunOrb             = mohun.Orb
	MohunSystem          = mohun.System
	MohunHuntBatchResult = mohun.HuntBatchResult
	MohunExchangeEntry   = mohun.ExchangeEntry
)

var (
	MohunKinds              = mohun.Kinds
	MohunFragmentProtoID    = mohun.FragmentProtoID
	MohunExpPillProtoID     = mohun.ExpPillProtoID
	MohunHuntTierCosts      = mohun.HuntTierCosts
	MohunHuntPortraitIDs    = mohun.HuntPortraitIDs
	MohunExpandCrystalCosts = mohun.ExpandCrystalCosts
	MohunImmortalUpgradeExp = mohun.ImmortalUpgradeExp
)

func mohunStatBonusToCombat(b mohun.StatBonus) CombatStats {
	return CombatStats{
		MaxHP:            b.MaxHP,
		PhysAtk:          b.PhysAtk,
		MagAtk:           b.MagAtk,
		PhysDef:          b.PhysDef,
		MagDef:           b.MagDef,
		PhysDamageReduce: b.PhysDamageReduce,
		MagDamageReduce:  b.MagDamageReduce,
		PhysCrit:         b.PhysCrit,
		MagCrit:          b.MagCrit,
		PhysCritResist:   b.PhysCritResist,
		MagCritResist:    b.MagCritResist,
		PhysFlatDamage:   b.PhysFlatDamage,
		MagFlatDamage:    b.MagFlatDamage,
	}
}

// ComputeMohunEquippedBonus 汇总人物已佩戴六颗魔魂的属性加成
func ComputeMohunEquippedBonus(ms *MohunSystem) CombatStats {
	return mohunStatBonusToCombat(mohun.ComputeEquippedBonus(ms))
}

// ComputePetMohunEquippedBonus 汇总宠物已佩戴六颗魔魂的属性加成
func ComputePetMohunEquippedBonus(ms *MohunSystem) CombatStats {
	return mohunStatBonusToCombat(mohun.ComputePetEquippedBonus(ms))
}

// EnsureMohun 初始化魔魂系统并规范化旧存档魔魂名称
func (p *Player) EnsureMohun() *MohunSystem {
	if p == nil {
		return nil
	}
	if p.Mohun == nil {
		p.Mohun = &MohunSystem{}
	}
	p.Mohun.Normalize()
	return p.Mohun
}

func (p *Player) MohunBagCapacity() int {
	return p.EnsureMohun().BagCapacity()
}

func (p *Player) MohunUsedBagSlots() int {
	return p.EnsureMohun().UsedBagSlots()
}

func (p *Player) MohunHuntBagUsedSlots() int {
	return p.EnsureMohun().HuntBagUsedSlots()
}

func (p *Player) ExpandMohunBag() (int, int32, error) {
	ms := p.EnsureMohun()
	if ms.ExpandCount >= MohunMaxExpandCount {
		return ms.BagCapacity(), 0, fmt.Errorf("魔魂背包已达 %d 格最大上限", ms.BagCapacity())
	}
	cost := MohunExpandCrystalCosts[ms.ExpandCount]
	if !p.DeductCrystals(cost) {
		return ms.BagCapacity(), 0, fmt.Errorf("仙晶不足，扩容魔魂背包需要 %d 仙晶（当前 %d 仙晶）", cost, p.GetCrystals())
	}
	ms.ExpandCount++
	return ms.BagCapacity(), cost, nil
}

func (p *Player) EquipMohunOrb(tab int, instanceID int64) (*MohunOrb, int, error) {
	orb, slot, err := p.EnsureMohun().EquipOrb(tab, instanceID)
	if err != nil {
		return nil, slot, err
	}
	if tab == mohun.TabPlayerIdx {
		p.RecalculateStats()
	} else {
		p.RecalculatePetStats()
	}
	return orb, slot, nil
}

func (p *Player) UnequipMohunSlot(tab int, slot int) (*MohunOrb, error) {
	orb, err := p.EnsureMohun().UnequipSlot(tab, slot)
	if err != nil {
		return nil, err
	}
	if tab == mohun.TabPlayerIdx {
		p.RecalculateStats()
	} else {
		p.RecalculatePetStats()
	}
	return orb, nil
}

func (p *Player) UpgradeMohun(tab int, equipped bool, slotOrID int64) (*MohunOrb, int32, error) {
	target, needExp, err := p.EnsureMohun().UpgradeOrb(tab, equipped, slotOrID)
	if err != nil {
		return target, 0, err
	}
	if equipped {
		if tab == mohun.TabPlayerIdx {
			p.RecalculateStats()
		} else {
			p.RecalculatePetStats()
		}
	}
	return target, needExp, nil
}

func (p *Player) SellMohunOrb(instanceID int64) (*MohunOrb, int32, int32, error) {
	return p.EnsureMohun().SellOrb(instanceID)
}

func (p *Player) SellMohunFromHuntBag(instanceID int64) (*MohunOrb, int32, int32, error) {
	return p.EnsureMohun().SellFromHuntBag(instanceID)
}

func (p *Player) SellAllLowQualityMohun() (int, int32) {
	return p.EnsureMohun().SellAllLowQuality()
}

func (p *Player) SellAllHuntBag() (int, int32, int32, bool) {
	return p.EnsureMohun().SellAllHuntBag()
}

func (p *Player) SellAllLowQualityHuntBag() (int, int32) {
	soldCount, totalExp, _, _ := p.SellAllHuntBag()
	return soldCount, totalExp
}

func (p *Player) ExtractHuntFragments(amount int32) (int32, error) {
	return p.EnsureMohun().ExtractHuntFragments(amount)
}

func (p *Player) ExtractMohunFromHuntBag(instanceID int64) (*MohunOrb, error) {
	return p.EnsureMohun().ExtractFromHuntBag(instanceID)
}

func (p *Player) ExtractAllFromHuntBag() (int, int32, int, error) {
	return p.EnsureMohun().ExtractAllFromHuntBag()
}

func (p *Player) ExtractAllMohunFromHuntBag() (int, int, error) {
	extractedOrbs, _, remainingOrbs, err := p.ExtractAllFromHuntBag()
	return extractedOrbs, remainingOrbs, err
}

func (p *Player) SortMohunBag() {
	p.EnsureMohun().SortBag()
}

func (p *Player) HuntMohunTierWithPayment(tier int, roll int, fragRoll int, allowCrystal bool) (orb *MohunOrb, frags int32, tbCost int32, crystalCost int32, err error) {
	if p == nil || tier < 0 || tier >= len(MohunHuntTierCosts) {
		return nil, 0, 0, 0, fmt.Errorf("无效的猎魔档位")
	}
	ms := p.EnsureMohun()
	if ms.HuntBagUsedSlots() >= MohunHuntBagCapacity {
		return nil, 0, 0, 0, fmt.Errorf("猎魔临时背包已满（%d格），请先提取到主背包或全部卖出", MohunHuntBagCapacity)
	}
	cost := MohunHuntTierCosts[tier]
	tb := p.GetTongBao()
	if tb >= cost {
		p.DeductTongBao(cost)
		tbCost = cost
	} else if !allowCrystal {
		return nil, 0, 0, 0, fmt.Errorf("通宝不足，本次猎魔需要 %d 通宝（当前 %d）", cost, tb)
	} else {
		needCrystals := cost - tb
		if p.GetCrystals() < needCrystals {
			return nil, 0, 0, 0, fmt.Errorf("仙晶不足，本次猎魔需要 %d 仙晶（当前 %d）", needCrystals, p.GetCrystals())
		}
		if tb > 0 {
			p.DeductTongBao(tb)
			tbCost = tb
		}
		p.DeductCrystals(needCrystals)
		crystalCost = needCrystals
	}

	orb, frags = ms.RollHuntOutcome(tier, roll, fragRoll)
	return orb, frags, tbCost, crystalCost, nil
}

func (p *Player) HuntMohunTierWithRoll(tier int, roll int, fragRoll int) (*MohunOrb, int32, int32, error) {
	orb, frags, tbCost, crystalCost, err := p.HuntMohunTierWithPayment(tier, roll, fragRoll, true)
	return orb, frags, tbCost + crystalCost, err
}

func (p *Player) HuntMohunTier(tier int) (*MohunOrb, int32, int32, error) {
	return p.HuntMohunTierWithRoll(tier, rand.Intn(MohunHuntRollBase), rand.Intn(100))
}

func (p *Player) HuntMohunTierBatchWithPayment(tier int, rolls [][2]int, allowCrystal bool) (*MohunHuntBatchResult, error) {
	if len(rolls) == 0 {
		return nil, fmt.Errorf("无效的猎魔次数")
	}
	res := &MohunHuntBatchResult{}
	for i, pair := range rolls {
		orb, frags, tbCost, crystalCost, err := p.HuntMohunTierWithPayment(tier, pair[0], pair[1], allowCrystal)
		if err != nil {
			if i == 0 {
				return nil, err
			}
			res.StoppedNote = err.Error()
			break
		}
		res.RollsDone++
		res.TongBaoCost += tbCost
		res.CrystalCost += crystalCost
		res.TotalCost += tbCost + crystalCost
		res.TotalFrags += frags
		if orb != nil {
			if orb.IsExpPill() {
				res.PillCount++
			} else {
				res.Orbs = append(res.Orbs, orb)
			}
		}
	}
	return res, nil
}

func (p *Player) HuntMohunTierBatchWithRolls(tier int, rolls [][2]int) (*MohunHuntBatchResult, error) {
	return p.HuntMohunTierBatchWithPayment(tier, rolls, true)
}

func (p *Player) HuntMohunTierBatchPayment(tier int, count int, allowCrystal bool) (*MohunHuntBatchResult, error) {
	if count <= 0 {
		return nil, fmt.Errorf("无效的猎魔次数")
	}
	return p.HuntMohunTierBatchWithPayment(tier, mohun.RandomHuntRolls(count), allowCrystal)
}

func (p *Player) HuntMohunTierBatch(tier int, count int) (*MohunHuntBatchResult, error) {
	return p.HuntMohunTierBatchPayment(tier, count, true)
}

func (p *Player) ExchangeMohunFromFragments(quality int8, kindIdx int) (*MohunOrb, int32, error) {
	return p.EnsureMohun().ExchangeFromFragments(quality, kindIdx)
}

func (p *Player) ExchangeMohunExpPillFromFragments() (*MohunOrb, int32, error) {
	return p.EnsureMohun().ExchangeExpPillFromFragments()
}

func (p *Player) ExchangeMohunByCatalogIndex(catalogIdx int) (*MohunOrb, int32, error) {
	return p.EnsureMohun().ExchangeByCatalogIndex(catalogIdx)
}

// 快捷栏与初始门派技能类型重导出
const ShortcutSlotCount = skill.ShortcutSlotCount

type ShortcutSlot = skill.ShortcutSlot

func DefaultWorldShortcuts() []ShortcutSlot {
	return skill.DefaultWorldShortcuts()
}

func DefaultBattleShortcuts() []ShortcutSlot {
	return skill.DefaultBattleShortcuts()
}

// EnsureWorldShortcuts 确保角色持有完整的 12 格主界面快捷栏配置
func (p *Player) EnsureWorldShortcuts() []ShortcutSlot {
	if p == nil {
		return DefaultWorldShortcuts()
	}
	p.Config.WorldShortcuts = skill.NormalizeShortcutSlice(p.Config.WorldShortcuts, DefaultWorldShortcuts())
	return p.Config.WorldShortcuts
}

// EnsureBattleShortcuts 确保角色持有完整的 12 格战斗快捷栏配置
func (p *Player) EnsureBattleShortcuts() []ShortcutSlot {
	if p == nil {
		return DefaultBattleShortcuts()
	}
	p.Config.BattleShortcuts = skill.NormalizeShortcutSlice(p.Config.BattleShortcuts, DefaultBattleShortcuts())
	return p.Config.BattleShortcuts
}

// DefaultLearnedSkillsForSect 返回各门派基础初始技能
func DefaultLearnedSkillsForSect(sectCode int) []*LearnedSkill {
	templates := skill.DefaultTemplatesForSect(sectCode)
	out := make([]*LearnedSkill, 0, len(templates))
	for _, tpl := range templates {
		out = append(out, &LearnedSkill{
			SkillID:   tpl.SkillID,
			Name:      tpl.Name,
			Level:     tpl.Level,
			CostType:  tpl.CostType,
			CostValue: tpl.CostValue,
		})
	}
	return out
}
