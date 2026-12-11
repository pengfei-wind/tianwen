package app

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

var _ npc.EquipCraftBridge = (*GameSession)(nil)

// Form 192 装备锻造大师配方列表与材料放入界面控件编号
const (
	EquipCraftFormID   int32 = 192
	EquipCraftFormBase int32 = 192000

	EquipCraftPagePrev int32 = 192003
	EquipCraftPageNext int32 = 192004

	EquipCraftTabBase int32 = 192031

	EquipCraftListTable int32 = 192061

	EquipCraftTargetLabel      int32 = 192071
	EquipCraftMatSlotTable     int32 = 192072
	EquipCraftBtnDoCraft       int32 = 192073
	EquipCraftBtnClearMat      int32 = 192074
	EquipCraftMatStatusLabel   int32 = 192075
	EquipCraftMatBagTable      int32 = 192076
	EquipCraftBtnInspectTarget int32 = 192077
	EquipCraftBtnBackList      int32 = 192078
	EquipCraftTabMainBag       int32 = 192079
	EquipCraftTabMatBag        int32 = 192080

	EquipCraftSoftLeft  int32 = 192097
	EquipCraftSoftRight int32 = 192098

	EquipCraftPageSize  = 7
	EquipCraftTableCols = 1
	EquipCraftRowHeight = int16(24)
	EquipCraftTableX    = int16(12)
	EquipCraftTableW    = int16(216)

	equipCraftDialogNone int8 = 0
	equipCraftDialogMain int8 = 1
	equipCraftDialogHelp int8 = 2

	equipCraftSubViewList  int8 = 0
	equipCraftSubViewForge int8 = 1

	equipCraftBagTabMaterial int8 = 0
	equipCraftBagTabMain     int8 = 1

	equipCraftEmptySlotIconID int32 = 5610000

	equipCraftRowPopupMenuSpec     = "锻造@1_查看属性@2"
	equipCraftMatSlotPopupMenuSpec = "查看@1_取下@2"
	equipCraftMatBagPopupMenuSpec  = "放入@1_查看@2"
	equipCraftMainBagPopupMenuSpec = "查看@1"
	equipCraftTableSelectFlag      = 256 | 4
	equipCraftTableMaskFlag        = 8 | 1
)

func equipCraftRel(id int32) int8 {
	return int8(id - EquipCraftFormBase)
}

func isEquipCraftFormResource(resourceID int32) bool {
	return resourceID == EquipCraftFormID || (resourceID >= EquipCraftFormBase && resourceID < EquipCraftFormBase+1000)
}

// CountBronzeByTier 统计材料背包中指定等阶（1~6）青铜的总数量（含绑定与非绑定）
func (p *Player) CountBronzeByTier(tier int8) int32 {
	if p == nil {
		return 0
	}
	bronzeTpl, ok := config.GetBronzeTemplateByTier(tier)
	if !ok || bronzeTpl == nil {
		return 0
	}
	return p.CountSynthMaterials(bronzeTpl.TemplateID, true, false) +
		p.CountSynthMaterials(bronzeTpl.TemplateID, true, true)
}

// FindMaterialBagItem 按实例 ID 在材料背包中查找材料物品
func (p *Player) FindMaterialBagItem(instanceID int64) (*Item, int16, bool) {
	if p == nil || p.MaterialBag == nil || instanceID <= 0 {
		return nil, 0, false
	}
	p.MaterialBag.mu.RLock()
	defer p.MaterialBag.mu.RUnlock()
	for slot, it := range p.MaterialBag.Slots {
		if it != nil && (it.InstanceID == instanceID || int32(it.InstanceID) == int32(instanceID)) {
			return it, slot, true
		}
	}
	return nil, 0, false
}

// FindFirstBronzeStackByTier 返回材料背包中指定等阶青铜的首个堆叠实例
func (p *Player) FindFirstBronzeStackByTier(tier int8) (*Item, bool) {
	if p == nil || p.MaterialBag == nil {
		return nil, false
	}
	bronzeTpl, ok := config.GetBronzeTemplateByTier(tier)
	if !ok || bronzeTpl == nil {
		return nil, false
	}
	p.MaterialBag.mu.RLock()
	defer p.MaterialBag.mu.RUnlock()

	var bestSlot int16
	var bestItem *Item
	for slot, it := range p.MaterialBag.Slots {
		if it == nil || it.Count <= 0 || it.TemplateID != bronzeTpl.TemplateID {
			continue
		}
		if bestItem == nil || (!it.IsBind && bestItem.IsBind) || (it.IsBind == bestItem.IsBind && slot < bestSlot) {
			bestSlot = slot
			bestItem = it
		}
	}
	return bestItem, bestItem != nil
}

// ConsumeBronzeByTier 从材料背包扣减指定等阶青铜，优先消耗非绑定青铜再消耗绑定青铜
func (p *Player) ConsumeBronzeByTier(tier int8, count int32) (removedIDs []int64, updated []ConsumableSlotSync, usedBind bool, err error) {
	if p == nil {
		return nil, nil, false, fmt.Errorf("角色尚未就绪")
	}
	if count <= 0 {
		return nil, nil, false, fmt.Errorf("青铜消耗数量必须大于 0")
	}
	bronzeTpl, ok := config.GetBronzeTemplateByTier(tier)
	if !ok || bronzeTpl == nil {
		return nil, nil, false, fmt.Errorf("无效的青铜等阶：%d", tier)
	}

	matBag := p.EnsureMaterialBag()
	if matBag == nil {
		return nil, nil, false, fmt.Errorf("材料背包尚未就绪")
	}

	matBag.mu.Lock()
	defer matBag.mu.Unlock()

	type slotItem struct {
		slot int16
		item *Item
	}
	var unboundSlots []slotItem
	var boundSlots []slotItem
	var totalAvail int64

	for slot, it := range matBag.Slots {
		if it == nil || it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.Count <= 0 {
			continue
		}
		if it.TemplateID != bronzeTpl.TemplateID {
			continue
		}
		totalAvail += int64(it.Count)
		if it.IsBind {
			boundSlots = append(boundSlots, slotItem{slot: slot, item: it})
		} else {
			unboundSlots = append(unboundSlots, slotItem{slot: slot, item: it})
		}
	}

	if totalAvail < int64(count) {
		return nil, nil, false, fmt.Errorf("锻造材料不足！需要 %d 个%s（当前仅有 %d 个）", count, bronzeTpl.Name, totalAvail)
	}

	sort.Slice(unboundSlots, func(i, j int) bool { return unboundSlots[i].slot < unboundSlots[j].slot })
	sort.Slice(boundSlots, func(i, j int) bool { return boundSlots[i].slot < boundSlots[j].slot })

	ordered := make([]slotItem, 0, len(unboundSlots)+len(boundSlots))
	ordered = append(ordered, unboundSlots...)
	ordered = append(ordered, boundSlots...)

	remain := count
	for _, entry := range ordered {
		if remain <= 0 {
			break
		}
		it := entry.item
		take := it.Count
		if take > remain {
			take = remain
		}
		if it.IsBind {
			usedBind = true
		}
		remain -= take
		if it.Count > take {
			it.Count -= take
			gSlot := MaterialBagGridSlotOffset + entry.slot - 1
			if gSlot < MaterialBagGridSlotOffset {
				gSlot = MaterialBagGridSlotOffset
			}
			updated = append(updated, ConsumableSlotSync{
				Item:     it,
				GridSlot: gSlot,
			})
		} else {
			delete(matBag.Slots, entry.slot)
			removedIDs = append(removedIDs, it.InstanceID)
		}
	}

	return removedIDs, updated, usedBind, nil
}

// CraftEquipmentWithBronze 消耗指定等阶青铜锻造目标装备并放入随身背包
func (p *Player) CraftEquipmentWithBronze(templateID int32, bronzeTier int8) (crafted *Item, bagGridSlot int16, removedMatIDs []int64, updatedMats []ConsumableSlotSync, err error) {
	return p.CraftEquipmentWithBronzeRand(templateID, bronzeTier, nil)
}

// CraftEquipmentWithBronzeRand 使用指定随机源消耗青铜锻造目标装备，生成品质、资质、随机五维与制造者铭刻
func (p *Player) CraftEquipmentWithBronzeRand(templateID int32, bronzeTier int8, r *rand.Rand) (crafted *Item, bagGridSlot int16, removedMatIDs []int64, updatedMats []ConsumableSlotSync, err error) {
	if p == nil || p.Bag == nil {
		return nil, 0, nil, nil, fmt.Errorf("角色背包系统未就绪")
	}
	bronzeTpl, okBronze := config.GetBronzeTemplateByTier(bronzeTier)
	if !okBronze || bronzeTpl == nil {
		return nil, 0, nil, nil, fmt.Errorf("请放入有效的青铜材料")
	}

	tpl, okTpl := config.GetEquipmentTemplate(templateID)
	if !okTpl || tpl == nil || !config.IsCraftableEquipmentTemplate(tpl) {
		return nil, 0, nil, nil, fmt.Errorf("未找到可锻造的装备配方")
	}

	if canFit, _, _, _ := p.CheckBagCapacityForPurchase(tpl.TemplateID, true, 1); !canFit {
		return nil, 0, nil, nil, fmt.Errorf("随身背包已满，请先清理空位后再锻造装备")
	}

	needCount := config.BronzeCostForLevel(tpl.RequiredLevel)
	var usedBind bool
	removedMatIDs, updatedMats, usedBind, err = p.ConsumeBronzeByTier(bronzeTier, needCount)
	if err != nil {
		return nil, 0, nil, nil, err
	}

	quality := config.RollBronzeCraftQualityWithRand(bronzeTier, r)
	bonus := config.RollBronzeCraftBonusPointsWithRand(tpl.RequiredLevel, r)
	guaranteedQual := ""
	if bronzeTier >= config.BronzeMaxTier && tpl.CanAppraise() {
		guaranteedQual = config.QualTierPerfect
	}

	dur := tpl.MaxDurability
	if dur <= 0 {
		dur = 160
	}
	crafted = &Item{
		InstanceID:         NextItemInstanceID(),
		TemplateID:         tpl.TemplateID,
		Name:               tpl.Name,
		Type:               ItemTypeEquip,
		Slot:               EquipSlot(tpl.Slot),
		RequiredLevel:      tpl.RequiredLevel,
		RequiredSect:       config.ParseSectCode(tpl.RequiredSect),
		Quality:            quality,
		Count:              1,
		MaxStack:           1,
		IsBind:             usedBind,
		Durability:         dur,
		MaxDurability:      dur,
		IsIdentified:       false,
		GuaranteedQualTier: guaranteedQual,
		BonusPoints: StatPoints{
			Strength:  bonus.Strength,
			Defense:   bonus.Defense,
			Vitality:  bonus.Vitality,
			Intellect: bonus.Intellect,
			Agility:   bonus.Agility,
		},
		CreatorName: p.Name,
	}
	crafted.applyComputedBaseStats(tpl, quality)
	crafted.CalculateScore()

	bagSlot, addErr := p.AddBagItem(crafted)
	if addErr != nil {
		_, _ = p.AddMaterialStack(bronzeTpl.TemplateID, bronzeTpl.Name, needCount, usedBind)
		return nil, 0, nil, nil, addErr
	}

	bagGridSlot = bagSlot - 1
	if bagGridSlot < 0 {
		bagGridSlot = 0
	}
	return crafted, bagGridSlot, removedMatIDs, updatedMats, nil
}

// OpenEquipCraftMenu 打开装备锻造大师 Form 6 主目录菜单
func (s *GameSession) OpenEquipCraftMenu(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	s.synthUI.pendingDialog = synthDialogNone
	s.synthUI.pendingBatchConsumableID = 0
	s.warehouseUI.reset()
	s.forgeUI.pendingDialog = forgeDialogNone
	s.clearSilverFallbackConfirm()

	s.equipCraftUI.pendingDialog = equipCraftDialogMain
	s.equipCraftUI.npcID = npcID

	s.sendTaskDialogPacket(0, 0, 1, "炉火燃千载，青铜铸神兵！少侠想锻造哪一类装备？")
	s.sendTaskDialogPacket(0, 1, 2, "兵甲锻造（武器/护腕/手套/头盔）")
	s.sendTaskDialogPacket(0, 2, 2, "防具裁制（盔甲/肩甲/腰带/裤子/鞋子）")
	s.sendTaskDialogPacket(0, 3, 2, "饰品工艺（披风/饰品/项链/戒指）")
	s.sendTaskDialogPacket(0, 4, 2, "青铜锻造说明")
	s.sendTaskDialogPacket(0, 5, 2, "再见。")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) openEquipCraftHelpMenu() {
	if s == nil || s.player == nil {
		return
	}
	s.equipCraftUI.pendingDialog = equipCraftDialogHelp

	helpText := "选择装备配方进入锻造界面后，从材料背包放入青铜即可开始锻造。青铜可在材料合成处融合升阶或分解为低阶青铜；使用更高阶青铜更容易锻造出高成色神装。锻造出的装备会铭刻锻造者姓名，并带有随机附加属性，穿戴后生效、卸下后消失。"
	s.sendTaskDialogPacket(0, 0, 1, helpText)
	s.sendTaskDialogPacket(0, 1, 2, "返回上一页")
	s.sendTaskDialogPacket(0, 2, 2, "再见。")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) handleEquipCraftDialog(idxTask int8) {
	if s == nil || s.player == nil {
		return
	}
	state := s.equipCraftUI.pendingDialog
	switch state {
	case equipCraftDialogMain:
		switch idxTask {
		case 1:
			s.equipCraftUI.pendingDialog = equipCraftDialogNone
			s.OpenEquipCraftPanel(0, 0, 0)
		case 2:
			s.equipCraftUI.pendingDialog = equipCraftDialogNone
			s.OpenEquipCraftPanel(1, 0, 0)
		case 3:
			s.equipCraftUI.pendingDialog = equipCraftDialogNone
			s.OpenEquipCraftPanel(2, 0, 0)
		case 4:
			s.openEquipCraftHelpMenu()
		default:
			s.equipCraftUI.pendingDialog = equipCraftDialogNone
		}
	case equipCraftDialogHelp:
		if idxTask == 1 {
			s.OpenEquipCraftMenu(s.equipCraftUI.npcID)
			return
		}
		s.equipCraftUI.pendingDialog = equipCraftDialogNone
	default:
		s.equipCraftUI.pendingDialog = equipCraftDialogNone
	}
}

func normalizeEquipCraftIndices(groupIdx, tabIdx int) (int, int, config.CraftCategoryGroup) {
	if len(config.CraftCategoryGroups) == 0 {
		return 0, 0, config.CraftCategoryGroup{}
	}
	if groupIdx < 0 || groupIdx >= len(config.CraftCategoryGroups) {
		groupIdx = 0
	}
	group := config.CraftCategoryGroups[groupIdx]
	if tabIdx < 0 || tabIdx >= len(group.Tabs) {
		tabIdx = 0
	}
	return groupIdx, tabIdx, group
}

func (s *GameSession) currentEquipCraftRecipes() ([]*config.EquipmentTemplate, config.CraftCategoryGroup) {
	groupIdx, tabIdx, group := normalizeEquipCraftIndices(s.equipCraftUI.groupIdx, s.equipCraftUI.tabIdx)
	s.equipCraftUI.groupIdx = groupIdx
	s.equipCraftUI.tabIdx = tabIdx
	if len(group.Tabs) == 0 {
		return nil, group
	}
	slot := group.Tabs[tabIdx].Slot
	sect := int8(0)
	if s.player != nil {
		sect = s.player.effectiveSectCode()
	}
	return config.GetCraftRecipesForSlot(slot, sect), group
}

// OpenEquipCraftPanel 打开装备锻造配方列表界面（Form 192）
func (s *GameSession) OpenEquipCraftPanel(groupIdx, tabIdx, page int) {
	if s == nil || s.player == nil {
		return
	}

	keepNPC := s.equipCraftUI.npcID
	s.closeMutuallyExclusivePanels()
	s.equipCraftUI.reset()
	s.equipCraftUI.pageOpen = true
	s.equipCraftUI.subView = equipCraftSubViewList
	if keepNPC > 0 {
		s.equipCraftUI.npcID = keepNPC
	} else {
		s.equipCraftUI.npcID = npc.EquipCraftNPCID
	}

	gIdx, tIdx, _ := normalizeEquipCraftIndices(groupIdx, tabIdx)
	s.equipCraftUI.groupIdx = gIdx
	s.equipCraftUI.tabIdx = tIdx
	s.equipCraftUI.page = page

	s.renderEquipCraftListForm()
}

func (s *GameSession) renderEquipCraftListForm() {
	if s == nil || s.player == nil {
		return
	}
	s.equipCraftUI.subView = equipCraftSubViewList
	s.equipCraftUI.targetTemplateID = 0
	s.equipCraftUI.matItemID = 0

	recipes, group := s.currentEquipCraftRecipes()
	totalPages := 1
	if len(recipes) > 0 {
		totalPages = (len(recipes) + EquipCraftPageSize - 1) / EquipCraftPageSize
	}
	if s.equipCraftUI.page < 0 {
		s.equipCraftUI.page = 0
	}
	if s.equipCraftUI.page >= totalPages {
		s.equipCraftUI.page = totalPages - 1
	}

	start := s.equipCraftUI.page * EquipCraftPageSize
	end := start + EquipCraftPageSize
	if end > len(recipes) {
		end = len(recipes)
	}
	var pageRows []*config.EquipmentTemplate
	if start >= 0 && start < end {
		pageRows = recipes[start:end]
	}

	if len(pageRows) > 0 {
		matched := false
		for _, r := range pageRows {
			if r.TemplateID == s.equipCraftUI.selectedTemplateID {
				matched = true
				break
			}
		}
		if !matched {
			s.equipCraftUI.selectedTemplateID = pageRows[0].TemplateID
		}
	} else {
		s.equipCraftUI.selectedTemplateID = 0
	}

	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(EquipCraftFormID)
	_ = s.SendPacket(closeOld)

	uiBytes := BuildEquipCraftUI(group, s.equipCraftUI.tabIdx, len(pageRows))
	zipBytes := ZipStoredBytes("192.ui", uiBytes)

	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(EquipCraftFormID)
	openPkt.AddByte(1)
	openPkt.AddString(equipCraftRowPopupMenuSpec)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(equipCraftListFlagsPacket(len(pageRows) > 0))
	s.refreshEquipCraftListText(pageRows, totalPages)
}

// BuildEquipCraftUI 构建 Form 192 配方列表界面布局（仅部位页签与绿色配方名列表）
func BuildEquipCraftUI(group config.CraftCategoryGroup, activeTab int, rowCount int) []byte {
	body := new(bytes.Buffer)
	var widgetCount byte

	tabCount := len(group.Tabs)
	const (
		tabsPerRow = 4
		tabW       = int16(52)
		tabH       = int16(24)
		tabGapX    = int16(4)
		tabGapY    = int16(4)
		tabStartX  = int16(10)
		tabStartY  = int16(26)
	)
	tabRows := (tabCount + tabsPerRow - 1) / tabsPerRow
	if tabRows < 1 {
		tabRows = 1
	}

	listDown := uiNoNeighbor
	if rowCount > 0 {
		listDown = equipCraftRel(EquipCraftListTable)
	}

	for i, tab := range group.Tabs {
		tabID := EquipCraftTabBase + int32(i)
		row := i / tabsPerRow
		col := i % tabsPerRow

		upNB := uiNoNeighbor
		if row > 0 {
			upNB = equipCraftRel(EquipCraftTabBase + int32(i-tabsPerRow))
		}
		downNB := listDown
		if i+tabsPerRow < tabCount {
			downNB = equipCraftRel(EquipCraftTabBase + int32(i+tabsPerRow))
		}
		leftNB := uiNoNeighbor
		if col > 0 {
			leftNB = equipCraftRel(tabID - 1)
		}
		rightNB := uiNoNeighbor
		if col+1 < tabsPerRow && i+1 < tabCount {
			rightNB = equipCraftRel(tabID + 1)
		}

		x := tabStartX + int16(col)*(tabW+tabGapX)
		y := tabStartY + int16(row)*(tabH+tabGapY)
		writeUILabel(body, tabID, upNB, downNB, leftNB, rightNB, x, y, tabW, tabH, uiFlagButton, tab.Label)
		widgetCount++
	}

	activeTabRel := uiNoNeighbor
	if tabCount > 0 {
		if activeTab < 0 || activeTab >= tabCount {
			activeTab = 0
		}
		activeTabRel = equipCraftRel(EquipCraftTabBase + int32(activeTab))
	}

	listY := tabStartY + int16(tabRows)*(tabH+tabGapY) + 6
	focus := activeTabRel
	if rowCount > 0 {
		rowHeights := make([]int8, rowCount)
		for i := range rowHeights {
			rowHeights[i] = int8(EquipCraftRowHeight)
		}
		writeUITable(body, EquipCraftListTable, activeTabRel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, EquipCraftTableX, listY, EquipCraftTableW, int16(rowCount)*EquipCraftRowHeight, []int16{EquipCraftTableW}, rowHeights, uiFlagButton)
		widgetCount++
		focus = equipCraftRel(EquipCraftListTable)
	}

	writeUILabel(body, EquipCraftSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, EquipCraftSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	writeUIFormHeader(out, EquipCraftFormBase, 1, SkillFormWidth, SkillFormHeight, focus, equipCraftRel(EquipCraftSoftLeft), equipCraftRel(EquipCraftSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

func equipCraftListFlagsPacket(hasTable bool) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(EquipCraftFormID)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	if hasTable {
		pkt.AddByte(2)
		pkt.AddInt(EquipCraftListTable)
		pkt.AddInt(equipCraftTableSelectFlag)
		pkt.AddInt(1)
		pkt.AddInt(EquipCraftListTable)
		pkt.AddInt(equipCraftTableMaskFlag)
		pkt.AddInt(0)
	} else {
		pkt.AddByte(0)
	}
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

func (s *GameSession) refreshEquipCraftListText(pageRows []*config.EquipmentTemplate, totalPages int) {
	if s.player == nil {
		return
	}
	s.sendEquipCraftText(EquipCraftFormBase, fmt.Sprintf("配方列表_@操作_@返回_@%d/%d", s.equipCraftUI.page+1, totalPages))

	if len(pageRows) > 0 {
		cells := make([]string, 0, len(pageRows))
		for _, tpl := range pageRows {
			label := fmt.Sprintf("%s(%d级)", tpl.Name, tpl.RequiredLevel)
			cells = append(cells, fmt.Sprintf("3%s@0@%d", label, tpl.TemplateID))
		}
		s.sendEquipCraftText(EquipCraftListTable, strings.Join(cells, "_@"))
	}
}

func equipCraftMaterialBagRowCount(p *Player) int {
	capSlots := int(DefaultMaterialCapacity)
	if p != nil {
		matBag := p.EnsureMaterialBag()
		if matBag != nil && matBag.Capacity > 0 {
			capSlots = int(matBag.Capacity)
		}
	}
	rows := (capSlots + int(BagSlotsPerRow) - 1) / int(BagSlotsPerRow)
	if rows < 3 {
		rows = 3
	}
	maxRows := int(DefaultMaterialRows) + int(MaxMaterialExpandCount)
	if rows > maxRows {
		rows = maxRows
	}
	return rows
}

func (s *GameSession) buildEquipCraftMaterialBagCells() []*Item {
	totalSlots := equipCraftMaterialBagRowCount(s.player) * int(BagSlotsPerRow)
	grid := make([]*Item, totalSlots)
	if s.player == nil {
		return grid
	}
	matBag := s.player.EnsureMaterialBag()
	if matBag == nil {
		return grid
	}

	type overflowEntry struct {
		slot int16
		item *Item
	}
	var overflow []overflowEntry

	matBag.mu.RLock()
	for slotIdx, it := range matBag.Slots {
		if it == nil || it.Count <= 0 {
			continue
		}
		if slotIdx >= 1 && int(slotIdx) <= totalSlots {
			grid[slotIdx-1] = it
		} else {
			overflow = append(overflow, overflowEntry{slot: slotIdx, item: it})
		}
	}
	matBag.mu.RUnlock()

	if len(overflow) > 0 {
		sort.Slice(overflow, func(i, j int) bool { return overflow[i].slot < overflow[j].slot })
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

// openEquipCraftForgeView 打开目标装备的材料放入锻造子界面
func (s *GameSession) openEquipCraftForgeView(templateID int32) {
	if s == nil || s.player == nil {
		return
	}
	tpl, ok := config.GetEquipmentTemplate(templateID)
	if !ok || tpl == nil || !config.IsCraftableEquipmentTemplate(tpl) {
		s.sendEquipCraftNotice("未找到可锻造的装备配方")
		return
	}

	s.equipCraftUI.pageOpen = true
	s.equipCraftUI.subView = equipCraftSubViewForge
	s.equipCraftUI.bagTab = equipCraftBagTabMaterial
	s.equipCraftUI.targetTemplateID = tpl.TemplateID
	s.equipCraftUI.matItemID = 0

	s.renderEquipCraftForgeForm()
}

func (s *GameSession) currentEquipCraftForgeGridRows() int {
	if s.equipCraftUI.bagTab == equipCraftBagTabMain {
		return forgeBagRowCount(s.player)
	}
	return equipCraftMaterialBagRowCount(s.player)
}

func (s *GameSession) renderEquipCraftForgeForm() {
	if s == nil || s.player == nil {
		return
	}
	closeOld := protocol.NewPacket(protocol.OpUIForm)
	closeOld.AddShort(5)
	closeOld.AddInt(EquipCraftFormID)
	_ = s.SendPacket(closeOld)

	uiBytes := BuildEquipCraftForgeUI(s.currentEquipCraftForgeGridRows())
	zipBytes := ZipStoredBytes("192.ui", uiBytes)

	assetPkt := protocol.NewPacket(protocol.OpMapAssets)
	assetPkt.AddByte(44)
	assetPkt.AddByte(0)
	assetPkt.AddBytes(zipBytes)
	_ = s.SendPacket(assetPkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(EquipCraftFormID)
	openPkt.AddByte(3)
	openPkt.AddString(equipCraftMatSlotPopupMenuSpec)
	openPkt.AddString(equipCraftMatBagPopupMenuSpec)
	openPkt.AddString(equipCraftMainBagPopupMenuSpec)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(equipCraftForgeFlagsPacket())
	s.refreshEquipCraftForgeInPlace()
}

// BuildEquipCraftForgeUI 构建装备锻造界面布局（下方仿原生背包：名称栏 + 背包/材料页签 + 九列网格）
func BuildEquipCraftForgeUI(bagRows int) []byte {
	if bagRows < 3 {
		bagRows = 3
	}
	maxRows := int(DefaultBagRows) + int(MaxBagExpandCount)
	if bagRows > maxRows {
		bagRows = maxRows
	}

	body := new(bytes.Buffer)
	var widgetCount byte

	writeUILabel(body, EquipCraftTargetLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 12, 24, 216, 16, uiFlagVisible, "目标：")
	widgetCount++

	writeUITable(body, EquipCraftMatSlotTable, equipCraftRel(EquipCraftBtnInspectTarget), equipCraftRel(EquipCraftBtnDoCraft), uiNoNeighbor, uiNoNeighbor, 110, 43, 20, 20, []int16{20}, []int8{20}, uiFlagButton)
	widgetCount++

	writeUILabel(body, EquipCraftBtnDoCraft, equipCraftRel(EquipCraftMatSlotTable), equipCraftRel(EquipCraftTabMainBag), uiNoNeighbor, equipCraftRel(EquipCraftBtnClearMat), 22, 67, 90, 20, uiFlagButton, "锻造")
	widgetCount++
	writeUILabel(body, EquipCraftBtnClearMat, equipCraftRel(EquipCraftMatSlotTable), equipCraftRel(EquipCraftTabMatBag), equipCraftRel(EquipCraftBtnDoCraft), uiNoNeighbor, 128, 67, 90, 20, uiFlagButton, "取下")
	widgetCount++

	writeUILabel(body, EquipCraftMatStatusLabel, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 30, 91, 180, 15, uiFlagVisible, "名称：")
	widgetCount++

	writeUILabel(body, EquipCraftTabMainBag, equipCraftRel(EquipCraftBtnDoCraft), equipCraftRel(EquipCraftMatBagTable), uiNoNeighbor, equipCraftRel(EquipCraftTabMatBag), 30, 110, 48, 20, uiFlagButton, "背包")
	widgetCount++
	writeUILabel(body, EquipCraftTabMatBag, equipCraftRel(EquipCraftBtnClearMat), equipCraftRel(EquipCraftMatBagTable), equipCraftRel(EquipCraftTabMainBag), uiNoNeighbor, 80, 110, 48, 20, uiFlagButton, "材料")
	widgetCount++

	cellH := int8(20)
	btnOffset := int16(6)
	btnH := int16(22)
	if bagRows >= maxRows {
		cellH = 19
		btnOffset = 4
	}
	cols := make([]int16, int(BagSlotsPerRow))
	for i := range cols {
		cols[i] = 20
	}
	rows := make([]int8, bagRows)
	for i := range rows {
		rows[i] = cellH
	}
	gridY := int16(131)
	gridH := int16(bagRows) * int16(cellH)
	btnY := gridY + gridH + btnOffset
	writeUITable(body, EquipCraftMatBagTable, equipCraftRel(EquipCraftTabMatBag), equipCraftRel(EquipCraftBtnInspectTarget), uiNoNeighbor, uiNoNeighbor, 30, gridY, 180, gridH, cols, rows, uiFlagButton)
	widgetCount++

	writeUILabel(body, EquipCraftBtnInspectTarget, equipCraftRel(EquipCraftMatBagTable), equipCraftRel(EquipCraftMatSlotTable), equipCraftRel(EquipCraftBtnBackList), equipCraftRel(EquipCraftBtnBackList), 22, btnY, 90, btnH, uiFlagButton, "查看装备")
	widgetCount++
	writeUILabel(body, EquipCraftBtnBackList, equipCraftRel(EquipCraftMatBagTable), equipCraftRel(EquipCraftMatSlotTable), equipCraftRel(EquipCraftBtnInspectTarget), equipCraftRel(EquipCraftBtnInspectTarget), 128, btnY, 90, btnH, uiFlagButton, "返回列表")
	widgetCount++

	writeUILabel(body, EquipCraftSoftLeft, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 0, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++
	writeUILabel(body, EquipCraftSoftRight, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, uiNoNeighbor, 195, SkillSoftKeyY, 45, 20, uiFlagVisible, "")
	widgetCount++

	out := new(bytes.Buffer)
	writeUIFormHeader(out, EquipCraftFormBase, 1, SkillFormWidth, SkillFormHeight, equipCraftRel(EquipCraftMatBagTable), equipCraftRel(EquipCraftSoftLeft), equipCraftRel(EquipCraftSoftRight), SkillThemedCmd, widgetCount)
	_, _ = out.Write(body.Bytes())
	return out.Bytes()
}

func equipCraftForgeFlagsPacket() *protocol.Packet {
	plainLabels := []int32{
		EquipCraftTargetLabel,
		EquipCraftMatStatusLabel,
	}

	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(2)
	pkt.AddInt(EquipCraftFormID)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(0)
	pkt.AddByte(int8(len(plainLabels)))
	for _, id := range plainLabels {
		pkt.AddInt(id)
		pkt.AddInt(skillPlainTextFlag)
		pkt.AddInt(1)
	}
	pkt.AddByte(0)
	pkt.AddByte(0)
	return pkt
}

func (s *GameSession) findSelectedCraftBronzeItem() (*Item, int8) {
	if s == nil || s.player == nil || s.equipCraftUI.matItemID <= 0 {
		return nil, 0
	}
	it, _, ok := s.player.FindMaterialBagItem(s.equipCraftUI.matItemID)
	if !ok || it == nil || it.Count <= 0 {
		return nil, 0
	}
	tier, okBronze := config.BronzeTierOfTemplateID(it.TemplateID)
	if !okBronze {
		return nil, 0
	}
	return it, tier
}

func (s *GameSession) refreshEquipCraftForgeInPlace() {
	if s.player == nil {
		return
	}

	tpl, ok := config.GetEquipmentTemplate(s.equipCraftUI.targetTemplateID)
	if !ok || tpl == nil {
		s.renderEquipCraftListForm()
		return
	}

	matItem, bronzeTier := s.findSelectedCraftBronzeItem()
	if matItem == nil {
		s.equipCraftUI.matItemID = 0
	}

	s.sendEquipCraftText(EquipCraftFormBase, "装备锻造_@_@返回")

	needCount := config.BronzeCostForLevel(tpl.RequiredLevel)
	s.sendEquipCraftText(EquipCraftTargetLabel, fmt.Sprintf("3%s(%d级)  需青铜x%d", tpl.Name, tpl.RequiredLevel, needCount))

	slotSpec := fmt.Sprintf("$%d@0@0", equipCraftEmptySlotIconID)
	statusText := "0名称：请从材料放入青铜"
	if matItem != nil {
		badge := int32(0)
		if matItem.Count > 1 {
			badge = matItem.Count
		}
		slotSpec = fmt.Sprintf("#%d@%d@0@%d", uint32(matItem.TemplateID), badge, matItem.InstanceID)
		totalOwned := s.player.CountBronzeByTier(bronzeTier)
		if totalOwned >= needCount {
			statusText = fmt.Sprintf("0名称：%s（拥有:%d）", matItem.Name, totalOwned)
		} else {
			statusText = fmt.Sprintf("2名称：%s（拥有:%d，不足%d个）", matItem.Name, totalOwned, needCount)
		}
	}
	s.sendEquipCraftText(EquipCraftMatSlotTable, slotSpec)
	s.sendEquipCraftText(EquipCraftMatStatusLabel, statusText)

	if s.equipCraftUI.bagTab == equipCraftBagTabMain {
		s.sendEquipCraftText(EquipCraftTabMainBag, "3背包")
		s.sendEquipCraftText(EquipCraftTabMatBag, "0材料")
		grid := s.buildForgeBagGridCells()
		cells := make([]string, len(grid))
		for i, it := range grid {
			if it == nil {
				cells[i] = "&"
				continue
			}
			cProto := it.TemplateID
			if it.Type == ItemTypeEquip || it.Slot != EquipSlotNone {
				it.SyncMetaFromTemplate()
				cProto = config.ClientPrototypeID(it.TemplateID, it.Quality)
			} else if !config.IsCraftedFeatherTemplateID(it.TemplateID) && !config.IsFeatherTemplateID(it.TemplateID) {
				cProto = config.NormalizeConsumableTemplateID(config.NormalizeGemTemplateID(it.TemplateID))
			}
			badge := int32(0)
			if it.Count > 1 {
				badge = it.Count
			}
			cells[i] = fmt.Sprintf("#%d@%d@2@%d", uint32(cProto), badge, it.InstanceID)
		}
		s.sendEquipCraftText(EquipCraftMatBagTable, strings.Join(cells, "_@"))
		return
	}

	s.sendEquipCraftText(EquipCraftTabMainBag, "0背包")
	s.sendEquipCraftText(EquipCraftTabMatBag, "3材料")
	grid := s.buildEquipCraftMaterialBagCells()
	cells := make([]string, len(grid))
	for i, it := range grid {
		if it == nil {
			cells[i] = "&"
			continue
		}
		badge := int32(0)
		if it.Count > 1 {
			badge = it.Count
		}
		cells[i] = fmt.Sprintf("#%d@%d@1@%d", uint32(it.TemplateID), badge, it.InstanceID)
	}
	s.sendEquipCraftText(EquipCraftMatBagTable, strings.Join(cells, "_@"))
}

func (s *GameSession) sendEquipCraftText(widgetID int32, text string) {
	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(widgetID)
	pkt.AddShort(1)
	pkt.AddString(text)
	_ = s.SendPacket(pkt)
}

func (s *GameSession) sendEquipCraftNotice(msg string) {
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
}

func (s *GameSession) closeEquipCraftPage() {
	s.equipCraftUI.close()
	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(5)
	closePkt.AddInt(EquipCraftFormID)
	_ = s.SendPacket(closePkt)
}

func (s *GameSession) resolveEquipCraftClickedRow(pkt *protocol.Packet, extra int32, pageRows []*config.EquipmentTemplate) (rowIdx int, actionCode int64) {
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}
	if len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok && cellVal >= 0 {
			idx := int(cellVal) / EquipCraftTableCols
			if idx >= 0 && idx < len(pageRows) {
				return idx, actionCode
			}
		}
	}
	if len(pkt.Elements) >= 4 {
		if tokVal, ok := pkt.GetInteger(3); ok && tokVal > 0 {
			for i, r := range pageRows {
				if r.TemplateID == int32(tokVal) {
					return i, actionCode
				}
			}
		}
	}
	if extra >= 0 && int(extra) < len(pageRows) {
		return int(extra), actionCode
	}
	return -1, actionCode
}

func (s *GameSession) handleEquipCraftUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}
	if subCmd == 5 {
		s.equipCraftUI.close()
		return
	}
	if !s.equipCraftUI.pageOpen {
		s.equipCraftUI.pageOpen = true
	}

	if s.equipCraftUI.subView == equipCraftSubViewForge {
		s.handleEquipCraftForgeViewForm(pkt, resourceID, extra)
		return
	}

	if resourceID == EquipCraftSoftRight || resourceID == SkillSoftRight {
		s.closeEquipCraftPage()
		return
	}

	recipes, group := s.currentEquipCraftRecipes()
	totalPages := 1
	if len(recipes) > 0 {
		totalPages = (len(recipes) + EquipCraftPageSize - 1) / EquipCraftPageSize
	}

	if resourceID >= EquipCraftTabBase && resourceID < EquipCraftTabBase+int32(len(group.Tabs)) {
		s.equipCraftUI.tabIdx = int(resourceID - EquipCraftTabBase)
		s.equipCraftUI.page = 0
		s.equipCraftUI.selectedTemplateID = 0
		s.renderEquipCraftListForm()
		return
	}

	switch resourceID {
	case EquipCraftPagePrev:
		if totalPages > 1 {
			prev := s.equipCraftUI.page - 1
			if prev < 0 {
				prev = totalPages - 1
			}
			s.equipCraftUI.page = prev
			s.renderEquipCraftListForm()
		}
	case EquipCraftPageNext:
		if totalPages > 1 {
			s.equipCraftUI.page = (s.equipCraftUI.page + 1) % totalPages
			s.renderEquipCraftListForm()
		}
	case EquipCraftListTable:
		start := s.equipCraftUI.page * EquipCraftPageSize
		end := start + EquipCraftPageSize
		if end > len(recipes) {
			end = len(recipes)
		}
		var pageRows []*config.EquipmentTemplate
		if start >= 0 && start < end {
			pageRows = recipes[start:end]
		}
		rowIdx, actionCode := s.resolveEquipCraftClickedRow(pkt, extra, pageRows)
		if rowIdx < 0 || rowIdx >= len(pageRows) {
			s.sendEquipCraftNotice("请先选择要锻造的装备配方")
			return
		}
		tpl := pageRows[rowIdx]
		s.equipCraftUI.selectedTemplateID = tpl.TemplateID
		if actionCode == 2 {
			s.sendEquipCraftPreviewDetail(tpl)
			return
		}
		s.openEquipCraftForgeView(tpl.TemplateID)
	case EquipCraftSoftLeft:
		if s.equipCraftUI.selectedTemplateID <= 0 {
			s.sendEquipCraftNotice("请先选择要锻造的装备配方")
			return
		}
		s.openEquipCraftForgeView(s.equipCraftUI.selectedTemplateID)
	default:
		s.renderEquipCraftListForm()
	}
}

func (s *GameSession) handleEquipCraftForgeViewForm(pkt *protocol.Packet, resourceID, extra int32) {
	if resourceID == EquipCraftSoftRight || resourceID == SkillSoftRight || resourceID == EquipCraftBtnBackList {
		s.renderEquipCraftListForm()
		return
	}

	switch resourceID {
	case EquipCraftTabMatBag:
		if s.equipCraftUI.bagTab != equipCraftBagTabMaterial {
			s.equipCraftUI.bagTab = equipCraftBagTabMaterial
			s.renderEquipCraftForgeForm()
		} else {
			s.refreshEquipCraftForgeInPlace()
		}
	case EquipCraftTabMainBag:
		if s.equipCraftUI.bagTab != equipCraftBagTabMain {
			s.equipCraftUI.bagTab = equipCraftBagTabMain
			s.renderEquipCraftForgeForm()
		} else {
			s.refreshEquipCraftForgeInPlace()
		}
	case EquipCraftMatBagTable:
		s.handleEquipCraftMatBagClick(pkt, extra)
	case EquipCraftMatSlotTable:
		s.handleEquipCraftMatSlotClick(pkt, extra)
	case EquipCraftBtnDoCraft, EquipCraftSoftLeft:
		s.performEquipCraftFromSlot()
	case EquipCraftBtnClearMat:
		s.equipCraftUI.matItemID = 0
		s.refreshEquipCraftForgeInPlace()
	case EquipCraftBtnInspectTarget:
		if tpl, ok := config.GetEquipmentTemplate(s.equipCraftUI.targetTemplateID); ok && tpl != nil {
			s.sendEquipCraftPreviewDetail(tpl)
		}
	default:
		s.refreshEquipCraftForgeInPlace()
	}
}

func (s *GameSession) handleEquipCraftMatBagClick(pkt *protocol.Packet, extra int32) {
	if s.equipCraftUI.bagTab == equipCraftBagTabMain {
		grid := s.buildForgeBagGridCells()
		var selected *Item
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
				if it, _, found := s.player.FindBagItem(idVal); found {
					selected = it
				}
			}
		}
		if selected == nil && len(pkt.Elements) < 9 && extra >= 0 && int(extra) < len(grid) {
			selected = grid[int(extra)]
		}
		if selected == nil {
			s.sendEquipCraftNotice("该格子为空")
			s.refreshEquipCraftForgeInPlace()
			return
		}
		s.sendForgeItemDetail(selected)
		return
	}

	grid := s.buildEquipCraftMaterialBagCells()
	var selected *Item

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
			if it, _, found := s.player.FindMaterialBagItem(idVal); found {
				selected = it
			}
		}
	}
	if selected == nil && len(pkt.Elements) < 9 && extra >= 0 && int(extra) < len(grid) {
		selected = grid[int(extra)]
	}

	if selected == nil {
		s.sendEquipCraftNotice("该格子为空")
		s.refreshEquipCraftForgeInPlace()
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

	if !config.IsBronzeTemplateID(selected.TemplateID) {
		s.sendEquipCraftNotice("只能放入青铜材料进行锻造")
		s.refreshEquipCraftForgeInPlace()
		return
	}

	s.equipCraftUI.matItemID = selected.InstanceID
	s.refreshEquipCraftForgeInPlace()
}

func (s *GameSession) handleEquipCraftMatSlotClick(pkt *protocol.Packet, extra int32) {
	matItem, _ := s.findSelectedCraftBronzeItem()
	if matItem == nil {
		s.equipCraftUI.matItemID = 0
		s.sendEquipCraftNotice("请先从材料页签放入青铜")
		s.refreshEquipCraftForgeInPlace()
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}
	if extra != 0 && actionCode == 0 {
		s.refreshEquipCraftForgeInPlace()
		return
	}

	switch actionCode {
	case 1:
		s.sendForgeItemDetail(matItem)
	case 2:
		s.equipCraftUI.matItemID = 0
		s.refreshEquipCraftForgeInPlace()
	default:
		s.refreshEquipCraftForgeInPlace()
	}
}

func (s *GameSession) sendEquipCraftPreviewDetail(tpl *config.EquipmentTemplate) {
	if s.player == nil || tpl == nil {
		return
	}
	protoID := config.ClientPrototypeID(tpl.TemplateID, config.QualityGood)
	desc := config.FormatCraftRecipePreviewDescription(tpl, s.player.effectiveSectCode())

	resPkt := protocol.NewPacket(protocol.OpItemDetail)
	resPkt.AddByte(1)
	resPkt.AddInt(protoID)
	resPkt.AddString(desc)
	_ = s.SendPacket(resPkt)
}

func (s *GameSession) performEquipCraftFromSlot() {
	if s.player == nil {
		return
	}
	if s.equipCraftUI.targetTemplateID <= 0 {
		s.sendEquipCraftNotice("请先选择要锻造的装备配方")
		return
	}

	matItem, tier := s.findSelectedCraftBronzeItem()
	if matItem == nil || tier <= 0 {
		s.equipCraftUI.matItemID = 0
		s.sendEquipCraftNotice("请先从材料页签放入青铜")
		s.refreshEquipCraftForgeInPlace()
		return
	}

	crafted, bagGridSlot, removedMatIDs, updatedMats, err := s.player.CraftEquipmentWithBronze(s.equipCraftUI.targetTemplateID, tier)
	if err != nil {
		s.sendEquipCraftNotice(err.Error())
		s.refreshEquipCraftForgeInPlace()
		return
	}

	for _, rmID := range removedMatIDs {
		s.sendInventoryRemovePacket(rmID)
	}
	for _, entry := range updatedMats {
		if entry.Item != nil {
			s.sendItemSyncPacket(entry.Item, 0, entry.GridSlot)
		}
	}
	s.sendItemSyncPacket(crafted, 0, bagGridSlot)
	_ = s.SavePlayer()

	// 若原放入格已耗尽，自动切到同阶剩余青铜，否则清空放入框
	if _, _, ok := s.player.FindMaterialBagItem(s.equipCraftUI.matItemID); !ok {
		if nextStack, found := s.player.FindFirstBronzeStackByTier(tier); found && nextStack != nil {
			s.equipCraftUI.matItemID = nextStack.InstanceID
		} else {
			s.equipCraftUI.matItemID = 0
		}
	}

	bp := crafted.GetTotalBonusPoints()
	bonusDesc := strings.Join(config.EquipmentBonusPoints{
		Strength:  bp.Strength,
		Defense:   bp.Defense,
		Vitality:  bp.Vitality,
		Intellect: bp.Intellect,
		Agility:   bp.Agility,
	}.FormatDetailLines(), " ")
	if bonusDesc != "" {
		bonusDesc = "，附加" + bonusDesc
	}

	bronzeName := "青铜"
	if bt, ok := config.GetBronzeTemplateByTier(tier); ok && bt != nil {
		bronzeName = bt.Name
	}
	cost := config.BronzeCostForLevel(crafted.RequiredLevel)
	remain := s.player.CountBronzeByTier(tier)
	s.sendEquipCraftNotice(fmt.Sprintf("锻造成功！消耗 %s x%d，获得%s【%s】%s（剩余 %s %d 个）",
		bronzeName, cost, config.QualityTierName(crafted.Quality), crafted.Name, bonusDesc, bronzeName, remain))

	s.refreshEquipCraftForgeInPlace()
}
