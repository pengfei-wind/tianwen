package player

import (
	"strings"
	"time"

	"tw_wind/config"
	"tw_wind/lib/fabao"
)

// HasEnteredTowerSince 判断角色是否在指定时间边界之后已进入过玲珑妖塔
func (p *Player) HasEnteredTowerSince(boundaryUnix int64) bool {
	if p == nil {
		return false
	}
	p.mu.RLock()
	last := p.TowerLastEntryAt
	p.mu.RUnlock()
	return last > 0 && last >= boundaryUnix
}

// MarkTowerEntered 记录角色本次进入玲珑妖塔的时间戳
func (p *Player) MarkTowerEntered(now time.Time) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.TowerLastEntryAt = now.Unix()
	p.mu.Unlock()
}

// ResetTowerEntry 清空角色的玲珑妖塔进入时间戳记录
func (p *Player) ResetTowerEntry() {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.TowerLastEntryAt = 0
	p.mu.Unlock()
}

// HasEnteredSixiangSince 判断角色是否在指定时间边界之后已进入过太虚四象阵
func (p *Player) HasEnteredSixiangSince(boundaryUnix int64) bool {
	if p == nil {
		return false
	}
	p.mu.RLock()
	last := p.SixiangLastEntryAt
	p.mu.RUnlock()
	return last > 0 && last >= boundaryUnix
}

// MarkSixiangEntered 记录角色本次进入太虚四象阵的时间戳
func (p *Player) MarkSixiangEntered(now time.Time) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.SixiangLastEntryAt = now.Unix()
	p.mu.Unlock()
}

// ResetSixiangEntry 清空角色的太虚四象阵进入时间戳记录
func (p *Player) ResetSixiangEntry() {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.SixiangLastEntryAt = 0
	p.mu.Unlock()
}

// ItemPurgeFilter 全服清理物品的匹配规则
type ItemPurgeFilter struct {
	Mode       string // "all_fabao" | "name" | "template_id"
	ItemName   string
	TemplateID int32
}

// ItemPurgeStats 单个角色在各容器中命中的物品数量统计
type ItemPurgeStats struct {
	Bag         int `json:"bag"`
	MaterialBag int `json:"material_bag"`
	Equipment   int `json:"equipment"`
	Fabao       int `json:"fabao"`
	Storage     int `json:"storage"`
	EssenceSlot int `json:"essence_slot"`
	Buyback     int `json:"buyback"`
	Total       int `json:"total"`
}

// legacyFabaoNames 历史与现行全部法宝名称集合，用于全服清理异常或旧版法宝
var legacyFabaoNames = map[string]struct{}{
	"昊天塔":   {},
	"东皇钟":   {},
	"昆仑镜":   {},
	"崆峒印":   {},
	"玲珑塔":   {},
	"太极图":   {},
	"盘古幡":   {},
	"混沌钟":   {},
	"诛仙剑":   {},
	"山河社稷图": {},
	"番天印":   {},
	"炼妖壶":   {},
	"神农鼎":   {},
	"伏羲琴":   {},
	"女娲石":   {},
}

// IsFabaoName 判断名称是否属于现行或历史法宝名称
func IsFabaoName(name string) bool {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return false
	}
	_, ok := legacyFabaoNames[trimmed]
	return ok
}

// MatchItemForPurge 判断物品实例是否命中全服删除条件
func MatchItemForPurge(item *Item, filter ItemPurgeFilter) bool {
	if item == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(filter.Mode)) {
	case "all_fabao":
		return item.IsFabao() || fabao.IsTemplateID(item.TemplateID) || IsFabaoName(item.Name)
	case "name":
		target := strings.TrimSpace(filter.ItemName)
		if target == "" {
			return false
		}
		return strings.TrimSpace(item.Name) == target
	case "template_id":
		if filter.TemplateID == 0 {
			return false
		}
		if item.TemplateID == filter.TemplateID {
			return true
		}
		return config.NormalizeItemTemplateID(item.TemplateID) == config.NormalizeItemTemplateID(filter.TemplateID)
	default:
		return false
	}
}

func purgeInventoryItems(inv *Inventory, filter ItemPurgeFilter, dryRun bool) int {
	if inv == nil {
		return 0
	}
	inv.mu.Lock()
	defer inv.mu.Unlock()
	if len(inv.Slots) == 0 {
		return 0
	}
	removed := 0
	for slot, it := range inv.Slots {
		if MatchItemForPurge(it, filter) {
			removed++
			if !dryRun {
				delete(inv.Slots, slot)
			}
		}
	}
	return removed
}

// PurgeItems 扫描并可选删除角色背包、材料背包、装备栏、法宝栏、仓库、精魄槽与商店回购中的命中物品
func (p *Player) PurgeItems(filter ItemPurgeFilter, dryRun bool) ItemPurgeStats {
	var st ItemPurgeStats
	if p == nil {
		return st
	}
	mode := strings.ToLower(strings.TrimSpace(filter.Mode))

	st.Bag = purgeInventoryItems(p.Bag, filter, dryRun)
	st.MaterialBag = purgeInventoryItems(p.MaterialBag, filter, dryRun)
	st.Equipment = purgeInventoryItems(p.Equipment, filter, dryRun)
	st.Storage = purgeInventoryItems(p.Storage, filter, dryRun)
	st.EssenceSlot = purgeInventoryItems(p.EssenceSlot, filter, dryRun)

	p.mu.Lock()
	if p.Fabao != nil {
		for i := 0; i < FabaoEquipSlotCount; i++ {
			it := p.Fabao.Slots[i]
			if it == nil {
				continue
			}
			if mode == "all_fabao" || MatchItemForPurge(it, filter) {
				st.Fabao++
				if !dryRun {
					p.Fabao.Slots[i] = nil
				}
			}
		}
		if !dryRun && st.Fabao > 0 {
			if p.Fabao.DisplaySlot >= 0 && int(p.Fabao.DisplaySlot) < FabaoEquipSlotCount && p.Fabao.Slots[p.Fabao.DisplaySlot] == nil {
				p.Fabao.DisplaySlot = -1
				for i := 0; i < FabaoEquipSlotCount; i++ {
					if p.Fabao.Slots[i] != nil {
						p.Fabao.DisplaySlot = int8(i)
						break
					}
				}
			}
		}
	}

	if len(p.ShopBuyback) > 0 {
		kept := make([]*ShopBuybackEntry, 0, len(p.ShopBuyback))
		for _, entry := range p.ShopBuyback {
			if entry != nil && MatchItemForPurge(entry.Item, filter) {
				st.Buyback++
				continue
			}
			kept = append(kept, entry)
		}
		if !dryRun && st.Buyback > 0 {
			p.ShopBuyback = kept
		}
	}
	p.mu.Unlock()

	st.Total = st.Bag + st.MaterialBag + st.Equipment + st.Fabao + st.Storage + st.EssenceSlot + st.Buyback
	if !dryRun && st.Total > 0 {
		p.SyncMartialSoulSummary()
		p.RecalculateStats()
	}
	return st
}

func unbindInventoryItems(inv *Inventory, filter ItemPurgeFilter, dryRun bool) int {
	if inv == nil {
		return 0
	}
	inv.mu.Lock()
	defer inv.mu.Unlock()
	if len(inv.Slots) == 0 {
		return 0
	}
	unbound := 0
	for _, it := range inv.Slots {
		if it == nil || !it.IsBind || !MatchItemForPurge(it, filter) {
			continue
		}
		unbound++
		if !dryRun {
			it.IsBind = false
		}
	}
	return unbound
}

// UnbindItems 扫描并可选解除角色背包、材料背包、装备栏、法宝栏、仓库、精魄槽与商店回购中命中且已绑定物品的绑定状态
func (p *Player) UnbindItems(filter ItemPurgeFilter, dryRun bool) ItemPurgeStats {
	var st ItemPurgeStats
	if p == nil {
		return st
	}
	mode := strings.ToLower(strings.TrimSpace(filter.Mode))

	st.Bag = unbindInventoryItems(p.Bag, filter, dryRun)
	st.MaterialBag = unbindInventoryItems(p.MaterialBag, filter, dryRun)
	st.Equipment = unbindInventoryItems(p.Equipment, filter, dryRun)
	st.Storage = unbindInventoryItems(p.Storage, filter, dryRun)
	st.EssenceSlot = unbindInventoryItems(p.EssenceSlot, filter, dryRun)

	p.mu.Lock()
	if p.Fabao != nil {
		for i := 0; i < FabaoEquipSlotCount; i++ {
			it := p.Fabao.Slots[i]
			if it == nil || !it.IsBind {
				continue
			}
			if mode == "all_fabao" || MatchItemForPurge(it, filter) {
				st.Fabao++
				if !dryRun {
					it.IsBind = false
				}
			}
		}
	}

	if len(p.ShopBuyback) > 0 {
		for _, entry := range p.ShopBuyback {
			if entry == nil || entry.Item == nil || !entry.Item.IsBind {
				continue
			}
			if MatchItemForPurge(entry.Item, filter) {
				st.Buyback++
				if !dryRun {
					entry.Item.IsBind = false
				}
			}
		}
	}
	p.mu.Unlock()

	st.Total = st.Bag + st.MaterialBag + st.Equipment + st.Fabao + st.Storage + st.EssenceSlot + st.Buyback
	return st
}
