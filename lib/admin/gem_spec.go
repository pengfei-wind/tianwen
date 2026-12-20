package admin

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/app"
)

func GetGemCatalogMeta() *GemMetaDTO {
	all := config.AllTieredGemTemplates()
	templates := make([]GemTemplateOptionDTO, 0, len(all))
	for _, tpl := range all {
		if tpl == nil {
			continue
		}
		templates = append(templates, GemTemplateOptionDTO{
			TemplateID: tpl.TemplateID,
			Name:       tpl.Name,
			Level:      tpl.Level,
			StatKey:    tpl.StatKey,
			StatName:   tpl.StatName,
			Value:      tpl.Value,
		})
	}
	return &GemMetaDTO{
		MaxSockets: config.MaxEquipmentSockets,
		MaxLevel:   9,
		Templates:  templates,
	}
}

func gemCombatStatsFromTemplate(tpl *config.GemTemplate) app.CombatStats {
	return app.GemCombatStatsFromTemplate(tpl)
}

func applyEquipGemsSpec(item *app.Item, slots []EquipGemSlotSpec) error {
	if item == nil {
		return errors.New("装备实例为空")
	}
	if item.IsWing() {
		return errors.New("羽翼装备仅支持镶嵌成品羽毛，不可镶嵌普通宝石")
	}
	seen := make(map[int8]struct{}, len(slots))
	nextGems := make([]app.InlaidGem, 0, len(slots))
	for _, entry := range slots {
		if entry.SlotIndex < 1 || entry.SlotIndex > config.MaxEquipmentSockets {
			return fmt.Errorf("宝石槽位编号必须在 1 至 %d 之间", config.MaxEquipmentSockets)
		}
		if _, dup := seen[entry.SlotIndex]; dup {
			return fmt.Errorf("宝石槽位 %d 重复", entry.SlotIndex)
		}
		seen[entry.SlotIndex] = struct{}{}
		if entry.TemplateID == 0 {
			continue
		}
		normID := config.NormalizeGemTemplateID(entry.TemplateID)
		tpl, ok := config.GetGemTemplate(normID)
		if !ok || tpl == nil {
			return fmt.Errorf("槽位 %d 的灵石模板 %d 不存在", entry.SlotIndex, entry.TemplateID)
		}
		nextGems = append(nextGems, app.InlaidGem{
			SlotIndex: entry.SlotIndex,
			GemID:     tpl.TemplateID,
			Name:      tpl.Name,
			Level:     tpl.Level,
			Bonus:     gemCombatStatsFromTemplate(tpl),
		})
	}
	sort.Slice(nextGems, func(i, j int) bool {
		return nextGems[i].SlotIndex < nextGems[j].SlotIndex
	})
	item.InlaidGems = nextGems
	return nil
}

func exportEquipInlaidGems(item *app.Item) []InlaidGemDTO {
	if item == nil || item.IsWing() || len(item.InlaidGems) == 0 {
		return nil
	}
	used := make(map[int8]bool, len(item.InlaidGems))
	out := make([]InlaidGemDTO, 0, len(item.InlaidGems))
	for _, g := range item.InlaidGems {
		if g.GemID == 0 && strings.TrimSpace(g.Name) == "" {
			continue
		}
		slotIdx := g.SlotIndex
		if slotIdx < 1 || slotIdx > config.MaxEquipmentSockets || used[slotIdx] {
			slotIdx = 0
			for cand := int8(1); cand <= config.MaxEquipmentSockets; cand++ {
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
		normID := config.NormalizeGemTemplateID(g.GemID)
		dto := InlaidGemDTO{
			SlotIndex:  slotIdx,
			TemplateID: normID,
			Name:       g.Name,
			Level:      g.Level,
		}
		if tpl, ok := config.GetGemTemplate(normID); ok && tpl != nil {
			if dto.Name == "" {
				dto.Name = tpl.Name
			}
			if dto.Level <= 0 {
				dto.Level = tpl.Level
			}
			dto.StatKey = tpl.StatKey
			dto.StatName = tpl.StatName
			dto.Value = tpl.Value
		}
		out = append(out, dto)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].SlotIndex < out[j].SlotIndex
	})
	if len(out) == 0 {
		return nil
	}
	return out
}
