package player

import (
	"fmt"
	"math"
	"strings"
	"time"

	"tw_wind/config"
	"tw_wind/lib/fabao"
)

// EquipSlotName 返回装备槽位中文名
func EquipSlotName(slot EquipSlot) string {
	switch slot {
	case EquipSlotHelmet:
		return "头部"
	case EquipSlotShoulder:
		return "护肩"
	case EquipSlotArmor:
		return "衣服"
	case EquipSlotBelt:
		return "腰带"
	case EquipSlotPants:
		return "护腿"
	case EquipSlotNecklace:
		return "项链"
	case EquipSlotCloak:
		return "披风"
	case EquipSlotBracer:
		return "护腕"
	case EquipSlotGloves:
		return "手套"
	case EquipSlotShoes:
		return "鞋子"
	case EquipSlotRingLeft:
		return "戒指"
	case EquipSlotRingRgt:
		return "饰品"
	case EquipSlotWeapon:
		return "武器"
	case EquipSlotTalisman:
		return "法宝"
	case EquipSlotWing:
		return "翅膀"
	default:
		return "装备"
	}
}

// FormatItemFallbackForViewer 在无专用模板文案时构造物品通用详情描述
func FormatItemFallbackForViewer(item *Item, viewerSect int8) string {
	if item == nil {
		return ""
	}
	if item.Type != ItemTypeEquip && item.Slot == EquipSlotNone {
		if gemTpl, ok := config.GetGemTemplate(item.TemplateID); ok && gemTpl != nil {
			return config.FormatGemDetailDescription(gemTpl, item.Count)
		}
		if featherTpl, ok := config.GetFeatherTemplate(item.TemplateID); ok && featherTpl != nil {
			return config.FormatFeatherDetailDescription(featherTpl, item.Count)
		}
		if config.IsWingWutongCrystalID(item.TemplateID) {
			return config.FormatWingWutongCrystalDetailDescription(item.Count)
		}
		if config.IsCostumeReforgeCrystalID(item.TemplateID) {
			return config.FormatCostumeReforgeCrystalDetailDescription(item.Count)
		}
		if config.IsMedusaEggID(item.TemplateID) {
			return config.FormatMedusaEggDetailDescription(item.Count)
		}
		if hornSpec, ok := config.GetDragonHornSpec(item.TemplateID); ok && hornSpec != nil {
			return config.FormatDragonHornDetailDescription(hornSpec, item.Count)
		}
		if fabaoMat, ok := fabao.GetMaterialSpec(item.TemplateID); ok && fabaoMat != nil {
			return fabao.FormatMaterialDetailDescription(fabaoMat, item.Count)
		}
		if craftedSpec, ok := config.GetCraftedFeatherSpec(item.TemplateID); ok && craftedSpec != nil {
			tier := item.FeatherTier
			if tier <= 0 {
				tier = 5
			}
			qual := item.Quality
			if qual <= 0 {
				qual = config.QualityImmortal
			}
			return config.FormatCraftedFeatherDetailDescription(craftedSpec, tier, qual, item.Qualifications, item.CreatorName)
		}
		cnt := item.Count
		if cnt <= 0 {
			cnt = 1
		}
		descText := "随身携带的修行物资"
		if item.Ext != nil {
			if raw, ok := item.Ext["description"].(string); ok && strings.TrimSpace(raw) != "" {
				descText = raw
			}
		}
		return strings.Join([]string{
			item.Name,
			"*9位置：*0随身",
			fmt.Sprintf("*9数量：*0%d", cnt),
			"*9描述：*0" + descText,
		}, "_")
	}

	colorTag := config.QualityColorTag(item.Quality)
	qualityName := config.QualityTierName(item.Quality)
	title := item.Name
	if item.IsWing() {
		qualityName = config.WingQualityTierName(item.Quality)
		title = config.FormatWingDisplayName(item.Name, item.Quality)
	} else if item.EnhanceLevel > 0 {
		title = fmt.Sprintf("+%d %s", item.EnhanceLevel, item.Name)
	}
	lines := []string{
		title,
		"*9位置：*0" + EquipSlotName(item.Slot),
		"*9品质：" + colorTag + qualityName,
		fmt.Sprintf("*9等级：*0%d", item.RequiredLevel),
	}
	if item.RequiredSect > 0 {
		if sectVal := config.FormatSectDetailValueForViewer(config.SectDisplayName(item.RequiredSect), viewerSect); sectVal != "" {
			lines = append(lines, "*9门派："+sectVal)
		}
	}
	lines = append(lines, fmt.Sprintf("*9耐久：*0%d/%d", item.Durability, item.MaxDurability))
	baseStats := item.Stats
	if item.EnhanceLevel > 0 {
		rate := float64(item.EnhanceLevel) * (config.DefaultUpgradePctPerLevel / 100.0)
		baseStats.PhysAtk += int32(math.Round(float64(item.Stats.PhysAtk) * rate))
		baseStats.MagAtk += int32(math.Round(float64(item.Stats.MagAtk) * rate))
		baseStats.PhysDef += int32(math.Round(float64(item.Stats.PhysDef) * rate))
		baseStats.MagDef += int32(math.Round(float64(item.Stats.MagDef) * rate))
		baseStats.MaxHP += int32(math.Round(float64(item.Stats.MaxHP) * rate))
		baseStats.MaxMP += int32(math.Round(float64(item.Stats.MaxMP) * rate))
		baseStats.Hit += int16(math.Round(float64(item.Stats.Hit) * rate))
	}
	attrAdded := false
	addStatLine := func(label string, val int32) {
		if val <= 0 {
			return
		}
		if !attrAdded {
			lines = append(lines, fmt.Sprintf("*9属性：*3%s +%d", label, val))
			attrAdded = true
		} else {
			lines = append(lines, fmt.Sprintf("　　　*3%s +%d", label, val))
		}
	}
	addStatLine("攻击", baseStats.PhysAtk)
	addStatLine("法攻", baseStats.MagAtk)
	addStatLine("物防", baseStats.PhysDef)
	addStatLine("法防", baseStats.MagDef)
	addStatLine("气血", baseStats.MaxHP)
	addStatLine("法力", baseStats.MaxMP)
	addStatLine("速度", int32(baseStats.Speed))
	addStatLine("命中", int32(baseStats.Hit))
	addStatLine("闪避", int32(baseStats.Dodge))
	if item.Slot == EquipSlotWing {
		addPctLine := func(label string, val int16) {
			if val <= 0 {
				return
			}
			pct := float64(val) / 100.0
			if !attrAdded {
				lines = append(lines, fmt.Sprintf("*9属性：*3%s +%.1f%%", label, pct))
				attrAdded = true
			} else {
				lines = append(lines, fmt.Sprintf("　　　*3%s +%.1f%%", label, pct))
			}
		}
		addPctLine("攻击强化", baseStats.PhysDamageBonus)
		addPctLine("法攻强化", baseStats.MagDamageBonus)
		addPctLine("防御强化", baseStats.PhysDamageReduce)
		addPctLine("法防强化", baseStats.MagDamageReduce)
		if baseStats.PhysCrit >= 100 {
			addStatLine("必杀攻击", int32(baseStats.PhysCrit)/10)
		}
		if baseStats.MagCrit >= 100 {
			addStatLine("法术暴击", int32(baseStats.MagCrit)/10)
		}
		if baseStats.PhysCritResist > 0 && baseStats.PhysCritResist == baseStats.MagCritResist {
			addStatLine("暴击回避", int32(baseStats.PhysCritResist)/10)
		} else {
			if baseStats.PhysCritResist > 0 {
				addStatLine("必杀回避", int32(baseStats.PhysCritResist)/10)
			}
			if baseStats.MagCritResist > 0 {
				addStatLine("法暴回避", int32(baseStats.MagCritResist)/10)
			}
		}
	} else {
		critDisplay := int32(baseStats.PhysCrit)
		if critDisplay >= 100 {
			critDisplay /= 100
		}
		addStatLine("暴击", critDisplay)
	}
	if item.CanAppraise() {
		if !item.IsIdentified {
			lines = append(lines, "*9资质：*0未鉴定")
		} else if len(item.Qualifications) > 0 {
			for i, q := range item.Qualifications {
				prefix := "　　　"
				if i == 0 {
					prefix = "*9资质："
				}
				lines = append(lines, fmt.Sprintf("%s*6%s %s +%d%%", prefix, q.StatName, q.TierName, q.Percent))
			}
		}
	}
	socketCount := item.SocketCount
	if item.IsWing() && socketCount < config.MaxEquipmentSockets {
		socketCount = config.MaxEquipmentSockets
	}
	lines = config.AppendSocketDetailLines(lines, socketCount, item.BuildSocketEntries())
	var appendLine string
	if item.IsWing() {
		appendLine = config.FormatWingAppendDetailLine(item.AppendStatKey, item.AppendLevel)
	} else {
		appendLine = config.FormatEquipAppendDetailLine(item.AppendStatKey, item.AppendLevel)
	}
	if appendLine != "" {
		lines = append(lines, appendLine)
	}
	if effectNames := item.SpecialEffectNames(); len(effectNames) > 0 {
		for i, eff := range effectNames {
			if i == 0 {
				lines = append(lines, "*9特效：*4"+eff)
			} else {
				lines = append(lines, "　　　*4"+eff)
			}
		}
	}
	bp := item.GetTotalBonusPoints()
	if bonusLines := (config.EquipmentBonusPoints{
		Strength:  bp.Strength,
		Defense:   bp.Defense,
		Vitality:  bp.Vitality,
		Intellect: bp.Intellect,
		Agility:   bp.Agility,
	}).FormatDetailLines(); len(bonusLines) > 0 {
		for i, bl := range bonusLines {
			if i == 0 {
				lines = append(lines, "*9附加属性：*4"+bl)
			} else {
				lines = append(lines, "　　　　　*4"+bl)
			}
		}
	}
	lines = append(lines, "*9描述：*0蕴含玄奇道韵的修真异宝")
	return strings.Join(lines, "_")
}

const (
	// MaxShopBuybackItems 商店回购栏容量上限，与客户端 v.a().h 的 10 格队列保持一致
	MaxShopBuybackItems = 10

	// ItemMonopolySkipAutoSell 客户端 ucMonopoly 标志位：跳过商店批量自动筛选并在丢弃时二次确认
	ItemMonopolySkipAutoSell int16 = 0x40
	// ItemMonopolyStackable 客户端 ucMonopoly 标志位：允许堆叠显示数量角标
	ItemMonopolyStackable int16 = 0x80

	// StorageSlotTag 随身仓库同步到客户端时的容器槽位标记
	StorageSlotTag         int8  = -50
	DefaultStorageRows     int16 = 2
	StorageSlotsPerRow     int16 = 9
	DefaultStorageCapacity int16 = DefaultStorageRows * StorageSlotsPerRow
	MaxStorageExpandCount  int8  = 8

	// MaxFriendIntimacy 好友度数值上限
	MaxFriendIntimacy int32 = 99999

	vipOfflineMinMinutes int32 = 10
	vipOfflineMaxMinutes int32 = 720
)

var warehouseExpandCrystalCosts = [8]int32{20, 50, 90, 120, 150, 190, 240, 300}

// ShopBuybackEntry 商店卖出后保留的原价回购记录
type ShopBuybackEntry struct {
	Item         *Item `json:"item"`
	BuybackCost  int64 `json:"buyback_cost"`
	UseReserve   bool  `json:"use_reserve"`
	FromMaterial bool  `json:"from_material,omitempty"`
	SoldAt       int64 `json:"sold_at"`
}

// IsEquipmentItem 判断物品是否为装备类型
func IsEquipmentItem(item *Item) bool {
	return item != nil && (item.Type == ItemTypeEquip || item.Slot != EquipSlotNone)
}

// EffectiveEquipQuality 返回装备的有效品质等级
func EffectiveEquipQuality(item *Item) int8 {
	if item == nil {
		return config.QualityCommon
	}
	if item.Quality > 0 {
		return item.Quality
	}
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		return config.ParseQualityTier(tpl.Quality)
	}
	return config.QualityCommon
}

// IsAutoSellEligibleEquipment 判断物品是否满足商店一键筛选条件（仅限仙品以下装备）
func IsAutoSellEligibleEquipment(item *Item) bool {
	if !IsEquipmentItem(item) {
		return false
	}
	if EffectiveEquipQuality(item) >= config.QualityImmortal {
		return false
	}
	return ResolveItemBasePrice(item) > 0
}

// ResolveItemBasePrice 计算物品在客户端 OpCode 1008 中展示的基准价格
func ResolveItemBasePrice(item *Item) int32 {
	if item == nil {
		return 0
	}
	if IsEquipmentItem(item) {
		var base int64
		if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
			if tpl.PriceSilver > 0 {
				base = tpl.PriceSilver
			} else if tpl.PriceCrystal > 0 {
				base = int64(tpl.PriceCrystal) * 100
			}
		}
		if base <= 0 {
			lv := int64(item.RequiredLevel)
			if lv <= 0 {
				lv = 1
			}
			base = lv * 200
		}
		switch EffectiveEquipQuality(item) {
		case config.QualityGood:
			base = base * 12 / 10
		case config.QualityFine:
			base = base * 15 / 10
		case config.QualityExquisite:
			base = base * 2
		case config.QualityImmortal:
			base = base * 3
		}
		if base < 2 {
			base = 2
		}
		if base > math.MaxInt32 {
			return math.MaxInt32
		}
		return int32(base)
	}

	if spec, ok := config.GetPotionSpec(item.TemplateID); ok && spec != nil {
		if spec.PriceSilver > 0 {
			return spec.PriceSilver
		}
		if spec.PriceCrystal > 0 {
			return spec.PriceCrystal * 100
		}
	}
	if item.TemplateID == StatRespecPillTemplateID {
		return 5000
	}
	if config.IsWingWutongCrystalID(item.TemplateID) {
		return config.WingWutongCrystalPriceCrystal * 100
	}
	if config.IsCostumeReforgeCrystalID(item.TemplateID) {
		return 500
	}
	if config.IsMedusaEggID(item.TemplateID) {
		return config.MedusaEggPriceCrystal * 100
	}
	if hornSpec, ok := config.GetDragonHornSpec(item.TemplateID); ok && hornSpec != nil {
		return hornSpec.PriceCrystal * 100
	}
	if tpl, ok := config.GetFeatherTemplate(item.TemplateID); ok && tpl != nil && tpl.PriceCrystal > 0 {
		return tpl.PriceCrystal * 100
	}
	if config.IsCraftedFeatherTemplateID(item.TemplateID) {
		tier := int32(item.FeatherTier)
		if tier <= 0 {
			tier = 1
		}
		return tier * 1000
	}
	return 0
}

// CalculateItemSellPrice 按客户端 VIP=1 口径计算物品卖出所得金额
func CalculateItemSellPrice(item *Item, qty int32) int64 {
	if item == nil {
		return 0
	}
	base := int64(ResolveItemBasePrice(item))
	if base <= 0 {
		return 1
	}

	isEquip := IsEquipmentItem(item)
	if isEquip {
		price := (base*13 + 5) / 10 / 2
		if item.MaxDurability > 0 && item.Durability > 0 && item.Durability < item.MaxDurability {
			price = price * int64(item.Durability) / int64(item.MaxDurability)
		}
		if price <= 0 {
			return 1
		}
		return price
	}

	sellQty := int64(qty)
	if sellQty <= 0 {
		sellQty = 1
	}
	isStackable := !config.IsCraftedFeatherTemplateID(item.TemplateID) && (item.MaxStack <= 0 || item.MaxStack > 1)
	protoID := config.NormalizeItemTemplateID(item.TemplateID)

	var price int64
	if item.IsBind && (protoID < 32768 || protoID > 1999999999 || isStackable) {
		unit := (base/10*13 + 5) / 10
		if isStackable {
			price = unit * sellQty
		} else {
			price = unit
		}
	} else {
		unit := (base*13 + 5) / 10 / 2
		if isStackable {
			price = unit * sellQty
		} else {
			price = unit
		}
	}
	if price <= 0 {
		return 1
	}
	return price
}

// RecordShopBuyback 追加一条卖出回购记录，超出容量上限时淘汰最早一条
func (p *Player) RecordShopBuyback(item *Item, buybackCost int64, useReserve bool, fromMaterial bool) *ShopBuybackEntry {
	if p == nil || item == nil {
		return nil
	}
	if buybackCost <= 0 {
		buybackCost = 1
	}
	entry := &ShopBuybackEntry{
		Item:         item,
		BuybackCost:  buybackCost,
		UseReserve:   useReserve,
		FromMaterial: fromMaterial,
		SoldAt:       time.Now().Unix(),
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.ShopBuyback = append(p.ShopBuyback, entry)
	if len(p.ShopBuyback) > MaxShopBuybackItems {
		p.ShopBuyback = p.ShopBuyback[len(p.ShopBuyback)-MaxShopBuybackItems:]
	}
	return entry
}

// FindShopBuyback 按实例 ID 查询可回购记录
func (p *Player) FindShopBuyback(instanceID int64) (*ShopBuybackEntry, bool) {
	if p == nil || instanceID == 0 {
		return nil, false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	for i := len(p.ShopBuyback) - 1; i >= 0; i-- {
		entry := p.ShopBuyback[i]
		if entry != nil && entry.Item != nil &&
			(entry.Item.InstanceID == instanceID || int32(entry.Item.InstanceID) == int32(instanceID)) {
			return entry, true
		}
	}
	return nil, false
}

// PopShopBuyback 按实例 ID 取出并移除一条回购记录
func (p *Player) PopShopBuyback(instanceID int64) (*ShopBuybackEntry, bool) {
	if p == nil || instanceID == 0 {
		return nil, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := len(p.ShopBuyback) - 1; i >= 0; i-- {
		entry := p.ShopBuyback[i]
		if entry != nil && entry.Item != nil &&
			(entry.Item.InstanceID == instanceID || int32(entry.Item.InstanceID) == int32(instanceID)) {
			p.ShopBuyback = append(p.ShopBuyback[:i], p.ShopBuyback[i+1:]...)
			return entry, true
		}
	}
	return nil, false
}

// SnapshotShopBuyback 返回当前回购列表的浅拷贝快照
func (p *Player) SnapshotShopBuyback() []*ShopBuybackEntry {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if len(p.ShopBuyback) == 0 {
		return nil
	}
	out := make([]*ShopBuybackEntry, len(p.ShopBuyback))
	copy(out, p.ShopBuyback)
	return out
}

// FindBagItemExact 在随身背包或材料背包中按实例 ID 精确查找物品
func (p *Player) FindBagItemExact(instanceID int64) (inv *Inventory, slot int16, item *Item, fromMaterial bool, ok bool) {
	if p == nil || instanceID == 0 {
		return nil, 0, nil, false, false
	}
	if p.Bag != nil {
		p.Bag.mu.RLock()
		for s, it := range p.Bag.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
				p.Bag.mu.RUnlock()
				return p.Bag, s, it, false, true
			}
		}
		p.Bag.mu.RUnlock()
	}
	if p.MaterialBag != nil {
		p.MaterialBag.mu.RLock()
		for s, it := range p.MaterialBag.Slots {
			if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
				p.MaterialBag.mu.RUnlock()
				return p.MaterialBag, s, it, true, true
			}
		}
		p.MaterialBag.mu.RUnlock()
	}
	return nil, 0, nil, false, false
}

// AddItemToInventory 将物品放入指定容器首个空位
func (p *Player) AddItemToInventory(inv *Inventory, defaultCap int16, item *Item) (int16, error) {
	if inv == nil || item == nil {
		return 0, fmt.Errorf("背包尚未就绪")
	}
	inv.mu.Lock()
	defer inv.mu.Unlock()
	capacity := inv.Capacity
	if capacity <= 0 {
		capacity = defaultCap
	}
	for i := int16(1); i <= capacity; i++ {
		if _, occupied := inv.Slots[i]; !occupied {
			inv.Slots[i] = item
			return i, nil
		}
	}
	return 0, fmt.Errorf("%s已满，无法容纳更多物品", inv.Name)
}

// HasFreeSlot 判断指定容器是否存在空闲格位
func (p *Player) HasFreeSlot(inv *Inventory, defaultCap int16) bool {
	if inv == nil {
		return false
	}
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	capacity := inv.Capacity
	if capacity <= 0 {
		capacity = defaultCap
	}
	for i := int16(1); i <= capacity; i++ {
		if _, occupied := inv.Slots[i]; !occupied {
			return true
		}
	}
	return false
}

// TryMergeStackToExistingBagSlot 目标背包无空位时尝试合并到同类未满格位
func (p *Player) TryMergeStackToExistingBagSlot(item *Item) (int16, *Item, bool) {
	if p == nil || p.Bag == nil || item == nil {
		return 0, nil, false
	}
	if item.Type == ItemTypeEquip || item.Slot != EquipSlotNone || config.IsCraftedFeatherTemplateID(item.TemplateID) || item.MaxStack == 1 {
		return 0, nil, false
	}

	addCount := item.Count
	if addCount <= 0 {
		addCount = 1
	}
	targetNormProto := config.NormalizeItemTemplateID(item.TemplateID)

	p.Bag.mu.Lock()
	defer p.Bag.mu.Unlock()

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}

	for slot := int16(1); slot <= capacity; slot++ {
		existing := p.Bag.Slots[slot]
		if existing == nil || existing.Type != item.Type || existing.Slot != EquipSlotNone || existing.IsBind != item.IsBind {
			continue
		}
		if config.NormalizeItemTemplateID(existing.TemplateID) != targetNormProto {
			continue
		}
		maxStack := existing.MaxStack
		if maxStack <= 0 {
			maxStack = 99
		}
		if existing.Count+addCount <= maxStack {
			existing.Count += addCount
			return slot, existing, true
		}
	}
	return 0, nil, false
}
