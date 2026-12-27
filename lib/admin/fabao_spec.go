package admin

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"tw_wind/config"
	"tw_wind/lib/app"
	"tw_wind/lib/fabao"
)

const (
	maxFabaoEffects       = 4
	maxFabaoRandomEffects = 2
	minFabaoEffectBP      = 100
	maxFabaoEffectBP      = 5000
)

// FabaoStatsDTO 汇总法宝的基础属性与追加属性（百分比字段为万分比）
type FabaoStatsDTO struct {
	MaxHP            int32 `json:"max_hp,omitempty"`
	MaxHPPercent     int32 `json:"max_hp_percent,omitempty"`
	PhysPenetrate    int16 `json:"phys_penetrate,omitempty"`
	MagPenetrate     int16 `json:"mag_penetrate,omitempty"`
	DefenseEnhance   int16 `json:"defense_enhance,omitempty"`
	MagDefEnhance    int16 `json:"mag_def_enhance,omitempty"`
	PhysDamageBonus  int16 `json:"phys_damage_bonus,omitempty"`
	MagDamageBonus   int16 `json:"mag_damage_bonus,omitempty"`
	PhysDamageReduce int16 `json:"phys_damage_reduce,omitempty"`
	MagDamageReduce  int16 `json:"mag_damage_reduce,omitempty"`
}

// FabaoTemplateOptionDTO 法宝模板选项
type FabaoTemplateOptionDTO struct {
	TemplateID     int32  `json:"template_id"`
	KindIndex      int8   `json:"kind_index"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	DefaultSkillID int32  `json:"default_skill_id"`
}

// FabaoLevelTierOptionDTO 法宝阶数与推荐等级选项
type FabaoLevelTierOptionDTO struct {
	Tier            int    `json:"tier"`
	TierName        string `json:"tier_name"`
	RequiredLevel   int16  `json:"required_level"`
	BaseMaxHP       int32  `json:"base_max_hp"`
	BaseSecondaryBP int16  `json:"base_secondary_bp"`
}

// FabaoQualityOptionDTO 法宝品质选项
type FabaoQualityOptionDTO struct {
	Quality int8   `json:"quality"`
	Name    string `json:"name"`
}

// FabaoSkillOptionDTO 祭宝特技选项
type FabaoSkillOptionDTO struct {
	SkillID     int32  `json:"skill_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// FabaoEffectKindOptionDTO 祭宝特效词条类型选项
type FabaoEffectKindOptionDTO struct {
	Kind      string `json:"kind"`
	Label     string `json:"label"`
	NeedsSect bool   `json:"needs_sect"`
}

// FabaoRandomEffectKindOptionDTO 随机特效词条类型选项
type FabaoRandomEffectKindOptionDTO struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

// FabaoSectOptionDTO 法宝特效关联门派选项
type FabaoSectOptionDTO struct {
	SectCode int8   `json:"sect_code"`
	Name     string `json:"name"`
}

// FabaoMetaDTO 法宝系统全部元数据与参数上限
type FabaoMetaDTO struct {
	MaxSlots          int                              `json:"max_slots"`
	MinLevel          int16                            `json:"min_level"`
	MaxLevel          int16                            `json:"max_level"`
	MaxAppendLevel    int16                            `json:"max_append_level"`
	MaxSockets        int8                             `json:"max_sockets"`
	MaxEffects        int                              `json:"max_effects"`
	MaxRandomEffects  int                              `json:"max_random_effects"`
	MinEffectBP       int16                            `json:"min_effect_bp"`
	MaxEffectBP       int16                            `json:"max_effect_bp"`
	Templates         []FabaoTemplateOptionDTO         `json:"templates"`
	Tiers             []FabaoLevelTierOptionDTO        `json:"tiers"`
	Qualities         []FabaoQualityOptionDTO          `json:"qualities"`
	Skills            []FabaoSkillOptionDTO            `json:"skills"`
	EffectKinds       []FabaoEffectKindOptionDTO       `json:"effect_kinds"`
	RandomEffectKinds []FabaoRandomEffectKindOptionDTO `json:"random_effect_kinds"`
	Sects             []FabaoSectOptionDTO             `json:"sects"`
}

// FabaoCustomSpec 后台定制或编辑单件法宝的参数结构
type FabaoCustomSpec struct {
	TemplateID    int32                      `json:"template_id,omitempty"`
	Tier          *int                       `json:"tier,omitempty"`
	RequiredLevel *int16                     `json:"required_level,omitempty"`
	Quality       *int8                      `json:"quality,omitempty"`
	AppendLevel   *int16                     `json:"append_level,omitempty"`
	SkillID       *int32                     `json:"skill_id,omitempty"`
	Effects       *[]fabao.EffectEntry       `json:"effects,omitempty"`
	RandomEffects *[]fabao.RandomEffectEntry `json:"random_effects,omitempty"`
	SocketCount   *int8                      `json:"socket_count,omitempty"`
	InlaidGems    *[]EquipGemSlotSpec        `json:"inlaid_gems,omitempty"`
	CreatorName   *string                    `json:"creator_name,omitempty"`
	Bind          *bool                      `json:"bind,omitempty"`
}

var fabaoEffectKindOptions = []FabaoEffectKindOptionDTO{
	{Kind: fabao.EffectKindSectDamageBonus, Label: "对门派伤害提升", NeedsSect: true},
	{Kind: fabao.EffectKindSectDamageReduce, Label: "对门派免伤提升", NeedsSect: true},
	{Kind: fabao.EffectKindPetDamageBonus, Label: "对宠物伤害提升", NeedsSect: false},
	{Kind: fabao.EffectKindPetDamageReduce, Label: "受宠物伤害降低", NeedsSect: false},
}

var fabaoRandomEffectLabels = map[string]string{
	fabao.RandomEffectPhysVsPlayerBonus:  "物理攻击对人物伤害提升",
	fabao.RandomEffectMagVsPlayerBonus:   "法术攻击对人物伤害提升",
	fabao.RandomEffectPhysVsPlayerReduce: "受人物物理伤害降低",
	fabao.RandomEffectMagVsPlayerReduce:  "受人物法术伤害降低",
	fabao.RandomEffectPhysVsFrontBonus:   "物理攻击对前排伤害提升",
	fabao.RandomEffectMagVsFrontBonus:    "法术攻击对前排伤害提升",
	fabao.RandomEffectPhysVsBackBonus:    "物理攻击对后排伤害提升",
	fabao.RandomEffectMagVsBackBonus:     "法术攻击对后排伤害提升",
	fabao.RandomEffectVsFrontReduce:      "受前排伤害降低",
	fabao.RandomEffectVsBackReduce:       "受后排伤害降低",
}

// GetFabaoCatalogMeta 返回法宝模板、阶数、品质、特技、特效与上限元数据
func GetFabaoCatalogMeta() *FabaoMetaDTO {
	tpls := fabao.AllTemplates()
	templates := make([]FabaoTemplateOptionDTO, 0, len(tpls))
	for _, tpl := range tpls {
		if tpl == nil {
			continue
		}
		templates = append(templates, FabaoTemplateOptionDTO{
			TemplateID:     tpl.TemplateID,
			KindIndex:      tpl.KindIndex,
			Name:           tpl.Name,
			Description:    tpl.Description,
			DefaultSkillID: tpl.DefaultSkillID,
		})
	}

	rawTiers := fabao.AllImmortalLevelTable()
	tiers := make([]FabaoLevelTierOptionDTO, 0, len(rawTiers))
	for _, tr := range rawTiers {
		tiers = append(tiers, FabaoLevelTierOptionDTO{
			Tier:            tr.Tier,
			TierName:        tr.TierName,
			RequiredLevel:   tr.RequiredLevel,
			BaseMaxHP:       tr.BaseMaxHP,
			BaseSecondaryBP: tr.BaseSecondaryBP,
		})
	}

	qualities := make([]FabaoQualityOptionDTO, 0, 5)
	for q := config.QualityCommon; q <= config.QualityImmortal; q++ {
		qualities = append(qualities, FabaoQualityOptionDTO{
			Quality: q,
			Name:    config.QualityTierName(q),
		})
	}

	rawSkills := fabao.AllSkillSpecs()
	skills := make([]FabaoSkillOptionDTO, 0, len(rawSkills))
	for _, sk := range rawSkills {
		skills = append(skills, FabaoSkillOptionDTO{
			SkillID:     sk.SkillID,
			Name:        sk.Name,
			Description: sk.Description,
		})
	}

	effectKinds := make([]FabaoEffectKindOptionDTO, len(fabaoEffectKindOptions))
	copy(effectKinds, fabaoEffectKindOptions)

	rawRandomKinds := fabao.AllRandomEffectKinds()
	randomKinds := make([]FabaoRandomEffectKindOptionDTO, 0, len(rawRandomKinds))
	for _, kind := range rawRandomKinds {
		label := fabaoRandomEffectLabels[kind]
		if label == "" {
			label = kind
		}
		randomKinds = append(randomKinds, FabaoRandomEffectKindOptionDTO{
			Kind:  kind,
			Label: label,
		})
	}

	sects := make([]FabaoSectOptionDTO, 0, 8)
	for code := int8(1); code <= 8; code++ {
		sects = append(sects, FabaoSectOptionDTO{
			SectCode: code,
			Name:     config.SectShortName(code),
		})
	}

	return &FabaoMetaDTO{
		MaxSlots:          fabao.EquipSlotCount,
		MinLevel:          fabao.MinLevel,
		MaxLevel:          fabao.MaxLevel,
		MaxAppendLevel:    fabao.MaxAppendLevel,
		MaxSockets:        config.MaxEquipmentSockets,
		MaxEffects:        maxFabaoEffects,
		MaxRandomEffects:  maxFabaoRandomEffects,
		MinEffectBP:       minFabaoEffectBP,
		MaxEffectBP:       maxFabaoEffectBP,
		Templates:         templates,
		Tiers:             tiers,
		Qualities:         qualities,
		Skills:            skills,
		EffectKinds:       effectKinds,
		RandomEffectKinds: randomKinds,
		Sects:             sects,
	}
}

func isValidFabaoEffectKind(kind string) (needsSect bool, ok bool) {
	for _, opt := range fabaoEffectKindOptions {
		if opt.Kind == kind {
			return opt.NeedsSect, true
		}
	}
	return false, false
}

func isValidFabaoRandomEffectKind(kind string) bool {
	_, ok := fabaoRandomEffectLabels[kind]
	return ok
}

func fabaoTierLevel(tier int) (int16, bool) {
	if tier < fabao.MinTier || tier > fabao.MaxTier {
		return 0, false
	}
	for _, tr := range fabao.AllImmortalLevelTable() {
		if tr.Tier == tier {
			return tr.RequiredLevel, true
		}
	}
	return 0, false
}

// ApplyFabaoCustomSpec 校验并将定制参数写入法宝实例，同时重算基础属性与评分
func ApplyFabaoCustomSpec(item *app.Item, spec *FabaoCustomSpec) error {
	if item == nil {
		return errors.New("法宝实例为空")
	}
	if spec == nil {
		return nil
	}

	targetTplID := item.TemplateID
	if spec.TemplateID != 0 {
		targetTplID = spec.TemplateID
	}
	tpl, ok := fabao.GetTemplate(targetTplID)
	if !ok || tpl == nil {
		return fmt.Errorf("未找到支持的法宝模板 %d", targetTplID)
	}

	quality := item.Quality
	if spec.Quality != nil {
		quality = *spec.Quality
	}
	if quality == 0 {
		quality = tpl.Quality
	}
	if quality < config.QualityCommon || quality > config.QualityImmortal {
		return fmt.Errorf("法宝品质必须在 %d 至 %d（普通至仙品）之间", config.QualityCommon, config.QualityImmortal)
	}

	reqLevel := item.RequiredLevel
	if spec.Tier != nil {
		mapped, okTier := fabaoTierLevel(*spec.Tier)
		if !okTier {
			return fmt.Errorf("法宝阶数必须在 %d 至 %d 之间", fabao.MinTier, fabao.MaxTier)
		}
		reqLevel = mapped
	}
	if spec.RequiredLevel != nil {
		reqLevel = *spec.RequiredLevel
	}
	if reqLevel == 0 {
		reqLevel = tpl.RequiredLevel
	}
	if reqLevel < fabao.MinLevel || reqLevel > fabao.MaxLevel {
		return fmt.Errorf("法宝等级必须在 %d 至 %d 之间", fabao.MinLevel, fabao.MaxLevel)
	}

	appendLevel := item.FabaoAppendLevel
	if spec.AppendLevel != nil {
		appendLevel = *spec.AppendLevel
	}
	if appendLevel < 0 || appendLevel > fabao.MaxAppendLevel {
		return fmt.Errorf("法宝追加等级必须在 0 至 %d 之间", fabao.MaxAppendLevel)
	}

	skillID := item.FabaoSkillID
	if spec.SkillID != nil {
		skillID = *spec.SkillID
	}
	if skillID == 0 {
		skillID = tpl.DefaultSkillID
	}
	if _, okSkill := fabao.GetSkillSpec(skillID); !okSkill {
		return fmt.Errorf("不支持的祭宝特技 ID: %d", skillID)
	}

	var explicitEffects []fabao.EffectEntry
	hasExplicitEffects := spec.Effects != nil
	if hasExplicitEffects {
		if len(*spec.Effects) > maxFabaoEffects {
			return fmt.Errorf("法宝祭宝特效最多只能配置 %d 条", maxFabaoEffects)
		}
		explicitEffects = make([]fabao.EffectEntry, 0, len(*spec.Effects))
		for i, eff := range *spec.Effects {
			needsSect, validKind := isValidFabaoEffectKind(strings.TrimSpace(eff.Kind))
			if !validKind {
				return fmt.Errorf("第 %d 条祭宝特效类型无效: %s", i+1, eff.Kind)
			}
			targetSect := eff.TargetSect
			if needsSect {
				if targetSect < 1 || targetSect > 8 {
					return fmt.Errorf("第 %d 条祭宝特效的目标门派必须在 1 至 8 之间", i+1)
				}
			} else {
				targetSect = 0
			}
			if eff.ValueBP < minFabaoEffectBP || eff.ValueBP > maxFabaoEffectBP {
				return fmt.Errorf("第 %d 条祭宝特效数值必须在 %d 至 %d（万分比）之间", i+1, minFabaoEffectBP, maxFabaoEffectBP)
			}
			explicitEffects = append(explicitEffects, fabao.EffectEntry{
				Kind:       strings.TrimSpace(eff.Kind),
				TargetSect: targetSect,
				ValueBP:    eff.ValueBP,
			})
		}
	}

	var explicitRandom []fabao.RandomEffectEntry
	hasExplicitRandom := spec.RandomEffects != nil
	if hasExplicitRandom {
		if len(*spec.RandomEffects) > maxFabaoRandomEffects {
			return fmt.Errorf("法宝随机特效最多只能配置 %d 条", maxFabaoRandomEffects)
		}
		explicitRandom = make([]fabao.RandomEffectEntry, 0, len(*spec.RandomEffects))
		for i, eff := range *spec.RandomEffects {
			kind := strings.TrimSpace(eff.Kind)
			if !isValidFabaoRandomEffectKind(kind) {
				return fmt.Errorf("第 %d 条随机特效类型无效: %s", i+1, eff.Kind)
			}
			if eff.ValueBP < minFabaoEffectBP || eff.ValueBP > maxFabaoEffectBP {
				return fmt.Errorf("第 %d 条随机特效数值必须在 %d 至 %d（万分比）之间", i+1, minFabaoEffectBP, maxFabaoEffectBP)
			}
			explicitRandom = append(explicitRandom, fabao.RandomEffectEntry{
				Kind:    kind,
				ValueBP: eff.ValueBP,
			})
		}
	}

	if spec.CreatorName != nil {
		creator := strings.TrimSpace(*spec.CreatorName)
		if utf8.RuneCountInString(creator) > maxEquipCreatorRunes {
			return fmt.Errorf("打造者名称不能超过 %d 个字符", maxEquipCreatorRunes)
		}
		item.CreatorName = creator
	}
	if spec.Bind != nil {
		item.IsBind = *spec.Bind
	}

	var minSockets int8
	if spec.InlaidGems != nil {
		if err := applyEquipGemsSpec(item, *spec.InlaidGems); err != nil {
			return err
		}
		for _, g := range item.InlaidGems {
			if g.SlotIndex > minSockets {
				minSockets = g.SlotIndex
			}
		}
	} else {
		for _, g := range item.InlaidGems {
			if g.SlotIndex > minSockets {
				minSockets = g.SlotIndex
			}
		}
	}
	if spec.SocketCount != nil {
		sc := *spec.SocketCount
		if sc < 0 || sc > config.MaxEquipmentSockets {
			return fmt.Errorf("凹槽开孔数必须在 0 至 %d 之间", config.MaxEquipmentSockets)
		}
		if sc < minSockets {
			return fmt.Errorf("凹槽开孔数不能小于已镶嵌灵石槽位数（至少 %d 孔）", minSockets)
		}
		item.SocketCount = sc
	} else if spec.InlaidGems != nil && item.SocketCount < minSockets {
		item.SocketCount = minSockets
	}

	item.TemplateID = fabao.ClientProtoID(tpl.KindIndex, quality, tpl.IconFrame)
	item.Name = tpl.Name
	item.Type = app.ItemTypeEquip
	item.Slot = app.EquipSlotTalisman
	item.Quality = quality
	item.RequiredLevel = reqLevel
	item.FabaoAppendLevel = appendLevel
	item.FabaoSkillID = skillID
	item.Count = 1
	item.MaxStack = 1
	if item.MaxDurability <= 0 {
		item.MaxDurability = 200
	}
	if item.Durability <= 0 || item.Durability > item.MaxDurability {
		item.Durability = item.MaxDurability
	}
	if hasExplicitEffects {
		item.FabaoEffects = explicitEffects
	}
	if hasExplicitRandom {
		item.FabaoRandomEffects = explicitRandom
	}

	item.SyncMetaFromTemplate()
	// SyncMetaFromTemplate 会在词条为空时自动回填默认或随机词条，显式传入切片时予以保留
	if hasExplicitEffects {
		item.FabaoEffects = explicitEffects
	}
	if hasExplicitRandom {
		item.FabaoRandomEffects = explicitRandom
	}
	item.CalculateScore()
	return nil
}

func computeFabaoStatsDTO(item *app.Item) *FabaoStatsDTO {
	if item == nil {
		return nil
	}
	tpl, ok := fabao.GetTemplate(item.TemplateID)
	if !ok || tpl == nil {
		return nil
	}
	base := fabao.ComputeBaseStats(tpl, item.RequiredLevel, item.Quality)
	ap := fabao.ComputeAppendStats(tpl, item.FabaoAppendLevel)
	return &FabaoStatsDTO{
		MaxHP:            base.MaxHP,
		MaxHPPercent:     base.MaxHPPercent + ap.MaxHPPercent,
		PhysPenetrate:    base.PhysPenetrate + ap.PhysPenetrate,
		MagPenetrate:     base.MagPenetrate + ap.MagPenetrate,
		DefenseEnhance:   base.DefenseEnhance + ap.DefenseEnhance,
		MagDefEnhance:    base.MagDefEnhance + ap.MagDefEnhance,
		PhysDamageBonus:  ap.PhysDamageBonus,
		MagDamageBonus:   ap.MagDamageBonus,
		PhysDamageReduce: ap.PhysDamageReduce,
		MagDamageReduce:  ap.MagDamageReduce,
	}
}

func populateFabaoItemDTO(item *app.Item, dto *inventoryItemDTO) {
	if item == nil || dto == nil {
		return
	}
	dto.IsFabao = true
	dto.RequiredLevel = item.RequiredLevel
	dto.Quality = item.Quality
	dto.FabaoTier = fabao.TierForLevel(item.RequiredLevel)
	dto.FabaoAppendLevel = item.FabaoAppendLevel
	dto.FabaoSkillID = item.FabaoSkillID
	if sk, ok := fabao.GetSkillSpec(item.FabaoSkillID); ok {
		dto.FabaoSkillName = sk.Name
	}
	if len(item.FabaoEffects) > 0 {
		dto.FabaoEffects = make([]fabao.EffectEntry, len(item.FabaoEffects))
		copy(dto.FabaoEffects, item.FabaoEffects)
		texts := make([]string, 0, len(item.FabaoEffects))
		for _, eff := range item.FabaoEffects {
			if line := fabao.FormatEffectLine(eff); line != "" {
				texts = append(texts, line)
			}
		}
		dto.FabaoEffectTexts = texts
	}
	if len(item.FabaoRandomEffects) > 0 {
		dto.FabaoRandomEffects = make([]fabao.RandomEffectEntry, len(item.FabaoRandomEffects))
		copy(dto.FabaoRandomEffects, item.FabaoRandomEffects)
		texts := make([]string, 0, len(item.FabaoRandomEffects))
		for _, eff := range item.FabaoRandomEffects {
			if line := fabao.FormatRandomEffectLine(eff); line != "" {
				texts = append(texts, line)
			}
		}
		dto.FabaoRandomTexts = texts
	}
	dto.FabaoStats = computeFabaoStatsDTO(item)
	dto.SocketCount = item.SocketCount
	dto.InlaidCount = len(item.InlaidGems)
	dto.InlaidGems = exportEquipInlaidGems(item)
	dto.CreatorName = item.CreatorName
}

func exportFabaoSlotDTOs(fb *app.FabaoSystem) []inventoryItemDTO {
	out := make([]inventoryItemDTO, 0)
	if fb == nil {
		return out
	}
	for i := 0; i < fabao.EquipSlotCount; i++ {
		it := fb.Slots[i]
		if it == nil {
			continue
		}
		dto := inventoryItemDTO{
			Slot:         int16(i + 1),
			InstanceID:   it.InstanceID,
			TemplateID:   it.TemplateID,
			Name:         it.Name,
			Type:         itemTypeLabel(it.Type),
			Count:        1,
			MaxStack:     1,
			EnhanceLevel: it.EnhanceLevel,
			IsBind:       it.IsBind,
		}
		populateFabaoItemDTO(it, &dto)
		out = append(out, dto)
	}
	return out
}
