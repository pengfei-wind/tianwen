package player

import (
	"encoding/json"
	"tw_wind/config"
	"tw_wind/lib/storage"
)

// ToRecord 导出角色数据为存储记录
func (p *Player) ToRecord() (*storage.CharacterRecord, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.Bag != nil {
		p.Bag.mu.RLock()
		defer p.Bag.mu.RUnlock()
	}
	if p.MaterialBag != nil {
		p.MaterialBag.mu.RLock()
		defer p.MaterialBag.mu.RUnlock()
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		defer p.Equipment.mu.RUnlock()
	}
	if p.Storage != nil {
		p.Storage.mu.RLock()
		defer p.Storage.mu.RUnlock()
	}
	if p.EssenceSlot != nil {
		p.EssenceSlot.mu.RLock()
		defer p.EssenceSlot.mu.RUnlock()
	}

	data, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}

	rec := &storage.CharacterRecord{
		CharID:           p.CharID,
		AccountID:        p.AccountID,
		SlotIndex:        p.SlotIndex,
		Name:             p.Name,
		SectID:           p.SectID,
		SectCode:         p.SectCode,
		RaceCode:         p.RaceCode,
		Gender:           p.Gender,
		Level:            p.Level,
		SpriteID:         p.SpriteID,
		MapID:            p.MapID,
		X:                p.X,
		Y:                p.Y,
		HP:               p.HP,
		MP:               p.MP,
		SP:               p.SP,
		SilverCoins:      p.Wealth.SilverCoins,
		ReserveCoins:     p.Wealth.ReserveCoins,
		ImmortalCrystals: p.Wealth.ImmortalCrystals,
		Reincarnation:    p.Reincarnation,
		Status:           p.AccountStatus,
		Revision:         p.Revision,
		Data:             data,
		CreatedAt:        p.CreateTime,
		UpdatedAt:        p.LastSaveTime,
	}
	return rec, nil
}

// NewPlayerFromRecord 从存储记录恢复角色并初始化运行时容器
func NewPlayerFromRecord(rec *storage.CharacterRecord) (*Player, error) {
	p := &Player{}
	if len(rec.Data) > 0 {
		if err := json.Unmarshal(rec.Data, p); err != nil {
			return nil, err
		}
	}

	p.CharID = rec.CharID
	p.AccountID = rec.AccountID
	p.SlotIndex = rec.SlotIndex
	p.Name = rec.Name
	p.SectID = rec.SectID
	p.SectCode = rec.SectCode
	p.RaceCode = rec.RaceCode
	p.Gender = rec.Gender
	p.Level = rec.Level
	p.SpriteID = rec.SpriteID
	if p.AvatarID < 11 || p.AvatarID > 24 {
		p.AvatarID = int32(ResolvePlayerAvatarID(p.SpriteID, p.RaceCode, p.Gender))
	}
	p.MapID = rec.MapID
	p.X = rec.X
	p.Y = rec.Y
	p.HP = rec.HP
	p.MP = rec.MP
	p.SP = rec.SP
	p.Wealth.SilverCoins = rec.SilverCoins
	p.Wealth.ReserveCoins = rec.ReserveCoins
	p.Wealth.ImmortalCrystals = rec.ImmortalCrystals
	if p.Wealth.SilverCoins < 0 {
		p.Wealth.SilverCoins = 0
	}
	if p.Wealth.ReserveCoins < 0 {
		p.Wealth.ReserveCoins = 0
	}
	if p.Wealth.StorageSilver < 0 {
		p.Wealth.StorageSilver = 0
	}
	if p.Wealth.ImmortalCrystals < 0 {
		p.Wealth.ImmortalCrystals = 0
	}
	if p.Wealth.TongBao < 0 {
		p.Wealth.TongBao = 0
	}
	if p.Wealth.Cultivation < 0 {
		p.Wealth.Cultivation = 0
	}
	if p.Wealth.Aura < 0 {
		p.Wealth.Aura = 0
	}
	if p.AutoHeal.AutoHPPool < 0 {
		p.AutoHeal.AutoHPPool = 0
	}
	if p.AutoHeal.AutoMPPool < 0 {
		p.AutoHeal.AutoMPPool = 0
	}
	if p.AutoHeal.AutoHPUsed < 0 {
		p.AutoHeal.AutoHPUsed = 0
	}
	if p.AutoHeal.AutoMPUsed < 0 {
		p.AutoHeal.AutoMPUsed = 0
	}
	if p.PotentialPoints < 0 {
		p.PotentialPoints = 0
	}
	if p.Build.ActiveSpec != 0 && p.Build.ActiveSpec != 1 {
		p.Build.ActiveSpec = 0
	}
	if !p.Build.SpecUnlocked && p.Build.ActiveSpec != 0 {
		p.Build.ActiveSpec = 0
	}
	if p.Build.SpecUnlocked && p.Build.BuildTwo.TotalPoints() <= 0 {
		p.Build.BuildTwo.UnassignedPoints = p.ExpectedSpecTotalPoints()
	}
	p.Revision = rec.Revision
	p.Team = TeamInfo{}

	if p.BagExpandCount < 0 {
		p.BagExpandCount = 0
	} else if p.BagExpandCount > MaxBagExpandCount {
		p.BagExpandCount = MaxBagExpandCount
	}
	if p.MaterialExpandCount < 0 {
		p.MaterialExpandCount = 0
	} else if p.MaterialExpandCount > MaxMaterialExpandCount {
		p.MaterialExpandCount = MaxMaterialExpandCount
	}
	expectedCap := (DefaultBagRows + int16(p.BagExpandCount)) * BagSlotsPerRow
	expectedMatCap := (DefaultMaterialRows + int16(p.MaterialExpandCount)) * BagSlotsPerRow

	if p.Bag == nil {
		p.Bag = NewInventory("随身背包", expectedCap)
	} else {
		if p.Bag.Slots == nil {
			p.Bag.Slots = make(map[int16]*Item)
		}
		maxSlot := int16(0)
		for slot := range p.Bag.Slots {
			if slot > maxSlot {
				maxSlot = slot
			}
		}
		if p.Bag.Capacity < expectedCap || (p.BagExpandCount == 0 && p.Bag.Capacity == 40 && maxSlot <= expectedCap) {
			p.Bag.Capacity = expectedCap
		}
	}
	if p.MaterialBag == nil {
		p.MaterialBag = NewInventory("材料背包", expectedMatCap)
	} else {
		if p.MaterialBag.Name == "" {
			p.MaterialBag.Name = "材料背包"
		}
		if p.MaterialBag.Slots == nil {
			p.MaterialBag.Slots = make(map[int16]*Item)
		}
		if p.MaterialBag.Capacity < expectedMatCap {
			p.MaterialBag.Capacity = expectedMatCap
		}
	}
	if p.Equipment == nil {
		p.Equipment = NewInventory("已穿装备", 16)
	} else if p.Equipment.Slots == nil {
		p.Equipment.Slots = make(map[int16]*Item)
	}
	p.EnsureStorage()
	if p.EssenceSlot == nil {
		p.EssenceSlot = NewInventory("魔精镶嵌槽", 8)
	} else if p.EssenceSlot.Slots == nil {
		p.EssenceSlot.Slots = make(map[int16]*Item)
	}
	if p.UnlockedTitles == nil {
		p.UnlockedTitles = make(map[int32]int64)
	}
	if p.Skills.Skills == nil {
		p.Skills.Skills = make(map[int32]*LearnedSkill)
	}
	if p.LifeSkills == nil {
		p.LifeSkills = make(map[int32]int16)
	}
	if p.Quests == nil {
		p.Quests = make(map[string]*PlayerQuest)
	}
	if p.Components == nil {
		p.Components = make(map[string]any)
	}
	if p.ExtData == nil {
		p.ExtData = make(map[string]any)
	}
	if p.Social.Friends == nil {
		p.Social.Friends = make([]int32, 0)
	}
	if p.Social.Blacklist == nil {
		p.Social.Blacklist = make([]int32, 0)
	}
	if p.Social.FriendIntimacy == nil {
		p.Social.FriendIntimacy = make(map[int32]int32)
	}

	p.RegisterModifier(p.Equipment)
	p.RegisterModifier(p.EssenceSlot)

	// 同步装备模板、修正灵石编号并卸下不满足当前等级或门派要求的装备
	if p.Equipment != nil && p.Bag != nil {
		var invalidSlots []int16
		p.Equipment.mu.RLock()
		for slot, it := range p.Equipment.Slots {
			if it == nil {
				continue
			}
			it.SyncMetaFromTemplate()
			NormalizeItemLegacyGems(it)
			if !it.CanAppraise() {
				it.IsIdentified = false
				it.Qualifications = nil
			}
			if err := p.ValidateEquipRequirements(it); err != nil {
				invalidSlots = append(invalidSlots, slot)
			}
		}
		p.Equipment.mu.RUnlock()

		for _, slot := range invalidSlots {
			p.Equipment.mu.Lock()
			it := p.Equipment.Slots[slot]
			delete(p.Equipment.Slots, slot)
			p.Equipment.mu.Unlock()
			if it != nil {
				_, _ = p.AddBagItem(it)
			}
		}
	}
	if p.Bag != nil {
		p.Bag.mu.RLock()
		for _, it := range p.Bag.Slots {
			if it == nil {
				continue
			}
			if it.Type == ItemTypeEquip {
				it.SyncMetaFromTemplate()
				if !it.CanAppraise() {
					it.IsIdentified = false
					it.Qualifications = nil
				}
			}
			NormalizeItemLegacyGems(it)
		}
		p.Bag.mu.RUnlock()
	}
	if p.Storage != nil {
		p.Storage.mu.RLock()
		for _, it := range p.Storage.Slots {
			if it == nil {
				continue
			}
			if it.Type == ItemTypeEquip {
				it.SyncMetaFromTemplate()
			}
			NormalizeItemLegacyGems(it)
		}
		p.Storage.mu.RUnlock()
	}
	if p.MaterialBag != nil {
		p.MaterialBag.mu.RLock()
		for _, it := range p.MaterialBag.Slots {
			if it == nil {
				continue
			}
			NormalizeItemLegacyGems(it)
			if matTpl, ok := config.GetMaterialTemplate(it.TemplateID); ok && matTpl != nil {
				if it.Name == "" {
					it.Name = matTpl.Name
				}
				if it.MaxStack <= 0 {
					it.MaxStack = DefaultSynthMaxStack
				}
			}
		}
		p.MaterialBag.mu.RUnlock()
	}

	if len(p.ShopBuyback) > 0 {
		valid := p.ShopBuyback[:0]
		for _, entry := range p.ShopBuyback {
			if entry == nil || entry.Item == nil {
				continue
			}
			if entry.Item.Type == ItemTypeEquip {
				entry.Item.SyncMetaFromTemplate()
			}
			NormalizeItemLegacyGems(entry.Item)
			valid = append(valid, entry)
		}
		if len(valid) > MaxShopBuybackItems {
			valid = valid[len(valid)-MaxShopBuybackItems:]
		}
		p.ShopBuyback = valid
	}

	p.EnsureFabao()
	if p.PruneUnsupportedFabaos() > 0 {
		p.needsPersistenceFlush = true
	}
	if p.Equipment != nil {
		var migrated []*Item
		p.Equipment.mu.Lock()
		for slot, it := range p.Equipment.Slots {
			if it != nil && it.IsFabao() {
				migrated = append(migrated, it)
				delete(p.Equipment.Slots, slot)
			}
		}
		p.Equipment.mu.Unlock()
		for _, it := range migrated {
			placed := false
			for i := 0; i < FabaoEquipSlotCount; i++ {
				if p.Fabao.Slots[i] == nil {
					p.Fabao.Slots[i] = it
					placed = true
					break
				}
			}
			if !placed {
				_, _ = p.AddBagItem(it)
			}
			p.needsPersistenceFlush = true
		}
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			if it == nil {
				continue
			}
			it.SyncMetaFromTemplate()
			NormalizeItemLegacyGems(it)
		}
		if p.EnforceFabaoSameKindLimit() > 0 {
			p.needsPersistenceFlush = true
		}
	}

	p.ClearAllEquipmentEnhancements()
	p.RecalculateStats()

	return p, nil
}
