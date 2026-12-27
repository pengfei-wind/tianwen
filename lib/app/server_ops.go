package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"tw_wind/lib/player"
	"tw_wind/lib/storage"
	"tw_wind/lib/user"
)

const (
	serverSettingMaintenanceKey = "server_maintenance"
	serverSettingFubenResetKey  = "fuben_reset_at"
	defaultMaintenanceMessage   = "服务器正在维护中，请稍后再试。"
)

// MaintenanceConfig 服务器维护状态配置
type MaintenanceConfig struct {
	Enabled   bool   `json:"enabled"`
	Message   string `json:"message"`
	UpdatedAt int64  `json:"updated_at"`
}

// FubenResetConfig 副本手动重置基准时间配置
type FubenResetConfig struct {
	ResetAt            int64 `json:"reset_at"`
	EffectiveBoundary  int64 `json:"effective_boundary"`
	UpdatedAt          int64 `json:"updated_at"`
}

// ItemPurgeFilter 全服清理物品条件别名
type ItemPurgeFilter = player.ItemPurgeFilter

// ItemPurgeStats 单角色清理统计别名
type ItemPurgeStats = player.ItemPurgeStats

// GlobalItemPurgeResult 全服物品清理结果汇总
type GlobalItemPurgeResult struct {
	DryRun             bool           `json:"dry_run"`
	Mode               string         `json:"mode"`
	ItemName           string         `json:"item_name,omitempty"`
	TemplateID         int32          `json:"template_id,omitempty"`
	ScannedCharacters  int            `json:"scanned_characters"`
	AffectedCharacters int            `json:"affected_characters"`
	AffectedOnline     int            `json:"affected_online"`
	KickedOnline       int            `json:"kicked_online"`
	TotalItemsRemoved  int            `json:"total_items_removed"`
	MailsCleared       int            `json:"mails_cleared"`
	Breakdown          ItemPurgeStats `json:"breakdown"`
	SampleCharacters   []string       `json:"sample_characters,omitempty"`
}

// GlobalItemUnbindResult 全服物品解绑结果汇总
type GlobalItemUnbindResult struct {
	DryRun             bool           `json:"dry_run"`
	Mode               string         `json:"mode"`
	ItemName           string         `json:"item_name,omitempty"`
	TemplateID         int32          `json:"template_id,omitempty"`
	IncludeMails       bool           `json:"include_mails"`
	ScannedCharacters  int            `json:"scanned_characters"`
	AffectedCharacters int            `json:"affected_characters"`
	AffectedOnline     int            `json:"affected_online"`
	KickedOnline       int            `json:"kicked_online"`
	TotalItemsUnbound  int            `json:"total_items_unbound"`
	MailsUnbound       int            `json:"mails_unbound"`
	Breakdown          ItemPurgeStats `json:"breakdown"`
	SampleCharacters   []string       `json:"sample_characters,omitempty"`
}

var (
	serverOpsMu       sync.RWMutex
	maintenanceState  = MaintenanceConfig{Message: defaultMaintenanceMessage}
	maintenanceLoaded bool
	fubenResetState   FubenResetConfig
	fubenResetLoaded  bool
)

func init() {
	user.SetMaintenanceChecker(GetMaintenanceStatus)
}

func normalizeMaintenanceMessage(msg string) string {
	trimmed := strings.TrimSpace(msg)
	if trimmed == "" {
		return defaultMaintenanceMessage
	}
	return trimmed
}

// GetMaintenanceStatus 返回当前维护模式是否开启及提示文本
func GetMaintenanceStatus() (bool, string) {
	serverOpsMu.RLock()
	st := maintenanceState
	serverOpsMu.RUnlock()
	if !st.Enabled {
		return false, ""
	}
	return true, normalizeMaintenanceMessage(st.Message)
}

// GetMaintenanceConfig 返回当前内存中的维护配置快照
func GetMaintenanceConfig() MaintenanceConfig {
	serverOpsMu.RLock()
	st := maintenanceState
	serverOpsMu.RUnlock()
	st.Message = normalizeMaintenanceMessage(st.Message)
	return st
}

// LoadMaintenanceConfig 从持久化存储加载维护配置并刷新缓存
func LoadMaintenanceConfig(store storage.Store) (MaintenanceConfig, error) {
	if store == nil {
		return GetMaintenanceConfig(), nil
	}
	raw, updatedAt, err := store.GetServerSetting(serverSettingMaintenanceKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			cfg := MaintenanceConfig{Enabled: false, Message: defaultMaintenanceMessage}
			serverOpsMu.Lock()
			maintenanceState = cfg
			maintenanceLoaded = true
			serverOpsMu.Unlock()
			return cfg, nil
		}
		return GetMaintenanceConfig(), err
	}
	var cfg MaintenanceConfig
	if strings.TrimSpace(raw) != "" {
		if unmarshalErr := json.Unmarshal([]byte(raw), &cfg); unmarshalErr != nil {
			return GetMaintenanceConfig(), unmarshalErr
		}
	}
	cfg.Message = normalizeMaintenanceMessage(cfg.Message)
	if cfg.UpdatedAt <= 0 {
		cfg.UpdatedAt = updatedAt
	}
	serverOpsMu.Lock()
	maintenanceState = cfg
	maintenanceLoaded = true
	serverOpsMu.Unlock()
	return cfg, nil
}

// SaveMaintenanceConfig 保存维护配置到数据库并同步更新内存态；开启维护时自动踢出全部在线玩家并作废全部登录票据
func SaveMaintenanceConfig(store storage.Store, enabled bool, message string) (MaintenanceConfig, int, error) {
	cfg := MaintenanceConfig{
		Enabled:   enabled,
		Message:   normalizeMaintenanceMessage(message),
		UpdatedAt: time.Now().UnixMilli(),
	}
	if store != nil {
		raw, err := json.Marshal(cfg)
		if err != nil {
			return cfg, 0, err
		}
		if err := store.SetServerSetting(serverSettingMaintenanceKey, string(raw)); err != nil {
			return cfg, 0, err
		}
	}
	serverOpsMu.Lock()
	maintenanceState = cfg
	maintenanceLoaded = true
	serverOpsMu.Unlock()

	kicked := 0
	if enabled {
		user.DefaultAccounts.ClearTickets()
		kicked = OnlinePlayers.KickAllWithReason(cfg.Message)
	}
	return cfg, kicked, nil
}

// LoadFubenResetConfig 从持久化存储加载副本手动重置时间并刷新缓存
func LoadFubenResetConfig(store storage.Store) (FubenResetConfig, error) {
	now := time.Now()
	if store == nil {
		return GetFubenResetConfig(now), nil
	}
	raw, updatedAt, err := store.GetServerSetting(serverSettingFubenResetKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			serverOpsMu.Lock()
			fubenResetState = FubenResetConfig{}
			fubenResetLoaded = true
			serverOpsMu.Unlock()
			return GetFubenResetConfig(now), nil
		}
		return GetFubenResetConfig(now), err
	}
	var cfg FubenResetConfig
	if strings.TrimSpace(raw) != "" {
		if unmarshalErr := json.Unmarshal([]byte(raw), &cfg); unmarshalErr != nil {
			return GetFubenResetConfig(now), unmarshalErr
		}
	}
	if cfg.UpdatedAt <= 0 {
		cfg.UpdatedAt = updatedAt
	}
	serverOpsMu.Lock()
	fubenResetState = cfg
	fubenResetLoaded = true
	serverOpsMu.Unlock()
	return GetFubenResetConfig(now), nil
}

// GetFubenResetConfig 返回当前副本重置配置与当日生效边界时间（Unix 秒）
func GetFubenResetConfig(now time.Time) FubenResetConfig {
	serverOpsMu.RLock()
	st := fubenResetState
	serverOpsMu.RUnlock()
	st.EffectiveBoundary = EffectiveFubenBoundary(now)
	return st
}

// EffectiveFubenBoundary 计算当前生效的副本进入重置时间戳（取今日零点与后台手动重置时间的较大值）
func EffectiveFubenBoundary(now time.Time) int64 {
	if now.IsZero() {
		now = time.Now()
	}
	y, m, d := now.Date()
	dayStart := time.Date(y, m, d, 0, 0, 0, 0, now.Location()).Unix()

	serverOpsMu.RLock()
	resetAt := fubenResetState.ResetAt
	loaded := fubenResetLoaded
	serverOpsMu.RUnlock()

	if !loaded && GlobalStore != nil {
		if cfg, err := LoadFubenResetConfig(GlobalStore); err == nil {
			resetAt = cfg.ResetAt
		}
	}
	if resetAt > dayStart {
		return resetAt
	}
	return dayStart
}

// ResetGlobalFubenEntry 手动重置全服副本进入时间（resetAt <= 0 时取当前时间）并清空所有在线角色的当日记录
func ResetGlobalFubenEntry(store storage.Store, resetAt int64) (FubenResetConfig, int, error) {
	now := time.Now()
	if resetAt <= 0 {
		resetAt = now.Unix()
	}
	cfg := FubenResetConfig{
		ResetAt:   resetAt,
		UpdatedAt: now.UnixMilli(),
	}
	if store != nil {
		raw, err := json.Marshal(cfg)
		if err != nil {
			return cfg, 0, err
		}
		if err := store.SetServerSetting(serverSettingFubenResetKey, string(raw)); err != nil {
			return cfg, 0, err
		}
	}
	serverOpsMu.Lock()
	fubenResetState = cfg
	fubenResetLoaded = true
	serverOpsMu.Unlock()

	clearedOnline := OnlinePlayers.ClearAllOnlineTowerEntry()
	cfg.EffectiveBoundary = EffectiveFubenBoundary(now)
	return cfg, clearedOnline, nil
}

// ResetServerOpsStateForTest 重置维护状态与副本手动重置缓存（测试用）
func ResetServerOpsStateForTest() {
	serverOpsMu.Lock()
	maintenanceState = MaintenanceConfig{Message: defaultMaintenanceMessage}
	maintenanceLoaded = false
	fubenResetState = FubenResetConfig{}
	fubenResetLoaded = false
	serverOpsMu.Unlock()
}

func matchMailAttachmentForPurge(mail *storage.MailRecord, filter ItemPurgeFilter) bool {
	if mail == nil || mail.IsClaimed || mail.AttachmentType == storage.MailAttachNone {
		return false
	}
	if len(mail.AttachmentData) > 0 {
		var item player.Item
		if err := json.Unmarshal(mail.AttachmentData, &item); err == nil {
			if item.Name == "" {
				item.Name = mail.AttachmentName
			}
			if player.MatchItemForPurge(&item, filter) {
				return true
			}
		}
	}
	switch strings.ToLower(strings.TrimSpace(filter.Mode)) {
	case "all_fabao":
		return player.IsFabaoName(mail.AttachmentName)
	case "name":
		target := strings.TrimSpace(filter.ItemName)
		return target != "" && strings.TrimSpace(mail.AttachmentName) == target
	default:
		return false
	}
}

// PurgeGlobalItems 扫描并可选清理全服所有角色的随身背包、材料背包、装备栏、法宝栏、仓库、精魄槽、商店回购及未领邮件附件
func PurgeGlobalItems(store *storage.SQLiteStore, filter ItemPurgeFilter, dryRun bool) (*GlobalItemPurgeResult, error) {
	if store == nil {
		return nil, errors.New("游戏数据库未就绪")
	}
	mode := strings.ToLower(strings.TrimSpace(filter.Mode))
	switch mode {
	case "all_fabao":
	case "name":
		if strings.TrimSpace(filter.ItemName) == "" {
			return nil, errors.New("按名称删除时必须填写物品名称")
		}
	case "template_id":
		if filter.TemplateID == 0 {
			return nil, errors.New("按模板 ID 删除时必须填写有效的非零模板编号")
		}
	default:
		return nil, errors.New("清理模式仅支持 all_fabao、name 或 template_id")
	}
	filter.Mode = mode
	filter.ItemName = strings.TrimSpace(filter.ItemName)

	records, err := store.ListAllCharacterRecords()
	if err != nil {
		return nil, err
	}

	res := &GlobalItemPurgeResult{
		DryRun:            dryRun,
		Mode:              filter.Mode,
		ItemName:          filter.ItemName,
		TemplateID:        filter.TemplateID,
		ScannedCharacters: len(records),
	}

	const maxSampleNames = 20
	addSample := func(name string, charID int32) {
		if len(res.SampleCharacters) < maxSampleNames {
			res.SampleCharacters = append(res.SampleCharacters, fmt.Sprintf("%s(#%d)", name, charID))
		}
	}

	for _, rec := range records {
		if rec == nil {
			continue
		}

		// 检查角色是否在线：在线角色以内存态为准判断是否命中；实际执行时先安全存档踢下线再重读最新记录清理
		onlinePlayer, isOnline := OnlinePlayers.FindPlayerByCharID(rec.CharID)
		if isOnline && onlinePlayer != nil {
			hitStats := onlinePlayer.PurgeItems(filter, true)
			if hitStats.Total == 0 {
				continue
			}
			res.AffectedCharacters++
			res.AffectedOnline++
			addSample(rec.Name, rec.CharID)
			if dryRun {
				res.Breakdown.Bag += hitStats.Bag
				res.Breakdown.MaterialBag += hitStats.MaterialBag
				res.Breakdown.Equipment += hitStats.Equipment
				res.Breakdown.Fabao += hitStats.Fabao
				res.Breakdown.Storage += hitStats.Storage
				res.Breakdown.EssenceSlot += hitStats.EssenceSlot
				res.Breakdown.Buyback += hitStats.Buyback
				res.Breakdown.Total += hitStats.Total
				res.TotalItemsRemoved += hitStats.Total
				continue
			}

			if OnlinePlayers.KickAccountWithReason(rec.AccountID, "管理员正在清理指定物品，请重新登录。") {
				res.KickedOnline++
			}
			latestRec, getErr := store.GetCharacter(rec.CharID)
			if getErr != nil {
				return nil, getErr
			}
			rec = latestRec
		}

		p, err := player.NewPlayerFromRecord(rec)
		if err != nil {
			return nil, fmt.Errorf("解析角色 %s(#%d) 存档失败: %w", rec.Name, rec.CharID, err)
		}
		p.Reincarnation = rec.Reincarnation
		p.AccountStatus = rec.Status
		p.CreateTime = rec.CreatedAt
		p.LastSaveTime = rec.UpdatedAt
		p.Revision = rec.Revision

		stats := p.PurgeItems(filter, dryRun)
		needsFlush := filter.Mode == "all_fabao" && p.NeedsPersistenceFlush()
		if stats.Total == 0 && !needsFlush {
			continue
		}

		if !isOnline {
			res.AffectedCharacters++
			addSample(rec.Name, rec.CharID)
		}
		res.Breakdown.Bag += stats.Bag
		res.Breakdown.MaterialBag += stats.MaterialBag
		res.Breakdown.Equipment += stats.Equipment
		res.Breakdown.Fabao += stats.Fabao
		res.Breakdown.Storage += stats.Storage
		res.Breakdown.EssenceSlot += stats.EssenceSlot
		res.Breakdown.Buyback += stats.Buyback
		res.Breakdown.Total += stats.Total
		res.TotalItemsRemoved += stats.Total

		if dryRun {
			continue
		}

		outRec, encErr := p.ToRecord()
		if encErr != nil {
			return nil, fmt.Errorf("序列化角色 %s(#%d) 存档失败: %w", rec.Name, rec.CharID, encErr)
		}
		outRec.CharID = rec.CharID
		outRec.AccountID = rec.AccountID
		outRec.SlotIndex = rec.SlotIndex
		outRec.Revision = rec.Revision

		if saveErr := store.UpdateCharacterAdmin(outRec); saveErr != nil {
			return nil, fmt.Errorf("保存角色 %s(#%d) 清理结果失败: %w", rec.Name, rec.CharID, saveErr)
		}
	}

	mails, mailErr := store.ListUnclaimedItemMails()
	if mailErr != nil {
		return nil, mailErr
	}
	for _, mail := range mails {
		if !matchMailAttachmentForPurge(mail, filter) {
			continue
		}
		res.MailsCleared++
		res.TotalItemsRemoved++
		if !dryRun {
			if err := store.ClearMailItemAttachment(mail.MailID); err != nil {
				return nil, fmt.Errorf("清理邮件 #%d 附件失败: %w", mail.MailID, err)
			}
		}
	}

	return res, nil
}

func unbindMailAttachmentData(mail *storage.MailRecord, filter ItemPurgeFilter) ([]byte, bool) {
	if mail == nil || mail.IsClaimed || mail.AttachmentType == storage.MailAttachNone || len(mail.AttachmentData) == 0 {
		return nil, false
	}
	var item player.Item
	if err := json.Unmarshal(mail.AttachmentData, &item); err != nil {
		return nil, false
	}
	if item.Name == "" {
		item.Name = mail.AttachmentName
	}
	if !item.IsBind || !player.MatchItemForPurge(&item, filter) {
		return nil, false
	}
	item.IsBind = false
	updated, err := json.Marshal(&item)
	if err != nil {
		return nil, false
	}
	return updated, true
}

// UnbindGlobalItems 扫描并可选解除全服所有角色及可选未领邮件中匹配物品的绑定状态
func UnbindGlobalItems(store *storage.SQLiteStore, filter ItemPurgeFilter, includeMails bool, dryRun bool) (*GlobalItemUnbindResult, error) {
	if store == nil {
		return nil, errors.New("游戏数据库未就绪")
	}
	mode := strings.ToLower(strings.TrimSpace(filter.Mode))
	switch mode {
	case "all_fabao":
	case "name":
		if strings.TrimSpace(filter.ItemName) == "" {
			return nil, errors.New("按名称解绑时必须填写物品名称")
		}
	case "template_id":
		if filter.TemplateID == 0 {
			return nil, errors.New("按模板 ID 解绑时必须填写有效的非零模板编号")
		}
	default:
		return nil, errors.New("解绑模式仅支持 all_fabao、name 或 template_id")
	}
	filter.Mode = mode
	filter.ItemName = strings.TrimSpace(filter.ItemName)

	records, err := store.ListAllCharacterRecords()
	if err != nil {
		return nil, err
	}

	res := &GlobalItemUnbindResult{
		DryRun:            dryRun,
		Mode:              filter.Mode,
		ItemName:          filter.ItemName,
		TemplateID:        filter.TemplateID,
		IncludeMails:      includeMails,
		ScannedCharacters: len(records),
	}

	const maxSampleNames = 20
	addSample := func(name string, charID int32) {
		if len(res.SampleCharacters) < maxSampleNames {
			res.SampleCharacters = append(res.SampleCharacters, fmt.Sprintf("%s(#%d)", name, charID))
		}
	}

	for _, rec := range records {
		if rec == nil {
			continue
		}

		// 在线角色先以内存态判断是否命中；实际解绑前先存档踢下线再重读最新记录写库
		onlinePlayer, isOnline := OnlinePlayers.FindPlayerByCharID(rec.CharID)
		if isOnline && onlinePlayer != nil {
			hitStats := onlinePlayer.UnbindItems(filter, true)
			if hitStats.Total == 0 {
				continue
			}
			res.AffectedCharacters++
			res.AffectedOnline++
			addSample(rec.Name, rec.CharID)
			if dryRun {
				res.Breakdown.Bag += hitStats.Bag
				res.Breakdown.MaterialBag += hitStats.MaterialBag
				res.Breakdown.Equipment += hitStats.Equipment
				res.Breakdown.Fabao += hitStats.Fabao
				res.Breakdown.Storage += hitStats.Storage
				res.Breakdown.EssenceSlot += hitStats.EssenceSlot
				res.Breakdown.Buyback += hitStats.Buyback
				res.Breakdown.Total += hitStats.Total
				res.TotalItemsUnbound += hitStats.Total
				continue
			}

			if OnlinePlayers.KickAccountWithReason(rec.AccountID, "管理员正在批量解除指定物品绑定状态，请重新登录。") {
				res.KickedOnline++
			}
			latestRec, getErr := store.GetCharacter(rec.CharID)
			if getErr != nil {
				return nil, getErr
			}
			rec = latestRec
		}

		p, err := player.NewPlayerFromRecord(rec)
		if err != nil {
			return nil, fmt.Errorf("解析角色 %s(#%d) 存档失败: %w", rec.Name, rec.CharID, err)
		}
		p.Reincarnation = rec.Reincarnation
		p.AccountStatus = rec.Status
		p.CreateTime = rec.CreatedAt
		p.LastSaveTime = rec.UpdatedAt
		p.Revision = rec.Revision

		stats := p.UnbindItems(filter, dryRun)
		if stats.Total == 0 {
			continue
		}

		if !isOnline {
			res.AffectedCharacters++
			addSample(rec.Name, rec.CharID)
		}
		res.Breakdown.Bag += stats.Bag
		res.Breakdown.MaterialBag += stats.MaterialBag
		res.Breakdown.Equipment += stats.Equipment
		res.Breakdown.Fabao += stats.Fabao
		res.Breakdown.Storage += stats.Storage
		res.Breakdown.EssenceSlot += stats.EssenceSlot
		res.Breakdown.Buyback += stats.Buyback
		res.Breakdown.Total += stats.Total
		res.TotalItemsUnbound += stats.Total

		if dryRun {
			continue
		}

		outRec, encErr := p.ToRecord()
		if encErr != nil {
			return nil, fmt.Errorf("序列化角色 %s(#%d) 存档失败: %w", rec.Name, rec.CharID, encErr)
		}
		outRec.CharID = rec.CharID
		outRec.AccountID = rec.AccountID
		outRec.SlotIndex = rec.SlotIndex
		outRec.Revision = rec.Revision

		if saveErr := store.UpdateCharacterAdmin(outRec); saveErr != nil {
			return nil, fmt.Errorf("保存角色 %s(#%d) 解绑结果失败: %w", rec.Name, rec.CharID, saveErr)
		}
	}

	if includeMails {
		mails, mailErr := store.ListUnclaimedItemMails()
		if mailErr != nil {
			return nil, mailErr
		}
		for _, mail := range mails {
			updatedData, matched := unbindMailAttachmentData(mail, filter)
			if !matched {
				continue
			}
			res.MailsUnbound++
			res.TotalItemsUnbound++
			if !dryRun {
				if err := store.UpdateMailItemAttachmentData(mail.MailID, updatedData); err != nil {
					return nil, fmt.Errorf("更新邮件 #%d 附件解绑状态失败: %w", mail.MailID, err)
				}
			}
		}
	}

	return res, nil
}
