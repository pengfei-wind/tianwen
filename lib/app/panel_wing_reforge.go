package app

import (
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

// OpenWingReforgePanel 打开羽翼洗练界面（Form 194），若当前已穿戴羽翼则自动放入左槽
func (s *GameSession) OpenWingReforgePanel(npcID int32) {
	if s == nil || s.player == nil {
		return
	}

	s.closeMutuallyExclusivePanels()
	s.wingReforgeUI.reset()
	if npcID > 0 {
		s.wingReforgeUI.npcID = npcID
	} else {
		s.wingReforgeUI.npcID = wingAppendDefaultNPCID
	}

	if s.player.Equipment != nil {
		s.player.Equipment.mu.RLock()
		if eq := s.player.Equipment.Slots[int16(EquipSlotWing)]; eq != nil && eq.IsWing() {
			s.wingReforgeUI.targetID = eq.InstanceID
		}
		s.player.Equipment.mu.RUnlock()
	}

	s.wingReforgeUI.pageOpen = true
	uiBytes := ui.BuildWingReforgeUI(forgeBagRowCount(s.player))
	s.sendUIFormOpen(ui.WingReforgeFormID, "194.ui", uiBytes, ui.WingReforgeSlotPopupMenuSpec, ui.WingReforgeBagPopupMenuSpec)
	_ = s.SendPacket(ui.WingReforgePlainFlagsPacket())
	s.refreshWingReforgeInPlace()
}

func (s *GameSession) closeWingReforgePage() {
	s.wingReforgeUI.close()
	s.sendUIFormClose(ui.WingReforgeFormID)
}

func (s *GameSession) sendWingReforgeNotice(msg string) {
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
}

func (s *GameSession) findSelectedWingReforgeItem() (*Item, bool) {
	if s == nil || s.player == nil || s.wingReforgeUI.targetID <= 0 {
		return nil, false
	}
	if it, _, ok := s.player.FindEquippedItem(s.wingReforgeUI.targetID); ok && it != nil && it.IsWing() {
		return it, true
	}
	if it, _, ok := s.player.FindBagItem(s.wingReforgeUI.targetID); ok && it != nil && it.IsWing() {
		return it, false
	}
	return nil, false
}

func (s *GameSession) sendWingWutongCrystalDetail() {
	if s == nil || s.player == nil {
		return
	}
	owned := s.player.CountWingWutongCrystals()
	resPkt := protocol.NewPacket(protocol.OpItemDetail)
	resPkt.AddByte(1)
	resPkt.AddInt(config.WingWutongCrystalID)
	resPkt.AddString(config.FormatWingWutongCrystalDetailDescription(owned))
	_ = s.SendPacket(resPkt)
}

func (s *GameSession) refreshWingReforgeInPlace() {
	if s.player == nil {
		return
	}

	selected, isEquipped := s.findSelectedWingReforgeItem()
	if selected == nil {
		s.wingReforgeUI.targetID = 0
	}

	s.sendUIText(ui.WingReforgeFormBase, "羽翼洗练_@洗练_@返回")
	s.sendUIText(ui.WingReforgeBtnDo, "0洗练羽翼")

	wingSpec := fmt.Sprintf("$%d@0@0", equipCraftEmptySlotIconID)
	owned := s.player.CountWingWutongCrystals()
	crystalID := config.WingWutongCrystalID
	crystalSpec := fmt.Sprintf("#%d@%d@0@%d", uint32(crystalID), owned, crystalID)

	statusText := "0请放入羽翼装备进行洗练"
	bonusText := "9当前：无附加属性"

	if selected != nil {
		selected.SyncMetaFromTemplate()
		qTier := selected.Quality
		if qTier < config.QualityCommon {
			qTier = config.QualityCommon
		}
		colorDigit := forgeTitleColorDigit(qTier)
		clientProto := config.ClientPrototypeID(selected.TemplateID, qTier)
		wingSpec = fmt.Sprintf("#%d@0@0@%d", uint32(clientProto), selected.InstanceID)

		locLabel := "(背包)"
		if isEquipped {
			locLabel = "(已穿戴)"
		}
		statusText = fmt.Sprintf("%d%s%s %d级", colorDigit, selected.Name, locLabel, selected.RequiredLevel)

		bp := config.EquipmentBonusPoints{
			Strength:  selected.BonusPoints.Strength,
			Defense:   selected.BonusPoints.Defense,
			Vitality:  selected.BonusPoints.Vitality,
			Intellect: selected.BonusPoints.Intellect,
			Agility:   selected.BonusPoints.Agility,
		}
		if lines := bp.FormatDetailLines(); len(lines) > 0 {
			bonusText = "4当前：" + strings.Join(lines, " ")
		}
	}

	costPrefix := "0"
	if owned < 1 {
		costPrefix = "2"
	}
	costText := fmt.Sprintf("%s消耗：%sx1 (拥有:%d)", costPrefix, config.WingWutongCrystalName, owned)

	s.sendUIText(ui.WingReforgeWingSlotTable, wingSpec)
	s.sendUIText(ui.WingReforgeCrystalSlotTable, crystalSpec)
	s.sendUIText(ui.WingReforgeStatusLabel, statusText)
	s.sendUIText(ui.WingReforgeBonusLabel, bonusText)
	s.sendUIText(ui.WingReforgeCostLabel, costText)
	s.sendUIText(ui.WingReforgeBagTable, s.renderEquipAppendBagCells())
}

func (s *GameSession) handleWingReforgeUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}
	if subCmd == 5 {
		s.wingReforgeUI.close()
		return
	}
	if !s.wingReforgeUI.pageOpen {
		s.wingReforgeUI.pageOpen = true
	}

	if resourceID == ui.WingReforgeSoftRight || resourceID == ui.SkillSoftRight {
		s.closeWingReforgePage()
		return
	}

	switch resourceID {
	case ui.WingReforgeBagTable:
		s.handleWingReforgeBagClick(pkt, extra)
	case ui.WingReforgeWingSlotTable:
		s.handleWingReforgeWingSlotClick(pkt)
	case ui.WingReforgeCrystalSlotTable:
		s.sendWingWutongCrystalDetail()
	case ui.WingReforgeBtnDo, ui.WingReforgeSoftLeft:
		s.doWingReforge()
	case ui.WingReforgeBtnInspect:
		selected, _ := s.findSelectedWingReforgeItem()
		if selected == nil {
			s.sendWingReforgeNotice("请先放入羽翼装备再查看属性")
			s.refreshWingReforgeInPlace()
			return
		}
		s.sendForgeItemDetail(selected)
	case ui.WingReforgeBtnClear:
		s.wingReforgeUI.targetID = 0
		s.refreshWingReforgeInPlace()
	default:
		s.refreshWingReforgeInPlace()
	}
}

func (s *GameSession) handleWingReforgeBagClick(pkt *protocol.Packet, extra int32) {
	grid := s.buildForgeBagGridCells()
	selected := s.resolveEquipAppendBagItem(pkt, extra, grid)
	if selected == nil {
		s.sendWingReforgeNotice("该格子为空")
		s.refreshWingReforgeInPlace()
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	if actionCode == 2 {
		s.sendForgeItemDetail(selected)
		return
	}

	if !selected.IsWing() {
		s.sendWingReforgeNotice("请放入羽翼装备进行洗练")
		s.refreshWingReforgeInPlace()
		return
	}

	s.wingReforgeUI.targetID = selected.InstanceID
	s.refreshWingReforgeInPlace()
}

func (s *GameSession) handleWingReforgeWingSlotClick(pkt *protocol.Packet) {
	selected, _ := s.findSelectedWingReforgeItem()
	if selected == nil {
		s.wingReforgeUI.targetID = 0
		s.sendWingReforgeNotice("请先在下方背包放入羽翼装备")
		s.refreshWingReforgeInPlace()
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	switch actionCode {
	case 1:
		s.doWingReforge()
	case 2:
		s.sendForgeItemDetail(selected)
	case 3:
		s.wingReforgeUI.targetID = 0
		s.refreshWingReforgeInPlace()
	default:
		s.sendForgeItemDetail(selected)
	}
}

func (s *GameSession) doWingReforge() {
	selected, _ := s.findSelectedWingReforgeItem()
	if selected == nil {
		s.wingReforgeUI.targetID = 0
		s.sendWingReforgeNotice("请先放入羽翼装备进行洗练")
		s.refreshWingReforgeInPlace()
		return
	}

	res, err := s.player.ReforgeWingBonusPoints(selected.InstanceID)
	if err != nil {
		s.sendWingReforgeNotice(err.Error())
		s.refreshWingReforgeInPlace()
		return
	}

	for _, rmID := range res.RemovedCrystalIDs {
		s.sendInventoryRemovePacket(rmID)
	}
	for _, entry := range res.UpdatedCrystals {
		if entry.Item != nil {
			s.sendItemSyncPacket(entry.Item, 0, entry.GridSlot)
		}
	}

	if res.Item != nil {
		if res.IsEquipped {
			s.sendItemSyncPacket(res.Item, int8(res.Item.Slot), 0)
			s.SyncVitals()
		} else {
			gridSlot := res.ContainerSlot - 1
			if gridSlot < 0 {
				gridSlot = 0
			}
			s.sendItemSyncPacket(res.Item, 0, gridSlot)
		}
	}

	_ = s.SavePlayer()

	bp := config.EquipmentBonusPoints{
		Strength:  res.NewBonus.Strength,
		Defense:   res.NewBonus.Defense,
		Vitality:  res.NewBonus.Vitality,
		Intellect: res.NewBonus.Intellect,
		Agility:   res.NewBonus.Agility,
	}
	if lines := bp.FormatDetailLines(); len(lines) > 0 {
		s.sendWingReforgeNotice(fmt.Sprintf("洗练成功！【%s】获得附加属性：%s（消耗 %sx1）", res.Item.Name, strings.Join(lines, "、"), config.WingWutongCrystalName))
	} else {
		s.sendWingReforgeNotice(fmt.Sprintf("洗练完成！【%s】本次未附加属性（消耗 %sx1）", res.Item.Name, config.WingWutongCrystalName))
	}
	s.refreshWingReforgeInPlace()
}
