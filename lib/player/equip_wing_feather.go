package player

import (
	"fmt"
	"math/rand/v2"
	"sort"

	"tw_wind/config"
)

func resolveCraftedFeatherCombatStats(feather *Item) CombatStats {
	if feather == nil {
		return CombatStats{}
	}
	if feather.Stats.PhysAtk > 0 || feather.Stats.MagAtk > 0 || feather.Stats.PhysDef > 0 || feather.Stats.MagDef > 0 || feather.Stats.MaxHP > 0 {
		return feather.Stats
	}
	spec, ok := config.GetCraftedFeatherSpec(feather.TemplateID)
	if !ok || spec == nil {
		return feather.Stats
	}
	tier := feather.FeatherTier
	if tier <= 0 {
		tier = 5
	}
	qual := feather.Quality
	if qual < config.QualityGood {
		qual = config.QualityGood
	}
	fs := config.ComputeCraftedFeatherFinalStats(spec, tier, qual, feather.Qualifications)
	return CombatStats{
		PhysAtk: fs.PhysAtk,
		MagAtk:  fs.MagAtk,
		PhysDef: fs.PhysDef,
		MagDef:  fs.MagDef,
		MaxHP:   fs.MaxHP,
	}
}

func buildItemFromInlaidFeather(gem InlaidGem) *Item {
	spec, hasSpec := config.GetCraftedFeatherSpec(gem.GemID)
	name := gem.Name
	if name == "" && hasSpec && spec != nil {
		name = spec.Name
	}
	tier := gem.FeatherTier
	if tier <= 0 {
		tier = 5
	}
	qual := gem.Quality
	if qual < config.QualityGood {
		qual = config.QualityGood
	}
	var quals []config.QualificationEntry
	if len(gem.Qualifications) > 0 {
		quals = make([]config.QualificationEntry, len(gem.Qualifications))
		copy(quals, gem.Qualifications)
	}
	stats := gem.Bonus
	if stats.PhysAtk <= 0 && stats.MagAtk <= 0 && stats.PhysDef <= 0 && stats.MagDef <= 0 && stats.MaxHP <= 0 && hasSpec && spec != nil {
		fs := config.ComputeCraftedFeatherFinalStats(spec, tier, qual, quals)
		stats = CombatStats{
			PhysAtk: fs.PhysAtk,
			MagAtk:  fs.MagAtk,
			PhysDef: fs.PhysDef,
			MagDef:  fs.MagDef,
			MaxHP:   fs.MaxHP,
		}
	}
	return &Item{
		InstanceID:     NextItemInstanceID(),
		TemplateID:     gem.GemID,
		Name:           name,
		Type:           ItemTypeGeneral,
		Slot:           EquipSlotNone,
		Quality:        qual,
		FeatherTier:    tier,
		IsIdentified:   true,
		Qualifications: quals,
		CreatorName:    gem.CreatorName,
		Count:          1,
		MaxStack:       1,
		Stats:          stats,
	}
}

// CraftFeatherFromMaterial 消耗精羽材料与灵气、修为、经验及币种制作成品羽毛
func (p *Player) CraftFeatherFromMaterial(materialInstanceID int64, allowSilverFallback bool) (crafted *Item, usedReserve, usedSilver int64, needConfirm bool, err error) {
	if p == nil || p.Bag == nil {
		return nil, 0, 0, false, fmt.Errorf("角色背包系统未就绪")
	}
	if materialInstanceID <= 0 {
		return nil, 0, 0, false, fmt.Errorf("请先选择精羽材料")
	}

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	var matSlot int16
	var matItem *Item
	for slot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == materialInstanceID || int32(it.InstanceID) == int32(materialInstanceID)) {
			matSlot = slot
			matItem = it
			break
		}
	}
	if matItem == nil || matItem.Type == ItemTypeEquip || matItem.Slot != EquipSlotNone || matItem.Count < 1 {
		return nil, 0, 0, false, fmt.Errorf("未在背包中找到有效的精羽材料")
	}
	tpl, ok := config.GetFeatherTemplate(matItem.TemplateID)
	if !ok || tpl == nil {
		return nil, 0, 0, false, fmt.Errorf("该物品不是可合成羽毛的精羽材料")
	}

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}
	emptySlot := int16(0)
	for s := int16(1); s <= capacity; s++ {
		if _, occ := p.Bag.Slots[s]; !occ {
			emptySlot = s
			break
		}
	}
	targetSlot := emptySlot
	if matItem.Count == 1 && matSlot >= 1 && matSlot <= capacity {
		if targetSlot == 0 {
			targetSlot = matSlot
		}
	}
	if matItem.Count > 1 && emptySlot == 0 {
		return nil, 0, 0, false, fmt.Errorf("随身背包已满，请先清理出至少 1 个空位后再制作羽毛")
	}
	if targetSlot == 0 {
		return nil, 0, 0, false, fmt.Errorf("随身背包已满，请先清理出至少 1 个空位后再制作羽毛")
	}

	if p.Wealth.Aura < tpl.CraftAuraCost {
		return nil, 0, 0, false, fmt.Errorf("灵气不足，制作 %s 羽毛需要 %d 灵气（当前 %d）", tpl.TierName, tpl.CraftAuraCost, p.Wealth.Aura)
	}
	if p.Wealth.Cultivation < tpl.CraftCultivationCost {
		return nil, 0, 0, false, fmt.Errorf("修为不足，制作 %s 羽毛需要 %d 修为（当前 %d）", tpl.TierName, tpl.CraftCultivationCost, p.Wealth.Cultivation)
	}
	if p.Exp < tpl.CraftExpCost {
		return nil, 0, 0, false, fmt.Errorf("经验不足，制作 %s 羽毛需要 %d 经验（当前 %d）", tpl.TierName, tpl.CraftExpCost, p.Exp)
	}

	var coinOK bool
	usedReserve, usedSilver, needConfirm, coinOK = p.SpendCoinWithReserveFirst(tpl.CraftReserveCost, allowSilverFallback)
	if needConfirm {
		return nil, 0, 0, true, nil
	}
	if !coinOK {
		return nil, 0, 0, false, fmt.Errorf("储备金与银两合计不足，制作 %s 羽毛需要 %d（当前储备金 %d，银两 %d）",
			tpl.TierName, tpl.CraftReserveCost, p.Wealth.ReserveCoins, p.Wealth.SilverCoins)
	}

	p.Wealth.Aura -= tpl.CraftAuraCost
	p.Wealth.Cultivation -= tpl.CraftCultivationCost
	p.Exp -= tpl.CraftExpCost
	if matItem.Count > 1 {
		matItem.Count--
	} else {
		delete(p.Bag.Slots, matSlot)
		if emptySlot == 0 {
			targetSlot = matSlot
		}
	}

	spec := config.RollCraftedFeatherSpec(nil)
	q := config.RollCraftedFeatherQuality(nil)
	quals := config.RollCraftedFeatherQualifications(spec, q, nil)
	finalStats := config.ComputeCraftedFeatherFinalStats(spec, tpl.Tier, q, quals)

	crafted = &Item{
		InstanceID:     NextItemInstanceID(),
		TemplateID:     spec.TemplateID,
		Name:           spec.Name,
		Type:           ItemTypeGeneral,
		Slot:           EquipSlotNone,
		Quality:        q,
		FeatherTier:    tpl.Tier,
		IsIdentified:   true,
		Qualifications: quals,
		CreatorName:    p.Name,
		Count:          1,
		MaxStack:       1,
		Stats: CombatStats{
			PhysAtk: finalStats.PhysAtk,
			MagAtk:  finalStats.MagAtk,
			PhysDef: finalStats.PhysDef,
			MagDef:  finalStats.MagDef,
			MaxHP:   finalStats.MaxHP,
		},
	}
	p.Bag.Slots[targetSlot] = crafted
	return crafted, usedReserve, usedSilver, false, nil
}

// InlayFeatherToWingSlot 将成品羽毛镶嵌至羽翼指定槽位（1..6），已有羽毛则换回背包
func (p *Player) InlayFeatherToWingSlot(wingInstanceID, featherInstanceID int64, targetSlot int8) (replaced *Item, inlaidName string, isEquipped bool, err error) {
	if p == nil || p.Bag == nil {
		return nil, "", false, fmt.Errorf("角色背包系统未就绪")
	}
	if targetSlot < 1 || targetSlot > config.MaxEquipmentSockets {
		return nil, "", false, fmt.Errorf("羽翼羽毛槽位编号无效（仅支持 1 至 %d 号槽位）", config.MaxEquipmentSockets)
	}

	wing, isEquipped, _, found := p.FindEquipmentByInstanceID(wingInstanceID)
	if !found || wing == nil {
		return nil, "", false, fmt.Errorf("未找到目标羽翼")
	}
	wing.SyncMetaFromTemplate()
	if !wing.IsWing() {
		return nil, "", isEquipped, fmt.Errorf("只有羽翼类装备支持镶嵌羽毛")
	}

	existingIdx := -1
	for i := range wing.InlaidGems {
		if wing.InlaidGems[i].SlotIndex == targetSlot {
			existingIdx = i
			break
		}
	}

	p.Bag.mu.Lock()
	var featherSlot int16
	var featherItem *Item
	for slot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == featherInstanceID || int32(it.InstanceID) == int32(featherInstanceID)) {
			featherSlot = slot
			featherItem = it
			break
		}
	}
	if featherItem == nil || featherItem.Type == ItemTypeEquip || featherItem.Slot != EquipSlotNone || featherItem.Count < 1 || !config.IsCraftedFeatherTemplateID(featherItem.TemplateID) {
		p.Bag.mu.Unlock()
		return nil, "", isEquipped, fmt.Errorf("请先选择背包中的成品羽毛")
	}

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}
	var restoreSlot int16
	if existingIdx >= 0 {
		replaced = buildItemFromInlaidFeather(wing.InlaidGems[existingIdx])
		if featherItem.Count == 1 && featherSlot >= 1 && featherSlot <= capacity {
			restoreSlot = featherSlot
		} else {
			for s := int16(1); s <= capacity; s++ {
				if _, occ := p.Bag.Slots[s]; !occ {
					restoreSlot = s
					break
				}
			}
			if restoreSlot == 0 {
				p.Bag.mu.Unlock()
				return nil, "", isEquipped, fmt.Errorf("随身背包已满，无法容纳被替换的旧羽毛")
			}
		}
	}

	if featherItem.Count > 1 {
		featherItem.Count--
	} else {
		delete(p.Bag.Slots, featherSlot)
	}
	if replaced != nil {
		p.Bag.Slots[restoreSlot] = replaced
	}
	p.Bag.mu.Unlock()

	var cloneQuals []config.QualificationEntry
	if len(featherItem.Qualifications) > 0 {
		cloneQuals = make([]config.QualificationEntry, len(featherItem.Qualifications))
		copy(cloneQuals, featherItem.Qualifications)
	}
	combatStats := resolveCraftedFeatherCombatStats(featherItem)
	inlaidName = featherItem.Name
	if inlaidName == "" {
		if spec, ok := config.GetCraftedFeatherSpec(featherItem.TemplateID); ok && spec != nil {
			inlaidName = spec.Name
		}
	}
	inlaidInstanceID := featherItem.InstanceID
	if inlaidInstanceID <= 0 {
		inlaidInstanceID = NextItemInstanceID()
	}
	newEntry := InlaidGem{
		InstanceID:     inlaidInstanceID,
		SlotIndex:      targetSlot,
		GemID:          featherItem.TemplateID,
		Name:           inlaidName,
		Quality:        featherItem.Quality,
		FeatherTier:    featherItem.FeatherTier,
		Qualifications: cloneQuals,
		CreatorName:    featherItem.CreatorName,
		Bonus:          combatStats,
	}

	if existingIdx >= 0 {
		wing.InlaidGems[existingIdx] = newEntry
	} else {
		wing.InlaidGems = append(wing.InlaidGems, newEntry)
	}
	wing.SocketCount = config.MaxEquipmentSockets
	wing.CalculateScore()
	p.RecalculateStats()
	return replaced, inlaidName, isEquipped, nil
}

// ExtractFeatherFromWingSlot 从羽翼指定槽位（1..6）卸下成品羽毛放回背包
func (p *Player) ExtractFeatherFromWingSlot(wingInstanceID int64, slotIndex int8) (extracted *Item, isEquipped bool, err error) {
	if p == nil || p.Bag == nil {
		return nil, false, fmt.Errorf("角色背包系统未就绪")
	}
	if slotIndex < 1 || slotIndex > config.MaxEquipmentSockets {
		return nil, false, fmt.Errorf("羽翼羽毛槽位编号无效（仅支持 1 至 %d 号槽位）", config.MaxEquipmentSockets)
	}

	wing, isEquipped, _, found := p.FindEquipmentByInstanceID(wingInstanceID)
	if !found || wing == nil {
		return nil, false, fmt.Errorf("未找到目标羽翼")
	}
	wing.SyncMetaFromTemplate()
	if !wing.IsWing() {
		return nil, isEquipped, fmt.Errorf("只有羽翼类装备支持卸下羽毛")
	}

	targetIdx := -1
	for i := range wing.InlaidGems {
		if wing.InlaidGems[i].SlotIndex == slotIndex {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return nil, isEquipped, fmt.Errorf("该羽翼槽位尚未镶嵌羽毛")
	}

	gem := wing.InlaidGems[targetIdx]
	if !config.IsCraftedFeatherTemplateID(gem.GemID) {
		return nil, isEquipped, fmt.Errorf("该槽位中不是可卸下的成品羽毛")
	}

	extracted = buildItemFromInlaidFeather(gem)
	if _, addErr := p.AddBagItem(extracted); addErr != nil {
		return nil, isEquipped, fmt.Errorf("随身背包已满，无法卸下羽毛")
	}

	wing.InlaidGems = append(wing.InlaidGems[:targetIdx], wing.InlaidGems[targetIdx+1:]...)
	wing.SocketCount = config.MaxEquipmentSockets
	wing.CalculateScore()
	p.RecalculateStats()
	return extracted, isEquipped, nil
}

// EnsureWingInlaidFeatherIDs 为缺少实例 ID 的已镶嵌羽毛补齐正整数 ID
func EnsureWingInlaidFeatherIDs(wing *Item) {
	if wing == nil || !wing.IsWing() {
		return
	}
	for i := range wing.InlaidGems {
		if config.IsCraftedFeatherTemplateID(wing.InlaidGems[i].GemID) && wing.InlaidGems[i].InstanceID <= 0 {
			wing.InlaidGems[i].InstanceID = NextItemInstanceID()
		}
	}
}

// DecomposeFeather 分解成品羽毛并返还对应精羽档位 80% 灵气
func (p *Player) DecomposeFeather(featherInstanceID int64) (featherName string, auraRefund int32, err error) {
	if p == nil || p.Bag == nil {
		return "", 0, fmt.Errorf("角色背包系统未就绪")
	}
	if featherInstanceID <= 0 {
		return "", 0, fmt.Errorf("请先选择要分解的成品羽毛")
	}

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	var targetSlot int16
	var targetItem *Item
	for slot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == featherInstanceID || int32(it.InstanceID) == int32(featherInstanceID)) {
			targetSlot = slot
			targetItem = it
			break
		}
	}
	if targetItem == nil || targetItem.Type == ItemTypeEquip || targetItem.Slot != EquipSlotNone || targetItem.Count < 1 {
		return "", 0, fmt.Errorf("未在背包中找到可分解的成品羽毛")
	}
	if !config.IsCraftedFeatherTemplateID(targetItem.TemplateID) {
		return "", 0, fmt.Errorf("仅可将已制作出的成品羽毛放入分解")
	}

	tier := targetItem.FeatherTier
	if tier < 1 || tier > 5 {
		tier = 5
	}
	tpl, ok := config.GetFeatherTemplateByTier(tier)
	if !ok || tpl == nil {
		tpl, _ = config.GetFeatherTemplateByTier(5)
	}
	if tpl != nil && tpl.CraftAuraCost > 0 {
		auraRefund = (tpl.CraftAuraCost * 80) / 100
	}

	featherName = targetItem.Name
	if featherName == "" {
		if spec, found := config.GetCraftedFeatherSpec(targetItem.TemplateID); found && spec != nil {
			featherName = spec.Name
		}
	}

	if targetItem.Count > 1 {
		targetItem.Count--
	} else {
		delete(p.Bag.Slots, targetSlot)
	}
	p.Wealth.Aura += auraRefund
	return featherName, auraRefund, nil
}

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
