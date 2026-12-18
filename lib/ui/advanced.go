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
	return resourceID == AdvancedFormID || (resourceID >= AdvancedFormBase && resourceID < AdvancedFormBase+1000)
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
