package player

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"time"

	"tw_wind/config"
)

// CountBronzeByTier 统计材料背包中指定等阶（1~6）青铜的总数量（含绑定与非绑定）
func (p *Player) CountBronzeByTier(tier int8) int32 {
	if p == nil {
		return 0
	}
	bronzeTpl, ok := config.GetBronzeTemplateByTier(tier)
	if !ok || bronzeTpl == nil {
		return 0
	}
	return p.CountSynthMaterials(bronzeTpl.TemplateID, true, false) +
		p.CountSynthMaterials(bronzeTpl.TemplateID, true, true)
}

// FindMaterialBagItem 按实例 ID 在材料背包中查找材料物品
func (p *Player) FindMaterialBagItem(instanceID int64) (*Item, int16, bool) {
	if p == nil || p.MaterialBag == nil || instanceID <= 0 {
		return nil, 0, false
	}
	p.MaterialBag.mu.RLock()
	defer p.MaterialBag.mu.RUnlock()
	for slot, it := range p.MaterialBag.Slots {
		if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
			return it, slot, true
		}
	}
	return nil, 0, false
}

// FindFirstBronzeStackByTier 返回材料背包中指定等阶青铜的首个堆叠实例
func (p *Player) FindFirstBronzeStackByTier(tier int8) (*Item, bool) {
	if p == nil || p.MaterialBag == nil {
		return nil, false
	}
	bronzeTpl, ok := config.GetBronzeTemplateByTier(tier)
	if !ok || bronzeTpl == nil {
		return nil, false
	}
	p.MaterialBag.mu.RLock()
	defer p.MaterialBag.mu.RUnlock()

	var bestSlot int16
	var bestItem *Item
	for slot, it := range p.MaterialBag.Slots {
		if it == nil || it.Count <= 0 || it.TemplateID != bronzeTpl.TemplateID {
			continue
		}
		if bestItem == nil || (!it.IsBind && bestItem.IsBind) || (it.IsBind == bestItem.IsBind && slot < bestSlot) {
			bestSlot = slot
			bestItem = it
		}
	}
	return bestItem, bestItem != nil
}

// ConsumeBronzeByTier 从材料背包扣减指定等阶青铜，优先消耗非绑定青铜再消耗绑定青铜
func (p *Player) ConsumeBronzeByTier(tier int8, count int32) (removedIDs []int64, updated []ConsumableSlotSync, usedBind bool, err error) {
	if p == nil {
		return nil, nil, false, fmt.Errorf("角色尚未就绪")
	}
	if count <= 0 {
		return nil, nil, false, fmt.Errorf("消耗数量必须大于 0")
	}
	bronzeTpl, ok := config.GetBronzeTemplateByTier(tier)
	if !ok || bronzeTpl == nil {
		return nil, nil, false, fmt.Errorf("无效的青铜等阶")
	}

	matBag := p.EnsureMaterialBag()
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
		if it == nil || it.Count <= 0 || it.TemplateID != bronzeTpl.TemplateID {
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
		return nil, nil, false, fmt.Errorf("锻造材料不足！需要 %d 个%s（当前仅有 %d 个）", count, bronzeTpl.Name, totalAvail)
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
				GridSlot: MaterialBagGridSlotOffset + entry.slot - 1,
			})
		} else {
			delete(matBag.Slots, entry.slot)
			removedIDs = append(removedIDs, it.InstanceID)
		}
	}

	return removedIDs, updated, usedBind, nil
}

// CraftEquipmentWithBronze 消耗指定等阶青铜锻造目标装备并放入随身背包
func (p *Player) CraftEquipmentWithBronze(templateID int32, bronzeTier int8) (crafted *Item, bagGridSlot int16, removedMatIDs []int64, updatedMats []ConsumableSlotSync, err error) {
	return p.CraftEquipmentWithBronzeRand(templateID, bronzeTier, nil)
}

// CraftEquipmentWithBronzeRand 使用指定随机源消耗青铜锻造目标装备，生成品质、资质、随机五维与制造者铭刻
func (p *Player) CraftEquipmentWithBronzeRand(templateID int32, bronzeTier int8, r *rand.Rand) (crafted *Item, bagGridSlot int16, removedMatIDs []int64, updatedMats []ConsumableSlotSync, err error) {
	if p == nil || p.Bag == nil {
		return nil, 0, nil, nil, fmt.Errorf("角色背包系统未就绪")
	}
	bronzeTpl, okBronze := config.GetBronzeTemplateByTier(bronzeTier)
	if !okBronze || bronzeTpl == nil {
		return nil, 0, nil, nil, fmt.Errorf("请放入有效的青铜材料")
	}

	tpl, okTpl := config.GetEquipmentTemplate(templateID)
	if !okTpl || tpl == nil || !config.IsCraftableEquipmentTemplate(tpl) {
		return nil, 0, nil, nil, fmt.Errorf("未找到可锻造的装备配方")
	}

	if canFit, _, _, _ := p.CheckBagCapacityForPurchase(tpl.TemplateID, true, 1); !canFit {
		return nil, 0, nil, nil, fmt.Errorf("随身背包已满，请先清理空位后再锻造装备")
	}

	needCount := config.BronzeCostForLevel(tpl.RequiredLevel)
	var usedBind bool
	removedMatIDs, updatedMats, usedBind, err = p.ConsumeBronzeByTier(bronzeTier, needCount)
	if err != nil {
		return nil, 0, nil, nil, err
	}

	quality := config.RollBronzeCraftQualityWithRand(bronzeTier, r)
	bonus := config.RollBronzeCraftBonusPointsWithRand(tpl.RequiredLevel, r)
	var specialEffects []int32
	guaranteedQual := ""
	if bronzeTier >= config.BronzeMaxTier {
		if tpl.CanAppraise() {
			guaranteedQual = config.QualTierPerfect
		}
	} else {
		var randFloat func() float64
		if r != nil {
			randFloat = r.Float64
		}
		specialEffects = config.RollEquipSpecialEffectsWithRand(tpl, randFloat)
	}

	dur := tpl.MaxDurability
	if dur <= 0 {
		dur = 160
	}
	crafted = &Item{
		InstanceID:         NextItemInstanceID(),
		TemplateID:         tpl.TemplateID,
		Name:               tpl.Name,
		Type:               ItemTypeEquip,
		Slot:               EquipSlot(tpl.Slot),
		RequiredLevel:      tpl.RequiredLevel,
		RequiredSect:       config.ParseSectCode(tpl.RequiredSect),
		Quality:            quality,
		Count:              1,
		MaxStack:           1,
		IsBind:             usedBind,
		Durability:         dur,
		MaxDurability:      dur,
		IsIdentified:       false,
		GuaranteedQualTier: guaranteedQual,
		BonusPoints: StatPoints{
			Strength:  bonus.Strength,
			Defense:   bonus.Defense,
			Vitality:  bonus.Vitality,
			Intellect: bonus.Intellect,
			Agility:   bonus.Agility,
		},
		SpecialEffects: specialEffects,
		CreatorName:    p.Name,
	}
	crafted.applyComputedBaseStats(tpl, quality)
	crafted.CalculateScore()

	bagSlot, addErr := p.AddBagItem(crafted)
	if addErr != nil {
		_, _ = p.AddMaterialStack(bronzeTpl.TemplateID, bronzeTpl.Name, needCount, usedBind)
		return nil, 0, nil, nil, addErr
	}
	return crafted, bagSlot - 1, removedMatIDs, updatedMats, nil
}

// AccrueOfflineMinutes 在角色登录时按距上次存档的间隔累计离线补偿时长（幂等防重算）
func (p *Player) AccrueOfflineMinutes(now time.Time) int32 {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.LastSaveTime <= 0 {
		return 0
	}
	nowUnix := now.Unix()
	lastSaveSec := p.LastSaveTime / 1000
	if lastSaveSec <= 0 || lastSaveSec <= p.VipPrivilege.LastOfflineCalcAt {
		return 0
	}
	elapsedMin64 := (now.UnixMilli() - p.LastSaveTime) / 60000
	if elapsedMin64 < int64(vipOfflineMinMinutes) {
		return 0
	}
	if elapsedMin64 > int64(vipOfflineMaxMinutes) {
		elapsedMin64 = int64(vipOfflineMaxMinutes)
	}
	prev := p.VipPrivilege.OfflinePendingMinutes
	next := prev + int32(elapsedMin64)
	if next > vipOfflineMaxMinutes {
		next = vipOfflineMaxMinutes
	}
	p.VipPrivilege.OfflinePendingMinutes = next
	p.VipPrivilege.LastOfflineCalcAt = nowUnix
	return next - prev
}

// SyncVipTrumpetDay 在跨日时重置角色免费 VIP 传音已用次数
func (p *Player) SyncVipTrumpetDay(today string) {
	if p.VipPrivilege.TrumpetDate != today {
		p.VipPrivilege.TrumpetDate = today
		p.VipPrivilege.TrumpetUsed = 0
	}
}
