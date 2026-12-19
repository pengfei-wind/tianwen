package config

import (
	"fmt"
	"strings"
)

// 一等打造材料模板编号（无符号值位于客户端合成/分解区间 2410012100..2418462508）
const (
	MaterialSilverTier1ID  int32 = -1884955196 // 无符号 2410012100，一等纯银
	MaterialIronTier1ID    int32 = -1884855195 // 无符号 2410112101，一等玄铁
	MaterialWoodTier1ID    int32 = -1884755194 // 无符号 2410212102，一等灵木
	MaterialSilkTier1ID    int32 = -1884655193 // 无符号 2410312103，一等云锦
	MaterialLeatherTier1ID int32 = -1884555192 // 无符号 2410412104，一等兽皮

	// 青铜锻造材料模板编号（对应 5211616.png 第 0 帧，支持一至六等融合与 1 拆 3 分解）
	MaterialBronzeTier1ID int32 = -1884455196 // 无符号 2410512100，一等青铜
	MaterialBronzeTier2ID int32 = -1884445196 // 无符号 2410522100，二等青铜
	MaterialBronzeTier3ID int32 = -1884435196 // 无符号 2410532100，三等青铜
	MaterialBronzeTier4ID int32 = -1884425196 // 无符号 2410542100，四等青铜
	MaterialBronzeTier5ID int32 = -1884415196 // 无符号 2410552100，五等青铜
	MaterialBronzeTier6ID int32 = -1884405196 // 无符号 2410562100，六等青铜

	// 火精追加材料模板编号（对应 5251616.png 第 6 帧，atlas=25, frame=6，用于装备追加）
	MaterialFireEssenceTier1ID int32 = -1884354790 // 无符号 2410612506，一等火精
	MaterialFireEssenceTier2ID int32 = -1884344790 // 无符号 2410622506，二等火精
	MaterialFireEssenceTier3ID int32 = -1884334790 // 无符号 2410632506，三等火精
	MaterialFireEssenceTier4ID int32 = -1884324790 // 无符号 2410642506，四等火精
	MaterialFireEssenceTier5ID int32 = -1884314790 // 无符号 2410652506，五等火精
)

// MaterialTemplate 可合成与分解的打造材料模板配置
type MaterialTemplate struct {
	TemplateID  int32
	Family      string
	Tier        int8
	MaxTier     int8
	Name        string
	Description string
}

type materialFamilySpec struct {
	baseU32 uint32
	family  string
	maxTier int8
	usage   string
}

var materialTierLabels = [7]string{
	"一等", "二等", "三等", "四等", "五等", "六等", "七等",
}

var materialFamilySpecs = []materialFamilySpec{
	{baseU32: 2410002100, family: "纯银", maxTier: 7, usage: "精炼饰品与兵刃的银质灵材"},
	{baseU32: 2410102101, family: "玄铁", maxTier: 7, usage: "锻造重甲与神兵的玄铁矿材"},
	{baseU32: 2410202102, family: "灵木", maxTier: 7, usage: "雕琢法杖与长弓的灵木良材"},
	{baseU32: 2410302103, family: "云锦", maxTier: 7, usage: "缝制法袍与披风的云锦织材"},
	{baseU32: 2410402104, family: "兽皮", maxTier: 7, usage: "鞣制护腕与战靴的坚韧皮材"},
	{baseU32: 2410502100, family: "青铜", maxTier: 6, usage: "在装备锻造大师处锻造各部位神装的青铜灵材"},
	{baseU32: 2410602506, family: "火精", maxTier: 5, usage: "在天工铸造师处进行装备追加的炽焰灵材"},
}

var (
	materialTemplateList []*MaterialTemplate
	materialTemplateMap  map[int32]*MaterialTemplate
	bronzeByTierMap      map[int8]*MaterialTemplate
	fireEssenceByTierMap map[int8]*MaterialTemplate
)

func init() {
	materialTemplateList = make([]*MaterialTemplate, 0, len(materialFamilySpecs)*7)
	materialTemplateMap = make(map[int32]*MaterialTemplate, len(materialFamilySpecs)*7)
	bronzeByTierMap = make(map[int8]*MaterialTemplate, 6)
	fireEssenceByTierMap = make(map[int8]*MaterialTemplate, 5)

	for _, fam := range materialFamilySpecs {
		maxTier := fam.maxTier
		if maxTier <= 0 || maxTier > int8(len(materialTierLabels)) {
			maxTier = int8(len(materialTierLabels))
		}
		for idx := 0; idx < int(maxTier); idx++ {
			tier := int8(idx + 1)
			tierLabel := materialTierLabels[idx]
			tplID := int32(fam.baseU32 + uint32(tier)*10000)
			desc := fmt.Sprintf("%s%s，%s，可在长安材料合成处合成为更高一等", tierLabel, fam.family, fam.usage)
			if tier >= maxTier {
				desc = fmt.Sprintf("%s%s，%s，已达最高等阶，可在长安材料合成处分解为低一等材料", tierLabel, fam.family, fam.usage)
			}
			tpl := &MaterialTemplate{
				TemplateID:  tplID,
				Family:      fam.family,
				Tier:        tier,
				MaxTier:     maxTier,
				Name:        tierLabel + fam.family,
				Description: desc,
			}
			materialTemplateList = append(materialTemplateList, tpl)
			materialTemplateMap[tplID] = tpl
			if fam.family == "青铜" {
				bronzeByTierMap[tier] = tpl
			} else if fam.family == "火精" {
				fireEssenceByTierMap[tier] = tpl
			}
		}
	}
}

// GetFireEssenceTemplateByTier 按火精等阶（1~5）查询对应火精模板
func GetFireEssenceTemplateByTier(tier int8) (*MaterialTemplate, bool) {
	tpl, ok := fireEssenceByTierMap[tier]
	return tpl, ok
}

// IsFireEssenceTemplateID 判断模板编号是否属于火精追加材料
func IsFireEssenceTemplateID(templateID int32) bool {
	tpl, ok := materialTemplateMap[templateID]
	return ok && tpl != nil && tpl.Family == "火精"
}

// FireEssenceTierOfTemplateID 返回火精模板对应的等阶（1~5）
func FireEssenceTierOfTemplateID(templateID int32) (int8, bool) {
	tpl, ok := materialTemplateMap[templateID]
	if !ok || tpl == nil || tpl.Family != "火精" {
		return 0, false
	}
	return tpl.Tier, true
}

// GetBronzeTemplateByTier 按青铜等阶（1~6）查询对应青铜模板
func GetBronzeTemplateByTier(tier int8) (*MaterialTemplate, bool) {
	tpl, ok := bronzeByTierMap[tier]
	return tpl, ok
}

// IsBronzeTemplateID 判断模板编号是否属于青铜锻造材料
func IsBronzeTemplateID(templateID int32) bool {
	tpl, ok := materialTemplateMap[templateID]
	return ok && tpl != nil && tpl.Family == "青铜"
}

// BronzeTierOfTemplateID 返回青铜模板对应的等阶（1~6）
func BronzeTierOfTemplateID(templateID int32) (int8, bool) {
	tpl, ok := materialTemplateMap[templateID]
	if !ok || tpl == nil || tpl.Family != "青铜" {
		return 0, false
	}
	return tpl.Tier, true
}

// GetMaterialTemplate 按模板编号查询打造材料配置
func GetMaterialTemplate(templateID int32) (*MaterialTemplate, bool) {
	tpl, ok := materialTemplateMap[templateID]
	return tpl, ok
}

// IsMaterialTemplateID 判断模板编号是否属于打造材料
func IsMaterialTemplateID(templateID int32) bool {
	_, ok := materialTemplateMap[templateID]
	return ok
}

// AllMaterialTemplates 返回所有打造材料模板切片副本
func AllMaterialTemplates() []*MaterialTemplate {
	out := make([]*MaterialTemplate, len(materialTemplateList))
	copy(out, materialTemplateList)
	return out
}

// FormatMaterialDetailDescription 生成打造材料在背包中的详情文本（OpCode 1032）
func FormatMaterialDetailDescription(tpl *MaterialTemplate, count int32) string {
	if tpl == nil {
		return ""
	}
	lines := []string{
		tpl.Name,
		"*9位置：*0材料",
		fmt.Sprintf("*9等阶：*0%d等", tpl.Tier),
		fmt.Sprintf("*9类别：*0%s", tpl.Family),
	}
	if count > 0 {
		lines = append(lines, fmt.Sprintf("*9数量：*0%d", count))
	}
	lines = append(lines, "*9描述：*0"+tpl.Description)
	return strings.Join(lines, "_")
}

// SynthSuccessRate 根据单次合成投入的材料数量返回成功率百分比
func SynthSuccessRate(baseCount int16) (int, bool) {
	switch baseCount {
	case 3:
		return 60, true
	case 4:
		return 80, true
	case 5:
		return 100, true
	default:
		return 0, false
	}
}

// GetSynthNextTemplate 查询灵石或打造材料升阶后的目标模板编号、名称与是否进材料背包
func GetSynthNextTemplate(templateID int32) (nextID int32, nextName string, isMaterialBag bool, ok bool) {
	if gemTpl, found := GetGemTemplate(templateID); found && gemTpl != nil {
		if gemTpl.Level < 1 || gemTpl.Level >= 9 {
			return 0, "", false, false
		}
		candidateID := int32(uint32(gemTpl.TemplateID) + 10000)
		if nextGem, exists := GetGemTemplate(candidateID); exists && nextGem != nil {
			return nextGem.TemplateID, nextGem.Name, false, true
		}
		return 0, "", false, false
	}

	if matTpl, found := GetMaterialTemplate(templateID); found && matTpl != nil {
		maxTier := matTpl.MaxTier
		if maxTier <= 0 {
			maxTier = 7
		}
		if matTpl.Tier < 1 || matTpl.Tier >= maxTier {
			return 0, "", true, false
		}
		candidateID := int32(uint32(matTpl.TemplateID) + 10000)
		if nextMat, exists := GetMaterialTemplate(candidateID); exists && nextMat != nil {
			return nextMat.TemplateID, nextMat.Name, true, true
		}
		return 0, "", true, false
	}

	return 0, "", false, false
}

// GetDecompPrevTemplate 查询二至最高等打造材料分解后的低一等目标模板编号与名称
func GetDecompPrevTemplate(templateID int32) (prevID int32, prevName string, ok bool) {
	matTpl, found := GetMaterialTemplate(templateID)
	if !found || matTpl == nil {
		return 0, "", false
	}
	maxTier := matTpl.MaxTier
	if maxTier <= 0 {
		maxTier = 7
	}
	if matTpl.Tier < 2 || matTpl.Tier > maxTier {
		return 0, "", false
	}
	candidateID := int32(uint32(matTpl.TemplateID) - 10000)
	if prevMat, exists := GetMaterialTemplate(candidateID); exists && prevMat != nil {
		return prevMat.TemplateID, prevMat.Name, true
	}
	return 0, "", false
}
