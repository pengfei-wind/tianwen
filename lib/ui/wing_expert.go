package ui

import (
	"bytes"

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

	WingExpertLeftPopupMenuSpec = "查看@1_取下@2"
	WingExpertBagPopupMenuSpec  = "放入@1_查看@2"
)

func wingExpertRel(id int32) int8 {
	return RelID(WingExpertFormBase, id)
}

// IsWingExpertFormResource 判断资源编号是否属于羽翼专家面板（Form 189）
func IsWingExpertFormResource(resourceID int32) bool {
	return resourceID == WingExpertFormID || (resourceID >= WingExpertFormBase && resourceID < WingExpertFormBase+1000)
}

// BuildWingExpertUI 构建 Form 189 羽翼专家界面布局（放入槽与背包网格在上方，操作按钮在背包下方）
func BuildWingExpertUI(bagRows int) []byte {
	bagRows = ClampBagRows(bagRows)
	maxRows := DefaultBagRows + MaxBagExpandCount

	body := new(bytes.Buffer)
	var widgetCount byte

	WriteTable(body, WingExpertLeftSlotTable, wingExpertRel(WingExpertBtnInspect), wingExpertRel(WingExpertBagGridTable), NoNeighbor, NoNeighbor, 110, 28, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++

	WriteLabel(body, WingExpertWealthLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 54, 212, 15, FlagVisible, "灵气:0  储备:0")
	widgetCount++
	WriteLabel(body, WingExpertStatusLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 72, 212, 15, FlagVisible, "请放入精羽制作或成品羽毛分解")
	widgetCount++

	cellH := int8(20)
	btnGap := int16(8)
	btnH := int16(22)
	rowGap := int16(6)
	if bagRows >= maxRows {
		cellH = 19
		btnGap = 6
		btnH = 20
		rowGap = 5
	}
	cols := make([]int16, BagGridCols)
	for i := range cols {
		cols[i] = 20
	}
	rows := make([]int8, bagRows)
	for i := range rows {
		rows[i] = cellH
	}
	gridY := int16(94)
	gridH := int16(bagRows) * int16(cellH)
	btn1Y := gridY + gridH + btnGap
	btn2Y := btn1Y + btnH + rowGap

	WriteTable(body, WingExpertBagGridTable, wingExpertRel(WingExpertLeftSlotTable), wingExpertRel(WingExpertBtnCraft), NoNeighbor, NoNeighbor, 30, gridY, 180, gridH, cols, rows, FlagButton)
	widgetCount++

	WriteLabel(body, WingExpertBtnCraft, wingExpertRel(WingExpertBagGridTable), wingExpertRel(WingExpertBtnInspect), wingExpertRel(WingExpertBtnDecompose), wingExpertRel(WingExpertBtnDecompose), 17, btn1Y, 96, btnH, FlagButton, "制作羽毛")
	widgetCount++
	WriteLabel(body, WingExpertBtnDecompose, wingExpertRel(WingExpertBagGridTable), wingExpertRel(WingExpertBtnUnload), wingExpertRel(WingExpertBtnCraft), wingExpertRel(WingExpertBtnCraft), 127, btn1Y, 96, btnH, FlagButton, "分解羽毛")
	widgetCount++

	WriteLabel(body, WingExpertBtnInspect, wingExpertRel(WingExpertBtnCraft), wingExpertRel(WingExpertLeftSlotTable), wingExpertRel(WingExpertBtnUnload), wingExpertRel(WingExpertBtnUnload), 17, btn2Y, 96, btnH, FlagButton, "查看属性")
	widgetCount++
	WriteLabel(body, WingExpertBtnUnload, wingExpertRel(WingExpertBtnDecompose), wingExpertRel(WingExpertLeftSlotTable), wingExpertRel(WingExpertBtnInspect), wingExpertRel(WingExpertBtnInspect), 127, btn2Y, 96, btnH, FlagButton, "取下物品")
	widgetCount++

	WriteLabel(body, WingExpertSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, WingExpertSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, WingExpertFormBase, 1, FormWidth, FormHeight, wingExpertRel(WingExpertBagGridTable), wingExpertRel(WingExpertSoftLeft), wingExpertRel(WingExpertSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// WingExpertPlainFlagsPacket 构造羽翼专家界面的文字无框样式包
func WingExpertPlainFlagsPacket() *protocol.Packet {
	return PlainFlagsPacket(WingExpertFormID, WingExpertWealthLabel, WingExpertStatusLabel)
}
