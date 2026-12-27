package skill

import (
	"fmt"
	"math"
	"sort"
	"sync"

	"tw_wind/config"
	"tw_wind/lib/ui"
)

// 技能界面标签页与分页约束
const (
	TabMenJi   = 0 // 门派战斗技能
	TabMenXiu  = 1 // 门派修真心法
	TabTongXiu = 2 // 江湖通用修习
	TabLife    = 3 // 生活辅助技艺
	TabFabao   = 4 // 已佩戴法宝祭宝特技

	MaxPages    = 32
	RowsPerPage = 5
)

// 门派编码（与角色门派编码一致）
const (
	SectWushuang int8 = 1
	SectYingwu   int8 = 2
	SectBiyun    int8 = 3
	SectShushan  int8 = 4
	SectKunlun   int8 = 5
	SectPenglai  int8 = 6
	SectXinghun  int8 = 7
	SectTianxuan int8 = 8
)

// 辅助生活技能编号
const (
	LifeSkillFitness    int32 = 101 // 强身术：按百分比提升气血上限
	LifeSkillMeditation int32 = 102 // 冥想术：提升法力上限点数
	LifeSkillAlchemy    int32 = 103 // 炼药术：提高炼药品质成功率
	LifeSkillCooking    int32 = 104 // 烹饪术：提高烹饪品质
	LifeSkillForging    int32 = 105 // 打造术：制造高品质武器
	LifeSkillTailoring  int32 = 106 // 裁缝术：制造高品质护具
	LifeSkillBreathing  int32 = 107 // 调息术：每回合初回复气血
	LifeSkillFocus      int32 = 108 // 凝神术：每回合初回复法力
)

type listKey struct {
	sect int
	tab  int
	page int
}

// CatalogEntry 技能列表单行配置
type CatalogEntry struct {
	Name        string
	DisplayName string
	MaxLevel    int16
	IconID      int32 // 图标索引（sheet/10000*100 + frame）
	CanToggle   bool  // 是否为战内常驻开关技（开战自动生效，不占回合）
}

// ShownName 返回技能展示名称
func (e CatalogEntry) ShownName() string {
	if e.DisplayName != "" {
		return e.DisplayName
	}
	return e.Name
}

// DefaultTemplate 角色创建时门派初始招式模板
type DefaultTemplate struct {
	SkillID   int32
	Name      string
	Level     int16
	CostType  int8
	CostValue int32
}

// IconID 计算客户端 a.a(iconID) 图标索引（sheet/10000*100 + frame）
func IconID(sheet, frame int32) int32 {
	return sheet/10000*100 + frame
}

// IconResource 根据 1103 风格的 IconID 拆解贴图资源号与帧号
func IconResource(iconID int32) (int32, byte) {
	return ui.IconResource(iconID)
}

var (
	catalogMu    sync.RWMutex
	catalogPages = map[listKey][]CatalogEntry{}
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
	BindCatalogClientIDs()
}

// SectName 返回门派编码对应的中文门派名称
func SectName(sect int8) string {
	if name := config.SectShortName(sect); name != "" {
		return name
	}
	return "未知门派"
}

// SectStringToCode 将中文门派名映射为门派编码
func SectStringToCode(sect string) int {
	code := config.ParseSectCode(sect)
	if code >= 1 && code <= 8 {
		return int(code)
	}
	return 0
}

// TabStringToCode 将中文页签名映射为标签页编码
func TabStringToCode(tab string) int {
	switch tab {
	case "门技":
		return TabMenJi
	case "门修":
		return TabMenXiu
	case "通修":
		return TabTongXiu
	case "生活":
		return TabLife
	default:
		return TabMenJi
	}
}

type catalogRowWithSlot struct {
	entry CatalogEntry
	slot  int
}

// SyncCatalogFromConfig 从配置表加载技能数据并重建分页目录
func SyncCatalogFromConfig() {
	allSkills := config.GetAllSkills()
	if len(allSkills) == 0 {
		return
	}

	catalogMu.Lock()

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
			if tabCode == TabMenXiu || tabCode == TabTongXiu || tabCode == TabLife {
				maxLevel = 150
			} else {
				maxLevel = 10
			}
		}

		iconID := sk.IconID
		if iconID <= 0 {
			iconID = IconID(5511616, 12)
		}

		entry := CatalogEntry{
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

		key := listKey{sect: k.sect, tab: k.tab, page: k.page}
		out := make([]CatalogEntry, 0, RowsPerPage)
		for _, item := range list {
			out = append(out, item.entry)
			if len(out) == RowsPerPage {
				break
			}
		}
		catalogPages[key] = out
	}
	catalogMu.Unlock()
	BindCatalogClientIDs()
}

func registerWushuangCatalog() {
	setCatalogPage(int(SectWushuang), TabMenJi, 0, []CatalogEntry{
		{Name: "无懈可击", MaxLevel: 10, IconID: IconID(5511616, 24)},
		{Name: "东风破", MaxLevel: 10, IconID: IconID(5871616, 26)},
		{Name: "无双突", MaxLevel: 20, IconID: IconID(5871616, 34)},
		{Name: "万岳朝宗", MaxLevel: 11, IconID: IconID(5871616, 34)},
		{Name: "横扫千军", MaxLevel: 10, IconID: IconID(5871616, 34)},
	})
	setCatalogPage(int(SectWushuang), TabMenJi, 1, []CatalogEntry{
		{Name: "千里神行", MaxLevel: 1, IconID: IconID(5871616, 1)},
		{Name: "回马枪", MaxLevel: 20, IconID: IconID(5511616, 12)},
		{Name: "威震四方", MaxLevel: 10, IconID: IconID(5511616, 20)},
		{Name: "勇者无惧", MaxLevel: 10, IconID: IconID(5511616, 24)},
		{Name: "暴雨梨花", MaxLevel: 10, IconID: IconID(5871616, 24)},
	})
	setCatalogPage(int(SectWushuang), TabMenJi, 2, []CatalogEntry{
		{Name: "热血沸腾", MaxLevel: 10, IconID: IconID(5511616, 21)},
	})
	setCatalogPage(int(SectWushuang), TabMenXiu, 0, []CatalogEntry{
		{Name: "十方无敌", MaxLevel: 150, IconID: IconID(5511616, 12)},
		{Name: "金钟罩", MaxLevel: 150, IconID: IconID(5511616, 25)},
		{Name: "铁布衫", MaxLevel: 150, IconID: IconID(5511616, 24)},
		{Name: "罗汉金身", MaxLevel: 150, IconID: IconID(5511616, 5)},
		{Name: "无双一击", MaxLevel: 150, IconID: IconID(5871616, 30)},
	})
	setCatalogPage(int(SectWushuang), TabMenXiu, 1, []CatalogEntry{
		{Name: "天衣无缝", MaxLevel: 150, IconID: IconID(5871616, 26)},
		{Name: "血战八方", MaxLevel: 12, IconID: IconID(5871616, 34)},
		{Name: "游梦斩龙", MaxLevel: 10, IconID: IconID(5511616, 8)},
		{Name: "乾坤乱象", MaxLevel: 10, IconID: IconID(5871616, 2)},
		{Name: "太虚生化", MaxLevel: 10, IconID: IconID(5871616, 7)},
	})
}

func registerYingwuCatalog() {
	setCatalogPage(int(SectYingwu), TabMenJi, 0, []CatalogEntry{
		{Name: "丧魂斩", MaxLevel: 20, IconID: IconID(5511616, 12)},
		{Name: "无影催命", MaxLevel: 10, IconID: IconID(5871616, 34)},
		{Name: "残影诀", MaxLevel: 10, IconID: IconID(5511616, 16)},
		{Name: "移行换影", MaxLevel: 1, IconID: IconID(5871616, 1)},
		{Name: "残影心法", MaxLevel: 10, IconID: IconID(5511616, 16)},
	})
	setCatalogPage(int(SectYingwu), TabMenJi, 1, []CatalogEntry{
		{Name: "疾影索魂", MaxLevel: 10, IconID: IconID(5511616, 18)},
		{Name: "血影狂刀", MaxLevel: 10, IconID: IconID(5871616, 25)},
		{Name: "天目", MaxLevel: 10, IconID: IconID(5871616, 24)},
		{Name: "空冥", MaxLevel: 10, IconID: IconID(5871616, 3)},
	})
	setCatalogPage(int(SectYingwu), TabMenJi, 2, []CatalogEntry{
		{Name: "暗影突袭", MaxLevel: 10, IconID: IconID(5511616, 17)},
		{Name: "绝影身法", MaxLevel: 10, IconID: IconID(5511616, 20)},
	})
	setCatalogPage(int(SectYingwu), TabMenXiu, 0, []CatalogEntry{
		{Name: "无影刀法", MaxLevel: 150, IconID: IconID(5511616, 10)},
		{Name: "秘术", MaxLevel: 150, IconID: IconID(5511616, 25)},
		{Name: "铁肤", MaxLevel: 150, IconID: IconID(5511616, 24)},
		{Name: "刚体", MaxLevel: 150, IconID: IconID(5511616, 5)},
		{Name: "影舞", MaxLevel: 150, IconID: IconID(5871616, 26)},
	})
}

func registerBiyunCatalog() {
	setCatalogPage(int(SectBiyun), TabMenJi, 0, []CatalogEntry{
		{Name: "百步穿杨", MaxLevel: 20, IconID: IconID(5871616, 34)},
		{Name: "乘风破浪", MaxLevel: 10, IconID: IconID(5871616, 32)},
		{Name: "漫天星雨", MaxLevel: 10, IconID: IconID(5511616, 12)},
		{Name: "龙息术", MaxLevel: 10, IconID: IconID(5871616, 2)},
		{Name: "龙啸九天", MaxLevel: 10, IconID: IconID(5511616, 7)},
	})
	setCatalogPage(int(SectBiyun), TabMenJi, 1, []CatalogEntry{
		{Name: "双龙之箭", MaxLevel: 10, IconID: IconID(5871616, 24)},
		{Name: "流星赶月", MaxLevel: 10, IconID: IconID(5511616, 6)},
		{Name: "潜龙勿用", MaxLevel: 1, IconID: IconID(5871616, 1)},
		{Name: "神龙摆尾", MaxLevel: 20, IconID: IconID(5511616, 12)},
		{Name: "亢龙有悔", MaxLevel: 10, IconID: IconID(5871616, 35)},
	})
	setCatalogPage(int(SectBiyun), TabMenJi, 2, []CatalogEntry{
		{Name: "逆鳞诀", MaxLevel: 10, IconID: IconID(5871616, 32)},
		{Name: "凝霜之箭", MaxLevel: 10, IconID: IconID(5871616, 26)},
	})
	setCatalogPage(int(SectBiyun), TabMenXiu, 0, []CatalogEntry{
		{Name: "龙之力", MaxLevel: 150, IconID: IconID(5871616, 34)},
		{Name: "龙之魄", MaxLevel: 150, IconID: IconID(5511616, 25)},
		{Name: "龙之体", MaxLevel: 150, IconID: IconID(5511616, 24)},
		{Name: "龙之心", MaxLevel: 150, IconID: IconID(5511616, 5)},
		{Name: "龙之魂", MaxLevel: 150, IconID: IconID(5871616, 22)},
	})
	setCatalogPage(int(SectBiyun), TabMenXiu, 1, []CatalogEntry{
		{Name: "龙之灵", MaxLevel: 150, IconID: IconID(5871616, 23)},
		{Name: "龙腾九霄", MaxLevel: 12, IconID: IconID(5871616, 34)},
		{Name: "游梦斩龙", MaxLevel: 10, IconID: IconID(5511616, 8)},
		{Name: "天诛地灭", MaxLevel: 10, IconID: IconID(5871616, 32)},
	})
}

func registerShushanCatalog() {
	setCatalogPage(int(SectShushan), TabMenJi, 0, []CatalogEntry{
		{Name: "御剑诀", MaxLevel: 20, IconID: IconID(5511616, 12)},
		{Name: "万剑归宗", MaxLevel: 10, IconID: IconID(5871616, 34)},
		{Name: "剑气纵横", MaxLevel: 10, IconID: IconID(5871616, 25)},
		{Name: "仙剑护体", MaxLevel: 10, IconID: IconID(5511616, 24), CanToggle: true},
		{Name: "人剑合一", MaxLevel: 10, IconID: IconID(5871616, 1)},
	})
	setCatalogPage(int(SectShushan), TabMenJi, 1, []CatalogEntry{
		{Name: "断岳斩", MaxLevel: 10, IconID: IconID(5511616, 18)},
		{Name: "无极天罡", MaxLevel: 10, IconID: IconID(5871616, 26)},
		{Name: "紫霄剑芒", MaxLevel: 10, IconID: IconID(5871616, 12)},
		{Name: "化境归真", MaxLevel: 1, IconID: IconID(5871616, 7)},
	})
	setCatalogPage(int(SectShushan), TabMenXiu, 0, []CatalogEntry{
		{Name: "蜀山剑道", MaxLevel: 150, IconID: IconID(5511616, 10)},
		{Name: "太乙清心", MaxLevel: 150, IconID: IconID(5511616, 25)},
		{Name: "金顶玄功", MaxLevel: 150, IconID: IconID(5511616, 24)},
		{Name: "两仪归元", MaxLevel: 150, IconID: IconID(5511616, 5)},
		{Name: "无上剑心", MaxLevel: 150, IconID: IconID(5871616, 26)},
	})
}

func registerKunlunCatalog() {
	setCatalogPage(int(SectKunlun), TabMenJi, 0, []CatalogEntry{
		{Name: "火神护体", MaxLevel: 10, IconID: IconID(5871616, 28)},
		{Name: "三昧真火", MaxLevel: 10, IconID: IconID(5511616, 5)},
		{Name: "天火燎原", MaxLevel: 10, IconID: IconID(5871616, 25)},
		{Name: "腾云驾雾", MaxLevel: 1, IconID: IconID(5871616, 1)},
		{Name: "唤雷咒", MaxLevel: 10, IconID: IconID(5871616, 12)},
	})
	setCatalogPage(int(SectKunlun), TabMenJi, 1, []CatalogEntry{
		{Name: "火海刀山", MaxLevel: 10, IconID: IconID(5511616, 21)},
		{Name: "离火攻心", MaxLevel: 10, IconID: IconID(5871616, 23)},
		{Name: "飞仙护体", MaxLevel: 10, IconID: IconID(5511616, 24), CanToggle: true},
		{Name: "雷神护体", MaxLevel: 10, IconID: IconID(5871616, 35), CanToggle: true},
		{Name: "九天神雷", MaxLevel: 10, IconID: IconID(5511616, 23)},
	})
	setCatalogPage(int(SectKunlun), TabMenJi, 2, []CatalogEntry{
		{Name: "雷霆万钧", MaxLevel: 10, IconID: IconID(5871616, 12)},
	})
	setCatalogPage(int(SectKunlun), TabMenXiu, 0, []CatalogEntry{
		{Name: "游梦斩龙", MaxLevel: 10, IconID: IconID(5511616, 8)},
		{Name: "海天一线", MaxLevel: 10, IconID: IconID(5871616, 14)},
		{Name: "力断锋芒", MaxLevel: 10, IconID: IconID(5511616, 9)},
		{Name: "天尊灭法", MaxLevel: 150, IconID: IconID(5871616, 32)},
		{Name: "神道无念", MaxLevel: 150, IconID: IconID(5511616, 25)},
	})
	setCatalogPage(int(SectKunlun), TabMenXiu, 1, []CatalogEntry{
		{Name: "混元道果", MaxLevel: 150, IconID: IconID(5871616, 31)},
		{Name: "聚神凝气", MaxLevel: 150, IconID: IconID(5511616, 5)},
		{Name: "控火秘术", MaxLevel: 150, IconID: IconID(5511616, 23)},
		{Name: "掌电秘术", MaxLevel: 150, IconID: IconID(5511616, 1)},
		{Name: "万法无常", MaxLevel: 12, IconID: IconID(5871616, 32)},
	})
}

func registerPenglaiCatalog() {
	setCatalogPage(int(SectPenglai), TabMenJi, 0, []CatalogEntry{
		{Name: "海纳百川", MaxLevel: 10, IconID: IconID(5871616, 2)},
		{Name: "明镜止水", MaxLevel: 10, IconID: IconID(5871616, 17)},
		{Name: "烈风舞", MaxLevel: 20, IconID: IconID(5871616, 21)},
		{Name: "自在逍遥", MaxLevel: 10, IconID: IconID(5871616, 0)},
		{Name: "乙木仙遁", MaxLevel: 1, IconID: IconID(5871616, 1)},
	})
	setCatalogPage(int(SectPenglai), TabMenJi, 1, []CatalogEntry{
		{Name: "回魂咒", MaxLevel: 10, IconID: IconID(5871616, 16)},
		{Name: "如沐春风", MaxLevel: 1, IconID: IconID(5871616, 7)},
		{Name: "三花聚顶", MaxLevel: 10, IconID: IconID(5871616, 6)},
		{Name: "甘露咒", MaxLevel: 20, IconID: IconID(5871616, 16)},
		{Name: "梦境缠绕", MaxLevel: 10, IconID: IconID(5871616, 9)},
	})
	setCatalogPage(int(SectPenglai), TabMenJi, 2, []CatalogEntry{
		{Name: "五朝元气", MaxLevel: 10, IconID: IconID(5871616, 20), CanToggle: true},
		{Name: "醍醐灌顶", MaxLevel: 10, IconID: IconID(5871616, 35)},
	})
	setCatalogPage(int(SectPenglai), TabMenXiu, 0, []CatalogEntry{
		{Name: "知己知彼", MaxLevel: 10, IconID: IconID(5511616, 22)},
		{Name: "海天一线", MaxLevel: 10, IconID: IconID(5871616, 14)},
		{Name: "身如菩提", MaxLevel: 10, IconID: IconID(5511616, 24)},
		{Name: "潇湘仙法", MaxLevel: 150, IconID: IconID(5871616, 32)},
		{Name: "自在心法", MaxLevel: 150, IconID: IconID(5511616, 25)},
	})
	setCatalogPage(int(SectPenglai), TabMenXiu, 1, []CatalogEntry{
		{Name: "韦陀护法", MaxLevel: 150, IconID: IconID(5511616, 24)},
		{Name: "稳心固念", MaxLevel: 150, IconID: IconID(5871616, 28)},
		{Name: "云雾令", MaxLevel: 150, IconID: IconID(5511616, 4)},
		{Name: "莲华妙法", MaxLevel: 150, IconID: IconID(5871616, 29)},
		{Name: "玉壶冰心", MaxLevel: 12, IconID: IconID(5871616, 32)},
	})
}

func registerXinghunCatalog() {
	setCatalogPage(int(SectXinghun), TabMenJi, 0, []CatalogEntry{
		{Name: "裂地咒", MaxLevel: 20, IconID: IconID(5871616, 11)},
		{Name: "碎石破", MaxLevel: 10, IconID: IconID(5871616, 10)},
		{Name: "土灵咒", MaxLevel: 10, IconID: IconID(5871616, 17)},
		{Name: "地狱锢魂", MaxLevel: 1, IconID: IconID(5871616, 14)},
		{Name: "催眠符", MaxLevel: 10, IconID: IconID(5871616, 9)},
	})
	setCatalogPage(int(SectXinghun), TabMenJi, 1, []CatalogEntry{
		{Name: "杀气诀", MaxLevel: 10, IconID: IconID(5871616, 34)},
		{Name: "斗转星移", MaxLevel: 1, IconID: IconID(5871616, 1)},
		{Name: "天外魔音", MaxLevel: 12, IconID: IconID(5511616, 20)},
		{Name: "飞沙走石", MaxLevel: 10, IconID: IconID(5871616, 11)},
		{Name: "冥王暴杀", MaxLevel: 10, IconID: IconID(5871616, 8)},
	})
	setCatalogPage(int(SectXinghun), TabMenXiu, 0, []CatalogEntry{
		{Name: "海天一线", MaxLevel: 10, IconID: IconID(5871616, 14)},
		{Name: "身如菩提", MaxLevel: 10, IconID: IconID(5511616, 24)},
		{Name: "幽冥之力", MaxLevel: 150, IconID: IconID(5871616, 32)},
		{Name: "魔息之术", MaxLevel: 150, IconID: IconID(5511616, 25)},
		{Name: "定心之术", MaxLevel: 150, IconID: IconID(5511616, 24)},
	})
	setCatalogPage(int(SectXinghun), TabMenXiu, 1, []CatalogEntry{
		{Name: "通幽大法", MaxLevel: 150, IconID: IconID(5511616, 5)},
		{Name: "地遁之法", MaxLevel: 150, IconID: IconID(5871616, 11)},
		{Name: "混元奇术", MaxLevel: 150, IconID: IconID(5871616, 29)},
		{Name: "天残地缺", MaxLevel: 12, IconID: IconID(5871616, 32)},
		{Name: "天罗地网", MaxLevel: 10, IconID: IconID(5871616, 15)},
	})
}

func registerTianxuanCatalog() {
	setCatalogPage(int(SectTianxuan), TabMenJi, 0, []CatalogEntry{
		{Name: "气冲霄汉", MaxLevel: 6, IconID: IconID(5871616, 17)},
		{Name: "风卷残云", MaxLevel: 10, IconID: IconID(5871616, 15)},
		{Name: "莹雪追风", MaxLevel: 10, IconID: IconID(5871616, 32)},
		{Name: "倒转乾坤", MaxLevel: 20, IconID: IconID(5871616, 35)},
		{Name: "踏雪无踪", MaxLevel: 1, IconID: IconID(5871616, 1)},
	})
	setCatalogPage(int(SectTianxuan), TabMenJi, 1, []CatalogEntry{
		{Name: "轮回决", MaxLevel: 10, IconID: IconID(5871616, 16)},
		{Name: "乾坤妙法", MaxLevel: 10, IconID: IconID(5871616, 5)},
		{Name: "冰心诀", MaxLevel: 13, IconID: IconID(5511616, 28)},
		{Name: "灵动九天", MaxLevel: 10, IconID: IconID(5511616, 25), CanToggle: true},
		{Name: "苍云之刃", MaxLevel: 10, IconID: IconID(5871616, 34)},
	})
	setCatalogPage(int(SectTianxuan), TabMenJi, 2, []CatalogEntry{
		{Name: "寒露化雨", MaxLevel: 10, IconID: IconID(5871616, 4), CanToggle: true},
		{Name: "天霜落", MaxLevel: 20, IconID: IconID(5511616, 4)},
		{Name: "玄晶斩", MaxLevel: 10, IconID: IconID(5511616, 4)},
		{Name: "甘泽心法", MaxLevel: 1, IconID: IconID(5871616, 1)},
	})
	setCatalogPage(int(SectTianxuan), TabMenXiu, 0, []CatalogEntry{
		{Name: "游梦斩龙", MaxLevel: 10, IconID: IconID(5511616, 8)},
		{Name: "海天一线", MaxLevel: 10, IconID: IconID(5871616, 14)},
		{Name: "天罡战气", MaxLevel: 150, IconID: IconID(5871616, 32)},
		{Name: "宁心诀", MaxLevel: 150, IconID: IconID(5511616, 25)},
		{Name: "宁气诀", MaxLevel: 150, IconID: IconID(5511616, 24)},
	})
	setCatalogPage(int(SectTianxuan), TabMenXiu, 1, []CatalogEntry{
		{Name: "天神护体", MaxLevel: 150, IconID: IconID(5511616, 5)},
		{Name: "天霜之寒", MaxLevel: 150, IconID: IconID(5511616, 8)},
		{Name: "两仪调和", MaxLevel: 150, IconID: IconID(5871616, 29)},
		{Name: "烟波浩渺", MaxLevel: 12, IconID: IconID(5871616, 32)},
		{Name: "天诛地灭", MaxLevel: 10, IconID: IconID(5871616, 32)},
	})
}

func registerUniversalCatalog() {
	universalTongXiu := []CatalogEntry{
		{Name: "强身术", MaxLevel: 120, IconID: IconID(5511616, 24)},
		{Name: "冥想法", MaxLevel: 120, IconID: IconID(5511616, 5)},
		{Name: "遁地术", MaxLevel: 1, IconID: IconID(5871616, 1)},
	}
	universalLife := []CatalogEntry{
		{Name: "炼药术", MaxLevel: 100, IconID: IconID(5511616, 17)},
		{Name: "烹饪术", MaxLevel: 100, IconID: IconID(5511616, 19)},
		{Name: "锻造术", MaxLevel: 100, IconID: IconID(5511616, 22)},
	}
	for sect := int(SectWushuang); sect <= int(SectTianxuan); sect++ {
		setCatalogPage(sect, TabTongXiu, 0, universalTongXiu)
		setCatalogPage(sect, TabLife, 0, universalLife)
	}
}

func setCatalogPage(sect, tab, page int, rows []CatalogEntry) {
	if sect < 1 || sect > 8 || tab < 0 || tab > 3 || page < 0 || page >= MaxPages {
		return
	}
	key := listKey{sect: sect, tab: tab, page: page}
	out := make([]CatalogEntry, 0, RowsPerPage)
	for _, r := range rows {
		if r.Name == "" && r.DisplayName == "" {
			continue
		}
		out = append(out, r)
		if len(out) == RowsPerPage {
			break
		}
	}
	if len(out) == 0 {
		delete(catalogPages, key)
		return
	}
	catalogPages[key] = out
}

// PageCount 返回指定门派与页签下的总分页数
func PageCount(sectCode, tab int) int {
	catalogMu.RLock()
	defer catalogMu.RUnlock()
	maxPage := -1
	for k, rows := range catalogPages {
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

// ListRows 查询指定门派、页签与页码的展示行
func ListRows(sectCode, tab, page int) []CatalogEntry {
	if sectCode < 1 || sectCode > 8 || tab < 0 || tab > 3 || page < 0 || page >= MaxPages {
		return nil
	}
	catalogMu.RLock()
	defer catalogMu.RUnlock()
	rows := catalogPages[listKey{sect: sectCode, tab: tab, page: page}]
	if len(rows) == 0 {
		return nil
	}
	out := make([]CatalogEntry, len(rows))
	copy(out, rows)
	return out
}

// IsToggleable 判断技能是否可作为战内常驻开关技
func IsToggleable(name string) bool {
	catalogMu.RLock()
	defer catalogMu.RUnlock()
	keys := make([]listKey, 0, len(catalogPages))
	for k := range catalogPages {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].sect != keys[j].sect {
			return keys[i].sect < keys[j].sect
		}
		if keys[i].tab != keys[j].tab {
			return keys[i].tab < keys[j].tab
		}
		return keys[i].page < keys[j].page
	})
	for _, k := range keys {
		for _, row := range catalogPages[k] {
			if row.Name == name || (row.DisplayName != "" && row.DisplayName == name) {
				return row.CanToggle
			}
		}
	}
	return false
}

// IsUniversalSkillName 判断技能名称是否属于通修或生活等跨门派通用技能
func IsUniversalSkillName(name string) bool {
	if name == "" {
		return false
	}
	catalogMu.RLock()
	defer catalogMu.RUnlock()
	for k, rows := range catalogPages {
		if k.tab != TabTongXiu && k.tab != TabLife {
			continue
		}
		for _, row := range rows {
			if row.Name == name || (row.DisplayName != "" && row.DisplayName == name) {
				return true
			}
		}
	}
	return false
}

// SectSkillEntries 按页码与槽位顺序返回指定门派某页签下的全部技能目录条目
func SectSkillEntries(sectCode, tab int) []CatalogEntry {
	if sectCode < 1 || sectCode > 8 || (tab != TabMenJi && tab != TabMenXiu) {
		return nil
	}
	pageCount := PageCount(sectCode, tab)
	out := make([]CatalogEntry, 0, pageCount*RowsPerPage)
	for page := 0; page < pageCount; page++ {
		rows := ListRows(sectCode, tab, page)
		out = append(out, rows...)
	}
	return out
}

// ResolveClientID 映射技能的 ClientID
func ResolveClientID(sectCode, tab, page, idx int, name string) int32 {
	if name == "御剑诀" {
		return 111081
	}
	if name == "万剑归宗" {
		return 111082
	}
	return int32(110000 + sectCode*1000 + tab*100 + page*10 + idx + 1)
}

var bindCatalogOnce sync.Once

// BindCatalogClientIDs 将门派技能目录 ClientID 线程安全地绑定到 config.SkillLogic 注册表
func BindCatalogClientIDs() {
	for sect := int(SectWushuang); sect <= int(SectTianxuan); sect++ {
		sectLabel := SectName(int8(sect))
		pageCount := PageCount(sect, TabMenJi)
		for page := 0; page < pageCount; page++ {
			rows := ListRows(sect, TabMenJi, page)
			for idx, row := range rows {
				clientID := ResolveClientID(sect, TabMenJi, page, idx, row.Name)
				config.SetSkillClientID(row.Name, sectLabel, clientID)
			}
		}
	}
}

// DefaultTemplatesForSect 返回指定门派的初始默认招式模板列表
func DefaultTemplatesForSect(sectCode int) []DefaultTemplate {
	if sectCode < 1 || sectCode > 8 {
		sectCode = int(SectShushan)
	}
	bindCatalogOnce.Do(BindCatalogClientIDs)
	pageCount := PageCount(sectCode, TabMenJi)
	out := make([]DefaultTemplate, 0, pageCount*RowsPerPage)
	for page := 0; page < pageCount; page++ {
		rows := ListRows(sectCode, TabMenJi, page)
		for idx, row := range rows {
			clientID := ResolveClientID(sectCode, TabMenJi, page, idx, row.Name)
			costType := int8(0)
			costVal := int32(15)
			if logic := config.GetSkillLogic(row.Name); logic != nil {
				if logic.CostMaxHPRate > 0 {
					costType = 1
					costVal = int32(math.Round(logic.CostMaxHPRate * 100))
					if costVal < 1 {
						costVal = 1
					}
				} else if logic.CostMP > 0 {
					costVal = logic.CostMP
				}
			}
			out = append(out, DefaultTemplate{
				SkillID:   clientID,
				Name:      row.Name,
				Level:     1,
				CostType:  costType,
				CostValue: costVal,
			})
		}
	}
	return out
}

// FormatCostText 格式化技能消耗描述文案
func FormatCostText(costType int8, costValue int32) string {
	switch costType {
	case 1:
		return fmt.Sprintf("%d 气血", costValue)
	case 2:
		return fmt.Sprintf("%d 怒气", costValue)
	default:
		return fmt.Sprintf("%d 法力", costValue)
	}
}
