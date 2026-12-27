package app

import (
	"time"

	"tw_wind/lib/economy"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

// 商业、仓库与材料合成桥接，具体实现位于 lib/economy
const (
	ShopSilverConfirmDialogID        = economy.ShopSilverConfirmDialogID
	DefaultMaterialSynthStepInterval = economy.DefaultSynthStepInterval
)

// GetMaterialSynthStepInterval 返回当前生效的批量材料合成单步间隔
func GetMaterialSynthStepInterval() time.Duration {
	return economy.GetSynthStepInterval()
}

// SetMaterialSynthTimingForTest 替换材料合成节拍参数并返回恢复函数（测试用）
func SetMaterialSynthTimingForTest(stepInterval, unlockDelay time.Duration) func() {
	return economy.SetSynthTimingForTest(stepInterval, unlockDelay)
}

// SetMaterialSynthRollForTest 替换材料合成随机源并返回恢复函数（测试用）
func SetMaterialSynthRollForTest(fn func() int) func() {
	return economy.SetSynthRollForTest(fn)
}

var (
	_ economy.SessionBridge   = (*economySessionAdapter)(nil)
	_ npc.WarehouseBridge     = (*GameSession)(nil)
	_ npc.MaterialSynthBridge = (*GameSession)(nil)
)

type economySessionAdapter struct {
	s *GameSession
}

func (a *economySessionAdapter) LockSession()                  { a.s.mu.Lock() }
func (a *economySessionAdapter) UnlockSession()                { a.s.mu.Unlock() }
func (a *economySessionAdapter) IsClosed() bool                { return a.s.isClosed() }
func (a *economySessionAdapter) IsInWorld() bool               { return a.s.stage == StageInWorld }
func (a *economySessionAdapter) InBattle() bool                { return a.s.InBattle() }
func (a *economySessionAdapter) Player() *Player               { return a.s.player }
func (a *economySessionAdapter) NPCSession() npc.SessionBridge { return a.s }
func (a *economySessionAdapter) EffectiveVipLevel() int8       { return a.s.effectiveVipLevel() }
func (a *economySessionAdapter) RemoteShopNPCID() int32        { return a.s.panelUI.RemoteShopNPCID() }
func (a *economySessionAdapter) BuybackSynced() bool           { return a.s.buybackSynced }
func (a *economySessionAdapter) SetBuybackSynced(v bool)       { a.s.buybackSynced = v }
func (a *economySessionAdapter) ShopConfirmState() *economy.ShopConfirmState {
	return &a.s.shopConfirm
}
func (a *economySessionAdapter) WarehouseState() *economy.WarehouseState {
	return &a.s.warehouseUI
}
func (a *economySessionAdapter) SynthState() *economy.SynthState {
	return &a.s.synthUI
}
func (a *economySessionAdapter) ClearOtherPendingDialogs() {
	a.s.ClearOtherTaskDialogsForTower()
}
func (a *economySessionAdapter) ClearRemovedItemRefs(instanceID int64) {
	a.s.clearRemovedItemRefs(instanceID)
}
func (a *economySessionAdapter) SendPacket(pkt *protocol.Packet) error { return a.s.SendPacket(pkt) }
func (a *economySessionAdapter) SendSystemNotice(msg string)           { a.s.SendSystemNotice(msg) }
func (a *economySessionAdapter) SendFloatingNotice(msg string)         { a.s.SendFloatingNotice(msg) }
func (a *economySessionAdapter) SendNotice(msg string)                 { a.s.SendNotice(msg) }
func (a *economySessionAdapter) SendTaskDialog(npcID int16, idx int8, optType int8, text string) {
	a.s.sendTaskDialogPacket(npcID, idx, optType, text)
}
func (a *economySessionAdapter) SendConfirmDialog(dialogID int32, prompt string) {
	a.s.sendConfirmDialogPacket(dialogID, prompt)
}
func (a *economySessionAdapter) SendOpenNativeForm(formID int32, mode int16, subCmd int16) {
	a.s.sendOpenNativeFormPacket(formID, mode, subCmd)
}
func (a *economySessionAdapter) SendItemSync(item *Item, slotTag int8, gridSlot int16) {
	a.s.sendItemSyncPacket(item, slotTag, gridSlot)
}
func (a *economySessionAdapter) BuildItemSyncPacket(subCmd int8, item *Item, slotTag int8, gridSlot int16, priceOverride int32, useReserve *bool) *protocol.Packet {
	return a.s.buildItemSyncPacket(subCmd, item, slotTag, gridSlot, priceOverride, useReserve)
}
func (a *economySessionAdapter) SendInventoryRemove(instanceID int64) {
	a.s.sendInventoryRemovePacket(instanceID)
}
func (a *economySessionAdapter) SyncCurrencyOnly() { a.s.syncCurrencyOnly() }
func (a *economySessionAdapter) SyncWealth()       { a.s.SyncWealth() }
func (a *economySessionAdapter) SavePlayer() error { return a.s.SavePlayer() }

func (s *GameSession) sendInventoryRemovePacket(instanceID int64) {
	pkt := protocol.NewPacket(protocol.OpInventoryAction)
	pkt.AddShort(3)
	pkt.AddInt(int32(instanceID))
	_ = s.SendPacket(pkt)
}

func (s *GameSession) handleMallPacket(pkt *protocol.Packet) {
	economy.HandleMallPacket(&economySessionAdapter{s: s}, pkt)
}

func (s *GameSession) OpenTongBaoShop() bool {
	if s == nil {
		return false
	}
	return economy.OpenTongBaoShop(&economySessionAdapter{s: s})
}

func (s *GameSession) handleSpecialShopPacket(pkt *protocol.Packet) {
	if s == nil {
		return
	}
	economy.HandleSpecialShopPacket(&economySessionAdapter{s: s}, pkt)
}

func (s *GameSession) handleShopPacket(pkt *protocol.Packet) {
	economy.HandleShopPacket(&economySessionAdapter{s: s}, pkt)
}

func (s *GameSession) ArmSilverFallbackConfirm(actionKey string) {
	if s == nil {
		return
	}
	economy.ArmSilverFallbackConfirm(&economySessionAdapter{s: s}, actionKey)
}

func (s *GameSession) ConsumeSilverFallbackConfirm(actionKey string) bool {
	if s == nil {
		return false
	}
	return economy.ConsumeSilverFallbackConfirm(&economySessionAdapter{s: s}, actionKey)
}

func (s *GameSession) clearSilverFallbackConfirm() {
	if s == nil {
		return
	}
	economy.ClearSilverFallbackConfirm(&economySessionAdapter{s: s})
}

func (s *GameSession) PromptShopSilverFallback(npcID, prototypeID, quantity int32, prompt string) {
	if s == nil {
		return
	}
	economy.PromptShopSilverFallback(&economySessionAdapter{s: s}, npcID, prototypeID, quantity, prompt)
}

func (s *GameSession) handleShopSilverConfirm() {
	if s == nil {
		return
	}
	economy.HandleShopSilverConfirm(&economySessionAdapter{s: s})
}

func formatCoinSpendDesc(usedReserve, usedSilver int64) string {
	return economy.FormatCoinSpendDesc(usedReserve, usedSilver)
}

func (s *GameSession) trySpendCoins(actionKey string, cost int64, actionDesc string) (usedReserve, usedSilver int64, ok bool) {
	if s == nil {
		return 0, 0, false
	}
	return economy.TrySpendCoins(&economySessionAdapter{s: s}, actionKey, cost, actionDesc)
}

func (s *GameSession) syncShopBuybackOnce() {
	if s == nil {
		return
	}
	economy.SyncShopBuybackOnce(&economySessionAdapter{s: s})
}

func (s *GameSession) OpenWarehouseMenu(npcID int32) {
	if s == nil {
		return
	}
	economy.OpenWarehouseMenu(&economySessionAdapter{s: s}, npcID)
}

func (s *GameSession) handleWarehouseDialog(idxTask int8) {
	if s == nil {
		return
	}
	economy.HandleWarehouseDialog(&economySessionAdapter{s: s}, idxTask)
}

func (s *GameSession) openNativeWarehouseForm() {
	if s == nil {
		return
	}
	economy.OpenNativeWarehouseForm(&economySessionAdapter{s: s})
}

func (s *GameSession) handleWarehouseDepositItem(instanceID int64) {
	if s == nil {
		return
	}
	economy.HandleWarehouseDepositItem(&economySessionAdapter{s: s}, instanceID)
}

func (s *GameSession) handleWarehouseWithdrawItem(instanceID int64) {
	if s == nil {
		return
	}
	economy.HandleWarehouseWithdrawItem(&economySessionAdapter{s: s}, instanceID)
}

func (s *GameSession) handleWarehouseDepositSilver(amount int64) {
	if s == nil {
		return
	}
	economy.HandleWarehouseDepositSilver(&economySessionAdapter{s: s}, amount)
}

func (s *GameSession) handleWarehouseWithdrawSilver(amount int64) {
	if s == nil {
		return
	}
	economy.HandleWarehouseWithdrawSilver(&economySessionAdapter{s: s}, amount)
}

func (s *GameSession) handleWarehouseExpand() {
	if s == nil {
		return
	}
	economy.HandleWarehouseExpand(&economySessionAdapter{s: s})
}

func (s *GameSession) handleWarehouseOrganize() {
	if s == nil {
		return
	}
	economy.HandleWarehouseOrganize(&economySessionAdapter{s: s})
}

func (s *GameSession) cancelPendingSynth() {
	if s == nil {
		return
	}
	s.synthUI.CancelPending()
}

func (s *GameSession) OpenMaterialSynthMenu(npcID int32) {
	if s == nil {
		return
	}
	economy.OpenMaterialSynthMenu(&economySessionAdapter{s: s}, npcID)
}

func (s *GameSession) handleMaterialSynthDialog(idxTask int8, text string) {
	if s == nil {
		return
	}
	economy.HandleMaterialSynthDialog(&economySessionAdapter{s: s}, idxTask, text)
}

func (s *GameSession) handleMaterialSynth(pkt *protocol.Packet) {
	if s == nil {
		return
	}
	economy.HandleMaterialSynth(&economySessionAdapter{s: s}, pkt)
}
