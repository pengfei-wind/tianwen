package app

import (
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	giftBagTabMain     int8 = 0
	giftBagTabMaterial int8 = 1
)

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
	s.giftUI.bagTab = giftBagTabMain
	s.giftUI.targetID = targetID
	s.giftUI.targetName = targetName

	s.renderGiftPanelForm()
	return true
}

func (s *GameSession) currentGiftBagRowCount() int {
	if s.giftUI.bagTab == giftBagTabMaterial {
		return equipCraftMaterialBagRowCount(s.player)
	}
	return forgeBagRowCount(s.player)
}

func (s *GameSession) renderGiftPanelForm() {
	if s.player == nil {
		return
	}
	uiBytes := ui.BuildGiftBagUI(s.currentGiftBagRowCount())
	s.sendUIFormOpen(ui.GiftFormID, "191.ui", uiBytes, ui.GiftBagPopupMenuSpec)
	_ = s.SendPacket(ui.GiftPlainFlagsPacket())
	s.refreshGiftPanelInPlace()
}

func (s *GameSession) refreshGiftPanelInPlace() {
	if s.player == nil {
		return
	}

	s.sendUIText(ui.GiftFormBase, "赠送物品_@_@返回")
	s.sendUIText(ui.GiftTargetLabel, "9赠送对象："+s.giftUI.targetName)

	if s.giftUI.bagTab == giftBagTabMaterial {
		s.sendUIText(ui.GiftTabMainBag, "0背包")
		s.sendUIText(ui.GiftTabMatBag, "3材料")
		grid := s.buildEquipCraftMaterialBagCells()
		cells := make([]string, len(grid))
		for i, it := range grid {
			if it == nil {
				cells[i] = "&"
				continue
			}
			badge := int32(0)
			if it.Count > 1 {
				badge = it.Count
			}
			cells[i] = fmt.Sprintf("#%d@%d@0@%d", uint32(it.TemplateID), badge, it.InstanceID)
		}
		s.sendUIText(ui.GiftBagGridTable, strings.Join(cells, "_@"))
		return
	}

	s.sendUIText(ui.GiftTabMainBag, "3背包")
	s.sendUIText(ui.GiftTabMatBag, "0材料")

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
			cProto = config.NormalizeItemTemplateID(it.TemplateID)
		}
		badge := int32(0)
		if it.Count > 1 {
			badge = it.Count
		}
		cells[i] = fmt.Sprintf("#%d@%d@0@%d", uint32(cProto), badge, it.InstanceID)
	}
	s.sendUIText(ui.GiftBagGridTable, strings.Join(cells, "_@"))
}

func (s *GameSession) closeGiftPanel() {
	s.giftUI.reset()
	s.sendUIFormClose(ui.GiftFormID)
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

	if resourceID == ui.GiftSoftRight || resourceID == ui.SkillSoftRight {
		s.closeGiftPanel()
		return
	}

	if resourceID == ui.GiftTabMainBag {
		if s.giftUI.bagTab != giftBagTabMain {
			s.giftUI.bagTab = giftBagTabMain
			s.renderGiftPanelForm()
		} else {
			s.refreshGiftPanelInPlace()
		}
		return
	}

	if resourceID == ui.GiftTabMatBag {
		if s.giftUI.bagTab != giftBagTabMaterial {
			s.giftUI.bagTab = giftBagTabMaterial
			s.renderGiftPanelForm()
		} else {
			s.refreshGiftPanelInPlace()
		}
		return
	}

	if resourceID == ui.GiftBagGridTable {
		s.handleGiftBagCellClick(pkt, extra)
		return
	}

	s.refreshGiftPanelInPlace()
}

func (s *GameSession) handleGiftBagCellClick(pkt *protocol.Packet, extra int32) {
	isMatTab := s.giftUI.bagTab == giftBagTabMaterial
	var grid []*Item
	if isMatTab {
		grid = s.buildEquipCraftMaterialBagCells()
	} else {
		grid = s.buildForgeBagGridCells()
	}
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
			if isMatTab {
				if it, _, found := s.player.FindMaterialBagItem(idVal); found {
					selected = it
				}
			} else {
				if it, _, found := s.player.FindBagItem(idVal); found {
					selected = it
				}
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
		if isMatTab {
			s.giftMaterialToTarget(selected)
		} else {
			s.giftItemToTarget(selected)
		}
	case 3:
		if isMatTab {
			s.giftDropMaterialItem(selected)
		} else {
			s.giftDropBagItem(selected)
		}
	default:
		s.refreshGiftPanelInPlace()
	}
}

func (s *GameSession) clearRemovedBagSelectionRefs(removedID int64) {
	s.clearRemovedItemRefs(removedID)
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

	s.sendInventoryRemovePacket(droppedItem.InstanceID)

	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("已丢弃【%s】", droppedItem.Name))
	s.refreshGiftPanelInPlace()
}

func (s *GameSession) giftDropMaterialItem(selected *Item) {
	if s.player == nil || selected == nil {
		return
	}
	droppedItem, _, err := s.player.RemoveMaterialBagItem(selected.InstanceID)
	if err != nil {
		s.SendNotice(err.Error())
		s.refreshGiftPanelInPlace()
		return
	}

	s.clearRemovedBagSelectionRefs(droppedItem.InstanceID)

	s.sendInventoryRemovePacket(droppedItem.InstanceID)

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
	targetNormProto := config.NormalizeItemTemplateID(item.TemplateID)

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}

	for slot := int16(1); slot <= capacity; slot++ {
		existing := p.Bag.Slots[slot]
		if existing == nil || existing.Type != item.Type || existing.Slot != EquipSlotNone || existing.IsBind != item.IsBind {
			continue
		}
		if config.NormalizeItemTemplateID(existing.TemplateID) != targetNormProto {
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

func (s *GameSession) rollbackGiftMaterialItem(item *Item, origSlot int16, oldInstanceID int64) {
	if s.player == nil || item == nil {
		return
	}
	item.InstanceID = oldInstanceID
	matBag := s.player.EnsureMaterialBag()
	if matBag != nil {
		matBag.mu.Lock()
		if origSlot >= 1 && matBag.Slots[origSlot] == nil {
			matBag.Slots[origSlot] = item
			matBag.mu.Unlock()
			return
		}
		matBag.mu.Unlock()
	}
	cnt := item.Count
	if cnt <= 0 {
		cnt = 1
	}
	_, _ = s.player.AddMaterialStack(item.TemplateID, item.Name, cnt, item.IsBind)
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

func (s *GameSession) giftMaterialToTarget(selected *Item) {
	if s.player == nil || selected == nil {
		return
	}
	targetID := s.giftUI.targetID
	if targetID <= 0 || targetID == s.player.CharID {
		s.SendNotice("赠送目标无效")
		return
	}
	selectedID := selected.InstanceID

	targetSess := findOnlineSessionForPlayer(&Player{CharID: targetID})
	if targetSess == nil || targetSess == s {
		s.SendNotice("目标玩家已下线，无法赠送")
		return
	}

	// 按 session.id 升序同时锁住双方会话，防止互赠并发死锁或存档 Revision 冲突
	s.mu.Unlock()
	locked := lockSessionsInOrderSlice([]*GameSession{s, targetSess})

	if s.closed.Load() || s.stage != StageInWorld || s.player == nil {
		unlockSessionsInOrderSlice(locked)
		s.mu.Lock()
		return
	}
	if targetSess.isClosed() || targetSess.stage != StageInWorld || targetSess.player == nil || targetSess.player.CharID != targetID {
		unlockSessionsInOrderSlice(locked)
		s.mu.Lock()
		s.SendNotice("目标玩家已下线，无法赠送")
		return
	}

	senderPlayer := s.player
	targetPlayer := targetSess.player
	senderName := senderPlayer.Name
	targetName := targetPlayer.Name

	removedItem, origSlot, err := senderPlayer.RemoveMaterialBagItem(selectedID)
	if err != nil {
		unlockSessionsInOrderSlice(locked)
		s.mu.Lock()
		s.SendNotice(err.Error())
		s.refreshGiftPanelInPlace()
		return
	}

	oldInstanceID := removedItem.InstanceID
	count := removedItem.Count
	if count <= 0 {
		count = 1
	}

	synced, addErr := targetPlayer.AddMaterialStack(removedItem.TemplateID, removedItem.Name, count, removedItem.IsBind)
	if addErr != nil {
		s.rollbackGiftMaterialItem(removedItem, origSlot, oldInstanceID)
		unlockSessionsInOrderSlice(locked)
		s.mu.Lock()
		s.SendNotice(fmt.Sprintf("玩家%s的材料背包已满，无法赠送", targetName))
		s.refreshGiftPanelInPlace()
		return
	}

	s.clearRemovedBagSelectionRefs(oldInstanceID)
	var senderIntimacy, targetIntimacy int32
	var intimacyChanged bool
	senderID := senderPlayer.CharID
	if senderPlayer.HasFriend(targetID) && targetPlayer.HasFriend(senderID) {
		var ok1, ok2 bool
		senderIntimacy, ok1 = senderPlayer.AddFriendIntimacy(targetID, friendGiftIntimacyDelta)
		targetIntimacy, ok2 = targetPlayer.AddFriendIntimacy(senderID, friendGiftIntimacyDelta)
		intimacyChanged = ok1 || ok2
	}
	_ = s.SavePlayer()
	_ = targetSess.SavePlayer()

	targetSyncPkts := make([]*protocol.Packet, 0, len(synced))
	for _, entry := range synced {
		if entry.Item != nil {
			if pkt := targetSess.buildItemSyncPacket(1, entry.Item, 0, entry.GridSlot, -1, nil); pkt != nil {
				targetSyncPkts = append(targetSyncPkts, pkt)
			}
		}
	}

	unlockSessionsInOrderSlice(locked)

	for _, pkt := range targetSyncPkts {
		_ = targetSess.SendPacket(pkt)
	}
	if intimacyChanged {
		_ = targetSess.SendPacket(newFriendIntimacyPacket(senderID, targetIntimacy))
	}
	itemLabel := formatGiftItemLabel(removedItem)
	targetSess.SendNotice(fmt.Sprintf("玩家%s向您赠送了%s", senderName, itemLabel))

	s.mu.Lock()
	if intimacyChanged {
		_ = s.SendPacket(newFriendIntimacyPacket(targetID, senderIntimacy))
	}
	s.sendInventoryRemovePacket(oldInstanceID)
	s.SendNotice(fmt.Sprintf("已向玩家%s赠送了%s", targetName, itemLabel))
	s.refreshGiftPanelInPlace()
}

func (s *GameSession) giftItemToTarget(selected *Item) {
	if s.player == nil || selected == nil {
		return
	}
	targetID := s.giftUI.targetID
	if targetID <= 0 || targetID == s.player.CharID {
		s.SendNotice("赠送目标无效")
		return
	}
	selectedID := selected.InstanceID

	targetSess := findOnlineSessionForPlayer(&Player{CharID: targetID})
	if targetSess == nil || targetSess == s {
		s.SendNotice("目标玩家已下线，无法赠送")
		return
	}

	// 按 session.id 升序同时锁住双方会话，防止互赠并发死锁或存档 Revision 冲突
	s.mu.Unlock()
	locked := lockSessionsInOrderSlice([]*GameSession{s, targetSess})

	if s.closed.Load() || s.stage != StageInWorld || s.player == nil {
		unlockSessionsInOrderSlice(locked)
		s.mu.Lock()
		return
	}
	if targetSess.isClosed() || targetSess.stage != StageInWorld || targetSess.player == nil || targetSess.player.CharID != targetID {
		unlockSessionsInOrderSlice(locked)
		s.mu.Lock()
		s.SendNotice("目标玩家已下线，无法赠送")
		return
	}

	senderPlayer := s.player
	targetPlayer := targetSess.player
	senderName := senderPlayer.Name
	targetName := targetPlayer.Name

	removedItem, origSlot, err := senderPlayer.RemoveBagItem(selectedID)
	if err != nil {
		unlockSessionsInOrderSlice(locked)
		s.mu.Lock()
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
			unlockSessionsInOrderSlice(locked)
			s.mu.Lock()
			s.SendNotice(fmt.Sprintf("玩家%s的随身背包已满，无法赠送", targetName))
			s.refreshGiftPanelInPlace()
			return
		}
		dstSlot = mergedSlot
		syncedItem = mergedItem
	}

	s.clearRemovedBagSelectionRefs(oldInstanceID)
	var senderIntimacy, targetIntimacy int32
	var intimacyChanged bool
	senderID := senderPlayer.CharID
	if senderPlayer.HasFriend(targetID) && targetPlayer.HasFriend(senderID) {
		var ok1, ok2 bool
		senderIntimacy, ok1 = senderPlayer.AddFriendIntimacy(targetID, friendGiftIntimacyDelta)
		targetIntimacy, ok2 = targetPlayer.AddFriendIntimacy(senderID, friendGiftIntimacyDelta)
		intimacyChanged = ok1 || ok2
	}
	_ = s.SavePlayer()
	_ = targetSess.SavePlayer()

	targetSyncPkt := targetSess.buildItemSyncPacket(1, syncedItem, 0, dstSlot-1, -1, nil)

	unlockSessionsInOrderSlice(locked)

	if targetSyncPkt != nil {
		_ = targetSess.SendPacket(targetSyncPkt)
	}
	if intimacyChanged {
		_ = targetSess.SendPacket(newFriendIntimacyPacket(senderID, targetIntimacy))
	}
	itemLabel := formatGiftItemLabel(removedItem)
	targetSess.SendNotice(fmt.Sprintf("玩家%s向您赠送了%s", senderName, itemLabel))

	s.mu.Lock()
	if intimacyChanged {
		_ = s.SendPacket(newFriendIntimacyPacket(targetID, senderIntimacy))
	}
	s.sendInventoryRemovePacket(oldInstanceID)
	s.SendNotice(fmt.Sprintf("已向玩家%s赠送了%s", targetName, itemLabel))
	s.refreshGiftPanelInPlace()
}
