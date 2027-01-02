package panel

import (
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/economy"
	"tw_wind/lib/npc"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	wingExpertDialogNone int8 = 0
	wingExpertDialogMain int8 = 1
)

// OpenWingExpertMenu 打开羽翼专家 Form 6 功能选择菜单（精羽制作与分解 / 羽翼追加 / 羽翼洗练）
func (e *Env[S]) OpenWingExpertMenu(s S, npcID int32) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	s.ClearAllPendingNPCDialogs()

	s.PanelState().WingExpertUI.pendingDialog = wingExpertDialogMain
	if npcID > 0 {
		s.PanelState().WingExpertUI.npcID = npcID
	} else {
		s.PanelState().WingExpertUI.npcID = npc.WingExpertNPCID
	}

	s.SendTaskDialog(0, 0, 1, "精羽淬炼，流光生翼！少侠今日需要办理哪项羽翼业务？")
	s.SendTaskDialog(0, 1, 2, "精羽制作与分解")
	s.SendTaskDialog(0, 2, 2, "羽翼追加")
	s.SendTaskDialog(0, 3, 2, "羽翼洗练")
	s.SendTaskDialog(0, 4, 2, "再见。")
	s.SendTaskDialog(0, 0, 100, "")
}

func (e *Env[S]) handleWingExpertDialog(s S, idxTask int8) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	npcID := s.PanelState().WingExpertUI.npcID
	s.PanelState().WingExpertUI.pendingDialog = wingExpertDialogNone
	npcDef, _ := npc.GetNPC(npcID)
	switch idxTask {
	case 1:
		e.OpenWingExpertWorkshop(s, npcDef)
	case 2:
		e.OpenWingAppendPanel(s, npcID)
	case 3:
		e.OpenWingReforgePanel(s, npcID)
	}
}

// OpenWingExpertWorkshop 打开羽翼专家界面（Form 189）
func (e *Env[S]) OpenWingExpertWorkshop(s S, npcDef *npc.Definition) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}

	s.CloseMutuallyExclusivePanels()
	s.PanelState().WingExpertUI.reset()
	s.PanelState().WingExpertUI.pageOpen = true
	if npcDef != nil && npcDef.ID > 0 {
		s.PanelState().WingExpertUI.npcID = npcDef.ID
	} else {
		s.PanelState().WingExpertUI.npcID = npc.WingExpertNPCID
	}

	uiBytes := ui.BuildWingExpertUI(forgeBagRowCount(s.Player()))
	s.SendUIFormOpen(ui.WingExpertFormID, "189.ui", uiBytes, ui.WingExpertLeftPopupMenuSpec, ui.WingExpertBagPopupMenuSpec)
	_ = s.SendPacket(ui.WingExpertPlainFlagsPacket())
	e.refreshWingExpertStateInPlace(s)
	return true
}

func (e *Env[S]) findWingExpertLeftItem(s S) *player.Item {
	if s.IsNil() || s.Player() == nil || s.PanelState().WingExpertUI.leftID <= 0 {
		return nil
	}
	if it, _, ok := s.Player().FindBagItem(s.PanelState().WingExpertUI.leftID); ok && it != nil && it.Count > 0 {
		if config.IsFeatherTemplateID(it.TemplateID) || config.IsCraftedFeatherTemplateID(it.TemplateID) {
			return it
		}
	}
	return nil
}

func (e *Env[S]) refreshWingExpertStateInPlace(s S) {
	if s.Player() == nil {
		return
	}

	leftItem := e.findWingExpertLeftItem(s)
	if leftItem == nil {
		s.PanelState().WingExpertUI.leftID = 0
	}

	s.SendUIText(ui.WingExpertFormBase, "羽翼专家_@操作_@返回")

	leftSpec := "&"
	if leftItem != nil {
		badge := int32(0)
		if leftItem.Count > 1 {
			badge = leftItem.Count
		}
		leftSpec = fmt.Sprintf("#%d@%d@0@%d", uint32(leftItem.TemplateID), badge, leftItem.InstanceID)
	}
	s.SendUIText(ui.WingExpertLeftSlotTable, leftSpec)

	wealthText := fmt.Sprintf("9灵气:%d  储备:%d", s.Player().Wealth.Aura, s.Player().GetReserveCoins())
	s.SendUIText(ui.WingExpertWealthLabel, wealthText)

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
	s.SendUIText(ui.WingExpertStatusLabel, statusText)

	grid := e.buildForgeBagGridCells(s)
	cells := make([]string, len(grid))
	for i, it := range grid {
		if it == nil {
			cells[i] = "&"
			continue
		}
		cProto := it.TemplateID
		if it.Type == player.ItemTypeEquip || it.Slot != player.EquipSlotNone {
			it.SyncMetaFromTemplate()
			cProto = config.ClientPrototypeID(it.TemplateID, it.Quality)
		} else if !config.IsCraftedFeatherTemplateID(it.TemplateID) && !config.IsFeatherTemplateID(it.TemplateID) {
			cProto = config.NormalizeItemTemplateID(it.TemplateID)
		}
		badge := int32(0)
		if it.Count > 1 {
			badge = it.Count
		}
		cells[i] = fmt.Sprintf("#%d@%d@1@%d", uint32(cProto), badge, it.InstanceID)
	}
	s.SendUIText(ui.WingExpertBagGridTable, strings.Join(cells, "_@"))
}

func (e *Env[S]) closeWingExpertPage(s S) {
	s.PanelState().WingExpertUI.close()
	s.ClearSilverFallbackConfirm()
	s.SendUIFormClose(ui.WingExpertFormID)
}

func (e *Env[S]) wingExpertInspectTarget(s S) {
	candidates := []int64{s.PanelState().WingExpertUI.inspectID, s.PanelState().WingExpertUI.leftID}
	var target *player.Item
	for _, id := range candidates {
		if id <= 0 {
			continue
		}
		if it, _, _, ok := s.Player().FindItem(id); ok && it != nil {
			target = it
			break
		}
	}
	if target == nil {
		s.PanelState().WingExpertUI.inspectID = 0
		s.SendNotice("请先放入精羽或成品羽毛再查看属性")
		e.refreshWingExpertStateInPlace(s)
		return
	}
	e.sendForgeItemDetail(s, target)
}

func (e *Env[S]) handleWingExpertUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.Player() == nil {
		return
	}
	if subCmd == 5 {
		s.PanelState().WingExpertUI.close()
		s.ClearSilverFallbackConfirm()
		return
	}
	if !s.PanelState().WingExpertUI.pageOpen {
		s.PanelState().WingExpertUI.pageOpen = true
	}

	if resourceID == ui.WingExpertSoftRight || resourceID == ui.SkillSoftRight {
		e.closeWingExpertPage(s)
		return
	}

	switch resourceID {
	case ui.WingExpertBagGridTable:
		e.handleWingExpertBagCellClick(s, pkt, extra)
	case ui.WingExpertLeftSlotTable:
		e.handleWingExpertLeftBoxClick(s, pkt, extra)
	case ui.WingExpertBtnCraft:
		e.wingExpertCraftFeather(s)
	case ui.WingExpertBtnDecompose:
		e.wingExpertDecomposeFeather(s)
	case ui.WingExpertSoftLeft:
		leftItem := e.findWingExpertLeftItem(s)
		if leftItem != nil && config.IsFeatherTemplateID(leftItem.TemplateID) {
			e.wingExpertCraftFeather(s)
		} else if leftItem != nil && config.IsCraftedFeatherTemplateID(leftItem.TemplateID) {
			e.wingExpertDecomposeFeather(s)
		} else {
			s.SendNotice("请先从下方背包放入精羽制作或成品羽毛分解")
			e.refreshWingExpertStateInPlace(s)
		}
	case ui.WingExpertBtnInspect:
		s.ClearSilverFallbackConfirm()
		e.wingExpertInspectTarget(s)
	case ui.WingExpertBtnUnload:
		s.ClearSilverFallbackConfirm()
		s.PanelState().WingExpertUI.leftID = 0
		s.PanelState().WingExpertUI.inspectID = 0
		e.refreshWingExpertStateInPlace(s)
	default:
		e.refreshWingExpertStateInPlace(s)
	}
}

func (e *Env[S]) handleWingExpertBagCellClick(s S, pkt *protocol.Packet, extra int32) {
	grid := e.buildForgeBagGridCells(s)
	var selected *player.Item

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
			if it, _, found := s.Player().FindBagItem(idVal); found {
				selected = it
			}
		}
	}

	if selected == nil && len(pkt.Elements) < 9 && extra >= 0 && int(extra) < len(grid) {
		selected = grid[int(extra)]
	}

	if selected == nil {
		s.SendNotice("该格子为空")
		e.refreshWingExpertStateInPlace(s)
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	s.ClearSilverFallbackConfirm()
	if actionCode == 2 {
		e.sendForgeItemDetail(s, selected)
		return
	}

	if (config.IsFeatherTemplateID(selected.TemplateID) || config.IsCraftedFeatherTemplateID(selected.TemplateID)) && selected.Count > 0 {
		s.PanelState().WingExpertUI.leftID = selected.InstanceID
		s.PanelState().WingExpertUI.inspectID = selected.InstanceID
		e.refreshWingExpertStateInPlace(s)
		return
	}

	s.SendNotice("只能放入精羽材料或成品羽毛")
	e.refreshWingExpertStateInPlace(s)
}

func (e *Env[S]) handleWingExpertLeftBoxClick(s S, pkt *protocol.Packet, extra int32) {
	leftItem := e.findWingExpertLeftItem(s)
	if leftItem == nil {
		s.PanelState().WingExpertUI.leftID = 0
		s.SendNotice("请先在下方背包选择精羽材料或成品羽毛")
		e.refreshWingExpertStateInPlace(s)
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	if extra != 0 && actionCode == 0 {
		s.PanelState().WingExpertUI.inspectID = leftItem.InstanceID
		e.refreshWingExpertStateInPlace(s)
		return
	}

	s.ClearSilverFallbackConfirm()
	switch actionCode {
	case 1:
		e.sendForgeItemDetail(s, leftItem)
	case 2:
		if s.PanelState().WingExpertUI.inspectID == s.PanelState().WingExpertUI.leftID {
			s.PanelState().WingExpertUI.inspectID = 0
		}
		s.PanelState().WingExpertUI.leftID = 0
		e.refreshWingExpertStateInPlace(s)
	default:
		s.PanelState().WingExpertUI.inspectID = leftItem.InstanceID
		e.refreshWingExpertStateInPlace(s)
	}
}

func (e *Env[S]) wingExpertCraftFeather(s S) {
	leftItem := e.findWingExpertLeftItem(s)
	if leftItem == nil {
		s.PanelState().WingExpertUI.leftID = 0
		s.SendNotice("请先在上方槽位放入精羽材料")
		e.refreshWingExpertStateInPlace(s)
		return
	}
	tpl, ok := config.GetFeatherTemplate(leftItem.TemplateID)
	if !ok || tpl == nil {
		s.SendNotice("请先在上方槽位放入精羽材料再制作羽毛")
		e.refreshWingExpertStateInPlace(s)
		return
	}

	matID := leftItem.InstanceID
	actionKey := fmt.Sprintf("wing:craft:%d:%d", matID, leftItem.TemplateID)
	allowFallback := s.ConsumeSilverFallbackConfirm(actionKey)

	crafted, usedReserve, usedSilver, needConfirm, err := s.Player().CraftFeatherFromMaterial(matID, allowFallback)
	if needConfirm {
		curReserve := s.Player().GetReserveCoins()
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
		s.SendNotice(msg)
		e.refreshWingExpertStateInPlace(s)
		return
	}
	if err != nil {
		s.SendNotice(err.Error())
		e.refreshWingExpertStateInPlace(s)
		return
	}

	if remMat, remSlot, exists := s.Player().FindBagItem(matID); exists && remMat != nil {
		s.SendItemSync(remMat, 0, remSlot-1)
	} else {
		s.PanelState().WingExpertUI.leftID = 0
		if s.PanelState().WingExpertUI.inspectID == matID {
			s.PanelState().WingExpertUI.inspectID = 0
		}
		s.SendInventoryRemove(matID)
	}

	if crafted != nil {
		if _, cSlot, ok := s.Player().FindBagItem(crafted.InstanceID); ok {
			s.SendItemSync(crafted, 0, cSlot-1)
		}
	}

	s.SyncWealth()
	s.SyncExperience()
	s.SyncVitals()
	_ = s.SavePlayer()

	if crafted != nil {
		s.SendNotice(fmt.Sprintf("制作成功！获得 %s（%s），%s", crafted.Name, config.QualityTierName(crafted.Quality), economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
	}
	e.refreshWingExpertStateInPlace(s)
}

func (e *Env[S]) wingExpertDecomposeFeather(s S) {
	s.ClearSilverFallbackConfirm()
	leftItem := e.findWingExpertLeftItem(s)
	if leftItem == nil {
		s.PanelState().WingExpertUI.leftID = 0
		s.SendNotice("请先在上方槽位放入成品羽毛")
		e.refreshWingExpertStateInPlace(s)
		return
	}

	targetID := leftItem.InstanceID
	featherName, auraRefund, err := s.Player().DecomposeFeather(targetID)
	if err != nil {
		s.SendNotice(err.Error())
		e.refreshWingExpertStateInPlace(s)
		return
	}

	s.PanelState().WingExpertUI.leftID = 0
	if s.PanelState().WingExpertUI.inspectID == targetID {
		s.PanelState().WingExpertUI.inspectID = 0
	}
	s.SendInventoryRemove(targetID)

	s.SyncWealth()
	_ = s.SavePlayer()

	s.SendNotice(fmt.Sprintf("分解成功：【%s】已分解，返还灵气 +%d", featherName, auraRefund))
	e.refreshWingExpertStateInPlace(s)
}

func (e *Env[S]) OpenWingReforgePanel(s S, npcID int32) {
	if s.IsNil() || s.Player() == nil {
		return
	}

	s.CloseMutuallyExclusivePanels()
	s.PanelState().WingReforgeUI.reset()
	if npcID > 0 {
		s.PanelState().WingReforgeUI.npcID = npcID
	} else {
		s.PanelState().WingReforgeUI.npcID = wingAppendDefaultNPCID
	}

	if s.Player().Equipment != nil {
		s.Player().Equipment.RLock()
		if eq := s.Player().Equipment.Slots[int16(player.EquipSlotWing)]; eq != nil && eq.IsWing() {
			s.PanelState().WingReforgeUI.targetID = eq.InstanceID
		}
		s.Player().Equipment.RUnlock()
	}

	s.PanelState().WingReforgeUI.pageOpen = true
	uiBytes := ui.BuildWingReforgeUI(0)
	s.SendUIFormOpen(ui.WingReforgeFormID, "194.ui", uiBytes, ui.WingReforgeBagPickPopupMenuSpec)
	_ = s.SendPacket(ui.WingReforgePlainFlagsPacket())
	e.refreshWingReforgeInPlace(s)
}

func (e *Env[S]) closeWingReforgePage(s S) {
	s.PanelState().WingReforgeUI.close()
	s.SendUIFormClose(ui.WingReforgeFormID)
}

func (e *Env[S]) findSelectedWingReforgeItem(s S) (*player.Item, bool) {
	if s.IsNil() || s.Player() == nil || s.PanelState().WingReforgeUI.targetID <= 0 {
		return nil, false
	}
	if it, _, ok := s.Player().FindEquippedItem(s.PanelState().WingReforgeUI.targetID); ok && it != nil && it.IsWing() {
		return it, true
	}
	if it, _, ok := s.Player().FindBagItem(s.PanelState().WingReforgeUI.targetID); ok && it != nil && it.IsWing() {
		return it, false
	}
	return nil, false
}

func (e *Env[S]) sendWingWutongCrystalDetail(s S) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	owned := s.Player().CountWingWutongCrystals()
	s.SendItemDetail(config.WingWutongCrystalID, config.FormatWingWutongCrystalDetailDescription(owned))
}

func (e *Env[S]) refreshWingReforgeInPlace(s S) {
	if s.Player() == nil {
		return
	}

	selected, _ := e.findSelectedWingReforgeItem(s)
	if selected == nil {
		s.PanelState().WingReforgeUI.targetID = 0
	}

	s.SendUIText(ui.WingReforgeFormBase, "属性点化_@确定_@返回")
	s.SendUIText(ui.WingReforgeStatusLabel, "0请选择要点化的装备:")
	s.SendUIText(ui.WingReforgeMatTitleLabel, "0点化所需材料:")
	s.SendUIText(ui.WingReforgeEffectTitleLabel, "0点化效果:")
	s.SendUIText(ui.WingReforgeBonusLabel, "0点化可重新生成装备随机属性点")
	s.SendUIText(ui.WingReforgeBtnDo, "0确认点化")

	wingSpec := fmt.Sprintf("$%d@%d@0_@0请点击选择羽翼@%d@0", ui.WingReforgeEmptySlotIconID, ui.WingReforgeBagActionCode, ui.WingReforgeBagActionCode)
	owned := s.Player().CountWingWutongCrystals()
	crystalID := config.WingWutongCrystalID
	crystalSpec := fmt.Sprintf("#%d@0@%d@%d", uint32(crystalID), ui.WingReforgeDirectActionCode, crystalID)

	if selected != nil {
		selected.SyncMetaFromTemplate()
		qTier := selected.Quality
		if qTier < config.QualityCommon {
			qTier = config.QualityCommon
		}
		colorDigit := forgeTitleColorDigit(qTier)
		clientProto := config.ClientPrototypeID(selected.TemplateID, qTier)
		display := fmt.Sprintf("%s[%s]", config.FormatWingDisplayName(selected.Name, qTier), config.QualityTierName(qTier))
		wingSpec = fmt.Sprintf("#%d@0@%d@%d_@%d%s@%d@%d", uint32(clientProto), ui.WingReforgeBagActionCode, selected.InstanceID, colorDigit, display, ui.WingReforgeBagActionCode, selected.InstanceID)
	}

	costPrefix := "0"
	if owned < 1 {
		costPrefix = "2"
	}
	costText := fmt.Sprintf("%s%s×1    [剩余%d]", costPrefix, config.WingWutongCrystalName, owned)

	s.SendUIText(ui.WingReforgeWingSlotTable, wingSpec)
	s.SendUIText(ui.WingReforgeCrystalSlotTable, crystalSpec)
	s.SendUIText(ui.WingReforgeCostLabel, costText)
}

func (e *Env[S]) handleWingReforgeUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.Player() == nil {
		return
	}
	if subCmd == 5 {
		s.PanelState().WingReforgeUI.close()
		return
	}
	if !s.PanelState().WingReforgeUI.pageOpen {
		s.PanelState().WingReforgeUI.pageOpen = true
	}

	if resourceID == ui.WingReforgeSoftRight || resourceID == ui.SkillSoftRight {
		e.closeWingReforgePage(s)
		return
	}

	switch resourceID {
	case ui.WingReforgeBagTable:
		e.handleWingReforgeBagClick(s, pkt, extra)
	case ui.WingReforgeWingSlotTable:
		e.handleWingReforgeWingSlotClick(s, pkt)
	case ui.WingReforgeCrystalSlotTable:
		e.sendWingWutongCrystalDetail(s)
	case ui.WingReforgeBtnDo, ui.WingReforgeSoftLeft:
		e.doWingReforge(s)
	case ui.WingReforgeBtnInspect:
		selected, _ := e.findSelectedWingReforgeItem(s)
		if selected == nil {
			s.SendNotice("请先放入羽翼装备再查看属性")
			e.refreshWingReforgeInPlace(s)
			return
		}
		e.sendForgeItemDetail(s, selected)
	case ui.WingReforgeBtnClear:
		s.PanelState().WingReforgeUI.targetID = 0
		e.refreshWingReforgeInPlace(s)
	default:
		e.refreshWingReforgeInPlace(s)
	}
}

func (e *Env[S]) handleWingReforgeBagClick(s S, pkt *protocol.Packet, extra int32) {
	grid := e.buildForgeBagGridCells(s)
	selected := e.resolveEquipAppendBagItem(s, pkt, extra, grid)
	if selected == nil {
		s.SendNotice("该格子为空")
		e.refreshWingReforgeInPlace(s)
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	if actionCode == 2 {
		e.sendForgeItemDetail(s, selected)
		return
	}

	if !selected.IsWing() {
		s.SendNotice("请放入羽翼装备进行洗练")
		e.refreshWingReforgeInPlace(s)
		return
	}

	s.PanelState().WingReforgeUI.targetID = selected.InstanceID
	e.refreshWingReforgeInPlace(s)
}

func (e *Env[S]) handleWingReforgeWingSlotClick(s S, pkt *protocol.Packet) {
	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	var pickedID int64
	if len(pkt.Elements) >= 4 {
		if idVal, ok := pkt.GetInteger(3); ok && idVal > 0 {
			pickedID = idVal
		}
	}

	if pickedID > 0 {
		var picked *player.Item
		if it, _, ok := s.Player().FindBagItem(pickedID); ok && it != nil {
			picked = it
		} else if it, _, ok := s.Player().FindEquippedItem(pickedID); ok && it != nil {
			picked = it
		}
		if picked != nil {
			if actionCode == 2 {
				e.sendForgeItemDetail(s, picked)
				return
			}
			if !picked.IsWing() {
				s.SendNotice("请放入羽翼装备进行洗练")
				return
			}
			s.PanelState().WingReforgeUI.targetID = picked.InstanceID
			s.SendUIFormClose(ui.WingReforgeNativeBagFormID)
			e.refreshWingReforgeInPlace(s)
			return
		}
	}

	selected, _ := e.findSelectedWingReforgeItem(s)
	if selected == nil {
		s.PanelState().WingReforgeUI.targetID = 0
		e.refreshWingReforgeInPlace(s)
		return
	}

	switch actionCode {
	case 1:
		e.doWingReforge(s)
	case 2:
		e.sendForgeItemDetail(s, selected)
	case 3:
		s.PanelState().WingReforgeUI.targetID = 0
		e.refreshWingReforgeInPlace(s)
	default:
		e.sendForgeItemDetail(s, selected)
	}
}

func (e *Env[S]) doWingReforge(s S) {
	selected, _ := e.findSelectedWingReforgeItem(s)
	if selected == nil {
		s.PanelState().WingReforgeUI.targetID = 0
		s.SendNotice("请先放入羽翼装备进行洗练")
		e.refreshWingReforgeInPlace(s)
		return
	}

	res, err := s.Player().ReforgeWingBonusPoints(selected.InstanceID)
	if err != nil {
		s.SendNotice(err.Error())
		e.refreshWingReforgeInPlace(s)
		return
	}

	for _, rmID := range res.RemovedCrystalIDs {
		s.SendInventoryRemove(rmID)
	}
	for _, entry := range res.UpdatedCrystals {
		if entry.Item != nil {
			s.SendItemSync(entry.Item, 0, entry.GridSlot)
		}
	}

	if res.Item != nil {
		if res.IsEquipped {
			s.SendItemSync(res.Item, int8(res.Item.Slot), 0)
			s.SyncVitals()
		} else {
			gridSlot := res.ContainerSlot - 1
			if gridSlot < 0 {
				gridSlot = 0
			}
			s.SendItemSync(res.Item, 0, gridSlot)
		}
	}

	_ = s.SavePlayer()

	bp := config.EquipmentBonusPoints{
		Strength:  res.NewBonus.Strength,
		Defense:   res.NewBonus.Defense,
		Vitality:  res.NewBonus.Vitality,
		Intellect: res.NewBonus.Intellect,
		Agility:   res.NewBonus.Agility,
	}
	if lines := bp.FormatDetailLines(); len(lines) > 0 {
		s.SendNotice(fmt.Sprintf("洗练成功！【%s】获得附加属性：%s（消耗 %sx1）", res.Item.Name, strings.Join(lines, "、"), config.WingWutongCrystalName))
	} else {
		s.SendNotice(fmt.Sprintf("洗练完成！【%s】本次未附加属性（消耗 %sx1）", res.Item.Name, config.WingWutongCrystalName))
	}
	e.refreshWingReforgeInPlace(s)
}
