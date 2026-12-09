package app

import (
	"fmt"
	"log"
	"strings"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

// ShopSilverConfirmDialogID 商店储备金不足二次确认弹窗 ID
const ShopSilverConfirmDialogID int32 = 360901

// handleMallPacket 处理仙晶商城请求（OpCode 1508）
func (s *GameSession) handleMallPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || pkt == nil {
		return
	}
	subVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	// SubCmd 5 请求仙晶商店货单
	if subVal == 5 {
		if err := npc.DispatchClick(s, 70026, 1); err != nil {
			log.Printf("[shop] 玩家 %s 查询商城失败: %v", s.player.Name, err)
		}
		return
	}
	// SubCmd 3 购买商品
	if subVal == 3 {
		protoVal, ok := pkt.GetInteger(2)
		if !ok {
			return
		}
		prototypeID := int32(protoVal)

		qtyVal, ok := pkt.GetInteger(3)
		if !ok || qtyVal <= 0 {
			qtyVal = 1
		}
		quantity := int32(qtyVal)

		log.Printf("[shop] 玩家 %s 商城购买: npc=70026 proto=%d qty=%d", s.player.Name, prototypeID, quantity)
		if err := npc.DispatchPurchase(s, 70026, prototypeID, quantity); err != nil {
			log.Printf("[shop] 玩家 %s 商城购买 %d 失败: %v", s.player.Name, prototypeID, err)
		}
	}
}

// handleShopPacket 处理 NPC 商店请求（OpCode 1033）
func (s *GameSession) handleShopPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	if len(pkt.Elements) < 2 {
		return
	}

	npcIDVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	npcID := int32(npcIDVal)

	action := int64(7)
	if a, ok := pkt.GetInteger(1); ok {
		action = a
	}

	// action == 7 或参数不足时打开商店货架
	if action == 7 || len(pkt.Elements) < 7 {
		if err := npc.DispatchClick(s, npcID, 1); err != nil {
			log.Printf("[shop] 玩家 %s 打开 NPC %d 商店失败: %v", s.player.Name, npcID, err)
		}
		return
	}

	protoVal, ok := pkt.GetInteger(5)
	if !ok {
		return
	}
	prototypeID := int32(protoVal)

	qtyVal, ok := pkt.GetInteger(6)
	if !ok {
		return
	}
	quantity := int32(qtyVal)

	log.Printf("[shop] 玩家 %s 商店购买: npc=%d proto=%d qty=%d", s.player.Name, npcID, prototypeID, quantity)
	if err := npc.DispatchPurchase(s, npcID, prototypeID, quantity); err != nil {
		log.Printf("[shop] 玩家 %s 购买 NPC %d 物品 %d 失败: %v", s.player.Name, npcID, prototypeID, err)
	}
}

// ArmSilverFallbackConfirm 记录等待二次确认银两补足的操作 key
func (s *GameSession) ArmSilverFallbackConfirm(actionKey string) {
	if s == nil {
		return
	}
	s.shopConfirm.silverConfirmKey = strings.TrimSpace(actionKey)
}

// ConsumeSilverFallbackConfirm 消费一次银两补足确认状态
func (s *GameSession) ConsumeSilverFallbackConfirm(actionKey string) bool {
	if s == nil {
		return false
	}
	key := strings.TrimSpace(actionKey)
	matched := key != "" && s.shopConfirm.silverConfirmKey == key
	s.clearSilverFallbackConfirm()
	return matched
}

func (s *GameSession) clearSilverFallbackConfirm() {
	if s == nil {
		return
	}
	s.shopConfirm.reset()
}

// PromptShopSilverFallback 弹出储备金与银两组合扣款确认框
func (s *GameSession) PromptShopSilverFallback(npcID, prototypeID, quantity int32, prompt string) {
	if s == nil {
		return
	}
	s.shopConfirm.shopPending = true
	s.shopConfirm.npcID = npcID
	s.shopConfirm.protoID = prototypeID
	s.shopConfirm.qty = quantity

	pkt := protocol.NewPacket(protocol.OpNPCDialog)
	pkt.AddByte(4)
	pkt.AddInt(ShopSilverConfirmDialogID)
	pkt.AddString(prompt)
	_ = s.SendPacket(pkt)
	s.SendSystemNotice(prompt)
}

func (s *GameSession) handleShopSilverConfirm() {
	if s == nil || s.player == nil || !s.shopConfirm.shopPending {
		return
	}
	npcID := s.shopConfirm.npcID
	protoID := s.shopConfirm.protoID
	qty := s.shopConfirm.qty
	s.clearSilverFallbackConfirm()

	confirmKey := fmt.Sprintf("shop:%d:%d:%d", npcID, protoID, qty)
	s.ArmSilverFallbackConfirm(confirmKey)
	if err := npc.DispatchPurchase(s, npcID, protoID, qty); err != nil {
		log.Printf("[shop] 玩家 %s 确认购买 NPC %d 物品 %d 失败: %v", s.player.Name, npcID, protoID, err)
	}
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

func (s *GameSession) trySpendCoins(actionKey string, cost int64, actionDesc string) (usedReserve, usedSilver int64, ok bool) {
	if s == nil || s.player == nil {
		return 0, 0, false
	}
	if cost <= 0 {
		return 0, 0, true
	}

	allowFallback := s.ConsumeSilverFallbackConfirm(actionKey)
	var needConfirm bool
	usedReserve, usedSilver, needConfirm, ok = s.player.SpendCoinWithReserveFirst(cost, allowFallback)
	if ok {
		return usedReserve, usedSilver, true
	}
	if needConfirm {
		curReserve := s.player.GetReserveCoins()
		if curReserve < 0 {
			curReserve = 0
		}
		needSilver := cost - curReserve
		if needSilver < 0 {
			needSilver = 0
		}
		s.ArmSilverFallbackConfirm(actionKey)
		var msg string
		if curReserve > 0 {
			msg = fmt.Sprintf("储备金不足（需 %d，当前仅有 %d），再次点击%s将使用 %d 储备金与 %d 银两替代抵扣！", cost, curReserve, actionDesc, curReserve, needSilver)
		} else {
			msg = fmt.Sprintf("储备金不足（需 %d，当前储备金为 0），再次点击%s将直接使用 %d 银两替代抵扣！", cost, actionDesc, needSilver)
		}
		s.SendSystemNotice(msg)
		s.SendFloatingNotice(msg)
		return 0, 0, false
	}

	msg := fmt.Sprintf("储备金与银两合计不足，%s需要 %d（当前储备金 %d，银两 %d）", actionDesc, cost, s.player.GetReserveCoins(), s.player.GetSilver())
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
	return 0, 0, false
}
