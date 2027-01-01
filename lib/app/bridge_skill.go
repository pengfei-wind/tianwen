package app

import (
	"tw_wind/config"
	"tw_wind/lib/protocol"
	"tw_wind/lib/skill"
)

// 技能面板与快捷栏桥梁实现，具体实现位于 lib/skill
const ShortcutSlotCount = skill.ShortcutSlotCount

type ShortcutSlot = skill.ShortcutSlot

func DefaultWorldShortcuts() []ShortcutSlot {
	return skill.DefaultWorldShortcuts()
}

func DefaultBattleShortcuts() []ShortcutSlot {
	return skill.DefaultBattleShortcuts()
}

func (s *GameSession) sendWorldShortcuts() {
	if s == nil || s.player == nil {
		return
	}
	_ = s.SendPacket(skill.BuildShortcutListPacket(1, s.player.EnsureWorldShortcuts()))
}

func (s *GameSession) sendBattleShortcuts() {
	if s == nil || s.player == nil {
		return
	}
	_ = s.SendPacket(skill.BuildShortcutListPacket(6, s.player.EnsureBattleShortcuts()))
}

func (s *GameSession) handleShortcutPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stage != StageInWorld || s.player == nil {
		return
	}
	skill.HandleShortcutPacket(&skillSessionAdapter{s: s}, pkt)
}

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
	defaultNames := make(map[string]bool, len(defaults))
	for _, sk := range defaults {
		defaultNames[sk.Name] = true
	}
	changed := false
	if sect == int(SectShushan) {
		deprecated := map[string]bool{
			"御剑诀":  true,
			"断岳斩":  true,
			"无极天罡": true,
			"紫霄剑芒": true,
			"化境归真": true,
		}
		for id, sk := range p.Skills.Skills {
			if sk != nil && deprecated[sk.Name] {
				delete(p.Skills.Skills, id)
				changed = true
			}
		}
	}
	for _, sk := range defaults {
		if existing, exists := p.Skills.Skills[sk.SkillID]; exists {
			if existing != nil {
				if existing.Name != sk.Name && !defaultNames[existing.Name] {
					existing.Name = sk.Name
					existing.CostType = sk.CostType
					existing.CostValue = sk.CostValue
					changed = true
				} else if existing.Name == sk.Name && (existing.CostType != sk.CostType || existing.CostValue != sk.CostValue) {
					existing.CostType = sk.CostType
					existing.CostValue = sk.CostValue
					changed = true
				}
			}
			continue
		}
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
	if changed {
		p.RecalculateStats()
		if s.stage == StageInWorld {
			s.SyncVitals()
		}
		_ = s.SavePlayer()
	}
	return changed
}

func (s *GameSession) sendPetSkillList() {
	if s == nil || s.player == nil {
		return
	}
	skill.SendPetSkillList(&skillSessionAdapter{s: s})
}

func (s *GameSession) sendCharacterSkillList() {
	if s == nil || s.player == nil {
		return
	}
	skill.SendCharacterSkillList(&skillSessionAdapter{s: s})
}

func (s *GameSession) openSkillPage() {
	if s == nil || s.player == nil {
		return
	}
	skill.OpenPanel(&skillSessionAdapter{s: s}, &s.skillUI)
}

func (s *GameSession) closeSkillPage() {
	if s == nil || s.player == nil {
		return
	}
	skill.ClosePanel(&skillSessionAdapter{s: s}, &s.skillUI)
}

func (s *GameSession) closeSkillDetail() {
	if s == nil || s.player == nil {
		return
	}
	skill.CloseDetail(&skillSessionAdapter{s: s}, &s.skillUI)
}

func (s *GameSession) handleSkillPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stage != StageInWorld || s.player == nil {
		return
	}
	skill.HandlePacket(&skillSessionAdapter{s: s}, &s.skillUI, pkt)
}

func (s *GameSession) handleSkillPanelAction(pkt *protocol.Packet, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	skill.HandlePanelAction(&skillSessionAdapter{s: s}, &s.skillUI, pkt, resourceID, extra)
}

func (s *GameSession) handleSkillSilverConfirmDialog() {
	if s == nil || s.player == nil {
		return
	}
	skill.HandleSilverConfirmDialog(&skillSessionAdapter{s: s}, &s.skillUI)
}

var (
	_ skill.ShortcutBridge = (*skillSessionAdapter)(nil)
	_ skill.SessionBridge  = (*skillSessionAdapter)(nil)
)

type skillSessionAdapter struct {
	s *GameSession
}

func (a *skillSessionAdapter) SendPacket(pkt *protocol.Packet) error {
	return a.s.SendPacket(pkt)
}

func (a *skillSessionAdapter) SendSystemNotice(msg string) {
	a.s.SendSystemNotice(msg)
}

func (a *skillSessionAdapter) SendFloatingNotice(msg string) {
	a.s.SendFloatingNotice(msg)
}

func (a *skillSessionAdapter) SendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string) {
	a.s.sendUIFormOpen(formID, fileName, uiBytes, popupMenus...)
}

func (a *skillSessionAdapter) SendUIFormClose(formID int32) {
	a.s.sendUIFormClose(formID)
}

func (a *skillSessionAdapter) SendOpenNativeForm(formID int32, mode int16, subCmd int16) {
	a.s.sendOpenNativeFormPacket(formID, mode, subCmd)
}

func (a *skillSessionAdapter) SendConfirmDialog(dialogID int32, prompt string) {
	a.s.sendConfirmDialogPacket(dialogID, prompt)
}

func (a *skillSessionAdapter) CloseMutuallyExclusivePanels() {
	a.s.closeMutuallyExclusivePanels()
}

func (a *skillSessionAdapter) SavePlayer() error {
	return a.s.SavePlayer()
}

func (a *skillSessionAdapter) SectCode() int {
	if a.s.player == nil {
		return 0
	}
	return int(a.s.player.SectCode)
}

func (a *skillSessionAdapter) NormalizedSectCode() int {
	sect := a.SectCode()
	if sect < 1 || sect > 8 {
		return int(SectShushan)
	}
	return sect
}

func (a *skillSessionAdapter) PlayerLevel() int {
	if a.s == nil || a.s.player == nil {
		return 0
	}
	return int(a.s.player.Level)
}

func (a *skillSessionAdapter) PlayerCultivation() int32 {
	if a.s == nil || a.s.player == nil {
		return 0
	}
	return a.s.player.Wealth.Cultivation
}

func (a *skillSessionAdapter) PlayerExp() int64 {
	if a.s == nil || a.s.player == nil {
		return 0
	}
	return a.s.player.Exp
}

func (a *skillSessionAdapter) PlayerReserveCoins() int64 {
	if a.s == nil || a.s.player == nil {
		return 0
	}
	return a.s.player.GetReserveCoins()
}

func (a *skillSessionAdapter) PlayerSilverCoins() int64 {
	if a.s == nil || a.s.player == nil {
		return 0
	}
	return a.s.player.GetSilver()
}

func (a *skillSessionAdapter) LookupSkillByClientID(clientID int32) (string, bool) {
	if a.s.player == nil || a.s.player.Skills.Skills == nil {
		return "", false
	}
	if sk, ok := a.s.player.Skills.Skills[clientID]; ok && sk != nil {
		return sk.Name, true
	}
	return "", false
}

func (a *skillSessionAdapter) LookupLearnedSkill(clientID int32, name string) (int16, bool) {
	if a.s.player == nil || a.s.player.Skills.Skills == nil {
		return 0, false
	}
	if sk, ok := a.s.player.Skills.Skills[clientID]; ok && sk != nil {
		return sk.Level, sk.AutoCast
	}
	for _, sk := range a.s.player.Skills.Skills {
		if sk != nil && sk.Name == name {
			return sk.Level, sk.AutoCast
		}
	}
	return 0, false
}

func (a *skillSessionAdapter) LookupDisplaySkill(name, shownName string) (int16, bool) {
	if a.s.player == nil || a.s.player.Skills.Skills == nil {
		return 0, false
	}
	for _, sk := range a.s.player.Skills.Skills {
		if sk != nil && (sk.Name == name || sk.Name == shownName) {
			return sk.Level, sk.AutoCast
		}
	}
	return 0, false
}

func (a *skillSessionAdapter) LookupBattleSkill(clientID int32, name string) (int16, bool) {
	return a.LookupLearnedSkill(clientID, name)
}

func (a *skillSessionAdapter) FindBagItemByProtoPrefix(prefix uint32) (string, int32, bool) {
	p := a.s.player
	if p == nil || p.Bag == nil {
		return "", 0, false
	}
	p.Bag.RLock()
	defer p.Bag.RUnlock()
	for _, it := range p.Bag.Slots {
		if it == nil || it.Count <= 0 {
			continue
		}
		if uint32(it.TemplateID)/10000 == prefix {
			return it.Name, it.TemplateID, true
		}
	}
	return "", 0, false
}

func (a *skillSessionAdapter) WorldShortcuts() []ShortcutSlot {
	return a.s.player.EnsureWorldShortcuts()
}

func (a *skillSessionAdapter) BattleShortcuts() []ShortcutSlot {
	return a.s.player.EnsureBattleShortcuts()
}

func (a *skillSessionAdapter) HasActivePet() bool {
	return a.s.player != nil && a.s.player.ActivePet() != nil
}

func (a *skillSessionAdapter) ActivePetModelID() int32 {
	if a.s.player == nil {
		return 0
	}
	if ap := a.s.player.ActivePet(); ap != nil {
		return ap.ModelID
	}
	return 0
}

func (a *skillSessionAdapter) EnsureCharacterSkills() bool {
	return a.s.ensureCharacterSkills()
}

func (a *skillSessionAdapter) CollectFabaoSkills() []skill.FabaoSkillEntry {
	specs := a.s.player.CollectEquippedFabaoSkills()
	out := make([]skill.FabaoSkillEntry, 0, len(specs))
	for _, sp := range specs {
		out = append(out, skill.FabaoSkillEntry{
			SkillID:     sp.SkillID,
			Name:        sp.Name,
			Description: sp.Description,
			IconID:      sp.IconID,
			CostMP:      sp.CostMP,
		})
	}
	return out
}

func (a *skillSessionAdapter) ResolveActiveToggleSkillName() string {
	return a.s.resolveToggleSkillNameLocked()
}

func (a *skillSessionAdapter) UpdateToggleAutoCast(activeName string) {
	if a.s.player != nil && a.s.player.Skills.Skills != nil {
		for _, sk := range a.s.player.Skills.Skills {
			if sk != nil && skill.IsToggleable(sk.Name) {
				sk.AutoCast = (sk.Name == activeName)
			}
		}
	}
}

func (a *skillSessionAdapter) SetSkillAutoCast(clientID int32, enabled bool) (bool, bool, string) {
	if a.s.player == nil || a.s.player.Skills.Skills == nil {
		return false, false, ""
	}
	var target *LearnedSkill
	if sk, ok := a.s.player.Skills.Skills[clientID]; ok {
		target = sk
	} else if logic := config.GetSkillLogicByID(clientID); logic != nil {
		for _, sk := range a.s.player.Skills.Skills {
			if sk != nil && sk.Name == logic.Name {
				target = sk
				break
			}
		}
	}
	if target == nil {
		return false, false, ""
	}
	if skill.IsToggleable(target.Name) {
		return true, true, target.Name
	}
	if enabled {
		for _, sk := range a.s.player.Skills.Skills {
			if sk != nil && !skill.IsToggleable(sk.Name) {
				sk.AutoCast = false
			}
		}
	}
	target.AutoCast = enabled
	return true, false, target.Name
}

func (a *skillSessionAdapter) UpgradeLearnedSkill(skillName string, addLevel, maxLevel int16, toMax bool) (int16, bool) {
	var target *LearnedSkill
	for _, sk := range a.s.player.Skills.Skills {
		if sk.Name == skillName {
			target = sk
			break
		}
	}
	if target == nil {
		target = &LearnedSkill{
			SkillID:   int32(110000 + len(a.s.player.Skills.Skills) + 1),
			Name:      skillName,
			Level:     0,
			CostType:  0,
			CostValue: 15,
		}
		a.s.player.Skills.Skills[target.SkillID] = target
	}
	if target.Level >= maxLevel {
		return target.Level, true
	}
	if toMax {
		target.Level = maxLevel
	} else {
		target.Level += addLevel
		if target.Level > maxLevel {
			target.Level = maxLevel
		}
	}
	if a.s.player != nil {
		a.s.player.RecalculateStats()
		a.s.SyncVitals()
		a.s.syncSceneRealmBadge()
	}
	return target.Level, false
}

func (a *skillSessionAdapter) UpgradeTongXiuSkill(skillName string, addLevels int16, cultCost int32, expCost, coinCost int64, allowSilverFallback bool) (int16, int64, int64, error) {
	spec, ok := skill.LookupTongXiuSpec(skillName)
	if !ok {
		return 0, 0, 0, nil
	}
	newLevel, usedReserve, usedSilver, err := a.s.player.LearnTongXiuSkill(spec, addLevels, cultCost, expCost, coinCost, allowSilverFallback)
	if err != nil {
		return newLevel, usedReserve, usedSilver, err
	}
	a.s.SyncVitals()
	a.s.SyncExperience()
	a.s.SyncWealth()
	a.s.syncSceneRealmBadge()
	return newLevel, usedReserve, usedSilver, nil
}

func (a *skillSessionAdapter) SyncBattleAutoSkill(clientID int32, enabled bool) {
	if a.s.InBattle() {
		battleEnv.OnBattleAutoSkillUpdated(a.s, clientID, enabled)
	}
}

func (a *skillSessionAdapter) SyncBattleToggleSkill(activeName string) {
	battleEnv.OnActiveToggleSkillChanged(a.s, activeName)
}
