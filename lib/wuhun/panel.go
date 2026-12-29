package wuhun

import (
	"fmt"
	"strings"

	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	SubViewMain        = 0
	SubViewSetInfo     = 1
	SubViewStarInfo    = 2
	SubViewSoulInfo    = 3
	SubViewActInfo     = 4
	SubViewSlotDetail  = 5
	SubViewSlotUpgrade = 6

	SilverUnconfirmed int8 = 0
	SilverWarned      int8 = 1
	SilverApproved    int8 = 2
)

// PanelState 记录单个会话的武魂界面交互状态
type PanelState struct {
	PageOpen           bool
	SelectedSlot       int
	SubView            int
	SilverConfirmState int8
}

// Reset 重置武魂界面所有状态字段
func (st *PanelState) Reset() {
	*st = PanelState{}
}

// Close 关闭武魂界面并回退到主视图
func (st *PanelState) Close() {
	st.PageOpen = false
	st.SubView = SubViewMain
}

// SessionBridge 武魂 UI 处理器依赖的会话操作接口
type SessionBridge interface {
	SendPacket(pkt *protocol.Packet) error
	SendNotice(msg string)
	SendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string)
	SendUIFormClose(formID int32)
	SendUIText(widgetID int32, text string)
	CloseMutuallyExclusivePanels()
	ClearSilverFallbackConfirm()
	SyncWealth()
	SyncVitals()
	SavePlayer() error
	EnsureSlotStars() []int16
	SlotEquipInfo(slotIdx int) (equippedName string, bonus StatVector)
	TotalEquipmentBonus(slotStars []int16) StatVector
	GetReserveCoins() int64
	GetSilver() int64
	RollChance() int
	UpgradeSlotWithConfirm(slot int, successRoll, dropRoll int, allowSilverFallback bool) (res UpgradeResult, usedReserve, usedSilver int64, needConfirm bool, err error)
}

func formatCoinSpendDesc(usedReserve, usedSilver int64) string {
	switch {
	case usedReserve > 0 && usedSilver > 0:
		return fmt.Sprintf("消耗储备金 %d、银两 %d", usedReserve, usedSilver)
	case usedReserve > 0:
		return fmt.Sprintf("消耗储备金 %d", usedReserve)
	default:
		return fmt.Sprintf("消耗银两 %d", usedSilver)
	}
}

// FormatStatPairs 将武魂增幅属性格式化为一行可读文本
func FormatStatPairs(stats StatVector) string {
	parts := make([]string, 0, 8)
	appendPart := func(label string, val int32) {
		if val > 0 {
			parts = append(parts, fmt.Sprintf("%s+%d", label, val))
		}
	}
	appendPart("生命", stats.MaxHP)
	appendPart("法力", stats.MaxMP)
	appendPart("物攻", stats.PhysAtk)
	appendPart("法攻", stats.MagAtk)
	appendPart("物防", stats.PhysDef)
	appendPart("法防", stats.MagDef)
	appendPart("速度", int32(stats.Speed))
	appendPart("命中", int32(stats.Hit))
	appendPart("闪避", int32(stats.Dodge))
	if stats.PhysCrit > 0 {
		parts = append(parts, fmt.Sprintf("暴击+%d.%02d%%", stats.PhysCrit/100, stats.PhysCrit%100))
	}
	if len(parts) == 0 {
		return "暂无"
	}
	return strings.Join(parts, " ")
}

func explanationContent(s SessionBridge, subView int) (title string, body string) {
	slotStars := s.EnsureSlotStars()
	switch subView {
	case SubViewSetInfo:
		curTier := SetTier(slotStars)
		curPct := SetBonusPercent(curTier)
		lines := []string{
			fmt.Sprintf("*9武魂套装(%d)", curTier),
			fmt.Sprintf("*3攻击+%.1f%%_法攻+%.1f%%_生命+%.1f%%_防御+%.1f%%_法防+%.1f%%", curPct, curPct, curPct, curPct, curPct),
			"*0全身十三星宿武魂共同提升至一定境界后，可激活并逐步强化武魂套装效果，全方位增幅角色攻防与生命。",
		}
		return "套装说明", strings.Join(lines, "_")
	case SubViewStarInfo:
		lines := []string{
			"*9【武魂升级】",
			"*0消耗银两可对星宿武魂逐级淬炼，每次成功提升 1 级，对应部位穿戴的装备将获得更强的属性增幅。",
			"*0武魂境界越高，淬炼难度与消耗越高；高阶淬炼失败时存在等级回落风险，部分境界节点受星宿庇护，不会跌破当前节点。",
		}
		return "升星说明", strings.Join(lines, "_")
	case SubViewSoulInfo:
		bonus := s.TotalEquipmentBonus(slotStars)
		lines := []string{
			"*9【十三星宿部位与品阶】",
			"*0武魂每提升 1 级，对应栏位已穿戴装备的属性将额外获得提升。",
			"*0随着等级提升，武魂将依次显现 *0凡品_*3良品_*4上品_*7精品_*5仙品 *0五重品阶。",
			"*9当前穿戴装备武魂增幅：*3" + FormatStatPairs(bonus),
		}
		return "武魂说明", strings.Join(lines, "_")
	default:
		lines := []string{
			"*9【武魂激活与培养指南】",
			"*0选中任意星宿槽位并点击【升级】，消耗银两即可开启该星宿武魂的淬炼与部位增幅。",
			"*0均衡提升全身十三星宿武魂，达成境界共鸣即可激活强力武魂套装。",
		}
		return "激活说明", strings.Join(lines, "_")
	}
}

// OpenPanel 打开人物武魂界面（Form 365）
func OpenPanel(s SessionBridge, st *PanelState, resetSilverConfirm bool) bool {
	if s == nil || st == nil {
		return false
	}
	if resetSilverConfirm || !st.PageOpen {
		st.SilverConfirmState = SilverUnconfirmed
	}
	s.CloseMutuallyExclusivePanels()
	st.PageOpen = true
	st.SubView = SubViewMain
	if st.SelectedSlot < 0 || st.SelectedSlot >= SlotCount {
		st.SelectedSlot = 0
	}

	s.EnsureSlotStars()
	uiBytes := ui.BuildWuhunMainUI(st.SelectedSlot)
	s.SendUIFormOpen(ui.WuhunFormID, "365.ui", uiBytes, ui.WuhunSlotPopupMenuSpec)
	_ = s.SendPacket(ui.WuhunMainFlagsPacket())
	RefreshMainInPlace(s, st)
	return true
}

// RefreshMainInPlace 原地刷新武魂主界面十三星宿槽位图标与文字摘要
func RefreshMainInPlace(s SessionBridge, st *PanelState) {
	if s == nil || st == nil {
		return
	}
	slotStars := s.EnsureSlotStars()
	if st.SelectedSlot < 0 || st.SelectedSlot >= SlotCount {
		st.SelectedSlot = 0
	}

	s.SendUIText(ui.WuhunFormBase, "人物武魂_@操作_@返回")
	s.SendUIText(ui.WuhunAvatarWidget, "^0@0@0@1")

	for i := 0; i < SlotCount; i++ {
		s.SendUIText(ui.WuhunSlotTableBase+int32(i), SlotCellSpec(i, slotStars[i]))
	}

	RefreshSummaryLabels(s, st, slotStars)
}

// RefreshSummaryLabels 刷新当前选中星宿名称与武魂套装档位文本
func RefreshSummaryLabels(s SessionBridge, st *PanelState, slotStars []int16) {
	if s == nil || st == nil || len(slotStars) < SlotCount {
		return
	}
	selDef := SlotDefs[st.SelectedSlot]
	selLevel := slotStars[st.SelectedSlot]
	_, _, colorDigit := QualityTier(selLevel)
	nameLine := fmt.Sprintf("%c名称:%s%d星", colorDigit, selDef.StarName, selLevel)
	s.SendUIText(ui.WuhunNameLabel, nameLine)

	setTier := SetTier(slotStars)
	setLine := "9当前套装:未激活"
	if setTier >= SetStep {
		setLine = fmt.Sprintf("9当前套装:%d星", setTier)
	}
	s.SendUIText(ui.WuhunSetLabel, setLine)
}

func openExplanationSubPage(s SessionBridge, st *PanelState, subView int) {
	s.ClearSilverFallbackConfirm()
	st.SubView = subView
	title, bodyText := explanationContent(s, subView)
	s.SendUIFormOpen(ui.WuhunFormID, "365.ui", ui.BuildWuhunSubPageUI(bodyText))
	s.SendUIText(ui.WuhunFormBase, title+"_@_@返回")
}

func openSlotDetailSubPage(s SessionBridge, st *PanelState, slotIdx int) {
	if slotIdx < 0 || slotIdx >= SlotCount {
		return
	}
	s.ClearSilverFallbackConfirm()
	slotStars := s.EnsureSlotStars()
	st.SelectedSlot = slotIdx
	st.SubView = SubViewSlotDetail

	def := SlotDefs[slotIdx]
	level := slotStars[slotIdx]
	_, _, colorDigit := QualityTier(level)
	equippedName, curBonus := s.SlotEquipInfo(slotIdx)

	equipDesc := "未穿戴对应部位装备"
	if equippedName != "" {
		equipDesc = fmt.Sprintf("%s (+%d%%)", equippedName, level)
	}

	var statusLine string
	if level < MaxLevel {
		cost := UpgradeCostSilver(level)
		statusLine = fmt.Sprintf("*9升级消耗：*6%d", cost)
	} else {
		statusLine = "*9状态：*5已臻化境"
	}

	bodyText := strings.Join([]string{
		fmt.Sprintf("*9星宿武魂：*%c%s%d星（%s）", colorDigit, def.StarName, level, def.PartName),
		fmt.Sprintf("*9对应装备：*0%s", equipDesc),
		"*9当前装备增幅：*3" + FormatStatPairs(curBonus),
		statusLine,
		fmt.Sprintf("*9当前储备金：*0%d", s.GetReserveCoins()),
		fmt.Sprintf("*9当前银两：*0%d 两", s.GetSilver()),
	}, "_")

	s.SendUIFormOpen(ui.WuhunFormID, "365.ui", ui.BuildWuhunSubPageUI(bodyText))
	s.SendUIText(ui.WuhunFormBase, fmt.Sprintf("%s武魂_@_@返回", def.StarName))
}

func openSlotUpgradeSubPage(s SessionBridge, st *PanelState, slotIdx int) {
	if slotIdx < 0 || slotIdx >= SlotCount {
		return
	}
	s.ClearSilverFallbackConfirm()
	st.SelectedSlot = slotIdx
	st.SubView = SubViewSlotUpgrade
	s.SendUIFormOpen(ui.WuhunFormID, "365.ui", ui.BuildWuhunUpgradeUI())
	_ = s.SendPacket(ui.WuhunUpgradeFlagsPacket())
	refreshSlotUpgradeSubPage(s, st, slotIdx)
}

func refreshSlotUpgradeSubPage(s SessionBridge, st *PanelState, slotIdx int) {
	if slotIdx < 0 || slotIdx >= SlotCount {
		return
	}
	slotStars := s.EnsureSlotStars()
	def := SlotDefs[slotIdx]
	level := slotStars[slotIdx]
	_, _, colorDigit := QualityTier(level)
	nextLevel := level + 1
	if nextLevel > MaxLevel {
		nextLevel = MaxLevel
	}

	s.SendUIText(ui.WuhunFormBase, "武魂升星_@确定_@返回")
	s.SendUIText(ui.WuhunUpgradeSlotIcon, UpgradeIconCellSpec(slotIdx, level))
	s.SendUIText(ui.WuhunUpgradeTitleLabel, fmt.Sprintf("%c%s %d星", colorDigit, def.StarName, level))
	s.SendUIText(ui.WuhunUpgradeCurEffectLabel, fmt.Sprintf("*0当前效果:*3%s*4属性+%d%%", def.PartName, level))
	s.SendUIText(ui.WuhunUpgradeNextEffectLabel, fmt.Sprintf("*0升星效果:*3%s*4属性+%d%%", def.PartName, nextLevel))
	if level < MaxLevel {
		cost := UpgradeCostSilver(level)
		prefix := "0"
		if s.GetReserveCoins()+s.GetSilver() < cost {
			prefix = "2"
		}
		s.SendUIText(ui.WuhunUpgradeRateLabel, fmt.Sprintf("0成功率:%d%%", UpgradeSuccessRate(level)))
		s.SendUIText(ui.WuhunUpgradeCostLabel, fmt.Sprintf("%s消耗银两:%d", prefix, cost))
		s.SendUIText(ui.WuhunUpgradeBtnDo, "0开始升星")
	} else {
		s.SendUIText(ui.WuhunUpgradeRateLabel, "5已达满星上限")
		s.SendUIText(ui.WuhunUpgradeCostLabel, "0消耗银两:0")
		s.SendUIText(ui.WuhunUpgradeBtnDo, "9已满星")
	}
}

func closePanel(s SessionBridge, st *PanelState) {
	st.Close()
	st.SilverConfirmState = SilverUnconfirmed
	s.ClearSilverFallbackConfirm()
	s.SendUIFormClose(ui.WuhunFormID)
}

func performUpgrade(s SessionBridge, st *PanelState, slotIdx int, refreshView int) {
	if slotIdx < 0 || slotIdx >= SlotCount {
		s.SendNotice(fmt.Sprintf("无效的武魂槽位: %d", slotIdx))
		return
	}
	allowFallback := st.SilverConfirmState != SilverUnconfirmed

	refresh := func() {
		switch refreshView {
		case SubViewSlotUpgrade:
			refreshSlotUpgradeSubPage(s, st, slotIdx)
		case SubViewSlotDetail:
			openSlotDetailSubPage(s, st, slotIdx)
		default:
			RefreshMainInPlace(s, st)
		}
	}

	res, usedReserve, usedSilver, needConfirm, err := s.UpgradeSlotWithConfirm(slotIdx, s.RollChance(), s.RollChance(), allowFallback)
	if needConfirm {
		curReserve := s.GetReserveCoins()
		if curReserve < 0 {
			curReserve = 0
		}
		needSilver := res.CostSilver - curReserve
		if needSilver < 0 {
			needSilver = 0
		}
		st.SilverConfirmState = SilverWarned
		var msg string
		if curReserve > 0 {
			msg = fmt.Sprintf("储备金不足（需 %d，当前仅有 %d），再次点击升级%s武魂将使用 %d 储备金与 %d 银两替代抵扣，退出武魂页面前不再重复提示！", res.CostSilver, curReserve, res.Slot.StarName, curReserve, needSilver)
		} else {
			msg = fmt.Sprintf("储备金不足（需 %d，当前储备金为 0），再次点击升级%s武魂将直接使用 %d 银两替代抵扣，退出武魂页面前不再重复提示！", res.CostSilver, res.Slot.StarName, needSilver)
		}
		s.SendNotice(msg)
		refresh()
		return
	}
	if err != nil {
		s.SendNotice(err.Error())
		refresh()
		return
	}
	if usedSilver > 0 || allowFallback {
		st.SilverConfirmState = SilverApproved
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()

	costDesc := formatCoinSpendDesc(usedReserve, usedSilver)
	var msg string
	switch {
	case res.Succeeded:
		msg = fmt.Sprintf("%s武魂(%s)升级成功！%s，当前 %d 星", res.Slot.StarName, res.Slot.PartName, costDesc, res.NewLevel)
	case res.Dropped == 0:
		msg = fmt.Sprintf("%s武魂(%s)升级失败，%s，当前仍为 %d 星", res.Slot.StarName, res.Slot.PartName, costDesc, res.NewLevel)
	default:
		msg = fmt.Sprintf("%s武魂(%s)升级失败，%s，武魂回落至 %d 星", res.Slot.StarName, res.Slot.PartName, costDesc, res.NewLevel)
	}
	s.SendNotice(msg)
	refresh()
}

func performUpgradeBatch(s SessionBridge, st *PanelState, slotIdx int, times int) {
	if slotIdx < 0 || slotIdx >= SlotCount {
		s.SendNotice(fmt.Sprintf("无效的武魂槽位: %d", slotIdx))
		return
	}
	if times <= 0 {
		return
	}

	slotStars := s.EnsureSlotStars()
	def := SlotDefs[slotIdx]
	startLevel := slotStars[slotIdx]
	allowFallback := st.SilverConfirmState != SilverUnconfirmed

	var (
		attemptsDone     int
		successCount     int
		failCount        int
		totalReserve     int64
		totalSilver      int64
		stoppedByConfirm bool
		stoppedByMax     bool
		stoppedByFunds   bool
	)

	for i := 0; i < times; i++ {
		res, usedRes, usedSil, needConfirm, err := s.UpgradeSlotWithConfirm(slotIdx, s.RollChance(), s.RollChance(), allowFallback)
		if needConfirm {
			curReserve := s.GetReserveCoins()
			if curReserve < 0 {
				curReserve = 0
			}
			needSilver := res.CostSilver - curReserve
			if needSilver < 0 {
				needSilver = 0
			}
			st.SilverConfirmState = SilverWarned
			if attemptsDone == 0 {
				var msg string
				if curReserve > 0 {
					msg = fmt.Sprintf("储备金不足（需 %d，当前仅有 %d），再次点击连升10级%s武魂将使用 %d 储备金与 %d 银两替代抵扣，退出武魂页面前不再重复提示！", res.CostSilver, curReserve, def.StarName, curReserve, needSilver)
				} else {
					msg = fmt.Sprintf("储备金不足（需 %d，当前储备金为 0），再次点击连升10级%s武魂将直接使用 %d 银两替代抵扣，退出武魂页面前不再重复提示！", res.CostSilver, def.StarName, needSilver)
				}
				s.SendNotice(msg)
				RefreshMainInPlace(s, st)
				return
			}
			stoppedByConfirm = true
			break
		}
		if err != nil {
			if attemptsDone == 0 {
				s.SendNotice(err.Error())
				RefreshMainInPlace(s, st)
				return
			}
			if slotStars[slotIdx] >= MaxLevel {
				stoppedByMax = true
			} else {
				stoppedByFunds = true
			}
			break
		}

		attemptsDone++
		totalReserve += usedRes
		totalSilver += usedSil
		if usedSil > 0 {
			st.SilverConfirmState = SilverApproved
		}
		if res.Succeeded {
			successCount++
		} else {
			failCount++
		}
		if res.NewLevel >= MaxLevel {
			stoppedByMax = true
			break
		}
	}

	if attemptsDone == 0 {
		RefreshMainInPlace(s, st)
		return
	}
	if totalSilver > 0 || allowFallback {
		st.SilverConfirmState = SilverApproved
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	RefreshMainInPlace(s, st)

	finalLevel := slotStars[slotIdx]
	costDesc := formatCoinSpendDesc(totalReserve, totalSilver)
	msg := fmt.Sprintf("%s武魂(%s)连升%d次结束：成功 %d 次，失败 %d 次，%d 星 -> %d 星（%s）",
		def.StarName, def.PartName, attemptsDone, successCount, failCount, startLevel, finalLevel, costDesc)
	switch {
	case stoppedByMax:
		msg += "，已达满级上限"
	case stoppedByConfirm:
		msg += "，储备金不足，再次点击【连升10级】将使用银两补足！"
	case stoppedByFunds:
		msg += "，资金不足已中止剩余强化"
	}
	s.SendNotice(msg)
}

// HandleUIForm 处理 Form 365 武魂界面的全部交互请求
func HandleUIForm(s SessionBridge, st *PanelState, pkt *protocol.Packet, subCmd, resourceID, _ int32) {
	if s == nil || st == nil {
		return
	}

	if subCmd == 5 {
		st.Close()
		st.SilverConfirmState = SilverUnconfirmed
		s.ClearSilverFallbackConfirm()
		return
	}

	if resourceID == ui.WuhunSoftRight {
		if st.SubView != SubViewMain {
			OpenPanel(s, st, false)
			return
		}
		closePanel(s, st)
		return
	}

	if resourceID >= ui.WuhunSlotTableBase && resourceID < ui.WuhunSlotTableBase+SlotCount {
		slotIdx := int(resourceID - ui.WuhunSlotTableBase)
		if pkt != nil && len(pkt.Elements) >= 4 {
			if slotExtra, ok := pkt.GetInteger(3); ok && slotExtra >= 0 && slotExtra < SlotCount {
				slotIdx = int(slotExtra)
			}
		}
		st.SelectedSlot = slotIdx

		menuAction := int32(0)
		if pkt != nil && len(pkt.Elements) >= 7 {
			if actVal, ok := pkt.GetInteger(6); ok {
				menuAction = int32(actVal)
			}
		}

		switch menuAction {
		case 1:
			openSlotUpgradeSubPage(s, st, slotIdx)
		case 2:
			openSlotDetailSubPage(s, st, slotIdx)
		case 3:
			performUpgradeBatch(s, st, slotIdx, BatchUpgradeCount)
		default:
			s.ClearSilverFallbackConfirm()
			slotStars := s.EnsureSlotStars()
			RefreshSummaryLabels(s, st, slotStars)
		}
		return
	}

	switch resourceID {
	case ui.WuhunUpgradeBtnDo, ui.WuhunSoftLeft:
		if st.SubView == SubViewSlotUpgrade {
			performUpgrade(s, st, st.SelectedSlot, SubViewSlotUpgrade)
		}
	case ui.WuhunBtnSetInfo:
		openExplanationSubPage(s, st, SubViewSetInfo)
	case ui.WuhunBtnStarInfo:
		openExplanationSubPage(s, st, SubViewStarInfo)
	case ui.WuhunBtnSoulInfo:
		openExplanationSubPage(s, st, SubViewSoulInfo)
	case ui.WuhunBtnActivateInfo:
		openExplanationSubPage(s, st, SubViewActInfo)
	}
}
