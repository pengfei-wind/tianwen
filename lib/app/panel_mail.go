package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"tw_wind/config"
	"tw_wind/lib/protocol"
	"tw_wind/lib/storage"
	"tw_wind/lib/ui"
)

const (
	// MailMaxInboxCount 单个角色信箱最大容纳信件数量
	MailMaxInboxCount   = 50
	MailMaxTitleRunes   = 24
	MailMaxContentRunes = 80
	MailExpireDays      = 30

	mailSendSubViewCompose    int8 = 0
	mailSendSubViewRecipients int8 = 1

	mailInboxSubViewList   int8 = 0
	mailInboxSubViewDetail int8 = 1

	mailAttachNone     = storage.MailAttachNone
	mailAttachBag      = storage.MailAttachBag
	mailAttachMaterial = storage.MailAttachMaterial
)

type mailSendRequest struct {
	toName        string
	title         string
	content       string
	silverRaw     string
	attachBagKind int8
	attachItemID  int64
	attachCount   int32
}

type mailSendConfirmState struct {
	active bool
	req    mailSendRequest
}

// mailSendPanelState 发信窗体（Form 235）草稿、附件、好友收件人列表与数量弹窗状态
type mailSendPanelState struct {
	pageOpen       bool
	subView        int8
	draftInputs    [4]string // 收件人、主题、正文、银两
	attachBagKind  int8
	attachItemID   int64
	attachName     string
	attachCount    int32
	recipPage      int
	recipPageNames []string
	qtyOpen        bool
	qtyBagKind     int8
	qtyItemID      int64
	qtyItemName    string
	qtyMaxCount    int32
	qtyInputText   string
	pendingConfirm mailSendConfirmState
}

func (st *mailSendPanelState) clearAttachment() {
	st.attachBagKind = mailAttachNone
	st.attachItemID = 0
	st.attachName = ""
	st.attachCount = 0
}

func (st *mailSendPanelState) clearQtyState() {
	st.qtyOpen = false
	st.qtyBagKind = mailAttachNone
	st.qtyItemID = 0
	st.qtyItemName = ""
	st.qtyMaxCount = 0
	st.qtyInputText = ""
}

func (st *mailSendPanelState) clearPendingConfirm() {
	st.pendingConfirm = mailSendConfirmState{}
}

func (st *mailSendPanelState) close() {
	st.pageOpen = false
	st.subView = mailSendSubViewCompose
	st.clearQtyState()
	st.clearPendingConfirm()
}

func (st *mailSendPanelState) reset() {
	*st = mailSendPanelState{}
}

// mailInboxPanelState 收信箱窗体（Form 237）翻页与详情状态
type mailInboxPanelState struct {
	pageOpen       bool
	subView        int8
	page           int
	pageMailIDs    []int64
	selectedMailID int64
}

func (st *mailInboxPanelState) close() {
	st.pageOpen = false
	st.subView = mailInboxSubViewList
}

func (st *mailInboxPanelState) reset() {
	*st = mailInboxPanelState{}
}

// mailClaimAllPanelState 全部提取确认窗体（Form 301）翻页状态
type mailClaimAllPanelState struct {
	pageOpen    bool
	page        int
	pageMailIDs []int64
}

func (st *mailClaimAllPanelState) close() {
	st.pageOpen = false
}

func (st *mailClaimAllPanelState) reset() {
	*st = mailClaimAllPanelState{}
}

func formatMailRemainDays(createdAt int64) string {
	if createdAt <= 0 {
		return fmt.Sprintf("%d天", MailExpireDays)
	}
	elapsed := int((time.Now().UnixMilli() - createdAt) / (24 * 60 * 60 * 1000))
	if elapsed < 0 {
		elapsed = 0
	}
	remain := MailExpireDays - elapsed
	if remain < 1 {
		remain = 1
	}
	return fmt.Sprintf("%d天", remain)
}

func resolveItemClientProto(item *Item, isMaterial bool) (int32, bool) {
	if item == nil {
		return 0, false
	}
	if isMaterial {
		return item.TemplateID, item.TemplateID != 0
	}
	cProto := item.TemplateID
	if item.Type == ItemTypeEquip || item.Slot != EquipSlotNone {
		item.SyncMetaFromTemplate()
		cProto = config.ClientPrototypeID(item.TemplateID, item.Quality)
	} else if !config.IsCraftedFeatherTemplateID(item.TemplateID) && !config.IsFeatherTemplateID(item.TemplateID) {
		cProto = config.NormalizeItemTemplateID(item.TemplateID)
	}
	return cProto, cProto != 0
}

func resolveMailAttachmentClientProto(m *storage.MailRecord) (int32, bool) {
	if m == nil || m.AttachmentType == mailAttachNone || len(m.AttachmentData) == 0 {
		return 0, false
	}
	var item Item
	if err := json.Unmarshal(m.AttachmentData, &item); err != nil {
		return 0, false
	}
	return resolveItemClientProto(&item, m.AttachmentType == mailAttachMaterial)
}

func formatMailClaimAllItemLabel(m *storage.MailRecord) string {
	if m == nil {
		return "无"
	}
	hasItem := m.AttachmentType != mailAttachNone && len(m.AttachmentData) > 0
	if hasItem {
		name := sanitizeMailLabelText(m.AttachmentName)
		if name == "" {
			name = "未知物品"
		}
		cnt := m.AttachmentCount
		if cnt <= 0 {
			cnt = 1
		}
		label := fmt.Sprintf("%sX%d", name, cnt)
		if m.SilverCoins > 0 {
			label += fmt.Sprintf("+银两%d", m.SilverCoins)
		}
		return label
	}
	if m.SilverCoins > 0 {
		return fmt.Sprintf("银两X%d", m.SilverCoins)
	}
	return "无"
}

func sanitizeMailLabelText(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.ReplaceAll(s, "@", "＠")
	return s
}

func sanitizeMailRichText(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "*", "＊")
	s = strings.ReplaceAll(s, "_", " ")
	s = strings.ReplaceAll(s, "@", "＠")
	return s
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}

func formatMailTimestamp(ms int64) string {
	if ms <= 0 {
		return "未知"
	}
	return time.UnixMilli(ms).Local().Format("2006-01-02 15:04")
}

func formatMailAttachmentSummary(m *storage.MailRecord) string {
	if m == nil {
		return "无"
	}
	parts := make([]string, 0, 2)
	if m.SilverCoins > 0 {
		parts = append(parts, fmt.Sprintf("银两 %d", m.SilverCoins))
	}
	if m.AttachmentType != mailAttachNone && len(m.AttachmentData) > 0 {
		name := m.AttachmentName
		if name == "" {
			name = "未知物品"
		}
		if m.AttachmentCount > 1 {
			parts = append(parts, fmt.Sprintf("【%s】x%d", name, m.AttachmentCount))
		} else {
			parts = append(parts, fmt.Sprintf("【%s】", name))
		}
	}
	if len(parts) == 0 {
		return "无"
	}
	return strings.Join(parts, " + ")
}

func formatMailSendConfirmSummary(attachName string, silver int64) string {
	name := sanitizeMailLabelText(attachName)
	if name != "" && silver > 0 {
		return fmt.Sprintf("%s、%d银两", name, silver)
	}
	if name != "" {
		return name
	}
	return fmt.Sprintf("%d银两", silver)
}

func formatMailReplyTitle(orig string) string {
	t := strings.TrimSpace(orig)
	if t == "" || t == "无主题" {
		return "回复:"
	}
	if !strings.HasPrefix(t, "回复:") && !strings.HasPrefix(t, "回复：") {
		t = "回复:" + t
	}
	return truncateRunes(t, MailMaxTitleRunes)
}

func parseMailSilverInput(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	val, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || val < 0 || val == math.MaxInt64 {
		return 0, fmt.Errorf("银两数额格式无效")
	}
	return val, nil
}

func resolveMailReceiver(store storage.Store, name string) (int32, string, *GameSession, bool) {
	targetName := strings.TrimSpace(name)
	if targetName == "" {
		return 0, "", nil, false
	}
	if online, ok := OnlinePlayers.FindPlayerByName(targetName); ok && online != nil {
		return online.CharID, online.Name, findOnlineSessionForPlayer(online), true
	}
	if store != nil {
		if rec, err := store.GetCharacterByName(targetName); err == nil && rec != nil {
			return rec.CharID, rec.Name, nil, true
		}
	}
	return 0, "", nil, false
}

func canFitMailRegularBagItem(p *Player, item *Item) bool {
	if p == nil || p.Bag == nil || item == nil {
		return false
	}
	p.Bag.mu.RLock()
	defer p.Bag.mu.RUnlock()

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}
	isStackable := item.Type != ItemTypeEquip && item.Slot == EquipSlotNone && !config.IsCraftedFeatherTemplateID(item.TemplateID) && item.MaxStack != 1
	addCount := item.Count
	if addCount <= 0 {
		addCount = 1
	}
	targetNorm := config.NormalizeItemTemplateID(item.TemplateID)

	for slot := int16(1); slot <= capacity; slot++ {
		existing := p.Bag.Slots[slot]
		if existing == nil {
			return true
		}
		if !isStackable {
			continue
		}
		if existing.Type != item.Type || existing.Slot != EquipSlotNone || existing.IsBind != item.IsBind {
			continue
		}
		if config.NormalizeItemTemplateID(existing.TemplateID) != targetNorm {
			continue
		}
		maxStack := existing.MaxStack
		if maxStack <= 0 {
			maxStack = 99
		}
		if existing.Count+addCount <= maxStack {
			return true
		}
	}
	return false
}

func canFitMailItem(p *Player, attachType int8, item *Item) bool {
	if p == nil || item == nil {
		return false
	}
	if attachType == mailAttachMaterial {
		cnt := item.Count
		if cnt <= 0 {
			cnt = 1
		}
		return p.CanFitSynthOutput(item.TemplateID, true, cnt, item.IsBind)
	}
	return canFitMailRegularBagItem(p, item)
}

func (s *GameSession) mailInBattleBlocked() bool {
	return s.battle != nil && s.battle.active
}

// newMailBadgePacket 构造客户端右侧未读信封闪烁状态包（OpCode 1500 SubCmd 9）
func newMailBadgePacket(unreadCount int) *protocol.Packet {
	badge := int8(0)
	if unreadCount > 0 {
		if unreadCount > 127 {
			badge = 127
		} else {
			badge = int8(unreadCount)
		}
	}
	return protocol.NewPacket(protocol.OpMailBadge).
		AddByte(9).
		AddByte(badge)
}

func (s *GameSession) syncMailBadge() {
	if s == nil || s.player == nil || GlobalStore == nil {
		return
	}
	unread, err := GlobalStore.CountUnreadMails(s.player.CharID)
	if err != nil {
		return
	}
	_ = s.SendPacket(newMailBadgePacket(unread))
}

// notifyUnreadMailsOnLogin 角色进入场景时同步右侧信封闪烁状态并提示未读或未领信件数量
func (s *GameSession) notifyUnreadMailsOnLogin() {
	if s == nil || s.player == nil || GlobalStore == nil {
		return
	}
	unread, err := GlobalStore.CountUnreadMails(s.player.CharID)
	if err != nil {
		return
	}
	_ = s.SendPacket(newMailBadgePacket(unread))
	if unread > 0 {
		s.SendSystemNotice(fmt.Sprintf("您有 %d 封未读或含未领附件的信件，请通过“聊天交流-收信”查看！", unread))
	}
}

// OpenMailSendPanel 打开写信窗体（Form 235），可选预填收件人与主题
func (s *GameSession) OpenMailSendPanel(prefillTo, prefillTitle string) {
	if s == nil || s.player == nil {
		return
	}
	if s.mailInBattleBlocked() {
		s.SendFloatingNotice("战斗中无法发送邮件")
		return
	}

	s.closeMutuallyExclusivePanels()
	s.mailSendUI.reset()
	s.mailSendUI.pageOpen = true
	s.mailSendUI.subView = mailSendSubViewCompose
	s.mailSendUI.draftInputs[0] = strings.TrimSpace(prefillTo)
	s.mailSendUI.draftInputs[1] = truncateRunes(strings.TrimSpace(prefillTitle), MailMaxTitleRunes)

	s.renderMailSendComposeForm()
}

func (s *GameSession) closeMailSendPanel() {
	if s.mailSendUI.qtyOpen {
		s.sendUIFormClose(ui.MailQtyFormID)
	}
	s.mailSendUI.close()
	s.sendUIFormClose(ui.MailSendFormID)
}

func (s *GameSession) renderMailSendComposeForm() {
	if s.player == nil {
		return
	}
	s.mailSendUI.subView = mailSendSubViewCompose
	s.sendUIFormOpen(ui.MailSendFormID, "235.ui", ui.BuildMailSendUI(), ui.MailSendBagPopupMenuSpec)
	_ = s.SendPacket(ui.MailSendStyleFlagsPacket())
	s.refreshMailSendComposeInPlace()
}

func (s *GameSession) formatMailSendAttachSlotCells() (string, string) {
	trigger := ui.MailSendAttachPickTrigger
	emptyIcon := fmt.Sprintf("$%d@%d@0", ui.MailAttachEmptyIconID, trigger)
	emptyName := fmt.Sprintf("9点击放入道具@%d@0", trigger)
	if s.player == nil || s.mailSendUI.attachBagKind == mailAttachNone || s.mailSendUI.attachItemID <= 0 {
		return emptyIcon, emptyName
	}

	isMat := s.mailSendUI.attachBagKind == mailAttachMaterial
	var item *Item
	var ok bool
	if isMat {
		item, _, ok = s.player.FindMaterialBagItem(s.mailSendUI.attachItemID)
	} else {
		item, _, ok = s.player.FindBagItem(s.mailSendUI.attachItemID)
	}
	if !ok || item == nil || item.IsBind {
		s.mailSendUI.clearAttachment()
		return emptyIcon, emptyName
	}

	avail := item.Count
	if avail <= 0 {
		avail = 1
	}
	cnt := s.mailSendUI.attachCount
	if cnt <= 0 {
		cnt = 1
	}
	if cnt > avail {
		cnt = avail
	}
	s.mailSendUI.attachName = item.Name
	s.mailSendUI.attachCount = cnt

	cProto, hasProto := resolveItemClientProto(item, isMat)
	var iconCell string
	if !hasProto {
		iconCell = emptyIcon
	} else if cnt > 1 {
		iconCell = fmt.Sprintf("#%d@%d@%d@0", uint32(cProto), cnt, trigger)
	} else {
		iconCell = fmt.Sprintf("#%d@0@%d@0", uint32(cProto), trigger)
	}
	nameCell := fmt.Sprintf("9%s@%d@0", sanitizeMailLabelText(item.Name), trigger)
	return iconCell, nameCell
}

func (s *GameSession) refreshMailSendAttachSlotInPlace() {
	if s.player == nil {
		return
	}
	iconCell, nameCell := s.formatMailSendAttachSlotCells()
	s.sendUIText(ui.MailSendAttachSlotTable, iconCell+"_@"+nameCell)
}

func (s *GameSession) refreshMailSendComposeInPlace() {
	if s.player == nil {
		return
	}
	iconCell, nameCell := s.formatMailSendAttachSlotCells()
	pkt := ui.NewTextBatch().
		Add(ui.MailSendFormBase, "发送邮件_@操作_@返回").
		Add(ui.MailSendToLabel, "9收件人").
		Add(ui.MailSendToInput, s.mailSendUI.draftInputs[0]).
		Add(ui.MailSendRecipTable, "9收件人列表@21@5").
		Add(ui.MailSendTitleLabel, "9主  题").
		Add(ui.MailSendTitleInput, s.mailSendUI.draftInputs[1]).
		Add(ui.MailSendContentInput, s.mailSendUI.draftInputs[2]).
		Add(ui.MailSendAttachPromptLabel, "9请选择需要邮寄的物品").
		Add(ui.MailSendAttachSlotTable, iconCell+"_@"+nameCell).
		Add(ui.MailSendClearTable, "9清除@21@3").
		Add(ui.MailSendSilverIcon, fmt.Sprintf("$%d", ui.MailSilverIconID)).
		Add(ui.MailSendSilverInput, s.mailSendUI.draftInputs[3]).
		Add(ui.MailSendActionTable, "9发送@21@1").
		Packet()
	_ = s.SendPacket(pkt)
}

type mailFriendEntry struct {
	name     string
	level    int8
	intimacy int32
}

func (s *GameSession) collectMailFriendEntries() []mailFriendEntry {
	if s.player == nil {
		return nil
	}
	s.player.mu.RLock()
	friendIDs := make([]int32, len(s.player.Social.Friends))
	copy(friendIDs, s.player.Social.Friends)
	s.player.mu.RUnlock()

	entries := make([]mailFriendEntry, 0, len(friendIDs))
	seen := make(map[int32]bool, len(friendIDs))
	for _, cid := range friendIDs {
		if cid <= 0 || seen[cid] {
			continue
		}
		seen[cid] = true
		intimacy := s.player.GetFriendIntimacy(cid)
		if online, ok := OnlinePlayers.FindPlayerByCharID(cid); ok && online != nil {
			online.mu.RLock()
			name, lvl := online.Name, online.Level
			online.mu.RUnlock()
			if name != "" {
				entries = append(entries, mailFriendEntry{name: name, level: lvl, intimacy: intimacy})
			}
			continue
		}
		if GlobalStore != nil {
			if rec, err := GlobalStore.GetCharacter(cid); err == nil && rec != nil && rec.Name != "" {
				entries = append(entries, mailFriendEntry{name: rec.Name, level: rec.Level, intimacy: intimacy})
			}
		}
	}
	return entries
}

func (s *GameSession) renderMailRecipientListForm() {
	if s.player == nil {
		return
	}
	entries := s.collectMailFriendEntries()
	totalPages := 1
	if len(entries) > 0 {
		totalPages = (len(entries) + ui.MailRecipPageSize - 1) / ui.MailRecipPageSize
	}
	if s.mailSendUI.recipPage < 0 {
		s.mailSendUI.recipPage = 0
	}
	if s.mailSendUI.recipPage >= totalPages {
		s.mailSendUI.recipPage = totalPages - 1
	}

	start := s.mailSendUI.recipPage * ui.MailRecipPageSize
	end := start + ui.MailRecipPageSize
	if end > len(entries) {
		end = len(entries)
	}
	var pageEntries []mailFriendEntry
	if start < len(entries) {
		pageEntries = entries[start:end]
	}

	s.mailSendUI.subView = mailSendSubViewRecipients
	s.mailSendUI.recipPageNames = make([]string, len(pageEntries))
	for i, e := range pageEntries {
		s.mailSendUI.recipPageNames[i] = e.name
	}

	s.sendUIFormOpen(ui.MailSendFormID, "235.ui", ui.BuildMailRecipientListUI(len(pageEntries)))
	_ = s.SendPacket(ui.MailRecipientListStyleFlagsPacket(len(pageEntries) > 0))

	batch := ui.NewTextBatch().
		Add(ui.MailSendFormBase, fmt.Sprintf("收件人_@操作_@返回_@%d/%d", s.mailSendUI.recipPage+1, totalPages)).
		Add(ui.MailRecipColName, "9姓名").
		Add(ui.MailRecipColLevel, "9等级").
		Add(ui.MailRecipColFriend, "9好友度")

	if len(pageEntries) > 0 {
		cells := make([]string, 0, len(pageEntries)*3)
		for i, e := range pageEntries {
			tag := ui.MailRecipRowClickBase + i
			cells = append(cells,
				fmt.Sprintf("9%s@%d@0", sanitizeMailLabelText(e.name), tag),
				fmt.Sprintf("9%d@%d@0", e.level, tag),
				fmt.Sprintf("9%d@%d@0", e.intimacy, tag),
			)
		}
		batch.Add(ui.MailRecipListTable, strings.Join(cells, "_@"))
	} else {
		batch.Add(ui.MailRecipEmptyLabel, "0暂无好友")
	}
	_ = s.SendPacket(batch.Packet())
}

func (s *GameSession) openMailQtyModal(item *Item, bagKind int8, maxCount int32) {
	if s.player == nil || item == nil {
		return
	}
	s.mailSendUI.qtyOpen = true
	s.mailSendUI.qtyBagKind = bagKind
	s.mailSendUI.qtyItemID = item.InstanceID
	s.mailSendUI.qtyItemName = item.Name
	s.mailSendUI.qtyMaxCount = maxCount
	s.mailSendUI.qtyInputText = ""

	s.sendUIFormOpen(ui.MailQtyFormID, "238.ui", ui.BuildMailQtyUI())
	_ = s.SendPacket(ui.MailQtyStyleFlagsPacket())

	// 动作表格必须放在最后一项注入，客户端才会按它底部坐标计算悬浮弹窗高度
	pkt := ui.NewTextBatch().
		Add(ui.MailQtyTitleLabel, "9请输入数量").
		Add(ui.MailQtyInput, "").
		Add(ui.MailQtyActionTable, "9确认@21@1_@&_@9返回@21@2").
		Packet()
	_ = s.SendPacket(pkt)
}

func (s *GameSession) closeMailQtyModal() {
	s.mailSendUI.clearQtyState()
	s.sendUIFormClose(ui.MailQtyFormID)
}

func (s *GameSession) handleMailSendTextBatch(pkt *protocol.Packet) {
	if len(pkt.Elements) < 3 {
		return
	}
	batchIdx, okBatch := pkt.GetInteger(1)
	count, okCount := pkt.GetInteger(2)
	if !okBatch || !okCount || batchIdx < 0 || count < 0 {
		return
	}
	if s.mailSendUI.qtyOpen {
		if batchIdx == 0 && count >= 1 {
			if val, ok := pkt.GetString(3); ok {
				s.mailSendUI.qtyInputText = val
			}
		}
		return
	}
	if !s.mailSendUI.pageOpen || s.mailSendUI.subView != mailSendSubViewCompose {
		return
	}
	for i := int64(0); i < count; i++ {
		idx := int(batchIdx)*5 + int(i)
		if idx < 0 || idx >= len(s.mailSendUI.draftInputs) {
			continue
		}
		if val, ok := pkt.GetString(3 + int(i)); ok {
			s.mailSendUI.draftInputs[idx] = val
		}
	}
}

func extractMailSendAction(pkt *protocol.Packet, extra int32) int32 {
	valid := func(a int32) bool {
		return a == ui.MailSendActionSubmit || a == ui.MailSendActionClearAttach || a == ui.MailSendActionRecipList
	}
	if valid(extra) {
		return extra
	}
	if len(pkt.Elements) >= 4 {
		if eVal, ok := pkt.GetInteger(3); ok && valid(int32(eVal)) {
			return int32(eVal)
		}
	}
	return 0
}

func extractMailQtyAction(pkt *protocol.Packet, extra int32) int32 {
	if extra == ui.MailQtyActionConfirm || extra == ui.MailQtyActionCancel {
		return extra
	}
	if len(pkt.Elements) >= 4 {
		if eVal, ok := pkt.GetInteger(3); ok {
			a := int32(eVal)
			if a == ui.MailQtyActionConfirm || a == ui.MailQtyActionCancel {
				return a
			}
		}
	}
	if len(pkt.Elements) >= 9 {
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

func extractMailRecipRow(pkt *protocol.Packet, extra int32) (int, bool) {
	if extra >= ui.MailRecipRowClickBase && extra < ui.MailRecipRowClickBase+ui.MailRecipPageSize {
		return int(extra - ui.MailRecipRowClickBase), true
	}
	if len(pkt.Elements) >= 4 {
		if eVal, ok := pkt.GetInteger(3); ok && eVal >= 0 && eVal < ui.MailRecipPageSize {
			return int(eVal), true
		}
	}
	if len(pkt.Elements) >= 9 {
		if cellIdx, ok := pkt.GetInteger(8); ok {
			row := int(cellIdx) / 3
			if row >= 0 && row < ui.MailRecipPageSize {
				return row, true
			}
		}
	}
	return -1, false
}

func (s *GameSession) findMailAttachCandidate(instanceID int64, bagKind int8) (*Item, bool) {
	if s.player == nil || instanceID <= 0 {
		return nil, false
	}
	if bagKind == mailAttachMaterial {
		it, _, ok := s.player.FindMaterialBagItem(instanceID)
		return it, ok && it != nil
	}
	it, _, ok := s.player.FindBagItem(instanceID)
	return it, ok && it != nil
}

func (s *GameSession) handleMailQtyUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil || subCmd != 2 || !s.mailSendUI.qtyOpen {
		return
	}
	switch resourceID {
	case ui.MailQtySoftRight, ui.SkillSoftRight:
		s.closeMailQtyModal()
	case ui.MailQtyActionTable:
		switch extractMailQtyAction(pkt, extra) {
		case ui.MailQtyActionCancel:
			s.closeMailQtyModal()
		case ui.MailQtyActionConfirm:
			s.confirmMailQtySelection()
		}
	}
}

func (s *GameSession) confirmMailQtySelection() {
	candidate, ok := s.findMailAttachCandidate(s.mailSendUI.qtyItemID, s.mailSendUI.qtyBagKind)
	if !ok {
		s.closeMailQtyModal()
		s.SendFloatingNotice("所选物品已不在背包中")
		return
	}
	if candidate.IsBind {
		s.closeMailQtyModal()
		s.SendFloatingNotice("绑定物品不可作为附件寄送")
		return
	}
	maxCnt := candidate.Count
	if maxCnt <= 0 {
		maxCnt = 1
	}

	raw := strings.TrimSpace(s.mailSendUI.qtyInputText)
	qty, err := strconv.Atoi(raw)
	if err != nil || qty < 1 || int32(qty) > maxCnt {
		s.SendFloatingNotice(fmt.Sprintf("请输入 1~%d 之间的数量", maxCnt))
		return
	}

	s.mailSendUI.attachBagKind = s.mailSendUI.qtyBagKind
	s.mailSendUI.attachItemID = candidate.InstanceID
	s.mailSendUI.attachName = candidate.Name
	s.mailSendUI.attachCount = int32(qty)
	s.closeMailQtyModal()
	s.sendUIFormClose(93)
	s.refreshMailSendAttachSlotInPlace()
}

func (s *GameSession) handleMailSendUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil || subCmd != 2 || !s.mailSendUI.pageOpen {
		return
	}

	if s.mailSendUI.subView == mailSendSubViewRecipients {
		switch resourceID {
		case ui.MailSendSoftRight, ui.SkillSoftRight:
			s.renderMailSendComposeForm()
		case ui.MailSendPagePrev:
			if s.mailSendUI.recipPage > 0 {
				s.mailSendUI.recipPage--
			}
			s.renderMailRecipientListForm()
		case ui.MailSendPageNext:
			s.mailSendUI.recipPage++
			s.renderMailRecipientListForm()
		case ui.MailRecipListTable:
			row, ok := extractMailRecipRow(pkt, extra)
			if ok && row >= 0 && row < len(s.mailSendUI.recipPageNames) {
				s.mailSendUI.draftInputs[0] = s.mailSendUI.recipPageNames[row]
				s.renderMailSendComposeForm()
			}
		}
		return
	}

	switch resourceID {
	case ui.MailSendSoftRight, ui.SkillSoftRight:
		s.closeMailSendPanel()
	case ui.MailSendRecipTable:
		s.mailSendUI.recipPage = 0
		s.renderMailRecipientListForm()
	case ui.MailSendClearTable:
		s.mailSendUI.clearAttachment()
		s.refreshMailSendAttachSlotInPlace()
	case ui.MailSendAttachSlotTable:
		s.handleMailSendAttachSlotPick(pkt)
	case ui.MailSendActionTable:
		switch extractMailSendAction(pkt, extra) {
		case ui.MailSendActionSubmit:
			s.requestMailSend()
		case ui.MailSendActionClearAttach:
			s.mailSendUI.clearAttachment()
			s.refreshMailSendAttachSlotInPlace()
		case ui.MailSendActionRecipList:
			s.mailSendUI.recipPage = 0
			s.renderMailRecipientListForm()
		}
	}
}

func (s *GameSession) handleMailSendAttachSlotPick(pkt *protocol.Packet) {
	var itemID int64
	if len(pkt.Elements) >= 4 {
		if idVal, ok := pkt.GetInteger(3); ok && idVal > 0 {
			itemID = idVal
		}
	}
	if itemID <= 0 {
		return
	}

	var selected *Item
	var bagKind int8
	if it, _, found := s.player.FindBagItem(itemID); found && it != nil {
		selected = it
		bagKind = mailAttachBag
	} else if it, _, found := s.player.FindMaterialBagItem(itemID); found && it != nil {
		selected = it
		bagKind = mailAttachMaterial
	}
	if selected == nil {
		s.SendFloatingNotice("所选物品已不在背包中")
		return
	}

	actionCode := int64(1)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok && actVal > 0 {
			actionCode = actVal
		}
	}
	switch actionCode {
	case 2:
		s.sendForgeItemDetail(selected)
	case 1:
		if selected.IsBind {
			s.SendFloatingNotice("绑定物品不可作为附件寄送")
			return
		}
		maxCnt := selected.Count
		if maxCnt <= 0 {
			maxCnt = 1
		}
		if maxCnt <= 1 {
			s.mailSendUI.attachBagKind = bagKind
			s.mailSendUI.attachItemID = selected.InstanceID
			s.mailSendUI.attachName = selected.Name
			s.mailSendUI.attachCount = 1
			s.sendUIFormClose(93)
			s.refreshMailSendAttachSlotInPlace()
			return
		}
		s.openMailQtyModal(selected, bagKind, maxCnt)
	}
}

func (s *GameSession) clearRemovedMailAttachmentRef(removedID int64) {
	if s.mailSendUI.attachItemID == removedID || int32(s.mailSendUI.attachItemID) == int32(removedID) {
		s.mailSendUI.clearAttachment()
	}
	if s.mailSendUI.qtyItemID == removedID || int32(s.mailSendUI.qtyItemID) == int32(removedID) {
		s.mailSendUI.clearQtyState()
	}
}

type validatedMailSend struct {
	store        storage.Store
	toName       string
	title        string
	content      string
	silver       int64
	receiverID   int32
	receiverName string
	receiverSess *GameSession
	hasAttach    bool
	attachKind   int8
	attachItemID int64
	attachName   string
	attachCount  int32
}

func (s *GameSession) currentMailSendRequest() mailSendRequest {
	return mailSendRequest{
		toName:        s.mailSendUI.draftInputs[0],
		title:         s.mailSendUI.draftInputs[1],
		content:       s.mailSendUI.draftInputs[2],
		silverRaw:     s.mailSendUI.draftInputs[3],
		attachBagKind: s.mailSendUI.attachBagKind,
		attachItemID:  s.mailSendUI.attachItemID,
		attachCount:   s.mailSendUI.attachCount,
	}
}

func (s *GameSession) validateMailSendRequest(req mailSendRequest) (*validatedMailSend, string) {
	if s.player == nil {
		return nil, "角色状态异常"
	}
	if s.mailInBattleBlocked() {
		return nil, "战斗中无法发送邮件"
	}
	store := GlobalStore
	if store == nil {
		return nil, "邮件服务暂不可用"
	}

	toName := strings.TrimSpace(req.toName)
	title := strings.TrimSpace(req.title)
	content := strings.TrimSpace(req.content)
	if toName == "" {
		return nil, "请输入收件人角色名"
	}
	if len([]rune(title)) > MailMaxTitleRunes {
		return nil, fmt.Sprintf("主题不能超过 %d 个字", MailMaxTitleRunes)
	}
	if len([]rune(content)) > MailMaxContentRunes {
		return nil, fmt.Sprintf("正文不能超过 %d 个字", MailMaxContentRunes)
	}

	silver, err := parseMailSilverInput(req.silverRaw)
	if err != nil {
		return nil, err.Error()
	}

	receiverID, receiverName, receiverSess, found := resolveMailReceiver(store, toName)
	if !found || receiverID <= 0 {
		return nil, "未找到该收件人角色"
	}
	if receiverID == s.player.CharID {
		return nil, "不能给自己发送邮件"
	}

	hasAttach := req.attachBagKind != mailAttachNone && req.attachItemID > 0
	if title == "" && content == "" && silver <= 0 && !hasAttach {
		return nil, "请至少填写主题、正文或添加附件"
	}
	if title == "" {
		title = "无主题"
	}

	existingMails, err := store.ListMailsByReceiver(receiverID, MailMaxInboxCount+1)
	if err != nil {
		return nil, "查询对方信箱失败，请稍后重试"
	}
	if len(existingMails) >= MailMaxInboxCount {
		return nil, "对方信箱已满，无法发送"
	}

	s.player.mu.RLock()
	curSilver := s.player.Wealth.SilverCoins
	s.player.mu.RUnlock()
	if curSilver < silver {
		return nil, "随身银两不足"
	}

	out := &validatedMailSend{
		store:        store,
		toName:       toName,
		title:        title,
		content:      content,
		silver:       silver,
		receiverID:   receiverID,
		receiverName: receiverName,
		receiverSess: receiverSess,
		hasAttach:    hasAttach,
	}

	if hasAttach {
		candidate, ok := s.findMailAttachCandidate(req.attachItemID, req.attachBagKind)
		if !ok {
			s.mailSendUI.clearAttachment()
			s.refreshMailSendAttachSlotInPlace()
			return nil, "所选附件物品已不在背包中"
		}
		if candidate.IsBind {
			s.mailSendUI.clearAttachment()
			s.refreshMailSendAttachSlotInPlace()
			return nil, "绑定物品不可作为附件寄送"
		}
		avail := candidate.Count
		if avail <= 0 {
			avail = 1
		}
		sendCnt := req.attachCount
		if sendCnt <= 0 {
			sendCnt = avail
		}
		if sendCnt > avail {
			return nil, fmt.Sprintf("物品数量不足（当前 %d）", avail)
		}
		out.attachKind = req.attachBagKind
		out.attachItemID = candidate.InstanceID
		out.attachName = candidate.Name
		out.attachCount = sendCnt
	}

	return out, ""
}

func (s *GameSession) requestMailSend() {
	req := s.currentMailSendRequest()
	valid, errMsg := s.validateMailSendRequest(req)
	if errMsg != "" {
		s.SendFloatingNotice(errMsg)
		return
	}
	if valid.hasAttach || valid.silver > 0 {
		s.clearAllPendingNPCDialogs()
		s.mailSendUI.pendingConfirm = mailSendConfirmState{
			active: true,
			req:    req,
		}
		summary := formatMailSendConfirmSummary(valid.attachName, valid.silver)
		s.sendConfirmDialogPacket(ui.MailSendConfirmDialogID, fmt.Sprintf("该邮件含有附件%s，阁下确定要发送吗？", summary))
		return
	}
	s.executeMailSend(req)
}

func (s *GameSession) handleMailSendConfirmDialog() {
	pending := s.mailSendUI.pendingConfirm
	s.mailSendUI.clearPendingConfirm()
	if !pending.active || !s.mailSendUI.pageOpen {
		return
	}
	s.executeMailSend(pending.req)
}

func (s *GameSession) rollbackPartialMailAttachment(attachKind int8, detached, remaining *Item, origSlot int16, oldInstanceID int64) {
	if detached == nil {
		return
	}
	if remaining != nil {
		inv := s.player.Bag
		if attachKind == mailAttachMaterial {
			inv = s.player.MaterialBag
		}
		if inv != nil {
			inv.mu.Lock()
			remaining.Count += detached.Count
			inv.mu.Unlock()
		}
		return
	}
	if attachKind == mailAttachMaterial {
		s.rollbackGiftMaterialItem(detached, origSlot, oldInstanceID)
		return
	}
	s.rollbackGiftItem(detached, origSlot, oldInstanceID)
}

func (s *GameSession) executeMailSend(req mailSendRequest) {
	valid, errMsg := s.validateMailSendRequest(req)
	if errMsg != "" {
		s.SendFloatingNotice(errMsg)
		return
	}

	var (
		detached      *Item
		remaining     *Item
		origSlot      int16
		oldInstanceID int64
		attachType    int8
		attachData    []byte
		attachName    string
		attachCount   int32
		err           error
	)
	if valid.hasAttach {
		attachType = valid.attachKind
		oldInstanceID = valid.attachItemID
		if attachType == mailAttachMaterial {
			detached, remaining, origSlot, err = s.player.RemoveMaterialBagItemCount(valid.attachItemID, valid.attachCount)
		} else {
			detached, remaining, origSlot, err = s.player.RemoveBagItemCount(valid.attachItemID, valid.attachCount)
		}
		if err != nil {
			s.mailSendUI.clearAttachment()
			s.refreshMailSendAttachSlotInPlace()
			s.SendFloatingNotice(err.Error())
			return
		}
		attachName = detached.Name
		attachCount = detached.Count
		if attachCount <= 0 {
			attachCount = 1
		}
		attachData, err = json.Marshal(detached)
		if err != nil {
			s.rollbackPartialMailAttachment(attachType, detached, remaining, origSlot, oldInstanceID)
			s.SendFloatingNotice("附件序列化失败，发送已取消")
			return
		}
	}

	if valid.silver > 0 {
		s.player.mu.Lock()
		if s.player.Wealth.SilverCoins < valid.silver {
			s.player.mu.Unlock()
			s.rollbackPartialMailAttachment(attachType, detached, remaining, origSlot, oldInstanceID)
			s.SendFloatingNotice("随身银两不足")
			return
		}
		s.player.Wealth.SilverCoins -= valid.silver
		s.player.mu.Unlock()
	}

	record := &storage.MailRecord{
		SenderCharID:    s.player.CharID,
		SenderName:      s.player.Name,
		ReceiverCharID:  valid.receiverID,
		ReceiverName:    valid.receiverName,
		Title:           valid.title,
		Content:         valid.content,
		SilverCoins:     valid.silver,
		AttachmentType:  attachType,
		AttachmentData:  attachData,
		AttachmentName:  attachName,
		AttachmentCount: attachCount,
	}

	created, err := valid.store.CreateMail(record)
	if err != nil {
		if valid.silver > 0 {
			s.player.mu.Lock()
			s.player.Wealth.SilverCoins += valid.silver
			s.player.mu.Unlock()
		}
		s.rollbackPartialMailAttachment(attachType, detached, remaining, origSlot, oldInstanceID)
		s.SendFloatingNotice("邮件发送失败，请稍后重试")
		return
	}

	if detached != nil {
		if remaining != nil {
			gridSlot := origSlot - 1
			if attachType == mailAttachMaterial {
				gridSlot = MaterialBagGridSlotOffset + origSlot - 1
				if gridSlot < MaterialBagGridSlotOffset {
					gridSlot = MaterialBagGridSlotOffset
				}
			} else if gridSlot < 0 {
				gridSlot = 0
			}
			s.sendItemSyncPacket(remaining, 0, gridSlot)
		} else {
			s.clearRemovedBagSelectionRefs(oldInstanceID)
			s.sendInventoryRemovePacket(oldInstanceID)
		}
	}
	if valid.silver > 0 {
		s.SyncWealth()
	}
	_ = s.SavePlayer()

	s.closeMailSendPanel()
	s.SendFloatingNotice("发送成功！")
	s.SendSystemNotice(fmt.Sprintf("已向玩家 %s 发送信件《%s》。", valid.receiverName, created.Title))

	if valid.receiverSess != nil && valid.receiverSess != s {
		unread := 1
		if c, cErr := valid.store.CountUnreadMails(valid.receiverID); cErr == nil && c > 0 {
			unread = c
		}
		_ = valid.receiverSess.SendPacket(newMailBadgePacket(unread))
		notify := fmt.Sprintf("您收到来自 %s 的新信件《%s》", s.player.Name, created.Title)
		valid.receiverSess.SendFloatingNotice(notify)
		valid.receiverSess.SendSystemNotice(notify)
	}
}

// OpenMailInboxPanel 打开收信箱列表窗体（Form 237）
func (s *GameSession) OpenMailInboxPanel() {
	if s == nil || s.player == nil {
		return
	}
	if s.mailInBattleBlocked() {
		s.SendFloatingNotice("战斗中无法查收邮件")
		return
	}

	s.closeMutuallyExclusivePanels()
	s.mailInboxUI.reset()
	s.mailInboxUI.pageOpen = true
	s.mailInboxUI.subView = mailInboxSubViewList

	s.renderMailInboxListForm()
}

func (s *GameSession) closeMailInboxPanel() {
	s.mailInboxUI.close()
	s.sendUIFormClose(ui.MailInboxFormID)
}

func (s *GameSession) renderMailInboxListForm() {
	if s.player == nil {
		return
	}
	store := GlobalStore
	var mails []*storage.MailRecord
	if store != nil {
		if list, err := store.ListMailsByReceiver(s.player.CharID, MailMaxInboxCount); err == nil {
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
	_ = s.SendPacket(newMailBadgePacket(unread))

	totalPages := (total + ui.MailInboxPageSize - 1) / ui.MailInboxPageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if s.mailInboxUI.page < 0 {
		s.mailInboxUI.page = 0
	}
	if s.mailInboxUI.page >= totalPages {
		s.mailInboxUI.page = totalPages - 1
	}

	start := s.mailInboxUI.page * ui.MailInboxPageSize
	end := start + ui.MailInboxPageSize
	if end > total {
		end = total
	}
	pageMails := mails[start:end]
	rowCount := len(pageMails)

	s.mailInboxUI.subView = mailInboxSubViewList
	s.mailInboxUI.pageMailIDs = make([]int64, 0, rowCount)

	s.sendUIFormOpen(ui.MailInboxFormID, "237.ui", ui.BuildMailInboxListUI(rowCount))
	_ = s.SendPacket(ui.MailInboxListStyleFlagsPacket(rowCount > 0))

	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(ui.MailInboxFormBase)
	pkt.AddShort(1)
	pkt.AddString(fmt.Sprintf("邮件列表_@操作_@返回_@%d/%d", s.mailInboxUI.page+1, totalPages))

	pkt.AddInt(ui.MailInboxColSender)
	pkt.AddShort(1)
	pkt.AddString("9发件人")

	pkt.AddInt(ui.MailInboxColTitle)
	pkt.AddShort(1)
	pkt.AddString("9主题")

	pkt.AddInt(ui.MailInboxColRemain)
	pkt.AddShort(1)
	pkt.AddString("9剩余时间")

	if rowCount > 0 {
		cells := make([]string, 0, rowCount*5)
		for row, m := range pageMails {
			s.mailInboxUI.pageMailIDs = append(s.mailInboxUI.pageMailIDs, m.MailID)
			sender := truncateRunes(sanitizeMailLabelText(m.SenderName), 4)
			title := truncateRunes(sanitizeMailLabelText(m.Title), 6)
			if title == "" {
				title = "无主题"
			}
			remain := formatMailRemainDays(m.CreatedAt)
			action := ui.MailInboxRowClickBase + row

			itemCell := "&"
			if cProto, ok := resolveMailAttachmentClientProto(m); ok {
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
		pkt.AddInt(ui.MailInboxListTable)
		pkt.AddShort(1)
		pkt.AddString(strings.Join(cells, "_@"))
	} else {
		pkt.AddInt(ui.MailInboxEmptyLabel)
		pkt.AddShort(1)
		pkt.AddString("9暂无邮件")
	}

	_ = s.SendPacket(pkt)
}

func (s *GameSession) openMailDetailView(mailID int64) {
	if s.player == nil || GlobalStore == nil || mailID <= 0 {
		return
	}
	mail, err := GlobalStore.GetMail(mailID)
	if err != nil || mail == nil || mail.ReceiverCharID != s.player.CharID {
		s.SendFloatingNotice("信件不存在或已被删除")
		s.renderMailInboxListForm()
		return
	}
	if !mail.IsRead {
		_ = GlobalStore.MarkMailRead(mail.MailID, s.player.CharID)
		mail.IsRead = true
		s.syncMailBadge()
	}

	s.mailInboxUI.pageOpen = true
	s.mailInboxUI.subView = mailInboxSubViewDetail
	s.mailInboxUI.selectedMailID = mail.MailID

	hasItem := mail.AttachmentType != mailAttachNone && len(mail.AttachmentData) > 0
	hasAttach := hasItem || mail.SilverCoins > 0
	canReply := mail.SenderCharID > 0

	s.sendUIFormOpen(ui.MailInboxFormID, "237.ui", ui.BuildMailDetailUI(hasAttach, canReply))
	_ = s.SendPacket(ui.MailDetailStyleFlagsPacket(hasAttach, canReply))
	s.refreshMailDetailInPlace(mail)
}

func (s *GameSession) refreshMailDetailInPlace(mail *storage.MailRecord) {
	if mail == nil {
		return
	}
	hasItem := mail.AttachmentType != mailAttachNone && len(mail.AttachmentData) > 0
	hasAttach := hasItem || mail.SilverCoins > 0
	canReply := mail.SenderCharID > 0

	bodyText := sanitizeMailRichText(mail.Content)
	if bodyText == "" {
		bodyText = "无"
	}

	title := sanitizeMailLabelText(mail.Title)
	if title == "" {
		title = "无主题"
	}

	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(ui.MailInboxFormBase)
	pkt.AddShort(1)
	pkt.AddString("邮件详情_@操作_@返回")

	pkt.AddInt(ui.MailDetailSenderKey)
	pkt.AddShort(1)
	pkt.AddString("3发件人")

	pkt.AddInt(ui.MailDetailSenderVal)
	pkt.AddShort(1)
	pkt.AddString("9" + sanitizeMailLabelText(mail.SenderName))

	pkt.AddInt(ui.MailDetailTitleKey)
	pkt.AddShort(1)
	pkt.AddString("3主  题")

	pkt.AddInt(ui.MailDetailTitleVal)
	pkt.AddShort(1)
	pkt.AddString("9" + title)

	pkt.AddInt(ui.MailDetailContentRich)
	pkt.AddShort(1)
	pkt.AddString("*9内容:" + bodyText)

	if hasAttach {
		iconCell := "&"
		if cProto, ok := resolveMailAttachmentClientProto(mail); ok {
			iconCell = fmt.Sprintf("#%d@0@21@1", uint32(cProto))
		}
		attachLabel := sanitizeMailLabelText(formatMailAttachmentSummary(mail))
		if mail.IsClaimed {
			attachLabel += "(已领)"
		}
		pkt.AddInt(ui.MailDetailAttachTable)
		pkt.AddShort(1)
		pkt.AddString(fmt.Sprintf("%s_@9%s@21@1", iconCell, attachLabel))
	}

	pkt.AddInt(ui.MailDetailBtnClaim)
	pkt.AddShort(1)
	if mail.IsClaimed {
		pkt.AddString("0已提取")
	} else {
		pkt.AddString("9提取附件")
	}

	pkt.AddInt(ui.MailDetailBtnDelete)
	pkt.AddShort(1)
	pkt.AddString("9删除邮件")

	if canReply {
		pkt.AddInt(ui.MailDetailBtnReply)
		pkt.AddShort(1)
		pkt.AddString("9回复邮件")
	}

	_ = s.SendPacket(pkt)
}

func extractMailInboxRow(pkt *protocol.Packet, extra int32) (int, bool) {
	if extra >= ui.MailInboxRowClickBase && extra < ui.MailInboxRowClickBase+ui.MailInboxPageSize {
		return int(extra - ui.MailInboxRowClickBase), true
	}
	if len(pkt.Elements) >= 4 {
		if eVal, ok := pkt.GetInteger(3); ok && eVal >= 0 && eVal < ui.MailInboxPageSize {
			return int(eVal), true
		}
	}
	if len(pkt.Elements) >= 9 {
		if cellIdx, ok := pkt.GetInteger(8); ok {
			row := int(cellIdx) / 5
			if row >= 0 && row < ui.MailInboxPageSize {
				return row, true
			}
		}
	}
	return -1, false
}

func (s *GameSession) handleMailInboxUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil || subCmd != 2 {
		return
	}
	if !s.mailInboxUI.pageOpen {
		return
	}

	if s.mailInboxUI.subView == mailInboxSubViewDetail {
		switch resourceID {
		case ui.MailInboxSoftRight, ui.SkillSoftRight:
			s.renderMailInboxListForm()
		case ui.MailDetailAttachTable:
			s.inspectMailAttachment(s.mailInboxUI.selectedMailID)
		case ui.MailDetailBtnClaim:
			s.claimSingleMailFromDetail(s.mailInboxUI.selectedMailID)
		case ui.MailDetailBtnReply:
			s.replyToMail(s.mailInboxUI.selectedMailID)
		case ui.MailDetailBtnDelete:
			s.deleteSingleMail(s.mailInboxUI.selectedMailID)
		}
		return
	}

	switch resourceID {
	case ui.MailInboxSoftRight, ui.SkillSoftRight:
		s.closeMailInboxPanel()
	case ui.MailInboxPagePrev:
		if s.mailInboxUI.page > 0 {
			s.mailInboxUI.page--
		}
		s.renderMailInboxListForm()
	case ui.MailInboxPageNext:
		s.mailInboxUI.page++
		s.renderMailInboxListForm()
	case ui.MailInboxListTable:
		row, ok := extractMailInboxRow(pkt, extra)
		if !ok || row < 0 || row >= len(s.mailInboxUI.pageMailIDs) {
			return
		}
		s.openMailDetailView(s.mailInboxUI.pageMailIDs[row])
	}
}

// OpenMailClaimAllPanel 打开全部提取确认窗体（Form 301，响应 301097）
func (s *GameSession) OpenMailClaimAllPanel() {
	if s == nil || s.player == nil {
		return
	}
	if s.mailInBattleBlocked() {
		s.SendFloatingNotice("战斗中无法提取附件")
		return
	}
	store := GlobalStore
	if store == nil {
		s.SendFloatingNotice("邮件服务暂不可用")
		return
	}

	mails, err := store.ListMailsByReceiver(s.player.CharID, MailMaxInboxCount+10)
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

	s.closeMutuallyExclusivePanels()
	s.mailClaimAllUI.reset()
	s.mailClaimAllUI.pageOpen = true
	s.renderMailClaimAllForm(unclaimed)
}

func (s *GameSession) closeMailClaimAllPanel() {
	s.mailClaimAllUI.close()
	s.sendUIFormClose(ui.MailClaimAllFormID)
}

func (s *GameSession) renderMailClaimAllForm(unclaimed []*storage.MailRecord) {
	if s.player == nil {
		return
	}
	if unclaimed == nil {
		store := GlobalStore
		if store != nil {
			if list, err := store.ListMailsByReceiver(s.player.CharID, MailMaxInboxCount+10); err == nil {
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
		s.closeMailClaimAllPanel()
		s.SendFloatingNotice("没有可提取的物品")
		return
	}

	totalPages := (total + ui.MailClaimAllPageSize - 1) / ui.MailClaimAllPageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if s.mailClaimAllUI.page < 0 {
		s.mailClaimAllUI.page = 0
	}
	if s.mailClaimAllUI.page >= totalPages {
		s.mailClaimAllUI.page = totalPages - 1
	}

	start := s.mailClaimAllUI.page * ui.MailClaimAllPageSize
	end := start + ui.MailClaimAllPageSize
	if end > total {
		end = total
	}
	pageMails := unclaimed[start:end]
	rowCount := len(pageMails)
	s.mailClaimAllUI.pageMailIDs = make([]int64, 0, rowCount)

	s.sendUIFormOpen(ui.MailClaimAllFormID, "301.ui", ui.BuildMailClaimAllUI(rowCount))
	_ = s.SendPacket(ui.MailClaimAllStyleFlagsPacket(rowCount > 0))

	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(ui.MailClaimAllFormBase)
	pkt.AddShort(1)
	pkt.AddString(fmt.Sprintf("邮件列表_@提取_@返回_@%d/%d", s.mailClaimAllUI.page+1, totalPages))

	pkt.AddInt(ui.MailClaimAllPromptLabel)
	pkt.AddShort(1)
	pkt.AddString("9您确定要提取以下物品吗？")

	pkt.AddInt(ui.MailClaimAllColItem)
	pkt.AddShort(1)
	pkt.AddString("9物品")

	pkt.AddInt(ui.MailClaimAllColSender)
	pkt.AddShort(1)
	pkt.AddString("9发件人")

	cells := make([]string, 0, rowCount*3)
	for row, m := range pageMails {
		s.mailClaimAllUI.pageMailIDs = append(s.mailClaimAllUI.pageMailIDs, m.MailID)
		action := ui.MailInboxRowClickBase + row
		iconCell := "&"
		if cProto, ok := resolveMailAttachmentClientProto(m); ok {
			iconCell = fmt.Sprintf("#%d@0@%d@%d", uint32(cProto), action, row)
		}
		itemLabel := formatMailClaimAllItemLabel(m)
		sender := truncateRunes(sanitizeMailLabelText(m.SenderName), 5)
		cells = append(
			cells,
			iconCell,
			fmt.Sprintf("9%s@%d@%d", itemLabel, action, row),
			fmt.Sprintf("9%s@%d@%d", sender, action, row),
		)
	}
	pkt.AddInt(ui.MailClaimAllListTable)
	pkt.AddShort(1)
	pkt.AddString(strings.Join(cells, "_@"))
	_ = s.SendPacket(pkt)
}

func extractMailClaimAllRow(pkt *protocol.Packet, extra int32) (int, bool) {
	if extra >= ui.MailInboxRowClickBase && extra < ui.MailInboxRowClickBase+ui.MailClaimAllPageSize {
		return int(extra - ui.MailInboxRowClickBase), true
	}
	if len(pkt.Elements) >= 4 {
		if eVal, ok := pkt.GetInteger(3); ok && eVal >= 0 && eVal < ui.MailClaimAllPageSize {
			return int(eVal), true
		}
	}
	if len(pkt.Elements) >= 9 {
		if cellIdx, ok := pkt.GetInteger(8); ok {
			row := int(cellIdx) / 3
			if row >= 0 && row < ui.MailClaimAllPageSize {
				return row, true
			}
		}
	}
	return -1, false
}

func (s *GameSession) handleMailClaimAllUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil || subCmd != 2 || !s.mailClaimAllUI.pageOpen {
		return
	}
	switch resourceID {
	case ui.MailClaimAllSoftRight, ui.SkillSoftRight:
		s.closeMailClaimAllPanel()
	case ui.MailClaimAllSoftLeft:
		s.ConfirmClaimAllMails()
	case ui.MailClaimAllPagePrev:
		if s.mailClaimAllUI.page > 0 {
			s.mailClaimAllUI.page--
		}
		s.renderMailClaimAllForm(nil)
	case ui.MailClaimAllPageNext:
		s.mailClaimAllUI.page++
		s.renderMailClaimAllForm(nil)
	case ui.MailClaimAllListTable:
		row, ok := extractMailClaimAllRow(pkt, extra)
		if !ok || row < 0 || row >= len(s.mailClaimAllUI.pageMailIDs) {
			return
		}
		s.inspectMailAttachment(s.mailClaimAllUI.pageMailIDs[row])
	}
}

// ConfirmClaimAllMails 确认执行全部提取并关闭 Form 301（响应 301096）
func (s *GameSession) ConfirmClaimAllMails() {
	if s == nil || s.player == nil {
		return
	}
	if s.mailClaimAllUI.pageOpen {
		s.closeMailClaimAllPanel()
	}
	s.claimAllMailsInternal(true)
}

type mailClaimResult struct {
	silverAdded  int64
	itemLabel    string
	itemSyncPkts []*protocol.Packet
}

func (s *GameSession) claimSingleMailLocked(store storage.Store, mail *storage.MailRecord) (mailClaimResult, error) {
	var res mailClaimResult
	if s.player == nil || store == nil || mail == nil {
		return res, fmt.Errorf("邮件服务暂不可用")
	}
	if mail.IsClaimed {
		return res, storage.ErrMailAlreadyClaimed
	}

	hasItem := mail.AttachmentType != mailAttachNone && len(mail.AttachmentData) > 0
	var attachItem Item
	if hasItem {
		if err := json.Unmarshal(mail.AttachmentData, &attachItem); err != nil {
			return res, fmt.Errorf("附件数据损坏，无法领取")
		}
		if !canFitMailItem(s.player, mail.AttachmentType, &attachItem) {
			if mail.AttachmentType == mailAttachMaterial {
				return res, fmt.Errorf("材料背包已满，请先清理空位")
			}
			return res, fmt.Errorf("随身背包已满，请先清理空位")
		}
	}

	claimed, err := store.ClaimMailAttachment(mail.MailID, s.player.CharID)
	if err != nil {
		return res, err
	}

	if claimed.SilverCoins > 0 {
		s.player.mu.Lock()
		s.player.Wealth.SilverCoins += claimed.SilverCoins
		s.player.mu.Unlock()
		res.silverAdded = claimed.SilverCoins
	}

	if hasItem {
		if claimed.AttachmentType == mailAttachMaterial {
			cnt := attachItem.Count
			if cnt <= 0 {
				cnt = 1
			}
			synced, addErr := s.player.AddMaterialStack(attachItem.TemplateID, attachItem.Name, cnt, attachItem.IsBind)
			if addErr != nil {
				if claimed.SilverCoins > 0 {
					s.player.mu.Lock()
					s.player.Wealth.SilverCoins -= claimed.SilverCoins
					s.player.mu.Unlock()
				}
				_ = store.UnclaimMailAttachment(claimed.MailID, s.player.CharID)
				return mailClaimResult{}, fmt.Errorf("材料背包已满，请先清理空位")
			}
			for _, entry := range synced {
				if entry.Item != nil {
					if p := s.buildItemSyncPacket(1, entry.Item, 0, entry.GridSlot, -1, nil); p != nil {
						res.itemSyncPkts = append(res.itemSyncPkts, p)
					}
				}
			}
			res.itemLabel = formatGiftItemLabel(&attachItem)
		} else {
			attachItem.InstanceID = NextItemInstanceID()
			var syncedItem *Item
			dstSlot, addErr := s.player.AddBagItem(&attachItem)
			if addErr == nil {
				syncedItem = &attachItem
			} else {
				mergedSlot, mergedItem, mergedOK := s.player.tryMergeStackToExistingBagSlot(&attachItem)
				if !mergedOK {
					if claimed.SilverCoins > 0 {
						s.player.mu.Lock()
						s.player.Wealth.SilverCoins -= claimed.SilverCoins
						s.player.mu.Unlock()
					}
					_ = store.UnclaimMailAttachment(claimed.MailID, s.player.CharID)
					return mailClaimResult{}, fmt.Errorf("随身背包已满，请先清理空位")
				}
				dstSlot = mergedSlot
				syncedItem = mergedItem
			}
			if p := s.buildItemSyncPacket(1, syncedItem, 0, dstSlot-1, -1, nil); p != nil {
				res.itemSyncPkts = append(res.itemSyncPkts, p)
			}
			res.itemLabel = formatGiftItemLabel(&attachItem)
		}
	}

	return res, nil
}

func (s *GameSession) claimSingleMailFromDetail(mailID int64) {
	if s.player == nil {
		return
	}
	if s.mailInBattleBlocked() {
		s.SendFloatingNotice("战斗中无法提取附件")
		return
	}
	store := GlobalStore
	if store == nil {
		s.SendFloatingNotice("邮件服务暂不可用")
		return
	}
	mail, err := store.GetMail(mailID)
	if err != nil || mail == nil || mail.ReceiverCharID != s.player.CharID {
		s.SendFloatingNotice("信件不存在或已被删除")
		s.renderMailInboxListForm()
		return
	}

	res, err := s.claimSingleMailLocked(store, mail)
	if err != nil {
		if errors.Is(err, storage.ErrMailAlreadyClaimed) {
			s.SendFloatingNotice("该邮件附件已领取")
			mail.IsClaimed = true
			s.refreshMailDetailInPlace(mail)
			return
		}
		s.SendFloatingNotice(err.Error())
		return
	}

	_ = s.SavePlayer()
	if res.silverAdded > 0 {
		s.SyncWealth()
	}
	for _, p := range res.itemSyncPkts {
		_ = s.SendPacket(p)
	}

	parts := make([]string, 0, 2)
	if res.silverAdded > 0 {
		parts = append(parts, fmt.Sprintf("银两 %d", res.silverAdded))
	}
	if res.itemLabel != "" {
		parts = append(parts, res.itemLabel)
	}
	msg := "附件提取成功"
	if len(parts) > 0 {
		msg = "已提取：" + strings.Join(parts, "、")
	}
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)

	mail.IsRead = true
	mail.IsClaimed = true
	s.syncMailBadge()
	s.refreshMailDetailInPlace(mail)
}

// ClaimAllMails 批量提取收件箱内所有未领取的附件
func (s *GameSession) ClaimAllMails() {
	s.claimAllMailsInternal(false)
}

func (s *GameSession) claimAllMailsInternal(confirmStyle bool) {
	if s == nil || s.player == nil {
		return
	}
	if s.mailInBattleBlocked() {
		s.SendFloatingNotice("战斗中无法提取附件")
		return
	}
	store := GlobalStore
	if store == nil {
		s.SendFloatingNotice("邮件服务暂不可用")
		return
	}

	mails, err := store.ListMailsByReceiver(s.player.CharID, MailMaxInboxCount+10)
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
		res, claimErr := s.claimSingleMailLocked(store, m)
		if claimErr != nil {
			skippedCount++
			continue
		}
		claimedCount++
		totalSilver += res.silverAdded
		if res.itemLabel != "" {
			itemCount++
		}
		syncPkts = append(syncPkts, res.itemSyncPkts...)
	}

	if claimedCount > 0 {
		_ = s.SavePlayer()
		if totalSilver > 0 {
			s.SyncWealth()
		}
		for _, p := range syncPkts {
			_ = s.SendPacket(p)
		}
		s.syncMailBadge()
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

	if s.mailInboxUI.pageOpen {
		if s.mailInboxUI.subView == mailInboxSubViewDetail {
			if m, gErr := store.GetMail(s.mailInboxUI.selectedMailID); gErr == nil && m != nil {
				s.refreshMailDetailInPlace(m)
				return
			}
		}
		s.renderMailInboxListForm()
	}
}

// DeleteAllClaimedMails 删除收件箱内所有无未领附件的信件（响应 301098 与删除已领按钮）
func (s *GameSession) DeleteAllClaimedMails() {
	if s == nil || s.player == nil {
		return
	}
	store := GlobalStore
	if store == nil {
		s.SendFloatingNotice("邮件服务暂不可用")
		return
	}

	deleted, err := store.DeleteClaimedMails(s.player.CharID)
	if err != nil {
		s.SendFloatingNotice("删除邮件失败，请稍后重试")
		return
	}

	remainMails, _ := store.ListMailsByReceiver(s.player.CharID, MailMaxInboxCount+10)
	remainUnclaimed := 0
	for _, m := range remainMails {
		if m != nil && !m.IsClaimed {
			remainUnclaimed++
		}
	}

	if deleted > 0 {
		s.syncMailBadge()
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

	if s.mailInboxUI.pageOpen {
		s.mailInboxUI.page = 0
		if s.mailInboxUI.subView == mailInboxSubViewDetail {
			if _, gErr := store.GetMail(s.mailInboxUI.selectedMailID); gErr != nil {
				s.renderMailInboxListForm()
				return
			}
		}
		s.renderMailInboxListForm()
	}
}

func (s *GameSession) deleteSingleMail(mailID int64) {
	if s.player == nil || GlobalStore == nil || mailID <= 0 {
		return
	}
	err := GlobalStore.DeleteMail(mailID, s.player.CharID)
	if err != nil {
		if errors.Is(err, storage.ErrMailHasAttachment) {
			s.SendFloatingNotice("请先提取附件后再删除信件")
			return
		}
		s.SendFloatingNotice("信件不存在或已被删除")
		s.renderMailInboxListForm()
		return
	}

	s.syncMailBadge()
	s.SendFloatingNotice("信件已删除")
	s.renderMailInboxListForm()
}

func (s *GameSession) replyToMail(mailID int64) {
	if s.player == nil || GlobalStore == nil || mailID <= 0 {
		return
	}
	mail, err := GlobalStore.GetMail(mailID)
	if err != nil || mail == nil || mail.ReceiverCharID != s.player.CharID {
		s.SendFloatingNotice("信件不存在或已被删除")
		return
	}
	s.closeMailInboxPanel()
	s.OpenMailSendPanel(mail.SenderName, formatMailReplyTitle(mail.Title))
}

func (s *GameSession) inspectMailAttachment(mailID int64) {
	if s.player == nil || GlobalStore == nil || mailID <= 0 {
		return
	}
	mail, err := GlobalStore.GetMail(mailID)
	if err != nil || mail == nil || mail.ReceiverCharID != s.player.CharID {
		s.SendFloatingNotice("信件不存在或已被删除")
		return
	}
	if mail.AttachmentType == mailAttachNone || len(mail.AttachmentData) == 0 {
		s.SendFloatingNotice("该信件没有物品附件")
		return
	}
	var item Item
	if err := json.Unmarshal(mail.AttachmentData, &item); err != nil {
		s.SendFloatingNotice("附件数据解析失败")
		return
	}
	// 附件尚在邮件中而非玩家背包内，置零实例编号以走快照详情格式化
	item.InstanceID = 0
	s.sendForgeItemDetail(&item)
}
