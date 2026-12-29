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
	EquipAppendPreviewTable   int32 = 193009

	EquipAppendStatusLabel       int32 = 193031
	EquipAppendCostLabel         int32 = 193032
	EquipAppendSilverLabel       int32 = 193033
	EquipAppendPromptLabel       int32 = 193034
	EquipAppendMatTitleLabel     int32 = 193035
	EquipAppendExtraCostLabel    int32 = 193036
	EquipAppendPreviewTitleLabel int32 = 193037

	EquipAppendBtnDo      int32 = 193051
	EquipAppendBtnInspect int32 = 193052
	EquipAppendBtnClear   int32 = 193053

	EquipAppendSoftLeft  int32 = 193097
	EquipAppendSoftRight int32 = 193098

	EquipAppendNativeBagFormID  int32 = 93
	EquipAppendBagActionCode          = 110
	EquipAppendDirectActionCode       = 25
	EquipAppendEmptySlotIconID  int32 = 5610000

	EquipAppendSlotPopupMenuSpec    = "追加装备@1_查看@2_取下@3"
	WingAppendSlotPopupMenuSpec     = "追加羽翼@1_查看@2_取下@3"
	EquipAppendBagPopupMenuSpec     = "放入@1_查看@2"
	EquipAppendBagPickPopupMenuSpec = "放入@1_查看属性@2"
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
	return IsFormResource(resourceID, EquipAppendFormID, EquipAppendFormBase)
}

// BuildEquipAppendUI 构建 Form 193 装备追加与羽翼追加界面布局（原生 Form 93 选装风格）
func BuildEquipAppendUI(_ int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, EquipAppendPromptLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 26, 212, 16, FlagVisible, "请选择要追加的装备:")
	widgetCount++
	WriteTable(body, EquipAppendEquipSlotTable, NoNeighbor, NoNeighbor, equipAppendRel(EquipAppendBtnDo), equipAppendRel(EquipAppendPreviewTable), 14, 46, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, EquipAppendMatTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 76, 212, 16, FlagVisible, "追加所需材料:")
	widgetCount++
	WriteTable(body, EquipAppendFireSlotTable, NoNeighbor, NoNeighbor, equipAppendRel(EquipAppendEquipSlotTable), equipAppendRel(EquipAppendPreviewTable), 14, 96, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++
	WriteLabel(body, EquipAppendCostLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 38, 98, 188, 18, FlagVisible, "—")
	widgetCount++

	WriteLabel(body, EquipAppendSilverLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 120, 212, 16, FlagVisible, "消耗银两: —")
	widgetCount++
	WriteLabel(body, EquipAppendStatusLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 138, 212, 16, FlagVisible, "当前追加: —")
	widgetCount++
	WriteLabel(body, EquipAppendExtraCostLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 156, 212, 16, FlagVisible, "")
	widgetCount++

	WriteLabel(body, EquipAppendPreviewTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 176, 212, 16, FlagVisible, "追加后装备预览:")
	widgetCount++
	WriteTable(body, EquipAppendPreviewTable, NoNeighbor, NoNeighbor, equipAppendRel(EquipAppendEquipSlotTable), equipAppendRel(EquipAppendBtnDo), 14, 196, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, EquipAppendBtnDo, NoNeighbor, NoNeighbor, equipAppendRel(EquipAppendPreviewTable), equipAppendRel(EquipAppendEquipSlotTable), 14, 228, 88, 24, FlagButton, "确认追加")
	widgetCount++

	WriteLabel(body, EquipAppendSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, EquipAppendSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, EquipAppendFormBase, 1, FormWidth, FormHeight, equipAppendRel(EquipAppendEquipSlotTable), equipAppendRel(EquipAppendSoftLeft), equipAppendRel(EquipAppendSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// EquipAppendPlainFlagsPacket 构造装备追加界面无框左对齐与表格整行高亮样式包
func EquipAppendPlainFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		EquipAppendFormID,
		nil,
		nil,
		WidgetFlag{ID: EquipAppendPromptLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: EquipAppendPromptLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: EquipAppendMatTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: EquipAppendMatTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: EquipAppendCostLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: EquipAppendCostLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: EquipAppendSilverLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: EquipAppendSilverLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: EquipAppendStatusLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: EquipAppendStatusLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: EquipAppendExtraCostLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: EquipAppendExtraCostLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: EquipAppendPreviewTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: EquipAppendPreviewTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: EquipAppendEquipSlotTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: EquipAppendFireSlotTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: EquipAppendPreviewTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: EquipAppendEquipSlotTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: EquipAppendEquipSlotTable, Flag: TableCellHighlightMask, Value: 0},
		WidgetFlag{ID: EquipAppendPreviewTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: EquipAppendPreviewTable, Flag: TableCellHighlightMask, Value: 0},
	)
}

func equipAppendSelectRel(id int32) int8 {
	return RelID(EquipAppendSelectFormBase, id)
}

// IsEquipAppendSelectFormResource 判断资源编号是否属于装备追加属性选择面板（Form 195）
func IsEquipAppendSelectFormResource(resourceID int32) bool {
	return IsFormResource(resourceID, EquipAppendSelectFormID, EquipAppendSelectFormBase)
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
