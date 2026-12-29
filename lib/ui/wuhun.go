package ui

import (
	"bytes"

	"tw_wind/lib/protocol"
)

// 人物武魂窗体（Form 365）及控件常量
const (
	WuhunFormID       int32 = 365
	WuhunFormBase     int32 = 365000
	WuhunMenuResource int32 = 365099

	WuhunSlotTableBase int32 = 365001
	WuhunAvatarWidget  int32 = 365014
	WuhunNameLabel     int32 = 365015
	WuhunSetLabel      int32 = 365016

	WuhunBtnSetInfo      int32 = 365021
	WuhunBtnStarInfo     int32 = 365022
	WuhunBtnSoulInfo     int32 = 365023
	WuhunBtnActivateInfo int32 = 365024

	WuhunSubBody int32 = 365030

	WuhunUpgradeSlotIcon        int32 = 365041
	WuhunUpgradeTitleLabel      int32 = 365042
	WuhunUpgradeCurEffectLabel  int32 = 365043
	WuhunUpgradeNextEffectLabel int32 = 365044
	WuhunUpgradeRateLabel       int32 = 365045
	WuhunUpgradeCostLabel       int32 = 365046
	WuhunUpgradeBtnDo           int32 = 365051

	WuhunSoftLeft  int32 = 365097
	WuhunSoftRight int32 = 365098

	WuhunSlotCount         = 13
	WuhunSlotPopupMenuSpec = "升级@1_连升10级@3_查看属性@2"
)

// WuhunSlotCoords 13 个星宿武魂槽位的界面坐标（按槽位索引对应）
var WuhunSlotCoords = [WuhunSlotCount]struct {
	PosX int16
	PosY int16
}{
	{PosX: 24, PosY: 38},
	{PosX: 54, PosY: 38},
	{PosX: 166, PosY: 38},
	{PosX: 196, PosY: 38},
	{PosX: 24, PosY: 66},
	{PosX: 54, PosY: 66},
	{PosX: 166, PosY: 66},
	{PosX: 196, PosY: 66},
	{PosX: 24, PosY: 94},
	{PosX: 54, PosY: 94},
	{PosX: 110, PosY: 94},
	{PosX: 166, PosY: 94},
	{PosX: 196, PosY: 94},
}

func wuhunRel(id int32) int8 {
	return RelID(WuhunFormBase, id)
}

// IsWuhunFormResource 判断资源编号是否属于武魂窗体（Form 365）
func IsWuhunFormResource(resourceID int32) bool {
	return IsFormResource(resourceID, WuhunFormID, WuhunFormBase)
}

// BuildWuhunMainUI 构建人物武魂（Form 365）主界面布局
func BuildWuhunMainUI(focusSlot int) []byte {
	if focusSlot < 0 || focusSlot >= WuhunSlotCount {
		focusSlot = 0
	}

	type slotNeighbors struct {
		left, right, up, down int8
	}
	nav := [WuhunSlotCount]slotNeighbors{
		0:  {NoNeighbor, wuhunRel(WuhunSlotTableBase + 1), NoNeighbor, wuhunRel(WuhunSlotTableBase + 4)},
		1:  {wuhunRel(WuhunSlotTableBase + 0), wuhunRel(WuhunSlotTableBase + 2), NoNeighbor, wuhunRel(WuhunSlotTableBase + 5)},
		2:  {wuhunRel(WuhunSlotTableBase + 1), wuhunRel(WuhunSlotTableBase + 3), NoNeighbor, wuhunRel(WuhunSlotTableBase + 6)},
		3:  {wuhunRel(WuhunSlotTableBase + 2), NoNeighbor, NoNeighbor, wuhunRel(WuhunSlotTableBase + 7)},
		4:  {NoNeighbor, wuhunRel(WuhunSlotTableBase + 5), wuhunRel(WuhunSlotTableBase + 0), wuhunRel(WuhunSlotTableBase + 8)},
		5:  {wuhunRel(WuhunSlotTableBase + 4), wuhunRel(WuhunSlotTableBase + 10), wuhunRel(WuhunSlotTableBase + 1), wuhunRel(WuhunSlotTableBase + 9)},
		6:  {wuhunRel(WuhunSlotTableBase + 10), wuhunRel(WuhunSlotTableBase + 7), wuhunRel(WuhunSlotTableBase + 2), wuhunRel(WuhunSlotTableBase + 11)},
		7:  {wuhunRel(WuhunSlotTableBase + 6), NoNeighbor, wuhunRel(WuhunSlotTableBase + 3), wuhunRel(WuhunSlotTableBase + 12)},
		8:  {NoNeighbor, wuhunRel(WuhunSlotTableBase + 9), wuhunRel(WuhunSlotTableBase + 4), wuhunRel(WuhunBtnSetInfo)},
		9:  {wuhunRel(WuhunSlotTableBase + 8), wuhunRel(WuhunSlotTableBase + 10), wuhunRel(WuhunSlotTableBase + 5), wuhunRel(WuhunBtnSetInfo)},
		10: {wuhunRel(WuhunSlotTableBase + 9), wuhunRel(WuhunSlotTableBase + 11), NoNeighbor, wuhunRel(WuhunBtnSetInfo)},
		11: {wuhunRel(WuhunSlotTableBase + 10), wuhunRel(WuhunSlotTableBase + 12), wuhunRel(WuhunSlotTableBase + 6), wuhunRel(WuhunBtnStarInfo)},
		12: {wuhunRel(WuhunSlotTableBase + 11), NoNeighbor, wuhunRel(WuhunSlotTableBase + 7), wuhunRel(WuhunBtnStarInfo)},
	}

	body := new(bytes.Buffer)
	var widgetCount byte

	for i := 0; i < WuhunSlotCount; i++ {
		coord := WuhunSlotCoords[i]
		n := nav[i]
		WriteTable(body, WuhunSlotTableBase+int32(i), n.left, n.right, n.up, n.down, coord.PosX, coord.PosY, 20, 20, []int16{20}, []int8{20}, FlagButton)
		widgetCount++
	}

	WriteLabel(body, WuhunAvatarWidget, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 96, 34, 48, 58, FlagVisible, "")
	widgetCount++
	WriteLabel(body, WuhunNameLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 24, 130, 192, 18, FlagVisible, "名称:")
	widgetCount++
	WriteLabel(body, WuhunSetLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 24, 152, 192, 18, FlagVisible, "当前套装:")
	widgetCount++

	WriteLabel(body, WuhunBtnSetInfo, NoNeighbor, wuhunRel(WuhunBtnStarInfo), wuhunRel(WuhunSlotTableBase+9), wuhunRel(WuhunBtnSoulInfo), 28, 180, 86, 26, FlagButton, "套装说明")
	widgetCount++
	WriteLabel(body, WuhunBtnStarInfo, wuhunRel(WuhunBtnSetInfo), NoNeighbor, wuhunRel(WuhunSlotTableBase+11), wuhunRel(WuhunBtnActivateInfo), 126, 180, 86, 26, FlagButton, "升星说明")
	widgetCount++
	WriteLabel(body, WuhunBtnSoulInfo, NoNeighbor, wuhunRel(WuhunBtnActivateInfo), wuhunRel(WuhunBtnSetInfo), NoNeighbor, 28, 212, 86, 26, FlagButton, "武魂说明")
	widgetCount++
	WriteLabel(body, WuhunBtnActivateInfo, wuhunRel(WuhunBtnSoulInfo), NoNeighbor, wuhunRel(WuhunBtnStarInfo), NoNeighbor, 126, 212, 86, 26, FlagButton, "激活说明")
	widgetCount++

	WriteLabel(body, WuhunSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, WuhunSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	focusOffset := wuhunRel(WuhunSlotTableBase + int32(focusSlot))
	WriteFormHeader(out, WuhunFormBase, 1, FormWidth, FormHeight, focusOffset, wuhunRel(WuhunSoftLeft), wuhunRel(WuhunSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// BuildWuhunSubPageUI 构建武魂说明或单槽位属性子页面（Form 365）
func BuildWuhunSubPageUI(bodyText string) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteRichText(body, WuhunSubBody, 16, 28, 208, 232, FlagVisible, bodyText)
	widgetCount++

	WriteLabel(body, WuhunSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, WuhunSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, WuhunFormBase, 1, FormWidth, FormHeight, wuhunRel(WuhunSubBody), wuhunRel(WuhunSoftLeft), wuhunRel(WuhunSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// WuhunMainFlagsPacket 构造武魂主界面的头像、居中文本及槽位无框样式包
func WuhunMainFlagsPacket() *protocol.Packet {
	flags := make([]WidgetFlag, 0, 5+WuhunSlotCount)
	flags = append(flags,
		WidgetFlag{ID: WuhunAvatarWidget, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: WuhunNameLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: WuhunSetLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: WuhunNameLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: WuhunSetLabel, Flag: CenterAlignFlag, Value: 0},
	)
	for i := 0; i < WuhunSlotCount; i++ {
		flags = append(flags, WidgetFlag{ID: WuhunSlotTableBase + int32(i), Flag: TableNoGridFlag, Value: 1})
	}
	return StyleFlagsPacket(WuhunFormID, nil, nil, flags...)
}

// BuildWuhunUpgradeUI 构建武魂升星子界面（Form 365）布局
func BuildWuhunUpgradeUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteTable(body, WuhunUpgradeSlotIcon, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 28, 20, 20, []int16{20}, []int8{20}, FlagVisible)
	widgetCount++
	WriteLabel(body, WuhunUpgradeTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 38, 30, 188, 18, FlagVisible, "")
	widgetCount++
	WriteRichText(body, WuhunUpgradeCurEffectLabel, 14, 54, 212, 18, FlagVisible, "")
	widgetCount++
	WriteRichText(body, WuhunUpgradeNextEffectLabel, 14, 74, 212, 18, FlagVisible, "")
	widgetCount++
	WriteLabel(body, WuhunUpgradeRateLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 96, 212, 18, FlagVisible, "")
	widgetCount++
	WriteLabel(body, WuhunUpgradeCostLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 116, 212, 18, FlagVisible, "")
	widgetCount++
	WriteLabel(body, WuhunUpgradeBtnDo, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 144, 96, 22, FlagButton, "开始升星")
	widgetCount++

	WriteLabel(body, WuhunSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, WuhunSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, WuhunFormBase, 1, FormWidth, FormHeight, wuhunRel(WuhunUpgradeBtnDo), wuhunRel(WuhunSoftLeft), wuhunRel(WuhunSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// WuhunUpgradeFlagsPacket 构造武魂升星子界面文字无框左对齐与图标去边框样式包
func WuhunUpgradeFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		WuhunFormID,
		nil,
		nil,
		WidgetFlag{ID: WuhunUpgradeTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: WuhunUpgradeTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: WuhunUpgradeRateLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: WuhunUpgradeRateLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: WuhunUpgradeCostLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: WuhunUpgradeCostLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: WuhunUpgradeSlotIcon, Flag: TableNoGridFlag, Value: 1},
	)
}
