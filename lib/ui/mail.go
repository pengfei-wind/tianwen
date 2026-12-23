package ui

import (
	"bytes"
	"fmt"

	"tw_wind/lib/protocol"
)

// 邮件发送窗体（Form 235）、数量弹窗（Form 238）、收信窗体（Form 237）、全部提取确认窗体（Form 301）及快捷入口资源号
const (
	MailSendFormID       int32 = 235
	MailSendFormBase     int32 = 235000
	MailSendMenuResource int32 = 235000
	MailSendPagePrev     int32 = 235003
	MailSendPageNext     int32 = 235004

	MailSendToLabel           int32 = 235001
	MailSendTitleLabel        int32 = 235002
	MailSendAttachPromptLabel int32 = 235005
	MailSendSilverIcon        int32 = 235006

	// 输入框 ID 严格递增，确保客户端 SubCmd=9 采集顺序固定为收件人、主题、正文、银两
	MailSendToInput      int32 = 235011
	MailSendTitleInput   int32 = 235012
	MailSendContentInput int32 = 235013
	MailSendSilverInput  int32 = 235014

	// 动作与槽位表格尾号位于 60..69，按钮触发 SubCmd=9 批量提交输入框文本
	MailSendActionTable     int32 = 235060
	MailSendRecipTable      int32 = 235061
	MailSendAttachSlotTable int32 = 235062
	MailSendClearTable      int32 = 235063

	MailSendActionSubmit      int32 = 1
	MailSendActionClearAttach int32 = 3
	MailSendActionRecipList   int32 = 5

	// 触发值 150 让客户端在点击附件槽位时原生叠加打开 Form 93 背包与材料选择面板
	MailSendAttachPickTrigger int32 = 150
	MailSendBagPopupMenuSpec        = "添加@1_查看@2"
	MailAttachEmptyIconID     int32 = 5610000
	MailSilverIconID          int32 = 5690000

	MailRecipColName      int32 = 235081
	MailRecipColLevel     int32 = 235082
	MailRecipColFriend    int32 = 235083
	MailRecipListTable    int32 = 235085
	MailRecipEmptyLabel   int32 = 235086
	MailRecipPageSize           = 6
	MailRecipRowClickBase       = 20

	MailSendSoftLeft  int32 = 235097
	MailSendSoftRight int32 = 235098

	MailSendConfirmDialogID int32 = 235901

	MailQtyFormID        int32 = 238
	MailQtyFormBase      int32 = 238000
	MailQtyTitleLabel    int32 = 238001
	MailQtyInput         int32 = 238011
	MailQtyActionTable   int32 = 238060
	MailQtyActionConfirm int32 = 1
	MailQtyActionCancel  int32 = 2
	MailQtySoftLeft      int32 = 238097
	MailQtySoftRight     int32 = 238098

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

	mailButtonTableFlag      = ButtonTableFlag
	mailTextModeFree         = TextModeFree
	mailTextModeNumeric      = TextModeNumeric
	mailSendWidgetCount byte = 14
	mailQtyWidgetCount  byte = 5
)

func mailSendRel(id int32) int8 {
	return RelID(MailSendFormBase, id)
}

func mailQtyRel(id int32) int8 {
	return RelID(MailQtyFormBase, id)
}

func mailInboxRel(id int32) int8 {
	return RelID(MailInboxFormBase, id)
}

func mailClaimAllRel(id int32) int8 {
	return RelID(MailClaimAllFormBase, id)
}

// IsMailSendFormResource 判断资源编号是否属于发信窗体（Form 235）
func IsMailSendFormResource(resourceID int32) bool {
	return IsFormResource(resourceID, MailSendFormID, MailSendFormBase)
}

// IsMailQtyFormResource 判断资源编号是否属于附件数量弹窗（Form 238）
func IsMailQtyFormResource(resourceID int32) bool {
	return IsFormResource(resourceID, MailQtyFormID, MailQtyFormBase)
}

// IsMailInboxFormResource 判断资源编号是否属于收信窗体（Form 237）
func IsMailInboxFormResource(resourceID int32) bool {
	return IsFormResource(resourceID, MailInboxFormID, MailInboxFormBase)
}

// IsMailClaimAllFormResource 判断资源编号是否属于全部提取确认窗体（Form 301），排除 301096/301097/301098 快捷指令
func IsMailClaimAllFormResource(resourceID int32) bool {
	return resourceID == MailClaimAllFormID || (resourceID >= MailClaimAllFormBase && resourceID <= 301095)
}

// BuildMailSendUI 构建 Form 235 发送邮件界面布局
func BuildMailSendUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, MailSendToLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 20, 30, 46, 18, FlagVisible, "收件人")
	widgetCount++
	WriteTextBox(body, MailSendToInput, mailSendRel(MailSendActionTable), mailSendRel(MailSendTitleInput), NoNeighbor, mailSendRel(MailSendRecipTable), 68, 28, 72, 20, FlagButton, 20, mailTextModeFree)
	widgetCount++
	WriteTable(body, MailSendRecipTable, mailSendRel(MailSendActionTable), mailSendRel(MailSendTitleInput), mailSendRel(MailSendToInput), NoNeighbor, 142, 28, 78, 20, []int16{78}, []int8{20}, FlagButton)
	widgetCount++

	WriteLabel(body, MailSendTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 20, 54, 46, 18, FlagVisible, "主  题")
	widgetCount++
	WriteTextBox(body, MailSendTitleInput, mailSendRel(MailSendToInput), mailSendRel(MailSendContentInput), NoNeighbor, NoNeighbor, 68, 52, 152, 20, FlagButton, 24, mailTextModeFree)
	widgetCount++

	WriteTextBox(body, MailSendContentInput, mailSendRel(MailSendTitleInput), mailSendRel(MailSendAttachSlotTable), NoNeighbor, NoNeighbor, 20, 76, 200, 56, FlagButton, 80, mailTextModeFree)
	widgetCount++

	WriteLabel(body, MailSendAttachPromptLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 20, 138, 200, 18, FlagVisible, "请选择需要邮寄的物品")
	widgetCount++
	WriteTable(body, MailSendAttachSlotTable, mailSendRel(MailSendContentInput), mailSendRel(MailSendSilverInput), NoNeighbor, mailSendRel(MailSendClearTable), 24, 160, 144, 24, []int16{26, 118}, []int8{24}, FlagButton)
	widgetCount++
	WriteTable(body, MailSendClearTable, mailSendRel(MailSendContentInput), mailSendRel(MailSendSilverInput), mailSendRel(MailSendAttachSlotTable), NoNeighbor, 176, 162, 44, 20, []int16{44}, []int8{20}, FlagButton)
	widgetCount++

	// 银两图标 5690000 是直接贴图资源，使用无边框单格表格承载并在文本注入阶段填入 $5690000
	WriteTable(body, MailSendSilverIcon, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 24, 190, 20, 20, []int16{20}, []int8{20}, FlagVisible)
	widgetCount++
	WriteTextBox(body, MailSendSilverInput, mailSendRel(MailSendAttachSlotTable), mailSendRel(MailSendActionTable), NoNeighbor, NoNeighbor, 50, 190, 64, 20, FlagButton, 10, mailTextModeNumeric)
	widgetCount++

	WriteTable(body, MailSendActionTable, mailSendRel(MailSendSilverInput), mailSendRel(MailSendToInput), NoNeighbor, NoNeighbor, 22, 218, 46, 22, []int16{46}, []int8{22}, FlagButton)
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

// MailSendStyleFlagsPacket 构造发送邮件界面的标签、多行输入框、附件槽、银两图标与按钮样式包
func MailSendStyleFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		MailSendFormID,
		nil,
		nil,
		WidgetFlag{ID: MailSendToLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: MailSendToLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: MailSendTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: MailSendTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: MailSendAttachPromptLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: MailSendAttachPromptLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: MailSendContentInput, Flag: TextModeMultilineFlag, Value: 80},
		WidgetFlag{ID: MailSendAttachSlotTable, Flag: TableRowHighlightFlag, Value: 1},
		WidgetFlag{ID: MailSendSilverIcon, Flag: TableNoGridFlag, Value: 1},
		WidgetFlag{ID: MailSendRecipTable, Flag: mailButtonTableFlag, Value: 1},
		WidgetFlag{ID: MailSendRecipTable, Flag: CenterAlignFlag, Value: 1},
		WidgetFlag{ID: MailSendClearTable, Flag: mailButtonTableFlag, Value: 1},
		WidgetFlag{ID: MailSendClearTable, Flag: CenterAlignFlag, Value: 1},
		WidgetFlag{ID: MailSendActionTable, Flag: mailButtonTableFlag, Value: 1},
		WidgetFlag{ID: MailSendActionTable, Flag: CenterAlignFlag, Value: 1},
	)
}

// BuildMailRecipientListUI 构建 Form 235 收件人好友列表子视图布局
func BuildMailRecipientListUI(rowCount int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, MailRecipColName, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 12, 32, 100, 18, FlagVisible, "姓名")
	widgetCount++
	WriteLabel(body, MailRecipColLevel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 116, 32, 54, 18, FlagVisible, "等级")
	widgetCount++
	WriteLabel(body, MailRecipColFriend, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 172, 32, 58, 18, FlagVisible, "好友度")
	widgetCount++

	focus := mailSendRel(MailSendSoftRight)
	if rowCount > 0 {
		if rowCount > MailRecipPageSize {
			rowCount = MailRecipPageSize
		}
		rows := make([]int8, rowCount)
		for i := range rows {
			rows[i] = 28
		}
		WriteTable(body, MailRecipListTable, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 10, 52, 220, int16(rowCount)*28, []int16{104, 54, 62}, rows, FlagButton)
		widgetCount++
		focus = mailSendRel(MailRecipListTable)
	} else {
		WriteLabel(body, MailRecipEmptyLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 20, 120, 200, 24, FlagVisible, "暂无好友")
		widgetCount++
	}

	WriteLabel(body, MailSendSoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++
	WriteLabel(body, MailSendSoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 195, SoftKeyY, 45, 20, FlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	WriteFormHeader(out, MailSendFormBase, 1, FormWidth, FormHeight, focus, mailSendRel(MailSendSoftLeft), mailSendRel(MailSendSoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// MailRecipientListStyleFlagsPacket 构造收件人好友列表的表头与整行高亮样式包
func MailRecipientListStyleFlagsPacket(hasRows bool) *protocol.Packet {
	flags := []WidgetFlag{
		{ID: MailRecipColName, Flag: PlainTextFlag, Value: 1},
		{ID: MailRecipColLevel, Flag: PlainTextFlag, Value: 1},
		{ID: MailRecipColFriend, Flag: PlainTextFlag, Value: 1},
	}
	if hasRows {
		flags = append(flags, WidgetFlag{ID: MailRecipListTable, Flag: TableRowHighlightFlag, Value: 1})
	} else {
		flags = append(flags,
			WidgetFlag{ID: MailRecipEmptyLabel, Flag: PlainTextFlag, Value: 1},
			WidgetFlag{ID: MailRecipEmptyLabel, Flag: CenterAlignFlag, Value: 1},
		)
	}
	return StyleFlagsPacket(MailSendFormID, nil, nil, flags...)
}

// BuildMailQtyUI 构建 Form 238 悬浮附件数量输入弹窗
func BuildMailQtyUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	WriteLabel(body, MailQtyTitleLabel, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 30, 56, 180, 18, FlagVisible, "请输入数量")
	widgetCount++
	WriteTextBox(body, MailQtyInput, mailQtyRel(MailQtyActionTable), mailQtyRel(MailQtyActionTable), NoNeighbor, NoNeighbor, 30, 78, 180, 20, FlagButton, 3, mailTextModeNumeric)
	widgetCount++
	WriteTable(body, MailQtyActionTable, mailQtyRel(MailQtyInput), mailQtyRel(MailQtyInput), NoNeighbor, NoNeighbor, 30, 104, 180, 22, []int16{48, 84, 48}, []int8{22}, FlagButton)
	widgetCount++

	WriteLabel(body, MailQtySoftLeft, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, 0, 0, 0, 0, "")
	widgetCount++
	WriteLabel(body, MailQtySoftRight, NoNeighbor, NoNeighbor, NoNeighbor, NoNeighbor, 0, 0, 0, 0, 0, "")
	widgetCount++

	if widgetCount != mailQtyWidgetCount {
		panic(fmt.Sprintf("unexpected mail qty widget count: %d", widgetCount))
	}

	out := new(bytes.Buffer)
	WriteFormHeaderAt(out, MailQtyFormBase, 1, 20, 48, 200, 108, mailQtyRel(MailQtyInput), mailQtyRel(MailQtySoftLeft), mailQtyRel(MailQtySoftRight), ThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

// MailQtyStyleFlagsPacket 构造数量输入弹窗的标题与按钮表格样式包
func MailQtyStyleFlagsPacket() *protocol.Packet {
	return StyleFlagsPacket(
		MailQtyFormID,
		nil,
		nil,
		WidgetFlag{ID: MailQtyTitleLabel, Flag: PlainTextFlag, Value: 1},
		WidgetFlag{ID: MailQtyTitleLabel, Flag: CenterAlignFlag, Value: 0},
		WidgetFlag{ID: MailQtyActionTable, Flag: mailButtonTableFlag, Value: 1},
		WidgetFlag{ID: MailQtyActionTable, Flag: CenterAlignFlag, Value: 1},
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
