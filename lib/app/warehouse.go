package app

import (
	"fmt"
	"log"
	"sort"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

var _ npc.WarehouseBridge = (*GameSession)(nil)

const (
	warehouseFormID        int32 = 4
	warehouseOpenSubCmd    int16 = 186
	warehouseMetaSubCmd    int16 = 45
	StorageSlotTag         int8  = -50
	DefaultStorageRows     int16 = 2
	StorageSlotsPerRow     int16 = 9
	DefaultStorageCapacity int16 = DefaultStorageRows * StorageSlotsPerRow
	MaxStorageExpandCount  int8  = 8
)

var warehouseExpandCrystalCosts = [8]int32{20, 50, 90, 120, 150, 190, 240, 300}

func clampStorageExpandCount(expandCount int8) int8 {
	if expandCount < 0 {
		return 0
	}
	if expandCount > MaxStorageExpandCount {
		return MaxStorageExpandCount
	}
	return expandCount
}

func storageCapacityForExpandCount(expandCount int8) int16 {
	return StorageSlotsPerRow * (DefaultStorageRows + int16(clampStorageExpandCount(expandCount)))
}

func (p *Player) expectedStorageCapacity() int16 {
	if p == nil {
		return DefaultStorageCapacity
	}
	return storageCapacityForExpandCount(p.StorageExpandCount)
}

// EnsureStorage 初始化随身仓库并按扩容次数与已有槽位对齐容量
func (p *Player) EnsureStorage() *Inventory {
	if p == nil {
		return nil
	}
	if p.Storage == nil {
		p.Storage = NewInventory("随身仓库", p.expectedStorageCapacity())
	}
	p.Storage.mu.Lock()
	if p.Storage.Slots == nil {
		p.Storage.Slots = make(map[int16]*Item)
	}
	var maxSlot int16
	for slot, it := range p.Storage.Slots {
		if it != nil && slot > maxSlot {
			maxSlot = slot
		}
	}
	expandCount := clampStorageExpandCount(p.StorageExpandCount)
	for maxSlot > storageCapacityForExpandCount(expandCount) && expandCount < MaxStorageExpandCount {
		expandCount++
	}
	p.StorageExpandCount = expandCount
	p.Storage.Capacity = storageCapacityForExpandCount(expandCount)
	p.Storage.mu.Unlock()
	return p.Storage
}

func isMaterialBagItem(item *Item) bool {
	return item != nil && item.Type != ItemTypeEquip && item.Slot == EquipSlotNone && config.IsMaterialTemplateID(item.TemplateID)
}

func findLowestFreeSlot(inv *Inventory, capacity int16) (int16, bool) {
	if inv == nil || capacity <= 0 {
		return 0, false
	}
	for slot := int16(1); slot <= capacity; slot++ {
		if it, ok := inv.Slots[slot]; !ok || it == nil {
			return slot, true
		}
	}
	return 0, false
}

func findItemInInventoryLocked(inv *Inventory, instanceID int64) (*Item, int16, bool) {
	if inv == nil || instanceID <= 0 {
		return nil, 0, false
	}
	for slot, it := range inv.Slots {
		if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
			return it, slot, true
		}
	}
	return nil, 0, false
}

func mergeOrPlaceIntoInventoryLocked(dstInv *Inventory, dstCap int16, gridOffset int16, dstName string, item *Item) (synced []ConsumableSlotSync, primarySlot int16, err error) {
	if dstInv == nil || item == nil {
		return nil, 0, fmt.Errorf("%s尚未就绪", dstName)
	}
	if dstInv.Slots == nil {
		dstInv.Slots = make(map[int16]*Item)
	}
	capacity := dstInv.Capacity
	if capacity <= 0 {
		capacity = dstCap
	}

	if isStackableItem(item) {
		if item.Count <= 0 {
			item.Count = 1
		}
		maxStack := effectiveMaxStack(item)
		normID := normalizeStackTemplateID(item.TemplateID)

		var partialSlots []int16
		var partialRoom int64
		for slot := int16(1); slot <= capacity; slot++ {
			existing := dstInv.Slots[slot]
			if existing == nil || !isStackableItem(existing) || existing.IsBind != item.IsBind {
				continue
			}
			if normalizeStackTemplateID(existing.TemplateID) != normID {
				continue
			}
			exMax := effectiveMaxStack(existing)
			if existing.Count < exMax {
				partialSlots = append(partialSlots, slot)
				partialRoom += int64(exMax - existing.Count)
			}
		}

		freeSlot, hasFree := findLowestFreeSlot(dstInv, capacity)
		if partialRoom < int64(item.Count) && !hasFree {
			return nil, 0, fmt.Errorf("%s空间已满，无法容纳更多物品", dstName)
		}

		remain := item.Count
		for _, slot := range partialSlots {
			if remain <= 0 {
				break
			}
			existing := dstInv.Slots[slot]
			exMax := effectiveMaxStack(existing)
			existing.MaxStack = exMax
			add := exMax - existing.Count
			if add > remain {
				add = remain
			}
			existing.Count += add
			remain -= add
			if primarySlot == 0 {
				primarySlot = slot
			}
			synced = append(synced, ConsumableSlotSync{
				Item:     existing,
				GridSlot: gridOffset + slot - 1,
			})
		}

		if remain > 0 {
			item.Count = remain
			item.MaxStack = maxStack
			dstInv.Slots[freeSlot] = item
			if primarySlot == 0 {
				primarySlot = freeSlot
			}
			synced = append(synced, ConsumableSlotSync{
				Item:     item,
				GridSlot: gridOffset + freeSlot - 1,
			})
		}
		return synced, primarySlot, nil
	}

	freeSlot, hasFree := findLowestFreeSlot(dstInv, capacity)
	if !hasFree {
		return nil, 0, fmt.Errorf("%s空间已满，无法容纳更多物品", dstName)
	}
	dstInv.Slots[freeSlot] = item
	return []ConsumableSlotSync{{Item: item, GridSlot: gridOffset + freeSlot - 1}}, freeSlot, nil
}

// DepositItemToStorageWithSync 将背包或材料背包物品存入仓库（同类可堆叠自动合并）
func (p *Player) DepositItemToStorageWithSync(instanceID int64) (item *Item, synced []ConsumableSlotSync, storageSlot int16, fromMaterialBag bool, oldBagSlot int16, err error) {
	if p == nil || instanceID <= 0 {
		return nil, nil, 0, false, 0, fmt.Errorf("未找到要存入的物品")
	}

	var srcInv *Inventory
	if p.Bag != nil {
		p.Bag.mu.Lock()
		if it, slot, ok := findItemInInventoryLocked(p.Bag, instanceID); ok {
			item = it
			oldBagSlot = slot
			srcInv = p.Bag
		} else {
			p.Bag.mu.Unlock()
		}
	}
	if srcInv == nil && p.MaterialBag != nil {
		p.MaterialBag.mu.Lock()
		if it, slot, ok := findItemInInventoryLocked(p.MaterialBag, instanceID); ok {
			item = it
			oldBagSlot = slot
			fromMaterialBag = true
			srcInv = p.MaterialBag
		} else {
			p.MaterialBag.mu.Unlock()
		}
	}
	if srcInv == nil || item == nil {
		return nil, nil, 0, false, 0, fmt.Errorf("背包中未找到该物品")
	}
	defer srcInv.mu.Unlock()

	storage := p.EnsureStorage()
	storage.mu.Lock()
	defer storage.mu.Unlock()

	synced, storageSlot, err = mergeOrPlaceIntoInventoryLocked(storage, storage.Capacity, 0, "仓库", item)
	if err != nil {
		return item, nil, 0, fromMaterialBag, oldBagSlot, fmt.Errorf("仓库空间已满，无法存放")
	}

	delete(srcInv.Slots, oldBagSlot)
	return item, synced, storageSlot, fromMaterialBag, oldBagSlot, nil
}

// DepositItemToStorage 将背包或材料背包物品存入仓库
func (p *Player) DepositItemToStorage(instanceID int64) (item *Item, storageSlot int16, fromMaterialBag bool, oldBagSlot int16, err error) {
	item, _, storageSlot, fromMaterialBag, oldBagSlot, err = p.DepositItemToStorageWithSync(instanceID)
	return item, storageSlot, fromMaterialBag, oldBagSlot, err
}

// WithdrawItemFromStorageWithSync 从仓库取出物品放回背包或材料背包（同类可堆叠自动合并）
func (p *Player) WithdrawItemFromStorageWithSync(instanceID int64) (item *Item, synced []ConsumableSlotSync, toMaterialBag bool, bagSlot int16, oldStorageSlot int16, err error) {
	if p == nil || instanceID <= 0 {
		return nil, nil, false, 0, 0, fmt.Errorf("未找到要提取的物品")
	}

	storage := p.EnsureStorage()
	storage.mu.Lock()
	defer storage.mu.Unlock()

	it, slot, ok := findItemInInventoryLocked(storage, instanceID)
	if !ok || it == nil {
		return nil, nil, false, 0, 0, fmt.Errorf("仓库中未找到该物品")
	}
	item = it
	oldStorageSlot = slot

	var dstInv *Inventory
	var dstCap int16
	var gridOffset int16
	var bagName string
	if isMaterialBagItem(item) {
		toMaterialBag = true
		dstInv = p.EnsureMaterialBag()
		dstCap = p.expectedMaterialBagCapacity()
		gridOffset = MaterialBagGridSlotOffset
		bagName = "材料背包"
	} else {
		dstInv = p.Bag
		bagName = "随身背包"
		if dstInv != nil {
			dstCap = dstInv.Capacity
			if dstCap <= 0 {
				dstCap = DefaultBagCapacity
			}
		}
	}
	if dstInv == nil {
		return item, nil, toMaterialBag, 0, oldStorageSlot, fmt.Errorf("目标背包未就绪，无法提取")
	}

	dstInv.mu.Lock()
	defer dstInv.mu.Unlock()

	synced, bagSlot, err = mergeOrPlaceIntoInventoryLocked(dstInv, dstCap, gridOffset, bagName, item)
	if err != nil {
		return item, nil, toMaterialBag, 0, oldStorageSlot, fmt.Errorf("%s空间不足，无法提取", bagName)
	}

	delete(storage.Slots, oldStorageSlot)
	return item, synced, toMaterialBag, bagSlot, oldStorageSlot, nil
}

// WithdrawItemFromStorage 从仓库取出物品放回背包或材料背包
func (p *Player) WithdrawItemFromStorage(instanceID int64) (item *Item, toMaterialBag bool, bagSlot int16, oldStorageSlot int16, err error) {
	item, _, toMaterialBag, bagSlot, oldStorageSlot, err = p.WithdrawItemFromStorageWithSync(instanceID)
	return item, toMaterialBag, bagSlot, oldStorageSlot, err
}

// DepositSilverToStorage 存入银两到仓库
func (p *Player) DepositSilverToStorage(amount int64) error {
	if p == nil {
		return fmt.Errorf("角色尚未就绪")
	}
	if amount <= 0 {
		return fmt.Errorf("请输入大于 0 的银两数量")
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.Wealth.SilverCoins < amount {
		return fmt.Errorf("背包银两不足，当前仅有 %d 银两", p.Wealth.SilverCoins)
	}
	p.Wealth.SilverCoins -= amount
	p.Wealth.StorageSilver += amount
	return nil
}

// WithdrawSilverFromStorage 从仓库取出银两
func (p *Player) WithdrawSilverFromStorage(amount int64) error {
	if p == nil {
		return fmt.Errorf("角色尚未就绪")
	}
	if amount <= 0 {
		return fmt.Errorf("请输入大于 0 的银两数量")
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.Wealth.StorageSilver < amount {
		return fmt.Errorf("仓库银两不足，当前仅有 %d 银两", p.Wealth.StorageSilver)
	}
	p.Wealth.StorageSilver -= amount
	p.Wealth.SilverCoins += amount
	return nil
}

// ExpandStorage 扣仙晶扩容仓库
func (p *Player) ExpandStorage() (cost int32, newCapacity int16, err error) {
	if p == nil {
		return 0, 0, fmt.Errorf("角色尚未就绪")
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	expandCount := clampStorageExpandCount(p.StorageExpandCount)
	if expandCount >= MaxStorageExpandCount {
		return 0, storageCapacityForExpandCount(expandCount), fmt.Errorf("你的仓库扩容已经到达上限")
	}

	cost = warehouseExpandCrystalCosts[expandCount]
	if p.Wealth.ImmortalCrystals < cost {
		return cost, storageCapacityForExpandCount(expandCount), fmt.Errorf("仙晶不足，本次扩容需要 %d 仙晶，当前仅有 %d 仙晶", cost, p.Wealth.ImmortalCrystals)
	}

	p.Wealth.ImmortalCrystals -= cost
	p.StorageExpandCount = expandCount + 1
	newCapacity = storageCapacityForExpandCount(p.StorageExpandCount)
	if p.Storage == nil {
		p.Storage = NewInventory("随身仓库", newCapacity)
	} else {
		p.Storage.mu.Lock()
		if p.Storage.Slots == nil {
			p.Storage.Slots = make(map[int16]*Item)
		}
		p.Storage.Capacity = newCapacity
		p.Storage.mu.Unlock()
	}
	return cost, newCapacity, nil
}

// OrganizeStorageWithResult 整理仓库物品，合并同类堆叠并靠后排列
func (p *Player) OrganizeStorageWithResult() OrganizeInventoryResult {
	if p == nil {
		return OrganizeInventoryResult{}
	}
	return organizeInventoryToEndWithMerge(p.EnsureStorage(), p.expectedStorageCapacity(), 0)
}

// OrganizeStorage 整理仓库物品并靠后排列
func (p *Player) OrganizeStorage() []ConsumableSlotSync {
	return p.OrganizeStorageWithResult().Synced
}

// OpenWarehouseMenu 发送仓库管家 Form 6 对话菜单
func (s *GameSession) OpenWarehouseMenu(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	s.synthUI.pendingDialog = synthDialogNone
	s.synthUI.pendingBatchConsumableID = 0
	s.yunyouUI.reset()
	s.wingExpertUI.pendingDialog = wingExpertDialogNone
	s.equipCraftUI.pendingDialog = equipCraftDialogNone
	s.equipAppendUI.clearPendingDialog()
	s.forgeUI.pendingDialog = forgeDialogNone
	s.clearSilverFallbackConfirm()
	s.warehouseUI.menuOpen = true
	s.warehouseUI.npcID = npcID

	s.sendTaskDialogPacket(0, 0, 1, "在我这里存放东西是最安全的！")
	s.sendTaskDialogPacket(0, 1, 2, "我要打开仓库。")
	s.sendTaskDialogPacket(0, 2, 2, "再见。")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) handleWarehouseDialog(idxTask int8) {
	if s == nil || s.player == nil {
		return
	}
	s.warehouseUI.reset()
	if idxTask == 1 {
		s.openNativeWarehouseForm()
	}
}

func (s *GameSession) sendWarehouseMetaPacket() {
	if s == nil || s.player == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpWarehouseMeta)
	pkt.AddShort(warehouseMetaSubCmd)
	pkt.AddInt(int32(clampStorageExpandCount(s.player.StorageExpandCount)))
	pkt.AddByte(1)
	pkt.AddByte(1)
	_ = s.SendPacket(pkt)
}

func (s *GameSession) sendWarehouseWealthSync() {
	if s == nil || s.player == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpPlayerWealth)
	pkt.AddByte(0)
	pkt.AddInt(s.player.CharID)
	pkt.AddInt(5)
	pkt.AddInt(15)
	pkt.AddInt(clampNonNegativeInt64ToInt32(s.player.Wealth.SilverCoins))
	pkt.AddInt(16)
	pkt.AddInt(clampNonNegativeInt64ToInt32(s.player.Wealth.StorageSilver))
	pkt.AddInt(17)
	pkt.AddInt(clampNonNegativeInt64ToInt32(int64(s.player.Wealth.ImmortalCrystals)))
	pkt.AddInt(40)
	pkt.AddInt(clampNonNegativeInt64ToInt32(s.player.Wealth.ReserveCoins))
	pkt.AddInt(45)
	pkt.AddInt(int32(clampStorageExpandCount(s.player.StorageExpandCount)))
	_ = s.SendPacket(pkt)
}

func (s *GameSession) openNativeWarehouseForm() {
	if s == nil || s.player == nil {
		return
	}
	storage := s.player.EnsureStorage()

	openPkt := protocol.NewPacket(protocol.OpCameraAnchor)
	openPkt.AddInt(0)
	openPkt.AddInt(0)
	openPkt.AddShort(0)
	openPkt.AddShort(0)
	openPkt.AddShort(0)
	openPkt.AddInt(warehouseFormID)
	openPkt.AddShort(warehouseOpenSubCmd)
	_ = s.SendPacket(openPkt)

	s.sendWarehouseMetaPacket()
	s.sendWarehouseWealthSync()

	storage.mu.RLock()
	slots := make([]int16, 0, len(storage.Slots))
	for slotIdx, item := range storage.Slots {
		if item != nil {
			slots = append(slots, slotIdx)
		}
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })
	for _, slotIdx := range slots {
		s.sendItemSyncPacket(storage.Slots[slotIdx], StorageSlotTag, slotIdx-1)
	}
	storage.mu.RUnlock()
}

func (s *GameSession) handleWarehouseDepositItem(instanceID int64) {
	if s == nil || s.player == nil {
		return
	}
	item, synced, storageSlot, fromMat, oldBagSlot, err := s.player.DepositItemToStorageWithSync(instanceID)
	if err != nil {
		if item != nil && oldBagSlot > 0 {
			gridSlot := oldBagSlot - 1
			if fromMat {
				gridSlot = MaterialBagGridSlotOffset + oldBagSlot - 1
			}
			s.sendItemSyncPacket(item, 0, gridSlot)
		}
		s.SendSystemNotice(err.Error())
		s.SendFloatingNotice(err.Error())
		return
	}

	for _, entry := range synced {
		if entry.Item != nil {
			s.sendItemSyncPacket(entry.Item, StorageSlotTag, entry.GridSlot)
		}
	}
	_ = s.SavePlayer()
	log.Printf("[warehouse] 玩家 %s 存物品: %s (ID:%d) -> slot %d", s.player.Name, item.Name, item.InstanceID, storageSlot)
}

func (s *GameSession) handleWarehouseWithdrawItem(instanceID int64) {
	if s == nil || s.player == nil {
		return
	}
	item, synced, _, bagSlot, oldStorageSlot, err := s.player.WithdrawItemFromStorageWithSync(instanceID)
	if err != nil {
		if item != nil && oldStorageSlot > 0 {
			s.sendItemSyncPacket(item, StorageSlotTag, oldStorageSlot-1)
		}
		s.SendSystemNotice(err.Error())
		s.SendFloatingNotice(err.Error())
		return
	}

	for _, entry := range synced {
		if entry.Item != nil {
			s.sendItemSyncPacket(entry.Item, 0, entry.GridSlot)
		}
	}
	_ = s.SavePlayer()
	log.Printf("[warehouse] 玩家 %s 取物品: %s (ID:%d) -> slot %d", s.player.Name, item.Name, item.InstanceID, bagSlot)
}

func (s *GameSession) handleWarehouseDepositSilver(amount int64) {
	if s == nil || s.player == nil {
		return
	}
	if err := s.player.DepositSilverToStorage(amount); err != nil {
		s.SendSystemNotice(err.Error())
		s.SendFloatingNotice(err.Error())
		return
	}
	s.sendWarehouseWealthSync()
	_ = s.SavePlayer()
	s.SendFloatingNotice(fmt.Sprintf("已存入 %d 银两到仓库", amount))
}

func (s *GameSession) handleWarehouseWithdrawSilver(amount int64) {
	if s == nil || s.player == nil {
		return
	}
	if err := s.player.WithdrawSilverFromStorage(amount); err != nil {
		s.SendSystemNotice(err.Error())
		s.SendFloatingNotice(err.Error())
		return
	}
	s.sendWarehouseWealthSync()
	_ = s.SavePlayer()
	s.SendFloatingNotice(fmt.Sprintf("已从仓库取出 %d 银两", amount))
}

func (s *GameSession) handleWarehouseExpand() {
	if s == nil || s.player == nil {
		return
	}
	cost, newCap, err := s.player.ExpandStorage()
	s.sendWarehouseWealthSync()
	if err != nil {
		s.SendSystemNotice(err.Error())
		s.SendFloatingNotice(err.Error())
		return
	}

	s.sendWarehouseMetaPacket()
	_ = s.SavePlayer()
	msg := fmt.Sprintf("仓库扩容成功！消耗 %d 仙晶，当前容量 %d 格。", cost, newCap)
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
	log.Printf("[warehouse] 玩家 %s 扩容仓库: cost=%d cap=%d", s.player.Name, cost, newCap)
}

func (s *GameSession) handleWarehouseOrganize() {
	if s == nil || s.player == nil {
		return
	}
	res := s.player.OrganizeStorageWithResult()
	_ = s.SavePlayer()

	if len(res.RemovedIDs) > 0 {
		// 个人仓库客户端不会通过 SubCmd 3 删除本地仓库项，发生合并删减时重开 Form 4 刷新全量仓库列表
		s.openNativeWarehouseForm()
		log.Printf("[warehouse] 玩家 %s 整理仓库 count=%d merged_removed=%d", s.player.Name, len(res.Synced), len(res.RemovedIDs))
		return
	}

	for _, entry := range res.Synced {
		if entry.Item == nil {
			continue
		}
		if res.UpdatedIDs[entry.Item.InstanceID] {
			s.sendItemSyncPacket(entry.Item, StorageSlotTag, entry.GridSlot)
		}
		rspPkt := protocol.NewPacket(protocol.OpInventoryAction)
		rspPkt.AddShort(138)
		rspPkt.AddInt(int32(entry.Item.InstanceID))
		rspPkt.AddShort(entry.GridSlot)
		_ = s.SendPacket(rspPkt)
	}
	log.Printf("[warehouse] 玩家 %s 整理仓库 count=%d", s.player.Name, len(res.Synced))
}
