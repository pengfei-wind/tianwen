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

	PowerRankTabPower       int32 = 246020
	PowerRankTabLevel       int32 = 246021
	PowerRankTabAchievement int32 = 246022
	PowerRankTabPet         int32 = 246023
	PowerRankTabMount       int32 = 246024
	PowerRankTabGuild       int32 = 246025
	PowerRankTabWealth      int32 = 246026
	PowerRankTabFabao       int32 = 246027
	PowerRankMenuTable      int32 = 246028

	PowerRankSoftLeft  int32 = 246097
	PowerRankSoftRight int32 = 246098

	PowerRankTabIdxPower       = 0
	PowerRankTabIdxLevel       = 1
	PowerRankTabIdxAchievement = 2
	PowerRankTabIdxPet         = 3
	PowerRankTabIdxMount       = 4
	PowerRankTabIdxGuild       = 5
	PowerRankTabIdxWealth      = 6
	PowerRankTabIdxFabao       = 7

	// 实力类榜单
	PowerRankKindPower        = 0
	PowerRankKindWealth       = 1
	PowerRankKindSectPower    = 10
	PowerRankKindRacePower    = 11
	PowerRankKindPower1To39   = 12
	PowerRankKindPower40To59  = 13
	PowerRankKindPower60To79  = 14
	PowerRankKindPower80To100 = 15
	PowerRankKindPower101Plus = 16

	// 等级类榜单
	PowerRankKindLevel     = 20
	PowerRankKindSectLevel = 21
	PowerRankKindRaceLevel = 22

	// 成就类榜单
	PowerRankKindTitleCount = 30
	PowerRankKindPopularity = 31
	PowerRankKindChivalry   = 32
	PowerRankKindArena      = 33

	// 宠物类榜单
	PowerRankKindPetAll    = 40
	PowerRankKindPetByType = 41
	PowerRankKindPetSnake  = 42
	PowerRankKindPetDragon = 43

	// 坐骑类榜单
	PowerRankKindMountAll   = 50
	PowerRankKindMountCloud = 51
	PowerRankKindMountHorse = 52
	PowerRankKindMountSheep = 53
	PowerRankKindMountGourd = 54
	PowerRankKindMountSword = 55
	PowerRankKindMountCrane = 56

	// 帮派类榜单
	PowerRankKindGuildPower   = 60
	PowerRankKindGuildWealth  = 61
	PowerRankKindGuildContrib = 62

	// 财富类榜单
	PowerRankKindCrystal = 70

	// 法宝类榜单
	PowerRankKindFabaoAll         = 80
	PowerRankKindFabaoHaoTianTa   = 81
	PowerRankKindFabaoDongHuang   = 82
	PowerRankKindFabaoKunLunJing  = 83
	PowerRankKindFabaoKongTongYin = 84
	PowerRankKindFabaoLianYaoHu   = 85

	PowerRankPageSize     = 9
	PowerRankTableCols    = 5
	PowerRankRowClickBase = 20

	PowerRankRowPopupMenuSpec   = "查看资料@1_刷新排行@2"
	PowerRankGuildPopupMenuSpec = "刷新排行@2"
	PowerRankDirectActionCode   = 25
	PowerRankActionInspect      = 1
	PowerRankActionRefresh      = 2

	AndroidMainMenuFormID  int32 = 372
	AndroidSubMenuFormID   int32 = 373
	AndroidThirdMenuFormID int32 = 374
)

// PowerRankLayoutMode 排行榜列表表格排版模式
type PowerRankLayoutMode int

const (
	PowerRankLayoutPlayer5   PowerRankLayoutMode = iota // 名次 + 名称 + 数值 + 门派/种族 + 等级
	PowerRankLayoutPetMount4                            // 名次 + 宠物/坐骑名 + 玩家名 + 评分
	PowerRankLayoutFabao5                               // 名次 + 人物名字 + 法宝图标 + 法宝名 + 追加
	PowerRankLayoutGuild4                               // 名次 + 帮派名 + 实力/财富 + 人数
)

// PowerRankTabIDs 八大分类页签控件编号（按 2x4 网格顺序排列）
var PowerRankTabIDs = [8]int32{
	PowerRankTabPower,
	PowerRankTabLevel,
	PowerRankTabAchievement,
	PowerRankTabPet,
	PowerRankTabMount,
	PowerRankTabGuild,
	PowerRankTabWealth,
	PowerRankTabFabao,
}

// IsPowerRankFormResource 判断资源编号是否属于排行榜窗体（Form 246），避开同段寄售与跨服帮战入口
func IsPowerRankFormResource(resourceID int32) bool {
	return resourceID == PowerRankFormID || (resourceID >= PowerRankFormBase && resourceID < PowerRankFormBase+100)
}

// PowerRankLayoutCols 返回指定列表排版模式的列宽与列数
func PowerRankLayoutCols(layout PowerRankLayoutMode) []int16 {
	switch layout {
	case PowerRankLayoutPetMount4:
		return []int16{22, 74, 74, 54}
	case PowerRankLayoutFabao5:
		return []int16{22, 64, 22, 82, 34}
	case PowerRankLayoutGuild4:
		return []int16{22, 84, 78, 40}
	default:
		return []int16{22, 66, 62, 38, 36}
	}
}

// BuildPowerRankMainMenuUI 构建排行榜 2x4 分类页签与子榜单选择主界面（Form 246）
func BuildPowerRankMainMenuUI(activeTab, itemCount int) []byte {
	if activeTab < 0 || activeTab >= len(PowerRankTabIDs) {
		activeTab = 0
	}
	b := NewFormBuilder(PowerRankFormBase)
	downTarget := NoNeighbor
	if itemCount > 0 {
		downTarget = b.Rel(PowerRankMenuTable)
	}

	labels := [8]string{"实力", "等级", "成就", "宠物", "坐骑", "帮派", "财富", "法宝"}
	xs := [4]int16{12, 67, 122, 177}
	for i := 0; i < 8; i++ {
		row := i / 4
		col := i % 4
		y := int16(26)
		if row == 1 {
			y = 54
		}
		up := NoNeighbor
		down := downTarget
		if row == 0 {
			down = b.Rel(PowerRankTabIDs[i+4])
		} else {
			up = b.Rel(PowerRankTabIDs[i-4])
		}
		left := NoNeighbor
		if col > 0 {
			left = b.Rel(PowerRankTabIDs[i-1])
		}
		right := NoNeighbor
		if col < 3 {
			right = b.Rel(PowerRankTabIDs[i+1])
		}
		b.AddLabel(PowerRankTabIDs[i], up, down, left, right, xs[col], y, 51, 24, FlagButton, labels[i])
	}

	focusID := PowerRankTabIDs[activeTab]
	if itemCount > 0 {
		if itemCount > 9 {
			itemCount = 9
		}
		rows := make([]int8, itemCount)
		for i := range rows {
			rows[i] = 22
		}
		b.AddTable(PowerRankMenuTable, b.Rel(PowerRankTabIDs[4]), NoNeighbor, NoNeighbor, NoNeighbor, 10, 86, 220, int16(itemCount)*22, []int16{220}, rows, FlagButton)
		focusID = PowerRankMenuTable
	} else {
		b.AddLabel(PowerRankEmptyLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 20, 140, 200, 24, FlagVisible, "暂无榜单")
	}

	b.AddSoftKeys(PowerRankSoftLeft, PowerRankSoftRight)
	return b.Build(focusID, PowerRankSoftLeft, PowerRankSoftRight)
}

// PowerRankMainMenuStyleFlagsPacket 构造排行榜主界面 2x4 页签居中与无框整行高亮样式包
func PowerRankMainMenuStyleFlagsPacket(hasItems bool) *protocol.Packet {
	flags := make([]WidgetFlag, 0, len(PowerRankTabIDs)+4)
	for _, id := range PowerRankTabIDs {
		flags = append(flags, WidgetFlag{ID: id, Flag: CenterAlignFlag, Value: 1})
	}
	if hasItems {
		flags = append(flags,
			WidgetFlag{ID: PowerRankMenuTable, Flag: TableNoGridFlag, Value: 1},
			WidgetFlag{ID: PowerRankMenuTable, Flag: TableRowHighlightFlag, Value: 1},
			WidgetFlag{ID: PowerRankMenuTable, Flag: TableCellHighlightMask, Value: 0},
		)
	} else {
		flags = append(flags,
			WidgetFlag{ID: PowerRankEmptyLabel, Flag: PlainTextFlag, Value: 1},
			WidgetFlag{ID: PowerRankEmptyLabel, Flag: CenterAlignFlag, Value: 1},
		)
	}
	return StyleFlagsPacket(PowerRankFormID, nil, nil, flags...)
}

// BuildPowerRankFilterMenuUI 构建门派、种族、宠物类型等二级筛选列表界面（Form 246）
func BuildPowerRankFilterMenuUI(itemCount int) []byte {
	b := NewFormBuilder(PowerRankFormBase)
	focusID := PowerRankSoftRight
	if itemCount > 0 {
		if itemCount > 9 {
			itemCount = 9
		}
		rows := make([]int8, itemCount)
		for i := range rows {
			rows[i] = 24
		}
		b.AddTable(PowerRankMenuTable, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 10, 32, 220, int16(itemCount)*24, []int16{220}, rows, FlagButton)
		focusID = PowerRankMenuTable
	} else {
		b.AddLabel(PowerRankEmptyLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 20, 130, 200, 24, FlagVisible, "暂无选项")
	}
	b.AddSoftKeys(PowerRankSoftLeft, PowerRankSoftRight)
	return b.Build(focusID, PowerRankSoftLeft, PowerRankSoftRight)
}

// PowerRankFilterMenuStyleFlagsPacket 构造二级筛选列表无框整行高亮样式包
func PowerRankFilterMenuStyleFlagsPacket(hasItems bool) *protocol.Packet {
	var flags []WidgetFlag
	if hasItems {
		flags = []WidgetFlag{
			{ID: PowerRankMenuTable, Flag: TableNoGridFlag, Value: 1},
			{ID: PowerRankMenuTable, Flag: TableRowHighlightFlag, Value: 1},
			{ID: PowerRankMenuTable, Flag: TableCellHighlightMask, Value: 0},
		}
	} else {
		flags = []WidgetFlag{
			{ID: PowerRankEmptyLabel, Flag: PlainTextFlag, Value: 1},
			{ID: PowerRankEmptyLabel, Flag: CenterAlignFlag, Value: 1},
		}
	}
	return StyleFlagsPacket(PowerRankFormID, nil, nil, flags...)
}

// BuildPowerRankListUIByLayout 按指定列布局构建排行榜列表界面（Form 246）
func BuildPowerRankListUIByLayout(layout PowerRankLayoutMode, rowCount int) []byte {
	b := NewFormBuilder(PowerRankFormBase)
	b.AddRichText(PowerRankSelfLabel, 10, 26, 220, 18, FlagVisible, "")

	cols := PowerRankLayoutCols(layout)
	switch layout {
	case PowerRankLayoutPetMount4:
		b.AddLabel(PowerRankColName, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 30, 48, 74, 16, FlagVisible, "宠物名")
		b.AddLabel(PowerRankColValue, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 104, 48, 74, 16, FlagVisible, "玩家名")
		b.AddLabel(PowerRankColSect, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 178, 48, 54, 16, FlagVisible, "评分")
	case PowerRankLayoutFabao5:
		b.AddLabel(PowerRankColName, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 30, 48, 64, 16, FlagVisible, "人物名字")
		b.AddLabel(PowerRankColValue, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 94, 48, 104, 16, FlagVisible, "法宝")
		b.AddLabel(PowerRankColSect, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 198, 48, 34, 16, FlagVisible, "追加")
	case PowerRankLayoutGuild4:
		b.AddLabel(PowerRankColName, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 30, 48, 84, 16, FlagVisible, "帮派名")
		b.AddLabel(PowerRankColValue, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 114, 48, 78, 16, FlagVisible, "实力")
		b.AddLabel(PowerRankColSect, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 192, 48, 40, 16, FlagVisible, "人数")
	default:
		b.AddLabel(PowerRankColName, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 30, 48, 66, 16, FlagVisible, "姓名")
		b.AddLabel(PowerRankColValue, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 96, 48, 62, 16, FlagVisible, "实力")
		b.AddLabel(PowerRankColSect, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 158, 48, 38, 16, FlagVisible, "门派")
		b.AddLabel(PowerRankColLevel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 196, 48, 36, 16, FlagVisible, "等级")
	}

	focusID := PowerRankSoftRight
	if rowCount > 0 {
		if rowCount > PowerRankPageSize {
			rowCount = PowerRankPageSize
		}
		rows := make([]int8, rowCount)
		for i := range rows {
			rows[i] = 22
		}
		b.AddTable(PowerRankListTable, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 8, 68, 224, int16(rowCount)*22, cols, rows, FlagButton)
		focusID = PowerRankListTable
	} else {
		b.AddLabel(PowerRankEmptyLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 20, 130, 200, 24, FlagVisible, "暂无排行数据")
	}

	b.AddSoftKeys(PowerRankSoftLeft, PowerRankSoftRight)
	return b.Build(focusID, PowerRankSoftLeft, PowerRankSoftRight)
}

// PowerRankListStyleFlagsPacketByLayout 构造排行榜列表页自排文字、表头无框与无格线整行高亮样式包
func PowerRankListStyleFlagsPacketByLayout(layout PowerRankLayoutMode, hasRows bool) *protocol.Packet {
	flags := []WidgetFlag{
		{ID: PowerRankColName, Flag: PlainTextFlag, Value: 1},
		{ID: PowerRankColName, Flag: CenterAlignFlag, Value: 0},
		{ID: PowerRankColValue, Flag: PlainTextFlag, Value: 1},
		{ID: PowerRankColValue, Flag: CenterAlignFlag, Value: 0},
		{ID: PowerRankColSect, Flag: PlainTextFlag, Value: 1},
		{ID: PowerRankColSect, Flag: CenterAlignFlag, Value: 0},
	}
	if layout == PowerRankLayoutPlayer5 {
		flags = append(flags,
			WidgetFlag{ID: PowerRankColLevel, Flag: PlainTextFlag, Value: 1},
			WidgetFlag{ID: PowerRankColLevel, Flag: CenterAlignFlag, Value: 0},
		)
	}
	if hasRows {
		flags = append(flags,
			WidgetFlag{ID: PowerRankListTable, Flag: TableNoGridFlag, Value: 1},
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

// BuildPowerRankMenuUI 兼容旧入口，构建以实力页签激活的排行榜主界面
func BuildPowerRankMenuUI(focusBtnID int32) []byte {
	activeTab := PowerRankTabIdxPower
	if focusBtnID == PowerRankMenuBtnWealth {
		activeTab = PowerRankTabIdxWealth
	}
	return BuildPowerRankMainMenuUI(activeTab, 8)
}

// PowerRankMenuStyleFlagsPacket 兼容旧入口，构造排行榜主界面样式包
func PowerRankMenuStyleFlagsPacket() *protocol.Packet {
	return PowerRankMainMenuStyleFlagsPacket(true)
}

// BuildPowerRankListUI 兼容旧入口，按五列人物榜布局构建排行榜列表界面
func BuildPowerRankListUI(_, rowCount int) []byte {
	return BuildPowerRankListUIByLayout(PowerRankLayoutPlayer5, rowCount)
}

// PowerRankListStyleFlagsPacket 兼容旧入口，构造五列人物榜列表样式包
func PowerRankListStyleFlagsPacket(hasRows bool) *protocol.Packet {
	return PowerRankListStyleFlagsPacketByLayout(PowerRankLayoutPlayer5, hasRows)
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
