package admin

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"tw_wind/config"
	"tw_wind/lib/app"
)

func GetFeatherCatalogMeta() *FeatherMetaDTO {
	specs := config.AllCraftedFeatherSpecs()
	templates := make([]FeatherTemplateOptionDTO, 0, len(specs))
	for _, s := range specs {
		if s == nil {
			continue
		}
		templates = append(templates, FeatherTemplateOptionDTO{
			TemplateID: s.TemplateID,
			Name:       s.Name,
			BaseStats: CraftedFeatherStatsDTO{
				PhysAtk: s.PhysAtk,
				MagAtk:  s.MagAtk,
				PhysDef: s.PhysDef,
				MagDef:  s.MagDef,
				MaxHP:   s.MaxHP,
			},
		})
	}

	matTpls := config.AllFeatherTemplates()
	tiers := make([]FeatherTierOptionDTO, 0, len(matTpls))
	for _, m := range matTpls {
		if m == nil {
			continue
		}
		tiers = append(tiers, FeatherTierOptionDTO{
			Tier:     m.Tier,
			Name:     m.TierName,
			ScalePct: m.StatScalePct,
		})
	}

	qualities := []FeatherQualityOptionDTO{
		{Quality: config.QualityGood, Name: config.QualityTierName(config.QualityGood), Pct: config.CraftedFeatherQualityPct(config.QualityGood)},
		{Quality: config.QualityFine, Name: config.QualityTierName(config.QualityFine), Pct: config.CraftedFeatherQualityPct(config.QualityFine)},
		{Quality: config.QualityExquisite, Name: config.QualityTierName(config.QualityExquisite), Pct: config.CraftedFeatherQualityPct(config.QualityExquisite)},
		{Quality: config.QualityImmortal, Name: config.QualityTierName(config.QualityImmortal), Pct: config.CraftedFeatherQualityPct(config.QualityImmortal)},
	}

	qTiers := equipQualTierMetas()

	return &FeatherMetaDTO{
		MaxSlots:  config.MaxEquipmentSockets,
		Templates: templates,
		Tiers:     tiers,
		Qualities: qualities,
		QualTiers: qTiers,
	}
}

func collectFeatherQualStats(spec *config.CraftedFeatherSpec) []EquipStatOption {
	raw := config.CollectCraftedFeatherQualStats(spec)
	out := make([]EquipStatOption, 0, len(raw))
	for _, opt := range raw {
		out = append(out, EquipStatOption{Key: opt.Key, Name: opt.Name})
	}
	return out
}

func ApplyFeatherCustomSpec(item *app.Item, spec *FeatherCustomSpec) error {
	if item == nil {
		return errors.New("羽毛实例为空")
	}
	if spec == nil {
		return nil
	}
	targetID := item.TemplateID
	if spec.TemplateID != 0 {
		targetID = spec.TemplateID
	}
	tpl, ok := config.GetCraftedFeatherSpec(targetID)
	if !ok || tpl == nil {
		return fmt.Errorf("未找到成品羽毛模板 %d", targetID)
	}

	tier := item.FeatherTier
	if spec.FeatherTier != nil {
		tier = *spec.FeatherTier
	}
	if tier == 0 {
		tier = 5
	}
	if tier < 1 || tier > 5 {
		return errors.New("羽毛成色必须在 1 至 5（初级至神级）之间")
	}

	qual := item.Quality
	if spec.Quality != nil {
		qual = *spec.Quality
	}
	if qual == 0 {
		qual = config.QualityImmortal
	}
	if qual < config.QualityGood || qual > config.QualityImmortal {
		return fmt.Errorf("成品羽毛品质必须在 %d 至 %d（良品至仙品）之间", config.QualityGood, config.QualityImmortal)
	}

	quals := item.Qualifications
	fallbackTier := ""
	if len(quals) > 0 {
		fallbackTier = quals[0].TierName
	}
	if strings.TrimSpace(spec.QualTier) != "" || spec.QualPercent != nil || len(spec.Qualifications) > 0 || len(quals) == 0 || spec.TemplateID != 0 && spec.TemplateID != item.TemplateID {
		validated, err := buildValidatedQualifications(collectFeatherQualStats(tpl), spec.QualTier, spec.QualPercent, spec.Qualifications, fallbackTier)
		if err != nil {
			return err
		}
		quals = validated
	}

	if spec.Bind != nil {
		item.IsBind = *spec.Bind
	}
	if spec.CreatorName != nil {
		creator := strings.TrimSpace(*spec.CreatorName)
		if utf8.RuneCountInString(creator) > maxEquipCreatorRunes {
			return fmt.Errorf("打造者名称不能超过 %d 个字符", maxEquipCreatorRunes)
		}
		item.CreatorName = creator
	}

	finalStats := config.ComputeCraftedFeatherFinalStats(tpl, tier, qual, quals)
	item.TemplateID = tpl.TemplateID
	item.Name = tpl.Name
	item.Type = app.ItemTypeGeneral
	item.Slot = app.EquipSlotNone
	item.FeatherTier = tier
	item.Quality = qual
	item.IsIdentified = true
	item.Qualifications = quals
	item.Count = 1
	item.MaxStack = 1
	item.Stats = app.CombatStats{
		PhysAtk: finalStats.PhysAtk,
		MagAtk:  finalStats.MagAtk,
		PhysDef: finalStats.PhysDef,
		MagDef:  finalStats.MagDef,
		MaxHP:   finalStats.MaxHP,
	}
	return nil
}

func applyWingFeathersSpec(item *app.Item, slots []WingFeatherSlotSpec) error {
	existingBySlot := make(map[int8]app.InlaidGem, len(item.InlaidGems))
	for _, g := range item.InlaidGems {
		if g.SlotIndex >= 1 && g.SlotIndex <= config.MaxEquipmentSockets {
			existingBySlot[g.SlotIndex] = g
		}
	}

	seen := make(map[int8]struct{}, len(slots))
	nextGems := make([]app.InlaidGem, 0, len(slots))
	for _, entry := range slots {
		if entry.SlotIndex < 1 || entry.SlotIndex > config.MaxEquipmentSockets {
			return fmt.Errorf("羽翼羽毛槽位必须在 1 至 %d 之间", config.MaxEquipmentSockets)
		}
		if _, dup := seen[entry.SlotIndex]; dup {
			return fmt.Errorf("羽翼羽毛槽位 %d 重复", entry.SlotIndex)
		}
		seen[entry.SlotIndex] = struct{}{}

		if entry.TemplateID == 0 {
			continue
		}
		fSpec, ok := config.GetCraftedFeatherSpec(entry.TemplateID)
		if !ok || fSpec == nil {
			return fmt.Errorf("槽位 %d 的成品羽毛模板 %d 不存在", entry.SlotIndex, entry.TemplateID)
		}

		tier := entry.FeatherTier
		if tier == 0 {
			tier = 5
		}
		if tier < 1 || tier > 5 {
			return fmt.Errorf("槽位 %d 羽毛成色必须在 1 至 5 之间", entry.SlotIndex)
		}

		qual := entry.Quality
		if qual == 0 {
			qual = config.QualityImmortal
		}
		if qual < config.QualityGood || qual > config.QualityImmortal {
			return fmt.Errorf("槽位 %d 羽毛品质必须在 %d 至 %d（良品至仙品）之间", entry.SlotIndex, config.QualityGood, config.QualityImmortal)
		}

		quals, err := buildValidatedQualifications(collectFeatherQualStats(fSpec), entry.QualTier, entry.QualPercent, nil, config.QualTierPerfect)
		if err != nil {
			return fmt.Errorf("槽位 %d: %w", entry.SlotIndex, err)
		}

		creator := strings.TrimSpace(entry.CreatorName)
		if utf8.RuneCountInString(creator) > maxEquipCreatorRunes {
			return fmt.Errorf("槽位 %d 打造者名称不能超过 %d 个字符", entry.SlotIndex, maxEquipCreatorRunes)
		}

		finalStats := config.ComputeCraftedFeatherFinalStats(fSpec, tier, qual, quals)
		instID := app.NextItemInstanceID()
		if old, ok := existingBySlot[entry.SlotIndex]; ok && old.InstanceID > 0 && old.GemID == fSpec.TemplateID {
			instID = old.InstanceID
		}

		nextGems = append(nextGems, app.InlaidGem{
			InstanceID:     instID,
			SlotIndex:      entry.SlotIndex,
			GemID:          fSpec.TemplateID,
			Name:           fSpec.Name,
			Quality:        qual,
			FeatherTier:    tier,
			Qualifications: quals,
			CreatorName:    creator,
			Bonus: app.CombatStats{
				PhysAtk: finalStats.PhysAtk,
				MagAtk:  finalStats.MagAtk,
				PhysDef: finalStats.PhysDef,
				MagDef:  finalStats.MagDef,
				MaxHP:   finalStats.MaxHP,
			},
		})
	}

	sort.Slice(nextGems, func(i, j int) bool {
		return nextGems[i].SlotIndex < nextGems[j].SlotIndex
	})
	item.InlaidGems = nextGems
	item.SocketCount = config.MaxEquipmentSockets
	return nil
}

func exportWingInlaidFeathers(item *app.Item) []InlaidFeatherDTO {
	if item == nil || !item.IsWing() || len(item.InlaidGems) == 0 {
		return nil
	}
	out := make([]InlaidFeatherDTO, 0, len(item.InlaidGems))
	for _, g := range item.InlaidGems {
		if !config.IsCraftedFeatherTemplateID(g.GemID) {
			continue
		}
		fSpec, _ := config.GetCraftedFeatherSpec(g.GemID)
		tier := g.FeatherTier
		if tier <= 0 {
			tier = 5
		}
		qual := g.Quality
		if qual < config.QualityGood {
			qual = config.QualityGood
		}
		name := g.Name
		if name == "" && fSpec != nil {
			name = fSpec.Name
		}
		bonus := g.Bonus
		if bonus.PhysAtk <= 0 && bonus.MagAtk <= 0 && bonus.PhysDef <= 0 && bonus.MagDef <= 0 && bonus.MaxHP <= 0 && fSpec != nil {
			fs := config.ComputeCraftedFeatherFinalStats(fSpec, tier, qual, g.Qualifications)
			bonus = app.CombatStats{
				PhysAtk: fs.PhysAtk,
				MagAtk:  fs.MagAtk,
				PhysDef: fs.PhysDef,
				MagDef:  fs.MagDef,
				MaxHP:   fs.MaxHP,
			}
		}
		out = append(out, InlaidFeatherDTO{
			SlotIndex:      g.SlotIndex,
			InstanceID:     g.InstanceID,
			TemplateID:     g.GemID,
			Name:           name,
			FeatherTier:    tier,
			Quality:        qual,
			Qualifications: g.Qualifications,
			CreatorName:    g.CreatorName,
			Stats: CraftedFeatherStatsDTO{
				PhysAtk: bonus.PhysAtk,
				MagAtk:  bonus.MagAtk,
				PhysDef: bonus.PhysDef,
				MagDef:  bonus.MagDef,
				MaxHP:   bonus.MaxHP,
			},
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].SlotIndex < out[j].SlotIndex
	})
	return out
}

// GetGemCatalogMeta 返回一到九等全部可镶嵌灵石的模板与上限信息

func exportItemFeatherStats(item *app.Item) *CraftedFeatherStatsDTO {
	if item == nil || !config.IsCraftedFeatherTemplateID(item.TemplateID) {
		return nil
	}
	stats := item.Stats
	if stats.PhysAtk <= 0 && stats.MagAtk <= 0 && stats.PhysDef <= 0 && stats.MagDef <= 0 && stats.MaxHP <= 0 {
		if fSpec, ok := config.GetCraftedFeatherSpec(item.TemplateID); ok && fSpec != nil {
			tier := item.FeatherTier
			if tier <= 0 {
				tier = 5
			}
			qual := item.Quality
			if qual < config.QualityGood {
				qual = config.QualityGood
			}
			fs := config.ComputeCraftedFeatherFinalStats(fSpec, tier, qual, item.Qualifications)
			stats = app.CombatStats{
				PhysAtk: fs.PhysAtk,
				MagAtk:  fs.MagAtk,
				PhysDef: fs.PhysDef,
				MagDef:  fs.MagDef,
				MaxHP:   fs.MaxHP,
			}
		}
	}
	return &CraftedFeatherStatsDTO{
		PhysAtk: stats.PhysAtk,
		MagAtk:  stats.MagAtk,
		PhysDef: stats.PhysDef,
		MagDef:  stats.MagDef,
		MaxHP:   stats.MaxHP,
	}
}
