package ui

import (
	"bytes"

	"tw_wind/lib/protocol"
)

// Form 188 装备锻造与装备融合面板及控件编号
const (
	ForgeFormID   int32 = 188
	ForgeFormBase int32 = 188000

	ForgeBagGridTable   int32 = 188005
	ForgeUpperSlotTable int32 = 188006
	ForgeGemSlotTable   int32 = 188007
	ForgeSoftLeft       int32 = 188012
	ForgeSoftRight      int32 = 188013

	ForgeTitleLabel    int32 = 188031
	ForgeSilverLabel   int32 = 188036
	ForgeFuseMainLabel int32 = 188037
	ForgeFuseSacLabel  int32 = 188038

	ForgeBtnQuality   int32 = 188046
	ForgeBtnEnhance   int32 = 188047
	ForgeBtnAppraise  int32 = 188048
	ForgeBtnInspect   int32 = 188049
	ForgeBtnUnload    int32 = 188050
	ForgeBtnSocket    int32 = 188051
	ForgeBtnInlay     int32 = 188052
	ForgeBtnDowngrade int32 = 188053
	ForgeBtnFuse      int32 = 188054

	ForgeUpperPopupMenuSpec    = "升级@1_降级@7_提升品质@2_鉴定@3_开凹槽@4_查看@5_取下@6"
	ForgeBagPopupMenuSpec      = "放入@1_查看@2"
	ForgeGemPopupMenuSpec      = "镶嵌@1_查看@2_取下@3"
	ForgeFuseSlotPopupMenuSpec = "查看@1_取下@2"
	ForgeFuseBagPopupMenuSpec  = "设为主装@1_设为被融合@2_查看@3"
)

func forgeRel(id int32) int8 {
	return RelID(ForgeFormBase, id)
}

// IsForgeFormResource 判断资源编号是否属于装备锻造面板（Form 188）
func IsForgeFormResource(resourceID int32) bool {
	return resourceID == ForgeFormID || (resourceID >= ForgeFormBase && resourceID < ForgeFormBase+1000)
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

// BuildForgeFuseUI 构建 Form 188 装备融合界面布局（左槽主装备保留，右槽被融合装备消耗）
func BuildForgeFuseUI(bagRows int) []byte {
	bagRows = ClampBagRows(bagRows)
	maxRows := DefaultBagRows + MaxBagExpandCount

	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, ForgeFuseMainLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 22, 24, 96, 15, FlagVisible, "主装备(保留)")
	widgetCount++
	WriteLabel(body, ForgeFuseSacLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 126, 24, 96, 15, FlagVisible, "被融合(消耗)")
	widgetCount++

	WriteTable(body, ForgeUpperSlotTable, forgeRel(ForgeBtnInspect), forgeRel(ForgeBtnFuse), forgeRel(ForgeGemSlotTable), forgeRel(ForgeGemSlotTable), 60, 42, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++
	WriteTable(body, ForgeGemSlotTable, forgeRel(ForgeBtnUnload), forgeRel(ForgeBtnFuse), forgeRel(ForgeUpperSlotTable), forgeRel(ForgeUpperSlotTable), 160, 42, 20, 20, []int16{20}, []int8{20}, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeBtnFuse, forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBagGridTable), NoNeighbor, NoNeighbor, 68, 68, 104, 22, FlagButton, "装备融合")
	widgetCount++

	WriteLabel(body, ForgeSilverLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 96, 208, 15, FlagVisible, "银两：0")
	widgetCount++
	WriteLabel(body, ForgeTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 114, 208, 15, FlagVisible, "请放入主装备与被融合装备")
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
	gridY := int16(134)
	gridH := int16(bagRows) * int16(cellH)
	btnY := gridY + gridH + btnOffset
	WriteTable(body, ForgeBagGridTable, forgeRel(ForgeBtnFuse), forgeRel(ForgeBtnInspect), NoNeighbor, NoNeighbor, 30, gridY, 180, gridH, cols, rows, FlagButton)
	widgetCount++

	WriteLabel(body, ForgeBtnInspect, forgeRel(ForgeBagGridTable), forgeRel(ForgeUpperSlotTable), forgeRel(ForgeBtnUnload), forgeRel(ForgeBtnUnload), 17, btnY, 84, btnH, FlagButton, "查看属性")
	widgetCount++
	WriteLabel(body, ForgeBtnUnload, forgeRel(ForgeBagGridTable), forgeRel(ForgeGemSlotTable), forgeRel(ForgeBtnInspect), forgeRel(ForgeBtnInspect), 140, btnY, 84, btnH, FlagButton, "清空槽位")
	widgetCount++

	WriteLabel(body, ForgeSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, ForgeSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, ForgeFormBase, 1, FormWidth, FormHeight, forgeRel(ForgeBagGridTable), forgeRel(ForgeSoftLeft), forgeRel(ForgeSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// ForgeFusePlainFlagsPacket 构造装备融合界面的标签无框样式包
func ForgeFusePlainFlagsPacket() *protocol.Packet {
	return PlainFlagsPacket(ForgeFormID, ForgeFuseMainLabel, ForgeFuseSacLabel, ForgeSilverLabel, ForgeTitleLabel)
}
