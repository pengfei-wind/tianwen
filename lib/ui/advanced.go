package ui

import (
	"bytes"

	"tw_wind/lib/protocol"
)

// 人物高级窗体（Form 180）及控件常量
const (
	AdvancedFormID       int32 = 180
	AdvancedFormBase     int32 = 180000
	AdvancedMenuResource int32 = 180000

	AdvancedTabStatus   int32 = 180001
	AdvancedTabPower    int32 = 180002
	AdvancedTabCurrency int32 = 180003
	AdvancedTabActive   int32 = 180004
	AdvancedBodyWidget  int32 = 180005

	AdvancedCurrencyBasicLbl int32 = 180010
	AdvancedCurrencyBasicTbl int32 = 180011
	AdvancedCurrencyOtherLbl int32 = 180012
	AdvancedCurrencyOtherTbl int32 = 180013

	AdvancedPowerTitleLbl       int32 = 180020
	AdvancedPowerExplainBtn     int32 = 180021
	AdvancedPowerTable          int32 = 180022
	AdvancedPowerExplainIntro   int32 = 180023
	AdvancedPowerExplainTable   int32 = 180024
	AdvancedPowerDetailTable    int32 = 180025
	AdvancedPowerDetailTotalLbl int32 = 180026

	AdvancedPowerDirectActionCode       = 25
	AdvancedPowerEmptySlotIconID  int32 = 5610000

	AdvancedSoftLeft  int32 = 180097
	AdvancedSoftRight int32 = 180098

	AdvancedTabStatusIdx   = 0
	AdvancedTabPowerIdx    = 1
	AdvancedTabCurrencyIdx = 2
	AdvancedTabActiveIdx   = 3
)

func advancedRel(id int32) int8 {
	return RelID(AdvancedFormBase, id)
}

// IsAdvancedFormResource 判断资源编号是否属于人物高级窗体（Form 180）
func IsAdvancedFormResource(resourceID int32) bool {
	return IsFormResource(resourceID, AdvancedFormID, AdvancedFormBase)
}

// BuildAdvancedPanelUI 构建人物高级与货币界面（Form 180）布局
func BuildAdvancedPanelUI(activeTab int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte
	var focus int8

	if activeTab == AdvancedTabCurrencyIdx {
		cols := []int16{26, 68, 102}
		basicRows := []int8{17, 17, 17, 17, 17}
		otherRows := []int8{17, 17, 17, 17, 17, 17, 17, 17, 17}

		WriteLabel(body, AdvancedCurrencyBasicLbl, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 22, 24, 60, 16, FlagVisible, "基本")
		widgetCount++
		WriteTable(body, AdvancedCurrencyBasicTbl, NoNeighbor, NoNeighbor, NoNeighbor, advancedRel(AdvancedCurrencyOtherTbl), 22, 40, 196, 85, cols, basicRows, FlagButton)
		widgetCount++
		WriteLabel(body, AdvancedCurrencyOtherLbl, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 22, 127, 60, 16, FlagVisible, "其他")
		widgetCount++
		WriteTable(body, AdvancedCurrencyOtherTbl, NoNeighbor, NoNeighbor, advancedRel(AdvancedCurrencyBasicTbl), NoNeighbor, 22, 143, 196, 153, cols, otherRows, FlagButton)
		widgetCount++
		focus = advancedRel(AdvancedCurrencyBasicTbl)
	} else {
		WriteLabel(body, AdvancedTabStatus, NoNeighbor, advancedRel(AdvancedTabPower), NoNeighbor, NoNeighbor, 24, 26, 45, 26, FlagButton, "状态")
		widgetCount++
		WriteLabel(body, AdvancedTabPower, advancedRel(AdvancedTabStatus), advancedRel(AdvancedTabCurrency), NoNeighbor, NoNeighbor, 72, 26, 45, 26, FlagButton, "实力")
		widgetCount++
		WriteLabel(body, AdvancedTabCurrency, advancedRel(AdvancedTabPower), advancedRel(AdvancedTabActive), NoNeighbor, NoNeighbor, 120, 26, 45, 26, FlagButton, "货币")
		widgetCount++
		WriteLabel(body, AdvancedTabActive, advancedRel(AdvancedTabCurrency), NoNeighbor, NoNeighbor, NoNeighbor, 169, 26, 45, 26, FlagButton, "活跃")
		widgetCount++

		WriteRichText(body, AdvancedBodyWidget, 20, 56, 200, 224, FlagVisible, "")
		widgetCount++

		focus = advancedRel(AdvancedTabStatus)
		switch activeTab {
		case AdvancedTabPowerIdx:
			focus = advancedRel(AdvancedTabPower)
		case AdvancedTabActiveIdx:
			focus = advancedRel(AdvancedTabActive)
		}
	}

	WriteLabel(body, AdvancedSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, AdvancedSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, AdvancedFormBase, 1, FormWidth, FormHeight, focus, advancedRel(AdvancedSoftLeft), advancedRel(AdvancedSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// AdvancedCurrencyStylePacket 构造货币子页签分组标题与表格高亮样式包（OpCode 1608 SubCmd 2）
func AdvancedCurrencyStylePacket() *protocol.Packet {
	return StyleFlagsPacket(
		AdvancedFormID,
		nil,
		nil,
		WidgetFlag{ID: AdvancedCurrencyBasicLbl, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: AdvancedCurrencyBasicLbl, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: AdvancedCurrencyOtherLbl, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: AdvancedCurrencyOtherLbl, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: AdvancedCurrencyBasicTbl, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: AdvancedCurrencyOtherTbl, Flag: TableRowHighlightFlag, Value: 1},
	)
}

// BuildAdvancedPowerOverviewUI 构建 Form 180 实力详细评定总览布局
func BuildAdvancedPowerOverviewUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, AdvancedPowerTitleLbl, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 24, 152, 18, FlagVisible, "当前称号：平民")
	widgetCount++
	WriteLabel(body, AdvancedPowerExplainBtn, NoNeighbor, NoNeighbor, NoNeighbor, advancedRel(AdvancedPowerTable), 172, 22, 52, 20, FlagButton, "说明")
	widgetCount++

	rows := make([]int8, 22)
	for i := range rows {
		rows[i] = 16
	}
	WriteTable(body, AdvancedPowerTable, NoNeighbor, NoNeighbor, advancedRel(AdvancedPowerExplainBtn), NoNeighbor, 14, 46, 212, int16(len(rows))*16, []int16{118, 94}, rows, FlagButton)
	widgetCount++

	WriteLabel(body, AdvancedSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, AdvancedSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, AdvancedFormBase, 1, FormWidth, FormHeight, advancedRel(AdvancedPowerTable), advancedRel(AdvancedSoftLeft), advancedRel(AdvancedSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// AdvancedPowerOverviewStylePacket 构造实力详细评定总览的标题左对齐与整行高亮样式包
func AdvancedPowerOverviewStylePacket() *protocol.Packet {
	return StyleFlagsPacket(
		AdvancedFormID,
		nil,
		nil,
		WidgetFlag{ID: AdvancedPowerTitleLbl, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: AdvancedPowerTitleLbl, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: AdvancedPowerTable, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: AdvancedPowerTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: AdvancedPowerTable, Flag: TableCellHighlightMask, Value: 0},
	)
}

// BuildAdvancedPowerExplainUI 构建 Form 180 实力说明布局
func BuildAdvancedPowerExplainUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteRichText(body, AdvancedPowerExplainIntro, 14, 24, 212, 34, FlagVisible, "*0阁下实力达到一定程度后可获得下列称号:")
	widgetCount++

	rows := make([]int8, 19)
	for i := range rows {
		rows[i] = 16
	}
	WriteTable(body, AdvancedPowerExplainTable, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 62, 212, int16(len(rows))*16, []int16{72, 140}, rows, FlagButton)
	widgetCount++

	WriteLabel(body, AdvancedSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, AdvancedSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, AdvancedFormBase, 1, FormWidth, FormHeight, advancedRel(AdvancedPowerExplainTable), advancedRel(AdvancedSoftLeft), advancedRel(AdvancedSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// AdvancedPowerExplainStylePacket 构造实力说明表格的无网格样式包
func AdvancedPowerExplainStylePacket() *protocol.Packet {
	return StyleFlagsPacket(
		AdvancedFormID,
		nil,
		nil,
		WidgetFlag{ID: AdvancedPowerExplainTable, Flag: TableNoGridFlag, Value: 1},
	)
}

// BuildAdvancedPowerDetailUI 构建 Form 180 实力单项细分明细子页布局
func BuildAdvancedPowerDetailUI(cols []int16, rowCount int, rowH int8) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte
	focus := NoNeighbor

	if rowH <= 0 {
		rowH = 18
	}
	totalY := int16(48)
	if rowCount > 0 {
		rows := make([]int8, rowCount)
		for i := range rows {
			rows[i] = rowH
		}
		tableH := int16(rowCount) * int16(rowH)
		WriteTable(body, AdvancedPowerDetailTable, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 26, 212, tableH, cols, rows, FlagButton)
		widgetCount++
		focus = advancedRel(AdvancedPowerDetailTable)
		totalY = 26 + tableH + 8
	}

	WriteLabel(body, AdvancedPowerDetailTotalLbl, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, totalY, 212, 18, FlagVisible, "本项总得分：  0")
	widgetCount++

	WriteLabel(body, AdvancedSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, AdvancedSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, AdvancedFormBase, 1, FormWidth, FormHeight, focus, advancedRel(AdvancedSoftLeft), advancedRel(AdvancedSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// AdvancedPowerDetailStylePacket 构造实力单项明细子页的无框左对齐与表格高亮样式包
func AdvancedPowerDetailStylePacket(hasTable bool) *protocol.Packet {
	flags := []WidgetFlag{
		{ID: AdvancedPowerDetailTotalLbl, Flag: PlainTextFlag, Value: 1},
		{ID: AdvancedPowerDetailTotalLbl, Flag: CenterAlignFlag, Value: 0},
	}
	if hasTable {
		flags = append(flags,
			WidgetFlag{ID: AdvancedPowerDetailTable, Flag: TableNoGridFlag, Value: 1},
			WidgetFlag{ID: AdvancedPowerDetailTable, Flag: TableRowHighlightFlag, Value: 1},
			WidgetFlag{ID: AdvancedPowerDetailTable, Flag: TableCellHighlightMask, Value: 0},
		)
	}
	return StyleFlagsPacket(AdvancedFormID, nil, nil, flags...)
}
