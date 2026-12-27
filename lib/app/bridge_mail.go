package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/mail"
	"tw_wind/lib/protocol"
	"tw_wind/lib/storage"
)

// 邮件系统常量与桥梁实现，具体实现位于 lib/mail
const MailMaxInboxCount = mail.MaxInboxCount

func newMailBadgePacket(unreadCount int) *protocol.Packet {
	return mail.NewBadgePacket(unreadCount)
}

func (s *GameSession) notifyUnreadMailsOnLogin() {
	if s == nil || s.player == nil {
		return
	}
	mail.NotifyUnreadOnLogin(&mailSessionAdapter{s: s})
}

func (s *GameSession) OpenMailSendPanel(prefillTo, prefillTitle string) {
	if s == nil || s.player == nil {
		return
	}
	mail.OpenSendPanel(&mailSessionAdapter{s: s}, &s.mailSendUI, prefillTo, prefillTitle)
}

func (s *GameSession) OpenMailInboxPanel() {
	if s == nil || s.player == nil {
		return
	}
	mail.OpenInboxPanel(&mailSessionAdapter{s: s}, &s.mailInboxUI)
}

func (s *GameSession) OpenMailClaimAllPanel() {
	if s == nil || s.player == nil {
		return
	}
	mail.OpenClaimAllPanel(&mailSessionAdapter{s: s}, &s.mailClaimAllUI)
}

func (s *GameSession) ConfirmClaimAllMails() {
	if s == nil || s.player == nil {
		return
	}
	mail.ConfirmClaimAll(&mailSessionAdapter{s: s}, &s.mailClaimAllUI, &s.mailInboxUI)
}

func (s *GameSession) ClaimAllMails() {
	if s == nil || s.player == nil {
		return
	}
	mail.ClaimAll(&mailSessionAdapter{s: s}, &s.mailInboxUI, false)
}

func (s *GameSession) DeleteAllClaimedMails() {
	if s == nil || s.player == nil {
		return
	}
	mail.DeleteAllClaimed(&mailSessionAdapter{s: s}, &s.mailInboxUI)
}

func (s *GameSession) handleMailSendTextBatch(pkt *protocol.Packet) {
	mail.HandleSendTextBatch(&s.mailSendUI, pkt)
}

func (s *GameSession) handleMailQtyUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	mail.HandleQtyUIForm(&mailSessionAdapter{s: s}, &s.mailSendUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleMailSendUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	mail.HandleSendUIForm(&mailSessionAdapter{s: s}, &s.mailSendUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleMailInboxUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	mail.HandleInboxUIForm(&mailSessionAdapter{s: s}, &s.mailInboxUI, &s.mailSendUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleMailClaimAllUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	mail.HandleClaimAllUIForm(&mailSessionAdapter{s: s}, &s.mailClaimAllUI, &s.mailInboxUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleMailSendConfirmDialog() {
	if s == nil || s.player == nil {
		return
	}
	mail.HandleSendConfirmDialog(&mailSessionAdapter{s: s}, &s.mailSendUI)
}

var _ mail.SessionBridge = (*mailSessionAdapter)(nil)

type mailSessionAdapter struct {
	s *GameSession
}

func (a *mailSessionAdapter) SendPacket(pkt *protocol.Packet) error {
	return a.s.SendPacket(pkt)
}

func (a *mailSessionAdapter) SendFloatingNotice(msg string) {
	a.s.SendFloatingNotice(msg)
}

func (a *mailSessionAdapter) SendSystemNotice(msg string) {
	a.s.SendSystemNotice(msg)
}

func (a *mailSessionAdapter) SendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string) {
	a.s.sendUIFormOpen(formID, fileName, uiBytes, popupMenus...)
}

func (a *mailSessionAdapter) SendUIFormClose(formID int32) {
	a.s.sendUIFormClose(formID)
}

func (a *mailSessionAdapter) SendUIText(widgetID int32, text string) {
	a.s.sendUIText(widgetID, text)
}

func (a *mailSessionAdapter) SendConfirmDialogPacket(dialogID int32, prompt string) {
	a.s.sendConfirmDialogPacket(dialogID, prompt)
}

func (a *mailSessionAdapter) CloseMutuallyExclusivePanels() {
	a.s.closeMutuallyExclusivePanels()
}

func (a *mailSessionAdapter) ClearAllPendingNPCDialogs() {
	a.s.clearAllPendingNPCDialogs()
}

func (a *mailSessionAdapter) ClearRemovedBagSelectionRefs(removedID int64) {
	a.s.clearRemovedBagSelectionRefs(removedID)
}

func (a *mailSessionAdapter) SyncWealth() {
	a.s.SyncWealth()
}

func (a *mailSessionAdapter) SavePlayer() error {
	return a.s.SavePlayer()
}

func (a *mailSessionAdapter) Store() storage.Store {
	return GlobalStore
}

func (a *mailSessionAdapter) InBattleBlocked() bool {
	return a.s.InBattle()
}

func (a *mailSessionAdapter) CharID() int32 {
	if a.s.player == nil {
		return 0
	}
	return a.s.player.CharID
}

func (a *mailSessionAdapter) CharName() string {
	if a.s.player == nil {
		return ""
	}
	return a.s.player.Name
}

func (a *mailSessionAdapter) SilverCoins() int64 {
	if a.s.player == nil {
		return 0
	}
	a.s.player.RLock()
	defer a.s.player.RUnlock()
	return a.s.player.Wealth.SilverCoins
}

func (a *mailSessionAdapter) DeductSilver(amount int64) bool {
	if a.s.player == nil || amount <= 0 {
		return false
	}
	a.s.player.Lock()
	defer a.s.player.Unlock()
	if a.s.player.Wealth.SilverCoins < amount {
		return false
	}
	a.s.player.Wealth.SilverCoins -= amount
	return true
}

func (a *mailSessionAdapter) AddSilver(amount int64) {
	if a.s.player == nil || amount <= 0 {
		return
	}
	a.s.player.Lock()
	a.s.player.Wealth.SilverCoins += amount
	a.s.player.Unlock()
}

func (a *mailSessionAdapter) ResolveReceiver(name string) (int32, string, bool) {
	targetName := strings.TrimSpace(name)
	if targetName == "" {
		return 0, "", false
	}
	if online, ok := OnlinePlayers.FindPlayerByName(targetName); ok && online != nil {
		return online.CharID, online.Name, true
	}
	if GlobalStore != nil {
		if rec, err := GlobalStore.GetCharacterByName(targetName); err == nil && rec != nil {
			return rec.CharID, rec.Name, true
		}
	}
	return 0, "", false
}

func (a *mailSessionAdapter) NotifyOnlineReceiver(receiverID int32, unread int, senderName, title string) {
	if receiverID <= 0 || receiverID == a.CharID() {
		return
	}
	target, ok := OnlinePlayers.FindPlayerByCharID(receiverID)
	if !ok || target == nil {
		return
	}
	targetSess := findOnlineSessionForPlayer(target)
	if targetSess == nil || targetSess == a.s {
		return
	}
	_ = targetSess.SendPacket(mail.NewBadgePacket(unread))
	notify := fmt.Sprintf("您收到来自 %s 的新信件《%s》", senderName, title)
	targetSess.SendFloatingNotice(notify)
	targetSess.SendSystemNotice(notify)
}

func (a *mailSessionAdapter) CollectFriendEntries() []mail.FriendEntry {
	if a.s.player == nil {
		return nil
	}
	a.s.player.RLock()
	friendIDs := make([]int32, len(a.s.player.Social.Friends))
	copy(friendIDs, a.s.player.Social.Friends)
	a.s.player.RUnlock()

	entries := make([]mail.FriendEntry, 0, len(friendIDs))
	seen := make(map[int32]bool, len(friendIDs))
	for _, cid := range friendIDs {
		if cid <= 0 || seen[cid] {
			continue
		}
		seen[cid] = true
		intimacy := a.s.player.GetFriendIntimacy(cid)
		if online, ok := OnlinePlayers.FindPlayerByCharID(cid); ok && online != nil {
			online.RLock()
			name, lvl := online.Name, online.Level
			online.RUnlock()
			if name != "" {
				entries = append(entries, mail.FriendEntry{Name: name, Level: lvl, Intimacy: intimacy})
			}
			continue
		}
		if GlobalStore != nil {
			if rec, err := GlobalStore.GetCharacter(cid); err == nil && rec != nil && rec.Name != "" {
				entries = append(entries, mail.FriendEntry{Name: rec.Name, Level: rec.Level, Intimacy: intimacy})
			}
		}
	}
	return entries
}

func (a *mailSessionAdapter) FindAttachCandidate(instanceID int64, bagKind int8) (mail.AttachCandidate, bool) {
	if a.s.player == nil || instanceID <= 0 {
		return mail.AttachCandidate{}, false
	}
	var it *Item
	var ok bool
	if bagKind == mail.AttachMaterial {
		it, _, ok = a.s.player.FindMaterialBagItem(instanceID)
	} else {
		it, _, ok = a.s.player.FindBagItem(instanceID)
	}
	if !ok || it == nil {
		return mail.AttachCandidate{}, false
	}
	var cProto int32
	if bagKind == mail.AttachMaterial {
		cProto = it.TemplateID
	} else {
		cProto = resolveItemClientProtoID(it)
	}
	return mail.AttachCandidate{
		InstanceID: it.InstanceID,
		Name:       it.Name,
		Count:      it.Count,
		IsBind:     it.IsBind,
		ProtoID:    cProto,
	}, true
}

func (a *mailSessionAdapter) InspectAttachCandidate(instanceID int64, bagKind int8) {
	if a.s.player == nil || instanceID <= 0 {
		return
	}
	var it *Item
	var ok bool
	if bagKind == mail.AttachMaterial {
		it, _, ok = a.s.player.FindMaterialBagItem(instanceID)
	} else {
		it, _, ok = a.s.player.FindBagItem(instanceID)
	}
	if ok && it != nil {
		a.s.sendForgeItemDetail(it)
	}
}

func (a *mailSessionAdapter) InspectAttachmentJSON(raw []byte) {
	if len(raw) == 0 {
		a.s.SendFloatingNotice("该信件没有物品附件")
		return
	}
	var item Item
	if err := json.Unmarshal(raw, &item); err != nil {
		a.s.SendFloatingNotice("附件数据解析失败")
		return
	}
	item.InstanceID = 0
	a.s.sendForgeItemDetail(&item)
}

func (a *mailSessionAdapter) PrepareSendAttachment(bagKind int8, itemID int64, count int32) (mail.PreparedAttachment, error) {
	if a.s.player == nil {
		return mail.PreparedAttachment{}, fmt.Errorf("角色状态异常")
	}
	var (
		detached  *Item
		remaining *Item
		origSlot  int16
		err       error
	)
	if bagKind == mail.AttachMaterial {
		detached, remaining, origSlot, err = a.s.player.RemoveMaterialBagItemCount(itemID, count)
	} else {
		detached, remaining, origSlot, err = a.s.player.RemoveBagItemCount(itemID, count)
	}
	if err != nil {
		return mail.PreparedAttachment{}, err
	}

	rollback := func() {
		if detached == nil {
			return
		}
		if remaining != nil {
			inv := a.s.player.Bag
			if bagKind == mail.AttachMaterial {
				inv = a.s.player.MaterialBag
			}
			if inv != nil {
				inv.Lock()
				remaining.Count += detached.Count
				inv.Unlock()
			}
			return
		}
		if bagKind == mail.AttachMaterial {
			a.s.rollbackGiftMaterialItem(detached, origSlot, itemID)
			return
		}
		a.s.rollbackGiftItem(detached, origSlot, itemID)
	}

	attachData, err := json.Marshal(detached)
	if err != nil {
		rollback()
		return mail.PreparedAttachment{}, fmt.Errorf("附件序列化失败，发送已取消")
	}

	attachCount := detached.Count
	if attachCount <= 0 {
		attachCount = 1
	}

	var syncPkts []*protocol.Packet
	var removedIDs []int64
	if remaining != nil {
		gridSlot := origSlot - 1
		if bagKind == mail.AttachMaterial {
			gridSlot = MaterialBagGridSlotOffset + origSlot - 1
			if gridSlot < MaterialBagGridSlotOffset {
				gridSlot = MaterialBagGridSlotOffset
			}
		} else if gridSlot < 0 {
			gridSlot = 0
		}
		if pkt := a.s.buildItemSyncPacket(1, remaining, 0, gridSlot, -1, nil); pkt != nil {
			syncPkts = append(syncPkts, pkt)
		}
	} else {
		removedIDs = append(removedIDs, itemID)
		syncPkts = append(syncPkts, protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(itemID)))
	}

	return mail.PreparedAttachment{
		AttachType:   bagKind,
		AttachName:   detached.Name,
		AttachCount:  attachCount,
		AttachData:   attachData,
		SyncPackets:  syncPkts,
		RemovedIDs:   removedIDs,
		RollbackFunc: rollback,
	}, nil
}

func canFitMailRegularBagItem(p *Player, item *Item) bool {
	if p == nil || p.Bag == nil || item == nil {
		return false
	}
	p.Bag.RLock()
	defer p.Bag.RUnlock()

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}
	isStackable := item.Type != ItemTypeEquip && item.Slot == EquipSlotNone && !config.IsCraftedFeatherTemplateID(item.TemplateID) && item.MaxStack != 1
	addCount := item.Count
	if addCount <= 0 {
		addCount = 1
	}
	targetNorm := config.NormalizeItemTemplateID(item.TemplateID)

	for slot := int16(1); slot <= capacity; slot++ {
		existing := p.Bag.Slots[slot]
		if existing == nil {
			return true
		}
		if !isStackable {
			continue
		}
		if existing.Type != item.Type || existing.Slot != EquipSlotNone || existing.IsBind != item.IsBind {
			continue
		}
		if config.NormalizeItemTemplateID(existing.TemplateID) != targetNorm {
			continue
		}
		maxStack := existing.MaxStack
		if maxStack <= 0 {
			maxStack = 99
		}
		if existing.Count+addCount <= maxStack {
			return true
		}
	}
	return false
}

func (a *mailSessionAdapter) ClaimSingleMailAttachment(store storage.Store, m *storage.MailRecord) (mail.ClaimResult, error) {
	var res mail.ClaimResult
	if a.s.player == nil || store == nil || m == nil {
		return res, fmt.Errorf("邮件服务暂不可用")
	}
	if m.IsClaimed {
		return res, storage.ErrMailAlreadyClaimed
	}

	hasItem := m.AttachmentType != mail.AttachNone && len(m.AttachmentData) > 0
	var attachItem Item
	if hasItem {
		if err := json.Unmarshal(m.AttachmentData, &attachItem); err != nil {
			return res, fmt.Errorf("附件数据损坏，无法领取")
		}
		canFit := false
		if m.AttachmentType == mail.AttachMaterial {
			cnt := attachItem.Count
			if cnt <= 0 {
				cnt = 1
			}
			canFit = a.s.player.CanFitSynthOutput(attachItem.TemplateID, true, cnt, attachItem.IsBind)
		} else {
			canFit = canFitMailRegularBagItem(a.s.player, &attachItem)
		}
		if !canFit {
			if m.AttachmentType == mail.AttachMaterial {
				return res, fmt.Errorf("材料背包已满，请先清理空位")
			}
			return res, fmt.Errorf("随身背包已满，请先清理空位")
		}
	}

	claimed, err := store.ClaimMailAttachment(m.MailID, a.s.player.CharID)
	if err != nil {
		return res, err
	}

	if claimed.SilverCoins > 0 {
		a.AddSilver(claimed.SilverCoins)
		res.SilverAdded = claimed.SilverCoins
	}

	if hasItem {
		if claimed.AttachmentType == mail.AttachMaterial {
			cnt := attachItem.Count
			if cnt <= 0 {
				cnt = 1
			}
			synced, addErr := a.s.player.AddMaterialStack(attachItem.TemplateID, attachItem.Name, cnt, attachItem.IsBind)
			if addErr != nil {
				if claimed.SilverCoins > 0 {
					a.DeductSilver(claimed.SilverCoins)
				}
				_ = store.UnclaimMailAttachment(claimed.MailID, a.s.player.CharID)
				return mail.ClaimResult{}, fmt.Errorf("材料背包已满，请先清理空位")
			}
			for _, entry := range synced {
				if entry.Item != nil {
					if p := a.s.buildItemSyncPacket(1, entry.Item, 0, entry.GridSlot, -1, nil); p != nil {
						res.ItemSyncPkts = append(res.ItemSyncPkts, p)
					}
				}
			}
			res.ItemLabel = formatGiftItemLabel(&attachItem)
		} else {
			attachItem.InstanceID = NextItemInstanceID()
			var syncedItem *Item
			dstSlot, addErr := a.s.player.AddBagItem(&attachItem)
			if addErr == nil {
				syncedItem = &attachItem
			} else {
				mergedSlot, mergedItem, mergedOK := a.s.player.TryMergeStackToExistingBagSlot(&attachItem)
				if !mergedOK {
					if claimed.SilverCoins > 0 {
						a.DeductSilver(claimed.SilverCoins)
					}
					_ = store.UnclaimMailAttachment(claimed.MailID, a.s.player.CharID)
					return mail.ClaimResult{}, fmt.Errorf("随身背包已满，请先清理空位")
				}
				dstSlot = mergedSlot
				syncedItem = mergedItem
			}
			if p := a.s.buildItemSyncPacket(1, syncedItem, 0, dstSlot-1, -1, nil); p != nil {
				res.ItemSyncPkts = append(res.ItemSyncPkts, p)
			}
			res.ItemLabel = formatGiftItemLabel(&attachItem)
		}
	}

	return res, nil
}
