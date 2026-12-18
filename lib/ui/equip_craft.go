package ui

import (
	"bytes"

	"tw_wind/config"
	"tw_wind/lib/protocol"
)

// Form 192 装备锻造大师配方列表与材料放入界面控件编号
const (
	EquipCraftFormID   int32 = 192
	EquipCraftFormBase int32 = 192000

	EquipCraftPagePrev int32 = 192003
	EquipCraftPageNext int32 = 192004

	EquipCraftTabBase int32 = 192031

	EquipCraftListTable int32 = 192061

	EquipCraftTargetLabel      int32 = 192071
	EquipCraftMatSlotTable     int32 = 192072
	EquipCraftBtnDoCraft       int32 = 192073
	EquipCraftBtnClearMat      int32 = 192074
	EquipCraftMatStatusLabel   int32 = 192075
	EquipCraftMatBagTable      int32 = 192076
	EquipCraftBtnInspectTarget int32 = 192077
	EquipCraftBtnBackList      int32 = 192078
	EquipCraftTabMainBag       int32 = 192079
	EquipCraftTabMatBag        int32 = 192080

	EquipCraftSoftLeft  int32 = 192097
	EquipCraftSoftRight int32 = 192098

	EquipCraftPageSize  = 7
	EquipCraftTableCols = 1
	EquipCraftRowHeight = int16(24)
	EquipCraftTableX    = int16(12)
	EquipCraftTableW    = int16(216)

	EquipCraftRowPopupMenuSpec     = "锻造@1_查看属性@2"
	EquipCraftMatSlotPopupMenuSpec = "查看@1_取下@2"
	EquipCraftMatBagPopupMenuSpec  = "放入@1_查看@2"
	EquipCraftMainBagPopupMenuSpec = "查看@1"
)

func equipCraftRel(id int32) int8 {
	return RelID(EquipCraftFormBase, id)
}

// IsEquipCraftFormResource 判断资源编号是否属于装备锻造大师面板（Form 192）
func IsEquipCraftFormResource(resourceID int32) bool {
	return resourceID == EquipCraftFormID || (resourceID >= EquipCraftFormBase && resourceID < EquipCraftFormBase+1000)
}

// BuildEquipCraftUI 构建 Form 192 配方列表界面布局（仅部位页签与绿色配方名列表）
func BuildEquipCraftUI(group config.CraftCategoryGroup, activeTab int, rowCount int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	tabCount := len(group.Tabs)
	const (
		tabsPerRow = 4
		tabW       = int16(52)
		tabH       = int16(24)
		tabGapX    = int16(4)
		tabGapY    = int16(4)
		tabStartX  = int16(10)
		tabStartY  = int16(26)
	)
	tabRows := (tabCount + tabsPerRow - 1) / tabsPerRow
	if tabRows < 1 {
		tabRows = 1
	}

	listDown := NoNeighbor
	if rowCount > 0 {
		listDown = equipCraftRel(EquipCraftListTable)
	}

	for i, tab := range group.Tabs {
		tabID := EquipCraftTabBase + int32(i)
		row := i / tabsPerRow
		col := i % tabsPerRow

		upNB := NoNeighbor
		if row > 0 {
			upNB = equipCraftRel(EquipCraftTabBase + int32(i-tabsPerRow))
		}
		downNB := listDown
		if i+tabsPerRow < tabCount {
			downNB = equipCraftRel(EquipCraftTabBase + int32(i+tabsPerRow))
		}
		leftNB := NoNeighbor
		if col > 0 {
			leftNB = equipCraftRel(tabID - 1)
		}
		rightNB := NoNeighbor
		if col+1 < tabsPerRow && i+1 < tabCount {
			rightNB = equipCraftRel(tabID + 1)
		}

		x := tabStartX + int16(col)*(tabW+tabGapX)
		y := tabStartY + int16(row)*(tabH+tabGapY)
		WriteLabel(body, tabID, upNB, downNB, leftNB, rightNB, x, y, tabW, tabH, FlagButton, tab.Label)
		widgetCount++
	}

	activeTabRel := NoNeighbor
	if tabCount > 0 {
		if activeTab < 0 || activeTab >= tabCount {
			activeTab = 0
		}
		activeTabRel = equipCraftRel(EquipCraftTabBase + int32(activeTab))
	}

	listY := tabStartY + int16(tabRows)*(tabH+tabGapY) + 6
	focus := activeTabRel
	if rowCount > 0 {
		rowHeights := make([]int8, rowCount)
		for i := range rowHeights {
			rowHeights[i] = int8(EquipCraftRowHeight)
		}
		WriteTable(body, EquipCraftListTable, activeTabRel, NoNeighbor, NoNeighbor, NoNeighbor, EquipCraftTableX, listY, EquipCraftTableW, int16(rowCount)*EquipCraftRowHeight, []int16{EquipCraftTableW}, rowHeights, FlagButton)
		widgetCount++
		focus = equipCraftRel(EquipCraftListTable)
	}

	WriteLabel(body, EquipCraftSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, EquipCraftSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, EquipCraftFormBase, 1, FormWidth, FormHeight, focus, equipCraftRel(EquipCraftSoftLeft), equipCraftRel(EquipCraftSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// EquipCraftListFlagsPacket 构造配方列表页表格行高亮样式包
func EquipCraftListFlagsPacket(hasTable bool) *protocol.Packet {
	if !hasTable {
		return StyleFlagsPacket(EquipCraftFormID, nil, nil)
	}
	return StyleFlagsPacket(
		EquipCraftFormID,
		nil,
		nil,
		WidgetFlag{ID: EquipCraftListTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: EquipCraftListTable, Flag: TableCellHighlightMask, Value: 0},
	)
}

// BuildEquipCraftForgeUI 构建装备锻造界面布局（材料放入槽与背包网格在上方，操作按钮在背包下方）
func BuildEquipCraftForgeUI(bagRows int) []byte {
	bagRows = ClampBagRows(bagRows)
	maxRows := DefaultBagRows + MaxBagExpandCount

	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, EquipCraftTargetLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 12, 24, 216, 16, FlagVisible, "目标：")
	widgetCount++

	WriteTable(body, EquipCraftMatSlotTable, equipCraftRel(EquipCraftBtnInspectTarget), equipCraftRel(EquipCraftTabMainBag), NoNeighbor, NoNeighbor, 110, 44, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++

	WriteLabel(body, EquipCraftMatStatusLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 30, 68, 180, 15, FlagVisible, "名称：")
	widgetCount++

	WriteLabel(body, EquipCraftTabMainBag, equipCraftRel(EquipCraftMatSlotTable), equipCraftRel(EquipCraftMatBagTable), NoNeighbor, equipCraftRel(EquipCraftTabMatBag), 30, 87, 48, 20, FlagButton, "背包")
	widgetCount++
	WriteLabel(body, EquipCraftTabMatBag, equipCraftRel(EquipCraftMatSlotTable), equipCraftRel(EquipCraftMatBagTable), equipCraftRel(EquipCraftTabMainBag), NoNeighbor, 80, 87, 48, 20, FlagButton, "材料")
	widgetCount++

	cellH := int8(20)
	btnGap := int16(6)
	btnH := int16(22)
	rowGap := int16(5)
	if bagRows >= maxRows {
		cellH = 19
		btnGap = 5
		btnH = 20
		rowGap = 4
	}
	cols := make([]int16, BagGridCols)
	for i := range cols {
		cols[i] = 20
	}
	rows := make([]int8, bagRows)
	for i := range rows {
		rows[i] = cellH
	}
	gridY := int16(109)
	gridH := int16(bagRows) * int16(cellH)
	btn1Y := gridY + gridH + btnGap
	btn2Y := btn1Y + btnH + rowGap

	WriteTable(body, EquipCraftMatBagTable, equipCraftRel(EquipCraftTabMatBag), equipCraftRel(EquipCraftBtnDoCraft), NoNeighbor, NoNeighbor, 30, gridY, 180, gridH, cols, rows, FlagButton)
	widgetCount++

	WriteLabel(body, EquipCraftBtnDoCraft, equipCraftRel(EquipCraftMatBagTable), equipCraftRel(EquipCraftBtnInspectTarget), equipCraftRel(EquipCraftBtnClearMat), equipCraftRel(EquipCraftBtnClearMat), 22, btn1Y, 90, btnH, FlagButton, "锻造")
	widgetCount++
	WriteLabel(body, EquipCraftBtnClearMat, equipCraftRel(EquipCraftMatBagTable), equipCraftRel(EquipCraftBtnBackList), equipCraftRel(EquipCraftBtnDoCraft), equipCraftRel(EquipCraftBtnDoCraft), 128, btn1Y, 90, btnH, FlagButton, "取下")
	widgetCount++

	WriteLabel(body, EquipCraftBtnInspectTarget, equipCraftRel(EquipCraftBtnDoCraft), equipCraftRel(EquipCraftMatSlotTable), equipCraftRel(EquipCraftBtnBackList), equipCraftRel(EquipCraftBtnBackList), 22, btn2Y, 90, btnH, FlagButton, "查看装备")
	widgetCount++
	WriteLabel(body, EquipCraftBtnBackList, equipCraftRel(EquipCraftBtnClearMat), equipCraftRel(EquipCraftMatSlotTable), equipCraftRel(EquipCraftBtnInspectTarget), equipCraftRel(EquipCraftBtnInspectTarget), 128, btn2Y, 90, btnH, FlagButton, "返回列表")
	widgetCount++

	WriteLabel(body, EquipCraftSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, EquipCraftSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, EquipCraftFormBase, 1, FormWidth, FormHeight, equipCraftRel(EquipCraftMatBagTable), equipCraftRel(EquipCraftSoftLeft), equipCraftRel(EquipCraftSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// EquipCraftForgeFlagsPacket 构造材料放入界面的文字标签无框样式包
func EquipCraftForgeFlagsPacket() *protocol.Packet {
	return PlainFlagsPacket(EquipCraftFormID, EquipCraftTargetLabel, EquipCraftMatStatusLabel)
}
