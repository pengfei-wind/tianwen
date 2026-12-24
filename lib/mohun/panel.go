package mohun

import (
	"fmt"
	"math/rand"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/pet"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	SubViewMain     = 0
	SubViewHunt     = 1
	SubViewExchange = 2
	SubViewDetail   = 3
	SubViewInspect  = 4
)

// PanelState 记录单个会话的魔魂与猎魔界面交互状态
type PanelState struct {
	PageOpen            bool
	Tab                 int
	SubView             int
	SelectedID          int64
	SelectedEquipped    bool
	SelectedInHunt      bool
	SelectedInExchange  bool
	SelectedSlot        int
	HuntTier            int
	ExchangePage        int
	ExchangeSelectedIdx int
	PendingHuntConfirm  bool
	PendingHuntTier     int
	PendingHuntCount    int
}

// Reset 重置魔魂界面全部状态
func (st *PanelState) Reset() {
	*st = PanelState{}
}

// Close 关闭魔魂界面并重置临时选中标记
func (st *PanelState) Close() {
	st.PageOpen = false
	st.SubView = SubViewMain
	st.SelectedInHunt = false
	st.SelectedInExchange = false
	st.PendingHuntConfirm = false
}

// InspectState 记录查看他人法宝与魔魂界面时的目标上下文
type InspectState struct {
	Active     bool
	TargetID   int32
	TargetName string
	SubTab     int
}

// SessionBridge 魔魂 UI 处理器依赖的会话操作接口
type SessionBridge interface {
	SendPacket(pkt *protocol.Packet) error
	SendNotice(msg string)
	SendFloatingNotice(msg string)
	SendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string)
	SendUIFormClose(formID int32)
	SendUIText(widgetID int32, text string)
	SendItemDetailPacket(protoID int32, desc string)
	SendConfirmDialogPacket(dialogID int32, prompt string)
	CloseMutuallyExclusivePanels()
	SyncWealth()
	SyncVitals()
	SyncActivePetVitals()
	SendCharacterAttributesPanel()
	SavePlayer() error
	EnsureMohun() *System
	GetTongBao() int32
	GetCrystals() int32
	ExpandBag() (int, int32, error)
	EquipOrb(tab int, instanceID int64) (*Orb, int, error)
	UnequipSlot(tab int, slot int) (*Orb, error)
	UpgradeOrb(tab int, equipped bool, slotOrID int64) (*Orb, int32, error)
	HuntTierWithPayment(tier int, roll int, fragRoll int, allowCrystal bool) (*Orb, int32, int32, int32, error)
	HuntTierBatchPayment(tier int, count int, allowCrystal bool) (*HuntBatchResult, error)
	SelfSpriteID() int32
	SelfPetModelID() int32
	TargetMohunInfo(targetID int32, targetName string) (exists bool, ms *System, spriteID int32, talismanText string, equipPhotoPkt *protocol.Packet)
}

// FormatExchangeShortAttr 格式化碎片兑换表中的简短属性列文本
func FormatExchangeShortAttr(entry ExchangeEntry) string {
	if entry.IsExpPill {
		return fmt.Sprintf("经验+%d", ExpPillValue)
	}
	orb := &Orb{KindID: entry.KindID, Quality: entry.Quality, Level: 1}
	desc := strings.ReplaceAll(FormatStatDesc(orb), " ", "")
	desc = strings.ReplaceAll(desc, "物理致伤", "物伤")
	desc = strings.ReplaceAll(desc, "法术致伤", "法伤")
	desc = strings.ReplaceAll(desc, "法术格挡", "法挡")
	return desc
}

// ExchangeTableFillText 组装碎片兑换四列表格文本，首列带品质流光框并整行绑定菜单 0
func ExchangeTableFillText(entries []ExchangeEntry, startIdx int) string {
	cells := make([]string, 0, len(entries)*ui.MohunExTableCols)
	for i, entry := range entries {
		colorDigit := strings.TrimPrefix(config.QualityColorTag(entry.Quality), "*")
		if colorDigit == "" {
			colorDigit = "9"
		}
		tok := int64(startIdx + i + 1)
		cells = append(cells,
			formatCellSpec(entry.ProtoID, 0, 0, tok),
			fmt.Sprintf("%s%s@0@%d", colorDigit, entry.Name, tok),
			fmt.Sprintf("%s%s@0@%d", colorDigit, FormatExchangeShortAttr(entry), tok),
			fmt.Sprintf("%s%d@0@%d", colorDigit, entry.Cost, tok),
		)
	}
	return strings.Join(cells, "_@")
}

func formatCellSpec(protoID int32, badge int32, tag int, token int64) string {
	return fmt.Sprintf("#%d@%d@%d@%d", uint32(protoID), badge, tag, token)
}

func formatOrbBagCell(orb *Orb) string {
	return formatCellSpec(orb.ProtoID(), 0, 0, orb.InstanceID)
}

func appendFragmentCells(cells []string, fragments int32, maxSlots int) (int, []int32) {
	if fragments <= 0 || maxSlots <= 0 || len(cells) == 0 {
		return 0, nil
	}
	if maxSlots > len(cells) {
		maxSlots = len(cells)
	}
	fragAmounts := make([]int32, 0, maxSlots)
	idx := 0
	rem := fragments
	for rem > 0 && idx < maxSlots {
		stk := rem
		if stk > FragMaxStack {
			stk = FragMaxStack
		}
		rem -= stk
		cells[idx] = formatCellSpec(FragmentProtoID, stk, 0, int64(-(idx + 1)))
		take := stk
		if idx == maxSlots-1 && rem > 0 {
			take += rem
		}
		fragAmounts = append(fragAmounts, take)
		idx++
	}
	return idx, fragAmounts
}

func buildBagCells(ms *System) (cells []string, orbs []*Orb, fragCellCount int) {
	totalCap := ms.BagCapacity()
	cells = make([]string, totalCap)
	orbs = make([]*Orb, totalCap)

	orbCount := ms.BagOrbCount()
	if orbCount > totalCap {
		orbCount = totalCap
	}
	idx, _ := appendFragmentCells(cells, ms.Fragments, totalCap-orbCount)
	fragCellCount = idx

	for _, orb := range ms.Bag {
		if orb == nil || idx >= totalCap {
			continue
		}
		orbs[idx] = orb
		cells[idx] = formatOrbBagCell(orb)
		idx++
	}

	for idx < totalCap {
		cells[idx] = "&"
		idx++
	}
	return cells, orbs, fragCellCount
}

func buildHuntBagCells(ms *System) (cells []string, orbs []*Orb, fragCellCount int, fragAmounts []int32) {
	cells = make([]string, HuntBagCapacity)
	orbs = make([]*Orb, HuntBagCapacity)

	orbCount := SliceOrbCount(ms.HuntBag)
	if orbCount > HuntBagCapacity {
		orbCount = HuntBagCapacity
	}
	idx, fragAmounts := appendFragmentCells(cells, ms.HuntFragments, HuntBagCapacity-orbCount)
	fragCellCount = idx

	for _, orb := range ms.HuntBag {
		if orb == nil || idx >= HuntBagCapacity {
			continue
		}
		lvlBadge := int32(orb.Level)
		if lvlBadge <= 0 {
			lvlBadge = 1
		}
		orbs[idx] = orb
		cells[idx] = formatCellSpec(orb.ProtoID(), lvlBadge, 0, orb.InstanceID)
		idx++
	}
	for idx < HuntBagCapacity {
		cells[idx] = "&"
		idx++
	}
	return cells, orbs, fragCellCount, fragAmounts
}

// OpenPanelOnTab 按指定页签（0人物、1宠物）打开魔魂界面（Form 360）
func OpenPanelOnTab(s SessionBridge, st *PanelState, tab int) bool {
	if s == nil || st == nil {
		return false
	}
	if tab != TabPetIdx {
		tab = TabPlayerIdx
	}

	s.CloseMutuallyExclusivePanels()
	st.PageOpen = true
	st.Tab = tab
	st.SubView = SubViewMain
	st.SelectedInHunt = false
	st.SelectedInExchange = false
	st.PendingHuntConfirm = false

	ms := s.EnsureMohun()
	bagRows := 1 + int(ms.ExpandCount)

	uiBytes := ui.BuildMohunMainUI(bagRows, st.Tab)
	s.SendUIFormOpen(ui.MohunFormID, "360.ui", uiBytes, ui.MohunBagPopupMenuSpec, ui.MohunEquipPopupMenuSpec)
	_ = s.SendPacket(ui.MohunMainFlagsPacket(st.Tab))
	RefreshMainInPlace(s, st)
	return true
}

func refreshAvatarAndEquip(s SessionBridge, ms *System, tab int, readOnly bool, spriteID int32, equipPhotoPkt *protocol.Packet) {
	if ms == nil {
		return
	}
	if tab == TabPetIdx {
		petModelID := s.SelfPetModelID()
		if petModelID <= 0 {
			petModelID = pet.DefaultModelID
		}
		s.SendUIText(ui.MohunAvatarWidget, fmt.Sprintf("^%d@0@0@0", petModelID))
	} else if readOnly && equipPhotoPkt != nil {
		if spriteID <= 0 {
			spriteID = 100411
		}
		s.SendUIText(ui.MohunAvatarWidget, fmt.Sprintf("^%d@0@0@0", spriteID))
	} else {
		s.SendUIText(ui.MohunAvatarWidget, "^0@0@0@1")
	}

	equipArr := ms.ActiveEquipArray(tab)
	equipCells := make([]string, EquipSlotCount)
	cellTag := 1
	if readOnly {
		cellTag = 0
	}
	for i := 0; i < EquipSlotCount; i++ {
		orb := equipArr[i]
		if orb == nil {
			equipCells[i] = "&"
			continue
		}
		equipCells[i] = formatCellSpec(orb.ProtoID(), 0, cellTag, orb.InstanceID)
	}
	s.SendUIText(ui.MohunEquipTable, strings.Join(equipCells, "_@"))

	if readOnly && tab != TabPetIdx && equipPhotoPkt != nil {
		_ = s.SendPacket(equipPhotoPkt)
	}
}

// RefreshMainInPlace 原地刷新魔魂主界面的页签、纸娃娃、装备栏与背包格
func RefreshMainInPlace(s SessionBridge, st *PanelState) {
	if s == nil || st == nil {
		return
	}
	ms := s.EnsureMohun()
	s.SendUIText(ui.MohunFormBase, "魔魂_@操作_@返回")
	if st.Tab == TabPetIdx {
		s.SendUIText(ui.MohunTabPlayer, "0人物")
		s.SendUIText(ui.MohunTabPet, "6宠物")
	} else {
		s.SendUIText(ui.MohunTabPlayer, "6人物")
		s.SendUIText(ui.MohunTabPet, "0宠物")
	}
	refreshAvatarAndEquip(s, ms, st.Tab, false, s.SelfSpriteID(), nil)

	bagCells, _, _ := buildBagCells(ms)
	s.SendUIText(ui.MohunBagTable, strings.Join(bagCells, "_@"))
}

func refreshInspectInPlace(s SessionBridge, ms *System, spriteID int32, talismanText string, equipPhotoPkt *protocol.Packet, inspectSubTab int) {
	s.SendUIText(ui.MohunFormBase, "法宝魔魂_@_@返回")
	if inspectSubTab == ui.MohunInspectTabTalismanIdx {
		s.SendUIText(ui.MohunInspectTabMohun, "0魔魂")
		s.SendUIText(ui.MohunInspectTabTalisman, "6法宝")
		s.SendUIText(ui.MohunSubBody, talismanText)
		return
	}
	s.SendUIText(ui.MohunInspectTabMohun, "6魔魂")
	s.SendUIText(ui.MohunInspectTabTalisman, "0法宝")
	refreshAvatarAndEquip(s, ms, TabPlayerIdx, true, spriteID, equipPhotoPkt)
}

// OpenInspectView 以只读模式打开目标玩家的法宝魔魂查看界面
func OpenInspectView(s SessionBridge, st *PanelState, inspect *InspectState, targetID int32, targetName string, inspectSubTab int) bool {
	if s == nil || st == nil || inspect == nil {
		return false
	}
	exists, ms, spriteID, talismanText, equipPhotoPkt := s.TargetMohunInfo(targetID, targetName)
	if !exists || ms == nil {
		return false
	}
	if inspectSubTab != ui.MohunInspectTabTalismanIdx {
		inspectSubTab = ui.MohunInspectTabMohunIdx
	}

	st.PageOpen = true
	st.Tab = TabPlayerIdx
	st.SubView = SubViewInspect
	st.SelectedInHunt = false
	st.SelectedInExchange = false
	st.PendingHuntConfirm = false
	*inspect = InspectState{
		Active:     true,
		TargetID:   targetID,
		TargetName: targetName,
		SubTab:     inspectSubTab,
	}

	uiBytes := ui.BuildMohunInspectUI(inspectSubTab)
	if inspectSubTab == ui.MohunInspectTabMohunIdx {
		s.SendUIFormOpen(ui.MohunFormID, "360.ui", uiBytes, "查看@1")
	} else {
		s.SendUIFormOpen(ui.MohunFormID, "360.ui", uiBytes)
	}

	_ = s.SendPacket(ui.MohunInspectFlagsPacket(inspectSubTab))
	refreshInspectInPlace(s, ms, spriteID, talismanText, equipPhotoPkt, inspectSubTab)
	return true
}

func closeInspectPanel(s SessionBridge, st *PanelState, inspect *InspectState) {
	st.Close()
	*inspect = InspectState{}
	s.SendUIFormClose(ui.MohunFormID)
}

func refreshHuntInPlace(s SessionBridge, st *PanelState) {
	tier := st.HuntTier
	if tier < 0 || tier >= len(HuntTierCosts) {
		tier = 0
		st.HuntTier = 0
	}
	s.SendUIText(ui.MohunFormBase, "猎魔_@操作_@返回")

	costIDs := [4]int32{ui.MohunHuntCost1, ui.MohunHuntCost2, ui.MohunHuntCost3, ui.MohunHuntCost4}
	for i, cid := range costIDs {
		if i == tier {
			s.SendUIText(cid, fmt.Sprintf("5%d", HuntTierCosts[i]))
		} else {
			s.SendUIText(cid, fmt.Sprintf("0%d", HuntTierCosts[i]))
		}
	}
	s.SendUIText(ui.MohunHuntTongBaoLabel, fmt.Sprintf("0当前通宝：%d", s.GetTongBao()))

	ms := s.EnsureMohun()
	huntCells, _, _, _ := buildHuntBagCells(ms)
	s.SendUIText(ui.MohunHuntTable, strings.Join(huntCells, "_@"))
}

func refreshActiveView(s SessionBridge, st *PanelState) {
	if st.SubView == SubViewHunt {
		refreshHuntInPlace(s, st)
		return
	}
	RefreshMainInPlace(s, st)
}

// OpenHuntPage 打开猎魔界面（Form 360，菜单 361000）
func OpenHuntPage(s SessionBridge, st *PanelState) bool {
	if s == nil || st == nil {
		return false
	}
	s.CloseMutuallyExclusivePanels()
	st.PageOpen = true
	st.SubView = SubViewHunt
	st.SelectedInHunt = false
	st.SelectedInExchange = false
	st.PendingHuntConfirm = false
	if st.HuntTier < 0 || st.HuntTier >= len(HuntTierCosts) {
		st.HuntTier = 0
	}

	uiBytes := ui.BuildMohunHuntUI(HuntPortraitIDs, HuntTierCosts)
	s.SendUIFormOpen(ui.MohunFormID, "360.ui", uiBytes, ui.MohunHuntPopupMenuSpec)

	_ = s.SendPacket(ui.MohunHuntFlagsPacket())
	refreshHuntInPlace(s, st)
	return true
}

func openExchangePageOn(s SessionBridge, st *PanelState, page int) {
	catalog := ExchangeCatalog()
	totalPages := ExchangeTotalPages()
	if totalPages <= 0 {
		totalPages = 1
	}
	if page < 0 {
		page = 0
	} else if page >= totalPages {
		page = totalPages - 1
	}

	start := page * ExPageSize
	end := start + ExPageSize
	if end > len(catalog) {
		end = len(catalog)
	}
	var rows []ExchangeEntry
	if start >= 0 && start < end {
		rows = catalog[start:end]
	}

	st.PageOpen = true
	st.SubView = SubViewExchange
	st.SelectedInHunt = false
	st.SelectedInExchange = false
	st.ExchangePage = page
	if len(rows) > 0 {
		st.ExchangeSelectedIdx = start
	} else {
		st.ExchangeSelectedIdx = 0
	}

	uiBytes := ui.BuildMohunExchangeUI(len(rows))
	s.SendUIFormOpen(ui.MohunFormID, "360.ui", uiBytes, ui.MohunExchangePopupMenuSpec)

	s.SendUIText(ui.MohunFormBase, fmt.Sprintf("碎片兑换_@操作_@返回_@%d/%d", page+1, totalPages))
	if len(rows) > 0 {
		s.SendUIText(ui.MohunExTable, ExchangeTableFillText(rows, start))
	}
	_ = s.SendPacket(ui.MohunExchangeFlagsPacket(len(rows) > 0))
}

func openExchangeDetailPage(s SessionBridge, catalogIdx int) {
	catalog := ExchangeCatalog()
	if catalogIdx < 0 || catalogIdx >= len(catalog) {
		return
	}
	protoID, desc := FormatExchangeItemDetail(catalog[catalogIdx])
	s.SendItemDetailPacket(protoID, desc)
}

func performCatalogExchange(s SessionBridge, catalogIdx int) bool {
	ms := s.EnsureMohun()
	orb, cost, err := ms.ExchangeByCatalogIndex(catalogIdx)
	if err != nil {
		s.SendNotice(err.Error())
		return false
	}
	_ = s.SavePlayer()
	if orb.IsExpPill() {
		s.SendNotice(fmt.Sprintf("消耗 %d 魔魂碎片买入【%s】成功（剩余碎片 %d）", cost, orb.Name, ms.Fragments))
	} else {
		s.SendNotice(fmt.Sprintf("消耗 %d 魔魂碎片买入%s【%s】成功（剩余碎片 %d）", cost, config.QualityTierName(orb.Quality), orb.Name, ms.Fragments))
	}
	return true
}

func formatInlineStat(orb *Orb) string {
	if orb == nil {
		return ""
	}
	kind, ok := FindKind(orb.KindID)
	if !ok {
		return ""
	}
	val := orb.StatValue()
	if kind.IsPercent {
		if val%100 == 0 {
			return fmt.Sprintf("%d%%%s", val/100, kind.StatName)
		}
		if val%10 == 0 {
			return fmt.Sprintf("%.1f%%%s", float64(val)/100.0, kind.StatName)
		}
		return fmt.Sprintf("%.2f%%%s", float64(val)/100.0, kind.StatName)
	}
	return fmt.Sprintf("%d%s", val, kind.StatName)
}

// FormatItemDetail 生成 Form 9 的魔魂图标编号与详情文本
func FormatItemDetail(orb *Orb) (int32, string) {
	if orb == nil {
		return FragmentProtoID, ""
	}
	protoID := orb.ProtoID()
	qTag := config.QualityColorTag(orb.Quality)
	qName := config.QualityTierName(orb.Quality)
	if orb.IsExpPill() {
		return protoID, strings.Join([]string{
			orb.Name,
			"*9描述:",
			fmt.Sprintf("*9品质: %s%s", qTag, qName),
			fmt.Sprintf("*0出售可获得%d点魔魂经验", ExpPillValue),
		}, "_")
	}
	lvl := orb.Level
	if lvl <= 0 {
		lvl = 1
	}
	title := fmt.Sprintf("%sLV%d", orb.Name, lvl)
	statText := formatInlineStat(orb)
	sellExp := orb.MohunSellExp()
	var descLine string
	if lvl >= MaxLevel {
		descLine = fmt.Sprintf("*0增加%s，已达满级.出售可获得%d点魔魂经验", statText, sellExp)
	} else {
		needExp := ExpRequiredForQuality(orb.Quality, lvl)
		descLine = fmt.Sprintf("*0增加%s，升级所需魔魂经验：%d.出售可获得%d点魔魂经验", statText, needExp, sellExp)
	}
	return protoID, strings.Join([]string{
		title,
		"*9描述:",
		fmt.Sprintf("*9品质: %s%s", qTag, qName),
		descLine,
	}, "_")
}

// FormatExchangeItemDetail 生成兑换条目的 Form 9 预览图标与详情文本
func FormatExchangeItemDetail(entry ExchangeEntry) (int32, string) {
	qTag := config.QualityColorTag(entry.Quality)
	qName := config.QualityTierName(entry.Quality)
	if entry.IsExpPill {
		return entry.ProtoID, strings.Join([]string{
			entry.Name,
			"*9描述:",
			fmt.Sprintf("*9品质: %s%s", qTag, qName),
			fmt.Sprintf("*0出售可获得%d点魔魂经验.兑换消耗：%d 碎片", ExpPillValue, entry.Cost),
		}, "_")
	}
	orb := &Orb{KindID: entry.KindID, Quality: entry.Quality, Level: 1}
	needExp := ExpRequiredForQuality(entry.Quality, 1)
	return entry.ProtoID, strings.Join([]string{
		fmt.Sprintf("%sLV1", entry.Name),
		"*9描述:",
		fmt.Sprintf("*9品质: %s%s", qTag, qName),
		fmt.Sprintf("*0增加%s，升级所需魔魂经验：%d.兑换消耗：%d 碎片", formatInlineStat(orb), needExp, entry.Cost),
	}, "_")
}

func openDetailPage(s SessionBridge, orb *Orb) {
	if s == nil || orb == nil {
		return
	}
	protoID, desc := FormatItemDetail(orb)
	s.SendItemDetailPacket(protoID, desc)
}

func closePanel(s SessionBridge, st *PanelState, inspect *InspectState) {
	st.Close()
	*inspect = InspectState{}
	s.SendUIFormClose(ui.MohunFormID)
}

func resolveClickedCell(s SessionBridge, st *PanelState, inspect *InspectState, pkt *protocol.Packet, tableID int32, extra int32) (cellIdx int, actionCode int32) {
	cellIdx = -1
	if pkt != nil && len(pkt.Elements) >= 9 {
		if cVal, ok := pkt.GetInteger(8); ok {
			cellIdx = int(cVal)
		}
	}
	if pkt != nil && len(pkt.Elements) >= 7 {
		if aVal, ok := pkt.GetInteger(6); ok {
			actionCode = int32(aVal)
		}
	}
	if tableID == ui.MohunExTable {
		if pkt != nil && len(pkt.Elements) >= 4 {
			if tokVal, ok := pkt.GetInteger(3); ok && tokVal > 0 {
				idx := int(tokVal) - 1 - st.ExchangePage*ExPageSize
				if idx >= 0 && idx < ExPageSize {
					return idx, actionCode
				}
			}
		}
		if cellIdx >= 0 {
			return cellIdx / ui.MohunExTableCols, actionCode
		}
		if extra >= 0 {
			return int(extra) / ui.MohunExTableCols, actionCode
		}
		return -1, actionCode
	}
	if cellIdx < 0 && pkt != nil && len(pkt.Elements) >= 4 {
		if tokVal, ok := pkt.GetInteger(3); ok {
			ms := s.EnsureMohun()
			switch tableID {
			case ui.MohunBagTable:
				_, orbs, fragCount := buildBagCells(ms)
				if tokVal < 0 {
					idx := int(-tokVal) - 1
					if idx >= 0 && idx < fragCount {
						cellIdx = idx
					}
				} else if tokVal > 0 {
					for i, o := range orbs {
						if o != nil && (o.InstanceID == tokVal || int32(o.InstanceID) == int32(tokVal)) {
							cellIdx = i
							break
						}
					}
				}
			case ui.MohunHuntTable:
				_, orbs, fragCount, _ := buildHuntBagCells(ms)
				if tokVal < 0 {
					idx := int(-tokVal) - 1
					if idx >= 0 && idx < fragCount {
						cellIdx = idx
					}
				} else if tokVal > 0 {
					for i, o := range orbs {
						if o != nil && (o.InstanceID == tokVal || int32(o.InstanceID) == int32(tokVal)) {
							cellIdx = i
							break
						}
					}
				}
			case ui.MohunEquipTable:
				if tokVal > 0 {
					ownerMS := ms
					if inspect != nil && inspect.Active {
						if ok, tMS, _, _, _ := s.TargetMohunInfo(inspect.TargetID, inspect.TargetName); ok && tMS != nil {
							ownerMS = tMS
						}
					}
					if ownerMS != nil {
						arr := ownerMS.ActiveEquipArray(st.Tab)
						for i, o := range arr {
							if o != nil && (o.InstanceID == tokVal || int32(o.InstanceID) == int32(tokVal)) {
								cellIdx = i
								break
							}
						}
					}
				}
			}
		}
	}
	if cellIdx < 0 && extra >= 0 {
		cellIdx = int(extra)
	}
	return cellIdx, actionCode
}

func formatSellNotice(sold *Orb, expGain, fragGain int32, ms *System) string {
	if fragGain > 0 {
		return fmt.Sprintf("已卖出【%s】，获得魔魂经验 +%d、魔魂精粹 +%d（当前经验 %d / 精粹 %d）", sold.Name, expGain, fragGain, ms.ExpPool, ms.Fragments)
	}
	return fmt.Sprintf("已卖出【%s】，获得魔魂经验 +%d（当前魔魂经验 %d）", sold.Name, expGain, ms.ExpPool)
}

func formatHuntSellNotice(sold *Orb, expGain, fragGain int32, ms *System) string {
	if fragGain > 0 {
		return fmt.Sprintf("已卖出【%s】，获得魔魂经验 +%d、魔魂碎片 +%d（暂存猎魔背包 %d）", sold.Name, expGain, fragGain, ms.HuntFragments)
	}
	return fmt.Sprintf("已卖出【%s】，获得魔魂经验 +%d（当前魔魂经验 %d）", sold.Name, expGain, ms.ExpPool)
}

func formatHuntCost(tbCost, crystalCost int32) string {
	switch {
	case tbCost > 0 && crystalCost > 0:
		return fmt.Sprintf("%d 通宝 + %d 仙晶", tbCost, crystalCost)
	case tbCost > 0:
		return fmt.Sprintf("%d 通宝", tbCost)
	default:
		return fmt.Sprintf("%d 仙晶", crystalCost)
	}
}

func handleHuntRequest(s SessionBridge, st *PanelState, tier int, count int) {
	if tier < 0 || tier >= len(HuntTierCosts) {
		tier = 0
	}
	if count <= 0 {
		count = 1
	}
	st.PendingHuntConfirm = false
	ms := s.EnsureMohun()
	if ms.HuntBagUsedSlots() >= HuntBagCapacity {
		s.SendNotice(fmt.Sprintf("猎魔临时背包已满（%d格），请先提取到主背包或全部卖出", HuntBagCapacity))
		return
	}

	unitCost := HuntTierCosts[tier]
	totalCost := unitCost * int32(count)
	tb := s.GetTongBao()
	crystals := s.GetCrystals()
	if tb >= totalCost {
		executeHunt(s, st, tier, count, false)
		return
	}
	if tb+crystals < unitCost {
		s.SendNotice(fmt.Sprintf("通宝与仙晶均不足，本次猎魔需要 %d 通宝或仙晶", unitCost))
		return
	}

	availRolls := int((tb + crystals) / unitCost)
	if availRolls > count {
		availRolls = count
	}
	estTotal := int32(availRolls) * unitCost
	useTB := tb
	if useTB > estTotal {
		useTB = estTotal
	}
	needCrystals := estTotal - useTB

	var prompt string
	if count == 1 {
		if useTB > 0 {
			prompt = fmt.Sprintf("通宝不足（当前 %d），是否优先扣除 %d 通宝并用 %d 仙晶抵扣本次猎魔？", tb, useTB, needCrystals)
		} else {
			prompt = fmt.Sprintf("通宝不足，是否使用 %d 仙晶抵扣本次猎魔？", needCrystals)
		}
	} else if availRolls < count {
		if useTB > 0 {
			prompt = fmt.Sprintf("通宝不足（当前 %d），当前余额最多可猎魔 %d 次，是否扣除 %d 通宝并用 %d 仙晶抵扣？", tb, availRolls, useTB, needCrystals)
		} else {
			prompt = fmt.Sprintf("通宝不足，当前余额最多可猎魔 %d 次，是否使用 %d 仙晶抵扣？", availRolls, needCrystals)
		}
	} else if useTB > 0 {
		prompt = fmt.Sprintf("通宝不足（当前 %d），是否扣除 %d 通宝并用 %d 仙晶抵扣本次 %d 次猎魔？", tb, useTB, needCrystals, count)
	} else {
		prompt = fmt.Sprintf("通宝不足，是否使用 %d 仙晶抵扣本次 %d 次猎魔？", needCrystals, count)
	}

	st.PendingHuntConfirm = true
	st.PendingHuntTier = tier
	st.PendingHuntCount = count
	s.SendConfirmDialogPacket(ui.MohunHuntConfirmDialogID, prompt)
}

// HandleHuntCrystalConfirm 处理猎魔仙晶抵扣弹窗确认回调
func HandleHuntCrystalConfirm(s SessionBridge, st *PanelState) {
	if s == nil || st == nil || !st.PendingHuntConfirm {
		return
	}
	tier, count := st.PendingHuntTier, st.PendingHuntCount
	st.PendingHuntConfirm = false
	executeHunt(s, st, tier, count, true)
}

func executeHunt(s SessionBridge, st *PanelState, tier int, count int, allowCrystal bool) {
	if count <= 1 {
		orb, frags, tbCost, crystalCost, err := s.HuntTierWithPayment(tier, rand.Intn(HuntRollBase), rand.Intn(100), allowCrystal)
		if err != nil {
			s.SendNotice(err.Error())
			return
		}
		var gainDesc string
		if frags > 0 {
			gainDesc = fmt.Sprintf("魔魂碎片 x%d", frags)
		} else if orb != nil {
			if orb.IsExpPill() {
				gainDesc = fmt.Sprintf("%s（卖出可得 %d 经验）", orb.Name, orb.MohunSellExp())
			} else {
				gainDesc = fmt.Sprintf("%s（%s）", orb.Name, config.QualityTierName(orb.Quality))
			}
		}
		s.SyncWealth()
		_ = s.SavePlayer()
		s.SendNotice(fmt.Sprintf("猎魔成功！消耗 %s，获得：%s", formatHuntCost(tbCost, crystalCost), gainDesc))
		refreshHuntInPlace(s, st)
		return
	}

	res, err := s.HuntTierBatchPayment(tier, count, allowCrystal)
	if err != nil {
		s.SendNotice(err.Error())
		return
	}
	var immCnt, exqCnt, otherCnt int
	for _, orb := range res.Orbs {
		switch orb.Quality {
		case config.QualityImmortal:
			immCnt++
		case config.QualityExquisite:
			exqCnt++
		default:
			otherCnt++
		}
	}
	parts := make([]string, 0, 5)
	if immCnt > 0 {
		parts = append(parts, fmt.Sprintf("仙品x%d", immCnt))
	}
	if exqCnt > 0 {
		parts = append(parts, fmt.Sprintf("精品x%d", exqCnt))
	}
	if otherCnt > 0 {
		parts = append(parts, fmt.Sprintf("魔魂x%d", otherCnt))
	}
	if res.PillCount > 0 {
		parts = append(parts, fmt.Sprintf("经验丹x%d", res.PillCount))
	}
	if res.TotalFrags > 0 {
		parts = append(parts, fmt.Sprintf("碎片x%d", res.TotalFrags))
	}
	gainDesc := strings.Join(parts, " ")
	if gainDesc == "" {
		gainDesc = "暂无掉落"
	}
	costDesc := formatHuntCost(res.TongBaoCost, res.CrystalCost)
	s.SyncWealth()
	_ = s.SavePlayer()
	if res.StoppedNote != "" {
		s.SendNotice(fmt.Sprintf("连续猎魔 %d 次（消耗 %s），获得：%s（%s）", res.RollsDone, costDesc, gainDesc, res.StoppedNote))
	} else {
		s.SendNotice(fmt.Sprintf("连续猎魔 %d 次成功！消耗 %s，获得：%s", res.RollsDone, costDesc, gainDesc))
	}
	refreshHuntInPlace(s, st)
}

func formatUpgradeNotice(upgraded *Orb, spentExp int32, expPool int32) string {
	return fmt.Sprintf("升级成功！消耗 %d 魔魂经验，【%s】升至 %d 级（剩余魔魂经验 %d）", spentExp, upgraded.Name, upgraded.Level, expPool)
}

func handleInspectUIForm(s SessionBridge, st *PanelState, inspect *InspectState, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if subCmd == 5 {
		st.PageOpen = false
		st.SubView = SubViewMain
		*inspect = InspectState{}
		return
	}

	exists, ms, _, _, _ := s.TargetMohunInfo(inspect.TargetID, inspect.TargetName)
	if resourceID == ui.MohunSoftRight {
		if st.SubView == SubViewDetail {
			if !exists {
				s.SendFloatingNotice("目标玩家已下线或不存在")
				closeInspectPanel(s, st, inspect)
				return
			}
			OpenInspectView(s, st, inspect, inspect.TargetID, inspect.TargetName, inspect.SubTab)
			return
		}
		closeInspectPanel(s, st, inspect)
		return
	}

	if !exists || ms == nil {
		s.SendFloatingNotice("目标玩家已下线或不存在")
		closeInspectPanel(s, st, inspect)
		return
	}

	switch resourceID {
	case ui.MohunInspectTabMohun:
		OpenInspectView(s, st, inspect, inspect.TargetID, inspect.TargetName, ui.MohunInspectTabMohunIdx)
	case ui.MohunInspectTabTalisman:
		OpenInspectView(s, st, inspect, inspect.TargetID, inspect.TargetName, ui.MohunInspectTabTalismanIdx)
	case ui.MohunEquipTable:
		cellIdx, actionCode := resolveClickedCell(s, st, inspect, pkt, ui.MohunEquipTable, extra)
		arr := ms.ActiveEquipArray(TabPlayerIdx)
		if cellIdx < 0 || cellIdx >= EquipSlotCount || arr[cellIdx] == nil {
			s.SendFloatingNotice("该魔魂佩戴槽位为空")
			return
		}
		if actionCode == 1 {
			openDetailPage(s, arr[cellIdx])
		}
	}
}

// HandleUIForm 处理 Form 360/361 魔魂与猎魔界面的全部交互请求
func HandleUIForm(s SessionBridge, st *PanelState, inspect *InspectState, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || st == nil {
		return
	}

	if inspect != nil && inspect.Active {
		handleInspectUIForm(s, st, inspect, pkt, subCmd, resourceID, extra)
		return
	}

	if subCmd == 5 {
		st.Close()
		if inspect != nil {
			*inspect = InspectState{}
		}
		return
	}

	if resourceID == ui.MohunSoftRight {
		st.PendingHuntConfirm = false
		if st.SubView == SubViewDetail {
			if st.SelectedInHunt {
				OpenHuntPage(s, st)
				return
			}
			if st.SelectedInExchange {
				openExchangePageOn(s, st, st.ExchangePage)
				return
			}
		}
		if st.SubView != SubViewMain {
			OpenPanelOnTab(s, st, st.Tab)
			return
		}
		closePanel(s, st, inspect)
		return
	}

	ms := s.EnsureMohun()
	switch resourceID {
	case ui.MohunTabPlayer:
		st.Tab = TabPlayerIdx
		RefreshMainInPlace(s, st)
	case ui.MohunTabPet:
		st.Tab = TabPetIdx
		RefreshMainInPlace(s, st)
	case ui.MohunBtnExpand:
		newCap, cost, err := s.ExpandBag()
		if err != nil {
			s.SendNotice(err.Error())
			return
		}
		s.SyncWealth()
		_ = s.SavePlayer()
		s.SendNotice(fmt.Sprintf("魔魂背包扩容成功！消耗 %d 仙晶，当前容量 %d 格", cost, newCap))
		OpenPanelOnTab(s, st, st.Tab)
	case ui.MohunBtnSellAll:
		count, earned := ms.SellAllLowQuality()
		if count == 0 {
			s.SendNotice("魔魂主背包中没有可卖出的凡品、良品、上品魔魂或魔魂经验丹")
			return
		}
		_ = s.SavePlayer()
		s.SendNotice(fmt.Sprintf("已全部卖出 %d 份低阶魔魂/经验丹，获得魔魂经验 +%d（当前魔魂经验 %d）", count, earned, ms.ExpPool))
		refreshActiveView(s, st)
	case ui.MohunHuntBtnSellAll:
		count, earned, frags, soldExq := ms.SellAllHuntBag()
		if count == 0 {
			s.SendNotice("猎魔临时背包中没有可卖出的低阶或精品魔魂（仙品魔魂需手动单独卖出）")
			return
		}
		_ = s.SavePlayer()
		if soldExq {
			s.SendNotice(fmt.Sprintf("已将临时背包 %d 颗精品魔魂全部卖出，获得魔魂经验 +%d、魔魂碎片 +%d（暂存猎魔背包 %d）", count, earned, frags, ms.HuntFragments))
		} else {
			s.SendNotice(fmt.Sprintf("已将临时背包 %d 份低阶魔魂/经验丹全部卖出，获得魔魂经验 +%d（当前魔魂经验 %d）", count, earned, ms.ExpPool))
		}
		refreshHuntInPlace(s, st)
	case ui.MohunHuntBtnExtract:
		extractedOrbs, extractedFrags, remainingOrbs, err := ms.ExtractAllFromHuntBag()
		if err != nil {
			s.SendNotice(err.Error())
			return
		}
		_ = s.SavePlayer()
		var msgParts []string
		if extractedOrbs > 0 {
			msgParts = append(msgParts, fmt.Sprintf("%d 颗魔魂/经验丹", extractedOrbs))
		}
		if extractedFrags > 0 {
			msgParts = append(msgParts, fmt.Sprintf("%d 魔魂碎片", extractedFrags))
		}
		if remainingOrbs > 0 || ms.HuntFragments > 0 {
			s.SendNotice(fmt.Sprintf("已提取%s到主背包，主背包已满，临时背包还剩 %d 颗魔魂、%d 碎片", strings.Join(msgParts, "和"), remainingOrbs, ms.HuntFragments))
		} else {
			s.SendNotice(fmt.Sprintf("已将%s全部提取到魔魂主背包", strings.Join(msgParts, "和")))
		}
		refreshHuntInPlace(s, st)
	case ui.MohunBtnExchange:
		openExchangePageOn(s, st, 0)
	case ui.MohunExTable:
		cellIdx, actionCode := resolveClickedCell(s, st, inspect, pkt, ui.MohunExTable, extra)
		catalog := ExchangeCatalog()
		catalogIdx := st.ExchangePage*ExPageSize + cellIdx
		if cellIdx < 0 || cellIdx >= ExPageSize || catalogIdx < 0 || catalogIdx >= len(catalog) {
			s.SendNotice("该位置暂无可兑换魔魂")
			return
		}
		st.ExchangeSelectedIdx = catalogIdx
		if actionCode == 2 {
			performCatalogExchange(s, catalogIdx)
			return
		}
		openExchangeDetailPage(s, catalogIdx)
	case ui.MohunExPagePrev:
		if st.SubView != SubViewExchange {
			return
		}
		totalPages := ExchangeTotalPages()
		if totalPages <= 1 {
			return
		}
		if extra > 0 && int(extra) != st.ExchangePage+1 {
			return
		}
		prev := st.ExchangePage - 1
		if prev < 0 {
			prev = totalPages - 1
		}
		openExchangePageOn(s, st, prev)
	case ui.MohunExPageNext:
		if st.SubView != SubViewExchange {
			return
		}
		totalPages := ExchangeTotalPages()
		if totalPages <= 1 {
			return
		}
		if extra > 0 && int(extra) != st.ExchangePage+1 {
			return
		}
		next := (st.ExchangePage + 1) % totalPages
		openExchangePageOn(s, st, next)
	case ui.MohunBtnHunt, ui.LiemoMenuResource:
		OpenHuntPage(s, st)
	case ui.MohunHuntBtnMohun:
		st.PendingHuntConfirm = false
		OpenPanelOnTab(s, st, st.Tab)
	case ui.MohunHuntNpc1, ui.MohunHuntNpc2, ui.MohunHuntNpc3, ui.MohunHuntNpc4:
		st.PendingHuntConfirm = false
		st.HuntTier = int(resourceID - ui.MohunHuntNpc1)
		refreshHuntInPlace(s, st)
		handleHuntRequest(s, st, st.HuntTier, 1)
	case ui.MohunHuntBtnOnce:
		handleHuntRequest(s, st, st.HuntTier, 1)
	case ui.MohunHuntBtnTen:
		handleHuntRequest(s, st, st.HuntTier, HuntBatchCount)
	case ui.MohunBtnSort:
		ms.SortBag()
		_ = s.SavePlayer()
		s.SendNotice("魔魂背包整理完毕")
		RefreshMainInPlace(s, st)
	case ui.MohunEquipTable:
		cellIdx, actionCode := resolveClickedCell(s, st, inspect, pkt, ui.MohunEquipTable, extra)
		arr := ms.ActiveEquipArray(st.Tab)
		if cellIdx < 0 || cellIdx >= EquipSlotCount || arr[cellIdx] == nil {
			s.SendNotice("该魔魂佩戴槽位为空")
			return
		}
		orb := arr[cellIdx]
		switch actionCode {
		case 1:
			unequipped, err := s.UnequipSlot(st.Tab, cellIdx)
			if err != nil {
				s.SendNotice(err.Error())
				return
			}
			s.SyncVitals()
			if st.Tab == TabPetIdx {
				s.SyncActivePetVitals()
			}
			s.SendCharacterAttributesPanel()
			_ = s.SavePlayer()
			s.SendNotice(fmt.Sprintf("已卸下【%s】至魔魂背包", unequipped.Name))
			RefreshMainInPlace(s, st)
		case 2:
			upgraded, spentExp, err := s.UpgradeOrb(st.Tab, true, int64(cellIdx))
			if err != nil {
				s.SendNotice(err.Error())
				return
			}
			s.SyncVitals()
			if st.Tab == TabPetIdx {
				s.SyncActivePetVitals()
			}
			s.SendCharacterAttributesPanel()
			_ = s.SavePlayer()
			s.SendNotice(formatUpgradeNotice(upgraded, spentExp, ms.ExpPool))
			RefreshMainInPlace(s, st)
		case 3:
			openDetailPage(s, orb)
		case 4:
			s.SendNotice("已佩戴中的魔魂无法直接卖出，请先卸下")
		default:
			openDetailPage(s, orb)
		}
	case ui.MohunBagTable:
		cellIdx, actionCode := resolveClickedCell(s, st, inspect, pkt, ui.MohunBagTable, extra)
		_, orbs, fragCount := buildBagCells(ms)
		capSlots := ms.BagCapacity()
		if cellIdx < 0 || cellIdx >= capSlots {
			s.SendNotice("该魔魂背包格为空")
			return
		}
		if cellIdx < fragCount {
			s.SendNotice(fmt.Sprintf("魔魂精粹 x%d：可用于【碎片兑换】买入精品（%d）或仙品（%d）魔魂", ms.Fragments, ExCostExquisite, ExCostImmortal))
			return
		}
		orb := orbs[cellIdx]
		if orb == nil {
			s.SendNotice("该魔魂背包格为空")
			return
		}
		switch actionCode {
		case 1:
			eq, slotPos, err := s.EquipOrb(st.Tab, orb.InstanceID)
			if err != nil {
				s.SendNotice(err.Error())
				return
			}
			s.SyncVitals()
			if st.Tab == TabPetIdx {
				s.SyncActivePetVitals()
			}
			s.SendCharacterAttributesPanel()
			_ = s.SavePlayer()
			s.SendNotice(fmt.Sprintf("已将【%s】佩戴至槽位 %d", eq.Name, slotPos+1))
			refreshActiveView(s, st)
		case 2:
			upgraded, spentExp, err := s.UpgradeOrb(st.Tab, false, orb.InstanceID)
			if err != nil {
				s.SendNotice(err.Error())
				return
			}
			_ = s.SavePlayer()
			s.SendNotice(formatUpgradeNotice(upgraded, spentExp, ms.ExpPool))
			refreshActiveView(s, st)
		case 3:
			openDetailPage(s, orb)
		case 4:
			sold, expGain, fragGain, err := ms.SellOrb(orb.InstanceID)
			if err != nil {
				s.SendNotice(err.Error())
				return
			}
			_ = s.SavePlayer()
			s.SendNotice(formatSellNotice(sold, expGain, fragGain, ms))
			refreshActiveView(s, st)
		default:
			openDetailPage(s, orb)
		}
	case ui.MohunHuntTable:
		cellIdx, actionCode := resolveClickedCell(s, st, inspect, pkt, ui.MohunHuntTable, extra)
		_, orbs, fragCount, fragAmounts := buildHuntBagCells(ms)
		if cellIdx < 0 || cellIdx >= HuntBagCapacity {
			s.SendNotice("该临时背包格为空")
			return
		}
		if cellIdx < fragCount {
			switch actionCode {
			case 1:
				taken, err := ms.ExtractHuntFragments(fragAmounts[cellIdx])
				if err != nil {
					s.SendNotice(err.Error())
					return
				}
				_ = s.SavePlayer()
				s.SendNotice(fmt.Sprintf("已提取 %d 魔魂碎片到魔魂主背包（主背包精粹 %d）", taken, ms.Fragments))
				refreshHuntInPlace(s, st)
			case 4:
				s.SendNotice("魔魂碎片无法卖出，请提取到主背包用于碎片兑换")
			default:
				s.SendNotice(fmt.Sprintf("猎魔暂存魔魂碎片 x%d：提取到主背包后可用于碎片兑换", ms.HuntFragments))
			}
			return
		}
		orb := orbs[cellIdx]
		if orb == nil {
			s.SendNotice("该临时背包格为空")
			return
		}
		switch actionCode {
		case 1:
			extracted, err := ms.ExtractFromHuntBag(orb.InstanceID)
			if err != nil {
				s.SendNotice(err.Error())
				return
			}
			_ = s.SavePlayer()
			s.SendNotice(fmt.Sprintf("已将【%s】提取到魔魂主背包", extracted.Name))
			refreshHuntInPlace(s, st)
		case 4:
			sold, expGain, fragGain, err := ms.SellFromHuntBag(orb.InstanceID)
			if err != nil {
				s.SendNotice(err.Error())
				return
			}
			_ = s.SavePlayer()
			s.SendNotice(formatHuntSellNotice(sold, expGain, fragGain, ms))
			refreshHuntInPlace(s, st)
		default:
			openDetailPage(s, orb)
		}
	}
}
