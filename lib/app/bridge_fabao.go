package app

import (
	"tw_wind/config"
	"tw_wind/lib/fabao"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

// 法宝主界面与法宝大师工作台桥梁实现，具体实现位于 lib/fabao
var _ npc.FabaoMasterMenuBridge = (*GameSession)(nil)
var _ fabao.SessionBridge = (*fabaoSessionAdapter)(nil)

// BroadcastFabaoAppearance 向当前玩家与同场景玩家同步法宝地图环绕外观
func (s *GameSession) BroadcastFabaoAppearance() {
	if s == nil || s.player == nil {
		return
	}
	item, slot := s.player.DisplayedFabao()
	var pkt *protocol.Packet
	if item != nil && slot >= 0 {
		pkt = fabao.FloatingPacket(s.player.CharID, true, item.FabaoProtoID(), item.FabaoFloatingSpriteID())
	} else {
		pkt = fabao.FloatingPacket(s.player.CharID, false, 0, 0)
	}
	_ = s.SendPacket(pkt)
	for _, other := range GlobalSceneHub.ListOtherSessions(s.player.MapID, s.player.CharID) {
		if other != nil {
			_ = other.SendPacket(pkt)
		}
	}
}

// OpenFabaoPanel 打开人物法宝主界面（Form 223）
func (s *GameSession) OpenFabaoPanel() bool {
	if s == nil || s.player == nil {
		return false
	}
	return fabao.OpenPanel(&fabaoSessionAdapter{s: s}, &s.fabaoUI)
}

// OpenFabaoMasterMenu 打开法宝大师 Form 6 功能选择菜单
func (s *GameSession) OpenFabaoMasterMenu(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.OpenMasterMenu(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, npcID)
}

// OpenFabaoAppendPanel 打开法宝追加界面（Form 197）
func (s *GameSession) OpenFabaoAppendPanel(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.OpenMasterForm(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, fabao.AppendFormID, npcID)
}

// OpenFabaoReforgePanel 打开法宝洗炼界面（Form 198）
func (s *GameSession) OpenFabaoReforgePanel(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.OpenMasterForm(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, fabao.ReforgeFormID, npcID)
}

// OpenFabaoUpgradePanel 打开法宝升级界面（Form 199，集成升级、升品与开孔）
func (s *GameSession) OpenFabaoUpgradePanel(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.OpenMasterForm(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, fabao.UpgradeFormID, npcID)
}

func (s *GameSession) handleFabaoMasterDialog(idxTask int8) {
	if s == nil || s.player == nil {
		return
	}
	fabao.HandleMasterDialog(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, idxTask)
}

func (s *GameSession) handleFabaoUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.HandleUIForm(&fabaoSessionAdapter{s: s}, &s.fabaoUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleFabaoAppendUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.HandleAppendUIForm(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleFabaoReforgeUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.HandleReforgeUIForm(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleFabaoUpgradeUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.HandleUpgradeUIForm(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, pkt, subCmd, resourceID, extra)
}

type fabaoSessionAdapter struct {
	s *GameSession
}

func (a *fabaoSessionAdapter) toItemView(it *Item, isEquipped bool) *fabao.ItemView {
	if it == nil {
		return nil
	}
	it.SyncMetaFromTemplate()
	var effects []fabao.EffectEntry
	if len(it.FabaoEffects) > 0 {
		effects = make([]fabao.EffectEntry, len(it.FabaoEffects))
		copy(effects, it.FabaoEffects)
	}
	var skillName string
	if sk, ok := fabao.GetSkillSpec(it.FabaoSkillID); ok {
		skillName = sk.Name
	}
	return &fabao.ItemView{
		InstanceID:     it.InstanceID,
		ProtoID:        it.FabaoProtoID(),
		Name:           it.Name,
		Quality:        it.Quality,
		RequiredLevel:  it.RequiredLevel,
		SocketCount:    it.SocketCount,
		InlaidGemCount: len(it.InlaidGems),
		AppendLevel:    it.FabaoAppendLevel,
		SkillName:      skillName,
		Effects:        effects,
		IsEquipped:     isEquipped,
	}
}

func (a *fabaoSessionAdapter) SendPacket(pkt *protocol.Packet) error {
	return a.s.SendPacket(pkt)
}

func (a *fabaoSessionAdapter) SendNotice(msg string) {
	a.s.SendNotice(msg)
}

func (a *fabaoSessionAdapter) SendFloatingNotice(msg string) {
	a.s.SendFloatingNotice(msg)
}

func (a *fabaoSessionAdapter) BroadcastGeneralSystemNotice(msg string) {
	if msg == "" {
		return
	}
	// handleUIForm 调用链已持有会话锁，异步广播避免 shouldReceiveChat 重入 SessionLock 引发自死锁
	go broadcastGeneralSystemNotice(msg, a.s)
}

func (a *fabaoSessionAdapter) PlayerName() string {
	if a.s == nil || a.s.player == nil {
		return ""
	}
	return a.s.player.Name
}

func (a *fabaoSessionAdapter) SendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string) {
	a.s.sendUIFormOpen(formID, fileName, uiBytes, popupMenus...)
}

func (a *fabaoSessionAdapter) SendUIFormClose(formID int32) {
	a.s.sendUIFormClose(formID)
}

func (a *fabaoSessionAdapter) SendUIText(widgetID int32, text string) {
	a.s.sendUIText(widgetID, text)
}

func (a *fabaoSessionAdapter) SendTaskDialogPacket(npcID int32, idxTask int8, status int8, text string) {
	a.s.sendTaskDialogPacket(int16(npcID), idxTask, status, text)
}

func (a *fabaoSessionAdapter) SendItemDetailPacket(protoID int32, desc string) {
	a.s.sendItemDetailPacket(protoID, desc)
}

func (a *fabaoSessionAdapter) SendFireEssenceTemplateDetail(tpl *config.MaterialTemplate) {
	a.s.sendFireEssenceTemplateDetail(tpl)
}

func (a *fabaoSessionAdapter) CloseMutuallyExclusivePanels() {
	a.s.closeMutuallyExclusivePanels()
}

func (a *fabaoSessionAdapter) ClearAllPendingNPCDialogs() {
	a.s.clearAllPendingNPCDialogs()
}

func (a *fabaoSessionAdapter) ClearSilverFallbackConfirm() {
	a.s.clearSilverFallbackConfirm()
}

func (a *fabaoSessionAdapter) ArmSilverFallbackConfirm(actionKey string) {
	a.s.ArmSilverFallbackConfirm(actionKey)
}

func (a *fabaoSessionAdapter) ConsumeSilverFallbackConfirm(actionKey string) bool {
	return a.s.ConsumeSilverFallbackConfirm(actionKey)
}

func (a *fabaoSessionAdapter) SyncWealth() {
	a.s.SyncWealth()
}

func (a *fabaoSessionAdapter) SyncVitals() {
	a.s.SyncVitals()
}

func (a *fabaoSessionAdapter) SyncSceneRealmBadge() {
	a.s.syncSceneRealmBadge()
}

func (a *fabaoSessionAdapter) SendCharacterSkillList() {
	a.s.sendCharacterSkillList()
}

func (a *fabaoSessionAdapter) SavePlayer() error {
	return a.s.SavePlayer()
}

func (a *fabaoSessionAdapter) InBattleLocked() bool {
	return a.s.InBattle()
}

func (a *fabaoSessionAdapter) BroadcastFabaoAppearance() {
	a.s.BroadcastFabaoAppearance()
}

func (a *fabaoSessionAdapter) GetReserveCoins() int64 {
	return a.s.player.GetReserveCoins()
}

func (a *fabaoSessionAdapter) GetSilver() int64 {
	return a.s.player.GetSilver()
}

func (a *fabaoSessionAdapter) GetCultivation() int32 {
	a.s.player.RLock()
	val := a.s.player.Wealth.Cultivation
	a.s.player.RUnlock()
	return val
}

func (a *fabaoSessionAdapter) GetAura() int32 {
	if a.s.player == nil {
		return 0
	}
	return a.s.player.Wealth.Aura
}

func (a *fabaoSessionAdapter) ForgeBagRowCount() int {
	return forgeBagRowCount(a.s.player)
}

func (a *fabaoSessionAdapter) RenderEquipAppendBagCells() string {
	return a.s.renderEquipAppendBagCells()
}

func (a *fabaoSessionAdapter) CountFireEssenceByTier(tier int8) int32 {
	return a.s.player.CountFireEssenceByTier(tier)
}

func (a *fabaoSessionAdapter) CountBagTemplate(templateID int32) int32 {
	return a.s.player.CountBagTemplate(templateID)
}

func (a *fabaoSessionAdapter) EquippedFabaos() (slots [fabao.EquipSlotCount]*fabao.ItemView, displaySlot int8) {
	fb := a.s.player.EnsureFabao()
	for i := 0; i < fabao.EquipSlotCount; i++ {
		slots[i] = a.toItemView(fb.Slots[i], true)
	}
	return slots, fb.DisplaySlot
}

func (a *fabaoSessionAdapter) BagFabaos() []*fabao.ItemView {
	items := a.s.player.ListBagFabaoItems()
	out := make([]*fabao.ItemView, 0, len(items))
	for _, it := range items {
		if it != nil {
			out = append(out, a.toItemView(it, false))
		}
	}
	return out
}

func (a *fabaoSessionAdapter) FindFabaoView(instanceID int64) (*fabao.ItemView, bool) {
	it, eqSlot, _, found := a.s.player.FindFabaoItemByInstanceID(instanceID)
	if !found || it == nil {
		return nil, false
	}
	return a.toItemView(it, eqSlot >= 0), true
}

func (a *fabaoSessionAdapter) InspectItemByID(instanceID int64) {
	if a.s.player == nil || instanceID == 0 {
		return
	}
	if it, _, _, ok := a.s.player.FindFabaoItemByInstanceID(instanceID); ok && it != nil {
		a.s.sendForgeItemDetail(it)
		return
	}
	if it, _, ok := a.s.player.FindBagItem(instanceID); ok && it != nil {
		a.s.sendForgeItemDetail(it)
		return
	}
	protoID, desc := resolveItemDetail(a.s.player, int32(instanceID))
	a.s.sendItemDetailPacket(protoID, desc)
}

func (a *fabaoSessionAdapter) EquipToSlot(instanceID int64, slotIdx int) (string, *protocol.Packet, bool, error) {
	equipped, swapped, bagGrid, err := a.s.player.EquipFabaoToSlot(instanceID, slotIdx)
	if err != nil {
		return "", nil, false, err
	}
	var syncPkt *protocol.Packet
	if swapped != nil {
		syncPkt = a.s.buildItemSyncPacket(1, swapped, 0, bagGrid, -1, nil)
	} else {
		syncPkt = protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(equipped.InstanceID))
	}
	displayChanged := int(a.s.player.EnsureFabao().DisplaySlot) == slotIdx
	return equipped.Name, syncPkt, displayChanged, nil
}

func (a *fabaoSessionAdapter) UnequipSlot(slotIdx int) (string, *protocol.Packet, bool, error) {
	unequipped, bagGrid, hidDisplay, err := a.s.player.UnequipFabaoSlot(slotIdx)
	if err != nil {
		return "", nil, false, err
	}
	syncPkt := a.s.buildItemSyncPacket(1, unequipped, 0, bagGrid, -1, nil)
	return unequipped.Name, syncPkt, hidDisplay, nil
}

func (a *fabaoSessionAdapter) SetDisplaySlot(slotIdx int) (string, error) {
	item, _, err := a.s.player.SetFabaoDisplaySlot(slotIdx)
	if err != nil {
		return "", err
	}
	if item == nil {
		return "", nil
	}
	return item.Name, nil
}

func (a *fabaoSessionAdapter) HandleMasterBagClick(pkt *protocol.Packet, extra int32) (int64, string, bool) {
	grid := a.s.buildForgeBagGridCells()
	selected, actionCode := resolveBagGridClick(pkt, extra, grid, a.s.player.FindBagItem)
	if selected == nil {
		return 0, "该格子为空", false
	}
	if actionCode == 2 {
		a.s.sendForgeItemDetail(selected)
		return 0, "", true
	}
	if selected.IsFabao() {
		return selected.InstanceID, "", false
	}
	return 0, "只能放入法宝", false
}

func (a *fabaoSessionAdapter) DrillSocket(instanceID int64) (string, int8, bool, error) {
	it, newSockets, isEquipped, err := a.s.player.DrillFabaoSocket(instanceID)
	if err != nil {
		return "", 0, isEquipped, err
	}
	return it.Name, newSockets, isEquipped, nil
}

func (a *fabaoSessionAdapter) AppendFabao(instanceID int64, allowSilver bool) (string, int16, int16, int16, bool, bool, []*protocol.Packet, bool, bool, error) {
	res, needConfirm, err := a.s.player.AppendFabao(instanceID, allowSilver)
	if err != nil {
		return "", 0, 0, 0, false, false, nil, false, needConfirm, err
	}
	var pkts []*protocol.Packet
	for _, rmID := range res.RemovedMatIDs {
		pkts = append(pkts, protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(rmID)))
	}
	for _, upd := range res.UpdatedMats {
		if upd.Item != nil {
			if p := a.s.buildItemSyncPacket(1, upd.Item, 0, upd.GridSlot, -1, nil); p != nil {
				pkts = append(pkts, p)
			}
		}
	}
	return res.Item.Name, res.OldLevel, res.NewLevel, res.Dropped, res.Succeeded, res.Protected, pkts, res.IsEquipped, false, nil
}

func (a *fabaoSessionAdapter) ReforgeEffects(instanceID int64, allowSilver bool) (string, string, []fabao.EffectEntry, bool, bool, error) {
	it, newEffs, isEquipped, needConfirm, err := a.s.player.ReforgeFabaoEffects(instanceID, allowSilver)
	if err != nil {
		return "", "", nil, isEquipped, needConfirm, err
	}
	var skillName string
	if sk, ok := fabao.GetSkillSpec(it.FabaoSkillID); ok {
		skillName = sk.Name
	}
	return it.Name, skillName, newEffs, isEquipped, false, nil
}

func (a *fabaoSessionAdapter) CraftFabao(fabaoTemplateID int32) (string, int8, int16, []*protocol.Packet, error) {
	res, err := a.s.player.CraftFabao(fabaoTemplateID)
	if err != nil {
		return "", 0, 0, nil, err
	}
	var pkts []*protocol.Packet
	for _, rmID := range res.RemovedMatIDs {
		pkts = append(pkts, protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(rmID)))
	}
	for _, upd := range res.UpdatedMats {
		if upd.Item != nil {
			if p := a.s.buildItemSyncPacket(1, upd.Item, 0, upd.GridSlot, -1, nil); p != nil {
				pkts = append(pkts, p)
			}
		}
	}
	if res.Item != nil {
		if p := a.s.buildItemSyncPacket(1, res.Item, 0, res.BagGridSlot, -1, nil); p != nil {
			pkts = append(pkts, p)
		}
	}
	return res.Item.Name, res.Item.Quality, res.Item.RequiredLevel, pkts, nil
}

func (a *fabaoSessionAdapter) ChangeFabaoTemplate(instanceID int64, targetTemplateID int32) (string, string, []*protocol.Packet, bool, bool, error) {
	res, err := a.s.player.ChangeFabaoTemplate(instanceID, targetTemplateID)
	if err != nil {
		return "", "", nil, false, false, err
	}
	var pkts []*protocol.Packet
	for _, rmID := range res.RemovedMatIDs {
		pkts = append(pkts, protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(rmID)))
	}
	for _, upd := range res.UpdatedMats {
		if upd.Item != nil {
			if p := a.s.buildItemSyncPacket(1, upd.Item, 0, upd.GridSlot, -1, nil); p != nil {
				pkts = append(pkts, p)
			}
		}
	}
	if res.Item != nil && !res.IsEquipped && res.BagGridSlot >= 0 {
		if p := a.s.buildItemSyncPacket(1, res.Item, 0, res.BagGridSlot, -1, nil); p != nil {
			pkts = append(pkts, p)
		}
	}
	displayChanged := res.IsEquipped && int(a.s.player.EnsureFabao().DisplaySlot) == res.EquipSlot
	return res.OldName, res.NewName, pkts, res.IsEquipped, displayChanged, nil
}

func (a *fabaoSessionAdapter) UpgradeFabaoLevel(instanceID int64) (string, int, int, int16, int16, []*protocol.Packet, bool, error) {
	res, err := a.s.player.UpgradeFabaoLevel(instanceID)
	if err != nil {
		return "", 0, 0, 0, 0, nil, false, err
	}
	var pkts []*protocol.Packet
	for _, rmID := range res.RemovedMatIDs {
		pkts = append(pkts, protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(rmID)))
	}
	for _, upd := range res.UpdatedMats {
		if upd.Item != nil {
			if p := a.s.buildItemSyncPacket(1, upd.Item, 0, upd.GridSlot, -1, nil); p != nil {
				pkts = append(pkts, p)
			}
		}
	}
	if res.Item != nil && !res.IsEquipped && res.BagGridSlot >= 0 {
		if p := a.s.buildItemSyncPacket(1, res.Item, 0, res.BagGridSlot, -1, nil); p != nil {
			pkts = append(pkts, p)
		}
	}
	return res.Item.Name, res.OldTier, res.NewTier, res.OldLevel, res.NewLevel, pkts, res.IsEquipped, nil
}

func (a *fabaoSessionAdapter) UpgradeFabaoQuality(instanceID int64) (string, int8, int8, []*protocol.Packet, bool, error) {
	res, err := a.s.player.UpgradeFabaoQuality(instanceID)
	if err != nil {
		return "", 0, 0, nil, false, err
	}
	var pkts []*protocol.Packet
	for _, rmID := range res.RemovedMatIDs {
		pkts = append(pkts, protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(rmID)))
	}
	for _, upd := range res.UpdatedMats {
		if upd.Item != nil {
			if p := a.s.buildItemSyncPacket(1, upd.Item, 0, upd.GridSlot, -1, nil); p != nil {
				pkts = append(pkts, p)
			}
		}
	}
	if res.Item != nil && !res.IsEquipped && res.BagGridSlot >= 0 {
		if p := a.s.buildItemSyncPacket(1, res.Item, 0, res.BagGridSlot, -1, nil); p != nil {
			pkts = append(pkts, p)
		}
	}
	return res.Item.Name, res.OldQuality, res.NewQuality, pkts, res.IsEquipped, nil
}

func (a *fabaoSessionAdapter) ExchangePolishForSand(sandTier int8) (string, int32, []*protocol.Packet, error) {
	res, err := a.s.player.ExchangePolishForSand(sandTier)
	if err != nil {
		return "", 0, nil, err
	}
	var pkts []*protocol.Packet
	for _, rmID := range res.RemovedMatIDs {
		pkts = append(pkts, protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(rmID)))
	}
	for _, upd := range res.UpdatedMats {
		if upd.Item != nil {
			if p := a.s.buildItemSyncPacket(1, upd.Item, 0, upd.GridSlot, -1, nil); p != nil {
				pkts = append(pkts, p)
			}
		}
	}
	return res.SandName, res.PolishConsumed, pkts, nil
}
