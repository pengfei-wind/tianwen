package admin

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"tw_wind/lib/app"
	"tw_wind/lib/storage"
)

func (s *Server) handleListAccounts(w http.ResponseWriter, r *http.Request) {
	status, err := parseQueryOptionalInt8(r, "status")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	if status != nil && (*status < 0 || *status > 2) {
		WriteError(w, http.StatusBadRequest, "invalid_query", "账号状态筛选值仅允许 0、1、2")
		return
	}

	var onlineFilter *bool
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("online"))) {
	case "":
	case "1", "true":
		v := true
		onlineFilter = &v
	case "0", "false":
		v := false
		onlineFilter = &v
	default:
		WriteError(w, http.StatusBadRequest, "invalid_query", "在线状态筛选值仅允许 0、1、true、false")
		return
	}

	page := parseQueryInt(r, "page", 1, 1, 100000)
	pageSize := parseQueryInt(r, "page_size", 20, 1, 200)

	snaps := app.OnlinePlayers.SnapshotOnlinePlayers()
	onlineByAcc := make(map[int64]app.OnlinePlayerSnapshot, len(snaps))
	onlineIDs := make([]int64, 0, len(snaps))
	for _, snap := range snaps {
		onlineByAcc[snap.AccountID] = snap
		onlineIDs = append(onlineIDs, snap.AccountID)
	}

	if onlineFilter != nil && *onlineFilter && len(onlineIDs) == 0 {
		WriteJSON(w, http.StatusOK, map[string]any{
			"items":        make([]accountListItemDTO, 0),
			"total":        0,
			"online_count": 0,
			"page":         page,
			"page_size":    pageSize,
		})
		return
	}

	filter := storage.AccountListFilter{
		Keyword:  strings.TrimSpace(r.URL.Query().Get("keyword")),
		Status:   status,
		Page:     page,
		PageSize: pageSize,
	}
	if onlineFilter != nil {
		if *onlineFilter {
			filter.IncludeAccountIDs = onlineIDs
		} else if len(onlineIDs) > 0 {
			filter.ExcludeAccountIDs = onlineIDs
		}
	}

	rawItems, total, err := s.gameStore.ListAccounts(filter)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "account_list_error", "查询账号列表失败")
		return
	}

	items := make([]accountListItemDTO, 0, len(rawItems))
	for _, sum := range rawItems {
		if sum == nil {
			continue
		}
		var snapPtr *app.OnlinePlayerSnapshot
		if snap, ok := onlineByAcc[sum.AccountID]; ok {
			snapCopy := snap
			snapPtr = &snapCopy
		}
		items = append(items, buildAccountListItemDTO(sum, snapPtr))
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"items":        items,
		"total":        total,
		"online_count": len(onlineByAcc),
		"page":         page,
		"page_size":    pageSize,
	})
}

type createAccountRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	VipLevel *int64 `json:"vip_level"`
	Status   *int64 `json:"status"`
}

func (s *Server) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	var req createAccountRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}

	username := strings.TrimSpace(req.Username)
	if username == "" || utf8.RuneCountInString(username) > maxAccountUsernameRunes {
		WriteError(w, http.StatusBadRequest, "invalid_username", "用户名不能为空且不能超过 32 个字符")
		return
	}
	if req.Password == "" || len(req.Password) > maxAccountPasswordBytes {
		WriteError(w, http.StatusBadRequest, "invalid_password", "登录密码不能为空且长度不能超过 128 字节")
		return
	}

	vipLevel := int8(1)
	if req.VipLevel != nil {
		if *req.VipLevel < 0 || *req.VipLevel > maxAccountVipLevel {
			WriteError(w, http.StatusBadRequest, "invalid_vip_level", "VIP 等级必须在 0 至 9（无 VIP 至 V9）之间")
			return
		}
		vipLevel = int8(*req.VipLevel)
	}

	status := int8(0)
	if req.Status != nil {
		if *req.Status < 0 || *req.Status > 2 {
			WriteError(w, http.StatusBadRequest, "invalid_status", "账号状态仅允许 0(正常)、1(禁言)、2(封禁)")
			return
		}
		status = int8(*req.Status)
	}

	acc, err := s.gameStore.CreateAccount(username, req.Password)
	if err != nil {
		if errors.Is(err, storage.ErrDuplicateUsername) {
			WriteError(w, http.StatusConflict, "duplicate_username", "该用户名已被注册")
			return
		}
		WriteError(w, http.StatusInternalServerError, "account_create_error", "创建游戏账号失败")
		return
	}

	if vipLevel != acc.VipLevel || status != acc.Status {
		if err := s.gameStore.UpdateAccountAdmin(acc.AccountID, vipLevel, status); err != nil {
			WriteError(w, http.StatusInternalServerError, "account_update_error", "初始化账号等级或状态失败")
			return
		}
		acc.VipLevel = vipLevel
		acc.Status = status
	}

	s.recordAudit(r, "account.create", "account", strconv.FormatInt(acc.AccountID, 10), map[string]any{
		"username":  acc.Username,
		"vip_level": acc.VipLevel,
		"status":    acc.Status,
	})

	WriteJSON(w, http.StatusCreated, map[string]any{
		"account": accountSummaryFromAccount(acc, 0),
	})
}

func (s *Server) handleGetAccount(w http.ResponseWriter, r *http.Request) {
	accountID, err := parsePathInt64(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	acc, err := s.gameStore.GetAccountByID(accountID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "account_not_found", "指定账号不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "account_get_error", "查询账号信息失败")
		return
	}

	chars, err := s.gameStore.GetAccountCharacters(accountID)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "account_chars_error", "查询账号角色列表失败")
		return
	}

	snap, isOnline := app.OnlinePlayers.GetOnlineSnapshot(accountID)
	var snapPtr *app.OnlinePlayerSnapshot
	if isOnline {
		snapCopy := snap
		snapPtr = &snapCopy
	}

	charDTOs := make([]accountCharacterDTO, 0, len(chars))
	for _, c := range chars {
		if c != nil {
			dto := toAccountCharacterDTO(c)
			dto.IsOnline = isOnline && snap.CharID == c.CharID
			charDTOs = append(charDTOs, dto)
		}
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"account":    buildAccountListItemDTO(accountSummaryFromAccount(acc, len(charDTOs)), snapPtr),
		"characters": charDTOs,
	})
}

type updateAccountRequest struct {
	VipLevel *int64 `json:"vip_level"`
	Status   *int64 `json:"status"`
}

func (s *Server) handleUpdateAccount(w http.ResponseWriter, r *http.Request) {
	accountID, err := parsePathInt64(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req updateAccountRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.VipLevel == nil && req.Status == nil {
		WriteError(w, http.StatusBadRequest, "empty_update", "未提供可修改的账号字段")
		return
	}

	acc, err := s.gameStore.GetAccountByID(accountID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "account_not_found", "指定账号不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "account_get_error", "查询账号信息失败")
		return
	}

	newVip := acc.VipLevel
	if req.VipLevel != nil {
		if *req.VipLevel < 0 || *req.VipLevel > maxAccountVipLevel {
			WriteError(w, http.StatusBadRequest, "invalid_vip_level", "VIP 等级必须在 0 至 9（无 VIP 至 V9）之间")
			return
		}
		newVip = int8(*req.VipLevel)
	}

	newStatus := acc.Status
	if req.Status != nil {
		if *req.Status < 0 || *req.Status > 2 {
			WriteError(w, http.StatusBadRequest, "invalid_status", "账号状态仅允许 0(正常)、1(禁言)、2(封禁)")
			return
		}
		newStatus = int8(*req.Status)
	}

	if err := s.gameStore.UpdateAccountAdmin(accountID, newVip, newStatus); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "account_not_found", "指定账号不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "account_update_error", "更新账号信息失败")
		return
	}

	oldVip := acc.VipLevel
	oldStatus := acc.Status
	acc.VipLevel = newVip
	acc.Status = newStatus

	if newStatus == 2 {
		app.OnlinePlayers.KickExistingSession(accountID, nil)
	} else {
		app.OnlinePlayers.UpdateAccountVipLevel(accountID, newVip)
	}

	chars, _ := s.gameStore.GetAccountCharacters(accountID)
	s.recordAudit(r, "account.update", "account", strconv.FormatInt(accountID, 10), map[string]any{
		"username":   acc.Username,
		"old_vip":    oldVip,
		"new_vip":    newVip,
		"old_status": oldStatus,
		"new_status": newStatus,
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"account": accountSummaryFromAccount(acc, len(chars)),
	})
}

type resetAccountPasswordRequest struct {
	NewPassword string `json:"new_password"`
}

func (s *Server) handleResetAccountPassword(w http.ResponseWriter, r *http.Request) {
	accountID, err := parsePathInt64(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req resetAccountPasswordRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.NewPassword == "" || len(req.NewPassword) > maxAccountPasswordBytes {
		WriteError(w, http.StatusBadRequest, "invalid_password", "新密码不能为空且长度不能超过 128 字节")
		return
	}

	if err := s.gameStore.ResetAccountPassword(accountID, req.NewPassword); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "account_not_found", "指定账号不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "account_reset_pwd_error", "重置账号登录密码失败")
		return
	}

	s.recordAudit(r, "account.reset_password", "account", strconv.FormatInt(accountID, 10), nil)
	WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type securityPasswordRequest struct {
	SecurityPassword string `json:"security_password"`
}

func (s *Server) handleSetAccountSecurityPassword(w http.ResponseWriter, r *http.Request) {
	accountID, err := parsePathInt64(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req securityPasswordRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	trimmed := strings.TrimSpace(req.SecurityPassword)
	if len(trimmed) > maxSecurityPwdBytes {
		WriteError(w, http.StatusBadRequest, "invalid_security_password", "二级安全密码长度不能超过 64 字节")
		return
	}

	if err := s.gameStore.SetSecurityPassword(accountID, trimmed); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "account_not_found", "指定账号不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "account_sec_pwd_error", "更新二级安全密码失败")
		return
	}

	hasSec := trimmed != ""
	s.recordAudit(r, "account.security_password", "account", strconv.FormatInt(accountID, 10), map[string]any{
		"has_security_password": hasSec,
	})
	WriteJSON(w, http.StatusOK, map[string]any{
		"ok":                    true,
		"has_security_password": hasSec,
	})
}

type deleteAccountRequest struct {
	ConfirmUsername string `json:"confirm_username"`
}

func (s *Server) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	accountID, err := parsePathInt64(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req deleteAccountRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}

	acc, err := s.gameStore.GetAccountByID(accountID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "account_not_found", "指定账号不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "account_get_error", "查询账号信息失败")
		return
	}

	if strings.TrimSpace(req.ConfirmUsername) != acc.Username {
		WriteError(w, http.StatusBadRequest, "confirm_mismatch", "二次确认用户名与目标账号不匹配")
		return
	}

	app.OnlinePlayers.KickExistingSessionWithoutSave(accountID)

	if err := s.gameStore.DeleteAccount(accountID); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "account_not_found", "指定账号不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "account_delete_error", "删除账号失败")
		return
	}

	s.recordAudit(r, "account.delete", "account", strconv.FormatInt(accountID, 10), map[string]any{
		"username": acc.Username,
	})
	WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}
