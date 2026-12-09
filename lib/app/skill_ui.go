package app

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

	SkillFormWidth         int16 = 240
	SkillFormHeight        int16 = 320
	SkillThemedCmd         int16 = -26858
	SkillWidgetCount       byte  = 12
	SkillRowWidgetCount    byte  = 4
	SkillDetailWidgetCount byte  = 7
	SkillTableRowToken           = 20
	SkillRowStartY         int16 = 122
	SkillRowHeight         int16 = 24
	SkillSoftKeyY          int16 = 300
	SkillIconX             int16 = 16
	SkillTableX            int16 = 8
	SkillTableW            int16 = 224

	skillPlainTextFlag   = 8
	skillCenterAlignFlag = 0x4000000
	skillTableSelectFlag = 256 | 1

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

func skillRel(id int32) int8 {
	return int8(id - SkillListFormBase)
}

func skillListFocus(tab int) int8 {
	switch tab {
	case 1:
		return skillRel(SkillTabMenXiu)
	case 2:
		return skillRel(SkillTabTongXiu)
	case 3:
		return skillRel(SkillTabLife)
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
	rowDown := uiNoNeighbor
	if n > 0 {
		rowDown = skillRel(SkillListTable)
	}
	focus := skillListOpenFocus(tab, n)
	goldLeft := skillRel(SkillPagePrev)
	buf := new(bytes.Buffer)

	writeUIFormHeader(buf, SkillListFormBase, 1, SkillFormWidth, SkillFormHeight, focus, 12, 13, SkillThemedCmd, skillListWidgetCount(n))
	writeUILabel(buf, SkillTabMenJi, uiNoNeighbor, skillRel(SkillPagePrev), uiNoNeighbor, skillRel(SkillTabMenXiu), 8, 32, 54, 26, uiFlagButton, "门技")
	writeUILabel(buf, SkillTabMenXiu, uiNoNeighbor, skillRel(SkillPagePrev), skillRel(SkillTabMenJi), skillRel(SkillTabTongXiu), 66, 32, 54, 26, uiFlagButton, "门修")
	writeUILabel(buf, SkillTabTongXiu, uiNoNeighbor, skillRel(SkillPageNext), skillRel(SkillTabMenXiu), skillRel(SkillTabLife), 124, 32, 54, 26, uiFlagButton, "通修")
	writeUILabel(buf, SkillTabLife, uiNoNeighbor, skillRel(SkillPageNext), skillRel(SkillTabTongXiu), uiNoNeighbor, 182, 32, 54, 26, uiFlagButton, "生活")
	writeUILabel(buf, SkillPagePrev, skillRel(SkillTabMenJi), rowDown, uiNoNeighbor, skillRel(SkillPageNext), 16, 66, 80, 26, uiFlagButton, "*上一页")
	writeUILabel(buf, SkillPageLabel, uiNoNeighbor, uiNoNeighbor, goldLeft, uiNoNeighbor, 104, 68, 32, 22, uiFlagVisible, fmt.Sprintf("%d/%d", page+1, pageCount))
	writeUILabel(buf, SkillPageNext, skillRel(SkillTabLife), rowDown, skillRel(SkillPagePrev), uiNoNeighbor, 144, 66, 80, 26, uiFlagButton, "#下一页")
	writeUILabel(buf, SkillColName, uiNoNeighbor, uiNoNeighbor, goldLeft, uiNoNeighbor, 16, 100, 36, 18, uiFlagVisible, "名称")
	writeUILabel(buf, SkillColLevel, uiNoNeighbor, uiNoNeighbor, goldLeft, uiNoNeighbor, 90, 100, 84, 18, uiFlagVisible, "等级/满级")
	writeUILabel(buf, SkillColStatus, uiNoNeighbor, uiNoNeighbor, goldLeft, uiNoNeighbor, 180, 100, 48, 18, uiFlagVisible, "状态")

	if n > 0 {
		rowHs := make([]int8, n)
		for i := range rowHs {
			rowHs[i] = int8(SkillRowHeight)
		}
		writeUITable(buf, SkillListTable, skillRel(SkillPagePrev), uiNoNeighbor, skillRel(SkillPagePrev), skillRel(SkillPageNext), SkillTableX, SkillRowStartY, SkillTableW, int16(n)*SkillRowHeight, []int16{SkillTableW}, rowHs, uiFlagButton)
	}

	for i, row := range rows {
		y := SkillRowStartY + int16(i)*SkillRowHeight
		iconID := SkillRowWidgetBase + int32(i)*int32(SkillRowWidgetCount)
		writeUIIcon(buf, iconID, SkillIconX, y+2, row.IconID)
	}

	for i, row := range rows {
		y := SkillRowStartY + int16(i)*SkillRowHeight
		hitboxID := SkillRowHitBase + int32(i)
		hitboxFlags := uiFlagVisible
		if row.CanToggle {
			hitboxFlags = uiFlagButton
		}
		writeUILabel(buf, hitboxID, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 176, y, 56, SkillRowHeight, hitboxFlags, "")
	}

	writeUILabel(buf, SkillSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	writeUILabel(buf, SkillSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")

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
	downNeighbor := uiNoNeighbor
	if view.CanToggle {
		widgetCount++
		downNeighbor = skillRel(SkillDetailToggle)
	}
	focus := skillRel(SkillDetailUpgrade)

	bodyText := BuildSkillDetailBodyText(view)
	lines := estimateRichTextLines(bodyText, 12)
	btnY := int16(46 + lines*16 + 6)
	if btnY < 184 {
		btnY = 184
	}
	if btnY > 238 {
		btnY = 238
	}
	bodyH := btnY - 46

	writeUIFormHeader(buf, SkillListFormBase, 1, SkillFormWidth, SkillFormHeight, focus, 12, 13, SkillThemedCmd, widgetCount)
	writeUIIcon(buf, SkillDetailIcon, 24, 26, view.IconID)
	writeUILabel(buf, SkillDetailName, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 44, 26, 172, 18, uiFlagVisible, view.Name)
	writeUIRichText(buf, SkillDetailBody, 24, 46, 192, bodyH, uiFlagVisible, bodyText)
	writeUILabel(buf, SkillDetailUpgrade, uiNoNeighbor, downNeighbor, uiNoNeighbor, skillRel(SkillDetailUpgradeMax), 24, btnY, 86, 22, uiFlagButton, "学习技能")
	writeUILabel(buf, SkillDetailUpgradeMax, uiNoNeighbor, downNeighbor, skillRel(SkillDetailUpgrade), uiNoNeighbor, 126, btnY, 86, 22, uiFlagButton, "最大升级")
	if view.CanToggle {
		toggleText := "设为开启"
		if view.IsToggled {
			toggleText = "设为关闭"
		}
		writeUILabel(buf, SkillDetailToggle, skillRel(SkillDetailUpgrade), uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 76, btnY+28, 88, 22, uiFlagButton, toggleText)
	}
	writeUILabel(buf, SkillSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	writeUILabel(buf, SkillSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")

	return buf.Bytes()
}

func SkillTableRowText(row SkillDisplayRow) string {
	name := padRunes(row.ShownName(), 4, "\u3000")
	level := padRunes(fmt.Sprintf("%d/%d", row.Level, row.MaxLevel), 4, " ")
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

func SkillListChromeText(page, pages int) string {
	if pages <= 0 {
		pages = 1
	}
	return SkillChromeText("技能列表", "操作", "返回", page, pages)
}

func SkillDetailChromeText() string {
	return SkillChromeText("技能信息", "", "返回", 0, 0)
}

// SkillDetailStylePacket 技能详情页图标去框与名称左对齐样式包（OpCode 1608 SubCmd 2）
func SkillDetailStylePacket() *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(SkillListFormID)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(3)
	pkt.AddInt(SkillDetailIcon)
	pkt.AddInt(skillPlainTextFlag)
	pkt.AddInt(1)
	pkt.AddInt(SkillDetailName)
	pkt.AddInt(skillPlainTextFlag)
	pkt.AddInt(1)
	pkt.AddInt(SkillDetailName)
	pkt.AddInt(skillCenterAlignFlag)
	pkt.AddInt(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

// SkillDetailNamePacket 技能详情名称文本包（OpCode 2500）
func SkillDetailNamePacket(name string, learned bool) *protocol.Packet {
	colorPrefix := "a"
	if learned {
		colorPrefix = "0"
	}
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(SkillDetailName)
	pkt.AddShort(1)
	pkt.AddString(colorPrefix + name)
	return pkt
}

func SkillChromePacket(chrome string) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(SkillListFormBase)
	pkt.AddShort(1)
	pkt.AddString(chrome)
	return pkt
}

func SkillTableFillPacket(rows []SkillDisplayRow) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(SkillListTable)
	pkt.AddShort(1)
	pkt.AddString(SkillTableFillText(rows))
	return pkt
}

// SkillNamePlainPacket 设置纯文本渲染与表格选中阴影（OpCode 1608 SubCmd 2）
func SkillNamePlainPacket(n int) *protocol.Packet {
	ids := []int32{SkillPageLabel, SkillColName, SkillColLevel, SkillColStatus}
	for i := 0; i < n; i++ {
		ids = append(ids, SkillRowHitBase+int32(i))
	}
	flagCount := len(ids)
	if n > 0 {
		flagCount++
	}

	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(SkillListFormID)
	pkt.AddByte(0)
	pkt.AddByte(int8(n))
	for i := 0; i < n; i++ {
		iconID := SkillRowWidgetBase + int32(i)*int32(SkillRowWidgetCount)
		pkt.AddInt(iconID)
	}
	pkt.AddByte(0)
	pkt.AddByte(int8(flagCount))
	for _, id := range ids {
		pkt.AddInt(id)
		pkt.AddInt(skillPlainTextFlag)
		pkt.AddInt(1)
	}
	if n > 0 {
		pkt.AddInt(SkillListTable)
		pkt.AddInt(skillTableSelectFlag)
		pkt.AddInt(1)
	}
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

// SkillIconShowPacket 显示技能行图标（OpCode 1608 SubCmd 2）
func SkillIconShowPacket(n int) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(SkillListFormID)
	pkt.AddByte(int8(n))
	for i := 0; i < n; i++ {
		iconID := SkillRowWidgetBase + int32(i)*int32(SkillRowWidgetCount)
		pkt.AddInt(iconID)
	}
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}
