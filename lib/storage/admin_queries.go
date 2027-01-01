package storage

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAdminPageSize = 20
	maxAdminPageSize     = 200
)

// DashboardStats 游戏库总览统计
type DashboardStats struct {
	AccountsTotal    int64  `json:"accounts_total"`
	AccountsNormal   int64  `json:"accounts_normal"`
	AccountsMuted    int64  `json:"accounts_muted"`
	AccountsBanned   int64  `json:"accounts_banned"`
	CharactersTotal  int64  `json:"characters_total"`
	CharactersFrozen int64  `json:"characters_frozen"`
	CharactersOnSale int64  `json:"characters_onsale"`
	MailsTotal       int64  `json:"mails_total"`
	MailsUnread      int64  `json:"mails_unread"`
	MailsUnclaimed   int64  `json:"mails_unclaimed"`
	TransfersTotal   int64  `json:"transfers_total"`
	DBFileSize       int64  `json:"db_size_bytes"`
	JournalMode      string `json:"journal_mode"`
}

// AccountListFilter 后台账号分页查询过滤条件
type AccountListFilter struct {
	Keyword           string
	Status            *int8
	IncludeAccountIDs []int64
	ExcludeAccountIDs []int64
	Page              int
	PageSize          int
}

// AccountAdminSummary 后台展示用账号摘要，不包含密码哈希与明文安全密码
type AccountAdminSummary struct {
	AccountID           int64  `json:"account_id"`
	Username            string `json:"username"`
	VipLevel            int8   `json:"vip_level"`
	Status              int8   `json:"status"`
	HasSecurityPassword bool   `json:"has_security_password"`
	CharCount           int    `json:"char_count"`
	CreatedAt           int64  `json:"created_at"`
	LastLoginAt         int64  `json:"last_login_at"`
}

// CharacterListFilter 后台角色分页查询过滤条件
type CharacterListFilter struct {
	Keyword   string
	AccountID int64
	Status    *int8
	SectCode  *int8
	RaceCode  *int8
	MinLevel  *int8
	MaxLevel  *int8
	Page      int
	PageSize  int
}

// CharacterAdminSummary 后台角色列表摘要，附带所属账号用户名
type CharacterAdminSummary struct {
	CharID           int32  `json:"char_id"`
	AccountID        int64  `json:"account_id"`
	Username         string `json:"username"`
	SlotIndex        int8   `json:"slot_index"`
	Name             string `json:"name"`
	SectID           int16  `json:"sect_id"`
	SectCode         int8   `json:"sect_code"`
	RaceCode         int8   `json:"race_code"`
	Gender           int8   `json:"gender"`
	Level            int8   `json:"level"`
	MapID            int32  `json:"map_id"`
	SilverCoins      int64  `json:"silver_coins"`
	ReserveCoins     int64  `json:"reserve_coins"`
	ImmortalCrystals int32  `json:"immortal_crystals"`
	Reincarnation    int8   `json:"reincarnation"`
	Status           int8   `json:"status"`
	Revision         int64  `json:"revision"`
	CreatedAt        int64  `json:"created_at"`
	UpdatedAt        int64  `json:"updated_at"`
}

// MailListFilter 后台邮件分页查询过滤条件
type MailListFilter struct {
	ReceiverCharID int32
	SenderCharID   int32
	Keyword        string
	UnclaimedOnly  bool
	UnreadOnly     bool
	Page           int
	PageSize       int
}

// TransferListFilter 后台角色转移流水查询过滤条件
type TransferListFilter struct {
	CharID    int32
	AccountID int64
	Page      int
	PageSize  int
}

func normalizePagination(page, pageSize int) (int, int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = defaultAdminPageSize
	}
	if pageSize > maxAdminPageSize {
		pageSize = maxAdminPageSize
	}
	offset := (page - 1) * pageSize
	return page, pageSize, offset
}

func escapeLikePattern(keyword string) string {
	return EscapeLikePattern(keyword)
}

func cleanSQLiteFilePath(dsn string) string {
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" || isMemorySQLiteDSN(trimmed) {
		return ""
	}
	trimmed = strings.TrimPrefix(trimmed, "file:")
	if idx := strings.IndexByte(trimmed, '?'); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	return trimmed
}

// GetDashboardStats 汇总账号、角色、邮件、转移记录数量以及数据库文件大小与日志模式
func (s *SQLiteStore) GetDashboardStats(dbPath string) (*DashboardStats, error) {
	if s == nil || s.readDB == nil {
		return nil, ErrNotFound
	}

	stats := &DashboardStats{}
	accQuery := `
	SELECT
		COUNT(1),
		COALESCE(SUM(CASE WHEN status = 0 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 1 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 2 THEN 1 ELSE 0 END), 0)
	FROM accounts
	`
	if err := s.readDB.QueryRow(accQuery).Scan(
		&stats.AccountsTotal,
		&stats.AccountsNormal,
		&stats.AccountsMuted,
		&stats.AccountsBanned,
	); err != nil {
		return nil, err
	}

	charQuery := `
	SELECT
		COUNT(1),
		COALESCE(SUM(CASE WHEN status = 1 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 2 THEN 1 ELSE 0 END), 0)
	FROM characters
	`
	if err := s.readDB.QueryRow(charQuery).Scan(
		&stats.CharactersTotal,
		&stats.CharactersFrozen,
		&stats.CharactersOnSale,
	); err != nil {
		return nil, err
	}

	mailQuery := `
	SELECT
		COUNT(1),
		COALESCE(SUM(CASE WHEN is_read = 0 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN is_claimed = 0 THEN 1 ELSE 0 END), 0)
	FROM mails
	`
	if err := s.readDB.QueryRow(mailQuery).Scan(
		&stats.MailsTotal,
		&stats.MailsUnread,
		&stats.MailsUnclaimed,
	); err != nil {
		return nil, err
	}

	if err := s.readDB.QueryRow(`SELECT COUNT(1) FROM character_transfers`).Scan(&stats.TransfersTotal); err != nil {
		return nil, err
	}

	var mode string
	if err := s.readDB.QueryRow(`PRAGMA journal_mode;`).Scan(&mode); err == nil {
		stats.JournalMode = strings.ToLower(strings.TrimSpace(mode))
	}

	if filePath := cleanSQLiteFilePath(dbPath); filePath != "" {
		if info, err := os.Stat(filePath); err == nil && !info.IsDir() {
			stats.DBFileSize = info.Size()
		}
	}

	return stats, nil
}

// ListAccounts 按关键词与状态分页查询账号列表，并附带各账号的角色数与安全密码设置状态
func (s *SQLiteStore) ListAccounts(filter AccountListFilter) ([]*AccountAdminSummary, int, error) {
	if s == nil || s.readDB == nil {
		return nil, 0, ErrNotFound
	}

	_, pageSize, offset := normalizePagination(filter.Page, filter.PageSize)

	conds := make([]string, 0, 2)
	args := make([]any, 0, 4)

	kw := strings.TrimSpace(filter.Keyword)
	if kw != "" {
		like := escapeLikePattern(kw)
		if id, err := strconv.ParseInt(kw, 10, 64); err == nil && id > 0 {
			conds = append(conds, `(a.username LIKE ? ESCAPE '\' OR a.account_id = ?)`)
			args = append(args, like, id)
		} else {
			conds = append(conds, `a.username LIKE ? ESCAPE '\'`)
			args = append(args, like)
		}
	}
	if filter.Status != nil {
		conds = append(conds, `a.status = ?`)
		args = append(args, *filter.Status)
	}
	if len(filter.IncludeAccountIDs) > 0 {
		placeholders := make([]string, len(filter.IncludeAccountIDs))
		for i, id := range filter.IncludeAccountIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		conds = append(conds, `a.account_id IN (`+strings.Join(placeholders, ",")+`)`)
	}
	if len(filter.ExcludeAccountIDs) > 0 {
		placeholders := make([]string, len(filter.ExcludeAccountIDs))
		for i, id := range filter.ExcludeAccountIDs {
			placeholders[i] = "?"
			args = append(args, id)
		}
		conds = append(conds, `a.account_id NOT IN (`+strings.Join(placeholders, ",")+`)`)
	}

	whereClause := ""
	if len(conds) > 0 {
		whereClause = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := s.readDB.QueryRow(`SELECT COUNT(1) FROM accounts a`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
	SELECT
		a.account_id,
		a.username,
		a.vip_level,
		a.status,
		CASE WHEN TRIM(a.security_password) <> '' THEN 1 ELSE 0 END,
		(SELECT COUNT(1) FROM characters c WHERE c.account_id = a.account_id),
		a.created_at,
		a.last_login_at
	FROM accounts a` + whereClause + `
	ORDER BY a.account_id DESC
	LIMIT ? OFFSET ?
	`
	queryArgs := append(append([]any(nil), args...), pageSize, offset)
	rows, err := s.readDB.Query(query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	list := make([]*AccountAdminSummary, 0)
	for rows.Next() {
		var item AccountAdminSummary
		var hasSec int
		if err := rows.Scan(
			&item.AccountID,
			&item.Username,
			&item.VipLevel,
			&item.Status,
			&hasSec,
			&item.CharCount,
			&item.CreatedAt,
			&item.LastLoginAt,
		); err != nil {
			return nil, 0, err
		}
		item.HasSecurityPassword = hasSec != 0
		list = append(list, &item)
	}
	return list, total, rows.Err()
}

// UpdateAccountAdmin 更新账号的 VIP 等级与封禁状态
func (s *SQLiteStore) UpdateAccountAdmin(accountID int64, vipLevel int8, status int8) error {
	if s == nil || s.writeDB == nil {
		return ErrNotFound
	}
	res, err := s.writeDB.Exec(
		`UPDATE accounts SET vip_level = ?, status = ? WHERE account_id = ?`,
		vipLevel, status, accountID,
	)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return ErrNotFound
	}
	return nil
}

// ResetAccountPassword 使用新随机盐重置游戏账号登录密码
func (s *SQLiteStore) ResetAccountPassword(accountID int64, newPassword string) error {
	if s == nil || s.writeDB == nil {
		return ErrNotFound
	}
	if newPassword == "" {
		return fmt.Errorf("新密码不能为空")
	}

	salt, err := GenerateSalt(16)
	if err != nil {
		return err
	}
	hash := HashPassword(newPassword, salt)

	res, err := s.writeDB.Exec(
		`UPDATE accounts SET password_hash = ?, salt = ? WHERE account_id = ?`,
		hash, salt, accountID,
	)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAccount 在事务内删除账号及其角色和收件箱邮件
func (s *SQLiteStore) DeleteAccount(accountID int64) error {
	if s == nil || s.writeDB == nil {
		return ErrNotFound
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.writeDB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var exists int
	if err := tx.QueryRow(`SELECT 1 FROM accounts WHERE account_id = ?`, accountID).Scan(&exists); err != nil {
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		return err
	}

	if _, err := tx.Exec(
		`DELETE FROM mails WHERE receiver_char_id IN (SELECT char_id FROM characters WHERE account_id = ?)`,
		accountID,
	); err != nil {
		return err
	}

	if _, err := tx.Exec(`DELETE FROM characters WHERE account_id = ?`, accountID); err != nil {
		return err
	}

	res, err := tx.Exec(`DELETE FROM accounts WHERE account_id = ?`, accountID)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return ErrNotFound
	}

	return tx.Commit()
}

// ListCharacters 按多维条件分页查询角色摘要，并关联所属账号用户名
func (s *SQLiteStore) ListCharacters(filter CharacterListFilter) ([]*CharacterAdminSummary, int, error) {
	if s == nil || s.readDB == nil {
		return nil, 0, ErrNotFound
	}

	_, pageSize, offset := normalizePagination(filter.Page, filter.PageSize)

	conds := make([]string, 0, 6)
	args := make([]any, 0, 8)

	kw := strings.TrimSpace(filter.Keyword)
	if kw != "" {
		like := escapeLikePattern(kw)
		if id, err := strconv.ParseInt(kw, 10, 64); err == nil && id > 0 {
			conds = append(conds, `(c.name LIKE ? ESCAPE '\' OR COALESCE(a.username, '') LIKE ? ESCAPE '\' OR c.char_id = ? OR c.account_id = ?)`)
			args = append(args, like, like, id, id)
		} else {
			conds = append(conds, `(c.name LIKE ? ESCAPE '\' OR COALESCE(a.username, '') LIKE ? ESCAPE '\')`)
			args = append(args, like, like)
		}
	}
	if filter.AccountID > 0 {
		conds = append(conds, `c.account_id = ?`)
		args = append(args, filter.AccountID)
	}
	if filter.Status != nil {
		conds = append(conds, `c.status = ?`)
		args = append(args, *filter.Status)
	}
	if filter.SectCode != nil {
		conds = append(conds, `c.sect_code = ?`)
		args = append(args, *filter.SectCode)
	}
	if filter.RaceCode != nil {
		conds = append(conds, `c.race_code = ?`)
		args = append(args, *filter.RaceCode)
	}
	if filter.MinLevel != nil {
		conds = append(conds, `c.level >= ?`)
		args = append(args, *filter.MinLevel)
	}
	if filter.MaxLevel != nil {
		conds = append(conds, `c.level <= ?`)
		args = append(args, *filter.MaxLevel)
	}

	whereClause := ""
	if len(conds) > 0 {
		whereClause = " WHERE " + strings.Join(conds, " AND ")
	}

	countQuery := `
	SELECT COUNT(1)
	FROM characters c
	LEFT JOIN accounts a ON a.account_id = c.account_id` + whereClause

	var total int
	if err := s.readDB.QueryRow(countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
	SELECT
		c.char_id,
		c.account_id,
		COALESCE(a.username, ''),
		c.slot_index,
		c.name,
		c.sect_id,
		c.sect_code,
		c.race_code,
		c.gender,
		c.level,
		c.map_id,
		c.silver_coins,
		c.reserve_coins,
		c.immortal_crystals,
		c.reincarnation,
		c.status,
		c.revision,
		c.created_at,
		c.updated_at
	FROM characters c
	LEFT JOIN accounts a ON a.account_id = c.account_id` + whereClause + `
	ORDER BY c.char_id DESC
	LIMIT ? OFFSET ?
	`
	queryArgs := append(append([]any(nil), args...), pageSize, offset)
	rows, err := s.readDB.Query(query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	list := make([]*CharacterAdminSummary, 0)
	for rows.Next() {
		var item CharacterAdminSummary
		if err := rows.Scan(
			&item.CharID,
			&item.AccountID,
			&item.Username,
			&item.SlotIndex,
			&item.Name,
			&item.SectID,
			&item.SectCode,
			&item.RaceCode,
			&item.Gender,
			&item.Level,
			&item.MapID,
			&item.SilverCoins,
			&item.ReserveCoins,
			&item.ImmortalCrystals,
			&item.Reincarnation,
			&item.Status,
			&item.Revision,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		list = append(list, &item)
	}
	return list, total, rows.Err()
}

// UpdateCharacterAdmin 更新角色存档并校验 Revision 乐观锁
func (s *SQLiteStore) UpdateCharacterAdmin(rec *CharacterRecord) error {
	if s == nil || s.writeDB == nil {
		return ErrNotFound
	}
	if rec == nil {
		return fmt.Errorf("角色记录不可为空")
	}

	name := strings.TrimSpace(rec.Name)
	if name == "" {
		return fmt.Errorf("角色名不能为空")
	}

	now := time.Now().UnixMilli()
	query := `
	UPDATE characters SET
		name = ?,
		sect_id = ?,
		sect_code = ?,
		race_code = ?,
		gender = ?,
		sprite_id = ?,
		level = ?,
		reincarnation = ?,
		status = ?,
		map_id = ?,
		x = ?,
		y = ?,
		hp = ?,
		mp = ?,
		sp = ?,
		silver_coins = ?,
		reserve_coins = ?,
		immortal_crystals = ?,
		data = ?,
		updated_at = ?,
		revision = revision + 1
	WHERE char_id = ? AND revision = ?
	`
	res, err := s.writeDB.Exec(query,
		name,
		rec.SectID,
		rec.SectCode,
		rec.RaceCode,
		rec.Gender,
		rec.SpriteID,
		rec.Level,
		rec.Reincarnation,
		rec.Status,
		rec.MapID,
		rec.X,
		rec.Y,
		rec.HP,
		rec.MP,
		rec.SP,
		rec.SilverCoins,
		rec.ReserveCoins,
		rec.ImmortalCrystals,
		rec.Data,
		now,
		rec.CharID,
		rec.Revision,
	)
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "characters.name") || strings.Contains(msg, "UNIQUE") {
			return ErrDuplicateCharName
		}
		return err
	}

	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		var exists int
		if qErr := s.readDB.QueryRow(`SELECT 1 FROM characters WHERE char_id = ?`, rec.CharID).Scan(&exists); qErr != nil {
			if qErr == sql.ErrNoRows {
				return ErrNotFound
			}
			return qErr
		}
		return ErrRevisionConflict
	}

	rec.Name = name
	rec.Revision++
	rec.UpdatedAt = now
	return nil
}

// ForceDeleteCharacter 在事务内强制删除角色及其收件箱邮件
func (s *SQLiteStore) ForceDeleteCharacter(charID int32) error {
	if s == nil || s.writeDB == nil {
		return ErrNotFound
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.writeDB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var exists int
	if err := tx.QueryRow(`SELECT 1 FROM characters WHERE char_id = ?`, charID).Scan(&exists); err != nil {
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		return err
	}

	if _, err := tx.Exec(`DELETE FROM mails WHERE receiver_char_id = ?`, charID); err != nil {
		return err
	}

	res, err := tx.Exec(`DELETE FROM characters WHERE char_id = ?`, charID)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return ErrNotFound
	}

	return tx.Commit()
}

// ListMails 分页查询全服或指定角色的邮件记录
func (s *SQLiteStore) ListMails(filter MailListFilter) ([]*MailRecord, int, error) {
	if s == nil || s.readDB == nil {
		return nil, 0, ErrNotFound
	}

	_, pageSize, offset := normalizePagination(filter.Page, filter.PageSize)

	conds := make([]string, 0, 5)
	args := make([]any, 0, 8)

	if filter.ReceiverCharID > 0 {
		conds = append(conds, `receiver_char_id = ?`)
		args = append(args, filter.ReceiverCharID)
	}
	if filter.SenderCharID > 0 {
		conds = append(conds, `sender_char_id = ?`)
		args = append(args, filter.SenderCharID)
	}
	if filter.UnclaimedOnly {
		conds = append(conds, `is_claimed = 0`)
	}
	if filter.UnreadOnly {
		conds = append(conds, `is_read = 0`)
	}

	kw := strings.TrimSpace(filter.Keyword)
	if kw != "" {
		like := escapeLikePattern(kw)
		conds = append(conds, `(title LIKE ? ESCAPE '\' OR content LIKE ? ESCAPE '\' OR sender_name LIKE ? ESCAPE '\' OR receiver_name LIKE ? ESCAPE '\' OR attachment_name LIKE ? ESCAPE '\')`)
		args = append(args, like, like, like, like, like)
	}

	whereClause := ""
	if len(conds) > 0 {
		whereClause = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := s.readDB.QueryRow(`SELECT COUNT(1) FROM mails`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `SELECT ` + mailSelectColumns + ` FROM mails` + whereClause + `
	ORDER BY created_at DESC, mail_id DESC
	LIMIT ? OFFSET ?
	`
	queryArgs := append(append([]any(nil), args...), pageSize, offset)
	rows, err := s.readDB.Query(query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	list := make([]*MailRecord, 0)
	for rows.Next() {
		m, err := scanMailRecord(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, m)
	}
	return list, total, rows.Err()
}

// AdminDeleteMail 后台删除指定邮件，未领取附件时仅在 force 为 true 时允许强制删除
func (s *SQLiteStore) AdminDeleteMail(mailID int64, force bool) error {
	if s == nil || s.writeDB == nil {
		return ErrNotFound
	}

	tx, err := s.writeDB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var isClaimed int
	if err := tx.QueryRow(`SELECT is_claimed FROM mails WHERE mail_id = ?`, mailID).Scan(&isClaimed); err != nil {
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		return err
	}
	if !force && isClaimed == 0 {
		return ErrMailHasAttachment
	}

	if _, err := tx.Exec(`DELETE FROM mails WHERE mail_id = ?`, mailID); err != nil {
		return err
	}
	return tx.Commit()
}

// ListTransfers 按角色或账号分页查询角色跨账号转移流水
func (s *SQLiteStore) ListTransfers(filter TransferListFilter) ([]*TransferRecord, int, error) {
	if s == nil || s.readDB == nil {
		return nil, 0, ErrNotFound
	}

	_, pageSize, offset := normalizePagination(filter.Page, filter.PageSize)

	conds := make([]string, 0, 2)
	args := make([]any, 0, 3)

	if filter.CharID > 0 {
		conds = append(conds, `char_id = ?`)
		args = append(args, filter.CharID)
	}
	if filter.AccountID > 0 {
		conds = append(conds, `(from_account_id = ? OR to_account_id = ?)`)
		args = append(args, filter.AccountID, filter.AccountID)
	}

	whereClause := ""
	if len(conds) > 0 {
		whereClause = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := s.readDB.QueryRow(`SELECT COUNT(1) FROM character_transfers`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
	SELECT transfer_id, char_id, from_account_id, to_account_id, from_slot, to_slot, transferred_at, note
	FROM character_transfers` + whereClause + `
	ORDER BY transfer_id DESC
	LIMIT ? OFFSET ?
	`
	queryArgs := append(append([]any(nil), args...), pageSize, offset)
	rows, err := s.readDB.Query(query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	list := make([]*TransferRecord, 0)
	for rows.Next() {
		var item TransferRecord
		if err := rows.Scan(
			&item.TransferID,
			&item.CharID,
			&item.FromAccountID,
			&item.ToAccountID,
			&item.FromSlot,
			&item.ToSlot,
			&item.TransferredAt,
			&item.Note,
		); err != nil {
			return nil, 0, err
		}
		list = append(list, &item)
	}
	return list, total, rows.Err()
}

// MailRecipientTarget 群发邮件时的收件角色简要信息
type MailRecipientTarget struct {
	CharID int32
	Name   string
	Level  int8
}

// ListMailRecipients 查询符合最低等级要求的全部角色列表（按角色 ID 升序）
func (s *SQLiteStore) ListMailRecipients(minLevel *int8) ([]MailRecipientTarget, error) {
	if s == nil || s.readDB == nil {
		return nil, ErrNotFound
	}
	query := `SELECT char_id, name, level FROM characters`
	args := make([]any, 0, 1)
	if minLevel != nil {
		query += ` WHERE level >= ?`
		args = append(args, *minLevel)
	}
	query += ` ORDER BY char_id ASC`

	rows, err := s.readDB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	targets := make([]MailRecipientTarget, 0)
	for rows.Next() {
		var t MailRecipientTarget
		if err := rows.Scan(&t.CharID, &t.Name, &t.Level); err != nil {
			return nil, err
		}
		targets = append(targets, t)
	}
	return targets, rows.Err()
}

// CreateMailsBatch 在单事务内批量写入群发邮件记录
func (s *SQLiteStore) CreateMailsBatch(records []*MailRecord) (int, int64, error) {
	if s == nil || s.writeDB == nil {
		return 0, 0, ErrNotFound
	}
	if len(records) == 0 {
		return 0, 0, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.writeDB.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`
	INSERT INTO mails (
		sender_char_id, sender_name, receiver_char_id, receiver_name,
		title, content, silver_coins, attachment_type, attachment_data,
		attachment_name, attachment_count, is_read, is_claimed, created_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		return 0, 0, err
	}
	defer stmt.Close()

	nowMs := time.Now().UnixMilli()
	inserted := 0
	var firstID int64

	for _, mail := range records {
		if mail == nil || mail.ReceiverCharID <= 0 {
			continue
		}
		createdAt := mail.CreatedAt
		if createdAt <= 0 {
			createdAt = nowMs
		}
		isClaimed := mail.SilverCoins <= 0 && len(mail.AttachmentData) == 0
		res, execErr := stmt.Exec(
			mail.SenderCharID,
			mail.SenderName,
			mail.ReceiverCharID,
			mail.ReceiverName,
			mail.Title,
			mail.Content,
			mail.SilverCoins,
			mail.AttachmentType,
			mail.AttachmentData,
			mail.AttachmentName,
			mail.AttachmentCount,
			boolToSQLiteInt(mail.IsRead),
			boolToSQLiteInt(isClaimed),
			createdAt,
		)
		if execErr != nil {
			return 0, 0, execErr
		}
		if firstID == 0 {
			if id, idErr := res.LastInsertId(); idErr == nil {
				firstID = id
			}
		}
		inserted++
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return inserted, firstID, nil
}

// ListAllCharacterRecords 读取全服所有角色的完整存档记录（按角色 ID 升序），供全服物品清理使用
func (s *SQLiteStore) ListAllCharacterRecords() ([]*CharacterRecord, error) {
	if s == nil || s.readDB == nil {
		return nil, ErrNotFound
	}
	query := `
	SELECT char_id, account_id, slot_index, name, sect_id, sect_code, race_code, gender,
	       level, sprite_id, map_id, x, y, hp, mp, sp, silver_coins, reserve_coins,
	       immortal_crystals, reincarnation, status, revision, data, created_at, updated_at
	FROM characters
	ORDER BY char_id ASC
	`
	rows, err := s.readDB.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]*CharacterRecord, 0)
	for rows.Next() {
		var r CharacterRecord
		if err := rows.Scan(
			&r.CharID, &r.AccountID, &r.SlotIndex, &r.Name, &r.SectID, &r.SectCode, &r.RaceCode, &r.Gender,
			&r.Level, &r.SpriteID, &r.MapID, &r.X, &r.Y, &r.HP, &r.MP, &r.SP, &r.SilverCoins, &r.ReserveCoins,
			&r.ImmortalCrystals, &r.Reincarnation, &r.Status, &r.Revision, &r.Data, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, &r)
	}
	return list, rows.Err()
}

// ListUnclaimedItemMails 查询全服尚未领取且携带物品附件的邮件记录
func (s *SQLiteStore) ListUnclaimedItemMails() ([]*MailRecord, error) {
	if s == nil || s.readDB == nil {
		return nil, ErrNotFound
	}
	query := `SELECT ` + mailSelectColumns + ` FROM mails WHERE is_claimed = 0 AND attachment_type != 0 ORDER BY mail_id ASC`
	rows, err := s.readDB.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]*MailRecord, 0)
	for rows.Next() {
		m, err := scanMailRecord(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

// ClearMailItemAttachment 清除指定邮件中的物品附件，若无银两附件则同步置为已领取
func (s *SQLiteStore) ClearMailItemAttachment(mailID int64) error {
	if s == nil || s.writeDB == nil {
		return ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.writeDB.Exec(`
	UPDATE mails
	SET attachment_type = 0,
	    attachment_data = NULL,
	    attachment_name = '',
	    attachment_count = 0,
	    is_claimed = CASE WHEN silver_coins > 0 THEN 0 ELSE 1 END
	WHERE mail_id = ?
	`, mailID)
	return err
}

// UpdateMailItemAttachmentData 更新未领取邮件的物品附件序列化数据
func (s *SQLiteStore) UpdateMailItemAttachmentData(mailID int64, attachmentData []byte) error {
	if s == nil || s.writeDB == nil {
		return ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.writeDB.Exec(`
	UPDATE mails
	SET attachment_data = ?
	WHERE mail_id = ? AND is_claimed = 0 AND attachment_type != 0
	`, attachmentData, mailID)
	return err
}

// BackupToFile 执行 VACUUM INTO 生成单文件备份
func (s *SQLiteStore) BackupToFile(destPath string) error {
	if s == nil || s.writeDB == nil {
		return ErrNotFound
	}

	cleaned := filepath.Clean(strings.TrimSpace(destPath))
	if cleaned == "" || cleaned == "." {
		return fmt.Errorf("备份文件路径不能为空")
	}

	if _, err := os.Stat(cleaned); err == nil {
		return fmt.Errorf("备份目标文件已存在: %s", cleaned)
	} else if !os.IsNotExist(err) {
		return err
	}

	dir := filepath.Dir(cleaned)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return fmt.Errorf("创建备份目录失败: %w", err)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.writeDB.Exec(`VACUUM INTO ?`, cleaned); err != nil {
		return fmt.Errorf("执行数据库快照备份失败: %w", err)
	}
	_ = os.Chmod(cleaned, 0600)
	return nil
}
