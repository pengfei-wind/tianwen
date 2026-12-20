package app

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"tw_wind/config"
	"tw_wind/lib/npc"
)

// EquipSlot 装备槽位枚举，对应客户端装备格编号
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
	AppendStatKey      string `json:"append_stat_key,omitempty"`
	AppendLevel        int8   `json:"append_level,omitempty"`
	WingLayer          int8   // 羽翼在当前境界内的层数 (1..5)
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

// SyncMetaFromTemplate 从模板同步静态属性并迁移旧版羽翼模板 ID
func (item *Item) SyncMetaFromTemplate() {
	if item == nil || item.TemplateID <= 0 {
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
	if tpl.Name != "" && (item.Name == "" || migrated) {
		item.Name = tpl.Name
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
	if item.Quality <= 0 {
		item.Quality = config.ParseQualityTier(tpl.Quality)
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
	if item.Slot == EquipSlotWing {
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

// NewEquipmentItemFromTemplate 按模板与品质创建新装备
func NewEquipmentItemFromTemplate(templateID int32, qualityTier int8) (*Item, error) {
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
	if item.HasSpecialEffect(config.EquipEffectWuJiBie) {
		return nil, item.Quality, item.Quality, fmt.Errorf("无级别装备不可提升品质")
	}
	oldQuality := item.Quality
	if oldQuality < config.QualityCommon {
		oldQuality = config.QualityCommon
	}
	if oldQuality >= config.QualityImmortal {
		return nil, oldQuality, oldQuality, fmt.Errorf("【%s】已达到最高品质（仙品），无法继续提升品质", item.Name)
	}

	newQuality := oldQuality + 1
	item.Quality = newQuality
	if tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID); hasTpl {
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
	if mainItem.Type != ItemTypeEquip && mainItem.Slot == EquipSlotNone {
		p.Bag.mu.Unlock()
		return nil, "", StatPoints{}, fmt.Errorf("主槽位中不是可融合的装备")
	}
	if sacItem.Type != ItemTypeEquip && sacItem.Slot == EquipSlotNone {
		p.Bag.mu.Unlock()
		return nil, "", StatPoints{}, fmt.Errorf("被融合槽位中不是可融合的装备")
	}
	if mainItem.IsWing() || mainItem.Slot == EquipSlotTalisman {
		p.Bag.mu.Unlock()
		return nil, "", StatPoints{}, fmt.Errorf("羽翼与法宝暂不支持装备融合")
	}
	if sacItem.IsWing() || sacItem.Slot == EquipSlotTalisman {
		p.Bag.mu.Unlock()
		return nil, "", StatPoints{}, fmt.Errorf("羽翼与法宝不可作为被融合装备")
	}
	mainItem.SyncMetaFromTemplate()
	sacItem.SyncMetaFromTemplate()
	if mainItem.RequiredLevel != sacItem.RequiredLevel {
		p.Bag.mu.Unlock()
		return nil, "", StatPoints{}, fmt.Errorf("装备融合要求两件装备等级相同（主装备 %d 级，被融合装备 %d 级）", mainItem.RequiredLevel, sacItem.RequiredLevel)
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

func gemStatDisplayFromBonus(bonus CombatStats) (string, int32) {
	switch {
	case bonus.Speed != 0:
		return "速度", int32(bonus.Speed)
	case bonus.PhysAtk != 0:
		return "攻击", bonus.PhysAtk
	case bonus.MagAtk != 0:
		return "法攻", bonus.MagAtk
	case bonus.MaxHP != 0:
		return "生命", bonus.MaxHP
	case bonus.PhysDef != 0:
		return "物防", bonus.PhysDef
	case bonus.MagDef != 0:
		return "法防", bonus.MagDef
	case bonus.Hit != 0:
		return "命中", int32(bonus.Hit)
	case bonus.Dodge != 0:
		return "闪避", int32(bonus.Dodge)
	case bonus.MaxMP != 0:
		return "法力", bonus.MaxMP
	default:
		return "", 0
	}
}

// GemCombatStatsFromTemplate 将灵石模板数值映射为 CombatStats
func GemCombatStatsFromTemplate(tpl *config.GemTemplate) CombatStats {
	if tpl == nil {
		return CombatStats{}
	}
	switch tpl.StatKey {
	case "speed":
		return CombatStats{Speed: int16(tpl.Value)}
	case "phys_atk":
		return CombatStats{PhysAtk: tpl.Value}
	case "mag_atk":
		return CombatStats{MagAtk: tpl.Value}
	case "max_hp":
		return CombatStats{MaxHP: tpl.Value}
	case "phys_def":
		return CombatStats{PhysDef: tpl.Value}
	case "mag_def":
		return CombatStats{MagDef: tpl.Value}
	case "hit":
		return CombatStats{Hit: int16(tpl.Value)}
	case "dodge":
		return CombatStats{Dodge: int16(tpl.Value)}
	default:
		return CombatStats{}
	}
}

func gemBonusFromTemplate(tpl *config.GemTemplate) CombatStats {
	return GemCombatStatsFromTemplate(tpl)
}

// resolveInlaidGemTemplateID 从镶嵌记录推导规范化模板 ID
func resolveInlaidGemTemplateID(isWing bool, gem InlaidGem) int32 {
	if gem.GemID != 0 {
		return config.NormalizeGemTemplateID(gem.GemID)
	}
	name := strings.TrimSpace(gem.Name)
	if isWing {
		if name != "" {
			for _, spec := range config.AllCraftedFeatherSpecs() {
				if spec != nil && spec.Name == name {
					return spec.TemplateID
				}
			}
		}
		return 0
	}
	if name != "" {
		for _, tpl := range config.AllTieredGemTemplates() {
			if tpl != nil && tpl.Name == name {
				return tpl.TemplateID
			}
		}
		switch {
		case strings.Contains(name, "速度石"):
			return config.GemSpeedLevel5ID
		case strings.Contains(name, "法攻石"):
			return config.GemMagAtkLevel5ID
		case strings.Contains(name, "攻击石"):
			return config.GemPhysAtkLevel5ID
		case strings.Contains(name, "生命石"):
			return config.GemMaxHPLevel5ID
		case strings.Contains(name, "物防石"):
			return config.GemPhysDefLevel5ID
		case strings.Contains(name, "法防石"):
			return config.GemMagDefLevel5ID
		case strings.Contains(name, "命中石"):
			return config.GemHitLevel5ID
		case strings.Contains(name, "闪避石"):
			return config.GemDodgeLevel5ID
		}
	}
	switch {
	case gem.Bonus.Speed > 0:
		return config.GemSpeedLevel5ID
	case gem.Bonus.PhysAtk > 0:
		return config.GemPhysAtkLevel5ID
	case gem.Bonus.MagAtk > 0:
		return config.GemMagAtkLevel5ID
	case gem.Bonus.MaxHP > 0:
		return config.GemMaxHPLevel5ID
	case gem.Bonus.PhysDef > 0:
		return config.GemPhysDefLevel5ID
	case gem.Bonus.MagDef > 0:
		return config.GemMagDefLevel5ID
	case gem.Bonus.Hit > 0:
		return config.GemHitLevel5ID
	case gem.Bonus.Dodge > 0:
		return config.GemDodgeLevel5ID
	default:
		return 0
	}
}

// normalizeItemLegacyGems 迁移旧版灵石与消耗品模板 ID 并修复异常槽位
func normalizeItemLegacyGems(item *Item) {
	if item == nil {
		return
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		item.TemplateID = config.NormalizeItemTemplateID(item.TemplateID)
		return
	}
	if len(item.InlaidGems) == 0 {
		return
	}
	isWing := item.IsWing()
	cleaned := make([]InlaidGem, 0, len(item.InlaidGems))
	for _, g := range item.InlaidGems {
		g.GemID = resolveInlaidGemTemplateID(isWing, g)
		if !isWing {
			if tpl, ok := config.GetGemTemplate(g.GemID); ok && tpl != nil {
				if g.Name == "" {
					g.Name = tpl.Name
				}
				if g.Level <= 0 {
					g.Level = tpl.Level
				}
				if g.Bonus == (CombatStats{}) {
					g.Bonus = gemBonusFromTemplate(tpl)
				}
			}
		}
		if g.GemID == 0 && strings.TrimSpace(g.Name) == "" && g.Bonus == (CombatStats{}) {
			continue
		}
		cleaned = append(cleaned, g)
	}
	if len(cleaned) == 0 {
		item.InlaidGems = nil
		return
	}

	maxSlot := item.SocketCount
	if int8(len(cleaned)) > maxSlot {
		maxSlot = int8(len(cleaned))
	}
	if maxSlot > config.MaxEquipmentSockets {
		maxSlot = config.MaxEquipmentSockets
	}

	used := make(map[int8]bool, len(cleaned))
	assigned := make([]bool, len(cleaned))
	for i := range cleaned {
		sIdx := cleaned[i].SlotIndex
		if sIdx >= 1 && sIdx <= maxSlot && !used[sIdx] {
			used[sIdx] = true
			assigned[i] = true
		}
	}
	for i := range cleaned {
		if assigned[i] {
			continue
		}
		for cand := int8(1); cand <= maxSlot; cand++ {
			if !used[cand] {
				cleaned[i].SlotIndex = cand
				used[cand] = true
				assigned[i] = true
				break
			}
		}
	}
	item.InlaidGems = cleaned
}

// FindEquipmentByInstanceID 在装备栏和背包中按实例 ID 查找装备
func (p *Player) FindEquipmentByInstanceID(instanceID int64) (*Item, bool, int16, bool) {
	if p == nil || instanceID == 0 {
		return nil, false, 0, false
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for slot, it := range p.Equipment.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) && (it.Type == ItemTypeEquip || it.Slot != EquipSlotNone) {
				p.Equipment.mu.RUnlock()
				return it, true, slot, true
			}
		}
		p.Equipment.mu.RUnlock()
	}
	if p.Bag != nil {
		p.Bag.mu.RLock()
		for slot, it := range p.Bag.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) && (it.Type == ItemTypeEquip || it.Slot != EquipSlotNone) {
				p.Bag.mu.RUnlock()
				return it, false, slot, true
			}
		}
		p.Bag.mu.RUnlock()
	}
	return nil, false, 0, false
}

// BuildSocketEntries 生成凹槽与镶嵌条目列表
func (item *Item) BuildSocketEntries() []config.SocketEntry {
	if item == nil {
		return nil
	}
	count := item.SocketCount
	if item.IsWing() && count < config.MaxEquipmentSockets {
		count = config.MaxEquipmentSockets
	}
	for _, gem := range item.InlaidGems {
		if gem.SlotIndex > count {
			count = gem.SlotIndex
		}
	}
	if int8(len(item.InlaidGems)) > count {
		count = int8(len(item.InlaidGems))
	}
	if count <= 0 {
		return nil
	}
	if count > config.MaxEquipmentSockets {
		count = config.MaxEquipmentSockets
	}

	entries := make([]config.SocketEntry, 0, len(item.InlaidGems))
	used := make(map[int8]bool, len(item.InlaidGems))
	isWing := item.IsWing()
	for _, gem := range item.InlaidGems {
		gemID := resolveInlaidGemTemplateID(isWing, gem)
		if gemID == 0 && strings.TrimSpace(gem.Name) == "" {
			continue
		}
		slotIdx := gem.SlotIndex
		if slotIdx <= 0 || slotIdx > count || used[slotIdx] {
			slotIdx = 0
			for cand := int8(1); cand <= count; cand++ {
				if !used[cand] {
					slotIdx = cand
					break
				}
			}
		}
		if slotIdx <= 0 {
			continue
		}
		used[slotIdx] = true

		gemName := gem.Name
		if config.IsCraftedFeatherTemplateID(gemID) {
			if spec, ok := config.GetCraftedFeatherSpec(gemID); ok && spec != nil && gemName == "" {
				gemName = spec.Name
			}
			entries = append(entries, config.SocketEntry{
				SlotIndex: slotIdx,
				GemID:     gemID,
				GemName:   gemName,
			})
			continue
		}

		statName, val := gemStatDisplayFromBonus(gem.Bonus)
		if tpl, ok := config.GetGemTemplate(gemID); ok && tpl != nil {
			if gemName == "" {
				gemName = tpl.Name
			}
			statName = tpl.StatName
			val = tpl.Value
		}
		entries = append(entries, config.SocketEntry{
			SlotIndex: slotIdx,
			GemID:     gemID,
			GemName:   gemName,
			StatName:  statName,
			Value:     val,
		})
	}
	return entries
}

// OpenBagItemSocket 为背包装备开启一个凹槽（上限 6 个）
func (p *Player) OpenBagItemSocket(instanceID int64) (*Item, int8, error) {
	if p == nil {
		return nil, 0, fmt.Errorf("角色未就绪")
	}
	if _, _, inEquip := p.FindEquippedItem(instanceID); inEquip {
		return nil, 0, fmt.Errorf("仅限随身背包中的装备可开启凹槽，请先卸下至背包")
	}
	item, _, ok := p.FindBagItem(instanceID)
	if !ok || item == nil {
		return nil, 0, fmt.Errorf("未在背包中找到该装备，请重新放入")
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return nil, 0, fmt.Errorf("该物品不是可开凹槽的装备")
	}

	item.SyncMetaFromTemplate()
	if item.IsWing() {
		return nil, item.SocketCount, fmt.Errorf("羽翼默认自带 %d 个羽毛凹槽，无需开孔", config.MaxEquipmentSockets)
	}
	if item.SocketCount >= config.MaxEquipmentSockets {
		return nil, item.SocketCount, fmt.Errorf("【%s】已开启全部 %d 个凹槽", item.Name, config.MaxEquipmentSockets)
	}

	item.SocketCount++
	item.CalculateScore()
	return item, item.SocketCount, nil
}

// InlayBagGem 将背包灵石镶嵌至背包装备首个空槽
func (p *Player) InlayBagGem(equipInstanceID int64, gemInstanceID int64) (equip *Item, slotIndex int8, gemTpl *config.GemTemplate, gemRemoved bool, removedGemID int64, err error) {
	if p == nil || p.Bag == nil {
		return nil, 0, nil, false, 0, fmt.Errorf("角色背包系统未就绪")
	}
	if _, _, inEquip := p.FindEquippedItem(equipInstanceID); inEquip {
		return nil, 0, nil, false, 0, fmt.Errorf("仅限随身背包中的装备可镶嵌灵石，请先卸下至背包")
	}
	equip, _, ok := p.FindBagItem(equipInstanceID)
	if !ok || equip == nil {
		return nil, 0, nil, false, 0, fmt.Errorf("未在背包中找到该装备，请重新放入")
	}
	if equip.Type != ItemTypeEquip && equip.Slot == EquipSlotNone {
		return nil, 0, nil, false, 0, fmt.Errorf("该物品不是可镶嵌的装备")
	}
	slotIndex, gemTpl, gemRemoved, removedGemID, err = p.inlayGemOnItem(equip, gemInstanceID, 0)
	return equip, slotIndex, gemTpl, gemRemoved, removedGemID, err
}

// InlayGemToSlot 将背包灵石镶嵌至装备指定槽位（targetSlot<=0 时自动选空槽）
func (p *Player) InlayGemToSlot(equipInstanceID int64, gemInstanceID int64, targetSlot int8) (equip *Item, isEquipped bool, slotIndex int8, gemTpl *config.GemTemplate, gemRemoved bool, removedGemID int64, err error) {
	if p == nil || p.Bag == nil {
		return nil, false, 0, nil, false, 0, fmt.Errorf("角色背包系统未就绪")
	}
	var found bool
	equip, isEquipped, _, found = p.FindEquipmentByInstanceID(equipInstanceID)
	if !found || equip == nil {
		return nil, false, 0, nil, false, 0, fmt.Errorf("未找到可镶嵌的装备")
	}
	slotIndex, gemTpl, gemRemoved, removedGemID, err = p.inlayGemOnItem(equip, gemInstanceID, targetSlot)
	return equip, isEquipped, slotIndex, gemTpl, gemRemoved, removedGemID, err
}

func (p *Player) inlayGemOnItem(equip *Item, gemInstanceID int64, targetSlot int8) (slotIndex int8, gemTpl *config.GemTemplate, gemRemoved bool, removedGemID int64, err error) {
	equip.SyncMetaFromTemplate()
	normalizeItemLegacyGems(equip)
	if equip.IsWing() {
		return 0, nil, false, 0, fmt.Errorf("羽翼凹槽仅支持镶嵌成品羽毛，无法镶嵌普通灵石")
	}
	if equip.SocketCount <= 0 {
		return 0, nil, false, 0, fmt.Errorf("【%s】尚未开启凹槽，请先开启凹槽", equip.Name)
	}

	maxSlot := equip.SocketCount
	if maxSlot > config.MaxEquipmentSockets {
		maxSlot = config.MaxEquipmentSockets
	}

	occupied := make(map[int8]bool, len(equip.InlaidGems))
	for _, g := range equip.InlaidGems {
		sIdx := g.SlotIndex
		if sIdx <= 0 || sIdx > maxSlot || occupied[sIdx] {
			for cand := int8(1); cand <= maxSlot; cand++ {
				if !occupied[cand] {
					sIdx = cand
					break
				}
			}
		}
		if sIdx > 0 {
			occupied[sIdx] = true
		}
	}

	chosenSlot := int8(0)
	if targetSlot > 0 {
		if targetSlot > maxSlot {
			return 0, nil, false, 0, fmt.Errorf("【%s】尚未开启第 %d 个凹槽", equip.Name, targetSlot)
		}
		if occupied[targetSlot] {
			return 0, nil, false, 0, fmt.Errorf("该凹槽已镶嵌灵石，请先摘取后再镶嵌")
		}
		chosenSlot = targetSlot
	} else {
		for sIdx := int8(1); sIdx <= maxSlot; sIdx++ {
			if !occupied[sIdx] {
				chosenSlot = sIdx
				break
			}
		}
		if chosenSlot <= 0 {
			return 0, nil, false, 0, fmt.Errorf("【%s】已开启的 %d 个凹槽已全部镶嵌满", equip.Name, equip.SocketCount)
		}
	}

	p.Bag.mu.Lock()
	var gemSlot int16
	var gemItem *Item
	for slot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == gemInstanceID || int32(it.InstanceID) == int32(gemInstanceID)) {
			gemSlot = slot
			gemItem = it
			break
		}
	}
	if gemItem == nil || gemItem.Type == ItemTypeEquip || gemItem.Slot != EquipSlotNone || gemItem.Count < 1 {
		p.Bag.mu.Unlock()
		return 0, nil, false, 0, fmt.Errorf("请先选择可镶嵌的灵石")
	}
	tpl, ok := config.GetGemTemplate(gemItem.TemplateID)
	if !ok || tpl == nil {
		p.Bag.mu.Unlock()
		return 0, nil, false, 0, fmt.Errorf("请先选择可镶嵌的灵石")
	}

	gemItem.TemplateID = tpl.TemplateID
	gemItem.Count--
	if gemItem.Count <= 0 {
		delete(p.Bag.Slots, gemSlot)
		gemRemoved = true
		removedGemID = gemItem.InstanceID
	}
	p.Bag.mu.Unlock()

	equip.InlaidGems = append(equip.InlaidGems, InlaidGem{
		SlotIndex: chosenSlot,
		GemID:     tpl.TemplateID,
		Name:      tpl.Name,
		Level:     tpl.Level,
		Bonus:     gemBonusFromTemplate(tpl),
	})
	equip.CalculateScore()
	p.RecalculateStats()
	return chosenSlot, tpl, gemRemoved, removedGemID, nil
}

// ExtractGemFromSlot 从装备指定槽位摘取灵石放回背包
func (p *Player) ExtractGemFromSlot(equipInstanceID int64, slotIndex int8) (equip *Item, isEquipped bool, gemTpl *config.GemTemplate, err error) {
	if p == nil || p.Bag == nil {
		return nil, false, nil, fmt.Errorf("角色背包系统未就绪")
	}
	var found bool
	equip, isEquipped, _, found = p.FindEquipmentByInstanceID(equipInstanceID)
	if !found || equip == nil {
		return nil, false, nil, fmt.Errorf("未找到目标装备")
	}

	equip.SyncMetaFromTemplate()
	normalizeItemLegacyGems(equip)
	if equip.SocketCount <= 0 || slotIndex <= 0 || slotIndex > equip.SocketCount {
		return nil, isEquipped, nil, fmt.Errorf("凹槽编号无效，无法摘取灵石")
	}

	used := make(map[int8]bool, len(equip.InlaidGems))
	targetIdx := -1
	for i := range equip.InlaidGems {
		resolvedSlot := equip.InlaidGems[i].SlotIndex
		if resolvedSlot <= 0 || resolvedSlot > equip.SocketCount || used[resolvedSlot] {
			resolvedSlot = 0
			for cand := int8(1); cand <= equip.SocketCount; cand++ {
				if !used[cand] {
					resolvedSlot = cand
					break
				}
			}
		}
		if resolvedSlot > 0 {
			used[resolvedSlot] = true
			if resolvedSlot == slotIndex {
				targetIdx = i
				break
			}
		}
	}
	if targetIdx < 0 {
		return nil, isEquipped, nil, fmt.Errorf("该凹槽尚未镶嵌灵石")
	}

	removed := equip.InlaidGems[targetIdx]
	tpl, ok := config.GetGemTemplate(removed.GemID)
	if !ok || tpl == nil {
		statName, val := gemStatDisplayFromBonus(removed.Bonus)
		tpl = &config.GemTemplate{
			TemplateID:  config.NormalizeGemTemplateID(removed.GemID),
			Name:        removed.Name,
			Level:       removed.Level,
			StatName:    statName,
			Value:       val,
			Description: fmt.Sprintf("%s（%s +%d）", removed.Name, statName, val),
		}
		if tpl.Name == "" {
			tpl.Name = "灵石"
		}
	}

	if addErr := p.AddBagConsumable(tpl.TemplateID, tpl.Name, 1, tpl.Description); addErr != nil {
		return nil, isEquipped, nil, fmt.Errorf("随身背包已满，无法取回灵石")
	}

	equip.InlaidGems = append(equip.InlaidGems[:targetIdx], equip.InlaidGems[targetIdx+1:]...)
	equip.CalculateScore()
	p.RecalculateStats()
	return equip, isEquipped, tpl, nil
}

func resolveCraftedFeatherCombatStats(feather *Item) CombatStats {
	if feather == nil {
		return CombatStats{}
	}
	if feather.Stats.PhysAtk > 0 || feather.Stats.MagAtk > 0 || feather.Stats.PhysDef > 0 || feather.Stats.MagDef > 0 || feather.Stats.MaxHP > 0 {
		return feather.Stats
	}
	spec, ok := config.GetCraftedFeatherSpec(feather.TemplateID)
	if !ok || spec == nil {
		return feather.Stats
	}
	tier := feather.FeatherTier
	if tier <= 0 {
		tier = 5
	}
	qual := feather.Quality
	if qual < config.QualityGood {
		qual = config.QualityGood
	}
	fs := config.ComputeCraftedFeatherFinalStats(spec, tier, qual, feather.Qualifications)
	return CombatStats{
		PhysAtk: fs.PhysAtk,
		MagAtk:  fs.MagAtk,
		PhysDef: fs.PhysDef,
		MagDef:  fs.MagDef,
		MaxHP:   fs.MaxHP,
	}
}

func buildItemFromInlaidFeather(gem InlaidGem) *Item {
	spec, hasSpec := config.GetCraftedFeatherSpec(gem.GemID)
	name := gem.Name
	if name == "" && hasSpec && spec != nil {
		name = spec.Name
	}
	tier := gem.FeatherTier
	if tier <= 0 {
		tier = 5
	}
	qual := gem.Quality
	if qual < config.QualityGood {
		qual = config.QualityGood
	}
	var quals []config.QualificationEntry
	if len(gem.Qualifications) > 0 {
		quals = make([]config.QualificationEntry, len(gem.Qualifications))
		copy(quals, gem.Qualifications)
	}
	stats := gem.Bonus
	if stats.PhysAtk <= 0 && stats.MagAtk <= 0 && stats.PhysDef <= 0 && stats.MagDef <= 0 && stats.MaxHP <= 0 && hasSpec && spec != nil {
		fs := config.ComputeCraftedFeatherFinalStats(spec, tier, qual, quals)
		stats = CombatStats{
			PhysAtk: fs.PhysAtk,
			MagAtk:  fs.MagAtk,
			PhysDef: fs.PhysDef,
			MagDef:  fs.MagDef,
			MaxHP:   fs.MaxHP,
		}
	}
	return &Item{
		InstanceID:     NextItemInstanceID(),
		TemplateID:     gem.GemID,
		Name:           name,
		Type:           ItemTypeGeneral,
		Slot:           EquipSlotNone,
		Quality:        qual,
		FeatherTier:    tier,
		IsIdentified:   true,
		Qualifications: quals,
		CreatorName:    gem.CreatorName,
		Count:          1,
		MaxStack:       1,
		Stats:          stats,
	}
}

// CraftFeatherFromMaterial 消耗精羽材料与灵气、修为、经验及币种制作成品羽毛
func (p *Player) CraftFeatherFromMaterial(materialInstanceID int64, allowSilverFallback bool) (crafted *Item, usedReserve, usedSilver int64, needConfirm bool, err error) {
	if p == nil || p.Bag == nil {
		return nil, 0, 0, false, fmt.Errorf("角色背包系统未就绪")
	}
	if materialInstanceID <= 0 {
		return nil, 0, 0, false, fmt.Errorf("请先选择精羽材料")
	}

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	var matSlot int16
	var matItem *Item
	for slot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == materialInstanceID || int32(it.InstanceID) == int32(materialInstanceID)) {
			matSlot = slot
			matItem = it
			break
		}
	}
	if matItem == nil || matItem.Type == ItemTypeEquip || matItem.Slot != EquipSlotNone || matItem.Count < 1 {
		return nil, 0, 0, false, fmt.Errorf("未在背包中找到有效的精羽材料")
	}
	tpl, ok := config.GetFeatherTemplate(matItem.TemplateID)
	if !ok || tpl == nil {
		return nil, 0, 0, false, fmt.Errorf("该物品不是可合成羽毛的精羽材料")
	}

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}
	emptySlot := int16(0)
	for s := int16(1); s <= capacity; s++ {
		if _, occ := p.Bag.Slots[s]; !occ {
			emptySlot = s
			break
		}
	}
	targetSlot := emptySlot
	if matItem.Count == 1 && matSlot >= 1 && matSlot <= capacity {
		if targetSlot == 0 {
			targetSlot = matSlot
		}
	}
	if matItem.Count > 1 && emptySlot == 0 {
		return nil, 0, 0, false, fmt.Errorf("随身背包已满，请先清理出至少 1 个空位后再制作羽毛")
	}
	if targetSlot == 0 {
		return nil, 0, 0, false, fmt.Errorf("随身背包已满，请先清理出至少 1 个空位后再制作羽毛")
	}

	if p.Wealth.Aura < tpl.CraftAuraCost {
		return nil, 0, 0, false, fmt.Errorf("灵气不足，制作 %s 羽毛需要 %d 灵气（当前 %d）", tpl.TierName, tpl.CraftAuraCost, p.Wealth.Aura)
	}
	if p.Wealth.Cultivation < tpl.CraftCultivationCost {
		return nil, 0, 0, false, fmt.Errorf("修为不足，制作 %s 羽毛需要 %d 修为（当前 %d）", tpl.TierName, tpl.CraftCultivationCost, p.Wealth.Cultivation)
	}
	if p.Exp < tpl.CraftExpCost {
		return nil, 0, 0, false, fmt.Errorf("经验不足，制作 %s 羽毛需要 %d 经验（当前 %d）", tpl.TierName, tpl.CraftExpCost, p.Exp)
	}

	var coinOK bool
	usedReserve, usedSilver, needConfirm, coinOK = p.SpendCoinWithReserveFirst(tpl.CraftReserveCost, allowSilverFallback)
	if needConfirm {
		return nil, 0, 0, true, nil
	}
	if !coinOK {
		return nil, 0, 0, false, fmt.Errorf("储备金与银两合计不足，制作 %s 羽毛需要 %d（当前储备金 %d，银两 %d）",
			tpl.TierName, tpl.CraftReserveCost, p.Wealth.ReserveCoins, p.Wealth.SilverCoins)
	}

	p.Wealth.Aura -= tpl.CraftAuraCost
	p.Wealth.Cultivation -= tpl.CraftCultivationCost
	p.Exp -= tpl.CraftExpCost
	if matItem.Count > 1 {
		matItem.Count--
	} else {
		delete(p.Bag.Slots, matSlot)
		if emptySlot == 0 {
			targetSlot = matSlot
		}
	}

	spec := config.RollCraftedFeatherSpec(nil)
	q := config.RollCraftedFeatherQuality(nil)
	quals := config.RollCraftedFeatherQualifications(spec, q, nil)
	finalStats := config.ComputeCraftedFeatherFinalStats(spec, tpl.Tier, q, quals)

	crafted = &Item{
		InstanceID:     NextItemInstanceID(),
		TemplateID:     spec.TemplateID,
		Name:           spec.Name,
		Type:           ItemTypeGeneral,
		Slot:           EquipSlotNone,
		Quality:        q,
		FeatherTier:    tpl.Tier,
		IsIdentified:   true,
		Qualifications: quals,
		CreatorName:    p.Name,
		Count:          1,
		MaxStack:       1,
		Stats: CombatStats{
			PhysAtk: finalStats.PhysAtk,
			MagAtk:  finalStats.MagAtk,
			PhysDef: finalStats.PhysDef,
			MagDef:  finalStats.MagDef,
			MaxHP:   finalStats.MaxHP,
		},
	}
	p.Bag.Slots[targetSlot] = crafted
	return crafted, usedReserve, usedSilver, false, nil
}

// InlayFeatherToWingSlot 将成品羽毛镶嵌至羽翼指定槽位（1..6），已有羽毛则换回背包
func (p *Player) InlayFeatherToWingSlot(wingInstanceID, featherInstanceID int64, targetSlot int8) (replaced *Item, inlaidName string, isEquipped bool, err error) {
	if p == nil || p.Bag == nil {
		return nil, "", false, fmt.Errorf("角色背包系统未就绪")
	}
	if targetSlot < 1 || targetSlot > config.MaxEquipmentSockets {
		return nil, "", false, fmt.Errorf("羽翼羽毛槽位编号无效（仅支持 1 至 %d 号槽位）", config.MaxEquipmentSockets)
	}

	wing, isEquipped, _, found := p.FindEquipmentByInstanceID(wingInstanceID)
	if !found || wing == nil {
		return nil, "", false, fmt.Errorf("未找到目标羽翼")
	}
	wing.SyncMetaFromTemplate()
	if !wing.IsWing() {
		return nil, "", isEquipped, fmt.Errorf("只有羽翼类装备支持镶嵌羽毛")
	}

	existingIdx := -1
	for i := range wing.InlaidGems {
		if wing.InlaidGems[i].SlotIndex == targetSlot {
			existingIdx = i
			break
		}
	}

	p.Bag.mu.Lock()
	var featherSlot int16
	var featherItem *Item
	for slot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == featherInstanceID || int32(it.InstanceID) == int32(featherInstanceID)) {
			featherSlot = slot
			featherItem = it
			break
		}
	}
	if featherItem == nil || featherItem.Type == ItemTypeEquip || featherItem.Slot != EquipSlotNone || featherItem.Count < 1 || !config.IsCraftedFeatherTemplateID(featherItem.TemplateID) {
		p.Bag.mu.Unlock()
		return nil, "", isEquipped, fmt.Errorf("请先选择背包中的成品羽毛")
	}

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}
	var restoreSlot int16
	if existingIdx >= 0 {
		replaced = buildItemFromInlaidFeather(wing.InlaidGems[existingIdx])
		if featherItem.Count == 1 && featherSlot >= 1 && featherSlot <= capacity {
			restoreSlot = featherSlot
		} else {
			for s := int16(1); s <= capacity; s++ {
				if _, occ := p.Bag.Slots[s]; !occ {
					restoreSlot = s
					break
				}
			}
			if restoreSlot == 0 {
				p.Bag.mu.Unlock()
				return nil, "", isEquipped, fmt.Errorf("随身背包已满，无法容纳被替换的旧羽毛")
			}
		}
	}

	if featherItem.Count > 1 {
		featherItem.Count--
	} else {
		delete(p.Bag.Slots, featherSlot)
	}
	if replaced != nil {
		p.Bag.Slots[restoreSlot] = replaced
	}
	p.Bag.mu.Unlock()

	var cloneQuals []config.QualificationEntry
	if len(featherItem.Qualifications) > 0 {
		cloneQuals = make([]config.QualificationEntry, len(featherItem.Qualifications))
		copy(cloneQuals, featherItem.Qualifications)
	}
	combatStats := resolveCraftedFeatherCombatStats(featherItem)
	inlaidName = featherItem.Name
	if inlaidName == "" {
		if spec, ok := config.GetCraftedFeatherSpec(featherItem.TemplateID); ok && spec != nil {
			inlaidName = spec.Name
		}
	}
	inlaidInstanceID := featherItem.InstanceID
	if inlaidInstanceID <= 0 {
		inlaidInstanceID = NextItemInstanceID()
	}
	newEntry := InlaidGem{
		InstanceID:     inlaidInstanceID,
		SlotIndex:      targetSlot,
		GemID:          featherItem.TemplateID,
		Name:           inlaidName,
		Quality:        featherItem.Quality,
		FeatherTier:    featherItem.FeatherTier,
		Qualifications: cloneQuals,
		CreatorName:    featherItem.CreatorName,
		Bonus:          combatStats,
	}

	if existingIdx >= 0 {
		wing.InlaidGems[existingIdx] = newEntry
	} else {
		wing.InlaidGems = append(wing.InlaidGems, newEntry)
	}
	wing.SocketCount = config.MaxEquipmentSockets
	wing.CalculateScore()
	p.RecalculateStats()
	return replaced, inlaidName, isEquipped, nil
}

// ExtractFeatherFromWingSlot 从羽翼指定槽位（1..6）卸下成品羽毛放回背包
func (p *Player) ExtractFeatherFromWingSlot(wingInstanceID int64, slotIndex int8) (extracted *Item, isEquipped bool, err error) {
	if p == nil || p.Bag == nil {
		return nil, false, fmt.Errorf("角色背包系统未就绪")
	}
	if slotIndex < 1 || slotIndex > config.MaxEquipmentSockets {
		return nil, false, fmt.Errorf("羽翼羽毛槽位编号无效（仅支持 1 至 %d 号槽位）", config.MaxEquipmentSockets)
	}

	wing, isEquipped, _, found := p.FindEquipmentByInstanceID(wingInstanceID)
	if !found || wing == nil {
		return nil, false, fmt.Errorf("未找到目标羽翼")
	}
	wing.SyncMetaFromTemplate()
	if !wing.IsWing() {
		return nil, isEquipped, fmt.Errorf("只有羽翼类装备支持卸下羽毛")
	}

	targetIdx := -1
	for i := range wing.InlaidGems {
		if wing.InlaidGems[i].SlotIndex == slotIndex {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return nil, isEquipped, fmt.Errorf("该羽翼槽位尚未镶嵌羽毛")
	}

	gem := wing.InlaidGems[targetIdx]
	if !config.IsCraftedFeatherTemplateID(gem.GemID) {
		return nil, isEquipped, fmt.Errorf("该槽位中不是可卸下的成品羽毛")
	}

	extracted = buildItemFromInlaidFeather(gem)
	if _, addErr := p.AddBagItem(extracted); addErr != nil {
		return nil, isEquipped, fmt.Errorf("随身背包已满，无法卸下羽毛")
	}

	wing.InlaidGems = append(wing.InlaidGems[:targetIdx], wing.InlaidGems[targetIdx+1:]...)
	wing.SocketCount = config.MaxEquipmentSockets
	wing.CalculateScore()
	p.RecalculateStats()
	return extracted, isEquipped, nil
}

// EnsureWingInlaidFeatherIDs 为缺少实例 ID 的已镶嵌羽毛补齐正整数 ID
func EnsureWingInlaidFeatherIDs(wing *Item) {
	if wing == nil || !wing.IsWing() {
		return
	}
	for i := range wing.InlaidGems {
		if config.IsCraftedFeatherTemplateID(wing.InlaidGems[i].GemID) && wing.InlaidGems[i].InstanceID <= 0 {
			wing.InlaidGems[i].InstanceID = NextItemInstanceID()
		}
	}
}

// DecomposeFeather 分解成品羽毛并返还对应精羽档位 80% 灵气
func (p *Player) DecomposeFeather(featherInstanceID int64) (featherName string, auraRefund int32, err error) {
	if p == nil || p.Bag == nil {
		return "", 0, fmt.Errorf("角色背包系统未就绪")
	}
	if featherInstanceID <= 0 {
		return "", 0, fmt.Errorf("请先选择要分解的成品羽毛")
	}

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	var targetSlot int16
	var targetItem *Item
	for slot, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == featherInstanceID || int32(it.InstanceID) == int32(featherInstanceID)) {
			targetSlot = slot
			targetItem = it
			break
		}
	}
	if targetItem == nil || targetItem.Type == ItemTypeEquip || targetItem.Slot != EquipSlotNone || targetItem.Count < 1 {
		return "", 0, fmt.Errorf("未在背包中找到可分解的成品羽毛")
	}
	if !config.IsCraftedFeatherTemplateID(targetItem.TemplateID) {
		return "", 0, fmt.Errorf("仅可将已制作出的成品羽毛放入分解")
	}

	tier := targetItem.FeatherTier
	if tier < 1 || tier > 5 {
		tier = 5
	}
	tpl, ok := config.GetFeatherTemplateByTier(tier)
	if !ok || tpl == nil {
		tpl, _ = config.GetFeatherTemplateByTier(5)
	}
	if tpl != nil && tpl.CraftAuraCost > 0 {
		auraRefund = (tpl.CraftAuraCost * 80) / 100
	}

	featherName = targetItem.Name
	if featherName == "" {
		if spec, found := config.GetCraftedFeatherSpec(targetItem.TemplateID); found && spec != nil {
			featherName = spec.Name
		}
	}

	if targetItem.Count > 1 {
		targetItem.Count--
	} else {
		delete(p.Bag.Slots, targetSlot)
	}
	p.Wealth.Aura += auraRefund
	return featherName, auraRefund, nil
}

func (p *Player) effectiveSectCode() int8 {
	if p == nil {
		return 0
	}
	if p.SectCode > 0 {
		return p.SectCode
	}
	if p.SectID >= 10 {
		return int8(p.SectID / 10)
	}
	return 0
}

func resolveItemRequiredSect(item *Item) int8 {
	if item == nil {
		return 0
	}
	if item.RequiredSect > 0 {
		return item.RequiredSect
	}
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		return config.ParseSectCode(tpl.RequiredSect)
	}
	return 0
}

// formatItemDetailSnapshot 只读构建物品协议 ID 与详情文本
func formatItemDetailSnapshot(item *Item, viewerSect int8) (int32, string) {
	if item == nil {
		return 0, ""
	}
	if gemTpl, ok := config.GetGemTemplate(item.TemplateID); ok && item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return config.NormalizeGemTemplateID(item.TemplateID), config.FormatGemDetailDescription(gemTpl, item.Count)
	}
	if matTpl, ok := config.GetMaterialTemplate(item.TemplateID); ok && matTpl != nil && item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return matTpl.TemplateID, config.FormatMaterialDetailDescription(matTpl, item.Count)
	}
	if featherTpl, ok := config.GetFeatherTemplate(item.TemplateID); ok && featherTpl != nil && item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return featherTpl.TemplateID, config.FormatFeatherDetailDescription(featherTpl, item.Count)
	}
	if featherSpec, ok := config.GetCraftedFeatherSpec(item.TemplateID); ok && featherSpec != nil && item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		tier := item.FeatherTier
		if tier <= 0 {
			tier = 5
		}
		qual := item.Quality
		if qual <= 0 {
			qual = config.QualityImmortal
		}
		return featherSpec.TemplateID, config.FormatCraftedFeatherDetailDescription(featherSpec, tier, qual, item.Qualifications, item.CreatorName)
	}
	if potionSpec, ok := config.GetPotionSpec(item.TemplateID); ok && potionSpec != nil && item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return config.NormalizeConsumableTemplateID(item.TemplateID), config.FormatPotionDetailDescription(potionSpec, item.Count)
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return item.TemplateID, formatItemFallbackForViewer(item, viewerSect)
	}
	protoID := config.ClientPrototypeID(item.TemplateID, item.Quality)
	tpl, ok := config.GetEquipmentTemplate(item.TemplateID)
	if (!ok || tpl == nil) && item.Name != "" && item.Slot != EquipSlotNone {
		if matched, found := config.FindEquipmentTemplateByMeta(item.Name, int8(item.Slot), item.RequiredLevel); found && matched != nil {
			tpl = matched
			ok = true
			protoID = config.ClientPrototypeID(tpl.TemplateID, item.Quality)
		}
	}
	if ok && tpl != nil {
		bp := item.GetTotalBonusPoints()
		var effectNames []string
		if len(item.SpecialEffects) > 0 {
			effectNames = item.SpecialEffectNames()
			if effectNames == nil {
				effectNames = []string{}
			}
		} else if strings.TrimSpace(item.CreatorName) != "" || strings.TrimSpace(tpl.SpecialEffects) == "" {
			effectNames = []string{}
		}
		return protoID, tpl.FormatDetailDescriptionWithEffects(
			item.Quality,
			item.EnhanceLevel,
			item.Durability,
			item.IsIdentified,
			item.Qualifications,
			item.SocketCount,
			item.BuildSocketEntries(),
			viewerSect,
			item.WingLayer,
			config.EquipmentBonusPoints{
				Strength:  bp.Strength,
				Defense:   bp.Defense,
				Vitality:  bp.Vitality,
				Intellect: bp.Intellect,
				Agility:   bp.Agility,
			},
			item.CreatorName,
			item.AppendStatKey,
			item.AppendLevel,
			effectNames,
		)
	}
	return protoID, formatItemFallbackForViewer(item, viewerSect)
}

// FormatItemDetailSnapshotByInstanceID 按实例 ID 与查看者门派格式化物品详情
func (p *Player) FormatItemDetailSnapshotByInstanceID(id int64, viewerSect int8) (int32, string, int8, bool) {
	if p == nil || id <= 0 {
		return 0, "", 0, false
	}

	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for _, it := range p.Equipment.Slots {
			if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
				protoID, desc := formatItemDetailSnapshot(it, viewerSect)
				reqSect := resolveItemRequiredSect(it)
				p.Equipment.mu.RUnlock()
				return protoID, desc, reqSect, true
			}
		}
		p.Equipment.mu.RUnlock()
	}

	if p.Bag != nil {
		p.Bag.mu.RLock()
		for _, it := range p.Bag.Slots {
			if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
				protoID, desc := formatItemDetailSnapshot(it, viewerSect)
				reqSect := resolveItemRequiredSect(it)
				p.Bag.mu.RUnlock()
				return protoID, desc, reqSect, true
			}
		}
		p.Bag.mu.RUnlock()
	}

	if p.MaterialBag != nil {
		p.MaterialBag.mu.RLock()
		for _, it := range p.MaterialBag.Slots {
			if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
				protoID, desc := formatItemDetailSnapshot(it, viewerSect)
				reqSect := resolveItemRequiredSect(it)
				p.MaterialBag.mu.RUnlock()
				return protoID, desc, reqSect, true
			}
		}
		p.MaterialBag.mu.RUnlock()
	}

	if p.Storage != nil {
		p.Storage.mu.RLock()
		for _, it := range p.Storage.Slots {
			if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
				protoID, desc := formatItemDetailSnapshot(it, viewerSect)
				reqSect := resolveItemRequiredSect(it)
				p.Storage.mu.RUnlock()
				return protoID, desc, reqSect, true
			}
		}
		p.Storage.mu.RUnlock()
	}

	if entry, ok := p.FindShopBuyback(id); ok && entry != nil && entry.Item != nil {
		protoID, desc := formatItemDetailSnapshot(entry.Item, viewerSect)
		reqSect := resolveItemRequiredSect(entry.Item)
		return protoID, desc, reqSect, true
	}

	if protoID, desc, ok := p.findInlaidFeatherDetailByInstanceID(id); ok {
		return protoID, desc, 0, true
	}

	return 0, "", 0, false
}

func formatInlaidFeatherDetail(gem InlaidGem) (int32, string, bool) {
	if !config.IsCraftedFeatherTemplateID(gem.GemID) {
		return 0, "", false
	}
	spec, ok := config.GetCraftedFeatherSpec(gem.GemID)
	if !ok || spec == nil {
		return 0, "", false
	}
	tier := gem.FeatherTier
	if tier <= 0 {
		tier = 5
	}
	qual := gem.Quality
	if qual < config.QualityGood {
		qual = config.QualityGood
	}
	return spec.TemplateID, config.FormatCraftedFeatherDetailDescription(spec, tier, qual, gem.Qualifications, gem.CreatorName), true
}

func (p *Player) findInlaidFeatherDetailByInstanceID(id int64) (int32, string, bool) {
	if p == nil || id <= 0 {
		return 0, "", false
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for _, it := range p.Equipment.Slots {
			if it == nil || !it.IsWing() {
				continue
			}
			for _, gem := range it.InlaidGems {
				if gem.InstanceID > 0 && (gem.InstanceID == id || int32(gem.InstanceID) == int32(id)) {
					if protoID, desc, ok := formatInlaidFeatherDetail(gem); ok {
						p.Equipment.mu.RUnlock()
						return protoID, desc, true
					}
				}
			}
		}
		p.Equipment.mu.RUnlock()
	}
	if p.Bag != nil {
		p.Bag.mu.RLock()
		for _, it := range p.Bag.Slots {
			if it == nil || !it.IsWing() {
				continue
			}
			for _, gem := range it.InlaidGems {
				if gem.InstanceID > 0 && (gem.InstanceID == id || int32(gem.InstanceID) == int32(id)) {
					if protoID, desc, ok := formatInlaidFeatherDetail(gem); ok {
						p.Bag.mu.RUnlock()
						return protoID, desc, true
					}
				}
			}
		}
		p.Bag.mu.RUnlock()
	}

	if p.Storage != nil {
		p.Storage.mu.RLock()
		for _, it := range p.Storage.Slots {
			if it == nil || !it.IsWing() {
				continue
			}
			for _, gem := range it.InlaidGems {
				if gem.InstanceID > 0 && (gem.InstanceID == id || int32(gem.InstanceID) == int32(id)) {
					if protoID, desc, ok := formatInlaidFeatherDetail(gem); ok {
						p.Storage.mu.RUnlock()
						return protoID, desc, true
					}
				}
			}
		}
		p.Storage.mu.RUnlock()
	}
	return 0, "", false
}

// FormatItemDetailByInstanceID 按实例 ID 查找并格式化物品详情
func (p *Player) FormatItemDetailByInstanceID(id int64) (int32, string, bool) {
	return p.FormatItemDetailByInstanceIDForViewer(id, p.effectiveSectCode())
}

// FormatItemDetailByInstanceIDForViewer 按实例 ID 与查看者门派格式化物品详情
func (p *Player) FormatItemDetailByInstanceIDForViewer(id int64, viewerSect int8) (int32, string, bool) {
	protoID, desc, _, ok := p.FormatItemDetailSnapshotByInstanceID(id, viewerSect)
	return protoID, desc, ok
}

// FormatItemDetailByTemplateID 按模板 ID 查找并格式化物品详情
func (p *Player) FormatItemDetailByTemplateID(templateID int32) (int32, string, bool) {
	return p.FormatItemDetailByTemplateIDForViewer(templateID, p.effectiveSectCode())
}

// FormatItemDetailByTemplateIDForViewer 按模板 ID 与查看者门派格式化物品详情
func (p *Player) FormatItemDetailByTemplateIDForViewer(templateID int32, viewerSect int8) (int32, string, bool) {
	if p == nil || templateID == 0 {
		return 0, "", false
	}
	normalizedTarget := config.NormalizeConsumableTemplateID(templateID)

	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for _, it := range p.Equipment.Slots {
			if it != nil && config.NormalizeConsumableTemplateID(it.TemplateID) == normalizedTarget {
				protoID, desc := formatItemDetailSnapshot(it, viewerSect)
				p.Equipment.mu.RUnlock()
				return protoID, desc, true
			}
		}
		p.Equipment.mu.RUnlock()
	}

	if p.Bag != nil {
		p.Bag.mu.RLock()
		for _, it := range p.Bag.Slots {
			if it != nil && config.NormalizeConsumableTemplateID(it.TemplateID) == normalizedTarget {
				protoID, desc := formatItemDetailSnapshot(it, viewerSect)
				p.Bag.mu.RUnlock()
				return protoID, desc, true
			}
		}
		p.Bag.mu.RUnlock()
	}

	if p.MaterialBag != nil {
		p.MaterialBag.mu.RLock()
		for _, it := range p.MaterialBag.Slots {
			if it != nil && config.NormalizeConsumableTemplateID(it.TemplateID) == normalizedTarget {
				protoID, desc := formatItemDetailSnapshot(it, viewerSect)
				p.MaterialBag.mu.RUnlock()
				return protoID, desc, true
			}
		}
		p.MaterialBag.mu.RUnlock()
	}

	return 0, "", false
}

func buildItemFromEquippedInfo(info npc.EquippedItemInfo) *Item {
	instID := info.InstanceID
	if instID <= 0 {
		instID = NextItemInstanceID()
	}
	item := &Item{
		InstanceID:    instID,
		TemplateID:    info.TemplateID,
		Name:          info.Name,
		Type:          ItemTypeEquip,
		Slot:          EquipSlot(info.Slot),
		EnhanceLevel:  info.EnhanceLevel,
		IsIdentified:  false,
		Durability:    200,
		MaxDurability: 200,
		Stats: CombatStats{
			MaxHP:   info.Stats.MaxHP,
			MaxMP:   info.Stats.MaxMP,
			PhysAtk: info.Stats.PhysAtk,
			PhysDef: info.Stats.PhysDef,
			MagAtk:  info.Stats.MagAtk,
			MagDef:  info.Stats.MagDef,
			Speed:   info.Stats.Speed,
		},
	}

	if tpl, ok := config.GetEquipmentTemplate(info.TemplateID); ok && tpl != nil {
		item.SyncMetaFromTemplate()
		if item.Quality <= 0 {
			item.Quality = config.ParseQualityTier(tpl.Quality)
		}
		if tpl.MaxDurability > 0 {
			item.MaxDurability = tpl.MaxDurability
			item.Durability = tpl.MaxDurability
		}
	} else {
		item.Quality = config.QualityCommon
	}
	return item
}

// EquipGear 穿戴购买或获赠的装备，旧装备放回背包
func (p *Player) EquipGear(info npc.EquippedItemInfo) error {
	item := buildItemFromEquippedInfo(info)
	if err := p.ValidateEquipRequirements(item); err != nil {
		return err
	}

	oldItem := p.EquipItem(item)
	if oldItem != nil {
		_, _ = p.AddBagItem(oldItem)
	}
	return nil
}

// AddBagGear 将购买或获赠的装备放入背包
func (p *Player) AddBagGear(info npc.EquippedItemInfo) error {
	item := buildItemFromEquippedInfo(info)
	item.CalculateScore()
	_, err := p.AddBagItem(item)
	return err
}

// GetFirstGear 获取穿戴的首件装备信息
func (p *Player) GetFirstGear() (*npc.EquippedItemInfo, bool) {
	it, ok := p.GetFirstEquippedItem()
	if !ok || it == nil {
		return nil, false
	}
	stats := it.GetTotalStats()
	return &npc.EquippedItemInfo{
		InstanceID:   it.InstanceID,
		TemplateID:   it.TemplateID,
		Name:         it.Name,
		Slot:         int8(it.Slot),
		EnhanceLevel: it.EnhanceLevel,
		Score:        it.Score,
		Stats: npc.CombatStats{
			MaxHP:   stats.MaxHP,
			MaxMP:   stats.MaxMP,
			PhysAtk: stats.PhysAtk,
			PhysDef: stats.PhysDef,
			MagAtk:  stats.MagAtk,
			MagDef:  stats.MagDef,
			Speed:   stats.Speed,
		},
	}, true
}

// EnhanceGear 强化功能已关闭
func (p *Player) EnhanceGear() (*npc.EquippedItemInfo, error) {
	return nil, fmt.Errorf("装备追加与强化功能已关闭")
}
