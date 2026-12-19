package ui

import (
	"bytes"

	"tw_wind/lib/protocol"
)

// Form 193 装备追加面板及控件编号
const (
	EquipAppendFormID   int32 = 193
	EquipAppendFormBase int32 = 193000

	EquipAppendEquipSlotTable int32 = 193006
	EquipAppendFireSlotTable  int32 = 193007
	EquipAppendBagTable       int32 = 193008

	EquipAppendStatusLabel int32 = 193031
	EquipAppendCostLabel   int32 = 193032
	EquipAppendSilverLabel int32 = 193033

	EquipAppendBtnDo      int32 = 193051
	EquipAppendBtnInspect int32 = 193052
	EquipAppendBtnClear   int32 = 193053

	EquipAppendSoftLeft  int32 = 193097
	EquipAppendSoftRight int32 = 193098

	EquipAppendSlotPopupMenuSpec = "追加装备@1_查看@2_取下@3"
	WingAppendSlotPopupMenuSpec  = "追加羽翼@1_查看@2_取下@3"
	EquipAppendBagPopupMenuSpec  = "放入@1_查看@2"
)

// Form 195 装备追加属性选择动态窗体及控件编号（对齐 Form 6 双列无框列表样式）
const (
	EquipAppendSelectFormID     int32 = 195
	EquipAppendSelectFormBase   int32 = 195000
	EquipAppendSelectPrompt     int32 = 195001
	EquipAppendSelectTable      int32 = 195002
	EquipAppendSelectRowHeight  int8  = 18
	EquipAppendSelectPromptGap  int32 = 8
	EquipAppendSelectActionCode int32 = 25
	EquipAppendSelectNumIconID  int32 = 5880912
	EquipAppendSelectSoftLeft   int32 = 195097
	EquipAppendSelectSoftRight  int32 = 195098
)

func equipAppendRel(id int32) int8 {
	return RelID(EquipAppendFormBase, id)
}

// IsEquipAppendFormResource 判断资源编号是否属于装备追加面板（Form 193）
func IsEquipAppendFormResource(resourceID int32) bool {
	return resourceID == EquipAppendFormID || (resourceID >= EquipAppendFormBase && resourceID < EquipAppendFormBase+1000)
}

// BuildEquipAppendUI 构建 Form 193 装备追加界面布局（左槽装备，右槽火精）
func BuildEquipAppendUI(bagRows int) []byte {
	bagRows = ClampBagRows(bagRows)
	maxRows := DefaultBagRows + MaxBagExpandCount

	body := new(bytes.Buffer)
	var widgetCount byte

	WriteTable(body, EquipAppendEquipSlotTable, equipAppendRel(EquipAppendBtnInspect), equipAppendRel(EquipAppendBtnDo), equipAppendRel(EquipAppendFireSlotTable), equipAppendRel(EquipAppendFireSlotTable), 68, 26, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++
	WriteTable(body, EquipAppendFireSlotTable, equipAppendRel(EquipAppendBtnClear), equipAppendRel(EquipAppendBtnDo), equipAppendRel(EquipAppendEquipSlotTable), equipAppendRel(EquipAppendEquipSlotTable), 152, 26, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++

	WriteLabel(body, EquipAppendBtnDo, equipAppendRel(EquipAppendEquipSlotTable), equipAppendRel(EquipAppendBagTable), NoNeighbor, NoNeighbor, 68, 52, 104, 22, FlagButton, "追加装备")
	widgetCount++

	WriteLabel(body, EquipAppendStatusLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 78, 208, 15, FlagVisible, "请放入装备")
	widgetCount++
	WriteLabel(body, EquipAppendCostLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 95, 208, 15, FlagVisible, "消耗：—")
	widgetCount++
	WriteLabel(body, EquipAppendSilverLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 112, 208, 15, FlagVisible, "银两：0")
	widgetCount++

	cellH := int8(20)
	btnOffset := int16(8)
	btnH := int16(24)
	if bagRows >= maxRows {
		cellH = 19
		btnOffset = 4
		btnH = 22
	}
	cols := make([]int16, BagGridCols)
	for i := range cols {
		cols[i] = 20
	}
	rows := make([]int8, bagRows)
	for i := range rows {
		rows[i] = cellH
	}
	gridY := int16(132)
	gridH := int16(bagRows) * int16(cellH)
	btnY := gridY + gridH + btnOffset

	WriteTable(body, EquipAppendBagTable, equipAppendRel(EquipAppendBtnDo), equipAppendRel(EquipAppendBtnInspect), NoNeighbor, NoNeighbor, 30, gridY, 180, gridH, cols, rows, FlagButton)
	widgetCount++

	WriteLabel(body, EquipAppendBtnInspect, equipAppendRel(EquipAppendBagTable), equipAppendRel(EquipAppendEquipSlotTable), equipAppendRel(EquipAppendBtnClear), equipAppendRel(EquipAppendBtnClear), 17, btnY, 84, btnH, FlagButton, "查看属性")
	widgetCount++
	WriteLabel(body, EquipAppendBtnClear, equipAppendRel(EquipAppendBagTable), equipAppendRel(EquipAppendFireSlotTable), equipAppendRel(EquipAppendBtnInspect), equipAppendRel(EquipAppendBtnInspect), 140, btnY, 84, btnH, FlagButton, "取下装备")
	widgetCount++

	WriteLabel(body, EquipAppendSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, EquipAppendSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, EquipAppendFormBase, 1, FormWidth, FormHeight, equipAppendRel(EquipAppendBagTable), equipAppendRel(EquipAppendSoftLeft), equipAppendRel(EquipAppendSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// EquipAppendPlainFlagsPacket 构造装备追加界面文字标签的无框样式包
func EquipAppendPlainFlagsPacket() *protocol.Packet {
	return PlainFlagsPacket(EquipAppendFormID, EquipAppendStatusLabel, EquipAppendCostLabel, EquipAppendSilverLabel)
}

func equipAppendSelectRel(id int32) int8 {
	return RelID(EquipAppendSelectFormBase, id)
}

// IsEquipAppendSelectFormResource 判断资源编号是否属于装备追加属性选择面板（Form 195）
func IsEquipAppendSelectFormResource(resourceID int32) bool {
	return resourceID == EquipAppendSelectFormID || (resourceID >= EquipAppendSelectFormBase && resourceID < EquipAppendSelectFormBase+1000)
}

// BuildEquipAppendSelectUI 构建 Form 195 装备追加属性选择布局（固定 4 控件双列列表）
func BuildEquipAppendSelectUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteI32(body, EquipAppendSelectPrompt)
	_ = body.WriteByte(WidgetRichText)
	WriteGeometry(body, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 15, 34, 210, 40, 0, EquipAppendSelectTable*100+EquipAppendSelectPromptGap, -1, FlagVisible)
	WriteJavaUTF(body, "")
	widgetCount++

	WriteTable(body, EquipAppendSelectTable, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 15, 82, 210, int16(EquipAppendSelectRowHeight), []int16{16, 194}, []int8{EquipAppendSelectRowHeight}, FlagButton)
	widgetCount++

	WriteLabel(body, EquipAppendSelectSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, EquipAppendSelectSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, EquipAppendSelectFormBase, 1, FormWidth, FormHeight, equipAppendSelectRel(EquipAppendSelectTable), equipAppendSelectRel(EquipAppendSelectSoftLeft), equipAppendSelectRel(EquipAppendSelectSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// EquipAppendSelectFlagsPacket 构造 Form 195 选项表格无边框与整行高亮样式包
func EquipAppendSelectFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		EquipAppendSelectFormID,
		nil,
		nil,
		WidgetFlag{ID: EquipAppendSelectTable, Flag: TableRowHighlightFlag | 1024 | 131072 | 2, Value: 1},
		WidgetFlag{ID: EquipAppendSelectTable, Flag: TableCellHighlightMask, Value: 0},
	)
}

// EquipAppendSelectNumberIconFrame 返回选项行索引对应的 5880912 数字角标帧号
func EquipAppendSelectNumberIconFrame(rowIdx int) int {
	if rowIdx >= 0 && rowIdx <= 8 {
		return rowIdx + 1
	}
	if rowIdx == 9 {
		return 0
	}
	return (rowIdx + 1) % 10
}
