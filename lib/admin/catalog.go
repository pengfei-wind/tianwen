package admin

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/app"
	"tw_wind/lib/fabao"
	"tw_wind/lib/storage"
)

const (
	CatalogCategoryEquip         = "equip"
	CatalogCategoryFabao         = "fabao"
	CatalogCategoryFabaoMaterial = "fabao_material"
	CatalogCategoryFeather       = "feather"
	CatalogCategoryConsumable    = "consumable"
	CatalogCategoryMaterial      = "material"
)

const (
	MailAttachNone     = storage.MailAttachNone
	MailAttachBag      = storage.MailAttachBag
	MailAttachMaterial = storage.MailAttachMaterial

	catalogDefaultMaxStack int32 = 99
)

// CatalogItem 物品目录条目
type CatalogItem struct {
	Category   string `json:"category"`
	TemplateID int32  `json:"template_id"`
	Name       string `json:"name"`
	Detail     string `json:"detail"`
	MaxStack   int32  `json:"max_stack"`
}

// SearchCatalogItems 按分类与关键字搜索装备、消耗品与材料目录
func SearchCatalogItems(category, keyword string, limit int) []CatalogItem {
	cat := strings.ToLower(strings.TrimSpace(category))
	if cat == "" {
		cat = "all"
	}
	kw := strings.ToLower(strings.TrimSpace(keyword))
	if limit <= 0 {
		limit = 50
	} else if limit > 200 {
		limit = 200
	}

	items := make([]CatalogItem, 0, limit)
	appendMatch := func(entry CatalogItem) bool {
		if kw != "" && !matchCatalogKeyword(entry, kw) {
			return false
		}
		items = append(items, entry)
		return len(items) >= limit
	}

	if cat == "all" || cat == CatalogCategoryFabao {
		for _, entry := range listFabaoCatalog() {
			if appendMatch(entry) {
				return items
			}
		}
	}

	if cat == "all" || cat == CatalogCategoryFabaoMaterial {
		for _, entry := range listFabaoMaterialCatalog() {
			if appendMatch(entry) {
				return items
			}
		}
	}

	if cat == "all" || cat == CatalogCategoryConsumable {
		for _, entry := range listConsumableCatalog() {
			if appendMatch(entry) {
				return items
			}
		}
	}

	if cat == "all" || cat == CatalogCategoryMaterial {
		for _, entry := range listMaterialCatalog() {
			if appendMatch(entry) {
				return items
			}
		}
	}

	if cat == "all" || cat == CatalogCategoryEquip {
		for _, entry := range listEquipmentCatalog() {
			if appendMatch(entry) {
				return items
			}
		}
	}

	if cat == "all" || cat == CatalogCategoryFeather {
		for _, entry := range listCraftedFeatherCatalog() {
			if appendMatch(entry) {
				return items
			}
		}
	}

	return items
}

func matchCatalogKeyword(entry CatalogItem, kw string) bool {
	if strings.Contains(strings.ToLower(entry.Name), kw) {
		return true
	}
	if strings.Contains(strings.ToLower(entry.Detail), kw) {
		return true
	}
	if strings.Contains(strconv.FormatInt(int64(entry.TemplateID), 10), kw) {
		return true
	}
	if entry.TemplateID < 0 && strings.Contains(strconv.FormatUint(uint64(uint32(entry.TemplateID)), 10), kw) {
		return true
	}
	return false
}

func listFabaoCatalog() []CatalogItem {
	tpls := fabao.AllTemplates()
	out := make([]CatalogItem, 0, len(tpls))
	for _, tpl := range tpls {
		if tpl == nil {
			continue
		}
		out = append(out, CatalogItem{
			Category:   CatalogCategoryFabao,
			TemplateID: tpl.TemplateID,
			Name:       tpl.Name,
			Detail:     fmt.Sprintf("成品法宝 | %d级 | %s", tpl.RequiredLevel, tpl.Description),
			MaxStack:   1,
		})
	}
	return out
}

func listFabaoMaterialCatalog() []CatalogItem {
	specs := fabao.AllMaterialSpecs()
	out := make([]CatalogItem, 0, len(specs))
	for _, sp := range specs {
		if sp == nil {
			continue
		}
		detail := fmt.Sprintf("法宝材料 | 随身道具 | %s", sp.Description)
		if sp.Tier > 0 {
			detail = fmt.Sprintf("法宝材料 | 随身道具 | %d等 | %s", sp.Tier, sp.Description)
		}
		out = append(out, CatalogItem{
			Category:   CatalogCategoryFabaoMaterial,
			TemplateID: sp.TemplateID,
			Name:       sp.Name,
			Detail:     detail,
			MaxStack:   catalogDefaultMaxStack,
		})
	}
	return out
}

func listConsumableCatalog() []CatalogItem {
	potions := make([]config.PotionSpec, 0, len(config.PotionCatalog)+len(config.CultivationShopCatalog)+len(config.AutoRestorePoolCatalog))
	potions = append(potions, config.PotionCatalog...)
	potions = append(potions, config.CultivationShopCatalog...)
	potions = append(potions, config.AutoRestorePoolCatalog...)

	horns := config.AllDragonHornSpecs()
	feathers := config.AllFeatherTemplates()
	gems := config.AllTieredGemTemplates()

	out := make([]CatalogItem, 0, len(potions)+3+len(horns)+len(feathers)+len(gems))
	for i := range potions {
		spec := &potions[i]
		out = append(out, CatalogItem{
			Category:   CatalogCategoryConsumable,
			TemplateID: spec.TemplateID,
			Name:       spec.Name,
			Detail:     formatPotionCatalogDetail(spec),
			MaxStack:   catalogDefaultMaxStack,
		})
	}

	out = append(out, CatalogItem{
		Category:   CatalogCategoryConsumable,
		TemplateID: config.WingWutongCrystalID,
		Name:       config.WingWutongCrystalName,
		Detail:     "羽翼洗练道具 | 重铸羽翼附加属性",
		MaxStack:   catalogDefaultMaxStack,
	})

	out = append(out, CatalogItem{
		Category:   CatalogCategoryConsumable,
		TemplateID: config.CostumeReforgeCrystalID,
		Name:       config.CostumeReforgeCrystalName,
		Detail:     "时装洗炼材料 | 太虚四象阵产出",
		MaxStack:   catalogDefaultMaxStack,
	})

	out = append(out, CatalogItem{
		Category:   CatalogCategoryConsumable,
		TemplateID: config.MedusaEggID,
		Name:       config.MedusaEggName,
		Detail:     "宠物蛋 | 使用后获得宠物美杜莎",
		MaxStack:   catalogDefaultMaxStack,
	})

	for _, h := range horns {
		if h == nil {
			continue
		}
		out = append(out, CatalogItem{
			Category:   CatalogCategoryConsumable,
			TemplateID: h.TemplateID,
			Name:       h.Name,
			Detail:     fmt.Sprintf("开孔材料 | 开启第%d个凹槽 | 售价 %d 仙晶", h.Tier, h.PriceCrystal),
			MaxStack:   catalogDefaultMaxStack,
		})
	}

	for _, f := range feathers {
		if f == nil {
			continue
		}
		out = append(out, CatalogItem{
			Category:   CatalogCategoryConsumable,
			TemplateID: f.TemplateID,
			Name:       f.Name,
			Detail:     fmt.Sprintf("精羽 | %s | 成色 %d%%", f.TierName, f.StatScalePct),
			MaxStack:   catalogDefaultMaxStack,
		})
	}

	for _, g := range gems {
		if g == nil {
			continue
		}
		out = append(out, CatalogItem{
			Category:   CatalogCategoryConsumable,
			TemplateID: g.TemplateID,
			Name:       g.Name,
			Detail:     fmt.Sprintf("灵石 | %d等 | %s +%d", g.Level, g.StatName, g.Value),
			MaxStack:   catalogDefaultMaxStack,
		})
	}

	return out
}

func formatPotionCatalogDetail(spec *config.PotionSpec) string {
	if spec == nil {
		return ""
	}
	if desc := strings.TrimSpace(config.FormatPotionDetailDescription(spec, 0)); desc != "" {
		return strings.ReplaceAll(desc, "_", " | ")
	}
	return spec.Description
}

func listMaterialCatalog() []CatalogItem {
	mats := config.AllMaterialTemplates()
	out := make([]CatalogItem, 0, len(mats))
	for _, m := range mats {
		if m == nil {
			continue
		}
		out = append(out, CatalogItem{
			Category:   CatalogCategoryMaterial,
			TemplateID: m.TemplateID,
			Name:       m.Name,
			Detail:     fmt.Sprintf("打造材料 | %s | %d等", m.Family, m.Tier),
			MaxStack:   catalogDefaultMaxStack,
		})
	}
	return out
}

func listCraftedFeatherCatalog() []CatalogItem {
	specs := config.AllCraftedFeatherSpecs()
	out := make([]CatalogItem, 0, len(specs))
	for _, spec := range specs {
		if spec == nil {
			continue
		}
		stats := config.ComputeCraftedFeatherBaseStats(spec, 5, config.QualityImmortal)
		attrText := strings.Join(stats.FormatDetailLines(), " ")
		out = append(out, CatalogItem{
			Category:   CatalogCategoryFeather,
			TemplateID: spec.TemplateID,
			Name:       spec.Name,
			Detail:     fmt.Sprintf("成品羽毛 | 满额: %s", attrText),
			MaxStack:   1,
		})
	}
	return out
}

func listEquipmentCatalog() []CatalogItem {
	equips := config.GetAllEquipmentTemplates()
	sort.Slice(equips, func(i, j int) bool {
		if equips[i].RequiredLevel != equips[j].RequiredLevel {
			return equips[i].RequiredLevel < equips[j].RequiredLevel
		}
		return equips[i].TemplateID < equips[j].TemplateID
	})

	out := make([]CatalogItem, 0, len(equips))
	for _, tpl := range equips {
		if tpl == nil {
			continue
		}
		part := strings.TrimSpace(tpl.PartName)
		if part == "" {
			part = "装备"
		}
		sect := strings.TrimSpace(tpl.RequiredSect)
		if sect == "" {
			sect = "通用"
		}
		quality := strings.TrimSpace(tpl.Quality)
		if quality == "" {
			quality = "凡品"
		}
		out = append(out, CatalogItem{
			Category:   CatalogCategoryEquip,
			TemplateID: tpl.TemplateID,
			Name:       tpl.Name,
			Detail:     fmt.Sprintf("%s | %d级 | %s | %s", part, tpl.RequiredLevel, sect, quality),
			MaxStack:   1,
		})
	}
	for _, tpl := range config.VisibleCostumeTemplates() {
		if tpl == nil {
			continue
		}
		genderLabel := "通用"
		switch tpl.RequiredGender {
		case 1:
			genderLabel = "限男"
		case 2:
			genderLabel = "限女"
		}
		out = append(out, CatalogItem{
			Category:   CatalogCategoryEquip,
			TemplateID: tpl.TemplateID,
			Name:       tpl.Name,
			Detail:     fmt.Sprintf("时装 | %s | 仙品 | %s", genderLabel, tpl.Theme),
			MaxStack:   1,
		})
	}
	return out
}

// BuildCatalogItem 根据目录分类与模板编号构造物品实例及邮件附件类型
func BuildCatalogItem(category string, templateID int32, count int32, bind bool) (*app.Item, int8, error) {
	if templateID == 0 {
		return nil, MailAttachNone, fmt.Errorf("物品模板编号无效")
	}
	if count <= 0 {
		return nil, MailAttachNone, fmt.Errorf("物品数量必须大于 0")
	}

	cat := strings.ToLower(strings.TrimSpace(category))
	if cat == "" {
		cat = inferCatalogCategory(templateID)
	}

	switch cat {
	case CatalogCategoryFabao:
		if count != 1 {
			return nil, MailAttachNone, fmt.Errorf("单件法宝不可堆叠，数量必须为 1")
		}
		tpl, ok := fabao.GetTemplate(templateID)
		if !ok || tpl == nil {
			return nil, MailAttachNone, fmt.Errorf("未找到法宝模板 %d", templateID)
		}
		item := &app.Item{
			InstanceID:    app.NextItemInstanceID(),
			TemplateID:    fabao.ClientProtoID(tpl.KindIndex, tpl.Quality, tpl.IconFrame),
			Name:          tpl.Name,
			Type:          app.ItemTypeEquip,
			Slot:          app.EquipSlotTalisman,
			RequiredLevel: tpl.RequiredLevel,
			Quality:       tpl.Quality,
			Count:         1,
			MaxStack:      1,
			IsBind:        bind,
			Durability:    200,
			MaxDurability: 200,
		}
		item.SyncMetaFromTemplate()
		item.CalculateScore()
		return item, MailAttachBag, nil

	case CatalogCategoryFabaoMaterial:
		if count > catalogDefaultMaxStack {
			return nil, MailAttachNone, fmt.Errorf("单组法宝材料数量不能超过 %d", catalogDefaultMaxStack)
		}
		sp, ok := fabao.GetMaterialSpec(templateID)
		if !ok || sp == nil {
			return nil, MailAttachNone, fmt.Errorf("未找到法宝材料模板 %d", templateID)
		}
		item := &app.Item{
			InstanceID: app.NextItemInstanceID(),
			TemplateID: sp.TemplateID,
			Name:       sp.Name,
			Type:       app.ItemTypeGeneral,
			Slot:       app.EquipSlotNone,
			Quality:    sp.Quality,
			Count:      count,
			MaxStack:   catalogDefaultMaxStack,
			IsBind:     bind,
		}
		return item, MailAttachBag, nil

	case CatalogCategoryEquip:
		if count != 1 {
			return nil, MailAttachNone, fmt.Errorf("单件装备不可堆叠，数量必须为 1")
		}
		item, err := app.NewEquipmentItemFromTemplate(templateID, 0)
		if err != nil {
			return nil, MailAttachNone, err
		}
		item.Count = 1
		item.MaxStack = 1
		item.IsBind = bind
		return item, MailAttachBag, nil

	case CatalogCategoryFeather:
		if count != 1 {
			return nil, MailAttachNone, fmt.Errorf("单根成品羽毛不可堆叠，数量必须为 1")
		}
		spec, ok := config.GetCraftedFeatherSpec(templateID)
		if !ok || spec == nil {
			return nil, MailAttachNone, fmt.Errorf("未找到成品羽毛模板 %d", templateID)
		}
		quals := config.RollCraftedFeatherQualifications(spec, config.QualityImmortal, nil)
		finalStats := config.ComputeCraftedFeatherFinalStats(spec, 5, config.QualityImmortal, quals)
		item := &app.Item{
			InstanceID:     app.NextItemInstanceID(),
			TemplateID:     spec.TemplateID,
			Name:           spec.Name,
			Type:           app.ItemTypeGeneral,
			Slot:           app.EquipSlotNone,
			Quality:        config.QualityImmortal,
			FeatherTier:    5,
			IsIdentified:   true,
			Qualifications: quals,
			Count:          1,
			MaxStack:       1,
			IsBind:         bind,
			Stats: app.CombatStats{
				PhysAtk: finalStats.PhysAtk,
				MagAtk:  finalStats.MagAtk,
				PhysDef: finalStats.PhysDef,
				MagDef:  finalStats.MagDef,
				MaxHP:   finalStats.MaxHP,
			},
		}
		return item, MailAttachBag, nil

	case CatalogCategoryConsumable:
		if count > catalogDefaultMaxStack {
			return nil, MailAttachNone, fmt.Errorf("单组消耗品数量不能超过 %d", catalogDefaultMaxStack)
		}
		return buildConsumableItem(templateID, count, bind)

	case CatalogCategoryMaterial:
		if count > catalogDefaultMaxStack {
			return nil, MailAttachNone, fmt.Errorf("单组材料数量不能超过 %d", catalogDefaultMaxStack)
		}
		tpl, ok := config.GetMaterialTemplate(templateID)
		if !ok || tpl == nil {
			return nil, MailAttachNone, fmt.Errorf("未找到打造材料模板 %d", templateID)
		}
		item := &app.Item{
			InstanceID: app.NextItemInstanceID(),
			TemplateID: tpl.TemplateID,
			Name:       tpl.Name,
			Type:       app.ItemTypeGeneral,
			Slot:       app.EquipSlotNone,
			Count:      count,
			MaxStack:   catalogDefaultMaxStack,
			IsBind:     bind,
		}
		return item, MailAttachMaterial, nil

	default:
		return nil, MailAttachNone, fmt.Errorf("不支持的物品分类: %s", category)
	}
}

func inferCatalogCategory(templateID int32) string {
	if fabao.IsSupportedTemplateID(templateID) {
		return CatalogCategoryFabao
	}
	if fabao.IsMaterialTemplateID(templateID) {
		return CatalogCategoryFabaoMaterial
	}
	if config.IsCraftedFeatherTemplateID(templateID) {
		return CatalogCategoryFeather
	}
	if config.IsCostumeTemplateID(templateID) {
		return CatalogCategoryEquip
	}
	if _, ok := config.GetEquipmentTemplate(templateID); ok {
		return CatalogCategoryEquip
	}
	if _, ok := config.GetMaterialTemplate(templateID); ok {
		return CatalogCategoryMaterial
	}
	normID := config.NormalizeItemTemplateID(templateID)
	if _, ok := config.GetPotionSpec(normID); ok {
		return CatalogCategoryConsumable
	}
	if config.IsWingWutongCrystalID(normID) || config.IsCostumeReforgeCrystalID(normID) || config.IsMedusaEggID(normID) || config.IsDragonHornID(normID) {
		return CatalogCategoryConsumable
	}
	if _, ok := config.GetFeatherTemplate(normID); ok {
		return CatalogCategoryConsumable
	}
	if _, ok := config.GetGemTemplate(normID); ok {
		return CatalogCategoryConsumable
	}
	return ""
}

func buildConsumableItem(templateID int32, count int32, bind bool) (*app.Item, int8, error) {
	normID := config.NormalizeItemTemplateID(templateID)

	if spec, ok := config.GetPotionSpec(normID); ok && spec != nil {
		item := &app.Item{
			InstanceID: app.NextItemInstanceID(),
			TemplateID: spec.TemplateID,
			Name:       spec.Name,
			Type:       app.ItemTypeConsumable,
			Slot:       app.EquipSlotNone,
			Count:      count,
			MaxStack:   catalogDefaultMaxStack,
			IsBind:     bind,
		}
		item.Stats.MaxHP = spec.RestoreHP
		item.Stats.MaxMP = spec.RestoreMP
		if spec.Description != "" {
			item.Ext = map[string]any{"description": spec.Description}
		}
		return item, MailAttachBag, nil
	}

	if config.IsWingWutongCrystalID(normID) {
		item := &app.Item{
			InstanceID: app.NextItemInstanceID(),
			TemplateID: config.WingWutongCrystalID,
			Name:       config.WingWutongCrystalName,
			Type:       app.ItemTypeConsumable,
			Slot:       app.EquipSlotNone,
			Count:      count,
			MaxStack:   catalogDefaultMaxStack,
			IsBind:     bind,
		}
		return item, MailAttachBag, nil
	}

	if config.IsCostumeReforgeCrystalID(normID) {
		item := &app.Item{
			InstanceID: app.NextItemInstanceID(),
			TemplateID: config.CostumeReforgeCrystalID,
			Name:       config.CostumeReforgeCrystalName,
			Type:       app.ItemTypeConsumable,
			Slot:       app.EquipSlotNone,
			Count:      count,
			MaxStack:   catalogDefaultMaxStack,
			IsBind:     bind,
		}
		return item, MailAttachBag, nil
	}

	if hornSpec, ok := config.GetDragonHornSpec(normID); ok && hornSpec != nil {
		item := &app.Item{
			InstanceID: app.NextItemInstanceID(),
			TemplateID: hornSpec.TemplateID,
			Name:       hornSpec.Name,
			Type:       app.ItemTypeConsumable,
			Slot:       app.EquipSlotNone,
			Count:      count,
			MaxStack:   catalogDefaultMaxStack,
			IsBind:     bind,
		}
		return item, MailAttachBag, nil
	}

	if config.IsMedusaEggID(normID) {
		item := &app.Item{
			InstanceID: app.NextItemInstanceID(),
			TemplateID: config.MedusaEggID,
			Name:       config.MedusaEggName,
			Type:       app.ItemTypeConsumable,
			Slot:       app.EquipSlotNone,
			Count:      count,
			MaxStack:   catalogDefaultMaxStack,
			IsBind:     bind,
		}
		return item, MailAttachBag, nil
	}

	if tpl, ok := config.GetFeatherTemplate(normID); ok && tpl != nil {
		item := &app.Item{
			InstanceID: app.NextItemInstanceID(),
			TemplateID: tpl.TemplateID,
			Name:       tpl.Name,
			Type:       app.ItemTypeGeneral,
			Slot:       app.EquipSlotNone,
			Count:      count,
			MaxStack:   catalogDefaultMaxStack,
			IsBind:     bind,
		}
		return item, MailAttachBag, nil
	}

	if tpl, ok := config.GetGemTemplate(normID); ok && tpl != nil {
		item := &app.Item{
			InstanceID: app.NextItemInstanceID(),
			TemplateID: tpl.TemplateID,
			Name:       tpl.Name,
			Type:       app.ItemTypeGeneral,
			Slot:       app.EquipSlotNone,
			Count:      count,
			MaxStack:   catalogDefaultMaxStack,
			IsBind:     bind,
		}
		return item, MailAttachBag, nil
	}

	return nil, MailAttachNone, fmt.Errorf("未找到消耗品模板 %d", templateID)
}
