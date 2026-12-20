package config

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
)

// 精羽材料模板编号，对应客户端 5321616.png 第 0 帧
const (
	FeatherTier1ID int32 = -1694954096 // 无符号 2600013200，初级精羽
	FeatherTier2ID int32 = -1694944096 // 无符号 2600023200，中级精羽
	FeatherTier3ID int32 = -1694934096 // 无符号 2600033200，高级精羽
	FeatherTier4ID int32 = -1694924096 // 无符号 2600043200，仙级精羽
	FeatherTier5ID int32 = -1694914096 // 无符号 2600053200，神级精羽
)

// 成品羽毛模板编号，对应客户端 5321616.png 第 0~9 帧
const (
	CraftedFeatherYingCaiID  int32 = -1693964096 // 无符号 2601003200，影彩之羽
	CraftedFeatherGuiQueID   int32 = -1693954095 // 无符号 2601013201，鬼雀之羽
	CraftedFeatherChiBaiID   int32 = -1693944094 // 无符号 2601023202，赤柏之羽
	CraftedFeatherHeiFanID   int32 = -1693934093 // 无符号 2601033203，黑梵之羽
	CraftedFeatherLuoXiangID int32 = -1693924092 // 无符号 2601043204，罗象之羽
	CraftedFeatherJunShengID int32 = -1693914091 // 无符号 2601053205，君圣之羽
	CraftedFeatherYanZhaoID  int32 = -1693904090 // 无符号 2601063206，焰兆之羽
	CraftedFeatherYaoBengID  int32 = -1693894089 // 无符号 2601073207，曜崩之羽
	CraftedFeatherTaoBiID    int32 = -1693884088 // 无符号 2601083208，滔碧之羽
	CraftedFeatherBaJingID   int32 = -1693874087 // 无符号 2601093209，八景之羽
)

// FeatherTemplate 精羽材料模板配置
type FeatherTemplate struct {
	TemplateID           int32
	Name                 string
	Tier                 int8
	TierName             string
	PriceCrystal         int32
	StatScalePct         int32
	CraftAuraCost        int32
	CraftCultivationCost int32
	CraftReserveCost     int64
	CraftExpCost         int64
	Description          string
}

// CraftedFeatherSpec 成品羽毛模板与神级仙品满额基准属性
type CraftedFeatherSpec struct {
	TemplateID  int32
	Name        string
	FrameIndex  int
	PhysAtk     int32
	MagAtk      int32
	PhysDef     int32
	MagDef      int32
	MaxHP       int32
	Description string
}

// CraftedFeatherStats 成品羽毛折算后的战斗属性
type CraftedFeatherStats struct {
	PhysAtk int32
	MagAtk  int32
	PhysDef int32
	MagDef  int32
	MaxHP   int32
}

var featherTemplateList = []*FeatherTemplate{
	{
		TemplateID:           FeatherTier1ID,
		Name:                 "初级精羽",
		Tier:                 1,
		TierName:             "初级",
		PriceCrystal:         10,
		StatScalePct:         20,
		CraftAuraCost:        20000,
		CraftCultivationCost: 200000,
		CraftReserveCost:     200000,
		CraftExpCost:         200000,
		Description:          "羽翼合成材料，泛着微弱灵光的初级精羽，可在羽翼专家处合成成品羽毛",
	},
	{
		TemplateID:           FeatherTier2ID,
		Name:                 "中级精羽",
		Tier:                 2,
		TierName:             "中级",
		PriceCrystal:         20,
		StatScalePct:         40,
		CraftAuraCost:        40000,
		CraftCultivationCost: 400000,
		CraftReserveCost:     400000,
		CraftExpCost:         400000,
		Description:          "羽翼合成材料，灵韵凝实的中级精羽，可在羽翼专家处合成成品羽毛",
	},
	{
		TemplateID:           FeatherTier3ID,
		Name:                 "高级精羽",
		Tier:                 3,
		TierName:             "高级",
		PriceCrystal:         30,
		StatScalePct:         60,
		CraftAuraCost:        60000,
		CraftCultivationCost: 600000,
		CraftReserveCost:     600000,
		CraftExpCost:         600000,
		Description:          "羽翼合成材料，气息醇厚的高级精羽，可在羽翼专家处合成成品羽毛",
	},
	{
		TemplateID:           FeatherTier4ID,
		Name:                 "仙级精羽",
		Tier:                 4,
		TierName:             "仙级",
		PriceCrystal:         40,
		StatScalePct:         80,
		CraftAuraCost:        80000,
		CraftCultivationCost: 800000,
		CraftReserveCost:     800000,
		CraftExpCost:         800000,
		Description:          "羽翼合成材料，萦绕仙灵之气的仙级精羽，可在羽翼专家处合成成品羽毛",
	},
	{
		TemplateID:           FeatherTier5ID,
		Name:                 "神级精羽",
		Tier:                 5,
		TierName:             "神级",
		PriceCrystal:         50,
		StatScalePct:         100,
		CraftAuraCost:        100000,
		CraftCultivationCost: 1000000,
		CraftReserveCost:     1000000,
		CraftExpCost:         1000000,
		Description:          "羽翼合成材料，流转神华的神级精羽，可在羽翼专家处合成满成色成品羽毛",
	},
}

var featherTemplateMap = func() map[int32]*FeatherTemplate {
	m := make(map[int32]*FeatherTemplate, len(featherTemplateList))
	for _, f := range featherTemplateList {
		m[f.TemplateID] = f
	}
	return m
}()

var featherTemplateByTierMap = func() map[int8]*FeatherTemplate {
	m := make(map[int8]*FeatherTemplate, len(featherTemplateList))
	for _, f := range featherTemplateList {
		m[f.Tier] = f
	}
	return m
}()

var craftedFeatherSpecList = []*CraftedFeatherSpec{
	{
		TemplateID:  CraftedFeatherYingCaiID,
		Name:        "影彩之羽",
		FrameIndex:  0,
		PhysDef:     100,
		MaxHP:       750,
		Description: "影子般忽闪忽显的华彩羽毛，但它却没有自己的影子。",
	},
	{
		TemplateID:  CraftedFeatherGuiQueID,
		Name:        "鬼雀之羽",
		FrameIndex:  1,
		MagDef:      175,
		MaxHP:       500,
		Description: "拥有诡异力量的雀鸟羽毛，不时能听到恐怖的哀嚎。",
	},
	{
		TemplateID:  CraftedFeatherChiBaiID,
		Name:        "赤柏之羽",
		FrameIndex:  2,
		PhysDef:     200,
		MagDef:      125,
		Description: "染着赤柏青霜的厚重羽毛，坚韧如铁，双御兼备。",
	},
	{
		TemplateID:  CraftedFeatherHeiFanID,
		Name:        "黑梵之羽",
		FrameIndex:  3,
		PhysAtk:     100,
		PhysDef:     125,
		MaxHP:       165,
		Description: "漆黑梵纹流转的翎羽，攻防与气血兼修。",
	},
	{
		TemplateID:  CraftedFeatherLuoXiangID,
		Name:        "罗象之羽",
		FrameIndex:  4,
		PhysAtk:     100,
		MagDef:      175,
		Description: "细细的羽毛上刻着来自西方极乐的铭文。",
	},
	{
		TemplateID:  CraftedFeatherJunShengID,
		Name:        "君圣之羽",
		FrameIndex:  5,
		PhysAtk:     100,
		MaxHP:       585,
		Description: "形状如令牌一样的羽毛，被金色的光圈围绕着。",
	},
	{
		TemplateID:  CraftedFeatherYanZhaoID,
		Name:        "焰兆之羽",
		FrameIndex:  6,
		MagAtk:      100,
		PhysDef:     175,
		Description: "燃着赤焰瑞兆的灵羽，炽烈法力中暗藏刚韧护持。",
	},
	{
		TemplateID:  CraftedFeatherYaoBengID,
		Name:        "曜崩之羽",
		FrameIndex:  7,
		MagAtk:      100,
		MagDef:      175,
		Description: "此羽毛有双层的光环，里面那一环为褐色外面的为橙色。",
	},
	{
		TemplateID:  CraftedFeatherTaoBiID,
		Name:        "滔碧之羽",
		FrameIndex:  8,
		MagAtk:      100,
		MaxHP:       585,
		Description: "碧波翻涌般盈润的仙羽，蕴藏充沛法威与生机。",
	},
	{
		TemplateID:  CraftedFeatherBaJingID,
		Name:        "八景之羽",
		FrameIndex:  9,
		MagAtk:      100,
		PhysDef:     125,
		MaxHP:       165,
		Description: "汇集八方清景的彩羽，法攻、物防与气血并济。",
	},
}

var craftedFeatherSpecMap = func() map[int32]*CraftedFeatherSpec {
	m := make(map[int32]*CraftedFeatherSpec, len(craftedFeatherSpecList))
	for _, spec := range craftedFeatherSpecList {
		m[spec.TemplateID] = spec
	}
	return m
}()

// GetFeatherTemplate 按模板编号查询精羽配置
func GetFeatherTemplate(templateID int32) (*FeatherTemplate, bool) {
	tpl, ok := featherTemplateMap[templateID]
	return tpl, ok
}

// GetFeatherTemplateByTier 按档位（1~5）查询精羽配置
func GetFeatherTemplateByTier(tier int8) (*FeatherTemplate, bool) {
	tpl, ok := featherTemplateByTierMap[tier]
	return tpl, ok
}

// IsFeatherTemplateID 判断模板编号是否属于精羽道具
func IsFeatherTemplateID(templateID int32) bool {
	_, ok := featherTemplateMap[templateID]
	return ok
}

// AllFeatherTemplates 返回五档精羽模板切片副本
func AllFeatherTemplates() []*FeatherTemplate {
	out := make([]*FeatherTemplate, len(featherTemplateList))
	copy(out, featherTemplateList)
	return out
}

// FormatFeatherDetailDescription 生成精羽在商店或背包中的详情文本（OpCode 1032）
func FormatFeatherDetailDescription(tpl *FeatherTemplate, count int32) string {
	if tpl == nil {
		return ""
	}
	lines := []string{
		tpl.Name,
		"*9位置：*0随身",
		fmt.Sprintf("*9品阶：*0%s", tpl.TierName),
	}
	if tpl.StatScalePct > 0 {
		lines = append(lines, fmt.Sprintf("*9属性成色：*0%d%%", tpl.StatScalePct))
	}
	if tpl.CraftAuraCost > 0 || tpl.CraftCultivationCost > 0 || tpl.CraftReserveCost > 0 || tpl.CraftExpCost > 0 {
		lines = append(lines, fmt.Sprintf("*9合成消耗：*0灵气 %d / 修为 %d / 储备金 %d / 经验 %d",
			tpl.CraftAuraCost, tpl.CraftCultivationCost, tpl.CraftReserveCost, tpl.CraftExpCost))
	}
	if count > 0 {
		lines = append(lines, fmt.Sprintf("*9数量：*0%d", count))
	}
	lines = append(lines, "*9描述：*0"+tpl.Description)
	return strings.Join(lines, "_")
}

// GetCraftedFeatherSpec 按模板编号查询成品羽毛配置
func GetCraftedFeatherSpec(templateID int32) (*CraftedFeatherSpec, bool) {
	spec, ok := craftedFeatherSpecMap[templateID]
	return spec, ok
}

// IsCraftedFeatherTemplateID 判断模板编号是否属于成品羽毛
func IsCraftedFeatherTemplateID(templateID int32) bool {
	_, ok := craftedFeatherSpecMap[templateID]
	return ok
}

// AllCraftedFeatherSpecs 返回十种成品羽毛配置切片副本
func AllCraftedFeatherSpecs() []*CraftedFeatherSpec {
	out := make([]*CraftedFeatherSpec, len(craftedFeatherSpecList))
	copy(out, craftedFeatherSpecList)
	return out
}

// RollCraftedFeatherSpec 等概率随机抽取一种成品羽毛模板（r 为 nil 时使用全局随机源）
func RollCraftedFeatherSpec(r *rand.Rand) *CraftedFeatherSpec {
	idx := intNWithRand(r, len(craftedFeatherSpecList))
	return craftedFeatherSpecList[idx]
}

// RollCraftedFeatherQuality 按仙品 10%、精品 50%、上品 25%、良品 15% 抽取成品羽毛品质
func RollCraftedFeatherQuality(r *rand.Rand) int8 {
	roll := intNWithRand(r, 100)
	switch {
	case roll < 10:
		return QualityImmortal
	case roll < 60:
		return QualityExquisite
	case roll < 85:
		return QualityFine
	default:
		return QualityGood
	}
}

// CraftedFeatherQualityPct 返回成品羽毛品质对应的属性折算百分比（仙品 100、精品 80、上品 60、良品 40）
func CraftedFeatherQualityPct(qualityTier int8) int32 {
	switch {
	case qualityTier >= QualityImmortal:
		return 100
	case qualityTier == QualityExquisite:
		return 80
	case qualityTier == QualityFine:
		return 60
	default:
		return 40
	}
}

func featherMaterialScalePct(materialTier int8) int32 {
	if materialTier < 1 {
		materialTier = 1
	} else if materialTier > 5 {
		materialTier = 5
	}
	if tpl, ok := featherTemplateByTierMap[materialTier]; ok && tpl != nil && tpl.StatScalePct > 0 {
		return tpl.StatScalePct
	}
	return int32(materialTier) * 20
}

func scaleCraftedFeatherStat(base int32, materialScalePct int32, qualityPct int32) int32 {
	if base <= 0 {
		return 0
	}
	val := int32(math.Round(float64(base) * float64(materialScalePct) * float64(qualityPct) / 10000.0))
	if val < 1 {
		val = 1
	}
	return val
}

// ComputeCraftedFeatherBaseStats 计算成品羽毛在指定精羽档位与品质下的基础属性（不含资质）
func ComputeCraftedFeatherBaseStats(spec *CraftedFeatherSpec, materialTier int8, qualityTier int8) CraftedFeatherStats {
	if spec == nil {
		return CraftedFeatherStats{}
	}
	matPct := featherMaterialScalePct(materialTier)
	qualPct := CraftedFeatherQualityPct(qualityTier)
	return CraftedFeatherStats{
		PhysAtk: scaleCraftedFeatherStat(spec.PhysAtk, matPct, qualPct),
		MagAtk:  scaleCraftedFeatherStat(spec.MagAtk, matPct, qualPct),
		PhysDef: scaleCraftedFeatherStat(spec.PhysDef, matPct, qualPct),
		MagDef:  scaleCraftedFeatherStat(spec.MagDef, matPct, qualPct),
		MaxHP:   scaleCraftedFeatherStat(spec.MaxHP, matPct, qualPct),
	}
}

type featherStatDescriptor struct {
	key  string
	name string
	val  int32
}

func collectCraftedFeatherNonZeroStats(stats CraftedFeatherStats) []featherStatDescriptor {
	candidates := []featherStatDescriptor{
		{key: "phys_atk", name: "攻击", val: stats.PhysAtk},
		{key: "mag_atk", name: "法攻", val: stats.MagAtk},
		{key: "phys_def", name: "物防", val: stats.PhysDef},
		{key: "mag_def", name: "法防", val: stats.MagDef},
		{key: "max_hp", name: "气血", val: stats.MaxHP},
	}
	out := make([]featherStatDescriptor, 0, len(candidates))
	for _, c := range candidates {
		if c.val > 0 {
			out = append(out, c)
		}
	}
	return out
}

// CollectCraftedFeatherQualStats 返回成品羽毛规格中可鉴定的基础属性列表
func CollectCraftedFeatherQualStats(spec *CraftedFeatherSpec) []QualStatOption {
	if spec == nil {
		return make([]QualStatOption, 0)
	}
	descs := collectCraftedFeatherNonZeroStats(CraftedFeatherStats{
		PhysAtk: spec.PhysAtk,
		MagAtk:  spec.MagAtk,
		PhysDef: spec.PhysDef,
		MagDef:  spec.MagDef,
		MaxHP:   spec.MaxHP,
	})
	out := make([]QualStatOption, 0, len(descs))
	for _, d := range descs {
		out = append(out, QualStatOption{Key: d.key, Name: d.name})
	}
	return out
}

// RollCraftedFeatherQualifications 按装备资质规则为成品羽毛非零属性生成同档位资质词条
func RollCraftedFeatherQualifications(spec *CraftedFeatherSpec, qualityTier int8, r *rand.Rand) []QualificationEntry {
	if spec == nil {
		return nil
	}
	descriptors := collectCraftedFeatherNonZeroStats(CraftedFeatherStats{
		PhysAtk: spec.PhysAtk,
		MagAtk:  spec.MagAtk,
		PhysDef: spec.PhysDef,
		MagDef:  spec.MagDef,
		MaxHP:   spec.MaxHP,
	})
	if len(descriptors) == 0 {
		return nil
	}
	sharedTier := RollQualificationTierWithRand(qualityTier, r)
	result := make([]QualificationEntry, 0, len(descriptors))
	for _, desc := range descriptors {
		result = append(result, QualificationEntry{
			StatKey:  desc.key,
			StatName: desc.name,
			TierName: sharedTier,
			Percent:  RollQualificationPercentForTierWithRand(sharedTier, r),
		})
	}
	return result
}

func applyFeatherQualBonus(base int32, pct int16) int32 {
	if base <= 0 || pct <= 0 {
		return base
	}
	bonus := int32(math.Round(float64(base) * float64(pct) / 100.0))
	if bonus < 1 {
		bonus = 1
	}
	return base + bonus
}

// ComputeCraftedFeatherFinalStats 在基础属性上叠加资质百分比计算成品羽毛最终属性
func ComputeCraftedFeatherFinalStats(spec *CraftedFeatherSpec, materialTier int8, qualityTier int8, quals []QualificationEntry) CraftedFeatherStats {
	total := ComputeCraftedFeatherBaseStats(spec, materialTier, qualityTier)
	for _, q := range quals {
		switch q.StatKey {
		case "phys_atk":
			total.PhysAtk = applyFeatherQualBonus(total.PhysAtk, q.Percent)
		case "mag_atk":
			total.MagAtk = applyFeatherQualBonus(total.MagAtk, q.Percent)
		case "phys_def":
			total.PhysDef = applyFeatherQualBonus(total.PhysDef, q.Percent)
		case "mag_def":
			total.MagDef = applyFeatherQualBonus(total.MagDef, q.Percent)
		case "max_hp":
			total.MaxHP = applyFeatherQualBonus(total.MaxHP, q.Percent)
		}
	}
	return total
}

// FormatDetailLines 将成品羽毛属性格式化为详情行（如“攻击 +100”）
func (s CraftedFeatherStats) FormatDetailLines() []string {
	descriptors := collectCraftedFeatherNonZeroStats(s)
	lines := make([]string, 0, len(descriptors))
	for _, d := range descriptors {
		lines = append(lines, fmt.Sprintf("%s +%d", d.name, d.val))
	}
	return lines
}

// FormatCraftedFeatherDetailDescription 生成成品羽毛详情文本（OpCode 1032）
func FormatCraftedFeatherDetailDescription(spec *CraftedFeatherSpec, materialTier int8, qualityTier int8, quals []QualificationEntry, creatorName string) string {
	if spec == nil {
		return ""
	}
	normQuality := qualityTier
	if normQuality < QualityGood {
		normQuality = QualityGood
	} else if normQuality > QualityImmortal {
		normQuality = QualityImmortal
	}

	lines := make([]string, 0, 12)
	lines = append(lines, spec.Name)
	lines = append(lines, "*9位置：*0羽毛")
	lines = append(lines, "*9品质："+QualityColorTag(normQuality)+QualityTierName(normQuality))

	baseStats := ComputeCraftedFeatherBaseStats(spec, materialTier, normQuality)
	attrLines := baseStats.FormatDetailLines()
	for i, attrText := range attrLines {
		if i == 0 {
			lines = append(lines, "*9属性：*3"+attrText)
		} else {
			lines = append(lines, "　　　*3"+attrText)
		}
	}

	for i, q := range quals {
		if i == 0 {
			lines = append(lines, fmt.Sprintf("*9资质：*6%s %s +%d%%", q.StatName, q.TierName, q.Percent))
		} else {
			lines = append(lines, fmt.Sprintf("　　　*6%s %s +%d%%", q.StatName, q.TierName, q.Percent))
		}
	}

	if spec.Description != "" {
		lines = append(lines, "*9描述：*0"+spec.Description)
	}
	if creator := strings.TrimSpace(creatorName); creator != "" {
		lines = append(lines, "*5由"+creator+"制造")
	}

	return strings.Join(lines, "_")
}
