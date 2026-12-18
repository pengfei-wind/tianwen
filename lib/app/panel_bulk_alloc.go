package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

var bulkAllocStatTitles = [5]string{"力量", "防御", "体力", "智力", "敏捷"}

// OpenBulkAllocPanel 打开人物批量加点窗体（Form 377）
func (s *GameSession) OpenBulkAllocPanel() {
	if s == nil || s.player == nil {
		return
	}
	if s.battle != nil && s.battle.active {
		s.sendCharacterAttributesPanel()
		s.SendFloatingNotice("战斗中无法进行批量加点")
		return
	}

	s.closeMutuallyExclusivePanels()
	s.bulkAllocUI.reset()
	s.bulkAllocUI.pageOpen = true

	uiBytes := ui.BuildBulkAllocUI()
	s.sendUIFormOpen(ui.BulkAllocFormID, "377.ui", uiBytes)
	_ = s.SendPacket(ui.BulkAllocPlainFlagsPacket())
	s.refreshBulkAllocPanelInPlace(true)
}

func (s *GameSession) closeBulkAllocPanel() {
	s.bulkAllocUI.close()
	s.sendUIFormClose(ui.BulkAllocFormID)
}

func (s *GameSession) refreshBulkAllocPanelInPlace(clearInputs bool) {
	if s.player == nil {
		return
	}

	s.player.mu.RLock()
	sp := *s.player.ActiveStatPoints()
	eqBonus := s.player.Build.EquipmentBonus
	s.player.mu.RUnlock()

	currentStats := [5]int16{sp.Strength, sp.Defense, sp.Vitality, sp.Intellect, sp.Agility}
	bonusStats := [5]int16{eqBonus.Strength, eqBonus.Defense, eqBonus.Vitality, eqBonus.Intellect, eqBonus.Agility}

	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(ui.BulkAllocFormBase)
	pkt.AddShort(1)
	pkt.AddString("批量加点_@确定_@返回")

	pkt.AddInt(ui.BulkAllocInfoLabel)
	pkt.AddShort(1)
	pkt.AddString(fmt.Sprintf("9剩余潜能点数：%d", sp.UnassignedPoints))

	for i, statVal := range currentStats {
		pkt.AddInt(ui.BulkAllocStrLabel + int32(i))
		pkt.AddShort(1)
		if bonusStats[i] > 0 {
			pkt.AddString(fmt.Sprintf("9%s(当前:%d+%d)", bulkAllocStatTitles[i], statVal, bonusStats[i]))
		} else {
			pkt.AddString(fmt.Sprintf("9%s(当前:%d)", bulkAllocStatTitles[i], statVal))
		}
	}

	pkt.AddInt(ui.BulkAllocHintLabel)
	pkt.AddShort(1)
	pkt.AddString("0数字键或确定输入，点确认加点生效")

	if clearInputs {
		for i := 0; i < 5; i++ {
			pkt.AddInt(ui.BulkAllocStrInput + int32(i))
			pkt.AddShort(1)
			pkt.AddString("")
		}
	}

	pkt.AddInt(ui.BulkAllocActionTable)
	pkt.AddShort(1)
	pkt.AddString("9确认加点@21@1")

	pkt.AddInt(ui.BulkAllocClearBtn)
	pkt.AddShort(1)
	pkt.AddString("9清空重填")
	_ = s.SendPacket(pkt)
}

func (s *GameSession) handleBulkAllocTextBatch(pkt *protocol.Packet) {
	if !s.bulkAllocUI.pageOpen || len(pkt.Elements) < 3 {
		return
	}
	batchIdx, okBatch := pkt.GetInteger(1)
	count, okCount := pkt.GetInteger(2)
	if !okBatch || !okCount || batchIdx < 0 || count < 0 {
		return
	}
	for i := int64(0); i < count; i++ {
		idx := int(batchIdx)*5 + int(i)
		if idx < 0 || idx >= len(s.bulkAllocUI.pendingInputs) {
			continue
		}
		if val, ok := pkt.GetString(3 + int(i)); ok {
			s.bulkAllocUI.pendingInputs[idx] = val
		}
	}
}

func (s *GameSession) handleBulkAllocUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil || subCmd != 2 {
		return
	}
	if !s.bulkAllocUI.pageOpen {
		return
	}

	switch resourceID {
	case ui.BulkAllocSoftRight:
		s.closeBulkAllocPanel()
		s.sendCharacterAttributesPanel()
	case ui.BulkAllocClearBtn:
		s.bulkAllocUI.pendingInputs = [5]string{}
		s.refreshBulkAllocPanelInPlace(true)
	case ui.BulkAllocActionTable:
		action := extra
		if len(pkt.Elements) >= 4 {
			if eVal, ok := pkt.GetInteger(3); ok && (int32(eVal) == ui.BulkAllocActionConfirm || int32(eVal) == ui.BulkAllocActionClear) {
				action = int32(eVal)
			}
		}
		if action != ui.BulkAllocActionConfirm && action != ui.BulkAllocActionClear && len(pkt.Elements) >= 9 {
			if cellIdx, ok := pkt.GetInteger(8); ok {
				if cellIdx == 0 {
					action = ui.BulkAllocActionConfirm
				} else if cellIdx == 1 {
					action = ui.BulkAllocActionClear
				}
			}
		}

		switch action {
		case ui.BulkAllocActionClear:
			s.bulkAllocUI.pendingInputs = [5]string{}
			s.refreshBulkAllocPanelInPlace(true)
		case ui.BulkAllocActionConfirm:
			s.submitBulkAllocInputs()
		}
	}
}

func parseBulkAllocStatInputs(raw [5]string) ([5]int16, int32, error) {
	var vals [5]int16
	var total int32
	for i, text := range raw {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			continue
		}
		n, err := strconv.Atoi(trimmed)
		if err != nil || n < 0 || n > math.MaxInt16 {
			return [5]int16{}, 0, fmt.Errorf("%s输入点数格式无效", bulkAllocStatTitles[i])
		}
		vals[i] = int16(n)
		total += int32(n)
	}
	if total <= 0 {
		return [5]int16{}, 0, fmt.Errorf("请输入需要分配的属性点数")
	}
	return vals, total, nil
}

func (s *GameSession) submitBulkAllocInputs() {
	if s.player == nil {
		return
	}
	if s.battle != nil && s.battle.active {
		s.refreshBulkAllocPanelInPlace(false)
		s.SendFloatingNotice("战斗中无法进行批量加点")
		return
	}

	vals, total, err := parseBulkAllocStatInputs(s.bulkAllocUI.pendingInputs)
	if err != nil {
		s.refreshBulkAllocPanelInPlace(false)
		s.SendFloatingNotice(err.Error())
		return
	}

	s.player.mu.RLock()
	activeSpec := s.player.Build.ActiveSpec
	s.player.mu.RUnlock()

	if err := s.player.AllocatePoints(activeSpec, vals[0], vals[1], vals[2], vals[3], vals[4]); err != nil {
		s.refreshBulkAllocPanelInPlace(false)
		s.SendFloatingNotice(err.Error())
		return
	}

	s.player.mu.RLock()
	remaining := s.player.ActiveStatPoints().UnassignedPoints
	s.player.mu.RUnlock()

	s.closeBulkAllocPanel()
	_ = s.SavePlayer()
	s.sendCharacterAttributesPanel()
	s.SyncVitals()

	notice := fmt.Sprintf("批量加点成功！共分配 %d 点，当前剩余潜能点 %d。", total, remaining)
	s.SendFloatingNotice(notice)
	s.SendSystemNotice(notice)
}
