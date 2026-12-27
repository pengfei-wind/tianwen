package player

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/fabao"
	"tw_wind/lib/npc"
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
	AppendStatKey      string              `json:"append_stat_key,omitempty"`
	AppendLevel        int8                `json:"append_level,omitempty"`
	FabaoAppendLevel   int16                     `json:"fabao_append_level,omitempty"`
	FabaoSkillID       int32                     `json:"fabao_skill_id,omitempty"`
	FabaoEffects       []fabao.EffectEntry       `json:"fabao_effects,omitempty"`
	FabaoRandomEffects []fabao.RandomEffectEntry `json:"fabao_random_effects,omitempty"`
	WingLayer          int8                // 羽翼在当前境界内的层数 (1..5)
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
	if item == nil || item.TemplateID == 0 {
		return
	}
	if item.syncFabaoFromTemplate() {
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
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
				return it, true, int16(EquipSlotTalisman), true
			}
		}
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
	if item.IsFabao() {
		return nil, item.SocketCount, fmt.Errorf("法宝开孔请前往法宝大师处操作")
	}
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

func appendBindDetailLine(desc string, isBind bool) string {
	if !isBind || desc == "" {
		return desc
	}
	if strings.HasSuffix(desc, "_*2绑定") || desc == "*2绑定" {
		return desc
	}
	return desc + "_*2绑定"
}

// formatItemDetailSnapshot 只读构建物品协议 ID 与详情文本
func formatItemDetailSnapshot(item *Item, viewerSect int8) (int32, string) {
	if item == nil {
		return 0, ""
	}
	protoID, desc := formatItemDetailBody(item, viewerSect)
	return protoID, appendBindDetailLine(desc, item.IsBind)
}

func formatItemDetailBody(item *Item, viewerSect int8) (int32, string) {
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
	if protoID, desc, ok := FormatFabaoItemDetail(item); ok {
		return protoID, desc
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

	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			if it != nil && (it.InstanceID == id || int32(it.InstanceID) == int32(id)) {
				protoID, desc := formatItemDetailSnapshot(it, viewerSect)
				return protoID, desc, 0, true
			}
		}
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

	if fabaoTpl, ok := fabao.GetTemplate(info.TemplateID); ok && fabaoTpl != nil {
		item.SyncMetaFromTemplate()
		return item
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

const (
	// FabaoEquipSlotCount 人物可同时佩戴的法宝栏位数量
	FabaoEquipSlotCount = fabao.EquipSlotCount
)

// FabaoSystem 人物三栏法宝装备与地图环绕展示状态
type FabaoSystem struct {
	Slots       [FabaoEquipSlotCount]*Item `json:"slots"`
	DisplaySlot int8                       `json:"display_slot"`
}

// EnsureFabao 确保角色法宝系统已初始化并对齐展示槽范围
func (p *Player) EnsureFabao() *FabaoSystem {
	if p == nil {
		return nil
	}
	if p.Fabao == nil {
		p.Fabao = &FabaoSystem{
			DisplaySlot: -1,
		}
	}
	if p.Fabao.DisplaySlot < -1 || int(p.Fabao.DisplaySlot) >= FabaoEquipSlotCount {
		p.Fabao.DisplaySlot = -1
	}
	return p.Fabao
}

// IsFabao 判断物品是否为法宝（Type 67 新法宝或旧版法宝槽位 15）
func (item *Item) IsFabao() bool {
	if item == nil {
		return false
	}
	return item.Slot == EquipSlotTalisman || fabao.IsTemplateID(item.TemplateID)
}

func (item *Item) syncFabaoFromTemplate() bool {
	if item == nil {
		return false
	}
	tpl, ok := fabao.GetTemplate(item.TemplateID)
	if !ok || tpl == nil {
		return false
	}
	item.Type = ItemTypeEquip
	item.Slot = EquipSlotTalisman
	if tpl.Name != "" && item.Name == "" {
		item.Name = tpl.Name
	}
	if item.Quality <= 0 {
		item.Quality = tpl.Quality
	}
	if item.RequiredLevel <= 0 {
		item.RequiredLevel = tpl.RequiredLevel
	}
	item.RequiredSect = 0
	if item.MaxDurability <= 0 {
		item.MaxDurability = 200
	}
	if item.Durability <= 0 || item.Durability > item.MaxDurability {
		item.Durability = item.MaxDurability
	}
	if _, okSkill := fabao.GetSkillSpec(item.FabaoSkillID); !okSkill {
		item.FabaoSkillID = tpl.DefaultSkillID
	}
	if len(item.FabaoEffects) == 0 && len(tpl.DefaultEffects) > 0 {
		copied := make([]fabao.EffectEntry, len(tpl.DefaultEffects))
		copy(copied, tpl.DefaultEffects)
		item.FabaoEffects = copied
	}
	if len(item.FabaoRandomEffects) == 0 {
		item.FabaoRandomEffects = fabao.RollRandomEffects()
	}
	base := fabao.ComputeBaseStats(tpl, item.RequiredLevel, item.Quality)
	item.Stats = CombatStats{
		MaxHP:          base.MaxHP,
		MaxHPPercent:   base.MaxHPPercent,
		Speed:          base.Speed,
		PhysPenetrate:  base.PhysPenetrate,
		MagPenetrate:   base.MagPenetrate,
		DefenseEnhance: base.DefenseEnhance,
		MagDefEnhance:  base.MagDefEnhance,
		PhysCrit:       base.PhysCrit,
		MagCrit:        base.MagCrit,
	}
	item.IsIdentified = false
	item.Qualifications = nil
	return true
}

// FabaoProtoID 返回用于客户端图标与地图环绕协议的 Type 67 编号
func (item *Item) FabaoProtoID() int32 {
	if item == nil {
		return 0
	}
	if tpl, ok := fabao.GetTemplate(item.TemplateID); ok && tpl != nil {
		q := item.Quality
		if q <= 0 {
			q = tpl.Quality
		}
		return fabao.ClientProtoID(tpl.KindIndex, q, tpl.IconFrame)
	}
	return item.TemplateID
}

// FabaoFloatingSpriteID 返回法宝对应的地图环绕动画资源号
func (item *Item) FabaoFloatingSpriteID() int32 {
	if item == nil {
		return 0
	}
	return fabao.FloatingSpriteID(item.TemplateID)
}

// FormatFabaoItemDetail 生成法宝原生详情文本（OpCode 1032）
func FormatFabaoItemDetail(item *Item) (int32, string, bool) {
	if item == nil {
		return 0, "", false
	}
	tpl, ok := fabao.GetTemplate(item.TemplateID)
	if !ok || tpl == nil {
		return 0, "", false
	}
	q := item.Quality
	if q <= 0 {
		q = tpl.Quality
	}
	reqLvl := item.RequiredLevel
	if reqLvl <= 0 {
		reqLvl = tpl.RequiredLevel
	}
	skillID := item.FabaoSkillID
	if skillID <= 0 {
		skillID = tpl.DefaultSkillID
	}
	effects := item.FabaoEffects
	if len(effects) == 0 && len(tpl.DefaultEffects) > 0 {
		effects = tpl.DefaultEffects
	}
	protoID := fabao.ClientProtoID(tpl.KindIndex, q, tpl.IconFrame)
	desc := fabao.FormatDetailDescription(tpl, reqLvl, q, item.SocketCount, item.BuildSocketEntries(), item.FabaoAppendLevel, skillID, effects, item.FabaoRandomEffects...)
	return protoID, desc, true
}

// FindFabaoItemByInstanceID 在三栏已佩戴法宝与随身背包中查找指定法宝实例
func (p *Player) FindFabaoItemByInstanceID(instanceID int64) (item *Item, equippedSlot int, bagSlot int16, found bool) {
	if p == nil || instanceID == 0 {
		return nil, -1, 0, false
	}
	fb := p.EnsureFabao()
	for idx, it := range fb.Slots {
		if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
			return it, idx, 0, true
		}
	}
	if p.Bag != nil {
		p.Bag.mu.RLock()
		for slot, it := range p.Bag.Slots {
			if it != nil && it.IsFabao() && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
				p.Bag.mu.RUnlock()
				return it, -1, slot, true
			}
		}
		p.Bag.mu.RUnlock()
	}
	return nil, -1, 0, false
}

func countOtherEquippedFabaoKind(fb *FabaoSystem, excludeSlot int, kind int8) int {
	if fb == nil || kind <= 0 {
		return 0
	}
	count := 0
	for i := 0; i < FabaoEquipSlotCount; i++ {
		if i == excludeSlot {
			continue
		}
		it := fb.Slots[i]
		if it != nil && fabao.TemplateKindIndex(it.TemplateID) == kind {
			count++
		}
	}
	return count
}

// EquipFabaoToSlot 将随身背包中的法宝佩戴至指定栏位（0..2），原栏位已有法宝则互换回原背包格
func (p *Player) EquipFabaoToSlot(instanceID int64, slotIdx int) (equipped *Item, swapped *Item, bagGrid int16, err error) {
	if p == nil || p.Bag == nil {
		return nil, nil, 0, fmt.Errorf("角色背包尚未就绪")
	}
	if slotIdx < 0 || slotIdx >= FabaoEquipSlotCount {
		return nil, nil, 0, fmt.Errorf("无效的法宝栏位")
	}

	p.Bag.mu.Lock()
	var foundSlot int16
	var candidate *Item
	for s, it := range p.Bag.Slots {
		if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
			foundSlot = s
			candidate = it
			break
		}
	}
	if candidate == nil {
		p.Bag.mu.Unlock()
		return nil, nil, 0, fmt.Errorf("未在背包中找到该法宝")
	}
	if !candidate.IsFabao() {
		p.Bag.mu.Unlock()
		return nil, nil, 0, fmt.Errorf("【%s】不是可佩戴的法宝", candidate.Name)
	}
	candidate.SyncMetaFromTemplate()
	reqLevel := candidate.EffectiveRequiredLevel()
	if int16(p.Level) < reqLevel {
		p.Bag.mu.Unlock()
		return nil, nil, 0, fmt.Errorf("佩戴【%s】需要达到 %d 级", candidate.Name, reqLevel)
	}

	fb := p.EnsureFabao()
	candKind := fabao.TemplateKindIndex(candidate.TemplateID)
	if candKind > 0 && countOtherEquippedFabaoKind(fb, slotIdx, candKind) >= fabao.MaxSameKindEquipped {
		p.Bag.mu.Unlock()
		return nil, nil, 0, fmt.Errorf("同种类法宝最多只能同时佩戴%d件", fabao.MaxSameKindEquipped)
	}
	swapped = fb.Slots[slotIdx]
	fb.Slots[slotIdx] = candidate
	if swapped != nil {
		p.Bag.Slots[foundSlot] = swapped
	} else {
		delete(p.Bag.Slots, foundSlot)
	}
	p.Bag.mu.Unlock()

	p.RecalculateStats()
	return candidate, swapped, foundSlot, nil
}

// UnequipFabaoSlot 将指定栏位（0..2）的法宝卸下至随身背包
func (p *Player) UnequipFabaoSlot(slotIdx int) (unequipped *Item, bagGrid int16, hidDisplay bool, err error) {
	if p == nil || p.Bag == nil {
		return nil, 0, false, fmt.Errorf("角色背包尚未就绪")
	}
	if slotIdx < 0 || slotIdx >= FabaoEquipSlotCount {
		return nil, 0, false, fmt.Errorf("无效的法宝栏位")
	}

	fb := p.EnsureFabao()
	target := fb.Slots[slotIdx]
	if target == nil {
		return nil, 0, false, fmt.Errorf("该法宝栏位为空")
	}

	p.Bag.mu.Lock()
	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}
	freeSlot := int16(0)
	for i := int16(1); i <= capacity; i++ {
		if _, exists := p.Bag.Slots[i]; !exists {
			freeSlot = i
			break
		}
	}
	if freeSlot == 0 {
		p.Bag.mu.Unlock()
		return nil, 0, false, fmt.Errorf("随身背包已满，无法卸下法宝")
	}
	p.Bag.Slots[freeSlot] = target
	fb.Slots[slotIdx] = nil
	if int(fb.DisplaySlot) == slotIdx {
		fb.DisplaySlot = -1
		hidDisplay = true
	}
	p.Bag.mu.Unlock()

	p.RecalculateStats()
	return target, freeSlot, hidDisplay, nil
}

// SetFabaoDisplaySlot 设置地图环绕展示的法宝栏位（-1 表示隐藏）
func (p *Player) SetFabaoDisplaySlot(slotIdx int) (*Item, bool, error) {
	if p == nil {
		return nil, false, fmt.Errorf("角色未就绪")
	}
	fb := p.EnsureFabao()
	if slotIdx < 0 {
		fb.DisplaySlot = -1
		return nil, false, nil
	}
	if slotIdx >= FabaoEquipSlotCount {
		return nil, false, fmt.Errorf("无效的法宝栏位")
	}
	item := fb.Slots[slotIdx]
	if item == nil {
		return nil, false, fmt.Errorf("该法宝栏位尚未佩戴法宝")
	}
	fb.DisplaySlot = int8(slotIdx)
	return item, true, nil
}

// DisplayedFabao 返回当前处于环绕展示状态的法宝及其栏位索引
func (p *Player) DisplayedFabao() (*Item, int8) {
	if p == nil || p.Fabao == nil {
		return nil, -1
	}
	slot := p.Fabao.DisplaySlot
	if slot < 0 || int(slot) >= FabaoEquipSlotCount {
		return nil, -1
	}
	it := p.Fabao.Slots[slot]
	if it == nil {
		return nil, -1
	}
	return it, slot
}

// CollectEquippedFabaoSkills 收集当前三栏佩戴法宝（兼容旧槽位 15）对应的祭宝特技，同名特技按件分配独立编号
func (p *Player) CollectEquippedFabaoSkills() []fabao.SkillSpec {
	if p == nil {
		return nil
	}
	seenItem := make(map[int64]bool, FabaoEquipSlotCount+1)
	occByBase := make(map[int32]int)
	var out []fabao.SkillSpec
	addItem := func(it *Item) {
		if it == nil || !it.IsFabao() {
			return
		}
		if it.InstanceID > 0 {
			if seenItem[it.InstanceID] {
				return
			}
			seenItem[it.InstanceID] = true
		}
		skillID := it.FabaoSkillID
		if skillID <= 0 {
			if tpl, ok := fabao.GetTemplate(it.TemplateID); ok && tpl != nil {
				skillID = tpl.DefaultSkillID
			}
		}
		baseID, _, ok := fabao.BaseSkillID(skillID)
		if !ok {
			return
		}
		occ := occByBase[baseID]
		if occ >= config.FabaoMaxEquipSlots {
			return
		}
		slotSkillID := fabao.SkillIDForOccurrence(baseID, occ)
		if spec, ok := fabao.GetSkillSpec(slotSkillID); ok {
			occByBase[baseID] = occ + 1
			out = append(out, spec)
		}
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			addItem(it)
		}
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		addItem(p.Equipment.Slots[int16(EquipSlotTalisman)])
		p.Equipment.mu.RUnlock()
	}
	return out
}

// HasEquippedFabaoSkill 判断玩家当前是否已佩戴提供指定祭宝特技编号的法宝
func (p *Player) HasEquippedFabaoSkill(skillID int32) bool {
	if p == nil || skillID <= 0 {
		return false
	}
	for _, spec := range p.CollectEquippedFabaoSkills() {
		if spec.SkillID == skillID {
			return true
		}
	}
	return false
}

// CountEquippedFabaoSkillUses 统计角色已佩戴法宝中提供指定祭宝特技（按基础编号归类）的数量
func (p *Player) CountEquippedFabaoSkillUses(skillID int32) int32 {
	if p == nil || skillID <= 0 {
		return 0
	}
	targetBase, _, ok := fabao.BaseSkillID(skillID)
	if !ok {
		return 0
	}
	seen := make(map[int64]bool, FabaoEquipSlotCount+1)
	var count int32
	check := func(it *Item) {
		if it == nil || !it.IsFabao() {
			return
		}
		if it.InstanceID > 0 {
			if seen[it.InstanceID] {
				return
			}
			seen[it.InstanceID] = true
		}
		effSkillID := it.FabaoSkillID
		if effSkillID <= 0 {
			if tpl, ok := fabao.GetTemplate(it.TemplateID); ok && tpl != nil {
				effSkillID = tpl.DefaultSkillID
			}
		}
		if effBase, _, ok := fabao.BaseSkillID(effSkillID); ok && effBase == targetBase {
			count++
		}
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			check(it)
		}
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		check(p.Equipment.Slots[int16(EquipSlotTalisman)])
		p.Equipment.mu.RUnlock()
	}
	return count
}

// ComputeFabaoItemCombatStats 计算单件法宝提供的基础、镶嵌宝石与追加战斗属性
func ComputeFabaoItemCombatStats(item *Item) CombatStats {
	if item == nil {
		return CombatStats{}
	}
	var total CombatStats
	total.Add(item.Stats)
	for _, gem := range item.InlaidGems {
		total.Add(gem.Bonus)
	}
	if item.FabaoAppendLevel > 0 {
		if tpl, ok := fabao.GetTemplate(item.TemplateID); ok && tpl != nil {
			ap := fabao.ComputeAppendStats(tpl, item.FabaoAppendLevel)
			total.MaxHPPercent += ap.MaxHPPercent
			total.PhysDamageBonus += ap.PhysDamageBonus
			total.MagDamageBonus += ap.MagDamageBonus
			total.DamageBonus += ap.DamageBonus
			total.PhysPenetrate += ap.PhysPenetrate
			total.MagPenetrate += ap.MagPenetrate
			total.PhysDamageReduce += ap.PhysDamageReduce
			total.MagDamageReduce += ap.MagDamageReduce
			total.DefenseEnhance += ap.DefenseEnhance
			total.MagDefEnhance += ap.MagDefEnhance
			total.PhysCrit += ap.PhysCrit
			total.MagCrit += ap.MagCrit
		}
	}
	return total
}

// ComputeFabaoBonusStats 汇总角色三栏已佩戴法宝的总属性加成（按实例去重，避免与装备栏 15 重复）
func ComputeFabaoBonusStats(p *Player) CombatStats {
	if p == nil || p.Fabao == nil {
		return CombatStats{}
	}
	seen := make(map[int64]bool, FabaoEquipSlotCount)
	if p.Equipment != nil {
		if eq := p.Equipment.Slots[int16(EquipSlotTalisman)]; eq != nil && eq.InstanceID > 0 {
			seen[eq.InstanceID] = true
		}
	}
	var total CombatStats
	for _, it := range p.Fabao.Slots {
		if it == nil {
			continue
		}
		if it.InstanceID > 0 && seen[it.InstanceID] {
			continue
		}
		if it.InstanceID > 0 {
			seen[it.InstanceID] = true
		}
		total.Add(ComputeFabaoItemCombatStats(it))
	}
	return total
}

// FabaoSectCombatModifiers 计算角色佩戴法宝对指定敌方门派的增伤与免伤万分比
func (p *Player) FabaoSectCombatModifiers(enemySect int8) (dmgBonusBP int16, dmgReduceBP int16) {
	if p == nil || enemySect <= 0 {
		return 0, 0
	}
	seen := make(map[int64]bool, FabaoEquipSlotCount+1)
	collect := func(it *Item) {
		if it == nil || !it.IsFabao() {
			return
		}
		if it.InstanceID > 0 && seen[it.InstanceID] {
			return
		}
		if it.InstanceID > 0 {
			seen[it.InstanceID] = true
		}
		for _, eff := range it.FabaoEffects {
			if eff.TargetSect != enemySect || eff.ValueBP <= 0 {
				continue
			}
			switch eff.Kind {
			case fabao.EffectKindSectDamageBonus:
				dmgBonusBP += eff.ValueBP
			case fabao.EffectKindSectDamageReduce:
				dmgReduceBP += eff.ValueBP
			}
		}
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			collect(it)
		}
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		collect(p.Equipment.Slots[int16(EquipSlotTalisman)])
		p.Equipment.mu.RUnlock()
	}
	return dmgBonusBP, dmgReduceBP
}

func applyFabaoSectModifiers(attacker *config.BattleStats, atkPlayer *Player, atkFabaoActive bool, defender *config.BattleStats, defPlayer *Player, defFabaoActive bool) {
	if attacker == nil || defender == nil || atkPlayer == nil || defPlayer == nil {
		return
	}
	if atkFabaoActive {
		if dmgBonusBP, _ := atkPlayer.FabaoSectCombatModifiers(defPlayer.SectCode); dmgBonusBP > 0 {
			defender.IncomingDamageBonus += float64(dmgBonusBP) / 10000.0
		}
	}
	if defFabaoActive {
		if _, dmgReduceBP := defPlayer.FabaoSectCombatModifiers(atkPlayer.SectCode); dmgReduceBP > 0 {
			defender.DefenseBonus += float64(dmgReduceBP) / 10000.0
		}
	}
}

// FabaoPetCombatModifiers 计算角色佩戴法宝对宠物的增伤与受宠物伤害降低万分比
func (p *Player) FabaoPetCombatModifiers() (dmgBonusBP int16, dmgReduceBP int16) {
	if p == nil {
		return 0, 0
	}
	seen := make(map[int64]bool, FabaoEquipSlotCount+1)
	collect := func(it *Item) {
		if it == nil || !it.IsFabao() {
			return
		}
		if it.InstanceID > 0 && seen[it.InstanceID] {
			return
		}
		if it.InstanceID > 0 {
			seen[it.InstanceID] = true
		}
		for _, eff := range it.FabaoEffects {
			if eff.ValueBP <= 0 {
				continue
			}
			switch eff.Kind {
			case fabao.EffectKindPetDamageBonus:
				dmgBonusBP += eff.ValueBP
			case fabao.EffectKindPetDamageReduce:
				dmgReduceBP += eff.ValueBP
			}
		}
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			collect(it)
		}
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		collect(p.Equipment.Slots[int16(EquipSlotTalisman)])
		p.Equipment.mu.RUnlock()
	}
	return dmgBonusBP, dmgReduceBP
}

func applyFabaoAttackPetModifiers(defender *config.BattleStats, atkPlayer *Player, atkFabaoActive bool) {
	if defender == nil || atkPlayer == nil || !atkFabaoActive {
		return
	}
	if dmgBonusBP, _ := atkPlayer.FabaoPetCombatModifiers(); dmgBonusBP > 0 {
		defender.IncomingDamageBonus += float64(dmgBonusBP) / 10000.0
	}
}

func applyFabaoDefendPetModifiers(defender *config.BattleStats, defPlayer *Player, defFabaoActive bool) {
	if defender == nil || defPlayer == nil || !defFabaoActive {
		return
	}
	if _, dmgReduceBP := defPlayer.FabaoPetCombatModifiers(); dmgReduceBP > 0 {
		defender.DefenseBonus += float64(dmgReduceBP) / 10000.0
	}
}

// FabaoRandomAttackModifierBP 汇总已佩戴法宝对指定类型与站位目标的随机特效增伤万分比
func (p *Player) FabaoRandomAttackModifierBP(isMagical, targetIsPlayer, targetIsBackRow bool) int16 {
	if p == nil {
		return 0
	}
	seen := make(map[int64]bool, FabaoEquipSlotCount+1)
	var bonusBP int16
	collect := func(it *Item) {
		if it == nil || !it.IsFabao() {
			return
		}
		if it.InstanceID > 0 && seen[it.InstanceID] {
			return
		}
		if it.InstanceID > 0 {
			seen[it.InstanceID] = true
		}
		for _, eff := range it.FabaoRandomEffects {
			if eff.ValueBP <= 0 {
				continue
			}
			switch eff.Kind {
			case fabao.RandomEffectPhysVsPlayerBonus:
				if !isMagical && targetIsPlayer {
					bonusBP += eff.ValueBP
				}
			case fabao.RandomEffectMagVsPlayerBonus:
				if isMagical && targetIsPlayer {
					bonusBP += eff.ValueBP
				}
			case fabao.RandomEffectPhysVsFrontBonus:
				if !isMagical && !targetIsBackRow {
					bonusBP += eff.ValueBP
				}
			case fabao.RandomEffectMagVsFrontBonus:
				if isMagical && !targetIsBackRow {
					bonusBP += eff.ValueBP
				}
			case fabao.RandomEffectPhysVsBackBonus:
				if !isMagical && targetIsBackRow {
					bonusBP += eff.ValueBP
				}
			case fabao.RandomEffectMagVsBackBonus:
				if isMagical && targetIsBackRow {
					bonusBP += eff.ValueBP
				}
			}
		}
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			collect(it)
		}
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		collect(p.Equipment.Slots[int16(EquipSlotTalisman)])
		p.Equipment.mu.RUnlock()
	}
	return bonusBP
}

// FabaoRandomDefendModifierBP 汇总已佩戴法宝承受指定来源与站位攻击时的随机特效免伤万分比
func (p *Player) FabaoRandomDefendModifierBP(isMagical, attackerIsPlayer, attackerIsBackRow bool) int16 {
	if p == nil {
		return 0
	}
	seen := make(map[int64]bool, FabaoEquipSlotCount+1)
	var reduceBP int16
	collect := func(it *Item) {
		if it == nil || !it.IsFabao() {
			return
		}
		if it.InstanceID > 0 && seen[it.InstanceID] {
			return
		}
		if it.InstanceID > 0 {
			seen[it.InstanceID] = true
		}
		for _, eff := range it.FabaoRandomEffects {
			if eff.ValueBP <= 0 {
				continue
			}
			switch eff.Kind {
			case fabao.RandomEffectPhysVsPlayerReduce:
				if !isMagical && attackerIsPlayer {
					reduceBP += eff.ValueBP
				}
			case fabao.RandomEffectMagVsPlayerReduce:
				if isMagical && attackerIsPlayer {
					reduceBP += eff.ValueBP
				}
			case fabao.RandomEffectVsFrontReduce:
				if !attackerIsBackRow {
					reduceBP += eff.ValueBP
				}
			case fabao.RandomEffectVsBackReduce:
				if attackerIsBackRow {
					reduceBP += eff.ValueBP
				}
			}
		}
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			collect(it)
		}
	}
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		collect(p.Equipment.Slots[int16(EquipSlotTalisman)])
		p.Equipment.mu.RUnlock()
	}
	return reduceBP
}

func applyFabaoRandomAttackModifiers(defender *config.BattleStats, atkPlayer *Player, isMagical, targetIsPlayer, targetIsBackRow bool) {
	if defender == nil || atkPlayer == nil {
		return
	}
	if bonusBP := atkPlayer.FabaoRandomAttackModifierBP(isMagical, targetIsPlayer, targetIsBackRow); bonusBP > 0 {
		defender.IncomingDamageBonus += float64(bonusBP) / 10000.0
	}
}

func applyFabaoRandomDefendModifiers(defender *config.BattleStats, defPlayer *Player, isMagical, attackerIsPlayer, attackerIsBackRow bool) {
	if defender == nil || defPlayer == nil {
		return
	}
	if reduceBP := defPlayer.FabaoRandomDefendModifierBP(isMagical, attackerIsPlayer, attackerIsBackRow); reduceBP > 0 {
		defender.DefenseBonus += float64(reduceBP) / 10000.0
	}
}

// ListBagFabaoItems 按背包格位顺序收集随身背包内的所有法宝
func (p *Player) ListBagFabaoItems() []*Item {
	if p == nil || p.Bag == nil {
		return nil
	}
	p.Bag.mu.RLock()
	defer p.Bag.mu.RUnlock()
	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}
	var out []*Item
	for slot := int16(1); slot <= capacity; slot++ {
		if it := p.Bag.Slots[slot]; it != nil && it.IsFabao() {
			out = append(out, it)
		}
	}
	for slot, it := range p.Bag.Slots {
		if slot > capacity && it != nil && it.IsFabao() {
			out = append(out, it)
		}
	}
	return out
}

// DrillFabaoSocket 为指定法宝开启一个新凹槽（上限 6 孔）
func (p *Player) DrillFabaoSocket(instanceID int64) (*Item, int8, bool, error) {
	item, eqSlot, _, found := p.FindFabaoItemByInstanceID(instanceID)
	if !found || item == nil {
		return nil, 0, false, fmt.Errorf("未找到指定法宝")
	}
	item.SyncMetaFromTemplate()
	if item.SocketCount >= config.MaxEquipmentSockets {
		return item, item.SocketCount, eqSlot >= 0, fmt.Errorf("【%s】已开启全部 %d 个凹槽", item.Name, config.MaxEquipmentSockets)
	}
	item.SocketCount++
	item.CalculateScore()
	if eqSlot >= 0 {
		p.RecalculateStats()
	}
	return item, item.SocketCount, eqSlot >= 0, nil
}

// InlayFabaoGem 将随身背包中的灵石镶嵌到指定法宝的首个空凹槽
func (p *Player) InlayFabaoGem(fabaoID int64, gemID int64) (*Item, int8, *config.GemTemplate, bool, int64, bool, error) {
	item, eqSlot, _, found := p.FindFabaoItemByInstanceID(fabaoID)
	if !found || item == nil {
		return nil, 0, nil, false, 0, false, fmt.Errorf("未找到指定法宝")
	}
	slotIdx, gemTpl, removed, removedID, err := p.inlayGemOnItem(item, gemID, 0)
	if err != nil {
		return item, slotIdx, gemTpl, removed, removedID, eqSlot >= 0, err
	}
	if eqSlot >= 0 {
		p.RecalculateStats()
	}
	return item, slotIdx, gemTpl, removed, removedID, eqSlot >= 0, nil
}

// ExtractFabaoGem 摘除指定法宝最后一个已镶嵌的灵石并放回随身背包
func (p *Player) ExtractFabaoGem(fabaoID int64) (*Item, int8, *config.GemTemplate, bool, error) {
	if p == nil || p.Bag == nil {
		return nil, 0, nil, false, fmt.Errorf("角色背包系统未就绪")
	}
	item, eqSlot, _, found := p.FindFabaoItemByInstanceID(fabaoID)
	if !found || item == nil {
		return nil, 0, nil, false, fmt.Errorf("未找到指定法宝")
	}
	item.SyncMetaFromTemplate()
	normalizeItemLegacyGems(item)
	if len(item.InlaidGems) == 0 {
		return item, 0, nil, eqSlot >= 0, fmt.Errorf("【%s】尚未镶嵌灵石", item.Name)
	}

	targetIdx := len(item.InlaidGems) - 1
	removed := item.InlaidGems[targetIdx]
	slotIdx := removed.SlotIndex
	if slotIdx <= 0 {
		slotIdx = int8(targetIdx + 1)
	}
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
		return item, slotIdx, tpl, eqSlot >= 0, fmt.Errorf("随身背包已满，无法取回灵石")
	}

	item.InlaidGems = append(item.InlaidGems[:targetIdx], item.InlaidGems[targetIdx+1:]...)
	item.CalculateScore()
	if eqSlot >= 0 {
		p.RecalculateStats()
	}
	return item, slotIdx, tpl, eqSlot >= 0, nil
}

// FabaoAppendResult 描述一次法宝追加的消耗与结果
type FabaoAppendResult struct {
	Item          *Item
	IsEquipped    bool
	OldLevel      int16
	NewLevel      int16
	Dropped       int16
	Succeeded     bool
	Protected     bool
	FireTier      int8
	FireName      string
	FireConsumed  int32
	CoinCost      int64
	RemovedMatIDs []int64
	UpdatedMats   []ConsumableSlotSync
}

// FabaoCraftResult 描述一次法宝制造的结果与材料扣减明细
type FabaoCraftResult struct {
	Item          *Item
	BagGridSlot   int16
	SandTier      int8
	SandName      string
	SandCount     int32
	PolishCount   int32
	RemovedMatIDs []int64
	UpdatedMats   []ConsumableSlotSync
}

// CountBagTemplate 统计随身背包中指定非装备模板物品的总数量（含绑定与非绑定）
func (p *Player) CountBagTemplate(templateID int32) int32 {
	if p == nil || p.Bag == nil || templateID == 0 {
		return 0
	}
	p.Bag.mu.RLock()
	defer p.Bag.mu.RUnlock()
	var total int32
	for _, it := range p.Bag.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.Count <= 0 {
			continue
		}
		if it.TemplateID == templateID {
			total += it.Count
		}
	}
	return total
}

// ConsumeBagTemplate 从随身背包扣减指定数量的模板道具（优先扣非绑定，再扣绑定）
func (p *Player) ConsumeBagTemplate(templateID int32, count int32) (removedIDs []int64, updated []ConsumableSlotSync, usedBind bool, err error) {
	if p == nil || p.Bag == nil {
		return nil, nil, false, fmt.Errorf("随身背包尚未就绪")
	}
	if count <= 0 {
		return nil, nil, false, fmt.Errorf("消耗数量必须大于 0")
	}

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	type slotItem struct {
		slot int16
		item *Item
	}
	var unboundSlots []slotItem
	var boundSlots []slotItem
	var totalAvail int64

	for slot, it := range p.Bag.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.Count <= 0 {
			continue
		}
		if it.TemplateID != templateID {
			continue
		}
		totalAvail += int64(it.Count)
		if it.IsBind {
			boundSlots = append(boundSlots, slotItem{slot: slot, item: it})
		} else {
			unboundSlots = append(unboundSlots, slotItem{slot: slot, item: it})
		}
	}

	if totalAvail < int64(count) {
		name := "所需材料"
		if sp, ok := fabao.GetMaterialSpec(templateID); ok && sp != nil {
			name = sp.Name
		}
		return nil, nil, false, fmt.Errorf("%s不足（需要 %d，当前仅有 %d）", name, count, totalAvail)
	}

	sort.Slice(unboundSlots, func(i, j int) bool { return unboundSlots[i].slot < unboundSlots[j].slot })
	sort.Slice(boundSlots, func(i, j int) bool { return boundSlots[i].slot < boundSlots[j].slot })

	ordered := make([]slotItem, 0, len(unboundSlots)+len(boundSlots))
	ordered = append(ordered, unboundSlots...)
	ordered = append(ordered, boundSlots...)

	remain := count
	for _, entry := range ordered {
		if remain <= 0 {
			break
		}
		it := entry.item
		if it == nil || it.Count <= 0 {
			continue
		}
		take := it.Count
		if take > remain {
			take = remain
		}
		if it.IsBind {
			usedBind = true
		}
		it.Count -= take
		remain -= take
		if it.Count > 0 {
			updated = append(updated, ConsumableSlotSync{
				Item:     it,
				GridSlot: entry.slot - 1,
			})
		} else {
			delete(p.Bag.Slots, entry.slot)
			removedIDs = append(removedIDs, it.InstanceID)
		}
	}

	return removedIDs, updated, usedBind, nil
}

// FabaoUpgradeResult 描述一次法宝升级的消耗与结果
type FabaoUpgradeResult struct {
	Item            *Item
	IsEquipped      bool
	BagGridSlot     int16
	OldTier         int
	NewTier         int
	OldLevel       int16
	NewLevel       int16
	PolishConsumed int32
	RemovedMatIDs  []int64
	UpdatedMats    []ConsumableSlotSync
}

// FabaoQualityUpgradeResult 描述一次法宝升品的消耗与结果
type FabaoQualityUpgradeResult struct {
	Item          *Item
	IsEquipped    bool
	BagGridSlot   int16
	OldQuality    int8
	NewQuality    int8
	SandName      string
	RemovedMatIDs []int64
	UpdatedMats   []ConsumableSlotSync
}

// CraftFabao 在法宝大师处消耗 1 个一等法宝砂和 50 个法宝打磨石制造最低等级（23 级）良品法宝
func (p *Player) CraftFabao(fabaoTemplateID int32) (*FabaoCraftResult, error) {
	if p == nil || p.Bag == nil {
		return nil, fmt.Errorf("角色背包尚未就绪")
	}
	tpl, okTpl := fabao.GetTemplate(fabaoTemplateID)
	if !okTpl || tpl == nil {
		return nil, fmt.Errorf("未找到目标法宝配方")
	}
	sandSpec, okSand := fabao.GetSandSpecByTier(1)
	if !okSand || sandSpec == nil {
		return nil, fmt.Errorf("缺少一等法宝砂配置")
	}

	if canFit, _, _, _ := p.CheckBagCapacityForPurchase(tpl.TemplateID, true, 1); !canFit {
		return nil, fmt.Errorf("随身背包空间不足，请先清理空位后再制造法宝")
	}

	ownedSand := p.CountBagTemplate(sandSpec.TemplateID)
	if ownedSand < fabao.CraftSandCost {
		return nil, fmt.Errorf("材料不足：制造法宝需要 %s x%d（当前拥有 %d）", sandSpec.Name, fabao.CraftSandCost, ownedSand)
	}
	ownedPolish := p.CountBagTemplate(fabao.PolishStoneID)
	if ownedPolish < fabao.CraftPolishStoneCost {
		return nil, fmt.Errorf("材料不足：制造法宝需要 法宝打磨石 x%d（当前拥有 %d）", fabao.CraftPolishStoneCost, ownedPolish)
	}

	rmSand, updSand, bindSand, err := p.ConsumeBagTemplate(sandSpec.TemplateID, fabao.CraftSandCost)
	if err != nil {
		return nil, err
	}
	rmPolish, updPolish, bindPolish, err := p.ConsumeBagTemplate(fabao.PolishStoneID, fabao.CraftPolishStoneCost)
	if err != nil {
		_, _ = p.AddBagStackWithBind(sandSpec.TemplateID, sandSpec.Name, fabao.CraftSandCost, bindSand)
		return nil, err
	}

	crafted := &Item{
		InstanceID:    NextItemInstanceID(),
		TemplateID:    fabao.ClientProtoID(tpl.KindIndex, config.QualityGood, tpl.IconFrame),
		Name:          tpl.Name,
		Type:          ItemTypeEquip,
		Slot:          EquipSlotTalisman,
		RequiredLevel: fabao.MinLevel,
		Quality:       config.QualityGood,
		Count:         1,
		MaxStack:      1,
		IsBind:        bindSand || bindPolish,
		Durability:    200,
		MaxDurability: 200,
	}
	crafted.SyncMetaFromTemplate()
	crafted.CalculateScore()

	bagSlot, addErr := p.AddBagItem(crafted)
	if addErr != nil {
		_, _ = p.AddBagStackWithBind(sandSpec.TemplateID, sandSpec.Name, fabao.CraftSandCost, bindSand)
		_, _ = p.AddBagStackWithBind(fabao.PolishStoneID, "法宝打磨石", fabao.CraftPolishStoneCost, bindPolish)
		return nil, addErr
	}

	removedIDs := append(rmSand, rmPolish...)
	updatedMats := append(updSand, updPolish...)
	return &FabaoCraftResult{
		Item:          crafted,
		BagGridSlot:   bagSlot - 1,
		SandTier:      1,
		SandName:      sandSpec.Name,
		SandCount:     fabao.CraftSandCost,
		PolishCount:   fabao.CraftPolishStoneCost,
		RemovedMatIDs: removedIDs,
		UpdatedMats:   updatedMats,
	}, nil
}

// UpgradeFabaoLevel 消耗法宝打磨石将法宝升级至下一阶等级（最高 25 阶 120 级）
func (p *Player) UpgradeFabaoLevel(instanceID int64) (*FabaoUpgradeResult, error) {
	if p == nil || p.Bag == nil {
		return nil, fmt.Errorf("角色背包尚未就绪")
	}
	item, eqSlot, bagSlot, found := p.FindFabaoItemByInstanceID(instanceID)
	if !found || item == nil {
		return nil, fmt.Errorf("未找到指定法宝")
	}
	item.SyncMetaFromTemplate()

	oldLevel := item.RequiredLevel
	curTier, nextTier, nextLevel, polishCost, ok := fabao.UpgradeCost(oldLevel)
	if !ok {
		return nil, fmt.Errorf("【%s】已达最高阶，无法继续升级", item.Name)
	}
	if eqSlot >= 0 && int16(p.Level) < nextLevel {
		return nil, fmt.Errorf("已佩戴法宝升级后需 %d 级穿戴，当前角色等级不足，请先提升等级或卸下后再升级", nextLevel)
	}

	ownedPolish := p.CountBagTemplate(fabao.PolishStoneID)
	if ownedPolish < polishCost {
		return nil, fmt.Errorf("材料不足：法宝升级需要 法宝打磨石 x%d（当前拥有 %d）", polishCost, ownedPolish)
	}

	removedIDs, updatedMats, usedBind, err := p.ConsumeBagTemplate(fabao.PolishStoneID, polishCost)
	if err != nil {
		return nil, err
	}

	item.RequiredLevel = nextLevel
	if usedBind {
		item.IsBind = true
	}
	item.SyncMetaFromTemplate()
	item.CalculateScore()
	if eqSlot >= 0 {
		p.RecalculateStats()
	}

	var gridSlot int16 = -1
	if bagSlot > 0 {
		gridSlot = bagSlot - 1
	}
	return &FabaoUpgradeResult{
		Item:           item,
		IsEquipped:     eqSlot >= 0,
		BagGridSlot:    gridSlot,
		OldTier:        curTier,
		NewTier:        nextTier,
		OldLevel:       oldLevel,
		NewLevel:       nextLevel,
		PolishConsumed: polishCost,
		RemovedMatIDs:  removedIDs,
		UpdatedMats:    updatedMats,
	}, nil
}

// UpgradeFabaoQuality 消耗 1 个对应等阶法宝砂提升法宝品质（良品→上品→精品→仙品）
func (p *Player) UpgradeFabaoQuality(instanceID int64) (*FabaoQualityUpgradeResult, error) {
	if p == nil || p.Bag == nil {
		return nil, fmt.Errorf("角色背包尚未就绪")
	}
	item, eqSlot, bagSlot, found := p.FindFabaoItemByInstanceID(instanceID)
	if !found || item == nil {
		return nil, fmt.Errorf("未找到指定法宝")
	}
	item.SyncMetaFromTemplate()
	tpl, okTpl := fabao.GetTemplate(item.TemplateID)
	if !okTpl || tpl == nil {
		return nil, fmt.Errorf("未找到法宝模板配置")
	}

	oldQuality := item.Quality
	if oldQuality >= config.QualityImmortal {
		return nil, fmt.Errorf("【%s】已达最高仙品品质，无需继续升品", item.Name)
	}
	if oldQuality < config.QualityCommon {
		oldQuality = config.QualityCommon
	}
	// 普通(1)→良品(2)需1等砂，良品(2)→上品(3)需2等砂，上品(3)→精品(4)需3等砂，精品(4)→仙品(5)需4等砂
	sandTier := oldQuality
	sandSpec, okSand := fabao.GetSandSpecByTier(sandTier)
	if !okSand || sandSpec == nil {
		return nil, fmt.Errorf("未找到对应等阶的法宝砂配方")
	}

	ownedSand := p.CountBagTemplate(sandSpec.TemplateID)
	if ownedSand < fabao.QualitySandCost {
		return nil, fmt.Errorf("材料不足：法宝升品需要 %s x%d（当前拥有 %d）", sandSpec.Name, fabao.QualitySandCost, ownedSand)
	}

	rmSand, updSand, bindSand, err := p.ConsumeBagTemplate(sandSpec.TemplateID, fabao.QualitySandCost)
	if err != nil {
		return nil, err
	}

	item.Quality = sandSpec.TargetQuality
	item.TemplateID = fabao.ClientProtoID(tpl.KindIndex, item.Quality, tpl.IconFrame)
	if bindSand {
		item.IsBind = true
	}
	item.SyncMetaFromTemplate()
	item.CalculateScore()
	if eqSlot >= 0 {
		p.RecalculateStats()
	}

	var gridSlot int16 = -1
	if bagSlot > 0 {
		gridSlot = bagSlot - 1
	}
	return &FabaoQualityUpgradeResult{
		Item:          item,
		IsEquipped:    eqSlot >= 0,
		BagGridSlot:   gridSlot,
		OldQuality:    oldQuality,
		NewQuality:    item.Quality,
		SandName:      sandSpec.Name,
		RemovedMatIDs: rmSand,
		UpdatedMats:   updSand,
	}, nil
}

// FabaoSandExchangeResult 描述一次法宝打磨石兑换法宝砂的结果
type FabaoSandExchangeResult struct {
	SandTier       int8
	SandName       string
	PolishConsumed int32
	IsBind         bool
	RemovedMatIDs  []int64
	UpdatedMats    []ConsumableSlotSync
}

// ExchangePolishForSand 在法宝大师处消耗法宝打磨石兑换 1 个对应等阶法宝砂
func (p *Player) ExchangePolishForSand(sandTier int8) (*FabaoSandExchangeResult, error) {
	if p == nil || p.Bag == nil {
		return nil, fmt.Errorf("角色背包尚未就绪")
	}
	sandSpec, ok := fabao.GetSandSpecByTier(sandTier)
	if !ok || sandSpec == nil || sandSpec.ExchangePolishCost <= 0 {
		return nil, fmt.Errorf("无效的法宝砂等阶")
	}
	ownedPolish := p.CountBagTemplate(fabao.PolishStoneID)
	if ownedPolish < sandSpec.ExchangePolishCost {
		return nil, fmt.Errorf("材料不足：兑换%s需要法宝打磨石 x%d，当前仅有 %d", sandSpec.Name, sandSpec.ExchangePolishCost, ownedPolish)
	}

	rmPolish, updPolish, usedBind, err := p.ConsumeBagTemplate(fabao.PolishStoneID, sandSpec.ExchangePolishCost)
	if err != nil {
		return nil, err
	}
	addedSand, addErr := p.AddBagStackWithBind(sandSpec.TemplateID, sandSpec.Name, 1, usedBind)
	if addErr != nil {
		_, _ = p.AddBagStackWithBind(fabao.PolishStoneID, "法宝打磨石", sandSpec.ExchangePolishCost, usedBind)
		return nil, addErr
	}
	return &FabaoSandExchangeResult{
		SandTier:       sandTier,
		SandName:       sandSpec.Name,
		PolishConsumed: sandSpec.ExchangePolishCost,
		IsBind:         usedBind,
		RemovedMatIDs:  rmPolish,
		UpdatedMats:    append(updPolish, addedSand...),
	}, nil
}

// AppendFabao 消耗法宝追加石与货币将指定法宝追加等级提升一级（上限 120 级）
func (p *Player) AppendFabao(instanceID int64, allowSilverFallback bool) (*FabaoAppendResult, bool, error) {
	if p == nil {
		return nil, false, fmt.Errorf("角色未就绪")
	}
	item, eqSlot, _, found := p.FindFabaoItemByInstanceID(instanceID)
	if !found || item == nil {
		return nil, false, fmt.Errorf("未找到指定法宝")
	}
	item.SyncMetaFromTemplate()
	stoneTier, stoneCount, coinCost, ok := fabao.AppendCost(item.FabaoAppendLevel)
	if !ok {
		return nil, false, fmt.Errorf("【%s】已达法宝追加上限 %d 级", item.Name, fabao.MaxAppendLevel)
	}
	stoneName := "法宝追加石"
	if sp, okSp := fabao.GetMaterialSpec(fabao.AppendStoneID); okSp && sp != nil {
		stoneName = sp.Name
	}
	ownedStone := p.CountBagTemplate(fabao.AppendStoneID)
	if ownedStone < stoneCount {
		return nil, false, fmt.Errorf("材料不足：本次追加需要 %s x%d（当前拥有 %d）", stoneName, stoneCount, ownedStone)
	}

	usedReserve, usedSilver, needConfirm, paid := p.SpendCoinWithReserveFirst(coinCost, allowSilverFallback)
	if !paid {
		if needConfirm {
			return nil, true, fmt.Errorf("储备金不足，本次追加需消耗 %d（可用银两补足）", coinCost)
		}
		return nil, false, fmt.Errorf("货币不足：本次追加需要 %d", coinCost)
	}

	removedIDs, updated, _, consumeErr := p.ConsumeBagTemplate(fabao.AppendStoneID, stoneCount)
	if consumeErr != nil {
		if usedReserve > 0 {
			p.AddReserveCoins(usedReserve)
		}
		if usedSilver > 0 {
			p.AddSilver(usedSilver)
		}
		return nil, false, consumeErr
	}

	oldLevel := item.FabaoAppendLevel
	newLevel, dropped, succeeded, protected := fabao.ResolveAppendRoll(oldLevel, fabao.RollAppendChance(), fabao.RollAppendChance())
	item.FabaoAppendLevel = newLevel
	item.CalculateScore()
	if eqSlot >= 0 {
		p.RecalculateStats()
	}
	return &FabaoAppendResult{
		Item:          item,
		IsEquipped:    eqSlot >= 0,
		OldLevel:      oldLevel,
		NewLevel:      item.FabaoAppendLevel,
		Dropped:       dropped,
		Succeeded:     succeeded,
		Protected:     protected,
		FireTier:      stoneTier,
		FireName:      stoneName,
		FireConsumed:  stoneCount,
		CoinCost:      coinCost,
		RemovedMatIDs: removedIDs,
		UpdatedMats:   updated,
	}, false, nil
}

// ReforgeFabaoEffects 消耗灵气与储备金（不足可银两补足）同步洗炼法宝祭宝特技与门派特效
func (p *Player) ReforgeFabaoEffects(instanceID int64, allowSilverFallback bool) (*Item, []fabao.EffectEntry, bool, bool, error) {
	if p == nil {
		return nil, nil, false, false, fmt.Errorf("角色未就绪")
	}
	item, eqSlot, _, found := p.FindFabaoItemByInstanceID(instanceID)
	if !found || item == nil {
		return nil, nil, false, false, fmt.Errorf("未找到指定法宝")
	}
	item.SyncMetaFromTemplate()
	if p.Wealth.Aura < fabao.ReforgeAuraCost {
		return nil, nil, eqSlot >= 0, false, fmt.Errorf("灵气不足：洗炼法宝需要 %d 灵气（当前 %d）", fabao.ReforgeAuraCost, p.Wealth.Aura)
	}
	_, _, needConfirm, paid := p.SpendCoinWithReserveFirst(fabao.ReforgeCoinCost, allowSilverFallback)
	if !paid {
		if needConfirm {
			return nil, nil, eqSlot >= 0, true, fmt.Errorf("储备金不足，洗炼法宝需消耗 %d（可用银两补足）", fabao.ReforgeCoinCost)
		}
		return nil, nil, eqSlot >= 0, false, fmt.Errorf("货币不足：洗炼法宝需要 %d", fabao.ReforgeCoinCost)
	}
	p.mu.Lock()
	p.Wealth.Aura -= fabao.ReforgeAuraCost
	p.mu.Unlock()

	newSkillID, newEffects := fabao.RollSkillAndEffectsAvoiding(item.FabaoSkillID, item.FabaoEffects)
	item.FabaoSkillID = newSkillID
	item.FabaoEffects = newEffects
	item.FabaoRandomEffects = fabao.RollRandomEffectsAvoiding(item.FabaoRandomEffects)
	return item, newEffects, eqSlot >= 0, false, nil
}

// FabaoChangeTemplateResult 描述一次法宝更换种类的消耗与结果
type FabaoChangeTemplateResult struct {
	Item           *Item
	OldName        string
	NewName        string
	IsEquipped     bool
	EquipSlot      int
	BagGridSlot    int16
	PolishConsumed int32
	RemovedMatIDs  []int64
	UpdatedMats    []ConsumableSlotSync
}

// ChangeFabaoTemplate 消耗 99 个法宝打磨石将指定法宝更换为另一种法宝模板，保留原有培养属性
func (p *Player) ChangeFabaoTemplate(instanceID int64, targetTemplateID int32) (*FabaoChangeTemplateResult, error) {
	if p == nil || p.Bag == nil {
		return nil, fmt.Errorf("角色背包尚未就绪")
	}
	item, eqSlot, bagSlot, found := p.FindFabaoItemByInstanceID(instanceID)
	if !found || item == nil {
		return nil, fmt.Errorf("未找到指定法宝")
	}
	item.SyncMetaFromTemplate()

	srcTpl, okSrc := fabao.GetTemplate(item.TemplateID)
	if !okSrc || srcTpl == nil {
		return nil, fmt.Errorf("当前法宝模板配置无效")
	}
	targetTpl, okTarget := fabao.GetTemplate(targetTemplateID)
	if !okTarget || targetTpl == nil {
		return nil, fmt.Errorf("未找到目标法宝配置")
	}
	if srcTpl.KindIndex == targetTpl.KindIndex {
		return nil, fmt.Errorf("目标法宝与当前法宝种类相同，无需更换")
	}
	if eqSlot >= 0 && countOtherEquippedFabaoKind(p.EnsureFabao(), eqSlot, targetTpl.KindIndex) >= fabao.MaxSameKindEquipped {
		return nil, fmt.Errorf("同种类法宝最多只能同时佩戴%d件，请先卸下后再更换", fabao.MaxSameKindEquipped)
	}

	ownedPolish := p.CountBagTemplate(fabao.PolishStoneID)
	if ownedPolish < fabao.ChangeTemplatePolishCost {
		return nil, fmt.Errorf("材料不足：法宝更换需要 法宝打磨石 x%d（当前拥有 %d）", fabao.ChangeTemplatePolishCost, ownedPolish)
	}

	removedIDs, updatedMats, usedBind, err := p.ConsumeBagTemplate(fabao.PolishStoneID, fabao.ChangeTemplatePolishCost)
	if err != nil {
		return nil, err
	}

	oldName := item.Name
	item.TemplateID = targetTpl.ProtoIDForQuality(item.Quality)
	item.Name = targetTpl.Name
	if usedBind {
		item.IsBind = true
	}
	item.SyncMetaFromTemplate()
	item.CalculateScore()
	if eqSlot >= 0 {
		p.RecalculateStats()
	}

	var gridSlot int16 = -1
	if bagSlot > 0 {
		gridSlot = bagSlot - 1
	}
	return &FabaoChangeTemplateResult{
		Item:           item,
		OldName:        oldName,
		NewName:        item.Name,
		IsEquipped:     eqSlot >= 0,
		EquipSlot:      eqSlot,
		BagGridSlot:    gridSlot,
		PolishConsumed: fabao.ChangeTemplatePolishCost,
		RemovedMatIDs:  removedIDs,
		UpdatedMats:    updatedMats,
	}, nil
}

// EnforceFabaoSameKindLimit 检查已佩戴法宝同种类上限，超出2件的自动放回背包或仓库避免丢失
func (p *Player) EnforceFabaoSameKindLimit() int {
	if p == nil || p.Fabao == nil {
		return 0
	}
	counts := make(map[int8]int, fabao.EquipSlotCount)
	moved := 0
	for i := 0; i < FabaoEquipSlotCount; i++ {
		it := p.Fabao.Slots[i]
		if it == nil {
			continue
		}
		kind := fabao.TemplateKindIndex(it.TemplateID)
		if kind <= 0 {
			continue
		}
		if counts[kind] >= fabao.MaxSameKindEquipped {
			p.Fabao.Slots[i] = nil
			if int(p.Fabao.DisplaySlot) == i {
				p.Fabao.DisplaySlot = -1
			}
			if _, err := p.AddBagItem(it); err != nil {
				st := p.EnsureStorage()
				placed := false
				if st != nil {
					st.mu.Lock()
					capLimit := st.Capacity
					if capLimit <= 0 {
						capLimit = DefaultStorageCapacity
					}
					for slot := int16(1); slot <= capLimit; slot++ {
						if _, exists := st.Slots[slot]; !exists {
							st.Slots[slot] = it
							placed = true
							break
						}
					}
					st.mu.Unlock()
				}
				if !placed && p.Bag != nil {
					p.Bag.mu.Lock()
					for slot := int16(1); ; slot++ {
						if _, exists := p.Bag.Slots[slot]; !exists {
							p.Bag.Slots[slot] = it
							break
						}
					}
					p.Bag.mu.Unlock()
				}
			}
			moved++
			continue
		}
		counts[kind]++
	}
	return moved
}

// PruneUnsupportedFabaos 清理已下架的旧法宝（仅保留昊天塔、东皇钟、昆仑镜、崆峒印、炼妖壶），返回被删除数量
func (p *Player) PruneUnsupportedFabaos() int {
	if p == nil {
		return 0
	}
	isUnsupported := func(it *Item) bool {
		return it != nil && it.IsFabao() && !fabao.IsSupportedTemplateID(it.TemplateID)
	}
	removed := 0
	if p.Fabao != nil {
		for i := range p.Fabao.Slots {
			if isUnsupported(p.Fabao.Slots[i]) {
				p.Fabao.Slots[i] = nil
				if int(p.Fabao.DisplaySlot) == i {
					p.Fabao.DisplaySlot = -1
				}
				removed++
			}
		}
	}
	pruneInv := func(inv *Inventory) {
		if inv == nil {
			return
		}
		inv.mu.Lock()
		for slot, it := range inv.Slots {
			if isUnsupported(it) {
				delete(inv.Slots, slot)
				removed++
			}
		}
		inv.mu.Unlock()
	}
	pruneInv(p.Equipment)
	pruneInv(p.Bag)
	pruneInv(p.Storage)
	pruneInv(p.MaterialBag)
	if len(p.ShopBuyback) > 0 {
		kept := p.ShopBuyback[:0]
		for _, entry := range p.ShopBuyback {
			if entry != nil && isUnsupported(entry.Item) {
				removed++
				continue
			}
			kept = append(kept, entry)
		}
		p.ShopBuyback = kept
	}
	return removed
}

// FormatFabaoSummaryLine 返回法宝在查看他人或养成页的简要描述行
func FormatFabaoSummaryLine(item *Item) string {
	if item == nil {
		return "空"
	}
	item.SyncMetaFromTemplate()
	qTag := config.QualityColorTag(item.Quality)
	parts := []string{
		fmt.Sprintf("%s%s*0（%s %d级 %d孔）", qTag, item.Name, config.QualityTierName(item.Quality), item.RequiredLevel, item.SocketCount),
	}
	if item.FabaoAppendLevel > 0 {
		parts = append(parts, fmt.Sprintf("追加%d级", item.FabaoAppendLevel))
	}
	if sk, ok := fabao.GetSkillSpec(item.FabaoSkillID); ok {
		parts = append(parts, "特技:"+sk.Name)
	}
	return strings.Join(parts, " ")
}

type EquipAppendResult struct {
	Item                *Item
	IsEquipped          bool
	ContainerSlot       int16
	StatKey             string
	StatName            string
	IsSwitch            bool
	OldStatKey          string
	OldStatName         string
	OldLevel            int8
	NewLevel            int8
	TotalBonus          int32
	FireTier            int8
	FireName            string
	FireConsumed        int32
	CoinCost            int64
	AuraConsumed        int32
	CultivationConsumed int32
	RemovedMatIDs       []int64
	UpdatedMats         []ConsumableSlotSync
}

// CanAppend 判断物品是否支持装备追加（羽翼与非装备不可追加）
func (item *Item) CanAppend() bool {
	if item == nil {
		return false
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		return false
	}
	if item.Slot == EquipSlotWing || item.IsWing() {
		return false
	}
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		return tpl.CanAppend()
	}
	return true
}

// AvailableAppendStats 返回装备可追加的属性定义列表
func (item *Item) AvailableAppendStats() []config.EquipAppendStatDef {
	if !item.CanAppend() {
		return nil
	}
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		return tpl.AvailableAppendStats(item.Quality)
	}
	return config.AvailableAppendStatsFromComputed(config.EquipmentComputedStats{
		PhysAtk: item.Stats.PhysAtk,
		MagAtk:  item.Stats.MagAtk,
		PhysDef: item.Stats.PhysDef,
		MagDef:  item.Stats.MagDef,
		MaxHP:   item.Stats.MaxHP,
		MaxMP:   item.Stats.MaxMP,
		Speed:   int32(item.Stats.Speed),
		Hit:     int32(item.Stats.Hit),
		Dodge:   int32(item.Stats.Dodge),
	})
}

// CanWingAppend 判断物品是否支持羽翼追加
func (item *Item) CanWingAppend() bool {
	return item != nil && item.IsWing()
}

// AvailableWingAppendStats 返回羽翼可追加的属性定义列表
func (item *Item) AvailableWingAppendStats() []config.EquipAppendStatDef {
	if !item.CanWingAppend() {
		return nil
	}
	return config.AllWingAppendStats()
}

// AppendBonusStats 计算装备或羽翼当前追加等级带来的属性加成
func (item *Item) AppendBonusStats() CombatStats {
	if item == nil || item.AppendLevel <= 0 {
		return CombatStats{}
	}
	var val int32
	if item.IsWing() {
		val = config.WingAppendStatValue(item.AppendStatKey, item.AppendLevel)
	} else if item.CanAppend() {
		val = config.EquipAppendStatValue(item.AppendStatKey, item.AppendLevel)
	} else {
		return CombatStats{}
	}
	if val <= 0 {
		return CombatStats{}
	}
	switch strings.TrimSpace(item.AppendStatKey) {
	case "speed":
		return CombatStats{Speed: int16(val)}
	case "phys_atk":
		return CombatStats{PhysAtk: val}
	case "mag_atk":
		return CombatStats{MagAtk: val}
	case "phys_def":
		return CombatStats{PhysDef: val}
	case "mag_def":
		return CombatStats{MagDef: val}
	case "max_hp":
		return CombatStats{MaxHP: val}
	case "max_mp":
		return CombatStats{MaxMP: val}
	case "hit":
		return CombatStats{Hit: int16(val)}
	case "dodge":
		return CombatStats{Dodge: int16(val)}
	default:
		return CombatStats{}
	}
}

// CountFireEssenceByTier 统计材料背包中指定等阶火精的总数量（含绑定与非绑定）
func (p *Player) CountFireEssenceByTier(tier int8) int32 {
	if p == nil {
		return 0
	}
	fireTpl, ok := config.GetFireEssenceTemplateByTier(tier)
	if !ok || fireTpl == nil {
		return 0
	}
	return p.CountSynthMaterials(fireTpl.TemplateID, true, false) +
		p.CountSynthMaterials(fireTpl.TemplateID, true, true)
}

// FindFirstFireEssenceStackByTier 返回材料背包中指定等阶火精的首个堆叠实例（优先非绑定）
func (p *Player) FindFirstFireEssenceStackByTier(tier int8) (*Item, bool) {
	if p == nil || p.MaterialBag == nil {
		return nil, false
	}
	fireTpl, ok := config.GetFireEssenceTemplateByTier(tier)
	if !ok || fireTpl == nil {
		return nil, false
	}
	p.MaterialBag.mu.RLock()
	defer p.MaterialBag.mu.RUnlock()

	var bestSlot int16
	var bestItem *Item
	for slot, it := range p.MaterialBag.Slots {
		if it == nil || it.Count <= 0 || it.TemplateID != fireTpl.TemplateID {
			continue
		}
		if bestItem == nil || (!it.IsBind && bestItem.IsBind) || (it.IsBind == bestItem.IsBind && slot < bestSlot) {
			bestSlot = slot
			bestItem = it
		}
	}
	return bestItem, bestItem != nil
}

// ConsumeFireEssenceByTier 从材料背包扣减指定等阶火精，优先消耗非绑定火精再消耗绑定火精
func (p *Player) ConsumeFireEssenceByTier(tier int8, count int32) (removedIDs []int64, updated []ConsumableSlotSync, usedBind bool, err error) {
	if p == nil {
		return nil, nil, false, fmt.Errorf("角色尚未就绪")
	}
	if count <= 0 {
		return nil, nil, false, fmt.Errorf("火精消耗数量必须大于 0")
	}
	fireTpl, ok := config.GetFireEssenceTemplateByTier(tier)
	if !ok || fireTpl == nil {
		return nil, nil, false, fmt.Errorf("无效的火精等阶：%d", tier)
	}

	matBag := p.EnsureMaterialBag()
	if matBag == nil {
		return nil, nil, false, fmt.Errorf("材料背包尚未就绪")
	}

	matBag.mu.Lock()
	defer matBag.mu.Unlock()

	type slotItem struct {
		slot int16
		item *Item
	}
	var unboundSlots []slotItem
	var boundSlots []slotItem
	var totalAvail int64

	for slot, it := range matBag.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.Count <= 0 {
			continue
		}
		if it.TemplateID != fireTpl.TemplateID {
			continue
		}
		totalAvail += int64(it.Count)
		if it.IsBind {
			boundSlots = append(boundSlots, slotItem{slot: slot, item: it})
		} else {
			unboundSlots = append(unboundSlots, slotItem{slot: slot, item: it})
		}
	}

	if totalAvail < int64(count) {
		return nil, nil, false, fmt.Errorf("%s不足（需%d个，当前%d个）", fireTpl.Name, count, totalAvail)
	}

	sort.Slice(unboundSlots, func(i, j int) bool { return unboundSlots[i].slot < unboundSlots[j].slot })
	sort.Slice(boundSlots, func(i, j int) bool { return boundSlots[i].slot < boundSlots[j].slot })

	ordered := make([]slotItem, 0, len(unboundSlots)+len(boundSlots))
	ordered = append(ordered, unboundSlots...)
	ordered = append(ordered, boundSlots...)

	remain := count
	for _, entry := range ordered {
		if remain <= 0 {
			break
		}
		it := entry.item
		take := it.Count
		if take > remain {
			take = remain
		}
		if it.IsBind {
			usedBind = true
		}
		remain -= take
		if it.Count > take {
			it.Count -= take
			gSlot := MaterialBagGridSlotOffset + entry.slot - 1
			if gSlot < MaterialBagGridSlotOffset {
				gSlot = MaterialBagGridSlotOffset
			}
			updated = append(updated, ConsumableSlotSync{
				Item:     it,
				GridSlot: gSlot,
			})
		} else {
			delete(matBag.Slots, entry.slot)
			removedIDs = append(removedIDs, it.InstanceID)
		}
	}

	return removedIDs, updated, usedBind, nil
}

// appendItemStat 统一处理装备与羽翼属性追加及切换逻辑
func (p *Player) appendItemStat(instanceID int64, statKey string, wingMode, allowSilverFallback bool) (res EquipAppendResult, usedReserve, usedSilver int64, needConfirm bool, err error) {
	label := "装备"
	if wingMode {
		label = "羽翼"
	}
	if p == nil {
		return res, 0, 0, false, fmt.Errorf("角色尚未就绪")
	}
	if instanceID <= 0 {
		return res, 0, 0, false, fmt.Errorf("请先选择要追加的%s", label)
	}
	if _, _, inEquip := p.FindEquippedItem(instanceID); inEquip {
		return res, 0, 0, false, fmt.Errorf("仅限随身背包中的%s可进行追加，请先卸下至背包", label)
	}

	item, containerSlot, found := p.FindBagItem(instanceID)
	if !found || item == nil {
		return res, 0, 0, false, fmt.Errorf("仅限随身背包中的%s可进行追加，未在背包中找到该%s", label, label)
	}

	item.SyncMetaFromTemplate()
	var avail []config.EquipAppendStatDef
	if wingMode {
		if !item.CanWingAppend() {
			return res, 0, 0, false, fmt.Errorf("仅限羽翼类装备可进行羽翼追加")
		}
	} else {
		if item.IsWing() {
			return res, 0, 0, false, fmt.Errorf("羽翼类装备无法进行装备追加，请前往羽翼专家处进行羽翼追加")
		}
		if item.IsFabao() {
			return res, 0, 0, false, fmt.Errorf("法宝无法进行装备追加，请前往法宝大师处进行法宝追加")
		}
		if !item.CanAppend() {
			return res, 0, 0, false, fmt.Errorf("该装备不支持追加属性")
		}
		avail = item.AvailableAppendStats()
		if len(avail) == 0 {
			return res, 0, 0, false, fmt.Errorf("【%s】没有可供追加的基础属性", item.Name)
		}
	}

	statKey = strings.TrimSpace(statKey)
	existingKey := strings.TrimSpace(item.AppendStatKey)
	oldStatName := ""
	isSwitch := false
	if item.AppendLevel > 0 && existingKey != "" {
		if wingMode {
			if def, ok := config.GetWingAppendStatDef(existingKey); ok {
				oldStatName = def.Name
			} else if def, ok := config.GetEquipAppendStatDef(existingKey); ok {
				oldStatName = def.Name
			} else {
				oldStatName = existingKey
			}
		} else {
			if def, ok := config.GetEquipAppendStatDef(existingKey); ok {
				oldStatName = def.Name
			} else {
				oldStatName = existingKey
			}
		}
		if statKey == "" {
			statKey = existingKey
		} else if statKey != existingKey {
			isSwitch = true
		}
	}
	if statKey == "" {
		return res, 0, 0, false, fmt.Errorf("请先选择要追加的属性")
	}

	var statDef config.EquipAppendStatDef
	var allowed bool
	if wingMode {
		statDef, allowed = config.GetWingAppendStatDef(statKey)
	} else {
		for _, candidate := range avail {
			if candidate.Key == statKey {
				statDef = candidate
				allowed = true
				break
			}
		}
	}
	if !allowed {
		return res, 0, 0, false, fmt.Errorf("【%s】不支持追加该属性", item.Name)
	}

	var (
		fireTier  int8
		fireCount int32
		coinCost  int64
		auraCost  int32
		cultCost  int32
		ok        bool
	)
	if isSwitch {
		if item.AppendLevel < 1 || item.AppendLevel > config.MaxEquipmentAppendLevel {
			return res, 0, 0, false, fmt.Errorf("【%s】当前追加等级异常", item.Name)
		}
		if wingMode {
			fireTier, fireCount, coinCost, auraCost, cultCost, ok = config.WingAppendSwitchCost(item.AppendLevel)
		} else {
			fireTier, fireCount, coinCost, ok = config.EquipAppendSwitchCost(item.AppendLevel)
		}
	} else {
		if item.AppendLevel >= config.MaxEquipmentAppendLevel {
			return res, 0, 0, false, fmt.Errorf("【%s】已达到追加上限 %d 级", item.Name, config.MaxEquipmentAppendLevel)
		}
		if wingMode {
			fireTier, fireCount, coinCost, auraCost, cultCost, ok = config.WingAppendCost(item.AppendLevel)
		} else {
			fireTier, fireCount, coinCost, ok = config.EquipAppendCost(item.AppendLevel)
		}
	}
	if !ok {
		return res, 0, 0, false, fmt.Errorf("【%s】当前追加等级异常", item.Name)
	}

	fireTpl, hasFireTpl := config.GetFireEssenceTemplateByTier(fireTier)
	if !hasFireTpl || fireTpl == nil {
		return res, 0, 0, false, fmt.Errorf("未找到 %d 等火精配置", fireTier)
	}
	availFire := p.CountFireEssenceByTier(fireTier)
	if availFire < fireCount {
		return res, 0, 0, false, fmt.Errorf("%s不足（需%d个，当前%d个）", fireTpl.Name, fireCount, availFire)
	}
	if auraCost > 0 && p.Wealth.Aura < auraCost {
		return res, 0, 0, false, fmt.Errorf("灵气不足（需%d，当前%d）", auraCost, p.Wealth.Aura)
	}
	if cultCost > 0 && p.Wealth.Cultivation < cultCost {
		return res, 0, 0, false, fmt.Errorf("修为不足（需%d，当前%d）", cultCost, p.Wealth.Cultivation)
	}

	var coinOK bool
	usedReserve, usedSilver, needConfirm, coinOK = p.SpendCoinWithReserveFirst(coinCost, allowSilverFallback)
	if needConfirm {
		return res, 0, 0, true, nil
	}
	if !coinOK {
		return res, 0, 0, false, fmt.Errorf("货币不足（需%d，储备金%d、银两%d）", coinCost, p.Wealth.ReserveCoins, p.Wealth.SilverCoins)
	}

	removedIDs, updatedMats, usedBind, consumeErr := p.ConsumeFireEssenceByTier(fireTier, fireCount)
	if consumeErr != nil {
		p.RefundCoins(usedReserve, usedSilver)
		return res, 0, 0, false, consumeErr
	}

	p.Wealth.Aura -= auraCost
	p.Wealth.Cultivation -= cultCost
	if usedBind {
		item.IsBind = true
	}
	oldLevel := item.AppendLevel
	newLevel := oldLevel + 1
	if isSwitch {
		newLevel = oldLevel
	}
	item.AppendStatKey = statDef.Key
	item.AppendLevel = newLevel
	item.CalculateScore()
	p.RecalculateStats()

	totalBonus := config.EquipAppendStatValue(statDef.Key, newLevel)
	if wingMode {
		totalBonus = config.WingAppendStatValue(statDef.Key, newLevel)
	}
	return EquipAppendResult{
		Item:                item,
		IsEquipped:          false,
		ContainerSlot:       containerSlot,
		StatKey:             statDef.Key,
		StatName:            statDef.Name,
		IsSwitch:            isSwitch,
		OldStatKey:          existingKey,
		OldStatName:         oldStatName,
		OldLevel:            oldLevel,
		NewLevel:            newLevel,
		TotalBonus:          totalBonus,
		FireTier:            fireTier,
		FireName:            fireTpl.Name,
		FireConsumed:        fireCount,
		CoinCost:            coinCost,
		AuraConsumed:        auraCost,
		CultivationConsumed: cultCost,
		RemovedMatIDs:       removedIDs,
		UpdatedMats:         updatedMats,
	}, usedReserve, usedSilver, false, nil
}

// AppendEquipmentStat 对随身背包中的装备执行一次属性追加
func (p *Player) AppendEquipmentStat(equipInstanceID int64, statKey string, allowSilverFallback bool) (res EquipAppendResult, usedReserve, usedSilver int64, needConfirm bool, err error) {
	return p.appendItemStat(equipInstanceID, statKey, false, allowSilverFallback)
}

// AppendWingStat 对随身背包中的羽翼执行一次属性追加或切换追加属性
func (p *Player) AppendWingStat(wingInstanceID int64, statKey string, allowSilverFallback bool) (res EquipAppendResult, usedReserve, usedSilver int64, needConfirm bool, err error) {
	return p.appendItemStat(wingInstanceID, statKey, true, allowSilverFallback)
}

func ClassifyEquipSetCategory(slot EquipSlot) config.EquipSetCategory {
	switch slot {
	case EquipSlotShoulder, EquipSlotArmor, EquipSlotBelt, EquipSlotPants, EquipSlotCloak, EquipSlotShoes:
		return config.EquipSetCommon
	case EquipSlotHelmet, EquipSlotNecklace, EquipSlotBracer, EquipSlotGloves, EquipSlotRingLeft, EquipSlotRingRgt:
		return config.EquipSetSect
	default:
		return config.EquipSetNone
	}
}

type equipSetGroupKey struct {
	category config.EquipSetCategory
	reqLevel int16
}

type equipSetGroupCount struct {
	immortal int
	eligible int
}

// EvaluateEquipmentSets 统计已穿戴装备激活的通用套装与门派套装
func EvaluateEquipmentSets(eq *Inventory) []config.EquipSetEntry {
	if eq == nil {
		return nil
	}
	groups := make(map[equipSetGroupKey]*equipSetGroupCount)

	eq.mu.RLock()
	for slotKey, item := range eq.Slots {
		if item == nil || item.RequiredLevel <= 0 {
			continue
		}
		slot := item.Slot
		if slot == EquipSlotNone {
			slot = EquipSlot(slotKey)
		}
		category := ClassifyEquipSetCategory(slot)
		if category == config.EquipSetNone {
			continue
		}
		if item.Quality != config.QualityImmortal && item.Quality != config.QualityExquisite {
			continue
		}
		key := equipSetGroupKey{category: category, reqLevel: item.RequiredLevel}
		cnt := groups[key]
		if cnt == nil {
			cnt = &equipSetGroupCount{}
			groups[key] = cnt
		}
		cnt.eligible++
		if item.Quality == config.QualityImmortal {
			cnt.immortal++
		}
	}
	eq.mu.RUnlock()

	if len(groups) == 0 {
		return nil
	}

	tiers := [3]int8{2, 4, 6}
	entries := make([]config.EquipSetEntry, 0, len(groups)*2)
	for key, cnt := range groups {
		effLvl := config.EquipSetEffectiveLevel(key.reqLevel)
		for _, tier := range tiers {
			var quality int8
			var count int
			switch {
			case cnt.immortal >= int(tier):
				quality = config.QualityImmortal
				count = cnt.immortal
			case cnt.eligible >= int(tier):
				quality = config.QualityExquisite
				count = cnt.eligible
			default:
				continue
			}
			bonus := config.ComputeEquipSetTierBonus(key.category, key.reqLevel, tier, quality)
			entries = append(entries, config.EquipSetEntry{
				Category:       key.category,
				RequiredLevel:  key.reqLevel,
				EffectiveLevel: effLvl,
				Tier:           tier,
				Quality:        quality,
				PieceCount:     count,
				Bonus:          bonus,
			})
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.Category != b.Category {
			return a.Category > b.Category
		}
		if a.RequiredLevel != b.RequiredLevel {
			return a.RequiredLevel < b.RequiredLevel
		}
		return a.Tier < b.Tier
	})
	return entries
}

// ComputeEquipmentSetBonus 汇总已激活装备套装的属性加成
func ComputeEquipmentSetBonus(eq *Inventory) CombatStats {
	var total CombatStats
	for _, entry := range EvaluateEquipmentSets(eq) {
		total.PhysAtk += entry.Bonus.PhysAtk
		total.MagAtk += entry.Bonus.MagAtk
		total.PhysDef += entry.Bonus.PhysDef
		total.MagDef += entry.Bonus.MagDef
		total.MaxHP += entry.Bonus.MaxHP
		total.PhysCrit += entry.Bonus.CritBP
		total.MagCrit += entry.Bonus.CritBP
		total.CritDamage += entry.Bonus.CritDmgBP
	}
	return total
}

// FormatEquipmentSetStatusLines 格式化人物高级状态页的套装展示行
func FormatEquipmentSetStatusLines(entries []config.EquipSetEntry) []string {
	if len(entries) == 0 {
		return nil
	}
	lines := make([]string, 0, len(entries)*3)
	for _, entry := range entries {
		titlePrefix := "*9通用套装"
		if entry.Category == config.EquipSetSect {
			titlePrefix = "*9门派套装"
		}
		if entry.Quality == config.QualityExquisite {
			lines = append(lines, fmt.Sprintf("%s(%d·精品)", titlePrefix, entry.Tier))
		} else {
			lines = append(lines, fmt.Sprintf("%s(%d)", titlePrefix, entry.Tier))
		}
		if entry.Bonus.PhysAtk > 0 {
			lines = append(lines, fmt.Sprintf("*3      攻击+%d", entry.Bonus.PhysAtk))
		}
		if entry.Bonus.MagAtk > 0 {
			lines = append(lines, fmt.Sprintf("*3      法攻+%d", entry.Bonus.MagAtk))
		}
		if entry.Bonus.PhysDef > 0 {
			lines = append(lines, fmt.Sprintf("*3      防御+%d", entry.Bonus.PhysDef))
		}
		if entry.Bonus.MagDef > 0 {
			lines = append(lines, fmt.Sprintf("*3      法防+%d", entry.Bonus.MagDef))
		}
		if entry.Bonus.MaxHP > 0 {
			lines = append(lines, fmt.Sprintf("*3      生命+%d", entry.Bonus.MaxHP))
		}
		if entry.Bonus.CritBP > 0 {
			lines = append(lines, fmt.Sprintf("*3      暴击几率+%.1f%%", float64(entry.Bonus.CritBP)/100.0))
		}
		if entry.Bonus.CritDmgBP > 0 {
			lines = append(lines, fmt.Sprintf("*3      暴击加强+%.1f%%", float64(entry.Bonus.CritDmgBP)/100.0))
		}
	}
	return lines
}

// FormatActiveSetActivationNotice 格式化登录或穿戴激活时的套装浮动提示；未激活任何套装时返回空串
func FormatActiveSetActivationNotice(p *Player) string {
	if p == nil {
		return ""
	}
	equipSets := EvaluateEquipmentSets(p.Equipment)
	var wuhunTier int16
	if p.Soul != nil {
		wuhunTier = WuhunSetTier(p.Soul.SlotStars)
	}
	if len(equipSets) == 0 && wuhunTier < WuhunSetStep {
		return ""
	}

	var lines []string
	if len(equipSets) > 0 {
		lines = append(lines, "*3受当前套装效果影响")
		bonus := ComputeEquipmentSetBonus(p.Equipment)
		if bonus.MaxHP > 0 {
			lines = append(lines, fmt.Sprintf("*3生命+%d", bonus.MaxHP))
		}
		if bonus.PhysAtk > 0 {
			lines = append(lines, fmt.Sprintf("*3攻击+%d", bonus.PhysAtk))
		}
		if bonus.MagAtk > 0 {
			lines = append(lines, fmt.Sprintf("*3法攻+%d", bonus.MagAtk))
		}
		if bonus.PhysDef > 0 {
			lines = append(lines, fmt.Sprintf("*3防御+%d", bonus.PhysDef))
		}
		if bonus.MagDef > 0 {
			lines = append(lines, fmt.Sprintf("*3法防+%d", bonus.MagDef))
		}
		if bonus.PhysCrit > 0 {
			lines = append(lines, fmt.Sprintf("*3暴击几率+%.1f%%", float64(bonus.PhysCrit)/100.0))
		}
		if bonus.CritDamage > 0 {
			lines = append(lines, fmt.Sprintf("*3暴击加强+%.1f%%", float64(bonus.CritDamage)/100.0))
		}
		if wuhunTier >= WuhunSetStep {
			pct := WuhunSetBonusPercent(wuhunTier)
			lines = append(lines, fmt.Sprintf("*3武魂套装(%d星) 五维+%.1f%%", wuhunTier, pct))
		}
	} else {
		pct := WuhunSetBonusPercent(wuhunTier)
		lines = append(lines, fmt.Sprintf("*3受武魂套装(%d星)效果影响", wuhunTier))
		lines = append(lines, fmt.Sprintf("*3生命+%.1f%%", pct))
		lines = append(lines, fmt.Sprintf("*3攻击+%.1f%%", pct))
		lines = append(lines, fmt.Sprintf("*3法攻+%.1f%%", pct))
		lines = append(lines, fmt.Sprintf("*3防御+%.1f%%", pct))
		lines = append(lines, fmt.Sprintf("*3法防+%.1f%%", pct))
	}

	return strings.Join(lines, "_")
}

type equipSetActivationKey struct {
	category config.EquipSetCategory
	reqLevel int16
	tier     int8
	quality  int8
}

func hasNewEquipSetActivated(before, after []config.EquipSetEntry) bool {
	if len(after) == 0 {
		return false
	}
	seen := make(map[equipSetActivationKey]struct{}, len(before))
	for _, entry := range before {
		seen[equipSetActivationKey{
			category: entry.Category,
			reqLevel: entry.RequiredLevel,
			tier:     entry.Tier,
			quality:  entry.Quality,
		}] = struct{}{}
	}
	for _, entry := range after {
		k := equipSetActivationKey{
			category: entry.Category,
			reqLevel: entry.RequiredLevel,
			tier:     entry.Tier,
			quality:  entry.Quality,
		}
		if _, ok := seen[k]; !ok {
			return true
		}
	}
	return false
}

type WingReforgeResult struct {
	Item              *Item
	IsEquipped        bool
	ContainerSlot     int16
	WingLevel         int16
	MaxPoints         int16
	OldBonus          StatPoints
	NewBonus          StatPoints
	RemovedCrystalIDs []int64
	UpdatedCrystals   []ConsumableSlotSync
}

// CountWingWutongCrystals 统计随身背包中的仙级梧桐晶总数量
func (p *Player) CountWingWutongCrystals() int32 {
	if p == nil {
		return 0
	}
	return p.CountBagConsumableByTemplate(config.WingWutongCrystalID)
}

// ConsumeWingWutongCrystals 从随身背包扣减指定数量的仙级梧桐晶，优先消耗非绑定叠堆
func (p *Player) ConsumeWingWutongCrystals(count int32) (removedIDs []int64, updated []ConsumableSlotSync, err error) {
	if p == nil || p.Bag == nil {
		return nil, nil, fmt.Errorf("随身背包尚未就绪")
	}
	if count <= 0 {
		return nil, nil, fmt.Errorf("消耗数量必须大于 0")
	}

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	type slotItem struct {
		slot int16
		item *Item
	}
	var unboundSlots []slotItem
	var boundSlots []slotItem
	var totalAvail int64

	for slot, it := range p.Bag.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.Count <= 0 {
			continue
		}
		if !config.IsWingWutongCrystalID(it.TemplateID) {
			continue
		}
		totalAvail += int64(it.Count)
		if it.IsBind {
			boundSlots = append(boundSlots, slotItem{slot: slot, item: it})
		} else {
			unboundSlots = append(unboundSlots, slotItem{slot: slot, item: it})
		}
	}

	if totalAvail < int64(count) {
		return nil, nil, fmt.Errorf("%s不足，请先在仙晶商城购买", config.WingWutongCrystalName)
	}

	sort.Slice(unboundSlots, func(i, j int) bool { return unboundSlots[i].slot < unboundSlots[j].slot })
	sort.Slice(boundSlots, func(i, j int) bool { return boundSlots[i].slot < boundSlots[j].slot })

	ordered := make([]slotItem, 0, len(unboundSlots)+len(boundSlots))
	ordered = append(ordered, unboundSlots...)
	ordered = append(ordered, boundSlots...)

	remain := count
	for _, entry := range ordered {
		if remain <= 0 {
			break
		}
		it := entry.item
		take := it.Count
		if take > remain {
			take = remain
		}
		remain -= take
		if it.Count > take {
			it.Count -= take
			gridSlot := entry.slot - 1
			if gridSlot < 0 {
				gridSlot = 0
			}
			updated = append(updated, ConsumableSlotSync{
				Item:     it,
				GridSlot: gridSlot,
			})
		} else {
			delete(p.Bag.Slots, entry.slot)
			removedIDs = append(removedIDs, it.InstanceID)
		}
	}

	return removedIDs, updated, nil
}

// ReforgeWingBonusPointsWithRand 使用指定随机源消耗一颗仙级梧桐晶重铸羽翼附加五维属性
func (p *Player) ReforgeWingBonusPointsWithRand(wingInstanceID int64, r *rand.Rand) (WingReforgeResult, error) {
	var res WingReforgeResult
	if p == nil {
		return res, fmt.Errorf("角色尚未就绪")
	}
	if wingInstanceID <= 0 {
		return res, fmt.Errorf("请先选择要洗练的羽翼")
	}

	var (
		item          *Item
		containerSlot int16
		isEquipped    bool
		found         bool
	)
	if eqItem, eqSlot, ok := p.FindEquippedItem(wingInstanceID); ok && eqItem != nil {
		item = eqItem
		containerSlot = eqSlot
		isEquipped = true
		found = true
	} else if bagItem, bagSlot, ok := p.FindBagItem(wingInstanceID); ok && bagItem != nil {
		item = bagItem
		containerSlot = bagSlot
		found = true
	}
	if !found || item == nil {
		return res, fmt.Errorf("未找到要洗练的羽翼")
	}

	item.SyncMetaFromTemplate()
	if !item.IsWing() {
		return res, fmt.Errorf("只能对羽翼使用仙级梧桐晶进行洗练")
	}

	if p.CountWingWutongCrystals() < 1 {
		return res, fmt.Errorf("仙级梧桐晶不足，请先在仙晶商城购买")
	}

	removedIDs, updatedCrystals, err := p.ConsumeWingWutongCrystals(1)
	if err != nil {
		return res, err
	}

	rolled := config.RollWingWutongBonusPointsWithRand(item.RequiredLevel, r)
	oldBonus := item.BonusPoints
	newBonus := StatPoints{
		Strength:  rolled.Strength,
		Defense:   rolled.Defense,
		Vitality:  rolled.Vitality,
		Intellect: rolled.Intellect,
		Agility:   rolled.Agility,
	}
	item.BonusPoints = newBonus
	item.AppraisalBonus = StatPoints{}
	item.CalculateScore()

	if isEquipped {
		p.RecalculateStats()
	}

	res = WingReforgeResult{
		Item:              item,
		IsEquipped:        isEquipped,
		ContainerSlot:     containerSlot,
		WingLevel:         item.RequiredLevel,
		MaxPoints:         config.WingWutongMaxBonusForLevel(item.RequiredLevel),
		OldBonus:          oldBonus,
		NewBonus:          newBonus,
		RemovedCrystalIDs: removedIDs,
		UpdatedCrystals:   updatedCrystals,
	}
	return res, nil
}

// ReforgeWingBonusPoints 消耗一颗仙级梧桐晶重铸羽翼附加五维属性
func (p *Player) ReforgeWingBonusPoints(wingInstanceID int64) (WingReforgeResult, error) {
	return p.ReforgeWingBonusPointsWithRand(wingInstanceID, nil)
}
