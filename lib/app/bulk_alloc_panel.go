package app

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"

	"tw_wind/lib/protocol"
)

// Form 377 批量加点窗体及控件编号
const (
	BulkAllocFormID      int32 = 377
	BulkAllocFormBase    int32 = 377000
	BulkAllocInfoLabel   int32 = 377001
	BulkAllocStrLabel    int32 = 377002
	BulkAllocDefLabel    int32 = 377003
	BulkAllocVitLabel    int32 = 377004
	BulkAllocIntLabel    int32 = 377005
	BulkAllocAgiLabel    int32 = 377006
	BulkAllocHintLabel   int32 = 377007
	BulkAllocStrInput    int32 = 377011
	BulkAllocDefInput    int32 = 377012
	BulkAllocVitInput    int32 = 377013
	BulkAllocIntInput    int32 = 377014
	BulkAllocAgiInput    int32 = 377015
	BulkAllocSoftLeft    int32 = 377016
	BulkAllocSoftRight   int32 = 377017
	BulkAllocClearBtn    int32 = 377018
	BulkAllocActionTable int32 = 377060

	bulkAllocActionConfirm   int32 = 1
	bulkAllocActionClear     int32 = 2
	bulkAllocButtonTableFlag int32 = 1
	bulkAllocWidgetCount     byte  = 16
	bulkAllocNumericMode     byte  = 8
)

var bulkAllocStatLabels = [5]struct {
	widgetID int32
	title    string
}{
	{widgetID: BulkAllocStrLabel, title: "力量"},
	{widgetID: BulkAllocDefLabel, title: "防御"},
	{widgetID: BulkAllocVitLabel, title: "体力"},
	{widgetID: BulkAllocIntLabel, title: "智力"},
	{widgetID: BulkAllocAgiLabel, title: "敏捷"},
}

func bulkAllocRel(id int32) int8 {
	return int8(id - BulkAllocFormBase)
}

func isBulkAllocFormResource(resourceID int32) bool {
	return resourceID == BulkAllocFormID || (resourceID >= BulkAllocFormBase && resourceID < BulkAllocFormBase+1000)
}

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

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(BulkAllocFormID)
	_ = s.SendPacket(closeOld)

	uiBytes := BuildBulkAllocUI()
	zipBytes := ZipStoredBytes("377.ui", uiBytes)

	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(BulkAllocFormID)
	openPkt.AddByte(0)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(bulkAllocPlainFlagsPacket())
	s.refreshBulkAllocPanelInPlace(true)
}

func (s *GameSession) closeBulkAllocPanel() {
	s.bulkAllocUI.close()
	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(5)
	closePkt.AddInt(BulkAllocFormID)
	_ = s.SendPacket(closePkt)
}

// BuildBulkAllocUI 构建 Form 377 批量加点界面布局
func BuildBulkAllocUI() []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	writeUILabel(body, BulkAllocInfoLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 14, 28, 212, 18, uiFlagVisible, "剩余潜能点数：0")
	widgetCount++

	rowYs := [5]int16{54, 82, 110, 138, 166}
	for i := 0; i < 5; i++ {
		labelID := bulkAllocStatLabels[i].widgetID
		inputID := BulkAllocStrInput + int32(i)
		upID := BulkAllocActionTable
		if i > 0 {
			upID = inputID - 1
		}
		downID := BulkAllocActionTable
		if i < 4 {
			downID = inputID + 1
		}

		writeUILabel(body, labelID, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 14, rowYs[i]+2, 116, 18, uiFlagVisible, bulkAllocStatLabels[i].title)
		widgetCount++
		writeUITextBox(body, inputID, uiNoNeighbor, uiNoNeighbor, bulkAllocRel(upID), bulkAllocRel(downID), 134, rowYs[i], 88, 22, uiFlagButton, 5, bulkAllocNumericMode)
		widgetCount++
	}

	writeUILabel(body, BulkAllocHintLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 14, 198, 212, 18, uiFlagVisible, "数字键或确定输入，点确认加点生效")
	widgetCount++

	writeUITable(body, BulkAllocActionTable, uiNoNeighbor, bulkAllocRel(BulkAllocClearBtn), bulkAllocRel(BulkAllocAgiInput), bulkAllocRel(BulkAllocStrInput), 24, 224, 88, 24, []int16{88}, []int8{24}, uiFlagButton)
	widgetCount++
	writeUILabel(body, BulkAllocClearBtn, bulkAllocRel(BulkAllocActionTable), uiNoNeighbor, bulkAllocRel(BulkAllocAgiInput), bulkAllocRel(BulkAllocStrInput), 128, 224, 88, 24, uiFlagButton, "清空重填")
	widgetCount++

	writeUILabel(body, BulkAllocSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, BulkAllocSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	if widgetCount != bulkAllocWidgetCount {
		panic(fmt.Sprintf("unexpected bulk alloc widget count: %d", widgetCount))
	}

	out := new(bytes.Buffer)
	writeUIFormHeader(out, BulkAllocFormBase, 1, SkillFormWidth, SkillFormHeight, bulkAllocRel(BulkAllocStrInput), bulkAllocRel(BulkAllocSoftLeft), bulkAllocRel(BulkAllocSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

func bulkAllocPlainFlagsPacket() *protocol.Packet {
	plainLabels := []int32{
		BulkAllocInfoLabel,
		BulkAllocStrLabel,
		BulkAllocDefLabel,
		BulkAllocVitLabel,
		BulkAllocIntLabel,
		BulkAllocAgiLabel,
		BulkAllocHintLabel,
	}

	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(BulkAllocFormID)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(int8(len(plainLabels) + 3))
	for _, id := range plainLabels {
		pkt.AddInt(id)
		pkt.AddInt(skillPlainTextFlag)
		pkt.AddInt(1)
	}
	pkt.AddInt(BulkAllocActionTable)
	pkt.AddInt(bulkAllocButtonTableFlag)
	pkt.AddInt(1)
	pkt.AddInt(BulkAllocActionTable)
	pkt.AddInt(skillCenterAlignFlag)
	pkt.AddInt(1)
	pkt.AddInt(BulkAllocClearBtn)
	pkt.AddInt(skillCenterAlignFlag)
	pkt.AddInt(1)
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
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
	pkt.AddInt(BulkAllocFormBase)
	pkt.AddShort(1)
	pkt.AddString("批量加点_@确定_@返回")

	pkt.AddInt(BulkAllocInfoLabel)
	pkt.AddShort(1)
	pkt.AddString(fmt.Sprintf("9剩余潜能点数：%d", sp.UnassignedPoints))

	for i, statVal := range currentStats {
		pkt.AddInt(bulkAllocStatLabels[i].widgetID)
		pkt.AddShort(1)
		if bonusStats[i] > 0 {
			pkt.AddString(fmt.Sprintf("9%s(当前:%d+%d)", bulkAllocStatLabels[i].title, statVal, bonusStats[i]))
		} else {
			pkt.AddString(fmt.Sprintf("9%s(当前:%d)", bulkAllocStatLabels[i].title, statVal))
		}
	}

	pkt.AddInt(BulkAllocHintLabel)
	pkt.AddShort(1)
	pkt.AddString("0数字键或确定输入，点确认加点生效")

	if clearInputs {
		for i := 0; i < 5; i++ {
			pkt.AddInt(BulkAllocStrInput + int32(i))
			pkt.AddShort(1)
			pkt.AddString("")
		}
	}

	pkt.AddInt(BulkAllocActionTable)
	pkt.AddShort(1)
	pkt.AddString("9确认加点@21@1")

	pkt.AddInt(BulkAllocClearBtn)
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
	case BulkAllocSoftRight:
		s.closeBulkAllocPanel()
		s.sendCharacterAttributesPanel()
	case BulkAllocClearBtn:
		s.bulkAllocUI.pendingInputs = [5]string{}
		s.refreshBulkAllocPanelInPlace(true)
	case BulkAllocActionTable:
		action := extra
		if len(pkt.Elements) >= 4 {
			if eVal, ok := pkt.GetInteger(3); ok && (int32(eVal) == bulkAllocActionConfirm || int32(eVal) == bulkAllocActionClear) {
				action = int32(eVal)
			}
		}
		if action != bulkAllocActionConfirm && action != bulkAllocActionClear && len(pkt.Elements) >= 9 {
			if cellIdx, ok := pkt.GetInteger(8); ok {
				if cellIdx == 0 {
					action = bulkAllocActionConfirm
				} else if cellIdx == 1 {
					action = bulkAllocActionClear
				}
			}
		}

		switch action {
		case bulkAllocActionClear:
			s.bulkAllocUI.pendingInputs = [5]string{}
			s.refreshBulkAllocPanelInPlace(true)
		case bulkAllocActionConfirm:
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
			return [5]int16{}, 0, fmt.Errorf("%s输入点数格式无效", bulkAllocStatLabels[i].title)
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
