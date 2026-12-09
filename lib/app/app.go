package app

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"tw_wind/config"
	"tw_wind/lib/storage"
)

// GlobalStore 全局数据库存储实例
var GlobalStore storage.Store

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// Run 初始化配置与数据库，启动服务并等待停服信号
func Run() error {
	log.Println("[app] 服务启动中...")

	if err := config.InitSkills(); err != nil {
		log.Printf("[config] 加载技能配置失败: %v", err)
	}
	SyncCatalogFromConfig()

	dbPath := envOrDefault("TW_DB_PATH", "data/tianwen.db")
	store, err := storage.OpenSQLite(dbPath)
	if err != nil {
		log.Printf("[db] 打开 sqlite 失败，改用内存模式: %v", err)
	} else {
		DefaultRuntime.SetStore(store)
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
	<-sigCtx.Done()

	log.Println("[app] 收到停服信号，正在保存角色并关闭服务...")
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
