package admin

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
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

type maintenanceUpdateRequest struct {
	Enabled bool   `json:"enabled"`
	Message string `json:"message"`
}

func (s *Server) handleGetMaintenance(w http.ResponseWriter, r *http.Request) {
	cfg, err := app.LoadMaintenanceConfig(s.gameStore)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "maintenance_load_error", "读取服务器维护状态失败")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"maintenance": cfg,
	})
}

func (s *Server) handleUpdateMaintenance(w http.ResponseWriter, r *http.Request) {
	var req maintenanceUpdateRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	msg := strings.TrimSpace(req.Message)
	if utf8.RuneCountInString(msg) > maxBroadcastMsgRunes {
		WriteError(w, http.StatusBadRequest, "invalid_message", fmt.Sprintf("维护提示不能超过 %d 个字符", maxBroadcastMsgRunes))
		return
	}

	cfg, kicked, err := app.SaveMaintenanceConfig(s.gameStore, req.Enabled, msg)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "maintenance_save_error", "更新服务器维护状态失败")
		return
	}
	s.recordAudit(r, "system.maintenance", "system", "maintenance", map[string]any{
		"enabled":      cfg.Enabled,
		"message":      cfg.Message,
		"kicked_count": kicked,
	})
	WriteJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"maintenance":  cfg,
		"kicked_count": kicked,
	})
}

type fubenResetRequest struct {
	CharID    int32  `json:"char_id"`
	ResetAt   int64  `json:"reset_at"`
	ResetTime string `json:"reset_time"`
}

func parseAdminResetTime(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02T15:04",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, trimmed, time.Local); err == nil {
			return t.Unix(), nil
		}
	}
	return 0, errors.New("时间格式无效，请使用 YYYY-MM-DD HH:MM:SS 或留空按当前时间重置")
}

func (s *Server) handleGetFubenReset(w http.ResponseWriter, r *http.Request) {
	cfg, err := app.LoadFubenResetConfig(s.gameStore)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "fuben_reset_load_error", "读取副本重置配置失败")
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"fuben_reset": cfg,
	})
}

func (s *Server) handleFubenReset(w http.ResponseWriter, r *http.Request) {
	var req fubenResetRequest
	if r.Body != nil && r.ContentLength != 0 {
		if !s.decodeJSON(w, r, &req) {
			return
		}
	}

	if req.CharID > 0 {
		if app.OnlinePlayers.ResetOnlinePlayerTowerEntry(req.CharID) {
			s.recordAudit(r, "system.fuben_reset_char", "character", strconv.FormatInt(int64(req.CharID), 10), map[string]any{
				"online": true,
			})
			WriteJSON(w, http.StatusOK, map[string]any{
				"ok":          true,
				"char_id":     req.CharID,
				"online":      true,
				"fuben_reset": app.GetFubenResetConfig(time.Now()),
			})
			return
		}
		rec, err := s.gameStore.GetCharacter(req.CharID)
		if err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
				return
			}
			WriteError(w, http.StatusInternalServerError, "character_get_error", "查询角色失败")
			return
		}
		p, err := loadPlayerForAdmin(rec)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "character_decode_error", "解析角色存档失败")
			return
		}
		p.ResetTowerEntry()
		outRec, err := p.ToRecord()
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "character_encode_error", "序列化角色存档失败")
			return
		}
		outRec.CharID = rec.CharID
		outRec.AccountID = rec.AccountID
		outRec.SlotIndex = rec.SlotIndex
		outRec.Revision = rec.Revision
		if err := s.gameStore.UpdateCharacterAdmin(outRec); err != nil {
			WriteError(w, http.StatusInternalServerError, "character_save_error", "保存角色副本重置失败")
			return
		}
		s.recordAudit(r, "system.fuben_reset_char", "character", strconv.FormatInt(int64(req.CharID), 10), map[string]any{
			"online": false,
		})
		WriteJSON(w, http.StatusOK, map[string]any{
			"ok":          true,
			"char_id":     req.CharID,
			"online":      false,
			"fuben_reset": app.GetFubenResetConfig(time.Now()),
		})
		return
	}

	resetUnix := req.ResetAt
	if resetUnix <= 0 && strings.TrimSpace(req.ResetTime) != "" {
		parsed, err := parseAdminResetTime(req.ResetTime)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "invalid_reset_time", err.Error())
			return
		}
		resetUnix = parsed
	}
	cfg, clearedOnline, err := app.ResetGlobalFubenEntry(s.gameStore, resetUnix)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "fuben_reset_save_error", "重置全服副本时间失败")
		return
	}
	s.recordAudit(r, "system.fuben_reset", "system", "fuben_reset", map[string]any{
		"reset_at":       cfg.ResetAt,
		"cleared_online": clearedOnline,
	})
	WriteJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"fuben_reset":    cfg,
		"cleared_online": clearedOnline,
	})
}

type globalItemPurgeRequest struct {
	Mode       string `json:"mode"`
	ItemName   string `json:"item_name"`
	TemplateID int32  `json:"template_id"`
	DryRun     bool   `json:"dry_run"`
	Confirm    string `json:"confirm"`
}

func (s *Server) handleGlobalItemPurge(w http.ResponseWriter, r *http.Request) {
	var req globalItemPurgeRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if !req.DryRun && strings.TrimSpace(req.Confirm) != "DELETE_ALL_ITEMS" {
		WriteError(w, http.StatusBadRequest, "confirm_mismatch", "二次确认口令必须填写 DELETE_ALL_ITEMS")
		return
	}

	result, err := app.PurgeGlobalItems(s.gameStore, app.ItemPurgeFilter{
		Mode:       req.Mode,
		ItemName:   req.ItemName,
		TemplateID: req.TemplateID,
	}, req.DryRun)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "item_purge_failed", err.Error())
		return
	}

	if !req.DryRun {
		s.recordAudit(r, "system.items.purge", "system", result.Mode, map[string]any{
			"mode":                result.Mode,
			"item_name":           result.ItemName,
			"template_id":         result.TemplateID,
			"scanned_characters":  result.ScannedCharacters,
			"affected_characters": result.AffectedCharacters,
			"kicked_online":       result.KickedOnline,
			"total_items_removed": result.TotalItemsRemoved,
			"mails_cleared":       result.MailsCleared,
			"breakdown":           result.Breakdown,
		})
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": result,
	})
}

type globalItemUnbindRequest struct {
	Mode         string `json:"mode"`
	ItemName     string `json:"item_name"`
	TemplateID   int32  `json:"template_id"`
	IncludeMails bool   `json:"include_mails"`
	DryRun       bool   `json:"dry_run"`
	Confirm      string `json:"confirm"`
}

func (s *Server) handleGlobalItemUnbind(w http.ResponseWriter, r *http.Request) {
	var req globalItemUnbindRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if !req.DryRun && strings.TrimSpace(req.Confirm) != "UNBIND_ALL_ITEMS" {
		WriteError(w, http.StatusBadRequest, "confirm_mismatch", "二次确认口令必须填写 UNBIND_ALL_ITEMS")
		return
	}

	result, err := app.UnbindGlobalItems(s.gameStore, app.ItemPurgeFilter{
		Mode:       req.Mode,
		ItemName:   req.ItemName,
		TemplateID: req.TemplateID,
	}, req.IncludeMails, req.DryRun)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "item_unbind_failed", err.Error())
		return
	}

	if !req.DryRun {
		s.recordAudit(r, "system.items.unbind", "system", result.Mode, map[string]any{
			"mode":                result.Mode,
			"item_name":           result.ItemName,
			"template_id":         result.TemplateID,
			"include_mails":       result.IncludeMails,
			"scanned_characters":  result.ScannedCharacters,
			"affected_characters": result.AffectedCharacters,
			"kicked_online":       result.KickedOnline,
			"total_items_unbound": result.TotalItemsUnbound,
			"mails_unbound":       result.MailsUnbound,
			"breakdown":           result.Breakdown,
		})
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"result": result,
	})
}
