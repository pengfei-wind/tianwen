package ui

import (
	"bytes"

	"tw_wind/lib/protocol"
)

// Form 201 装备镶嵌面板与控件编号，几何尺寸与原版 17.ui 保持一致
const (
	EquipSocketFormID   int32 = 201
	EquipSocketFormBase int32 = 201000

	EquipSocketIconTable     int32 = 201001
	EquipSocketTitleRichText int32 = 201002
	EquipSocketSlotsTable    int32 = 201003
	EquipSocketSoftLeft      int32 = 201004
	EquipSocketSoftRight     int32 = 201005

	EquipSocketUnlockedMenuIndex = 0
	EquipSocketLockedMenuIndex   = 1

	EquipSocketEmptyIconID  int32 = 5610000
	EquipSocketLockedIconID int32 = 6000000
	EquipSocketTableCols          = 2

	// EquipSocketNativeTableFlag 对应客户端 at.java 为 17003 设置的标志（禁用列切换、隐藏网格线、整行高亮）
	EquipSocketNativeTableFlag int32 = 0x20000 | TableNoGridFlag | 4

	EquipSocketUnlockedPopupMenuSpec = "镶嵌@1_摘除@2"
	EquipSocketLockedPopupMenuSpec   = "开启@3"
)

func equipSocketRel(id int32) int8 {
	return RelID(EquipSocketFormBase, id)
}

// IsEquipSocketFormResource 判断资源编号是否属于装备镶嵌面板（Form 201）
func IsEquipSocketFormResource(resourceID int32) bool {
	return IsFormResource(resourceID, EquipSocketFormID, EquipSocketFormBase)
}

func writeChainedRichText(buf *bytes.Buffer, id int32, x, y, w, h int16, chainExtra int32, flags byte) {
	WriteI32(buf, id)
	_ = buf.WriteByte(WidgetRichText)
	WriteGeometry(buf, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, x, y, w, h, 0, chainExtra, -1, flags)
	WriteJavaUTF(buf, "")
}

func writeChainedTable(buf *bytes.Buffer, id int32, x, y, w, h int16, cols []int16, rows []int8, chainExtra int32, flags byte) {
	WriteI32(buf, id)
	_ = buf.WriteByte(WidgetTable)
	WriteGeometry(buf, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, x, y, w, h, 0, chainExtra, -1, flags)
	_ = buf.WriteByte(byte(len(cols)))
	for _, col := range cols {
		WriteI16(buf, col)
	}
	_ = buf.WriteByte(byte(len(rows)))
	for _, row := range rows {
		_ = buf.WriteByte(byte(row))
	}
	_ = buf.WriteByte(1)
	_ = buf.WriteByte(0)
}

// BuildEquipSocketUI 构建与原版 17.ui 一致的装备镶嵌面板布局，包含装备图标、名称富文本、凹槽列表与左右软键
func BuildEquipSocketUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	writeChainedTable(body, EquipSocketIconTable, 20, 40, 16, 16, []int16{16}, []int8{16}, EquipSocketTitleRichText*100+2, FlagVisible)
	widgetCount++

	writeChainedRichText(body, EquipSocketTitleRichText, 20, 65, 200, 31, EquipSocketSlotsTable*100+3, FlagVisible)
	widgetCount++

	writeChainedTable(body, EquipSocketSlotsTable, 20, 99, 200, 24, []int16{20, 180}, []int8{24}, -1, FlagVisible)
	widgetCount++

	WriteLabel(body, EquipSocketSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, EquipSocketSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, EquipSocketFormBase, 1, FormWidth, FormHeight, equipSocketRel(EquipSocketSlotsTable), equipSocketRel(EquipSocketSoftLeft), equipSocketRel(EquipSocketSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// EquipSocketStyleFlagsPacket 为凹槽列表应用与原生 17003 相同的整行高亮、无网格线及禁用列切换标志
func EquipSocketStyleFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		EquipSocketFormID,
		nil,
		nil,
		WidgetFlag{ID: EquipSocketSlotsTable, Flag: EquipSocketNativeTableFlag, Value: 1},
		WidgetFlag{ID: EquipSocketSlotsTable, Flag: TableCellHighlightMask, Value: 0},
	)
}

// EquipSocketOpenBagPickerPacket 构造 OpUIForm SubCmd 8 指令，通知客户端在 Form 201 之上弹出原生 Form 93 选石窗
func EquipSocketOpenBagPickerPacket() *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(8)
	pkt.AddInt(EquipSocketSlotsTable)
	return pkt
}
