package ui

import (
	"bytes"

	"tw_wind/lib/protocol"
)

// Form 194 羽翼洗练面板及控件编号
const (
	WingReforgeFormID   int32 = 194
	WingReforgeFormBase int32 = 194000

	WingReforgeWingSlotTable    int32 = 194006
	WingReforgeCrystalSlotTable int32 = 194007
	WingReforgeBagTable         int32 = 194008

	WingReforgeStatusLabel int32 = 194031
	WingReforgeBonusLabel  int32 = 194032
	WingReforgeCostLabel   int32 = 194033

	WingReforgeBtnDo      int32 = 194051
	WingReforgeBtnInspect int32 = 194052
	WingReforgeBtnClear   int32 = 194053

	WingReforgeSoftLeft  int32 = 194097
	WingReforgeSoftRight int32 = 194098

	WingReforgeSlotPopupMenuSpec = "洗练羽翼@1_查看@2_取下@3"
	WingReforgeBagPopupMenuSpec  = "放入@1_查看@2"
)

func wingReforgeRel(id int32) int8 {
	return RelID(WingReforgeFormBase, id)
}

// IsWingReforgeFormResource 判断资源编号是否属于羽翼洗练面板（Form 194）
func IsWingReforgeFormResource(resourceID int32) bool {
	return resourceID == WingReforgeFormID || (resourceID >= WingReforgeFormBase && resourceID < WingReforgeFormBase+1000)
}

// BuildWingReforgeUI 构建 Form 194 羽翼洗练界面布局（左槽羽翼，右槽仙级梧桐晶）
func BuildWingReforgeUI(bagRows int) []byte {
	bagRows = ClampBagRows(bagRows)
	maxRows := DefaultBagRows + MaxBagExpandCount

	body := new(bytes.Buffer)
	var widgetCount byte

	WriteTable(body, WingReforgeWingSlotTable, wingReforgeRel(WingReforgeBtnInspect), wingReforgeRel(WingReforgeBtnDo), wingReforgeRel(WingReforgeCrystalSlotTable), wingReforgeRel(WingReforgeCrystalSlotTable), 68, 26, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++
	WriteTable(body, WingReforgeCrystalSlotTable, wingReforgeRel(WingReforgeBtnClear), wingReforgeRel(WingReforgeBtnDo), wingReforgeRel(WingReforgeWingSlotTable), wingReforgeRel(WingReforgeWingSlotTable), 152, 26, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++

	WriteLabel(body, WingReforgeBtnDo, wingReforgeRel(WingReforgeWingSlotTable), wingReforgeRel(WingReforgeBagTable), NoNeighbor, NoNeighbor, 68, 52, 104, 22, FlagButton, "洗练羽翼")
	widgetCount++

	WriteLabel(body, WingReforgeStatusLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 78, 208, 15, FlagVisible, "请放入羽翼")
	widgetCount++
	WriteLabel(body, WingReforgeBonusLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 95, 208, 15, FlagVisible, "当前：无附加属性")
	widgetCount++
	WriteLabel(body, WingReforgeCostLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 112, 208, 15, FlagVisible, "消耗：仙级梧桐晶x1")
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

	WriteTable(body, WingReforgeBagTable, wingReforgeRel(WingReforgeBtnDo), wingReforgeRel(WingReforgeBtnInspect), NoNeighbor, NoNeighbor, 30, gridY, 180, gridH, cols, rows, FlagButton)
	widgetCount++

	WriteLabel(body, WingReforgeBtnInspect, wingReforgeRel(WingReforgeBagTable), wingReforgeRel(WingReforgeWingSlotTable), wingReforgeRel(WingReforgeBtnClear), wingReforgeRel(WingReforgeBtnClear), 17, btnY, 84, btnH, FlagButton, "查看属性")
	widgetCount++
	WriteLabel(body, WingReforgeBtnClear, wingReforgeRel(WingReforgeBagTable), wingReforgeRel(WingReforgeCrystalSlotTable), wingReforgeRel(WingReforgeBtnInspect), wingReforgeRel(WingReforgeBtnInspect), 140, btnY, 84, btnH, FlagButton, "取下羽翼")
	widgetCount++

	WriteLabel(body, WingReforgeSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, WingReforgeSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, WingReforgeFormBase, 1, FormWidth, FormHeight, wingReforgeRel(WingReforgeBagTable), wingReforgeRel(WingReforgeSoftLeft), wingReforgeRel(WingReforgeSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// WingReforgePlainFlagsPacket 构造羽翼洗练界面文字标签的无框样式包
func WingReforgePlainFlagsPacket() *protocol.Packet {
	return PlainFlagsPacket(WingReforgeFormID, WingReforgeStatusLabel, WingReforgeBonusLabel, WingReforgeCostLabel)
}
