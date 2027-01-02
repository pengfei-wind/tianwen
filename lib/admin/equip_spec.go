package admin

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"tw_wind/config"
	"tw_wind/lib/app"
)

const (
	maxEquipCreatorRunes = 24
	maxEquipBonusLines   = 2
)

// EquipBonusPointsSpec 装备附加五维属性点请求结构
type EquipBonusPointsSpec struct {
	Strength  int16 `json:"strength"`
	Defense   int16 `json:"defense"`
	Vitality  int16 `json:"vitality"`
	Intellect int16 `json:"intellect"`
	Agility   int16 `json:"agility"`
}

// EquipCustomSpec 单件装备定制或编辑参数
type EquipCustomSpec struct {
	TemplateID     int32                       `json:"template_id,omitempty"`
	Quality        *int8                       `json:"quality,omitempty"`
	WingLayer      *int8                       `json:"wing_layer,omitempty"`
	IsIdentified   *bool                       `json:"is_identified,omitempty"`
	QualTier       string                      `json:"qual_tier,omitempty"`
	QualPercent    *int16                      `json:"qual_percent,omitempty"`
	Qualifications []config.QualificationEntry `json:"qualifications,omitempty"`
	AppendStatKey  *string                     `json:"append_stat_key,omitempty"`
	AppendLevel    *int8                       `json:"append_level,omitempty"`
	SocketCount    *int8                       `json:"socket_count,omitempty"`
	SpecialEffects *[]int32                    `json:"special_effects,omitempty"`
	BonusPoints    *EquipBonusPointsSpec       `json:"bonus_points,omitempty"`
	WingFeathers   *[]WingFeatherSlotSpec      `json:"wing_feathers,omitempty"`
	InlaidGems     *[]EquipGemSlotSpec         `json:"inlaid_gems,omitempty"`
	CreatorName    *string                     `json:"creator_name,omitempty"`
	Bind           *bool                       `json:"bind,omitempty"`
}

// GemTemplateOptionDTO 可镶嵌灵石模板选项
type GemTemplateOptionDTO struct {
	TemplateID int32  `json:"template_id"`
	Name       string `json:"name"`
	Level      int8   `json:"level"`
	StatKey    string `json:"stat_key"`
	StatName   string `json:"stat_name"`
	Value      int32  `json:"value"`
}

// GemMetaDTO 普通装备镶嵌灵石元数据与上限
type GemMetaDTO struct {
	MaxSockets int8                   `json:"max_sockets"`
	MaxLevel   int8                   `json:"max_level"`
	Templates  []GemTemplateOptionDTO `json:"templates"`
}

// InlaidGemDTO 非羽翼装备凹槽内已镶嵌灵石详情
type InlaidGemDTO struct {
	SlotIndex  int8   `json:"slot_index"`
	TemplateID int32  `json:"template_id"`
	Name       string `json:"name"`
	Level      int8   `json:"level"`
	StatKey    string `json:"stat_key"`
	StatName   string `json:"stat_name"`
	Value      int32  `json:"value"`
}

// EquipGemSlotSpec 非羽翼装备单个槽位（1..6）的灵石配置
type EquipGemSlotSpec struct {
	SlotIndex  int8  `json:"slot_index"`
	TemplateID int32 `json:"template_id"`
}

// CraftedFeatherStatsDTO 成品羽毛属性摘要
type CraftedFeatherStatsDTO struct {
	PhysAtk int32 `json:"phys_atk,omitempty"`
	MagAtk  int32 `json:"mag_atk,omitempty"`
	PhysDef int32 `json:"phys_def,omitempty"`
	MagDef  int32 `json:"mag_def,omitempty"`
	MaxHP   int32 `json:"max_hp,omitempty"`
}

// InlaidFeatherDTO 羽翼凹槽内镶嵌的成品羽毛详情
type InlaidFeatherDTO struct {
	SlotIndex      int8                        `json:"slot_index"`
	InstanceID     int64                       `json:"instance_id,omitempty"`
	TemplateID     int32                       `json:"template_id"`
	Name           string                      `json:"name"`
	FeatherTier    int8                        `json:"feather_tier"`
	Quality        int8                        `json:"quality"`
	Qualifications []config.QualificationEntry `json:"qualifications,omitempty"`
	CreatorName    string                      `json:"creator_name,omitempty"`
	Stats          CraftedFeatherStatsDTO      `json:"stats"`
}

// FeatherCustomSpec 成品羽毛定制或编辑参数
type FeatherCustomSpec struct {
	TemplateID     int32                       `json:"template_id,omitempty"`
	FeatherTier    *int8                       `json:"feather_tier,omitempty"`
	Quality        *int8                       `json:"quality,omitempty"`
	QualTier       string                      `json:"qual_tier,omitempty"`
	QualPercent    *int16                      `json:"qual_percent,omitempty"`
	Qualifications []config.QualificationEntry `json:"qualifications,omitempty"`
	CreatorName    *string                     `json:"creator_name,omitempty"`
	Bind           *bool                       `json:"bind,omitempty"`
}

// WingFeatherSlotSpec 羽翼单个槽位（1..6）的羽毛配置
type WingFeatherSlotSpec struct {
	SlotIndex   int8   `json:"slot_index"`
	TemplateID  int32  `json:"template_id"`
	FeatherTier int8   `json:"feather_tier,omitempty"`
	Quality     int8   `json:"quality,omitempty"`
	QualTier    string `json:"qual_tier,omitempty"`
	QualPercent *int16 `json:"qual_percent,omitempty"`
	CreatorName string `json:"creator_name,omitempty"`
}

// FeatherTemplateOptionDTO 成品羽毛模板选项
type FeatherTemplateOptionDTO struct {
	TemplateID int32                  `json:"template_id"`
	Name       string                 `json:"name"`
	BaseStats  CraftedFeatherStatsDTO `json:"base_stats"`
}

// FeatherTierOptionDTO 精羽成色档位选项
type FeatherTierOptionDTO struct {
	Tier     int8   `json:"tier"`
	Name     string `json:"name"`
	ScalePct int32  `json:"scale_pct"`
}

// FeatherQualityOptionDTO 成品羽毛品质选项
type FeatherQualityOptionDTO struct {
	Quality int8   `json:"quality"`
	Name    string `json:"name"`
	Pct     int32  `json:"pct"`
}

// FeatherMetaDTO 成品羽毛全部上限与可选项
type FeatherMetaDTO struct {
	MaxSlots  int8                       `json:"max_slots"`
	Templates []FeatherTemplateOptionDTO `json:"templates"`
	Tiers     []FeatherTierOptionDTO     `json:"tiers"`
	Qualities []FeatherQualityOptionDTO  `json:"qualities"`
	QualTiers []EquipQualTierMeta        `json:"qual_tiers"`
}

// GetFeatherCatalogMeta 返回成品羽毛的模板、成色、品质与资质档位元数据

func buildValidatedQualifications(
	allowed []EquipStatOption,
	tierName string,
	qualPct *int16,
	customList []config.QualificationEntry,
	fallbackTier string,
) ([]config.QualificationEntry, error) {
	if len(allowed) == 0 {
		return nil, errors.New("目标没有可鉴定的属性")
	}
	allowedByKey := make(map[string]EquipStatOption, len(allowed))
	for _, opt := range allowed {
		allowedByKey[opt.Key] = opt
	}

	if len(customList) > 0 {
		entries := make([]config.QualificationEntry, 0, len(customList))
		seen := make(map[string]struct{}, len(customList))
		for _, entry := range customList {
			key := strings.TrimSpace(entry.StatKey)
			opt, ok := allowedByKey[key]
			if !ok {
				return nil, fmt.Errorf("不支持的资质属性 %q", key)
			}
			if _, dup := seen[key]; dup {
				return nil, fmt.Errorf("资质属性 %q 重复", key)
			}
			seen[key] = struct{}{}
			tierMeta, ok := lookupQualTierRange(entry.TierName)
			if !ok {
				return nil, fmt.Errorf("无效的资质档位 %q，仅支持精良、优质、卓越、完美", entry.TierName)
			}
			if entry.Percent < tierMeta.Min || entry.Percent > tierMeta.Max {
				return nil, fmt.Errorf("资质档位「%s」百分比必须在 %d%% 至 %d%% 之间", tierMeta.Name, tierMeta.Min, tierMeta.Max)
			}
			entries = append(entries, config.QualificationEntry{
				StatKey:  opt.Key,
				StatName: opt.Name,
				TierName: tierMeta.Name,
				Percent:  entry.Percent,
			})
		}
		return entries, nil
	}

	resolvedTier := strings.TrimSpace(tierName)
	if resolvedTier == "" {
		resolvedTier = strings.TrimSpace(fallbackTier)
	}
	if resolvedTier == "" {
		resolvedTier = config.QualTierFine
	}
	tierMeta, ok := lookupQualTierRange(resolvedTier)
	if !ok {
		return nil, fmt.Errorf("无效的资质档位 %q，仅支持精良、优质、卓越、完美", resolvedTier)
	}
	var pct int16
	if qualPct != nil {
		pct = *qualPct
		if pct < tierMeta.Min || pct > tierMeta.Max {
			return nil, fmt.Errorf("资质档位「%s」百分比必须在 %d%% 至 %d%% 之间", tierMeta.Name, tierMeta.Min, tierMeta.Max)
		}
	} else {
		pct = config.RollQualificationPercentForTier(tierMeta.Name)
	}

	entries := make([]config.QualificationEntry, 0, len(allowed))
	for _, opt := range allowed {
		entries = append(entries, config.QualificationEntry{
			StatKey:  opt.Key,
			StatName: opt.Name,
			TierName: tierMeta.Name,
			Percent:  pct,
		})
	}
	return entries, nil
}

// EquipQualTierMeta 单个鉴定资质档位及其允许百分比区间
type EquipQualTierMeta struct {
	Name string `json:"name"`
	Min  int16  `json:"min"`
	Max  int16  `json:"max"`
}

// EquipStatOption 装备资质或追加的可选属性词条
type EquipStatOption struct {
	Key           string `json:"key"`
	Name          string `json:"name"`
	ValuePerLevel int32  `json:"value_per_level,omitempty"`
}

// EquipLevelVariant 同部位同系装备的不同等级模板选项
type EquipLevelVariant struct {
	TemplateID    int32  `json:"template_id"`
	Name          string `json:"name"`
	RequiredLevel int16  `json:"required_level"`
}

// EquipmentMetaDTO 装备模板上限与可选项
type EquipmentMetaDTO struct {
	TemplateID             int32                           `json:"template_id"`
	Name                   string                          `json:"name"`
	PartName               string                          `json:"part_name"`
	RequiredLevel          int16                           `json:"required_level"`
	RequiredSect           string                          `json:"required_sect"`
	IsWing                 bool                            `json:"is_wing"`
	IsCostume              bool                            `json:"is_costume,omitempty"`
	CanAppraise            bool                            `json:"can_appraise"`
	CanAppend              bool                            `json:"can_append"`
	DefaultQuality         int8                            `json:"default_quality"`
	MaxQuality             int8                            `json:"max_quality"`
	MinWingLayer           int8                            `json:"min_wing_layer"`
	MaxWingLayer           int8                            `json:"max_wing_layer"`
	MaxAppendLevel         int8                            `json:"max_append_level"`
	MaxSockets             int8                            `json:"max_sockets"`
	BonusMaxLines          int                             `json:"bonus_max_lines"`
	BonusSingleCap         int16                           `json:"bonus_single_cap"`
	BonusTotalCap          int16                           `json:"bonus_total_cap"`
	QualTiers              []EquipQualTierMeta             `json:"qual_tiers"`
	QualStats              []EquipStatOption               `json:"qual_stats"`
	AppendStats            []EquipStatOption               `json:"append_stats"`
	EligibleSpecialEffects []config.EquipSpecialEffectMeta `json:"eligible_special_effects,omitempty"`
	MaxSpecialEffects      int                             `json:"max_special_effects"`
	LevelVariants          []EquipLevelVariant             `json:"level_variants"`
}

func equipQualTierMetas() []EquipQualTierMeta {
	ranges := config.QualificationTierRanges()
	out := make([]EquipQualTierMeta, 0, len(ranges))
	for _, r := range ranges {
		out = append(out, EquipQualTierMeta{Name: r.Name, Min: r.Min, Max: r.Max})
	}
	return out
}

func lookupQualTierRange(tierName string) (EquipQualTierMeta, bool) {
	r, ok := config.LookupQualificationTierRange(tierName)
	if !ok {
		return EquipQualTierMeta{}, false
	}
	return EquipQualTierMeta{Name: r.Name, Min: r.Min, Max: r.Max}, true
}

func collectTemplateQualStats(tpl *config.EquipmentTemplate, quality int8) []EquipStatOption {
	if tpl == nil || !tpl.CanAppraise() {
		return make([]EquipStatOption, 0)
	}
	raw := config.CollectEquipmentQualStats(tpl.ComputeStats(quality, 0))
	out := make([]EquipStatOption, 0, len(raw))
	for _, opt := range raw {
		out = append(out, EquipStatOption{Key: opt.Key, Name: opt.Name})
	}
	return out
}

func collectTemplateAppendStats(tpl *config.EquipmentTemplate, quality int8) []EquipStatOption {
	if tpl == nil {
		return make([]EquipStatOption, 0)
	}
	var defs []config.EquipAppendStatDef
	if config.IsWingTemplate(tpl) {
		defs = config.AllWingAppendStats()
	} else if tpl.CanAppend() {
		defs = tpl.AvailableAppendStats(quality)
	}
	out := make([]EquipStatOption, 0, len(defs))
	for _, def := range defs {
		out = append(out, EquipStatOption{
			Key:           def.Key,
			Name:          def.Name,
			ValuePerLevel: def.ValuePerLevel,
		})
	}
	return out
}

func collectTemplateSpecialEffects(tpl *config.EquipmentTemplate) []config.EquipSpecialEffectMeta {
	ids := config.EligibleEquipSpecialEffects(tpl)
	if len(ids) == 0 {
		return nil
	}
	out := make([]config.EquipSpecialEffectMeta, 0, len(ids))
	for _, id := range ids {
		if meta, ok := config.GetEquipSpecialEffectMeta(id); ok {
			out = append(out, meta)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func equipBonusCaps(tpl *config.EquipmentTemplate) (maxLines int, singleCap int16, totalCap int16) {
	if tpl == nil {
		return 0, 0, 0
	}
	if config.IsWingTemplate(tpl) {
		total := config.WingWutongMaxBonusForLevel(tpl.RequiredLevel)
		if total <= 0 {
			return 0, 0, 0
		}
		single := config.WingWutongSingleStatCap
		if single > total {
			single = total
		}
		return maxEquipBonusLines, single, total
	}
	if tpl.RequiredLevel < config.BronzeCraftMinLevel {
		return 0, 0, 0
	}
	single := config.BronzeSingleLineBonusPoints(tpl.RequiredLevel)
	total := config.BronzeMaxBonusStatPoints(tpl.RequiredLevel)
	return maxEquipBonusLines, single, total
}

func isCompatibleEquipVariant(base, cand *config.EquipmentTemplate) bool {
	if base == nil || cand == nil || base.Slot != cand.Slot {
		return false
	}
	baseIsWing := config.IsWingTemplate(base)
	candIsWing := config.IsWingTemplate(cand)
	if baseIsWing != candIsWing {
		return false
	}
	if baseIsWing {
		return config.ResolveWingType(base.TemplateID, base.Name) == config.ResolveWingType(cand.TemplateID, cand.Name)
	}
	return config.ParseSectCode(base.RequiredSect) == config.ParseSectCode(cand.RequiredSect)
}

func listEquipLevelVariants(base *config.EquipmentTemplate) []EquipLevelVariant {
	if base == nil {
		return make([]EquipLevelVariant, 0)
	}
	all := config.GetAllEquipmentTemplates()
	variants := make([]EquipLevelVariant, 0)
	for _, cand := range all {
		if !isCompatibleEquipVariant(base, cand) {
			continue
		}
		variants = append(variants, EquipLevelVariant{
			TemplateID:    cand.TemplateID,
			Name:          cand.Name,
			RequiredLevel: cand.RequiredLevel,
		})
	}
	sort.Slice(variants, func(i, j int) bool {
		if variants[i].RequiredLevel != variants[j].RequiredLevel {
			return variants[i].RequiredLevel < variants[j].RequiredLevel
		}
		return variants[i].TemplateID < variants[j].TemplateID
	})
	return variants
}

func costumeGenderLabel(requiredGender int8) string {
	switch requiredGender {
	case 1:
		return "男"
	case 2:
		return "女"
	default:
		return "通用"
	}
}

func getCostumeEquipmentMeta(tpl *config.CostumeTemplate) *EquipmentMetaDTO {
	visible := config.VisibleCostumeTemplates()
	variants := make([]EquipLevelVariant, 0, len(visible)+1)
	foundSelf := false
	for _, c := range visible {
		if c == nil {
			continue
		}
		if c.TemplateID == tpl.TemplateID {
			foundSelf = true
		}
		variants = append(variants, EquipLevelVariant{
			TemplateID:    c.TemplateID,
			Name:          c.Name,
			RequiredLevel: 1,
		})
	}
	if !foundSelf {
		variants = append([]EquipLevelVariant{{
			TemplateID:    tpl.TemplateID,
			Name:          tpl.Name,
			RequiredLevel: 1,
		}}, variants...)
	}
	return &EquipmentMetaDTO{
		TemplateID:     tpl.TemplateID,
		Name:           tpl.Name,
		PartName:       "时装",
		RequiredLevel:  1,
		RequiredSect:   costumeGenderLabel(tpl.RequiredGender),
		IsCostume:      true,
		DefaultQuality: config.QualityImmortal,
		MaxQuality:     config.QualityImmortal,
		BonusMaxLines:  maxEquipBonusLines,
		BonusSingleCap: config.CostumeReforgeSingleStatCap,
		BonusTotalCap:  config.CostumeReforgeMaxBonusPoints,
		QualTiers:      make([]EquipQualTierMeta, 0),
		QualStats:      make([]EquipStatOption, 0),
		AppendStats:    make([]EquipStatOption, 0),
		LevelVariants:  variants,
	}
}

func validateCostumeBonusPointsLimits(bp EquipBonusPointsSpec) error {
	values := []struct {
		name string
		val  int16
	}{
		{name: "力量", val: bp.Strength},
		{name: "防御", val: bp.Defense},
		{name: "体力", val: bp.Vitality},
		{name: "智力", val: bp.Intellect},
		{name: "敏捷", val: bp.Agility},
	}
	nonZeroLines := 0
	var total int32
	for _, entry := range values {
		if entry.val < 0 {
			return fmt.Errorf("时装附加属性「%s」不能为负数", entry.name)
		}
		if entry.val == 0 {
			continue
		}
		nonZeroLines++
		if entry.val > config.CostumeReforgeSingleStatCap {
			return fmt.Errorf("时装附加属性「%s」(%d) 超过上限 %d", entry.name, entry.val, config.CostumeReforgeSingleStatCap)
		}
		total += int32(entry.val)
	}
	if nonZeroLines > maxEquipBonusLines {
		return fmt.Errorf("时装附加五维属性最多允许 %d 条非零词条", maxEquipBonusLines)
	}
	if total > int32(config.CostumeReforgeMaxBonusPoints) {
		return fmt.Errorf("时装附加五维属性合计 (%d) 超过上限 %d", total, config.CostumeReforgeMaxBonusPoints)
	}
	return nil
}

func applyCostumeCustomSpec(item *app.Item, spec *EquipCustomSpec) error {
	if _, ok := config.GetCostumeTemplate(item.TemplateID); !ok {
		return fmt.Errorf("未找到时装模板 %d", item.TemplateID)
	}
	if spec.TemplateID != 0 && spec.TemplateID != item.TemplateID {
		candTpl, ok := config.GetCostumeTemplate(spec.TemplateID)
		if !ok || candTpl == nil {
			return fmt.Errorf("未找到目标时装模板 %d", spec.TemplateID)
		}
		item.TemplateID = candTpl.TemplateID
		item.Name = candTpl.Name
		item.Slot = app.EquipSlotTalisman
		item.RequiredLevel = 1
		item.Quality = config.QualityImmortal
	}
	if spec.WingLayer != nil && *spec.WingLayer != 0 {
		return errors.New("时装不支持设置羽翼层数")
	}
	if spec.SocketCount != nil && *spec.SocketCount != 0 {
		return errors.New("时装不支持开孔")
	}
	if spec.AppendLevel != nil && *spec.AppendLevel != 0 {
		return errors.New("时装不支持追加")
	}
	if spec.IsIdentified != nil && *spec.IsIdentified {
		return errors.New("时装不支持资质鉴定")
	}
	if spec.SpecialEffects != nil && len(*spec.SpecialEffects) > 0 {
		return errors.New("时装不支持装备特效")
	}
	if spec.InlaidGems != nil && len(*spec.InlaidGems) > 0 {
		return errors.New("时装不支持镶嵌灵石")
	}
	if spec.WingFeathers != nil && len(*spec.WingFeathers) > 0 {
		return errors.New("时装不支持镶嵌羽毛")
	}
	if spec.Quality != nil && *spec.Quality != config.QualityImmortal {
		return errors.New("时装品质固定为仙品")
	}
	if spec.BonusPoints != nil {
		if err := validateCostumeBonusPointsLimits(*spec.BonusPoints); err != nil {
			return err
		}
		item.BonusPoints = app.StatPoints{
			Strength:  spec.BonusPoints.Strength,
			Defense:   spec.BonusPoints.Defense,
			Vitality:  spec.BonusPoints.Vitality,
			Intellect: spec.BonusPoints.Intellect,
			Agility:   spec.BonusPoints.Agility,
		}
		item.AppraisalBonus = app.StatPoints{}
	}
	if spec.Bind != nil {
		item.IsBind = *spec.Bind
	}
	if spec.CreatorName != nil {
		creator := strings.TrimSpace(*spec.CreatorName)
		if utf8.RuneCountInString(creator) > maxEquipCreatorRunes {
			return fmt.Errorf("打造者名称不能超过 %d 个字符", maxEquipCreatorRunes)
		}
		item.CreatorName = creator
	}
	item.Quality = config.QualityImmortal
	item.EnhanceLevel = 0
	item.Slot = app.EquipSlotTalisman
	item.RequiredLevel = 1
	item.IsIdentified = false
	item.Qualifications = nil
	item.SyncMetaFromTemplate()
	item.CalculateScore()
	return nil
}

// GetEquipmentMeta 返回指定装备模板的全部属性上限与可选词条
func GetEquipmentMeta(templateID int32) (*EquipmentMetaDTO, error) {
	if config.IsCostumeTemplateID(templateID) {
		if cTpl, ok := config.GetCostumeTemplate(templateID); ok && cTpl != nil {
			return getCostumeEquipmentMeta(cTpl), nil
		}
	}
	tpl, ok := config.GetEquipmentTemplate(templateID)
	if !ok || tpl == nil {
		return nil, fmt.Errorf("未找到装备模板 %d", templateID)
	}
	isWing := config.IsWingTemplate(tpl)
	defaultQuality := config.ParseQualityTier(tpl.Quality)
	if defaultQuality < config.QualityCommon {
		defaultQuality = config.QualityCommon
	}
	if defaultQuality > config.QualityImmortal {
		defaultQuality = config.QualityImmortal
	}
	maxLines, singleCap, totalCap := equipBonusCaps(tpl)
	tiers := equipQualTierMetas()

	return &EquipmentMetaDTO{
		TemplateID:             tpl.TemplateID,
		Name:                   tpl.Name,
		PartName:               strings.TrimSpace(tpl.PartName),
		RequiredLevel:          tpl.RequiredLevel,
		RequiredSect:           strings.TrimSpace(tpl.RequiredSect),
		IsWing:                 isWing,
		CanAppraise:            tpl.CanAppraise(),
		CanAppend:              tpl.CanAppend() || isWing,
		DefaultQuality:         defaultQuality,
		MaxQuality:             config.QualityImmortal,
		MinWingLayer:           config.WingMinLayer,
		MaxWingLayer:           config.WingMaxLayer,
		MaxAppendLevel:         config.MaxEquipmentAppendLevel,
		MaxSockets:             config.MaxEquipmentSockets,
		BonusMaxLines:          maxLines,
		BonusSingleCap:         singleCap,
		BonusTotalCap:          totalCap,
		QualTiers:              tiers,
		QualStats:              collectTemplateQualStats(tpl, defaultQuality),
		AppendStats:            collectTemplateAppendStats(tpl, defaultQuality),
		EligibleSpecialEffects: collectTemplateSpecialEffects(tpl),
		MaxSpecialEffects:      config.MaxEquipSpecialEffects,
		LevelVariants:          listEquipLevelVariants(tpl),
	}, nil
}

func maxOccupiedGemSlotCount(gems []app.InlaidGem) int8 {
	var maxSlot int8
	var validCount int8
	for _, g := range gems {
		if g.GemID == 0 {
			continue
		}
		validCount++
		if g.SlotIndex > maxSlot {
			maxSlot = g.SlotIndex
		}
	}
	if validCount > maxSlot {
		return validCount
	}
	return maxSlot
}

// ApplyEquipCustomSpec 按游戏上限校验并应用装备属性修改
func ApplyEquipCustomSpec(item *app.Item, spec *EquipCustomSpec) error {
	if item == nil {
		return errors.New("装备实例为空")
	}
	if spec == nil {
		return nil
	}
	if item.Type != app.ItemTypeEquip && item.Slot == app.EquipSlotNone {
		return errors.New("目标物品不是装备，无法修改装备属性")
	}
	if item.IsCostume() {
		return applyCostumeCustomSpec(item, spec)
	}

	origTpl, hasOrigTpl := config.GetEquipmentTemplate(item.TemplateID)
	if !hasOrigTpl || origTpl == nil {
		return fmt.Errorf("未找到装备模板 %d", item.TemplateID)
	}

	targetTpl := origTpl
	templateChanged := false
	if spec.TemplateID != 0 && spec.TemplateID != item.TemplateID {
		candTpl, ok := config.GetEquipmentTemplate(spec.TemplateID)
		if !ok || candTpl == nil {
			return fmt.Errorf("未找到目标等级装备模板 %d", spec.TemplateID)
		}
		if !isCompatibleEquipVariant(origTpl, candTpl) {
			return errors.New("目标模板与当前装备部位、门派或羽翼类型不匹配")
		}
		targetTpl = candTpl
		templateChanged = true
		item.TemplateID = candTpl.TemplateID
		item.Name = candTpl.Name
		item.RequiredLevel = candTpl.RequiredLevel
		if candTpl.Slot > 0 {
			item.Slot = app.EquipSlot(candTpl.Slot)
		}
		if candTpl.RequiredSect != "" {
			item.RequiredSect = config.ParseSectCode(candTpl.RequiredSect)
		}
		if candTpl.MaxDurability > 0 {
			item.MaxDurability = candTpl.MaxDurability
			item.Durability = candTpl.MaxDurability
		}
	}

	isWing := config.IsWingTemplate(targetTpl)

	if spec.Quality != nil {
		q := *spec.Quality
		if q < config.QualityCommon || q > config.QualityImmortal {
			return fmt.Errorf("装备品质必须在 %d 至 %d（凡品至仙品）之间", config.QualityCommon, config.QualityImmortal)
		}
		item.Quality = q
	} else if item.Quality < config.QualityCommon || item.Quality > config.QualityImmortal {
		item.Quality = config.ParseQualityTier(targetTpl.Quality)
	}

	if spec.WingLayer != nil {
		wl := *spec.WingLayer
		if isWing {
			if wl < config.WingMinLayer || wl > config.WingMaxLayer {
				return fmt.Errorf("羽翼层数必须在 %d 至 %d 之间", config.WingMinLayer, config.WingMaxLayer)
			}
			item.WingLayer = wl
		} else if wl != 0 {
			return errors.New("非羽翼装备不可设置羽翼层数")
		}
	} else if isWing {
		item.WingLayer = config.NormalizeWingLayer(item.WingLayer)
	}

	hasQualRequest := spec.IsIdentified != nil || strings.TrimSpace(spec.QualTier) != "" || spec.QualPercent != nil || len(spec.Qualifications) > 0
	if !targetTpl.CanAppraise() {
		if (spec.IsIdentified != nil && *spec.IsIdentified) || strings.TrimSpace(spec.QualTier) != "" || spec.QualPercent != nil || len(spec.Qualifications) > 0 {
			return errors.New("该装备不支持资质鉴定")
		}
		item.IsIdentified = false
		item.Qualifications = nil
	} else if hasQualRequest {
		if err := applyEquipQualificationSpec(item, targetTpl, spec); err != nil {
			return err
		}
	} else if templateChanged && item.IsIdentified && len(item.Qualifications) > 0 {
		item.Qualifications = targetTpl.AdaptQualifications(item.Quality, item.Qualifications)
	}

	if spec.AppendLevel != nil || spec.AppendStatKey != nil {
		targetLevel := item.AppendLevel
		if spec.AppendLevel != nil {
			targetLevel = *spec.AppendLevel
		}
		if targetLevel < 0 || targetLevel > config.MaxEquipmentAppendLevel {
			return fmt.Errorf("追加等级必须在 0 至 %d 之间", config.MaxEquipmentAppendLevel)
		}
		targetKey := strings.TrimSpace(item.AppendStatKey)
		if spec.AppendStatKey != nil {
			targetKey = strings.TrimSpace(*spec.AppendStatKey)
		}
		if targetLevel == 0 {
			item.AppendLevel = 0
			item.AppendStatKey = ""
		} else {
			if targetKey == "" {
				return errors.New("设置追加等级时必须选择追加属性")
			}
			if !isAllowedAppendStat(targetTpl, item.Quality, targetKey) {
				return fmt.Errorf("当前装备不支持追加属性 %q", targetKey)
			}
			item.AppendLevel = targetLevel
			item.AppendStatKey = targetKey
		}
	} else if item.AppendLevel > 0 {
		if item.AppendLevel > config.MaxEquipmentAppendLevel {
			return fmt.Errorf("当前追加等级超出上限 %d", config.MaxEquipmentAppendLevel)
		}
		if !isAllowedAppendStat(targetTpl, item.Quality, item.AppendStatKey) {
			return fmt.Errorf("切换模板或品质后原有追加属性 %q 不再适用，请同时调整追加属性", item.AppendStatKey)
		}
	}

	if spec.WingFeathers != nil {
		if !isWing {
			return errors.New("非羽翼装备不可设置羽翼羽毛槽位")
		}
		if err := applyWingFeathersSpec(item, *spec.WingFeathers); err != nil {
			return err
		}
	}
	if spec.InlaidGems != nil {
		if isWing {
			return errors.New("羽翼装备仅支持镶嵌成品羽毛，不可镶嵌普通宝石")
		}
		if err := applyEquipGemsSpec(item, *spec.InlaidGems); err != nil {
			return err
		}
	}

	minSockets := maxOccupiedGemSlotCount(item.InlaidGems)
	if spec.SocketCount != nil {
		sc := *spec.SocketCount
		if sc < 0 || sc > config.MaxEquipmentSockets {
			return fmt.Errorf("凹槽开孔数必须在 0 至 %d 之间", config.MaxEquipmentSockets)
		}
		if isWing && sc != config.MaxEquipmentSockets {
			return fmt.Errorf("羽翼固定为 %d 个凹槽，不可更改", config.MaxEquipmentSockets)
		}
		if sc < minSockets {
			return fmt.Errorf("凹槽开孔数不能小于已镶嵌宝石占用槽位数（至少 %d 孔）", minSockets)
		}
		item.SocketCount = sc
	} else if isWing {
		item.SocketCount = config.MaxEquipmentSockets
	} else if spec.InlaidGems != nil && item.SocketCount < minSockets {
		return fmt.Errorf("当前开孔数 (%d) 不足以镶嵌至第 %d 槽位，请同步提高开孔数", item.SocketCount, minSockets)
	}

	if spec.SpecialEffects != nil {
		if err := applyEquipSpecialEffectsSpec(item, targetTpl, *spec.SpecialEffects); err != nil {
			return err
		}
	}

	if spec.BonusPoints != nil {
		if err := applyEquipBonusPointsSpec(item, targetTpl, *spec.BonusPoints); err != nil {
			return err
		}
	} else if templateChanged {
		if err := validateEquipBonusPointsLimits(targetTpl, EquipBonusPointsSpec{
			Strength:  item.BonusPoints.Strength + item.AppraisalBonus.Strength,
			Defense:   item.BonusPoints.Defense + item.AppraisalBonus.Defense,
			Vitality:  item.BonusPoints.Vitality + item.AppraisalBonus.Vitality,
			Intellect: item.BonusPoints.Intellect + item.AppraisalBonus.Intellect,
			Agility:   item.BonusPoints.Agility + item.AppraisalBonus.Agility,
		}); err != nil {
			return fmt.Errorf("切换等级后原有附加五维超出新等级上限: %w", err)
		}
	}

	if spec.Bind != nil {
		item.IsBind = *spec.Bind
	}
	if spec.CreatorName != nil {
		creator := strings.TrimSpace(*spec.CreatorName)
		if utf8.RuneCountInString(creator) > maxEquipCreatorRunes {
			return fmt.Errorf("打造者名称不能超过 %d 个字符", maxEquipCreatorRunes)
		}
		item.CreatorName = creator
	}

	item.EnhanceLevel = 0
	item.SyncMetaFromTemplate()
	item.CalculateScore()
	return nil
}

func applyEquipQualificationSpec(item *app.Item, tpl *config.EquipmentTemplate, spec *EquipCustomSpec) error {
	if spec.IsIdentified != nil && !*spec.IsIdentified {
		item.IsIdentified = false
		item.Qualifications = nil
		return nil
	}

	fallbackTier := ""
	if len(item.Qualifications) > 0 {
		fallbackTier = item.Qualifications[0].TierName
	}
	entries, err := buildValidatedQualifications(
		collectTemplateQualStats(tpl, item.Quality),
		spec.QualTier,
		spec.QualPercent,
		spec.Qualifications,
		fallbackTier,
	)
	if err != nil {
		return err
	}
	item.IsIdentified = true
	item.Qualifications = entries
	return nil
}

func isAllowedAppendStat(tpl *config.EquipmentTemplate, quality int8, statKey string) bool {
	target := strings.TrimSpace(statKey)
	if target == "" {
		return false
	}
	for _, opt := range collectTemplateAppendStats(tpl, quality) {
		if opt.Key == target {
			return true
		}
	}
	return false
}

func applyEquipSpecialEffectsSpec(item *app.Item, tpl *config.EquipmentTemplate, effects []int32) error {
	if len(effects) == 0 {
		item.SpecialEffects = nil
		return nil
	}
	unique := make([]int32, 0, len(effects))
	seen := make(map[int32]struct{}, len(effects))
	for _, id := range effects {
		meta, ok := config.GetEquipSpecialEffectMeta(id)
		if !ok {
			return fmt.Errorf("无效的装备特效编号 %d", id)
		}
		if !config.IsEquipSpecialEffectAllowed(tpl, id) {
			return fmt.Errorf("当前装备不支持特效「%s」", meta.Name)
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
		if len(unique) > config.MaxEquipSpecialEffects {
			return fmt.Errorf("单件装备最多配置 %d 条特效", config.MaxEquipSpecialEffects)
		}
	}
	item.SpecialEffects = config.NormalizeEquipSpecialEffects(unique)
	return nil
}

func validateEquipBonusPointsLimits(tpl *config.EquipmentTemplate, bp EquipBonusPointsSpec) error {
	values := []struct {
		name string
		val  int16
	}{
		{name: "力量", val: bp.Strength},
		{name: "防御", val: bp.Defense},
		{name: "体力", val: bp.Vitality},
		{name: "智力", val: bp.Intellect},
		{name: "敏捷", val: bp.Agility},
	}

	maxLines, singleCap, totalCap := equipBonusCaps(tpl)
	nonZeroLines := 0
	var total int32
	for _, entry := range values {
		if entry.val < 0 {
			return fmt.Errorf("附加属性「%s」不能为负数", entry.name)
		}
		if entry.val == 0 {
			continue
		}
		if singleCap <= 0 || totalCap <= 0 || maxLines <= 0 {
			return errors.New("当前等级装备不支持附加五维属性点")
		}
		nonZeroLines++
		if entry.val > singleCap {
			return fmt.Errorf("附加属性「%s」(%d) 超过上限 %d", entry.name, entry.val, singleCap)
		}
		total += int32(entry.val)
	}
	if nonZeroLines > maxLines {
		return fmt.Errorf("附加五维属性最多允许 %d 条非零词条", maxLines)
	}
	if total > int32(totalCap) {
		return fmt.Errorf("附加五维属性合计 (%d) 超过当前等级上限 %d", total, totalCap)
	}
	return nil
}

func applyEquipBonusPointsSpec(item *app.Item, tpl *config.EquipmentTemplate, bp EquipBonusPointsSpec) error {
	if err := validateEquipBonusPointsLimits(tpl, bp); err != nil {
		return err
	}
	item.BonusPoints = app.StatPoints{
		Strength:  bp.Strength,
		Defense:   bp.Defense,
		Vitality:  bp.Vitality,
		Intellect: bp.Intellect,
		Agility:   bp.Agility,
	}
	item.AppraisalBonus = app.StatPoints{}
	return nil
}
