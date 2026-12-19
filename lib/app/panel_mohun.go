package app

import (
	"fmt"
	"math/rand"
	"strings"
	"sync"

	"tw_wind/config"
	"tw_wind/lib/pet"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	mohunSubViewMain     = 0
	mohunSubViewHunt     = 1
	mohunSubViewExchange = 2
	mohunSubViewDetail   = 3
	mohunSubViewInspect  = 4
)

func FormatMohunExchangeShortAttr(entry MohunExchangeEntry) string {
	if entry.IsExpPill {
		return fmt.Sprintf("经验+%d", MohunExpPillValue)
	}
	orb := &MohunOrb{KindID: entry.KindID, Quality: entry.Quality, Level: 1}
	desc := strings.ReplaceAll(FormatMohunStatDesc(orb), " ", "")
	desc = strings.ReplaceAll(desc, "物理致伤", "物伤")
	desc = strings.ReplaceAll(desc, "法术致伤", "法伤")
	desc = strings.ReplaceAll(desc, "法术格挡", "法挡")
	return desc
}

// MohunExchangeTableFillText 组装碎片兑换四列表格文本，首列带品质流光框并整行绑定菜单 0
func MohunExchangeTableFillText(entries []MohunExchangeEntry, startIdx int) string {
	cells := make([]string, 0, len(entries)*ui.MohunExTableCols)
	for i, entry := range entries {
		colorDigit := strings.TrimPrefix(config.QualityColorTag(entry.Quality), "*")
		if colorDigit == "" {
			colorDigit = "9"
		}
		tok := int64(startIdx + i + 1)
		cells = append(cells,
			formatMohunCellSpec(entry.ProtoID, 0, 0, tok),
			fmt.Sprintf("%s%s@0@%d", colorDigit, entry.Name, tok),
			fmt.Sprintf("%s%s@0@%d", colorDigit, FormatMohunExchangeShortAttr(entry), tok),
			fmt.Sprintf("%s%d@0@%d", colorDigit, entry.Cost, tok),
		)
	}
	return strings.Join(cells, "_@")
}

type mohunInspectSessionState struct {
	active     bool
	targetID   int32
	targetName string
	subTab     int
}

var (
	mohunInspectStateMu sync.Mutex
	mohunInspectStates  = make(map[*GameSession]mohunInspectSessionState)
)

func (s *GameSession) setMohunInspectState(state mohunInspectSessionState) {
	if s == nil {
		return
	}
	mohunInspectStateMu.Lock()
	mohunInspectStates[s] = state
	mohunInspectStateMu.Unlock()
}

func (s *GameSession) getMohunInspectState() (mohunInspectSessionState, bool) {
	if s == nil {
		return mohunInspectSessionState{}, false
	}
	mohunInspectStateMu.Lock()
	state, ok := mohunInspectStates[s]
	mohunInspectStateMu.Unlock()
	if !ok || !state.active {
		return mohunInspectSessionState{}, false
	}
	return state, true
}

func (s *GameSession) clearMohunInspectState() {
	if s == nil {
		return
	}
	mohunInspectStateMu.Lock()
	delete(mohunInspectStates, s)
	mohunInspectStateMu.Unlock()
}

func (s *GameSession) sendMohunNotice(msg string) {
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
}

func formatMohunCellSpec(protoID int32, badge int32, tag int, token int64) string {
	return fmt.Sprintf("#%d@%d@%d@%d", uint32(protoID), badge, tag, token)
}

func formatMohunOrbBagCell(orb *MohunOrb) string {
	return formatMohunCellSpec(orb.ProtoID(), 0, 0, orb.InstanceID)
}

func appendMohunFragmentCells(cells []string, fragments int32, maxSlots int) (int, []int32) {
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
		if stk > MohunFragMaxStack {
			stk = MohunFragMaxStack
		}
		rem -= stk
		cells[idx] = formatMohunCellSpec(MohunFragmentProtoID, stk, 0, int64(-(idx + 1)))
		take := stk
		if idx == maxSlots-1 && rem > 0 {
			take += rem
		}
		fragAmounts = append(fragAmounts, take)
		idx++
	}
	return idx, fragAmounts
}

// buildMohunBagCells 构建魔魂背包网格，碎片按 99 叠堆置前，超出上限时优先保留魔魂格
func (s *GameSession) buildMohunBagCells() (cells []string, orbs []*MohunOrb, fragCellCount int) {
	ms := s.player.EnsureMohun()
	totalCap := s.player.MohunBagCapacity()
	cells = make([]string, totalCap)
	orbs = make([]*MohunOrb, totalCap)

	orbCount := mohunBagOrbCount(ms)
	if orbCount > totalCap {
		orbCount = totalCap
	}
	idx, _ := appendMohunFragmentCells(cells, ms.Fragments, totalCap-orbCount)
	fragCellCount = idx

	for _, orb := range ms.Bag {
		if orb == nil || idx >= totalCap {
			continue
		}
		orbs[idx] = orb
		cells[idx] = formatMohunOrbBagCell(orb)
		idx++
	}

	for idx < totalCap {
		cells[idx] = "&"
		idx++
	}
	return cells, orbs, fragCellCount
}

// buildMohunHuntBagCells 构建猎魔临时背包 24 格内容与实例映射
func (s *GameSession) buildMohunHuntBagCells() (cells []string, orbs []*MohunOrb, fragCellCount int, fragAmounts []int32) {
	ms := s.player.EnsureMohun()
	cells = make([]string, MohunHuntBagCapacity)
	orbs = make([]*MohunOrb, MohunHuntBagCapacity)

	orbCount := mohunSliceOrbCount(ms.HuntBag)
	if orbCount > MohunHuntBagCapacity {
		orbCount = MohunHuntBagCapacity
	}
	idx, fragAmounts := appendMohunFragmentCells(cells, ms.HuntFragments, MohunHuntBagCapacity-orbCount)
	fragCellCount = idx

	for _, orb := range ms.HuntBag {
		if orb == nil || idx >= MohunHuntBagCapacity {
			continue
		}
		lvlBadge := int32(orb.Level)
		if lvlBadge <= 0 {
			lvlBadge = 1
		}
		orbs[idx] = orb
		cells[idx] = formatMohunCellSpec(orb.ProtoID(), lvlBadge, 0, orb.InstanceID)
		idx++
	}
	for idx < MohunHuntBagCapacity {
		cells[idx] = "&"
		idx++
	}
	return cells, orbs, fragCellCount, fragAmounts
}

// OpenMohunPanel 打开魔魂主界面（Form 360）
func (s *GameSession) OpenMohunPanel() bool {
	return s.OpenMohunPanelOnTab(mohunTabPlayerIdx)
}

// OpenMohunPanelOnTab 按指定页签（0人物、1宠物）打开魔魂界面（Form 360）
func (s *GameSession) OpenMohunPanelOnTab(tab int) bool {
	if s == nil || s.player == nil {
		return false
	}
	if tab != mohunTabPetIdx {
		tab = mohunTabPlayerIdx
	}

	s.closeMutuallyExclusivePanels()
	s.mohunUI.pageOpen = true
	s.mohunUI.tab = tab
	s.mohunUI.subView = mohunSubViewMain
	s.mohunUI.selectedInHunt = false
	s.mohunUI.selectedInExchange = false
	s.mohunUI.pendingHuntConfirm = false

	ms := s.player.EnsureMohun()
	bagRows := 1 + int(ms.ExpandCount)

	uiBytes := ui.BuildMohunMainUI(bagRows, s.mohunUI.tab)
	s.sendUIFormOpen(ui.MohunFormID, "360.ui", uiBytes, ui.MohunBagPopupMenuSpec, ui.MohunEquipPopupMenuSpec)
	_ = s.SendPacket(ui.MohunMainFlagsPacket(s.mohunUI.tab))
	s.refreshMohunMainInPlace()
	return true
}

// resolveMohunPetModelID 获取目标角色在宠物魔魂页签展示的宠物造型编号
func resolveMohunPetModelID(target *Player) int32 {
	if target == nil {
		return pet.DefaultModelID
	}
	target.mu.RLock()
	defer target.mu.RUnlock()
	for _, entry := range target.Pets {
		if entry != nil && entry.Active && entry.ModelID > 0 {
			return entry.ModelID
		}
	}
	for _, entry := range target.Pets {
		if entry != nil && entry.ModelID > 0 {
			return entry.ModelID
		}
	}
	return pet.DefaultModelID
}

func (s *GameSession) refreshMohunAvatarAndEquip(target *Player, tab int, readOnly bool) {
	if target == nil {
		return
	}
	ms := target.EnsureMohun()
	if tab == mohunTabPetIdx {
		petModelID := resolveMohunPetModelID(target)
		// 末位传 0 让客户端清空旧人物纸娃娃与光环并按宠物造型渲染动画
		s.sendUIText(ui.MohunAvatarWidget, fmt.Sprintf("^%d@0@0@0", petModelID))
	} else if readOnly {
		spriteID := target.SpriteID
		if spriteID <= 0 {
			spriteID = 100411
		}
		// 末位传 0 让客户端按目标造型创建独立纸娃娃基底，再叠加 1603 SubCmd 3 装备外观
		s.sendUIText(ui.MohunAvatarWidget, fmt.Sprintf("^%d@0@0@0", spriteID))
	} else {
		s.sendUIText(ui.MohunAvatarWidget, "^0@0@0@1")
	}

	equipArr := ms.activeEquipArray(tab)
	equipCells := make([]string, MohunEquipSlotCount)
	cellTag := 1
	if readOnly {
		// 触发客户端弹出“查看”菜单（upID = 0）
		cellTag = 0
	}
	for i := 0; i < MohunEquipSlotCount; i++ {
		orb := equipArr[i]
		if orb == nil {
			equipCells[i] = "&"
			continue
		}
		equipCells[i] = formatMohunCellSpec(orb.ProtoID(), 0, cellTag, orb.InstanceID)
	}
	s.sendUIText(ui.MohunEquipTable, strings.Join(equipCells, "_@"))

	if readOnly && tab != mohunTabPetIdx {
		if appearPkt := newSeePlayerEquipPhotoPacket(target); appearPkt != nil {
			_ = s.SendPacket(appearPkt)
		}
	}
}

func (s *GameSession) refreshMohunMainInPlace() {
	if s.player == nil {
		return
	}
	s.sendUIText(ui.MohunFormBase, "魔魂_@操作_@返回")
	if s.mohunUI.tab == mohunTabPetIdx {
		s.sendUIText(ui.MohunTabPlayer, "0人物")
		s.sendUIText(ui.MohunTabPet, "6宠物")
	} else {
		s.sendUIText(ui.MohunTabPlayer, "6人物")
		s.sendUIText(ui.MohunTabPet, "0宠物")
	}
	s.refreshMohunAvatarAndEquip(s.player, s.mohunUI.tab, false)

	bagCells, _, _ := s.buildMohunBagCells()
	s.sendUIText(ui.MohunBagTable, strings.Join(bagCells, "_@"))
}

func formatSeePlayerTalismanNoticeText(target *Player) string {
	if target == nil {
		return ""
	}
	lines := []string{
		fmt.Sprintf("*9【%s】法宝系统", target.Name),
	}
	var talisman *Item
	if target.Equipment != nil {
		target.Equipment.mu.RLock()
		talisman = target.Equipment.Slots[int16(EquipSlotTalisman)]
		target.Equipment.mu.RUnlock()
	}
	if talisman != nil {
		lines = append(lines, fmt.Sprintf("*9当前佩戴：*5%s（%d品 %d级 %d孔）", talisman.Name, talisman.Quality, talisman.RequiredLevel, talisman.SocketCount))
	} else {
		lines = append(lines, "*9当前佩戴：*0暂未佩戴法宝")
	}
	lines = append(lines, "*9系统说明：*0法宝养成与详细法宝系统暂未实现，敬请期待。")
	return strings.Join(lines, "_")
}

func (s *GameSession) refreshMohunInspectInPlace(target *Player, inspectSubTab int) {
	if target == nil {
		return
	}
	s.sendUIText(ui.MohunFormBase, "法宝魔魂_@_@返回")
	if inspectSubTab == ui.MohunInspectTabTalismanIdx {
		s.sendUIText(ui.MohunInspectTabMohun, "0魔魂")
		s.sendUIText(ui.MohunInspectTabTalisman, "6法宝")
		s.sendUIText(ui.MohunSubBody, formatSeePlayerTalismanNoticeText(target))
		return
	}
	s.sendUIText(ui.MohunInspectTabMohun, "6魔魂")
	s.sendUIText(ui.MohunInspectTabTalisman, "0法宝")
	s.refreshMohunAvatarAndEquip(target, mohunTabPlayerIdx, true)
}

func (s *GameSession) openMohunInspectView(target *Player, inspectSubTab int) bool {
	if s == nil || s.player == nil || target == nil {
		return false
	}
	if inspectSubTab != ui.MohunInspectTabTalismanIdx {
		inspectSubTab = ui.MohunInspectTabMohunIdx
	}

	s.mohunUI.pageOpen = true
	s.mohunUI.tab = mohunTabPlayerIdx
	s.mohunUI.subView = mohunSubViewInspect
	s.mohunUI.selectedInHunt = false
	s.mohunUI.selectedInExchange = false
	s.mohunUI.pendingHuntConfirm = false
	s.setMohunInspectState(mohunInspectSessionState{
		active:     true,
		targetID:   target.CharID,
		targetName: target.Name,
		subTab:     inspectSubTab,
	})

	uiBytes := ui.BuildMohunInspectUI(inspectSubTab)
	if inspectSubTab == ui.MohunInspectTabMohunIdx {
		s.sendUIFormOpen(ui.MohunFormID, "360.ui", uiBytes, "查看@1")
	} else {
		s.sendUIFormOpen(ui.MohunFormID, "360.ui", uiBytes)
	}

	_ = s.SendPacket(ui.MohunInspectFlagsPacket(inspectSubTab))
	s.refreshMohunInspectInPlace(target, inspectSubTab)
	return true
}

// OpenSeePlayerMohunPanel 以只读模式打开目标玩家的法宝魔魂（Form 360），保留 Form 18 在栈底以便叠加 1603 外观
func (s *GameSession) OpenSeePlayerMohunPanel(target *Player) bool {
	return s.openMohunInspectView(target, ui.MohunInspectTabMohunIdx)
}

func (s *GameSession) closeMohunInspectPanel() {
	s.mohunUI.close()
	s.clearMohunInspectState()
	s.sendUIFormClose(ui.MohunFormID)
}

func (s *GameSession) refreshMohunHuntInPlace() {
	if s.player == nil {
		return
	}
	tier := s.mohunUI.huntTier
	if tier < 0 || tier >= len(MohunHuntTierCosts) {
		tier = 0
		s.mohunUI.huntTier = 0
	}
	s.sendUIText(ui.MohunFormBase, "猎魔_@操作_@返回")

	costIDs := [4]int32{ui.MohunHuntCost1, ui.MohunHuntCost2, ui.MohunHuntCost3, ui.MohunHuntCost4}
	for i, cid := range costIDs {
		if i == tier {
			s.sendUIText(cid, fmt.Sprintf("5%d", MohunHuntTierCosts[i]))
		} else {
			s.sendUIText(cid, fmt.Sprintf("0%d", MohunHuntTierCosts[i]))
		}
	}
	s.sendUIText(ui.MohunHuntTongBaoLabel, fmt.Sprintf("0当前通宝：%d", s.player.GetTongBao()))

	huntCells, _, _, _ := s.buildMohunHuntBagCells()
	s.sendUIText(ui.MohunHuntTable, strings.Join(huntCells, "_@"))
}

func (s *GameSession) refreshActiveMohunView() {
	if s.mohunUI.subView == mohunSubViewHunt {
		s.refreshMohunHuntInPlace()
		return
	}
	s.refreshMohunMainInPlace()
}

// OpenMohunHuntPage 打开猎魔界面（Form 360，菜单 361000）
func (s *GameSession) OpenMohunHuntPage() bool {
	if s == nil || s.player == nil {
		return false
	}
	s.closeMutuallyExclusivePanels()
	s.mohunUI.pageOpen = true
	s.mohunUI.subView = mohunSubViewHunt
	s.mohunUI.selectedInHunt = false
	s.mohunUI.selectedInExchange = false
	s.mohunUI.pendingHuntConfirm = false
	if s.mohunUI.huntTier < 0 || s.mohunUI.huntTier >= len(MohunHuntTierCosts) {
		s.mohunUI.huntTier = 0
	}

	uiBytes := ui.BuildMohunHuntUI(MohunHuntPortraitIDs, MohunHuntTierCosts)
	s.sendUIFormOpen(ui.MohunFormID, "360.ui", uiBytes, ui.MohunHuntPopupMenuSpec)

	_ = s.SendPacket(ui.MohunHuntFlagsPacket())
	s.refreshMohunHuntInPlace()
	return true
}

func (s *GameSession) openMohunExchangePage() {
	s.openMohunExchangePageOn(0)
}

func (s *GameSession) openMohunExchangePageOn(page int) {
	if s.player == nil {
		return
	}
	catalog := MohunExchangeCatalog()
	totalPages := MohunExchangeTotalPages()
	if totalPages <= 0 {
		totalPages = 1
	}
	if page < 0 {
		page = 0
	} else if page >= totalPages {
		page = totalPages - 1
	}

	start := page * MohunExPageSize
	end := start + MohunExPageSize
	if end > len(catalog) {
		end = len(catalog)
	}
	var rows []MohunExchangeEntry
	if start >= 0 && start < end {
		rows = catalog[start:end]
	}

	s.mohunUI.pageOpen = true
	s.mohunUI.subView = mohunSubViewExchange
	s.mohunUI.selectedInHunt = false
	s.mohunUI.selectedInExchange = false
	s.mohunUI.exchangePage = page
	if len(rows) > 0 {
		s.mohunUI.exchangeSelectedIdx = start
	} else {
		s.mohunUI.exchangeSelectedIdx = 0
	}

	uiBytes := ui.BuildMohunExchangeUI(len(rows))
	s.sendUIFormOpen(ui.MohunFormID, "360.ui", uiBytes, ui.MohunExchangePopupMenuSpec)

	s.sendUIText(ui.MohunFormBase, fmt.Sprintf("碎片兑换_@操作_@返回_@%d/%d", page+1, totalPages))
	if len(rows) > 0 {
		s.sendUIText(ui.MohunExTable, MohunExchangeTableFillText(rows, start))
	}
	_ = s.SendPacket(ui.MohunExchangeFlagsPacket(len(rows) > 0))
}

func (s *GameSession) openMohunExchangeDetailPage(catalogIdx int) {
	if s.player == nil {
		return
	}
	catalog := MohunExchangeCatalog()
	if catalogIdx < 0 || catalogIdx >= len(catalog) {
		return
	}
	protoID, desc := FormatMohunExchangeItemDetail(catalog[catalogIdx])
	resPkt := protocol.NewPacket(protocol.OpItemDetail)
	resPkt.AddByte(1)
	resPkt.AddInt(protoID)
	resPkt.AddString(desc)
	_ = s.SendPacket(resPkt)
}

func (s *GameSession) performMohunCatalogExchange(catalogIdx int) bool {
	orb, cost, err := s.player.ExchangeMohunByCatalogIndex(catalogIdx)
	if err != nil {
		s.sendMohunNotice(err.Error())
		return false
	}
	ms := s.player.EnsureMohun()
	_ = s.SavePlayer()
	if orb.IsExpPill() {
		s.sendMohunNotice(fmt.Sprintf("消耗 %d 魔魂碎片买入【%s】成功（剩余碎片 %d）", cost, orb.Name, ms.Fragments))
	} else {
		s.sendMohunNotice(fmt.Sprintf("消耗 %d 魔魂碎片买入%s【%s】成功（剩余碎片 %d）", cost, config.QualityTierName(orb.Quality), orb.Name, ms.Fragments))
	}
	return true
}

// FormatMohunStatDesc 格式化单颗魔魂的属性文本
func FormatMohunStatDesc(orb *MohunOrb) string {
	if orb == nil {
		return "无"
	}
	kind, ok := FindMohunKind(orb.KindID)
	if !ok {
		return "无"
	}
	val := orb.StatValue()
	if kind.IsPercent {
		if val%100 == 0 {
			return fmt.Sprintf("%s +%d%%", kind.StatName, val/100)
		}
		if val%10 == 0 {
			return fmt.Sprintf("%s +%.1f%%", kind.StatName, float64(val)/100.0)
		}
		return fmt.Sprintf("%s +%.2f%%", kind.StatName, float64(val)/100.0)
	}
	return fmt.Sprintf("%s +%d", kind.StatName, val)
}

func formatMohunInlineStat(orb *MohunOrb) string {
	if orb == nil {
		return ""
	}
	kind, ok := FindMohunKind(orb.KindID)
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

// FormatMohunItemDetail 生成 Form 9（OpItemDetail 1032）的魔魂图标编号与详情文本
func FormatMohunItemDetail(orb *MohunOrb) (int32, string) {
	if orb == nil {
		return MohunFragmentProtoID, ""
	}
	protoID := orb.ProtoID()
	qTag := config.QualityColorTag(orb.Quality)
	qName := config.QualityTierName(orb.Quality)
	if orb.IsExpPill() {
		return protoID, strings.Join([]string{
			orb.Name,
			"*9描述:",
			fmt.Sprintf("*9品质: %s%s", qTag, qName),
			fmt.Sprintf("*0出售可获得%d点魔魂经验", MohunExpPillValue),
		}, "_")
	}
	lvl := orb.Level
	if lvl <= 0 {
		lvl = 1
	}
	title := fmt.Sprintf("%sLV%d", orb.Name, lvl)
	statText := formatMohunInlineStat(orb)
	sellExp := orb.MohunSellExp()
	var descLine string
	if lvl >= MohunMaxLevel {
		descLine = fmt.Sprintf("*0增加%s，已达满级.出售可获得%d点魔魂经验", statText, sellExp)
	} else {
		needExp := MohunExpRequiredForQuality(orb.Quality, lvl)
		descLine = fmt.Sprintf("*0增加%s，升级所需魔魂经验：%d.出售可获得%d点魔魂经验", statText, needExp, sellExp)
	}
	return protoID, strings.Join([]string{
		title,
		"*9描述:",
		fmt.Sprintf("*9品质: %s%s", qTag, qName),
		descLine,
	}, "_")
}

// FormatMohunExchangeItemDetail 生成兑换条目的 Form 9 预览图标与详情文本
func FormatMohunExchangeItemDetail(entry MohunExchangeEntry) (int32, string) {
	qTag := config.QualityColorTag(entry.Quality)
	qName := config.QualityTierName(entry.Quality)
	if entry.IsExpPill {
		return entry.ProtoID, strings.Join([]string{
			entry.Name,
			"*9描述:",
			fmt.Sprintf("*9品质: %s%s", qTag, qName),
			fmt.Sprintf("*0出售可获得%d点魔魂经验.兑换消耗：%d 碎片", MohunExpPillValue, entry.Cost),
		}, "_")
	}
	orb := &MohunOrb{KindID: entry.KindID, Quality: entry.Quality, Level: 1}
	needExp := MohunExpRequiredForQuality(entry.Quality, 1)
	return entry.ProtoID, strings.Join([]string{
		fmt.Sprintf("%sLV1", entry.Name),
		"*9描述:",
		fmt.Sprintf("*9品质: %s%s", qTag, qName),
		fmt.Sprintf("*0增加%s，升级所需魔魂经验：%d.兑换消耗：%d 碎片", formatMohunInlineStat(orb), needExp, entry.Cost),
	}, "_")
}

func (s *GameSession) openMohunDetailPage(orb *MohunOrb, equipped bool, slotIdx int) {
	s.openMohunDetailPageFrom(orb, equipped, slotIdx, false)
}

func (s *GameSession) openMohunDetailPageFrom(orb *MohunOrb, equipped bool, slotIdx int, fromHunt bool) {
	if s.player == nil || orb == nil {
		return
	}
	protoID, desc := FormatMohunItemDetail(orb)
	resPkt := protocol.NewPacket(protocol.OpItemDetail)
	resPkt.AddByte(1)
	resPkt.AddInt(protoID)
	resPkt.AddString(desc)
	_ = s.SendPacket(resPkt)
}

func (s *GameSession) closeMohunPanel() {
	s.mohunUI.close()
	s.clearMohunInspectState()
	s.sendUIFormClose(ui.MohunFormID)
}

func (s *GameSession) resolveClickedMohunCell(pkt *protocol.Packet, tableID int32, extra int32) (cellIdx int, actionCode int32) {
	cellIdx = -1
	if len(pkt.Elements) >= 9 {
		if cVal, ok := pkt.GetInteger(8); ok {
			cellIdx = int(cVal)
		}
	}
	if len(pkt.Elements) >= 7 {
		if aVal, ok := pkt.GetInteger(6); ok {
			actionCode = int32(aVal)
		}
	}
	if tableID == ui.MohunExTable {
		if len(pkt.Elements) >= 4 {
			if tokVal, ok := pkt.GetInteger(3); ok && tokVal > 0 {
				idx := int(tokVal) - 1 - s.mohunUI.exchangePage*MohunExPageSize
				if idx >= 0 && idx < MohunExPageSize {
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
	if cellIdx < 0 && len(pkt.Elements) >= 4 {
		if tokVal, ok := pkt.GetInteger(3); ok {
			switch tableID {
			case ui.MohunBagTable:
				_, orbs, fragCount := s.buildMohunBagCells()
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
				_, orbs, fragCount, _ := s.buildMohunHuntBagCells()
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
					owner := s.player
					if inspectState, ok := s.getMohunInspectState(); ok {
						if t := s.resolveInspectTargetPlayer(inspectState.targetID, inspectState.targetName); t != nil {
							owner = t
						}
					}
					if owner != nil {
						arr := owner.EnsureMohun().activeEquipArray(s.mohunUI.tab)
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

func formatMohunSellNotice(sold *MohunOrb, expGain, fragGain int32, ms *MohunSystem) string {
	if fragGain > 0 {
		return fmt.Sprintf("已卖出【%s】，获得魔魂经验 +%d、魔魂精粹 +%d（当前经验 %d / 精粹 %d）", sold.Name, expGain, fragGain, ms.ExpPool, ms.Fragments)
	}
	return fmt.Sprintf("已卖出【%s】，获得魔魂经验 +%d（当前魔魂经验 %d）", sold.Name, expGain, ms.ExpPool)
}

func formatMohunHuntSellNotice(sold *MohunOrb, expGain, fragGain int32, ms *MohunSystem) string {
	if fragGain > 0 {
		return fmt.Sprintf("已卖出【%s】，获得魔魂经验 +%d、魔魂碎片 +%d（暂存猎魔背包 %d）", sold.Name, expGain, fragGain, ms.HuntFragments)
	}
	return fmt.Sprintf("已卖出【%s】，获得魔魂经验 +%d（当前魔魂经验 %d）", sold.Name, expGain, ms.ExpPool)
}

func formatMohunHuntCost(tbCost, crystalCost int32) string {
	switch {
	case tbCost > 0 && crystalCost > 0:
		return fmt.Sprintf("%d 通宝 + %d 仙晶", tbCost, crystalCost)
	case tbCost > 0:
		return fmt.Sprintf("%d 通宝", tbCost)
	default:
		return fmt.Sprintf("%d 仙晶", crystalCost)
	}
}

func (s *GameSession) sendMohunHuntCrystalConfirmDialog(prompt string) {
	pkt := protocol.NewPacket(protocol.OpNPCDialog)
	pkt.AddByte(4)
	pkt.AddInt(ui.MohunHuntConfirmDialogID)
	pkt.AddString(prompt)
	_ = s.SendPacket(pkt)
}

func (s *GameSession) handleMohunHuntRequest(tier int, count int) {
	if tier < 0 || tier >= len(MohunHuntTierCosts) {
		tier = 0
	}
	if count <= 0 {
		count = 1
	}
	s.mohunUI.pendingHuntConfirm = false
	if s.player.MohunHuntBagUsedSlots() >= MohunHuntBagCapacity {
		s.sendMohunNotice(fmt.Sprintf("猎魔临时背包已满（%d格），请先提取到主背包或全部卖出", MohunHuntBagCapacity))
		return
	}

	unitCost := MohunHuntTierCosts[tier]
	totalCost := unitCost * int32(count)
	tb := s.player.GetTongBao()
	crystals := s.player.GetCrystals()
	if tb >= totalCost {
		s.executeMohunHunt(tier, count, false)
		return
	}
	if tb+crystals < unitCost {
		s.sendMohunNotice(fmt.Sprintf("通宝与仙晶均不足，本次猎魔需要 %d 通宝或仙晶", unitCost))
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

	s.mohunUI.pendingHuntConfirm = true
	s.mohunUI.pendingHuntTier = tier
	s.mohunUI.pendingHuntCount = count
	s.sendMohunHuntCrystalConfirmDialog(prompt)
}

func (s *GameSession) handleMohunHuntCrystalConfirm() {
	if !s.mohunUI.pendingHuntConfirm || s.player == nil {
		return
	}
	tier, count := s.mohunUI.pendingHuntTier, s.mohunUI.pendingHuntCount
	s.mohunUI.pendingHuntConfirm = false
	s.executeMohunHunt(tier, count, true)
}

func (s *GameSession) executeMohunHunt(tier int, count int, allowCrystal bool) {
	if count <= 1 {
		orb, frags, tbCost, crystalCost, err := s.player.HuntMohunTierWithPayment(tier, rand.Intn(MohunHuntRollBase), rand.Intn(100), allowCrystal)
		if err != nil {
			s.sendMohunNotice(err.Error())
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
		s.sendMohunNotice(fmt.Sprintf("猎魔成功！消耗 %s，获得：%s", formatMohunHuntCost(tbCost, crystalCost), gainDesc))
		s.refreshMohunHuntInPlace()
		return
	}

	res, err := s.player.HuntMohunTierBatchPayment(tier, count, allowCrystal)
	if err != nil {
		s.sendMohunNotice(err.Error())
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
	costDesc := formatMohunHuntCost(res.TongBaoCost, res.CrystalCost)
	s.SyncWealth()
	_ = s.SavePlayer()
	if res.StoppedNote != "" {
		s.sendMohunNotice(fmt.Sprintf("连续猎魔 %d 次（消耗 %s），获得：%s（%s）", res.RollsDone, costDesc, gainDesc, res.StoppedNote))
	} else {
		s.sendMohunNotice(fmt.Sprintf("连续猎魔 %d 次成功！消耗 %s，获得：%s", res.RollsDone, costDesc, gainDesc))
	}
	s.refreshMohunHuntInPlace()
}

func formatMohunUpgradeNotice(upgraded *MohunOrb, spentExp int32, expPool int32) string {
	return fmt.Sprintf("升级成功！消耗 %d 魔魂经验，【%s】升至 %d 级（剩余魔魂经验 %d）", spentExp, upgraded.Name, upgraded.Level, expPool)
}

func (s *GameSession) handleMohunInspectUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32, state mohunInspectSessionState) {
	if subCmd == 5 {
		s.mohunUI.pageOpen = false
		s.mohunUI.subView = mohunSubViewMain
		s.clearMohunInspectState()
		return
	}

	target := s.resolveInspectTargetPlayer(state.targetID, state.targetName)
	if resourceID == ui.MohunSoftRight {
		if s.mohunUI.subView == mohunSubViewDetail {
			if target == nil {
				s.SendFloatingNotice("目标玩家已下线或不存在")
				s.closeMohunInspectPanel()
				return
			}
			s.openMohunInspectView(target, state.subTab)
			return
		}
		s.closeMohunInspectPanel()
		return
	}

	if target == nil {
		s.SendFloatingNotice("目标玩家已下线或不存在")
		s.closeMohunInspectPanel()
		return
	}

	switch resourceID {
	case ui.MohunInspectTabMohun:
		s.openMohunInspectView(target, ui.MohunInspectTabMohunIdx)
	case ui.MohunInspectTabTalisman:
		s.openMohunInspectView(target, ui.MohunInspectTabTalismanIdx)
	case ui.MohunEquipTable:
		cellIdx, actionCode := s.resolveClickedMohunCell(pkt, ui.MohunEquipTable, extra)
		arr := target.EnsureMohun().activeEquipArray(mohunTabPlayerIdx)
		if cellIdx < 0 || cellIdx >= MohunEquipSlotCount || arr[cellIdx] == nil {
			s.SendFloatingNotice("该魔魂佩戴槽位为空")
			return
		}
		if actionCode == 1 {
			s.openMohunDetailPage(arr[cellIdx], true, cellIdx)
		}
	}
}

func (s *GameSession) handleMohunUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}

	if inspectState, ok := s.getMohunInspectState(); ok {
		s.handleMohunInspectUIForm(pkt, subCmd, resourceID, extra, inspectState)
		return
	}

	if subCmd == 5 {
		s.mohunUI.close()
		s.clearMohunInspectState()
		return
	}

	if resourceID == ui.MohunSoftRight {
		s.mohunUI.pendingHuntConfirm = false
		if s.mohunUI.subView == mohunSubViewDetail {
			if s.mohunUI.selectedInHunt {
				s.OpenMohunHuntPage()
				return
			}
			if s.mohunUI.selectedInExchange {
				s.openMohunExchangePageOn(s.mohunUI.exchangePage)
				return
			}
		}
		if s.mohunUI.subView != mohunSubViewMain {
			s.OpenMohunPanelOnTab(s.mohunUI.tab)
			return
		}
		s.closeMohunPanel()
		return
	}

	switch resourceID {
	case ui.MohunTabPlayer:
		s.mohunUI.tab = mohunTabPlayerIdx
		s.refreshMohunMainInPlace()
		return
	case ui.MohunTabPet:
		s.mohunUI.tab = mohunTabPetIdx
		s.refreshMohunMainInPlace()
		return
	case ui.MohunBtnExpand:
		newCap, cost, err := s.player.ExpandMohunBag()
		if err != nil {
			s.sendMohunNotice(err.Error())
			return
		}
		s.SyncWealth()
		_ = s.SavePlayer()
		s.sendMohunNotice(fmt.Sprintf("魔魂背包扩容成功！消耗 %d 仙晶，当前容量 %d 格", cost, newCap))
		s.OpenMohunPanelOnTab(s.mohunUI.tab)
		return
	case ui.MohunBtnSellAll:
		count, earned := s.player.SellAllLowQualityMohun()
		if count == 0 {
			s.sendMohunNotice("魔魂主背包中没有可卖出的凡品、良品、上品魔魂或魔魂经验丹")
			return
		}
		_ = s.SavePlayer()
		s.sendMohunNotice(fmt.Sprintf("已全部卖出 %d 份低阶魔魂/经验丹，获得魔魂经验 +%d（当前魔魂经验 %d）", count, earned, s.player.EnsureMohun().ExpPool))
		s.refreshActiveMohunView()
		return
	case ui.MohunHuntBtnSellAll:
		count, earned, frags, soldExq := s.player.SellAllHuntBag()
		if count == 0 {
			s.sendMohunNotice("猎魔临时背包中没有可卖出的低阶或精品魔魂（仙品魔魂需手动单独卖出）")
			return
		}
		_ = s.SavePlayer()
		ms := s.player.EnsureMohun()
		if soldExq {
			s.sendMohunNotice(fmt.Sprintf("已将临时背包 %d 颗精品魔魂全部卖出，获得魔魂经验 +%d、魔魂碎片 +%d（暂存猎魔背包 %d）", count, earned, frags, ms.HuntFragments))
		} else {
			s.sendMohunNotice(fmt.Sprintf("已将临时背包 %d 份低阶魔魂/经验丹全部卖出，获得魔魂经验 +%d（当前魔魂经验 %d）", count, earned, ms.ExpPool))
		}
		s.refreshMohunHuntInPlace()
		return
	case ui.MohunHuntBtnExtract:
		extractedOrbs, extractedFrags, remainingOrbs, err := s.player.ExtractAllFromHuntBag()
		if err != nil {
			s.sendMohunNotice(err.Error())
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
		ms := s.player.EnsureMohun()
		if remainingOrbs > 0 || ms.HuntFragments > 0 {
			s.sendMohunNotice(fmt.Sprintf("已提取%s到主背包，主背包已满，临时背包还剩 %d 颗魔魂、%d 碎片", strings.Join(msgParts, "和"), remainingOrbs, ms.HuntFragments))
		} else {
			s.sendMohunNotice(fmt.Sprintf("已将%s全部提取到魔魂主背包", strings.Join(msgParts, "和")))
		}
		s.refreshMohunHuntInPlace()
		return
	case ui.MohunBtnExchange:
		s.openMohunExchangePage()
		return
	case ui.MohunExTable:
		cellIdx, actionCode := s.resolveClickedMohunCell(pkt, ui.MohunExTable, extra)
		catalog := MohunExchangeCatalog()
		catalogIdx := s.mohunUI.exchangePage*MohunExPageSize + cellIdx
		if cellIdx < 0 || cellIdx >= MohunExPageSize || catalogIdx < 0 || catalogIdx >= len(catalog) {
			s.sendMohunNotice("该位置暂无可兑换魔魂")
			return
		}
		s.mohunUI.exchangeSelectedIdx = catalogIdx
		if actionCode == 2 {
			s.performMohunCatalogExchange(catalogIdx)
			return
		}
		s.openMohunExchangeDetailPage(catalogIdx)
		return
	case ui.MohunExPagePrev:
		if s.mohunUI.subView != mohunSubViewExchange {
			return
		}
		totalPages := MohunExchangeTotalPages()
		if totalPages <= 1 {
			return
		}
		// 忽略旧客户端同帧连发两次翻页包时携带过期页码的重复请求
		if extra > 0 && int(extra) != s.mohunUI.exchangePage+1 {
			return
		}
		prev := s.mohunUI.exchangePage - 1
		if prev < 0 {
			prev = totalPages - 1
		}
		s.openMohunExchangePageOn(prev)
		return
	case ui.MohunExPageNext:
		if s.mohunUI.subView != mohunSubViewExchange {
			return
		}
		totalPages := MohunExchangeTotalPages()
		if totalPages <= 1 {
			return
		}
		if extra > 0 && int(extra) != s.mohunUI.exchangePage+1 {
			return
		}
		next := (s.mohunUI.exchangePage + 1) % totalPages
		s.openMohunExchangePageOn(next)
		return
	case ui.MohunBtnHunt, ui.LiemoMenuResource:
		s.OpenMohunHuntPage()
		return
	case ui.MohunHuntBtnMohun:
		s.mohunUI.pendingHuntConfirm = false
		s.OpenMohunPanelOnTab(s.mohunUI.tab)
		return
	case ui.MohunHuntNpc1, ui.MohunHuntNpc2, ui.MohunHuntNpc3, ui.MohunHuntNpc4:
		s.mohunUI.pendingHuntConfirm = false
		s.mohunUI.huntTier = int(resourceID - ui.MohunHuntNpc1)
		s.refreshMohunHuntInPlace()
		s.handleMohunHuntRequest(s.mohunUI.huntTier, 1)
		return
	case ui.MohunHuntBtnOnce:
		s.handleMohunHuntRequest(s.mohunUI.huntTier, 1)
		return
	case ui.MohunHuntBtnTen:
		s.handleMohunHuntRequest(s.mohunUI.huntTier, MohunHuntBatchCount)
		return
	case ui.MohunBtnSort:
		s.player.SortMohunBag()
		_ = s.SavePlayer()
		s.sendMohunNotice("魔魂背包整理完毕")
		s.refreshMohunMainInPlace()
		return
	case ui.MohunEquipTable:
		cellIdx, actionCode := s.resolveClickedMohunCell(pkt, ui.MohunEquipTable, extra)
		arr := s.player.EnsureMohun().activeEquipArray(s.mohunUI.tab)
		if cellIdx < 0 || cellIdx >= MohunEquipSlotCount || arr[cellIdx] == nil {
			s.sendMohunNotice("该魔魂佩戴槽位为空")
			return
		}
		orb := arr[cellIdx]
		switch actionCode {
		case 1:
			unequipped, err := s.player.UnequipMohunSlot(s.mohunUI.tab, cellIdx)
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			s.SyncVitals()
			if s.mohunUI.tab == mohunTabPetIdx {
				s.syncActivePetVitals()
			}
			s.sendCharacterAttributesPanel()
			_ = s.SavePlayer()
			s.sendMohunNotice(fmt.Sprintf("已卸下【%s】至魔魂背包", unequipped.Name))
			s.refreshMohunMainInPlace()
		case 2:
			upgraded, spentExp, err := s.player.UpgradeMohun(s.mohunUI.tab, true, int64(cellIdx))
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			s.SyncVitals()
			if s.mohunUI.tab == mohunTabPetIdx {
				s.syncActivePetVitals()
			}
			s.sendCharacterAttributesPanel()
			_ = s.SavePlayer()
			s.sendMohunNotice(formatMohunUpgradeNotice(upgraded, spentExp, s.player.EnsureMohun().ExpPool))
			s.refreshMohunMainInPlace()
		case 3:
			s.openMohunDetailPage(orb, true, cellIdx)
		case 4:
			s.sendMohunNotice("已佩戴中的魔魂无法直接卖出，请先卸下")
		default:
			s.openMohunDetailPage(orb, true, cellIdx)
		}
		return
	case ui.MohunBagTable:
		cellIdx, actionCode := s.resolveClickedMohunCell(pkt, ui.MohunBagTable, extra)
		_, orbs, fragCount := s.buildMohunBagCells()
		capSlots := s.player.MohunBagCapacity()
		if cellIdx < 0 || cellIdx >= capSlots {
			s.sendMohunNotice("该魔魂背包格为空")
			return
		}
		if cellIdx < fragCount {
			ms := s.player.EnsureMohun()
			s.sendMohunNotice(fmt.Sprintf("魔魂精粹 x%d：可用于【碎片兑换】买入精品（%d）或仙品（%d）魔魂", ms.Fragments, MohunExCostExquisite, MohunExCostImmortal))
			return
		}
		orb := orbs[cellIdx]
		if orb == nil {
			s.sendMohunNotice("该魔魂背包格为空")
			return
		}
		switch actionCode {
		case 1:
			eq, slotPos, err := s.player.EquipMohunOrb(s.mohunUI.tab, orb.InstanceID)
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			s.SyncVitals()
			if s.mohunUI.tab == mohunTabPetIdx {
				s.syncActivePetVitals()
			}
			s.sendCharacterAttributesPanel()
			_ = s.SavePlayer()
			s.sendMohunNotice(fmt.Sprintf("已将【%s】佩戴至槽位 %d", eq.Name, slotPos+1))
			s.refreshActiveMohunView()
		case 2:
			upgraded, spentExp, err := s.player.UpgradeMohun(s.mohunUI.tab, false, orb.InstanceID)
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			_ = s.SavePlayer()
			s.sendMohunNotice(formatMohunUpgradeNotice(upgraded, spentExp, s.player.EnsureMohun().ExpPool))
			s.refreshActiveMohunView()
		case 3:
			s.openMohunDetailPage(orb, false, -1)
		case 4:
			sold, expGain, fragGain, err := s.player.SellMohunOrb(orb.InstanceID)
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			_ = s.SavePlayer()
			s.sendMohunNotice(formatMohunSellNotice(sold, expGain, fragGain, s.player.EnsureMohun()))
			s.refreshActiveMohunView()
		default:
			s.openMohunDetailPage(orb, false, -1)
		}
		return
	case ui.MohunHuntTable:
		cellIdx, actionCode := s.resolveClickedMohunCell(pkt, ui.MohunHuntTable, extra)
		_, orbs, fragCount, fragAmounts := s.buildMohunHuntBagCells()
		if cellIdx < 0 || cellIdx >= MohunHuntBagCapacity {
			s.sendMohunNotice("该临时背包格为空")
			return
		}
		if cellIdx < fragCount {
			ms := s.player.EnsureMohun()
			switch actionCode {
			case 1:
				taken, err := s.player.ExtractHuntFragments(fragAmounts[cellIdx])
				if err != nil {
					s.sendMohunNotice(err.Error())
					return
				}
				_ = s.SavePlayer()
				s.sendMohunNotice(fmt.Sprintf("已提取 %d 魔魂碎片到魔魂主背包（主背包精粹 %d）", taken, ms.Fragments))
				s.refreshMohunHuntInPlace()
			case 4:
				s.sendMohunNotice("魔魂碎片无法卖出，请提取到主背包用于碎片兑换")
			default:
				s.sendMohunNotice(fmt.Sprintf("猎魔暂存魔魂碎片 x%d：提取到主背包后可用于碎片兑换", ms.HuntFragments))
			}
			return
		}
		orb := orbs[cellIdx]
		if orb == nil {
			s.sendMohunNotice("该临时背包格为空")
			return
		}
		switch actionCode {
		case 1:
			extracted, err := s.player.ExtractMohunFromHuntBag(orb.InstanceID)
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			_ = s.SavePlayer()
			s.sendMohunNotice(fmt.Sprintf("已将【%s】提取到魔魂主背包", extracted.Name))
			s.refreshMohunHuntInPlace()
		case 4:
			sold, expGain, fragGain, err := s.player.SellMohunFromHuntBag(orb.InstanceID)
			if err != nil {
				s.sendMohunNotice(err.Error())
				return
			}
			_ = s.SavePlayer()
			s.sendMohunNotice(formatMohunHuntSellNotice(sold, expGain, fragGain, s.player.EnsureMohun()))
			s.refreshMohunHuntInPlace()
		default:
			s.openMohunDetailPageFrom(orb, false, -1, true)
		}
		return
	}
}
