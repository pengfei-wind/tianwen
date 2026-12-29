package fabao

import (
	"bytes"

	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

// 人物法宝窗体（Form 223）及控件常量
const (
	FormID          int32 = 223
	FormBase        int32 = 223000
	MenuResource    int32 = 223098
	InspectResource int32 = 223099

	AvatarWidget int32 = 223001 // 客户端 OpCode 1603 SubCmd 3 原生立绘挂点
	EquipTable   int32 = 223002
	NameLabel    int32 = 223003
	BagTable     int32 = 223004

	// 软键避开 223098（人物法宝主入口）
	SoftLeft  int32 = 223095
	SoftRight int32 = 223096

	EquipSlots = 3
	BagCols    = 9
	EmptyFrame = 20

	// 弹窗菜单索引与动作编码（对应 OpenFormPacket 传入顺序 0..3）
	TagBag          = 30
	TagEquipShow    = 31
	TagEquipHide    = 33
	ActionUnequip   = 1
	ActionView      = 2
	ActionShow      = 3
	ActionHide      = 4
	ActionEquipSlot = 11 // 11=第一栏, 12=第二栏, 13=第三栏

	BagPopupMenuSpec   = "装备@1@2_查看@2"
	EquipPopupShowSpec = "卸下@1_查看@2_观看@3"
	SlotSelectMenuSpec = "第一栏@11_第二栏@12_第三栏@13"
	EquipPopupHideSpec = "卸下@1_查看@2_隐藏@4"
)

// Form 197 法宝追加面板及控件编号
const (
	AppendFormID   int32 = 197
	AppendFormBase int32 = 197000

	AppendSlotTable        int32 = 197006
	AppendFireSlotTable    int32 = 197007
	AppendBagTable         int32 = 197008
	AppendProtectSlotTable int32 = 197009

	AppendStatusLabel       int32 = 197031
	AppendCostLabel         int32 = 197032
	AppendDropLabel         int32 = 197033
	AppendCostTitleLabel    int32 = 197034
	AppendProtectTitleLabel int32 = 197035
	AppendProtectDescLabel  int32 = 197036

	AppendBtnDo          int32 = 197051
	AppendBtnInspect     int32 = 197052
	AppendBtnClear       int32 = 197053
	AppendBtnAutoProtect int32 = 197054

	AppendSoftLeft  int32 = 197097
	AppendSoftRight int32 = 197098

	AppendSlotPopupMenuSpec = "切换法宝@4_查看@2_确认追加@1"
	AppendBagPopupMenuSpec  = "放入@1_查看@2"
)

// Form 198 法宝洗炼面板及控件编号
const (
	ReforgeFormID   int32 = 198
	ReforgeFormBase int32 = 198000

	ReforgeSlotTable int32 = 198006
	ReforgeBagTable  int32 = 198008

	ReforgeStatusLabel int32 = 198031
	ReforgeEffectLabel int32 = 198032
	ReforgeCostLabel   int32 = 198033

	ReforgeBtnDo      int32 = 198051
	ReforgeBtnInspect int32 = 198052
	ReforgeBtnClear   int32 = 198053

	ReforgeSoftLeft  int32 = 198097
	ReforgeSoftRight int32 = 198098

	ReforgeSlotPopupMenuSpec = "洗炼法宝@1_切换法宝@4_查看@2_取下@3"
	ReforgeBagPopupMenuSpec  = "放入@1_查看@2"
)

// Form 199 法宝升级面板及控件编号（集成法宝升级、法宝升品与开启凹槽）
const (
	UpgradeFormID   int32 = 199
	UpgradeFormBase int32 = 199000

	UpgradeSlotTable       int32 = 199006
	UpgradePolishSlotTable int32 = 199007
	UpgradeBagTable        int32 = 199008

	UpgradeStatusLabel int32 = 199031
	UpgradeCostLabel   int32 = 199032
	UpgradeResLabel    int32 = 199033

	UpgradeBtnDo      int32 = 199051
	UpgradeBtnInspect int32 = 199052
	UpgradeBtnClear   int32 = 199053
	UpgradeBtnQuality int32 = 199054
	UpgradeBtnSocket  int32 = 199055

	UpgradeSoftLeft  int32 = 199097
	UpgradeSoftRight int32 = 199098

	UpgradeSlotPopupMenuSpec = "法宝升级@1_法宝升品@5_开启凹槽@6_切换法宝@4_查看@2_取下@3"
	UpgradeBagPopupMenuSpec  = "放入@1_查看@2"
)

// IsFormResource 判断资源编号是否属于人物法宝窗体（Form 223）
func IsFormResource(resourceID int32) bool {
	return ui.IsFormResource(resourceID, FormID, FormBase)
}

// IsAppendFormResource 判断资源编号是否属于法宝追加面板（Form 197）
func IsAppendFormResource(resourceID int32) bool {
	return ui.IsFormResource(resourceID, AppendFormID, AppendFormBase)
}

// IsReforgeFormResource 判断资源编号是否属于法宝洗炼面板（Form 198）
func IsReforgeFormResource(resourceID int32) bool {
	return ui.IsFormResource(resourceID, ReforgeFormID, ReforgeFormBase)
}

// IsUpgradeFormResource 判断资源编号是否属于法宝升级面板（Form 199）
func IsUpgradeFormResource(resourceID int32) bool {
	return ui.IsFormResource(resourceID, UpgradeFormID, UpgradeFormBase)
}

// BuildMainUI 构建人物法宝主界面（Form 223）二进制布局
func BuildMainUI(bagRows int) []byte {
	if bagRows < 1 {
		bagRows = 1
	}
	if bagRows > 4 {
		bagRows = 4
	}

	b := ui.NewFormBuilder(FormBase)
	b.AddLabel(AvatarWidget, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 18, 28, 76, 96, ui.FlagVisible, "")

	equipCols := []int16{24, 24, 24}
	equipRows := []int8{24}
	b.AddTable(EquipTable, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, b.Rel(BagTable), 114, 72, 72, 24, equipCols, equipRows, ui.FlagButton)

	b.AddLabel(NameLabel, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 14, 134, 212, 20, ui.FlagVisible, "名称:")

	bagCols := make([]int16, BagCols)
	for i := range bagCols {
		bagCols[i] = 24
	}
	bagRowHeights := make([]int8, bagRows)
	for i := range bagRowHeights {
		bagRowHeights[i] = 24
	}
	bagHeight := int16(bagRows * 24)
	b.AddTable(BagTable, ui.NoNeighbor, ui.NoNeighbor, b.Rel(EquipTable), ui.NoNeighbor, 12, 158, 216, bagHeight, bagCols, bagRowHeights, ui.FlagButton)
	b.AddSoftKeys(SoftLeft, SoftRight)

	return b.Build(EquipTable, SoftLeft, SoftRight)
}

// MainFlagsPacket 构造人物法宝主界面无边框样式包
func MainFlagsPacket() *protocol.Packet {
	return ui.StyleFlagsPacket(FormID, nil, nil,
		ui.WidgetFlag{ID: AvatarWidget, Flag: ui.PlainTextFlag, Value: 1},
		ui.WidgetFlag{ID: NameLabel, Flag: ui.PlainTextFlag, Value: 1},
	)
}

func appendBagAndFooter(
	body *bytes.Buffer,
	baseID, bagTableID, btnInspectID, btnClearID, softLeftID, softRightID int32,
	upOfBag, downOfInspect, downOfClear int8,
	bagRows int,
) byte {
	bagRows = ui.ClampBagRows(bagRows)
	maxRows := ui.DefaultBagRows + ui.MaxBagExpandCount
	cellH := int8(20)
	btnOffset := int16(8)
	btnH := int16(24)
	if bagRows >= maxRows {
		cellH = 19
		btnOffset = 4
		btnH = 22
	}
	cols := make([]int16, ui.BagGridCols)
	for i := range cols {
		cols[i] = 20
	}
	rows := make([]int8, bagRows)
	for i := range rows {
		rows[i] = cellH
	}
	gridY := int16(132)
	gridH := int16(bagRows) * int16(cellH)
	btnY := gridY + gridH + btnOffset

	var count byte
	ui.WriteTable(body, bagTableID, upOfBag, ui.RelID(baseID, btnInspectID), ui.NoNeighbor, ui.NoNeighbor, 30, gridY, 180, gridH, cols, rows, ui.FlagButton)
	count++
	ui.WriteLabel(body, btnInspectID, ui.RelID(baseID, bagTableID), downOfInspect, ui.RelID(baseID, btnClearID), ui.RelID(baseID, btnClearID), 17, btnY, 84, btnH, ui.FlagButton, "查看属性")
	count++
	ui.WriteLabel(body, btnClearID, ui.RelID(baseID, bagTableID), downOfClear, ui.RelID(baseID, btnInspectID), ui.RelID(baseID, btnInspectID), 140, btnY, 84, btnH, ui.FlagButton, "取下法宝")
	count++
	ui.WriteLabel(body, softLeftID, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 0, ui.SoftKeyY, 45, 20, ui.FlagVisible, "")
	count++
	ui.WriteLabel(body, softRightID, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 195, ui.SoftKeyY, 45, 20, ui.FlagVisible, "")
	count++
	return count
}

// BuildAppendUI 构建 Form 197 法宝追加界面布局
func BuildAppendUI(bagRows int) []byte {
	_ = bagRows
	rel := func(id int32) int8 { return ui.RelID(AppendFormBase, id) }
	body := new(bytes.Buffer)
	var widgetCount byte

	ui.WriteTable(body, AppendSlotTable, rel(AppendProtectSlotTable), rel(AppendBtnDo), ui.NoNeighbor, ui.NoNeighbor, 14, 28, 20, 20, []int16{20}, []int8{20}, ui.FlagButton)
	widgetCount++
	ui.WriteLabel(body, AppendStatusLabel, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 38, 30, 188, 18, ui.FlagVisible, "请先选择法宝")
	widgetCount++

	ui.WriteLabel(body, AppendBtnDo, rel(AppendSlotTable), rel(AppendFireSlotTable), rel(AppendBtnAutoProtect), rel(AppendBtnAutoProtect), 14, 54, 86, 22, ui.FlagButton, "确认追加")
	widgetCount++
	ui.WriteLabel(body, AppendBtnAutoProtect, rel(AppendSlotTable), rel(AppendProtectSlotTable), rel(AppendBtnDo), rel(AppendBtnDo), 104, 54, 122, 22, ui.FlagButton, "自动添加保护符")
	widgetCount++

	ui.WriteLabel(body, AppendCostTitleLabel, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 14, 82, 210, 16, ui.FlagVisible, "追加消耗:")
	widgetCount++
	ui.WriteTable(body, AppendFireSlotTable, rel(AppendBtnDo), rel(AppendProtectSlotTable), ui.NoNeighbor, ui.NoNeighbor, 14, 102, 20, 20, []int16{20}, []int8{20}, ui.FlagButton)
	widgetCount++
	ui.WriteLabel(body, AppendCostLabel, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 38, 104, 188, 18, ui.FlagVisible, "法宝追加石×0 【剩余0】")
	widgetCount++

	ui.WriteLabel(body, AppendProtectTitleLabel, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 14, 126, 210, 16, ui.FlagVisible, "追加保护符:")
	widgetCount++
	ui.WriteTable(body, AppendProtectSlotTable, rel(AppendFireSlotTable), rel(AppendSlotTable), ui.NoNeighbor, ui.NoNeighbor, 14, 146, 20, 20, []int16{20}, []int8{20}, ui.FlagButton)
	widgetCount++

	ui.WriteLabel(body, AppendDropLabel, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 14, 170, 210, 16, ui.FlagVisible, "失败等级降至: 0级")
	widgetCount++
	ui.WriteRichText(body, AppendProtectDescLabel, 14, 190, 212, 42, ui.FlagVisible, "*0法宝追加保护符，可保护法宝_追加失败时不掉追加等级")
	widgetCount++

	ui.WriteLabel(body, AppendSoftLeft, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 0, ui.SoftKeyY, 45, 20, ui.FlagVisible, "")
	widgetCount++
	ui.WriteLabel(body, AppendSoftRight, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 195, ui.SoftKeyY, 45, 20, ui.FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	ui.WriteFormHeader(out, AppendFormBase, 1, ui.FormWidth, ui.FormHeight, rel(AppendBtnDo), rel(AppendSoftLeft), rel(AppendSoftRight), ui.ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// AppendPlainFlagsPacket 构造法宝追加界面文字标签无框左对齐与图标槽位去边框样式包
func AppendPlainFlagsPacket() *protocol.Packet {
	return ui.StyleFlagsPacket(
		AppendFormID,
		nil,
		nil,
		ui.WidgetFlag{ID: AppendStatusLabel, Flag: ui.PlainTextFlag, Value: 1},
		ui.WidgetFlag{ID: AppendStatusLabel, Flag: ui.CenterAlignFlag, Value: 0},
		ui.WidgetFlag{ID: AppendCostTitleLabel, Flag: ui.PlainTextFlag, Value: 1},
		ui.WidgetFlag{ID: AppendCostTitleLabel, Flag: ui.CenterAlignFlag, Value: 0},
		ui.WidgetFlag{ID: AppendCostLabel, Flag: ui.PlainTextFlag, Value: 1},
		ui.WidgetFlag{ID: AppendCostLabel, Flag: ui.CenterAlignFlag, Value: 0},
		ui.WidgetFlag{ID: AppendProtectTitleLabel, Flag: ui.PlainTextFlag, Value: 1},
		ui.WidgetFlag{ID: AppendProtectTitleLabel, Flag: ui.CenterAlignFlag, Value: 0},
		ui.WidgetFlag{ID: AppendDropLabel, Flag: ui.PlainTextFlag, Value: 1},
		ui.WidgetFlag{ID: AppendDropLabel, Flag: ui.CenterAlignFlag, Value: 0},
		ui.WidgetFlag{ID: AppendSlotTable, Flag: ui.TableNoGridFlag, Value: 1},
		ui.WidgetFlag{ID: AppendFireSlotTable, Flag: ui.TableNoGridFlag, Value: 1},
		ui.WidgetFlag{ID: AppendProtectSlotTable, Flag: ui.TableNoGridFlag, Value: 1},
	)
}

// BuildReforgeUI 构建 Form 198 法宝洗炼界面布局（居中单槽法宝）
func BuildReforgeUI(bagRows int) []byte {
	rel := func(id int32) int8 { return ui.RelID(ReforgeFormBase, id) }
	body := new(bytes.Buffer)
	var widgetCount byte

	ui.WriteTable(body, ReforgeSlotTable, rel(ReforgeBtnInspect), rel(ReforgeBtnDo), ui.NoNeighbor, ui.NoNeighbor, 110, 26, 20, 20, []int16{20}, []int8{20}, ui.FlagButton)
	widgetCount++

	ui.WriteLabel(body, ReforgeBtnDo, rel(ReforgeSlotTable), rel(ReforgeBagTable), ui.NoNeighbor, ui.NoNeighbor, 68, 52, 104, 22, ui.FlagButton, "洗炼法宝")
	widgetCount++

	ui.WriteLabel(body, ReforgeStatusLabel, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 16, 78, 208, 15, ui.FlagVisible, "请放入法宝")
	widgetCount++
	ui.WriteLabel(body, ReforgeEffectLabel, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 16, 95, 208, 15, ui.FlagVisible, "特效：—")
	widgetCount++
	ui.WriteLabel(body, ReforgeCostLabel, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 16, 112, 208, 15, ui.FlagVisible, "消耗：灵气500 币10000")
	widgetCount++

	widgetCount += appendBagAndFooter(
		body,
		ReforgeFormBase,
		ReforgeBagTable,
		ReforgeBtnInspect,
		ReforgeBtnClear,
		ReforgeSoftLeft,
		ReforgeSoftRight,
		rel(ReforgeBtnDo),
		rel(ReforgeSlotTable),
		rel(ReforgeSlotTable),
		bagRows,
	)

	out := new(bytes.Buffer)
	ui.WriteFormHeader(out, ReforgeFormBase, 1, ui.FormWidth, ui.FormHeight, rel(ReforgeBagTable), rel(ReforgeSoftLeft), rel(ReforgeSoftRight), ui.ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// ReforgePlainFlagsPacket 构造法宝洗炼界面文字标签的无框样式包
func ReforgePlainFlagsPacket() *protocol.Packet {
	return ui.PlainFlagsPacket(ReforgeFormID, ReforgeStatusLabel, ReforgeEffectLabel, ReforgeCostLabel)
}

// BuildUpgradeUI 构建 Form 199 法宝升级界面布局（集成法宝升级、法宝升品与开启凹槽）
func BuildUpgradeUI(bagRows int) []byte {
	rel := func(id int32) int8 { return ui.RelID(UpgradeFormBase, id) }
	body := new(bytes.Buffer)
	var widgetCount byte

	ui.WriteTable(body, UpgradeSlotTable, rel(UpgradeBtnInspect), rel(UpgradeBtnDo), rel(UpgradePolishSlotTable), rel(UpgradePolishSlotTable), 68, 26, 20, 20, []int16{20}, []int8{20}, ui.FlagButton)
	widgetCount++
	ui.WriteTable(body, UpgradePolishSlotTable, rel(UpgradeBtnClear), rel(UpgradeBtnSocket), rel(UpgradeSlotTable), rel(UpgradeSlotTable), 152, 26, 20, 20, []int16{20}, []int8{20}, ui.FlagButton)
	widgetCount++

	ui.WriteLabel(body, UpgradeBtnDo, rel(UpgradeSlotTable), rel(UpgradeBagTable), rel(UpgradeBtnSocket), rel(UpgradeBtnQuality), 12, 52, 68, 22, ui.FlagButton, "法宝升级")
	widgetCount++
	ui.WriteLabel(body, UpgradeBtnQuality, rel(UpgradeSlotTable), rel(UpgradeBagTable), rel(UpgradeBtnDo), rel(UpgradeBtnSocket), 86, 52, 68, 22, ui.FlagButton, "法宝升品")
	widgetCount++
	ui.WriteLabel(body, UpgradeBtnSocket, rel(UpgradePolishSlotTable), rel(UpgradeBagTable), rel(UpgradeBtnQuality), rel(UpgradeBtnDo), 160, 52, 68, 22, ui.FlagButton, "开启凹槽")
	widgetCount++

	ui.WriteLabel(body, UpgradeStatusLabel, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 16, 78, 208, 15, ui.FlagVisible, "请放入法宝")
	widgetCount++
	ui.WriteLabel(body, UpgradeCostLabel, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 16, 95, 208, 15, ui.FlagVisible, "升级：—")
	widgetCount++
	ui.WriteLabel(body, UpgradeResLabel, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, ui.NoNeighbor, 16, 112, 208, 15, ui.FlagVisible, "修为：0  灵气：0")
	widgetCount++

	widgetCount += appendBagAndFooter(
		body,
		UpgradeFormBase,
		UpgradeBagTable,
		UpgradeBtnInspect,
		UpgradeBtnClear,
		UpgradeSoftLeft,
		UpgradeSoftRight,
		rel(UpgradeBtnQuality),
		rel(UpgradeSlotTable),
		rel(UpgradePolishSlotTable),
		bagRows,
	)

	out := new(bytes.Buffer)
	ui.WriteFormHeader(out, UpgradeFormBase, 1, ui.FormWidth, ui.FormHeight, rel(UpgradeBagTable), rel(UpgradeSoftLeft), rel(UpgradeSoftRight), ui.ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// UpgradePlainFlagsPacket 构造法宝升级界面文字标签的无框样式包
func UpgradePlainFlagsPacket() *protocol.Packet {
	return ui.PlainFlagsPacket(UpgradeFormID, UpgradeStatusLabel, UpgradeCostLabel, UpgradeResLabel)
}
