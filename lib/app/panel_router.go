package app

import (
	"log"
	"sync"

	"tw_wind/config"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

// skillPanelState 技能面板翻页与详情状态
type skillPanelState struct {
	pageOpen          bool
	listPage          int
	listTab           int
	detailOpen        bool
	detailRow         int
	activeToggleSkill string
}

func (st *skillPanelState) reset() {
	st.pageOpen = false
	st.listPage = 0
	st.listTab = 0
	st.detailOpen = false
	st.detailRow = 0
}

func (st *skillPanelState) close() {
	st.pageOpen = false
	st.detailOpen = false
}

// forgePanelState 锻造与装备融合面板选中状态
type forgePanelState struct {
	pageOpen      bool
	pendingDialog int8
	subView       int8
	tab           int
	page          int
	detailOpen    bool
	targetID      int64
	gemID         int64
	sacrificeID   int64
	npcID         int32
}

func (st *forgePanelState) reset() {
	*st = forgePanelState{}
}

func (st *forgePanelState) close() {
	st.pageOpen = false
	st.pendingDialog = 0
	st.subView = 0
	st.detailOpen = false
	st.targetID = 0
	st.gemID = 0
	st.sacrificeID = 0
}

// wingExpertPanelState 羽翼合成、分解与对话菜单界面状态
type wingExpertPanelState struct {
	pageOpen      bool
	pendingDialog int8
	leftID        int64
	inspectID     int64
	npcID         int32
}

func (st *wingExpertPanelState) reset() {
	*st = wingExpertPanelState{}
}

func (st *wingExpertPanelState) close() {
	st.pageOpen = false
	st.pendingDialog = wingExpertDialogNone
	st.leftID = 0
	st.inspectID = 0
}

// equipCraftPanelState 装备锻造大师目录与配方界面状态
type equipCraftPanelState struct {
	pageOpen           bool
	pendingDialog      int8
	subView            int8
	bagTab             int8
	npcID              int32
	groupIdx           int
	tabIdx             int
	page               int
	selectedTemplateID int32
	targetTemplateID   int32
	matItemID          int64
}

func (st *equipCraftPanelState) reset() {
	*st = equipCraftPanelState{}
}

func (st *equipCraftPanelState) close() {
	st.pageOpen = false
	st.pendingDialog = equipCraftDialogNone
	st.subView = 0
	st.bagTab = 0
	st.selectedTemplateID = 0
	st.targetTemplateID = 0
	st.matItemID = 0
}

// equipAppendPanelState 装备与羽翼追加界面及属性选择子窗体状态
type equipAppendPanelState struct {
	pageOpen        bool
	selectOpen      bool
	wingMode        bool
	npcID           int32
	targetID        int64
	pendingDialog   int8
	pendingTargetID int64
	pendingOptions  []config.EquipAppendStatDef
	pendingStatKey  string
}

func (st *equipAppendPanelState) clearPendingDialog() {
	st.selectOpen = false
	st.pendingDialog = equipAppendDialogNone
	st.pendingTargetID = 0
	st.pendingOptions = nil
	st.pendingStatKey = ""
}

func (st *equipAppendPanelState) reset() {
	*st = equipAppendPanelState{}
	st.clearPendingDialog()
}

func (st *equipAppendPanelState) close() {
	st.pageOpen = false
	st.wingMode = false
	st.targetID = 0
	st.clearPendingDialog()
}

// wingReforgePanelState 羽翼洗练界面选中状态
type wingReforgePanelState struct {
	pageOpen bool
	npcID    int32
	targetID int64
}

func (st *wingReforgePanelState) reset() {
	*st = wingReforgePanelState{}
}

func (st *wingReforgePanelState) close() {
	st.pageOpen = false
	st.targetID = 0
}

// giftPanelState 赠送界面状态
type giftPanelState struct {
	pageOpen   bool
	bagTab     int8
	targetID   int32
	targetName string
}

func (st *giftPanelState) reset() {
	*st = giftPanelState{}
}

// wuhunPanelState 武魂界面状态
type wuhunPanelState struct {
	pageOpen           bool
	selectedSlot       int
	subView            int
	silverConfirmState int8
}

func (st *wuhunPanelState) reset() {
	*st = wuhunPanelState{}
}

func (st *wuhunPanelState) close() {
	st.pageOpen = false
	st.subView = wuhunSubViewMain
}

// mohunPanelState 魔魂与猎魔界面状态
type mohunPanelState struct {
	pageOpen            bool
	tab                 int
	subView             int
	selectedID          int64
	selectedEquipped    bool
	selectedInHunt      bool
	selectedInExchange  bool
	selectedSlot        int
	huntTier            int
	exchangePage        int
	exchangeSelectedIdx int
	pendingHuntConfirm  bool
	pendingHuntTier     int
	pendingHuntCount    int
}

func (st *mohunPanelState) reset() {
	*st = mohunPanelState{}
}

func (st *mohunPanelState) close() {
	st.pageOpen = false
	st.subView = mohunSubViewMain
	st.selectedInHunt = false
	st.selectedInExchange = false
	st.pendingHuntConfirm = false
}

// advancedPanelState 人物高级属性面板状态
type advancedPanelState struct {
	pageOpen bool
	tab      int
}

func (st *advancedPanelState) reset() {
	*st = advancedPanelState{}
}

// seePlayerPanelState 查看他人信息面板状态
type seePlayerPanelState struct {
	pageOpen   bool
	tab        int
	subView    int
	targetID   int32
	targetName string
}

func (st *seePlayerPanelState) reset() {
	*st = seePlayerPanelState{}
}

func (st *seePlayerPanelState) close() {
	st.pageOpen = false
	st.subView = ui.SeePlayerSubViewMain
}

// synthPanelState 材料合成与批量使用弹窗状态
type synthPanelState struct {
	pendingBatchConsumableID int64
	pendingDialog            int8
	pendingNPCID             int32
	quickMode                bool
	cancelMu                 sync.Mutex
	cancelCh                 chan struct{}
}

func (st *synthPanelState) reset() {
	st.pendingBatchConsumableID = 0
	st.pendingDialog = synthDialogNone
	st.pendingNPCID = 0
	st.quickMode = false
}

// shopConfirmState 商店储备金不足时的二次确认状态
type shopConfirmState struct {
	silverConfirmKey string
	shopPending      bool
	npcID            int32
	protoID          int32
	qty              int32
}

func (st *shopConfirmState) reset() {
	*st = shopConfirmState{}
}

// warehousePanelState 仓库对话菜单状态
type warehousePanelState struct {
	menuOpen bool
	npcID    int32
}

func (st *warehousePanelState) reset() {
	*st = warehousePanelState{}
}

// bulkAllocPanelState 批量加点界面状态与输入框缓存
type bulkAllocPanelState struct {
	pageOpen      bool
	pendingInputs [5]string
}

func (st *bulkAllocPanelState) close() {
	st.pageOpen = false
	st.pendingInputs = [5]string{}
}

func (st *bulkAllocPanelState) reset() {
	st.close()
}

// sessionPanels 集中收纳单个会话的全部动态面板与交互弹窗状态
type sessionPanels struct {
	skillUI        skillPanelState
	forgeUI        forgePanelState
	wingExpertUI   wingExpertPanelState
	wingReforgeUI  wingReforgePanelState
	equipCraftUI   equipCraftPanelState
	equipAppendUI  equipAppendPanelState
	giftUI         giftPanelState
	wuhunUI        wuhunPanelState
	mohunUI        mohunPanelState
	advancedUI     advancedPanelState
	seePlayerUI    seePlayerPanelState
	petMountUI     petMountSessionState
	mohunInspectUI mohunInspectSessionState
	vipUI          vipPanelState
	synthUI        synthPanelState
	shopConfirm    shopConfirmState
	warehouseUI    warehousePanelState
	yunyouUI       yunyouPotentialPanelState
	bulkAllocUI    bulkAllocPanelState
	mailSendUI     mailSendPanelState
	mailInboxUI    mailInboxPanelState
	mailClaimAllUI mailClaimAllPanelState
}

func (sp *sessionPanels) resetAll() {
	sp.skillUI.reset()
	sp.forgeUI.reset()
	sp.wingExpertUI.reset()
	sp.wingReforgeUI.reset()
	sp.equipCraftUI.reset()
	sp.equipAppendUI.reset()
	sp.giftUI.reset()
	sp.wuhunUI.reset()
	sp.mohunUI.reset()
	sp.advancedUI.reset()
	sp.seePlayerUI.reset()
	sp.petMountUI = petMountSessionState{}
	sp.mohunInspectUI = mohunInspectSessionState{}
	sp.vipUI.reset()
	sp.synthUI.reset()
	sp.shopConfirm.reset()
	sp.warehouseUI.reset()
	sp.yunyouUI.reset()
	sp.bulkAllocUI.reset()
	sp.mailSendUI.reset()
	sp.mailInboxUI.reset()
	sp.mailClaimAllUI.reset()
}

func (s *GameSession) resetAllPanelStates() {
	s.sessionPanels.resetAll()
}

func (s *GameSession) closeMutuallyExclusivePanels() {
	s.skillUI.close()
	s.forgeUI.close()
	s.wingExpertUI.close()
	s.wingReforgeUI.close()
	s.equipCraftUI.close()
	s.equipAppendUI.close()
	s.giftUI.reset()
	s.wuhunUI.close()
	s.mohunUI.close()
	s.seePlayerUI.close()
	s.vipUI.close()
	s.vipUI.pendingDialog = vipDialogNone
	s.advancedUI.pageOpen = false
	s.clearMohunInspectState()
	s.clearPetMountOwnState()
	s.warehouseUI.reset()
	s.yunyouUI.reset()
	s.bulkAllocUI.close()
	s.mailSendUI.close()
	s.mailInboxUI.close()
	s.mailClaimAllUI.close()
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
	case s.mailSendUI.pageOpen:
		s.handleMailSendTextBatch(pkt)
	case s.bulkAllocUI.pageOpen:
		s.handleBulkAllocTextBatch(pkt)
	case s.vipUI.pageOpen && s.vipUI.subView == vipSubViewTrumpet:
		s.handleVipTrumpetTextBatch(pkt)
	}
}

func (s *GameSession) handleUIFormClose(resourceID int32) {
	switch resourceID {
	case ui.ForgeFormID, ui.ForgeFormBase:
		s.forgeUI.close()
		s.clearSilverFallbackConfirm()
	case ui.WingExpertFormID, ui.WingExpertFormBase:
		s.wingExpertUI.close()
		s.clearSilverFallbackConfirm()
	case ui.WingReforgeFormID, ui.WingReforgeFormBase:
		s.wingReforgeUI.close()
	case ui.EquipCraftFormID, ui.EquipCraftFormBase:
		s.equipCraftUI.close()
	case ui.EquipAppendSelectFormID, ui.EquipAppendSelectFormBase:
		s.equipAppendUI.clearPendingDialog()
		if s.equipAppendUI.pageOpen {
			s.refreshEquipAppendInPlace()
		}
	case ui.EquipAppendFormID, ui.EquipAppendFormBase:
		if !s.equipAppendUI.selectOpen {
			s.equipAppendUI.close()
			s.clearSilverFallbackConfirm()
		} else {
			s.equipAppendUI.pageOpen = false
		}
	case ui.GiftFormID, ui.GiftFormBase:
		s.giftUI.reset()
	case ui.WuhunFormID, ui.WuhunFormBase:
		s.wuhunUI.close()
	case ui.MohunFormID, ui.MohunFormBase, ui.LiemoFormID:
		s.mohunUI.close()
		s.clearMohunInspectState()
	case ui.AdvancedFormID, ui.AdvancedFormBase:
		s.advancedUI.pageOpen = false
	case ui.PetMountFormID, ui.PetMountFormBase:
		s.clearPetMountOwnState()
	case ui.SeePlayerFormID, ui.SeePlayerFormBase:
		s.seePlayerUI.close()
		s.clearMohunInspectState()
	case ui.BulkAllocFormID, ui.BulkAllocFormBase:
		s.bulkAllocUI.close()
	case ui.MailQtyFormID, ui.MailQtyFormBase:
		s.mailSendUI.clearQtyState()
	case ui.MailSendFormID, ui.MailSendFormBase:
		s.mailSendUI.close()
	case ui.MailInboxFormID, ui.MailInboxFormBase:
		s.mailInboxUI.close()
	case ui.MailClaimAllFormID, ui.MailClaimAllFormBase:
		s.mailClaimAllUI.close()
	case ui.VipFormID, ui.VipFormBase:
		s.vipUI.close()
	case ui.TrumpetFormID:
		// 关闭原生千里传音窗体（Form 151）时保留下方的 VIP 特权面板状态
	default:
		s.skillUI.close()
	}
}

func (s *GameSession) closeTransientMenuPanels() {
	s.wingExpertUI.pageOpen = false
	s.wingReforgeUI.pageOpen = false
	s.equipCraftUI.pageOpen = false
	s.equipAppendUI.pageOpen = false
	s.equipAppendUI.clearPendingDialog()
	s.giftUI.pageOpen = false
	s.mailSendUI.close()
	s.mailInboxUI.close()
	s.mailClaimAllUI.close()
	s.vipUI.close()
	s.vipUI.pendingDialog = vipDialogNone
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
	case ui.AdvancedMenuResource:
		s.OpenAdvancedPanel()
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
		s.OpenSeePlayerPanel(extra, extractSeePlayerTargetName(pkt, extra))
	case ui.VipMenuResource:
		s.OpenVipPanel()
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
		s.handleSeePlayerUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsVipFormResource(resourceID):
		s.handleVipUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsBulkAllocFormResource(resourceID):
		s.handleBulkAllocUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsMailQtyFormResource(resourceID):
		s.handleMailQtyUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsMailSendFormResource(resourceID):
		s.handleMailSendUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsMailInboxFormResource(resourceID):
		s.handleMailInboxUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsMailClaimAllFormResource(resourceID):
		s.handleMailClaimAllUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsGiftFormResource(resourceID):
		s.handleGiftUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsPetMountFormResource(resourceID):
		s.handlePetMountUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsAdvancedFormResource(resourceID):
		s.handleAdvancedUIForm(subCmd, resourceID)
	case ui.IsMohunFormResource(resourceID):
		s.handleMohunUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsWuhunFormResource(resourceID):
		s.handleWuhunUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsWingExpertFormResource(resourceID):
		s.handleWingExpertUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsWingReforgeFormResource(resourceID):
		s.handleWingReforgeUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsEquipCraftFormResource(resourceID):
		s.handleEquipCraftUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsEquipAppendSelectFormResource(resourceID):
		s.handleEquipAppendSelectUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsEquipAppendFormResource(resourceID):
		s.handleEquipAppendUIForm(pkt, subCmd, resourceID, extra)
	case ui.IsForgeFormResource(resourceID):
		s.handleForgeUIForm(pkt, subCmd, resourceID, extra)
	case resourceID == ui.SkillSoftRight:
		if s.skillUI.detailOpen {
			s.closeSkillDetail()
		} else {
			s.closeSkillPage()
		}
	case ui.IsSkillPageResource(resourceID):
		if s.skillUI.pageOpen {
			s.handleSkillPanelAction(resourceID, extra)
		} else {
			s.openSkillPage()
		}
	default:
		return false
	}
	return true
}

func (s *GameSession) dispatchUIFormByActivePanel(pkt *protocol.Packet, subCmd, resourceID, extra int32) bool {
	switch {
	case s.seePlayerUI.pageOpen && !s.mohunUI.pageOpen && !s.isPetMountOwnOpen():
		s.handleSeePlayerUIForm(pkt, subCmd, resourceID, extra)
	case s.vipUI.pageOpen:
		s.handleVipUIForm(pkt, subCmd, resourceID, extra)
	case s.bulkAllocUI.pageOpen:
		s.handleBulkAllocUIForm(pkt, subCmd, resourceID, extra)
	case s.mailSendUI.qtyOpen:
		s.handleMailQtyUIForm(pkt, subCmd, resourceID, extra)
	case s.mailSendUI.pageOpen:
		s.handleMailSendUIForm(pkt, subCmd, resourceID, extra)
	case s.mailInboxUI.pageOpen:
		s.handleMailInboxUIForm(pkt, subCmd, resourceID, extra)
	case s.mailClaimAllUI.pageOpen:
		s.handleMailClaimAllUIForm(pkt, subCmd, resourceID, extra)
	case s.giftUI.pageOpen && !s.mohunUI.pageOpen && !s.isPetMountOwnOpen():
		s.handleGiftUIForm(pkt, subCmd, resourceID, extra)
	case s.isPetMountOwnOpen():
		s.handlePetMountUIForm(pkt, subCmd, resourceID, extra)
	case s.advancedUI.pageOpen:
		s.handleAdvancedUIForm(subCmd, resourceID)
	case s.mohunUI.pageOpen:
		s.handleMohunUIForm(pkt, subCmd, resourceID, extra)
	case s.wuhunUI.pageOpen:
		s.handleWuhunUIForm(pkt, subCmd, resourceID, extra)
	case s.wingExpertUI.pageOpen:
		s.handleWingExpertUIForm(pkt, subCmd, resourceID, extra)
	case s.wingReforgeUI.pageOpen:
		s.handleWingReforgeUIForm(pkt, subCmd, resourceID, extra)
	case s.equipCraftUI.pageOpen:
		s.handleEquipCraftUIForm(pkt, subCmd, resourceID, extra)
	case s.equipAppendUI.selectOpen:
		s.handleEquipAppendSelectUIForm(pkt, subCmd, resourceID, extra)
	case s.equipAppendUI.pageOpen:
		s.handleEquipAppendUIForm(pkt, subCmd, resourceID, extra)
	case s.forgeUI.pageOpen:
		s.handleForgeUIForm(pkt, subCmd, resourceID, extra)
	case s.skillUI.pageOpen:
		s.handleSkillPanelAction(resourceID, extra)
	default:
		return false
	}
	return true
}
