package storage

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"strings"
)

var (
	ErrNotFound           = errors.New("storage: 请求的记录不存在")
	ErrDuplicateUsername  = errors.New("storage: 该用户名已被注册")
	ErrDuplicateCharName  = errors.New("storage: 该角色名已被占用")
	ErrInvalidSlot        = errors.New("storage: 槽位编号无效，仅允许 0, 1, 2")
	ErrSlotOccupied       = errors.New("storage: 该账号的指定槽位已被占用")
	ErrAccountSlotsFull   = errors.New("storage: 账号角色槽位已满（最多容纳 3 个人物角色）")
	ErrCharacterNotOwned  = errors.New("storage: 该角色不属于指定账号，无权操作")
	ErrCharacterOnline    = errors.New("storage: 角色当前处于在线状态，不可进行转移交易")
	ErrRevisionConflict   = errors.New("storage: 数据版本冲突（Revision 不一致），存档已被保护")
	ErrInvalidCredentials = errors.New("storage: 用户名或密码错误")
	ErrMailAlreadyClaimed = errors.New("storage: 邮件附件已领取")
	ErrMailHasAttachment  = errors.New("storage: 邮件含有未领取附件，无法删除")
)

// Store 账号与角色存储接口
type Store interface {
	io.Closer

	CreateAccount(username, password string) (*Account, error)
	AuthenticateAccount(username, password string) (*Account, error)
	GetAccountByID(accountID int64) (*Account, error)
	GetAccountByUsername(username string) (*Account, error)
	UpdateAccountStatus(accountID int64, status int8) error
	SetSecurityPassword(accountID int64, secPwd string) error
	UpdateLastLogin(accountID int64) error

	// GetAccountCharacters 查询账号下最多 3 个槽位的角色摘要
	GetAccountCharacters(accountID int64) ([]*CharacterSummary, error)
	// ListAllActiveCharacters 查询全部未冻结且所属账号未封禁的角色记录
	ListAllActiveCharacters() ([]*CharacterRecord, error)
	GetCharacter(charID int32) (*CharacterRecord, error)
	GetCharacterByName(name string) (*CharacterRecord, error)
	// CreateCharacter 在指定槽位（0-2）创建角色
	CreateCharacter(accountID int64, slotIndex int8, rec *CharacterRecord) (*CharacterRecord, error)
	// SaveCharacter 更新角色存档并校验 Revision 乐观锁
	SaveCharacter(rec *CharacterRecord) error
	DeleteCharacter(accountID int64, charID int32) error

	// TransferCharacter 在事务内完成角色跨账号转移并写入转移记录
	TransferCharacter(charID int32, fromAccountID, toAccountID int64, targetSlot int8, note string) (*TransferRecord, error)
	GetTransferHistory(charID int32) ([]*TransferRecord, error)

	// 邮件持久化与附件领取操作
	CreateMail(mail *MailRecord) (*MailRecord, error)
	ListMailsByReceiver(receiverCharID int32, limit int) ([]*MailRecord, error)
	GetMail(mailID int64) (*MailRecord, error)
	MarkMailRead(mailID int64, receiverCharID int32) error
	ClaimMailAttachment(mailID int64, receiverCharID int32) (*MailRecord, error)
	UnclaimMailAttachment(mailID int64, receiverCharID int32) error
	DeleteMail(mailID int64, receiverCharID int32) error
	DeleteClaimedMails(receiverCharID int32) (int64, error)
	CountUnreadMails(receiverCharID int32) (int, error)

	// 服务端运行配置键值读写
	GetServerSetting(key string) (value string, updatedAt int64, err error)
	SetServerSetting(key, value string) error

	// 定时与登录触发公告任务操作
	ListAnnouncementTasks() ([]*AnnouncementTaskRecord, error)
	GetAnnouncementTask(taskID int64) (*AnnouncementTaskRecord, error)
	CreateAnnouncementTask(task *AnnouncementTaskRecord) (*AnnouncementTaskRecord, error)
	UpdateAnnouncementTask(task *AnnouncementTaskRecord) (*AnnouncementTaskRecord, error)
	DeleteAnnouncementTask(taskID int64) error
	MarkAnnouncementTaskTriggered(taskID int64, triggeredAt int64, disable bool) error
}

// GenerateSalt 生成随机十六进制盐值
func GenerateSalt(byteLength int) (string, error) {
	buf := make([]byte, byteLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// HashPassword 计算加盐 SHA-256 密码摘要
func HashPassword(password, salt string) string {
	hasher := sha256.New()
	hasher.Write([]byte(salt))
	hasher.Write([]byte(password))
	return hex.EncodeToString(hasher.Sum(nil))
}

func VerifyPassword(password, salt, expectedHash string) bool {
	computed := HashPassword(password, salt)
	return subtle.ConstantTimeCompare([]byte(computed), []byte(expectedHash)) == 1
}

// HashSecurityPassword 生成二级安全密码存储串，空串返回空值表示清除保护
func HashSecurityPassword(secPwd string) (string, error) {
	trimmed := strings.TrimSpace(secPwd)
	if trimmed == "" {
		return "", nil
	}
	salt, err := GenerateSalt(16)
	if err != nil {
		return "", err
	}
	return salt + ":" + HashPassword(trimmed, salt), nil
}

func VerifySecurityPassword(plain, stored string) bool {
	stored = strings.TrimSpace(stored)
	if stored == "" {
		return false
	}
	parts := strings.SplitN(stored, ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	return VerifyPassword(strings.TrimSpace(plain), parts[0], parts[1])
}
