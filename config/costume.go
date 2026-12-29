package config

import "strings"

// 时装套装模板编号区间与仙晶商店默认售价
const (
	CostumeTemplateIDMin    int32 = 1820000000
	CostumeTemplateIDMax    int32 = 1829999999
	CostumeShopPriceCrystal int32 = 1000
)

// CostumeAppearance 单性别套装覆盖的八部位纸娃娃贴图编号
type CostumeAppearance struct {
	HelmetID   int32
	ShoulderID int32
	ArmorID    int32
	BeltID     int32
	PantsID    int32
	CloakID    int32
	GlovesID   int32
	ShoesID    int32
}

// CostumeTemplate 套装时装模板定义
type CostumeTemplate struct {
	Index          int
	TemplateID     int32
	Name           string
	Theme          string
	Description    string
	RequiredGender int8 // 0:通用, 1:男, 2:女
	Hidden         bool // true 表示暂不在商店与后台目录展示
	PriceCrystal   int32
	Male           CostumeAppearance
	Female         CostumeAppearance
}

var costumeTemplates = []*CostumeTemplate{
	{
		Index:        1,
		TemplateID:   1820090102,
		Name:         "套装1",
		Theme:        "赤金龙将",
		Description:  "穿戴后外观切换为套装1。",
		Hidden:       true,
		PriceCrystal: CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   109283030,
			ShoulderID: 119000000,
			ArmorID:    111010000,
			BeltID:     121010000,
			PantsID:    113060000,
			CloakID:    122030000,
			GlovesID:   120000000,
			ShoesID:    115010000,
		},
		Female: CostumeAppearance{
			HelmetID:   110253030,
			ShoulderID: 119000000,
			ArmorID:    112040000,
			BeltID:     121010000,
			PantsID:    114060000,
			CloakID:    122030000,
			GlovesID:   120000000,
			ShoesID:    116020000,
		},
	},
	{
		Index:          2,
		TemplateID:     1820090236,
		Name:           "神龙装",
		Theme:          "烈焰赤龙",
		Description:    "龙威凛然，霸气非凡。",
		RequiredGender: 1,
		Hidden:         true,
		PriceCrystal:   CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   109153030,
			ShoulderID: 119000000,
			ArmorID:    111020000,
			BeltID:     121020000,
			PantsID:    113020000,
			CloakID:    0,
			GlovesID:   120000000,
			ShoesID:    115000000,
		},
		Female: CostumeAppearance{
			HelmetID:   110363030,
			ShoulderID: 119000000,
			ArmorID:    112040000,
			BeltID:     121010000,
			PantsID:    114070000,
			CloakID:    0,
			GlovesID:   120020000,
			ShoesID:    116000000,
		},
	},
	{
		Index:          3,
		TemplateID:     1820090324,
		Name:           "皇后装",
		Theme:          "凤冠喜服",
		Description:    "凤冠霞帔，端庄华贵。",
		RequiredGender: 2,
		Hidden:         false,
		PriceCrystal:   CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   109223030,
			ShoulderID: 0,
			ArmorID:    111020000,
			BeltID:     121010000,
			PantsID:    113020000,
			CloakID:    0,
			GlovesID:   120000000,
			ShoesID:    115000000,
		},
		Female: CostumeAppearance{
			HelmetID:   110333030,
			ShoulderID: 119040000,
			ArmorID:    112010000,
			BeltID:     0,
			PantsID:    114050000,
			CloakID:    0,
			GlovesID:   120020000,
			ShoesID:    116010000,
		},
	},
	{
		Index:          4,
		TemplateID:     1820090426,
		Name:           "圣诞装",
		Theme:          "圣诞礼装",
		Description:    "瑞雪映红，喜庆洋溢。",
		RequiredGender: 2,
		Hidden:         false,
		PriceCrystal:   CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   110313030,
			ShoulderID: 119040000,
			ArmorID:    111020000,
			BeltID:     121010000,
			PantsID:    113020000,
			CloakID:    0,
			GlovesID:   120020000,
			ShoesID:    115000000,
		},
		Female: CostumeAppearance{
			HelmetID:   110403030,
			ShoulderID: 119040000,
			ArmorID:    112040000,
			BeltID:     121060000,
			PantsID:    114070000,
			CloakID:    0,
			GlovesID:   120020000,
			ShoesID:    116010000,
		},
	},
	{
		Index:        5,
		TemplateID:   1820090504,
		Name:         "套装5",
		Theme:        "碧海青龙",
		Description:  "穿戴后外观切换为套装5。",
		Hidden:       true,
		PriceCrystal: CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   109163030,
			ShoulderID: 119010000,
			ArmorID:    111030000,
			BeltID:     121050000,
			PantsID:    113000000,
			CloakID:    122000000,
			GlovesID:   120040000,
			ShoesID:    115040000,
		},
		Female: CostumeAppearance{
			HelmetID:   110343030,
			ShoulderID: 119010000,
			ArmorID:    112020000,
			BeltID:     121050000,
			PantsID:    114010000,
			CloakID:    122000000,
			GlovesID:   120040000,
			ShoesID:    116010000,
		},
	},
	{
		Index:          6,
		TemplateID:     1820090603,
		Name:           "紫冠装",
		Theme:          "紫冠霓裳",
		Description:    "紫冠轻纱，灵动飘逸。",
		RequiredGender: 2,
		Hidden:         false,
		PriceCrystal:   CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   109213030,
			ShoulderID: 119070000,
			ArmorID:    111040000,
			BeltID:     121020000,
			PantsID:    113030000,
			CloakID:    122020000,
			GlovesID:   120050000,
			ShoesID:    115030000,
		},
		Female: CostumeAppearance{
			HelmetID:   110283030,
			ShoulderID: 119030000,
			ArmorID:    112000000,
			BeltID:     121050000,
			PantsID:    114040000,
			CloakID:    0,
			GlovesID:   120020000,
			ShoesID:    116030000,
		},
	},
	{
		Index:          7,
		TemplateID:     1820090731,
		Name:           "公主装",
		Theme:          "粉黛皇冠",
		Description:    "粉黛华冠，娇俏雍容。",
		RequiredGender: 2,
		Hidden:         false,
		PriceCrystal:   CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   109263030,
			ShoulderID: 119030000,
			ArmorID:    111050000,
			BeltID:     121030000,
			PantsID:    113030000,
			CloakID:    122010000,
			GlovesID:   120060000,
			ShoesID:    115030000,
		},
		Female: CostumeAppearance{
			HelmetID:   110303030,
			ShoulderID: 119000000,
			ArmorID:    112040000,
			BeltID:     121050000,
			PantsID:    114020000,
			CloakID:    0,
			GlovesID:   120020000,
			ShoesID:    116030000,
		},
	},
	{
		Index:        8,
		TemplateID:   1820090829,
		Name:         "套装8",
		Theme:        "制服天使",
		Description:  "穿戴后外观切换为套装8。",
		Hidden:       true,
		PriceCrystal: CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   109193030,
			ShoulderID: 119040000,
			ArmorID:    111050000,
			BeltID:     121060000,
			PantsID:    113050000,
			CloakID:    0,
			GlovesID:   120020000,
			ShoesID:    115000000,
		},
		Female: CostumeAppearance{
			HelmetID:   110263030,
			ShoulderID: 119040000,
			ArmorID:    112010000,
			BeltID:     121040000,
			PantsID:    114050000,
			CloakID:    0,
			GlovesID:   120020000,
			ShoesID:    116010000,
		},
	},
	{
		Index:        9,
		TemplateID:   1820090928,
		Name:         "套装9",
		Theme:        "青木翠羽",
		Description:  "穿戴后外观切换为套装9。",
		Hidden:       true,
		PriceCrystal: CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   109173030,
			ShoulderID: 119020000,
			ArmorID:    111030000,
			BeltID:     121050000,
			PantsID:    113010000,
			CloakID:    0,
			GlovesID:   120030000,
			ShoesID:    115020000,
		},
		Female: CostumeAppearance{
			HelmetID:   110323030,
			ShoulderID: 119020000,
			ArmorID:    112030000,
			BeltID:     121050000,
			PantsID:    114030000,
			CloakID:    0,
			GlovesID:   120030000,
			ShoesID:    116020000,
		},
	},
	{
		Index:          10,
		TemplateID:     1820091022,
		Name:           "潜水装",
		Theme:          "夏日潜水",
		Description:    "碧波潜影，清凉潇洒。",
		RequiredGender: 1,
		Hidden:         false,
		PriceCrystal:   CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   109233030,
			ShoulderID: 119010000,
			ArmorID:    111040000,
			BeltID:     121050000,
			PantsID:    113030000,
			CloakID:    0,
			GlovesID:   120050000,
			ShoesID:    115020000,
		},
		Female: CostumeAppearance{
			HelmetID:   110353030,
			ShoulderID: 0,
			ArmorID:    112020000,
			BeltID:     121060000,
			PantsID:    114010000,
			CloakID:    0,
			GlovesID:   120050000,
			ShoesID:    116010000,
		},
	},
	{
		Index:          11,
		TemplateID:     1820091100,
		Name:           "侠客装",
		Theme:          "玄铁侠客",
		Description:    "仗剑天涯，桀骜不羁。",
		RequiredGender: 1,
		Hidden:         false,
		PriceCrystal:   CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   109243030,
			ShoulderID: 119030000,
			ArmorID:    111020000,
			BeltID:     121030000,
			PantsID:    113030000,
			CloakID:    0,
			GlovesID:   120060000,
			ShoesID:    115030000,
		},
		Female: CostumeAppearance{
			HelmetID:   110273030,
			ShoulderID: 119040000,
			ArmorID:    112010000,
			BeltID:     121040000,
			PantsID:    114030000,
			CloakID:    122020000,
			GlovesID:   120020000,
			ShoesID:    116010000,
		},
	},
	{
		Index:          12,
		TemplateID:     1820091239,
		Name:           "兔女郎",
		Theme:          "萌宠幻装",
		Description:    "娇俏灵动，楚楚动人。",
		RequiredGender: 2,
		Hidden:         false,
		PriceCrystal:   CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   109183030,
			ShoulderID: 119040000,
			ArmorID:    111050000,
			BeltID:     121060000,
			PantsID:    113050000,
			CloakID:    0,
			GlovesID:   120020000,
			ShoesID:    115030000,
		},
		Female: CostumeAppearance{
			HelmetID:   110413030,
			ShoulderID: 119030000,
			ArmorID:    112000000,
			BeltID:     121040000,
			PantsID:    114000000,
			CloakID:    0,
			GlovesID:   120010000,
			ShoesID:    116000000,
		},
	},
	{
		Index:          13,
		TemplateID:     1820091311,
		Name:           "恶魔装",
		Theme:          "紫魅礼装",
		Description:    "魅影翩跹，神秘冷艳。",
		RequiredGender: 2,
		Hidden:         false,
		PriceCrystal:   CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   109273030,
			ShoulderID: 119030000,
			ArmorID:    111000000,
			BeltID:     121030000,
			PantsID:    113030000,
			CloakID:    122010000,
			GlovesID:   120060000,
			ShoesID:    115000000,
		},
		Female: CostumeAppearance{
			HelmetID:   110383030,
			ShoulderID: 119030000,
			ArmorID:    112000000,
			BeltID:     121040000,
			PantsID:    114020000,
			CloakID:    122010000,
			GlovesID:   120010000,
			ShoesID:    116030000,
		},
	},
	{
		Index:          14,
		TemplateID:     1820091434,
		Name:           "王子装",
		Theme:          "清玄仙衣",
		Description:    "风度翩翩，贵气天成。",
		RequiredGender: 1,
		Hidden:         false,
		PriceCrystal:   CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   109253030,
			ShoulderID: 119030000,
			ArmorID:    111020000,
			BeltID:     121040000,
			PantsID:    113050000,
			CloakID:    122020000,
			GlovesID:   120020000,
			ShoesID:    115030000,
		},
		Female: CostumeAppearance{
			HelmetID:   110303030,
			ShoulderID: 119040000,
			ArmorID:    112040000,
			BeltID:     121040000,
			PantsID:    114020000,
			CloakID:    122020000,
			GlovesID:   120020000,
			ShoesID:    116030000,
		},
	},
	{
		Index:          15,
		TemplateID:     1820091537,
		Name:           "新郎装",
		Theme:          "红冠喜服",
		Description:    "红袍金冠，喜气盈门。",
		RequiredGender: 1,
		Hidden:         false,
		PriceCrystal:   CostumeShopPriceCrystal,
		Male: CostumeAppearance{
			HelmetID:   109223030,
			ShoulderID: 119040000,
			ArmorID:    111020000,
			BeltID:     121020000,
			PantsID:    113020000,
			CloakID:    0,
			GlovesID:   120020000,
			ShoesID:    115000000,
		},
		Female: CostumeAppearance{
			HelmetID:   110333030,
			ShoulderID: 119040000,
			ArmorID:    112010000,
			BeltID:     0,
			PantsID:    114050000,
			CloakID:    0,
			GlovesID:   120020000,
			ShoesID:    116010000,
		},
	},
}

var costumeTemplateByID = func() map[int32]*CostumeTemplate {
	m := make(map[int32]*CostumeTemplate, len(costumeTemplates))
	for _, tpl := range costumeTemplates {
		m[tpl.TemplateID] = tpl
	}
	return m
}()

// IsCostumeTemplateID 判断模板编号是否为已注册的套装时装模板，避免误吞旧法宝区间编号（如八卦镜 1820090029）
func IsCostumeTemplateID(id int32) bool {
	if id < CostumeTemplateIDMin || id > CostumeTemplateIDMax {
		return false
	}
	_, ok := costumeTemplateByID[id]
	return ok
}

// GetCostumeTemplate 按模板编号查询套装时装定义
func GetCostumeTemplate(id int32) (*CostumeTemplate, bool) {
	tpl, ok := costumeTemplateByID[id]
	return tpl, ok
}

// AllCostumeTemplates 返回全部套装时装模板副本切片
func AllCostumeTemplates() []*CostumeTemplate {
	out := make([]*CostumeTemplate, len(costumeTemplates))
	copy(out, costumeTemplates)
	return out
}

// VisibleCostumeTemplates 返回未隐藏、允许在商店与后台目录展示的套装时装模板
func VisibleCostumeTemplates() []*CostumeTemplate {
	out := make([]*CostumeTemplate, 0, len(costumeTemplates))
	for _, tpl := range costumeTemplates {
		if tpl != nil && !tpl.Hidden {
			out = append(out, tpl)
		}
	}
	return out
}

// FormatCostumeDetailDescriptionWithBonus 生成含附加五维属性的套装时装详情展示文本（OpCode 1032）
func FormatCostumeDetailDescriptionWithBonus(tpl *CostumeTemplate, bonusPoints EquipmentBonusPoints) string {
	if tpl == nil {
		return ""
	}
	genderText := "通用"
	switch tpl.RequiredGender {
	case 1:
		genderText = "男"
	case 2:
		genderText = "女"
	}
	lines := []string{
		tpl.Name,
		"*9性别限制: *0" + genderText,
	}
	if bonusLines := bonusPoints.FormatDetailLines(); len(bonusLines) > 0 {
		for i, bl := range bonusLines {
			if i == 0 {
				lines = append(lines, "*9附加属性：*4"+bl)
			} else {
				lines = append(lines, "　　　　　*4"+bl)
			}
		}
	}
	lines = append(lines,
		"*9描述: *0"+tpl.Description,
		"*2※永久时装! 土豪专有!",
	)
	return strings.Join(lines, "_")
}

// FormatCostumeDetailDescription 生成套装时装详情展示文本（OpCode 1032）
func FormatCostumeDetailDescription(tpl *CostumeTemplate) string {
	return FormatCostumeDetailDescriptionWithBonus(tpl, EquipmentBonusPoints{})
}
