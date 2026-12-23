package panel

import (
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
)

// ResolveItemClientProtoID 计算物品在背包网格与详情弹窗中对应的客户端原型编号
func ResolveItemClientProtoID(it *player.Item) int32 {
	if it == nil {
		return 0
	}
	if it.IsFabao() {
		it.SyncMetaFromTemplate()
		return it.FabaoProtoID()
	}
	if it.Type == player.ItemTypeEquip || it.Slot != player.EquipSlotNone {
		it.SyncMetaFromTemplate()
		return config.ClientPrototypeID(it.TemplateID, it.Quality)
	}
	if config.IsCraftedFeatherTemplateID(it.TemplateID) || config.IsFeatherTemplateID(it.TemplateID) {
		return it.TemplateID
	}
	return config.NormalizeItemTemplateID(it.TemplateID)
}

func resolveItemClientProtoID(it *player.Item) int32 {
	return ResolveItemClientProtoID(it)
}

// FormatInventoryGridCells 将背包网格槽位列表序列化为客户端表格单元格串
func FormatInventoryGridCells(grid []*player.Item, tag int) string {
	cells := make([]string, len(grid))
	for i, it := range grid {
		if it == nil {
			cells[i] = "&"
			continue
		}
		cProto := ResolveItemClientProtoID(it)
		badge := int32(0)
		if it.Count > 1 {
			badge = it.Count
		}
		cells[i] = fmt.Sprintf("#%d@%d@%d@%d", uint32(cProto), badge, tag, it.InstanceID)
	}
	return strings.Join(cells, "_@")
}

func formatInventoryGridCells(grid []*player.Item, tag int) string {
	return FormatInventoryGridCells(grid, tag)
}

// ResolveBagGridClick 从 OpCode 1608 表格点击包中解析被点击的物品实例与动作码
func ResolveBagGridClick(pkt *protocol.Packet, extra int32, grid []*player.Item, findByID func(int64) (*player.Item, int16, bool)) (selected *player.Item, actionCode int32) {
	if pkt == nil {
		return nil, 0
	}
	if len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok {
			idx := int(cellVal)
			if idx >= 0 && idx < len(grid) {
				selected = grid[idx]
			}
		}
	}
	if selected == nil && len(pkt.Elements) >= 4 && findByID != nil {
		if idVal, ok := pkt.GetInteger(3); ok && idVal > 0 {
			if it, _, found := findByID(idVal); found {
				selected = it
			}
		}
	}
	if selected == nil && len(pkt.Elements) < 9 && extra >= 0 && int(extra) < len(grid) {
		selected = grid[int(extra)]
	}
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = int32(actVal)
		}
	}
	return selected, actionCode
}

func resolveBagGridClick(pkt *protocol.Packet, extra int32, grid []*player.Item, findByID func(int64) (*player.Item, int16, bool)) (selected *player.Item, actionCode int32) {
	return ResolveBagGridClick(pkt, extra, grid, findByID)
}

// FormatSilverFallbackConfirmPrompt 统一生成储备金不足时改用银两补足差额的确认文案
func FormatSilverFallbackConfirmPrompt(cost, curReserve int64, actionDesc, suffix string) string {
	if curReserve < 0 {
		curReserve = 0
	}
	needSilver := cost - curReserve
	if needSilver < 0 {
		needSilver = 0
	}
	if curReserve > 0 {
		return fmt.Sprintf("储备金不足（需 %d，当前 %d），是否扣除储备金 %d 并以银两 %d 补足差额%s？%s",
			cost, curReserve, curReserve, needSilver, actionDesc, suffix)
	}
	return fmt.Sprintf("储备金不足（需 %d，当前 0），是否直接扣除银两 %d %s？%s",
		cost, cost, actionDesc, suffix)
}

func formatSilverFallbackConfirmPrompt(cost, curReserve int64, actionDesc, suffix string) string {
	return FormatSilverFallbackConfirmPrompt(cost, curReserve, actionDesc, suffix)
}

// ExtractFirstTableAction 从 OpCode 1608 表格交互包中提取动作码或行号
func ExtractFirstTableAction(pkt *protocol.Packet, extra int32, valid func(int32) bool, fromCell func(int64) int32) int32 {
	if valid != nil && valid(extra) {
		return extra
	}
	if pkt != nil && len(pkt.Elements) >= 4 {
		if eVal, ok := pkt.GetInteger(3); ok {
			action := int32(eVal)
			if valid == nil || valid(action) {
				return action
			}
		}
	}
	if pkt != nil && len(pkt.Elements) >= 9 && fromCell != nil {
		if cellIdx, ok := pkt.GetInteger(8); ok {
			if mapped := fromCell(cellIdx); valid == nil || valid(mapped) {
				return mapped
			}
		}
	}
	return 0
}

func extractFirstTableAction(pkt *protocol.Packet, extra int32, valid func(int32) bool, fromCell func(int64) int32) int32 {
	return ExtractFirstTableAction(pkt, extra, valid, fromCell)
}
