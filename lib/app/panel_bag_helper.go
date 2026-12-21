package app

import (
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/protocol"
)

// resolveItemClientProtoID 计算物品在背包网格与详情弹窗中对应的客户端原型编号
func resolveItemClientProtoID(it *Item) int32 {
	if it == nil {
		return 0
	}
	if it.Type == ItemTypeEquip || it.Slot != EquipSlotNone {
		it.SyncMetaFromTemplate()
		return config.ClientPrototypeID(it.TemplateID, it.Quality)
	}
	if config.IsCraftedFeatherTemplateID(it.TemplateID) || config.IsFeatherTemplateID(it.TemplateID) {
		return it.TemplateID
	}
	return config.NormalizeItemTemplateID(it.TemplateID)
}

// formatInventoryGridCells 将背包网格槽位列表序列化为客户端表格单元格串
func formatInventoryGridCells(grid []*Item, tag int) string {
	cells := make([]string, len(grid))
	for i, it := range grid {
		if it == nil {
			cells[i] = "&"
			continue
		}
		cProto := resolveItemClientProtoID(it)
		badge := int32(0)
		if it.Count > 1 {
			badge = it.Count
		}
		cells[i] = fmt.Sprintf("#%d@%d@%d@%d", uint32(cProto), badge, tag, it.InstanceID)
	}
	return strings.Join(cells, "_@")
}

// resolveBagGridClick 从 OpCode 1608 表格点击包中解析被点击的物品实例与动作码
func resolveBagGridClick(pkt *protocol.Packet, extra int32, grid []*Item, findByID func(int64) (*Item, int16, bool)) (selected *Item, actionCode int32) {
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

// formatSilverFallbackConfirmPrompt 统一生成储备金不足时改用银两补足差额的确认文案
func formatSilverFallbackConfirmPrompt(cost, curReserve int64, actionDesc, suffix string) string {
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

// sendItemDetailPacket 统一发送 OpCode 1032 SubCmd 1 物品详情回包
func (s *GameSession) sendItemDetailPacket(protoID int32, desc string) {
	if s == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpItemDetail)
	pkt.AddByte(1)
	pkt.AddInt(protoID)
	pkt.AddString(desc)
	_ = s.SendPacket(pkt)
}

// sendOpenNativeFormPacket 统一发送 OpCode 1010 SubCmd 186 打开客户端原生窗体
func (s *GameSession) sendOpenNativeFormPacket(formID int32, mode int16, subCmd int16) {
	if s == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpCameraAnchor)
	pkt.AddInt(0)
	pkt.AddInt(0)
	pkt.AddShort(0)
	pkt.AddShort(mode)
	pkt.AddShort(0)
	pkt.AddInt(formID)
	pkt.AddShort(subCmd)
	_ = s.SendPacket(pkt)
}

// sendConfirmDialogPacket 统一发送 OpCode 1176 SubCmd 4 确认弹窗
func (s *GameSession) sendConfirmDialogPacket(dialogID int32, prompt string) {
	if s == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpNPCDialog)
	pkt.AddByte(4)
	pkt.AddInt(dialogID)
	pkt.AddString(prompt)
	_ = s.SendPacket(pkt)
}

// clearAllPendingNPCDialogsExcept 一次性清理其他 NPC Form 6 对话与批量输入状态（保留指定自身弹窗）
func (s *GameSession) clearAllPendingNPCDialogsExcept(keepEquipAppend bool) {
	if s == nil {
		return
	}
	s.synthUI.pendingDialog = synthDialogNone
	s.synthUI.pendingBatchConsumableID = 0
	s.warehouseUI.reset()
	s.yunyouUI.reset()
	s.wingExpertUI.pendingDialog = wingExpertDialogNone
	s.equipCraftUI.pendingDialog = equipCraftDialogNone
	if !keepEquipAppend {
		s.equipAppendUI.clearPendingDialog()
	}
	s.forgeUI.pendingDialog = forgeDialogNone
	s.vipUI.pendingDialog = vipDialogNone
	s.mailSendUI.clearPendingConfirm()
	s.clearSilverFallbackConfirm()
}

// clearAllPendingNPCDialogs 一次性清理所有 NPC Form 6 对话与批量输入状态
func (s *GameSession) clearAllPendingNPCDialogs() {
	s.clearAllPendingNPCDialogsExcept(false)
}

// clearRemovedItemRefs 在背包物品被消耗、出售、丢弃、赠送或寄出后清理各面板残留的实例引用
func (s *GameSession) clearRemovedItemRefs(instanceID int64) {
	if s == nil || instanceID == 0 {
		return
	}
	same := func(id int64) bool {
		return id == instanceID || int32(id) == int32(instanceID)
	}
	if same(s.forgeUI.targetID) {
		s.forgeUI.targetID = 0
	}
	if same(s.forgeUI.gemID) {
		s.forgeUI.gemID = 0
	}
	if same(s.forgeUI.sacrificeID) {
		s.forgeUI.sacrificeID = 0
	}
	if same(s.wingExpertUI.leftID) {
		s.wingExpertUI.leftID = 0
	}
	if same(s.wingExpertUI.inspectID) {
		s.wingExpertUI.inspectID = 0
	}
	if same(s.wingReforgeUI.targetID) {
		s.wingReforgeUI.targetID = 0
	}
	if same(s.equipCraftUI.matItemID) {
		s.equipCraftUI.matItemID = 0
	}
	if same(s.equipAppendUI.targetID) {
		s.equipAppendUI.targetID = 0
	}
	s.clearRemovedMailAttachmentRef(instanceID)
}

// extractFirstTableAction 从 OpCode 1608 表格交互包中提取动作码或行号（支持 extra、Elements[3]、Elements[8]）
func extractFirstTableAction(pkt *protocol.Packet, extra int32, valid func(int32) bool, fromCell func(int64) int32) int32 {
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
