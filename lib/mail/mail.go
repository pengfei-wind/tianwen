package mail

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"tw_wind/config"
	"tw_wind/lib/protocol"
	"tw_wind/lib/storage"
)

const (
	// MaxInboxCount 单个角色信箱最大容纳信件数量
	MaxInboxCount   = 50
	MaxTitleRunes   = 24
	MaxContentRunes = 80
	ExpireDays      = 30

	AttachNone     = storage.MailAttachNone
	AttachBag      = storage.MailAttachBag
	AttachMaterial = storage.MailAttachMaterial
)

// AttachCandidate 背包中待作为邮件附件寄出的物品摘要
type AttachCandidate struct {
	InstanceID int64
	Name       string
	Count      int32
	IsBind     bool
	ProtoID    int32
}

// PreparedAttachment 已从发送者背包扣除并序列化完成的邮件附件信息
type PreparedAttachment struct {
	AttachType   int8
	AttachName   string
	AttachCount  int32
	AttachData   []byte
	SyncPackets  []*protocol.Packet
	RemovedIDs   []int64
	RollbackFunc func()
}

// FriendEntry 写信收件人选择列表中的好友条目
type FriendEntry struct {
	Name     string
	Level    int8
	Intimacy int32
}

// ClaimResult 单封信件附件领取后的结果明细
type ClaimResult struct {
	SilverAdded  int64
	ItemLabel    string
	ItemSyncPkts []*protocol.Packet
}

// SendRequest 发送邮件请求参数
type SendRequest struct {
	ToName        string
	Title         string
	Content       string
	SilverRaw     string
	AttachBagKind int8
	AttachItemID  int64
	AttachCount   int32
}

// ValidatedSend 校验通过的邮件发送上下文
type ValidatedSend struct {
	Store        storage.Store
	ToName       string
	Title        string
	Content      string
	Silver       int64
	ReceiverID   int32
	ReceiverName string
	HasAttach    bool
	AttachKind   int8
	AttachItemID int64
	AttachName   string
	AttachCount  int32
}

// SessionBridge 邮件系统依赖的会话与角色操作接口
type SessionBridge interface {
	SendPacket(pkt *protocol.Packet) error
	SendFloatingNotice(msg string)
	SendSystemNotice(msg string)
	SendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string)
	SendUIFormClose(formID int32)
	SendUIText(widgetID int32, text string)
	SendConfirmDialogPacket(dialogID int32, prompt string)
	CloseMutuallyExclusivePanels()
	ClearAllPendingNPCDialogs()
	ClearRemovedBagSelectionRefs(removedID int64)
	SyncWealth()
	SavePlayer() error
	Store() storage.Store
	InBattleBlocked() bool
	CharID() int32
	CharName() string
	SilverCoins() int64
	DeductSilver(amount int64) bool
	AddSilver(amount int64)
	ResolveReceiver(name string) (charID int32, charName string, found bool)
	NotifyOnlineReceiver(receiverID int32, unread int, senderName, title string)
	CollectFriendEntries() []FriendEntry
	FindAttachCandidate(instanceID int64, bagKind int8) (AttachCandidate, bool)
	InspectAttachCandidate(instanceID int64, bagKind int8)
	InspectAttachmentJSON(raw []byte)
	PrepareSendAttachment(bagKind int8, itemID int64, count int32) (PreparedAttachment, error)
	ClaimSingleMailAttachment(store storage.Store, mail *storage.MailRecord) (ClaimResult, error)
}

type attachProtoHeader struct {
	TemplateID int32
	Type       int8
	Slot       int8
	Quality    int8
}

// ResolveAttachmentClientProto 从邮件附件 JSON 中解析客户端图标原型编号
func ResolveAttachmentClientProto(m *storage.MailRecord) (int32, bool) {
	if m == nil || m.AttachmentType == AttachNone || len(m.AttachmentData) == 0 {
		return 0, false
	}
	var hdr attachProtoHeader
	if err := json.Unmarshal(m.AttachmentData, &hdr); err != nil || hdr.TemplateID == 0 {
		return 0, false
	}
	if m.AttachmentType == AttachMaterial {
		return hdr.TemplateID, hdr.TemplateID != 0
	}
	cProto := hdr.TemplateID
	if hdr.Type == 1 || hdr.Slot != 0 {
		q := hdr.Quality
		if q <= 0 {
			q = config.QualityCommon
		}
		cProto = config.ClientPrototypeID(hdr.TemplateID, q)
	} else if !config.IsCraftedFeatherTemplateID(hdr.TemplateID) && !config.IsFeatherTemplateID(hdr.TemplateID) {
		cProto = config.NormalizeItemTemplateID(hdr.TemplateID)
	}
	return cProto, cProto != 0
}

// NewBadgePacket 构造客户端右侧未读信封闪烁状态包（OpCode 1500 SubCmd 9）
func NewBadgePacket(unreadCount int) *protocol.Packet {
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

// SyncBadge 向会话下发当前未读与未领信件数量角标
func SyncBadge(s SessionBridge) {
	if s == nil {
		return
	}
	store := s.Store()
	if store == nil {
		return
	}
	unread, err := store.CountUnreadMails(s.CharID())
	if err != nil {
		return
	}
	_ = s.SendPacket(NewBadgePacket(unread))
}

// NotifyUnreadOnLogin 角色进入场景时同步右侧信封状态并提示未读或未领信件数量
func NotifyUnreadOnLogin(s SessionBridge) {
	if s == nil {
		return
	}
	store := s.Store()
	if store == nil {
		return
	}
	unread, err := store.CountUnreadMails(s.CharID())
	if err != nil {
		return
	}
	_ = s.SendPacket(NewBadgePacket(unread))
	if unread > 0 {
		s.SendSystemNotice(fmt.Sprintf("您有 %d 封未读或含未领附件的信件，请通过“聊天交流-收信”查看！", unread))
	}
}

func formatRemainDays(createdAt int64) string {
	if createdAt <= 0 {
		return fmt.Sprintf("%d天", ExpireDays)
	}
	elapsed := int((time.Now().UnixMilli() - createdAt) / (24 * 60 * 60 * 1000))
	if elapsed < 0 {
		elapsed = 0
	}
	remain := ExpireDays - elapsed
	if remain < 1 {
		remain = 1
	}
	return fmt.Sprintf("%d天", remain)
}

func sanitizeLabelText(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.ReplaceAll(s, "@", "＠")
	return s
}

func sanitizeRichText(raw string) string {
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

func formatAttachmentSummary(m *storage.MailRecord) string {
	if m == nil {
		return "无"
	}
	parts := make([]string, 0, 2)
	if m.SilverCoins > 0 {
		parts = append(parts, fmt.Sprintf("银两 %d", m.SilverCoins))
	}
	if m.AttachmentType != AttachNone && len(m.AttachmentData) > 0 {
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

func formatClaimAllItemLabel(m *storage.MailRecord) string {
	if m == nil {
		return "无"
	}
	hasItem := m.AttachmentType != AttachNone && len(m.AttachmentData) > 0
	if hasItem {
		name := sanitizeLabelText(m.AttachmentName)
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

func formatSendConfirmSummary(attachName string, silver int64) string {
	name := sanitizeLabelText(attachName)
	if name != "" && silver > 0 {
		return fmt.Sprintf("%s、%d银两", name, silver)
	}
	if name != "" {
		return name
	}
	return fmt.Sprintf("%d银两", silver)
}

func formatReplyTitle(orig string) string {
	t := strings.TrimSpace(orig)
	if t == "" || t == "无主题" {
		return "回复:"
	}
	if !strings.HasPrefix(t, "回复:") && !strings.HasPrefix(t, "回复：") {
		t = "回复:" + t
	}
	return truncateRunes(t, MaxTitleRunes)
}

func parseSilverInput(raw string) (int64, error) {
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
