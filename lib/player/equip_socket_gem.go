package player

import (
	"fmt"
	"strings"

	"tw_wind/config"
)

func gemStatDisplayFromBonus(bonus CombatStats) (string, int32) {
	switch {
	case bonus.Speed != 0:
		return "速度", int32(bonus.Speed)
	case bonus.PhysAtk != 0:
		return "攻击", bonus.PhysAtk
	case bonus.MagAtk != 0:
		return "法攻", bonus.MagAtk
	case bonus.MaxHP != 0:
		return "生命", bonus.MaxHP
	case bonus.PhysDef != 0:
		return "物防", bonus.PhysDef
	case bonus.MagDef != 0:
		return "法防", bonus.MagDef
	case bonus.Hit != 0:
		return "命中", int32(bonus.Hit)
	case bonus.Dodge != 0:
		return "闪避", int32(bonus.Dodge)
	case bonus.MaxMP != 0:
		return "法力", bonus.MaxMP
	default:
		return "", 0
	}
}

// GemCombatStatsFromTemplate 将灵石模板数值映射为 CombatStats
func GemCombatStatsFromTemplate(tpl *config.GemTemplate) CombatStats {
	if tpl == nil {
		return CombatStats{}
	}
	switch tpl.StatKey {
	case "speed":
		return CombatStats{Speed: int16(tpl.Value)}
	case "phys_atk":
		return CombatStats{PhysAtk: tpl.Value}
	case "mag_atk":
		return CombatStats{MagAtk: tpl.Value}
	case "max_hp":
		return CombatStats{MaxHP: tpl.Value}
	case "phys_def":
		return CombatStats{PhysDef: tpl.Value}
	case "mag_def":
		return CombatStats{MagDef: tpl.Value}
	case "hit":
		return CombatStats{Hit: int16(tpl.Value)}
	case "dodge":
		return CombatStats{Dodge: int16(tpl.Value)}
	default:
		return CombatStats{}
	}
}

func gemBonusFromTemplate(tpl *config.GemTemplate) CombatStats {
	return GemCombatStatsFromTemplate(tpl)
}

// resolveInlaidGemTemplateID 从镶嵌记录推导规范化模板 ID
func resolveInlaidGemTemplateID(isWing bool, gem InlaidGem) int32 {
	if gem.GemID != 0 {
		return config.NormalizeGemTemplateID(gem.GemID)
	}
	name := strings.TrimSpace(gem.Name)
	if isWing {
		if name != "" {
			for _, spec := range config.AllCraftedFeatherSpecs() {
				if spec != nil && spec.Name == name {
					return spec.TemplateID
				}
			}
		}
		return 0
	}
	if name != "" {
		for _, tpl := range config.AllTieredGemTemplates() {
			if tpl != nil && tpl.Name == name {
				return tpl.TemplateID
			}
		}
		switch {
		case strings.Contains(name, "锆石") || strings.Contains(name, "速度石"):
			return config.GemSpeedLevel5ID
		case strings.Contains(name, "翡翠") || strings.Contains(name, "法攻石"):
			return config.GemMagAtkLevel5ID
		case strings.Contains(name, "钻石") || strings.Contains(name, "攻击石"):
			return config.GemPhysAtkLevel5ID
		case strings.Contains(name, "琥珀") || strings.Contains(name, "生命石"):
			return config.GemMaxHPLevel5ID
		case strings.Contains(name, "石英") || strings.Contains(name, "物防石"):
			return config.GemPhysDefLevel5ID
		case strings.Contains(name, "黄玉") || strings.Contains(name, "法防石"):
			return config.GemMagDefLevel5ID
		case strings.Contains(name, "珍珠") || strings.Contains(name, "命中石"):
			return config.GemHitLevel5ID
		}
	}
	switch {
	case gem.Bonus.Speed > 0:
		return config.GemSpeedLevel5ID
	case gem.Bonus.PhysAtk > 0:
		return config.GemPhysAtkLevel5ID
	case gem.Bonus.MagAtk > 0:
		return config.GemMagAtkLevel5ID
	case gem.Bonus.MaxHP > 0:
		return config.GemMaxHPLevel5ID
	case gem.Bonus.PhysDef > 0:
		return config.GemPhysDefLevel5ID
	case gem.Bonus.MagDef > 0:
		return config.GemMagDefLevel5ID
	case gem.Bonus.Hit > 0:
		return config.GemHitLevel5ID
	default:
		return 0
	}
}

// NormalizeItemLegacyGems 迁移旧版灵石与消耗品模板 ID 并修复异常槽位
func NormalizeItemLegacyGems(item *Item) {
	if item == nil {
		return
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		item.TemplateID = config.NormalizeItemTemplateID(item.TemplateID)
		if tpl, ok := config.GetGemTemplate(item.TemplateID); ok && tpl != nil {
			item.Name = tpl.Name
		}
		return
	}
	if len(item.InlaidGems) == 0 {
		return
	}
	isWing := item.IsWing()
	cleaned := make([]InlaidGem, 0, len(item.InlaidGems))
	for _, g := range item.InlaidGems {
		g.GemID = resolveInlaidGemTemplateID(isWing, g)
		if !isWing {
			if tpl, ok := config.GetGemTemplate(g.GemID); ok && tpl != nil {
				g.Name = tpl.Name
				if g.Level <= 0 {
					g.Level = tpl.Level
				}
				if g.Bonus == (CombatStats{}) {
					g.Bonus = gemBonusFromTemplate(tpl)
				}
			}
		}
		if g.GemID == 0 && strings.TrimSpace(g.Name) == "" && g.Bonus == (CombatStats{}) {
			continue
		}
		cleaned = append(cleaned, g)
	}
	if len(cleaned) == 0 {
		item.InlaidGems = nil
		return
	}

	maxSlot := item.SocketCount
	if int8(len(cleaned)) > maxSlot {
		maxSlot = int8(len(cleaned))
	}
	if maxSlot > config.MaxEquipmentSockets {
		maxSlot = config.MaxEquipmentSockets
	}

	used := make(map[int8]bool, len(cleaned))
	assigned := make([]bool, len(cleaned))
	for i := range cleaned {
		sIdx := cleaned[i].SlotIndex
		if sIdx >= 1 && sIdx <= maxSlot && !used[sIdx] {
			used[sIdx] = true
			assigned[i] = true
		}
	}
	for i := range cleaned {
		if assigned[i] {
			continue
		}
		for cand := int8(1); cand <= maxSlot; cand++ {
			if !used[cand] {
				cleaned[i].SlotIndex = cand
				used[cand] = true
				assigned[i] = true
				break
			}
		}
	}
	item.InlaidGems = cleaned
}

// FindEquipmentByInstanceID 在装备栏和背包中按实例 ID 查找装备
func (p *Player) FindEquipmentByInstanceID(instanceID int64) (*Item, bool, int16, bool) {
	if p == nil || instanceID == 0 {
		return nil, false, 0, false
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for slot, it := range p.Equipment.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) && (it.Type == ItemTypeEquip || it.Slot != EquipSlotNone) {
				p.Equipment.mu.RUnlock()
				return it, true, slot, true
			}
		}
		p.Equipment.mu.RUnlock()
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
				return it, true, int16(EquipSlotTalisman), true
			}
		}
	}
	if p.Bag != nil {
		p.Bag.mu.RLock()
		for slot, it := range p.Bag.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) && (it.Type == ItemTypeEquip || it.Slot != EquipSlotNone) {
				p.Bag.mu.RUnlock()
				return it, false, slot, true
			}
		}
		p.Bag.mu.RUnlock()
	}
	return nil, false, 0, false
}

// BuildSocketEntries 生成凹槽与镶嵌条目列表
func (item *Item) BuildSocketEntries() []config.SocketEntry {
	if item == nil {
		return nil
	}
	count := item.SocketCount
	if item.IsWing() && count < config.MaxEquipmentSockets {
		count = config.MaxEquipmentSockets
	}
	for _, gem := range item.InlaidGems {
		if gem.SlotIndex > count {
			count = gem.SlotIndex
		}
	}
	if int8(len(item.InlaidGems)) > count {
		count = int8(len(item.InlaidGems))
	}
	if count <= 0 {
		return nil
	}
	if count > config.MaxEquipmentSockets {
		count = config.MaxEquipmentSockets
	}

	entries := make([]config.SocketEntry, 0, len(item.InlaidGems))
	used := make(map[int8]bool, len(item.InlaidGems))
	isWing := item.IsWing()
	for _, gem := range item.InlaidGems {
		gemID := resolveInlaidGemTemplateID(isWing, gem)
		if gemID == 0 && strings.TrimSpace(gem.Name) == "" {
			continue
		}
		slotIdx := gem.SlotIndex
		if slotIdx <= 0 || slotIdx > count || used[slotIdx] {
			slotIdx = 0
			for cand := int8(1); cand <= count; cand++ {
				if !used[cand] {
					slotIdx = cand
					break
				}
			}
		}
		if slotIdx <= 0 {
			continue
		}
		used[slotIdx] = true

		gemName := gem.Name
		if config.IsCraftedFeatherTemplateID(gemID) {
			if spec, ok := config.GetCraftedFeatherSpec(gemID); ok && spec != nil && gemName == "" {
				gemName = spec.Name
			}
			entries = append(entries, config.SocketEntry{
				SlotIndex: slotIdx,
				GemID:     gemID,
				GemName:   gemName,
			})
			continue
		}

		statName, val := gemStatDisplayFromBonus(gem.Bonus)
		if tpl, ok := config.GetGemTemplate(gemID); ok && tpl != nil {
			if gemName == "" {
				gemName = tpl.Name
			}
			statName = tpl.StatName
			val = tpl.Value
		}
		entries = append(entries, config.SocketEntry{
			SlotIndex: slotIdx,
			GemID:     gemID,
			GemName:   gemName,
			StatName:  statName,
			Value:     val,
		})
	}
	return entries
}

// OpenBagItemSocket 为背包装备开启一个凹槽（上限 6 个）
func (p *Player) OpenBagItemSocket(instanceID int64) (*Item, int8, error) {
	if p == nil {
		return nil, 0, fmt.Errorf("角色未就绪")
	}
	if _, _, inEquip := p.FindEquippedItem(instanceID); inEquip {
		return nil, 0, fmt.Errorf("仅限随身背包中的装备可开启凹槽，请先卸下至背包")
	}
	item, _, ok := p.FindBagItem(instanceID)
	if !ok || item == nil {
		return nil, 0, fmt.Errorf("未在背包中找到该装备，请重新放入")
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return nil, 0, fmt.Errorf("该物品不是可开凹槽的装备")
	}

	item.SyncMetaFromTemplate()
	if item.IsFabao() {
		return nil, item.SocketCount, fmt.Errorf("法宝开孔请前往法宝大师处操作")
	}
	if item.IsWing() {
		return nil, item.SocketCount, fmt.Errorf("羽翼默认自带 %d 个羽毛凹槽，无需开孔", config.MaxEquipmentSockets)
	}
	if item.SocketCount >= config.MaxEquipmentSockets {
		return nil, item.SocketCount, fmt.Errorf("【%s】已开启全部 %d 个凹槽", item.Name, config.MaxEquipmentSockets)
	}

	item.SocketCount++
	item.CalculateScore()
	return item, item.SocketCount, nil
}

// CountDragonHornByTier 统计随身背包中指定凹槽等阶（1~6）龙角的总数量
func (p *Player) CountDragonHornByTier(tier int8) int32 {
	if p == nil {
		return 0
	}
	spec, ok := config.GetDragonHornSpecByTier(tier)
	if !ok || spec == nil {
		return 0
	}
	return p.CountBagConsumableByTemplate(spec.TemplateID)
}

// ConsumeDragonHornByTier 从随身背包消耗 1 个指定凹槽等阶（1~6）的龙角，优先消耗非绑定叠堆
func (p *Player) ConsumeDragonHornByTier(tier int8) (item *Item, remaining int32, gridSlot int16, ok bool) {
	if p == nil || p.Bag == nil {
		return nil, 0, -1, false
	}
	spec, found := config.GetDragonHornSpecByTier(tier)
	if !found || spec == nil {
		return nil, 0, -1, false
	}

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	var (
		pickSlot int16 = -1
		pickItem *Item
	)
	for slot, it := range p.Bag.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.Count <= 0 {
			continue
		}
		if config.NormalizeDragonHornID(it.TemplateID) != spec.TemplateID {
			continue
		}
		if pickItem == nil {
			pickSlot = slot
			pickItem = it
			continue
		}
		// 优先消耗非绑定叠堆，同绑定状态下取更靠前格位
		if pickItem.IsBind && !it.IsBind {
			pickSlot = slot
			pickItem = it
		} else if pickItem.IsBind == it.IsBind && slot < pickSlot {
			pickSlot = slot
			pickItem = it
		}
	}
	if pickItem == nil {
		return nil, 0, -1, false
	}

	pickItem.Count--
	remaining = pickItem.Count
	gridSlot = pickSlot - 1
	if gridSlot < 0 {
		gridSlot = 0
	}
	if remaining <= 0 {
		delete(p.Bag.Slots, pickSlot)
	}
	return pickItem, remaining, gridSlot, true
}

// InlayBagGem 将背包灵石镶嵌至背包装备首个空槽
func (p *Player) InlayBagGem(equipInstanceID int64, gemInstanceID int64) (equip *Item, slotIndex int8, gemTpl *config.GemTemplate, gemRemoved bool, removedGemID int64, err error) {
	if p == nil || p.Bag == nil {
		return nil, 0, nil, false, 0, fmt.Errorf("角色背包系统未就绪")
	}
	if _, _, inEquip := p.FindEquippedItem(equipInstanceID); inEquip {
		return nil, 0, nil, false, 0, fmt.Errorf("仅限随身背包中的装备可镶嵌灵石，请先卸下至背包")
	}
	equip, _, ok := p.FindBagItem(equipInstanceID)
	if !ok || equip == nil {
		return nil, 0, nil, false, 0, fmt.Errorf("未在背包中找到该装备，请重新放入")
	}
	if equip.Type != ItemTypeEquip && equip.Slot == EquipSlotNone {
		return nil, 0, nil, false, 0, fmt.Errorf("该物品不是可镶嵌的装备")
	}
	slotIndex, gemTpl, gemRemoved, removedGemID, err = p.inlayGemOnItem(equip, gemInstanceID, 0)
	return equip, slotIndex, gemTpl, gemRemoved, removedGemID, err
}

// InlayGemToSlot 将背包灵石镶嵌至装备指定槽位（targetSlot<=0 时自动选空槽）
func (p *Player) InlayGemToSlot(equipInstanceID int64, gemInstanceID int64, targetSlot int8) (equip *Item, isEquipped bool, slotIndex int8, gemTpl *config.GemTemplate, gemRemoved bool, removedGemID int64, err error) {
	if p == nil || p.Bag == nil {
		return nil, false, 0, nil, false, 0, fmt.Errorf("角色背包系统未就绪")
	}
	var found bool
	equip, isEquipped, _, found = p.FindEquipmentByInstanceID(equipInstanceID)
	if !found || equip == nil {
		return nil, false, 0, nil, false, 0, fmt.Errorf("未找到可镶嵌的装备")
	}
	slotIndex, gemTpl, gemRemoved, removedGemID, err = p.inlayGemOnItem(equip, gemInstanceID, targetSlot)
	return equip, isEquipped, slotIndex, gemTpl, gemRemoved, removedGemID, err
}

func (p *Player) inlayGemOnItem(equip *Item, gemInstanceID int64, targetSlot int8) (slotIndex int8, gemTpl *config.GemTemplate, gemRemoved bool, removedGemID int64, err error) {
	equip.SyncMetaFromTemplate()
	NormalizeItemLegacyGems(equip)
	if equip.IsWing() {
		return 0, nil, false, 0, fmt.Errorf("羽翼凹槽仅支持镶嵌成品羽毛，无法镶嵌普通灵石")
	}
	if equip.SocketCount <= 0 {
		return 0, nil, false, 0, fmt.Errorf("【%s】尚未开启凹槽，请先开启凹槽", equip.Name)
	}

	maxSlot := equip.SocketCount
	if maxSlot > config.MaxEquipmentSockets {
		maxSlot = config.MaxEquipmentSockets
	}

	occupied := make(map[int8]bool, len(equip.InlaidGems))
	for _, g := range equip.InlaidGems {
		sIdx := g.SlotIndex
		if sIdx <= 0 || sIdx > maxSlot || occupied[sIdx] {
			for cand := int8(1); cand <= maxSlot; cand++ {
				if !occupied[cand] {
					sIdx = cand
					break
				}
			}
		}
		if sIdx > 0 {
			occupied[sIdx] = true
		}
	}

	chosenSlot := int8(0)
	if targetSlot > 0 {
		if targetSlot > maxSlot {
			return 0, nil, false, 0, fmt.Errorf("【%s】尚未开启第 %d 个凹槽", equip.Name, targetSlot)
		}
		if occupied[targetSlot] {
			return 0, nil, false, 0, fmt.Errorf("该凹槽已镶嵌灵石，请先摘取后再镶嵌")
		}
		chosenSlot = targetSlot
	} else {
		for sIdx := int8(1); sIdx <= maxSlot; sIdx++ {
			if !occupied[sIdx] {
				chosenSlot = sIdx
				break
			}
		}
		if chosenSlot <= 0 {
			return 0, nil, false, 0, fmt.Errorf("【%s】已开启的 %d 个凹槽已全部镶嵌满", equip.Name, equip.SocketCount)
		}
	}

	p.Bag.mu.Lock()
	var gemSlot int16
	var gemItem *Item
	for slot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == gemInstanceID || int32(it.InstanceID) == int32(gemInstanceID)) {
			gemSlot = slot
			gemItem = it
			break
		}
	}
	if gemItem == nil || gemItem.Type == ItemTypeEquip || gemItem.Slot != EquipSlotNone || gemItem.Count < 1 {
		p.Bag.mu.Unlock()
		return 0, nil, false, 0, fmt.Errorf("请先选择可镶嵌的灵石")
	}
	tpl, ok := config.GetGemTemplate(gemItem.TemplateID)
	if !ok || tpl == nil {
		p.Bag.mu.Unlock()
		return 0, nil, false, 0, fmt.Errorf("请先选择可镶嵌的灵石")
	}

	gemItem.TemplateID = tpl.TemplateID
	gemItem.Count--
	if gemItem.Count <= 0 {
		delete(p.Bag.Slots, gemSlot)
		gemRemoved = true
		removedGemID = gemItem.InstanceID
	}
	p.Bag.mu.Unlock()

	equip.InlaidGems = append(equip.InlaidGems, InlaidGem{
		SlotIndex: chosenSlot,
		GemID:     tpl.TemplateID,
		Name:      tpl.Name,
		Level:     tpl.Level,
		Bonus:     gemBonusFromTemplate(tpl),
	})
	equip.CalculateScore()
	p.RecalculateStats()
	return chosenSlot, tpl, gemRemoved, removedGemID, nil
}

// ExtractGemFromSlot 从装备指定槽位摘取灵石放回背包
func (p *Player) ExtractGemFromSlot(equipInstanceID int64, slotIndex int8) (equip *Item, isEquipped bool, gemTpl *config.GemTemplate, err error) {
	if p == nil || p.Bag == nil {
		return nil, false, nil, fmt.Errorf("角色背包系统未就绪")
	}
	var found bool
	equip, isEquipped, _, found = p.FindEquipmentByInstanceID(equipInstanceID)
	if !found || equip == nil {
		return nil, false, nil, fmt.Errorf("未找到目标装备")
	}

	equip.SyncMetaFromTemplate()
	NormalizeItemLegacyGems(equip)
	if equip.SocketCount <= 0 || slotIndex <= 0 || slotIndex > equip.SocketCount {
		return nil, isEquipped, nil, fmt.Errorf("凹槽编号无效，无法摘取灵石")
	}

	used := make(map[int8]bool, len(equip.InlaidGems))
	targetIdx := -1
	for i := range equip.InlaidGems {
		resolvedSlot := equip.InlaidGems[i].SlotIndex
		if resolvedSlot <= 0 || resolvedSlot > equip.SocketCount || used[resolvedSlot] {
			resolvedSlot = 0
			for cand := int8(1); cand <= equip.SocketCount; cand++ {
				if !used[cand] {
					resolvedSlot = cand
					break
				}
			}
		}
		if resolvedSlot > 0 {
			used[resolvedSlot] = true
			if resolvedSlot == slotIndex {
				targetIdx = i
				break
			}
		}
	}
	if targetIdx < 0 {
		return nil, isEquipped, nil, fmt.Errorf("该凹槽尚未镶嵌灵石")
	}

	removed := equip.InlaidGems[targetIdx]
	tpl, ok := config.GetGemTemplate(removed.GemID)
	if !ok || tpl == nil {
		statName, val := gemStatDisplayFromBonus(removed.Bonus)
		tpl = &config.GemTemplate{
			TemplateID:  config.NormalizeGemTemplateID(removed.GemID),
			Name:        removed.Name,
			Level:       removed.Level,
			StatName:    statName,
			Value:       val,
			Description: fmt.Sprintf("%s（%s +%d）", removed.Name, statName, val),
		}
		if tpl.Name == "" {
			tpl.Name = "灵石"
		}
	}

	if addErr := p.AddBagConsumable(tpl.TemplateID, tpl.Name, 1, tpl.Description); addErr != nil {
		return nil, isEquipped, nil, fmt.Errorf("随身背包已满，无法取回灵石")
	}

	equip.InlaidGems = append(equip.InlaidGems[:targetIdx], equip.InlaidGems[targetIdx+1:]...)
	equip.CalculateScore()
	p.RecalculateStats()
	return equip, isEquipped, tpl, nil
}
