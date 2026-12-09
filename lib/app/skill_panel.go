package app

import (
	"fmt"

	"tw_wind/config"
	"tw_wind/lib/protocol"
)

func isSkillPageResource(resourceID int32) bool {
	if resourceID == SkillListFormID || resourceID == SkillMenuResource {
		return true
	}
	return resourceID >= 187000 && resourceID <= 187075
}

func skillTableRowIndex(resourceID, extra int32) (int, bool) {
	if resourceID != SkillListTable {
		return -1, false
	}
	row := int(extra - int32(SkillTableRowToken))
	if row < 0 || row > 4 {
		return -1, false
	}
	return row, true
}

func skillRowIndex(resourceID int32) (int, bool) {
	if resourceID >= SkillRowHitBase && resourceID < SkillRowHitBase+5 {
		return int(resourceID - SkillRowHitBase), true
	}
	if resourceID < SkillRowWidgetBase || resourceID >= SkillRowHitBase {
		return -1, false
	}
	row := int((resourceID - SkillRowWidgetBase) / 4)
	if row < 0 || row > 4 {
		return -1, false
	}
	return row, true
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

	store := GlobalStore
	if changed && store != nil {
		if rec, err := p.ToRecord(); err == nil {
			if err := store.SaveCharacter(rec); err == nil {
				p.Revision = rec.Revision
			}
		}
	}
	return changed
}

// characterSkillDisplayRows 生成指定门派、页签与分页的展示行
func (s *GameSession) characterSkillDisplayRows(sectCode, tab, page int) []SkillDisplayRow {
	catalogRows := SkillListRows(sectCode, tab, page)
	if len(catalogRows) == 0 {
		return nil
	}
	rows := make([]SkillDisplayRow, len(catalogRows))
	for i, cat := range catalogRows {
		level := int16(1)
		canToggle := cat.CanToggle
		isToggled := false

		if s.player != nil && s.player.Skills.Skills != nil {
			for _, sk := range s.player.Skills.Skills {
				if sk.Name == cat.Name || sk.Name == cat.ShownName() {
					level = sk.Level
					if sk.AutoCast {
						isToggled = true
					}
					break
				}
			}
		}

		if s.skillUI.activeToggleSkill != "" && cat.Name == s.skillUI.activeToggleSkill {
			isToggled = true
		}

		rows[i] = SkillDisplayRow{
			Name:        cat.Name,
			Level:       level,
			MaxLevel:    cat.MaxLevel,
			IconID:      cat.IconID,
			DisplayName: cat.ShownName(),
			CanToggle:   canToggle,
			IsToggled:   isToggled,
		}
	}
	return rows
}

// sendCharacterSkillList 下发角色已学招式列表（OpCode 1103 SubCmd 16/0/14）
func (s *GameSession) sendCharacterSkillList() {
	if s.player == nil {
		return
	}
	s.ensureCharacterSkills()

	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}

	type fullSkillRecord struct {
		name         string
		clientID     int32
		level        int16
		iconID       int32
		resourceType int8
		cost         int32
		category     int8
		kind         int8
		autoCast     bool
		group        int8
	}

	records := make([]fullSkillRecord, 0)
	pageCount := SkillListPageCount(sect, SkillListTabMenJi)
	for page := 0; page < pageCount; page++ {
		catalogRows := SkillListRows(sect, SkillListTabMenJi, page)
		for idx, cat := range catalogRows {
			logic := config.GetSkillLogic(cat.Name)
			if logic != nil && logic.IsPassive {
				continue
			}
			clientID := ResolveSkillClientID(sect, SkillListTabMenJi, page, idx, cat.Name)
			lvl := int16(1)
			autoCast := false
			if sk, ok := s.player.Skills.Skills[clientID]; ok {
				lvl = sk.Level
				autoCast = sk.AutoCast
			} else {
				for _, skVal := range s.player.Skills.Skills {
					if skVal.Name == cat.Name {
						lvl = skVal.Level
						autoCast = skVal.AutoCast
						break
					}
				}
			}

			kind := int8(21)
			group := int8(0)
			cost := int32(1202)
			if cat.CanToggle {
				group = 1
				kind = 11
			}
			if logic != nil {
				if logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf || (logic.Buff != nil && logic.Formula.EffectType == 0) {
					group = 1
				}
				kind = config.DetermineSkillKind(logic)
				if logic.CostMP > 0 {
					cost = logic.CostMP*10 + 2
				}
			}

			records = append(records, fullSkillRecord{
				name:         cat.ShownName(),
				clientID:     clientID,
				level:        lvl,
				iconID:       cat.IconID,
				resourceType: 0,
				cost:         cost,
				category:     6,
				kind:         kind,
				autoCast:     autoCast,
				group:        group,
			})
		}
	}

	appendSkill := func(pkt *protocol.Packet, rec fullSkillRecord) {
		autoVal := int8(0)
		if rec.autoCast {
			autoVal = 1
		}
		pkt.AddString(rec.name)
		pkt.AddInt(rec.clientID)
		pkt.AddByte(int8(rec.level))
		pkt.AddInt(0)
		pkt.AddInt(rec.iconID)
		pkt.AddByte(rec.resourceType)
		pkt.AddInt(rec.cost)
		pkt.AddByte(rec.category)
		pkt.AddByte(rec.kind)
		pkt.AddByte(0)
		pkt.AddByte(autoVal)
		pkt.AddByte(0)
		pkt.AddByte(rec.group)
	}

	// 1103 SubCmd 16 角色特技与法宝分组列表（写入客户端 s.a.g 与 s.a.h）
	pkt16 := protocol.NewPacket(protocol.OpSkillPacket)
	pkt16.AddByte(16)
	pkt16.AddByte(int8(len(records)))
	for _, rec := range records {
		appendSkill(pkt16, rec)
	}
	_ = s.SendPacket(pkt16)

	if len(records) > 0 {
		// 1103 SubCmd 0 逐条刷新角色战斗主动技能列表（客户端 count==1 时按 SkillID 原地覆盖 ax.p，避免重复追加）
		for _, rec := range records {
			pkt0 := protocol.NewPacket(protocol.OpSkillPacket)
			pkt0.AddByte(0)
			pkt0.AddByte(1)
			appendSkill(pkt0, rec)
			_ = s.SendPacket(pkt0)
		}

		// 1103 SubCmd 14 辅助招式选择列表（写入客户端 ax.t）
		pkt14 := protocol.NewPacket(protocol.OpSkillPacket)
		pkt14.AddByte(14)
		pkt14.AddByte(int8(len(records)))
		for _, rec := range records {
			appendSkill(pkt14, rec)
		}
		_ = s.SendPacket(pkt14)
	}
}

// sendSkillListUI 下发 Form 187 技能面板布局（OpCode 1407 SubCmd 44）
func (s *GameSession) sendSkillListUI() {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	pageCount := SkillListPageCount(sect, s.skillUI.listTab)
	rows := s.characterSkillDisplayRows(sect, s.skillUI.listTab, s.skillUI.listPage)
	uiBytes := BuildSkillListUI(rows, s.skillUI.listPage, s.skillUI.listTab, pageCount)
	zipBytes := ZipStoredBytes("187.ui", uiBytes)

	pkt := protocol.NewPacket(protocol.OpMapAssets)
	pkt.AddByte(44)
	pkt.AddByte(0)
	pkt.AddBytes(zipBytes)
	_ = s.SendPacket(pkt)
}

// sendSkillListChrome 下发技能面板动态文本（OpCode 2500 与 1608/2）
func (s *GameSession) sendSkillListChrome() {
	sect := int(s.player.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	pageCount := SkillListPageCount(sect, s.skillUI.listTab)
	rows := s.characterSkillDisplayRows(sect, s.skillUI.listTab, s.skillUI.listPage)

	_ = s.SendPacket(SkillChromePacket(SkillListChromeText(s.skillUI.listPage, pageCount)))

	if len(rows) > 0 {
		_ = s.SendPacket(SkillTableFillPacket(rows))
	}

	_ = s.SendPacket(SkillNamePlainPacket(len(rows)))

	if len(rows) > 0 {
		_ = s.SendPacket(SkillIconShowPacket(len(rows)))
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

	openForm := protocol.NewPacket(protocol.OpUIForm)
	openForm.AddShort(1)
	openForm.AddInt(SkillListFormID)
	openForm.AddByte(0)
	_ = s.SendPacket(openForm)

	s.sendSkillListChrome()
}

// rebuildSkillPage 切换标签页或翻页时重绘 Form 187
func (s *GameSession) rebuildSkillPage() {
	s.skillUI.pageOpen = true
	s.skillUI.detailOpen = false

	s.sendCharacterSkillList()

	refreshPkt := protocol.NewPacket(protocol.OpUIForm)
	refreshPkt.AddShort(5)
	refreshPkt.AddInt(SkillListFormID)
	_ = s.SendPacket(refreshPkt)

	s.sendSkillListUI()

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(SkillListFormID)
	openPkt.AddByte(0)
	_ = s.SendPacket(openPkt)

	s.sendSkillListChrome()
}

func (s *GameSession) closeSkillPage() {
	s.skillUI.close()

	closePkt := protocol.NewPacket(protocol.OpUIForm)
	closePkt.AddShort(5)
	closePkt.AddInt(SkillListFormID)
	_ = s.SendPacket(closePkt)
}

var skillDescriptionTable = map[string]string{
	"御剑诀":  "御使飞剑直击敌方单个目标，造成凌厉物理剑伤。",
	"万剑归宗": "召唤万千飞剑齐落，对敌方至多5个目标造成群体剑气伤害。",
	"剑气纵横": "催动护身剑气激荡而出，重创近身之敌。",
	"仙剑护体": "开战后自动运转护体剑罡，为己方全员提供减伤与灵力守护。",
	"人剑合一": "凝剑气于一瞬间爆发，追求极致穿透杀伤。",
	"无双突":  "疾驰突刺敌方单体目标，造成高额物理穿刺伤害。",
	"横扫千军": "挥舞长兵横扫千军之势，猛烈打击敌方目标。",
	"威震四方": "震荡真气横扫敌方至多5个目标，威慑四方。",
	"丧魂斩":  "隐匿身形暴起一斩，对敌方单体造成凌厉物理重击。",
	"百步穿杨": "百步之外张弓连射敌方单体，箭矢精准致命。",
	"双龙之箭": "连发双矢直取敌方单体，两段独立计算暴击，防御与护卫仅能格挡第一箭。",
	"神龙摆尾": "被动常驻身法，受敌方攻击后有一定几率以弓箭反击攻击者，不占用战斗出手。",
	"凝霜之箭": "射出寒霜箭矢攻击敌方，有几率冻结目标1至3回合。",
	"乘风破浪": "借风势催动箭雨破浪而出，攻击敌方多个目标。",
	"漫天星雨": "万箭化作星雨倾泻而下，同时打击敌方至多5个目标。",
	"三昧真火": "凝聚三昧真火灼烧敌方单体，造成炽烈法术伤害。",
	"天火燎原": "唤动天火焚烧敌阵全体，造成范围法术灼伤。",
	"九天神雷": "引九霄神雷劈落，对敌方至多5个目标造成雷系法伤。",
	"雷霆万钧": "汇聚雷霆万钧之力轰击敌方单体，爆发极高雷系法伤。",
	"飞仙护体": "开启后全队获得仙灵护体，兼顾减伤与每回合气血恢复。",
	"雷神护体": "开启后全队受雷神庇佑，显著提升法术攻击与法术暴击。",
	"海纳百川": "运转柔和水元灵气，大幅恢复己方单个目标的气血。",
	"烈风舞":  "卷起狂风袭扰敌方至多5个目标，造成范围风系法伤。",
	"如沐春风": "指定驱散己方1个目标所有不良状态，一定几率额外驱散己方其他目标所有不良状态。",
	"三花聚顶": "汇聚三花灵韵润泽己方至多5个目标，群体恢复大量气血。",
	"甘露咒":  "引天地甘露垂降，瞬间为己方单个目标回复丰沛生命。",
	"裂地咒":  "裂地催动土石重压敌方单体，造成强力土系法术伤害。",
	"飞沙走石": "卷动飞沙走石席卷敌阵多个目标，造成群体法术伤害。",
	"冥王暴杀": "引冥府杀意轰击敌方至多5个目标，造成毁灭法伤。",
	"气冲霄汉": "催动浩然灵气直贯敌方单体，造成凌厉法术打击。",
	"风卷残云": "卷起霜风横扫敌方3个目标，造成范围法术伤害。",
	"莹雪追风": "凝聚寒雪追风而出，打击敌方4个目标。",
	"灵动九天": "开启后全队身染灵韵，稳定提升法术输出与抗性。",
	"强身术":  "夯实周身筋骨底蕴，永久提升气血上限。",
	"冥想法":  "静心凝神吐纳灵气，永久拓展法力上限。",
	"遁地术":  "施展土行遁法，瞬间传回门派或安全区域。",
	"炼药术":  "研习草木丹方与火候，提升炼制各类丹药的品质。",
	"烹饪术":  "精通佳肴烹调之法，产出恢复生命与法力的美食。",
	"锻造术":  "锤炼神兵宝甲的根基技艺，助力打造高阶神装。",
}

func resolveSkillDescription(name string, tab int, logic *config.SkillLogic, canToggle bool) string {
	if desc, ok := skillDescriptionTable[name]; ok {
		return desc
	}
	if logic != nil {
		targetText := "单体目标"
		switch logic.TargetMode {
		case config.SkillTargetMulti:
			if logic.TargetCount > 1 {
				targetText = fmt.Sprintf("%d个目标", logic.TargetCount)
			} else {
				targetText = "多个目标"
			}
		case config.SkillTargetAll:
			targetText = "全体目标"
		case config.SkillTargetRandom:
			targetText = "随机目标"
		}
		if logic.Buff != nil && logic.Formula.EffectType == 0 {
			if canToggle || logic.Buff.IsPermanent {
				return fmt.Sprintf("开启后于战斗中自动生效，持续强化己方%s作战能力。", targetText)
			}
			return fmt.Sprintf("施加持续增益状态，强化己方%s战斗属性。", targetText)
		}
		switch logic.Formula.EffectType {
		case config.EffectTypePhysicalDamage:
			return fmt.Sprintf("消耗%d法力攻击敌方%s，造成物理伤害。", logic.CostMP, targetText)
		case config.EffectTypeMagicalDamage:
			return fmt.Sprintf("消耗%d法力施法攻击敌方%s，造成法术伤害。", logic.CostMP, targetText)
		case config.EffectTypeHealHP:
			return fmt.Sprintf("消耗%d法力滋养己方%s，恢复生命值。", logic.CostMP, targetText)
		case config.EffectTypeHealMP:
			return fmt.Sprintf("消耗%d法力调和灵脉，为己方%s恢复法力值。", logic.CostMP, targetText)
		}
	}
	switch tab {
	case SkillListTabMenXiu:
		return "门派心法修行，研习等级越高则基础战力提升越显著。"
	case SkillListTabTongXiu:
		return "修真界通用秘术，提升人物基础底蕴与生存能力。"
	case SkillListTabLife:
		return "日常采集与制作技艺，提升生活产出与专精等级。"
	default:
		return "本门传承秘技，随技能等级提升逐步增强实战威力。"
	}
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
	reqSect := SectName(int8(sect))
	if s.skillUI.listTab == SkillListTabTongXiu || s.skillUI.listTab == SkillListTabLife {
		reqSect = "通用"
	}
	reqLevel := int(curRow.Level)*3 + 1
	silverCost := int32(curRow.Level)*1200 + 800
	cultCost := int32(curRow.Level)*300 + 200

	view := SkillDetailView{
		Name:        curRow.ShownName(),
		IconID:      curRow.IconID,
		Level:       curRow.Level,
		MaxLevel:    curRow.MaxLevel,
		ReqLevel:    fmt.Sprintf("%d", reqLevel),
		ReqSect:     reqSect,
		ReqSilver:   fmt.Sprintf("%d", silverCost),
		ReqCult:     fmt.Sprintf("%d", cultCost),
		Description: resolveSkillDescription(curRow.Name, s.skillUI.listTab, logic, curRow.CanToggle),
		CanToggle:   curRow.CanToggle,
		IsToggled:   curRow.IsToggled,
	}

	refreshPkt := protocol.NewPacket(protocol.OpUIForm)
	refreshPkt.AddShort(5)
	refreshPkt.AddInt(SkillListFormID)
	_ = s.SendPacket(refreshPkt)

	uiBytes := BuildSkillDetailUI(view)
	zipBytes := ZipStoredBytes("187.ui", uiBytes)

	pkt := protocol.NewPacket(protocol.OpMapAssets)
	pkt.AddByte(44)
	pkt.AddByte(0)
	pkt.AddBytes(zipBytes)
	_ = s.SendPacket(pkt)

	openPkt := protocol.NewPacket(protocol.OpUIForm)
	openPkt.AddShort(1)
	openPkt.AddInt(SkillListFormID)
	openPkt.AddByte(0)
	_ = s.SendPacket(openPkt)

	_ = s.SendPacket(SkillChromePacket(SkillDetailChromeText()))
	_ = s.SendPacket(SkillDetailStylePacket())
	_ = s.SendPacket(SkillDetailNamePacket(view.Name, view.Level > 0))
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
	case SkillDetailToggle:
		if row.CanToggle {
			s.toggleSkillSwitch(row.Name)
			s.openSkillDetail(s.skillUI.detailRow)
		}
	case SkillDetailUpgrade:
		s.upgradeSkill(row.Name, 1, row.MaxLevel)
		s.openSkillDetail(s.skillUI.detailRow)
	case SkillDetailUpgradeMax:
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
			if IsSkillToggleable(sk.Name) {
				sk.AutoCast = (sk.Name == s.skillUI.activeToggleSkill)
			}
		}
		_ = s.SavePlayer()
	}
	s.sendCharacterSkillList()
	if s.battle != nil && s.battle.active && s.skillUI.activeToggleSkill != "" {
		if s.battle.spar != nil {
			if logic := config.GetSkillLogic(s.skillUI.activeToggleSkill); logic != nil {
				lvl, _ := s.LookupLearnedSkillLevel(s.skillUI.activeToggleSkill, logic.ClientID)
				if lvl <= 0 {
					lvl = 1
				}
				s.battle.spar.ApplyToggleSkill(s, s.skillUI.activeToggleSkill, logic, lvl)
			}
		} else {
			s.applyStartOfBattleToggleSkill()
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
	pageCount := SkillListPageCount(sect, s.skillUI.listTab)

	switch resourceID {
	case SkillTabMenJi:
		nextTab, nextPage = SkillListTabMenJi, 0
	case SkillTabMenXiu:
		nextTab, nextPage = SkillListTabMenXiu, 0
	case SkillTabTongXiu:
		nextTab, nextPage = SkillListTabTongXiu, 0
	case SkillTabLife:
		nextTab, nextPage = SkillListTabLife, 0
	case SkillPagePrev:
		if nextPage > 0 {
			nextPage--
		}
	case SkillPageNext:
		if nextPage < pageCount-1 {
			nextPage++
		}
	default:
		return false
	}

	if nextTab != s.skillUI.listTab {
		newPageCount := SkillListPageCount(sect, nextTab)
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
			if IsSkillToggleable(target.Name) {
				if enabled {
					s.skillUI.activeToggleSkill = target.Name
				} else if s.skillUI.activeToggleSkill == target.Name {
					s.skillUI.activeToggleSkill = ""
				}
				for _, sk := range s.player.Skills.Skills {
					if sk != nil && IsSkillToggleable(sk.Name) {
						sk.AutoCast = (sk.Name == s.skillUI.activeToggleSkill)
					}
				}
			} else {
				if enabled {
					for _, sk := range s.player.Skills.Skills {
						if sk != nil && !IsSkillToggleable(sk.Name) {
							sk.AutoCast = false
						}
					}
				}
				target.AutoCast = enabled
			}
			_ = s.SavePlayer()
		}
	}

	resp := protocol.NewPacket(protocol.OpSkillPacket)
	resp.AddByte(12)
	resp.AddInt(cid)
	resp.AddByte(int8(enabledVal))
	_ = s.SendPacket(resp)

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
	if row, ok := skillTableRowIndex(resourceID, extra); ok {
		s.openSkillDetail(row)
		return
	}
	if row, ok := skillRowIndex(resourceID); ok {
		s.handleSkillStatusClick(row)
		return
	}
	if resourceID == SkillSoftLeft {
		s.handleSkillActionLeftClick()
		return
	}
	if s.applySkillPageClick(resourceID) {
		s.rebuildSkillPage()
		return
	}
	s.sendCharacterSkillList()
}
