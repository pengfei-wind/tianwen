package admin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const (
	RoleReadOnly   = "readonly"
	RoleOperator   = "operator"
	RoleSuperAdmin = "superadmin"

	defaultAuditPageSize = 30
	maxAuditPageSize     = 200
)

var (
	ErrAdminNotFound      = errors.New("admin: 管理员账号不存在")
	ErrAdminExists        = errors.New("admin: 管理员用户名已存在")
	ErrInvalidRole        = errors.New("admin: 无效的管理员角色")
	ErrInvalidUsername    = errors.New("admin: 管理员用户名须为 3-32 位字母、数字或 . _ - 字符")
	ErrInvalidCredentials = errors.New("admin: 用户名、密码或验证码错误")
	ErrAdminDisabled      = errors.New("admin: 管理员账号已禁用")
	ErrAdminLocked        = errors.New("admin: 登录失败次数过多，账号已临时锁定")
	ErrTOTPRequired       = errors.New("admin: 该账号已启用双因素认证，请输入 6 位动态验证码")
	ErrInvalidTOTP        = errors.New("admin: 动态验证码无效或已被使用")
	ErrSessionInvalid     = errors.New("admin: 会话无效或已过期")
	ErrSessionMismatch    = errors.New("admin: 会话客户端环境变更，请重新登录")
	ErrNotInitialized     = errors.New("admin: 尚未初始化管理员账号")
)

// AdminUser 管理员账号记录
type AdminUser struct {
	AdminID        int64  `json:"admin_id"`
	Username       string `json:"username"`
	PasswordHash   string `json:"-"`
	Role           string `json:"role"`
	TOTPSecret     string `json:"-"`
	TOTPEnabled    bool   `json:"totp_enabled"`
	TOTPLastStep   int64  `json:"-"`
	FailedAttempts int    `json:"failed_attempts"`
	LockedUntil    int64  `json:"locked_until"`
	Disabled       bool   `json:"disabled"`
	CreatedAt      int64  `json:"created_at"`
	UpdatedAt      int64  `json:"updated_at"`
	LastLoginAt    int64  `json:"last_login_at"`
	LastLoginIP    string `json:"last_login_ip"`
}

// AdminSession 服务端会话记录（仅存令牌 SHA-256 哈希）
type AdminSession struct {
	SessionID     int64  `json:"session_id"`
	TokenHash     string `json:"-"`
	AdminID       int64  `json:"admin_id"`
	CSRFToken     string `json:"csrf_token"`
	ClientIP      string `json:"client_ip"`
	UserAgentHash string `json:"-"`
	CreatedAt     int64  `json:"created_at"`
	LastSeenAt    int64  `json:"last_seen_at"`
	ExpiresAt     int64  `json:"expires_at"`
	Revoked       bool   `json:"revoked"`
}

// CreatedSession 创建会话返回结果，RawToken 仅在签发 Cookie 时返回一次
type CreatedSession struct {
	Session  *AdminSession
	RawToken string
}

// AuthPrincipal 已通过认证的请求主体信息
type AuthPrincipal struct {
	Admin   *AdminUser
	Session *AdminSession
}

// AuditLogRecord 审计日志记录
type AuditLogRecord struct {
	LogID         int64  `json:"log_id"`
	AdminID       int64  `json:"admin_id"`
	AdminUsername string `json:"admin_username"`
	ClientIP      string `json:"client_ip"`
	Action        string `json:"action"`
	TargetType    string `json:"target_type"`
	TargetID      string `json:"target_id"`
	DetailJSON    string `json:"detail_json"`
	PrevHash      string `json:"prev_hash"`
	EntryHash     string `json:"entry_hash"`
	CreatedAt     int64  `json:"created_at"`
}

// AuditEntry 写入审计链的输入参数
type AuditEntry struct {
	AdminID       int64
	AdminUsername string
	ClientIP      string
	Action        string
	TargetType    string
	TargetID      string
	Detail        any
}

// AuditLogFilter 审计日志分页查询过滤条件
type AuditLogFilter struct {
	Action        string
	AdminUsername string
	Page          int
	PageSize      int
}

// AuthStore 管理后台独立认证、会话与审计日志存储
type AuthStore struct {
	db  *sql.DB
	dsn string
	mu  sync.Mutex
}

// IsValidRole 判断角色名称是否合法
func IsValidRole(role string) bool {
	return RoleLevel(role) > 0
}

// RoleLevel 返回角色权限等级，数值越大权限越高
func RoleLevel(role string) int {
	switch role {
	case RoleReadOnly:
		return 1
	case RoleOperator:
		return 2
	case RoleSuperAdmin:
		return 3
	default:
		return 0
	}
}

// HasRole 判断用户角色是否满足最低权限要求
func HasRole(userRole, minRole string) bool {
	minLevel := RoleLevel(minRole)
	if minLevel == 0 {
		return false
	}
	return RoleLevel(userRole) >= minLevel
}

// ValidateAdminUsername 校验并规范化管理员用户名
func ValidateAdminUsername(username string) (string, error) {
	trimmed := strings.TrimSpace(username)
	if len(trimmed) < 3 || len(trimmed) > 32 {
		return "", ErrInvalidUsername
	}
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		valid := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '.' || c == '_' || c == '-'
		if !valid {
			return "", ErrInvalidUsername
		}
	}
	return trimmed, nil
}

func isMemoryDSN(dsn string) bool {
	trimmed := strings.TrimSpace(dsn)
	return trimmed == ":memory:" || strings.Contains(trimmed, "mode=memory")
}

// OpenAuthStore 打开并初始化独立的后台认证与审计 SQLite 数据库
func OpenAuthStore(dsn string) (*AuthStore, error) {
	isMemory := isMemoryDSN(dsn)
	if !isMemory {
		dir := filepath.Dir(dsn)
		if dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0700); err != nil {
				return nil, fmt.Errorf("创建后台数据库目录失败: %w", err)
			}
		}
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开后台管理库失败: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	store := &AuthStore{
		db:  db,
		dsn: dsn,
	}
	if err := store.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}

	if !isMemory {
		_ = os.Chmod(dsn, 0600)
	}
	return store, nil
}

// Close 关闭后台管理数据库连接
func (s *AuthStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *AuthStore) initSchema() error {
	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA foreign_keys = ON;",
	}
	for _, stmt := range pragmas {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("执行管理库 PRAGMA (%s) 失败: %w", stmt, err)
		}
	}

	schema := `
	CREATE TABLE IF NOT EXISTS admin_users (
		admin_id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE COLLATE NOCASE,
		password_hash TEXT NOT NULL,
		role TEXT NOT NULL CHECK(role IN ('readonly', 'operator', 'superadmin')),
		totp_secret TEXT NOT NULL DEFAULT '',
		totp_enabled INTEGER NOT NULL DEFAULT 0,
		totp_last_step INTEGER NOT NULL DEFAULT -1,
		failed_attempts INTEGER NOT NULL DEFAULT 0,
		locked_until INTEGER NOT NULL DEFAULT 0,
		disabled INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		last_login_at INTEGER NOT NULL DEFAULT 0,
		last_login_ip TEXT NOT NULL DEFAULT ''
	);

	CREATE TABLE IF NOT EXISTS admin_sessions (
		session_id INTEGER PRIMARY KEY AUTOINCREMENT,
		token_hash TEXT NOT NULL UNIQUE,
		admin_id INTEGER NOT NULL,
		csrf_token TEXT NOT NULL,
		client_ip TEXT NOT NULL DEFAULT '',
		user_agent_hash TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		last_seen_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL,
		revoked INTEGER NOT NULL DEFAULT 0,
		FOREIGN KEY(admin_id) REFERENCES admin_users(admin_id) ON DELETE CASCADE
	);

	CREATE INDEX IF NOT EXISTS idx_admin_sessions_admin ON admin_sessions(admin_id);
	CREATE INDEX IF NOT EXISTS idx_admin_sessions_expires ON admin_sessions(expires_at);

	CREATE TABLE IF NOT EXISTS admin_audit_logs (
		log_id INTEGER PRIMARY KEY AUTOINCREMENT,
		admin_id INTEGER NOT NULL DEFAULT 0,
		admin_username TEXT NOT NULL DEFAULT '',
		client_ip TEXT NOT NULL DEFAULT '',
		action TEXT NOT NULL,
		target_type TEXT NOT NULL DEFAULT '',
		target_id TEXT NOT NULL DEFAULT '',
		detail_json TEXT NOT NULL DEFAULT '{}',
		prev_hash TEXT NOT NULL,
		entry_hash TEXT NOT NULL,
		created_at INTEGER NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_admin_audit_created ON admin_audit_logs(created_at DESC, log_id DESC);
	CREATE INDEX IF NOT EXISTS idx_admin_audit_action ON admin_audit_logs(action);
	CREATE INDEX IF NOT EXISTS idx_admin_audit_user ON admin_audit_logs(admin_username);
	`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("初始化后台管理库表结构失败: %w", err)
	}
	return nil
}

const adminUserColumns = `
	admin_id, username, password_hash, role, totp_secret, totp_enabled, totp_last_step,
	failed_attempts, locked_until, disabled, created_at, updated_at, last_login_at, last_login_ip
`

func scanAdminUser(scanner interface{ Scan(dest ...any) error }) (*AdminUser, error) {
	var u AdminUser
	var totpEnabled int
	var disabled int
	if err := scanner.Scan(
		&u.AdminID,
		&u.Username,
		&u.PasswordHash,
		&u.Role,
		&u.TOTPSecret,
		&totpEnabled,
		&u.TOTPLastStep,
		&u.FailedAttempts,
		&u.LockedUntil,
		&disabled,
		&u.CreatedAt,
		&u.UpdatedAt,
		&u.LastLoginAt,
		&u.LastLoginIP,
	); err != nil {
		return nil, err
	}
	u.TOTPEnabled = totpEnabled != 0
	u.Disabled = disabled != 0
	return &u, nil
}

// GetAdminCount 返回当前已创建的管理员总数
func (s *AuthStore) GetAdminCount() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var count int
	if err := s.db.QueryRow(`SELECT COUNT(1) FROM admin_users`).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

// HasAnyAdmin 判断是否已存在管理员账号
func (s *AuthStore) HasAnyAdmin() (bool, error) {
	count, err := s.GetAdminCount()
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// CreateAdmin 创建管理员账号
func (s *AuthStore) CreateAdmin(username, password, role string) (*AdminUser, error) {
	cleanName, err := ValidateAdminUsername(username)
	if err != nil {
		return nil, err
	}
	if !IsValidRole(role) {
		return nil, ErrInvalidRole
	}
	if err := ValidatePasswordPolicy(password); err != nil {
		return nil, err
	}

	hash, err := HashAdminPassword(password)
	if err != nil {
		return nil, err
	}
	now := time.Now().UnixMilli()

	s.mu.Lock()
	defer s.mu.Unlock()

	res, err := s.db.Exec(`
		INSERT INTO admin_users (
			username, password_hash, role, totp_secret, totp_enabled, totp_last_step,
			failed_attempts, locked_until, disabled, created_at, updated_at, last_login_at, last_login_ip
		) VALUES (?, ?, ?, '', 0, -1, 0, 0, 0, ?, ?, 0, '')`,
		cleanName, hash, role, now, now,
	)
	if err != nil {
		if strings.Contains(err.Error(), "admin_users.username") || strings.Contains(err.Error(), "UNIQUE") {
			return nil, ErrAdminExists
		}
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	return &AdminUser{
		AdminID:      id,
		Username:     cleanName,
		PasswordHash: hash,
		Role:         role,
		TOTPLastStep: -1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}, nil
}

// GetAdminByID 按管理员 ID 查询账号记录
func (s *AuthStore) GetAdminByID(adminID int64) (*AdminUser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, err := scanAdminUser(s.db.QueryRow(`SELECT `+adminUserColumns+` FROM admin_users WHERE admin_id = ?`, adminID))
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrAdminNotFound
		}
		return nil, err
	}
	return u, nil
}

// GetAdminByUsername 按用户名（不区分大小写）查询管理员账号
func (s *AuthStore) GetAdminByUsername(username string) (*AdminUser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.getAdminByUsernameLocked(username)
}

func (s *AuthStore) getAdminByUsernameLocked(username string) (*AdminUser, error) {
	u, err := scanAdminUser(s.db.QueryRow(
		`SELECT `+adminUserColumns+` FROM admin_users WHERE username = ? COLLATE NOCASE`,
		strings.TrimSpace(username),
	))
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrAdminNotFound
		}
		return nil, err
	}
	return u, nil
}

// ListAdmins 查询所有管理员账号列表
func (s *AuthStore) ListAdmins() ([]*AdminUser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`SELECT ` + adminUserColumns + ` FROM admin_users ORDER BY admin_id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]*AdminUser, 0)
	for rows.Next() {
		u, err := scanAdminUser(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, u)
	}
	return list, rows.Err()
}

// ResetAdminPassword 重置管理员密码并吊销其全部会话
func (s *AuthStore) ResetAdminPassword(username, newPassword string) error {
	if err := ValidatePasswordPolicy(newPassword); err != nil {
		return err
	}
	hash, err := HashAdminPassword(newPassword)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	admin, err := s.getAdminByUsernameLocked(username)
	if err != nil {
		return err
	}

	now := time.Now().UnixMilli()
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(
		`UPDATE admin_users SET password_hash = ?, failed_attempts = 0, locked_until = 0, updated_at = ? WHERE admin_id = ?`,
		hash, now, admin.AdminID,
	); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE admin_sessions SET revoked = 1 WHERE admin_id = ?`, admin.AdminID); err != nil {
		return err
	}
	return tx.Commit()
}

// ChangeAdminPassword 校验当前密码后更新为新密码，并吊销除 keepSessionID 外的其他活跃会话
func (s *AuthStore) ChangeAdminPassword(adminID int64, currentPassword, newPassword string, keepSessionID int64) error {
	if err := ValidatePasswordPolicy(newPassword); err != nil {
		return err
	}

	s.mu.Lock()
	admin, err := scanAdminUser(s.db.QueryRow(`SELECT `+adminUserColumns+` FROM admin_users WHERE admin_id = ?`, adminID))
	s.mu.Unlock()
	if err != nil {
		if err == sql.ErrNoRows {
			return ErrAdminNotFound
		}
		return err
	}

	if !VerifyAdminPassword(currentPassword, admin.PasswordHash) {
		return ErrInvalidCredentials
	}

	hash, err := HashAdminPassword(newPassword)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(
		`UPDATE admin_users SET password_hash = ?, updated_at = ? WHERE admin_id = ?`,
		hash, now, adminID,
	); err != nil {
		return err
	}
	if keepSessionID > 0 {
		if _, err := tx.Exec(`UPDATE admin_sessions SET revoked = 1 WHERE admin_id = ? AND session_id <> ?`, adminID, keepSessionID); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(`UPDATE admin_sessions SET revoked = 1 WHERE admin_id = ?`, adminID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetAdminDisabled 禁用或重新启用指定管理员，禁用时立即吊销其全部会话
func (s *AuthStore) SetAdminDisabled(username string, disabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	admin, err := s.getAdminByUsernameLocked(username)
	if err != nil {
		return err
	}

	now := time.Now().UnixMilli()
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	disabledInt := 0
	if disabled {
		disabledInt = 1
	}
	if _, err := tx.Exec(
		`UPDATE admin_users SET disabled = ?, updated_at = ? WHERE admin_id = ?`,
		disabledInt, now, admin.AdminID,
	); err != nil {
		return err
	}
	if disabled {
		if _, err := tx.Exec(`UPDATE admin_sessions SET revoked = 1 WHERE admin_id = ?`, admin.AdminID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UnlockAdmin 清除管理员的失败计数与锁定状态
func (s *AuthStore) UnlockAdmin(username string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	res, err := s.db.Exec(
		`UPDATE admin_users SET failed_attempts = 0, locked_until = 0, updated_at = ? WHERE username = ? COLLATE NOCASE`,
		time.Now().UnixMilli(), strings.TrimSpace(username),
	)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return ErrAdminNotFound
	}
	return nil
}

// SetupAdminTOTP 为管理员生成并启用新的 TOTP 密钥，返回 Base32 密钥与 otpauth URI
func (s *AuthStore) SetupAdminTOTP(username, issuer string) (string, string, error) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		return "", "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	admin, err := s.getAdminByUsernameLocked(username)
	if err != nil {
		return "", "", err
	}

	now := time.Now().UnixMilli()
	if _, err := s.db.Exec(
		`UPDATE admin_users SET totp_secret = ?, totp_enabled = 1, totp_last_step = -1, updated_at = ? WHERE admin_id = ?`,
		secret, now, admin.AdminID,
	); err != nil {
		return "", "", err
	}
	uri := BuildTOTPAuthURI(issuer, admin.Username, secret)
	return secret, uri, nil
}

// DisableAdminTOTP 关闭并清除指定管理员的 TOTP 双因素认证配置
func (s *AuthStore) DisableAdminTOTP(username string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	res, err := s.db.Exec(
		`UPDATE admin_users SET totp_secret = '', totp_enabled = 0, totp_last_step = -1, updated_at = ? WHERE username = ? COLLATE NOCASE`,
		time.Now().UnixMilli(), strings.TrimSpace(username),
	)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return ErrAdminNotFound
	}
	return nil
}

// AuthenticateAdmin 校验管理员密码与可选 TOTP，并处理失败锁定
func (s *AuthStore) AuthenticateAdmin(
	username string,
	password string,
	totpCode string,
	clientIP string,
	maxFailedAttempts int,
	lockDuration time.Duration,
) (*AdminUser, error) {
	if maxFailedAttempts <= 0 {
		maxFailedAttempts = DefaultMaxFailedAttempts
	}
	if lockDuration <= 0 {
		lockDuration = DefaultAccountLockDuration
	}

	s.mu.Lock()
	admin, err := s.getAdminByUsernameLocked(username)
	s.mu.Unlock()

	if err != nil {
		if errors.Is(err, ErrAdminNotFound) {
			DummyVerifyAdminPassword(password)
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	if admin.Disabled {
		if !VerifyAdminPassword(password, admin.PasswordHash) {
			return nil, ErrInvalidCredentials
		}
		return nil, ErrAdminDisabled
	}

	now := time.Now().UnixMilli()
	if admin.LockedUntil > now {
		return nil, ErrAdminLocked
	}

	if !VerifyAdminPassword(password, admin.PasswordHash) {
		locked, recErr := s.recordAuthFailure(admin.AdminID, maxFailedAttempts, lockDuration)
		if recErr != nil {
			return nil, recErr
		}
		if locked {
			return nil, ErrAdminLocked
		}
		return nil, ErrInvalidCredentials
	}

	if admin.TOTPEnabled {
		trimmedCode := strings.TrimSpace(totpCode)
		if trimmedCode == "" {
			return nil, ErrTOTPRequired
		}

		s.mu.Lock()
		defer s.mu.Unlock()

		latest, err := scanAdminUser(s.db.QueryRow(`SELECT `+adminUserColumns+` FROM admin_users WHERE admin_id = ?`, admin.AdminID))
		if err != nil {
			return nil, err
		}
		now = time.Now().UnixMilli()
		if latest.Disabled {
			return nil, ErrAdminDisabled
		}
		if latest.LockedUntil > now {
			return nil, ErrAdminLocked
		}

		matchedStep, ok := VerifyTOTPCode(latest.TOTPSecret, trimmedCode, time.Now(), latest.TOTPLastStep)
		if !ok {
			locked, recErr := s.recordAuthFailureLocked(latest, maxFailedAttempts, lockDuration, now)
			if recErr != nil {
				return nil, recErr
			}
			if locked {
				return nil, ErrAdminLocked
			}
			return nil, ErrInvalidTOTP
		}

		res, err := s.db.Exec(`
			UPDATE admin_users
			SET totp_last_step = ?, failed_attempts = 0, locked_until = 0,
				last_login_at = ?, last_login_ip = ?, updated_at = ?
			WHERE admin_id = ? AND totp_last_step < ?`,
			matchedStep, now, clientIP, now, latest.AdminID, matchedStep,
		)
		if err != nil {
			return nil, err
		}
		aff, err := res.RowsAffected()
		if err != nil {
			return nil, err
		}
		if aff == 0 {
			return nil, ErrInvalidTOTP
		}

		latest.TOTPLastStep = matchedStep
		latest.FailedAttempts = 0
		latest.LockedUntil = 0
		latest.LastLoginAt = now
		latest.LastLoginIP = clientIP
		latest.UpdatedAt = now
		return latest, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now = time.Now().UnixMilli()
	if _, err := s.db.Exec(`
		UPDATE admin_users
		SET failed_attempts = 0, locked_until = 0, last_login_at = ?, last_login_ip = ?, updated_at = ?
		WHERE admin_id = ?`,
		now, clientIP, now, admin.AdminID,
	); err != nil {
		return nil, err
	}

	admin.FailedAttempts = 0
	admin.LockedUntil = 0
	admin.LastLoginAt = now
	admin.LastLoginIP = clientIP
	admin.UpdatedAt = now
	return admin, nil
}

func (s *AuthStore) recordAuthFailure(adminID int64, maxFailedAttempts int, lockDuration time.Duration) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	latest, err := scanAdminUser(s.db.QueryRow(`SELECT `+adminUserColumns+` FROM admin_users WHERE admin_id = ?`, adminID))
	if err != nil {
		return false, err
	}
	return s.recordAuthFailureLocked(latest, maxFailedAttempts, lockDuration, time.Now().UnixMilli())
}

func (s *AuthStore) recordAuthFailureLocked(admin *AdminUser, maxFailedAttempts int, lockDuration time.Duration, now int64) (bool, error) {
	attempts := admin.FailedAttempts
	if admin.LockedUntil > 0 && admin.LockedUntil <= now {
		attempts = 0
	}
	attempts++

	var lockedUntil int64
	locked := false
	if attempts >= maxFailedAttempts {
		lockedUntil = now + lockDuration.Milliseconds()
		locked = true
	}

	if _, err := s.db.Exec(
		`UPDATE admin_users SET failed_attempts = ?, locked_until = ?, updated_at = ? WHERE admin_id = ?`,
		attempts, lockedUntil, now, admin.AdminID,
	); err != nil {
		return false, err
	}
	return locked, nil
}

// CreateSession 创建服务端不透明会话，仅将随机令牌的 SHA-256 哈希写入数据库
func (s *AuthStore) CreateSession(adminID int64, clientIP, userAgent string, absTTL time.Duration) (*CreatedSession, error) {
	if absTTL <= 0 {
		absTTL = DefaultSessionAbsoluteTTL
	}

	rawToken, err := GenerateRandomToken(32)
	if err != nil {
		return nil, err
	}
	csrfToken, err := GenerateRandomToken(32)
	if err != nil {
		return nil, err
	}

	tokenHash := SHA256Hex(rawToken)
	uaHash := SHA256Hex(userAgent)
	now := time.Now().UnixMilli()
	expiresAt := now + absTTL.Milliseconds()

	s.mu.Lock()
	defer s.mu.Unlock()

	_, _ = s.db.Exec(`DELETE FROM admin_sessions WHERE expires_at < ?`, now)

	res, err := s.db.Exec(`
		INSERT INTO admin_sessions (
			token_hash, admin_id, csrf_token, client_ip, user_agent_hash,
			created_at, last_seen_at, expires_at, revoked
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0)`,
		tokenHash, adminID, csrfToken, clientIP, uaHash, now, now, expiresAt,
	)
	if err != nil {
		return nil, err
	}
	sessionID, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	sess := &AdminSession{
		SessionID:     sessionID,
		TokenHash:     tokenHash,
		AdminID:       adminID,
		CSRFToken:     csrfToken,
		ClientIP:      clientIP,
		UserAgentHash: uaHash,
		CreatedAt:     now,
		LastSeenAt:    now,
		ExpiresAt:     expiresAt,
		Revoked:       false,
	}
	return &CreatedSession{
		Session:  sess,
		RawToken: rawToken,
	}, nil
}

// ValidateSession 校验不透明令牌、绝对过期、空闲过期以及客户端 IP/UA 绑定关系
func (s *AuthStore) ValidateSession(rawToken, clientIP, userAgent string, bindIP bool, idleTTL time.Duration) (*AuthPrincipal, error) {
	if strings.TrimSpace(rawToken) == "" {
		return nil, ErrSessionInvalid
	}

	tokenHash := SHA256Hex(rawToken)
	uaHash := SHA256Hex(userAgent)
	now := time.Now().UnixMilli()

	s.mu.Lock()
	defer s.mu.Unlock()

	query := `
	SELECT
		s.session_id, s.token_hash, s.admin_id, s.csrf_token, s.client_ip, s.user_agent_hash,
		s.created_at, s.last_seen_at, s.expires_at, s.revoked,
		u.admin_id, u.username, u.password_hash, u.role, u.totp_secret, u.totp_enabled, u.totp_last_step,
		u.failed_attempts, u.locked_until, u.disabled, u.created_at, u.updated_at, u.last_login_at, u.last_login_ip
	FROM admin_sessions s
	INNER JOIN admin_users u ON u.admin_id = s.admin_id
	WHERE s.token_hash = ?
	`
	var sess AdminSession
	var admin AdminUser
	var revokedInt, totpEnabledInt, disabledInt int

	err := s.db.QueryRow(query, tokenHash).Scan(
		&sess.SessionID, &sess.TokenHash, &sess.AdminID, &sess.CSRFToken, &sess.ClientIP, &sess.UserAgentHash,
		&sess.CreatedAt, &sess.LastSeenAt, &sess.ExpiresAt, &revokedInt,
		&admin.AdminID, &admin.Username, &admin.PasswordHash, &admin.Role, &admin.TOTPSecret, &totpEnabledInt, &admin.TOTPLastStep,
		&admin.FailedAttempts, &admin.LockedUntil, &disabledInt, &admin.CreatedAt, &admin.UpdatedAt, &admin.LastLoginAt, &admin.LastLoginIP,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrSessionInvalid
		}
		return nil, err
	}

	sess.Revoked = revokedInt != 0
	admin.TOTPEnabled = totpEnabledInt != 0
	admin.Disabled = disabledInt != 0

	if sess.Revoked || admin.Disabled {
		return nil, ErrSessionInvalid
	}
	if now > sess.ExpiresAt {
		_, _ = s.db.Exec(`UPDATE admin_sessions SET revoked = 1 WHERE session_id = ?`, sess.SessionID)
		return nil, ErrSessionInvalid
	}
	if idleTTL > 0 && now-sess.LastSeenAt > idleTTL.Milliseconds() {
		_, _ = s.db.Exec(`UPDATE admin_sessions SET revoked = 1 WHERE session_id = ?`, sess.SessionID)
		return nil, ErrSessionInvalid
	}
	if bindIP && sess.ClientIP != clientIP {
		return nil, ErrSessionMismatch
	}
	if !ConstantTimeEqualString(sess.UserAgentHash, uaHash) {
		return nil, ErrSessionMismatch
	}

	if _, err := s.db.Exec(`UPDATE admin_sessions SET last_seen_at = ? WHERE session_id = ?`, now, sess.SessionID); err != nil {
		return nil, err
	}
	sess.LastSeenAt = now

	return &AuthPrincipal{
		Admin:   &admin,
		Session: &sess,
	}, nil
}

// RevokeSessionByToken 按明文令牌吊销单个会话
func (s *AuthStore) RevokeSessionByToken(rawToken string) error {
	if strings.TrimSpace(rawToken) == "" {
		return nil
	}
	tokenHash := SHA256Hex(rawToken)

	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(`UPDATE admin_sessions SET revoked = 1 WHERE token_hash = ?`, tokenHash)
	return err
}

// RevokeAllAdminSessions 吊销指定管理员的全部会话
func (s *AuthStore) RevokeAllAdminSessions(adminID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(`UPDATE admin_sessions SET revoked = 1 WHERE admin_id = ?`, adminID)
	return err
}

// PruneExpiredSessions 清理已过期或已吊销的历史会话记录
func (s *AuthStore) PruneExpiredSessions() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	res, err := s.db.Exec(`DELETE FROM admin_sessions WHERE expires_at < ? OR revoked = 1`, time.Now().UnixMilli())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func marshalAuditDetail(detail any) (string, error) {
	if detail == nil {
		return "{}", nil
	}
	switch v := detail.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return "{}", nil
		}
		if json.Valid([]byte(trimmed)) {
			return trimmed, nil
		}
		raw, err := json.Marshal(trimmed)
		if err != nil {
			return "", err
		}
		return string(raw), nil
	case []byte:
		trimmed := strings.TrimSpace(string(v))
		if trimmed == "" {
			return "{}", nil
		}
		if json.Valid([]byte(trimmed)) {
			return trimmed, nil
		}
		raw, err := json.Marshal(trimmed)
		if err != nil {
			return "", err
		}
		return string(raw), nil
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		return string(raw), nil
	}
}

// RecordAudit 追加一条链式 SHA-256 审计日志
func (s *AuthStore) RecordAudit(entry AuditEntry) (*AuditLogRecord, error) {
	detailJSON, err := marshalAuditDetail(entry.Detail)
	if err != nil {
		return nil, fmt.Errorf("序列化审计详情失败: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	prevHash := AuditGenesisHash
	err = tx.QueryRow(`SELECT entry_hash FROM admin_audit_logs ORDER BY log_id DESC LIMIT 1`).Scan(&prevHash)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}

	now := time.Now().UnixMilli()
	entryHash := ComputeAuditEntryHash(
		prevHash,
		entry.AdminID,
		entry.AdminUsername,
		entry.ClientIP,
		entry.Action,
		entry.TargetType,
		entry.TargetID,
		detailJSON,
		now,
	)

	res, err := tx.Exec(`
		INSERT INTO admin_audit_logs (
			admin_id, admin_username, client_ip, action, target_type, target_id,
			detail_json, prev_hash, entry_hash, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		entry.AdminID,
		entry.AdminUsername,
		entry.ClientIP,
		entry.Action,
		entry.TargetType,
		entry.TargetID,
		detailJSON,
		prevHash,
		entryHash,
		now,
	)
	if err != nil {
		return nil, err
	}
	logID, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &AuditLogRecord{
		LogID:         logID,
		AdminID:       entry.AdminID,
		AdminUsername: entry.AdminUsername,
		ClientIP:      entry.ClientIP,
		Action:        entry.Action,
		TargetType:    entry.TargetType,
		TargetID:      entry.TargetID,
		DetailJSON:    detailJSON,
		PrevHash:      prevHash,
		EntryHash:     entryHash,
		CreatedAt:     now,
	}, nil
}

// VerifyAuditChain 逐条校验审计日志哈希链
func (s *AuthStore) VerifyAuditChain() (bool, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`
		SELECT log_id, admin_id, admin_username, client_ip, action, target_type, target_id,
		       detail_json, prev_hash, entry_hash, created_at
		FROM admin_audit_logs
		ORDER BY log_id ASC
	`)
	if err != nil {
		return false, "", err
	}
	defer rows.Close()

	expectedPrev := AuditGenesisHash
	for rows.Next() {
		var r AuditLogRecord
		if err := rows.Scan(
			&r.LogID,
			&r.AdminID,
			&r.AdminUsername,
			&r.ClientIP,
			&r.Action,
			&r.TargetType,
			&r.TargetID,
			&r.DetailJSON,
			&r.PrevHash,
			&r.EntryHash,
			&r.CreatedAt,
		); err != nil {
			return false, "", err
		}

		if r.PrevHash != expectedPrev {
			return false, fmt.Sprintf("审计记录 #%d 的前序哈希断裂", r.LogID), nil
		}

		computed := ComputeAuditEntryHash(
			r.PrevHash,
			r.AdminID,
			r.AdminUsername,
			r.ClientIP,
			r.Action,
			r.TargetType,
			r.TargetID,
			r.DetailJSON,
			r.CreatedAt,
		)
		if r.EntryHash != computed {
			return false, fmt.Sprintf("审计记录 #%d 的摘要校验失败，数据可能被篡改", r.LogID), nil
		}

		expectedPrev = r.EntryHash
	}
	if err := rows.Err(); err != nil {
		return false, "", err
	}
	return true, "", nil
}

func escapeAdminLike(raw string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + replacer.Replace(raw) + "%"
}

// ListAuditLogs 按操作类型与管理员名称分页查询审计日志
func (s *AuthStore) ListAuditLogs(filter AuditLogFilter) ([]*AuditLogRecord, int, error) {
	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = defaultAuditPageSize
	}
	if pageSize > maxAuditPageSize {
		pageSize = maxAuditPageSize
	}
	offset := (page - 1) * pageSize

	conds := make([]string, 0, 2)
	args := make([]any, 0, 4)

	if action := strings.TrimSpace(filter.Action); action != "" {
		conds = append(conds, `action LIKE ? ESCAPE '\'`)
		args = append(args, escapeAdminLike(action))
	}
	if username := strings.TrimSpace(filter.AdminUsername); username != "" {
		conds = append(conds, `admin_username LIKE ? ESCAPE '\' COLLATE NOCASE`)
		args = append(args, escapeAdminLike(username))
	}

	whereClause := ""
	if len(conds) > 0 {
		whereClause = " WHERE " + strings.Join(conds, " AND ")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var total int
	if err := s.db.QueryRow(`SELECT COUNT(1) FROM admin_audit_logs`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
		SELECT log_id, admin_id, admin_username, client_ip, action, target_type, target_id,
		       detail_json, prev_hash, entry_hash, created_at
		FROM admin_audit_logs` + whereClause + `
		ORDER BY log_id DESC
		LIMIT ? OFFSET ?
	`
	queryArgs := append(append([]any(nil), args...), pageSize, offset)
	rows, err := s.db.Query(query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	list := make([]*AuditLogRecord, 0)
	for rows.Next() {
		var r AuditLogRecord
		if err := rows.Scan(
			&r.LogID,
			&r.AdminID,
			&r.AdminUsername,
			&r.ClientIP,
			&r.Action,
			&r.TargetType,
			&r.TargetID,
			&r.DetailJSON,
			&r.PrevHash,
			&r.EntryHash,
			&r.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		list = append(list, &r)
	}
	return list, total, rows.Err()
}
