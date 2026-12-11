package app

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

var _ npc.ForgeMenuBridge = (*GameSession)(nil)

// Form 188 装备锻造与装备融合面板及控件编号
const (
	ForgeFormID   int32 = 188
	ForgeFormBase int32 = 188000

	ForgeBagGridTable   int32 = 188005
	ForgeUpperSlotTable int32 = 188006
	ForgeGemSlotTable   int32 = 188007
	ForgeSoftLeft       int32 = 188012
	ForgeSoftRight      int32 = 188013

	ForgeTitleLabel    int32 = 188031
	ForgeSilverLabel   int32 = 188036
	ForgeFuseMainLabel int32 = 188037
	ForgeFuseSacLabel  int32 = 188038

	ForgeBtnQuality   int32 = 188046
	ForgeBtnEnhance   int32 = 188047
	ForgeBtnAppraise  int32 = 188048
	ForgeBtnInspect   int32 = 188049
	ForgeBtnUnload    int32 = 188050
	ForgeBtnSocket    int32 = 188051
	ForgeBtnInlay     int32 = 188052
	ForgeBtnDowngrade int32 = 188053
	ForgeBtnFuse      int32 = 188054

	forgeDialogNone int8 = 0
	forgeDialogMain int8 = 1

	forgeSubViewUpgrade int8 = 0
	forgeSubViewFuse    int8 = 1

	forgeBagGridCols           = int(BagSlotsPerRow)
	forgeUpperPopupMenuSpec    = "升级@1_降级@7_提升品质@2_鉴定@3_开凹槽@4_查看@5_取下@6"
	forgeBagPopupMenuSpec      = "放入@1_查看@2"
	forgeGemPopupMenuSpec      = "镶嵌@1_查看@2_取下@3"
	forgeFuseSlotPopupMenuSpec = "查看@1_取下@2"
	forgeFuseBagPopupMenuSpec  = "设为主装@1_设为被融合@2_查看@3"
)

func forgeRel(id int32) int8 {
	return int8(id - ForgeFormBase)
}

func isForgeFormResource(resourceID int32) bool {
	return resourceID == ForgeFormID || (resourceID >= ForgeFormBase && resourceID < ForgeFormBase+1000)
}

// OpenForgeMenu 打开天工铸造师 Form 6 功能选择菜单（装备升级 / 装备融合）
func (s *GameSession) OpenForgeMenu(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	s.synthUI.pendingDialog = synthDialogNone
	s.synthUI.pendingBatchConsumableID = 0
	s.warehouseUI.reset()
	s.equipCraftUI.pendingDialog = equipCraftDialogNone
	s.clearSilverFallbackConfirm()

	s.forgeUI.pendingDialog = forgeDialogMain
	if npcID > 0 {
		s.forgeUI.npcID = npcID
	} else {
		s.forgeUI.npcID = 70038
	}

	s.sendTaskDialogPacket(0, 0, 1, "炉火纯青淬百炼，凡铁亦能化仙兵！少侠今日需要办理哪项铸造业务？")
	s.sendTaskDialogPacket(0, 1, 2, "装备升级")
	s.sendTaskDialogPacket(0, 2, 2, "装备融合")
	s.sendTaskDialogPacket(0, 3, 2, "再见。")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) handleForgeDialog(idxTask int8) {
	if s == nil || s.player == nil {
		return
	}
	npcID := s.forgeUI.npcID
	s.forgeUI.pendingDialog = forgeDialogNone
	npcDef, _ := npc.GetNPC(npcID)
	switch idxTask {
	case 1:
		s.OpenForgeWorkshop(npcDef)
	case 2:
		s.OpenForgeFuseWorkshop(npcDef)
	}
}

// OpenForgeWorkshop 打开装备升级与锻造工坊界面（Form 188）
func (s *GameSession) OpenForgeWorkshop(npcDef *npc.Definition) bool {
	if s == nil || s.player == nil {
		return false
	}

	s.closeMutuallyExclusivePanels()
	s.forgeUI.reset()
	s.forgeUI.pageOpen = true
	s.forgeUI.subView = forgeSubViewUpgrade
	if npcDef != nil && npcDef.ID > 0 {
		s.forgeUI.npcID = npcDef.ID
	} else {
		s.forgeUI.npcID = 70038
	}

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(ForgeFormID)
	_ = s.SendPacket(closeOld)

	uiBytes := BuildForgeWorkshopUI(forgeBagRowCount(s.player))
	zipBytes := ZipStoredBytes("188.ui", uiBytes)

	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(ForgeFormID)
	openPkt.AddByte(3)
	openPkt.AddString(forgeUpperPopupMenuSpec)
	openPkt.AddString(forgeBagPopupMenuSpec)
	openPkt.AddString(forgeGemPopupMenuSpec)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(forgePlainFlagsPacket())
	s.refreshForgeStateInPlace()
	return true
}

// forgeBagRowCount 按随身背包容量计算锻造面板网格行数（3-6 行）
func forgeBagRowCount(p *Player) int {
	capSlots := int(DefaultBagCapacity)
	if p != nil && p.Bag != nil && p.Bag.Capacity > 0 {
		capSlots = int(p.Bag.Capacity)
	}
	rows := (capSlots + forgeBagGridCols - 1) / forgeBagGridCols
	minRows := int(DefaultBagRows)
	maxRows := int(DefaultBagRows) + int(MaxBagExpandCount)
	if rows < minRows {
		return minRows
	}
	if rows > maxRows {
		return maxRows
	}
	return rows
}

// BuildForgeWorkshopUI 构建 Form 188 锻造界面布局
func BuildForgeWorkshopUI(bagRows int) []byte {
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

	writeUITable(body, ForgeUpperSlotTable, forgeRel(ForgeBtnInspect), forgeRel(ForgeBtnEnhance), forgeRel(ForgeGemSlotTable), forgeRel(ForgeGemSlotTable), 68, 30, 20, 20, []int16{20}, []int8{20}, uiFlagButton)
	widgetCount++
	writeUITable(body, ForgeGemSlotTable, forgeRel(ForgeBtnUnload), forgeRel(ForgeBtnAppraise), forgeRel(ForgeUpperSlotTable), forgeRel(ForgeUpperSlotTable), 152, 30, 20, 20, []int16{20}, []int8{20}, uiFlagButton)
	widgetCount++

	writeUILabel(body, ForgeBtnEnhance, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBtnAppraise), forgeRel(ForgeBtnQuality), forgeRel(ForgeBtnDowngrade), 12, 54, 68, 22, uiFlagButton, "升级")
	widgetCount++
	writeUILabel(body, ForgeBtnDowngrade, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBtnSocket), forgeRel(ForgeBtnEnhance), forgeRel(ForgeBtnQuality), 86, 54, 68, 22, uiFlagButton, "降级")
	widgetCount++
	writeUILabel(body, ForgeBtnQuality, forgeRel(ForgeGemSlotTable), forgeRel(ForgeBtnInlay), forgeRel(ForgeBtnDowngrade), forgeRel(ForgeBtnEnhance), 160, 54, 68, 22, uiFlagButton, "提升品质")
	widgetCount++

	writeUILabel(body, ForgeBtnAppraise, forgeRel(ForgeBtnEnhance), forgeRel(ForgeBagGridTable), forgeRel(ForgeBtnInlay), forgeRel(ForgeBtnSocket), 12, 79, 68, 22, uiFlagButton, "鉴定")
	widgetCount++
	writeUILabel(body, ForgeBtnSocket, forgeRel(ForgeBtnDowngrade), forgeRel(ForgeBagGridTable), forgeRel(ForgeBtnAppraise), forgeRel(ForgeBtnInlay), 86, 79, 68, 22, uiFlagButton, "开启凹槽")
	widgetCount++
	writeUILabel(body, ForgeBtnInlay, forgeRel(ForgeBtnQuality), forgeRel(ForgeBagGridTable), forgeRel(ForgeBtnSocket), forgeRel(ForgeBtnAppraise), 160, 79, 68, 22, uiFlagButton, "镶嵌宝石")
	widgetCount++

	writeUILabel(body, ForgeSilverLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 20, 105, 200, 15, uiFlagVisible, "银两：0")
	widgetCount++
	writeUILabel(body, ForgeTitleLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 20, 122, 200, 15, uiFlagVisible, "名称：")
	widgetCount++

	cellH := int8(20)
	btnOffset := int16(8)
	btnH := int16(24)
	if bagRows >= maxRows {
		cellH = 19
		btnOffset = 4
		btnH = 22
	}
	cols := make([]int16, forgeBagGridCols)
	for i := range cols {
		cols[i] = 20
	}
	rows := make([]int8, bagRows)
	for i := range rows {
		rows[i] = cellH
	}
	gridY := int16(140)
	gridH := int16(bagRows) * int16(cellH)
	btnY := gridY + gridH + btnOffset
	writeUITable(body, ForgeBagGridTable, forgeRel(ForgeBtnSocket), forgeRel(ForgeBtnInspect), uiNoNeighbor, uiNoNeighbor, 30, gridY, 180, gridH, cols, rows, uiFlagButton)
	widgetCount++

	writeUILabel(body, ForgeBtnInspect, forgeRel(ForgeBagGridTable), forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBtnUnload), forgeRel(ForgeBtnUnload), 17, btnY, 84, btnH, uiFlagButton, "查看属性")
	widgetCount++
	writeUILabel(body, ForgeBtnUnload, forgeRel(ForgeBagGridTable), forgeRel(ForgeGemSlotTable), forgeRel(ForgeBtnInspect), forgeRel(ForgeBtnInspect), 140, btnY, 84, btnH, uiFlagButton, "取下装备")
	widgetCount++

	writeUILabel(body, ForgeSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, ForgeSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	writeUIFormHeader(out, ForgeFormBase, 1, SkillFormWidth, SkillFormHeight, forgeRel(ForgeBagGridTable), 12, 13, SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// forgePlainFlagsPacket 仅对文字标签启用无框标记，保留表格线框与选中框
func forgePlainFlagsPacket() *protocol.Packet {
	plainLabels := []int32{
		ForgeSilverLabel,
		ForgeTitleLabel,
	}

	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(ForgeFormID)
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

// buildForgeBagGridCells 按背包格位顺序排列网格，越界格顺延填入空位
func (s *GameSession) buildForgeBagGridCells() []*Item {
	totalSlots := forgeBagRowCount(s.player) * forgeBagGridCols
	grid := make([]*Item, totalSlots)
	if s.player == nil || s.player.Bag == nil {
		return grid
	}

	type overflowEntry struct {
		slot int16
		item *Item
	}
	var overflow []overflowEntry

	s.player.Bag.mu.RLock()
	for slotIdx, it := range s.player.Bag.Slots {
		if it == nil {
			continue
		}
		if slotIdx >= 1 && int(slotIdx) <= totalSlots {
			grid[slotIdx-1] = it
		} else {
			overflow = append(overflow, overflowEntry{slot: slotIdx, item: it})
		}
	}
	s.player.Bag.mu.RUnlock()

	if len(overflow) > 0 {
		sort.Slice(overflow, func(i, j int) bool {
			return overflow[i].slot < overflow[j].slot
		})
		idx := 0
		for _, entry := range overflow {
			for idx < totalSlots && grid[idx] != nil {
				idx++
			}
			if idx >= totalSlots {
				break
			}
			grid[idx] = entry.item
			idx++
		}
	}
	return grid
}

func forgeTitleColorDigit(qualityTier int8) int {
	switch qualityTier {
	case config.QualityGood:
		return 3
	case config.QualityFine:
		return 4
	case config.QualityExquisite:
		return 7
	case config.QualityImmortal:
		return 5
	default:
		return 0
	}
}

func (s *GameSession) refreshForgeStateInPlace() {
	if s.player == nil {
		return
	}

	var selected *Item
	if s.forgeUI.targetID > 0 {
		if it, _, ok := s.player.FindBagItem(s.forgeUI.targetID); ok && it != nil {
			selected = it
		} else {
			s.forgeUI.targetID = 0
		}
	}

	var selectedGem *Item
	if s.forgeUI.gemID > 0 {
		if it, _, ok := s.player.FindBagItem(s.forgeUI.gemID); ok && it != nil && config.IsGemTemplateID(it.TemplateID) && it.Count > 0 {
			selectedGem = it
		} else {
			s.forgeUI.gemID = 0
		}
	}

	chromePkt := protocol.NewPacket(protocol.OpUITextInjector)
	chromePkt.AddByte(0)
	chromePkt.AddInt(ForgeFormBase)
	chromePkt.AddShort(1)
	chromePkt.AddString("装备锻造_@操作_@返回")
	_ = s.SendPacket(chromePkt)

	upperSpec := "&"
	gemSpec := "&"
	titleText := "9名称："
	if selected != nil {
		selected.SyncMetaFromTemplate()
		qTier := selected.Quality
		if qTier < config.QualityCommon {
			qTier = config.QualityCommon
		}
		clientProto := config.ClientPrototypeID(selected.TemplateID, qTier)
		upperSpec = fmt.Sprintf("#%d@0@0@%d", uint32(clientProto), selected.InstanceID)

		gemSuffix := ""
		if selectedGem != nil {
			if selectedGem.Count > 1 {
				gemSuffix = fmt.Sprintf(" +%s x%d", selectedGem.Name, selectedGem.Count)
			} else {
				gemSuffix = " +" + selectedGem.Name
			}
		}
		realmSuffix := ""
		if selected.Slot == EquipSlotWing {
			realmSuffix = " " + config.WingRealmLayerText(selected.RequiredLevel, selected.WingLayer)
		}
		titleText = fmt.Sprintf("%d名称：%s(%d级%s 凹槽%d/%d)%s", forgeTitleColorDigit(qTier), selected.Name, selected.RequiredLevel, realmSuffix, selected.SocketCount, config.MaxEquipmentSockets, gemSuffix)
	} else if selectedGem != nil {
		if selectedGem.Count > 1 {
			titleText = fmt.Sprintf("9灵石：%s x%d", selectedGem.Name, selectedGem.Count)
		} else {
			titleText = fmt.Sprintf("9灵石：%s", selectedGem.Name)
		}
	}

	if selectedGem != nil {
		badge := int32(0)
		if selectedGem.Count > 1 {
			badge = selectedGem.Count
		}
		gemProto := config.NormalizeGemTemplateID(selectedGem.TemplateID)
		gemSpec = fmt.Sprintf("#%d@%d@2@%d", uint32(gemProto), badge, selectedGem.InstanceID)
	}

	silverText := fmt.Sprintf("9储备:%d  银两:%d", s.player.GetReserveCoins(), s.player.GetSilver())

	upperPkt := protocol.NewPacket(protocol.OpUITextInjector)
	upperPkt.AddByte(0)
	upperPkt.AddInt(ForgeUpperSlotTable)
	upperPkt.AddShort(1)
	upperPkt.AddString(upperSpec)
	_ = s.SendPacket(upperPkt)

	gemPkt := protocol.NewPacket(protocol.OpUITextInjector)
	gemPkt.AddByte(0)
	gemPkt.AddInt(ForgeGemSlotTable)
	gemPkt.AddShort(1)
	gemPkt.AddString(gemSpec)
	_ = s.SendPacket(gemPkt)

	s.sendForgeLabelText(ForgeSilverLabel, silverText)
	s.sendForgeLabelText(ForgeTitleLabel, titleText)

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
		} else {
			cProto = config.NormalizeGemTemplateID(it.TemplateID)
		}
		badge := int32(0)
		if it.Count > 1 {
			badge = it.Count
		}
		cells[i] = fmt.Sprintf("#%d@%d@1@%d", uint32(cProto), badge, it.InstanceID)
	}

	bagGridPkt := protocol.NewPacket(protocol.OpUITextInjector)
	bagGridPkt.AddByte(0)
	bagGridPkt.AddInt(ForgeBagGridTable)
	bagGridPkt.AddShort(1)
	bagGridPkt.AddString(strings.Join(cells, "_@"))
	_ = s.SendPacket(bagGridPkt)
}

func (s *GameSession) sendForgeNotice(msg string) {
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
}

func (s *GameSession) sendForgeLabelText(widgetID int32, text string) {
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(widgetID)
	pkt.AddShort(1)
	pkt.AddString(text)
	_ = s.SendPacket(pkt)
}

// sendForgeItemDetail 复用物品详情逻辑下发 Form 9（OpCode 1032）
func (s *GameSession) sendForgeItemDetail(item *Item) {
	if s.player == nil || item == nil {
		return
	}

	var protoID int32
	var desc string
	if item.InstanceID > 0 {
		protoID, desc = resolveItemDetail(s.player, int32(item.InstanceID))
	} else {
		protoID, desc = formatItemDetailSnapshot(item, s.player.effectiveSectCode())
	}

	resPkt := protocol.NewPacket(protocol.OpItemDetail)
	resPkt.AddByte(1)
	resPkt.AddInt(protoID)
	resPkt.AddString(desc)
	_ = s.SendPacket(resPkt)
}

func (s *GameSession) forgeInspectTarget() {
	targetID := s.forgeUI.targetID
	if targetID <= 0 {
		targetID = s.forgeUI.gemID
	}
	if targetID <= 0 {
		s.sendForgeNotice("请先放入装备，或点击下方背包物品选择查看")
		s.refreshForgeStateInPlace()
		return
	}
	it, _, ok := s.player.FindBagItem(targetID)
	if !ok || it == nil {
		if targetID == s.forgeUI.targetID {
			s.forgeUI.targetID = 0
		}
		if targetID == s.forgeUI.gemID {
			s.forgeUI.gemID = 0
		}
		s.sendForgeNotice("未在背包中找到该装备，请重新放入")
		s.refreshForgeStateInPlace()
		return
	}
	s.sendForgeItemDetail(it)
}

func (s *GameSession) closeForgePage() {
	s.forgeUI.close()
	s.clearSilverFallbackConfirm()

	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(5)
	closePkt.AddInt(ForgeFormID)
	_ = s.SendPacket(closePkt)
}

func forgeQualityCost(item *Item) int64 {
	req := int64(item.RequiredLevel)
	if req <= 0 {
		req = 1
	}
	tier := int64(item.Quality)
	if tier < 1 {
		tier = 1
	}
	return (req*150 + 500) * tier
}

func forgeLevelTierCost(nextTpl *config.EquipmentTemplate) int64 {
	if nextTpl != nil && nextTpl.PriceSilver > 0 {
		return int64(nextTpl.PriceSilver)
	}
	if nextTpl != nil {
		return int64(nextTpl.RequiredLevel)*150 + 500
	}
	return 1000
}

func forgeAppraiseCost(item *Item) int64 {
	req := int64(item.RequiredLevel)
	if req <= 0 {
		req = 1
	}
	return req*50 + 100
}

func forgeSocketCost(nextSlot int8) int64 {
	if nextSlot <= 0 {
		nextSlot = 1
	}
	return int64(nextSlot) * 1000
}

func (s *GameSession) handleForgeUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}
	if !s.forgeUI.pageOpen {
		s.forgeUI.pageOpen = true
	}

	if s.forgeUI.subView == forgeSubViewFuse {
		s.handleForgeFuseUIForm(pkt, resourceID, extra)
		return
	}

	if resourceID == ForgeSoftRight || resourceID == SkillSoftRight {
		s.closeForgePage()
		return
	}

	if resourceID == ForgeSoftLeft {
		if s.forgeUI.targetID <= 0 {
			s.sendForgeNotice("请先选择背包装备")
			s.refreshForgeStateInPlace()
		} else {
			s.forgeUpgradeLevelTier(s.forgeUI.targetID)
		}
		return
	}

	switch resourceID {
	case ForgeBagGridTable:
		s.handleForgeBagCellClick(pkt, extra)
	case ForgeUpperSlotTable:
		s.handleForgeUpperBoxClick(pkt, extra)
	case ForgeGemSlotTable:
		s.handleForgeGemBoxClick(pkt, extra)
	case ForgeBtnEnhance:
		s.forgeUpgradeLevelTier(s.forgeUI.targetID)
	case ForgeBtnDowngrade:
		s.forgeDowngradeLevelTier(s.forgeUI.targetID)
	case ForgeBtnQuality:
		s.forgeUpgradeQuality(s.forgeUI.targetID)
	case ForgeBtnAppraise:
		s.forgeAppraiseItem(s.forgeUI.targetID)
	case ForgeBtnSocket:
		s.forgeOpenSocket(s.forgeUI.targetID)
	case ForgeBtnInlay:
		s.forgeInlayGem(s.forgeUI.targetID, s.forgeUI.gemID)
	case ForgeBtnInspect:
		s.clearSilverFallbackConfirm()
		s.forgeInspectTarget()
	case ForgeBtnUnload:
		s.clearSilverFallbackConfirm()
		s.forgeUI.targetID = 0
		s.forgeUI.gemID = 0
		s.refreshForgeStateInPlace()
	default:
		s.refreshForgeStateInPlace()
	}
}

func (s *GameSession) handleForgeBagCellClick(pkt *protocol.Packet, extra int32) {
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
		s.sendForgeNotice("该格子为空")
		s.refreshForgeStateInPlace()
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	if actionCode == 2 {
		s.clearSilverFallbackConfirm()
		s.sendForgeItemDetail(selected)
		return
	}

	s.clearSilverFallbackConfirm()
	if selected.Type == ItemTypeEquip || selected.Slot != EquipSlotNone {
		s.forgeUI.targetID = selected.InstanceID
		s.refreshForgeStateInPlace()
		return
	}

	if config.IsGemTemplateID(selected.TemplateID) && selected.Count > 0 {
		s.forgeUI.gemID = selected.InstanceID
		s.refreshForgeStateInPlace()
		return
	}

	s.sendForgeNotice("只能放入装备或镶嵌灵石")
	s.refreshForgeStateInPlace()
}

func (s *GameSession) handleForgeUpperBoxClick(pkt *protocol.Packet, extra int32) {
	if s.forgeUI.targetID <= 0 {
		s.sendForgeNotice("请先选择背包装备")
		s.refreshForgeStateInPlace()
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	if extra != 0 && actionCode == 0 {
		s.refreshForgeStateInPlace()
		return
	}

	switch actionCode {
	case 1:
		s.forgeUpgradeLevelTier(s.forgeUI.targetID)
	case 7:
		s.forgeDowngradeLevelTier(s.forgeUI.targetID)
	case 2:
		s.forgeUpgradeQuality(s.forgeUI.targetID)
	case 3:
		s.forgeAppraiseItem(s.forgeUI.targetID)
	case 4:
		s.forgeOpenSocket(s.forgeUI.targetID)
	case 5:
		s.clearSilverFallbackConfirm()
		s.forgeInspectTarget()
	case 6:
		s.clearSilverFallbackConfirm()
		s.forgeUI.targetID = 0
		s.refreshForgeStateInPlace()
	default:
		s.refreshForgeStateInPlace()
	}
}

func (s *GameSession) handleForgeGemBoxClick(pkt *protocol.Packet, extra int32) {
	if s.forgeUI.gemID <= 0 {
		s.sendForgeNotice("请先在下方背包选择要镶嵌的灵石")
		s.refreshForgeStateInPlace()
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	if extra != 0 && actionCode == 0 {
		s.refreshForgeStateInPlace()
		return
	}

	switch actionCode {
	case 1:
		s.forgeInlayGem(s.forgeUI.targetID, s.forgeUI.gemID)
	case 2:
		s.clearSilverFallbackConfirm()
		if it, _, ok := s.player.FindBagItem(s.forgeUI.gemID); ok && it != nil {
			s.sendForgeItemDetail(it)
		} else {
			s.forgeUI.gemID = 0
			s.refreshForgeStateInPlace()
		}
	case 3:
		s.clearSilverFallbackConfirm()
		s.forgeUI.gemID = 0
		s.refreshForgeStateInPlace()
	default:
		s.refreshForgeStateInPlace()
	}
}

func (s *GameSession) forgeUpgradeQuality(instanceID int64) {
	if instanceID <= 0 {
		s.sendForgeNotice("请先选择背包装备")
		s.refreshForgeStateInPlace()
		return
	}
	if _, _, inEquip := s.player.FindEquippedItem(instanceID); inEquip {
		s.sendForgeNotice("仅限背包中的装备可提升品质，请先卸下")
		s.refreshForgeStateInPlace()
		return
	}
	item, _, ok := s.player.FindBagItem(instanceID)
	if !ok || item == nil {
		s.sendForgeNotice("未在背包中找到该装备，请重新放入")
		s.forgeUI.targetID = 0
		s.refreshForgeStateInPlace()
		return
	}

	item.SyncMetaFromTemplate()
	if item.Quality >= config.QualityImmortal {
		s.sendForgeNotice(fmt.Sprintf("%s 已达仙品最高品质", item.Name))
		s.refreshForgeStateInPlace()
		return
	}

	cost := forgeQualityCost(item)
	actionKey := fmt.Sprintf("forge:quality:%d:%d", instanceID, item.Quality)
	usedReserve, usedSilver, coinOK := s.trySpendCoins(actionKey, cost, fmt.Sprintf("提升 %s 品质", item.Name))
	if !coinOK {
		s.refreshForgeStateInPlace()
		return
	}

	upgraded, _, newQ, err := s.player.UpgradeItemQuality(instanceID)
	if err != nil {
		s.player.RefundCoins(usedReserve, usedSilver)
		s.sendForgeNotice(err.Error())
		s.refreshForgeStateInPlace()
		return
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.sendForgeNotice(fmt.Sprintf("%s 品质提升为 %s（%s）", upgraded.Name, config.QualityTierName(newQ), formatCoinSpendDesc(usedReserve, usedSilver)))
	s.refreshForgeStateInPlace()
}

func (s *GameSession) forgeUpgradeLevelTier(instanceID int64) {
	if instanceID <= 0 {
		s.sendForgeNotice("请先选择背包装备")
		s.refreshForgeStateInPlace()
		return
	}
	if _, _, inEquip := s.player.FindEquippedItem(instanceID); inEquip {
		s.sendForgeNotice("仅限背包中的装备可升级，请先卸下")
		s.refreshForgeStateInPlace()
		return
	}
	item, _, ok := s.player.FindBagItem(instanceID)
	if !ok || item == nil {
		s.sendForgeNotice("未在背包中找到该装备，请重新放入")
		s.forgeUI.targetID = 0
		s.refreshForgeStateInPlace()
		return
	}

	item.SyncMetaFromTemplate()
	tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID)
	if !hasTpl || tpl == nil {
		s.sendForgeNotice(fmt.Sprintf("%s 暂不支持升级", item.Name))
		s.refreshForgeStateInPlace()
		return
	}

	if item.Slot == EquipSlotWing || config.IsWingTemplate(tpl) {
		curLayer := config.NormalizeWingLayer(item.WingLayer)
		if curLayer < config.WingMaxLayer {
			cost := config.WingLayerUpgradeCost(tpl.RequiredLevel, curLayer)
			actionKey := fmt.Sprintf("forge:enhance_wing_layer:%d:%d", instanceID, curLayer)
			usedReserve, usedSilver, coinOK := s.trySpendCoins(actionKey, cost, fmt.Sprintf("升级至 %s", config.WingRealmLayerText(tpl.RequiredLevel, curLayer+1)))
			if !coinOK {
				s.refreshForgeStateInPlace()
				return
			}
			upgraded, oldName, newReqLvl, err := s.player.UpgradeItemLevelTier(instanceID)
			if err != nil {
				s.player.RefundCoins(usedReserve, usedSilver)
				s.sendForgeNotice(err.Error())
				s.refreshForgeStateInPlace()
				return
			}
			s.SyncWealth()
			s.SyncVitals()
			_ = s.SavePlayer()
			s.sendForgeNotice(fmt.Sprintf("升级成功！%s 升至 %d级 %s(%s)（%s）", oldName, newReqLvl, upgraded.Name, config.WingRealmLayerText(newReqLvl, upgraded.WingLayer), formatCoinSpendDesc(usedReserve, usedSilver)))
			s.refreshForgeStateInPlace()
			return
		}
		nextTpl, hasNext := config.FindNextLevelTemplate(tpl, s.player.SectCode)
		if !hasNext || nextTpl == nil {
			s.sendForgeNotice(fmt.Sprintf("%s 已是最高等级装备", item.Name))
			s.refreshForgeStateInPlace()
			return
		}
		cost := forgeLevelTierCost(nextTpl)
		actionKey := fmt.Sprintf("forge:enhance_wing_tier:%d:%d", instanceID, nextTpl.TemplateID)
		usedReserve, usedSilver, coinOK := s.trySpendCoins(actionKey, cost, fmt.Sprintf("突破至 %d级 %s", nextTpl.RequiredLevel, nextTpl.Name))
		if !coinOK {
			s.refreshForgeStateInPlace()
			return
		}
		upgraded, oldName, newReqLvl, err := s.player.UpgradeItemLevelTier(instanceID)
		if err != nil {
			s.player.RefundCoins(usedReserve, usedSilver)
			s.sendForgeNotice(err.Error())
			s.refreshForgeStateInPlace()
			return
		}
		s.SyncWealth()
		s.SyncVitals()
		_ = s.SavePlayer()
		s.sendForgeNotice(fmt.Sprintf("升级成功！%s 突破至 %d级 %s(%s)（%s）", oldName, newReqLvl, upgraded.Name, config.WingRealmLayerText(newReqLvl, upgraded.WingLayer), formatCoinSpendDesc(usedReserve, usedSilver)))
		s.refreshForgeStateInPlace()
		return
	}

	nextTpl, hasNext := config.FindNextLevelTemplate(tpl, s.player.SectCode)
	if !hasNext || nextTpl == nil {
		s.sendForgeNotice(fmt.Sprintf("%s 已是最高等级装备", item.Name))
		s.refreshForgeStateInPlace()
		return
	}

	cost := forgeLevelTierCost(nextTpl)
	actionKey := fmt.Sprintf("forge:enhance:%d:%d", instanceID, nextTpl.TemplateID)
	usedReserve, usedSilver, coinOK := s.trySpendCoins(actionKey, cost, fmt.Sprintf("升级至 %d级 %s", nextTpl.RequiredLevel, nextTpl.Name))
	if !coinOK {
		s.refreshForgeStateInPlace()
		return
	}

	upgraded, oldName, newReqLvl, err := s.player.UpgradeItemLevelTier(instanceID)
	if err != nil {
		s.player.RefundCoins(usedReserve, usedSilver)
		s.sendForgeNotice(err.Error())
		s.refreshForgeStateInPlace()
		return
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.sendForgeNotice(fmt.Sprintf("升级成功！%s 升至 %d级 %s（%s）", oldName, newReqLvl, upgraded.Name, formatCoinSpendDesc(usedReserve, usedSilver)))
	s.refreshForgeStateInPlace()
}

func (s *GameSession) forgeDowngradeLevelTier(instanceID int64) {
	if instanceID <= 0 {
		s.sendForgeNotice("请先选择背包装备")
		s.refreshForgeStateInPlace()
		return
	}
	if _, _, inEquip := s.player.FindEquippedItem(instanceID); inEquip {
		s.sendForgeNotice("仅限背包中的装备可降级，请先卸下")
		s.refreshForgeStateInPlace()
		return
	}
	item, _, ok := s.player.FindBagItem(instanceID)
	if !ok || item == nil {
		s.sendForgeNotice("未在背包中找到该装备，请重新放入")
		s.forgeUI.targetID = 0
		s.refreshForgeStateInPlace()
		return
	}

	item.SyncMetaFromTemplate()
	tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID)
	if !hasTpl || tpl == nil {
		s.sendForgeNotice(fmt.Sprintf("%s 暂不支持降级", item.Name))
		s.refreshForgeStateInPlace()
		return
	}

	if item.Slot == EquipSlotWing || config.IsWingTemplate(tpl) {
		curLayer := config.NormalizeWingLayer(item.WingLayer)
		if curLayer > config.WingMinLayer {
			cost := config.WingLayerUpgradeCost(tpl.RequiredLevel, curLayer-1)
			actionKey := fmt.Sprintf("forge:downgrade_wing_layer:%d:%d", instanceID, curLayer)
			usedReserve, usedSilver, coinOK := s.trySpendCoins(actionKey, cost, fmt.Sprintf("降级至 %s", config.WingRealmLayerText(tpl.RequiredLevel, curLayer-1)))
			if !coinOK {
				s.refreshForgeStateInPlace()
				return
			}
			downgraded, oldName, newReqLvl, err := s.player.DowngradeItemLevelTier(instanceID)
			if err != nil {
				s.player.RefundCoins(usedReserve, usedSilver)
				s.sendForgeNotice(err.Error())
				s.refreshForgeStateInPlace()
				return
			}
			s.SyncWealth()
			s.SyncVitals()
			_ = s.SavePlayer()
			s.sendForgeNotice(fmt.Sprintf("降级成功！%s 降至 %d级 %s(%s)（%s）", oldName, newReqLvl, downgraded.Name, config.WingRealmLayerText(newReqLvl, downgraded.WingLayer), formatCoinSpendDesc(usedReserve, usedSilver)))
			s.refreshForgeStateInPlace()
			return
		}
		prevTpl, hasPrev := config.FindPrevLevelTemplate(tpl, s.player.SectCode)
		if !hasPrev || prevTpl == nil {
			s.sendForgeNotice(fmt.Sprintf("%s 已是最低境界装备", item.Name))
			s.refreshForgeStateInPlace()
			return
		}
		cost := forgeLevelTierCost(prevTpl)
		actionKey := fmt.Sprintf("forge:downgrade_wing_tier:%d:%d", instanceID, prevTpl.TemplateID)
		usedReserve, usedSilver, coinOK := s.trySpendCoins(actionKey, cost, fmt.Sprintf("降级至 %d级 %s", prevTpl.RequiredLevel, prevTpl.Name))
		if !coinOK {
			s.refreshForgeStateInPlace()
			return
		}
		downgraded, oldName, newReqLvl, err := s.player.DowngradeItemLevelTier(instanceID)
		if err != nil {
			s.player.RefundCoins(usedReserve, usedSilver)
			s.sendForgeNotice(err.Error())
			s.refreshForgeStateInPlace()
			return
		}
		s.SyncWealth()
		s.SyncVitals()
		_ = s.SavePlayer()
		s.sendForgeNotice(fmt.Sprintf("降级成功！%s 降至 %d级 %s(%s)（%s）", oldName, newReqLvl, downgraded.Name, config.WingRealmLayerText(newReqLvl, downgraded.WingLayer), formatCoinSpendDesc(usedReserve, usedSilver)))
		s.refreshForgeStateInPlace()
		return
	}

	prevTpl, hasPrev := config.FindPrevLevelTemplate(tpl, s.player.SectCode)
	if !hasPrev || prevTpl == nil {
		s.sendForgeNotice(fmt.Sprintf("%s 已是最低等级装备", item.Name))
		s.refreshForgeStateInPlace()
		return
	}

	cost := forgeLevelTierCost(prevTpl)
	actionKey := fmt.Sprintf("forge:downgrade:%d:%d", instanceID, prevTpl.TemplateID)
	usedReserve, usedSilver, coinOK := s.trySpendCoins(actionKey, cost, fmt.Sprintf("降级至 %d级 %s", prevTpl.RequiredLevel, prevTpl.Name))
	if !coinOK {
		s.refreshForgeStateInPlace()
		return
	}

	downgraded, oldName, newReqLvl, err := s.player.DowngradeItemLevelTier(instanceID)
	if err != nil {
		s.player.RefundCoins(usedReserve, usedSilver)
		s.sendForgeNotice(err.Error())
		s.refreshForgeStateInPlace()
		return
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.sendForgeNotice(fmt.Sprintf("降级成功！%s 降至 %d级 %s（%s）", oldName, newReqLvl, downgraded.Name, formatCoinSpendDesc(usedReserve, usedSilver)))
	s.refreshForgeStateInPlace()
}

func (s *GameSession) forgeAppraiseItem(instanceID int64) {
	if instanceID <= 0 {
		s.sendForgeNotice("请先选择背包装备")
		s.refreshForgeStateInPlace()
		return
	}
	if _, _, inEquip := s.player.FindEquippedItem(instanceID); inEquip {
		s.sendForgeNotice("仅限背包中的装备可鉴定，请先卸下")
		s.refreshForgeStateInPlace()
		return
	}
	item, _, ok := s.player.FindBagItem(instanceID)
	if !ok || item == nil {
		s.sendForgeNotice("未在背包中找到该装备，请重新放入")
		s.forgeUI.targetID = 0
		s.refreshForgeStateInPlace()
		return
	}

	item.SyncMetaFromTemplate()
	if !item.CanAppraise() {
		s.sendForgeNotice("羽翼类装备无法鉴定")
		s.refreshForgeStateInPlace()
		return
	}
	if item.IsIdentified {
		s.sendForgeNotice(fmt.Sprintf("【%s】已经鉴定过，无法重复鉴定", item.Name))
		s.refreshForgeStateInPlace()
		return
	}
	cost := forgeAppraiseCost(item)
	actionKey := fmt.Sprintf("forge:appraise:%d:0", instanceID)
	usedReserve, usedSilver, coinOK := s.trySpendCoins(actionKey, cost, fmt.Sprintf("鉴定 %s", item.Name))
	if !coinOK {
		s.refreshForgeStateInPlace()
		return
	}

	appraised, quals, err := s.player.AppraiseBagItem(instanceID)
	if err != nil {
		s.player.RefundCoins(usedReserve, usedSilver)
		s.sendForgeNotice(err.Error())
		s.refreshForgeStateInPlace()
		return
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()

	if len(quals) > 0 {
		parts := make([]string, 0, len(quals))
		for _, q := range quals {
			parts = append(parts, fmt.Sprintf("%s %s +%d%%", q.StatName, q.TierName, q.Percent))
		}
		s.sendForgeNotice(fmt.Sprintf("鉴定成功！%s 资质：%s", appraised.Name, strings.Join(parts, "，")))
	} else {
		s.sendForgeNotice(fmt.Sprintf("鉴定完成！%s 已激活属性资质", appraised.Name))
	}
	s.refreshForgeStateInPlace()
}

func (s *GameSession) forgeOpenSocket(instanceID int64) {
	if instanceID <= 0 {
		s.sendForgeNotice("请先选择背包装备")
		s.refreshForgeStateInPlace()
		return
	}
	if _, _, inEquip := s.player.FindEquippedItem(instanceID); inEquip {
		s.sendForgeNotice("仅限背包中的装备可开启凹槽，请先卸下")
		s.refreshForgeStateInPlace()
		return
	}
	item, _, ok := s.player.FindBagItem(instanceID)
	if !ok || item == nil {
		s.sendForgeNotice("未在背包中找到该装备，请重新放入")
		s.forgeUI.targetID = 0
		s.refreshForgeStateInPlace()
		return
	}

	item.SyncMetaFromTemplate()
	if item.IsWing() {
		s.sendForgeNotice(fmt.Sprintf("羽翼默认自带 %d 个羽毛凹槽，无需开孔", config.MaxEquipmentSockets))
		s.refreshForgeStateInPlace()
		return
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		s.sendForgeNotice("只能为装备开启凹槽")
		s.refreshForgeStateInPlace()
		return
	}
	if item.SocketCount >= config.MaxEquipmentSockets {
		s.sendForgeNotice(fmt.Sprintf("【%s】已开启全部 %d 个凹槽", item.Name, config.MaxEquipmentSockets))
		s.refreshForgeStateInPlace()
		return
	}

	cost := forgeSocketCost(item.SocketCount + 1)
	actionKey := fmt.Sprintf("forge:socket:%d:%d", instanceID, item.SocketCount+1)
	usedReserve, usedSilver, coinOK := s.trySpendCoins(actionKey, cost, fmt.Sprintf("开启第 %d 个凹槽", item.SocketCount+1))
	if !coinOK {
		s.refreshForgeStateInPlace()
		return
	}

	opened, newCount, err := s.player.OpenBagItemSocket(instanceID)
	if err != nil {
		s.player.RefundCoins(usedReserve, usedSilver)
		s.sendForgeNotice(err.Error())
		s.refreshForgeStateInPlace()
		return
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.sendForgeNotice(fmt.Sprintf("开孔成功！%s 已开启第 %d/%d 个凹槽（%s）", opened.Name, newCount, config.MaxEquipmentSockets, formatCoinSpendDesc(usedReserve, usedSilver)))
	s.refreshForgeStateInPlace()
}

func (s *GameSession) forgeInlayGem(equipID, gemID int64) {
	if equipID <= 0 {
		s.sendForgeNotice("请先选择背包装备")
		s.refreshForgeStateInPlace()
		return
	}
	if gemID <= 0 {
		s.sendForgeNotice("请先在下方背包选择要镶嵌的灵石")
		s.refreshForgeStateInPlace()
		return
	}

	equipped, slotIdx, gemTpl, gemRemoved, removedGemID, err := s.player.InlayBagGem(equipID, gemID)
	if err != nil {
		s.sendForgeNotice(err.Error())
		s.refreshForgeStateInPlace()
		return
	}

	if gemRemoved {
		s.forgeUI.gemID = 0
		ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
		ackPkt.AddShort(3)
		ackPkt.AddInt(int32(removedGemID))
		_ = s.SendPacket(ackPkt)
	} else if remGem, remSlot, ok := s.player.FindBagItem(gemID); ok && remGem != nil {
		gridSlot := remSlot - 1
		if gridSlot < 0 {
			gridSlot = 0
		}
		s.sendItemSyncPacket(remGem, 0, gridSlot)
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.sendForgeNotice(fmt.Sprintf("镶嵌成功！%s 凹槽%d 已镶嵌 %s（%s +%d）", equipped.Name, slotIdx, gemTpl.Name, gemTpl.StatName, gemTpl.Value))
	s.refreshForgeStateInPlace()
}

// OpenForgeFuseWorkshop 打开装备融合界面（Form 188 融合子视图）
func (s *GameSession) OpenForgeFuseWorkshop(npcDef *npc.Definition) bool {
	if s == nil || s.player == nil {
		return false
	}

	s.closeMutuallyExclusivePanels()
	s.forgeUI.reset()
	s.forgeUI.pageOpen = true
	s.forgeUI.subView = forgeSubViewFuse
	if npcDef != nil && npcDef.ID > 0 {
		s.forgeUI.npcID = npcDef.ID
	} else {
		s.forgeUI.npcID = 70038
	}

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(ForgeFormID)
	_ = s.SendPacket(closeOld)

	uiBytes := BuildForgeFuseUI(forgeBagRowCount(s.player))
	zipBytes := ZipStoredBytes("188.ui", uiBytes)

	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(ForgeFormID)
	openPkt.AddByte(3)
	openPkt.AddString(forgeFuseSlotPopupMenuSpec)
	openPkt.AddString(forgeFuseBagPopupMenuSpec)
	openPkt.AddString(forgeFuseSlotPopupMenuSpec)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(forgeFusePlainFlagsPacket())
	s.refreshForgeFuseInPlace()
	return true
}

// BuildForgeFuseUI 构建 Form 188 装备融合界面布局（左槽主装备保留，右槽被融合装备消耗）
func BuildForgeFuseUI(bagRows int) []byte {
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

	writeUILabel(body, ForgeFuseMainLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 22, 24, 96, 15, uiFlagVisible, "主装备(保留)")
	widgetCount++
	writeUILabel(body, ForgeFuseSacLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 126, 24, 96, 15, uiFlagVisible, "被融合(消耗)")
	widgetCount++

	writeUITable(body, ForgeUpperSlotTable, forgeRel(ForgeBtnInspect), forgeRel(ForgeBtnFuse), forgeRel(ForgeGemSlotTable), forgeRel(ForgeGemSlotTable), 60, 42, 20, 20, []int16{20}, []int8{20}, uiFlagButton)
	widgetCount++
	writeUITable(body, ForgeGemSlotTable, forgeRel(ForgeBtnUnload), forgeRel(ForgeBtnFuse), forgeRel(ForgeUpperSlotTable), forgeRel(ForgeUpperSlotTable), 160, 42, 20, 20, []int16{20}, []int8{20}, uiFlagButton)
	widgetCount++

	writeUILabel(body, ForgeBtnFuse, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBagGridTable), uiNoNeighbor, uiNoNeighbor, 68, 68, 104, 22, uiFlagButton, "装备融合")
	widgetCount++

	writeUILabel(body, ForgeSilverLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 96, 208, 15, uiFlagVisible, "银两：0")
	widgetCount++
	writeUILabel(body, ForgeTitleLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 114, 208, 15, uiFlagVisible, "请放入主装备与被融合装备")
	widgetCount++

	cellH := int8(20)
	btnOffset := int16(8)
	btnH := int16(24)
	if bagRows >= maxRows {
		cellH = 19
		btnOffset = 4
		btnH = 22
	}
	cols := make([]int16, forgeBagGridCols)
	for i := range cols {
		cols[i] = 20
	}
	rows := make([]int8, bagRows)
	for i := range rows {
		rows[i] = cellH
	}
	gridY := int16(134)
	gridH := int16(bagRows) * int16(cellH)
	btnY := gridY + gridH + btnOffset
	writeUITable(body, ForgeBagGridTable, forgeRel(ForgeBtnFuse), forgeRel(ForgeBtnInspect), uiNoNeighbor, uiNoNeighbor, 30, gridY, 180, gridH, cols, rows, uiFlagButton)
	widgetCount++

	writeUILabel(body, ForgeBtnInspect, forgeRel(ForgeBagGridTable), forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBtnUnload), forgeRel(ForgeBtnUnload), 17, btnY, 84, btnH, uiFlagButton, "查看属性")
	widgetCount++
	writeUILabel(body, ForgeBtnUnload, forgeRel(ForgeBagGridTable), forgeRel(ForgeGemSlotTable), forgeRel(ForgeBtnInspect), forgeRel(ForgeBtnInspect), 140, btnY, 84, btnH, uiFlagButton, "清空槽位")
	widgetCount++

	writeUILabel(body, ForgeSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, ForgeSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	writeUIFormHeader(out, ForgeFormBase, 1, SkillFormWidth, SkillFormHeight, forgeRel(ForgeBagGridTable), forgeRel(ForgeSoftLeft), forgeRel(ForgeSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

func forgeFusePlainFlagsPacket() *protocol.Packet {
	plainLabels := []int32{
		ForgeFuseMainLabel,
		ForgeFuseSacLabel,
		ForgeSilverLabel,
		ForgeTitleLabel,
	}

	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(ForgeFormID)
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

func forgeFuseCost(mainItem *Item) int64 {
	req := int64(1)
	if mainItem != nil && mainItem.RequiredLevel > 0 {
		req = int64(mainItem.RequiredLevel)
	}
	return req*1000 + 10000
}

func formatItemBonusSummary(item *Item) string {
	if item == nil {
		return ""
	}
	bp := item.GetTotalBonusPoints()
	lines := config.EquipmentBonusPoints{
		Strength:  bp.Strength,
		Defense:   bp.Defense,
		Vitality:  bp.Vitality,
		Intellect: bp.Intellect,
		Agility:   bp.Agility,
	}.FormatDetailLines()
	return strings.Join(lines, " ")
}

func (s *GameSession) refreshForgeFuseInPlace() {
	if s.player == nil {
		return
	}

	var mainItem *Item
	if s.forgeUI.targetID > 0 {
		if it, _, ok := s.player.FindBagItem(s.forgeUI.targetID); ok && it != nil && (it.Type == ItemTypeEquip || it.Slot != EquipSlotNone) {
			mainItem = it
		} else {
			s.forgeUI.targetID = 0
		}
	}

	var sacItem *Item
	if s.forgeUI.sacrificeID > 0 {
		if it, _, ok := s.player.FindBagItem(s.forgeUI.sacrificeID); ok && it != nil && (it.Type == ItemTypeEquip || it.Slot != EquipSlotNone) {
			sacItem = it
		} else {
			s.forgeUI.sacrificeID = 0
		}
	}
	if mainItem != nil && sacItem != nil && mainItem.InstanceID == sacItem.InstanceID {
		s.forgeUI.sacrificeID = 0
		sacItem = nil
	}

	chromePkt := protocol.NewPacket(protocol.OpUITextInjector)
	chromePkt.AddByte(0)
	chromePkt.AddInt(ForgeFormBase)
	chromePkt.AddShort(1)
	chromePkt.AddString("装备融合_@融合_@返回")
	_ = s.SendPacket(chromePkt)

	s.sendForgeLabelText(ForgeFuseMainLabel, "3主装备(保留)")
	s.sendForgeLabelText(ForgeFuseSacLabel, "2被融合(消耗)")

	mainSpec := "&"
	if mainItem != nil {
		mainItem.SyncMetaFromTemplate()
		cProto := config.ClientPrototypeID(mainItem.TemplateID, mainItem.Quality)
		mainSpec = fmt.Sprintf("#%d@0@0@%d", uint32(cProto), mainItem.InstanceID)
	}
	sacSpec := "&"
	if sacItem != nil {
		sacItem.SyncMetaFromTemplate()
		cProto := config.ClientPrototypeID(sacItem.TemplateID, sacItem.Quality)
		sacSpec = fmt.Sprintf("#%d@0@2@%d", uint32(cProto), sacItem.InstanceID)
	}

	s.sendForgeLabelText(ForgeUpperSlotTable, mainSpec)
	s.sendForgeLabelText(ForgeGemSlotTable, sacSpec)

	silverText := fmt.Sprintf("9储备:%d  银两:%d", s.player.GetReserveCoins(), s.player.GetSilver())
	if mainItem != nil {
		silverText = fmt.Sprintf("9费用:%d  储备:%d", forgeFuseCost(mainItem), s.player.GetReserveCoins())
	}
	s.sendForgeLabelText(ForgeSilverLabel, silverText)

	statusText := "9请放入主装备与被融合装备"
	switch {
	case mainItem != nil && sacItem != nil:
		bonusStr := formatItemBonusSummary(sacItem)
		if bonusStr == "" {
			statusText = fmt.Sprintf("2主:%s  副:%s(无附加属性)", mainItem.Name, sacItem.Name)
		} else {
			statusText = fmt.Sprintf("3主:%s  附:%s", mainItem.Name, bonusStr)
		}
	case mainItem != nil:
		statusText = fmt.Sprintf("3主:%s  请再放入被融合装备", mainItem.Name)
	case sacItem != nil:
		bonusStr := formatItemBonusSummary(sacItem)
		if bonusStr == "" {
			statusText = fmt.Sprintf("2副:%s(无附加属性)", sacItem.Name)
		} else {
			statusText = fmt.Sprintf("9副:%s(%s) 请放主装", sacItem.Name, bonusStr)
		}
	}
	s.sendForgeLabelText(ForgeTitleLabel, statusText)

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
		} else {
			cProto = config.NormalizeGemTemplateID(it.TemplateID)
		}
		badge := int32(0)
		if it.Count > 1 {
			badge = it.Count
		}
		cells[i] = fmt.Sprintf("#%d@%d@1@%d", uint32(cProto), badge, it.InstanceID)
	}
	s.sendForgeLabelText(ForgeBagGridTable, strings.Join(cells, "_@"))
}

func (s *GameSession) handleForgeFuseUIForm(pkt *protocol.Packet, resourceID, extra int32) {
	if resourceID == ForgeSoftRight || resourceID == SkillSoftRight {
		s.closeForgePage()
		return
	}

	switch resourceID {
	case ForgeBagGridTable:
		s.handleForgeFuseBagCellClick(pkt, extra)
	case ForgeUpperSlotTable:
		s.handleForgeFuseSlotClick(pkt, extra, true)
	case ForgeGemSlotTable:
		s.handleForgeFuseSlotClick(pkt, extra, false)
	case ForgeBtnFuse, ForgeSoftLeft:
		s.forgeFuseEquipment(s.forgeUI.targetID, s.forgeUI.sacrificeID)
	case ForgeBtnInspect:
		s.clearSilverFallbackConfirm()
		targetID := s.forgeUI.targetID
		if targetID <= 0 {
			targetID = s.forgeUI.sacrificeID
		}
		if targetID <= 0 {
			s.sendForgeNotice("请先放入装备再查看属性")
			s.refreshForgeFuseInPlace()
			return
		}
		if it, _, ok := s.player.FindBagItem(targetID); ok && it != nil {
			s.sendForgeItemDetail(it)
		} else {
			s.refreshForgeFuseInPlace()
		}
	case ForgeBtnUnload:
		s.clearSilverFallbackConfirm()
		s.forgeUI.targetID = 0
		s.forgeUI.sacrificeID = 0
		s.refreshForgeFuseInPlace()
	default:
		s.refreshForgeFuseInPlace()
	}
}

func (s *GameSession) handleForgeFuseBagCellClick(pkt *protocol.Packet, extra int32) {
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
		s.sendForgeNotice("该格子为空")
		s.refreshForgeFuseInPlace()
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}
	if actionCode == 3 {
		s.clearSilverFallbackConfirm()
		s.sendForgeItemDetail(selected)
		return
	}

	if selected.Type != ItemTypeEquip && selected.Slot == EquipSlotNone {
		s.sendForgeNotice("只能放入装备进行融合")
		s.refreshForgeFuseInPlace()
		return
	}
	if selected.IsWing() || selected.Slot == EquipSlotTalisman {
		s.sendForgeNotice("羽翼与法宝暂不支持装备融合")
		s.refreshForgeFuseInPlace()
		return
	}

	s.clearSilverFallbackConfirm()
	switch actionCode {
	case 1:
		s.forgeUI.targetID = selected.InstanceID
		if s.forgeUI.sacrificeID == selected.InstanceID {
			s.forgeUI.sacrificeID = 0
		}
	case 2:
		s.forgeUI.sacrificeID = selected.InstanceID
		if s.forgeUI.targetID == selected.InstanceID {
			s.forgeUI.targetID = 0
		}
	default:
		if s.forgeUI.targetID <= 0 {
			s.forgeUI.targetID = selected.InstanceID
		} else if s.forgeUI.sacrificeID <= 0 && s.forgeUI.targetID != selected.InstanceID {
			s.forgeUI.sacrificeID = selected.InstanceID
		} else {
			s.forgeUI.targetID = selected.InstanceID
			if s.forgeUI.sacrificeID == selected.InstanceID {
				s.forgeUI.sacrificeID = 0
			}
		}
	}
	s.refreshForgeFuseInPlace()
}

func (s *GameSession) handleForgeFuseSlotClick(pkt *protocol.Packet, extra int32, isMain bool) {
	itemID := s.forgeUI.sacrificeID
	if isMain {
		itemID = s.forgeUI.targetID
	}
	if itemID <= 0 {
		if isMain {
			s.sendForgeNotice("请先在下方背包选择要融合的主装备")
		} else {
			s.sendForgeNotice("请先在下方背包选择被融合的装备")
		}
		s.refreshForgeFuseInPlace()
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}
	if extra != 0 && actionCode == 0 {
		s.refreshForgeFuseInPlace()
		return
	}

	switch actionCode {
	case 1:
		s.clearSilverFallbackConfirm()
		if it, _, ok := s.player.FindBagItem(itemID); ok && it != nil {
			s.sendForgeItemDetail(it)
		} else {
			if isMain {
				s.forgeUI.targetID = 0
			} else {
				s.forgeUI.sacrificeID = 0
			}
			s.refreshForgeFuseInPlace()
		}
	case 2:
		s.clearSilverFallbackConfirm()
		if isMain {
			s.forgeUI.targetID = 0
		} else {
			s.forgeUI.sacrificeID = 0
		}
		s.refreshForgeFuseInPlace()
	default:
		s.refreshForgeFuseInPlace()
	}
}

func (s *GameSession) forgeFuseEquipment(mainID, sacID int64) {
	if mainID <= 0 {
		s.sendForgeNotice("请先放入要融合的主装备")
		s.refreshForgeFuseInPlace()
		return
	}
	if sacID <= 0 {
		s.sendForgeNotice("请先放入被融合的装备")
		s.refreshForgeFuseInPlace()
		return
	}
	if mainID == sacID || int32(mainID) == int32(sacID) {
		s.sendForgeNotice("主装备与被融合装备不能为同一件装备")
		s.refreshForgeFuseInPlace()
		return
	}

	mainItem, _, okMain := s.player.FindBagItem(mainID)
	if !okMain || mainItem == nil {
		s.forgeUI.targetID = 0
		s.sendForgeNotice("未在背包中找到主装备，请重新放入")
		s.refreshForgeFuseInPlace()
		return
	}
	sacItem, _, okSac := s.player.FindBagItem(sacID)
	if !okSac || sacItem == nil {
		s.forgeUI.sacrificeID = 0
		s.sendForgeNotice("未在背包中找到被融合装备，请重新放入")
		s.refreshForgeFuseInPlace()
		return
	}
	if mainItem.IsWing() || mainItem.Slot == EquipSlotTalisman || sacItem.IsWing() || sacItem.Slot == EquipSlotTalisman {
		s.sendForgeNotice("羽翼与法宝暂不支持装备融合")
		s.refreshForgeFuseInPlace()
		return
	}
	mainItem.SyncMetaFromTemplate()
	sacItem.SyncMetaFromTemplate()
	if mainItem.RequiredLevel != sacItem.RequiredLevel {
		s.sendForgeNotice(fmt.Sprintf("装备融合要求两件装备等级相同（主装备 %d 级，被融合装备 %d 级）", mainItem.RequiredLevel, sacItem.RequiredLevel))
		s.refreshForgeFuseInPlace()
		return
	}
	sacBonus := sacItem.GetTotalBonusPoints()
	if sacBonus.Strength <= 0 && sacBonus.Defense <= 0 && sacBonus.Vitality <= 0 && sacBonus.Intellect <= 0 && sacBonus.Agility <= 0 {
		s.sendForgeNotice(fmt.Sprintf("被融合装备【%s】没有附加属性，无法进行融合", sacItem.Name))
		s.refreshForgeFuseInPlace()
		return
	}

	cost := forgeFuseCost(mainItem)
	actionKey := fmt.Sprintf("forge:fuse:%d:%d", mainID, sacID)
	usedReserve, usedSilver, coinOK := s.trySpendCoins(actionKey, cost, fmt.Sprintf("融合装备 %s", mainItem.Name))
	if !coinOK {
		s.refreshForgeFuseInPlace()
		return
	}

	fused, sacName, transferred, err := s.player.FuseEquipmentBonusPoints(mainID, sacID)
	if err != nil {
		s.player.RefundCoins(usedReserve, usedSilver)
		s.sendForgeNotice(err.Error())
		s.refreshForgeFuseInPlace()
		return
	}

	s.forgeUI.sacrificeID = 0
	rmPkt := protocol.NewPacket(protocol.OpInventoryAction)
	rmPkt.AddShort(3)
	rmPkt.AddInt(int32(sacID))
	_ = s.SendPacket(rmPkt)

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()

	bonusDesc := strings.Join(config.EquipmentBonusPoints{
		Strength:  transferred.Strength,
		Defense:   transferred.Defense,
		Vitality:  transferred.Vitality,
		Intellect: transferred.Intellect,
		Agility:   transferred.Agility,
	}.FormatDetailLines(), " ")
	s.sendForgeNotice(fmt.Sprintf("融合成功！已将被融合装备【%s】的附加属性（%s）融合至【%s】（%s）",
		sacName, bonusDesc, fused.Name, formatCoinSpendDesc(usedReserve, usedSilver)))
	s.refreshForgeFuseInPlace()
}
