package app

import (
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

// ShopSilverConfirmDialogID 商店储备金不足二次确认弹窗 ID
const ShopSilverConfirmDialogID int32 = 360901

// handleMallPacket 处理仙晶商城请求（OpCode 1508）
func (s *GameSession) handleMallPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || pkt == nil {
		return
	}
	subVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	// SubCmd 5 请求仙晶商店货单
	if subVal == 5 {
		if err := npc.DispatchClick(s, 70026, 1); err != nil {
			log.Printf("[shop] 玩家 %s 查询商城失败: %v", s.player.Name, err)
		}
		return
	}
	// SubCmd 3 购买商品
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

		log.Printf("[shop] 玩家 %s 商城购买: npc=70026 proto=%d qty=%d", s.player.Name, prototypeID, quantity)
		if err := npc.DispatchPurchase(s, 70026, prototypeID, quantity); err != nil {
			log.Printf("[shop] 玩家 %s 商城购买 %d 失败: %v", s.player.Name, prototypeID, err)
		}
	}
}

// handleShopPacket 处理 NPC 商店请求（OpCode 1033）
func (s *GameSession) handleShopPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	if len(pkt.Elements) < 2 {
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

	// action == 2 卖出背包物品（单件出售与批量出售逐件触发）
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
		s.handleShopSellItem(npcID, itemIDVal, int32(qtyVal))
		return
	}

	// action == 9 原价回购已卖出物品
	if action == 9 {
		if len(pkt.Elements) < 4 {
			return
		}
		itemIDVal, ok := pkt.GetInteger(3)
		if !ok {
			return
		}
		s.handleShopBuybackItem(npcID, itemIDVal)
		return
	}

	// action == 7 或参数不足时打开商店货架
	if action == 7 || len(pkt.Elements) < 7 {
		if err := npc.DispatchClick(s, npcID, 1); err != nil {
			log.Printf("[shop] 玩家 %s 打开 NPC %d 商店失败: %v", s.player.Name, npcID, err)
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

	log.Printf("[shop] 玩家 %s 商店购买: npc=%d proto=%d qty=%d", s.player.Name, npcID, prototypeID, quantity)
	if err := npc.DispatchPurchase(s, npcID, prototypeID, quantity); err != nil {
		log.Printf("[shop] 玩家 %s 购买 NPC %d 物品 %d 失败: %v", s.player.Name, npcID, prototypeID, err)
	}
}

// ArmSilverFallbackConfirm 记录等待二次确认银两补足的操作 key
func (s *GameSession) ArmSilverFallbackConfirm(actionKey string) {
	if s == nil {
		return
	}
	s.shopConfirm.silverConfirmKey = strings.TrimSpace(actionKey)
}

// ConsumeSilverFallbackConfirm 消费一次银两补足确认状态
func (s *GameSession) ConsumeSilverFallbackConfirm(actionKey string) bool {
	if s == nil {
		return false
	}
	key := strings.TrimSpace(actionKey)
	matched := key != "" && s.shopConfirm.silverConfirmKey == key
	s.clearSilverFallbackConfirm()
	return matched
}

func (s *GameSession) clearSilverFallbackConfirm() {
	if s == nil {
		return
	}
	s.shopConfirm.reset()
}

// PromptShopSilverFallback 弹出储备金与银两组合扣款确认框
func (s *GameSession) PromptShopSilverFallback(npcID, prototypeID, quantity int32, prompt string) {
	if s == nil {
		return
	}
	s.shopConfirm.shopPending = true
	s.shopConfirm.npcID = npcID
	s.shopConfirm.protoID = prototypeID
	s.shopConfirm.qty = quantity

	pkt := protocol.NewPacket(protocol.OpNPCDialog)
	pkt.AddByte(4)
	pkt.AddInt(ShopSilverConfirmDialogID)
	pkt.AddString(prompt)
	_ = s.SendPacket(pkt)
	s.SendSystemNotice(prompt)
}

func (s *GameSession) handleShopSilverConfirm() {
	if s == nil || s.player == nil || !s.shopConfirm.shopPending {
		return
	}
	npcID := s.shopConfirm.npcID
	protoID := s.shopConfirm.protoID
	qty := s.shopConfirm.qty
	s.clearSilverFallbackConfirm()

	confirmKey := fmt.Sprintf("shop:%d:%d:%d", npcID, protoID, qty)
	s.ArmSilverFallbackConfirm(confirmKey)
	if err := npc.DispatchPurchase(s, npcID, protoID, qty); err != nil {
		log.Printf("[shop] 玩家 %s 确认购买 NPC %d 物品 %d 失败: %v", s.player.Name, npcID, protoID, err)
	}
}

func formatCoinSpendDesc(usedReserve, usedSilver int64) string {
	switch {
	case usedReserve > 0 && usedSilver > 0:
		return fmt.Sprintf("消耗储备金 %d、银两 %d", usedReserve, usedSilver)
	case usedReserve > 0:
		return fmt.Sprintf("消耗储备金 %d", usedReserve)
	default:
		return fmt.Sprintf("消耗银两 %d", usedSilver)
	}
}

func (s *GameSession) trySpendCoins(actionKey string, cost int64, actionDesc string) (usedReserve, usedSilver int64, ok bool) {
	if s == nil || s.player == nil {
		return 0, 0, false
	}
	if cost <= 0 {
		return 0, 0, true
	}

	allowFallback := s.ConsumeSilverFallbackConfirm(actionKey)
	var needConfirm bool
	usedReserve, usedSilver, needConfirm, ok = s.player.SpendCoinWithReserveFirst(cost, allowFallback)
	if ok {
		return usedReserve, usedSilver, true
	}
	if needConfirm {
		curReserve := s.player.GetReserveCoins()
		if curReserve < 0 {
			curReserve = 0
		}
		needSilver := cost - curReserve
		if needSilver < 0 {
			needSilver = 0
		}
		s.ArmSilverFallbackConfirm(actionKey)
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

	msg := fmt.Sprintf("储备金与银两合计不足，%s需要 %d（当前储备金 %d，银两 %d）", actionDesc, cost, s.player.GetReserveCoins(), s.player.GetSilver())
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
	return 0, 0, false
}

const (
	// MaxShopBuybackItems 商店回购栏容量上限，与客户端 v.a().h 的 10 格队列保持一致
	MaxShopBuybackItems = 10

	// itemMonopolySkipAutoSell 客户端 ucMonopoly 标志位：跳过商店批量自动筛选并在丢弃时二次确认
	itemMonopolySkipAutoSell int16 = 0x40
	// itemMonopolyStackable 客户端 ucMonopoly 标志位：允许堆叠显示数量角标
	itemMonopolyStackable int16 = 0x80
)

// ShopBuybackEntry 商店卖出后保留的原价回购记录
type ShopBuybackEntry struct {
	Item         *Item `json:"item"`
	BuybackCost  int64 `json:"buyback_cost"`
	UseReserve   bool  `json:"use_reserve"`
	FromMaterial bool  `json:"from_material,omitempty"`
	SoldAt       int64 `json:"sold_at"`
}

func isEquipmentItem(item *Item) bool {
	return item != nil && (item.Type == ItemTypeEquip || item.Slot != EquipSlotNone)
}

func effectiveEquipQuality(item *Item) int8 {
	if item == nil {
		return config.QualityCommon
	}
	if item.Quality > 0 {
		return item.Quality
	}
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		return config.ParseQualityTier(tpl.Quality)
	}
	return config.QualityCommon
}

// IsAutoSellEligibleEquipment 判断物品是否满足商店一键筛选条件（仅限仙品以下装备）
func IsAutoSellEligibleEquipment(item *Item) bool {
	if !isEquipmentItem(item) {
		return false
	}
	if effectiveEquipQuality(item) >= config.QualityImmortal {
		return false
	}
	return ResolveItemBasePrice(item) > 0
}

// ResolveItemBasePrice 计算物品在客户端 OpCode 1008 中展示的基准价格
func ResolveItemBasePrice(item *Item) int32 {
	if item == nil {
		return 0
	}
	if isEquipmentItem(item) {
		var base int64
		if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
			if tpl.PriceSilver > 0 {
				base = tpl.PriceSilver
			} else if tpl.PriceCrystal > 0 {
				base = int64(tpl.PriceCrystal) * 100
			}
		}
		if base <= 0 {
			lv := int64(item.RequiredLevel)
			if lv <= 0 {
				lv = 1
			}
			base = lv * 200
		}
		switch effectiveEquipQuality(item) {
		case config.QualityGood:
			base = base * 12 / 10
		case config.QualityFine:
			base = base * 15 / 10
		case config.QualityExquisite:
			base = base * 2
		case config.QualityImmortal:
			base = base * 3
		}
		if base < 2 {
			base = 2
		}
		if base > math.MaxInt32 {
			return math.MaxInt32
		}
		return int32(base)
	}

	if spec, ok := config.GetPotionSpec(item.TemplateID); ok && spec != nil {
		if spec.PriceSilver > 0 {
			return spec.PriceSilver
		}
		if spec.PriceCrystal > 0 {
			return spec.PriceCrystal * 100
		}
	}
	if item.TemplateID == StatRespecPillTemplateID {
		return 5000
	}
	if config.IsWingWutongCrystalID(item.TemplateID) {
		return config.WingWutongCrystalPriceCrystal * 100
	}
	if tpl, ok := config.GetFeatherTemplate(item.TemplateID); ok && tpl != nil && tpl.PriceCrystal > 0 {
		return tpl.PriceCrystal * 100
	}
	if config.IsCraftedFeatherTemplateID(item.TemplateID) {
		tier := int32(item.FeatherTier)
		if tier <= 0 {
			tier = 1
		}
		return tier * 1000
	}
	return 0
}

// CalculateItemSellPrice 按客户端 VIP=1 口径计算物品卖出所得金额
func CalculateItemSellPrice(item *Item, qty int32) int64 {
	if item == nil {
		return 0
	}
	base := int64(ResolveItemBasePrice(item))
	if base <= 0 {
		return 1
	}

	isEquip := isEquipmentItem(item)
	if isEquip {
		price := (base*13 + 5) / 10 / 2
		if item.MaxDurability > 0 && item.Durability > 0 && item.Durability < item.MaxDurability {
			price = price * int64(item.Durability) / int64(item.MaxDurability)
		}
		if price <= 0 {
			return 1
		}
		return price
	}

	sellQty := int64(qty)
	if sellQty <= 0 {
		sellQty = 1
	}
	isStackable := !config.IsCraftedFeatherTemplateID(item.TemplateID) && (item.MaxStack <= 0 || item.MaxStack > 1)
	protoID := config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(item.TemplateID))

	var price int64
	if item.IsBind && (protoID < 32768 || protoID > 1999999999 || isStackable) {
		unit := (base/10*13 + 5) / 10
		if isStackable {
			price = unit * sellQty
		} else {
			price = unit
		}
	} else {
		unit := (base*13 + 5) / 10 / 2
		if isStackable {
			price = unit * sellQty
		} else {
			price = unit
		}
	}
	if price <= 0 {
		return 1
	}
	return price
}

func cloneItemForBuyback(src *Item, newInstanceID int64, count int32) *Item {
	if src == nil {
		return nil
	}
	cp := *src
	if newInstanceID > 0 {
		cp.InstanceID = newInstanceID
	}
	if count > 0 {
		cp.Count = count
	}
	if len(src.Qualifications) > 0 {
		cp.Qualifications = append([]config.QualificationEntry(nil), src.Qualifications...)
	}
	if len(src.InlaidGems) > 0 {
		cp.InlaidGems = append([]InlaidGem(nil), src.InlaidGems...)
		for i := range cp.InlaidGems {
			if len(src.InlaidGems[i].Qualifications) > 0 {
				cp.InlaidGems[i].Qualifications = append([]config.QualificationEntry(nil), src.InlaidGems[i].Qualifications...)
			}
		}
	}
	if len(src.Ext) > 0 {
		cp.Ext = make(map[string]any, len(src.Ext))
		for k, v := range src.Ext {
			cp.Ext[k] = v
		}
	}
	return &cp
}

// RecordShopBuyback 追加一条卖出回购记录，超出容量上限时淘汰最早一条
func (p *Player) RecordShopBuyback(item *Item, buybackCost int64, useReserve bool, fromMaterial bool) *ShopBuybackEntry {
	if p == nil || item == nil {
		return nil
	}
	if buybackCost <= 0 {
		buybackCost = 1
	}
	entry := &ShopBuybackEntry{
		Item:         item,
		BuybackCost:  buybackCost,
		UseReserve:   useReserve,
		FromMaterial: fromMaterial,
		SoldAt:       time.Now().Unix(),
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.ShopBuyback = append(p.ShopBuyback, entry)
	if len(p.ShopBuyback) > MaxShopBuybackItems {
		p.ShopBuyback = p.ShopBuyback[len(p.ShopBuyback)-MaxShopBuybackItems:]
	}
	return entry
}

// FindShopBuyback 按实例 ID 查询可回购记录
func (p *Player) FindShopBuyback(instanceID int64) (*ShopBuybackEntry, bool) {
	if p == nil || instanceID == 0 {
		return nil, false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	for i := len(p.ShopBuyback) - 1; i >= 0; i-- {
		entry := p.ShopBuyback[i]
		if entry != nil && entry.Item != nil &&
			(entry.Item.InstanceID == instanceID || int32(entry.Item.InstanceID) == int32(instanceID)) {
			return entry, true
		}
	}
	return nil, false
}

// PopShopBuyback 按实例 ID 取出并移除一条回购记录
func (p *Player) PopShopBuyback(instanceID int64) (*ShopBuybackEntry, bool) {
	if p == nil || instanceID == 0 {
		return nil, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := len(p.ShopBuyback) - 1; i >= 0; i-- {
		entry := p.ShopBuyback[i]
		if entry != nil && entry.Item != nil &&
			(entry.Item.InstanceID == instanceID || int32(entry.Item.InstanceID) == int32(instanceID)) {
			p.ShopBuyback = append(p.ShopBuyback[:i], p.ShopBuyback[i+1:]...)
			return entry, true
		}
	}
	return nil, false
}

// SnapshotShopBuyback 返回当前回购列表的浅拷贝快照
func (p *Player) SnapshotShopBuyback() []*ShopBuybackEntry {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if len(p.ShopBuyback) == 0 {
		return nil
	}
	out := make([]*ShopBuybackEntry, len(p.ShopBuyback))
	copy(out, p.ShopBuyback)
	return out
}

// findBagItemExact 在随身背包或材料背包中按实例 ID 精确查找物品
func (p *Player) findBagItemExact(instanceID int64) (inv *Inventory, slot int16, item *Item, fromMaterial bool, ok bool) {
	if p == nil || instanceID == 0 {
		return nil, 0, nil, false, false
	}
	if p.Bag != nil {
		p.Bag.mu.RLock()
		for s, it := range p.Bag.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
				p.Bag.mu.RUnlock()
				return p.Bag, s, it, false, true
			}
		}
		p.Bag.mu.RUnlock()
	}
	if p.MaterialBag != nil {
		p.MaterialBag.mu.RLock()
		for s, it := range p.MaterialBag.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
				p.MaterialBag.mu.RUnlock()
				return p.MaterialBag, s, it, true, true
			}
		}
		p.MaterialBag.mu.RUnlock()
	}
	return nil, 0, nil, false, false
}

func (p *Player) addItemToInventory(inv *Inventory, defaultCap int16, item *Item) (int16, error) {
	if inv == nil || item == nil {
		return 0, fmt.Errorf("背包尚未就绪")
	}
	inv.mu.Lock()
	defer inv.mu.Unlock()
	capacity := inv.Capacity
	if capacity <= 0 {
		capacity = defaultCap
	}
	for i := int16(1); i <= capacity; i++ {
		if _, occupied := inv.Slots[i]; !occupied {
			inv.Slots[i] = item
			return i, nil
		}
	}
	return 0, fmt.Errorf("%s已满，无法容纳更多物品", inv.Name)
}

func (p *Player) hasFreeSlot(inv *Inventory, defaultCap int16) bool {
	if inv == nil {
		return false
	}
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	capacity := inv.Capacity
	if capacity <= 0 {
		capacity = defaultCap
	}
	for i := int16(1); i <= capacity; i++ {
		if _, occupied := inv.Slots[i]; !occupied {
			return true
		}
	}
	return false
}

func (s *GameSession) sendBuybackItemSyncPacket(entry *ShopBuybackEntry) {
	if s == nil || s.player == nil || entry == nil || entry.Item == nil {
		return
	}
	useReserve := entry.UseReserve
	pkt := s.buildItemSyncPacket(15, entry.Item, 0, 0, clampInt64ToInt32(entry.BuybackCost), &useReserve)
	if pkt != nil {
		_ = s.SendPacket(pkt)
	}
}

func (s *GameSession) syncShopBuybackOnce() {
	if s == nil || s.player == nil || s.buybackSynced {
		return
	}
	s.buybackSynced = true
	for _, entry := range s.player.SnapshotShopBuyback() {
		s.sendBuybackItemSyncPacket(entry)
	}
}

func (s *GameSession) clearForgeRefsIfMatched(instanceID int64) {
	if s.forgeUI.targetID == instanceID || int32(s.forgeUI.targetID) == int32(instanceID) {
		s.forgeUI.targetID = 0
	}
	if s.forgeUI.gemID == instanceID || int32(s.forgeUI.gemID) == int32(instanceID) {
		s.forgeUI.gemID = 0
	}
	if s.forgeUI.sacrificeID == instanceID || int32(s.forgeUI.sacrificeID) == int32(instanceID) {
		s.forgeUI.sacrificeID = 0
	}
}

// handleShopSellItem 处理商店物品出售（OpCode 1033 action=2）
// 绑定物品结算为储备金，非绑定物品结算为银两，并将物品加入可原价回购列表
func (s *GameSession) handleShopSellItem(npcID int32, instanceID int64, qty int32) {
	if s == nil || s.player == nil {
		return
	}
	inv, slot, item, fromMaterial, ok := s.player.findBagItemExact(instanceID)
	if !ok || item == nil {
		s.syncCurrencyOnly()
		s.SendSystemNotice("出售失败：背包中未找到该物品。")
		return
	}

	isEquip := isEquipmentItem(item)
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

	sellPrice := CalculateItemSellPrice(item, sellQty)
	useReserve := item.IsBind

	var soldItem *Item
	var remainingItem *Item

	inv.mu.Lock()
	cur, exists := inv.Slots[slot]
	if !exists || cur == nil || (cur.InstanceID != instanceID && int32(cur.InstanceID) != int32(instanceID)) {
		inv.mu.Unlock()
		s.syncCurrencyOnly()
		s.SendSystemNotice("出售失败：背包中未找到该物品。")
		return
	}
	if isStackable && cur.Count > sellQty {
		cur.Count -= sellQty
		remainingItem = cur
		soldItem = cloneItemForBuyback(cur, NextItemInstanceID(), sellQty)
	} else {
		delete(inv.Slots, slot)
		soldItem = cur
		if isStackable && soldItem.Count <= 0 {
			soldItem.Count = sellQty
		}
	}
	inv.mu.Unlock()

	if remainingItem == nil {
		s.clearForgeRefsIfMatched(soldItem.InstanceID)
	}

	if useReserve {
		s.player.AddReserveCoins(sellPrice)
	} else {
		s.player.AddSilver(sellPrice)
	}

	entry := s.player.RecordShopBuyback(soldItem, sellPrice, useReserve, fromMaterial)

	if remainingItem != nil {
		gridSlot := slot - 1
		if fromMaterial {
			gridSlot = MaterialBagGridSlotOffset + slot - 1
		}
		s.sendItemSyncPacket(remainingItem, 0, gridSlot)
	} else {
		rmPkt := protocol.NewPacket(protocol.OpInventoryAction)
		rmPkt.AddShort(3)
		rmPkt.AddInt(int32(soldItem.InstanceID))
		_ = s.SendPacket(rmPkt)
	}

	s.sendBuybackItemSyncPacket(entry)
	s.syncCurrencyOnly()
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
		s.player.Name, npcID, soldItem.Name, soldItem.InstanceID, sellQty, useReserve, sellPrice, currencyName)
}

// handleShopBuybackItem 处理商店原价回购（OpCode 1033 action=9）
func (s *GameSession) handleShopBuybackItem(npcID int32, instanceID int64) {
	if s == nil || s.player == nil {
		return
	}
	entry, ok := s.player.FindShopBuyback(instanceID)
	if !ok || entry == nil || entry.Item == nil {
		s.SendSystemNotice("回购失败：该物品已不在可回购列表中。")
		return
	}

	targetInv := s.player.Bag
	defaultCap := DefaultBagCapacity
	bagLabel := "随身背包"
	if entry.FromMaterial {
		targetInv = s.player.EnsureMaterialBag()
		defaultCap = DefaultMaterialCapacity
		bagLabel = "材料背包"
	}

	if !s.player.hasFreeSlot(targetInv, defaultCap) {
		s.sendBuybackItemSyncPacket(entry)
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
		if !s.player.DeductReserveCoins(cost) {
			s.sendBuybackItemSyncPacket(entry)
			msg := fmt.Sprintf("回购失败：储备金不足！原价回购【%s】需要 %d 储备金，当前仅有 %d。", entry.Item.Name, cost, s.player.GetReserveCoins())
			s.SendSystemNotice(msg)
			s.SendFloatingNotice(msg)
			return
		}
	} else {
		if !s.player.DeductSilver(cost) {
			s.sendBuybackItemSyncPacket(entry)
			msg := fmt.Sprintf("回购失败：银两不足！原价回购【%s】需要 %d 银两，当前仅有 %d。", entry.Item.Name, cost, s.player.GetSilver())
			s.SendSystemNotice(msg)
			s.SendFloatingNotice(msg)
			return
		}
	}

	popped, poppedOK := s.player.PopShopBuyback(instanceID)
	if !poppedOK || popped == nil || popped.Item == nil {
		if entry.UseReserve {
			s.player.AddReserveCoins(cost)
		} else {
			s.player.AddSilver(cost)
		}
		s.SendSystemNotice("回购失败：该物品已不在可回购列表中。")
		return
	}

	slot, err := s.player.addItemToInventory(targetInv, defaultCap, popped.Item)
	if err != nil {
		if entry.UseReserve {
			s.player.AddReserveCoins(cost)
		} else {
			s.player.AddSilver(cost)
		}
		restored := s.player.RecordShopBuyback(popped.Item, popped.BuybackCost, popped.UseReserve, popped.FromMaterial)
		s.sendBuybackItemSyncPacket(restored)
		s.SendSystemNotice("回购失败：" + err.Error())
		return
	}

	gridSlot := slot - 1
	if popped.FromMaterial {
		gridSlot = MaterialBagGridSlotOffset + slot - 1
	}
	s.sendItemSyncPacket(popped.Item, 0, gridSlot)
	s.syncCurrencyOnly()
	_ = s.SavePlayer()

	msg := fmt.Sprintf("已原价回购【%s】，消耗%s %d", popped.Item.Name, currencyName, cost)
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
	log.Printf("[shop] 玩家 %s 原价回购: npc=%d item=%s (ID:%d) -%d %s",
		s.player.Name, npcID, popped.Item.Name, popped.Item.InstanceID, cost, currencyName)
}
