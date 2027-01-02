package player

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tw_wind/config"
)

type Inventory struct {
	Name     string
	Capacity int16
	Slots    map[int16]*Item
	mu       sync.RWMutex
}

func NewInventory(name string, capacity int16) *Inventory {
	return &Inventory{
		Name:     name,
		Capacity: capacity,
		Slots:    make(map[int16]*Item),
	}
}

// Expand 增加容器格数上限
func (inv *Inventory) Expand(extra int16) {
	inv.mu.Lock()
	defer inv.mu.Unlock()
	inv.Capacity += extra
}

// GetBonusStats 汇总容器内所有物品的属性加成
func (inv *Inventory) GetBonusStats() CombatStats {
	inv.mu.RLock()
	defer inv.mu.RUnlock()

	var total CombatStats
	for _, item := range inv.Slots {
		if item != nil {
			total.Add(item.GetTotalStats())
		}
	}
	return total
}

// GetSlotItem 返回指定装备槽位物品
func (inv *Inventory) GetSlotItem(slot EquipSlot) *Item {
	if inv == nil {
		return nil
	}
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	return inv.Slots[int16(slot)]
}

// GetBonusPoints 汇总容器内物品附加的五维点数
func (inv *Inventory) GetBonusPoints() StatPoints {
	inv.mu.RLock()
	defer inv.mu.RUnlock()

	var total StatPoints
	for _, item := range inv.Slots {
		if item != nil {
			pts := item.GetTotalBonusPoints()
			total.Strength += pts.Strength
			total.Defense += pts.Defense
			total.Vitality += pts.Vitality
			total.Intellect += pts.Intellect
			total.Agility += pts.Agility
		}
	}
	return total
}

const (
	minItemInstanceID int64 = 100000001
	maxItemInstanceID int64 = 799999999
)

var globalItemSeq int64 = minItemInstanceID

func init() {
	globalItemSeq = 100000000 + (time.Now().Unix()%60000)*10000
}

// NextItemInstanceID 生成客户端安全区间内的递增物品实例 ID
func NextItemInstanceID() int64 {
	for {
		cur := atomic.LoadInt64(&globalItemSeq)
		next := cur + 1
		if next >= maxItemInstanceID || next < minItemInstanceID {
			next = minItemInstanceID
		}
		if atomic.CompareAndSwapInt64(&globalItemSeq, cur, next) {
			return next
		}
	}
}

// FindEquippedItem 在已穿装备与三栏法宝中按实例 ID 或模板 ID 查找
func (p *Player) FindEquippedItem(id int64) (*Item, int16, bool) {
	if p == nil {
		return nil, 0, false
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for slot, it := range p.Equipment.Slots {
			if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
				p.Equipment.mu.RUnlock()
				return it, slot, true
			}
		}
		for slot, it := range p.Equipment.Slots {
			if it != nil && it.TemplateID == int32(id) {
				p.Equipment.mu.RUnlock()
				return it, slot, true
			}
		}
		p.Equipment.mu.RUnlock()
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
				return it, int16(EquipSlotTalisman), true
			}
		}
		for _, it := range p.Fabao.Slots {
			if it != nil && it.TemplateID == int32(id) {
				return it, int16(EquipSlotTalisman), true
			}
		}
	}
	return nil, 0, false
}

// FindBagItem 在随身背包中按实例 ID 或模板 ID 查找
func (p *Player) FindBagItem(id int64) (*Item, int16, bool) {
	if p == nil || p.Bag == nil {
		return nil, 0, false
	}
	p.Bag.mu.RLock()
	defer p.Bag.mu.RUnlock()

	for slot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
			return it, slot, true
		}
	}
	targetTemplate := config.NormalizeConsumableTemplateID(int32(id))
	for slot, it := range p.Bag.Slots {
		if it != nil && config.NormalizeConsumableTemplateID(it.TemplateID) == targetTemplate {
			return it, slot, true
		}
	}
	return nil, 0, false
}

// FindItem 在已穿装备与背包中查找物品
func (p *Player) FindItem(id int64) (*Item, bool, int16, bool) {
	if it, slot, ok := p.FindEquippedItem(id); ok {
		return it, true, slot, true
	}
	if it, slot, ok := p.FindBagItem(id); ok {
		return it, false, slot, true
	}
	return nil, false, 0, false
}

// AddBagItem 将物品放入背包首个空位
func (p *Player) AddBagItem(item *Item) (int16, error) {
	if p == nil || p.Bag == nil {
		return 0, fmt.Errorf("随身背包尚未就绪")
	}
	if item == nil {
		return 0, fmt.Errorf("物品为空")
	}

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}

	for i := int16(1); i <= capacity; i++ {
		if _, occupied := p.Bag.Slots[i]; !occupied {
			p.Bag.Slots[i] = item
			return i, nil
		}
	}
	return 0, fmt.Errorf("随身背包已满，无法容纳更多物品")
}

// 背包每行 9 格及页签扩容参数
const (
	BagSlotsPerRow            int16 = 9
	DefaultBagRows            int16 = 3
	DefaultBagCapacity        int16 = DefaultBagRows * BagSlotsPerRow
	MaxBagExpandCount         int8  = 3
	DefaultMaterialRows       int16 = 1
	DefaultMaterialCapacity   int16 = DefaultMaterialRows * BagSlotsPerRow
	MaxMaterialExpandCount    int8  = 5
	MaterialBagGridSlotOffset int16 = 80

	BagTabMain     int8 = 1
	BagTabMaterial int8 = 2
	BagTabQuest    int8 = 4
	BagTabTemp     int8 = 8
)

// ExpectedMaterialBagCapacity 返回角色当前扩容次数对应的材料背包容量
func (p *Player) ExpectedMaterialBagCapacity() int16 {
	if p == nil {
		return DefaultMaterialCapacity
	}
	matExp := p.MaterialExpandCount
	if matExp < 0 {
		matExp = 0
	} else if matExp > MaxMaterialExpandCount {
		matExp = MaxMaterialExpandCount
	}
	return (DefaultMaterialRows + int16(matExp)) * BagSlotsPerRow
}

// EnsureMaterialBag 初始化材料背包并按扩容次数校准容量
func (p *Player) EnsureMaterialBag() *Inventory {
	if p == nil {
		return nil
	}
	expectedCap := p.ExpectedMaterialBagCapacity()
	if p.MaterialBag == nil {
		p.MaterialBag = NewInventory("材料背包", expectedCap)
		return p.MaterialBag
	}
	p.MaterialBag.mu.Lock()
	if p.MaterialBag.Name == "" {
		p.MaterialBag.Name = "材料背包"
	}
	if p.MaterialBag.Slots == nil {
		p.MaterialBag.Slots = make(map[int16]*Item)
	}
	if p.MaterialBag.Capacity < expectedCap {
		p.MaterialBag.Capacity = expectedCap
	}
	p.MaterialBag.mu.Unlock()
	return p.MaterialBag
}

var bagExpandCrystalCosts = [5]int32{20, 50, 100, 180, 300}

// BagExpandCode 返回属性槽位 9 使用的背包扩容编码（百位随身背包，十位材料背包）
func (p *Player) BagExpandCode() int16 {
	if p == nil {
		return 0
	}
	p.mu.RLock()
	bagExp := p.BagExpandCount
	matExp := p.MaterialExpandCount
	p.mu.RUnlock()

	if bagExp < 0 {
		bagExp = 0
	} else if bagExp > MaxBagExpandCount {
		bagExp = MaxBagExpandCount
	}
	if matExp < 0 {
		matExp = 0
	} else if matExp > MaxMaterialExpandCount {
		matExp = MaxMaterialExpandCount
	}
	return int16(bagExp)*100 + int16(matExp)*10
}

// ExpandBagTab 扣仙晶扩容指定背包页签
func (p *Player) ExpandBagTab(tabType int8) (cost int32, newCapacity int16, tabName string, err error) {
	if p == nil {
		return 0, 0, "", fmt.Errorf("角色尚未就绪")
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	switch tabType {
	case BagTabMain:
		if p.BagExpandCount < 0 {
			p.BagExpandCount = 0
		}
		if p.BagExpandCount >= MaxBagExpandCount {
			return 0, 0, "随身背包", fmt.Errorf("随身背包扩容已达上限")
		}
		cost = bagExpandCrystalCosts[p.BagExpandCount]
		if p.Wealth.ImmortalCrystals < cost {
			return 0, 0, "随身背包", fmt.Errorf("仙晶不足，本次扩容需要 %d 仙晶，当前仅有 %d 仙晶", cost, p.Wealth.ImmortalCrystals)
		}
		p.Wealth.ImmortalCrystals -= cost
		p.BagExpandCount++
		newCapacity = (DefaultBagRows + int16(p.BagExpandCount)) * BagSlotsPerRow
		if p.Bag != nil {
			p.Bag.mu.Lock()
			p.Bag.Capacity = newCapacity
			p.Bag.mu.Unlock()
		}
		return cost, newCapacity, "随身背包", nil

	case BagTabMaterial:
		if p.MaterialExpandCount < 0 {
			p.MaterialExpandCount = 0
		}
		if p.MaterialExpandCount >= MaxMaterialExpandCount {
			return 0, 0, "材料背包", fmt.Errorf("材料背包扩容已达上限")
		}
		cost = bagExpandCrystalCosts[p.MaterialExpandCount]
		if p.Wealth.ImmortalCrystals < cost {
			return 0, 0, "材料背包", fmt.Errorf("仙晶不足，本次扩容需要 %d 仙晶，当前仅有 %d 仙晶", cost, p.Wealth.ImmortalCrystals)
		}
		p.Wealth.ImmortalCrystals -= cost
		p.MaterialExpandCount++
		newCapacity = (DefaultMaterialRows + int16(p.MaterialExpandCount)) * BagSlotsPerRow
		if matBag := p.EnsureMaterialBag(); matBag != nil {
			matBag.mu.Lock()
			matBag.Capacity = newCapacity
			matBag.mu.Unlock()
		}
		return cost, newCapacity, "材料背包", nil

	case BagTabQuest, BagTabTemp:
		return 0, 0, "", fmt.Errorf("该背包页签已达扩容上限，无法继续扩容")

	default:
		return 0, 0, "", fmt.Errorf("未知的背包页签类型，无法扩容")
	}
}

// MoveBagItemResult 背包移动或堆叠合并的结果
type MoveBagItemResult struct {
	OK           bool
	Merged       bool
	FromMaterial bool
	Updated      []ConsumableSlotSync
	RemovedID    int64
}

// SplitBagItemResult 拆分背包或材料背包堆叠物品的结果
type SplitBagItemResult struct {
	FromMaterial bool
	Source       ConsumableSlotSync
	Created      ConsumableSlotSync
}

// CloneItem 深度复制物品实例（含资质、镶嵌灵石、特技、特效与扩展字段）
func CloneItem(src *Item, newInstanceID int64, count int32) *Item {
	if src == nil {
		return nil
	}
	dup := *src
	if newInstanceID > 0 {
		dup.InstanceID = newInstanceID
	}
	if count > 0 {
		dup.Count = count
	}
	dup.MaxStack = EffectiveMaxStack(src)

	if len(src.Qualifications) > 0 {
		dup.Qualifications = make([]config.QualificationEntry, len(src.Qualifications))
		copy(dup.Qualifications, src.Qualifications)
	} else {
		dup.Qualifications = nil
	}
	if len(src.InlaidGems) > 0 {
		dup.InlaidGems = make([]InlaidGem, len(src.InlaidGems))
		copy(dup.InlaidGems, src.InlaidGems)
		for i := range dup.InlaidGems {
			if len(src.InlaidGems[i].Qualifications) > 0 {
				dup.InlaidGems[i].Qualifications = make([]config.QualificationEntry, len(src.InlaidGems[i].Qualifications))
				copy(dup.InlaidGems[i].Qualifications, src.InlaidGems[i].Qualifications)
			}
		}
	} else {
		dup.InlaidGems = nil
	}
	if len(src.SpecialSkills) > 0 {
		dup.SpecialSkills = make([]int32, len(src.SpecialSkills))
		copy(dup.SpecialSkills, src.SpecialSkills)
	} else {
		dup.SpecialSkills = nil
	}
	if len(src.SpecialEffects) > 0 {
		dup.SpecialEffects = make([]int32, len(src.SpecialEffects))
		copy(dup.SpecialEffects, src.SpecialEffects)
	} else {
		dup.SpecialEffects = nil
	}
	if src.Ext != nil {
		dup.Ext = make(map[string]any, len(src.Ext))
		for k, v := range src.Ext {
			dup.Ext[k] = v
		}
	} else {
		dup.Ext = nil
	}
	return &dup
}

func cloneItemForSplit(src *Item, newInstanceID int64, count int32) *Item {
	return CloneItem(src, newInstanceID, count)
}

// SplitBagItem 拆分随身背包或材料背包中的可堆叠物品到指定空位或首个可用空位
func (p *Player) SplitBagItem(instanceID int64, splitCount int32, targetGridSlot int16) (SplitBagItemResult, error) {
	if p == nil || instanceID <= 0 || splitCount <= 0 {
		return SplitBagItemResult{}, fmt.Errorf("拆分参数无效")
	}

	var (
		inv        *Inventory
		srcSlot    int16
		gridOffset int16
		defaultCap int16
		bagName    string
		isMatBag   bool
	)

	if p.Bag != nil {
		p.Bag.mu.RLock()
		if _, slot, ok := findItemInInventoryLocked(p.Bag, instanceID); ok {
			inv = p.Bag
			srcSlot = slot
			gridOffset = 0
			defaultCap = DefaultBagCapacity
			bagName = "随身背包"
		}
		p.Bag.mu.RUnlock()
	}

	if inv == nil {
		if matBag := p.EnsureMaterialBag(); matBag != nil {
			matBag.mu.RLock()
			if _, slot, ok := findItemInInventoryLocked(matBag, instanceID); ok {
				inv = matBag
				srcSlot = slot
				gridOffset = MaterialBagGridSlotOffset
				defaultCap = p.ExpectedMaterialBagCapacity()
				bagName = "材料背包"
				isMatBag = true
			}
			matBag.mu.RUnlock()
		}
	}

	if inv == nil {
		return SplitBagItemResult{}, fmt.Errorf("未找到要拆分的物品")
	}

	inv.mu.Lock()
	defer inv.mu.Unlock()

	if inv.Slots == nil {
		inv.Slots = make(map[int16]*Item)
	}
	capacity := inv.Capacity
	if capacity <= 0 {
		capacity = defaultCap
	}

	srcItem := inv.Slots[srcSlot]
	if srcItem == nil || (srcItem.InstanceID != instanceID && int32(srcItem.InstanceID) != int32(instanceID)) {
		var found bool
		srcItem, srcSlot, found = findItemInInventoryLocked(inv, instanceID)
		if !found || srcItem == nil {
			return SplitBagItemResult{}, fmt.Errorf("未找到要拆分的物品")
		}
	}

	if !IsStackableItem(srcItem) {
		return SplitBagItemResult{}, fmt.Errorf("该物品不可拆分")
	}
	if srcItem.Count <= 1 {
		return SplitBagItemResult{}, fmt.Errorf("数量不足，无法拆分")
	}
	if splitCount >= srcItem.Count {
		return SplitBagItemResult{}, fmt.Errorf("拆分数量必须小于当前堆叠数量")
	}

	candidate := int16(0)
	if isMatBag {
		if targetGridSlot >= MaterialBagGridSlotOffset {
			candidate = targetGridSlot - MaterialBagGridSlotOffset + 1
		} else if targetGridSlot >= 0 {
			candidate = targetGridSlot + 1
		}
	} else {
		if targetGridSlot >= 0 && targetGridSlot < MaterialBagGridSlotOffset {
			candidate = targetGridSlot + 1
		}
	}

	var dstSlot int16
	if candidate >= 1 && candidate <= capacity && inv.Slots[candidate] == nil {
		dstSlot = candidate
	} else {
		var hasFree bool
		dstSlot, hasFree = findLowestFreeSlot(inv, capacity)
		if !hasFree {
			return SplitBagItemResult{}, fmt.Errorf("%s空间不足，无法拆分", bagName)
		}
	}

	maxStack := EffectiveMaxStack(srcItem)
	srcItem.MaxStack = maxStack
	srcItem.Count -= splitCount
	newItem := cloneItemForSplit(srcItem, NextItemInstanceID(), splitCount)
	inv.Slots[dstSlot] = newItem

	return SplitBagItemResult{
		FromMaterial: isMatBag,
		Source: ConsumableSlotSync{
			Item:     srcItem,
			GridSlot: gridOffset + srcSlot - 1,
		},
		Created: ConsumableSlotSync{
			Item:     newItem,
			GridSlot: gridOffset + dstSlot - 1,
		},
	}, nil
}

type inventoryItemSortKey struct {
	category    int
	subGroup    int
	tier        int32
	subTier     int32
	templateU32 uint32
	count       int32
	bindRank    int
	instanceID  int64
}

func materialFamilyOrder(family string) int {
	switch family {
	case "纯银":
		return 1
	case "玄铁":
		return 2
	case "灵木":
		return 3
	case "云锦":
		return 4
	case "兽皮":
		return 5
	case "青铜":
		return 6
	case "火精":
		return 7
	default:
		return 99
	}
}

func gemStatOrder(statKey string) int {
	switch statKey {
	case "speed":
		return 1
	case "phys_atk":
		return 2
	case "mag_atk":
		return 3
	case "max_hp":
		return 4
	case "phys_def":
		return 5
	case "mag_def":
		return 6
	case "hit":
		return 7
	case "dodge":
		return 8
	default:
		return 99
	}
}

// buildInventoryItemSortKey 生成背包与仓库整理共用的升序排序键，值小在前、值大在后
func buildInventoryItemSortKey(item *Item) inventoryItemSortKey {
	if item == nil {
		return inventoryItemSortKey{category: 999}
	}
	normID := NormalizeStackTemplateID(item.TemplateID)
	cnt := item.Count
	if cnt <= 0 {
		cnt = 1
	}
	bindRank := 0
	if item.IsBind {
		bindRank = 1
	}
	key := inventoryItemSortKey{
		category:    7,
		templateU32: uint32(normID),
		count:       cnt,
		bindRank:    bindRank,
		instanceID:  item.InstanceID,
	}

	if spec, ok := config.GetPotionSpec(normID); ok && spec != nil {
		key.category = 1
		switch {
		case spec.IsRevive:
			key.subGroup = 3
		case spec.AutoHPPool > 0:
			key.subGroup = 4
			key.tier = 1
		case spec.AutoMPPool > 0:
			key.subGroup = 4
			key.tier = 2
		case spec.GainCultivation > 0:
			key.subGroup = 5
			key.tier = 1
		case spec.GainAura > 0:
			key.subGroup = 5
			key.tier = 2
		case spec.RestoreHP > 0:
			key.subGroup = 1
			key.tier = spec.RestoreHP
		case spec.RestoreMP > 0:
			key.subGroup = 2
			key.tier = spec.RestoreMP
		default:
			key.subGroup = 8
		}
		return key
	}

	if normID == StatRespecPillTemplateID {
		key.category = 1
		key.subGroup = 6
		return key
	}
	if config.IsWingWutongCrystalID(normID) || config.IsCostumeReforgeCrystalID(normID) || config.IsMedusaEggID(normID) {
		key.category = 1
		key.subGroup = 7
		return key
	}
	if hornSpec, ok := config.GetDragonHornSpec(normID); ok && hornSpec != nil {
		key.category = 1
		key.subGroup = 8
		key.tier = int32(hornSpec.Tier)
		return key
	}

	if matTpl, ok := config.GetMaterialTemplate(normID); ok && matTpl != nil {
		key.category = 2
		key.subGroup = materialFamilyOrder(matTpl.Family)
		key.tier = int32(matTpl.Tier)
		return key
	}

	if gemTpl, ok := config.GetGemTemplate(normID); ok && gemTpl != nil {
		key.category = 3
		key.subGroup = gemStatOrder(gemTpl.StatKey)
		key.tier = int32(gemTpl.Level)
		return key
	}

	if featherTpl, ok := config.GetFeatherTemplate(normID); ok && featherTpl != nil {
		key.category = 4
		key.subGroup = 1
		key.tier = int32(featherTpl.Tier)
		return key
	}

	if craftedSpec, ok := config.GetCraftedFeatherSpec(normID); ok && craftedSpec != nil {
		key.category = 5
		key.subGroup = craftedSpec.FrameIndex
		key.tier = int32(item.FeatherTier)
		key.subTier = int32(item.Quality)
		return key
	}

	if IsEquipmentItem(item) {
		key.category = 6
		key.subGroup = int(item.Slot)
		key.tier = int32(item.RequiredLevel)
		key.subTier = int32(EffectiveEquipQuality(item))*10000 + int32(item.EnhanceLevel)*100 + int32(item.AppendLevel)
		return key
	}

	if item.Type == ItemTypeConsumable {
		key.category = 1
		key.subGroup = 8
	}
	return key
}

func compareInventoryItems(a, b *Item) bool {
	ka := buildInventoryItemSortKey(a)
	kb := buildInventoryItemSortKey(b)
	if ka.category != kb.category {
		return ka.category < kb.category
	}
	if ka.subGroup != kb.subGroup {
		return ka.subGroup < kb.subGroup
	}
	if ka.tier != kb.tier {
		return ka.tier < kb.tier
	}
	if ka.subTier != kb.subTier {
		return ka.subTier < kb.subTier
	}
	if ka.templateU32 != kb.templateU32 {
		return ka.templateU32 < kb.templateU32
	}
	if ka.count != kb.count {
		return ka.count < kb.count
	}
	if ka.bindRank != kb.bindRank {
		return ka.bindRank < kb.bindRank
	}
	return ka.instanceID < kb.instanceID
}

// OrganizeInventoryResult 整理背包或仓库（含同类堆叠合并）后的同步结果
type OrganizeInventoryResult struct {
	Synced     []ConsumableSlotSync
	UpdatedIDs map[int64]bool
	RemovedIDs []int64
}

// IsStackableItem 判断物品是否允许堆叠
func IsStackableItem(item *Item) bool {
	if item == nil {
		return false
	}
	if item.Type == ItemTypeEquip || item.Slot != EquipSlotNone {
		return false
	}
	if config.IsCraftedFeatherTemplateID(item.TemplateID) {
		return false
	}
	return item.MaxStack != 1
}

// EffectiveMaxStack 返回物品有效单格最大堆叠数
func EffectiveMaxStack(item *Item) int32 {
	if item == nil || item.MaxStack <= 0 || item.MaxStack > DefaultSynthMaxStack {
		return DefaultSynthMaxStack
	}
	return item.MaxStack
}

type stackMergeKey struct {
	normTemplateID int32
	isBind         bool
}

// MoveOrMergeBagItem 移动、互换或合并背包及材料背包中的物品格位
func (p *Player) MoveOrMergeBagItem(fromSlot, toSlot int16, id1, id2 int64) MoveBagItemResult {
	if p == nil {
		return MoveBagItemResult{}
	}

	var (
		inv        *Inventory
		gridOffset int16
		defaultCap int16
		isMatBag   bool
	)
	if fromSlot >= MaterialBagGridSlotOffset || toSlot >= MaterialBagGridSlotOffset {
		isMatBag = true
		inv = p.EnsureMaterialBag()
		gridOffset = MaterialBagGridSlotOffset
		defaultCap = p.ExpectedMaterialBagCapacity()
	} else {
		inv = p.Bag
		defaultCap = DefaultBagCapacity
	}
	if inv == nil {
		return MoveBagItemResult{}
	}

	fromKey := fromSlot - gridOffset + 1
	toKey := toSlot - gridOffset + 1
	if toKey < 1 {
		return MoveBagItemResult{}
	}

	inv.mu.Lock()
	defer inv.mu.Unlock()

	capacity := inv.Capacity
	if capacity <= 0 {
		capacity = defaultCap
	}
	if toKey > capacity {
		return MoveBagItemResult{}
	}

	if id1 > 0 {
		for slot, it := range inv.Slots {
			if it != nil && (it.InstanceID == id1 || int32(it.InstanceID) == int32(id1)) {
				fromKey = slot
				break
			}
		}
	}
	if fromKey < 1 || fromKey > capacity {
		return MoveBagItemResult{}
	}

	item1, exists1 := inv.Slots[fromKey]
	if !exists1 || item1 == nil {
		return MoveBagItemResult{}
	}

	var item2 *Item
	if id2 > 0 {
		for slot, it := range inv.Slots {
			if it != nil && (it.InstanceID == id2 || int32(it.InstanceID) == int32(id2)) {
				toKey = slot
				item2 = it
				break
			}
		}
	} else {
		item2 = inv.Slots[toKey]
	}

	if fromKey == toKey {
		return MoveBagItemResult{OK: true, FromMaterial: isMatBag}
	}

	// 同模板且同绑定的可堆叠物品拖放到一起时优先合并堆叠
	if item2 != nil && IsStackableItem(item1) && IsStackableItem(item2) &&
		item1.IsBind == item2.IsBind &&
		NormalizeStackTemplateID(item1.TemplateID) == NormalizeStackTemplateID(item2.TemplateID) {
		maxStack := EffectiveMaxStack(item2)
		if item1.Count <= 0 {
			item1.Count = 1
		}
		if item2.Count <= 0 {
			item2.Count = 1
		}
		if item2.Count < maxStack {
			item2.MaxStack = maxStack
			add := maxStack - item2.Count
			if add > item1.Count {
				add = item1.Count
			}
			item2.Count += add
			item1.Count -= add

			res := MoveBagItemResult{
				OK:           true,
				Merged:       true,
				FromMaterial: isMatBag,
				Updated: []ConsumableSlotSync{
					{Item: item2, GridSlot: gridOffset + toKey - 1},
				},
			}
			if item1.Count <= 0 {
				delete(inv.Slots, fromKey)
				res.RemovedID = item1.InstanceID
			} else {
				res.Updated = append(res.Updated, ConsumableSlotSync{
					Item:     item1,
					GridSlot: gridOffset + fromKey - 1,
				})
			}
			return res
		}
	}

	inv.Slots[toKey] = item1
	if item2 != nil {
		inv.Slots[fromKey] = item2
	} else {
		delete(inv.Slots, fromKey)
	}

	return MoveBagItemResult{OK: true, FromMaterial: isMatBag}
}

// MoveBagItem 移动或互换随身背包物品格位
func (p *Player) MoveBagItem(fromSlot, toSlot int16, id1, id2 int64) bool {
	return p.MoveOrMergeBagItem(fromSlot, toSlot, id1, id2).OK
}

func organizeInventoryToEndWithMerge(inv *Inventory, defaultCap int16, gridOffset int16) OrganizeInventoryResult {
	res := OrganizeInventoryResult{
		UpdatedIDs: make(map[int64]bool),
	}
	if inv == nil {
		return res
	}
	inv.mu.Lock()
	defer inv.mu.Unlock()

	capacity := inv.Capacity
	if capacity <= 0 {
		capacity = defaultCap
	}

	slots := make([]int16, 0, len(inv.Slots))
	for slot, it := range inv.Slots {
		if it != nil {
			slots = append(slots, slot)
		}
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })

	// 合并同模板、同绑定的可堆叠物品，并将同类堆叠聚拢到首次出现位置
	type stackGroup struct {
		key      stackMergeKey
		maxStack int32
		items    []*Item
	}
	type orderEntry struct {
		single *Item
		group  *stackGroup
	}

	groups := make(map[stackMergeKey]*stackGroup)
	ordered := make([]orderEntry, 0, len(slots))

	for _, slot := range slots {
		it := inv.Slots[slot]
		if !IsStackableItem(it) {
			ordered = append(ordered, orderEntry{single: it})
			continue
		}
		if it.Count <= 0 {
			it.Count = 1
		}
		key := stackMergeKey{
			normTemplateID: NormalizeStackTemplateID(it.TemplateID),
			isBind:         it.IsBind,
		}
		grp, exists := groups[key]
		if !exists {
			grp = &stackGroup{
				key:      key,
				maxStack: EffectiveMaxStack(it),
				items:    []*Item{it},
			}
			groups[key] = grp
			ordered = append(ordered, orderEntry{group: grp})
		} else {
			grp.items = append(grp.items, it)
		}
	}

	items := make([]*Item, 0, len(slots))
	for _, entry := range ordered {
		if entry.single != nil {
			items = append(items, entry.single)
			continue
		}
		grp := entry.group
		if len(grp.items) == 1 {
			items = append(items, grp.items[0])
			continue
		}

		var total int64
		for _, it := range grp.items {
			total += int64(it.Count)
		}
		maxStack := grp.maxStack
		if maxStack <= 0 {
			maxStack = DefaultSynthMaxStack
		}

		sort.Slice(grp.items, func(i, j int) bool {
			if grp.items[i].Count != grp.items[j].Count {
				return grp.items[i].Count > grp.items[j].Count
			}
			return grp.items[i].InstanceID < grp.items[j].InstanceID
		})

		remain := total
		for _, it := range grp.items {
			if remain <= 0 {
				res.RemovedIDs = append(res.RemovedIDs, it.InstanceID)
				continue
			}
			want := int32(remain)
			if remain > int64(maxStack) {
				want = maxStack
			}
			it.MaxStack = maxStack
			if it.Count != want {
				it.Count = want
				res.UpdatedIDs[it.InstanceID] = true
			}
			remain -= int64(want)
			items = append(items, it)
		}
	}

	sort.Slice(items, func(i, j int) bool {
		return compareInventoryItems(items[i], items[j])
	})

	effectiveCap := capacity
	if int16(len(items)) > effectiveCap {
		effectiveCap = int16(len(items))
	}
	startSlot := effectiveCap - int16(len(items)) + 1

	inv.Slots = make(map[int16]*Item, len(items))
	res.Synced = make([]ConsumableSlotSync, 0, len(items))
	for idx, it := range items {
		newSlot := startSlot + int16(idx)
		inv.Slots[newSlot] = it
		res.Synced = append(res.Synced, ConsumableSlotSync{
			Item:     it,
			GridSlot: gridOffset + newSlot - 1,
		})
	}
	return res
}

func organizeInventoryToEnd(inv *Inventory, defaultCap int16, gridOffset int16) []ConsumableSlotSync {
	return organizeInventoryToEndWithMerge(inv, defaultCap, gridOffset).Synced
}

// OrganizeBag 整理随身背包并合并同类堆叠、靠后排列
func (p *Player) OrganizeBag() []*Item {
	if p == nil || p.Bag == nil {
		return nil
	}
	synced := organizeInventoryToEnd(p.Bag, DefaultBagCapacity, 0)
	items := make([]*Item, 0, len(synced))
	for _, entry := range synced {
		items = append(items, entry.Item)
	}
	return items
}

// OrganizeBagTabWithResult 整理指定背包页签，合并同类堆叠并靠后排列，返回完整的更新与移除明细
func (p *Player) OrganizeBagTabWithResult(tabType int8) OrganizeInventoryResult {
	if p == nil {
		return OrganizeInventoryResult{}
	}
	if tabType == BagTabMaterial {
		matBag := p.EnsureMaterialBag()
		return organizeInventoryToEndWithMerge(matBag, p.ExpectedMaterialBagCapacity(), MaterialBagGridSlotOffset)
	}
	return organizeInventoryToEndWithMerge(p.Bag, DefaultBagCapacity, 0)
}

// OrganizeBagTab 整理指定背包页签并靠后排列
func (p *Player) OrganizeBagTab(tabType int8) []ConsumableSlotSync {
	return p.OrganizeBagTabWithResult(tabType).Synced
}

// RemoveBagItem 按实例 ID 从背包移除物品
func (p *Player) RemoveBagItem(instanceID int64) (*Item, int16, error) {
	if p == nil || p.Bag == nil {
		return nil, 0, fmt.Errorf("角色背包系统未就绪")
	}
	if instanceID <= 0 {
		return nil, 0, fmt.Errorf("随身背包中未找到该物品")
	}

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	for bagSlot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
			delete(p.Bag.Slots, bagSlot)
			return it, bagSlot, nil
		}
	}
	return nil, 0, fmt.Errorf("随身背包中未找到该物品")
}

func removeInventoryItemCount(inv *Inventory, instanceID int64, count int32, notFoundMsg string) (*Item, *Item, int16, error) {
	if inv == nil {
		return nil, nil, 0, fmt.Errorf("%s", notFoundMsg)
	}
	if instanceID <= 0 {
		return nil, nil, 0, fmt.Errorf("%s", notFoundMsg)
	}
	if count <= 0 {
		return nil, nil, 0, fmt.Errorf("扣除数量必须大于 0")
	}

	inv.mu.Lock()
	defer inv.mu.Unlock()

	for slot, it := range inv.Slots {
		if it == nil || (it.InstanceID != instanceID && int32(it.InstanceID) != int32(instanceID)) {
			continue
		}
		avail := it.Count
		if avail <= 0 {
			avail = 1
		}
		if count > avail {
			return nil, nil, 0, fmt.Errorf("物品数量不足（当前 %d，需要 %d）", avail, count)
		}
		if count >= avail {
			delete(inv.Slots, slot)
			return it, nil, slot, nil
		}
		detached := cloneItemForSplit(it, NextItemInstanceID(), count)
		it.Count = avail - count
		return detached, it, slot, nil
	}
	return nil, nil, 0, fmt.Errorf("%s", notFoundMsg)
}

// RemoveBagItemCount 按实例 ID 从随身背包扣除指定数量，全部扣除时返回 nil remaining
func (p *Player) RemoveBagItemCount(instanceID int64, count int32) (*Item, *Item, int16, error) {
	if p == nil || p.Bag == nil {
		return nil, nil, 0, fmt.Errorf("角色背包系统未就绪")
	}
	return removeInventoryItemCount(p.Bag, instanceID, count, "随身背包中未找到该物品")
}

// RemoveMaterialBagItemCount 按实例 ID 从材料背包扣除指定数量，全部扣除时返回 nil remaining
func (p *Player) RemoveMaterialBagItemCount(instanceID int64, count int32) (*Item, *Item, int16, error) {
	if p == nil || p.MaterialBag == nil {
		return nil, nil, 0, fmt.Errorf("材料背包尚未就绪")
	}
	return removeInventoryItemCount(p.MaterialBag, instanceID, count, "材料背包中未找到该物品")
}

// RemoveMaterialBagItem 按实例 ID 从材料背包移除物品
func (p *Player) RemoveMaterialBagItem(instanceID int64) (*Item, int16, error) {
	if p == nil || p.MaterialBag == nil {
		return nil, 0, fmt.Errorf("材料背包尚未就绪")
	}
	if instanceID <= 0 {
		return nil, 0, fmt.Errorf("材料背包中未找到该物品")
	}

	p.MaterialBag.mu.Lock()
	defer p.MaterialBag.mu.Unlock()

	for slot, it := range p.MaterialBag.Slots {
		if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
			delete(p.MaterialBag.Slots, slot)
			return it, slot, nil
		}
	}
	return nil, 0, fmt.Errorf("材料背包中未找到该物品")
}

// EquipItemFromBag 穿戴背包装备并替换原装备回背包
func (p *Player) EquipItemFromBag(instanceID int64) (*Item, *Item, error) {
	if p == nil || p.Bag == nil || p.Equipment == nil {
		return nil, nil, fmt.Errorf("角色装备系统未就绪")
	}

	p.Bag.mu.Lock()
	var bagSlot int16 = -1
	var targetItem *Item
	for slot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID) || it.TemplateID == int32(instanceID)) {
			bagSlot = slot
			targetItem = it
			break
		}
	}

	if targetItem == nil {
		p.Bag.mu.Unlock()
		return nil, nil, fmt.Errorf("随身背包中未找到该物品")
	}

	targetItem.SyncMetaFromTemplate()

	if targetItem.IsFabao() {
		p.Bag.mu.Unlock()
		return nil, nil, fmt.Errorf("法宝请前往人物法宝界面佩戴")
	}

	if targetItem.Slot <= 0 || targetItem.Slot > 17 {
		p.Bag.mu.Unlock()
		return nil, nil, fmt.Errorf("该物品不可作为装备穿戴")
	}

	if err := p.ValidateEquipRequirements(targetItem); err != nil {
		p.Bag.mu.Unlock()
		return nil, nil, err
	}

	delete(p.Bag.Slots, bagSlot)
	p.Bag.mu.Unlock()

	targetItem.CalculateScore()

	p.Equipment.mu.Lock()
	oldItem := p.Equipment.Slots[int16(targetItem.Slot)]
	p.Equipment.Slots[int16(targetItem.Slot)] = targetItem
	p.Equipment.mu.Unlock()

	if oldItem != nil {
		p.Bag.mu.Lock()
		p.Bag.Slots[bagSlot] = oldItem
		p.Bag.mu.Unlock()
	}

	p.RecalculateStats()
	return targetItem, oldItem, nil
}

// UnequipItemToBag 卸下装备放回背包
func (p *Player) UnequipItemToBag(slot EquipSlot, instanceID int64) (*Item, error) {
	if p == nil || p.Bag == nil || p.Equipment == nil {
		return nil, fmt.Errorf("角色装备系统未就绪")
	}

	p.Bag.mu.RLock()
	bagCount := len(p.Bag.Slots)
	capVal := int(p.Bag.Capacity)
	p.Bag.mu.RUnlock()
	if bagCount >= capVal {
		return nil, fmt.Errorf("随身背包已满，请先清理包裹空间")
	}

	p.Equipment.mu.Lock()
	var targetItem *Item
	targetSlot := int16(slot)
	if targetSlot > 0 {
		targetItem = p.Equipment.Slots[targetSlot]
		if targetItem != nil && instanceID > 0 && targetItem.InstanceID != instanceID && int32(targetItem.InstanceID) != int32(instanceID) && targetItem.TemplateID != int32(instanceID) {
			targetItem = nil
		}
	}
	if targetItem == nil && instanceID > 0 {
		for s, it := range p.Equipment.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID) || it.TemplateID == int32(instanceID)) {
				targetSlot = s
				targetItem = it
				break
			}
		}
	}

	if targetItem == nil {
		p.Equipment.mu.Unlock()
		return nil, fmt.Errorf("未找到穿戴在身的对应装备")
	}

	delete(p.Equipment.Slots, targetSlot)
	p.Equipment.mu.Unlock()

	if _, err := p.AddBagItem(targetItem); err != nil {
		p.Equipment.mu.Lock()
		p.Equipment.Slots[targetSlot] = targetItem
		p.Equipment.mu.Unlock()
		return nil, err
	}

	p.RecalculateStats()
	return targetItem, nil
}

// CheckBagCapacityForPurchase 检查背包空间是否足够容纳指定数量商品
func (p *Player) CheckBagCapacityForPurchase(prototypeID int32, isGear bool, quantity int32) (canFit bool, maxCanFit int32, neededSlots int, freeSlots int) {
	if p == nil || p.Bag == nil || quantity <= 0 {
		return false, 0, 0, 0
	}

	inv := p.Bag
	defaultCap := DefaultBagCapacity
	if !isGear && config.IsMaterialTemplateID(prototypeID) {
		inv = p.EnsureMaterialBag()
		defaultCap = p.ExpectedMaterialBagCapacity()
	}
	if inv == nil {
		return false, 0, 0, 0
	}

	inv.mu.RLock()
	defer inv.mu.RUnlock()

	capacity := inv.Capacity
	if capacity <= 0 {
		capacity = defaultCap
	}

	if isGear {
		for slot := int16(1); slot <= capacity; slot++ {
			if it, exists := inv.Slots[slot]; !exists || it == nil {
				freeSlots++
			}
		}
		neededSlots = int(quantity)
		maxCanFit = int32(freeSlots)
		return freeSlots >= int(quantity), maxCanFit, neededSlots, freeSlots
	}

	const defaultMaxStack int32 = 99
	normProto := config.NormalizeItemTemplateID(prototypeID)
	var partialRoom int64
	for slot := int16(1); slot <= capacity; slot++ {
		it, exists := inv.Slots[slot]
		if !exists || it == nil {
			freeSlots++
			continue
		}
		if it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.IsBind {
			continue
		}
		if config.NormalizeItemTemplateID(it.TemplateID) != normProto {
			continue
		}
		maxStack := it.MaxStack
		if maxStack <= 0 {
			maxStack = defaultMaxStack
		}
		if it.Count < maxStack {
			partialRoom += int64(maxStack - it.Count)
		}
	}

	totalRoom := partialRoom + int64(freeSlots)*int64(defaultMaxStack)
	if totalRoom > math.MaxInt32 {
		maxCanFit = math.MaxInt32
	} else {
		maxCanFit = int32(totalRoom)
	}
	remain := int64(quantity) - partialRoom
	if remain > 0 {
		neededSlots = int((remain + int64(defaultMaxStack) - 1) / int64(defaultMaxStack))
	}
	return int64(quantity) <= totalRoom, maxCanFit, neededSlots, freeSlots
}

// AddMaterialStack 按绑定状态向材料背包堆叠写入材料
func (p *Player) AddMaterialStack(templateID int32, name string, count int32, bind bool) ([]ConsumableSlotSync, error) {
	if p == nil {
		return nil, fmt.Errorf("材料背包尚未就绪")
	}
	matBag := p.EnsureMaterialBag()
	return addStackWithBind(matBag, p.ExpectedMaterialBagCapacity(), MaterialBagGridSlotOffset, "材料背包", templateID, name, count, bind)
}

// AddBagStackWithBind 按绑定状态向随身背包堆叠写入物品
func (p *Player) AddBagStackWithBind(templateID int32, name string, count int32, bind bool) ([]ConsumableSlotSync, error) {
	if p == nil || p.Bag == nil {
		return nil, fmt.Errorf("随身背包尚未就绪")
	}
	return addStackWithBind(p.Bag, DefaultBagCapacity, 0, "随身背包", templateID, name, count, bind)
}

// FindSynthSourceItem 在背包或材料背包中按实例 ID 查找合成源物品
func (p *Player) FindSynthSourceItem(instanceID int64) (item *Item, isMaterialBag bool, slot int16, ok bool) {
	if p == nil || instanceID <= 0 {
		return nil, false, 0, false
	}
	if p.Bag != nil {
		p.Bag.mu.RLock()
		for s, it := range p.Bag.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
				p.Bag.mu.RUnlock()
				return it, false, s, true
			}
		}
		p.Bag.mu.RUnlock()
	}
	if p.MaterialBag != nil {
		p.MaterialBag.mu.RLock()
		for s, it := range p.MaterialBag.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
				p.MaterialBag.mu.RUnlock()
				return it, true, s, true
			}
		}
		p.MaterialBag.mu.RUnlock()
	}
	return nil, false, 0, false
}

// CountSynthMaterials 统计容器中指定模板与绑定状态的材料总数
func (p *Player) CountSynthMaterials(templateID int32, isMaterialBag bool, bind bool) int32 {
	if p == nil || templateID == 0 {
		return 0
	}
	var inv *Inventory
	if isMaterialBag {
		inv = p.MaterialBag
	} else {
		inv = p.Bag
	}
	if inv == nil {
		return 0
	}

	normID := NormalizeStackTemplateID(templateID)
	inv.mu.RLock()
	defer inv.mu.RUnlock()

	var total int64
	for _, it := range inv.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.Count <= 0 {
			continue
		}
		if it.IsBind != bind {
			continue
		}
		if NormalizeStackTemplateID(it.TemplateID) == normID {
			total += int64(it.Count)
		}
	}
	if total > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(total)
}

// CanFitSynthOutput 检查容器是否能容纳指定数量的合成产出
func (p *Player) CanFitSynthOutput(templateID int32, isMaterialBag bool, count int32, bind bool) bool {
	if p == nil {
		return false
	}
	if count <= 0 {
		return true
	}
	var (
		inv        *Inventory
		defaultCap int16
	)
	if isMaterialBag {
		inv = p.EnsureMaterialBag()
		defaultCap = p.ExpectedMaterialBagCapacity()
	} else {
		inv = p.Bag
		defaultCap = DefaultBagCapacity
	}
	if inv == nil {
		return false
	}

	normID := NormalizeStackTemplateID(templateID)
	inv.mu.RLock()
	defer inv.mu.RUnlock()

	capacity := inv.Capacity
	if capacity <= 0 {
		capacity = defaultCap
	}
	var freeRoom int64
	for slot := int16(1); slot <= capacity; slot++ {
		it, exists := inv.Slots[slot]
		if !exists || it == nil {
			freeRoom += int64(DefaultSynthMaxStack)
			continue
		}
		if it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.IsBind != bind {
			continue
		}
		if NormalizeStackTemplateID(it.TemplateID) != normID {
			continue
		}
		maxStack := it.MaxStack
		if maxStack <= 0 {
			maxStack = DefaultSynthMaxStack
		}
		if it.Count < maxStack {
			freeRoom += int64(maxStack - it.Count)
		}
	}
	return freeRoom >= int64(count)
}

// ConsumeSynthMaterials 扣减指定模板与绑定状态的材料（优先消耗 primaryInstanceID）
func (p *Player) ConsumeSynthMaterials(primaryInstanceID int64, templateID int32, isMaterialBag bool, bind bool, count int32) (removedIDs []int64, updated []ConsumableSlotSync, err error) {
	if p == nil {
		return nil, nil, fmt.Errorf("角色尚未就绪")
	}
	if count <= 0 {
		return nil, nil, fmt.Errorf("消耗数量必须大于 0")
	}
	var (
		inv        *Inventory
		gridOffset int16
		bagName    string
	)
	if isMaterialBag {
		inv = p.MaterialBag
		gridOffset = MaterialBagGridSlotOffset
		bagName = "材料背包"
	} else {
		inv = p.Bag
		gridOffset = 0
		bagName = "随身背包"
	}
	if inv == nil {
		return nil, nil, fmt.Errorf("%s尚未就绪", bagName)
	}

	normID := NormalizeStackTemplateID(templateID)
	inv.mu.Lock()
	defer inv.mu.Unlock()

	type slotItem struct {
		slot int16
		item *Item
	}
	var primary *slotItem
	var others []slotItem
	var totalAvailable int64

	for slot, it := range inv.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.Count <= 0 {
			continue
		}
		if it.IsBind != bind {
			continue
		}
		if NormalizeStackTemplateID(it.TemplateID) != normID {
			continue
		}
		totalAvailable += int64(it.Count)
		if primaryInstanceID > 0 && primary == nil && (it.InstanceID == primaryInstanceID || int32(it.InstanceID) == int32(primaryInstanceID)) {
			entry := slotItem{slot: slot, item: it}
			primary = &entry
		} else {
			others = append(others, slotItem{slot: slot, item: it})
		}
	}

	if totalAvailable < int64(count) {
		return nil, nil, fmt.Errorf("材料数量不足（当前共有 %d 个，需要 %d 个）", totalAvailable, count)
	}

	sort.Slice(others, func(i, j int) bool {
		return others[i].slot < others[j].slot
	})

	ordered := make([]slotItem, 0, len(others)+1)
	if primary != nil {
		ordered = append(ordered, *primary)
	}
	ordered = append(ordered, others...)

	remain := count
	for _, entry := range ordered {
		if remain <= 0 {
			break
		}
		it := entry.item
		take := it.Count
		if take > remain {
			take = remain
		}
		remain -= take
		if it.Count > take {
			it.Count -= take
			gSlot := gridOffset + entry.slot - 1
			if gSlot < gridOffset {
				gSlot = gridOffset
			}
			updated = append(updated, ConsumableSlotSync{
				Item:     it,
				GridSlot: gSlot,
			})
		} else {
			delete(inv.Slots, entry.slot)
			removedIDs = append(removedIDs, it.InstanceID)
		}
	}

	return removedIDs, updated, nil
}

func (p *Player) AddBagConsumable(prototypeID int32, name string, count int32, description string) error {
	if count <= 0 {
		return nil
	}
	if p == nil || p.Bag == nil {
		return fmt.Errorf("随身背包尚未就绪")
	}

	prototypeID = config.NormalizeItemTemplateID(prototypeID)
	if config.IsMaterialTemplateID(prototypeID) {
		_, err := p.AddMaterialStack(prototypeID, name, count, false)
		return err
	}
	const defaultMaxStack int32 = 99
	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}

	var partialStacks []*Item
	var freeRoom int64
	var emptySlots []int16
	for slot := int16(1); slot <= capacity; slot++ {
		it, exists := p.Bag.Slots[slot]
		if !exists || it == nil {
			emptySlots = append(emptySlots, slot)
			freeRoom += int64(defaultMaxStack)
			continue
		}
		if it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.IsBind || config.NormalizeItemTemplateID(it.TemplateID) != prototypeID {
			continue
		}
		maxStack := it.MaxStack
		if maxStack <= 0 {
			maxStack = defaultMaxStack
		}
		if it.Count < maxStack {
			partialStacks = append(partialStacks, it)
			freeRoom += int64(maxStack - it.Count)
		}
	}

	if freeRoom < int64(count) {
		return fmt.Errorf("随身背包已满，无法容纳更多物品")
	}

	remain := count
	for _, it := range partialStacks {
		if remain <= 0 {
			break
		}
		it.TemplateID = prototypeID
		if config.IsGemTemplateID(prototypeID) || config.IsFeatherTemplateID(prototypeID) {
			it.Type = ItemTypeGeneral
		}
		maxStack := it.MaxStack
		if maxStack <= 0 {
			maxStack = defaultMaxStack
			it.MaxStack = maxStack
		}
		add := maxStack - it.Count
		if add > remain {
			add = remain
		}
		it.Count += add
		remain -= add
	}

	itemType := ItemTypeConsumable
	if config.IsGemTemplateID(prototypeID) || config.IsFeatherTemplateID(prototypeID) {
		itemType = ItemTypeGeneral
	}
	for _, slot := range emptySlots {
		if remain <= 0 {
			break
		}
		stackCnt := remain
		if stackCnt > defaultMaxStack {
			stackCnt = defaultMaxStack
		}
		item := &Item{
			InstanceID: NextItemInstanceID(),
			TemplateID: prototypeID,
			Name:       name,
			Type:       itemType,
			Slot:       EquipSlotNone,
			Count:      stackCnt,
			MaxStack:   defaultMaxStack,
		}
		if spec, ok := config.GetPotionSpec(prototypeID); ok && spec != nil {
			item.Stats.MaxHP = spec.RestoreHP
			item.Stats.MaxMP = spec.RestoreMP
		} else if prototypeID == 1000001 || strings.Contains(name, "金创药") {
			item.Stats.MaxHP = 300
		} else if prototypeID == 1000002 || strings.Contains(name, "回气丹") {
			item.Stats.MaxMP = 150
		}
		if description != "" {
			item.Ext = map[string]any{"description": description}
		}
		p.Bag.Slots[slot] = item
		remain -= stackCnt
	}
	return nil
}

// ResolveConsumableRestore 返回消耗品单次恢复的气血与法力
func ResolveConsumableRestore(item *Item) (hpGain, mpGain int32) {
	if item == nil {
		return 0, 0
	}
	hpGain = item.Stats.MaxHP
	mpGain = item.Stats.MaxMP
	if hpGain <= 0 && mpGain <= 0 {
		if spec, ok := config.GetPotionSpec(item.TemplateID); ok && spec != nil {
			hpGain = spec.RestoreHP
			mpGain = spec.RestoreMP
		}
	}
	if hpGain <= 0 && strings.Contains(item.Name, "金创药") {
		hpGain = 300
	}
	if mpGain <= 0 && strings.Contains(item.Name, "回气丹") {
		mpGain = 150
	}
	return hpGain, mpGain
}

// ConsumeBagConsumableWithSync 消耗一个背包非装备道具，返回剩余数量与网格索引
func (p *Player) ConsumeBagConsumableWithSync(id int64) (*Item, int16, int16, bool) {
	if p == nil || p.Bag == nil || id <= 0 {
		return nil, 0, 0, false
	}

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	consumeAt := func(slot int16, it *Item) (*Item, int16, int16, bool) {
		remaining := int16(0)
		if it.Count > 1 {
			it.Count--
			remaining = int16(it.Count)
		} else {
			delete(p.Bag.Slots, slot)
		}
		gridSlot := slot - 1
		if gridSlot < 0 {
			gridSlot = 0
		}
		return it, remaining, gridSlot, true
	}

	for slot, it := range p.Bag.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone {
			continue
		}
		if it.InstanceID == id || int32(it.InstanceID) == int32(id) {
			return consumeAt(slot, it)
		}
	}
	for slot, it := range p.Bag.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone {
			continue
		}
		if it.TemplateID == int32(id) {
			return consumeAt(slot, it)
		}
	}
	return nil, 0, 0, false
}

// ConsumeBagConsumable 消耗一个背包非装备道具
func (p *Player) ConsumeBagConsumable(id int64) (*Item, bool) {
	it, _, _, ok := p.ConsumeBagConsumableWithSync(id)
	return it, ok
}

// RestoreConsumedBagItem 归还因中途被控等原因取消结算的单个消耗品，返回存放的物品与 0 起始网格索引
func (p *Player) RestoreConsumedBagItem(item *Item, preferredGridSlot int16) (*Item, int16, bool) {
	if p == nil || p.Bag == nil || item == nil {
		return nil, 0, false
	}

	const defaultMaxStack int32 = 99
	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}
	if p.Bag.Slots == nil {
		p.Bag.Slots = make(map[int16]*Item)
	}

	slot := preferredGridSlot + 1
	if slot >= 1 && slot <= capacity {
		if existing, ok := p.Bag.Slots[slot]; ok && existing != nil {
			if existing == item || existing.InstanceID == item.InstanceID {
				existing.Count++
				return existing, preferredGridSlot, true
			}
		} else {
			item.Count = 1
			p.Bag.Slots[slot] = item
			return item, preferredGridSlot, true
		}
	}

	targetTpl := config.NormalizeItemTemplateID(item.TemplateID)
	for s := int16(1); s <= capacity; s++ {
		existing := p.Bag.Slots[s]
		if existing == nil || existing.Type == ItemTypeEquip || existing.Slot != EquipSlotNone || existing.IsBind != item.IsBind {
			continue
		}
		if config.NormalizeItemTemplateID(existing.TemplateID) != targetTpl {
			continue
		}
		maxStack := existing.MaxStack
		if maxStack <= 0 {
			maxStack = defaultMaxStack
		}
		if existing.Count < maxStack {
			existing.Count++
			return existing, s - 1, true
		}
	}

	for s := int16(1); s <= capacity; s++ {
		if p.Bag.Slots[s] == nil {
			item.Count = 1
			p.Bag.Slots[s] = item
			return item, s - 1, true
		}
	}
	return nil, 0, false
}

// ConsumableSlotSync 物品变更后需要同步给客户端的背包格位（GridSlot: 背包 0..79，材料背包 80..139）
type ConsumableSlotSync struct {
	Item     *Item
	GridSlot int16
}

const DefaultSynthMaxStack int32 = 99

// NormalizeStackTemplateID 返回用于堆叠判定的归一化模板 ID
func NormalizeStackTemplateID(templateID int32) int32 {
	return config.NormalizeItemTemplateID(templateID)
}

func resolveSynthStackName(templateID int32, fallback string) string {
	if fallback != "" {
		return fallback
	}
	if matTpl, ok := config.GetMaterialTemplate(templateID); ok && matTpl != nil {
		return matTpl.Name
	}
	if gemTpl, ok := config.GetGemTemplate(templateID); ok && gemTpl != nil {
		return gemTpl.Name
	}
	if featherTpl, ok := config.GetFeatherTemplate(templateID); ok && featherTpl != nil {
		return featherTpl.Name
	}
	if potionSpec, ok := config.GetPotionSpec(templateID); ok && potionSpec != nil {
		return potionSpec.Name
	}
	return fallback
}

func addStackWithBind(inv *Inventory, defaultCap int16, gridOffset int16, bagName string, templateID int32, name string, count int32, bind bool) ([]ConsumableSlotSync, error) {
	if count <= 0 {
		return nil, nil
	}
	if inv == nil {
		return nil, fmt.Errorf("%s尚未就绪", bagName)
	}

	normID := NormalizeStackTemplateID(templateID)
	resolvedName := resolveSynthStackName(normID, name)

	inv.mu.Lock()
	defer inv.mu.Unlock()

	if inv.Slots == nil {
		inv.Slots = make(map[int16]*Item)
	}
	capacity := inv.Capacity
	if capacity <= 0 {
		capacity = defaultCap
	}

	type partialEntry struct {
		slot int16
		item *Item
	}
	var partialSlots []partialEntry
	var emptySlots []int16
	var freeRoom int64

	for slot := int16(1); slot <= capacity; slot++ {
		it, exists := inv.Slots[slot]
		if !exists || it == nil {
			emptySlots = append(emptySlots, slot)
			freeRoom += int64(DefaultSynthMaxStack)
			continue
		}
		if it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.IsBind != bind {
			continue
		}
		if NormalizeStackTemplateID(it.TemplateID) != normID {
			continue
		}
		maxStack := it.MaxStack
		if maxStack <= 0 {
			maxStack = DefaultSynthMaxStack
		}
		if it.Count < maxStack {
			partialSlots = append(partialSlots, partialEntry{slot: slot, item: it})
			freeRoom += int64(maxStack - it.Count)
		}
	}

	if freeRoom < int64(count) {
		return nil, fmt.Errorf("%s已满，无法容纳更多物品", bagName)
	}

	var synced []ConsumableSlotSync
	remain := count

	for _, entry := range partialSlots {
		if remain <= 0 {
			break
		}
		it := entry.item
		it.TemplateID = normID
		if it.Name == "" && resolvedName != "" {
			it.Name = resolvedName
		}
		maxStack := it.MaxStack
		if maxStack <= 0 {
			maxStack = DefaultSynthMaxStack
			it.MaxStack = maxStack
		}
		add := maxStack - it.Count
		if add > remain {
			add = remain
		}
		it.Count += add
		remain -= add
		synced = append(synced, ConsumableSlotSync{
			Item:     it,
			GridSlot: gridOffset + entry.slot - 1,
		})
	}

	itemType := ItemTypeGeneral
	if _, ok := config.GetPotionSpec(normID); ok {
		itemType = ItemTypeConsumable
	}

	for _, slot := range emptySlots {
		if remain <= 0 {
			break
		}
		stackCnt := remain
		if stackCnt > DefaultSynthMaxStack {
			stackCnt = DefaultSynthMaxStack
		}
		item := &Item{
			InstanceID: NextItemInstanceID(),
			TemplateID: normID,
			Name:       resolvedName,
			Type:       itemType,
			Slot:       EquipSlotNone,
			Count:      stackCnt,
			MaxStack:   DefaultSynthMaxStack,
			IsBind:     bind,
		}
		inv.Slots[slot] = item
		synced = append(synced, ConsumableSlotSync{
			Item:     item,
			GridSlot: gridOffset + slot - 1,
		})
		remain -= stackCnt
	}

	return synced, nil
}

// ConsumableUseResult 使用背包消耗品后的结果
type ConsumableUseResult struct {
	Item              *Item
	UsedCount         int32
	HPRestored        int32
	MPRestored        int32
	CultivationGained int32
	AuraGained        int32
	AutoHPPoolAdded   int64
	AutoMPPoolAdded   int64
	AutoHPPoolTotal   int64
	AutoMPPoolTotal   int64
	PetHPRestored     int32
	PetMPRestored     int32
	Remaining         int16
	GridSlot          int16
	RemovedIDs        []int64
	UpdatedItems      []ConsumableSlotSync
}

// PostBattleAutoRestoreResult 战斗结束后自动回血与回蓝储备的结算结果
type PostBattleAutoRestoreResult struct {
	HPRestored    int32
	MPRestored    int32
	PetHPRestored int32
	PetMPRestored int32
	HPRemaining   int64
	MPRemaining   int64
	HPExhausted   bool
	MPExhausted   bool
}

// consumeAutoRestorePool 从自动回血或回蓝药包储备中扣除消耗并返回实际恢复量，佩戴神农项链时按 1.3 倍计算回复量
func consumeAutoRestorePool(cur, max int32, pool *int64, usedTotal *int64, hasShenNong bool) int32 {
	if pool == nil || *pool <= 0 || max <= cur {
		return 0
	}
	need := max - cur
	if !hasShenNong {
		used := int64(need)
		if used > *pool {
			used = *pool
		}
		*pool -= used
		if usedTotal != nil {
			*usedTotal += used
		}
		return int32(used)
	}
	poolNeed := int64(math.Ceil(float64(need) / (1.0 + battleShenNongHealBonus)))
	if poolNeed < 1 {
		poolNeed = 1
	}
	used := poolNeed
	if used > *pool {
		used = *pool
	}
	restored := config.ApplyHealBonus(int32(used), battleShenNongHealBonus, battleShenNongHealBonus)
	if restored > need {
		restored = need
	}
	*pool -= used
	if usedTotal != nil {
		*usedTotal += used
	}
	return restored
}

// ApplyPostBattleAutoRestore 战斗结束后按大红药包与大蓝药包储备自动补满人物与出战宠物的气血和法力
func (p *Player) ApplyPostBattleAutoRestore() PostBattleAutoRestoreResult {
	var res PostBattleAutoRestoreResult
	if p == nil {
		return res
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	hasShenNong := collectPlayerEquipEffects(p).HasShenNong

	if p.AutoHeal.AutoHPPool > 0 && p.TotalStats.MaxHP > p.HP {
		restored := consumeAutoRestorePool(p.HP, p.TotalStats.MaxHP, &p.AutoHeal.AutoHPPool, &p.AutoHeal.AutoHPUsed, hasShenNong)
		p.HP += restored
		res.HPRestored = restored
		res.HPRemaining = p.AutoHeal.AutoHPPool
		res.HPExhausted = p.AutoHeal.AutoHPPool <= 0
	}
	if p.AutoHeal.AutoMPPool > 0 && p.TotalStats.MaxMP > p.MP {
		restored := consumeAutoRestorePool(p.MP, p.TotalStats.MaxMP, &p.AutoHeal.AutoMPPool, &p.AutoHeal.AutoMPUsed, hasShenNong)
		p.MP += restored
		res.MPRestored = restored
		res.MPRemaining = p.AutoHeal.AutoMPPool
		res.MPExhausted = p.AutoHeal.AutoMPPool <= 0
	}

	if activePet := p.ActivePetLocked(); activePet != nil {
		if p.AutoHeal.AutoHPPool > 0 && activePet.MaxHP > activePet.HP {
			restored := consumeAutoRestorePool(activePet.HP, activePet.MaxHP, &p.AutoHeal.AutoHPPool, &p.AutoHeal.AutoHPUsed, hasShenNong)
			activePet.HP += restored
			res.PetHPRestored = restored
			res.HPRemaining = p.AutoHeal.AutoHPPool
			res.HPExhausted = p.AutoHeal.AutoHPPool <= 0
		}
		if p.AutoHeal.AutoMPPool > 0 && activePet.MaxMP > activePet.MP {
			restored := consumeAutoRestorePool(activePet.MP, activePet.MaxMP, &p.AutoHeal.AutoMPPool, &p.AutoHeal.AutoMPUsed, hasShenNong)
			activePet.MP += restored
			res.PetMPRestored = restored
			res.MPRemaining = p.AutoHeal.AutoMPPool
			res.MPExhausted = p.AutoHeal.AutoMPPool <= 0
		}
	}
	return res
}

// CountBagConsumableByTemplate 统计背包中指定模板的可直接使用消耗品数量
func (p *Player) CountBagConsumableByTemplate(templateID int32) int32 {
	if p == nil || p.Bag == nil {
		return 0
	}
	normProto := config.NormalizeItemTemplateID(templateID)
	p.Bag.mu.RLock()
	defer p.Bag.mu.RUnlock()

	var total int64
	for _, it := range p.Bag.Slots {
		if it == nil || it.Type != ItemTypeConsumable || it.Slot != EquipSlotNone || it.Count <= 0 {
			continue
		}
		if config.NormalizeItemTemplateID(it.TemplateID) == normProto {
			total += int64(it.Count)
		}
	}
	if total > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(total)
}

func addInt32Clamped(cur int32, delta int64) (nextVal, gained int32) {
	if delta <= 0 {
		return cur, 0
	}
	sum := int64(cur) + delta
	if sum > math.MaxInt32 {
		sum = math.MaxInt32
	}
	if sum < int64(cur) {
		return cur, 0
	}
	return int32(sum), int32(sum - int64(cur))
}

// UseBagConsumable 使用 1 个背包消耗品
func (p *Player) UseBagConsumable(instanceID int64) (ConsumableUseResult, error) {
	return p.UseBagConsumableCount(instanceID, 1)
}

// UseBagConsumableCount 批量使用指定数量的背包消耗品
func (p *Player) UseBagConsumableCount(instanceID int64, count int32) (ConsumableUseResult, error) {
	var res ConsumableUseResult
	if p == nil || p.Bag == nil || instanceID <= 0 {
		return res, fmt.Errorf("未找到要使用的物品")
	}
	if count <= 0 {
		return res, fmt.Errorf("使用数量必须大于 0")
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	hasShenNong := collectPlayerEquipEffects(p).HasShenNong
	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	var (
		targetSlot int16
		targetItem *Item
	)
	for slot, it := range p.Bag.Slots {
		if it == nil || it.Type != ItemTypeConsumable || it.Slot != EquipSlotNone {
			continue
		}
		if it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID) {
			targetSlot = slot
			targetItem = it
			break
		}
	}
	if targetItem == nil {
		return res, fmt.Errorf("该物品无法直接使用")
	}
	if config.IsWingWutongCrystalID(targetItem.TemplateID) {
		return res, fmt.Errorf("仙级梧桐晶需在羽翼洗练界面对羽翼使用")
	}
	if config.IsCostumeReforgeCrystalID(targetItem.TemplateID) {
		return res, fmt.Errorf("霓裳灵晶需在时装洗炼界面对时装使用")
	}
	if config.IsMedusaEggID(targetItem.TemplateID) {
		return res, fmt.Errorf("请在随身背包中直接使用小蛇怪孵化宠物")
	}
	if hornSpec, ok := config.GetDragonHornSpec(targetItem.TemplateID); ok && hornSpec != nil {
		return res, fmt.Errorf("%s需在装备镶嵌界面开启凹槽", hornSpec.Name)
	}
	usedCount := count
	if spec, ok := config.GetPotionSpec(targetItem.TemplateID); ok && spec != nil && (spec.GainCultivation > 0 || spec.GainAura > 0) && spec.RestoreHP <= 0 && spec.RestoreMP <= 0 {
		type bagSlotItem struct {
			slot int16
			item *Item
		}
		targetNormProto := config.NormalizeItemTemplateID(targetItem.TemplateID)
		matchedSlots := []bagSlotItem{{slot: targetSlot, item: targetItem}}
		var otherSlots []bagSlotItem
		totalAvailable := int64(targetItem.Count)
		for slot, it := range p.Bag.Slots {
			if slot == targetSlot || it == nil || it.Type != ItemTypeConsumable || it.Slot != EquipSlotNone || it.Count <= 0 {
				continue
			}
			if config.NormalizeItemTemplateID(it.TemplateID) == targetNormProto {
				otherSlots = append(otherSlots, bagSlotItem{slot: slot, item: it})
				totalAvailable += int64(it.Count)
			}
		}
		sort.Slice(otherSlots, func(i, j int) bool {
			return otherSlots[i].slot < otherSlots[j].slot
		})
		matchedSlots = append(matchedSlots, otherSlots...)

		if int64(count) > totalAvailable {
			return res, fmt.Errorf("背包中【%s】数量不足（当前共有 %d 个）", targetItem.Name, totalAvailable)
		}

		cultDelta := int64(spec.GainCultivation) * int64(usedCount)
		auraDelta := int64(spec.GainAura) * int64(usedCount)
		p.Wealth.Cultivation, res.CultivationGained = addInt32Clamped(p.Wealth.Cultivation, cultDelta)
		p.Wealth.Aura, res.AuraGained = addInt32Clamped(p.Wealth.Aura, auraDelta)
		if res.CultivationGained <= 0 && res.AuraGained <= 0 {
			return res, fmt.Errorf("当前数值已达上限，无需使用【%s】", targetItem.Name)
		}

		remainToConsume := usedCount
		remaining := int16(0)
		for _, entry := range matchedSlots {
			if remainToConsume <= 0 {
				break
			}
			it := entry.item
			take := it.Count
			if take > remainToConsume {
				take = remainToConsume
			}
			remainToConsume -= take
			gSlot := entry.slot - 1
			if gSlot < 0 {
				gSlot = 0
			}
			if it.Count > take {
				it.Count -= take
				if entry.slot == targetSlot {
					remaining = int16(it.Count)
				}
				res.UpdatedItems = append(res.UpdatedItems, ConsumableSlotSync{Item: it, GridSlot: gSlot})
			} else {
				delete(p.Bag.Slots, entry.slot)
				res.RemovedIDs = append(res.RemovedIDs, it.InstanceID)
			}
		}
		gridSlot := targetSlot - 1
		if gridSlot < 0 {
			gridSlot = 0
		}
		res.Item = targetItem
		res.UsedCount = usedCount
		res.Remaining = remaining
		res.GridSlot = gridSlot
		return res, nil
	}

	if count > targetItem.Count {
		return res, fmt.Errorf("背包中【%s】数量不足（当前仅有 %d 个）", targetItem.Name, targetItem.Count)
	}
	if usedCount > 1 {
		return res, fmt.Errorf("【%s】暂不支持批量使用", targetItem.Name)
	}
	if spec, ok := config.GetPotionSpec(targetItem.TemplateID); ok && spec != nil && (spec.AutoHPPool > 0 || spec.AutoMPPool > 0) {
		activePet := p.ActivePetLocked()
		if spec.AutoHPPool > 0 {
			if p.AutoHeal.AutoHPPool <= 0 {
				p.AutoHeal.AutoHPUsed = 0
			}
			p.AutoHeal.AutoHPPool += spec.AutoHPPool
			if p.TotalStats.MaxHP > p.HP {
				restored := consumeAutoRestorePool(p.HP, p.TotalStats.MaxHP, &p.AutoHeal.AutoHPPool, &p.AutoHeal.AutoHPUsed, hasShenNong)
				p.HP += restored
				res.HPRestored = restored
			}
			if activePet != nil && p.AutoHeal.AutoHPPool > 0 && activePet.MaxHP > activePet.HP {
				restored := consumeAutoRestorePool(activePet.HP, activePet.MaxHP, &p.AutoHeal.AutoHPPool, &p.AutoHeal.AutoHPUsed, hasShenNong)
				activePet.HP += restored
				res.PetHPRestored = restored
			}
		}
		if spec.AutoMPPool > 0 {
			if p.AutoHeal.AutoMPPool <= 0 {
				p.AutoHeal.AutoMPUsed = 0
			}
			p.AutoHeal.AutoMPPool += spec.AutoMPPool
			if p.TotalStats.MaxMP > p.MP {
				restored := consumeAutoRestorePool(p.MP, p.TotalStats.MaxMP, &p.AutoHeal.AutoMPPool, &p.AutoHeal.AutoMPUsed, hasShenNong)
				p.MP += restored
				res.MPRestored = restored
			}
			if activePet != nil && p.AutoHeal.AutoMPPool > 0 && activePet.MaxMP > activePet.MP {
				restored := consumeAutoRestorePool(activePet.MP, activePet.MaxMP, &p.AutoHeal.AutoMPPool, &p.AutoHeal.AutoMPUsed, hasShenNong)
				activePet.MP += restored
				res.PetMPRestored = restored
			}
		}

		gridSlot := targetSlot - 1
		if gridSlot < 0 {
			gridSlot = 0
		}
		remaining := int16(0)
		if targetItem.Count > usedCount {
			targetItem.Count -= usedCount
			remaining = int16(targetItem.Count)
			res.UpdatedItems = append(res.UpdatedItems, ConsumableSlotSync{Item: targetItem, GridSlot: gridSlot})
		} else {
			delete(p.Bag.Slots, targetSlot)
			res.RemovedIDs = append(res.RemovedIDs, targetItem.InstanceID)
		}
		res.Item = targetItem
		res.UsedCount = usedCount
		res.AutoHPPoolAdded = spec.AutoHPPool
		res.AutoMPPoolAdded = spec.AutoMPPool
		res.AutoHPPoolTotal = p.AutoHeal.AutoHPPool
		res.AutoMPPoolTotal = p.AutoHeal.AutoMPPool
		res.Remaining = remaining
		res.GridSlot = gridSlot
		return res, nil
	}
	if spec, ok := config.GetPotionSpec(targetItem.TemplateID); ok && spec != nil && spec.IsRevive {
		return res, fmt.Errorf("【%s】仅可在战斗中对倒地目标使用", targetItem.Name)
	}
	hpGain, mpGain := ResolveConsumableRestore(targetItem)
	if hpGain <= 0 && mpGain <= 0 {
		return res, fmt.Errorf("【%s】无法直接使用", targetItem.Name)
	}
	if hasShenNong {
		if hpGain > 0 {
			hpGain = config.ApplyHealBonus(hpGain, battleShenNongHealBonus, battleShenNongHealBonus)
		}
		if mpGain > 0 {
			mpGain = config.ApplyHealBonus(mpGain, battleShenNongHealBonus, battleShenNongHealBonus)
		}
	}

	maxHP := p.TotalStats.MaxHP
	maxMP := p.TotalStats.MaxMP
	if hpGain > 0 && maxHP > p.HP {
		res.HPRestored = hpGain
		if p.HP+res.HPRestored > maxHP {
			res.HPRestored = maxHP - p.HP
		}
	}
	if mpGain > 0 && maxMP > p.MP {
		res.MPRestored = mpGain
		if p.MP+res.MPRestored > maxMP {
			res.MPRestored = maxMP - p.MP
		}
	}
	if res.HPRestored <= 0 && res.MPRestored <= 0 {
		return res, fmt.Errorf("当前气血和法力已满，无需使用【%s】", targetItem.Name)
	}

	p.HP += res.HPRestored
	p.MP += res.MPRestored

	gridSlot := targetSlot - 1
	if gridSlot < 0 {
		gridSlot = 0
	}
	remaining := int16(0)
	if targetItem.Count > usedCount {
		targetItem.Count -= usedCount
		remaining = int16(targetItem.Count)
		res.UpdatedItems = append(res.UpdatedItems, ConsumableSlotSync{Item: targetItem, GridSlot: gridSlot})
	} else {
		delete(p.Bag.Slots, targetSlot)
		res.RemovedIDs = append(res.RemovedIDs, targetItem.InstanceID)
	}
	res.Item = targetItem
	res.UsedCount = usedCount
	res.Remaining = remaining
	res.GridSlot = gridSlot
	return res, nil
}
