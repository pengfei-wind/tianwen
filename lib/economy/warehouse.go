package economy

import (
	"fmt"
	"log"
	"sort"

	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
)

const (
	warehouseFormID     int32 = 4
	warehouseOpenSubCmd int16 = 186
	warehouseMetaSubCmd int16 = 45
)

// OpenWarehouseMenu 发送仓库管家 Form 6 对话菜单
func OpenWarehouseMenu(s SessionBridge, npcID int32) {
	if s == nil || s.Player() == nil {
		return
	}
	s.ClearOtherPendingDialogs()
	st := s.WarehouseState()
	st.MenuOpen = true
	st.NPCID = npcID

	s.SendTaskDialog(0, 0, 1, "在我这里存放东西是最安全的！")
	s.SendTaskDialog(0, 1, 2, "我要打开仓库。")
	s.SendTaskDialog(0, 2, 2, "再见。")
	s.SendTaskDialog(0, 0, 100, "")
}

// HandleWarehouseDialog 处理仓库管家对话菜单点击
func HandleWarehouseDialog(s SessionBridge, idxTask int8) {
	if s == nil || s.Player() == nil {
		return
	}
	s.WarehouseState().Reset()
	if idxTask == 1 {
		OpenNativeWarehouseForm(s)
	}
}

func sendWarehouseMetaPacket(s SessionBridge) {
	p := s.Player()
	if s == nil || p == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpWarehouseMeta)
	pkt.AddShort(warehouseMetaSubCmd)
	pkt.AddInt(int32(player.ClampStorageExpandCount(p.StorageExpandCount)))
	pkt.AddByte(1)
	pkt.AddByte(1)
	_ = s.SendPacket(pkt)
}

func sendWarehouseWealthSync(s SessionBridge) {
	p := s.Player()
	if s == nil || p == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpPlayerWealth)
	pkt.AddByte(0)
	pkt.AddInt(p.CharID)
	pkt.AddInt(5)
	pkt.AddInt(15)
	pkt.AddInt(clampNonNegativeInt64ToInt32(p.Wealth.SilverCoins))
	pkt.AddInt(16)
	pkt.AddInt(clampNonNegativeInt64ToInt32(p.Wealth.StorageSilver))
	pkt.AddInt(17)
	pkt.AddInt(clampNonNegativeInt64ToInt32(int64(p.Wealth.ImmortalCrystals)))
	pkt.AddInt(40)
	pkt.AddInt(clampNonNegativeInt64ToInt32(p.Wealth.ReserveCoins))
	pkt.AddInt(45)
	pkt.AddInt(int32(player.ClampStorageExpandCount(p.StorageExpandCount)))
	_ = s.SendPacket(pkt)
}

// OpenNativeWarehouseForm 打开客户端原生随身仓库（Form 4）并下发全部仓库物品与银两
func OpenNativeWarehouseForm(s SessionBridge) {
	p := s.Player()
	if s == nil || p == nil {
		return
	}
	storage := p.EnsureStorage()

	s.SendOpenNativeForm(warehouseFormID, 0, warehouseOpenSubCmd)

	sendWarehouseMetaPacket(s)
	sendWarehouseWealthSync(s)

	storage.RLock()
	slots := make([]int16, 0, len(storage.Slots))
	for slotIdx, item := range storage.Slots {
		if item != nil {
			slots = append(slots, slotIdx)
		}
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })
	for _, slotIdx := range slots {
		s.SendItemSync(storage.Slots[slotIdx], player.StorageSlotTag, slotIdx-1)
	}
	storage.RUnlock()
}

// HandleWarehouseDepositItem 处理物品存入仓库
func HandleWarehouseDepositItem(s SessionBridge, instanceID int64) {
	p := s.Player()
	if s == nil || p == nil {
		return
	}
	item, synced, storageSlot, fromMat, oldBagSlot, err := p.DepositItemToStorageWithSync(instanceID)
	if err != nil {
		if item != nil && oldBagSlot > 0 {
			gridSlot := oldBagSlot - 1
			if fromMat {
				gridSlot = player.MaterialBagGridSlotOffset + oldBagSlot - 1
			}
			s.SendItemSync(item, 0, gridSlot)
		}
		s.SendSystemNotice(err.Error())
		s.SendFloatingNotice(err.Error())
		return
	}

	for _, entry := range synced {
		if entry.Item != nil {
			s.SendItemSync(entry.Item, player.StorageSlotTag, entry.GridSlot)
		}
	}
	_ = s.SavePlayer()
	log.Printf("[warehouse] 玩家 %s 存物品: %s (ID:%d) -> slot %d", p.Name, item.Name, item.InstanceID, storageSlot)
}

// HandleWarehouseWithdrawItem 处理从仓库提取物品
func HandleWarehouseWithdrawItem(s SessionBridge, instanceID int64) {
	p := s.Player()
	if s == nil || p == nil {
		return
	}
	item, synced, _, bagSlot, oldStorageSlot, err := p.WithdrawItemFromStorageWithSync(instanceID)
	if err != nil {
		if item != nil && oldStorageSlot > 0 {
			s.SendItemSync(item, player.StorageSlotTag, oldStorageSlot-1)
		}
		s.SendSystemNotice(err.Error())
		s.SendFloatingNotice(err.Error())
		return
	}

	for _, entry := range synced {
		if entry.Item != nil {
			s.SendItemSync(entry.Item, 0, entry.GridSlot)
		}
	}
	_ = s.SavePlayer()
	log.Printf("[warehouse] 玩家 %s 取物品: %s (ID:%d) -> slot %d", p.Name, item.Name, item.InstanceID, bagSlot)
}

// HandleWarehouseDepositSilver 处理存入银两至仓库
func HandleWarehouseDepositSilver(s SessionBridge, amount int64) {
	p := s.Player()
	if s == nil || p == nil {
		return
	}
	if err := p.DepositSilverToStorage(amount); err != nil {
		s.SendSystemNotice(err.Error())
		s.SendFloatingNotice(err.Error())
		return
	}
	sendWarehouseWealthSync(s)
	_ = s.SavePlayer()
	s.SendFloatingNotice(fmt.Sprintf("已存入 %d 银两到仓库", amount))
}

// HandleWarehouseWithdrawSilver 处理从仓库取出银两
func HandleWarehouseWithdrawSilver(s SessionBridge, amount int64) {
	p := s.Player()
	if s == nil || p == nil {
		return
	}
	if err := p.WithdrawSilverFromStorage(amount); err != nil {
		s.SendSystemNotice(err.Error())
		s.SendFloatingNotice(err.Error())
		return
	}
	sendWarehouseWealthSync(s)
	_ = s.SavePlayer()
	s.SendFloatingNotice(fmt.Sprintf("已从仓库取出 %d 银两", amount))
}

// HandleWarehouseExpand 处理仓库扩容请求
func HandleWarehouseExpand(s SessionBridge) {
	p := s.Player()
	if s == nil || p == nil {
		return
	}
	cost, newCap, err := p.ExpandStorage()
	sendWarehouseWealthSync(s)
	if err != nil {
		s.SendSystemNotice(err.Error())
		s.SendFloatingNotice(err.Error())
		return
	}

	sendWarehouseMetaPacket(s)
	_ = s.SavePlayer()
	msg := fmt.Sprintf("仓库扩容成功！消耗 %d 仙晶，当前容量 %d 格。", cost, newCap)
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
	log.Printf("[warehouse] 玩家 %s 扩容仓库: cost=%d cap=%d", p.Name, cost, newCap)
}

// HandleWarehouseOrganize 处理仓库一键整理与同类合并
func HandleWarehouseOrganize(s SessionBridge) {
	p := s.Player()
	if s == nil || p == nil {
		return
	}
	res := p.OrganizeStorageWithResult()
	_ = s.SavePlayer()

	if len(res.RemovedIDs) > 0 {
		// 个人仓库客户端不会通过 SubCmd 3 删除本地仓库项，发生合并删减时重开 Form 4 刷新全量仓库列表
		OpenNativeWarehouseForm(s)
		log.Printf("[warehouse] 玩家 %s 整理仓库 count=%d merged_removed=%d", p.Name, len(res.Synced), len(res.RemovedIDs))
		return
	}

	for _, entry := range res.Synced {
		if entry.Item == nil {
			continue
		}
		if res.UpdatedIDs[entry.Item.InstanceID] {
			s.SendItemSync(entry.Item, player.StorageSlotTag, entry.GridSlot)
		}
		rspPkt := protocol.NewPacket(protocol.OpInventoryAction)
		rspPkt.AddShort(138)
		rspPkt.AddInt(int32(entry.Item.InstanceID))
		rspPkt.AddShort(entry.GridSlot)
		_ = s.SendPacket(rspPkt)
	}
	log.Printf("[warehouse] 玩家 %s 整理仓库 count=%d", p.Name, len(res.Synced))
}
