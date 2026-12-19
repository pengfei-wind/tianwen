package ui

import (
	"bytes"
	"fmt"

	"tw_wind/lib/protocol"
)

// 邮件发送窗体（Form 235）、收信窗体（Form 237）、全部提取确认窗体（Form 301）及快捷入口资源号
const (
	MailSendFormID       int32 = 235
	MailSendFormBase     int32 = 235000
	MailSendMenuResource int32 = 235000

	MailSendToLabel      int32 = 235001
	MailSendTitleLabel   int32 = 235002
	MailSendContentLabel int32 = 235003
	MailSendSilverLabel  int32 = 235004
	MailSendAttachLabel  int32 = 235005
	MailSendWealthLabel  int32 = 235006
	MailSendHintLabel    int32 = 235007

	// 输入框 ID 严格递增，确保客户端 SubCmd=9 采集顺序固定为收件人、主题、正文、银两
	MailSendToInput      int32 = 235011
	MailSendTitleInput   int32 = 235012
	MailSendContentInput int32 = 235013
	MailSendSilverInput  int32 = 235014

	// 动作表格尾号 60 触发客户端在点击按钮时先发送 SubCmd=9 批量提交输入框文本
	MailSendActionTable int32 = 235060

	MailSendActionSubmit      int32 = 1
	MailSendActionPickAttach  int32 = 2
	MailSendActionClearAttach int32 = 3
	MailSendActionReset       int32 = 4

	MailAttachHintLabel     int32 = 235071
	MailAttachTabBag        int32 = 235072
	MailAttachTabMat        int32 = 235073
	MailAttachBtnBack       int32 = 235074
	MailAttachBagTable      int32 = 235075
	MailAttachPopupMenuSpec       = "选为附件@1_查看@2"

	MailSendSoftLeft  int32 = 235097
	MailSendSoftRight int32 = 235098

	MailInboxFormID       int32 = 237
	MailInboxFormBase     int32 = 237000
	MailInboxMenuResource int32 = 237000
	MailInboxPagePrev     int32 = 237003
	MailInboxPageNext     int32 = 237004

	MailInboxColSender  int32 = 237011
	MailInboxColTitle   int32 = 237012
	MailInboxColRemain  int32 = 237013
	MailInboxListTable  int32 = 237015
	MailInboxEmptyLabel int32 = 237016

	MailDetailSenderKey   int32 = 237021
	MailDetailSenderVal   int32 = 237022
	MailDetailTitleKey    int32 = 237023
	MailDetailTitleVal    int32 = 237024
	MailDetailContentRich int32 = 237025
	MailDetailAttachTable int32 = 237026
	MailDetailBtnClaim    int32 = 237027
	MailDetailBtnDelete   int32 = 237028
	MailDetailBtnReply    int32 = 237029

	MailInboxSoftLeft  int32 = 237097
	MailInboxSoftRight int32 = 237098

	MailClaimAllFormID          int32 = 301
	MailClaimAllFormBase        int32 = 301000
	MailClaimAllPagePrev        int32 = 301003
	MailClaimAllPageNext        int32 = 301004
	MailClaimAllPromptLabel     int32 = 301011
	MailClaimAllColItem         int32 = 301012
	MailClaimAllColSender       int32 = 301013
	MailClaimAllListTable       int32 = 301015
	MailClaimAllSoftLeft        int32 = 301091
	MailClaimAllSoftRight       int32 = 301092
	MailClaimAllConfirmResource int32 = 301096
	MailClaimAllMenuResource    int32 = 301097
	MailDeleteAllMenuResource   int32 = 301098

	MailEnvelopeIconID    int32 = 5850000
	MailInboxPageSize           = 6
	MailClaimAllPageSize        = 7
	MailInboxRowClickBase       = 20

	mailButtonTableFlag   int32 = 1
	mailTextModeFree      byte  = 4
	mailTextModeNumeric   byte  = 8
	mailSendWidgetCount   byte  = 14
	mailAttachWidgetCount byte  = 7
)

func mailSendRel(id int32) int8 {
	return RelID(MailSendFormBase, id)
}

func mailInboxRel(id int32) int8 {
	return RelID(MailInboxFormBase, id)
}

func mailClaimAllRel(id int32) int8 {
	return RelID(MailClaimAllFormBase, id)
}

// IsMailSendFormResource 判断资源编号是否属于发信窗体（Form 235）
func IsMailSendFormResource(resourceID int32) bool {
	return resourceID == MailSendFormID || (resourceID >= MailSendFormBase && resourceID < MailSendFormBase+1000)
}

// IsMailInboxFormResource 判断资源编号是否属于收信窗体（Form 237）
func IsMailInboxFormResource(resourceID int32) bool {
	return resourceID == MailInboxFormID || (resourceID >= MailInboxFormBase && resourceID < MailInboxFormBase+1000)
}

// IsMailClaimAllFormResource 判断资源编号是否属于全部提取确认窗体（Form 301），排除 301096/301097/301098 快捷指令
func IsMailClaimAllFormResource(resourceID int32) bool {
	return resourceID == MailClaimAllFormID || (resourceID >= MailClaimAllFormBase && resourceID <= 301095)
}

// BuildMailSendUI 构建 Form 235 写信界面布局
func BuildMailSendUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, MailSendToLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 12, 28, 58, 18, FlagVisible, "收件人")
	widgetCount++
	WriteTextBox(body, MailSendToInput, NoNeighbor, NoNeighbor, mailSendRel(MailSendActionTable), mailSendRel(MailSendTitleInput), 72, 26, 156, 22, FlagButton, 20, mailTextModeFree)
	widgetCount++

	WriteLabel(body, MailSendTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 12, 58, 58, 18, FlagVisible, "主题")
	widgetCount++
	WriteTextBox(body, MailSendTitleInput, NoNeighbor, NoNeighbor, mailSendRel(MailSendToInput), mailSendRel(MailSendContentInput), 72, 56, 156, 22, FlagButton, 24, mailTextModeFree)
	widgetCount++

	WriteLabel(body, MailSendContentLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 12, 88, 58, 18, FlagVisible, "正文")
	widgetCount++
	WriteTextBox(body, MailSendContentInput, NoNeighbor, NoNeighbor, mailSendRel(MailSendTitleInput), mailSendRel(MailSendSilverInput), 72, 86, 156, 24, FlagButton, 100, mailTextModeFree)
	widgetCount++

	WriteLabel(body, MailSendSilverLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 12, 120, 58, 18, FlagVisible, "银两")
	widgetCount++
	WriteTextBox(body, MailSendSilverInput, NoNeighbor, NoNeighbor, mailSendRel(MailSendContentInput), mailSendRel(MailSendActionTable), 72, 118, 156, 22, FlagButton, 10, mailTextModeNumeric)
	widgetCount++

	WriteLabel(body, MailSendWealthLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 12, 148, 216, 16, FlagVisible, "随身银两：0")
	widgetCount++
	WriteLabel(body, MailSendAttachLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 12, 168, 216, 18, FlagVisible, "附件：无")
	widgetCount++
	WriteLabel(body, MailSendHintLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 12, 190, 216, 16, FlagVisible, "绑定物品不可作为附件寄送")
	widgetCount++

	WriteTable(body, MailSendActionTable, NoNeighbor, NoNeighbor, mailSendRel(MailSendSilverInput), mailSendRel(MailSendToInput), 16, 214, 208, 52, []int16{104, 104}, []int8{26, 26}, FlagButton)
	widgetCount++

	WriteLabel(body, MailSendSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, MailSendSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	if widgetCount != mailSendWidgetCount {
		panic(fmt.Sprintf("unexpected mail send widget count: %d", widgetCount))
	}

	out := new(bytes.Buffer)
	WriteFormHeader(out, MailSendFormBase, 1, FormWidth, FormHeight, mailSendRel(MailSendToInput), mailSendRel(MailSendSoftLeft), mailSendRel(MailSendSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// MailSendStyleFlagsPacket 构造写信界面无框标签与按钮表格样式包
func MailSendStyleFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		MailSendFormID,
		nil,
		nil,
		WidgetFlag{ID: MailSendToLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: MailSendTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: MailSendContentLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: MailSendSilverLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: MailSendWealthLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: MailSendAttachLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: MailSendHintLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: MailSendActionTable, Flag: mailButtonTableFlag, Value: 1},
		WidgetFlag{ID: MailSendActionTable, Flag: CenterAlignFlag, Value: 1},
	)
}

// BuildMailAttachBagUI 构建 Form 235 附件选择背包子视图布局
func BuildMailAttachBagUI(bagRows int) []byte {
	bagRows = ClampBagRows(bagRows)

	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, MailAttachHintLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 14, 28, 212, 16, FlagVisible, "选择非绑定物品作为附件")
	widgetCount++

	WriteLabel(body, MailAttachTabBag, mailSendRel(MailAttachBtnBack), mailSendRel(MailAttachTabMat), mailSendRel(MailAttachBagTable), mailSendRel(MailAttachBagTable), 30, 48, 48, 20, FlagButton, "背包")
	widgetCount++
	WriteLabel(body, MailAttachTabMat, mailSendRel(MailAttachTabBag), mailSendRel(MailAttachBtnBack), mailSendRel(MailAttachBagTable), mailSendRel(MailAttachBagTable), 82, 48, 48, 20, FlagButton, "材料")
	widgetCount++
	WriteLabel(body, MailAttachBtnBack, mailSendRel(MailAttachTabMat), mailSendRel(MailAttachTabBag), mailSendRel(MailAttachBagTable), mailSendRel(MailAttachBagTable), 146, 48, 64, 20, FlagButton, "返回写信")
	widgetCount++

	cols := make([]int16, BagGridCols)
	for i := range cols {
		cols[i] = 20
	}
	rows := make([]int8, bagRows)
	for i := range rows {
		rows[i] = 20
	}
	gridH := int16(bagRows) * 20
	WriteTable(body, MailAttachBagTable, NoNeighbor, NoNeighbor, mailSendRel(MailAttachTabBag), mailSendRel(MailAttachBtnBack), 30, 72, 180, gridH, cols, rows, FlagButton)
	widgetCount++

	WriteLabel(body, MailSendSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, MailSendSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	if widgetCount != mailAttachWidgetCount {
		panic(fmt.Sprintf("unexpected mail attach widget count: %d", widgetCount))
	}

	out := new(bytes.Buffer)
	WriteFormHeader(out, MailSendFormBase, 1, FormWidth, FormHeight, mailSendRel(MailAttachBagTable), mailSendRel(MailSendSoftLeft), mailSendRel(MailSendSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// MailAttachStyleFlagsPacket 构造附件选择子视图样式包
func MailAttachStyleFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		MailSendFormID,
		nil,
		nil,
		WidgetFlag{ID: MailAttachHintLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: MailAttachTabBag, Flag: CenterAlignFlag, Value: 1},
		WidgetFlag{ID: MailAttachTabMat, Flag: CenterAlignFlag, Value: 1},
		WidgetFlag{ID: MailAttachBtnBack, Flag: CenterAlignFlag, Value: 1},
	)
}

// BuildMailInboxListUI 构建 Form 237 邮件列表界面布局，底栏翻页箭头由四段式标题驱动
func BuildMailInboxListUI(rowCount int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, MailInboxColSender, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 12, 32, 68, 18, FlagVisible, "发件人")
	widgetCount++
	WriteLabel(body, MailInboxColTitle, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 80, 32, 100, 18, FlagVisible, "主题")
	widgetCount++
	WriteLabel(body, MailInboxColRemain, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 174, 32, 56, 18, FlagVisible, "剩余时间")
	widgetCount++

	focus := mailInboxRel(MailInboxSoftRight)
	if rowCount > 0 {
		if rowCount > MailInboxPageSize {
			rowCount = MailInboxPageSize
		}
		rows := make([]int8, rowCount)
		for i := range rows {
			rows[i] = 32
		}
		WriteTable(body, MailInboxListTable, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 10, 52, 220, int16(rowCount)*32, []int16{18, 52, 24, 82, 44}, rows, FlagButton)
		widgetCount++
		focus = mailInboxRel(MailInboxListTable)
	} else {
		WriteLabel(body, MailInboxEmptyLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 20, 120, 200, 24, FlagVisible, "暂无邮件")
		widgetCount++
	}

	WriteLabel(body, MailInboxSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, MailInboxSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, MailInboxFormBase, 1, FormWidth, FormHeight, focus, mailInboxRel(MailInboxSoftLeft), mailInboxRel(MailInboxSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// MailInboxListStyleFlagsPacket 构造邮件列表表头无框与整行高亮样式包
func MailInboxListStyleFlagsPacket(hasRows bool) *protocol.Packet {
	flags := []WidgetFlag{
		{ID: MailInboxColSender, Flag: PlainTextFlag, Value: 1},
		{ID: MailInboxColTitle, Flag: PlainTextFlag, Value: 1},
		{ID: MailInboxColRemain, Flag: PlainTextFlag, Value: 1},
	}
	if hasRows {
		flags = append(flags, WidgetFlag{ID: MailInboxListTable, Flag: TableRowHighlightFlag, Value: 1})
	} else {
		flags = append(flags,
			WidgetFlag{ID: MailInboxEmptyLabel, Flag: PlainTextFlag, Value: 1},
			WidgetFlag{ID: MailInboxEmptyLabel, Flag: CenterAlignFlag, Value: 1},
		)
	}
	return StyleFlagsPacket(MailInboxFormID, nil, nil, flags...)
}

// BuildMailDetailUI 构建 Form 237 邮件详情子视图布局
func BuildMailDetailUI(hasAttachment, canReply bool) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, MailDetailSenderKey, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 24, 34, 54, 18, FlagVisible, "发件人")
	widgetCount++
	WriteLabel(body, MailDetailSenderVal, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 80, 34, 144, 18, FlagVisible, "")
	widgetCount++

	WriteLabel(body, MailDetailTitleKey, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 24, 58, 54, 18, FlagVisible, "主  题")
	widgetCount++
	WriteLabel(body, MailDetailTitleVal, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 80, 58, 144, 18, FlagVisible, "")
	widgetCount++

	WriteRichText(body, MailDetailContentRich, 24, 84, 192, 66, FlagVisible, "")
	widgetCount++

	btnY := int16(188)
	claimUp := NoNeighbor
	deleteUp := NoNeighbor
	claimDown := NoNeighbor
	deleteDown := NoNeighbor
	if canReply {
		claimDown = mailInboxRel(MailDetailBtnReply)
		deleteDown = mailInboxRel(MailDetailBtnReply)
	} else if hasAttachment {
		claimDown = mailInboxRel(MailDetailAttachTable)
		deleteDown = mailInboxRel(MailDetailAttachTable)
	}

	if hasAttachment {
		attachUp := NoNeighbor
		if canReply {
			attachUp = mailInboxRel(MailDetailBtnReply)
		} else {
			attachUp = mailInboxRel(MailDetailBtnClaim)
		}
		WriteTable(body, MailDetailAttachTable, NoNeighbor, NoNeighbor, attachUp, mailInboxRel(MailDetailBtnClaim), 32, 152, 176, 28, []int16{28, 148}, []int8{28}, FlagButton)
		widgetCount++
		claimUp = mailInboxRel(MailDetailAttachTable)
		deleteUp = mailInboxRel(MailDetailAttachTable)
	}

	WriteLabel(body, MailDetailBtnClaim, mailInboxRel(MailDetailBtnDelete), mailInboxRel(MailDetailBtnDelete), claimUp, claimDown, 26, btnY, 84, 24, FlagButton, "提取附件")
	widgetCount++
	WriteLabel(body, MailDetailBtnDelete, mailInboxRel(MailDetailBtnClaim), mailInboxRel(MailDetailBtnClaim), deleteUp, deleteDown, 130, btnY, 84, 24, FlagButton, "删除邮件")
	widgetCount++

	if canReply {
		replyDown := NoNeighbor
		if hasAttachment {
			replyDown = mailInboxRel(MailDetailAttachTable)
		}
		WriteLabel(body, MailDetailBtnReply, NoNeighbor, NoNeighbor, mailInboxRel(MailDetailBtnClaim), replyDown, 78, btnY+34, 84, 24, FlagButton, "回复邮件")
		widgetCount++
	}

	WriteLabel(body, MailInboxSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, MailInboxSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, MailInboxFormBase, 1, FormWidth, FormHeight, mailInboxRel(MailDetailBtnClaim), mailInboxRel(MailInboxSoftLeft), mailInboxRel(MailInboxSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// MailDetailStyleFlagsPacket 构造邮件详情子视图样式包
func MailDetailStyleFlagsPacket(hasAttachment, canReply bool) *protocol.Packet {
	flags := []WidgetFlag{
		{ID: MailDetailSenderKey, Flag: PlainTextFlag, Value: 1},
		{ID: MailDetailSenderVal, Flag: PlainTextFlag, Value: 1},
		{ID: MailDetailTitleKey, Flag: PlainTextFlag, Value: 1},
		{ID: MailDetailTitleVal, Flag: PlainTextFlag, Value: 1},
		{ID: MailDetailBtnClaim, Flag: CenterAlignFlag, Value: 1},
		{ID: MailDetailBtnDelete, Flag: CenterAlignFlag, Value: 1},
	}
	if hasAttachment {
		flags = append(flags, WidgetFlag{ID: MailDetailAttachTable, Flag: TableRowHighlightFlag, Value: 1})
	}
	if canReply {
		flags = append(flags, WidgetFlag{ID: MailDetailBtnReply, Flag: CenterAlignFlag, Value: 1})
	}
	return StyleFlagsPacket(MailInboxFormID, nil, nil, flags...)
}

// BuildMailClaimAllUI 构建 Form 301 全部提取确认界面布局，左软键触发 301096 确认提取
func BuildMailClaimAllUI(rowCount int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, MailClaimAllPromptLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 12, 28, 216, 18, FlagVisible, "您确定要提取以下物品吗？")
	widgetCount++
	WriteLabel(body, MailClaimAllColItem, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 16, 48, 128, 16, FlagVisible, "物品")
	widgetCount++
	WriteLabel(body, MailClaimAllColSender, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 156, 48, 72, 16, FlagVisible, "发件人")
	widgetCount++

	focus := mailClaimAllRel(MailClaimAllSoftRight)
	if rowCount > 0 {
		if rowCount > MailClaimAllPageSize {
			rowCount = MailClaimAllPageSize
		}
		rows := make([]int8, rowCount)
		for i := range rows {
			rows[i] = 26
		}
		WriteTable(body, MailClaimAllListTable, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 12, 66, 216, int16(rowCount)*26, []int16{24, 120, 72}, rows, FlagButton)
		widgetCount++
		focus = mailClaimAllRel(MailClaimAllListTable)
	}

	WriteLabel(body, MailClaimAllSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, MailClaimAllSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, MailClaimAllFormBase, 1, FormWidth, FormHeight, focus, mailClaimAllRel(MailClaimAllSoftLeft), mailClaimAllRel(MailClaimAllSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// MailClaimAllStyleFlagsPacket 构造全部提取确认界面样式包
func MailClaimAllStyleFlagsPacket(hasRows bool) *protocol.Packet {
	flags := []WidgetFlag{
		{ID: MailClaimAllPromptLabel, Flag: PlainTextFlag, Value: 1},
		{ID: MailClaimAllColItem, Flag: PlainTextFlag, Value: 1},
		{ID: MailClaimAllColSender, Flag: PlainTextFlag, Value: 1},
	}
	if hasRows {
		flags = append(flags, WidgetFlag{ID: MailClaimAllListTable, Flag: TableRowHighlightFlag, Value: 1})
	}
	return StyleFlagsPacket(MailClaimAllFormID, nil, nil, flags...)
}
