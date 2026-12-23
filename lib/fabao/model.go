package fabao

import (
	"fmt"
	"math"
	"math/rand"
	"strings"

	"tw_wind/config"
)

// 法宝 Type 67 编号区间、默认模板、特技映射与养成常量
const (
	ProtoIDMinU32 uint32 = 2700000000
	ProtoIDMaxU32 uint32 = 2799999999

	IconAtlas byte = 36

	TemplateHaoTianTaID  int32 = -1594773693 // 无符号 2700193603，昊天塔（5361616 第 3 帧）
	TemplateDongHuangID  int32 = -1594673694 // 无符号 2700293602，东皇钟（5361616 第 2 帧）
	TemplateKunLunJingID int32 = -1594573696 // 无符号 2700393600，昆仑镜（5361616 第 0 帧）

	SkillIDHaoTian int32 = config.FabaoSkillIDHaoTian
	SkillIDDongHu  int32 = config.FabaoSkillIDDongHu
	SkillIDKunLun  int32 = config.FabaoSkillIDKunLun

	EquipSlotCount int = 3

	MinTier  int   = 1
	MaxTier  int   = 25
	MinLevel int16 = 23
	MaxLevel int16 = 120

	MaxAppendLevel       int16 = 120
	AppendStatBPPerLevel int16 = 10 // 万分比，每级 +0.1%
	AppendCoinStep       int64 = 3000

	ReforgeAuraCost int32 = 500
	ReforgeCoinCost int64 = 10000

	EffectKindSectDamageReduce = "sect_damage_reduce"
	EffectKindSectDamageBonus  = "sect_damage_bonus"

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
	ValueBP    int16  `json:"value_bp"` // 万分比，如 200 代表 2.0%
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
	PhysCritBP         int16
	MagCritBP          int16
}

// ComputedStats 法宝计算后的基础或追加属性集合（百分比字段均为万分比）
type ComputedStats struct {
	MaxHP            int32
	Speed            int16
	PhysPenetrate    int16
	MagPenetrate     int16
	DefenseEnhance   int16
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
		SkillID:     SkillIDHaoTian,
		Name:        "秘祝·归命",
		Description: "恢复己方单体气血并施加护佑减伤，持续3回合",
		IconID:      53603,
		CostMP:      80,
		Cooldown:    0,
		Group:       1,
	},
	{
		SkillID:     SkillIDDongHu,
		Name:        "钟鸣·镇魂",
		Description: "为己方全体施加镇魂护体，降低所受伤害，持续3回合",
		IconID:      53602,
		CostMP:      100,
		Cooldown:    0,
		Group:       1,
	},
	{
		SkillID:     SkillIDKunLun,
		Name:        "镜花·破虚",
		Description: "唤出昆仑镜芒攻击敌方最多3个目标",
		IconID:      53600,
		CostMP:      100,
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
		IconFrame:        3,
		FloatingSpriteID: 2230000,
		MaxSockets:       config.MaxEquipmentSockets,
		PriceCrystal:     200,
		Description:      "物理向赤炎宝塔法宝，提供生命与防御忽视，追加提升物理伤害与防御忽视。",
		DefaultSkillID:   SkillIDHaoTian,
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
		IconFrame:        2,
		FloatingSpriteID: 2220000,
		MaxSockets:       config.MaxEquipmentSockets,
		PriceCrystal:     200,
		Description:      "防御向古铜钟鸣法宝，提供生命与防御强化，追加提升物理免伤与法术免伤。",
		DefaultSkillID:   SkillIDDongHu,
		DefaultEffects:   []EffectEntry{{Kind: EffectKindSectDamageReduce, TargetSect: 1, ValueBP: 300}},
		AppendPerLevel: AppendStatPerLevel{
			PhysDamageReduceBP: AppendStatBPPerLevel,
			MagDamageReduceBP:  AppendStatBPPerLevel,
		},
	},
	{
		TemplateID:       TemplateKunLunJingID,
		KindIndex:        3,
		Name:             "昆仑镜",
		Quality:          config.QualityImmortal,
		RequiredLevel:    100,
		IconFrame:        0,
		FloatingSpriteID: 2240000,
		MaxSockets:       config.MaxEquipmentSockets,
		PriceCrystal:     200,
		Description:      "法师向紫芒仙镜法宝，提供生命与法防忽视，追加提升法术伤害与法防忽视。",
		DefaultSkillID:   SkillIDKunLun,
		DefaultEffects:   []EffectEntry{{Kind: EffectKindSectDamageBonus, TargetSect: 5, ValueBP: 300}},
		AppendPerLevel: AppendStatPerLevel{
			MagDamageBonusBP: AppendStatBPPerLevel,
			MagPenetrateBP:   AppendStatBPPerLevel,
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
		out.MagPenetrate = secBP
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
		PhysDamageBonus:  int16(int32(ap.PhysDamageBonusBP) * lvl),
		MagDamageBonus:   int16(int32(ap.MagDamageBonusBP) * lvl),
		DamageBonus:      int16(int32(ap.DamageBonusBP) * lvl),
		PhysPenetrate:    int16(int32(ap.PhysPenetrateBP) * lvl),
		MagPenetrate:     int16(int32(ap.MagPenetrateBP) * lvl),
		PhysDamageReduce: int16(int32(ap.PhysDamageReduceBP) * lvl),
		MagDamageReduce:  int16(int32(ap.MagDamageReduceBP) * lvl),
		PhysCrit:         int16(int32(ap.PhysCritBP) * lvl),
		MagCrit:          int16(int32(ap.MagCritBP) * lvl),
	}
}

// ClientProtoID 按种类、品质与 5361616 帧号生成客户端 Type 67 法宝原型编号
func ClientProtoID(kindIdx, quality int8, frame byte) int32 {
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
	qDigit := uint32(4 + q)
	unsigned := ProtoIDMinU32 + uint32(kindIdx)*100000 + qDigit*10000 + uint32(IconAtlas)*100 + uint32(frame)
	return int32(unsigned)
}

// IsTemplateID 判断物品编号是否落在客户端 Type 67 法宝区间
func IsTemplateID(id int32) bool {
	u := uint32(id)
	return u >= ProtoIDMinU32 && u <= ProtoIDMaxU32
}

// IsSupportedTemplateID 判断模板编号是否属于当前保留的法宝（昊天塔、东皇钟、昆仑镜）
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

// GetSkillSpec 按技能编号查询祭宝特技元数据
func GetSkillSpec(skillID int32) (SkillSpec, bool) {
	spec, ok := skillMap[skillID]
	return spec, ok
}

// IsSkillID 判断技能编号是否属于祭宝特技
func IsSkillID(skillID int32) bool {
	_, ok := skillMap[skillID]
	return ok
}

// FloatingSpriteID 返回法宝在地图上环绕人物的动画资源编号
func FloatingSpriteID(id int32) int32 {
	if tpl, ok := GetTemplate(id); ok && tpl != nil {
		return tpl.FloatingSpriteID
	}
	return 2230000
}

// AppendCost 计算法宝从当前追加等级提升一级所需的火精等阶、数量与货币消耗
func AppendCost(currentLevel int16) (fireTier int8, fireCount int32, coinCost int64, ok bool) {
	if currentLevel < 0 || currentLevel >= MaxAppendLevel {
		return 0, 0, 0, false
	}
	next := currentLevel + 1
	coinCost = int64(next) * AppendCoinStep
	switch {
	case next <= 20:
		return 1, 1, coinCost, true
	case next <= 40:
		return 2, 1, coinCost, true
	case next <= 60:
		return 3, 1, coinCost, true
	case next <= 80:
		return 4, 1, coinCost, true
	default:
		return 5, 1, coinCost, true
	}
}

// RollEffects 随机洗炼 1 至 2 条祭宝门派增减伤特效
func RollEffects() []EffectEntry {
	count := 1
	if rand.Intn(100) < 45 {
		count = 2
	}
	used := make(map[string]bool, count)
	out := make([]EffectEntry, 0, count)
	for len(out) < count {
		kind := EffectKindSectDamageReduce
		if rand.Intn(2) == 1 {
			kind = EffectKindSectDamageBonus
		}
		sect := int8(1 + rand.Intn(8))
		key := fmt.Sprintf("%s:%d", kind, sect)
		if used[key] {
			continue
		}
		used[key] = true
		valBP := int16((2 + rand.Intn(5)) * 100)
		out = append(out, EffectEntry{
			Kind:       kind,
			TargetSect: sect,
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

// FormatEffectLine 将单条祭宝特效格式化为详情文本
func FormatEffectLine(eff EffectEntry) string {
	sectName := config.SectShortName(eff.TargetSect)
	if sectName == "" {
		sectName = "全门派"
	}
	pct := float64(eff.ValueBP) / 100.0
	if eff.Kind == EffectKindSectDamageBonus {
		return fmt.Sprintf("对%s伤害提升%.1f%%", sectName, pct)
	}
	return fmt.Sprintf("对%s免伤提升%.1f%%", sectName, pct)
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
func FormatDetailDescription(tpl *Template, requiredLevel int16, quality int8, socketCount int8, sockets []config.SocketEntry, appendLevel int16, skillID int32, effects []EffectEntry) string {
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
	if effSkillID <= 0 {
		effSkillID = tpl.DefaultSkillID
	}
	if sk, ok := GetSkillSpec(effSkillID); ok {
		lines = append(lines, "*9祭宝特技：*4"+sk.Name)
	}
	if len(effects) > 0 {
		for i, eff := range effects {
			if i == 0 {
				lines = append(lines, "*9祭宝特效：*4"+FormatEffectLine(eff))
			} else {
				lines = append(lines, "　　　　　*4"+FormatEffectLine(eff))
			}
		}
	} else if tpl.Description != "" {
		lines = append(lines, "*9描述：*0"+tpl.Description)
	}
	return strings.Join(lines, "_")
}
