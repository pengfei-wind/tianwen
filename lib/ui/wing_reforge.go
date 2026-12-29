package ui

import (
	"bytes"

	"tw_wind/lib/protocol"
)

// Form 194 羽翼属性点化面板及控件编号
const (
	WingReforgeFormID   int32 = 194
	WingReforgeFormBase int32 = 194000

	WingReforgeWingSlotTable    int32 = 194006
	WingReforgeCrystalSlotTable int32 = 194007
	WingReforgeBagTable         int32 = 194008

	WingReforgeStatusLabel      int32 = 194031
	WingReforgeBonusLabel       int32 = 194032
	WingReforgeCostLabel        int32 = 194033
	WingReforgeMatTitleLabel    int32 = 194034
	WingReforgeEffectTitleLabel int32 = 194035

	WingReforgeBtnDo      int32 = 194051
	WingReforgeBtnInspect int32 = 194052
	WingReforgeBtnClear   int32 = 194053

	WingReforgeSoftLeft  int32 = 194097
	WingReforgeSoftRight int32 = 194098

	WingReforgeNativeBagFormID int32 = 93
	WingReforgeBagActionCode         = 110
	WingReforgeDirectActionCode      = 25
	WingReforgeEmptySlotIconID int32 = 5610000

	WingReforgeSlotPopupMenuSpec    = "洗练羽翼@1_查看@2_取下@3"
	WingReforgeBagPopupMenuSpec     = "放入@1_查看@2"
	WingReforgeBagPickPopupMenuSpec = "放入@1_查看属性@2"
)

func wingReforgeRel(id int32) int8 {
	return RelID(WingReforgeFormBase, id)
}

// IsWingReforgeFormResource 判断资源编号是否属于羽翼属性点化面板（Form 194）
func IsWingReforgeFormResource(resourceID int32) bool {
	return IsFormResource(resourceID, WingReforgeFormID, WingReforgeFormBase)
}

// BuildWingReforgeUI 构建 Form 194 羽翼属性点化界面布局
func BuildWingReforgeUI(_ int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, WingReforgeStatusLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 26, 212, 16, FlagVisible, "请选择要点化的装备:")
	widgetCount++
	WriteTable(body, WingReforgeWingSlotTable, NoNeighbor, NoNeighbor, wingReforgeRel(WingReforgeBtnDo), wingReforgeRel(WingReforgeBtnDo), 14, 46, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, WingReforgeMatTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 78, 212, 16, FlagVisible, "点化所需材料:")
	widgetCount++
	WriteTable(body, WingReforgeCrystalSlotTable, NoNeighbor, NoNeighbor, wingReforgeRel(WingReforgeWingSlotTable), wingReforgeRel(WingReforgeBtnDo), 14, 98, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++
	WriteLabel(body, WingReforgeCostLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 38, 100, 188, 18, FlagVisible, "仙级梧桐晶×1    [剩余0]")
	widgetCount++

	WriteLabel(body, WingReforgeEffectTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 126, 212, 16, FlagVisible, "点化效果:")
	widgetCount++
	WriteLabel(body, WingReforgeBonusLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 146, 212, 18, FlagVisible, "点化可重新生成装备随机属性点")
	widgetCount++

	WriteLabel(body, WingReforgeBtnDo, NoNeighbor, NoNeighbor, wingReforgeRel(WingReforgeWingSlotTable), wingReforgeRel(WingReforgeWingSlotTable), 14, 174, 104, 24, FlagButton, "确认点化")
	widgetCount++

	WriteLabel(body, WingReforgeSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, WingReforgeSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, WingReforgeFormBase, 1, FormWidth, FormHeight, wingReforgeRel(WingReforgeWingSlotTable), wingReforgeRel(WingReforgeSoftLeft), wingReforgeRel(WingReforgeSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// WingReforgePlainFlagsPacket 构造羽翼属性点化界面的文字无框左对齐与表格整行高亮样式包
func WingReforgePlainFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		WingReforgeFormID,
		nil,
		nil,
		WidgetFlag{ID: WingReforgeStatusLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: WingReforgeStatusLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: WingReforgeMatTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: WingReforgeMatTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: WingReforgeCostLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: WingReforgeCostLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: WingReforgeEffectTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: WingReforgeEffectTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: WingReforgeBonusLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: WingReforgeBonusLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: WingReforgeWingSlotTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: WingReforgeCrystalSlotTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: WingReforgeWingSlotTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: WingReforgeWingSlotTable, Flag: TableCellHighlightMask, Value: 0},
	)
}
