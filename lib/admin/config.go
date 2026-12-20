package admin

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	DefaultListenAddr          = "127.0.0.1:5913"
	DefaultGameDBPath          = "data/tianwen.db"
	DefaultAdminDBPath         = "data/admin.db"
	DefaultEnvFilePath         = "data/admin.env"
	DefaultBootstrapINIPath    = "data/admin.ini"
	DefaultSessionIdleTTL      = 30 * time.Minute
	DefaultSessionAbsoluteTTL  = 8 * time.Hour
	DefaultLoginRateLimit      = 15
	DefaultLoginRateWindow     = 10 * time.Minute
	DefaultMaxFailedAttempts   = 5
	DefaultAccountLockDuration = 15 * time.Minute
	DefaultMaxBodyBytes        = int64(1 << 20)

	sessionCookieBaseName = "tw_admin_session"
	sessionCookieHostName = "__Host-tw_admin_session"
)

// Config 后台运行与安全配置
type Config struct {
	Enabled             bool
	ListenAddr          string
	GameDBPath          string
	AdminDBPath         string
	BootstrapINIPath    string
	AllowRemote         bool
	AllowIPs            []string
	TrustProxy          bool
	PathPrefix          string
	AccessKey           string
	RequireTOTP         bool
	BackupDir           string
	BindIP              bool
	SecureCookie        bool
	TLSCertFile         string
	TLSKeyFile          string
	SessionIdleTTL      time.Duration
	SessionAbsoluteTTL  time.Duration
	LoginRateLimit      int
	LoginRateWindow     time.Duration
	MaxFailedAttempts   int
	AccountLockDuration time.Duration
	MaxBodyBytes        int64
}

// SecurityPosture 总览页展示的后台配置摘要
type SecurityPosture struct {
	ListenAddr        string `json:"listen_addr"`
	AllowRemote       bool   `json:"allow_remote"`
	BindIP            bool   `json:"bind_ip"`
	PathPrefixEnabled bool   `json:"path_prefix_enabled"`
	AccessKeyEnabled  bool   `json:"access_key_enabled"`
	RequireTOTP       bool   `json:"require_totp"`
	TLSEnabled        bool   `json:"tls_enabled"`
	IPAllowlistCount  int    `json:"ip_allowlist_count"`
	BackupEnabled     bool   `json:"backup_enabled"`
}

// DefaultConfig 返回默认配置（仅监听本机回环）
func DefaultConfig() Config {
	return Config{
		Enabled:             true,
		ListenAddr:          DefaultListenAddr,
		GameDBPath:          DefaultGameDBPath,
		AdminDBPath:         DefaultAdminDBPath,
		AllowRemote:         false,
		TrustProxy:          false,
		RequireTOTP:         false,
		BindIP:              true,
		SecureCookie:        false,
		SessionIdleTTL:      DefaultSessionIdleTTL,
		SessionAbsoluteTTL:  DefaultSessionAbsoluteTTL,
		LoginRateLimit:      DefaultLoginRateLimit,
		LoginRateWindow:     DefaultLoginRateWindow,
		MaxFailedAttempts:   DefaultMaxFailedAttempts,
		AccountLockDuration: DefaultAccountLockDuration,
		MaxBodyBytes:        DefaultMaxBodyBytes,
	}
}

// LoadConfigFromEnv 从进程环境变量读取后台配置
func LoadConfigFromEnv() Config {
	return buildConfigFromLookup(os.Getenv)
}

// LoadEnvFile 解析简单的 KEY=VALUE 环境配置文件，忽略空行与 # 注释
func LoadEnvFile(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	values := make(map[string]string)
	scanner := bufio.NewScanner(file)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			return nil, fmt.Errorf("环境文件 %s 第 %d 行格式无效，应为 KEY=VALUE", path, lineNo)
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if key == "" {
			return nil, fmt.Errorf("环境文件 %s 第 %d 行键名为空", path, lineNo)
		}
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		values[key] = val
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

// LoadRuntimeConfig 按环境变量、env 文件、默认值的优先级读取配置
func LoadRuntimeConfig() (Config, string, error) {
	envPath := strings.TrimSpace(os.Getenv("TW_ADMIN_ENV_FILE"))
	if envPath == "" {
		envPath = DefaultEnvFilePath
	}

	fileValues := map[string]string{}
	loadedPath := ""
	info, statErr := os.Stat(envPath)
	if statErr == nil && !info.IsDir() {
		parsed, err := LoadEnvFile(envPath)
		if err != nil {
			return Config{}, "", err
		}
		fileValues = parsed
		loadedPath = envPath
	} else if statErr != nil && !os.IsNotExist(statErr) {
		return Config{}, "", fmt.Errorf("检查环境文件 %s 失败: %w", envPath, statErr)
	} else if explicit := strings.TrimSpace(os.Getenv("TW_ADMIN_ENV_FILE")); explicit != "" && os.IsNotExist(statErr) {
		return Config{}, "", fmt.Errorf("指定的环境文件不存在: %s", explicit)
	}

	lookup := func(key string) string {
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
		return fileValues[key]
	}

	cfg := buildConfigFromLookup(lookup)
	rawBootstrap := strings.TrimSpace(lookup("TW_ADMIN_BOOTSTRAP_FILE"))
	switch strings.ToLower(rawBootstrap) {
	case "none", "-":
		cfg.BootstrapINIPath = ""
	case "":
		cfg.BootstrapINIPath = DefaultBootstrapINIPath
	default:
		cfg.BootstrapINIPath = rawBootstrap
	}

	return cfg, loadedPath, nil
}

func buildConfigFromLookup(getenv func(string) string) Config {
	cfg := DefaultConfig()

	cfg.Enabled = parseBoolWithLookup(getenv, "TW_ADMIN_ENABLED", cfg.Enabled)
	if v := strings.TrimSpace(getenv("TW_ADMIN_LISTEN")); v != "" {
		cfg.ListenAddr = v
	}
	if v := strings.TrimSpace(getenv("TW_ADMIN_GAME_DB_PATH")); v != "" {
		cfg.GameDBPath = v
	}
	if v := strings.TrimSpace(getenv("TW_ADMIN_DB_PATH")); v != "" {
		cfg.AdminDBPath = v
	}
	if v := strings.TrimSpace(getenv("TW_ADMIN_BOOTSTRAP_FILE")); v != "" {
		switch strings.ToLower(v) {
		case "none", "-":
			cfg.BootstrapINIPath = ""
		default:
			cfg.BootstrapINIPath = v
		}
	}
	cfg.AllowRemote = parseBoolWithLookup(getenv, "TW_ADMIN_ALLOW_REMOTE", cfg.AllowRemote)
	cfg.TrustProxy = parseBoolWithLookup(getenv, "TW_ADMIN_TRUST_PROXY", cfg.TrustProxy)
	cfg.RequireTOTP = parseBoolWithLookup(getenv, "TW_ADMIN_REQUIRE_TOTP", cfg.RequireTOTP)
	cfg.BindIP = parseBoolWithLookup(getenv, "TW_ADMIN_BIND_IP", cfg.BindIP)
	cfg.SecureCookie = parseBoolWithLookup(getenv, "TW_ADMIN_SECURE_COOKIE", cfg.SecureCookie)

	if v := strings.TrimSpace(getenv("TW_ADMIN_ALLOW_IPS")); v != "" {
		cfg.AllowIPs = splitCSV(v)
	}
	if v := strings.TrimSpace(getenv("TW_ADMIN_PATH_PREFIX")); v != "" {
		cfg.PathPrefix = v
	}
	if v := getenv("TW_ADMIN_ACCESS_KEY"); v != "" {
		cfg.AccessKey = v
	}
	if v := strings.TrimSpace(getenv("TW_ADMIN_BACKUP_DIR")); v != "" {
		cfg.BackupDir = v
	}
	if v := strings.TrimSpace(getenv("TW_ADMIN_TLS_CERT")); v != "" {
		cfg.TLSCertFile = v
	}
	if v := strings.TrimSpace(getenv("TW_ADMIN_TLS_KEY")); v != "" {
		cfg.TLSKeyFile = v
	}
	if v := strings.TrimSpace(getenv("TW_ADMIN_SESSION_IDLE_TTL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cfg.SessionIdleTTL = d
		}
	}
	if v := strings.TrimSpace(getenv("TW_ADMIN_SESSION_ABS_TTL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			cfg.SessionAbsoluteTTL = d
		}
	}

	return cfg
}

func parseBoolValue(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		return false, false
	}
}

func parseBoolWithLookup(getenv func(string) string, key string, fallback bool) bool {
	if v, ok := parseBoolValue(getenv(key)); ok {
		return v
	}
	return fallback
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// IsLoopbackHost 判断监听主机名或 IP 是否仅限本机回环地址
func IsLoopbackHost(host string) bool {
	trimmed := strings.TrimSpace(host)
	if trimmed == "" {
		return false
	}
	if strings.EqualFold(trimmed, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(trimmed)
	if err != nil {
		return false
	}
	return addr.IsLoopback() || addr.Unmap().IsLoopback()
}

// NormalizePathPrefix 规范化并校验可选路径前缀，返回空串或无尾斜杠的合法路径前缀
func NormalizePathPrefix(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "/" {
		return "", nil
	}
	if strings.ContainsAny(trimmed, "?#\\ \t\r\n") {
		return "", fmt.Errorf("路径前缀包含非法字符: %q", raw)
	}
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	trimmed = strings.TrimRight(trimmed, "/")
	if trimmed == "" {
		return "", nil
	}
	if strings.Contains(trimmed, "//") {
		return "", fmt.Errorf("路径前缀不允许包含连续斜杠: %q", raw)
	}

	segments := strings.Split(trimmed[1:], "/")
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("路径前缀包含非法路径段: %q", raw)
		}
		for _, r := range seg {
			valid := (r >= 'a' && r <= 'z') ||
				(r >= 'A' && r <= 'Z') ||
				(r >= '0' && r <= '9') ||
				r == '-' || r == '_' || r == '.'
			if !valid {
				return "", fmt.Errorf("路径前缀仅支持字母、数字及 - _ . 字符: %q", raw)
			}
		}
	}
	return trimmed, nil
}

// ParseAllowPrefixes 将配置的 IP 或 CIDR 列表解析为标准的 netip.Prefix 集合
func (c *Config) ParseAllowPrefixes() ([]netip.Prefix, error) {
	if len(c.AllowIPs) == 0 {
		return nil, nil
	}
	prefixes := make([]netip.Prefix, 0, len(c.AllowIPs))
	for _, raw := range c.AllowIPs {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			p, err := netip.ParsePrefix(entry)
			if err != nil {
				return nil, fmt.Errorf("无效的允许网段 %q: %w", entry, err)
			}
			addr := p.Addr()
			if addr.Is4In6() {
				unmapped := addr.Unmap()
				bits := p.Bits() - 96
				if bits < 0 {
					bits = 0
				}
				p = netip.PrefixFrom(unmapped, bits)
			}
			prefixes = append(prefixes, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(entry)
		if err != nil {
			return nil, fmt.Errorf("无效的允许 IP 地址 %q: %w", entry, err)
		}
		addr = addr.Unmap()
		prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return prefixes, nil
}

// Validate 校验后台运行配置与网络安全约束，补齐缺省超时和限流参数
func (c *Config) Validate() error {
	if strings.TrimSpace(c.ListenAddr) == "" {
		c.ListenAddr = DefaultListenAddr
	}
	if strings.TrimSpace(c.GameDBPath) == "" {
		c.GameDBPath = DefaultGameDBPath
	}
	if strings.TrimSpace(c.AdminDBPath) == "" {
		c.AdminDBPath = DefaultAdminDBPath
	}
	if c.SessionIdleTTL <= 0 {
		c.SessionIdleTTL = DefaultSessionIdleTTL
	}
	if c.SessionAbsoluteTTL <= 0 {
		c.SessionAbsoluteTTL = DefaultSessionAbsoluteTTL
	}
	if c.SessionIdleTTL > c.SessionAbsoluteTTL {
		return fmt.Errorf("会话空闲超时 (%s) 不能大于绝对超时 (%s)", c.SessionIdleTTL, c.SessionAbsoluteTTL)
	}
	if c.LoginRateLimit <= 0 {
		c.LoginRateLimit = DefaultLoginRateLimit
	}
	if c.LoginRateWindow <= 0 {
		c.LoginRateWindow = DefaultLoginRateWindow
	}
	if c.MaxFailedAttempts <= 0 {
		c.MaxFailedAttempts = DefaultMaxFailedAttempts
	}
	if c.AccountLockDuration <= 0 {
		c.AccountLockDuration = DefaultAccountLockDuration
	}
	if c.MaxBodyBytes <= 0 {
		c.MaxBodyBytes = DefaultMaxBodyBytes
	}

	host, port, err := net.SplitHostPort(c.ListenAddr)
	if err != nil || strings.TrimSpace(port) == "" {
		return fmt.Errorf("监听地址格式无效 %q，须为 host:port", c.ListenAddr)
	}
	if !IsLoopbackHost(host) && !c.AllowRemote {
		return fmt.Errorf("默认安全策略禁止监听非回环地址 %q，如需远程监听请显式开启 AllowRemote（TW_ADMIN_ALLOW_REMOTE=1）", c.ListenAddr)
	}

	normalizedPrefix, err := NormalizePathPrefix(c.PathPrefix)
	if err != nil {
		return err
	}
	c.PathPrefix = normalizedPrefix

	if _, err := c.ParseAllowPrefixes(); err != nil {
		return err
	}

	if (c.TLSCertFile == "") != (c.TLSKeyFile == "") {
		return fmt.Errorf("启用 TLS 时必须同时配置证书文件与私钥文件")
	}

	if !isMemoryDSN(c.GameDBPath) && !isMemoryDSN(c.AdminDBPath) {
		cleanGame := filepath.Clean(c.GameDBPath)
		cleanAdmin := filepath.Clean(c.AdminDBPath)
		if strings.EqualFold(cleanGame, cleanAdmin) {
			return fmt.Errorf("后台管理库路径不能与游戏主库路径相同 (%s)", cleanAdmin)
		}
	}

	if trimmedBackup := strings.TrimSpace(c.BackupDir); trimmedBackup != "" {
		c.BackupDir = filepath.Clean(trimmedBackup)
	} else {
		c.BackupDir = ""
	}

	return nil
}

// IsTLSEnabled 判断是否配置了本地 HTTPS 证书
func (c *Config) IsTLSEnabled() bool {
	return strings.TrimSpace(c.TLSCertFile) != "" && strings.TrimSpace(c.TLSKeyFile) != ""
}

// UseSecureCookie 判断当前响应是否应为会话 Cookie 设置 Secure 属性
func (c *Config) UseSecureCookie(r *http.Request) bool {
	if c.SecureCookie || c.IsTLSEnabled() || (r != nil && r.TLS != nil) {
		return true
	}
	if c.TrustProxy && r != nil {
		if proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); proto != "" {
			first := strings.TrimSpace(strings.Split(proto, ",")[0])
			if strings.EqualFold(first, "https") {
				return true
			}
		}
	}
	return false
}

// RemoteSecurityWarnings 在远程或反代模式下返回缺失的安全配置项
func (c *Config) RemoteSecurityWarnings() []string {
	if !c.AllowRemote && !c.TrustProxy {
		return nil
	}
	warnings := make([]string, 0, 4)
	if c.PathPrefix == "" {
		warnings = append(warnings, "未配置 TW_ADMIN_PATH_PREFIX")
	}
	if c.AccessKey == "" {
		warnings = append(warnings, "未配置 TW_ADMIN_ACCESS_KEY")
	}
	if c.AllowRemote && !c.IsTLSEnabled() && !c.TrustProxy && !c.SecureCookie {
		warnings = append(warnings, "未启用 TLS 或反向代理 HTTPS")
	}
	if !c.RequireTOTP {
		warnings = append(warnings, "未开启强制 TOTP (TW_ADMIN_REQUIRE_TOTP=1)")
	}
	return warnings
}

// CookiePath 返回会话 Cookie 生效路径
func (c *Config) CookiePath() string {
	if c.PathPrefix == "" {
		return "/"
	}
	return c.PathPrefix
}

// CookieName 返回当前会话 Cookie 名称，满足安全条件且路径为根路径时自动启用 __Host- 前缀
func (c *Config) CookieName(r *http.Request) string {
	if c.UseSecureCookie(r) && c.CookiePath() == "/" {
		return sessionCookieHostName
	}
	return sessionCookieBaseName
}

// BackupEnabled 判断是否开启了 Web 端安全备份目录
func (c *Config) BackupEnabled() bool {
	return strings.TrimSpace(c.BackupDir) != ""
}

// AccessKeyEnabled 判断是否启用了部署级前置访问密钥
func (c *Config) AccessKeyEnabled() bool {
	return c.AccessKey != ""
}

// SecuritySummary 返回总览页使用的配置摘要
func (c *Config) SecuritySummary() SecurityPosture {
	return SecurityPosture{
		ListenAddr:        c.ListenAddr,
		AllowRemote:       c.AllowRemote,
		BindIP:            c.BindIP,
		PathPrefixEnabled: c.PathPrefix != "",
		AccessKeyEnabled:  c.AccessKeyEnabled(),
		RequireTOTP:       c.RequireTOTP,
		TLSEnabled:        c.IsTLSEnabled(),
		IPAllowlistCount:  len(c.AllowIPs),
		BackupEnabled:     c.BackupEnabled(),
	}
}
