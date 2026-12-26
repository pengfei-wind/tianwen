package ui

import (
	"tw_wind/lib/protocol"
)

// 排行榜窗体（Form 246）及控件常量
const (
	PowerRankFormID       int32 = 246
	PowerRankFormBase     int32 = 246000
	PowerRankMenuResource int32 = 246000

	PowerRankMenuBtnPower  int32 = 246001
	PowerRankMenuBtnWealth int32 = 246002
	PowerRankPagePrev      int32 = 246003
	PowerRankPageNext      int32 = 246004

	PowerRankColName  int32 = 246010
	PowerRankColValue int32 = 246011
	PowerRankColSect  int32 = 246012
	PowerRankColLevel int32 = 246013

	PowerRankListTable  int32 = 246015
	PowerRankEmptyLabel int32 = 246016
	PowerRankSelfLabel  int32 = 246017

	PowerRankSoftLeft  int32 = 246097
	PowerRankSoftRight int32 = 246098

	PowerRankKindPower  = 0
	PowerRankKindWealth = 1

	PowerRankPageSize     = 7
	PowerRankTableCols    = 5
	PowerRankRowClickBase = 20

	PowerRankRowPopupMenuSpec = "查看资料@1_刷新排行@2"
	PowerRankActionInspect    = 1
	PowerRankActionRefresh    = 2

	AndroidMainMenuFormID  int32 = 372
	AndroidSubMenuFormID   int32 = 373
	AndroidThirdMenuFormID int32 = 374
)

// IsPowerRankFormResource 判断资源编号是否属于排行榜窗体（Form 246），避开同段寄售与跨服帮战入口
func IsPowerRankFormResource(resourceID int32) bool {
	return resourceID == PowerRankFormID || (resourceID >= PowerRankFormBase && resourceID < PowerRankFormBase+100)
}

// BuildPowerRankMenuUI 构建排行榜分类选择界面（Form 246），供玩家选择实力排行榜或财富排行榜
func BuildPowerRankMenuUI(focusBtnID int32) []byte {
	if focusBtnID != PowerRankMenuBtnPower && focusBtnID != PowerRankMenuBtnWealth {
		focusBtnID = PowerRankMenuBtnPower
	}
	b := NewFormBuilder(PowerRankFormBase)
	b.AddLabel(PowerRankMenuBtnPower, NoNeighbor, NoNeighbor, NoNeighbor, b.Rel(PowerRankMenuBtnWealth), 45, 84, 150, 28, FlagButton, "实力排行榜")
	b.AddLabel(PowerRankMenuBtnWealth, NoNeighbor, NoNeighbor, b.Rel(PowerRankMenuBtnPower), NoNeighbor, 45, 128, 150, 28, FlagButton, "财富排行榜")
	b.AddSoftKeys(PowerRankSoftLeft, PowerRankSoftRight)
	return b.Build(focusBtnID, PowerRankSoftLeft, PowerRankSoftRight)
}

// PowerRankMenuStyleFlagsPacket 构造排行榜分类选择界面按钮居中对齐样式包
func PowerRankMenuStyleFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		PowerRankFormID,
		nil,
		nil,
		WidgetFlag{ID: PowerRankMenuBtnPower, Flag: CenterAlignFlag, Value: 1},
		WidgetFlag{ID: PowerRankMenuBtnWealth, Flag: CenterAlignFlag, Value: 1},
	)
}

// BuildPowerRankListUI 构建实力总排行与财富排行列表界面（Form 246）布局
func BuildPowerRankListUI(kind, rowCount int) []byte {
	b := NewFormBuilder(PowerRankFormBase)
	b.AddLabel(PowerRankSelfLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 12, 28, 216, 18, FlagVisible, "")

	var cols []int16
	if kind == PowerRankKindWealth {
		cols = []int16{20, 56, 78, 36, 34}
		b.AddLabel(PowerRankColName, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 28, 52, 56, 16, FlagVisible, "姓名")
		b.AddLabel(PowerRankColValue, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 84, 52, 78, 16, FlagVisible, "财富")
		b.AddLabel(PowerRankColSect, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 162, 52, 36, 16, FlagVisible, "门派")
		b.AddLabel(PowerRankColLevel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 198, 52, 34, 16, FlagVisible, "等级")
	} else {
		cols = []int16{22, 68, 64, 34, 36}
		b.AddLabel(PowerRankColName, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 30, 52, 68, 16, FlagVisible, "名称")
		b.AddLabel(PowerRankColValue, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 98, 52, 64, 16, FlagVisible, "实力")
		b.AddLabel(PowerRankColSect, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 162, 52, 34, 16, FlagVisible, "门派")
		b.AddLabel(PowerRankColLevel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 196, 52, 36, 16, FlagVisible, "等级")
	}

	focusID := PowerRankSoftRight
	if rowCount > 0 {
		if rowCount > PowerRankPageSize {
			rowCount = PowerRankPageSize
		}
		rows := make([]int8, rowCount)
		for i := range rows {
			rows[i] = 24
		}
		b.AddTable(PowerRankListTable, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 8, 74, 224, int16(rowCount)*24, cols, rows, FlagButton)
		focusID = PowerRankListTable
	} else {
		b.AddLabel(PowerRankEmptyLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 20, 130, 200, 24, FlagVisible, "暂无排行数据")
	}

	b.AddSoftKeys(PowerRankSoftLeft, PowerRankSoftRight)
	return b.Build(focusID, PowerRankSoftLeft, PowerRankSoftRight)
}

// PowerRankListStyleFlagsPacket 构造排行榜列表页自排文字、表头无框与整行高亮样式包
func PowerRankListStyleFlagsPacket(hasRows bool) *protocol.Packet {
	flags := []WidgetFlag{
		{ID: PowerRankSelfLabel, Flag: PlainTextFlag, Value: 1},
		{ID: PowerRankSelfLabel, Flag: CenterAlignFlag, Value: 0},
		{ID: PowerRankColName, Flag: PlainTextFlag, Value: 1},
		{ID: PowerRankColName, Flag: CenterAlignFlag, Value: 0},
		{ID: PowerRankColValue, Flag: PlainTextFlag, Value: 1},
		{ID: PowerRankColValue, Flag: CenterAlignFlag, Value: 0},
		{ID: PowerRankColSect, Flag: PlainTextFlag, Value: 1},
		{ID: PowerRankColSect, Flag: CenterAlignFlag, Value: 0},
		{ID: PowerRankColLevel, Flag: PlainTextFlag, Value: 1},
		{ID: PowerRankColLevel, Flag: CenterAlignFlag, Value: 0},
	}
	if hasRows {
		flags = append(flags,
			WidgetFlag{ID: PowerRankListTable, Flag: TableRowHighlightFlag, Value: 1},
			WidgetFlag{ID: PowerRankListTable, Flag: TableCellHighlightMask, Value: 0},
		)
	} else {
		flags = append(flags,
			WidgetFlag{ID: PowerRankEmptyLabel, Flag: PlainTextFlag, Value: 1},
			WidgetFlag{ID: PowerRankEmptyLabel, Flag: CenterAlignFlag, Value: 1},
		)
	}
	return StyleFlagsPacket(PowerRankFormID, nil, nil, flags...)
}

// DynamicMenuPacket 构造动态主菜单注入协议包（OpCode 1612）
func DynamicMenuPacket(menuSpec, subSpec string) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpDynamicMenu)
	pkt.AddShort(1)
	pkt.AddString(menuSpec)
	pkt.AddString(subSpec)
	return pkt
}

// LineSyncPacket 构造当前分线编号同步协议包（OpCode 1702 SubCmd 2）
func LineSyncPacket(lineIndex int8) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpLineSync)
	pkt.AddShort(2)
	pkt.AddByte(lineIndex)
	return pkt
}
