package player

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	"tw_wind/config"
	"tw_wind/lib/fabao"
	"tw_wind/lib/pet"
)

// Lock/Unlock/RLock/RUnlock 提供跨包安全的玩家读写锁访问
func (p *Player) Lock()    { p.mu.Lock() }
func (p *Player) Unlock()  { p.mu.Unlock() }
func (p *Player) RLock()   { p.mu.RLock() }
func (p *Player) RUnlock() { p.mu.RUnlock() }

// NeedsPersistenceFlush 返回角色是否包含待强制落盘的修复或迁移数据
func (p *Player) NeedsPersistenceFlush() bool {
	if p == nil {
		return false
	}
	return p.needsPersistenceFlush
}

// ClearPersistenceFlush 清除待强制落盘标记
func (p *Player) ClearPersistenceFlush() {
	if p == nil {
		return
	}
	p.needsPersistenceFlush = false
}

// Lock/Unlock/RLock/RUnlock 提供跨包安全的容器读写锁访问
func (inv *Inventory) Lock()    { inv.mu.Lock() }
func (inv *Inventory) Unlock()  { inv.mu.Unlock() }
func (inv *Inventory) RLock()   { inv.mu.RLock() }
func (inv *Inventory) RUnlock() { inv.mu.RUnlock() }

// ToInfo 转换宠物基础信息用于协议下发
func (p *Pet) ToInfo(ownerCharID int32) pet.Info {
	return p.toInfo(ownerCharID)
}

// ToAttrSummary 转换宠物属性面板摘要用于协议下发
func (p *Pet) ToAttrSummary(ownerCharID int32) pet.AttrSummary {
	return p.toAttrSummary(ownerCharID)
}

// ExpectedMaterialBagCapacity 返回角色当前扩容次数对应的材料背包容量
func (p *Player) ExpectedMaterialBagCapacity() int16 {
	return p.expectedMaterialBagCapacity()
}

// SyncFabaoFromTemplate 供跨包调用法宝模板元数据对齐
func (item *Item) SyncFabaoFromTemplate() bool {
	return item.syncFabaoFromTemplate()
}

// DefaultCharacterListAppearance 供跨包选角列表构建默认外观
func DefaultCharacterListAppearance(spriteID int32, gender int8) CharacterListAppearance {
	return defaultCharacterListAppearance(spriteID, gender)
}

// ResolvePlayerCharacterListAppearance 供跨包选角列表解析角色外观
func ResolvePlayerCharacterListAppearance(p *Player) CharacterListAppearance {
	return resolvePlayerCharacterListAppearance(p)
}

// ResolvePlayerWeaponAppearance 解析玩家主手武器外观
func ResolvePlayerWeaponAppearance(p *Player) (weaponClass int8, imageID int32, effectID int32) {
	return resolvePlayerWeaponAppearance(p)
}

// ResolvePlayerArmorAppearance 解析玩家防具外观
func ResolvePlayerArmorAppearance(p *Player) PlayerArmorAppearance {
	return resolvePlayerArmorAppearance(p)
}

// ResolveBattleSpriteID 解析战斗形象精灵 ID
func ResolveBattleSpriteID(spriteID int32, weaponClass, sectCode int8) int32 {
	return resolveBattleSpriteID(spriteID, weaponClass, sectCode)
}

// IsVisualEquipSlot 判断装备槽位是否影响地图外显
func IsVisualEquipSlot(slot EquipSlot) bool {
	return isVisualEquipSlot(slot)
}

// HasNewEquipSetActivated 判断穿戴装备前后是否激活了新的套装档位
func HasNewEquipSetActivated(before, after []config.EquipSetEntry) bool {
	return hasNewEquipSetActivated(before, after)
}

// IsStackableItem 判断物品是否允许堆叠
func IsStackableItem(item *Item) bool {
	return isStackableItem(item)
}

// EffectiveMaxStack 返回物品有效单格最大堆叠数
func EffectiveMaxStack(item *Item) int32 {
	return effectiveMaxStack(item)
}

// NormalizeStackTemplateID 返回用于堆叠判定的归一化模板 ID
func NormalizeStackTemplateID(templateID int32) int32 {
	return normalizeStackTemplateID(templateID)
}

// ApplyFabaoSectModifiers 在双方已祭出法宝技能的前提下附加法宝洗炼门派增伤与免伤特效
func ApplyFabaoSectModifiers(attacker *config.BattleStats, atkPlayer *Player, atkFabaoActive bool, defender *config.BattleStats, defPlayer *Player, defFabaoActive bool) {
	applyFabaoSectModifiers(attacker, atkPlayer, atkFabaoActive, defender, defPlayer, defFabaoActive)
}

// ApplyFabaoAttackPetModifiers 在攻方已祭出法宝技能的前提下附加对宠物增伤特效
func ApplyFabaoAttackPetModifiers(defender *config.BattleStats, atkPlayer *Player, atkFabaoActive bool) {
	applyFabaoAttackPetModifiers(defender, atkPlayer, atkFabaoActive)
}

// ApplyFabaoDefendPetModifiers 在守方已祭出法宝技能的前提下附加受宠物免伤特效
func ApplyFabaoDefendPetModifiers(defender *config.BattleStats, defPlayer *Player, defFabaoActive bool) {
	applyFabaoDefendPetModifiers(defender, defPlayer, defFabaoActive)
}

// ApplyFabaoRandomAttackModifiers 附加攻方法宝随机特效增伤（对人物/前排/后排）
func ApplyFabaoRandomAttackModifiers(defender *config.BattleStats, atkPlayer *Player, isMagical, targetIsPlayer, targetIsBackRow bool) {
	applyFabaoRandomAttackModifiers(defender, atkPlayer, isMagical, targetIsPlayer, targetIsBackRow)
}

// ApplyFabaoRandomDefendModifiers 附加守方法宝随机特效免伤（受人物/前排/后排攻击）
func ApplyFabaoRandomDefendModifiers(defender *config.BattleStats, defPlayer *Player, isMagical, attackerIsPlayer, attackerIsBackRow bool) {
	applyFabaoRandomDefendModifiers(defender, defPlayer, isMagical, attackerIsPlayer, attackerIsBackRow)
}

// ActivePetLocked 在已持锁上下文中获取当前出战宠物
func (p *Player) ActivePetLocked() *Pet {
	return p.activePetLocked()
}

// EffectiveSectCode 返回角色生效门派编码
func (p *Player) EffectiveSectCode() int8 {
	return p.effectiveSectCode()
}

// DefaultSpriteWeaponClass 根据模型 ID 推导默认武器类别
func DefaultSpriteWeaponClass(spriteID int32) int8 {
	return defaultSpriteWeaponClass(spriteID)
}

// ResolveWeaponVisualByItem 根据武器物品解析武器类别、外观与光效
func ResolveWeaponVisualByItem(item *Item, fallbackSect int8) (weaponClass int8, imageID int32, effectID int32) {
	return resolveWeaponVisualByItem(item, fallbackSect)
}

// NormalizeItemLegacyGems 规范化历史存档装备上的旧宝石记录
func NormalizeItemLegacyGems(item *Item) {
	normalizeItemLegacyGems(item)
}

// FormatItemDetailSnapshot 构造供查看者展示的物品原型与完整详情文本
func FormatItemDetailSnapshot(item *Item, viewerSect int8) (int32, string) {
	return formatItemDetailSnapshot(item, viewerSect)
}

// ResolveConsumableRestore 解析消耗品单次回复的血量与法力
func ResolveConsumableRestore(item *Item) (hpGain, mpGain int32) {
	return resolveConsumableRestore(item)
}

// IsEquipmentItem 判断物品是否为装备类型
func IsEquipmentItem(item *Item) bool {
	return isEquipmentItem(item)
}

// EffectiveEquipQuality 返回装备的有效品质等级
func EffectiveEquipQuality(item *Item) int8 {
	return effectiveEquipQuality(item)
}

// ClampStorageExpandCount 裁剪仓库扩容次数至合法范围
func ClampStorageExpandCount(expandCount int8) int8 {
	return clampStorageExpandCount(expandCount)
}

// DefaultSynthMaxStack 材料合成默认单格堆叠上限
const DefaultSynthMaxStack = defaultSynthMaxStack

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
	return formatItemFallbackForViewer(item, viewerSect)
}

func formatItemFallbackForViewer(item *Item, viewerSect int8) string {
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
		if config.IsMedusaEggID(item.TemplateID) {
			return config.FormatMedusaEggDetailDescription(item.Count)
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
	if item.EnhanceLevel > 0 {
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

func isEquipmentItem(item *Item) bool {
	return item != nil && (item.Type == ItemTypeEquip || item.Slot != EquipSlotNone)
}

func effectiveEquipQuality(item *Item) int8 {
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
	if !isEquipmentItem(item) {
		return false
	}
	if effectiveEquipQuality(item) >= config.QualityImmortal {
		return false
	}
	return ResolveItemBasePrice(item) > 0
}

// ResolveItemBasePrice 计算物品在客户端 OpCode 1008 中展示的基准价格
func ResolveItemBasePrice(item *Item) int32 {
	if item == nil {
		return 0
	}
	if isEquipmentItem(item) {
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
		switch effectiveEquipQuality(item) {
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
	if config.IsMedusaEggID(item.TemplateID) {
		return config.MedusaEggPriceCrystal * 100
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

	isEquip := isEquipmentItem(item)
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

func clampStorageExpandCount(expandCount int8) int8 {
	if expandCount < 0 {
		return 0
	}
	if expandCount > MaxStorageExpandCount {
		return MaxStorageExpandCount
	}
	return expandCount
}

func storageCapacityForExpandCount(expandCount int8) int16 {
	return StorageSlotsPerRow * (DefaultStorageRows + int16(clampStorageExpandCount(expandCount)))
}

// ExpectedStorageCapacity 返回角色当前扩容次数对应的仓库容量
func (p *Player) ExpectedStorageCapacity() int16 {
	if p == nil {
		return DefaultStorageCapacity
	}
	return storageCapacityForExpandCount(p.StorageExpandCount)
}

// EnsureStorage 初始化随身仓库并按扩容次数与已有槽位对齐容量
func (p *Player) EnsureStorage() *Inventory {
	if p == nil {
		return nil
	}
	if p.Storage == nil {
		p.Storage = NewInventory("随身仓库", p.ExpectedStorageCapacity())
	}
	p.Storage.mu.Lock()
	if p.Storage.Slots == nil {
		p.Storage.Slots = make(map[int16]*Item)
	}
	var maxSlot int16
	for slot, it := range p.Storage.Slots {
		if it != nil && slot > maxSlot {
			maxSlot = slot
		}
	}
	expandCount := clampStorageExpandCount(p.StorageExpandCount)
	for maxSlot > storageCapacityForExpandCount(expandCount) && expandCount < MaxStorageExpandCount {
		expandCount++
	}
	p.StorageExpandCount = expandCount
	p.Storage.Capacity = storageCapacityForExpandCount(expandCount)
	p.Storage.mu.Unlock()
	return p.Storage
}

func isMaterialBagItem(item *Item) bool {
	return item != nil && item.Type != ItemTypeEquip && item.Slot == EquipSlotNone && config.IsMaterialTemplateID(item.TemplateID)
}

func findLowestFreeSlot(inv *Inventory, capacity int16) (int16, bool) {
	if inv == nil || capacity <= 0 {
		return 0, false
	}
	for slot := int16(1); slot <= capacity; slot++ {
		if it, ok := inv.Slots[slot]; !ok || it == nil {
			return slot, true
		}
	}
	return 0, false
}

func findItemInInventoryLocked(inv *Inventory, instanceID int64) (*Item, int16, bool) {
	if inv == nil || instanceID <= 0 {
		return nil, 0, false
	}
	for slot, it := range inv.Slots {
		if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
			return it, slot, true
		}
	}
	return nil, 0, false
}

func mergeOrPlaceIntoInventoryLocked(dstInv *Inventory, dstCap int16, gridOffset int16, dstName string, item *Item) (synced []ConsumableSlotSync, primarySlot int16, err error) {
	if dstInv == nil || item == nil {
		return nil, 0, fmt.Errorf("%s尚未就绪", dstName)
	}
	if dstInv.Slots == nil {
		dstInv.Slots = make(map[int16]*Item)
	}
	capacity := dstInv.Capacity
	if capacity <= 0 {
		capacity = dstCap
	}

	if isStackableItem(item) {
		if item.Count <= 0 {
			item.Count = 1
		}
		maxStack := effectiveMaxStack(item)
		normID := normalizeStackTemplateID(item.TemplateID)

		var partialSlots []int16
		var partialRoom int64
		for slot := int16(1); slot <= capacity; slot++ {
			existing := dstInv.Slots[slot]
			if existing == nil || !isStackableItem(existing) || existing.IsBind != item.IsBind {
				continue
			}
			if normalizeStackTemplateID(existing.TemplateID) != normID {
				continue
			}
			exMax := effectiveMaxStack(existing)
			if existing.Count < exMax {
				partialSlots = append(partialSlots, slot)
				partialRoom += int64(exMax - existing.Count)
			}
		}

		freeSlot, hasFree := findLowestFreeSlot(dstInv, capacity)
		if partialRoom < int64(item.Count) && !hasFree {
			return nil, 0, fmt.Errorf("%s空间已满，无法容纳更多物品", dstName)
		}

		remain := item.Count
		for _, slot := range partialSlots {
			if remain <= 0 {
				break
			}
			existing := dstInv.Slots[slot]
			exMax := effectiveMaxStack(existing)
			existing.MaxStack = exMax
			add := exMax - existing.Count
			if add > remain {
				add = remain
			}
			existing.Count += add
			remain -= add
			if primarySlot == 0 {
				primarySlot = slot
			}
			synced = append(synced, ConsumableSlotSync{
				Item:     existing,
				GridSlot: gridOffset + slot - 1,
			})
		}

		if remain > 0 {
			item.Count = remain
			item.MaxStack = maxStack
			dstInv.Slots[freeSlot] = item
			if primarySlot == 0 {
				primarySlot = freeSlot
			}
			synced = append(synced, ConsumableSlotSync{
				Item:     item,
				GridSlot: gridOffset + freeSlot - 1,
			})
		}
		return synced, primarySlot, nil
	}

	freeSlot, hasFree := findLowestFreeSlot(dstInv, capacity)
	if !hasFree {
		return nil, 0, fmt.Errorf("%s空间已满，无法容纳更多物品", dstName)
	}
	dstInv.Slots[freeSlot] = item
	return []ConsumableSlotSync{{Item: item, GridSlot: gridOffset + freeSlot - 1}}, freeSlot, nil
}

// DepositItemToStorageWithSync 将背包或材料背包物品存入仓库（同类可堆叠自动合并）
func (p *Player) DepositItemToStorageWithSync(instanceID int64) (item *Item, synced []ConsumableSlotSync, storageSlot int16, fromMaterialBag bool, oldBagSlot int16, err error) {
	if p == nil || instanceID <= 0 {
		return nil, nil, 0, false, 0, fmt.Errorf("未找到要存入的物品")
	}

	var srcInv *Inventory
	if p.Bag != nil {
		p.Bag.mu.Lock()
		if it, slot, ok := findItemInInventoryLocked(p.Bag, instanceID); ok {
			item = it
			oldBagSlot = slot
			srcInv = p.Bag
		} else {
			p.Bag.mu.Unlock()
		}
	}
	if srcInv == nil && p.MaterialBag != nil {
		p.MaterialBag.mu.Lock()
		if it, slot, ok := findItemInInventoryLocked(p.MaterialBag, instanceID); ok {
			item = it
			oldBagSlot = slot
			fromMaterialBag = true
			srcInv = p.MaterialBag
		} else {
			p.MaterialBag.mu.Unlock()
		}
	}
	if srcInv == nil || item == nil {
		return nil, nil, 0, false, 0, fmt.Errorf("背包中未找到该物品")
	}
	defer srcInv.mu.Unlock()

	storage := p.EnsureStorage()
	storage.mu.Lock()
	defer storage.mu.Unlock()

	synced, storageSlot, err = mergeOrPlaceIntoInventoryLocked(storage, storage.Capacity, 0, "仓库", item)
	if err != nil {
		return item, nil, 0, fromMaterialBag, oldBagSlot, fmt.Errorf("仓库空间已满，无法存放")
	}

	delete(srcInv.Slots, oldBagSlot)
	return item, synced, storageSlot, fromMaterialBag, oldBagSlot, nil
}

// DepositItemToStorage 将背包或材料背包物品存入仓库
func (p *Player) DepositItemToStorage(instanceID int64) (item *Item, storageSlot int16, fromMaterialBag bool, oldBagSlot int16, err error) {
	item, _, storageSlot, fromMaterialBag, oldBagSlot, err = p.DepositItemToStorageWithSync(instanceID)
	return item, storageSlot, fromMaterialBag, oldBagSlot, err
}

// WithdrawItemFromStorageWithSync 从仓库取出物品放回背包或材料背包（同类可堆叠自动合并）
func (p *Player) WithdrawItemFromStorageWithSync(instanceID int64) (item *Item, synced []ConsumableSlotSync, toMaterialBag bool, bagSlot int16, oldStorageSlot int16, err error) {
	if p == nil || instanceID <= 0 {
		return nil, nil, false, 0, 0, fmt.Errorf("未找到要提取的物品")
	}

	storage := p.EnsureStorage()
	storage.mu.Lock()
	defer storage.mu.Unlock()

	it, slot, ok := findItemInInventoryLocked(storage, instanceID)
	if !ok || it == nil {
		return nil, nil, false, 0, 0, fmt.Errorf("仓库中未找到该物品")
	}
	item = it
	oldStorageSlot = slot

	var dstInv *Inventory
	var dstCap int16
	var gridOffset int16
	var bagName string
	if isMaterialBagItem(item) {
		toMaterialBag = true
		dstInv = p.EnsureMaterialBag()
		dstCap = p.expectedMaterialBagCapacity()
		gridOffset = MaterialBagGridSlotOffset
		bagName = "材料背包"
	} else {
		dstInv = p.Bag
		bagName = "随身背包"
		if dstInv != nil {
			dstCap = dstInv.Capacity
			if dstCap <= 0 {
				dstCap = DefaultBagCapacity
			}
		}
	}
	if dstInv == nil {
		return item, nil, toMaterialBag, 0, oldStorageSlot, fmt.Errorf("目标背包未就绪，无法提取")
	}

	dstInv.mu.Lock()
	defer dstInv.mu.Unlock()

	synced, bagSlot, err = mergeOrPlaceIntoInventoryLocked(dstInv, dstCap, gridOffset, bagName, item)
	if err != nil {
		return item, nil, toMaterialBag, 0, oldStorageSlot, fmt.Errorf("%s空间不足，无法提取", bagName)
	}

	delete(storage.Slots, oldStorageSlot)
	return item, synced, toMaterialBag, bagSlot, oldStorageSlot, nil
}

// WithdrawItemFromStorage 从仓库取出物品放回背包或材料背包
func (p *Player) WithdrawItemFromStorage(instanceID int64) (item *Item, toMaterialBag bool, bagSlot int16, oldStorageSlot int16, err error) {
	item, _, toMaterialBag, bagSlot, oldStorageSlot, err = p.WithdrawItemFromStorageWithSync(instanceID)
	return item, toMaterialBag, bagSlot, oldStorageSlot, err
}

// DepositSilverToStorage 存入银两到仓库
func (p *Player) DepositSilverToStorage(amount int64) error {
	if p == nil {
		return fmt.Errorf("角色尚未就绪")
	}
	if amount <= 0 {
		return fmt.Errorf("请输入大于 0 的银两数量")
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.Wealth.SilverCoins < amount {
		return fmt.Errorf("背包银两不足，当前仅有 %d 银两", p.Wealth.SilverCoins)
	}
	p.Wealth.SilverCoins -= amount
	p.Wealth.StorageSilver += amount
	return nil
}

// WithdrawSilverFromStorage 从仓库取出银两
func (p *Player) WithdrawSilverFromStorage(amount int64) error {
	if p == nil {
		return fmt.Errorf("角色尚未就绪")
	}
	if amount <= 0 {
		return fmt.Errorf("请输入大于 0 的银两数量")
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.Wealth.StorageSilver < amount {
		return fmt.Errorf("仓库银两不足，当前仅有 %d 银两", p.Wealth.StorageSilver)
	}
	p.Wealth.StorageSilver -= amount
	p.Wealth.SilverCoins += amount
	return nil
}

// ExpandStorage 扣仙晶扩容仓库
func (p *Player) ExpandStorage() (cost int32, newCapacity int16, err error) {
	if p == nil {
		return 0, 0, fmt.Errorf("角色尚未就绪")
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	expandCount := clampStorageExpandCount(p.StorageExpandCount)
	if expandCount >= MaxStorageExpandCount {
		return 0, storageCapacityForExpandCount(expandCount), fmt.Errorf("你的仓库扩容已经到达上限")
	}

	cost = warehouseExpandCrystalCosts[expandCount]
	if p.Wealth.ImmortalCrystals < cost {
		return cost, storageCapacityForExpandCount(expandCount), fmt.Errorf("仙晶不足，本次扩容需要 %d 仙晶，当前仅有 %d 仙晶", cost, p.Wealth.ImmortalCrystals)
	}

	p.Wealth.ImmortalCrystals -= cost
	p.StorageExpandCount = expandCount + 1
	newCapacity = storageCapacityForExpandCount(p.StorageExpandCount)
	if p.Storage == nil {
		p.Storage = NewInventory("随身仓库", newCapacity)
	} else {
		p.Storage.mu.Lock()
		if p.Storage.Slots == nil {
			p.Storage.Slots = make(map[int16]*Item)
		}
		p.Storage.Capacity = newCapacity
		p.Storage.mu.Unlock()
	}
	return cost, newCapacity, nil
}

// OrganizeStorageWithResult 整理仓库物品，合并同类堆叠并靠后排列
func (p *Player) OrganizeStorageWithResult() OrganizeInventoryResult {
	if p == nil {
		return OrganizeInventoryResult{}
	}
	return organizeInventoryToEndWithMerge(p.EnsureStorage(), p.ExpectedStorageCapacity(), 0)
}

// OrganizeStorage 整理仓库物品并靠后排列
func (p *Player) OrganizeStorage() []ConsumableSlotSync {
	return p.OrganizeStorageWithResult().Synced
}

func containsCharID(list []int32, charID int32) bool {
	for _, id := range list {
		if id == charID {
			return true
		}
	}
	return false
}

// HasFriend 判断角色是否已将目标加入正式好友列表
func (p *Player) HasFriend(charID int32) bool {
	if p == nil || charID <= 0 {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return containsCharID(p.Social.Friends, charID)
}

// HasBlocked 判断角色是否已将目标加入黑名单
func (p *Player) HasBlocked(charID int32) bool {
	if p == nil || charID <= 0 {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return containsCharID(p.Social.Blacklist, charID)
}

// GetFriendIntimacy 读取与指定好友的好友度
func (p *Player) GetFriendIntimacy(charID int32) int32 {
	if p == nil || charID <= 0 {
		return 0
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.Social.FriendIntimacy == nil {
		return 0
	}
	return p.Social.FriendIntimacy[charID]
}

// AddFriendEntry 添加正式好友并清理同 ID 的黑名单占位
func (p *Player) AddFriendEntry(charID int32) bool {
	if p == nil || charID <= 0 || charID == p.CharID {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if containsCharID(p.Social.Friends, charID) {
		return false
	}
	p.Social.Friends = append(p.Social.Friends, charID)
	if p.Social.FriendIntimacy == nil {
		p.Social.FriendIntimacy = make(map[int32]int32)
	}
	if _, ok := p.Social.FriendIntimacy[charID]; !ok {
		p.Social.FriendIntimacy[charID] = 0
	}
	return true
}

// RemoveFriendEntry 从正式好友列表移除目标并清除好友度记录
func (p *Player) RemoveFriendEntry(charID int32) bool {
	if p == nil || charID <= 0 {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !containsCharID(p.Social.Friends, charID) {
		return false
	}
	filtered := make([]int32, 0, len(p.Social.Friends))
	for _, id := range p.Social.Friends {
		if id != charID {
			filtered = append(filtered, id)
		}
	}
	p.Social.Friends = filtered
	if p.Social.FriendIntimacy != nil {
		delete(p.Social.FriendIntimacy, charID)
	}
	return true
}

// AddBlacklistEntry 将目标加入黑名单，若已存在则返回 false
func (p *Player) AddBlacklistEntry(charID int32) bool {
	if p == nil || charID <= 0 || charID == p.CharID {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if containsCharID(p.Social.Blacklist, charID) {
		return false
	}
	p.Social.Blacklist = append(p.Social.Blacklist, charID)
	return true
}

// RemoveBlacklistEntry 将目标移出黑名单
func (p *Player) RemoveBlacklistEntry(charID int32) bool {
	if p == nil || charID <= 0 {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !containsCharID(p.Social.Blacklist, charID) {
		return false
	}
	filtered := make([]int32, 0, len(p.Social.Blacklist))
	for _, id := range p.Social.Blacklist {
		if id != charID {
			filtered = append(filtered, id)
		}
	}
	p.Social.Blacklist = filtered
	return true
}

// AddFriendIntimacy 增加与正式好友的好友度，结果裁剪在 MaxFriendIntimacy 内
func (p *Player) AddFriendIntimacy(charID int32, delta int32) (int32, bool) {
	if p == nil || charID <= 0 || delta <= 0 {
		return 0, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !containsCharID(p.Social.Friends, charID) {
		return 0, false
	}
	if p.Social.FriendIntimacy == nil {
		p.Social.FriendIntimacy = make(map[int32]int32)
	}
	cur := p.Social.FriendIntimacy[charID]
	next := cur + delta
	if next > MaxFriendIntimacy {
		next = MaxFriendIntimacy
	}
	p.Social.FriendIntimacy[charID] = next
	return next, next != cur
}

// CountBronzeByTier 统计材料背包中指定等阶（1~6）青铜的总数量（含绑定与非绑定）
func (p *Player) CountBronzeByTier(tier int8) int32 {
	if p == nil {
		return 0
	}
	bronzeTpl, ok := config.GetBronzeTemplateByTier(tier)
	if !ok || bronzeTpl == nil {
		return 0
	}
	return p.CountSynthMaterials(bronzeTpl.TemplateID, true, false) +
		p.CountSynthMaterials(bronzeTpl.TemplateID, true, true)
}

// FindMaterialBagItem 按实例 ID 在材料背包中查找材料物品
func (p *Player) FindMaterialBagItem(instanceID int64) (*Item, int16, bool) {
	if p == nil || p.MaterialBag == nil || instanceID <= 0 {
		return nil, 0, false
	}
	p.MaterialBag.mu.RLock()
	defer p.MaterialBag.mu.RUnlock()
	for slot, it := range p.MaterialBag.Slots {
		if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
			return it, slot, true
		}
	}
	return nil, 0, false
}

// FindFirstBronzeStackByTier 返回材料背包中指定等阶青铜的首个堆叠实例
func (p *Player) FindFirstBronzeStackByTier(tier int8) (*Item, bool) {
	if p == nil || p.MaterialBag == nil {
		return nil, false
	}
	bronzeTpl, ok := config.GetBronzeTemplateByTier(tier)
	if !ok || bronzeTpl == nil {
		return nil, false
	}
	p.MaterialBag.mu.RLock()
	defer p.MaterialBag.mu.RUnlock()

	var bestSlot int16
	var bestItem *Item
	for slot, it := range p.MaterialBag.Slots {
		if it == nil || it.Count <= 0 || it.TemplateID != bronzeTpl.TemplateID {
			continue
		}
		if bestItem == nil || (!it.IsBind && bestItem.IsBind) || (it.IsBind == bestItem.IsBind && slot < bestSlot) {
			bestSlot = slot
			bestItem = it
		}
	}
	return bestItem, bestItem != nil
}

// ConsumeBronzeByTier 从材料背包扣减指定等阶青铜，优先消耗非绑定青铜再消耗绑定青铜
func (p *Player) ConsumeBronzeByTier(tier int8, count int32) (removedIDs []int64, updated []ConsumableSlotSync, usedBind bool, err error) {
	if p == nil {
		return nil, nil, false, fmt.Errorf("角色尚未就绪")
	}
	if count <= 0 {
		return nil, nil, false, fmt.Errorf("消耗数量必须大于 0")
	}
	bronzeTpl, ok := config.GetBronzeTemplateByTier(tier)
	if !ok || bronzeTpl == nil {
		return nil, nil, false, fmt.Errorf("无效的青铜等阶")
	}

	matBag := p.EnsureMaterialBag()
	matBag.mu.Lock()
	defer matBag.mu.Unlock()

	type slotItem struct {
		slot int16
		item *Item
	}
	var unboundSlots []slotItem
	var boundSlots []slotItem
	var totalAvail int64

	for slot, it := range matBag.Slots {
		if it == nil || it.Count <= 0 || it.TemplateID != bronzeTpl.TemplateID {
			continue
		}
		totalAvail += int64(it.Count)
		if it.IsBind {
			boundSlots = append(boundSlots, slotItem{slot: slot, item: it})
		} else {
			unboundSlots = append(unboundSlots, slotItem{slot: slot, item: it})
		}
	}

	if totalAvail < int64(count) {
		return nil, nil, false, fmt.Errorf("锻造材料不足！需要 %d 个%s（当前仅有 %d 个）", count, bronzeTpl.Name, totalAvail)
	}

	sort.Slice(unboundSlots, func(i, j int) bool { return unboundSlots[i].slot < unboundSlots[j].slot })
	sort.Slice(boundSlots, func(i, j int) bool { return boundSlots[i].slot < boundSlots[j].slot })

	ordered := make([]slotItem, 0, len(unboundSlots)+len(boundSlots))
	ordered = append(ordered, unboundSlots...)
	ordered = append(ordered, boundSlots...)

	remain := count
	for _, entry := range ordered {
		if remain <= 0 {
			break
		}
		it := entry.item
		if it == nil || it.Count <= 0 {
			continue
		}
		take := it.Count
		if take > remain {
			take = remain
		}
		if it.IsBind {
			usedBind = true
		}
		it.Count -= take
		remain -= take
		if it.Count > 0 {
			updated = append(updated, ConsumableSlotSync{
				Item:     it,
				GridSlot: MaterialBagGridSlotOffset + entry.slot - 1,
			})
		} else {
			delete(matBag.Slots, entry.slot)
			removedIDs = append(removedIDs, it.InstanceID)
		}
	}

	return removedIDs, updated, usedBind, nil
}

// CraftEquipmentWithBronze 消耗指定等阶青铜锻造目标装备并放入随身背包
func (p *Player) CraftEquipmentWithBronze(templateID int32, bronzeTier int8) (crafted *Item, bagGridSlot int16, removedMatIDs []int64, updatedMats []ConsumableSlotSync, err error) {
	return p.CraftEquipmentWithBronzeRand(templateID, bronzeTier, nil)
}

// CraftEquipmentWithBronzeRand 使用指定随机源消耗青铜锻造目标装备，生成品质、资质、随机五维与制造者铭刻
func (p *Player) CraftEquipmentWithBronzeRand(templateID int32, bronzeTier int8, r *rand.Rand) (crafted *Item, bagGridSlot int16, removedMatIDs []int64, updatedMats []ConsumableSlotSync, err error) {
	if p == nil || p.Bag == nil {
		return nil, 0, nil, nil, fmt.Errorf("角色背包系统未就绪")
	}
	bronzeTpl, okBronze := config.GetBronzeTemplateByTier(bronzeTier)
	if !okBronze || bronzeTpl == nil {
		return nil, 0, nil, nil, fmt.Errorf("请放入有效的青铜材料")
	}

	tpl, okTpl := config.GetEquipmentTemplate(templateID)
	if !okTpl || tpl == nil || !config.IsCraftableEquipmentTemplate(tpl) {
		return nil, 0, nil, nil, fmt.Errorf("未找到可锻造的装备配方")
	}

	if canFit, _, _, _ := p.CheckBagCapacityForPurchase(tpl.TemplateID, true, 1); !canFit {
		return nil, 0, nil, nil, fmt.Errorf("随身背包已满，请先清理空位后再锻造装备")
	}

	needCount := config.BronzeCostForLevel(tpl.RequiredLevel)
	var usedBind bool
	removedMatIDs, updatedMats, usedBind, err = p.ConsumeBronzeByTier(bronzeTier, needCount)
	if err != nil {
		return nil, 0, nil, nil, err
	}

	quality := config.RollBronzeCraftQualityWithRand(bronzeTier, r)
	bonus := config.RollBronzeCraftBonusPointsWithRand(tpl.RequiredLevel, r)
	var specialEffects []int32
	guaranteedQual := ""
	if bronzeTier >= config.BronzeMaxTier {
		if tpl.CanAppraise() {
			guaranteedQual = config.QualTierPerfect
		}
	} else {
		var randFloat func() float64
		if r != nil {
			randFloat = r.Float64
		}
		specialEffects = config.RollEquipSpecialEffectsWithRand(tpl, randFloat)
	}

	dur := tpl.MaxDurability
	if dur <= 0 {
		dur = 160
	}
	crafted = &Item{
		InstanceID:         NextItemInstanceID(),
		TemplateID:         tpl.TemplateID,
		Name:               tpl.Name,
		Type:               ItemTypeEquip,
		Slot:               EquipSlot(tpl.Slot),
		RequiredLevel:      tpl.RequiredLevel,
		RequiredSect:       config.ParseSectCode(tpl.RequiredSect),
		Quality:            quality,
		Count:              1,
		MaxStack:           1,
		IsBind:             usedBind,
		Durability:         dur,
		MaxDurability:      dur,
		IsIdentified:       false,
		GuaranteedQualTier: guaranteedQual,
		BonusPoints: StatPoints{
			Strength:  bonus.Strength,
			Defense:   bonus.Defense,
			Vitality:  bonus.Vitality,
			Intellect: bonus.Intellect,
			Agility:   bonus.Agility,
		},
		SpecialEffects: specialEffects,
		CreatorName:    p.Name,
	}
	crafted.applyComputedBaseStats(tpl, quality)
	crafted.CalculateScore()

	bagSlot, addErr := p.AddBagItem(crafted)
	if addErr != nil {
		_, _ = p.AddMaterialStack(bronzeTpl.TemplateID, bronzeTpl.Name, needCount, usedBind)
		return nil, 0, nil, nil, addErr
	}
	return crafted, bagSlot - 1, removedMatIDs, updatedMats, nil
}

// AccrueOfflineMinutes 在角色登录时按距上次存档的间隔累计离线补偿时长（幂等防重算）
func (p *Player) AccrueOfflineMinutes(now time.Time) int32 {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.LastSaveTime <= 0 {
		return 0
	}
	nowUnix := now.Unix()
	lastSaveSec := p.LastSaveTime / 1000
	if lastSaveSec <= 0 || lastSaveSec <= p.VipPrivilege.LastOfflineCalcAt {
		return 0
	}
	elapsedMin64 := (now.UnixMilli() - p.LastSaveTime) / 60000
	if elapsedMin64 < int64(vipOfflineMinMinutes) {
		return 0
	}
	if elapsedMin64 > int64(vipOfflineMaxMinutes) {
		elapsedMin64 = int64(vipOfflineMaxMinutes)
	}
	prev := p.VipPrivilege.OfflinePendingMinutes
	next := prev + int32(elapsedMin64)
	if next > vipOfflineMaxMinutes {
		next = vipOfflineMaxMinutes
	}
	p.VipPrivilege.OfflinePendingMinutes = next
	p.VipPrivilege.LastOfflineCalcAt = nowUnix
	return next - prev
}

// SyncVipTrumpetDay 在跨日时重置角色免费 VIP 传音已用次数
func (p *Player) SyncVipTrumpetDay(today string) {
	if p.VipPrivilege.TrumpetDate != today {
		p.VipPrivilege.TrumpetDate = today
		p.VipPrivilege.TrumpetUsed = 0
	}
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
