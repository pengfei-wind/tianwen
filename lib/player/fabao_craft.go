package player

import (
	"fmt"
	"sort"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/fabao"
)

// FabaoAppendResult 描述一次法宝追加的消耗与结果
type FabaoAppendResult struct {
	Item          *Item
	IsEquipped    bool
	OldLevel      int16
	NewLevel      int16
	Dropped       int16
	Succeeded     bool
	Protected     bool
	FireTier      int8
	FireName      string
	FireConsumed  int32
	CoinCost      int64
	RemovedMatIDs []int64
	UpdatedMats   []ConsumableSlotSync
}

// FabaoCraftResult 描述一次法宝制造的结果与材料扣减明细
type FabaoCraftResult struct {
	Item          *Item
	BagGridSlot   int16
	SandTier      int8
	SandName      string
	SandCount     int32
	PolishCount   int32
	RemovedMatIDs []int64
	UpdatedMats   []ConsumableSlotSync
}

// CountBagTemplate 统计随身背包中指定非装备模板物品的总数量（含绑定与非绑定）
func (p *Player) CountBagTemplate(templateID int32) int32 {
	if p == nil || p.Bag == nil || templateID == 0 {
		return 0
	}
	p.Bag.mu.RLock()
	defer p.Bag.mu.RUnlock()
	var total int32
	for _, it := range p.Bag.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.Count <= 0 {
			continue
		}
		if it.TemplateID == templateID {
			total += it.Count
		}
	}
	return total
}

// ConsumeBagTemplate 从随身背包扣减指定数量的模板道具（优先扣非绑定，再扣绑定）
func (p *Player) ConsumeBagTemplate(templateID int32, count int32) (removedIDs []int64, updated []ConsumableSlotSync, usedBind bool, err error) {
	if p == nil || p.Bag == nil {
		return nil, nil, false, fmt.Errorf("随身背包尚未就绪")
	}
	if count <= 0 {
		return nil, nil, false, fmt.Errorf("消耗数量必须大于 0")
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
		if it.TemplateID != templateID {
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
		name := "所需材料"
		if sp, ok := fabao.GetMaterialSpec(templateID); ok && sp != nil {
			name = sp.Name
		}
		return nil, nil, false, fmt.Errorf("%s不足（需要 %d，当前仅有 %d）", name, count, totalAvail)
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
		if it == nil || it.Count <= 0 {
			continue
		}
		take := it.Count
		if take > remain {
			take = remain
		}
		if it.IsBind {
			usedBind = true
		}
		it.Count -= take
		remain -= take
		if it.Count > 0 {
			updated = append(updated, ConsumableSlotSync{
				Item:     it,
				GridSlot: entry.slot - 1,
			})
		} else {
			delete(p.Bag.Slots, entry.slot)
			removedIDs = append(removedIDs, it.InstanceID)
		}
	}

	return removedIDs, updated, usedBind, nil
}

// FabaoUpgradeResult 描述一次法宝升级的消耗与结果
type FabaoUpgradeResult struct {
	Item           *Item
	IsEquipped     bool
	BagGridSlot    int16
	OldTier        int
	NewTier        int
	OldLevel       int16
	NewLevel       int16
	PolishConsumed int32
	RemovedMatIDs  []int64
	UpdatedMats    []ConsumableSlotSync
}

// FabaoQualityUpgradeResult 描述一次法宝升品的消耗与结果
type FabaoQualityUpgradeResult struct {
	Item          *Item
	IsEquipped    bool
	BagGridSlot   int16
	OldQuality    int8
	NewQuality    int8
	SandName      string
	RemovedMatIDs []int64
	UpdatedMats   []ConsumableSlotSync
}

// CraftFabao 在法宝大师处消耗 1 个一等法宝砂和 50 个法宝打磨石制造最低等级（23 级）良品法宝
func (p *Player) CraftFabao(fabaoTemplateID int32) (*FabaoCraftResult, error) {
	if p == nil || p.Bag == nil {
		return nil, fmt.Errorf("角色背包尚未就绪")
	}
	tpl, okTpl := fabao.GetTemplate(fabaoTemplateID)
	if !okTpl || tpl == nil {
		return nil, fmt.Errorf("未找到目标法宝配方")
	}
	sandSpec, okSand := fabao.GetSandSpecByTier(1)
	if !okSand || sandSpec == nil {
		return nil, fmt.Errorf("缺少一等法宝砂配置")
	}

	if canFit, _, _, _ := p.CheckBagCapacityForPurchase(tpl.TemplateID, true, 1); !canFit {
		return nil, fmt.Errorf("随身背包空间不足，请先清理空位后再制造法宝")
	}

	ownedSand := p.CountBagTemplate(sandSpec.TemplateID)
	if ownedSand < fabao.CraftSandCost {
		return nil, fmt.Errorf("材料不足：制造法宝需要 %s x%d（当前拥有 %d）", sandSpec.Name, fabao.CraftSandCost, ownedSand)
	}
	ownedPolish := p.CountBagTemplate(fabao.PolishStoneID)
	if ownedPolish < fabao.CraftPolishStoneCost {
		return nil, fmt.Errorf("材料不足：制造法宝需要 法宝打磨石 x%d（当前拥有 %d）", fabao.CraftPolishStoneCost, ownedPolish)
	}

	rmSand, updSand, bindSand, err := p.ConsumeBagTemplate(sandSpec.TemplateID, fabao.CraftSandCost)
	if err != nil {
		return nil, err
	}
	rmPolish, updPolish, bindPolish, err := p.ConsumeBagTemplate(fabao.PolishStoneID, fabao.CraftPolishStoneCost)
	if err != nil {
		_, _ = p.AddBagStackWithBind(sandSpec.TemplateID, sandSpec.Name, fabao.CraftSandCost, bindSand)
		return nil, err
	}

	crafted := &Item{
		InstanceID:    NextItemInstanceID(),
		TemplateID:    fabao.ClientProtoID(tpl.KindIndex, config.QualityGood, tpl.IconFrame),
		Name:          tpl.Name,
		Type:          ItemTypeEquip,
		Slot:          EquipSlotTalisman,
		RequiredLevel: fabao.MinLevel,
		Quality:       config.QualityGood,
		Count:         1,
		MaxStack:      1,
		IsBind:        false,
		Durability:    200,
		MaxDurability: 200,
	}
	crafted.SyncMetaFromTemplate()
	crafted.CalculateScore()

	bagSlot, addErr := p.AddBagItem(crafted)
	if addErr != nil {
		_, _ = p.AddBagStackWithBind(sandSpec.TemplateID, sandSpec.Name, fabao.CraftSandCost, bindSand)
		_, _ = p.AddBagStackWithBind(fabao.PolishStoneID, "法宝打磨石", fabao.CraftPolishStoneCost, bindPolish)
		return nil, addErr
	}

	removedIDs := append(rmSand, rmPolish...)
	updatedMats := append(updSand, updPolish...)
	return &FabaoCraftResult{
		Item:          crafted,
		BagGridSlot:   bagSlot - 1,
		SandTier:      1,
		SandName:      sandSpec.Name,
		SandCount:     fabao.CraftSandCost,
		PolishCount:   fabao.CraftPolishStoneCost,
		RemovedMatIDs: removedIDs,
		UpdatedMats:   updatedMats,
	}, nil
}

// UpgradeFabaoLevel 消耗法宝打磨石将法宝升级至下一阶等级（最高 25 阶 120 级）
func (p *Player) UpgradeFabaoLevel(instanceID int64) (*FabaoUpgradeResult, error) {
	if p == nil || p.Bag == nil {
		return nil, fmt.Errorf("角色背包尚未就绪")
	}
	item, eqSlot, bagSlot, found := p.FindFabaoItemByInstanceID(instanceID)
	if !found || item == nil {
		return nil, fmt.Errorf("未找到指定法宝")
	}
	item.SyncMetaFromTemplate()

	oldLevel := item.RequiredLevel
	curTier, nextTier, nextLevel, polishCost, ok := fabao.UpgradeCost(oldLevel)
	if !ok {
		return nil, fmt.Errorf("【%s】已达最高阶，无法继续升级", item.Name)
	}
	if eqSlot >= 0 && int16(p.Level) < nextLevel {
		return nil, fmt.Errorf("已佩戴法宝升级后需 %d 级穿戴，当前角色等级不足，请先提升等级或卸下后再升级", nextLevel)
	}

	ownedPolish := p.CountBagTemplate(fabao.PolishStoneID)
	if ownedPolish < polishCost {
		return nil, fmt.Errorf("材料不足：法宝升级需要 法宝打磨石 x%d（当前拥有 %d）", polishCost, ownedPolish)
	}

	removedIDs, updatedMats, _, err := p.ConsumeBagTemplate(fabao.PolishStoneID, polishCost)
	if err != nil {
		return nil, err
	}

	item.RequiredLevel = nextLevel
	item.SyncMetaFromTemplate()
	item.CalculateScore()
	if eqSlot >= 0 {
		p.RecalculateStats()
	}

	var gridSlot int16 = -1
	if bagSlot > 0 {
		gridSlot = bagSlot - 1
	}
	return &FabaoUpgradeResult{
		Item:           item,
		IsEquipped:     eqSlot >= 0,
		BagGridSlot:    gridSlot,
		OldTier:        curTier,
		NewTier:        nextTier,
		OldLevel:       oldLevel,
		NewLevel:       nextLevel,
		PolishConsumed: polishCost,
		RemovedMatIDs:  removedIDs,
		UpdatedMats:    updatedMats,
	}, nil
}

// UpgradeFabaoQuality 消耗 1 个对应等阶法宝砂提升法宝品质（良品→上品→精品→仙品）
func (p *Player) UpgradeFabaoQuality(instanceID int64) (*FabaoQualityUpgradeResult, error) {
	if p == nil || p.Bag == nil {
		return nil, fmt.Errorf("角色背包尚未就绪")
	}
	item, eqSlot, bagSlot, found := p.FindFabaoItemByInstanceID(instanceID)
	if !found || item == nil {
		return nil, fmt.Errorf("未找到指定法宝")
	}
	item.SyncMetaFromTemplate()
	tpl, okTpl := fabao.GetTemplate(item.TemplateID)
	if !okTpl || tpl == nil {
		return nil, fmt.Errorf("未找到法宝模板配置")
	}

	oldQuality := item.Quality
	if oldQuality >= config.QualityImmortal {
		return nil, fmt.Errorf("【%s】已达最高仙品品质，无需继续升品", item.Name)
	}
	if oldQuality < config.QualityCommon {
		oldQuality = config.QualityCommon
	}
	// 普通(1)→良品(2)需1等砂，良品(2)→上品(3)需2等砂，上品(3)→精品(4)需3等砂，精品(4)→仙品(5)需4等砂
	sandTier := oldQuality
	sandSpec, okSand := fabao.GetSandSpecByTier(sandTier)
	if !okSand || sandSpec == nil {
		return nil, fmt.Errorf("未找到对应等阶的法宝砂配方")
	}

	ownedSand := p.CountBagTemplate(sandSpec.TemplateID)
	if ownedSand < fabao.QualitySandCost {
		return nil, fmt.Errorf("材料不足：法宝升品需要 %s x%d（当前拥有 %d）", sandSpec.Name, fabao.QualitySandCost, ownedSand)
	}

	rmSand, updSand, _, err := p.ConsumeBagTemplate(sandSpec.TemplateID, fabao.QualitySandCost)
	if err != nil {
		return nil, err
	}

	item.Quality = sandSpec.TargetQuality
	item.TemplateID = fabao.ClientProtoID(tpl.KindIndex, item.Quality, tpl.IconFrame)
	item.SyncMetaFromTemplate()
	item.CalculateScore()
	if eqSlot >= 0 {
		p.RecalculateStats()
	}

	var gridSlot int16 = -1
	if bagSlot > 0 {
		gridSlot = bagSlot - 1
	}
	return &FabaoQualityUpgradeResult{
		Item:          item,
		IsEquipped:    eqSlot >= 0,
		BagGridSlot:   gridSlot,
		OldQuality:    oldQuality,
		NewQuality:    item.Quality,
		SandName:      sandSpec.Name,
		RemovedMatIDs: rmSand,
		UpdatedMats:   updSand,
	}, nil
}

// FabaoSandExchangeResult 描述一次法宝打磨石兑换法宝砂的结果
type FabaoSandExchangeResult struct {
	SandTier       int8
	SandName       string
	PolishConsumed int32
	IsBind         bool
	RemovedMatIDs  []int64
	UpdatedMats    []ConsumableSlotSync
}

// ExchangePolishForSand 在法宝大师处消耗法宝打磨石兑换 1 个对应等阶法宝砂
func (p *Player) ExchangePolishForSand(sandTier int8) (*FabaoSandExchangeResult, error) {
	if p == nil || p.Bag == nil {
		return nil, fmt.Errorf("角色背包尚未就绪")
	}
	sandSpec, ok := fabao.GetSandSpecByTier(sandTier)
	if !ok || sandSpec == nil || sandSpec.ExchangePolishCost <= 0 {
		return nil, fmt.Errorf("无效的法宝砂等阶")
	}
	ownedPolish := p.CountBagTemplate(fabao.PolishStoneID)
	if ownedPolish < sandSpec.ExchangePolishCost {
		return nil, fmt.Errorf("材料不足：兑换%s需要法宝打磨石 x%d，当前仅有 %d", sandSpec.Name, sandSpec.ExchangePolishCost, ownedPolish)
	}

	rmPolish, updPolish, usedBind, err := p.ConsumeBagTemplate(fabao.PolishStoneID, sandSpec.ExchangePolishCost)
	if err != nil {
		return nil, err
	}
	addedSand, addErr := p.AddBagStackWithBind(sandSpec.TemplateID, sandSpec.Name, 1, false)
	if addErr != nil {
		_, _ = p.AddBagStackWithBind(fabao.PolishStoneID, "法宝打磨石", sandSpec.ExchangePolishCost, usedBind)
		return nil, addErr
	}
	return &FabaoSandExchangeResult{
		SandTier:       sandTier,
		SandName:       sandSpec.Name,
		PolishConsumed: sandSpec.ExchangePolishCost,
		IsBind:         false,
		RemovedMatIDs:  rmPolish,
		UpdatedMats:    append(updPolish, addedSand...),
	}, nil
}

// AppendFabao 消耗法宝追加石与货币将指定法宝追加等级提升一级（上限 120 级）
func (p *Player) AppendFabao(instanceID int64, allowSilverFallback bool) (*FabaoAppendResult, bool, error) {
	if p == nil {
		return nil, false, fmt.Errorf("角色未就绪")
	}
	item, eqSlot, _, found := p.FindFabaoItemByInstanceID(instanceID)
	if !found || item == nil {
		return nil, false, fmt.Errorf("未找到指定法宝")
	}
	item.SyncMetaFromTemplate()
	stoneTier, stoneCount, coinCost, ok := fabao.AppendCost(item.FabaoAppendLevel)
	if !ok {
		return nil, false, fmt.Errorf("【%s】已达法宝追加上限 %d 级", item.Name, fabao.MaxAppendLevel)
	}
	stoneName := "法宝追加石"
	if sp, okSp := fabao.GetMaterialSpec(fabao.AppendStoneID); okSp && sp != nil {
		stoneName = sp.Name
	}
	ownedStone := p.CountBagTemplate(fabao.AppendStoneID)
	if ownedStone < stoneCount {
		return nil, false, fmt.Errorf("材料不足：本次追加需要 %s x%d（当前拥有 %d）", stoneName, stoneCount, ownedStone)
	}

	usedReserve, usedSilver, needConfirm, paid := p.SpendCoinWithReserveFirst(coinCost, allowSilverFallback)
	if !paid {
		if needConfirm {
			return nil, true, fmt.Errorf("储备金不足，本次追加需消耗 %d（可用银两补足）", coinCost)
		}
		return nil, false, fmt.Errorf("货币不足：本次追加需要 %d", coinCost)
	}

	removedIDs, updated, _, consumeErr := p.ConsumeBagTemplate(fabao.AppendStoneID, stoneCount)
	if consumeErr != nil {
		if usedReserve > 0 {
			p.AddReserveCoins(usedReserve)
		}
		if usedSilver > 0 {
			p.AddSilver(usedSilver)
		}
		return nil, false, consumeErr
	}

	oldLevel := item.FabaoAppendLevel
	newLevel, dropped, succeeded, protected := fabao.ResolveAppendRoll(oldLevel, fabao.RollAppendChance(), fabao.RollAppendChance())
	item.FabaoAppendLevel = newLevel
	item.CalculateScore()
	if eqSlot >= 0 {
		p.RecalculateStats()
	}
	return &FabaoAppendResult{
		Item:          item,
		IsEquipped:    eqSlot >= 0,
		OldLevel:      oldLevel,
		NewLevel:      item.FabaoAppendLevel,
		Dropped:       dropped,
		Succeeded:     succeeded,
		Protected:     protected,
		FireTier:      stoneTier,
		FireName:      stoneName,
		FireConsumed:  stoneCount,
		CoinCost:      coinCost,
		RemovedMatIDs: removedIDs,
		UpdatedMats:   updated,
	}, false, nil
}

// ReforgeFabaoEffects 消耗灵气与储备金（不足可银两补足）同步洗炼法宝祭宝特技与门派特效
func (p *Player) ReforgeFabaoEffects(instanceID int64, allowSilverFallback bool) (*Item, []fabao.EffectEntry, bool, bool, error) {
	if p == nil {
		return nil, nil, false, false, fmt.Errorf("角色未就绪")
	}
	item, eqSlot, _, found := p.FindFabaoItemByInstanceID(instanceID)
	if !found || item == nil {
		return nil, nil, false, false, fmt.Errorf("未找到指定法宝")
	}
	item.SyncMetaFromTemplate()
	if p.Wealth.Aura < fabao.ReforgeAuraCost {
		return nil, nil, eqSlot >= 0, false, fmt.Errorf("灵气不足：洗炼法宝需要 %d 灵气（当前 %d）", fabao.ReforgeAuraCost, p.Wealth.Aura)
	}
	_, _, needConfirm, paid := p.SpendCoinWithReserveFirst(fabao.ReforgeCoinCost, allowSilverFallback)
	if !paid {
		if needConfirm {
			return nil, nil, eqSlot >= 0, true, fmt.Errorf("储备金不足，洗炼法宝需消耗 %d（可用银两补足）", fabao.ReforgeCoinCost)
		}
		return nil, nil, eqSlot >= 0, false, fmt.Errorf("货币不足：洗炼法宝需要 %d", fabao.ReforgeCoinCost)
	}
	p.mu.Lock()
	p.Wealth.Aura -= fabao.ReforgeAuraCost
	p.mu.Unlock()

	newSkillID, newEffects := fabao.RollSkillAndEffectsAvoiding(item.FabaoSkillID, item.FabaoEffects)
	item.FabaoSkillID = newSkillID
	item.FabaoEffects = newEffects
	item.FabaoRandomEffects = fabao.RollRandomEffectsAvoiding(item.FabaoRandomEffects)
	return item, newEffects, eqSlot >= 0, false, nil
}

// FabaoChangeTemplateResult 描述一次法宝更换种类的消耗与结果
type FabaoChangeTemplateResult struct {
	Item           *Item
	OldName        string
	NewName        string
	IsEquipped     bool
	EquipSlot      int
	BagGridSlot    int16
	PolishConsumed int32
	RemovedMatIDs  []int64
	UpdatedMats    []ConsumableSlotSync
}

// ChangeFabaoTemplate 消耗 99 个法宝打磨石将指定法宝更换为另一种法宝模板，保留原有培养属性
func (p *Player) ChangeFabaoTemplate(instanceID int64, targetTemplateID int32) (*FabaoChangeTemplateResult, error) {
	if p == nil || p.Bag == nil {
		return nil, fmt.Errorf("角色背包尚未就绪")
	}
	item, eqSlot, bagSlot, found := p.FindFabaoItemByInstanceID(instanceID)
	if !found || item == nil {
		return nil, fmt.Errorf("未找到指定法宝")
	}
	item.SyncMetaFromTemplate()

	srcTpl, okSrc := fabao.GetTemplate(item.TemplateID)
	if !okSrc || srcTpl == nil {
		return nil, fmt.Errorf("当前法宝模板配置无效")
	}
	targetTpl, okTarget := fabao.GetTemplate(targetTemplateID)
	if !okTarget || targetTpl == nil {
		return nil, fmt.Errorf("未找到目标法宝配置")
	}
	if srcTpl.KindIndex == targetTpl.KindIndex {
		return nil, fmt.Errorf("目标法宝与当前法宝种类相同，无需更换")
	}
	if eqSlot >= 0 && countOtherEquippedFabaoKind(p.EnsureFabao(), eqSlot, targetTpl.KindIndex) >= fabao.MaxSameKindEquipped {
		return nil, fmt.Errorf("同种类法宝最多只能同时佩戴%d件，请先卸下后再更换", fabao.MaxSameKindEquipped)
	}

	ownedPolish := p.CountBagTemplate(fabao.PolishStoneID)
	if ownedPolish < fabao.ChangeTemplatePolishCost {
		return nil, fmt.Errorf("材料不足：法宝更换需要 法宝打磨石 x%d（当前拥有 %d）", fabao.ChangeTemplatePolishCost, ownedPolish)
	}

	removedIDs, updatedMats, _, err := p.ConsumeBagTemplate(fabao.PolishStoneID, fabao.ChangeTemplatePolishCost)
	if err != nil {
		return nil, err
	}

	oldName := item.Name
	item.TemplateID = targetTpl.ProtoIDForQuality(item.Quality)
	item.Name = targetTpl.Name
	item.SyncMetaFromTemplate()
	item.CalculateScore()
	if eqSlot >= 0 {
		p.RecalculateStats()
	}

	var gridSlot int16 = -1
	if bagSlot > 0 {
		gridSlot = bagSlot - 1
	}
	return &FabaoChangeTemplateResult{
		Item:           item,
		OldName:        oldName,
		NewName:        item.Name,
		IsEquipped:     eqSlot >= 0,
		EquipSlot:      eqSlot,
		BagGridSlot:    gridSlot,
		PolishConsumed: fabao.ChangeTemplatePolishCost,
		RemovedMatIDs:  removedIDs,
		UpdatedMats:    updatedMats,
	}, nil
}

// EnforceFabaoSameKindLimit 检查已佩戴法宝同种类上限，超出2件的自动放回背包或仓库避免丢失
func (p *Player) EnforceFabaoSameKindLimit() int {
	if p == nil || p.Fabao == nil {
		return 0
	}
	counts := make(map[int8]int, fabao.EquipSlotCount)
	moved := 0
	for i := 0; i < FabaoEquipSlotCount; i++ {
		it := p.Fabao.Slots[i]
		if it == nil {
			continue
		}
		kind := fabao.TemplateKindIndex(it.TemplateID)
		if kind <= 0 {
			continue
		}
		if counts[kind] >= fabao.MaxSameKindEquipped {
			p.Fabao.Slots[i] = nil
			if int(p.Fabao.DisplaySlot) == i {
				p.Fabao.DisplaySlot = -1
			}
			if _, err := p.AddBagItem(it); err != nil {
				st := p.EnsureStorage()
				placed := false
				if st != nil {
					st.mu.Lock()
					capLimit := st.Capacity
					if capLimit <= 0 {
						capLimit = DefaultStorageCapacity
					}
					for slot := int16(1); slot <= capLimit; slot++ {
						if _, exists := st.Slots[slot]; !exists {
							st.Slots[slot] = it
							placed = true
							break
						}
					}
					st.mu.Unlock()
				}
				if !placed && p.Bag != nil {
					p.Bag.mu.Lock()
					for slot := int16(1); ; slot++ {
						if _, exists := p.Bag.Slots[slot]; !exists {
							p.Bag.Slots[slot] = it
							break
						}
					}
					p.Bag.mu.Unlock()
				}
			}
			moved++
			continue
		}
		counts[kind]++
	}
	return moved
}

// PruneUnsupportedFabaos 清理已下架的旧法宝（仅保留昊天塔、东皇钟、昆仑镜、崆峒印、炼妖壶），返回被删除数量
func (p *Player) PruneUnsupportedFabaos() int {
	if p == nil {
		return 0
	}
	isUnsupported := func(it *Item) bool {
		return it != nil && it.IsFabao() && !fabao.IsSupportedTemplateID(it.TemplateID)
	}
	removed := 0
	if p.Fabao != nil {
		for i := range p.Fabao.Slots {
			if isUnsupported(p.Fabao.Slots[i]) {
				p.Fabao.Slots[i] = nil
				if int(p.Fabao.DisplaySlot) == i {
					p.Fabao.DisplaySlot = -1
				}
				removed++
			}
		}
	}
	pruneInv := func(inv *Inventory) {
		if inv == nil {
			return
		}
		inv.mu.Lock()
		for slot, it := range inv.Slots {
			if isUnsupported(it) {
				delete(inv.Slots, slot)
				removed++
			}
		}
		inv.mu.Unlock()
	}
	pruneInv(p.Equipment)
	pruneInv(p.Bag)
	pruneInv(p.Storage)
	pruneInv(p.MaterialBag)
	if len(p.ShopBuyback) > 0 {
		kept := p.ShopBuyback[:0]
		for _, entry := range p.ShopBuyback {
			if entry != nil && isUnsupported(entry.Item) {
				removed++
				continue
			}
			kept = append(kept, entry)
		}
		p.ShopBuyback = kept
	}
	return removed
}

// FormatFabaoSummaryLine 返回法宝在查看他人或养成页的简要描述行
func FormatFabaoSummaryLine(item *Item) string {
	if item == nil {
		return "空"
	}
	item.SyncMetaFromTemplate()
	qTag := config.QualityColorTag(item.Quality)
	parts := []string{
		fmt.Sprintf("%s%s*0（%s %d级 %d孔）", qTag, item.Name, config.QualityTierName(item.Quality), item.RequiredLevel, item.SocketCount),
	}
	if item.FabaoAppendLevel > 0 {
		parts = append(parts, fmt.Sprintf("追加%d级", item.FabaoAppendLevel))
	}
	if sk, ok := fabao.GetSkillSpec(item.FabaoSkillID); ok {
		parts = append(parts, "特技:"+sk.Name)
	}
	return strings.Join(parts, " ")
}
