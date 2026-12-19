package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"tw_wind/config"
	"tw_wind/lib/app"
	"tw_wind/lib/storage"
)

const (
	maxAccountUsernameRunes = 32
	maxAccountPasswordBytes = 128
	maxSecurityPwdBytes     = 64
	maxAccountVipLevel      = 20
	maxCharNameRunes        = 32
	maxCharTitleRunes       = 32
	maxCharLevel            = 125
	maxCharReincarnation    = 10
	maxRealmBadge           = 13
	maxEquipGrantBatch      = 20
	maxStackGrantBatch      = 999
	maxMailSenderRunes      = 24
	maxMailTitleRunes       = 64
	maxMailContentRunes     = 500
	maxTransferNoteRunes    = 200
)

type accountCharacterDTO struct {
	CharID        int32  `json:"char_id"`
	SlotIndex     int8   `json:"slot_index"`
	Name          string `json:"name"`
	SectID        int16  `json:"sect_id"`
	SectCode      int8   `json:"sect_code"`
	RaceCode      int8   `json:"race_code"`
	Gender        int8   `json:"gender"`
	Level         int8   `json:"level"`
	MapID         int32  `json:"map_id"`
	Reincarnation int8   `json:"reincarnation"`
	Status        int8   `json:"status"`
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`
}

type characterDetailDTO struct {
	CharID           int32  `json:"char_id"`
	AccountID        int64  `json:"account_id"`
	Username         string `json:"username"`
	SlotIndex        int8   `json:"slot_index"`
	Name             string `json:"name"`
	SectID           int16  `json:"sect_id"`
	SectCode         int8   `json:"sect_code"`
	RaceCode         int8   `json:"race_code"`
	Gender           int8   `json:"gender"`
	Level            int8   `json:"level"`
	SpriteID         int32  `json:"sprite_id"`
	MapID            int32  `json:"map_id"`
	X                int16  `json:"x"`
	Y                int16  `json:"y"`
	HP               int32  `json:"hp"`
	MP               int32  `json:"mp"`
	SP               int16  `json:"sp"`
	SilverCoins      int64  `json:"silver_coins"`
	ReserveCoins     int64  `json:"reserve_coins"`
	ImmortalCrystals int32  `json:"immortal_crystals"`
	Reincarnation    int8   `json:"reincarnation"`
	Status           int8   `json:"status"`
	Revision         int64  `json:"revision"`
	CreatedAt        int64  `json:"created_at"`
	UpdatedAt        int64  `json:"updated_at"`
}

type inventoryItemDTO struct {
	Slot           int16                       `json:"slot"`
	InstanceID     int64                       `json:"instance_id"`
	TemplateID     int32                       `json:"template_id"`
	Name           string                      `json:"name"`
	Type           string                      `json:"type"`
	Count          int32                       `json:"count"`
	MaxStack       int32                       `json:"max_stack"`
	EnhanceLevel   int16                       `json:"enhance_level"`
	IsBind         bool                        `json:"is_bind"`
	RequiredLevel  int16                       `json:"required_level,omitempty"`
	Quality        int8                        `json:"quality,omitempty"`
	IsWing         bool                        `json:"is_wing,omitempty"`
	WingLayer      int8                        `json:"wing_layer,omitempty"`
	IsIdentified   bool                        `json:"is_identified,omitempty"`
	Qualifications []config.QualificationEntry `json:"qualifications,omitempty"`
	AppendStatKey  string                      `json:"append_stat_key,omitempty"`
	AppendLevel    int8                        `json:"append_level,omitempty"`
	SocketCount    int8                        `json:"socket_count,omitempty"`
	InlaidCount    int                         `json:"inlaid_count,omitempty"`
	BonusPoints    *EquipBonusPointsSpec       `json:"bonus_points,omitempty"`
	CreatorName    string                      `json:"creator_name,omitempty"`
}

type characterExtendedDTO struct {
	Exp               int64              `json:"exp"`
	NextLevelExp      int64              `json:"next_level_exp"`
	Title             string             `json:"title"`
	RealmBadge        int8               `json:"realm_badge"`
	StorageSilver     int64              `json:"storage_silver"`
	TongBao           int32              `json:"tong_bao"`
	RechargePoints    int32              `json:"recharge_points"`
	Cultivation       int32              `json:"cultivation"`
	Aura              int32              `json:"aura"`
	Stamina           int16              `json:"stamina"`
	VitalityEnergy    int16              `json:"vitality_energy"`
	SectContribution  int32              `json:"sect_contribution"`
	GuildContribution int32              `json:"guild_contribution"`
	Popularity        int32              `json:"popularity"`
	ChivalryPoints    int32              `json:"chivalry_points"`
	ArenaPoints       int32              `json:"arena_points"`
	BagItems          []inventoryItemDTO `json:"bag_items"`
	MaterialItems     []inventoryItemDTO `json:"material_items"`
	EquipItems        []inventoryItemDTO `json:"equip_items"`
	StorageItems      []inventoryItemDTO `json:"storage_items"`
	PetCount          int                `json:"pet_count"`
	SkillCount        int                `json:"skill_count"`
	WingName          string             `json:"wing_name"`
	WingLevel         int16              `json:"wing_level"`
	SoulName          string             `json:"soul_name"`
	SoulStage         int16              `json:"soul_stage"`
}

type mailDTO struct {
	MailID          int64  `json:"mail_id"`
	SenderCharID    int32  `json:"sender_char_id"`
	SenderName      string `json:"sender_name"`
	ReceiverCharID  int32  `json:"receiver_char_id"`
	ReceiverName    string `json:"receiver_name"`
	Title           string `json:"title"`
	Content         string `json:"content"`
	SilverCoins     int64  `json:"silver_coins"`
	AttachmentType  int8   `json:"attachment_type"`
	AttachmentName  string `json:"attachment_name"`
	AttachmentCount int32  `json:"attachment_count"`
	IsRead          bool   `json:"is_read"`
	IsClaimed       bool   `json:"is_claimed"`
	CreatedAt       int64  `json:"created_at"`
}

type transferDTO struct {
	TransferID    int64  `json:"transfer_id"`
	CharID        int32  `json:"char_id"`
	FromAccountID int64  `json:"from_account_id"`
	ToAccountID   int64  `json:"to_account_id"`
	FromSlot      int8   `json:"from_slot"`
	ToSlot        int8   `json:"to_slot"`
	TransferredAt int64  `json:"transferred_at"`
	Note          string `json:"note"`
}

func (s *Server) registerGameRoutes(mux *http.ServeMux) {
	mux.Handle("GET /api/accounts", s.guard.Protect(RoleReadOnly, s.handleListAccounts))
	mux.Handle("POST /api/accounts", s.guard.Protect(RoleOperator, s.handleCreateAccount))
	mux.Handle("GET /api/accounts/{id}", s.guard.Protect(RoleReadOnly, s.handleGetAccount))
	mux.Handle("PATCH /api/accounts/{id}", s.guard.Protect(RoleOperator, s.handleUpdateAccount))
	mux.Handle("POST /api/accounts/{id}/reset-password", s.guard.Protect(RoleOperator, s.handleResetAccountPassword))
	mux.Handle("POST /api/accounts/{id}/security-password", s.guard.Protect(RoleOperator, s.handleSetAccountSecurityPassword))
	mux.Handle("DELETE /api/accounts/{id}", s.guard.Protect(RoleSuperAdmin, s.handleDeleteAccount))

	mux.Handle("GET /api/characters", s.guard.Protect(RoleReadOnly, s.handleListCharacters))
	mux.Handle("GET /api/characters/{id}", s.guard.Protect(RoleReadOnly, s.handleGetCharacter))
	mux.Handle("PATCH /api/characters/{id}", s.guard.Protect(RoleOperator, s.handleUpdateCharacter))
	mux.Handle("POST /api/characters/{id}/items", s.guard.Protect(RoleOperator, s.handleCharacterItems))
	mux.Handle("POST /api/characters/{id}/raw-json", s.guard.Protect(RoleSuperAdmin, s.handleCharacterRawJSON))
	mux.Handle("POST /api/characters/{id}/transfer", s.guard.Protect(RoleOperator, s.handleTransferCharacter))
	mux.Handle("DELETE /api/characters/{id}", s.guard.Protect(RoleSuperAdmin, s.handleDeleteCharacter))

	mux.Handle("GET /api/mails", s.guard.Protect(RoleReadOnly, s.handleListMails))
	mux.Handle("POST /api/mails/send", s.guard.Protect(RoleOperator, s.handleSendMail))
	mux.Handle("DELETE /api/mails/{id}", s.guard.Protect(RoleOperator, s.handleDeleteMail))

	mux.Handle("GET /api/transfers", s.guard.Protect(RoleReadOnly, s.handleListTransfers))
}

func accountSummaryFromAccount(acc *storage.Account, charCount int) *storage.AccountAdminSummary {
	if acc == nil {
		return nil
	}
	return &storage.AccountAdminSummary{
		AccountID:           acc.AccountID,
		Username:            acc.Username,
		VipLevel:            acc.VipLevel,
		Status:              acc.Status,
		HasSecurityPassword: strings.TrimSpace(acc.SecurityPassword) != "",
		CharCount:           charCount,
		CreatedAt:           acc.CreatedAt,
		LastLoginAt:         acc.LastLoginAt,
	}
}

func toAccountCharacterDTO(c *storage.CharacterSummary) accountCharacterDTO {
	return accountCharacterDTO{
		CharID:        c.CharID,
		SlotIndex:     c.SlotIndex,
		Name:          c.Name,
		SectID:        c.SectID,
		SectCode:      c.SectCode,
		RaceCode:      c.RaceCode,
		Gender:        c.Gender,
		Level:         c.Level,
		MapID:         c.MapID,
		Reincarnation: c.Reincarnation,
		Status:        c.Status,
		CreatedAt:     c.CreatedAt,
		UpdatedAt:     c.UpdatedAt,
	}
}

func toMailDTO(m *storage.MailRecord) mailDTO {
	return mailDTO{
		MailID:          m.MailID,
		SenderCharID:    m.SenderCharID,
		SenderName:      m.SenderName,
		ReceiverCharID:  m.ReceiverCharID,
		ReceiverName:    m.ReceiverName,
		Title:           m.Title,
		Content:         m.Content,
		SilverCoins:     m.SilverCoins,
		AttachmentType:  m.AttachmentType,
		AttachmentName:  m.AttachmentName,
		AttachmentCount: m.AttachmentCount,
		IsRead:          m.IsRead,
		IsClaimed:       m.IsClaimed,
		CreatedAt:       m.CreatedAt,
	}
}

func toTransferDTO(t *storage.TransferRecord) transferDTO {
	return transferDTO{
		TransferID:    t.TransferID,
		CharID:        t.CharID,
		FromAccountID: t.FromAccountID,
		ToAccountID:   t.ToAccountID,
		FromSlot:      t.FromSlot,
		ToSlot:        t.ToSlot,
		TransferredAt: t.TransferredAt,
		Note:          t.Note,
	}
}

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

	page := parseQueryInt(r, "page", 1, 1, 100000)
	pageSize := parseQueryInt(r, "page_size", 20, 1, 200)

	items, total, err := s.gameStore.ListAccounts(storage.AccountListFilter{
		Keyword:  strings.TrimSpace(r.URL.Query().Get("keyword")),
		Status:   status,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "account_list_error", "查询账号列表失败")
		return
	}
	if items == nil {
		items = make([]*storage.AccountAdminSummary, 0)
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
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
			WriteError(w, http.StatusBadRequest, "invalid_vip_level", "VIP 等级必须在 0 到 20 之间")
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

	charDTOs := make([]accountCharacterDTO, 0, len(chars))
	for _, c := range chars {
		if c != nil {
			charDTOs = append(charDTOs, toAccountCharacterDTO(c))
		}
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"account":    accountSummaryFromAccount(acc, len(charDTOs)),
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
			WriteError(w, http.StatusBadRequest, "invalid_vip_level", "VIP 等级必须在 0 到 20 之间")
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

	app.OnlinePlayers.KickExistingSession(accountID, nil)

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

func (s *Server) handleListCharacters(w http.ResponseWriter, r *http.Request) {
	accountID, err := parseQueryOptionalInt64(r, "account_id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	status, err := parseQueryOptionalInt8(r, "status")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	sectCode, err := parseQueryOptionalInt8(r, "sect_code")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	minLevel, err := parseQueryOptionalInt8(r, "min_level")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	maxLevel, err := parseQueryOptionalInt8(r, "max_level")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}

	page := parseQueryInt(r, "page", 1, 1, 100000)
	pageSize := parseQueryInt(r, "page_size", 20, 1, 200)

	items, total, err := s.gameStore.ListCharacters(storage.CharacterListFilter{
		Keyword:   strings.TrimSpace(r.URL.Query().Get("keyword")),
		AccountID: accountID,
		Status:    status,
		SectCode:  sectCode,
		MinLevel:  minLevel,
		MaxLevel:  maxLevel,
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "char_list_error", "查询角色列表失败")
		return
	}
	if items == nil {
		items = make([]*storage.CharacterAdminSummary, 0)
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func loadPlayerForAdmin(rec *storage.CharacterRecord) (*app.Player, error) {
	p, err := app.NewPlayerFromRecord(rec)
	if err != nil {
		return nil, err
	}
	p.Reincarnation = rec.Reincarnation
	p.AccountStatus = rec.Status
	p.CreateTime = rec.CreatedAt
	p.LastSaveTime = rec.UpdatedAt
	p.Revision = rec.Revision
	return p, nil
}

func (s *Server) resolveAccountUsername(accountID int64) string {
	if accountID <= 0 {
		return ""
	}
	acc, err := s.gameStore.GetAccountByID(accountID)
	if err != nil || acc == nil {
		return ""
	}
	return acc.Username
}

func buildCharacterDetailDTO(rec *storage.CharacterRecord, username string) characterDetailDTO {
	return characterDetailDTO{
		CharID:           rec.CharID,
		AccountID:        rec.AccountID,
		Username:         username,
		SlotIndex:        rec.SlotIndex,
		Name:             rec.Name,
		SectID:           rec.SectID,
		SectCode:         rec.SectCode,
		RaceCode:         rec.RaceCode,
		Gender:           rec.Gender,
		Level:            rec.Level,
		SpriteID:         rec.SpriteID,
		MapID:            rec.MapID,
		X:                rec.X,
		Y:                rec.Y,
		HP:               rec.HP,
		MP:               rec.MP,
		SP:               rec.SP,
		SilverCoins:      rec.SilverCoins,
		ReserveCoins:     rec.ReserveCoins,
		ImmortalCrystals: rec.ImmortalCrystals,
		Reincarnation:    rec.Reincarnation,
		Status:           rec.Status,
		Revision:         rec.Revision,
		CreatedAt:        rec.CreatedAt,
		UpdatedAt:        rec.UpdatedAt,
	}
}

func itemTypeLabel(t app.ItemType) string {
	switch t {
	case app.ItemTypeEquip:
		return "equip"
	case app.ItemTypeConsumable:
		return "consumable"
	case app.ItemTypeEssence:
		return "essence"
	case app.ItemTypeSoul:
		return "soul"
	default:
		return "general"
	}
}

func exportInventoryDTOs(inv *app.Inventory) []inventoryItemDTO {
	out := make([]inventoryItemDTO, 0)
	if inv == nil || len(inv.Slots) == 0 {
		return out
	}

	slots := make([]int16, 0, len(inv.Slots))
	for slot, it := range inv.Slots {
		if it != nil {
			slots = append(slots, slot)
		}
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })

	for _, slot := range slots {
		it := inv.Slots[slot]
		if it == nil {
			continue
		}
		cnt := it.Count
		if cnt <= 0 {
			cnt = 1
		}
		maxStack := it.MaxStack
		if maxStack <= 0 {
			if it.Type == app.ItemTypeEquip || it.Slot != app.EquipSlotNone {
				maxStack = 1
			} else {
				maxStack = catalogDefaultMaxStack
			}
		}
		dto := inventoryItemDTO{
			Slot:         slot,
			InstanceID:   it.InstanceID,
			TemplateID:   it.TemplateID,
			Name:         it.Name,
			Type:         itemTypeLabel(it.Type),
			Count:        cnt,
			MaxStack:     maxStack,
			EnhanceLevel: it.EnhanceLevel,
			IsBind:       it.IsBind,
		}
		if it.Type == app.ItemTypeEquip || it.Slot != app.EquipSlotNone {
			dto.RequiredLevel = it.RequiredLevel
			dto.Quality = it.Quality
			dto.IsWing = it.IsWing()
			dto.WingLayer = it.WingLayer
			dto.IsIdentified = it.IsIdentified
			if len(it.Qualifications) > 0 {
				dto.Qualifications = it.Qualifications
			}
			dto.AppendStatKey = it.AppendStatKey
			dto.AppendLevel = it.AppendLevel
			dto.SocketCount = it.SocketCount
			dto.InlaidCount = len(it.InlaidGems)
			bp := it.GetTotalBonusPoints()
			dto.BonusPoints = &EquipBonusPointsSpec{
				Strength:  bp.Strength,
				Defense:   bp.Defense,
				Vitality:  bp.Vitality,
				Intellect: bp.Intellect,
				Agility:   bp.Agility,
			}
			dto.CreatorName = it.CreatorName
		}
		out = append(out, dto)
	}
	return out
}

func buildCharacterExtendedDTO(p *app.Player) characterExtendedDTO {
	dto := characterExtendedDTO{
		Exp:               p.Exp,
		NextLevelExp:      p.NextLevelExp,
		Title:             p.Title,
		RealmBadge:        p.RealmBadge,
		StorageSilver:     p.Wealth.StorageSilver,
		TongBao:           p.Wealth.TongBao,
		RechargePoints:    p.Wealth.RechargePoints,
		Cultivation:       p.Wealth.Cultivation,
		Aura:              p.Wealth.Aura,
		Stamina:           p.Wealth.Stamina,
		VitalityEnergy:    p.Wealth.VitalityEnergy,
		SectContribution:  p.Wealth.SectContribution,
		GuildContribution: p.Wealth.GuildContribution,
		Popularity:        p.Wealth.Popularity,
		ChivalryPoints:    p.Wealth.ChivalryPoints,
		ArenaPoints:       p.Wealth.ArenaPoints,
		BagItems:          exportInventoryDTOs(p.Bag),
		MaterialItems:     exportInventoryDTOs(p.MaterialBag),
		EquipItems:        exportInventoryDTOs(p.Equipment),
		StorageItems:      exportInventoryDTOs(p.Storage),
		PetCount:          len(p.Pets),
		SkillCount:        len(p.Skills.Skills),
	}

	if p.Wing != nil {
		dto.WingName = p.Wing.Name
		dto.WingLevel = p.Wing.Level
	} else if p.Equipment != nil {
		if wing := p.Equipment.GetSlotItem(app.EquipSlotWing); wing != nil {
			dto.WingName = wing.Name
			dto.WingLevel = int16(wing.WingLayer)
		}
	}
	if p.Soul != nil {
		dto.SoulName = p.Soul.Name
		dto.SoulStage = p.Soul.Stage
	}
	return dto
}

func (s *Server) handleGetCharacter(w http.ResponseWriter, r *http.Request) {
	charID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	rec, err := s.gameStore.GetCharacter(charID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "character_get_error", "查询角色存档失败")
		return
	}

	p, err := loadPlayerForAdmin(rec)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "character_decode_error", "解析角色扩展存档失败")
		return
	}

	rawJSON := "{}"
	if len(rec.Data) > 0 {
		rawJSON = string(rec.Data)
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"character": buildCharacterDetailDTO(rec, s.resolveAccountUsername(rec.AccountID)),
		"extended":  buildCharacterExtendedDTO(p),
		"raw_json":  rawJSON,
	})
}

type updateCharacterRequest struct {
	Revision         int64            `json:"revision"`
	Name             *string          `json:"name"`
	Level            *int64           `json:"level"`
	Reincarnation    *int64           `json:"reincarnation"`
	Status           *int64           `json:"status"`
	MapID            *int64           `json:"map_id"`
	X                *int64           `json:"x"`
	Y                *int64           `json:"y"`
	HP               *int64           `json:"hp"`
	MP               *int64           `json:"mp"`
	SP               *int64           `json:"sp"`
	SilverCoins      *int64           `json:"silver_coins"`
	ReserveCoins     *int64           `json:"reserve_coins"`
	ImmortalCrystals *int64           `json:"immortal_crystals"`
	Exp              *int64           `json:"exp"`
	Title            *string          `json:"title"`
	RealmBadge       *json.RawMessage `json:"realm_badge"`
	StorageSilver    *int64           `json:"storage_silver"`
	TongBao          *int64           `json:"tong_bao"`
	RechargePoints   *int64           `json:"recharge_points"`
	Cultivation      *int64           `json:"cultivation"`
	Aura             *int64           `json:"aura"`
}

func parseRealmBadgeValue(raw json.RawMessage) (int8, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return 0, errors.New("境界徽章不能为空")
	}

	var num int64
	if err := json.Unmarshal(raw, &num); err == nil {
		if num < 0 || num > maxRealmBadge {
			return 0, fmt.Errorf("境界徽章等级必须在 0 至 %d 之间", maxRealmBadge)
		}
		return int8(num), nil
	}

	var strVal string
	if err := json.Unmarshal(raw, &strVal); err == nil {
		s := strings.TrimSpace(strVal)
		if parsed, err := strconv.ParseInt(s, 10, 64); err == nil {
			if parsed < 0 || parsed > maxRealmBadge {
				return 0, fmt.Errorf("境界徽章等级必须在 0 至 %d 之间", maxRealmBadge)
			}
			return int8(parsed), nil
		}
		for badge := int8(0); badge <= maxRealmBadge; badge++ {
			if app.StrengthBadgeName(badge) == s {
				return badge, nil
			}
		}
	}

	return 0, fmt.Errorf("无效的境界徽章值，请输入 0 至 %d 的整数或对应徽章名", maxRealmBadge)
}

func validateUpdateCharacterRequest(req *updateCharacterRequest) (*int8, error) {
	if req.Revision <= 0 {
		return nil, errors.New("缺少有效的 revision 乐观锁版本号")
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" || utf8.RuneCountInString(name) > maxCharNameRunes {
			return nil, errors.New("角色名不能为空且不能超过 32 个字符")
		}
	}
	if req.Level != nil && (*req.Level < 1 || *req.Level > maxCharLevel) {
		return nil, fmt.Errorf("角色等级必须在 1 至 %d 之间", maxCharLevel)
	}
	if req.Reincarnation != nil && (*req.Reincarnation < 0 || *req.Reincarnation > maxCharReincarnation) {
		return nil, fmt.Errorf("转生次数必须在 0 至 %d 之间", maxCharReincarnation)
	}
	if req.Status != nil && (*req.Status < 0 || *req.Status > 2) {
		return nil, errors.New("角色状态仅允许 0(正常)、1(冻结)、2(在售)")
	}
	if req.MapID != nil && (*req.MapID < 0 || *req.MapID > math.MaxInt32) {
		return nil, errors.New("地图编号超出允许范围")
	}
	if req.X != nil && (*req.X < 0 || *req.X > math.MaxInt16) {
		return nil, errors.New("坐标 X 必须在 0 至 32767 之间")
	}
	if req.Y != nil && (*req.Y < 0 || *req.Y > math.MaxInt16) {
		return nil, errors.New("坐标 Y 必须在 0 至 32767 之间")
	}
	if req.HP != nil && (*req.HP < 0 || *req.HP > math.MaxInt32) {
		return nil, errors.New("气血值必须在 0 至 2147483647 之间")
	}
	if req.MP != nil && (*req.MP < 0 || *req.MP > math.MaxInt32) {
		return nil, errors.New("法力值必须在 0 至 2147483647 之间")
	}
	if req.SP != nil && (*req.SP < 0 || *req.SP > math.MaxInt16) {
		return nil, errors.New("怒气值必须在 0 至 32767 之间")
	}
	if req.SilverCoins != nil && *req.SilverCoins < 0 {
		return nil, errors.New("银两不能为负数")
	}
	if req.ReserveCoins != nil && *req.ReserveCoins < 0 {
		return nil, errors.New("储备金不能为负数")
	}
	if req.StorageSilver != nil && *req.StorageSilver < 0 {
		return nil, errors.New("仓库银两不能为负数")
	}
	if req.ImmortalCrystals != nil && (*req.ImmortalCrystals < 0 || *req.ImmortalCrystals > math.MaxInt32) {
		return nil, errors.New("仙晶必须在 0 至 2147483647 之间")
	}
	if req.Exp != nil && *req.Exp < 0 {
		return nil, errors.New("经验值不能为负数")
	}
	if req.Title != nil && utf8.RuneCountInString(strings.TrimSpace(*req.Title)) > maxCharTitleRunes {
		return nil, errors.New("角色称号不能超过 32 个字符")
	}
	if req.TongBao != nil && (*req.TongBao < 0 || *req.TongBao > math.MaxInt32) {
		return nil, errors.New("通宝必须在 0 至 2147483647 之间")
	}
	if req.RechargePoints != nil && (*req.RechargePoints < 0 || *req.RechargePoints > math.MaxInt32) {
		return nil, errors.New("充值积分必须在 0 至 2147483647 之间")
	}
	if req.Cultivation != nil && (*req.Cultivation < 0 || *req.Cultivation > math.MaxInt32) {
		return nil, errors.New("修为必须在 0 至 2147483647 之间")
	}
	if req.Aura != nil && (*req.Aura < 0 || *req.Aura > math.MaxInt32) {
		return nil, errors.New("灵气必须在 0 至 2147483647 之间")
	}

	var parsedBadge *int8
	if req.RealmBadge != nil {
		b, err := parseRealmBadgeValue(*req.RealmBadge)
		if err != nil {
			return nil, err
		}
		parsedBadge = &b
	}
	return parsedBadge, nil
}

func (s *Server) handleUpdateCharacter(w http.ResponseWriter, r *http.Request) {
	charID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req updateCharacterRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}

	parsedBadge, err := validateUpdateCharacterRequest(&req)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_field", err.Error())
		return
	}

	rec, err := s.gameStore.GetCharacter(charID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "character_get_error", "读取角色存档失败")
		return
	}
	if rec.Revision != req.Revision {
		WriteError(w, http.StatusConflict, "revision_conflict", "角色数据版本冲突（Revision 不一致），请刷新最新存档后重试")
		return
	}

	p, err := loadPlayerForAdmin(rec)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "character_decode_error", "解析角色扩展存档失败")
		return
	}

	changedFields := make([]string, 0, 8)
	if req.Name != nil {
		p.Name = strings.TrimSpace(*req.Name)
		changedFields = append(changedFields, "name")
	}
	if req.Level != nil {
		p.Level = int8(*req.Level)
		p.NextLevelExp = app.ExperienceRequiredForLevel(int(p.Level))
		changedFields = append(changedFields, "level")
	}
	if req.Reincarnation != nil {
		p.Reincarnation = int8(*req.Reincarnation)
		changedFields = append(changedFields, "reincarnation")
	}
	if req.Status != nil {
		p.AccountStatus = int8(*req.Status)
		changedFields = append(changedFields, "status")
	}
	if req.MapID != nil {
		p.MapID = int32(*req.MapID)
		changedFields = append(changedFields, "map_id")
	}
	if req.X != nil {
		p.X = int16(*req.X)
		changedFields = append(changedFields, "x")
	}
	if req.Y != nil {
		p.Y = int16(*req.Y)
		changedFields = append(changedFields, "y")
	}
	if req.SilverCoins != nil {
		p.Wealth.SilverCoins = *req.SilverCoins
		changedFields = append(changedFields, "silver_coins")
	}
	if req.ReserveCoins != nil {
		p.Wealth.ReserveCoins = *req.ReserveCoins
		changedFields = append(changedFields, "reserve_coins")
	}
	if req.ImmortalCrystals != nil {
		p.Wealth.ImmortalCrystals = int32(*req.ImmortalCrystals)
		changedFields = append(changedFields, "immortal_crystals")
	}
	if req.Exp != nil {
		p.Exp = *req.Exp
		changedFields = append(changedFields, "exp")
	}
	if req.Title != nil {
		p.Title = strings.TrimSpace(*req.Title)
		changedFields = append(changedFields, "title")
	}
	if req.StorageSilver != nil {
		p.Wealth.StorageSilver = *req.StorageSilver
		changedFields = append(changedFields, "storage_silver")
	}
	if req.TongBao != nil {
		p.Wealth.TongBao = int32(*req.TongBao)
		changedFields = append(changedFields, "tong_bao")
	}
	if req.RechargePoints != nil {
		p.Wealth.RechargePoints = int32(*req.RechargePoints)
		changedFields = append(changedFields, "recharge_points")
	}
	if req.Cultivation != nil {
		p.Wealth.Cultivation = int32(*req.Cultivation)
		changedFields = append(changedFields, "cultivation")
	}
	if req.Aura != nil {
		p.Wealth.Aura = int32(*req.Aura)
		changedFields = append(changedFields, "aura")
	}

	p.RecalculateStats()

	if req.HP != nil {
		p.HP = int32(*req.HP)
		changedFields = append(changedFields, "hp")
	}
	if req.MP != nil {
		p.MP = int32(*req.MP)
		changedFields = append(changedFields, "mp")
	}
	if req.SP != nil {
		p.SP = int16(*req.SP)
		changedFields = append(changedFields, "sp")
	}
	if parsedBadge != nil {
		p.RealmBadge = *parsedBadge
		changedFields = append(changedFields, "realm_badge")
	}

	outRec, err := p.ToRecord()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "character_encode_error", "序列化角色存档失败")
		return
	}
	outRec.CharID = rec.CharID
	outRec.AccountID = rec.AccountID
	outRec.SlotIndex = rec.SlotIndex
	outRec.Revision = req.Revision

	if err := s.gameStore.UpdateCharacterAdmin(outRec); err != nil {
		switch {
		case errors.Is(err, storage.ErrRevisionConflict):
			WriteError(w, http.StatusConflict, "revision_conflict", "角色数据版本冲突（Revision 不一致），请刷新最新存档后重试")
		case errors.Is(err, storage.ErrDuplicateCharName):
			WriteError(w, http.StatusConflict, "duplicate_char_name", "该角色名已被其他角色占用")
		case errors.Is(err, storage.ErrNotFound):
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
		default:
			WriteError(w, http.StatusInternalServerError, "character_save_error", "保存角色存档失败")
		}
		return
	}

	p.Revision = outRec.Revision
	p.LastSaveTime = outRec.UpdatedAt

	if onlinePlayer, ok := app.OnlinePlayers.FindPlayerByCharID(charID); ok && onlinePlayer != nil {
		app.OnlinePlayers.KickExistingSession(onlinePlayer.AccountID, nil)
	}

	s.recordAudit(r, "character.update", "character", strconv.FormatInt(int64(charID), 10), map[string]any{
		"fields":       changedFields,
		"old_revision": req.Revision,
		"new_revision": outRec.Revision,
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"character": buildCharacterDetailDTO(outRec, s.resolveAccountUsername(outRec.AccountID)),
		"extended":  buildCharacterExtendedDTO(p),
	})
}

type characterItemsRequest struct {
	Revision   int64            `json:"revision"`
	Action     string           `json:"action"`
	Container  string           `json:"container"`
	Category   string           `json:"category"`
	TemplateID int32            `json:"template_id"`
	Count      int32            `json:"count"`
	Bind       bool             `json:"bind"`
	Slot       *int16           `json:"slot"`
	EquipSpec  *EquipCustomSpec `json:"equip_spec,omitempty"`
}

func (s *Server) handleCatalogEquipmentMeta(w http.ResponseWriter, r *http.Request) {
	templateID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}
	meta, err := GetEquipmentMeta(templateID)
	if err != nil {
		WriteError(w, http.StatusNotFound, "equipment_not_found", err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, meta)
}

func selectPlayerInventory(p *app.Player, container string) (*app.Inventory, int16, error) {
	switch strings.ToLower(strings.TrimSpace(container)) {
	case "bag":
		if p.Bag == nil {
			p.Bag = app.NewInventory("随身背包", app.DefaultBagCapacity)
		}
		return p.Bag, app.DefaultBagCapacity, nil
	case "material":
		inv := p.EnsureMaterialBag()
		return inv, app.DefaultMaterialCapacity, nil
	case "storage":
		inv := p.EnsureStorage()
		return inv, app.DefaultStorageCapacity, nil
	case "equipment":
		if p.Equipment == nil {
			p.Equipment = app.NewInventory("已穿装备", 16)
		}
		return p.Equipment, 16, nil
	default:
		return nil, 0, errors.New("目标容器仅支持 bag、material、storage 或 equipment")
	}
}

func cloneItemForEdit(src *app.Item) (*app.Item, error) {
	raw, err := json.Marshal(src)
	if err != nil {
		return nil, err
	}
	var dst app.Item
	if err := json.Unmarshal(raw, &dst); err != nil {
		return nil, err
	}
	return &dst, nil
}

func grantItemsToInventory(inv *app.Inventory, defaultCap int16, container, category string, templateID, count int32, bind bool, equipSpec *EquipCustomSpec) (string, error) {
	if inv == nil {
		return "", errors.New("目标容器尚未初始化")
	}
	if inv.Slots == nil {
		inv.Slots = make(map[int16]*app.Item)
	}
	capacity := inv.Capacity
	if capacity <= 0 {
		capacity = defaultCap
	}

	cat := strings.ToLower(strings.TrimSpace(category))
	if cat == "" {
		cat = inferCatalogCategory(templateID)
	}

	if cat == CatalogCategoryEquip {
		if strings.EqualFold(container, "material") {
			return "", errors.New("装备不能发放到材料背包，请选择随身背包或仓库")
		}
		if count < 1 || count > maxEquipGrantBatch {
			return "", fmt.Errorf("单次装备发放数量必须在 1 至 %d 之间", maxEquipGrantBatch)
		}
		freeSlots := make([]int16, 0, capacity)
		for slot := int16(1); slot <= capacity; slot++ {
			if it := inv.Slots[slot]; it == nil {
				freeSlots = append(freeSlots, slot)
			}
		}
		if len(freeSlots) < int(count) {
			return "", fmt.Errorf("目标容器空位不足（需要 %d 格，当前仅余 %d 格）", count, len(freeSlots))
		}

		var itemName string
		for i := 0; i < int(count); i++ {
			item, _, err := BuildCatalogItem(CatalogCategoryEquip, templateID, 1, bind)
			if err != nil {
				return "", err
			}
			if equipSpec != nil {
				if err := ApplyEquipCustomSpec(item, equipSpec); err != nil {
					return "", err
				}
			}
			itemName = item.Name
			inv.Slots[freeSlots[i]] = item
		}
		return itemName, nil
	}

	if count < 1 || count > maxStackGrantBatch {
		return "", fmt.Errorf("单次可堆叠物品发放数量必须在 1 至 %d 之间", maxStackGrantBatch)
	}

	proto, _, err := BuildCatalogItem(cat, templateID, 1, bind)
	if err != nil {
		return "", err
	}
	maxStack := proto.MaxStack
	if maxStack <= 0 {
		maxStack = catalogDefaultMaxStack
	}
	normID := config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(proto.TemplateID))

	partialSlots := make([]int16, 0)
	emptySlots := make([]int16, 0)
	var freeRoom int64

	for slot := int16(1); slot <= capacity; slot++ {
		existing := inv.Slots[slot]
		if existing == nil {
			emptySlots = append(emptySlots, slot)
			freeRoom += int64(maxStack)
			continue
		}
		if existing.Type == app.ItemTypeEquip || existing.Slot != app.EquipSlotNone || existing.IsBind != bind {
			continue
		}
		if config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(existing.TemplateID)) != normID {
			continue
		}
		exMax := existing.MaxStack
		if exMax <= 0 {
			exMax = maxStack
		}
		if existing.Count < exMax {
			partialSlots = append(partialSlots, slot)
			freeRoom += int64(exMax - existing.Count)
		}
	}

	if freeRoom < int64(count) {
		return "", errors.New("目标容器空间不足，无法容纳全部发放物品")
	}

	remain := count
	for _, slot := range partialSlots {
		if remain <= 0 {
			break
		}
		existing := inv.Slots[slot]
		exMax := existing.MaxStack
		if exMax <= 0 {
			exMax = maxStack
			existing.MaxStack = exMax
		}
		add := exMax - existing.Count
		if add > remain {
			add = remain
		}
		existing.Count += add
		remain -= add
	}

	for _, slot := range emptySlots {
		if remain <= 0 {
			break
		}
		stackCnt := remain
		if stackCnt > maxStack {
			stackCnt = maxStack
		}
		item, _, err := BuildCatalogItem(cat, templateID, stackCnt, bind)
		if err != nil {
			return "", err
		}
		inv.Slots[slot] = item
		remain -= stackCnt
	}

	return proto.Name, nil
}

func (s *Server) handleCharacterItems(w http.ResponseWriter, r *http.Request) {
	charID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req characterItemsRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Revision <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid_revision", "缺少有效的 revision 乐观锁版本号")
		return
	}

	action := strings.ToLower(strings.TrimSpace(req.Action))
	container := strings.ToLower(strings.TrimSpace(req.Container))
	if action != "grant" && action != "remove" && action != "edit" {
		WriteError(w, http.StatusBadRequest, "invalid_action", "物品操作类型仅支持 grant、edit 或 remove")
		return
	}
	if action == "grant" && container == "equipment" {
		WriteError(w, http.StatusBadRequest, "invalid_container", "发放物品仅支持 bag、material 或 storage")
		return
	}

	rec, err := s.gameStore.GetCharacter(charID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "character_get_error", "读取角色存档失败")
		return
	}
	if rec.Revision != req.Revision {
		WriteError(w, http.StatusConflict, "revision_conflict", "角色数据版本冲突（Revision 不一致），请刷新最新存档后重试")
		return
	}

	p, err := loadPlayerForAdmin(rec)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "character_decode_error", "解析角色扩展存档失败")
		return
	}

	inv, defaultCap, err := selectPlayerInventory(p, container)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_container", err.Error())
		return
	}

	auditDetail := map[string]any{
		"action":    action,
		"container": container,
	}

	switch action {
	case "grant":
		itemName, grantErr := grantItemsToInventory(inv, defaultCap, container, req.Category, req.TemplateID, req.Count, req.Bind, req.EquipSpec)
		if grantErr != nil {
			WriteError(w, http.StatusBadRequest, "item_grant_failed", grantErr.Error())
			return
		}
		auditDetail["category"] = req.Category
		auditDetail["template_id"] = req.TemplateID
		auditDetail["item_name"] = itemName
		auditDetail["count"] = req.Count
		auditDetail["bind"] = req.Bind
		if req.EquipSpec != nil {
			auditDetail["equip_spec"] = req.EquipSpec
		}

	case "edit":
		if container == "material" {
			WriteError(w, http.StatusBadRequest, "invalid_container", "材料背包不支持编辑装备属性")
			return
		}
		if req.Slot == nil || *req.Slot <= 0 {
			WriteError(w, http.StatusBadRequest, "invalid_slot", "编辑装备时必须提供有效的槽位编号")
			return
		}
		if req.EquipSpec == nil {
			WriteError(w, http.StatusBadRequest, "invalid_equip_spec", "编辑装备时必须提供 equip_spec 属性参数")
			return
		}
		slot := *req.Slot
		target := inv.Slots[slot]
		if target == nil {
			WriteError(w, http.StatusNotFound, "slot_empty", "指定槽位当前为空")
			return
		}
		candidate, cloneErr := cloneItemForEdit(target)
		if cloneErr != nil {
			WriteError(w, http.StatusInternalServerError, "item_clone_failed", "复制装备实例失败")
			return
		}
		if editErr := ApplyEquipCustomSpec(candidate, req.EquipSpec); editErr != nil {
			WriteError(w, http.StatusBadRequest, "item_edit_failed", editErr.Error())
			return
		}
		if container == "equipment" {
			if reqErr := p.ValidateEquipRequirements(candidate); reqErr != nil {
				WriteError(w, http.StatusBadRequest, "equip_requirement_failed", "已穿戴装备不满足当前角色穿戴要求: "+reqErr.Error())
				return
			}
		}
		inv.Slots[slot] = candidate
		auditDetail["slot"] = slot
		auditDetail["template_id"] = candidate.TemplateID
		auditDetail["item_name"] = candidate.Name
		auditDetail["quality"] = candidate.Quality
		auditDetail["required_level"] = candidate.RequiredLevel
		auditDetail["append_stat_key"] = candidate.AppendStatKey
		auditDetail["append_level"] = candidate.AppendLevel
		auditDetail["socket_count"] = candidate.SocketCount

	case "remove":
		if req.Slot == nil || *req.Slot <= 0 {
			WriteError(w, http.StatusBadRequest, "invalid_slot", "移除物品时必须提供有效的槽位编号")
			return
		}
		slot := *req.Slot
		target := inv.Slots[slot]
		if target == nil {
			WriteError(w, http.StatusNotFound, "slot_empty", "指定槽位当前为空")
			return
		}
		auditDetail["slot"] = slot
		auditDetail["template_id"] = target.TemplateID
		auditDetail["item_name"] = target.Name
		auditDetail["count"] = target.Count
		delete(inv.Slots, slot)
	}

	p.RecalculateStats()
	outRec, err := p.ToRecord()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "character_encode_error", "序列化角色存档失败")
		return
	}
	outRec.CharID = rec.CharID
	outRec.AccountID = rec.AccountID
	outRec.SlotIndex = rec.SlotIndex
	outRec.Revision = req.Revision

	if err := s.gameStore.UpdateCharacterAdmin(outRec); err != nil {
		if errors.Is(err, storage.ErrRevisionConflict) {
			WriteError(w, http.StatusConflict, "revision_conflict", "角色数据版本冲突（Revision 不一致），请刷新最新存档后重试")
			return
		}
		WriteError(w, http.StatusInternalServerError, "character_save_error", "保存角色物品变更失败")
		return
	}

	auditDetail["old_revision"] = req.Revision
	auditDetail["new_revision"] = outRec.Revision

	if onlinePlayer, ok := app.OnlinePlayers.FindPlayerByCharID(charID); ok && onlinePlayer != nil {
		app.OnlinePlayers.KickExistingSession(onlinePlayer.AccountID, nil)
	}

	s.recordAudit(r, "character.item_"+action, "character", strconv.FormatInt(int64(charID), 10), auditDetail)

	WriteJSON(w, http.StatusOK, map[string]any{
		"revision": outRec.Revision,
		"extended": buildCharacterExtendedDTO(p),
	})
}

type characterRawJSONRequest struct {
	Revision int64  `json:"revision"`
	RawJSON  string `json:"raw_json"`
}

func lookupJSONFieldFold(fields map[string]json.RawMessage, target string) (json.RawMessage, bool) {
	if raw, ok := fields[target]; ok {
		return raw, true
	}
	for k, v := range fields {
		if strings.EqualFold(k, target) {
			return v, true
		}
	}
	return nil, false
}

func (s *Server) handleCharacterRawJSON(w http.ResponseWriter, r *http.Request) {
	charID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req characterRawJSONRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Revision <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid_revision", "缺少有效的 revision 乐观锁版本号")
		return
	}

	rawBytes := []byte(strings.TrimSpace(req.RawJSON))
	if len(rawBytes) == 0 {
		WriteError(w, http.StatusBadRequest, "invalid_json", "原始 JSON 内容不能为空")
		return
	}

	var rawFields map[string]json.RawMessage
	if err := json.Unmarshal(rawBytes, &rawFields); err != nil || rawFields == nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "原始 JSON 格式不合法，必须为有效的 JSON 对象")
		return
	}

	var parsed app.Player
	if err := json.Unmarshal(rawBytes, &parsed); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_player_json", "角色 JSON 字段类型与存档结构不匹配")
		return
	}

	existingRec, err := s.gameStore.GetCharacter(charID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "character_get_error", "读取角色存档失败")
		return
	}
	if existingRec.Revision != req.Revision {
		WriteError(w, http.StatusConflict, "revision_conflict", "角色数据版本冲突（Revision 不一致），请刷新最新存档后重试")
		return
	}

	candRec := *existingRec
	candRec.Data = rawBytes

	if _, ok := lookupJSONFieldFold(rawFields, "Name"); ok {
		name := strings.TrimSpace(parsed.Name)
		if name == "" || utf8.RuneCountInString(name) > maxCharNameRunes {
			WriteError(w, http.StatusBadRequest, "invalid_player_json", "JSON 中的角色名无效或超过长度限制")
			return
		}
		candRec.Name = name
	}
	if _, ok := lookupJSONFieldFold(rawFields, "Level"); ok {
		if parsed.Level < 1 || parsed.Level > maxCharLevel {
			WriteError(w, http.StatusBadRequest, "invalid_player_json", fmt.Sprintf("JSON 中的角色等级必须在 1 至 %d 之间", maxCharLevel))
			return
		}
		candRec.Level = parsed.Level
	}
	if _, ok := lookupJSONFieldFold(rawFields, "Reincarnation"); ok {
		if parsed.Reincarnation < 0 || parsed.Reincarnation > maxCharReincarnation {
			WriteError(w, http.StatusBadRequest, "invalid_player_json", fmt.Sprintf("JSON 中的转生次数必须在 0 至 %d 之间", maxCharReincarnation))
			return
		}
		candRec.Reincarnation = parsed.Reincarnation
	}
	if _, ok := lookupJSONFieldFold(rawFields, "AccountStatus"); ok {
		if parsed.AccountStatus < 0 || parsed.AccountStatus > 2 {
			WriteError(w, http.StatusBadRequest, "invalid_player_json", "JSON 中的角色状态仅允许 0、1、2")
			return
		}
		candRec.Status = parsed.AccountStatus
	}
	if _, ok := lookupJSONFieldFold(rawFields, "MapID"); ok {
		if parsed.MapID < 0 {
			WriteError(w, http.StatusBadRequest, "invalid_player_json", "JSON 中的地图编号不能为负数")
			return
		}
		candRec.MapID = parsed.MapID
	}
	if _, ok := lookupJSONFieldFold(rawFields, "X"); ok {
		if parsed.X < 0 {
			WriteError(w, http.StatusBadRequest, "invalid_player_json", "JSON 中的坐标 X 不能为负数")
			return
		}
		candRec.X = parsed.X
	}
	if _, ok := lookupJSONFieldFold(rawFields, "Y"); ok {
		if parsed.Y < 0 {
			WriteError(w, http.StatusBadRequest, "invalid_player_json", "JSON 中的坐标 Y 不能为负数")
			return
		}
		candRec.Y = parsed.Y
	}
	if _, ok := lookupJSONFieldFold(rawFields, "HP"); ok {
		if parsed.HP < 0 {
			WriteError(w, http.StatusBadRequest, "invalid_player_json", "JSON 中的气血值不能为负数")
			return
		}
		candRec.HP = parsed.HP
	}
	if _, ok := lookupJSONFieldFold(rawFields, "MP"); ok {
		if parsed.MP < 0 {
			WriteError(w, http.StatusBadRequest, "invalid_player_json", "JSON 中的法力值不能为负数")
			return
		}
		candRec.MP = parsed.MP
	}
	if _, ok := lookupJSONFieldFold(rawFields, "SP"); ok {
		if parsed.SP < 0 {
			WriteError(w, http.StatusBadRequest, "invalid_player_json", "JSON 中的怒气值不能为负数")
			return
		}
		candRec.SP = parsed.SP
	}
	if _, ok := lookupJSONFieldFold(rawFields, "Exp"); ok || parsed.Exp < 0 {
		if parsed.Exp < 0 {
			WriteError(w, http.StatusBadRequest, "invalid_player_json", "JSON 中的经验值不能为负数")
			return
		}
	}
	if _, ok := lookupJSONFieldFold(rawFields, "Title"); ok {
		if utf8.RuneCountInString(strings.TrimSpace(parsed.Title)) > maxCharTitleRunes {
			WriteError(w, http.StatusBadRequest, "invalid_player_json", "JSON 中的角色称号不能超过 32 个字符")
			return
		}
	}

	if parsed.Wealth.SilverCoins < 0 || parsed.Wealth.ReserveCoins < 0 || parsed.Wealth.StorageSilver < 0 ||
		parsed.Wealth.ImmortalCrystals < 0 || parsed.Wealth.TongBao < 0 || parsed.Wealth.RechargePoints < 0 ||
		parsed.Wealth.Cultivation < 0 || parsed.Wealth.Aura < 0 || parsed.Wealth.Stamina < 0 ||
		parsed.Wealth.VitalityEnergy < 0 || parsed.Wealth.SectContribution < 0 || parsed.Wealth.GuildContribution < 0 ||
		parsed.Wealth.Popularity < 0 || parsed.Wealth.ChivalryPoints < 0 || parsed.Wealth.ArenaPoints < 0 {
		WriteError(w, http.StatusBadRequest, "invalid_player_json", "JSON 中的货币与数值资产不能为负数")
		return
	}
	var hasSilver, hasReserve, hasCrystals bool
	for k, v := range rawFields {
		if !strings.EqualFold(k, "Wealth") {
			continue
		}
		var wealthFields map[string]json.RawMessage
		if err := json.Unmarshal(v, &wealthFields); err != nil || wealthFields == nil {
			continue
		}
		if _, ok := lookupJSONFieldFold(wealthFields, "SilverCoins"); ok {
			hasSilver = true
		}
		if _, ok := lookupJSONFieldFold(wealthFields, "ReserveCoins"); ok {
			hasReserve = true
		}
		if _, ok := lookupJSONFieldFold(wealthFields, "ImmortalCrystals"); ok {
			hasCrystals = true
		}
	}
	if hasSilver {
		candRec.SilverCoins = parsed.Wealth.SilverCoins
	}
	if hasReserve {
		candRec.ReserveCoins = parsed.Wealth.ReserveCoins
	}
	if hasCrystals {
		candRec.ImmortalCrystals = parsed.Wealth.ImmortalCrystals
	}

	candRec.CharID = existingRec.CharID
	candRec.AccountID = existingRec.AccountID
	candRec.SlotIndex = existingRec.SlotIndex
	candRec.SectID = existingRec.SectID
	candRec.SectCode = existingRec.SectCode
	candRec.RaceCode = existingRec.RaceCode
	candRec.Gender = existingRec.Gender
	candRec.SpriteID = existingRec.SpriteID
	candRec.CreatedAt = existingRec.CreatedAt
	candRec.Revision = req.Revision

	p, err := app.NewPlayerFromRecord(&candRec)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_player_json", "角色存档反序列化校验失败")
		return
	}

	p.CharID = existingRec.CharID
	p.AccountID = existingRec.AccountID
	p.SlotIndex = existingRec.SlotIndex
	p.SectID = existingRec.SectID
	p.SectCode = existingRec.SectCode
	p.RaceCode = existingRec.RaceCode
	p.Gender = existingRec.Gender
	p.SpriteID = existingRec.SpriteID
	p.Reincarnation = candRec.Reincarnation
	p.AccountStatus = candRec.Status
	p.CreateTime = existingRec.CreatedAt
	p.Revision = req.Revision
	p.RecalculateStats()

	outRec, err := p.ToRecord()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "character_encode_error", "序列化角色存档失败")
		return
	}
	outRec.CharID = existingRec.CharID
	outRec.AccountID = existingRec.AccountID
	outRec.SlotIndex = existingRec.SlotIndex
	outRec.Revision = req.Revision

	if err := s.gameStore.UpdateCharacterAdmin(outRec); err != nil {
		switch {
		case errors.Is(err, storage.ErrRevisionConflict):
			WriteError(w, http.StatusConflict, "revision_conflict", "角色数据版本冲突（Revision 不一致），请刷新最新存档后重试")
		case errors.Is(err, storage.ErrDuplicateCharName):
			WriteError(w, http.StatusConflict, "duplicate_char_name", "角色名已被其他角色占用")
		default:
			WriteError(w, http.StatusInternalServerError, "character_save_error", "保存角色原始 JSON 失败")
		}
		return
	}

	if onlinePlayer, ok := app.OnlinePlayers.FindPlayerByCharID(charID); ok && onlinePlayer != nil {
		app.OnlinePlayers.KickExistingSession(onlinePlayer.AccountID, nil)
	}

	s.recordAudit(r, "character.raw_json_update", "character", strconv.FormatInt(int64(charID), 10), map[string]any{
		"old_revision": req.Revision,
		"new_revision": outRec.Revision,
		"payload_len":  len(rawBytes),
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"revision": outRec.Revision,
	})
}

type transferCharacterRequest struct {
	ToAccountID int64  `json:"to_account_id"`
	TargetSlot  *int8  `json:"target_slot"`
	Note        string `json:"note"`
}

func (s *Server) handleTransferCharacter(w http.ResponseWriter, r *http.Request) {
	charID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req transferCharacterRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.ToAccountID <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid_target_account", "目标账号 ID 必须为正整数")
		return
	}

	targetSlot := int8(-1)
	if req.TargetSlot != nil {
		if *req.TargetSlot < -1 || *req.TargetSlot > 2 {
			WriteError(w, http.StatusBadRequest, "invalid_slot", "目标槽位仅允许 -1(自动分配) 或 0、1、2")
			return
		}
		targetSlot = *req.TargetSlot
	}

	note := strings.TrimSpace(req.Note)
	if utf8.RuneCountInString(note) > maxTransferNoteRunes {
		WriteError(w, http.StatusBadRequest, "invalid_note", "转移备注不能超过 200 个字符")
		return
	}

	rec, err := s.gameStore.GetCharacter(charID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "character_get_error", "读取角色信息失败")
		return
	}

	if onlinePlayer, ok := app.OnlinePlayers.FindPlayerByCharID(charID); ok && onlinePlayer != nil {
		app.OnlinePlayers.KickExistingSession(onlinePlayer.AccountID, nil)
	}

	tr, err := s.gameStore.TransferCharacter(charID, rec.AccountID, req.ToAccountID, targetSlot, note)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrInvalidSlot):
			WriteError(w, http.StatusBadRequest, "invalid_slot", err.Error())
		case errors.Is(err, storage.ErrSlotOccupied):
			WriteError(w, http.StatusConflict, "slot_occupied", err.Error())
		case errors.Is(err, storage.ErrAccountSlotsFull):
			WriteError(w, http.StatusConflict, "account_slots_full", err.Error())
		case errors.Is(err, storage.ErrCharacterNotOwned):
			WriteError(w, http.StatusConflict, "character_not_owned", err.Error())
		default:
			WriteError(w, http.StatusBadRequest, "transfer_failed", err.Error())
		}
		return
	}

	s.recordAudit(r, "character.transfer", "character", strconv.FormatInt(int64(charID), 10), map[string]any{
		"from_account_id": tr.FromAccountID,
		"to_account_id":   tr.ToAccountID,
		"from_slot":       tr.FromSlot,
		"to_slot":         tr.ToSlot,
		"note":            tr.Note,
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"transfer": toTransferDTO(tr),
	})
}

type deleteCharacterRequest struct {
	ConfirmName string `json:"confirm_name"`
}

func (s *Server) handleDeleteCharacter(w http.ResponseWriter, r *http.Request) {
	charID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req deleteCharacterRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}

	rec, err := s.gameStore.GetCharacter(charID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "character_get_error", "读取角色信息失败")
		return
	}

	if strings.TrimSpace(req.ConfirmName) != rec.Name {
		WriteError(w, http.StatusBadRequest, "confirm_mismatch", "二次确认角色名与目标角色不匹配")
		return
	}

	if onlinePlayer, ok := app.OnlinePlayers.FindPlayerByCharID(charID); ok && onlinePlayer != nil {
		app.OnlinePlayers.KickExistingSession(onlinePlayer.AccountID, nil)
	}

	if err := s.gameStore.ForceDeleteCharacter(charID); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
			return
		}
		WriteError(w, http.StatusInternalServerError, "character_delete_error", "删除角色失败")
		return
	}

	s.recordAudit(r, "character.delete", "character", strconv.FormatInt(int64(charID), 10), map[string]any{
		"name":       rec.Name,
		"account_id": rec.AccountID,
	})
	WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListMails(w http.ResponseWriter, r *http.Request) {
	receiverCharID, err := parseQueryOptionalInt32(r, "receiver_char_id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	senderCharID, err := parseQueryOptionalInt32(r, "sender_char_id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}

	page := parseQueryInt(r, "page", 1, 1, 100000)
	pageSize := parseQueryInt(r, "page_size", 20, 1, 200)

	mails, total, err := s.gameStore.ListMails(storage.MailListFilter{
		ReceiverCharID: receiverCharID,
		SenderCharID:   senderCharID,
		Keyword:        strings.TrimSpace(r.URL.Query().Get("keyword")),
		UnclaimedOnly:  parseQueryBool(r, "unclaimed_only"),
		UnreadOnly:     parseQueryBool(r, "unread_only"),
		Page:           page,
		PageSize:       pageSize,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "mail_list_error", "查询邮件列表失败")
		return
	}

	items := make([]mailDTO, 0, len(mails))
	for _, m := range mails {
		if m != nil {
			items = append(items, toMailDTO(m))
		}
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

type sendMailAttachmentRequest struct {
	Category   string           `json:"category"`
	TemplateID int32            `json:"template_id"`
	Count      int32            `json:"count"`
	Bind       bool             `json:"bind"`
	EquipSpec  *EquipCustomSpec `json:"equip_spec,omitempty"`
}

type sendMailRequest struct {
	ReceiverCharID int32                      `json:"receiver_char_id"`
	ReceiverName   string                     `json:"receiver_name"`
	SenderName     string                     `json:"sender_name"`
	Title          string                     `json:"title"`
	Content        string                     `json:"content"`
	SilverCoins    int64                      `json:"silver_coins"`
	Attachment     *sendMailAttachmentRequest `json:"attachment"`
}

func (s *Server) handleSendMail(w http.ResponseWriter, r *http.Request) {
	var req sendMailRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}

	receiverNameInput := strings.TrimSpace(req.ReceiverName)
	if req.ReceiverCharID <= 0 && receiverNameInput == "" {
		WriteError(w, http.StatusBadRequest, "invalid_receiver", "请提供收件角色 ID 或收件角色名")
		return
	}

	var receiver *storage.CharacterRecord
	var err error
	if req.ReceiverCharID > 0 {
		receiver, err = s.gameStore.GetCharacter(req.ReceiverCharID)
	} else {
		receiver, err = s.gameStore.GetCharacterByName(receiverNameInput)
	}
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			WriteError(w, http.StatusNotFound, "receiver_not_found", "未找到指定的收件人角色")
			return
		}
		WriteError(w, http.StatusInternalServerError, "receiver_lookup_error", "查询收件人角色失败")
		return
	}
	if req.ReceiverCharID > 0 && receiverNameInput != "" && !strings.EqualFold(receiver.Name, receiverNameInput) {
		WriteError(w, http.StatusBadRequest, "receiver_mismatch", "收件角色 ID 与角色名不一致")
		return
	}

	senderName := strings.TrimSpace(req.SenderName)
	if senderName == "" {
		senderName = "系统GM"
	}
	if utf8.RuneCountInString(senderName) > maxMailSenderRunes {
		WriteError(w, http.StatusBadRequest, "invalid_sender", "发件人名称不能超过 24 个字符")
		return
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		WriteError(w, http.StatusBadRequest, "invalid_title", "邮件标题不能为空")
		return
	}
	if utf8.RuneCountInString(title) > maxMailTitleRunes {
		WriteError(w, http.StatusBadRequest, "invalid_title", "邮件标题不能超过 64 个字符")
		return
	}

	content := strings.TrimSpace(req.Content)
	if utf8.RuneCountInString(content) > maxMailContentRunes {
		WriteError(w, http.StatusBadRequest, "invalid_content", "邮件正文不能超过 500 个字符")
		return
	}

	if req.SilverCoins < 0 {
		WriteError(w, http.StatusBadRequest, "invalid_silver", "附带银两不能为负数")
		return
	}

	var (
		attachType  int8 = MailAttachNone
		attachData  []byte
		attachName  string
		attachCount int32
	)
	if req.Attachment != nil {
		count := req.Attachment.Count
		if count <= 0 {
			WriteError(w, http.StatusBadRequest, "invalid_attachment", "附件数量必须大于 0")
			return
		}
		item, resolvedType, buildErr := BuildCatalogItem(
			req.Attachment.Category,
			req.Attachment.TemplateID,
			count,
			req.Attachment.Bind,
		)
		if buildErr != nil {
			WriteError(w, http.StatusBadRequest, "invalid_attachment", buildErr.Error())
			return
		}
		if req.Attachment.EquipSpec != nil {
			if specErr := ApplyEquipCustomSpec(item, req.Attachment.EquipSpec); specErr != nil {
				WriteError(w, http.StatusBadRequest, "invalid_attachment", specErr.Error())
				return
			}
		}
		rawItem, marshalErr := json.Marshal(item)
		if marshalErr != nil {
			WriteError(w, http.StatusInternalServerError, "attachment_encode_error", "序列化邮件附件失败")
			return
		}
		attachType = resolvedType
		attachData = rawItem
		attachName = item.Name
		attachCount = item.Count
		if attachCount <= 0 {
			attachCount = 1
		}
	}

	created, err := s.gameStore.CreateMail(&storage.MailRecord{
		SenderCharID:    0,
		SenderName:      senderName,
		ReceiverCharID:  receiver.CharID,
		ReceiverName:    receiver.Name,
		Title:           title,
		Content:         content,
		SilverCoins:     req.SilverCoins,
		AttachmentType:  attachType,
		AttachmentData:  attachData,
		AttachmentName:  attachName,
		AttachmentCount: attachCount,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "mail_send_error", "发送系统邮件失败")
		return
	}

	s.recordAudit(r, "mail.send", "mail", strconv.FormatInt(created.MailID, 10), map[string]any{
		"receiver_char_id": created.ReceiverCharID,
		"receiver_name":    created.ReceiverName,
		"title":            created.Title,
		"silver_coins":     created.SilverCoins,
		"attachment_type":  created.AttachmentType,
		"attachment_name":  created.AttachmentName,
		"attachment_count": created.AttachmentCount,
	})

	WriteJSON(w, http.StatusCreated, map[string]any{
		"mail": toMailDTO(created),
	})
}

func (s *Server) handleDeleteMail(w http.ResponseWriter, r *http.Request) {
	mailID, err := parsePathInt64(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	force := parseQueryBool(r, "force")
	if err := s.gameStore.AdminDeleteMail(mailID, force); err != nil {
		switch {
		case errors.Is(err, storage.ErrNotFound):
			WriteError(w, http.StatusNotFound, "mail_not_found", "指定邮件不存在")
		case errors.Is(err, storage.ErrMailHasAttachment):
			WriteError(w, http.StatusConflict, "mail_has_attachment", "该邮件包含尚未领取的附件，如需强制删除请设置 force=true")
		default:
			WriteError(w, http.StatusInternalServerError, "mail_delete_error", "删除邮件失败")
		}
		return
	}

	s.recordAudit(r, "mail.delete", "mail", strconv.FormatInt(mailID, 10), map[string]any{
		"force": force,
	})
	WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListTransfers(w http.ResponseWriter, r *http.Request) {
	charID, err := parseQueryOptionalInt32(r, "char_id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	accountID, err := parseQueryOptionalInt64(r, "account_id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}

	page := parseQueryInt(r, "page", 1, 1, 100000)
	pageSize := parseQueryInt(r, "page_size", 20, 1, 200)

	records, total, err := s.gameStore.ListTransfers(storage.TransferListFilter{
		CharID:    charID,
		AccountID: accountID,
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "transfer_list_error", "查询角色转移记录失败")
		return
	}

	items := make([]transferDTO, 0, len(records))
	for _, tr := range records {
		if tr != nil {
			items = append(items, toTransferDTO(tr))
		}
	}

	WriteJSON(w, http.StatusOK, map[string]any{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}
