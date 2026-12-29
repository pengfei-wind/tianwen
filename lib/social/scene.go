package social

import (
	"strings"
	"sync"

	"tw_wind/lib/fabao"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
)

const (
	sceneDespawnCoord    int16 = 999
	sceneAOIRange        int16 = 18
	playerFlagInBattle   int32 = 0x10     // 角色战斗中头顶双剑闪烁状态位
	playerFlagTeamLeader int32 = 0x40     // 角色为队长时头顶队旗状态位
	playerFlagSpectating int32 = 0x1000   // 角色观战中头顶眼睛状态位
	playerFlagInTeam     int32 = 0x200000 // 角色处于队伍中状态位
	playerAttrStatusFlag int32 = 33       // OpPlayerWealth 同步角色状态位掩码的属性编号
)

func absInt16(v int16) int16 {
	if v < 0 {
		return -v
	}
	return v
}

func withinSceneAOI(x1, y1, x2, y2 int16) bool {
	return absInt16(x1-x2) <= sceneAOIRange && absInt16(y1-y2) <= sceneAOIRange
}

// ScenePlayerSnapshot 场景内玩家的广播数据
type ScenePlayerSnapshot struct {
	CharID               int32
	Name                 string
	SpriteID             int32
	SectID               int16
	SectCode             int8
	MapID                int32
	X                    int16
	Y                    int16
	Level                int8
	PKMode               int8
	Title                string
	RealmBadge           int8
	WeaponClass          int8
	WeaponImageID        int32
	WeaponEffectID       int32
	ArmorVisual          player.PlayerArmorAppearance
	WingEquipped         bool
	WingMainID           int32
	WingMirrorID         int32
	WingAccentID         int32
	FabaoDisplayProtoID  int32
	FabaoDisplaySpriteID int32
	InBattle             bool
	Spectating           bool
}

type sceneEntry[S Session] struct {
	session  S
	snapshot ScenePlayerSnapshot
}

// SceneHub 场景在线玩家索引与广播中心
type SceneHub[S Session] struct {
	env        *Env[S]
	mu         sync.RWMutex
	entries    map[int32]*sceneEntry[S]
	mapMembers map[int32]map[int32]struct{}
}

// NewSceneHub 创建场景广播中心
func NewSceneHub[S Session](env *Env[S]) *SceneHub[S] {
	return &SceneHub[S]{
		env:        env,
		entries:    make(map[int32]*sceneEntry[S]),
		mapMembers: make(map[int32]map[int32]struct{}),
	}
}

// Reset 清空全部场景索引
func (h *SceneHub[S]) Reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.entries = make(map[int32]*sceneEntry[S])
	h.mapMembers = make(map[int32]map[int32]struct{})
}

// RegisterOrUpdate 登记或更新玩家场景数据
func (h *SceneHub[S]) RegisterOrUpdate(s S, snap ScenePlayerSnapshot) {
	if s.IsNil() || snap.CharID <= 0 {
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if old, exists := h.entries[snap.CharID]; exists && old.snapshot.MapID != snap.MapID {
		h.removeMapMemberLocked(old.snapshot.MapID, snap.CharID)
	}
	h.entries[snap.CharID] = &sceneEntry[S]{
		session:  s,
		snapshot: snap,
	}
	h.addMapMemberLocked(snap.MapID, snap.CharID)
}

// UpdateRealmBadge 更新玩家实力徽章，返回所在地图及是否变化
func (h *SceneHub[S]) UpdateRealmBadge(charID int32, badge int8) (int32, bool) {
	if charID <= 0 {
		return 0, false
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	entry, ok := h.entries[charID]
	if !ok {
		return 0, false
	}
	if entry.snapshot.RealmBadge == badge {
		return entry.snapshot.MapID, false
	}
	entry.snapshot.RealmBadge = badge
	return entry.snapshot.MapID, true
}

// UpdateInBattle 更新玩家场景战斗状态，返回所在地图、当前观战状态及是否发生变化
func (h *SceneHub[S]) UpdateInBattle(charID int32, inBattle bool) (int32, bool, bool) {
	if charID <= 0 {
		return 0, false, false
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	entry, ok := h.entries[charID]
	if !ok {
		return 0, false, false
	}
	if entry.snapshot.InBattle == inBattle {
		return entry.snapshot.MapID, entry.snapshot.Spectating, false
	}
	entry.snapshot.InBattle = inBattle
	return entry.snapshot.MapID, entry.snapshot.Spectating, true
}

// UpdateSpectating 更新玩家场景观战状态，返回所在地图、当前战斗状态及是否发生变化
func (h *SceneHub[S]) UpdateSpectating(charID int32, spectating bool) (int32, bool, bool) {
	if charID <= 0 {
		return 0, false, false
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	entry, ok := h.entries[charID]
	if !ok {
		return 0, false, false
	}
	if entry.snapshot.Spectating == spectating {
		return entry.snapshot.MapID, entry.snapshot.InBattle, false
	}
	entry.snapshot.Spectating = spectating
	return entry.snapshot.MapID, entry.snapshot.InBattle, true
}

// UpdatePosition 更新玩家地图坐标
func (h *SceneHub[S]) UpdatePosition(charID, mapID int32, x, y int16) {
	if charID <= 0 {
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	entry, ok := h.entries[charID]
	if !ok {
		return
	}
	if entry.snapshot.MapID != mapID {
		h.removeMapMemberLocked(entry.snapshot.MapID, charID)
		entry.snapshot.MapID = mapID
		h.addMapMemberLocked(mapID, charID)
	}
	entry.snapshot.X = x
	entry.snapshot.Y = y
}

// SwitchMap 迁移玩家所属地图，返回原地图需要通知离场的会话列表
func (h *SceneHub[S]) SwitchMap(s S, oldMapID int32, snap ScenePlayerSnapshot) []S {
	if s.IsNil() || snap.CharID <= 0 {
		return nil
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	var oldRecipients []S
	if oldMapID > 0 && oldMapID != snap.MapID {
		oldRecipients = h.collectSessionsLocked(oldMapID, snap.CharID)
		h.removeMapMemberLocked(oldMapID, snap.CharID)
	}
	if old, exists := h.entries[snap.CharID]; exists && old.snapshot.MapID != oldMapID && old.snapshot.MapID != snap.MapID {
		h.removeMapMemberLocked(old.snapshot.MapID, snap.CharID)
	}

	h.entries[snap.CharID] = &sceneEntry[S]{
		session:  s,
		snapshot: snap,
	}
	h.addMapMemberLocked(snap.MapID, snap.CharID)
	return oldRecipients
}

// Unregister 注销玩家会话，返回原地图 ID、需通知离场的会话列表以及是否实际摘除了当前会话
func (h *SceneHub[S]) Unregister(s S, charID int32) (int32, []S, bool) {
	if charID <= 0 {
		return 0, nil, false
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	entry, ok := h.entries[charID]
	if !ok || (!s.IsNil() && entry.session != s) {
		return 0, nil, false
	}
	mapID := entry.snapshot.MapID
	delete(h.entries, charID)
	h.removeMapMemberLocked(mapID, charID)
	recipients := h.collectSessionsLocked(mapID, charID)
	return mapID, recipients, true
}

// GetSession 按角色 ID 获取活跃会话
func (h *SceneHub[S]) GetSession(charID int32) (S, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	entry, ok := h.entries[charID]
	if !ok || entry.session.IsNil() {
		var zero S
		return zero, false
	}
	return entry.session, true
}

// GetSnapshot 获取角色当前场景数据
func (h *SceneHub[S]) GetSnapshot(charID int32) (ScenePlayerSnapshot, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	entry, ok := h.entries[charID]
	if !ok {
		return ScenePlayerSnapshot{}, false
	}
	return entry.snapshot, true
}

// ListOtherPlayers 返回同地图其他在线玩家
func (h *SceneHub[S]) ListOtherPlayers(mapID, excludeCharID int32) []ScenePlayerSnapshot {
	h.mu.RLock()
	defer h.mu.RUnlock()

	members := h.mapMembers[mapID]
	if len(members) == 0 {
		return nil
	}
	result := make([]ScenePlayerSnapshot, 0, len(members))
	for id := range members {
		if id == excludeCharID {
			continue
		}
		if entry, ok := h.entries[id]; ok && !entry.session.IsNil() {
			result = append(result, entry.snapshot)
		}
	}
	return result
}

// ListOtherSessions 返回同地图其他在线会话
func (h *SceneHub[S]) ListOtherSessions(mapID, excludeCharID int32) []S {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.collectSessionsLocked(mapID, excludeCharID)
}

// ListOtherEntries 返回同地图其他玩家的会话与数据
func (h *SceneHub[S]) ListOtherEntries(mapID, excludeCharID int32) []sceneEntry[S] {
	h.mu.RLock()
	defer h.mu.RUnlock()

	members := h.mapMembers[mapID]
	if len(members) == 0 {
		return nil
	}
	result := make([]sceneEntry[S], 0, len(members))
	for id := range members {
		if id == excludeCharID {
			continue
		}
		if entry, ok := h.entries[id]; ok && entry != nil && !entry.session.IsNil() {
			result = append(result, *entry)
		}
	}
	return result
}

// ListAllEntries 返回除指定角色外的所有在线玩家条目
func (h *SceneHub[S]) ListAllEntries(excludeCharID int32) []sceneEntry[S] {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if len(h.entries) == 0 {
		return nil
	}
	result := make([]sceneEntry[S], 0, len(h.entries))
	for id, entry := range h.entries {
		if id == excludeCharID || entry == nil || entry.session.IsNil() {
			continue
		}
		result = append(result, *entry)
	}
	return result
}

// FindItemDetailByInstanceID 在场景活跃会话中按物品实例 ID 查找详情
func (h *SceneHub[S]) FindItemDetailByInstanceID(id int64) (int32, string, bool) {
	return h.FindItemDetailByInstanceIDForViewer(id, 0)
}

// FindItemDetailByInstanceIDForViewer 按查看者门派在场景活跃会话中查找物品详情
func (h *SceneHub[S]) FindItemDetailByInstanceIDForViewer(id int64, viewerSect int8) (int32, string, bool) {
	if h == nil || id <= 0 {
		return 0, "", false
	}

	h.mu.RLock()
	sessions := make([]S, 0, len(h.entries))
	for _, entry := range h.entries {
		if entry != nil && !entry.session.IsNil() {
			sessions = append(sessions, entry.session)
		}
	}
	h.mu.RUnlock()

	for _, sess := range sessions {
		if sess.IsClosed() {
			continue
		}
		if p := h.env.currentPlayer(sess); p != nil {
			if protoID, desc, ok := p.FormatItemDetailByInstanceIDForViewer(id, viewerSect); ok {
				return protoID, desc, true
			}
		}
	}
	return 0, "", false
}

func (e *Env[S]) currentPlayer(s S) *player.Player {
	if s.IsNil() {
		return nil
	}
	s.SessionLock()
	p := s.Player()
	s.SessionUnlock()
	return p
}

// FindEntryByName 按角色名忽略大小写查找在线玩家
func (h *SceneHub[S]) FindEntryByName(name string) (sceneEntry[S], bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return sceneEntry[S]{}, false
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	for _, entry := range h.entries {
		if entry != nil && !entry.session.IsNil() && strings.EqualFold(entry.snapshot.Name, name) {
			return *entry, true
		}
	}
	return sceneEntry[S]{}, false
}

func (h *SceneHub[S]) addMapMemberLocked(mapID, charID int32) {
	if mapID <= 0 {
		return
	}
	members, ok := h.mapMembers[mapID]
	if !ok {
		members = make(map[int32]struct{})
		h.mapMembers[mapID] = members
	}
	members[charID] = struct{}{}
}

func (h *SceneHub[S]) removeMapMemberLocked(mapID, charID int32) {
	members, ok := h.mapMembers[mapID]
	if !ok {
		return
	}
	delete(members, charID)
	if len(members) == 0 {
		delete(h.mapMembers, mapID)
	}
}

func (h *SceneHub[S]) collectSessionsLocked(mapID, excludeCharID int32) []S {
	members := h.mapMembers[mapID]
	if len(members) == 0 {
		return nil
	}
	sessions := make([]S, 0, len(members))
	for id := range members {
		if id == excludeCharID {
			continue
		}
		if entry, ok := h.entries[id]; ok && !entry.session.IsNil() {
			sessions = append(sessions, entry.session)
		}
	}
	return sessions
}

// ResetMultiplayerStateForTest 重置场景、队伍与切磋状态（测试用）

// OnlineSceneSessionCount 返回指定地图的在线人数
func (h *SceneHub[S]) OnlineCount(mapID int32) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.mapMembers[mapID])
}

// SyncSceneForTest 将测试会话加入场景并互推外观
func (e *Env[S]) SyncSceneForTest(s S) {
	s.SessionLock()
	defer s.SessionUnlock()
	e.registerAndSyncSceneEntry(s)
}

func (e *Env[S]) snapshotFromPlayer(s S) (ScenePlayerSnapshot, bool) {
	if s.Player() == nil {
		return ScenePlayerSnapshot{}, false
	}
	p := s.Player()
	mapID := p.MapID
	if mid := s.SceneMapID(); mid > 0 {
		mapID = mid
	}
	modelID := p.SpriteID
	if modelID <= 0 {
		modelID = trialPlayerModelID
	}
	sectCode := p.SectCode
	if sectCode <= 0 || sectCode > 8 {
		sectCode = 1
	}
	weaponClass, weaponImageID, weaponEffectID := player.ResolvePlayerWeaponAppearance(p)
	armorVisual := player.ResolvePlayerArmorAppearance(p)
	wingEquipped, wingMainID, wingMirrorID, wingAccentID := player.ResolvePlayerWingAppearance(p)
	var fabaoProtoID, fabaoSpriteID int32
	if fbItem, fbSlot := p.DisplayedFabao(); fbItem != nil && fbSlot >= 0 {
		fabaoProtoID = fbItem.FabaoProtoID()
		fabaoSpriteID = fbItem.FabaoFloatingSpriteID()
	}
	return ScenePlayerSnapshot{
		CharID:               p.CharID,
		Name:                 p.Name,
		SpriteID:             modelID,
		SectID:               p.SectID,
		SectCode:             sectCode,
		MapID:                mapID,
		X:                    p.X,
		Y:                    p.Y,
		Level:                p.Level,
		PKMode:               p.PK.Mode,
		Title:                p.Title,
		RealmBadge:           p.RealmBadge,
		WeaponClass:          weaponClass,
		WeaponImageID:        weaponImageID,
		WeaponEffectID:       weaponEffectID,
		ArmorVisual:          armorVisual,
		WingEquipped:         wingEquipped,
		WingMainID:           wingMainID,
		WingMirrorID:         wingMirrorID,
		WingAccentID:         wingAccentID,
		FabaoDisplayProtoID:  fabaoProtoID,
		FabaoDisplaySpriteID: fabaoSpriteID,
		InBattle:             s.InBattle(),
		Spectating:           s.IsSpectatingLocked(),
	}, true
}

// computeScenePlayerFlags 汇总玩家当前在场景中的状态位掩码（组队、队长、战斗、观战等）
func (e *Env[S]) computeScenePlayerFlags(charID int32, inBattle, spectating bool) int32 {
	var flags int32
	if e.Team.InTeam(charID) {
		flags |= playerFlagInTeam
	}
	if e.Team.Leader(charID) == charID {
		flags |= playerFlagTeamLeader
	}
	if inBattle {
		flags |= playerFlagInBattle
	}
	if spectating {
		flags |= playerFlagSpectating
	}
	return flags
}

func (e *Env[S]) newOtherPlayerAppearancePacket(p ScenePlayerSnapshot) *protocol.Packet {
	modelID := p.SpriteID
	if modelID <= 0 {
		modelID = trialPlayerModelID
	}
	level := int16(p.Level)
	if level <= 0 {
		level = 1
	}
	sectCode := p.SectCode
	if sectCode <= 0 || sectCode > 8 {
		sectCode = 1
	}
	flags := e.computeScenePlayerFlags(p.CharID, p.InBattle, p.Spectating)
	return protocol.NewPacket(protocol.OpOtherPlayerAppearance).
		AddInt(p.CharID).
		AddInt(modelID).
		AddInt(flags).
		AddInt(int32(p.SectID)).
		AddInt(0).
		AddInt(0).
		AddShort(level).
		AddShort(p.X).
		AddShort(p.Y).
		AddShort(0).
		AddInt(0).
		AddInt(0).
		AddByte(0).
		AddInt(0).
		AddByte(0).
		AddInt(0).
		AddByte(0).
		AddShort(0).
		AddString(p.Name).
		AddByte(0).
		AddByte(sectCode).
		AddByte(0).
		AddByte(0).
		AddInt(0).
		AddString("").
		AddByte(0).
		AddByte(p.RealmBadge).
		AddByte(0).
		AddString(p.Title).
		AddByte(0)
}

func newPlayerWingAppearancePacket(charID int32, equipped bool, mainID, mirrorID, accentID int32) *protocol.Packet {
	subCmd := int8(2)
	if equipped {
		subCmd = 1
	} else {
		mainID, mirrorID, accentID = 0, 0, 0
	}
	return protocol.NewPacket(protocol.OpAppearance).
		AddByte(subCmd).
		AddInt(charID).
		AddByte(0).
		AddByte(3).
		AddByte(17).
		AddInt(mainID).
		AddByte(40).
		AddInt(mirrorID).
		AddByte(41).
		AddInt(accentID).
		AddByte(0)
}

func newPlayerWeaponAppearancePacket(charID int32, weaponClass int8, weaponImageID, weaponEffectID int32, wingEquipped bool) *protocol.Packet {
	if weaponClass < player.SectWushuang || weaponClass > player.SectTianxuan {
		weaponClass = player.SectShushan
	}
	posture := int8(0)
	if wingEquipped {
		posture = 2
	}
	return protocol.NewPacket(protocol.OpAppearance).
		AddByte(1).
		AddInt(charID).
		AddByte(weaponClass).
		AddByte(2).
		AddByte(13).
		AddInt(weaponImageID).
		AddByte(16).
		AddInt(weaponEffectID).
		AddByte(posture)
}

func buildPlayerWeaponAppearancePackets(charID, spriteID int32, weaponClass int8, weaponImageID, weaponEffectID int32, wingEquipped bool, extraClearClasses ...int8) []*protocol.Packet {
	pkts := make([]*protocol.Packet, 0, 3)
	cleared := make(map[int8]bool, 3)

	addClear := func(cls int8) {
		if cls < player.SectWushuang || cls > player.SectTianxuan {
			return
		}
		if weaponImageID > 0 && cls == weaponClass {
			return
		}
		if cleared[cls] {
			return
		}
		cleared[cls] = true
		pkts = append(pkts, newPlayerWeaponAppearancePacket(charID, cls, 0, 0, wingEquipped))
	}

	// 客户端初始化骨骼时会默认装配造型对应的初始武器，未持武或切换兵器类别时需显式清空
	defaultClass := player.DefaultSpriteWeaponClass(spriteID)
	addClear(defaultClass)
	for _, cls := range extraClearClasses {
		addClear(cls)
	}

	if weaponImageID > 0 && weaponClass >= player.SectWushuang && weaponClass <= player.SectTianxuan {
		pkts = append(pkts, newPlayerWeaponAppearancePacket(charID, weaponClass, weaponImageID, weaponEffectID, wingEquipped))
	}
	return pkts
}

func newPlayerArmorAppearancePacket(charID int32, visual player.PlayerArmorAppearance, wingEquipped bool) *protocol.Packet {
	posture := int8(0)
	if wingEquipped {
		posture = 2
	}
	if visual.IncludeFullLayers {
		return protocol.NewPacket(protocol.OpAppearance).
			AddByte(1).
			AddInt(charID).
			AddByte(0).
			AddByte(8).
			AddByte(int8(player.EquipSlotHelmet)).
			AddInt(visual.HelmetID).
			AddByte(int8(player.EquipSlotShoulder)).
			AddInt(visual.ShoulderID).
			AddByte(int8(player.EquipSlotArmor)).
			AddInt(visual.ArmorID).
			AddByte(int8(player.EquipSlotBelt)).
			AddInt(visual.BeltID).
			AddByte(int8(player.EquipSlotPants)).
			AddInt(visual.PantsID).
			AddByte(int8(player.EquipSlotCloak)).
			AddInt(visual.CloakID).
			AddByte(int8(player.EquipSlotGloves)).
			AddInt(visual.GlovesID).
			AddByte(int8(player.EquipSlotShoes)).
			AddInt(visual.ShoesID).
			AddByte(posture)
	}
	return protocol.NewPacket(protocol.OpAppearance).
		AddByte(1).
		AddInt(charID).
		AddByte(0).
		AddByte(5).
		AddByte(int8(player.EquipSlotArmor)).
		AddInt(visual.ArmorID).
		AddByte(int8(player.EquipSlotBelt)).
		AddInt(visual.BeltID).
		AddByte(int8(player.EquipSlotPants)).
		AddInt(visual.PantsID).
		AddByte(int8(player.EquipSlotCloak)).
		AddInt(visual.CloakID).
		AddByte(int8(player.EquipSlotGloves)).
		AddInt(visual.GlovesID).
		AddByte(posture)
}

func (e *Env[S]) sendPlayerAppearanceLayers(dst S, snap ScenePlayerSnapshot) {
	if dst.IsNil() || snap.CharID <= 0 {
		return
	}
	_ = dst.SendPacket(newPlayerWingAppearancePacket(snap.CharID, snap.WingEquipped, snap.WingMainID, snap.WingMirrorID, snap.WingAccentID))
	_ = dst.SendPacket(newPlayerArmorAppearancePacket(snap.CharID, snap.ArmorVisual, snap.WingEquipped))
	for _, pkt := range buildPlayerWeaponAppearancePackets(snap.CharID, snap.SpriteID, snap.WeaponClass, snap.WeaponImageID, snap.WeaponEffectID, snap.WingEquipped) {
		_ = dst.SendPacket(pkt)
	}
	if snap.FabaoDisplayProtoID != 0 {
		_ = dst.SendPacket(fabao.FloatingPacket(snap.CharID, true, snap.FabaoDisplayProtoID, snap.FabaoDisplaySpriteID))
	}
}

func newPlayerPlacementPacket(charID int32, x, y int16, mapID int32, mode int8) *protocol.Packet {
	return protocol.NewPacket(protocol.OpMovement).
		AddInt(charID).
		AddByte(0).
		AddByte(mode).
		AddShort(x).
		AddShort(y).
		AddInt(mapID)
}

func newPlayerLeavePacket(charID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpCameraAnchor).
		AddInt(0).
		AddInt(charID).
		AddShort(0).
		AddShort(0).
		AddShort(0).
		AddInt(0).
		AddShort(141)
}

func (e *Env[S]) sendOtherPlayerToSession(dst S, other ScenePlayerSnapshot) {
	if dst.IsNil() {
		return
	}
	_ = dst.SendPacket(e.newOtherPlayerAppearancePacket(other))
	_ = dst.SendPacket(newPlayerPlacementPacket(other.CharID, other.X, other.Y, other.MapID, 3))
	e.sendPlayerAppearanceLayers(dst, other)
}

func (e *Env[S]) BroadcastPlayerLeaveToSessions(recipients []S, charID, mapID int32) {
	if len(recipients) == 0 || charID <= 0 {
		return
	}
	leavePkt := newPlayerLeavePacket(charID)
	despawnPkt := newPlayerPlacementPacket(charID, sceneDespawnCoord, sceneDespawnCoord, mapID, 3)
	for _, dst := range recipients {
		if !dst.IsNil() {
			_ = dst.SendPacket(leavePkt)
			_ = dst.SendPacket(despawnPkt)
		}
	}
}

func (e *Env[S]) isClosed(s S) bool {
	return s.IsNil() || s.IsClosed()
}

// registerAndSyncSceneEntry 登记玩家入图并与同图其他玩家互推外观与坐标
func (e *Env[S]) registerAndSyncSceneEntry(s S) {
	snap, ok := e.snapshotFromPlayer(s)
	if !ok {
		return
	}
	e.Scene.RegisterOrUpdate(s, snap)
	e.syncSceneEntryBroadcast(s, snap)
}

// syncSceneEntryBroadcast 与同图其他玩家互推外观与坐标（调用方不应持有 s.mu）
func (e *Env[S]) syncSceneEntryBroadcast(s S, snap ScenePlayerSnapshot) {
	others := e.Scene.ListOtherPlayers(snap.MapID, snap.CharID)
	for _, other := range others {
		if peer, exists := e.Scene.GetSession(other.CharID); exists && !peer.IsClosed() {
			e.sendOtherPlayerToSession(s, other)
		}
	}

	peers := e.Scene.ListOtherSessions(snap.MapID, snap.CharID)
	for _, peer := range peers {
		if !peer.IsClosed() {
			e.sendOtherPlayerToSession(peer, snap)
		}
	}
}

// syncExistingScenePlayersToSelf 向当前会话补发同图其他玩家
func (e *Env[S]) syncExistingScenePlayersToSelf(s S) {
	snap, ok := e.snapshotFromPlayer(s)
	if !ok {
		return
	}
	e.Scene.RegisterOrUpdate(s, snap)

	others := e.Scene.ListOtherPlayers(snap.MapID, snap.CharID)
	for _, other := range others {
		if peer, exists := e.Scene.GetSession(other.CharID); exists && !peer.IsClosed() {
			e.sendOtherPlayerToSession(s, other)
		}
	}
}

// broadcastSceneMovement 广播移动坐标，跨越 18 格视野边界时补推外观
func (e *Env[S]) broadcastSceneMovement(s S, mapID, charID int32, oldX, oldY, x, y int16) {
	e.Scene.UpdatePosition(charID, mapID, x, y)
	selfSnap, hasSelf := e.snapshotFromPlayer(s)
	e.broadcastSceneMovementWithSnapshot(s, mapID, charID, oldX, oldY, x, y, selfSnap, hasSelf)
}

// broadcastSceneMovementWithSnapshot 按 AOI 视野范围广播移动并预编码移动帧（调用方不应持有 s.mu）
func (e *Env[S]) broadcastSceneMovementWithSnapshot(s S, mapID, charID int32, oldX, oldY, x, y int16, selfSnap ScenePlayerSnapshot, hasSelf bool) {
	others := e.Scene.ListOtherEntries(mapID, charID)
	if len(others) == 0 {
		return
	}

	movePkt := newPlayerPlacementPacket(charID, x, y, mapID, 0)
	moveFrame, err := protocol.EncodeFrame(movePkt)
	if err != nil {
		return
	}

	var selfAppearPkt *protocol.Packet
	if hasSelf {
		selfAppearPkt = e.newOtherPlayerAppearancePacket(selfSnap)
	}

	for _, other := range others {
		if other.session.IsNil() || other.session.IsClosed() {
			continue
		}
		wasIn := withinSceneAOI(oldX, oldY, other.snapshot.X, other.snapshot.Y)
		nowIn := withinSceneAOI(x, y, other.snapshot.X, other.snapshot.Y)
		if !wasIn && !nowIn {
			continue
		}
		if !wasIn && nowIn {
			e.sendOtherPlayerToSession(s, other.snapshot)
			if hasSelf && selfAppearPkt != nil {
				_ = other.session.SendPacket(selfAppearPkt)
				e.sendPlayerAppearanceLayers(other.session, selfSnap)
			}
		}
		_ = other.session.SendEncodedFrame(moveFrame)
	}
}

func newRealmBadgeUpdatePacket(charID int32, badge int8) *protocol.Packet {
	return protocol.NewPacket(protocol.OpPlayerWealth).
		AddByte(0).
		AddInt(charID).
		AddInt(1).
		AddInt(39).
		AddInt(int32(badge))
}

// newPlayerStatusFlagsPacket 构造场景内其他玩家状态位更新包（OpCode 1017 属性 33）
func newPlayerStatusFlagsPacket(charID, flags int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpPlayerWealth).
		AddByte(0).
		AddInt(charID).
		AddInt(1).
		AddInt(playerAttrStatusFlag).
		AddInt(flags)
}

// syncSelfStatusFlags 向玩家自身同步组队与队长状态位掩码，不写入战斗/观战位以免客户端残留双剑并锁死移动
func (e *Env[S]) syncSelfStatusFlags(charID int32) {
	if charID <= 0 {
		return
	}
	sess, ok := e.Scene.GetSession(charID)
	if !ok || sess.IsNil() || sess.IsClosed() {
		return
	}
	_ = sess.SendPacket(newPlayerStatusFlagsPacket(charID, e.computeScenePlayerFlags(charID, false, false)))
}

func (e *Env[S]) broadcastSceneStatusFlags(charID, mapID int32, inBattle, spectating bool) {
	if mapID <= 0 {
		return
	}
	peers := e.Scene.ListOtherSessions(mapID, charID)
	if len(peers) == 0 {
		return
	}
	pkt := newPlayerStatusFlagsPacket(charID, e.computeScenePlayerFlags(charID, inBattle, spectating))
	frame, err := protocol.EncodeFrame(pkt)
	if err != nil {
		return
	}
	for _, peer := range peers {
		if !peer.IsClosed() {
			_ = peer.SendEncodedFrame(frame)
		}
	}
}

// broadcastPlayerCombatFlag 在玩家进出战斗时向同地图其他玩家同步头顶双剑闪烁状态
func (e *Env[S]) BroadcastPlayerCombatFlag(charID int32, inBattle bool) {
	if charID <= 0 {
		return
	}
	mapID, spectating, changed := e.Scene.UpdateInBattle(charID, inBattle)
	if !changed {
		return
	}
	e.broadcastSceneStatusFlags(charID, mapID, inBattle, spectating)
}

// broadcastPlayerSpectateFlag 在玩家进出观战时向同地图其他玩家同步头顶眼睛图标状态
func (e *Env[S]) BroadcastPlayerSpectateFlag(charID int32, spectating bool) {
	if charID <= 0 {
		return
	}
	mapID, inBattle, changed := e.Scene.UpdateSpectating(charID, spectating)
	if !changed {
		return
	}
	e.broadcastSceneStatusFlags(charID, mapID, inBattle, spectating)
}

// syncSceneRealmBadge 实力徽章变更时向同图其他玩家广播属性 39
func (e *Env[S]) syncSceneRealmBadge(s S) {
	if !s.IsInWorld() || s.Player() == nil || s.Player().CharID <= 0 {
		return
	}
	mapID, changed := e.Scene.UpdateRealmBadge(s.Player().CharID, s.Player().RealmBadge)
	if !changed || mapID <= 0 {
		return
	}
	peers := e.Scene.ListOtherSessions(mapID, s.Player().CharID)
	if len(peers) == 0 {
		return
	}
	pkt := newRealmBadgeUpdatePacket(s.Player().CharID, s.Player().RealmBadge)
	for _, peer := range peers {
		if !peer.IsClosed() {
			_ = peer.SendPacket(pkt)
		}
	}
}

// broadcastPlayerAppearance 向同图其他玩家广播羽翼、防具与武器外观变更
func (e *Env[S]) broadcastPlayerAppearance(s S, extraClearClasses ...int8) {
	e.broadcastPlayerAppearanceWithFullReset(s, false, extraClearClasses...)
}

// broadcastPlayerAppearanceWithFullReset 向同图其他玩家广播外观变更；forceFullArmor 为 true 时强制下发八部位重置
func (e *Env[S]) broadcastPlayerAppearanceWithFullReset(s S, forceFullArmor bool, extraClearClasses ...int8) {
	if !s.IsInWorld() || s.Player() == nil {
		return
	}
	snap, ok := e.snapshotFromPlayer(s)
	if !ok || snap.MapID <= 0 {
		return
	}
	e.Scene.RegisterOrUpdate(s, snap)
	broadcastVisual := snap.ArmorVisual
	if forceFullArmor {
		broadcastVisual.IncludeFullLayers = true
	}
	for _, peer := range e.Scene.ListOtherSessions(snap.MapID, snap.CharID) {
		if !peer.IsClosed() {
			_ = peer.SendPacket(newPlayerWingAppearancePacket(snap.CharID, snap.WingEquipped, snap.WingMainID, snap.WingMirrorID, snap.WingAccentID))
			_ = peer.SendPacket(newPlayerArmorAppearancePacket(snap.CharID, broadcastVisual, snap.WingEquipped))
			for _, pkt := range buildPlayerWeaponAppearancePackets(snap.CharID, snap.SpriteID, snap.WeaponClass, snap.WeaponImageID, snap.WeaponEffectID, snap.WingEquipped, extraClearClasses...) {
				_ = peer.SendPacket(pkt)
			}
		}
	}
}

// handleOtherPlayerAppearanceQuery 处理客户端按需查询其他玩家外观（OpCode 1014）
func (e *Env[S]) handleOtherPlayerAppearanceQuery(s S, pkt *protocol.Packet) {
	s.SessionLock()
	defer s.SessionUnlock()

	if !s.IsInWorld() || s.Player() == nil || pkt == nil || len(pkt.Elements) == 0 {
		return
	}

	targetVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	targetID := int32(targetVal)
	if targetID <= 0 || targetID == s.Player().CharID {
		return
	}

	selfSnap, ok := e.snapshotFromPlayer(s)
	if !ok {
		return
	}

	targetSnap, found := e.Scene.GetSnapshot(targetID)
	if !found || targetSnap.MapID != selfSnap.MapID {
		s.SendTowerWanderingMobByID(selfSnap.MapID, targetID)
		return
	}

	e.sendOtherPlayerToSession(s, targetSnap)
}
