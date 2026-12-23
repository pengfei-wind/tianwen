package economy

import (
	"fmt"
	"log"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
)

func dispatchShopClick(s SessionBridge, npcID int32) error {
	if s.EffectiveVipLevel() > 0 && s.RemoteShopNPCID() == npcID {
		return npc.DispatchClickRemote(s.NPCSession(), npcID, 1)
	}
	return npc.DispatchClick(s.NPCSession(), npcID, 1)
}

func dispatchShopPurchase(s SessionBridge, npcID, prototypeID, quantity int32) error {
	if s.EffectiveVipLevel() > 0 && s.RemoteShopNPCID() == npcID {
		return npc.DispatchPurchaseRemote(s.NPCSession(), npcID, prototypeID, quantity)
	}
	return npc.DispatchPurchase(s.NPCSession(), npcID, prototypeID, quantity)
}

// HandleMallPacket 处理仙晶商城请求（OpCode 1508）
func HandleMallPacket(s SessionBridge, pkt *protocol.Packet) {
	s.LockSession()
	defer s.UnlockSession()

	p := s.Player()
	if !s.IsInWorld() || p == nil || pkt == nil {
		return
	}
	subVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	if subVal == 5 {
		if err := npc.DispatchClickRemote(s.NPCSession(), npc.CrystalMallNPCID, 1); err != nil {
			log.Printf("[shop] 玩家 %s 查询商城失败: %v", p.Name, err)
		}
		return
	}
	if subVal == 3 {
		protoVal, ok := pkt.GetInteger(2)
		if !ok {
			return
		}
		prototypeID := int32(protoVal)

		qtyVal, ok := pkt.GetInteger(3)
		if !ok || qtyVal <= 0 {
			qtyVal = 1
		}
		quantity := int32(qtyVal)

		log.Printf("[shop] 玩家 %s 商城购买: npc=%d proto=%d qty=%d", p.Name, npc.CrystalMallNPCID, prototypeID, quantity)
		if err := npc.DispatchPurchaseRemote(s.NPCSession(), npc.CrystalMallNPCID, prototypeID, quantity); err != nil {
			log.Printf("[shop] 玩家 %s 商城购买 %d 失败: %v", p.Name, prototypeID, err)
		}
		return
	}
	log.Printf("[shop] 未处理 1508 请求: subCmd=%d elems=%v", subVal, pkt.Elements)
}

// HandleShopPacket 处理 NPC 商店请求（OpCode 1033）
func HandleShopPacket(s SessionBridge, pkt *protocol.Packet) {
	s.LockSession()
	defer s.UnlockSession()

	p := s.Player()
	if !s.IsInWorld() || p == nil || len(pkt.Elements) < 2 {
		return
	}

	npcIDVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	npcID := int32(npcIDVal)

	action := int64(7)
	if a, ok := pkt.GetInteger(1); ok {
		action = a
	}

	if action == 2 {
		if len(pkt.Elements) < 7 {
			return
		}
		itemIDVal, ok := pkt.GetInteger(5)
		if !ok {
			return
		}
		qtyVal, ok := pkt.GetInteger(6)
		if !ok || qtyVal <= 0 {
			qtyVal = 1
		}
		handleShopSellItem(s, npcID, itemIDVal, int32(qtyVal))
		return
	}

	if action == 9 {
		if len(pkt.Elements) < 4 {
			return
		}
		itemIDVal, ok := pkt.GetInteger(3)
		if !ok {
			return
		}
		handleShopBuybackItem(s, npcID, itemIDVal)
		return
	}

	if action == 7 || len(pkt.Elements) < 7 {
		if err := dispatchShopClick(s, npcID); err != nil {
			log.Printf("[shop] 玩家 %s 打开 NPC %d 商店失败: %v", p.Name, npcID, err)
		}
		return
	}

	protoVal, ok := pkt.GetInteger(5)
	if !ok {
		return
	}
	prototypeID := int32(protoVal)

	qtyVal, ok := pkt.GetInteger(6)
	if !ok {
		return
	}
	quantity := int32(qtyVal)

	log.Printf("[shop] 玩家 %s 商店购买: npc=%d proto=%d qty=%d", p.Name, npcID, prototypeID, quantity)
	if err := dispatchShopPurchase(s, npcID, prototypeID, quantity); err != nil {
		log.Printf("[shop] 玩家 %s 购买 NPC %d 物品 %d 失败: %v", p.Name, npcID, prototypeID, err)
	}
}

// ArmSilverFallbackConfirm 记录等待二次确认银两补足的操作 key
func ArmSilverFallbackConfirm(s SessionBridge, actionKey string) {
	if s == nil {
		return
	}
	s.ShopConfirmState().SilverConfirmKey = strings.TrimSpace(actionKey)
}

// ConsumeSilverFallbackConfirm 消费一次银两补足确认状态
func ConsumeSilverFallbackConfirm(s SessionBridge, actionKey string) bool {
	if s == nil {
		return false
	}
	key := strings.TrimSpace(actionKey)
	st := s.ShopConfirmState()
	matched := key != "" && st.SilverConfirmKey == key
	st.Reset()
	return matched
}

// ClearSilverFallbackConfirm 清理等待中的银两补足二次确认状态
func ClearSilverFallbackConfirm(s SessionBridge) {
	if s == nil {
		return
	}
	s.ShopConfirmState().Reset()
}

// PromptShopSilverFallback 弹出储备金与银两组合扣款确认框
func PromptShopSilverFallback(s SessionBridge, npcID, prototypeID, quantity int32, prompt string) {
	if s == nil {
		return
	}
	st := s.ShopConfirmState()
	st.ShopPending = true
	st.NPCID = npcID
	st.ProtoID = prototypeID
	st.Qty = quantity

	s.SendConfirmDialog(ShopSilverConfirmDialogID, prompt)
	s.SendSystemNotice(prompt)
}

// HandleShopSilverConfirm 处理玩家确认用银两补足商店购买差额
func HandleShopSilverConfirm(s SessionBridge) {
	if s == nil {
		return
	}
	p := s.Player()
	st := s.ShopConfirmState()
	if p == nil || !st.ShopPending {
		return
	}
	npcID := st.NPCID
	protoID := st.ProtoID
	qty := st.Qty
	st.Reset()

	confirmKey := fmt.Sprintf("shop:%d:%d:%d", npcID, protoID, qty)
	ArmSilverFallbackConfirm(s, confirmKey)
	if err := dispatchShopPurchase(s, npcID, protoID, qty); err != nil {
		log.Printf("[shop] 玩家 %s 确认购买 NPC %d 物品 %d 失败: %v", p.Name, npcID, protoID, err)
	}
}

// FormatCoinSpendDesc 格式化储备金与银两消费明细文案
func FormatCoinSpendDesc(usedReserve, usedSilver int64) string {
	switch {
	case usedReserve > 0 && usedSilver > 0:
		return fmt.Sprintf("消耗储备金 %d、银两 %d", usedReserve, usedSilver)
	case usedReserve > 0:
		return fmt.Sprintf("消耗储备金 %d", usedReserve)
	default:
		return fmt.Sprintf("消耗银两 %d", usedSilver)
	}
}

// TrySpendCoins 优先扣除储备金，不足时提示二次确认使用银两补足
func TrySpendCoins(s SessionBridge, actionKey string, cost int64, actionDesc string) (usedReserve, usedSilver int64, ok bool) {
	if s == nil || s.Player() == nil {
		return 0, 0, false
	}
	p := s.Player()
	if cost <= 0 {
		return 0, 0, true
	}

	allowFallback := ConsumeSilverFallbackConfirm(s, actionKey)
	var needConfirm bool
	usedReserve, usedSilver, needConfirm, ok = p.SpendCoinWithReserveFirst(cost, allowFallback)
	if ok {
		return usedReserve, usedSilver, true
	}
	if needConfirm {
		curReserve := p.GetReserveCoins()
		if curReserve < 0 {
			curReserve = 0
		}
		needSilver := cost - curReserve
		if needSilver < 0 {
			needSilver = 0
		}
		ArmSilverFallbackConfirm(s, actionKey)
		var msg string
		if curReserve > 0 {
			msg = fmt.Sprintf("储备金不足（需 %d，当前仅有 %d），再次点击%s将使用 %d 储备金与 %d 银两替代抵扣！", cost, curReserve, actionDesc, curReserve, needSilver)
		} else {
			msg = fmt.Sprintf("储备金不足（需 %d，当前储备金为 0），再次点击%s将直接使用 %d 银两替代抵扣！", cost, actionDesc, needSilver)
		}
		s.SendSystemNotice(msg)
		s.SendFloatingNotice(msg)
		return 0, 0, false
	}

	msg := fmt.Sprintf("储备金与银两合计不足，%s需要 %d（当前储备金 %d，银两 %d）", actionDesc, cost, p.GetReserveCoins(), p.GetSilver())
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
	return 0, 0, false
}

func sendBuybackItemSyncPacket(s SessionBridge, entry *player.ShopBuybackEntry) {
	if s == nil || s.Player() == nil || entry == nil || entry.Item == nil {
		return
	}
	useReserve := entry.UseReserve
	pkt := s.BuildItemSyncPacket(15, entry.Item, 0, 0, clampInt64ToInt32(entry.BuybackCost), &useReserve)
	if pkt != nil {
		_ = s.SendPacket(pkt)
	}
}

// SyncShopBuybackOnce 首次打开商店时向客户端同步已保留的原价回购记录
func SyncShopBuybackOnce(s SessionBridge) {
	if s == nil || s.Player() == nil || s.BuybackSynced() {
		return
	}
	s.SetBuybackSynced(true)
	for _, entry := range s.Player().SnapshotShopBuyback() {
		sendBuybackItemSyncPacket(s, entry)
	}
}

func handleShopSellItem(s SessionBridge, npcID int32, instanceID int64, qty int32) {
	p := s.Player()
	if s == nil || p == nil {
		return
	}
	inv, slot, item, fromMaterial, ok := p.FindBagItemExact(instanceID)
	if !ok || item == nil {
		s.SyncCurrencyOnly()
		s.SendSystemNotice("出售失败：背包中未找到该物品。")
		return
	}

	isEquip := player.IsEquipmentItem(item)
	isStackable := !isEquip && !config.IsCraftedFeatherTemplateID(item.TemplateID) && (item.MaxStack <= 0 || item.MaxStack > 1)

	sellQty := int32(1)
	if isStackable {
		curCount := item.Count
		if curCount <= 0 {
			curCount = 1
		}
		if qty <= 0 || qty >= curCount {
			sellQty = curCount
		} else {
			sellQty = qty
		}
	}

	sellPrice := player.CalculateItemSellPrice(item, sellQty)
	useReserve := item.IsBind

	var soldItem *player.Item
	var remainingItem *player.Item

	inv.Lock()
	cur, exists := inv.Slots[slot]
	if !exists || cur == nil || (cur.InstanceID != instanceID && int32(cur.InstanceID) != int32(instanceID)) {
		inv.Unlock()
		s.SyncCurrencyOnly()
		s.SendSystemNotice("出售失败：背包中未找到该物品。")
		return
	}
	if isStackable && cur.Count > sellQty {
		cur.Count -= sellQty
		remainingItem = cur
		soldItem = player.CloneItem(cur, player.NextItemInstanceID(), sellQty)
	} else {
		delete(inv.Slots, slot)
		soldItem = cur
		if isStackable && soldItem.Count <= 0 {
			soldItem.Count = sellQty
		}
	}
	inv.Unlock()

	if remainingItem == nil {
		s.ClearRemovedItemRefs(soldItem.InstanceID)
	}

	if useReserve {
		p.AddReserveCoins(sellPrice)
	} else {
		p.AddSilver(sellPrice)
	}

	entry := p.RecordShopBuyback(soldItem, sellPrice, useReserve, fromMaterial)

	if remainingItem != nil {
		gridSlot := slot - 1
		if fromMaterial {
			gridSlot = player.MaterialBagGridSlotOffset + slot - 1
		}
		s.SendItemSync(remainingItem, 0, gridSlot)
	} else {
		s.SendInventoryRemove(soldItem.InstanceID)
	}

	sendBuybackItemSyncPacket(s, entry)
	s.SyncCurrencyOnly()
	_ = s.SavePlayer()

	currencyName := "银两"
	if useReserve {
		currencyName = "储备金"
	}
	if sellQty > 1 {
		s.SendSystemNotice(fmt.Sprintf("已出售【%s】x%d，获得%s +%d（可在商店回购页原价回购）", soldItem.Name, sellQty, currencyName, sellPrice))
	} else {
		s.SendSystemNotice(fmt.Sprintf("已出售【%s】，获得%s +%d（可在商店回购页原价回购）", soldItem.Name, currencyName, sellPrice))
	}
	log.Printf("[shop] 玩家 %s 出售物品: npc=%d item=%s (ID:%d) qty=%d bind=%v +%d %s",
		p.Name, npcID, soldItem.Name, soldItem.InstanceID, sellQty, useReserve, sellPrice, currencyName)
}

func handleShopBuybackItem(s SessionBridge, npcID int32, instanceID int64) {
	p := s.Player()
	if s == nil || p == nil {
		return
	}
	entry, ok := p.FindShopBuyback(instanceID)
	if !ok || entry == nil || entry.Item == nil {
		s.SendSystemNotice("回购失败：该物品已不在可回购列表中。")
		return
	}

	targetInv := p.Bag
	defaultCap := player.DefaultBagCapacity
	bagLabel := "随身背包"
	if entry.FromMaterial {
		targetInv = p.EnsureMaterialBag()
		defaultCap = player.DefaultMaterialCapacity
		bagLabel = "材料背包"
	}

	if !p.HasFreeSlot(targetInv, defaultCap) {
		sendBuybackItemSyncPacket(s, entry)
		msg := fmt.Sprintf("回购失败：%s空间不足，请先清理空位后再回购【%s】。", bagLabel, entry.Item.Name)
		s.SendSystemNotice(msg)
		s.SendFloatingNotice(msg)
		return
	}

	cost := entry.BuybackCost
	if cost <= 0 {
		cost = 1
	}

	currencyName := "银两"
	if entry.UseReserve {
		currencyName = "储备金"
		if !p.DeductReserveCoins(cost) {
			sendBuybackItemSyncPacket(s, entry)
			msg := fmt.Sprintf("回购失败：储备金不足！原价回购【%s】需要 %d 储备金，当前仅有 %d。", entry.Item.Name, cost, p.GetReserveCoins())
			s.SendSystemNotice(msg)
			s.SendFloatingNotice(msg)
			return
		}
	} else {
		if !p.DeductSilver(cost) {
			sendBuybackItemSyncPacket(s, entry)
			msg := fmt.Sprintf("回购失败：银两不足！原价回购【%s】需要 %d 银两，当前仅有 %d。", entry.Item.Name, cost, p.GetSilver())
			s.SendSystemNotice(msg)
			s.SendFloatingNotice(msg)
			return
		}
	}

	popped, poppedOK := p.PopShopBuyback(instanceID)
	if !poppedOK || popped == nil || popped.Item == nil {
		if entry.UseReserve {
			p.AddReserveCoins(cost)
		} else {
			p.AddSilver(cost)
		}
		s.SendSystemNotice("回购失败：该物品已不在可回购列表中。")
		return
	}

	slot, err := p.AddItemToInventory(targetInv, defaultCap, popped.Item)
	if err != nil {
		if entry.UseReserve {
			p.AddReserveCoins(cost)
		} else {
			p.AddSilver(cost)
		}
		restored := p.RecordShopBuyback(popped.Item, popped.BuybackCost, popped.UseReserve, popped.FromMaterial)
		sendBuybackItemSyncPacket(s, restored)
		s.SendSystemNotice("回购失败：" + err.Error())
		return
	}

	gridSlot := slot - 1
	if popped.FromMaterial {
		gridSlot = player.MaterialBagGridSlotOffset + slot - 1
	}
	s.SendItemSync(popped.Item, 0, gridSlot)
	s.SyncCurrencyOnly()
	_ = s.SavePlayer()

	msg := fmt.Sprintf("已原价回购【%s】，消耗%s %d", popped.Item.Name, currencyName, cost)
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
	log.Printf("[shop] 玩家 %s 原价回购: npc=%d item=%s (ID:%d) -%d %s",
		p.Name, npcID, popped.Item.Name, popped.Item.InstanceID, cost, currencyName)
}
