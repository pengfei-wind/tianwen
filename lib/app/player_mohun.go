package app

import (
	"fmt"
	"math"
	"math/rand"
	"sort"

	"tw_wind/config"
)

const (
	MohunEquipSlotCount         = 6
	MohunBagCols                = 8
	MohunHuntBagRows            = 3
	MohunHuntBagCapacity        = MohunHuntBagRows * MohunBagCols
	MohunExPageSize             = 8
	MohunHuntBatchCount         = 10
	MohunHuntRollBase           = 1000
	MohunMaxExpandCount   int8  = 2
	MohunMaxLevel         int16 = 10
	MohunFragMaxStack     int32 = 99
	MohunKindExpPill      int32 = 100
	MohunExpPillValue     int32 = 500
	MohunImmortalLv1UpExp int32 = 2000
	MohunImmortalBaseSell int32 = 500
	MohunExCostExquisite  int32 = 200
	MohunExCostImmortal   int32 = 500
	MohunExCostExpPill    int32 = 50
	mohunTabPlayerIdx           = 0
	mohunTabPetIdx              = 1
)

// MohunKindDef 魔魂类型配置
type MohunKindDef struct {
	KindID         int32
	Name           string
	StatKey        string
	StatName       string
	ImmortalMaxVal int32
	IsPercent      bool
	AtlasXX        int
	FrameFF        int
}

// MohunOrb 单颗魔魂珠实例
type MohunOrb struct {
	InstanceID int64  `json:"instance_id"`
	KindID     int32  `json:"kind_id"`
	Name       string `json:"name"`
	Quality    int8   `json:"quality"`
	Level      int16  `json:"level"`
	Exp        int32  `json:"exp"`
}

// MohunSystem 角色与宠物的 6 槽魔魂、背包、猎魔背包、碎片与经验池
type MohunSystem struct {
	Equipped      [MohunEquipSlotCount]*MohunOrb `json:"equipped"`
	PetEquipped   [MohunEquipSlotCount]*MohunOrb `json:"pet_equipped"`
	Bag           []*MohunOrb                    `json:"bag"`
	HuntBag       []*MohunOrb                    `json:"hunt_bag"`
	Fragments     int32                          `json:"fragments"`
	HuntFragments int32                          `json:"hunt_fragments"`
	ExpPool       int32                          `json:"exp_pool"`
	ExpandCount   int8                           `json:"expand_count"`
}

// MohunKinds 11 种魔魂类型与 5XX1616 图集切片坐标（百分比属性按万分比存储）
var MohunKinds = []MohunKindDef{
	{KindID: 1, Name: "蚩尤之魂", StatKey: "phys_atk", StatName: "物攻", ImmortalMaxVal: 2000, AtlasXX: 87, FrameFF: 1},
	{KindID: 2, Name: "轩辕之魂", StatKey: "mag_atk", StatName: "法攻", ImmortalMaxVal: 2000, AtlasXX: 87, FrameFF: 2},
	{KindID: 3, Name: "伏羲之魂", StatKey: "phys_def", StatName: "物防", ImmortalMaxVal: 2000, AtlasXX: 87, FrameFF: 0},
	{KindID: 4, Name: "女娲之魂", StatKey: "mag_def", StatName: "法防", ImmortalMaxVal: 2000, AtlasXX: 87, FrameFF: 3},
	{KindID: 5, Name: "神农之魂", StatKey: "max_hp", StatName: "生命", ImmortalMaxVal: 4000, AtlasXX: 87, FrameFF: 4},
	{KindID: 6, Name: "夸父之魂", StatKey: "phys_block", StatName: "格挡", ImmortalMaxVal: 2000, IsPercent: true, AtlasXX: 87, FrameFF: 5},
	{KindID: 7, Name: "刑天之魂", StatKey: "crit", StatName: "暴击", ImmortalMaxVal: 2000, IsPercent: true, AtlasXX: 87, FrameFF: 6},
	{KindID: 8, Name: "玄女之魂", StatKey: "crit_resist", StatName: "免暴", ImmortalMaxVal: 2000, IsPercent: true, AtlasXX: 87, FrameFF: 29},
	{KindID: 9, Name: "帝俊之魂", StatKey: "phys_flat_dmg", StatName: "物理致伤", ImmortalMaxVal: 500, AtlasXX: 87, FrameFF: 8},
	{KindID: 10, Name: "后土之魂", StatKey: "mag_flat_dmg", StatName: "法术致伤", ImmortalMaxVal: 500, AtlasXX: 87, FrameFF: 9},
	{KindID: 11, Name: "烛龙之魂", StatKey: "mag_block", StatName: "法术格挡", ImmortalMaxVal: 2000, IsPercent: true, AtlasXX: 87, FrameFF: 7},
}

// MohunFragmentProtoID 魔魂碎片背包图标编号（5251616 图集第 8 帧无光效框）
var MohunFragmentProtoID = MohunClientProtoID(config.QualityCommon, 25, 8)

// MohunExpPillProtoID 魔魂经验丹背包图标编号（5311616 图集第 1 帧上品流光框）
var MohunExpPillProtoID = MohunClientProtoID(config.QualityFine, 31, 1)

// MohunHuntTierCosts 四档猎魔单次消耗通宝数
var MohunHuntTierCosts = [4]int32{5, 10, 20, 30}

// MohunHuntPortraitIDs 四档猎魔师头像资源号
var MohunHuntPortraitIDs = [4]int32{7220000, 7240000, 7260000, 7280000}

// MohunExpandCrystalCosts 魔魂背包扩容仙晶消耗（8->16 需 100，16->24 需 200）
var MohunExpandCrystalCosts = [MohunMaxExpandCount]int32{100, 200}

func FindMohunKind(kindID int32) (MohunKindDef, bool) {
	for _, k := range MohunKinds {
		if k.KindID == kindID {
			return k, true
		}
	}
	return MohunKindDef{}, false
}

// MohunClientProtoID 生成客户端 ba.java case 68 识别的魔魂图标编号（含品质流光框）
func MohunClientProtoID(quality int8, atlasXX, frameFF int) int32 {
	q := quality
	if q < config.QualityCommon {
		q = config.QualityCommon
	}
	if q > config.QualityImmortal {
		q = config.QualityImmortal
	}
	qDigit := uint32(4 + q)
	unsigned := uint32(2801000000) + qDigit*10000 + uint32(atlasXX)*100 + uint32(frameFF)
	return int32(unsigned)
}

func (o *MohunOrb) IsExpPill() bool {
	return o != nil && o.KindID == MohunKindExpPill
}

func (o *MohunOrb) ProtoID() int32 {
	if o == nil {
		return MohunFragmentProtoID
	}
	if o.IsExpPill() {
		return MohunExpPillProtoID
	}
	kind, ok := FindMohunKind(o.KindID)
	if !ok {
		return MohunFragmentProtoID
	}
	return MohunClientProtoID(o.Quality, kind.AtlasXX, kind.FrameFF)
}

// MohunQualityMultiplier 返回指定品阶相对仙品满值的缩放倍率（逐阶减半）
func MohunQualityMultiplier(quality int8) float64 {
	switch quality {
	case config.QualityImmortal:
		return 1.0
	case config.QualityExquisite:
		return 0.5
	case config.QualityFine:
		return 0.25
	case config.QualityGood:
		return 0.125
	default:
		return 0.0625
	}
}

func clampMohunQuality(quality int8) int8 {
	if quality < config.QualityCommon {
		return config.QualityCommon
	}
	if quality > config.QualityImmortal {
		return config.QualityImmortal
	}
	return quality
}

// MohunImmortalUpgradeExp 仙品魔魂 1~9 级升至下一级所需经验曲线
var MohunImmortalUpgradeExp = [MohunMaxLevel - 1]int32{
	2000, 4000, 8000, 16000, 28000, 44000, 66000, 94000, 128000,
}

// MohunExpRequiredForQuality 返回指定品阶魔魂升至下一级所需经验（按阶递减半）
func MohunExpRequiredForQuality(quality int8, level int16) int32 {
	if level < 1 {
		level = 1
	}
	if level >= MohunMaxLevel {
		return 0
	}
	q := clampMohunQuality(quality)
	shift := uint(config.QualityImmortal - q)
	return MohunImmortalUpgradeExp[level-1] >> shift
}

func MohunExpRequired(level int16) int32 {
	return MohunExpRequiredForQuality(config.QualityImmortal, level)
}

// MohunBaseSellExp 返回 1 级魔魂卖出基础经验（仙品 500、精品 250、上品 125、良品 62、凡品 31）
func MohunBaseSellExp(quality int8) int32 {
	q := clampMohunQuality(quality)
	return MohunImmortalBaseSell >> uint(config.QualityImmortal-q)
}

// MohunSellExp 返回卖出单颗魔魂可获得的经验（基础经验 + 已投入经验一半；经验丹固定 500）
func (o *MohunOrb) MohunSellExp() int32 {
	if o == nil {
		return 0
	}
	if o.IsExpPill() {
		return MohunExpPillValue
	}
	var invested int32
	for lvl := int16(1); lvl < o.Level && lvl < MohunMaxLevel; lvl++ {
		invested += MohunExpRequiredForQuality(o.Quality, lvl)
	}
	if o.Exp > 0 {
		invested += o.Exp
	}
	return MohunBaseSellExp(o.Quality) + invested/2
}

// MohunSellFragments 返回卖出魔魂产出的碎片数量（仅仙品 20、精品 5）
func MohunSellFragments(quality int8) int32 {
	switch quality {
	case config.QualityImmortal:
		return 20
	case config.QualityExquisite:
		return 5
	default:
		return 0
	}
}

func (o *MohunOrb) MohunSellFragments() int32 {
	if o == nil || o.IsExpPill() {
		return 0
	}
	return MohunSellFragments(o.Quality)
}

// StatValue 计算魔魂在当前品阶与等级下的主数值（百分比属性以万分比返回）
func (o *MohunOrb) StatValue() int32 {
	if o == nil {
		return 0
	}
	kind, ok := FindMohunKind(o.KindID)
	if !ok {
		return 0
	}
	lvl := o.Level
	if lvl < 1 {
		lvl = 1
	}
	if lvl > MohunMaxLevel {
		lvl = MohunMaxLevel
	}
	raw := float64(kind.ImmortalMaxVal) * MohunQualityMultiplier(o.Quality) * float64(lvl) / float64(MohunMaxLevel)
	return int32(math.Round(raw))
}

func (o *MohunOrb) ToCombatStats() CombatStats {
	if o == nil {
		return CombatStats{}
	}
	kind, ok := FindMohunKind(o.KindID)
	if !ok {
		return CombatStats{}
	}
	val := o.StatValue()
	switch kind.StatKey {
	case "phys_atk":
		return CombatStats{PhysAtk: val}
	case "mag_atk":
		return CombatStats{MagAtk: val}
	case "phys_def":
		return CombatStats{PhysDef: val}
	case "mag_def":
		return CombatStats{MagDef: val}
	case "max_hp":
		return CombatStats{MaxHP: val}
	case "phys_block":
		return CombatStats{PhysDamageReduce: int16(val)}
	case "crit":
		return CombatStats{PhysCrit: int16(val), MagCrit: int16(val)}
	case "crit_resist":
		return CombatStats{PhysCritResist: int16(val), MagCritResist: int16(val)}
	case "phys_flat_dmg":
		return CombatStats{PhysFlatDamage: val}
	case "mag_flat_dmg":
		return CombatStats{MagFlatDamage: val}
	case "mag_block":
		return CombatStats{MagDamageReduce: int16(val)}
	default:
		return CombatStats{}
	}
}

// ComputeMohunEquippedBonus 汇总人物已佩戴六颗魔魂的属性加成
func ComputeMohunEquippedBonus(ms *MohunSystem) CombatStats {
	if ms == nil {
		return CombatStats{}
	}
	var total CombatStats
	for _, orb := range ms.Equipped {
		if orb != nil {
			total.Add(orb.ToCombatStats())
		}
	}
	return total
}

// ComputePetMohunEquippedBonus 汇总宠物已佩戴六颗魔魂的属性加成，算法与人物魔魂保持一致
func ComputePetMohunEquippedBonus(ms *MohunSystem) CombatStats {
	if ms == nil {
		return CombatStats{}
	}
	var total CombatStats
	for _, orb := range ms.PetEquipped {
		if orb != nil {
			total.Add(orb.ToCombatStats())
		}
	}
	return total
}

func NewMohunExpPill() *MohunOrb {
	return &MohunOrb{
		InstanceID: NextItemInstanceID(),
		KindID:     MohunKindExpPill,
		Name:       "魔魂经验丹",
		Quality:    config.QualityFine,
		Level:      1,
	}
}

func NewMohunOrb(kindID int32, quality int8) *MohunOrb {
	kind, ok := FindMohunKind(kindID)
	if !ok {
		kind = MohunKinds[0]
	}
	q := clampMohunQuality(quality)
	return &MohunOrb{
		InstanceID: NextItemInstanceID(),
		KindID:     kind.KindID,
		Name:       kind.Name,
		Quality:    q,
		Level:      1,
	}
}

// EnsureMohun 初始化魔魂系统并规范化旧存档魔魂名称
func (p *Player) EnsureMohun() *MohunSystem {
	if p == nil {
		return nil
	}
	if p.Mohun == nil {
		p.Mohun = &MohunSystem{}
	}
	if p.Mohun.ExpandCount < 0 {
		p.Mohun.ExpandCount = 0
	} else if p.Mohun.ExpandCount > MohunMaxExpandCount {
		p.Mohun.ExpandCount = MohunMaxExpandCount
	}
	if p.Mohun.Fragments < 0 {
		p.Mohun.Fragments = 0
	}
	if p.Mohun.HuntFragments < 0 {
		p.Mohun.HuntFragments = 0
	}
	if p.Mohun.ExpPool < 0 {
		p.Mohun.ExpPool = 0
	}
	normalizeOrbName := func(orb *MohunOrb) {
		if orb == nil {
			return
		}
		if orb.Exp > 0 {
			p.Mohun.ExpPool += orb.Exp
			orb.Exp = 0
		}
		if orb.IsExpPill() {
			orb.Name = "魔魂经验丹"
			return
		}
		if kind, ok := FindMohunKind(orb.KindID); ok {
			orb.Name = kind.Name
		}
	}
	for _, orb := range p.Mohun.Equipped {
		normalizeOrbName(orb)
	}
	for _, orb := range p.Mohun.PetEquipped {
		normalizeOrbName(orb)
	}
	for _, orb := range p.Mohun.Bag {
		normalizeOrbName(orb)
	}
	for _, orb := range p.Mohun.HuntBag {
		normalizeOrbName(orb)
	}
	return p.Mohun
}

func mohunFragmentStackCount(fragments int32) int {
	if fragments <= 0 {
		return 0
	}
	return int((fragments + MohunFragMaxStack - 1) / MohunFragMaxStack)
}

func (p *Player) MohunBagCapacity() int {
	ms := p.EnsureMohun()
	if ms == nil {
		return MohunBagCols
	}
	return (1 + int(ms.ExpandCount)) * MohunBagCols
}

func (p *Player) MohunUsedBagSlots() int {
	ms := p.EnsureMohun()
	if ms == nil {
		return 0
	}
	count := mohunFragmentStackCount(ms.Fragments)
	for _, orb := range ms.Bag {
		if orb != nil {
			count++
		}
	}
	return count
}

func (p *Player) MohunHuntBagUsedSlots() int {
	ms := p.EnsureMohun()
	if ms == nil {
		return 0
	}
	count := mohunFragmentStackCount(ms.HuntFragments)
	for _, orb := range ms.HuntBag {
		if orb != nil {
			count++
		}
	}
	return count
}

func (ms *MohunSystem) activeEquipArray(tab int) *[MohunEquipSlotCount]*MohunOrb {
	if tab == mohunTabPetIdx {
		return &ms.PetEquipped
	}
	return &ms.Equipped
}

func removeMohunFromSlice(list *[]*MohunOrb, instanceID int64) (*MohunOrb, int) {
	if list == nil {
		return nil, -1
	}
	for i, orb := range *list {
		if orb != nil && (orb.InstanceID == instanceID || int32(orb.InstanceID) == int32(instanceID)) {
			*list = append((*list)[:i], (*list)[i+1:]...)
			return orb, i
		}
	}
	return nil, -1
}

func (p *Player) removeMohunFromBag(instanceID int64) (*MohunOrb, int) {
	ms := p.EnsureMohun()
	if ms == nil {
		return nil, -1
	}
	return removeMohunFromSlice(&ms.Bag, instanceID)
}

func (p *Player) removeMohunFromHuntBag(instanceID int64) (*MohunOrb, int) {
	ms := p.EnsureMohun()
	if ms == nil {
		return nil, -1
	}
	return removeMohunFromSlice(&ms.HuntBag, instanceID)
}

// ExpandMohunBag 花费仙晶扩容魔魂背包（8->16->24 格）
func (p *Player) ExpandMohunBag() (int, int32, error) {
	ms := p.EnsureMohun()
	if ms.ExpandCount >= MohunMaxExpandCount {
		return p.MohunBagCapacity(), 0, fmt.Errorf("魔魂背包已达 %d 格最大上限", p.MohunBagCapacity())
	}
	cost := MohunExpandCrystalCosts[ms.ExpandCount]
	if !p.DeductCrystals(cost) {
		return p.MohunBagCapacity(), 0, fmt.Errorf("仙晶不足，扩容魔魂背包需要 %d 仙晶（当前 %d 仙晶）", cost, p.GetCrystals())
	}
	ms.ExpandCount++
	return p.MohunBagCapacity(), cost, nil
}

// EquipMohunOrb 佩戴背包中的魔魂到空余槽位，同对象不可重复佩戴同类魔魂
func (p *Player) EquipMohunOrb(tab int, instanceID int64) (*MohunOrb, int, error) {
	ms := p.EnsureMohun()
	arr := ms.activeEquipArray(tab)

	var candidate *MohunOrb
	for _, orb := range ms.Bag {
		if orb != nil && (orb.InstanceID == instanceID || int32(orb.InstanceID) == int32(instanceID)) {
			candidate = orb
			break
		}
	}
	if candidate == nil {
		return nil, -1, fmt.Errorf("未在魔魂背包中找到该魔魂")
	}
	if candidate.IsExpPill() {
		return nil, -1, fmt.Errorf("魔魂经验丹无法佩戴，可直接卖出获得 %d 魔魂经验", MohunExpPillValue)
	}

	emptySlot := -1
	for i, eq := range arr {
		if eq == nil {
			if emptySlot == -1 {
				emptySlot = i
			}
			continue
		}
		if eq.KindID == candidate.KindID {
			return nil, -1, fmt.Errorf("已佩戴同类型【%s】，不能重复佩戴", candidate.Name)
		}
	}
	if emptySlot == -1 {
		return nil, -1, fmt.Errorf("魔魂佩戴栏已满，请先卸下已有魔魂")
	}

	removed, _ := p.removeMohunFromBag(instanceID)
	arr[emptySlot] = removed
	if tab == mohunTabPlayerIdx {
		p.RecalculateStats()
	} else {
		p.RecalculatePetStats()
	}
	return removed, emptySlot, nil
}

// UnequipMohunSlot 卸下指定槽位的魔魂放回背包
func (p *Player) UnequipMohunSlot(tab int, slot int) (*MohunOrb, error) {
	ms := p.EnsureMohun()
	if slot < 0 || slot >= MohunEquipSlotCount {
		return nil, fmt.Errorf("无效的魔魂槽位")
	}
	arr := ms.activeEquipArray(tab)
	orb := arr[slot]
	if orb == nil {
		return nil, fmt.Errorf("该魔魂槽位为空")
	}
	if p.MohunUsedBagSlots() >= p.MohunBagCapacity() {
		return nil, fmt.Errorf("魔魂背包已满，请先整理、卖出或扩容")
	}
	arr[slot] = nil
	ms.Bag = append(ms.Bag, orb)
	if tab == mohunTabPlayerIdx {
		p.RecalculateStats()
	} else {
		p.RecalculatePetStats()
	}
	return orb, nil
}

// UpgradeMohun 扣除魔魂经验将目标魔魂升 1 级（经验不足禁止升级）
func (p *Player) UpgradeMohun(tab int, equipped bool, slotOrID int64) (*MohunOrb, int32, error) {
	ms := p.EnsureMohun()
	var target *MohunOrb
	if equipped {
		slot := int(slotOrID)
		if slot < 0 || slot >= MohunEquipSlotCount {
			return nil, 0, fmt.Errorf("无效的魔魂佩戴槽位")
		}
		target = ms.activeEquipArray(tab)[slot]
	} else {
		for _, orb := range ms.Bag {
			if orb != nil && (orb.InstanceID == slotOrID || int32(orb.InstanceID) == int32(slotOrID)) {
				target = orb
				break
			}
		}
	}
	if target == nil {
		return nil, 0, fmt.Errorf("未找到目标魔魂")
	}
	if target.IsExpPill() {
		return target, 0, fmt.Errorf("魔魂经验丹无法升级，可直接卖出获得 %d 魔魂经验", MohunExpPillValue)
	}
	if target.Level >= MohunMaxLevel {
		return target, 0, fmt.Errorf("【%s】已达 %d 级满级", target.Name, MohunMaxLevel)
	}

	needExp := MohunExpRequiredForQuality(target.Quality, target.Level)
	if ms.ExpPool < needExp {
		return target, 0, fmt.Errorf("魔魂经验不足，升级到 %d 级需要 %d 魔魂经验（当前 %d）", target.Level+1, needExp, ms.ExpPool)
	}

	ms.ExpPool -= needExp
	target.Level++
	target.Exp = 0

	if equipped {
		if tab == mohunTabPlayerIdx {
			p.RecalculateStats()
		} else {
			p.RecalculatePetStats()
		}
	}
	return target, needExp, nil
}

func settleSoldMohunOrb(ms *MohunSystem, orb *MohunOrb) (int32, int32) {
	exp := orb.MohunSellExp()
	frags := orb.MohunSellFragments()
	ms.ExpPool += exp
	ms.Fragments += frags
	return exp, frags
}

func settleSoldHuntMohunOrb(ms *MohunSystem, orb *MohunOrb) (int32, int32) {
	exp := orb.MohunSellExp()
	frags := orb.MohunSellFragments()
	ms.ExpPool += exp
	ms.HuntFragments += frags
	return exp, frags
}

func sellAllLowQualityFromSlice(ms *MohunSystem, src []*MohunOrb) (kept []*MohunOrb, soldCount int, totalExp int32) {
	kept = make([]*MohunOrb, 0, len(src))
	for _, orb := range src {
		if orb == nil {
			continue
		}
		if orb.Quality <= config.QualityFine || orb.IsExpPill() {
			soldCount++
			totalExp += orb.MohunSellExp()
		} else {
			kept = append(kept, orb)
		}
	}
	ms.ExpPool += totalExp
	return kept, soldCount, totalExp
}

// SellMohunOrb 卖出背包中的魔魂珠，仙品产出 20 碎片、精品产出 5 碎片
func (p *Player) SellMohunOrb(instanceID int64) (*MohunOrb, int32, int32, error) {
	ms := p.EnsureMohun()
	orb, _ := p.removeMohunFromBag(instanceID)
	if orb == nil {
		return nil, 0, 0, fmt.Errorf("未在魔魂背包中找到该魔魂")
	}
	exp, frags := settleSoldMohunOrb(ms, orb)
	return orb, exp, frags, nil
}

// SellMohunFromHuntBag 卖出猎魔临时背包中的魔魂或经验丹
func (p *Player) SellMohunFromHuntBag(instanceID int64) (*MohunOrb, int32, int32, error) {
	ms := p.EnsureMohun()
	orb, _ := p.removeMohunFromHuntBag(instanceID)
	if orb == nil {
		return nil, 0, 0, fmt.Errorf("未在猎魔临时背包中找到该魔魂")
	}
	exp, frags := settleSoldHuntMohunOrb(ms, orb)
	return orb, exp, frags, nil
}

// SellAllLowQualityMohun 卖出主背包中所有上品及以下魔魂与经验丹
func (p *Player) SellAllLowQualityMohun() (int, int32) {
	ms := p.EnsureMohun()
	kept, soldCount, totalExp := sellAllLowQualityFromSlice(ms, ms.Bag)
	ms.Bag = kept
	return soldCount, totalExp
}

// SellAllHuntBag 两段式卖出猎魔临时背包：有上品及以下或经验丹时先卖低阶，否则卖全部精品（保留仙品）
func (p *Player) SellAllHuntBag() (soldCount int, totalExp int32, totalFrags int32, soldExquisite bool) {
	ms := p.EnsureMohun()
	kept, count, exp := sellAllLowQualityFromSlice(ms, ms.HuntBag)
	if count > 0 {
		ms.HuntBag = kept
		return count, exp, 0, false
	}

	nextKept := make([]*MohunOrb, 0, len(ms.HuntBag))
	for _, orb := range ms.HuntBag {
		if orb == nil {
			continue
		}
		if orb.Quality == config.QualityExquisite {
			soldCount++
			totalExp += orb.MohunSellExp()
			totalFrags += orb.MohunSellFragments()
			continue
		}
		nextKept = append(nextKept, orb)
	}
	if soldCount > 0 {
		ms.HuntBag = nextKept
		ms.ExpPool += totalExp
		ms.HuntFragments += totalFrags
		return soldCount, totalExp, totalFrags, true
	}
	return 0, 0, 0, false
}

func (p *Player) SellAllLowQualityHuntBag() (int, int32) {
	soldCount, totalExp, _, _ := p.SellAllHuntBag()
	return soldCount, totalExp
}

func (p *Player) maxExtractableHuntFragments() int32 {
	if p == nil {
		return 0
	}
	ms := p.EnsureMohun()
	freeSlots := p.MohunBagCapacity() - p.MohunUsedBagSlots()
	if freeSlots < 0 {
		freeSlots = 0
	}
	var partialRoom int32
	if rem := ms.Fragments % MohunFragMaxStack; rem > 0 {
		partialRoom = MohunFragMaxStack - rem
	}
	return partialRoom + int32(freeSlots)*MohunFragMaxStack
}

// ExtractHuntFragments 在主背包可容纳范围内提取猎魔背包中的暂存碎片
func (p *Player) ExtractHuntFragments(amount int32) (int32, error) {
	ms := p.EnsureMohun()
	if ms.HuntFragments <= 0 {
		return 0, fmt.Errorf("猎魔临时背包中暂无可提取的魔魂碎片")
	}
	maxAdd := p.maxExtractableHuntFragments()
	if maxAdd <= 0 {
		return 0, fmt.Errorf("魔魂主背包空间不足（%d/%d），请先清理、卖出或扩容", p.MohunUsedBagSlots(), p.MohunBagCapacity())
	}
	take := amount
	if take <= 0 || take > ms.HuntFragments {
		take = ms.HuntFragments
	}
	if take > maxAdd {
		take = maxAdd
	}
	ms.HuntFragments -= take
	ms.Fragments += take
	return take, nil
}

func (p *Player) ExtractMohunFromHuntBag(instanceID int64) (*MohunOrb, error) {
	ms := p.EnsureMohun()
	if p.MohunUsedBagSlots() >= p.MohunBagCapacity() {
		return nil, fmt.Errorf("魔魂主背包空间不足（%d/%d），请先清理、卖出或扩容", p.MohunUsedBagSlots(), p.MohunBagCapacity())
	}
	orb, _ := p.removeMohunFromHuntBag(instanceID)
	if orb == nil {
		return nil, fmt.Errorf("未在猎魔临时背包中找到该魔魂")
	}
	ms.Bag = append(ms.Bag, orb)
	return orb, nil
}

// ExtractAllFromHuntBag 按高品阶优先提取猎魔临时背包中的魔魂及碎片到主背包
func (p *Player) ExtractAllFromHuntBag() (extractedOrbs int, extractedFrags int32, remainingOrbs int, err error) {
	ms := p.EnsureMohun()
	candidates := make([]int, 0, len(ms.HuntBag))
	for i, orb := range ms.HuntBag {
		if orb != nil {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 && ms.HuntFragments <= 0 {
		return 0, 0, 0, fmt.Errorf("猎魔临时背包为空，暂无可提取的魔魂或碎片")
	}

	if len(candidates) > 0 {
		free := p.MohunBagCapacity() - p.MohunUsedBagSlots()
		if free > 0 {
			sort.Slice(candidates, func(i, j int) bool {
				a := ms.HuntBag[candidates[i]]
				b := ms.HuntBag[candidates[j]]
				if a.Quality != b.Quality {
					return a.Quality > b.Quality
				}
				if a.IsExpPill() != b.IsExpPill() {
					return !a.IsExpPill()
				}
				if a.Level != b.Level {
					return a.Level > b.Level
				}
				return candidates[i] < candidates[j]
			})

			limit := free
			if limit > len(candidates) {
				limit = len(candidates)
			}
			taken := make([]bool, len(ms.HuntBag))
			for i := 0; i < limit; i++ {
				origIdx := candidates[i]
				taken[origIdx] = true
				ms.Bag = append(ms.Bag, ms.HuntBag[origIdx])
			}

			remBag := make([]*MohunOrb, 0, len(ms.HuntBag)-limit)
			for i, orb := range ms.HuntBag {
				if orb != nil && !taken[i] {
					remBag = append(remBag, orb)
				}
			}
			ms.HuntBag = remBag
			extractedOrbs = limit
		}
	}

	if ms.HuntFragments > 0 {
		if maxAdd := p.maxExtractableHuntFragments(); maxAdd > 0 {
			take := ms.HuntFragments
			if take > maxAdd {
				take = maxAdd
			}
			extractedFrags = take
			ms.Fragments += take
			ms.HuntFragments -= take
		}
	}

	remainingOrbs = mohunSliceOrbCount(ms.HuntBag)
	if extractedOrbs == 0 && extractedFrags == 0 {
		return 0, 0, remainingOrbs, fmt.Errorf("魔魂主背包空间不足（%d/%d），请先清理、卖出或扩容", p.MohunUsedBagSlots(), p.MohunBagCapacity())
	}
	return extractedOrbs, extractedFrags, remainingOrbs, nil
}

func (p *Player) ExtractAllMohunFromHuntBag() (extracted int, remaining int, err error) {
	extractedOrbs, _, remainingOrbs, err := p.ExtractAllFromHuntBag()
	return extractedOrbs, remainingOrbs, err
}

func (p *Player) SortMohunBag() {
	ms := p.EnsureMohun()
	compacted := make([]*MohunOrb, 0, len(ms.Bag))
	for _, orb := range ms.Bag {
		if orb != nil {
			compacted = append(compacted, orb)
		}
	}
	sort.Slice(compacted, func(i, j int) bool {
		if compacted[i].Quality != compacted[j].Quality {
			return compacted[i].Quality > compacted[j].Quality
		}
		if compacted[i].Level != compacted[j].Level {
			return compacted[i].Level > compacted[j].Level
		}
		if compacted[i].KindID != compacted[j].KindID {
			return compacted[i].KindID < compacted[j].KindID
		}
		return compacted[i].InstanceID < compacted[j].InstanceID
	})
	ms.Bag = compacted
}

// MohunRollFragmentCount 按概率返回单次猎魔获得的碎片数量（1-5 个）
func MohunRollFragmentCount(roll int) int32 {
	v := ((roll % 100) + 100) % 100
	switch {
	case v < 40:
		return 1
	case v < 68:
		return 2
	case v < 85:
		return 3
	case v < 95:
		return 4
	default:
		return 5
	}
}

// HuntMohunTierWithPayment 按档位（0..3 对应 5/10/20/30 通宝）执行单次猎魔，allowCrystal 为 true 时允许仙晶抵扣
func (p *Player) HuntMohunTierWithPayment(tier int, roll int, fragRoll int, allowCrystal bool) (orb *MohunOrb, frags int32, tbCost int32, crystalCost int32, err error) {
	if p == nil || tier < 0 || tier >= len(MohunHuntTierCosts) {
		return nil, 0, 0, 0, fmt.Errorf("无效的猎魔档位")
	}
	ms := p.EnsureMohun()
	if p.MohunHuntBagUsedSlots() >= MohunHuntBagCapacity {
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

	v := ((roll % MohunHuntRollBase) + MohunHuntRollBase) % MohunHuntRollBase
	var dropType string
	var orbQuality int8

	switch tier {
	case 0:
		switch {
		case v < 450:
			dropType, orbQuality = "orb", config.QualityCommon
		case v < 720:
			dropType, orbQuality = "orb", config.QualityGood
		case v < 880:
			dropType, orbQuality = "orb", config.QualityFine
		case v < 940:
			dropType = "pill"
		default:
			dropType = "frag"
		}
	case 1:
		switch {
		case v < 80:
			dropType, orbQuality = "orb", config.QualityCommon
		case v < 500:
			dropType, orbQuality = "orb", config.QualityGood
		case v < 790:
			dropType, orbQuality = "orb", config.QualityFine
		case v < 870:
			dropType = "pill"
		case v < 950:
			dropType = "frag"
		default:
			dropType, orbQuality = "orb", config.QualityExquisite
		}
	case 2:
		switch {
		case v < 200:
			dropType, orbQuality = "orb", config.QualityGood
		case v < 725:
			dropType, orbQuality = "orb", config.QualityFine
		case v < 825:
			dropType = "pill"
		case v < 925:
			dropType = "frag"
		case v < 995:
			dropType, orbQuality = "orb", config.QualityExquisite
		default:
			dropType, orbQuality = "orb", config.QualityImmortal
		}
	default:
		switch {
		case v < 100:
			dropType, orbQuality = "orb", config.QualityGood
		case v < 690:
			dropType, orbQuality = "orb", config.QualityFine
		case v < 790:
			dropType = "pill"
		case v < 890:
			dropType = "frag"
		case v < 990:
			dropType, orbQuality = "orb", config.QualityExquisite
		default:
			dropType, orbQuality = "orb", config.QualityImmortal
		}
	}

	switch dropType {
	case "pill":
		pill := NewMohunExpPill()
		ms.HuntBag = append(ms.HuntBag, pill)
		return pill, 0, tbCost, crystalCost, nil
	case "frag":
		addFrags := MohunRollFragmentCount(fragRoll)
		ms.HuntFragments += addFrags
		return nil, addFrags, tbCost, crystalCost, nil
	default:
		kind := MohunKinds[(v+int(ms.ExpPool)+len(ms.HuntBag)+len(ms.Bag))%len(MohunKinds)]
		newOrb := NewMohunOrb(kind.KindID, orbQuality)
		ms.HuntBag = append(ms.HuntBag, newOrb)
		return newOrb, 0, tbCost, crystalCost, nil
	}
}

func (p *Player) HuntMohunTierWithRoll(tier int, roll int, fragRoll int) (*MohunOrb, int32, int32, error) {
	orb, frags, tbCost, crystalCost, err := p.HuntMohunTierWithPayment(tier, roll, fragRoll, true)
	return orb, frags, tbCost + crystalCost, err
}

func (p *Player) HuntMohunTier(tier int) (*MohunOrb, int32, int32, error) {
	return p.HuntMohunTierWithRoll(tier, rand.Intn(MohunHuntRollBase), rand.Intn(100))
}

// MohunHuntBatchResult 连续猎魔的产出与消耗汇总
type MohunHuntBatchResult struct {
	RollsDone   int
	TongBaoCost int32
	CrystalCost int32
	TotalCost   int32
	Orbs        []*MohunOrb
	PillCount   int
	TotalFrags  int32
	StoppedNote string
}

// HuntMohunTierBatchWithPayment 按档位与确定性骰子序列执行多次猎魔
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
	rolls := make([][2]int, count)
	for i := range rolls {
		rolls[i] = [2]int{rand.Intn(MohunHuntRollBase), rand.Intn(100)}
	}
	return p.HuntMohunTierBatchWithPayment(tier, rolls, allowCrystal)
}

func (p *Player) HuntMohunTierBatch(tier int, count int) (*MohunHuntBatchResult, error) {
	return p.HuntMohunTierBatchPayment(tier, count, true)
}

// MohunExchangeEntry 碎片兑换商品项
type MohunExchangeEntry struct {
	KindID    int32
	Quality   int8
	Cost      int32
	Name      string
	StatDesc  string
	ProtoID   int32
	AtlasXX   int
	FrameFF   int
	IsExpPill bool
}

// MohunExchangeCatalog 返回碎片兑换列表（仙品 11 种、精品 11 种与经验丹）
func MohunExchangeCatalog() []MohunExchangeEntry {
	entries := make([]MohunExchangeEntry, 0, len(MohunKinds)*2+1)
	appendTier := func(quality int8, cost int32) {
		for _, kind := range MohunKinds {
			lv1 := (&MohunOrb{KindID: kind.KindID, Quality: quality, Level: 1})
			entries = append(entries, MohunExchangeEntry{
				KindID:   kind.KindID,
				Quality:  quality,
				Cost:     cost,
				Name:     kind.Name,
				StatDesc: FormatMohunStatDesc(lv1),
				ProtoID:  MohunClientProtoID(quality, kind.AtlasXX, kind.FrameFF),
				AtlasXX:  kind.AtlasXX,
				FrameFF:  kind.FrameFF,
			})
		}
	}

	appendTier(config.QualityImmortal, MohunExCostImmortal)
	appendTier(config.QualityExquisite, MohunExCostExquisite)
	entries = append(entries, MohunExchangeEntry{
		KindID:    MohunKindExpPill,
		Quality:   config.QualityFine,
		Cost:      MohunExCostExpPill,
		Name:      "魔魂经验丹",
		StatDesc:  fmt.Sprintf("卖出可得 %d 魔魂经验", MohunExpPillValue),
		ProtoID:   MohunExpPillProtoID,
		AtlasXX:   31,
		FrameFF:   1,
		IsExpPill: true,
	})
	return entries
}

func MohunExchangeTotalPages() int {
	total := len(MohunExchangeCatalog())
	if total <= 0 {
		return 1
	}
	return (total + MohunExPageSize - 1) / MohunExPageSize
}

func mohunSliceOrbCount(list []*MohunOrb) int {
	count := 0
	for _, orb := range list {
		if orb != nil {
			count++
		}
	}
	return count
}

func mohunBagOrbCount(ms *MohunSystem) int {
	if ms == nil {
		return 0
	}
	return mohunSliceOrbCount(ms.Bag)
}

// ExchangeMohunFromFragments 消耗碎片兑换精品（200）或仙品（500）魔魂
func (p *Player) ExchangeMohunFromFragments(quality int8, kindIdx int) (*MohunOrb, int32, error) {
	ms := p.EnsureMohun()
	var cost int32
	switch quality {
	case config.QualityImmortal:
		cost = MohunExCostImmortal
	case config.QualityExquisite:
		cost = MohunExCostExquisite
	default:
		return nil, 0, fmt.Errorf("仅支持使用魔魂碎片兑换精品或仙品魔魂")
	}
	if ms.Fragments < cost {
		return nil, 0, fmt.Errorf("魔魂碎片不足，兑换【%s魔魂】需要 %d 魔魂碎片（当前 %d）", config.QualityTierName(quality), cost, ms.Fragments)
	}
	if mohunBagOrbCount(ms)+1 > p.MohunBagCapacity() {
		return nil, 0, fmt.Errorf("魔魂背包已放满魔魂，请先佩戴、卖出或扩容")
	}
	ms.Fragments -= cost
	idx := kindIdx % len(MohunKinds)
	if idx < 0 {
		idx = -idx
	}
	orb := NewMohunOrb(MohunKinds[idx].KindID, quality)
	ms.Bag = append(ms.Bag, orb)
	return orb, cost, nil
}

// ExchangeMohunExpPillFromFragments 消耗 50 碎片兑换魔魂经验丹
func (p *Player) ExchangeMohunExpPillFromFragments() (*MohunOrb, int32, error) {
	ms := p.EnsureMohun()
	if ms.Fragments < MohunExCostExpPill {
		return nil, 0, fmt.Errorf("魔魂碎片不足，兑换【魔魂经验丹】需要 %d 魔魂碎片（当前 %d）", MohunExCostExpPill, ms.Fragments)
	}
	if mohunBagOrbCount(ms)+1 > p.MohunBagCapacity() {
		return nil, 0, fmt.Errorf("魔魂背包已放满魔魂，请先佩戴、卖出或扩容")
	}
	ms.Fragments -= MohunExCostExpPill
	pill := NewMohunExpPill()
	ms.Bag = append(ms.Bag, pill)
	return pill, MohunExCostExpPill, nil
}

// ExchangeMohunByCatalogIndex 按兑换列表索引兑换魔魂或经验丹
func (p *Player) ExchangeMohunByCatalogIndex(catalogIdx int) (*MohunOrb, int32, error) {
	catalog := MohunExchangeCatalog()
	if catalogIdx < 0 || catalogIdx >= len(catalog) {
		return nil, 0, fmt.Errorf("未选中有效的兑换物品")
	}
	entry := catalog[catalogIdx]
	if entry.IsExpPill {
		return p.ExchangeMohunExpPillFromFragments()
	}
	for kindIdx, kind := range MohunKinds {
		if kind.KindID == entry.KindID {
			return p.ExchangeMohunFromFragments(entry.Quality, kindIdx)
		}
	}
	return nil, 0, fmt.Errorf("未找到对应的魔魂配置")
}
