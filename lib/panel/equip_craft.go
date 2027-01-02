package panel

import (
	"fmt"
	"sort"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/economy"
	"tw_wind/lib/npc"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	equipCraftDialogNone int8 = 0
	equipCraftDialogMain int8 = 1
	equipCraftDialogHelp int8 = 2

	equipCraftSubViewList  int8 = 0
	equipCraftSubViewForge int8 = 1

	equipCraftBagTabMaterial int8 = 0
	equipCraftBagTabMain     int8 = 1

	equipCraftEmptySlotIconID int32 = 5610000
)

// OpenEquipCraftMenu 打开装备锻造大师 Form 6 主目录菜单
func (e *Env[S]) OpenEquipCraftMenu(s S, npcID int32) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	s.ClearAllPendingNPCDialogs()

	s.PanelState().EquipCraftUI.pendingDialog = equipCraftDialogMain
	s.PanelState().EquipCraftUI.npcID = npcID

	s.SendTaskDialog(0, 0, 1, "炉火燃千载，青铜铸神兵！少侠想锻造哪一类装备？")
	s.SendTaskDialog(0, 1, 2, "兵甲锻造（武器/护腕/手套/头盔）")
	s.SendTaskDialog(0, 2, 2, "防具裁制（盔甲/肩甲/腰带/裤子/鞋子）")
	s.SendTaskDialog(0, 3, 2, "饰品工艺（披风/饰品/项链/戒指）")
	s.SendTaskDialog(0, 4, 2, "青铜锻造说明")
	s.SendTaskDialog(0, 5, 2, "再见。")
	s.SendTaskDialog(0, 0, 100, "")
}

func (e *Env[S]) openEquipCraftHelpMenu(s S) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	s.PanelState().EquipCraftUI.pendingDialog = equipCraftDialogHelp

	helpText := "选择装备配方进入锻造界面后，从材料背包放入青铜即可开始锻造。青铜可在材料合成处融合升阶或分解为低阶青铜；使用更高阶青铜更容易锻造出高成色神装。锻造出的装备会铭刻锻造者姓名，并带有随机附加属性，穿戴后生效、卸下后消失。"
	s.SendTaskDialog(0, 0, 1, helpText)
	s.SendTaskDialog(0, 1, 2, "返回上一页")
	s.SendTaskDialog(0, 2, 2, "再见。")
	s.SendTaskDialog(0, 0, 100, "")
}

func (e *Env[S]) handleEquipCraftDialog(s S, idxTask int8) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	state := s.PanelState().EquipCraftUI.pendingDialog
	switch state {
	case equipCraftDialogMain:
		switch idxTask {
		case 1:
			s.PanelState().EquipCraftUI.pendingDialog = equipCraftDialogNone
			e.OpenEquipCraftPanel(s, 0, 0, 0)
		case 2:
			s.PanelState().EquipCraftUI.pendingDialog = equipCraftDialogNone
			e.OpenEquipCraftPanel(s, 1, 0, 0)
		case 3:
			s.PanelState().EquipCraftUI.pendingDialog = equipCraftDialogNone
			e.OpenEquipCraftPanel(s, 2, 0, 0)
		case 4:
			e.openEquipCraftHelpMenu(s)
		default:
			s.PanelState().EquipCraftUI.pendingDialog = equipCraftDialogNone
		}
	case equipCraftDialogHelp:
		if idxTask == 1 {
			e.OpenEquipCraftMenu(s, s.PanelState().EquipCraftUI.npcID)
			return
		}
		s.PanelState().EquipCraftUI.pendingDialog = equipCraftDialogNone
	default:
		s.PanelState().EquipCraftUI.pendingDialog = equipCraftDialogNone
	}
}

func normalizeEquipCraftIndices(groupIdx, tabIdx int) (int, int, config.CraftCategoryGroup) {
	if len(config.CraftCategoryGroups) == 0 {
		return 0, 0, config.CraftCategoryGroup{}
	}
	if groupIdx < 0 || groupIdx >= len(config.CraftCategoryGroups) {
		groupIdx = 0
	}
	group := config.CraftCategoryGroups[groupIdx]
	if tabIdx < 0 || tabIdx >= len(group.Tabs) {
		tabIdx = 0
	}
	return groupIdx, tabIdx, group
}

func (e *Env[S]) currentEquipCraftRecipes(s S) ([]*config.EquipmentTemplate, config.CraftCategoryGroup) {
	groupIdx, tabIdx, group := normalizeEquipCraftIndices(s.PanelState().EquipCraftUI.groupIdx, s.PanelState().EquipCraftUI.tabIdx)
	s.PanelState().EquipCraftUI.groupIdx = groupIdx
	s.PanelState().EquipCraftUI.tabIdx = tabIdx
	if len(group.Tabs) == 0 {
		return nil, group
	}
	slot := group.Tabs[tabIdx].Slot
	sect := int8(0)
	if s.Player() != nil {
		sect = s.Player().EffectiveSectCode()
	}
	return config.GetCraftRecipesForSlot(slot, sect), group
}

// OpenEquipCraftPanel 打开装备锻造配方列表界面（Form 192）
func (e *Env[S]) OpenEquipCraftPanel(s S, groupIdx, tabIdx, page int) {
	if s.IsNil() || s.Player() == nil {
		return
	}

	keepNPC := s.PanelState().EquipCraftUI.npcID
	s.CloseMutuallyExclusivePanels()
	s.PanelState().EquipCraftUI.reset()
	s.PanelState().EquipCraftUI.pageOpen = true
	s.PanelState().EquipCraftUI.subView = equipCraftSubViewList
	if keepNPC > 0 {
		s.PanelState().EquipCraftUI.npcID = keepNPC
	} else {
		s.PanelState().EquipCraftUI.npcID = npc.EquipCraftNPCID
	}

	gIdx, tIdx, _ := normalizeEquipCraftIndices(groupIdx, tabIdx)
	s.PanelState().EquipCraftUI.groupIdx = gIdx
	s.PanelState().EquipCraftUI.tabIdx = tIdx
	s.PanelState().EquipCraftUI.page = page

	e.renderEquipCraftListForm(s)
}

func (e *Env[S]) renderEquipCraftListForm(s S) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	s.PanelState().EquipCraftUI.subView = equipCraftSubViewList
	s.PanelState().EquipCraftUI.targetTemplateID = 0
	s.PanelState().EquipCraftUI.matItemID = 0

	recipes, group := e.currentEquipCraftRecipes(s)
	totalPages := 1
	if len(recipes) > 0 {
		totalPages = (len(recipes) + ui.EquipCraftPageSize - 1) / ui.EquipCraftPageSize
	}
	if s.PanelState().EquipCraftUI.page < 0 {
		s.PanelState().EquipCraftUI.page = 0
	}
	if s.PanelState().EquipCraftUI.page >= totalPages {
		s.PanelState().EquipCraftUI.page = totalPages - 1
	}

	start := s.PanelState().EquipCraftUI.page * ui.EquipCraftPageSize
	end := start + ui.EquipCraftPageSize
	if end > len(recipes) {
		end = len(recipes)
	}
	var pageRows []*config.EquipmentTemplate
	if start >= 0 && start < end {
		pageRows = recipes[start:end]
	}

	if len(pageRows) > 0 {
		matched := false
		for _, r := range pageRows {
			if r.TemplateID == s.PanelState().EquipCraftUI.selectedTemplateID {
				matched = true
				break
			}
		}
		if !matched {
			s.PanelState().EquipCraftUI.selectedTemplateID = pageRows[0].TemplateID
		}
	} else {
		s.PanelState().EquipCraftUI.selectedTemplateID = 0
	}

	uiBytes := ui.BuildEquipCraftUI(group, s.PanelState().EquipCraftUI.tabIdx, len(pageRows))
	s.SendUIFormOpen(ui.EquipCraftFormID, "192.ui", uiBytes, ui.EquipCraftRowPopupMenuSpec)
	_ = s.SendPacket(ui.EquipCraftListFlagsPacket(len(pageRows) > 0))
	e.refreshEquipCraftListText(s, pageRows, totalPages)
}

func (e *Env[S]) refreshEquipCraftListText(s S, pageRows []*config.EquipmentTemplate, totalPages int) {
	if s.Player() == nil {
		return
	}
	s.SendUIText(ui.EquipCraftFormBase, fmt.Sprintf("配方列表_@操作_@返回_@%d/%d", s.PanelState().EquipCraftUI.page+1, totalPages))

	if len(pageRows) > 0 {
		cells := make([]string, 0, len(pageRows))
		for _, tpl := range pageRows {
			label := fmt.Sprintf("%s(%d级)", tpl.Name, tpl.RequiredLevel)
			cells = append(cells, fmt.Sprintf("3%s@0@%d", label, tpl.TemplateID))
		}
		s.SendUIText(ui.EquipCraftListTable, strings.Join(cells, "_@"))
	}
}

func equipCraftMaterialBagRowCount(p *player.Player) int {
	capSlots := int(player.DefaultMaterialCapacity)
	if p != nil {
		matBag := p.EnsureMaterialBag()
		if matBag != nil && matBag.Capacity > 0 {
			capSlots = int(matBag.Capacity)
		}
	}
	rows := (capSlots + int(player.BagSlotsPerRow) - 1) / int(player.BagSlotsPerRow)
	if rows < 3 {
		rows = 3
	}
	maxRows := int(player.DefaultMaterialRows) + int(player.MaxMaterialExpandCount)
	if rows > maxRows {
		rows = maxRows
	}
	return rows
}

func (e *Env[S]) buildEquipCraftMaterialBagCells(s S) []*player.Item {
	totalSlots := equipCraftMaterialBagRowCount(s.Player()) * int(player.BagSlotsPerRow)
	grid := make([]*player.Item, totalSlots)
	if s.Player() == nil {
		return grid
	}
	matBag := s.Player().EnsureMaterialBag()
	if matBag == nil {
		return grid
	}

	type overflowEntry struct {
		slot int16
		item *player.Item
	}
	var overflow []overflowEntry

	matBag.RLock()
	for slotIdx, it := range matBag.Slots {
		if it == nil || it.Count <= 0 {
			continue
		}
		if slotIdx >= 1 && int(slotIdx) <= totalSlots {
			grid[slotIdx-1] = it
		} else {
			overflow = append(overflow, overflowEntry{slot: slotIdx, item: it})
		}
	}
	matBag.RUnlock()

	if len(overflow) > 0 {
		sort.Slice(overflow, func(i, j int) bool { return overflow[i].slot < overflow[j].slot })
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

// openEquipCraftForgeView 打开目标装备的材料放入锻造子界面
func (e *Env[S]) openEquipCraftForgeView(s S, templateID int32) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	tpl, ok := config.GetEquipmentTemplate(templateID)
	if !ok || tpl == nil || !config.IsCraftableEquipmentTemplate(tpl) {
		s.SendNotice("未找到可锻造的装备配方")
		return
	}

	s.PanelState().EquipCraftUI.pageOpen = true
	s.PanelState().EquipCraftUI.subView = equipCraftSubViewForge
	s.PanelState().EquipCraftUI.bagTab = equipCraftBagTabMaterial
	s.PanelState().EquipCraftUI.targetTemplateID = tpl.TemplateID
	s.PanelState().EquipCraftUI.matItemID = 0

	e.renderEquipCraftForgeForm(s)
}

func (e *Env[S]) currentEquipCraftForgeGridRows(s S) int {
	if s.PanelState().EquipCraftUI.bagTab == equipCraftBagTabMain {
		return forgeBagRowCount(s.Player())
	}
	return equipCraftMaterialBagRowCount(s.Player())
}

func (e *Env[S]) renderEquipCraftForgeForm(s S) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	uiBytes := ui.BuildEquipCraftForgeUI(e.currentEquipCraftForgeGridRows(s))
	s.SendUIFormOpen(ui.EquipCraftFormID, "192.ui", uiBytes, ui.EquipCraftMatSlotPopupMenuSpec, ui.EquipCraftMatBagPopupMenuSpec, ui.EquipCraftMainBagPopupMenuSpec)
	_ = s.SendPacket(ui.EquipCraftForgeFlagsPacket())
	e.refreshEquipCraftForgeInPlace(s)
}

func (e *Env[S]) findSelectedCraftBronzeItem(s S) (*player.Item, int8) {
	if s.IsNil() || s.Player() == nil || s.PanelState().EquipCraftUI.matItemID <= 0 {
		return nil, 0
	}
	it, _, ok := s.Player().FindMaterialBagItem(s.PanelState().EquipCraftUI.matItemID)
	if !ok || it == nil || it.Count <= 0 {
		return nil, 0
	}
	tier, okBronze := config.BronzeTierOfTemplateID(it.TemplateID)
	if !okBronze {
		return nil, 0
	}
	return it, tier
}

func (e *Env[S]) refreshEquipCraftForgeInPlace(s S) {
	if s.Player() == nil {
		return
	}

	tpl, ok := config.GetEquipmentTemplate(s.PanelState().EquipCraftUI.targetTemplateID)
	if !ok || tpl == nil {
		e.renderEquipCraftListForm(s)
		return
	}

	matItem, bronzeTier := e.findSelectedCraftBronzeItem(s)
	if matItem == nil {
		s.PanelState().EquipCraftUI.matItemID = 0
	}

	s.SendUIText(ui.EquipCraftFormBase, "装备锻造_@操作_@返回")

	needCount := config.BronzeCostForLevel(tpl.RequiredLevel)
	s.SendUIText(ui.EquipCraftTargetLabel, fmt.Sprintf("3%s(%d级)  需青铜x%d", tpl.Name, tpl.RequiredLevel, needCount))

	slotSpec := fmt.Sprintf("$%d@0@0", equipCraftEmptySlotIconID)
	statusText := "0名称：请从材料放入青铜"
	if matItem != nil {
		badge := int32(0)
		if matItem.Count > 1 {
			badge = matItem.Count
		}
		slotSpec = fmt.Sprintf("#%d@%d@0@%d", uint32(matItem.TemplateID), badge, matItem.InstanceID)
		totalOwned := s.Player().CountBronzeByTier(bronzeTier)
		if totalOwned >= needCount {
			statusText = fmt.Sprintf("0名称：%s（拥有:%d）", matItem.Name, totalOwned)
		} else {
			statusText = fmt.Sprintf("2名称：%s（拥有:%d，不足%d个）", matItem.Name, totalOwned, needCount)
		}
	}
	s.SendUIText(ui.EquipCraftMatSlotTable, slotSpec)
	s.SendUIText(ui.EquipCraftMatStatusLabel, statusText)

	if s.PanelState().EquipCraftUI.bagTab == equipCraftBagTabMain {
		s.SendUIText(ui.EquipCraftTabMainBag, "3背包")
		s.SendUIText(ui.EquipCraftTabMatBag, "0材料")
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
			cells[i] = fmt.Sprintf("#%d@%d@2@%d", uint32(cProto), badge, it.InstanceID)
		}
		s.SendUIText(ui.EquipCraftMatBagTable, strings.Join(cells, "_@"))
		return
	}

	s.SendUIText(ui.EquipCraftTabMainBag, "0背包")
	s.SendUIText(ui.EquipCraftTabMatBag, "3材料")
	grid := e.buildEquipCraftMaterialBagCells(s)
	cells := make([]string, len(grid))
	for i, it := range grid {
		if it == nil {
			cells[i] = "&"
			continue
		}
		badge := int32(0)
		if it.Count > 1 {
			badge = it.Count
		}
		cells[i] = fmt.Sprintf("#%d@%d@1@%d", uint32(it.TemplateID), badge, it.InstanceID)
	}
	s.SendUIText(ui.EquipCraftMatBagTable, strings.Join(cells, "_@"))
}

func (e *Env[S]) closeEquipCraftPage(s S) {
	s.PanelState().EquipCraftUI.close()
	s.SendUIFormClose(ui.EquipCraftFormID)
}

func (e *Env[S]) resolveEquipCraftClickedRow(s S, pkt *protocol.Packet, extra int32, pageRows []*config.EquipmentTemplate) (rowIdx int, actionCode int64) {
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}
	if len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok && cellVal >= 0 {
			idx := int(cellVal) / ui.EquipCraftTableCols
			if idx >= 0 && idx < len(pageRows) {
				return idx, actionCode
			}
		}
	}
	if len(pkt.Elements) >= 4 {
		if tokVal, ok := pkt.GetInteger(3); ok && tokVal > 0 {
			for i, r := range pageRows {
				if r.TemplateID == int32(tokVal) {
					return i, actionCode
				}
			}
		}
	}
	if extra >= 0 && int(extra) < len(pageRows) {
		return int(extra), actionCode
	}
	return -1, actionCode
}

func (e *Env[S]) handleEquipCraftUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.Player() == nil {
		return
	}
	if subCmd == 5 {
		s.PanelState().EquipCraftUI.close()
		return
	}
	if !s.PanelState().EquipCraftUI.pageOpen {
		s.PanelState().EquipCraftUI.pageOpen = true
	}

	if s.PanelState().EquipCraftUI.subView == equipCraftSubViewForge {
		e.handleEquipCraftForgeViewForm(s, pkt, resourceID, extra)
		return
	}

	if resourceID == ui.EquipCraftSoftRight || resourceID == ui.SkillSoftRight {
		e.closeEquipCraftPage(s)
		return
	}

	recipes, group := e.currentEquipCraftRecipes(s)
	totalPages := 1
	if len(recipes) > 0 {
		totalPages = (len(recipes) + ui.EquipCraftPageSize - 1) / ui.EquipCraftPageSize
	}

	if resourceID >= ui.EquipCraftTabBase && resourceID < ui.EquipCraftTabBase+int32(len(group.Tabs)) {
		s.PanelState().EquipCraftUI.tabIdx = int(resourceID - ui.EquipCraftTabBase)
		s.PanelState().EquipCraftUI.page = 0
		s.PanelState().EquipCraftUI.selectedTemplateID = 0
		e.renderEquipCraftListForm(s)
		return
	}

	switch resourceID {
	case ui.EquipCraftPagePrev:
		if totalPages > 1 {
			// 忽略旧客户端同帧连发两次翻页包时携带过期页码的重复请求
			if extra > 0 && int(extra) != s.PanelState().EquipCraftUI.page+1 {
				return
			}
			prev := s.PanelState().EquipCraftUI.page - 1
			if prev < 0 {
				prev = totalPages - 1
			}
			s.PanelState().EquipCraftUI.page = prev
			e.renderEquipCraftListForm(s)
		}
	case ui.EquipCraftPageNext:
		if totalPages > 1 {
			if extra > 0 && int(extra) != s.PanelState().EquipCraftUI.page+1 {
				return
			}
			s.PanelState().EquipCraftUI.page = (s.PanelState().EquipCraftUI.page + 1) % totalPages
			e.renderEquipCraftListForm(s)
		}
	case ui.EquipCraftListTable:
		start := s.PanelState().EquipCraftUI.page * ui.EquipCraftPageSize
		end := start + ui.EquipCraftPageSize
		if end > len(recipes) {
			end = len(recipes)
		}
		var pageRows []*config.EquipmentTemplate
		if start >= 0 && start < end {
			pageRows = recipes[start:end]
		}
		rowIdx, actionCode := e.resolveEquipCraftClickedRow(s, pkt, extra, pageRows)
		if rowIdx < 0 || rowIdx >= len(pageRows) {
			s.SendNotice("请先选择要锻造的装备配方")
			return
		}
		tpl := pageRows[rowIdx]
		s.PanelState().EquipCraftUI.selectedTemplateID = tpl.TemplateID
		if actionCode == 2 {
			e.sendEquipCraftPreviewDetail(s, tpl)
			return
		}
		e.openEquipCraftForgeView(s, tpl.TemplateID)
	case ui.EquipCraftSoftLeft:
		if s.PanelState().EquipCraftUI.selectedTemplateID <= 0 {
			s.SendNotice("请先选择要锻造的装备配方")
			return
		}
		e.openEquipCraftForgeView(s, s.PanelState().EquipCraftUI.selectedTemplateID)
	default:
		e.renderEquipCraftListForm(s)
	}
}

func (e *Env[S]) handleEquipCraftForgeViewForm(s S, pkt *protocol.Packet, resourceID, extra int32) {
	if resourceID == ui.EquipCraftSoftRight || resourceID == ui.SkillSoftRight || resourceID == ui.EquipCraftBtnBackList {
		e.renderEquipCraftListForm(s)
		return
	}

	switch resourceID {
	case ui.EquipCraftTabMatBag:
		if s.PanelState().EquipCraftUI.bagTab != equipCraftBagTabMaterial {
			s.PanelState().EquipCraftUI.bagTab = equipCraftBagTabMaterial
			e.renderEquipCraftForgeForm(s)
		} else {
			e.refreshEquipCraftForgeInPlace(s)
		}
	case ui.EquipCraftTabMainBag:
		if s.PanelState().EquipCraftUI.bagTab != equipCraftBagTabMain {
			s.PanelState().EquipCraftUI.bagTab = equipCraftBagTabMain
			e.renderEquipCraftForgeForm(s)
		} else {
			e.refreshEquipCraftForgeInPlace(s)
		}
	case ui.EquipCraftMatBagTable:
		e.handleEquipCraftMatBagClick(s, pkt, extra)
	case ui.EquipCraftMatSlotTable:
		e.handleEquipCraftMatSlotClick(s, pkt, extra)
	case ui.EquipCraftBtnDoCraft, ui.EquipCraftSoftLeft:
		e.performEquipCraftFromSlot(s)
	case ui.EquipCraftBtnClearMat:
		s.PanelState().EquipCraftUI.matItemID = 0
		e.refreshEquipCraftForgeInPlace(s)
	case ui.EquipCraftBtnInspectTarget:
		if tpl, ok := config.GetEquipmentTemplate(s.PanelState().EquipCraftUI.targetTemplateID); ok && tpl != nil {
			e.sendEquipCraftPreviewDetail(s, tpl)
		}
	default:
		e.refreshEquipCraftForgeInPlace(s)
	}
}

func (e *Env[S]) handleEquipCraftMatBagClick(s S, pkt *protocol.Packet, extra int32) {
	if s.PanelState().EquipCraftUI.bagTab == equipCraftBagTabMain {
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
			e.refreshEquipCraftForgeInPlace(s)
			return
		}
		e.sendForgeItemDetail(s, selected)
		return
	}

	grid := e.buildEquipCraftMaterialBagCells(s)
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
			if it, _, found := s.Player().FindMaterialBagItem(idVal); found {
				selected = it
			}
		}
	}
	if selected == nil && len(pkt.Elements) < 9 && extra >= 0 && int(extra) < len(grid) {
		selected = grid[int(extra)]
	}

	if selected == nil {
		s.SendNotice("该格子为空")
		e.refreshEquipCraftForgeInPlace(s)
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

	if !config.IsBronzeTemplateID(selected.TemplateID) {
		s.SendNotice("只能放入青铜材料进行锻造")
		e.refreshEquipCraftForgeInPlace(s)
		return
	}

	s.PanelState().EquipCraftUI.matItemID = selected.InstanceID
	e.refreshEquipCraftForgeInPlace(s)
}

func (e *Env[S]) handleEquipCraftMatSlotClick(s S, pkt *protocol.Packet, extra int32) {
	matItem, _ := e.findSelectedCraftBronzeItem(s)
	if matItem == nil {
		s.PanelState().EquipCraftUI.matItemID = 0
		s.SendNotice("请先从材料页签放入青铜")
		e.refreshEquipCraftForgeInPlace(s)
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}
	if extra != 0 && actionCode == 0 {
		e.refreshEquipCraftForgeInPlace(s)
		return
	}

	switch actionCode {
	case 1:
		e.sendForgeItemDetail(s, matItem)
	case 2:
		s.PanelState().EquipCraftUI.matItemID = 0
		e.refreshEquipCraftForgeInPlace(s)
	default:
		e.refreshEquipCraftForgeInPlace(s)
	}
}

func (e *Env[S]) sendEquipCraftPreviewDetail(s S, tpl *config.EquipmentTemplate) {
	if s.Player() == nil || tpl == nil {
		return
	}
	protoID := config.ClientPrototypeID(tpl.TemplateID, config.QualityGood)
	desc := config.FormatCraftRecipePreviewDescription(tpl, s.Player().EffectiveSectCode())

	s.SendItemDetail(protoID, desc)
}

func (e *Env[S]) performEquipCraftFromSlot(s S) {
	if s.Player() == nil {
		return
	}
	if s.PanelState().EquipCraftUI.targetTemplateID <= 0 {
		s.SendNotice("请先选择要锻造的装备配方")
		return
	}

	matItem, tier := e.findSelectedCraftBronzeItem(s)
	if matItem == nil || tier <= 0 {
		s.PanelState().EquipCraftUI.matItemID = 0
		s.SendNotice("请先从材料页签放入青铜")
		e.refreshEquipCraftForgeInPlace(s)
		return
	}

	crafted, bagGridSlot, removedMatIDs, updatedMats, err := s.Player().CraftEquipmentWithBronze(s.PanelState().EquipCraftUI.targetTemplateID, tier)
	if err != nil {
		s.SendNotice(err.Error())
		e.refreshEquipCraftForgeInPlace(s)
		return
	}

	for _, rmID := range removedMatIDs {
		s.SendInventoryRemove(rmID)
	}
	for _, entry := range updatedMats {
		if entry.Item != nil {
			s.SendItemSync(entry.Item, 0, entry.GridSlot)
		}
	}
	s.SendItemSync(crafted, 0, bagGridSlot)
	_ = s.SavePlayer()

	// 若原放入格已耗尽，自动切到同阶剩余青铜，否则清空放入框
	if _, _, ok := s.Player().FindMaterialBagItem(s.PanelState().EquipCraftUI.matItemID); !ok {
		if nextStack, found := s.Player().FindFirstBronzeStackByTier(tier); found && nextStack != nil {
			s.PanelState().EquipCraftUI.matItemID = nextStack.InstanceID
		} else {
			s.PanelState().EquipCraftUI.matItemID = 0
		}
	}

	bp := crafted.GetTotalBonusPoints()
	bonusDesc := strings.Join(config.EquipmentBonusPoints{
		Strength:  bp.Strength,
		Defense:   bp.Defense,
		Vitality:  bp.Vitality,
		Intellect: bp.Intellect,
		Agility:   bp.Agility,
	}.FormatDetailLines(), " ")
	if bonusDesc != "" {
		bonusDesc = "，附加" + bonusDesc
	}
	effectDesc := strings.Join(crafted.SpecialEffectNames(), " ")
	if effectDesc != "" {
		effectDesc = "，特效：" + effectDesc
	}

	bronzeName := "青铜"
	if bt, ok := config.GetBronzeTemplateByTier(tier); ok && bt != nil {
		bronzeName = bt.Name
	}
	cost := config.BronzeCostForLevel(crafted.RequiredLevel)
	remain := s.Player().CountBronzeByTier(tier)
	s.SendNotice(fmt.Sprintf("锻造成功！消耗 %s x%d，获得%s【%s】%s%s（剩余 %s %d 个）",
		bronzeName, cost, config.QualityTierName(crafted.Quality), crafted.Name, effectDesc, bonusDesc, bronzeName, remain))

	e.refreshEquipCraftForgeInPlace(s)
}

const (
	equipAppendDialogNone          int8  = 0
	equipAppendDialogChooseAttr    int8  = 1
	equipAppendDialogConfirmSilver int8  = 2
	equipAppendDefaultNPCID        int32 = npc.CraftMasterNPCID
	wingAppendDefaultNPCID         int32 = npc.WingExpertNPCID
)

// OpenEquipAppendPanel 打开天工铸造师装备追加界面（Form 193）
func (e *Env[S]) OpenEquipAppendPanel(s S, npcID int32) {
	if s.IsNil() || s.Player() == nil {
		return
	}

	s.CloseMutuallyExclusivePanels()
	s.PanelState().EquipAppendUI.reset()
	s.PanelState().EquipAppendUI.wingMode = false
	if npcID > 0 {
		s.PanelState().EquipAppendUI.npcID = npcID
	} else {
		s.PanelState().EquipAppendUI.npcID = equipAppendDefaultNPCID
	}

	e.renderEquipAppendForm(s)
}

// OpenWingAppendPanel 打开羽翼专家羽翼追加界面（Form 193）
func (e *Env[S]) OpenWingAppendPanel(s S, npcID int32) {
	if s.IsNil() || s.Player() == nil {
		return
	}

	s.CloseMutuallyExclusivePanels()
	s.PanelState().EquipAppendUI.reset()
	s.PanelState().EquipAppendUI.wingMode = true
	if npcID > 0 {
		s.PanelState().EquipAppendUI.npcID = npcID
	} else {
		s.PanelState().EquipAppendUI.npcID = wingAppendDefaultNPCID
	}

	e.renderEquipAppendForm(s)
}

func (e *Env[S]) renderEquipAppendForm(s S) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	s.PanelState().EquipAppendUI.pageOpen = true
	uiBytes := ui.BuildEquipAppendUI(0)
	s.SendUIFormOpen(ui.EquipAppendFormID, "193.ui", uiBytes, ui.EquipAppendBagPickPopupMenuSpec)
	_ = s.SendPacket(ui.EquipAppendPlainFlagsPacket())
	e.refreshEquipAppendInPlace(s)
}

func (e *Env[S]) canItemAppendInCurrentMode(s S, it *player.Item) bool {
	if it == nil {
		return false
	}
	if s.PanelState().EquipAppendUI.wingMode {
		return it.CanWingAppend()
	}
	return it.CanAppend()
}

func (e *Env[S]) availableAppendStatsInCurrentMode(s S, it *player.Item) []config.EquipAppendStatDef {
	if it == nil {
		return nil
	}
	if s.PanelState().EquipAppendUI.wingMode {
		return it.AvailableWingAppendStats()
	}
	return it.AvailableAppendStats()
}

func (e *Env[S]) lookupAppendStatDefInCurrentMode(s S, statKey string) (config.EquipAppendStatDef, bool) {
	if s.PanelState().EquipAppendUI.wingMode {
		return config.GetWingAppendStatDef(statKey)
	}
	return config.GetEquipAppendStatDef(statKey)
}

func (e *Env[S]) emptyEquipAppendTargetNotice(s S) string {
	if s.PanelState().EquipAppendUI.wingMode {
		return "请先选择要追加的羽翼"
	}
	return "请先选择要追加的装备"
}

func (e *Env[S]) findSelectedEquipAppendItem(s S) *player.Item {
	if s.IsNil() || s.Player() == nil || s.PanelState().EquipAppendUI.targetID <= 0 {
		return nil
	}
	it, _, ok := s.Player().FindBagItem(s.PanelState().EquipAppendUI.targetID)
	if !ok || it == nil || !e.canItemAppendInCurrentMode(s, it) {
		return nil
	}
	return it
}

func (e *Env[S]) closeEquipAppendPage(s S) {
	if s.PanelState().EquipAppendUI.selectOpen {
		s.SendUIFormClose(ui.EquipAppendSelectFormID)
	}
	s.PanelState().EquipAppendUI.close()
	s.ClearSilverFallbackConfirm()
	s.SendUIFormClose(ui.EquipAppendFormID)
}

func (e *Env[S]) sendFireEssenceTemplateDetail(s S, tpl *config.MaterialTemplate) {
	if s.Player() == nil || tpl == nil {
		return
	}
	desc := fmt.Sprintf("*9%s\n*0%s", tpl.Name, tpl.Description)
	s.SendItemDetail(tpl.TemplateID, desc)
}

func formatEquipAppendItemName(item *player.Item) string {
	if item == nil {
		return ""
	}
	qName := config.QualityTierName(item.Quality)
	if item.IsWing() {
		qName = config.WingQualityTierName(item.Quality)
	}
	if item.AppendLevel > 0 {
		return fmt.Sprintf("%s%d★[%s]", item.Name, item.AppendLevel, qName)
	}
	return fmt.Sprintf("%s[%s]", item.Name, qName)
}

func buildEquipAppendPreviewItem(selected *player.Item) *player.Item {
	if selected == nil {
		return nil
	}
	preview := *selected
	preview.InstanceID = 0
	if len(selected.Qualifications) > 0 {
		preview.Qualifications = append([]config.QualificationEntry(nil), selected.Qualifications...)
	}
	if len(selected.InlaidGems) > 0 {
		preview.InlaidGems = append([]player.InlaidGem(nil), selected.InlaidGems...)
	}
	if len(selected.SpecialSkills) > 0 {
		preview.SpecialSkills = append([]int32(nil), selected.SpecialSkills...)
	}
	if len(selected.SpecialEffects) > 0 {
		preview.SpecialEffects = append([]int32(nil), selected.SpecialEffects...)
	}
	if preview.AppendStatKey != "" && preview.AppendLevel < config.MaxEquipmentAppendLevel {
		preview.AppendLevel++
	}
	preview.CalculateScore()
	return &preview
}

func (e *Env[S]) refreshEquipAppendInPlace(s S) {
	if s.Player() == nil {
		return
	}

	selected := e.findSelectedEquipAppendItem(s)
	if selected == nil {
		s.PanelState().EquipAppendUI.targetID = 0
	}

	wingMode := s.PanelState().EquipAppendUI.wingMode
	if wingMode {
		s.SendUIText(ui.EquipAppendFormBase, "羽翼追加_@确定_@返回")
		s.SendUIText(ui.EquipAppendPromptLabel, "0请选择要追加的羽翼:")
		s.SendUIText(ui.EquipAppendPreviewTitleLabel, "0追加后羽翼预览:")
	} else {
		s.SendUIText(ui.EquipAppendFormBase, "装备追加_@确定_@返回")
		s.SendUIText(ui.EquipAppendPromptLabel, "0请选择要追加的装备:")
		s.SendUIText(ui.EquipAppendPreviewTitleLabel, "0追加后装备预览:")
	}
	s.SendUIText(ui.EquipAppendMatTitleLabel, "0追加所需材料:")
	s.SendUIText(ui.EquipAppendBtnDo, "0确认追加")

	emptyPrompt := "请点击选择要追加的装备"
	if wingMode {
		emptyPrompt = "请点击选择要追加的羽翼"
	}
	equipSpec := fmt.Sprintf("$%d@%d@0_@0%s@%d@0", ui.EquipAppendEmptySlotIconID, ui.EquipAppendBagActionCode, emptyPrompt, ui.EquipAppendBagActionCode)
	fireSpec := fmt.Sprintf("$%d@%d@0", ui.EquipAppendEmptySlotIconID, ui.EquipAppendDirectActionCode)
	costText := "0—"
	silverText := "0消耗银两: —"
	statusText := "0当前追加: —"
	extraCostText := ""
	previewSpec := fmt.Sprintf("$%d@%d@0_@0—@%d@0", ui.EquipAppendEmptySlotIconID, ui.EquipAppendDirectActionCode, ui.EquipAppendDirectActionCode)

	if selected != nil {
		selected.SyncMetaFromTemplate()
		qTier := selected.Quality
		if qTier < config.QualityCommon {
			qTier = config.QualityCommon
		}
		colorDigit := forgeTitleColorDigit(qTier)
		clientProto := config.ClientPrototypeID(selected.TemplateID, qTier)
		equipSpec = fmt.Sprintf("#%d@0@%d@%d_@%d%s@%d@%d", uint32(clientProto), ui.EquipAppendBagActionCode, selected.InstanceID, colorDigit, formatEquipAppendItemName(selected), ui.EquipAppendBagActionCode, selected.InstanceID)

		if selected.AppendLevel > 0 && selected.AppendStatKey != "" {
			statName := selected.AppendStatKey
			if def, ok := e.lookupAppendStatDefInCurrentMode(s, selected.AppendStatKey); ok {
				statName = def.Name
			}
			statusText = fmt.Sprintf("0当前追加: %s+%d/%d", statName, selected.AppendLevel, config.MaxEquipmentAppendLevel)
		} else {
			statusText = fmt.Sprintf("0当前追加: 未追加(0/%d)", config.MaxEquipmentAppendLevel)
		}

		avail := e.availableAppendStatsInCurrentMode(s, selected)
		if selected.AppendLevel >= config.MaxEquipmentAppendLevel {
			if len(avail) > 1 {
				statusText = fmt.Sprintf("3当前追加: %s+%d/%d(可切换)", func() string {
					if def, ok := e.lookupAppendStatDefInCurrentMode(s, selected.AppendStatKey); ok {
						return def.Name
					}
					return selected.AppendStatKey
				}(), selected.AppendLevel, config.MaxEquipmentAppendLevel)
				var swTier int8
				var swCount int32
				var swCoin int64
				var swAura, swCult int32
				var ok bool
				if wingMode {
					swTier, swCount, swCoin, swAura, swCult, ok = config.WingAppendSwitchCost(selected.AppendLevel)
				} else {
					swTier, swCount, swCoin, ok = config.EquipAppendSwitchCost(selected.AppendLevel)
				}
				if ok {
					silverText = fmt.Sprintf("0消耗银两: %d", swCoin)
					if wingMode {
						extraCostText = fmt.Sprintf("0消耗灵气: %d  修为: %d", swAura, swCult)
					}
					if fireTpl, okTpl := config.GetFireEssenceTemplateByTier(swTier); okTpl && fireTpl != nil {
						owned := s.Player().CountFireEssenceByTier(swTier)
						tplID := fireTpl.TemplateID
						fireSpec = fmt.Sprintf("#%d@0@%d@0", uint32(tplID), ui.EquipAppendDirectActionCode)
						prefix := "0"
						if owned < swCount {
							prefix = "2"
						}
						costText = fmt.Sprintf("%s%s×%d    [剩余%d]", prefix, fireTpl.Name, swCount, owned)
					}
				}
			} else {
				fireSpec = "&"
				costText = "3已满12级上限"
				silverText = "0消耗银两: —"
			}
		} else if wingMode {
			if fireTier, fireCount, coinCost, auraCost, cultCost, ok := config.WingAppendCost(selected.AppendLevel); ok {
				silverText = fmt.Sprintf("0消耗银两: %d", coinCost)
				extraCostText = fmt.Sprintf("0消耗灵气: %d  修为: %d", auraCost, cultCost)
				if fireTpl, okTpl := config.GetFireEssenceTemplateByTier(fireTier); okTpl && fireTpl != nil {
					owned := s.Player().CountFireEssenceByTier(fireTier)
					tplID := fireTpl.TemplateID
					fireSpec = fmt.Sprintf("#%d@0@%d@0", uint32(tplID), ui.EquipAppendDirectActionCode)
					prefix := "0"
					if owned < fireCount {
						prefix = "2"
					}
					costText = fmt.Sprintf("%s%s×%d    [剩余%d]", prefix, fireTpl.Name, fireCount, owned)
				}
			}
		} else if fireTier, fireCount, coinCost, ok := config.EquipAppendCost(selected.AppendLevel); ok {
			silverText = fmt.Sprintf("0消耗银两: %d", coinCost)
			if fireTpl, okTpl := config.GetFireEssenceTemplateByTier(fireTier); okTpl && fireTpl != nil {
				owned := s.Player().CountFireEssenceByTier(fireTier)
				tplID := fireTpl.TemplateID
				fireSpec = fmt.Sprintf("#%d@0@%d@0", uint32(tplID), ui.EquipAppendDirectActionCode)
				prefix := "0"
				if owned < fireCount {
					prefix = "2"
				}
				costText = fmt.Sprintf("%s%s×%d    [剩余%d]", prefix, fireTpl.Name, fireCount, owned)
			}
		}

		preview := buildEquipAppendPreviewItem(selected)
		if preview != nil {
			previewSpec = fmt.Sprintf("#%d@0@%d@%d_@%d%s@%d@%d", uint32(clientProto), ui.EquipAppendDirectActionCode, selected.InstanceID, colorDigit, formatEquipAppendItemName(preview), ui.EquipAppendDirectActionCode, selected.InstanceID)
		}
	}

	s.SendUIText(ui.EquipAppendEquipSlotTable, equipSpec)
	s.SendUIText(ui.EquipAppendFireSlotTable, fireSpec)
	s.SendUIText(ui.EquipAppendCostLabel, costText)
	s.SendUIText(ui.EquipAppendSilverLabel, silverText)
	s.SendUIText(ui.EquipAppendStatusLabel, statusText)
	s.SendUIText(ui.EquipAppendExtraCostLabel, extraCostText)
	s.SendUIText(ui.EquipAppendPreviewTable, previewSpec)
}

func (e *Env[S]) renderEquipAppendBagCells(s S) string {
	return formatInventoryGridCells(e.buildForgeBagGridCells(s), 1)
}

func (e *Env[S]) handleEquipAppendUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.Player() == nil {
		return
	}
	if subCmd == 5 {
		if !s.PanelState().EquipAppendUI.selectOpen {
			s.PanelState().EquipAppendUI.close()
			s.ClearSilverFallbackConfirm()
		} else {
			s.PanelState().EquipAppendUI.pageOpen = false
		}
		return
	}
	if !s.PanelState().EquipAppendUI.pageOpen {
		s.PanelState().EquipAppendUI.pageOpen = true
	}

	if resourceID == ui.EquipAppendSoftRight || resourceID == ui.SkillSoftRight {
		e.closeEquipAppendPage(s)
		return
	}

	switch resourceID {
	case ui.EquipAppendBagTable:
		e.handleEquipAppendBagClick(s, pkt, extra)
	case ui.EquipAppendEquipSlotTable:
		e.handleEquipAppendEquipSlotClick(s, pkt, extra)
	case ui.EquipAppendFireSlotTable:
		e.handleEquipAppendFireSlotClick(s)
	case ui.EquipAppendPreviewTable:
		s.ClearSilverFallbackConfirm()
		selected := e.findSelectedEquipAppendItem(s)
		if selected == nil {
			s.SendNotice(e.emptyEquipAppendTargetNotice(s))
			return
		}
		if preview := buildEquipAppendPreviewItem(selected); preview != nil {
			e.sendForgeItemDetail(s, preview)
		}
	case ui.EquipAppendBtnDo, ui.EquipAppendSoftLeft:
		e.openEquipAppendAttrDialog(s)
	case ui.EquipAppendBtnInspect:
		s.ClearSilverFallbackConfirm()
		selected := e.findSelectedEquipAppendItem(s)
		if selected == nil {
			s.SendNotice(e.emptyEquipAppendTargetNotice(s))
			e.refreshEquipAppendInPlace(s)
			return
		}
		e.sendForgeItemDetail(s, selected)
	case ui.EquipAppendBtnClear:
		s.ClearSilverFallbackConfirm()
		s.PanelState().EquipAppendUI.targetID = 0
		s.PanelState().EquipAppendUI.clearPendingDialog()
		e.refreshEquipAppendInPlace(s)
	default:
		e.refreshEquipAppendInPlace(s)
	}
}

func (e *Env[S]) resolveEquipAppendBagItem(s S, pkt *protocol.Packet, extra int32, grid []*player.Item) *player.Item {
	selected, _ := resolveBagGridClick(pkt, extra, grid, s.Player().FindBagItem)
	return selected
}

func (e *Env[S]) handleEquipAppendBagClick(s S, pkt *protocol.Packet, extra int32) {
	grid := e.buildForgeBagGridCells(s)
	selected := e.resolveEquipAppendBagItem(s, pkt, extra, grid)
	if selected == nil {
		s.SendNotice("该格子为空")
		e.refreshEquipAppendInPlace(s)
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

	if s.PanelState().EquipAppendUI.wingMode {
		if !selected.CanWingAppend() {
			s.SendNotice("只能放入可追加的羽翼")
			e.refreshEquipAppendInPlace(s)
			return
		}
		if len(selected.AvailableWingAppendStats()) == 0 {
			s.SendNotice("该羽翼没有可追加的属性")
			e.refreshEquipAppendInPlace(s)
			return
		}
	} else {
		if selected.Type != player.ItemTypeEquip && selected.Slot == player.EquipSlotNone {
			s.SendNotice("只能放入可追加的装备")
			e.refreshEquipAppendInPlace(s)
			return
		}
		if selected.IsWing() {
			s.SendNotice("羽翼类装备无法进行装备追加，请前往羽翼专家处进行羽翼追加")
			e.refreshEquipAppendInPlace(s)
			return
		}
		if selected.IsFabao() {
			s.SendNotice("法宝无法进行装备追加，请前往法宝大师处进行法宝追加")
			e.refreshEquipAppendInPlace(s)
			return
		}
		if !selected.CanAppend() {
			s.SendNotice("只能放入可追加的装备")
			e.refreshEquipAppendInPlace(s)
			return
		}
		if len(selected.AvailableAppendStats()) == 0 {
			s.SendNotice("该装备没有可追加的基础属性")
			e.refreshEquipAppendInPlace(s)
			return
		}
	}

	s.PanelState().EquipAppendUI.targetID = selected.InstanceID
	s.PanelState().EquipAppendUI.clearPendingDialog()
	e.refreshEquipAppendInPlace(s)
}

func (e *Env[S]) handleEquipAppendEquipSlotClick(s S, pkt *protocol.Packet, extra int32) {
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
		selected, _, ok := s.Player().FindBagItem(pickedID)
		if !ok || selected == nil {
			return
		}
		s.ClearSilverFallbackConfirm()
		if actionCode == 2 {
			e.sendForgeItemDetail(s, selected)
			return
		}
		if !e.validateEquipAppendSelection(s, selected) {
			return
		}
		s.PanelState().EquipAppendUI.targetID = selected.InstanceID
		s.PanelState().EquipAppendUI.clearPendingDialog()
		s.SendUIFormClose(ui.EquipAppendNativeBagFormID)
		e.refreshEquipAppendInPlace(s)
		return
	}

	selected := e.findSelectedEquipAppendItem(s)
	if selected == nil {
		s.PanelState().EquipAppendUI.targetID = 0
		s.PanelState().EquipAppendUI.clearPendingDialog()
		s.SendNotice(e.emptyEquipAppendTargetNotice(s))
		e.refreshEquipAppendInPlace(s)
		return
	}

	if extra != 0 && actionCode == 0 {
		e.refreshEquipAppendInPlace(s)
		return
	}

	s.ClearSilverFallbackConfirm()
	switch actionCode {
	case 1:
		e.openEquipAppendAttrDialog(s)
	case 2:
		e.sendForgeItemDetail(s, selected)
	case 3:
		s.PanelState().EquipAppendUI.targetID = 0
		s.PanelState().EquipAppendUI.clearPendingDialog()
		e.refreshEquipAppendInPlace(s)
	default:
		e.refreshEquipAppendInPlace(s)
	}
}

func (e *Env[S]) validateEquipAppendSelection(s S, selected *player.Item) bool {
	if s.PanelState().EquipAppendUI.wingMode {
		if !selected.CanWingAppend() {
			s.SendNotice("只能放入可追加的羽翼")
			return false
		}
		if len(selected.AvailableWingAppendStats()) == 0 {
			s.SendNotice("该羽翼没有可追加的属性")
			return false
		}
		return true
	}
	if selected.Type != player.ItemTypeEquip && selected.Slot == player.EquipSlotNone {
		s.SendNotice("只能放入可追加的装备")
		return false
	}
	if selected.IsWing() {
		s.SendNotice("羽翼类装备无法进行装备追加，请前往羽翼专家处进行羽翼追加")
		return false
	}
	if selected.IsFabao() {
		s.SendNotice("法宝无法进行装备追加，请前往法宝大师处进行法宝追加")
		return false
	}
	if !selected.CanAppend() {
		s.SendNotice("只能放入可追加的装备")
		return false
	}
	if len(selected.AvailableAppendStats()) == 0 {
		s.SendNotice("该装备没有可追加的基础属性")
		return false
	}
	return true
}

func (e *Env[S]) handleEquipAppendFireSlotClick(s S) {
	selected := e.findSelectedEquipAppendItem(s)
	if selected == nil {
		e.refreshEquipAppendInPlace(s)
		return
	}
	var fireTier int8
	var ok bool
	if selected.AppendLevel >= config.MaxEquipmentAppendLevel {
		if len(e.availableAppendStatsInCurrentMode(s, selected)) <= 1 {
			e.refreshEquipAppendInPlace(s)
			return
		}
		if s.PanelState().EquipAppendUI.wingMode {
			fireTier, _, _, _, _, ok = config.WingAppendSwitchCost(selected.AppendLevel)
		} else {
			fireTier, _, _, ok = config.EquipAppendSwitchCost(selected.AppendLevel)
		}
	} else if s.PanelState().EquipAppendUI.wingMode {
		fireTier, _, _, _, _, ok = config.WingAppendCost(selected.AppendLevel)
	} else {
		fireTier, _, _, ok = config.EquipAppendCost(selected.AppendLevel)
	}
	if !ok {
		e.refreshEquipAppendInPlace(s)
		return
	}
	if fireTpl, okTpl := config.GetFireEssenceTemplateByTier(fireTier); okTpl && fireTpl != nil {
		e.sendFireEssenceTemplateDetail(s, fireTpl)
		return
	}
	e.refreshEquipAppendInPlace(s)
}

func (e *Env[S]) clearOtherNPCPendingDialogs(s S) {
	s.ClearAllPendingNPCDialogsExcept(true)
}

func (e *Env[S]) ensureEquipAppendSelectFormOpen(s S) {
	if !s.PanelState().EquipAppendUI.selectOpen {
		s.SendUIFormOpen(ui.EquipAppendSelectFormID, "195.ui", ui.BuildEquipAppendSelectUI())
		_ = s.SendPacket(ui.EquipAppendSelectFlagsPacket())
		s.PanelState().EquipAppendUI.selectOpen = true
	}
}

func (e *Env[S]) closeEquipAppendSelectForm(s S) {
	if s.PanelState().EquipAppendUI.selectOpen {
		s.SendUIFormClose(ui.EquipAppendSelectFormID)
	}
	s.PanelState().EquipAppendUI.clearPendingDialog()
	if s.PanelState().EquipAppendUI.pageOpen {
		e.refreshEquipAppendInPlace(s)
	} else {
		e.renderEquipAppendForm(s)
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

func (e *Env[S]) sendEquipAppendSelectContent(s S, prompt string, labels []string) {
	title := "天工铸造师_@确定_@返回"
	if s.PanelState().EquipAppendUI.wingMode {
		title = "羽翼专家_@确定_@返回"
	}
	s.SendUIText(ui.EquipAppendSelectFormBase, title)
	s.SendUIText(ui.EquipAppendSelectPrompt, "*0"+prompt)
	s.SendUIText(ui.EquipAppendSelectTable, buildEquipAppendSelectTableSpec(labels))
}

func (e *Env[S]) abortEquipAppendAttrDialog(s S, msg string, clearTarget bool) {
	if clearTarget {
		s.PanelState().EquipAppendUI.targetID = 0
	}
	if s.PanelState().EquipAppendUI.selectOpen {
		e.closeEquipAppendSelectForm(s)
	} else {
		s.PanelState().EquipAppendUI.clearPendingDialog()
		e.refreshEquipAppendInPlace(s)
	}
	s.SendNotice(msg)
}

func (e *Env[S]) openEquipAppendAttrDialog(s S) {
	if s.Player() == nil {
		return
	}
	selected := e.findSelectedEquipAppendItem(s)
	if selected == nil {
		e.abortEquipAppendAttrDialog(s, e.emptyEquipAppendTargetNotice(s), true)
		return
	}

	avail := e.availableAppendStatsInCurrentMode(s, selected)
	if len(avail) == 0 {
		if s.PanelState().EquipAppendUI.wingMode {
			e.abortEquipAppendAttrDialog(s, "该羽翼没有可追加的属性", false)
		} else {
			e.abortEquipAppendAttrDialog(s, "该装备没有可追加的基础属性", false)
		}
		return
	}

	if selected.AppendLevel >= config.MaxEquipmentAppendLevel {
		if len(avail) <= 1 {
			e.abortEquipAppendAttrDialog(s, fmt.Sprintf("【%s】已达到追加上限 %d 级", selected.Name, config.MaxEquipmentAppendLevel), false)
			return
		}
		var switchOptions []config.EquipAppendStatDef
		for _, def := range avail {
			if def.Key != selected.AppendStatKey {
				switchOptions = append(switchOptions, def)
			}
		}
		if len(switchOptions) == 0 {
			e.abortEquipAppendAttrDialog(s, fmt.Sprintf("【%s】已达到追加上限 %d 级", selected.Name, config.MaxEquipmentAppendLevel), false)
			return
		}
		var okCost bool
		if s.PanelState().EquipAppendUI.wingMode {
			_, _, _, _, _, okCost = config.WingAppendSwitchCost(selected.AppendLevel)
		} else {
			_, _, _, okCost = config.EquipAppendSwitchCost(selected.AppendLevel)
		}
		if !okCost {
			e.abortEquipAppendAttrDialog(s, fmt.Sprintf("【%s】已达到追加上限 %d 级", selected.Name, config.MaxEquipmentAppendLevel), false)
			return
		}
		curName := selected.AppendStatKey
		if def, okDef := e.lookupAppendStatDefInCurrentMode(s, selected.AppendStatKey); okDef {
			curName = def.Name
		}

		e.clearOtherNPCPendingDialogs(s)
		s.ClearSilverFallbackConfirm()
		e.ensureEquipAppendSelectFormOpen(s)
		s.PanelState().EquipAppendUI.pendingDialog = equipAppendDialogChooseAttr
		s.PanelState().EquipAppendUI.pendingTargetID = selected.InstanceID
		s.PanelState().EquipAppendUI.pendingOptions = switchOptions
		s.PanelState().EquipAppendUI.pendingStatKey = ""

		prompt := fmt.Sprintf("【%s】当前已%s追加 %d 级（已满级）。请选择：", selected.Name, curName, selected.AppendLevel)
		labels := make([]string, 0, len(switchOptions)+1)
		for _, def := range switchOptions {
			labels = append(labels, fmt.Sprintf("切换追加 %s（%d级）", def.Name, selected.AppendLevel))
		}
		labels = append(labels, "退出")
		e.sendEquipAppendSelectContent(s, prompt, labels)
		return
	}

	var okCost bool
	if s.PanelState().EquipAppendUI.wingMode {
		_, _, _, _, _, okCost = config.WingAppendCost(selected.AppendLevel)
	} else {
		_, _, _, okCost = config.EquipAppendCost(selected.AppendLevel)
	}
	if !okCost {
		e.abortEquipAppendAttrDialog(s, fmt.Sprintf("【%s】已达到追加上限 %d 级", selected.Name, config.MaxEquipmentAppendLevel), false)
		return
	}

	e.clearOtherNPCPendingDialogs(s)
	s.ClearSilverFallbackConfirm()
	e.ensureEquipAppendSelectFormOpen(s)

	if selected.AppendLevel > 0 && selected.AppendStatKey != "" {
		curDef, okDef := e.lookupAppendStatDefInCurrentMode(s, selected.AppendStatKey)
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

		s.PanelState().EquipAppendUI.pendingDialog = equipAppendDialogChooseAttr
		s.PanelState().EquipAppendUI.pendingTargetID = selected.InstanceID
		s.PanelState().EquipAppendUI.pendingOptions = options
		s.PanelState().EquipAppendUI.pendingStatKey = ""

		labels := make([]string, 0, len(options)+1)
		labels = append(labels, fmt.Sprintf("继续追加 %s（%d级）", curDef.Name, nextLevel))
		for _, def := range switchOptions {
			labels = append(labels, fmt.Sprintf("切换追加 %s（%d级）", def.Name, selected.AppendLevel))
		}
		labels = append(labels, "退出")
		e.sendEquipAppendSelectContent(s, prompt, labels)
		return
	}

	prompt := fmt.Sprintf("【%s】请选择追加属性：", selected.Name)

	s.PanelState().EquipAppendUI.pendingDialog = equipAppendDialogChooseAttr
	s.PanelState().EquipAppendUI.pendingTargetID = selected.InstanceID
	s.PanelState().EquipAppendUI.pendingOptions = avail
	s.PanelState().EquipAppendUI.pendingStatKey = ""

	labels := make([]string, 0, len(avail)+1)
	for _, def := range avail {
		labels = append(labels, fmt.Sprintf("追加 %s（1级）", def.Name))
	}
	labels = append(labels, "退出")
	e.sendEquipAppendSelectContent(s, prompt, labels)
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

func (e *Env[S]) handleEquipAppendSelectUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.Player() == nil {
		return
	}
	if subCmd == 5 {
		s.PanelState().EquipAppendUI.clearPendingDialog()
		if s.PanelState().EquipAppendUI.pageOpen {
			e.refreshEquipAppendInPlace(s)
		}
		return
	}
	if resourceID == ui.EquipAppendSelectSoftRight || resourceID == ui.SkillSoftRight {
		e.closeEquipAppendSelectForm(s)
		return
	}
	if resourceID != ui.EquipAppendSelectTable && resourceID != ui.EquipAppendSelectSoftLeft {
		return
	}

	rowIdx := resolveEquipAppendSelectRow(pkt, extra)
	if rowIdx < 0 {
		return
	}

	state := s.PanelState().EquipAppendUI.pendingDialog
	targetID := s.PanelState().EquipAppendUI.pendingTargetID
	options := s.PanelState().EquipAppendUI.pendingOptions
	statKey := s.PanelState().EquipAppendUI.pendingStatKey

	switch state {
	case equipAppendDialogConfirmSilver:
		if rowIdx == 0 {
			e.executeEquipAppend(s, targetID, statKey, true)
			return
		}
		s.PanelState().EquipAppendUI.targetID = targetID
		e.openEquipAppendAttrDialog(s)
	case equipAppendDialogChooseAttr:
		if rowIdx >= len(options) {
			e.closeEquipAppendSelectForm(s)
			return
		}
		e.executeEquipAppend(s, targetID, options[rowIdx].Key, false)
	default:
		e.closeEquipAppendSelectForm(s)
	}
}

func (e *Env[S]) executeEquipAppend(s S, targetID int64, statKey string, allowSilverFallback bool) {
	if s.Player() == nil {
		return
	}

	wingMode := s.PanelState().EquipAppendUI.wingMode
	var (
		res         player.EquipAppendResult
		usedReserve int64
		usedSilver  int64
		needConfirm bool
		err         error
	)
	if wingMode {
		res, usedReserve, usedSilver, needConfirm, err = s.Player().AppendWingStat(targetID, statKey, allowSilverFallback)
	} else {
		res, usedReserve, usedSilver, needConfirm, err = s.Player().AppendEquipmentStat(targetID, statKey, allowSilverFallback)
	}

	if needConfirm {
		var curLevel int8
		var isSwitch bool
		if it, _, ok := s.Player().FindBagItem(targetID); ok && it != nil {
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
		curReserve := s.Player().GetReserveCoins()
		if curReserve < 0 {
			curReserve = 0
		}
		needSilver := coinCost - curReserve
		if needSilver < 0 {
			needSilver = 0
		}

		e.clearOtherNPCPendingDialogs(s)
		e.ensureEquipAppendSelectFormOpen(s)
		s.PanelState().EquipAppendUI.pendingDialog = equipAppendDialogConfirmSilver
		s.PanelState().EquipAppendUI.pendingTargetID = targetID
		s.PanelState().EquipAppendUI.pendingStatKey = statKey
		s.PanelState().EquipAppendUI.pendingOptions = nil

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
		e.sendEquipAppendSelectContent(s, prompt, []string{"确认使用银两补足并追加", "取消"})
		return
	}
	if err != nil {
		if it, _, ok := s.Player().FindBagItem(targetID); ok && it != nil && e.canItemAppendInCurrentMode(s, it) {
			s.PanelState().EquipAppendUI.targetID = targetID
			e.openEquipAppendAttrDialog(s)
			s.SendNotice(err.Error())
			return
		}
		e.closeEquipAppendSelectForm(s)
		s.SendNotice(err.Error())
		return
	}

	for _, rmID := range res.RemovedMatIDs {
		s.SendInventoryRemove(rmID)
	}
	for _, entry := range res.UpdatedMats {
		if entry.Item != nil {
			s.SendItemSync(entry.Item, 0, entry.GridSlot)
		}
	}
	if res.Item != nil {
		gridSlot := res.ContainerSlot - 1
		if gridSlot < 0 {
			gridSlot = 0
		}
		s.SendItemSync(res.Item, 0, gridSlot)
	}

	s.SyncWealth()
	s.SyncVitals()
	s.SyncSceneRealmBadge()
	_ = s.SavePlayer()

	var noticeMsg string
	if wingMode {
		if res.IsSwitch {
			noticeMsg = fmt.Sprintf("切换追加成功！【%s】已将【%s】替换为【%s】追加 %d 级（+%d），消耗 %sx%d，灵气 %d，修为 %d，%s",
				res.Item.Name, res.OldStatName, res.StatName, res.NewLevel, res.TotalBonus, res.FireName, res.FireConsumed, res.AuraConsumed, res.CultivationConsumed, economy.FormatCoinSpendDesc(usedReserve, usedSilver))
		} else {
			noticeMsg = fmt.Sprintf("追加成功！【%s】%s追加升至 %d 级（+%d），消耗 %sx%d，灵气 %d，修为 %d，%s",
				res.Item.Name, res.StatName, res.NewLevel, res.TotalBonus, res.FireName, res.FireConsumed, res.AuraConsumed, res.CultivationConsumed, economy.FormatCoinSpendDesc(usedReserve, usedSilver))
		}
	} else if res.IsSwitch {
		noticeMsg = fmt.Sprintf("切换追加成功！【%s】已将【%s】替换为【%s】追加 %d 级（+%d），消耗 %sx%d，%s",
			res.Item.Name, res.OldStatName, res.StatName, res.NewLevel, res.TotalBonus, res.FireName, res.FireConsumed, economy.FormatCoinSpendDesc(usedReserve, usedSilver))
	} else {
		noticeMsg = fmt.Sprintf("追加成功！【%s】%s追加升至 %d 级（+%d），消耗 %sx%d，%s",
			res.Item.Name, res.StatName, res.NewLevel, res.TotalBonus, res.FireName, res.FireConsumed, economy.FormatCoinSpendDesc(usedReserve, usedSilver))
	}
	if res.Item != nil && (res.Item.AppendLevel < config.MaxEquipmentAppendLevel || len(e.availableAppendStatsInCurrentMode(s, res.Item)) > 1) {
		s.PanelState().EquipAppendUI.targetID = res.Item.InstanceID
		e.openEquipAppendAttrDialog(s)
		s.SendNotice(noticeMsg)
		return
	}
	e.closeEquipAppendSelectForm(s)
	s.SendNotice(noticeMsg)
}
