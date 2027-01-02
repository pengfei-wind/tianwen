package app

import (
	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/panel"
	"tw_wind/lib/protocol"
)

// 业务 UI 面板交互桥接，具体实现位于 lib/panel
var (
	_ npc.ForgeMenuBridge      = (*GameSession)(nil)
	_ npc.WingExpertMenuBridge = (*GameSession)(nil)
	_ npc.EquipCraftBridge     = (*GameSession)(nil)
)

var panelEnv = panel.NewEnv[*GameSession]()

func init() {
	panelEnv.GetStore = getGlobalStore
	panelEnv.FindOnlinePlayerByID = func(charID int32) (*Player, bool) {
		if OnlinePlayers == nil {
			return nil, false
		}
		return OnlinePlayers.FindPlayerByCharID(charID)
	}
	panelEnv.FindOnlinePlayerByName = func(name string) (*Player, bool) {
		if OnlinePlayers == nil {
			return nil, false
		}
		return OnlinePlayers.FindPlayerByName(name)
	}
	panelEnv.FindSceneSessionByID = func(charID int32) (*GameSession, bool) {
		return GlobalSceneHub.GetSession(charID)
	}
	panelEnv.FindScenePlayerByName = func(name string) (*Player, bool) {
		if entry, ok := GlobalSceneHub.FindEntryByName(name); ok && entry.Session() != nil && entry.Session().player != nil {
			return entry.Session().player, true
		}
		return nil, false
	}
	panelEnv.FindOnlineSessionFor = func(target *Player) (*GameSession, bool) {
		if target == nil || OnlinePlayers == nil {
			return nil, false
		}
		OnlinePlayers.mu.RLock()
		defer OnlinePlayers.mu.RUnlock()
		if target.AccountID > 0 {
			if sess := OnlinePlayers.sessions[target.AccountID]; sess != nil && !sess.isClosed() {
				if sess.player == target || (target.CharID > 0 && sess.player != nil && sess.player.CharID == target.CharID) {
					return sess, true
				}
			}
		}
		for _, sess := range OnlinePlayers.sessions {
			if sess != nil && !sess.isClosed() && sess.player != nil &&
				((target.CharID > 0 && sess.player.CharID == target.CharID) || sess.player == target) {
				return sess, true
			}
		}
		return nil, false
	}
	panelEnv.ListOnlineSessions = func() []*GameSession {
		if OnlinePlayers == nil {
			return nil
		}
		OnlinePlayers.mu.RLock()
		defer OnlinePlayers.mu.RUnlock()
		out := make([]*GameSession, 0, len(OnlinePlayers.sessions))
		for _, sess := range OnlinePlayers.sessions {
			out = append(out, sess)
		}
		return out
	}
	panelEnv.ListOnlinePlayers = func() []*Player {
		if OnlinePlayers == nil {
			return nil
		}
		return OnlinePlayers.ListOnlinePlayers()
	}
	panelEnv.RemoveOfflineFriend = removeFriendFromOfflineRecord
	panelEnv.BroadcastPlayerTrumpet = func(sender string, vipLevel int8, msg string) int {
		if OnlinePlayers == nil {
			return 0
		}
		return OnlinePlayers.BroadcastPlayerTrumpet(sender, vipLevel, msg)
	}
	panelEnv.ResolveItemDetail = resolveItemDetail
}

func (s *GameSession) NPCSession() npc.SessionBridge { return s }
func (s *GameSession) PanelState() *panel.State      { return &s.panelUI }
func (s *GameSession) SendFriendNotice(msg string)   { s.sendFriendNotice(msg) }
func (s *GameSession) SendTaskDialog(npcID int16, idx int8, optType int8, text string) {
	s.sendTaskDialogPacket(npcID, idx, optType, text)
}
func (s *GameSession) SendItemDetail(protoID int32, desc string) {
	s.sendItemDetailPacket(protoID, desc)
}
func (s *GameSession) SendItemSync(item *Item, slotTag int8, gridSlot int16) {
	s.sendItemSyncPacket(item, slotTag, gridSlot)
}
func (s *GameSession) BuildItemSyncPacket(subCmd int8, item *Item, slotTag int8, gridSlot int16, priceOverride int32, useReserve *bool) *protocol.Packet {
	return s.buildItemSyncPacket(subCmd, item, slotTag, gridSlot, priceOverride, useReserve)
}
func (s *GameSession) SendInventoryRemove(instanceID int64) { s.sendInventoryRemovePacket(instanceID) }
func (s *GameSession) SendUIFormOpen(formID int32, uiFile string, uiBytes []byte, menus ...string) {
	s.sendUIFormOpen(formID, uiFile, uiBytes, menus...)
}
func (s *GameSession) SendUIFormClose(formID int32)           { s.sendUIFormClose(formID) }
func (s *GameSession) SendUIText(resID int32, text string)    { s.sendUIText(resID, text) }
func (s *GameSession) SendCharacterAttributesPanel()          { s.sendCharacterAttributesPanel() }
func (s *GameSession) SendPlayerPets()                        { s.sendPlayerPets() }
func (s *GameSession) SyncSceneRealmBadge()                   { s.syncSceneRealmBadge() }
func (s *GameSession) CloseMutuallyExclusivePanels()          { s.closeMutuallyExclusivePanels() }
func (s *GameSession) ClearAllPendingNPCDialogs()             { s.clearAllPendingNPCDialogs() }
func (s *GameSession) ClearAllPendingNPCDialogsExcept(k bool) { s.clearAllPendingNPCDialogsExcept(k) }
func (s *GameSession) ClearSilverFallbackConfirm()            { s.clearSilverFallbackConfirm() }
func (s *GameSession) ClearRemovedItemRefs(id int64)          { s.clearRemovedItemRefs(id) }
func (s *GameSession) ClearMohunInspectState()                { s.clearMohunInspectState() }
func (s *GameSession) TrySpendCoins(actionKey string, cost int64, actionDesc string) (int64, int64, bool) {
	return s.trySpendCoins(actionKey, cost, actionDesc)
}
func (s *GameSession) HandleFriendRequest(targetID int32, targetName string) {
	s.handleFriendRequest(targetID, targetName)
}
func (s *GameSession) HandleTeamInvite(selfID, targetID int32) { s.handleTeamInvite(selfID, targetID) }
func (s *GameSession) OpenNativeWarehouseForm()                { s.openNativeWarehouseForm() }

func BuildAdvancedCurrencyRows(p *Player) ([]panel.AdvancedCurrencyRow, []panel.AdvancedCurrencyRow) {
	return panel.BuildAdvancedCurrencyRows(p)
}

func FormatAdvancedTabBody(p *Player, tab int) string {
	return panel.FormatAdvancedTabBody(p, tab)
}

func VipFreeTrumpetQuota(vip int8) int32 {
	return panel.VipFreeTrumpetQuota(vip)
}

func VipWelfareRewards(vip int8) (reserve int64, crystals int32, cultivation int32) {
	return panel.VipWelfareRewards(vip)
}

func VipTongbaoReward(vip int8) int32 {
	return panel.VipTongbaoReward(vip)
}

func VipOfflineRewards(vip int8, level int8, minutes int32) (exp int64, reserve int64) {
	return panel.VipOfflineRewards(vip, level, minutes)
}

func resolveItemClientProtoID(it *Item) int32 {
	return panel.ResolveItemClientProtoID(it)
}

func formatInventoryGridCells(grid []*Item, tag int) string {
	return panel.FormatInventoryGridCells(grid, tag)
}

func resolveBagGridClick(pkt *protocol.Packet, extra int32, grid []*Item, findByID func(int64) (*Item, int16, bool)) (*Item, int32) {
	return panel.ResolveBagGridClick(pkt, extra, grid, findByID)
}

func formatSilverFallbackConfirmPrompt(cost, curReserve int64, actionDesc, suffix string) string {
	return panel.FormatSilverFallbackConfirmPrompt(cost, curReserve, actionDesc, suffix)
}

func extractFirstTableAction(pkt *protocol.Packet, extra int32, valid func(int32) bool, fromCell func(int64) int32) int32 {
	return panel.ExtractFirstTableAction(pkt, extra, valid, fromCell)
}

func forgeBagRowCount(p *Player) int {
	return panel.ForgeBagRowCount(p)
}

func forgeTitleColorDigit(quality int8) int {
	return panel.ForgeTitleColorDigit(quality)
}

func (s *GameSession) OpenAdvancedPanel() bool {
	return panelEnv.OpenAdvancedPanel(s)
}

func (s *GameSession) OpenAdvancedPanelOnTab(tab int) bool {
	return panelEnv.OpenAdvancedPanelOnTab(s, tab)
}

func (s *GameSession) OpenGiftPanel(target *Player) bool {
	return panelEnv.OpenGiftPanel(s, target)
}

func (s *GameSession) refreshAdvancedPanelInPlace() {
	panelEnv.RefreshAdvancedPanelInPlace(s)
}

func (s *GameSession) OpenBulkAllocPanel() {
	panelEnv.OpenBulkAllocPanel(s)
}

func (s *GameSession) OpenPetMountPanel(tab int) bool {
	return panelEnv.OpenPetMountPanel(s, tab)
}

func (s *GameSession) OpenSeePlayerPanel(targetID int32, targetName string) bool {
	return panelEnv.OpenSeePlayerPanel(s, targetID, targetName)
}

func (s *GameSession) OpenStatRespecPanel() {
	panelEnv.OpenStatRespecPanel(s)
}

func (s *GameSession) handleStatRespec(pkt *protocol.Packet) {
	panelEnv.HandleStatRespec(s, pkt)
}

func (s *GameSession) useStatRespecPill(instanceID int64) {
	panelEnv.UseStatRespecPill(s, instanceID)
}

func (s *GameSession) OpenVipPanel() {
	panelEnv.OpenVipPanel(s)
}

// OpenPowerRankPanel 打开实力排行榜窗体（Form 246）
func (s *GameSession) OpenPowerRankPanel() bool {
	return panelEnv.OpenPowerRankPanel(s)
}

func (s *GameSession) OpenForgeWorkshop(npcDef *npc.Definition) bool {
	return panelEnv.OpenForgeWorkshop(s, npcDef)
}

func (s *GameSession) OpenWingExpertWorkshop(npcDef *npc.Definition) bool {
	return panelEnv.OpenWingExpertWorkshop(s, npcDef)
}

func (s *GameSession) resolveInspectTargetPlayer(charID int32, name string) *Player {
	return panelEnv.ResolveInspectTargetPlayer(s, charID, name)
}

func findOnlineSessionForPlayer(target *Player) *GameSession {
	return panelEnv.FindOnlineSessionForPlayer(target)
}

func formatSeePlayerTalismanNoticeText(target *Player) string {
	return panel.FormatSeePlayerTalismanNoticeText(target)
}

func newSeePlayerEquipPhotoPacket(target *Player) *protocol.Packet {
	return panel.NewSeePlayerEquipPhotoPacket(target)
}

func (s *GameSession) clearRemovedBagSelectionRefs(removedID int64) {
	panelEnv.ClearRemovedBagSelectionRefs(s, removedID)
}

func (s *GameSession) rollbackGiftItem(item *Item, origSlot int16, oldInstanceID int64) {
	panelEnv.RollbackGiftItem(s, item, origSlot, oldInstanceID)
}

func (s *GameSession) rollbackGiftMaterialItem(item *Item, origSlot int16, oldInstanceID int64) {
	panelEnv.RollbackGiftMaterialItem(s, item, origSlot, oldInstanceID)
}

func formatGiftItemLabel(item *Item) string {
	return panel.FormatGiftItemLabel(item)
}

func (s *GameSession) renderEquipAppendBagCells() string {
	return panelEnv.RenderEquipAppendBagCells(s)
}

func (s *GameSession) effectiveVipLevel() int8 {
	return panelEnv.EffectiveVipLevel(s)
}

func (s *GameSession) handlePlayerTrumpetChat(message string) {
	panelEnv.HandlePlayerTrumpetChat(s, message)
}

func (s *GameSession) handleVipTaskDialog(idxTask int8) {
	panelEnv.HandleVipTaskDialog(s, idxTask)
}

func (s *GameSession) OpenForgeMenu(npcID int32) {
	panelEnv.OpenForgeMenu(s, npcID)
}

func (s *GameSession) OpenAppraiseMasterMenu(npcID int32) {
	panelEnv.OpenAppraiseMasterMenu(s, npcID)
}

func (s *GameSession) handleForgeDialog(idxTask int8) {
	panelEnv.HandleForgeDialog(s, idxTask)
}

func (s *GameSession) sendForgeItemDetail(item *Item) {
	panelEnv.SendForgeItemDetail(s, item)
}

func (s *GameSession) buildForgeBagGridCells() []*Item {
	return panelEnv.BuildForgeBagGridCells(s)
}

func (s *GameSession) OpenWingExpertMenu(npcID int32) {
	panelEnv.OpenWingExpertMenu(s, npcID)
}

func (s *GameSession) handleWingExpertDialog(idxTask int8) {
	panelEnv.HandleWingExpertDialog(s, idxTask)
}

func (s *GameSession) OpenWingReforgePanel(npcID int32) {
	panelEnv.OpenWingReforgePanel(s, npcID)
}

func (s *GameSession) OpenCostumeReforgeMenu(npcID int32) {
	panelEnv.OpenCostumeReforgeMenu(s, npcID)
}

func (s *GameSession) handleCostumeReforgeDialog(idxTask int8) {
	panelEnv.HandleCostumeReforgeDialog(s, idxTask)
}

func (s *GameSession) OpenCostumeReforgePanel(npcID int32) {
	panelEnv.OpenCostumeReforgePanel(s, npcID)
}

func (s *GameSession) OpenEquipCraftMenu(npcID int32) {
	panelEnv.OpenEquipCraftMenu(s, npcID)
}

func (s *GameSession) handleEquipCraftDialog(idxTask int8) {
	panelEnv.HandleEquipCraftDialog(s, idxTask)
}

func (s *GameSession) OpenEquipAppendPanel(npcID int32) {
	panelEnv.OpenEquipAppendPanel(s, npcID)
}

func (s *GameSession) OpenWingAppendPanel(npcID int32) {
	panelEnv.OpenWingAppendPanel(s, npcID)
}

func (s *GameSession) OpenEquipSocketPanel(equipID int64) {
	panelEnv.OpenEquipSocketPanel(s, equipID)
}

func (s *GameSession) handleEquipSocketDialog(idxTask int8) {
	panelEnv.HandleEquipSocketDialog(s, idxTask)
}

func (s *GameSession) OpenInlayPanel(equipInstanceID int64) {
	s.handleOpenInlayPanel(equipInstanceID)
}

func (s *GameSession) sendFireEssenceTemplateDetail(tpl *config.MaterialTemplate) {
	panelEnv.SendFireEssenceTemplateDetail(s, tpl)
}
