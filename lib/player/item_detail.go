package player

import (
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/fabao"
	"tw_wind/lib/npc"
)

// EffectiveSectCode 返回角色生效门派编码
func (p *Player) EffectiveSectCode() int8 {
	if p == nil {
		return 0
	}
	if p.SectCode > 0 {
		return p.SectCode
	}
	if p.SectID >= 10 {
		return int8(p.SectID / 10)
	}
	return 0
}

func resolveItemRequiredSect(item *Item) int8 {
	if item == nil {
		return 0
	}
	if item.RequiredSect > 0 {
		return item.RequiredSect
	}
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		return config.ParseSectCode(tpl.RequiredSect)
	}
	return 0
}

func appendBindDetailLine(desc string, isBind bool) string {
	if !isBind || desc == "" {
		return desc
	}
	if strings.HasSuffix(desc, "_*2绑定") || desc == "*2绑定" {
		return desc
	}
	return desc + "_*2绑定"
}

// FormatItemDetailSnapshot 只读构建物品协议 ID 与详情文本
func FormatItemDetailSnapshot(item *Item, viewerSect int8) (int32, string) {
	if item == nil {
		return 0, ""
	}
	protoID, desc := formatItemDetailBody(item, viewerSect)
	return protoID, appendBindDetailLine(desc, item.IsBind)
}

func formatItemDetailBody(item *Item, viewerSect int8) (int32, string) {
	if gemTpl, ok := config.GetGemTemplate(item.TemplateID); ok && item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return config.NormalizeGemTemplateID(item.TemplateID), config.FormatGemDetailDescription(gemTpl, item.Count)
	}
	if matTpl, ok := config.GetMaterialTemplate(item.TemplateID); ok && matTpl != nil && item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return matTpl.TemplateID, config.FormatMaterialDetailDescription(matTpl, item.Count)
	}
	if featherTpl, ok := config.GetFeatherTemplate(item.TemplateID); ok && featherTpl != nil && item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return featherTpl.TemplateID, config.FormatFeatherDetailDescription(featherTpl, item.Count)
	}
	if featherSpec, ok := config.GetCraftedFeatherSpec(item.TemplateID); ok && featherSpec != nil && item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		tier := item.FeatherTier
		if tier <= 0 {
			tier = 5
		}
		qual := item.Quality
		if qual <= 0 {
			qual = config.QualityImmortal
		}
		return featherSpec.TemplateID, config.FormatCraftedFeatherDetailDescription(featherSpec, tier, qual, item.Qualifications, item.CreatorName)
	}
	if potionSpec, ok := config.GetPotionSpec(item.TemplateID); ok && potionSpec != nil && item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return config.NormalizeConsumableTemplateID(item.TemplateID), config.FormatPotionDetailDescription(potionSpec, item.Count)
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return item.TemplateID, FormatItemFallbackForViewer(item, viewerSect)
	}
	if tpl, ok := config.GetCostumeTemplate(item.TemplateID); ok && tpl != nil {
		bp := item.GetTotalBonusPoints()
		return tpl.TemplateID, config.FormatCostumeDetailDescriptionWithBonus(tpl, config.EquipmentBonusPoints{
			Strength:  bp.Strength,
			Defense:   bp.Defense,
			Vitality:  bp.Vitality,
			Intellect: bp.Intellect,
			Agility:   bp.Agility,
		})
	}
	if protoID, desc, ok := FormatFabaoItemDetail(item); ok {
		return protoID, desc
	}
	protoID := config.ClientPrototypeID(item.TemplateID, item.Quality)
	tpl, ok := config.GetEquipmentTemplate(item.TemplateID)
	if (!ok || tpl == nil) && item.Name != "" && item.Slot != EquipSlotNone {
		if matched, found := config.FindEquipmentTemplateByMeta(item.Name, int8(item.Slot), item.RequiredLevel); found && matched != nil {
			tpl = matched
			ok = true
			protoID = config.ClientPrototypeID(tpl.TemplateID, item.Quality)
		}
	}
	if ok && tpl != nil {
		bp := item.GetTotalBonusPoints()
		var effectNames []string
		if len(item.SpecialEffects) > 0 {
			effectNames = item.SpecialEffectNames()
			if effectNames == nil {
				effectNames = []string{}
			}
		} else if strings.TrimSpace(item.CreatorName) != "" || strings.TrimSpace(tpl.SpecialEffects) == "" {
			effectNames = []string{}
		}
		return protoID, tpl.FormatDetailDescriptionWithEffects(
			item.Quality,
			item.EnhanceLevel,
			item.Durability,
			item.IsIdentified,
			item.Qualifications,
			item.SocketCount,
			item.BuildSocketEntries(),
			viewerSect,
			item.WingLayer,
			config.EquipmentBonusPoints{
				Strength:  bp.Strength,
				Defense:   bp.Defense,
				Vitality:  bp.Vitality,
				Intellect: bp.Intellect,
				Agility:   bp.Agility,
			},
			item.CreatorName,
			item.AppendStatKey,
			item.AppendLevel,
			effectNames,
		)
	}
	return protoID, FormatItemFallbackForViewer(item, viewerSect)
}

// FormatItemDetailSnapshotByInstanceID 按实例 ID 与查看者门派格式化物品详情
func (p *Player) FormatItemDetailSnapshotByInstanceID(id int64, viewerSect int8) (int32, string, int8, bool) {
	if p == nil || id <= 0 {
		return 0, "", 0, false
	}

	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for _, it := range p.Equipment.Slots {
			if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
				protoID, desc := FormatItemDetailSnapshot(it, viewerSect)
				reqSect := resolveItemRequiredSect(it)
				p.Equipment.mu.RUnlock()
				return protoID, desc, reqSect, true
			}
		}
		p.Equipment.mu.RUnlock()
	}

	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
				protoID, desc := FormatItemDetailSnapshot(it, viewerSect)
				return protoID, desc, 0, true
			}
		}
	}

	if p.Bag != nil {
		p.Bag.mu.RLock()
		for _, it := range p.Bag.Slots {
			if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
				protoID, desc := FormatItemDetailSnapshot(it, viewerSect)
				reqSect := resolveItemRequiredSect(it)
				p.Bag.mu.RUnlock()
				return protoID, desc, reqSect, true
			}
		}
		p.Bag.mu.RUnlock()
	}

	if p.MaterialBag != nil {
		p.MaterialBag.mu.RLock()
		for _, it := range p.MaterialBag.Slots {
			if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
				protoID, desc := FormatItemDetailSnapshot(it, viewerSect)
				reqSect := resolveItemRequiredSect(it)
				p.MaterialBag.mu.RUnlock()
				return protoID, desc, reqSect, true
			}
		}
		p.MaterialBag.mu.RUnlock()
	}

	if p.Storage != nil {
		p.Storage.mu.RLock()
		for _, it := range p.Storage.Slots {
			if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
				protoID, desc := FormatItemDetailSnapshot(it, viewerSect)
				reqSect := resolveItemRequiredSect(it)
				p.Storage.mu.RUnlock()
				return protoID, desc, reqSect, true
			}
		}
		p.Storage.mu.RUnlock()
	}

	if entry, ok := p.FindShopBuyback(id); ok && entry != nil && entry.Item != nil {
		protoID, desc := FormatItemDetailSnapshot(entry.Item, viewerSect)
		reqSect := resolveItemRequiredSect(entry.Item)
		return protoID, desc, reqSect, true
	}

	if protoID, desc, ok := p.findInlaidFeatherDetailByInstanceID(id); ok {
		return protoID, desc, 0, true
	}

	return 0, "", 0, false
}

func formatInlaidFeatherDetail(gem InlaidGem) (int32, string, bool) {
	if !config.IsCraftedFeatherTemplateID(gem.GemID) {
		return 0, "", false
	}
	spec, ok := config.GetCraftedFeatherSpec(gem.GemID)
	if !ok || spec == nil {
		return 0, "", false
	}
	tier := gem.FeatherTier
	if tier <= 0 {
		tier = 5
	}
	qual := gem.Quality
	if qual < config.QualityGood {
		qual = config.QualityGood
	}
	return spec.TemplateID, config.FormatCraftedFeatherDetailDescription(spec, tier, qual, gem.Qualifications, gem.CreatorName), true
}

func (p *Player) findInlaidFeatherDetailByInstanceID(id int64) (int32, string, bool) {
	if p == nil || id <= 0 {
		return 0, "", false
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for _, it := range p.Equipment.Slots {
			if it == nil || !it.IsWing() {
				continue
			}
			for _, gem := range it.InlaidGems {
				if gem.InstanceID > 0 && (gem.InstanceID == id || int32(gem.InstanceID) == int32(id)) {
					if protoID, desc, ok := formatInlaidFeatherDetail(gem); ok {
						p.Equipment.mu.RUnlock()
						return protoID, desc, true
					}
				}
			}
		}
		p.Equipment.mu.RUnlock()
	}
	if p.Bag != nil {
		p.Bag.mu.RLock()
		for _, it := range p.Bag.Slots {
			if it == nil || !it.IsWing() {
				continue
			}
			for _, gem := range it.InlaidGems {
				if gem.InstanceID > 0 && (gem.InstanceID == id || int32(gem.InstanceID) == int32(id)) {
					if protoID, desc, ok := formatInlaidFeatherDetail(gem); ok {
						p.Bag.mu.RUnlock()
						return protoID, desc, true
					}
				}
			}
		}
		p.Bag.mu.RUnlock()
	}

	if p.Storage != nil {
		p.Storage.mu.RLock()
		for _, it := range p.Storage.Slots {
			if it == nil || !it.IsWing() {
				continue
			}
			for _, gem := range it.InlaidGems {
				if gem.InstanceID > 0 && (gem.InstanceID == id || int32(gem.InstanceID) == int32(id)) {
					if protoID, desc, ok := formatInlaidFeatherDetail(gem); ok {
						p.Storage.mu.RUnlock()
						return protoID, desc, true
					}
				}
			}
		}
		p.Storage.mu.RUnlock()
	}
	return 0, "", false
}

// FormatItemDetailByInstanceID 按实例 ID 查找并格式化物品详情
func (p *Player) FormatItemDetailByInstanceID(id int64) (int32, string, bool) {
	return p.FormatItemDetailByInstanceIDForViewer(id, p.EffectiveSectCode())
}

// FormatItemDetailByInstanceIDForViewer 按实例 ID 与查看者门派格式化物品详情
func (p *Player) FormatItemDetailByInstanceIDForViewer(id int64, viewerSect int8) (int32, string, bool) {
	protoID, desc, _, ok := p.FormatItemDetailSnapshotByInstanceID(id, viewerSect)
	return protoID, desc, ok
}

// FormatItemDetailByTemplateID 按模板 ID 查找并格式化物品详情
func (p *Player) FormatItemDetailByTemplateID(templateID int32) (int32, string, bool) {
	return p.FormatItemDetailByTemplateIDForViewer(templateID, p.EffectiveSectCode())
}

// FormatItemDetailByTemplateIDForViewer 按模板 ID 与查看者门派格式化物品详情
func (p *Player) FormatItemDetailByTemplateIDForViewer(templateID int32, viewerSect int8) (int32, string, bool) {
	if p == nil || templateID == 0 {
		return 0, "", false
	}
	normalizedTarget := config.NormalizeConsumableTemplateID(templateID)

	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for _, it := range p.Equipment.Slots {
			if it != nil && config.NormalizeConsumableTemplateID(it.TemplateID) == normalizedTarget {
				protoID, desc := FormatItemDetailSnapshot(it, viewerSect)
				p.Equipment.mu.RUnlock()
				return protoID, desc, true
			}
		}
		p.Equipment.mu.RUnlock()
	}

	if p.Bag != nil {
		p.Bag.mu.RLock()
		for _, it := range p.Bag.Slots {
			if it != nil && config.NormalizeConsumableTemplateID(it.TemplateID) == normalizedTarget {
				protoID, desc := FormatItemDetailSnapshot(it, viewerSect)
				p.Bag.mu.RUnlock()
				return protoID, desc, true
			}
		}
		p.Bag.mu.RUnlock()
	}

	if p.MaterialBag != nil {
		p.MaterialBag.mu.RLock()
		for _, it := range p.MaterialBag.Slots {
			if it != nil && config.NormalizeConsumableTemplateID(it.TemplateID) == normalizedTarget {
				protoID, desc := FormatItemDetailSnapshot(it, viewerSect)
				p.MaterialBag.mu.RUnlock()
				return protoID, desc, true
			}
		}
		p.MaterialBag.mu.RUnlock()
	}

	return 0, "", false
}

func buildItemFromEquippedInfo(info npc.EquippedItemInfo) *Item {
	instID := info.InstanceID
	if instID <= 0 {
		instID = NextItemInstanceID()
	}
	item := &Item{
		InstanceID:    instID,
		TemplateID:    info.TemplateID,
		Name:          info.Name,
		Type:          ItemTypeEquip,
		Slot:          EquipSlot(info.Slot),
		EnhanceLevel:  info.EnhanceLevel,
		IsIdentified:  false,
		Durability:    200,
		MaxDurability: 200,
		Stats: CombatStats{
			MaxHP:   info.Stats.MaxHP,
			MaxMP:   info.Stats.MaxMP,
			PhysAtk: info.Stats.PhysAtk,
			PhysDef: info.Stats.PhysDef,
			MagAtk:  info.Stats.MagAtk,
			MagDef:  info.Stats.MagDef,
			Speed:   info.Stats.Speed,
		},
	}

	if config.IsCostumeTemplateID(info.TemplateID) {
		item.SyncMetaFromTemplate()
		return item
	}
	if fabaoTpl, ok := fabao.GetTemplate(info.TemplateID); ok && fabaoTpl != nil {
		item.SyncMetaFromTemplate()
		return item
	}
	if tpl, ok := config.GetEquipmentTemplate(info.TemplateID); ok && tpl != nil {
		item.SyncMetaFromTemplate()
		if item.Quality <= 0 {
			item.Quality = config.ParseQualityTier(tpl.Quality)
		}
		if tpl.MaxDurability > 0 {
			item.MaxDurability = tpl.MaxDurability
			item.Durability = tpl.MaxDurability
		}
	} else {
		item.Quality = config.QualityCommon
	}
	return item
}

// EquipGear 穿戴购买或获赠的装备，旧装备放回背包
func (p *Player) EquipGear(info npc.EquippedItemInfo) error {
	item := buildItemFromEquippedInfo(info)
	if err := p.ValidateEquipRequirements(item); err != nil {
		return err
	}

	oldItem := p.EquipItem(item)
	if oldItem != nil {
		_, _ = p.AddBagItem(oldItem)
	}
	return nil
}

// AddBagGear 将购买或获赠的装备放入背包
func (p *Player) AddBagGear(info npc.EquippedItemInfo) error {
	item := buildItemFromEquippedInfo(info)
	item.CalculateScore()
	_, err := p.AddBagItem(item)
	return err
}

// GetFirstGear 获取穿戴的首件装备信息
func (p *Player) GetFirstGear() (*npc.EquippedItemInfo, bool) {
	it, ok := p.GetFirstEquippedItem()
	if !ok || it == nil {
		return nil, false
	}
	stats := it.GetTotalStats()
	return &npc.EquippedItemInfo{
		InstanceID:   it.InstanceID,
		TemplateID:   it.TemplateID,
		Name:         it.Name,
		Slot:         int8(it.Slot),
		EnhanceLevel: it.EnhanceLevel,
		Score:        it.Score,
		Stats: npc.CombatStats{
			MaxHP:   stats.MaxHP,
			MaxMP:   stats.MaxMP,
			PhysAtk: stats.PhysAtk,
			PhysDef: stats.PhysDef,
			MagAtk:  stats.MagAtk,
			MagDef:  stats.MagDef,
			Speed:   stats.Speed,
		},
	}, true
}

// EnhanceGear 强化功能已关闭
func (p *Player) EnhanceGear() (*npc.EquippedItemInfo, error) {
	return nil, fmt.Errorf("装备追加与强化功能已关闭")
}
