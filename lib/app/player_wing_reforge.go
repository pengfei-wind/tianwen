package app

import (
	"fmt"
	"math/rand/v2"
	"sort"

	"tw_wind/config"
)

// WingReforgeResult 单次羽翼洗练的结果与消耗明细
type WingReforgeResult struct {
	Item              *Item
	IsEquipped        bool
	ContainerSlot     int16
	WingLevel         int16
	MaxPoints         int16
	OldBonus          StatPoints
	NewBonus          StatPoints
	RemovedCrystalIDs []int64
	UpdatedCrystals   []ConsumableSlotSync
}

// CountWingWutongCrystals 统计随身背包中的仙级梧桐晶总数量
func (p *Player) CountWingWutongCrystals() int32 {
	if p == nil {
		return 0
	}
	return p.CountBagConsumableByTemplate(config.WingWutongCrystalID)
}

// ConsumeWingWutongCrystals 从随身背包扣减指定数量的仙级梧桐晶，优先消耗非绑定叠堆
func (p *Player) ConsumeWingWutongCrystals(count int32) (removedIDs []int64, updated []ConsumableSlotSync, err error) {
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
		if !config.IsWingWutongCrystalID(it.TemplateID) {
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
		return nil, nil, fmt.Errorf("%s不足，请先在仙晶商城购买", config.WingWutongCrystalName)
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

// ReforgeWingBonusPointsWithRand 使用指定随机源消耗一颗仙级梧桐晶重铸羽翼附加五维属性
func (p *Player) ReforgeWingBonusPointsWithRand(wingInstanceID int64, r *rand.Rand) (WingReforgeResult, error) {
	var res WingReforgeResult
	if p == nil {
		return res, fmt.Errorf("角色尚未就绪")
	}
	if wingInstanceID <= 0 {
		return res, fmt.Errorf("请先选择要洗练的羽翼")
	}

	var (
		item          *Item
		containerSlot int16
		isEquipped    bool
		found         bool
	)
	if eqItem, eqSlot, ok := p.FindEquippedItem(wingInstanceID); ok && eqItem != nil {
		item = eqItem
		containerSlot = eqSlot
		isEquipped = true
		found = true
	} else if bagItem, bagSlot, ok := p.FindBagItem(wingInstanceID); ok && bagItem != nil {
		item = bagItem
		containerSlot = bagSlot
		found = true
	}
	if !found || item == nil {
		return res, fmt.Errorf("未找到要洗练的羽翼")
	}

	item.SyncMetaFromTemplate()
	if !item.IsWing() {
		return res, fmt.Errorf("只能对羽翼使用仙级梧桐晶进行洗练")
	}

	if p.CountWingWutongCrystals() < 1 {
		return res, fmt.Errorf("仙级梧桐晶不足，请先在仙晶商城购买")
	}

	removedIDs, updatedCrystals, err := p.ConsumeWingWutongCrystals(1)
	if err != nil {
		return res, err
	}

	rolled := config.RollWingWutongBonusPointsWithRand(item.RequiredLevel, r)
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

	res = WingReforgeResult{
		Item:              item,
		IsEquipped:        isEquipped,
		ContainerSlot:     containerSlot,
		WingLevel:         item.RequiredLevel,
		MaxPoints:         config.WingWutongMaxBonusForLevel(item.RequiredLevel),
		OldBonus:          oldBonus,
		NewBonus:          newBonus,
		RemovedCrystalIDs: removedIDs,
		UpdatedCrystals:   updatedCrystals,
	}
	return res, nil
}

// ReforgeWingBonusPoints 消耗一颗仙级梧桐晶重铸羽翼附加五维属性
func (p *Player) ReforgeWingBonusPoints(wingInstanceID int64) (WingReforgeResult, error) {
	return p.ReforgeWingBonusPointsWithRand(wingInstanceID, nil)
}
