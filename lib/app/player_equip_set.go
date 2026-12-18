package app

import (
	"fmt"
	"sort"

	"tw_wind/config"
)

// ClassifyEquipSetCategory 返回装备槽位所属套装类型（武器、法宝、羽翼不计入）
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
			lines = append(lines, fmt.Sprintf("*3      暴击伤害+%.1f%%", float64(entry.Bonus.CritDmgBP)/100.0))
		}
	}
	return lines
}
