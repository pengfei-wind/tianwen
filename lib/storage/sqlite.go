package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// SQLiteStore 基于 SQLite 的 Store 实现，文件库使用单写连接与独立读连接池
type SQLiteStore struct {
	writeDB *sql.DB
	readDB  *sql.DB
	mu      sync.RWMutex
}

// IsMemorySQLiteDSN 判断 DSN 是否指向纯内存 SQLite 实例
func IsMemorySQLiteDSN(dsn string) bool {
	return dsn == ":memory:" || strings.Contains(dsn, "mode=memory")
}

func isMemorySQLiteDSN(dsn string) bool {
	return IsMemorySQLiteDSN(dsn)
}

// EscapeLikePattern 转义 SQL LIKE 模式中的通配符并包裹百分号
func EscapeLikePattern(keyword string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + replacer.Replace(keyword) + "%"
}

func appendSQLitePragmas(dsn string, pragmas ...string) string {
	if len(pragmas) == 0 {
		return dsn
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + strings.Join(pragmas, "&")
}

// OpenSQLite 打开 SQLite 数据库并初始化表结构
func OpenSQLite(dsn string) (*SQLiteStore, error) {
	isMemory := isMemorySQLiteDSN(dsn)
	writeDSN := dsn
	if !isMemory {
		dir := filepath.Dir(dsn)
		if dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return nil, fmt.Errorf("创建数据库存储目录失败: %w", err)
			}
		}
		writeDSN = appendSQLitePragmas(dsn, "_pragma=busy_timeout(5000)", "_pragma=foreign_keys(1)")
	}

	writeDB, err := sql.Open("sqlite", writeDSN)
	if err != nil {
		return nil, fmt.Errorf("打开 SQLite 失败: %w", err)
	}

	// SQLite 单写连接限制，避免并发写锁冲突
	writeDB.SetMaxOpenConns(1)
	writeDB.SetMaxIdleConns(1)

	store := &SQLiteStore{
		writeDB: writeDB,
		readDB:  writeDB,
	}
	if err := store.initDatabase(); err != nil {
		_ = writeDB.Close()
		return nil, err
	}

	if !isMemory {
		// 通过 DSN 注入 PRAGMA，确保读连接池内每条连接都具备一致的忙等待、外键与只读约束
		readDSN := appendSQLitePragmas(dsn, "_pragma=busy_timeout(5000)", "_pragma=foreign_keys(1)", "_pragma=query_only(1)")
		readDB, err := sql.Open("sqlite", readDSN)
		if err != nil {
			_ = writeDB.Close()
			return nil, fmt.Errorf("打开 SQLite 读连接池失败: %w", err)
		}
		readDB.SetMaxOpenConns(8)
		readDB.SetMaxIdleConns(4)
		store.readDB = readDB
	}

	return store, nil
}

func (s *SQLiteStore) Close() error {
	if s == nil {
		return nil
	}
	var readErr error
	if s.readDB != nil && s.readDB != s.writeDB {
		readErr = s.readDB.Close()
	}
	var writeErr error
	if s.writeDB != nil {
		writeErr = s.writeDB.Close()
	}
	if writeErr != nil {
		return writeErr
	}
	return readErr
}

func (s *SQLiteStore) initDatabase() error {
	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA foreign_keys = ON;",
		"PRAGMA cache_size = -64000;",
	}
	for _, pragma := range pragmas {
		if _, err := s.writeDB.Exec(pragma); err != nil {
			return fmt.Errorf("执行 PRAGMA (%s) 失败: %w", pragma, err)
		}
	}

	schema := `
	CREATE TABLE IF NOT EXISTS accounts (
		account_id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE COLLATE NOCASE,
		password_hash TEXT NOT NULL,
		salt TEXT NOT NULL,
		vip_level INTEGER NOT NULL DEFAULT 1,
		status INTEGER NOT NULL DEFAULT 0,
		security_password TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		last_login_at INTEGER NOT NULL DEFAULT 0
	);

	CREATE TABLE IF NOT EXISTS characters (
		char_id INTEGER PRIMARY KEY AUTOINCREMENT,
		account_id INTEGER NOT NULL,
		slot_index INTEGER NOT NULL CHECK(slot_index >= 0 AND slot_index <= 2),
		name TEXT NOT NULL UNIQUE COLLATE NOCASE,
		sect_id INTEGER NOT NULL DEFAULT 0,
		sect_code INTEGER NOT NULL DEFAULT 0,
		race_code INTEGER NOT NULL DEFAULT 0,
		gender INTEGER NOT NULL DEFAULT 1,
		level INTEGER NOT NULL DEFAULT 1,
		sprite_id INTEGER NOT NULL DEFAULT 0,
		map_id INTEGER NOT NULL DEFAULT 2,
		x INTEGER NOT NULL DEFAULT 40,
		y INTEGER NOT NULL DEFAULT 40,
		hp INTEGER NOT NULL DEFAULT 100,
		mp INTEGER NOT NULL DEFAULT 80,
		sp INTEGER NOT NULL DEFAULT 0,
		silver_coins INTEGER NOT NULL DEFAULT 0,
		reserve_coins INTEGER NOT NULL DEFAULT 0,
		immortal_crystals INTEGER NOT NULL DEFAULT 0,
		reincarnation INTEGER NOT NULL DEFAULT 0,
		status INTEGER NOT NULL DEFAULT 0,
		revision INTEGER NOT NULL DEFAULT 1,
		data BLOB NOT NULL,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		FOREIGN KEY(account_id) REFERENCES accounts(account_id) ON DELETE CASCADE,
		UNIQUE(account_id, slot_index)
	);

	CREATE TABLE IF NOT EXISTS character_transfers (
		transfer_id INTEGER PRIMARY KEY AUTOINCREMENT,
		char_id INTEGER NOT NULL,
		from_account_id INTEGER NOT NULL,
		to_account_id INTEGER NOT NULL,
		from_slot INTEGER NOT NULL,
		to_slot INTEGER NOT NULL,
		transferred_at INTEGER NOT NULL,
		note TEXT NOT NULL DEFAULT ''
	);

	CREATE INDEX IF NOT EXISTS idx_chars_account_slot ON characters(account_id, slot_index);
	CREATE INDEX IF NOT EXISTS idx_transfers_char ON character_transfers(char_id);
	CREATE INDEX IF NOT EXISTS idx_transfers_from ON character_transfers(from_account_id);
	CREATE INDEX IF NOT EXISTS idx_transfers_to ON character_transfers(to_account_id);

	CREATE TABLE IF NOT EXISTS mails (
		mail_id INTEGER PRIMARY KEY AUTOINCREMENT,
		sender_char_id INTEGER NOT NULL DEFAULT 0,
		sender_name TEXT NOT NULL DEFAULT '',
		receiver_char_id INTEGER NOT NULL,
		receiver_name TEXT NOT NULL DEFAULT '',
		title TEXT NOT NULL DEFAULT '',
		content TEXT NOT NULL DEFAULT '',
		silver_coins INTEGER NOT NULL DEFAULT 0,
		attachment_type INTEGER NOT NULL DEFAULT 0,
		attachment_data BLOB,
		attachment_name TEXT NOT NULL DEFAULT '',
		attachment_count INTEGER NOT NULL DEFAULT 0,
		is_read INTEGER NOT NULL DEFAULT 0,
		is_claimed INTEGER NOT NULL DEFAULT 1,
		created_at INTEGER NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_mails_receiver_created ON mails(receiver_char_id, created_at DESC, mail_id DESC);

	CREATE TABLE IF NOT EXISTS server_settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL DEFAULT '',
		updated_at INTEGER NOT NULL DEFAULT 0
	);

	CREATE TABLE IF NOT EXISTS announcement_tasks (
		task_id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL DEFAULT '',
		trigger_type TEXT NOT NULL,
		schedule_time TEXT NOT NULL DEFAULT '',
		interval_minutes INTEGER NOT NULL DEFAULT 0,
		mode TEXT NOT NULL DEFAULT 'trumpet',
		message TEXT NOT NULL,
		enabled INTEGER NOT NULL DEFAULT 1,
		last_triggered_at INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_announcement_tasks_enabled_type ON announcement_tasks(enabled, trigger_type);
	`
	if _, err := s.writeDB.Exec(schema); err != nil {
		return fmt.Errorf("创建数据库初始表结构失败: %w", err)
	}

	repairs := []string{
		"UPDATE characters SET immortal_crystals = 2147483647 WHERE immortal_crystals > 2147483647;",
		"UPDATE characters SET immortal_crystals = 0 WHERE immortal_crystals < 0;",
		"UPDATE characters SET silver_coins = 0 WHERE silver_coins < 0;",
		"UPDATE characters SET reserve_coins = 0 WHERE reserve_coins < 0;",
	}
	for _, stmt := range repairs {
		if _, err := s.writeDB.Exec(stmt); err != nil {
			return fmt.Errorf("修复角色货币溢出数据失败: %w", err)
		}
	}

	return nil
}

func (s *SQLiteStore) CreateAccount(username, password string) (*Account, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, fmt.Errorf("用户名不可为空")
	}

	salt, err := GenerateSalt(16)
	if err != nil {
		return nil, err
	}
	hash := HashPassword(password, salt)
	now := time.Now().UnixMilli()

	query := `
	INSERT INTO accounts (username, password_hash, salt, vip_level, status, security_password, created_at, last_login_at)
	VALUES (?, ?, ?, 1, 0, '', ?, ?)
	`
	res, err := s.writeDB.Exec(query, username, hash, salt, now, now)
	if err != nil {
		if strings.Contains(err.Error(), "accounts.username") || strings.Contains(err.Error(), "UNIQUE") {
			return nil, ErrDuplicateUsername
		}
		return nil, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	return &Account{
		AccountID:        id,
		Username:         username,
		PasswordHash:     hash,
		Salt:             salt,
		VipLevel:         1,
		Status:           0,
		SecurityPassword: "",
		CreatedAt:        now,
		LastLoginAt:      now,
	}, nil
}

func (s *SQLiteStore) AuthenticateAccount(username, password string) (*Account, error) {
	acc, err := s.GetAccountByUsername(username)
	if err != nil {
		return nil, err
	}
	if !VerifyPassword(password, acc.Salt, acc.PasswordHash) {
		return nil, ErrInvalidCredentials
	}
	return acc, nil
}

func (s *SQLiteStore) GetAccountByID(accountID int64) (*Account, error) {
	query := `
	SELECT account_id, username, password_hash, salt, vip_level, status, security_password, created_at, last_login_at
	FROM accounts WHERE account_id = ?
	`
	var acc Account
	err := s.readDB.QueryRow(query, accountID).Scan(
		&acc.AccountID, &acc.Username, &acc.PasswordHash, &acc.Salt,
		&acc.VipLevel, &acc.Status, &acc.SecurityPassword, &acc.CreatedAt, &acc.LastLoginAt,
	)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &acc, nil
}

func (s *SQLiteStore) GetAccountByUsername(username string) (*Account, error) {
	query := `
	SELECT account_id, username, password_hash, salt, vip_level, status, security_password, created_at, last_login_at
	FROM accounts WHERE username = ? COLLATE NOCASE
	`
	var acc Account
	err := s.readDB.QueryRow(query, strings.TrimSpace(username)).Scan(
		&acc.AccountID, &acc.Username, &acc.PasswordHash, &acc.Salt,
		&acc.VipLevel, &acc.Status, &acc.SecurityPassword, &acc.CreatedAt, &acc.LastLoginAt,
	)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &acc, nil
}

func (s *SQLiteStore) UpdateAccountStatus(accountID int64, status int8) error {
	query := `UPDATE accounts SET status = ? WHERE account_id = ?`
	res, err := s.writeDB.Exec(query, status, accountID)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) SetSecurityPassword(accountID int64, secPwd string) error {
	hashed, err := HashSecurityPassword(secPwd)
	if err != nil {
		return err
	}
	query := `UPDATE accounts SET security_password = ? WHERE account_id = ?`
	res, err := s.writeDB.Exec(query, hashed, accountID)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLiteStore) UpdateLastLogin(accountID int64) error {
	query := `UPDATE accounts SET last_login_at = ? WHERE account_id = ?`
	_, err := s.writeDB.Exec(query, time.Now().UnixMilli(), accountID)
	return err
}

func (s *SQLiteStore) GetAccountCharacters(accountID int64) ([]*CharacterSummary, error) {
	query := `
	SELECT char_id, account_id, slot_index, name, sect_id, sect_code, race_code, gender,
	       level, sprite_id, map_id, reincarnation, status, created_at, updated_at
	FROM characters
	WHERE account_id = ?
	ORDER BY slot_index ASC
	`
	rows, err := s.readDB.Query(query, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]*CharacterSummary, 0, 3)
	for rows.Next() {
		var item CharacterSummary
		if err := rows.Scan(
			&item.CharID, &item.AccountID, &item.SlotIndex, &item.Name,
			&item.SectID, &item.SectCode, &item.RaceCode, &item.Gender,
			&item.Level, &item.SpriteID, &item.MapID, &item.Reincarnation,
			&item.Status, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, &item)
	}
	return list, rows.Err()
}

func (s *SQLiteStore) GetCharacter(charID int32) (*CharacterRecord, error) {
	query := `
	SELECT char_id, account_id, slot_index, name, sect_id, sect_code, race_code, gender,
	       level, sprite_id, map_id, x, y, hp, mp, sp, silver_coins, reserve_coins,
	       immortal_crystals, reincarnation, status, revision, data, created_at, updated_at
	FROM characters
	WHERE char_id = ?
	`
	var r CharacterRecord
	err := s.readDB.QueryRow(query, charID).Scan(
		&r.CharID, &r.AccountID, &r.SlotIndex, &r.Name, &r.SectID, &r.SectCode, &r.RaceCode, &r.Gender,
		&r.Level, &r.SpriteID, &r.MapID, &r.X, &r.Y, &r.HP, &r.MP, &r.SP, &r.SilverCoins, &r.ReserveCoins,
		&r.ImmortalCrystals, &r.Reincarnation, &r.Status, &r.Revision, &r.Data, &r.CreatedAt, &r.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// ListAllActiveCharacters 查询全部未冻结且所属账号未封禁的角色记录
func (s *SQLiteStore) ListAllActiveCharacters() ([]*CharacterRecord, error) {
	if s == nil || s.readDB == nil {
		return nil, ErrNotFound
	}
	query := `
	SELECT c.char_id, c.account_id, c.slot_index, c.name, c.sect_id, c.sect_code, c.race_code, c.gender,
	       c.level, c.sprite_id, c.map_id, c.x, c.y, c.hp, c.mp, c.sp, c.silver_coins, c.reserve_coins,
	       c.immortal_crystals, c.reincarnation, c.status, c.revision, c.data, c.created_at, c.updated_at
	FROM characters c
	INNER JOIN accounts a ON a.account_id = c.account_id
	WHERE c.status = 0 AND a.status != 2
	ORDER BY c.char_id ASC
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

func (s *SQLiteStore) GetCharacterByName(name string) (*CharacterRecord, error) {
	query := `
	SELECT char_id, account_id, slot_index, name, sect_id, sect_code, race_code, gender,
	       level, sprite_id, map_id, x, y, hp, mp, sp, silver_coins, reserve_coins,
	       immortal_crystals, reincarnation, status, revision, data, created_at, updated_at
	FROM characters
	WHERE name = ? COLLATE NOCASE
	`
	var r CharacterRecord
	err := s.readDB.QueryRow(query, strings.TrimSpace(name)).Scan(
		&r.CharID, &r.AccountID, &r.SlotIndex, &r.Name, &r.SectID, &r.SectCode, &r.RaceCode, &r.Gender,
		&r.Level, &r.SpriteID, &r.MapID, &r.X, &r.Y, &r.HP, &r.MP, &r.SP, &r.SilverCoins, &r.ReserveCoins,
		&r.ImmortalCrystals, &r.Reincarnation, &r.Status, &r.Revision, &r.Data, &r.CreatedAt, &r.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *SQLiteStore) CreateCharacter(accountID int64, slotIndex int8, rec *CharacterRecord) (*CharacterRecord, error) {
	if slotIndex < 0 || slotIndex > 2 {
		return nil, ErrInvalidSlot
	}
	name := strings.TrimSpace(rec.Name)
	if name == "" {
		return nil, fmt.Errorf("角色姓名不能为空")
	}

	now := time.Now().UnixMilli()
	rec.AccountID = accountID
	rec.SlotIndex = slotIndex
	rec.Name = name
	rec.CreatedAt = now
	rec.UpdatedAt = now
	if rec.Revision <= 0 {
		rec.Revision = 1
	}

	query := `
	INSERT INTO characters (
		account_id, slot_index, name, sect_id, sect_code, race_code, gender,
		level, sprite_id, map_id, x, y, hp, mp, sp, silver_coins, reserve_coins,
		immortal_crystals, reincarnation, status, revision, data, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	res, err := s.writeDB.Exec(query,
		rec.AccountID, rec.SlotIndex, rec.Name, rec.SectID, rec.SectCode, rec.RaceCode, rec.Gender,
		rec.Level, rec.SpriteID, rec.MapID, rec.X, rec.Y, rec.HP, rec.MP, rec.SP, rec.SilverCoins, rec.ReserveCoins,
		rec.ImmortalCrystals, rec.Reincarnation, rec.Status, rec.Revision, rec.Data, rec.CreatedAt, rec.UpdatedAt,
	)
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "characters.name") {
			return nil, ErrDuplicateCharName
		}
		if strings.Contains(msg, "characters.account_id") || strings.Contains(msg, "slot_index") {
			return nil, ErrSlotOccupied
		}
		return nil, err
	}

	newID, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	rec.CharID = int32(newID)
	return rec, nil
}

// SaveCharacter 更新角色存档，并通过 Revision 条件实现乐观锁
func (s *SQLiteStore) SaveCharacter(rec *CharacterRecord) error {
	if s == nil || s.writeDB == nil {
		return ErrNotFound
	}
	now := time.Now().UnixMilli()
	query := `
	UPDATE characters SET
		level = ?, gender = ?, sprite_id = ?, map_id = ?, x = ?, y = ?,
		hp = ?, mp = ?, sp = ?, silver_coins = ?, reserve_coins = ?,
		immortal_crystals = ?, reincarnation = ?, status = ?,
		revision = revision + 1, data = ?, updated_at = ?
	WHERE char_id = ? AND revision = ?
	`
	res, err := s.writeDB.Exec(query,
		rec.Level, rec.Gender, rec.SpriteID, rec.MapID, rec.X, rec.Y,
		rec.HP, rec.MP, rec.SP, rec.SilverCoins, rec.ReserveCoins,
		rec.ImmortalCrystals, rec.Reincarnation, rec.Status,
		rec.Data, now, rec.CharID, rec.Revision,
	)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		var exists bool
		_ = s.readDB.QueryRow(`SELECT 1 FROM characters WHERE char_id = ?`, rec.CharID).Scan(&exists)
		if !exists {
			return ErrNotFound
		}
		return ErrRevisionConflict
	}

	rec.Revision++
	rec.UpdatedAt = now
	return nil
}

func (s *SQLiteStore) DeleteCharacter(accountID int64, charID int32) error {
	query := `DELETE FROM characters WHERE char_id = ? AND account_id = ?`
	res, err := s.writeDB.Exec(query, charID, accountID)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrCharacterNotOwned
	}
	return nil
}

// TransferCharacter 在事务内将角色转移至目标账号指定槽位（targetSlot < 0 时自动分配空槽）
func (s *SQLiteStore) TransferCharacter(charID int32, fromAccountID, toAccountID int64, targetSlot int8, note string) (*TransferRecord, error) {
	if fromAccountID == toAccountID {
		return nil, fmt.Errorf("不可将角色转移至同一个账号")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.writeDB.BeginTx(context.Background(), nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var toAccID int64
	var toStatus int8
	err = tx.QueryRow(`SELECT account_id, status FROM accounts WHERE account_id = ?`, toAccountID).Scan(&toAccID, &toStatus)
	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("接收方目标账号不存在")
	}
	if err != nil {
		return nil, err
	}
	if toStatus == 2 {
		return nil, fmt.Errorf("接收方目标账号已被系统封禁，拒绝转移")
	}

	var fromSlot int8
	var charStatus int8
	err = tx.QueryRow(`SELECT slot_index, status FROM characters WHERE char_id = ? AND account_id = ?`, charID, fromAccountID).Scan(&fromSlot, &charStatus)
	if err == sql.ErrNoRows {
		return nil, ErrCharacterNotOwned
	}
	if err != nil {
		return nil, err
	}
	if charStatus == 1 {
		return nil, fmt.Errorf("该角色当前处于冻结状态，禁止转移")
	}

	rows, err := tx.Query(`SELECT slot_index FROM characters WHERE account_id = ?`, toAccountID)
	if err != nil {
		return nil, err
	}
	occupiedSlots := make(map[int8]bool)
	for rows.Next() {
		var slot int8
		if err := rows.Scan(&slot); err == nil {
			occupiedSlots[slot] = true
		}
	}
	rows.Close()

	if len(occupiedSlots) >= 3 {
		return nil, ErrAccountSlotsFull
	}

	assignedSlot := targetSlot
	if assignedSlot < 0 {
		for i := int8(0); i <= 2; i++ {
			if !occupiedSlots[i] {
				assignedSlot = i
				break
			}
		}
	} else {
		if assignedSlot > 2 {
			return nil, ErrInvalidSlot
		}
		if occupiedSlots[assignedSlot] {
			return nil, ErrSlotOccupied
		}
	}

	now := time.Now().UnixMilli()
	updateQuery := `
	UPDATE characters
	SET account_id = ?, slot_index = ?, updated_at = ?, revision = revision + 1
	WHERE char_id = ? AND account_id = ?
	`
	res, err := tx.Exec(updateQuery, toAccountID, assignedSlot, now, charID, fromAccountID)
	if err != nil {
		return nil, err
	}
	aff, err := res.RowsAffected()
	if err != nil || aff == 0 {
		return nil, ErrCharacterNotOwned
	}

	logQuery := `
	INSERT INTO character_transfers (char_id, from_account_id, to_account_id, from_slot, to_slot, transferred_at, note)
	VALUES (?, ?, ?, ?, ?, ?, ?)
	`
	logRes, err := tx.Exec(logQuery, charID, fromAccountID, toAccountID, fromSlot, assignedSlot, now, note)
	if err != nil {
		return nil, err
	}
	transferID, err := logRes.LastInsertId()
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &TransferRecord{
		TransferID:    transferID,
		CharID:        charID,
		FromAccountID: fromAccountID,
		ToAccountID:   toAccountID,
		FromSlot:      fromSlot,
		ToSlot:        assignedSlot,
		TransferredAt: now,
		Note:          note,
	}, nil
}

func (s *SQLiteStore) GetTransferHistory(charID int32) ([]*TransferRecord, error) {
	query := `
	SELECT transfer_id, char_id, from_account_id, to_account_id, from_slot, to_slot, transferred_at, note
	FROM character_transfers
	WHERE char_id = ?
	ORDER BY transfer_id DESC
	`
	rows, err := s.readDB.Query(query, charID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]*TransferRecord, 0)
	for rows.Next() {
		var item TransferRecord
		if err := rows.Scan(
			&item.TransferID, &item.CharID, &item.FromAccountID, &item.ToAccountID,
			&item.FromSlot, &item.ToSlot, &item.TransferredAt, &item.Note,
		); err != nil {
			return nil, err
		}
		list = append(list, &item)
	}
	return list, rows.Err()
}

func boolToSQLiteInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func scanMailRecord(scanner interface {
	Scan(dest ...any) error
}) (*MailRecord, error) {
	var m MailRecord
	var isReadInt int
	var isClaimedInt int
	if err := scanner.Scan(
		&m.MailID,
		&m.SenderCharID,
		&m.SenderName,
		&m.ReceiverCharID,
		&m.ReceiverName,
		&m.Title,
		&m.Content,
		&m.SilverCoins,
		&m.AttachmentType,
		&m.AttachmentData,
		&m.AttachmentName,
		&m.AttachmentCount,
		&isReadInt,
		&isClaimedInt,
		&m.CreatedAt,
	); err != nil {
		return nil, err
	}
	m.IsRead = isReadInt != 0
	m.IsClaimed = isClaimedInt != 0
	return &m, nil
}

const mailSelectColumns = `
	mail_id, sender_char_id, sender_name, receiver_char_id, receiver_name,
	title, content, silver_coins, attachment_type, attachment_data,
	attachment_name, attachment_count, is_read, is_claimed, created_at
`

func (s *SQLiteStore) CreateMail(mail *MailRecord) (*MailRecord, error) {
	if mail == nil {
		return nil, fmt.Errorf("邮件记录不可为空")
	}
	if mail.ReceiverCharID <= 0 {
		return nil, fmt.Errorf("收件人角色编号无效")
	}

	createdAt := mail.CreatedAt
	if createdAt <= 0 {
		createdAt = time.Now().UnixMilli()
	}
	isClaimed := mail.SilverCoins <= 0 && len(mail.AttachmentData) == 0

	var attachData []byte
	if len(mail.AttachmentData) > 0 {
		attachData = make([]byte, len(mail.AttachmentData))
		copy(attachData, mail.AttachmentData)
	}

	query := `
	INSERT INTO mails (
		sender_char_id, sender_name, receiver_char_id, receiver_name,
		title, content, silver_coins, attachment_type, attachment_data,
		attachment_name, attachment_count, is_read, is_claimed, created_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	res, err := s.writeDB.Exec(
		query,
		mail.SenderCharID,
		mail.SenderName,
		mail.ReceiverCharID,
		mail.ReceiverName,
		mail.Title,
		mail.Content,
		mail.SilverCoins,
		mail.AttachmentType,
		attachData,
		mail.AttachmentName,
		mail.AttachmentCount,
		boolToSQLiteInt(mail.IsRead),
		boolToSQLiteInt(isClaimed),
		createdAt,
	)
	if err != nil {
		return nil, err
	}
	mailID, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	out := *mail
	out.MailID = mailID
	out.AttachmentData = attachData
	out.IsClaimed = isClaimed
	out.CreatedAt = createdAt
	return &out, nil
}

func (s *SQLiteStore) ListMailsByReceiver(receiverCharID int32, limit int) ([]*MailRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	query := `SELECT ` + mailSelectColumns + `
	FROM mails
	WHERE receiver_char_id = ?
	ORDER BY created_at DESC, mail_id DESC
	LIMIT ?
	`
	rows, err := s.readDB.Query(query, receiverCharID, limit)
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

func (s *SQLiteStore) GetMail(mailID int64) (*MailRecord, error) {
	query := `SELECT ` + mailSelectColumns + ` FROM mails WHERE mail_id = ?`
	m, err := scanMailRecord(s.readDB.QueryRow(query, mailID))
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return m, nil
}

func (s *SQLiteStore) MarkMailRead(mailID int64, receiverCharID int32) error {
	res, err := s.writeDB.Exec(
		`UPDATE mails SET is_read = 1 WHERE mail_id = ? AND receiver_char_id = ?`,
		mailID, receiverCharID,
	)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		var exists int
		if qErr := s.writeDB.QueryRow(`SELECT 1 FROM mails WHERE mail_id = ? AND receiver_char_id = ?`, mailID, receiverCharID).Scan(&exists); qErr != nil {
			if qErr == sql.ErrNoRows {
				return ErrNotFound
			}
			return qErr
		}
	}
	return nil
}

func (s *SQLiteStore) ClaimMailAttachment(mailID int64, receiverCharID int32) (*MailRecord, error) {
	tx, err := s.writeDB.BeginTx(context.Background(), nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec(
		`UPDATE mails SET is_claimed = 1, is_read = 1 WHERE mail_id = ? AND receiver_char_id = ? AND is_claimed = 0`,
		mailID, receiverCharID,
	)
	if err != nil {
		return nil, err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if aff == 0 {
		var exists int
		if qErr := tx.QueryRow(`SELECT 1 FROM mails WHERE mail_id = ? AND receiver_char_id = ?`, mailID, receiverCharID).Scan(&exists); qErr != nil {
			if qErr == sql.ErrNoRows {
				return nil, ErrNotFound
			}
			return nil, qErr
		}
		return nil, ErrMailAlreadyClaimed
	}

	query := `SELECT ` + mailSelectColumns + ` FROM mails WHERE mail_id = ? AND receiver_char_id = ?`
	m, err := scanMailRecord(tx.QueryRow(query, mailID, receiverCharID))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *SQLiteStore) UnclaimMailAttachment(mailID int64, receiverCharID int32) error {
	res, err := s.writeDB.Exec(
		`UPDATE mails SET is_claimed = 0 WHERE mail_id = ? AND receiver_char_id = ?`,
		mailID, receiverCharID,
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

func (s *SQLiteStore) DeleteMail(mailID int64, receiverCharID int32) error {
	tx, err := s.writeDB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var isClaimedInt int
	err = tx.QueryRow(
		`SELECT is_claimed FROM mails WHERE mail_id = ? AND receiver_char_id = ?`,
		mailID, receiverCharID,
	).Scan(&isClaimedInt)
	if err != nil {
		if err == sql.ErrNoRows {
			return ErrNotFound
		}
		return err
	}
	if isClaimedInt == 0 {
		return ErrMailHasAttachment
	}

	if _, err := tx.Exec(`DELETE FROM mails WHERE mail_id = ? AND receiver_char_id = ?`, mailID, receiverCharID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) DeleteClaimedMails(receiverCharID int32) (int64, error) {
	res, err := s.writeDB.Exec(`DELETE FROM mails WHERE receiver_char_id = ? AND is_claimed = 1`, receiverCharID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *SQLiteStore) CountUnreadMails(receiverCharID int32) (int, error) {
	var count int
	err := s.readDB.QueryRow(
		`SELECT COUNT(1) FROM mails WHERE receiver_char_id = ? AND (is_read = 0 OR is_claimed = 0)`,
		receiverCharID,
	).Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}

// GetServerSetting 按键读取服务端持久化配置
func (s *SQLiteStore) GetServerSetting(key string) (string, int64, error) {
	k := strings.TrimSpace(key)
	if k == "" {
		return "", 0, ErrNotFound
	}
	var value string
	var updatedAt int64
	err := s.readDB.QueryRow(
		`SELECT value, updated_at FROM server_settings WHERE key = ?`,
		k,
	).Scan(&value, &updatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", 0, ErrNotFound
		}
		return "", 0, err
	}
	return value, updatedAt, nil
}

// SetServerSetting 写入或更新服务端持久化配置
func (s *SQLiteStore) SetServerSetting(key, value string) error {
	k := strings.TrimSpace(key)
	if k == "" {
		return fmt.Errorf("配置键不能为空")
	}
	now := time.Now().UnixMilli()
	_, err := s.writeDB.Exec(
		`INSERT INTO server_settings (key, value, updated_at)
		 VALUES (?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		k, value, now,
	)
	return err
}

func scanAnnouncementTask(scanner interface{ Scan(...any) error }) (*AnnouncementTaskRecord, error) {
	var rec AnnouncementTaskRecord
	var enabledInt int
	if err := scanner.Scan(
		&rec.TaskID,
		&rec.Name,
		&rec.TriggerType,
		&rec.ScheduleTime,
		&rec.IntervalMinutes,
		&rec.Mode,
		&rec.Message,
		&enabledInt,
		&rec.LastTriggeredAt,
		&rec.CreatedAt,
		&rec.UpdatedAt,
	); err != nil {
		return nil, err
	}
	rec.Enabled = enabledInt != 0
	return &rec, nil
}

// ListAnnouncementTasks 查询所有公告任务，按 task_id 升序排列
func (s *SQLiteStore) ListAnnouncementTasks() ([]*AnnouncementTaskRecord, error) {
	rows, err := s.readDB.Query(
		`SELECT task_id, name, trigger_type, schedule_time, interval_minutes, mode, message, enabled, last_triggered_at, created_at, updated_at
		 FROM announcement_tasks
		 ORDER BY task_id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tasks := make([]*AnnouncementTaskRecord, 0)
	for rows.Next() {
		rec, err := scanAnnouncementTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, rec)
	}
	return tasks, rows.Err()
}

// GetAnnouncementTask 按任务 ID 查询公告任务
func (s *SQLiteStore) GetAnnouncementTask(taskID int64) (*AnnouncementTaskRecord, error) {
	row := s.readDB.QueryRow(
		`SELECT task_id, name, trigger_type, schedule_time, interval_minutes, mode, message, enabled, last_triggered_at, created_at, updated_at
		 FROM announcement_tasks
		 WHERE task_id = ?`,
		taskID,
	)
	rec, err := scanAnnouncementTask(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return rec, nil
}

// CreateAnnouncementTask 新增公告任务记录
func (s *SQLiteStore) CreateAnnouncementTask(task *AnnouncementTaskRecord) (*AnnouncementTaskRecord, error) {
	if task == nil {
		return nil, fmt.Errorf("公告任务不能为空")
	}
	now := time.Now().UnixMilli()
	enabledInt := boolToSQLiteInt(task.Enabled)
	res, err := s.writeDB.Exec(
		`INSERT INTO announcement_tasks (name, trigger_type, schedule_time, interval_minutes, mode, message, enabled, last_triggered_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		task.Name,
		task.TriggerType,
		task.ScheduleTime,
		task.IntervalMinutes,
		task.Mode,
		task.Message,
		enabledInt,
		task.LastTriggeredAt,
		now,
		now,
	)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	out := *task
	out.TaskID = id
	out.CreatedAt = now
	out.UpdatedAt = now
	return &out, nil
}

// UpdateAnnouncementTask 更新公告任务配置与状态
func (s *SQLiteStore) UpdateAnnouncementTask(task *AnnouncementTaskRecord) (*AnnouncementTaskRecord, error) {
	if task == nil || task.TaskID <= 0 {
		return nil, ErrNotFound
	}
	now := time.Now().UnixMilli()
	enabledInt := boolToSQLiteInt(task.Enabled)
	res, err := s.writeDB.Exec(
		`UPDATE announcement_tasks
		 SET name = ?, trigger_type = ?, schedule_time = ?, interval_minutes = ?, mode = ?, message = ?, enabled = ?, last_triggered_at = ?, updated_at = ?
		 WHERE task_id = ?`,
		task.Name,
		task.TriggerType,
		task.ScheduleTime,
		task.IntervalMinutes,
		task.Mode,
		task.Message,
		enabledInt,
		task.LastTriggeredAt,
		now,
		task.TaskID,
	)
	if err != nil {
		return nil, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, ErrNotFound
	}
	out := *task
	out.UpdatedAt = now
	return &out, nil
}

// DeleteAnnouncementTask 删除指定公告任务
func (s *SQLiteStore) DeleteAnnouncementTask(taskID int64) error {
	res, err := s.writeDB.Exec(`DELETE FROM announcement_tasks WHERE task_id = ?`, taskID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkAnnouncementTaskTriggered 记录任务最近触发时间，单次任务触发后可同步停用
func (s *SQLiteStore) MarkAnnouncementTaskTriggered(taskID int64, triggeredAt int64, disable bool) error {
	var (
		err error
	)
	if disable {
		_, err = s.writeDB.Exec(
			`UPDATE announcement_tasks SET last_triggered_at = ?, enabled = 0, updated_at = ? WHERE task_id = ?`,
			triggeredAt, triggeredAt, taskID,
		)
	} else {
		_, err = s.writeDB.Exec(
			`UPDATE announcement_tasks SET last_triggered_at = ?, updated_at = ? WHERE task_id = ?`,
			triggeredAt, triggeredAt, taskID,
		)
	}
	return err
}
