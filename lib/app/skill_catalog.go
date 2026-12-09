package app

import (
	"fmt"
	"sort"
	"sync"

	"tw_wind/config"
)

// 技能界面标签页
const (
	SkillListTabMenJi   = 0 // 门派战斗技能
	SkillListTabMenXiu  = 1 // 门派修真心法
	SkillListTabTongXiu = 2 // 江湖通用修习
	SkillListTabLife    = 3 // 生活辅助技艺

	SkillListMaxPages    = 32
	SkillListRowsPerPage = 5
)

type skillListKey struct {
	sect int
	tab  int
	page int
}

// SkillCatalogEntry 技能列表单行配置
type SkillCatalogEntry struct {
	Name        string
	DisplayName string
	MaxLevel    int16
	IconID      int32 // 图标索引（sheet/10000*100 + frame）
	CanToggle   bool  // 是否为战内常驻开关技（开战自动生效，不占回合）
}

func (e SkillCatalogEntry) ShownName() string {
	if e.DisplayName != "" {
		return e.DisplayName
	}
	return e.Name
}

// SkillIconID 计算客户端 a.a(iconID) 图标索引（sheet/10000*100 + frame）
func SkillIconID(sheet, frame int32) int32 {
	return sheet/10000*100 + frame
}

// SkillIconResource 根据 1103 风格的 IconID 拆解贴图资源号与帧号
func SkillIconResource(iconID int32) (int32, byte) {
	return iconID/100*10000 + 1616, byte(iconID % 100)
}

var (
	skillCatalogMu    sync.RWMutex
	skillCatalogPages = map[skillListKey][]SkillCatalogEntry{}
)

func init() {
	registerWushuangCatalog()
	registerYingwuCatalog()
	registerBiyunCatalog()
	registerShushanCatalog()
	registerKunlunCatalog()
	registerPenglaiCatalog()
	registerXinghunCatalog()
	registerTianxuanCatalog()
	registerUniversalCatalog()

	SyncCatalogFromConfig()
	BindCatalogSkillClientIDs()
}

func SectStringToCode(sect string) int {
	switch sect {
	case "无双":
		return int(SectWushuang)
	case "影舞":
		return int(SectYingwu)
	case "碧云":
		return int(SectBiyun)
	case "蜀山":
		return int(SectShushan)
	case "昆仑":
		return int(SectKunlun)
	case "蓬莱":
		return int(SectPenglai)
	case "星魂":
		return int(SectXinghun)
	case "天玄":
		return int(SectTianxuan)
	default:
		return 0
	}
}

func TabStringToCode(tab string) int {
	switch tab {
	case "门技":
		return SkillListTabMenJi
	case "门修":
		return SkillListTabMenXiu
	case "通修":
		return SkillListTabTongXiu
	case "生活":
		return SkillListTabLife
	default:
		return SkillListTabMenJi
	}
}

type catalogRowWithSlot struct {
	entry SkillCatalogEntry
	slot  int
}

// SyncCatalogFromConfig 从配置表加载技能数据并重建分页目录
func SyncCatalogFromConfig() {
	allSkills := config.GetAllSkills()
	if len(allSkills) == 0 {
		return
	}

	skillCatalogMu.Lock()
	defer skillCatalogMu.Unlock()

	type pageKey struct {
		sect int
		tab  int
		page int
	}

	grouped := make(map[pageKey][]catalogRowWithSlot)

	for _, sk := range allSkills {
		// 内置回退技能没有页签字段且普通攻击行不入面板目录，跳过以避免抢占门技栏位
		if sk.Name == "" || sk.Tab == "" || config.IsNormalAttackRow(*sk) {
			continue
		}
		tabCode := TabStringToCode(sk.Tab)
		maxLevel := sk.MaxLevel
		if maxLevel <= 0 {
			if tabCode == SkillListTabMenXiu || tabCode == SkillListTabTongXiu || tabCode == SkillListTabLife {
				maxLevel = 150
			} else {
				maxLevel = 10
			}
		}

		iconID := sk.IconID
		if iconID <= 0 {
			iconID = SkillIconID(5511616, 12)
		}

		entry := SkillCatalogEntry{
			Name:        sk.Name,
			DisplayName: sk.DisplayName,
			MaxLevel:    maxLevel,
			IconID:      iconID,
			CanToggle:   sk.CanToggle,
		}
		item := catalogRowWithSlot{
			entry: entry,
			slot:  sk.Slot,
		}

		sectCode := SectStringToCode(sk.Sect)
		if sectCode > 0 {
			key := pageKey{sect: sectCode, tab: tabCode, page: sk.Page}
			grouped[key] = append(grouped[key], item)
		} else if sk.Sect == "通用" || sk.Sect == "" {
			for s := int(SectWushuang); s <= int(SectTianxuan); s++ {
				key := pageKey{sect: s, tab: tabCode, page: sk.Page}
				grouped[key] = append(grouped[key], item)
			}
		}
	}

	for k, list := range grouped {
		sort.SliceStable(list, func(i, j int) bool {
			return list[i].slot < list[j].slot
		})

		key := skillListKey{sect: k.sect, tab: k.tab, page: k.page}
		out := make([]SkillCatalogEntry, 0, SkillListRowsPerPage)
		for _, item := range list {
			out = append(out, item.entry)
			if len(out) == SkillListRowsPerPage {
				break
			}
		}
		skillCatalogPages[key] = out
	}
}

func registerWushuangCatalog() {
	setCatalogPage(int(SectWushuang), SkillListTabMenJi, 0, []SkillCatalogEntry{
		{Name: "无懈可击", MaxLevel: 10, IconID: SkillIconID(5511616, 24)},
		{Name: "东风破", MaxLevel: 10, IconID: SkillIconID(5871616, 26)},
		{Name: "无双突", MaxLevel: 20, IconID: SkillIconID(5871616, 34)},
		{Name: "万岳朝宗", MaxLevel: 11, IconID: SkillIconID(5871616, 34)},
		{Name: "横扫千军", MaxLevel: 10, IconID: SkillIconID(5871616, 34)},
	})
	setCatalogPage(int(SectWushuang), SkillListTabMenJi, 1, []SkillCatalogEntry{
		{Name: "千里神行", MaxLevel: 1, IconID: SkillIconID(5871616, 1)},
		{Name: "回马枪", MaxLevel: 1, IconID: SkillIconID(5511616, 12)},
		{Name: "威震四方", MaxLevel: 10, IconID: SkillIconID(5511616, 20)},
		{Name: "勇者无惧", MaxLevel: 10, IconID: SkillIconID(5511616, 24)},
		{Name: "暴雨梨花", MaxLevel: 10, IconID: SkillIconID(5871616, 24)},
	})
	setCatalogPage(int(SectWushuang), SkillListTabMenXiu, 0, []SkillCatalogEntry{
		{Name: "十方无敌", MaxLevel: 150, IconID: SkillIconID(5511616, 12)},
		{Name: "金钟罩", MaxLevel: 150, IconID: SkillIconID(5511616, 25)},
		{Name: "铁布衫", MaxLevel: 150, IconID: SkillIconID(5511616, 24)},
		{Name: "罗汉金身", MaxLevel: 150, IconID: SkillIconID(5511616, 5)},
		{Name: "无双一击", MaxLevel: 150, IconID: SkillIconID(5871616, 30)},
	})
	setCatalogPage(int(SectWushuang), SkillListTabMenXiu, 1, []SkillCatalogEntry{
		{Name: "天衣无缝", MaxLevel: 150, IconID: SkillIconID(5871616, 26)},
		{Name: "血战八方", MaxLevel: 12, IconID: SkillIconID(5871616, 34)},
		{Name: "游梦斩龙", MaxLevel: 10, IconID: SkillIconID(5511616, 8)},
		{Name: "乾坤乱象", MaxLevel: 10, IconID: SkillIconID(5871616, 2)},
		{Name: "太虚生化", MaxLevel: 10, IconID: SkillIconID(5871616, 7)},
	})
}

func registerYingwuCatalog() {
	setCatalogPage(int(SectYingwu), SkillListTabMenJi, 0, []SkillCatalogEntry{
		{Name: "丧魂斩", MaxLevel: 20, IconID: SkillIconID(5511616, 12)},
		{Name: "无影催命", MaxLevel: 10, IconID: SkillIconID(5871616, 34)},
		{Name: "残影诀", MaxLevel: 10, IconID: SkillIconID(5511616, 16)},
		{Name: "移行换影", MaxLevel: 1, IconID: SkillIconID(5871616, 1)},
		{Name: "残影心法", MaxLevel: 10, IconID: SkillIconID(5511616, 16)},
	})
	setCatalogPage(int(SectYingwu), SkillListTabMenJi, 1, []SkillCatalogEntry{
		{Name: "疾影索魂", MaxLevel: 10, IconID: SkillIconID(5511616, 18)},
		{Name: "血影狂刀", MaxLevel: 10, IconID: SkillIconID(5871616, 25)},
		{Name: "天目", MaxLevel: 10, IconID: SkillIconID(5871616, 24)},
		{Name: "空冥", MaxLevel: 10, IconID: SkillIconID(5871616, 3)},
	})
	setCatalogPage(int(SectYingwu), SkillListTabMenJi, 2, []SkillCatalogEntry{
		{Name: "暗影突袭", MaxLevel: 10, IconID: SkillIconID(5511616, 17)},
		{Name: "绝影身法", MaxLevel: 10, IconID: SkillIconID(5511616, 20)},
	})
	setCatalogPage(int(SectYingwu), SkillListTabMenXiu, 0, []SkillCatalogEntry{
		{Name: "无影刀法", MaxLevel: 150, IconID: SkillIconID(5511616, 10)},
		{Name: "秘术", MaxLevel: 150, IconID: SkillIconID(5511616, 25)},
		{Name: "铁肤", MaxLevel: 150, IconID: SkillIconID(5511616, 24)},
		{Name: "刚体", MaxLevel: 150, IconID: SkillIconID(5511616, 5)},
		{Name: "影舞", MaxLevel: 150, IconID: SkillIconID(5871616, 26)},
	})
}

func registerBiyunCatalog() {
	setCatalogPage(int(SectBiyun), SkillListTabMenJi, 0, []SkillCatalogEntry{
		{Name: "百步穿杨", MaxLevel: 20, IconID: SkillIconID(5871616, 34)},
		{Name: "乘风破浪", MaxLevel: 10, IconID: SkillIconID(5871616, 32)},
		{Name: "漫天星雨", MaxLevel: 10, IconID: SkillIconID(5511616, 12)},
		{Name: "龙息术", MaxLevel: 10, IconID: SkillIconID(5871616, 2)},
		{Name: "龙啸九天", MaxLevel: 10, IconID: SkillIconID(5511616, 7)},
	})
	setCatalogPage(int(SectBiyun), SkillListTabMenJi, 1, []SkillCatalogEntry{
		{Name: "双龙之箭", MaxLevel: 10, IconID: SkillIconID(5871616, 24)},
		{Name: "流星赶月", MaxLevel: 10, IconID: SkillIconID(5511616, 6)},
		{Name: "潜龙勿用", MaxLevel: 1, IconID: SkillIconID(5871616, 1)},
		{Name: "神龙摆尾", MaxLevel: 20, IconID: SkillIconID(5511616, 12)},
		{Name: "亢龙有悔", MaxLevel: 10, IconID: SkillIconID(5871616, 35)},
	})
	setCatalogPage(int(SectBiyun), SkillListTabMenJi, 2, []SkillCatalogEntry{
		{Name: "逆鳞诀", MaxLevel: 10, IconID: SkillIconID(5871616, 32)},
		{Name: "凝霜之箭", MaxLevel: 10, IconID: SkillIconID(5871616, 26)},
	})
	setCatalogPage(int(SectBiyun), SkillListTabMenXiu, 0, []SkillCatalogEntry{
		{Name: "龙之力", MaxLevel: 150, IconID: SkillIconID(5871616, 34)},
		{Name: "龙之魄", MaxLevel: 150, IconID: SkillIconID(5511616, 25)},
		{Name: "龙之体", MaxLevel: 150, IconID: SkillIconID(5511616, 24)},
		{Name: "龙之心", MaxLevel: 150, IconID: SkillIconID(5511616, 5)},
		{Name: "龙之魂", MaxLevel: 150, IconID: SkillIconID(5871616, 22)},
	})
	setCatalogPage(int(SectBiyun), SkillListTabMenXiu, 1, []SkillCatalogEntry{
		{Name: "龙之灵", MaxLevel: 150, IconID: SkillIconID(5871616, 23)},
		{Name: "龙腾九霄", MaxLevel: 12, IconID: SkillIconID(5871616, 34)},
		{Name: "游梦斩龙", MaxLevel: 10, IconID: SkillIconID(5511616, 8)},
		{Name: "天诛地灭", MaxLevel: 10, IconID: SkillIconID(5871616, 32)},
	})
}

func registerShushanCatalog() {
	setCatalogPage(int(SectShushan), SkillListTabMenJi, 0, []SkillCatalogEntry{
		{Name: "御剑诀", MaxLevel: 20, IconID: SkillIconID(5511616, 12)},
		{Name: "万剑归宗", MaxLevel: 10, IconID: SkillIconID(5871616, 34)},
		{Name: "剑气纵横", MaxLevel: 10, IconID: SkillIconID(5871616, 25)},
		{Name: "仙剑护体", MaxLevel: 10, IconID: SkillIconID(5511616, 24), CanToggle: true},
		{Name: "人剑合一", MaxLevel: 10, IconID: SkillIconID(5871616, 1)},
	})
	setCatalogPage(int(SectShushan), SkillListTabMenJi, 1, []SkillCatalogEntry{
		{Name: "断岳斩", MaxLevel: 10, IconID: SkillIconID(5511616, 18)},
		{Name: "无极天罡", MaxLevel: 10, IconID: SkillIconID(5871616, 26)},
		{Name: "紫霄剑芒", MaxLevel: 10, IconID: SkillIconID(5871616, 12)},
		{Name: "化境归真", MaxLevel: 1, IconID: SkillIconID(5871616, 7)},
	})
	setCatalogPage(int(SectShushan), SkillListTabMenXiu, 0, []SkillCatalogEntry{
		{Name: "蜀山剑道", MaxLevel: 150, IconID: SkillIconID(5511616, 10)},
		{Name: "太乙清心", MaxLevel: 150, IconID: SkillIconID(5511616, 25)},
		{Name: "金顶玄功", MaxLevel: 150, IconID: SkillIconID(5511616, 24)},
		{Name: "两仪归元", MaxLevel: 150, IconID: SkillIconID(5511616, 5)},
		{Name: "无上剑心", MaxLevel: 150, IconID: SkillIconID(5871616, 26)},
	})
}

func registerKunlunCatalog() {
	setCatalogPage(int(SectKunlun), SkillListTabMenJi, 0, []SkillCatalogEntry{
		{Name: "火神护体", MaxLevel: 10, IconID: SkillIconID(5871616, 28)},
		{Name: "三昧真火", MaxLevel: 10, IconID: SkillIconID(5511616, 5)},
		{Name: "天火燎原", MaxLevel: 10, IconID: SkillIconID(5871616, 25)},
		{Name: "腾云驾雾", MaxLevel: 1, IconID: SkillIconID(5871616, 1)},
		{Name: "唤雷咒", MaxLevel: 10, IconID: SkillIconID(5871616, 12)},
	})
	setCatalogPage(int(SectKunlun), SkillListTabMenJi, 1, []SkillCatalogEntry{
		{Name: "火海刀山", MaxLevel: 10, IconID: SkillIconID(5511616, 21)},
		{Name: "离火攻心", MaxLevel: 10, IconID: SkillIconID(5871616, 23)},
		{Name: "飞仙护体", MaxLevel: 10, IconID: SkillIconID(5511616, 24), CanToggle: true},
		{Name: "雷神护体", MaxLevel: 10, IconID: SkillIconID(5871616, 35), CanToggle: true},
		{Name: "九天神雷", MaxLevel: 10, IconID: SkillIconID(5511616, 23)},
	})
	setCatalogPage(int(SectKunlun), SkillListTabMenJi, 2, []SkillCatalogEntry{
		{Name: "雷霆万钧", MaxLevel: 10, IconID: SkillIconID(5871616, 12)},
	})
	setCatalogPage(int(SectKunlun), SkillListTabMenXiu, 0, []SkillCatalogEntry{
		{Name: "游梦斩龙", MaxLevel: 10, IconID: SkillIconID(5511616, 8)},
		{Name: "海天一线", MaxLevel: 10, IconID: SkillIconID(5871616, 14)},
		{Name: "力断锋芒", MaxLevel: 10, IconID: SkillIconID(5511616, 9)},
		{Name: "天尊灭法", MaxLevel: 150, IconID: SkillIconID(5871616, 32)},
		{Name: "神道无念", MaxLevel: 150, IconID: SkillIconID(5511616, 25)},
	})
	setCatalogPage(int(SectKunlun), SkillListTabMenXiu, 1, []SkillCatalogEntry{
		{Name: "混元道果", MaxLevel: 150, IconID: SkillIconID(5871616, 31)},
		{Name: "聚神凝气", MaxLevel: 150, IconID: SkillIconID(5511616, 5)},
		{Name: "控火秘术", MaxLevel: 150, IconID: SkillIconID(5511616, 23)},
		{Name: "掌电秘术", MaxLevel: 150, IconID: SkillIconID(5511616, 1)},
		{Name: "万法无常", MaxLevel: 12, IconID: SkillIconID(5871616, 32)},
	})
}

func registerPenglaiCatalog() {
	setCatalogPage(int(SectPenglai), SkillListTabMenJi, 0, []SkillCatalogEntry{
		{Name: "海纳百川", MaxLevel: 10, IconID: SkillIconID(5871616, 2)},
		{Name: "明镜止水", MaxLevel: 10, IconID: SkillIconID(5871616, 17)},
		{Name: "烈风舞", MaxLevel: 20, IconID: SkillIconID(5871616, 21)},
		{Name: "自在逍遥", MaxLevel: 10, IconID: SkillIconID(5871616, 0)},
		{Name: "乙木仙遁", MaxLevel: 1, IconID: SkillIconID(5871616, 1)},
	})
	setCatalogPage(int(SectPenglai), SkillListTabMenJi, 1, []SkillCatalogEntry{
		{Name: "回魂咒", MaxLevel: 10, IconID: SkillIconID(5871616, 16)},
		{Name: "如沐春风", MaxLevel: 1, IconID: SkillIconID(5871616, 7)},
		{Name: "三花聚顶", MaxLevel: 10, IconID: SkillIconID(5871616, 6)},
		{Name: "甘露咒", MaxLevel: 20, IconID: SkillIconID(5871616, 16)},
		{Name: "梦境缠绕", MaxLevel: 10, IconID: SkillIconID(5871616, 9)},
	})
	setCatalogPage(int(SectPenglai), SkillListTabMenJi, 2, []SkillCatalogEntry{
		{Name: "五朝元气", MaxLevel: 10, IconID: SkillIconID(5871616, 20)},
		{Name: "醍醐灌顶", MaxLevel: 10, IconID: SkillIconID(5871616, 35)},
	})
	setCatalogPage(int(SectPenglai), SkillListTabMenXiu, 0, []SkillCatalogEntry{
		{Name: "知己知彼", MaxLevel: 10, IconID: SkillIconID(5511616, 22)},
		{Name: "海天一线", MaxLevel: 10, IconID: SkillIconID(5871616, 14)},
		{Name: "身如菩提", MaxLevel: 10, IconID: SkillIconID(5511616, 24)},
		{Name: "潇湘仙法", MaxLevel: 150, IconID: SkillIconID(5871616, 32)},
		{Name: "自在心法", MaxLevel: 150, IconID: SkillIconID(5511616, 25)},
	})
	setCatalogPage(int(SectPenglai), SkillListTabMenXiu, 1, []SkillCatalogEntry{
		{Name: "韦陀护法", MaxLevel: 150, IconID: SkillIconID(5511616, 24)},
		{Name: "稳心固念", MaxLevel: 150, IconID: SkillIconID(5871616, 28)},
		{Name: "云雾令", MaxLevel: 150, IconID: SkillIconID(5511616, 4)},
		{Name: "莲华妙法", MaxLevel: 150, IconID: SkillIconID(5871616, 29)},
		{Name: "玉壶冰心", MaxLevel: 12, IconID: SkillIconID(5871616, 32)},
	})
}

func registerXinghunCatalog() {
	setCatalogPage(int(SectXinghun), SkillListTabMenJi, 0, []SkillCatalogEntry{
		{Name: "裂地咒", MaxLevel: 20, IconID: SkillIconID(5871616, 11)},
		{Name: "碎石破", MaxLevel: 10, IconID: SkillIconID(5871616, 10)},
		{Name: "土灵咒", MaxLevel: 10, IconID: SkillIconID(5871616, 17)},
		{Name: "地狱锢魂", MaxLevel: 1, IconID: SkillIconID(5871616, 14)},
		{Name: "催眠符", MaxLevel: 10, IconID: SkillIconID(5871616, 9)},
	})
	setCatalogPage(int(SectXinghun), SkillListTabMenJi, 1, []SkillCatalogEntry{
		{Name: "杀气诀", MaxLevel: 10, IconID: SkillIconID(5871616, 34)},
		{Name: "斗转星移", MaxLevel: 1, IconID: SkillIconID(5871616, 1)},
		{Name: "天外魔音", MaxLevel: 12, IconID: SkillIconID(5511616, 20)},
		{Name: "飞沙走石", MaxLevel: 10, IconID: SkillIconID(5871616, 11)},
		{Name: "冥王暴杀", MaxLevel: 10, IconID: SkillIconID(5871616, 8)},
	})
	setCatalogPage(int(SectXinghun), SkillListTabMenXiu, 0, []SkillCatalogEntry{
		{Name: "海天一线", MaxLevel: 10, IconID: SkillIconID(5871616, 14)},
		{Name: "身如菩提", MaxLevel: 10, IconID: SkillIconID(5511616, 24)},
		{Name: "幽冥之力", MaxLevel: 150, IconID: SkillIconID(5871616, 32)},
		{Name: "魔息之术", MaxLevel: 150, IconID: SkillIconID(5511616, 25)},
		{Name: "定心之术", MaxLevel: 150, IconID: SkillIconID(5511616, 24)},
	})
	setCatalogPage(int(SectXinghun), SkillListTabMenXiu, 1, []SkillCatalogEntry{
		{Name: "通幽大法", MaxLevel: 150, IconID: SkillIconID(5511616, 5)},
		{Name: "地遁之法", MaxLevel: 150, IconID: SkillIconID(5871616, 11)},
		{Name: "混元奇术", MaxLevel: 150, IconID: SkillIconID(5871616, 29)},
		{Name: "天残地缺", MaxLevel: 12, IconID: SkillIconID(5871616, 32)},
		{Name: "天罗地网", MaxLevel: 10, IconID: SkillIconID(5871616, 15)},
	})
}

func registerTianxuanCatalog() {
	setCatalogPage(int(SectTianxuan), SkillListTabMenJi, 0, []SkillCatalogEntry{
		{Name: "气冲霄汉", MaxLevel: 6, IconID: SkillIconID(5871616, 17)},
		{Name: "风卷残云", MaxLevel: 10, IconID: SkillIconID(5871616, 15)},
		{Name: "莹雪追风", MaxLevel: 10, IconID: SkillIconID(5871616, 32)},
		{Name: "倒转乾坤", MaxLevel: 20, IconID: SkillIconID(5871616, 35)},
		{Name: "踏雪无踪", MaxLevel: 1, IconID: SkillIconID(5871616, 1)},
	})
	setCatalogPage(int(SectTianxuan), SkillListTabMenJi, 1, []SkillCatalogEntry{
		{Name: "轮回决", MaxLevel: 10, IconID: SkillIconID(5871616, 16)},
		{Name: "乾坤妙法", MaxLevel: 10, IconID: SkillIconID(5871616, 5)},
		{Name: "冰心诀", MaxLevel: 13, IconID: SkillIconID(5511616, 28)},
		{Name: "灵动九天", MaxLevel: 10, IconID: SkillIconID(5511616, 25)},
		{Name: "苍云之刃", MaxLevel: 10, IconID: SkillIconID(5871616, 34)},
	})
	setCatalogPage(int(SectTianxuan), SkillListTabMenJi, 2, []SkillCatalogEntry{
		{Name: "寒露化雨", MaxLevel: 10, IconID: SkillIconID(5871616, 4)},
		{Name: "天霜落", MaxLevel: 20, IconID: SkillIconID(5511616, 4)},
		{Name: "玄晶斩", MaxLevel: 10, IconID: SkillIconID(5511616, 4)},
		{Name: "甘泽心法", MaxLevel: 1, IconID: SkillIconID(5871616, 1)},
	})
	setCatalogPage(int(SectTianxuan), SkillListTabMenXiu, 0, []SkillCatalogEntry{
		{Name: "游梦斩龙", MaxLevel: 10, IconID: SkillIconID(5511616, 8)},
		{Name: "海天一线", MaxLevel: 10, IconID: SkillIconID(5871616, 14)},
		{Name: "天罡战气", MaxLevel: 150, IconID: SkillIconID(5871616, 32)},
		{Name: "宁心诀", MaxLevel: 150, IconID: SkillIconID(5511616, 25)},
		{Name: "宁气诀", MaxLevel: 150, IconID: SkillIconID(5511616, 24)},
	})
	setCatalogPage(int(SectTianxuan), SkillListTabMenXiu, 1, []SkillCatalogEntry{
		{Name: "天神护体", MaxLevel: 150, IconID: SkillIconID(5511616, 5)},
		{Name: "天霜之寒", MaxLevel: 150, IconID: SkillIconID(5511616, 8)},
		{Name: "两仪调和", MaxLevel: 150, IconID: SkillIconID(5871616, 29)},
		{Name: "烟波浩渺", MaxLevel: 12, IconID: SkillIconID(5871616, 32)},
		{Name: "天诛地灭", MaxLevel: 10, IconID: SkillIconID(5871616, 32)},
	})
}

func registerUniversalCatalog() {
	universalTongXiu := []SkillCatalogEntry{
		{Name: "强身术", MaxLevel: 120, IconID: SkillIconID(5511616, 24)},
		{Name: "冥想法", MaxLevel: 120, IconID: SkillIconID(5511616, 5)},
		{Name: "遁地术", MaxLevel: 1, IconID: SkillIconID(5871616, 1)},
	}
	universalLife := []SkillCatalogEntry{
		{Name: "炼药术", MaxLevel: 100, IconID: SkillIconID(5511616, 17)},
		{Name: "烹饪术", MaxLevel: 100, IconID: SkillIconID(5511616, 19)},
		{Name: "锻造术", MaxLevel: 100, IconID: SkillIconID(5511616, 22)},
	}
	for sect := int(SectWushuang); sect <= int(SectTianxuan); sect++ {
		setCatalogPage(sect, SkillListTabTongXiu, 0, universalTongXiu)
		setCatalogPage(sect, SkillListTabLife, 0, universalLife)
	}
}

func setCatalogPage(sect, tab, page int, rows []SkillCatalogEntry) {
	if sect < 1 || sect > 8 || tab < 0 || tab > 3 || page < 0 || page >= SkillListMaxPages {
		return
	}
	key := skillListKey{sect: sect, tab: tab, page: page}
	out := make([]SkillCatalogEntry, 0, SkillListRowsPerPage)
	for _, r := range rows {
		if r.Name == "" && r.DisplayName == "" {
			continue
		}
		out = append(out, r)
		if len(out) == SkillListRowsPerPage {
			break
		}
	}
	if len(out) == 0 {
		delete(skillCatalogPages, key)
		return
	}
	skillCatalogPages[key] = out
}

// SkillListPageCount 返回指定门派与页签下的总分页数
func SkillListPageCount(sectCode, tab int) int {
	skillCatalogMu.RLock()
	defer skillCatalogMu.RUnlock()
	maxPage := -1
	for k, rows := range skillCatalogPages {
		if k.sect == sectCode && k.tab == tab && len(rows) > 0 {
			if k.page > maxPage {
				maxPage = k.page
			}
		}
	}
	if maxPage < 0 {
		return 1
	}
	return maxPage + 1
}

// SkillListRows 查询指定门派、页签与页码的展示行
func SkillListRows(sectCode, tab, page int) []SkillCatalogEntry {
	if sectCode < 1 || sectCode > 8 || tab < 0 || tab > 3 || page < 0 || page >= SkillListMaxPages {
		return nil
	}
	skillCatalogMu.RLock()
	defer skillCatalogMu.RUnlock()
	rows := skillCatalogPages[skillListKey{sect: sectCode, tab: tab, page: page}]
	if len(rows) == 0 {
		return nil
	}
	out := make([]SkillCatalogEntry, len(rows))
	copy(out, rows)
	return out
}

// IsSkillToggleable 判断技能是否可作为战内常驻开关技
func IsSkillToggleable(name string) bool {
	skillCatalogMu.RLock()
	defer skillCatalogMu.RUnlock()
	for _, rows := range skillCatalogPages {
		for _, row := range rows {
			if row.Name == name || (row.DisplayName != "" && row.DisplayName == name) {
				return row.CanToggle
			}
		}
	}
	return false
}

// ResolveSkillClientID 映射技能的 ClientID
func ResolveSkillClientID(sectCode, tab, page, idx int, name string) int32 {
	if name == "御剑诀" {
		return 111081
	}
	if name == "万剑归宗" {
		return 111082
	}
	return int32(110000 + sectCode*1000 + tab*100 + page*10 + idx + 1)
}

// BindCatalogSkillClientIDs 将门派技能目录 ClientID 绑定到 config.SkillLogic 注册表
func BindCatalogSkillClientIDs() {
	for sect := int(SectWushuang); sect <= int(SectTianxuan); sect++ {
		pageCount := SkillListPageCount(sect, SkillListTabMenJi)
		for page := 0; page < pageCount; page++ {
			rows := SkillListRows(sect, SkillListTabMenJi, page)
			for idx, row := range rows {
				clientID := ResolveSkillClientID(sect, SkillListTabMenJi, page, idx, row.Name)
				if logic := config.GetSkillLogic(row.Name); logic != nil {
					if logic.ClientID == 0 || logic.Sect == SectName(int8(sect)) {
						logic.ClientID = clientID
					}
					config.RegisterSkillLogic(logic)
				}
			}
		}
	}
}

// DefaultLearnedSkillsForSect 返回各门派基础初始技能
func DefaultLearnedSkillsForSect(sectCode int) []*LearnedSkill {
	if sectCode < 1 || sectCode > 8 {
		sectCode = int(SectShushan)
	}
	BindCatalogSkillClientIDs()
	pageCount := SkillListPageCount(sectCode, SkillListTabMenJi)
	out := make([]*LearnedSkill, 0, pageCount*SkillListRowsPerPage)
	for page := 0; page < pageCount; page++ {
		rows := SkillListRows(sectCode, SkillListTabMenJi, page)
		for idx, row := range rows {
			clientID := ResolveSkillClientID(sectCode, SkillListTabMenJi, page, idx, row.Name)
			costVal := int32(15)
			if logic := config.GetSkillLogic(row.Name); logic != nil && logic.CostMP > 0 {
				costVal = logic.CostMP
			}
			out = append(out, &LearnedSkill{
				SkillID:     clientID,
				Name:        row.Name,
				Level:       1,
				Proficiency: 0,
				CostType:    0,
				CostValue:   costVal,
				AutoCast:    false,
			})
		}
	}
	return out
}

func FormatSkillCostText(costType int8, costValue int32) string {
	switch costType {
	case 1:
		return fmt.Sprintf("%d 气血", costValue)
	case 2:
		return fmt.Sprintf("%d 怒气", costValue)
	default:
		return fmt.Sprintf("%d 法力", costValue)
	}
}
