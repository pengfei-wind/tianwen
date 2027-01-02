package panel

import (
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	costumeReforgeDialogNone int8 = 0
	costumeReforgeDialogMain int8 = 1
)

type costumeReforgePanelState struct {
	pageOpen      bool
	pendingDialog int8
	npcID         int32
	targetID      int64
}

func (st *costumeReforgePanelState) reset() {
	if st == nil {
		return
	}
	*st = costumeReforgePanelState{}
}

func (st *costumeReforgePanelState) close() {
	if st == nil {
		return
	}
	st.pageOpen = false
	st.targetID = 0
}

// OpenCostumeReforgeMenu 打开西长安城时装洗炼 Form 6 选择菜单
func (e *Env[S]) OpenCostumeReforgeMenu(s S, npcID int32) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	s.ClearAllPendingNPCDialogs()

	st := &s.PanelState().CostumeReforgeUI
	st.pendingDialog = costumeReforgeDialogMain
	if npcID > 0 {
		st.npcID = npcID
	} else {
		st.npcID = npc.CostumeReforgeNPCID
	}

	s.SendTaskDialog(0, 0, 1, "霓裳流彩映仙姿，灵晶濯衣焕新颜！少侠今日需要办理哪项业务？")
	s.SendTaskDialog(0, 1, 2, "时装洗炼")
	s.SendTaskDialog(0, 2, 2, "再见。")
	s.SendTaskDialog(0, 0, 100, "")
}

func (e *Env[S]) handleCostumeReforgeDialog(s S, idxTask int8) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	npcID := s.PanelState().CostumeReforgeUI.npcID
	s.PanelState().CostumeReforgeUI.pendingDialog = costumeReforgeDialogNone
	if idxTask == 1 {
		e.OpenCostumeReforgePanel(s, npcID)
	}
}

// OpenCostumeReforgePanel 打开时装洗炼界面（Form 196）
func (e *Env[S]) OpenCostumeReforgePanel(s S, npcID int32) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	s.CloseMutuallyExclusivePanels()
	s.ClearAllPendingNPCDialogs()

	st := &s.PanelState().CostumeReforgeUI
	st.reset()
	st.pageOpen = true
	if npcID > 0 {
		st.npcID = npcID
	} else {
		st.npcID = npc.CostumeReforgeNPCID
	}

	if s.Player().Equipment != nil {
		if eq := s.Player().Equipment.Slots[int16(player.EquipSlotCostume)]; eq != nil && eq.IsCostume() {
			st.targetID = eq.InstanceID
		}
	}
	if st.targetID == 0 && s.Player().Bag != nil {
		for slot := int16(1); slot <= s.Player().Bag.Capacity; slot++ {
			if it := s.Player().Bag.Slots[slot]; it != nil && it.IsCostume() {
				st.targetID = it.InstanceID
				break
			}
		}
	}

	uiBytes := ui.BuildCostumeReforgeUI(forgeBagRowCount(s.Player()))
	s.SendUIFormOpen(ui.CostumeReforgeFormID, "196.ui", uiBytes, ui.CostumeReforgeBagPickPopupMenuSpec)
	_ = s.SendPacket(ui.CostumeReforgePlainFlagsPacket())
	e.refreshCostumeReforgeInPlace(s)
}

func (e *Env[S]) closeCostumeReforgePage(s S) {
	s.PanelState().CostumeReforgeUI.close()
	s.SendUIFormClose(ui.CostumeReforgeFormID)
}

func (e *Env[S]) findSelectedCostumeReforgeItem(s S) (*player.Item, bool) {
	if s.IsNil() || s.Player() == nil || s.PanelState().CostumeReforgeUI.targetID <= 0 {
		return nil, false
	}
	targetID := s.PanelState().CostumeReforgeUI.targetID
	if it, _, ok := s.Player().FindEquippedItem(targetID); ok && it != nil && it.IsCostume() {
		return it, true
	}
	if it, _, ok := s.Player().FindBagItem(targetID); ok && it != nil && it.IsCostume() {
		return it, false
	}
	return nil, false
}

func (e *Env[S]) sendCostumeReforgeCrystalDetail(s S) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	owned := s.Player().CountCostumeReforgeCrystals()
	s.SendItemDetail(config.CostumeReforgeCrystalID, config.FormatCostumeReforgeCrystalDetailDescription(owned))
}

func (e *Env[S]) refreshCostumeReforgeInPlace(s S) {
	if s.Player() == nil {
		return
	}

	selected, _ := e.findSelectedCostumeReforgeItem(s)
	if selected == nil {
		s.PanelState().CostumeReforgeUI.targetID = 0
	}

	s.SendUIText(ui.CostumeReforgeFormBase, "时装洗炼_@确定_@返回")
	s.SendUIText(ui.CostumeReforgeStatusLabel, "0请选择要洗炼的时装:")
	s.SendUIText(ui.CostumeReforgeMatTitleLabel, "0洗炼所需材料:")
	s.SendUIText(ui.CostumeReforgeEffectTitleLabel, "0洗炼效果:")
	s.SendUIText(ui.CostumeReforgeBtnDo, "0确认洗炼")

	bonusSummary := "0洗炼可重新生成时装附加属性点"
	slotSpec := fmt.Sprintf("$%d@%d@0_@0请点击选择时装@%d@0", ui.CostumeReforgeEmptySlotIconID, ui.CostumeReforgeBagActionCode, ui.CostumeReforgeBagActionCode)
	if selected != nil {
		selected.SyncMetaFromTemplate()
		bp := selected.GetTotalBonusPoints()
		if lines := (config.EquipmentBonusPoints{
			Strength:  bp.Strength,
			Defense:   bp.Defense,
			Vitality:  bp.Vitality,
			Intellect: bp.Intellect,
			Agility:   bp.Agility,
		}).FormatDetailLines(); len(lines) > 0 {
			bonusSummary = "4当前：" + strings.Join(lines, " ")
		}
		slotSpec = fmt.Sprintf("#%d@0@%d@%d_@0%s@%d@%d", uint32(selected.TemplateID), ui.CostumeReforgeBagActionCode, selected.InstanceID, selected.Name, ui.CostumeReforgeBagActionCode, selected.InstanceID)
	}
	s.SendUIText(ui.CostumeReforgeBonusLabel, bonusSummary)

	owned := s.Player().CountCostumeReforgeCrystals()
	crystalID := config.CostumeReforgeCrystalID
	crystalSpec := fmt.Sprintf("#%d@0@%d@%d", uint32(crystalID), ui.CostumeReforgeDirectActionCode, crystalID)
	costPrefix := "0"
	if owned < 1 {
		costPrefix = "2"
	}
	costText := fmt.Sprintf("%s%s×1    [剩余%d]", costPrefix, config.CostumeReforgeCrystalName, owned)

	s.SendUIText(ui.CostumeReforgeSlotTable, slotSpec)
	s.SendUIText(ui.CostumeReforgeCrystalSlotTable, crystalSpec)
	s.SendUIText(ui.CostumeReforgeCostLabel, costText)
}

// HandleCostumeReforgeUIForm 处理 Form 196 时装洗炼界面交互事件
func (e *Env[S]) HandleCostumeReforgeUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.Player() == nil {
		return
	}
	if subCmd == 5 {
		s.PanelState().CostumeReforgeUI.close()
		return
	}
	if !s.PanelState().CostumeReforgeUI.pageOpen {
		s.PanelState().CostumeReforgeUI.pageOpen = true
	}

	if resourceID == ui.CostumeReforgeSoftRight || resourceID == ui.SkillSoftRight {
		e.closeCostumeReforgePage(s)
		return
	}

	switch resourceID {
	case ui.CostumeReforgeBagTable:
		e.handleCostumeReforgeBagClick(s, pkt, extra)
	case ui.CostumeReforgeSlotTable:
		e.handleCostumeReforgeSlotClick(s, pkt)
	case ui.CostumeReforgeCrystalSlotTable:
		e.sendCostumeReforgeCrystalDetail(s)
	case ui.CostumeReforgeBtnDo, ui.CostumeReforgeSoftLeft:
		e.doCostumeReforge(s)
	case ui.CostumeReforgeBtnInspect:
		selected, _ := e.findSelectedCostumeReforgeItem(s)
		if selected == nil {
			s.SendNotice("请先放入时装再查看属性")
			e.refreshCostumeReforgeInPlace(s)
			return
		}
		e.sendForgeItemDetail(s, selected)
	case ui.CostumeReforgeBtnClear:
		s.PanelState().CostumeReforgeUI.targetID = 0
		e.refreshCostumeReforgeInPlace(s)
	default:
		e.refreshCostumeReforgeInPlace(s)
	}
}

func (e *Env[S]) handleCostumeReforgeBagClick(s S, pkt *protocol.Packet, extra int32) {
	grid := e.buildForgeBagGridCells(s)
	selected := e.resolveEquipAppendBagItem(s, pkt, extra, grid)
	if selected == nil {
		s.SendNotice("该格子为空")
		e.refreshCostumeReforgeInPlace(s)
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}
	if actionCode == 2 {
		e.sendForgeItemDetail(s, selected)
		return
	}
	if !selected.IsCostume() {
		s.SendNotice("请放入时装进行洗炼")
		e.refreshCostumeReforgeInPlace(s)
		return
	}

	s.PanelState().CostumeReforgeUI.targetID = selected.InstanceID
	e.refreshCostumeReforgeInPlace(s)
}

func (e *Env[S]) handleCostumeReforgeSlotClick(s S, pkt *protocol.Packet) {
	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	var pickedID int64
	if len(pkt.Elements) >= 4 {
		if idVal, ok := pkt.GetInteger(3); ok && idVal > 0 {
			pickedID = idVal
		}
	}

	if pickedID > 0 {
		var picked *player.Item
		if it, _, ok := s.Player().FindBagItem(pickedID); ok && it != nil {
			picked = it
		} else if it, _, ok := s.Player().FindEquippedItem(pickedID); ok && it != nil {
			picked = it
		}
		if picked != nil {
			if actionCode == 2 {
				e.sendForgeItemDetail(s, picked)
				return
			}
			if !picked.IsCostume() {
				s.SendNotice("请放入时装进行洗炼")
				return
			}
			s.PanelState().CostumeReforgeUI.targetID = picked.InstanceID
			s.SendUIFormClose(ui.CostumeReforgeNativeBagFormID)
			e.refreshCostumeReforgeInPlace(s)
			return
		}
	}

	selected, _ := e.findSelectedCostumeReforgeItem(s)
	if selected == nil {
		s.PanelState().CostumeReforgeUI.targetID = 0
		e.refreshCostumeReforgeInPlace(s)
		return
	}

	switch actionCode {
	case 1:
		e.doCostumeReforge(s)
	case 2:
		e.sendForgeItemDetail(s, selected)
	case 3:
		s.PanelState().CostumeReforgeUI.targetID = 0
		e.refreshCostumeReforgeInPlace(s)
	default:
		e.sendForgeItemDetail(s, selected)
	}
}

func (e *Env[S]) doCostumeReforge(s S) {
	selected, _ := e.findSelectedCostumeReforgeItem(s)
	if selected == nil {
		s.PanelState().CostumeReforgeUI.targetID = 0
		s.SendNotice("请先放入时装进行洗炼")
		e.refreshCostumeReforgeInPlace(s)
		return
	}

	res, err := s.Player().ReforgeCostumeBonusPoints(selected.InstanceID)
	if err != nil {
		s.SendNotice(err.Error())
		e.refreshCostumeReforgeInPlace(s)
		return
	}

	for _, rmID := range res.RemovedCrystalIDs {
		s.SendInventoryRemove(rmID)
	}
	for _, entry := range res.UpdatedCrystals {
		if entry.Item != nil {
			s.SendItemSync(entry.Item, 0, entry.GridSlot)
		}
	}

	if res.Item != nil {
		if res.IsEquipped {
			s.SendItemSync(res.Item, int8(res.Item.Slot), 0)
			s.SyncVitals()
		} else {
			gridSlot := res.ContainerSlot - 1
			if gridSlot < 0 {
				gridSlot = 0
			}
			s.SendItemSync(res.Item, 0, gridSlot)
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
		s.SendNotice(fmt.Sprintf("洗炼成功！【%s】获得附加属性：%s（消耗 %s×1）", res.Item.Name, strings.Join(lines, "、"), config.CostumeReforgeCrystalName))
	} else {
		s.SendNotice(fmt.Sprintf("洗炼完成！【%s】本次未附加属性（消耗 %s×1）", res.Item.Name, config.CostumeReforgeCrystalName))
	}
	e.refreshCostumeReforgeInPlace(s)
}
