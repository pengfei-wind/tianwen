package player

import (
	"fmt"
	"math/rand/v2"
	"sort"

	"tw_wind/config"
)

// CostumeReforgeResult 一次时装洗炼操作的结果汇总
type CostumeReforgeResult struct {
	Item              *Item
	IsEquipped        bool
	ContainerSlot     int16
	MaxPoints         int16
	OldBonus          StatPoints
	NewBonus          StatPoints
	RemovedCrystalIDs []int64
	UpdatedCrystals   []ConsumableSlotSync
}

// CountCostumeReforgeCrystals 统计随身背包中的霓裳灵晶总数量（兼容材料与消耗品两种实例类型）
func (p *Player) CountCostumeReforgeCrystals() int32 {
	if p == nil || p.Bag == nil {
		return 0
	}
	p.Bag.mu.RLock()
	defer p.Bag.mu.RUnlock()

	var total int64
	for _, it := range p.Bag.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.Count <= 0 {
			continue
		}
		if config.IsCostumeReforgeCrystalID(it.TemplateID) {
			total += int64(it.Count)
		}
	}
	if total > 1<<31-1 {
		return 1<<31 - 1
	}
	return int32(total)
}

// ConsumeCostumeReforgeCrystals 从随身背包扣减指定数量的霓裳灵晶，优先消耗非绑定叠堆
func (p *Player) ConsumeCostumeReforgeCrystals(count int32) (removedIDs []int64, updated []ConsumableSlotSync, err error) {
	if p == nil || p.Bag == nil {
		return nil, nil, fmt.Errorf("随身背包尚未就绪")
	}
	if count <= 0 {
		return nil, nil, fmt.Errorf("消耗数量必须大于 0")
	}

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	type slotItem struct {
		slot int16
		item *Item
	}
	var unboundSlots []slotItem
	var boundSlots []slotItem
	var totalAvail int64

	for slot, it := range p.Bag.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.Count <= 0 {
			continue
		}
		if !config.IsCostumeReforgeCrystalID(it.TemplateID) {
			continue
		}
		totalAvail += int64(it.Count)
		if it.IsBind {
			boundSlots = append(boundSlots, slotItem{slot: slot, item: it})
		} else {
			unboundSlots = append(unboundSlots, slotItem{slot: slot, item: it})
		}
	}

	if totalAvail < int64(count) {
		return nil, nil, fmt.Errorf("%s不足，请前往太虚四象阵获取", config.CostumeReforgeCrystalName)
	}

	sort.Slice(unboundSlots, func(i, j int) bool { return unboundSlots[i].slot < unboundSlots[j].slot })
	sort.Slice(boundSlots, func(i, j int) bool { return boundSlots[i].slot < boundSlots[j].slot })

	ordered := make([]slotItem, 0, len(unboundSlots)+len(boundSlots))
	ordered = append(ordered, unboundSlots...)
	ordered = append(ordered, boundSlots...)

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
			gridSlot := entry.slot - 1
			if gridSlot < 0 {
				gridSlot = 0
			}
			updated = append(updated, ConsumableSlotSync{
				Item:     it,
				GridSlot: gridSlot,
			})
		} else {
			delete(p.Bag.Slots, entry.slot)
			removedIDs = append(removedIDs, it.InstanceID)
		}
	}

	return removedIDs, updated, nil
}

// ReforgeCostumeBonusPointsWithRand 使用指定随机源消耗一颗霓裳灵晶重铸时装附加五维属性
func (p *Player) ReforgeCostumeBonusPointsWithRand(costumeInstanceID int64, r *rand.Rand) (CostumeReforgeResult, error) {
	var res CostumeReforgeResult
	if p == nil {
		return res, fmt.Errorf("角色尚未就绪")
	}
	if costumeInstanceID <= 0 {
		return res, fmt.Errorf("请先选择要洗炼的时装")
	}

	var (
		item          *Item
		containerSlot int16
		isEquipped    bool
		found         bool
	)
	if eqItem, eqSlot, ok := p.FindEquippedItem(costumeInstanceID); ok && eqItem != nil {
		item = eqItem
		containerSlot = eqSlot
		isEquipped = true
		found = true
	} else if bagItem, bagSlot, ok := p.FindBagItem(costumeInstanceID); ok && bagItem != nil {
		item = bagItem
		containerSlot = bagSlot
		found = true
	}
	if !found || item == nil {
		return res, fmt.Errorf("未找到要洗炼的时装")
	}

	item.SyncMetaFromTemplate()
	if !item.IsCostume() {
		return res, fmt.Errorf("只能对时装使用霓裳灵晶进行洗炼")
	}

	if p.CountCostumeReforgeCrystals() < 1 {
		return res, fmt.Errorf("%s不足，请前往太虚四象阵获取", config.CostumeReforgeCrystalName)
	}

	removedIDs, updatedCrystals, err := p.ConsumeCostumeReforgeCrystals(1)
	if err != nil {
		return res, err
	}

	rolled := config.RollCostumeReforgeBonusPointsWithRand(r)
	oldBonus := item.BonusPoints
	newBonus := StatPoints{
		Strength:  rolled.Strength,
		Defense:   rolled.Defense,
		Vitality:  rolled.Vitality,
		Intellect: rolled.Intellect,
		Agility:   rolled.Agility,
	}
	item.BonusPoints = newBonus
	item.AppraisalBonus = StatPoints{}
	item.CalculateScore()

	if isEquipped {
		p.RecalculateStats()
	}

	res = CostumeReforgeResult{
		Item:              item,
		IsEquipped:        isEquipped,
		ContainerSlot:     containerSlot,
		MaxPoints:         config.CostumeReforgeMaxBonusPoints,
		OldBonus:          oldBonus,
		NewBonus:          newBonus,
		RemovedCrystalIDs: removedIDs,
		UpdatedCrystals:   updatedCrystals,
	}
	return res, nil
}

// ReforgeCostumeBonusPoints 消耗一颗霓裳灵晶重铸时装附加五维属性
func (p *Player) ReforgeCostumeBonusPoints(costumeInstanceID int64) (CostumeReforgeResult, error) {
	return p.ReforgeCostumeBonusPointsWithRand(costumeInstanceID, nil)
}
