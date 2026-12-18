package storage

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// SQLiteStore 基于 SQLite 的 Store 实现
type SQLiteStore struct {
	db *sql.DB
	mu sync.RWMutex
}

// OpenSQLite 打开 SQLite 数据库并初始化表结构
func OpenSQLite(dsn string) (*SQLiteStore, error) {
	if dsn != ":memory:" && !strings.Contains(dsn, "mode=memory") {
		dir := filepath.Dir(dsn)
		if dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return nil, fmt.Errorf("创建数据库存储目录失败: %w", err)
			}
		}
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开 SQLite 失败: %w", err)
	}

	// SQLite 单写连接限制，避免并发写锁冲突
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	store := &SQLiteStore{db: db}
	if err := store.initDatabase(); err != nil {
		_ = db.Close()
		return nil, err
	}

	return store, nil
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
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
		if _, err := s.db.Exec(pragma); err != nil {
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
	`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("创建数据库初始表结构失败: %w", err)
	}

	repairs := []string{
		"UPDATE characters SET immortal_crystals = 2147483647 WHERE immortal_crystals > 2147483647;",
		"UPDATE characters SET immortal_crystals = 0 WHERE immortal_crystals < 0;",
		"UPDATE characters SET silver_coins = 0 WHERE silver_coins < 0;",
		"UPDATE characters SET reserve_coins = 0 WHERE reserve_coins < 0;",
	}
	for _, stmt := range repairs {
		if _, err := s.db.Exec(stmt); err != nil {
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
	res, err := s.db.Exec(query, username, hash, salt, now, now)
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
	err := s.db.QueryRow(query, accountID).Scan(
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
	err := s.db.QueryRow(query, strings.TrimSpace(username)).Scan(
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
	res, err := s.db.Exec(query, status, accountID)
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
	res, err := s.db.Exec(query, hashed, accountID)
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
	_, err := s.db.Exec(query, time.Now().UnixMilli(), accountID)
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
	rows, err := s.db.Query(query, accountID)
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
	err := s.db.QueryRow(query, charID).Scan(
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

func (s *SQLiteStore) GetCharacterByName(name string) (*CharacterRecord, error) {
	query := `
	SELECT char_id, account_id, slot_index, name, sect_id, sect_code, race_code, gender,
	       level, sprite_id, map_id, x, y, hp, mp, sp, silver_coins, reserve_coins,
	       immortal_crystals, reincarnation, status, revision, data, created_at, updated_at
	FROM characters
	WHERE name = ? COLLATE NOCASE
	`
	var r CharacterRecord
	err := s.db.QueryRow(query, strings.TrimSpace(name)).Scan(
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
	res, err := s.db.Exec(query,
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
	if s == nil || s.db == nil {
		return ErrNotFound
	}
	now := time.Now().UnixMilli()
	query := `
	UPDATE characters SET
		level = ?, sprite_id = ?, map_id = ?, x = ?, y = ?,
		hp = ?, mp = ?, sp = ?, silver_coins = ?, reserve_coins = ?,
		immortal_crystals = ?, reincarnation = ?, status = ?,
		revision = revision + 1, data = ?, updated_at = ?
	WHERE char_id = ? AND revision = ?
	`
	res, err := s.db.Exec(query,
		rec.Level, rec.SpriteID, rec.MapID, rec.X, rec.Y,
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
		_ = s.db.QueryRow(`SELECT 1 FROM characters WHERE char_id = ?`, rec.CharID).Scan(&exists)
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
	res, err := s.db.Exec(query, charID, accountID)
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

	tx, err := s.db.BeginTx(context.Background(), nil)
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
	rows, err := s.db.Query(query, charID)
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
