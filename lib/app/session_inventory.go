package app

import (
	"fmt"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"tw_wind/config"
	"tw_wind/lib/economy"
	"tw_wind/lib/fabao"
	"tw_wind/lib/npc"
	"tw_wind/lib/pet"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
)

// buildItemSyncPacket 构建物品同步包（OpCode 1008）
// subCmd 为 1 时同步到背包或装备栏，为 15 时追加到商店回购列表
func (s *GameSession) buildItemSyncPacket(subCmd int8, item *Item, slot int8, gridSlot int16, priceOverride int32, bindOverride *bool) *protocol.Packet {
	if s.player == nil || item == nil {
		return nil
	}
	isEquip := player.IsEquipmentItem(item)
	shortDur := item.Durability
	shortMaxDur := item.MaxDurability
	protoID := config.ClientPrototypeID(item.TemplateID, player.EffectiveEquipQuality(item))
	identifiedShort := int16(0)
	levelByte := int8(0)
	ucMonopoly := int16(0)
	if isEquip {
		if shortMaxDur <= 0 {
			shortMaxDur = 100
		}
		if shortDur <= 0 {
			shortDur = shortMaxDur
		}
		if item.IsIdentified {
			identifiedShort = 1
		}
		if effLvl := item.EffectiveRequiredLevel(); effLvl > 0 {
			lvl := effLvl
			if lvl > 255 {
				lvl = 255
			}
			levelByte = int8(uint8(lvl))
		}
	} else if config.IsCraftedFeatherTemplateID(item.TemplateID) {
		shortDur = 1
		shortMaxDur = 1
		protoID = item.TemplateID
		ucMonopoly = itemMonopolySkipAutoSell
	} else {
		cnt := item.Count
		if cnt <= 0 {
			cnt = 1
		}
		if cnt > math.MaxInt16 {
			cnt = math.MaxInt16
		}
		maxStack := item.MaxStack
		if maxStack <= 0 {
			maxStack = 99
		}
		if maxStack > math.MaxInt16 {
			maxStack = math.MaxInt16
		}
		shortDur = int16(cnt)
		shortMaxDur = int16(maxStack)
		protoID = config.NormalizeItemTemplateID(item.TemplateID)
		ucMonopoly = itemMonopolySkipAutoSell
		if maxStack > 1 {
			ucMonopoly |= itemMonopolyStackable
		}
	}

	isBound := item.IsBind
	if bindOverride != nil {
		isBound = *bindOverride
	}
	bindInt := int32(0)
	boundByte := int8(0)
	if isBound {
		bindInt = 3
		boundByte = 1
	}

	priceVal := priceOverride
	if priceVal < 0 {
		priceVal = player.ResolveItemBasePrice(item)
	}

	pkt := protocol.NewPacket(protocol.OpInventorySync)
	pkt.AddByte(subCmd)                // 1:背包/装备同步, 15:商店回购列表
	pkt.AddInt(int32(item.InstanceID)) // 物品实例 ID
	pkt.AddInt(s.player.CharID)
	pkt.AddShort(shortDur)        // 装备耐久 / 道具堆叠数量
	pkt.AddShort(shortMaxDur)     // 耐久上限 / 堆叠上限
	pkt.AddByte(slot)             // 0:背包格, 1..17:已穿装备槽
	pkt.AddShort(gridSlot)        // 网格索引（背包 0..79，材料背包 80..139）
	pkt.AddShort(identifiedShort) // 0:未鉴定, 非0:已鉴定
	pkt.AddInt(bindInt)           // 绑定状态（0未绑定，3已绑定）
	pkt.AddInt(priceVal)          // 基准价格（SubCmd 15 时为原价回购金额）
	pkt.AddInt(protoID)
	displayName := item.Name
	if item.IsWing() {
		displayName = config.FormatWingDisplayName(item.Name, item.Quality)
	}
	pkt.AddString(displayName)
	pkt.AddShort(ucMonopoly) // 0x80 允许叠堆，0x40 跳过商店批量自动筛选
	userRule := int16(0)
	if !isEquip && config.IsCostumeReforgeCrystalID(item.TemplateID) {
		userRule = 1140
	} else if !isEquip && item.Type == ItemTypeConsumable {
		if config.IsDragonHornID(item.TemplateID) {
			userRule = 0
		} else {
			userRule = 3140
			if item.TemplateID == StatRespecPillTemplateID || config.IsWingWutongCrystalID(item.TemplateID) || config.IsMedusaEggID(item.TemplateID) {
				userRule = 1140
			} else if spec, ok := config.GetPotionSpec(item.TemplateID); ok && spec != nil {
				if spec.IsRevive {
					userRule = 2140
				} else if spec.RestoreHP <= 0 && spec.RestoreMP <= 0 && (spec.GainCultivation > 0 || spec.GainAura > 0 || spec.AutoHPPool > 0 || spec.AutoMPPool > 0) {
					userRule = 1140
				}
			}
		}
	}
	pkt.AddShort(userRule) // 使用规则（红蓝药 3140 战内外通用，修为灵气类 1140 仅战外背包可用）
	pkt.AddByte(levelByte) // 悬浮框需求等级 (uint8)
	pkt.AddByte(boundByte)
	reqPro := int32(0)
	if isEquip {
		syncSect := int16(item.RequiredSect)
		if item.RequiredSect == config.SectGroupPhysical || item.RequiredSect == config.SectGroupMagic {
			syncSect = 0
		}
		reqPro = int32(syncSect)
	} else if userRule/1000 == 2 || userRule/1000 == 3 {
		// 客户端战斗道具栏按 ba.b(reqPro, 门派) 过滤，末位为 9 表示全门派通用
		reqPro = 9
	}
	pkt.AddInt(reqPro) // 门派限制（战斗可用消耗品为 9，其余非装备为 0）
	pkt.AddByte(0)
	pkt.AddInt(0)
	pkt.AddInt(0)
	return pkt
}

// sendItemSyncPacket 发送单件物品同步包（OpCode 1008 SubCmd 1）
// slot > 0 归入已穿装备栏 (ax.b)，slot == 0 归入背包 (ax.a)；gridSlot 为网格索引（背包 0..79，材料背包 80..139）
func (s *GameSession) sendItemSyncPacket(item *Item, slot int8, gridSlot int16) {
	pkt := s.buildItemSyncPacket(1, item, slot, gridSlot, -1, nil)
	if pkt != nil {
		_ = s.SendPacket(pkt)
	}
}

// sendPlayerEquips 下发已穿装备、随身背包与材料背包物品（OpCode 1008 SubCmd 1）
func (s *GameSession) sendPlayerEquips() {
	if s.player == nil {
		return
	}

	if s.player.Equipment != nil {
		s.player.Equipment.RLock()
		for _, item := range s.player.Equipment.Slots {
			if item != nil && !item.IsFabao() {
				s.sendItemSyncPacket(item, int8(item.Slot), 0)
			}
		}
		s.player.Equipment.RUnlock()
	}

	if s.player.Bag != nil {
		s.player.Bag.RLock()
		slots := make([]int16, 0, len(s.player.Bag.Slots))
		for slotIdx, item := range s.player.Bag.Slots {
			if item != nil {
				slots = append(slots, slotIdx)
			}
		}
		sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })
		for _, slotIdx := range slots {
			s.sendItemSyncPacket(s.player.Bag.Slots[slotIdx], 0, slotIdx-1)
		}
		s.player.Bag.RUnlock()
	}

	if s.player.MaterialBag != nil {
		s.player.MaterialBag.RLock()
		matSlots := make([]int16, 0, len(s.player.MaterialBag.Slots))
		for slotIdx, item := range s.player.MaterialBag.Slots {
			if item != nil {
				matSlots = append(matSlots, slotIdx)
			}
		}
		sort.Slice(matSlots, func(i, j int) bool { return matSlots[i] < matSlots[j] })
		for _, slotIdx := range matSlots {
			s.sendItemSyncPacket(s.player.MaterialBag.Slots[slotIdx], 0, MaterialBagGridSlotOffset+slotIdx-1)
		}
		s.player.MaterialBag.RUnlock()
	}
}

// handleItemDetail 处理查看物品详情请求（OpCode 1032）
func (s *GameSession) handleItemDetail(pkt *protocol.Packet) {
	s.mu.Lock()
	if s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	player := s.player
	s.mu.Unlock()

	if len(pkt.Elements) < 2 {
		return
	}
	rawID, ok := pkt.GetInteger(1)
	if !ok {
		return
	}
	itemID := int32(rawID)

	protoID, desc := resolveItemDetail(player, itemID)

	s.sendItemDetailPacket(protoID, desc)
}

func resolveItemDetail(viewer *Player, itemID int32) (int32, string) {
	viewerSect := viewer.EffectiveSectCode()
	if viewer != nil {
		if protoID, desc, ok := viewer.FormatItemDetailByInstanceIDForViewer(int64(itemID), viewerSect); ok {
			return protoID, desc
		}
	}
	if protoID, desc, ok := OnlinePlayers.FindItemDetailByInstanceIDForViewer(int64(itemID), viewerSect); ok {
		return protoID, desc
	}
	if protoID, desc, ok := GlobalSceneHub.FindItemDetailByInstanceIDForViewer(int64(itemID), viewerSect); ok {
		return protoID, desc
	}
	if protoID, desc, ok := GlobalChatItemLinks.LookupForViewer(itemID, viewerSect); ok {
		return protoID, desc
	}
	if viewer != nil {
		if protoID, desc, ok := viewer.FormatItemDetailByTemplateIDForViewer(itemID, viewerSect); ok {
			return protoID, desc
		}
	}
	if costumeTpl, ok := config.GetCostumeTemplate(itemID); ok && costumeTpl != nil {
		return costumeTpl.TemplateID, config.FormatCostumeDetailDescription(costumeTpl)
	}
	if fabaoTpl, ok := fabao.GetTemplate(itemID); ok && fabaoTpl != nil {
		return fabao.ClientProtoID(fabaoTpl.KindIndex, fabaoTpl.Quality, fabaoTpl.IconFrame),
			fabao.FormatDetailDescription(fabaoTpl, fabaoTpl.RequiredLevel, fabaoTpl.Quality, 0, nil, 0, fabaoTpl.DefaultSkillID, fabaoTpl.DefaultEffects)
	}
	if fabaoMat, ok := fabao.GetMaterialSpec(itemID); ok && fabaoMat != nil {
		return fabaoMat.TemplateID, fabao.FormatMaterialDetailDescription(fabaoMat, 0)
	}
	if tpl, ok := config.GetEquipmentTemplate(itemID); ok {
		qTier := config.ParseQualityTier(tpl.Quality)
		if itemID >= 10000000 {
			digit := int8((itemID / 10000) % 10)
			if digit >= 5 && digit <= 9 {
				qTier = digit - 4
			}
		}
		return config.ClientPrototypeID(tpl.TemplateID, qTier), tpl.FormatDetailDescriptionForViewer(qTier, 0, tpl.MaxDurability, false, nil, 0, nil, viewerSect)
	}
	if gemTpl, ok := config.GetGemTemplate(itemID); ok && gemTpl != nil {
		return gemTpl.TemplateID, config.FormatGemDetailDescription(gemTpl, 0)
	}
	if matTpl, ok := config.GetMaterialTemplate(itemID); ok && matTpl != nil {
		return matTpl.TemplateID, config.FormatMaterialDetailDescription(matTpl, 0)
	}
	if featherTpl, ok := config.GetFeatherTemplate(itemID); ok && featherTpl != nil {
		return featherTpl.TemplateID, config.FormatFeatherDetailDescription(featherTpl, 0)
	}
	if craftedSpec, ok := config.GetCraftedFeatherSpec(itemID); ok && craftedSpec != nil {
		return craftedSpec.TemplateID, config.FormatCraftedFeatherDetailDescription(craftedSpec, 5, config.QualityImmortal, nil, "")
	}
	if potionSpec, ok := config.GetPotionSpec(itemID); ok && potionSpec != nil {
		return potionSpec.TemplateID, config.FormatPotionDetailDescription(potionSpec, 0)
	}
	if config.IsWingWutongCrystalID(itemID) {
		return config.WingWutongCrystalID, config.FormatWingWutongCrystalDetailDescription(0)
	}
	if config.IsCostumeReforgeCrystalID(itemID) {
		return config.CostumeReforgeCrystalID, config.FormatCostumeReforgeCrystalDetailDescription(0)
	}
	if config.IsMedusaEggID(itemID) {
		return config.MedusaEggID, config.FormatMedusaEggDetailDescription(0)
	}
	if hornSpec, ok := config.GetDragonHornSpec(itemID); ok && hornSpec != nil {
		return hornSpec.TemplateID, config.FormatDragonHornDetailDescription(hornSpec, 0)
	}
	return itemID, formatUnknownItem(itemID)
}

// handleInventoryAction 处理背包与装备栏操作（OpCode 1009）
func (s *GameSession) handleInventoryAction(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}
	if len(pkt.Elements) < 2 {
		return
	}
	subCmdVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	subCmd := int16(subCmdVal)

	switch subCmd {
	case 3:
		// 客户端丢弃随身背包物品（SubCmd 3: [Short 3, Int instanceID]）
		instanceIDVal, ok := pkt.GetInteger(1)
		if !ok {
			return
		}
		s.handleDropBagItem(int64(instanceIDVal))

	case 4, 5:
		instanceIDVal, ok := pkt.GetInteger(1)
		if !ok {
			return
		}
		if bagItem, _, ok := s.player.FindBagItem(int64(instanceIDVal)); ok && bagItem != nil && bagItem.Slot == EquipSlotNone &&
			(bagItem.Type == ItemTypeConsumable || (bagItem.Type != ItemTypeEquip && config.IsCostumeReforgeCrystalID(bagItem.TemplateID))) {
			s.handleUseConsumableItem(int64(instanceIDVal))
			return
		}
		s.handleEquipItem(int64(instanceIDVal))

	case 6:
		// 客户端从已穿装备栏卸下装备放回随身背包（SubCmd 6: [Short 6, Int instanceID, Byte slot, Short count]）
		instanceIDVal, ok := pkt.GetInteger(1)
		if !ok {
			return
		}
		slotVal := int8(0)
		if len(pkt.Elements) >= 3 {
			if sv, ok := pkt.GetInteger(2); ok {
				slotVal = int8(sv)
			}
		}
		s.handleUnequipItem(slotVal, int64(instanceIDVal))

	case 28:
		// 客户端背包物品移动、互换与同类堆叠合并（SubCmd 28: [Short 28, Int id1, Int id2, Byte 0, Short fromSlot, Short toSlot]）
		if len(pkt.Elements) < 6 {
			return
		}
		id1, _ := pkt.GetInteger(1)
		id2, _ := pkt.GetInteger(2)
		fromSlot, _ := pkt.GetInteger(4)
		toSlot, _ := pkt.GetInteger(5)

		res := s.player.MoveOrMergeBagItem(int16(fromSlot), int16(toSlot), int64(id1), int64(id2))
		if res.OK {
			if res.Merged {
				if res.RemovedID > 0 {
					s.sendInventoryRemovePacket(res.RemovedID)
				}
				for _, entry := range res.Updated {
					if entry.Item != nil {
						s.sendItemSyncPacket(entry.Item, 0, entry.GridSlot)
					}
				}
			}
			_ = s.SavePlayer()
			log.Printf("[inv] 玩家 %s 移动物品: slot %d (%d) -> slot %d (%d) merged=%v", s.player.Name, fromSlot, id1, toSlot, id2, res.Merged)
		}

	case 10:
		// 客户端向仓库存入银两（SubCmd 10: [Short 10, Int npcOrCharID, Int amount]）
		if len(pkt.Elements) < 3 {
			return
		}
		amountVal, ok := pkt.GetInteger(2)
		if !ok {
			return
		}
		s.handleWarehouseDepositSilver(amountVal)

	case 11:
		// 客户端从仓库提取银两（SubCmd 11: [Short 11, Int npcOrCharID, Int amount]）
		if len(pkt.Elements) < 3 {
			return
		}
		amountVal, ok := pkt.GetInteger(2)
		if !ok {
			return
		}
		s.handleWarehouseWithdrawSilver(amountVal)

	case 29:
		// 客户端将背包物品存入仓库（SubCmd 29: [Short 29, Int npcOrCharID, Int instanceID, ...]）
		if len(pkt.Elements) < 3 {
			return
		}
		itemIDVal, ok := pkt.GetInteger(2)
		if !ok {
			return
		}
		s.handleWarehouseDepositItem(itemIDVal)

	case 30:
		// 客户端从仓库提取物品（SubCmd 30: [Short 30, Int npcOrCharID, Int instanceID, ...]）
		if len(pkt.Elements) < 3 {
			return
		}
		itemIDVal, ok := pkt.GetInteger(2)
		if !ok {
			return
		}
		s.handleWarehouseWithdrawItem(itemIDVal)

	case 40:
		// 客户端请求扩容随身仓库（SubCmd 40: [Short 40, Int npcOrCharID]）
		s.handleWarehouseExpand()

	case 56:
		// 客户端整理随身背包或材料背包（SubCmd 56: [Short 56, Byte bagTabType]）
		bagTabType := BagTabMain
		if len(pkt.Elements) >= 2 {
			if v, ok := pkt.GetInteger(1); ok {
				bagTabType = int8(v)
			}
		}
		s.handleOrganizeBag(bagTabType)

	case 150:
		// 客户端请求整理随身仓库（SubCmd 150: [Short 150, Byte 201]）
		s.handleWarehouseOrganize()

	case 135:
		// 客户端拆分背包或材料背包堆叠物品（SubCmd 135: [Short 135, Int instanceID, Byte splitCount, Short targetGridSlot]）
		if len(pkt.Elements) < 3 {
			return
		}
		instanceIDVal, ok1 := pkt.GetInteger(1)
		rawCount, ok2 := pkt.GetInteger(2)
		if !ok1 || !ok2 {
			return
		}
		splitCount := int32(rawCount)
		if rawCount < 0 {
			splitCount = int32(uint8(rawCount))
		}
		targetGridSlot := int16(-1)
		if len(pkt.Elements) >= 4 {
			if slotVal, ok := pkt.GetInteger(3); ok {
				targetGridSlot = int16(slotVal)
			}
		}
		s.handleSplitBagItem(int64(instanceIDVal), splitCount, targetGridSlot)

	case 61:
		// 客户端请求背包扩容（SubCmd 61: [Short 61, Byte bagTabType]）
		bagTabType := BagTabMain
		if len(pkt.Elements) >= 2 {
			if v, ok := pkt.GetInteger(1); ok {
				bagTabType = int8(v)
			}
		}
		s.handleExpandBag(bagTabType)

	case 73:
		// 客户端点击原生背包/装备栏「镶嵌」菜单打开宝石镶嵌界面（SubCmd 73: [Short 73, Int equipInstanceID]）
		equipIDVal, ok := pkt.GetInteger(1)
		if !ok {
			return
		}
		s.handleOpenInlayPanel(int64(equipIDVal))

	case 71:
		// 客户端原生 Form 17 提交镶嵌指定凹槽（SubCmd 71: [Short 71, Int equipInstanceID, Int gemInstanceID, Byte slotIndex]）
		if len(pkt.Elements) < 4 {
			return
		}
		equipIDVal, ok1 := pkt.GetInteger(1)
		gemIDVal, ok2 := pkt.GetInteger(2)
		slotVal, ok3 := pkt.GetInteger(3)
		if !ok1 || !ok2 || !ok3 {
			return
		}
		s.handleNativeInlayGem(int64(equipIDVal), int64(gemIDVal), int8(slotVal))

	case 155:
		// 客户端原生 Form 17 提交摘取指定凹槽宝石（SubCmd 155: [Short 155, Int equipInstanceID, Short slotIndex]）
		if len(pkt.Elements) < 3 {
			return
		}
		equipIDVal, ok1 := pkt.GetInteger(1)
		slotVal, ok2 := pkt.GetInteger(2)
		if !ok1 || !ok2 {
			return
		}
		s.handleNativeExtractGem(int64(equipIDVal), int8(slotVal))

	case 145:
		// 客户端原生 Form 17 羽翼模式提交镶嵌、替换或卸下羽毛（SubCmd 145: [Short 145, Int wingID, Int featherID, Byte slotIndex]）
		if len(pkt.Elements) < 4 {
			return
		}
		wingIDVal, ok1 := pkt.GetInteger(1)
		featherIDVal, ok2 := pkt.GetInteger(2)
		slotVal, ok3 := pkt.GetInteger(3)
		if !ok1 || !ok2 || !ok3 {
			return
		}
		s.handleNativeWingFeatherAction(int64(wingIDVal), int64(featherIDVal), int8(slotVal))

	case 74:
		// 客户端通知关闭原生 Form 17 宝石镶嵌界面（SubCmd 74）

	default:
		log.Printf("[inv] 未处理的 1009 SubCmd=%d elems=%d", subCmd, len(pkt.Elements))
	}
}

// handleOpenInlayPanel 打开宝石或羽毛镶嵌面板（1009 SubCmd 73）
func (s *GameSession) handleOpenInlayPanel(equipInstanceID int64) {
	if s.player == nil {
		return
	}
	equip, _, _, ok := s.player.FindEquipmentByInstanceID(equipInstanceID)
	if !ok || equip == nil {
		s.SendNotice("该物品无法进行镶嵌")
		return
	}
	equip.SyncMetaFromTemplate()
	if equip.IsCostume() {
		s.SendNotice("套装时装无法进行镶嵌")
		return
	}
	player.NormalizeItemLegacyGems(equip)
	if !equip.IsWing() && !equip.IsFabao() {
		_, _, inEquip := s.player.FindEquippedItem(equip.InstanceID)
		if !inEquip {
			s.OpenEquipSocketPanel(equip.InstanceID)
			return
		}
		if equip.SocketCount <= 0 {
			s.SendNotice("仅限背包中的装备可开启凹槽，请先卸下")
			return
		}
	}
	if !equip.IsWing() && equip.SocketCount <= 0 {
		s.SendNotice(fmt.Sprintf("【%s】尚未开启凹槽，请先前往长安法宝大师处开启凹槽", equip.Name))
		return
	}

	// 先关闭残留的 Form 17，避免羽翼模式切回普通装备后仍保留羽毛过滤器
	resetPkt := protocol.NewPacket(protocol.OpInventoryAction)
	resetPkt.AddShort(74)
	_ = s.SendPacket(resetPkt)

	if equip.IsWing() {
		equip.SocketCount = config.MaxEquipmentSockets
	}
	s.sendInlayPanelData(equip)
}

// sendInlayPanelData 发送 Form 17 镶嵌面板数据（1009 SubCmd 73/144 与 2500）
func (s *GameSession) sendInlayPanelData(equip *Item) {
	if s.player == nil || equip == nil {
		return
	}
	equip.SyncMetaFromTemplate()
	if equip.IsCostume() {
		s.SendNotice("套装时装无法进行镶嵌")
		return
	}
	player.NormalizeItemLegacyGems(equip)

	isWing := equip.IsWing()
	if isWing {
		equip.SocketCount = config.MaxEquipmentSockets
		player.EnsureWingInlaidFeatherIDs(equip)
	}

	openPkt := protocol.NewPacket(protocol.OpInventoryAction)
	if isWing {
		openPkt.AddShort(144)
	} else {
		openPkt.AddShort(73)
	}
	openPkt.AddInt(int32(equip.InstanceID))
	_ = s.SendPacket(openPkt)

	qTier := equip.Quality
	if qTier < config.QualityCommon {
		qTier = config.QualityCommon
	}
	clientProto := config.ClientPrototypeID(equip.TemplateID, qTier)
	if equip.IsFabao() {
		clientProto = equip.FabaoProtoID()
	}
	entries := equip.BuildSocketEntries()

	iconPkt := protocol.NewPacket(protocol.OpUITextInjector)
	iconPkt.AddByte(0)
	iconPkt.AddInt(17001)
	iconPkt.AddShort(1)
	iconPkt.AddString(fmt.Sprintf("#%d@0", uint32(clientProto)))
	_ = s.SendPacket(iconPkt)

	titleText := fmt.Sprintf("*%d%s（凹槽 %d/%d）", forgeTitleColorDigit(qTier), equip.Name, len(entries), equip.SocketCount)
	if isWing {
		titleText = fmt.Sprintf("*%d%s", forgeTitleColorDigit(qTier), equip.Name)
	}
	titlePkt := protocol.NewPacket(protocol.OpUITextInjector)
	titlePkt.AddByte(0)
	titlePkt.AddInt(17002)
	titlePkt.AddShort(1)
	titlePkt.AddString(titleText)
	_ = s.SendPacket(titlePkt)

	socketCount := equip.SocketCount
	if socketCount > config.MaxEquipmentSockets {
		socketCount = config.MaxEquipmentSockets
	}
	cells := make([]string, 0, int(socketCount)*2)
	if isWing {
		gemMap := make(map[int8]InlaidGem, len(equip.InlaidGems))
		for _, gem := range equip.InlaidGems {
			if gem.SlotIndex > 0 && config.IsCraftedFeatherTemplateID(gem.GemID) {
				gemMap[gem.SlotIndex] = gem
			}
		}
		for slotIdx := int8(1); slotIdx <= socketCount; slotIdx++ {
			if gem, ok := gemMap[slotIdx]; ok {
				gemName := gem.Name
				if spec, found := config.GetCraftedFeatherSpec(gem.GemID); found && spec != nil && gemName == "" {
					gemName = spec.Name
				}
				cells = append(cells, fmt.Sprintf("#%d@0@%d", uint32(gem.GemID), int32(gem.InstanceID)))
				cells = append(cells, fmt.Sprintf("0%s", gemName))
			} else {
				cells = append(cells, "$5610000")
				cells = append(cells, "0未镶嵌")
			}
		}
	} else {
		slotMap := make(map[int8]config.SocketEntry, len(entries))
		for _, entry := range entries {
			slotMap[entry.SlotIndex] = entry
		}
		for slotIdx := int8(1); slotIdx <= socketCount; slotIdx++ {
			if entry, ok := slotMap[slotIdx]; ok && entry.GemID != 0 {
				gemProto := uint32(config.NormalizeGemTemplateID(entry.GemID))
				cells = append(cells, fmt.Sprintf("#%d@0@%d", gemProto, gemProto))
				cells = append(cells, fmt.Sprintf("3凹槽%d：%s %s+%d", slotIdx, entry.GemName, entry.StatName, entry.Value))
			} else {
				cells = append(cells, "$5610000")
				cells = append(cells, fmt.Sprintf("0凹槽%d：未镶嵌", slotIdx))
			}
		}
	}

	tablePkt := protocol.NewPacket(protocol.OpUITextInjector)
	tablePkt.AddByte(0)
	tablePkt.AddInt(17003)
	tablePkt.AddShort(1)
	tablePkt.AddString(strings.Join(cells, "_@"))
	_ = s.SendPacket(tablePkt)
}

// handleNativeInlayGem 处理 Form 17 镶嵌宝石（1009 SubCmd 71）
func (s *GameSession) handleNativeInlayGem(equipID, gemID int64, slotIdx int8) {
	if s.player == nil {
		return
	}
	equip, isEq, usedSlot, gemTpl, gemRemoved, removedGemID, err := s.player.InlayGemToSlot(equipID, gemID, slotIdx)
	if err != nil {
		s.SendNotice(err.Error())
		if cur, _, _, ok := s.player.FindEquipmentByInstanceID(equipID); ok && cur != nil && cur.SocketCount > 0 {
			s.sendInlayPanelData(cur)
		}
		return
	}

	if gemRemoved {
		s.panelUI.ClearRemovedItemRefs(removedGemID)
		s.sendInventoryRemovePacket(removedGemID)
	} else if remGem, remSlot, ok := s.player.FindBagItem(gemID); ok && remGem != nil {
		gridSlot := remSlot - 1
		if gridSlot < 0 {
			gridSlot = 0
		}
		s.sendItemSyncPacket(remGem, 0, gridSlot)
	}

	if isEq {
		if !equip.IsFabao() {
			s.sendItemSyncPacket(equip, int8(equip.Slot), 0)
		}
		s.syncSceneRealmBadge()
	} else if _, eqSlot, ok := s.player.FindBagItem(equip.InstanceID); ok && eqSlot > 0 {
		s.sendItemSyncPacket(equip, 0, eqSlot-1)
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.sendInlayPanelData(equip)
	s.SendNotice(fmt.Sprintf("镶嵌成功：【%s】凹槽 %d 已镶嵌【%s】（%s +%d）", equip.Name, usedSlot, gemTpl.Name, gemTpl.StatName, gemTpl.Value))
}

// handleNativeExtractGem 处理 Form 17 摘取宝石（1009 SubCmd 155）
func (s *GameSession) handleNativeExtractGem(equipID int64, slotIdx int8) {
	if s.player == nil {
		return
	}
	equip, isEq, gemTpl, err := s.player.ExtractGemFromSlot(equipID, slotIdx)
	if err != nil {
		s.SendNotice(err.Error())
		return
	}

	if gemTpl != nil {
		if retGem, retSlot, ok := s.player.FindBagItem(int64(gemTpl.TemplateID)); ok && retGem != nil {
			gridSlot := retSlot - 1
			if gridSlot < 0 {
				gridSlot = 0
			}
			s.sendItemSyncPacket(retGem, 0, gridSlot)
		}
	}
	if isEq {
		if !equip.IsFabao() {
			s.sendItemSyncPacket(equip, int8(equip.Slot), 0)
		}
		s.syncSceneRealmBadge()
	} else if _, eqSlot, ok := s.player.FindBagItem(equip.InstanceID); ok && eqSlot > 0 {
		s.sendItemSyncPacket(equip, 0, eqSlot-1)
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.sendInlayPanelData(equip)
	s.SendNotice(fmt.Sprintf("摘取成功：已将【%s】凹槽 %d 的【%s】取回随身背包", equip.Name, slotIdx, gemTpl.Name))
}

// handleNativeWingFeatherAction 处理 Form 17 羽翼羽毛镶嵌、替换与卸下（1009 SubCmd 145）
func (s *GameSession) handleNativeWingFeatherAction(wingID, featherID int64, slotIdx int8) {
	if s.player == nil {
		return
	}
	if cur, _, _, ok := s.player.FindEquipmentByInstanceID(wingID); ok && cur != nil {
		cur.SyncMetaFromTemplate()
		if !cur.IsWing() {
			if featherID == 0 {
				s.handleNativeExtractGem(wingID, slotIdx)
			} else {
				s.handleNativeInlayGem(wingID, featherID, slotIdx)
			}
			return
		}
	}
	if featherID == 0 {
		extracted, isEq, err := s.player.ExtractFeatherFromWingSlot(wingID, slotIdx)
		if err != nil {
			s.SendNotice(err.Error())
			if cur, _, _, ok := s.player.FindEquipmentByInstanceID(wingID); ok && cur != nil && cur.IsWing() {
				s.sendInlayPanelData(cur)
			}
			return
		}
		if extracted != nil {
			if _, eSlot, ok := s.player.FindBagItem(extracted.InstanceID); ok {
				s.sendItemSyncPacket(extracted, 0, eSlot-1)
			}
		}
		if wing, _, wSlot, ok := s.player.FindEquipmentByInstanceID(wingID); ok && wing != nil {
			if isEq {
				s.sendItemSyncPacket(wing, int8(wing.Slot), 0)
			} else {
				s.sendItemSyncPacket(wing, 0, wSlot-1)
			}
			s.sendInlayPanelData(wing)
		}
		s.SyncWealth()
		s.SyncVitals()
		_ = s.SavePlayer()
		if extracted != nil {
			s.SendNotice(fmt.Sprintf("卸下成功：已将凹槽 %d 的【%s】放回随身背包", slotIdx, extracted.Name))
		}
		return
	}

	replaced, inlaidName, isEq, err := s.player.InlayFeatherToWingSlot(wingID, featherID, slotIdx)
	if err != nil {
		s.SendNotice(err.Error())
		if cur, _, _, ok := s.player.FindEquipmentByInstanceID(wingID); ok && cur != nil && cur.IsWing() {
			s.sendInlayPanelData(cur)
		}
		return
	}

	s.sendInventoryRemovePacket(featherID)

	if replaced != nil {
		if _, rSlot, ok := s.player.FindBagItem(replaced.InstanceID); ok {
			s.sendItemSyncPacket(replaced, 0, rSlot-1)
		}
	}
	var wingName string
	if wing, _, wSlot, ok := s.player.FindEquipmentByInstanceID(wingID); ok && wing != nil {
		wingName = wing.Name
		if isEq {
			s.sendItemSyncPacket(wing, int8(wing.Slot), 0)
		} else {
			s.sendItemSyncPacket(wing, 0, wSlot-1)
		}
		s.sendInlayPanelData(wing)
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	if replaced != nil {
		s.SendNotice(fmt.Sprintf("替换成功：【%s】凹槽 %d 已替换为【%s】，原【%s】已放回随身背包", wingName, slotIdx, inlaidName, replaced.Name))
	} else {
		s.SendNotice(fmt.Sprintf("镶嵌成功：【%s】凹槽 %d 已镶嵌【%s】", wingName, slotIdx, inlaidName))
	}
}

// handleEquipItem 穿戴背包装备；若目标为法宝则直接佩戴至人物法宝空栏位，禁止装入普通装备栏
func (s *GameSession) handleEquipItem(instanceID int64) {
	if bagItem, _, ok := s.player.FindBagItem(instanceID); ok && bagItem != nil {
		bagItem.SyncMetaFromTemplate()
		if bagItem.IsFabao() {
			fb := s.player.EnsureFabao()
			targetSlot := -1
			for i := 0; i < FabaoEquipSlotCount; i++ {
				if fb.Slots[i] == nil {
					targetSlot = i
					break
				}
			}
			if targetSlot < 0 {
				s.SendNotice("人物法宝栏位已满，请前往人物法宝界面更换佩戴")
				return
			}
			equipped, _, _, err := s.player.EquipFabaoToSlot(instanceID, targetSlot)
			if err != nil {
				s.SendNotice(err.Error())
				return
			}
			_ = s.SendPacket(protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(equipped.InstanceID)))
			s.syncSceneRealmBadge()
			s.SyncVitals()
			s.sendCharacterSkillList()
			if int(s.player.EnsureFabao().DisplaySlot) == targetSlot {
				s.BroadcastFabaoAppearance()
			}
			_ = s.SavePlayer()
			s.SendNotice(fmt.Sprintf("已将【%s】佩戴至人物法宝第%d栏", equipped.Name, targetSlot+1))
			return
		}
	}

	beforeSets := EvaluateEquipmentSets(s.player.Equipment)
	equippedItem, oldItem, err := s.player.EquipItemFromBag(instanceID)
	if err != nil {
		s.SendSystemNotice(err.Error())
		return
	}

	s.sendItemSyncPacket(equippedItem, int8(equippedItem.Slot), 0)

	if oldItem != nil {
		_, bagSlot, _ := s.player.FindBagItem(oldItem.InstanceID)
		gridSlot := int16(0)
		if bagSlot > 0 {
			gridSlot = bagSlot - 1
		}
		s.sendItemSyncPacket(oldItem, 0, gridSlot)
	}

	if player.IsVisualEquipSlot(equippedItem.Slot) {
		var extraClear []int8
		if oldItem != nil && oldItem.Slot == EquipSlotWeapon {
			if oldClass, _, _ := player.ResolveWeaponVisualByItem(oldItem, s.player.SectCode); oldClass > 0 {
				extraClear = append(extraClear, oldClass)
			}
		}
		s.sendPlayerAppearance(extraClear...)
		s.broadcastPlayerAppearance(extraClear...)
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()

	afterSets := EvaluateEquipmentSets(s.player.Equipment)
	if player.HasNewEquipSetActivated(beforeSets, afterSets) {
		s.sendActiveSetActivationNotice()
	}

	power := s.player.CalculateCombatPower()
	s.SendSystemNotice(fmt.Sprintf("穿戴【%s】成功，当前战斗力：%d", equippedItem.Name, power))
}

// handleUnequipItem 卸下装备放回背包
func (s *GameSession) handleUnequipItem(slot int8, instanceID int64) {
	unequippedItem, err := s.player.UnequipItemToBag(EquipSlot(slot), instanceID)
	if err != nil {
		s.SendSystemNotice(err.Error())
		return
	}

	// slot == 0 写入背包 ax.a
	_, bagSlot, _ := s.player.FindBagItem(unequippedItem.InstanceID)
	gridSlot := int16(0)
	if bagSlot > 0 {
		gridSlot = bagSlot - 1
	}
	s.sendItemSyncPacket(unequippedItem, 0, gridSlot)

	// 下发 1009 SubCmd 6 通知客户端从已穿装备栏 ax.b 移除
	ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
	ackPkt.AddShort(6)
	ackPkt.AddInt(int32(unequippedItem.InstanceID))
	_ = s.SendPacket(ackPkt)

	if player.IsVisualEquipSlot(unequippedItem.Slot) {
		var extraClear []int8
		if unequippedItem.Slot == EquipSlotWeapon {
			if oldClass, _, _ := player.ResolveWeaponVisualByItem(unequippedItem, s.player.SectCode); oldClass > 0 {
				extraClear = append(extraClear, oldClass)
			}
		}
		if unequippedItem.IsCostume() {
			s.sendPlayerAppearanceWithFullReset(true, extraClear...)
			s.broadcastPlayerAppearanceWithFullReset(true, extraClear...)
		} else {
			s.sendPlayerAppearance(extraClear...)
			s.broadcastPlayerAppearance(extraClear...)
		}
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()

	s.SendSystemNotice(fmt.Sprintf("已卸下【%s】放回随身背包", unequippedItem.Name))
}

// handleDropBagItem 丢弃随身背包或材料背包物品并发送 1009 SubCmd 3 通知客户端移除
func (s *GameSession) handleDropBagItem(instanceID int64) {
	droppedItem, _, err := s.player.RemoveBagItem(instanceID)
	if err != nil {
		droppedItem, _, err = s.player.RemoveMaterialBagItem(instanceID)
	}
	if err != nil {
		s.SendFloatingNotice("背包中未找到该物品")
		s.SendSystemNotice("背包中未找到该物品")
		return
	}

	s.panelUI.ClearRemovedItemRefs(droppedItem.InstanceID)

	s.sendInventoryRemovePacket(droppedItem.InstanceID)

	_ = s.SavePlayer()
	notice := fmt.Sprintf("已丢弃【%s】", droppedItem.Name)
	s.SendFloatingNotice(notice)
	s.SendSystemNotice(notice)
	log.Printf("[inv] 玩家 %s 丢弃物品: %s (ID:%d)", s.player.Name, droppedItem.Name, droppedItem.InstanceID)
}

// handleUseConsumableItem 处理背包中使用药品或修为灵气道具（1009 SubCmd 4/5）
func (s *GameSession) handleUseConsumableItem(instanceID int64) {
	if s.player == nil {
		return
	}
	if item, _, ok := s.player.FindBagItem(instanceID); ok && item != nil &&
		item.Type != ItemTypeEquip && item.Slot == EquipSlotNone &&
		(item.InstanceID == instanceID || int32(item.InstanceID) == int32(instanceID)) &&
		config.IsCostumeReforgeCrystalID(item.TemplateID) {
		s.OpenCostumeReforgePanel(npc.CostumeReforgeNPCID)
		return
	}
	if item, _, ok := s.player.FindBagItem(instanceID); ok && item != nil &&
		item.Type == ItemTypeConsumable && item.Slot == EquipSlotNone &&
		(item.InstanceID == instanceID || int32(item.InstanceID) == int32(instanceID)) {
		if item.TemplateID == StatRespecPillTemplateID {
			s.useStatRespecPill(item.InstanceID)
			return
		}
		if config.IsWingWutongCrystalID(item.TemplateID) {
			s.OpenWingReforgePanel(npc.WingExpertNPCID)
			return
		}
		if config.IsMedusaEggID(item.TemplateID) {
			s.useMedusaEgg(item.InstanceID)
			return
		}
		if config.IsCurrencyConsumable(item.TemplateID) {
			totalCount := s.player.CountBagConsumableByTemplate(item.TemplateID)
			if totalCount > 1 {
				s.synthUI.PendingDialog = economy.SynthDialogNone
				s.yunyouUI.reset()
				s.synthUI.PendingBatchConsumableID = item.InstanceID
				s.openBatchConsumableDialog(item, totalCount)
				return
			}
		}
	}
	s.applyBagConsumableUse(instanceID, 1)
}

// useMedusaEgg 消耗背包中的小蛇怪宠物蛋并孵化宠物美杜莎
func (s *GameSession) useMedusaEgg(instanceID int64) {
	if s.player == nil {
		return
	}
	if s.IsInBattleLocked() {
		s.SendFloatingNotice("战斗中无法使用该物品")
		return
	}
	consumed, remaining, gridSlot, ok := s.player.ConsumeBagConsumableWithSync(instanceID)
	if !ok || consumed == nil {
		s.SendFloatingNotice("随身背包中未找到小蛇怪")
		return
	}
	if remaining <= 0 {
		s.sendInventoryRemovePacket(consumed.InstanceID)
	} else {
		s.sendItemSyncPacket(consumed, 0, gridSlot)
	}
	newPet := s.player.AddPetByModel(pet.MedusaModelID)
	s.sendPlayerPets()
	_ = s.SavePlayer()
	if newPet != nil && newPet.Active {
		msg := fmt.Sprintf("成功获得宠物【%s】并已出战！", newPet.Name)
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return
	}
	msg := fmt.Sprintf("成功获得宠物【%s】，可在宠物界面切换出战！", pet.MedusaName)
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)
}

func (s *GameSession) sendTaskDialogPacket(usData int16, idxTask int8, ucAction int8, txt string) {
	pkt := protocol.NewPacket(protocol.OpTaskDialog)
	pkt.AddShort(0)
	pkt.AddShort(0)
	pkt.AddInt(0)
	pkt.AddShort(usData)
	pkt.AddByte(idxTask)
	pkt.AddByte(ucAction)
	pkt.AddString(txt)
	_ = s.SendPacket(pkt)
}

// openBatchConsumableDialog 弹出 Form 6 数量输入框（OpCode 2032）用于批量使用修为/灵气道具
func (s *GameSession) openBatchConsumableDialog(item *Item, totalCount int32) {
	if s == nil || item == nil {
		return
	}
	if totalCount <= 0 {
		totalCount = item.Count
	}
	unitText := "使用后可直接获得对应属性"
	if spec, ok := config.GetPotionSpec(item.TemplateID); ok && spec != nil {
		if spec.GainCultivation > 0 && spec.GainAura > 0 {
			unitText = fmt.Sprintf("每个增加 %d 点修为、%d 点灵气", spec.GainCultivation, spec.GainAura)
		} else if spec.GainCultivation > 0 {
			unitText = fmt.Sprintf("每个增加 %d 点修为", spec.GainCultivation)
		} else if spec.GainAura > 0 {
			unitText = fmt.Sprintf("每个增加 %d 点灵气", spec.GainAura)
		}
	}
	prompt := fmt.Sprintf("背包中共拥有【%s】%d 个（%s）。请输入要使用的数量，或选择全部使用：", item.Name, totalCount, unitText)
	s.sendTaskDialogPacket(0, 0, 1, prompt)
	s.sendTaskDialogPacket(4, 0, 3, "")
	s.sendTaskDialogPacket(0, 1, 2, "确认使用（按输入数量）")
	s.sendTaskDialogPacket(0, 2, 2, fmt.Sprintf("全部使用（%d 个）", totalCount))
	s.sendTaskDialogPacket(0, 0, 100, "")
}

// handleTaskDialog 处理 Form 6 弹窗确认（OpCode 2032）
func (s *GameSession) handleTaskDialog(pkt *protocol.Packet) {
	s.mu.Lock()

	if s.stage != StageInWorld || s.player == nil || len(pkt.Elements) < 6 {
		s.mu.Unlock()
		return
	}
	idxTaskVal, okTask := pkt.GetInteger(4)
	ucActionVal, okAction := pkt.GetInteger(5)
	if !okTask || !okAction || ucActionVal != 101 {
		s.mu.Unlock()
		return
	}

	if s.warehouseUI.MenuOpen {
		s.handleWarehouseDialog(int8(idxTaskVal))
		s.mu.Unlock()
		return
	}

	if s.panelUI.HasPendingVipDialog() {
		s.handleVipTaskDialog(int8(idxTaskVal))
		s.mu.Unlock()
		return
	}

	if s.chefuUI.pendingDialog != chefuDialogNone {
		s.handleChefuDialog(int8(idxTaskVal))
		s.mu.Unlock()
		return
	}

	if s.yunyouUI.pendingDialog != yunyouDialogNone {
		rawInput, _ := pkt.GetString(6)
		s.handleYunyouPotentialDialog(int8(idxTaskVal), rawInput)
		s.mu.Unlock()
		return
	}

	if s.panelUI.HasPendingForgeDialog() {
		s.handleForgeDialog(int8(idxTaskVal))
		s.mu.Unlock()
		return
	}

	if s.panelUI.HasPendingWingExpertDialog() {
		s.handleWingExpertDialog(int8(idxTaskVal))
		s.mu.Unlock()
		return
	}

	if s.panelUI.HasPendingCostumeReforgeDialog() {
		s.handleCostumeReforgeDialog(int8(idxTaskVal))
		s.mu.Unlock()
		return
	}

	if s.fabaoMasterUI.PendingDialog != 0 {
		s.handleFabaoMasterDialog(int8(idxTaskVal))
		s.mu.Unlock()
		return
	}

	if s.panelUI.HasPendingEquipCraftDialog() {
		s.handleEquipCraftDialog(int8(idxTaskVal))
		s.mu.Unlock()
		return
	}

	if s.panelUI.HasPendingEquipSocketDialog() {
		s.handleEquipSocketDialog(int8(idxTaskVal))
		s.mu.Unlock()
		return
	}

	if s.synthUI.PendingDialog != economy.SynthDialogNone {
		rawInput, _ := pkt.GetString(6)
		s.handleMaterialSynthDialog(int8(idxTaskVal), rawInput)
		s.mu.Unlock()
		return
	}

	if s.towerUI.PendingDialog != 0 {
		towerState := s.towerUI
		s.towerUI.Reset()
		s.mu.Unlock()
		s.handleTowerDialogUnlocked(towerState, int8(idxTaskVal))
		return
	}

	if s.sixiangUI.PendingDialog != 0 {
		sixiangState := s.sixiangUI
		s.sixiangUI.Reset()
		s.mu.Unlock()
		s.handleSixiangDialogUnlocked(sixiangState, int8(idxTaskVal))
		return
	}

	defer s.mu.Unlock()

	instanceID := s.synthUI.PendingBatchConsumableID
	s.synthUI.PendingBatchConsumableID = 0
	if instanceID <= 0 {
		s.SendFloatingNotice("当前没有待确认的使用操作")
		return
	}

	item, _, ok := s.player.FindBagItem(instanceID)
	if !ok || item == nil || item.Type != ItemTypeConsumable || item.Slot != EquipSlotNone ||
		(item.InstanceID != instanceID && int32(item.InstanceID) != int32(instanceID)) {
		s.SendFloatingNotice("要使用的物品已不存在")
		return
	}

	totalCount := s.player.CountBagConsumableByTemplate(item.TemplateID)
	if totalCount <= 0 {
		totalCount = item.Count
	}

	var qty int32
	switch idxTaskVal {
	case 2:
		qty = totalCount
	case 1:
		rawInput, _ := pkt.GetString(6)
		trimmed := strings.TrimSpace(rawInput)
		if trimmed == "" {
			qty = 1
		} else {
			n, err := strconv.Atoi(trimmed)
			if err != nil || n <= 0 {
				s.SendFloatingNotice("请输入大于 0 的有效使用数量")
				return
			}
			if int32(n) > totalCount {
				s.SendFloatingNotice(fmt.Sprintf("数量超出持有上限，当前最多可使用 %d 个", totalCount))
				return
			}
			qty = int32(n)
		}
	default:
		return
	}

	s.applyBagConsumableUse(instanceID, qty)
}

func (s *GameSession) applyBagConsumableUse(instanceID int64, qty int32) {
	if s.player == nil {
		return
	}
	res, err := s.player.UseBagConsumableCount(instanceID, qty)
	if err != nil {
		s.SendSystemNotice(err.Error())
		s.SendFloatingNotice(err.Error())
		return
	}
	if len(res.RemovedIDs) > 0 || len(res.UpdatedItems) > 0 {
		for _, rmID := range res.RemovedIDs {
			s.sendInventoryRemovePacket(rmID)
		}
		for _, upd := range res.UpdatedItems {
			if upd.Item != nil {
				s.sendItemSyncPacket(upd.Item, 0, upd.GridSlot)
			}
		}
	} else if res.Remaining == 0 {
		s.sendInventoryRemovePacket(res.Item.InstanceID)
	} else {
		s.sendItemSyncPacket(res.Item, 0, res.GridSlot)
	}

	if res.CultivationGained > 0 || res.AuraGained > 0 {
		s.sendCharacterAttributesPanel()
		_ = s.SavePlayer()

		var notice string
		switch {
		case res.CultivationGained > 0 && res.AuraGained > 0:
			notice = fmt.Sprintf("使用 %d 个【%s】，获得 %d 修为、%d 灵气！", res.UsedCount, res.Item.Name, res.CultivationGained, res.AuraGained)
		case res.CultivationGained > 0:
			notice = fmt.Sprintf("使用 %d 个【%s】，获得 %d 修为！", res.UsedCount, res.Item.Name, res.CultivationGained)
		default:
			notice = fmt.Sprintf("使用 %d 个【%s】，获得 %d 灵气！", res.UsedCount, res.Item.Name, res.AuraGained)
		}
		s.SendFloatingNotice(notice)
		s.SendSystemNotice(notice)
		return
	}

	if res.AutoHPPoolAdded > 0 || res.AutoMPPoolAdded > 0 {
		s.SyncVitals()
		if res.PetHPRestored > 0 || res.PetMPRestored > 0 {
			s.syncActivePetVitals()
		}
		_ = s.SavePlayer()
		if s.panelUI.IsAdvancedStatusTabOpen() {
			s.refreshAdvancedPanelInPlace()
		}
		var notice string
		switch {
		case res.AutoHPPoolAdded > 0 && res.AutoMPPoolAdded > 0:
			notice = fmt.Sprintf("使用了【%s】，战后自动回血储备 +%d（当前 %d），自动回蓝储备 +%d（当前 %d）", res.Item.Name, res.AutoHPPoolAdded, res.AutoHPPoolTotal, res.AutoMPPoolAdded, res.AutoMPPoolTotal)
		case res.AutoHPPoolAdded > 0 && res.HPRestored > 0 && res.PetHPRestored > 0:
			notice = fmt.Sprintf("使用了【%s】，立即恢复气血 %d 点、宠物气血 %d 点，战后自动回血剩余储备：%d", res.Item.Name, res.HPRestored, res.PetHPRestored, res.AutoHPPoolTotal)
		case res.AutoHPPoolAdded > 0 && res.HPRestored > 0:
			notice = fmt.Sprintf("使用了【%s】，立即恢复气血 %d 点，战后自动回血剩余储备：%d", res.Item.Name, res.HPRestored, res.AutoHPPoolTotal)
		case res.AutoHPPoolAdded > 0 && res.PetHPRestored > 0:
			notice = fmt.Sprintf("使用了【%s】，立即恢复宠物气血 %d 点，战后自动回血剩余储备：%d", res.Item.Name, res.PetHPRestored, res.AutoHPPoolTotal)
		case res.AutoHPPoolAdded > 0:
			notice = fmt.Sprintf("使用了【%s】，获得 %d 点战后自动回血储备（当前剩余：%d）", res.Item.Name, res.AutoHPPoolAdded, res.AutoHPPoolTotal)
		case res.MPRestored > 0 && res.PetMPRestored > 0:
			notice = fmt.Sprintf("使用了【%s】，立即恢复法力 %d 点、宠物真气 %d 点，战后自动回蓝剩余储备：%d", res.Item.Name, res.MPRestored, res.PetMPRestored, res.AutoMPPoolTotal)
		case res.MPRestored > 0:
			notice = fmt.Sprintf("使用了【%s】，立即恢复法力 %d 点，战后自动回蓝剩余储备：%d", res.Item.Name, res.MPRestored, res.AutoMPPoolTotal)
		case res.PetMPRestored > 0:
			notice = fmt.Sprintf("使用了【%s】，立即恢复宠物真气 %d 点，战后自动回蓝剩余储备：%d", res.Item.Name, res.PetMPRestored, res.AutoMPPoolTotal)
		default:
			notice = fmt.Sprintf("使用了【%s】，获得 %d 点战后自动回蓝储备（当前剩余：%d）", res.Item.Name, res.AutoMPPoolAdded, res.AutoMPPoolTotal)
		}
		s.SendFloatingNotice(notice)
		s.SendSystemNotice(notice)
		return
	}

	s.SyncVitals()
	_ = s.SavePlayer()

	switch {
	case res.HPRestored > 0 && res.MPRestored > 0:
		s.SendSystemNotice(fmt.Sprintf("使用了【%s】，恢复了 %d 点气血、%d 点法力", res.Item.Name, res.HPRestored, res.MPRestored))
	case res.HPRestored > 0:
		s.SendSystemNotice(fmt.Sprintf("使用了【%s】，恢复了 %d 点气血", res.Item.Name, res.HPRestored))
	default:
		s.SendSystemNotice(fmt.Sprintf("使用了【%s】，恢复了 %d 点法力", res.Item.Name, res.MPRestored))
	}
}

func (s *GameSession) sendPostBattleAutoRestoreNotice(res PostBattleAutoRestoreResult) {
	if s == nil {
		return
	}
	if res.HPRestored > 0 || res.PetHPRestored > 0 {
		var detail string
		switch {
		case res.HPRestored > 0 && res.PetHPRestored > 0:
			detail = fmt.Sprintf("大红药包自动恢复气血 %d 点、宠物气血 %d 点", res.HPRestored, res.PetHPRestored)
		case res.HPRestored > 0:
			detail = fmt.Sprintf("大红药包自动恢复气血 %d 点", res.HPRestored)
		default:
			detail = fmt.Sprintf("大红药包自动恢复宠物气血 %d 点", res.PetHPRestored)
		}
		if res.HPExhausted {
			s.SendSystemNotice(detail + "（储备已耗尽）。")
		} else {
			s.SendSystemNotice(fmt.Sprintf("%s（剩余储备：%d）。", detail, res.HPRemaining))
		}
	}
	if res.MPRestored > 0 || res.PetMPRestored > 0 {
		var detail string
		switch {
		case res.MPRestored > 0 && res.PetMPRestored > 0:
			detail = fmt.Sprintf("大蓝药包自动恢复法力 %d 点、宠物真气 %d 点", res.MPRestored, res.PetMPRestored)
		case res.MPRestored > 0:
			detail = fmt.Sprintf("大蓝药包自动恢复法力 %d 点", res.MPRestored)
		default:
			detail = fmt.Sprintf("大蓝药包自动恢复宠物真气 %d 点", res.PetMPRestored)
		}
		if res.MPExhausted {
			s.SendSystemNotice(detail + "（储备已耗尽）。")
		} else {
			s.SendSystemNotice(fmt.Sprintf("%s（剩余储备：%d）。", detail, res.MPRemaining))
		}
	}
}

// sendBagCapacityAndWealthSync 同步背包扩容编码与货币余额（OpCode 1017）
func (s *GameSession) sendBagCapacityAndWealthSync() {
	if s.player == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpPlayerWealth)
	pkt.AddByte(0)
	pkt.AddInt(s.player.CharID)
	pkt.AddInt(4)
	pkt.AddInt(9)
	pkt.AddInt(int32(s.player.BagExpandCode()))
	s.appendCurrencyAttrs(pkt)
	_ = s.SendPacket(pkt)
}

// handleExpandBag 处理背包扩容请求
func (s *GameSession) handleExpandBag(bagTabType int8) {
	if s.player == nil {
		return
	}
	cost, newCap, tabName, err := s.player.ExpandBagTab(bagTabType)
	s.sendBagCapacityAndWealthSync()
	if err != nil {
		s.SendSystemNotice(err.Error())
		return
	}

	_ = s.SavePlayer()
	s.SendSystemNotice(fmt.Sprintf("%s扩容成功！消耗 %d 仙晶，当前容量 %d 格。", tabName, cost, newCap))
	log.Printf("[inv] 玩家 %s 扩容%s: tab=%d cost=%d cap=%d code=%d", s.player.Name, tabName, bagTabType, cost, newCap, s.player.BagExpandCode())
}

// handleSplitBagItem 拆分随身背包或材料背包中的可堆叠物品（OpCode 1009 SubCmd 135）
func (s *GameSession) handleSplitBagItem(instanceID int64, splitCount int32, targetGridSlot int16) {
	if s.player == nil {
		return
	}
	res, err := s.player.SplitBagItem(instanceID, splitCount, targetGridSlot)
	if err != nil {
		s.SendSystemNotice(err.Error())
		return
	}
	if res.Source.Item != nil {
		s.sendItemSyncPacket(res.Source.Item, 0, res.Source.GridSlot)
	}
	if res.Created.Item != nil {
		s.sendItemSyncPacket(res.Created.Item, 0, res.Created.GridSlot)
	}
	_ = s.SavePlayer()
	log.Printf("[inv] 玩家 %s 拆分物品: src=%d(%d) -> new=%d(%d) grid=%d mat=%v",
		s.player.Name, res.Source.Item.InstanceID, res.Source.Item.Count,
		res.Created.Item.InstanceID, res.Created.Item.Count, res.Created.GridSlot, res.FromMaterial)
}

// handleOrganizeBag 整理背包，合并同类堆叠并将物品靠后排列（OpCode 1009 SubCmd 56）
func (s *GameSession) handleOrganizeBag(bagTabType int8) {
	if s.player == nil {
		return
	}
	res := s.player.OrganizeBagTabWithResult(bagTabType)
	_ = s.SavePlayer()

	for _, rmID := range res.RemovedIDs {
		s.sendInventoryRemovePacket(rmID)
	}

	for _, entry := range res.Synced {
		if entry.Item == nil {
			continue
		}
		if res.UpdatedIDs[entry.Item.InstanceID] {
			s.sendItemSyncPacket(entry.Item, 0, entry.GridSlot)
		}
		rspPkt := protocol.NewPacket(protocol.OpInventoryAction)
		rspPkt.AddShort(56)
		rspPkt.AddInt(int32(entry.Item.InstanceID))
		rspPkt.AddShort(entry.GridSlot)
		_ = s.SendPacket(rspPkt)
	}
	log.Printf("[inv] 玩家 %s 整理背包 tab=%d count=%d merged_removed=%d", s.player.Name, bagTabType, len(res.Synced), len(res.RemovedIDs))
}

func formatUnknownItem(itemID int32) string {
	return fmt.Sprintf("修真灵物 (编号 %d)_*9位置：*0随身_*9品质：*5上品_*9描述：*0天地造化所钟之物，蕴含无上修真玄机。_*2可仙晶寄售", itemID)
}
