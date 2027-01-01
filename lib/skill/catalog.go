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
	hasAny := len(config.GetAllSkills()) > 0
	if !hasAny {
		return
	}

	catalogMu.Lock()
	for k := range catalogPages {
		if k.tab == TabMenJi || k.tab == TabMenXiu {
			delete(catalogPages, k)
		}
	}

	type pageKey struct {
		sect int
		tab  int
		page int
	}

	grouped := make(map[pageKey][]catalogRowWithSlot)

	for sectCode := int(SectWushuang); sectCode <= int(SectTianxuan); sectCode++ {
		sectRows := config.GetSkillsBySect(SectName(int8(sectCode)))
		for _, sk := range sectRows {
			// 内置回退技能没有页签字段且普通攻击行不入面板目录，跳过以避免抢占门技栏位
			if sk == nil || sk.Name == "" || sk.Tab == "" || config.IsNormalAttackRow(*sk) {
				continue
			}
			tabCode := TabStringToCode(sk.Tab)
			if tabCode != TabMenJi && tabCode != TabMenXiu {
				continue
			}
			maxLevel := sk.MaxLevel
			if maxLevel <= 0 {
				if tabCode == TabMenXiu {
					maxLevel = 150
				} else {
					maxLevel = 10
				}
			}

			iconID := sk.IconID
			if iconID <= 0 {
				iconID = IconID(5511616, 12)
			}

			key := pageKey{sect: sectCode, tab: tabCode, page: sk.Page}
			grouped[key] = append(grouped[key], catalogRowWithSlot{
				entry: CatalogEntry{
					Name:        sk.Name,
					DisplayName: sk.DisplayName,
					MaxLevel:    maxLevel,
					IconID:      iconID,
					CanToggle:   sk.CanToggle,
				},
				slot: sk.Slot,
			})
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

func registerUniversalCatalog() {
	baseLife := []CatalogEntry{
		{Name: "炼药术", MaxLevel: 100, IconID: IconID(5511616, 17)},
		{Name: "烹饪术", MaxLevel: 100, IconID: IconID(5511616, 19)},
		{Name: "锻造术", MaxLevel: 100, IconID: IconID(5511616, 22)},
	}

	tongXiuPages := make(map[int][]TongXiuSpec)
	var lifeMasteries []TongXiuSpec
	for _, spec := range AllTongXiuSpecs() {
		if spec.EffectiveTab() == TabLife {
			lifeMasteries = append(lifeMasteries, spec)
		} else {
			tongXiuPages[spec.Page] = append(tongXiuPages[spec.Page], spec)
		}
	}
	sort.SliceStable(lifeMasteries, func(i, j int) bool {
		return lifeMasteries[i].Slot < lifeMasteries[j].Slot
	})
	lifeEntries := make([]CatalogEntry, 0, len(lifeMasteries)+len(baseLife))
	for _, spec := range lifeMasteries {
		lifeEntries = append(lifeEntries, CatalogEntry{
			Name:     spec.Name,
			MaxLevel: spec.MaxLevel,
			IconID:   spec.IconID,
		})
	}
	lifeEntries = append(lifeEntries, baseLife...)

	pageNums := make([]int, 0, len(tongXiuPages))
	for pg := range tongXiuPages {
		pageNums = append(pageNums, pg)
	}
	sort.Ints(pageNums)

	for sect := int(SectWushuang); sect <= int(SectTianxuan); sect++ {
		for _, pg := range pageNums {
			specs := tongXiuPages[pg]
			sort.SliceStable(specs, func(i, j int) bool {
				return specs[i].Slot < specs[j].Slot
			})
			entries := make([]CatalogEntry, 0, len(specs))
			for _, spec := range specs {
				entries = append(entries, CatalogEntry{
					Name:     spec.Name,
					MaxLevel: spec.MaxLevel,
					IconID:   spec.IconID,
				})
			}
			setCatalogPage(sect, TabTongXiu, pg, entries)
		}
		setCatalogPage(sect, TabLife, 0, lifeEntries)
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
	switch name {
	case "强身术", "冥想法", "遁地术":
		return true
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
