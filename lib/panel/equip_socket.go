package panel

import (
	"fmt"
	"sort"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	equipSocketDialogNone        int8 = 0
	equipSocketDialogConfirmOpen int8 = 1
)

// equipSocketPanelState 记录 Form 201 装备镶嵌面板的当前装备、原生选石目标槽位及挂起弹窗状态
type equipSocketPanelState struct {
	pageOpen         bool
	targetID         int64
	pendingInlaySlot int8
	pendingDialog    int8
	pendingTargetID  int64
	pendingSlot      int8
}

func (st *equipSocketPanelState) clearPendingDialog() {
	if st == nil {
		return
	}
	st.pendingDialog = equipSocketDialogNone
	st.pendingTargetID = 0
	st.pendingSlot = 0
}

func (st *equipSocketPanelState) reset() {
	if st == nil {
		return
	}
	*st = equipSocketPanelState{}
}

func (st *equipSocketPanelState) close() {
	if st == nil {
		return
	}
	st.pageOpen = false
	st.targetID = 0
	st.pendingInlaySlot = 0
	st.clearPendingDialog()
}

// isSocketableBagEquipment 判断物品是否为可使用龙角开启凹槽的普通装备（排除法宝、羽翼与时装）
func isSocketableBagEquipment(it *player.Item) bool {
	if it == nil || (it.Type != player.ItemTypeEquip && it.Slot == player.EquipSlotNone) {
		return false
	}
	it.SyncMetaFromTemplate()
	return !it.IsCostume() && !it.IsFabao() && !it.IsWing()
}

// OpenEquipSocketPanel 打开与原版 17.ui 外观一致的 Form 201 装备镶嵌面板，仅允许操作随身背包中的普通装备
func (e *Env[S]) OpenEquipSocketPanel(s S, equipID int64) {
	if s.IsNil() || s.Player() == nil || equipID <= 0 {
		return
	}
	if _, _, inEquip := s.Player().FindEquippedItem(equipID); inEquip {
		s.SendNotice("仅限背包中的装备可开启凹槽，请先卸下")
		return
	}
	it, _, ok := s.Player().FindBagItem(equipID)
	if !ok || it == nil || (it.Type != player.ItemTypeEquip && it.Slot == player.EquipSlotNone) {
		s.SendNotice("该物品无法进行镶嵌")
		return
	}
	it.SyncMetaFromTemplate()
	if it.IsCostume() {
		s.SendNotice("套装时装无法进行镶嵌")
		return
	}
	if it.IsFabao() {
		s.SendNotice("法宝开孔请前往法宝大师处操作")
		return
	}
	if it.IsWing() {
		s.SendNotice(fmt.Sprintf("羽翼默认自带 %d 个羽毛凹槽，无需开孔", config.MaxEquipmentSockets))
		return
	}

	s.CloseMutuallyExclusivePanels()
	s.ClearAllPendingNPCDialogs()

	st := &s.PanelState().EquipSocketUI
	st.reset()
	st.pageOpen = true
	st.targetID = it.InstanceID

	s.SendUIFormOpen(
		ui.EquipSocketFormID,
		"201.ui",
		ui.BuildEquipSocketUI(),
		ui.EquipSocketUnlockedPopupMenuSpec,
		ui.EquipSocketLockedPopupMenuSpec,
	)
	_ = s.SendPacket(ui.EquipSocketStyleFlagsPacket())
	e.refreshEquipSocketInPlace(s)
}

func (e *Env[S]) closeEquipSocketPage(s S) {
	s.PanelState().EquipSocketUI.close()
	s.SendUIFormClose(ui.EquipSocketFormID)
}

func (e *Env[S]) findSelectedEquipSocketItem(s S) *player.Item {
	if s.IsNil() || s.Player() == nil || s.PanelState().EquipSocketUI.targetID <= 0 {
		return nil
	}
	it, _, ok := s.Player().FindBagItem(s.PanelState().EquipSocketUI.targetID)
	if !ok || !isSocketableBagEquipment(it) {
		return nil
	}
	return it
}

// refreshEquipSocketInPlace 按原生 Form 17 顺序与文案格式刷新图标、装备名与六个凹槽状态
func (e *Env[S]) refreshEquipSocketInPlace(s S) {
	if s.Player() == nil {
		return
	}
	selected := e.findSelectedEquipSocketItem(s)
	if selected == nil {
		e.closeEquipSocketPage(s)
		return
	}

	player.NormalizeItemLegacyGems(selected)
	qTier := selected.Quality
	if qTier < config.QualityCommon {
		qTier = config.QualityCommon
	}
	clientProto := config.ClientPrototypeID(selected.TemplateID, qTier)
	entries := selected.BuildSocketEntries()

	s.SendUIText(ui.EquipSocketFormBase, "装备镶嵌_@操作_@返回")
	s.SendUIText(ui.EquipSocketIconTable, fmt.Sprintf("#%d@0", uint32(clientProto)))
	s.SendUIText(ui.EquipSocketTitleRichText, fmt.Sprintf("*%d%s（凹槽 %d/%d）", forgeTitleColorDigit(qTier), selected.Name, len(entries), selected.SocketCount))

	slotMap := make(map[int8]config.SocketEntry, len(entries))
	for _, entry := range entries {
		slotMap[entry.SlotIndex] = entry
	}

	cells := make([]string, 0, int(config.MaxEquipmentSockets)*ui.EquipSocketTableCols)
	for slotIdx := int8(1); slotIdx <= config.MaxEquipmentSockets; slotIdx++ {
		if slotIdx > selected.SocketCount {
			cells = append(cells, fmt.Sprintf("$%d@%d@%d", ui.EquipSocketLockedIconID, ui.EquipSocketLockedMenuIndex, slotIdx))
			cells = append(cells, fmt.Sprintf("2凹槽%d：未开启@%d@%d", slotIdx, ui.EquipSocketLockedMenuIndex, slotIdx))
			continue
		}
		if entry, ok := slotMap[slotIdx]; ok && entry.GemID != 0 {
			gemProto := uint32(config.NormalizeGemTemplateID(entry.GemID))
			cells = append(cells, fmt.Sprintf("#%d@0@%d@%d", gemProto, ui.EquipSocketUnlockedMenuIndex, slotIdx))
			cells = append(cells, fmt.Sprintf("3凹槽%d：%s %s+%d@%d@%d", slotIdx, entry.GemName, entry.StatName, entry.Value, ui.EquipSocketUnlockedMenuIndex, slotIdx))
		} else {
			cells = append(cells, fmt.Sprintf("$%d@%d@%d", ui.EquipSocketEmptyIconID, ui.EquipSocketUnlockedMenuIndex, slotIdx))
			cells = append(cells, fmt.Sprintf("0凹槽%d：未镶嵌@%d@%d", slotIdx, ui.EquipSocketUnlockedMenuIndex, slotIdx))
		}
	}

	s.SendUIText(ui.EquipSocketSlotsTable, strings.Join(cells, "_@"))
}

// promptOpenEquipSocket 校验顺序开孔并弹出对应等阶龙角消耗确认对话框
func (e *Env[S]) promptOpenEquipSocket(s S, clickedSlot int8) {
	selected := e.findSelectedEquipSocketItem(s)
	if selected == nil {
		e.closeEquipSocketPage(s)
		return
	}
	if _, _, inEquip := s.Player().FindEquippedItem(selected.InstanceID); inEquip {
		s.SendNotice("仅限背包中的装备可开启凹槽，请先卸下")
		e.closeEquipSocketPage(s)
		return
	}
	if selected.SocketCount >= config.MaxEquipmentSockets {
		s.SendNotice(fmt.Sprintf("【%s】已开启全部 %d 个凹槽", selected.Name, config.MaxEquipmentSockets))
		return
	}

	nextSlot := selected.SocketCount + 1
	if clickedSlot > 0 {
		if clickedSlot <= selected.SocketCount {
			s.SendNotice(fmt.Sprintf("凹槽 %d 已开启", clickedSlot))
			return
		}
		if clickedSlot > nextSlot {
			s.SendNotice(fmt.Sprintf("请先开启第 %d 个凹槽", nextSlot))
			return
		}
	}

	spec, ok := config.GetDragonHornSpecByTier(nextSlot)
	if !ok || spec == nil {
		s.SendNotice("未找到对应的龙角配置")
		return
	}
	owned := s.Player().CountDragonHornByTier(nextSlot)

	s.ClearAllPendingNPCDialogs()
	st := &s.PanelState().EquipSocketUI
	st.pendingDialog = equipSocketDialogConfirmOpen
	st.pendingTargetID = selected.InstanceID
	st.pendingSlot = nextSlot

	prompt := fmt.Sprintf("开启第 %d 个凹槽需消耗【%s】×1（当前拥有 %d 个），是否确认开启？", nextSlot, spec.Name, owned)
	s.SendTaskDialog(0, 0, 1, prompt)
	s.SendTaskDialog(0, 1, 2, "确认开启")
	s.SendTaskDialog(0, 2, 2, "取消")
	s.SendTaskDialog(0, 0, 100, "")
}

// handleEquipSocketDialog 处理龙角开孔确认对话框回包
func (e *Env[S]) handleEquipSocketDialog(s S, idxTask int8) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	st := &s.PanelState().EquipSocketUI
	dialog := st.pendingDialog
	targetID := st.pendingTargetID
	slotIdx := st.pendingSlot
	st.clearPendingDialog()

	if dialog != equipSocketDialogConfirmOpen || idxTask != 1 {
		return
	}
	if _, _, inEquip := s.Player().FindEquippedItem(targetID); inEquip {
		s.SendNotice("仅限背包中的装备可开启凹槽，请先卸下")
		e.closeEquipSocketPage(s)
		return
	}
	item, eqSlot, ok := s.Player().FindBagItem(targetID)
	if !ok || item == nil {
		s.SendNotice("未在随身背包中找到该装备")
		e.closeEquipSocketPage(s)
		return
	}
	if !isSocketableBagEquipment(item) {
		s.SendNotice("该装备无法使用龙角开启凹槽")
		return
	}
	if item.SocketCount+1 != slotIdx {
		if st.pageOpen {
			e.refreshEquipSocketInPlace(s)
		}
		return
	}

	spec, ok := config.GetDragonHornSpecByTier(slotIdx)
	if !ok || spec == nil {
		s.SendNotice("未找到对应的龙角配置")
		return
	}
	consumed, remaining, gridSlot, consumedOK := s.Player().ConsumeDragonHornByTier(slotIdx)
	if !consumedOK || consumed == nil {
		s.SendNotice(fmt.Sprintf("随身背包中【%s】不足，请前往仙晶商店购买", spec.Name))
		return
	}

	item.SocketCount = slotIdx
	item.CalculateScore()

	if remaining <= 0 {
		s.ClearRemovedItemRefs(consumed.InstanceID)
		s.SendInventoryRemove(consumed.InstanceID)
	} else {
		s.SendItemSync(consumed, 0, gridSlot)
	}
	if eqSlot > 0 {
		s.SendItemSync(item, 0, eqSlot-1)
	}
	s.SyncVitals()
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("开孔成功！消耗【%s】×1，【%s】已开启第 %d/%d 个凹槽", spec.Name, item.Name, item.SocketCount, config.MaxEquipmentSockets))
	if st.pageOpen {
		e.refreshEquipSocketInPlace(s)
	}
}

// resolveEquipSocketClickedSlot 从单元格序号（elem 8）或绑定令牌（elem 3）解析凹槽序号，避免误用菜单下标 elem 2
func (e *Env[S]) resolveEquipSocketClickedSlot(pkt *protocol.Packet) int8 {
	if len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok && cellVal >= 0 {
			slot := int8(cellVal)/int8(ui.EquipSocketTableCols) + 1
			if slot >= 1 && slot <= config.MaxEquipmentSockets {
				return slot
			}
		}
	}
	if len(pkt.Elements) >= 4 {
		if tokVal, ok := pkt.GetInteger(3); ok && tokVal >= 1 && tokVal <= int64(config.MaxEquipmentSockets) {
			return int8(tokVal)
		}
	}
	return 0
}

func (e *Env[S]) inlayGemInSocketPanel(s S, equipID, gemID int64, slotIdx int8) {
	equip, _, usedSlot, gemTpl, gemRemoved, removedGemID, err := s.Player().InlayGemToSlot(equipID, gemID, slotIdx)
	if err != nil {
		s.SendNotice(err.Error())
		e.refreshEquipSocketInPlace(s)
		return
	}
	if gemRemoved {
		s.ClearRemovedItemRefs(removedGemID)
		s.SendInventoryRemove(removedGemID)
	} else if remGem, remSlot, ok := s.Player().FindBagItem(gemID); ok && remGem != nil {
		gridSlot := remSlot - 1
		if gridSlot < 0 {
			gridSlot = 0
		}
		s.SendItemSync(remGem, 0, gridSlot)
	}
	if _, eqSlot, ok := s.Player().FindBagItem(equip.InstanceID); ok && eqSlot > 0 {
		s.SendItemSync(equip, 0, eqSlot-1)
	}
	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("镶嵌成功：【%s】凹槽 %d 已镶嵌【%s】（%s +%d）", equip.Name, usedSlot, gemTpl.Name, gemTpl.StatName, gemTpl.Value))
	e.refreshEquipSocketInPlace(s)
}

func (e *Env[S]) extractGemInSocketPanel(s S, slotIdx int8) {
	selected := e.findSelectedEquipSocketItem(s)
	if selected == nil {
		e.closeEquipSocketPage(s)
		return
	}
	if slotIdx <= 0 || slotIdx > selected.SocketCount {
		s.SendNotice("该凹槽尚未开启")
		return
	}
	equip, _, gemTpl, err := s.Player().ExtractGemFromSlot(selected.InstanceID, slotIdx)
	if err != nil {
		s.SendNotice(err.Error())
		return
	}

	// 同步所有同模板灵石格位，防止原格满堆叠拆分到新格时客户端漏刷新
	type bagSyncSnap struct {
		item     *player.Item
		gridSlot int16
	}
	var syncList []bagSyncSnap
	if gemTpl != nil {
		if bag := s.Player().Bag; bag != nil {
			bag.RLock()
			for bagSlot, it := range bag.Slots {
				if it == nil || it.Type == player.ItemTypeEquip || it.Slot != player.EquipSlotNone {
					continue
				}
				if config.NormalizeGemTemplateID(it.TemplateID) == gemTpl.TemplateID {
					gridSlot := bagSlot - 1
					if gridSlot < 0 {
						gridSlot = 0
					}
					syncList = append(syncList, bagSyncSnap{item: it, gridSlot: gridSlot})
				}
			}
			bag.RUnlock()
		}
	}
	sort.Slice(syncList, func(i, j int) bool {
		return syncList[i].gridSlot < syncList[j].gridSlot
	})
	for _, snap := range syncList {
		s.SendItemSync(snap.item, 0, snap.gridSlot)
	}

	if _, eqSlot, ok := s.Player().FindBagItem(equip.InstanceID); ok && eqSlot > 0 {
		s.SendItemSync(equip, 0, eqSlot-1)
	}
	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("摘除成功：已将【%s】凹槽 %d 的【%s】取回随身背包", equip.Name, slotIdx, gemTpl.Name))
	e.refreshEquipSocketInPlace(s)
}

// HandleEquipSocketUIForm 处理 Form 201 凹槽菜单交互及原生 Form 93 选石回包
func (e *Env[S]) HandleEquipSocketUIForm(s S, pkt *protocol.Packet, _ int32, resourceID, _ int32) {
	if s.Player() == nil {
		return
	}
	st := &s.PanelState().EquipSocketUI
	if !st.pageOpen {
		st.pageOpen = true
	}

	if resourceID == ui.EquipSocketSoftRight || resourceID == ui.SkillSoftRight {
		e.closeEquipSocketPage(s)
		return
	}

	if resourceID != ui.EquipSocketSlotsTable {
		e.refreshEquipSocketInPlace(s)
		return
	}

	// 原生 Form 93 选石回包固定为 4 元素：[Short 2, Int 201003, Int slotIdx, Int gemInstanceID]
	if len(pkt.Elements) == 4 {
		slotVal, _ := pkt.GetInteger(2)
		gemVal, _ := pkt.GetInteger(3)
		slotIdx := int8(slotVal)
		if slotIdx < 1 || slotIdx > config.MaxEquipmentSockets {
			slotIdx = st.pendingInlaySlot
		}
		st.pendingInlaySlot = 0

		selected := e.findSelectedEquipSocketItem(s)
		if selected == nil {
			e.closeEquipSocketPage(s)
			return
		}
		if slotIdx < 1 || slotIdx > selected.SocketCount {
			s.SendNotice("该凹槽尚未开启，请先使用龙角开启")
			e.refreshEquipSocketInPlace(s)
			return
		}
		e.inlayGemInSocketPanel(s, selected.InstanceID, gemVal, slotIdx)
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}
	clickedSlot := e.resolveEquipSocketClickedSlot(pkt)
	switch actionCode {
	case 1:
		selected := e.findSelectedEquipSocketItem(s)
		if selected == nil {
			e.closeEquipSocketPage(s)
			return
		}
		if clickedSlot < 1 || clickedSlot > selected.SocketCount {
			s.SendNotice("该凹槽尚未开启，请先使用龙角开启")
			e.refreshEquipSocketInPlace(s)
			return
		}
		st.pendingInlaySlot = clickedSlot
		_ = s.SendPacket(ui.EquipSocketOpenBagPickerPacket())
	case 2:
		e.extractGemInSocketPanel(s, clickedSlot)
	case 3:
		e.promptOpenEquipSocket(s, clickedSlot)
	default:
		e.refreshEquipSocketInPlace(s)
	}
}
