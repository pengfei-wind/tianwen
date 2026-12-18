package ui

import (
	"bytes"
	"fmt"

	"tw_wind/lib/protocol"
)

// Form 377 批量加点窗体及控件编号
const (
	BulkAllocFormID      int32 = 377
	BulkAllocFormBase    int32 = 377000
	BulkAllocInfoLabel   int32 = 377001
	BulkAllocStrLabel    int32 = 377002
	BulkAllocDefLabel    int32 = 377003
	BulkAllocVitLabel    int32 = 377004
	BulkAllocIntLabel    int32 = 377005
	BulkAllocAgiLabel    int32 = 377006
	BulkAllocHintLabel   int32 = 377007
	BulkAllocStrInput    int32 = 377011
	BulkAllocDefInput    int32 = 377012
	BulkAllocVitInput    int32 = 377013
	BulkAllocIntInput    int32 = 377014
	BulkAllocAgiInput    int32 = 377015
	BulkAllocSoftLeft    int32 = 377016
	BulkAllocSoftRight   int32 = 377017
	BulkAllocClearBtn    int32 = 377018
	BulkAllocActionTable int32 = 377060

	BulkAllocActionConfirm int32 = 1
	BulkAllocActionClear   int32 = 2

	bulkAllocButtonTableFlag int32 = 1
	bulkAllocWidgetCount     byte  = 16
	bulkAllocNumericMode     byte  = 8
)

var bulkAllocStatLabels = [5]struct {
	widgetID int32
	title    string
}{
	{widgetID: BulkAllocStrLabel, title: "力量"},
	{widgetID: BulkAllocDefLabel, title: "防御"},
	{widgetID: BulkAllocVitLabel, title: "体力"},
	{widgetID: BulkAllocIntLabel, title: "智力"},
	{widgetID: BulkAllocAgiLabel, title: "敏捷"},
}

func bulkAllocRel(id int32) int8 {
	return RelID(BulkAllocFormBase, id)
}

// IsBulkAllocFormResource 判断资源编号是否属于批量加点窗体（Form 377）
func IsBulkAllocFormResource(resourceID int32) bool {
	return resourceID == BulkAllocFormID || (resourceID >= BulkAllocFormBase && resourceID < BulkAllocFormBase+1000)
}

// BuildBulkAllocUI 构建 Form 377 批量加点界面布局
func BuildBulkAllocUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, BulkAllocInfoLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 28, 212, 18, FlagVisible, "剩余潜能点数：0")
	widgetCount++

	rowYs := [5]int16{54, 82, 110, 138, 166}
	for i := 0; i < 5; i++ {
		labelID := bulkAllocStatLabels[i].widgetID
		inputID := BulkAllocStrInput + int32(i)
		upID := BulkAllocActionTable
		if i > 0 {
			upID = inputID - 1
		}
		downID := BulkAllocActionTable
		if i < 4 {
			downID = inputID + 1
		}

		WriteLabel(body, labelID, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, rowYs[i]+2, 116, 18, FlagVisible, bulkAllocStatLabels[i].title)
		widgetCount++
		WriteTextBox(body, inputID, NoNeighbor, NoNeighbor, bulkAllocRel(upID), bulkAllocRel(downID), 134, rowYs[i], 88, 22, FlagButton, 5, bulkAllocNumericMode)
		widgetCount++
	}

	WriteLabel(body, BulkAllocHintLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 198, 212, 18, FlagVisible, "数字键或确定输入，点确认加点生效")
	widgetCount++

	WriteTable(body, BulkAllocActionTable, NoNeighbor, bulkAllocRel(BulkAllocClearBtn), bulkAllocRel(BulkAllocAgiInput), bulkAllocRel(BulkAllocStrInput), 24, 224, 88, 24, []int16{88}, []int8{24}, FlagButton)
	widgetCount++
	WriteLabel(body, BulkAllocClearBtn, bulkAllocRel(BulkAllocActionTable), NoNeighbor, bulkAllocRel(BulkAllocAgiInput), bulkAllocRel(BulkAllocStrInput), 128, 224, 88, 24, FlagButton, "清空重填")
	widgetCount++

	WriteLabel(body, BulkAllocSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, BulkAllocSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	if widgetCount != bulkAllocWidgetCount {
		panic(fmt.Sprintf("unexpected bulk alloc widget count: %d", widgetCount))
	}

	out := new(bytes.Buffer)
	WriteFormHeader(out, BulkAllocFormBase, 1, FormWidth, FormHeight, bulkAllocRel(BulkAllocStrInput), bulkAllocRel(BulkAllocSoftLeft), bulkAllocRel(BulkAllocSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// BulkAllocPlainFlagsPacket 构造批量加点界面文本无框与按钮对齐样式包
func BulkAllocPlainFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		BulkAllocFormID,
		nil,
		nil,
		WidgetFlag{ID: BulkAllocInfoLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: BulkAllocStrLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: BulkAllocDefLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: BulkAllocVitLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: BulkAllocIntLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: BulkAllocAgiLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: BulkAllocHintLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: BulkAllocActionTable, Flag: bulkAllocButtonTableFlag, Value: 1},
		WidgetFlag{ID: BulkAllocActionTable, Flag: CenterAlignFlag, Value: 1},
		WidgetFlag{ID: BulkAllocClearBtn, Flag: CenterAlignFlag, Value: 1},
	)
}
