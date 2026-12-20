package app

import (
	"fmt"
	"log"
	"strconv"
	"strings"

	"tw_wind/lib/npc"
)

var _ npc.YunyouPotentialBridge = (*GameSession)(nil)

const (
	yunyouDialogNone     int8 = 0
	yunyouDialogExchange int8 = 1
)

type yunyouPotentialPanelState struct {
	pendingDialog int8
	npcID         int32
}

func (st *yunyouPotentialPanelState) reset() {
	if st == nil {
		return
	}
	st.pendingDialog = yunyouDialogNone
	st.npcID = 0
}

// MaxPotentialPointsForLevel 返回指定等级允许兑换的潜能点上限
func MaxPotentialPointsForLevel(level int8) int16 {
	if level < 1 {
		return 0
	}
	return int16(level)
}

// PotentialPointExpCost 返回兑换第 pointIndex 点潜能所需的经验（从 1 开始计数）
func PotentialPointExpCost(pointIndex int16) int64 {
	if pointIndex < 1 {
		return 0
	}
	refLevel := int(pointIndex)
	if refLevel > 119 {
		refLevel = 119
	}
	return ExperienceRequiredForLevel(refLevel) / 5
}

// PotentialPointsTotalExpCost 计算继续兑换 count 点潜能的总经验消耗
func PotentialPointsTotalExpCost(currentPotential, count int16) int64 {
	if count <= 0 {
		return 0
	}
	if currentPotential < 0 {
		currentPotential = 0
	}
	var total int64
	for i := int16(1); i <= count; i++ {
		total += PotentialPointExpCost(currentPotential + i)
	}
	return total
}

// MaxAffordablePotentialExchange 计算角色当前最多可兑换的潜能点数及总消耗经验
func (p *Player) MaxAffordablePotentialExchange() (maxCount int16, totalCost int64) {
	if p == nil {
		return 0, 0
	}
	p.mu.RLock()
	cur := p.PotentialPoints
	if cur < 0 {
		cur = 0
	}
	capLimit := MaxPotentialPointsForLevel(p.Level)
	expBal := p.Exp
	p.mu.RUnlock()

	if cur >= capLimit || expBal <= 0 {
		return 0, 0
	}
	remainCap := capLimit - cur
	for i := int16(1); i <= remainCap; i++ {
		stepCost := PotentialPointExpCost(cur + i)
		if expBal-totalCost < stepCost {
			break
		}
		totalCost += stepCost
		maxCount = i
	}
	return maxCount, totalCost
}

// ExchangeExpForPotential 消耗经验兑换自由潜能点
func (p *Player) ExchangeExpForPotential(count int16) (exchanged int16, expSpent int64, err error) {
	if p == nil {
		return 0, 0, fmt.Errorf("角色尚未就绪")
	}
	if count <= 0 {
		return 0, 0, fmt.Errorf("请输入大于 0 的数量")
	}

	p.mu.Lock()
	if p.PotentialPoints < 0 {
		p.PotentialPoints = 0
	}
	maxCap := MaxPotentialPointsForLevel(p.Level)
	if p.PotentialPoints >= maxCap {
		p.mu.Unlock()
		return 0, 0, fmt.Errorf("已达当前等级潜能上限")
	}
	remain := maxCap - p.PotentialPoints
	if count > remain {
		p.mu.Unlock()
		return 0, 0, fmt.Errorf("超出当前等级可兑换上限")
	}

	expCost := PotentialPointsTotalExpCost(p.PotentialPoints, count)
	if p.Exp < expCost {
		p.mu.Unlock()
		return 0, 0, fmt.Errorf("经验不足，需要 %d 经验", expCost)
	}

	p.Exp -= expCost
	p.PotentialPoints += count
	p.Build.BuildOne.UnassignedPoints += count
	if p.Build.SpecUnlocked {
		p.Build.BuildTwo.UnassignedPoints += count
	}
	p.mu.Unlock()

	p.RecalculateStats()
	return count, expCost, nil
}

// OpenYunyouPotentialMenu 打开云游真人潜能兑换弹窗
func (s *GameSession) OpenYunyouPotentialMenu(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	s.synthUI.pendingDialog = synthDialogNone
	s.synthUI.pendingBatchConsumableID = 0
	s.warehouseUI.reset()
	s.wingExpertUI.pendingDialog = wingExpertDialogNone
	s.equipCraftUI.pendingDialog = equipCraftDialogNone
	s.equipAppendUI.clearPendingDialog()
	s.forgeUI.pendingDialog = forgeDialogNone
	s.vipUI.pendingDialog = vipDialogNone
	s.clearSilverFallbackConfirm()

	s.yunyouUI.pendingDialog = yunyouDialogExchange
	if npcID > 0 {
		s.yunyouUI.npcID = npcID
	} else {
		s.yunyouUI.npcID = npc.YunyouNPCID
	}

	if s.player.PotentialPoints >= MaxPotentialPointsForLevel(s.player.Level) {
		s.sendTaskDialogPacket(0, 0, 1, "云游真人：此境潜能已满。")
		s.sendTaskDialogPacket(0, 1, 2, "再见。")
		s.sendTaskDialogPacket(0, 0, 100, "")
		return
	}

	s.sendTaskDialogPacket(0, 0, 1, "云游真人：请输入要兑换的潜能点数：")
	s.sendTaskDialogPacket(4, 0, 3, "")
	s.sendTaskDialogPacket(0, 1, 2, "兑换潜能")
	s.sendTaskDialogPacket(0, 2, 2, "全部兑换")
	s.sendTaskDialogPacket(0, 3, 2, "再见。")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) handleYunyouPotentialDialog(idxTask int8, rawInput string) {
	if s == nil || s.player == nil {
		return
	}
	if s.yunyouUI.pendingDialog != yunyouDialogExchange {
		s.yunyouUI.reset()
		return
	}

	if s.player.PotentialPoints >= MaxPotentialPointsForLevel(s.player.Level) {
		s.yunyouUI.reset()
		return
	}

	switch idxTask {
	case 1:
		trimmed := strings.TrimSpace(rawInput)
		qty := int16(1)
		if trimmed != "" {
			n, err := strconv.Atoi(trimmed)
			if err != nil || n <= 0 {
				s.yunyouUI.reset()
				s.SendFloatingNotice("请输入大于 0 的数量")
				return
			}
			if n > 32767 {
				n = 32767
			}
			qty = int16(n)
		}
		s.executeYunyouPotentialExchange(qty)
	case 2:
		maxCan, _ := s.player.MaxAffordablePotentialExchange()
		if maxCan <= 0 {
			s.yunyouUI.reset()
			nextCost := PotentialPointExpCost(s.player.PotentialPoints + 1)
			msg := fmt.Sprintf("经验不足，需要 %d 经验", nextCost)
			s.SendFloatingNotice(msg)
			s.SendSystemNotice(msg)
			return
		}
		s.executeYunyouPotentialExchange(maxCan)
	default:
		s.yunyouUI.reset()
	}
}

func (s *GameSession) executeYunyouPotentialExchange(count int16) {
	s.yunyouUI.reset()
	if s.battle != nil && s.battle.active {
		s.SendFloatingNotice("战斗中无法兑换潜能")
		return
	}

	exchanged, expSpent, err := s.player.ExchangeExpForPotential(count)
	if err != nil {
		s.SendFloatingNotice(err.Error())
		s.SendSystemNotice(err.Error())
		return
	}

	_ = s.SavePlayer()
	s.sendCharacterAttributesPanel()
	s.SyncVitals()

	msg := fmt.Sprintf("兑换成功，获得 %d 点潜能，消耗 %d 经验。", exchanged, expSpent)
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)
	log.Printf("[potential] 玩家 %s 兑换潜能点: +%d exp=%d total=%d",
		s.player.Name, exchanged, expSpent, s.player.PotentialPoints)
}
