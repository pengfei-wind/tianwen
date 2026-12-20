package app

import (
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

var _ npc.WingExpertMenuBridge = (*GameSession)(nil)

const (
	wingExpertDialogNone int8 = 0
	wingExpertDialogMain int8 = 1
)

// OpenWingExpertMenu 打开羽翼专家 Form 6 功能选择菜单（精羽制作与分解 / 羽翼追加 / 羽翼洗练）
func (s *GameSession) OpenWingExpertMenu(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	s.synthUI.pendingDialog = synthDialogNone
	s.synthUI.pendingBatchConsumableID = 0
	s.warehouseUI.reset()
	s.yunyouUI.reset()
	s.forgeUI.pendingDialog = forgeDialogNone
	s.equipCraftUI.pendingDialog = equipCraftDialogNone
	s.equipAppendUI.clearPendingDialog()
	s.clearSilverFallbackConfirm()

	s.wingExpertUI.pendingDialog = wingExpertDialogMain
	if npcID > 0 {
		s.wingExpertUI.npcID = npcID
	} else {
		s.wingExpertUI.npcID = 70013
	}

	s.sendTaskDialogPacket(0, 0, 1, "精羽淬炼，流光生翼！少侠今日需要办理哪项羽翼业务？")
	s.sendTaskDialogPacket(0, 1, 2, "精羽制作与分解")
	s.sendTaskDialogPacket(0, 2, 2, "羽翼追加")
	s.sendTaskDialogPacket(0, 3, 2, "羽翼洗练")
	s.sendTaskDialogPacket(0, 4, 2, "再见。")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) handleWingExpertDialog(idxTask int8) {
	if s == nil || s.player == nil {
		return
	}
	npcID := s.wingExpertUI.npcID
	s.wingExpertUI.pendingDialog = wingExpertDialogNone
	npcDef, _ := npc.GetNPC(npcID)
	switch idxTask {
	case 1:
		s.OpenWingExpertWorkshop(npcDef)
	case 2:
		s.OpenWingAppendPanel(npcID)
	case 3:
		s.OpenWingReforgePanel(npcID)
	}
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

	uiBytes := ui.BuildWingExpertUI(forgeBagRowCount(s.player))
	s.sendUIFormOpen(ui.WingExpertFormID, "189.ui", uiBytes, ui.WingExpertLeftPopupMenuSpec, ui.WingExpertBagPopupMenuSpec)
	_ = s.SendPacket(ui.WingExpertPlainFlagsPacket())
	s.refreshWingExpertStateInPlace()
	return true
}

func (s *GameSession) sendWingExpertNotice(msg string) {
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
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

	s.sendUIText(ui.WingExpertFormBase, "羽翼专家_@操作_@返回")

	leftSpec := "&"
	if leftItem != nil {
		badge := int32(0)
		if leftItem.Count > 1 {
			badge = leftItem.Count
		}
		leftSpec = fmt.Sprintf("#%d@%d@0@%d", uint32(leftItem.TemplateID), badge, leftItem.InstanceID)
	}
	s.sendUIText(ui.WingExpertLeftSlotTable, leftSpec)

	wealthText := fmt.Sprintf("9灵气:%d  储备:%d", s.player.Wealth.Aura, s.player.GetReserveCoins())
	s.sendUIText(ui.WingExpertWealthLabel, wealthText)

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
	s.sendUIText(ui.WingExpertStatusLabel, statusText)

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
	s.sendUIText(ui.WingExpertBagGridTable, strings.Join(cells, "_@"))
}

func (s *GameSession) closeWingExpertPage() {
	s.wingExpertUI.close()
	s.clearSilverFallbackConfirm()
	s.sendUIFormClose(ui.WingExpertFormID)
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

	if resourceID == ui.WingExpertSoftRight || resourceID == ui.SkillSoftRight {
		s.closeWingExpertPage()
		return
	}

	switch resourceID {
	case ui.WingExpertBagGridTable:
		s.handleWingExpertBagCellClick(pkt, extra)
	case ui.WingExpertLeftSlotTable:
		s.handleWingExpertLeftBoxClick(pkt, extra)
	case ui.WingExpertBtnCraft:
		s.wingExpertCraftFeather()
	case ui.WingExpertBtnDecompose:
		s.wingExpertDecomposeFeather()
	case ui.WingExpertSoftLeft:
		leftItem := s.findWingExpertLeftItem()
		if leftItem != nil && config.IsFeatherTemplateID(leftItem.TemplateID) {
			s.wingExpertCraftFeather()
		} else if leftItem != nil && config.IsCraftedFeatherTemplateID(leftItem.TemplateID) {
			s.wingExpertDecomposeFeather()
		} else {
			s.sendWingExpertNotice("请先从下方背包放入精羽制作或成品羽毛分解")
			s.refreshWingExpertStateInPlace()
		}
	case ui.WingExpertBtnInspect:
		s.clearSilverFallbackConfirm()
		s.wingExpertInspectTarget()
	case ui.WingExpertBtnUnload:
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
