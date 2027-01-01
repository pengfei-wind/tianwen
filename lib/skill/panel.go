package skill

import (
	"fmt"
	"time"

	"tw_wind/config"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

// PanelState 技能面板翻页、详情与开关技交互状态
type PanelState struct {
	PageOpen          bool
	ListPage          int
	ListTab           int
	DetailOpen        bool
	DetailRow         int
	ActiveToggleSkill string
	// 记录最近一次带页码的原生翻页请求，避免旧客户端同帧补发 extra=0 导致一次点击翻两页
	lastNativeFlipAt  time.Time
	lastNativeFlipRes int32
}

// Reset 重置技能面板翻页与详情视图
func (st *PanelState) Reset() {
	st.PageOpen = false
	st.ListPage = 0
	st.ListTab = 0
	st.DetailOpen = false
	st.DetailRow = 0
	st.lastNativeFlipAt = time.Time{}
	st.lastNativeFlipRes = 0
}

// Close 关闭技能面板及详情子窗体
func (st *PanelState) Close() {
	st.PageOpen = false
	st.DetailOpen = false
	st.lastNativeFlipAt = time.Time{}
	st.lastNativeFlipRes = 0
}

// FabaoSkillEntry 已佩戴法宝提供的祭宝特技展示摘要
type FabaoSkillEntry struct {
	SkillID     int32
	Name        string
	Description string
	IconID      int32
	CostMP      int32
}

// SessionBridge 技能面板与协议分发依赖的会话接口
type SessionBridge interface {
	SendPacket(pkt *protocol.Packet) error
	SendSystemNotice(msg string)
	SendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string)
	SendUIFormClose(formID int32)
	SendOpenNativeForm(formID int32, mode int16, subCmd int16)
	CloseMutuallyExclusivePanels()
	SavePlayer() error

	NormalizedSectCode() int
	PlayerLevel() int
	HasActivePet() bool
	ActivePetModelID() int32
	EnsureCharacterSkills() bool
	LookupDisplaySkill(name, shownName string) (level int16, autoCast bool)
	LookupBattleSkill(clientID int32, name string) (level int16, autoCast bool)
	CollectFabaoSkills() []FabaoSkillEntry
	ResolveActiveToggleSkillName() string
	UpdateToggleAutoCast(activeName string)
	SetSkillAutoCast(clientID int32, enabled bool) (found bool, toggleable bool, skillName string)
	UpgradeLearnedSkill(skillName string, addLevel, maxLevel int16, toMax bool) (newLevel int16, alreadyMax bool)
	SyncBattleAutoSkill(clientID int32, enabled bool)
	SyncBattleToggleSkill(activeName string)
	WorldShortcuts() []ShortcutSlot
	BattleShortcuts() []ShortcutSlot
}

// SendPetSkillList 下发出战宠物主动技能列表（OpCode 1103 SubCmd 14）
func SendPetSkillList(s SessionBridge) {
	if s == nil {
		return
	}
	if !s.HasActivePet() {
		_ = s.SendPacket(PetSkillListPacket(nil))
		return
	}
	_ = s.SendPacket(PetSkillListPacket(BuildPetBattleRecordsForModel(s.ActivePetModelID())))
}

// SendCharacterSkillList 下发角色已学招式列表及宠物招式列表
func SendCharacterSkillList(s SessionBridge) {
	if s == nil {
		return
	}
	s.EnsureCharacterSkills()

	sect := s.NormalizedSectCode()
	records := BuildBattleRecords(sect, s.LookupBattleSkill)
	fabaoSkills := s.CollectFabaoSkills()

	specialRecords := make([]Record, 0, len(records)+len(fabaoSkills))
	for _, rec := range records {
		rec.Group = 0
		specialRecords = append(specialRecords, rec)
	}
	for _, fbSkill := range fabaoSkills {
		kind := int8(11)
		if logic := config.GetSkillLogicByID(fbSkill.SkillID); logic != nil {
			kind = config.DetermineSkillKind(logic)
		}
		specialRecords = append(specialRecords, Record{
			Name:         fbSkill.Name,
			ClientID:     fbSkill.SkillID,
			Level:        1,
			IconID:       fbSkill.IconID,
			ResourceType: 0,
			Cost:         fbSkill.CostMP*10 + 2,
			Category:     6,
			Kind:         kind,
			AutoCast:     false,
			Group:        1,
		})
	}
	_ = s.SendPacket(SpecialListPacket(specialRecords))
	for _, rec := range records {
		_ = s.SendPacket(BattleSkillPacket(rec))
	}
	SendPetSkillList(s)
}

func pageCountFor(s SessionBridge, tab int) int {
	if tab == TabFabao {
		n := len(s.CollectFabaoSkills())
		if n <= 0 {
			return 1
		}
		return (n + RowsPerPage - 1) / RowsPerPage
	}
	return PageCount(s.NormalizedSectCode(), tab)
}

func displayRows(s SessionBridge, st *PanelState) []ui.SkillDisplayRow {
	if st.ListTab == TabFabao {
		fabaoSkills := s.CollectFabaoSkills()
		start := st.ListPage * RowsPerPage
		if start >= len(fabaoSkills) {
			return nil
		}
		end := start + RowsPerPage
		if end > len(fabaoSkills) {
			end = len(fabaoSkills)
		}
		rows := make([]ui.SkillDisplayRow, 0, end-start)
		for _, fb := range fabaoSkills[start:end] {
			rows = append(rows, ui.SkillDisplayRow{
				Name:        fb.Name,
				DisplayName: fb.Name,
				Level:       1,
				MaxLevel:    1,
				IconID:      fb.IconID,
			})
		}
		return rows
	}
	sect := s.NormalizedSectCode()
	return BuildDisplayRows(sect, st.ListTab, st.ListPage, s.ResolveActiveToggleSkillName(), s.LookupDisplaySkill)
}

func sendListUI(s SessionBridge, st *PanelState) {
	pageCount := pageCountFor(s, st.ListTab)
	rows := displayRows(s, st)
	uiBytes := ui.BuildSkillListUI(rows, st.ListPage, st.ListTab, pageCount)
	_ = s.SendPacket(ui.FormAssetPacket("187.ui", uiBytes))
}

func sendListChrome(s SessionBridge, st *PanelState) {
	pageCount := pageCountFor(s, st.ListTab)
	rows := displayRows(s, st)

	_ = s.SendPacket(ui.SkillChromePacket(ui.SkillListChromeText(st.ListPage, pageCount)))
	if len(rows) > 0 {
		_ = s.SendPacket(ui.SkillTableFillPacket(rows))
	}
	_ = s.SendPacket(ui.SkillNamePlainPacket(len(rows)))
}

// OpenPanel 打开 Form 187 技能面板
func OpenPanel(s SessionBridge, st *PanelState) {
	if s == nil || st == nil {
		return
	}
	s.EnsureCharacterSkills()
	s.CloseMutuallyExclusivePanels()
	st.Reset()
	st.PageOpen = true

	SendCharacterSkillList(s)
	sendListUI(s, st)
	_ = s.SendPacket(ui.OpenFormPacket(ui.SkillListFormID, ui.SkillListPopupMenus()...))
	sendListChrome(s, st)
}

func rebuildPanel(s SessionBridge, st *PanelState) {
	st.PageOpen = true
	st.DetailOpen = false
	SendCharacterSkillList(s)
	s.SendUIFormClose(ui.SkillListFormID)
	sendListUI(s, st)
	_ = s.SendPacket(ui.OpenFormPacket(ui.SkillListFormID, ui.SkillListPopupMenus()...))
	sendListChrome(s, st)
}

// ClosePanel 关闭 Form 187 技能面板
func ClosePanel(s SessionBridge, st *PanelState) {
	if s == nil || st == nil {
		return
	}
	st.Close()
	s.SendUIFormClose(ui.SkillListFormID)
}

func openDetail(s SessionBridge, st *PanelState, row int) {
	sect := s.NormalizedSectCode()
	rows := displayRows(s, st)
	if row < 0 || row >= len(rows) {
		return
	}

	st.PageOpen = true
	st.DetailOpen = true
	st.DetailRow = row

	curRow := rows[row]
	logic := config.GetSkillLogic(curRow.Name)
	reqSect := SectName(int8(sect))
	if st.ListTab == TabTongXiu || st.ListTab == TabLife {
		reqSect = "通用"
	} else if st.ListTab == TabFabao {
		reqSect = "法宝"
	}
	reqLevel, silverCost, cultCost := UpgradeRequirement(curRow.Level)
	curEffLvl := curRow.Level
	if curEffLvl < 1 {
		curEffLvl = 1
	}
	var costMP int32
	if logic != nil && !logic.IsPassive {
		costMP = logic.EffectiveCostMP(int32(curEffLvl))
	}
	var curEffect string
	if curRow.Level > 0 {
		curEffect = DescriptionAtLevel(curRow.Name, st.ListTab, curRow.Level, logic, curRow.CanToggle)
	}
	nextLvl := curRow.Level + 1
	if curRow.MaxLevel > 0 && nextLvl > curRow.MaxLevel {
		nextLvl = curRow.MaxLevel
	}
	desc := DescriptionAtLevel(curRow.Name, st.ListTab, nextLvl, logic, curRow.CanToggle)
	var reqSkill string
	if curRow.Level > 0 && (curRow.MaxLevel <= 0 || curRow.Level < curRow.MaxLevel) {
		reqSkill = fmt.Sprintf("%s%d级", curRow.ShownName(), curRow.Level)
	}
	if st.ListTab == TabFabao {
		for _, fb := range s.CollectFabaoSkills() {
			if fb.Name == curRow.Name && fb.Description != "" {
				desc = fb.Description
				curEffect = fb.Description
				break
			}
		}
	}

	view := ui.SkillDetailView{
		Name:                 curRow.ShownName(),
		IconID:               curRow.IconID,
		Level:                curRow.Level,
		MaxLevel:             curRow.MaxLevel,
		CostMP:               costMP,
		CurrentEffect:        curEffect,
		ReqLevel:             fmt.Sprintf("%d", reqLevel),
		ReqLevelInsufficient: s.PlayerLevel() < reqLevel,
		ReqSect:              reqSect,
		ReqSilver:            fmt.Sprintf("%d", silverCost),
		ReqCult:              fmt.Sprintf("%d", cultCost),
		ReqSkill:             reqSkill,
		Description:          desc,
	}

	uiBytes := ui.BuildSkillDetailUI(view)
	s.SendUIFormOpen(ui.SkillListFormID, "187.ui", uiBytes)
	_ = s.SendPacket(ui.SkillChromePacket(ui.SkillDetailChromeText()))
	_ = s.SendPacket(ui.SkillDetailStylePacket())
	_ = s.SendPacket(ui.SkillDetailNamePacket(view.Name, view.Level > 0))
}

// CloseDetail 关闭技能详情子窗体并返回技能列表页
func CloseDetail(s SessionBridge, st *PanelState) {
	if s == nil || st == nil {
		return
	}
	st.DetailOpen = false
	rebuildPanel(s, st)
}

func handleDetailClick(s SessionBridge, st *PanelState, resourceID int32) {
	rows := displayRows(s, st)
	if st.DetailRow < 0 || st.DetailRow >= len(rows) {
		return
	}
	row := rows[st.DetailRow]

	switch resourceID {
	case ui.SkillDetailUpgrade:
		if st.ListTab == TabFabao {
			s.SendSystemNotice("祭宝特技随佩戴法宝自动激活，无需升级")
			return
		}
		upgradeSkill(s, row.Name, 1, row.MaxLevel, false)
		openDetail(s, st, st.DetailRow)
	case ui.SkillDetailUpgradeMax:
		if st.ListTab == TabFabao {
			s.SendSystemNotice("祭宝特技随佩戴法宝自动激活，无需升级")
			return
		}
		upgradeSkill(s, row.Name, 0, row.MaxLevel, true)
		openDetail(s, st, st.DetailRow)
	}
}

func setSkillSwitch(s SessionBridge, st *PanelState, skillName string, enable bool) {
	current := s.ResolveActiveToggleSkillName()
	if enable {
		st.ActiveToggleSkill = skillName
		s.SendSystemNotice(fmt.Sprintf("已开启【%s】", skillName))
	} else {
		if current == skillName {
			st.ActiveToggleSkill = ""
		} else {
			st.ActiveToggleSkill = current
		}
		s.SendSystemNotice(fmt.Sprintf("已关闭【%s】", skillName))
	}

	s.UpdateToggleAutoCast(st.ActiveToggleSkill)
	_ = s.SavePlayer()
	SendCharacterSkillList(s)
	s.SyncBattleToggleSkill(st.ActiveToggleSkill)
}

func openShortcutSettings(s SessionBridge) {
	_ = s.SendPacket(BuildShortcutListPacket(1, s.WorldShortcuts()))
	s.SendOpenNativeForm(120, 0, 186)
	_ = s.SendPacket(BuildShortcutListPacket(6, s.BattleShortcuts()))
}

func upgradeSkill(s SessionBridge, skillName string, addLevel, maxLevel int16, toMax bool) {
	if maxLevel <= 0 {
		maxLevel = 10
	}
	newLevel, alreadyMax := s.UpgradeLearnedSkill(skillName, addLevel, maxLevel, toMax)
	if alreadyMax {
		s.SendSystemNotice(fmt.Sprintf("【%s】已达到最高等级（%d级），无法继续升级", skillName, maxLevel))
		return
	}
	_ = s.SavePlayer()
	SendCharacterSkillList(s)
	if toMax {
		s.SendSystemNotice(fmt.Sprintf("招式【%s】已领悟至大圆满（%d级）！", skillName, maxLevel))
	} else {
		s.SendSystemNotice(fmt.Sprintf("招式【%s】研习精进，已提升至 %d 级！", skillName, newLevel))
	}
}

func applyPageClick(s SessionBridge, st *PanelState, resourceID, extra int32) bool {
	nextTab := st.ListTab
	nextPage := st.ListPage
	pageCount := pageCountFor(s, st.ListTab)
	isPageFlip := false

	switch resourceID {
	case ui.SkillTabMenJi:
		nextTab, nextPage = TabMenJi, 0
	case ui.SkillTabMenXiu:
		nextTab, nextPage = TabMenXiu, 0
	case ui.SkillTabTongXiu:
		nextTab, nextPage = TabTongXiu, 0
	case ui.SkillTabLife:
		nextTab, nextPage = TabLife, 0
	case ui.SkillTabFabao:
		nextTab, nextPage = TabFabao, 0
	case ui.SkillPagePrev:
		if extra > 0 && int(extra) != st.ListPage+1 {
			return false
		}
		if extra == 0 && st.lastNativeFlipRes == resourceID && !st.lastNativeFlipAt.IsZero() && time.Since(st.lastNativeFlipAt) < 150*time.Millisecond {
			return false
		}
		isPageFlip = true
		if nextPage > 0 {
			nextPage--
		}
	case ui.SkillPageNext:
		if extra > 0 && int(extra) != st.ListPage+1 {
			return false
		}
		if extra == 0 && st.lastNativeFlipRes == resourceID && !st.lastNativeFlipAt.IsZero() && time.Since(st.lastNativeFlipAt) < 150*time.Millisecond {
			return false
		}
		isPageFlip = true
		if nextPage < pageCount-1 {
			nextPage++
		}
	default:
		return false
	}

	if nextTab != st.ListTab {
		st.lastNativeFlipAt = time.Time{}
		st.lastNativeFlipRes = 0
		newPageCount := pageCountFor(s, nextTab)
		if nextPage >= newPageCount {
			nextPage = 0
		}
	}

	if nextTab == st.ListTab && nextPage == st.ListPage {
		return false
	}

	st.ListTab = nextTab
	st.ListPage = nextPage
	if isPageFlip {
		if extra > 0 {
			st.lastNativeFlipRes = resourceID
			st.lastNativeFlipAt = time.Now()
		} else {
			st.lastNativeFlipRes = 0
			st.lastNativeFlipAt = time.Time{}
		}
	}
	return true
}

func handleActionLeftClick(s SessionBridge, st *PanelState) {
	rows := displayRows(s, st)
	if len(rows) > 0 {
		openDetail(s, st, 0)
	}
}

// HandleAutoToggle 处理自动施放勾选（OpCode 1103 SubCmd 12/13）
func HandleAutoToggle(s SessionBridge, st *PanelState, pkt *protocol.Packet) {
	if s == nil || st == nil || pkt == nil || len(pkt.Elements) < 3 {
		return
	}
	subCmd, _ := pkt.GetInteger(0)
	var clientID, enabledVal int64
	var ok1, ok2 bool
	if subCmd == 13 && len(pkt.Elements) >= 4 {
		clientID, ok1 = pkt.GetInteger(2)
		enabledVal, ok2 = pkt.GetInteger(3)
	} else {
		clientID, ok1 = pkt.GetInteger(1)
		enabledVal, ok2 = pkt.GetInteger(2)
	}
	if !ok1 || !ok2 {
		return
	}

	s.EnsureCharacterSkills()
	enabled := enabledVal == 1
	cid := int32(clientID)

	if found, toggleable, skillName := s.SetSkillAutoCast(cid, enabled); found {
		if toggleable {
			current := s.ResolveActiveToggleSkillName()
			if enabled {
				current = skillName
			} else if current == skillName {
				current = ""
			}
			st.ActiveToggleSkill = current
			s.UpdateToggleAutoCast(current)
		}
		_ = s.SavePlayer()
	}

	_ = s.SendPacket(AutoToggleAckPacket(cid, int8(enabledVal)))
	s.SyncBattleAutoSkill(cid, enabled)
}

// HandlePacket 分发技能协议封包（OpCode 1103）
func HandlePacket(s SessionBridge, st *PanelState, pkt *protocol.Packet) {
	if s == nil || st == nil || pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	subCmd, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	switch subCmd {
	case 12, 13:
		HandleAutoToggle(s, st, pkt)
	case 15:
		OpenPanel(s, st)
	}
}

// HandlePanelAction 处理技能面板内的详情点击、列表弹出选择框与翻页
func HandlePanelAction(s SessionBridge, st *PanelState, pkt *protocol.Packet, resourceID, extra int32) {
	if s == nil || st == nil {
		return
	}
	if st.DetailOpen {
		handleDetailClick(s, st, resourceID)
		return
	}
	if resourceID == ui.SkillListTable {
		rows := displayRows(s, st)
		row, actionCode := ui.SkillTablePopupAction(pkt, extra, len(rows))
		if row < 0 || row >= len(rows) {
			return
		}
		clicked := rows[row]
		switch actionCode {
		case ui.SkillPopupActionEnable:
			if clicked.CanToggle {
				setSkillSwitch(s, st, clicked.Name, true)
				rebuildPanel(s, st)
			}
		case ui.SkillPopupActionDisable:
			if clicked.CanToggle {
				setSkillSwitch(s, st, clicked.Name, false)
				rebuildPanel(s, st)
			}
		case ui.SkillPopupActionShortcut:
			openShortcutSettings(s)
		default:
			openDetail(s, st, row)
		}
		return
	}
	if resourceID == ui.SkillSoftLeft {
		handleActionLeftClick(s, st)
		return
	}
	if applyPageClick(s, st, resourceID, extra) {
		rebuildPanel(s, st)
		return
	}
	SendCharacterSkillList(s)
}
