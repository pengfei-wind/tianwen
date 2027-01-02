package app

import (
	"log"
	"strings"

	"tw_wind/lib/economy"
	"tw_wind/lib/fabao"
	"tw_wind/lib/fuben/sixiang"
	"tw_wind/lib/fuben/tower"
	"tw_wind/lib/mail"
	"tw_wind/lib/mohun"
	"tw_wind/lib/panel"
	"tw_wind/lib/protocol"
	"tw_wind/lib/skill"
	"tw_wind/lib/ui"
	"tw_wind/lib/wuhun"
)

// sessionPanels 集中收纳单个会话的全部动态面板与交互弹窗状态
type sessionPanels struct {
	panelUI        panel.State
	skillUI        skill.PanelState
	wuhunUI        wuhun.PanelState
	mohunUI        mohun.PanelState
	mohunInspectUI mohun.InspectState
	fabaoUI        fabao.PanelState
	fabaoMasterUI  fabao.MasterPanelState
	synthUI        economy.SynthState
	shopConfirm    economy.ShopConfirmState
	warehouseUI    economy.WarehouseState
	yunyouUI       yunyouPotentialPanelState
	chefuUI        chefuPanelState
	mailSendUI     mail.SendPanelState
	mailInboxUI    mail.InboxPanelState
	mailClaimAllUI mail.ClaimAllPanelState
	towerUI        tower.PanelState
	sixiangUI      sixiang.PanelState
}

func (sp *sessionPanels) resetAll() {
	sp.panelUI.Reset()
	sp.skillUI.Reset()
	sp.wuhunUI.Reset()
	sp.mohunUI.Reset()
	sp.mohunInspectUI = mohun.InspectState{}
	sp.fabaoUI.Reset()
	sp.fabaoMasterUI.Reset()
	sp.synthUI.Reset()
	sp.shopConfirm.Reset()
	sp.warehouseUI.Reset()
	sp.yunyouUI.reset()
	sp.chefuUI.reset()
	sp.mailSendUI.Reset()
	sp.mailInboxUI.Reset()
	sp.mailClaimAllUI.Reset()
	sp.towerUI.Reset()
	sp.sixiangUI.Reset()
}

func (s *GameSession) resetAllPanelStates() {
	s.sessionPanels.resetAll()
}

func (s *GameSession) closeMutuallyExclusivePanels() {
	s.skillUI.Close()
	s.panelUI.CloseAll()
	s.wuhunUI.Close()
	s.mohunUI.Close()
	s.fabaoUI.Close()
	s.fabaoMasterUI.Close()
	s.fabaoMasterUI.ClearPendingDialog()
	s.clearMohunInspectState()
	s.warehouseUI.Reset()
	s.yunyouUI.reset()
	s.mailSendUI.Close()
	s.mailInboxUI.Close()
	s.mailClaimAllUI.Close()
	s.towerUI.Reset()
	s.sixiangUI.Reset()
	s.clearSilverFallbackConfirm()
}

// sendUIFormOpen 关闭同号旧窗体并依次下发 UI 资源与打开指令
func (s *GameSession) sendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string) {
	_ = s.SendPacket(ui.CloseFormPacket(formID))
	_ = s.SendPacket(ui.FormAssetPacket(fileName, uiBytes))
	_ = s.SendPacket(ui.OpenFormPacket(formID, popupMenus...))
}

// sendUIFormClose 下发关闭指定动态窗体指令
func (s *GameSession) sendUIFormClose(formID int32) {
	_ = s.SendPacket(ui.CloseFormPacket(formID))
}

// sendUIText 向指定窗体或控件注入展示文本
func (s *GameSession) sendUIText(widgetID int32, text string) {
	_ = s.SendPacket(ui.TextPacket(widgetID, text))
}

// handleDynamicMenu 处理动态主菜单点击请求（OpCode 1612）
func (s *GameSession) handleDynamicMenu(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || pkt == nil || len(pkt.Elements) < 2 {
		return
	}
	subCmd, ok := pkt.GetInteger(0)
	if !ok || subCmd != 2 {
		return
	}
	menuName, ok := pkt.GetString(1)
	if !ok {
		return
	}
	switch strings.TrimSpace(menuName) {
	case "排行榜", "实力排行":
		s.OpenPowerRankPanel()
	}
}

// handleUIForm 分发动态 UI 交互请求（OpCode 1608）
func (s *GameSession) handleUIForm(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || pkt == nil || len(pkt.Elements) < 2 {
		return
	}

	subCmdVal, ok1 := pkt.GetInteger(0)
	resIDVal, ok2 := pkt.GetInteger(1)
	if !ok1 || !ok2 {
		return
	}
	subCmd := int32(subCmdVal)
	resourceID := int32(resIDVal)

	extra := int32(0)
	if len(pkt.Elements) >= 3 {
		if ex, ok := pkt.GetInteger(2); ok {
			extra = int32(ex)
		}
	}

	if subCmd == 5 {
		s.handleUIFormClose(resourceID)
		return
	}
	if subCmd == 9 {
		s.handleUIFormTextBatch(pkt)
		return
	}
	if s.handleUIFormMenuOpen(pkt, resourceID, extra) {
		return
	}
	if s.dispatchUIFormByResource(pkt, subCmd, resourceID, extra) {
		return
	}
	if !s.dispatchUIFormByActivePanel(pkt, subCmd, resourceID, extra) {
		log.Printf("[ui] 未处理 1608 请求: subCmd=%d resourceID=%d extra=%d elems=%v", subCmd, resourceID, extra, pkt.Elements)
	}
}

func (s *GameSession) handleUIFormTextBatch(pkt *protocol.Packet) {
	switch {
	case s.mailSendUI.PageOpen:
		s.handleMailSendTextBatch(pkt)
	case s.panelUI.IsBulkAllocPageOpen():
		panelEnv.HandleBulkAllocTextBatch(s, pkt)
	case s.panelUI.IsVipTrumpetOpen():
		panelEnv.HandleVipTrumpetTextBatch(s, pkt)
	}
}

func (s *GameSession) handleUIFormClose(resourceID int32) {
	if handled, clearSilver, clearMohun := panelEnv.HandleFormClose(s, resourceID); handled {
		if clearSilver {
			s.clearSilverFallbackConfirm()
		}
		if clearMohun {
			s.clearMohunInspectState()
		}
		return
	}

	switch resourceID {
	case ui.WuhunFormID, ui.WuhunFormBase:
		s.wuhunUI.Close()
	case ui.MohunFormID, ui.MohunFormBase, ui.LiemoFormID:
		s.mohunUI.Close()
		s.clearMohunInspectState()
	case fabao.FormID, fabao.FormBase:
		s.fabaoUI.Close()
	case fabao.AppendFormID, fabao.AppendFormBase, fabao.ReforgeFormID, fabao.ReforgeFormBase, fabao.UpgradeFormID, fabao.UpgradeFormBase:
		s.fabaoMasterUI.Close()
		s.clearSilverFallbackConfirm()
	case ui.MailQtyFormID, ui.MailQtyFormBase:
		s.mailSendUI.ClearQtyState()
	case ui.MailSendFormID, ui.MailSendFormBase:
		s.mailSendUI.Close()
	case ui.MailInboxFormID, ui.MailInboxFormBase:
		s.mailInboxUI.Close()
	case ui.MailClaimAllFormID, ui.MailClaimAllFormBase:
		s.mailClaimAllUI.Close()
	case ui.TrumpetFormID:
		// 关闭原生千里传音窗体（Form 151）时保留下方的 VIP 特权面板状态
	default:
		s.skillUI.Close()
	}
}

func (s *GameSession) closeTransientMenuPanels() {
	s.panelUI.CloseTransient()
	s.fabaoMasterUI.Close()
	s.fabaoMasterUI.ClearPendingDialog()
	s.mailSendUI.Close()
	s.mailInboxUI.Close()
	s.mailClaimAllUI.Close()
	s.clearSilverFallbackConfirm()
}

func (s *GameSession) handleUIFormMenuOpen(pkt *protocol.Packet, resourceID, extra int32) bool {
	switch resourceID {
	case ui.SkillMenuResource:
		s.openSkillPage()
	case ui.WuhunMenuResource:
		s.OpenWuhunPanel()
	case ui.MohunMenuResource:
		s.closeTransientMenuPanels()
		tab := ui.MohunTabPlayerIdx
		if extra == 1 {
			tab = ui.MohunTabPetIdx
		}
		s.OpenMohunPanelOnTab(tab)
	case ui.LiemoMenuResource:
		s.closeTransientMenuPanels()
		s.OpenMohunHuntPage()
	case fabao.MenuResource, fabao.InspectResource:
		s.closeTransientMenuPanels()
		s.OpenFabaoPanel()
	case ui.AdvancedMenuResource:
		s.OpenAdvancedPanel()
	case ui.PowerRankMenuResource:
		s.sendUIFormClose(ui.AndroidSubMenuFormID)
		s.sendUIFormClose(ui.AndroidMainMenuFormID)
		s.OpenPowerRankPanel()
	case ui.PowerRankFormID:
		if s.panelUI.IsPowerRankPageOpen() {
			return false
		}
		s.sendUIFormClose(ui.AndroidSubMenuFormID)
		s.sendUIFormClose(ui.AndroidMainMenuFormID)
		s.OpenPowerRankPanel()
	case ui.PetMountMenuResource:
		s.closeTransientMenuPanels()
		tab := ui.PetMountTabPetIdx
		if extra == 2 {
			tab = ui.PetMountTabMountIdx
		}
		s.OpenPetMountPanel(tab)
	case StatRespecMenuResource:
		s.closeTransientMenuPanels()
		s.OpenStatRespecPanel()
	case ui.BulkAllocFormBase:
		s.closeTransientMenuPanels()
		s.OpenBulkAllocPanel()
	case ui.MailSendMenuResource:
		s.closeTransientMenuPanels()
		s.OpenMailSendPanel("", "")
	case ui.MailInboxMenuResource:
		s.closeTransientMenuPanels()
		s.OpenMailInboxPanel()
	case ui.MailClaimAllMenuResource:
		s.OpenMailClaimAllPanel()
	case ui.MailClaimAllConfirmResource:
		s.ConfirmClaimAllMails()
	case ui.MailDeleteAllMenuResource:
		s.DeleteAllClaimedMails()
	case ui.SeePlayerFormBase:
		s.closeTransientMenuPanels()
		s.sendUIFormClose(ui.AndroidThirdMenuFormID)
		s.sendUIFormClose(ui.AndroidSubMenuFormID)
		s.sendUIFormClose(ui.AndroidMainMenuFormID)
		s.OpenSeePlayerPanel(extra, extractSeePlayerTargetName(pkt, extra))
	case ui.VipMenuResource:
		s.OpenVipPanel()
	case economy.TongBaoShopMenuResource:
		s.OpenTongBaoShop()
	case 288000:
		s.handleQuickMatchFriends()
	case 146:
		if extra == 1 {
			s.sendFriendNotice("当前暂无仇人记录")
		} else {
			s.sendFriendNotice("当前暂无临时好友记录")
		}
	default:
		return false
	}
	return true
}

func extractSeePlayerTargetName(pkt *protocol.Packet, extra int32) string {
	if extra != 0 {
		return ""
	}
	var targetName string
	if len(pkt.Elements) >= 8 {
		if sName, ok := pkt.GetString(7); ok {
			targetName = sName
		}
	}
	if targetName == "" {
		for i := len(pkt.Elements) - 1; i >= 2; i-- {
			if sName, ok := pkt.GetString(i); ok && sName != "" {
				targetName = sName
				break
			}
		}
	}
	return targetName
}

func (s *GameSession) dispatchUIFormByResource(pkt *protocol.Packet, subCmd, resourceID, extra int32) bool {
	switch {
	case ui.IsSeePlayerFormResource(resourceID):
		panelEnv.HandleSeePlayerUIForm(s, pkt, subCmd, resourceID, extra)
	case ui.IsVipFormResource(resourceID):
		panelEnv.HandleVipUIForm(s, pkt, subCmd, resourceID, extra)
	case ui.IsBulkAllocFormResource(resourceID):
		panelEnv.HandleBulkAllocUIForm(s, pkt, subCmd, resourceID, extra)
	case ui.IsMailQtyFormResource(resourceID):
		s.handleMailQtyUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsMailSendFormResource(resourceID):
		s.handleMailSendUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsMailInboxFormResource(resourceID):
		s.handleMailInboxUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsMailClaimAllFormResource(resourceID):
		s.handleMailClaimAllUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsGiftFormResource(resourceID):
		panelEnv.HandleGiftUIForm(s, pkt, subCmd, resourceID, extra)
	case ui.IsPetMountFormResource(resourceID):
		panelEnv.HandlePetMountUIForm(s, pkt, subCmd, resourceID, extra)
	case ui.IsAdvancedFormResource(resourceID):
		panelEnv.HandleAdvancedUIFormPacket(s, pkt, subCmd, resourceID, extra)
	case ui.IsPowerRankFormResource(resourceID):
		panelEnv.HandlePowerRankUIForm(s, pkt, subCmd, resourceID, extra)
	case ui.IsMohunFormResource(resourceID):
		s.handleMohunUIForm(pkt, subCmd, resourceID, extra)
	case fabao.IsFormResource(resourceID):
		s.handleFabaoUIForm(pkt, subCmd, resourceID, extra)
	case fabao.IsAppendFormResource(resourceID):
		s.handleFabaoAppendUIForm(pkt, subCmd, resourceID, extra)
	case fabao.IsReforgeFormResource(resourceID):
		s.handleFabaoReforgeUIForm(pkt, subCmd, resourceID, extra)
	case fabao.IsUpgradeFormResource(resourceID):
		s.handleFabaoUpgradeUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsWuhunFormResource(resourceID):
		s.handleWuhunUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsWingExpertFormResource(resourceID):
		panelEnv.HandleWingExpertUIForm(s, pkt, subCmd, resourceID, extra)
	case ui.IsWingReforgeFormResource(resourceID):
		panelEnv.HandleWingReforgeUIForm(s, pkt, subCmd, resourceID, extra)
	case ui.IsCostumeReforgeFormResource(resourceID):
		panelEnv.HandleCostumeReforgeUIForm(s, pkt, subCmd, resourceID, extra)
	case ui.IsEquipCraftFormResource(resourceID):
		panelEnv.HandleEquipCraftUIForm(s, pkt, subCmd, resourceID, extra)
	case ui.IsEquipAppendSelectFormResource(resourceID):
		panelEnv.HandleEquipAppendSelectUIForm(s, pkt, subCmd, resourceID, extra)
	case ui.IsEquipAppendFormResource(resourceID):
		panelEnv.HandleEquipAppendUIForm(s, pkt, subCmd, resourceID, extra)
	case ui.IsEquipSocketFormResource(resourceID):
		panelEnv.HandleEquipSocketUIForm(s, pkt, subCmd, resourceID, extra)
	case ui.IsForgeFormResource(resourceID):
		panelEnv.HandleForgeUIForm(s, pkt, subCmd, resourceID, extra)
	case resourceID == ui.SkillSoftRight:
		if s.skillUI.DetailOpen {
			s.closeSkillDetail()
		} else {
			s.closeSkillPage()
		}
	case ui.IsSkillPageResource(resourceID):
		if s.skillUI.PageOpen {
			s.handleSkillPanelAction(pkt, resourceID, extra)
		} else {
			s.openSkillPage()
		}
	default:
		return false
	}
	return true
}

func (s *GameSession) dispatchUIFormByActivePanel(pkt *protocol.Packet, subCmd, resourceID, extra int32) bool {
	petMountOpen := panelEnv.IsPetMountOwnOpen(s)
	switch {
	case s.panelUI.IsSeePlayerPageOpen() && !s.mohunUI.PageOpen && !petMountOpen:
		panelEnv.HandleSeePlayerUIForm(s, pkt, subCmd, resourceID, extra)
	case s.panelUI.IsVipPageOpen():
		panelEnv.HandleVipUIForm(s, pkt, subCmd, resourceID, extra)
	case s.panelUI.IsBulkAllocPageOpen():
		panelEnv.HandleBulkAllocUIForm(s, pkt, subCmd, resourceID, extra)
	case s.mailSendUI.QtyOpen:
		s.handleMailQtyUIForm(pkt, subCmd, resourceID, extra)
	case s.mailSendUI.PageOpen:
		s.handleMailSendUIForm(pkt, subCmd, resourceID, extra)
	case s.mailInboxUI.PageOpen:
		s.handleMailInboxUIForm(pkt, subCmd, resourceID, extra)
	case s.mailClaimAllUI.PageOpen:
		s.handleMailClaimAllUIForm(pkt, subCmd, resourceID, extra)
	case s.panelUI.IsGiftPageOpen() && !s.mohunUI.PageOpen && !petMountOpen:
		panelEnv.HandleGiftUIForm(s, pkt, subCmd, resourceID, extra)
	case petMountOpen:
		panelEnv.HandlePetMountUIForm(s, pkt, subCmd, resourceID, extra)
	case s.panelUI.IsAdvancedPageOpen():
		panelEnv.HandleAdvancedUIFormPacket(s, pkt, subCmd, resourceID, extra)
	case s.panelUI.IsPowerRankPageOpen():
		panelEnv.HandlePowerRankUIForm(s, pkt, subCmd, resourceID, extra)
	case s.mohunUI.PageOpen:
		s.handleMohunUIForm(pkt, subCmd, resourceID, extra)
	case s.fabaoUI.PageOpen:
		s.handleFabaoUIForm(pkt, subCmd, resourceID, extra)
	case s.fabaoMasterUI.PageOpen:
		switch s.fabaoMasterUI.ActiveForm {
		case fabao.AppendFormID:
			s.handleFabaoAppendUIForm(pkt, subCmd, resourceID, extra)
		case fabao.ReforgeFormID:
			s.handleFabaoReforgeUIForm(pkt, subCmd, resourceID, extra)
		case fabao.UpgradeFormID:
			s.handleFabaoUpgradeUIForm(pkt, subCmd, resourceID, extra)
		}
	case s.wuhunUI.PageOpen:
		s.handleWuhunUIForm(pkt, subCmd, resourceID, extra)
	case s.panelUI.IsWingExpertPageOpen():
		panelEnv.HandleWingExpertUIForm(s, pkt, subCmd, resourceID, extra)
	case s.panelUI.IsWingReforgePageOpen():
		panelEnv.HandleWingReforgeUIForm(s, pkt, subCmd, resourceID, extra)
	case s.panelUI.IsCostumeReforgePageOpen():
		panelEnv.HandleCostumeReforgeUIForm(s, pkt, subCmd, resourceID, extra)
	case s.panelUI.IsEquipCraftPageOpen():
		panelEnv.HandleEquipCraftUIForm(s, pkt, subCmd, resourceID, extra)
	case s.panelUI.IsEquipAppendSelectOpen():
		panelEnv.HandleEquipAppendSelectUIForm(s, pkt, subCmd, resourceID, extra)
	case s.panelUI.IsEquipAppendPageOpen():
		panelEnv.HandleEquipAppendUIForm(s, pkt, subCmd, resourceID, extra)
	case s.panelUI.IsEquipSocketPageOpen():
		panelEnv.HandleEquipSocketUIForm(s, pkt, subCmd, resourceID, extra)
	case s.panelUI.IsForgePageOpen():
		panelEnv.HandleForgeUIForm(s, pkt, subCmd, resourceID, extra)
	case s.skillUI.PageOpen:
		s.handleSkillPanelAction(pkt, resourceID, extra)
	default:
		return false
	}
	return true
}

// sendItemDetailPacket 统一发送 OpCode 1032 SubCmd 1 物品详情回包
func (s *GameSession) sendItemDetailPacket(protoID int32, desc string) {
	if s == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpItemDetail)
	pkt.AddByte(1)
	pkt.AddInt(protoID)
	pkt.AddString(desc)
	_ = s.SendPacket(pkt)
}

// sendOpenNativeFormPacket 统一发送 OpCode 1010 SubCmd 186 打开客户端原生窗体
func (s *GameSession) sendOpenNativeFormPacket(formID int32, mode int16, subCmd int16) {
	if s == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpCameraAnchor)
	pkt.AddInt(0)
	pkt.AddInt(0)
	pkt.AddShort(0)
	pkt.AddShort(mode)
	pkt.AddShort(0)
	pkt.AddInt(formID)
	pkt.AddShort(subCmd)
	_ = s.SendPacket(pkt)
}

// sendConfirmDialogPacket 统一发送 OpCode 1176 SubCmd 4 确认弹窗
func (s *GameSession) sendConfirmDialogPacket(dialogID int32, prompt string) {
	if s == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpNPCDialog)
	pkt.AddByte(4)
	pkt.AddInt(dialogID)
	pkt.AddString(prompt)
	_ = s.SendPacket(pkt)
}

// clearAllPendingNPCDialogsExcept 一次性清理其他 NPC Form 6 对话与批量输入状态（保留指定自身弹窗）
func (s *GameSession) clearAllPendingNPCDialogsExcept(keepEquipAppend bool) {
	if s == nil {
		return
	}
	s.synthUI.PendingDialog = economy.SynthDialogNone
	s.synthUI.PendingBatchConsumableID = 0
	s.warehouseUI.Reset()
	s.yunyouUI.reset()
	s.panelUI.ClearPendingDialogs(keepEquipAppend)
	s.fabaoMasterUI.ClearPendingDialog()
	s.mailSendUI.ClearPendingConfirm()
	s.clearSilverFallbackConfirm()
}

// clearAllPendingNPCDialogs 一次性清理所有 NPC Form 6 对话与批量输入状态
func (s *GameSession) clearAllPendingNPCDialogs() {
	s.clearAllPendingNPCDialogsExcept(false)
}

// clearRemovedItemRefs 在背包物品被消耗、出售、丢弃、赠送或寄出后清理各面板残留的实例引用
func (s *GameSession) clearRemovedItemRefs(instanceID int64) {
	if s == nil || instanceID == 0 {
		return
	}
	same := func(id int64) bool {
		return id == instanceID || int32(id) == int32(instanceID)
	}
	s.panelUI.ClearRemovedItemRefs(instanceID)
	if same(s.fabaoMasterUI.TargetID) {
		s.fabaoMasterUI.TargetID = 0
	}
	s.mailSendUI.ClearRemovedAttachmentRef(instanceID)
}
