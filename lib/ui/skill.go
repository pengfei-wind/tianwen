package ui

import (
	"bytes"
	"fmt"
	"strings"

	"tw_wind/lib/protocol"
)

// Form 187 技能面板及组件编号
const (
	SkillListFormID   int32 = 187
	SkillListFormBase int32 = 187000
	SkillTabMenJi     int32 = 187016
	SkillTabMenXiu    int32 = 187001
	SkillPagePrev     int32 = 187003
	SkillPageNext     int32 = 187004
	SkillListTable    int32 = 187005
	SkillTabTongXiu   int32 = 187006
	SkillTabLife      int32 = 187007
	SkillPageLabel    int32 = 187008
	SkillTitleWidget  int32 = 187010
	SkillColName      int32 = 187011
	SkillSoftLeft     int32 = 187012
	SkillSoftRight    int32 = 187013
	SkillColLevel     int32 = 187014
	SkillColStatus    int32 = 187015
	SkillChromeReturn int32 = 187020

	SkillDetailIcon       int32 = 187030
	SkillDetailName       int32 = 187031
	SkillDetailBody       int32 = 187032
	SkillDetailUpgrade    int32 = 187046
	SkillDetailUpgradeMax int32 = 187047

	SkillSilverConfirmDialogID int32 = 187901

	SkillMenuResource int32 = 187000

	SkillPopupIdxViewOnly  = 0
	SkillPopupIdxActive    = 1
	SkillPopupIdxToggleOff = 2
	SkillPopupIdxToggleOn  = 3

	SkillPopupActionView     int32 = 1
	SkillPopupActionEnable   int32 = 2
	SkillPopupActionDisable  int32 = 3
	SkillPopupActionShortcut int32 = 4

	SkillPopupSpecViewOnly  = "查看@1"
	SkillPopupSpecActive    = "查看@1_设置快捷键@4"
	SkillPopupSpecToggleOff = "查看@1_开启@2"
	SkillPopupSpecToggleOn  = "查看@1_关闭@3"

	SkillFormWidth         int16 = FormWidth
	SkillFormHeight        int16 = FormHeight
	SkillThemedCmd         int16 = ThemedCmd
	SkillWidgetCount       byte  = 12
	SkillDetailWidgetCount byte  = 7
	SkillTableCols               = 4
	SkillTableRowToken           = 20
	SkillRowStartY         int16 = 122
	SkillRowHeight         int16 = 24
	SkillSoftKeyY          int16 = SoftKeyY
	SkillTableX            int16 = 8
	SkillTableW            int16 = 224

	SkillStatusDash = "—"
)

// SkillDisplayRow 技能列表单行数据
type SkillDisplayRow struct {
	Name            string
	Level           int16
	MaxLevel        int16
	IconID          int32
	DisplayName     string
	CanToggle       bool
	IsToggled       bool
	CanBindShortcut bool
}

// ShownName 返回优先显示的技能名称
func (row SkillDisplayRow) ShownName() string {
	if row.DisplayName != "" {
		return row.DisplayName
	}
	return row.Name
}

// SkillListPopupMenus 返回技能列表表格对应的弹出选择框配置列表
func SkillListPopupMenus() []string {
	return []string{
		SkillPopupSpecViewOnly,
		SkillPopupSpecActive,
		SkillPopupSpecToggleOff,
		SkillPopupSpecToggleOn,
	}
}

// SkillRowPopupIndex 根据技能类型与开关状态返回对应的弹窗菜单索引
func SkillRowPopupIndex(row SkillDisplayRow) int {
	if row.CanToggle {
		if row.IsToggled {
			return SkillPopupIdxToggleOn
		}
		return SkillPopupIdxToggleOff
	}
	if row.CanBindShortcut {
		return SkillPopupIdxActive
	}
	return SkillPopupIdxViewOnly
}

// SkillDetailView 技能信息弹窗数据
type SkillDetailView struct {
	Name                 string
	IconID               int32
	Level                int16
	MaxLevel             int16
	CostMP               int32
	CurrentEffect        string
	ReqLevel             string
	ReqLevelInsufficient bool
	ReqSect              string
	CoinLabel            string
	ReqSilver            string
	ReqCoinInsufficient  bool
	ReqCult              string
	ReqCultInsufficient  bool
	ReqExp               string
	ReqExpInsufficient   bool
	ReqSkill             string
	Description          string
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

// SkillTablePopupAction 从技能列表 1608/2 封包中解析被点击的行索引与弹出菜单动作码
func SkillTablePopupAction(pkt *protocol.Packet, extra int32, rowCount int) (int, int32) {
	var actionCode int32
	if pkt != nil && len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = int32(actVal)
		}
	}
	if pkt != nil && len(pkt.Elements) >= 4 {
		if tokVal, ok := pkt.GetInteger(3); ok && tokVal >= int64(SkillTableRowToken) {
			row := int(tokVal) - SkillTableRowToken
			if row >= 0 && row < rowCount {
				return row, actionCode
			}
		}
	}
	if pkt != nil && len(pkt.Elements) >= 9 {
		if rowVal, ok := pkt.GetInteger(8); ok {
			row := int(rowVal) / SkillTableCols
			if row >= 0 && row < rowCount {
				return row, actionCode
			}
		}
	}
	row := int(extra - int32(SkillTableRowToken))
	if row >= 0 && row < rowCount {
		return row, actionCode
	}
	return -1, actionCode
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
	return SkillWidgetCount + 1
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
	WriteLabel(buf, SkillTabMenJi, NoNeighbor, skillRel(SkillPagePrev), NoNeighbor, skillRel(SkillTabMenXiu), 6, 32, 54, 26, FlagButton, "门技")
	WriteLabel(buf, SkillTabMenXiu, NoNeighbor, skillRel(SkillPagePrev), skillRel(SkillTabMenJi), skillRel(SkillTabTongXiu), 64, 32, 54, 26, FlagButton, "门修")
	WriteLabel(buf, SkillTabTongXiu, NoNeighbor, skillRel(SkillPageNext), skillRel(SkillTabMenXiu), skillRel(SkillTabLife), 122, 32, 54, 26, FlagButton, "通修")
	WriteLabel(buf, SkillTabLife, NoNeighbor, skillRel(SkillPageNext), skillRel(SkillTabTongXiu), NoNeighbor, 180, 32, 54, 26, FlagButton, "生活")
	WriteLabel(buf, SkillPagePrev, skillRel(SkillTabMenJi), rowDown, NoNeighbor, skillRel(SkillPageNext), 16, 66, 80, 26, FlagButton, "*上一页")
	WriteLabel(buf, SkillPageLabel, NoNeighbor, NoNeighbor, goldLeft, NoNeighbor, 104, 68, 32, 22, FlagVisible, fmt.Sprintf("%d/%d", page+1, pageCount))
	WriteLabel(buf, SkillPageNext, skillRel(SkillTabLife), rowDown, skillRel(SkillPagePrev), NoNeighbor, 144, 66, 80, 26, FlagButton, "#下一页")
	WriteLabel(buf, SkillColName, NoNeighbor, NoNeighbor, goldLeft, NoNeighbor, 32, 100, 80, 18, FlagVisible, "名称")
	WriteLabel(buf, SkillColLevel, NoNeighbor, NoNeighbor, goldLeft, NoNeighbor, 112, 100, 72, 18, FlagVisible, "等级/满级")
	WriteLabel(buf, SkillColStatus, NoNeighbor, NoNeighbor, goldLeft, NoNeighbor, 184, 100, 48, 18, FlagVisible, "状态")

	if n > 0 {
		rowHs := make([]int8, n)
		for i := range rowHs {
			rowHs[i] = int8(SkillRowHeight)
		}
		WriteTable(buf, SkillListTable, skillRel(SkillPagePrev), NoNeighbor, skillRel(SkillPagePrev), skillRel(SkillPageNext), SkillTableX, SkillRowStartY, SkillTableW, int16(n)*SkillRowHeight, []int16{24, 80, 72, 48}, rowHs, FlagButton)
	}

	WriteLabel(buf, SkillSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SkillSoftKeyY, 45, 20, FlagVisible, "")
	WriteLabel(buf, SkillSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SkillSoftKeyY, 45, 20, FlagVisible, "")

	return buf.Bytes()
}

// BuildSkillDetailBodyText 组装技能详情富文本
func BuildSkillDetailBodyText(view SkillDetailView) string {
	lines := []string{
		fmt.Sprintf("*9技能等级：*0%d", view.Level),
	}
	if view.CostMP > 0 {
		lines = append(lines, fmt.Sprintf("*9消耗mp：*0%d", view.CostMP))
	}
	if view.CurrentEffect != "" {
		lines = append(lines, "*9法术效果：*0"+view.CurrentEffect)
	}
	if view.MaxLevel > 0 && view.Level >= view.MaxLevel {
		lines = append(lines, " ", "*9已学至最高等级")
		return strings.Join(lines, "_")
	}
	lines = append(lines, " ", "*9升级所需条件", " ")
	reqLevelLine := "*0所需等级：" + view.ReqLevel
	if view.ReqLevelInsufficient {
		reqLevelLine = "*0所需等级：*2" + view.ReqLevel
	}
	coinLabel := view.CoinLabel
	if coinLabel == "" {
		coinLabel = "消耗银两"
	}
	reqCoinLine := "*0" + coinLabel + "：" + view.ReqSilver
	if view.ReqCoinInsufficient {
		reqCoinLine = "*0" + coinLabel + "：*2" + view.ReqSilver
	}
	reqCultLine := "*0消耗修为：" + view.ReqCult
	if view.ReqCultInsufficient {
		reqCultLine = "*0消耗修为：*2" + view.ReqCult
	}
	lines = append(lines,
		reqLevelLine,
		"*0所需门派："+view.ReqSect,
		reqCoinLine,
		reqCultLine,
	)
	if view.ReqExp != "" {
		reqExpLine := "*0消耗经验：" + view.ReqExp
		if view.ReqExpInsufficient {
			reqExpLine = "*0消耗经验：*2" + view.ReqExp
		}
		lines = append(lines, reqExpLine)
	}
	if view.ReqSkill != "" {
		lines = append(lines, "*0所需技能："+view.ReqSkill)
	}
	lines = append(lines, "*0技能描述："+view.Description)
	return strings.Join(lines, "_")
}

// BuildSkillDetailUI 构建 Form 187 技能详情弹窗布局
func BuildSkillDetailUI(view SkillDetailView) []byte {
	buf := new(bytes.Buffer)
	isMax := view.MaxLevel > 0 && view.Level >= view.MaxLevel
	bodyText := BuildSkillDetailBodyText(view)

	if isMax {
		WriteFormHeader(buf, SkillListFormBase, 1, SkillFormWidth, SkillFormHeight, NoNeighbor, 12, 13, SkillThemedCmd, 5)
		WriteIcon(buf, SkillDetailIcon, 24, 26, view.IconID)
		WriteLabel(buf, SkillDetailName, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 44, 26, 172, 18, FlagVisible, view.Name)
		WriteRichText(buf, SkillDetailBody, 24, 46, 192, 224, FlagVisible, bodyText)
		WriteLabel(buf, SkillSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SkillSoftKeyY, 45, 20, FlagVisible, "")
		WriteLabel(buf, SkillSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SkillSoftKeyY, 45, 20, FlagVisible, "")
		return buf.Bytes()
	}

	focus := skillRel(SkillDetailUpgrade)
	lines := EstimateRichTextLines(bodyText, 12)
	btnY := int16(46 + lines*16 + 6)
	if btnY < 184 {
		btnY = 184
	}
	if btnY > 238 {
		btnY = 238
	}
	bodyH := btnY - 46

	WriteFormHeader(buf, SkillListFormBase, 1, SkillFormWidth, SkillFormHeight, focus, 12, 13, SkillThemedCmd, SkillDetailWidgetCount)
	WriteIcon(buf, SkillDetailIcon, 24, 26, view.IconID)
	WriteLabel(buf, SkillDetailName, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 44, 26, 172, 18, FlagVisible, view.Name)
	WriteRichText(buf, SkillDetailBody, 24, 46, 192, bodyH, FlagVisible, bodyText)
	WriteLabel(buf, SkillDetailUpgrade, NoNeighbor, NoNeighbor, NoNeighbor, skillRel(SkillDetailUpgradeMax), 24, btnY, 86, 22, FlagButton, "学习技能")
	WriteLabel(buf, SkillDetailUpgradeMax, NoNeighbor, NoNeighbor, skillRel(SkillDetailUpgrade), NoNeighbor, 126, btnY, 86, 22, FlagButton, "最大升级")
	WriteLabel(buf, SkillSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SkillSoftKeyY, 45, 20, FlagVisible, "")
	WriteLabel(buf, SkillSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SkillSoftKeyY, 45, 20, FlagVisible, "")

	return buf.Bytes()
}

// SkillTableFillText 组装四列技能列表整表注入文本，首列以星号前缀内嵌技能图标
func SkillTableFillText(rows []SkillDisplayRow) string {
	parts := make([]string, 0, len(rows)*SkillTableCols)
	for i, row := range rows {
		status := SkillStatusDash
		if row.CanToggle {
			if row.IsToggled {
				status = "开"
			} else {
				status = "关"
			}
		}
		popupIdx := SkillRowPopupIndex(row)
		token := SkillTableRowToken + i
		parts = append(parts,
			fmt.Sprintf("*%d@%d@%d", row.IconID, popupIdx, token),
			fmt.Sprintf("9%s@%d@%d", row.ShownName(), popupIdx, token),
			fmt.Sprintf("9%d/%d@%d@%d", row.Level, row.MaxLevel, popupIdx, token),
			fmt.Sprintf("9%s@%d@%d", status, popupIdx, token),
		)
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

// SkillNamePlainPacket 设置纯文本渲染与整行高亮样式（OpCode 1608 SubCmd 2）
func SkillNamePlainPacket(n int) *protocol.Packet {
	plainIDs := []int32{SkillPageLabel, SkillColName, SkillColLevel, SkillColStatus}
	flags := make([]WidgetFlag, 0, len(plainIDs)+2)
	for _, id := range plainIDs {
		flags = append(flags, WidgetFlag{ID: id, Flag: PlainTextFlag, Value: 1})
	}
	if n > 0 {
		flags = append(flags,
			WidgetFlag{ID: SkillListTable, Flag: TableRowHighlightFlag, Value: 1},
			WidgetFlag{ID: SkillListTable, Flag: TableCellHighlightMask, Value: 0},
		)
	}
	return StyleFlagsPacket(SkillListFormID, nil, nil, flags...)
}
