package admin

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"encoding/json"
	"net/http"
	"tw_wind/config"
	"tw_wind/lib/app"
	"tw_wind/lib/storage"
)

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
	Category    string             `json:"category"`
	TemplateID  int32              `json:"template_id"`
	Count       int32              `json:"count"`
	Bind        bool               `json:"bind"`
	EquipSpec   *EquipCustomSpec   `json:"equip_spec,omitempty"`
	FeatherSpec *FeatherCustomSpec `json:"feather_spec,omitempty"`
	FabaoSpec   *FabaoCustomSpec   `json:"fabao_spec,omitempty"`
}

type sendMailRequest struct {
	TargetScope    string                     `json:"target_scope"`
	MinLevel       *int8                      `json:"min_level,omitempty"`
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

	scope := strings.ToLower(strings.TrimSpace(req.TargetScope))
	if scope == "" {
		scope = "single"
	}
	if scope != "single" && scope != "all" && scope != "online" {
		WriteError(w, http.StatusBadRequest, "invalid_target_scope", "发送范围仅支持 single、all 或 online")
		return
	}
	if req.MinLevel != nil && (*req.MinLevel < 1 || *req.MinLevel > maxCharLevel) {
		WriteError(w, http.StatusBadRequest, "invalid_min_level", fmt.Sprintf("最低等级必须在 1 至 %d 之间", maxCharLevel))
		return
	}

	senderName := strings.TrimSpace(req.SenderName)
	if senderName == "" {
		senderName = "系统"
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
		attachItem  *app.Item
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
		if req.Attachment.FeatherSpec != nil {
			if !config.IsCraftedFeatherTemplateID(item.TemplateID) {
				WriteError(w, http.StatusBadRequest, "invalid_attachment", "该附件不是成品羽毛，不可设置 feather_spec")
				return
			}
			if specErr := ApplyFeatherCustomSpec(item, req.Attachment.FeatherSpec); specErr != nil {
				WriteError(w, http.StatusBadRequest, "invalid_attachment", specErr.Error())
				return
			}
		}
		if req.Attachment.FabaoSpec != nil {
			if !item.IsFabao() {
				WriteError(w, http.StatusBadRequest, "invalid_attachment", "该附件不是法宝，不可设置 fabao_spec")
				return
			}
			if specErr := ApplyFabaoCustomSpec(item, req.Attachment.FabaoSpec); specErr != nil {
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
		attachItem = item
		attachData = rawItem
		attachName = item.Name
		attachCount = item.Count
		if attachCount <= 0 {
			attachCount = 1
		}
	}

	if scope == "all" || scope == "online" {
		var targets []storage.MailRecipientTarget
		if scope == "all" {
			var err error
			targets, err = s.gameStore.ListMailRecipients(req.MinLevel)
			if err != nil {
				WriteError(w, http.StatusInternalServerError, "receiver_lookup_error", "查询全服收件角色失败")
				return
			}
		} else {
			snaps := app.OnlinePlayers.SnapshotOnlinePlayers()
			targets = make([]storage.MailRecipientTarget, 0, len(snaps))
			seenChar := make(map[int32]struct{}, len(snaps))
			for _, snap := range snaps {
				if snap.CharID <= 0 {
					continue
				}
				if _, dup := seenChar[snap.CharID]; dup {
					continue
				}
				if req.MinLevel != nil && snap.Level < *req.MinLevel {
					continue
				}
				seenChar[snap.CharID] = struct{}{}
				targets = append(targets, storage.MailRecipientTarget{
					CharID: snap.CharID,
					Name:   snap.CharName,
					Level:  snap.Level,
				})
			}
		}
		if len(targets) == 0 {
			WriteError(w, http.StatusBadRequest, "no_recipients", "当前没有符合条件的收件角色")
			return
		}

		records := make([]*storage.MailRecord, 0, len(targets))
		for idx, target := range targets {
			rowAttachData := attachData
			if attachItem != nil {
				// 群发附件为每位收件人分配独立物品实例 ID
				cloned, cloneErr := cloneItemForEdit(attachItem)
				if cloneErr != nil {
					WriteError(w, http.StatusInternalServerError, "attachment_encode_error", "克隆邮件附件失败")
					return
				}
				if idx > 0 {
					cloned.InstanceID = app.NextItemInstanceID()
				}
				rawCloned, marshalErr := json.Marshal(cloned)
				if marshalErr != nil {
					WriteError(w, http.StatusInternalServerError, "attachment_encode_error", "序列化邮件附件失败")
					return
				}
				rowAttachData = rawCloned
			}
			records = append(records, &storage.MailRecord{
				SenderCharID:    0,
				SenderName:      senderName,
				ReceiverCharID:  target.CharID,
				ReceiverName:    target.Name,
				Title:           title,
				Content:         content,
				SilverCoins:     req.SilverCoins,
				AttachmentType:  attachType,
				AttachmentData:  rowAttachData,
				AttachmentName:  attachName,
				AttachmentCount: attachCount,
			})
		}

		sentCount, firstMailID, err := s.gameStore.CreateMailsBatch(records)
		if err != nil {
			WriteError(w, http.StatusInternalServerError, "mail_send_error", "批量发送系统邮件失败")
			return
		}

		onlineNotified := 0
		for _, target := range targets {
			unread := 1
			if c, cErr := s.gameStore.CountUnreadMails(target.CharID); cErr == nil && c > 0 {
				unread = c
			}
			if app.OnlinePlayers.NotifyNewMail(target.CharID, senderName, title, unread) {
				onlineNotified++
			}
		}

		s.recordAudit(r, "mail.broadcast", "mail", scope, map[string]any{
			"target_scope":     scope,
			"min_level":        req.MinLevel,
			"sent_count":       sentCount,
			"online_notified":  onlineNotified,
			"first_mail_id":    firstMailID,
			"title":            title,
			"silver_coins":     req.SilverCoins,
			"attachment_type":  attachType,
			"attachment_name":  attachName,
			"attachment_count": attachCount,
		})

		WriteJSON(w, http.StatusCreated, map[string]any{
			"target_scope":    scope,
			"sent_count":      sentCount,
			"online_notified": onlineNotified,
			"first_mail_id":   firstMailID,
		})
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

	unread := 1
	if c, cErr := s.gameStore.CountUnreadMails(created.ReceiverCharID); cErr == nil && c > 0 {
		unread = c
	}
	app.OnlinePlayers.NotifyNewMail(created.ReceiverCharID, senderName, created.Title, unread)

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

type systemBroadcastRequest struct {
	Message string `json:"message"`
	Mode    string `json:"mode"`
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
