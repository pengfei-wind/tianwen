package app

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"tw_wind/config"
)

// AddBagConsumable 将消耗品、杂货或打造材料堆叠放入对应背包
func (p *Player) AddBagConsumable(prototypeID int32, name string, count int32, description string) error {
	if count <= 0 {
		return nil
	}
	if p == nil || p.Bag == nil {
		return fmt.Errorf("随身背包尚未就绪")
	}

	prototypeID = config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(prototypeID))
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
		if it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.IsBind || config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(it.TemplateID)) != prototypeID {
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

// resolveConsumableRestore 返回消耗品单次恢复的气血与法力
func resolveConsumableRestore(item *Item) (hpGain, mpGain int32) {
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

	targetTpl := config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(item.TemplateID))
	for s := int16(1); s <= capacity; s++ {
		existing := p.Bag.Slots[s]
		if existing == nil || existing.Type == ItemTypeEquip || existing.Slot != EquipSlotNone || existing.IsBind != item.IsBind {
			continue
		}
		if config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(existing.TemplateID)) != targetTpl {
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

const defaultSynthMaxStack int32 = 99

func normalizeStackTemplateID(templateID int32) int32 {
	return config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(templateID))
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

	normID := normalizeStackTemplateID(templateID)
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
			freeRoom += int64(defaultSynthMaxStack)
			continue
		}
		if it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.IsBind != bind {
			continue
		}
		if normalizeStackTemplateID(it.TemplateID) != normID {
			continue
		}
		maxStack := it.MaxStack
		if maxStack <= 0 {
			maxStack = defaultSynthMaxStack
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
			maxStack = defaultSynthMaxStack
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
		if stackCnt > defaultSynthMaxStack {
			stackCnt = defaultSynthMaxStack
		}
		item := &Item{
			InstanceID: NextItemInstanceID(),
			TemplateID: normID,
			Name:       resolvedName,
			Type:       itemType,
			Slot:       EquipSlotNone,
			Count:      stackCnt,
			MaxStack:   defaultSynthMaxStack,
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
	Remaining         int16
	GridSlot          int16
	RemovedIDs        []int64
	UpdatedItems      []ConsumableSlotSync
}

// PostBattleAutoRestoreResult 战斗结束后自动回血与回蓝储备的结算结果
type PostBattleAutoRestoreResult struct {
	HPRestored  int32
	MPRestored  int32
	HPRemaining int64
	MPRemaining int64
	HPExhausted bool
	MPExhausted bool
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

// ApplyPostBattleAutoRestore 战斗结束后按大红药包与大蓝药包储备自动补满气血与法力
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
	return res
}

// CountBagConsumableByTemplate 统计背包中指定模板的可直接使用消耗品数量
func (p *Player) CountBagConsumableByTemplate(templateID int32) int32 {
	if p == nil || p.Bag == nil {
		return 0
	}
	normProto := config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(templateID))
	p.Bag.mu.RLock()
	defer p.Bag.mu.RUnlock()

	var total int64
	for _, it := range p.Bag.Slots {
		if it == nil || it.Type != ItemTypeConsumable || it.Slot != EquipSlotNone || it.Count <= 0 {
			continue
		}
		if config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(it.TemplateID)) == normProto {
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
	usedCount := count
	if spec, ok := config.GetPotionSpec(targetItem.TemplateID); ok && spec != nil && (spec.GainCultivation > 0 || spec.GainAura > 0) && spec.RestoreHP <= 0 && spec.RestoreMP <= 0 {
		type bagSlotItem struct {
			slot int16
			item *Item
		}
		targetNormProto := config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(targetItem.TemplateID))
		matchedSlots := []bagSlotItem{{slot: targetSlot, item: targetItem}}
		var otherSlots []bagSlotItem
		totalAvailable := int64(targetItem.Count)
		for slot, it := range p.Bag.Slots {
			if slot == targetSlot || it == nil || it.Type != ItemTypeConsumable || it.Slot != EquipSlotNone || it.Count <= 0 {
				continue
			}
			if config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(it.TemplateID)) == targetNormProto {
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
	hpGain, mpGain := resolveConsumableRestore(targetItem)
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
