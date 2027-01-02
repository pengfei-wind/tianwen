package ui

import (
	"bytes"

	"tw_wind/lib/protocol"
)

// Form 188 装备锻造与装备融合面板及控件编号
const (
	ForgeFormID   int32 = 188
	ForgeFormBase int32 = 188000

	ForgeBagGridTable        int32 = 188005
	ForgeUpperSlotTable      int32 = 188006
	ForgeGemSlotTable        int32 = 188007
	ForgeFuseMatIconTable    int32 = 188008
	ForgeFusePreviewTable    int32 = 188009
	ForgeUpgradeMat1IconTable int32 = 188010
	ForgeUpgradeMat2IconTable int32 = 188011
	ForgeSoftLeft            int32 = 188012
	ForgeSoftRight           int32 = 188013

	ForgeTitleLabel            int32 = 188031
	ForgeSilverLabel           int32 = 188036
	ForgeFuseMainLabel         int32 = 188037
	ForgeFuseSacLabel          int32 = 188038
	ForgeFuseMatTitleLabel     int32 = 188039
	ForgeFuseMatLabel          int32 = 188040
	ForgeFusePreviewTitleLabel int32 = 188041
	ForgeUpgradeMat1Label      int32 = 188042
	ForgeUpgradeMat2Label      int32 = 188043
	ForgeUpgradeSilverLabel    int32 = 188044

	ForgeBtnQuality   int32 = 188046
	ForgeBtnEnhance   int32 = 188047
	ForgeBtnAppraise  int32 = 188048
	ForgeBtnInspect   int32 = 188049
	ForgeBtnUnload    int32 = 188050
	ForgeBtnSocket    int32 = 188051
	ForgeBtnInlay     int32 = 188052
	ForgeBtnDowngrade int32 = 188053
	ForgeBtnFuse      int32 = 188054

	ForgeFuseNativeBagFormID int32 = 93
	ForgeFuseBagActionCode         = 110
	ForgeFuseDirectActionCode      = 25
	ForgeFuseEmptySlotIconID int32 = 5610000

	ForgeUpperPopupMenuSpec       = "升级@1_降级@7_提升品质@2_鉴定@3_开凹槽@4_查看@5_取下@6"
	ForgeBagPopupMenuSpec         = "放入@1_查看@2"
	ForgeGemPopupMenuSpec         = "镶嵌@1_查看@2_取下@3"
	ForgeFuseSlotPopupMenuSpec    = "查看@1_取下@2"
	ForgeFuseBagPopupMenuSpec     = "设为主装@1_设为被融合@2_查看@3"
	ForgeFuseBagPickPopupMenuSpec = "放入@1_查看属性@2"
)

func forgeRel(id int32) int8 {
	return RelID(ForgeFormBase, id)
}

// IsForgeFormResource 判断资源编号是否属于装备锻造面板（Form 188）
func IsForgeFormResource(resourceID int32) bool {
	return IsFormResource(resourceID, ForgeFormID, ForgeFormBase)
}

// BuildForgeWorkshopUI 构建 Form 188 锻造界面布局
func BuildForgeWorkshopUI(bagRows int) []byte {
	bagRows = ClampBagRows(bagRows)
	maxRows := DefaultBagRows + MaxBagExpandCount

	body := new(bytes.Buffer)
	var widgetCount byte

	WriteTable(body, ForgeUpperSlotTable, forgeRel(ForgeBtnInspect), forgeRel(ForgeBtnEnhance), forgeRel(ForgeGemSlotTable), forgeRel(ForgeGemSlotTable), 68, 30, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++
	WriteTable(body, ForgeGemSlotTable, forgeRel(ForgeBtnUnload), forgeRel(ForgeBtnAppraise), forgeRel(ForgeUpperSlotTable), forgeRel(ForgeUpperSlotTable), 152, 30, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeBtnEnhance, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBtnAppraise), forgeRel(ForgeBtnQuality), forgeRel(ForgeBtnDowngrade), 12, 54, 68, 22, FlagButton, "升级")
	widgetCount++
	WriteLabel(body, ForgeBtnDowngrade, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBtnSocket), forgeRel(ForgeBtnEnhance), forgeRel(ForgeBtnQuality), 86, 54, 68, 22, FlagButton, "降级")
	widgetCount++
	WriteLabel(body, ForgeBtnQuality, forgeRel(ForgeGemSlotTable), forgeRel(ForgeBtnInlay), forgeRel(ForgeBtnDowngrade), forgeRel(ForgeBtnEnhance), 160, 54, 68, 22, FlagButton, "提升品质")
	widgetCount++

	WriteLabel(body, ForgeBtnAppraise, forgeRel(ForgeBtnEnhance), forgeRel(ForgeBagGridTable), forgeRel(ForgeBtnInlay), forgeRel(ForgeBtnSocket), 12, 79, 68, 22, FlagButton, "鉴定")
	widgetCount++
	WriteLabel(body, ForgeBtnSocket, forgeRel(ForgeBtnDowngrade), forgeRel(ForgeBagGridTable), forgeRel(ForgeBtnAppraise), forgeRel(ForgeBtnInlay), 86, 79, 68, 22, FlagButton, "开启凹槽")
	widgetCount++
	WriteLabel(body, ForgeBtnInlay, forgeRel(ForgeBtnQuality), forgeRel(ForgeBagGridTable), forgeRel(ForgeBtnSocket), forgeRel(ForgeBtnAppraise), 160, 79, 68, 22, FlagButton, "镶嵌宝石")
	widgetCount++

	WriteLabel(body, ForgeSilverLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 20, 105, 200, 15, FlagVisible, "银两：0")
	widgetCount++
	WriteLabel(body, ForgeTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 20, 122, 200, 15, FlagVisible, "名称：")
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
	gridY := int16(140)
	gridH := int16(bagRows) * int16(cellH)
	btnY := gridY + gridH + btnOffset
	WriteTable(body, ForgeBagGridTable, forgeRel(ForgeBtnSocket), forgeRel(ForgeBtnInspect), NoNeighbor, NoNeighbor, 30, gridY, 180, gridH, cols, rows, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeBtnInspect, forgeRel(ForgeBagGridTable), forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBtnUnload), forgeRel(ForgeBtnUnload), 17, btnY, 84, btnH, FlagButton, "查看属性")
	widgetCount++
	WriteLabel(body, ForgeBtnUnload, forgeRel(ForgeBagGridTable), forgeRel(ForgeGemSlotTable), forgeRel(ForgeBtnInspect), forgeRel(ForgeBtnInspect), 140, btnY, 84, btnH, FlagButton, "取下装备")
	widgetCount++

	WriteLabel(body, ForgeSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, ForgeSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, ForgeFormBase, 1, FormWidth, FormHeight, forgeRel(ForgeBagGridTable), 12, 13, ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// ForgePlainFlagsPacket 仅对锻造界面文字标签启用无框标记，保留表格线框与选中框
func ForgePlainFlagsPacket() *protocol.Packet {
	return PlainFlagsPacket(ForgeFormID, ForgeSilverLabel, ForgeTitleLabel)
}

// BuildForgeFuseUI 构建 Form 188 装备融合界面布局
func BuildForgeFuseUI(_ int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, ForgeFuseMainLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 26, 212, 16, FlagVisible, "请选择融合的主装备:")
	widgetCount++
	WriteTable(body, ForgeUpperSlotTable, NoNeighbor, NoNeighbor, forgeRel(ForgeBtnFuse), forgeRel(ForgeGemSlotTable), 14, 46, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeFuseSacLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 76, 212, 16, FlagVisible, "请选择融合的副装备")
	widgetCount++
	WriteTable(body, ForgeGemSlotTable, NoNeighbor, NoNeighbor, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeFusePreviewTable), 14, 96, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeFuseMatTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 126, 212, 16, FlagVisible, "融合所需材料:")
	widgetCount++
	WriteTable(body, ForgeFuseMatIconTable, NoNeighbor, NoNeighbor, forgeRel(ForgeGemSlotTable), forgeRel(ForgeFusePreviewTable), 14, 146, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++
	WriteLabel(body, ForgeFuseMatLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 38, 148, 188, 18, FlagVisible, "五等火晶×5    [剩余0]")
	widgetCount++

	WriteLabel(body, ForgeFusePreviewTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 172, 212, 16, FlagVisible, "融合后装备预览:")
	widgetCount++
	WriteTable(body, ForgeFusePreviewTable, NoNeighbor, NoNeighbor, forgeRel(ForgeGemSlotTable), forgeRel(ForgeBtnFuse), 14, 192, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeBtnFuse, NoNeighbor, NoNeighbor, forgeRel(ForgeFusePreviewTable), forgeRel(ForgeUpperSlotTable), 14, 224, 88, 24, FlagButton, "确认融合")
	widgetCount++

	WriteLabel(body, ForgeSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, ForgeSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, ForgeFormBase, 1, FormWidth, FormHeight, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeSoftLeft), forgeRel(ForgeSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// ForgeFusePlainFlagsPacket 构造装备融合界面的文字无框左对齐与表格无网格整行高亮样式包
func ForgeFusePlainFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		ForgeFormID,
		nil,
		nil,
		WidgetFlag{ID: ForgeFuseMainLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFuseMainLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeFuseSacLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFuseSacLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeFuseMatTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFuseMatTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeFuseMatLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFuseMatLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeFusePreviewTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: ForgeGemSlotTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: ForgeFuseMatIconTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableCellHighlightMask, Value: 0},
		WidgetFlag{ID: ForgeGemSlotTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: ForgeGemSlotTable, Flag: TableCellHighlightMask, Value: 0},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableCellHighlightMask, Value: 0},
	)
}

// BuildForgeUpgradeUI 构建 Form 188 独立装备升级界面布局
func BuildForgeUpgradeUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, ForgeFuseMainLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 26, 212, 16, FlagVisible, "请选择要升级的装备:")
	widgetCount++
	WriteTable(body, ForgeUpperSlotTable, NoNeighbor, NoNeighbor, forgeRel(ForgeBtnEnhance), forgeRel(ForgeFusePreviewTable), 14, 46, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeFuseMatTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 76, 212, 16, FlagVisible, "升级所需消耗材料:")
	widgetCount++
	WriteTable(body, ForgeUpgradeMat1IconTable, NoNeighbor, NoNeighbor, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeFusePreviewTable), 14, 96, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++
	WriteLabel(body, ForgeUpgradeMat1Label, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 38, 98, 188, 18, FlagVisible, "—")
	widgetCount++
	WriteTable(body, ForgeUpgradeMat2IconTable, NoNeighbor, NoNeighbor, forgeRel(ForgeUpgradeMat1IconTable), forgeRel(ForgeFusePreviewTable), 14, 120, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++
	WriteLabel(body, ForgeUpgradeMat2Label, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 38, 122, 188, 18, FlagVisible, "")
	widgetCount++

	WriteLabel(body, ForgeUpgradeSilverLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 146, 212, 16, FlagVisible, "消耗银两: —")
	widgetCount++

	WriteLabel(body, ForgeFusePreviewTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 168, 212, 16, FlagVisible, "升级后装备预览:")
	widgetCount++
	WriteTable(body, ForgeFusePreviewTable, NoNeighbor, NoNeighbor, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBtnEnhance), 14, 188, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeBtnEnhance, NoNeighbor, NoNeighbor, forgeRel(ForgeFusePreviewTable), forgeRel(ForgeUpperSlotTable), 14, 220, 88, 24, FlagButton, "确认升级")
	widgetCount++

	WriteLabel(body, ForgeSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, ForgeSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, ForgeFormBase, 1, FormWidth, FormHeight, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeSoftLeft), forgeRel(ForgeSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// ForgeUpgradePlainFlagsPacket 构造独立装备升级界面的无框左对齐与表格整行高亮样式包
func ForgeUpgradePlainFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		ForgeFormID,
		nil,
		nil,
		WidgetFlag{ID: ForgeFuseMainLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFuseMainLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeFuseMatTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFuseMatTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpgradeMat1Label, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeUpgradeMat1Label, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpgradeMat2Label, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeUpgradeMat2Label, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpgradeSilverLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeUpgradeSilverLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeFusePreviewTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: ForgeUpgradeMat1IconTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: ForgeUpgradeMat2IconTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableCellHighlightMask, Value: 0},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableCellHighlightMask, Value: 0},
	)
}

// BuildForgeQualityUI 构建 Form 188 独立提升品质界面布局
func BuildForgeQualityUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, ForgeFuseMainLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 26, 212, 16, FlagVisible, "请选择要提升品质的装备:")
	widgetCount++
	WriteTable(body, ForgeUpperSlotTable, NoNeighbor, NoNeighbor, forgeRel(ForgeBtnQuality), forgeRel(ForgeFusePreviewTable), 14, 46, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeFuseMatTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 78, 212, 16, FlagVisible, "提品所需消耗:")
	widgetCount++
	WriteLabel(body, ForgeUpgradeSilverLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 100, 212, 16, FlagVisible, "消耗银两: —")
	widgetCount++
	WriteLabel(body, ForgeUpgradeMat1Label, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 122, 212, 16, FlagVisible, "当前品质: —")
	widgetCount++
	WriteLabel(body, ForgeUpgradeMat2Label, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 144, 212, 16, FlagVisible, "目标品质: —")
	widgetCount++

	WriteLabel(body, ForgeFusePreviewTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 170, 212, 16, FlagVisible, "提品后装备预览:")
	widgetCount++
	WriteTable(body, ForgeFusePreviewTable, NoNeighbor, NoNeighbor, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBtnQuality), 14, 190, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeBtnQuality, NoNeighbor, NoNeighbor, forgeRel(ForgeFusePreviewTable), forgeRel(ForgeUpperSlotTable), 14, 222, 88, 24, FlagButton, "确认提品")
	widgetCount++

	WriteLabel(body, ForgeSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, ForgeSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, ForgeFormBase, 1, FormWidth, FormHeight, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeSoftLeft), forgeRel(ForgeSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// ForgeQualityPlainFlagsPacket 构造独立提升品质界面的无框左对齐与表格整行高亮样式包
func ForgeQualityPlainFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		ForgeFormID,
		nil,
		nil,
		WidgetFlag{ID: ForgeFuseMainLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFuseMainLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeFuseMatTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFuseMatTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpgradeSilverLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeUpgradeSilverLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpgradeMat1Label, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeUpgradeMat1Label, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpgradeMat2Label, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeUpgradeMat2Label, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeFusePreviewTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableCellHighlightMask, Value: 0},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableCellHighlightMask, Value: 0},
	)
}

// BuildForgeDowngradeUI 构建 Form 188 独立装备降级界面布局
func BuildForgeDowngradeUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, ForgeFuseMainLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 26, 212, 16, FlagVisible, "请选择要降级的装备:")
	widgetCount++
	WriteTable(body, ForgeUpperSlotTable, NoNeighbor, NoNeighbor, forgeRel(ForgeBtnDowngrade), forgeRel(ForgeFusePreviewTable), 14, 46, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeFuseMatTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 78, 212, 16, FlagVisible, "降级所需消耗:")
	widgetCount++
	WriteLabel(body, ForgeUpgradeSilverLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 100, 212, 16, FlagVisible, "消耗银两: —")
	widgetCount++
	WriteLabel(body, ForgeUpgradeMat1Label, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 122, 212, 16, FlagVisible, "当前等级: —")
	widgetCount++
	WriteLabel(body, ForgeUpgradeMat2Label, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 144, 212, 16, FlagVisible, "目标等级: —")
	widgetCount++

	WriteLabel(body, ForgeFusePreviewTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 170, 212, 16, FlagVisible, "降级后装备预览:")
	widgetCount++
	WriteTable(body, ForgeFusePreviewTable, NoNeighbor, NoNeighbor, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBtnDowngrade), 14, 190, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeBtnDowngrade, NoNeighbor, NoNeighbor, forgeRel(ForgeFusePreviewTable), forgeRel(ForgeUpperSlotTable), 14, 222, 88, 24, FlagButton, "确认降级")
	widgetCount++

	WriteLabel(body, ForgeSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, ForgeSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, ForgeFormBase, 1, FormWidth, FormHeight, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeSoftLeft), forgeRel(ForgeSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// ForgeDowngradePlainFlagsPacket 构造独立装备降级界面的无框左对齐与表格整行高亮样式包
func ForgeDowngradePlainFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		ForgeFormID,
		nil,
		nil,
		WidgetFlag{ID: ForgeFuseMainLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFuseMainLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeFuseMatTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFuseMatTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpgradeSilverLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeUpgradeSilverLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpgradeMat1Label, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeUpgradeMat1Label, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpgradeMat2Label, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeUpgradeMat2Label, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeFusePreviewTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableCellHighlightMask, Value: 0},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableCellHighlightMask, Value: 0},
	)
}

// BuildForgeAppraiseUI 构建 Form 188 独立装备鉴定界面布局，与提品、降级子视图保持一致
func BuildForgeAppraiseUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, ForgeFuseMainLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 26, 212, 16, FlagVisible, "请选择要鉴定的装备:")
	widgetCount++
	WriteTable(body, ForgeUpperSlotTable, NoNeighbor, NoNeighbor, forgeRel(ForgeBtnAppraise), forgeRel(ForgeFusePreviewTable), 14, 46, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeFuseMatTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 78, 212, 16, FlagVisible, "鉴定所需消耗:")
	widgetCount++
	WriteLabel(body, ForgeUpgradeSilverLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 100, 212, 16, FlagVisible, "消耗银两: —")
	widgetCount++
	WriteLabel(body, ForgeUpgradeMat1Label, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 122, 212, 16, FlagVisible, "装备品质: —")
	widgetCount++
	WriteLabel(body, ForgeUpgradeMat2Label, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 144, 212, 16, FlagVisible, "鉴定状态: —")
	widgetCount++

	WriteLabel(body, ForgeFusePreviewTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 170, 212, 16, FlagVisible, "装备属性查看:")
	widgetCount++
	WriteTable(body, ForgeFusePreviewTable, NoNeighbor, NoNeighbor, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBtnAppraise), 14, 190, 212, 24, []int16{24, 188}, []int8{24}, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeBtnAppraise, NoNeighbor, NoNeighbor, forgeRel(ForgeFusePreviewTable), forgeRel(ForgeUpperSlotTable), 14, 222, 88, 24, FlagButton, "确认鉴定")
	widgetCount++

	WriteLabel(body, ForgeSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, ForgeSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, ForgeFormBase, 1, FormWidth, FormHeight, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeSoftLeft), forgeRel(ForgeSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// ForgeAppraisePlainFlagsPacket 构造独立装备鉴定界面的无框左对齐与表格整行高亮样式包
func ForgeAppraisePlainFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		ForgeFormID,
		nil,
		nil,
		WidgetFlag{ID: ForgeFuseMainLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFuseMainLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeFuseMatTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFuseMatTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpgradeSilverLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeUpgradeSilverLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpgradeMat1Label, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeUpgradeMat1Label, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpgradeMat2Label, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeUpgradeMat2Label, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeFusePreviewTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: ForgeUpperSlotTable, Flag: TableCellHighlightMask, Value: 0},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: ForgeFusePreviewTable, Flag: TableCellHighlightMask, Value: 0},
	)
}
