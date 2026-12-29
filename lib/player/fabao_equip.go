package player

import (
	"fmt"

	"tw_wind/config"
	"tw_wind/lib/fabao"
)

const (
	// FabaoEquipSlotCount 人物可同时佩戴的法宝栏位数量
	FabaoEquipSlotCount = fabao.EquipSlotCount
)

// FabaoSystem 人物三栏法宝装备与地图环绕展示状态
type FabaoSystem struct {
	Slots       [FabaoEquipSlotCount]*Item `json:"slots"`
	DisplaySlot int8                       `json:"display_slot"`
}

// EnsureFabao 确保角色法宝系统已初始化并对齐展示槽范围
func (p *Player) EnsureFabao() *FabaoSystem {
	if p == nil {
		return nil
	}
	if p.Fabao == nil {
		p.Fabao = &FabaoSystem{
			DisplaySlot: -1,
		}
	}
	if p.Fabao.DisplaySlot < -1 || int(p.Fabao.DisplaySlot) >= FabaoEquipSlotCount {
		p.Fabao.DisplaySlot = -1
	}
	return p.Fabao
}

// IsFabao 判断物品是否为法宝（Type 67 新法宝或旧版法宝槽位 15）
func (item *Item) IsFabao() bool {
	if item == nil || item.IsCostume() {
		return false
	}
	return item.Slot == EquipSlotTalisman || fabao.IsTemplateID(item.TemplateID)
}

// SyncFabaoFromTemplate 供跨包调用法宝模板元数据对齐
func (item *Item) SyncFabaoFromTemplate() bool {
	if item == nil {
		return false
	}
	tpl, ok := fabao.GetTemplate(item.TemplateID)
	if !ok || tpl == nil {
		return false
	}
	item.Type = ItemTypeEquip
	item.Slot = EquipSlotTalisman
	if tpl.Name != "" && item.Name == "" {
		item.Name = tpl.Name
	}
	if item.Quality <= 0 {
		item.Quality = tpl.Quality
	}
	if item.RequiredLevel <= 0 {
		item.RequiredLevel = tpl.RequiredLevel
	}
	item.RequiredSect = 0
	if item.MaxDurability <= 0 {
		item.MaxDurability = 200
	}
	if item.Durability <= 0 || item.Durability > item.MaxDurability {
		item.Durability = item.MaxDurability
	}
	if _, okSkill := fabao.GetSkillSpec(item.FabaoSkillID); !okSkill {
		item.FabaoSkillID = tpl.DefaultSkillID
	}
	if len(item.FabaoEffects) == 0 && len(tpl.DefaultEffects) > 0 {
		copied := make([]fabao.EffectEntry, len(tpl.DefaultEffects))
		copy(copied, tpl.DefaultEffects)
		item.FabaoEffects = copied
	}
	if len(item.FabaoRandomEffects) == 0 {
		item.FabaoRandomEffects = fabao.RollRandomEffects()
	}
	base := fabao.ComputeBaseStats(tpl, item.RequiredLevel, item.Quality)
	item.Stats = CombatStats{
		MaxHP:          base.MaxHP,
		MaxHPPercent:   base.MaxHPPercent,
		Speed:          base.Speed,
		PhysPenetrate:  base.PhysPenetrate,
		MagPenetrate:   base.MagPenetrate,
		DefenseEnhance: base.DefenseEnhance,
		MagDefEnhance:  base.MagDefEnhance,
		PhysCrit:       base.PhysCrit,
		MagCrit:        base.MagCrit,
	}
	item.IsIdentified = false
	item.Qualifications = nil
	return true
}

// FabaoProtoID 返回用于客户端图标与地图环绕协议的 Type 67 编号
func (item *Item) FabaoProtoID() int32 {
	if item == nil {
		return 0
	}
	if tpl, ok := fabao.GetTemplate(item.TemplateID); ok && tpl != nil {
		q := item.Quality
		if q <= 0 {
			q = tpl.Quality
		}
		return fabao.ClientProtoID(tpl.KindIndex, q, tpl.IconFrame)
	}
	return item.TemplateID
}

// FabaoFloatingSpriteID 返回法宝对应的地图环绕动画资源号
func (item *Item) FabaoFloatingSpriteID() int32 {
	if item == nil {
		return 0
	}
	return fabao.FloatingSpriteID(item.TemplateID)
}

// FormatFabaoItemDetail 生成法宝原生详情文本（OpCode 1032）
func FormatFabaoItemDetail(item *Item) (int32, string, bool) {
	if item == nil {
		return 0, "", false
	}
	tpl, ok := fabao.GetTemplate(item.TemplateID)
	if !ok || tpl == nil {
		return 0, "", false
	}
	q := item.Quality
	if q <= 0 {
		q = tpl.Quality
	}
	reqLvl := item.RequiredLevel
	if reqLvl <= 0 {
		reqLvl = tpl.RequiredLevel
	}
	skillID := item.FabaoSkillID
	if skillID <= 0 {
		skillID = tpl.DefaultSkillID
	}
	effects := item.FabaoEffects
	if len(effects) == 0 && len(tpl.DefaultEffects) > 0 {
		effects = tpl.DefaultEffects
	}
	protoID := fabao.ClientProtoID(tpl.KindIndex, q, tpl.IconFrame)
	desc := fabao.FormatDetailDescription(tpl, reqLvl, q, item.SocketCount, item.BuildSocketEntries(), item.FabaoAppendLevel, skillID, effects, item.FabaoRandomEffects...)
	return protoID, desc, true
}

// FindFabaoItemByInstanceID 在三栏已佩戴法宝与随身背包中查找指定法宝实例
func (p *Player) FindFabaoItemByInstanceID(instanceID int64) (item *Item, equippedSlot int, bagSlot int16, found bool) {
	if p == nil || instanceID == 0 {
		return nil, -1, 0, false
	}
	fb := p.EnsureFabao()
	for idx, it := range fb.Slots {
		if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
			return it, idx, 0, true
		}
	}
	if p.Bag != nil {
		p.Bag.mu.RLock()
		for slot, it := range p.Bag.Slots {
			if it != nil && it.IsFabao() && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
				p.Bag.mu.RUnlock()
				return it, -1, slot, true
			}
		}
		p.Bag.mu.RUnlock()
	}
	return nil, -1, 0, false
}

func countOtherEquippedFabaoKind(fb *FabaoSystem, excludeSlot int, kind int8) int {
	if fb == nil || kind <= 0 {
		return 0
	}
	count := 0
	for i := 0; i < FabaoEquipSlotCount; i++ {
		if i == excludeSlot {
			continue
		}
		it := fb.Slots[i]
		if it != nil && fabao.TemplateKindIndex(it.TemplateID) == kind {
			count++
		}
	}
	return count
}

// EquipFabaoToSlot 将随身背包中的法宝佩戴至指定栏位（0..2），原栏位已有法宝则互换回原背包格
func (p *Player) EquipFabaoToSlot(instanceID int64, slotIdx int) (equipped *Item, swapped *Item, bagGrid int16, err error) {
	if p == nil || p.Bag == nil {
		return nil, nil, 0, fmt.Errorf("角色背包尚未就绪")
	}
	if slotIdx < 0 || slotIdx >= FabaoEquipSlotCount {
		return nil, nil, 0, fmt.Errorf("无效的法宝栏位")
	}

	p.Bag.mu.Lock()
	var foundSlot int16
	var candidate *Item
	for s, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
			foundSlot = s
			candidate = it
			break
		}
	}
	if candidate == nil {
		p.Bag.mu.Unlock()
		return nil, nil, 0, fmt.Errorf("未在背包中找到该法宝")
	}
	if !candidate.IsFabao() {
		p.Bag.mu.Unlock()
		return nil, nil, 0, fmt.Errorf("【%s】不是可佩戴的法宝", candidate.Name)
	}
	candidate.SyncMetaFromTemplate()
	reqLevel := candidate.EffectiveRequiredLevel()
	if int16(p.Level) < reqLevel {
		p.Bag.mu.Unlock()
		return nil, nil, 0, fmt.Errorf("佩戴【%s】需要达到 %d 级", candidate.Name, reqLevel)
	}

	fb := p.EnsureFabao()
	candKind := fabao.TemplateKindIndex(candidate.TemplateID)
	if candKind > 0 && countOtherEquippedFabaoKind(fb, slotIdx, candKind) >= fabao.MaxSameKindEquipped {
		p.Bag.mu.Unlock()
		return nil, nil, 0, fmt.Errorf("同种类法宝最多只能同时佩戴%d件", fabao.MaxSameKindEquipped)
	}
	swapped = fb.Slots[slotIdx]
	fb.Slots[slotIdx] = candidate
	if swapped != nil {
		p.Bag.Slots[foundSlot] = swapped
	} else {
		delete(p.Bag.Slots, foundSlot)
	}
	p.Bag.mu.Unlock()

	p.RecalculateStats()
	return candidate, swapped, foundSlot, nil
}

// UnequipFabaoSlot 将指定栏位（0..2）的法宝卸下至随身背包
func (p *Player) UnequipFabaoSlot(slotIdx int) (unequipped *Item, bagGrid int16, hidDisplay bool, err error) {
	if p == nil || p.Bag == nil {
		return nil, 0, false, fmt.Errorf("角色背包尚未就绪")
	}
	if slotIdx < 0 || slotIdx >= FabaoEquipSlotCount {
		return nil, 0, false, fmt.Errorf("无效的法宝栏位")
	}

	fb := p.EnsureFabao()
	target := fb.Slots[slotIdx]
	if target == nil {
		return nil, 0, false, fmt.Errorf("该法宝栏位为空")
	}

	p.Bag.mu.Lock()
	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}
	freeSlot := int16(0)
	for i := int16(1); i <= capacity; i++ {
		if _, exists := p.Bag.Slots[i]; !exists {
			freeSlot = i
			break
		}
	}
	if freeSlot == 0 {
		p.Bag.mu.Unlock()
		return nil, 0, false, fmt.Errorf("随身背包已满，无法卸下法宝")
	}
	p.Bag.Slots[freeSlot] = target
	fb.Slots[slotIdx] = nil
	if int(fb.DisplaySlot) == slotIdx {
		fb.DisplaySlot = -1
		hidDisplay = true
	}
	p.Bag.mu.Unlock()

	p.RecalculateStats()
	return target, freeSlot, hidDisplay, nil
}

// SetFabaoDisplaySlot 设置地图环绕展示的法宝栏位（-1 表示隐藏）
func (p *Player) SetFabaoDisplaySlot(slotIdx int) (*Item, bool, error) {
	if p == nil {
		return nil, false, fmt.Errorf("角色未就绪")
	}
	fb := p.EnsureFabao()
	if slotIdx < 0 {
		fb.DisplaySlot = -1
		return nil, false, nil
	}
	if slotIdx >= FabaoEquipSlotCount {
		return nil, false, fmt.Errorf("无效的法宝栏位")
	}
	item := fb.Slots[slotIdx]
	if item == nil {
		return nil, false, fmt.Errorf("该法宝栏位尚未佩戴法宝")
	}
	fb.DisplaySlot = int8(slotIdx)
	return item, true, nil
}

// DisplayedFabao 返回当前处于环绕展示状态的法宝及其栏位索引
func (p *Player) DisplayedFabao() (*Item, int8) {
	if p == nil || p.Fabao == nil {
		return nil, -1
	}
	slot := p.Fabao.DisplaySlot
	if slot < 0 || int(slot) >= FabaoEquipSlotCount {
		return nil, -1
	}
	it := p.Fabao.Slots[slot]
	if it == nil {
		return nil, -1
	}
	return it, slot
}

// CollectEquippedFabaoSkills 收集当前三栏佩戴法宝（兼容旧槽位 15）对应的祭宝特技，同名特技按件分配独立编号
func (p *Player) CollectEquippedFabaoSkills() []fabao.SkillSpec {
	if p == nil {
		return nil
	}
	seenItem := make(map[int64]bool, FabaoEquipSlotCount+1)
	occByBase := make(map[int32]int)
	var out []fabao.SkillSpec
	addItem := func(it *Item) {
		if it == nil || !it.IsFabao() {
			return
		}
		if it.InstanceID > 0 {
			if seenItem[it.InstanceID] {
				return
			}
			seenItem[it.InstanceID] = true
		}
		skillID := it.FabaoSkillID
		if skillID <= 0 {
			if tpl, ok := fabao.GetTemplate(it.TemplateID); ok && tpl != nil {
				skillID = tpl.DefaultSkillID
			}
		}
		baseID, _, ok := fabao.BaseSkillID(skillID)
		if !ok {
			return
		}
		occ := occByBase[baseID]
		if occ >= config.FabaoMaxEquipSlots {
			return
		}
		slotSkillID := fabao.SkillIDForOccurrence(baseID, occ)
		if spec, ok := fabao.GetSkillSpec(slotSkillID); ok {
			occByBase[baseID] = occ + 1
			out = append(out, spec)
		}
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			addItem(it)
		}
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		addItem(p.Equipment.Slots[int16(EquipSlotTalisman)])
		p.Equipment.mu.RUnlock()
	}
	return out
}

// HasEquippedFabaoSkill 判断玩家当前是否已佩戴提供指定祭宝特技编号的法宝
func (p *Player) HasEquippedFabaoSkill(skillID int32) bool {
	if p == nil || skillID <= 0 {
		return false
	}
	for _, spec := range p.CollectEquippedFabaoSkills() {
		if spec.SkillID == skillID {
			return true
		}
	}
	return false
}

// CountEquippedFabaoSkillUses 统计角色已佩戴法宝中提供指定祭宝特技（按基础编号归类）的数量
func (p *Player) CountEquippedFabaoSkillUses(skillID int32) int32 {
	if p == nil || skillID <= 0 {
		return 0
	}
	targetBase, _, ok := fabao.BaseSkillID(skillID)
	if !ok {
		return 0
	}
	seen := make(map[int64]bool, FabaoEquipSlotCount+1)
	var count int32
	check := func(it *Item) {
		if it == nil || !it.IsFabao() {
			return
		}
		if it.InstanceID > 0 {
			if seen[it.InstanceID] {
				return
			}
			seen[it.InstanceID] = true
		}
		effSkillID := it.FabaoSkillID
		if effSkillID <= 0 {
			if tpl, ok := fabao.GetTemplate(it.TemplateID); ok && tpl != nil {
				effSkillID = tpl.DefaultSkillID
			}
		}
		if effBase, _, ok := fabao.BaseSkillID(effSkillID); ok && effBase == targetBase {
			count++
		}
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			check(it)
		}
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		check(p.Equipment.Slots[int16(EquipSlotTalisman)])
		p.Equipment.mu.RUnlock()
	}
	return count
}

// ComputeFabaoItemCombatStats 计算单件法宝提供的基础、镶嵌宝石与追加战斗属性
func ComputeFabaoItemCombatStats(item *Item) CombatStats {
	if item == nil {
		return CombatStats{}
	}
	var total CombatStats
	total.Add(item.Stats)
	for _, gem := range item.InlaidGems {
		total.Add(gem.Bonus)
	}
	if item.FabaoAppendLevel > 0 {
		if tpl, ok := fabao.GetTemplate(item.TemplateID); ok && tpl != nil {
			ap := fabao.ComputeAppendStats(tpl, item.FabaoAppendLevel)
			total.MaxHPPercent += ap.MaxHPPercent
			total.PhysDamageBonus += ap.PhysDamageBonus
			total.MagDamageBonus += ap.MagDamageBonus
			total.DamageBonus += ap.DamageBonus
			total.PhysPenetrate += ap.PhysPenetrate
			total.MagPenetrate += ap.MagPenetrate
			total.PhysDamageReduce += ap.PhysDamageReduce
			total.MagDamageReduce += ap.MagDamageReduce
			total.DefenseEnhance += ap.DefenseEnhance
			total.MagDefEnhance += ap.MagDefEnhance
			total.PhysCrit += ap.PhysCrit
			total.MagCrit += ap.MagCrit
		}
	}
	return total
}

// ComputeFabaoBonusStats 汇总角色三栏已佩戴法宝的总属性加成（按实例去重，避免与装备栏 15 重复）
func ComputeFabaoBonusStats(p *Player) CombatStats {
	if p == nil || p.Fabao == nil {
		return CombatStats{}
	}
	seen := make(map[int64]bool, FabaoEquipSlotCount)
	if p.Equipment != nil {
		if eq := p.Equipment.Slots[int16(EquipSlotTalisman)]; eq != nil && eq.IsFabao() && eq.InstanceID > 0 {
			seen[eq.InstanceID] = true
		}
	}
	var total CombatStats
	for _, it := range p.Fabao.Slots {
		if it == nil {
			continue
		}
		if it.InstanceID > 0 && seen[it.InstanceID] {
			continue
		}
		if it.InstanceID > 0 {
			seen[it.InstanceID] = true
		}
		total.Add(ComputeFabaoItemCombatStats(it))
	}
	return total
}

// FabaoSectCombatModifiers 计算角色佩戴法宝对指定敌方门派的增伤与免伤万分比
func (p *Player) FabaoSectCombatModifiers(enemySect int8) (dmgBonusBP int16, dmgReduceBP int16) {
	if p == nil || enemySect <= 0 {
		return 0, 0
	}
	seen := make(map[int64]bool, FabaoEquipSlotCount+1)
	collect := func(it *Item) {
		if it == nil || !it.IsFabao() {
			return
		}
		if it.InstanceID > 0 && seen[it.InstanceID] {
			return
		}
		if it.InstanceID > 0 {
			seen[it.InstanceID] = true
		}
		for _, eff := range it.FabaoEffects {
			if eff.TargetSect != enemySect || eff.ValueBP <= 0 {
				continue
			}
			switch eff.Kind {
			case fabao.EffectKindSectDamageBonus:
				dmgBonusBP += eff.ValueBP
			case fabao.EffectKindSectDamageReduce:
				dmgReduceBP += eff.ValueBP
			}
		}
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			collect(it)
		}
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		collect(p.Equipment.Slots[int16(EquipSlotTalisman)])
		p.Equipment.mu.RUnlock()
	}
	return dmgBonusBP, dmgReduceBP
}

// ApplyFabaoSectModifiers 在双方已祭出法宝技能的前提下附加法宝洗炼门派增伤与免伤特效
func ApplyFabaoSectModifiers(attacker *config.BattleStats, atkPlayer *Player, atkFabaoActive bool, defender *config.BattleStats, defPlayer *Player, defFabaoActive bool) {
	if attacker == nil || defender == nil || atkPlayer == nil || defPlayer == nil {
		return
	}
	if atkFabaoActive {
		if dmgBonusBP, _ := atkPlayer.FabaoSectCombatModifiers(defPlayer.SectCode); dmgBonusBP > 0 {
			defender.IncomingDamageBonus += float64(dmgBonusBP) / 10000.0
		}
	}
	if defFabaoActive {
		if _, dmgReduceBP := defPlayer.FabaoSectCombatModifiers(atkPlayer.SectCode); dmgReduceBP > 0 {
			defender.DefenseBonus += float64(dmgReduceBP) / 10000.0
		}
	}
}

// FabaoPetCombatModifiers 计算角色佩戴法宝对宠物的增伤与受宠物伤害降低万分比
func (p *Player) FabaoPetCombatModifiers() (dmgBonusBP int16, dmgReduceBP int16) {
	if p == nil {
		return 0, 0
	}
	seen := make(map[int64]bool, FabaoEquipSlotCount+1)
	collect := func(it *Item) {
		if it == nil || !it.IsFabao() {
			return
		}
		if it.InstanceID > 0 && seen[it.InstanceID] {
			return
		}
		if it.InstanceID > 0 {
			seen[it.InstanceID] = true
		}
		for _, eff := range it.FabaoEffects {
			if eff.ValueBP <= 0 {
				continue
			}
			switch eff.Kind {
			case fabao.EffectKindPetDamageBonus:
				dmgBonusBP += eff.ValueBP
			case fabao.EffectKindPetDamageReduce:
				dmgReduceBP += eff.ValueBP
			}
		}
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			collect(it)
		}
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		collect(p.Equipment.Slots[int16(EquipSlotTalisman)])
		p.Equipment.mu.RUnlock()
	}
	return dmgBonusBP, dmgReduceBP
}

// ApplyFabaoAttackPetModifiers 在攻方已祭出法宝技能的前提下附加对宠物增伤特效
func ApplyFabaoAttackPetModifiers(defender *config.BattleStats, atkPlayer *Player, atkFabaoActive bool) {
	if defender == nil || atkPlayer == nil || !atkFabaoActive {
		return
	}
	if dmgBonusBP, _ := atkPlayer.FabaoPetCombatModifiers(); dmgBonusBP > 0 {
		defender.IncomingDamageBonus += float64(dmgBonusBP) / 10000.0
	}
}

// ApplyFabaoDefendPetModifiers 在守方已祭出法宝技能的前提下附加受宠物免伤特效
func ApplyFabaoDefendPetModifiers(defender *config.BattleStats, defPlayer *Player, defFabaoActive bool) {
	if defender == nil || defPlayer == nil || !defFabaoActive {
		return
	}
	if _, dmgReduceBP := defPlayer.FabaoPetCombatModifiers(); dmgReduceBP > 0 {
		defender.DefenseBonus += float64(dmgReduceBP) / 10000.0
	}
}

// FabaoRandomAttackModifierBP 汇总已佩戴法宝对指定类型与站位目标的随机特效增伤万分比
func (p *Player) FabaoRandomAttackModifierBP(isMagical, targetIsPlayer, targetIsBackRow bool) int16 {
	if p == nil {
		return 0
	}
	seen := make(map[int64]bool, FabaoEquipSlotCount+1)
	var bonusBP int16
	collect := func(it *Item) {
		if it == nil || !it.IsFabao() {
			return
		}
		if it.InstanceID > 0 && seen[it.InstanceID] {
			return
		}
		if it.InstanceID > 0 {
			seen[it.InstanceID] = true
		}
		for _, eff := range it.FabaoRandomEffects {
			if eff.ValueBP <= 0 {
				continue
			}
			switch eff.Kind {
			case fabao.RandomEffectPhysVsPlayerBonus:
				if !isMagical && targetIsPlayer {
					bonusBP += eff.ValueBP
				}
			case fabao.RandomEffectMagVsPlayerBonus:
				if isMagical && targetIsPlayer {
					bonusBP += eff.ValueBP
				}
			case fabao.RandomEffectPhysVsFrontBonus:
				if !isMagical && !targetIsBackRow {
					bonusBP += eff.ValueBP
				}
			case fabao.RandomEffectMagVsFrontBonus:
				if isMagical && !targetIsBackRow {
					bonusBP += eff.ValueBP
				}
			case fabao.RandomEffectPhysVsBackBonus:
				if !isMagical && targetIsBackRow {
					bonusBP += eff.ValueBP
				}
			case fabao.RandomEffectMagVsBackBonus:
				if isMagical && targetIsBackRow {
					bonusBP += eff.ValueBP
				}
			}
		}
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			collect(it)
		}
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		collect(p.Equipment.Slots[int16(EquipSlotTalisman)])
		p.Equipment.mu.RUnlock()
	}
	return bonusBP
}

// FabaoRandomDefendModifierBP 汇总已佩戴法宝承受指定来源与站位攻击时的随机特效免伤万分比
func (p *Player) FabaoRandomDefendModifierBP(isMagical, attackerIsPlayer, attackerIsBackRow bool) int16 {
	if p == nil {
		return 0
	}
	seen := make(map[int64]bool, FabaoEquipSlotCount+1)
	var reduceBP int16
	collect := func(it *Item) {
		if it == nil || !it.IsFabao() {
			return
		}
		if it.InstanceID > 0 && seen[it.InstanceID] {
			return
		}
		if it.InstanceID > 0 {
			seen[it.InstanceID] = true
		}
		for _, eff := range it.FabaoRandomEffects {
			if eff.ValueBP <= 0 {
				continue
			}
			switch eff.Kind {
			case fabao.RandomEffectPhysVsPlayerReduce:
				if !isMagical && attackerIsPlayer {
					reduceBP += eff.ValueBP
				}
			case fabao.RandomEffectMagVsPlayerReduce:
				if isMagical && attackerIsPlayer {
					reduceBP += eff.ValueBP
				}
			case fabao.RandomEffectVsFrontReduce:
				if !attackerIsBackRow {
					reduceBP += eff.ValueBP
				}
			case fabao.RandomEffectVsBackReduce:
				if attackerIsBackRow {
					reduceBP += eff.ValueBP
				}
			}
		}
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			collect(it)
		}
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		collect(p.Equipment.Slots[int16(EquipSlotTalisman)])
		p.Equipment.mu.RUnlock()
	}
	return reduceBP
}

// ApplyFabaoRandomAttackModifiers 附加攻方法宝随机特效增伤（对人物/前排/后排）
func ApplyFabaoRandomAttackModifiers(defender *config.BattleStats, atkPlayer *Player, isMagical, targetIsPlayer, targetIsBackRow bool) {
	if defender == nil || atkPlayer == nil {
		return
	}
	if bonusBP := atkPlayer.FabaoRandomAttackModifierBP(isMagical, targetIsPlayer, targetIsBackRow); bonusBP > 0 {
		defender.IncomingDamageBonus += float64(bonusBP) / 10000.0
	}
}

// ApplyFabaoRandomDefendModifiers 附加守方法宝随机特效免伤（受人物/前排/后排攻击）
func ApplyFabaoRandomDefendModifiers(defender *config.BattleStats, defPlayer *Player, isMagical, attackerIsPlayer, attackerIsBackRow bool) {
	if defender == nil || defPlayer == nil {
		return
	}
	if reduceBP := defPlayer.FabaoRandomDefendModifierBP(isMagical, attackerIsPlayer, attackerIsBackRow); reduceBP > 0 {
		defender.DefenseBonus += float64(reduceBP) / 10000.0
	}
}

// ListBagFabaoItems 按背包格位顺序收集随身背包内的所有法宝
func (p *Player) ListBagFabaoItems() []*Item {
	if p == nil || p.Bag == nil {
		return nil
	}
	p.Bag.mu.RLock()
	defer p.Bag.mu.RUnlock()
	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}
	var out []*Item
	for slot := int16(1); slot <= capacity; slot++ {
		if it := p.Bag.Slots[slot]; it != nil && it.IsFabao() {
			out = append(out, it)
		}
	}
	for slot, it := range p.Bag.Slots {
		if slot > capacity && it != nil && it.IsFabao() {
			out = append(out, it)
		}
	}
	return out
}

// DrillFabaoSocket 为指定法宝开启一个新凹槽（上限 6 孔）
func (p *Player) DrillFabaoSocket(instanceID int64) (*Item, int8, bool, error) {
	item, eqSlot, _, found := p.FindFabaoItemByInstanceID(instanceID)
	if !found || item == nil {
		return nil, 0, false, fmt.Errorf("未找到指定法宝")
	}
	item.SyncMetaFromTemplate()
	if item.SocketCount >= config.MaxEquipmentSockets {
		return item, item.SocketCount, eqSlot >= 0, fmt.Errorf("【%s】已开启全部 %d 个凹槽", item.Name, config.MaxEquipmentSockets)
	}
	item.SocketCount++
	item.CalculateScore()
	if eqSlot >= 0 {
		p.RecalculateStats()
	}
	return item, item.SocketCount, eqSlot >= 0, nil
}

// InlayFabaoGem 将随身背包中的灵石镶嵌到指定法宝的首个空凹槽
func (p *Player) InlayFabaoGem(fabaoID int64, gemID int64) (*Item, int8, *config.GemTemplate, bool, int64, bool, error) {
	item, eqSlot, _, found := p.FindFabaoItemByInstanceID(fabaoID)
	if !found || item == nil {
		return nil, 0, nil, false, 0, false, fmt.Errorf("未找到指定法宝")
	}
	slotIdx, gemTpl, removed, removedID, err := p.inlayGemOnItem(item, gemID, 0)
	if err != nil {
		return item, slotIdx, gemTpl, removed, removedID, eqSlot >= 0, err
	}
	if eqSlot >= 0 {
		p.RecalculateStats()
	}
	return item, slotIdx, gemTpl, removed, removedID, eqSlot >= 0, nil
}

// ExtractFabaoGem 摘除指定法宝最后一个已镶嵌的灵石并放回随身背包
func (p *Player) ExtractFabaoGem(fabaoID int64) (*Item, int8, *config.GemTemplate, bool, error) {
	if p == nil || p.Bag == nil {
		return nil, 0, nil, false, fmt.Errorf("角色背包系统未就绪")
	}
	item, eqSlot, _, found := p.FindFabaoItemByInstanceID(fabaoID)
	if !found || item == nil {
		return nil, 0, nil, false, fmt.Errorf("未找到指定法宝")
	}
	item.SyncMetaFromTemplate()
	NormalizeItemLegacyGems(item)
	if len(item.InlaidGems) == 0 {
		return item, 0, nil, eqSlot >= 0, fmt.Errorf("【%s】尚未镶嵌灵石", item.Name)
	}

	targetIdx := len(item.InlaidGems) - 1
	removed := item.InlaidGems[targetIdx]
	slotIdx := removed.SlotIndex
	if slotIdx <= 0 {
		slotIdx = int8(targetIdx + 1)
	}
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
		return item, slotIdx, tpl, eqSlot >= 0, fmt.Errorf("随身背包已满，无法取回灵石")
	}

	item.InlaidGems = append(item.InlaidGems[:targetIdx], item.InlaidGems[targetIdx+1:]...)
	item.CalculateScore()
	if eqSlot >= 0 {
		p.RecalculateStats()
	}
	return item, slotIdx, tpl, eqSlot >= 0, nil
}
