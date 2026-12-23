package mohun

import (
	"fmt"
	"math"
	"math/rand"
	"sort"

	"tw_wind/config"
)

const (
	EquipSlotCount         = 6
	BagCols                = 8
	HuntBagRows            = 3
	HuntBagCapacity        = HuntBagRows * BagCols
	ExPageSize             = 8
	HuntBatchCount         = 10
	HuntRollBase           = 1000
	MaxExpandCount   int8  = 2
	MaxLevel         int16 = 10
	FragMaxStack     int32 = 99
	KindExpPill      int32 = 100
	ExpPillValue     int32 = 500
	ImmortalLv1UpExp int32 = 2000
	ImmortalBaseSell int32 = 500
	ExCostExquisite  int32 = 200
	ExCostImmortal   int32 = 500
	ExCostExpPill    int32 = 50
	TabPlayerIdx           = 0
	TabPetIdx              = 1
)

// NextInstanceIDFunc 生成魔魂实例编号的回调，由主模块注入以保证全局唯一
var NextInstanceIDFunc func() int64

var fallbackInstanceID int64 = 100000000

func nextInstanceID() int64 {
	if NextInstanceIDFunc != nil {
		return NextInstanceIDFunc()
	}
	fallbackInstanceID++
	return fallbackInstanceID
}

// StatBonus 魔魂提供的战斗属性集合（百分比属性按万分比存储）
type StatBonus struct {
	MaxHP            int32
	PhysAtk          int32
	MagAtk           int32
	PhysDef          int32
	MagDef           int32
	PhysDamageReduce int16
	MagDamageReduce  int16
	PhysCrit         int16
	MagCrit          int16
	PhysCritResist   int16
	MagCritResist    int16
	PhysFlatDamage   int32
	MagFlatDamage    int32
}

// Add 将另一组魔魂属性增量累加到当前属性集合
func (s *StatBonus) Add(other StatBonus) {
	s.MaxHP += other.MaxHP
	s.PhysAtk += other.PhysAtk
	s.MagAtk += other.MagAtk
	s.PhysDef += other.PhysDef
	s.MagDef += other.MagDef
	s.PhysDamageReduce += other.PhysDamageReduce
	s.MagDamageReduce += other.MagDamageReduce
	s.PhysCrit += other.PhysCrit
	s.MagCrit += other.MagCrit
	s.PhysCritResist += other.PhysCritResist
	s.MagCritResist += other.MagCritResist
	s.PhysFlatDamage += other.PhysFlatDamage
	s.MagFlatDamage += other.MagFlatDamage
}

// KindDef 魔魂类型配置
type KindDef struct {
	KindID         int32
	Name           string
	StatKey        string
	StatName       string
	ImmortalMaxVal int32
	IsPercent      bool
	AtlasXX        int
	FrameFF        int
}

// Orb 单颗魔魂珠实例
type Orb struct {
	InstanceID int64  `json:"instance_id"`
	KindID     int32  `json:"kind_id"`
	Name       string `json:"name"`
	Quality    int8   `json:"quality"`
	Level      int16  `json:"level"`
	Exp        int32  `json:"exp"`
}

// System 角色与宠物的 6 槽魔魂、背包、猎魔背包、碎片与经验池
type System struct {
	Equipped      [EquipSlotCount]*Orb `json:"equipped"`
	PetEquipped   [EquipSlotCount]*Orb `json:"pet_equipped"`
	Bag           []*Orb               `json:"bag"`
	HuntBag       []*Orb               `json:"hunt_bag"`
	Fragments     int32                `json:"fragments"`
	HuntFragments int32                `json:"hunt_fragments"`
	ExpPool       int32                `json:"exp_pool"`
	ExpandCount   int8                 `json:"expand_count"`
}

// Kinds 11 种魔魂类型与 5XX1616 图集切片坐标（百分比属性按万分比存储）
var Kinds = []KindDef{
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

// FragmentProtoID 魔魂碎片背包图标编号（5251616 图集第 8 帧无光效框）
var FragmentProtoID = ClientProtoID(config.QualityCommon, 25, 8)

// ExpPillProtoID 魔魂经验丹背包图标编号（5311616 图集第 1 帧上品流光框）
var ExpPillProtoID = ClientProtoID(config.QualityFine, 31, 1)

// HuntTierCosts 四档猎魔单次消耗通宝数
var HuntTierCosts = [4]int32{5, 10, 20, 30}

// HuntPortraitIDs 四档猎魔师头像资源号
var HuntPortraitIDs = [4]int32{7220000, 7240000, 7260000, 7280000}

// ExpandCrystalCosts 魔魂背包扩容仙晶消耗（8->16 需 100，16->24 需 200）
var ExpandCrystalCosts = [MaxExpandCount]int32{100, 200}

// FindKind 按魔魂类型编号查找配置定义
func FindKind(kindID int32) (KindDef, bool) {
	for _, k := range Kinds {
		if k.KindID == kindID {
			return k, true
		}
	}
	return KindDef{}, false
}

// ClientProtoID 生成客户端识别的魔魂图标编号（含品质流光框）
func ClientProtoID(quality int8, atlasXX, frameFF int) int32 {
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

// IsExpPill 判断是否为魔魂经验丹
func (o *Orb) IsExpPill() bool {
	return o != nil && o.KindID == KindExpPill
}

// ProtoID 返回该魔魂珠对应的客户端图标编号
func (o *Orb) ProtoID() int32 {
	if o == nil {
		return FragmentProtoID
	}
	if o.IsExpPill() {
		return ExpPillProtoID
	}
	kind, ok := FindKind(o.KindID)
	if !ok {
		return FragmentProtoID
	}
	return ClientProtoID(o.Quality, kind.AtlasXX, kind.FrameFF)
}

// QualityMultiplier 返回指定品阶相对仙品满值的缩放倍率（逐阶减半）
func QualityMultiplier(quality int8) float64 {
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

func clampQuality(quality int8) int8 {
	if quality < config.QualityCommon {
		return config.QualityCommon
	}
	if quality > config.QualityImmortal {
		return config.QualityImmortal
	}
	return quality
}

// ImmortalUpgradeExp 仙品魔魂 1~9 级升至下一级所需经验曲线
var ImmortalUpgradeExp = [MaxLevel - 1]int32{
	2000, 4000, 8000, 16000, 28000, 44000, 66000, 94000, 128000,
}

// ExpRequiredForQuality 返回指定品阶魔魂升至下一级所需经验（按阶递减半）
func ExpRequiredForQuality(quality int8, level int16) int32 {
	if level < 1 {
		level = 1
	}
	if level >= MaxLevel {
		return 0
	}
	q := clampQuality(quality)
	shift := uint(config.QualityImmortal - q)
	return ImmortalUpgradeExp[level-1] >> shift
}

// ExpRequired 返回仙品魔魂升至下一级所需经验
func ExpRequired(level int16) int32 {
	return ExpRequiredForQuality(config.QualityImmortal, level)
}

// BaseSellExp 返回 1 级魔魂卖出基础经验
func BaseSellExp(quality int8) int32 {
	q := clampQuality(quality)
	return ImmortalBaseSell >> uint(config.QualityImmortal-q)
}

// MohunSellExp 返回卖出单颗魔魂可获得的经验（基础经验 + 已投入经验一半；经验丹固定 500）
func (o *Orb) MohunSellExp() int32 {
	if o == nil {
		return 0
	}
	if o.IsExpPill() {
		return ExpPillValue
	}
	var invested int32
	for lvl := int16(1); lvl < o.Level && lvl < MaxLevel; lvl++ {
		invested += ExpRequiredForQuality(o.Quality, lvl)
	}
	if o.Exp > 0 {
		invested += o.Exp
	}
	return BaseSellExp(o.Quality) + invested/2
}

// SellFragments 返回卖出魔魂产出的碎片数量（仅仙品 20、精品 5）
func SellFragments(quality int8) int32 {
	switch quality {
	case config.QualityImmortal:
		return 20
	case config.QualityExquisite:
		return 5
	default:
		return 0
	}
}

// MohunSellFragments 返回卖出该魔魂可获得的碎片数量
func (o *Orb) MohunSellFragments() int32 {
	if o == nil || o.IsExpPill() {
		return 0
	}
	return SellFragments(o.Quality)
}

// StatValue 计算魔魂在当前品阶与等级下的主数值（百分比属性以万分比返回）
func (o *Orb) StatValue() int32 {
	if o == nil {
		return 0
	}
	kind, ok := FindKind(o.KindID)
	if !ok {
		return 0
	}
	lvl := o.Level
	if lvl < 1 {
		lvl = 1
	}
	if lvl > MaxLevel {
		lvl = MaxLevel
	}
	raw := float64(kind.ImmortalMaxVal) * QualityMultiplier(o.Quality) * float64(lvl) / float64(MaxLevel)
	return int32(math.Round(raw))
}

// ToCombatStats 将单颗魔魂转换为对应的属性加成结构体
func (o *Orb) ToCombatStats() StatBonus {
	if o == nil {
		return StatBonus{}
	}
	kind, ok := FindKind(o.KindID)
	if !ok {
		return StatBonus{}
	}
	val := o.StatValue()
	switch kind.StatKey {
	case "phys_atk":
		return StatBonus{PhysAtk: val}
	case "mag_atk":
		return StatBonus{MagAtk: val}
	case "phys_def":
		return StatBonus{PhysDef: val}
	case "mag_def":
		return StatBonus{MagDef: val}
	case "max_hp":
		return StatBonus{MaxHP: val}
	case "phys_block":
		return StatBonus{PhysDamageReduce: int16(val)}
	case "crit":
		return StatBonus{PhysCrit: int16(val), MagCrit: int16(val)}
	case "crit_resist":
		return StatBonus{PhysCritResist: int16(val), MagCritResist: int16(val)}
	case "phys_flat_dmg":
		return StatBonus{PhysFlatDamage: val}
	case "mag_flat_dmg":
		return StatBonus{MagFlatDamage: val}
	case "mag_block":
		return StatBonus{MagDamageReduce: int16(val)}
	default:
		return StatBonus{}
	}
}

// ComputeEquippedBonus 汇总人物已佩戴六颗魔魂的属性加成
func ComputeEquippedBonus(ms *System) StatBonus {
	if ms == nil {
		return StatBonus{}
	}
	var total StatBonus
	for _, orb := range ms.Equipped {
		if orb != nil {
			total.Add(orb.ToCombatStats())
		}
	}
	return total
}

// ComputePetEquippedBonus 汇总宠物已佩戴六颗魔魂的属性加成
func ComputePetEquippedBonus(ms *System) StatBonus {
	if ms == nil {
		return StatBonus{}
	}
	var total StatBonus
	for _, orb := range ms.PetEquipped {
		if orb != nil {
			total.Add(orb.ToCombatStats())
		}
	}
	return total
}

// NewExpPill 创建一颗魔魂经验丹实例
func NewExpPill() *Orb {
	return &Orb{
		InstanceID: nextInstanceID(),
		KindID:     KindExpPill,
		Name:       "魔魂经验丹",
		Quality:    config.QualityFine,
		Level:      1,
	}
}

// NewOrb 创建一颗指定类型与品阶的 1 级魔魂珠实例
func NewOrb(kindID int32, quality int8) *Orb {
	kind, ok := FindKind(kindID)
	if !ok {
		kind = Kinds[0]
	}
	q := clampQuality(quality)
	return &Orb{
		InstanceID: nextInstanceID(),
		KindID:     kind.KindID,
		Name:       kind.Name,
		Quality:    q,
		Level:      1,
	}
}

// Normalize 确保魔魂系统边界合法并规整旧存档魔魂名称
func (ms *System) Normalize() {
	if ms == nil {
		return
	}
	if ms.ExpandCount < 0 {
		ms.ExpandCount = 0
	} else if ms.ExpandCount > MaxExpandCount {
		ms.ExpandCount = MaxExpandCount
	}
	if ms.Fragments < 0 {
		ms.Fragments = 0
	}
	if ms.HuntFragments < 0 {
		ms.HuntFragments = 0
	}
	if ms.ExpPool < 0 {
		ms.ExpPool = 0
	}
	normalizeOrbName := func(orb *Orb) {
		if orb == nil {
			return
		}
		if orb.Exp > 0 {
			ms.ExpPool += orb.Exp
			orb.Exp = 0
		}
		if orb.IsExpPill() {
			orb.Name = "魔魂经验丹"
			return
		}
		if kind, ok := FindKind(orb.KindID); ok {
			orb.Name = kind.Name
		}
	}
	for _, orb := range ms.Equipped {
		normalizeOrbName(orb)
	}
	for _, orb := range ms.PetEquipped {
		normalizeOrbName(orb)
	}
	for _, orb := range ms.Bag {
		normalizeOrbName(orb)
	}
	for _, orb := range ms.HuntBag {
		normalizeOrbName(orb)
	}
}

// FragmentStackCount 计算指定碎片数占用的背包叠堆格数
func FragmentStackCount(fragments int32) int {
	if fragments <= 0 {
		return 0
	}
	return int((fragments + FragMaxStack - 1) / FragMaxStack)
}

// BagCapacity 返回魔魂主背包当前可用总格数
func (ms *System) BagCapacity() int {
	if ms == nil {
		return BagCols
	}
	return (1 + int(ms.ExpandCount)) * BagCols
}

// UsedBagSlots 返回魔魂主背包已占用的格数
func (ms *System) UsedBagSlots() int {
	if ms == nil {
		return 0
	}
	count := FragmentStackCount(ms.Fragments)
	for _, orb := range ms.Bag {
		if orb != nil {
			count++
		}
	}
	return count
}

// HuntBagUsedSlots 返回猎魔临时背包已占用的格数
func (ms *System) HuntBagUsedSlots() int {
	if ms == nil {
		return 0
	}
	count := FragmentStackCount(ms.HuntFragments)
	for _, orb := range ms.HuntBag {
		if orb != nil {
			count++
		}
	}
	return count
}

// ActiveEquipArray 返回指定页签（人物或宠物）对应的 6 格装备数组引用
func (ms *System) ActiveEquipArray(tab int) *[EquipSlotCount]*Orb {
	if tab == TabPetIdx {
		return &ms.PetEquipped
	}
	return &ms.Equipped
}

func removeFromSlice(list *[]*Orb, instanceID int64) (*Orb, int) {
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

// RemoveFromBag 从主背包移除指定实例编号的魔魂珠
func (ms *System) RemoveFromBag(instanceID int64) (*Orb, int) {
	if ms == nil {
		return nil, -1
	}
	return removeFromSlice(&ms.Bag, instanceID)
}

// RemoveFromHuntBag 从猎魔临时背包移除指定实例编号的魔魂珠
func (ms *System) RemoveFromHuntBag(instanceID int64) (*Orb, int) {
	if ms == nil {
		return nil, -1
	}
	return removeFromSlice(&ms.HuntBag, instanceID)
}

// SliceOrbCount 统计切片中非空魔魂珠数量
func SliceOrbCount(list []*Orb) int {
	count := 0
	for _, orb := range list {
		if orb != nil {
			count++
		}
	}
	return count
}

// BagOrbCount 返回主背包内非空魔魂珠数量
func (ms *System) BagOrbCount() int {
	if ms == nil {
		return 0
	}
	return SliceOrbCount(ms.Bag)
}

func settleSoldOrb(ms *System, orb *Orb) (int32, int32) {
	exp := orb.MohunSellExp()
	frags := orb.MohunSellFragments()
	ms.ExpPool += exp
	ms.Fragments += frags
	return exp, frags
}

func settleSoldHuntOrb(ms *System, orb *Orb) (int32, int32) {
	exp := orb.MohunSellExp()
	frags := orb.MohunSellFragments()
	ms.ExpPool += exp
	ms.HuntFragments += frags
	return exp, frags
}

func sellAllLowQualityFromSlice(ms *System, src []*Orb) (kept []*Orb, soldCount int, totalExp int32) {
	kept = make([]*Orb, 0, len(src))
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

// EquipOrb 佩戴背包中的魔魂到空余槽位，同对象不可重复佩戴同类魔魂
func (ms *System) EquipOrb(tab int, instanceID int64) (*Orb, int, error) {
	arr := ms.ActiveEquipArray(tab)

	var candidate *Orb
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
		return nil, -1, fmt.Errorf("魔魂经验丹无法佩戴，可直接卖出获得 %d 魔魂经验", ExpPillValue)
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

	removed, _ := ms.RemoveFromBag(instanceID)
	arr[emptySlot] = removed
	return removed, emptySlot, nil
}

// UnequipSlot 卸下指定槽位的魔魂放回背包
func (ms *System) UnequipSlot(tab int, slot int) (*Orb, error) {
	if slot < 0 || slot >= EquipSlotCount {
		return nil, fmt.Errorf("无效的魔魂槽位")
	}
	arr := ms.ActiveEquipArray(tab)
	orb := arr[slot]
	if orb == nil {
		return nil, fmt.Errorf("该魔魂槽位为空")
	}
	if ms.UsedBagSlots() >= ms.BagCapacity() {
		return nil, fmt.Errorf("魔魂背包已满，请先整理、卖出或扩容")
	}
	arr[slot] = nil
	ms.Bag = append(ms.Bag, orb)
	return orb, nil
}

// UpgradeOrb 扣除经验池将目标魔魂升 1 级
func (ms *System) UpgradeOrb(tab int, equipped bool, slotOrID int64) (*Orb, int32, error) {
	var target *Orb
	if equipped {
		slot := int(slotOrID)
		if slot < 0 || slot >= EquipSlotCount {
			return nil, 0, fmt.Errorf("无效的魔魂佩戴槽位")
		}
		target = ms.ActiveEquipArray(tab)[slot]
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
		return target, 0, fmt.Errorf("魔魂经验丹无法升级，可直接卖出获得 %d 魔魂经验", ExpPillValue)
	}
	if target.Level >= MaxLevel {
		return target, 0, fmt.Errorf("【%s】已达 %d 级满级", target.Name, MaxLevel)
	}

	needExp := ExpRequiredForQuality(target.Quality, target.Level)
	if ms.ExpPool < needExp {
		return target, 0, fmt.Errorf("魔魂经验不足，升级到 %d 级需要 %d 魔魂经验（当前 %d）", target.Level+1, needExp, ms.ExpPool)
	}

	ms.ExpPool -= needExp
	target.Level++
	target.Exp = 0
	return target, needExp, nil
}

// SellOrb 卖出主背包中的魔魂珠
func (ms *System) SellOrb(instanceID int64) (*Orb, int32, int32, error) {
	orb, _ := ms.RemoveFromBag(instanceID)
	if orb == nil {
		return nil, 0, 0, fmt.Errorf("未在魔魂背包中找到该魔魂")
	}
	exp, frags := settleSoldOrb(ms, orb)
	return orb, exp, frags, nil
}

// SellFromHuntBag 卖出猎魔临时背包中的魔魂或经验丹
func (ms *System) SellFromHuntBag(instanceID int64) (*Orb, int32, int32, error) {
	orb, _ := ms.RemoveFromHuntBag(instanceID)
	if orb == nil {
		return nil, 0, 0, fmt.Errorf("未在猎魔临时背包中找到该魔魂")
	}
	exp, frags := settleSoldHuntOrb(ms, orb)
	return orb, exp, frags, nil
}

// SellAllLowQuality 卖出主背包中所有上品及以下魔魂与经验丹
func (ms *System) SellAllLowQuality() (int, int32) {
	kept, soldCount, totalExp := sellAllLowQualityFromSlice(ms, ms.Bag)
	ms.Bag = kept
	return soldCount, totalExp
}

// SellAllHuntBag 两段式卖出猎魔临时背包
func (ms *System) SellAllHuntBag() (soldCount int, totalExp int32, totalFrags int32, soldExquisite bool) {
	kept, count, exp := sellAllLowQualityFromSlice(ms, ms.HuntBag)
	if count > 0 {
		ms.HuntBag = kept
		return count, exp, 0, false
	}

	nextKept := make([]*Orb, 0, len(ms.HuntBag))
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

// MaxExtractableHuntFragments 计算主背包还可接收的碎片上限
func (ms *System) MaxExtractableHuntFragments() int32 {
	freeSlots := ms.BagCapacity() - ms.UsedBagSlots()
	if freeSlots < 0 {
		freeSlots = 0
	}
	var partialRoom int32
	if rem := ms.Fragments % FragMaxStack; rem > 0 {
		partialRoom = FragMaxStack - rem
	}
	return partialRoom + int32(freeSlots)*FragMaxStack
}

// ExtractHuntFragments 在主背包可容纳范围内提取猎魔背包中的暂存碎片
func (ms *System) ExtractHuntFragments(amount int32) (int32, error) {
	if ms.HuntFragments <= 0 {
		return 0, fmt.Errorf("猎魔临时背包中暂无可提取的魔魂碎片")
	}
	maxAdd := ms.MaxExtractableHuntFragments()
	if maxAdd <= 0 {
		return 0, fmt.Errorf("魔魂主背包空间不足（%d/%d），请先清理、卖出或扩容", ms.UsedBagSlots(), ms.BagCapacity())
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

// ExtractFromHuntBag 从猎魔临时背包提取单颗魔魂到主背包
func (ms *System) ExtractFromHuntBag(instanceID int64) (*Orb, error) {
	if ms.UsedBagSlots() >= ms.BagCapacity() {
		return nil, fmt.Errorf("魔魂主背包空间不足（%d/%d），请先清理、卖出或扩容", ms.UsedBagSlots(), ms.BagCapacity())
	}
	orb, _ := ms.RemoveFromHuntBag(instanceID)
	if orb == nil {
		return nil, fmt.Errorf("未在猎魔临时背包中找到该魔魂")
	}
	ms.Bag = append(ms.Bag, orb)
	return orb, nil
}

// ExtractAllFromHuntBag 按高品阶优先提取猎魔临时背包中的魔魂及碎片到主背包
func (ms *System) ExtractAllFromHuntBag() (extractedOrbs int, extractedFrags int32, remainingOrbs int, err error) {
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
		free := ms.BagCapacity() - ms.UsedBagSlots()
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

			remBag := make([]*Orb, 0, len(ms.HuntBag)-limit)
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
		if maxAdd := ms.MaxExtractableHuntFragments(); maxAdd > 0 {
			take := ms.HuntFragments
			if take > maxAdd {
				take = maxAdd
			}
			extractedFrags = take
			ms.Fragments += take
			ms.HuntFragments -= take
		}
	}

	remainingOrbs = SliceOrbCount(ms.HuntBag)
	if extractedOrbs == 0 && extractedFrags == 0 {
		return 0, 0, remainingOrbs, fmt.Errorf("魔魂主背包空间不足（%d/%d），请先清理、卖出或扩容", ms.UsedBagSlots(), ms.BagCapacity())
	}
	return extractedOrbs, extractedFrags, remainingOrbs, nil
}

// SortBag 按品质、等级、类型整理魔魂主背包
func (ms *System) SortBag() {
	compacted := make([]*Orb, 0, len(ms.Bag))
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

// RollFragmentCount 按概率返回单次猎魔获得的碎片数量（1-5 个）
func RollFragmentCount(roll int) int32 {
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

// RollHuntOutcome 按档位与随机骰子生成单次猎魔产出并写入猎魔临时背包
func (ms *System) RollHuntOutcome(tier int, roll int, fragRoll int) (orb *Orb, frags int32) {
	v := ((roll % HuntRollBase) + HuntRollBase) % HuntRollBase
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
		pill := NewExpPill()
		ms.HuntBag = append(ms.HuntBag, pill)
		return pill, 0
	case "frag":
		addFrags := RollFragmentCount(fragRoll)
		ms.HuntFragments += addFrags
		return nil, addFrags
	default:
		kind := Kinds[(v+int(ms.ExpPool)+len(ms.HuntBag)+len(ms.Bag))%len(Kinds)]
		newOrb := NewOrb(kind.KindID, orbQuality)
		ms.HuntBag = append(ms.HuntBag, newOrb)
		return newOrb, 0
	}
}

// HuntBatchResult 连续猎魔的产出与消耗汇总
type HuntBatchResult struct {
	RollsDone   int
	TongBaoCost int32
	CrystalCost int32
	TotalCost   int32
	Orbs        []*Orb
	PillCount   int
	TotalFrags  int32
	StoppedNote string
}

// ExchangeEntry 碎片兑换商品项
type ExchangeEntry struct {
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

// FormatStatDesc 格式化单颗魔魂的属性文本
func FormatStatDesc(orb *Orb) string {
	if orb == nil {
		return "无"
	}
	kind, ok := FindKind(orb.KindID)
	if !ok {
		return "无"
	}
	val := orb.StatValue()
	if kind.IsPercent {
		if val%100 == 0 {
			return fmt.Sprintf("%s +%d%%", kind.StatName, val/100)
		}
		if val%10 == 0 {
			return fmt.Sprintf("%s +%.1f%%", kind.StatName, float64(val)/100.0)
		}
		return fmt.Sprintf("%s +%.2f%%", kind.StatName, float64(val)/100.0)
	}
	return fmt.Sprintf("%s +%d", kind.StatName, val)
}

// ExchangeCatalog 返回碎片兑换列表（仙品 11 种、精品 11 种与经验丹）
func ExchangeCatalog() []ExchangeEntry {
	entries := make([]ExchangeEntry, 0, len(Kinds)*2+1)
	appendTier := func(quality int8, cost int32) {
		for _, kind := range Kinds {
			lv1 := &Orb{KindID: kind.KindID, Quality: quality, Level: 1}
			entries = append(entries, ExchangeEntry{
				KindID:   kind.KindID,
				Quality:  quality,
				Cost:     cost,
				Name:     kind.Name,
				StatDesc: FormatStatDesc(lv1),
				ProtoID:  ClientProtoID(quality, kind.AtlasXX, kind.FrameFF),
				AtlasXX:  kind.AtlasXX,
				FrameFF:  kind.FrameFF,
			})
		}
	}

	appendTier(config.QualityImmortal, ExCostImmortal)
	appendTier(config.QualityExquisite, ExCostExquisite)
	entries = append(entries, ExchangeEntry{
		KindID:    KindExpPill,
		Quality:   config.QualityFine,
		Cost:      ExCostExpPill,
		Name:      "魔魂经验丹",
		StatDesc:  fmt.Sprintf("卖出可得 %d 魔魂经验", ExpPillValue),
		ProtoID:   ExpPillProtoID,
		AtlasXX:   31,
		FrameFF:   1,
		IsExpPill: true,
	})
	return entries
}

// ExchangeTotalPages 返回碎片兑换列表总页数
func ExchangeTotalPages() int {
	total := len(ExchangeCatalog())
	if total <= 0 {
		return 1
	}
	return (total + ExPageSize - 1) / ExPageSize
}

// ExchangeFromFragments 消耗碎片兑换精品（200）或仙品（500）魔魂
func (ms *System) ExchangeFromFragments(quality int8, kindIdx int) (*Orb, int32, error) {
	var cost int32
	switch quality {
	case config.QualityImmortal:
		cost = ExCostImmortal
	case config.QualityExquisite:
		cost = ExCostExquisite
	default:
		return nil, 0, fmt.Errorf("仅支持使用魔魂碎片兑换精品或仙品魔魂")
	}
	if ms.Fragments < cost {
		return nil, 0, fmt.Errorf("魔魂碎片不足，兑换【%s魔魂】需要 %d 魔魂碎片（当前 %d）", config.QualityTierName(quality), cost, ms.Fragments)
	}
	if ms.BagOrbCount()+1 > ms.BagCapacity() {
		return nil, 0, fmt.Errorf("魔魂背包已放满魔魂，请先佩戴、卖出或扩容")
	}
	ms.Fragments -= cost
	idx := kindIdx % len(Kinds)
	if idx < 0 {
		idx = -idx
	}
	orb := NewOrb(Kinds[idx].KindID, quality)
	ms.Bag = append(ms.Bag, orb)
	return orb, cost, nil
}

// ExchangeExpPillFromFragments 消耗 50 碎片兑换魔魂经验丹
func (ms *System) ExchangeExpPillFromFragments() (*Orb, int32, error) {
	if ms.Fragments < ExCostExpPill {
		return nil, 0, fmt.Errorf("魔魂碎片不足，兑换【魔魂经验丹】需要 %d 魔魂碎片（当前 %d）", ExCostExpPill, ms.Fragments)
	}
	if ms.BagOrbCount()+1 > ms.BagCapacity() {
		return nil, 0, fmt.Errorf("魔魂背包已放满魔魂，请先佩戴、卖出或扩容")
	}
	ms.Fragments -= ExCostExpPill
	pill := NewExpPill()
	ms.Bag = append(ms.Bag, pill)
	return pill, ExCostExpPill, nil
}

// ExchangeByCatalogIndex 按兑换列表索引兑换魔魂或经验丹
func (ms *System) ExchangeByCatalogIndex(catalogIdx int) (*Orb, int32, error) {
	catalog := ExchangeCatalog()
	if catalogIdx < 0 || catalogIdx >= len(catalog) {
		return nil, 0, fmt.Errorf("未选中有效的兑换物品")
	}
	entry := catalog[catalogIdx]
	if entry.IsExpPill {
		return ms.ExchangeExpPillFromFragments()
	}
	for kindIdx, kind := range Kinds {
		if kind.KindID == entry.KindID {
			return ms.ExchangeFromFragments(entry.Quality, kindIdx)
		}
	}
	return nil, 0, fmt.Errorf("未找到对应的魔魂配置")
}

// RandomHuntRolls 生成指定数量的随机猎魔骰子序列
func RandomHuntRolls(count int) [][2]int {
	rolls := make([][2]int, count)
	for i := range rolls {
		rolls[i] = [2]int{rand.Intn(HuntRollBase), rand.Intn(100)}
	}
	return rolls
}
