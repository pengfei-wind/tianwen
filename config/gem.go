package config

import (
	"fmt"
	"strings"
)

// 装备凹槽与灵石模板编号（对应客户端 5211616.png 第 5 帧）
const (
	MaxEquipmentSockets int8 = 6

	GemSpeedLevel1ID   int32 = -1991955191 // 无符号 2303012105，一等速度石
	GemPhysAtkLevel1ID int32 = -1991855191 // 无符号 2303112105，一等攻击石
	GemMagAtkLevel1ID  int32 = -1991755191 // 无符号 2303212105，一等法攻石
	GemMaxHPLevel1ID   int32 = -1991655191 // 无符号 2303312105，一等生命石
	GemPhysDefLevel1ID int32 = -1991555191 // 无符号 2303412105，一等物防石
	GemMagDefLevel1ID  int32 = -1991455191 // 无符号 2303512105，一等法防石
	GemHitLevel1ID     int32 = -1991355191 // 无符号 2303612105，一等命中石
	GemDodgeLevel1ID   int32 = -1991255191 // 无符号 2303712105，一等闪避石

	GemSpeedLevel3ID   int32 = -1991935191 // 无符号 2303032105，三等速度石
	GemPhysAtkLevel3ID int32 = -1991835191 // 无符号 2303132105，三等攻击石
	GemMagAtkLevel3ID  int32 = -1991735191 // 无符号 2303232105，三等法攻石
	GemMaxHPLevel3ID   int32 = -1991635191 // 无符号 2303332105，三等生命石
	GemPhysDefLevel3ID int32 = -1991535191 // 无符号 2303432105，三等物防石
	GemMagDefLevel3ID  int32 = -1991435191 // 无符号 2303532105，三等法防石
	GemHitLevel3ID     int32 = -1991335191 // 无符号 2303632105，三等命中石
	GemDodgeLevel3ID   int32 = -1991235191 // 无符号 2303732105，三等闪避石

	GemSpeedLevel4ID   int32 = -1991925191 // 无符号 2303042105，四等速度石
	GemPhysAtkLevel4ID int32 = -1991825191 // 无符号 2303142105，四等攻击石
	GemMagAtkLevel4ID  int32 = -1991725191 // 无符号 2303242105，四等法攻石
	GemMaxHPLevel4ID   int32 = -1991625191 // 无符号 2303342105，四等生命石
	GemPhysDefLevel4ID int32 = -1991525191 // 无符号 2303442105，四等物防石
	GemMagDefLevel4ID  int32 = -1991425191 // 无符号 2303542105，四等法防石
	GemHitLevel4ID     int32 = -1991325191 // 无符号 2303642105，四等命中石
	GemDodgeLevel4ID   int32 = -1991225191 // 无符号 2303742105，四等闪避石

	GemSpeedLevel5ID   int32 = -1991915191 // 无符号 2303052105，五等速度石
	GemPhysAtkLevel5ID int32 = -1991815191 // 无符号 2303152105，五等攻击石
	GemMagAtkLevel5ID  int32 = -1991715191 // 无符号 2303252105，五等法攻石
	GemMaxHPLevel5ID   int32 = -1991615191 // 无符号 2303352105，五等生命石
	GemPhysDefLevel5ID int32 = -1991515191 // 无符号 2303452105，五等物防石
	GemMagDefLevel5ID  int32 = -1991415191 // 无符号 2303552105，五等法防石
	GemHitLevel5ID     int32 = -1991315191 // 无符号 2303652105，五等命中石
	GemDodgeLevel5ID   int32 = -1991215191 // 无符号 2303752105，五等闪避石

	legacyGemSpeedLevel5ID   int32 = 2100012105
	legacyGemPhysAtkLevel5ID int32 = 2100022105
	legacyGemMagAtkLevel5ID  int32 = 2100032105
	legacyGemMaxHPLevel5ID   int32 = 2100042105
)

// GemTemplate 可镶嵌灵石模板配置
type GemTemplate struct {
	TemplateID  int32
	Name        string
	Level       int8
	StatKey     string
	StatName    string
	Value       int32
	Description string
}

// SocketEntry 装备单个凹槽的镶嵌状态与属性明细
type SocketEntry struct {
	SlotIndex  int8
	GemID      int32
	GemName    string
	StatName   string
	Value      int32
	ExtraLines []string
}

type gemFamilySpec struct {
	baseU32    uint32
	suffixName string
	statKey    string
	statName   string
	values     [9]int32
}

var gemTierLabels = [9]string{
	"一等", "二等", "三等", "四等", "五等", "六等", "七等", "八等", "九等",
}

var gemFamilySpecs = []gemFamilySpec{
	{
		baseU32:    2303002105,
		suffixName: "速度石",
		statKey:    "speed",
		statName:   "速度",
		values:     [9]int32{1, 2, 3, 4, 5, 6, 7, 8, 9},
	},
	{
		baseU32:    2303102105,
		suffixName: "攻击石",
		statKey:    "phys_atk",
		statName:   "攻击",
		values:     [9]int32{2, 4, 6, 8, 10, 12, 14, 16, 18},
	},
	{
		baseU32:    2303202105,
		suffixName: "法攻石",
		statKey:    "mag_atk",
		statName:   "法攻",
		values:     [9]int32{2, 4, 6, 8, 10, 12, 14, 16, 18},
	},
	{
		baseU32:    2303302105,
		suffixName: "生命石",
		statKey:    "max_hp",
		statName:   "生命",
		values:     [9]int32{10, 20, 30, 40, 50, 60, 70, 80, 90},
	},
	{
		baseU32:    2303402105,
		suffixName: "物防石",
		statKey:    "phys_def",
		statName:   "物防",
		values:     [9]int32{2, 4, 6, 8, 10, 12, 14, 16, 18},
	},
	{
		baseU32:    2303502105,
		suffixName: "法防石",
		statKey:    "mag_def",
		statName:   "法防",
		values:     [9]int32{2, 4, 6, 8, 10, 12, 14, 16, 18},
	},
	{
		baseU32:    2303602105,
		suffixName: "命中石",
		statKey:    "hit",
		statName:   "命中",
		values:     [9]int32{2, 4, 6, 8, 10, 12, 14, 16, 18},
	},
	{
		baseU32:    2303702105,
		suffixName: "闪避石",
		statKey:    "dodge",
		statName:   "闪避",
		values:     [9]int32{2, 4, 6, 8, 10, 12, 14, 16, 18},
	},
}

var (
	gemAllTemplateList []*GemTemplate
	gemTemplateList    []*GemTemplate
	gemTemplateMap     map[int32]*GemTemplate
)

func init() {
	gemAllTemplateList = make([]*GemTemplate, 0, len(gemFamilySpecs)*9)
	gemTemplateList = make([]*GemTemplate, 0, len(gemFamilySpecs))
	gemTemplateMap = make(map[int32]*GemTemplate, len(gemFamilySpecs)*9+4)

	for _, fam := range gemFamilySpecs {
		for idx := 0; idx < 9; idx++ {
			tier := int8(idx + 1)
			tierLabel := gemTierLabels[idx]
			val := fam.values[idx]
			tplID := int32(fam.baseU32 + uint32(tier)*10000)
			tpl := &GemTemplate{
				TemplateID:  tplID,
				Name:        tierLabel + fam.suffixName,
				Level:       tier,
				StatKey:     fam.statKey,
				StatName:    fam.statName,
				Value:       val,
				Description: fmt.Sprintf("%s灵石，可在天工铸造师处镶嵌至装备凹槽，%s +%d", tierLabel, fam.statName, val),
			}
			gemAllTemplateList = append(gemAllTemplateList, tpl)
			gemTemplateMap[tplID] = tpl
			if tier == 3 {
				gemTemplateList = append(gemTemplateList, tpl)
			}
		}
	}

	gemTemplateMap[legacyGemSpeedLevel5ID] = gemTemplateMap[GemSpeedLevel5ID]
	gemTemplateMap[legacyGemPhysAtkLevel5ID] = gemTemplateMap[GemPhysAtkLevel5ID]
	gemTemplateMap[legacyGemMagAtkLevel5ID] = gemTemplateMap[GemMagAtkLevel5ID]
	gemTemplateMap[legacyGemMaxHPLevel5ID] = gemTemplateMap[GemMaxHPLevel5ID]
}

// GetGemTemplate 按模板编号查询灵石配置
func GetGemTemplate(templateID int32) (*GemTemplate, bool) {
	tpl, ok := gemTemplateMap[templateID]
	return tpl, ok
}

// IsGemTemplateID 判断模板编号是否属于灵石
func IsGemTemplateID(templateID int32) bool {
	_, ok := gemTemplateMap[templateID]
	return ok
}

// NormalizeGemTemplateID 将旧版灵石编号转为当前标准模板编号
func NormalizeGemTemplateID(templateID int32) int32 {
	if tpl, ok := gemTemplateMap[templateID]; ok && tpl != nil {
		return tpl.TemplateID
	}
	return templateID
}

// AllGemTemplates 返回商店在售的三等灵石模板副本
func AllGemTemplates() []*GemTemplate {
	out := make([]*GemTemplate, len(gemTemplateList))
	copy(out, gemTemplateList)
	return out
}

// AllTieredGemTemplates 返回一到九等所有灵石模板副本
func AllTieredGemTemplates() []*GemTemplate {
	out := make([]*GemTemplate, len(gemAllTemplateList))
	copy(out, gemAllTemplateList)
	return out
}

// FormatGemDetailDescription 生成灵石详情文本（OpCode 1032）
func FormatGemDetailDescription(tpl *GemTemplate, count int32) string {
	if tpl == nil {
		return ""
	}
	lines := []string{
		tpl.Name,
		"*9位置：*0随身",
		fmt.Sprintf("*9等级：*0%d等", tpl.Level),
		fmt.Sprintf("*9属性：*3%s +%d", tpl.StatName, tpl.Value),
	}
	if count > 0 {
		lines = append(lines, fmt.Sprintf("*9数量：*0%d", count))
	}
	lines = append(lines, "*9描述：*0"+tpl.Description)
	return strings.Join(lines, "_")
}

// AppendSocketDetailLines 将装备凹槽与镶嵌灵石明细追加到详情行列表
func AppendSocketDetailLines(lines []string, socketCount int8, sockets []SocketEntry) []string {
	totalSlots := socketCount
	for _, s := range sockets {
		if s.SlotIndex > totalSlots {
			totalSlots = s.SlotIndex
		}
	}
	if int8(len(sockets)) > totalSlots {
		totalSlots = int8(len(sockets))
	}
	if totalSlots <= 0 {
		return lines
	}
	if totalSlots > MaxEquipmentSockets {
		totalSlots = MaxEquipmentSockets
	}

	slotMap := make(map[int8]SocketEntry, len(sockets))
	for _, s := range sockets {
		if s.SlotIndex > 0 {
			slotMap[s.SlotIndex] = s
		}
	}

	for slotIdx := int8(1); slotIdx <= totalSlots; slotIdx++ {
		prefix := "　　　"
		if slotIdx == 1 {
			prefix = "*9凹槽："
		}
		if entry, ok := slotMap[slotIdx]; ok && entry.GemID != 0 && entry.GemName != "" {
			lines = append(lines, fmt.Sprintf("%s*0凹槽%d：%s", prefix, slotIdx, entry.GemName))
			if entry.StatName != "" && entry.Value > 0 {
				lines = append(lines, fmt.Sprintf("　　　*3%s +%d", entry.StatName, entry.Value))
			}
			for _, extra := range entry.ExtraLines {
				extra = strings.TrimSpace(extra)
				if extra == "" {
					continue
				}
				if strings.HasPrefix(extra, "*") {
					lines = append(lines, "　　　"+extra)
				} else {
					lines = append(lines, "　　　*3"+extra)
				}
			}
		} else {
			lines = append(lines, fmt.Sprintf("%s*0凹槽%d：空", prefix, slotIdx))
		}
	}
	return lines
}
