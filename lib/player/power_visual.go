package player

import (
	"strings"

	"tw_wind/config"
	"tw_wind/lib/skill"
)

const (
	// EquipEffectNiZhuanReduce 逆转特效触发的低血减伤比例
	EquipEffectNiZhuanReduce = 0.30
	// EquipEffectFaNuCritBonus 法怒特效提供的法术暴击伤害加成
	EquipEffectFaNuCritBonus = 0.30
	// EquipEffectShenNongHeal 神农特效提供的回血回蓝与治疗加成
	EquipEffectShenNongHeal = 0.30

	battleNiZhuanDamageReduce = EquipEffectNiZhuanReduce
	battleFaNuCritDamageBonus = EquipEffectFaNuCritBonus
	battleShenNongHealBonus   = EquipEffectShenNongHeal
)

// BattleEquipEffects 角色当前已穿戴装备汇总出的战斗与回复特效标记
type BattleEquipEffects struct {
	HasShenYou  bool
	HasNiZhuan  bool
	HasBiZhong  bool
	HasFaNu     bool
	HasMiZong   bool
	HasFenNu    bool
	HasShenNong bool
}

// MagicCritDamageBonus 返回法怒特效提供的法暴伤害倍率加成
func (fx BattleEquipEffects) MagicCritDamageBonus() float64 {
	if fx.HasFaNu {
		return EquipEffectFaNuCritBonus
	}
	return 0
}

// LowHPDamageReduce 返回逆转特效提供的低血量免伤比例
func (fx BattleEquipEffects) LowHPDamageReduce() float64 {
	if fx.HasNiZhuan {
		return EquipEffectNiZhuanReduce
	}
	return 0
}

// HealBonusRate 返回神农特效提供的回血/治疗加成比例
func (fx BattleEquipEffects) HealBonusRate() float64 {
	if fx.HasShenNong {
		return EquipEffectShenNongHeal
	}
	return 0
}

// CollectPlayerEquipEffects 汇总角色已穿戴装备上的战斗与回复类特效
func CollectPlayerEquipEffects(p *Player) BattleEquipEffects {
	return collectPlayerEquipEffects(p)
}

func collectPlayerEquipEffects(p *Player) BattleEquipEffects {
	var fx BattleEquipEffects
	if p == nil || p.Equipment == nil {
		return fx
	}
	p.Equipment.mu.RLock()
	defer p.Equipment.mu.RUnlock()

	for _, it := range p.Equipment.Slots {
		if it == nil || len(it.SpecialEffects) == 0 {
			continue
		}
		if config.HasEquipSpecialEffect(it.SpecialEffects, config.EquipEffectShenYou) {
			fx.HasShenYou = true
		}
		if config.HasEquipSpecialEffect(it.SpecialEffects, config.EquipEffectNiZhuan) {
			fx.HasNiZhuan = true
		}
		if config.HasEquipSpecialEffect(it.SpecialEffects, config.EquipEffectBiZhong) {
			fx.HasBiZhong = true
		}
		if config.HasEquipSpecialEffect(it.SpecialEffects, config.EquipEffectFaNu) {
			fx.HasFaNu = true
		}
		if config.HasEquipSpecialEffect(it.SpecialEffects, config.EquipEffectMiZong) {
			fx.HasMiZong = true
		}
		if config.HasEquipSpecialEffect(it.SpecialEffects, config.EquipEffectFenNu) {
			fx.HasFenNu = true
		}
		if config.HasEquipSpecialEffect(it.SpecialEffects, config.EquipEffectShenNong) {
			fx.HasShenNong = true
		}
	}
	return fx
}

// ResolveWingVisualByItem 按羽翼等级、羽翼类型与品质解析客户端翅膀动画图层
func ResolveWingVisualByItem(item *Item) (mainID, mirrorID, accentID int32) {
	return resolveWingVisualByItem(item)
}

func resolveWingVisualByItem(item *Item) (mainID, mirrorID, accentID int32) {
	if item == nil {
		return 0, 0, 0
	}

	wingLevel := item.RequiredLevel
	name := item.Name
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		if tpl.RequiredLevel > 0 {
			wingLevel = tpl.RequiredLevel
		}
		if tpl.Name != "" {
			name = tpl.Name
		}
	}

	suffix := item.TemplateID % 100
	isIceWing := suffix == 2 || suffix == 4 || strings.Contains(name, "寒灵") || strings.Contains(name, "寒冰") || strings.Contains(name, "影彩")
	isLuoxiang := suffix == 1 || strings.Contains(name, "凰焰") || strings.Contains(name, "罗象")
	isYaobeng := suffix == 0 || strings.Contains(name, "冥血") || strings.Contains(name, "曜崩")

	immortalAccent := int32(9020000)
	switch {
	case isIceWing:
		immortalAccent = 9100000
	case isLuoxiang:
		immortalAccent = 9060000
	case isYaobeng:
		immortalAccent = 9080000
	}

	baseID := int32(9010000)
	dualLayer := false

	switch {
	case wingLevel < 59:
		baseID = 9010000
		dualLayer = false
	case wingLevel < 79:
		baseID = 9010000
		dualLayer = true
	default:
		dualLayer = wingLevel >= 100
		switch {
		case isIceWing:
			if item.Quality >= config.QualityImmortal {
				baseID = 9090000
			} else {
				baseID = 9030000
			}
		case isLuoxiang:
			baseID = 9050000
		case isYaobeng:
			baseID = 9070000
		}
	}

	if dualLayer {
		mirrorID = baseID
	}
	if item.Quality >= config.QualityImmortal {
		accentID = immortalAccent
	} else if item.Quality == config.QualityExquisite {
		if isIceWing && wingLevel >= 79 {
			accentID = 9040000
		} else {
			accentID = 9020000
		}
	}
	return baseID, mirrorID, accentID
}

// ResolvePlayerWingAppearance 解析玩家当前已穿戴羽翼的三层外显 ID
func ResolvePlayerWingAppearance(p *Player) (equipped bool, mainID, mirrorID, accentID int32) {
	return resolvePlayerWingAppearance(p)
}

func resolvePlayerWingAppearance(p *Player) (equipped bool, mainID, mirrorID, accentID int32) {
	if p == nil || p.Equipment == nil {
		return false, 0, 0, 0
	}
	p.Equipment.mu.RLock()
	wingItem := p.Equipment.Slots[int16(EquipSlotWing)]
	if wingItem == nil {
		p.Equipment.mu.RUnlock()
		return false, 0, 0, 0
	}
	mainID, mirrorID, accentID = resolveWingVisualByItem(wingItem)
	p.Equipment.mu.RUnlock()
	return true, mainID, mirrorID, accentID
}

// PlayerPowerBreakdown 角色基础实力、额外实力与总实力明细
type PlayerPowerBreakdown struct {
	BaseTotal             int
	LevelPower            int
	EquipQualityPower     int
	EquipSocketPower      int
	EquipSuperiorPower    int
	EquipEnhancePower     int
	EquipQualPower        int
	ExtraTotal            int
	PotentialPower        int
	CultivationPower      int
	EquipRefinePower      int
	EquipExtraAttrPower   int
	WingLevelPower        int
	MohunCountPower       int
	MohunQualityPower     int
	MohunLevelPower       int
	WuhunLevelPower       int
	TalismanQualityPower  int
	TalismanSocketPower   int
	TalismanSuperiorPower int
	TalismanEnhancePower  int
	GrandTotal            int
}

func clampEquipQualityPower(q int8) int {
	if q < 1 {
		return 1
	}
	if q > 5 {
		return 5
	}
	return int(q)
}

func equipQualityPower(q int8) int {
	switch q {
	case config.QualityImmortal:
		return 20
	case config.QualityExquisite:
		return 10
	case config.QualityFine:
		return 5
	case config.QualityGood:
		return 2
	default:
		return 0
	}
}

func equipQualificationPower(item *Item) int {
	if item == nil || !item.IsIdentified || len(item.Qualifications) == 0 {
		return 0
	}
	best := 0
	for _, q := range item.Qualifications {
		var pts int
		switch q.TierName {
		case config.QualTierPerfect:
			pts = 4
		case config.QualTierExcellent:
			pts = 3
		case config.QualTierGood:
			pts = 2
		case config.QualTierFine:
			pts = 1
		}
		if pts > best {
			best = pts
		}
	}
	return best
}

func itemEffectiveSocketCount(item *Item) int {
	if item == nil {
		return 0
	}
	sockets := int(item.SocketCount)
	if len(item.InlaidGems) > sockets {
		sockets = len(item.InlaidGems)
	}
	if sockets < 0 {
		return 0
	}
	return sockets
}

// EquipGemSuperiorPower 计算常规装备镶嵌宝石提供的优质实力（每 2 颗 5 分，向下取整）
func EquipGemSuperiorPower(gemCount int) int {
	if gemCount <= 0 {
		return 0
	}
	return gemCount * 5 / 2
}

// WingFeatherSuperiorPower 计算羽翼镶嵌成品精羽提供的优质实力（每根 5 分）
func WingFeatherSuperiorPower(item *Item) int {
	if item == nil {
		return 0
	}
	count := 0
	for _, gem := range item.InlaidGems {
		if config.IsCraftedFeatherTemplateID(gem.GemID) {
			count++
		}
	}
	return count * 5
}

// EquipAppendPower 计算单件装备或羽翼追加等级提供的实力
func EquipAppendPower(item *Item) int {
	if item == nil || item.AppendLevel <= 0 {
		return 0
	}
	if item.Slot == EquipSlotWing || item.IsWing() {
		return int(item.AppendLevel) * 4 / 3
	}
	return int(item.AppendLevel) * 5 / 2
}

// EquipBonusPointsSum 返回单件装备附加五维正点数总和
func EquipBonusPointsSum(item *Item) int {
	if item == nil {
		return 0
	}
	bp := item.GetTotalBonusPoints()
	sum := 0
	if bp.Strength > 0 {
		sum += int(bp.Strength)
	}
	if bp.Defense > 0 {
		sum += int(bp.Defense)
	}
	if bp.Vitality > 0 {
		sum += int(bp.Vitality)
	}
	if bp.Intellect > 0 {
		sum += int(bp.Intellect)
	}
	if bp.Agility > 0 {
		sum += int(bp.Agility)
	}
	return sum
}

// EquipExtraAttrItemPower 计算单件常规装备附加五维提供的实力（每 5 点 1 分，单件向下取整）
func EquipExtraAttrItemPower(item *Item) int {
	if item == nil || item.Slot == EquipSlotWing || item.IsWing() || (!item.IsCostume() && (item.Slot == EquipSlotTalisman || item.IsFabao())) {
		return 0
	}
	return EquipBonusPointsSum(item) / 5
}

// WingLevelInfoAndPower 返回当前生效的羽翼显示等级与羽翼等级实力（等级/6）
func WingLevelInfoAndPower(p *Player, equippedWing *Item) (displayLevel int, power int) {
	if equippedWing != nil && equippedWing.RequiredLevel > 0 {
		displayLevel = int(equippedWing.RequiredLevel)
	} else if p != nil && p.Wing != nil && p.Wing.Level > 0 {
		displayLevel = int(p.Wing.Level)
	} else if equippedWing != nil {
		displayLevel = config.WingTotalLayer(equippedWing.RequiredLevel, equippedWing.WingLayer)
	}
	if displayLevel < 0 {
		displayLevel = 0
	}
	return displayLevel, displayLevel / 6
}

// FabaoGemSuperiorPower 计算法宝镶嵌宝石提供的优质实力（每 2 颗 5 分，向下取整）
func FabaoGemSuperiorPower(gemCount int) int {
	if gemCount <= 0 {
		return 0
	}
	return gemCount * 5 / 2
}

// FabaoAppendPower 计算单件法宝追加等级提供的实力（等级/3，上限 30）
func FabaoAppendPower(appendLevel int16) int {
	if appendLevel <= 0 {
		return 0
	}
	pts := int(appendLevel) / 3
	if pts > 30 {
		return 30
	}
	return pts
}

// EquipQualityPower 返回装备品质对应的实力分数（仙品20/精品10/上品5/良品2/凡品0）
func EquipQualityPower(q int8) int {
	return equipQualityPower(q)
}

// EquipQualificationPower 返回装备资质对应的实力分数（完美4/极品3/优秀2/良好1/普通0）
func EquipQualificationPower(item *Item) int {
	return equipQualificationPower(item)
}

// ItemEffectiveSocketCount 返回装备或法宝的有效凹槽数量
func ItemEffectiveSocketCount(item *Item) int {
	return itemEffectiveSocketCount(item)
}

// FabaoQualityPower 返回法宝品质对应的实力分数（1..5）
func FabaoQualityPower(q int8) int {
	return clampEquipQualityPower(q)
}

// ComputeNormalCultivationPower 计算角色普通修炼总实力（含既有修炼字段及全部通修等级折算）
func ComputeNormalCultivationPower(p *Player) int {
	if p == nil {
		return 0
	}
	total := 0
	for _, lvl := range []int8{
		p.Cultivations.AttackLevel,
		p.Cultivations.DefenseLevel,
		p.Cultivations.MagDefLevel,
		p.Cultivations.SealResLevel,
	} {
		if lvl > 0 {
			total += int(lvl)
		}
	}
	if len(p.Skills.Skills) > 0 {
		seen := make(map[string]bool)
		for _, sk := range p.Skills.Skills {
			if sk == nil || sk.Level <= 0 || seen[sk.Name] {
				continue
			}
			if pts := skill.TongXiuPower(sk.Name, sk.Level); pts > 0 {
				seen[sk.Name] = true
				total += pts
			}
		}
	}
	return total
}

// ComputePlayerPowerBreakdown 计算角色基础实力、额外实力与总实力明细
func ComputePlayerPowerBreakdown(p *Player) PlayerPowerBreakdown {
	var pb PlayerPowerBreakdown
	if p == nil {
		return pb
	}

	if p.Level > 0 {
		pb.LevelPower = int(p.Level) * 2
	}
	if p.PotentialPoints > 0 {
		pb.PotentialPower = int(p.PotentialPoints) / 5
	}

	var equippedWingItem *Item
	seenFabaoIDs := make(map[int64]bool, FabaoEquipSlotCount+1)
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for slotKey, item := range p.Equipment.Slots {
			if item == nil {
				continue
			}
			slot := item.Slot
			if slot == EquipSlotNone {
				slot = EquipSlot(slotKey)
			}
			switch slot {
			case EquipSlotTalisman:
				if item.IsCostume() {
					pb.EquipExtraAttrPower += EquipExtraAttrItemPower(item)
					continue
				}
				if item.InstanceID > 0 {
					seenFabaoIDs[item.InstanceID] = true
				}
				pb.TalismanQualityPower += clampEquipQualityPower(item.Quality)
				pb.TalismanSocketPower += itemEffectiveSocketCount(item)
				pb.TalismanSuperiorPower += FabaoGemSuperiorPower(len(item.InlaidGems))
				appendLv := item.FabaoAppendLevel
				if appendLv <= 0 {
					appendLv = int16(item.AppendLevel)
				}
				pb.TalismanEnhancePower += FabaoAppendPower(appendLv)
			case EquipSlotWing:
				equippedWingItem = item
				pb.EquipQualityPower += equipQualityPower(item.Quality)
				pb.EquipSuperiorPower += WingFeatherSuperiorPower(item)
				pb.EquipEnhancePower += EquipAppendPower(item)
			default:
				pb.EquipQualityPower += equipQualityPower(item.Quality)
				pb.EquipSocketPower += itemEffectiveSocketCount(item)
				pb.EquipSuperiorPower += EquipGemSuperiorPower(len(item.InlaidGems))
				pb.EquipEnhancePower += EquipAppendPower(item)
				pb.EquipQualPower += equipQualificationPower(item)
				pb.EquipExtraAttrPower += EquipExtraAttrItemPower(item)
			}
		}
		p.Equipment.mu.RUnlock()
	}
	if p.Fabao != nil {
		for _, item := range p.Fabao.Slots {
			if item == nil {
				continue
			}
			if item.InstanceID > 0 && seenFabaoIDs[item.InstanceID] {
				continue
			}
			if item.InstanceID > 0 {
				seenFabaoIDs[item.InstanceID] = true
			}
			pb.TalismanQualityPower += clampEquipQualityPower(item.Quality)
			pb.TalismanSocketPower += itemEffectiveSocketCount(item)
			pb.TalismanSuperiorPower += FabaoGemSuperiorPower(len(item.InlaidGems))
			appendLv := item.FabaoAppendLevel
			if appendLv <= 0 {
				appendLv = int16(item.AppendLevel)
			}
			pb.TalismanEnhancePower += FabaoAppendPower(appendLv)
		}
	}

	pb.CultivationPower = ComputeNormalCultivationPower(p)

	_, pb.WingLevelPower = WingLevelInfoAndPower(p, equippedWingItem)

	if p.Mohun != nil {
		for _, orb := range p.Mohun.Equipped {
			if orb == nil {
				continue
			}
			pb.MohunCountPower++
			pb.MohunQualityPower += clampEquipQualityPower(orb.Quality)
			lvl := int(orb.Level)
			if lvl < 1 {
				lvl = 1
			}
			pb.MohunLevelPower += lvl
		}
	}

	if p.Soul != nil {
		for _, star := range p.Soul.SlotStars {
			if star > 0 {
				pb.WuhunLevelPower += int(star) / 2
			}
		}
	}

	pb.BaseTotal = pb.LevelPower + pb.EquipQualityPower + pb.EquipSocketPower +
		pb.EquipSuperiorPower + pb.EquipEnhancePower + pb.EquipQualPower
	pb.ExtraTotal = pb.PotentialPower + pb.CultivationPower + pb.EquipRefinePower +
		pb.EquipExtraAttrPower + pb.WingLevelPower + pb.MohunCountPower +
		pb.MohunQualityPower + pb.MohunLevelPower + pb.WuhunLevelPower +
		pb.TalismanQualityPower + pb.TalismanSocketPower +
		pb.TalismanSuperiorPower + pb.TalismanEnhancePower
	pb.GrandTotal = pb.BaseTotal + pb.ExtraTotal
	return pb
}

type strengthBadgeThreshold struct {
	minBase  int
	minGrand int
	badge    int8
	name     string
	title    string
}

var strengthBadgeThresholds = []strengthBadgeThreshold{
	{minBase: 1400, minGrand: 3500, badge: 13, name: "天", title: "无天"},
	{minBase: 1200, minGrand: 3000, badge: 12, name: "圣", title: "神圣"},
	{minBase: 950, minGrand: 2000, badge: 11, name: "皇", title: "神皇"},
	{minBase: 550, minGrand: 1000, badge: 10, name: "帝", title: "仙帝"},
	{minBase: 550, minGrand: 0, badge: 9, name: "神", title: "尊神"},
	{minBase: 500, minGrand: 0, badge: 8, name: "仙", title: "追仙"},
	{minBase: 450, minGrand: 0, badge: 7, name: "王", title: "王者"},
	{minBase: 400, minGrand: 0, badge: 6, name: "将", title: "将军"},
	{minBase: 350, minGrand: 0, badge: 5, name: "督", title: "都督"},
	{minBase: 300, minGrand: 0, badge: 4, name: "尉", title: "校尉"},
	{minBase: 150, minGrand: 0, badge: 3, name: "侠", title: "侠士"},
	{minBase: 100, minGrand: 0, badge: 2, name: "勇", title: "勇者"},
	{minBase: 50, minGrand: 0, badge: 1, name: "武", title: "武夫"},
	{minBase: 0, minGrand: 0, badge: 0, name: "民", title: "平民"},
}

// StrengthBadgeFromBaseAndTotal 根据基础实力与总实力（基础+额外）返回徽章帧索引（0「民」至 13「天」）
func StrengthBadgeFromBaseAndTotal(baseTotal, grandTotal int) int8 {
	for _, tier := range strengthBadgeThresholds {
		if baseTotal >= tier.minBase && grandTotal >= tier.minGrand {
			return tier.badge
		}
	}
	return 0
}

// StrengthBadgeFromBreakdown 根据角色实力明细返回徽章帧索引（0「民」至 13「天」）
func StrengthBadgeFromBreakdown(pb PlayerPowerBreakdown) int8 {
	return StrengthBadgeFromBaseAndTotal(pb.BaseTotal, pb.GrandTotal)
}

// StrengthBadgeFromPower 兼容单参数调用，按基础与总实力均等于传入值评定徽章帧索引
func StrengthBadgeFromPower(grandTotal int) int8 {
	return StrengthBadgeFromBaseAndTotal(grandTotal, grandTotal)
}

// StrengthBadgeName 返回实力徽章帧索引（0 至 13）对应的单字等级名称
func StrengthBadgeName(badge int8) string {
	for _, tier := range strengthBadgeThresholds {
		if tier.badge == badge {
			return tier.name
		}
	}
	return ""
}

// StrengthBadgeTitle 返回实力徽章帧索引（0 至 13）对应的完整实力称号
func StrengthBadgeTitle(badge int8) string {
	for _, tier := range strengthBadgeThresholds {
		if tier.badge == badge {
			return tier.title
		}
	}
	return ""
}
