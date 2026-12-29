package app

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"tw_wind/config"
	"tw_wind/lib/skill"
	"tw_wind/lib/storage"
	"tw_wind/lib/user"
)

// GlobalStore 全局数据库存储实例
var GlobalStore storage.Store

// Runtime 服务端运行时依赖集合
type Runtime struct {
	mu            sync.RWMutex
	Store         storage.Store
	Players       *PlayerManager
	Maps          *MapManager
	SceneHub      *SceneBroadcastHub
	SparHub       *SparInviteHub
	TeamHub       *TeamHub
	TowerHub      *TowerHub
	SixiangHub    *SixiangHub
	ChatItemLinks *chatItemLinkStore
}

// DefaultRuntime 默认运行时实例，指向包级共享组件
var DefaultRuntime = &Runtime{
	Players:       OnlinePlayers,
	Maps:          GlobalMaps,
	SceneHub:      GlobalSceneHub,
	SparHub:       GlobalSparHub,
	TeamHub:       GlobalTeamHub,
	TowerHub:      GlobalTowerHub,
	SixiangHub:    GlobalSixiangHub,
	ChatItemLinks: GlobalChatItemLinks,
}

// SetStore 设置存储后端；为默认运行时时同步更新全局存储
func (r *Runtime) SetStore(s storage.Store) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.Store = s
	if r == DefaultRuntime {
		GlobalStore = s
	}
	r.mu.Unlock()

	if r == DefaultRuntime {
		user.SetDefaultStore(s)
	}
}

// getGlobalStore 线程安全读取默认运行时的全局存储引用
func getGlobalStore() storage.Store {
	DefaultRuntime.mu.RLock()
	store := DefaultRuntime.Store
	if store == nil {
		store = GlobalStore
	}
	DefaultRuntime.mu.RUnlock()
	return store
}

// ResetHubs 清空场景、切磋、组队与聊天物品链接缓存
func (r *Runtime) ResetHubs() {
	if r == nil {
		return
	}
	if r.SceneHub != nil {
		r.SceneHub.Reset()
	}
	if r.SparHub != nil {
		r.SparHub.Reset()
	}
	if r.TeamHub != nil {
		r.TeamHub.Reset()
	}
	if r.TowerHub != nil {
		r.TowerHub.Reset()
	}
	if r.SixiangHub != nil {
		r.SixiangHub.Reset()
	}
	if r.ChatItemLinks != nil {
		r.ChatItemLinks.Reset()
	}
}

// Close 断开所有在线会话并关闭存储连接
func (r *Runtime) Close() error {
	if r == nil {
		return nil
	}
	if r.Players != nil {
		r.Players.CloseAllSessions()
	}
	if r.TowerHub != nil {
		r.TowerHub.Reset()
	}
	if r.SixiangHub != nil {
		r.SixiangHub.Reset()
	}

	r.mu.Lock()
	store := r.Store
	if store == nil && r == DefaultRuntime {
		store = GlobalStore
	}
	r.Store = nil
	if r == DefaultRuntime {
		GlobalStore = nil
	}
	r.mu.Unlock()

	if r == DefaultRuntime {
		user.SetDefaultStore(nil)
	}
	if store != nil {
		return store.Close()
	}
	return nil
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// RunHooks 服务端生命周期钩子，供程序入口在存储与主通信服务就绪后挂载同进程扩展服务
type RunHooks struct {
	OnReady func(ctx context.Context, dbPath string, store storage.Store) (cleanup func(), err error)
}

// Run 初始化配置与数据库，启动服务并等待停服信号
func Run() error {
	return RunWithHooks(RunHooks{})
}

// RunWithHooks 初始化配置与数据库，启动主通信服务并按生命周期钩子托管同进程扩展服务
func RunWithHooks(hooks RunHooks) error {
	log.Println("[app] 服务启动中...")

	if err := config.InitSkills(); err != nil {
		log.Printf("[config] 加载技能配置失败: %v", err)
	}
	skill.SyncCatalogFromConfig()

	dbPath := envOrDefault("TW_DB_PATH", "data/tianwen.db")
	store, err := storage.OpenSQLite(dbPath)
	if err != nil {
		log.Printf("[db] 打开 sqlite 失败，改用内存模式: %v", err)
	} else {
		DefaultRuntime.SetStore(store)
		_, _ = LoadMaintenanceConfig(store)
		_, _ = LoadFubenResetConfig(store)
		log.Printf("[db] sqlite 已就绪 (WAL): %s", dbPath)
	}

	httpAddr := envOrDefault("TW_HTTP_ADDR", ":5911")
	tcpAddr := envOrDefault("TW_TCP_ADDR", ":5912")
	httpSrv, tcpLn, err := StartCommunicationServers(httpAddr, tcpAddr)
	if err != nil {
		_ = DefaultRuntime.Close()
		return err
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	stopScheduler := StartAnnouncementScheduler(sigCtx, store)

	var cleanup func()
	if hooks.OnReady != nil {
		var hookErr error
		cleanup, hookErr = hooks.OnReady(sigCtx, dbPath, store)
		if hookErr != nil {
			stopScheduler()
			_ = tcpLn.Close()
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = httpSrv.Shutdown(shutdownCtx)
			_ = DefaultRuntime.Close()
			return hookErr
		}
	}

	<-sigCtx.Done()

	log.Println("[app] 收到停服信号，正在保存角色并关闭服务...")
	stopScheduler()
	if cleanup != nil {
		cleanup()
	}
	_ = tcpLn.Close()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("[http %s] 关闭超时: %v", httpAddr, err)
	}

	if err := DefaultRuntime.Close(); err != nil {
		log.Printf("[db] 关闭失败: %v", err)
	}
	return nil
}

// parseListenAddrs 拆分逗号分隔的监听地址，去除首尾空白并忽略重复项
func parseListenAddrs(raw string) []string {
	parts := strings.Split(raw, ",")
	addrs := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		addr := strings.TrimSpace(part)
		if addr == "" {
			continue
		}
		// 端口为 0 时每次监听都会分配随机端口，不参与去重
		_, port, err := net.SplitHostPort(addr)
		if err != nil || port != "0" {
			if _, ok := seen[addr]; ok {
				continue
			}
			seen[addr] = struct{}{}
		}
		addrs = append(addrs, addr)
	}
	return addrs
}

func closeListeners(lns []net.Listener) {
	for _, ln := range lns {
		if ln != nil {
			_ = ln.Close()
		}
	}
}

// StartCommunicationServers 监听指定 HTTP 与 TCP 地址并启动服务；httpAddr 支持逗号分隔多个监听地址
func StartCommunicationServers(httpAddr, tcpAddr string) (*http.Server, net.Listener, error) {
	httpAddrs := parseListenAddrs(httpAddr)
	if len(httpAddrs) == 0 {
		return nil, nil, errors.New("HTTP 监听地址不能为空")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", user.HandleLogin)
	mux.HandleFunc("/signup", user.HandleSignup)
	mux.HandleFunc("/register", user.HandleSignup)

	httpSrv := &http.Server{
		Addr:              httpAddrs[0],
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	httpLns := make([]net.Listener, 0, len(httpAddrs))
	for _, addr := range httpAddrs {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			closeListeners(httpLns)
			return nil, nil, err
		}
		httpLns = append(httpLns, ln)
	}

	tcpLn, err := net.Listen("tcp", strings.TrimSpace(tcpAddr))
	if err != nil {
		closeListeners(httpLns)
		return nil, nil, err
	}

	for i, ln := range httpLns {
		addr := httpAddrs[i]
		log.Printf("[http %s] 已启动", addr)
		go func(listener net.Listener, listenAddr string) {
			if err := httpSrv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("[http %s] 异常退出: %v", listenAddr, err)
			}
		}(ln, addr)
	}

	log.Printf("[tcp %s] 已启动", tcpAddr)
	go func() {
		backoff := 5 * time.Millisecond
		for {
			conn, err := tcpLn.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				log.Printf("[tcp %s] accept 失败: %v", tcpAddr, err)
				time.Sleep(backoff)
				if backoff < 500*time.Millisecond {
					backoff *= 2
				}
				continue
			}
			backoff = 5 * time.Millisecond
			go handleTCPConn(conn)
		}
	}()

	return httpSrv, tcpLn, nil
}

func handleTCPConn(conn net.Conn) {
	if tcpConn, ok := conn.(*net.TCPConn); ok {
		_ = tcpConn.SetNoDelay(true)
		_ = tcpConn.SetKeepAlive(true)
		_ = tcpConn.SetKeepAlivePeriod(15 * time.Second)
	}
	HandleGameConnection(conn)
}
