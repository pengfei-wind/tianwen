package player

import (
	"fmt"

	"tw_wind/config"
)

// Lock/Unlock/RLock/RUnlock 提供跨包安全的玩家读写锁访问
func (p *Player) Lock()    { p.mu.Lock() }
func (p *Player) Unlock()  { p.mu.Unlock() }
func (p *Player) RLock()   { p.mu.RLock() }
func (p *Player) RUnlock() { p.mu.RUnlock() }

// NeedsPersistenceFlush 返回角色是否包含待强制落盘的修复或迁移数据
func (p *Player) NeedsPersistenceFlush() bool {
	if p == nil {
		return false
	}
	return p.needsPersistenceFlush
}

// ClearPersistenceFlush 清除待强制落盘标记
func (p *Player) ClearPersistenceFlush() {
	if p == nil {
		return
	}
	p.needsPersistenceFlush = false
}

// Lock/Unlock/RLock/RUnlock 提供跨包安全的容器读写锁访问
func (inv *Inventory) Lock()    { inv.mu.Lock() }
func (inv *Inventory) Unlock()  { inv.mu.Unlock() }
func (inv *Inventory) RLock()   { inv.mu.RLock() }
func (inv *Inventory) RUnlock() { inv.mu.RUnlock() }

// ClampStorageExpandCount 裁剪仓库扩容次数至合法范围
func ClampStorageExpandCount(expandCount int8) int8 {
	if expandCount < 0 {
		return 0
	}
	if expandCount > MaxStorageExpandCount {
		return MaxStorageExpandCount
	}
	return expandCount
}

func storageCapacityForExpandCount(expandCount int8) int16 {
	return StorageSlotsPerRow * (DefaultStorageRows + int16(ClampStorageExpandCount(expandCount)))
}

// ExpectedStorageCapacity 返回角色当前扩容次数对应的仓库容量
func (p *Player) ExpectedStorageCapacity() int16 {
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
		p.Storage = NewInventory("随身仓库", p.ExpectedStorageCapacity())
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
	expandCount := ClampStorageExpandCount(p.StorageExpandCount)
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

	if IsStackableItem(item) {
		if item.Count <= 0 {
			item.Count = 1
		}
		maxStack := EffectiveMaxStack(item)
		normID := NormalizeStackTemplateID(item.TemplateID)

		var partialSlots []int16
		var partialRoom int64
		for slot := int16(1); slot <= capacity; slot++ {
			existing := dstInv.Slots[slot]
			if existing == nil || !IsStackableItem(existing) || existing.IsBind != item.IsBind {
				continue
			}
			if NormalizeStackTemplateID(existing.TemplateID) != normID {
				continue
			}
			exMax := EffectiveMaxStack(existing)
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
			exMax := EffectiveMaxStack(existing)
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
		dstCap = p.ExpectedMaterialBagCapacity()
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

	expandCount := ClampStorageExpandCount(p.StorageExpandCount)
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
	return organizeInventoryToEndWithMerge(p.EnsureStorage(), p.ExpectedStorageCapacity(), 0)
}

// OrganizeStorage 整理仓库物品并靠后排列
func (p *Player) OrganizeStorage() []ConsumableSlotSync {
	return p.OrganizeStorageWithResult().Synced
}

func containsCharID(list []int32, charID int32) bool {
	for _, id := range list {
		if id == charID {
			return true
		}
	}
	return false
}

// HasFriend 判断角色是否已将目标加入正式好友列表
func (p *Player) HasFriend(charID int32) bool {
	if p == nil || charID <= 0 {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return containsCharID(p.Social.Friends, charID)
}

// HasBlocked 判断角色是否已将目标加入黑名单
func (p *Player) HasBlocked(charID int32) bool {
	if p == nil || charID <= 0 {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return containsCharID(p.Social.Blacklist, charID)
}

// GetFriendIntimacy 读取与指定好友的好友度
func (p *Player) GetFriendIntimacy(charID int32) int32 {
	if p == nil || charID <= 0 {
		return 0
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.Social.FriendIntimacy == nil {
		return 0
	}
	return p.Social.FriendIntimacy[charID]
}

// AddFriendEntry 添加正式好友并清理同 ID 的黑名单占位
func (p *Player) AddFriendEntry(charID int32) bool {
	if p == nil || charID <= 0 || charID == p.CharID {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if containsCharID(p.Social.Friends, charID) {
		return false
	}
	p.Social.Friends = append(p.Social.Friends, charID)
	if p.Social.FriendIntimacy == nil {
		p.Social.FriendIntimacy = make(map[int32]int32)
	}
	if _, ok := p.Social.FriendIntimacy[charID]; !ok {
		p.Social.FriendIntimacy[charID] = 0
	}
	return true
}

// RemoveFriendEntry 从正式好友列表移除目标并清除好友度记录
func (p *Player) RemoveFriendEntry(charID int32) bool {
	if p == nil || charID <= 0 {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !containsCharID(p.Social.Friends, charID) {
		return false
	}
	filtered := make([]int32, 0, len(p.Social.Friends))
	for _, id := range p.Social.Friends {
		if id != charID {
			filtered = append(filtered, id)
		}
	}
	p.Social.Friends = filtered
	if p.Social.FriendIntimacy != nil {
		delete(p.Social.FriendIntimacy, charID)
	}
	return true
}

// AddBlacklistEntry 将目标加入黑名单，若已存在则返回 false
func (p *Player) AddBlacklistEntry(charID int32) bool {
	if p == nil || charID <= 0 || charID == p.CharID {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if containsCharID(p.Social.Blacklist, charID) {
		return false
	}
	p.Social.Blacklist = append(p.Social.Blacklist, charID)
	return true
}

// RemoveBlacklistEntry 将目标移出黑名单
func (p *Player) RemoveBlacklistEntry(charID int32) bool {
	if p == nil || charID <= 0 {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !containsCharID(p.Social.Blacklist, charID) {
		return false
	}
	filtered := make([]int32, 0, len(p.Social.Blacklist))
	for _, id := range p.Social.Blacklist {
		if id != charID {
			filtered = append(filtered, id)
		}
	}
	p.Social.Blacklist = filtered
	return true
}

// AddFriendIntimacy 增加与正式好友的好友度，结果裁剪在 MaxFriendIntimacy 内
func (p *Player) AddFriendIntimacy(charID int32, delta int32) (int32, bool) {
	if p == nil || charID <= 0 || delta <= 0 {
		return 0, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !containsCharID(p.Social.Friends, charID) {
		return 0, false
	}
	if p.Social.FriendIntimacy == nil {
		p.Social.FriendIntimacy = make(map[int32]int32)
	}
	cur := p.Social.FriendIntimacy[charID]
	next := cur + delta
	if next > MaxFriendIntimacy {
		next = MaxFriendIntimacy
	}
	p.Social.FriendIntimacy[charID] = next
	return next, next != cur
}
