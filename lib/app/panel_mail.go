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
	MailMaxContentRunes = 100
	MailExpireDays      = 30

	mailSendSubViewCompose int8 = 0
	mailSendSubViewAttach  int8 = 1

	mailInboxSubViewList   int8 = 0
	mailInboxSubViewDetail int8 = 1

	mailAttachNone     int8 = 0
	mailAttachBag      int8 = 1
	mailAttachMaterial int8 = 2

	mailAttachTabBag      int8 = 0
	mailAttachTabMaterial int8 = 1
)

// mailSendPanelState 发信窗体（Form 235）草稿与附件选中状态
type mailSendPanelState struct {
	pageOpen      bool
	subView       int8
	bagTab        int8
	draftInputs   [4]string // 收件人、主题、正文、银两
	attachBagKind int8
	attachItemID  int64
	attachName    string
	attachCount   int32
}

func (st *mailSendPanelState) clearAttachment() {
	st.attachBagKind = mailAttachNone
	st.attachItemID = 0
	st.attachName = ""
	st.attachCount = 0
}

func (st *mailSendPanelState) close() {
	st.pageOpen = false
	st.subView = mailSendSubViewCompose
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

func resolveMailAttachmentClientProto(m *storage.MailRecord) (int32, bool) {
	if m == nil || m.AttachmentType == mailAttachNone || len(m.AttachmentData) == 0 {
		return 0, false
	}
	var item Item
	if err := json.Unmarshal(m.AttachmentData, &item); err != nil {
		return 0, false
	}
	if m.AttachmentType == mailAttachMaterial {
		return item.TemplateID, item.TemplateID != 0
	}
	cProto := item.TemplateID
	if item.Type == ItemTypeEquip || item.Slot != EquipSlotNone {
		item.SyncMetaFromTemplate()
		cProto = config.ClientPrototypeID(item.TemplateID, item.Quality)
	} else if !config.IsCraftedFeatherTemplateID(item.TemplateID) && !config.IsFeatherTemplateID(item.TemplateID) {
		cProto = config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(item.TemplateID))
	}
	return cProto, cProto != 0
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

func formatMailDraftAttachLabel(st *mailSendPanelState) string {
	if st == nil || st.attachBagKind == mailAttachNone || st.attachItemID == 0 {
		return "附件：无"
	}
	name := sanitizeMailLabelText(st.attachName)
	if name == "" {
		name = "物品"
	}
	if st.attachCount > 1 {
		return fmt.Sprintf("附件：【%s】x%d", name, st.attachCount)
	}
	return fmt.Sprintf("附件：【%s】", name)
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
	targetNorm := config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(item.TemplateID))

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
		if config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(existing.TemplateID)) != targetNorm {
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
	s.mailSendUI.close()
	s.sendUIFormClose(ui.MailSendFormID)
}

func (s *GameSession) renderMailSendComposeForm() {
	if s.player == nil {
		return
	}
	s.mailSendUI.subView = mailSendSubViewCompose
	s.sendUIFormOpen(ui.MailSendFormID, "235.ui", ui.BuildMailSendUI())
	_ = s.SendPacket(ui.MailSendStyleFlagsPacket())
	s.refreshMailSendComposeInPlace()
}

func (s *GameSession) refreshMailSendComposeInPlace() {
	if s.player == nil {
		return
	}
	s.player.mu.RLock()
	silver := s.player.Wealth.SilverCoins
	s.player.mu.RUnlock()

	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(ui.MailSendFormBase)
	pkt.AddShort(1)
	pkt.AddString("飞鸽传书_@确定_@返回")

	pkt.AddInt(ui.MailSendToLabel)
	pkt.AddShort(1)
	pkt.AddString("9收件人")

	pkt.AddInt(ui.MailSendToInput)
	pkt.AddShort(1)
	pkt.AddString(s.mailSendUI.draftInputs[0])

	pkt.AddInt(ui.MailSendTitleLabel)
	pkt.AddShort(1)
	pkt.AddString("9主题")

	pkt.AddInt(ui.MailSendTitleInput)
	pkt.AddShort(1)
	pkt.AddString(s.mailSendUI.draftInputs[1])

	pkt.AddInt(ui.MailSendContentLabel)
	pkt.AddShort(1)
	pkt.AddString("9正文")

	pkt.AddInt(ui.MailSendContentInput)
	pkt.AddShort(1)
	pkt.AddString(s.mailSendUI.draftInputs[2])

	pkt.AddInt(ui.MailSendSilverLabel)
	pkt.AddShort(1)
	pkt.AddString("9银两")

	pkt.AddInt(ui.MailSendSilverInput)
	pkt.AddShort(1)
	pkt.AddString(s.mailSendUI.draftInputs[3])

	pkt.AddInt(ui.MailSendWealthLabel)
	pkt.AddShort(1)
	pkt.AddString(fmt.Sprintf("9随身银两：%d", silver))

	pkt.AddInt(ui.MailSendAttachLabel)
	pkt.AddShort(1)
	pkt.AddString("3" + formatMailDraftAttachLabel(&s.mailSendUI))

	pkt.AddInt(ui.MailSendHintLabel)
	pkt.AddShort(1)
	pkt.AddString("0绑定物品不可作为附件寄送")

	pkt.AddInt(ui.MailSendActionTable)
	pkt.AddShort(1)
	pkt.AddString("9发送邮件@21@1_@9添加附件@21@2_@9清除附件@21@3_@9清空重填@21@4")

	_ = s.SendPacket(pkt)
}

func (s *GameSession) currentMailAttachBagRows() int {
	if s.mailSendUI.bagTab == mailAttachTabMaterial {
		return equipCraftMaterialBagRowCount(s.player)
	}
	return forgeBagRowCount(s.player)
}

func (s *GameSession) renderMailAttachBagForm() {
	if s.player == nil {
		return
	}
	s.mailSendUI.subView = mailSendSubViewAttach
	uiBytes := ui.BuildMailAttachBagUI(s.currentMailAttachBagRows())
	s.sendUIFormOpen(ui.MailSendFormID, "235.ui", uiBytes, ui.MailAttachPopupMenuSpec)
	_ = s.SendPacket(ui.MailAttachStyleFlagsPacket())
	s.refreshMailAttachBagInPlace()
}

func (s *GameSession) refreshMailAttachBagInPlace() {
	if s.player == nil {
		return
	}
	s.sendUIText(ui.MailSendFormBase, "选择附件_@_@返回")
	s.sendUIText(ui.MailAttachHintLabel, "9选择非绑定物品作为附件")
	s.sendUIText(ui.MailAttachBtnBack, "9返回写信")

	if s.mailSendUI.bagTab == mailAttachTabMaterial {
		s.sendUIText(ui.MailAttachTabBag, "0背包")
		s.sendUIText(ui.MailAttachTabMat, "3材料")
		grid := s.buildEquipCraftMaterialBagCells()
		cells := make([]string, len(grid))
		for i, it := range grid {
			if it == nil {
				cells[i] = "&"
				continue
			}
			badge := int32(0)
			if it.Count > 1 {
				badge = it.Count
			}
			cells[i] = fmt.Sprintf("#%d@%d@0@%d", uint32(it.TemplateID), badge, it.InstanceID)
		}
		s.sendUIText(ui.MailAttachBagTable, strings.Join(cells, "_@"))
		return
	}

	s.sendUIText(ui.MailAttachTabBag, "3背包")
	s.sendUIText(ui.MailAttachTabMat, "0材料")
	grid := s.buildForgeBagGridCells()
	cells := make([]string, len(grid))
	for i, it := range grid {
		if it == nil {
			cells[i] = "&"
			continue
		}
		cProto := it.TemplateID
		if it.Type == ItemTypeEquip || it.Slot != EquipSlotNone {
			it.SyncMetaFromTemplate()
			cProto = config.ClientPrototypeID(it.TemplateID, it.Quality)
		} else if !config.IsCraftedFeatherTemplateID(it.TemplateID) && !config.IsFeatherTemplateID(it.TemplateID) {
			cProto = config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(it.TemplateID))
		}
		badge := int32(0)
		if it.Count > 1 {
			badge = it.Count
		}
		cells[i] = fmt.Sprintf("#%d@%d@0@%d", uint32(cProto), badge, it.InstanceID)
	}
	s.sendUIText(ui.MailAttachBagTable, strings.Join(cells, "_@"))
}

func (s *GameSession) handleMailSendTextBatch(pkt *protocol.Packet) {
	if !s.mailSendUI.pageOpen || s.mailSendUI.subView != mailSendSubViewCompose || len(pkt.Elements) < 3 {
		return
	}
	batchIdx, okBatch := pkt.GetInteger(1)
	count, okCount := pkt.GetInteger(2)
	if !okBatch || !okCount || batchIdx < 0 || count < 0 {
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
	if extra >= ui.MailSendActionSubmit && extra <= ui.MailSendActionReset {
		return extra
	}
	if len(pkt.Elements) >= 4 {
		if eVal, ok := pkt.GetInteger(3); ok {
			a := int32(eVal)
			if a >= ui.MailSendActionSubmit && a <= ui.MailSendActionReset {
				return a
			}
		}
	}
	if len(pkt.Elements) >= 9 {
		if cellIdx, ok := pkt.GetInteger(8); ok {
			if cellIdx >= 0 && cellIdx <= 3 {
				return int32(cellIdx) + 1
			}
		}
	}
	return 0
}

func (s *GameSession) handleMailSendUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil || subCmd != 2 {
		return
	}
	if !s.mailSendUI.pageOpen {
		return
	}

	if s.mailSendUI.subView == mailSendSubViewAttach {
		switch resourceID {
		case ui.MailSendSoftRight, ui.MailAttachBtnBack, ui.SkillSoftRight:
			s.renderMailSendComposeForm()
		case ui.MailAttachTabBag:
			if s.mailSendUI.bagTab != mailAttachTabBag {
				s.mailSendUI.bagTab = mailAttachTabBag
				s.renderMailAttachBagForm()
			} else {
				s.refreshMailAttachBagInPlace()
			}
		case ui.MailAttachTabMat:
			if s.mailSendUI.bagTab != mailAttachTabMaterial {
				s.mailSendUI.bagTab = mailAttachTabMaterial
				s.renderMailAttachBagForm()
			} else {
				s.refreshMailAttachBagInPlace()
			}
		case ui.MailAttachBagTable:
			s.handleMailAttachBagCellClick(pkt, extra)
		}
		return
	}

	switch resourceID {
	case ui.MailSendSoftRight, ui.SkillSoftRight:
		s.closeMailSendPanel()
	case ui.MailSendActionTable:
		switch extractMailSendAction(pkt, extra) {
		case ui.MailSendActionSubmit:
			s.submitMailSend()
		case ui.MailSendActionPickAttach:
			s.renderMailAttachBagForm()
		case ui.MailSendActionClearAttach:
			s.mailSendUI.clearAttachment()
			s.refreshMailSendComposeInPlace()
		case ui.MailSendActionReset:
			s.mailSendUI.draftInputs = [4]string{}
			s.mailSendUI.clearAttachment()
			s.refreshMailSendComposeInPlace()
		}
	}
}

func (s *GameSession) handleMailAttachBagCellClick(pkt *protocol.Packet, extra int32) {
	isMatTab := s.mailSendUI.bagTab == mailAttachTabMaterial
	var grid []*Item
	if isMatTab {
		grid = s.buildEquipCraftMaterialBagCells()
	} else {
		grid = s.buildForgeBagGridCells()
	}

	var selected *Item
	if len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok {
			idx := int(cellVal)
			if idx >= 0 && idx < len(grid) {
				selected = grid[idx]
			}
		}
	}
	if selected == nil && len(pkt.Elements) >= 4 {
		if idVal, ok := pkt.GetInteger(3); ok && idVal > 0 {
			if isMatTab {
				if it, _, found := s.player.FindMaterialBagItem(idVal); found {
					selected = it
				}
			} else {
				if it, _, found := s.player.FindBagItem(idVal); found {
					selected = it
				}
			}
		}
	}
	if selected == nil && len(pkt.Elements) < 9 && extra >= 0 && int(extra) < len(grid) {
		selected = grid[int(extra)]
	}
	if selected == nil {
		s.SendFloatingNotice("该格子为空")
		s.refreshMailAttachBagInPlace()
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
			s.refreshMailAttachBagInPlace()
			return
		}
		cnt := selected.Count
		if cnt <= 0 {
			cnt = 1
		}
		if isMatTab {
			s.mailSendUI.attachBagKind = mailAttachMaterial
		} else {
			s.mailSendUI.attachBagKind = mailAttachBag
		}
		s.mailSendUI.attachItemID = selected.InstanceID
		s.mailSendUI.attachName = selected.Name
		s.mailSendUI.attachCount = cnt
		s.renderMailSendComposeForm()
	default:
		s.refreshMailAttachBagInPlace()
	}
}

func (s *GameSession) clearRemovedMailAttachmentRef(removedID int64) {
	if s.mailSendUI.attachItemID == removedID || int32(s.mailSendUI.attachItemID) == int32(removedID) {
		s.mailSendUI.clearAttachment()
	}
}

func (s *GameSession) submitMailSend() {
	if s.player == nil {
		return
	}
	if s.mailInBattleBlocked() {
		s.SendFloatingNotice("战斗中无法发送邮件")
		return
	}
	store := GlobalStore
	if store == nil {
		s.SendFloatingNotice("邮件服务暂不可用")
		return
	}

	toName := strings.TrimSpace(s.mailSendUI.draftInputs[0])
	title := strings.TrimSpace(s.mailSendUI.draftInputs[1])
	content := strings.TrimSpace(s.mailSendUI.draftInputs[2])
	silverRaw := strings.TrimSpace(s.mailSendUI.draftInputs[3])

	if toName == "" {
		s.SendFloatingNotice("请输入收件人角色名")
		return
	}
	if len([]rune(title)) > MailMaxTitleRunes {
		s.SendFloatingNotice(fmt.Sprintf("主题不能超过 %d 个字", MailMaxTitleRunes))
		return
	}
	if len([]rune(content)) > MailMaxContentRunes {
		s.SendFloatingNotice(fmt.Sprintf("正文不能超过 %d 个字", MailMaxContentRunes))
		return
	}

	silver, err := parseMailSilverInput(silverRaw)
	if err != nil {
		s.SendFloatingNotice(err.Error())
		return
	}

	receiverID, receiverName, receiverSess, found := resolveMailReceiver(store, toName)
	if !found || receiverID <= 0 {
		s.SendFloatingNotice("未找到该收件人角色")
		return
	}
	if receiverID == s.player.CharID {
		s.SendFloatingNotice("不能给自己发送邮件")
		return
	}

	hasAttach := s.mailSendUI.attachBagKind != mailAttachNone && s.mailSendUI.attachItemID > 0
	if title == "" && content == "" && silver <= 0 && !hasAttach {
		s.SendFloatingNotice("请至少填写主题、正文或添加附件")
		return
	}
	if title == "" {
		title = "无主题"
	}

	existingMails, err := store.ListMailsByReceiver(receiverID, MailMaxInboxCount+1)
	if err != nil {
		s.SendFloatingNotice("查询对方信箱失败，请稍后重试")
		return
	}
	if len(existingMails) >= MailMaxInboxCount {
		s.SendFloatingNotice("对方信箱已满，无法发送")
		return
	}

	s.player.mu.RLock()
	curSilver := s.player.Wealth.SilverCoins
	s.player.mu.RUnlock()
	if curSilver < silver {
		s.SendFloatingNotice("随身银两不足")
		return
	}

	var (
		removedItem   *Item
		origSlot      int16
		oldInstanceID int64
		attachType    int8
		attachData    []byte
		attachName    string
		attachCount   int32
	)
	if hasAttach {
		attachType = s.mailSendUI.attachBagKind
		targetItemID := s.mailSendUI.attachItemID
		var candidate *Item
		var ok bool
		if attachType == mailAttachMaterial {
			candidate, _, ok = s.player.FindMaterialBagItem(targetItemID)
		} else {
			candidate, _, ok = s.player.FindBagItem(targetItemID)
		}
		if !ok || candidate == nil {
			s.mailSendUI.clearAttachment()
			s.refreshMailSendComposeInPlace()
			s.SendFloatingNotice("所选附件物品已不在背包中")
			return
		}
		if candidate.IsBind {
			s.mailSendUI.clearAttachment()
			s.refreshMailSendComposeInPlace()
			s.SendFloatingNotice("绑定物品不可作为附件寄送")
			return
		}

		if attachType == mailAttachMaterial {
			removedItem, origSlot, err = s.player.RemoveMaterialBagItem(candidate.InstanceID)
		} else {
			removedItem, origSlot, err = s.player.RemoveBagItem(candidate.InstanceID)
		}
		if err != nil {
			s.mailSendUI.clearAttachment()
			s.refreshMailSendComposeInPlace()
			s.SendFloatingNotice(err.Error())
			return
		}
		oldInstanceID = removedItem.InstanceID
		attachName = removedItem.Name
		attachCount = removedItem.Count
		if attachCount <= 0 {
			attachCount = 1
		}
		attachData, err = json.Marshal(removedItem)
		if err != nil {
			if attachType == mailAttachMaterial {
				s.rollbackGiftMaterialItem(removedItem, origSlot, oldInstanceID)
			} else {
				s.rollbackGiftItem(removedItem, origSlot, oldInstanceID)
			}
			s.SendFloatingNotice("附件序列化失败，发送已取消")
			return
		}
	}

	if silver > 0 {
		s.player.mu.Lock()
		if s.player.Wealth.SilverCoins < silver {
			s.player.mu.Unlock()
			if removedItem != nil {
				if attachType == mailAttachMaterial {
					s.rollbackGiftMaterialItem(removedItem, origSlot, oldInstanceID)
				} else {
					s.rollbackGiftItem(removedItem, origSlot, oldInstanceID)
				}
			}
			s.SendFloatingNotice("随身银两不足")
			return
		}
		s.player.Wealth.SilverCoins -= silver
		s.player.mu.Unlock()
	}

	record := &storage.MailRecord{
		SenderCharID:    s.player.CharID,
		SenderName:      s.player.Name,
		ReceiverCharID:  receiverID,
		ReceiverName:    receiverName,
		Title:           title,
		Content:         content,
		SilverCoins:     silver,
		AttachmentType:  attachType,
		AttachmentData:  attachData,
		AttachmentName:  attachName,
		AttachmentCount: attachCount,
	}

	created, err := store.CreateMail(record)
	if err != nil {
		if silver > 0 {
			s.player.mu.Lock()
			s.player.Wealth.SilverCoins += silver
			s.player.mu.Unlock()
		}
		if removedItem != nil {
			if attachType == mailAttachMaterial {
				s.rollbackGiftMaterialItem(removedItem, origSlot, oldInstanceID)
			} else {
				s.rollbackGiftItem(removedItem, origSlot, oldInstanceID)
			}
		}
		s.SendFloatingNotice("邮件发送失败，请稍后重试")
		return
	}

	if removedItem != nil {
		s.clearRemovedBagSelectionRefs(oldInstanceID)
		ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
		ackPkt.AddShort(3)
		ackPkt.AddInt(int32(oldInstanceID))
		_ = s.SendPacket(ackPkt)
	}
	if silver > 0 {
		s.SyncWealth()
	}
	_ = s.SavePlayer()

	s.mailSendUI.draftInputs = [4]string{}
	s.mailSendUI.clearAttachment()
	s.refreshMailSendComposeInPlace()

	sendMsg := fmt.Sprintf("邮件已发送给 %s！", receiverName)
	s.SendFloatingNotice(sendMsg)
	s.SendSystemNotice(fmt.Sprintf("已向玩家 %s 发送信件《%s》。", receiverName, created.Title))

	if receiverSess != nil && receiverSess != s {
		unread := 1
		if c, cErr := store.CountUnreadMails(receiverID); cErr == nil && c > 0 {
			unread = c
		}
		_ = receiverSess.SendPacket(newMailBadgePacket(unread))
		notify := fmt.Sprintf("您收到来自 %s 的新信件《%s》", s.player.Name, created.Title)
		receiverSess.SendFloatingNotice(notify)
		receiverSess.SendSystemNotice(notify)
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
