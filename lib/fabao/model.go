package fabao

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"sync"

	"tw_wind/config"
)

// 法宝 Type 67 编号区间、默认模板、特技映射与养成常量
const (
	ProtoIDMinU32 uint32 = 2700000000
	ProtoIDMaxU32 uint32 = 2799999999

	IconAtlas          byte = 36
	IconAtlasLianYaoHu byte = 34

	TemplateHaoTianTaID   int32 = -1594773693 // 无符号 2700193603，昊天塔（5361616 第 3 帧）
	TemplateDongHuangID   int32 = -1594673694 // 无符号 2700293602，东皇钟（5361616 第 2 帧）
	TemplateKunLunJingID  int32 = -1594573695 // 无符号 2700393601，昆仑镜（5361616 第 1 帧）
	TemplateKongTongYinID int32 = -1594473696 // 无符号 2700493600，崆峒印（5361616 第 0 帧）
	TemplateLianYaoHuID   int32 = -1594273892 // 无符号 2700693404，炼妖壶（5341616 第 4 帧）

	SkillIDGuiMing int32 = config.FabaoSkillIDGuiMing
	SkillIDGuiXin  int32 = config.FabaoSkillIDGuiXin

	EquipSlotCount      int = 3
	MaxSameKindEquipped int = 2

	MinTier  int   = 1
	MaxTier  int   = 25
	MinLevel int16 = 23
	MaxLevel int16 = 120

	MaxAppendLevel               int16 = 120
	AppendStatBPPerLevel         int16 = 10 // 万分比，每级 +0.1%
	LianYaoHuBaseHPMultiplier    int32 = 2  // 炼妖壶基础固定生命值倍率
	MaxHPPercentBaseMultiplier   int32 = 2  // 生命百分比法宝基础倍率（相对攻击向核心百分比）
	MaxHPPercentAppendMultiplier int32 = 4  // 生命百分比法宝追加倍率（基础与加强两条合并计算）
	AppendCoinStep               int64 = 3000
	AppendSafeSuccessMaxLevel    int16 = 40 // 0-40 级 100% 成功，之后每级降 1%
	AppendProtectStep            int16 = 5  // 每 5 级一道保级保护线

	ReforgeAuraCost int32 = 500
	ReforgeCoinCost int64 = 10000

	EffectKindSectDamageReduce = "sect_damage_reduce"
	EffectKindSectDamageBonus  = "sect_damage_bonus"
	EffectKindPetDamageBonus   = "pet_damage_bonus"
	EffectKindPetDamageReduce  = "pet_damage_reduce"

	RandomEffectPhysVsPlayerBonus  = "phys_vs_player_bonus"
	RandomEffectMagVsPlayerBonus   = "mag_vs_player_bonus"
	RandomEffectPhysVsPlayerReduce = "phys_vs_player_reduce"
	RandomEffectMagVsPlayerReduce  = "mag_vs_player_reduce"
	RandomEffectPhysVsFrontBonus   = "phys_vs_front_bonus"
	RandomEffectMagVsFrontBonus    = "mag_vs_front_bonus"
	RandomEffectPhysVsBackBonus    = "phys_vs_back_bonus"
	RandomEffectMagVsBackBonus     = "mag_vs_back_bonus"
	RandomEffectVsFrontReduce      = "vs_front_reduce"
	RandomEffectVsBackReduce       = "vs_back_reduce"

	// 仙品法宝核心百分比线性公式（7阶=3.4%，9阶=3.8%，15阶=5.0%，25阶=7.0%）
	immortalSecBPBase        int16 = 200
	immortalSecBPStepPerTier int16 = 20
)

// SkillSpec 法宝祭宝特技展示与战斗映射配置
type SkillSpec struct {
	SkillID     int32
	Name        string
	Description string
	IconID      int32
	CostMP      int32
	Cooldown    int32
	Group       int8
}

// EffectEntry 法宝祭宝特效词条
type EffectEntry struct {
	Kind       string `json:"kind"`
	TargetSect int8   `json:"target_sect"`
	ValueBP    int16  `json:"value_bp"` // 万分比，如 200 代表 2%
}

// RandomEffectEntry 法宝随机特效词条
type RandomEffectEntry struct {
	Kind    string `json:"kind"`
	ValueBP int16  `json:"value_bp"` // 万分比，如 500 代表 5%
}

// AppendStatPerLevel 追加每级提供的属性万分比增量
type AppendStatPerLevel struct {
	PhysDamageBonusBP  int16
	MagDamageBonusBP   int16
	DamageBonusBP      int16
	PhysPenetrateBP    int16
	MagPenetrateBP     int16
	PhysDamageReduceBP int16
	MagDamageReduceBP  int16
	DefenseEnhanceBP   int16
	MagDefEnhanceBP    int16
	MaxHPPercentBP     int32
	PhysCritBP         int16
	MagCritBP          int16
}

// ComputedStats 法宝计算后的基础或追加属性集合（百分比字段均为万分比）
type ComputedStats struct {
	MaxHP            int32
	MaxHPPercent     int32
	Speed            int16
	PhysPenetrate    int16
	MagPenetrate     int16
	DefenseEnhance   int16
	MagDefEnhance    int16
	PhysDamageBonus  int16
	MagDamageBonus   int16
	DamageBonus      int16
	PhysDamageReduce int16
	MagDamageReduce  int16
	PhysCrit         int16
	MagCrit          int16
}

// LevelTierSpec 仙品法宝单个阶数的推荐穿戴等级与基础属性
type LevelTierSpec struct {
	Tier            int
	TierName        string
	RequiredLevel   int16
	BaseMaxHP       int32
	BaseSecondaryBP int16
}

// Template 法宝静态模板配置
type Template struct {
	TemplateID       int32
	KindIndex        int8
	Name             string
	Quality          int8
	RequiredLevel    int16
	IconAtlas        byte
	IconFrame        byte
	FloatingSpriteID int32
	MaxSockets       int8
	PriceCrystal     int32
	Description      string
	DefaultSkillID   int32
	DefaultEffects   []EffectEntry
	BaseSpeed        int16
	BasePhysCrit     int16 // 万分比
	BaseMagCrit      int16 // 万分比
	AppendPerLevel   AppendStatPerLevel
}

var skillSpecs = []SkillSpec{
	{
		SkillID:     SkillIDGuiMing,
		Name:        "秘祝·归命",
		Description: "祭宝特技，回复己方全体20%生命，并驱除所有不良状态。",
		IconID:      53603,
		CostMP:      0,
		Cooldown:    0,
		Group:       1,
	},
	{
		SkillID:     SkillIDGuiXin,
		Name:        "秘祝·归心",
		Description: "祭宝特技，回复己方单体40%生命，并驱除所有不良状态。",
		IconID:      53601,
		CostMP:      0,
		Cooldown:    0,
		Group:       1,
	},
}

var templates = []*Template{
	{
		TemplateID:       TemplateHaoTianTaID,
		KindIndex:        1,
		Name:             "昊天塔",
		Quality:          config.QualityImmortal,
		RequiredLevel:    100,
		IconAtlas:        IconAtlas,
		IconFrame:        3,
		FloatingSpriteID: 2230000,
		MaxSockets:       config.MaxEquipmentSockets,
		PriceCrystal:     200,
		Description:      "物理向赤炎宝塔法宝，提供生命与防御忽视，追加提升物理伤害与防御忽视。",
		DefaultSkillID:   SkillIDGuiMing,
		DefaultEffects:   []EffectEntry{{Kind: EffectKindSectDamageReduce, TargetSect: 7, ValueBP: 300}},
		AppendPerLevel: AppendStatPerLevel{
			PhysDamageBonusBP: AppendStatBPPerLevel,
			PhysPenetrateBP:   AppendStatBPPerLevel,
		},
	},
	{
		TemplateID:       TemplateDongHuangID,
		KindIndex:        2,
		Name:             "东皇钟",
		Quality:          config.QualityImmortal,
		RequiredLevel:    100,
		IconAtlas:        IconAtlas,
		IconFrame:        2,
		FloatingSpriteID: 2220000,
		MaxSockets:       config.MaxEquipmentSockets,
		PriceCrystal:     200,
		Description:      "物防向古铜钟鸣法宝，提供生命与防御强化，追加提升物理免伤与防御强化。",
		DefaultSkillID:   SkillIDGuiMing,
		DefaultEffects:   []EffectEntry{{Kind: EffectKindSectDamageReduce, TargetSect: 1, ValueBP: 300}},
		AppendPerLevel: AppendStatPerLevel{
			PhysDamageReduceBP: AppendStatBPPerLevel,
			DefenseEnhanceBP:   AppendStatBPPerLevel,
		},
	},
	{
		TemplateID:       TemplateKunLunJingID,
		KindIndex:        3,
		Name:             "昆仑镜",
		Quality:          config.QualityImmortal,
		RequiredLevel:    100,
		IconAtlas:        IconAtlas,
		IconFrame:        1,
		FloatingSpriteID: 2250000,
		MaxSockets:       config.MaxEquipmentSockets,
		PriceCrystal:     200,
		Description:      "法防向翠芒仙镜法宝，提供生命与法防强化，追加提升法术免伤与法防强化。",
		DefaultSkillID:   SkillIDGuiXin,
		DefaultEffects:   []EffectEntry{{Kind: EffectKindSectDamageReduce, TargetSect: 5, ValueBP: 300}},
		AppendPerLevel: AppendStatPerLevel{
			MagDamageReduceBP: AppendStatBPPerLevel,
			MagDefEnhanceBP:   AppendStatBPPerLevel,
		},
	},
	{
		TemplateID:       TemplateKongTongYinID,
		KindIndex:        4,
		Name:             "崆峒印",
		Quality:          config.QualityImmortal,
		RequiredLevel:    100,
		IconAtlas:        IconAtlas,
		IconFrame:        0,
		FloatingSpriteID: 2240000,
		MaxSockets:       config.MaxEquipmentSockets,
		PriceCrystal:     200,
		Description:      "法攻向紫龙仙语法宝，提供生命与法防忽视，追加提升法术伤害与法防忽视。",
		DefaultSkillID:   SkillIDGuiXin,
		DefaultEffects:   []EffectEntry{{Kind: EffectKindSectDamageBonus, TargetSect: 5, ValueBP: 300}},
		AppendPerLevel: AppendStatPerLevel{
			MagDamageBonusBP: AppendStatBPPerLevel,
			MagPenetrateBP:   AppendStatBPPerLevel,
		},
	},
	{
		TemplateID:       TemplateLianYaoHuID,
		KindIndex:        6,
		Name:             "炼妖壶",
		Quality:          config.QualityImmortal,
		RequiredLevel:    100,
		IconAtlas:        IconAtlasLianYaoHu,
		IconFrame:        4,
		FloatingSpriteID: 2220000,
		MaxSockets:       config.MaxEquipmentSockets,
		PriceCrystal:     200,
		Description:      "生命向仙葫芦法宝，提供生命与生命百分比，追加提升生命百分比。",
		DefaultSkillID:   SkillIDGuiXin,
		DefaultEffects:   []EffectEntry{{Kind: EffectKindSectDamageReduce, TargetSect: 1, ValueBP: 300}},
		AppendPerLevel: AppendStatPerLevel{
			MaxHPPercentBP: int32(AppendStatBPPerLevel) * MaxHPPercentAppendMultiplier,
		},
	},
}

var (
	templateMap map[int32]*Template
	skillMap    map[int32]SkillSpec
)

func init() {
	templateMap = make(map[int32]*Template, len(templates))
	for _, tpl := range templates {
		templateMap[tpl.TemplateID] = tpl
	}
	skillMap = make(map[int32]SkillSpec, len(skillSpecs))
	for _, sk := range skillSpecs {
		skillMap[sk.SkillID] = sk
	}
}

// TierForLevel 按法宝穿戴等级映射阶数（L(t)=19+4t，1 阶 23 级至 25 阶 120 级）
func TierForLevel(level int16) int {
	if level <= MinLevel {
		return MinTier
	}
	if level >= 119 {
		return MaxTier
	}
	tier := (int(level) - 19) / 4
	if tier < MinTier {
		return MinTier
	}
	if tier > MaxTier {
		return MaxTier
	}
	return tier
}

// tierRequiredLevel 返回指定阶数对应的典型穿戴等级（1~25 阶对应 23~120 级）
func tierRequiredLevel(tier int) int16 {
	if tier <= MinTier {
		return MinLevel
	}
	if tier >= MaxTier {
		return MaxLevel
	}
	return int16(19 + 4*tier)
}

// formatTierName 将阶数格式化为中文后缀（如拾伍、廿伍）
func formatTierName(tier int) string {
	digits := [...]string{"", "壹", "贰", "叁", "肆", "伍", "陆", "柒", "捌", "玖"}
	switch {
	case tier <= 0:
		return ""
	case tier < 10:
		return digits[tier]
	case tier < 20:
		return "拾" + digits[tier-10]
	case tier < 30:
		return "廿" + digits[tier-20]
	default:
		return fmt.Sprintf("%d", tier)
	}
}

// ImmortalBaseHPForTier 计算仙品法宝在指定阶数下的基础生命值（7阶=313、9阶=361、15阶=500、25阶=720）
func ImmortalBaseHPForTier(tier int) int32 {
	if tier < MinTier {
		tier = MinTier
	}
	if tier > MaxTier {
		tier = MaxTier
	}
	switch {
	case tier <= 10:
		return 145 + 24*int32(tier)
	case tier <= 15:
		return 385 + 23*int32(tier-10)
	default:
		return 500 + 22*int32(tier-15)
	}
}

// ImmortalSecondaryBPForTier 计算仙品法宝在指定阶数下的基础核心百分比万分比
func ImmortalSecondaryBPForTier(tier int) int16 {
	if tier < MinTier {
		tier = MinTier
	}
	if tier > MaxTier {
		tier = MaxTier
	}
	return immortalSecBPBase + immortalSecBPStepPerTier*int16(tier)
}

// BaseSecondaryBPForTierQuality 计算法宝在指定阶数与品质下的基础核心百分比万分比（0.5%*(品质-1)+0.2%*阶数）
func BaseSecondaryBPForTierQuality(tier int, quality int8) int16 {
	if tier < MinTier {
		tier = MinTier
	}
	if tier > MaxTier {
		tier = MaxTier
	}
	q := quality
	if q < config.QualityCommon {
		q = config.QualityCommon
	}
	if q > config.QualityImmortal {
		q = config.QualityImmortal
	}
	return 50*int16(q-1) + immortalSecBPStepPerTier*int16(tier)
}

// QualityScale 返回法宝品质对应的生命缩放系数（每升一品 ×1.10，相对仙品为 1/1.1^(5-品质)）
func QualityScale(quality int8) float64 {
	switch quality {
	case config.QualityCommon:
		return 1.0 / 1.4641
	case config.QualityGood:
		return 1.0 / 1.331
	case config.QualityFine:
		return 1.0 / 1.21
	case config.QualityExquisite:
		return 1.0 / 1.1
	default:
		return 1.00
	}
}

// AllImmortalLevelTable 返回 1 至 25 阶（23 至 120 级）仙品法宝基础参数对照表
func AllImmortalLevelTable() []LevelTierSpec {
	out := make([]LevelTierSpec, 0, MaxTier-MinTier+1)
	for tier := MinTier; tier <= MaxTier; tier++ {
		out = append(out, LevelTierSpec{
			Tier:            tier,
			TierName:        formatTierName(tier),
			RequiredLevel:   tierRequiredLevel(tier),
			BaseMaxHP:       ImmortalBaseHPForTier(tier),
			BaseSecondaryBP: ImmortalSecondaryBPForTier(tier),
		})
	}
	return out
}

// ComputeBaseStats 按法宝种类、穿戴等级与品质计算基础战斗属性
func ComputeBaseStats(tpl *Template, requiredLevel int16, quality int8) ComputedStats {
	if tpl == nil {
		return ComputedStats{}
	}
	if requiredLevel <= 0 {
		requiredLevel = tpl.RequiredLevel
	}
	if requiredLevel < MinLevel {
		requiredLevel = MinLevel
	}
	if quality < config.QualityCommon {
		quality = tpl.Quality
	}
	if quality < config.QualityCommon {
		quality = config.QualityImmortal
	}
	tier := TierForLevel(requiredLevel)
	scale := QualityScale(quality)
	hp := int32(math.Round(float64(ImmortalBaseHPForTier(tier)) * scale))
	secBP := BaseSecondaryBPForTierQuality(tier, quality)

	out := ComputedStats{
		MaxHP: hp,
	}
	switch tpl.KindIndex {
	case 1:
		out.PhysPenetrate = secBP
	case 2:
		out.DefenseEnhance = secBP
	case 3:
		out.MagDefEnhance = secBP
	case 4:
		out.MagPenetrate = secBP
	case 6:
		out.MaxHP = hp * LianYaoHuBaseHPMultiplier
		out.MaxHPPercent = int32(secBP) * MaxHPPercentBaseMultiplier
	}
	return out
}

// ComputeAppendStats 按法宝模板与追加等级计算追加属性加成
func ComputeAppendStats(tpl *Template, appendLevel int16) ComputedStats {
	if tpl == nil || appendLevel <= 0 {
		return ComputedStats{}
	}
	if appendLevel > MaxAppendLevel {
		appendLevel = MaxAppendLevel
	}
	ap := tpl.AppendPerLevel
	lvl := int32(appendLevel)
	return ComputedStats{
		MaxHPPercent:     ap.MaxHPPercentBP * lvl,
		PhysDamageBonus:  int16(int32(ap.PhysDamageBonusBP) * lvl),
		MagDamageBonus:   int16(int32(ap.MagDamageBonusBP) * lvl),
		DamageBonus:      int16(int32(ap.DamageBonusBP) * lvl),
		PhysPenetrate:    int16(int32(ap.PhysPenetrateBP) * lvl),
		MagPenetrate:     int16(int32(ap.MagPenetrateBP) * lvl),
		PhysDamageReduce: int16(int32(ap.PhysDamageReduceBP) * lvl),
		MagDamageReduce:  int16(int32(ap.MagDamageReduceBP) * lvl),
		DefenseEnhance:   int16(int32(ap.DefenseEnhanceBP) * lvl),
		MagDefEnhance:    int16(int32(ap.MagDefEnhanceBP) * lvl),
		PhysCrit:         int16(int32(ap.PhysCritBP) * lvl),
		MagCrit:          int16(int32(ap.MagCritBP) * lvl),
	}
}

// ClientProtoIDWithAtlas 按种类、品质、图集号与帧号生成客户端 Type 67 法宝原型编号
func ClientProtoIDWithAtlas(kindIdx, quality int8, atlas, frame byte) int32 {
	if kindIdx < 1 {
		kindIdx = 1
	}
	if kindIdx > 9 {
		kindIdx = 9
	}
	q := quality
	if q < config.QualityCommon {
		q = config.QualityCommon
	}
	if q > config.QualityImmortal {
		q = config.QualityImmortal
	}
	if atlas == 0 {
		atlas = IconAtlas
	}
	qDigit := uint32(4 + q)
	unsigned := ProtoIDMinU32 + uint32(kindIdx)*100000 + qDigit*10000 + uint32(atlas)*100 + uint32(frame)
	return int32(unsigned)
}

// ClientProtoID 按种类、品质与帧号生成客户端 Type 67 法宝原型编号，自动匹配对应模板图集
func ClientProtoID(kindIdx, quality int8, frame byte) int32 {
	atlas := IconAtlas
	for _, tpl := range templates {
		if tpl != nil && tpl.KindIndex == kindIdx && tpl.IconAtlas > 0 {
			atlas = tpl.IconAtlas
			break
		}
	}
	return ClientProtoIDWithAtlas(kindIdx, quality, atlas, frame)
}

// ProtoIDForQuality 返回该法宝模板在指定品质下的客户端原型编号
func (tpl *Template) ProtoIDForQuality(quality int8) int32 {
	if tpl == nil {
		return 0
	}
	if quality < config.QualityCommon {
		quality = tpl.Quality
	}
	return ClientProtoIDWithAtlas(tpl.KindIndex, quality, tpl.IconAtlas, tpl.IconFrame)
}

// TemplateKindIndex 返回法宝原型编号对应的种类序号，非受支持法宝返回 0
func TemplateKindIndex(id int32) int8 {
	tpl, ok := GetTemplate(id)
	if !ok || tpl == nil {
		return 0
	}
	return tpl.KindIndex
}

// IsTemplateID 判断物品编号是否落在客户端 Type 67 法宝区间
func IsTemplateID(id int32) bool {
	u := uint32(id)
	return u >= ProtoIDMinU32 && u <= ProtoIDMaxU32
}

// IsSupportedTemplateID 判断模板编号是否属于当前支持的五件法宝（昊天塔、东皇钟、昆仑镜、崆峒印、炼妖壶）
func IsSupportedTemplateID(id int32) bool {
	_, ok := GetTemplate(id)
	return ok
}

// GetTemplate 按模板编号查询法宝配置，兼容同种类的不同品质编码
func GetTemplate(id int32) (*Template, bool) {
	if tpl, ok := templateMap[id]; ok {
		return tpl, true
	}
	if !IsTemplateID(id) {
		return nil, false
	}
	kindIdx := int8((uint32(id) - ProtoIDMinU32) / 100000)
	for _, tpl := range templates {
		if tpl.KindIndex == kindIdx {
			return tpl, true
		}
	}
	return nil, false
}

// AllTemplates 返回全部法宝模板切片副本
func AllTemplates() []*Template {
	out := make([]*Template, len(templates))
	copy(out, templates)
	return out
}

// AllSkillSpecs 返回当前全部法宝祭宝特技列表副本
func AllSkillSpecs() []SkillSpec {
	out := make([]SkillSpec, len(skillSpecs))
	copy(out, skillSpecs)
	return out
}

// SkillSlotStride 同名祭宝特技在多件佩戴时的技能编号步进
const SkillSlotStride int32 = config.FabaoSkillSlotStride

// SkillIDForOccurrence 按同名祭宝特技在已佩戴法宝中的序号返回独立战斗技能编号
func SkillIDForOccurrence(baseID int32, occ int) int32 {
	return config.FabaoSkillIDForOccurrence(baseID, occ)
}

// BaseSkillID 解析祭宝特技编号对应的基础编号与同技能槽位序号
func BaseSkillID(skillID int32) (int32, int, bool) {
	return config.BaseFabaoSkillID(skillID)
}

// GetSkillSpec 按技能编号查询祭宝特技元数据，兼容同名多栏位独立编号
func GetSkillSpec(skillID int32) (SkillSpec, bool) {
	baseID, _, ok := BaseSkillID(skillID)
	if !ok {
		return SkillSpec{}, false
	}
	spec, ok := skillMap[baseID]
	if !ok {
		return SkillSpec{}, false
	}
	spec.SkillID = skillID
	return spec, true
}

// IsSkillID 判断技能编号是否属于祭宝特技
func IsSkillID(skillID int32) bool {
	_, _, ok := BaseSkillID(skillID)
	return ok
}

// FloatingSpriteID 返回法宝在地图上环绕人物的动画资源编号
func FloatingSpriteID(id int32) int32 {
	if tpl, ok := GetTemplate(id); ok && tpl != nil {
		return tpl.FloatingSpriteID
	}
	return 2230000
}

// NextTierLevel 计算当前法宝等级对应的阶数及下一阶目标等级
func NextTierLevel(curLevel int16) (curTier, nextTier int, nextLevel int16, ok bool) {
	if curLevel <= 0 {
		curLevel = MinLevel
	}
	curTier = TierForLevel(curLevel)
	if curTier >= MaxTier {
		return curTier, curTier, MaxLevel, false
	}
	nextTier = curTier + 1
	nextLevel = tierRequiredLevel(nextTier)
	return curTier, nextTier, nextLevel, true
}

// UpgradeCost 计算法宝升级至下一阶所需的法宝打磨石数量（1阶升2阶需 5 个，每阶递增 2 个）
func UpgradeCost(curLevel int16) (curTier, nextTier int, nextLevel int16, polishCost int32, ok bool) {
	curTier, nextTier, nextLevel, ok = NextTierLevel(curLevel)
	if !ok {
		return curTier, curTier, MaxLevel, 0, false
	}
	cost := UpgradePolishCost + int32(curTier-MinTier)*UpgradePolishStep
	return curTier, nextTier, nextLevel, cost, true
}

// AppendCost 计算法宝从当前追加等级提升一级所需的法宝追加石数量与货币消耗
func AppendCost(currentLevel int16) (stoneTier int8, stoneCount int32, coinCost int64, ok bool) {
	if currentLevel < 0 || currentLevel >= MaxAppendLevel {
		return 0, 0, 0, false
	}
	next := currentLevel + 1
	coinCost = int64(next) * AppendCoinStep
	stoneCount = int32(currentLevel/10) + 1
	stoneTier = int8(currentLevel/20) + 1
	if stoneTier > 5 {
		stoneTier = 5
	}
	return stoneTier, stoneCount, coinCost, true
}

// FormatFabaoDisplayTitle 生成带阶数与追加等级后缀的法宝展示标题（如昊天塔·拾伍+55）
func FormatFabaoDisplayTitle(name string, requiredLevel int16, appendLevel int16) string {
	title := name
	if !strings.Contains(title, "·") {
		if tierName := formatTierName(TierForLevel(requiredLevel)); tierName != "" {
			title += "·" + tierName
		}
	}
	if appendLevel > 0 {
		title += fmt.Sprintf("+%d", appendLevel)
	}
	return title
}

// AppendFailDisplayLevel 返回当前追加等级在界面上展示的失败回落等级
func AppendFailDisplayLevel(curLevel int16) int16 {
	if curLevel <= 0 {
		return 0
	}
	if curLevel > MaxAppendLevel {
		return MaxAppendLevel
	}
	if curLevel <= AppendSafeSuccessMaxLevel || curLevel%AppendProtectStep == 0 {
		return curLevel
	}
	return AppendProtectFloor(curLevel)
}

// ShouldBroadcastAppendMilestone 判断法宝追加结果是否需要触发全服喜报（超过50级且达到每5级保底档）
func ShouldBroadcastAppendMilestone(newLevel int16, succeeded bool) bool {
	return succeeded && newLevel > 50 && newLevel%AppendProtectStep == 0
}

// FormatAppendMilestoneBroadcast 生成法宝高阶追加全服综合频道系统喜报文案
func FormatAppendMilestoneBroadcast(playerName, fabaoName string, newLevel int16) string {
	return fmt.Sprintf("*0恭喜玩家%s一掷千金，将法宝%s追加到%d级。", playerName, fabaoName, newLevel)
}

var (
	appendRollMu   sync.RWMutex
	appendRollFunc func() int
)

// SetAppendRollForTest 替换法宝追加随机源并返回恢复函数，供测试注入确定性随机值
func SetAppendRollForTest(fn func() int) func() {
	appendRollMu.Lock()
	prev := appendRollFunc
	appendRollFunc = fn
	appendRollMu.Unlock()
	return func() {
		appendRollMu.Lock()
		appendRollFunc = prev
		appendRollMu.Unlock()
	}
}

// RollAppendChance 生成单次法宝追加随机判定值（0 至 99）
func RollAppendChance() int {
	appendRollMu.RLock()
	fn := appendRollFunc
	appendRollMu.RUnlock()
	if fn != nil {
		return fn()
	}
	return rand.Intn(100)
}

// AppendSuccessRate 返回法宝追加成功率（0-40 级 100%，之后每级降 1%，最低 1%）
func AppendSuccessRate(curLevel int16) int {
	if curLevel <= AppendSafeSuccessMaxLevel {
		return 100
	}
	rate := 100 - int(curLevel-AppendSafeSuccessMaxLevel)
	if rate < 1 {
		return 1
	}
	return rate
}

// AppendProtectFloor 返回当前法宝追加等级对应的每 5 级保底保护下限
func AppendProtectFloor(curLevel int16) int16 {
	if curLevel <= 0 {
		return 0
	}
	return (curLevel / AppendProtectStep) * AppendProtectStep
}

// RollAppendFailureDrop 根据 [0,99] 随机值决定法宝追加失败掉级数（与武魂保持一致）
func RollAppendFailureDrop(roll int) int16 {
	if roll < 50 {
		return 0
	}
	if roll < 75 {
		return 1
	}
	if roll < 95 {
		return 2
	}
	return 3
}

// ResolveAppendRoll 按武魂同款概率与每 5 级保级规则结算一次法宝追加结果
func ResolveAppendRoll(curLevel int16, successRoll, dropRoll int) (newLevel int16, dropped int16, succeeded bool, protected bool) {
	if curLevel < 0 {
		curLevel = 0
	}
	if curLevel >= MaxAppendLevel {
		return MaxAppendLevel, 0, false, true
	}
	rate := AppendSuccessRate(curLevel)
	if rate >= 100 || successRoll < rate {
		return curLevel + 1, 0, true, false
	}
	floor := AppendProtectFloor(curLevel)
	if curLevel%AppendProtectStep == 0 {
		return curLevel, 0, false, true
	}
	rawDrop := RollAppendFailureDrop(dropRoll)
	target := curLevel - rawDrop
	if target < floor {
		target = floor
		protected = true
	}
	return target, curLevel - target, false, protected
}

// RollSkillID 在当前可用祭宝特技（秘祝·归命、秘祝·归心）中随机抽取一项
func RollSkillID() int32 {
	if len(skillSpecs) == 0 {
		return SkillIDGuiMing
	}
	return skillSpecs[rand.Intn(len(skillSpecs))].SkillID
}

// RollEffectCount 根据 [0,99] 随机值返回洗炼词条数量（30% 1条、30% 2条、30% 3条、10% 4条）
func RollEffectCount(roll int) int {
	switch {
	case roll < 30:
		return 1
	case roll < 60:
		return 2
	case roll < 90:
		return 3
	default:
		return 4
	}
}

// RollEffects 随机洗炼 1 至 4 条祭宝特效（包含门派增减伤与对宠物增减伤）
func RollEffects() []EffectEntry {
	count := RollEffectCount(rand.Intn(100))

	type candidate struct {
		kind       string
		targetSect int8
	}
	pool := make([]candidate, 0, 18)
	for sect := int8(1); sect <= 8; sect++ {
		pool = append(pool,
			candidate{kind: EffectKindSectDamageBonus, targetSect: sect},
			candidate{kind: EffectKindSectDamageReduce, targetSect: sect},
		)
	}
	pool = append(pool,
		candidate{kind: EffectKindPetDamageBonus, targetSect: 0},
		candidate{kind: EffectKindPetDamageReduce, targetSect: 0},
	)
	rand.Shuffle(len(pool), func(i, j int) {
		pool[i], pool[j] = pool[j], pool[i]
	})
	if count > len(pool) {
		count = len(pool)
	}

	out := make([]EffectEntry, 0, count)
	for i := 0; i < count; i++ {
		valBP := int16((2 + rand.Intn(5)) * 100)
		out = append(out, EffectEntry{
			Kind:       pool[i].kind,
			TargetSect: pool[i].targetSect,
			ValueBP:    valBP,
		})
	}
	return out
}

// EffectsEqual 判断两组祭宝特效词条是否完全一致（忽略顺序）
func EffectsEqual(a, b []EffectEntry) bool {
	if len(a) != len(b) {
		return false
	}
	if len(a) == 0 {
		return true
	}
	used := make([]bool, len(b))
	for _, ea := range a {
		matched := false
		for j, eb := range b {
			if used[j] {
				continue
			}
			if ea.Kind == eb.Kind && ea.TargetSect == eb.TargetSect && ea.ValueBP == eb.ValueBP {
				used[j] = true
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// RollEffectsAvoiding 随机洗炼祭宝特效，并尽量避开与当前完全相同的词条组合
func RollEffectsAvoiding(prev []EffectEntry) []EffectEntry {
	var rolled []EffectEntry
	for i := 0; i < 8; i++ {
		rolled = RollEffects()
		if !EffectsEqual(rolled, prev) {
			return rolled
		}
	}
	return rolled
}

// RollSkillAndEffectsAvoiding 同步随机洗炼祭宝特技（秘祝·归命 / 秘祝·归心）与门派增减伤特效，并尽量避开与当前完全相同的组合
func RollSkillAndEffectsAvoiding(prevSkillID int32, prevEffects []EffectEntry) (int32, []EffectEntry) {
	var skillID int32
	var rolled []EffectEntry
	for i := 0; i < 8; i++ {
		skillID = RollSkillID()
		rolled = RollEffects()
		if skillID != prevSkillID || !EffectsEqual(rolled, prevEffects) {
			return skillID, rolled
		}
	}
	return skillID, rolled
}

func formatWholeOrTenthPercent(bp int16) string {
	if bp%100 == 0 {
		return fmt.Sprintf("%d%%", bp/100)
	}
	return fmt.Sprintf("%.1f%%", float64(bp)/100.0)
}

var allRandomEffectKinds = []string{
	RandomEffectPhysVsPlayerBonus,
	RandomEffectMagVsPlayerBonus,
	RandomEffectPhysVsPlayerReduce,
	RandomEffectMagVsPlayerReduce,
	RandomEffectPhysVsFrontBonus,
	RandomEffectMagVsFrontBonus,
	RandomEffectPhysVsBackBonus,
	RandomEffectMagVsBackBonus,
	RandomEffectVsFrontReduce,
	RandomEffectVsBackReduce,
}

// AllRandomEffectKinds 返回全部法宝随机特效类型副本
func AllRandomEffectKinds() []string {
	out := make([]string, len(allRandomEffectKinds))
	copy(out, allRandomEffectKinds)
	return out
}

// RollRandomEffects 随机生成 1 至 2 条法宝随机特效（对人物/前排/后排增减伤）
func RollRandomEffects() []RandomEffectEntry {
	count := 1
	if rand.Intn(100) < 60 {
		count = 2
	}
	pool := make([]string, len(allRandomEffectKinds))
	copy(pool, allRandomEffectKinds)
	rand.Shuffle(len(pool), func(i, j int) {
		pool[i], pool[j] = pool[j], pool[i]
	})
	out := make([]RandomEffectEntry, 0, count)
	for i := 0; i < count; i++ {
		valBP := int16((3 + rand.Intn(8)) * 100)
		out = append(out, RandomEffectEntry{
			Kind:    pool[i],
			ValueBP: valBP,
		})
	}
	return out
}

// RandomEffectsEqual 判断两组随机特效是否完全一致（忽略顺序）
func RandomEffectsEqual(a, b []RandomEffectEntry) bool {
	if len(a) != len(b) {
		return false
	}
	used := make([]bool, len(b))
	for _, ea := range a {
		matched := false
		for j, eb := range b {
			if used[j] {
				continue
			}
			if ea.Kind == eb.Kind && ea.ValueBP == eb.ValueBP {
				used[j] = true
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// RollRandomEffectsAvoiding 随机洗炼法宝随机特效，尽量避开与当前完全相同的组合
func RollRandomEffectsAvoiding(prev []RandomEffectEntry) []RandomEffectEntry {
	var rolled []RandomEffectEntry
	for i := 0; i < 8; i++ {
		rolled = RollRandomEffects()
		if !RandomEffectsEqual(rolled, prev) {
			return rolled
		}
	}
	return rolled
}

// FormatRandomEffectLine 将单条随机特效格式化为物品信息展示行
func FormatRandomEffectLine(eff RandomEffectEntry) string {
	pct := formatWholeOrTenthPercent(eff.ValueBP)
	switch eff.Kind {
	case RandomEffectPhysVsPlayerBonus:
		return fmt.Sprintf("物理攻击对人物伤害提升%s", pct)
	case RandomEffectMagVsPlayerBonus:
		return fmt.Sprintf("法术攻击对人物伤害提升%s", pct)
	case RandomEffectPhysVsPlayerReduce:
		return fmt.Sprintf("受人物物理伤害降低%s", pct)
	case RandomEffectMagVsPlayerReduce:
		return fmt.Sprintf("受人物法术伤害降低%s", pct)
	case RandomEffectPhysVsFrontBonus:
		return fmt.Sprintf("物理攻击对前排伤害提升%s", pct)
	case RandomEffectMagVsFrontBonus:
		return fmt.Sprintf("法术攻击对前排伤害提升%s", pct)
	case RandomEffectPhysVsBackBonus:
		return fmt.Sprintf("物理攻击对后排伤害提升%s", pct)
	case RandomEffectMagVsBackBonus:
		return fmt.Sprintf("法术攻击对后排伤害提升%s", pct)
	case RandomEffectVsFrontReduce:
		return fmt.Sprintf("受前排伤害降低%s", pct)
	case RandomEffectVsBackReduce:
		return fmt.Sprintf("受后排伤害降低%s", pct)
	default:
		return ""
	}
}

// FormatEffectLine 将单条祭宝特效格式化为详情文本
func FormatEffectLine(eff EffectEntry) string {
	pct := formatWholeOrTenthPercent(eff.ValueBP)
	switch eff.Kind {
	case EffectKindPetDamageBonus:
		return fmt.Sprintf("对宠物伤害提升%s", pct)
	case EffectKindPetDamageReduce:
		return fmt.Sprintf("受宠物伤害降低%s", pct)
	case EffectKindSectDamageBonus:
		sectName := config.SectShortName(eff.TargetSect)
		if sectName == "" {
			sectName = "全门派"
		}
		return fmt.Sprintf("对%s伤害提升%s", sectName, pct)
	default:
		sectName := config.SectShortName(eff.TargetSect)
		if sectName == "" {
			sectName = "全门派"
		}
		return fmt.Sprintf("对%s免伤提升%s", sectName, pct)
	}
}

// FormatAppendDetailLine 生成法宝追加属性详情行
func FormatAppendDetailLine(tpl *Template, appendLevel int16) string {
	if tpl == nil || appendLevel <= 0 {
		return ""
	}
	ap := ComputeAppendStats(tpl, appendLevel)
	parts := make([]string, 0, 2)
	if ap.PhysDamageBonus > 0 {
		parts = append(parts, fmt.Sprintf("物理伤害+%.1f%%", float64(ap.PhysDamageBonus)/100.0))
	}
	if ap.MagDamageBonus > 0 {
		parts = append(parts, fmt.Sprintf("法术伤害+%.1f%%", float64(ap.MagDamageBonus)/100.0))
	}
	if ap.DamageBonus > 0 {
		parts = append(parts, fmt.Sprintf("全系伤害+%.1f%%", float64(ap.DamageBonus)/100.0))
	}
	if ap.PhysPenetrate > 0 {
		parts = append(parts, fmt.Sprintf("防御忽视+%.1f%%", float64(ap.PhysPenetrate)/100.0))
	}
	if ap.MagPenetrate > 0 {
		parts = append(parts, fmt.Sprintf("法防忽视+%.1f%%", float64(ap.MagPenetrate)/100.0))
	}
	if ap.PhysDamageReduce > 0 {
		parts = append(parts, fmt.Sprintf("物理免伤+%.1f%%", float64(ap.PhysDamageReduce)/100.0))
	}
	if ap.MagDamageReduce > 0 {
		parts = append(parts, fmt.Sprintf("法术免伤+%.1f%%", float64(ap.MagDamageReduce)/100.0))
	}
	if ap.DefenseEnhance > 0 {
		parts = append(parts, fmt.Sprintf("防御强化+%.1f%%", float64(ap.DefenseEnhance)/100.0))
	}
	if ap.MagDefEnhance > 0 {
		parts = append(parts, fmt.Sprintf("法防强化+%.1f%%", float64(ap.MagDefEnhance)/100.0))
	}
	if ap.MaxHPPercent > 0 {
		parts = append(parts, fmt.Sprintf("生命+%.1f%%", float64(ap.MaxHPPercent)/100.0))
	}
	if ap.PhysCrit > 0 && ap.PhysCrit == ap.MagCrit {
		parts = append(parts, fmt.Sprintf("暴击几率+%.1f%%", float64(ap.PhysCrit)/100.0))
	} else {
		if ap.PhysCrit > 0 {
			parts = append(parts, fmt.Sprintf("物理暴击+%.1f%%", float64(ap.PhysCrit)/100.0))
		}
		if ap.MagCrit > 0 {
			parts = append(parts, fmt.Sprintf("法术暴击+%.1f%%", float64(ap.MagCrit)/100.0))
		}
	}
	if len(parts) == 0 {
		return fmt.Sprintf("*9追加：*0追加%d级", appendLevel)
	}
	return fmt.Sprintf("*9追加：*0追加%d级(%s)", appendLevel, strings.Join(parts, ","))
}

// FormatDetailDescription 生成法宝原生详情文本（OpCode 1032）
func FormatDetailDescription(tpl *Template, requiredLevel int16, quality int8, socketCount int8, sockets []config.SocketEntry, appendLevel int16, skillID int32, effects []EffectEntry, randomEffects ...RandomEffectEntry) string {
	if tpl == nil {
		return ""
	}
	if requiredLevel <= 0 {
		requiredLevel = tpl.RequiredLevel
	}
	if quality < config.QualityCommon {
		quality = tpl.Quality
	}
	if quality < config.QualityCommon {
		quality = config.QualityImmortal
	}
	base := ComputeBaseStats(tpl, requiredLevel, quality)
	colorTag := config.QualityColorTag(quality)
	lines := []string{
		tpl.Name,
		"*9位置：*0法宝",
		"*9品质：" + colorTag + config.QualityTierName(quality),
		fmt.Sprintf("*9等级：*0%d", requiredLevel),
		"*9门派：*0不限",
	}

	attrAdded := false
	addAttr := func(text string) {
		if !attrAdded {
			lines = append(lines, "*9属性：*3"+text)
			attrAdded = true
			return
		}
		lines = append(lines, "　　　*3"+text)
	}
	if base.MaxHP > 0 {
		addAttr(fmt.Sprintf("生命 + %d", base.MaxHP))
	}
	if base.MaxHPPercent > 0 {
		addAttr(fmt.Sprintf("生命 + %.1f%%", float64(base.MaxHPPercent)/100.0))
	}
	if base.Speed > 0 {
		addAttr(fmt.Sprintf("速度 + %d", base.Speed))
	}
	if base.PhysPenetrate > 0 {
		addAttr(fmt.Sprintf("防御忽视 + %.1f%%", float64(base.PhysPenetrate)/100.0))
	}
	if base.MagPenetrate > 0 {
		addAttr(fmt.Sprintf("法防忽视 + %.1f%%", float64(base.MagPenetrate)/100.0))
	}
	if base.DefenseEnhance > 0 {
		addAttr(fmt.Sprintf("防御强化 + %.1f%%", float64(base.DefenseEnhance)/100.0))
	}
	if base.MagDefEnhance > 0 {
		addAttr(fmt.Sprintf("法防强化 + %.1f%%", float64(base.MagDefEnhance)/100.0))
	}
	if base.PhysCrit > 0 && base.PhysCrit == base.MagCrit {
		addAttr(fmt.Sprintf("暴击几率 + %.1f%%", float64(base.PhysCrit)/100.0))
	} else {
		if base.PhysCrit > 0 {
			addAttr(fmt.Sprintf("物理暴击 + %.1f%%", float64(base.PhysCrit)/100.0))
		}
		if base.MagCrit > 0 {
			addAttr(fmt.Sprintf("法术暴击 + %.1f%%", float64(base.MagCrit)/100.0))
		}
	}

	if socketCount > 0 || len(sockets) > 0 {
		lines = config.AppendSocketDetailLines(lines, socketCount, sockets)
	}
	if appendLine := FormatAppendDetailLine(tpl, appendLevel); appendLine != "" {
		lines = append(lines, appendLine)
	}

	effSkillID := skillID
	if _, ok := GetSkillSpec(effSkillID); !ok {
		effSkillID = tpl.DefaultSkillID
	}
	if sk, ok := GetSkillSpec(effSkillID); ok {
		lines = append(lines, "*9祭宝特技：*4"+sk.Name)
	}
	if len(effects) > 0 {
		lines = append(lines, "*9祭宝特效：")
		for _, eff := range effects {
			lines = append(lines, "　*4"+FormatEffectLine(eff))
		}
	}
	if len(randomEffects) > 0 {
		lines = append(lines, "*9随机特效：")
		for _, reff := range randomEffects {
			if txt := FormatRandomEffectLine(reff); txt != "" {
				lines = append(lines, "　*4"+txt)
			}
		}
	}
	return strings.Join(lines, "_")
}
