package admin

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"tw_wind/lib/storage"
)

// RunCLI 执行后台管理子命令
func RunCLI(args []string) error {
	if len(args) == 0 {
		printUsage(os.Stdout)
		return nil
	}

	subcmd := strings.ToLower(strings.TrimSpace(args[0]))
	subArgs := args[1:]

	switch subcmd {
	case "serve":
		return runServe(subArgs)
	case "setup-remote":
		return runSetupRemote(subArgs)
	case "init-admin":
		return runInitAdmin(subArgs)
	case "reset-password":
		return runResetPassword(subArgs)
	case "totp-setup":
		return runTOTPSetup(subArgs)
	case "totp-disable":
		return runTOTPDisable(subArgs)
	case "list-admins":
		return runListAdmins(subArgs)
	case "disable-admin":
		return runDisableAdmin(subArgs)
	case "enable-admin":
		return runEnableAdmin(subArgs)
	case "verify-audit":
		return runVerifyAudit(subArgs)
	case "backup":
		return runBackup(subArgs)
	case "-h", "--help", "help":
		printUsage(os.Stdout)
		return nil
	default:
		printUsage(os.Stderr)
		return fmt.Errorf("未知子命令: %s", subcmd)
	}
}

// StartEmbedded 在主服进程内启动后台 HTTP 服务，返回清理函数
func StartEmbedded(ctx context.Context, gameDBPath string, store storage.Store) (func(), error) {
	cfg, envFile, err := LoadRuntimeConfig()
	if err != nil {
		return nil, fmt.Errorf("加载后台配置失败: %w", err)
	}
	if !cfg.Enabled {
		log.Printf("[admin] 已禁用内嵌后台 (TW_ADMIN_ENABLED=0)")
		return nil, nil
	}

	sqliteStore, ok := store.(*storage.SQLiteStore)
	if !ok || sqliteStore == nil {
		log.Printf("[admin] 当前未使用 SQLite 存储，跳过启动后台")
		return nil, nil
	}

	if envFile == "" && strings.TrimSpace(os.Getenv("TW_ADMIN_GAME_DB_PATH")) == "" && strings.TrimSpace(gameDBPath) != "" {
		cfg.GameDBPath = gameDBPath
	} else if strings.TrimSpace(os.Getenv("TW_ADMIN_GAME_DB_PATH")) == "" && cfg.GameDBPath == DefaultGameDBPath && strings.TrimSpace(gameDBPath) != "" {
		cfg.GameDBPath = gameDBPath
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("后台配置校验失败: %w", err)
	}

	authStore, err := OpenAuthStore(cfg.AdminDBPath)
	if err != nil {
		return nil, fmt.Errorf("打开后台管理库失败: %w", err)
	}

	if cfg.BootstrapINIPath != "" {
		if changed, bootErr := ApplyBootstrapINI(cfg.BootstrapINIPath, authStore); bootErr != nil {
			log.Printf("[admin] 处理管理员引导配置文件失败: %v", bootErr)
		} else if changed {
			log.Printf("[admin] 已从引导配置文件导入管理员账号并自动擦除明文密码")
		}
		if err := EnsureBootstrapINITemplate(cfg.BootstrapINIPath); err != nil {
			log.Printf("[admin] 生成管理员引导模板失败: %v", err)
		}
	}

	srv, err := NewServer(cfg, sqliteStore, authStore)
	if err != nil {
		_ = authStore.Close()
		return nil, err
	}

	adminCount, err := authStore.GetAdminCount()
	if err != nil {
		_ = authStore.Close()
		return nil, fmt.Errorf("读取管理员数量失败: %w", err)
	}

	logAdminStartup(cfg, envFile, adminCount, true)

	adminCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if serveErr := srv.ListenAndServe(adminCtx); serveErr != nil {
			log.Printf("[admin] 内嵌运维后台异常退出: %v", serveErr)
		}
	}()

	cleanup := func() {
		cancel()
		select {
		case <-done:
		case <-time.After(12 * time.Second):
			log.Printf("[admin] 等待内嵌运维后台退出超时")
		}
		if closeErr := authStore.Close(); closeErr != nil {
			log.Printf("[admin] 关闭后台管理库失败: %v", closeErr)
		}
	}
	return cleanup, nil
}

func logAdminStartup(cfg Config, envFile string, adminCount int, embedded bool) {
	scheme := "http"
	if cfg.IsTLSEnabled() {
		scheme = "https"
	}
	entryURL := fmt.Sprintf("%s://%s%s/", scheme, cfg.ListenAddr, cfg.PathPrefix)
	mode := "独立进程"
	if embedded {
		mode = "主服内嵌常驻"
	}
	envDesc := envFile
	if envDesc == "" {
		envDesc = "默认/环境变量"
	}

	log.Printf("[admin] 已启动 (%s): %s env=%s game_db=%s admin_db=%s",
		mode, entryURL, envDesc, cfg.GameDBPath, cfg.AdminDBPath)
	log.Printf("[admin] allow_remote=%t trust_proxy=%t bind_ip=%t require_totp=%t prefix=%t access_key=%t ip_allowlist=%d backup=%t",
		cfg.AllowRemote, cfg.TrustProxy, cfg.BindIP, cfg.RequireTOTP, cfg.PathPrefix != "", cfg.AccessKeyEnabled(), len(cfg.AllowIPs), cfg.BackupEnabled())

	for _, warn := range cfg.RemoteSecurityWarnings() {
		log.Printf("[admin] warn: %s", warn)
	}
	if adminCount == 0 {
		if cfg.BootstrapINIPath != "" {
			log.Printf("[admin] 尚无管理员，请编辑 %s 填写账号密码后登录", cfg.BootstrapINIPath)
		} else {
			log.Printf("[admin] 尚无管理员，请执行 tw_server admin init-admin --user <用户名>")
		}
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "用法:")
	fmt.Fprintln(w, "  tw_server admin <子命令> [参数]")
	fmt.Fprintln(w, "  tw_admin <子命令> [参数]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "子命令:")
	fmt.Fprintln(w, "  serve           启动独立后台服务（默认 127.0.0.1:5913）")
	fmt.Fprintln(w, "  setup-remote    生成 data/admin.env（随机路径前缀与访问密钥）")
	fmt.Fprintln(w, "  init-admin      创建管理员账号（默认 superadmin）")
	fmt.Fprintln(w, "  reset-password  重置管理员密码并吊销旧会话")
	fmt.Fprintln(w, "  totp-setup      启用 TOTP 密钥")
	fmt.Fprintln(w, "  totp-disable    关闭 TOTP")
	fmt.Fprintln(w, "  list-admins     列出管理员账号")
	fmt.Fprintln(w, "  disable-admin   禁用管理员并吊销会话")
	fmt.Fprintln(w, "  enable-admin    启用管理员并解除锁定")
	fmt.Fprintln(w, "  verify-audit    校验审计日志哈希链")
	fmt.Fprintln(w, "  backup          备份游戏 SQLite 数据库")
}

func runServe(args []string) error {
	cfg, envFile, err := LoadRuntimeConfig()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.StringVar(&cfg.ListenAddr, "listen", cfg.ListenAddr, "监听地址（默认 127.0.0.1:5913）")
	fs.StringVar(&cfg.GameDBPath, "game-db", cfg.GameDBPath, "游戏数据库路径（默认 data/tianwen.db）")
	fs.StringVar(&cfg.AdminDBPath, "admin-db", cfg.AdminDBPath, "后台管理库路径（默认 data/admin.db）")
	fs.BoolVar(&cfg.AllowRemote, "allow-remote", cfg.AllowRemote, "显式允许绑定非回环地址")
	allowIPsCSV := fs.String("allow-ips", strings.Join(cfg.AllowIPs, ","), "允许访问的 IP/CIDR 白名单（逗号分隔）")
	fs.BoolVar(&cfg.TrustProxy, "trust-proxy", cfg.TrustProxy, "信任反向代理传递的 X-Forwarded-For / X-Real-IP")
	fs.BoolVar(&cfg.RequireTOTP, "require-totp", cfg.RequireTOTP, "强制所有登录管理员必须启用 TOTP 双因素认证")
	fs.StringVar(&cfg.PathPrefix, "path-prefix", cfg.PathPrefix, "可选秘密访问路径前缀（例如 /ops-panel）")
	fs.StringVar(&cfg.BackupDir, "backup-dir", cfg.BackupDir, "可选 Web 安全备份目录，留空则禁用 Web 备份")
	fs.BoolVar(&cfg.BindIP, "bind-ip", cfg.BindIP, "将会话绑定到登录来源 IP")
	fs.BoolVar(&cfg.SecureCookie, "secure-cookie", cfg.SecureCookie, "强制为会话 Cookie 设置 Secure 属性")
	fs.StringVar(&cfg.TLSCertFile, "tls-cert", cfg.TLSCertFile, "HTTPS 证书文件路径")
	fs.StringVar(&cfg.TLSKeyFile, "tls-key", cfg.TLSKeyFile, "HTTPS 私钥文件路径")

	if err := fs.Parse(args); err != nil {
		return err
	}

	if strings.TrimSpace(*allowIPsCSV) != "" {
		cfg.AllowIPs = splitCSV(*allowIPsCSV)
	} else {
		cfg.AllowIPs = nil
	}

	if err := cfg.Validate(); err != nil {
		return err
	}

	gameStore, err := storage.OpenSQLite(cfg.GameDBPath)
	if err != nil {
		return fmt.Errorf("打开游戏数据库失败: %w", err)
	}
	defer func() { _ = gameStore.Close() }()

	authStore, err := OpenAuthStore(cfg.AdminDBPath)
	if err != nil {
		return fmt.Errorf("打开后台管理库失败: %w", err)
	}
	defer func() { _ = authStore.Close() }()

	if cfg.BootstrapINIPath != "" {
		if changed, bootErr := ApplyBootstrapINI(cfg.BootstrapINIPath, authStore); bootErr != nil {
			log.Printf("[admin] 处理管理员引导配置文件失败: %v", bootErr)
		} else if changed {
			log.Printf("[admin] 已从引导配置文件导入管理员账号并自动擦除明文密码")
		}
		if err := EnsureBootstrapINITemplate(cfg.BootstrapINIPath); err != nil {
			log.Printf("[admin] 生成管理员引导模板失败: %v", err)
		}
	}

	srv, err := NewServer(cfg, gameStore, authStore)
	if err != nil {
		return err
	}

	adminCount, err := authStore.GetAdminCount()
	if err != nil {
		return fmt.Errorf("读取管理员数量失败: %w", err)
	}

	logAdminStartup(cfg, envFile, adminCount, false)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return srv.ListenAndServe(ctx)
}

func runSetupRemote(args []string) error {
	fs := flag.NewFlagSet("setup-remote", flag.ContinueOnError)
	envFile := fs.String("env-file", DefaultEnvFilePath, "输出的环境配置文件路径")
	listenAddr := fs.String("listen", "0.0.0.0:5913", "后台监听地址（公网直连用 0.0.0.0:5913；反代用 127.0.0.1:5913）")
	pathPrefix := fs.String("prefix", "", "自定义秘密路径前缀（留空自动生成随机前缀）")
	allowIPs := fs.String("allow-ips", "", "可选允许访问的 IP/CIDR 白名单（逗号分隔）")
	trustProxy := fs.Bool("trust-proxy", false, "置于 Nginx/Caddy 等反向代理后时开启")
	tlsCert := fs.String("tls-cert", "", "可选本地 HTTPS 证书文件路径")
	tlsKey := fs.String("tls-key", "", "可选本地 HTTPS 私钥文件路径")
	requireTOTP := fs.Bool("require-totp", true, "是否强制要求管理员启用 TOTP 双因素认证")
	backupDir := fs.String("backup-dir", "data/backups", "Web 快照备份目录")
	force := fs.Bool("force", false, "允许覆盖已存在的环境配置文件")

	if err := fs.Parse(args); err != nil {
		return err
	}

	targetPath := filepath.Clean(strings.TrimSpace(*envFile))
	if targetPath == "" || targetPath == "." {
		return errors.New("环境配置文件路径不能为空")
	}
	if !*force {
		if _, err := os.Stat(targetPath); err == nil {
			return fmt.Errorf("配置文件 %s 已存在，如需覆盖请显式追加 --force", targetPath)
		}
	}

	prefix := strings.TrimSpace(*pathPrefix)
	if prefix == "" {
		segs := make([]string, 0, 3)
		for i := 0; i < 3; i++ {
			seg, err := GenerateRandomToken(6)
			if err != nil {
				return err
			}
			segs = append(segs, seg)
		}
		prefix = "/" + strings.Join(segs, "/")
	}
	accessKey, err := GenerateRandomToken(32)
	if err != nil {
		return err
	}

	cleanListen := strings.TrimSpace(*listenAddr)
	host, _, splitErr := net.SplitHostPort(cleanListen)
	if splitErr != nil {
		return fmt.Errorf("监听地址格式无效 %q，须为 host:port", cleanListen)
	}

	cfg := DefaultConfig()
	cfg.ListenAddr = cleanListen
	cfg.AllowRemote = !IsLoopbackHost(host)
	cfg.PathPrefix = prefix
	cfg.AccessKey = accessKey
	cfg.RequireTOTP = *requireTOTP
	cfg.TrustProxy = *trustProxy
	cfg.TLSCertFile = strings.TrimSpace(*tlsCert)
	cfg.TLSKeyFile = strings.TrimSpace(*tlsKey)
	bootstrapINIPath := filepath.Join(filepath.Dir(targetPath), "admin.ini")
	if strings.TrimSpace(*backupDir) != "" {
		cfg.BackupDir = strings.TrimSpace(*backupDir)
	}
	cfg.BootstrapINIPath = bootstrapINIPath
	if strings.TrimSpace(*allowIPs) != "" {
		cfg.AllowIPs = splitCSV(*allowIPs)
	}

	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("生成的远程配置未通过安全校验: %w", err)
	}

	var b strings.Builder
	b.WriteString("TW_ADMIN_ENABLED=1\n")
	fmt.Fprintf(&b, "TW_ADMIN_LISTEN=%s\n", cfg.ListenAddr)
	fmt.Fprintf(&b, "TW_ADMIN_ALLOW_REMOTE=%s\n", boolEnvFlag(cfg.AllowRemote))
	fmt.Fprintf(&b, "TW_ADMIN_PATH_PREFIX=%s\n", cfg.PathPrefix)
	fmt.Fprintf(&b, "TW_ADMIN_ACCESS_KEY=%s\n", cfg.AccessKey)
	fmt.Fprintf(&b, "TW_ADMIN_REQUIRE_TOTP=%s\n", boolEnvFlag(cfg.RequireTOTP))
	fmt.Fprintf(&b, "TW_ADMIN_TRUST_PROXY=%s\n", boolEnvFlag(cfg.TrustProxy))
	fmt.Fprintf(&b, "TW_ADMIN_BIND_IP=%s\n", boolEnvFlag(cfg.BindIP))
	fmt.Fprintf(&b, "TW_ADMIN_ALLOW_IPS=%s\n", strings.Join(cfg.AllowIPs, ","))
	fmt.Fprintf(&b, "TW_ADMIN_BACKUP_DIR=%s\n", cfg.BackupDir)
	fmt.Fprintf(&b, "TW_ADMIN_BOOTSTRAP_FILE=%s\n", cfg.BootstrapINIPath)
	if cfg.TLSCertFile != "" {
		fmt.Fprintf(&b, "TW_ADMIN_TLS_CERT=%s\n", cfg.TLSCertFile)
		fmt.Fprintf(&b, "TW_ADMIN_TLS_KEY=%s\n", cfg.TLSKeyFile)
	}

	dir := filepath.Dir(targetPath)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return fmt.Errorf("创建配置目录失败: %w", err)
		}
	}
	if err := os.WriteFile(targetPath, []byte(b.String()), 0600); err != nil {
		return fmt.Errorf("写入环境配置文件失败: %w", err)
	}

	scheme := "http"
	if cfg.IsTLSEnabled() {
		scheme = "https"
	}
	fmt.Printf("已写入配置: %s\n", targetPath)
	fmt.Printf("  listen:      %s (allow_remote=%t trust_proxy=%t)\n", cfg.ListenAddr, cfg.AllowRemote, cfg.TrustProxy)
	fmt.Printf("  path_prefix: %s\n", cfg.PathPrefix)
	fmt.Printf("  access_key:  %s\n", cfg.AccessKey)
	fmt.Printf("  entry:       %s://<host>:<port>%s/\n", scheme, cfg.PathPrefix)
	fmt.Println("")
	fmt.Println("Caddy 复用端口参考:")
	fmt.Println("  :<port> {")
	fmt.Printf("      @admin path %s %s/*\n", cfg.PathPrefix, cfg.PathPrefix)
	fmt.Println("      handle @admin {")
	fmt.Println("          reverse_proxy 127.0.0.1:5913")
	fmt.Println("      }")
	fmt.Println("      handle {")
	fmt.Println("          root * /path/to/downloads/")
	fmt.Println("          file_server browse")
	fmt.Println("      }")
	fmt.Println("  }")
	fmt.Println("")
	fmt.Println("Nginx 参考:")
	fmt.Printf("  location %s/ {\n", cfg.PathPrefix)
	fmt.Printf("      proxy_pass http://127.0.0.1:5913%s/;\n", cfg.PathPrefix)
	fmt.Println("      proxy_set_header Host $host;")
	fmt.Println("      proxy_set_header X-Real-IP $remote_addr;")
	fmt.Println("      proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;")
	fmt.Println("      proxy_set_header X-Forwarded-Proto $scheme;")
	fmt.Println("  }")
	return nil
}

func boolEnvFlag(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func runInitAdmin(args []string) error {
	cfg, _, err := LoadRuntimeConfig()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("init-admin", flag.ContinueOnError)
	adminDB := fs.String("admin-db", cfg.AdminDBPath, "后台管理库路径")
	username := fs.String("user", "", "管理员用户名（3-32 位字母、数字或 . _ -）")
	role := fs.String("role", RoleSuperAdmin, "角色权限：readonly、operator 或 superadmin")
	passwordStdin := fs.Bool("password-stdin", false, "从标准输入读取单行密码（适用于脚本自动化）")

	if err := fs.Parse(args); err != nil {
		return err
	}

	cleanUser, err := ValidateAdminUsername(*username)
	if err != nil {
		return err
	}
	cleanRole := strings.ToLower(strings.TrimSpace(*role))
	if !IsValidRole(cleanRole) {
		return fmt.Errorf("无效角色 %q，仅支持 readonly、operator 或 superadmin", *role)
	}

	password, err := readAdminPassword(*passwordStdin, "请输入管理员密码（不少于 12 位，含大小写/数字/符号至少 3 类）: ")
	if err != nil {
		return err
	}

	authStore, err := OpenAuthStore(*adminDB)
	if err != nil {
		return err
	}
	defer func() { _ = authStore.Close() }()

	created, err := authStore.CreateAdmin(cleanUser, password, cleanRole)
	if err != nil {
		return err
	}

	_, _ = authStore.RecordAudit(AuditEntry{
		AdminUsername: "cli",
		ClientIP:      "local",
		Action:        "cli.init_admin",
		TargetType:    "admin",
		TargetID:      strconv.FormatInt(created.AdminID, 10),
		Detail: map[string]any{
			"username": created.Username,
			"role":     created.Role,
		},
	})

	fmt.Printf("管理员创建成功: id=%d username=%s role=%s\n", created.AdminID, created.Username, created.Role)
	fmt.Println("建议随后执行 totp-setup 为该账号开启双因素认证。")
	return nil
}

func runResetPassword(args []string) error {
	cfg, _, err := LoadRuntimeConfig()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("reset-password", flag.ContinueOnError)
	adminDB := fs.String("admin-db", cfg.AdminDBPath, "后台管理库路径")
	username := fs.String("user", "", "目标管理员用户名")
	passwordStdin := fs.Bool("password-stdin", false, "从标准输入读取单行新密码")

	if err := fs.Parse(args); err != nil {
		return err
	}

	cleanUser := strings.TrimSpace(*username)
	if cleanUser == "" {
		return errors.New("请通过 --user 指定目标管理员用户名")
	}

	password, err := readAdminPassword(*passwordStdin, "请输入新密码（不少于 12 位，含大小写/数字/符号至少 3 类）: ")
	if err != nil {
		return err
	}

	authStore, err := OpenAuthStore(*adminDB)
	if err != nil {
		return err
	}
	defer func() { _ = authStore.Close() }()

	if err := authStore.ResetAdminPassword(cleanUser, password); err != nil {
		return err
	}

	_, _ = authStore.RecordAudit(AuditEntry{
		AdminUsername: "cli",
		ClientIP:      "local",
		Action:        "cli.reset_password",
		TargetType:    "admin",
		TargetID:      cleanUser,
		Detail:        map[string]any{"sessions_revoked": true},
	})

	fmt.Printf("管理员 %s 密码已重置，锁定状态已清除且旧会话已全部吊销。\n", cleanUser)
	return nil
}

func runTOTPSetup(args []string) error {
	cfg, _, err := LoadRuntimeConfig()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("totp-setup", flag.ContinueOnError)
	adminDB := fs.String("admin-db", cfg.AdminDBPath, "后台管理库路径")
	username := fs.String("user", "", "目标管理员用户名")
	issuer := fs.String("issuer", "TianWenAdmin", "认证器签发方标识")

	if err := fs.Parse(args); err != nil {
		return err
	}

	cleanUser := strings.TrimSpace(*username)
	if cleanUser == "" {
		return errors.New("请通过 --user 指定目标管理员用户名")
	}

	authStore, err := OpenAuthStore(*adminDB)
	if err != nil {
		return err
	}
	defer func() { _ = authStore.Close() }()

	secret, uri, err := authStore.SetupAdminTOTP(cleanUser, *issuer)
	if err != nil {
		return err
	}

	_, _ = authStore.RecordAudit(AuditEntry{
		AdminUsername: "cli",
		ClientIP:      "local",
		Action:        "cli.totp_setup",
		TargetType:    "admin",
		TargetID:      cleanUser,
		Detail:        map[string]any{"issuer": strings.TrimSpace(*issuer)},
	})

	fmt.Printf("已为管理员 %s 启用 TOTP 双因素认证（请妥善离线保存以下密钥，关闭终端后不再回显）:\n", cleanUser)
	fmt.Printf("  Base32 密钥: %s\n", secret)
	fmt.Printf("  otpauth URI: %s\n", uri)
	return nil
}

func runTOTPDisable(args []string) error {
	cfg, _, err := LoadRuntimeConfig()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("totp-disable", flag.ContinueOnError)
	adminDB := fs.String("admin-db", cfg.AdminDBPath, "后台管理库路径")
	username := fs.String("user", "", "目标管理员用户名")

	if err := fs.Parse(args); err != nil {
		return err
	}

	cleanUser := strings.TrimSpace(*username)
	if cleanUser == "" {
		return errors.New("请通过 --user 指定目标管理员用户名")
	}

	authStore, err := OpenAuthStore(*adminDB)
	if err != nil {
		return err
	}
	defer func() { _ = authStore.Close() }()

	if err := authStore.DisableAdminTOTP(cleanUser); err != nil {
		return err
	}

	_, _ = authStore.RecordAudit(AuditEntry{
		AdminUsername: "cli",
		ClientIP:      "local",
		Action:        "cli.totp_disable",
		TargetType:    "admin",
		TargetID:      cleanUser,
		Detail:        nil,
	})

	fmt.Printf("已关闭管理员 %s 的 TOTP 双因素认证。\n", cleanUser)
	return nil
}

func runListAdmins(args []string) error {
	cfg, _, err := LoadRuntimeConfig()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("list-admins", flag.ContinueOnError)
	adminDB := fs.String("admin-db", cfg.AdminDBPath, "后台管理库路径")

	if err := fs.Parse(args); err != nil {
		return err
	}

	authStore, err := OpenAuthStore(*adminDB)
	if err != nil {
		return err
	}
	defer func() { _ = authStore.Close() }()

	admins, err := authStore.ListAdmins()
	if err != nil {
		return err
	}

	if len(admins) == 0 {
		fmt.Println("当前管理库中没有管理员账号。")
		return nil
	}

	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tUSERNAME\tROLE\tTOTP\tSTATUS\tFAILED\tLAST_LOGIN\tLAST_IP")
	now := time.Now().UnixMilli()
	for _, u := range admins {
		status := "active"
		if u.Disabled {
			status = "disabled"
		} else if u.LockedUntil > now {
			status = "locked"
		}
		totp := "off"
		if u.TOTPEnabled {
			totp = "on"
		}
		lastLogin := "-"
		if u.LastLoginAt > 0 {
			lastLogin = time.UnixMilli(u.LastLoginAt).Local().Format("2006-01-02 15:04:05")
		}
		lastIP := u.LastLoginIP
		if lastIP == "" {
			lastIP = "-"
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%d\t%s\t%s\n",
			u.AdminID, u.Username, u.Role, totp, status, u.FailedAttempts, lastLogin, lastIP)
	}
	return tw.Flush()
}

func runDisableAdmin(args []string) error {
	cfg, _, err := LoadRuntimeConfig()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("disable-admin", flag.ContinueOnError)
	adminDB := fs.String("admin-db", cfg.AdminDBPath, "后台管理库路径")
	username := fs.String("user", "", "目标管理员用户名")

	if err := fs.Parse(args); err != nil {
		return err
	}

	cleanUser := strings.TrimSpace(*username)
	if cleanUser == "" {
		return errors.New("请通过 --user 指定目标管理员用户名")
	}

	authStore, err := OpenAuthStore(*adminDB)
	if err != nil {
		return err
	}
	defer func() { _ = authStore.Close() }()

	if err := authStore.SetAdminDisabled(cleanUser, true); err != nil {
		return err
	}

	_, _ = authStore.RecordAudit(AuditEntry{
		AdminUsername: "cli",
		ClientIP:      "local",
		Action:        "cli.disable_admin",
		TargetType:    "admin",
		TargetID:      cleanUser,
		Detail:        map[string]any{"sessions_revoked": true},
	})

	fmt.Printf("管理员 %s 已禁用，其全部活跃会话已吊销。\n", cleanUser)
	return nil
}

func runEnableAdmin(args []string) error {
	cfg, _, err := LoadRuntimeConfig()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("enable-admin", flag.ContinueOnError)
	adminDB := fs.String("admin-db", cfg.AdminDBPath, "后台管理库路径")
	username := fs.String("user", "", "目标管理员用户名")

	if err := fs.Parse(args); err != nil {
		return err
	}

	cleanUser := strings.TrimSpace(*username)
	if cleanUser == "" {
		return errors.New("请通过 --user 指定目标管理员用户名")
	}

	authStore, err := OpenAuthStore(*adminDB)
	if err != nil {
		return err
	}
	defer func() { _ = authStore.Close() }()

	if err := authStore.SetAdminDisabled(cleanUser, false); err != nil {
		return err
	}
	if err := authStore.UnlockAdmin(cleanUser); err != nil {
		return err
	}

	_, _ = authStore.RecordAudit(AuditEntry{
		AdminUsername: "cli",
		ClientIP:      "local",
		Action:        "cli.enable_admin",
		TargetType:    "admin",
		TargetID:      cleanUser,
		Detail:        map[string]any{"unlocked": true},
	})

	fmt.Printf("管理员 %s 已重新启用并解除锁定。\n", cleanUser)
	return nil
}

func runVerifyAudit(args []string) error {
	cfg, _, err := LoadRuntimeConfig()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("verify-audit", flag.ContinueOnError)
	adminDB := fs.String("admin-db", cfg.AdminDBPath, "后台管理库路径")

	if err := fs.Parse(args); err != nil {
		return err
	}

	authStore, err := OpenAuthStore(*adminDB)
	if err != nil {
		return err
	}
	defer func() { _ = authStore.Close() }()

	valid, detail, err := authStore.VerifyAuditChain()
	if err != nil {
		return err
	}
	if !valid {
		return fmt.Errorf("审计日志哈希链校验失败: %s", detail)
	}

	_, total, err := authStore.ListAuditLogs(AuditLogFilter{Page: 1, PageSize: 1})
	if err != nil {
		return err
	}
	fmt.Printf("审计日志哈希链校验通过（共 %d 条记录，未发现篡改或断链）。\n", total)
	return nil
}

func runBackup(args []string) error {
	cfg, _, err := LoadRuntimeConfig()
	if err != nil {
		return err
	}

	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	gameDB := fs.String("game-db", cfg.GameDBPath, "游戏数据库路径")
	adminDB := fs.String("admin-db", cfg.AdminDBPath, "后台管理库路径（存在时追加审计记录）")
	outDir := fs.String("dir", cfg.BackupDir, "备份输出目录（与 --out 二选一）")
	outFile := fs.String("out", "", "备份输出文件路径（留空则自动生成 tianwen_YYYYMMDD_HHMMSS.db）")

	if err := fs.Parse(args); err != nil {
		return err
	}

	destPath := strings.TrimSpace(*outFile)
	if destPath == "" {
		dir := strings.TrimSpace(*outDir)
		if dir == "" {
			dir = "."
		}
		filename := fmt.Sprintf("tianwen_%s.db", time.Now().Format("20060102_150405"))
		destPath = filepath.Join(filepath.Clean(dir), filename)
	}
	destPath = filepath.Clean(destPath)

	gameStore, err := storage.OpenSQLite(*gameDB)
	if err != nil {
		return fmt.Errorf("打开游戏数据库失败: %w", err)
	}
	defer func() { _ = gameStore.Close() }()

	if err := gameStore.BackupToFile(destPath); err != nil {
		return err
	}

	var sizeBytes int64
	if fi, err := os.Stat(destPath); err == nil {
		sizeBytes = fi.Size()
	}

	if fi, err := os.Stat(*adminDB); err == nil && !fi.IsDir() {
		if authStore, openErr := OpenAuthStore(*adminDB); openErr == nil {
			_, _ = authStore.RecordAudit(AuditEntry{
				AdminUsername: "cli",
				ClientIP:      "local",
				Action:        "cli.backup",
				TargetType:    "database",
				TargetID:      filepath.Base(destPath),
				Detail: map[string]any{
					"filename":   filepath.Base(destPath),
					"size_bytes": sizeBytes,
				},
			})
			_ = authStore.Close()
		}
	}

	fmt.Printf("游戏数据库备份完成: path=%s size=%d bytes\n", destPath, sizeBytes)
	return nil
}

func readAdminPassword(fromStdin bool, prompt string) (string, error) {
	reader := bufio.NewReader(os.Stdin)

	if fromStdin {
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("读取标准输入密码失败: %w", err)
		}
		pwd := strings.TrimRight(line, "\r\n")
		if pwd == "" {
			return "", errors.New("从标准输入读取到的密码为空")
		}
		return pwd, nil
	}

	fmt.Fprint(os.Stderr, prompt)
	line1, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("读取密码输入失败: %w", err)
	}
	pwd1 := strings.TrimRight(line1, "\r\n")
	if pwd1 == "" {
		return "", errors.New("密码不能为空")
	}

	fmt.Fprint(os.Stderr, "请再次输入密码确认: ")
	line2, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("读取确认密码失败: %w", err)
	}
	pwd2 := strings.TrimRight(line2, "\r\n")
	if pwd1 != pwd2 {
		return "", errors.New("两次输入的密码不一致")
	}
	return pwd1, nil
}
