package admin

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/app"
	"tw_wind/lib/storage"
)

const (
	maxMohunFragments int32 = 999999
	maxMohunExpPool   int32 = 999999999
	maxMohunGrantOnce int   = 24
)

// WuhunSlotMetaDTO 单个星宿武魂槽位元数据
type WuhunSlotMetaDTO struct {
	SlotIndex int    `json:"slot_index"`
	PartName  string `json:"part_name"`
	StarName  string `json:"star_name"`
}

// WuhunMetaDTO 武魂系统上限与槽位定义
type WuhunMetaDTO struct {
	MaxLevel int16              `json:"max_level"`
	SetStep  int16              `json:"set_step"`
	Slots    []WuhunSlotMetaDTO `json:"slots"`
}

// MohunKindMetaDTO 魔魂类型与属性元数据
type MohunKindMetaDTO struct {
	KindID         int32  `json:"kind_id"`
	Name           string `json:"name"`
	StatKey        string `json:"stat_key"`
	StatName       string `json:"stat_name"`
	ImmortalMaxVal int32  `json:"immortal_max_val"`
	IsPercent      bool   `json:"is_percent"`
}

// MohunMetaDTO 魔魂系统上限与类型定义
type MohunMetaDTO struct {
	EquipSlots     int                `json:"equip_slots"`
	MaxLevel       int16              `json:"max_level"`
	MinQuality     int8               `json:"min_quality"`
	MaxQuality     int8               `json:"max_quality"`
	MaxExpandCount int8               `json:"max_expand_count"`
	ExpPillKindID  int32              `json:"exp_pill_kind_id"`
	Kinds          []MohunKindMetaDTO `json:"kinds"`
}

// SoulCatalogMetaDTO 武魂与魔魂元数据聚合
type SoulCatalogMetaDTO struct {
	Wuhun WuhunMetaDTO `json:"wuhun"`
	Mohun MohunMetaDTO `json:"mohun"`
}

// CharacterWuhunSlotDTO 角色单个星宿武魂槽位状态
type CharacterWuhunSlotDTO struct {
	SlotIndex int    `json:"slot_index"`
	PartName  string `json:"part_name"`
	StarName  string `json:"star_name"`
	Level     int16  `json:"level"`
	TierName  string `json:"tier_name"`
}

// CharacterWuhunDTO 角色武魂状态摘要
type CharacterWuhunDTO struct {
	Name        string                  `json:"name"`
	Stage       int16                   `json:"stage"`
	Star        int16                   `json:"star"`
	SetBonusPct float64                 `json:"set_bonus_pct"`
	MaxLevel    int16                   `json:"max_level"`
	Slots       []CharacterWuhunSlotDTO `json:"slots"`
}

// MohunOrbDTO 魔魂珠展示结构
type MohunOrbDTO struct {
	InstanceID int64  `json:"instance_id,omitempty"`
	KindID     int32  `json:"kind_id"`
	Name       string `json:"name,omitempty"`
	StatKey    string `json:"stat_key,omitempty"`
	StatName   string `json:"stat_name,omitempty"`
	StatValue  int32  `json:"stat_value,omitempty"`
	IsPercent  bool   `json:"is_percent,omitempty"`
	Quality    int8   `json:"quality,omitempty"`
	Level      int16  `json:"level,omitempty"`
	IsExpPill  bool   `json:"is_exp_pill,omitempty"`
}

// MohunEquippedSlotDTO 魔魂佩戴槽位状态
type MohunEquippedSlotDTO struct {
	SlotIndex int         `json:"slot_index"`
	Orb       MohunOrbDTO `json:"orb"`
}

// CharacterMohunDTO 角色魔魂系统完整状态
type CharacterMohunDTO struct {
	Fragments     int32                  `json:"fragments"`
	HuntFragments int32                  `json:"hunt_fragments"`
	ExpPool       int32                  `json:"exp_pool"`
	ExpandCount   int8                   `json:"expand_count"`
	BagCapacity   int                    `json:"bag_capacity"`
	BagUsedSlots  int                    `json:"bag_used_slots"`
	Equipped      []MohunEquippedSlotDTO `json:"equipped"`
	PetEquipped   []MohunEquippedSlotDTO `json:"pet_equipped"`
	Bag           []MohunOrbDTO          `json:"bag"`
	HuntBag       []MohunOrbDTO          `json:"hunt_bag"`
}

// MohunEquippedSlotSpec 魔魂佩戴槽位更新请求项
type MohunEquippedSlotSpec struct {
	SlotIndex int   `json:"slot_index"`
	KindID    int32 `json:"kind_id"`
	Quality   int8  `json:"quality"`
	Level     int16 `json:"level"`
}

// GetSoulCatalogMeta 返回武魂与魔魂的全部可配置元数据与上限
func GetSoulCatalogMeta() *SoulCatalogMetaDTO {
	wSlots := make([]WuhunSlotMetaDTO, 0, app.WuhunSlotCount)
	for _, def := range app.WuhunSlotDefs {
		wSlots = append(wSlots, WuhunSlotMetaDTO{
			SlotIndex: def.SlotIndex,
			PartName:  def.PartName,
			StarName:  def.StarName,
		})
	}

	mKinds := make([]MohunKindMetaDTO, 0, len(app.MohunKinds))
	for _, k := range app.MohunKinds {
		mKinds = append(mKinds, MohunKindMetaDTO{
			KindID:         k.KindID,
			Name:           k.Name,
			StatKey:        k.StatKey,
			StatName:       k.StatName,
			ImmortalMaxVal: k.ImmortalMaxVal,
			IsPercent:      k.IsPercent,
		})
	}

	return &SoulCatalogMetaDTO{
		Wuhun: WuhunMetaDTO{
			MaxLevel: app.WuhunMaxLevel,
			SetStep:  app.WuhunSetStep,
			Slots:    wSlots,
		},
		Mohun: MohunMetaDTO{
			EquipSlots:     app.MohunEquipSlotCount,
			MaxLevel:       app.MohunMaxLevel,
			MinQuality:     config.QualityCommon,
			MaxQuality:     config.QualityImmortal,
			MaxExpandCount: app.MohunMaxExpandCount,
			ExpPillKindID:  app.MohunKindExpPill,
			Kinds:          mKinds,
		},
	}
}

func exportCharacterWuhun(p *app.Player) *CharacterWuhunDTO {
	levels := make([]int16, app.WuhunSlotCount)
	var name string
	if p != nil && p.Soul != nil {
		copy(levels, p.Soul.SlotStars)
		name = p.Soul.Name
	}

	var maxLevel int16
	maxSlot := 0
	slots := make([]CharacterWuhunSlotDTO, 0, app.WuhunSlotCount)
	for idx, def := range app.WuhunSlotDefs {
		lvl := levels[idx]
		if lvl < 0 {
			lvl = 0
		} else if lvl > app.WuhunMaxLevel {
			lvl = app.WuhunMaxLevel
		}
		levels[idx] = lvl
		if lvl > maxLevel {
			maxLevel = lvl
			maxSlot = idx
		}
		_, tierName, _ := app.WuhunQualityTier(lvl)
		slots = append(slots, CharacterWuhunSlotDTO{
			SlotIndex: def.SlotIndex,
			PartName:  def.PartName,
			StarName:  def.StarName,
			Level:     lvl,
			TierName:  tierName,
		})
	}

	stage := app.WuhunSetTier(levels)
	if name == "" && maxSlot >= 0 && maxSlot < len(app.WuhunSlotDefs) {
		name = app.WuhunSlotDefs[maxSlot].StarName
	}

	return &CharacterWuhunDTO{
		Name:        name,
		Stage:       stage,
		Star:        maxLevel,
		SetBonusPct: app.WuhunSetBonusPercent(stage),
		MaxLevel:    app.WuhunMaxLevel,
		Slots:       slots,
	}
}

func toMohunOrbDTO(orb *app.MohunOrb) MohunOrbDTO {
	if orb == nil || orb.KindID == 0 {
		return MohunOrbDTO{}
	}
	if orb.IsExpPill() {
		return MohunOrbDTO{
			InstanceID: orb.InstanceID,
			KindID:     orb.KindID,
			Name:       "魔魂经验丹",
			Quality:    config.QualityFine,
			Level:      1,
			IsExpPill:  true,
		}
	}
	dto := MohunOrbDTO{
		InstanceID: orb.InstanceID,
		KindID:     orb.KindID,
		Name:       orb.Name,
		Quality:    orb.Quality,
		Level:      orb.Level,
		StatValue:  orb.StatValue(),
	}
	if kind, ok := app.FindMohunKind(orb.KindID); ok {
		if dto.Name == "" {
			dto.Name = kind.Name
		}
		dto.StatKey = kind.StatKey
		dto.StatName = kind.StatName
		dto.IsPercent = kind.IsPercent
	}
	return dto
}

func mohunFragmentSlots(fragments int32) int {
	if fragments <= 0 {
		return 0
	}
	return int((fragments + app.MohunFragMaxStack - 1) / app.MohunFragMaxStack)
}

func exportCharacterMohun(p *app.Player) *CharacterMohunDTO {
	equipped := make([]MohunEquippedSlotDTO, app.MohunEquipSlotCount)
	petEquipped := make([]MohunEquippedSlotDTO, app.MohunEquipSlotCount)
	for i := 0; i < app.MohunEquipSlotCount; i++ {
		equipped[i] = MohunEquippedSlotDTO{SlotIndex: i}
		petEquipped[i] = MohunEquippedSlotDTO{SlotIndex: i}
	}

	dto := &CharacterMohunDTO{
		BagCapacity: app.MohunBagCols,
		Equipped:    equipped,
		PetEquipped: petEquipped,
		Bag:         make([]MohunOrbDTO, 0),
		HuntBag:     make([]MohunOrbDTO, 0),
	}
	if p == nil || p.Mohun == nil {
		return dto
	}

	ms := p.Mohun
	expand := ms.ExpandCount
	if expand < 0 {
		expand = 0
	} else if expand > app.MohunMaxExpandCount {
		expand = app.MohunMaxExpandCount
	}
	dto.Fragments = ms.Fragments
	dto.HuntFragments = ms.HuntFragments
	dto.ExpPool = ms.ExpPool
	dto.ExpandCount = expand
	dto.BagCapacity = (1 + int(expand)) * app.MohunBagCols

	for i := 0; i < app.MohunEquipSlotCount; i++ {
		dto.Equipped[i].Orb = toMohunOrbDTO(ms.Equipped[i])
		dto.PetEquipped[i].Orb = toMohunOrbDTO(ms.PetEquipped[i])
	}

	used := mohunFragmentSlots(ms.Fragments)
	for _, orb := range ms.Bag {
		if orb == nil {
			continue
		}
		dto.Bag = append(dto.Bag, toMohunOrbDTO(orb))
		used++
	}
	dto.BagUsedSlots = used

	for _, orb := range ms.HuntBag {
		if orb == nil {
			continue
		}
		dto.HuntBag = append(dto.HuntBag, toMohunOrbDTO(orb))
	}
	return dto
}

func (s *Server) handleCatalogSouls(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, http.StatusOK, GetSoulCatalogMeta())
}

type updateWuhunRequest struct {
	Revision   int64   `json:"revision"`
	SlotLevels []int16 `json:"slot_levels"`
}

func (s *Server) handleUpdateCharacterWuhun(w http.ResponseWriter, r *http.Request) {
	charID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req updateWuhunRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Revision <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid_revision", "缺少有效的 revision 乐观锁版本号")
		return
	}
	if len(req.SlotLevels) != app.WuhunSlotCount {
		WriteError(w, http.StatusBadRequest, "invalid_wuhun_slots", fmt.Sprintf("武魂槽位数量必须为 %d", app.WuhunSlotCount))
		return
	}
	for idx, lvl := range req.SlotLevels {
		if lvl < 0 || lvl > app.WuhunMaxLevel {
			WriteError(w, http.StatusBadRequest, "invalid_wuhun_level", fmt.Sprintf("槽位 %d 武魂等级必须在 0 至 %d 之间", idx, app.WuhunMaxLevel))
			return
		}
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
		WriteError(w, http.StatusInternalServerError, "character_decode_error", "解析角色存档失败")
		return
	}

	ms := p.EnsureMartialSoul()
	copy(ms.SlotStars, req.SlotLevels)
	p.SyncMartialSoulSummary()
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
		switch {
		case errors.Is(err, storage.ErrRevisionConflict):
			WriteError(w, http.StatusConflict, "revision_conflict", "角色数据版本冲突（Revision 不一致），请刷新最新存档后重试")
		case errors.Is(err, storage.ErrNotFound):
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
		default:
			WriteError(w, http.StatusInternalServerError, "character_save_error", "保存武魂修改失败")
		}
		return
	}

	if onlinePlayer, ok := app.OnlinePlayers.FindPlayerByCharID(charID); ok && onlinePlayer != nil {
		app.OnlinePlayers.KickExistingSessionWithoutSave(onlinePlayer.AccountID)
	}

	s.recordAudit(r, "character.wuhun.update", "character", strconv.FormatInt(int64(charID), 10), map[string]any{
		"slot_levels":  req.SlotLevels,
		"stage":        ms.Stage,
		"star":         ms.Star,
		"old_revision": req.Revision,
		"new_revision": outRec.Revision,
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"character": buildCharacterDetailDTO(outRec, s.resolveAccountUsername(outRec.AccountID)),
		"extended":  buildCharacterExtendedDTO(p),
	})
}

type manageMohunRequest struct {
	Revision      int64                    `json:"revision"`
	Action        string                   `json:"action"`
	Fragments     *int32                   `json:"fragments,omitempty"`
	HuntFragments *int32                   `json:"hunt_fragments,omitempty"`
	ExpPool       *int32                   `json:"exp_pool,omitempty"`
	ExpandCount   *int8                    `json:"expand_count,omitempty"`
	Equipped      *[]MohunEquippedSlotSpec `json:"equipped,omitempty"`
	PetEquipped   *[]MohunEquippedSlotSpec `json:"pet_equipped,omitempty"`
	Container     string                   `json:"container,omitempty"`
	InstanceID    int64                    `json:"instance_id,omitempty"`
	KindID        int32                    `json:"kind_id,omitempty"`
	Quality       int8                     `json:"quality,omitempty"`
	Level         int16                    `json:"level,omitempty"`
	Count         int                      `json:"count,omitempty"`
}

func validateMohunOrbSpec(kindID int32, quality int8, level int16) (name string, normQuality int8, normLevel int16, isExpPill bool, err error) {
	if kindID == app.MohunKindExpPill {
		return "魔魂经验丹", config.QualityFine, 1, true, nil
	}
	kind, ok := app.FindMohunKind(kindID)
	if !ok {
		return "", 0, 0, false, fmt.Errorf("未知的魔魂类型 %d", kindID)
	}
	if quality < config.QualityCommon || quality > config.QualityImmortal {
		return "", 0, 0, false, fmt.Errorf("魔魂品质必须在 %d 至 %d 之间", config.QualityCommon, config.QualityImmortal)
	}
	if level < 1 || level > app.MohunMaxLevel {
		return "", 0, 0, false, fmt.Errorf("魔魂等级必须在 1 至 %d 之间", app.MohunMaxLevel)
	}
	return kind.Name, quality, level, false, nil
}

func applyMohunEquippedSlots(target *[app.MohunEquipSlotCount]*app.MohunOrb, specs []MohunEquippedSlotSpec, label string) error {
	seenSlot := make(map[int]struct{}, len(specs))
	seenKind := make(map[int32]struct{}, app.MohunEquipSlotCount)
	var next [app.MohunEquipSlotCount]*app.MohunOrb

	for _, entry := range specs {
		if entry.SlotIndex < 0 || entry.SlotIndex >= app.MohunEquipSlotCount {
			return fmt.Errorf("%s槽位编号必须在 0 至 %d 之间", label, app.MohunEquipSlotCount-1)
		}
		if _, dup := seenSlot[entry.SlotIndex]; dup {
			return fmt.Errorf("%s槽位 %d 重复", label, entry.SlotIndex)
		}
		seenSlot[entry.SlotIndex] = struct{}{}
		if entry.KindID == 0 {
			continue
		}
		if entry.KindID == app.MohunKindExpPill {
			return fmt.Errorf("%s槽位 %d 不可佩戴魔魂经验丹", label, entry.SlotIndex)
		}
		name, q, lvl, _, err := validateMohunOrbSpec(entry.KindID, entry.Quality, entry.Level)
		if err != nil {
			return fmt.Errorf("%s槽位 %d: %w", label, entry.SlotIndex, err)
		}
		if _, dupKind := seenKind[entry.KindID]; dupKind {
			return fmt.Errorf("%s不可重复佩戴同类型魔魂「%s」", label, name)
		}
		seenKind[entry.KindID] = struct{}{}

		instID := app.NextItemInstanceID()
		if existing := target[entry.SlotIndex]; existing != nil && existing.InstanceID > 0 {
			instID = existing.InstanceID
		}
		next[entry.SlotIndex] = &app.MohunOrb{
			InstanceID: instID,
			KindID:     entry.KindID,
			Name:       name,
			Quality:    q,
			Level:      lvl,
			Exp:        0,
		}
	}

	*target = next
	return nil
}

func (s *Server) handleManageCharacterMohun(w http.ResponseWriter, r *http.Request) {
	charID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req manageMohunRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Revision <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid_revision", "缺少有效的 revision 乐观锁版本号")
		return
	}

	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "update_state", "grant_bag", "edit_bag", "remove_bag":
	default:
		WriteError(w, http.StatusBadRequest, "invalid_action", "无效的魔魂操作类型，仅支持 update_state、grant_bag、edit_bag、remove_bag")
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
		WriteError(w, http.StatusInternalServerError, "character_decode_error", "解析角色存档失败")
		return
	}

	ms := p.EnsureMohun()
	auditDetail := map[string]any{
		"action": action,
	}

	switch action {
	case "update_state":
		if req.Fragments != nil {
			if *req.Fragments < 0 || *req.Fragments > maxMohunFragments {
				WriteError(w, http.StatusBadRequest, "invalid_fragments", fmt.Sprintf("魔魂碎片必须在 0 至 %d 之间", maxMohunFragments))
				return
			}
			ms.Fragments = *req.Fragments
			auditDetail["fragments"] = ms.Fragments
		}
		if req.HuntFragments != nil {
			if *req.HuntFragments < 0 || *req.HuntFragments > maxMohunFragments {
				WriteError(w, http.StatusBadRequest, "invalid_hunt_fragments", fmt.Sprintf("猎魔碎片必须在 0 至 %d 之间", maxMohunFragments))
				return
			}
			ms.HuntFragments = *req.HuntFragments
			auditDetail["hunt_fragments"] = ms.HuntFragments
		}
		if req.ExpPool != nil {
			if *req.ExpPool < 0 || *req.ExpPool > maxMohunExpPool {
				WriteError(w, http.StatusBadRequest, "invalid_exp_pool", fmt.Sprintf("魔魂经验池必须在 0 至 %d 之间", maxMohunExpPool))
				return
			}
			ms.ExpPool = *req.ExpPool
			auditDetail["exp_pool"] = ms.ExpPool
		}
		if req.ExpandCount != nil {
			ec := *req.ExpandCount
			if ec < 0 || ec > app.MohunMaxExpandCount {
				WriteError(w, http.StatusBadRequest, "invalid_expand_count", fmt.Sprintf("魔魂背包扩容次数必须在 0 至 %d 之间", app.MohunMaxExpandCount))
				return
			}
			newCap := (1 + int(ec)) * app.MohunBagCols
			usedSlots := p.MohunUsedBagSlots()
			if usedSlots > newCap {
				WriteError(w, http.StatusBadRequest, "mohun_bag_shrink_conflict", fmt.Sprintf("背包当前已占用 %d 格，超出目标容量 %d 格", usedSlots, newCap))
				return
			}
			ms.ExpandCount = ec
			auditDetail["expand_count"] = ec
		}
		if req.Equipped != nil {
			if err := applyMohunEquippedSlots(&ms.Equipped, *req.Equipped, "人物魔魂"); err != nil {
				WriteError(w, http.StatusBadRequest, "invalid_mohun_equipped", err.Error())
				return
			}
			auditDetail["equipped_updated"] = true
		}
		if req.PetEquipped != nil {
			if err := applyMohunEquippedSlots(&ms.PetEquipped, *req.PetEquipped, "宠物魔魂"); err != nil {
				WriteError(w, http.StatusBadRequest, "invalid_pet_mohun_equipped", err.Error())
				return
			}
			auditDetail["pet_equipped_updated"] = true
		}

	case "grant_bag":
		cnt := req.Count
		if cnt <= 0 {
			cnt = 1
		}
		if cnt > maxMohunGrantOnce {
			WriteError(w, http.StatusBadRequest, "invalid_count", fmt.Sprintf("单次发放魔魂数量必须在 1 至 %d 之间", maxMohunGrantOnce))
			return
		}
		name, q, lvl, _, err := validateMohunOrbSpec(req.KindID, req.Quality, req.Level)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "invalid_mohun_spec", err.Error())
			return
		}
		used := p.MohunUsedBagSlots()
		capSlots := p.MohunBagCapacity()
		if used+cnt > capSlots {
			WriteError(w, http.StatusBadRequest, "mohun_bag_full", fmt.Sprintf("魔魂背包空间不足（已用 %d / 容量 %d，无法再发放 %d 颗）", used, capSlots, cnt))
			return
		}
		for i := 0; i < cnt; i++ {
			ms.Bag = append(ms.Bag, &app.MohunOrb{
				InstanceID: app.NextItemInstanceID(),
				KindID:     req.KindID,
				Name:       name,
				Quality:    q,
				Level:      lvl,
				Exp:        0,
			})
		}
		auditDetail["kind_id"] = req.KindID
		auditDetail["name"] = name
		auditDetail["quality"] = q
		auditDetail["level"] = lvl
		auditDetail["count"] = cnt

	case "edit_bag":
		if req.InstanceID <= 0 {
			WriteError(w, http.StatusBadRequest, "invalid_instance_id", "缺少有效的魔魂实例 ID")
			return
		}
		name, q, lvl, _, err := validateMohunOrbSpec(req.KindID, req.Quality, req.Level)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "invalid_mohun_spec", err.Error())
			return
		}
		container := strings.ToLower(strings.TrimSpace(req.Container))
		list := ms.Bag
		if container == "hunt_bag" {
			list = ms.HuntBag
		}
		var target *app.MohunOrb
		for _, orb := range list {
			if orb != nil && orb.InstanceID == req.InstanceID {
				target = orb
				break
			}
		}
		if target == nil {
			WriteError(w, http.StatusNotFound, "mohun_not_found", "未找到指定实例的魔魂")
			return
		}
		target.KindID = req.KindID
		target.Name = name
		target.Quality = q
		target.Level = lvl
		target.Exp = 0
		auditDetail["container"] = container
		auditDetail["instance_id"] = req.InstanceID
		auditDetail["kind_id"] = req.KindID
		auditDetail["name"] = name
		auditDetail["quality"] = q
		auditDetail["level"] = lvl

	case "remove_bag":
		if req.InstanceID <= 0 {
			WriteError(w, http.StatusBadRequest, "invalid_instance_id", "缺少有效的魔魂实例 ID")
			return
		}
		container := strings.ToLower(strings.TrimSpace(req.Container))
		listPtr := &ms.Bag
		if container == "hunt_bag" {
			listPtr = &ms.HuntBag
		}
		list := *listPtr
		idx := -1
		for i, orb := range list {
			if orb != nil && orb.InstanceID == req.InstanceID {
				idx = i
				break
			}
		}
		if idx < 0 {
			WriteError(w, http.StatusNotFound, "mohun_not_found", "未找到指定实例的魔魂")
			return
		}
		removed := list[idx]
		*listPtr = append(list[:idx], list[idx+1:]...)
		auditDetail["container"] = container
		auditDetail["instance_id"] = req.InstanceID
		auditDetail["kind_id"] = removed.KindID
		auditDetail["name"] = removed.Name
	}

	p.SyncMartialSoulSummary()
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
		switch {
		case errors.Is(err, storage.ErrRevisionConflict):
			WriteError(w, http.StatusConflict, "revision_conflict", "角色数据版本冲突（Revision 不一致），请刷新最新存档后重试")
		case errors.Is(err, storage.ErrNotFound):
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
		default:
			WriteError(w, http.StatusInternalServerError, "character_save_error", "保存魔魂修改失败")
		}
		return
	}

	if onlinePlayer, ok := app.OnlinePlayers.FindPlayerByCharID(charID); ok && onlinePlayer != nil {
		app.OnlinePlayers.KickExistingSessionWithoutSave(onlinePlayer.AccountID)
	}

	auditDetail["old_revision"] = req.Revision
	auditDetail["new_revision"] = outRec.Revision
	s.recordAudit(r, "character.mohun_"+action, "character", strconv.FormatInt(int64(charID), 10), auditDetail)

	WriteJSON(w, http.StatusOK, map[string]any{
		"character": buildCharacterDetailDTO(outRec, s.resolveAccountUsername(outRec.AccountID)),
		"extended":  buildCharacterExtendedDTO(p),
	})
}
