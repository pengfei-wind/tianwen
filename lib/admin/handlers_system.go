package admin

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"net/http"
	"tw_wind/lib/app"
	"tw_wind/lib/storage"
)

func (s *Server) handleSystemBroadcast(w http.ResponseWriter, r *http.Request) {
	var req systemBroadcastRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}

	msg := strings.TrimSpace(req.Message)
	if msg == "" {
		WriteError(w, http.StatusBadRequest, "invalid_message", "公告内容不能为空")
		return
	}
	if utf8.RuneCountInString(msg) > maxBroadcastMsgRunes {
		WriteError(w, http.StatusBadRequest, "invalid_message", fmt.Sprintf("公告内容不能超过 %d 个字符", maxBroadcastMsgRunes))
		return
	}

	mode, ok := app.NormalizeAnnouncementMode(req.Mode)
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_mode", "公告发送方式仅支持 trumpet、marquee、both、floating 或 system")
		return
	}

	notified := app.OnlinePlayers.BroadcastNotice(msg, mode)
	s.recordAudit(r, "system.broadcast", "system", mode, map[string]any{
		"message":         msg,
		"mode":            mode,
		"online_notified": notified,
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"online_notified": notified,
	})
}

type loginAnnouncementRequest struct {
	Enabled bool   `json:"enabled"`
	Message string `json:"message"`
	Mode    string `json:"mode"`
}

func (s *Server) handleGetLoginAnnouncement(w http.ResponseWriter, r *http.Request) {
	cfg, err := app.LoadLoginAnnouncement(s.gameStore)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "login_announcement_error", "读取登录自动传音配置失败")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"login_announcement": cfg,
	})
}

func (s *Server) handleUpdateLoginAnnouncement(w http.ResponseWriter, r *http.Request) {
	var req loginAnnouncementRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}

	msg := strings.TrimSpace(req.Message)
	if utf8.RuneCountInString(msg) > maxBroadcastMsgRunes {
		WriteError(w, http.StatusBadRequest, "invalid_message", fmt.Sprintf("公告内容不能超过 %d 个字符", maxBroadcastMsgRunes))
		return
	}
	if req.Enabled && msg == "" {
		WriteError(w, http.StatusBadRequest, "invalid_message", "开启登录自动传音时公告内容不能为空")
		return
	}

	mode, ok := app.NormalizeAnnouncementMode(req.Mode)
	if !ok {
		WriteError(w, http.StatusBadRequest, "invalid_mode", "公告发送方式仅支持 trumpet、marquee、both、floating 或 system")
		return
	}

	saved, err := app.SaveLoginAnnouncement(s.gameStore, app.LoginAnnouncementConfig{
		Enabled: req.Enabled,
		Message: msg,
		Mode:    mode,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "login_announcement_save_error", "保存登录自动传音配置失败")
		return
	}

	s.recordAudit(r, "system.login_announcement", "system", "login_announcement", map[string]any{
		"enabled": saved.Enabled,
		"mode":    saved.Mode,
		"message": saved.Message,
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"ok":                 true,
		"login_announcement": saved,
	})
}

type announcementTaskRequest struct {
	Name            string `json:"name"`
	TriggerType     string `json:"trigger_type"`
	ScheduleTime    string `json:"schedule_time"`
	IntervalMinutes int    `json:"interval_minutes"`
	Mode            string `json:"mode"`
	Message         string `json:"message"`
	Enabled         *bool  `json:"enabled"`
}

func (s *Server) handleListAnnouncementTasks(w http.ResponseWriter, r *http.Request) {
	tasks, err := s.gameStore.ListAnnouncementTasks()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "announcement_list_error", "读取定时公告任务失败")
		return
	}
	if tasks == nil {
		tasks = make([]*storage.AnnouncementTaskRecord, 0)
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"items": tasks,
	})
}

func (s *Server) handleCreateAnnouncementTask(w http.ResponseWriter, r *http.Request) {
	var req announcementTaskRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}

	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	rec := &storage.AnnouncementTaskRecord{
		Name:            req.Name,
		TriggerType:     req.TriggerType,
		ScheduleTime:    req.ScheduleTime,
		IntervalMinutes: req.IntervalMinutes,
		Mode:            req.Mode,
		Message:         req.Message,
		Enabled:         enabled,
	}
	if err := app.ValidateAnnouncementTask(rec); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_announcement_task", err.Error())
		return
	}

	created, err := s.gameStore.CreateAnnouncementTask(rec)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "announcement_create_error", "创建定时公告任务失败")
		return
	}

	s.recordAudit(r, "system.announcement.create", "announcement_task", strconv.FormatInt(created.TaskID, 10), map[string]any{
		"trigger_type":     created.TriggerType,
		"schedule_time":    created.ScheduleTime,
		"interval_minutes": created.IntervalMinutes,
		"mode":             created.Mode,
		"enabled":          created.Enabled,
		"message":          created.Message,
	})

	WriteJSON(w, http.StatusCreated, map[string]any{
		"task": created,
	})
}

func (s *Server) handleUpdateAnnouncementTask(w http.ResponseWriter, r *http.Request) {
	taskID, err := parsePathInt64(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	existing, err := s.gameStore.GetAnnouncementTask(taskID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "announcement_not_found", "指定公告任务不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "announcement_get_error", "查询公告任务失败")
		return
	}

	var req announcementTaskRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}

	enabled := existing.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	next := &storage.AnnouncementTaskRecord{
		TaskID:          existing.TaskID,
		Name:            req.Name,
		TriggerType:     req.TriggerType,
		ScheduleTime:    req.ScheduleTime,
		IntervalMinutes: req.IntervalMinutes,
		Mode:            req.Mode,
		Message:         req.Message,
		Enabled:         enabled,
		LastTriggeredAt: existing.LastTriggeredAt,
		CreatedAt:       existing.CreatedAt,
	}
	if err := app.ValidateAnnouncementTask(next); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_announcement_task", err.Error())
		return
	}

	if next.TriggerType == app.AnnouncementTriggerOnce && (next.ScheduleTime != existing.ScheduleTime || (next.Enabled && !existing.Enabled)) {
		next.LastTriggeredAt = 0
	} else if next.TriggerType == app.AnnouncementTriggerDaily && next.ScheduleTime != existing.ScheduleTime {
		next.LastTriggeredAt = 0
	} else if next.TriggerType != existing.TriggerType {
		next.LastTriggeredAt = 0
	}

	updated, err := s.gameStore.UpdateAnnouncementTask(next)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "announcement_not_found", "指定公告任务不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "announcement_update_error", "更新定时公告任务失败")
		return
	}

	s.recordAudit(r, "system.announcement.update", "announcement_task", strconv.FormatInt(updated.TaskID, 10), map[string]any{
		"trigger_type":     updated.TriggerType,
		"schedule_time":    updated.ScheduleTime,
		"interval_minutes": updated.IntervalMinutes,
		"mode":             updated.Mode,
		"enabled":          updated.Enabled,
		"message":          updated.Message,
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"task": updated,
	})
}

func (s *Server) handleRunAnnouncementTask(w http.ResponseWriter, r *http.Request) {
	taskID, err := parsePathInt64(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	task, err := s.gameStore.GetAnnouncementTask(taskID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "announcement_not_found", "指定公告任务不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "announcement_get_error", "查询公告任务失败")
		return
	}

	notified := app.OnlinePlayers.BroadcastNotice(task.Message, task.Mode)
	s.recordAudit(r, "system.announcement.run", "announcement_task", strconv.FormatInt(task.TaskID, 10), map[string]any{
		"mode":            task.Mode,
		"message":         task.Message,
		"online_notified": notified,
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"online_notified": notified,
	})
}

func (s *Server) handleDeleteAnnouncementTask(w http.ResponseWriter, r *http.Request) {
	taskID, err := parsePathInt64(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	if err := s.gameStore.DeleteAnnouncementTask(taskID); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "announcement_not_found", "指定公告任务不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "announcement_delete_error", "删除定时公告任务失败")
		return
	}

	s.recordAudit(r, "system.announcement.delete", "announcement_task", strconv.FormatInt(taskID, 10), nil)
	WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type kickOnlineRequest struct {
	AccountID int64  `json:"account_id"`
	Reason    string `json:"reason"`
}

func (s *Server) handleKickOnlinePlayer(w http.ResponseWriter, r *http.Request) {
	var req kickOnlineRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.AccountID <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid_account_id", "账号 ID 必须为正整数")
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(reason) > maxKickReasonRunes {
		WriteError(w, http.StatusBadRequest, "invalid_reason", fmt.Sprintf("踢下线提示不能超过 %d 个字符", maxKickReasonRunes))
		return
	}

	kicked := app.OnlinePlayers.KickAccountWithReason(req.AccountID, reason)
	s.recordAudit(r, "online.kick", "account", strconv.FormatInt(req.AccountID, 10), map[string]any{
		"kicked": kicked,
		"reason": reason,
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"kicked": kicked,
	})
}

type kickAllOnlineRequest struct {
	Confirm string `json:"confirm"`
	Reason  string `json:"reason"`
}

func (s *Server) handleKickAllOnlinePlayers(w http.ResponseWriter, r *http.Request) {
	var req kickAllOnlineRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Confirm) != "KICK_ALL" {
		WriteError(w, http.StatusBadRequest, "confirm_mismatch", "二次确认口令必须填写 KICK_ALL")
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(reason) > maxKickReasonRunes {
		WriteError(w, http.StatusBadRequest, "invalid_reason", fmt.Sprintf("踢下线提示不能超过 %d 个字符", maxKickReasonRunes))
		return
	}

	count := app.OnlinePlayers.KickAllWithReason(reason)
	s.recordAudit(r, "online.kick_all", "system", "all", map[string]any{
		"kicked_count": count,
		"reason":       reason,
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"kicked_count": count,
	})
}
