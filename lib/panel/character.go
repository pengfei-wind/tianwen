package panel

import (
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/fabao"
	"tw_wind/lib/mohun"
	"tw_wind/lib/pet"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
	"tw_wind/lib/wuhun"
)

var (
	seePlayerLeftSlots = []player.EquipSlot{
		player.EquipSlotShoulder,
		player.EquipSlotHelmet,
		player.EquipSlotWeapon,
		player.EquipSlotArmor,
		player.EquipSlotBracer,
		player.EquipSlotGloves,
	}
	seePlayerMidSlots = []player.EquipSlot{
		player.EquipSlotShoes,
	}
	seePlayerRightSlots = []player.EquipSlot{
		player.EquipSlotNecklace,
		player.EquipSlotCloak,
		player.EquipSlotWing,
		player.EquipSlotPants,
		player.EquipSlotBelt,
		player.EquipSlotTalisman,
		player.EquipSlotRingLeft,
		player.EquipSlotRingRgt,
		player.EquipSlotNone,
	}
	seePlayerLeftEmptyFrames  = []int{0, 1, 2, 3, 4, 5}
	seePlayerMidEmptyFrames   = []int{6}
	seePlayerRightEmptyFrames = []int{7, 8, 9, 10, 11, 12, 13, 14, 15}
)

func (st *petMountSessionState) reset() {
	*st = petMountSessionState{}
}

type petMountSessionState struct {
	ownOpen       bool
	ownTab        int
	ownDetailOpen bool
	selectedIndex int
}

func (e *Env[S]) getPetMountState(s S) petMountSessionState {
	if s.IsNil() {
		return petMountSessionState{}
	}
	return s.PanelState().PetMountUI
}

func (e *Env[S]) setPetMountState(s S, st petMountSessionState) {
	if s.IsNil() {
		return
	}
	s.PanelState().PetMountUI = st
}

func (e *Env[S]) clearPetMountOwnState(s S) {
	if s.IsNil() {
		return
	}
	s.PanelState().PetMountUI.ownOpen = false
	s.PanelState().PetMountUI.ownDetailOpen = false
}

func (e *Env[S]) isPetMountOwnOpen(s S) bool {
	return !s.IsNil() && s.PanelState().PetMountUI.ownOpen
}

func collectPlayerMounts(p *player.Player) []*player.Mount {
	if p == nil {
		return nil
	}
	var mounts []*player.Mount
	seen := make(map[*player.Mount]bool)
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

func petMountTableRowCount(target *player.Player, tabKind int) int {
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

func formatSeePlayerEquipCells(target *player.Player, slots []player.EquipSlot, emptyFrames []int) string {
	cells := make([]string, len(slots))
	var equipMap map[int16]*player.Item
	if target != nil && target.Equipment != nil {
		target.Equipment.RLock()
		equipMap = make(map[int16]*player.Item, len(target.Equipment.Slots))
		for k, v := range target.Equipment.Slots {
			equipMap[k] = v
		}
		target.Equipment.RUnlock()
	}

	for i, slot := range slots {
		emptyCell := "&"
		if i < len(emptyFrames) && emptyFrames[i] >= 0 {
			emptyCell = fmt.Sprintf("%%5801616@%d@%d@0", emptyFrames[i], ui.SeePlayerEquipClickUp)
		}
		if slot == player.EquipSlotNone || equipMap == nil {
			cells[i] = emptyCell
			continue
		}
		item := equipMap[int16(slot)]
		if item == nil || item.IsFabao() {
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
func newSeePlayerEquipPhotoPacket(target *player.Player) *protocol.Packet {
	if target == nil || target.CharID <= 0 {
		return nil
	}
	wingEquipped, mainID, mirrorID, accentID := player.ResolvePlayerWingAppearance(target)
	armor := player.ResolvePlayerArmorAppearance(target)
	weaponClass, weaponImg, weaponEff := player.ResolvePlayerWeaponAppearance(target)

	prof := weaponClass
	if weaponImg <= 0 {
		prof = player.DefaultSpriteWeaponClass(target.SpriteID)
	}
	if prof < player.SectWushuang || prof > player.SectTianxuan {
		prof = player.SectShushan
	}

	type layerPair struct {
		pos int8
		id  int32
	}
	pairs := make([]layerPair, 0, 13)
	if wingEquipped {
		pairs = append(pairs,
			layerPair{pos: 17, id: mainID},
			layerPair{pos: 40, id: mirrorID},
			layerPair{pos: 41, id: accentID},
		)
	}
	if armor.IncludeFullLayers {
		pairs = append(pairs,
			layerPair{pos: int8(player.EquipSlotHelmet), id: armor.HelmetID},
			layerPair{pos: int8(player.EquipSlotShoulder), id: armor.ShoulderID},
			layerPair{pos: int8(player.EquipSlotShoes), id: armor.ShoesID},
		)
	}
	pairs = append(pairs,
		layerPair{pos: int8(player.EquipSlotArmor), id: armor.ArmorID},
		layerPair{pos: int8(player.EquipSlotBelt), id: armor.BeltID},
		layerPair{pos: int8(player.EquipSlotPants), id: armor.PantsID},
		layerPair{pos: int8(player.EquipSlotCloak), id: armor.CloakID},
		layerPair{pos: int8(player.EquipSlotGloves), id: armor.GlovesID},
		layerPair{pos: int8(player.EquipSlotWeapon), id: weaponImg},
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

func (e *Env[S]) resolveInspectTargetPlayer(s S, charID int32, name string) *player.Player {
	trimmedName := strings.TrimSpace(name)
	if s.Player() != nil {
		if charID > 0 && s.Player().CharID == charID {
			return s.Player()
		}
		if charID <= 0 && trimmedName != "" && s.Player().Name == trimmedName {
			return s.Player()
		}
	}

	if charID > 0 {
		if e.FindOnlinePlayerByID != nil {
			if p, ok := e.FindOnlinePlayerByID(charID); ok && p != nil {
				return p
			}
		}
		if e.FindSceneSessionByID != nil {
			if sess, ok := e.FindSceneSessionByID(charID); ok && !sess.IsNil() && sess.Player() != nil {
				return sess.Player()
			}
		}
		if st := e.store(); st != nil {
			if rec, err := st.GetCharacter(charID); err == nil && rec != nil {
				if loaded, loadErr := player.NewPlayerFromRecord(rec); loadErr == nil && loaded != nil {
					return loaded
				}
			}
		}
		return nil
	}

	if trimmedName != "" {
		if e.FindOnlinePlayerByName != nil {
			if p, ok := e.FindOnlinePlayerByName(trimmedName); ok && p != nil {
				return p
			}
		}
		if e.FindScenePlayerByName != nil {
			if p, ok := e.FindScenePlayerByName(trimmedName); ok && p != nil {
				return p
			}
		}
		if st := e.store(); st != nil {
			if rec, err := st.GetCharacterByName(trimmedName); err == nil && rec != nil {
				if loaded, loadErr := player.NewPlayerFromRecord(rec); loadErr == nil && loaded != nil {
					return loaded
				}
			}
		}
	}
	return nil
}

func formatSeePlayerDeedsText(target *player.Player) string {
	if target == nil {
		return ""
	}
	pb := player.ComputePlayerPowerBreakdown(target)
	badgeName := player.StrengthBadgeName(player.StrengthBadgeFromBreakdown(pb))
	vipText := "*0无"
	if player.ClampVipLevel(target.VipLevel) > 0 {
		vipText = "*6" + player.FormatVipLabel(target.VipLevel)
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

func formatSeePlayerTalismanNoticeText(target *player.Player) string {
	if target == nil {
		return ""
	}
	lines := []string{
		fmt.Sprintf("*9【%s】法宝系统", target.Name),
	}
	fb := target.EnsureFabao()
	for i := 0; i < player.FabaoEquipSlotCount; i++ {
		lines = append(lines, fmt.Sprintf("*9第%d栏：*0%s", i+1, player.FormatFabaoSummaryLine(fb.Slots[i])))
	}
	return strings.Join(lines, "_")
}

func formatSeePlayerMohunText(target *player.Player) string {
	if target == nil {
		return ""
	}
	lines := []string{
		fmt.Sprintf("*9【%s】法宝与魔魂一览", target.Name),
	}

	fb := target.EnsureFabao()
	equippedFabaos := 0
	for i := 0; i < player.FabaoEquipSlotCount; i++ {
		if fb.Slots[i] == nil {
			continue
		}
		equippedFabaos++
		lines = append(lines, fmt.Sprintf("*9法宝%d栏：*0%s", i+1, player.FormatFabaoSummaryLine(fb.Slots[i])))
	}
	if equippedFabaos == 0 {
		lines = append(lines, "*9佩戴法宝：*0暂未佩戴")
	}

	ms := target.EnsureMohun()
	lines = append(lines, "*9人物已镶嵌魔魂：")
	equippedOrbs := 0
	for i := 0; i < player.MohunEquipSlotCount; i++ {
		orb := ms.Equipped[i]
		if orb == nil {
			continue
		}
		equippedOrbs++
		lines = append(lines, fmt.Sprintf("*0  %d号位：%s（%d级 %s）", i+1, orb.Name, orb.Level, mohun.FormatStatDesc(orb)))
	}
	if equippedOrbs == 0 {
		lines = append(lines, "*0  暂未装配魔魂珠")
	}

	ws := target.EnsureMartialSoul()
	tier := player.WuhunSetTier(ws.SlotStars)
	totalStars := 0
	for _, star := range ws.SlotStars {
		totalStars += int(star)
	}
	lines = append(lines, fmt.Sprintf("*9武魂共鸣：*0累计 %d 星（%d阶共鸣）", totalStars, tier))
	return strings.Join(lines, "_")
}

func (e *Env[S]) findOnlineSessionForPlayer(target *player.Player) S {
	var zero S
	if target == nil {
		return zero
	}
	if target.CharID > 0 && e.FindSceneSessionByID != nil {
		if sess, ok := e.FindSceneSessionByID(target.CharID); ok && !sess.IsNil() && !sess.IsClosed() {
			return sess
		}
	}
	if e.FindOnlineSessionFor != nil {
		if sess, ok := e.FindOnlineSessionFor(target); ok && !sess.IsNil() && !sess.IsClosed() {
			return sess
		}
	}
	return zero
}

func formatMountBonusBrief(m *player.Mount) string {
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

func formatSeePlayerMountDetailText(target *player.Player, idx int) string {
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

func formatSeePlayerPetDetailText(target *player.Player) string {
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
		view.Pet = activePet.ToAttrSummary(target.CharID)
	} else if len(target.Pets) > 0 && target.Pets[0] != nil {
		view.HasPet = true
		view.Pet = target.Pets[0].ToAttrSummary(target.CharID)
	}
	for i := 0; i < player.MohunEquipSlotCount; i++ {
		orb := ms.PetEquipped[i]
		if orb == nil {
			continue
		}
		view.EquippedMohun = append(view.EquippedMohun, pet.MohunDetailItem{
			SlotIndex: i,
			Name:      orb.Name,
			Level:     orb.Level,
			StatDesc:  mohun.FormatStatDesc(orb),
		})
	}
	return pet.FormatDetailText(view)
}

func (e *Env[S]) populatePetMountSharedView(s S, ids ui.PetMountWidgetIDs, target *player.Player, tabKind int) {
	if target == nil {
		return
	}
	if tabKind == ui.PetMountTabMountIdx {
		mounts := collectPlayerMounts(target)
		s.SendUIText(ids.Col1, "9名称")
		s.SendUIText(ids.Col2, "9状态")
		s.SendUIText(ids.Col3, "9属性")

		if len(mounts) == 0 {
			s.SendUIText(ids.Avatar, "0无坐骑")
			s.SendUIText(ids.Info1, "*9当前坐骑：*0未骑乘")
			s.SendUIText(ids.Info2, "*9骑乘状态：*0无坐骑")
			s.SendUIText(ids.Info3, "*9拥有坐骑：*00 匹")
			row := []string{
				fmt.Sprintf("0暂无坐骑@%d@1", ui.SeePlayerEquipClickUp),
				fmt.Sprintf("0—@%d@1", ui.SeePlayerEquipClickUp),
				fmt.Sprintf("0无加成@%d@1", ui.SeePlayerEquipClickUp),
			}
			s.SendUIText(ids.Table, strings.Join(row, "_@"))
			return
		}

		activeMount := target.CurrentMount
		if activeMount == nil {
			activeMount = mounts[0]
		}
		if activeMount.SpriteID > 0 {
			s.SendUIText(ids.Avatar, fmt.Sprintf("^%d@0@0@0", activeMount.SpriteID))
		} else {
			s.SendUIText(ids.Avatar, "6坐骑")
		}
		ridingCount := 0
		for _, m := range mounts {
			if m.IsRiding || (target.CurrentMount != nil && (target.CurrentMount == m || (m.MountID > 0 && target.CurrentMount.MountID == m.MountID))) {
				ridingCount++
			}
		}
		if target.CurrentMount != nil {
			s.SendUIText(ids.Info1, fmt.Sprintf("*9当前坐骑：*6%s", target.CurrentMount.Name))
			s.SendUIText(ids.Info2, "*9骑乘状态：*3骑乘中")
		} else {
			s.SendUIText(ids.Info1, fmt.Sprintf("*9展示坐骑：*0%s", activeMount.Name))
			s.SendUIText(ids.Info2, "*9骑乘状态：*0休息中")
		}
		s.SendUIText(ids.Info3, fmt.Sprintf("*9拥有坐骑：*0%d 匹（%d骑乘）", len(mounts), ridingCount))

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
		s.SendUIText(ids.Table, strings.Join(cells, "_@"))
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
	s.SendUIText(ids.Col1, "9宠物")
	s.SendUIText(ids.Col2, "9状态")
	s.SendUIText(ids.Col3, "9魔魂/修炼")

	if len(target.Pets) == 0 {
		s.SendUIText(ids.Avatar, "9宠物")
		s.SendUIText(ids.Info1, "*9出战宠物：*0暂无出战")
		s.SendUIText(ids.Info2, fmt.Sprintf("*9宠物魔魂：*6%d / %d 颗", petMohunCount, player.MohunEquipSlotCount))
		s.SendUIText(ids.Info3, fmt.Sprintf("*9宠物修炼：*0攻%d 防%d 法%d 抗%d", cult.AttackLevel, cult.DefenseLevel, cult.MagDefLevel, cult.SealResLevel))
		row := []string{
			fmt.Sprintf("0出战宠物栏@%d@1", ui.SeePlayerEquipClickUp),
			fmt.Sprintf("0未出战@%d@1", ui.SeePlayerEquipClickUp),
			fmt.Sprintf("6魔魂%d颗@%d@1", petMohunCount, ui.SeePlayerEquipClickUp),
		}
		s.SendUIText(ids.Table, strings.Join(row, "_@"))
		return
	}

	activePet := target.ActivePet()
	displayPet := activePet
	if displayPet == nil {
		displayPet = target.Pets[0]
	}
	if displayPet != nil && displayPet.ModelID > 0 {
		s.SendUIText(ids.Avatar, fmt.Sprintf("^%d@0@0@0", displayPet.ModelID))
	} else {
		s.SendUIText(ids.Avatar, "9宠物")
	}
	if activePet != nil {
		s.SendUIText(ids.Info1, fmt.Sprintf("*9出战宠物：*6%s", activePet.Name))
	} else {
		s.SendUIText(ids.Info1, "*9出战宠物：*0休息中")
	}
	s.SendUIText(ids.Info2, fmt.Sprintf("*9宠物魔魂：*6%d / %d 颗", petMohunCount, player.MohunEquipSlotCount))
	if displayPet != nil {
		s.SendUIText(ids.Info3, fmt.Sprintf("*9气血/攻击：*0%d / %d", displayPet.MaxHP, displayPet.TotalStats.PhysAtk))
	} else {
		s.SendUIText(ids.Info3, fmt.Sprintf("*9宠物修炼：*0攻%d 防%d 法%d 抗%d", cult.AttackLevel, cult.DefenseLevel, cult.MagDefLevel, cult.SealResLevel))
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
	s.SendUIText(ids.Table, strings.Join(cells, "_@"))
}

func (e *Env[S]) refreshSeePlayerView(s S, target *player.Player) {
	if s.Player() == nil || target == nil {
		return
	}
	target.RecalculateStats()
	pb := player.ComputePlayerPowerBreakdown(target)
	badge := player.StrengthBadgeFromBreakdown(pb)

	s.SendUIText(ui.SeePlayerFormBase, "查询玩家_@确定_@返回")

	if s.PanelState().SeePlayerUI.subView == ui.SeePlayerSubViewMohun {
		s.SendUIText(ui.SeePlayerSubBody, formatSeePlayerMohunText(target))
		return
	}
	if s.PanelState().SeePlayerUI.subView == ui.SeePlayerSubViewMountDetail {
		st := e.getPetMountState(s)
		s.SendUIText(ui.SeePlayerFormBase, "坐骑详情_@_@返回")
		s.SendUIText(ui.SeePlayerSubBody, formatSeePlayerMountDetailText(target, st.selectedIndex))
		return
	}
	if s.PanelState().SeePlayerUI.subView == ui.SeePlayerSubViewPetDetail {
		s.SendUIText(ui.SeePlayerFormBase, "宠物详情_@_@返回")
		s.SendUIText(ui.SeePlayerSubBody, formatSeePlayerPetDetailText(target))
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
		if spec.idx == s.PanelState().SeePlayerUI.tab {
			prefix = "6"
		}
		s.SendUIText(spec.id, prefix+spec.label)
	}

	switch s.PanelState().SeePlayerUI.tab {
	case ui.SeePlayerTabDeedsIdx:
		s.SendUIText(ui.SeePlayerSubBody, formatSeePlayerDeedsText(target))
		return
	case ui.SeePlayerTabPetIdx:
		e.populatePetMountSharedView(s, ui.SeePlayerPetMountIDs, target, ui.PetMountTabPetIdx)
		return
	case ui.SeePlayerTabMountIdx:
		e.populatePetMountSharedView(s, ui.SeePlayerPetMountIDs, target, ui.PetMountTabMountIdx)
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

	s.SendUIText(ui.SeePlayerEquipLeftTable, formatSeePlayerEquipCells(target, seePlayerLeftSlots, seePlayerLeftEmptyFrames))
	s.SendUIText(ui.SeePlayerEquipMidTable, formatSeePlayerEquipCells(target, seePlayerMidSlots, seePlayerMidEmptyFrames))
	s.SendUIText(ui.SeePlayerEquipRightTable, formatSeePlayerEquipCells(target, seePlayerRightSlots, seePlayerRightEmptyFrames))
	s.SendUIText(ui.SeePlayerBadgeTable, fmt.Sprintf("%%5961515@%d", badge))
	s.SendUIText(ui.SeePlayerAvatarWidget, fmt.Sprintf("^%d@0@0@0", spriteID))

	s.SendUIText(ui.SeePlayerInfoName, fmt.Sprintf("0名称：  %s", target.Name))
	s.SendUIText(ui.SeePlayerInfoRace, fmt.Sprintf("0种族：  %s", target.RaceName()))
	s.SendUIText(ui.SeePlayerInfoTitle, fmt.Sprintf("0称号：  %s", titleText))
	s.SendUIText(ui.SeePlayerInfoSect, fmt.Sprintf("0门派：  %s", target.SectName()))
	s.SendUIText(ui.SeePlayerInfoSpouse, fmt.Sprintf("0配偶：  %s", spouseText))
	s.SendUIText(ui.SeePlayerInfoLevel, fmt.Sprintf("0等级：  %d", target.Level))
	s.SendUIText(ui.SeePlayerInfoReinc, fmt.Sprintf("0转世：  %d转", target.Reincarnation))
	s.SendUIText(ui.SeePlayerInfoPower, fmt.Sprintf("0实力：  %d", pb.GrandTotal))
	s.SendUIText(ui.SeePlayerInfoGuild, fmt.Sprintf("0帮派：  %s", guildText))

	if appearPkt := newSeePlayerEquipPhotoPacket(target); appearPkt != nil {
		_ = s.SendPacket(appearPkt)
	}
}

func (e *Env[S]) openSeePlayerView(s S, target *player.Player, tab int, subView int) bool {
	if s.IsNil() || s.Player() == nil || target == nil {
		return false
	}
	if tab < ui.SeePlayerTabBasicIdx || tab > ui.SeePlayerTabMountIdx {
		tab = ui.SeePlayerTabBasicIdx
	}

	s.CloseMutuallyExclusivePanels()
	s.PanelState().SeePlayerUI.pageOpen = true
	s.PanelState().SeePlayerUI.tab = tab
	s.PanelState().SeePlayerUI.subView = subView
	s.PanelState().SeePlayerUI.targetID = target.CharID
	s.PanelState().SeePlayerUI.targetName = target.Name

	petMountRows := 1
	if tab == ui.SeePlayerTabMountIdx {
		petMountRows = petMountTableRowCount(target, ui.PetMountTabMountIdx)
	}
	uiBytes := ui.BuildSeePlayerUI(tab, subView, petMountRows)
	if tab == ui.SeePlayerTabBasicIdx && subView == ui.SeePlayerSubViewMain {
		s.SendUIFormOpen(ui.SeePlayerFormID, "18.ui", uiBytes, "查看@1")
	} else {
		s.SendUIFormOpen(ui.SeePlayerFormID, "18.ui", uiBytes)
	}

	_ = s.SendPacket(ui.SeePlayerStyleFlagsPacket(tab, subView))
	e.refreshSeePlayerView(s, target)
	return true
}

// OpenSeePlayerPanel 打开查询玩家面板（Form 18）
func (e *Env[S]) OpenSeePlayerPanel(s S, targetCharID int32, targetName string) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}
	target := e.resolveInspectTargetPlayer(s, targetCharID, targetName)
	if target == nil {
		s.SendFloatingNotice("未能找到该玩家的信息")
		return false
	}
	if !e.openSeePlayerView(s, target, ui.SeePlayerTabBasicIdx, ui.SeePlayerSubViewMain) {
		return false
	}
	if target != s.Player() && target.CharID != s.Player().CharID {
		if targetSess := e.findOnlineSessionForPlayer(target); !targetSess.IsNil() {
			targetSess.SendPrivateSystemNotice(target.Name, fmt.Sprintf("*0%s正在查看你的装备", s.Player().Name))
		}
	}
	return true
}

func (e *Env[S]) closeSeePlayerPanel(s S) {
	s.PanelState().SeePlayerUI.reset()
	s.ClearMohunInspectState()
	s.SendUIFormClose(ui.SeePlayerFormID)
}

func (e *Env[S]) handleSeePlayerEquipTableClick(s S, pkt *protocol.Packet, target *player.Player, slots []player.EquipSlot, extra int32) {
	if s.Player() == nil || target == nil || target.Equipment == nil {
		return
	}

	actionCode := int32(0)
	if pkt != nil && len(pkt.Elements) >= 7 {
		if aVal, ok := pkt.GetInteger(6); ok {
			actionCode = int32(aVal)
		}
	}

	var clicked *player.Item
	target.Equipment.RLock()
	if len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok {
			idx := int(cellVal)
			if idx >= 0 && idx < len(slots) && slots[idx] != player.EquipSlotNone {
				clicked = target.Equipment.Slots[int16(slots[idx])]
			}
		}
	}
	if clicked == nil && len(pkt.Elements) >= 4 {
		if idVal, ok := pkt.GetInteger(3); ok && idVal > 0 {
			for _, slot := range slots {
				if slot == player.EquipSlotNone {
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
				if slot == player.EquipSlotNone {
					continue
				}
				if it := target.Equipment.Slots[int16(slot)]; it != nil && int32(it.InstanceID) == extra {
					clicked = it
					break
				}
			}
		}
		if clicked == nil && extra >= 0 && int(extra) < len(slots) && slots[int(extra)] != player.EquipSlotNone {
			clicked = target.Equipment.Slots[int16(slots[int(extra)])]
		}
	}

	if clicked == nil {
		target.Equipment.RUnlock()
		s.SendFloatingNotice("该部位尚未穿戴装备")
		return
	}
	if actionCode != 1 {
		target.Equipment.RUnlock()
		return
	}
	protoID, desc := player.FormatItemDetailSnapshot(clicked, s.Player().EffectiveSectCode())
	target.Equipment.RUnlock()

	s.SendItemDetail(protoID, desc)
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

func (e *Env[S]) handleSeePlayerUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.Player() == nil {
		return
	}
	if subCmd == 5 {
		s.PanelState().SeePlayerUI.close()
		return
	}

	target := e.resolveInspectTargetPlayer(s, s.PanelState().SeePlayerUI.targetID, s.PanelState().SeePlayerUI.targetName)
	if resourceID == ui.SeePlayerSoftRight {
		if (s.PanelState().SeePlayerUI.subView == ui.SeePlayerSubViewMountDetail || s.PanelState().SeePlayerUI.subView == ui.SeePlayerSubViewPetDetail) && target != nil {
			e.openSeePlayerView(s, target, s.PanelState().SeePlayerUI.tab, ui.SeePlayerSubViewMain)
			return
		}
		if s.PanelState().SeePlayerUI.subView == ui.SeePlayerSubViewMohun && target != nil {
			e.openSeePlayerView(s, target, ui.SeePlayerTabBasicIdx, ui.SeePlayerSubViewMain)
			return
		}
		returnToRank := s.PanelState().SeePlayerUI.returnToPowerRank
		retTab := s.PanelState().SeePlayerUI.returnPowerRankTab
		retPage := s.PanelState().SeePlayerUI.returnPowerRankPage
		e.closeSeePlayerPanel(s)
		if returnToRank {
			e.OpenPowerRankPanelAt(s, retTab, retPage, false)
		}
		return
	}

	if target == nil {
		s.SendFloatingNotice("目标玩家已下线或不存在")
		e.closeSeePlayerPanel(s)
		return
	}

	switch resourceID {
	case ui.SeePlayerTabBasic:
		e.openSeePlayerView(s, target, ui.SeePlayerTabBasicIdx, ui.SeePlayerSubViewMain)
	case ui.SeePlayerTabDeeds:
		e.openSeePlayerView(s, target, ui.SeePlayerTabDeedsIdx, ui.SeePlayerSubViewMain)
	case ui.SeePlayerTabPet:
		e.openSeePlayerView(s, target, ui.SeePlayerTabPetIdx, ui.SeePlayerSubViewMain)
	case ui.SeePlayerTabMount:
		e.openSeePlayerView(s, target, ui.SeePlayerTabMountIdx, ui.SeePlayerSubViewMain)
	case ui.SeePlayerPetMountTable:
		st := e.getPetMountState(s)
		st.selectedIndex = resolveClickedPetMountRow(pkt, extra)
		e.setPetMountState(s, st)
		if s.PanelState().SeePlayerUI.tab == ui.SeePlayerTabMountIdx {
			e.openSeePlayerView(s, target, ui.SeePlayerTabMountIdx, ui.SeePlayerSubViewMountDetail)
		} else {
			e.openSeePlayerView(s, target, ui.SeePlayerTabPetIdx, ui.SeePlayerSubViewPetDetail)
		}
	case ui.SeePlayerEquipLeftTable:
		e.handleSeePlayerEquipTableClick(s, pkt, target, seePlayerLeftSlots, extra)
	case ui.SeePlayerEquipMidTable:
		e.handleSeePlayerEquipTableClick(s, pkt, target, seePlayerMidSlots, extra)
	case ui.SeePlayerEquipRightTable:
		e.handleSeePlayerEquipTableClick(s, pkt, target, seePlayerRightSlots, extra)
	case ui.SeePlayerBtnMohun:
		s.OpenSeePlayerMohunPanel(target)
	case ui.SeePlayerBtnTeam:
		selfID := s.Player().CharID
		targetID := target.CharID
		s.SessionUnlock()
		s.HandleTeamInvite(selfID, targetID)
		s.SessionLock()
	case ui.SeePlayerBtnFriend:
		e.handleSeePlayerAddFriend(s, target)
	case ui.SeePlayerBtnBlock:
		e.handleSeePlayerAddBlacklist(s, target)
	case ui.SeePlayerBtnChat:
		if target.CharID == s.Player().CharID {
			s.SendFloatingNotice("不能对自己发起私聊")
			return
		}
		targetName := target.Name
		e.closeSeePlayerPanel(s)

		openChatPkt := protocol.NewPacket(protocol.OpUIForm)
		openChatPkt.AddShort(1)
		openChatPkt.AddInt(ui.PrivateChatFormID)
		openChatPkt.AddByte(0)
		_ = s.SendPacket(openChatPkt)

		s.SendUIText(ui.PrivateChatTargetInputID, targetName)
	case ui.SeePlayerBtnGift:
		e.OpenGiftPanel(s, target)
	}
}

// OpenPetMountPanel 打开个人宠物与坐骑面板（Form 190）
func (e *Env[S]) OpenPetMountPanel(s S, tab int) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}
	if tab != ui.PetMountTabMountIdx {
		tab = ui.PetMountTabPetIdx
	}
	return e.openOwnPetMountView(s, tab, false)
}

func (e *Env[S]) openOwnPetMountView(s S, tab int, detailOpen bool) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}
	if tab != ui.PetMountTabMountIdx {
		tab = ui.PetMountTabPetIdx
	}

	s.CloseMutuallyExclusivePanels()

	st := e.getPetMountState(s)
	st.ownOpen = true
	st.ownTab = tab
	st.ownDetailOpen = detailOpen
	e.setPetMountState(s, st)

	rows := petMountTableRowCount(s.Player(), tab)
	showActions := tab == ui.PetMountTabMountIdx && len(collectPlayerMounts(s.Player())) > 0
	s.SendUIFormOpen(ui.PetMountFormID, "190.ui", ui.BuildPetMountUI(tab, detailOpen, rows, showActions))

	_ = s.SendPacket(ui.PetMountStyleFlagsPacket(tab, detailOpen))
	e.refreshOwnPetMountView(s, tab, detailOpen, st.selectedIndex)
	return true
}

func (e *Env[S]) refreshOwnPetMountView(s S, tab int, detailOpen bool, selectedIdx int) {
	if s.Player() == nil {
		return
	}
	if detailOpen {
		if tab == ui.PetMountTabMountIdx {
			s.SendUIText(ui.PetMountFormBase, "坐骑详情_@_@返回")
			s.SendUIText(ui.PetMountSubBody, formatSeePlayerMountDetailText(s.Player(), selectedIdx))
		} else {
			s.SendUIText(ui.PetMountFormBase, "宠物详情_@_@返回")
			s.SendUIText(ui.PetMountSubBody, formatSeePlayerPetDetailText(s.Player()))
		}
		return
	}

	if tab == ui.PetMountTabMountIdx {
		s.SendUIText(ui.PetMountFormBase, "坐骑_@_@返回")
		s.SendUIText(ui.PetMountTabPet, "0宠物")
		s.SendUIText(ui.PetMountTabMount, "6坐骑")
	} else {
		s.SendUIText(ui.PetMountFormBase, "宠物_@_@返回")
		s.SendUIText(ui.PetMountTabPet, "6宠物")
		s.SendUIText(ui.PetMountTabMount, "0坐骑")
	}
	e.populatePetMountSharedView(s, ui.OwnPetMountIDs, s.Player(), tab)
}

func (e *Env[S]) closeOwnPetMountPanel(s S) {
	e.clearPetMountOwnState(s)
	s.SendUIFormClose(ui.PetMountFormID)
}

func (e *Env[S]) toggleOwnMountRiding(s S, selectedIdx int) {
	if s.Player() == nil {
		return
	}
	mounts := collectPlayerMounts(s.Player())
	if len(mounts) == 0 {
		s.SendFloatingNotice("当前暂未拥有坐骑")
		return
	}
	if selectedIdx < 0 || selectedIdx >= len(mounts) {
		selectedIdx = 0
	}
	chosen := mounts[selectedIdx]
	wasRiding := s.Player().CurrentMount == chosen || (chosen.MountID > 0 && s.Player().CurrentMount != nil && s.Player().CurrentMount.MountID == chosen.MountID)
	for _, m := range mounts {
		m.IsRiding = false
	}
	if wasRiding {
		s.Player().CurrentMount = nil
		s.SendFloatingNotice(fmt.Sprintf("已收起坐骑【%s】", chosen.Name))
	} else {
		chosen.IsRiding = true
		s.Player().CurrentMount = chosen
		s.SendFloatingNotice(fmt.Sprintf("已骑乘坐骑【%s】", chosen.Name))
	}
	s.Player().RecalculateStats()
	s.SyncVitals()
	_ = s.SavePlayer()
	e.openOwnPetMountView(s, ui.PetMountTabMountIdx, false)
}

func (e *Env[S]) toggleOwnPetActive(s S, selectedIdx int) {
	if s.Player() == nil {
		return
	}
	s.Player().RLock()
	pets := append([]*player.Pet(nil), s.Player().Pets...)
	s.Player().RUnlock()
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
	pet, changed := s.Player().SetActivePet(chosen.ID, !chosen.Active)
	if !changed || pet == nil {
		return
	}
	s.SendPlayerPets()
	_ = s.SavePlayer()
	if pet.Active {
		s.SendFloatingNotice(fmt.Sprintf("已出战宠物【%s】", pet.Name))
	} else {
		s.SendFloatingNotice(fmt.Sprintf("已召回宠物【%s】休息", pet.Name))
	}
	e.openOwnPetMountView(s, ui.PetMountTabPetIdx, false)
}

func (e *Env[S]) handlePetMountUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.Player() == nil {
		return
	}
	if subCmd == 5 {
		e.clearPetMountOwnState(s)
		return
	}

	st := e.getPetMountState(s)
	if resourceID == ui.PetMountSoftRight {
		if st.ownDetailOpen {
			e.openOwnPetMountView(s, st.ownTab, false)
			return
		}
		e.closeOwnPetMountPanel(s)
		return
	}

	switch resourceID {
	case ui.PetMountTabPet:
		e.openOwnPetMountView(s, ui.PetMountTabPetIdx, false)
	case ui.PetMountTabMount:
		e.openOwnPetMountView(s, ui.PetMountTabMountIdx, false)
	case ui.PetMountTable:
		st.selectedIndex = resolveClickedPetMountRow(pkt, extra)
		e.setPetMountState(s, st)
		e.openOwnPetMountView(s, st.ownTab, true)
	case ui.PetMountBtnDetail:
		e.openOwnPetMountView(s, st.ownTab, true)
	case ui.PetMountBtnRide:
		if st.ownTab == ui.PetMountTabPetIdx {
			e.toggleOwnPetActive(s, st.selectedIndex)
		} else {
			e.toggleOwnMountRiding(s, st.selectedIndex)
		}
	}
}

func (e *Env[S]) handleSeePlayerAddFriend(s S, target *player.Player) {
	if s.Player() == nil || target == nil {
		return
	}
	if target.CharID == s.Player().CharID {
		s.SendFloatingNotice("您现在操作的是自己！")
		return
	}
	if targetSess := e.findOnlineSessionForPlayer(target); !targetSess.IsNil() && targetSess != s {
		targetID := target.CharID
		targetName := target.Name
		s.SessionUnlock()
		s.HandleFriendRequest(targetID, targetName)
		s.SessionLock()
		return
	}
	if s.Player().HasFriend(target.CharID) {
		s.SendFloatingNotice(fmt.Sprintf("【%s】已在您的好友列表中", target.Name))
		return
	}
	if len(s.Player().Social.Friends) >= MaxFriends {
		s.SendFloatingNotice("您的好友数量已达上限")
		return
	}
	s.Player().AddFriendEntry(target.CharID)
	_ = s.SavePlayer()
	_ = s.SendPacket(newFriendSyncPacket(friendPushAddFriends, []friendSyncEntry{
		buildFriendEntryForPlayer(target, false, s.Player().GetFriendIntimacy(target.CharID)),
	}))
	msg := fmt.Sprintf("已将【%s】加为好友", target.Name)
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)
}

func (e *Env[S]) handleSeePlayerAddBlacklist(s S, target *player.Player) {
	if s.Player() == nil || target == nil {
		return
	}
	if target.CharID == s.Player().CharID {
		s.SendFloatingNotice("您现在操作的是自己！")
		return
	}
	if s.Player().HasBlocked(target.CharID) {
		s.SendFloatingNotice(fmt.Sprintf("【%s】已在您的黑名单中", target.Name))
		return
	}
	if len(s.Player().Social.Blacklist) >= MaxBlacklist {
		s.SendFloatingNotice("黑名单人数已达上限")
		return
	}
	targetID := target.CharID
	targetName := target.Name
	selfID := s.Player().CharID
	selfName := s.Player().Name
	targetSess := e.findOnlineSessionForPlayer(target)
	if !targetSess.IsNil() && targetSess != s {
		s.SessionUnlock()
		locked := lockSessionsInOrderSlice([]S{s, targetSess})
		if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
			unlockSessionsInOrderSlice(locked)
			s.SessionLock()
			return
		}
		if s.Player().HasBlocked(targetID) {
			unlockSessionsInOrderSlice(locked)
			s.SessionLock()
			s.SendFloatingNotice(fmt.Sprintf("【%s】已在您的黑名单中", targetName))
			return
		}
		removedSelf := s.Player().RemoveFriendEntry(targetID)
		s.Player().AddBlacklistEntry(targetID)
		_ = s.SavePlayer()

		var blackEntry friendSyncEntry
		removedTarget := false
		if !targetSess.IsClosed() && targetSess.IsInWorld() && targetSess.Player() != nil && targetSess.Player().CharID == targetID {
			blackEntry = buildFriendEntryForPlayer(targetSess.Player(), true, 0)
			removedTarget = targetSess.Player().RemoveFriendEntry(selfID)
			if removedTarget {
				_ = targetSess.SavePlayer()
			}
		} else {
			blackEntry = buildFriendEntryForPlayer(target, false, 0)
		}
		unlockSessionsInOrderSlice(locked)

		if removedTarget {
			_ = targetSess.SendPacket(newFriendRemovePacket(selfID))
			targetSess.SendFriendNotice(fmt.Sprintf("【%s】已与您解除好友关系", selfName))
		}
		s.SessionLock()
		if removedSelf {
			_ = s.SendPacket(newFriendRemovePacket(targetID))
		}
		_ = s.SendPacket(newFriendSyncPacket(friendPushAddBlack, []friendSyncEntry{blackEntry}))
		msg := fmt.Sprintf("已将【%s】加入黑名单", blackEntry.Name)
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return
	}

	removedSelf := s.Player().RemoveFriendEntry(targetID)
	s.Player().AddBlacklistEntry(targetID)
	_ = s.SavePlayer()
	if removedSelf {
		_ = s.SendPacket(newFriendRemovePacket(targetID))
		if e.RemoveOfflineFriend != nil {
			e.RemoveOfflineFriend(targetID, selfID)
		}
	}
	_ = s.SendPacket(newFriendSyncPacket(friendPushAddBlack, []friendSyncEntry{
		buildFriendEntryForPlayer(target, false, 0),
	}))
	msg := fmt.Sprintf("已将【%s】加入黑名单", targetName)
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)
}

// FormatAdvancedTabBody 生成人物高级各页签富文本内容
func FormatAdvancedTabBody(p *player.Player, tab int) string {
	if p == nil {
		return ""
	}
	p.RecalculateStats()
	ws := p.EnsureMartialSoul()
	ms := p.EnsureMohun()
	curTier := player.WuhunSetTier(ws.SlotStars)
	curPct := player.WuhunSetBonusPercent(curTier)

	switch tab {
	case ui.AdvancedTabPowerIdx:
		pb := player.ComputePlayerPowerBreakdown(p)
		titleText := p.Title
		if titleText == "" {
			titleText = "无"
		}
		return strings.Join([]string{
			fmt.Sprintf("*9当前称号: *0%s", titleText),
			fmt.Sprintf("*6基础实力:%d", pb.BaseTotal),
			fmt.Sprintf("*0人物等级        实力: %d", pb.LevelPower),
			fmt.Sprintf("*0装备品质        实力: %d", pb.EquipQualityPower),
			fmt.Sprintf("*0装备凹槽        实力: %d", pb.EquipSocketPower),
			fmt.Sprintf("*0装备优质        实力: %d", pb.EquipSuperiorPower),
			fmt.Sprintf("*0装备追加        实力: %d", pb.EquipEnhancePower),
			fmt.Sprintf("*0装备资质        实力: %d", pb.EquipQualPower),
			fmt.Sprintf("*6额外实力:%d", pb.ExtraTotal),
			fmt.Sprintf("*0人物潜能        实力: %d", pb.PotentialPower),
			fmt.Sprintf("*0人物修炼        实力: %d", pb.CultivationPower),
			fmt.Sprintf("*0装备炼化        实力: %d", pb.EquipRefinePower),
			fmt.Sprintf("*0装备附加        实力: %d", pb.EquipExtraAttrPower),
			fmt.Sprintf("*0羽翼等级        实力: %d", pb.WingLevelPower),
			fmt.Sprintf("*0魔魂数量        实力: %d", pb.MohunCountPower),
			fmt.Sprintf("*0魔魂品质        实力: %d", pb.MohunQualityPower),
			fmt.Sprintf("*0魔魂等级        实力: %d", pb.MohunLevelPower),
			fmt.Sprintf("*0武魂等级        实力: %d", pb.WuhunLevelPower),
			fmt.Sprintf("*0法宝品质        实力: %d", pb.TalismanQualityPower),
			fmt.Sprintf("*0法宝凹槽        实力: %d", pb.TalismanSocketPower),
			fmt.Sprintf("*0法宝优质        实力: %d", pb.TalismanSuperiorPower),
			fmt.Sprintf("*0法宝追加        实力: %d", pb.TalismanEnhancePower),
			fmt.Sprintf("*9总实力:%d", pb.GrandTotal),
			fmt.Sprintf("*9实力称号: *6%s", player.StrengthBadgeTitle(player.StrengthBadgeFromBreakdown(pb))),
			" ",
			"*0【实力说明】",
			"*0阁下实力达到一定程度后可获得下列称号:",
			"*9实力称号    实力分数",
			"*0平民        基础 0-49",
			"*0武夫        基础 50-99",
			"*0勇者        基础 100-149",
			"*0侠士        基础 150-299",
			"*0校尉        基础 300-349",
			"*0都督        基础 350-399",
			"*0将军        基础 400-449",
			"*0王者        基础 450-499",
			"*0追仙        基础 500-549",
			"*0尊神        基础 550~",
			"*0仙帝        基础 550~",
			"*0            基础+额外 1000~",
			"*0神皇        基础 950~",
			"*0            基础+额外 2000~",
			"*0神圣        基础 1200~",
			"*0            基础+额外 3000~",
			"*0无天        基础 1400~",
			"*0            基础+额外 3500~",
		}, "_")
	case ui.AdvancedTabCurrencyIdx:
		return strings.Join([]string{
			fmt.Sprintf("*9银两：*6%d", p.Wealth.SilverCoins),
			fmt.Sprintf("*9储备金：*0%d", p.Wealth.ReserveCoins),
			fmt.Sprintf("*9仙晶：*6%d", p.Wealth.ImmortalCrystals),
			fmt.Sprintf("*9魔魂精粹：*3%d", ms.Fragments),
			fmt.Sprintf("*9魔魂经验：*3%d", ms.ExpPool),
			fmt.Sprintf("*9门贡：*0%d", p.Wealth.SectContribution),
			fmt.Sprintf("*9修为：*0%d", p.Wealth.Cultivation),
			fmt.Sprintf("*9充值积分：*0%d", p.Wealth.RechargePoints),
		}, "_")
	case ui.AdvancedTabActiveIdx:
		titleText := p.Title
		if titleText == "" {
			titleText = "无"
		}
		vipText := "*0无"
		if player.ClampVipLevel(p.VipLevel) > 0 {
			vipText = "*6" + player.FormatVipLabel(p.VipLevel)
		}
		return strings.Join([]string{
			fmt.Sprintf("*9VIP等级：%s", vipText),
			fmt.Sprintf("*9体力：*3%d/%d", p.Wealth.Stamina, p.Wealth.MaxStamina),
			fmt.Sprintf("*9活力：*3%d/%d", p.Wealth.VitalityEnergy, p.Wealth.MaxVitalityEnergy),
			fmt.Sprintf("*9人气(功德)：*0%d", p.Wealth.Popularity),
			fmt.Sprintf("*9PK值：*0%d", p.PK.PKValue),
			fmt.Sprintf("*9当前称号：*0%s", titleText),
		}, "_")
	default:
		var lines []string
		if curTier > 0 {
			lines = append(lines,
				fmt.Sprintf("*9武魂套装(%d)", curTier),
				fmt.Sprintf("*3      攻击+%.1f%%", curPct),
				fmt.Sprintf("*3      法攻+%.1f%%", curPct),
				fmt.Sprintf("*3      生命+%.1f%%", curPct),
				fmt.Sprintf("*3      防御+%.1f%%", curPct),
				fmt.Sprintf("*3      法防+%.1f%%", curPct),
			)
		}
		if equipLines := player.FormatEquipmentSetStatusLines(player.EvaluateEquipmentSets(p.Equipment)); len(equipLines) > 0 {
			lines = append(lines, equipLines...)
		}
		if p.AutoHeal.AutoHPPool > 0 {
			hpTotal := p.AutoHeal.AutoHPPool + p.AutoHeal.AutoHPUsed
			lines = append(lines,
				"*9大红药包",
				fmt.Sprintf("*3      %d/%d", p.AutoHeal.AutoHPPool, hpTotal),
			)
		}
		if p.AutoHeal.AutoMPPool > 0 {
			mpTotal := p.AutoHeal.AutoMPPool + p.AutoHeal.AutoMPUsed
			lines = append(lines,
				"*9大蓝药包",
				fmt.Sprintf("*3      %d/%d", p.AutoHeal.AutoMPPool, mpTotal),
			)
		}
		return strings.Join(lines, "_")
	}
}

// AdvancedCurrencyRow 货币列表单行数据
type AdvancedCurrencyRow struct {
	IconSpec string
	Name     string
	Value    int64
}

// BuildAdvancedCurrencyRows 按人物货币面板顺序返回「基本」与「其他」两组货币明细
func BuildAdvancedCurrencyRows(p *player.Player) (basic []AdvancedCurrencyRow, other []AdvancedCurrencyRow) {
	if p == nil {
		return nil, nil
	}
	ms := p.EnsureMohun()
	basic = []AdvancedCurrencyRow{
		{IconSpec: "$5690000", Name: "银两", Value: p.Wealth.SilverCoins},
		{IconSpec: "$5680000", Name: "仙晶", Value: int64(p.Wealth.ImmortalCrystals)},
		{IconSpec: "$5690000", Name: "储备金", Value: p.Wealth.ReserveCoins},
		{IconSpec: "%5311616@2", Name: "修为", Value: int64(p.Wealth.Cultivation)},
		{IconSpec: "%5311616@4", Name: "充值积分", Value: int64(p.Wealth.RechargePoints)},
	}
	other = []AdvancedCurrencyRow{
		{IconSpec: "%5311616@1", Name: "战功", Value: int64(p.Wealth.ArenaPoints)},
		{IconSpec: "%5511616@26", Name: "灵气", Value: int64(p.Wealth.Aura)},
		{IconSpec: "%5871616@6", Name: "魔精", Value: 0},
		{IconSpec: "%5871616@13", Name: "声望", Value: int64(p.Wealth.ChivalryPoints)},
		{IconSpec: "%5511616@20", Name: "魔魂经验", Value: int64(ms.ExpPool)},
		{IconSpec: "%5311616@6", Name: "通宝禄", Value: int64(p.Wealth.TongBao)},
		{IconSpec: "$5640000", Name: "门贡", Value: int64(p.Wealth.SectContribution)},
		{IconSpec: "%5311616@13", Name: "帮贡", Value: int64(p.Wealth.GuildContribution)},
		{IconSpec: "%5311616@9", Name: "功德", Value: int64(p.Wealth.Popularity)},
	}
	return basic, other
}

func formatAdvancedCurrencyTable(rows []AdvancedCurrencyRow) string {
	cells := make([]string, 0, len(rows)*3)
	for _, r := range rows {
		cells = append(cells, r.IconSpec, "0"+r.Name, fmt.Sprintf("0%d", r.Value))
	}
	return strings.Join(cells, "_@")
}

func (e *Env[S]) refreshAdvancedPanelInPlace(s S) {
	if s.Player() == nil {
		return
	}
	if s.PanelState().AdvancedUI.tab == ui.AdvancedTabCurrencyIdx {
		s.SendUIText(ui.AdvancedFormBase, "人物货币_@_@返回")
		basic, other := BuildAdvancedCurrencyRows(s.Player())
		s.SendUIText(ui.AdvancedCurrencyBasicLbl, "9基本")
		s.SendUIText(ui.AdvancedCurrencyBasicTbl, formatAdvancedCurrencyTable(basic))
		s.SendUIText(ui.AdvancedCurrencyOtherLbl, "9其他")
		s.SendUIText(ui.AdvancedCurrencyOtherTbl, formatAdvancedCurrencyTable(other))
		return
	}

	if s.PanelState().AdvancedUI.tab == ui.AdvancedTabPowerIdx {
		s.SendUIText(ui.AdvancedFormBase, "人物高级_@排行_@返回")
	} else {
		s.SendUIText(ui.AdvancedFormBase, "人物高级_@_@返回")
	}

	tabLabels := [4]struct {
		id   int32
		name string
	}{
		{ui.AdvancedTabStatus, "状态"},
		{ui.AdvancedTabPower, "实力"},
		{ui.AdvancedTabCurrency, "货币"},
		{ui.AdvancedTabActive, "活跃"},
	}
	for idx, item := range tabLabels {
		colorPrefix := "0"
		if idx == s.PanelState().AdvancedUI.tab {
			colorPrefix = "6"
		}
		s.SendUIText(item.id, colorPrefix+item.name)
	}
	s.SendUIText(ui.AdvancedBodyWidget, FormatAdvancedTabBody(s.Player(), s.PanelState().AdvancedUI.tab))
}

// OpenAdvancedPanel 打开人物高级界面（Form 180），默认停留在状态页签
func (e *Env[S]) OpenAdvancedPanel(s S) bool {
	return e.OpenAdvancedPanelOnTab(s, ui.AdvancedTabStatusIdx)
}

const (
	advancedPowerSubMain    int8 = 0
	advancedPowerSubExplain int8 = 1
	advancedPowerSubDetail  int8 = 2

	powerDetailEquipQuality  int8 = 1
	powerDetailEquipSocket   int8 = 2
	powerDetailEquipSuperior int8 = 3
	powerDetailEquipEnhance  int8 = 4
	powerDetailEquipQual     int8 = 5
	powerDetailCultivation   int8 = 6
	powerDetailEquipRefine   int8 = 7
	powerDetailEquipExtra    int8 = 8
	powerDetailWingLevel     int8 = 9
	powerDetailMohunCount    int8 = 10
	powerDetailMohunQuality  int8 = 11
	powerDetailMohunLevel    int8 = 12
	powerDetailWuhunLevel    int8 = 13
	powerDetailFabaoQuality  int8 = 14
	powerDetailFabaoSocket   int8 = 15
	powerDetailFabaoSuperior int8 = 16
	powerDetailFabaoAppend   int8 = 17
)

var advancedPowerEquipSlotOrder = []player.EquipSlot{
	player.EquipSlotHelmet,
	player.EquipSlotShoulder,
	player.EquipSlotArmor,
	player.EquipSlotBelt,
	player.EquipSlotPants,
	player.EquipSlotNecklace,
	player.EquipSlotCloak,
	player.EquipSlotBracer,
	player.EquipSlotGloves,
	player.EquipSlotShoes,
	player.EquipSlotRingLeft,
	player.EquipSlotRingRgt,
	player.EquipSlotWeapon,
	player.EquipSlotWing,
}

type advancedPowerOverviewRow struct {
	label string
	value string
	kind  int8
	color string
}

func buildAdvancedPowerOverviewRows(pb player.PlayerPowerBreakdown) []advancedPowerOverviewRow {
	return []advancedPowerOverviewRow{
		{label: fmt.Sprintf("基础实力:%d", pb.BaseTotal), value: " ", kind: 0, color: "6"},
		{label: "人物等级", value: fmt.Sprintf("实力: %d", pb.LevelPower), kind: 0, color: "0"},
		{label: "装备品质", value: fmt.Sprintf("实力: %d", pb.EquipQualityPower), kind: powerDetailEquipQuality, color: "0"},
		{label: "装备凹槽", value: fmt.Sprintf("实力: %d", pb.EquipSocketPower), kind: powerDetailEquipSocket, color: "0"},
		{label: "装备优质", value: fmt.Sprintf("实力: %d", pb.EquipSuperiorPower), kind: powerDetailEquipSuperior, color: "0"},
		{label: "装备追加", value: fmt.Sprintf("实力: %d", pb.EquipEnhancePower), kind: powerDetailEquipEnhance, color: "0"},
		{label: "装备资质", value: fmt.Sprintf("实力: %d", pb.EquipQualPower), kind: powerDetailEquipQual, color: "0"},
		{label: fmt.Sprintf("额外实力:%d", pb.ExtraTotal), value: " ", kind: 0, color: "6"},
		{label: "人物潜能", value: fmt.Sprintf("实力: %d", pb.PotentialPower), kind: 0, color: "0"},
		{label: "人物修炼", value: fmt.Sprintf("实力: %d", pb.CultivationPower), kind: powerDetailCultivation, color: "0"},
		{label: "装备炼化", value: fmt.Sprintf("实力: %d", pb.EquipRefinePower), kind: powerDetailEquipRefine, color: "0"},
		{label: "装备附加", value: fmt.Sprintf("实力: %d", pb.EquipExtraAttrPower), kind: powerDetailEquipExtra, color: "0"},
		{label: "羽翼等级", value: fmt.Sprintf("实力: %d", pb.WingLevelPower), kind: powerDetailWingLevel, color: "0"},
		{label: "魔魂数量", value: fmt.Sprintf("实力: %d", pb.MohunCountPower), kind: powerDetailMohunCount, color: "0"},
		{label: "魔魂品质", value: fmt.Sprintf("实力: %d", pb.MohunQualityPower), kind: powerDetailMohunQuality, color: "0"},
		{label: "魔魂等级", value: fmt.Sprintf("实力: %d", pb.MohunLevelPower), kind: powerDetailMohunLevel, color: "0"},
		{label: "武魂等级", value: fmt.Sprintf("实力: %d", pb.WuhunLevelPower), kind: powerDetailWuhunLevel, color: "0"},
		{label: "法宝品质", value: fmt.Sprintf("实力: %d", pb.TalismanQualityPower), kind: powerDetailFabaoQuality, color: "0"},
		{label: "法宝凹槽", value: fmt.Sprintf("实力: %d", pb.TalismanSocketPower), kind: powerDetailFabaoSocket, color: "0"},
		{label: "法宝优质", value: fmt.Sprintf("实力: %d", pb.TalismanSuperiorPower), kind: powerDetailFabaoSuperior, color: "0"},
		{label: "法宝追加", value: fmt.Sprintf("实力: %d", pb.TalismanEnhancePower), kind: powerDetailFabaoAppend, color: "0"},
		{label: fmt.Sprintf("总实力:%d", pb.GrandTotal), value: " ", kind: 0, color: "9"},
	}
}

func advancedPowerEquipDisplayName(item *player.Item) string {
	if item == nil {
		return "无装备"
	}
	if item.Slot == player.EquipSlotWing || item.IsWing() {
		return item.Name
	}
	if item.AppendLevel > 0 {
		return fmt.Sprintf("%s%d★", item.Name, item.AppendLevel)
	}
	return item.Name
}

func advancedPowerBestQualName(item *player.Item) string {
	if item == nil || !item.IsIdentified || len(item.Qualifications) == 0 {
		return "普通"
	}
	bestTier := "普通"
	bestScore := -1
	for _, q := range item.Qualifications {
		score := player.EquipQualificationPower(&player.Item{
			IsIdentified:   true,
			Qualifications: []config.QualificationEntry{q},
		})
		if score > bestScore {
			bestScore = score
			bestTier = q.TierName
		}
	}
	if bestTier == "" {
		return "普通"
	}
	return bestTier
}

func collectAdvancedPowerEquippedItems(p *player.Player) []*player.Item {
	if p == nil || p.Equipment == nil {
		return nil
	}
	var out []*player.Item
	p.Equipment.RLock()
	for _, slot := range advancedPowerEquipSlotOrder {
		if it := p.Equipment.Slots[int16(slot)]; it != nil {
			out = append(out, it)
		}
	}
	p.Equipment.RUnlock()
	return out
}

func collectAdvancedPowerFabaoSlots(p *player.Player) [player.FabaoEquipSlotCount]*player.Item {
	var slots [player.FabaoEquipSlotCount]*player.Item
	if p == nil {
		return slots
	}
	if p.Fabao != nil {
		for i := 0; i < player.FabaoEquipSlotCount; i++ {
			slots[i] = p.Fabao.Slots[i]
		}
	}
	if slots[0] == nil && slots[1] == nil && slots[2] == nil && p.Equipment != nil {
		p.Equipment.RLock()
		if it := p.Equipment.Slots[int16(player.EquipSlotTalisman)]; it != nil && !it.IsCostume() {
			slots[0] = it
		}
		p.Equipment.RUnlock()
	}
	return slots
}

func formatAdvancedPowerItemIcon(item *player.Item, actionCode int, extra int64) string {
	if item == nil {
		return fmt.Sprintf("$%d@%d@%d", ui.AdvancedPowerEmptySlotIconID, actionCode, extra)
	}
	item.SyncMetaFromTemplate()
	cProto := config.ClientPrototypeID(item.TemplateID, item.Quality)
	return fmt.Sprintf("#%d@0@%d@%d", uint32(cProto), actionCode, extra)
}

func (e *Env[S]) openAdvancedPowerOverview(s S) {
	p := s.Player()
	if p == nil {
		return
	}
	st := &s.PanelState().AdvancedUI
	st.pageOpen = true
	st.tab = ui.AdvancedTabPowerIdx
	st.powerSubView = advancedPowerSubMain
	st.powerDetailKind = 0

	pb := player.ComputePlayerPowerBreakdown(p)
	title := player.StrengthBadgeTitle(player.StrengthBadgeFromBreakdown(pb))
	s.SendUIFormOpen(ui.AdvancedFormID, "180.ui", ui.BuildAdvancedPowerOverviewUI())
	_ = s.SendPacket(ui.AdvancedPowerOverviewStylePacket())
	s.SendUIText(ui.AdvancedFormBase, "实力详细评定_@确定_@返回")
	s.SendUIText(ui.AdvancedPowerTitleLbl, fmt.Sprintf("0当前称号：%s", title))
	s.SendUIText(ui.AdvancedPowerExplainBtn, "0说明")

	rows := buildAdvancedPowerOverviewRows(pb)
	cells := make([]string, 0, len(rows)*2)
	for _, r := range rows {
		cells = append(cells,
			fmt.Sprintf("%s%s@%d@%d", r.color, r.label, ui.AdvancedPowerDirectActionCode, r.kind),
			fmt.Sprintf("%s%s@%d@%d", r.color, r.value, ui.AdvancedPowerDirectActionCode, r.kind),
		)
	}
	s.SendUIText(ui.AdvancedPowerTable, strings.Join(cells, "_@"))
}

func (e *Env[S]) openAdvancedPowerExplain(s S) {
	st := &s.PanelState().AdvancedUI
	st.pageOpen = true
	st.tab = ui.AdvancedTabPowerIdx
	st.powerSubView = advancedPowerSubExplain
	st.powerDetailKind = 0

	s.SendUIFormOpen(ui.AdvancedFormID, "180.ui", ui.BuildAdvancedPowerExplainUI())
	_ = s.SendPacket(ui.AdvancedPowerExplainStylePacket())
	s.SendUIText(ui.AdvancedFormBase, "实力说明_@确定_@返回")
	s.SendUIText(ui.AdvancedPowerExplainIntro, "*0阁下实力达到一定程度后可获得下列称号:")

	explainRows := [][2]string{
		{"实力称号", "实力分数"},
		{"平民", "基础 0-49"},
		{"武夫", "基础 50-99"},
		{"勇者", "基础 100-149"},
		{"侠士", "基础 150-299"},
		{"校尉", "基础 300-349"},
		{"都督", "基础 350-399"},
		{"将军", "基础 400-449"},
		{"王者", "基础 450-499"},
		{"追仙", "基础 500-549"},
		{"尊神", "基础 550~"},
		{"仙帝", "基础 550~"},
		{" ", "基础+额外 1000~"},
		{"神皇", "基础 950~"},
		{" ", "基础+额外 2000~"},
		{"神圣", "基础 1200~"},
		{" ", "基础+额外 3000~"},
		{"无天", "基础 1400~"},
		{" ", "基础+额外 3500~"},
	}
	cells := make([]string, 0, len(explainRows)*2)
	for _, r := range explainRows {
		cells = append(cells, "9"+r[0], "9"+r[1])
	}
	s.SendUIText(ui.AdvancedPowerExplainTable, strings.Join(cells, "_@"))
}

func (e *Env[S]) openAdvancedPowerDetail(s S, kind int8) {
	p := s.Player()
	if p == nil {
		return
	}
	st := &s.PanelState().AdvancedUI
	st.pageOpen = true
	st.tab = ui.AdvancedTabPowerIdx
	st.powerSubView = advancedPowerSubDetail
	st.powerDetailKind = kind

	var (
		title string
		cols  []int16
		rowH  int8 = 19
		cells []string
		rows  int
		total int
	)
	act := ui.AdvancedPowerDirectActionCode

	switch kind {
	case powerDetailEquipQuality, powerDetailEquipSocket, powerDetailEquipSuperior,
		powerDetailEquipEnhance, powerDetailEquipQual, powerDetailEquipRefine, powerDetailEquipExtra:
		cols = []int16{22, 92, 54, 44}
		switch kind {
		case powerDetailEquipQuality:
			title = "装备品质"
		case powerDetailEquipSocket:
			title = "装备凹槽"
		case powerDetailEquipSuperior:
			title = "装备优质"
		case powerDetailEquipEnhance:
			title = "装备追加"
		case powerDetailEquipQual:
			title = "装备资质"
		case powerDetailEquipRefine:
			title = "装备炼化"
		case powerDetailEquipExtra:
			title = "装备附加"
		}
		items := collectAdvancedPowerEquippedItems(p)
		if len(items) == 0 {
			rows = 1
			cells = append(cells,
				fmt.Sprintf("$%d@%d@0", ui.AdvancedPowerEmptySlotIconID, act),
				fmt.Sprintf("0暂无已穿戴装备@%d@0", act),
				fmt.Sprintf("0无@%d@0", act),
				fmt.Sprintf("0+0@%d@0", act),
			)
		} else {
			for _, it := range items {
				isWing := it.Slot == player.EquipSlotWing || it.IsWing()
				var stateText string
				var score int
				switch kind {
				case powerDetailEquipQuality:
					stateText = config.QualityTierName(it.Quality)
					score = player.EquipQualityPower(it.Quality)
				case powerDetailEquipSocket:
					if isWing {
						stateText = "无洞"
					} else {
						sc := player.ItemEffectiveSocketCount(it)
						stateText = fmt.Sprintf("%d洞", sc)
						score = sc
					}
				case powerDetailEquipSuperior:
					if isWing {
						cnt := 0
						for _, g := range it.InlaidGems {
							if config.IsCraftedFeatherTemplateID(g.GemID) {
								cnt++
							}
						}
						stateText = fmt.Sprintf("%d根羽", cnt)
						score = player.WingFeatherSuperiorPower(it)
					} else {
						cnt := len(it.InlaidGems)
						stateText = fmt.Sprintf("%d颗宝石", cnt)
						score = player.EquipGemSuperiorPower(cnt)
					}
				case powerDetailEquipEnhance:
					stateText = fmt.Sprintf("+%d", it.AppendLevel)
					score = player.EquipAppendPower(it)
				case powerDetailEquipQual:
					if isWing {
						stateText = "普通"
					} else {
						stateText = advancedPowerBestQualName(it)
						score = player.EquipQualificationPower(it)
					}
				case powerDetailEquipRefine:
					if isWing {
						stateText = "无炼化"
					} else {
						stateText = "0星"
					}
				case powerDetailEquipExtra:
					if isWing {
						stateText = "无附加"
					} else {
						sum := player.EquipBonusPointsSum(it)
						stateText = fmt.Sprintf("+%d", sum)
						score = player.EquipExtraAttrItemPower(it)
					}
				}
				total += score
				colorDigit := forgeTitleColorDigit(it.Quality)
				cells = append(cells,
					formatAdvancedPowerItemIcon(it, act, it.InstanceID),
					fmt.Sprintf("%d%s@%d@%d", colorDigit, advancedPowerEquipDisplayName(it), act, it.InstanceID),
					fmt.Sprintf("0%s@%d@%d", stateText, act, it.InstanceID),
					fmt.Sprintf("0+%d@%d@%d", score, act, it.InstanceID),
				)
				rows++
			}
		}

	case powerDetailWingLevel:
		title = "实力详细评定"
		cols = []int16{22, 92, 54, 44}
		var wingItem *player.Item
		if p.Equipment != nil {
			p.Equipment.RLock()
			wingItem = p.Equipment.Slots[int16(player.EquipSlotWing)]
			p.Equipment.RUnlock()
		}
		dispLv, score := player.WingLevelInfoAndPower(p, wingItem)
		total = score
		rows = 1
		if wingItem != nil {
			colorDigit := forgeTitleColorDigit(wingItem.Quality)
			cells = append(cells,
				formatAdvancedPowerItemIcon(wingItem, act, wingItem.InstanceID),
				fmt.Sprintf("%d%s@%d@%d", colorDigit, wingItem.Name, act, wingItem.InstanceID),
				fmt.Sprintf("0%d@%d@%d", dispLv, act, wingItem.InstanceID),
				fmt.Sprintf("0+%d@%d@%d", score, act, wingItem.InstanceID),
			)
		} else {
			cells = append(cells,
				fmt.Sprintf("$%d@%d@0", ui.AdvancedPowerEmptySlotIconID, act),
				fmt.Sprintf("0无装备@%d@0", act),
				fmt.Sprintf("0%d@%d@0", dispLv, act),
				fmt.Sprintf("0+%d@%d@0", score, act),
			)
		}

	case powerDetailCultivation:
		title = "人物修炼总和"
		cols = []int16{118, 94}
		rowH = 18
		normal := 0
		for _, lv := range []int8{p.Cultivations.AttackLevel, p.Cultivations.DefenseLevel, p.Cultivations.MagDefLevel, p.Cultivations.SealResLevel} {
			if lv > 0 {
				normal += int(lv)
			}
		}
		total = normal
		rows = 3
		cells = []string{
			"0普通修炼", fmt.Sprintf("0+%d", normal),
			"0天书修炼", "0+0",
			"0帮派修炼", "0+0",
		}

	case powerDetailMohunCount:
		title = "魔魂数量"
		cols = []int16{118, 94}
		rowH = 18
		cnt := 0
		if p.Mohun != nil {
			for _, orb := range p.Mohun.Equipped {
				if orb != nil {
					cnt++
				}
			}
		}
		total = cnt
		rows = 1
		cells = []string{"0魔魂装备数", fmt.Sprintf("0+%d", cnt)}

	case powerDetailMohunQuality, powerDetailMohunLevel:
		cols = []int16{22, 92, 54, 44}
		if kind == powerDetailMohunQuality {
			title = "魔魂品质"
		} else {
			title = "魔魂等级"
		}
		if p.Mohun != nil {
			for _, orb := range p.Mohun.Equipped {
				if orb == nil {
					continue
				}
				name := orb.Name
				if k, ok := mohun.FindKind(orb.KindID); ok && name == "" {
					name = k.Name
				}
				lv := int(orb.Level)
				if lv < 1 {
					lv = 1
				}
				protoID := orb.ProtoID()
				colorDigit := forgeTitleColorDigit(orb.Quality)
				var stateText string
				var score int
				if kind == powerDetailMohunQuality {
					name = fmt.Sprintf("%sLV%d", name, lv)
					stateText = config.QualityTierName(orb.Quality)
					score = player.FabaoQualityPower(orb.Quality)
				} else {
					stateText = fmt.Sprintf("LV%d", lv)
					score = lv
				}
				total += score
				cells = append(cells,
					fmt.Sprintf("#%d@0@%d@0", uint32(protoID), act),
					fmt.Sprintf("%d%s@%d@0", colorDigit, name, act),
					fmt.Sprintf("0%s@%d@0", stateText, act),
					fmt.Sprintf("0+%d@%d@0", score, act),
				)
				rows++
			}
		}
		if rows == 0 {
			rows = 1
			cells = []string{
				fmt.Sprintf("$%d@%d@0", ui.AdvancedPowerEmptySlotIconID, act),
				"0未装备魔魂",
				"0无",
				"0+0",
			}
		}

	case powerDetailWuhunLevel:
		title = "实力详细评定"
		cols = []int16{22, 128, 62}
		rowH = 18
		ws := p.EnsureMartialSoul()
		for i := 0; i < wuhun.SlotCount; i++ {
			star := ws.SlotStars[i]
			if star < 0 {
				star = 0
			}
			score := int(star) / 2
			total += score
			cells = append(cells,
				player.WuhunSlotCellSpec(i, star),
				fmt.Sprintf("0%s%d星", wuhun.SlotDefs[i].StarName, star),
				fmt.Sprintf("0+%d", score),
			)
			rows++
		}

	case powerDetailFabaoQuality, powerDetailFabaoSocket, powerDetailFabaoSuperior, powerDetailFabaoAppend:
		cols = []int16{22, 92, 54, 44}
		switch kind {
		case powerDetailFabaoQuality:
			title = "法宝品质"
		case powerDetailFabaoSocket:
			title = "法宝凹槽"
		case powerDetailFabaoSuperior:
			title = "法宝优质"
		case powerDetailFabaoAppend:
			title = "法宝追加"
		}
		fSlots := collectAdvancedPowerFabaoSlots(p)
		for i := 0; i < player.FabaoEquipSlotCount; i++ {
			it := fSlots[i]
			if it == nil {
				cells = append(cells,
					fmt.Sprintf("$%d@%d@0", ui.AdvancedPowerEmptySlotIconID, act),
					fmt.Sprintf("0无装备@%d@0", act),
					fmt.Sprintf("0无@%d@0", act),
					fmt.Sprintf("0+0@%d@0", act),
				)
				rows++
				continue
			}
			var stateText string
			var score int
			appendLv := it.FabaoAppendLevel
			if appendLv <= 0 {
				appendLv = int16(it.AppendLevel)
			}
			switch kind {
			case powerDetailFabaoQuality:
				stateText = config.QualityTierName(it.Quality)
				score = player.FabaoQualityPower(it.Quality)
			case powerDetailFabaoSocket:
				sc := player.ItemEffectiveSocketCount(it)
				stateText = fmt.Sprintf("%d洞", sc)
				score = sc
			case powerDetailFabaoSuperior:
				cnt := len(it.InlaidGems)
				stateText = fmt.Sprintf("%d颗宝石", cnt)
				score = player.FabaoGemSuperiorPower(cnt)
			case powerDetailFabaoAppend:
				stateText = fmt.Sprintf("+%d", appendLv)
				score = player.FabaoAppendPower(appendLv)
			}
			total += score
			colorDigit := forgeTitleColorDigit(it.Quality)
			display := fabao.FormatFabaoDisplayTitle(it.Name, it.RequiredLevel, 0)
			cells = append(cells,
				formatAdvancedPowerItemIcon(it, act, it.InstanceID),
				fmt.Sprintf("%d%s@%d@%d", colorDigit, display, act, it.InstanceID),
				fmt.Sprintf("0%s@%d@%d", stateText, act, it.InstanceID),
				fmt.Sprintf("0+%d@%d@%d", score, act, it.InstanceID),
			)
			rows++
		}

	default:
		e.openAdvancedPowerOverview(s)
		return
	}

	s.SendUIFormOpen(ui.AdvancedFormID, "180.ui", ui.BuildAdvancedPowerDetailUI(cols, rows, rowH))
	_ = s.SendPacket(ui.AdvancedPowerDetailStylePacket(rows > 0))
	s.SendUIText(ui.AdvancedFormBase, title+"_@确定_@返回")
	if rows > 0 {
		s.SendUIText(ui.AdvancedPowerDetailTable, strings.Join(cells, "_@"))
	}
	s.SendUIText(ui.AdvancedPowerDetailTotalLbl, fmt.Sprintf("0本项总得分：  %d", total))
}

func (e *Env[S]) handleAdvancedPowerUIForm(s S, pkt *protocol.Packet, resourceID, extra int32) {
	st := &s.PanelState().AdvancedUI
	if resourceID == ui.AdvancedSoftRight {
		if st.powerSubView == advancedPowerSubExplain || st.powerSubView == advancedPowerSubDetail {
			e.openAdvancedPowerOverview(s)
			return
		}
		e.OpenAdvancedPanelOnTab(s, ui.AdvancedTabStatusIdx)
		return
	}
	if resourceID == ui.AdvancedPowerExplainBtn {
		e.openAdvancedPowerExplain(s)
		return
	}
	if resourceID == ui.AdvancedPowerTable {
		var kind int8
		if pkt != nil && len(pkt.Elements) >= 4 {
			if kVal, ok := pkt.GetInteger(3); ok {
				kind = int8(kVal)
			}
		}
		if kind == 0 && extra > 0 {
			kind = int8(extra)
		}
		if kind == 0 && pkt != nil && len(pkt.Elements) >= 9 {
			if cellIdx, ok := pkt.GetInteger(8); ok && cellIdx >= 0 {
				rows := buildAdvancedPowerOverviewRows(player.ComputePlayerPowerBreakdown(s.Player()))
				row := int(cellIdx) / 2
				if row >= 0 && row < len(rows) {
					kind = rows[row].kind
				}
			}
		}
		if kind > 0 {
			e.openAdvancedPowerDetail(s, kind)
		}
		return
	}
	if resourceID == ui.AdvancedPowerDetailTable {
		if st.powerDetailKind == powerDetailCultivation ||
			st.powerDetailKind == powerDetailMohunCount ||
			st.powerDetailKind == powerDetailMohunQuality ||
			st.powerDetailKind == powerDetailMohunLevel ||
			st.powerDetailKind == powerDetailWuhunLevel {
			return
		}
		var instID int64
		if pkt != nil && len(pkt.Elements) >= 4 {
			if v, ok := pkt.GetInteger(3); ok && v > 0 {
				instID = v
			}
		}
		if instID == 0 && extra > 0 {
			instID = int64(extra)
		}
		if instID > 0 && e.ResolveItemDetail != nil {
			protoID, desc := e.ResolveItemDetail(s.Player(), int32(instID))
			if desc != "" {
				s.SendItemDetail(protoID, desc)
			}
		}
	}
}

// OpenAdvancedPanelOnTab 按指定页签（0状态、1实力、2货币、3活跃）打开人物高级界面
func (e *Env[S]) OpenAdvancedPanelOnTab(s S, tab int) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}
	if tab < ui.AdvancedTabStatusIdx || tab > ui.AdvancedTabActiveIdx {
		tab = ui.AdvancedTabStatusIdx
	}

	s.CloseMutuallyExclusivePanels()
	s.PanelState().AdvancedUI.pageOpen = true
	s.PanelState().AdvancedUI.tab = tab
	s.PanelState().AdvancedUI.powerSubView = advancedPowerSubMain
	s.PanelState().AdvancedUI.powerDetailKind = 0

	if tab == ui.AdvancedTabPowerIdx {
		e.openAdvancedPowerOverview(s)
		return true
	}

	s.SendUIFormOpen(ui.AdvancedFormID, "180.ui", ui.BuildAdvancedPanelUI(tab))

	if tab == ui.AdvancedTabCurrencyIdx {
		_ = s.SendPacket(ui.AdvancedCurrencyStylePacket())
	}
	e.refreshAdvancedPanelInPlace(s)
	return true
}

func (e *Env[S]) closeAdvancedPanel(s S) {
	s.PanelState().AdvancedUI.pageOpen = false
	s.SendUIFormClose(ui.AdvancedFormID)
}

func (e *Env[S]) handleAdvancedUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.Player() == nil {
		return
	}
	if subCmd == 5 {
		s.PanelState().AdvancedUI.pageOpen = false
		return
	}
	if s.PanelState().AdvancedUI.tab == ui.AdvancedTabPowerIdx &&
		resourceID != ui.AdvancedTabStatus && resourceID != ui.AdvancedTabCurrency && resourceID != ui.AdvancedTabActive {
		e.handleAdvancedPowerUIForm(s, pkt, resourceID, extra)
		return
	}
	if resourceID == ui.AdvancedSoftRight {
		if s.PanelState().AdvancedUI.tab == ui.AdvancedTabCurrencyIdx {
			e.OpenAdvancedPanelOnTab(s, ui.AdvancedTabStatusIdx)
			return
		}
		e.closeAdvancedPanel(s)
		return
	}
	if resourceID == ui.AdvancedCurrencyBasicTbl || resourceID == ui.AdvancedCurrencyOtherTbl {
		return
	}

	var targetTab int
	switch resourceID {
	case ui.AdvancedTabStatus:
		targetTab = ui.AdvancedTabStatusIdx
	case ui.AdvancedTabPower:
		targetTab = ui.AdvancedTabPowerIdx
	case ui.AdvancedTabCurrency:
		targetTab = ui.AdvancedTabCurrencyIdx
	case ui.AdvancedTabActive:
		targetTab = ui.AdvancedTabActiveIdx
	default:
		targetTab = s.PanelState().AdvancedUI.tab
	}

	curTab := s.PanelState().AdvancedUI.tab
	layoutChanged := (targetTab == ui.AdvancedTabCurrencyIdx) != (curTab == ui.AdvancedTabCurrencyIdx) ||
		(targetTab == ui.AdvancedTabPowerIdx) != (curTab == ui.AdvancedTabPowerIdx)
	if !s.PanelState().AdvancedUI.pageOpen || layoutChanged {
		e.OpenAdvancedPanelOnTab(s, targetTab)
		return
	}
	s.PanelState().AdvancedUI.tab = targetTab
	e.refreshAdvancedPanelInPlace(s)
}

var bulkAllocStatTitles = [5]string{"力量", "防御", "体力", "智力", "敏捷"}

// OpenBulkAllocPanel 打开人物批量加点窗体（Form 377）
func (e *Env[S]) OpenBulkAllocPanel(s S) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	if s.InBattle() {
		s.SendCharacterAttributesPanel()
		s.SendFloatingNotice("战斗中无法进行批量加点")
		return
	}

	s.CloseMutuallyExclusivePanels()
	s.PanelState().BulkAllocUI.reset()
	s.PanelState().BulkAllocUI.pageOpen = true

	uiBytes := ui.BuildBulkAllocUI()
	s.SendUIFormOpen(ui.BulkAllocFormID, "377.ui", uiBytes)
	_ = s.SendPacket(ui.BulkAllocPlainFlagsPacket())
	e.refreshBulkAllocPanelInPlace(s, true)
}

func (e *Env[S]) closeBulkAllocPanel(s S) {
	s.PanelState().BulkAllocUI.close()
	s.SendUIFormClose(ui.BulkAllocFormID)
}

func (e *Env[S]) refreshBulkAllocPanelInPlace(s S, clearInputs bool) {
	if s.Player() == nil {
		return
	}

	s.Player().RLock()
	sp := *s.Player().ActiveStatPoints()
	eqBonus := s.Player().Build.EquipmentBonus
	s.Player().RUnlock()

	currentStats := [5]int16{sp.Strength, sp.Defense, sp.Vitality, sp.Intellect, sp.Agility}
	bonusStats := [5]int16{eqBonus.Strength, eqBonus.Defense, eqBonus.Vitality, eqBonus.Intellect, eqBonus.Agility}

	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(ui.BulkAllocFormBase)
	pkt.AddShort(1)
	pkt.AddString("批量加点_@确定_@返回")

	pkt.AddInt(ui.BulkAllocInfoLabel)
	pkt.AddShort(1)
	pkt.AddString(fmt.Sprintf("9剩余潜能点数：%d", sp.UnassignedPoints))

	for i, statVal := range currentStats {
		pkt.AddInt(ui.BulkAllocStrLabel + int32(i))
		pkt.AddShort(1)
		if bonusStats[i] > 0 {
			pkt.AddString(fmt.Sprintf("9%s(当前:%d+%d)", bulkAllocStatTitles[i], statVal, bonusStats[i]))
		} else {
			pkt.AddString(fmt.Sprintf("9%s(当前:%d)", bulkAllocStatTitles[i], statVal))
		}
	}

	pkt.AddInt(ui.BulkAllocHintLabel)
	pkt.AddShort(1)
	pkt.AddString("0数字键或确定输入，点确认加点生效")

	if clearInputs {
		for i := 0; i < 5; i++ {
			pkt.AddInt(ui.BulkAllocStrInput + int32(i))
			pkt.AddShort(1)
			pkt.AddString("")
		}
	}

	pkt.AddInt(ui.BulkAllocActionTable)
	pkt.AddShort(1)
	pkt.AddString("9确认加点@21@1")

	pkt.AddInt(ui.BulkAllocClearBtn)
	pkt.AddShort(1)
	pkt.AddString("9清空重填")
	_ = s.SendPacket(pkt)
}

func (e *Env[S]) handleBulkAllocTextBatch(s S, pkt *protocol.Packet) {
	if !s.PanelState().BulkAllocUI.pageOpen || len(pkt.Elements) < 3 {
		return
	}
	batchIdx, okBatch := pkt.GetInteger(1)
	count, okCount := pkt.GetInteger(2)
	if !okBatch || !okCount || batchIdx < 0 || count < 0 {
		return
	}
	for i := int64(0); i < count; i++ {
		idx := int(batchIdx)*5 + int(i)
		if idx < 0 || idx >= len(s.PanelState().BulkAllocUI.pendingInputs) {
			continue
		}
		if val, ok := pkt.GetString(3 + int(i)); ok {
			s.PanelState().BulkAllocUI.pendingInputs[idx] = val
		}
	}
}

func (e *Env[S]) handleBulkAllocUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.Player() == nil || subCmd != 2 {
		return
	}
	if !s.PanelState().BulkAllocUI.pageOpen {
		return
	}

	switch resourceID {
	case ui.BulkAllocSoftRight:
		e.closeBulkAllocPanel(s)
		s.SendCharacterAttributesPanel()
	case ui.BulkAllocClearBtn:
		s.PanelState().BulkAllocUI.pendingInputs = [5]string{}
		e.refreshBulkAllocPanelInPlace(s, true)
	case ui.BulkAllocActionTable:
		action := extra
		if len(pkt.Elements) >= 4 {
			if eVal, ok := pkt.GetInteger(3); ok && (int32(eVal) == ui.BulkAllocActionConfirm || int32(eVal) == ui.BulkAllocActionClear) {
				action = int32(eVal)
			}
		}
		if action != ui.BulkAllocActionConfirm && action != ui.BulkAllocActionClear && len(pkt.Elements) >= 9 {
			if cellIdx, ok := pkt.GetInteger(8); ok {
				if cellIdx == 0 {
					action = ui.BulkAllocActionConfirm
				} else if cellIdx == 1 {
					action = ui.BulkAllocActionClear
				}
			}
		}

		switch action {
		case ui.BulkAllocActionClear:
			s.PanelState().BulkAllocUI.pendingInputs = [5]string{}
			e.refreshBulkAllocPanelInPlace(s, true)
		case ui.BulkAllocActionConfirm:
			e.submitBulkAllocInputs(s)
		}
	}
}

func parseBulkAllocStatInputs(raw [5]string) ([5]int16, int32, error) {
	var vals [5]int16
	var total int32
	for i, text := range raw {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			continue
		}
		n, err := strconv.Atoi(trimmed)
		if err != nil || n < 0 || n > math.MaxInt16 {
			return [5]int16{}, 0, fmt.Errorf("%s输入点数格式无效", bulkAllocStatTitles[i])
		}
		vals[i] = int16(n)
		total += int32(n)
	}
	if total <= 0 {
		return [5]int16{}, 0, fmt.Errorf("请输入需要分配的属性点数")
	}
	return vals, total, nil
}

func (e *Env[S]) submitBulkAllocInputs(s S) {
	if s.Player() == nil {
		return
	}
	if s.InBattle() {
		e.refreshBulkAllocPanelInPlace(s, false)
		s.SendFloatingNotice("战斗中无法进行批量加点")
		return
	}

	vals, total, err := parseBulkAllocStatInputs(s.PanelState().BulkAllocUI.pendingInputs)
	if err != nil {
		e.refreshBulkAllocPanelInPlace(s, false)
		s.SendFloatingNotice(err.Error())
		return
	}

	s.Player().RLock()
	activeSpec := s.Player().Build.ActiveSpec
	s.Player().RUnlock()

	if err := s.Player().AllocatePoints(activeSpec, vals[0], vals[1], vals[2], vals[3], vals[4]); err != nil {
		e.refreshBulkAllocPanelInPlace(s, false)
		s.SendFloatingNotice(err.Error())
		return
	}

	s.Player().RLock()
	remaining := s.Player().ActiveStatPoints().UnassignedPoints
	s.Player().RUnlock()

	e.closeBulkAllocPanel(s)
	_ = s.SavePlayer()
	s.SendCharacterAttributesPanel()
	s.SyncVitals()

	notice := fmt.Sprintf("批量加点成功！共分配 %d 点，当前剩余潜能点 %d。", total, remaining)
	s.SendFloatingNotice(notice)
	s.SendSystemNotice(notice)
}

// OpenStatRespecPanel 打开客户端原生人物洗点界面（Form 122）并同步当前五维与潜能点
func (e *Env[S]) OpenStatRespecPanel(s S) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	if s.InBattle() {
		s.SendFloatingNotice("战斗中无法进行洗点操作")
		return
	}

	s.Player().RLock()
	x := s.Player().X
	y := s.Player().Y
	charID := s.Player().CharID
	s.Player().RUnlock()

	openPkt := protocol.NewPacket(protocol.OpCameraAnchor)
	openPkt.AddInt(0)
	openPkt.AddInt(charID)
	openPkt.AddShort(x)
	openPkt.AddShort(player.StatRespecModeCode)
	openPkt.AddShort(y)
	openPkt.AddInt(player.StatRespecFormID)
	openPkt.AddShort(186)
	_ = s.SendPacket(openPkt)

	e.sendStatRespecSnapshot(s)
	s.SendSystemNotice("人物洗点每改动 1 点消耗 100000，优先扣除储备金，不足部分扣除银两。")
}

// sendStatRespecSnapshot 下发人物洗点初始数据（OpCode 2403 SubCmd 1）
func (e *Env[S]) sendStatRespecSnapshot(s S) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	s.Player().RLock()
	sp := *s.Player().ActiveStatPoints()
	s.Player().RUnlock()

	pkt := protocol.NewPacket(protocol.OpStatRespec)
	pkt.AddByte(1)
	pkt.AddShort(sp.Strength)
	pkt.AddShort(sp.Defense)
	pkt.AddShort(sp.Vitality)
	pkt.AddShort(sp.Intellect)
	pkt.AddShort(sp.Agility)
	pkt.AddShort(sp.UnassignedPoints)
	pkt.AddShort(player.StatRespecClientDisplayUnitCost)
	pkt.AddInt(math.MaxInt32)
	_ = s.SendPacket(pkt)
}

// handleStatRespec 处理人物洗点请求（OpCode 2403）
func (e *Env[S]) handleStatRespec(s S, pkt *protocol.Packet) {
	s.SessionLock()
	defer s.SessionUnlock()

	if !s.IsInWorld() || s.Player() == nil || len(pkt.Elements) == 0 {
		return
	}
	subCmd, ok := pkt.GetInteger(0)
	if !ok {
		return
	}

	switch subCmd {
	case 1:
		e.sendStatRespecSnapshot(s)
	case 2:
		if s.InBattle() {
			e.sendStatRespecResult(s, 3, "战斗中无法洗点")
			return
		}
		if len(pkt.Elements) < 7 {
			e.sendStatRespecResult(s, 3, "洗点数据格式错误")
			return
		}
		vStr, ok1 := pkt.GetInteger(1)
		vDef, ok2 := pkt.GetInteger(2)
		vVit, ok3 := pkt.GetInteger(3)
		vInt, ok4 := pkt.GetInteger(4)
		vAgi, ok5 := pkt.GetInteger(5)
		vUn, ok6 := pkt.GetInteger(6)
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
			e.sendStatRespecResult(s, 3, "洗点数值解析失败")
			return
		}

		changedPoints, totalCost, usedReserve, usedSilver, err := s.Player().ApplyStatRespecWithCost(
			int16(vStr), int16(vDef), int16(vVit), int16(vInt), int16(vAgi), int16(vUn),
			player.StatRespecUnitCost,
		)
		if err != nil {
			e.sendStatRespecResult(s, 3, err.Error())
			return
		}

		s.SyncWealth()
		s.SyncVitals()
		_ = s.SavePlayer()
		msg := formatStatRespecSuccessMessage(changedPoints, totalCost, usedReserve, usedSilver)
		e.sendStatRespecResult(s, 2, msg)
		log.Printf("[respec] 玩家 %s 完成洗点: 攻=%d 防=%d 血=%d 灵=%d 敏=%d 剩余=%d 改动=%d 消耗储备=%d 银两=%d",
			s.Player().Name, vStr, vDef, vVit, vInt, vAgi, vUn, changedPoints, usedReserve, usedSilver)
	}
}

func formatStatRespecSuccessMessage(changedPoints int16, totalCost, usedReserve, usedSilver int64) string {
	if totalCost <= 0 {
		return "洗点成功！属性点已重新分配。"
	}
	if usedSilver > 0 && usedReserve > 0 {
		return fmt.Sprintf("洗点成功！改动 %d 点，共消耗储备金 %d、银两 %d。", changedPoints, usedReserve, usedSilver)
	}
	if usedSilver > 0 {
		return fmt.Sprintf("洗点成功！改动 %d 点，共消耗银两 %d。", changedPoints, usedSilver)
	}
	return fmt.Sprintf("洗点成功！改动 %d 点，共消耗储备金 %d。", changedPoints, usedReserve)
}

func (e *Env[S]) sendStatRespecResult(s S, subCmd int8, msg string) {
	pkt := protocol.NewPacket(protocol.OpStatRespec)
	pkt.AddByte(subCmd)
	pkt.AddString(msg)
	_ = s.SendPacket(pkt)
}

// useStatRespecPill 使用背包中的洗髓丹重置当前全部已分配属性点
func (e *Env[S]) useStatRespecPill(s S, instanceID int64) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	if s.InBattle() {
		s.SendFloatingNotice("战斗中无法使用洗髓丹")
		return
	}

	item, bagSlot, ok := s.Player().FindBagItem(instanceID)
	if !ok || item == nil || item.TemplateID != player.StatRespecPillTemplateID {
		s.SendFloatingNotice("未找到可用的洗髓丹")
		return
	}

	refunded, changed := s.Player().ResetAllocatedPoints()
	if !changed {
		s.SendFloatingNotice("当前尚未分配任何属性点，无需使用洗髓丹")
		return
	}

	var removedID int64
	var updatedItem *player.Item
	var updatedGrid int16
	s.Player().Bag.Lock()
	if cur := s.Player().Bag.Slots[bagSlot]; cur != nil && (cur.InstanceID == instanceID || int32(cur.InstanceID) == int32(instanceID)) {
		if cur.Count > 1 {
			cur.Count--
			updatedItem = cur
			updatedGrid = bagSlot - 1
			if updatedGrid < 0 {
				updatedGrid = 0
			}
		} else {
			delete(s.Player().Bag.Slots, bagSlot)
			removedID = cur.InstanceID
		}
	}
	s.Player().Bag.Unlock()

	if removedID > 0 {
		ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
		ackPkt.AddShort(3)
		ackPkt.AddInt(int32(removedID))
		_ = s.SendPacket(ackPkt)
	} else if updatedItem != nil {
		s.SendItemSync(updatedItem, 0, updatedGrid)
	}

	_ = s.SavePlayer()
	s.SendCharacterAttributesPanel()
	s.SyncVitals()
	notice := fmt.Sprintf("使用【洗髓丹】成功，已重置 %d 点已分配属性点！", refunded)
	s.SendFloatingNotice(notice)
	s.SendSystemNotice(notice)
}
