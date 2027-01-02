package panel

import (
	"tw_wind/config"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

// CloseAll 关闭本包管理的全部互斥业务面板状态
func (st *State) CloseAll() {
	if st == nil {
		return
	}
	st.ForgeUI.close()
	st.WingExpertUI.close()
	st.WingReforgeUI.close()
	st.CostumeReforgeUI.close()
	st.EquipCraftUI.close()
	st.EquipAppendUI.close()
	st.EquipSocketUI.close()
	st.GiftUI.reset()
	st.SeePlayerUI.close()
	st.VipUI.close()
	st.VipUI.pendingDialog = vipDialogNone
	st.AdvancedUI.pageOpen = false
	st.PowerRankUI.close()
	st.PetMountUI.reset()
	st.BulkAllocUI.close()
}

// CloseTransient 关闭从主菜单切换其他独立面板时需要关闭的临时业务面板
func (st *State) CloseTransient() {
	if st == nil {
		return
	}
	st.WingExpertUI.pageOpen = false
	st.WingReforgeUI.pageOpen = false
	st.CostumeReforgeUI.pageOpen = false
	st.EquipCraftUI.pageOpen = false
	st.EquipAppendUI.pageOpen = false
	st.EquipAppendUI.clearPendingDialog()
	st.EquipSocketUI.pageOpen = false
	st.EquipSocketUI.clearPendingDialog()
	st.GiftUI.pageOpen = false
	st.VipUI.close()
	st.VipUI.pendingDialog = vipDialogNone
	st.PowerRankUI.close()
}

// IsVipTrumpetOpen 判断 VIP 免费传音输入子视图是否处于打开状态
func (st *State) IsVipTrumpetOpen() bool {
	return st != nil && st.VipUI.pageOpen && st.VipUI.subView == vipSubViewTrumpet
}

// IsPetMountOwnOpen 判断本人宠物坐骑信息窗体是否开启
func (e *Env[S]) IsPetMountOwnOpen(s S) bool {
	return e.isPetMountOwnOpen(s)
}

// IsAdvancedStatusTabOpen 判断人物高级面板是否正处于状态页签
func (st *State) IsAdvancedStatusTabOpen() bool {
	return st != nil && st.AdvancedUI.pageOpen && st.AdvancedUI.tab == ui.AdvancedTabStatusIdx
}

// HandleFormClose 处理本包管辖的动态 UI 窗体关闭事件，返回是否命中本包窗体及是否需要清理银两确认状态
func (e *Env[S]) HandleFormClose(s S, resourceID int32) (handled bool, clearSilverConfirm bool, clearMohunInspect bool) {
	st := s.PanelState()
	switch resourceID {
	case ui.ForgeFormID, ui.ForgeFormBase:
		st.ForgeUI.close()
		return true, true, false
	case ui.WingExpertFormID, ui.WingExpertFormBase:
		st.WingExpertUI.close()
		return true, true, false
	case ui.WingReforgeFormID, ui.WingReforgeFormBase:
		st.WingReforgeUI.close()
		return true, false, false
	case ui.CostumeReforgeFormID, ui.CostumeReforgeFormBase:
		st.CostumeReforgeUI.close()
		return true, false, false
	case ui.EquipCraftFormID, ui.EquipCraftFormBase:
		st.EquipCraftUI.close()
		return true, false, false
	case ui.EquipAppendSelectFormID, ui.EquipAppendSelectFormBase:
		st.EquipAppendUI.clearPendingDialog()
		if st.EquipAppendUI.pageOpen {
			e.refreshEquipAppendInPlace(s)
		}
		return true, false, false
	case ui.EquipAppendFormID, ui.EquipAppendFormBase:
		if !st.EquipAppendUI.selectOpen {
			st.EquipAppendUI.close()
			return true, true, false
		}
		st.EquipAppendUI.pageOpen = false
		return true, false, false
	case ui.EquipSocketFormID, ui.EquipSocketFormBase:
		st.EquipSocketUI.close()
		return true, false, false
	case ui.GiftFormID, ui.GiftFormBase:
		st.GiftUI.reset()
		return true, false, false
	case ui.AdvancedFormID, ui.AdvancedFormBase:
		st.AdvancedUI.pageOpen = false
		return true, false, false
	case ui.PowerRankFormID, ui.PowerRankFormBase:
		st.PowerRankUI.close()
		return true, false, false
	case ui.PetMountFormID, ui.PetMountFormBase:
		e.clearPetMountOwnState(s)
		return true, false, false
	case ui.SeePlayerFormID, ui.SeePlayerFormBase:
		st.SeePlayerUI.close()
		return true, false, true
	case ui.BulkAllocFormID, ui.BulkAllocFormBase:
		st.BulkAllocUI.close()
		return true, false, false
	case ui.VipFormID, ui.VipFormBase:
		st.VipUI.close()
		return true, false, false
	default:
		return false, false, false
	}
}

func (e *Env[S]) HandleAdvancedUIForm(s S, subCmd, resourceID int32) {
	e.handleAdvancedUIForm(s, nil, subCmd, resourceID, 0)
}

func (e *Env[S]) HandleAdvancedUIFormPacket(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	e.handleAdvancedUIForm(s, pkt, subCmd, resourceID, extra)
}

func (e *Env[S]) RefreshAdvancedPanelInPlace(s S) {
	e.refreshAdvancedPanelInPlace(s)
}

// OpenPowerRankPanel 打开排行榜分类选择界面（Form 246）
func (e *Env[S]) OpenPowerRankPanel(s S) bool {
	return e.openPowerRankMenu(s)
}

// OpenPowerRankPanelAt 按指定榜单类型与页码打开排行榜列表界面（Form 246）
func (e *Env[S]) OpenPowerRankPanelAt(s S, kind, page int, forceRefresh bool) bool {
	return e.openPowerRankListAt(s, kind, 0, page, forceRefresh)
}

// OpenPowerRankPanelAtWithFilter 按指定榜单类型、二级筛选条件与页码打开排行榜列表界面（Form 246）
func (e *Env[S]) OpenPowerRankPanelAtWithFilter(s S, kind, filter, page int, forceRefresh bool) bool {
	return e.openPowerRankListAt(s, kind, filter, page, forceRefresh)
}

// HandlePowerRankUIForm 处理实力排行榜窗体（Form 246）交互事件
func (e *Env[S]) HandlePowerRankUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	e.handlePowerRankUIForm(s, pkt, subCmd, resourceID, extra)
}

// LookupPlayerPowerRank 查询角色当前在实力排行榜中的名次（从 1 开始，未上榜返回 0）
func (e *Env[S]) LookupPlayerPowerRank(charID int32) int {
	if e == nil {
		return 0
	}
	return e.lookupPlayerPowerRank(charID)
}

// InvalidatePowerRankCache 清空实力排行榜缓存
func (e *Env[S]) InvalidatePowerRankCache() {
	if e != nil {
		e.rankCache.invalidate()
	}
}

func (e *Env[S]) HandleBulkAllocTextBatch(s S, pkt *protocol.Packet) {
	e.handleBulkAllocTextBatch(s, pkt)
}

func (e *Env[S]) HandleBulkAllocUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	e.handleBulkAllocUIForm(s, pkt, subCmd, resourceID, extra)
}

func (e *Env[S]) HandlePetMountUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	e.handlePetMountUIForm(s, pkt, subCmd, resourceID, extra)
}

func (e *Env[S]) HandleSeePlayerUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	e.handleSeePlayerUIForm(s, pkt, subCmd, resourceID, extra)
}

func (e *Env[S]) HandleStatRespec(s S, pkt *protocol.Packet) {
	e.handleStatRespec(s, pkt)
}

func (e *Env[S]) UseStatRespecPill(s S, instanceID int64) {
	e.useStatRespecPill(s, instanceID)
}

func (e *Env[S]) HandleEquipAppendSelectUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	e.handleEquipAppendSelectUIForm(s, pkt, subCmd, resourceID, extra)
}

func (e *Env[S]) HandleEquipAppendUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	e.handleEquipAppendUIForm(s, pkt, subCmd, resourceID, extra)
}

func (e *Env[S]) HandleEquipSocketDialog(s S, idxTask int8) {
	e.handleEquipSocketDialog(s, idxTask)
}

func (e *Env[S]) HandleEquipCraftDialog(s S, idxTask int8) {
	e.handleEquipCraftDialog(s, idxTask)
}

func (e *Env[S]) HandleEquipCraftUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	e.handleEquipCraftUIForm(s, pkt, subCmd, resourceID, extra)
}

func (e *Env[S]) HandleForgeDialog(s S, idxTask int8) {
	e.handleForgeDialog(s, idxTask)
}

func (e *Env[S]) HandleForgeUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	e.handleForgeUIForm(s, pkt, subCmd, resourceID, extra)
}

func (e *Env[S]) HandleGiftUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	e.handleGiftUIForm(s, pkt, subCmd, resourceID, extra)
}

func (e *Env[S]) HandlePlayerTrumpetChat(s S, message string) {
	e.handlePlayerTrumpetChat(s, message)
}

func (e *Env[S]) HandleVipTaskDialog(s S, idxTask int8) {
	e.handleVipTaskDialog(s, idxTask)
}

func (e *Env[S]) HandleVipTrumpetTextBatch(s S, pkt *protocol.Packet) {
	e.handleVipTrumpetTextBatch(s, pkt)
}

func (e *Env[S]) HandleVipUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	e.handleVipUIForm(s, pkt, subCmd, resourceID, extra)
}

func (e *Env[S]) EffectiveVipLevel(s S) int8 {
	return e.effectiveVipLevel(s)
}

func (e *Env[S]) HandleWingExpertDialog(s S, idxTask int8) {
	e.handleWingExpertDialog(s, idxTask)
}

func (e *Env[S]) HandleCostumeReforgeDialog(s S, idxTask int8) {
	e.handleCostumeReforgeDialog(s, idxTask)
}

func (e *Env[S]) HandleWingExpertUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	e.handleWingExpertUIForm(s, pkt, subCmd, resourceID, extra)
}

func (e *Env[S]) HandleWingReforgeUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	e.handleWingReforgeUIForm(s, pkt, subCmd, resourceID, extra)
}

func (e *Env[S]) SendForgeItemDetail(s S, item *player.Item) {
	e.sendForgeItemDetail(s, item)
}

func (e *Env[S]) SendFireEssenceTemplateDetail(s S, tpl *config.MaterialTemplate) {
	e.sendFireEssenceTemplateDetail(s, tpl)
}

func (e *Env[S]) BuildForgeBagGridCells(s S) []*player.Item {
	return e.buildForgeBagGridCells(s)
}

func ForgeBagRowCount(p *player.Player) int {
	return forgeBagRowCount(p)
}

func ForgeTitleColorDigit(quality int8) int {
	return forgeTitleColorDigit(quality)
}

func (e *Env[S]) ClearPetMountOwnState(s S) {
	e.clearPetMountOwnState(s)
}

func (e *Env[S]) ResolveInspectTargetPlayer(s S, charID int32, name string) *player.Player {
	return e.resolveInspectTargetPlayer(s, charID, name)
}

func (e *Env[S]) FindOnlineSessionForPlayer(target *player.Player) S {
	return e.findOnlineSessionForPlayer(target)
}

func FormatSeePlayerTalismanNoticeText(target *player.Player) string {
	return formatSeePlayerTalismanNoticeText(target)
}

func NewSeePlayerEquipPhotoPacket(target *player.Player) *protocol.Packet {
	return newSeePlayerEquipPhotoPacket(target)
}

func (e *Env[S]) ClearRemovedBagSelectionRefs(s S, removedID int64) {
	e.clearRemovedBagSelectionRefs(s, removedID)
}

func (e *Env[S]) RollbackGiftItem(s S, item *player.Item, origSlot int16, oldInstanceID int64) {
	e.rollbackGiftItem(s, item, origSlot, oldInstanceID)
}

func (e *Env[S]) RollbackGiftMaterialItem(s S, item *player.Item, origSlot int16, oldInstanceID int64) {
	e.rollbackGiftMaterialItem(s, item, origSlot, oldInstanceID)
}

func FormatGiftItemLabel(item *player.Item) string {
	return formatGiftItemLabel(item)
}

func (e *Env[S]) RenderEquipAppendBagCells(s S) string {
	return e.renderEquipAppendBagCells(s)
}
