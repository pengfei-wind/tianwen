package app

import (
	"errors"
	"fmt"
	"log"
	"time"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/storage"
	"tw_wind/lib/ui"
	"tw_wind/lib/user"
)

// handleHeartbeat 处理客户端心跳保活；真实客户端仅携带单字节网络标记且不消费回包，不再原样回传以减少客户端收发并发冲突，测试探测使用的整型心跳仍原样回显
func (s *GameSession) handleHeartbeat(pkt *protocol.Packet) {
	if pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	if len(pkt.Elements) == 1 && pkt.Elements[0].Tag == protocol.TagByte {
		return
	}
	_ = s.SendPacket(pkt)
}

// handleSectDescription 返回门派介绍与推荐加点（OpCode 1602）
func (s *GameSession) handleSectDescription(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageRoleSelect {
		return
	}

	sectIDVal, ok := pkt.GetInteger(1)
	if !ok {
		if v, ok0 := pkt.GetInteger(0); ok0 {
			sectIDVal = v
		} else {
			return
		}
	}

	sectID := int(sectIDVal)
	desc := player.SectDescription(sectID)

	resp := protocol.NewPacket(protocol.OpSectDescription)
	resp.AddByte(1)
	resp.AddInt(int32(sectID))
	resp.AddString(desc)
	resp.AddInt(0)

	_ = s.SendPacket(resp)
}

// handleTicketAuth 校验登录服颁发的 Ticket
func (s *GameSession) handleTicketAuth(pkt *protocol.Packet) {
	s.mu.Lock()
	if s.stage != StageAuthWait {
		s.mu.Unlock()
		return
	}

	if inMaint, maintMsg := GetMaintenanceStatus(); inMaint {
		s.SendNotice(maintMsg)
		s.mu.Unlock()
		s.flushAndCloseConn()
		return
	}

	if len(pkt.Elements) < 2 {
		s.SendSystemNotice("登录凭据格式不完整。")
		s.mu.Unlock()
		return
	}

	var accountID int64
	if v, ok := pkt.GetInt(0); ok {
		accountID = int64(v)
	}
	ticket, ok := pkt.GetInt(1)
	if !ok || ticket <= 0 {
		s.SendSystemNotice("登录门票无效。")
		s.mu.Unlock()
		return
	}

	acc, verified := user.VerifyTicket(ticket)
	if !verified || acc == nil || (accountID > 0 && acc.AccountID != accountID) {
		s.SendSystemNotice("门票验证未通过或已过期，请重新登录。")
		s.mu.Unlock()
		// 在锁外排空响应并关闭连接，避免慢连接阻塞 s.mu
		s.flushAndCloseConn()
		return
	}

	s.accountID = acc.AccountID
	s.accountStatus = acc.Status
	s.vipLevel = player.ClampVipLevel(acc.VipLevel)
	s.username = acc.Username
	s.setStageLocked(StageRoleSelect)

	log.Printf("[auth] 账号 %s (ID:%d) 进入选角", s.username, s.accountID)
	s.sendCharacterList()
	s.mu.Unlock()
}

// sendCharacterList 下发账号角色列表（最多 3 个槽位）
func (s *GameSession) sendCharacterList() {
	store := GlobalStore
	if store == nil || s.accountID <= 0 {
		return
	}

	summaries, err := store.GetAccountCharacters(s.accountID)
	if err != nil {
		s.SendSystemNotice("获取角色列表失败，请稍后重试。")
		return
	}

	// 同账号存在多种族或性别角色时，选角界面会把当前焦点角色的骨骼串入带翅槽位导致切人变种族，列表下发暂屏蔽羽翼
	hasMixedListSprites := false
	var firstListSprite int32
	for i, sm := range summaries {
		sp := player.ResolveCharacterListSpriteID(sm.SpriteID)
		if i == 0 {
			firstListSprite = sp
		} else if sp != firstListSprite {
			hasMixedListSprites = true
			break
		}
	}

	resp := protocol.NewPacket(protocol.OpCharacterList)
	resp.AddByte(int8(len(summaries)))

	for _, sm := range summaries {
		listSpriteID := player.ResolveCharacterListSpriteID(sm.SpriteID)
		appearance := player.DefaultCharacterListAppearance(sm.SpriteID, sm.Gender)
		if rec, err := store.GetCharacter(sm.CharID); err == nil && rec != nil {
			if loaded, loadErr := NewPlayerFromRecord(rec); loadErr == nil && loaded != nil {
				appearance = player.ResolvePlayerCharacterListAppearance(loaded)
			}
		}
		if hasMixedListSprites {
			appearance.WingMainID = 0
			appearance.WingMirrorID = 0
			appearance.WingAccentID = 0
		}

		resp.AddInt(sm.CharID)
		resp.AddInt(int32(sm.Level))
		resp.AddInt(listSpriteID)
		resp.AddByte(sm.Gender)
		resp.AddShort(sm.SectID)
		resp.AddString(sm.Name)
		resp.AddByte(sm.SlotIndex)

		// 选角预览外观槽位顺序：{1,2,3,4,5,7,8,10,13,16,99,17,40,41} 及光环槽
		var helmetSlot, shoulderSlot, shoesSlot int32
		if appearance.Armor.IncludeFullLayers {
			helmetSlot = appearance.Armor.HelmetID
			shoulderSlot = appearance.Armor.ShoulderID
			shoesSlot = appearance.Armor.ShoesID
		}
		extraSlots := [15]int32{
			helmetSlot,
			shoulderSlot,
			appearance.Armor.ArmorID,
			appearance.Armor.BeltID,
			appearance.Armor.PantsID,
			appearance.Armor.CloakID,
			0,
			shoesSlot,
			appearance.WeaponImageID,
			appearance.WeaponEffectID,
			0,
			appearance.WingMainID,
			appearance.WingMirrorID,
			appearance.WingAccentID,
			0,
		}
		for _, val := range extraSlots {
			resp.AddInt(val)
		}
	}

	_ = s.SendPacket(resp)
}

// handleCreateCharacter 创建新角色（OpCode 1001）
func (s *GameSession) handleCreateCharacter(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	store := GlobalStore
	if s.stage != StageRoleSelect || store == nil {
		s.SendSystemNotice("请停留在选角页面进行创角。")
		return
	}
	if inMaint, maintMsg := GetMaintenanceStatus(); inMaint {
		s.SendNotice(maintMsg)
		return
	}

	name, ok := pkt.GetString(0)
	if !ok || name == "" {
		s.SendSystemNotice("角色名称不合规。")
		return
	}

	rawModel, _ := pkt.GetInteger(1)
	rawSect, _ := pkt.GetInteger(2)
	rawAvatar, _ := pkt.GetInteger(3)

	var (
		spriteID int32
		avatarID int32
		gender   int8
		sectID   int16 = int16(rawSect)
	)

	if rawSect <= 0 {
		sectID = 41 // 默认蜀山人族
	}

	// modelCode 1..8 按 Appearances 映射
	if rawModel >= 1 && rawModel <= 8 {
		appDef := Appearances[rawModel-1]
		spriteID = appDef.SpriteID
		avatarID = appDef.AvatarID
		gender = appDef.Gender
		// sectID 仅传门派编号 1..8 时补上个位种族码
		if sectID <= 8 {
			sectID = int16(sectID*10 + int16(appDef.Race))
		}
	} else if rawModel >= 100000 {
		// 传高位资源 ID（如 100411, 200422）
		spriteID = int32(rawModel)
		gender = int8(rawAvatar)
		if gender != 0 && gender != 1 {
			if spriteID >= 200000 {
				gender = 0
			} else {
				gender = 1
			}
		}
		avatarID = player.ResolveAvatarID(spriteID, gender)
	} else {
		// 默认蜀山人族剑侠
		spriteID = 100411
		avatarID = 11
		gender = 1
	}

	// 指定槽位有效则直接采用，否则取首个空闲槽位
	slotIndex := int8(-1)
	if len(pkt.Elements) >= 8 {
		if sVal, ok := pkt.GetInteger(7); ok && sVal >= 0 && sVal <= 2 {
			slotIndex = int8(sVal)
		}
	}

	existing, err := store.GetAccountCharacters(s.accountID)
	if err != nil {
		s.SendSystemNotice("查询槽位失败。")
		return
	}
	if len(existing) >= 3 {
		s.SendSystemNotice("当前账号角色槽位已满（最多容纳 3 个角色）。")
		return
	}

	if slotIndex < 0 {
		occupied := make(map[int8]bool)
		for _, ex := range existing {
			occupied[ex.SlotIndex] = true
		}
		for i := int8(0); i <= 2; i++ {
			if !occupied[i] {
				slotIndex = i
				break
			}
		}
	}

	p := NewPlayer(s.conn, s.accountID, slotIndex, 0, name, sectID, gender, spriteID)
	p.HairID = avatarID
	rec, err := p.ToRecord()
	if err != nil {
		s.SendSystemNotice("生成角色快照失败。")
		return
	}

	createdRec, err := store.CreateCharacter(s.accountID, slotIndex, rec)
	if err != nil {
		if errors.Is(err, storage.ErrDuplicateCharName) {
			s.SendSystemNotice("该角色名已被其他玩家占用。")
		} else {
			s.SendSystemNotice("角色创建失败，请稍后重试。")
		}
		return
	}

	p.CharID = createdRec.CharID
	s.SendSystemNotice(fmt.Sprintf("角色 %s 创建成功！", p.Name))
	s.sendCharacterList()
}

// handleSelectCharacter 处理选角进图或删角（OpCode 1081）
func (s *GameSession) handleSelectCharacter(pkt *protocol.Packet) {
	s.mu.Lock()

	store := GlobalStore
	if s.stage != StageRoleSelect || store == nil {
		s.mu.Unlock()
		return
	}
	if inMaint, maintMsg := GetMaintenanceStatus(); inMaint {
		s.SendNotice(maintMsg)
		s.mu.Unlock()
		s.flushAndCloseConn()
		return
	}

	charIDVal, ok := pkt.GetInteger(0)
	if !ok || charIDVal <= 0 {
		s.SendSystemNotice("所选角色编号无效。")
		s.mu.Unlock()
		return
	}
	charID := int32(charIDVal)

	// action == 1 为删除角色
	if len(pkt.Elements) >= 2 {
		if action, ok := pkt.GetInteger(1); ok && action == 1 {
			if err := store.DeleteCharacter(s.accountID, charID); err != nil {
				s.SendSystemNotice("删除角色失败。")
			} else {
				s.SendSystemNotice("角色删除成功。")
				s.sendCharacterList()
			}
			s.mu.Unlock()
			return
		}
	}

	// 顶号先同步落盘并关闭旧会话，避免新会话读到旧档案或被旧会话 Close 误删在线状态
	accountID := s.accountID
	s.mu.Unlock()
	OnlinePlayers.KickExistingSession(accountID, s)
	s.mu.Lock()
	if s.closed.Load() || s.stage != StageRoleSelect {
		s.mu.Unlock()
		return
	}

	rec, err := store.GetCharacter(charID)
	if err != nil || rec == nil || rec.AccountID != s.accountID {
		s.SendSystemNotice("角色不存在或不属于当前账号。")
		s.mu.Unlock()
		return
	}

	p, err := NewPlayerFromRecord(rec)
	if err != nil {
		s.SendSystemNotice("加载角色属性失败。")
		s.mu.Unlock()
		return
	}
	if p.NeedsPersistenceFlush() {
		if cleanedRec, recErr := p.ToRecord(); recErr == nil && cleanedRec != nil {
			if saveErr := store.SaveCharacter(cleanedRec); saveErr == nil {
				p.Revision = cleanedRec.Revision
				p.ClearPersistenceFlush()
			}
		}
	}

	vipLevel := player.ClampVipLevel(s.vipLevel)
	if acc, accErr := store.GetAccountByID(s.accountID); accErr == nil && acc != nil {
		vipLevel = player.ClampVipLevel(acc.VipLevel)
		s.vipLevel = vipLevel
	}
	p.VipLevel = vipLevel
	p.AccrueOfflineMinutes(time.Now())
	p.Username = s.username
	p.Conn = s.conn

	targetMapID := p.MapID
	if targetMapID <= 0 {
		targetMapID = tw_map.ChanganMapID
	}

	alreadyInTeam := GlobalTeamHub.InTeam(p.CharID)
	rejoiningTeam := false
	spawnedOnTeamMap := false
	if alreadyInTeam {
		teamID := GlobalTeamHub.TeamID(p.CharID)
		leaderID := GlobalTeamHub.Leader(p.CharID)
		if mapID, x, y, okSpawn := resolveTeamReconnectSpawn(teamID, leaderID); okSpawn {
			targetMapID = mapID
			p.MapID = mapID
			p.X = x
			p.Y = y
			spawnedOnTeamMap = true
		}
	} else if teamID, leaderID, canRejoin := GlobalTeamHub.PeekReconnectTarget(p.CharID, time.Now()); canRejoin {
		rejoiningTeam = true
		if mapID, x, y, okSpawn := resolveTeamReconnectSpawn(teamID, leaderID); okSpawn {
			targetMapID = mapID
			p.MapID = mapID
			p.X = x
			p.Y = y
			spawnedOnTeamMap = true
		}
	}

	if !spawnedOnTeamMap && tw_map.IsTowerMapID(targetMapID) {
		targetMapID = tw_map.ChanganMapID
		p.MapID = tw_map.ChanganMapID
		p.X = 24
		p.Y = 21
	}
	scene, ok := GlobalMaps.GetMap(targetMapID)
	if !ok {
		scene, _ = GlobalMaps.GetMap(tw_map.ChanganMapID)
	}

	s.setPlayerLocked(p)
	s.logCharID.Store(p.CharID)
	s.scene = scene
	s.sceneReady = false
	s.loginNoticeSent = false
	s.loginBulletinSent = false
	s.friendSynced = false
	s.deferredSceneReadySync = false
	s.pendingTeamReconnectSync = alreadyInTeam || rejoiningTeam
	if s.pendingTeamReconnectSync {
		s.reconnectLoadingUntil = time.Now().Add(getTeamReconnectLoadGrace())
	} else {
		s.reconnectLoadingUntil = time.Time{}
	}
	s.setStageLocked(StageInWorld)
	OnlinePlayers.RegisterSession(s.accountID, s, p)

	// 进图前清理历史装备强化等级并重算属性
	if p.ClearAllEquipmentEnhancements() {
		p.RecalculateStats()
		_ = s.SavePlayer()
	}

	// 存档坐标若落入阻挡或界外，自动移至最近可通行点并写回存档
	if scene != nil && (p.MapID != scene.MapID || scene.IsObstacle(p.X, p.Y)) {
		oldX, oldY := p.X, p.Y
		safeX, safeY := scene.FindNearestWalkable(p.X, p.Y)
		p.MapID = scene.MapID
		p.X = safeX
		p.Y = safeY
		_ = s.SavePlayer()
		log.Printf("[auth] 玩家 %s (ID:%d) 坐标 (%d,%d) 不可通行，校正至 (%d,%d)",
			p.Name, p.CharID, oldX, oldY, safeX, safeY)
	}

	log.Printf("[auth] 玩家 %s (ID:%d) 进入场景 %s (MapID:%d, %d,%d)",
		p.Name, p.CharID, scene.MapName, scene.MapID, p.X, p.Y)

	s.sendMapInfo(scene.MapID, scene.MapName)
	_ = s.SendPacket(ui.DynamicMenuPacket("0_0_社交关系@排行榜", ""))
	_ = s.SendPacket(ui.LineSyncPacket(0))
	s.ensureCharacterSkills()
	s.sendPlayerBaseData(p)
	s.sendCharacterSkillList()
	s.sendMapNPCs()
	s.sendPlayerEquips()
	s.syncShopBuybackOnce()
	s.sendPlayerAppearance()
	p.EnsureDefaultPet()
	s.sendPlayerPets()
	s.sendMovement(p.CharID, p.X, p.Y, scene.MapID)

	snap, hasSnap := s.snapshotFromPlayer()
	if hasSnap {
		GlobalSceneHub.RegisterOrUpdate(s, snap)
	}
	charIDForTeam := p.CharID
	charNameForTeam := p.Name
	s.mu.Unlock()

	if hasSnap {
		s.syncSceneEntryBroadcast(snap)
		rejoined := false
		if alreadyInTeam {
			rejoined = s.syncExistingTeamOnLogin(charIDForTeam)
		} else if rejoiningTeam {
			rejoined = s.tryReconnectTeam(charIDForTeam, charNameForTeam)
		}
		if !rejoined && (alreadyInTeam || rejoiningTeam) {
			s.mu.Lock()
			s.pendingTeamReconnectSync = false
			s.reconnectLoadingUntil = time.Time{}
			s.mu.Unlock()
		}
	} else if alreadyInTeam || rejoiningTeam {
		s.mu.Lock()
		s.pendingTeamReconnectSync = false
		s.reconnectLoadingUntil = time.Time{}
		s.mu.Unlock()
	}
}

// resolveTeamReconnectSpawn 按队长坐标、活跃妖塔实例、其他在线队友的顺序解析归队落点地图
func resolveTeamReconnectSpawn(teamID, leaderID int32) (int32, int16, int16, bool) {
	if leaderID > 0 {
		if leaderSnap, hasLeader := GlobalSceneHub.GetSnapshot(leaderID); hasLeader && leaderSnap.MapID > 0 {
			if _, okMap := GlobalMaps.GetMap(leaderSnap.MapID); okMap {
				return leaderSnap.MapID, leaderSnap.X, leaderSnap.Y, true
			}
		}
	}
	if teamID > 0 {
		if towerMapID := GlobalTowerHub.TeamActiveMapID(teamID); towerMapID > 0 {
			if _, okMap := GlobalMaps.GetMap(towerMapID); okMap {
				return towerMapID, tw_map.TowerSpawnX, tw_map.TowerSpawnY, true
			}
		}
		if sixiangMapID := GlobalSixiangHub.TeamActiveMapID(teamID); sixiangMapID > 0 {
			if _, okMap := GlobalMaps.GetMap(sixiangMapID); okMap {
				return sixiangMapID, tw_map.SixiangSpawnX, tw_map.SixiangSpawnY, true
			}
		}
	}
	if leaderID > 0 {
		for _, memberID := range GlobalTeamHub.Members(leaderID) {
			if memberID == leaderID {
				continue
			}
			if snap, has := GlobalSceneHub.GetSnapshot(memberID); has && snap.MapID > 0 {
				if _, okMap := GlobalMaps.GetMap(snap.MapID); okMap {
					return snap.MapID, snap.X, snap.Y, true
				}
			}
		}
	}
	return 0, 0, 0, false
}

// sendPlayerAppearance 下发羽翼、防具与武器外观图层（OpCode 1603）
func (s *GameSession) sendPlayerAppearance(extraClearClasses ...int8) {
	s.sendPlayerAppearanceWithFullReset(false, extraClearClasses...)
}

func (s *GameSession) sendPlayerAppearanceWithFullReset(forceFullArmor bool, extraClearClasses ...int8) {
	if s.player == nil {
		return
	}
	charID := s.player.CharID

	// 先发羽翼图层（未穿戴时下发恢复地面姿态包），再发防具与武器图层
	wingEquipped, wingMainID, wingMirrorID, wingAccentID := player.ResolvePlayerWingAppearance(s.player)
	_ = s.SendPacket(newPlayerWingAppearancePacket(charID, wingEquipped, wingMainID, wingMirrorID, wingAccentID))
	armorVisual := player.ResolvePlayerArmorAppearance(s.player)
	if forceFullArmor {
		armorVisual.IncludeFullLayers = true
	}
	_ = s.SendPacket(newPlayerArmorAppearancePacket(charID, armorVisual, wingEquipped))

	weaponClass, weaponImageID, weaponEffectID := player.ResolvePlayerWeaponAppearance(s.player)
	for _, pkt := range buildPlayerWeaponAppearancePackets(charID, s.player.SpriteID, weaponClass, weaponImageID, weaponEffectID, wingEquipped, extraClearClasses...) {
		_ = s.SendPacket(pkt)
	}
}

// sendPlayerBaseData 下发角色基础信息与进图底包（OpCode 1006 SubCmd 2）
func (s *GameSession) sendPlayerBaseData(p *Player) {
	resp := protocol.NewPacket(protocol.OpPlayerBaseData)
	resp.AddByte(2) // SubCmd = 2
	resp.AddShort(ResolvePlayerAvatarID(p.SpriteID, p.RaceCode, p.Gender))
	resp.AddInt(p.CharID)
	resp.AddInt(p.SpriteID)
	resp.AddString(p.Name)
	resp.AddByte(p.Level)
	resp.AddByte(p.SectCode)
	resp.AddInt(0)
	resp.AddShort(p.SectID)
	resp.AddShort(p.BagExpandCode())
	resp.AddInt(p.HP)
	resp.AddInt(p.TotalStats.MaxHP)
	resp.AddInt(p.MP)
	resp.AddInt(p.TotalStats.MaxMP)
	resp.AddShort(p.SP)
	resp.AddInt(clampNonNegativeInt64ToInt32(p.Wealth.SilverCoins))
	resp.AddInt(clampNonNegativeInt64ToInt32(p.Wealth.StorageSilver))
	resp.AddInt(clampNonNegativeInt64ToInt32(int64(p.Wealth.ImmortalCrystals)))
	resp.AddInt(0)
	resp.AddInt(0)
	resp.AddString(p.Title)
	resp.AddByte(1)
	resp.AddByte(p.PK.Mode)

	for i := 23; i <= 25; i++ {
		resp.AddInt(0)
	}
	resp.AddByte(p.RealmBadge)
	selfStatusFlags := socialEnv.SelfStatusFlags(p.CharID)
	for i := 27; i <= 34; i++ {
		if i == 33 {
			resp.AddInt(selfStatusFlags)
		} else {
			resp.AddInt(0)
		}
	}

	resp.AddShort(p.X)
	resp.AddShort(p.Y)
	resp.AddInt(0)
	resp.AddInt(0)
	resp.AddByte(p.RealmBadge)
	resp.AddInt(clampNonNegativeInt64ToInt32(p.Wealth.ReserveCoins))
	resp.AddByte(0)
	resp.AddString("")
	resp.AddShort(125)
	resp.AddByte(0)
	resp.AddInt(int32(p.StorageExpandCount))
	resp.AddByte(0)
	resp.AddByte(1)

	for i := 48; i <= 55; i++ {
		resp.AddInt(0)
	}

	_ = s.SendPacket(resp)
	s.hasSyncedRealmBadge = true
	s.lastSyncedRealmBadge = p.RealmBadge
}
