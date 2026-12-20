package app

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"tw_wind/lib/storage"
)

const (
	AnnouncementTriggerDaily    = "daily"
	AnnouncementTriggerOnce     = "once"
	AnnouncementTriggerInterval = "interval"
	AnnouncementTriggerLogin    = "login"

	maxAnnouncementTaskNameRunes = 40
	maxAnnouncementTaskMsgRunes  = 200
	maxAnnouncementIntervalMin   = 1440
	announcementSchedulerTick    = 15 * time.Second
)

// ValidateAnnouncementTask 校验并规范化公告任务字段
func ValidateAnnouncementTask(rec *storage.AnnouncementTaskRecord) error {
	if rec == nil {
		return fmt.Errorf("公告任务不能为空")
	}

	rec.Name = strings.TrimSpace(rec.Name)
	if utf8.RuneCountInString(rec.Name) > maxAnnouncementTaskNameRunes {
		return fmt.Errorf("任务名称不能超过 %d 个字符", maxAnnouncementTaskNameRunes)
	}

	rec.Message = strings.TrimSpace(rec.Message)
	if rec.Message == "" {
		return fmt.Errorf("公告内容不能为空")
	}
	if utf8.RuneCountInString(rec.Message) > maxAnnouncementTaskMsgRunes {
		return fmt.Errorf("公告内容不能超过 %d 个字符", maxAnnouncementTaskMsgRunes)
	}

	mode, ok := NormalizeAnnouncementMode(rec.Mode)
	if !ok {
		return fmt.Errorf("公告发送方式仅支持 trumpet、marquee、both、floating 或 system")
	}
	rec.Mode = mode

	rec.TriggerType = strings.ToLower(strings.TrimSpace(rec.TriggerType))
	rec.ScheduleTime = strings.TrimSpace(rec.ScheduleTime)

	switch rec.TriggerType {
	case AnnouncementTriggerDaily:
		parsed, err := parseDailyScheduleTime(rec.ScheduleTime)
		if err != nil {
			return fmt.Errorf("每天定时时间格式须为 HH:MM")
		}
		rec.ScheduleTime = fmt.Sprintf("%02d:%02d", parsed.Hour(), parsed.Minute())
		rec.IntervalMinutes = 0

	case AnnouncementTriggerOnce:
		parsed, err := parseOnceScheduleTime(rec.ScheduleTime, time.Local)
		if err != nil {
			return fmt.Errorf("单次定时时间格式须为 YYYY-MM-DD HH:MM")
		}
		rec.ScheduleTime = parsed.Format("2006-01-02 15:04")
		rec.IntervalMinutes = 0

	case AnnouncementTriggerInterval:
		if rec.IntervalMinutes < 1 || rec.IntervalMinutes > maxAnnouncementIntervalMin {
			return fmt.Errorf("间隔分钟须在 1 到 %d 之间", maxAnnouncementIntervalMin)
		}
		rec.ScheduleTime = ""

	case AnnouncementTriggerLogin:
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

func isAnnouncementTaskDue(task *storage.AnnouncementTaskRecord, now time.Time) (due bool, disableAfter bool) {
	if task == nil || !task.Enabled || strings.TrimSpace(task.Message) == "" {
		return false, false
	}

	switch task.TriggerType {
	case AnnouncementTriggerDaily:
		parsed, err := parseDailyScheduleTime(task.ScheduleTime)
		if err != nil {
			return false, false
		}
		if now.Hour() != parsed.Hour() || now.Minute() != parsed.Minute() {
			return false, false
		}
		if task.LastTriggeredAt > 0 {
			last := time.UnixMilli(task.LastTriggeredAt).In(now.Location())
			if last.Year() == now.Year() &&
				last.Month() == now.Month() &&
				last.Day() == now.Day() &&
				last.Hour() == now.Hour() &&
				last.Minute() == now.Minute() {
				return false, false
			}
		}
		return true, false

	case AnnouncementTriggerOnce:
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

	case AnnouncementTriggerInterval:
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

// TickAnnouncementTasks 检查并执行到期定时公告任务，返回本次触发数量
func TickAnnouncementTasks(store storage.Store, now time.Time) int {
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
		due, disableAfter := isAnnouncementTaskDue(task, now)
		if !due {
			continue
		}
		OnlinePlayers.BroadcastNotice(task.Message, task.Mode)
		if err := store.MarkAnnouncementTaskTriggered(task.TaskID, now.UnixMilli(), disableAfter); err != nil {
			log.Printf("[announce] 更新任务触发时间失败 (id=%d): %v", task.TaskID, err)
		}
		triggered++
	}
	return triggered
}

// StartAnnouncementScheduler 启动后台定时公告调度器并返回停止函数
func StartAnnouncementScheduler(ctx context.Context, store storage.Store) func() {
	if store == nil {
		return func() {}
	}
	schedCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)
		TickAnnouncementTasks(store, time.Now())

		ticker := time.NewTicker(announcementSchedulerTick)
		defer ticker.Stop()

		for {
			select {
			case <-schedCtx.Done():
				return
			case now := <-ticker.C:
				TickAnnouncementTasks(store, now)
			}
		}
	}()

	return func() {
		cancel()
		<-done
	}
}
