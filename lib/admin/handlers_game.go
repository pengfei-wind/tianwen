package admin

import (
	"strings"

	"net/http"
	"tw_wind/config"
	"tw_wind/lib/app"
	"tw_wind/lib/fabao"
	"tw_wind/lib/storage"
)

const (
	maxAccountUsernameRunes = 32
	maxAccountPasswordBytes = 128
	maxSecurityPwdBytes     = 64
	maxAccountVipLevel      = int64(app.MaxVipLevel)
	maxCharNameRunes        = 32
	maxCharTitleRunes       = 32
	maxCharLevel            = 125
	maxCharReincarnation    = 10
	maxRealmBadge           = 13
	maxCultivationLevel     = 25
	maxEquipGrantBatch      = 20
	maxStackGrantBatch      = 999
	maxMailSenderRunes      = 24
	maxMailTitleRunes       = 64
	maxMailContentRunes     = 500
	maxTransferNoteRunes    = 200
	maxBroadcastMsgRunes    = 200
	maxKickReasonRunes      = 120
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
	IsOnline      bool   `json:"is_online"`
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`
}

type accountListItemDTO struct {
	AccountID           int64  `json:"account_id"`
	Username            string `json:"username"`
	VipLevel            int8   `json:"vip_level"`
	Status              int8   `json:"status"`
	HasSecurityPassword bool   `json:"has_security_password"`
	CharCount           int    `json:"char_count"`
	IsOnline            bool   `json:"is_online"`
	OnlineCharID        int32  `json:"online_char_id,omitempty"`
	OnlineCharName      string `json:"online_char_name,omitempty"`
	OnlineMapID         int32  `json:"online_map_id,omitempty"`
	OnlineMapName       string `json:"online_map_name,omitempty"`
	CreatedAt           int64  `json:"created_at"`
	LastLoginAt         int64  `json:"last_login_at"`
}

func buildAccountListItemDTO(sum *storage.AccountAdminSummary, snap *app.OnlinePlayerSnapshot) accountListItemDTO {
	if sum == nil {
		return accountListItemDTO{}
	}
	dto := accountListItemDTO{
		AccountID:           sum.AccountID,
		Username:            sum.Username,
		VipLevel:            sum.VipLevel,
		Status:              sum.Status,
		HasSecurityPassword: sum.HasSecurityPassword,
		CharCount:           sum.CharCount,
		CreatedAt:           sum.CreatedAt,
		LastLoginAt:         sum.LastLoginAt,
	}
	if snap != nil {
		dto.IsOnline = true
		dto.OnlineCharID = snap.CharID
		dto.OnlineCharName = snap.CharName
		dto.OnlineMapID = snap.MapID
		dto.OnlineMapName = snap.MapName
	}
	return dto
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
	Slot               int16                       `json:"slot"`
	InstanceID         int64                       `json:"instance_id"`
	TemplateID         int32                       `json:"template_id"`
	Name               string                      `json:"name"`
	Type               string                      `json:"type"`
	Count              int32                       `json:"count"`
	MaxStack           int32                       `json:"max_stack"`
	EnhanceLevel       int16                       `json:"enhance_level"`
	IsBind             bool                        `json:"is_bind"`
	RequiredLevel      int16                       `json:"required_level,omitempty"`
	Quality            int8                        `json:"quality,omitempty"`
	IsWing             bool                        `json:"is_wing,omitempty"`
	IsCostume          bool                        `json:"is_costume,omitempty"`
	WingLayer          int8                        `json:"wing_layer,omitempty"`
	IsFabao            bool                        `json:"is_fabao,omitempty"`
	FabaoTier          int                         `json:"fabao_tier,omitempty"`
	FabaoAppendLevel   int16                       `json:"fabao_append_level,omitempty"`
	FabaoSkillID       int32                       `json:"fabao_skill_id,omitempty"`
	FabaoSkillName     string                      `json:"fabao_skill_name,omitempty"`
	FabaoEffects       []fabao.EffectEntry         `json:"fabao_effects,omitempty"`
	FabaoEffectTexts   []string                    `json:"fabao_effect_texts,omitempty"`
	FabaoRandomEffects []fabao.RandomEffectEntry   `json:"fabao_random_effects,omitempty"`
	FabaoRandomTexts   []string                    `json:"fabao_random_texts,omitempty"`
	FabaoStats         *FabaoStatsDTO              `json:"fabao_stats,omitempty"`
	IsFeather          bool                        `json:"is_feather,omitempty"`
	FeatherTier        int8                        `json:"feather_tier,omitempty"`
	FeatherStats       *CraftedFeatherStatsDTO     `json:"feather_stats,omitempty"`
	InlaidFeathers     []InlaidFeatherDTO          `json:"inlaid_feathers,omitempty"`
	InlaidGems         []InlaidGemDTO              `json:"inlaid_gems,omitempty"`
	IsIdentified       bool                        `json:"is_identified,omitempty"`
	Qualifications     []config.QualificationEntry `json:"qualifications,omitempty"`
	AppendStatKey      string                      `json:"append_stat_key,omitempty"`
	AppendLevel        int8                        `json:"append_level,omitempty"`
	SocketCount        int8                        `json:"socket_count,omitempty"`
	InlaidCount        int                         `json:"inlaid_count,omitempty"`
	SpecialEffects     []int32                     `json:"special_effects,omitempty"`
	SpecialEffectNames []string                    `json:"special_effect_names,omitempty"`
	BonusPoints        *EquipBonusPointsSpec       `json:"bonus_points,omitempty"`
	CreatorName        string                      `json:"creator_name,omitempty"`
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
	PotentialPoints   int16              `json:"potential_points"`
	MaxPotential      int16              `json:"max_potential_points"`
	UnassignedPoints  int16              `json:"unassigned_points"`
	SpecUnlocked      bool               `json:"spec_unlocked"`
	Build2Unassigned  int16              `json:"build2_unassigned_points"`
	CultAttackLevel        int8                       `json:"cult_attack_level"`
	CultDefenseLevel       int8                       `json:"cult_defense_level"`
	CultMagDefLevel        int8                       `json:"cult_mag_def_level"`
	CultSealResLevel       int8                       `json:"cult_seal_res_level"`
	PetCultAttackLevel     int8                       `json:"pet_cult_attack_level"`
	PetCultDefenseLevel    int8                       `json:"pet_cult_defense_level"`
	PetCultMagDefLevel     int8                       `json:"pet_cult_mag_def_level"`
	PetCultSealResLevel    int8                       `json:"pet_cult_seal_res_level"`
	NormalCultivationPower int                        `json:"normal_cultivation_power"`
	PowerGrandTotal        int                        `json:"power_grand_total"`
	Stamina                int16                      `json:"stamina"`
	MaxStamina             int16                      `json:"max_stamina"`
	VitalityEnergy         int16                      `json:"vitality_energy"`
	MaxVitalityEnergy      int16                      `json:"max_vitality_energy"`
	SectContribution       int32                      `json:"sect_contribution"`
	GuildContribution      int32                      `json:"guild_contribution"`
	GuildName              string                     `json:"guild_name"`
	Popularity             int32                      `json:"popularity"`
	ChivalryPoints         int32                      `json:"chivalry_points"`
	ArenaPoints            int32                      `json:"arena_points"`
	TongXiuSkills          []CharacterTongXiuSkillDTO `json:"tongxiu_skills"`
	SectSkills             []CharacterSectSkillDTO    `json:"sect_skills"`
	BagItems          []inventoryItemDTO `json:"bag_items"`
	MaterialItems     []inventoryItemDTO `json:"material_items"`
	EquipItems        []inventoryItemDTO `json:"equip_items"`
	FabaoItems        []inventoryItemDTO `json:"fabao_items"`
	FabaoDisplaySlot  int8               `json:"fabao_display_slot"`
	StorageItems      []inventoryItemDTO `json:"storage_items"`
	PetCount          int                `json:"pet_count"`
	SkillCount        int                `json:"skill_count"`
	WingName          string             `json:"wing_name"`
	WingLevel         int16              `json:"wing_level"`
	SoulName          string             `json:"soul_name"`
	SoulStage         int16              `json:"soul_stage"`
	Wuhun             *CharacterWuhunDTO `json:"wuhun,omitempty"`
	Mohun             *CharacterMohunDTO `json:"mohun,omitempty"`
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
	mux.Handle("POST /api/characters/{id}/race", s.guard.Protect(RoleOperator, s.handleConvertCharacterRace))
	mux.Handle("POST /api/characters/{id}/gender", s.guard.Protect(RoleOperator, s.handleConvertCharacterGender))
	mux.Handle("POST /api/characters/{id}/sect", s.guard.Protect(RoleOperator, s.handleConvertCharacterSect))
	mux.Handle("POST /api/characters/{id}/items", s.guard.Protect(RoleOperator, s.handleCharacterItems))
	mux.Handle("POST /api/characters/{id}/cultivation", s.guard.Protect(RoleOperator, s.handleUpdateCharacterCultivation))
	mux.Handle("POST /api/characters/{id}/wuhun", s.guard.Protect(RoleOperator, s.handleUpdateCharacterWuhun))
	mux.Handle("POST /api/characters/{id}/mohun", s.guard.Protect(RoleOperator, s.handleManageCharacterMohun))
	mux.Handle("POST /api/characters/{id}/raw-json", s.guard.Protect(RoleSuperAdmin, s.handleCharacterRawJSON))
	mux.Handle("POST /api/characters/{id}/transfer", s.guard.Protect(RoleOperator, s.handleTransferCharacter))
	mux.Handle("DELETE /api/characters/{id}", s.guard.Protect(RoleSuperAdmin, s.handleDeleteCharacter))

	mux.Handle("GET /api/mails", s.guard.Protect(RoleReadOnly, s.handleListMails))
	mux.Handle("POST /api/mails/send", s.guard.Protect(RoleOperator, s.handleSendMail))
	mux.Handle("DELETE /api/mails/{id}", s.guard.Protect(RoleOperator, s.handleDeleteMail))

	mux.Handle("POST /api/system/broadcast", s.guard.Protect(RoleOperator, s.handleSystemBroadcast))
	mux.Handle("GET /api/system/login-announcement", s.guard.Protect(RoleReadOnly, s.handleGetLoginAnnouncement))
	mux.Handle("PUT /api/system/login-announcement", s.guard.Protect(RoleOperator, s.handleUpdateLoginAnnouncement))
	mux.Handle("GET /api/system/announcements", s.guard.Protect(RoleReadOnly, s.handleListAnnouncementTasks))
	mux.Handle("POST /api/system/announcements", s.guard.Protect(RoleOperator, s.handleCreateAnnouncementTask))
	mux.Handle("PUT /api/system/announcements/{id}", s.guard.Protect(RoleOperator, s.handleUpdateAnnouncementTask))
	mux.Handle("POST /api/system/announcements/{id}/run", s.guard.Protect(RoleOperator, s.handleRunAnnouncementTask))
	mux.Handle("DELETE /api/system/announcements/{id}", s.guard.Protect(RoleOperator, s.handleDeleteAnnouncementTask))
	mux.Handle("POST /api/online/kick", s.guard.Protect(RoleOperator, s.handleKickOnlinePlayer))
	mux.Handle("POST /api/online/kick-all", s.guard.Protect(RoleSuperAdmin, s.handleKickAllOnlinePlayers))
	mux.Handle("GET /api/system/maintenance", s.guard.Protect(RoleReadOnly, s.handleGetMaintenance))
	mux.Handle("PUT /api/system/maintenance", s.guard.Protect(RoleOperator, s.handleUpdateMaintenance))
	mux.Handle("GET /api/system/fuben-reset", s.guard.Protect(RoleReadOnly, s.handleGetFubenReset))
	mux.Handle("POST /api/system/fuben-reset", s.guard.Protect(RoleOperator, s.handleFubenReset))
	mux.Handle("POST /api/system/items/purge", s.guard.Protect(RoleSuperAdmin, s.handleGlobalItemPurge))
	mux.Handle("POST /api/system/items/unbind", s.guard.Protect(RoleSuperAdmin, s.handleGlobalItemUnbind))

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
