package storage

// Account 账号记录
type Account struct {
	AccountID        int64
	Username         string
	PasswordHash     string
	Salt             string
	VipLevel         int8
	Status           int8   // 0 正常，1 禁言，2 封禁
	SecurityPassword string // 二级安全密码，用于装备销毁、角色交易确认
	CreatedAt        int64
	LastLoginAt      int64
}

// CharacterSummary 角色摘要信息，用于选角界面列表展示
type CharacterSummary struct {
	CharID        int32
	AccountID     int64
	SlotIndex     int8 // 槽位下标（0-2）
	Name          string
	SectID        int16 // 门派与种族复合编号
	SectCode      int8  // 门派编号（1-8）
	RaceCode      int8  // 种族编号（1-4）
	Gender        int8  // 0 女，1 男
	Level         int8
	SpriteID      int32
	MapID         int32
	Reincarnation int8
	Status        int8 // 0 正常，1 冻结，2 寄售中
	CreatedAt     int64
	UpdatedAt     int64
}

// CharacterRecord 角色完整存档记录
type CharacterRecord struct {
	CharID           int32
	AccountID        int64
	SlotIndex        int8 // 槽位下标（0-2）
	Name             string
	SectID           int16 // 门派与种族复合编号
	SectCode         int8
	RaceCode         int8
	Gender           int8 // 0 女，1 男
	Level            int8
	SpriteID         int32
	MapID            int32
	X                int16
	Y                int16
	HP               int32
	MP               int32
	SP               int16 // 怒气
	SilverCoins      int64
	ReserveCoins     int64
	ImmortalCrystals int32
	Reincarnation    int8
	Status           int8   // 0 正常，1 冻结，2 在售
	Revision         int64  // 乐观锁版本号
	Data             []byte // JSON 扩展数据（背包、装备、宠物、生活技能等）
	CreatedAt        int64
	UpdatedAt        int64
}

// TransferRecord 角色跨账号转移记录
type TransferRecord struct {
	TransferID    int64
	CharID        int32
	FromAccountID int64
	ToAccountID   int64
	FromSlot      int8
	ToSlot        int8
	TransferredAt int64
	Note          string
}

// 邮件附件来源背包类型
const (
	MailAttachNone     int8 = 0
	MailAttachBag      int8 = 1
	MailAttachMaterial int8 = 2
)

// MailRecord 玩家邮件记录
type MailRecord struct {
	MailID          int64
	SenderCharID    int32
	SenderName      string
	ReceiverCharID  int32
	ReceiverName    string
	Title           string
	Content         string
	SilverCoins     int64
	AttachmentType  int8   // 0 无附件，1 随身背包物品，2 材料背包物品
	AttachmentData  []byte // 物品序列化 JSON 数据
	AttachmentName  string
	AttachmentCount int32
	IsRead          bool
	IsClaimed       bool
	CreatedAt       int64
}

// AnnouncementTaskRecord 定时与登录触发公告任务记录
type AnnouncementTaskRecord struct {
	TaskID          int64  `json:"task_id"`
	Name            string `json:"name"`
	TriggerType     string `json:"trigger_type"`
	ScheduleTime    string `json:"schedule_time"`
	IntervalMinutes int    `json:"interval_minutes"`
	Mode            string `json:"mode"`
	Message         string `json:"message"`
	Enabled         bool   `json:"enabled"`
	LastTriggeredAt int64  `json:"last_triggered_at"`
	CreatedAt       int64  `json:"created_at"`
	UpdatedAt       int64  `json:"updated_at"`
}
