package app

import (
	"bytes"
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/protocol"
)

// Form 191 赠送物品背包面板及控件编号
const (
	GiftFormID       int32 = 191
	GiftFormBase     int32 = 191000
	GiftTargetLabel  int32 = 191001
	GiftBagGridTable int32 = 191005
	GiftSoftLeft     int32 = 191012
	GiftSoftRight    int32 = 191013

	giftBagPopupMenuSpec = "查看@1_赠送@2_丢弃@3"
)

func giftRel(id int32) int8 {
	return int8(id - GiftFormBase)
}

func isGiftFormResource(resourceID int32) bool {
	return resourceID == GiftFormID || (resourceID >= GiftFormBase && resourceID < GiftFormBase+1000)
}

// OpenGiftPanel 打开赠送物品界面（Form 191）
func (s *GameSession) OpenGiftPanel(target *Player) bool {
	if s == nil || s.player == nil {
		return false
	}
	if target == nil {
		s.SendFloatingNotice("目标玩家已下线或不存在")
		return false
	}
	if target.CharID == s.player.CharID {
		s.SendFloatingNotice("不能给自己赠送物品")
		return false
	}
	if targetSess := findOnlineSessionForPlayer(target); targetSess == nil {
		s.SendFloatingNotice("目标玩家已下线，无法赠送")
		return false
	}

	targetID := target.CharID
	targetName := target.Name

	s.closeSeePlayerPanel()
	s.closeMutuallyExclusivePanels()

	s.giftUI.pageOpen = true
	s.giftUI.targetID = targetID
	s.giftUI.targetName = targetName

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(GiftFormID)
	_ = s.SendPacket(closeOld)

	uiBytes := BuildGiftBagUI(forgeBagRowCount(s.player))
	zipBytes := ZipStoredBytes("191.ui", uiBytes)

	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(GiftFormID)
	openPkt.AddByte(1)
	openPkt.AddString(giftBagPopupMenuSpec)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(giftPlainFlagsPacket())
	s.refreshGiftPanelInPlace()
	return true
}

// BuildGiftBagUI 构建 Form 191 赠送背包布局
func BuildGiftBagUI(bagRows int) []byte {
	minRows := int(DefaultBagRows)
	maxRows := int(DefaultBagRows) + int(MaxBagExpandCount)
	if bagRows < minRows {
		bagRows = minRows
	}
	if bagRows > maxRows {
		bagRows = maxRows
	}

	body := new(bytes.Buffer)
	var widgetCount byte

	writeUILabel(body, GiftTargetLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 14, 28, 212, 16, uiFlagVisible, "赠送对象:")
	widgetCount++

	cols := make([]int16, forgeBagGridCols)
	for i := range cols {
		cols[i] = 20
	}
	rows := make([]int8, bagRows)
	for i := range rows {
		rows[i] = 20
	}
	gridY := int16(54)
	gridH := int16(bagRows) * 20
	writeUITable(body, GiftBagGridTable, giftRel(GiftSoftRight), giftRel(GiftSoftRight), uiNoNeighbor, uiNoNeighbor, 30, gridY, 180, gridH, cols, rows, uiFlagButton)
	widgetCount++

	writeUILabel(body, GiftSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, GiftSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	writeUIFormHeader(out, GiftFormBase, 1, SkillFormWidth, SkillFormHeight, giftRel(GiftBagGridTable), giftRel(GiftSoftLeft), giftRel(GiftSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

func giftPlainFlagsPacket() *protocol.Packet {
	plainLabels := []int32{
		GiftTargetLabel,
	}

	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(GiftFormID)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(int8(len(plainLabels)))
	for _, id := range plainLabels {
		pkt.AddInt(id)
		pkt.AddInt(skillPlainTextFlag)
		pkt.AddInt(1)
	}
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

func (s *GameSession) sendGiftText(widgetID int32, text string) {
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(widgetID)
	pkt.AddShort(1)
	pkt.AddString(text)
	_ = s.SendPacket(pkt)
}

func (s *GameSession) refreshGiftPanelInPlace() {
	if s.player == nil {
		return
	}

	s.sendGiftText(GiftFormBase, "赠送物品_@_@返回")
	s.sendGiftText(GiftTargetLabel, "9赠送对象："+s.giftUI.targetName)

	grid := s.buildForgeBagGridCells()
	cells := make([]string, len(grid))
	for i, it := range grid {
		if it == nil {
			cells[i] = "&"
			continue
		}
		cProto := it.TemplateID
		if it.Type == ItemTypeEquip || it.Slot != EquipSlotNone {
			it.SyncMetaFromTemplate()
			cProto = config.ClientPrototypeID(it.TemplateID, it.Quality)
		} else if !config.IsCraftedFeatherTemplateID(it.TemplateID) && !config.IsFeatherTemplateID(it.TemplateID) {
			cProto = config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(it.TemplateID))
		}
		badge := int32(0)
		if it.Count > 1 {
			badge = it.Count
		}
		cells[i] = fmt.Sprintf("#%d@%d@0@%d", uint32(cProto), badge, it.InstanceID)
	}
	s.sendGiftText(GiftBagGridTable, strings.Join(cells, "_@"))
}

func (s *GameSession) closeGiftPanel() {
	s.giftUI.reset()

	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(5)
	closePkt.AddInt(GiftFormID)
	_ = s.SendPacket(closePkt)
}

func (s *GameSession) handleGiftUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}
	if subCmd == 5 {
		s.giftUI.reset()
		return
	}
	if !s.giftUI.pageOpen {
		s.giftUI.pageOpen = true
	}

	if resourceID == GiftSoftRight || resourceID == SkillSoftRight {
		s.closeGiftPanel()
		return
	}

	if resourceID == GiftBagGridTable {
		s.handleGiftBagCellClick(pkt, extra)
		return
	}

	s.refreshGiftPanelInPlace()
}

func (s *GameSession) handleGiftBagCellClick(pkt *protocol.Packet, extra int32) {
	grid := s.buildForgeBagGridCells()
	var selected *Item

	if len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok {
			idx := int(cellVal)
			if idx >= 0 && idx < len(grid) {
				selected = grid[idx]
			}
		}
	}

	if selected == nil && len(pkt.Elements) >= 4 {
		if idVal, ok := pkt.GetInteger(3); ok && idVal > 0 {
			if it, _, found := s.player.FindBagItem(idVal); found {
				selected = it
			}
		}
	}

	if selected == nil && len(pkt.Elements) < 9 && extra >= 0 && int(extra) < len(grid) {
		selected = grid[int(extra)]
	}

	if selected == nil {
		s.SendNotice("该格子为空")
		s.refreshGiftPanelInPlace()
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	switch actionCode {
	case 0, 1:
		s.sendForgeItemDetail(selected)
	case 2:
		s.giftItemToTarget(selected)
	case 3:
		s.giftDropBagItem(selected)
	default:
		s.refreshGiftPanelInPlace()
	}
}

func (s *GameSession) clearRemovedBagSelectionRefs(removedID int64) {
	if s.forgeUI.targetID == removedID || int32(s.forgeUI.targetID) == int32(removedID) {
		s.forgeUI.targetID = 0
	}
	if s.forgeUI.gemID == removedID || int32(s.forgeUI.gemID) == int32(removedID) {
		s.forgeUI.gemID = 0
	}
	if s.wingExpertUI.leftID == removedID || int32(s.wingExpertUI.leftID) == int32(removedID) {
		s.wingExpertUI.leftID = 0
	}
	if s.wingExpertUI.inspectID == removedID || int32(s.wingExpertUI.inspectID) == int32(removedID) {
		s.wingExpertUI.inspectID = 0
	}
}

func (s *GameSession) giftDropBagItem(selected *Item) {
	if s.player == nil || selected == nil {
		return
	}
	droppedItem, _, err := s.player.RemoveBagItem(selected.InstanceID)
	if err != nil {
		s.SendNotice(err.Error())
		s.refreshGiftPanelInPlace()
		return
	}

	s.clearRemovedBagSelectionRefs(droppedItem.InstanceID)

	ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
	ackPkt.AddShort(3)
	ackPkt.AddInt(int32(droppedItem.InstanceID))
	_ = s.SendPacket(ackPkt)

	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("已丢弃【%s】", droppedItem.Name))
	s.refreshGiftPanelInPlace()
}

// tryMergeStackToExistingBagSlot 目标背包无空位时尝试合并到同类未满格位
func (p *Player) tryMergeStackToExistingBagSlot(item *Item) (int16, *Item, bool) {
	if p == nil || p.Bag == nil || item == nil {
		return 0, nil, false
	}
	if item.Type == ItemTypeEquip || item.Slot != EquipSlotNone || config.IsCraftedFeatherTemplateID(item.TemplateID) || item.MaxStack == 1 {
		return 0, nil, false
	}

	addCount := item.Count
	if addCount <= 0 {
		addCount = 1
	}
	targetNormProto := config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(item.TemplateID))

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}

	for slot := int16(1); slot <= capacity; slot++ {
		existing := p.Bag.Slots[slot]
		if existing == nil || existing.Type != item.Type || existing.Slot != EquipSlotNone {
			continue
		}
		if config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(existing.TemplateID)) != targetNormProto {
			continue
		}
		maxStack := existing.MaxStack
		if maxStack <= 0 {
			maxStack = 99
		}
		if existing.Count+addCount <= maxStack {
			existing.Count += addCount
			return slot, existing, true
		}
	}
	return 0, nil, false
}

func (s *GameSession) rollbackGiftItem(item *Item, origSlot int16, oldInstanceID int64) {
	if s.player == nil || s.player.Bag == nil || item == nil {
		return
	}
	item.InstanceID = oldInstanceID
	s.player.Bag.mu.Lock()
	if origSlot >= 1 && s.player.Bag.Slots[origSlot] == nil {
		s.player.Bag.Slots[origSlot] = item
		s.player.Bag.mu.Unlock()
		return
	}
	s.player.Bag.mu.Unlock()
	_, _ = s.player.AddBagItem(item)
}

func formatGiftItemLabel(item *Item) string {
	if item == nil {
		return ""
	}
	isEquip := item.Type == ItemTypeEquip || item.Slot != EquipSlotNone || config.IsCraftedFeatherTemplateID(item.TemplateID)
	if !isEquip && item.Count > 1 {
		return fmt.Sprintf("【%s】x%d", item.Name, item.Count)
	}
	return fmt.Sprintf("【%s】", item.Name)
}

func (s *GameSession) giftItemToTarget(selected *Item) {
	if s.player == nil || selected == nil {
		return
	}
	if s.giftUI.targetID <= 0 || s.giftUI.targetID == s.player.CharID {
		s.SendNotice("赠送目标无效")
		return
	}

	targetSess := findOnlineSessionForPlayer(&Player{CharID: s.giftUI.targetID})
	if targetSess == nil || targetSess.isClosed() || targetSess.stage != StageInWorld || targetSess.player == nil || targetSess.player.CharID != s.giftUI.targetID {
		s.SendNotice("目标玩家已下线，无法赠送")
		return
	}
	targetPlayer := targetSess.player

	removedItem, origSlot, err := s.player.RemoveBagItem(selected.InstanceID)
	if err != nil {
		s.SendNotice(err.Error())
		s.refreshGiftPanelInPlace()
		return
	}

	oldInstanceID := removedItem.InstanceID
	removedItem.InstanceID = NextItemInstanceID()

	var syncedItem *Item
	dstSlot, addErr := targetPlayer.AddBagItem(removedItem)
	if addErr == nil {
		syncedItem = removedItem
	} else {
		mergedSlot, mergedItem, mergedOK := targetPlayer.tryMergeStackToExistingBagSlot(removedItem)
		if !mergedOK {
			s.rollbackGiftItem(removedItem, origSlot, oldInstanceID)
			s.SendNotice(fmt.Sprintf("玩家%s的随身背包已满，无法赠送", targetPlayer.Name))
			s.refreshGiftPanelInPlace()
			return
		}
		dstSlot = mergedSlot
		syncedItem = mergedItem
	}

	s.clearRemovedBagSelectionRefs(oldInstanceID)

	ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
	ackPkt.AddShort(3)
	ackPkt.AddInt(int32(oldInstanceID))
	_ = s.SendPacket(ackPkt)

	targetSess.sendItemSyncPacket(syncedItem, 0, dstSlot-1)

	_ = s.SavePlayer()
	_ = targetSess.SavePlayer()

	itemLabel := formatGiftItemLabel(removedItem)
	targetSess.SendNotice(fmt.Sprintf("玩家%s向您赠送了%s", s.player.Name, itemLabel))
	s.SendNotice(fmt.Sprintf("已向玩家%s赠送了%s", targetPlayer.Name, itemLabel))
	s.refreshGiftPanelInPlace()
}
