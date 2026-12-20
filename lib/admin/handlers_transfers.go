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
