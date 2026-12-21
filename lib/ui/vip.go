package ui

import (
	"bytes"

	"tw_wind/lib/protocol"
)

// VIP 特权窗体（Form 322）、原生千里传音窗体（Form 151）及控件编号
const (
	VipFormID       int32 = 322
	VipFormBase     int32 = 322000
	VipMenuResource int32 = 322000
	TrumpetFormID   int32 = 151 // 原生千里传音窗体（含表情、颜色与输入框）

	VipBtnTrumpet  int32 = 322001
	VipBtnEquip    int32 = 322002
	VipBtnFabao    int32 = 322003
	VipBtnWing     int32 = 322004
	VipBtnShop     int32 = 322005
	VipBtnConsign  int32 = 322006
	VipBtnDesc     int32 = 322007
	VipBtnStorage  int32 = 322008
	VipBtnOffline int32 = 322009
	VipBtnTongbao int32 = 322010
	VipBtnWelfare int32 = 322011

	VipTrumpetInfoLabel int32 = 322021
	VipTrumpetInput       int32 = 322022
	VipTrumpetHintLabel   int32 = 322023
	VipTrumpetActionTable int32 = 322060

	VipTrumpetActionSend int32 = 1
	VipTrumpetActionBack int32 = 2

	VipSubBody      int32 = 322030
	VipSubActionBtn int32 = 322031

	VipSoftLeft  int32 = 322097
	VipSoftRight int32 = 322098

	vipButtonTableFlag = ButtonTableFlag
	vipTextModeFree    = TextModeFree
)

// VipMenuButtonDef 描述 VIP 主菜单按钮的资源编号与默认文案
type VipMenuButtonDef struct {
	ID    int32
	Label string
	Row   int
	Col   int
}

var vipMenuButtons = [11]VipMenuButtonDef{
	{ID: VipBtnTrumpet, Label: "千里传音", Row: 0, Col: 0},
	{ID: VipBtnEquip, Label: "装备养成", Row: 0, Col: 1},
	{ID: VipBtnFabao, Label: "法宝养成", Row: 1, Col: 0},
	{ID: VipBtnWing, Label: "羽翼养成", Row: 1, Col: 1},
	{ID: VipBtnShop, Label: "随身商店", Row: 2, Col: 0},
	{ID: VipBtnConsign, Label: "随身寄售", Row: 2, Col: 1},
	{ID: VipBtnDesc, Label: "特权说明", Row: 3, Col: 0},
	{ID: VipBtnStorage, Label: "随身仓库", Row: 3, Col: 1},
	{ID: VipBtnOffline, Label: "离线补偿", Row: 4, Col: 0},
	{ID: VipBtnTongbao, Label: "通宝神符", Row: 4, Col: 1},
	{ID: VipBtnWelfare, Label: "VIP福利", Row: 5, Col: 0},
}

// VipMenuButtons 返回 VIP 主菜单 11 个按钮的元数据副本
func VipMenuButtons() [11]VipMenuButtonDef {
	return vipMenuButtons
}

func vipRel(id int32) int8 {
	return RelID(VipFormBase, id)
}

// IsVipFormResource 判断资源编号是否属于 VIP 特权窗体（Form 322）
func IsVipFormResource(resourceID int32) bool {
	return IsFormResource(resourceID, VipFormID, VipFormBase)
}

// BuildVipMainUI 构建 VIP 特权主界面（Form 322）双列 6 行等宽 11 按钮布局
func BuildVipMainUI(focusBtnID int32) []byte {
	grid := [6][2]int32{
		{VipBtnTrumpet, VipBtnEquip},
		{VipBtnFabao, VipBtnWing},
		{VipBtnShop, VipBtnConsign},
		{VipBtnDesc, VipBtnStorage},
		{VipBtnOffline, VipBtnTongbao},
		{VipBtnWelfare, 0},
	}

	validFocus := false
	for _, btn := range vipMenuButtons {
		if btn.ID == focusBtnID {
			validFocus = true
			break
		}
	}
	if !validFocus {
		focusBtnID = VipBtnTrumpet
	}

	rowYs := [6]int16{54, 84, 114, 144, 174, 204}
	colXs := [2]int16{26, 130}

	body := new(bytes.Buffer)
	var widgetCount byte

	for _, btn := range vipMenuButtons {
		leftID := int32(0)
		rightID := int32(0)
		upID := int32(0)
		downID := int32(0)

		if btn.Row == 5 {
			upID = VipBtnOffline
		} else {
			if btn.Col == 0 {
				rightID = grid[btn.Row][1]
			} else {
				leftID = grid[btn.Row][0]
			}
			if btn.Row > 0 {
				upID = grid[btn.Row-1][btn.Col]
			}
			if btn.Row < 4 {
				downID = grid[btn.Row+1][btn.Col]
			} else {
				downID = VipBtnWelfare
			}
		}

		WriteLabel(body, btn.ID, vipRel(leftID), vipRel(rightID), vipRel(upID), vipRel(downID), colXs[btn.Col], rowYs[btn.Row], 84, 22, FlagButton, btn.Label)
		widgetCount++
	}

	WriteLabel(body, VipSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, VipSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, VipFormBase, 1, FormWidth, FormHeight, vipRel(focusBtnID), vipRel(VipSoftLeft), vipRel(VipSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// VipMainFlagsPacket 构造 VIP 主界面 11 个按钮的居中对齐样式包
func VipMainFlagsPacket() *protocol.Packet {
	flags := make([]WidgetFlag, 0, len(vipMenuButtons))
	for _, btn := range vipMenuButtons {
		flags = append(flags, WidgetFlag{ID: btn.ID, Flag: CenterAlignFlag, Value: 1})
	}
	return StyleFlagsPacket(VipFormID, nil, nil, flags...)
}

// BuildVipTrumpetUI 构建 VIP 千里传音输入子视图（Form 322）
func BuildVipTrumpetUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, VipTrumpetInfoLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 30, 208, 18, FlagVisible, "")
	widgetCount++
	WriteTextBox(body, VipTrumpetInput, NoNeighbor, NoNeighbor, vipRel(VipTrumpetActionTable), vipRel(VipTrumpetActionTable), 16, 56, 208, 28, FlagButton, 40, vipTextModeFree)
	widgetCount++
	WriteLabel(body, VipTrumpetHintLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 92, 208, 18, FlagVisible, "")
	widgetCount++
	WriteTable(body, VipTrumpetActionTable, NoNeighbor, NoNeighbor, vipRel(VipTrumpetInput), vipRel(VipTrumpetInput), 16, 124, 208, 28, []int16{104, 104}, []int8{28}, FlagButton)
	widgetCount++

	WriteLabel(body, VipSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, VipSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, VipFormBase, 1, FormWidth, FormHeight, vipRel(VipTrumpetInput), vipRel(VipSoftLeft), vipRel(VipSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// VipTrumpetFlagsPacket 构造千里传音子视图的无框左对齐标签与按钮表格样式包
func VipTrumpetFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		VipFormID,
		nil,
		nil,
		WidgetFlag{ID: VipTrumpetInfoLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: VipTrumpetInfoLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: VipTrumpetHintLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: VipTrumpetHintLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: VipTrumpetActionTable, Flag: vipButtonTableFlag, Value: 1},
		WidgetFlag{ID: VipTrumpetActionTable, Flag: CenterAlignFlag, Value: 1},
	)
}

// BuildVipSubPageUI 构建 VIP 说明或领奖富文本子视图（Form 322）
func BuildVipSubPageUI(bodyText, actionLabel string) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	bodyHeight := int16(252)
	focusID := VipSubBody
	if actionLabel != "" {
		bodyHeight = 216
		focusID = VipSubActionBtn
	}

	WriteRichText(body, VipSubBody, 16, 28, 208, bodyHeight, FlagVisible, bodyText)
	widgetCount++

	if actionLabel != "" {
		WriteLabel(body, VipSubActionBtn, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 56, 252, 128, 26, FlagButton, actionLabel)
		widgetCount++
	}

	WriteLabel(body, VipSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, VipSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, VipFormBase, 1, FormWidth, FormHeight, vipRel(focusID), vipRel(VipSoftLeft), vipRel(VipSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// VipSubPageFlagsPacket 构造 VIP 说明或领奖子视图的样式包
func VipSubPageFlagsPacket(hasAction bool) *protocol.Packet {
	if hasAction {
		return StyleFlagsPacket(
			VipFormID,
			nil,
			nil,
			WidgetFlag{ID: VipSubActionBtn, Flag: CenterAlignFlag, Value: 1},
		)
	}
	return StyleFlagsPacket(VipFormID, nil, nil)
}
