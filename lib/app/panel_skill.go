package app

import (
	"fmt"

	"tw_wind/config"
	"tw_wind/lib/protocol"
	"tw_wind/lib/skill"
	"tw_wind/lib/ui"
)

// DefaultLearnedSkillsForSect 返回各门派基础初始技能
func DefaultLearnedSkillsForSect(sectCode int) []*LearnedSkill {
	templates := skill.DefaultTemplatesForSect(sectCode)
	out := make([]*LearnedSkill, 0, len(templates))
	for _, tpl := range templates {
		out = append(out, &LearnedSkill{
			SkillID:   tpl.SkillID,
			Name:      tpl.Name,
			Level:     tpl.Level,
			CostType:  tpl.CostType,
			CostValue: tpl.CostValue,
		})
	}
	return out
}

// ensureCharacterSkills 为角色补齐门派初始技能
func (s *GameSession) ensureCharacterSkills() bool {
	if s.player == nil {
		return false
	}
	p := s.player
	if p.Skills.Skills == nil {
		p.Skills.Skills = make(map[int32]*LearnedSkill)
	}

	sect := int(p.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	defaults := DefaultLearnedSkillsForSect(sect)
	changed := false
	for _, sk := range defaults {
		if _, exists := p.Skills.Skills[sk.SkillID]; !exists {
			foundByName := false
			for _, existing := range p.Skills.Skills {
				if existing != nil && existing.Name == sk.Name {
					foundByName = true
					break
				}
			}
			if !foundByName {
				p.Skills.Skills[sk.SkillID] = sk
				changed = true
			}
		}
	}

	if changed {
		_ = s.SavePlayer()
	}
	return changed
}

// characterSkillDisplayRows 生成指定门派、页签与分页的展示行
func (s *GameSession) characterSkillDisplayRows(sectCode, tab, page int) []ui.SkillDisplayRow {
	return skill.BuildDisplayRows(sectCode, tab, page, s.skillUI.activeToggleSkill, func(name, shownName string) (int16, bool) {
		if s.player == nil || s.player.Skills.Skills == nil {
			return 0, false
		}
		for _, sk := range s.player.Skills.Skills {
			if sk != nil && (sk.Name == name || sk.Name == shownName) {
				return sk.Level, sk.AutoCast
			}
		}
		return 0, false
	})
}

// sendPetSkillList 下发出战宠物主动技能列表（OpCode 1103 SubCmd 14，写入客户端 ax.t）
func (s *GameSession) sendPetSkillList() {
	if s == nil || s.player == nil {
		return
	}
	if s.player.ActivePet() == nil {
		_ = s.SendPacket(skill.PetSkillListPacket(nil))
		return
	}
	_ = s.SendPacket(skill.PetSkillListPacket(skill.BuildPetBattleRecords()))
}

// sendCharacterSkillList 下发角色已学招式列表（OpCode 1103 SubCmd 16/0）及宠物招式列表（SubCmd 14）
func (s *GameSession) sendCharacterSkillList() {
	if s.player == nil {
		return
	}
	s.ensureCharacterSkills()

	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}

	records := skill.BuildBattleRecords(sect, func(clientID int32, name string) (int16, bool) {
		if sk, ok := s.player.Skills.Skills[clientID]; ok && sk != nil {
			return sk.Level, sk.AutoCast
		}
		for _, skVal := range s.player.Skills.Skills {
			if skVal != nil && skVal.Name == name {
				return skVal.Level, skVal.AutoCast
			}
		}
		return 0, false
	})

	_ = s.SendPacket(skill.SpecialListPacket(records))
	for _, rec := range records {
		_ = s.SendPacket(skill.BattleSkillPacket(rec))
	}
	s.sendPetSkillList()
}

// sendSkillListUI 下发 Form 187 技能面板布局（OpCode 1407 SubCmd 44）
func (s *GameSession) sendSkillListUI() {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	pageCount := skill.PageCount(sect, s.skillUI.listTab)
	rows := s.characterSkillDisplayRows(sect, s.skillUI.listTab, s.skillUI.listPage)
	uiBytes := ui.BuildSkillListUI(rows, s.skillUI.listPage, s.skillUI.listTab, pageCount)
	_ = s.SendPacket(ui.FormAssetPacket("187.ui", uiBytes))
}

// sendSkillListChrome 下发技能面板动态文本（OpCode 2500 与 1608/2）
func (s *GameSession) sendSkillListChrome() {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	pageCount := skill.PageCount(sect, s.skillUI.listTab)
	rows := s.characterSkillDisplayRows(sect, s.skillUI.listTab, s.skillUI.listPage)

	_ = s.SendPacket(ui.SkillChromePacket(ui.SkillListChromeText(s.skillUI.listPage, pageCount)))

	if len(rows) > 0 {
		_ = s.SendPacket(ui.SkillTableFillPacket(rows))
	}

	_ = s.SendPacket(ui.SkillNamePlainPacket(len(rows)))

	if len(rows) > 0 {
		_ = s.SendPacket(ui.SkillIconShowPacket(len(rows)))
	}
}

// openSkillPage 打开 Form 187 技能面板
func (s *GameSession) openSkillPage() {
	s.ensureCharacterSkills()
	s.closeMutuallyExclusivePanels()
	s.skillUI.reset()
	s.skillUI.pageOpen = true

	s.sendCharacterSkillList()
	s.sendSkillListUI()

	_ = s.SendPacket(ui.OpenFormPacket(ui.SkillListFormID))

	s.sendSkillListChrome()
}

// rebuildSkillPage 切换标签页或翻页时重绘 Form 187
func (s *GameSession) rebuildSkillPage() {
	s.skillUI.pageOpen = true
	s.skillUI.detailOpen = false

	s.sendCharacterSkillList()

	s.sendUIFormClose(ui.SkillListFormID)
	s.sendSkillListUI()
	_ = s.SendPacket(ui.OpenFormPacket(ui.SkillListFormID))

	s.sendSkillListChrome()
}

func (s *GameSession) closeSkillPage() {
	s.skillUI.close()
	s.sendUIFormClose(ui.SkillListFormID)
}

// openSkillDetail 打开指定行技能的详情弹窗
func (s *GameSession) openSkillDetail(row int) {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	rows := s.characterSkillDisplayRows(sect, s.skillUI.listTab, s.skillUI.listPage)
	if row < 0 || row >= len(rows) {
		return
	}

	s.skillUI.pageOpen = true
	s.skillUI.detailOpen = true
	s.skillUI.detailRow = row

	curRow := rows[row]
	logic := config.GetSkillLogic(curRow.Name)
	reqSect := skill.SectName(int8(sect))
	if s.skillUI.listTab == skill.TabTongXiu || s.skillUI.listTab == skill.TabLife {
		reqSect = "通用"
	}
	reqLevel, silverCost, cultCost := skill.UpgradeRequirement(curRow.Level)

	view := ui.SkillDetailView{
		Name:        curRow.ShownName(),
		IconID:      curRow.IconID,
		Level:       curRow.Level,
		MaxLevel:    curRow.MaxLevel,
		ReqLevel:    fmt.Sprintf("%d", reqLevel),
		ReqSect:     reqSect,
		ReqSilver:   fmt.Sprintf("%d", silverCost),
		ReqCult:     fmt.Sprintf("%d", cultCost),
		Description: skill.Description(curRow.Name, s.skillUI.listTab, logic, curRow.CanToggle),
		CanToggle:   curRow.CanToggle,
		IsToggled:   curRow.IsToggled,
	}

	uiBytes := ui.BuildSkillDetailUI(view)
	s.sendUIFormOpen(ui.SkillListFormID, "187.ui", uiBytes)

	_ = s.SendPacket(ui.SkillChromePacket(ui.SkillDetailChromeText()))
	_ = s.SendPacket(ui.SkillDetailStylePacket())
	_ = s.SendPacket(ui.SkillDetailNamePacket(view.Name, view.Level > 0))
}

func (s *GameSession) closeSkillDetail() {
	s.skillUI.detailOpen = false
	s.rebuildSkillPage()
}

// handleSkillDetailClick 处理详情界面按钮点击（升一级、升满级、设为开启/关闭）
func (s *GameSession) handleSkillDetailClick(resourceID int32) {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	rows := s.characterSkillDisplayRows(sect, s.skillUI.listTab, s.skillUI.listPage)
	if s.skillUI.detailRow < 0 || s.skillUI.detailRow >= len(rows) {
		return
	}
	row := rows[s.skillUI.detailRow]

	switch resourceID {
	case ui.SkillDetailToggle:
		if row.CanToggle {
			s.toggleSkillSwitch(row.Name)
			s.openSkillDetail(s.skillUI.detailRow)
		}
	case ui.SkillDetailUpgrade:
		s.upgradeSkill(row.Name, 1, row.MaxLevel)
		s.openSkillDetail(s.skillUI.detailRow)
	case ui.SkillDetailUpgradeMax:
		s.upgradeSkillToMax(row.Name, row.MaxLevel)
		s.openSkillDetail(s.skillUI.detailRow)
	}
}

func (s *GameSession) toggleSkillSwitch(skillName string) {
	if s.skillUI.activeToggleSkill == skillName {
		s.skillUI.activeToggleSkill = ""
		s.SendSystemNotice(fmt.Sprintf("已关闭【%s】", skillName))
	} else {
		s.skillUI.activeToggleSkill = skillName
		s.SendSystemNotice(fmt.Sprintf("已开启【%s】（进入战斗自动生效，不占回合）", skillName))
	}

	if s.player != nil && s.player.Skills.Skills != nil {
		for _, sk := range s.player.Skills.Skills {
			if skill.IsToggleable(sk.Name) {
				sk.AutoCast = (sk.Name == s.skillUI.activeToggleSkill)
			}
		}
		_ = s.SavePlayer()
	}
	s.sendCharacterSkillList()
	if s.battle != nil && s.battle.active {
		if s.skillUI.activeToggleSkill != "" {
			if s.battle.spar != nil {
				if logic := config.GetSkillLogic(s.skillUI.activeToggleSkill); logic != nil {
					lvl, _ := s.LookupLearnedSkillLevel(s.skillUI.activeToggleSkill, logic.ClientID)
					if lvl <= 0 {
						lvl = 1
					}
					s.battle.spar.ApplyToggleSkill(s, s.skillUI.activeToggleSkill, logic, lvl)
				}
			} else if s.battle.team != nil {
				if logic := config.GetSkillLogic(s.skillUI.activeToggleSkill); logic != nil {
					lvl, _ := s.LookupLearnedSkillLevel(s.skillUI.activeToggleSkill, logic.ClientID)
					if lvl <= 0 {
						lvl = 1
					}
					s.battle.team.ApplyToggleSkill(s, s.skillUI.activeToggleSkill, logic, lvl)
				}
			} else {
				s.applyStartOfBattleToggleSkill()
			}
		} else {
			if s.battle.spar != nil {
				s.battle.spar.ClearToggleSkill(s)
			} else if s.battle.team != nil {
				s.battle.team.ClearToggleSkill(s)
			} else {
				s.applyStartOfBattleToggleSkill()
			}
		}
	}
}

func (s *GameSession) upgradeSkill(skillName string, addLevel, maxLevel int16) {
	if maxLevel <= 0 {
		maxLevel = 10
	}
	var target *LearnedSkill
	for _, sk := range s.player.Skills.Skills {
		if sk.Name == skillName {
			target = sk
			break
		}
	}

	if target == nil {
		target = &LearnedSkill{
			SkillID:   int32(110000 + len(s.player.Skills.Skills) + 1),
			Name:      skillName,
			Level:     1,
			CostType:  0,
			CostValue: 15,
		}
		s.player.Skills.Skills[target.SkillID] = target
	}

	if target.Level >= maxLevel {
		s.SendSystemNotice(fmt.Sprintf("【%s】已达到最高等级（%d级），无法继续升级", skillName, maxLevel))
		return
	}

	target.Level += addLevel
	if target.Level > maxLevel {
		target.Level = maxLevel
	}

	_ = s.SavePlayer()

	s.sendCharacterSkillList()
	s.SendSystemNotice(fmt.Sprintf("招式【%s】研习精进，已提升至 %d 级！", skillName, target.Level))
}

func (s *GameSession) upgradeSkillToMax(skillName string, maxLevel int16) {
	if maxLevel <= 0 {
		maxLevel = 10
	}
	var target *LearnedSkill
	for _, sk := range s.player.Skills.Skills {
		if sk.Name == skillName {
			target = sk
			break
		}
	}

	if target == nil {
		target = &LearnedSkill{
			SkillID:   int32(110000 + len(s.player.Skills.Skills) + 1),
			Name:      skillName,
			Level:     1,
			CostType:  0,
			CostValue: 15,
		}
		s.player.Skills.Skills[target.SkillID] = target
	}

	if target.Level >= maxLevel {
		s.SendSystemNotice(fmt.Sprintf("【%s】已达到最高等级（%d级），无法继续升级", skillName, maxLevel))
		return
	}

	target.Level = maxLevel

	_ = s.SavePlayer()

	s.sendCharacterSkillList()
	s.SendSystemNotice(fmt.Sprintf("招式【%s】已领悟至大圆满（%d级）！", skillName, maxLevel))
}

func (s *GameSession) applySkillPageClick(resourceID int32) bool {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	nextTab := s.skillUI.listTab
	nextPage := s.skillUI.listPage
	pageCount := skill.PageCount(sect, s.skillUI.listTab)

	switch resourceID {
	case ui.SkillTabMenJi:
		nextTab, nextPage = skill.TabMenJi, 0
	case ui.SkillTabMenXiu:
		nextTab, nextPage = skill.TabMenXiu, 0
	case ui.SkillTabTongXiu:
		nextTab, nextPage = skill.TabTongXiu, 0
	case ui.SkillTabLife:
		nextTab, nextPage = skill.TabLife, 0
	case ui.SkillPagePrev:
		if nextPage > 0 {
			nextPage--
		}
	case ui.SkillPageNext:
		if nextPage < pageCount-1 {
			nextPage++
		}
	default:
		return false
	}

	if nextTab != s.skillUI.listTab {
		newPageCount := skill.PageCount(sect, nextTab)
		if nextPage >= newPageCount {
			nextPage = 0
		}
	}

	if nextTab == s.skillUI.listTab && nextPage == s.skillUI.listPage {
		return false
	}

	s.skillUI.listTab = nextTab
	s.skillUI.listPage = nextPage
	return true
}

func (s *GameSession) handleSkillStatusClick(row int) {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	rows := s.characterSkillDisplayRows(sect, s.skillUI.listTab, s.skillUI.listPage)
	if row < 0 || row >= len(rows) {
		return
	}
	clicked := rows[row]
	if clicked.CanToggle {
		s.toggleSkillSwitch(clicked.Name)
		s.rebuildSkillPage()
		return
	}
	s.openSkillDetail(row)
}

func (s *GameSession) handleSkillActionLeftClick() {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	rows := s.characterSkillDisplayRows(sect, s.skillUI.listTab, s.skillUI.listPage)
	for _, r := range rows {
		if r.CanToggle {
			s.toggleSkillSwitch(r.Name)
			s.rebuildSkillPage()
			return
		}
	}
	if len(rows) > 0 {
		s.openSkillDetail(0)
	}
}

// handleSkillAutoToggle 处理自动施放勾选（OpCode 1103 SubCmd 12/13）
func (s *GameSession) handleSkillAutoToggle(pkt *protocol.Packet) {
	if len(pkt.Elements) < 3 {
		return
	}
	subCmd, _ := pkt.GetInteger(0)
	var clientID int64
	var enabledVal int64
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

	s.ensureCharacterSkills()
	enabled := enabledVal == 1
	cid := int32(clientID)

	var target *LearnedSkill
	if s.player != nil && s.player.Skills.Skills != nil {
		if sk, ok := s.player.Skills.Skills[cid]; ok {
			target = sk
		} else if logic := config.GetSkillLogicByID(cid); logic != nil {
			for _, sk := range s.player.Skills.Skills {
				if sk != nil && sk.Name == logic.Name {
					target = sk
					break
				}
			}
		}

		if target != nil {
			if skill.IsToggleable(target.Name) {
				if enabled {
					s.skillUI.activeToggleSkill = target.Name
				} else if s.skillUI.activeToggleSkill == target.Name {
					s.skillUI.activeToggleSkill = ""
				}
				for _, sk := range s.player.Skills.Skills {
					if sk != nil && skill.IsToggleable(sk.Name) {
						sk.AutoCast = (sk.Name == s.skillUI.activeToggleSkill)
					}
				}
			} else {
				if enabled {
					for _, sk := range s.player.Skills.Skills {
						if sk != nil && !skill.IsToggleable(sk.Name) {
							sk.AutoCast = false
						}
					}
				}
				target.AutoCast = enabled
			}
			_ = s.SavePlayer()
		}
	}

	_ = s.SendPacket(skill.AutoToggleAckPacket(cid, int8(enabledVal)))

	if s.battle != nil && s.battle.active {
		s.onBattleAutoSkillUpdated(cid, enabled)
	}
}

// handleSkillPacket 分发技能相关封包（OpCode 1103）
func (s *GameSession) handleSkillPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || pkt == nil || len(pkt.Elements) == 0 {
		return
	}

	subCmd, ok := pkt.GetInteger(0)
	if !ok {
		return
	}

	switch subCmd {
	case 12, 13:
		s.handleSkillAutoToggle(pkt)
	case 15:
		s.openSkillPage()
	}
}

// handleSkillPanelAction 处理技能面板内的详情点击、行选中与翻页
func (s *GameSession) handleSkillPanelAction(resourceID, extra int32) {
	if s.skillUI.detailOpen {
		s.handleSkillDetailClick(resourceID)
		return
	}
	if row, ok := ui.SkillTableRowIndex(resourceID, extra); ok {
		s.openSkillDetail(row)
		return
	}
	if row, ok := ui.SkillRowIndex(resourceID); ok {
		s.handleSkillStatusClick(row)
		return
	}
	if resourceID == ui.SkillSoftLeft {
		s.handleSkillActionLeftClick()
		return
	}
	if s.applySkillPageClick(resourceID) {
		s.rebuildSkillPage()
		return
	}
	s.sendCharacterSkillList()
}
