package player

import (
	"fmt"
	"sort"
	"strings"

	"tw_wind/config"
)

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

// CountSilverByTier 统计材料背包中指定等阶纯银的总数量（含绑定与非绑定）
func (p *Player) CountSilverByTier(tier int8) int32 {
	if p == nil {
		return 0
	}
	silverTpl, ok := config.GetSilverTemplateByTier(tier)
	if !ok || silverTpl == nil {
		return 0
	}
	return p.CountSynthMaterials(silverTpl.TemplateID, true, false) +
		p.CountSynthMaterials(silverTpl.TemplateID, true, true)
}

// ConsumeSilverByTier 从材料背包扣减指定等阶纯银，优先消耗非绑定再消耗绑定
func (p *Player) ConsumeSilverByTier(tier int8, count int32) (removedIDs []int64, updated []ConsumableSlotSync, usedBind bool, err error) {
	if p == nil {
		return nil, nil, false, fmt.Errorf("角色尚未就绪")
	}
	if count <= 0 {
		return nil, nil, false, fmt.Errorf("纯银消耗数量必须大于 0")
	}
	silverTpl, ok := config.GetSilverTemplateByTier(tier)
	if !ok || silverTpl == nil {
		return nil, nil, false, fmt.Errorf("无效的纯银等阶：%d", tier)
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
		if it.TemplateID != silverTpl.TemplateID {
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
		return nil, nil, false, fmt.Errorf("%s不足（需%d个，当前%d个）", silverTpl.Name, count, totalAvail)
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

// appendItemStat 统一处理装备与羽翼属性追加及切换逻辑
func (p *Player) appendItemStat(instanceID int64, statKey string, wingMode, allowSilverFallback bool) (res EquipAppendResult, usedReserve, usedSilver int64, needConfirm bool, err error) {
	label := "装备"
	if wingMode {
		label = "羽翼"
	}
	if p == nil {
		return res, 0, 0, false, fmt.Errorf("角色尚未就绪")
	}
	if instanceID <= 0 {
		return res, 0, 0, false, fmt.Errorf("请先选择要追加的%s", label)
	}
	if _, _, inEquip := p.FindEquippedItem(instanceID); inEquip {
		return res, 0, 0, false, fmt.Errorf("仅限随身背包中的%s可进行追加，请先卸下至背包", label)
	}

	item, containerSlot, found := p.FindBagItem(instanceID)
	if !found || item == nil {
		return res, 0, 0, false, fmt.Errorf("仅限随身背包中的%s可进行追加，未在背包中找到该%s", label, label)
	}

	item.SyncMetaFromTemplate()
	var avail []config.EquipAppendStatDef
	if wingMode {
		if !item.CanWingAppend() {
			return res, 0, 0, false, fmt.Errorf("仅限羽翼类装备可进行羽翼追加")
		}
	} else {
		if item.IsWing() {
			return res, 0, 0, false, fmt.Errorf("羽翼类装备无法进行装备追加，请前往羽翼专家处进行羽翼追加")
		}
		if item.IsFabao() {
			return res, 0, 0, false, fmt.Errorf("法宝无法进行装备追加，请前往法宝大师处进行法宝追加")
		}
		if !item.CanAppend() {
			return res, 0, 0, false, fmt.Errorf("该装备不支持追加属性")
		}
		avail = item.AvailableAppendStats()
		if len(avail) == 0 {
			return res, 0, 0, false, fmt.Errorf("【%s】没有可供追加的基础属性", item.Name)
		}
	}

	statKey = strings.TrimSpace(statKey)
	existingKey := strings.TrimSpace(item.AppendStatKey)
	oldStatName := ""
	isSwitch := false
	if item.AppendLevel > 0 && existingKey != "" {
		if wingMode {
			if def, ok := config.GetWingAppendStatDef(existingKey); ok {
				oldStatName = def.Name
			} else if def, ok := config.GetEquipAppendStatDef(existingKey); ok {
				oldStatName = def.Name
			} else {
				oldStatName = existingKey
			}
		} else {
			if def, ok := config.GetEquipAppendStatDef(existingKey); ok {
				oldStatName = def.Name
			} else {
				oldStatName = existingKey
			}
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
	var allowed bool
	if wingMode {
		statDef, allowed = config.GetWingAppendStatDef(statKey)
	} else {
		for _, candidate := range avail {
			if candidate.Key == statKey {
				statDef = candidate
				allowed = true
				break
			}
		}
	}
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
		if wingMode {
			fireTier, fireCount, coinCost, auraCost, cultCost, ok = config.WingAppendSwitchCost(item.AppendLevel)
		} else {
			fireTier, fireCount, coinCost, ok = config.EquipAppendSwitchCost(item.AppendLevel)
		}
	} else {
		if item.AppendLevel >= config.MaxEquipmentAppendLevel {
			return res, 0, 0, false, fmt.Errorf("【%s】已达到追加上限 %d 级", item.Name, config.MaxEquipmentAppendLevel)
		}
		if wingMode {
			fireTier, fireCount, coinCost, auraCost, cultCost, ok = config.WingAppendCost(item.AppendLevel)
		} else {
			fireTier, fireCount, coinCost, ok = config.EquipAppendCost(item.AppendLevel)
		}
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
	if auraCost > 0 && p.Wealth.Aura < auraCost {
		return res, 0, 0, false, fmt.Errorf("灵气不足（需%d，当前%d）", auraCost, p.Wealth.Aura)
	}
	if cultCost > 0 && p.Wealth.Cultivation < cultCost {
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

	totalBonus := config.EquipAppendStatValue(statDef.Key, newLevel)
	if wingMode {
		totalBonus = config.WingAppendStatValue(statDef.Key, newLevel)
	}
	return EquipAppendResult{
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
		TotalBonus:          totalBonus,
		FireTier:            fireTier,
		FireName:            fireTpl.Name,
		FireConsumed:        fireCount,
		CoinCost:            coinCost,
		AuraConsumed:        auraCost,
		CultivationConsumed: cultCost,
		RemovedMatIDs:       removedIDs,
		UpdatedMats:         updatedMats,
	}, usedReserve, usedSilver, false, nil
}

// AppendEquipmentStat 对随身背包中的装备执行一次属性追加
func (p *Player) AppendEquipmentStat(equipInstanceID int64, statKey string, allowSilverFallback bool) (res EquipAppendResult, usedReserve, usedSilver int64, needConfirm bool, err error) {
	return p.appendItemStat(equipInstanceID, statKey, false, allowSilverFallback)
}

// AppendWingStat 对随身背包中的羽翼执行一次属性追加或切换追加属性
func (p *Player) AppendWingStat(wingInstanceID int64, statKey string, allowSilverFallback bool) (res EquipAppendResult, usedReserve, usedSilver int64, needConfirm bool, err error) {
	return p.appendItemStat(wingInstanceID, statKey, true, allowSilverFallback)
}

func ClassifyEquipSetCategory(slot EquipSlot) config.EquipSetCategory {
	switch slot {
	case EquipSlotShoulder, EquipSlotArmor, EquipSlotBelt, EquipSlotPants, EquipSlotCloak, EquipSlotShoes:
		return config.EquipSetCommon
	case EquipSlotHelmet, EquipSlotNecklace, EquipSlotBracer, EquipSlotGloves, EquipSlotRingLeft, EquipSlotRingRgt:
		return config.EquipSetSect
	default:
		return config.EquipSetNone
	}
}

type equipSetGroupKey struct {
	category config.EquipSetCategory
	reqLevel int16
}

type equipSetGroupCount struct {
	immortal int
	eligible int
}

// EvaluateEquipmentSets 统计已穿戴装备激活的通用套装与门派套装
func EvaluateEquipmentSets(eq *Inventory) []config.EquipSetEntry {
	if eq == nil {
		return nil
	}
	groups := make(map[equipSetGroupKey]*equipSetGroupCount)

	eq.mu.RLock()
	for slotKey, item := range eq.Slots {
		if item == nil || item.RequiredLevel <= 0 {
			continue
		}
		slot := item.Slot
		if slot == EquipSlotNone {
			slot = EquipSlot(slotKey)
		}
		category := ClassifyEquipSetCategory(slot)
		if category == config.EquipSetNone {
			continue
		}
		if item.Quality != config.QualityImmortal && item.Quality != config.QualityExquisite {
			continue
		}
		key := equipSetGroupKey{category: category, reqLevel: item.RequiredLevel}
		cnt := groups[key]
		if cnt == nil {
			cnt = &equipSetGroupCount{}
			groups[key] = cnt
		}
		cnt.eligible++
		if item.Quality == config.QualityImmortal {
			cnt.immortal++
		}
	}
	eq.mu.RUnlock()

	if len(groups) == 0 {
		return nil
	}

	tiers := [3]int8{2, 4, 6}
	entries := make([]config.EquipSetEntry, 0, len(groups)*2)
	for key, cnt := range groups {
		effLvl := config.EquipSetEffectiveLevel(key.reqLevel)
		for _, tier := range tiers {
			var quality int8
			var count int
			switch {
			case cnt.immortal >= int(tier):
				quality = config.QualityImmortal
				count = cnt.immortal
			case cnt.eligible >= int(tier):
				quality = config.QualityExquisite
				count = cnt.eligible
			default:
				continue
			}
			bonus := config.ComputeEquipSetTierBonus(key.category, key.reqLevel, tier, quality)
			entries = append(entries, config.EquipSetEntry{
				Category:       key.category,
				RequiredLevel:  key.reqLevel,
				EffectiveLevel: effLvl,
				Tier:           tier,
				Quality:        quality,
				PieceCount:     count,
				Bonus:          bonus,
			})
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.Category != b.Category {
			return a.Category > b.Category
		}
		if a.RequiredLevel != b.RequiredLevel {
			return a.RequiredLevel < b.RequiredLevel
		}
		return a.Tier < b.Tier
	})
	return entries
}

// ComputeEquipmentSetBonus 汇总已激活装备套装的属性加成
func ComputeEquipmentSetBonus(eq *Inventory) CombatStats {
	var total CombatStats
	for _, entry := range EvaluateEquipmentSets(eq) {
		total.PhysAtk += entry.Bonus.PhysAtk
		total.MagAtk += entry.Bonus.MagAtk
		total.PhysDef += entry.Bonus.PhysDef
		total.MagDef += entry.Bonus.MagDef
		total.MaxHP += entry.Bonus.MaxHP
		total.PhysCrit += entry.Bonus.CritBP
		total.MagCrit += entry.Bonus.CritBP
		total.CritDamage += entry.Bonus.CritDmgBP
	}
	return total
}

// FormatEquipmentSetStatusLines 格式化人物高级状态页的套装展示行
func FormatEquipmentSetStatusLines(entries []config.EquipSetEntry) []string {
	if len(entries) == 0 {
		return nil
	}
	lines := make([]string, 0, len(entries)*3)
	for _, entry := range entries {
		titlePrefix := "*9通用套装"
		if entry.Category == config.EquipSetSect {
			titlePrefix = "*9门派套装"
		}
		if entry.Quality == config.QualityExquisite {
			lines = append(lines, fmt.Sprintf("%s(%d·精品)", titlePrefix, entry.Tier))
		} else {
			lines = append(lines, fmt.Sprintf("%s(%d)", titlePrefix, entry.Tier))
		}
		if entry.Bonus.PhysAtk > 0 {
			lines = append(lines, fmt.Sprintf("*3      攻击+%d", entry.Bonus.PhysAtk))
		}
		if entry.Bonus.MagAtk > 0 {
			lines = append(lines, fmt.Sprintf("*3      法攻+%d", entry.Bonus.MagAtk))
		}
		if entry.Bonus.PhysDef > 0 {
			lines = append(lines, fmt.Sprintf("*3      防御+%d", entry.Bonus.PhysDef))
		}
		if entry.Bonus.MagDef > 0 {
			lines = append(lines, fmt.Sprintf("*3      法防+%d", entry.Bonus.MagDef))
		}
		if entry.Bonus.MaxHP > 0 {
			lines = append(lines, fmt.Sprintf("*3      生命+%d", entry.Bonus.MaxHP))
		}
		if entry.Bonus.CritBP > 0 {
			lines = append(lines, fmt.Sprintf("*3      暴击几率+%.1f%%", float64(entry.Bonus.CritBP)/100.0))
		}
		if entry.Bonus.CritDmgBP > 0 {
			lines = append(lines, fmt.Sprintf("*3      暴击加强+%.1f%%", float64(entry.Bonus.CritDmgBP)/100.0))
		}
	}
	return lines
}

// FormatActiveSetActivationNotice 格式化登录或穿戴激活时的套装浮动提示；未激活任何套装时返回空串
func FormatActiveSetActivationNotice(p *Player) string {
	if p == nil {
		return ""
	}
	equipSets := EvaluateEquipmentSets(p.Equipment)
	var wuhunTier int16
	if p.Soul != nil {
		wuhunTier = WuhunSetTier(p.Soul.SlotStars)
	}
	if len(equipSets) == 0 && wuhunTier < WuhunSetStep {
		return ""
	}

	var lines []string
	if len(equipSets) > 0 {
		lines = append(lines, "*3受当前套装效果影响")
		bonus := ComputeEquipmentSetBonus(p.Equipment)
		if bonus.MaxHP > 0 {
			lines = append(lines, fmt.Sprintf("*3生命+%d", bonus.MaxHP))
		}
		if bonus.PhysAtk > 0 {
			lines = append(lines, fmt.Sprintf("*3攻击+%d", bonus.PhysAtk))
		}
		if bonus.MagAtk > 0 {
			lines = append(lines, fmt.Sprintf("*3法攻+%d", bonus.MagAtk))
		}
		if bonus.PhysDef > 0 {
			lines = append(lines, fmt.Sprintf("*3防御+%d", bonus.PhysDef))
		}
		if bonus.MagDef > 0 {
			lines = append(lines, fmt.Sprintf("*3法防+%d", bonus.MagDef))
		}
		if bonus.PhysCrit > 0 {
			lines = append(lines, fmt.Sprintf("*3暴击几率+%.1f%%", float64(bonus.PhysCrit)/100.0))
		}
		if bonus.CritDamage > 0 {
			lines = append(lines, fmt.Sprintf("*3暴击加强+%.1f%%", float64(bonus.CritDamage)/100.0))
		}
		if wuhunTier >= WuhunSetStep {
			pct := WuhunSetBonusPercent(wuhunTier)
			lines = append(lines, fmt.Sprintf("*3武魂套装(%d星) 五维+%.1f%%", wuhunTier, pct))
		}
	} else {
		pct := WuhunSetBonusPercent(wuhunTier)
		lines = append(lines, fmt.Sprintf("*3受武魂套装(%d星)效果影响", wuhunTier))
		lines = append(lines, fmt.Sprintf("*3生命+%.1f%%", pct))
		lines = append(lines, fmt.Sprintf("*3攻击+%.1f%%", pct))
		lines = append(lines, fmt.Sprintf("*3法攻+%.1f%%", pct))
		lines = append(lines, fmt.Sprintf("*3防御+%.1f%%", pct))
		lines = append(lines, fmt.Sprintf("*3法防+%.1f%%", pct))
	}

	return strings.Join(lines, "_")
}

type equipSetActivationKey struct {
	category config.EquipSetCategory
	reqLevel int16
	tier     int8
	quality  int8
}

// HasNewEquipSetActivated 判断穿戴装备前后是否激活了新的套装档位
func HasNewEquipSetActivated(before, after []config.EquipSetEntry) bool {
	if len(after) == 0 {
		return false
	}
	seen := make(map[equipSetActivationKey]struct{}, len(before))
	for _, entry := range before {
		seen[equipSetActivationKey{
			category: entry.Category,
			reqLevel: entry.RequiredLevel,
			tier:     entry.Tier,
			quality:  entry.Quality,
		}] = struct{}{}
	}
	for _, entry := range after {
		k := equipSetActivationKey{
			category: entry.Category,
			reqLevel: entry.RequiredLevel,
			tier:     entry.Tier,
			quality:  entry.Quality,
		}
		if _, ok := seen[k]; !ok {
			return true
		}
	}
	return false
}
