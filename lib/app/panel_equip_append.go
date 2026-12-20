package app

import (
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	equipAppendDialogNone          int8  = 0
	equipAppendDialogChooseAttr    int8  = 1
	equipAppendDialogConfirmSilver int8  = 2
	equipAppendDefaultNPCID        int32 = 70038
	wingAppendDefaultNPCID         int32 = 70013
)

// OpenEquipAppendPanel 打开天工铸造师装备追加界面（Form 193）
func (s *GameSession) OpenEquipAppendPanel(npcID int32) {
	if s == nil || s.player == nil {
		return
	}

	s.closeMutuallyExclusivePanels()
	s.equipAppendUI.reset()
	s.equipAppendUI.wingMode = false
	if npcID > 0 {
		s.equipAppendUI.npcID = npcID
	} else {
		s.equipAppendUI.npcID = equipAppendDefaultNPCID
	}

	s.renderEquipAppendForm()
}

// OpenWingAppendPanel 打开羽翼专家羽翼追加界面（Form 193）
func (s *GameSession) OpenWingAppendPanel(npcID int32) {
	if s == nil || s.player == nil {
		return
	}

	s.closeMutuallyExclusivePanels()
	s.equipAppendUI.reset()
	s.equipAppendUI.wingMode = true
	if npcID > 0 {
		s.equipAppendUI.npcID = npcID
	} else {
		s.equipAppendUI.npcID = wingAppendDefaultNPCID
	}

	s.renderEquipAppendForm()
}

func (s *GameSession) renderEquipAppendForm() {
	if s == nil || s.player == nil {
		return
	}
	s.equipAppendUI.pageOpen = true
	uiBytes := ui.BuildEquipAppendUI(forgeBagRowCount(s.player))
	slotPopup := ui.EquipAppendSlotPopupMenuSpec
	if s.equipAppendUI.wingMode {
		slotPopup = ui.WingAppendSlotPopupMenuSpec
	}
	s.sendUIFormOpen(ui.EquipAppendFormID, "193.ui", uiBytes, slotPopup, ui.EquipAppendBagPopupMenuSpec)
	_ = s.SendPacket(ui.EquipAppendPlainFlagsPacket())
	s.refreshEquipAppendInPlace()
}

func (s *GameSession) canItemAppendInCurrentMode(it *Item) bool {
	if it == nil {
		return false
	}
	if s.equipAppendUI.wingMode {
		return it.CanWingAppend()
	}
	return it.CanAppend()
}

func (s *GameSession) availableAppendStatsInCurrentMode(it *Item) []config.EquipAppendStatDef {
	if it == nil {
		return nil
	}
	if s.equipAppendUI.wingMode {
		return it.AvailableWingAppendStats()
	}
	return it.AvailableAppendStats()
}

func (s *GameSession) lookupAppendStatDefInCurrentMode(statKey string) (config.EquipAppendStatDef, bool) {
	if s.equipAppendUI.wingMode {
		return config.GetWingAppendStatDef(statKey)
	}
	return config.GetEquipAppendStatDef(statKey)
}

func (s *GameSession) emptyEquipAppendTargetNotice() string {
	if s.equipAppendUI.wingMode {
		return "请先从下方背包放入可追加的羽翼"
	}
	return "请先从下方背包放入可追加的装备"
}

func (s *GameSession) findSelectedEquipAppendItem() *Item {
	if s == nil || s.player == nil || s.equipAppendUI.targetID <= 0 {
		return nil
	}
	it, _, ok := s.player.FindBagItem(s.equipAppendUI.targetID)
	if !ok || it == nil || !s.canItemAppendInCurrentMode(it) {
		return nil
	}
	return it
}

func (s *GameSession) sendEquipAppendNotice(msg string) {
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
}

func (s *GameSession) closeEquipAppendPage() {
	if s.equipAppendUI.selectOpen {
		s.sendUIFormClose(ui.EquipAppendSelectFormID)
	}
	s.equipAppendUI.close()
	s.clearSilverFallbackConfirm()
	s.sendUIFormClose(ui.EquipAppendFormID)
}

func (s *GameSession) sendFireEssenceTemplateDetail(tpl *config.MaterialTemplate) {
	if s.player == nil || tpl == nil {
		return
	}
	desc := fmt.Sprintf("*9%s\n*0%s", tpl.Name, tpl.Description)
	resPkt := protocol.NewPacket(protocol.OpItemDetail)
	resPkt.AddByte(1)
	resPkt.AddInt(tpl.TemplateID)
	resPkt.AddString(desc)
	_ = s.SendPacket(resPkt)
}

func (s *GameSession) refreshEquipAppendInPlace() {
	if s.player == nil {
		return
	}

	selected := s.findSelectedEquipAppendItem()
	if selected == nil {
		s.equipAppendUI.targetID = 0
	}

	wingMode := s.equipAppendUI.wingMode
	if wingMode {
		s.sendUIText(ui.EquipAppendFormBase, "羽翼追加_@操作_@返回")
		s.sendUIText(ui.EquipAppendBtnDo, "0追加羽翼")
	} else {
		s.sendUIText(ui.EquipAppendFormBase, "装备追加_@操作_@返回")
		s.sendUIText(ui.EquipAppendBtnDo, "0追加装备")
	}

	equipSpec := fmt.Sprintf("$%d@0@0", equipCraftEmptySlotIconID)
	fireSpec := fmt.Sprintf("$%d@0@0", equipCraftEmptySlotIconID)
	statusText := "0" + s.emptyEquipAppendTargetNotice()
	costText := "9消耗：—"

	if selected != nil {
		selected.SyncMetaFromTemplate()
		qTier := selected.Quality
		if qTier < config.QualityCommon {
			qTier = config.QualityCommon
		}
		colorDigit := forgeTitleColorDigit(qTier)
		clientProto := config.ClientPrototypeID(selected.TemplateID, qTier)
		equipSpec = fmt.Sprintf("#%d@0@0@%d", uint32(clientProto), selected.InstanceID)

		if selected.AppendLevel > 0 && selected.AppendStatKey != "" {
			statName := selected.AppendStatKey
			if def, ok := s.lookupAppendStatDefInCurrentMode(selected.AppendStatKey); ok {
				statName = def.Name
			}
			statusText = fmt.Sprintf("%d%s %s+%d/%d", colorDigit, selected.Name, statName, selected.AppendLevel, config.MaxEquipmentAppendLevel)
		} else {
			statusText = fmt.Sprintf("%d%s 未追加(0/%d)", colorDigit, selected.Name, config.MaxEquipmentAppendLevel)
		}

		avail := s.availableAppendStatsInCurrentMode(selected)
		if selected.AppendLevel >= config.MaxEquipmentAppendLevel {
			if len(avail) > 1 {
				costText = "3已满12级(可点追加切换属性)"
				var swTier int8
				var ok bool
				if wingMode {
					swTier, _, _, _, _, ok = config.WingAppendSwitchCost(selected.AppendLevel)
				} else {
					swTier, _, _, ok = config.EquipAppendSwitchCost(selected.AppendLevel)
				}
				if ok {
					if fireTpl, okTpl := config.GetFireEssenceTemplateByTier(swTier); okTpl && fireTpl != nil {
						owned := s.player.CountFireEssenceByTier(swTier)
						fireSpec = fmt.Sprintf("#%d@%d@0@%d", uint32(fireTpl.TemplateID), owned, fireTpl.TemplateID)
					}
				}
			} else {
				costText = "3已满12级上限"
			}
		} else if wingMode {
			if fireTier, fireCount, coinCost, auraCost, cultCost, ok := config.WingAppendCost(selected.AppendLevel); ok {
				if fireTpl, okTpl := config.GetFireEssenceTemplateByTier(fireTier); okTpl && fireTpl != nil {
					owned := s.player.CountFireEssenceByTier(fireTier)
					fireSpec = fmt.Sprintf("#%d@%d@0@%d", uint32(fireTpl.TemplateID), owned, fireTpl.TemplateID)
					totalCoins := s.player.GetReserveCoins() + s.player.GetSilver()
					prefix := "0"
					if owned < fireCount || totalCoins < coinCost || s.player.Wealth.Aura < auraCost || s.player.Wealth.Cultivation < cultCost {
						prefix = "2"
					}
					costText = fmt.Sprintf("%s%sx%d 灵%d 修%d", prefix, fireTpl.Name, fireCount, auraCost, cultCost)
				}
			}
		} else if fireTier, fireCount, coinCost, ok := config.EquipAppendCost(selected.AppendLevel); ok {
			if fireTpl, okTpl := config.GetFireEssenceTemplateByTier(fireTier); okTpl && fireTpl != nil {
				owned := s.player.CountFireEssenceByTier(fireTier)
				fireSpec = fmt.Sprintf("#%d@%d@0@%d", uint32(fireTpl.TemplateID), owned, fireTpl.TemplateID)
				totalCoins := s.player.GetReserveCoins() + s.player.GetSilver()
				prefix := "0"
				if owned < fireCount || totalCoins < coinCost {
					prefix = "2"
				}
				costText = fmt.Sprintf("%s需%sx%d 币%d", prefix, fireTpl.Name, fireCount, coinCost)
			}
		}
	}

	s.sendUIText(ui.EquipAppendEquipSlotTable, equipSpec)
	s.sendUIText(ui.EquipAppendFireSlotTable, fireSpec)
	s.sendUIText(ui.EquipAppendStatusLabel, statusText)
	s.sendUIText(ui.EquipAppendCostLabel, costText)
	if wingMode {
		s.sendUIText(ui.EquipAppendSilverLabel, fmt.Sprintf("9储:%d 灵:%d 修:%d", s.player.GetReserveCoins(), s.player.Wealth.Aura, s.player.Wealth.Cultivation))
	} else {
		s.sendUIText(ui.EquipAppendSilverLabel, fmt.Sprintf("9储备:%d  银两:%d", s.player.GetReserveCoins(), s.player.GetSilver()))
	}
	s.sendUIText(ui.EquipAppendBagTable, s.renderEquipAppendBagCells())
}

func (s *GameSession) renderEquipAppendBagCells() string {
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
	return strings.Join(cells, "_@")
}

func (s *GameSession) handleEquipAppendUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}
	if subCmd == 5 {
		if !s.equipAppendUI.selectOpen {
			s.equipAppendUI.close()
			s.clearSilverFallbackConfirm()
		} else {
			s.equipAppendUI.pageOpen = false
		}
		return
	}
	if !s.equipAppendUI.pageOpen {
		s.equipAppendUI.pageOpen = true
	}

	if resourceID == ui.EquipAppendSoftRight || resourceID == ui.SkillSoftRight {
		s.closeEquipAppendPage()
		return
	}

	switch resourceID {
	case ui.EquipAppendBagTable:
		s.handleEquipAppendBagClick(pkt, extra)
	case ui.EquipAppendEquipSlotTable:
		s.handleEquipAppendEquipSlotClick(pkt, extra)
	case ui.EquipAppendFireSlotTable:
		s.handleEquipAppendFireSlotClick()
	case ui.EquipAppendBtnDo, ui.EquipAppendSoftLeft:
		s.openEquipAppendAttrDialog()
	case ui.EquipAppendBtnInspect:
		s.clearSilverFallbackConfirm()
		selected := s.findSelectedEquipAppendItem()
		if selected == nil {
			s.sendEquipAppendNotice(s.emptyEquipAppendTargetNotice())
			s.refreshEquipAppendInPlace()
			return
		}
		s.sendForgeItemDetail(selected)
	case ui.EquipAppendBtnClear:
		s.clearSilverFallbackConfirm()
		s.equipAppendUI.targetID = 0
		s.equipAppendUI.clearPendingDialog()
		s.refreshEquipAppendInPlace()
	default:
		s.refreshEquipAppendInPlace()
	}
}

func (s *GameSession) resolveEquipAppendBagItem(pkt *protocol.Packet, extra int32, grid []*Item) *Item {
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
	return selected
}

func (s *GameSession) handleEquipAppendBagClick(pkt *protocol.Packet, extra int32) {
	grid := s.buildForgeBagGridCells()
	selected := s.resolveEquipAppendBagItem(pkt, extra, grid)
	if selected == nil {
		s.sendEquipAppendNotice("该格子为空")
		s.refreshEquipAppendInPlace()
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

	if s.equipAppendUI.wingMode {
		if !selected.CanWingAppend() {
			s.sendEquipAppendNotice("只能放入可追加的羽翼")
			s.refreshEquipAppendInPlace()
			return
		}
		if len(selected.AvailableWingAppendStats()) == 0 {
			s.sendEquipAppendNotice("该羽翼没有可追加的属性")
			s.refreshEquipAppendInPlace()
			return
		}
	} else {
		if selected.Type != ItemTypeEquip && selected.Slot == EquipSlotNone {
			s.sendEquipAppendNotice("只能放入可追加的装备（不含羽翼）")
			s.refreshEquipAppendInPlace()
			return
		}
		if selected.IsWing() {
			s.sendEquipAppendNotice("羽翼类装备无法进行装备追加，请前往羽翼专家处进行羽翼追加")
			s.refreshEquipAppendInPlace()
			return
		}
		if !selected.CanAppend() {
			s.sendEquipAppendNotice("只能放入可追加的装备（不含羽翼）")
			s.refreshEquipAppendInPlace()
			return
		}
		if len(selected.AvailableAppendStats()) == 0 {
			s.sendEquipAppendNotice("该装备没有可追加的基础属性")
			s.refreshEquipAppendInPlace()
			return
		}
	}

	s.equipAppendUI.targetID = selected.InstanceID
	s.equipAppendUI.clearPendingDialog()
	s.refreshEquipAppendInPlace()
}

func (s *GameSession) handleEquipAppendEquipSlotClick(pkt *protocol.Packet, extra int32) {
	selected := s.findSelectedEquipAppendItem()
	if selected == nil {
		s.equipAppendUI.targetID = 0
		s.equipAppendUI.clearPendingDialog()
		s.sendEquipAppendNotice(s.emptyEquipAppendTargetNotice())
		s.refreshEquipAppendInPlace()
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}
	if extra != 0 && actionCode == 0 {
		s.refreshEquipAppendInPlace()
		return
	}

	s.clearSilverFallbackConfirm()
	switch actionCode {
	case 1:
		s.openEquipAppendAttrDialog()
	case 2:
		s.sendForgeItemDetail(selected)
	case 3:
		s.equipAppendUI.targetID = 0
		s.equipAppendUI.clearPendingDialog()
		s.refreshEquipAppendInPlace()
	default:
		s.refreshEquipAppendInPlace()
	}
}

func (s *GameSession) handleEquipAppendFireSlotClick() {
	selected := s.findSelectedEquipAppendItem()
	if selected == nil {
		s.refreshEquipAppendInPlace()
		return
	}
	var fireTier int8
	var ok bool
	if selected.AppendLevel >= config.MaxEquipmentAppendLevel {
		if len(s.availableAppendStatsInCurrentMode(selected)) <= 1 {
			s.refreshEquipAppendInPlace()
			return
		}
		if s.equipAppendUI.wingMode {
			fireTier, _, _, _, _, ok = config.WingAppendSwitchCost(selected.AppendLevel)
		} else {
			fireTier, _, _, ok = config.EquipAppendSwitchCost(selected.AppendLevel)
		}
	} else if s.equipAppendUI.wingMode {
		fireTier, _, _, _, _, ok = config.WingAppendCost(selected.AppendLevel)
	} else {
		fireTier, _, _, ok = config.EquipAppendCost(selected.AppendLevel)
	}
	if !ok {
		s.refreshEquipAppendInPlace()
		return
	}
	if fireTpl, okTpl := config.GetFireEssenceTemplateByTier(fireTier); okTpl && fireTpl != nil {
		s.sendFireEssenceTemplateDetail(fireTpl)
		return
	}
	s.refreshEquipAppendInPlace()
}

func (s *GameSession) clearOtherNPCPendingDialogs() {
	s.forgeUI.pendingDialog = forgeDialogNone
	s.wingExpertUI.pendingDialog = wingExpertDialogNone
	s.equipCraftUI.pendingDialog = equipCraftDialogNone
	s.synthUI.pendingDialog = synthDialogNone
	s.warehouseUI.reset()
	s.yunyouUI.reset()
}

func (s *GameSession) ensureEquipAppendSelectFormOpen() {
	if !s.equipAppendUI.selectOpen {
		s.sendUIFormOpen(ui.EquipAppendSelectFormID, "195.ui", ui.BuildEquipAppendSelectUI())
		_ = s.SendPacket(ui.EquipAppendSelectFlagsPacket())
		s.equipAppendUI.selectOpen = true
	}
}

func (s *GameSession) closeEquipAppendSelectForm() {
	if s.equipAppendUI.selectOpen {
		s.sendUIFormClose(ui.EquipAppendSelectFormID)
	}
	s.equipAppendUI.clearPendingDialog()
	if s.equipAppendUI.pageOpen {
		s.refreshEquipAppendInPlace()
	} else {
		s.renderEquipAppendForm()
	}
}

func buildEquipAppendSelectTableSpec(labels []string) string {
	cells := make([]string, 0, len(labels)*2)
	for i, label := range labels {
		actionID := i + 1
		frame := ui.EquipAppendSelectNumberIconFrame(i)
		cells = append(cells, fmt.Sprintf("%%%d@%d@%d@%d", ui.EquipAppendSelectNumIconID, frame, ui.EquipAppendSelectActionCode, actionID))
		cells = append(cells, fmt.Sprintf("9%s@%d@%d", label, ui.EquipAppendSelectActionCode, actionID))
	}
	return strings.Join(cells, "_@")
}

func (s *GameSession) sendEquipAppendSelectContent(prompt string, labels []string) {
	title := "天工铸造师_@确定_@返回"
	if s.equipAppendUI.wingMode {
		title = "羽翼专家_@确定_@返回"
	}
	s.sendUIText(ui.EquipAppendSelectFormBase, title)
	s.sendUIText(ui.EquipAppendSelectPrompt, "*0"+prompt)
	s.sendUIText(ui.EquipAppendSelectTable, buildEquipAppendSelectTableSpec(labels))
}

func (s *GameSession) abortEquipAppendAttrDialog(msg string, clearTarget bool) {
	if clearTarget {
		s.equipAppendUI.targetID = 0
	}
	if s.equipAppendUI.selectOpen {
		s.closeEquipAppendSelectForm()
	} else {
		s.equipAppendUI.clearPendingDialog()
		s.refreshEquipAppendInPlace()
	}
	s.sendEquipAppendNotice(msg)
}

func (s *GameSession) openEquipAppendAttrDialog() {
	if s.player == nil {
		return
	}
	selected := s.findSelectedEquipAppendItem()
	if selected == nil {
		s.abortEquipAppendAttrDialog(s.emptyEquipAppendTargetNotice(), true)
		return
	}

	avail := s.availableAppendStatsInCurrentMode(selected)
	if len(avail) == 0 {
		if s.equipAppendUI.wingMode {
			s.abortEquipAppendAttrDialog("该羽翼没有可追加的属性", false)
		} else {
			s.abortEquipAppendAttrDialog("该装备没有可追加的基础属性", false)
		}
		return
	}

	if selected.AppendLevel >= config.MaxEquipmentAppendLevel {
		if len(avail) <= 1 {
			s.abortEquipAppendAttrDialog(fmt.Sprintf("【%s】已达到追加上限 %d 级", selected.Name, config.MaxEquipmentAppendLevel), false)
			return
		}
		var switchOptions []config.EquipAppendStatDef
		for _, def := range avail {
			if def.Key != selected.AppendStatKey {
				switchOptions = append(switchOptions, def)
			}
		}
		if len(switchOptions) == 0 {
			s.abortEquipAppendAttrDialog(fmt.Sprintf("【%s】已达到追加上限 %d 级", selected.Name, config.MaxEquipmentAppendLevel), false)
			return
		}
		var okCost bool
		if s.equipAppendUI.wingMode {
			_, _, _, _, _, okCost = config.WingAppendSwitchCost(selected.AppendLevel)
		} else {
			_, _, _, okCost = config.EquipAppendSwitchCost(selected.AppendLevel)
		}
		if !okCost {
			s.abortEquipAppendAttrDialog(fmt.Sprintf("【%s】已达到追加上限 %d 级", selected.Name, config.MaxEquipmentAppendLevel), false)
			return
		}
		curName := selected.AppendStatKey
		if def, okDef := s.lookupAppendStatDefInCurrentMode(selected.AppendStatKey); okDef {
			curName = def.Name
		}

		s.clearOtherNPCPendingDialogs()
		s.clearSilverFallbackConfirm()
		s.ensureEquipAppendSelectFormOpen()
		s.equipAppendUI.pendingDialog = equipAppendDialogChooseAttr
		s.equipAppendUI.pendingTargetID = selected.InstanceID
		s.equipAppendUI.pendingOptions = switchOptions
		s.equipAppendUI.pendingStatKey = ""

		prompt := fmt.Sprintf("【%s】当前已%s追加 %d 级（已满级）。请选择：", selected.Name, curName, selected.AppendLevel)
		labels := make([]string, 0, len(switchOptions)+1)
		for _, def := range switchOptions {
			labels = append(labels, fmt.Sprintf("切换追加 %s（%d级）", def.Name, selected.AppendLevel))
		}
		labels = append(labels, "退出")
		s.sendEquipAppendSelectContent(prompt, labels)
		return
	}

	var okCost bool
	if s.equipAppendUI.wingMode {
		_, _, _, _, _, okCost = config.WingAppendCost(selected.AppendLevel)
	} else {
		_, _, _, okCost = config.EquipAppendCost(selected.AppendLevel)
	}
	if !okCost {
		s.abortEquipAppendAttrDialog(fmt.Sprintf("【%s】已达到追加上限 %d 级", selected.Name, config.MaxEquipmentAppendLevel), false)
		return
	}

	s.clearOtherNPCPendingDialogs()
	s.clearSilverFallbackConfirm()
	s.ensureEquipAppendSelectFormOpen()

	if selected.AppendLevel > 0 && selected.AppendStatKey != "" {
		curDef, okDef := s.lookupAppendStatDefInCurrentMode(selected.AppendStatKey)
		if !okDef {
			curDef = config.EquipAppendStatDef{Key: selected.AppendStatKey, Name: selected.AppendStatKey}
		}
		var switchOptions []config.EquipAppendStatDef
		for _, def := range avail {
			if def.Key != selected.AppendStatKey {
				switchOptions = append(switchOptions, def)
			}
		}
		options := make([]config.EquipAppendStatDef, 0, 1+len(switchOptions))
		options = append(options, curDef)
		options = append(options, switchOptions...)

		nextLevel := selected.AppendLevel + 1
		prompt := fmt.Sprintf("【%s】当前已%s追加 %d 级。请选择：", selected.Name, curDef.Name, selected.AppendLevel)

		s.equipAppendUI.pendingDialog = equipAppendDialogChooseAttr
		s.equipAppendUI.pendingTargetID = selected.InstanceID
		s.equipAppendUI.pendingOptions = options
		s.equipAppendUI.pendingStatKey = ""

		labels := make([]string, 0, len(options)+1)
		labels = append(labels, fmt.Sprintf("继续追加 %s（%d级）", curDef.Name, nextLevel))
		for _, def := range switchOptions {
			labels = append(labels, fmt.Sprintf("切换追加 %s（%d级）", def.Name, selected.AppendLevel))
		}
		labels = append(labels, "退出")
		s.sendEquipAppendSelectContent(prompt, labels)
		return
	}

	prompt := fmt.Sprintf("【%s】请选择追加属性：", selected.Name)

	s.equipAppendUI.pendingDialog = equipAppendDialogChooseAttr
	s.equipAppendUI.pendingTargetID = selected.InstanceID
	s.equipAppendUI.pendingOptions = avail
	s.equipAppendUI.pendingStatKey = ""

	labels := make([]string, 0, len(avail)+1)
	for _, def := range avail {
		labels = append(labels, fmt.Sprintf("追加 %s（1级）", def.Name))
	}
	labels = append(labels, "退出")
	s.sendEquipAppendSelectContent(prompt, labels)
}

func resolveEquipAppendSelectRow(pkt *protocol.Packet, extra int32) int {
	if pkt != nil && len(pkt.Elements) >= 4 {
		if actionID, ok := pkt.GetInteger(3); ok && actionID > 0 {
			return int(actionID) - 1
		}
	}
	if pkt != nil && len(pkt.Elements) >= 9 {
		if cellIdx, ok := pkt.GetInteger(8); ok && cellIdx >= 0 {
			return int(cellIdx) / 2
		}
	}
	if (pkt == nil || len(pkt.Elements) < 4) && extra > 0 {
		return int(extra) - 1
	}
	return -1
}

func (s *GameSession) handleEquipAppendSelectUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}
	if subCmd == 5 {
		s.equipAppendUI.clearPendingDialog()
		if s.equipAppendUI.pageOpen {
			s.refreshEquipAppendInPlace()
		}
		return
	}
	if resourceID == ui.EquipAppendSelectSoftRight || resourceID == ui.SkillSoftRight {
		s.closeEquipAppendSelectForm()
		return
	}
	if resourceID != ui.EquipAppendSelectTable && resourceID != ui.EquipAppendSelectSoftLeft {
		return
	}

	rowIdx := resolveEquipAppendSelectRow(pkt, extra)
	if rowIdx < 0 {
		return
	}

	state := s.equipAppendUI.pendingDialog
	targetID := s.equipAppendUI.pendingTargetID
	options := s.equipAppendUI.pendingOptions
	statKey := s.equipAppendUI.pendingStatKey

	switch state {
	case equipAppendDialogConfirmSilver:
		if rowIdx == 0 {
			s.executeEquipAppend(targetID, statKey, true)
			return
		}
		s.equipAppendUI.targetID = targetID
		s.openEquipAppendAttrDialog()
	case equipAppendDialogChooseAttr:
		if rowIdx >= len(options) {
			s.closeEquipAppendSelectForm()
			return
		}
		s.executeEquipAppend(targetID, options[rowIdx].Key, false)
	default:
		s.closeEquipAppendSelectForm()
	}
}

func (s *GameSession) executeEquipAppend(targetID int64, statKey string, allowSilverFallback bool) {
	if s.player == nil {
		return
	}

	wingMode := s.equipAppendUI.wingMode
	var (
		res         EquipAppendResult
		usedReserve int64
		usedSilver  int64
		needConfirm bool
		err         error
	)
	if wingMode {
		res, usedReserve, usedSilver, needConfirm, err = s.player.AppendWingStat(targetID, statKey, allowSilverFallback)
	} else {
		res, usedReserve, usedSilver, needConfirm, err = s.player.AppendEquipmentStat(targetID, statKey, allowSilverFallback)
	}

	if needConfirm {
		var curLevel int8
		var isSwitch bool
		if it, _, ok := s.player.FindBagItem(targetID); ok && it != nil {
			curLevel = it.AppendLevel
			isSwitch = curLevel > 0 && it.AppendStatKey != "" && it.AppendStatKey != statKey
		}
		var coinCost int64
		if wingMode {
			if isSwitch {
				_, _, coinCost, _, _, _ = config.WingAppendSwitchCost(curLevel)
			} else {
				_, _, coinCost, _, _, _ = config.WingAppendCost(curLevel)
			}
		} else if isSwitch {
			_, _, coinCost, _ = config.EquipAppendSwitchCost(curLevel)
		} else {
			_, _, coinCost, _ = config.EquipAppendCost(curLevel)
		}
		curReserve := s.player.GetReserveCoins()
		if curReserve < 0 {
			curReserve = 0
		}
		needSilver := coinCost - curReserve
		if needSilver < 0 {
			needSilver = 0
		}

		s.clearOtherNPCPendingDialogs()
		s.ensureEquipAppendSelectFormOpen()
		s.equipAppendUI.pendingDialog = equipAppendDialogConfirmSilver
		s.equipAppendUI.pendingTargetID = targetID
		s.equipAppendUI.pendingStatKey = statKey
		s.equipAppendUI.pendingOptions = nil

		actionLabel := "追加"
		if isSwitch {
			actionLabel = "切换追加"
		}
		var prompt string
		if curReserve > 0 {
			prompt = fmt.Sprintf("储备金不足（需 %d，当前仅有 %d），是否使用 %d 储备金与 %d 银两补足并继续%s？", coinCost, curReserve, curReserve, needSilver, actionLabel)
		} else {
			prompt = fmt.Sprintf("储备金不足（需 %d，当前储备金为 0），是否直接使用 %d 银两补足并继续%s？", coinCost, needSilver, actionLabel)
		}
		s.sendEquipAppendSelectContent(prompt, []string{"确认使用银两补足并追加", "取消"})
		return
	}
	if err != nil {
		if it, _, ok := s.player.FindBagItem(targetID); ok && it != nil && s.canItemAppendInCurrentMode(it) {
			s.equipAppendUI.targetID = targetID
			s.openEquipAppendAttrDialog()
			s.sendEquipAppendNotice(err.Error())
			return
		}
		s.closeEquipAppendSelectForm()
		s.sendEquipAppendNotice(err.Error())
		return
	}

	for _, rmID := range res.RemovedMatIDs {
		s.sendInventoryRemovePacket(rmID)
	}
	for _, entry := range res.UpdatedMats {
		if entry.Item != nil {
			s.sendItemSyncPacket(entry.Item, 0, entry.GridSlot)
		}
	}
	if res.Item != nil {
		gridSlot := res.ContainerSlot - 1
		if gridSlot < 0 {
			gridSlot = 0
		}
		s.sendItemSyncPacket(res.Item, 0, gridSlot)
	}

	s.SyncWealth()
	s.SyncVitals()
	s.syncSceneRealmBadge()
	_ = s.SavePlayer()

	var noticeMsg string
	if wingMode {
		if res.IsSwitch {
			noticeMsg = fmt.Sprintf("切换追加成功！【%s】已将【%s】替换为【%s】追加 %d 级（+%d），消耗 %sx%d，灵气 %d，修为 %d，%s",
				res.Item.Name, res.OldStatName, res.StatName, res.NewLevel, res.TotalBonus, res.FireName, res.FireConsumed, res.AuraConsumed, res.CultivationConsumed, formatCoinSpendDesc(usedReserve, usedSilver))
		} else {
			noticeMsg = fmt.Sprintf("追加成功！【%s】%s追加升至 %d 级（+%d），消耗 %sx%d，灵气 %d，修为 %d，%s",
				res.Item.Name, res.StatName, res.NewLevel, res.TotalBonus, res.FireName, res.FireConsumed, res.AuraConsumed, res.CultivationConsumed, formatCoinSpendDesc(usedReserve, usedSilver))
		}
	} else if res.IsSwitch {
		noticeMsg = fmt.Sprintf("切换追加成功！【%s】已将【%s】替换为【%s】追加 %d 级（+%d），消耗 %sx%d，%s",
			res.Item.Name, res.OldStatName, res.StatName, res.NewLevel, res.TotalBonus, res.FireName, res.FireConsumed, formatCoinSpendDesc(usedReserve, usedSilver))
	} else {
		noticeMsg = fmt.Sprintf("追加成功！【%s】%s追加升至 %d 级（+%d），消耗 %sx%d，%s",
			res.Item.Name, res.StatName, res.NewLevel, res.TotalBonus, res.FireName, res.FireConsumed, formatCoinSpendDesc(usedReserve, usedSilver))
	}
	if res.Item != nil && (res.Item.AppendLevel < config.MaxEquipmentAppendLevel || len(s.availableAppendStatsInCurrentMode(res.Item)) > 1) {
		s.equipAppendUI.targetID = res.Item.InstanceID
		s.openEquipAppendAttrDialog()
		s.sendEquipAppendNotice(noticeMsg)
		return
	}
	s.closeEquipAppendSelectForm()
	s.sendEquipAppendNotice(noticeMsg)
}
