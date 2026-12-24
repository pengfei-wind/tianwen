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
	forgeDialogNone int8 = 0
	forgeDialogMain int8 = 1

	forgeSubViewUpgrade int8 = 0
	forgeSubViewFuse    int8 = 1

	forgeBagGridCols = ui.BagGridCols
)

// OpenForgeMenu 打开天工铸造师 Form 6 功能选择菜单（装备升级 / 装备融合）
func (e *Env[S]) OpenForgeMenu(s S, npcID int32) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	s.ClearAllPendingNPCDialogs()

	s.PanelState().ForgeUI.pendingDialog = forgeDialogMain
	if npcID > 0 {
		s.PanelState().ForgeUI.npcID = npcID
	} else {
		s.PanelState().ForgeUI.npcID = 70038
	}

	s.SendTaskDialog(0, 0, 1, "炉火纯青淬百炼，凡铁亦能化仙兵！少侠今日需要办理哪项铸造业务？")
	s.SendTaskDialog(0, 1, 2, "装备升级")
	s.SendTaskDialog(0, 2, 2, "装备融合")
	s.SendTaskDialog(0, 3, 2, "装备追加")
	s.SendTaskDialog(0, 4, 2, "再见。")
	s.SendTaskDialog(0, 0, 100, "")
}

func (e *Env[S]) handleForgeDialog(s S, idxTask int8) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	npcID := s.PanelState().ForgeUI.npcID
	s.PanelState().ForgeUI.pendingDialog = forgeDialogNone
	npcDef, _ := npc.GetNPC(npcID)
	switch idxTask {
	case 1:
		e.OpenForgeWorkshop(s, npcDef)
	case 2:
		e.OpenForgeFuseWorkshop(s, npcDef)
	case 3:
		e.OpenEquipAppendPanel(s, npcID)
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
		s.PanelState().ForgeUI.npcID = 70038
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

func (e *Env[S]) forgeUpgradeQuality(s S, instanceID int64) {
	if instanceID <= 0 {
		s.SendNotice("请先选择背包装备")
		e.refreshForgeStateInPlace(s)
		return
	}
	if _, _, inEquip := s.Player().FindEquippedItem(instanceID); inEquip {
		s.SendNotice("仅限背包中的装备可提升品质，请先卸下")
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
		s.SendNotice("法宝无法在此提品，请前往法宝大师处进行法宝升品")
		e.refreshForgeStateInPlace(s)
		return
	}
	if item.HasSpecialEffect(config.EquipEffectWuJiBie) {
		s.SendNotice("无级别装备不可提升品质")
		e.refreshForgeStateInPlace(s)
		return
	}
	if item.Quality >= config.QualityImmortal {
		s.SendNotice(fmt.Sprintf("%s 已达仙品最高品质", item.Name))
		e.refreshForgeStateInPlace(s)
		return
	}

	cost := forgeQualityCost(item)
	actionKey := fmt.Sprintf("forge:quality:%d:%d", instanceID, item.Quality)
	usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("提升 %s 品质", item.Name))
	if !coinOK {
		e.refreshForgeStateInPlace(s)
		return
	}

	upgraded, _, newQ, err := s.Player().UpgradeItemQuality(instanceID)
	if err != nil {
		s.Player().RefundCoins(usedReserve, usedSilver)
		s.SendNotice(err.Error())
		e.refreshForgeStateInPlace(s)
		return
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("%s 品质提升为 %s（%s）", upgraded.Name, config.QualityTierName(newQ), economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
	e.refreshForgeStateInPlace(s)
}

func (e *Env[S]) forgeUpgradeLevelTier(s S, instanceID int64) {
	if instanceID <= 0 {
		s.SendNotice("请先选择背包装备")
		e.refreshForgeStateInPlace(s)
		return
	}
	if _, _, inEquip := s.Player().FindEquippedItem(instanceID); inEquip {
		s.SendNotice("仅限背包中的装备可升级，请先卸下")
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
		s.SendNotice("法宝无法在此升级，请前往法宝大师处进行法宝升级")
		e.refreshForgeStateInPlace(s)
		return
	}
	if item.HasSpecialEffect(config.EquipEffectWuJiBie) {
		s.SendNotice("无级别装备不可升级")
		e.refreshForgeStateInPlace(s)
		return
	}
	tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID)
	if !hasTpl || tpl == nil {
		s.SendNotice(fmt.Sprintf("%s 暂不支持升级", item.Name))
		e.refreshForgeStateInPlace(s)
		return
	}

	if item.Slot == player.EquipSlotWing || config.IsWingTemplate(tpl) {
		curLayer := config.NormalizeWingLayer(item.WingLayer)
		if curLayer < config.WingMaxLayer {
			cost := config.WingLayerUpgradeCost(tpl.RequiredLevel, curLayer)
			actionKey := fmt.Sprintf("forge:enhance_wing_layer:%d:%d", instanceID, curLayer)
			usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("升级至 %s", config.WingRealmLayerText(tpl.RequiredLevel, curLayer+1)))
			if !coinOK {
				e.refreshForgeStateInPlace(s)
				return
			}
			upgraded, oldName, newReqLvl, err := s.Player().UpgradeItemLevelTier(instanceID)
			if err != nil {
				s.Player().RefundCoins(usedReserve, usedSilver)
				s.SendNotice(err.Error())
				e.refreshForgeStateInPlace(s)
				return
			}
			s.SyncWealth()
			s.SyncVitals()
			_ = s.SavePlayer()
			s.SendNotice(fmt.Sprintf("升级成功！%s 升至 %d级 %s(%s)（%s）", oldName, newReqLvl, upgraded.Name, config.WingRealmLayerText(newReqLvl, upgraded.WingLayer), economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
			e.refreshForgeStateInPlace(s)
			return
		}
		nextTpl, hasNext := config.FindNextLevelTemplate(tpl, s.Player().SectCode)
		if !hasNext || nextTpl == nil {
			s.SendNotice(fmt.Sprintf("%s 已是最高等级装备", item.Name))
			e.refreshForgeStateInPlace(s)
			return
		}
		cost := forgeLevelTierCost(nextTpl)
		actionKey := fmt.Sprintf("forge:enhance_wing_tier:%d:%d", instanceID, nextTpl.TemplateID)
		usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("突破至 %d级 %s", nextTpl.RequiredLevel, nextTpl.Name))
		if !coinOK {
			e.refreshForgeStateInPlace(s)
			return
		}
		upgraded, oldName, newReqLvl, err := s.Player().UpgradeItemLevelTier(instanceID)
		if err != nil {
			s.Player().RefundCoins(usedReserve, usedSilver)
			s.SendNotice(err.Error())
			e.refreshForgeStateInPlace(s)
			return
		}
		s.SyncWealth()
		s.SyncVitals()
		_ = s.SavePlayer()
		s.SendNotice(fmt.Sprintf("升级成功！%s 突破至 %d级 %s(%s)（%s）", oldName, newReqLvl, upgraded.Name, config.WingRealmLayerText(newReqLvl, upgraded.WingLayer), economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
		e.refreshForgeStateInPlace(s)
		return
	}

	nextTpl, hasNext := config.FindNextLevelTemplate(tpl, s.Player().SectCode)
	if !hasNext || nextTpl == nil {
		s.SendNotice(fmt.Sprintf("%s 已是最高等级装备", item.Name))
		e.refreshForgeStateInPlace(s)
		return
	}

	cost := forgeLevelTierCost(nextTpl)
	actionKey := fmt.Sprintf("forge:enhance:%d:%d", instanceID, nextTpl.TemplateID)
	usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("升级至 %d级 %s", nextTpl.RequiredLevel, nextTpl.Name))
	if !coinOK {
		e.refreshForgeStateInPlace(s)
		return
	}

	upgraded, oldName, newReqLvl, err := s.Player().UpgradeItemLevelTier(instanceID)
	if err != nil {
		s.Player().RefundCoins(usedReserve, usedSilver)
		s.SendNotice(err.Error())
		e.refreshForgeStateInPlace(s)
		return
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("升级成功！%s 升至 %d级 %s（%s）", oldName, newReqLvl, upgraded.Name, economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
	e.refreshForgeStateInPlace(s)
}

func (e *Env[S]) forgeDowngradeLevelTier(s S, instanceID int64) {
	if instanceID <= 0 {
		s.SendNotice("请先选择背包装备")
		e.refreshForgeStateInPlace(s)
		return
	}
	if _, _, inEquip := s.Player().FindEquippedItem(instanceID); inEquip {
		s.SendNotice("仅限背包中的装备可降级，请先卸下")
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
		s.SendNotice("法宝不支持装备降级")
		e.refreshForgeStateInPlace(s)
		return
	}
	if item.HasSpecialEffect(config.EquipEffectWuJiBie) {
		s.SendNotice("无级别装备不可降级")
		e.refreshForgeStateInPlace(s)
		return
	}
	tpl, hasTpl := config.GetEquipmentTemplate(item.TemplateID)
	if !hasTpl || tpl == nil {
		s.SendNotice(fmt.Sprintf("%s 暂不支持降级", item.Name))
		e.refreshForgeStateInPlace(s)
		return
	}

	if item.Slot == player.EquipSlotWing || config.IsWingTemplate(tpl) {
		curLayer := config.NormalizeWingLayer(item.WingLayer)
		if curLayer > config.WingMinLayer {
			cost := config.WingLayerUpgradeCost(tpl.RequiredLevel, curLayer-1)
			actionKey := fmt.Sprintf("forge:downgrade_wing_layer:%d:%d", instanceID, curLayer)
			usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("降级至 %s", config.WingRealmLayerText(tpl.RequiredLevel, curLayer-1)))
			if !coinOK {
				e.refreshForgeStateInPlace(s)
				return
			}
			downgraded, oldName, newReqLvl, err := s.Player().DowngradeItemLevelTier(instanceID)
			if err != nil {
				s.Player().RefundCoins(usedReserve, usedSilver)
				s.SendNotice(err.Error())
				e.refreshForgeStateInPlace(s)
				return
			}
			s.SyncWealth()
			s.SyncVitals()
			_ = s.SavePlayer()
			s.SendNotice(fmt.Sprintf("降级成功！%s 降至 %d级 %s(%s)（%s）", oldName, newReqLvl, downgraded.Name, config.WingRealmLayerText(newReqLvl, downgraded.WingLayer), economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
			e.refreshForgeStateInPlace(s)
			return
		}
		prevTpl, hasPrev := config.FindPrevLevelTemplate(tpl, s.Player().SectCode)
		if !hasPrev || prevTpl == nil {
			s.SendNotice(fmt.Sprintf("%s 已是最低境界装备", item.Name))
			e.refreshForgeStateInPlace(s)
			return
		}
		cost := forgeLevelTierCost(prevTpl)
		actionKey := fmt.Sprintf("forge:downgrade_wing_tier:%d:%d", instanceID, prevTpl.TemplateID)
		usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("降级至 %d级 %s", prevTpl.RequiredLevel, prevTpl.Name))
		if !coinOK {
			e.refreshForgeStateInPlace(s)
			return
		}
		downgraded, oldName, newReqLvl, err := s.Player().DowngradeItemLevelTier(instanceID)
		if err != nil {
			s.Player().RefundCoins(usedReserve, usedSilver)
			s.SendNotice(err.Error())
			e.refreshForgeStateInPlace(s)
			return
		}
		s.SyncWealth()
		s.SyncVitals()
		_ = s.SavePlayer()
		s.SendNotice(fmt.Sprintf("降级成功！%s 降至 %d级 %s(%s)（%s）", oldName, newReqLvl, downgraded.Name, config.WingRealmLayerText(newReqLvl, downgraded.WingLayer), economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
		e.refreshForgeStateInPlace(s)
		return
	}

	prevTpl, hasPrev := config.FindPrevLevelTemplate(tpl, s.Player().SectCode)
	if !hasPrev || prevTpl == nil {
		s.SendNotice(fmt.Sprintf("%s 已是最低等级装备", item.Name))
		e.refreshForgeStateInPlace(s)
		return
	}

	cost := forgeLevelTierCost(prevTpl)
	actionKey := fmt.Sprintf("forge:downgrade:%d:%d", instanceID, prevTpl.TemplateID)
	usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("降级至 %d级 %s", prevTpl.RequiredLevel, prevTpl.Name))
	if !coinOK {
		e.refreshForgeStateInPlace(s)
		return
	}

	downgraded, oldName, newReqLvl, err := s.Player().DowngradeItemLevelTier(instanceID)
	if err != nil {
		s.Player().RefundCoins(usedReserve, usedSilver)
		s.SendNotice(err.Error())
		e.refreshForgeStateInPlace(s)
		return
	}

	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("降级成功！%s 降至 %d级 %s（%s）", oldName, newReqLvl, downgraded.Name, economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
	e.refreshForgeStateInPlace(s)
}

func (e *Env[S]) forgeAppraiseItem(s S, instanceID int64) {
	if instanceID <= 0 {
		s.SendNotice("请先选择背包装备")
		e.refreshForgeStateInPlace(s)
		return
	}
	if _, _, inEquip := s.Player().FindEquippedItem(instanceID); inEquip {
		s.SendNotice("仅限背包中的装备可鉴定，请先卸下")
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
	if !item.CanAppraise() {
		s.SendNotice("羽翼类装备无法鉴定")
		e.refreshForgeStateInPlace(s)
		return
	}
	if item.IsIdentified {
		s.SendNotice(fmt.Sprintf("【%s】已经鉴定过，无法重复鉴定", item.Name))
		e.refreshForgeStateInPlace(s)
		return
	}
	cost := forgeAppraiseCost(item)
	actionKey := fmt.Sprintf("forge:appraise:%d:0", instanceID)
	usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("鉴定 %s", item.Name))
	if !coinOK {
		e.refreshForgeStateInPlace(s)
		return
	}

	appraised, quals, err := s.Player().AppraiseBagItem(instanceID)
	if err != nil {
		s.Player().RefundCoins(usedReserve, usedSilver)
		s.SendNotice(err.Error())
		e.refreshForgeStateInPlace(s)
		return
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
	e.refreshForgeStateInPlace(s)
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
	s.PanelState().ForgeUI.subView = forgeSubViewFuse
	if npcDef != nil && npcDef.ID > 0 {
		s.PanelState().ForgeUI.npcID = npcDef.ID
	} else {
		s.PanelState().ForgeUI.npcID = 70038
	}

	uiBytes := ui.BuildForgeFuseUI(forgeBagRowCount(s.Player()))
	s.SendUIFormOpen(ui.ForgeFormID, "188.ui", uiBytes, ui.ForgeFuseSlotPopupMenuSpec, ui.ForgeFuseBagPopupMenuSpec, ui.ForgeFuseSlotPopupMenuSpec)
	_ = s.SendPacket(ui.ForgeFusePlainFlagsPacket())
	e.refreshForgeFuseInPlace(s)
	return true
}

func forgeFuseCost(mainItem *player.Item) int64 {
	req := int64(1)
	if mainItem != nil && mainItem.RequiredLevel > 0 {
		req = int64(mainItem.RequiredLevel)
	}
	return req*1000 + 10000
}

func formatItemBonusSummary(item *player.Item) string {
	if item == nil {
		return ""
	}
	bp := item.GetTotalBonusPoints()
	lines := config.EquipmentBonusPoints{
		Strength:  bp.Strength,
		Defense:   bp.Defense,
		Vitality:  bp.Vitality,
		Intellect: bp.Intellect,
		Agility:   bp.Agility,
	}.FormatDetailLines()
	return strings.Join(lines, " ")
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

	s.SendUIText(ui.ForgeFormBase, "装备融合_@融合_@返回")
	s.SendUIText(ui.ForgeFuseMainLabel, "3主装备(保留)")
	s.SendUIText(ui.ForgeFuseSacLabel, "2被融合(消耗)")

	mainSpec := "&"
	if mainItem != nil {
		mainItem.SyncMetaFromTemplate()
		cProto := config.ClientPrototypeID(mainItem.TemplateID, mainItem.Quality)
		mainSpec = fmt.Sprintf("#%d@0@0@%d", uint32(cProto), mainItem.InstanceID)
	}
	sacSpec := "&"
	if sacItem != nil {
		sacItem.SyncMetaFromTemplate()
		cProto := config.ClientPrototypeID(sacItem.TemplateID, sacItem.Quality)
		sacSpec = fmt.Sprintf("#%d@0@2@%d", uint32(cProto), sacItem.InstanceID)
	}

	s.SendUIText(ui.ForgeUpperSlotTable, mainSpec)
	s.SendUIText(ui.ForgeGemSlotTable, sacSpec)

	silverText := fmt.Sprintf("9储备:%d  银两:%d", s.Player().GetReserveCoins(), s.Player().GetSilver())
	if mainItem != nil {
		silverText = fmt.Sprintf("9费用:%d  储备:%d", forgeFuseCost(mainItem), s.Player().GetReserveCoins())
	}
	s.SendUIText(ui.ForgeSilverLabel, silverText)

	statusText := "9请放入主装备与被融合装备"
	switch {
	case mainItem != nil && sacItem != nil:
		bonusStr := formatItemBonusSummary(sacItem)
		if bonusStr == "" {
			statusText = fmt.Sprintf("2主:%s  副:%s(无附加属性)", mainItem.Name, sacItem.Name)
		} else {
			statusText = fmt.Sprintf("3主:%s  附:%s", mainItem.Name, bonusStr)
		}
	case mainItem != nil:
		statusText = fmt.Sprintf("3主:%s  请再放入被融合装备", mainItem.Name)
	case sacItem != nil:
		bonusStr := formatItemBonusSummary(sacItem)
		if bonusStr == "" {
			statusText = fmt.Sprintf("2副:%s(无附加属性)", sacItem.Name)
		} else {
			statusText = fmt.Sprintf("9副:%s(%s) 请放主装", sacItem.Name, bonusStr)
		}
	}
	s.SendUIText(ui.ForgeTitleLabel, statusText)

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

func (e *Env[S]) handleForgeFuseSlotClick(s S, pkt *protocol.Packet, extra int32, isMain bool) {
	itemID := s.PanelState().ForgeUI.sacrificeID
	if isMain {
		itemID = s.PanelState().ForgeUI.targetID
	}
	if itemID <= 0 {
		if isMain {
			s.SendNotice("请先在下方背包选择要融合的主装备")
		} else {
			s.SendNotice("请先在下方背包选择被融合的装备")
		}
		e.refreshForgeFuseInPlace(s)
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}
	if extra != 0 && actionCode == 0 {
		e.refreshForgeFuseInPlace(s)
		return
	}

	switch actionCode {
	case 1:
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
	case 2:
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
	if mainItem.IsWing() || mainItem.IsFabao() || mainItem.Slot == player.EquipSlotTalisman || sacItem.IsWing() || sacItem.IsFabao() || sacItem.Slot == player.EquipSlotTalisman {
		s.SendNotice("羽翼与法宝暂不支持装备融合")
		e.refreshForgeFuseInPlace(s)
		return
	}
	mainItem.SyncMetaFromTemplate()
	sacItem.SyncMetaFromTemplate()
	if mainItem.RequiredLevel != sacItem.RequiredLevel {
		s.SendNotice(fmt.Sprintf("装备融合要求两件装备等级相同（主装备 %d 级，被融合装备 %d 级）", mainItem.RequiredLevel, sacItem.RequiredLevel))
		e.refreshForgeFuseInPlace(s)
		return
	}
	sacBonus := sacItem.GetTotalBonusPoints()
	if sacBonus.Strength <= 0 && sacBonus.Defense <= 0 && sacBonus.Vitality <= 0 && sacBonus.Intellect <= 0 && sacBonus.Agility <= 0 {
		s.SendNotice(fmt.Sprintf("被融合装备【%s】没有附加属性，无法进行融合", sacItem.Name))
		e.refreshForgeFuseInPlace(s)
		return
	}

	cost := forgeFuseCost(mainItem)
	actionKey := fmt.Sprintf("forge:fuse:%d:%d", mainID, sacID)
	usedReserve, usedSilver, coinOK := s.TrySpendCoins(actionKey, cost, fmt.Sprintf("融合装备 %s", mainItem.Name))
	if !coinOK {
		e.refreshForgeFuseInPlace(s)
		return
	}

	fused, sacName, transferred, err := s.Player().FuseEquipmentBonusPoints(mainID, sacID)
	if err != nil {
		s.Player().RefundCoins(usedReserve, usedSilver)
		s.SendNotice(err.Error())
		e.refreshForgeFuseInPlace(s)
		return
	}

	s.PanelState().ForgeUI.sacrificeID = 0
	s.SendInventoryRemove(sacID)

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
	s.SendNotice(fmt.Sprintf("融合成功！已将被融合装备【%s】的附加属性（%s）融合至【%s】（%s）",
		sacName, bonusDesc, fused.Name, economy.FormatCoinSpendDesc(usedReserve, usedSilver)))
	e.refreshForgeFuseInPlace(s)
}
