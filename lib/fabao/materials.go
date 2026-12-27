package fabao

import (
	"fmt"
	"strings"

	"tw_wind/config"
)

// 法宝专用材料模板编号（均位于 23XXXXXXXX 随身道具区间，不参与材料合成与分解）
const (
	// 法宝砂（对应 5311616.png 第 7 帧，按 1~4 等区分品质框，不可合成）
	SandTier1ID int32 = -1994804189 // 无符号 2300163107，一等法宝砂（良品框）
	SandTier2ID int32 = -1994694189 // 无符号 2300273107，二等法宝砂（上品框）
	SandTier3ID int32 = -1994584189 // 无符号 2300383107，三等法宝砂（精品框）
	SandTier4ID int32 = -1994474189 // 无符号 2300493107，四等法宝砂（仙品框）

	// 法宝打磨石（对应 5211616.png 第 8 帧，每次制造法宝消耗 50 个）
	PolishStoneID int32 = -1994465188 // 无符号 2300502108，法宝打磨石

	// 法宝追加石（对应 5251616.png 第 4 帧，用于法宝追加升阶）
	AppendStoneID int32 = -1994364792 // 无符号 2300602504，法宝追加石

	CraftSandCost            int32 = 1
	CraftPolishStoneCost     int32 = 50
	ChangeTemplatePolishCost int32 = 99
	QualitySandCost          int32 = 1
	UpgradePolishCost        int32 = 5
	UpgradePolishStep        int32 = 2
)

// MaterialSpec 法宝专用材料模板配置
type MaterialSpec struct {
	TemplateID         int32
	Name               string
	Tier               int8 // 法宝砂为 1..4，打磨石与追加石为 0
	TargetQuality      int8 // 法宝砂对应的目标品质（2良品..5仙品）
	Quality            int8 // 材料自身显示品质
	PriceTongBao       int32
	ExchangePolishCost int32 // 法宝大师处用打磨石兑换 1 个该法宝砂的消耗数量
	Description        string
}

var materialSpecs = []*MaterialSpec{
	{
		TemplateID:         SandTier1ID,
		Name:               "一等法宝砂",
		Tier:               1,
		TargetQuality:      config.QualityGood,
		Quality:            config.QualityGood,
		PriceTongBao:       20,
		ExchangePolishCost: 50,
		Description:        "一等法宝砂，搭配50个法宝打磨石可在法宝大师处制造良品法宝。",
	},
	{
		TemplateID:         SandTier2ID,
		Name:               "二等法宝砂",
		Tier:               2,
		TargetQuality:      config.QualityFine,
		Quality:            config.QualityFine,
		PriceTongBao:       40,
		ExchangePolishCost: 100,
		Description:        "二等法宝砂，可将良品法宝升品为上品法宝。",
	},
	{
		TemplateID:         SandTier3ID,
		Name:               "三等法宝砂",
		Tier:               3,
		TargetQuality:      config.QualityExquisite,
		Quality:            config.QualityExquisite,
		PriceTongBao:       80,
		ExchangePolishCost: 500,
		Description:        "三等法宝砂，可将上品法宝升品为精品法宝。",
	},
	{
		TemplateID:         SandTier4ID,
		Name:               "四等法宝砂",
		Tier:               4,
		TargetQuality:      config.QualityImmortal,
		Quality:            config.QualityImmortal,
		PriceTongBao:       150,
		ExchangePolishCost: 800,
		Description:        "四等法宝砂，可将精品法宝升品为仙品法宝。",
	},
	{
		TemplateID:   PolishStoneID,
		Name:         "法宝打磨石",
		Tier:         0,
		Quality:      config.QualityCommon,
		PriceTongBao: 1,
		Description:  "用于法宝升级、制造、更换以及兑换法宝砂的灵石。",
	},
	{
		TemplateID:   AppendStoneID,
		Name:         "法宝追加石",
		Tier:         0,
		Quality:      config.QualityFine,
		PriceTongBao: 5,
		Description:  "用于法宝追加的灵石。",
	},
}

var (
	materialSpecMap map[int32]*MaterialSpec
	sandSpecByTier  map[int8]*MaterialSpec
)

func init() {
	materialSpecMap = make(map[int32]*MaterialSpec, len(materialSpecs))
	sandSpecByTier = make(map[int8]*MaterialSpec, 4)
	for _, sp := range materialSpecs {
		materialSpecMap[sp.TemplateID] = sp
		if sp.Tier > 0 {
			sandSpecByTier[sp.Tier] = sp
		}
	}
}

// GetMaterialSpec 按模板编号查询法宝专用材料配置
func GetMaterialSpec(templateID int32) (*MaterialSpec, bool) {
	sp, ok := materialSpecMap[templateID]
	return sp, ok
}

// GetSandSpecByTier 按等阶（1~4）查询法宝砂配置
func GetSandSpecByTier(tier int8) (*MaterialSpec, bool) {
	sp, ok := sandSpecByTier[tier]
	return sp, ok
}

// IsMaterialTemplateID 判断模板编号是否为法宝专用材料
func IsMaterialTemplateID(templateID int32) bool {
	_, ok := materialSpecMap[templateID]
	return ok
}

// IsSandTemplateID 判断模板编号是否为法宝砂
func IsSandTemplateID(templateID int32) bool {
	sp, ok := materialSpecMap[templateID]
	return ok && sp != nil && sp.Tier > 0
}

// AllMaterialSpecs 返回全部法宝专用材料配置副本
func AllMaterialSpecs() []*MaterialSpec {
	out := make([]*MaterialSpec, len(materialSpecs))
	copy(out, materialSpecs)
	return out
}

// CraftQualityForSandTier 返回指定等阶法宝砂（1~4）对应的制造目标品质
func CraftQualityForSandTier(tier int8) (int8, bool) {
	sp, ok := sandSpecByTier[tier]
	if !ok || sp == nil {
		return 0, false
	}
	return sp.TargetQuality, true
}

// FormatMaterialDetailDescription 生成法宝专用材料在商店或背包中的详情文本（OpCode 1032）
func FormatMaterialDetailDescription(spec *MaterialSpec, count int32) string {
	if spec == nil {
		return ""
	}
	lines := []string{
		spec.Name,
		"*9位置：*0随身",
	}
	if spec.Tier > 0 {
		lines = append(lines, fmt.Sprintf("*9等阶：*0%d等", spec.Tier))
	}
	if count > 0 {
		lines = append(lines, fmt.Sprintf("*9数量：*0%d", count))
	}
	if spec.PriceTongBao > 0 {
		lines = append(lines, fmt.Sprintf("*9售价：*0%d 通宝", spec.PriceTongBao))
	}
	lines = append(lines, "*9描述：*0"+spec.Description)
	return strings.Join(lines, "_")
}
