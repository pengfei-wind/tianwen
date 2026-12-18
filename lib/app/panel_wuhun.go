package app

import (
	"fmt"
	"strings"

	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	wuhunSubViewMain       = 0
	wuhunSubViewSetInfo    = 1
	wuhunSubViewStarInfo   = 2
	wuhunSubViewSoulInfo   = 3
	wuhunSubViewActInfo    = 4
	wuhunSubViewSlotDetail = 5

	wuhunSilverUnconfirmed int8 = 0
	wuhunSilverWarned      int8 = 1
	wuhunSilverApproved    int8 = 2
)

func formatWuhunStatPairs(stats CombatStats) string {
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

func wuhunExplanationContent(subView int, p *Player) (title string, body string) {
	var ms *MartialSoul
	var equip *Inventory
	if p != nil {
		ms = p.EnsureMartialSoul()
		equip = p.Equipment
	}

	switch subView {
	case wuhunSubViewSetInfo:
		var curTier int16
		if ms != nil {
			curTier = WuhunSetTier(ms.SlotStars)
		}
		curPct := WuhunSetBonusPercent(curTier)
		lines := []string{
			fmt.Sprintf("*9武魂套装(%d)", curTier),
			fmt.Sprintf("*3攻击+%.1f%%_法攻+%.1f%%_生命+%.1f%%_防御+%.1f%%_法防+%.1f%%", curPct, curPct, curPct, curPct, curPct),
			"*0全身十三星宿武魂共同提升至一定境界后，可激活并逐步强化武魂套装效果，全方位增幅角色攻防与生命。",
		}
		return "套装说明", strings.Join(lines, "_")
	case wuhunSubViewStarInfo:
		lines := []string{
			"*9【武魂升级】",
			"*0消耗银两可对星宿武魂逐级淬炼，每次成功提升 1 级，对应部位穿戴的装备将获得更强的属性增幅。",
			"*0武魂境界越高，淬炼难度与消耗越高；高阶淬炼失败时存在等级回落风险，部分境界节点受星宿庇护，不会跌破当前节点。",
		}
		return "升星说明", strings.Join(lines, "_")
	case wuhunSubViewSoulInfo:
		var bonus CombatStats
		if ms != nil {
			bonus = ComputeWuhunEquipmentBonus(equip, ms.SlotStars)
		}
		lines := []string{
			"*9【十三星宿部位与品阶】",
			"*0武魂每提升 1 级，对应栏位已穿戴装备的属性将额外获得提升。",
			"*0随着等级提升，武魂将依次显现 *0凡品(白)_*3良品(绿)_*4上品(蓝)_*7精品(紫)_*5仙品(橙) *0五重品阶。",
			"*9当前穿戴装备武魂增幅：*3" + formatWuhunStatPairs(bonus),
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

func (s *GameSession) sendWuhunNotice(msg string) {
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
}

// OpenWuhunPanel 打开人物武魂界面（Form 365，菜单 365099）
func (s *GameSession) OpenWuhunPanel() bool {
	return s.openWuhunPanel(true)
}

func (s *GameSession) openWuhunPanel(resetSilverConfirm bool) bool {
	if s == nil || s.player == nil {
		return false
	}

	if resetSilverConfirm || !s.wuhunUI.pageOpen {
		s.wuhunUI.silverConfirmState = wuhunSilverUnconfirmed
	}
	s.closeMutuallyExclusivePanels()
	s.wuhunUI.pageOpen = true
	s.wuhunUI.subView = wuhunSubViewMain
	if s.wuhunUI.selectedSlot < 0 || s.wuhunUI.selectedSlot >= WuhunSlotCount {
		s.wuhunUI.selectedSlot = 0
	}

	s.player.EnsureMartialSoul()

	uiBytes := ui.BuildWuhunMainUI(s.wuhunUI.selectedSlot)
	s.sendUIFormOpen(ui.WuhunFormID, "365.ui", uiBytes, ui.WuhunSlotPopupMenuSpec)
	_ = s.SendPacket(ui.WuhunMainFlagsPacket())
	s.refreshWuhunMainInPlace()
	return true
}

func (s *GameSession) refreshWuhunMainInPlace() {
	if s.player == nil {
		return
	}
	ms := s.player.EnsureMartialSoul()
	if s.wuhunUI.selectedSlot < 0 || s.wuhunUI.selectedSlot >= WuhunSlotCount {
		s.wuhunUI.selectedSlot = 0
	}

	s.sendUIText(ui.WuhunFormBase, "人物武魂_@操作_@返回")
	s.sendUIText(ui.WuhunAvatarWidget, "^0@0@0@1")

	for i := 0; i < WuhunSlotCount; i++ {
		s.sendUIText(ui.WuhunSlotTableBase+int32(i), WuhunSlotCellSpec(i, ms.SlotStars[i]))
	}

	s.refreshWuhunSummaryLabels(ms)
}

func (s *GameSession) refreshWuhunSummaryLabels(ms *MartialSoul) {
	if ms == nil {
		return
	}
	selDef := WuhunSlotDefs[s.wuhunUI.selectedSlot]
	selLevel := ms.SlotStars[s.wuhunUI.selectedSlot]
	_, _, colorDigit := WuhunQualityTier(selLevel)
	nameLine := fmt.Sprintf("%c名称:%s%d星", colorDigit, selDef.StarName, selLevel)
	s.sendUIText(ui.WuhunNameLabel, nameLine)

	setTier := WuhunSetTier(ms.SlotStars)
	setLine := "9当前套装:未激活"
	if setTier >= WuhunSetStep {
		setLine = fmt.Sprintf("9当前套装:%d星", setTier)
	}
	s.sendUIText(ui.WuhunSetLabel, setLine)
}

func (s *GameSession) openWuhunExplanationSubPage(subView int) {
	if s.player == nil {
		return
	}
	s.clearSilverFallbackConfirm()
	s.wuhunUI.subView = subView
	title, bodyText := wuhunExplanationContent(subView, s.player)

	s.sendUIFormOpen(ui.WuhunFormID, "365.ui", ui.BuildWuhunSubPageUI(bodyText))
	s.sendUIText(ui.WuhunFormBase, title+"_@_@返回")
}

func (s *GameSession) openWuhunSlotDetailSubPage(slotIdx int) {
	if s.player == nil || slotIdx < 0 || slotIdx >= WuhunSlotCount {
		return
	}
	s.clearSilverFallbackConfirm()
	ms := s.player.EnsureMartialSoul()
	s.wuhunUI.selectedSlot = slotIdx
	s.wuhunUI.subView = wuhunSubViewSlotDetail

	def := WuhunSlotDefs[slotIdx]
	level := ms.SlotStars[slotIdx]
	_, _, colorDigit := WuhunQualityTier(level)
	curBonus := WuhunSlotEquipmentBonus(s.player.Equipment, slotIdx, level)
	equipped := s.player.Equipment.GetSlotItem(def.EquipSlot)

	equipDesc := "未穿戴对应部位装备"
	if equipped != nil {
		equipDesc = fmt.Sprintf("%s (+%d%%)", equipped.Name, level)
	}

	var statusLine string
	if level < WuhunMaxLevel {
		cost := WuhunUpgradeCostSilver(level)
		statusLine = fmt.Sprintf("*9升级消耗：*6%d（优先扣储备金）", cost)
	} else {
		statusLine = "*9状态：*5已臻化境"
	}

	bodyText := strings.Join([]string{
		fmt.Sprintf("*9星宿武魂：*%c%s%d星（%s）", colorDigit, def.StarName, level, def.PartName),
		fmt.Sprintf("*9对应装备：*0%s", equipDesc),
		"*9当前装备增幅：*3" + formatWuhunStatPairs(curBonus),
		statusLine,
		fmt.Sprintf("*9当前储备金：*0%d", s.player.GetReserveCoins()),
		fmt.Sprintf("*9当前银两：*0%d 两", s.player.GetSilver()),
	}, "_")

	s.sendUIFormOpen(ui.WuhunFormID, "365.ui", ui.BuildWuhunSubPageUI(bodyText))
	s.sendUIText(ui.WuhunFormBase, fmt.Sprintf("%s武魂_@_@返回", def.StarName))
}

func (s *GameSession) closeWuhunPanel() {
	s.wuhunUI.close()
	s.wuhunUI.silverConfirmState = wuhunSilverUnconfirmed
	s.clearSilverFallbackConfirm()
	s.sendUIFormClose(ui.WuhunFormID)
}

func (s *GameSession) performWuhunUpgrade(slotIdx int, reopenDetail bool) {
	if slotIdx < 0 || slotIdx >= WuhunSlotCount {
		s.sendWuhunNotice(fmt.Sprintf("无效的武魂槽位: %d", slotIdx))
		return
	}
	allowFallback := s.wuhunUI.silverConfirmState != wuhunSilverUnconfirmed

	res, usedReserve, usedSilver, needConfirm, err := s.player.UpgradeWuhunSlotWithRollConfirm(slotIdx, rollWuhunChance(), rollWuhunChance(), allowFallback)
	if needConfirm {
		curReserve := s.player.GetReserveCoins()
		if curReserve < 0 {
			curReserve = 0
		}
		needSilver := res.CostSilver - curReserve
		if needSilver < 0 {
			needSilver = 0
		}
		s.wuhunUI.silverConfirmState = wuhunSilverWarned
		var msg string
		if curReserve > 0 {
			msg = fmt.Sprintf("储备金不足（需 %d，当前仅有 %d），再次点击升级%s武魂将使用 %d 储备金与 %d 银两替代抵扣，退出武魂页面前不再重复提示！", res.CostSilver, curReserve, res.Slot.StarName, curReserve, needSilver)
		} else {
			msg = fmt.Sprintf("储备金不足（需 %d，当前储备金为 0），再次点击升级%s武魂将直接使用 %d 银两替代抵扣，退出武魂页面前不再重复提示！", res.CostSilver, res.Slot.StarName, needSilver)
		}
		s.sendWuhunNotice(msg)
		if !reopenDetail {
			s.refreshWuhunMainInPlace()
		}
		return
	}
	if err != nil {
		s.sendWuhunNotice(err.Error())
		if !reopenDetail {
			s.refreshWuhunMainInPlace()
		}
		return
	}
	if usedSilver > 0 || allowFallback {
		s.wuhunUI.silverConfirmState = wuhunSilverApproved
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
	s.sendWuhunNotice(msg)

	if reopenDetail {
		s.openWuhunSlotDetailSubPage(slotIdx)
		return
	}
	s.refreshWuhunMainInPlace()
}

func (s *GameSession) performWuhunUpgradeBatch(slotIdx int, times int) {
	if slotIdx < 0 || slotIdx >= WuhunSlotCount {
		s.sendWuhunNotice(fmt.Sprintf("无效的武魂槽位: %d", slotIdx))
		return
	}
	if times <= 0 {
		return
	}

	ms := s.player.EnsureMartialSoul()
	def := WuhunSlotDefs[slotIdx]
	startLevel := ms.SlotStars[slotIdx]
	allowFallback := s.wuhunUI.silverConfirmState != wuhunSilverUnconfirmed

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
		res, usedRes, usedSil, needConfirm, err := s.player.UpgradeWuhunSlotWithRollConfirm(slotIdx, rollWuhunChance(), rollWuhunChance(), allowFallback)
		if needConfirm {
			curReserve := s.player.GetReserveCoins()
			if curReserve < 0 {
				curReserve = 0
			}
			needSilver := res.CostSilver - curReserve
			if needSilver < 0 {
				needSilver = 0
			}
			s.wuhunUI.silverConfirmState = wuhunSilverWarned
			if attemptsDone == 0 {
				var msg string
				if curReserve > 0 {
					msg = fmt.Sprintf("储备金不足（需 %d，当前仅有 %d），再次点击连升10级%s武魂将使用 %d 储备金与 %d 银两替代抵扣，退出武魂页面前不再重复提示！", res.CostSilver, curReserve, def.StarName, curReserve, needSilver)
				} else {
					msg = fmt.Sprintf("储备金不足（需 %d，当前储备金为 0），再次点击连升10级%s武魂将直接使用 %d 银两替代抵扣，退出武魂页面前不再重复提示！", res.CostSilver, def.StarName, needSilver)
				}
				s.sendWuhunNotice(msg)
				s.refreshWuhunMainInPlace()
				return
			}
			stoppedByConfirm = true
			break
		}
		if err != nil {
			if attemptsDone == 0 {
				s.sendWuhunNotice(err.Error())
				s.refreshWuhunMainInPlace()
				return
			}
			if ms.SlotStars[slotIdx] >= WuhunMaxLevel {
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
			s.wuhunUI.silverConfirmState = wuhunSilverApproved
		}
		if res.Succeeded {
			successCount++
		} else {
			failCount++
		}
		if res.NewLevel >= WuhunMaxLevel {
			stoppedByMax = true
			break
		}
	}

	if attemptsDone == 0 {
		s.refreshWuhunMainInPlace()
		return
	}
	if totalSilver > 0 || allowFallback {
		s.wuhunUI.silverConfirmState = wuhunSilverApproved
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.refreshWuhunMainInPlace()

	finalLevel := ms.SlotStars[slotIdx]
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
	s.sendWuhunNotice(msg)
}

func (s *GameSession) handleWuhunUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}

	if subCmd == 5 {
		s.wuhunUI.close()
		s.wuhunUI.silverConfirmState = wuhunSilverUnconfirmed
		s.clearSilverFallbackConfirm()
		return
	}

	if resourceID == ui.WuhunSoftRight {
		if s.wuhunUI.subView != wuhunSubViewMain {
			s.openWuhunPanel(false)
			return
		}
		s.closeWuhunPanel()
		return
	}

	if resourceID >= ui.WuhunSlotTableBase && resourceID < ui.WuhunSlotTableBase+WuhunSlotCount {
		slotIdx := int(resourceID - ui.WuhunSlotTableBase)
		if len(pkt.Elements) >= 4 {
			if slotExtra, ok := pkt.GetInteger(3); ok && slotExtra >= 0 && slotExtra < WuhunSlotCount {
				slotIdx = int(slotExtra)
			}
		}
		s.wuhunUI.selectedSlot = slotIdx

		menuAction := int32(0)
		if len(pkt.Elements) >= 7 {
			if actVal, ok := pkt.GetInteger(6); ok {
				menuAction = int32(actVal)
			}
		}

		switch menuAction {
		case 1:
			s.performWuhunUpgrade(slotIdx, false)
		case 2:
			s.openWuhunSlotDetailSubPage(slotIdx)
		case 3:
			s.performWuhunUpgradeBatch(slotIdx, WuhunBatchUpgradeCount)
		default:
			s.clearSilverFallbackConfirm()
			ms := s.player.EnsureMartialSoul()
			s.refreshWuhunSummaryLabels(ms)
		}
		return
	}

	switch resourceID {
	case ui.WuhunBtnSetInfo:
		s.openWuhunExplanationSubPage(wuhunSubViewSetInfo)
	case ui.WuhunBtnStarInfo:
		s.openWuhunExplanationSubPage(wuhunSubViewStarInfo)
	case ui.WuhunBtnSoulInfo:
		s.openWuhunExplanationSubPage(wuhunSubViewSoulInfo)
	case ui.WuhunBtnActivateInfo:
		s.openWuhunExplanationSubPage(wuhunSubViewActInfo)
	}
}
