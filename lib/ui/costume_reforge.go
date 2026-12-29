package ui

import (
	"bytes"

	"tw_wind/lib/protocol"
)

// Form 196 时装洗炼面板及控件编号
const (
	CostumeReforgeFormID   int32 = 196
	CostumeReforgeFormBase int32 = 196000

	CostumeReforgeSlotTable        int32 = 196006
	CostumeReforgeCrystalSlotTable int32 = 196007
	CostumeReforgeBagTable         int32 = 196008

	CostumeReforgeStatusLabel      int32 = 196031
	CostumeReforgeBonusLabel       int32 = 196032
	CostumeReforgeCostLabel        int32 = 196033
	CostumeReforgeMatTitleLabel    int32 = 196034
	CostumeReforgeEffectTitleLabel int32 = 196035

	CostumeReforgeBtnDo      int32 = 196051
	CostumeReforgeBtnInspect int32 = 196052
	CostumeReforgeBtnClear   int32 = 196053

	CostumeReforgeSoftLeft  int32 = 196097
	CostumeReforgeSoftRight int32 = 196098

	CostumeReforgeNativeBagFormID int32 = 93
	CostumeReforgeBagActionCode         = 110
	CostumeReforgeDirectActionCode      = 25
	CostumeReforgeEmptySlotIconID int32 = 5610000

	CostumeReforgeSlotPopupMenuSpec    = "洗炼时装@1_查看@2_取下@3"
	CostumeReforgeBagPopupMenuSpec     = "放入@1_查看@2"
	CostumeReforgeBagPickPopupMenuSpec = "放入@1_查看属性@2"
)

func costumeReforgeRel(id int32) int8 {
	return RelID(CostumeReforgeFormBase, id)
}

// IsCostumeReforgeFormResource 判断资源编号是否属于时装洗炼面板（Form 196）
func IsCostumeReforgeFormResource(resourceID int32) bool {
	return IsFormResource(resourceID, CostumeReforgeFormID, CostumeReforgeFormBase)
}

// BuildCostumeReforgeUI 构建 Form 196 时装洗炼界面布局
func BuildCostumeReforgeUI(_ int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, CostumeReforgeStatusLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 26, 212, 16, FlagVisible, "请选择要洗炼的时装:")
	widgetCount++
	WriteTable(body, CostumeReforgeSlotTable, NoNeighbor, NoNeighbor, costumeReforgeRel(CostumeReforgeBtnDo), costumeReforgeRel(CostumeReforgeBtnDo), 14, 46, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, CostumeReforgeMatTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 78, 212, 16, FlagVisible, "洗炼所需材料:")
	widgetCount++
	WriteTable(body, CostumeReforgeCrystalSlotTable, NoNeighbor, NoNeighbor, costumeReforgeRel(CostumeReforgeSlotTable), costumeReforgeRel(CostumeReforgeBtnDo), 14, 98, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++
	WriteLabel(body, CostumeReforgeCostLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 38, 100, 188, 18, FlagVisible, "霓裳灵晶×1    [剩余0]")
	widgetCount++

	WriteLabel(body, CostumeReforgeEffectTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 126, 212, 16, FlagVisible, "洗炼效果:")
	widgetCount++
	WriteLabel(body, CostumeReforgeBonusLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 146, 212, 18, FlagVisible, "洗炼可重新生成时装附加属性点")
	widgetCount++

	WriteLabel(body, CostumeReforgeBtnDo, NoNeighbor, NoNeighbor, costumeReforgeRel(CostumeReforgeSlotTable), costumeReforgeRel(CostumeReforgeSlotTable), 14, 174, 104, 24, FlagButton, "确认洗炼")
	widgetCount++

	WriteLabel(body, CostumeReforgeSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, CostumeReforgeSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, CostumeReforgeFormBase, 1, FormWidth, FormHeight, costumeReforgeRel(CostumeReforgeSlotTable), costumeReforgeRel(CostumeReforgeSoftLeft), costumeReforgeRel(CostumeReforgeSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// CostumeReforgePlainFlagsPacket 构造时装洗炼界面的文字无框左对齐与表格整行高亮样式包
func CostumeReforgePlainFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		CostumeReforgeFormID,
		nil,
		nil,
		WidgetFlag{ID: CostumeReforgeStatusLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: CostumeReforgeStatusLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: CostumeReforgeMatTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: CostumeReforgeMatTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: CostumeReforgeCostLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: CostumeReforgeCostLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: CostumeReforgeEffectTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: CostumeReforgeEffectTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: CostumeReforgeBonusLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: CostumeReforgeBonusLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: CostumeReforgeSlotTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: CostumeReforgeCrystalSlotTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: CostumeReforgeSlotTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: CostumeReforgeSlotTable, Flag: TableCellHighlightMask, Value: 0},
	)
}
