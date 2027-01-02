package panel

import (
	"fmt"
	"sort"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/economy"
	"tw_wind/lib/npc"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	forgeDialogNone     int8 = 0
	forgeDialogMain     int8 = 1
	forgeDialogAppraise int8 = 2

	forgeSubViewUpgrade   int8 = 0
	forgeSubViewFuse      int8 = 1
	forgeSubViewLevelUp   int8 = 2
	forgeSubViewQuality   int8 = 3
	forgeSubViewDowngrade int8 = 4
	forgeSubViewAppraise  int8 = 5

	forgeBagGridCols = ui.BagGridCols
)

// OpenForgeMenu 打开天工铸造师 Form 6 功能选择菜单
func (e *Env[S]) OpenForgeMenu(s S, npcID int32) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	s.ClearAllPendingNPCDialogs()

	s.PanelState().ForgeUI.pendingDialog = forgeDialogMain
	if npcID > 0 {
		s.PanelState().ForgeUI.npcID = npcID
	} else {
		s.PanelState().ForgeUI.npcID = npc.CraftMasterNPCID
	}

	s.SendTaskDialog(0, 0, 1, "炉火纯青淬百炼，凡铁亦能化仙兵！少侠今日需要办理哪项铸造业务？")
	s.SendTaskDialog(0, 1, 2, "装备升级")
	s.SendTaskDialog(0, 2, 2, "提升品质")
	s.SendTaskDialog(0, 3, 2, "装备融合")
	s.SendTaskDialog(0, 4, 2, "装备追加")
	s.SendTaskDialog(0, 5, 2, "装备降级")
	s.SendTaskDialog(0, 6, 2, "再见。")
	s.SendTaskDialog(0, 0, 100, "")
}

// OpenAppraiseMasterMenu 打开长安城鉴定大师 Form 6 功能选择菜单
func (e *Env[S]) OpenAppraiseMasterMenu(s S, npcID int32) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	s.ClearAllPendingNPCDialogs()

	s.PanelState().ForgeUI.pendingDialog = forgeDialogAppraise
	if npcID > 0 {
		s.PanelState().ForgeUI.npcID = npcID
	} else {
		s.PanelState().ForgeUI.npcID = npc.AppraiseMasterNPCID
	}

	s.SendTaskDialog(0, 0, 1, "慧眼识珍宝，紫气辨神兵！少侠今日需要办理哪项业务？")
	s.SendTaskDialog(0, 1, 2, "装备鉴定")
	s.SendTaskDialog(0, 2, 2, "再见。")
	s.SendTaskDialog(0, 0, 100, "")
}

func (e *Env[S]) handleForgeDialog(s S, idxTask int8) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	pending := s.PanelState().ForgeUI.pendingDialog
	npcID := s.PanelState().ForgeUI.npcID
	s.PanelState().ForgeUI.pendingDialog = forgeDialogNone
	npcDef, _ := npc.GetNPC(npcID)
	if pending == forgeDialogAppraise {
		if idxTask == 1 {
			e.OpenForgeAppraiseWorkshop(s, npcDef)
		}
		return
	}
	switch idxTask {
	case 1:
		e.OpenForgeUpgradeWorkshop(s, npcDef)
	case 2:
		e.OpenForgeQualityWorkshop(s, npcDef)
	case 3:
		e.OpenForgeFuseWorkshop(s, npcDef)
	case 4:
		e.OpenEquipAppendPanel(s, npcID)
	case 5:
		e.OpenForgeDowngradeWorkshop(s, npcDef)
	}
}

// OpenForgeWorkshop 打开装备升级与锻造工坊界面（Form 188）
func (e *Env[S]) OpenForgeWorkshop(s S, npcDef *npc.Definition) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}

	s.CloseMutuallyExclusivePanels()
	s.PanelState().ForgeUI.reset()
	s.PanelState().ForgeUI.pageOpen = true
	s.PanelState().ForgeUI.subView = forgeSubViewUpgrade
	if npcDef != nil && npcDef.ID > 0 {
		s.PanelState().ForgeUI.npcID = npcDef.ID
	} else {
		s.PanelState().ForgeUI.npcID = npc.CraftMasterNPCID
	}

	uiBytes := ui.BuildForgeWorkshopUI(forgeBagRowCount(s.Player()))
	s.SendUIFormOpen(ui.ForgeFormID, "188.ui", uiBytes, ui.ForgeUpperPopupMenuSpec, ui.ForgeBagPopupMenuSpec, ui.ForgeGemPopupMenuSpec)
	_ = s.SendPacket(ui.ForgePlainFlagsPacket())
	e.refreshForgeStateInPlace(s)
	return true
}

// forgeBagRowCount 按随身背包容量计算锻造面板网格行数（3-6 行）
func forgeBagRowCount(p *player.Player) int {
	capSlots := int(player.DefaultBagCapacity)
	if p != nil && p.Bag != nil && p.Bag.Capacity > 0 {
		capSlots = int(p.Bag.Capacity)
	}
	return ui.ClampBagRows((capSlots + forgeBagGridCols - 1) / forgeBagGridCols)
}

// buildForgeBagGridCells 按背包格位顺序排列网格，越界格顺延填入空位
func (e *Env[S]) buildForgeBagGridCells(s S) []*player.Item {
	totalSlots := forgeBagRowCount(s.Player()) * forgeBagGridCols
	grid := make([]*player.Item, totalSlots)
	if s.Player() == nil || s.Player().Bag == nil {
		return grid
	}

	type overflowEntry struct {
		slot int16
		item *player.Item
	}
	var overflow []overflowEntry

	s.Player().Bag.RLock()
	for slotIdx, it := range s.Player().Bag.Slots {
		if it == nil {
			continue
		}
		if slotIdx >= 1 && int(slotIdx) <= totalSlots {
			grid[slotIdx-1] = it
		} else {
			overflow = append(overflow, overflowEntry{slot: slotIdx, item: it})
		}
	}
	s.Player().Bag.RUnlock()

	if len(overflow) > 0 {
		sort.Slice(overflow, func(i, j int) bool {
			return overflow[i].slot < overflow[j].slot
		})
		idx := 0
		for _, entry := range overflow {
			for idx < totalSlots && grid[idx] != nil {
				idx++
			}
			if idx >= totalSlots {
				break
			}
			grid[idx] = entry.item
			idx++
		}
	}
	return grid
}

func forgeTitleColorDigit(qualityTier int8) int {
	switch qualityTier {
	case config.QualityGood:
		return 3
	case config.QualityFine:
		return 4
	case config.QualityExquisite:
		return 7
	case config.QualityImmortal:
		return 5
	default:
		return 0
	}
}

func (e *Env[S]) refreshForgeStateInPlace(s S) {
	if s.Player() == nil {
		return
	}

	var selected *player.Item
	if s.PanelState().ForgeUI.targetID > 0 {
		if it, _, ok := s.Player().FindBagItem(s.PanelState().ForgeUI.targetID); ok && it != nil {
			selected = it
		} else {
			s.PanelState().ForgeUI.targetID = 0
		}
	}

	var selectedGem *player.Item
	if s.PanelState().ForgeUI.gemID > 0 {
		if it, _, ok := s.Player().FindBagItem(s.PanelState().ForgeUI.gemID); ok && it != nil && config.IsGemTemplateID(it.TemplateID) && it.Count > 0 {
			selectedGem = it
		} else {
			s.PanelState().ForgeUI.gemID = 0
		}
	}

	s.SendUIText(ui.ForgeFormBase, "装备锻造_@操作_@返回")

	upperSpec := "&"
	gemSpec := "&"
	titleText := "9名称："
	if selected != nil {
		selected.SyncMetaFromTemplate()
		qTier := selected.Quality
		if qTier < config.QualityCommon {
			qTier = config.QualityCommon
		}
		clientProto := config.ClientPrototypeID(selected.TemplateID, qTier)
		upperSpec = fmt.Sprintf("#%d@0@0@%d", uint32(clientProto), selected.InstanceID)

		gemSuffix := ""
		if selectedGem != nil {
			if selectedGem.Count > 1 {
				gemSuffix = fmt.Sprintf(" +%s x%d", selectedGem.Name, selectedGem.Count)
			} else {
				gemSuffix = " +" + selectedGem.Name
			}
		}
		realmSuffix := ""
		if selected.Slot == player.EquipSlotWing {
			realmSuffix = " " + config.WingRealmLayerText(selected.RequiredLevel, selected.WingLayer)
		}
		titleText = fmt.Sprintf("%d名称：%s(%d级%s 凹槽%d/%d)%s", forgeTitleColorDigit(qTier), selected.Name, selected.RequiredLevel, realmSuffix, selected.SocketCount, config.MaxEquipmentSockets, gemSuffix)
	} else if selectedGem != nil {
		if selectedGem.Count > 1 {
			titleText = fmt.Sprintf("9灵石：%s x%d", selectedGem.Name, selectedGem.Count)
		} else {
			titleText = fmt.Sprintf("9灵石：%s", selectedGem.Name)
		}
	}

	if selectedGem != nil {
		badge := int32(0)
		if selectedGem.Count > 1 {
			badge = selectedGem.Count
		}
		gemProto := config.NormalizeGemTemplateID(selectedGem.TemplateID)
		gemSpec = fmt.Sprintf("#%d@%d@2@%d", uint32(gemProto), badge, selectedGem.InstanceID)
	}

	silverText := fmt.Sprintf("9储备:%d  银两:%d", s.Player().GetReserveCoins(), s.Player().GetSilver())

	s.SendUIText(ui.ForgeUpperSlotTable, upperSpec)
	s.SendUIText(ui.ForgeGemSlotTable, gemSpec)
	s.SendUIText(ui.ForgeSilverLabel, silverText)
	s.SendUIText(ui.ForgeTitleLabel, titleText)

	grid := e.buildForgeBagGridCells(s)
	cells := make([]string, len(grid))
	for i, it := range grid {
		if it == nil {
			cells[i] = "&"
			continue
		}
		cProto := it.TemplateID
		if it.Type == player.ItemTypeEquip || it.Slot != player.EquipSlotNone {
			it.SyncMetaFromTemplate()
			cProto = config.ClientPrototypeID(it.TemplateID, it.Quality)
		} else {
			cProto = config.NormalizeGemTemplateID(it.TemplateID)
		}
		badge := int32(0)
		if it.Count > 1 {
			badge = it.Count
		}
		cells[i] = fmt.Sprintf("#%d@%d@1@%d", uint32(cProto), badge, it.InstanceID)
	}

	s.SendUIText(ui.ForgeBagGridTable, strings.Join(cells, "_@"))
}

// sendForgeItemDetail 复用物品详情逻辑下发 Form 9（OpCode 1032）
func (e *Env[S]) sendForgeItemDetail(s S, item *player.Item) {
	if s.Player() == nil || item == nil {
		return
	}

	var protoID int32
	var desc string
	if item.InstanceID > 0 {
		protoID, desc = e.ResolveItemDetail(s.Player(), int32(item.InstanceID))
	} else {
		protoID, desc = player.FormatItemDetailSnapshot(item, s.Player().EffectiveSectCode())
	}

	s.SendItemDetail(protoID, desc)
}

func (e *Env[S]) forgeInspectTarget(s S) {
	targetID := s.PanelState().ForgeUI.targetID
	if targetID <= 0 {
		targetID = s.PanelState().ForgeUI.gemID
	}
	if targetID <= 0 {
		s.SendNotice("请先放入装备，或点击下方背包物品选择查看")
		e.refreshForgeStateInPlace(s)
		return
	}
	it, _, ok := s.Player().FindBagItem(targetID)
	if !ok || it == nil {
		if targetID == s.PanelState().ForgeUI.targetID {
			s.PanelState().ForgeUI.targetID = 0
		}
		if targetID == s.PanelState().ForgeUI.gemID {
			s.PanelState().ForgeUI.gemID = 0
		}
		s.SendNotice("未在背包中找到该装备，请重新放入")
		e.refreshForgeStateInPlace(s)
		return
	}
	e.sendForgeItemDetail(s, it)
}

func (e *Env[S]) closeForgePage(s S) {
	s.PanelState().ForgeUI.close()
	s.ClearSilverFallbackConfirm()
	s.SendUIFormClose(ui.ForgeFormID)
}

func forgeQualityCost(item *player.Item) int64 {
	req := int64(item.RequiredLevel)
	if req <= 0 {
		req = 1
	}
	tier := int64(item.Quality)
	if tier < 1 {
		tier = 1
	}
	return (req*150 + 500) * tier
}

func forgeLevelTierCost(nextTpl *config.EquipmentTemplate) int64 {
	if nextTpl != nil && nextTpl.PriceSilver > 0 {
		return int64(nextTpl.PriceSilver)
	}
	if nextTpl != nil {
		return int64(nextTpl.RequiredLevel)*150 + 500
	}
	return 1000
}

func forgeAppraiseCost(item *player.Item) int64 {
	req := int64(item.RequiredLevel)
	if req <= 0 {
		req = 1
	}
	return req*50 + 100
}

func forgeSocketCost(nextSlot int8) int64 {
	if nextSlot <= 0 {
		nextSlot = 1
	}
	return int64(nextSlot) * 1000
}

func (e *Env[S]) handleForgeUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.Player() == nil {
		return
	}
	if !s.PanelState().ForgeUI.pageOpen {
		s.PanelState().ForgeUI.pageOpen = true
	}

	if s.PanelState().ForgeUI.subView == forgeSubViewFuse {
		e.handleForgeFuseUIForm(s, pkt, resourceID, extra)
		return
	}
	if s.PanelState().ForgeUI.subView == forgeSubViewLevelUp {
		e.handleForgeUpgradeUIForm(s, pkt, resourceID, extra)
		return
	}
	if s.PanelState().ForgeUI.subView == forgeSubViewQuality {
		e.handleForgeQualityUIForm(s, pkt, resourceID, extra)
		return
	}
	if s.PanelState().ForgeUI.subView == forgeSubViewDowngrade {
		e.handleForgeDowngradeUIForm(s, pkt, resourceID, extra)
		return
	}
	if s.PanelState().ForgeUI.subView == forgeSubViewAppraise {
		e.handleForgeAppraiseUIForm(s, pkt, resourceID, extra)
		return
	}

	if resourceID == ui.ForgeSoftRight || resourceID == ui.SkillSoftRight {
		e.closeForgePage(s)
		return
	}

	if resourceID == ui.ForgeSoftLeft {
		if s.PanelState().ForgeUI.targetID <= 0 {
			s.SendNotice("请先选择背包装备")
			e.refreshForgeStateInPlace(s)
		} else {
			e.forgeUpgradeLevelTier(s, s.PanelState().ForgeUI.targetID)
		}
		return
	}

	switch resourceID {
	case ui.ForgeBagGridTable:
		e.handleForgeBagCellClick(s, pkt, extra)
	case ui.ForgeUpperSlotTable:
		e.handleForgeUpperBoxClick(s, pkt, extra)
	case ui.ForgeGemSlotTable:
		e.handleForgeGemBoxClick(s, pkt, extra)
	case ui.ForgeBtnEnhance:
		e.forgeUpgradeLevelTier(s, s.PanelState().ForgeUI.targetID)
	case ui.ForgeBtnDowngrade:
		e.forgeDowngradeLevelTier(s, s.PanelState().ForgeUI.targetID)
	case ui.ForgeBtnQuality:
		e.forgeUpgradeQuality(s, s.PanelState().ForgeUI.targetID)
	case ui.ForgeBtnAppraise:
		e.forgeAppraiseItem(s, s.PanelState().ForgeUI.targetID)
	case ui.ForgeBtnSocket:
		e.forgeOpenSocket(s, s.PanelState().ForgeUI.targetID)
	case ui.ForgeBtnInlay:
		e.forgeInlayGem(s, s.PanelState().ForgeUI.targetID, s.PanelState().ForgeUI.gemID)
	case ui.ForgeBtnInspect:
		s.ClearSilverFallbackConfirm()
		e.forgeInspectTarget(s)
	case ui.ForgeBtnUnload:
		s.ClearSilverFallbackConfirm()
		s.PanelState().ForgeUI.targetID = 0
		s.PanelState().ForgeUI.gemID = 0
		e.refreshForgeStateInPlace(s)
	default:
		e.refreshForgeStateInPlace(s)
	}
}

func (e *Env[S]) handleForgeBagCellClick(s S, pkt *protocol.Packet, extra int32) {
	grid := e.buildForgeBagGridCells(s)
	var selected *player.Item

	if len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok {
			idx := int(cellVal)
			if idx >= 0 && idx < len(grid) {
				selected = grid[idx]
			}
		}
	}

	if selected == nil && len(pkt.Elements) >= 4 {
		if idVal, ok := pkt.GetInteger(3); ok && idVal > 0 {
			if it, _, found := s.Player().FindBagItem(idVal); found {
				selected = it
			}
		}
	}

	if selected == nil && len(pkt.Elements) < 9 && extra >= 0 && int(extra) < len(grid) {
		selected = grid[int(extra)]
	}

	if selected == nil {
		s.SendNotice("该格子为空")
		e.refreshForgeStateInPlace(s)
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	if actionCode == 2 {
		s.ClearSilverFallbackConfirm()
		e.sendForgeItemDetail(s, selected)
		return
	}

	s.ClearSilverFallbackConfirm()
	if selected.Type == player.ItemTypeEquip || selected.Slot != player.EquipSlotNone {
		selected.SyncMetaFromTemplate()
		if selected.IsFabao() {
			s.SendNotice("法宝请前往法宝大师处进行升级与升品")
			e.refreshForgeStateInPlace(s)
			return
		}
		s.PanelState().ForgeUI.targetID = selected.InstanceID
		e.refreshForgeStateInPlace(s)
		return
	}

	if config.IsGemTemplateID(selected.TemplateID) && selected.Count > 0 {
		s.PanelState().ForgeUI.gemID = selected.InstanceID
		e.refreshForgeStateInPlace(s)
		return
	}

	s.SendNotice("只能放入装备或镶嵌灵石")
	e.refreshForgeStateInPlace(s)
}

func (e *Env[S]) handleForgeUpperBoxClick(s S, pkt *protocol.Packet, extra int32) {
	if s.PanelState().ForgeUI.targetID <= 0 {
		s.SendNotice("请先选择背包装备")
		e.refreshForgeStateInPlace(s)
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	if extra != 0 && actionCode == 0 {
		e.refreshForgeStateInPlace(s)
		return
	}

	switch actionCode {
	case 1:
		e.forgeUpgradeLevelTier(s, s.PanelState().ForgeUI.targetID)
	case 7:
		e.forgeDowngradeLevelTier(s, s.PanelState().ForgeUI.targetID)
	case 2:
		e.forgeUpgradeQuality(s, s.PanelState().ForgeUI.targetID)
	case 3:
		e.forgeAppraiseItem(s, s.PanelState().ForgeUI.targetID)
	case 4:
		e.forgeOpenSocket(s, s.PanelState().ForgeUI.targetID)
	case 5:
		s.ClearSilverFallbackConfirm()
		e.forgeInspectTarget(s)
	case 6:
		s.ClearSilverFallbackConfirm()
		s.PanelState().ForgeUI.targetID = 0
		e.refreshForgeStateInPlace(s)
	default:
		e.refreshForgeStateInPlace(s)
	}
}

func (e *Env[S]) handleForgeGemBoxClick(s S, pkt *protocol.Packet, extra int32) {
	if s.PanelState().ForgeUI.gemID <= 0 {
		s.SendNotice("请先在下方背包选择要镶嵌的灵石")
		e.refreshForgeStateInPlace(s)
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	if extra != 0 && actionCode == 0 {
		e.refreshForgeStateInPlace(s)
		return
	}

	switch actionCode {
	case 1:
		e.forgeInlayGem(s, s.PanelState().ForgeUI.targetID, s.PanelState().ForgeUI.gemID)
	case 2:
		s.ClearSilverFallbackConfirm()
		if it, _, ok := s.Player().FindBagItem(s.PanelState().ForgeUI.gemID); ok && it != nil {
			e.sendForgeItemDetail(s, it)
		} else {
			s.PanelState().ForgeUI.gemID = 0
			e.refreshForgeStateInPlace(s)
		}
	case 3:
		s.ClearSilverFallbackConfirm()
		s.PanelState().ForgeUI.gemID = 0
		e.refreshForgeStateInPlace(s)
	default:
		e.refreshForgeStateInPlace(s)
	}
}

func (e *Env[S]) refreshActiveForgeViewInPlace(s S) {
	switch s.PanelState().ForgeUI.subView {
	case forgeSubViewFuse:
		e.refreshForgeFuseInPlace(s)
	case forgeSubViewLevelUp:
		e.refreshForgeUpgradeInPlace(s)
	case forgeSubViewQuality:
		e.refreshForgeQualityInPlace(s)
	case forgeSubViewDowngrade:
		e.refreshForgeDowngradeInPlace(s)
	case forgeSubViewAppraise:
		e.refreshForgeAppraiseInPlace(s)
	default:
		e.refreshForgeStateInPlace(s)
	}
}

func (e *Env[S]) forgeUpgradeQuality(s S, instanceID int64) {
	if instanceID <= 0 {
		s.SendNotice("请先选择背包装备")
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	if _, _, inEquip := s.Player().FindEquippedItem(instanceID); inEquip {
		s.SendNotice("仅限背包中的装备可提升品质，请先卸下")
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	item, _, ok := s.Player().FindBagItem(instanceID)
	if !ok || item == nil {
		s.SendNotice("未在背包中找到该装备，请重新放入")
		s.PanelState().ForgeUI.targetID = 0
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	item.SyncMetaFromTemplate()
	if item.IsFabao() {
		s.SendNotice("法宝无法在此提品，请前往法宝大师处进行法宝升品")
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	if item.HasSpecialEffect(config.EquipEffectWuJiBie) {
		s.SendNotice("无级别装备不可提升品质")
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	if item.Quality >= config.QualityImmortal {
		maxName := "仙品"
		if item.IsWing() {
			maxName = config.WingQualityTierName(config.QualityImmortal)
		}
		s.SendNotice(fmt.Sprintf("%s 已达%s最高品质", item.Name, maxName))
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	cost := forgeQualityCost(item)
	actionKey := fmt.Sprintf("forge:quality:%d:%d", instanceID, item.Quality)
	usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("提升 %s 品质", item.Name))
	if !coinOK {
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	upgraded, _, newQ, err := s.Player().UpgradeItemQuality(instanceID)
	if err != nil {
		s.Player().RefundCoins(usedReserve, usedSilver)
		s.SendNotice(err.Error())
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	if upgraded != nil {
		if _, slot, found := s.Player().FindBagItem(upgraded.InstanceID); found {
			s.SendItemSync(upgraded, 0, slot-1)
		}
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	qName := config.QualityTierName(newQ)
	if upgraded.IsWing() {
		qName = config.WingQualityTierName(newQ)
	}
	s.SendNotice(fmt.Sprintf("%s 品质提升为 %s（%s）", upgraded.Name, qName, economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
	e.refreshActiveForgeViewInPlace(s)
}

func (e *Env[S]) forgeUpgradeLevelTier(s S, instanceID int64) {
	if instanceID <= 0 {
		s.SendNotice("请先选择背包装备")
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	if _, _, inEquip := s.Player().FindEquippedItem(instanceID); inEquip {
		s.SendNotice("仅限背包中的装备可升级，请先卸下")
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	item, _, ok := s.Player().FindBagItem(instanceID)
	if !ok || item == nil {
		s.SendNotice("未在背包中找到该装备，请重新放入")
		s.PanelState().ForgeUI.targetID = 0
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	item.SyncMetaFromTemplate()
	if item.IsFabao() {
		s.SendNotice("法宝无法在此升级，请前往法宝大师处进行法宝升级")
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	if item.HasSpecialEffect(config.EquipEffectWuJiBie) {
		s.SendNotice("无级别装备不可升级")
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID)
	if !hasTpl || tpl == nil {
		s.SendNotice(fmt.Sprintf("%s 暂不支持升级", item.Name))
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	if item.Slot == player.EquipSlotWing || config.IsWingTemplate(tpl) {
		curLayer := config.NormalizeWingLayer(item.WingLayer)
		if curLayer < config.WingMaxLayer {
			cost := config.WingLayerUpgradeCost(tpl.RequiredLevel, curLayer)
			actionKey := fmt.Sprintf("forge:enhance_wing_layer:%d:%d", instanceID, curLayer)
			usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("升级至 %s", config.WingRealmLayerText(tpl.RequiredLevel, curLayer+1)))
			if !coinOK {
				e.refreshActiveForgeViewInPlace(s)
				return
			}
			upgraded, oldName, newReqLvl, err := s.Player().UpgradeItemLevelTier(instanceID)
			if err != nil {
				s.Player().RefundCoins(usedReserve, usedSilver)
				s.SendNotice(err.Error())
				e.refreshActiveForgeViewInPlace(s)
				return
			}
			if upgraded != nil {
				if _, slot, found := s.Player().FindBagItem(upgraded.InstanceID); found {
					s.SendItemSync(upgraded, 0, slot-1)
				}
			}
			s.SyncWealth()
			s.SyncVitals()
			_ = s.SavePlayer()
			s.SendNotice(fmt.Sprintf("升级成功！%s 升至 %d级 %s(%s)（%s）", oldName, newReqLvl, upgraded.Name, config.WingRealmLayerText(newReqLvl, upgraded.WingLayer), economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
			e.refreshActiveForgeViewInPlace(s)
			return
		}
		nextTpl, hasNext := config.FindNextLevelTemplate(tpl, s.Player().SectCode)
		if !hasNext || nextTpl == nil {
			s.SendNotice(fmt.Sprintf("%s 已是最高等级装备", item.Name))
			e.refreshActiveForgeViewInPlace(s)
			return
		}
		cost := forgeLevelTierCost(nextTpl)
		actionKey := fmt.Sprintf("forge:enhance_wing_tier:%d:%d", instanceID, nextTpl.TemplateID)
		usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("突破至 %d级 %s", nextTpl.RequiredLevel, nextTpl.Name))
		if !coinOK {
			e.refreshActiveForgeViewInPlace(s)
			return
		}
		upgraded, oldName, newReqLvl, err := s.Player().UpgradeItemLevelTier(instanceID)
		if err != nil {
			s.Player().RefundCoins(usedReserve, usedSilver)
			s.SendNotice(err.Error())
			e.refreshActiveForgeViewInPlace(s)
			return
		}
		if upgraded != nil {
			if _, slot, found := s.Player().FindBagItem(upgraded.InstanceID); found {
				s.SendItemSync(upgraded, 0, slot-1)
			}
		}
		s.SyncWealth()
		s.SyncVitals()
		_ = s.SavePlayer()
		s.SendNotice(fmt.Sprintf("升级成功！%s 突破至 %d级 %s(%s)（%s）", oldName, newReqLvl, upgraded.Name, config.WingRealmLayerText(newReqLvl, upgraded.WingLayer), economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	nextTpl, hasNext := config.FindNextLevelTemplate(tpl, s.Player().SectCode)
	if !hasNext || nextTpl == nil {
		s.SendNotice(fmt.Sprintf("%s 已是最高等级装备", item.Name))
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	silverReqs := config.EquipUpgradeSilverCosts(item.RequiredLevel, item.Quality)
	for _, req := range silverReqs {
		avail := s.Player().CountSilverByTier(req.Tier)
		if avail < req.Count {
			s.SendNotice(fmt.Sprintf("%s不足（需%d个，当前%d个）", req.Name, req.Count, avail))
			e.refreshActiveForgeViewInPlace(s)
			return
		}
	}

	cost := forgeLevelTierCost(nextTpl)
	actionKey := fmt.Sprintf("forge:enhance:%d:%d", instanceID, nextTpl.TemplateID)
	usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("升级至 %d级 %s", nextTpl.RequiredLevel, nextTpl.Name))
	if !coinOK {
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	var removedMatIDs []int64
	var updatedMats []player.ConsumableSlotSync
	var consumedDesc []string
	var usedBind bool
	type consumedSilverRecord struct {
		req  config.SilverUpgradeCost
		bind bool
	}
	var consumedRecords []consumedSilverRecord
	for _, req := range silverReqs {
		rmIDs, upd, bind, consumeErr := s.Player().ConsumeSilverByTier(req.Tier, req.Count)
		if consumeErr != nil {
			for _, rec := range consumedRecords {
				_, _ = s.Player().AddMaterialStack(rec.req.TemplateID, rec.req.Name, rec.req.Count, rec.bind)
			}
			s.Player().RefundCoins(usedReserve, usedSilver)
			s.SendNotice(consumeErr.Error())
			e.refreshActiveForgeViewInPlace(s)
			return
		}
		if bind {
			usedBind = true
		}
		consumedRecords = append(consumedRecords, consumedSilverRecord{req: req, bind: bind})
		removedMatIDs = append(removedMatIDs, rmIDs...)
		updatedMats = append(updatedMats, upd...)
		consumedDesc = append(consumedDesc, fmt.Sprintf("%s×%d", req.Name, req.Count))
	}

	upgraded, oldName, newReqLvl, err := s.Player().UpgradeItemLevelTier(instanceID)
	if err != nil {
		for _, rec := range consumedRecords {
			_, _ = s.Player().AddMaterialStack(rec.req.TemplateID, rec.req.Name, rec.req.Count, rec.bind)
		}
		s.Player().RefundCoins(usedReserve, usedSilver)
		s.SendNotice(err.Error())
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	if usedBind && upgraded != nil {
		upgraded.IsBind = true
	}

	for _, rmID := range removedMatIDs {
		s.SendInventoryRemove(rmID)
	}
	for _, entry := range updatedMats {
		if entry.Item != nil {
			s.SendItemSync(entry.Item, 0, entry.GridSlot)
		}
	}
	if upgraded != nil {
		if _, slot, found := s.Player().FindBagItem(upgraded.InstanceID); found {
			s.SendItemSync(upgraded, 0, slot-1)
		}
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	matSuffix := ""
	if len(consumedDesc) > 0 {
		matSuffix = "，消耗" + strings.Join(consumedDesc, "、")
	}
	s.SendNotice(fmt.Sprintf("升级成功！%s 升至 %d级 %s（%s%s）", oldName, newReqLvl, upgraded.Name, economy.FormatCoinSpendDesc(usedReserve, usedSilver), matSuffix))
	e.refreshActiveForgeViewInPlace(s)
}

func (e *Env[S]) forgeDowngradeLevelTier(s S, instanceID int64) {
	if instanceID <= 0 {
		s.SendNotice("请先选择背包装备")
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	if _, _, inEquip := s.Player().FindEquippedItem(instanceID); inEquip {
		s.SendNotice("仅限背包中的装备可降级，请先卸下")
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	item, _, ok := s.Player().FindBagItem(instanceID)
	if !ok || item == nil {
		s.SendNotice("未在背包中找到该装备，请重新放入")
		s.PanelState().ForgeUI.targetID = 0
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	item.SyncMetaFromTemplate()
	if item.IsFabao() {
		s.SendNotice("法宝不支持装备降级")
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	if item.HasSpecialEffect(config.EquipEffectWuJiBie) {
		s.SendNotice("无级别装备不可降级")
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID)
	if !hasTpl || tpl == nil {
		s.SendNotice(fmt.Sprintf("%s 暂不支持降级", item.Name))
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	if item.Slot == player.EquipSlotWing || config.IsWingTemplate(tpl) {
		curLayer := config.NormalizeWingLayer(item.WingLayer)
		if curLayer > config.WingMinLayer {
			cost := config.WingLayerUpgradeCost(tpl.RequiredLevel, curLayer-1)
			actionKey := fmt.Sprintf("forge:downgrade_wing_layer:%d:%d", instanceID, curLayer)
			usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("降级至 %s", config.WingRealmLayerText(tpl.RequiredLevel, curLayer-1)))
			if !coinOK {
				e.refreshActiveForgeViewInPlace(s)
				return
			}
			downgraded, oldName, newReqLvl, err := s.Player().DowngradeItemLevelTier(instanceID)
			if err != nil {
				s.Player().RefundCoins(usedReserve, usedSilver)
				s.SendNotice(err.Error())
				e.refreshActiveForgeViewInPlace(s)
				return
			}
			s.SyncWealth()
			s.SyncVitals()
			_ = s.SavePlayer()
			s.SendNotice(fmt.Sprintf("降级成功！%s 降至 %d级 %s(%s)（%s）", oldName, newReqLvl, downgraded.Name, config.WingRealmLayerText(newReqLvl, downgraded.WingLayer), economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
			e.refreshActiveForgeViewInPlace(s)
			return
		}
		prevTpl, hasPrev := config.FindPrevLevelTemplate(tpl, s.Player().SectCode)
		if !hasPrev || prevTpl == nil {
			s.SendNotice(fmt.Sprintf("%s 已是最低境界装备", item.Name))
			e.refreshActiveForgeViewInPlace(s)
			return
		}
		cost := forgeLevelTierCost(prevTpl)
		actionKey := fmt.Sprintf("forge:downgrade_wing_tier:%d:%d", instanceID, prevTpl.TemplateID)
		usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("降级至 %d级 %s", prevTpl.RequiredLevel, prevTpl.Name))
		if !coinOK {
			e.refreshActiveForgeViewInPlace(s)
			return
		}
		downgraded, oldName, newReqLvl, err := s.Player().DowngradeItemLevelTier(instanceID)
		if err != nil {
			s.Player().RefundCoins(usedReserve, usedSilver)
			s.SendNotice(err.Error())
			e.refreshActiveForgeViewInPlace(s)
			return
		}
		s.SyncWealth()
		s.SyncVitals()
		_ = s.SavePlayer()
		s.SendNotice(fmt.Sprintf("降级成功！%s 降至 %d级 %s(%s)（%s）", oldName, newReqLvl, downgraded.Name, config.WingRealmLayerText(newReqLvl, downgraded.WingLayer), economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	prevTpl, hasPrev := config.FindPrevLevelTemplate(tpl, s.Player().SectCode)
	if !hasPrev || prevTpl == nil {
		s.SendNotice(fmt.Sprintf("%s 已是最低等级装备", item.Name))
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	cost := forgeLevelTierCost(prevTpl)
	actionKey := fmt.Sprintf("forge:downgrade:%d:%d", instanceID, prevTpl.TemplateID)
	usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("降级至 %d级 %s", prevTpl.RequiredLevel, prevTpl.Name))
	if !coinOK {
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	downgraded, oldName, newReqLvl, err := s.Player().DowngradeItemLevelTier(instanceID)
	if err != nil {
		s.Player().RefundCoins(usedReserve, usedSilver)
		s.SendNotice(err.Error())
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("降级成功！%s 降至 %d级 %s（%s）", oldName, newReqLvl, downgraded.Name, economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
	e.refreshActiveForgeViewInPlace(s)
}

func (e *Env[S]) forgeAppraiseItem(s S, instanceID int64) {
	if instanceID <= 0 {
		s.SendNotice("请先选择背包装备")
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	if _, _, inEquip := s.Player().FindEquippedItem(instanceID); inEquip {
		s.SendNotice("仅限背包中的装备可鉴定，请先卸下")
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	item, _, ok := s.Player().FindBagItem(instanceID)
	if !ok || item == nil {
		s.SendNotice("未在背包中找到该装备，请重新放入")
		s.PanelState().ForgeUI.targetID = 0
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	item.SyncMetaFromTemplate()
	if !item.CanAppraise() {
		if item.IsWing() {
			s.SendNotice("羽翼类装备无法鉴定")
		} else {
			s.SendNotice("该装备无法鉴定")
		}
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	if item.IsIdentified {
		s.SendNotice(fmt.Sprintf("【%s】已经鉴定过，无法重复鉴定", item.Name))
		e.refreshActiveForgeViewInPlace(s)
		return
	}
	cost := forgeAppraiseCost(item)
	actionKey := fmt.Sprintf("forge:appraise:%d:0", instanceID)
	usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("鉴定 %s", item.Name))
	if !coinOK {
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	appraised, quals, err := s.Player().AppraiseBagItem(instanceID)
	if err != nil {
		s.Player().RefundCoins(usedReserve, usedSilver)
		s.SendNotice(err.Error())
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	if _, eqSlot, ok := s.Player().FindBagItem(appraised.InstanceID); ok && eqSlot > 0 {
		s.SendItemSync(appraised, 0, eqSlot-1)
	}
	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()

	if len(quals) > 0 {
		parts := make([]string, 0, len(quals))
		for _, q := range quals {
			parts = append(parts, fmt.Sprintf("%s %s +%d%%", q.StatName, q.TierName, q.Percent))
		}
		s.SendNotice(fmt.Sprintf("鉴定成功！%s 资质：%s", appraised.Name, strings.Join(parts, "，")))
	} else {
		s.SendNotice(fmt.Sprintf("鉴定完成！%s 已激活属性资质", appraised.Name))
	}
	e.refreshActiveForgeViewInPlace(s)
}

func (e *Env[S]) forgeOpenSocket(s S, instanceID int64) {
	if instanceID <= 0 {
		s.SendNotice("请先选择背包装备")
		e.refreshForgeStateInPlace(s)
		return
	}
	if _, _, inEquip := s.Player().FindEquippedItem(instanceID); inEquip {
		s.SendNotice("仅限背包中的装备可开启凹槽，请先卸下")
		e.refreshForgeStateInPlace(s)
		return
	}
	item, _, ok := s.Player().FindBagItem(instanceID)
	if !ok || item == nil {
		s.SendNotice("未在背包中找到该装备，请重新放入")
		s.PanelState().ForgeUI.targetID = 0
		e.refreshForgeStateInPlace(s)
		return
	}

	item.SyncMetaFromTemplate()
	if item.IsFabao() {
		s.SendNotice("法宝开孔请前往法宝大师处操作")
		e.refreshForgeStateInPlace(s)
		return
	}
	if item.IsWing() {
		s.SendNotice(fmt.Sprintf("羽翼默认自带 %d 个羽毛凹槽，无需开孔", config.MaxEquipmentSockets))
		e.refreshForgeStateInPlace(s)
		return
	}
	if item.Type != player.ItemTypeEquip && item.Slot == player.EquipSlotNone {
		s.SendNotice("只能为装备开启凹槽")
		e.refreshForgeStateInPlace(s)
		return
	}
	if item.SocketCount >= config.MaxEquipmentSockets {
		s.SendNotice(fmt.Sprintf("【%s】已开启全部 %d 个凹槽", item.Name, config.MaxEquipmentSockets))
		e.refreshForgeStateInPlace(s)
		return
	}

	cost := forgeSocketCost(item.SocketCount + 1)
	actionKey := fmt.Sprintf("forge:socket:%d:%d", instanceID, item.SocketCount+1)
	usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("开启第 %d 个凹槽", item.SocketCount+1))
	if !coinOK {
		e.refreshForgeStateInPlace(s)
		return
	}

	opened, newCount, err := s.Player().OpenBagItemSocket(instanceID)
	if err != nil {
		s.Player().RefundCoins(usedReserve, usedSilver)
		s.SendNotice(err.Error())
		e.refreshForgeStateInPlace(s)
		return
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("开孔成功！%s 已开启第 %d/%d 个凹槽（%s）", opened.Name, newCount, config.MaxEquipmentSockets, economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
	e.refreshForgeStateInPlace(s)
}

func (e *Env[S]) forgeInlayGem(s S, equipID, gemID int64) {
	if equipID <= 0 {
		s.SendNotice("请先选择背包装备")
		e.refreshForgeStateInPlace(s)
		return
	}
	if gemID <= 0 {
		s.SendNotice("请先在下方背包选择要镶嵌的灵石")
		e.refreshForgeStateInPlace(s)
		return
	}

	equipped, slotIdx, gemTpl, gemRemoved, removedGemID, err := s.Player().InlayBagGem(equipID, gemID)
	if err != nil {
		s.SendNotice(err.Error())
		e.refreshForgeStateInPlace(s)
		return
	}

	if gemRemoved {
		s.PanelState().ForgeUI.gemID = 0
		s.SendInventoryRemove(removedGemID)
	} else if remGem, remSlot, ok := s.Player().FindBagItem(gemID); ok && remGem != nil {
		gridSlot := remSlot - 1
		if gridSlot < 0 {
			gridSlot = 0
		}
		s.SendItemSync(remGem, 0, gridSlot)
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("镶嵌成功！%s 凹槽%d 已镶嵌 %s（%s +%d）", equipped.Name, slotIdx, gemTpl.Name, gemTpl.StatName, gemTpl.Value))
	e.refreshForgeStateInPlace(s)
}

// OpenForgeFuseWorkshop 打开装备融合界面（Form 188 融合子视图）
func (e *Env[S]) OpenForgeFuseWorkshop(s S, npcDef *npc.Definition) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}

	s.CloseMutuallyExclusivePanels()
	s.PanelState().ForgeUI.reset()
	s.PanelState().ForgeUI.pageOpen = true
	if npcDef != nil && npcDef.ID > 0 {
		s.PanelState().ForgeUI.npcID = npcDef.ID
	} else {
		s.PanelState().ForgeUI.npcID = npc.CraftMasterNPCID
	}

	e.reopenForgeFuseMainView(s)
	return true
}

func (e *Env[S]) reopenForgeFuseMainView(s S) {
	s.PanelState().ForgeUI.pageOpen = true
	s.PanelState().ForgeUI.subView = forgeSubViewFuse

	uiBytes := ui.BuildForgeFuseUI(0)
	s.SendUIFormOpen(ui.ForgeFormID, "188.ui", uiBytes, ui.ForgeFuseBagPickPopupMenuSpec)
	_ = s.SendPacket(ui.ForgeFusePlainFlagsPacket())
	e.refreshForgeFuseInPlace(s)
}

func forgeFuseFireRequirement(sacItem *player.Item) (fireTier int8, fireCount int32) {
	if sacItem == nil {
		return 5, 5
	}
	bp := sacItem.GetTotalBonusPoints()
	lines := 0
	if bp.Strength > 0 {
		lines++
	}
	if bp.Defense > 0 {
		lines++
	}
	if bp.Vitality > 0 {
		lines++
	}
	if bp.Intellect > 0 {
		lines++
	}
	if bp.Agility > 0 {
		lines++
	}
	if lines == 1 {
		return 5, 1
	}
	return 5, 5
}

func forgeFuseFireCrystalName(tier int8) string {
	switch tier {
	case 1:
		return "一等火晶"
	case 2:
		return "二等火晶"
	case 3:
		return "三等火晶"
	case 4:
		return "四等火晶"
	default:
		return "五等火晶"
	}
}

func formatForgeFuseItemName(item *player.Item) string {
	if item == nil {
		return ""
	}
	qName := config.QualityTierName(item.Quality)
	if item.AppendLevel > 0 {
		return fmt.Sprintf("%s%d★[%s]", item.Name, item.AppendLevel, qName)
	}
	return fmt.Sprintf("%s[%s]", item.Name, qName)
}

func hasPositiveBonusPoints(item *player.Item) bool {
	if item == nil {
		return false
	}
	bp := item.GetTotalBonusPoints()
	return bp.Strength > 0 || bp.Defense > 0 || bp.Vitality > 0 || bp.Intellect > 0 || bp.Agility > 0
}

func (e *Env[S]) refreshForgeFuseInPlace(s S) {
	if s.Player() == nil {
		return
	}

	var mainItem *player.Item
	if s.PanelState().ForgeUI.targetID > 0 {
		if it, _, ok := s.Player().FindBagItem(s.PanelState().ForgeUI.targetID); ok && it != nil && (it.Type == player.ItemTypeEquip || it.Slot != player.EquipSlotNone) {
			mainItem = it
		} else {
			s.PanelState().ForgeUI.targetID = 0
		}
	}

	var sacItem *player.Item
	if s.PanelState().ForgeUI.sacrificeID > 0 {
		if it, _, ok := s.Player().FindBagItem(s.PanelState().ForgeUI.sacrificeID); ok && it != nil && (it.Type == player.ItemTypeEquip || it.Slot != player.EquipSlotNone) {
			sacItem = it
		} else {
			s.PanelState().ForgeUI.sacrificeID = 0
		}
	}
	if mainItem != nil && sacItem != nil && mainItem.InstanceID == sacItem.InstanceID {
		s.PanelState().ForgeUI.sacrificeID = 0
		sacItem = nil
	}

	s.SendUIText(ui.ForgeFormBase, "装备融合_@确定_@返回")
	s.SendUIText(ui.ForgeFuseMainLabel, "0请选择融合的主装备:")
	s.SendUIText(ui.ForgeFuseSacLabel, "0请选择融合的副装备")
	s.SendUIText(ui.ForgeFuseMatTitleLabel, "0融合所需材料:")
	s.SendUIText(ui.ForgeFusePreviewTitleLabel, "0融合后装备预览:")

	mainSpec := fmt.Sprintf("$%d@%d@0_@0请点击选择主装备@%d@0", ui.ForgeFuseEmptySlotIconID, ui.ForgeFuseBagActionCode, ui.ForgeFuseBagActionCode)
	if mainItem != nil {
		mainItem.SyncMetaFromTemplate()
		cProto := config.ClientPrototypeID(mainItem.TemplateID, mainItem.Quality)
		colorDigit := forgeTitleColorDigit(mainItem.Quality)
		display := formatForgeFuseItemName(mainItem)
		mainSpec = fmt.Sprintf("#%d@0@%d@%d_@%d%s@%d@%d", uint32(cProto), ui.ForgeFuseBagActionCode, mainItem.InstanceID, colorDigit, display, ui.ForgeFuseBagActionCode, mainItem.InstanceID)
	}
	sacSpec := fmt.Sprintf("$%d@%d@0_@0请点击选择副装备@%d@0", ui.ForgeFuseEmptySlotIconID, ui.ForgeFuseBagActionCode, ui.ForgeFuseBagActionCode)
	if sacItem != nil {
		sacItem.SyncMetaFromTemplate()
		cProto := config.ClientPrototypeID(sacItem.TemplateID, sacItem.Quality)
		colorDigit := forgeTitleColorDigit(sacItem.Quality)
		display := formatForgeFuseItemName(sacItem)
		sacSpec = fmt.Sprintf("#%d@0@%d@%d_@%d%s@%d@%d", uint32(cProto), ui.ForgeFuseBagActionCode, sacItem.InstanceID, colorDigit, display, ui.ForgeFuseBagActionCode, sacItem.InstanceID)
	}

	s.SendUIText(ui.ForgeUpperSlotTable, mainSpec)
	s.SendUIText(ui.ForgeGemSlotTable, sacSpec)

	fireTier, fireCount := forgeFuseFireRequirement(sacItem)
	remain := s.Player().CountFireEssenceByTier(fireTier)
	matIcon := fmt.Sprintf("$%d@%d@0", ui.ForgeFuseEmptySlotIconID, ui.ForgeFuseDirectActionCode)
	if fireTpl, ok := config.GetFireEssenceTemplateByTier(fireTier); ok && fireTpl != nil {
		tplID := fireTpl.TemplateID
		matIcon = fmt.Sprintf("#%d@0@%d@0", uint32(tplID), ui.ForgeFuseDirectActionCode)
	}
	s.SendUIText(ui.ForgeFuseMatIconTable, matIcon)
	s.SendUIText(ui.ForgeFuseMatLabel, fmt.Sprintf("0%s×%d    [剩余%d]", forgeFuseFireCrystalName(fireTier), fireCount, remain))

	previewSpec := fmt.Sprintf("$%d@%d@0_@0—@%d@0", ui.ForgeFuseEmptySlotIconID, ui.ForgeFuseDirectActionCode, ui.ForgeFuseDirectActionCode)
	if mainItem != nil {
		cProto := config.ClientPrototypeID(mainItem.TemplateID, mainItem.Quality)
		colorDigit := forgeTitleColorDigit(mainItem.Quality)
		display := formatForgeFuseItemName(mainItem)
		previewSpec = fmt.Sprintf("#%d@0@%d@%d_@%d%s@%d@%d", uint32(cProto), ui.ForgeFuseDirectActionCode, mainItem.InstanceID, colorDigit, display, ui.ForgeFuseDirectActionCode, mainItem.InstanceID)
	}
	s.SendUIText(ui.ForgeFusePreviewTable, previewSpec)
}

func (e *Env[S]) handleForgeFuseUIForm(s S, pkt *protocol.Packet, resourceID, extra int32) {
	if resourceID == ui.ForgeSoftRight || resourceID == ui.SkillSoftRight {
		e.closeForgePage(s)
		return
	}

	switch resourceID {
	case ui.ForgeBagGridTable:
		e.handleForgeFuseBagCellClick(s, pkt, extra)
	case ui.ForgeUpperSlotTable:
		e.handleForgeFuseSlotClick(s, pkt, extra, true)
	case ui.ForgeGemSlotTable:
		e.handleForgeFuseSlotClick(s, pkt, extra, false)
	case ui.ForgeFusePreviewTable:
		s.ClearSilverFallbackConfirm()
		mainID := s.PanelState().ForgeUI.targetID
		if mainID <= 0 {
			s.SendNotice("请先选择融合的主装备")
			return
		}
		mainItem, _, okMain := s.Player().FindBagItem(mainID)
		if !okMain || mainItem == nil {
			s.PanelState().ForgeUI.targetID = 0
			e.refreshForgeFuseInPlace(s)
			return
		}
		preview := *mainItem
		preview.InstanceID = 0
		if sacID := s.PanelState().ForgeUI.sacrificeID; sacID > 0 {
			if sacItem, _, okSac := s.Player().FindBagItem(sacID); okSac && sacItem != nil {
				if err := player.ValidateEquipmentFusePair(mainItem, sacItem); err == nil && hasPositiveBonusPoints(sacItem) {
					preview.BonusPoints = sacItem.GetTotalBonusPoints()
					preview.AppraisalBonus = player.StatPoints{}
				}
			}
		}
		e.sendForgeItemDetail(s, &preview)
	case ui.ForgeFuseMatIconTable:
		var sacItem *player.Item
		if s.PanelState().ForgeUI.sacrificeID > 0 {
			if it, _, ok := s.Player().FindBagItem(s.PanelState().ForgeUI.sacrificeID); ok && it != nil {
				sacItem = it
			}
		}
		fireTier, _ := forgeFuseFireRequirement(sacItem)
		if fireTpl, ok := config.GetFireEssenceTemplateByTier(fireTier); ok && fireTpl != nil {
			e.sendFireEssenceTemplateDetail(s, fireTpl)
		}
	case ui.ForgeBtnFuse, ui.ForgeSoftLeft:
		e.forgeFuseEquipment(s, s.PanelState().ForgeUI.targetID, s.PanelState().ForgeUI.sacrificeID)
	case ui.ForgeBtnInspect:
		s.ClearSilverFallbackConfirm()
		targetID := s.PanelState().ForgeUI.targetID
		if targetID <= 0 {
			targetID = s.PanelState().ForgeUI.sacrificeID
		}
		if targetID <= 0 {
			s.SendNotice("请先放入装备再查看属性")
			e.refreshForgeFuseInPlace(s)
			return
		}
		if it, _, ok := s.Player().FindBagItem(targetID); ok && it != nil {
			e.sendForgeItemDetail(s, it)
		} else {
			e.refreshForgeFuseInPlace(s)
		}
	case ui.ForgeBtnUnload:
		s.ClearSilverFallbackConfirm()
		s.PanelState().ForgeUI.targetID = 0
		s.PanelState().ForgeUI.sacrificeID = 0
		e.refreshForgeFuseInPlace(s)
	default:
		e.refreshForgeFuseInPlace(s)
	}
}

func (e *Env[S]) handleForgeFuseBagCellClick(s S, pkt *protocol.Packet, extra int32) {
	grid := e.buildForgeBagGridCells(s)
	var selected *player.Item

	if len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok {
			idx := int(cellVal)
			if idx >= 0 && idx < len(grid) {
				selected = grid[idx]
			}
		}
	}
	if selected == nil && len(pkt.Elements) >= 4 {
		if idVal, ok := pkt.GetInteger(3); ok && idVal > 0 {
			if it, _, found := s.Player().FindBagItem(idVal); found {
				selected = it
			}
		}
	}
	if selected == nil && len(pkt.Elements) < 9 && extra >= 0 && int(extra) < len(grid) {
		selected = grid[int(extra)]
	}
	if selected == nil {
		s.SendNotice("该格子为空")
		e.refreshForgeFuseInPlace(s)
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}
	if actionCode == 3 {
		s.ClearSilverFallbackConfirm()
		e.sendForgeItemDetail(s, selected)
		return
	}

	if selected.Type != player.ItemTypeEquip && selected.Slot == player.EquipSlotNone {
		s.SendNotice("只能放入装备进行融合")
		e.refreshForgeFuseInPlace(s)
		return
	}
	if selected.IsWing() || selected.IsFabao() || selected.Slot == player.EquipSlotTalisman {
		s.SendNotice("羽翼与法宝暂不支持装备融合")
		e.refreshForgeFuseInPlace(s)
		return
	}

	s.ClearSilverFallbackConfirm()
	switch actionCode {
	case 1:
		s.PanelState().ForgeUI.targetID = selected.InstanceID
		if s.PanelState().ForgeUI.sacrificeID == selected.InstanceID {
			s.PanelState().ForgeUI.sacrificeID = 0
		}
	case 2:
		s.PanelState().ForgeUI.sacrificeID = selected.InstanceID
		if s.PanelState().ForgeUI.targetID == selected.InstanceID {
			s.PanelState().ForgeUI.targetID = 0
		}
	default:
		if s.PanelState().ForgeUI.targetID <= 0 {
			s.PanelState().ForgeUI.targetID = selected.InstanceID
		} else if s.PanelState().ForgeUI.sacrificeID <= 0 && s.PanelState().ForgeUI.targetID != selected.InstanceID {
			s.PanelState().ForgeUI.sacrificeID = selected.InstanceID
		} else {
			s.PanelState().ForgeUI.targetID = selected.InstanceID
			if s.PanelState().ForgeUI.sacrificeID == selected.InstanceID {
				s.PanelState().ForgeUI.sacrificeID = 0
			}
		}
	}
	e.refreshForgeFuseInPlace(s)
}

func (e *Env[S]) handleForgeFuseSlotClick(s S, pkt *protocol.Packet, _ int32, isMain bool) {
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
		if selected, _, ok := s.Player().FindBagItem(pickedID); ok && selected != nil {
			if actionCode == 2 {
				s.ClearSilverFallbackConfirm()
				e.sendForgeItemDetail(s, selected)
				return
			}
			if selected.Type != player.ItemTypeEquip && selected.Slot == player.EquipSlotNone {
				s.SendNotice("只能放入装备进行融合")
				return
			}
			if selected.IsWing() || selected.IsFabao() || selected.Slot == player.EquipSlotTalisman {
				s.SendNotice("羽翼与法宝暂不支持装备融合")
				return
			}
			s.ClearSilverFallbackConfirm()
			if isMain {
				s.PanelState().ForgeUI.targetID = selected.InstanceID
				if s.PanelState().ForgeUI.sacrificeID == selected.InstanceID {
					s.PanelState().ForgeUI.sacrificeID = 0
				}
			} else {
				s.PanelState().ForgeUI.sacrificeID = selected.InstanceID
				if s.PanelState().ForgeUI.targetID == selected.InstanceID {
					s.PanelState().ForgeUI.targetID = 0
				}
			}
			s.SendUIFormClose(ui.ForgeFuseNativeBagFormID)
			e.refreshForgeFuseInPlace(s)
			return
		}
	}

	itemID := s.PanelState().ForgeUI.sacrificeID
	if isMain {
		itemID = s.PanelState().ForgeUI.targetID
	}
	switch actionCode {
	case 2:
		if itemID <= 0 {
			e.refreshForgeFuseInPlace(s)
			return
		}
		s.ClearSilverFallbackConfirm()
		if it, _, ok := s.Player().FindBagItem(itemID); ok && it != nil {
			e.sendForgeItemDetail(s, it)
		} else {
			if isMain {
				s.PanelState().ForgeUI.targetID = 0
			} else {
				s.PanelState().ForgeUI.sacrificeID = 0
			}
			e.refreshForgeFuseInPlace(s)
		}
	case 3:
		s.ClearSilverFallbackConfirm()
		if isMain {
			s.PanelState().ForgeUI.targetID = 0
		} else {
			s.PanelState().ForgeUI.sacrificeID = 0
		}
		e.refreshForgeFuseInPlace(s)
	default:
		e.refreshForgeFuseInPlace(s)
	}
}

func (e *Env[S]) forgeFuseEquipment(s S, mainID, sacID int64) {
	if mainID <= 0 {
		s.SendNotice("请先放入要融合的主装备")
		e.refreshForgeFuseInPlace(s)
		return
	}
	if sacID <= 0 {
		s.SendNotice("请先放入被融合的装备")
		e.refreshForgeFuseInPlace(s)
		return
	}
	if mainID == sacID || int32(mainID) == int32(sacID) {
		s.SendNotice("主装备与被融合装备不能为同一件装备")
		e.refreshForgeFuseInPlace(s)
		return
	}

	mainItem, _, okMain := s.Player().FindBagItem(mainID)
	if !okMain || mainItem == nil {
		s.PanelState().ForgeUI.targetID = 0
		s.SendNotice("未在背包中找到主装备，请重新放入")
		e.refreshForgeFuseInPlace(s)
		return
	}
	sacItem, _, okSac := s.Player().FindBagItem(sacID)
	if !okSac || sacItem == nil {
		s.PanelState().ForgeUI.sacrificeID = 0
		s.SendNotice("未在背包中找到被融合装备，请重新放入")
		e.refreshForgeFuseInPlace(s)
		return
	}
	if err := player.ValidateEquipmentFusePair(mainItem, sacItem); err != nil {
		s.SendNotice(err.Error())
		e.refreshForgeFuseInPlace(s)
		return
	}
	sacBonus := sacItem.GetTotalBonusPoints()
	if sacBonus.Strength <= 0 && sacBonus.Defense <= 0 && sacBonus.Vitality <= 0 && sacBonus.Intellect <= 0 && sacBonus.Agility <= 0 {
		s.SendNotice(fmt.Sprintf("被融合装备【%s】没有附加属性，无法进行融合", sacItem.Name))
		e.refreshForgeFuseInPlace(s)
		return
	}

	fireTier, fireCount := forgeFuseFireRequirement(sacItem)
	fireName := forgeFuseFireCrystalName(fireTier)
	avail := s.Player().CountFireEssenceByTier(fireTier)
	if avail < fireCount {
		s.SendNotice(fmt.Sprintf("%s不足（需%d个，当前%d个）", fireName, fireCount, avail))
		e.refreshForgeFuseInPlace(s)
		return
	}

	fused, sacName, transferred, err := s.Player().FuseEquipmentBonusPoints(mainID, sacID)
	if err != nil {
		s.SendNotice(err.Error())
		e.refreshForgeFuseInPlace(s)
		return
	}

	removedMatIDs, updatedMats, usedBind, consumeErr := s.Player().ConsumeFireEssenceByTier(fireTier, fireCount)
	if consumeErr == nil && usedBind && fused != nil {
		fused.IsBind = true
	}

	s.PanelState().ForgeUI.sacrificeID = 0
	s.SendInventoryRemove(sacID)
	for _, rmID := range removedMatIDs {
		s.SendInventoryRemove(rmID)
	}
	for _, entry := range updatedMats {
		if entry.Item != nil {
			s.SendItemSync(entry.Item, 0, entry.GridSlot)
		}
	}
	if fused != nil {
		if _, slot, ok := s.Player().FindBagItem(fused.InstanceID); ok {
			s.SendItemSync(fused, 0, slot-1)
		}
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()

	bonusDesc := strings.Join(config.EquipmentBonusPoints{
		Strength:  transferred.Strength,
		Defense:   transferred.Defense,
		Vitality:  transferred.Vitality,
		Intellect: transferred.Intellect,
		Agility:   transferred.Agility,
	}.FormatDetailLines(), " ")
	s.SendNotice(fmt.Sprintf("融合成功！消耗%s×%d，已将【%s】的附加属性（%s）融合至【%s】",
		fireName, fireCount, sacName, bonusDesc, fused.Name))
	e.refreshForgeFuseInPlace(s)
}

func formatForgeUpgradeItemName(item *player.Item) string {
	if item == nil {
		return ""
	}
	if item.IsWing() {
		return fmt.Sprintf("%s(%d级%d层)[%s]", item.Name, item.RequiredLevel, config.NormalizeWingLayer(item.WingLayer), config.WingQualityTierName(item.Quality))
	}
	return fmt.Sprintf("%s(%d级)[%s]", item.Name, item.RequiredLevel, config.QualityTierName(item.Quality))
}

func forgeUpgradeSilverCostsForItem(item *player.Item, sectCode int8) []config.SilverUpgradeCost {
	if item == nil {
		return nil
	}
	item.SyncMetaFromTemplate()
	if item.IsWing() || item.IsFabao() || item.IsCostume() || item.HasSpecialEffect(config.EquipEffectWuJiBie) {
		return nil
	}
	tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID)
	if !hasTpl || tpl == nil {
		return nil
	}
	if nextTpl, hasNext := config.FindNextLevelTemplate(tpl, sectCode); !hasNext || nextTpl == nil {
		return nil
	}
	return config.EquipUpgradeSilverCosts(item.RequiredLevel, item.Quality)
}

func (e *Env[S]) sendSilverTemplateDetail(s S, tpl *config.MaterialTemplate) {
	if s.Player() == nil || tpl == nil {
		return
	}
	owned := s.Player().CountSilverByTier(tpl.Tier)
	s.SendItemDetail(tpl.TemplateID, config.FormatMaterialDetailDescription(tpl, owned))
}

// OpenForgeUpgradeWorkshop 打开独立的装备升级页面（Form 188 原生 Form 93 选装子视图）
func (e *Env[S]) OpenForgeUpgradeWorkshop(s S, npcDef *npc.Definition) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}

	s.CloseMutuallyExclusivePanels()
	s.PanelState().ForgeUI.reset()
	s.PanelState().ForgeUI.pageOpen = true
	s.PanelState().ForgeUI.subView = forgeSubViewLevelUp
	if npcDef != nil && npcDef.ID > 0 {
		s.PanelState().ForgeUI.npcID = npcDef.ID
	} else {
		s.PanelState().ForgeUI.npcID = npc.CraftMasterNPCID
	}

	s.SendUIFormOpen(ui.ForgeFormID, "188.ui", ui.BuildForgeUpgradeUI(), ui.ForgeFuseBagPickPopupMenuSpec)
	_ = s.SendPacket(ui.ForgeUpgradePlainFlagsPacket())
	e.refreshForgeUpgradeInPlace(s)
	return true
}

func (e *Env[S]) refreshForgeUpgradeInPlace(s S) {
	if s.Player() == nil {
		return
	}

	var selected *player.Item
	if s.PanelState().ForgeUI.targetID > 0 {
		if it, _, ok := s.Player().FindBagItem(s.PanelState().ForgeUI.targetID); ok && it != nil && (it.Type == player.ItemTypeEquip || it.Slot != player.EquipSlotNone) {
			selected = it
		} else {
			s.PanelState().ForgeUI.targetID = 0
		}
	}

	s.SendUIText(ui.ForgeFormBase, "装备升级_@确定_@返回")
	s.SendUIText(ui.ForgeFuseMainLabel, "0请选择要升级的装备:")
	s.SendUIText(ui.ForgeFuseMatTitleLabel, "0升级所需消耗材料:")
	s.SendUIText(ui.ForgeFusePreviewTitleLabel, "0升级后装备预览:")
	s.SendUIText(ui.ForgeBtnEnhance, "0确认升级")

	slotSpec := fmt.Sprintf("$%d@%d@0_@0请点击选择要升级的装备@%d@0", ui.ForgeFuseEmptySlotIconID, ui.ForgeFuseBagActionCode, ui.ForgeFuseBagActionCode)
	mat1Icon := fmt.Sprintf("$%d@%d@0", ui.ForgeFuseEmptySlotIconID, ui.ForgeFuseDirectActionCode)
	mat1Text := "0—"
	mat2Icon := "&"
	mat2Text := ""
	silverText := "0消耗银两: —"
	previewSpec := fmt.Sprintf("$%d@%d@0_@0—@%d@0", ui.ForgeFuseEmptySlotIconID, ui.ForgeFuseDirectActionCode, ui.ForgeFuseDirectActionCode)

	if selected != nil {
		selected.SyncMetaFromTemplate()
		cProto := config.ClientPrototypeID(selected.TemplateID, selected.Quality)
		colorDigit := forgeTitleColorDigit(selected.Quality)
		slotSpec = fmt.Sprintf("#%d@0@%d@%d_@%d%s@%d@%d", uint32(cProto), ui.ForgeFuseBagActionCode, selected.InstanceID, colorDigit, formatForgeUpgradeItemName(selected), ui.ForgeFuseBagActionCode, selected.InstanceID)

		preview, canUpgrade := player.BuildLevelUpgradePreviewSnapshot(selected, s.Player().SectCode)
		if !canUpgrade || preview == nil {
			mat1Icon = "&"
			mat1Text = "0无"
			silverText = "3已达最高等级"
		} else {
			if tpl, hasTpl := config.GetEquipmentTemplate(selected.TemplateID); hasTpl && tpl != nil {
				if selected.Slot == player.EquipSlotWing || config.IsWingTemplate(tpl) {
					curLayer := config.NormalizeWingLayer(selected.WingLayer)
					if curLayer < config.WingMaxLayer {
						silverText = fmt.Sprintf("0消耗银两: %d", config.WingLayerUpgradeCost(tpl.RequiredLevel, curLayer))
					} else if nextTpl, hasNext := config.FindNextLevelTemplate(tpl, s.Player().SectCode); hasNext && nextTpl != nil {
						silverText = fmt.Sprintf("0消耗银两: %d", forgeLevelTierCost(nextTpl))
					}
				} else if nextTpl, hasNext := config.FindNextLevelTemplate(tpl, s.Player().SectCode); hasNext && nextTpl != nil {
					silverText = fmt.Sprintf("0消耗银两: %d", forgeLevelTierCost(nextTpl))
				}
			}

			reqs := forgeUpgradeSilverCostsForItem(selected, s.Player().SectCode)
			if len(reqs) == 0 {
				mat1Icon = "&"
				mat1Text = "0无"
			} else {
				for idx, req := range reqs {
					if idx >= 2 {
						break
					}
					remain := s.Player().CountSilverByTier(req.Tier)
					color := "0"
					if remain < req.Count {
						color = "2"
					}
					tplID := req.TemplateID
					iconSpec := fmt.Sprintf("#%d@0@%d@0", uint32(tplID), ui.ForgeFuseDirectActionCode)
					labelText := fmt.Sprintf("%s%s×%d    [剩余%d]", color, req.Name, req.Count, remain)
					if idx == 0 {
						mat1Icon = iconSpec
						mat1Text = labelText
					} else {
						mat2Icon = iconSpec
						mat2Text = labelText
					}
				}
			}

			nextProto := config.ClientPrototypeID(preview.TemplateID, preview.Quality)
			nextColor := forgeTitleColorDigit(preview.Quality)
			previewSpec = fmt.Sprintf("#%d@0@%d@%d_@%d%s@%d@%d", uint32(nextProto), ui.ForgeFuseDirectActionCode, selected.InstanceID, nextColor, formatForgeUpgradeItemName(preview), ui.ForgeFuseDirectActionCode, selected.InstanceID)
		}
	}

	s.SendUIText(ui.ForgeUpperSlotTable, slotSpec)
	s.SendUIText(ui.ForgeUpgradeMat1IconTable, mat1Icon)
	s.SendUIText(ui.ForgeUpgradeMat1Label, mat1Text)
	s.SendUIText(ui.ForgeUpgradeMat2IconTable, mat2Icon)
	s.SendUIText(ui.ForgeUpgradeMat2Label, mat2Text)
	s.SendUIText(ui.ForgeUpgradeSilverLabel, silverText)
	s.SendUIText(ui.ForgeFusePreviewTable, previewSpec)
}

func (e *Env[S]) handleForgeUpgradeUIForm(s S, pkt *protocol.Packet, resourceID, _ int32) {
	if resourceID == ui.ForgeSoftRight || resourceID == ui.SkillSoftRight {
		e.closeForgePage(s)
		return
	}

	switch resourceID {
	case ui.ForgeUpperSlotTable:
		e.handleForgeSingleSlotPick(s, pkt, true)
	case ui.ForgeUpgradeMat1IconTable, ui.ForgeUpgradeMat2IconTable:
		targetID := s.PanelState().ForgeUI.targetID
		if targetID <= 0 {
			return
		}
		item, _, ok := s.Player().FindBagItem(targetID)
		if !ok || item == nil {
			return
		}
		reqs := forgeUpgradeSilverCostsForItem(item, s.Player().SectCode)
		idx := 0
		if resourceID == ui.ForgeUpgradeMat2IconTable {
			idx = 1
		}
		if idx < len(reqs) {
			if tpl, okTpl := config.GetSilverTemplateByTier(reqs[idx].Tier); okTpl && tpl != nil {
				e.sendSilverTemplateDetail(s, tpl)
			}
		}
	case ui.ForgeFusePreviewTable:
		s.ClearSilverFallbackConfirm()
		targetID := s.PanelState().ForgeUI.targetID
		if targetID <= 0 {
			s.SendNotice("请先选择要升级的装备")
			return
		}
		item, _, ok := s.Player().FindBagItem(targetID)
		if !ok || item == nil {
			s.PanelState().ForgeUI.targetID = 0
			e.refreshForgeUpgradeInPlace(s)
			return
		}
		preview, canUpgrade := player.BuildLevelUpgradePreviewSnapshot(item, s.Player().SectCode)
		if !canUpgrade || preview == nil {
			s.SendNotice(fmt.Sprintf("%s 已是最高等级装备", item.Name))
			return
		}
		e.sendForgeItemDetail(s, preview)
	case ui.ForgeBtnEnhance, ui.ForgeSoftLeft:
		e.forgeUpgradeLevelTier(s, s.PanelState().ForgeUI.targetID)
	default:
		e.refreshForgeUpgradeInPlace(s)
	}
}

// OpenForgeQualityWorkshop 打开独立的提升品质页面（Form 188 原生 Form 93 选装子视图）
func (e *Env[S]) OpenForgeQualityWorkshop(s S, npcDef *npc.Definition) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}

	s.CloseMutuallyExclusivePanels()
	s.PanelState().ForgeUI.reset()
	s.PanelState().ForgeUI.pageOpen = true
	s.PanelState().ForgeUI.subView = forgeSubViewQuality
	if npcDef != nil && npcDef.ID > 0 {
		s.PanelState().ForgeUI.npcID = npcDef.ID
	} else {
		s.PanelState().ForgeUI.npcID = npc.CraftMasterNPCID
	}

	s.SendUIFormOpen(ui.ForgeFormID, "188.ui", ui.BuildForgeQualityUI(), ui.ForgeFuseBagPickPopupMenuSpec)
	_ = s.SendPacket(ui.ForgeQualityPlainFlagsPacket())
	e.refreshForgeQualityInPlace(s)
	return true
}

func (e *Env[S]) refreshForgeQualityInPlace(s S) {
	if s.Player() == nil {
		return
	}

	var selected *player.Item
	if s.PanelState().ForgeUI.targetID > 0 {
		if it, _, ok := s.Player().FindBagItem(s.PanelState().ForgeUI.targetID); ok && it != nil && (it.Type == player.ItemTypeEquip || it.Slot != player.EquipSlotNone) {
			selected = it
		} else {
			s.PanelState().ForgeUI.targetID = 0
		}
	}

	s.SendUIText(ui.ForgeFormBase, "提升品质_@确定_@返回")
	s.SendUIText(ui.ForgeFuseMainLabel, "0请选择要提升品质的装备:")
	s.SendUIText(ui.ForgeFuseMatTitleLabel, "0提品所需消耗:")
	s.SendUIText(ui.ForgeFusePreviewTitleLabel, "0提品后装备预览:")
	s.SendUIText(ui.ForgeBtnQuality, "0确认提品")

	slotSpec := fmt.Sprintf("$%d@%d@0_@0请点击选择要提品的装备@%d@0", ui.ForgeFuseEmptySlotIconID, ui.ForgeFuseBagActionCode, ui.ForgeFuseBagActionCode)
	silverText := "0消耗银两: —"
	curQualityText := "0当前品质: —"
	targetQualityText := "0目标品质: —"
	previewSpec := fmt.Sprintf("$%d@%d@0_@0—@%d@0", ui.ForgeFuseEmptySlotIconID, ui.ForgeFuseDirectActionCode, ui.ForgeFuseDirectActionCode)

	if selected != nil {
		selected.SyncMetaFromTemplate()
		cProto := config.ClientPrototypeID(selected.TemplateID, selected.Quality)
		colorDigit := forgeTitleColorDigit(selected.Quality)
		slotSpec = fmt.Sprintf("#%d@0@%d@%d_@%d%s@%d@%d", uint32(cProto), ui.ForgeFuseBagActionCode, selected.InstanceID, colorDigit, formatForgeUpgradeItemName(selected), ui.ForgeFuseBagActionCode, selected.InstanceID)

		qName := config.QualityTierName(selected.Quality)
		if selected.IsWing() {
			qName = config.WingQualityTierName(selected.Quality)
		}
		curQualityText = fmt.Sprintf("%d当前品质: %s", colorDigit, qName)

		preview, canQuality := player.BuildQualityUpgradePreviewSnapshot(selected)
		if !canQuality || preview == nil {
			silverText = "3已达最高品质"
			targetQualityText = "3目标品质: 已达最高"
		} else {
			silverText = fmt.Sprintf("0消耗银两: %d", forgeQualityCost(selected))
			nextQName := config.QualityTierName(preview.Quality)
			if preview.IsWing() {
				nextQName = config.WingQualityTierName(preview.Quality)
			}
			nextColor := forgeTitleColorDigit(preview.Quality)
			targetQualityText = fmt.Sprintf("%d目标品质: %s", nextColor, nextQName)
			nextProto := config.ClientPrototypeID(preview.TemplateID, preview.Quality)
			previewSpec = fmt.Sprintf("#%d@0@%d@%d_@%d%s@%d@%d", uint32(nextProto), ui.ForgeFuseDirectActionCode, selected.InstanceID, nextColor, formatForgeUpgradeItemName(preview), ui.ForgeFuseDirectActionCode, selected.InstanceID)
		}
	}

	s.SendUIText(ui.ForgeUpperSlotTable, slotSpec)
	s.SendUIText(ui.ForgeUpgradeSilverLabel, silverText)
	s.SendUIText(ui.ForgeUpgradeMat1Label, curQualityText)
	s.SendUIText(ui.ForgeUpgradeMat2Label, targetQualityText)
	s.SendUIText(ui.ForgeFusePreviewTable, previewSpec)
}

func (e *Env[S]) handleForgeQualityUIForm(s S, pkt *protocol.Packet, resourceID, _ int32) {
	if resourceID == ui.ForgeSoftRight || resourceID == ui.SkillSoftRight {
		e.closeForgePage(s)
		return
	}

	switch resourceID {
	case ui.ForgeUpperSlotTable:
		e.handleForgeSingleSlotPick(s, pkt, false)
	case ui.ForgeFusePreviewTable:
		s.ClearSilverFallbackConfirm()
		targetID := s.PanelState().ForgeUI.targetID
		if targetID <= 0 {
			s.SendNotice("请先选择要提品的装备")
			return
		}
		item, _, ok := s.Player().FindBagItem(targetID)
		if !ok || item == nil {
			s.PanelState().ForgeUI.targetID = 0
			e.refreshForgeQualityInPlace(s)
			return
		}
		preview, canQuality := player.BuildQualityUpgradePreviewSnapshot(item)
		if !canQuality || preview == nil {
			maxName := "仙品"
			if item.IsWing() {
				maxName = config.WingQualityTierName(config.QualityImmortal)
			}
			s.SendNotice(fmt.Sprintf("%s 已达%s最高品质", item.Name, maxName))
			return
		}
		e.sendForgeItemDetail(s, preview)
	case ui.ForgeBtnQuality, ui.ForgeSoftLeft:
		e.forgeUpgradeQuality(s, s.PanelState().ForgeUI.targetID)
	default:
		e.refreshForgeQualityInPlace(s)
	}
}

// OpenForgeDowngradeWorkshop 打开独立的装备降级页面（Form 188 原生 Form 93 选装子视图）
func (e *Env[S]) OpenForgeDowngradeWorkshop(s S, npcDef *npc.Definition) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}

	s.CloseMutuallyExclusivePanels()
	s.PanelState().ForgeUI.reset()
	s.PanelState().ForgeUI.pageOpen = true
	s.PanelState().ForgeUI.subView = forgeSubViewDowngrade
	if npcDef != nil && npcDef.ID > 0 {
		s.PanelState().ForgeUI.npcID = npcDef.ID
	} else {
		s.PanelState().ForgeUI.npcID = npc.CraftMasterNPCID
	}

	s.SendUIFormOpen(ui.ForgeFormID, "188.ui", ui.BuildForgeDowngradeUI(), ui.ForgeFuseBagPickPopupMenuSpec)
	_ = s.SendPacket(ui.ForgeDowngradePlainFlagsPacket())
	e.refreshForgeDowngradeInPlace(s)
	return true
}

func (e *Env[S]) refreshForgeDowngradeInPlace(s S) {
	if s.Player() == nil {
		return
	}

	var selected *player.Item
	if s.PanelState().ForgeUI.targetID > 0 {
		if it, _, ok := s.Player().FindBagItem(s.PanelState().ForgeUI.targetID); ok && it != nil && (it.Type == player.ItemTypeEquip || it.Slot != player.EquipSlotNone) {
			selected = it
		} else {
			s.PanelState().ForgeUI.targetID = 0
		}
	}

	s.SendUIText(ui.ForgeFormBase, "装备降级_@确定_@返回")
	s.SendUIText(ui.ForgeFuseMainLabel, "0请选择要降级的装备:")
	s.SendUIText(ui.ForgeFuseMatTitleLabel, "0降级所需消耗:")
	s.SendUIText(ui.ForgeFusePreviewTitleLabel, "0降级后装备预览:")
	s.SendUIText(ui.ForgeBtnDowngrade, "0确认降级")

	slotSpec := fmt.Sprintf("$%d@%d@0_@0请点击选择要降级的装备@%d@0", ui.ForgeFuseEmptySlotIconID, ui.ForgeFuseBagActionCode, ui.ForgeFuseBagActionCode)
	silverText := "0消耗银两: —"
	curLevelText := "0当前等级: —"
	targetLevelText := "0目标等级: —"
	previewSpec := fmt.Sprintf("$%d@%d@0_@0—@%d@0", ui.ForgeFuseEmptySlotIconID, ui.ForgeFuseDirectActionCode, ui.ForgeFuseDirectActionCode)

	if selected != nil {
		selected.SyncMetaFromTemplate()
		cProto := config.ClientPrototypeID(selected.TemplateID, selected.Quality)
		colorDigit := forgeTitleColorDigit(selected.Quality)
		slotSpec = fmt.Sprintf("#%d@0@%d@%d_@%d%s@%d@%d", uint32(cProto), ui.ForgeFuseBagActionCode, selected.InstanceID, colorDigit, formatForgeUpgradeItemName(selected), ui.ForgeFuseBagActionCode, selected.InstanceID)

		if selected.IsWing() {
			curLevelText = fmt.Sprintf("0当前等级: %s", config.WingRealmLayerText(selected.RequiredLevel, selected.WingLayer))
		} else {
			curLevelText = fmt.Sprintf("0当前等级: %d级", selected.RequiredLevel)
		}

		preview, canDowngrade := player.BuildLevelDowngradePreviewSnapshot(selected, s.Player().SectCode)
		if !canDowngrade || preview == nil {
			silverText = "3已达最低等级"
			targetLevelText = "3目标等级: 无法降级"
		} else {
			if tpl, hasTpl := config.GetEquipmentTemplate(selected.TemplateID); hasTpl && tpl != nil {
				if selected.Slot == player.EquipSlotWing || config.IsWingTemplate(tpl) {
					curLayer := config.NormalizeWingLayer(selected.WingLayer)
					if curLayer > config.WingMinLayer {
						silverText = fmt.Sprintf("0消耗银两: %d", config.WingLayerUpgradeCost(tpl.RequiredLevel, curLayer-1))
					} else if prevTpl, hasPrev := config.FindPrevLevelTemplate(tpl, s.Player().SectCode); hasPrev && prevTpl != nil {
						silverText = fmt.Sprintf("0消耗银两: %d", forgeLevelTierCost(prevTpl))
					}
				} else if prevTpl, hasPrev := config.FindPrevLevelTemplate(tpl, s.Player().SectCode); hasPrev && prevTpl != nil {
					silverText = fmt.Sprintf("0消耗银两: %d", forgeLevelTierCost(prevTpl))
				}
			}

			if preview.IsWing() {
				targetLevelText = fmt.Sprintf("0目标等级: %s", config.WingRealmLayerText(preview.RequiredLevel, preview.WingLayer))
			} else {
				targetLevelText = fmt.Sprintf("0目标等级: %d级", preview.RequiredLevel)
			}
			prevProto := config.ClientPrototypeID(preview.TemplateID, preview.Quality)
			prevColor := forgeTitleColorDigit(preview.Quality)
			previewSpec = fmt.Sprintf("#%d@0@%d@%d_@%d%s@%d@%d", uint32(prevProto), ui.ForgeFuseDirectActionCode, selected.InstanceID, prevColor, formatForgeUpgradeItemName(preview), ui.ForgeFuseDirectActionCode, selected.InstanceID)
		}
	}

	s.SendUIText(ui.ForgeUpperSlotTable, slotSpec)
	s.SendUIText(ui.ForgeUpgradeSilverLabel, silverText)
	s.SendUIText(ui.ForgeUpgradeMat1Label, curLevelText)
	s.SendUIText(ui.ForgeUpgradeMat2Label, targetLevelText)
	s.SendUIText(ui.ForgeFusePreviewTable, previewSpec)
}

func (e *Env[S]) handleForgeDowngradeUIForm(s S, pkt *protocol.Packet, resourceID, _ int32) {
	if resourceID == ui.ForgeSoftRight || resourceID == ui.SkillSoftRight {
		e.closeForgePage(s)
		return
	}

	switch resourceID {
	case ui.ForgeUpperSlotTable:
		e.handleForgeSingleSlotPick(s, pkt, false)
	case ui.ForgeFusePreviewTable:
		s.ClearSilverFallbackConfirm()
		targetID := s.PanelState().ForgeUI.targetID
		if targetID <= 0 {
			s.SendNotice("请先选择要降级的装备")
			return
		}
		item, _, ok := s.Player().FindBagItem(targetID)
		if !ok || item == nil {
			s.PanelState().ForgeUI.targetID = 0
			e.refreshForgeDowngradeInPlace(s)
			return
		}
		preview, canDowngrade := player.BuildLevelDowngradePreviewSnapshot(item, s.Player().SectCode)
		if !canDowngrade || preview == nil {
			s.SendNotice(fmt.Sprintf("%s 已是最低等级装备", item.Name))
			return
		}
		e.sendForgeItemDetail(s, preview)
	case ui.ForgeBtnDowngrade, ui.ForgeSoftLeft:
		e.forgeDowngradeLevelTier(s, s.PanelState().ForgeUI.targetID)
	default:
		e.refreshForgeDowngradeInPlace(s)
	}
}

// OpenForgeAppraiseWorkshop 打开独立的装备鉴定页面（Form 188 原生 Form 93 选装子视图）
func (e *Env[S]) OpenForgeAppraiseWorkshop(s S, npcDef *npc.Definition) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}

	s.CloseMutuallyExclusivePanels()
	s.ClearAllPendingNPCDialogs()
	s.PanelState().ForgeUI.reset()
	s.PanelState().ForgeUI.pageOpen = true
	s.PanelState().ForgeUI.subView = forgeSubViewAppraise
	if npcDef != nil && npcDef.ID > 0 {
		s.PanelState().ForgeUI.npcID = npcDef.ID
	} else {
		s.PanelState().ForgeUI.npcID = npc.AppraiseMasterNPCID
	}

	s.SendUIFormOpen(ui.ForgeFormID, "188.ui", ui.BuildForgeAppraiseUI(), ui.ForgeFuseBagPickPopupMenuSpec)
	_ = s.SendPacket(ui.ForgeAppraisePlainFlagsPacket())
	e.refreshForgeAppraiseInPlace(s)
	return true
}

func (e *Env[S]) refreshForgeAppraiseInPlace(s S) {
	if s.Player() == nil {
		return
	}

	var selected *player.Item
	if s.PanelState().ForgeUI.targetID > 0 {
		if it, _, ok := s.Player().FindBagItem(s.PanelState().ForgeUI.targetID); ok && it != nil && (it.Type == player.ItemTypeEquip || it.Slot != player.EquipSlotNone) {
			selected = it
		} else {
			s.PanelState().ForgeUI.targetID = 0
		}
	}

	s.SendUIText(ui.ForgeFormBase, "装备鉴定_@确定_@返回")
	s.SendUIText(ui.ForgeFuseMainLabel, "0请选择要鉴定的装备:")
	s.SendUIText(ui.ForgeFuseMatTitleLabel, "0鉴定所需消耗:")
	s.SendUIText(ui.ForgeFusePreviewTitleLabel, "0装备属性查看:")
	s.SendUIText(ui.ForgeBtnAppraise, "0确认鉴定")

	slotSpec := fmt.Sprintf("$%d@%d@0_@0请点击选择要鉴定的装备@%d@0", ui.ForgeFuseEmptySlotIconID, ui.ForgeFuseBagActionCode, ui.ForgeFuseBagActionCode)
	silverText := "0消耗银两: —"
	qualityText := "0装备品质: —"
	statusText := "0鉴定状态: —"
	previewSpec := fmt.Sprintf("$%d@%d@0_@0—@%d@0", ui.ForgeFuseEmptySlotIconID, ui.ForgeFuseDirectActionCode, ui.ForgeFuseDirectActionCode)

	if selected != nil {
		selected.SyncMetaFromTemplate()
		cProto := config.ClientPrototypeID(selected.TemplateID, selected.Quality)
		colorDigit := forgeTitleColorDigit(selected.Quality)
		itemName := formatForgeUpgradeItemName(selected)
		slotSpec = fmt.Sprintf("#%d@0@%d@%d_@%d%s@%d@%d", uint32(cProto), ui.ForgeFuseBagActionCode, selected.InstanceID, colorDigit, itemName, ui.ForgeFuseBagActionCode, selected.InstanceID)
		previewSpec = fmt.Sprintf("#%d@0@%d@%d_@%d%s@%d@%d", uint32(cProto), ui.ForgeFuseDirectActionCode, selected.InstanceID, colorDigit, itemName, ui.ForgeFuseDirectActionCode, selected.InstanceID)

		qName := config.QualityTierName(selected.Quality)
		qualityText = fmt.Sprintf("%d装备品质: %s", colorDigit, qName)

		if !selected.IsIdentified {
			silverText = fmt.Sprintf("0消耗银两: %d", forgeAppraiseCost(selected))
			statusText = "2鉴定状态: 未鉴定"
		} else {
			silverText = "3已完成鉴定"
			if len(selected.Qualifications) > 0 {
				statusText = fmt.Sprintf("3当前资质: %s", selected.Qualifications[0].TierName)
			} else {
				statusText = "3鉴定状态: 已鉴定"
			}
		}
	}

	s.SendUIText(ui.ForgeUpperSlotTable, slotSpec)
	s.SendUIText(ui.ForgeUpgradeSilverLabel, silverText)
	s.SendUIText(ui.ForgeUpgradeMat1Label, qualityText)
	s.SendUIText(ui.ForgeUpgradeMat2Label, statusText)
	s.SendUIText(ui.ForgeFusePreviewTable, previewSpec)
}

func (e *Env[S]) handleForgeAppraiseUIForm(s S, pkt *protocol.Packet, resourceID, _ int32) {
	if resourceID == ui.ForgeSoftRight || resourceID == ui.SkillSoftRight {
		e.closeForgePage(s)
		return
	}

	switch resourceID {
	case ui.ForgeUpperSlotTable:
		e.handleForgeSingleSlotPick(s, pkt, false)
	case ui.ForgeFusePreviewTable:
		s.ClearSilverFallbackConfirm()
		targetID := s.PanelState().ForgeUI.targetID
		if targetID <= 0 {
			s.SendNotice("请先选择要鉴定的装备")
			return
		}
		item, _, ok := s.Player().FindBagItem(targetID)
		if !ok || item == nil {
			s.PanelState().ForgeUI.targetID = 0
			e.refreshForgeAppraiseInPlace(s)
			return
		}
		e.sendForgeItemDetail(s, item)
	case ui.ForgeBtnAppraise, ui.ForgeSoftLeft:
		e.forgeAppraiseItem(s, s.PanelState().ForgeUI.targetID)
	default:
		e.refreshForgeAppraiseInPlace(s)
	}
}

func (e *Env[S]) handleForgeSingleSlotPick(s S, pkt *protocol.Packet, isLevelUp bool) {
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
		selected, _, ok := s.Player().FindBagItem(pickedID)
		if !ok || selected == nil {
			return
		}
		if actionCode == 2 {
			s.ClearSilverFallbackConfirm()
			e.sendForgeItemDetail(s, selected)
			return
		}
		if selected.Type != player.ItemTypeEquip && selected.Slot == player.EquipSlotNone {
			s.SendNotice("只能放入装备")
			return
		}
		selected.SyncMetaFromTemplate()
		if selected.IsFabao() {
			switch s.PanelState().ForgeUI.subView {
			case forgeSubViewAppraise:
				s.SendNotice("法宝无法进行装备鉴定")
			case forgeSubViewDowngrade:
				s.SendNotice("法宝不支持装备降级")
			case forgeSubViewLevelUp:
				s.SendNotice("法宝无法在此升级，请前往法宝大师处进行法宝升级")
			default:
				s.SendNotice("法宝无法在此提品，请前往法宝大师处进行法宝升品")
			}
			return
		}
		if selected.IsCostume() {
			if s.PanelState().ForgeUI.subView == forgeSubViewAppraise {
				s.SendNotice("套装时装无法进行装备鉴定")
			} else {
				s.SendNotice("套装时装无需进行该操作")
			}
			return
		}
		if s.PanelState().ForgeUI.subView == forgeSubViewAppraise && !selected.CanAppraise() {
			if selected.IsWing() {
				s.SendNotice("羽翼类装备无法鉴定")
			} else {
				s.SendNotice("该装备无法鉴定")
			}
			return
		}
		if s.PanelState().ForgeUI.subView != forgeSubViewAppraise && selected.HasSpecialEffect(config.EquipEffectWuJiBie) {
			switch s.PanelState().ForgeUI.subView {
			case forgeSubViewDowngrade:
				s.SendNotice("无级别装备不可降级")
			case forgeSubViewLevelUp:
				s.SendNotice("无级别装备不可升级")
			default:
				s.SendNotice("无级别装备不可提升品质")
			}
			return
		}
		s.ClearSilverFallbackConfirm()
		s.PanelState().ForgeUI.targetID = selected.InstanceID
		s.SendUIFormClose(ui.ForgeFuseNativeBagFormID)
		e.refreshActiveForgeViewInPlace(s)
		return
	}

	e.refreshActiveForgeViewInPlace(s)
}
