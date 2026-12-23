package announce

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"tw_wind/lib/storage"
)

const (
	TriggerDaily    = "daily"
	TriggerOnce     = "once"
	TriggerInterval = "interval"
	TriggerLogin    = "login"

	// SettingKeyLoginAnnouncement 登录自动公告在 server_settings 表中的配置键
	SettingKeyLoginAnnouncement = "login_announcement"

	maxTaskNameRunes = 40
	maxTaskMsgRunes  = 200
	maxIntervalMin   = 1440
	schedulerTick    = 15 * time.Second
)

// BroadcastFunc 公告触发时的广播回调，由应用层注入
type BroadcastFunc func(message, mode string)

// LoginConfig 玩家登录进入世界时自动下发的公告配置
type LoginConfig struct {
	Enabled   bool   `json:"enabled"`
	Message   string `json:"message"`
	Mode      string `json:"mode"`
	UpdatedAt int64  `json:"updated_at"`
}

var (
	loginCfgMu     sync.RWMutex
	loginCfgCache  = LoginConfig{Mode: "trumpet"}
	loginCfgCached bool
)

// NormalizeMode 校验并规范化公告下发方式，空值默认为 trumpet
func NormalizeMode(mode string) (string, bool) {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		return "trumpet", true
	}
	switch m {
	case "trumpet", "marquee", "both", "floating", "system":
		return m, true
	default:
		return "", false
	}
}

// SetLoginConfig 更新内存中的登录自动公告缓存
func SetLoginConfig(cfg LoginConfig) {
	cfg.Message = strings.TrimSpace(cfg.Message)
	mode, ok := NormalizeMode(cfg.Mode)
	if !ok {
		mode = "trumpet"
	}
	cfg.Mode = mode
	loginCfgMu.Lock()
	loginCfgCache = cfg
	loginCfgCached = true
	loginCfgMu.Unlock()
}

// ResetLoginConfigCache 清空内存中的登录自动公告缓存
func ResetLoginConfigCache() {
	loginCfgMu.Lock()
	loginCfgCache = LoginConfig{Mode: "trumpet"}
	loginCfgCached = false
	loginCfgMu.Unlock()
}

// LoadLoginConfig 从数据库读取登录自动公告配置，未配置时返回默认值
func LoadLoginConfig(store storage.Store) (LoginConfig, error) {
	cfg := LoginConfig{Mode: "trumpet"}
	if store == nil {
		return cfg, nil
	}
	raw, updatedAt, err := store.GetServerSetting(SettingKeyLoginAnnouncement)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return cfg, nil
		}
		return cfg, err
	}
	if strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			return LoginConfig{Mode: "trumpet", UpdatedAt: updatedAt}, err
		}
	}
	cfg.Message = strings.TrimSpace(cfg.Message)
	mode, ok := NormalizeMode(cfg.Mode)
	if !ok {
		mode = "trumpet"
	}
	cfg.Mode = mode
	if cfg.UpdatedAt == 0 {
		cfg.UpdatedAt = updatedAt
	}
	return cfg, nil
}

// SaveLoginConfig 持久化登录自动公告配置并刷新内存缓存
func SaveLoginConfig(store storage.Store, cfg LoginConfig) (LoginConfig, error) {
	cfg.Message = strings.TrimSpace(cfg.Message)
	mode, ok := NormalizeMode(cfg.Mode)
	if !ok {
		mode = "trumpet"
	}
	cfg.Mode = mode
	cfg.UpdatedAt = time.Now().UnixMilli()
	if store != nil {
		data, err := json.Marshal(cfg)
		if err != nil {
			return cfg, err
		}
		if err := store.SetServerSetting(SettingKeyLoginAnnouncement, string(data)); err != nil {
			return cfg, err
		}
	}
	SetLoginConfig(cfg)
	return cfg, nil
}

// GetActiveLoginConfig 获取当前生效的登录自动公告配置
func GetActiveLoginConfig(store storage.Store) LoginConfig {
	if store != nil {
		if cfg, err := LoadLoginConfig(store); err == nil {
			if cfg.UpdatedAt > 0 || cfg.Enabled || cfg.Message != "" {
				return cfg
			}
		}
	}
	loginCfgMu.RLock()
	cached := loginCfgCached
	cfg := loginCfgCache
	loginCfgMu.RUnlock()
	if cached {
		return cfg
	}
	return LoginConfig{Mode: "trumpet"}
}

// DeliverLoginNotices 收集并按序回调所有应于登录时下发的自动公告，并自动去重
func DeliverLoginNotices(store storage.Store, send func(message, mode string)) {
	if send == nil {
		return
	}
	sentMessages := make(map[string]struct{})
	if store != nil {
		tasks, err := store.ListAnnouncementTasks()
		if err == nil {
			for _, task := range tasks {
				if task == nil || !task.Enabled || task.TriggerType != TriggerLogin {
					continue
				}
				msg := strings.TrimSpace(task.Message)
				if msg == "" {
					continue
				}
				mode, ok := NormalizeMode(task.Mode)
				if !ok {
					mode = "trumpet"
				}
				send(msg, mode)
				sentMessages[mode+"\x00"+msg] = struct{}{}
			}
		}
	}

	cfg := GetActiveLoginConfig(store)
	msg := strings.TrimSpace(cfg.Message)
	if !cfg.Enabled || msg == "" {
		return
	}
	mode, ok := NormalizeMode(cfg.Mode)
	if !ok {
		mode = "trumpet"
	}
	if _, dup := sentMessages[mode+"\x00"+msg]; dup {
		return
	}
	send(msg, mode)
}

// ValidateTask 校验并规范化公告任务字段
func ValidateTask(rec *storage.AnnouncementTaskRecord) error {
	if rec == nil {
		return fmt.Errorf("公告任务不能为空")
	}

	rec.Name = strings.TrimSpace(rec.Name)
	if utf8.RuneCountInString(rec.Name) > maxTaskNameRunes {
		return fmt.Errorf("任务名称不能超过 %d 个字符", maxTaskNameRunes)
	}

	rec.Message = strings.TrimSpace(rec.Message)
	if rec.Message == "" {
		return fmt.Errorf("公告内容不能为空")
	}
	if utf8.RuneCountInString(rec.Message) > maxTaskMsgRunes {
		return fmt.Errorf("公告内容不能超过 %d 个字符", maxTaskMsgRunes)
	}

	mode, ok := NormalizeMode(rec.Mode)
	if !ok {
		return fmt.Errorf("公告发送方式仅支持 trumpet、marquee、both、floating 或 system")
	}
	rec.Mode = mode

	rec.TriggerType = strings.ToLower(strings.TrimSpace(rec.TriggerType))
	rec.ScheduleTime = strings.TrimSpace(rec.ScheduleTime)

	switch rec.TriggerType {
	case TriggerDaily:
		parsed, err := parseDailyScheduleTime(rec.ScheduleTime)
		if err != nil {
			return fmt.Errorf("每天定时时间格式须为 HH:MM")
		}
		rec.ScheduleTime = fmt.Sprintf("%02d:%02d", parsed.Hour(), parsed.Minute())
		rec.IntervalMinutes = 0

	case TriggerOnce:
		parsed, err := parseOnceScheduleTime(rec.ScheduleTime, time.Local)
		if err != nil {
			return fmt.Errorf("单次定时时间格式须为 YYYY-MM-DD HH:MM")
		}
		rec.ScheduleTime = parsed.Format("2006-01-02 15:04")
		rec.IntervalMinutes = 0

	case TriggerInterval:
		if rec.IntervalMinutes < 1 || rec.IntervalMinutes > maxIntervalMin {
			return fmt.Errorf("间隔分钟须在 1 到 %d 之间", maxIntervalMin)
		}
		rec.ScheduleTime = ""

	case TriggerLogin:
		rec.ScheduleTime = ""
		rec.IntervalMinutes = 0

	default:
		return fmt.Errorf("触发类型仅支持 daily、once、interval 或 login")
	}

	return nil
}

func parseDailyScheduleTime(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if t, err := time.Parse("15:04", s); err == nil {
		return t, nil
	}
	return time.Parse("3:04", s)
}

func parseOnceScheduleTime(raw string, loc *time.Location) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if loc == nil {
		loc = time.Local
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04", s, loc); err == nil {
		return t, nil
	}
	return time.ParseInLocation("2006-01-02T15:04", s, loc)
}

func isTaskDue(task *storage.AnnouncementTaskRecord, now time.Time) (due bool, disableAfter bool) {
	if task == nil || !task.Enabled || strings.TrimSpace(task.Message) == "" {
		return false, false
	}

	switch task.TriggerType {
	case TriggerDaily:
		parsed, err := parseDailyScheduleTime(task.ScheduleTime)
		if err != nil {
			return false, false
		}
		todayTarget := time.Date(now.Year(), now.Month(), now.Day(), parsed.Hour(), parsed.Minute(), 0, 0, now.Location())
		if now.Before(todayTarget) {
			return false, false
		}
		if task.LastTriggeredAt >= todayTarget.UnixMilli() {
			return false, false
		}
		return true, false

	case TriggerOnce:
		if task.LastTriggeredAt > 0 {
			return false, false
		}
		target, err := parseOnceScheduleTime(task.ScheduleTime, now.Location())
		if err != nil {
			return false, false
		}
		if !now.Before(target) {
			return true, true
		}
		return false, false

	case TriggerInterval:
		if task.IntervalMinutes <= 0 {
			return false, false
		}
		intervalMs := int64(task.IntervalMinutes) * int64(time.Minute/time.Millisecond)
		base := task.LastTriggeredAt
		if base == 0 {
			base = task.UpdatedAt
		}
		if base == 0 {
			base = task.CreatedAt
		}
		if now.UnixMilli()-base >= intervalMs {
			return true, false
		}
		return false, false

	default:
		return false, false
	}
}

// TickTasks 检查并执行到期定时公告任务，返回本次触发数量
func TickTasks(store storage.Store, now time.Time, broadcast BroadcastFunc) int {
	if store == nil {
		return 0
	}
	tasks, err := store.ListAnnouncementTasks()
	if err != nil {
		log.Printf("[announce] 读取定时任务列表失败: %v", err)
		return 0
	}

	triggered := 0
	for _, task := range tasks {
		due, disableAfter := isTaskDue(task, now)
		if !due {
			continue
		}
		if broadcast != nil {
			broadcast(task.Message, task.Mode)
		}
		if err := store.MarkAnnouncementTaskTriggered(task.TaskID, now.UnixMilli(), disableAfter); err != nil {
			log.Printf("[announce] 更新任务触发时间失败 (id=%d): %v", task.TaskID, err)
		}
		triggered++
	}
	return triggered
}

// StartScheduler 启动后台定时公告调度器并返回停止函数
func StartScheduler(ctx context.Context, store storage.Store, broadcast BroadcastFunc) func() {
	if store == nil {
		return func() {}
	}
	schedCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)
		TickTasks(store, time.Now(), broadcast)

		ticker := time.NewTicker(schedulerTick)
		defer ticker.Stop()

		for {
			select {
			case <-schedCtx.Done():
				return
			case now := <-ticker.C:
				TickTasks(store, now, broadcast)
			}
		}
	}()

	return func() {
		cancel()
		<-done
	}
}
