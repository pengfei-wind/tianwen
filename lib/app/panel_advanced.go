package app

import (
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/ui"
)

// PlayerPowerBreakdown 角色基础实力、额外实力与总实力明细评分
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
				pb.TalismanQualityPower += clampEquipQualityPower(item.Quality)
				pb.TalismanSocketPower += itemEffectiveSocketCount(item)
				if item.AppendLevel > 0 {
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

	ms := p.EnsureMohun()
	for _, orb := range ms.Equipped {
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

	ws := p.EnsureMartialSoul()
	wuhunTotalLevels := 0
	for _, star := range ws.SlotStars {
		if star > 0 {
			wuhunTotalLevels += int(star)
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

// FormatAdvancedTabBody 生成人物高级各页签富文本内容
func FormatAdvancedTabBody(p *Player, tab int) string {
	if p == nil {
		return ""
	}
	p.RecalculateStats()
	ws := p.EnsureMartialSoul()
	ms := p.EnsureMohun()
	curTier := WuhunSetTier(ws.SlotStars)
	curPct := WuhunSetBonusPercent(curTier)

	switch tab {
	case ui.AdvancedTabPowerIdx:
		pb := ComputePlayerPowerBreakdown(p)
		titleText := p.Title
		if titleText == "" {
			titleText = "无"
		}
		return strings.Join([]string{
			fmt.Sprintf("*9当前称号: *0%s", titleText),
			fmt.Sprintf("*6基础实力:%d", pb.BaseTotal),
			fmt.Sprintf("*0人物等级        实力: %d", pb.LevelPower),
			fmt.Sprintf("*0装备品质        实力: %d", pb.EquipQualityPower),
			fmt.Sprintf("*0装备凹槽        实力: %d", pb.EquipSocketPower),
			fmt.Sprintf("*0装备优质        实力: %d", pb.EquipSuperiorPower),
			fmt.Sprintf("*0装备追加        实力: %d", pb.EquipEnhancePower),
			fmt.Sprintf("*0装备资质        实力: %d", pb.EquipQualPower),
			fmt.Sprintf("*6额外实力:%d", pb.ExtraTotal),
			fmt.Sprintf("*0人物潜能        实力: %d", pb.PotentialPower),
			fmt.Sprintf("*0人物修炼        实力: %d", pb.CultivationPower),
			fmt.Sprintf("*0装备炼化        实力: %d", pb.EquipRefinePower),
			fmt.Sprintf("*0装备附加        实力: %d", pb.EquipExtraAttrPower),
			fmt.Sprintf("*0羽翼等级        实力: %d", pb.WingLevelPower),
			fmt.Sprintf("*0魔魂数量        实力: %d", pb.MohunCountPower),
			fmt.Sprintf("*0魔魂品质        实力: %d", pb.MohunQualityPower),
			fmt.Sprintf("*0魔魂等级        实力: %d", pb.MohunLevelPower),
			fmt.Sprintf("*0武魂等级        实力: %d", pb.WuhunLevelPower),
			fmt.Sprintf("*0法宝品质        实力: %d", pb.TalismanQualityPower),
			fmt.Sprintf("*0法宝凹槽        实力: %d", pb.TalismanSocketPower),
			fmt.Sprintf("*0法宝优质        实力: %d", pb.TalismanSuperiorPower),
			fmt.Sprintf("*0法宝追加        实力: %d", pb.TalismanEnhancePower),
			fmt.Sprintf("*9总实力:%d", pb.GrandTotal),
		}, "_")
	case ui.AdvancedTabCurrencyIdx:
		return strings.Join([]string{
			fmt.Sprintf("*9银两：*6%d", p.Wealth.SilverCoins),
			fmt.Sprintf("*9储备金：*0%d", p.Wealth.ReserveCoins),
			fmt.Sprintf("*9仙晶：*6%d", p.Wealth.ImmortalCrystals),
			fmt.Sprintf("*9魔魂精粹：*3%d", ms.Fragments),
			fmt.Sprintf("*9魔魂经验：*3%d", ms.ExpPool),
			fmt.Sprintf("*9门贡：*0%d", p.Wealth.SectContribution),
			fmt.Sprintf("*9修为：*0%d", p.Wealth.Cultivation),
			fmt.Sprintf("*9充值积分：*0%d", p.Wealth.RechargePoints),
		}, "_")
	case ui.AdvancedTabActiveIdx:
		titleText := p.Title
		if titleText == "" {
			titleText = "无"
		}
		vipText := "*0无"
		if ClampVipLevel(p.VipLevel) > 0 {
			vipText = "*6" + FormatVipLabel(p.VipLevel)
		}
		return strings.Join([]string{
			fmt.Sprintf("*9VIP等级：%s", vipText),
			fmt.Sprintf("*9体力：*3%d/%d", p.Wealth.Stamina, p.Wealth.MaxStamina),
			fmt.Sprintf("*9活力：*3%d/%d", p.Wealth.VitalityEnergy, p.Wealth.MaxVitalityEnergy),
			fmt.Sprintf("*9人气(功德)：*0%d", p.Wealth.Popularity),
			fmt.Sprintf("*9PK值：*0%d", p.PK.PKValue),
			fmt.Sprintf("*9当前称号：*0%s", titleText),
		}, "_")
	default:
		var lines []string
		if curTier > 0 {
			lines = append(lines,
				fmt.Sprintf("*9武魂套装(%d)", curTier),
				fmt.Sprintf("*3      攻击+%.1f%%", curPct),
				fmt.Sprintf("*3      法攻+%.1f%%", curPct),
				fmt.Sprintf("*3      生命+%.1f%%", curPct),
				fmt.Sprintf("*3      防御+%.1f%%", curPct),
				fmt.Sprintf("*3      法防+%.1f%%", curPct),
			)
		}
		if equipLines := FormatEquipmentSetStatusLines(EvaluateEquipmentSets(p.Equipment)); len(equipLines) > 0 {
			lines = append(lines, equipLines...)
		}
		if p.AutoHeal.AutoHPPool > 0 {
			hpTotal := p.AutoHeal.AutoHPPool + p.AutoHeal.AutoHPUsed
			lines = append(lines,
				"*9大红药包",
				fmt.Sprintf("*3      %d/%d", p.AutoHeal.AutoHPPool, hpTotal),
			)
		}
		if p.AutoHeal.AutoMPPool > 0 {
			mpTotal := p.AutoHeal.AutoMPPool + p.AutoHeal.AutoMPUsed
			lines = append(lines,
				"*9大蓝药包",
				fmt.Sprintf("*3      %d/%d", p.AutoHeal.AutoMPPool, mpTotal),
			)
		}
		return strings.Join(lines, "_")
	}
}

// AdvancedCurrencyRow 货币列表单行数据
type AdvancedCurrencyRow struct {
	IconSpec string
	Name     string
	Value    int64
}

// BuildAdvancedCurrencyRows 按人物货币面板顺序返回「基本」与「其他」两组货币明细
func BuildAdvancedCurrencyRows(p *Player) (basic []AdvancedCurrencyRow, other []AdvancedCurrencyRow) {
	if p == nil {
		return nil, nil
	}
	ms := p.EnsureMohun()
	basic = []AdvancedCurrencyRow{
		{IconSpec: "$5690000", Name: "银两", Value: p.Wealth.SilverCoins},
		{IconSpec: "$5680000", Name: "仙晶", Value: int64(p.Wealth.ImmortalCrystals)},
		{IconSpec: "$5690000", Name: "储备金", Value: p.Wealth.ReserveCoins},
		{IconSpec: "%5311616@2", Name: "修为", Value: int64(p.Wealth.Cultivation)},
		{IconSpec: "%5311616@4", Name: "充值积分", Value: int64(p.Wealth.RechargePoints)},
	}
	other = []AdvancedCurrencyRow{
		{IconSpec: "%5311616@1", Name: "战功", Value: int64(p.Wealth.ArenaPoints)},
		{IconSpec: "%5511616@26", Name: "灵气", Value: int64(p.Wealth.Aura)},
		{IconSpec: "%5871616@6", Name: "魔精", Value: 0},
		{IconSpec: "%5871616@13", Name: "声望", Value: int64(p.Wealth.ChivalryPoints)},
		{IconSpec: "%5511616@20", Name: "魔魂经验", Value: int64(ms.ExpPool)},
		{IconSpec: "%5311616@6", Name: "通宝禄", Value: int64(p.Wealth.TongBao)},
		{IconSpec: "$5640000", Name: "门贡", Value: int64(p.Wealth.SectContribution)},
		{IconSpec: "%5311616@13", Name: "帮贡", Value: int64(p.Wealth.GuildContribution)},
		{IconSpec: "%5311616@9", Name: "功德", Value: int64(p.Wealth.Popularity)},
	}
	return basic, other
}

func formatAdvancedCurrencyTable(rows []AdvancedCurrencyRow) string {
	cells := make([]string, 0, len(rows)*3)
	for _, r := range rows {
		cells = append(cells, r.IconSpec, "0"+r.Name, fmt.Sprintf("0%d", r.Value))
	}
	return strings.Join(cells, "_@")
}

func (s *GameSession) refreshAdvancedPanelInPlace() {
	if s.player == nil {
		return
	}
	if s.advancedUI.tab == ui.AdvancedTabCurrencyIdx {
		s.sendUIText(ui.AdvancedFormBase, "人物货币_@_@返回")
		basic, other := BuildAdvancedCurrencyRows(s.player)
		s.sendUIText(ui.AdvancedCurrencyBasicLbl, "9基本")
		s.sendUIText(ui.AdvancedCurrencyBasicTbl, formatAdvancedCurrencyTable(basic))
		s.sendUIText(ui.AdvancedCurrencyOtherLbl, "9其他")
		s.sendUIText(ui.AdvancedCurrencyOtherTbl, formatAdvancedCurrencyTable(other))
		return
	}

	s.sendUIText(ui.AdvancedFormBase, "人物高级_@_@返回")

	tabLabels := [4]struct {
		id   int32
		name string
	}{
		{ui.AdvancedTabStatus, "状态"},
		{ui.AdvancedTabPower, "实力"},
		{ui.AdvancedTabCurrency, "货币"},
		{ui.AdvancedTabActive, "活跃"},
	}
	for idx, item := range tabLabels {
		colorPrefix := "0"
		if idx == s.advancedUI.tab {
			colorPrefix = "6"
		}
		s.sendUIText(item.id, colorPrefix+item.name)
	}
	s.sendUIText(ui.AdvancedBodyWidget, FormatAdvancedTabBody(s.player, s.advancedUI.tab))
}

// OpenAdvancedPanel 打开人物高级界面（Form 180），默认停留在状态页签
func (s *GameSession) OpenAdvancedPanel() bool {
	return s.OpenAdvancedPanelOnTab(ui.AdvancedTabStatusIdx)
}

// OpenAdvancedPanelOnTab 按指定页签（0状态、1实力、2货币、3活跃）打开人物高级界面
func (s *GameSession) OpenAdvancedPanelOnTab(tab int) bool {
	if s == nil || s.player == nil {
		return false
	}
	if tab < ui.AdvancedTabStatusIdx || tab > ui.AdvancedTabActiveIdx {
		tab = ui.AdvancedTabStatusIdx
	}

	s.closeMutuallyExclusivePanels()
	s.advancedUI.pageOpen = true
	s.advancedUI.tab = tab

	s.sendUIFormOpen(ui.AdvancedFormID, "180.ui", ui.BuildAdvancedPanelUI(tab))

	if tab == ui.AdvancedTabCurrencyIdx {
		_ = s.SendPacket(ui.AdvancedCurrencyStylePacket())
	}
	s.refreshAdvancedPanelInPlace()
	return true
}

func (s *GameSession) closeAdvancedPanel() {
	s.advancedUI.pageOpen = false
	s.sendUIFormClose(ui.AdvancedFormID)
}

func (s *GameSession) handleAdvancedUIForm(subCmd, resourceID int32) {
	if s.player == nil {
		return
	}
	if subCmd == 5 {
		s.advancedUI.pageOpen = false
		return
	}
	if resourceID == ui.AdvancedSoftRight {
		if s.advancedUI.tab == ui.AdvancedTabCurrencyIdx {
			s.OpenAdvancedPanelOnTab(ui.AdvancedTabStatusIdx)
			return
		}
		s.closeAdvancedPanel()
		return
	}
	if resourceID == ui.AdvancedCurrencyBasicTbl || resourceID == ui.AdvancedCurrencyOtherTbl {
		return
	}

	var targetTab int
	switch resourceID {
	case ui.AdvancedTabStatus:
		targetTab = ui.AdvancedTabStatusIdx
	case ui.AdvancedTabPower:
		targetTab = ui.AdvancedTabPowerIdx
	case ui.AdvancedTabCurrency:
		targetTab = ui.AdvancedTabCurrencyIdx
	case ui.AdvancedTabActive:
		targetTab = ui.AdvancedTabActiveIdx
	default:
		targetTab = s.advancedUI.tab
	}

	layoutChanged := (targetTab == ui.AdvancedTabCurrencyIdx) != (s.advancedUI.tab == ui.AdvancedTabCurrencyIdx)
	if !s.advancedUI.pageOpen || layoutChanged {
		s.OpenAdvancedPanelOnTab(targetTab)
		return
	}
	s.advancedUI.tab = targetTab
	s.refreshAdvancedPanelInPlace()
}
