package app

import (
	"fmt"
	"log"
	"time"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

// newMapNPCDataPacket 构造场景 NPC 下发封包（OpCode 2030）
func newMapNPCDataPacket(n tw_map.MapNPC) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpNPCData)
	pkt.AddInt(n.ID)
	pkt.AddShort(n.X)
	pkt.AddShort(n.Y)
	pkt.AddInt(n.ModelID)
	pkt.AddShort(n.InteractionType)
	pkt.AddShort(n.WeaponClass)
	pkt.AddString(n.Name)
	pkt.AddInt(n.WanderRadius)
	pkt.AddInt(0)
	pkt.AddInt(0)
	pkt.AddByte(0)
	pkt.AddInt(0)
	pkt.AddInt(0)
	pkt.AddShort(4)
	pkt.AddByte(int8(len(n.Parts)))
	for _, part := range n.Parts {
		pkt.AddByte(part.Slot)
		pkt.AddInt(part.ImageID)
	}
	return pkt
}

// sendMapNPCs 下发当前地图的常驻 NPC（OpCode 2030）
func (s *GameSession) sendMapNPCs() {
	if s.scene == nil {
		return
	}
	for _, npc := range s.scene.SnapshotNPCs() {
		_ = s.SendPacket(newMapNPCDataPacket(npc))
	}
}

// sendMapInfo 下发地图编号与名称（OpCode 1110）
func (s *GameSession) sendMapInfo(mapID int32, mapName string) {
	pkt := protocol.NewPacket(protocol.OpMapInfo)
	pkt.AddInt(mapID)
	pkt.AddInt(0)
	pkt.AddInt(mapID)
	pkt.AddString(mapName)
	_ = s.SendPacket(pkt)
}

// sendMovement 下发坐标同步包（OpCode 1005）
func (s *GameSession) sendMovement(charID int32, x, y int16, mapID int32) {
	moveResp := protocol.NewPacket(protocol.OpMovement)
	moveResp.AddInt(charID)
	moveResp.AddByte(0)
	moveResp.AddByte(0)
	moveResp.AddShort(x)
	moveResp.AddShort(y)
	moveResp.AddInt(mapID)
	_ = s.SendPacket(moveResp)
}

// handleMovement 处理角色移动、碰撞与传送阵触发
func (s *GameSession) handleMovement(pkt *protocol.Packet) {
	var (
		charID          int32
		mapID           int32
		oldX, oldY      int16
		targetX         int16
		targetY         int16
		moved           bool
		selfSnap        scenePlayerSnapshot
		hasSelfSnap     bool
		portalHit       bool
		portalMapID     int32
		portalX         int16
		portalY         int16
		towerAdvanceHit bool
	)

	s.mu.Lock()
	if s.stage != StageInWorld || s.player == nil || s.scene == nil || s.InBattle() || s.IsSpectatingLocked() || len(pkt.Elements) < 5 {
		s.mu.Unlock()
		return
	}

	var okX, okY bool
	targetX, okX = pkt.GetShort(3)
	targetY, okY = pkt.GetShort(4)
	if !okX || !okY || s.scene.IsObstacle(targetX, targetY) {
		s.mu.Unlock()
		return
	}

	charID = s.player.CharID
	mapID = s.scene.MapID
	oldX, oldY = s.player.X, s.player.Y
	s.reconnectLoadingUntil = time.Time{}
	s.player.X = targetX
	s.player.Y = targetY

	if portal, ok := s.scene.GetPortal(targetX, targetY); ok {
		if tw_map.IsTowerMapID(mapID) {
			towerAdvanceHit = true
		} else {
			log.Printf("[world] 玩家 %s 触发传送阵 [%s] -> Map %d (%d,%d)",
				s.player.Name, portal.PortalName, portal.TargetMapID, portal.TargetX, portal.TargetY)
			if s.switchMap(portal.TargetMapID, portal.TargetX, portal.TargetY) {
				portalHit = true
				portalMapID = portal.TargetMapID
				portalX = portal.TargetX
				portalY = portal.TargetY
			}
		}
	} else {
		s.sendMovement(charID, targetX, targetY, mapID)
		GlobalSceneHub.UpdatePosition(charID, mapID, targetX, targetY)
		selfSnap, hasSelfSnap = s.snapshotFromPlayer()
		moved = true
	}
	s.mu.Unlock()

	if towerAdvanceHit {
		if GlobalSixiangHub.HasInstance(mapID) {
			GlobalSixiangHub.ExitToChangan(s, mapID)
		} else {
			GlobalTowerHub.AdvanceTowerFloor(s, mapID)
		}
		return
	}
	if portalHit {
		s.leadTeamThroughPortal(charID, portalMapID, portalX, portalY)
		return
	}
	if moved {
		s.broadcastSceneMovementWithSnapshot(mapID, charID, oldX, oldY, targetX, targetY, selfSnap, hasSelfSnap)
		s.leadTeamFollow(charID, mapID, oldX, oldY, targetX, targetY)
		if _, isTower := GlobalTowerHub.GetInstance(mapID); isTower {
			GlobalTowerHub.CheckWanderingAggro(s, mapID, targetX, targetY)
		}
	}
}

// switchMap 切换角色所在地图
func (s *GameSession) switchMap(targetMapID int32, targetX, targetY int16) bool {
	newScene, ok := GlobalMaps.GetMap(targetMapID)
	if !ok {
		s.SendSystemNotice("目标场景未开放。")
		return false
	}

	if newScene.IsObstacle(targetX, targetY) {
		targetX, targetY = newScene.FindNearestWalkable(targetX, targetY)
	}
	oldMapID := s.player.MapID
	s.sceneReady = false
	s.deferredSceneReadySync = false
	s.suppressNextBattleMapReload = false
	if s.pendingTeamReconnectSync {
		s.reconnectLoadingUntil = time.Now().Add(getTeamReconnectLoadGrace())
	} else {
		s.reconnectLoadingUntil = time.Time{}
	}
	s.player.MapID = targetMapID
	s.player.X = targetX
	s.player.Y = targetY
	s.scene = newScene

	if snap, ok := s.snapshotFromPlayer(); ok {
		oldRecipients := GlobalSceneHub.SwitchMap(s, oldMapID, snap)
		broadcastPlayerLeaveToSessions(oldRecipients, snap.CharID, oldMapID)
	}

	s.sendMapInfo(newScene.MapID, newScene.MapName)
	s.sendMovement(s.player.CharID, targetX, targetY, targetMapID)
	s.sendCameraAnchor(130)
	s.sendPlayerBaseData(s.player)
	s.sendCharacterSkillList()
	s.sendMapNPCs()
	s.sendPlayerEquips()
	s.sendPlayerAppearance()
	s.sendPlayerPets()
	s.sendMovement(s.player.CharID, targetX, targetY, targetMapID)
	s.sendTowerWanderingMobs()
	s.registerAndSyncSceneEntry()
	return true
}

// handleCameraAnchor 处理镜头定位、地图加载完成通知与传送阵请求（OpCode 1010）
func (s *GameSession) handleCameraAnchor(pkt *protocol.Packet) {
	s.mu.Lock()

	if s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}

	subCmd := int16(137)
	if len(pkt.Elements) >= 7 {
		if sc, ok := pkt.GetInteger(6); ok {
			subCmd = int16(sc)
		}
	}

	if subCmd == 105 {
		s.reconnectLoadingUntil = time.Time{}
		if s.InBattle() || s.IsSpectatingLocked() {
			s.sceneReady = true
			s.pendingTeamReconnectSync = false
			s.deferredSceneReadySync = true
			s.mu.Unlock()
			return
		}
		if s.sceneReady {
			s.mu.Unlock()
			return
		}
		s.sceneReady = true
		log.Printf("[world] 玩家 %s (ID:%d) 地图加载完成 (SubCmd 105)",
			s.player.Name, s.player.CharID)
		s.sendMapPortals()
		s.sendMapNPCs()
		s.sendTowerWanderingMobs()
		mapID := s.player.MapID
		if s.scene != nil {
			mapID = s.scene.MapID
		}
		s.sendMovement(s.player.CharID, s.player.X, s.player.Y, mapID)
		s.sendPlayerEquips()
		s.sendPlayerAppearance()
		s.sendCharacterAttributesPanel()
		s.sendCharacterSkillList()
		s.sendWorldShortcuts()
		s.sendBattleShortcuts()
		s.syncExistingScenePlayersToSelf()
		if !s.loginNoticeSent {
			s.SendSystemNotice("恭迎仙友降临天问修真仙境！世间万安！")
		}
		s.notifyUnreadMailsOnLogin()
		shouldSyncFriends := !s.friendSynced
		if shouldSyncFriends {
			s.friendSynced = true
			s.syncFriendsAndBlacklistOnLogin()
		}
		charID := s.player.CharID
		playerName := s.player.Name
		shouldBroadcastLogin := !s.loginNoticeSent
		if shouldBroadcastLogin {
			s.loginNoticeSent = true
		}
		shouldResyncTeam := s.pendingTeamReconnectSync
		if shouldResyncTeam {
			s.pendingTeamReconnectSync = false
		}
		s.mu.Unlock()
		if shouldResyncTeam {
			s.resyncTeamState(charID)
		} else if GlobalTeamHub.InTeam(charID) {
			s.syncSelfTeamStatusFlags(charID)
		}
		if shouldSyncFriends && playerName != "" {
			notifyFriendsOnlineStatus(charID, playerName, true)
		}
		if shouldBroadcastLogin {
			s.sendActiveSetActivationNotice()
		}
		if shouldBroadcastLogin && playerName != "" {
			rank := LookupPlayerPowerRank(charID)
			broadcastGeneralSystemNotice(FormatLoginBroadcastMessage(playerName, rank), s)
		}
		if shouldBroadcastLogin {
			s.deliverLoginAutoAnnouncement()
		}
		return
	}

	if subCmd == 130 && len(pkt.Elements) >= 6 {
		if s.scene != nil && tw_map.IsTowerMapID(s.scene.MapID) {
			curMapID := s.scene.MapID
			s.mu.Unlock()
			if GlobalSixiangHub.HasInstance(curMapID) {
				GlobalSixiangHub.ExitToChangan(s, curMapID)
			} else {
				GlobalTowerHub.AdvanceTowerFloor(s, curMapID)
			}
			return
		}
		targetMapID := int32(0)
		if v, ok := pkt.GetInteger(5); ok {
			targetMapID = int32(v)
		}
		if s.scene != nil && s.scene.MapID == targetMapID {
			s.mu.Unlock()
			return
		}
		targetX, targetY := int16(41), int16(40)
		foundPortal := false
		if s.scene != nil {
			for _, p := range s.scene.Portals {
				if p.TargetMapID == targetMapID {
					targetX, targetY = p.TargetX, p.TargetY
					foundPortal = true
					break
				}
			}
		}
		if !foundPortal {
			if newScene, ok := GlobalMaps.GetMap(targetMapID); ok {
				targetX, targetY = newScene.DefaultSpawnX, newScene.DefaultSpawnY
			} else if targetMapID == 3 {
				targetX, targetY = 12, 12
			} else if targetMapID == 4 {
				targetX, targetY = 8, 8
			}
		}
		log.Printf("[world] 玩家 %s 传送 (SubCmd 130) -> Map %d", s.player.Name, targetMapID)
		charID := s.player.CharID
		switched := s.switchMap(targetMapID, targetX, targetY)
		s.mu.Unlock()
		if switched {
			s.leadTeamThroughPortal(charID, targetMapID, targetX, targetY)
		}
		return
	}

	if subCmd == 137 {
		s.mu.Unlock()
		return
	}

	s.sendCameraAnchor(subCmd)
	s.mu.Unlock()
}

// sendCameraAnchor 同步镜头锚点以解除客户端黑屏与操作锁定（OpCode 1010）
func (s *GameSession) sendCameraAnchor(subCmd int16) {
	if s.player == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpCameraAnchor)
	pkt.AddInt(0)
	pkt.AddInt(s.player.CharID)
	pkt.AddShort(s.player.X)
	pkt.AddShort(s.player.Y)
	pkt.AddShort(0)
	pkt.AddInt(0)
	pkt.AddShort(subCmd)
	_ = s.SendPacket(pkt)
}

// handleSceneResource 下发场景地图图元、碰撞与瓦片资源（OpCode 1617 / 1407）
func (s *GameSession) handleSceneResource(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	subCmd, hasSubCmd := pkt.GetInteger(0)
	if s.InBattle() || s.IsSpectatingLocked() {
		if hasSubCmd && subCmd == 5 {
			s.suppressNextBattleMapReload = false
		} else {
			s.deferredSceneReadySync = true
		}
		return
	}
	if hasSubCmd && subCmd == 5 && s.suppressNextBattleMapReload {
		s.suppressNextBattleMapReload = false
		return
	}

	scene := s.scene
	if scene == nil {
		scene, _ = GlobalMaps.GetMap(tw_map.ChanganMapID)
		s.scene = scene
	}

	log.Printf("[world] 下发场景资源: %s (MapID:%d) -> %s (ID:%d)",
		scene.MapName, scene.MapID, s.player.Name, s.player.CharID)

	resp1617 := protocol.NewPacket(protocol.OpSceneResource)
	resp1617.AddShort(1)
	resp1617.AddInt(0)
	resp1617.AddString(scene.FormatToProtocol1617String())
	_ = s.SendPacket(resp1617)

	zipC, zipG := tw_map.GenerateSyntheticMapAssets(scene)
	resp1407C := protocol.NewPacket(protocol.OpMapAssets).AddByte(12).AddByte(0).AddBytes(zipC)
	_ = s.SendPacket(resp1407C)

	resp1407G := protocol.NewPacket(protocol.OpMapAssets).AddByte(16).AddByte(0).AddBytes(zipG)
	_ = s.SendPacket(resp1407G)

	s.sendMapPortals()
	s.sendCameraAnchor(137)
	// 妖塔切层后客户端未必再次上报 SubCmd 105，在镜头锚定后再补发一次 NPC、巡逻鬼火与坐标，避免新层缺少妖王
	if tw_map.IsTowerMapID(scene.MapID) {
		s.sendMapNPCs()
		s.sendTowerWanderingMobs()
		s.sendMovement(s.player.CharID, s.player.X, s.player.Y, scene.MapID)
	}
}

// sendMapPortals 下发当前地图已开放的传送阵坐标（OpCode 1126 SubCmd 0）
func (s *GameSession) sendMapPortals() {
	if s.scene == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpMapPortals)
	pkt.AddByte(0)
	isTower := tw_map.IsTowerMapID(s.scene.MapID)
	var active []tw_map.PortalZone
	for _, p := range s.scene.Portals {
		if isTower {
			active = append(active, p)
			continue
		}
		if _, exists := GlobalMaps.GetMap(p.TargetMapID); exists {
			active = append(active, p)
		}
	}
	pkt.AddByte(int8(len(active)))
	for _, p := range active {
		pkt.AddByte(int8(p.TargetMapID))
		pkt.AddShort(p.SourceX)
		pkt.AddShort(p.SourceY)
		pkt.AddShort(0)
	}
	_ = s.SendPacket(pkt)
}

// handleAnnouncementQuery 处理公告查询与聊天频道开关上报（OpCode 1528）
func (s *GameSession) handleAnnouncementQuery(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if channel, enabled, ok := parseChatChannelToggle(pkt); ok {
		s.setChatChannelMuted(channel, enabled)
		if channel == chatChannelWorld && s.player != nil {
			s.player.Config.ReceiveWorldChat = enabled
		}
		return
	}

	if len(pkt.Elements) == 3 {
		if subCmd, ok := pkt.GetInteger(0); ok && subCmd == 1 {
			return
		}
	}

	resp1 := protocol.NewPacket(protocol.OpAnnouncementResp)
	resp1.AddByte(2)
	resp1.AddString("恭迎天问仙友降临仙境！世间万安！")
	_ = s.SendPacket(resp1)

	resp2 := protocol.NewPacket(protocol.OpAnnouncementResp)
	resp2.AddByte(3)
	_ = s.SendPacket(resp2)
}

// parseStatAllocationPacket 解析 7 字段或 6 字段加点请求
func parseStatAllocationPacket(pkt *protocol.Packet, currentCharID int32) (spec int8, str, def, vit, intel, agi int16, ok bool) {
	if pkt == nil {
		return 0, 0, 0, 0, 0, 0, false
	}
	if len(pkt.Elements) == 7 {
		charID, ok1 := pkt.GetInteger(0)
		if !ok1 || int32(charID) != currentCharID {
			return 0, 0, 0, 0, 0, 0, false
		}
		specCode, ok2 := pkt.GetInteger(1)
		if !ok2 {
			return 0, 0, 0, 0, 0, 0, false
		}
		switch specCode {
		case 1:
			spec = 0
		case 3:
			spec = 1
		case 0:
			spec = 0
		default:
			return 0, 0, 0, 0, 0, 0, false
		}
		vals := make([]int16, 5)
		for i := 0; i < 5; i++ {
			v, ok := pkt.GetInteger(i + 2)
			if !ok || v < 0 || v > 32767 {
				return 0, 0, 0, 0, 0, 0, false
			}
			vals[i] = int16(v)
		}
		return spec, vals[0], vals[1], vals[2], vals[3], vals[4], true
	} else if len(pkt.Elements) == 6 {
		specVal, ok := pkt.GetInteger(0)
		if !ok || (specVal != 0 && specVal != 1) {
			return 0, 0, 0, 0, 0, 0, false
		}
		spec = int8(specVal)
		vals := make([]int16, 5)
		for i := 0; i < 5; i++ {
			v, ok := pkt.GetInteger(i + 1)
			if !ok || v < 0 || v > 32767 {
				return 0, 0, 0, 0, 0, 0, false
			}
			vals[i] = int16(v)
		}
		return spec, vals[0], vals[1], vals[2], vals[3], vals[4], true
	}
	return 0, 0, 0, 0, 0, 0, false
}

// handleAllocatePoints 处理潜能点分配（OpCode 1128）
func (s *GameSession) handleAllocatePoints(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	spec, str, def, vit, intel, agi, ok := parseStatAllocationPacket(pkt, s.player.CharID)
	if !ok {
		s.SendSystemNotice("加点数据格式无效。")
		s.sendCharacterAttributesPanel()
		return
	}

	if err := s.player.AllocatePoints(spec, str, def, vit, intel, agi); err != nil {
		s.SendSystemNotice(err.Error())
		s.sendCharacterAttributesPanel()
		return
	}

	_ = s.SavePlayer()

	s.SendSystemNotice("属性加点成功！")
	s.sendCharacterAttributesPanel()
	s.SyncVitals()
}

type levelUpSnapshot struct {
	maxHP   int32
	physAtk int32
	physDef int32
	magAtk  int32
	magDef  int32
	speed   int32
}

func captureLevelUpSnapshot(p *Player) levelUpSnapshot {
	if p == nil {
		return levelUpSnapshot{}
	}
	return levelUpSnapshot{
		maxHP:   p.TotalStats.MaxHP,
		physAtk: p.TotalStats.PhysAtk,
		physDef: p.TotalStats.PhysDef,
		magAtk:  p.TotalStats.MagAtk,
		magDef:  p.TotalStats.MagDef,
		speed:   int32(p.TotalStats.Speed),
	}
}

func levelUpDelta(after, before int32) int16 {
	d := after - before
	if d < 0 {
		return 0
	}
	if d > 32767 {
		return 32767
	}
	return int16(d)
}

func newCharacterLevelUpResultPacket(charID int32, before, after levelUpSnapshot) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpManualLevelUp)
	pkt.AddInt(charID)
	pkt.AddShort(0)
	pkt.AddShort(0)
	pkt.AddShort(levelUpDelta(after.maxHP, before.maxHP))
	pkt.AddShort(0)
	pkt.AddShort(levelUpDelta(after.physAtk, before.physAtk))
	pkt.AddShort(levelUpDelta(after.physDef, before.physDef))
	pkt.AddShort(levelUpDelta(after.speed, before.speed))
	pkt.AddShort(0)
	pkt.AddShort(0)
	pkt.AddShort(levelUpDelta(after.magAtk, before.magAtk))
	pkt.AddShort(levelUpDelta(after.magDef, before.magDef))
	return pkt
}

// handleManualLevelUp 处理玩家手动升级（OpCode 1129）
func (s *GameSession) handleManualLevelUp(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	p := s.player
	if p.Level >= 120 {
		s.SendSystemNotice("角色已达到最高等级上限（120级），无法继续升级。")
		s.sendCharacterAttributesPanel()
		return
	}

	reqExp := ExperienceRequiredForLevel(int(p.Level))
	if p.Exp < reqExp {
		shortage := reqExp - p.Exp
		s.SendSystemNotice(fmt.Sprintf("修为经验不足，升到 %d 级还差 %d 点。当前经验 %d/%d", p.Level+1, shortage, p.Exp, reqExp))
		s.sendCharacterAttributesPanel()
		return
	}

	p.Exp -= reqExp
	before := captureLevelUpSnapshot(p)
	p.LevelUp()
	after := captureLevelUpSnapshot(p)

	_ = s.SavePlayer()

	_ = s.SendPacket(newCharacterLevelUpResultPacket(p.CharID, before, after))
	s.sendCharacterAttributesPanel()
	s.SyncVitals()
	s.SendSystemNotice(fmt.Sprintf("恭喜升级！当前等级: %d 级，获得 5 点自由属性点！", p.Level))
}

// sendCharacterAttributesPanel 下发属性面板数值与文本表单（OpCode 1006 SubCmd 1 / OpCode 2500）
func (s *GameSession) sendCharacterAttributesPanel() {
	if s.player == nil {
		return
	}
	p := s.player
	p.RecalculateStats()
	powerTotal := int32(ComputePlayerPowerBreakdown(p).GrandTotal)

	if !s.hasSyncedRealmBadge || s.lastSyncedRealmBadge != p.RealmBadge {
		_ = s.SendPacket(newRealmBadgeUpdatePacket(p.CharID, p.RealmBadge))
		s.hasSyncedRealmBadge = true
		s.lastSyncedRealmBadge = p.RealmBadge
		s.syncSceneRealmBadge()
	}

	specUnlocked := int8(0)
	if p.Build.SpecUnlocked {
		specUnlocked = 1
	}

	attrResp := protocol.NewPacket(protocol.OpPlayerBaseData)
	attrResp.AddByte(1) // 属性面板子指令 1
	attrResp.AddInt(p.CharID)
	attrResp.AddByte(p.Level)
	attrResp.AddShort(p.Build.BuildOne.Strength)
	attrResp.AddShort(p.Build.BuildOne.Defense)
	attrResp.AddShort(p.Build.BuildOne.Vitality)
	attrResp.AddShort(p.Build.BuildOne.Intellect)
	attrResp.AddShort(p.Build.BuildOne.Agility)
	attrResp.AddShort(p.Build.BuildOne.UnassignedPoints)
	attrResp.AddShort(p.Build.EquipmentBonus.Strength)
	attrResp.AddShort(p.Build.EquipmentBonus.Defense)
	attrResp.AddShort(p.Build.EquipmentBonus.Vitality)
	attrResp.AddShort(p.Build.EquipmentBonus.Intellect)
	attrResp.AddShort(p.Build.EquipmentBonus.Agility)
	attrResp.AddInt(powerTotal)
	attrResp.AddShort(p.Build.BuildTwo.Strength)
	attrResp.AddShort(p.Build.BuildTwo.Defense)
	attrResp.AddShort(p.Build.BuildTwo.Vitality)
	attrResp.AddShort(p.Build.BuildTwo.Intellect)
	attrResp.AddShort(p.Build.BuildTwo.Agility)
	attrResp.AddShort(p.Build.BuildTwo.UnassignedPoints)
	attrResp.AddByte(p.Build.ActiveSpec)
	attrResp.AddByte(specUnlocked)
	attrResp.AddInt(0)
	attrResp.AddInt(0)
	attrResp.AddInt(0)
	_ = s.SendPacket(attrResp)

	headerText := fmt.Sprintf("0　　%s@%d@10_@0%s_@0%s", p.Name, p.CharID, p.RaceName(), p.SectName())
	tabStrings := p.FormatAttributeTabStrings()

	uiResp := protocol.NewPacket(protocol.OpUITextInjector)
	uiResp.AddByte(0)
	uiResp.AddInt(8021) // 顶部姓名、种族与门派展示表单
	uiResp.AddShort(1)
	uiResp.AddString(headerText)
	uiResp.AddInt(8005) // 右侧四大属性页签纯文本展示区
	uiResp.AddShort(int16(len(tabStrings)))
	for _, tabStr := range tabStrings {
		uiResp.AddString(tabStr)
	}
	uiResp.AddInt(8028) // 剩余点数右侧潜能红字提示
	uiResp.AddShort(1)
	uiResp.AddString(fmt.Sprintf("2(潜能：%d)", p.PotentialPoints))
	uiResp.AddInt(8021)
	uiResp.AddShort(1)
	uiResp.AddString(headerText)
	_ = s.SendPacket(uiResp)
}

const (
	playerBaseSubCmdSpecSwitch    int8 = 36
	playerBaseSubCmdFriendSetting int8 = 38
)

// handlePlayerBaseDataQuery 处理属性面板查询、双属性方案切换与交友设置（OpCode 1006）
func (s *GameSession) handlePlayerBaseDataQuery(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	subCmd := int8(-1)
	if len(pkt.Elements) >= 1 {
		if b, ok := pkt.GetByte(0); ok {
			subCmd = b
		} else if val, ok := pkt.GetInteger(0); ok {
			subCmd = int8(val)
		}
	}

	if subCmd == playerBaseSubCmdSpecSwitch {
		s.handleStatSpecSwitch(pkt)
		return
	}
	if subCmd == playerBaseSubCmdFriendSetting {
		s.player.Lock()
		s.player.Social.RejectFriendAdd = !s.player.Social.RejectFriendAdd
		rejected := s.player.Social.RejectFriendAdd
		s.player.Unlock()
		_ = s.SavePlayer()
		if rejected {
			s.sendFriendNotice("已开启拒绝添加好友")
		} else {
			s.sendFriendNotice("已允许其他玩家添加您为好友")
		}
		return
	}

	if subCmd == 1 || subCmd == 0 || len(pkt.Elements) == 0 {
		s.sendCharacterAttributesPanel()
		return
	}

	// 这里只能刷新面板，不能下发 sendPlayerBaseData (1006 SubCmd 2)，否则客户端会误判为切图并重发 1617 导致黑屏重载
	s.player.RecalculateStats()
	s.sendCharacterAttributesPanel()
}

// handleStatSpecSwitch 处理 Form 332 第二套属性方案开启与切换请求（OpCode 1006 SubCmd 36）
func (s *GameSession) handleStatSpecSwitch(pkt *protocol.Packet) {
	if s.InBattle() {
		msg := "战斗中无法开启或切换属性方案！"
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		s.sendCharacterAttributesPanel()
		return
	}

	targetSpec := int8(0)
	if len(pkt.Elements) >= 2 {
		if b, ok := pkt.GetByte(1); ok {
			targetSpec = b
		} else if val, ok := pkt.GetInteger(1); ok {
			targetSpec = int8(val)
		}
	}

	if !s.player.Build.SpecUnlocked {
		if targetSpec != 0 {
			s.SendFloatingNotice("第二套属性方案尚未开启，请先点击开启。")
			s.sendCharacterAttributesPanel()
			return
		}
		pts, err := s.player.UnlockSecondBuild()
		if err != nil {
			s.SendFloatingNotice(err.Error())
			s.sendCharacterAttributesPanel()
			return
		}
		_ = s.SavePlayer()
		s.sendCharacterAttributesPanel()
		msg := fmt.Sprintf("第二套属性方案已开启，获得 %d 点可分配潜能点！", pts)
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return
	}

	if targetSpec != 0 && targetSpec != 1 {
		s.SendFloatingNotice("无效的属性方案编号。")
		s.sendCharacterAttributesPanel()
		return
	}

	changed, err := s.player.SwitchActiveSpec(targetSpec)
	if err != nil {
		s.SendFloatingNotice(err.Error())
		s.sendCharacterAttributesPanel()
		return
	}
	if !changed {
		s.sendCharacterAttributesPanel()
		s.SendFloatingNotice("当前属性方案已经生效。")
		return
	}

	_ = s.SavePlayer()
	s.sendCharacterAttributesPanel()
	s.SyncVitals()
	msg := "已切换至第一套属性方案！"
	if targetSpec == 1 {
		msg = "已切换至第二套属性方案！"
	}
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)
}

// handleNPCInteract 处理点击 NPC 交互（OpCode 2405）
func (s *GameSession) handleNPCInteract(pkt *protocol.Packet) {
	s.mu.Lock()

	if s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}

	subCmd := int8(1)
	if sc, ok := pkt.GetInteger(0); ok {
		subCmd = int8(sc)
	}

	npcIDVal, ok := pkt.GetInteger(1)
	if !ok {
		s.mu.Unlock()
		return
	}
	npcID := int32(npcIDVal)
	s.chefuUI.reset()
	s.towerUI.Reset()
	s.sixiangUI.Reset()

	if s.scene != nil && tw_map.IsTowerMapID(s.scene.MapID) {
		curMapID := s.scene.MapID
		if s.handleSixiangNPCInteract(curMapID, npcID) {
			s.mu.Unlock()
			return
		}
		handled, triggerMobID := s.handleTowerNPCInteract(curMapID, npcID)
		if handled {
			s.mu.Unlock()
			if triggerMobID > 0 {
				GlobalTowerHub.TriggerEntityBattle(s, curMapID, triggerMobID)
			}
			return
		}
	}

	if def, found := npc.GetNPC(npcID); found && def.Category == npc.CategoryBattle && GlobalTeamHub.IsFollowingMember(s.player.CharID) {
		receipt := protocol.NewPacket(protocol.OpNPCInteract)
		receipt.AddByte(3)
		_ = s.SendPacket(receipt)
		s.SendNotice("组队状态下只有队长才能打怪。")
		s.mu.Unlock()
		return
	}

	if err := npc.DispatchClick(s, npcID, subCmd); err != nil {
		log.Printf("[npc] 玩家 %s 点击 NPC %d 失败: %v", s.player.Name, npcID, err)
	}
	s.mu.Unlock()
}

// handleNPCDialog 处理弹窗二次确认（OpCode 1176 SubCmd 4）
func (s *GameSession) handleNPCDialog(pkt *protocol.Packet) {
	s.mu.Lock()

	if s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}

	if len(pkt.Elements) < 2 {
		s.mu.Unlock()
		return
	}

	npcIDVal, ok := pkt.GetInteger(1)
	if !ok {
		s.mu.Unlock()
		return
	}
	npcID := int32(npcIDVal)

	if npcID == ui.MohunHuntConfirmDialogID {
		s.handleMohunHuntCrystalConfirm()
		s.mu.Unlock()
		return
	}
	if npcID == ShopSilverConfirmDialogID {
		s.handleShopSilverConfirm()
		s.mu.Unlock()
		return
	}
	if npcID == ui.MailSendConfirmDialogID {
		s.handleMailSendConfirmDialog()
		s.mu.Unlock()
		return
	}
	if npcID == ui.SkillSilverConfirmDialogID {
		s.handleSkillSilverConfirmDialog()
		s.mu.Unlock()
		return
	}

	// 试炼开战确认需在无锁状态下进入战斗流程，避免组队开战跨会话加锁产生死锁
	if def, found := npc.GetNPC(npcID); found && def.Category == npc.CategoryBattle {
		if GlobalTeamHub.IsFollowingMember(s.player.CharID) {
			s.mu.Unlock()
			s.SendNotice("组队状态下只有队长才能打怪。")
			return
		}
		playerName := s.player.Name
		s.mu.Unlock()
		if err := npc.DispatchConfirm(s, npcID); err != nil {
			log.Printf("[npc] 玩家 %s 确认弹窗 %d 失败: %v", playerName, npcID, err)
		}
		return
	}

	if err := npc.DispatchConfirm(s, npcID); err != nil {
		log.Printf("[npc] 玩家 %s 确认弹窗 %d 失败: %v", s.player.Name, npcID, err)
	}
	s.mu.Unlock()
}

// SendNotice 推送系统消息和屏幕飘字
func (s *GameSession) SendNotice(msg string) {
	s.SendSystemNotice(msg)
	s.SendFloatingNotice(msg)
}

// SendSysMsg 推送系统消息
func (s *GameSession) SendSysMsg(msg string) {
	s.SendSystemNotice(msg)
}

func (s *GameSession) GetPlayer() npc.PlayerBridge {
	if s.player == nil {
		return nil
	}
	return s.player
}

func (s *GameSession) SwitchScene(targetMapID int32, targetX, targetY int16) bool {
	return s.switchMap(targetMapID, targetX, targetY)
}
