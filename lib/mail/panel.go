package mail

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"tw_wind/lib/protocol"
	"tw_wind/lib/storage"
	"tw_wind/lib/ui"
)

const (
	sendSubViewCompose    int8 = 0
	sendSubViewRecipients int8 = 1

	inboxSubViewList   int8 = 0
	inboxSubViewDetail int8 = 1
)

type sendConfirmState struct {
	active bool
	req    SendRequest
}

// SendPanelState 发信窗体（Form 235）草稿、附件、好友收件人列表与数量弹窗状态
type SendPanelState struct {
	PageOpen       bool
	subView        int8
	draftInputs    [4]string
	attachBagKind  int8
	attachItemID   int64
	attachName     string
	attachCount    int32
	recipPage      int
	recipPageNames []string
	QtyOpen        bool
	qtyBagKind     int8
	qtyItemID      int64
	qtyItemName    string
	qtyMaxCount    int32
	qtyInputText   string
	pendingConfirm sendConfirmState
}

// ClearAttachment 清空已选中的邮件附件引用
func (st *SendPanelState) ClearAttachment() {
	st.attachBagKind = AttachNone
	st.attachItemID = 0
	st.attachName = ""
	st.attachCount = 0
}

// ClearQtyState 清空堆叠物品数量输入弹窗状态
func (st *SendPanelState) ClearQtyState() {
	st.QtyOpen = false
	st.qtyBagKind = AttachNone
	st.qtyItemID = 0
	st.qtyItemName = ""
	st.qtyMaxCount = 0
	st.qtyInputText = ""
}

// ClearPendingConfirm 清空含附件发信二次确认状态
func (st *SendPanelState) ClearPendingConfirm() {
	st.pendingConfirm = sendConfirmState{}
}

// ClearRemovedAttachmentRef 在背包物品被移除后同步清理关联的邮件附件与数量弹窗引用
func (st *SendPanelState) ClearRemovedAttachmentRef(removedID int64) {
	if st.attachItemID == removedID || int32(st.attachItemID) == int32(removedID) {
		st.ClearAttachment()
	}
	if st.qtyItemID == removedID || int32(st.qtyItemID) == int32(removedID) {
		st.ClearQtyState()
	}
}

// Close 关闭发信窗体并清理临时子弹窗状态
func (st *SendPanelState) Close() {
	st.PageOpen = false
	st.subView = sendSubViewCompose
	st.ClearQtyState()
	st.ClearPendingConfirm()
}

// Reset 重置发信窗体全部状态
func (st *SendPanelState) Reset() {
	*st = SendPanelState{}
}

// InboxPanelState 收信箱窗体（Form 237）翻页与详情状态
type InboxPanelState struct {
	PageOpen       bool
	subView        int8
	page           int
	pageMailIDs    []int64
	selectedMailID int64
}

// Close 关闭收信箱窗体并回退到列表视图
func (st *InboxPanelState) Close() {
	st.PageOpen = false
	st.subView = inboxSubViewList
}

// Reset 重置收信箱窗体全部状态
func (st *InboxPanelState) Reset() {
	*st = InboxPanelState{}
}

// ClaimAllPanelState 全部提取确认窗体（Form 301）翻页状态
type ClaimAllPanelState struct {
	PageOpen    bool
	page        int
	pageMailIDs []int64
}

// Close 关闭全部提取确认窗体
func (st *ClaimAllPanelState) Close() {
	st.PageOpen = false
}

// Reset 重置全部提取确认窗体全部状态
func (st *ClaimAllPanelState) Reset() {
	*st = ClaimAllPanelState{}
}

// OpenSendPanel 打开写信窗体（Form 235），可选预填收件人与主题
func OpenSendPanel(s SessionBridge, st *SendPanelState, prefillTo, prefillTitle string) {
	if s == nil || st == nil {
		return
	}
	if s.InBattleBlocked() {
		s.SendFloatingNotice("战斗中无法发送邮件")
		return
	}

	s.CloseMutuallyExclusivePanels()
	st.Reset()
	st.PageOpen = true
	st.subView = sendSubViewCompose
	st.draftInputs[0] = strings.TrimSpace(prefillTo)
	st.draftInputs[1] = truncateRunes(strings.TrimSpace(prefillTitle), MaxTitleRunes)

	renderSendComposeForm(s, st)
}

func closeSendPanel(s SessionBridge, st *SendPanelState) {
	if st.QtyOpen {
		s.SendUIFormClose(ui.MailQtyFormID)
	}
	st.Close()
	s.SendUIFormClose(ui.MailSendFormID)
}

func renderSendComposeForm(s SessionBridge, st *SendPanelState) {
	st.subView = sendSubViewCompose
	s.SendUIFormOpen(ui.MailSendFormID, "235.ui", ui.BuildMailSendUI(), ui.MailSendBagPopupMenuSpec)
	_ = s.SendPacket(ui.MailSendStyleFlagsPacket())
	refreshSendComposeInPlace(s, st)
}

func formatSendAttachSlotCells(s SessionBridge, st *SendPanelState) (string, string) {
	trigger := ui.MailSendAttachPickTrigger
	emptyIcon := fmt.Sprintf("$%d@%d@0", ui.MailAttachEmptyIconID, trigger)
	emptyName := fmt.Sprintf("9点击放入道具@%d@0", trigger)
	if st.attachBagKind == AttachNone || st.attachItemID <= 0 {
		return emptyIcon, emptyName
	}

	cand, ok := s.FindAttachCandidate(st.attachItemID, st.attachBagKind)
	if !ok || cand.IsBind {
		st.ClearAttachment()
		return emptyIcon, emptyName
	}

	avail := cand.Count
	if avail <= 0 {
		avail = 1
	}
	cnt := st.attachCount
	if cnt <= 0 {
		cnt = 1
	}
	if cnt > avail {
		cnt = avail
	}
	st.attachName = cand.Name
	st.attachCount = cnt

	var iconCell string
	if cand.ProtoID == 0 {
		iconCell = emptyIcon
	} else if cnt > 1 {
		iconCell = fmt.Sprintf("#%d@%d@%d@0", uint32(cand.ProtoID), cnt, trigger)
	} else {
		iconCell = fmt.Sprintf("#%d@0@%d@0", uint32(cand.ProtoID), trigger)
	}
	nameCell := fmt.Sprintf("9%s@%d@0", sanitizeLabelText(cand.Name), trigger)
	return iconCell, nameCell
}

func refreshSendAttachSlotInPlace(s SessionBridge, st *SendPanelState) {
	iconCell, nameCell := formatSendAttachSlotCells(s, st)
	s.SendUIText(ui.MailSendAttachSlotTable, iconCell+"_@"+nameCell)
}

func refreshSendComposeInPlace(s SessionBridge, st *SendPanelState) {
	iconCell, nameCell := formatSendAttachSlotCells(s, st)
	pkt := ui.NewTextBatch().
		Add(ui.MailSendFormBase, "发送邮件_@操作_@返回").
		Add(ui.MailSendToLabel, "9收件人").
		Add(ui.MailSendToInput, st.draftInputs[0]).
		Add(ui.MailSendRecipTable, "9收件人列表@21@5").
		Add(ui.MailSendTitleLabel, "9主  题").
		Add(ui.MailSendTitleInput, st.draftInputs[1]).
		Add(ui.MailSendContentInput, st.draftInputs[2]).
		Add(ui.MailSendAttachPromptLabel, "9请选择需要邮寄的物品").
		Add(ui.MailSendAttachSlotTable, iconCell+"_@"+nameCell).
		Add(ui.MailSendClearTable, "9清除@21@3").
		Add(ui.MailSendSilverIcon, fmt.Sprintf("$%d", ui.MailSilverIconID)).
		Add(ui.MailSendSilverInput, st.draftInputs[3]).
		Add(ui.MailSendActionTable, "9发送@21@1").
		Packet()
	_ = s.SendPacket(pkt)
}

func renderRecipientListForm(s SessionBridge, st *SendPanelState) {
	entries := s.CollectFriendEntries()
	totalPages := 1
	if len(entries) > 0 {
		totalPages = (len(entries) + ui.MailRecipPageSize - 1) / ui.MailRecipPageSize
	}
	if st.recipPage < 0 {
		st.recipPage = 0
	}
	if st.recipPage >= totalPages {
		st.recipPage = totalPages - 1
	}

	start := st.recipPage * ui.MailRecipPageSize
	end := start + ui.MailRecipPageSize
	if end > len(entries) {
		end = len(entries)
	}
	var pageEntries []FriendEntry
	if start < len(entries) {
		pageEntries = entries[start:end]
	}

	st.subView = sendSubViewRecipients
	st.recipPageNames = make([]string, len(pageEntries))
	for i, e := range pageEntries {
		st.recipPageNames[i] = e.Name
	}

	s.SendUIFormOpen(ui.MailSendFormID, "235.ui", ui.BuildMailRecipientListUI(len(pageEntries)))
	_ = s.SendPacket(ui.MailRecipientListStyleFlagsPacket(len(pageEntries) > 0))

	batch := ui.NewTextBatch().
		Add(ui.MailSendFormBase, fmt.Sprintf("收件人_@操作_@返回_@%d/%d", st.recipPage+1, totalPages)).
		Add(ui.MailRecipColName, "9姓名").
		Add(ui.MailRecipColLevel, "9等级").
		Add(ui.MailRecipColFriend, "9好友度")

	if len(pageEntries) > 0 {
		cells := make([]string, 0, len(pageEntries)*3)
		for i, e := range pageEntries {
			tag := ui.MailRecipRowClickBase + i
			cells = append(cells,
				fmt.Sprintf("9%s@%d@0", sanitizeLabelText(e.Name), tag),
				fmt.Sprintf("9%d@%d@0", e.Level, tag),
				fmt.Sprintf("9%d@%d@0", e.Intimacy, tag),
			)
		}
		batch.Add(ui.MailRecipListTable, strings.Join(cells, "_@"))
	} else {
		batch.Add(ui.MailRecipEmptyLabel, "0暂无好友")
	}
	_ = s.SendPacket(batch.Packet())
}

func openQtyModal(s SessionBridge, st *SendPanelState, cand AttachCandidate, bagKind int8, maxCount int32) {
	st.QtyOpen = true
	st.qtyBagKind = bagKind
	st.qtyItemID = cand.InstanceID
	st.qtyItemName = cand.Name
	st.qtyMaxCount = maxCount
	st.qtyInputText = ""

	s.SendUIFormOpen(ui.MailQtyFormID, "238.ui", ui.BuildMailQtyUI())
	_ = s.SendPacket(ui.MailQtyStyleFlagsPacket())

	// 动作表格必须放在最后一项注入，客户端才会按它底部坐标计算悬浮弹窗高度
	pkt := ui.NewTextBatch().
		Add(ui.MailQtyTitleLabel, "9请输入数量").
		Add(ui.MailQtyInput, "").
		Add(ui.MailQtyActionTable, "9确认@21@1_@&_@9返回@21@2").
		Packet()
	_ = s.SendPacket(pkt)
}

func closeQtyModal(s SessionBridge, st *SendPanelState) {
	st.ClearQtyState()
	s.SendUIFormClose(ui.MailQtyFormID)
}

// HandleSendTextBatch 处理发信窗体与数量弹窗的文本框批量上报（SubCmd 9）
func HandleSendTextBatch(st *SendPanelState, pkt *protocol.Packet) {
	if st == nil || pkt == nil || len(pkt.Elements) < 3 {
		return
	}
	batchIdx, okBatch := pkt.GetInteger(1)
	count, okCount := pkt.GetInteger(2)
	if !okBatch || !okCount || batchIdx < 0 || count < 0 {
		return
	}
	if st.QtyOpen {
		if batchIdx == 0 && count >= 1 {
			if val, ok := pkt.GetString(3); ok {
				st.qtyInputText = val
			}
		}
		return
	}
	if !st.PageOpen || st.subView != sendSubViewCompose {
		return
	}
	for i := int64(0); i < count; i++ {
		idx := int(batchIdx)*5 + int(i)
		if idx < 0 || idx >= len(st.draftInputs) {
			continue
		}
		if val, ok := pkt.GetString(3 + int(i)); ok {
			st.draftInputs[idx] = val
		}
	}
}

func extractSendAction(pkt *protocol.Packet, extra int32) int32 {
	valid := func(a int32) bool {
		return a == ui.MailSendActionSubmit || a == ui.MailSendActionClearAttach || a == ui.MailSendActionRecipList
	}
	if valid(extra) {
		return extra
	}
	if pkt != nil && len(pkt.Elements) >= 4 {
		if eVal, ok := pkt.GetInteger(3); ok && valid(int32(eVal)) {
			return int32(eVal)
		}
	}
	return 0
}

func extractQtyAction(pkt *protocol.Packet, extra int32) int32 {
	if extra == ui.MailQtyActionConfirm || extra == ui.MailQtyActionCancel {
		return extra
	}
	if pkt != nil && len(pkt.Elements) >= 4 {
		if eVal, ok := pkt.GetInteger(3); ok {
			a := int32(eVal)
			if a == ui.MailQtyActionConfirm || a == ui.MailQtyActionCancel {
				return a
			}
		}
	}
	if pkt != nil && len(pkt.Elements) >= 9 {
		if cellIdx, ok := pkt.GetInteger(8); ok {
			if cellIdx == 0 {
				return ui.MailQtyActionConfirm
			}
			if cellIdx == 1 || cellIdx == 2 {
				return ui.MailQtyActionCancel
			}
		}
	}
	return 0
}

func extractRecipRow(pkt *protocol.Packet, extra int32) (int, bool) {
	if extra >= ui.MailRecipRowClickBase && extra < ui.MailRecipRowClickBase+ui.MailRecipPageSize {
		return int(extra - ui.MailRecipRowClickBase), true
	}
	if pkt != nil && len(pkt.Elements) >= 4 {
		if eVal, ok := pkt.GetInteger(3); ok && eVal >= 0 && eVal < ui.MailRecipPageSize {
			return int(eVal), true
		}
	}
	if pkt != nil && len(pkt.Elements) >= 9 {
		if cellIdx, ok := pkt.GetInteger(8); ok {
			row := int(cellIdx) / 3
			if row >= 0 && row < ui.MailRecipPageSize {
				return row, true
			}
		}
	}
	return -1, false
}

// HandleQtyUIForm 处理附件数量输入窗体（Form 238）交互事件
func HandleQtyUIForm(s SessionBridge, st *SendPanelState, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || st == nil || subCmd != 2 || !st.QtyOpen {
		return
	}
	switch resourceID {
	case ui.MailQtySoftRight, ui.SkillSoftRight:
		closeQtyModal(s, st)
	case ui.MailQtyActionTable:
		switch extractQtyAction(pkt, extra) {
		case ui.MailQtyActionCancel:
			closeQtyModal(s, st)
		case ui.MailQtyActionConfirm:
			confirmQtySelection(s, st)
		}
	}
}

func confirmQtySelection(s SessionBridge, st *SendPanelState) {
	cand, ok := s.FindAttachCandidate(st.qtyItemID, st.qtyBagKind)
	if !ok {
		closeQtyModal(s, st)
		s.SendFloatingNotice("所选物品已不在背包中")
		return
	}
	if cand.IsBind {
		closeQtyModal(s, st)
		s.SendFloatingNotice("绑定物品不可作为附件寄送")
		return
	}
	maxCnt := cand.Count
	if maxCnt <= 0 {
		maxCnt = 1
	}

	raw := strings.TrimSpace(st.qtyInputText)
	qty, err := strconv.Atoi(raw)
	if err != nil || qty < 1 || int32(qty) > maxCnt {
		s.SendFloatingNotice(fmt.Sprintf("请输入 1~%d 之间的数量", maxCnt))
		return
	}

	st.attachBagKind = st.qtyBagKind
	st.attachItemID = cand.InstanceID
	st.attachName = cand.Name
	st.attachCount = int32(qty)
	closeQtyModal(s, st)
	s.SendUIFormClose(93)
	refreshSendAttachSlotInPlace(s, st)
}

// HandleSendUIForm 处理发信窗体（Form 235）交互事件
func HandleSendUIForm(s SessionBridge, st *SendPanelState, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || st == nil || subCmd != 2 || !st.PageOpen {
		return
	}

	if st.subView == sendSubViewRecipients {
		switch resourceID {
		case ui.MailSendSoftRight, ui.SkillSoftRight:
			renderSendComposeForm(s, st)
		case ui.MailSendPagePrev:
			if extra > 0 && int(extra) != st.recipPage+1 {
				return
			}
			if st.recipPage > 0 {
				st.recipPage--
			}
			renderRecipientListForm(s, st)
		case ui.MailSendPageNext:
			if extra > 0 && int(extra) != st.recipPage+1 {
				return
			}
			st.recipPage++
			renderRecipientListForm(s, st)
		case ui.MailRecipListTable:
			row, ok := extractRecipRow(pkt, extra)
			if ok && row >= 0 && row < len(st.recipPageNames) {
				st.draftInputs[0] = st.recipPageNames[row]
				renderSendComposeForm(s, st)
			}
		}
		return
	}

	switch resourceID {
	case ui.MailSendSoftRight, ui.SkillSoftRight:
		closeSendPanel(s, st)
	case ui.MailSendRecipTable:
		st.recipPage = 0
		renderRecipientListForm(s, st)
	case ui.MailSendClearTable:
		st.ClearAttachment()
		refreshSendAttachSlotInPlace(s, st)
	case ui.MailSendAttachSlotTable:
		handleSendAttachSlotPick(s, st, pkt)
	case ui.MailSendActionTable:
		switch extractSendAction(pkt, extra) {
		case ui.MailSendActionSubmit:
			requestSend(s, st)
		case ui.MailSendActionClearAttach:
			st.ClearAttachment()
			refreshSendAttachSlotInPlace(s, st)
		case ui.MailSendActionRecipList:
			st.recipPage = 0
			renderRecipientListForm(s, st)
		}
	}
}

func handleSendAttachSlotPick(s SessionBridge, st *SendPanelState, pkt *protocol.Packet) {
	var itemID int64
	if pkt != nil && len(pkt.Elements) >= 4 {
		if idVal, ok := pkt.GetInteger(3); ok && idVal > 0 {
			itemID = idVal
		}
	}
	if itemID <= 0 {
		return
	}

	var cand AttachCandidate
	var bagKind int8
	if c, found := s.FindAttachCandidate(itemID, AttachBag); found {
		cand = c
		bagKind = AttachBag
	} else if c, found := s.FindAttachCandidate(itemID, AttachMaterial); found {
		cand = c
		bagKind = AttachMaterial
	} else {
		s.SendFloatingNotice("所选物品已不在背包中")
		return
	}

	actionCode := int64(1)
	if pkt != nil && len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok && actVal > 0 {
			actionCode = actVal
		}
	}
	switch actionCode {
	case 2:
		s.InspectAttachCandidate(cand.InstanceID, bagKind)
	case 1:
		if cand.IsBind {
			s.SendFloatingNotice("绑定物品不可作为附件寄送")
			return
		}
		maxCnt := cand.Count
		if maxCnt <= 0 {
			maxCnt = 1
		}
		if maxCnt <= 1 {
			st.attachBagKind = bagKind
			st.attachItemID = cand.InstanceID
			st.attachName = cand.Name
			st.attachCount = 1
			s.SendUIFormClose(93)
			refreshSendAttachSlotInPlace(s, st)
			return
		}
		openQtyModal(s, st, cand, bagKind, maxCnt)
	}
}

func currentSendRequest(st *SendPanelState) SendRequest {
	return SendRequest{
		ToName:        st.draftInputs[0],
		Title:         st.draftInputs[1],
		Content:       st.draftInputs[2],
		SilverRaw:     st.draftInputs[3],
		AttachBagKind: st.attachBagKind,
		AttachItemID:  st.attachItemID,
		AttachCount:   st.attachCount,
	}
}

func validateSendRequest(s SessionBridge, st *SendPanelState, req SendRequest) (*ValidatedSend, string) {
	if s.InBattleBlocked() {
		return nil, "战斗中无法发送邮件"
	}
	store := s.Store()
	if store == nil {
		return nil, "邮件服务暂不可用"
	}

	toName := strings.TrimSpace(req.ToName)
	title := strings.TrimSpace(req.Title)
	content := strings.TrimSpace(req.Content)
	if toName == "" {
		return nil, "请输入收件人角色名"
	}
	if len([]rune(title)) > MaxTitleRunes {
		return nil, fmt.Sprintf("主题不能超过 %d 个字", MaxTitleRunes)
	}
	if len([]rune(content)) > MaxContentRunes {
		return nil, fmt.Sprintf("正文不能超过 %d 个字", MaxContentRunes)
	}

	silver, err := parseSilverInput(req.SilverRaw)
	if err != nil {
		return nil, err.Error()
	}

	receiverID, receiverName, found := s.ResolveReceiver(toName)
	if !found || receiverID <= 0 {
		return nil, "未找到该收件人角色"
	}
	if receiverID == s.CharID() {
		return nil, "不能给自己发送邮件"
	}

	hasAttach := req.AttachBagKind != AttachNone && req.AttachItemID > 0
	if title == "" && content == "" && silver <= 0 && !hasAttach {
		return nil, "请至少填写主题、正文或添加附件"
	}
	if title == "" {
		title = "无主题"
	}

	existingMails, err := store.ListMailsByReceiver(receiverID, MaxInboxCount+1)
	if err != nil {
		return nil, "查询对方信箱失败，请稍后重试"
	}
	if len(existingMails) >= MaxInboxCount {
		return nil, "对方信箱已满，无法发送"
	}

	if s.SilverCoins() < silver {
		return nil, "随身银两不足"
	}

	out := &ValidatedSend{
		Store:        store,
		ToName:       toName,
		Title:        title,
		Content:      content,
		Silver:       silver,
		ReceiverID:   receiverID,
		ReceiverName: receiverName,
		HasAttach:    hasAttach,
	}

	if hasAttach {
		cand, ok := s.FindAttachCandidate(req.AttachItemID, req.AttachBagKind)
		if !ok {
			st.ClearAttachment()
			refreshSendAttachSlotInPlace(s, st)
			return nil, "所选附件物品已不在背包中"
		}
		if cand.IsBind {
			st.ClearAttachment()
			refreshSendAttachSlotInPlace(s, st)
			return nil, "绑定物品不可作为附件寄送"
		}
		avail := cand.Count
		if avail <= 0 {
			avail = 1
		}
		sendCnt := req.AttachCount
		if sendCnt <= 0 {
			sendCnt = avail
		}
		if sendCnt > avail {
			return nil, fmt.Sprintf("物品数量不足（当前 %d）", avail)
		}
		out.AttachKind = req.AttachBagKind
		out.AttachItemID = cand.InstanceID
		out.AttachName = cand.Name
		out.AttachCount = sendCnt
	}

	return out, ""
}

func requestSend(s SessionBridge, st *SendPanelState) {
	req := currentSendRequest(st)
	valid, errMsg := validateSendRequest(s, st, req)
	if errMsg != "" {
		s.SendFloatingNotice(errMsg)
		return
	}
	if valid.HasAttach || valid.Silver > 0 {
		s.ClearAllPendingNPCDialogs()
		st.pendingConfirm = sendConfirmState{
			active: true,
			req:    req,
		}
		summary := formatSendConfirmSummary(valid.AttachName, valid.Silver)
		s.SendConfirmDialogPacket(ui.MailSendConfirmDialogID, fmt.Sprintf("该邮件含有附件%s，阁下确定要发送吗？", summary))
		return
	}
	executeSend(s, st, req)
}

// HandleSendConfirmDialog 处理发信二次确认弹窗回调
func HandleSendConfirmDialog(s SessionBridge, st *SendPanelState) {
	if s == nil || st == nil {
		return
	}
	pending := st.pendingConfirm
	st.ClearPendingConfirm()
	if !pending.active || !st.PageOpen {
		return
	}
	executeSend(s, st, pending.req)
}

func executeSend(s SessionBridge, st *SendPanelState, req SendRequest) {
	valid, errMsg := validateSendRequest(s, st, req)
	if errMsg != "" {
		s.SendFloatingNotice(errMsg)
		return
	}

	var prep PreparedAttachment
	if valid.HasAttach {
		var err error
		prep, err = s.PrepareSendAttachment(valid.AttachKind, valid.AttachItemID, valid.AttachCount)
		if err != nil {
			st.ClearAttachment()
			refreshSendAttachSlotInPlace(s, st)
			s.SendFloatingNotice(err.Error())
			return
		}
	}

	if valid.Silver > 0 && !s.DeductSilver(valid.Silver) {
		if prep.RollbackFunc != nil {
			prep.RollbackFunc()
		}
		s.SendFloatingNotice("随身银两不足")
		return
	}

	record := &storage.MailRecord{
		SenderCharID:    s.CharID(),
		SenderName:      s.CharName(),
		ReceiverCharID:  valid.ReceiverID,
		ReceiverName:    valid.ReceiverName,
		Title:           valid.Title,
		Content:         valid.Content,
		SilverCoins:     valid.Silver,
		AttachmentType:  prep.AttachType,
		AttachmentData:  prep.AttachData,
		AttachmentName:  prep.AttachName,
		AttachmentCount: prep.AttachCount,
	}

	created, err := valid.Store.CreateMail(record)
	if err != nil {
		if valid.Silver > 0 {
			s.AddSilver(valid.Silver)
		}
		if prep.RollbackFunc != nil {
			prep.RollbackFunc()
		}
		s.SendFloatingNotice("邮件发送失败，请稍后重试")
		return
	}

	for _, pkt := range prep.SyncPackets {
		_ = s.SendPacket(pkt)
	}
	for _, rmID := range prep.RemovedIDs {
		s.ClearRemovedBagSelectionRefs(rmID)
	}
	if valid.Silver > 0 {
		s.SyncWealth()
	}
	_ = s.SavePlayer()

	closeSendPanel(s, st)
	s.SendFloatingNotice("发送成功！")
	s.SendSystemNotice(fmt.Sprintf("已向玩家 %s 发送信件《%s》。", valid.ReceiverName, created.Title))

	unread := 1
	if c, cErr := valid.Store.CountUnreadMails(valid.ReceiverID); cErr == nil && c > 0 {
		unread = c
	}
	s.NotifyOnlineReceiver(valid.ReceiverID, unread, s.CharName(), created.Title)
}

// OpenInboxPanel 打开收信箱列表窗体（Form 237）
func OpenInboxPanel(s SessionBridge, st *InboxPanelState) {
	if s == nil || st == nil {
		return
	}
	if s.InBattleBlocked() {
		s.SendFloatingNotice("战斗中无法查收邮件")
		return
	}

	s.CloseMutuallyExclusivePanels()
	st.Reset()
	st.PageOpen = true
	st.subView = inboxSubViewList
	renderInboxListForm(s, st)
}

func closeInboxPanel(s SessionBridge, st *InboxPanelState) {
	st.Close()
	s.SendUIFormClose(ui.MailInboxFormID)
}

func renderInboxListForm(s SessionBridge, st *InboxPanelState) {
	store := s.Store()
	var mails []*storage.MailRecord
	if store != nil {
		if list, err := store.ListMailsByReceiver(s.CharID(), MaxInboxCount); err == nil {
			mails = list
		}
	}

	total := len(mails)
	unread := 0
	for _, m := range mails {
		if m != nil && (!m.IsRead || !m.IsClaimed) {
			unread++
		}
	}
	_ = s.SendPacket(NewBadgePacket(unread))

	totalPages := (total + ui.MailInboxPageSize - 1) / ui.MailInboxPageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if st.page < 0 {
		st.page = 0
	}
	if st.page >= totalPages {
		st.page = totalPages - 1
	}

	start := st.page * ui.MailInboxPageSize
	end := start + ui.MailInboxPageSize
	if end > total {
		end = total
	}
	pageMails := mails[start:end]
	rowCount := len(pageMails)

	st.subView = inboxSubViewList
	st.pageMailIDs = make([]int64, 0, rowCount)

	s.SendUIFormOpen(ui.MailInboxFormID, "237.ui", ui.BuildMailInboxListUI(rowCount))
	_ = s.SendPacket(ui.MailInboxListStyleFlagsPacket(rowCount > 0))

	batch := ui.NewTextBatch().
		Add(ui.MailInboxFormBase, fmt.Sprintf("邮件列表_@操作_@返回_@%d/%d", st.page+1, totalPages)).
		Add(ui.MailInboxColSender, "9发件人").
		Add(ui.MailInboxColTitle, "9主题").
		Add(ui.MailInboxColRemain, "9剩余时间")

	if rowCount > 0 {
		cells := make([]string, 0, rowCount*5)
		for row, m := range pageMails {
			st.pageMailIDs = append(st.pageMailIDs, m.MailID)
			sender := truncateRunes(sanitizeLabelText(m.SenderName), 4)
			title := truncateRunes(sanitizeLabelText(m.Title), 6)
			if title == "" {
				title = "无主题"
			}
			remain := formatRemainDays(m.CreatedAt)
			action := ui.MailInboxRowClickBase + row

			itemCell := "&"
			if cProto, ok := ResolveAttachmentClientProto(m); ok {
				itemCell = fmt.Sprintf("#%d@0@%d@%d", uint32(cProto), action, row)
			}

			cells = append(
				cells,
				fmt.Sprintf("$%d@%d@%d", ui.MailEnvelopeIconID, action, row),
				fmt.Sprintf("9%s@%d@%d", sender, action, row),
				itemCell,
				fmt.Sprintf("9%s@%d@%d", title, action, row),
				fmt.Sprintf("9%s@%d@%d", remain, action, row),
			)
		}
		batch.Add(ui.MailInboxListTable, strings.Join(cells, "_@"))
	} else {
		batch.Add(ui.MailInboxEmptyLabel, "9暂无邮件")
	}

	_ = s.SendPacket(batch.Packet())
}

func openDetailView(s SessionBridge, st *InboxPanelState, mailID int64) {
	store := s.Store()
	if store == nil || mailID <= 0 {
		return
	}
	m, err := store.GetMail(mailID)
	if err != nil || m == nil || m.ReceiverCharID != s.CharID() {
		s.SendFloatingNotice("信件不存在或已被删除")
		renderInboxListForm(s, st)
		return
	}
	if !m.IsRead {
		_ = store.MarkMailRead(m.MailID, s.CharID())
		m.IsRead = true
		SyncBadge(s)
	}

	st.PageOpen = true
	st.subView = inboxSubViewDetail
	st.selectedMailID = m.MailID

	hasItem := m.AttachmentType != AttachNone && len(m.AttachmentData) > 0
	hasAttach := hasItem || m.SilverCoins > 0
	canReply := m.SenderCharID > 0

	s.SendUIFormOpen(ui.MailInboxFormID, "237.ui", ui.BuildMailDetailUI(hasAttach, canReply))
	_ = s.SendPacket(ui.MailDetailStyleFlagsPacket(hasAttach, canReply))
	refreshDetailInPlace(s, m)
}

func refreshDetailInPlace(s SessionBridge, m *storage.MailRecord) {
	if m == nil {
		return
	}
	hasItem := m.AttachmentType != AttachNone && len(m.AttachmentData) > 0
	hasAttach := hasItem || m.SilverCoins > 0
	canReply := m.SenderCharID > 0

	bodyText := sanitizeRichText(m.Content)
	if bodyText == "" {
		bodyText = "无"
	}

	title := sanitizeLabelText(m.Title)
	if title == "" {
		title = "无主题"
	}

	batch := ui.NewTextBatch().
		Add(ui.MailInboxFormBase, "邮件详情_@操作_@返回").
		Add(ui.MailDetailSenderKey, "3发件人").
		Add(ui.MailDetailSenderVal, "9"+sanitizeLabelText(m.SenderName)).
		Add(ui.MailDetailTitleKey, "3主  题").
		Add(ui.MailDetailTitleVal, "9"+title).
		Add(ui.MailDetailContentRich, "*9内容:"+bodyText)

	if hasAttach {
		iconCell := "&"
		if cProto, ok := ResolveAttachmentClientProto(m); ok {
			iconCell = fmt.Sprintf("#%d@0@21@1", uint32(cProto))
		}
		attachLabel := sanitizeLabelText(formatAttachmentSummary(m))
		if m.IsClaimed {
			attachLabel += "(已领)"
		}
		batch.Add(ui.MailDetailAttachTable, fmt.Sprintf("%s_@9%s@21@1", iconCell, attachLabel))
	}

	if m.IsClaimed {
		batch.Add(ui.MailDetailBtnClaim, "0已提取")
	} else {
		batch.Add(ui.MailDetailBtnClaim, "9提取附件")
	}
	batch.Add(ui.MailDetailBtnDelete, "9删除邮件")
	if canReply {
		batch.Add(ui.MailDetailBtnReply, "9回复邮件")
	}
	_ = s.SendPacket(batch.Packet())
}

func extractInboxRow(pkt *protocol.Packet, extra int32) (int, bool) {
	if extra >= ui.MailInboxRowClickBase && extra < ui.MailInboxRowClickBase+ui.MailInboxPageSize {
		return int(extra - ui.MailInboxRowClickBase), true
	}
	if pkt != nil && len(pkt.Elements) >= 4 {
		if eVal, ok := pkt.GetInteger(3); ok && eVal >= 0 && eVal < ui.MailInboxPageSize {
			return int(eVal), true
		}
	}
	if pkt != nil && len(pkt.Elements) >= 9 {
		if cellIdx, ok := pkt.GetInteger(8); ok {
			row := int(cellIdx) / 5
			if row >= 0 && row < ui.MailInboxPageSize {
				return row, true
			}
		}
	}
	return -1, false
}

// HandleInboxUIForm 处理收信箱窗体（Form 237）交互事件
func HandleInboxUIForm(s SessionBridge, inbox *InboxPanelState, sendSt *SendPanelState, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || inbox == nil || subCmd != 2 || !inbox.PageOpen {
		return
	}

	if inbox.subView == inboxSubViewDetail {
		switch resourceID {
		case ui.MailInboxSoftRight, ui.SkillSoftRight:
			renderInboxListForm(s, inbox)
		case ui.MailDetailAttachTable:
			inspectAttachment(s, inbox.selectedMailID)
		case ui.MailDetailBtnClaim:
			claimSingleFromDetail(s, inbox, inbox.selectedMailID)
		case ui.MailDetailBtnReply:
			replyToMail(s, inbox, sendSt, inbox.selectedMailID)
		case ui.MailDetailBtnDelete:
			deleteSingleMail(s, inbox, inbox.selectedMailID)
		}
		return
	}

	switch resourceID {
	case ui.MailInboxSoftRight, ui.SkillSoftRight:
		closeInboxPanel(s, inbox)
	case ui.MailInboxPagePrev:
		if extra > 0 && int(extra) != inbox.page+1 {
			return
		}
		if inbox.page > 0 {
			inbox.page--
		}
		renderInboxListForm(s, inbox)
	case ui.MailInboxPageNext:
		if extra > 0 && int(extra) != inbox.page+1 {
			return
		}
		inbox.page++
		renderInboxListForm(s, inbox)
	case ui.MailInboxListTable:
		row, ok := extractInboxRow(pkt, extra)
		if !ok || row < 0 || row >= len(inbox.pageMailIDs) {
			return
		}
		openDetailView(s, inbox, inbox.pageMailIDs[row])
	}
}

// OpenClaimAllPanel 打开全部提取确认窗体（Form 301）
func OpenClaimAllPanel(s SessionBridge, st *ClaimAllPanelState) {
	if s == nil || st == nil {
		return
	}
	if s.InBattleBlocked() {
		s.SendFloatingNotice("战斗中无法提取附件")
		return
	}
	store := s.Store()
	if store == nil {
		s.SendFloatingNotice("邮件服务暂不可用")
		return
	}

	mails, err := store.ListMailsByReceiver(s.CharID(), MaxInboxCount+10)
	if err != nil {
		s.SendFloatingNotice("读取信箱失败，请稍后重试")
		return
	}
	unclaimed := make([]*storage.MailRecord, 0)
	for _, m := range mails {
		if m != nil && !m.IsClaimed {
			unclaimed = append(unclaimed, m)
		}
	}
	if len(unclaimed) == 0 {
		s.SendFloatingNotice("没有可提取的物品")
		return
	}

	s.CloseMutuallyExclusivePanels()
	st.Reset()
	st.PageOpen = true
	renderClaimAllForm(s, st, unclaimed)
}

func closeClaimAllPanel(s SessionBridge, st *ClaimAllPanelState) {
	st.Close()
	s.SendUIFormClose(ui.MailClaimAllFormID)
}

func renderClaimAllForm(s SessionBridge, st *ClaimAllPanelState, unclaimed []*storage.MailRecord) {
	if unclaimed == nil {
		store := s.Store()
		if store != nil {
			if list, err := store.ListMailsByReceiver(s.CharID(), MaxInboxCount+10); err == nil {
				for _, m := range list {
					if m != nil && !m.IsClaimed {
						unclaimed = append(unclaimed, m)
					}
				}
			}
		}
	}
	total := len(unclaimed)
	if total == 0 {
		closeClaimAllPanel(s, st)
		s.SendFloatingNotice("没有可提取的物品")
		return
	}

	totalPages := (total + ui.MailClaimAllPageSize - 1) / ui.MailClaimAllPageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if st.page < 0 {
		st.page = 0
	}
	if st.page >= totalPages {
		st.page = totalPages - 1
	}

	start := st.page * ui.MailClaimAllPageSize
	end := start + ui.MailClaimAllPageSize
	if end > total {
		end = total
	}
	pageMails := unclaimed[start:end]
	rowCount := len(pageMails)
	st.pageMailIDs = make([]int64, 0, rowCount)

	s.SendUIFormOpen(ui.MailClaimAllFormID, "301.ui", ui.BuildMailClaimAllUI(rowCount))
	_ = s.SendPacket(ui.MailClaimAllStyleFlagsPacket(rowCount > 0))

	batch := ui.NewTextBatch().
		Add(ui.MailClaimAllFormBase, fmt.Sprintf("邮件列表_@提取_@返回_@%d/%d", st.page+1, totalPages)).
		Add(ui.MailClaimAllPromptLabel, "9您确定要提取以下物品吗？").
		Add(ui.MailClaimAllColItem, "9物品").
		Add(ui.MailClaimAllColSender, "9发件人")

	cells := make([]string, 0, rowCount*3)
	for row, m := range pageMails {
		st.pageMailIDs = append(st.pageMailIDs, m.MailID)
		action := ui.MailInboxRowClickBase + row
		iconCell := "&"
		if cProto, ok := ResolveAttachmentClientProto(m); ok {
			iconCell = fmt.Sprintf("#%d@0@%d@%d", uint32(cProto), action, row)
		}
		itemLabel := formatClaimAllItemLabel(m)
		sender := truncateRunes(sanitizeLabelText(m.SenderName), 5)
		cells = append(
			cells,
			iconCell,
			fmt.Sprintf("9%s@%d@%d", itemLabel, action, row),
			fmt.Sprintf("9%s@%d@%d", sender, action, row),
		)
	}
	batch.Add(ui.MailClaimAllListTable, strings.Join(cells, "_@"))
	_ = s.SendPacket(batch.Packet())
}

func extractClaimAllRow(pkt *protocol.Packet, extra int32) (int, bool) {
	if extra >= ui.MailInboxRowClickBase && extra < ui.MailInboxRowClickBase+ui.MailClaimAllPageSize {
		return int(extra - ui.MailInboxRowClickBase), true
	}
	if pkt != nil && len(pkt.Elements) >= 4 {
		if eVal, ok := pkt.GetInteger(3); ok && eVal >= 0 && eVal < ui.MailClaimAllPageSize {
			return int(eVal), true
		}
	}
	if pkt != nil && len(pkt.Elements) >= 9 {
		if cellIdx, ok := pkt.GetInteger(8); ok {
			row := int(cellIdx) / 3
			if row >= 0 && row < ui.MailClaimAllPageSize {
				return row, true
			}
		}
	}
	return -1, false
}

// HandleClaimAllUIForm 处理全部提取确认窗体（Form 301）交互事件
func HandleClaimAllUIForm(s SessionBridge, claimSt *ClaimAllPanelState, inboxSt *InboxPanelState, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || claimSt == nil || subCmd != 2 || !claimSt.PageOpen {
		return
	}
	switch resourceID {
	case ui.MailClaimAllSoftRight, ui.SkillSoftRight:
		closeClaimAllPanel(s, claimSt)
	case ui.MailClaimAllSoftLeft:
		ConfirmClaimAll(s, claimSt, inboxSt)
	case ui.MailClaimAllPagePrev:
		if extra > 0 && int(extra) != claimSt.page+1 {
			return
		}
		if claimSt.page > 0 {
			claimSt.page--
		}
		renderClaimAllForm(s, claimSt, nil)
	case ui.MailClaimAllPageNext:
		if extra > 0 && int(extra) != claimSt.page+1 {
			return
		}
		claimSt.page++
		renderClaimAllForm(s, claimSt, nil)
	case ui.MailClaimAllListTable:
		row, ok := extractClaimAllRow(pkt, extra)
		if !ok || row < 0 || row >= len(claimSt.pageMailIDs) {
			return
		}
		inspectAttachment(s, claimSt.pageMailIDs[row])
	}
}

// ConfirmClaimAll 确认执行全部提取并关闭 Form 301
func ConfirmClaimAll(s SessionBridge, claimSt *ClaimAllPanelState, inboxSt *InboxPanelState) {
	if s == nil {
		return
	}
	if claimSt != nil && claimSt.PageOpen {
		closeClaimAllPanel(s, claimSt)
	}
	ClaimAll(s, inboxSt, true)
}

func claimSingleFromDetail(s SessionBridge, inboxSt *InboxPanelState, mailID int64) {
	if s.InBattleBlocked() {
		s.SendFloatingNotice("战斗中无法提取附件")
		return
	}
	store := s.Store()
	if store == nil {
		s.SendFloatingNotice("邮件服务暂不可用")
		return
	}
	m, err := store.GetMail(mailID)
	if err != nil || m == nil || m.ReceiverCharID != s.CharID() {
		s.SendFloatingNotice("信件不存在或已被删除")
		renderInboxListForm(s, inboxSt)
		return
	}

	res, err := s.ClaimSingleMailAttachment(store, m)
	if err != nil {
		if errors.Is(err, storage.ErrMailAlreadyClaimed) {
			s.SendFloatingNotice("该邮件附件已领取")
			m.IsClaimed = true
			refreshDetailInPlace(s, m)
			return
		}
		s.SendFloatingNotice(err.Error())
		return
	}

	_ = s.SavePlayer()
	if res.SilverAdded > 0 {
		s.SyncWealth()
	}
	for _, p := range res.ItemSyncPkts {
		_ = s.SendPacket(p)
	}

	parts := make([]string, 0, 2)
	if res.SilverAdded > 0 {
		parts = append(parts, fmt.Sprintf("银两 %d", res.SilverAdded))
	}
	if res.ItemLabel != "" {
		parts = append(parts, res.ItemLabel)
	}
	msg := "附件提取成功"
	if len(parts) > 0 {
		msg = "已提取：" + strings.Join(parts, "、")
	}
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)

	m.IsRead = true
	m.IsClaimed = true
	SyncBadge(s)
	refreshDetailInPlace(s, m)
}

// ClaimAll 批量提取收件箱内所有未领取的附件
func ClaimAll(s SessionBridge, inboxSt *InboxPanelState, confirmStyle bool) {
	if s == nil {
		return
	}
	if s.InBattleBlocked() {
		s.SendFloatingNotice("战斗中无法提取附件")
		return
	}
	store := s.Store()
	if store == nil {
		s.SendFloatingNotice("邮件服务暂不可用")
		return
	}

	mails, err := store.ListMailsByReceiver(s.CharID(), MaxInboxCount+10)
	if err != nil {
		s.SendFloatingNotice("读取信箱失败，请稍后重试")
		return
	}

	var (
		claimedCount int
		skippedCount int
		totalSilver  int64
		itemCount    int
		syncPkts     []*protocol.Packet
	)
	for _, m := range mails {
		if m == nil || m.IsClaimed {
			continue
		}
		res, claimErr := s.ClaimSingleMailAttachment(store, m)
		if claimErr != nil {
			skippedCount++
			continue
		}
		claimedCount++
		totalSilver += res.SilverAdded
		if res.ItemLabel != "" {
			itemCount++
		}
		syncPkts = append(syncPkts, res.ItemSyncPkts...)
	}

	if claimedCount > 0 {
		_ = s.SavePlayer()
		if totalSilver > 0 {
			s.SyncWealth()
		}
		for _, p := range syncPkts {
			_ = s.SendPacket(p)
		}
		SyncBadge(s)
	}

	var msg string
	switch {
	case claimedCount == 0 && skippedCount == 0:
		if confirmStyle {
			msg = "没有可提取的物品"
		} else {
			msg = "没有可提取的邮件附件"
		}
	case claimedCount == 0 && skippedCount > 0:
		msg = fmt.Sprintf("背包空间不足，%d 封邮件暂未提取", skippedCount)
	case skippedCount > 0:
		msg = fmt.Sprintf("已提取 %d 封邮件（银两 %d，物品 %d 件），%d 封因背包已满跳过", claimedCount, totalSilver, itemCount, skippedCount)
	case confirmStyle:
		msg = "提取完成！"
	default:
		msg = fmt.Sprintf("已提取 %d 封邮件（银两 %d，物品 %d 件）", claimedCount, totalSilver, itemCount)
	}
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)

	if inboxSt != nil && inboxSt.PageOpen {
		if inboxSt.subView == inboxSubViewDetail {
			if m, gErr := store.GetMail(inboxSt.selectedMailID); gErr == nil && m != nil {
				refreshDetailInPlace(s, m)
				return
			}
		}
		renderInboxListForm(s, inboxSt)
	}
}

// DeleteAllClaimed 删除收件箱内所有无未领附件的信件
func DeleteAllClaimed(s SessionBridge, inboxSt *InboxPanelState) {
	if s == nil {
		return
	}
	store := s.Store()
	if store == nil {
		s.SendFloatingNotice("邮件服务暂不可用")
		return
	}

	deleted, err := store.DeleteClaimedMails(s.CharID())
	if err != nil {
		s.SendFloatingNotice("删除邮件失败，请稍后重试")
		return
	}

	remainMails, _ := store.ListMailsByReceiver(s.CharID(), MaxInboxCount+10)
	remainUnclaimed := 0
	for _, m := range remainMails {
		if m != nil && !m.IsClaimed {
			remainUnclaimed++
		}
	}

	if deleted > 0 {
		SyncBadge(s)
	}
	var msg string
	switch {
	case deleted == 0 && remainUnclaimed > 0:
		msg = fmt.Sprintf("没有可删除的已领信件，已保留 %d 封含未领附件的信件", remainUnclaimed)
	case deleted == 0:
		msg = "没有可删除的信件"
	case remainUnclaimed > 0:
		msg = fmt.Sprintf("已删除 %d 封已领信件，保留 %d 封含未领附件的信件", deleted, remainUnclaimed)
	default:
		msg = fmt.Sprintf("已删除 %d 封已领信件", deleted)
	}
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)

	if inboxSt != nil && inboxSt.PageOpen {
		inboxSt.page = 0
		if inboxSt.subView == inboxSubViewDetail {
			if _, gErr := store.GetMail(inboxSt.selectedMailID); gErr != nil {
				renderInboxListForm(s, inboxSt)
				return
			}
		}
		renderInboxListForm(s, inboxSt)
	}
}

func deleteSingleMail(s SessionBridge, inboxSt *InboxPanelState, mailID int64) {
	store := s.Store()
	if store == nil || mailID <= 0 {
		return
	}
	err := store.DeleteMail(mailID, s.CharID())
	if err != nil {
		if errors.Is(err, storage.ErrMailHasAttachment) {
			s.SendFloatingNotice("请先提取附件后再删除信件")
			return
		}
		s.SendFloatingNotice("信件不存在或已被删除")
		renderInboxListForm(s, inboxSt)
		return
	}

	SyncBadge(s)
	s.SendFloatingNotice("信件已删除")
	renderInboxListForm(s, inboxSt)
}

func replyToMail(s SessionBridge, inboxSt *InboxPanelState, sendSt *SendPanelState, mailID int64) {
	store := s.Store()
	if store == nil || mailID <= 0 {
		return
	}
	m, err := store.GetMail(mailID)
	if err != nil || m == nil || m.ReceiverCharID != s.CharID() {
		s.SendFloatingNotice("信件不存在或已被删除")
		return
	}
	closeInboxPanel(s, inboxSt)
	OpenSendPanel(s, sendSt, m.SenderName, formatReplyTitle(m.Title))
}

func inspectAttachment(s SessionBridge, mailID int64) {
	store := s.Store()
	if store == nil || mailID <= 0 {
		return
	}
	m, err := store.GetMail(mailID)
	if err != nil || m == nil || m.ReceiverCharID != s.CharID() {
		s.SendFloatingNotice("信件不存在或已被删除")
		return
	}
	if m.AttachmentType == AttachNone || len(m.AttachmentData) == 0 {
		s.SendFloatingNotice("该信件没有物品附件")
		return
	}
	s.InspectAttachmentJSON(m.AttachmentData)
}
