package app

import (
	"fmt"
	"sort"
	"strings"

	"tw_wind/config"
)

// EquipAppendResult 单次装备或羽翼追加结果与资源消耗明细
type EquipAppendResult struct {
	Item                *Item
	IsEquipped          bool
	ContainerSlot       int16
	StatKey             string
	StatName            string
	IsSwitch            bool
	OldStatKey          string
	OldStatName         string
	OldLevel            int8
	NewLevel            int8
	TotalBonus          int32
	FireTier            int8
	FireName            string
	FireConsumed        int32
	CoinCost            int64
	AuraConsumed        int32
	CultivationConsumed int32
	RemovedMatIDs       []int64
	UpdatedMats         []ConsumableSlotSync
}

// CanAppend 判断物品是否支持装备追加（羽翼与非装备不可追加）
func (item *Item) CanAppend() bool {
	if item == nil {
		return false
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return false
	}
	if item.Slot == EquipSlotWing || item.IsWing() {
		return false
	}
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		return tpl.CanAppend()
	}
	return true
}

// AvailableAppendStats 返回装备可追加的属性定义列表
func (item *Item) AvailableAppendStats() []config.EquipAppendStatDef {
	if !item.CanAppend() {
		return nil
	}
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		return tpl.AvailableAppendStats(item.Quality)
	}
	return config.AvailableAppendStatsFromComputed(config.EquipmentComputedStats{
		PhysAtk: item.Stats.PhysAtk,
		MagAtk:  item.Stats.MagAtk,
		PhysDef: item.Stats.PhysDef,
		MagDef:  item.Stats.MagDef,
		MaxHP:   item.Stats.MaxHP,
		MaxMP:   item.Stats.MaxMP,
		Speed:   int32(item.Stats.Speed),
		Hit:     int32(item.Stats.Hit),
		Dodge:   int32(item.Stats.Dodge),
	})
}

// CanWingAppend 判断物品是否支持羽翼追加
func (item *Item) CanWingAppend() bool {
	return item != nil && item.IsWing()
}

// AvailableWingAppendStats 返回羽翼可追加的属性定义列表
func (item *Item) AvailableWingAppendStats() []config.EquipAppendStatDef {
	if !item.CanWingAppend() {
		return nil
	}
	return config.AllWingAppendStats()
}

// AppendBonusStats 计算装备或羽翼当前追加等级带来的属性加成
func (item *Item) AppendBonusStats() CombatStats {
	if item == nil || item.AppendLevel <= 0 {
		return CombatStats{}
	}
	var val int32
	if item.IsWing() {
		val = config.WingAppendStatValue(item.AppendStatKey, item.AppendLevel)
	} else if item.CanAppend() {
		val = config.EquipAppendStatValue(item.AppendStatKey, item.AppendLevel)
	} else {
		return CombatStats{}
	}
	if val <= 0 {
		return CombatStats{}
	}
	switch strings.TrimSpace(item.AppendStatKey) {
	case "speed":
		return CombatStats{Speed: int16(val)}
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
	case "max_mp":
		return CombatStats{MaxMP: val}
	case "hit":
		return CombatStats{Hit: int16(val)}
	case "dodge":
		return CombatStats{Dodge: int16(val)}
	default:
		return CombatStats{}
	}
}

// CountFireEssenceByTier 统计材料背包中指定等阶火精的总数量（含绑定与非绑定）
func (p *Player) CountFireEssenceByTier(tier int8) int32 {
	if p == nil {
		return 0
	}
	fireTpl, ok := config.GetFireEssenceTemplateByTier(tier)
	if !ok || fireTpl == nil {
		return 0
	}
	return p.CountSynthMaterials(fireTpl.TemplateID, true, false) +
		p.CountSynthMaterials(fireTpl.TemplateID, true, true)
}

// FindFirstFireEssenceStackByTier 返回材料背包中指定等阶火精的首个堆叠实例（优先非绑定）
func (p *Player) FindFirstFireEssenceStackByTier(tier int8) (*Item, bool) {
	if p == nil || p.MaterialBag == nil {
		return nil, false
	}
	fireTpl, ok := config.GetFireEssenceTemplateByTier(tier)
	if !ok || fireTpl == nil {
		return nil, false
	}
	p.MaterialBag.mu.RLock()
	defer p.MaterialBag.mu.RUnlock()

	var bestSlot int16
	var bestItem *Item
	for slot, it := range p.MaterialBag.Slots {
		if it == nil || it.Count <= 0 || it.TemplateID != fireTpl.TemplateID {
			continue
		}
		if bestItem == nil || (!it.IsBind && bestItem.IsBind) || (it.IsBind == bestItem.IsBind && slot < bestSlot) {
			bestSlot = slot
			bestItem = it
		}
	}
	return bestItem, bestItem != nil
}

// ConsumeFireEssenceByTier 从材料背包扣减指定等阶火精，优先消耗非绑定火精再消耗绑定火精
func (p *Player) ConsumeFireEssenceByTier(tier int8, count int32) (removedIDs []int64, updated []ConsumableSlotSync, usedBind bool, err error) {
	if p == nil {
		return nil, nil, false, fmt.Errorf("角色尚未就绪")
	}
	if count <= 0 {
		return nil, nil, false, fmt.Errorf("火精消耗数量必须大于 0")
	}
	fireTpl, ok := config.GetFireEssenceTemplateByTier(tier)
	if !ok || fireTpl == nil {
		return nil, nil, false, fmt.Errorf("无效的火精等阶：%d", tier)
	}

	matBag := p.EnsureMaterialBag()
	if matBag == nil {
		return nil, nil, false, fmt.Errorf("材料背包尚未就绪")
	}

	matBag.mu.Lock()
	defer matBag.mu.Unlock()

	type slotItem struct {
		slot int16
		item *Item
	}
	var unboundSlots []slotItem
	var boundSlots []slotItem
	var totalAvail int64

	for slot, it := range matBag.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.Count <= 0 {
			continue
		}
		if it.TemplateID != fireTpl.TemplateID {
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
		return nil, nil, false, fmt.Errorf("%s不足（需%d个，当前%d个）", fireTpl.Name, count, totalAvail)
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
		if it.IsBind {
			usedBind = true
		}
		remain -= take
		if it.Count > take {
			it.Count -= take
			gSlot := MaterialBagGridSlotOffset + entry.slot - 1
			if gSlot < MaterialBagGridSlotOffset {
				gSlot = MaterialBagGridSlotOffset
			}
			updated = append(updated, ConsumableSlotSync{
				Item:     it,
				GridSlot: gSlot,
			})
		} else {
			delete(matBag.Slots, entry.slot)
			removedIDs = append(removedIDs, it.InstanceID)
		}
	}

	return removedIDs, updated, usedBind, nil
}

// AppendEquipmentStat 对随身背包中的装备执行一次属性追加
func (p *Player) AppendEquipmentStat(equipInstanceID int64, statKey string, allowSilverFallback bool) (res EquipAppendResult, usedReserve, usedSilver int64, needConfirm bool, err error) {
	if p == nil {
		return res, 0, 0, false, fmt.Errorf("角色尚未就绪")
	}
	if equipInstanceID <= 0 {
		return res, 0, 0, false, fmt.Errorf("请先选择要追加的装备")
	}
	if _, _, inEquip := p.FindEquippedItem(equipInstanceID); inEquip {
		return res, 0, 0, false, fmt.Errorf("仅限随身背包中的装备可进行追加，请先卸下至背包")
	}

	item, containerSlot, found := p.FindBagItem(equipInstanceID)
	if !found || item == nil {
		return res, 0, 0, false, fmt.Errorf("仅限随身背包中的装备可进行追加，未在背包中找到该装备")
	}

	item.SyncMetaFromTemplate()
	if item.IsWing() {
		return res, 0, 0, false, fmt.Errorf("羽翼类装备无法进行装备追加，请前往羽翼专家处进行羽翼追加")
	}
	if !item.CanAppend() {
		return res, 0, 0, false, fmt.Errorf("该装备不支持追加属性")
	}

	avail := item.AvailableAppendStats()
	if len(avail) == 0 {
		return res, 0, 0, false, fmt.Errorf("【%s】没有可供追加的基础属性", item.Name)
	}

	statKey = strings.TrimSpace(statKey)
	existingKey := strings.TrimSpace(item.AppendStatKey)
	oldStatName := ""
	isSwitch := false
	if item.AppendLevel > 0 && existingKey != "" {
		if def, ok := config.GetEquipAppendStatDef(existingKey); ok {
			oldStatName = def.Name
		} else {
			oldStatName = existingKey
		}
		if statKey == "" {
			statKey = existingKey
		} else if statKey != existingKey {
			isSwitch = true
		}
	}

	if statKey == "" {
		return res, 0, 0, false, fmt.Errorf("请先选择要追加的属性")
	}

	var statDef config.EquipAppendStatDef
	allowed := false
	for _, candidate := range avail {
		if candidate.Key == statKey {
			statDef = candidate
			allowed = true
			break
		}
	}
	if !allowed {
		return res, 0, 0, false, fmt.Errorf("【%s】不支持追加该属性", item.Name)
	}

	var (
		fireTier  int8
		fireCount int32
		coinCost  int64
		ok        bool
	)
	if isSwitch {
		if item.AppendLevel < 1 || item.AppendLevel > config.MaxEquipmentAppendLevel {
			return res, 0, 0, false, fmt.Errorf("【%s】当前追加等级异常", item.Name)
		}
		fireTier, fireCount, coinCost, ok = config.EquipAppendSwitchCost(item.AppendLevel)
	} else {
		if item.AppendLevel >= config.MaxEquipmentAppendLevel {
			return res, 0, 0, false, fmt.Errorf("【%s】已达到追加上限 %d 级", item.Name, config.MaxEquipmentAppendLevel)
		}
		fireTier, fireCount, coinCost, ok = config.EquipAppendCost(item.AppendLevel)
	}
	if !ok {
		return res, 0, 0, false, fmt.Errorf("【%s】当前追加等级异常", item.Name)
	}
	fireTpl, hasFireTpl := config.GetFireEssenceTemplateByTier(fireTier)
	if !hasFireTpl || fireTpl == nil {
		return res, 0, 0, false, fmt.Errorf("未找到 %d 等火精配置", fireTier)
	}

	availFire := p.CountFireEssenceByTier(fireTier)
	if availFire < fireCount {
		return res, 0, 0, false, fmt.Errorf("%s不足（需%d个，当前%d个）", fireTpl.Name, fireCount, availFire)
	}

	var coinOK bool
	usedReserve, usedSilver, needConfirm, coinOK = p.SpendCoinWithReserveFirst(coinCost, allowSilverFallback)
	if needConfirm {
		return res, 0, 0, true, nil
	}
	if !coinOK {
		return res, 0, 0, false, fmt.Errorf("货币不足（需%d，储备金%d、银两%d）", coinCost, p.Wealth.ReserveCoins, p.Wealth.SilverCoins)
	}

	removedIDs, updatedMats, usedBind, consumeErr := p.ConsumeFireEssenceByTier(fireTier, fireCount)
	if consumeErr != nil {
		p.RefundCoins(usedReserve, usedSilver)
		return res, 0, 0, false, consumeErr
	}

	if usedBind {
		item.IsBind = true
	}
	oldLevel := item.AppendLevel
	newLevel := oldLevel + 1
	if isSwitch {
		newLevel = oldLevel
	}
	item.AppendStatKey = statDef.Key
	item.AppendLevel = newLevel
	item.CalculateScore()
	p.RecalculateStats()

	res = EquipAppendResult{
		Item:          item,
		IsEquipped:    false,
		ContainerSlot: containerSlot,
		StatKey:       statDef.Key,
		StatName:      statDef.Name,
		IsSwitch:      isSwitch,
		OldStatKey:    existingKey,
		OldStatName:   oldStatName,
		OldLevel:      oldLevel,
		NewLevel:      newLevel,
		TotalBonus:    config.EquipAppendStatValue(statDef.Key, newLevel),
		FireTier:      fireTier,
		FireName:      fireTpl.Name,
		FireConsumed:  fireCount,
		CoinCost:      coinCost,
		RemovedMatIDs: removedIDs,
		UpdatedMats:   updatedMats,
	}
	return res, usedReserve, usedSilver, false, nil
}

// AppendWingStat 对随身背包中的羽翼执行一次属性追加或切换追加属性
func (p *Player) AppendWingStat(wingInstanceID int64, statKey string, allowSilverFallback bool) (res EquipAppendResult, usedReserve, usedSilver int64, needConfirm bool, err error) {
	if p == nil {
		return res, 0, 0, false, fmt.Errorf("角色尚未就绪")
	}
	if wingInstanceID <= 0 {
		return res, 0, 0, false, fmt.Errorf("请先选择要追加的羽翼")
	}
	if _, _, inEquip := p.FindEquippedItem(wingInstanceID); inEquip {
		return res, 0, 0, false, fmt.Errorf("仅限随身背包中的羽翼可进行追加，请先卸下至背包")
	}

	item, containerSlot, found := p.FindBagItem(wingInstanceID)
	if !found || item == nil {
		return res, 0, 0, false, fmt.Errorf("仅限随身背包中的羽翼可进行追加，未在背包中找到该羽翼")
	}

	item.SyncMetaFromTemplate()
	if !item.CanWingAppend() {
		return res, 0, 0, false, fmt.Errorf("仅限羽翼类装备可进行羽翼追加")
	}

	statKey = strings.TrimSpace(statKey)
	existingKey := strings.TrimSpace(item.AppendStatKey)
	oldStatName := ""
	isSwitch := false
	if item.AppendLevel > 0 && existingKey != "" {
		if def, ok := config.GetWingAppendStatDef(existingKey); ok {
			oldStatName = def.Name
		} else if def, ok := config.GetEquipAppendStatDef(existingKey); ok {
			oldStatName = def.Name
		} else {
			oldStatName = existingKey
		}
		if statKey == "" {
			statKey = existingKey
		} else if statKey != existingKey {
			isSwitch = true
		}
	}

	if statKey == "" {
		return res, 0, 0, false, fmt.Errorf("请先选择要追加的属性")
	}

	statDef, allowed := config.GetWingAppendStatDef(statKey)
	if !allowed {
		return res, 0, 0, false, fmt.Errorf("【%s】不支持追加该属性", item.Name)
	}

	var (
		fireTier  int8
		fireCount int32
		coinCost  int64
		auraCost  int32
		cultCost  int32
		ok        bool
	)
	if isSwitch {
		if item.AppendLevel < 1 || item.AppendLevel > config.MaxEquipmentAppendLevel {
			return res, 0, 0, false, fmt.Errorf("【%s】当前追加等级异常", item.Name)
		}
		fireTier, fireCount, coinCost, auraCost, cultCost, ok = config.WingAppendSwitchCost(item.AppendLevel)
	} else {
		if item.AppendLevel >= config.MaxEquipmentAppendLevel {
			return res, 0, 0, false, fmt.Errorf("【%s】已达到追加上限 %d 级", item.Name, config.MaxEquipmentAppendLevel)
		}
		fireTier, fireCount, coinCost, auraCost, cultCost, ok = config.WingAppendCost(item.AppendLevel)
	}
	if !ok {
		return res, 0, 0, false, fmt.Errorf("【%s】当前追加等级异常", item.Name)
	}
	fireTpl, hasFireTpl := config.GetFireEssenceTemplateByTier(fireTier)
	if !hasFireTpl || fireTpl == nil {
		return res, 0, 0, false, fmt.Errorf("未找到 %d 等火精配置", fireTier)
	}

	availFire := p.CountFireEssenceByTier(fireTier)
	if availFire < fireCount {
		return res, 0, 0, false, fmt.Errorf("%s不足（需%d个，当前%d个）", fireTpl.Name, fireCount, availFire)
	}
	if p.Wealth.Aura < auraCost {
		return res, 0, 0, false, fmt.Errorf("灵气不足（需%d，当前%d）", auraCost, p.Wealth.Aura)
	}
	if p.Wealth.Cultivation < cultCost {
		return res, 0, 0, false, fmt.Errorf("修为不足（需%d，当前%d）", cultCost, p.Wealth.Cultivation)
	}

	var coinOK bool
	usedReserve, usedSilver, needConfirm, coinOK = p.SpendCoinWithReserveFirst(coinCost, allowSilverFallback)
	if needConfirm {
		return res, 0, 0, true, nil
	}
	if !coinOK {
		return res, 0, 0, false, fmt.Errorf("货币不足（需%d，储备金%d、银两%d）", coinCost, p.Wealth.ReserveCoins, p.Wealth.SilverCoins)
	}

	removedIDs, updatedMats, usedBind, consumeErr := p.ConsumeFireEssenceByTier(fireTier, fireCount)
	if consumeErr != nil {
		p.RefundCoins(usedReserve, usedSilver)
		return res, 0, 0, false, consumeErr
	}

	p.Wealth.Aura -= auraCost
	p.Wealth.Cultivation -= cultCost
	if usedBind {
		item.IsBind = true
	}
	oldLevel := item.AppendLevel
	newLevel := oldLevel + 1
	if isSwitch {
		newLevel = oldLevel
	}
	item.AppendStatKey = statDef.Key
	item.AppendLevel = newLevel
	item.CalculateScore()
	p.RecalculateStats()

	res = EquipAppendResult{
		Item:                item,
		IsEquipped:          false,
		ContainerSlot:       containerSlot,
		StatKey:             statDef.Key,
		StatName:            statDef.Name,
		IsSwitch:            isSwitch,
		OldStatKey:          existingKey,
		OldStatName:         oldStatName,
		OldLevel:            oldLevel,
		NewLevel:            newLevel,
		TotalBonus:          config.WingAppendStatValue(statDef.Key, newLevel),
		FireTier:            fireTier,
		FireName:            fireTpl.Name,
		FireConsumed:        fireCount,
		CoinCost:            coinCost,
		AuraConsumed:        auraCost,
		CultivationConsumed: cultCost,
		RemovedMatIDs:       removedIDs,
		UpdatedMats:         updatedMats,
	}
	return res, usedReserve, usedSilver, false, nil
}
