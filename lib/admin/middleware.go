package admin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// ContentSecurityPolicy 禁止内联脚本和内联样式
	ContentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

	HeaderCSRFToken = "X-CSRF-Token"
	HeaderAccessKey = "X-Admin-Access-Key"
)

type ctxKey int

const (
	ctxKeyPrincipal ctxKey = iota + 1
	ctxKeyClientIP
)

// ErrorResponse 后台统一 JSON 错误返回结构
type ErrorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

// WriteJSON 向响应流写入标准 JSON 负载
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// WriteError 写入统一格式的 JSON 错误响应
func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, ErrorResponse{
		Error: message,
		Code:  code,
	})
}

// DecodeJSONBody 解析请求体 JSON，并在超出体积限制或格式损坏时返回明确错误
func DecodeJSONBody(r *http.Request, dst any) error {
	if r == nil || r.Body == nil {
		return errors.New("请求体为空")
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return errors.New("请求体包含多余的 JSON 内容")
	}
	return nil
}

// IsMaxBytesError 判断错误是否由请求体体积超限引起
func IsMaxBytesError(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

// WithPrincipal 将已认证的管理员与会话上下文写入 Context
func WithPrincipal(ctx context.Context, principal *AuthPrincipal) context.Context {
	return context.WithValue(ctx, ctxKeyPrincipal, principal)
}

// PrincipalFromContext 从请求 Context 中取出已认证主体
func PrincipalFromContext(ctx context.Context) (*AuthPrincipal, bool) {
	if ctx == nil {
		return nil, false
	}
	p, ok := ctx.Value(ctxKeyPrincipal).(*AuthPrincipal)
	return p, ok && p != nil
}

// AdminFromContext 从请求 Context 中取出当前登录的管理员账号
func AdminFromContext(ctx context.Context) (*AdminUser, bool) {
	p, ok := PrincipalFromContext(ctx)
	if !ok || p.Admin == nil {
		return nil, false
	}
	return p.Admin, true
}

// SessionFromContext 从请求 Context 中取出当前活跃会话
func SessionFromContext(ctx context.Context) (*AdminSession, bool) {
	p, ok := PrincipalFromContext(ctx)
	if !ok || p.Session == nil {
		return nil, false
	}
	return p.Session, true
}

// WithClientIP 将解析后的客户端真实 IP 写入 Context
func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, ctxKeyClientIP, ip)
}

// ClientIPFromContext 从请求 Context 中读取客户端 IP
func ClientIPFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	ip, _ := ctx.Value(ctxKeyClientIP).(string)
	return ip
}

func normalizeIPString(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		return addr.Unmap().String(), true
	}
	if host, _, err := net.SplitHostPort(trimmed); err == nil {
		if addr, err := netip.ParseAddr(host); err == nil {
			return addr.Unmap().String(), true
		}
		return strings.TrimSpace(host), false
	}
	return trimmed, false
}

// ExtractClientIP 提取客户端 IP，仅在显式信任代理时采信 X-Forwarded-For 与 X-Real-IP
func ExtractClientIP(r *http.Request, trustProxy bool) string {
	if r == nil {
		return ""
	}
	if trustProxy {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			for _, part := range strings.Split(xff, ",") {
				if ip, ok := normalizeIPString(part); ok {
					return ip
				}
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			if ip, ok := normalizeIPString(xri); ok {
				return ip
			}
		}
	}
	ip, _ := normalizeIPString(r.RemoteAddr)
	return ip
}

// IPRateLimiter 基于滑动时间窗的按 IP 内存限流器
type IPRateLimiter struct {
	limit  int
	window time.Duration
	mu     sync.Mutex
	hits   map[string][]time.Time
}

// NewIPRateLimiter 创建滑动窗口 IP 限流器
func NewIPRateLimiter(limit int, window time.Duration) *IPRateLimiter {
	if limit <= 0 {
		limit = DefaultLoginRateLimit
	}
	if window <= 0 {
		window = DefaultLoginRateWindow
	}
	return &IPRateLimiter{
		limit:  limit,
		window: window,
		hits:   make(map[string][]time.Time),
	}
}

// Allow 判断并消耗一次配额；若超限返回 false 及建议重试等待时长
func (l *IPRateLimiter) Allow(ip string) (bool, time.Duration) {
	now := time.Now()
	cutoff := now.Add(-l.window)

	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.hits) > 4096 {
		l.pruneExpiredLocked(cutoff)
	}

	recent := trimTimestamps(l.hits[ip], cutoff)
	if len(recent) >= l.limit {
		l.hits[ip] = recent
		retryAfter := recent[0].Add(l.window).Sub(now)
		if retryAfter < time.Second {
			retryAfter = time.Second
		}
		return false, retryAfter
	}

	recent = append(recent, now)
	l.hits[ip] = recent
	return true, 0
}

// Reset 清除指定 IP 的限流记录
func (l *IPRateLimiter) Reset(ip string) {
	l.mu.Lock()
	delete(l.hits, ip)
	l.mu.Unlock()
}

func (l *IPRateLimiter) pruneExpiredLocked(cutoff time.Time) {
	for ip, list := range l.hits {
		trimmed := trimTimestamps(list, cutoff)
		if len(trimmed) == 0 {
			delete(l.hits, ip)
		} else {
			l.hits[ip] = trimmed
		}
	}
}

func trimTimestamps(list []time.Time, cutoff time.Time) []time.Time {
	idx := 0
	for idx < len(list) && !list[idx].After(cutoff) {
		idx++
	}
	if idx == 0 {
		return list
	}
	if idx >= len(list) {
		return nil
	}
	return append([]time.Time(nil), list[idx:]...)
}

// SecurityGuard 聚合后台鉴权、CSRF、限流与 IP 白名单中间件
type SecurityGuard struct {
	cfg          Config
	store        *AuthStore
	allowNets    []netip.Prefix
	loginLimiter *IPRateLimiter
}

// NewSecurityGuard 校验配置并创建 SecurityGuard
func NewSecurityGuard(cfg Config, store *AuthStore) (*SecurityGuard, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	allowNets, err := cfg.ParseAllowPrefixes()
	if err != nil {
		return nil, err
	}
	return &SecurityGuard{
		cfg:          cfg,
		store:        store,
		allowNets:    allowNets,
		loginLimiter: NewIPRateLimiter(cfg.LoginRateLimit, cfg.LoginRateWindow),
	}, nil
}

// Config 返回已规范化后的配置副本
func (g *SecurityGuard) Config() Config {
	return g.cfg
}

// Wrap 为根路由统一挂载安全响应头、请求体体积上限、客户端 IP 解析与 IP 白名单校验
func (g *SecurityGuard) Wrap(next http.Handler) http.Handler {
	return g.SecurityHeaders(g.IPAllowlist(next))
}

// SecurityHeaders 注入严格安全响应头、解析客户端 IP 并限制请求体大小
func (g *SecurityGuard) SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", ContentSecurityPolicy)
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Pragma", "no-cache")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if g.cfg.UseSecureCookie(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}

		clientIP := ExtractClientIP(r, g.cfg.TrustProxy)
		ctx := WithClientIP(r.Context(), clientIP)
		req := r.WithContext(ctx)

		if req.Body != nil && g.cfg.MaxBodyBytes > 0 {
			req.Body = http.MaxBytesReader(w, req.Body, g.cfg.MaxBodyBytes)
		}

		next.ServeHTTP(w, req)
	})
}

// IPAllowlist 按配置的 IP/CIDR 白名单过滤请求来源
func (g *SecurityGuard) IPAllowlist(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(g.allowNets) == 0 {
			next.ServeHTTP(w, r)
			return
		}

		clientIP := ClientIPFromContext(r.Context())
		if clientIP == "" {
			clientIP = ExtractClientIP(r, g.cfg.TrustProxy)
		}
		if !g.IsIPAllowed(clientIP) {
			WriteError(w, http.StatusForbidden, "ip_not_allowed", "当前来源 IP 不在允许访问名单内")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// IsIPAllowed 判断指定客户端 IP 是否命中白名单（未配置白名单时返回 true）
func (g *SecurityGuard) IsIPAllowed(clientIP string) bool {
	if len(g.allowNets) == 0 {
		return true
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(clientIP))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, prefix := range g.allowNets {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// AllowLoginAttempt 检查指定 IP 当前是否允许发起登录尝试
func (g *SecurityGuard) AllowLoginAttempt(clientIP string) (bool, time.Duration) {
	return g.loginLimiter.Allow(clientIP)
}

// RateLimitLogin 对登录端点执行按 IP 滑动窗口限流
func (g *SecurityGuard) RateLimitLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clientIP := ClientIPFromContext(r.Context())
		if clientIP == "" {
			clientIP = ExtractClientIP(r, g.cfg.TrustProxy)
		}
		allowed, retryAfter := g.loginLimiter.Allow(clientIP)
		if !allowed {
			secs := int(retryAfter.Seconds())
			if secs < 1 {
				secs = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			WriteError(w, http.StatusTooManyRequests, "rate_limited", "登录请求过于频繁，请稍后再试")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// VerifyAccessKey 使用常时间比对校验部署级前置访问密钥，未配置时直接放行
func (g *SecurityGuard) VerifyAccessKey(provided string) bool {
	if g.cfg.AccessKey == "" {
		return true
	}
	return ConstantTimeEqualString(provided, g.cfg.AccessKey)
}

// VerifyRequestAccessKey 从请求体字段或 X-Admin-Access-Key 请求头中校验部署级前置密钥
func (g *SecurityGuard) VerifyRequestAccessKey(r *http.Request, bodyAccessKey string) bool {
	if g.cfg.AccessKey == "" {
		return true
	}
	candidate := bodyAccessKey
	if candidate == "" && r != nil {
		candidate = r.Header.Get(HeaderAccessKey)
	}
	return ConstantTimeEqualString(candidate, g.cfg.AccessKey)
}

func isSafeHTTPMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}

func normalizeHostPort(scheme, hostport string) string {
	hostport = strings.TrimSpace(strings.ToLower(hostport))
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		return strings.Trim(hostport, "[]")
	}
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		return host
	}
	return net.JoinHostPort(host, port)
}

func isSameOriginURL(rawURL, requestHost string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	return normalizeHostPort(scheme, u.Host) == normalizeHostPort(scheme, requestHost)
}

func validateSameOrigin(r *http.Request) error {
	if fetchSite := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); fetchSite != "" {
		if fetchSite != "same-origin" && fetchSite != "none" {
			return errors.New("拒绝跨站请求（Sec-Fetch-Site 校验未通过）")
		}
	}

	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		if !isSameOriginURL(origin, r.Host) {
			return errors.New("拒绝跨站请求（Origin 与当前站点不一致）")
		}
		return nil
	}

	if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" {
		if !isSameOriginURL(referer, r.Host) {
			return errors.New("拒绝跨站请求（Referer 与当前站点不一致）")
		}
	}
	return nil
}

// RequireSameOrigin 对非只读方法执行 Sec-Fetch-Site 与 Origin/Referer 同源校验
func (g *SecurityGuard) RequireSameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isSafeHTTPMethod(r.Method) {
			if err := validateSameOrigin(r); err != nil {
				WriteError(w, http.StatusForbidden, "csrf_origin_denied", err.Error())
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// SessionTokenFromRequest 从请求 Cookie 中读取不透明会话令牌
func (g *SecurityGuard) SessionTokenFromRequest(r *http.Request) string {
	if r == nil {
		return ""
	}
	cookie, err := r.Cookie(g.cfg.CookieName(r))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(cookie.Value)
}

// SetSessionCookie 写入带 HttpOnly、SameSite=Strict 与按需 Secure/__Host- 属性的会话 Cookie
func (g *SecurityGuard) SetSessionCookie(w http.ResponseWriter, r *http.Request, rawToken string, expiresAt int64) {
	expTime := time.UnixMilli(expiresAt).UTC()
	maxAge := int(time.Until(expTime).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	http.SetCookie(w, &http.Cookie{
		Name:     g.cfg.CookieName(r),
		Value:    rawToken,
		Path:     g.cfg.CookiePath(),
		HttpOnly: true,
		Secure:   g.cfg.UseSecureCookie(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   maxAge,
		Expires:  expTime,
	})
}

// ClearSessionCookie 立即清除客户端的后台会话 Cookie
func (g *SecurityGuard) ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     g.cfg.CookieName(r),
		Value:    "",
		Path:     g.cfg.CookiePath(),
		HttpOnly: true,
		Secure:   g.cfg.UseSecureCookie(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
	})
}

// RequireAuth 校验服务端持久化会话并将认证主体注入请求 Context
func (g *SecurityGuard) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if g.store == nil {
			WriteError(w, http.StatusServiceUnavailable, "auth_unavailable", "认证存储未初始化")
			return
		}

		rawToken := g.SessionTokenFromRequest(r)
		if rawToken == "" {
			WriteError(w, http.StatusUnauthorized, "unauthorized", "请先登录管理后台")
			return
		}

		clientIP := ClientIPFromContext(r.Context())
		if clientIP == "" {
			clientIP = ExtractClientIP(r, g.cfg.TrustProxy)
		}

		principal, err := g.store.ValidateSession(
			rawToken,
			clientIP,
			r.UserAgent(),
			g.cfg.BindIP,
			g.cfg.SessionIdleTTL,
		)
		if err != nil {
			g.ClearSessionCookie(w, r)
			if errors.Is(err, ErrSessionMismatch) {
				WriteError(w, http.StatusUnauthorized, "session_mismatch", "会话客户端环境变更，请重新登录")
				return
			}
			WriteError(w, http.StatusUnauthorized, "session_expired", "登录状态已失效，请重新登录")
			return
		}

		ctx := WithPrincipal(r.Context(), principal)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireCSRF 对所有写操作校验同源请求头以及 X-CSRF-Token 与会话令牌的常时间一致性
func (g *SecurityGuard) RequireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isSafeHTTPMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}

		if err := validateSameOrigin(r); err != nil {
			WriteError(w, http.StatusForbidden, "csrf_origin_denied", err.Error())
			return
		}

		sess, ok := SessionFromContext(r.Context())
		if !ok {
			WriteError(w, http.StatusUnauthorized, "unauthorized", "请先登录管理后台")
			return
		}

		provided := strings.TrimSpace(r.Header.Get(HeaderCSRFToken))
		if provided == "" || !ConstantTimeEqualString(provided, sess.CSRFToken) {
			WriteError(w, http.StatusForbidden, "csrf_token_invalid", "CSRF 校验令牌缺失或无效")
			return
		}

		next.ServeHTTP(w, r)
	})
}

// RequireRole 校验当前已登录管理员是否具备最低要求角色权限
func (g *SecurityGuard) RequireRole(minRole string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		admin, ok := AdminFromContext(r.Context())
		if !ok {
			WriteError(w, http.StatusUnauthorized, "unauthorized", "请先登录管理后台")
			return
		}
		if !HasRole(admin.Role, minRole) {
			WriteError(w, http.StatusForbidden, "forbidden", "当前管理员角色权限不足")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Protect 组合会话校验、CSRF 校验与角色权限校验
func (g *SecurityGuard) Protect(minRole string, handler http.HandlerFunc) http.Handler {
	return g.RequireAuth(g.RequireCSRF(g.RequireRole(minRole, handler)))
}
