package ui

import (
	"bytes"

	"tw_wind/lib/protocol"
)

// 查询玩家面板（Form 18）、宠物坐骑面板（Form 190）与私聊框（Form 21）控件常量
const (
	SeePlayerFormID   int32 = 18
	SeePlayerFormBase int32 = 18000

	SeePlayerTabBasic int32 = 18001
	SeePlayerTabDeeds int32 = 18002
	SeePlayerTabPet   int32 = 18003
	SeePlayerTabMount int32 = 18004

	SeePlayerEquipLeftTable  int32 = 18005
	SeePlayerEquipMidTable   int32 = 18006
	SeePlayerEquipRightTable int32 = 18007
	SeePlayerBadgeTable      int32 = 18008
	SeePlayerAvatarWidget    int32 = 18009

	SeePlayerInfoName   int32 = 18010
	SeePlayerInfoRace   int32 = 18011
	SeePlayerInfoTitle  int32 = 18012
	SeePlayerInfoSect   int32 = 18013
	SeePlayerInfoSpouse int32 = 18014
	SeePlayerInfoLevel  int32 = 18015
	SeePlayerInfoReinc  int32 = 18016
	SeePlayerInfoPower  int32 = 18017
	SeePlayerInfoGuild  int32 = 18018

	SeePlayerBtnGift   int32 = 18021
	SeePlayerBtnTeam   int32 = 18022
	SeePlayerBtnFriend int32 = 18023
	SeePlayerBtnBlock  int32 = 18024
	SeePlayerBtnChat   int32 = 18025
	SeePlayerBtnMohun  int32 = 18026

	SeePlayerSubBody        int32 = 18030
	SeePlayerPetMountAvatar int32 = 18031
	SeePlayerPetMountInfo1  int32 = 18032
	SeePlayerPetMountInfo2  int32 = 18033
	SeePlayerPetMountInfo3  int32 = 18034
	SeePlayerPetMountCol1   int32 = 18035
	SeePlayerPetMountCol2   int32 = 18036
	SeePlayerPetMountCol3   int32 = 18037
	SeePlayerPetMountTable  int32 = 18038
	SeePlayerSoftLeft       int32 = 18097
	SeePlayerSoftRight      int32 = 18098

	PetMountFormID       int32 = 190
	PetMountFormBase     int32 = 190000
	PetMountMenuResource int32 = 190000
	PetMountTabPet       int32 = 190001
	PetMountTabMount     int32 = 190002
	PetMountSubBody      int32 = 190030
	PetMountAvatar       int32 = 190031
	PetMountInfo1        int32 = 190032
	PetMountInfo2        int32 = 190033
	PetMountInfo3        int32 = 190034
	PetMountCol1         int32 = 190035
	PetMountCol2         int32 = 190036
	PetMountCol3         int32 = 190037
	PetMountTable        int32 = 190038
	PetMountBtnRide      int32 = 190039
	PetMountBtnDetail    int32 = 190040
	PetMountSoftLeft     int32 = 190097
	PetMountSoftRight    int32 = 190098

	PrivateChatFormID        int32 = 21
	PrivateChatTargetInputID int32 = 21001

	SeePlayerTabBasicIdx = 0
	SeePlayerTabDeedsIdx = 1
	SeePlayerTabPetIdx   = 2
	SeePlayerTabMountIdx = 3

	SeePlayerSubViewMain        = 0
	SeePlayerSubViewMohun       = 1
	SeePlayerSubViewMountDetail = 2
	SeePlayerSubViewPetDetail   = 3

	PetMountTabPetIdx   = 0
	PetMountTabMountIdx = 1

	PetMountTableCols      = 3
	PetMountMaxVisibleRows = 5
	SeePlayerEquipClickUp  = 20
)

// PetMountWidgetIDs 描述宠物与坐骑通用视图在 Form 18 与 Form 190 下的控件集合
type PetMountWidgetIDs struct {
	FormID    int32
	FormBase  int32
	Avatar    int32
	Info1     int32
	Info2     int32
	Info3     int32
	Col1      int32
	Col2      int32
	Col3      int32
	Table     int32
	BtnRide   int32
	BtnDetail int32
	SubBody   int32
	SoftLeft  int32
	SoftRight int32
}

var (
	// SeePlayerPetMountIDs 查询他人面板中的宠物/坐骑控件组
	SeePlayerPetMountIDs = PetMountWidgetIDs{
		FormID:    SeePlayerFormID,
		FormBase:  SeePlayerFormBase,
		Avatar:    SeePlayerPetMountAvatar,
		Info1:     SeePlayerPetMountInfo1,
		Info2:     SeePlayerPetMountInfo2,
		Info3:     SeePlayerPetMountInfo3,
		Col1:      SeePlayerPetMountCol1,
		Col2:      SeePlayerPetMountCol2,
		Col3:      SeePlayerPetMountCol3,
		Table:     SeePlayerPetMountTable,
		SubBody:   SeePlayerSubBody,
		SoftLeft:  SeePlayerSoftLeft,
		SoftRight: SeePlayerSoftRight,
	}
	// OwnPetMountIDs 自己打开的宠物与坐骑面板（Form 190）控件组
	OwnPetMountIDs = PetMountWidgetIDs{
		FormID:    PetMountFormID,
		FormBase:  PetMountFormBase,
		Avatar:    PetMountAvatar,
		Info1:     PetMountInfo1,
		Info2:     PetMountInfo2,
		Info3:     PetMountInfo3,
		Col1:      PetMountCol1,
		Col2:      PetMountCol2,
		Col3:      PetMountCol3,
		Table:     PetMountTable,
		BtnRide:   PetMountBtnRide,
		BtnDetail: PetMountBtnDetail,
		SubBody:   PetMountSubBody,
		SoftLeft:  PetMountSoftLeft,
		SoftRight: PetMountSoftRight,
	}
)

func seePlayerRel(id int32) int8 {
	return RelID(SeePlayerFormBase, id)
}

func petMountRel(id int32) int8 {
	return RelID(PetMountFormBase, id)
}

// IsSeePlayerFormResource 判断资源编号是否属于查询玩家界面（Form 18）
func IsSeePlayerFormResource(resourceID int32) bool {
	return resourceID == SeePlayerFormID || (resourceID >= SeePlayerFormBase && resourceID < SeePlayerFormBase+1000)
}

// IsPetMountFormResource 判断资源编号是否属于宠物与坐骑面板（Form 190）
func IsPetMountFormResource(resourceID int32) bool {
	return resourceID == PetMountFormID || (resourceID >= PetMountFormBase && resourceID < PetMountFormBase+1000)
}

func seePlayerTabResourceID(tab int) int32 {
	switch tab {
	case SeePlayerTabDeedsIdx:
		return SeePlayerTabDeeds
	case SeePlayerTabPetIdx:
		return SeePlayerTabPet
	case SeePlayerTabMountIdx:
		return SeePlayerTabMount
	default:
		return SeePlayerTabBasic
	}
}

func writeSeePlayerTabHeader(body *bytes.Buffer, widgetCount *byte) {
	WriteLabel(body, SeePlayerTabBasic, NoNeighbor, NoNeighbor, NoNeighbor, seePlayerRel(SeePlayerTabDeeds), 16, 26, 48, 22, FlagButton, "基本")
	*widgetCount++
	WriteLabel(body, SeePlayerTabDeeds, NoNeighbor, NoNeighbor, seePlayerRel(SeePlayerTabBasic), seePlayerRel(SeePlayerTabPet), 68, 26, 48, 22, FlagButton, "事迹")
	*widgetCount++
	WriteLabel(body, SeePlayerTabPet, NoNeighbor, NoNeighbor, seePlayerRel(SeePlayerTabDeeds), seePlayerRel(SeePlayerTabMount), 120, 26, 48, 22, FlagButton, "宠物")
	*widgetCount++
	WriteLabel(body, SeePlayerTabMount, NoNeighbor, NoNeighbor, seePlayerRel(SeePlayerTabPet), NoNeighbor, 172, 26, 48, 22, FlagButton, "坐骑")
	*widgetCount++
}

func writePetMountSharedWidgets(body *bytes.Buffer, widgetCount *byte, ids PetMountWidgetIDs, rows int, showActions bool, upNB int8) int8 {
	if rows < 1 {
		rows = 1
	}
	if rows > PetMountMaxVisibleRows {
		rows = PetMountMaxVisibleRows
	}

	WriteLabel(body, ids.Avatar, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 20, 54, 68, 58, FlagVisible, "")
	*widgetCount++
	WriteLabel(body, ids.Info1, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 96, 56, 128, 18, FlagVisible, "")
	*widgetCount++
	WriteLabel(body, ids.Info2, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 96, 74, 128, 18, FlagVisible, "")
	*widgetCount++
	WriteLabel(body, ids.Info3, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 96, 92, 128, 18, FlagVisible, "")
	*widgetCount++

	WriteLabel(body, ids.Col1, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 118, 86, 18, FlagVisible, "")
	*widgetCount++
	WriteLabel(body, ids.Col2, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 102, 118, 52, 18, FlagVisible, "")
	*widgetCount++
	WriteLabel(body, ids.Col3, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 154, 118, 70, 18, FlagVisible, "")
	*widgetCount++

	rowHeights := make([]int8, rows)
	for i := range rowHeights {
		rowHeights[i] = 22
	}

	hasActions := showActions && ids.BtnRide > 0 && ids.BtnDetail > 0
	tableDownNB := NoNeighbor
	if hasActions {
		tableDownNB = RelID(ids.FormBase, ids.BtnRide)
	}
	WriteTable(body, ids.Table, NoNeighbor, NoNeighbor, upNB, tableDownNB, 16, 136, 208, int16(rows*22), []int16{86, 52, 70}, rowHeights, FlagButton)
	*widgetCount++

	if hasActions {
		WriteLabel(body, ids.BtnRide, NoNeighbor, RelID(ids.FormBase, ids.BtnDetail), RelID(ids.FormBase, ids.Table), NoNeighbor, 24, 256, 90, 24, FlagButton, "骑乘/休息")
		*widgetCount++
		WriteLabel(body, ids.BtnDetail, RelID(ids.FormBase, ids.BtnRide), NoNeighbor, RelID(ids.FormBase, ids.Table), NoNeighbor, 126, 256, 90, 24, FlagButton, "查看详情")
		*widgetCount++
	}

	return RelID(ids.FormBase, ids.Table)
}

func appendPetMountStyleFlags(flags []WidgetFlag, ids PetMountWidgetIDs) []WidgetFlag {
	for _, wid := range []int32{ids.Avatar, ids.Info1, ids.Info2, ids.Info3, ids.Col1, ids.Col2, ids.Col3} {
		flags = append(flags, WidgetFlag{ID: wid, Flag: PlainTextFlag, Value: 1})
	}
	flags = append(flags,
		WidgetFlag{ID: ids.Table, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: ids.Table, Flag: TableCellHighlightMask, Value: 0},
	)
	return flags
}

// BuildSeePlayerUI 构建查询玩家界面（Form 18）布局
func BuildSeePlayerUI(tab int, subView int, petMountRows int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte
	var focus int8

	if subView == SeePlayerSubViewMohun || subView == SeePlayerSubViewMountDetail || subView == SeePlayerSubViewPetDetail {
		WriteRichText(body, SeePlayerSubBody, 16, 28, 208, 256, FlagVisible, "")
		widgetCount++
		focus = seePlayerRel(SeePlayerSubBody)
	} else if tab == SeePlayerTabBasicIdx {
		writeSeePlayerTabHeader(body, &widgetCount)

		leftCols := []int16{22, 22}
		leftRows := []int8{22, 22, 22}
		WriteTable(body, SeePlayerEquipLeftTable, seePlayerRel(SeePlayerTabBasic), seePlayerRel(SeePlayerBtnGift), NoNeighbor, seePlayerRel(SeePlayerEquipMidTable), 16, 54, 44, 66, leftCols, leftRows, FlagButton)
		widgetCount++

		WriteTable(body, SeePlayerEquipMidTable, seePlayerRel(SeePlayerTabBasic), seePlayerRel(SeePlayerBtnGift), seePlayerRel(SeePlayerEquipLeftTable), seePlayerRel(SeePlayerEquipRightTable), 88, 98, 22, 22, []int16{22}, []int8{22}, FlagButton)
		widgetCount++

		rightCols := []int16{22, 22, 22}
		rightRows := []int8{22, 22, 22}
		WriteTable(body, SeePlayerEquipRightTable, seePlayerRel(SeePlayerTabMount), seePlayerRel(SeePlayerBtnTeam), seePlayerRel(SeePlayerEquipMidTable), NoNeighbor, 158, 54, 66, 66, rightCols, rightRows, FlagButton)
		widgetCount++

		WriteTable(body, SeePlayerBadgeTable, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 122, 56, 22, 22, []int16{22}, []int8{22}, FlagVisible)
		widgetCount++

		WriteLabel(body, SeePlayerAvatarWidget, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 68, 52, 54, 46, FlagVisible, "")
		widgetCount++

		WriteLabel(body, SeePlayerInfoName, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 124, 208, 16, FlagVisible, "")
		widgetCount++
		WriteLabel(body, SeePlayerInfoRace, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 140, 104, 16, FlagVisible, "")
		widgetCount++
		WriteLabel(body, SeePlayerInfoTitle, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 122, 140, 106, 16, FlagVisible, "")
		widgetCount++
		WriteLabel(body, SeePlayerInfoSect, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 156, 104, 16, FlagVisible, "")
		widgetCount++
		WriteLabel(body, SeePlayerInfoSpouse, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 122, 156, 106, 16, FlagVisible, "")
		widgetCount++
		WriteLabel(body, SeePlayerInfoLevel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 172, 104, 16, FlagVisible, "")
		widgetCount++
		WriteLabel(body, SeePlayerInfoReinc, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 122, 172, 106, 16, FlagVisible, "")
		widgetCount++
		WriteLabel(body, SeePlayerInfoPower, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 188, 104, 16, FlagVisible, "")
		widgetCount++
		WriteLabel(body, SeePlayerInfoGuild, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 122, 188, 106, 16, FlagVisible, "")
		widgetCount++

		WriteLabel(body, SeePlayerBtnGift, seePlayerRel(SeePlayerEquipLeftTable), seePlayerRel(SeePlayerBtnFriend), NoNeighbor, seePlayerRel(SeePlayerBtnTeam), 32, 210, 84, 22, FlagButton, "赠送礼物")
		widgetCount++
		WriteLabel(body, SeePlayerBtnTeam, seePlayerRel(SeePlayerEquipRightTable), seePlayerRel(SeePlayerBtnBlock), seePlayerRel(SeePlayerBtnGift), NoNeighbor, 124, 210, 84, 22, FlagButton, "邀请组队")
		widgetCount++
		WriteLabel(body, SeePlayerBtnFriend, seePlayerRel(SeePlayerBtnGift), seePlayerRel(SeePlayerBtnChat), NoNeighbor, seePlayerRel(SeePlayerBtnBlock), 32, 235, 84, 22, FlagButton, "加为好友")
		widgetCount++
		WriteLabel(body, SeePlayerBtnBlock, seePlayerRel(SeePlayerBtnTeam), seePlayerRel(SeePlayerBtnMohun), seePlayerRel(SeePlayerBtnFriend), NoNeighbor, 124, 235, 84, 22, FlagButton, "加黑名单")
		widgetCount++
		WriteLabel(body, SeePlayerBtnChat, seePlayerRel(SeePlayerBtnFriend), NoNeighbor, NoNeighbor, seePlayerRel(SeePlayerBtnMohun), 32, 260, 84, 22, FlagButton, "私聊")
		widgetCount++
		WriteLabel(body, SeePlayerBtnMohun, seePlayerRel(SeePlayerBtnBlock), NoNeighbor, seePlayerRel(SeePlayerBtnChat), NoNeighbor, 124, 260, 84, 22, FlagButton, "法宝魔魂")
		widgetCount++

		focus = seePlayerRel(SeePlayerEquipLeftTable)
	} else if tab == SeePlayerTabPetIdx || tab == SeePlayerTabMountIdx {
		writeSeePlayerTabHeader(body, &widgetCount)
		writePetMountSharedWidgets(body, &widgetCount, SeePlayerPetMountIDs, petMountRows, false, seePlayerRel(seePlayerTabResourceID(tab)))
		focus = seePlayerRel(seePlayerTabResourceID(tab))
	} else {
		writeSeePlayerTabHeader(body, &widgetCount)
		WriteRichText(body, SeePlayerSubBody, 16, 56, 208, 228, FlagVisible, "")
		widgetCount++
		focus = seePlayerRel(seePlayerTabResourceID(tab))
	}

	WriteLabel(body, SeePlayerSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, SeePlayerSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, SeePlayerFormBase, 1, FormWidth, FormHeight, focus, seePlayerRel(SeePlayerSoftLeft), seePlayerRel(SeePlayerSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// BuildPetMountUI 构建宠物与坐骑界面（Form 190）布局，与 Form 18 宠物坐骑页共用视图结构
func BuildPetMountUI(tab int, detailOpen bool, rows int, showActions bool) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte
	var focus int8

	if detailOpen {
		WriteRichText(body, PetMountSubBody, 16, 28, 208, 256, FlagVisible, "")
		widgetCount++
		focus = petMountRel(PetMountSubBody)
	} else {
		WriteLabel(body, PetMountTabPet, NoNeighbor, petMountRel(PetMountTabMount), NoNeighbor, petMountRel(PetMountTable), 26, 26, 78, 22, FlagButton, "宠物")
		widgetCount++
		WriteLabel(body, PetMountTabMount, petMountRel(PetMountTabPet), NoNeighbor, NoNeighbor, petMountRel(PetMountTable), 136, 26, 78, 22, FlagButton, "坐骑")
		widgetCount++

		upNB := petMountRel(PetMountTabPet)
		if tab == PetMountTabMountIdx {
			upNB = petMountRel(PetMountTabMount)
		}
		writePetMountSharedWidgets(body, &widgetCount, OwnPetMountIDs, rows, showActions, upNB)
		focus = upNB
	}

	WriteLabel(body, PetMountSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, PetMountSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, PetMountFormBase, 1, FormWidth, FormHeight, focus, petMountRel(PetMountSoftLeft), petMountRel(PetMountSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// PetMountStyleFlagsPacket 构造宠物与坐骑界面的样式标志包（OpCode 1608 SubCmd 2）
func PetMountStyleFlagsPacket(_ int, detailOpen bool) *protocol.Packet {
	if detailOpen {
		return StyleFlagsPacket(PetMountFormID, nil, nil)
	}
	flags := appendPetMountStyleFlags(make([]WidgetFlag, 0, 9), OwnPetMountIDs)
	return StyleFlagsPacket(PetMountFormID, nil, nil, flags...)
}

// SeePlayerStyleFlagsPacket 构造查询玩家界面的样式标志包（OpCode 1608 SubCmd 2）
func SeePlayerStyleFlagsPacket(tab int, subView int) *protocol.Packet {
	if subView != SeePlayerSubViewMain {
		return StyleFlagsPacket(SeePlayerFormID, nil, nil)
	}
	if tab == SeePlayerTabPetIdx || tab == SeePlayerTabMountIdx {
		flags := appendPetMountStyleFlags(make([]WidgetFlag, 0, 9), SeePlayerPetMountIDs)
		return StyleFlagsPacket(SeePlayerFormID, nil, nil, flags...)
	}
	if tab != SeePlayerTabBasicIdx {
		return StyleFlagsPacket(SeePlayerFormID, nil, nil)
	}

	equipTables := []int32{
		SeePlayerEquipLeftTable,
		SeePlayerEquipMidTable,
		SeePlayerEquipRightTable,
	}
	infoLabels := []int32{
		SeePlayerInfoName,
		SeePlayerInfoRace,
		SeePlayerInfoTitle,
		SeePlayerInfoSect,
		SeePlayerInfoSpouse,
		SeePlayerInfoLevel,
		SeePlayerInfoReinc,
		SeePlayerInfoPower,
		SeePlayerInfoGuild,
	}

	flags := make([]WidgetFlag, 0, 2+len(equipTables)+len(infoLabels)*2)
	flags = append(flags,
		WidgetFlag{ID: SeePlayerAvatarWidget, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: SeePlayerBadgeTable, Flag: TableNoGridFlag, Value: 1},
	)
	for _, tid := range equipTables {
		flags = append(flags, WidgetFlag{ID: tid, Flag: TableCompactSlotFlag, Value: 1})
	}
	for _, id := range infoLabels {
		flags = append(flags,
			WidgetFlag{ID: id, Flag: PlainTextFlag, Value: 1},
			WidgetFlag{ID: id, Flag: CenterAlignFlag, Value: 0},
		)
	}
	return StyleFlagsPacket(SeePlayerFormID, nil, nil, flags...)
}
