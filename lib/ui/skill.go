package ui

import (
	"bytes"
	"fmt"
	"strings"

	"tw_wind/lib/protocol"
)

// Form 187 技能面板及组件编号
const (
	SkillListFormID    int32 = 187
	SkillListFormBase  int32 = 187000
	SkillTabMenJi      int32 = 187016
	SkillTabMenXiu     int32 = 187001
	SkillPagePrev      int32 = 187003
	SkillPageNext      int32 = 187004
	SkillListTable     int32 = 187005
	SkillTabTongXiu    int32 = 187006
	SkillTabLife       int32 = 187007
	SkillTabFabao      int32 = 187017
	SkillPageLabel     int32 = 187008
	SkillTitleWidget   int32 = 187010
	SkillColName       int32 = 187011
	SkillSoftLeft      int32 = 187012
	SkillSoftRight     int32 = 187013
	SkillColLevel      int32 = 187014
	SkillColStatus     int32 = 187015
	SkillChromeReturn  int32 = 187020
	SkillRowWidgetBase int32 = 187030
	SkillRowHitBase    int32 = 187050

	SkillDetailIcon       int32 = 187030
	SkillDetailName       int32 = 187031
	SkillDetailBody       int32 = 187032
	SkillDetailUpgrade    int32 = 187046
	SkillDetailUpgradeMax int32 = 187047
	SkillDetailToggle     int32 = 187048

	SkillMenuResource int32 = 187000

	SkillFormWidth         int16 = FormWidth
	SkillFormHeight        int16 = FormHeight
	SkillThemedCmd         int16 = ThemedCmd
	SkillWidgetCount       byte  = 13
	SkillRowWidgetCount    byte  = 4
	SkillDetailWidgetCount byte  = 7
	SkillTableRowToken           = 20
	SkillRowStartY         int16 = 122
	SkillRowHeight         int16 = 24
	SkillSoftKeyY          int16 = SoftKeyY
	SkillIconX             int16 = 16
	SkillTableX            int16 = 8
	SkillTableW            int16 = 224

	SkillStatusDash = "—"
)

// SkillDisplayRow 技能列表单行数据
type SkillDisplayRow struct {
	Name        string
	Level       int16
	MaxLevel    int16
	IconID      int32
	DisplayName string
	CanToggle   bool
	IsToggled   bool
}

// ShownName 返回优先显示的技能名称
func (row SkillDisplayRow) ShownName() string {
	if row.DisplayName != "" {
		return row.DisplayName
	}
	return row.Name
}

// SkillDetailView 技能信息弹窗数据
type SkillDetailView struct {
	Name        string
	IconID      int32
	Level       int16
	MaxLevel    int16
	ReqLevel    string
	ReqSect     string
	ReqSilver   string
	ReqCult     string
	Description string
	CanToggle   bool
	IsToggled   bool
}

// IsSkillPageResource 判断控件编号是否属于技能面板（Form 187）
func IsSkillPageResource(resourceID int32) bool {
	if resourceID == SkillListFormID || resourceID == SkillMenuResource {
		return true
	}
	return resourceID >= 187000 && resourceID <= 187075
}

// SkillTableRowIndex 解析表格行点击对应的列表行索引
func SkillTableRowIndex(resourceID, extra int32) (int, bool) {
	if resourceID != SkillListTable {
		return -1, false
	}
	row := int(extra - int32(SkillTableRowToken))
	if row < 0 || row > 4 {
		return -1, false
	}
	return row, true
}

// SkillRowIndex 解析技能图标或开关热区点击对应的行索引
func SkillRowIndex(resourceID int32) (int, bool) {
	if resourceID >= SkillRowHitBase && resourceID < SkillRowHitBase+5 {
		return int(resourceID - SkillRowHitBase), true
	}
	if resourceID < SkillRowWidgetBase || resourceID >= SkillRowHitBase {
		return -1, false
	}
	row := int((resourceID - SkillRowWidgetBase) / 4)
	if row < 0 || row > 4 {
		return -1, false
	}
	return row, true
}

func skillRel(id int32) int8 {
	return RelID(SkillListFormBase, id)
}

func skillListFocus(tab int) int8 {
	switch tab {
	case 1:
		return skillRel(SkillTabMenXiu)
	case 2:
		return skillRel(SkillTabTongXiu)
	case 3:
		return skillRel(SkillTabLife)
	case 4:
		return skillRel(SkillTabFabao)
	default:
		return skillRel(SkillTabMenJi)
	}
}

func skillListOpenFocus(tab, n int) int8 {
	if n > 0 {
		return skillRel(SkillListTable)
	}
	return skillListFocus(tab)
}

func skillListWidgetCount(n int) byte {
	if n <= 0 {
		return SkillWidgetCount
	}
	return SkillWidgetCount + 1 + byte(2*n)
}

// BuildSkillListUI 构建 Form 187 技能列表界面布局
func BuildSkillListUI(rows []SkillDisplayRow, page, tab, pageCount int) []byte {
	if pageCount <= 0 {
		pageCount = 1
	}
	n := len(rows)
	rowDown := NoNeighbor
	if n > 0 {
		rowDown = skillRel(SkillListTable)
	}
	focus := skillListOpenFocus(tab, n)
	goldLeft := skillRel(SkillPagePrev)
	buf := new(bytes.Buffer)

	WriteFormHeader(buf, SkillListFormBase, 1, SkillFormWidth, SkillFormHeight, focus, 12, 13, SkillThemedCmd, skillListWidgetCount(n))
	WriteLabel(buf, SkillTabMenJi, NoNeighbor, skillRel(SkillPagePrev), NoNeighbor, skillRel(SkillTabMenXiu), 6, 32, 44, 26, FlagButton, "门技")
	WriteLabel(buf, SkillTabMenXiu, NoNeighbor, skillRel(SkillPagePrev), skillRel(SkillTabMenJi), skillRel(SkillTabTongXiu), 52, 32, 44, 26, FlagButton, "门修")
	WriteLabel(buf, SkillTabTongXiu, NoNeighbor, skillRel(SkillPageNext), skillRel(SkillTabMenXiu), skillRel(SkillTabLife), 98, 32, 44, 26, FlagButton, "通修")
	WriteLabel(buf, SkillTabLife, NoNeighbor, skillRel(SkillPageNext), skillRel(SkillTabTongXiu), skillRel(SkillTabFabao), 144, 32, 44, 26, FlagButton, "生活")
	WriteLabel(buf, SkillTabFabao, NoNeighbor, skillRel(SkillPageNext), skillRel(SkillTabLife), NoNeighbor, 190, 32, 44, 26, FlagButton, "法宝")
	WriteLabel(buf, SkillPagePrev, skillRel(SkillTabMenJi), rowDown, NoNeighbor, skillRel(SkillPageNext), 16, 66, 80, 26, FlagButton, "*上一页")
	WriteLabel(buf, SkillPageLabel, NoNeighbor, NoNeighbor, goldLeft, NoNeighbor, 104, 68, 32, 22, FlagVisible, fmt.Sprintf("%d/%d", page+1, pageCount))
	WriteLabel(buf, SkillPageNext, skillRel(SkillTabLife), rowDown, skillRel(SkillPagePrev), NoNeighbor, 144, 66, 80, 26, FlagButton, "#下一页")
	WriteLabel(buf, SkillColName, NoNeighbor, NoNeighbor, goldLeft, NoNeighbor, 16, 100, 36, 18, FlagVisible, "名称")
	WriteLabel(buf, SkillColLevel, NoNeighbor, NoNeighbor, goldLeft, NoNeighbor, 90, 100, 84, 18, FlagVisible, "等级/满级")
	WriteLabel(buf, SkillColStatus, NoNeighbor, NoNeighbor, goldLeft, NoNeighbor, 180, 100, 48, 18, FlagVisible, "状态")

	if n > 0 {
		rowHs := make([]int8, n)
		for i := range rowHs {
			rowHs[i] = int8(SkillRowHeight)
		}
		WriteTable(buf, SkillListTable, skillRel(SkillPagePrev), NoNeighbor, skillRel(SkillPagePrev), skillRel(SkillPageNext), SkillTableX, SkillRowStartY, SkillTableW, int16(n)*SkillRowHeight, []int16{SkillTableW}, rowHs, FlagButton)
	}

	for i, row := range rows {
		y := SkillRowStartY + int16(i)*SkillRowHeight
		iconID := SkillRowWidgetBase + int32(i)*int32(SkillRowWidgetCount)
		WriteIcon(buf, iconID, SkillIconX, y+2, row.IconID)
	}

	for i, row := range rows {
		y := SkillRowStartY + int16(i)*SkillRowHeight
		hitboxID := SkillRowHitBase + int32(i)
		hitboxFlags := FlagVisible
		if row.CanToggle {
			hitboxFlags = FlagButton
		}
		WriteLabel(buf, hitboxID, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 176, y, 56, SkillRowHeight, hitboxFlags, "")
	}

	WriteLabel(buf, SkillSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SkillSoftKeyY, 45, 20, FlagVisible, "")
	WriteLabel(buf, SkillSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SkillSoftKeyY, 45, 20, FlagVisible, "")

	return buf.Bytes()
}

// BuildSkillDetailBodyText 组装技能详情富文本
func BuildSkillDetailBodyText(view SkillDetailView) string {
	lines := []string{
		"*9升级所需条件",
		" ",
	}
	if view.MaxLevel > 0 && view.Level >= view.MaxLevel {
		lines = append(lines,
			fmt.Sprintf("*0当前等级：%d/%d（已满级）", view.Level, view.MaxLevel),
			"*0所需门派："+view.ReqSect,
		)
	} else {
		lines = append(lines,
			"*0所需等级："+view.ReqLevel,
			"*0所需门派："+view.ReqSect,
			"*0消耗银两："+view.ReqSilver,
			"*0消耗修为："+view.ReqCult,
		)
	}
	lines = append(lines, "*0技能描述："+view.Description)
	if view.CanToggle {
		if view.IsToggled {
			lines = append(lines, "*9开关状态：*3已开启")
		} else {
			lines = append(lines, "*9开关状态：*0已关闭")
		}
	}
	return strings.Join(lines, "_")
}

// BuildSkillDetailUI 构建 Form 187 技能详情弹窗布局
func BuildSkillDetailUI(view SkillDetailView) []byte {
	buf := new(bytes.Buffer)
	widgetCount := SkillDetailWidgetCount
	downNeighbor := NoNeighbor
	if view.CanToggle {
		widgetCount++
		downNeighbor = skillRel(SkillDetailToggle)
	}
	focus := skillRel(SkillDetailUpgrade)

	bodyText := BuildSkillDetailBodyText(view)
	lines := EstimateRichTextLines(bodyText, 12)
	btnY := int16(46 + lines*16 + 6)
	if btnY < 184 {
		btnY = 184
	}
	if btnY > 238 {
		btnY = 238
	}
	bodyH := btnY - 46

	WriteFormHeader(buf, SkillListFormBase, 1, SkillFormWidth, SkillFormHeight, focus, 12, 13, SkillThemedCmd, widgetCount)
	WriteIcon(buf, SkillDetailIcon, 24, 26, view.IconID)
	WriteLabel(buf, SkillDetailName, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 44, 26, 172, 18, FlagVisible, view.Name)
	WriteRichText(buf, SkillDetailBody, 24, 46, 192, bodyH, FlagVisible, bodyText)
	WriteLabel(buf, SkillDetailUpgrade, NoNeighbor, downNeighbor, NoNeighbor, skillRel(SkillDetailUpgradeMax), 24, btnY, 86, 22, FlagButton, "学习技能")
	WriteLabel(buf, SkillDetailUpgradeMax, NoNeighbor, downNeighbor, skillRel(SkillDetailUpgrade), NoNeighbor, 126, btnY, 86, 22, FlagButton, "最大升级")
	if view.CanToggle {
		toggleText := "设为开启"
		if view.IsToggled {
			toggleText = "设为关闭"
		}
		WriteLabel(buf, SkillDetailToggle, skillRel(SkillDetailUpgrade), NoNeighbor, NoNeighbor, NoNeighbor, 76, btnY+28, 88, 22, FlagButton, toggleText)
	}
	WriteLabel(buf, SkillSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SkillSoftKeyY, 45, 20, FlagVisible, "")
	WriteLabel(buf, SkillSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SkillSoftKeyY, 45, 20, FlagVisible, "")

	return buf.Bytes()
}

// SkillTableRowText 格式化技能列表单行显示文本
func SkillTableRowText(row SkillDisplayRow) string {
	name := PadRunes(row.ShownName(), 4, "\u3000")
	level := PadRunes(fmt.Sprintf("%d/%d", row.Level, row.MaxLevel), 4, " ")
	status := SkillStatusDash
	if row.CanToggle {
		if row.IsToggled {
			status = "开"
		} else {
			status = "关"
		}
	}
	return "　　" + name + "        " + level + "        " + status
}

// SkillTableFillText 组装技能列表整表注入文本
func SkillTableFillText(rows []SkillDisplayRow) string {
	parts := make([]string, 0, len(rows))
	for i, row := range rows {
		parts = append(parts, fmt.Sprintf("9%s@%d", SkillTableRowText(row), SkillTableRowToken+i))
	}
	return strings.Join(parts, "_@")
}

// SkillChromeText 构造表单标题栏与软键文本
func SkillChromeText(title, left, right string, page, pages int) string {
	s := title + "_@" + left + "_@" + right
	if pages > 0 {
		s += fmt.Sprintf("_@%d/%d", page+1, pages)
	}
	return s
}

// SkillListChromeText 构造技能列表页标题栏文本
func SkillListChromeText(page, pages int) string {
	if pages <= 0 {
		pages = 1
	}
	return SkillChromeText("技能列表", "操作", "返回", page, pages)
}

// SkillDetailChromeText 构造技能详情页标题栏文本
func SkillDetailChromeText() string {
	return SkillChromeText("技能信息", "", "返回", 0, 0)
}

// SkillDetailStylePacket 技能详情页图标去框与名称左对齐样式包（OpCode 1608 SubCmd 2）
func SkillDetailStylePacket() *protocol.Packet {
	return StyleFlagsPacket(
		SkillListFormID,
		nil,
		nil,
		WidgetFlag{ID: SkillDetailIcon, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: SkillDetailName, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: SkillDetailName, Flag: CenterAlignFlag, Value: 0},
	)
}

// SkillDetailNamePacket 技能详情名称文本包（OpCode 2500）
func SkillDetailNamePacket(name string, learned bool) *protocol.Packet {
	colorPrefix := "a"
	if learned {
		colorPrefix = "0"
	}
	return TextPacket(SkillDetailName, colorPrefix+name)
}

// SkillChromePacket 构造技能窗体标题栏注入包（OpCode 2500）
func SkillChromePacket(chrome string) *protocol.Packet {
	return TextPacket(SkillListFormBase, chrome)
}

// SkillTableFillPacket 构造技能列表行文本注入包（OpCode 2500）
func SkillTableFillPacket(rows []SkillDisplayRow) *protocol.Packet {
	return TextPacket(SkillListTable, SkillTableFillText(rows))
}

// SkillNamePlainPacket 设置纯文本渲染与表格选中阴影（OpCode 1608 SubCmd 2）
func SkillNamePlainPacket(n int) *protocol.Packet {
	hideIDs := make([]int32, 0, n)
	for i := 0; i < n; i++ {
		hideIDs = append(hideIDs, SkillRowWidgetBase+int32(i)*int32(SkillRowWidgetCount))
	}

	plainIDs := []int32{SkillPageLabel, SkillColName, SkillColLevel, SkillColStatus}
	for i := 0; i < n; i++ {
		plainIDs = append(plainIDs, SkillRowHitBase+int32(i))
	}
	flags := make([]WidgetFlag, 0, len(plainIDs)+1)
	for _, id := range plainIDs {
		flags = append(flags, WidgetFlag{ID: id, Flag: PlainTextFlag, Value: 1})
	}
	if n > 0 {
		flags = append(flags, WidgetFlag{ID: SkillListTable, Flag: TableSelectFlag, Value: 1})
	}
	return StyleFlagsPacket(SkillListFormID, nil, hideIDs, flags...)
}

// SkillIconShowPacket 显示技能行图标（OpCode 1608 SubCmd 2）
func SkillIconShowPacket(n int) *protocol.Packet {
	showIDs := make([]int32, 0, n)
	for i := 0; i < n; i++ {
		showIDs = append(showIDs, SkillRowWidgetBase+int32(i)*int32(SkillRowWidgetCount))
	}
	return StyleFlagsPacket(SkillListFormID, showIDs, nil)
}
