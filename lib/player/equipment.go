package player

import (
	"encoding/json"
	"fmt"
	"math"

	"tw_wind/config"
	"tw_wind/lib/fabao"
)

type EquipSlot int8

const (
	EquipSlotNone     EquipSlot = 0
	EquipSlotHelmet   EquipSlot = 1  // 头部
	EquipSlotShoulder EquipSlot = 2  // 护肩
	EquipSlotArmor    EquipSlot = 3  // 衣服
	EquipSlotBelt     EquipSlot = 4  // 腰带
	EquipSlotPants    EquipSlot = 5  // 护腿
	EquipSlotNecklace EquipSlot = 6  // 项链
	EquipSlotCloak    EquipSlot = 7  // 披风
	EquipSlotBracer   EquipSlot = 8  // 护腕
	EquipSlotGloves   EquipSlot = 9  // 手套
	EquipSlotShoes    EquipSlot = 10 // 鞋子
	EquipSlotRingLeft EquipSlot = 11 // 戒指
	EquipSlotRingRgt  EquipSlot = 12 // 饰品
	EquipSlotWeapon   EquipSlot = 13 // 武器
	EquipSlotTalisman EquipSlot = 15 // 法宝
	EquipSlotArtifact EquipSlot = 15 // 法宝别名
	EquipSlotCostume  EquipSlot = 15 // 时装（背包 15 号栏位，与独立法宝栏区分）
	EquipSlotWing     EquipSlot = 17 // 翅膀
)

// ItemType 物品类型
type ItemType int8

const (
	ItemTypeGeneral    ItemType = 0 // 杂物材料
	ItemTypeEquip      ItemType = 1 // 武器防具
	ItemTypeConsumable ItemType = 2 // 消耗品
	ItemTypeEssence    ItemType = 3 // 魔精
	ItemTypeSoul       ItemType = 4 // 武魂碎片
)

// InlaidGem 已镶嵌的宝石、魔精或羽毛
type InlaidGem struct {
	InstanceID     int64                       `json:"instance_id,omitempty"`
	SlotIndex      int8                        `json:"slot_index,omitempty"`
	GemID          int32                       `json:"gem_id,omitempty"`
	Name           string                      `json:"name,omitempty"`
	Level          int8                        `json:"level,omitempty"`
	Quality        int8                        `json:"quality,omitempty"`
	FeatherTier    int8                        `json:"feather_tier,omitempty"`
	Qualifications []config.QualificationEntry `json:"qualifications,omitempty"`
	CreatorName    string                      `json:"creator_name,omitempty"`
	Bonus          CombatStats                 `json:"bonus,omitempty"`
}

// UnmarshalJSON 兼容旧版 PascalCase 字段命名
func (g *InlaidGem) UnmarshalJSON(data []byte) error {
	type inlaidGemAlias InlaidGem
	var aux struct {
		inlaidGemAlias
		LegacyInstanceID  int64  `json:"InstanceID"`
		LegacySlotIndex   int8   `json:"SlotIndex"`
		LegacyGemID       int32  `json:"GemID"`
		LegacyFeatherTier int8   `json:"FeatherTier"`
		LegacyCreatorName string `json:"CreatorName"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*g = InlaidGem(aux.inlaidGemAlias)
	if g.InstanceID == 0 && aux.LegacyInstanceID != 0 {
		g.InstanceID = aux.LegacyInstanceID
	}
	if g.SlotIndex == 0 && aux.LegacySlotIndex != 0 {
		g.SlotIndex = aux.LegacySlotIndex
	}
	if g.GemID == 0 && aux.LegacyGemID != 0 {
		g.GemID = aux.LegacyGemID
	}
	if g.FeatherTier == 0 && aux.LegacyFeatherTier != 0 {
		g.FeatherTier = aux.LegacyFeatherTier
	}
	if g.CreatorName == "" && aux.LegacyCreatorName != "" {
		g.CreatorName = aux.LegacyCreatorName
	}
	return nil
}

// Item 物品实例
type Item struct {
	InstanceID         int64
	TemplateID         int32
	Name               string
	Type               ItemType
	Slot               EquipSlot
	RequiredLevel      int16
	RequiredSect       int8 // 0 为通用
	RequiredGender     int8 // 0:通用, 1:男, 2:女
	Quality            int8 // 1:凡品..5:仙品
	FeatherTier        int8 `json:"feather_tier,omitempty"` // 成品羽毛成色 (1..5)
	Score              int32
	Count              int32
	MaxStack           int32
	IsBind             bool
	Durability         int16
	MaxDurability      int16
	EnhanceLevel       int16
	AppendStatKey      string                    `json:"append_stat_key,omitempty"`
	AppendLevel        int8                      `json:"append_level,omitempty"`
	FabaoAppendLevel   int16                     `json:"fabao_append_level,omitempty"`
	FabaoSkillID       int32                     `json:"fabao_skill_id,omitempty"`
	FabaoEffects       []fabao.EffectEntry       `json:"fabao_effects,omitempty"`
	FabaoRandomEffects []fabao.RandomEffectEntry `json:"fabao_random_effects,omitempty"`
	WingLayer          int8                      // 羽翼在当前境界内的层数 (1..5)
	IsIdentified       bool
	GuaranteedQualTier string `json:"guaranteed_qual_tier,omitempty"` // 鉴定时保底产出的资质档位（如六等青铜锻造为“完美”）
	Qualifications     []config.QualificationEntry
	BonusPoints        StatPoints
	Stats              CombatStats
	SocketCount        int8 // 已开凹槽数 (0..6)
	InlaidGems         []InlaidGem
	AppraisalStats     CombatStats
	AppraisalBonus     StatPoints
	SpecialSkills      []int32
	SpecialEffects     []int32
	CreatorName        string
	Ext                map[string]any
}

func normalizeLegacyWingTemplateID(templateID int32) (int32, int8, bool) {
	if templateID < 1900000000 || templateID > 1999999999 {
		return templateID, 0, false
	}
	prefix := templateID / 100000
	qDigit := (templateID / 10000) % 10
	tail := templateID % 10000
	if qDigit < 5 || qDigit > 9 || (tail != 3300 && tail != 3301 && tail != 3302) {
		return templateID, 0, false
	}
	inferredQuality := int8(qDigit - 4)
	switch prefix {
	case 19000:
		return 1903950000 + tail, inferredQuality, true
	case 19080:
		return 1907950000 + tail, inferredQuality, true
	default:
		return templateID, 0, false
	}
}

func applyComputedWingToCombatStats(dst *CombatStats, ws config.WingComputedStats) {
	if dst == nil || ws.WingType == config.WingTypeNone {
		return
	}
	dst.PhysAtk = ws.PhysAtk
	dst.MagAtk = ws.MagAtk
	dst.PhysDef = 0
	dst.MagDef = 0
	dst.MaxHP = ws.MaxHP
	dst.MaxMP = 0
	dst.Speed = 0
	dst.Hit = 0
	dst.Dodge = 0
	dst.PhysDamageBonus = int16(ws.PhysEnhanceTenths * 10)
	dst.MagDamageBonus = int16(ws.MagEnhanceTenths * 10)
	dst.PhysDamageReduce = int16(ws.PhysDefEnhanceTenths * 10)
	dst.MagDamageReduce = int16(ws.MagDefEnhanceTenths * 10)
	dst.PhysCrit = int16(ws.PhysCritPermille * 10)
	dst.MagCrit = int16(ws.MagCritPermille * 10)
	critResPermille := ws.PhysCritResistPermille + ws.AllCritResistPermille
	magCritResPermille := ws.MagCritResistPermille + ws.AllCritResistPermille
	dst.PhysCritResist = int16(critResPermille * 10)
	dst.MagCritResist = int16(magCritResPermille * 10)
}

func (item *Item) applyComputedBaseStats(tpl *config.EquipmentTemplate, quality int8) {
	if item == nil || tpl == nil {
		return
	}
	if config.IsWingTemplate(tpl) {
		item.WingLayer = config.NormalizeWingLayer(item.WingLayer)
		applyComputedWingToCombatStats(&item.Stats, tpl.ComputeWingStats(quality, item.WingLayer))
		return
	}
	computed := tpl.ComputeStats(quality, 0)
	item.Stats.PhysAtk = computed.PhysAtk
	item.Stats.MagAtk = computed.MagAtk
	item.Stats.PhysDef = computed.PhysDef
	item.Stats.MagDef = computed.MagDef
	item.Stats.MaxHP = computed.MaxHP
	item.Stats.MaxMP = computed.MaxMP
	item.Stats.Speed = int16(computed.Speed)
	item.Stats.Hit = int16(computed.Hit)
	item.Stats.Dodge = int16(computed.Dodge)
	item.Stats.PhysCrit = int16(computed.Crit) * 100
}

// IsCostume 判断物品是否为套装时装
func (item *Item) IsCostume() bool {
	return item != nil && config.IsCostumeTemplateID(item.TemplateID)
}

// SyncCostumeFromTemplate 从套装时装模板对齐基础元数据
func (item *Item) SyncCostumeFromTemplate() bool {
	if item == nil || !config.IsCostumeTemplateID(item.TemplateID) {
		return false
	}
	tpl, ok := config.GetCostumeTemplate(item.TemplateID)
	if !ok || tpl == nil {
		return false
	}
	item.Type = ItemTypeEquip
	item.Slot = EquipSlotCostume
	item.Name = tpl.Name
	item.Quality = config.QualityImmortal
	item.RequiredLevel = 1
	item.RequiredSect = 0
	item.RequiredGender = tpl.RequiredGender
	item.MaxStack = 1
	item.MaxDurability = 200
	if item.Durability <= 0 || item.Durability > 200 {
		item.Durability = 200
	}
	item.IsIdentified = true
	item.Stats = CombatStats{}
	return true
}

// SyncMetaFromTemplate 从模板同步静态属性并迁移旧版羽翼模板 ID
func (item *Item) SyncMetaFromTemplate() {
	if item == nil || item.TemplateID == 0 {
		return
	}
	if item.SyncCostumeFromTemplate() {
		return
	}
	if item.SyncFabaoFromTemplate() {
		return
	}
	migrated := false
	if nextID, inferredQ, ok := normalizeLegacyWingTemplateID(item.TemplateID); ok {
		item.TemplateID = nextID
		if item.Quality <= 0 && inferredQ > 0 {
			item.Quality = inferredQ
		}
		migrated = true
	}
	tpl, ok := config.GetEquipmentTemplate(item.TemplateID)
	if (!ok || tpl == nil) && item.Name != "" && item.Slot != EquipSlotNone {
		if matched, found := config.FindEquipmentTemplateByMeta(item.Name, int8(item.Slot), item.RequiredLevel); found && matched != nil {
			item.TemplateID = matched.TemplateID
			tpl = matched
			ok = true
			migrated = true
		}
	}
	if !ok || tpl == nil {
		return
	}
	if item.Quality <= 0 {
		item.Quality = config.ParseQualityTier(tpl.Quality)
	}
	if config.IsWingTemplate(tpl) {
		isLegacyWingName := item.Name == "曜崩之羽" || item.Name == "罗象之羽" || item.Name == "影彩之羽"
		stripped := config.StripWingQualityPrefix(item.Name)
		if tpl.Name != "" && (item.Name == "" || migrated || isLegacyWingName || stripped == tpl.Name) {
			item.Name = config.FormatWingDisplayName(tpl.Name, item.Quality)
		}
	} else {
		if tpl.Name != "" && (item.Name == "" || migrated) {
			item.Name = tpl.Name
		}
	}
	if tpl.Slot > 0 {
		item.Slot = EquipSlot(tpl.Slot)
	}
	if tpl.RequiredLevel > 0 {
		item.RequiredLevel = tpl.RequiredLevel
	}
	if tpl.RequiredSect != "" {
		item.RequiredSect = config.ParseSectCode(tpl.RequiredSect)
	}
	if tpl.MaxDurability > 0 && (item.MaxDurability <= 0 || migrated) {
		item.MaxDurability = tpl.MaxDurability
		if item.Durability <= 0 || item.Durability > tpl.MaxDurability {
			item.Durability = tpl.MaxDurability
		}
	}
	if item.Slot == EquipSlotWing || config.IsWingTemplate(tpl) {
		item.WingLayer = config.NormalizeWingLayer(item.WingLayer)
		if item.SocketCount < config.MaxEquipmentSockets {
			item.SocketCount = config.MaxEquipmentSockets
		}
	}
	item.applyComputedBaseStats(tpl, item.Quality)
}

// IsWing 判断物品是否为羽翼
func (item *Item) IsWing() bool {
	if item == nil {
		return false
	}
	if item.Slot == EquipSlotWing {
		return true
	}
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		return config.IsWingTemplate(tpl)
	}
	return false
}

// CanAppraise 判断物品是否可鉴定资质（羽翼与非装备不可鉴定）
func (item *Item) CanAppraise() bool {
	if item == nil {
		return false
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return false
	}
	if item.Slot == EquipSlotWing || item.IsFabao() {
		return false
	}
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		return tpl.CanAppraise()
	}
	return true
}

// HasSpecialEffect 判断装备实例是否拥有指定编号的装备特效
func (item *Item) HasSpecialEffect(effectID int32) bool {
	if item == nil || effectID <= 0 {
		return false
	}
	return config.HasEquipSpecialEffect(item.SpecialEffects, effectID)
}

// SpecialEffectNames 返回装备实例全部合法特效的中文展示名称列表
func (item *Item) SpecialEffectNames() []string {
	if item == nil {
		return nil
	}
	return config.FormatEquipSpecialEffectNames(item.SpecialEffects)
}

// EffectiveRequiredLevel 计算考虑无级别与简易特效后的实际穿戴需求等级
func (item *Item) EffectiveRequiredLevel() int16 {
	if item == nil {
		return 0
	}
	if item.HasSpecialEffect(config.EquipEffectWuJiBie) {
		return 0
	}
	req := item.RequiredLevel
	if req <= 0 {
		return 0
	}
	if item.HasSpecialEffect(config.EquipEffectJianYi) {
		if req <= 5 {
			return 1
		}
		return req - 5
	}
	return req
}

// GetTotalStats 计算装备总属性（基础、品质、强化、宝石、追加、鉴定词条与资质/珍宝百分比）
func (item *Item) GetTotalStats() CombatStats {
	if item == nil {
		return CombatStats{}
	}

	var total CombatStats
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		if config.IsWingTemplate(tpl) {
			ws := tpl.ComputeWingStats(item.Quality, config.NormalizeWingLayer(item.WingLayer))
			applyComputedWingToCombatStats(&total, ws)
		} else {
			computed := tpl.ComputeStats(item.Quality, item.EnhanceLevel)
			total = CombatStats{
				PhysAtk:  computed.PhysAtk,
				MagAtk:   computed.MagAtk,
				PhysDef:  computed.PhysDef,
				MagDef:   computed.MagDef,
				MaxHP:    computed.MaxHP,
				MaxMP:    computed.MaxMP,
				Speed:    int16(computed.Speed),
				Hit:      int16(computed.Hit),
				Dodge:    int16(computed.Dodge),
				PhysCrit: int16(computed.Crit) * 100,
			}
		}
	} else {
		total = item.Stats
		if item.EnhanceLevel > 0 {
			rate := float64(item.EnhanceLevel) * (config.DefaultUpgradePctPerLevel / 100.0)
			total.PhysAtk += int32(math.Round(float64(item.Stats.PhysAtk) * rate))
			total.MagAtk += int32(math.Round(float64(item.Stats.MagAtk) * rate))
			total.PhysDef += int32(math.Round(float64(item.Stats.PhysDef) * rate))
			total.MagDef += int32(math.Round(float64(item.Stats.MagDef) * rate))
			total.MaxHP += int32(math.Round(float64(item.Stats.MaxHP) * rate))
			total.MaxMP += int32(math.Round(float64(item.Stats.MaxMP) * rate))
			total.Hit += int16(math.Round(float64(item.Stats.Hit) * rate))
		}
	}

	for _, gem := range item.InlaidGems {
		total.Add(gem.Bonus)
	}

	total.Add(item.AppendBonusStats())
	total.Add(item.AppraisalStats)

	hasZhenBao := item.HasSpecialEffect(config.EquipEffectZhenBao)
	hasQuals := item.CanAppraise() && item.IsIdentified && len(item.Qualifications) > 0
	if hasQuals || hasZhenBao {
		qualPct := make(map[string]int16, len(item.Qualifications))
		if hasQuals {
			for _, q := range item.Qualifications {
				if q.StatKey != "" && q.Percent > 0 {
					if _, exists := qualPct[q.StatKey]; !exists {
						qualPct[q.StatKey] = q.Percent
					}
				}
			}
		}
		extraPct := int16(0)
		if hasZhenBao {
			extraPct = 5
		}
		applyPctBonus := func(base int32, key string) int32 {
			pct := qualPct[key] + extraPct
			if base <= 0 || pct <= 0 {
				return base
			}
			bonus := int32(math.Round(float64(base) * float64(pct) / 100.0))
			if bonus < 1 {
				bonus = 1
			}
			return base + bonus
		}
		total.PhysAtk = applyPctBonus(total.PhysAtk, "phys_atk")
		total.MagAtk = applyPctBonus(total.MagAtk, "mag_atk")
		total.PhysDef = applyPctBonus(total.PhysDef, "phys_def")
		total.MagDef = applyPctBonus(total.MagDef, "mag_def")
		total.MaxHP = applyPctBonus(total.MaxHP, "max_hp")
		total.MaxMP = applyPctBonus(total.MaxMP, "max_mp")
		total.Speed = int16(applyPctBonus(int32(total.Speed), "speed"))
		total.Hit = int16(applyPctBonus(int32(total.Hit), "hit"))
		total.Dodge = int16(applyPctBonus(int32(total.Dodge), "dodge"))
		total.PhysCrit = int16(applyPctBonus(int32(total.PhysCrit), "crit"))
	}

	return total
}

// CalculateScore 计算装备评分
func (item *Item) CalculateScore() int32 {
	if item == nil {
		return 0
	}
	stats := item.GetTotalStats()
	score := stats.PhysAtk*2 + stats.MagAtk*2 + stats.PhysDef*2 + stats.MagDef*2 + stats.MaxHP/5 + int32(stats.Speed)*3
	if item.Quality > 0 {
		score = int32(float64(score) * (1.0 + float64(item.Quality)*0.1))
	}
	if item.EnhanceLevel > 0 {
		score += int32(item.EnhanceLevel) * 50
	}
	item.Score = score
	return score
}

// GetTotalBonusPoints 返回装备基础与鉴定附加五维点数
func (item *Item) GetTotalBonusPoints() StatPoints {
	if item == nil {
		return StatPoints{}
	}
	return StatPoints{
		Strength:  item.BonusPoints.Strength + item.AppraisalBonus.Strength,
		Defense:   item.BonusPoints.Defense + item.AppraisalBonus.Defense,
		Vitality:  item.BonusPoints.Vitality + item.AppraisalBonus.Vitality,
		Intellect: item.BonusPoints.Intellect + item.AppraisalBonus.Intellect,
		Agility:   item.BonusPoints.Agility + item.AppraisalBonus.Agility,
	}
}

// EquipItem 将装备穿戴至对应槽位并重算属性
func (p *Player) EquipItem(item *Item) *Item {
	if item == nil || p.Equipment == nil {
		return nil
	}
	item.CalculateScore()

	p.Equipment.mu.Lock()
	oldItem := p.Equipment.Slots[int16(item.Slot)]
	p.Equipment.Slots[int16(item.Slot)] = item
	p.Equipment.mu.Unlock()

	p.RecalculateStats()
	return oldItem
}

// GetFirstEquippedItem 返回已穿戴的首件装备（优先武器）
func (p *Player) GetFirstEquippedItem() (*Item, bool) {
	if p.Equipment == nil {
		return nil, false
	}
	p.Equipment.mu.RLock()
	defer p.Equipment.mu.RUnlock()

	if weapon, ok := p.Equipment.Slots[int16(EquipSlotWeapon)]; ok && weapon != nil {
		return weapon, true
	}

	for _, it := range p.Equipment.Slots {
		if it != nil {
			return it, true
		}
	}
	return nil, false
}

// NewCostumeItemFromTemplate 按套装时装模板编号创建时装物品
func NewCostumeItemFromTemplate(templateID int32) (*Item, error) {
	tpl, ok := config.GetCostumeTemplate(templateID)
	if !ok || tpl == nil {
		return nil, fmt.Errorf("未找到套装模板 %d", templateID)
	}
	item := &Item{
		InstanceID:    NextItemInstanceID(),
		TemplateID:    tpl.TemplateID,
		Name:          tpl.Name,
		Type:          ItemTypeEquip,
		Slot:          EquipSlotCostume,
		RequiredLevel: 1,
		Quality:       config.QualityImmortal,
		Count:         1,
		MaxStack:      1,
		IsIdentified:  true,
		Durability:    200,
		MaxDurability: 200,
	}
	item.SyncCostumeFromTemplate()
	return item, nil
}

// NewEquipmentItemFromTemplate 按模板与品质创建新装备
func NewEquipmentItemFromTemplate(templateID int32, qualityTier int8) (*Item, error) {
	if config.IsCostumeTemplateID(templateID) {
		return NewCostumeItemFromTemplate(templateID)
	}
	tpl, ok := config.GetEquipmentTemplate(templateID)
	if !ok || tpl == nil {
		return nil, fmt.Errorf("未找到装备模板 %d", templateID)
	}
	if qualityTier <= 0 {
		qualityTier = config.ParseQualityTier(tpl.Quality)
	}
	if qualityTier > config.QualityImmortal {
		qualityTier = config.QualityImmortal
	}

	dur := tpl.MaxDurability
	if dur <= 0 {
		dur = 120
	}
	item := &Item{
		InstanceID:    NextItemInstanceID(),
		TemplateID:    tpl.TemplateID,
		Name:          tpl.Name,
		Type:          ItemTypeEquip,
		Slot:          EquipSlot(tpl.Slot),
		RequiredLevel: tpl.RequiredLevel,
		RequiredSect:  config.ParseSectCode(tpl.RequiredSect),
		Quality:       qualityTier,
		IsIdentified:  false,
		Durability:    dur,
		MaxDurability: dur,
	}
	if tpl.SpecialEffects != "" {
		item.SpecialEffects = config.ParseEquipSpecialEffectsCSV(tpl.SpecialEffects)
	}
	if config.IsWingTemplate(tpl) {
		item.Name = config.FormatWingDisplayName(tpl.Name, qualityTier)
		item.WingLayer = config.WingMinLayer
		item.SocketCount = config.MaxEquipmentSockets
	}
	item.applyComputedBaseStats(tpl, qualityTier)
	item.CalculateScore()
	return item, nil
}

// ValidateEquipRequirements 校验等级与门派穿戴条件
func (p *Player) ValidateEquipRequirements(item *Item) error {
	if p == nil || item == nil {
		return fmt.Errorf("装备或角色状态异常")
	}
	item.SyncMetaFromTemplate()

	if effReqLevel := item.EffectiveRequiredLevel(); effReqLevel > 0 && int16(p.Level) < effReqLevel {
		return fmt.Errorf("等级不足！穿戴【%s】需要 %d 级（当前 %d 级）", item.Name, effReqLevel, p.Level)
	}
	if item.RequiredSect > 0 && p.SectCode > 0 && !config.CanSectEquip(item.RequiredSect, p.SectCode) {
		return fmt.Errorf("门派不符！穿戴【%s】限%s使用", item.Name, config.SectDisplayName(item.RequiredSect))
	}
	if item.RequiredGender == 1 && isFemaleAppearance(p.SpriteID, p.Gender) {
		return fmt.Errorf("性别不符！穿戴【%s】限男性角色使用", item.Name)
	}
	if item.RequiredGender == 2 && !isFemaleAppearance(p.SpriteID, p.Gender) {
		return fmt.Errorf("性别不符！穿戴【%s】限女性角色使用", item.Name)
	}
	return nil
}

// EnhanceFirstEquippedItem 强化功能已关闭
func (p *Player) EnhanceFirstEquippedItem() (*Item, error) {
	return nil, fmt.Errorf("装备追加与强化功能已关闭")
}

// ClearAllEquipmentEnhancements 清除所有容器内装备的历史强化等级并重算属性
func (p *Player) ClearAllEquipmentEnhancements() bool {
	if p == nil {
		return false
	}
	changed := false
	for _, inv := range []*Inventory{p.Equipment, p.Bag, p.Storage, p.EssenceSlot} {
		if inv == nil {
			continue
		}
		inv.mu.Lock()
		for _, it := range inv.Slots {
			if it == nil || it.EnhanceLevel == 0 {
				continue
			}
			it.EnhanceLevel = 0
			it.SyncMetaFromTemplate()
			if tpl, hasTpl := config.GetEquipmentTemplate(it.TemplateID); hasTpl && tpl != nil {
				it.applyComputedBaseStats(tpl, it.Quality)
			}
			it.CalculateScore()
			changed = true
		}
		inv.mu.Unlock()
	}
	return changed
}

// cloneItemForPreview 浅拷贝装备实例并独立其切片字段，置空 InstanceID 避免详情查询回源背包旧数据
func cloneItemForPreview(item *Item) Item {
	preview := *item
	preview.InstanceID = 0
	if len(item.Qualifications) > 0 {
		preview.Qualifications = append([]config.QualificationEntry(nil), item.Qualifications...)
	}
	if len(item.InlaidGems) > 0 {
		preview.InlaidGems = append([]InlaidGem(nil), item.InlaidGems...)
	}
	if len(item.SpecialSkills) > 0 {
		preview.SpecialSkills = append([]int32(nil), item.SpecialSkills...)
	}
	if len(item.SpecialEffects) > 0 {
		preview.SpecialEffects = append([]int32(nil), item.SpecialEffects...)
	}
	return preview
}

// BuildLevelUpgradePreviewSnapshot 构造装备升至下一等级段或羽翼升层后的只读预览快照
func BuildLevelUpgradePreviewSnapshot(item *Item, sectCode int8) (*Item, bool) {
	if item == nil {
		return nil, false
	}
	preview := cloneItemForPreview(item)
	preview.SyncMetaFromTemplate()
	if preview.IsCostume() || preview.IsFabao() || preview.HasSpecialEffect(config.EquipEffectWuJiBie) {
		return nil, false
	}
	tpl, hasTpl := config.GetEquipmentTemplate(preview.TemplateID)
	if !hasTpl || tpl == nil {
		return nil, false
	}

	if preview.Slot == EquipSlotWing || config.IsWingTemplate(tpl) {
		curLayer := config.NormalizeWingLayer(preview.WingLayer)
		if curLayer < config.WingMaxLayer {
			preview.WingLayer = curLayer + 1
			preview.SyncMetaFromTemplate()
			preview.CalculateScore()
			return &preview, true
		}
		nextTpl, hasNext := config.FindNextLevelTemplate(tpl, sectCode)
		if !hasNext || nextTpl == nil {
			return nil, false
		}
		preview.TemplateID = nextTpl.TemplateID
		preview.Name = nextTpl.Name
		preview.Slot = EquipSlot(nextTpl.Slot)
		preview.RequiredLevel = nextTpl.RequiredLevel
		preview.RequiredSect = config.ParseSectCode(nextTpl.RequiredSect)
		preview.EnhanceLevel = 0
		preview.WingLayer = config.WingMinLayer
		if nextTpl.MaxDurability > 0 {
			preview.MaxDurability = nextTpl.MaxDurability
			preview.Durability = nextTpl.MaxDurability
		}
		preview.SyncMetaFromTemplate()
		preview.CalculateScore()
		return &preview, true
	}

	nextTpl, hasNext := config.FindNextLevelTemplate(tpl, sectCode)
	if !hasNext || nextTpl == nil {
		return nil, false
	}
	preview.TemplateID = nextTpl.TemplateID
	preview.Name = nextTpl.Name
	preview.Slot = EquipSlot(nextTpl.Slot)
	preview.RequiredLevel = nextTpl.RequiredLevel
	preview.RequiredSect = config.ParseSectCode(nextTpl.RequiredSect)
	preview.EnhanceLevel = 0
	if nextTpl.MaxDurability > 0 {
		preview.MaxDurability = nextTpl.MaxDurability
		preview.Durability = nextTpl.MaxDurability
	}
	preview.SyncMetaFromTemplate()
	preview.applyComputedBaseStats(nextTpl, preview.Quality)
	if preview.IsIdentified {
		preview.Qualifications = nextTpl.AdaptQualifications(preview.Quality, preview.Qualifications)
	}
	preview.CalculateScore()
	return &preview, true
}

// BuildLevelDowngradePreviewSnapshot 构造装备降至上一等级段或羽翼降层后的只读预览快照
func BuildLevelDowngradePreviewSnapshot(item *Item, sectCode int8) (*Item, bool) {
	if item == nil {
		return nil, false
	}
	preview := cloneItemForPreview(item)
	preview.SyncMetaFromTemplate()
	if preview.IsCostume() || preview.IsFabao() || preview.HasSpecialEffect(config.EquipEffectWuJiBie) {
		return nil, false
	}
	tpl, hasTpl := config.GetEquipmentTemplate(preview.TemplateID)
	if !hasTpl || tpl == nil {
		return nil, false
	}

	if preview.Slot == EquipSlotWing || config.IsWingTemplate(tpl) {
		curLayer := config.NormalizeWingLayer(preview.WingLayer)
		if curLayer > config.WingMinLayer {
			preview.WingLayer = curLayer - 1
			preview.SyncMetaFromTemplate()
			preview.CalculateScore()
			return &preview, true
		}
		prevTpl, hasPrev := config.FindPrevLevelTemplate(tpl, sectCode)
		if !hasPrev || prevTpl == nil {
			return nil, false
		}
		preview.TemplateID = prevTpl.TemplateID
		preview.Name = prevTpl.Name
		preview.Slot = EquipSlot(prevTpl.Slot)
		preview.RequiredLevel = prevTpl.RequiredLevel
		preview.RequiredSect = config.ParseSectCode(prevTpl.RequiredSect)
		preview.EnhanceLevel = 0
		preview.WingLayer = config.WingMaxLayer
		if prevTpl.MaxDurability > 0 {
			preview.MaxDurability = prevTpl.MaxDurability
			preview.Durability = prevTpl.MaxDurability
		}
		preview.SyncMetaFromTemplate()
		preview.CalculateScore()
		return &preview, true
	}

	prevTpl, hasPrev := config.FindPrevLevelTemplate(tpl, sectCode)
	if !hasPrev || prevTpl == nil {
		return nil, false
	}
	preview.TemplateID = prevTpl.TemplateID
	preview.Name = prevTpl.Name
	preview.Slot = EquipSlot(prevTpl.Slot)
	preview.RequiredLevel = prevTpl.RequiredLevel
	preview.RequiredSect = config.ParseSectCode(prevTpl.RequiredSect)
	preview.EnhanceLevel = 0
	if prevTpl.MaxDurability > 0 {
		preview.MaxDurability = prevTpl.MaxDurability
		preview.Durability = prevTpl.MaxDurability
	}
	preview.SyncMetaFromTemplate()
	preview.applyComputedBaseStats(prevTpl, preview.Quality)
	if preview.IsIdentified {
		preview.Qualifications = prevTpl.AdaptQualifications(preview.Quality, preview.Qualifications)
	}
	preview.CalculateScore()
	return &preview, true
}

// BuildQualityUpgradePreviewSnapshot 构造装备提升一档品质后的只读预览快照
func BuildQualityUpgradePreviewSnapshot(item *Item) (*Item, bool) {
	if item == nil {
		return nil, false
	}
	preview := cloneItemForPreview(item)
	preview.SyncMetaFromTemplate()
	if preview.IsCostume() || preview.IsFabao() || preview.HasSpecialEffect(config.EquipEffectWuJiBie) {
		return nil, false
	}
	if preview.Quality >= config.QualityImmortal {
		return nil, false
	}
	oldQuality := preview.Quality
	if oldQuality < config.QualityCommon {
		oldQuality = config.QualityCommon
	}
	newQuality := oldQuality + 1
	preview.Quality = newQuality
	if tpl, hasTpl := config.GetEquipmentTemplate(preview.TemplateID); hasTpl && tpl != nil {
		if config.IsWingTemplate(tpl) {
			preview.Name = config.FormatWingDisplayName(tpl.Name, newQuality)
		}
		preview.applyComputedBaseStats(tpl, newQuality)
	}
	preview.CalculateScore()
	return &preview, true
}

// UpgradeItemQuality 提升背包装备品质（凡品到仙品）
func (p *Player) UpgradeItemQuality(instanceID int64) (*Item, int8, int8, error) {
	if p == nil {
		return nil, 0, 0, fmt.Errorf("角色未就绪")
	}
	if _, _, inEquip := p.FindEquippedItem(instanceID); inEquip {
		return nil, 0, 0, fmt.Errorf("仅限随身背包中的装备可进行提品或升级，请先卸下至背包")
	}
	item, _, ok := p.FindBagItem(instanceID)
	if !ok || item == nil {
		return nil, 0, 0, fmt.Errorf("仅限随身背包中的装备可提升品质，未在背包中找到该装备")
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return nil, 0, 0, fmt.Errorf("该物品不是可锻造的装备")
	}

	item.SyncMetaFromTemplate()
	if item.IsCostume() {
		return nil, item.Quality, item.Quality, fmt.Errorf("套装时装无需进行该操作")
	}
	if item.IsFabao() {
		return nil, item.Quality, item.Quality, fmt.Errorf("法宝无法在此提品，请前往法宝大师处进行法宝升品")
	}
	if item.HasSpecialEffect(config.EquipEffectWuJiBie) {
		return nil, item.Quality, item.Quality, fmt.Errorf("无级别装备不可提升品质")
	}
	oldQuality := item.Quality
	if oldQuality < config.QualityCommon {
		oldQuality = config.QualityCommon
	}
	if oldQuality >= config.QualityImmortal {
		maxName := config.QualityTierName(config.QualityImmortal)
		if item.IsWing() {
			maxName = config.WingQualityTierName(config.QualityImmortal)
		}
		return nil, oldQuality, oldQuality, fmt.Errorf("【%s】已达到最高品质（%s），无法继续提升品质", item.Name, maxName)
	}

	newQuality := oldQuality + 1
	item.Quality = newQuality
	if tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID); hasTpl {
		if config.IsWingTemplate(tpl) {
			item.Name = config.FormatWingDisplayName(tpl.Name, newQuality)
		}
		item.applyComputedBaseStats(tpl, newQuality)
	}
	item.CalculateScore()
	p.RecalculateStats()
	return item, oldQuality, newQuality, nil
}

// UpgradeItemEnhance 强化功能已关闭
func (p *Player) UpgradeItemEnhance(instanceID int64) (*Item, int16, error) {
	return nil, 0, fmt.Errorf("装备追加与强化功能已关闭")
}

// UpgradeItemLevelTier 升级背包装备至下一穿戴等级段
func (p *Player) UpgradeItemLevelTier(instanceID int64) (*Item, string, int16, error) {
	if p == nil {
		return nil, "", 0, fmt.Errorf("角色未就绪")
	}
	if _, _, inEquip := p.FindEquippedItem(instanceID); inEquip {
		return nil, "", 0, fmt.Errorf("仅限随身背包中的装备可升级，请先卸下至背包")
	}
	item, _, ok := p.FindBagItem(instanceID)
	if !ok || item == nil {
		return nil, "", 0, fmt.Errorf("仅限随身背包中的装备可升级，未在背包中找到该装备")
	}

	item.SyncMetaFromTemplate()
	if item.IsCostume() {
		return nil, item.Name, item.RequiredLevel, fmt.Errorf("套装时装无需进行该操作")
	}
	if item.IsFabao() {
		return nil, item.Name, item.RequiredLevel, fmt.Errorf("法宝无法在此升级，请前往法宝大师处进行法宝升级")
	}
	if item.HasSpecialEffect(config.EquipEffectWuJiBie) {
		return nil, item.Name, item.RequiredLevel, fmt.Errorf("无级别装备不可升级")
	}
	tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID)
	if !hasTpl || tpl == nil {
		return nil, item.Name, item.RequiredLevel, fmt.Errorf("%s 暂不支持继续升级", item.Name)
	}

	if item.Slot == EquipSlotWing || config.IsWingTemplate(tpl) {
		curLayer := config.NormalizeWingLayer(item.WingLayer)
		oldName := item.Name
		if curLayer < config.WingMaxLayer {
			item.WingLayer = curLayer + 1
			item.SyncMetaFromTemplate()
			item.CalculateScore()
			p.RecalculateStats()
			return item, oldName, item.RequiredLevel, nil
		}
		nextTpl, hasNext := config.FindNextLevelTemplate(tpl, p.SectCode)
		if !hasNext || nextTpl == nil {
			return nil, item.Name, item.RequiredLevel, fmt.Errorf("%s 已达到最高境界（%s），无需继续升级", item.Name, config.WingRealmLayerText(item.RequiredLevel, curLayer))
		}
		item.TemplateID = nextTpl.TemplateID
		item.Name = nextTpl.Name
		item.Slot = EquipSlot(nextTpl.Slot)
		item.RequiredLevel = nextTpl.RequiredLevel
		item.RequiredSect = config.ParseSectCode(nextTpl.RequiredSect)
		item.EnhanceLevel = 0
		item.WingLayer = config.WingMinLayer
		if nextTpl.MaxDurability > 0 {
			item.MaxDurability = nextTpl.MaxDurability
			item.Durability = nextTpl.MaxDurability
		}
		item.SyncMetaFromTemplate()
		item.CalculateScore()
		p.RecalculateStats()
		return item, oldName, item.RequiredLevel, nil
	}

	nextTpl, hasNext := config.FindNextLevelTemplate(tpl, p.SectCode)
	if !hasNext || nextTpl == nil {
		return nil, item.Name, item.RequiredLevel, fmt.Errorf("%s 已是最高等级装备，无需继续升级", item.Name)
	}

	oldName := item.Name
	item.TemplateID = nextTpl.TemplateID
	item.Name = nextTpl.Name
	item.Slot = EquipSlot(nextTpl.Slot)
	item.RequiredLevel = nextTpl.RequiredLevel
	item.RequiredSect = config.ParseSectCode(nextTpl.RequiredSect)
	item.EnhanceLevel = 0
	if nextTpl.MaxDurability > 0 {
		item.MaxDurability = nextTpl.MaxDurability
		item.Durability = nextTpl.MaxDurability
	}
	item.SyncMetaFromTemplate()
	if item.IsIdentified {
		item.Qualifications = nextTpl.AdaptQualifications(item.Quality, item.Qualifications)
	}
	item.CalculateScore()
	p.RecalculateStats()
	return item, oldName, item.RequiredLevel, nil
}

// DowngradeItemLevelTier 将背包装备降级至上一穿戴等级段（羽翼先降层再降境界）
func (p *Player) DowngradeItemLevelTier(instanceID int64) (*Item, string, int16, error) {
	if p == nil {
		return nil, "", 0, fmt.Errorf("角色未就绪")
	}
	if _, _, inEquip := p.FindEquippedItem(instanceID); inEquip {
		return nil, "", 0, fmt.Errorf("仅限随身背包中的装备可降级，请先卸下至背包")
	}
	item, _, ok := p.FindBagItem(instanceID)
	if !ok || item == nil {
		return nil, "", 0, fmt.Errorf("仅限随身背包中的装备可降级，未在背包中找到该装备")
	}

	item.SyncMetaFromTemplate()
	if item.IsCostume() {
		return nil, item.Name, item.RequiredLevel, fmt.Errorf("套装时装无需进行该操作")
	}
	if item.IsFabao() {
		return nil, item.Name, item.RequiredLevel, fmt.Errorf("法宝不支持装备降级")
	}
	if item.HasSpecialEffect(config.EquipEffectWuJiBie) {
		return nil, item.Name, item.RequiredLevel, fmt.Errorf("无级别装备不可降级")
	}
	tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID)
	if !hasTpl || tpl == nil {
		return nil, item.Name, item.RequiredLevel, fmt.Errorf("%s 暂不支持降级", item.Name)
	}

	if item.Slot == EquipSlotWing || config.IsWingTemplate(tpl) {
		curLayer := config.NormalizeWingLayer(item.WingLayer)
		oldName := item.Name
		if curLayer > config.WingMinLayer {
			item.WingLayer = curLayer - 1
			item.SyncMetaFromTemplate()
			item.CalculateScore()
			p.RecalculateStats()
			return item, oldName, item.RequiredLevel, nil
		}
		prevTpl, hasPrev := config.FindPrevLevelTemplate(tpl, p.SectCode)
		if !hasPrev || prevTpl == nil {
			return nil, item.Name, item.RequiredLevel, fmt.Errorf("%s 已达到最低境界（%s），无法继续降级", item.Name, config.WingRealmLayerText(item.RequiredLevel, curLayer))
		}
		item.TemplateID = prevTpl.TemplateID
		item.Name = prevTpl.Name
		item.Slot = EquipSlot(prevTpl.Slot)
		item.RequiredLevel = prevTpl.RequiredLevel
		item.RequiredSect = config.ParseSectCode(prevTpl.RequiredSect)
		item.EnhanceLevel = 0
		item.WingLayer = config.WingMaxLayer
		if prevTpl.MaxDurability > 0 {
			item.MaxDurability = prevTpl.MaxDurability
			item.Durability = prevTpl.MaxDurability
		}
		item.SyncMetaFromTemplate()
		item.CalculateScore()
		p.RecalculateStats()
		return item, oldName, item.RequiredLevel, nil
	}

	prevTpl, hasPrev := config.FindPrevLevelTemplate(tpl, p.SectCode)
	if !hasPrev || prevTpl == nil {
		return nil, item.Name, item.RequiredLevel, fmt.Errorf("%s 已是最低等级装备，无法继续降级", item.Name)
	}

	oldName := item.Name
	item.TemplateID = prevTpl.TemplateID
	item.Name = prevTpl.Name
	item.Slot = EquipSlot(prevTpl.Slot)
	item.RequiredLevel = prevTpl.RequiredLevel
	item.RequiredSect = config.ParseSectCode(prevTpl.RequiredSect)
	item.EnhanceLevel = 0
	if prevTpl.MaxDurability > 0 {
		item.MaxDurability = prevTpl.MaxDurability
		item.Durability = prevTpl.MaxDurability
	}
	item.SyncMetaFromTemplate()
	if item.IsIdentified {
		item.Qualifications = prevTpl.AdaptQualifications(item.Quality, item.Qualifications)
	}
	item.CalculateScore()
	p.RecalculateStats()
	return item, oldName, item.RequiredLevel, nil
}

// ValidateEquipmentFusePair 校验主装备与被融合装备是否满足部位、门派职业限制与等级相同的融合条件
func ValidateEquipmentFusePair(mainItem, sacItem *Item) error {
	if mainItem == nil || (mainItem.Type != ItemTypeEquip && mainItem.Slot == EquipSlotNone) {
		return fmt.Errorf("主槽位中不是可融合的装备")
	}
	if sacItem == nil || (sacItem.Type != ItemTypeEquip && sacItem.Slot == EquipSlotNone) {
		return fmt.Errorf("被融合槽位中不是可融合的装备")
	}
	if mainItem.IsWing() || mainItem.IsFabao() || mainItem.Slot == EquipSlotTalisman {
		return fmt.Errorf("羽翼与法宝暂不支持装备融合")
	}
	if sacItem.IsWing() || sacItem.IsFabao() || sacItem.Slot == EquipSlotTalisman {
		return fmt.Errorf("羽翼与法宝不可作为被融合装备")
	}
	mainItem.SyncMetaFromTemplate()
	sacItem.SyncMetaFromTemplate()
	if mainItem.Slot != sacItem.Slot || mainItem.RequiredSect != sacItem.RequiredSect || mainItem.RequiredLevel != sacItem.RequiredLevel {
		return fmt.Errorf("主装备与备选装备不可融合")
	}
	return nil
}

// FuseEquipmentBonusPoints 将背包中被融合装备的附加五维属性转移到主装备上，并销毁被融合装备
func (p *Player) FuseEquipmentBonusPoints(mainInstanceID, sacrificeInstanceID int64) (mainItem *Item, sacrificeName string, transferred StatPoints, err error) {
	if p == nil || p.Bag == nil {
		return nil, "", StatPoints{}, fmt.Errorf("角色背包系统未就绪")
	}
	if mainInstanceID <= 0 {
		return nil, "", StatPoints{}, fmt.Errorf("请先放入要融合的主装备")
	}
	if sacrificeInstanceID <= 0 {
		return nil, "", StatPoints{}, fmt.Errorf("请先放入被融合的装备")
	}
	if mainInstanceID == sacrificeInstanceID || int32(mainInstanceID) == int32(sacrificeInstanceID) {
		return nil, "", StatPoints{}, fmt.Errorf("主装备与被融合装备不能为同一件装备")
	}
	if _, _, inEq := p.FindEquippedItem(mainInstanceID); inEq {
		return nil, "", StatPoints{}, fmt.Errorf("仅限随身背包中的装备可进行融合，请先卸下主装备")
	}
	if _, _, inEq := p.FindEquippedItem(sacrificeInstanceID); inEq {
		return nil, "", StatPoints{}, fmt.Errorf("仅限随身背包中的装备可进行融合，请先卸下被融合装备")
	}

	p.Bag.mu.Lock()
	var (
		mainSlot int16
		sacSlot  int16
		sacItem  *Item
	)
	for slot, it := range p.Bag.Slots {
		if it == nil {
			continue
		}
		if it.InstanceID == mainInstanceID || int32(it.InstanceID) == int32(mainInstanceID) {
			mainItem = it
			mainSlot = slot
		} else if it.InstanceID == sacrificeInstanceID || int32(it.InstanceID) == int32(sacrificeInstanceID) {
			sacItem = it
			sacSlot = slot
		}
	}
	if mainItem == nil || mainSlot == 0 {
		p.Bag.mu.Unlock()
		return nil, "", StatPoints{}, fmt.Errorf("未在随身背包中找到主装备，请重新放入")
	}
	if sacItem == nil || sacSlot == 0 {
		p.Bag.mu.Unlock()
		return nil, "", StatPoints{}, fmt.Errorf("未在随身背包中找到被融合装备，请重新放入")
	}
	if err := ValidateEquipmentFusePair(mainItem, sacItem); err != nil {
		p.Bag.mu.Unlock()
		return nil, "", StatPoints{}, err
	}

	transferred = sacItem.GetTotalBonusPoints()
	if transferred.Strength <= 0 && transferred.Defense <= 0 && transferred.Vitality <= 0 && transferred.Intellect <= 0 && transferred.Agility <= 0 {
		p.Bag.mu.Unlock()
		return nil, "", StatPoints{}, fmt.Errorf("被融合装备【%s】没有附加属性，无法进行融合", sacItem.Name)
	}

	sacrificeName = sacItem.Name
	mainItem.BonusPoints = transferred
	mainItem.AppraisalBonus = StatPoints{}
	if sacItem.IsBind {
		mainItem.IsBind = true
	}
	delete(p.Bag.Slots, sacSlot)
	p.Bag.mu.Unlock()

	mainItem.CalculateScore()
	p.RecalculateStats()
	return mainItem, sacrificeName, transferred, nil
}

// AppraiseBagItem 对背包未鉴定装备进行首次资质鉴定
func (p *Player) AppraiseBagItem(instanceID int64) (*Item, []config.QualificationEntry, error) {
	if p == nil {
		return nil, nil, fmt.Errorf("角色未就绪")
	}
	if _, _, inEquip := p.FindEquippedItem(instanceID); inEquip {
		return nil, nil, fmt.Errorf("仅限随身背包中的装备可鉴定，请先卸下至背包")
	}
	item, _, ok := p.FindBagItem(instanceID)
	if !ok || item == nil {
		return nil, nil, fmt.Errorf("未在背包中找到该装备，请重新放入")
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return nil, nil, fmt.Errorf("该物品不是可鉴定的装备")
	}

	if !item.CanAppraise() {
		return nil, nil, fmt.Errorf("羽翼类装备无法鉴定")
	}
	if item.IsIdentified {
		return nil, nil, fmt.Errorf("【%s】已经鉴定过，无法重复鉴定", item.Name)
	}
	item.SyncMetaFromTemplate()
	if item.Quality < config.QualityCommon {
		item.Quality = config.QualityCommon
	}

	var quals []config.QualificationEntry
	if tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID); hasTpl && tpl != nil {
		if item.GuaranteedQualTier == config.QualTierPerfect {
			quals = tpl.RollPerfectQualificationsWithRand(item.Quality, nil)
		} else {
			quals = tpl.RollQualifications(item.Quality)
		}
	} else {
		fallbackStats := []struct {
			key  string
			name string
			val  int32
		}{
			{key: "phys_atk", name: "攻击", val: item.Stats.PhysAtk},
			{key: "mag_atk", name: "法攻", val: item.Stats.MagAtk},
			{key: "phys_def", name: "物防", val: item.Stats.PhysDef},
			{key: "mag_def", name: "法防", val: item.Stats.MagDef},
			{key: "max_hp", name: "气血", val: item.Stats.MaxHP},
			{key: "max_mp", name: "法力", val: item.Stats.MaxMP},
			{key: "speed", name: "速度", val: int32(item.Stats.Speed)},
			{key: "hit", name: "命中", val: int32(item.Stats.Hit)},
			{key: "dodge", name: "闪避", val: int32(item.Stats.Dodge)},
			{key: "crit", name: "暴击", val: int32(item.Stats.PhysCrit)},
		}
		sharedTier := item.GuaranteedQualTier
		if sharedTier == "" {
			sharedTier = config.RollQualificationTier(item.Quality)
		}
		for _, fs := range fallbackStats {
			if fs.val <= 0 {
				continue
			}
			quals = append(quals, config.QualificationEntry{
				StatKey:  fs.key,
				StatName: fs.name,
				TierName: sharedTier,
				Percent:  config.RollQualificationPercentForTier(sharedTier),
			})
		}
	}

	item.IsIdentified = true
	item.GuaranteedQualTier = ""
	item.Qualifications = quals
	item.CalculateScore()
	p.RecalculateStats()
	return item, quals, nil
}
