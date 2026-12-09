package app

import (
	"bytes"
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

// Form 189 羽翼专家面板及控件编号
const (
	WingExpertFormID   int32 = 189
	WingExpertFormBase int32 = 189000

	WingExpertBagGridTable  int32 = 189005
	WingExpertLeftSlotTable int32 = 189006
	WingExpertSoftLeft      int32 = 189012
	WingExpertSoftRight     int32 = 189013

	WingExpertWealthLabel int32 = 189031
	WingExpertStatusLabel int32 = 189032

	WingExpertBtnCraft     int32 = 189041
	WingExpertBtnDecompose int32 = 189042
	WingExpertBtnInspect   int32 = 189044
	WingExpertBtnUnload    int32 = 189045

	wingExpertLeftPopupMenuSpec = "查看@1_取下@2"
	wingExpertBagPopupMenuSpec  = "放入@1_查看@2"
)

func wingExpertRel(id int32) int8 {
	return int8(id - WingExpertFormBase)
}

func isWingExpertFormResource(resourceID int32) bool {
	return resourceID == WingExpertFormID || (resourceID >= WingExpertFormBase && resourceID < WingExpertFormBase+1000)
}

// OpenWingExpertWorkshop 打开羽翼专家界面（Form 189）
func (s *GameSession) OpenWingExpertWorkshop(npcDef *npc.Definition) bool {
	if s == nil || s.player == nil {
		return false
	}

	s.closeMutuallyExclusivePanels()
	s.wingExpertUI.reset()
	s.wingExpertUI.pageOpen = true
	if npcDef != nil && npcDef.ID > 0 {
		s.wingExpertUI.npcID = npcDef.ID
	} else {
		s.wingExpertUI.npcID = 70013
	}

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(WingExpertFormID)
	_ = s.SendPacket(closeOld)

	uiBytes := BuildWingExpertUI(forgeBagRowCount(s.player))
	zipBytes := ZipStoredBytes("189.ui", uiBytes)

	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(WingExpertFormID)
	openPkt.AddByte(2)
	openPkt.AddString(wingExpertLeftPopupMenuSpec)
	openPkt.AddString(wingExpertBagPopupMenuSpec)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(wingExpertPlainFlagsPacket())
	s.refreshWingExpertStateInPlace()
	return true
}

// BuildWingExpertUI 构建 Form 189 羽翼专家界面布局
func BuildWingExpertUI(bagRows int) []byte {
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

	writeUITable(body, WingExpertLeftSlotTable, wingExpertRel(WingExpertBtnInspect), wingExpertRel(WingExpertBtnCraft), uiNoNeighbor, uiNoNeighbor, 110, 28, 20, 20, []int16{20}, []int8{20}, uiFlagButton)
	widgetCount++

	writeUILabel(body, WingExpertBtnCraft, wingExpertRel(WingExpertLeftSlotTable), wingExpertRel(WingExpertBagGridTable), uiNoNeighbor, wingExpertRel(WingExpertBtnDecompose), 17, 56, 96, 22, uiFlagButton, "制作羽毛")
	widgetCount++
	writeUILabel(body, WingExpertBtnDecompose, wingExpertRel(WingExpertLeftSlotTable), wingExpertRel(WingExpertBagGridTable), wingExpertRel(WingExpertBtnCraft), uiNoNeighbor, 127, 56, 96, 22, uiFlagButton, "分解羽毛")
	widgetCount++

	writeUILabel(body, WingExpertWealthLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 14, 86, 212, 15, uiFlagVisible, "灵气:0  储备:0")
	widgetCount++
	writeUILabel(body, WingExpertStatusLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 14, 104, 212, 15, uiFlagVisible, "请放入精羽制作或成品羽毛分解")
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
	gridY := int16(126)
	gridH := int16(bagRows) * int16(cellH)
	btnY := gridY + gridH + btnOffset
	writeUITable(body, WingExpertBagGridTable, wingExpertRel(WingExpertBtnCraft), wingExpertRel(WingExpertBtnInspect), uiNoNeighbor, uiNoNeighbor, 30, gridY, 180, gridH, cols, rows, uiFlagButton)
	widgetCount++

	writeUILabel(body, WingExpertBtnInspect, wingExpertRel(WingExpertBagGridTable), wingExpertRel(WingExpertLeftSlotTable), wingExpertRel(WingExpertBtnUnload), wingExpertRel(WingExpertBtnUnload), 17, btnY, 84, btnH, uiFlagButton, "查看属性")
	widgetCount++
	writeUILabel(body, WingExpertBtnUnload, wingExpertRel(WingExpertBagGridTable), wingExpertRel(WingExpertLeftSlotTable), wingExpertRel(WingExpertBtnInspect), wingExpertRel(WingExpertBtnInspect), 140, btnY, 84, btnH, uiFlagButton, "取下物品")
	widgetCount++

	writeUILabel(body, WingExpertSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, WingExpertSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	writeUIFormHeader(out, WingExpertFormBase, 1, SkillFormWidth, SkillFormHeight, wingExpertRel(WingExpertBagGridTable), wingExpertRel(WingExpertSoftLeft), wingExpertRel(WingExpertSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

func wingExpertPlainFlagsPacket() *protocol.Packet {
	plainLabels := []int32{
		WingExpertWealthLabel,
		WingExpertStatusLabel,
	}

	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(WingExpertFormID)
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

func (s *GameSession) sendWingExpertNotice(msg string) {
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
}

func (s *GameSession) sendWingExpertText(widgetID int32, text string) {
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(widgetID)
	pkt.AddShort(1)
	pkt.AddString(text)
	_ = s.SendPacket(pkt)
}

func (s *GameSession) findWingExpertLeftItem() *Item {
	if s == nil || s.player == nil || s.wingExpertUI.leftID <= 0 {
		return nil
	}
	if it, _, ok := s.player.FindBagItem(s.wingExpertUI.leftID); ok && it != nil && it.Count > 0 {
		if config.IsFeatherTemplateID(it.TemplateID) || config.IsCraftedFeatherTemplateID(it.TemplateID) {
			return it
		}
	}
	return nil
}

func (s *GameSession) refreshWingExpertStateInPlace() {
	if s.player == nil {
		return
	}

	leftItem := s.findWingExpertLeftItem()
	if leftItem == nil {
		s.wingExpertUI.leftID = 0
	}

	s.sendWingExpertText(WingExpertFormBase, "羽翼专家_@_@返回")

	leftSpec := "&"
	if leftItem != nil {
		badge := int32(0)
		if leftItem.Count > 1 {
			badge = leftItem.Count
		}
		leftSpec = fmt.Sprintf("#%d@%d@0@%d", uint32(leftItem.TemplateID), badge, leftItem.InstanceID)
	}
	s.sendWingExpertText(WingExpertLeftSlotTable, leftSpec)

	wealthText := fmt.Sprintf("9灵气:%d  储备:%d", s.player.Wealth.Aura, s.player.GetReserveCoins())
	s.sendWingExpertText(WingExpertWealthLabel, wealthText)

	statusText := "9请放入精羽制作或成品羽毛分解"
	if leftItem != nil {
		if tpl, ok := config.GetFeatherTemplate(leftItem.TemplateID); ok && tpl != nil {
			statusText = fmt.Sprintf("9%s(x%d) 消耗灵气:%d 修为:%d", tpl.Name, leftItem.Count, tpl.CraftAuraCost, tpl.CraftCultivationCost)
		} else if config.IsCraftedFeatherTemplateID(leftItem.TemplateID) {
			tier := leftItem.FeatherTier
			if tier < 1 || tier > 5 {
				tier = 5
			}
			refund := int32(0)
			if ft, ok := config.GetFeatherTemplateByTier(tier); ok && ft != nil {
				refund = (ft.CraftAuraCost * 80) / 100
			}
			statusText = fmt.Sprintf("%d%s  分解返还灵气 +%d", forgeTitleColorDigit(leftItem.Quality), leftItem.Name, refund)
		}
	}
	s.sendWingExpertText(WingExpertStatusLabel, statusText)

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
		cells[i] = fmt.Sprintf("#%d@%d@1@%d", uint32(cProto), badge, it.InstanceID)
	}
	s.sendWingExpertText(WingExpertBagGridTable, strings.Join(cells, "_@"))
}

func (s *GameSession) closeWingExpertPage() {
	s.wingExpertUI.close()
	s.clearSilverFallbackConfirm()

	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(5)
	closePkt.AddInt(WingExpertFormID)
	_ = s.SendPacket(closePkt)
}

func (s *GameSession) wingExpertInspectTarget() {
	candidates := []int64{s.wingExpertUI.inspectID, s.wingExpertUI.leftID}
	var target *Item
	for _, id := range candidates {
		if id <= 0 {
			continue
		}
		if it, _, _, ok := s.player.FindItem(id); ok && it != nil {
			target = it
			break
		}
	}
	if target == nil {
		s.wingExpertUI.inspectID = 0
		s.sendWingExpertNotice("请先放入精羽或成品羽毛再查看属性")
		s.refreshWingExpertStateInPlace()
		return
	}
	s.sendForgeItemDetail(target)
}

func (s *GameSession) handleWingExpertUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}
	if subCmd == 5 {
		s.wingExpertUI.close()
		s.clearSilverFallbackConfirm()
		return
	}
	if !s.wingExpertUI.pageOpen {
		s.wingExpertUI.pageOpen = true
	}

	if resourceID == WingExpertSoftRight || resourceID == SkillSoftRight {
		s.closeWingExpertPage()
		return
	}

	switch resourceID {
	case WingExpertBagGridTable:
		s.handleWingExpertBagCellClick(pkt, extra)
	case WingExpertLeftSlotTable:
		s.handleWingExpertLeftBoxClick(pkt, extra)
	case WingExpertBtnCraft:
		s.wingExpertCraftFeather()
	case WingExpertBtnDecompose:
		s.wingExpertDecomposeFeather()
	case WingExpertBtnInspect:
		s.clearSilverFallbackConfirm()
		s.wingExpertInspectTarget()
	case WingExpertBtnUnload:
		s.clearSilverFallbackConfirm()
		s.wingExpertUI.leftID = 0
		s.wingExpertUI.inspectID = 0
		s.refreshWingExpertStateInPlace()
	default:
		s.refreshWingExpertStateInPlace()
	}
}

func (s *GameSession) handleWingExpertBagCellClick(pkt *protocol.Packet, extra int32) {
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
		s.sendWingExpertNotice("该格子为空")
		s.refreshWingExpertStateInPlace()
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	s.clearSilverFallbackConfirm()
	if actionCode == 2 {
		s.sendForgeItemDetail(selected)
		return
	}

	if (config.IsFeatherTemplateID(selected.TemplateID) || config.IsCraftedFeatherTemplateID(selected.TemplateID)) && selected.Count > 0 {
		s.wingExpertUI.leftID = selected.InstanceID
		s.wingExpertUI.inspectID = selected.InstanceID
		s.refreshWingExpertStateInPlace()
		return
	}

	s.sendWingExpertNotice("只能放入精羽材料或成品羽毛")
	s.refreshWingExpertStateInPlace()
}

func (s *GameSession) handleWingExpertLeftBoxClick(pkt *protocol.Packet, extra int32) {
	leftItem := s.findWingExpertLeftItem()
	if leftItem == nil {
		s.wingExpertUI.leftID = 0
		s.sendWingExpertNotice("请先在下方背包选择精羽材料或成品羽毛")
		s.refreshWingExpertStateInPlace()
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	if extra != 0 && actionCode == 0 {
		s.wingExpertUI.inspectID = leftItem.InstanceID
		s.refreshWingExpertStateInPlace()
		return
	}

	s.clearSilverFallbackConfirm()
	switch actionCode {
	case 1:
		s.sendForgeItemDetail(leftItem)
	case 2:
		if s.wingExpertUI.inspectID == s.wingExpertUI.leftID {
			s.wingExpertUI.inspectID = 0
		}
		s.wingExpertUI.leftID = 0
		s.refreshWingExpertStateInPlace()
	default:
		s.wingExpertUI.inspectID = leftItem.InstanceID
		s.refreshWingExpertStateInPlace()
	}
}

func (s *GameSession) wingExpertCraftFeather() {
	leftItem := s.findWingExpertLeftItem()
	if leftItem == nil {
		s.wingExpertUI.leftID = 0
		s.sendWingExpertNotice("请先在上方槽位放入精羽材料")
		s.refreshWingExpertStateInPlace()
		return
	}
	tpl, ok := config.GetFeatherTemplate(leftItem.TemplateID)
	if !ok || tpl == nil {
		s.sendWingExpertNotice("请先在上方槽位放入精羽材料再制作羽毛")
		s.refreshWingExpertStateInPlace()
		return
	}

	matID := leftItem.InstanceID
	actionKey := fmt.Sprintf("wing:craft:%d:%d", matID, leftItem.TemplateID)
	allowFallback := s.ConsumeSilverFallbackConfirm(actionKey)

	crafted, usedReserve, usedSilver, needConfirm, err := s.player.CraftFeatherFromMaterial(matID, allowFallback)
	if needConfirm {
		curReserve := s.player.GetReserveCoins()
		if curReserve < 0 {
			curReserve = 0
		}
		needSilver := tpl.CraftReserveCost - curReserve
		if needSilver < 0 {
			needSilver = 0
		}
		s.ArmSilverFallbackConfirm(actionKey)
		var msg string
		if curReserve > 0 {
			msg = fmt.Sprintf("储备金不足（需 %d，当前仅有 %d），再次点击制作羽毛将使用 %d 储备金与 %d 银两替代抵扣！", tpl.CraftReserveCost, curReserve, curReserve, needSilver)
		} else {
			msg = fmt.Sprintf("储备金不足（需 %d，当前储备金为 0），再次点击制作羽毛将直接使用 %d 银两替代抵扣！", tpl.CraftReserveCost, needSilver)
		}
		s.sendWingExpertNotice(msg)
		s.refreshWingExpertStateInPlace()
		return
	}
	if err != nil {
		s.sendWingExpertNotice(err.Error())
		s.refreshWingExpertStateInPlace()
		return
	}

	if remMat, remSlot, exists := s.player.FindBagItem(matID); exists && remMat != nil {
		s.sendItemSyncPacket(remMat, 0, remSlot-1)
	} else {
		s.wingExpertUI.leftID = 0
		if s.wingExpertUI.inspectID == matID {
			s.wingExpertUI.inspectID = 0
		}
		ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
		ackPkt.AddShort(3)
		ackPkt.AddInt(int32(matID))
		_ = s.SendPacket(ackPkt)
	}

	if crafted != nil {
		if _, cSlot, ok := s.player.FindBagItem(crafted.InstanceID); ok {
			s.sendItemSyncPacket(crafted, 0, cSlot-1)
		}
	}

	s.SyncWealth()
	s.SyncExperience()
	s.SyncVitals()
	_ = s.SavePlayer()

	if crafted != nil {
		s.sendWingExpertNotice(fmt.Sprintf("制作成功！获得 %s（%s），%s", crafted.Name, config.QualityTierName(crafted.Quality), formatCoinSpendDesc(usedReserve, usedSilver)))
	}
	s.refreshWingExpertStateInPlace()
}

func (s *GameSession) wingExpertDecomposeFeather() {
	s.clearSilverFallbackConfirm()
	leftItem := s.findWingExpertLeftItem()
	if leftItem == nil {
		s.wingExpertUI.leftID = 0
		s.sendWingExpertNotice("请先在上方槽位放入成品羽毛")
		s.refreshWingExpertStateInPlace()
		return
	}

	targetID := leftItem.InstanceID
	featherName, auraRefund, err := s.player.DecomposeFeather(targetID)
	if err != nil {
		s.sendWingExpertNotice(err.Error())
		s.refreshWingExpertStateInPlace()
		return
	}

	s.wingExpertUI.leftID = 0
	if s.wingExpertUI.inspectID == targetID {
		s.wingExpertUI.inspectID = 0
	}
	ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
	ackPkt.AddShort(3)
	ackPkt.AddInt(int32(targetID))
	_ = s.SendPacket(ackPkt)

	s.SyncWealth()
	_ = s.SavePlayer()

	s.sendWingExpertNotice(fmt.Sprintf("分解成功：【%s】已分解，返还灵气 +%d（80%%）", featherName, auraRefund))
	s.refreshWingExpertStateInPlace()
}
