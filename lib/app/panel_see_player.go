package app

import (
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/pet"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

var (
	seePlayerLeftSlots = []EquipSlot{
		EquipSlotShoulder,
		EquipSlotHelmet,
		EquipSlotWeapon,
		EquipSlotArmor,
		EquipSlotBracer,
		EquipSlotGloves,
	}
	seePlayerMidSlots = []EquipSlot{
		EquipSlotShoes,
	}
	seePlayerRightSlots = []EquipSlot{
		EquipSlotNecklace,
		EquipSlotCloak,
		EquipSlotWing,
		EquipSlotPants,
		EquipSlotBelt,
		EquipSlotTalisman,
		EquipSlotRingLeft,
		EquipSlotRingRgt,
		EquipSlotNone,
	}
	seePlayerLeftEmptyFrames  = []int{0, 1, 2, 3, 4, 5}
	seePlayerMidEmptyFrames   = []int{6}
	seePlayerRightEmptyFrames = []int{7, 8, 9, 10, 11, 12, 13, 14, 15}
)

type petMountSessionState struct {
	ownOpen       bool
	ownTab        int
	ownDetailOpen bool
	selectedIndex int
}

func (s *GameSession) getPetMountState() petMountSessionState {
	if s == nil {
		return petMountSessionState{}
	}
	return s.petMountUI
}

func (s *GameSession) setPetMountState(st petMountSessionState) {
	if s == nil {
		return
	}
	s.petMountUI = st
}

func (s *GameSession) clearPetMountOwnState() {
	if s == nil {
		return
	}
	s.petMountUI.ownOpen = false
	s.petMountUI.ownDetailOpen = false
}

func (s *GameSession) isPetMountOwnOpen() bool {
	return s != nil && s.petMountUI.ownOpen
}

func collectPlayerMounts(p *Player) []*Mount {
	if p == nil {
		return nil
	}
	var mounts []*Mount
	seen := make(map[*Mount]bool)
	if p.CurrentMount != nil {
		mounts = append(mounts, p.CurrentMount)
		seen[p.CurrentMount] = true
	}
	for _, m := range p.Mounts {
		if m == nil || seen[m] {
			continue
		}
		if p.CurrentMount != nil && p.CurrentMount.MountID > 0 && m.MountID == p.CurrentMount.MountID {
			continue
		}
		seen[m] = true
		mounts = append(mounts, m)
	}
	return mounts
}

func petMountTableRowCount(target *Player, tabKind int) int {
	if tabKind == ui.PetMountTabMountIdx {
		if n := len(collectPlayerMounts(target)); n > 0 {
			if n > ui.PetMountMaxVisibleRows {
				return ui.PetMountMaxVisibleRows
			}
			return n
		}
	}
	return 1
}

func formatSeePlayerEquipCells(target *Player, slots []EquipSlot, emptyFrames []int) string {
	cells := make([]string, len(slots))
	var equipMap map[int16]*Item
	if target != nil && target.Equipment != nil {
		target.Equipment.mu.RLock()
		equipMap = make(map[int16]*Item, len(target.Equipment.Slots))
		for k, v := range target.Equipment.Slots {
			equipMap[k] = v
		}
		target.Equipment.mu.RUnlock()
	}

	for i, slot := range slots {
		emptyCell := "&"
		if i < len(emptyFrames) && emptyFrames[i] >= 0 {
			emptyCell = fmt.Sprintf("%%5801616@%d@%d@0", emptyFrames[i], ui.SeePlayerEquipClickUp)
		}
		if slot == EquipSlotNone || equipMap == nil {
			cells[i] = emptyCell
			continue
		}
		item := equipMap[int16(slot)]
		if item == nil {
			cells[i] = emptyCell
			continue
		}
		item.SyncMetaFromTemplate()
		qTier := item.Quality
		if qTier < config.QualityCommon {
			qTier = config.QualityCommon
		}
		clientProto := config.ClientPrototypeID(item.TemplateID, qTier)
		// 已穿戴装备槽设 upID=0 触发客户端弹出“查看”菜单
		cells[i] = fmt.Sprintf("#%d@0@0@%d", uint32(clientProto), item.InstanceID)
	}
	return strings.Join(cells, "_@")
}

// newSeePlayerEquipPhotoPacket 构建查询玩家合并外观包（OpCode 1603 SubCmd 3），避免多包分拆重置骨架
func newSeePlayerEquipPhotoPacket(target *Player) *protocol.Packet {
	if target == nil || target.CharID <= 0 {
		return nil
	}
	wingEquipped, mainID, mirrorID, accentID := resolvePlayerWingAppearance(target)
	armor := resolvePlayerArmorAppearance(target)
	weaponClass, weaponImg, weaponEff := resolvePlayerWeaponAppearance(target)

	prof := weaponClass
	if weaponImg <= 0 {
		prof = defaultSpriteWeaponClass(target.SpriteID)
	}
	if prof < SectWushuang || prof > SectTianxuan {
		prof = SectShushan
	}

	type layerPair struct {
		pos int8
		id  int32
	}
	pairs := make([]layerPair, 0, 10)
	if wingEquipped {
		pairs = append(pairs,
			layerPair{pos: 17, id: mainID},
			layerPair{pos: 40, id: mirrorID},
			layerPair{pos: 41, id: accentID},
		)
	}
	pairs = append(pairs,
		layerPair{pos: int8(EquipSlotArmor), id: armor.ArmorID},
		layerPair{pos: int8(EquipSlotBelt), id: armor.BeltID},
		layerPair{pos: int8(EquipSlotPants), id: armor.PantsID},
		layerPair{pos: int8(EquipSlotCloak), id: armor.CloakID},
		layerPair{pos: int8(EquipSlotGloves), id: armor.GlovesID},
		layerPair{pos: int8(EquipSlotWeapon), id: weaponImg},
		layerPair{pos: 16, id: weaponEff},
	)

	posture := int8(0)
	if wingEquipped {
		posture = 2
	}

	pkt := protocol.NewPacket(protocol.OpAppearance)
	pkt.AddByte(3)
	pkt.AddInt(target.CharID)
	pkt.AddByte(prof)
	pkt.AddByte(int8(len(pairs)))
	for _, pair := range pairs {
		pkt.AddByte(pair.pos)
		pkt.AddInt(pair.id)
	}
	pkt.AddByte(posture)
	return pkt
}

func (s *GameSession) resolveInspectTargetPlayer(charID int32, name string) *Player {
	trimmedName := strings.TrimSpace(name)
	if s.player != nil {
		if charID > 0 && s.player.CharID == charID {
			return s.player
		}
		if charID <= 0 && trimmedName != "" && s.player.Name == trimmedName {
			return s.player
		}
	}

	if charID > 0 {
		if p, ok := OnlinePlayers.FindPlayerByCharID(charID); ok && p != nil {
			return p
		}
		if sess, ok := GlobalSceneHub.GetSession(charID); ok && sess != nil && sess.player != nil {
			return sess.player
		}
		if GlobalStore != nil {
			if rec, err := GlobalStore.GetCharacter(charID); err == nil && rec != nil {
				if loaded, loadErr := NewPlayerFromRecord(rec); loadErr == nil && loaded != nil {
					return loaded
				}
			}
		}
		return nil
	}

	if trimmedName != "" {
		if p, ok := OnlinePlayers.FindPlayerByName(trimmedName); ok && p != nil {
			return p
		}
		if entry, ok := GlobalSceneHub.FindEntryByName(trimmedName); ok && entry.session != nil && entry.session.player != nil {
			return entry.session.player
		}
		if GlobalStore != nil {
			if rec, err := GlobalStore.GetCharacterByName(trimmedName); err == nil && rec != nil {
				if loaded, loadErr := NewPlayerFromRecord(rec); loadErr == nil && loaded != nil {
					return loaded
				}
			}
		}
	}
	return nil
}

func formatSeePlayerDeedsText(target *Player) string {
	if target == nil {
		return ""
	}
	pb := ComputePlayerPowerBreakdown(target)
	badgeName := StrengthBadgeName(StrengthBadgeFromPower(pb.GrandTotal))
	vipText := "*0无"
	if ClampVipLevel(target.VipLevel) > 0 {
		vipText = "*6" + FormatVipLabel(target.VipLevel)
	}
	lines := []string{
		fmt.Sprintf("*9【%s】人物事迹", target.Name),
		fmt.Sprintf("*9VIP等级：%s", vipText),
		fmt.Sprintf("*9当前等级：*0%d 级（%d转）", target.Level, target.Reincarnation),
		fmt.Sprintf("*9门派出身：*0%s · %s", target.RaceName(), target.SectName()),
		fmt.Sprintf("*9综合实力：*6%d（%s阶）", pb.GrandTotal, badgeName),
		fmt.Sprintf("*9基础实力：*0%d   *9额外实力：*0%d", pb.BaseTotal, pb.ExtraTotal),
		fmt.Sprintf("*9武魂修行：*0+%d   *9魔魂修行：*0+%d", pb.WuhunLevelPower, pb.MohunCountPower+pb.MohunQualityPower+pb.MohunLevelPower),
		fmt.Sprintf("*9气血 / 法力：*2%d / %d", target.TotalStats.MaxHP, target.TotalStats.MaxMP),
		fmt.Sprintf("*9物攻 / 法攻：*0%d / %d", target.TotalStats.PhysAtk, target.TotalStats.MagAtk),
		fmt.Sprintf("*9物防 / 法防：*0%d / %d", target.TotalStats.PhysDef, target.TotalStats.MagDef),
	}
	return strings.Join(lines, "_")
}

func formatSeePlayerMohunText(target *Player) string {
	if target == nil {
		return ""
	}
	lines := []string{
		fmt.Sprintf("*9【%s】法宝与魔魂一览", target.Name),
	}

	var talisman *Item
	if target.Equipment != nil {
		target.Equipment.mu.RLock()
		talisman = target.Equipment.Slots[int16(EquipSlotTalisman)]
		target.Equipment.mu.RUnlock()
	}
	if talisman != nil {
		lines = append(lines, fmt.Sprintf("*9佩戴法宝：*5%s（%d品 %d级 %d孔）", talisman.Name, talisman.Quality, talisman.RequiredLevel, talisman.SocketCount))
	} else {
		lines = append(lines, "*9佩戴法宝：*0暂未穿戴")
	}

	ms := target.EnsureMohun()
	lines = append(lines, "*9人物已镶嵌魔魂：")
	equippedOrbs := 0
	for i := 0; i < MohunEquipSlotCount; i++ {
		orb := ms.Equipped[i]
		if orb == nil {
			continue
		}
		equippedOrbs++
		lines = append(lines, fmt.Sprintf("*0  %d号位：%s（%d级 %s）", i+1, orb.Name, orb.Level, FormatMohunStatDesc(orb)))
	}
	if equippedOrbs == 0 {
		lines = append(lines, "*0  暂未装配魔魂珠")
	}

	ws := target.EnsureMartialSoul()
	tier := WuhunSetTier(ws.SlotStars)
	totalStars := 0
	for _, star := range ws.SlotStars {
		totalStars += int(star)
	}
	lines = append(lines, fmt.Sprintf("*9武魂共鸣：*0累计 %d 星（%d阶共鸣）", totalStars, tier))
	return strings.Join(lines, "_")
}

func findOnlineSessionForPlayer(target *Player) *GameSession {
	if target == nil {
		return nil
	}
	if target.CharID > 0 {
		if sess, ok := GlobalSceneHub.GetSession(target.CharID); ok && sess != nil && !sess.isClosed() {
			return sess
		}
	}
	if OnlinePlayers != nil {
		OnlinePlayers.mu.RLock()
		if target.AccountID > 0 {
			if sess := OnlinePlayers.sessions[target.AccountID]; sess != nil && !sess.isClosed() {
				if sess.player == target || (target.CharID > 0 && sess.player != nil && sess.player.CharID == target.CharID) {
					OnlinePlayers.mu.RUnlock()
					return sess
				}
			}
		}
		for _, sess := range OnlinePlayers.sessions {
			if sess != nil && !sess.isClosed() && sess.player != nil &&
				((target.CharID > 0 && sess.player.CharID == target.CharID) || sess.player == target) {
				OnlinePlayers.mu.RUnlock()
				return sess
			}
		}
		OnlinePlayers.mu.RUnlock()
	}
	return nil
}

func formatMountBonusBrief(m *Mount) string {
	if m == nil {
		return "无"
	}
	b := m.StatBonus
	var parts []string
	if b.Speed > 0 {
		parts = append(parts, fmt.Sprintf("速+%d", b.Speed))
	}
	if b.MaxHP > 0 {
		parts = append(parts, fmt.Sprintf("血+%d", b.MaxHP))
	}
	if b.PhysAtk > 0 {
		parts = append(parts, fmt.Sprintf("物攻+%d", b.PhysAtk))
	}
	if b.MagAtk > 0 {
		parts = append(parts, fmt.Sprintf("法攻+%d", b.MagAtk))
	}
	if b.PhysDef > 0 {
		parts = append(parts, fmt.Sprintf("物防+%d", b.PhysDef))
	}
	if b.MagDef > 0 {
		parts = append(parts, fmt.Sprintf("法防+%d", b.MagDef))
	}
	if len(parts) == 0 {
		return "基础"
	}
	if len(parts) > 2 {
		parts = parts[:2]
	}
	return strings.Join(parts, " ")
}

func formatSeePlayerMountDetailText(target *Player, idx int) string {
	if target == nil {
		return ""
	}
	mounts := collectPlayerMounts(target)
	if len(mounts) == 0 {
		return fmt.Sprintf("*9【%s】坐骑详情__*0对方当前暂未拥有坐骑。", target.Name)
	}
	if idx < 0 || idx >= len(mounts) {
		idx = 0
	}
	m := mounts[idx]
	statusText := "休息中"
	if m.IsRiding || (target.CurrentMount != nil && (target.CurrentMount == m || (m.MountID > 0 && target.CurrentMount.MountID == m.MountID))) {
		statusText = "骑乘中"
	}
	b := m.StatBonus
	lines := []string{
		fmt.Sprintf("*9【%s】坐骑属性详情", target.Name),
		fmt.Sprintf("*9坐骑名称：*6%s", m.Name),
		fmt.Sprintf("*9当前状态：*3%s", statusText),
		fmt.Sprintf("*9气血 / 法力加成：*0+%d / +%d", b.MaxHP, b.MaxMP),
		fmt.Sprintf("*9物攻 / 法攻加成：*0+%d / +%d", b.PhysAtk, b.MagAtk),
		fmt.Sprintf("*9物防 / 法防加成：*0+%d / +%d", b.PhysDef, b.MagDef),
		fmt.Sprintf("*9速度加成：*0+%d", b.Speed),
	}
	return strings.Join(lines, "_")
}

func formatSeePlayerPetDetailText(target *Player) string {
	if target == nil {
		return ""
	}
	target.RecalculatePetStats()
	cult := target.PetCultivations
	ms := target.EnsureMohun()
	view := pet.DetailView{
		OwnerName: target.Name,
		Cultivation: pet.CultivationSummary{
			AttackLevel:  int16(cult.AttackLevel),
			DefenseLevel: int16(cult.DefenseLevel),
			MagDefLevel:  int16(cult.MagDefLevel),
			SealResLevel: int16(cult.SealResLevel),
		},
	}
	if activePet := target.ActivePet(); activePet != nil {
		view.HasPet = true
		view.Pet = activePet.toAttrSummary(target.CharID)
	} else if len(target.Pets) > 0 && target.Pets[0] != nil {
		view.HasPet = true
		view.Pet = target.Pets[0].toAttrSummary(target.CharID)
	}
	for i := 0; i < MohunEquipSlotCount; i++ {
		orb := ms.PetEquipped[i]
		if orb == nil {
			continue
		}
		view.EquippedMohun = append(view.EquippedMohun, pet.MohunDetailItem{
			SlotIndex: i,
			Name:      orb.Name,
			Level:     orb.Level,
			StatDesc:  FormatMohunStatDesc(orb),
		})
	}
	return pet.FormatDetailText(view)
}

func (s *GameSession) populatePetMountSharedView(ids ui.PetMountWidgetIDs, target *Player, tabKind int) {
	if target == nil {
		return
	}
	if tabKind == ui.PetMountTabMountIdx {
		mounts := collectPlayerMounts(target)
		s.sendUIText(ids.Col1, "9名称")
		s.sendUIText(ids.Col2, "9状态")
		s.sendUIText(ids.Col3, "9属性")

		if len(mounts) == 0 {
			s.sendUIText(ids.Avatar, "0无坐骑")
			s.sendUIText(ids.Info1, "*9当前坐骑：*0未骑乘")
			s.sendUIText(ids.Info2, "*9骑乘状态：*0无坐骑")
			s.sendUIText(ids.Info3, "*9拥有坐骑：*00 匹")
			row := []string{
				fmt.Sprintf("0暂无坐骑@%d@1", ui.SeePlayerEquipClickUp),
				fmt.Sprintf("0—@%d@1", ui.SeePlayerEquipClickUp),
				fmt.Sprintf("0无加成@%d@1", ui.SeePlayerEquipClickUp),
			}
			s.sendUIText(ids.Table, strings.Join(row, "_@"))
			return
		}

		activeMount := target.CurrentMount
		if activeMount == nil {
			activeMount = mounts[0]
		}
		if activeMount.SpriteID > 0 {
			s.sendUIText(ids.Avatar, fmt.Sprintf("^%d@0@0@0", activeMount.SpriteID))
		} else {
			s.sendUIText(ids.Avatar, "6坐骑")
		}
		ridingCount := 0
		for _, m := range mounts {
			if m.IsRiding || (target.CurrentMount != nil && (target.CurrentMount == m || (m.MountID > 0 && target.CurrentMount.MountID == m.MountID))) {
				ridingCount++
			}
		}
		if target.CurrentMount != nil {
			s.sendUIText(ids.Info1, fmt.Sprintf("*9当前坐骑：*6%s", target.CurrentMount.Name))
			s.sendUIText(ids.Info2, "*9骑乘状态：*3骑乘中")
		} else {
			s.sendUIText(ids.Info1, fmt.Sprintf("*9展示坐骑：*0%s", activeMount.Name))
			s.sendUIText(ids.Info2, "*9骑乘状态：*0休息中")
		}
		s.sendUIText(ids.Info3, fmt.Sprintf("*9拥有坐骑：*0%d 匹（%d骑乘）", len(mounts), ridingCount))

		limit := len(mounts)
		if limit > ui.PetMountMaxVisibleRows {
			limit = ui.PetMountMaxVisibleRows
		}
		cells := make([]string, 0, limit*ui.PetMountTableCols)
		for i := 0; i < limit; i++ {
			m := mounts[i]
			isRiding := m.IsRiding || (target.CurrentMount != nil && (target.CurrentMount == m || (m.MountID > 0 && target.CurrentMount.MountID == m.MountID)))
			colorDigit := "0"
			stateLabel := "休息"
			if isRiding {
				colorDigit = "6"
				stateLabel = "骑乘"
			}
			cells = append(cells,
				fmt.Sprintf("%s%s@%d@%d", colorDigit, m.Name, ui.SeePlayerEquipClickUp, i+1),
				fmt.Sprintf("%s%s@%d@%d", colorDigit, stateLabel, ui.SeePlayerEquipClickUp, i+1),
				fmt.Sprintf("0%s@%d@%d", formatMountBonusBrief(m), ui.SeePlayerEquipClickUp, i+1),
			)
		}
		s.sendUIText(ids.Table, strings.Join(cells, "_@"))
		return
	}

	target.RecalculatePetStats()
	ms := target.EnsureMohun()
	petMohunCount := 0
	for _, orb := range ms.PetEquipped {
		if orb != nil {
			petMohunCount++
		}
	}
	cult := target.PetCultivations
	s.sendUIText(ids.Col1, "9宠物")
	s.sendUIText(ids.Col2, "9状态")
	s.sendUIText(ids.Col3, "9魔魂/修炼")

	if len(target.Pets) == 0 {
		s.sendUIText(ids.Avatar, "9宠物")
		s.sendUIText(ids.Info1, "*9出战宠物：*0暂无出战")
		s.sendUIText(ids.Info2, fmt.Sprintf("*9宠物魔魂：*6%d / %d 颗", petMohunCount, MohunEquipSlotCount))
		s.sendUIText(ids.Info3, fmt.Sprintf("*9宠物修炼：*0攻%d 防%d 法%d 抗%d", cult.AttackLevel, cult.DefenseLevel, cult.MagDefLevel, cult.SealResLevel))
		row := []string{
			fmt.Sprintf("0出战宠物栏@%d@1", ui.SeePlayerEquipClickUp),
			fmt.Sprintf("0未出战@%d@1", ui.SeePlayerEquipClickUp),
			fmt.Sprintf("6魔魂%d颗@%d@1", petMohunCount, ui.SeePlayerEquipClickUp),
		}
		s.sendUIText(ids.Table, strings.Join(row, "_@"))
		return
	}

	activePet := target.ActivePet()
	displayPet := activePet
	if displayPet == nil {
		displayPet = target.Pets[0]
	}
	if displayPet != nil && displayPet.ModelID > 0 {
		s.sendUIText(ids.Avatar, fmt.Sprintf("^%d@0@0@0", displayPet.ModelID))
	} else {
		s.sendUIText(ids.Avatar, "9宠物")
	}
	if activePet != nil {
		s.sendUIText(ids.Info1, fmt.Sprintf("*9出战宠物：*6%s", activePet.Name))
	} else {
		s.sendUIText(ids.Info1, "*9出战宠物：*0休息中")
	}
	s.sendUIText(ids.Info2, fmt.Sprintf("*9宠物魔魂：*6%d / %d 颗", petMohunCount, MohunEquipSlotCount))
	if displayPet != nil {
		s.sendUIText(ids.Info3, fmt.Sprintf("*9气血/攻击：*0%d / %d", displayPet.MaxHP, displayPet.TotalStats.PhysAtk))
	} else {
		s.sendUIText(ids.Info3, fmt.Sprintf("*9宠物修炼：*0攻%d 防%d 法%d 抗%d", cult.AttackLevel, cult.DefenseLevel, cult.MagDefLevel, cult.SealResLevel))
	}

	limit := len(target.Pets)
	if limit > ui.PetMountMaxVisibleRows {
		limit = ui.PetMountMaxVisibleRows
	}
	cells := make([]string, 0, limit*ui.PetMountTableCols)
	for i := 0; i < limit; i++ {
		pet := target.Pets[i]
		if pet == nil {
			continue
		}
		colorDigit := "0"
		stateLabel := "休息"
		if pet.Active {
			colorDigit = "6"
			stateLabel = "出战"
		}
		cells = append(cells,
			fmt.Sprintf("%s%s@%d@%d", colorDigit, pet.Name, ui.SeePlayerEquipClickUp, i+1),
			fmt.Sprintf("%s%s@%d@%d", colorDigit, stateLabel, ui.SeePlayerEquipClickUp, i+1),
			fmt.Sprintf("6魔魂%d颗@%d@%d", petMohunCount, ui.SeePlayerEquipClickUp, i+1),
		)
	}
	s.sendUIText(ids.Table, strings.Join(cells, "_@"))
}

func (s *GameSession) refreshSeePlayerView(target *Player) {
	if s.player == nil || target == nil {
		return
	}
	target.RecalculateStats()
	pb := ComputePlayerPowerBreakdown(target)
	badge := StrengthBadgeFromPower(pb.GrandTotal)

	s.sendUIText(ui.SeePlayerFormBase, "查询玩家_@确定_@返回")

	if s.seePlayerUI.subView == ui.SeePlayerSubViewMohun {
		s.sendUIText(ui.SeePlayerSubBody, formatSeePlayerMohunText(target))
		return
	}
	if s.seePlayerUI.subView == ui.SeePlayerSubViewMountDetail {
		st := s.getPetMountState()
		s.sendUIText(ui.SeePlayerFormBase, "坐骑详情_@_@返回")
		s.sendUIText(ui.SeePlayerSubBody, formatSeePlayerMountDetailText(target, st.selectedIndex))
		return
	}
	if s.seePlayerUI.subView == ui.SeePlayerSubViewPetDetail {
		s.sendUIText(ui.SeePlayerFormBase, "宠物详情_@_@返回")
		s.sendUIText(ui.SeePlayerSubBody, formatSeePlayerPetDetailText(target))
		return
	}

	tabSpecs := []struct {
		id    int32
		idx   int
		label string
	}{
		{ui.SeePlayerTabBasic, ui.SeePlayerTabBasicIdx, "基本"},
		{ui.SeePlayerTabDeeds, ui.SeePlayerTabDeedsIdx, "事迹"},
		{ui.SeePlayerTabPet, ui.SeePlayerTabPetIdx, "宠物"},
		{ui.SeePlayerTabMount, ui.SeePlayerTabMountIdx, "坐骑"},
	}
	for _, spec := range tabSpecs {
		prefix := "0"
		if spec.idx == s.seePlayerUI.tab {
			prefix = "6"
		}
		s.sendUIText(spec.id, prefix+spec.label)
	}

	switch s.seePlayerUI.tab {
	case ui.SeePlayerTabDeedsIdx:
		s.sendUIText(ui.SeePlayerSubBody, formatSeePlayerDeedsText(target))
		return
	case ui.SeePlayerTabPetIdx:
		s.populatePetMountSharedView(ui.SeePlayerPetMountIDs, target, ui.PetMountTabPetIdx)
		return
	case ui.SeePlayerTabMountIdx:
		s.populatePetMountSharedView(ui.SeePlayerPetMountIDs, target, ui.PetMountTabMountIdx)
		return
	}

	spriteID := target.SpriteID
	if spriteID <= 0 {
		spriteID = 100411
	}
	titleText := target.Title
	if titleText == "" {
		titleText = "无"
	}
	spouseText := target.Social.Spouse
	if spouseText == "" {
		spouseText = "无"
	}
	guildText := target.Social.GuildName
	if guildText == "" {
		guildText = "无"
	}

	s.sendUIText(ui.SeePlayerEquipLeftTable, formatSeePlayerEquipCells(target, seePlayerLeftSlots, seePlayerLeftEmptyFrames))
	s.sendUIText(ui.SeePlayerEquipMidTable, formatSeePlayerEquipCells(target, seePlayerMidSlots, seePlayerMidEmptyFrames))
	s.sendUIText(ui.SeePlayerEquipRightTable, formatSeePlayerEquipCells(target, seePlayerRightSlots, seePlayerRightEmptyFrames))
	s.sendUIText(ui.SeePlayerBadgeTable, fmt.Sprintf("%%5961515@%d", badge))
	s.sendUIText(ui.SeePlayerAvatarWidget, fmt.Sprintf("^%d@0@0@0", spriteID))

	s.sendUIText(ui.SeePlayerInfoName, fmt.Sprintf("0名称：  %s", target.Name))
	s.sendUIText(ui.SeePlayerInfoRace, fmt.Sprintf("0种族：  %s", target.RaceName()))
	s.sendUIText(ui.SeePlayerInfoTitle, fmt.Sprintf("0称号：  %s", titleText))
	s.sendUIText(ui.SeePlayerInfoSect, fmt.Sprintf("0门派：  %s", target.SectName()))
	s.sendUIText(ui.SeePlayerInfoSpouse, fmt.Sprintf("0配偶：  %s", spouseText))
	s.sendUIText(ui.SeePlayerInfoLevel, fmt.Sprintf("0等级：  %d", target.Level))
	s.sendUIText(ui.SeePlayerInfoReinc, fmt.Sprintf("0转世：  %d转", target.Reincarnation))
	s.sendUIText(ui.SeePlayerInfoPower, fmt.Sprintf("0实力：  %d", pb.GrandTotal))
	s.sendUIText(ui.SeePlayerInfoGuild, fmt.Sprintf("0帮派：  %s", guildText))

	if appearPkt := newSeePlayerEquipPhotoPacket(target); appearPkt != nil {
		_ = s.SendPacket(appearPkt)
	}
}

func (s *GameSession) openSeePlayerView(target *Player, tab int, subView int) bool {
	if s == nil || s.player == nil || target == nil {
		return false
	}
	if tab < ui.SeePlayerTabBasicIdx || tab > ui.SeePlayerTabMountIdx {
		tab = ui.SeePlayerTabBasicIdx
	}

	s.closeMutuallyExclusivePanels()
	s.seePlayerUI.pageOpen = true
	s.seePlayerUI.tab = tab
	s.seePlayerUI.subView = subView
	s.seePlayerUI.targetID = target.CharID
	s.seePlayerUI.targetName = target.Name

	petMountRows := 1
	if tab == ui.SeePlayerTabMountIdx {
		petMountRows = petMountTableRowCount(target, ui.PetMountTabMountIdx)
	}
	uiBytes := ui.BuildSeePlayerUI(tab, subView, petMountRows)
	if tab == ui.SeePlayerTabBasicIdx && subView == ui.SeePlayerSubViewMain {
		s.sendUIFormOpen(ui.SeePlayerFormID, "18.ui", uiBytes, "查看@1")
	} else {
		s.sendUIFormOpen(ui.SeePlayerFormID, "18.ui", uiBytes)
	}

	_ = s.SendPacket(ui.SeePlayerStyleFlagsPacket(tab, subView))
	s.refreshSeePlayerView(target)
	return true
}

// OpenSeePlayerPanel 打开查询玩家面板（Form 18）
func (s *GameSession) OpenSeePlayerPanel(targetCharID int32, targetName string) bool {
	if s == nil || s.player == nil {
		return false
	}
	target := s.resolveInspectTargetPlayer(targetCharID, targetName)
	if target == nil {
		s.SendFloatingNotice("未能找到该玩家的信息")
		return false
	}
	if !s.openSeePlayerView(target, ui.SeePlayerTabBasicIdx, ui.SeePlayerSubViewMain) {
		return false
	}
	if target != s.player && target.CharID != s.player.CharID {
		if targetSess := findOnlineSessionForPlayer(target); targetSess != nil {
			targetSess.SendPrivateSystemNotice(target.Name, fmt.Sprintf("*0%s正在查看你的装备", s.player.Name))
		}
	}
	return true
}

func (s *GameSession) closeSeePlayerPanel() {
	s.seePlayerUI.reset()
	s.clearMohunInspectState()
	s.sendUIFormClose(ui.SeePlayerFormID)
}

func (s *GameSession) handleSeePlayerEquipTableClick(pkt *protocol.Packet, target *Player, slots []EquipSlot, extra int32) {
	if s.player == nil || target == nil || target.Equipment == nil {
		return
	}

	actionCode := int32(0)
	if pkt != nil && len(pkt.Elements) >= 7 {
		if aVal, ok := pkt.GetInteger(6); ok {
			actionCode = int32(aVal)
		}
	}

	var clicked *Item
	target.Equipment.mu.RLock()
	if len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok {
			idx := int(cellVal)
			if idx >= 0 && idx < len(slots) && slots[idx] != EquipSlotNone {
				clicked = target.Equipment.Slots[int16(slots[idx])]
			}
		}
	}
	if clicked == nil && len(pkt.Elements) >= 4 {
		if idVal, ok := pkt.GetInteger(3); ok && idVal > 0 {
			for _, slot := range slots {
				if slot == EquipSlotNone {
					continue
				}
				if it := target.Equipment.Slots[int16(slot)]; it != nil && (it.InstanceID == idVal || int32(it.InstanceID) == int32(idVal)) {
					clicked = it
					break
				}
			}
		}
	}
	if clicked == nil && len(pkt.Elements) < 9 && extra != ui.SeePlayerEquipClickUp {
		if extra > 0 {
			for _, slot := range slots {
				if slot == EquipSlotNone {
					continue
				}
				if it := target.Equipment.Slots[int16(slot)]; it != nil && int32(it.InstanceID) == extra {
					clicked = it
					break
				}
			}
		}
		if clicked == nil && extra >= 0 && int(extra) < len(slots) && slots[int(extra)] != EquipSlotNone {
			clicked = target.Equipment.Slots[int16(slots[int(extra)])]
		}
	}

	if clicked == nil {
		target.Equipment.mu.RUnlock()
		s.SendFloatingNotice("该部位尚未穿戴装备")
		return
	}
	if actionCode != 1 {
		target.Equipment.mu.RUnlock()
		return
	}
	protoID, desc := formatItemDetailSnapshot(clicked, s.player.effectiveSectCode())
	target.Equipment.mu.RUnlock()

	s.sendItemDetailPacket(protoID, desc)
}

func resolveClickedPetMountRow(pkt *protocol.Packet, extra int32) int {
	if pkt != nil && len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok && cellVal >= 0 {
			return int(cellVal) / ui.PetMountTableCols
		}
	}
	if pkt != nil && len(pkt.Elements) >= 4 {
		if tokVal, ok := pkt.GetInteger(3); ok && tokVal > 0 {
			return int(tokVal) - 1
		}
	}
	if extra >= 0 && extra != ui.SeePlayerEquipClickUp {
		return int(extra) / ui.PetMountTableCols
	}
	return 0
}

func (s *GameSession) handleSeePlayerUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}
	if subCmd == 5 {
		s.seePlayerUI.close()
		return
	}

	target := s.resolveInspectTargetPlayer(s.seePlayerUI.targetID, s.seePlayerUI.targetName)
	if resourceID == ui.SeePlayerSoftRight {
		if (s.seePlayerUI.subView == ui.SeePlayerSubViewMountDetail || s.seePlayerUI.subView == ui.SeePlayerSubViewPetDetail) && target != nil {
			s.openSeePlayerView(target, s.seePlayerUI.tab, ui.SeePlayerSubViewMain)
			return
		}
		if s.seePlayerUI.subView == ui.SeePlayerSubViewMohun && target != nil {
			s.openSeePlayerView(target, ui.SeePlayerTabBasicIdx, ui.SeePlayerSubViewMain)
			return
		}
		s.closeSeePlayerPanel()
		return
	}

	if target == nil {
		s.SendFloatingNotice("目标玩家已下线或不存在")
		s.closeSeePlayerPanel()
		return
	}

	switch resourceID {
	case ui.SeePlayerTabBasic:
		s.openSeePlayerView(target, ui.SeePlayerTabBasicIdx, ui.SeePlayerSubViewMain)
	case ui.SeePlayerTabDeeds:
		s.openSeePlayerView(target, ui.SeePlayerTabDeedsIdx, ui.SeePlayerSubViewMain)
	case ui.SeePlayerTabPet:
		s.openSeePlayerView(target, ui.SeePlayerTabPetIdx, ui.SeePlayerSubViewMain)
	case ui.SeePlayerTabMount:
		s.openSeePlayerView(target, ui.SeePlayerTabMountIdx, ui.SeePlayerSubViewMain)
	case ui.SeePlayerPetMountTable:
		st := s.getPetMountState()
		st.selectedIndex = resolveClickedPetMountRow(pkt, extra)
		s.setPetMountState(st)
		if s.seePlayerUI.tab == ui.SeePlayerTabMountIdx {
			s.openSeePlayerView(target, ui.SeePlayerTabMountIdx, ui.SeePlayerSubViewMountDetail)
		} else {
			s.openSeePlayerView(target, ui.SeePlayerTabPetIdx, ui.SeePlayerSubViewPetDetail)
		}
	case ui.SeePlayerEquipLeftTable:
		s.handleSeePlayerEquipTableClick(pkt, target, seePlayerLeftSlots, extra)
	case ui.SeePlayerEquipMidTable:
		s.handleSeePlayerEquipTableClick(pkt, target, seePlayerMidSlots, extra)
	case ui.SeePlayerEquipRightTable:
		s.handleSeePlayerEquipTableClick(pkt, target, seePlayerRightSlots, extra)
	case ui.SeePlayerBtnMohun:
		s.OpenSeePlayerMohunPanel(target)
	case ui.SeePlayerBtnTeam:
		s.handleTeamInvite(s.player.CharID, target.CharID)
	case ui.SeePlayerBtnFriend:
		s.handleSeePlayerAddFriend(target)
	case ui.SeePlayerBtnBlock:
		s.handleSeePlayerAddBlacklist(target)
	case ui.SeePlayerBtnChat:
		if target.CharID == s.player.CharID {
			s.SendFloatingNotice("不能对自己发起私聊")
			return
		}
		targetName := target.Name
		s.closeSeePlayerPanel()

		openChatPkt := protocol.NewPacket(protocol.OpUIForm)
		openChatPkt.AddShort(1)
		openChatPkt.AddInt(ui.PrivateChatFormID)
		openChatPkt.AddByte(0)
		_ = s.SendPacket(openChatPkt)

		s.sendUIText(ui.PrivateChatTargetInputID, targetName)
	case ui.SeePlayerBtnGift:
		s.OpenGiftPanel(target)
	}
}

// OpenPetMountPanel 打开个人宠物与坐骑面板（Form 190）
func (s *GameSession) OpenPetMountPanel(tab int) bool {
	if s == nil || s.player == nil {
		return false
	}
	if tab != ui.PetMountTabMountIdx {
		tab = ui.PetMountTabPetIdx
	}
	return s.openOwnPetMountView(tab, false)
}

func (s *GameSession) openOwnPetMountView(tab int, detailOpen bool) bool {
	if s == nil || s.player == nil {
		return false
	}
	if tab != ui.PetMountTabMountIdx {
		tab = ui.PetMountTabPetIdx
	}

	s.closeMutuallyExclusivePanels()

	st := s.getPetMountState()
	st.ownOpen = true
	st.ownTab = tab
	st.ownDetailOpen = detailOpen
	s.setPetMountState(st)

	rows := petMountTableRowCount(s.player, tab)
	showActions := tab == ui.PetMountTabMountIdx && len(collectPlayerMounts(s.player)) > 0
	s.sendUIFormOpen(ui.PetMountFormID, "190.ui", ui.BuildPetMountUI(tab, detailOpen, rows, showActions))

	_ = s.SendPacket(ui.PetMountStyleFlagsPacket(tab, detailOpen))
	s.refreshOwnPetMountView(tab, detailOpen, st.selectedIndex)
	return true
}

func (s *GameSession) refreshOwnPetMountView(tab int, detailOpen bool, selectedIdx int) {
	if s.player == nil {
		return
	}
	if detailOpen {
		if tab == ui.PetMountTabMountIdx {
			s.sendUIText(ui.PetMountFormBase, "坐骑详情_@_@返回")
			s.sendUIText(ui.PetMountSubBody, formatSeePlayerMountDetailText(s.player, selectedIdx))
		} else {
			s.sendUIText(ui.PetMountFormBase, "宠物详情_@_@返回")
			s.sendUIText(ui.PetMountSubBody, formatSeePlayerPetDetailText(s.player))
		}
		return
	}

	if tab == ui.PetMountTabMountIdx {
		s.sendUIText(ui.PetMountFormBase, "坐骑_@_@返回")
		s.sendUIText(ui.PetMountTabPet, "0宠物")
		s.sendUIText(ui.PetMountTabMount, "6坐骑")
	} else {
		s.sendUIText(ui.PetMountFormBase, "宠物_@_@返回")
		s.sendUIText(ui.PetMountTabPet, "6宠物")
		s.sendUIText(ui.PetMountTabMount, "0坐骑")
	}
	s.populatePetMountSharedView(ui.OwnPetMountIDs, s.player, tab)
}

func (s *GameSession) closeOwnPetMountPanel() {
	s.clearPetMountOwnState()
	s.sendUIFormClose(ui.PetMountFormID)
}

func (s *GameSession) toggleOwnMountRiding(selectedIdx int) {
	if s.player == nil {
		return
	}
	mounts := collectPlayerMounts(s.player)
	if len(mounts) == 0 {
		s.SendFloatingNotice("当前暂未拥有坐骑")
		return
	}
	if selectedIdx < 0 || selectedIdx >= len(mounts) {
		selectedIdx = 0
	}
	chosen := mounts[selectedIdx]
	wasRiding := s.player.CurrentMount == chosen || (chosen.MountID > 0 && s.player.CurrentMount != nil && s.player.CurrentMount.MountID == chosen.MountID)
	for _, m := range mounts {
		m.IsRiding = false
	}
	if wasRiding {
		s.player.CurrentMount = nil
		s.SendFloatingNotice(fmt.Sprintf("已收起坐骑【%s】", chosen.Name))
	} else {
		chosen.IsRiding = true
		s.player.CurrentMount = chosen
		s.SendFloatingNotice(fmt.Sprintf("已骑乘坐骑【%s】", chosen.Name))
	}
	s.player.RecalculateStats()
	s.SyncVitals()
	_ = s.SavePlayer()
	s.openOwnPetMountView(ui.PetMountTabMountIdx, false)
}

func (s *GameSession) toggleOwnPetActive(selectedIdx int) {
	if s.player == nil {
		return
	}
	s.player.mu.RLock()
	pets := append([]*Pet(nil), s.player.Pets...)
	s.player.mu.RUnlock()
	if len(pets) == 0 {
		s.SendFloatingNotice("当前暂未拥有宠物")
		return
	}
	if selectedIdx < 0 || selectedIdx >= len(pets) {
		selectedIdx = 0
	}
	chosen := pets[selectedIdx]
	if chosen == nil {
		return
	}
	pet, changed := s.player.SetActivePet(chosen.ID, !chosen.Active)
	if !changed || pet == nil {
		return
	}
	s.sendPlayerPets()
	_ = s.SavePlayer()
	if pet.Active {
		s.SendFloatingNotice(fmt.Sprintf("已出战宠物【%s】", pet.Name))
	} else {
		s.SendFloatingNotice(fmt.Sprintf("已召回宠物【%s】休息", pet.Name))
	}
	s.openOwnPetMountView(ui.PetMountTabPetIdx, false)
}

func (s *GameSession) handlePetMountUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil {
		return
	}
	if subCmd == 5 {
		s.clearPetMountOwnState()
		return
	}

	st := s.getPetMountState()
	if resourceID == ui.PetMountSoftRight {
		if st.ownDetailOpen {
			s.openOwnPetMountView(st.ownTab, false)
			return
		}
		s.closeOwnPetMountPanel()
		return
	}

	switch resourceID {
	case ui.PetMountTabPet:
		s.openOwnPetMountView(ui.PetMountTabPetIdx, false)
	case ui.PetMountTabMount:
		s.openOwnPetMountView(ui.PetMountTabMountIdx, false)
	case ui.PetMountTable:
		st.selectedIndex = resolveClickedPetMountRow(pkt, extra)
		s.setPetMountState(st)
		s.openOwnPetMountView(st.ownTab, true)
	case ui.PetMountBtnDetail:
		s.openOwnPetMountView(st.ownTab, true)
	case ui.PetMountBtnRide:
		if st.ownTab == ui.PetMountTabPetIdx {
			s.toggleOwnPetActive(st.selectedIndex)
		} else {
			s.toggleOwnMountRiding(st.selectedIndex)
		}
	}
}

func (s *GameSession) handleSeePlayerAddFriend(target *Player) {
	if s.player == nil || target == nil {
		return
	}
	if target.CharID == s.player.CharID {
		s.SendFloatingNotice("您现在操作的是自己！")
		return
	}
	if targetSess := findOnlineSessionForPlayer(target); targetSess != nil && targetSess != s {
		targetID := target.CharID
		targetName := target.Name
		s.mu.Unlock()
		s.handleFriendRequest(targetID, targetName)
		s.mu.Lock()
		return
	}
	if s.player.HasFriend(target.CharID) {
		s.SendFloatingNotice(fmt.Sprintf("【%s】已在您的好友列表中", target.Name))
		return
	}
	if len(s.player.Social.Friends) >= MaxFriends {
		s.SendFloatingNotice("您的好友数量已达上限")
		return
	}
	s.player.AddFriendEntry(target.CharID)
	_ = s.SavePlayer()
	_ = s.SendPacket(newFriendSyncPacket(friendPushAddFriends, []friendSyncEntry{
		buildFriendEntryForPlayer(target, false, s.player.GetFriendIntimacy(target.CharID)),
	}))
	msg := fmt.Sprintf("已将【%s】加为好友", target.Name)
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)
}

func (s *GameSession) handleSeePlayerAddBlacklist(target *Player) {
	if s.player == nil || target == nil {
		return
	}
	if target.CharID == s.player.CharID {
		s.SendFloatingNotice("您现在操作的是自己！")
		return
	}
	if s.player.HasBlocked(target.CharID) {
		s.SendFloatingNotice(fmt.Sprintf("【%s】已在您的黑名单中", target.Name))
		return
	}
	if len(s.player.Social.Blacklist) >= MaxBlacklist {
		s.SendFloatingNotice("黑名单人数已达上限")
		return
	}
	targetID := target.CharID
	targetName := target.Name
	selfID := s.player.CharID
	selfName := s.player.Name
	targetSess := findOnlineSessionForPlayer(target)
	if targetSess != nil && targetSess != s {
		s.mu.Unlock()
		locked := lockSessionsInOrderSlice([]*GameSession{s, targetSess})
		if s.isClosed() || s.stage != StageInWorld || s.player == nil {
			unlockSessionsInOrderSlice(locked)
			s.mu.Lock()
			return
		}
		if s.player.HasBlocked(targetID) {
			unlockSessionsInOrderSlice(locked)
			s.mu.Lock()
			s.SendFloatingNotice(fmt.Sprintf("【%s】已在您的黑名单中", targetName))
			return
		}
		removedSelf := s.player.RemoveFriendEntry(targetID)
		s.player.AddBlacklistEntry(targetID)
		_ = s.SavePlayer()

		var blackEntry friendSyncEntry
		removedTarget := false
		if !targetSess.isClosed() && targetSess.stage == StageInWorld && targetSess.player != nil && targetSess.player.CharID == targetID {
			blackEntry = buildFriendEntryForPlayer(targetSess.player, true, 0)
			removedTarget = targetSess.player.RemoveFriendEntry(selfID)
			if removedTarget {
				_ = targetSess.SavePlayer()
			}
		} else {
			blackEntry = buildFriendEntryForPlayer(target, false, 0)
		}
		unlockSessionsInOrderSlice(locked)

		if removedTarget {
			_ = targetSess.SendPacket(newFriendRemovePacket(selfID))
			targetSess.sendFriendNotice(fmt.Sprintf("【%s】已与您解除好友关系", selfName))
		}
		s.mu.Lock()
		if removedSelf {
			_ = s.SendPacket(newFriendRemovePacket(targetID))
		}
		_ = s.SendPacket(newFriendSyncPacket(friendPushAddBlack, []friendSyncEntry{blackEntry}))
		msg := fmt.Sprintf("已将【%s】加入黑名单", blackEntry.name)
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return
	}

	removedSelf := s.player.RemoveFriendEntry(targetID)
	s.player.AddBlacklistEntry(targetID)
	_ = s.SavePlayer()
	if removedSelf {
		_ = s.SendPacket(newFriendRemovePacket(targetID))
		removeFriendFromOfflineRecord(targetID, selfID)
	}
	_ = s.SendPacket(newFriendSyncPacket(friendPushAddBlack, []friendSyncEntry{
		buildFriendEntryForPlayer(target, false, 0),
	}))
	msg := fmt.Sprintf("已将【%s】加入黑名单", targetName)
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)
}
