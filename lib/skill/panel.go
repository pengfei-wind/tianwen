package skill

import (
	"fmt"
	"time"

	"tw_wind/config"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

// SilverConfirmState 等待确认使用银两补足储备金的通修学习状态
type SilverConfirmState struct {
	Active    bool
	SkillName string
	ToMax     bool
	DetailRow int
}

// Clear 清空待确认的银两补足状态
func (c *SilverConfirmState) Clear() {
	c.Active = false
	c.SkillName = ""
	c.ToMax = false
	c.DetailRow = 0
}

// PanelState 技能面板翻页、详情与开关技交互状态
type PanelState struct {
	PageOpen             bool
	ListPage             int
	ListTab              int
	DetailOpen           bool
	DetailRow            int
	DetailSkillName      string
	ActiveToggleSkill    string
	PendingSilverConfirm SilverConfirmState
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
	st.DetailSkillName = ""
	st.PendingSilverConfirm.Clear()
	st.lastNativeFlipAt = time.Time{}
	st.lastNativeFlipRes = 0
}

// Close 关闭技能面板及详情子窗体
func (st *PanelState) Close() {
	st.PageOpen = false
	st.DetailOpen = false
	st.DetailSkillName = ""
	st.PendingSilverConfirm.Clear()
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
	SendFloatingNotice(msg string)
	SendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string)
	SendUIFormClose(formID int32)
	SendOpenNativeForm(formID int32, mode int16, subCmd int16)
	SendConfirmDialog(dialogID int32, prompt string)
	CloseMutuallyExclusivePanels()
	SavePlayer() error

	NormalizedSectCode() int
	PlayerLevel() int
	PlayerCultivation() int32
	PlayerExp() int64
	PlayerReserveCoins() int64
	PlayerSilverCoins() int64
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
	UpgradeTongXiuSkill(skillName string, addLevels int16, cultCost int32, expCost, coinCost int64, allowSilverFallback bool) (newLevel int16, usedReserve, usedSilver int64, err error)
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

func collectTabRows(s SessionBridge, tab int) []ui.SkillDisplayRow {
	sect := s.NormalizedSectCode()
	activeToggle := s.ResolveActiveToggleSkillName()
	basePages := PageCount(sect, tab)
	raw := make([]ui.SkillDisplayRow, 0, basePages*RowsPerPage+4)
	for pg := 0; pg < basePages; pg++ {
		raw = append(raw, BuildDisplayRows(sect, tab, pg, activeToggle, s.LookupDisplaySkill)...)
	}
	if tab == TabMenJi {
		for _, fb := range s.CollectFabaoSkills() {
			raw = append(raw, ui.SkillDisplayRow{
				Name:            fb.Name,
				DisplayName:     fb.Name,
				Level:           1,
				MaxLevel:        1,
				IconID:          fb.IconID,
				CanBindShortcut: true,
			})
		}
	}
	// 稳定分区：已学技能（Level > 0）排在前面，未学技能排在后面
	learned := make([]ui.SkillDisplayRow, 0, len(raw))
	unlearned := make([]ui.SkillDisplayRow, 0, len(raw))
	for _, r := range raw {
		if r.Level > 0 {
			learned = append(learned, r)
		} else {
			unlearned = append(unlearned, r)
		}
	}
	return append(learned, unlearned...)
}

func findEquippedFabaoSkill(s SessionBridge, name string) (FabaoSkillEntry, bool) {
	if s == nil || name == "" {
		return FabaoSkillEntry{}, false
	}
	for _, fb := range s.CollectFabaoSkills() {
		if fb.Name == name {
			return fb, true
		}
	}
	return FabaoSkillEntry{}, false
}

func pageCountFor(s SessionBridge, tab int) int {
	n := len(collectTabRows(s, tab))
	if n <= 0 {
		return 1
	}
	return (n + RowsPerPage - 1) / RowsPerPage
}

func displayRows(s SessionBridge, st *PanelState) []ui.SkillDisplayRow {
	allRows := collectTabRows(s, st.ListTab)
	start := st.ListPage * RowsPerPage
	if start >= len(allRows) {
		return nil
	}
	end := start + RowsPerPage
	if end > len(allRows) {
		end = len(allRows)
	}
	return allRows[start:end]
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
	st.PendingSilverConfirm.Clear()

	curRow := rows[row]
	st.DetailSkillName = curRow.Name
	logic := config.GetSkillLogic(curRow.Name)
	fbEntry, isFabaoSkill := findEquippedFabaoSkill(s, curRow.Name)
	reqSect := SectName(int8(sect))
	if st.ListTab == TabTongXiu || st.ListTab == TabLife {
		reqSect = "通用"
	} else if isFabaoSkill {
		reqSect = "法宝"
	}
	reqLevel, silverCost, cultCost := UpgradeRequirement(curRow.Level)
	coinLabel := "消耗银两"
	reqCoinText := fmt.Sprintf("%d", silverCost)
	reqExpText := ""
	var reqCoinInsufficient, reqCultInsufficient, reqExpInsufficient bool
	if spec, ok := LookupTongXiuSpec(curRow.Name); ok {
		var stepExp, stepReserve int64
		reqLevel, cultCost, stepExp, stepReserve = TongXiuUpgradeStepCost(spec, curRow.Level)
		coinLabel = "消耗储备金"
		reqCoinText = fmt.Sprintf("%d", stepReserve)
		reqExpText = fmt.Sprintf("%d", stepExp)
		reqCoinInsufficient = s.PlayerReserveCoins()+s.PlayerSilverCoins() < stepReserve
		reqCultInsufficient = s.PlayerCultivation() < cultCost
		reqExpInsufficient = s.PlayerExp() < stepExp
	}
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
	if isFabaoSkill && fbEntry.Description != "" {
		desc = fbEntry.Description
		curEffect = fbEntry.Description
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
		CoinLabel:            coinLabel,
		ReqSilver:            reqCoinText,
		ReqCoinInsufficient:  reqCoinInsufficient,
		ReqCult:              fmt.Sprintf("%d", cultCost),
		ReqCultInsufficient:  reqCultInsufficient,
		ReqExp:               reqExpText,
		ReqExpInsufficient:   reqExpInsufficient,
		ReqSkill:             reqSkill,
		Description:          desc,
	}

	uiBytes := ui.BuildSkillDetailUI(view)
	s.SendUIFormOpen(ui.SkillListFormID, "187.ui", uiBytes)
	_ = s.SendPacket(ui.SkillChromePacket(ui.SkillDetailChromeText()))
	_ = s.SendPacket(ui.SkillDetailStylePacket())
	_ = s.SendPacket(ui.SkillDetailNamePacket(view.Name, view.Level > 0))
}

func openDetailByName(s SessionBridge, st *PanelState, skillName string) {
	if skillName != "" {
		allRows := collectTabRows(s, st.ListTab)
		for idx, r := range allRows {
			if r.Name == skillName || r.ShownName() == skillName {
				st.ListPage = idx / RowsPerPage
				st.DetailRow = idx % RowsPerPage
				openDetail(s, st, st.DetailRow)
				return
			}
		}
	}
	openDetail(s, st, st.DetailRow)
}

func findDetailRow(s SessionBridge, st *PanelState) (ui.SkillDisplayRow, bool) {
	if st.DetailSkillName != "" {
		allRows := collectTabRows(s, st.ListTab)
		for idx, r := range allRows {
			if r.Name == st.DetailSkillName {
				st.ListPage = idx / RowsPerPage
				st.DetailRow = idx % RowsPerPage
				return r, true
			}
		}
	}
	rows := displayRows(s, st)
	if st.DetailRow < 0 || st.DetailRow >= len(rows) {
		return ui.SkillDisplayRow{}, false
	}
	return rows[st.DetailRow], true
}

// CloseDetail 关闭技能详情子窗体并返回技能列表页
func CloseDetail(s SessionBridge, st *PanelState) {
	if s == nil || st == nil {
		return
	}
	st.DetailOpen = false
	st.DetailSkillName = ""
	st.PendingSilverConfirm.Clear()
	rebuildPanel(s, st)
}

func handleDetailClick(s SessionBridge, st *PanelState, resourceID int32) {
	row, ok := findDetailRow(s, st)
	if !ok {
		return
	}

	switch resourceID {
	case ui.SkillDetailUpgrade:
		if _, isFabao := findEquippedFabaoSkill(s, row.Name); isFabao {
			msg := "祭宝特技随佩戴法宝自动激活，无需升级"
			_ = s.SendPacket(ui.SkillChromePacket(ui.SkillDetailChromeText()))
			s.SendFloatingNotice(msg)
			s.SendSystemNotice(msg)
			return
		}
		if spec, ok := LookupTongXiuSpec(row.Name); ok {
			upgradeTongXiuSkill(s, st, spec, row.Level, false, false)
			return
		}
		upgradeSkill(s, row.Name, 1, row.MaxLevel, false)
		openDetailByName(s, st, row.Name)
	case ui.SkillDetailUpgradeMax:
		if _, isFabao := findEquippedFabaoSkill(s, row.Name); isFabao {
			msg := "祭宝特技随佩戴法宝自动激活，无需升级"
			_ = s.SendPacket(ui.SkillChromePacket(ui.SkillDetailChromeText()))
			s.SendFloatingNotice(msg)
			s.SendSystemNotice(msg)
			return
		}
		if spec, ok := LookupTongXiuSpec(row.Name); ok {
			upgradeTongXiuSkill(s, st, spec, row.Level, true, false)
			return
		}
		upgradeSkill(s, row.Name, 0, row.MaxLevel, true)
		openDetailByName(s, st, row.Name)
	}
}

func formatTongXiuCoinSpend(usedReserve, usedSilver int64) string {
	switch {
	case usedReserve > 0 && usedSilver > 0:
		return fmt.Sprintf("储备金 %d、银两 %d", usedReserve, usedSilver)
	case usedReserve > 0:
		return fmt.Sprintf("储备金 %d", usedReserve)
	default:
		return fmt.Sprintf("银两 %d", usedSilver)
	}
}

func notifyTongXiuFailure(s SessionBridge, st *PanelState, skillName, msg string) {
	openDetailByName(s, st, skillName)
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)
}

func upgradeTongXiuSkill(s SessionBridge, st *PanelState, spec TongXiuSpec, curLevel int16, toMax, allowSilverFallback bool) {
	if s == nil || st == nil {
		return
	}
	if curLevel < 0 {
		curLevel = 0
	}
	if curLevel >= spec.MaxLevel {
		notifyTongXiuFailure(s, st, spec.Name, fmt.Sprintf("【%s】已达到最高等级（%d级），无法继续升级", spec.Name, spec.MaxLevel))
		return
	}
	playerLv := s.PlayerLevel()
	effectiveCap := TongXiuEffectiveCap(spec, playerLv)
	if curLevel >= effectiveCap {
		if spec.MaxLevel > 0 && spec.MaxLevel <= 12 {
			notifyTongXiuFailure(s, st, spec.Name, fmt.Sprintf("角色等级不足，升级【%s】至 %d 级需要角色达到 %d 级（当前 %d 级）", spec.Name, curLevel+1, (int(curLevel)+1)*10, playerLv))
		} else {
			notifyTongXiuFailure(s, st, spec.Name, fmt.Sprintf("角色等级不足，【%s】当前最高可学习至 %d 级（不能超过角色等级）", spec.Name, effectiveCap))
		}
		return
	}

	cult := s.PlayerCultivation()
	exp := s.PlayerExp()
	reserve := s.PlayerReserveCoins()
	if reserve < 0 {
		reserve = 0
	}
	silver := s.PlayerSilverCoins()
	if silver < 0 {
		silver = 0
	}
	totalCoins := reserve + silver

	var addLevels int16
	var cultCost int32
	var expCost int64
	var coinCost int64

	if toMax {
		addLevels, cultCost, expCost, coinCost = TongXiuMaxAffordableLevels(spec, curLevel, playerLv, cult, exp, totalCoins)
		if addLevels <= 0 {
			_, stepCult, stepExp, stepCoin := TongXiuUpgradeStepCost(spec, curLevel)
			switch {
			case cult < stepCult:
				notifyTongXiuFailure(s, st, spec.Name, fmt.Sprintf("修为不足，升级【%s】需要 %d 修为（当前 %d）", spec.Name, stepCult, cult))
			case exp < stepExp:
				notifyTongXiuFailure(s, st, spec.Name, fmt.Sprintf("经验不足，升级【%s】需要 %d 经验（当前 %d）", spec.Name, stepExp, exp))
			default:
				notifyTongXiuFailure(s, st, spec.Name, fmt.Sprintf("储备金与银两合计不足，升级【%s】需要 %d（当前储备金 %d，银两 %d）", spec.Name, stepCoin, reserve, silver))
			}
			return
		}
	} else {
		addLevels = 1
		_, cultCost, expCost, coinCost = TongXiuUpgradeStepCost(spec, curLevel)
		if cult < cultCost {
			notifyTongXiuFailure(s, st, spec.Name, fmt.Sprintf("修为不足，升级【%s】需要 %d 修为（当前 %d）", spec.Name, cultCost, cult))
			return
		}
		if exp < expCost {
			notifyTongXiuFailure(s, st, spec.Name, fmt.Sprintf("经验不足，升级【%s】需要 %d 经验（当前 %d）", spec.Name, expCost, exp))
			return
		}
		if totalCoins < coinCost {
			notifyTongXiuFailure(s, st, spec.Name, fmt.Sprintf("储备金与银两合计不足，升级【%s】需要 %d（当前储备金 %d，银两 %d）", spec.Name, coinCost, reserve, silver))
			return
		}
	}

	if reserve < coinCost && !allowSilverFallback {
		needSilver := coinCost - reserve
		var prompt string
		if reserve > 0 {
			prompt = fmt.Sprintf("储备金不足（需 %d，当前 %d），是否使用储备金 %d 与银两 %d 补足差额升级【%s】？", coinCost, reserve, reserve, needSilver, spec.Name)
		} else {
			prompt = fmt.Sprintf("储备金不足（需 %d，当前 0），是否直接使用银两 %d 升级【%s】？", coinCost, needSilver, spec.Name)
		}
		st.PendingSilverConfirm = SilverConfirmState{
			Active:    true,
			SkillName: spec.Name,
			ToMax:     toMax,
			DetailRow: st.DetailRow,
		}
		_ = s.SendPacket(ui.SkillChromePacket(ui.SkillDetailChromeText()))
		s.SendConfirmDialog(ui.SkillSilverConfirmDialogID, prompt)
		s.SendSystemNotice(prompt)
		return
	}

	st.PendingSilverConfirm.Clear()
	newLevel, usedReserve, usedSilver, err := s.UpgradeTongXiuSkill(spec.Name, addLevels, cultCost, expCost, coinCost, allowSilverFallback)
	if err != nil {
		notifyTongXiuFailure(s, st, spec.Name, err.Error())
		return
	}
	_ = s.SavePlayer()
	SendCharacterSkillList(s)
	msg := fmt.Sprintf("【%s】已提升至 %d 级，消耗修为 %d、经验 %d、%s。", spec.Name, newLevel, cultCost, expCost, formatTongXiuCoinSpend(usedReserve, usedSilver))
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)
	openDetailByName(s, st, spec.Name)
}

// HandleSilverConfirmDialog 处理通修学习时储备金不足转银两补足的弹窗确认回调
func HandleSilverConfirmDialog(s SessionBridge, st *PanelState) {
	if s == nil || st == nil || !st.PendingSilverConfirm.Active {
		return
	}
	pending := st.PendingSilverConfirm
	st.PendingSilverConfirm.Clear()

	spec, ok := LookupTongXiuSpec(pending.SkillName)
	if !ok {
		return
	}
	curLevel, _ := s.LookupDisplaySkill(spec.Name, spec.Name)
	if st.DetailOpen {
		st.DetailSkillName = spec.Name
		st.DetailRow = pending.DetailRow
	}
	upgradeTongXiuSkill(s, st, spec, curLevel, pending.ToMax, true)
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

	st.PendingSilverConfirm.Clear()
	st.DetailSkillName = ""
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
