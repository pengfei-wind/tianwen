package app

import (
	"bytes"
	"fmt"
	"strings"
	"sync"

	"tw_wind/config"
	"tw_wind/lib/protocol"
)

// 查询玩家面板（Form 18，资源号 18000 / 0x4650）及控件与子页面标识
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

	seePlayerTabBasicIdx = 0
	seePlayerTabDeedsIdx = 1
	seePlayerTabPetIdx   = 2
	seePlayerTabMountIdx = 3

	seePlayerSubViewMain        = 0
	seePlayerSubViewMohun       = 1
	seePlayerSubViewMountDetail = 2
	seePlayerSubViewPetDetail   = 3

	petMountTabPetIdx   = 0
	petMountTabMountIdx = 1

	petMountTableCols      = 3
	petMountMaxVisibleRows = 5

	// 装备格表隐藏蓝框并启用紧贴选中框（256 | 2048），列表表格隐藏蓝框并整行高亮（256 | 4）
	seePlayerEquipTableFlag  = 256 | 2048
	seePlayerPetMountRowFlag = 256 | 4
	seePlayerEquipClickUpID  = 20
)

var (
	seePlayerLeftSlots = []EquipSlot{
		EquipSlotShoulder,
		EquipSlotHelmet,
		EquipSlotWeapon,
		EquipSlotArmor,
		EquipSlotBracer,
		EquipSlotGloves,
	}
	seePlayerMidSlots = []EquipSlot{
		EquipSlotShoes,
	}
	seePlayerRightSlots = []EquipSlot{
		EquipSlotNecklace,
		EquipSlotCloak,
		EquipSlotWing,
		EquipSlotPants,
		EquipSlotBelt,
		EquipSlotTalisman,
		EquipSlotRingLeft,
		EquipSlotRingRgt,
		EquipSlotNone,
	}
	seePlayerLeftEmptyFrames  = []int{0, 1, 2, 3, 4, 5}
	seePlayerMidEmptyFrames   = []int{6}
	seePlayerRightEmptyFrames = []int{7, 8, 9, 10, 11, 12, 13, 14, 15}
)

type petMountWidgetIDs struct {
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
	seePlayerPetMountIDs = petMountWidgetIDs{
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
	ownPetMountIDs = petMountWidgetIDs{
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

type petMountSessionState struct {
	ownOpen       bool
	ownTab        int
	ownDetailOpen bool
	selectedIndex int
}

var (
	petMountStateMu sync.Mutex
	petMountStates  = make(map[*GameSession]petMountSessionState)
)

func (s *GameSession) getPetMountState() petMountSessionState {
	if s == nil {
		return petMountSessionState{}
	}
	petMountStateMu.Lock()
	st := petMountStates[s]
	petMountStateMu.Unlock()
	return st
}

func (s *GameSession) setPetMountState(st petMountSessionState) {
	if s == nil {
		return
	}
	petMountStateMu.Lock()
	petMountStates[s] = st
	petMountStateMu.Unlock()
}

func (s *GameSession) clearPetMountOwnState() {
	if s == nil {
		return
	}
	petMountStateMu.Lock()
	st := petMountStates[s]
	st.ownOpen = false
	st.ownDetailOpen = false
	petMountStates[s] = st
	petMountStateMu.Unlock()
}

func (s *GameSession) isPetMountOwnOpen() bool {
	return s.getPetMountState().ownOpen
}

func petMountRel(id int32) int8 {
	return int8(id - PetMountFormBase)
}

func isPetMountFormResource(resourceID int32) bool {
	return resourceID == PetMountFormID || (resourceID >= PetMountFormBase && resourceID < PetMountFormBase+1000)
}

func relWidgetID(formBase, id int32) int8 {
	if id <= 0 {
		return uiNoNeighbor
	}
	return int8(id - formBase)
}

func collectPlayerMounts(p *Player) []*Mount {
	if p == nil {
		return nil
	}
	var mounts []*Mount
	seen := make(map[*Mount]bool)
	if p.CurrentMount != nil {
		mounts = append(mounts, p.CurrentMount)
		seen[p.CurrentMount] = true
	}
	for _, m := range p.Mounts {
		if m == nil || seen[m] {
			continue
		}
		if p.CurrentMount != nil && p.CurrentMount.MountID > 0 && m.MountID == p.CurrentMount.MountID {
			continue
		}
		seen[m] = true
		mounts = append(mounts, m)
	}
	return mounts
}

func petMountTableRowCount(target *Player, tabKind int) int {
	if tabKind == petMountTabMountIdx {
		if n := len(collectPlayerMounts(target)); n > 0 {
			if n > petMountMaxVisibleRows {
				return petMountMaxVisibleRows
			}
			return n
		}
	}
	return 1
}

func writePetMountSharedWidgets(body *bytes.Buffer, widgetCount *byte, ids petMountWidgetIDs, target *Player, tabKind int, readOnly bool, upNB int8) (focus int8, hasActions bool) {
	writeUILabel(body, ids.Avatar, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 20, 54, 68, 58, uiFlagVisible, "")
	*widgetCount++
	writeUILabel(body, ids.Info1, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 96, 56, 128, 18, uiFlagVisible, "")
	*widgetCount++
	writeUILabel(body, ids.Info2, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 96, 74, 128, 18, uiFlagVisible, "")
	*widgetCount++
	writeUILabel(body, ids.Info3, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 96, 92, 128, 18, uiFlagVisible, "")
	*widgetCount++

	writeUILabel(body, ids.Col1, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 118, 86, 18, uiFlagVisible, "")
	*widgetCount++
	writeUILabel(body, ids.Col2, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 102, 118, 52, 18, uiFlagVisible, "")
	*widgetCount++
	writeUILabel(body, ids.Col3, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 154, 118, 70, 18, uiFlagVisible, "")
	*widgetCount++

	rows := petMountTableRowCount(target, tabKind)
	rowHeights := make([]int8, rows)
	for i := range rowHeights {
		rowHeights[i] = 22
	}
	mounts := collectPlayerMounts(target)
	hasActions = !readOnly && tabKind == petMountTabMountIdx && len(mounts) > 0 && ids.BtnRide > 0 && ids.BtnDetail > 0

	tableDownNB := uiNoNeighbor
	if hasActions {
		tableDownNB = relWidgetID(ids.FormBase, ids.BtnRide)
	}
	writeUITable(body, ids.Table, uiNoNeighbor, uiNoNeighbor, upNB, tableDownNB, 16, 136, 208, int16(rows*22), []int16{86, 52, 70}, rowHeights, uiFlagButton)
	*widgetCount++

	if hasActions {
		writeUILabel(body, ids.BtnRide, uiNoNeighbor, relWidgetID(ids.FormBase, ids.BtnDetail), relWidgetID(ids.FormBase, ids.Table), uiNoNeighbor, 24, 256, 90, 24, uiFlagButton, "骑乘/休息")
		*widgetCount++
		writeUILabel(body, ids.BtnDetail, relWidgetID(ids.FormBase, ids.BtnRide), uiNoNeighbor, relWidgetID(ids.FormBase, ids.Table), uiNoNeighbor, 126, 256, 90, 24, uiFlagButton, "查看详情")
		*widgetCount++
	}

	return relWidgetID(ids.FormBase, ids.Table), hasActions
}

func appendPetMountStyleFlags(pkt *protocol.Packet, ids petMountWidgetIDs) {
	plainIDs := []int32{ids.Avatar, ids.Info1, ids.Info2, ids.Info3, ids.Col1, ids.Col2, ids.Col3}
	pkt.AddByte(int8(len(plainIDs) + 2))
	for _, wid := range plainIDs {
		pkt.AddInt(wid)
		pkt.AddInt(skillPlainTextFlag)
		pkt.AddInt(1)
	}
	pkt.AddInt(ids.Table)
	pkt.AddInt(seePlayerPetMountRowFlag)
	pkt.AddInt(1)
	pkt.AddInt(ids.Table)
	pkt.AddInt(mohunExTableCellHighlightMask)
	pkt.AddInt(0)
}

func seePlayerRel(id int32) int8 {
	return int8(id - SeePlayerFormBase)
}

func isSeePlayerFormResource(resourceID int32) bool {
	return resourceID == SeePlayerFormID || (resourceID >= SeePlayerFormBase && resourceID < SeePlayerFormBase+1000)
}

func seePlayerTabResourceID(tab int) int32 {
	switch tab {
	case seePlayerTabDeedsIdx:
		return SeePlayerTabDeeds
	case seePlayerTabPetIdx:
		return SeePlayerTabPet
	case seePlayerTabMountIdx:
		return SeePlayerTabMount
	default:
		return SeePlayerTabBasic
	}
}

func writeSeePlayerTabHeader(body *bytes.Buffer, widgetCount *byte) {
	writeUILabel(body, SeePlayerTabBasic, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, seePlayerRel(SeePlayerTabDeeds), 16, 26, 48, 22, uiFlagButton, "基本")
	*widgetCount++
	writeUILabel(body, SeePlayerTabDeeds, uiNoNeighbor, uiNoNeighbor, seePlayerRel(SeePlayerTabBasic), seePlayerRel(SeePlayerTabPet), 68, 26, 48, 22, uiFlagButton, "事迹")
	*widgetCount++
	writeUILabel(body, SeePlayerTabPet, uiNoNeighbor, uiNoNeighbor, seePlayerRel(SeePlayerTabDeeds), seePlayerRel(SeePlayerTabMount), 120, 26, 48, 22, uiFlagButton, "宠物")
	*widgetCount++
	writeUILabel(body, SeePlayerTabMount, uiNoNeighbor, uiNoNeighbor, seePlayerRel(SeePlayerTabPet), uiNoNeighbor, 172, 26, 48, 22, uiFlagButton, "坐骑")
	*widgetCount++
}

// BuildSeePlayerUI 构建查询玩家界面（Form 18）布局
func BuildSeePlayerUI(tab int, subView int) []byte {
	return BuildSeePlayerUIForTarget(nil, tab, subView)
}

// BuildSeePlayerUIForTarget 按目标玩家坐骑与宠物数据构建查询玩家界面（Form 18）布局
func BuildSeePlayerUIForTarget(target *Player, tab int, subView int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte
	var focus int8

	if subView == seePlayerSubViewMohun || subView == seePlayerSubViewMountDetail || subView == seePlayerSubViewPetDetail {
		writeUIRichText(body, SeePlayerSubBody, 16, 28, 208, 256, uiFlagVisible, "")
		widgetCount++
		focus = seePlayerRel(SeePlayerSubBody)
	} else if tab == seePlayerTabBasicIdx {
		writeSeePlayerTabHeader(body, &widgetCount)

		leftCols := []int16{22, 22}
		leftRows := []int8{22, 22, 22}
		writeUITable(body, SeePlayerEquipLeftTable, seePlayerRel(SeePlayerTabBasic), seePlayerRel(SeePlayerBtnGift), uiNoNeighbor, seePlayerRel(SeePlayerEquipMidTable), 16, 54, 44, 66, leftCols, leftRows, uiFlagButton)
		widgetCount++

		writeUITable(body, SeePlayerEquipMidTable, seePlayerRel(SeePlayerTabBasic), seePlayerRel(SeePlayerBtnGift), seePlayerRel(SeePlayerEquipLeftTable), seePlayerRel(SeePlayerEquipRightTable), 88, 98, 22, 22, []int16{22}, []int8{22}, uiFlagButton)
		widgetCount++

		rightCols := []int16{22, 22, 22}
		rightRows := []int8{22, 22, 22}
		writeUITable(body, SeePlayerEquipRightTable, seePlayerRel(SeePlayerTabMount), seePlayerRel(SeePlayerBtnTeam), seePlayerRel(SeePlayerEquipMidTable), uiNoNeighbor, 158, 54, 66, 66, rightCols, rightRows, uiFlagButton)
		widgetCount++

		writeUITable(body, SeePlayerBadgeTable, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 122, 56, 22, 22, []int16{22}, []int8{22}, uiFlagVisible)
		widgetCount++

		writeUILabel(body, SeePlayerAvatarWidget, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 68, 52, 54, 46, uiFlagVisible, "")
		widgetCount++

		writeUILabel(body, SeePlayerInfoName, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 124, 208, 16, uiFlagVisible, "")
		widgetCount++
		writeUILabel(body, SeePlayerInfoRace, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 140, 104, 16, uiFlagVisible, "")
		widgetCount++
		writeUILabel(body, SeePlayerInfoTitle, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 122, 140, 106, 16, uiFlagVisible, "")
		widgetCount++
		writeUILabel(body, SeePlayerInfoSect, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 156, 104, 16, uiFlagVisible, "")
		widgetCount++
		writeUILabel(body, SeePlayerInfoSpouse, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 122, 156, 106, 16, uiFlagVisible, "")
		widgetCount++
		writeUILabel(body, SeePlayerInfoLevel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 172, 104, 16, uiFlagVisible, "")
		widgetCount++
		writeUILabel(body, SeePlayerInfoReinc, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 122, 172, 106, 16, uiFlagVisible, "")
		widgetCount++
		writeUILabel(body, SeePlayerInfoPower, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 16, 188, 104, 16, uiFlagVisible, "")
		widgetCount++
		writeUILabel(body, SeePlayerInfoGuild, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 122, 188, 106, 16, uiFlagVisible, "")
		widgetCount++

		writeUILabel(body, SeePlayerBtnGift, seePlayerRel(SeePlayerEquipLeftTable), seePlayerRel(SeePlayerBtnFriend), uiNoNeighbor, seePlayerRel(SeePlayerBtnTeam), 32, 210, 84, 22, uiFlagButton, "赠送礼物")
		widgetCount++
		writeUILabel(body, SeePlayerBtnTeam, seePlayerRel(SeePlayerEquipRightTable), seePlayerRel(SeePlayerBtnBlock), seePlayerRel(SeePlayerBtnGift), uiNoNeighbor, 124, 210, 84, 22, uiFlagButton, "邀请组队")
		widgetCount++
		writeUILabel(body, SeePlayerBtnFriend, seePlayerRel(SeePlayerBtnGift), seePlayerRel(SeePlayerBtnChat), uiNoNeighbor, seePlayerRel(SeePlayerBtnBlock), 32, 235, 84, 22, uiFlagButton, "加为好友")
		widgetCount++
		writeUILabel(body, SeePlayerBtnBlock, seePlayerRel(SeePlayerBtnTeam), seePlayerRel(SeePlayerBtnMohun), seePlayerRel(SeePlayerBtnFriend), uiNoNeighbor, 124, 235, 84, 22, uiFlagButton, "加黑名单")
		widgetCount++
		writeUILabel(body, SeePlayerBtnChat, seePlayerRel(SeePlayerBtnFriend), uiNoNeighbor, uiNoNeighbor, seePlayerRel(SeePlayerBtnMohun), 32, 260, 84, 22, uiFlagButton, "私聊")
		widgetCount++
		writeUILabel(body, SeePlayerBtnMohun, seePlayerRel(SeePlayerBtnBlock), uiNoNeighbor, seePlayerRel(SeePlayerBtnChat), uiNoNeighbor, 124, 260, 84, 22, uiFlagButton, "法宝魔魂")
		widgetCount++

		focus = seePlayerRel(SeePlayerEquipLeftTable)
	} else if tab == seePlayerTabPetIdx || tab == seePlayerTabMountIdx {
		writeSeePlayerTabHeader(body, &widgetCount)
		tabKind := petMountTabPetIdx
		if tab == seePlayerTabMountIdx {
			tabKind = petMountTabMountIdx
		}
		writePetMountSharedWidgets(body, &widgetCount, seePlayerPetMountIDs, target, tabKind, true, seePlayerRel(seePlayerTabResourceID(tab)))
		focus = seePlayerRel(seePlayerTabResourceID(tab))
	} else {
		writeSeePlayerTabHeader(body, &widgetCount)
		writeUIRichText(body, SeePlayerSubBody, 16, 56, 208, 228, uiFlagVisible, "")
		widgetCount++
		focus = seePlayerRel(seePlayerTabResourceID(tab))
	}

	writeUILabel(body, SeePlayerSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, SeePlayerSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	writeUIFormHeader(out, SeePlayerFormBase, 1, SkillFormWidth, SkillFormHeight, focus, seePlayerRel(SeePlayerSoftLeft), seePlayerRel(SeePlayerSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// BuildPetMountUI 构建宠物与坐骑界面（Form 190）布局，与 Form 18 宠物坐骑页共用视图结构
func BuildPetMountUI(target *Player, tab int, detailOpen bool) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte
	var focus int8

	if detailOpen {
		writeUIRichText(body, PetMountSubBody, 16, 28, 208, 256, uiFlagVisible, "")
		widgetCount++
		focus = petMountRel(PetMountSubBody)
	} else {
		writeUILabel(body, PetMountTabPet, uiNoNeighbor, petMountRel(PetMountTabMount), uiNoNeighbor, petMountRel(PetMountTable), 26, 26, 78, 22, uiFlagButton, "宠物")
		widgetCount++
		writeUILabel(body, PetMountTabMount, petMountRel(PetMountTabPet), uiNoNeighbor, uiNoNeighbor, petMountRel(PetMountTable), 136, 26, 78, 22, uiFlagButton, "坐骑")
		widgetCount++

		upNB := petMountRel(PetMountTabPet)
		if tab == petMountTabMountIdx {
			upNB = petMountRel(PetMountTabMount)
		}
		writePetMountSharedWidgets(body, &widgetCount, ownPetMountIDs, target, tab, false, upNB)
		focus = upNB
	}

	writeUILabel(body, PetMountSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, PetMountSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	writeUIFormHeader(out, PetMountFormBase, 1, SkillFormWidth, SkillFormHeight, focus, petMountRel(PetMountSoftLeft), petMountRel(PetMountSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

func petMountStyleFlagsPacket(tab int, detailOpen bool) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(PetMountFormID)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)

	if detailOpen {
		pkt.AddByte(0)
		pkt.AddByte(0)
		pkt.AddByte(0)
		return pkt
	}

	appendPetMountStyleFlags(pkt, ownPetMountIDs)
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

func seePlayerStyleFlagsPacket(tab int, subView int) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(SeePlayerFormID)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)

	if subView != seePlayerSubViewMain {
		pkt.AddByte(0)
		pkt.AddByte(0)
		pkt.AddByte(0)
		return pkt
	}

	if tab == seePlayerTabPetIdx || tab == seePlayerTabMountIdx {
		appendPetMountStyleFlags(pkt, seePlayerPetMountIDs)
		pkt.AddByte(0)
		pkt.AddByte(0)
		return pkt
	}

	if tab != seePlayerTabBasicIdx {
		pkt.AddByte(0)
		pkt.AddByte(0)
		pkt.AddByte(0)
		return pkt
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

	flagCount := int8(2 + len(equipTables) + len(infoLabels)*2)
	pkt.AddByte(flagCount)
	pkt.AddInt(SeePlayerAvatarWidget)
	pkt.AddInt(skillPlainTextFlag)
	pkt.AddInt(1)
	pkt.AddInt(SeePlayerBadgeTable)
	pkt.AddInt(wuhunTableNoGridFlag)
	pkt.AddInt(1)
	for _, tid := range equipTables {
		pkt.AddInt(tid)
		pkt.AddInt(seePlayerEquipTableFlag)
		pkt.AddInt(1)
	}
	for _, id := range infoLabels {
		pkt.AddInt(id)
		pkt.AddInt(skillPlainTextFlag)
		pkt.AddInt(1)
		pkt.AddInt(id)
		pkt.AddInt(skillCenterAlignFlag)
		pkt.AddInt(0)
	}
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

func (s *GameSession) sendSeePlayerText(widgetID int32, text string) {
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(widgetID)
	pkt.AddShort(1)
	pkt.AddString(text)
	_ = s.SendPacket(pkt)
}

func formatSeePlayerEquipCells(target *Player, slots []EquipSlot, emptyFrames []int) string {
	cells := make([]string, len(slots))
	var equipMap map[int16]*Item
	if target != nil && target.Equipment != nil {
		target.Equipment.mu.RLock()
		equipMap = make(map[int16]*Item, len(target.Equipment.Slots))
		for k, v := range target.Equipment.Slots {
			equipMap[k] = v
		}
		target.Equipment.mu.RUnlock()
	}

	for i, slot := range slots {
		emptyCell := "&"
		if i < len(emptyFrames) && emptyFrames[i] >= 0 {
			emptyCell = fmt.Sprintf("%%5801616@%d@%d@0", emptyFrames[i], seePlayerEquipClickUpID)
		}
		if slot == EquipSlotNone || equipMap == nil {
			cells[i] = emptyCell
			continue
		}
		item := equipMap[int16(slot)]
		if item == nil {
			cells[i] = emptyCell
			continue
		}
		item.SyncMetaFromTemplate()
		qTier := item.Quality
		if qTier < config.QualityCommon {
			qTier = config.QualityCommon
		}
		clientProto := config.ClientPrototypeID(item.TemplateID, qTier)
		// 已穿戴装备槽设 upID=0 触发客户端弹出“查看”菜单
		cells[i] = fmt.Sprintf("#%d@0@0@%d", uint32(clientProto), item.InstanceID)
	}
	return strings.Join(cells, "_@")
}

// newSeePlayerEquipPhotoPacket 构建查询玩家合并外观包（OpCode 1603 SubCmd 3），避免多包分拆重置骨架
func newSeePlayerEquipPhotoPacket(target *Player) *protocol.Packet {
	if target == nil || target.CharID <= 0 {
		return nil
	}
	wingEquipped, mainID, mirrorID, accentID := resolvePlayerWingAppearance(target)
	armor := resolvePlayerArmorAppearance(target)
	weaponClass, weaponImg, weaponEff := resolvePlayerWeaponAppearance(target)

	prof := weaponClass
	if weaponImg <= 0 {
		prof = defaultSpriteWeaponClass(target.SpriteID)
	}
	if prof < SectWushuang || prof > SectTianxuan {
		prof = SectShushan
	}

	type layerPair struct {
		pos int8
		id  int32
	}
	pairs := make([]layerPair, 0, 10)
	if wingEquipped {
		pairs = append(pairs,
			layerPair{pos: 17, id: mainID},
			layerPair{pos: 40, id: mirrorID},
			layerPair{pos: 41, id: accentID},
		)
	}
	pairs = append(pairs,
		layerPair{pos: int8(EquipSlotArmor), id: armor.ArmorID},
		layerPair{pos: int8(EquipSlotBelt), id: armor.BeltID},
		layerPair{pos: int8(EquipSlotPants), id: armor.PantsID},
		layerPair{pos: int8(EquipSlotCloak), id: armor.CloakID},
		layerPair{pos: int8(EquipSlotGloves), id: armor.GlovesID},
		layerPair{pos: int8(EquipSlotWeapon), id: weaponImg},
		layerPair{pos: 16, id: weaponEff},
	)

	posture := int8(0)
	if wingEquipped {
		posture = 2
	}

	pkt := protocol.NewPacket(protocol.OpAppearance)
	pkt.AddByte(3)
	pkt.AddInt(target.CharID)
	pkt.AddByte(prof)
	pkt.AddByte(int8(len(pairs)))
	for _, pair := range pairs {
		pkt.AddByte(pair.pos)
		pkt.AddInt(pair.id)
	}
	pkt.AddByte(posture)
	return pkt
}

func (s *GameSession) resolveInspectTargetPlayer(charID int32, name string) *Player {
	trimmedName := strings.TrimSpace(name)
	if s.player != nil {
		if charID > 0 && s.player.CharID == charID {
			return s.player
		}
		if charID <= 0 && trimmedName != "" && s.player.Name == trimmedName {
			return s.player
		}
	}

	if charID > 0 {
		if p, ok := OnlinePlayers.FindPlayerByCharID(charID); ok && p != nil {
			return p
		}
		if sess, ok := GlobalSceneHub.GetSession(charID); ok && sess != nil && sess.player != nil {
			return sess.player
		}
		if GlobalStore != nil {
			if rec, err := GlobalStore.GetCharacter(charID); err == nil && rec != nil {
				if loaded, loadErr := NewPlayerFromRecord(rec); loadErr == nil && loaded != nil {
					return loaded
				}
			}
		}
		return nil
	}

	if trimmedName != "" {
		if p, ok := OnlinePlayers.FindPlayerByName(trimmedName); ok && p != nil {
			return p
		}
		if entry, ok := GlobalSceneHub.FindEntryByName(trimmedName); ok && entry.session != nil && entry.session.player != nil {
			return entry.session.player
		}
		if GlobalStore != nil {
			if rec, err := GlobalStore.GetCharacterByName(trimmedName); err == nil && rec != nil {
				if loaded, loadErr := NewPlayerFromRecord(rec); loadErr == nil && loaded != nil {
					return loaded
				}
			}
		}
	}
	return nil
}

func formatSeePlayerDeedsText(target *Player) string {
	if target == nil {
		return ""
	}
	pb := ComputePlayerPowerBreakdown(target)
	badgeName := StrengthBadgeName(StrengthBadgeFromPower(pb.GrandTotal))
	lines := []string{
		fmt.Sprintf("*9【%s】人物事迹", target.Name),
		fmt.Sprintf("*9当前等级：*0%d 级（%d转）", target.Level, target.Reincarnation),
		fmt.Sprintf("*9门派出身：*0%s · %s", target.RaceName(), target.SectName()),
		fmt.Sprintf("*9综合实力：*6%d（%s阶）", pb.GrandTotal, badgeName),
		fmt.Sprintf("*9基础实力：*0%d   *9额外实力：*0%d", pb.BaseTotal, pb.ExtraTotal),
		fmt.Sprintf("*9武魂修行：*0+%d   *9魔魂修行：*0+%d", pb.WuhunLevelPower, pb.MohunCountPower+pb.MohunQualityPower+pb.MohunLevelPower),
		fmt.Sprintf("*9气血 / 法力：*2%d / %d", target.TotalStats.MaxHP, target.TotalStats.MaxMP),
		fmt.Sprintf("*9物攻 / 法攻：*0%d / %d", target.TotalStats.PhysAtk, target.TotalStats.MagAtk),
		fmt.Sprintf("*9物防 / 法防：*0%d / %d", target.TotalStats.PhysDef, target.TotalStats.MagDef),
	}
	return strings.Join(lines, "_")
}

func formatSeePlayerMohunText(target *Player) string {
	if target == nil {
		return ""
	}
	lines := []string{
		fmt.Sprintf("*9【%s】法宝与魔魂一览", target.Name),
	}

	var talisman *Item
	if target.Equipment != nil {
		target.Equipment.mu.RLock()
		talisman = target.Equipment.Slots[int16(EquipSlotTalisman)]
		target.Equipment.mu.RUnlock()
	}
	if talisman != nil {
		lines = append(lines, fmt.Sprintf("*9佩戴法宝：*5%s（%d品 %d级 %d孔）", talisman.Name, talisman.Quality, talisman.RequiredLevel, talisman.SocketCount))
	} else {
		lines = append(lines, "*9佩戴法宝：*0暂未穿戴")
	}

	ms := target.EnsureMohun()
	lines = append(lines, "*9人物已镶嵌魔魂：")
	equippedOrbs := 0
	for i := 0; i < MohunEquipSlotCount; i++ {
		orb := ms.Equipped[i]
		if orb == nil {
			continue
		}
		equippedOrbs++
		lines = append(lines, fmt.Sprintf("*0  %d号位：%s（%d级 %s）", i+1, orb.Name, orb.Level, FormatMohunStatDesc(orb)))
	}
	if equippedOrbs == 0 {
		lines = append(lines, "*0  暂未装配魔魂珠")
	}

	ws := target.EnsureMartialSoul()
	tier := WuhunSetTier(ws.SlotStars)
	totalStars := 0
	for _, star := range ws.SlotStars {
		totalStars += int(star)
	}
	lines = append(lines, fmt.Sprintf("*9武魂共鸣：*0累计 %d 星（%d阶共鸣）", totalStars, tier))
	return strings.Join(lines, "_")
}

func findOnlineSessionForPlayer(target *Player) *GameSession {
	if target == nil {
		return nil
	}
	if target.CharID > 0 {
		if sess, ok := GlobalSceneHub.GetSession(target.CharID); ok && sess != nil && !sess.isClosed() {
			return sess
		}
	}
	if OnlinePlayers != nil {
		OnlinePlayers.mu.RLock()
		if target.AccountID > 0 {
			if sess := OnlinePlayers.sessions[target.AccountID]; sess != nil && !sess.isClosed() {
				if sess.player == target || (target.CharID > 0 && sess.player != nil && sess.player.CharID == target.CharID) {
					OnlinePlayers.mu.RUnlock()
					return sess
				}
			}
		}
		for _, sess := range OnlinePlayers.sessions {
			if sess != nil && !sess.isClosed() && sess.player != nil &&
				((target.CharID > 0 && sess.player.CharID == target.CharID) || sess.player == target) {
				OnlinePlayers.mu.RUnlock()
				return sess
			}
		}
		OnlinePlayers.mu.RUnlock()
	}
	return nil
}

func formatMountBonusBrief(m *Mount) string {
	if m == nil {
		return "无"
	}
	b := m.StatBonus
	var parts []string
	if b.Speed > 0 {
		parts = append(parts, fmt.Sprintf("速+%d", b.Speed))
	}
	if b.MaxHP > 0 {
		parts = append(parts, fmt.Sprintf("血+%d", b.MaxHP))
	}
	if b.PhysAtk > 0 {
		parts = append(parts, fmt.Sprintf("物攻+%d", b.PhysAtk))
	}
	if b.MagAtk > 0 {
		parts = append(parts, fmt.Sprintf("法攻+%d", b.MagAtk))
	}
	if b.PhysDef > 0 {
		parts = append(parts, fmt.Sprintf("物防+%d", b.PhysDef))
	}
	if b.MagDef > 0 {
		parts = append(parts, fmt.Sprintf("法防+%d", b.MagDef))
	}
	if len(parts) == 0 {
		return "基础"
	}
	if len(parts) > 2 {
		parts = parts[:2]
	}
	return strings.Join(parts, " ")
}

func formatSeePlayerMountDetailText(target *Player, idx int) string {
	if target == nil {
		return ""
	}
	mounts := collectPlayerMounts(target)
	if len(mounts) == 0 {
		return fmt.Sprintf("*9【%s】坐骑详情__*0对方当前暂未拥有坐骑。", target.Name)
	}
	if idx < 0 || idx >= len(mounts) {
		idx = 0
	}
	m := mounts[idx]
	statusText := "休息中"
	if m.IsRiding || (target.CurrentMount != nil && (target.CurrentMount == m || (m.MountID > 0 && target.CurrentMount.MountID == m.MountID))) {
		statusText = "骑乘中"
	}
	b := m.StatBonus
	lines := []string{
		fmt.Sprintf("*9【%s】坐骑属性详情", target.Name),
		fmt.Sprintf("*9坐骑名称：*6%s", m.Name),
		fmt.Sprintf("*9当前状态：*3%s", statusText),
		fmt.Sprintf("*9气血 / 法力加成：*0+%d / +%d", b.MaxHP, b.MaxMP),
		fmt.Sprintf("*9物攻 / 法攻加成：*0+%d / +%d", b.PhysAtk, b.MagAtk),
		fmt.Sprintf("*9物防 / 法防加成：*0+%d / +%d", b.PhysDef, b.MagDef),
		fmt.Sprintf("*9速度加成：*0+%d", b.Speed),
	}
	return strings.Join(lines, "_")
}

func formatSeePlayerPetDetailText(target *Player) string {
	if target == nil {
		return ""
	}
	target.RecalculatePetStats()
	cult := target.PetCultivations
	ms := target.EnsureMohun()
	lines := []string{
		fmt.Sprintf("*9【%s】宠物与修炼详情", target.Name),
	}
	if activePet := target.ActivePet(); activePet != nil {
		st := activePet.TotalStats
		lines = append(lines,
			fmt.Sprintf("*9出战宠物：*6%s（%d级）", activePet.Name, activePet.Level),
			fmt.Sprintf("*9气血：*2%d / %d", activePet.HP, activePet.MaxHP),
			fmt.Sprintf("*9物攻 / 法攻：*0%d / %d", st.PhysAtk, st.MagAtk),
			fmt.Sprintf("*9物防 / 法防：*0%d / %d", st.PhysDef, st.MagDef),
		)
	} else if len(target.Pets) > 0 && target.Pets[0] != nil {
		pet := target.Pets[0]
		st := pet.TotalStats
		lines = append(lines,
			fmt.Sprintf("*9携带宠物：*0%s（休息中，%d级）", pet.Name, pet.Level),
			fmt.Sprintf("*9气血：*2%d / %d", pet.HP, pet.MaxHP),
			fmt.Sprintf("*9物攻 / 法攻：*0%d / %d", st.PhysAtk, st.MagAtk),
			fmt.Sprintf("*9物防 / 法防：*0%d / %d", st.PhysDef, st.MagDef),
		)
	} else {
		lines = append(lines, "*9出战宠物：*0暂无出战宠物")
	}
	lines = append(lines,
		fmt.Sprintf("*9宠物修炼：*0攻法%d级  物防%d级  法防%d级  抗封%d级", cult.AttackLevel, cult.DefenseLevel, cult.MagDefLevel, cult.SealResLevel),
		"*9宠物魔魂装配：",
	)
	equippedCount := 0
	for i := 0; i < MohunEquipSlotCount; i++ {
		orb := ms.PetEquipped[i]
		if orb == nil {
			continue
		}
		equippedCount++
		lines = append(lines, fmt.Sprintf("*0  %d号位：%s（%d级 %s）", i+1, orb.Name, orb.Level, FormatMohunStatDesc(orb)))
	}
	if equippedCount == 0 {
		lines = append(lines, "*0  暂未装配宠物魔魂")
	}
	return strings.Join(lines, "_")
}

func (s *GameSession) populatePetMountSharedView(ids petMountWidgetIDs, target *Player, tabKind int) {
	if target == nil {
		return
	}
	if tabKind == petMountTabMountIdx {
		mounts := collectPlayerMounts(target)
		s.sendSeePlayerText(ids.Col1, "9名称")
		s.sendSeePlayerText(ids.Col2, "9状态")
		s.sendSeePlayerText(ids.Col3, "9属性")

		if len(mounts) == 0 {
			s.sendSeePlayerText(ids.Avatar, "0无坐骑")
			s.sendSeePlayerText(ids.Info1, "*9当前坐骑：*0未骑乘")
			s.sendSeePlayerText(ids.Info2, "*9骑乘状态：*0无坐骑")
			s.sendSeePlayerText(ids.Info3, "*9拥有坐骑：*00 匹")
			row := []string{
				fmt.Sprintf("0暂无坐骑@%d@1", seePlayerEquipClickUpID),
				fmt.Sprintf("0—@%d@1", seePlayerEquipClickUpID),
				fmt.Sprintf("0无加成@%d@1", seePlayerEquipClickUpID),
			}
			s.sendSeePlayerText(ids.Table, strings.Join(row, "_@"))
			return
		}

		activeMount := target.CurrentMount
		if activeMount == nil {
			activeMount = mounts[0]
		}
		if activeMount.SpriteID > 0 {
			s.sendSeePlayerText(ids.Avatar, fmt.Sprintf("^%d@0@0@0", activeMount.SpriteID))
		} else {
			s.sendSeePlayerText(ids.Avatar, "6坐骑")
		}
		ridingCount := 0
		for _, m := range mounts {
			if m.IsRiding || (target.CurrentMount != nil && (target.CurrentMount == m || (m.MountID > 0 && target.CurrentMount.MountID == m.MountID))) {
				ridingCount++
			}
		}
		if target.CurrentMount != nil {
			s.sendSeePlayerText(ids.Info1, fmt.Sprintf("*9当前坐骑：*6%s", target.CurrentMount.Name))
			s.sendSeePlayerText(ids.Info2, "*9骑乘状态：*3骑乘中")
		} else {
			s.sendSeePlayerText(ids.Info1, fmt.Sprintf("*9展示坐骑：*0%s", activeMount.Name))
			s.sendSeePlayerText(ids.Info2, "*9骑乘状态：*0休息中")
		}
		s.sendSeePlayerText(ids.Info3, fmt.Sprintf("*9拥有坐骑：*0%d 匹（%d骑乘）", len(mounts), ridingCount))

		limit := len(mounts)
		if limit > petMountMaxVisibleRows {
			limit = petMountMaxVisibleRows
		}
		cells := make([]string, 0, limit*petMountTableCols)
		for i := 0; i < limit; i++ {
			m := mounts[i]
			isRiding := m.IsRiding || (target.CurrentMount != nil && (target.CurrentMount == m || (m.MountID > 0 && target.CurrentMount.MountID == m.MountID)))
			colorDigit := "0"
			stateLabel := "休息"
			if isRiding {
				colorDigit = "6"
				stateLabel = "骑乘"
			}
			cells = append(cells,
				fmt.Sprintf("%s%s@%d@%d", colorDigit, m.Name, seePlayerEquipClickUpID, i+1),
				fmt.Sprintf("%s%s@%d@%d", colorDigit, stateLabel, seePlayerEquipClickUpID, i+1),
				fmt.Sprintf("0%s@%d@%d", formatMountBonusBrief(m), seePlayerEquipClickUpID, i+1),
			)
		}
		s.sendSeePlayerText(ids.Table, strings.Join(cells, "_@"))
		return
	}

	target.RecalculatePetStats()
	ms := target.EnsureMohun()
	petMohunCount := 0
	for _, orb := range ms.PetEquipped {
		if orb != nil {
			petMohunCount++
		}
	}
	cult := target.PetCultivations
	s.sendSeePlayerText(ids.Col1, "9宠物")
	s.sendSeePlayerText(ids.Col2, "9状态")
	s.sendSeePlayerText(ids.Col3, "9魔魂/修炼")

	if len(target.Pets) == 0 {
		s.sendSeePlayerText(ids.Avatar, "9宠物")
		s.sendSeePlayerText(ids.Info1, "*9出战宠物：*0暂无出战")
		s.sendSeePlayerText(ids.Info2, fmt.Sprintf("*9宠物魔魂：*6%d / %d 颗", petMohunCount, MohunEquipSlotCount))
		s.sendSeePlayerText(ids.Info3, fmt.Sprintf("*9宠物修炼：*0攻%d 防%d 法%d 抗%d", cult.AttackLevel, cult.DefenseLevel, cult.MagDefLevel, cult.SealResLevel))
		row := []string{
			fmt.Sprintf("0出战宠物栏@%d@1", seePlayerEquipClickUpID),
			fmt.Sprintf("0未出战@%d@1", seePlayerEquipClickUpID),
			fmt.Sprintf("6魔魂%d颗@%d@1", petMohunCount, seePlayerEquipClickUpID),
		}
		s.sendSeePlayerText(ids.Table, strings.Join(row, "_@"))
		return
	}

	activePet := target.ActivePet()
	displayPet := activePet
	if displayPet == nil {
		displayPet = target.Pets[0]
	}
	if displayPet != nil && displayPet.ModelID > 0 {
		s.sendSeePlayerText(ids.Avatar, fmt.Sprintf("^%d@0@0@0", displayPet.ModelID))
	} else {
		s.sendSeePlayerText(ids.Avatar, "9宠物")
	}
	if activePet != nil {
		s.sendSeePlayerText(ids.Info1, fmt.Sprintf("*9出战宠物：*6%s", activePet.Name))
	} else {
		s.sendSeePlayerText(ids.Info1, "*9出战宠物：*0休息中")
	}
	s.sendSeePlayerText(ids.Info2, fmt.Sprintf("*9宠物魔魂：*6%d / %d 颗", petMohunCount, MohunEquipSlotCount))
	if displayPet != nil {
		s.sendSeePlayerText(ids.Info3, fmt.Sprintf("*9气血/攻击：*0%d / %d", displayPet.MaxHP, displayPet.TotalStats.PhysAtk))
	} else {
		s.sendSeePlayerText(ids.Info3, fmt.Sprintf("*9宠物修炼：*0攻%d 防%d 法%d 抗%d", cult.AttackLevel, cult.DefenseLevel, cult.MagDefLevel, cult.SealResLevel))
	}

	limit := len(target.Pets)
	if limit > petMountMaxVisibleRows {
		limit = petMountMaxVisibleRows
	}
	cells := make([]string, 0, limit*petMountTableCols)
	for i := 0; i < limit; i++ {
		pet := target.Pets[i]
		if pet == nil {
			continue
		}
		colorDigit := "0"
		stateLabel := "休息"
		if pet.Active {
			colorDigit = "6"
			stateLabel = "出战"
		}
		cells = append(cells,
			fmt.Sprintf("%s%s@%d@%d", colorDigit, pet.Name, seePlayerEquipClickUpID, i+1),
			fmt.Sprintf("%s%s@%d@%d", colorDigit, stateLabel, seePlayerEquipClickUpID, i+1),
			fmt.Sprintf("6魔魂%d颗@%d@%d", petMohunCount, seePlayerEquipClickUpID, i+1),
		)
	}
	s.sendSeePlayerText(ids.Table, strings.Join(cells, "_@"))
}

func (s *GameSession) refreshSeePlayerView(target *Player) {
	if s.player == nil || target == nil {
		return
	}
	target.RecalculateStats()
	pb := ComputePlayerPowerBreakdown(target)
	badge := StrengthBadgeFromPower(pb.GrandTotal)

	s.sendSeePlayerText(SeePlayerFormBase, "查询玩家_@确定_@返回")

	if s.seePlayerUI.subView == seePlayerSubViewMohun {
		s.sendSeePlayerText(SeePlayerSubBody, formatSeePlayerMohunText(target))
		return
	}
	if s.seePlayerUI.subView == seePlayerSubViewMountDetail {
		st := s.getPetMountState()
		s.sendSeePlayerText(SeePlayerFormBase, "坐骑详情_@_@返回")
		s.sendSeePlayerText(SeePlayerSubBody, formatSeePlayerMountDetailText(target, st.selectedIndex))
		return
	}
	if s.seePlayerUI.subView == seePlayerSubViewPetDetail {
		s.sendSeePlayerText(SeePlayerFormBase, "宠物详情_@_@返回")
		s.sendSeePlayerText(SeePlayerSubBody, formatSeePlayerPetDetailText(target))
		return
	}

	tabSpecs := []struct {
		id    int32
		idx   int
		label string
	}{
		{SeePlayerTabBasic, seePlayerTabBasicIdx, "基本"},
		{SeePlayerTabDeeds, seePlayerTabDeedsIdx, "事迹"},
		{SeePlayerTabPet, seePlayerTabPetIdx, "宠物"},
		{SeePlayerTabMount, seePlayerTabMountIdx, "坐骑"},
	}
	for _, spec := range tabSpecs {
		prefix := "0"
		if spec.idx == s.seePlayerUI.tab {
			prefix = "6"
		}
		s.sendSeePlayerText(spec.id, prefix+spec.label)
	}

	switch s.seePlayerUI.tab {
	case seePlayerTabDeedsIdx:
		s.sendSeePlayerText(SeePlayerSubBody, formatSeePlayerDeedsText(target))
		return
	case seePlayerTabPetIdx:
		s.populatePetMountSharedView(seePlayerPetMountIDs, target, petMountTabPetIdx)
		return
	case seePlayerTabMountIdx:
		s.populatePetMountSharedView(seePlayerPetMountIDs, target, petMountTabMountIdx)
		return
	}

	spriteID := target.SpriteID
	if spriteID <= 0 {
		spriteID = 100411
	}
	titleText := target.Title
	if titleText == "" {
		titleText = "无"
	}
	spouseText := target.Social.Spouse
	if spouseText == "" {
		spouseText = "无"
	}
	guildText := target.Social.GuildName
	if guildText == "" {
		guildText = "无"
	}

	s.sendSeePlayerText(SeePlayerEquipLeftTable, formatSeePlayerEquipCells(target, seePlayerLeftSlots, seePlayerLeftEmptyFrames))
	s.sendSeePlayerText(SeePlayerEquipMidTable, formatSeePlayerEquipCells(target, seePlayerMidSlots, seePlayerMidEmptyFrames))
	s.sendSeePlayerText(SeePlayerEquipRightTable, formatSeePlayerEquipCells(target, seePlayerRightSlots, seePlayerRightEmptyFrames))
	s.sendSeePlayerText(SeePlayerBadgeTable, fmt.Sprintf("%%5961515@%d", badge))
	s.sendSeePlayerText(SeePlayerAvatarWidget, fmt.Sprintf("^%d@0@0@0", spriteID))

	s.sendSeePlayerText(SeePlayerInfoName, fmt.Sprintf("0名称：  %s", target.Name))
	s.sendSeePlayerText(SeePlayerInfoRace, fmt.Sprintf("0种族：  %s", target.RaceName()))
	s.sendSeePlayerText(SeePlayerInfoTitle, fmt.Sprintf("0称号：  %s", titleText))
	s.sendSeePlayerText(SeePlayerInfoSect, fmt.Sprintf("0门派：  %s", target.SectName()))
	s.sendSeePlayerText(SeePlayerInfoSpouse, fmt.Sprintf("0配偶：  %s", spouseText))
	s.sendSeePlayerText(SeePlayerInfoLevel, fmt.Sprintf("0等级：  %d", target.Level))
	s.sendSeePlayerText(SeePlayerInfoReinc, fmt.Sprintf("0转世：  %d转", target.Reincarnation))
	s.sendSeePlayerText(SeePlayerInfoPower, fmt.Sprintf("0实力：  %d", pb.GrandTotal))
	s.sendSeePlayerText(SeePlayerInfoGuild, fmt.Sprintf("0帮派：  %s", guildText))

	if appearPkt := newSeePlayerEquipPhotoPacket(target); appearPkt != nil {
		_ = s.SendPacket(appearPkt)
	}
}

func (s *GameSession) openSeePlayerView(target *Player, tab int, subView int) bool {
	if s == nil || s.player == nil || target == nil {
		return false
	}
	if tab < seePlayerTabBasicIdx || tab > seePlayerTabMountIdx {
		tab = seePlayerTabBasicIdx
	}

	s.closeMutuallyExclusivePanels()
	s.seePlayerUI.pageOpen = true
	s.seePlayerUI.tab = tab
	s.seePlayerUI.subView = subView
	s.seePlayerUI.targetID = target.CharID
	s.seePlayerUI.targetName = target.Name

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(SeePlayerFormID)
	_ = s.SendPacket(closeOld)

	zipBytes := ZipStoredBytes("18.ui", BuildSeePlayerUIForTarget(target, tab, subView))
	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(SeePlayerFormID)
	if tab == seePlayerTabBasicIdx && subView == seePlayerSubViewMain {
		openPkt.AddByte(1)
		openPkt.AddString("查看@1")
	} else {
		openPkt.AddByte(0)
	}
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(seePlayerStyleFlagsPacket(tab, subView))
	s.refreshSeePlayerView(target)
	return true
}

// OpenSeePlayerPanel 打开查询玩家面板（Form 18）
func (s *GameSession) OpenSeePlayerPanel(targetCharID int32, targetName string) bool {
	if s == nil || s.player == nil {
		return false
	}
	target := s.resolveInspectTargetPlayer(targetCharID, targetName)
	if target == nil {
		s.SendFloatingNotice("未能找到该玩家的信息")
		return false
	}
	if !s.openSeePlayerView(target, seePlayerTabBasicIdx, seePlayerSubViewMain) {
		return false
	}
	if target != s.player && target.CharID != s.player.CharID {
		if targetSess := findOnlineSessionForPlayer(target); targetSess != nil {
			targetSess.SendPrivateSystemNotice(target.Name, fmt.Sprintf("*0%s正在查看你的装备", s.player.Name))
		}
	}
	return true
}

func (s *GameSession) closeSeePlayerPanel() {
	s.seePlayerUI.reset()
	s.clearMohunInspectState()

	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(5)
	closePkt.AddInt(SeePlayerFormID)
	_ = s.SendPacket(closePkt)
}

func (s *GameSession) handleSeePlayerEquipTableClick(pkt *protocol.Packet, target *Player, slots []EquipSlot, extra int32) {
	if s.player == nil || target == nil || target.Equipment == nil {
		return
	}

	actionCode := int32(0)
	if pkt != nil && len(pkt.Elements) >= 7 {
		if aVal, ok := pkt.GetInteger(6); ok {
			actionCode = int32(aVal)
		}
	}

	var clicked *Item
	target.Equipment.mu.RLock()
	if len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok {
			idx := int(cellVal)
			if idx >= 0 && idx < len(slots) && slots[idx] != EquipSlotNone {
				clicked = target.Equipment.Slots[int16(slots[idx])]
			}
		}
	}
	if clicked == nil && len(pkt.Elements) >= 4 {
		if idVal, ok := pkt.GetInteger(3); ok && idVal > 0 {
			for _, slot := range slots {
				if slot == EquipSlotNone {
					continue
				}
				if it := target.Equipment.Slots[int16(slot)]; it != nil && (it.InstanceID == idVal || int32(it.InstanceID) == int32(idVal)) {
					clicked = it
					break
				}
			}
		}
	}
	if clicked == nil && len(pkt.Elements) < 9 && extra != seePlayerEquipClickUpID {
		if extra > 0 {
			for _, slot := range slots {
				if slot == EquipSlotNone {
					continue
				}
				if it := target.Equipment.Slots[int16(slot)]; it != nil && int32(it.InstanceID) == extra {
					clicked = it
					break
				}
			}
		}
		if clicked == nil && extra >= 0 && int(extra) < len(slots) && slots[int(extra)] != EquipSlotNone {
			clicked = target.Equipment.Slots[int16(slots[int(extra)])]
		}
	}

	if clicked == nil {
		target.Equipment.mu.RUnlock()
		s.SendFloatingNotice("该部位尚未穿戴装备")
		return
	}
	if actionCode != 1 {
		target.Equipment.mu.RUnlock()
		return
	}
	protoID, desc := formatItemDetailSnapshot(clicked, s.player.effectiveSectCode())
	target.Equipment.mu.RUnlock()

	resPkt := protocol.NewPacket(protocol.OpItemDetail)
	resPkt.AddByte(1)
	resPkt.AddInt(protoID)
	resPkt.AddString(desc)
	_ = s.SendPacket(resPkt)
}

func resolveClickedPetMountRow(pkt *protocol.Packet, extra int32) int {
	if pkt != nil && len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok && cellVal >= 0 {
			return int(cellVal) / petMountTableCols
		}
	}
	if pkt != nil && len(pkt.Elements) >= 4 {
		if tokVal, ok := pkt.GetInteger(3); ok && tokVal > 0 {
			return int(tokVal) - 1
		}
	}
	if extra >= 0 && extra != seePlayerEquipClickUpID {
		return int(extra) / petMountTableCols
	}
	return 0
}

func (s *GameSession) handleSeePlayerUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}
	if subCmd == 5 {
		s.seePlayerUI.close()
		return
	}

	target := s.resolveInspectTargetPlayer(s.seePlayerUI.targetID, s.seePlayerUI.targetName)
	if resourceID == SeePlayerSoftRight {
		if (s.seePlayerUI.subView == seePlayerSubViewMountDetail || s.seePlayerUI.subView == seePlayerSubViewPetDetail) && target != nil {
			s.openSeePlayerView(target, s.seePlayerUI.tab, seePlayerSubViewMain)
			return
		}
		if s.seePlayerUI.subView == seePlayerSubViewMohun && target != nil {
			s.openSeePlayerView(target, seePlayerTabBasicIdx, seePlayerSubViewMain)
			return
		}
		s.closeSeePlayerPanel()
		return
	}

	if target == nil {
		s.SendFloatingNotice("目标玩家已下线或不存在")
		s.closeSeePlayerPanel()
		return
	}

	switch resourceID {
	case SeePlayerTabBasic:
		s.openSeePlayerView(target, seePlayerTabBasicIdx, seePlayerSubViewMain)
	case SeePlayerTabDeeds:
		s.openSeePlayerView(target, seePlayerTabDeedsIdx, seePlayerSubViewMain)
	case SeePlayerTabPet:
		s.openSeePlayerView(target, seePlayerTabPetIdx, seePlayerSubViewMain)
	case SeePlayerTabMount:
		s.openSeePlayerView(target, seePlayerTabMountIdx, seePlayerSubViewMain)
	case SeePlayerPetMountTable:
		st := s.getPetMountState()
		st.selectedIndex = resolveClickedPetMountRow(pkt, extra)
		s.setPetMountState(st)
		if s.seePlayerUI.tab == seePlayerTabMountIdx {
			s.openSeePlayerView(target, seePlayerTabMountIdx, seePlayerSubViewMountDetail)
		} else {
			s.openSeePlayerView(target, seePlayerTabPetIdx, seePlayerSubViewPetDetail)
		}
	case SeePlayerEquipLeftTable:
		s.handleSeePlayerEquipTableClick(pkt, target, seePlayerLeftSlots, extra)
	case SeePlayerEquipMidTable:
		s.handleSeePlayerEquipTableClick(pkt, target, seePlayerMidSlots, extra)
	case SeePlayerEquipRightTable:
		s.handleSeePlayerEquipTableClick(pkt, target, seePlayerRightSlots, extra)
	case SeePlayerBtnMohun:
		s.OpenSeePlayerMohunPanel(target)
	case SeePlayerBtnTeam:
		s.handleTeamInvite(s.player.CharID, target.CharID)
	case SeePlayerBtnFriend:
		s.handleSeePlayerAddFriend(target)
	case SeePlayerBtnBlock:
		s.handleSeePlayerAddBlacklist(target)
	case SeePlayerBtnChat:
		if target.CharID == s.player.CharID {
			s.SendFloatingNotice("不能对自己发起私聊")
			return
		}
		targetName := target.Name
		s.closeSeePlayerPanel()

		openChatPkt := protocol.NewPacket(protocol.OpUIForm)
		openChatPkt.AddShort(1)
		openChatPkt.AddInt(PrivateChatFormID)
		openChatPkt.AddByte(0)
		_ = s.SendPacket(openChatPkt)

		s.sendSeePlayerText(PrivateChatTargetInputID, targetName)
	case SeePlayerBtnGift:
		s.OpenGiftPanel(target)
	}
}

// OpenPetMountPanel 打开个人宠物与坐骑面板（Form 190）
func (s *GameSession) OpenPetMountPanel(tab int) bool {
	if s == nil || s.player == nil {
		return false
	}
	if tab != petMountTabMountIdx {
		tab = petMountTabPetIdx
	}
	return s.openOwnPetMountView(tab, false)
}

func (s *GameSession) openOwnPetMountView(tab int, detailOpen bool) bool {
	if s == nil || s.player == nil {
		return false
	}
	if tab != petMountTabMountIdx {
		tab = petMountTabPetIdx
	}

	s.closeMutuallyExclusivePanels()

	st := s.getPetMountState()
	st.ownOpen = true
	st.ownTab = tab
	st.ownDetailOpen = detailOpen
	s.setPetMountState(st)

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(PetMountFormID)
	_ = s.SendPacket(closeOld)

	zipBytes := ZipStoredBytes("190.ui", BuildPetMountUI(s.player, tab, detailOpen))
	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(PetMountFormID)
	openPkt.AddByte(0)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(petMountStyleFlagsPacket(tab, detailOpen))
	s.refreshOwnPetMountView(tab, detailOpen, st.selectedIndex)
	return true
}

func (s *GameSession) refreshOwnPetMountView(tab int, detailOpen bool, selectedIdx int) {
	if s.player == nil {
		return
	}
	if detailOpen {
		if tab == petMountTabMountIdx {
			s.sendSeePlayerText(PetMountFormBase, "坐骑详情_@_@返回")
			s.sendSeePlayerText(PetMountSubBody, formatSeePlayerMountDetailText(s.player, selectedIdx))
		} else {
			s.sendSeePlayerText(PetMountFormBase, "宠物详情_@_@返回")
			s.sendSeePlayerText(PetMountSubBody, formatSeePlayerPetDetailText(s.player))
		}
		return
	}

	if tab == petMountTabMountIdx {
		s.sendSeePlayerText(PetMountFormBase, "坐骑_@_@返回")
		s.sendSeePlayerText(PetMountTabPet, "0宠物")
		s.sendSeePlayerText(PetMountTabMount, "6坐骑")
	} else {
		s.sendSeePlayerText(PetMountFormBase, "宠物_@_@返回")
		s.sendSeePlayerText(PetMountTabPet, "6宠物")
		s.sendSeePlayerText(PetMountTabMount, "0坐骑")
	}
	s.populatePetMountSharedView(ownPetMountIDs, s.player, tab)
}

func (s *GameSession) closeOwnPetMountPanel() {
	s.clearPetMountOwnState()
	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(5)
	closePkt.AddInt(PetMountFormID)
	_ = s.SendPacket(closePkt)
}

func (s *GameSession) toggleOwnMountRiding(selectedIdx int) {
	if s.player == nil {
		return
	}
	mounts := collectPlayerMounts(s.player)
	if len(mounts) == 0 {
		s.SendFloatingNotice("当前暂未拥有坐骑")
		return
	}
	if selectedIdx < 0 || selectedIdx >= len(mounts) {
		selectedIdx = 0
	}
	chosen := mounts[selectedIdx]
	wasRiding := s.player.CurrentMount == chosen || (chosen.MountID > 0 && s.player.CurrentMount != nil && s.player.CurrentMount.MountID == chosen.MountID)
	for _, m := range mounts {
		m.IsRiding = false
	}
	if wasRiding {
		s.player.CurrentMount = nil
		s.SendFloatingNotice(fmt.Sprintf("已收起坐骑【%s】", chosen.Name))
	} else {
		chosen.IsRiding = true
		s.player.CurrentMount = chosen
		s.SendFloatingNotice(fmt.Sprintf("已骑乘坐骑【%s】", chosen.Name))
	}
	s.player.RecalculateStats()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.openOwnPetMountView(petMountTabMountIdx, false)
}

func (s *GameSession) toggleOwnPetActive(selectedIdx int) {
	if s.player == nil {
		return
	}
	s.player.mu.RLock()
	pets := append([]*Pet(nil), s.player.Pets...)
	s.player.mu.RUnlock()
	if len(pets) == 0 {
		s.SendFloatingNotice("当前暂未拥有宠物")
		return
	}
	if selectedIdx < 0 || selectedIdx >= len(pets) {
		selectedIdx = 0
	}
	chosen := pets[selectedIdx]
	if chosen == nil {
		return
	}
	pet, changed := s.player.SetActivePet(chosen.ID, !chosen.Active)
	if !changed || pet == nil {
		return
	}
	s.sendPlayerPets()
	_ = s.SavePlayer()
	if pet.Active {
		s.SendFloatingNotice(fmt.Sprintf("已出战宠物【%s】", pet.Name))
	} else {
		s.SendFloatingNotice(fmt.Sprintf("已召回宠物【%s】休息", pet.Name))
	}
	s.openOwnPetMountView(petMountTabPetIdx, false)
}

func (s *GameSession) handlePetMountUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}
	if subCmd == 5 {
		s.clearPetMountOwnState()
		return
	}

	st := s.getPetMountState()
	if resourceID == PetMountSoftRight {
		if st.ownDetailOpen {
			s.openOwnPetMountView(st.ownTab, false)
			return
		}
		s.closeOwnPetMountPanel()
		return
	}

	switch resourceID {
	case PetMountTabPet:
		s.openOwnPetMountView(petMountTabPetIdx, false)
	case PetMountTabMount:
		s.openOwnPetMountView(petMountTabMountIdx, false)
	case PetMountTable:
		st.selectedIndex = resolveClickedPetMountRow(pkt, extra)
		s.setPetMountState(st)
		s.openOwnPetMountView(st.ownTab, true)
	case PetMountBtnDetail:
		s.openOwnPetMountView(st.ownTab, true)
	case PetMountBtnRide:
		if st.ownTab == petMountTabPetIdx {
			s.toggleOwnPetActive(st.selectedIndex)
		} else {
			s.toggleOwnMountRiding(st.selectedIndex)
		}
	}
}

func (s *GameSession) handleSeePlayerAddFriend(target *Player) {
	if s.player == nil || target == nil {
		return
	}
	if target.CharID == s.player.CharID {
		s.SendFloatingNotice("您现在操作的是自己！")
		return
	}
	if containsCharID(s.player.Social.Friends, target.CharID) {
		s.SendFloatingNotice(fmt.Sprintf("【%s】已在您的好友列表中", target.Name))
		return
	}
	s.player.Social.Friends = append(s.player.Social.Friends, target.CharID)
	_ = s.SavePlayer()
	msg := fmt.Sprintf("已将【%s】加为好友", target.Name)
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)
}

func (s *GameSession) handleSeePlayerAddBlacklist(target *Player) {
	if s.player == nil || target == nil {
		return
	}
	if target.CharID == s.player.CharID {
		s.SendFloatingNotice("您现在操作的是自己！")
		return
	}
	if containsCharID(s.player.Social.Blacklist, target.CharID) {
		s.SendFloatingNotice(fmt.Sprintf("【%s】已在您的黑名单中", target.Name))
		return
	}
	filteredFriends := make([]int32, 0, len(s.player.Social.Friends))
	for _, id := range s.player.Social.Friends {
		if id != target.CharID {
			filteredFriends = append(filteredFriends, id)
		}
	}
	s.player.Social.Friends = filteredFriends
	s.player.Social.Blacklist = append(s.player.Social.Blacklist, target.CharID)
	_ = s.SavePlayer()
	msg := fmt.Sprintf("已将【%s】加入黑名单", target.Name)
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)
}
