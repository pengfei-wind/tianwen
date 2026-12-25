package player

import (
	"strings"

	"tw_wind/config"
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
	isIceWing := suffix == 2 || suffix == 4 || strings.Contains(name, "寒冰") || strings.Contains(name, "影彩")
	isLuoxiang := suffix == 1 || strings.Contains(name, "罗象")
	isYaobeng := suffix == 0 || strings.Contains(name, "曜崩")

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
	totalEquipExtraAttrs := 0
	seenFabaoIDs := make(map[int64]bool, FabaoEquipSlotCount+1)
	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for slotKey, item := range p.Equipment.Slots {
			if item == nil {
				continue
			}
			bp := item.GetTotalBonusPoints()
			if bp.Strength > 0 {
				totalEquipExtraAttrs += int(bp.Strength)
			}
			if bp.Defense > 0 {
				totalEquipExtraAttrs += int(bp.Defense)
			}
			if bp.Vitality > 0 {
				totalEquipExtraAttrs += int(bp.Vitality)
			}
			if bp.Intellect > 0 {
				totalEquipExtraAttrs += int(bp.Intellect)
			}
			if bp.Agility > 0 {
				totalEquipExtraAttrs += int(bp.Agility)
			}
			slot := item.Slot
			if slot == EquipSlotNone {
				slot = EquipSlot(slotKey)
			}
			switch slot {
			case EquipSlotTalisman:
				if item.InstanceID > 0 {
					seenFabaoIDs[item.InstanceID] = true
				}
				pb.TalismanQualityPower += clampEquipQualityPower(item.Quality)
				pb.TalismanSocketPower += itemEffectiveSocketCount(item)
				pb.TalismanSuperiorPower += len(item.InlaidGems)
				if item.FabaoAppendLevel > 0 {
					pb.TalismanEnhancePower += int(item.FabaoAppendLevel)
				} else if item.AppendLevel > 0 {
					pb.TalismanEnhancePower += int(item.AppendLevel)
				}
			case EquipSlotWing:
				equippedWingItem = item
				pb.EquipQualityPower += equipQualityPower(item.Quality)
				for _, gem := range item.InlaidGems {
					if config.IsCraftedFeatherTemplateID(gem.GemID) {
						pb.EquipSuperiorPower++
					}
				}
				if item.AppendLevel > 0 {
					pb.EquipEnhancePower += int(item.AppendLevel)
				}
			default:
				pb.EquipQualityPower += equipQualityPower(item.Quality)
				pb.EquipSocketPower += itemEffectiveSocketCount(item)
				pb.EquipSuperiorPower += len(item.InlaidGems)
				if item.AppendLevel > 0 {
					pb.EquipEnhancePower += int(item.AppendLevel)
				}
				pb.EquipQualPower += equipQualificationPower(item)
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
			pb.TalismanSuperiorPower += len(item.InlaidGems)
			if item.FabaoAppendLevel > 0 {
				pb.TalismanEnhancePower += int(item.FabaoAppendLevel)
			} else if item.AppendLevel > 0 {
				pb.TalismanEnhancePower += int(item.AppendLevel)
			}
		}
	}
	pb.EquipExtraAttrPower = totalEquipExtraAttrs / 5

	for _, lvl := range []int8{
		p.Cultivations.AttackLevel,
		p.Cultivations.DefenseLevel,
		p.Cultivations.MagDefLevel,
		p.Cultivations.SealResLevel,
	} {
		if lvl > 0 {
			pb.CultivationPower += int(lvl)
		}
	}

	if p.Wing != nil && p.Wing.Level > 0 {
		pb.WingLevelPower = int(p.Wing.Level)
	} else if equippedWingItem != nil {
		pb.WingLevelPower = config.WingTotalLayer(equippedWingItem.RequiredLevel, equippedWingItem.WingLayer)
	}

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

	wuhunTotalLevels := 0
	if p.Soul != nil {
		for _, star := range p.Soul.SlotStars {
			if star > 0 {
				wuhunTotalLevels += int(star)
			}
		}
	}
	pb.WuhunLevelPower = wuhunTotalLevels / 2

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
	minPower int
	badge    int8
	name     string
}

var strengthBadgeThresholds = []strengthBadgeThreshold{
	{minPower: 2500, badge: 13, name: "天"},
	{minPower: 2000, badge: 12, name: "圣"},
	{minPower: 1500, badge: 11, name: "皇"},
	{minPower: 1000, badge: 10, name: "帝"},
	{minPower: 900, badge: 9, name: "神"},
	{minPower: 800, badge: 8, name: "仙"},
	{minPower: 700, badge: 7, name: "王"},
	{minPower: 600, badge: 6, name: "将"},
	{minPower: 500, badge: 5, name: "督"},
	{minPower: 400, badge: 4, name: "尉"},
	{minPower: 300, badge: 3, name: "侠"},
	{minPower: 200, badge: 2, name: "勇"},
	{minPower: 100, badge: 1, name: "武"},
	{minPower: 0, badge: 0, name: "民"},
}

// StrengthBadgeFromPower 根据人物总实力返回徽章帧索引（0「民」至 13「天」）
func StrengthBadgeFromPower(grandTotal int) int8 {
	for _, tier := range strengthBadgeThresholds {
		if grandTotal >= tier.minPower {
			return tier.badge
		}
	}
	return 0
}

// StrengthBadgeName 返回实力徽章帧索引（0 至 13）对应的等级名称
func StrengthBadgeName(badge int8) string {
	for _, tier := range strengthBadgeThresholds {
		if tier.badge == badge {
			return tier.name
		}
	}
	return ""
}
