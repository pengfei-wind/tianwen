package ui

import (
	"bytes"

	"tw_wind/lib/protocol"
)

// Form 191 赠送物品背包面板及控件编号
const (
	GiftFormID       int32 = 191
	GiftFormBase     int32 = 191000
	GiftTargetLabel  int32 = 191001
	GiftTabMainBag   int32 = 191002
	GiftTabMatBag    int32 = 191003
	GiftBagGridTable int32 = 191005
	GiftSoftLeft     int32 = 191012
	GiftSoftRight    int32 = 191013

	GiftBagPopupMenuSpec = "查看@1_赠送@2_丢弃@3"
)

func giftRel(id int32) int8 {
	return RelID(GiftFormBase, id)
}

// IsGiftFormResource 判断资源编号是否属于赠送背包界面（Form 191）
func IsGiftFormResource(resourceID int32) bool {
	return resourceID == GiftFormID || (resourceID >= GiftFormBase && resourceID < GiftFormBase+1000)
}

// BuildGiftBagUI 构建 Form 191 赠送背包布局
func BuildGiftBagUI(bagRows int) []byte {
	bagRows = ClampBagRows(bagRows)

	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, GiftTargetLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 28, 212, 16, FlagVisible, "赠送对象:")
	widgetCount++

	WriteLabel(body, GiftTabMainBag, NoNeighbor, giftRel(GiftBagGridTable), NoNeighbor, giftRel(GiftTabMatBag), 30, 48, 48, 20, FlagButton, "背包")
	widgetCount++
	WriteLabel(body, GiftTabMatBag, NoNeighbor, giftRel(GiftBagGridTable), giftRel(GiftTabMainBag), NoNeighbor, 80, 48, 48, 20, FlagButton, "材料")
	widgetCount++

	cols := make([]int16, BagGridCols)
	for i := range cols {
		cols[i] = 20
	}
	rows := make([]int8, bagRows)
	for i := range rows {
		rows[i] = 20
	}
	gridY := int16(72)
	gridH := int16(bagRows) * 20
	WriteTable(body, GiftBagGridTable, giftRel(GiftTabMainBag), giftRel(GiftSoftRight), NoNeighbor, NoNeighbor, 30, gridY, 180, gridH, cols, rows, FlagButton)
	widgetCount++

	WriteLabel(body, GiftSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, GiftSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, GiftFormBase, 1, FormWidth, FormHeight, giftRel(GiftBagGridTable), giftRel(GiftSoftLeft), giftRel(GiftSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// GiftPlainFlagsPacket 构造赠送界面的标签无框样式包
func GiftPlainFlagsPacket() *protocol.Packet {
	return PlainFlagsPacket(GiftFormID, GiftTargetLabel)
}
