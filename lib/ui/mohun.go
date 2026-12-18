package ui

import (
	"bytes"
	"fmt"

	"tw_wind/lib/protocol"
)

// 魔魂窗体（Form 360）、猎魔入口（Form 361）及控件常量
const (
	MohunFormID       int32 = 360
	MohunFormBase     int32 = 360000
	MohunMenuResource int32 = 360000
	LiemoFormID       int32 = 361
	LiemoMenuResource int32 = 361000

	MohunTabPlayer    int32 = 360001
	MohunTabPet       int32 = 360002
	MohunAvatarWidget int32 = 360007
	MohunEquipTable   int32 = 360008
	MohunBagTable     int32 = 360009

	MohunBtnExpand          int32 = 360011
	MohunBtnSellAll         int32 = 360012
	MohunBtnExchange        int32 = 360013
	MohunBtnHunt            int32 = 360014
	MohunBtnSort            int32 = 360015
	MohunInspectTabMohun    int32 = 360016
	MohunInspectTabTalisman int32 = 360017

	MohunSubBody int32 = 360030

	MohunHuntNpc1            int32 = 360041
	MohunHuntNpc2            int32 = 360042
	MohunHuntNpc3            int32 = 360043
	MohunHuntNpc4            int32 = 360044
	MohunHuntCost1           int32 = 360045
	MohunHuntCost2           int32 = 360046
	MohunHuntCost3           int32 = 360047
	MohunHuntCost4           int32 = 360048
	MohunHuntTongBaoLabel    int32 = 360049
	MohunHuntTable           int32 = 360050
	MohunHuntBtnOnce         int32 = 360051
	MohunHuntBtnTen          int32 = 360052
	MohunHuntBtnExtract      int32 = 360053
	MohunHuntBtnSellAll      int32 = 360054
	MohunHuntBtnMohun        int32 = 360055
	MohunHuntDesc            int32 = 360056
	MohunHuntCoin1           int32 = 360071
	MohunHuntCoin2           int32 = 360072
	MohunHuntCoin3           int32 = 360073
	MohunHuntCoin4           int32 = 360074
	MohunHuntConfirmDialogID int32 = 360900

	MohunTongBaoIconRes   int32 = 5311616
	MohunTongBaoIconFrame byte  = 6

	MohunSoftLeft  int32 = 360097
	MohunSoftRight int32 = 360098

	MohunExColName  int32 = 360060
	MohunExTable    int32 = 360061
	MohunExColAttr  int32 = 360062
	MohunExColCost  int32 = 360063
	MohunExPagePrev int32 = 360003
	MohunExPageNext int32 = 360004

	MohunBagCols     = 8
	MohunHuntBagRows = 3
	MohunExTableCols = 4
	MohunExPageSize  = 8
	MohunExRowStartY = int16(48)
	MohunExRowHeight = int16(24)
	MohunExTableX    = int16(8)
	MohunExTableW    = int16(224)

	MohunTabPlayerIdx          = 0
	MohunTabPetIdx             = 1
	MohunInspectTabMohunIdx    = 0
	MohunInspectTabTalismanIdx = 1

	MohunBagPopupMenuSpec      = "查看@3_装备@1_升级@2_卖出@4"
	MohunEquipPopupMenuSpec    = "查看@3_卸下@1_升级@2_卖出@4"
	MohunHuntPopupMenuSpec     = "查看@3_提取@1_卖出@4"
	MohunExchangePopupMenuSpec = "查看@1_买入@2"
)

func mohunRel(id int32) int8 {
	return RelID(MohunFormBase, id)
}

// IsMohunFormResource 判断资源编号是否属于魔魂或猎魔窗体（Form 360 / 361）
func IsMohunFormResource(resourceID int32) bool {
	return resourceID == MohunFormID || resourceID == LiemoFormID || (resourceID >= MohunFormBase && resourceID < MohunFormBase+1000)
}

func writeMohunAvatarAndEquipSection(body *bytes.Buffer, widgetCount *byte, avatarY, equipY int16, equipLeftNB, equipRightNB, equipUpNB, equipDownNB int8) {
	WriteLabel(body, MohunAvatarWidget, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 28, avatarY, 64, 58, FlagVisible, "")
	*widgetCount++

	equipCols := []int16{22, 22, 22}
	equipRows := []int8{22, 22}
	WriteTable(body, MohunEquipTable, equipLeftNB, equipRightNB, equipUpNB, equipDownNB, 140, equipY, 66, 44, equipCols, equipRows, FlagButton)
	*widgetCount++
}

func writeMohunUpperSection(body *bytes.Buffer, widgetCount *byte, tabY int16, upNB int8, equipDownNB int8) {
	WriteLabel(body, MohunTabPlayer, NoNeighbor, mohunRel(MohunTabPet), upNB, mohunRel(MohunEquipTable), 26, tabY, 78, 22, FlagButton, "人物")
	*widgetCount++
	WriteLabel(body, MohunTabPet, mohunRel(MohunTabPlayer), NoNeighbor, upNB, mohunRel(MohunEquipTable), 136, tabY, 78, 22, FlagButton, "宠物")
	*widgetCount++

	writeMohunAvatarAndEquipSection(body, widgetCount, tabY+26, tabY+32, mohunRel(MohunTabPlayer), equipDownNB, mohunRel(MohunTabPet), equipDownNB)
}

// BuildMohunMainUI 构建魔魂主界面（Form 360）二进制布局
func BuildMohunMainUI(bagRows int, activeTab int) []byte {
	if bagRows < 1 {
		bagRows = 1
	}
	if bagRows > 3 {
		bagRows = 3
	}

	body := new(bytes.Buffer)
	var widgetCount byte

	writeMohunUpperSection(body, &widgetCount, 26, NoNeighbor, mohunRel(MohunBagTable))

	bagCols := make([]int16, MohunBagCols)
	for i := range bagCols {
		bagCols[i] = 24
	}
	bagRowHeights := make([]int8, bagRows)
	for i := range bagRowHeights {
		bagRowHeights[i] = 22
	}
	bagHeight := int16(bagRows * 22)
	btnStartY := int16(128) + bagHeight

	WriteTable(body, MohunBagTable, mohunRel(MohunEquipTable), mohunRel(MohunBtnExpand), mohunRel(MohunEquipTable), mohunRel(MohunBtnExpand), 24, 118, 192, bagHeight, bagCols, bagRowHeights, FlagButton)
	widgetCount++

	WriteLabel(body, MohunBtnExpand, NoNeighbor, mohunRel(MohunBtnSellAll), mohunRel(MohunBagTable), mohunRel(MohunBtnExchange), 26, btnStartY, 84, 24, FlagButton, "背包扩容")
	widgetCount++
	WriteLabel(body, MohunBtnSellAll, mohunRel(MohunBtnExpand), NoNeighbor, mohunRel(MohunBagTable), mohunRel(MohunBtnHunt), 130, btnStartY, 84, 24, FlagButton, "全部卖出")
	widgetCount++
	WriteLabel(body, MohunBtnExchange, NoNeighbor, mohunRel(MohunBtnHunt), mohunRel(MohunBtnExpand), mohunRel(MohunBtnSort), 26, btnStartY+28, 84, 24, FlagButton, "碎片兑换")
	widgetCount++
	WriteLabel(body, MohunBtnHunt, mohunRel(MohunBtnExchange), NoNeighbor, mohunRel(MohunBtnSellAll), mohunRel(MohunBtnSort), 130, btnStartY+28, 84, 24, FlagButton, "猎魔")
	widgetCount++
	WriteLabel(body, MohunBtnSort, NoNeighbor, mohunRel(MohunBtnHunt), mohunRel(MohunBtnExchange), NoNeighbor, 26, btnStartY+56, 84, 24, FlagButton, "整理")
	widgetCount++

	WriteLabel(body, MohunSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, MohunSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	focus := mohunRel(MohunTabPlayer)
	if activeTab == MohunTabPetIdx {
		focus = mohunRel(MohunTabPet)
	}
	WriteFormHeader(out, MohunFormBase, 1, FormWidth, FormHeight, focus, mohunRel(MohunSoftLeft), mohunRel(MohunSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// BuildMohunInspectUI 构建查看他人法宝魔魂界面（Form 360）
func BuildMohunInspectUI(inspectSubTab int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	tabDown := mohunRel(MohunEquipTable)
	if inspectSubTab == MohunInspectTabTalismanIdx {
		tabDown = mohunRel(MohunSubBody)
	}
	WriteLabel(body, MohunInspectTabMohun, NoNeighbor, mohunRel(MohunInspectTabTalisman), NoNeighbor, tabDown, 26, 26, 78, 22, FlagButton, "魔魂")
	widgetCount++
	WriteLabel(body, MohunInspectTabTalisman, mohunRel(MohunInspectTabMohun), NoNeighbor, NoNeighbor, tabDown, 136, 26, 78, 22, FlagButton, "法宝")
	widgetCount++

	var focus int8
	if inspectSubTab == MohunInspectTabTalismanIdx {
		WriteRichText(body, MohunSubBody, 16, 56, 208, 228, FlagVisible, "")
		widgetCount++
		focus = mohunRel(MohunInspectTabTalisman)
	} else {
		writeMohunAvatarAndEquipSection(body, &widgetCount, 52, 58, NoNeighbor, NoNeighbor, mohunRel(MohunInspectTabMohun), NoNeighbor)
		focus = mohunRel(MohunEquipTable)
	}

	WriteLabel(body, MohunSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, MohunSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, MohunFormBase, 1, FormWidth, FormHeight, focus, mohunRel(MohunSoftLeft), mohunRel(MohunSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// BuildMohunSubPageUI 构建魔魂属性详情页（Form 360）
func BuildMohunSubPageUI(bodyText string) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteRichText(body, MohunSubBody, 16, 28, 208, 232, FlagVisible, bodyText)
	widgetCount++

	WriteLabel(body, MohunSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, MohunSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, MohunFormBase, 1, FormWidth, FormHeight, mohunRel(MohunSubBody), mohunRel(MohunSoftLeft), mohunRel(MohunSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// BuildMohunExchangeUI 构建碎片兑换列表界面（Form 360）
func BuildMohunExchangeUI(rowCount int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, MohunExColName, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 28, 26, 68, 18, FlagVisible, "名称")
	widgetCount++
	WriteLabel(body, MohunExColAttr, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 96, 26, 68, 18, FlagVisible, "属性")
	widgetCount++
	WriteLabel(body, MohunExColCost, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 170, 26, 44, 18, FlagVisible, "碎片")
	widgetCount++

	focus := int8(0)
	if rowCount > 0 {
		rowHeights := make([]int8, rowCount)
		for i := range rowHeights {
			rowHeights[i] = int8(MohunExRowHeight)
		}
		WriteTable(body, MohunExTable, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, MohunExTableX, MohunExRowStartY, MohunExTableW, int16(rowCount)*MohunExRowHeight, []int16{26, 72, 76, 50}, rowHeights, FlagButton)
		widgetCount++
		focus = mohunRel(MohunExTable)
	}

	WriteLabel(body, MohunSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, MohunSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, MohunFormBase, 1, FormWidth, FormHeight, focus, mohunRel(MohunSoftLeft), mohunRel(MohunSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// MohunExchangeFlagsPacket 构造碎片兑换列表表头无框与整行高亮样式包
func MohunExchangeFlagsPacket(hasTable bool) *protocol.Packet {
	flags := []WidgetFlag{
		{ID: MohunExColName, Flag: PlainTextFlag, Value: 1},
		{ID: MohunExColAttr, Flag: PlainTextFlag, Value: 1},
		{ID: MohunExColCost, Flag: PlainTextFlag, Value: 1},
	}
	if hasTable {
		flags = append(flags,
			WidgetFlag{ID: MohunExTable, Flag: TableRowHighlightFlag, Value: 1},
			WidgetFlag{ID: MohunExTable, Flag: TableCellHighlightMask, Value: 0},
		)
	}
	return StyleFlagsPacket(MohunFormID, nil, nil, flags...)
}

// BuildMohunHuntUI 构建猎魔界面（Form 360）
func BuildMohunHuntUI(portraitIDs [4]int32, tierCosts [4]int32) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	npcIDs := [4]int32{MohunHuntNpc1, MohunHuntNpc2, MohunHuntNpc3, MohunHuntNpc4}
	npcXs := [4]int16{24, 76, 128, 180}
	downNBs := [4]int8{
		mohunRel(MohunHuntBtnExtract),
		mohunRel(MohunHuntBtnExtract),
		mohunRel(MohunHuntBtnSellAll),
		mohunRel(MohunHuntBtnSellAll),
	}
	for i := 0; i < 4; i++ {
		leftNB := NoNeighbor
		if i > 0 {
			leftNB = mohunRel(npcIDs[i-1])
		}
		rightNB := NoNeighbor
		if i < 3 {
			rightNB = mohunRel(npcIDs[i+1])
		}
		WriteIconButton(body, npcIDs[i], leftNB, rightNB, NoNeighbor, downNBs[i], npcXs[i], 22, 32, 32, FlagButton, portraitIDs[i], 0)
		widgetCount++
	}

	costIDs := [4]int32{MohunHuntCost1, MohunHuntCost2, MohunHuntCost3, MohunHuntCost4}
	coinIDs := [4]int32{MohunHuntCoin1, MohunHuntCoin2, MohunHuntCoin3, MohunHuntCoin4}
	costXs := [4]int16{21, 73, 125, 177}
	coinXs := [4]int16{43, 95, 147, 199}
	for i := 0; i < 4; i++ {
		WriteLabel(body, costIDs[i], NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, costXs[i], 58, 22, 16, FlagVisible, fmt.Sprintf("%d", tierCosts[i]))
		widgetCount++
		WriteIconButton(body, coinIDs[i], NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, coinXs[i], 58, 16, 16, FlagVisible, MohunTongBaoIconRes, MohunTongBaoIconFrame)
		widgetCount++
	}

	WriteLabel(body, MohunHuntTongBaoLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 24, 76, 192, 16, FlagVisible, "当前通宝：0")
	widgetCount++

	WriteLabel(body, MohunHuntBtnExtract, NoNeighbor, mohunRel(MohunHuntBtnSellAll), mohunRel(MohunHuntNpc1), mohunRel(MohunHuntBtnMohun), 24, 94, 94, 22, FlagButton, "一键拾取")
	widgetCount++
	WriteLabel(body, MohunHuntBtnSellAll, mohunRel(MohunHuntBtnExtract), NoNeighbor, mohunRel(MohunHuntNpc4), mohunRel(MohunHuntBtnTen), 122, 94, 94, 22, FlagButton, "一键卖出")
	widgetCount++
	WriteLabel(body, MohunHuntBtnMohun, NoNeighbor, mohunRel(MohunHuntBtnTen), mohunRel(MohunHuntBtnExtract), mohunRel(MohunHuntTable), 24, 119, 94, 22, FlagButton, "魔魂")
	widgetCount++
	WriteLabel(body, MohunHuntBtnTen, mohunRel(MohunHuntBtnMohun), NoNeighbor, mohunRel(MohunHuntBtnSellAll), mohunRel(MohunHuntTable), 122, 119, 94, 22, FlagButton, "一键猎魔")
	widgetCount++

	bagCols := make([]int16, MohunBagCols)
	for i := range bagCols {
		bagCols[i] = 24
	}
	bagRowHeights := make([]int8, MohunHuntBagRows)
	for i := range bagRowHeights {
		bagRowHeights[i] = 22
	}
	bagHeight := int16(MohunHuntBagRows * 22)

	WriteTable(body, MohunHuntTable, NoNeighbor, NoNeighbor, mohunRel(MohunHuntBtnMohun), NoNeighbor, 24, 145, 192, bagHeight, bagCols, bagRowHeights, FlagButton)
	widgetCount++

	WriteRichText(body, MohunHuntDesc, 24, 216, 192, 68, FlagVisible, "*0说明：每级猎魔消耗不同的通宝，等级越高有几率获得更好的魔魂。")
	widgetCount++

	WriteLabel(body, MohunSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, MohunSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, MohunFormBase, 1, FormWidth, FormHeight, mohunRel(MohunHuntNpc1), mohunRel(MohunSoftLeft), mohunRel(MohunSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// MohunHuntFlagsPacket 构造猎魔界面头像、花费与通宝文字无框样式包
func MohunHuntFlagsPacket() *protocol.Packet {
	plainIDs := []int32{
		MohunHuntNpc1, MohunHuntNpc2, MohunHuntNpc3, MohunHuntNpc4,
		MohunHuntCost1, MohunHuntCost2, MohunHuntCost3, MohunHuntCost4,
		MohunHuntCoin1, MohunHuntCoin2, MohunHuntCoin3, MohunHuntCoin4,
		MohunHuntTongBaoLabel,
	}
	flags := make([]WidgetFlag, 0, len(plainIDs)+1)
	for _, id := range plainIDs {
		flags = append(flags, WidgetFlag{ID: id, Flag: PlainTextFlag, Value: 1})
	}
	flags = append(flags, WidgetFlag{ID: MohunHuntTongBaoLabel, Flag: CenterAlignFlag, Value: 0})
	return StyleFlagsPacket(MohunFormID, nil, nil, flags...)
}

// MohunMainFlagsPacket 构造魔魂主界面人物头像无框样式包
func MohunMainFlagsPacket(_ int) *protocol.Packet {
	return PlainFlagsPacket(MohunFormID, MohunAvatarWidget)
}

// MohunInspectFlagsPacket 构造查看他人法宝魔魂子页签的样式包
func MohunInspectFlagsPacket(inspectSubTab int) *protocol.Packet {
	if inspectSubTab != MohunInspectTabTalismanIdx {
		return MohunMainFlagsPacket(MohunTabPlayerIdx)
	}
	return StyleFlagsPacket(MohunFormID, nil, nil)
}
