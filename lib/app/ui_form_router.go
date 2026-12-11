package app

import "tw_wind/lib/protocol"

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
		s.handleBulkAllocTextBatch(pkt)
		return
	}
	if s.handleUIFormMenuOpen(pkt, resourceID, extra) {
		return
	}
	if s.dispatchUIFormByResource(pkt, subCmd, resourceID, extra) {
		return
	}
	s.dispatchUIFormByActivePanel(pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleUIFormClose(resourceID int32) {
	switch resourceID {
	case ForgeFormID, ForgeFormBase:
		s.forgeUI.close()
		s.clearSilverFallbackConfirm()
	case WingExpertFormID, WingExpertFormBase:
		s.wingExpertUI.close()
		s.clearSilverFallbackConfirm()
	case EquipCraftFormID, EquipCraftFormBase:
		s.equipCraftUI.close()
	case GiftFormID, GiftFormBase:
		s.giftUI.reset()
	case WuhunFormID, WuhunFormBase:
		s.wuhunUI.close()
	case MohunFormID, MohunFormBase, LiemoFormID:
		s.mohunUI.close()
		s.clearMohunInspectState()
	case AdvancedFormID, AdvancedFormBase:
		s.advancedUI.pageOpen = false
	case PetMountFormID, PetMountFormBase:
		s.clearPetMountOwnState()
	case SeePlayerFormID, SeePlayerFormBase:
		s.seePlayerUI.close()
		s.clearMohunInspectState()
	case BulkAllocFormID, BulkAllocFormBase:
		s.bulkAllocUI.close()
	default:
		s.skillUI.close()
	}
}

func (s *GameSession) closeTransientMenuPanels() {
	s.wingExpertUI.pageOpen = false
	s.equipCraftUI.pageOpen = false
	s.giftUI.pageOpen = false
	s.clearSilverFallbackConfirm()
}

func (s *GameSession) handleUIFormMenuOpen(pkt *protocol.Packet, resourceID, extra int32) bool {
	switch resourceID {
	case SkillMenuResource:
		s.openSkillPage()
	case WuhunMenuResource:
		s.OpenWuhunPanel()
	case MohunMenuResource:
		s.closeTransientMenuPanels()
		tab := mohunTabPlayerIdx
		if extra == 1 {
			tab = mohunTabPetIdx
		}
		s.OpenMohunPanelOnTab(tab)
	case LiemoMenuResource:
		s.closeTransientMenuPanels()
		s.OpenMohunHuntPage()
	case AdvancedMenuResource:
		s.OpenAdvancedPanel()
	case PetMountMenuResource:
		s.closeTransientMenuPanels()
		tab := petMountTabPetIdx
		if extra == 2 {
			tab = petMountTabMountIdx
		}
		s.OpenPetMountPanel(tab)
	case StatRespecMenuResource:
		s.closeTransientMenuPanels()
		s.OpenStatRespecPanel()
	case BulkAllocFormBase:
		s.closeTransientMenuPanels()
		s.OpenBulkAllocPanel()
	case SeePlayerFormBase:
		s.closeTransientMenuPanels()
		s.OpenSeePlayerPanel(extra, extractSeePlayerTargetName(pkt, extra))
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
	case isSeePlayerFormResource(resourceID):
		s.handleSeePlayerUIForm(pkt, subCmd, resourceID, extra)
	case isBulkAllocFormResource(resourceID):
		s.handleBulkAllocUIForm(pkt, subCmd, resourceID, extra)
	case isGiftFormResource(resourceID):
		s.handleGiftUIForm(pkt, subCmd, resourceID, extra)
	case isPetMountFormResource(resourceID):
		s.handlePetMountUIForm(pkt, subCmd, resourceID, extra)
	case isAdvancedFormResource(resourceID):
		s.handleAdvancedUIForm(subCmd, resourceID)
	case isMohunFormResource(resourceID):
		s.handleMohunUIForm(pkt, subCmd, resourceID, extra)
	case isWuhunFormResource(resourceID):
		s.handleWuhunUIForm(pkt, subCmd, resourceID, extra)
	case isWingExpertFormResource(resourceID):
		s.handleWingExpertUIForm(pkt, subCmd, resourceID, extra)
	case isEquipCraftFormResource(resourceID):
		s.handleEquipCraftUIForm(pkt, subCmd, resourceID, extra)
	case isForgeFormResource(resourceID):
		s.handleForgeUIForm(pkt, subCmd, resourceID, extra)
	case resourceID == SkillSoftRight:
		if s.skillUI.detailOpen {
			s.closeSkillDetail()
		} else {
			s.closeSkillPage()
		}
	case isSkillPageResource(resourceID):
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

func (s *GameSession) dispatchUIFormByActivePanel(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	switch {
	case s.seePlayerUI.pageOpen && !s.mohunUI.pageOpen && !s.isPetMountOwnOpen():
		s.handleSeePlayerUIForm(pkt, subCmd, resourceID, extra)
	case s.bulkAllocUI.pageOpen:
		s.handleBulkAllocUIForm(pkt, subCmd, resourceID, extra)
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
	case s.equipCraftUI.pageOpen:
		s.handleEquipCraftUIForm(pkt, subCmd, resourceID, extra)
	case s.forgeUI.pageOpen:
		s.handleForgeUIForm(pkt, subCmd, resourceID, extra)
	case s.skillUI.pageOpen:
		s.handleSkillPanelAction(resourceID, extra)
	}
}
