package admin

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"tw_wind/lib/app"
	"tw_wind/lib/storage"
)

const (
	defaultReadHeaderTimeout = 10 * time.Second
	defaultReadTimeout       = 30 * time.Second
	defaultWriteTimeout      = 60 * time.Second
	defaultIdleTimeout       = 120 * time.Second
	sessionPruneInterval     = 15 * time.Minute
)

// Server 后台 HTTP 服务
type Server struct {
	cfg              Config
	gameStore        *storage.SQLiteStore
	authStore        *AuthStore
	guard            *SecurityGuard
	handler          http.Handler
	bootstrapMu      sync.Mutex
	lastBootstrapErr error
}

type adminProfileDTO struct {
	AdminID     int64  `json:"admin_id"`
	Username    string `json:"username"`
	Role        string `json:"role"`
	TOTPEnabled bool   `json:"totp_enabled"`
	LastLoginAt int64  `json:"last_login_at"`
	LastLoginIP string `json:"last_login_ip"`
}

// NewServer 初始化后台路由与中间件
func NewServer(cfg Config, gameStore *storage.SQLiteStore, authStore *AuthStore) (*Server, error) {
	if gameStore == nil {
		return nil, errors.New("admin: 游戏数据库存储未初始化")
	}
	if authStore == nil {
		return nil, errors.New("admin: 管理后台认证存储未初始化")
	}

	guard, err := NewSecurityGuard(cfg, authStore)
	if err != nil {
		return nil, err
	}

	srv := &Server{
		cfg:       guard.Config(),
		gameStore: gameStore,
		authStore: authStore,
		guard:     guard,
	}
	srv.handler = srv.buildHandler()
	return srv, nil
}

// Config 返回规范化后的后台运行配置
func (s *Server) Config() Config {
	return s.cfg
}

// Guard 返回当前实例的安全中间件守卫
func (s *Server) Guard() *SecurityGuard {
	return s.guard
}

// Handler 返回完整挂载了安全响应头、IP 白名单、PathPrefix 与业务路由的根处理器
func (s *Server) Handler() http.Handler {
	return s.handler
}

// ListenAndServe 启动后台 HTTP/HTTPS 服务，并在上下文取消时优雅关闭
func (s *Server) ListenAndServe(ctx context.Context) error {
	httpSrv := &http.Server{
		Addr:              s.cfg.ListenAddr,
		Handler:           s.handler,
		ReadHeaderTimeout: defaultReadHeaderTimeout,
		ReadTimeout:       defaultReadTimeout,
		WriteTimeout:      defaultWriteTimeout,
		IdleTimeout:       defaultIdleTimeout,
	}

	pruneDone := make(chan struct{})
	go func() {
		defer close(pruneDone)
		ticker := time.NewTicker(sessionPruneInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = s.authStore.PruneExpiredSessions()
			}
		}
	}()

	errCh := make(chan error, 1)
	go func() {
		var serveErr error
		if s.cfg.IsTLSEnabled() {
			serveErr = httpSrv.ListenAndServeTLS(s.cfg.TLSCertFile, s.cfg.TLSKeyFile)
		} else {
			serveErr = httpSrv.ListenAndServe()
		}
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
		<-pruneDone
		return <-errCh
	}
}

func (s *Server) buildHandler() http.Handler {
	apiMux := http.NewServeMux()
	s.registerAPIRoutes(apiMux)

	webHandler := WebStaticHandler(s.cfg.PathPrefix)
	prefix := s.cfg.PathPrefix

	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqPath := r.URL.Path
		relPath := reqPath

		if prefix != "" {
			if reqPath == prefix {
				webHandler.ServeHTTP(w, r)
				return
			}
			if !strings.HasPrefix(reqPath, prefix+"/") {
				http.NotFound(w, r)
				return
			}
			relPath = strings.TrimPrefix(reqPath, prefix)
		}

		if relPath == "/api" || strings.HasPrefix(relPath, "/api/") {
			reqCopy := r
			if prefix != "" {
				clone := r.Clone(r.Context())
				clone.URL.Path = relPath
				if clone.URL.RawPath != "" && strings.HasPrefix(clone.URL.RawPath, prefix) {
					clone.URL.RawPath = strings.TrimPrefix(clone.URL.RawPath, prefix)
				}
				reqCopy = clone
			}
			apiMux.ServeHTTP(w, reqCopy)
			return
		}

		webHandler.ServeHTTP(w, r)
	})

	return s.guard.Wrap(root)
}

func (s *Server) registerAPIRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/auth/status", s.handleAuthStatus)
	mux.Handle("POST /api/auth/login", s.guard.RequireSameOrigin(s.guard.RateLimitLogin(http.HandlerFunc(s.handleLogin))))
	mux.Handle("POST /api/auth/logout", s.guard.Protect(RoleReadOnly, s.handleLogout))
	mux.Handle("GET /api/auth/me", s.guard.Protect(RoleReadOnly, s.handleAuthMe))
	mux.Handle("POST /api/auth/change-password", s.guard.Protect(RoleReadOnly, s.handleChangePassword))

	mux.Handle("GET /api/dashboard", s.guard.Protect(RoleReadOnly, s.handleDashboard))
	mux.Handle("POST /api/system/backup", s.guard.Protect(RoleSuperAdmin, s.handleSystemBackup))
	mux.Handle("GET /api/audit-logs", s.guard.Protect(RoleReadOnly, s.handleListAuditLogs))
	mux.Handle("GET /api/catalog/items", s.guard.Protect(RoleReadOnly, s.handleCatalogItems))
	mux.Handle("GET /api/catalog/equipment/{id}", s.guard.Protect(RoleReadOnly, s.handleCatalogEquipmentMeta))
	mux.Handle("GET /api/catalog/feathers", s.guard.Protect(RoleReadOnly, s.handleCatalogFeathers))
	mux.Handle("GET /api/catalog/fabaos", s.guard.Protect(RoleReadOnly, s.handleCatalogFabaos))
	mux.Handle("GET /api/catalog/gems", s.guard.Protect(RoleReadOnly, s.handleCatalogGems))
	mux.Handle("GET /api/catalog/souls", s.guard.Protect(RoleReadOnly, s.handleCatalogSouls))

	s.registerGameRoutes(mux)
}

func toAdminProfile(u *AdminUser) adminProfileDTO {
	if u == nil {
		return adminProfileDTO{}
	}
	return adminProfileDTO{
		AdminID:     u.AdminID,
		Username:    u.Username,
		Role:        u.Role,
		TOTPEnabled: u.TOTPEnabled,
		LastLoginAt: u.LastLoginAt,
		LastLoginIP: u.LastLoginIP,
	}
}

func (s *Server) decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := DecodeJSONBody(r, dst); err != nil {
		if IsMaxBytesError(err) {
			WriteError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "请求体大小超过 1MiB 限制")
			return false
		}
		WriteError(w, http.StatusBadRequest, "invalid_json", "请求体不是有效的 JSON 格式")
		return false
	}
	return true
}

func (s *Server) recordAudit(r *http.Request, action, targetType, targetID string, detail any) {
	entry := AuditEntry{
		ClientIP:   ClientIPFromContext(r.Context()),
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
		Detail:     detail,
	}
	if admin, ok := AdminFromContext(r.Context()); ok && admin != nil {
		entry.AdminID = admin.AdminID
		entry.AdminUsername = admin.Username
	}
	if _, err := s.authStore.RecordAudit(entry); err != nil {
		log.Printf("[admin] 写入审计日志失败 action=%s err=%v", action, err)
	}
}

func (s *Server) recordAnonymousAudit(r *http.Request, username, action, targetType, targetID string, detail any) {
	entry := AuditEntry{
		AdminUsername: strings.TrimSpace(username),
		ClientIP:      ClientIPFromContext(r.Context()),
		Action:        action,
		TargetType:    targetType,
		TargetID:      targetID,
		Detail:        detail,
	}
	if _, err := s.authStore.RecordAudit(entry); err != nil {
		log.Printf("[admin] 写入审计日志失败 action=%s err=%v", action, err)
	}
}

func (s *Server) syncBootstrapINI() error {
	if s == nil || s.cfg.BootstrapINIPath == "" {
		return nil
	}
	s.bootstrapMu.Lock()
	defer s.bootstrapMu.Unlock()

	changed, err := ApplyBootstrapINI(s.cfg.BootstrapINIPath, s.authStore)
	s.lastBootstrapErr = err
	if err != nil {
		log.Printf("[admin] 处理管理员引导配置文件失败: %v", err)
		return err
	}
	if changed {
		log.Printf("[admin] 已通过引导配置文件应用管理员变更并擦除明文密码")
	}
	return nil
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	_ = s.syncBootstrapINI()
	initialized, err := s.authStore.HasAnyAdmin()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "auth_status_error", "查询后台初始化状态失败")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"initialized":         initialized,
		"access_key_required": s.cfg.AccessKeyEnabled(),
		"path_prefix":         s.cfg.PathPrefix,
	})
}

type loginRequest struct {
	Username  string `json:"username"`
	Password  string `json:"password"`
	TOTPCode  string `json:"totp_code"`
	AccessKey string `json:"access_key"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	bootstrapErr := s.syncBootstrapINI()
	initialized, err := s.authStore.HasAnyAdmin()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "auth_status_error", "读取管理员初始化状态失败")
		return
	}
	if !initialized {
		if errors.Is(bootstrapErr, ErrWeakPassword) {
			WriteError(w, http.StatusForbidden, "not_initialized", "密码强度不足，至少 12 位且含大小写、数字、符号中的 3 类")
			return
		}
		WriteError(w, http.StatusForbidden, "not_initialized", "尚未初始化管理员账号")
		return
	}

	var req loginRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}

	if !s.guard.VerifyRequestAccessKey(r, req.AccessKey) {
		s.recordAnonymousAudit(r, req.Username, "auth.login_denied", "admin", "", map[string]any{
			"reason": "invalid_access_key",
		})
		WriteError(w, http.StatusForbidden, "invalid_access_key", "部署前置访问密钥不正确")
		return
	}

	username := strings.TrimSpace(req.Username)
	if username == "" || req.Password == "" {
		WriteError(w, http.StatusBadRequest, "invalid_input", "请输入管理员用户名和密码")
		return
	}

	clientIP := ClientIPFromContext(r.Context())
	admin, err := s.authStore.AuthenticateAdmin(
		username,
		req.Password,
		req.TOTPCode,
		clientIP,
		s.cfg.MaxFailedAttempts,
		s.cfg.AccountLockDuration,
	)
	if err != nil {
		switch {
		case errors.Is(err, ErrAdminLocked):
			s.recordAnonymousAudit(r, username, "auth.login_locked", "admin", username, map[string]any{
				"reason": "account_locked",
			})
			WriteError(w, http.StatusLocked, "account_locked", "登录失败次数过多，该管理员账号已临时锁定")
		case errors.Is(err, ErrAdminDisabled):
			s.recordAnonymousAudit(r, username, "auth.login_failed", "admin", username, map[string]any{
				"reason": "account_disabled",
			})
			WriteError(w, http.StatusForbidden, "admin_disabled", "该管理员账号已被禁用")
		case errors.Is(err, ErrTOTPRequired):
			WriteError(w, http.StatusUnauthorized, "totp_required", "该账号已启用双因素认证，请输入 6 位动态验证码")
		case errors.Is(err, ErrInvalidTOTP):
			s.recordAnonymousAudit(r, username, "auth.login_failed", "admin", username, map[string]any{
				"reason": "invalid_totp",
			})
			WriteError(w, http.StatusUnauthorized, "invalid_totp", "动态验证码无效或已被使用")
		case errors.Is(err, ErrInvalidCredentials):
			s.recordAnonymousAudit(r, username, "auth.login_failed", "admin", username, map[string]any{
				"reason": "invalid_credentials",
			})
			WriteError(w, http.StatusUnauthorized, "invalid_credentials", "用户名或密码错误")
		default:
			WriteError(w, http.StatusInternalServerError, "auth_error", "认证服务异常，请稍后重试")
		}
		return
	}

	if s.cfg.RequireTOTP && !admin.TOTPEnabled {
		s.recordAnonymousAudit(r, admin.Username, "auth.login_denied", "admin", strconv.FormatInt(admin.AdminID, 10), map[string]any{
			"reason": "totp_setup_required",
		})
		WriteError(w, http.StatusForbidden, "totp_setup_required", "已启用强制 TOTP，请先执行 totp-setup 绑定认证器")
		return
	}

	created, err := s.authStore.CreateSession(admin.AdminID, clientIP, r.UserAgent(), s.cfg.SessionAbsoluteTTL)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "session_create_error", "创建登录会话失败")
		return
	}

	s.guard.SetSessionCookie(w, r, created.RawToken, created.Session.ExpiresAt)
	if _, err := s.authStore.RecordAudit(AuditEntry{
		AdminID:       admin.AdminID,
		AdminUsername: admin.Username,
		ClientIP:      clientIP,
		Action:        "auth.login",
		TargetType:    "admin",
		TargetID:      strconv.FormatInt(admin.AdminID, 10),
		Detail: map[string]any{
			"role":         admin.Role,
			"totp_enabled": admin.TOTPEnabled,
		},
	}); err != nil {
		log.Printf("[admin] 写入登录审计失败: %v", err)
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"admin":      toAdminProfile(admin),
		"csrf_token": created.Session.CSRFToken,
		"expires_at": created.Session.ExpiresAt,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	rawToken := s.guard.SessionTokenFromRequest(r)
	if rawToken != "" {
		_ = s.authStore.RevokeSessionByToken(rawToken)
	}
	s.guard.ClearSessionCookie(w, r)

	admin, _ := AdminFromContext(r.Context())
	targetID := ""
	if admin != nil {
		targetID = strconv.FormatInt(admin.AdminID, 10)
	}
	s.recordAudit(r, "auth.logout", "admin", targetID, nil)

	WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		WriteError(w, http.StatusUnauthorized, "unauthorized", "请先登录管理后台")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"admin":          toAdminProfile(principal.Admin),
		"csrf_token":     principal.Session.CSRFToken,
		"expires_at":     principal.Session.ExpiresAt,
		"backup_enabled": s.cfg.BackupEnabled(),
	})
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req changePasswordRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.CurrentPassword == "" || req.NewPassword == "" {
		WriteError(w, http.StatusBadRequest, "invalid_input", "当前密码与新密码均不能为空")
		return
	}

	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		WriteError(w, http.StatusUnauthorized, "unauthorized", "请先登录管理后台")
		return
	}

	err := s.authStore.ChangeAdminPassword(
		principal.Admin.AdminID,
		req.CurrentPassword,
		req.NewPassword,
		principal.Session.SessionID,
	)
	if err != nil {
		switch {
		case errors.Is(err, ErrWeakPassword):
			WriteError(w, http.StatusBadRequest, "weak_password", err.Error())
		case errors.Is(err, ErrInvalidCredentials):
			WriteError(w, http.StatusBadRequest, "invalid_password", "当前密码校验未通过")
		default:
			WriteError(w, http.StatusInternalServerError, "change_password_error", "修改密码失败")
		}
		return
	}

	s.recordAudit(r, "auth.change_password", "admin", strconv.FormatInt(principal.Admin.AdminID, 10), map[string]any{
		"other_sessions_revoked": true,
	})
	WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	stats, err := s.gameStore.GetDashboardStats(s.cfg.GameDBPath)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "dashboard_error", "读取游戏数据库统计失败")
		return
	}

	chainValid, chainErr, err := s.authStore.VerifyAuditChain()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "audit_verify_error", "校验审计哈希链失败")
		return
	}

	recentAudits, _, err := s.authStore.ListAuditLogs(AuditLogFilter{Page: 1, PageSize: 10})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "audit_list_error", "读取最近审计日志失败")
		return
	}
	if recentAudits == nil {
		recentAudits = make([]*AuditLogRecord, 0)
	}

	onlinePlayers := app.OnlinePlayers.SnapshotOnlinePlayers()
	for i := range onlinePlayers {
		if strings.TrimSpace(onlinePlayers[i].Username) == "" {
			onlinePlayers[i].Username = s.resolveAccountUsername(onlinePlayers[i].AccountID)
		}
	}

	loginAnnounce, _ := app.LoadLoginAnnouncement(s.gameStore)
	maintenanceCfg, _ := app.LoadMaintenanceConfig(s.gameStore)
	fubenResetCfg, _ := app.LoadFubenResetConfig(s.gameStore)
	announcementTasks, _ := s.gameStore.ListAnnouncementTasks()
	if announcementTasks == nil {
		announcementTasks = make([]*storage.AnnouncementTaskRecord, 0)
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"stats":              stats,
		"online_count":       len(onlinePlayers),
		"online_players":     onlinePlayers,
		"login_announcement": loginAnnounce,
		"maintenance":        maintenanceCfg,
		"fuben_reset":        fubenResetCfg,
		"announcement_tasks": announcementTasks,
		"security":           s.cfg.SecuritySummary(),
		"audit_chain_valid":  chainValid,
		"audit_chain_error":  chainErr,
		"recent_audits":      recentAudits,
	})
}

func (s *Server) handleSystemBackup(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.BackupEnabled() {
		WriteError(w, http.StatusForbidden, "backup_disabled", "未配置安全备份目录（TW_ADMIN_BACKUP_DIR），Web 备份功能已禁用")
		return
	}

	baseDir, err := filepath.Abs(filepath.Clean(s.cfg.BackupDir))
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "backup_path_error", "解析备份目录路径失败")
		return
	}

	now := time.Now()
	filename := fmt.Sprintf("tianwen_%s.db", now.Format("20060102_150405"))
	destPath := filepath.Clean(filepath.Join(baseDir, filename))

	rel, err := filepath.Rel(baseDir, destPath)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.Dir(rel) != "." || filepath.Base(destPath) != filename {
		WriteError(w, http.StatusBadRequest, "invalid_backup_path", "备份文件路径未通过安全校验")
		return
	}

	if _, statErr := os.Stat(destPath); statErr == nil {
		WriteError(w, http.StatusConflict, "backup_exists", "当前秒内已生成同名备份文件，请稍后重试")
		return
	}

	if err := s.gameStore.BackupToFile(destPath); err != nil {
		WriteError(w, http.StatusInternalServerError, "backup_failed", "执行数据库快照备份失败")
		return
	}

	var sizeBytes int64
	if fi, err := os.Stat(destPath); err == nil {
		sizeBytes = fi.Size()
	}

	createdAt := now.UnixMilli()
	s.recordAudit(r, "system.backup", "database", filename, map[string]any{
		"filename":   filename,
		"size_bytes": sizeBytes,
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"filename":   filename,
		"size_bytes": sizeBytes,
		"created_at": createdAt,
	})
}

func (s *Server) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	page := parseQueryInt(r, "page", 1, 1, 100000)
	pageSize := parseQueryInt(r, "page_size", 30, 1, 200)

	items, total, err := s.authStore.ListAuditLogs(AuditLogFilter{
		Action:        strings.TrimSpace(r.URL.Query().Get("action")),
		AdminUsername: strings.TrimSpace(r.URL.Query().Get("admin_username")),
		Page:          page,
		PageSize:      pageSize,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "audit_list_error", "查询审计日志失败")
		return
	}
	if items == nil {
		items = make([]*AuditLogRecord, 0)
	}

	chainValid, chainErr, err := s.authStore.VerifyAuditChain()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "audit_verify_error", "校验审计哈希链失败")
		return
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"total":       total,
		"page":        page,
		"page_size":   pageSize,
		"chain_valid": chainValid,
		"chain_error": chainErr,
	})
}

func (s *Server) handleCatalogItems(w http.ResponseWriter, r *http.Request) {
	category := strings.TrimSpace(r.URL.Query().Get("category"))
	keyword := strings.TrimSpace(r.URL.Query().Get("keyword"))
	limit := parseQueryInt(r, "limit", 50, 1, 200)

	items := SearchCatalogItems(category, keyword, limit)
	if items == nil {
		items = make([]CatalogItem, 0)
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}

func parseQueryInt(r *http.Request, key string, fallback, minVal, maxVal int) int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

func parseQueryOptionalInt8(r *http.Request, key string) (*int8, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return nil, nil
	}
	v, err := strconv.ParseInt(raw, 10, 8)
	if err != nil {
		return nil, fmt.Errorf("参数 %s 必须为有效整数", key)
	}
	val := int8(v)
	return &val, nil
}

func parseQueryOptionalInt32(r *http.Request, key string) (int32, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("参数 %s 必须为非负整数", key)
	}
	return int32(v), nil
}

func parseQueryOptionalInt64(r *http.Request, key string) (int64, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("参数 %s 必须为非负整数", key)
	}
	return v, nil
}

func parseQueryBool(r *http.Request, key string) bool {
	v := strings.ToLower(strings.TrimSpace(r.URL.Query().Get(key)))
	return v == "1" || v == "true" || v == "yes"
}

func parsePathInt64(r *http.Request, key string) (int64, error) {
	raw := strings.TrimSpace(r.PathValue(key))
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("路径参数 %s 必须为正整数", key)
	}
	return v, nil
}

func parsePathInt32(r *http.Request, key string) (int32, error) {
	raw := strings.TrimSpace(r.PathValue(key))
	v, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("路径参数 %s 必须为正整数", key)
	}
	return int32(v), nil
}
