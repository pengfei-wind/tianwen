package app

import (
	"fmt"
	"log"
	"math"

	"tw_wind/lib/protocol"
)

const (
	// StatRespecPillTemplateID 背包道具洗髓丹模板编号
	StatRespecPillTemplateID int32 = 3000001
	// StatRespecFormID 客户端原生人物洗点窗体编号
	StatRespecFormID int32 = 122
	// StatRespecMenuResource 人物属性面板洗点按钮对应的动态表单资源编号
	StatRespecMenuResource int32 = 122099
	// StatRespecModeCode 客户端区分人物洗点面板的功能标识
	StatRespecModeCode int16 = 2838
	// StatRespecUnitCost 人物洗点每改动 1 点消耗的货币数量（优先扣除储备金，不足补银两）
	StatRespecUnitCost int64 = 100000
	// StatRespecClientDisplayUnitCost 下发给客户端 2403/1 的单点费用展示上限（受客户端 ay/short 读取约束）
	StatRespecClientDisplayUnitCost int16 = 32767
)

// ActiveStatPoints 返回当前激活方案对应的潜能分配结构
func (p *Player) ActiveStatPoints() *StatPoints {
	if p == nil {
		return nil
	}
	if p.Build.ActiveSpec == 1 {
		return &p.Build.BuildTwo
	}
	return &p.Build.BuildOne
}

// CalcStatRespecChangedPoints 计算本次洗点向下收回的总点数（与客户端 v.g 保持一致）
func CalcStatRespecChangedPoints(oldSP StatPoints, str, def, vit, intel, agi int16) int16 {
	var changed int32
	if oldSP.Strength > str {
		changed += int32(oldSP.Strength - str)
	}
	if oldSP.Defense > def {
		changed += int32(oldSP.Defense - def)
	}
	if oldSP.Vitality > vit {
		changed += int32(oldSP.Vitality - vit)
	}
	if oldSP.Intellect > intel {
		changed += int32(oldSP.Intellect - intel)
	}
	if oldSP.Agility > agi {
		changed += int32(oldSP.Agility - agi)
	}
	return int16(changed)
}

// ResetAllocatedPoints 将当前方案全部已分配属性点退回未分配潜能点
func (p *Player) ResetAllocatedPoints() (int16, bool) {
	if p == nil {
		return 0, false
	}
	p.mu.Lock()
	sp := p.ActiveStatPoints()
	if sp == nil {
		p.mu.Unlock()
		return 0, false
	}
	allocated := sp.Strength + sp.Defense + sp.Vitality + sp.Intellect + sp.Agility
	if allocated <= 0 {
		p.mu.Unlock()
		return 0, false
	}
	sp.UnassignedPoints += allocated
	sp.Strength = 0
	sp.Defense = 0
	sp.Vitality = 0
	sp.Intellect = 0
	sp.Agility = 0
	p.mu.Unlock()

	p.RecalculateStats()
	return allocated, true
}

// ApplyStatRespec 校验并应用人物洗点后的五维与剩余潜能点分配（不扣费版本）
func (p *Player) ApplyStatRespec(str, def, vit, intel, agi, unassigned int16) error {
	_, _, _, _, err := p.ApplyStatRespecWithCost(str, def, vit, intel, agi, unassigned, 0)
	return err
}

// ApplyStatRespecWithCost 校验洗点方案并按单点费用优先扣除储备金后应用五维重分配
func (p *Player) ApplyStatRespecWithCost(str, def, vit, intel, agi, unassigned int16, unitCost int64) (changedPoints int16, totalCost int64, usedReserve int64, usedSilver int64, err error) {
	if p == nil {
		return 0, 0, 0, 0, fmt.Errorf("角色状态异常，无法洗点")
	}
	if str < 0 || def < 0 || vit < 0 || intel < 0 || agi < 0 || unassigned < 0 {
		return 0, 0, 0, 0, fmt.Errorf("洗点参数非法，属性点不能小于 0")
	}

	p.mu.Lock()
	sp := p.ActiveStatPoints()
	if sp == nil {
		p.mu.Unlock()
		return 0, 0, 0, 0, fmt.Errorf("角色潜能方案异常")
	}
	oldTotal := int32(sp.Strength) + int32(sp.Defense) + int32(sp.Vitality) +
		int32(sp.Intellect) + int32(sp.Agility) + int32(sp.UnassignedPoints)
	newTotal := int32(str) + int32(def) + int32(vit) +
		int32(intel) + int32(agi) + int32(unassigned)
	if newTotal != oldTotal {
		p.mu.Unlock()
		return 0, 0, 0, 0, fmt.Errorf("洗点总点数不匹配，请重新操作")
	}
	if sp.Strength == str && sp.Defense == def && sp.Vitality == vit &&
		sp.Intellect == intel && sp.Agility == agi && sp.UnassignedPoints == unassigned {
		p.mu.Unlock()
		return 0, 0, 0, 0, fmt.Errorf("未检测到属性点变化")
	}

	changedPoints = CalcStatRespecChangedPoints(*sp, str, def, vit, intel, agi)
	if unitCost > 0 && changedPoints > 0 {
		totalCost = int64(changedPoints) * unitCost
		var ok bool
		usedReserve, usedSilver, _, ok = p.SpendCoinWithReserveFirst(totalCost, true)
		if !ok {
			reserve := p.Wealth.ReserveCoins
			silver := p.Wealth.SilverCoins
			p.mu.Unlock()
			return 0, totalCost, 0, 0, fmt.Errorf("资金不足！本次洗点改动 %d 点需消耗 %d（当前储备金 %d，银两 %d）",
				changedPoints, totalCost, reserve, silver)
		}
	}

	sp.Strength = str
	sp.Defense = def
	sp.Vitality = vit
	sp.Intellect = intel
	sp.Agility = agi
	sp.UnassignedPoints = unassigned
	p.mu.Unlock()

	p.RecalculateStats()
	return changedPoints, totalCost, usedReserve, usedSilver, nil
}

// OpenStatRespecPanel 打开客户端原生人物洗点界面（Form 122）并同步当前五维与潜能点
func (s *GameSession) OpenStatRespecPanel() {
	if s == nil || s.player == nil {
		return
	}
	if s.battle != nil && s.battle.active {
		s.SendFloatingNotice("战斗中无法进行洗点操作")
		return
	}

	s.player.mu.RLock()
	x := s.player.X
	y := s.player.Y
	charID := s.player.CharID
	s.player.mu.RUnlock()

	openPkt := protocol.NewPacket(protocol.OpCameraAnchor)
	openPkt.AddInt(0)
	openPkt.AddInt(charID)
	openPkt.AddShort(x)
	openPkt.AddShort(StatRespecModeCode)
	openPkt.AddShort(y)
	openPkt.AddInt(StatRespecFormID)
	openPkt.AddShort(186)
	_ = s.SendPacket(openPkt)

	s.sendStatRespecSnapshot()
	s.SendSystemNotice("人物洗点每改动 1 点消耗 100000，优先扣除储备金，不足部分扣除银两。")
}

// sendStatRespecSnapshot 下发人物洗点初始数据（OpCode 2403 SubCmd 1）
func (s *GameSession) sendStatRespecSnapshot() {
	if s == nil || s.player == nil {
		return
	}
	s.player.mu.RLock()
	sp := *s.player.ActiveStatPoints()
	s.player.mu.RUnlock()

	pkt := protocol.NewPacket(protocol.OpStatRespec)
	pkt.AddByte(1)
	pkt.AddShort(sp.Strength)
	pkt.AddShort(sp.Defense)
	pkt.AddShort(sp.Vitality)
	pkt.AddShort(sp.Intellect)
	pkt.AddShort(sp.Agility)
	pkt.AddShort(sp.UnassignedPoints)
	pkt.AddShort(StatRespecClientDisplayUnitCost)
	pkt.AddInt(math.MaxInt32)
	_ = s.SendPacket(pkt)
}

// handleStatRespec 处理人物洗点请求（OpCode 2403）
func (s *GameSession) handleStatRespec(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || len(pkt.Elements) == 0 {
		return
	}
	subCmd, ok := pkt.GetInteger(0)
	if !ok {
		return
	}

	switch subCmd {
	case 1:
		s.sendStatRespecSnapshot()
	case 2:
		if s.battle != nil && s.battle.active {
			s.sendStatRespecResult(3, "战斗中无法洗点")
			return
		}
		if len(pkt.Elements) < 7 {
			s.sendStatRespecResult(3, "洗点数据格式错误")
			return
		}
		vStr, ok1 := pkt.GetInteger(1)
		vDef, ok2 := pkt.GetInteger(2)
		vVit, ok3 := pkt.GetInteger(3)
		vInt, ok4 := pkt.GetInteger(4)
		vAgi, ok5 := pkt.GetInteger(5)
		vUn, ok6 := pkt.GetInteger(6)
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
			s.sendStatRespecResult(3, "洗点数值解析失败")
			return
		}

		changedPoints, totalCost, usedReserve, usedSilver, err := s.player.ApplyStatRespecWithCost(
			int16(vStr), int16(vDef), int16(vVit), int16(vInt), int16(vAgi), int16(vUn),
			StatRespecUnitCost,
		)
		if err != nil {
			s.sendStatRespecResult(3, err.Error())
			return
		}

		s.SyncWealth()
		s.SyncVitals()
		msg := formatStatRespecSuccessMessage(changedPoints, totalCost, usedReserve, usedSilver)
		s.sendStatRespecResult(2, msg)
		log.Printf("[respec] 玩家 %s 完成洗点: 攻=%d 防=%d 血=%d 灵=%d 敏=%d 剩余=%d 改动=%d 消耗储备=%d 银两=%d",
			s.player.Name, vStr, vDef, vVit, vInt, vAgi, vUn, changedPoints, usedReserve, usedSilver)
	}
}

func formatStatRespecSuccessMessage(changedPoints int16, totalCost, usedReserve, usedSilver int64) string {
	if totalCost <= 0 {
		return "洗点成功！属性点已重新分配。"
	}
	if usedSilver > 0 && usedReserve > 0 {
		return fmt.Sprintf("洗点成功！改动 %d 点，共消耗储备金 %d、银两 %d。", changedPoints, usedReserve, usedSilver)
	}
	if usedSilver > 0 {
		return fmt.Sprintf("洗点成功！改动 %d 点，共消耗银两 %d。", changedPoints, usedSilver)
	}
	return fmt.Sprintf("洗点成功！改动 %d 点，共消耗储备金 %d。", changedPoints, usedReserve)
}

func (s *GameSession) sendStatRespecResult(subCmd int8, msg string) {
	pkt := protocol.NewPacket(protocol.OpStatRespec)
	pkt.AddByte(subCmd)
	pkt.AddString(msg)
	_ = s.SendPacket(pkt)
}

// useStatRespecPill 使用背包中的洗髓丹重置当前全部已分配属性点
func (s *GameSession) useStatRespecPill(instanceID int64) {
	if s == nil || s.player == nil {
		return
	}
	if s.battle != nil && s.battle.active {
		s.SendFloatingNotice("战斗中无法使用洗髓丹")
		return
	}

	item, bagSlot, ok := s.player.FindBagItem(instanceID)
	if !ok || item == nil || item.TemplateID != StatRespecPillTemplateID {
		s.SendFloatingNotice("未找到可用的洗髓丹")
		return
	}

	refunded, changed := s.player.ResetAllocatedPoints()
	if !changed {
		s.SendFloatingNotice("当前尚未分配任何属性点，无需使用洗髓丹")
		return
	}

	var removedID int64
	var updatedItem *Item
	var updatedGrid int16
	s.player.Bag.mu.Lock()
	if cur := s.player.Bag.Slots[bagSlot]; cur != nil && (cur.InstanceID == instanceID || int32(cur.InstanceID) == int32(instanceID)) {
		if cur.Count > 1 {
			cur.Count--
			updatedItem = cur
			updatedGrid = bagSlot - 1
			if updatedGrid < 0 {
				updatedGrid = 0
			}
		} else {
			delete(s.player.Bag.Slots, bagSlot)
			removedID = cur.InstanceID
		}
	}
	s.player.Bag.mu.Unlock()

	if removedID > 0 {
		ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
		ackPkt.AddShort(3)
		ackPkt.AddInt(int32(removedID))
		_ = s.SendPacket(ackPkt)
	} else if updatedItem != nil {
		s.sendItemSyncPacket(updatedItem, 0, updatedGrid)
	}

	_ = s.SavePlayer()
	s.sendCharacterAttributesPanel()
	s.SyncVitals()
	notice := fmt.Sprintf("使用【洗髓丹】成功，已重置 %d 点已分配属性点！", refunded)
	s.SendFloatingNotice(notice)
	s.SendSystemNotice(notice)
}
