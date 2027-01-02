package admin

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"encoding/json"
	"net/http"
	"tw_wind/config"
	"tw_wind/lib/app"
	"tw_wind/lib/player"
	"tw_wind/lib/storage"
	"unicode/utf8"
)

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
	raceCode, err := parseQueryOptionalInt8(r, "race_code")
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
		RaceCode:  raceCode,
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
		if it.IsFabao() {
			populateFabaoItemDTO(it, &dto)
		} else if it.Type == app.ItemTypeEquip || it.Slot != app.EquipSlotNone {
			dto.RequiredLevel = it.RequiredLevel
			dto.Quality = it.Quality
			dto.IsWing = it.IsWing()
			dto.IsCostume = it.IsCostume()
			dto.WingLayer = it.WingLayer
			dto.IsIdentified = it.IsIdentified
			if len(it.Qualifications) > 0 {
				dto.Qualifications = it.Qualifications
			}
			dto.AppendStatKey = it.AppendStatKey
			dto.AppendLevel = it.AppendLevel
			dto.SocketCount = it.SocketCount
			dto.InlaidCount = len(it.InlaidGems)
			if effects := config.NormalizeEquipSpecialEffects(it.SpecialEffects); len(effects) > 0 {
				dto.SpecialEffects = effects
				dto.SpecialEffectNames = config.FormatEquipSpecialEffectNames(effects)
			}
			if dto.IsWing {
				dto.InlaidFeathers = exportWingInlaidFeathers(it)
			} else {
				dto.InlaidGems = exportEquipInlaidGems(it)
			}
			bp := it.GetTotalBonusPoints()
			dto.BonusPoints = &EquipBonusPointsSpec{
				Strength:  bp.Strength,
				Defense:   bp.Defense,
				Vitality:  bp.Vitality,
				Intellect: bp.Intellect,
				Agility:   bp.Agility,
			}
			dto.CreatorName = it.CreatorName
		} else if config.IsCraftedFeatherTemplateID(it.TemplateID) {
			dto.IsFeather = true
			tier := it.FeatherTier
			if tier <= 0 {
				tier = 5
			}
			qual := it.Quality
			if qual < config.QualityGood {
				qual = config.QualityGood
			}
			dto.FeatherTier = tier
			dto.Quality = qual
			dto.IsIdentified = true
			if len(it.Qualifications) > 0 {
				dto.Qualifications = it.Qualifications
			}
			dto.FeatherStats = exportItemFeatherStats(it)
			dto.CreatorName = it.CreatorName
		}
		out = append(out, dto)
	}
	return out
}

func buildCharacterExtendedDTO(p *app.Player) characterExtendedDTO {
	activeSP := p.ActiveStatPoints()
	var unassigned int16
	if activeSP != nil {
		unassigned = activeSP.UnassignedPoints
	}
	fabaoDisplay := int8(-1)
	if p.Fabao != nil && p.Fabao.DisplaySlot >= -1 && int(p.Fabao.DisplaySlot) < app.FabaoEquipSlotCount {
		fabaoDisplay = p.Fabao.DisplaySlot
	}
	pb := player.ComputePlayerPowerBreakdown(p)
	dto := characterExtendedDTO{
		Exp:                    p.Exp,
		NextLevelExp:           p.NextLevelExp,
		Title:                  p.Title,
		RealmBadge:             p.RealmBadge,
		StorageSilver:          p.Wealth.StorageSilver,
		TongBao:                p.Wealth.TongBao,
		RechargePoints:         p.Wealth.RechargePoints,
		Cultivation:            p.Wealth.Cultivation,
		Aura:                   p.Wealth.Aura,
		PotentialPoints:        p.PotentialPoints,
		MaxPotential:           app.MaxPotentialPointsForLevel(p.Level),
		UnassignedPoints:       unassigned,
		SpecUnlocked:           p.Build.SpecUnlocked,
		Build2Unassigned:       p.Build.BuildTwo.UnassignedPoints,
		CultAttackLevel:        p.Cultivations.AttackLevel,
		CultDefenseLevel:       p.Cultivations.DefenseLevel,
		CultMagDefLevel:        p.Cultivations.MagDefLevel,
		CultSealResLevel:       p.Cultivations.SealResLevel,
		PetCultAttackLevel:     p.PetCultivations.AttackLevel,
		PetCultDefenseLevel:    p.PetCultivations.DefenseLevel,
		PetCultMagDefLevel:     p.PetCultivations.MagDefLevel,
		PetCultSealResLevel:    p.PetCultivations.SealResLevel,
		NormalCultivationPower: player.ComputeNormalCultivationPower(p),
		PowerGrandTotal:        pb.GrandTotal,
		Stamina:                p.Wealth.Stamina,
		MaxStamina:             p.Wealth.MaxStamina,
		VitalityEnergy:         p.Wealth.VitalityEnergy,
		MaxVitalityEnergy:      p.Wealth.MaxVitalityEnergy,
		SectContribution:       p.Wealth.SectContribution,
		GuildContribution:      p.Wealth.GuildContribution,
		GuildName:              p.Social.GuildName,
		Popularity:             p.Wealth.Popularity,
		ChivalryPoints:         p.Wealth.ChivalryPoints,
		ArenaPoints:            p.Wealth.ArenaPoints,
		TongXiuSkills:          exportCharacterTongXiuSkills(p),
		SectSkills:             exportCharacterSectSkills(p),
		BagItems:          exportInventoryDTOs(p.Bag),
		MaterialItems:     exportInventoryDTOs(p.MaterialBag),
		EquipItems:        exportInventoryDTOs(p.Equipment),
		FabaoItems:        exportFabaoSlotDTOs(p.Fabao),
		FabaoDisplaySlot:  fabaoDisplay,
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
	dto.Wuhun = exportCharacterWuhun(p)
	dto.Mohun = exportCharacterMohun(p)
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
	SectCode         *int64           `json:"sect_code"`
	WeaponScope      *string          `json:"weapon_scope"`
	RaceCode         *int64           `json:"race_code"`
	Gender           *int64           `json:"gender"`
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
	PotentialPoints  *int64           `json:"potential_points"`
	UnassignedPoints *int64           `json:"unassigned_points"`
	CultAttackLevel     *int64  `json:"cult_attack_level"`
	CultDefenseLevel    *int64  `json:"cult_defense_level"`
	CultMagDefLevel     *int64  `json:"cult_mag_def_level"`
	CultSealResLevel    *int64  `json:"cult_seal_res_level"`
	PetCultAttackLevel  *int64  `json:"pet_cult_attack_level"`
	PetCultDefenseLevel *int64  `json:"pet_cult_defense_level"`
	PetCultMagDefLevel  *int64  `json:"pet_cult_mag_def_level"`
	PetCultSealResLevel *int64  `json:"pet_cult_seal_res_level"`
	Stamina             *int64  `json:"stamina"`
	VitalityEnergy      *int64  `json:"vitality_energy"`
	SectContribution    *int64  `json:"sect_contribution"`
	GuildContribution   *int64  `json:"guild_contribution"`
	GuildName           *string `json:"guild_name"`
	Popularity          *int64  `json:"popularity"`
	ChivalryPoints      *int64  `json:"chivalry_points"`
	ArenaPoints         *int64  `json:"arena_points"`
}

func adjustSpecPointsByDelta(sp *app.StatPoints, delta int16) {
	if sp == nil || delta == 0 {
		return
	}
	if delta > 0 {
		sp.UnassignedPoints += delta
		return
	}
	need := -delta
	if sp.UnassignedPoints >= need {
		sp.UnassignedPoints -= need
		return
	}
	need -= sp.UnassignedPoints
	sp.UnassignedPoints = 0

	// 剩余未分配点数不足以扣减时，按当前最高项逐步从已分配五维中扣回
	fields := []*int16{&sp.Strength, &sp.Defense, &sp.Vitality, &sp.Intellect, &sp.Agility}
	for need > 0 {
		var maxPtr *int16
		for _, f := range fields {
			if *f > 0 && (maxPtr == nil || *f > *maxPtr) {
				maxPtr = f
			}
		}
		if maxPtr == nil {
			break
		}
		*maxPtr--
		need--
	}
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
	if req.SectCode != nil && (*req.SectCode < int64(app.SectWushuang) || *req.SectCode > int64(app.SectTianxuan)) {
		return nil, errors.New("门派编号仅允许 1 至 8")
	}
	if req.WeaponScope != nil {
		if _, err := app.ParseSectConvertWeaponScope(*req.WeaponScope); err != nil {
			return nil, err
		}
	}
	if req.RaceCode != nil && (*req.RaceCode < int64(app.RaceHuman) || *req.RaceCode > int64(app.RaceFeather)) {
		return nil, errors.New("种族编号仅允许 1(人族)、2(妖族)、3(海族)、4(羽族)")
	}
	if req.Gender != nil && *req.Gender != int64(app.GenderFemale) && *req.Gender != int64(app.GenderMale) {
		return nil, errors.New("性别编号仅允许 0(女) 或 1(男)")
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
	if req.PotentialPoints != nil && (*req.PotentialPoints < 0 || *req.PotentialPoints > maxCharLevel) {
		return nil, fmt.Errorf("潜能点必须在 0 至 %d 之间", maxCharLevel)
	}
	if req.UnassignedPoints != nil && (*req.UnassignedPoints < 0 || *req.UnassignedPoints > math.MaxInt16) {
		return nil, errors.New("剩余自由属性点必须在 0 至 32767 之间")
	}
	for _, pair := range []struct {
		label string
		val   *int64
	}{
		{"攻击修炼", req.CultAttackLevel},
		{"防御修炼", req.CultDefenseLevel},
		{"法防修炼", req.CultMagDefLevel},
		{"抗封修炼", req.CultSealResLevel},
		{"宠物攻击修炼", req.PetCultAttackLevel},
		{"宠物防御修炼", req.PetCultDefenseLevel},
		{"宠物法防修炼", req.PetCultMagDefLevel},
		{"宠物抗封修炼", req.PetCultSealResLevel},
	} {
		if pair.val != nil && (*pair.val < 0 || *pair.val > maxCultivationLevel) {
			return nil, fmt.Errorf("%s等级必须在 0 至 %d 之间", pair.label, maxCultivationLevel)
		}
	}
	if req.Stamina != nil && (*req.Stamina < 0 || *req.Stamina > math.MaxInt16) {
		return nil, errors.New("体力必须在 0 至 32767 之间")
	}
	if req.VitalityEnergy != nil && (*req.VitalityEnergy < 0 || *req.VitalityEnergy > math.MaxInt16) {
		return nil, errors.New("活力必须在 0 至 32767 之间")
	}
	if req.SectContribution != nil && (*req.SectContribution < 0 || *req.SectContribution > math.MaxInt32) {
		return nil, errors.New("门贡必须在 0 至 2147483647 之间")
	}
	if req.GuildContribution != nil && (*req.GuildContribution < 0 || *req.GuildContribution > math.MaxInt32) {
		return nil, errors.New("帮贡必须在 0 至 2147483647 之间")
	}
	if req.Popularity != nil && (*req.Popularity < 0 || *req.Popularity > math.MaxInt32) {
		return nil, errors.New("人气必须在 0 至 2147483647 之间")
	}
	if req.ChivalryPoints != nil && (*req.ChivalryPoints < 0 || *req.ChivalryPoints > math.MaxInt32) {
		return nil, errors.New("侠义值必须在 0 至 2147483647 之间")
	}
	if req.ArenaPoints != nil && (*req.ArenaPoints < 0 || *req.ArenaPoints > math.MaxInt32) {
		return nil, errors.New("擂台积分必须在 0 至 2147483647 之间")
	}
	if req.GuildName != nil && utf8.RuneCountInString(strings.TrimSpace(*req.GuildName)) > 24 {
		return nil, errors.New("帮派名称不能超过 24 个字符")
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
	if req.PotentialPoints != nil {
		maxPot := app.MaxPotentialPointsForLevel(p.Level)
		newPot := int16(*req.PotentialPoints)
		if newPot > maxPot {
			WriteError(w, http.StatusBadRequest, "invalid_field", fmt.Sprintf("当前 %d 级潜能点不能超过上限 %d", p.Level, maxPot))
			return
		}
		oldPot := p.PotentialPoints
		if oldPot < 0 {
			oldPot = 0
		}
		p.PotentialPoints = newPot
		if req.UnassignedPoints == nil && newPot != oldPot {
			delta := newPot - oldPot
			adjustSpecPointsByDelta(&p.Build.BuildOne, delta)
			if p.Build.SpecUnlocked {
				adjustSpecPointsByDelta(&p.Build.BuildTwo, delta)
			}
		}
		changedFields = append(changedFields, "potential_points")
	}
	if req.UnassignedPoints != nil {
		if activeSP := p.ActiveStatPoints(); activeSP != nil {
			activeSP.UnassignedPoints = int16(*req.UnassignedPoints)
		}
		changedFields = append(changedFields, "unassigned_points")
	}
	if req.CultAttackLevel != nil {
		p.Cultivations.AttackLevel = int8(*req.CultAttackLevel)
		changedFields = append(changedFields, "cult_attack_level")
	}
	if req.CultDefenseLevel != nil {
		p.Cultivations.DefenseLevel = int8(*req.CultDefenseLevel)
		changedFields = append(changedFields, "cult_defense_level")
	}
	if req.CultMagDefLevel != nil {
		p.Cultivations.MagDefLevel = int8(*req.CultMagDefLevel)
		changedFields = append(changedFields, "cult_mag_def_level")
	}
	if req.CultSealResLevel != nil {
		p.Cultivations.SealResLevel = int8(*req.CultSealResLevel)
		changedFields = append(changedFields, "cult_seal_res_level")
	}
	if req.PetCultAttackLevel != nil {
		p.PetCultivations.AttackLevel = int8(*req.PetCultAttackLevel)
		changedFields = append(changedFields, "pet_cult_attack_level")
	}
	if req.PetCultDefenseLevel != nil {
		p.PetCultivations.DefenseLevel = int8(*req.PetCultDefenseLevel)
		changedFields = append(changedFields, "pet_cult_defense_level")
	}
	if req.PetCultMagDefLevel != nil {
		p.PetCultivations.MagDefLevel = int8(*req.PetCultMagDefLevel)
		changedFields = append(changedFields, "pet_cult_mag_def_level")
	}
	if req.PetCultSealResLevel != nil {
		p.PetCultivations.SealResLevel = int8(*req.PetCultSealResLevel)
		changedFields = append(changedFields, "pet_cult_seal_res_level")
	}
	if req.Stamina != nil {
		p.Wealth.Stamina = int16(*req.Stamina)
		changedFields = append(changedFields, "stamina")
	}
	if req.VitalityEnergy != nil {
		p.Wealth.VitalityEnergy = int16(*req.VitalityEnergy)
		changedFields = append(changedFields, "vitality_energy")
	}
	if req.SectContribution != nil {
		p.Wealth.SectContribution = int32(*req.SectContribution)
		changedFields = append(changedFields, "sect_contribution")
	}
	if req.GuildContribution != nil {
		p.Wealth.GuildContribution = int32(*req.GuildContribution)
		changedFields = append(changedFields, "guild_contribution")
	}
	if req.GuildName != nil {
		p.Social.GuildName = strings.TrimSpace(*req.GuildName)
		changedFields = append(changedFields, "guild_name")
	}
	if req.Popularity != nil {
		p.Wealth.Popularity = int32(*req.Popularity)
		changedFields = append(changedFields, "popularity")
	}
	if req.ChivalryPoints != nil {
		p.Wealth.ChivalryPoints = int32(*req.ChivalryPoints)
		changedFields = append(changedFields, "chivalry_points")
	}
	if req.ArenaPoints != nil {
		p.Wealth.ArenaPoints = int32(*req.ArenaPoints)
		changedFields = append(changedFields, "arena_points")
	}

	var sectResult *app.SectConvertResult
	oldSectCode := p.SectCode
	if req.SectCode != nil && int8(*req.SectCode) != p.SectCode {
		scopeRaw := ""
		if req.WeaponScope != nil {
			scopeRaw = *req.WeaponScope
		}
		scope, err := app.ParseSectConvertWeaponScope(scopeRaw)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "invalid_weapon_scope", err.Error())
			return
		}
		res, err := p.ConvertSect(int8(*req.SectCode), scope)
		if err != nil {
			WriteError(w, http.StatusBadRequest, "invalid_sect", err.Error())
			return
		}
		sectResult = res
		changedFields = append(changedFields, "sect_code")
	}

	var raceChanged bool
	oldRaceCode := p.RaceCode
	if req.RaceCode != nil && int8(*req.RaceCode) != p.RaceCode {
		if err := p.ConvertRace(int8(*req.RaceCode)); err != nil {
			WriteError(w, http.StatusBadRequest, "invalid_race", err.Error())
			return
		}
		raceChanged = true
		changedFields = append(changedFields, "race_code")
	}

	var genderResult *app.GenderConvertResult
	oldGender := p.Gender
	if req.Gender != nil && int8(*req.Gender) != p.Gender {
		res, err := p.ConvertGender(int8(*req.Gender))
		if err != nil {
			WriteError(w, http.StatusBadRequest, "invalid_gender", err.Error())
			return
		}
		genderResult = res
		changedFields = append(changedFields, "gender")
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
		app.OnlinePlayers.KickExistingSessionWithoutSave(onlinePlayer.AccountID)
	}
	app.InvalidatePowerRankCache()

	auditDetails := map[string]any{
		"fields":       changedFields,
		"old_revision": req.Revision,
		"new_revision": outRec.Revision,
	}
	if sectResult != nil {
		auditDetails["old_sect_code"] = oldSectCode
		auditDetails["new_sect_code"] = p.SectCode
		auditDetails["weapon_scope"] = sectResult.WeaponScope
		auditDetails["converted_weapons"] = sectResult.ConvertedWeapons
	}
	if raceChanged {
		auditDetails["old_race_code"] = oldRaceCode
		auditDetails["new_race_code"] = p.RaceCode
	}
	if genderResult != nil {
		auditDetails["old_gender"] = oldGender
		auditDetails["new_gender"] = p.Gender
		auditDetails["unequipped_items"] = genderResult.UnequippedItems
	}
	s.recordAudit(r, "character.update", "character", strconv.FormatInt(int64(charID), 10), auditDetails)

	WriteJSON(w, http.StatusOK, map[string]any{
		"character": buildCharacterDetailDTO(outRec, s.resolveAccountUsername(outRec.AccountID)),
		"extended":  buildCharacterExtendedDTO(p),
	})
}

type convertCharacterRaceRequest struct {
	Revision int64 `json:"revision"`
	RaceCode int8  `json:"race_code"`
}

func (s *Server) handleConvertCharacterRace(w http.ResponseWriter, r *http.Request) {
	charID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req convertCharacterRaceRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Revision <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid_revision", "缺少有效的 revision 乐观锁版本号")
		return
	}
	if req.RaceCode < app.RaceHuman || req.RaceCode > app.RaceFeather {
		WriteError(w, http.StatusBadRequest, "invalid_race", "种族编号仅允许 1(人族)、2(妖族)、3(海族)、4(羽族)")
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
	if p.RaceCode == req.RaceCode {
		WriteError(w, http.StatusBadRequest, "same_race", "角色当前已是该种族，无需转换")
		return
	}

	oldRace := p.RaceCode
	oldSectID := p.SectID
	oldSpriteID := p.SpriteID
	if err := p.ConvertRace(req.RaceCode); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_race", err.Error())
		return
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
		case errors.Is(err, storage.ErrNotFound):
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
		default:
			WriteError(w, http.StatusInternalServerError, "character_save_error", "保存角色种族转换失败")
		}
		return
	}

	p.Revision = outRec.Revision
	p.LastSaveTime = outRec.UpdatedAt

	if onlinePlayer, ok := app.OnlinePlayers.FindPlayerByCharID(charID); ok && onlinePlayer != nil {
		app.OnlinePlayers.KickExistingSessionWithoutSave(onlinePlayer.AccountID)
	}
	app.InvalidatePowerRankCache()

	s.recordAudit(r, "character.convert_race", "character", strconv.FormatInt(int64(charID), 10), map[string]any{
		"old_race_code": oldRace,
		"new_race_code": p.RaceCode,
		"old_sect_id":   oldSectID,
		"new_sect_id":   p.SectID,
		"old_sprite_id": oldSpriteID,
		"new_sprite_id": p.SpriteID,
		"old_revision":  req.Revision,
		"new_revision":  outRec.Revision,
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"character":     buildCharacterDetailDTO(outRec, s.resolveAccountUsername(outRec.AccountID)),
		"extended":      buildCharacterExtendedDTO(p),
		"old_race_code": oldRace,
		"new_race_code": p.RaceCode,
	})
}

type convertCharacterGenderRequest struct {
	Revision int64 `json:"revision"`
	Gender   *int8 `json:"gender"`
}

func (s *Server) handleConvertCharacterGender(w http.ResponseWriter, r *http.Request) {
	charID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req convertCharacterGenderRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Revision <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid_revision", "缺少有效的 revision 乐观锁版本号")
		return
	}
	if req.Gender == nil || (*req.Gender != app.GenderFemale && *req.Gender != app.GenderMale) {
		WriteError(w, http.StatusBadRequest, "invalid_gender", "性别编号仅允许 0(女) 或 1(男)")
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
	if p.Gender == *req.Gender {
		WriteError(w, http.StatusBadRequest, "same_gender", "角色当前已是该性别，无需转换")
		return
	}

	res, err := p.ConvertGender(*req.Gender)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "gender_convert_failed", err.Error())
		return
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
		case errors.Is(err, storage.ErrNotFound):
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
		default:
			WriteError(w, http.StatusInternalServerError, "character_save_error", "保存角色性别转换失败")
		}
		return
	}

	p.Revision = outRec.Revision
	p.LastSaveTime = outRec.UpdatedAt

	if onlinePlayer, ok := app.OnlinePlayers.FindPlayerByCharID(charID); ok && onlinePlayer != nil {
		app.OnlinePlayers.KickExistingSessionWithoutSave(onlinePlayer.AccountID)
	}
	app.InvalidatePowerRankCache()

	s.recordAudit(r, "character.convert_gender", "character", strconv.FormatInt(int64(charID), 10), map[string]any{
		"old_gender":       res.OldGender,
		"new_gender":       res.NewGender,
		"old_sprite_id":    res.OldSpriteID,
		"new_sprite_id":    res.NewSpriteID,
		"old_avatar_id":    res.OldAvatarID,
		"new_avatar_id":    res.NewAvatarID,
		"unequipped_items": res.UnequippedItems,
		"old_revision":     req.Revision,
		"new_revision":     outRec.Revision,
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"character":        buildCharacterDetailDTO(outRec, s.resolveAccountUsername(outRec.AccountID)),
		"extended":         buildCharacterExtendedDTO(p),
		"old_gender":       res.OldGender,
		"new_gender":       res.NewGender,
		"old_sprite_id":    res.OldSpriteID,
		"new_sprite_id":    res.NewSpriteID,
		"unequipped_items": res.UnequippedItems,
	})
}

type convertCharacterSectRequest struct {
	Revision    int64  `json:"revision"`
	SectCode    int8   `json:"sect_code"`
	WeaponScope string `json:"weapon_scope"`
}

func (s *Server) handleConvertCharacterSect(w http.ResponseWriter, r *http.Request) {
	charID, err := parsePathInt32(r, "id")
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_id", err.Error())
		return
	}

	var req convertCharacterSectRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	if req.Revision <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid_revision", "缺少有效的 revision 乐观锁版本号")
		return
	}
	if req.SectCode < app.SectWushuang || req.SectCode > app.SectTianxuan {
		WriteError(w, http.StatusBadRequest, "invalid_sect", "门派编号仅允许 1 至 8")
		return
	}
	scope, err := app.ParseSectConvertWeaponScope(req.WeaponScope)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_weapon_scope", err.Error())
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
	if p.SectCode == req.SectCode {
		WriteError(w, http.StatusBadRequest, "same_sect", "角色当前已是该门派，无需转换")
		return
	}

	result, err := p.ConvertSect(req.SectCode, scope)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_sect", err.Error())
		return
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
		case errors.Is(err, storage.ErrNotFound):
			WriteError(w, http.StatusNotFound, "character_not_found", "指定角色不存在")
		default:
			WriteError(w, http.StatusInternalServerError, "character_save_error", "保存角色门派转换失败")
		}
		return
	}

	p.Revision = outRec.Revision
	p.LastSaveTime = outRec.UpdatedAt

	if onlinePlayer, ok := app.OnlinePlayers.FindPlayerByCharID(charID); ok && onlinePlayer != nil {
		app.OnlinePlayers.KickExistingSessionWithoutSave(onlinePlayer.AccountID)
	}
	app.InvalidatePowerRankCache()

	s.recordAudit(r, "character.convert_sect", "character", strconv.FormatInt(int64(charID), 10), map[string]any{
		"old_sect_code":     result.OldSectCode,
		"new_sect_code":     result.NewSectCode,
		"old_sect_id":       result.OldSectID,
		"new_sect_id":       result.NewSectID,
		"weapon_scope":      result.WeaponScope,
		"converted_weapons": result.ConvertedWeapons,
		"old_revision":      req.Revision,
		"new_revision":      outRec.Revision,
	})

	WriteJSON(w, http.StatusOK, map[string]any{
		"character":         buildCharacterDetailDTO(outRec, s.resolveAccountUsername(outRec.AccountID)),
		"extended":          buildCharacterExtendedDTO(p),
		"old_sect_code":     result.OldSectCode,
		"new_sect_code":     result.NewSectCode,
		"weapon_scope":      result.WeaponScope,
		"converted_weapons": result.ConvertedWeapons,
	})
}

type characterItemsRequest struct {
	Revision    int64              `json:"revision"`
	Action      string             `json:"action"`
	Container   string             `json:"container"`
	Category    string             `json:"category"`
	TemplateID  int32              `json:"template_id"`
	Count       int32              `json:"count"`
	Bind        bool               `json:"bind"`
	Slot        *int16             `json:"slot"`
	EquipSpec   *EquipCustomSpec   `json:"equip_spec,omitempty"`
	FeatherSpec *FeatherCustomSpec `json:"feather_spec,omitempty"`
	FabaoSpec   *FabaoCustomSpec   `json:"fabao_spec,omitempty"`
	DisplaySlot *int8              `json:"display_slot,omitempty"`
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
		app.OnlinePlayers.KickExistingSessionWithoutSave(onlinePlayer.AccountID)
	}
	app.InvalidatePowerRankCache()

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
		app.OnlinePlayers.KickExistingSessionWithoutSave(onlinePlayer.AccountID)
	}
	app.InvalidatePowerRankCache()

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
