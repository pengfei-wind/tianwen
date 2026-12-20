package app

import (
	"strings"
	"sync"

	"tw_wind/config"
	"tw_wind/lib/protocol"
)

const (
	sceneDespawnCoord    int16 = 999
	sceneAOIRange        int16 = 18
	playerFlagInBattle   int32 = 0x10   // 角色战斗中头顶双剑闪烁状态位
	playerFlagTeamLeader int32 = 0x40   // 角色为队长时头顶队旗状态位
	playerFlagSpectating int32 = 0x1000 // 角色观战中头顶眼睛状态位
	playerAttrStatusFlag int32 = 33     // OpPlayerWealth 同步角色状态位掩码的属性编号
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

// scenePlayerSnapshot 场景内玩家的广播数据
type scenePlayerSnapshot struct {
	CharID         int32
	Name           string
	SpriteID       int32
	SectID         int16
	SectCode       int8
	MapID          int32
	X              int16
	Y              int16
	Level          int8
	PKMode         int8
	Title          string
	RealmBadge     int8
	WeaponClass    int8
	WeaponImageID  int32
	WeaponEffectID int32
	ArmorVisual    PlayerArmorAppearance
	WingEquipped   bool
	WingMainID     int32
	WingMirrorID   int32
	WingAccentID   int32
	InBattle       bool
	Spectating     bool
}

type sceneEntry struct {
	session  *GameSession
	snapshot scenePlayerSnapshot
}

// SceneBroadcastHub 场景在线玩家索引与广播中心
type SceneBroadcastHub struct {
	mu         sync.RWMutex
	entries    map[int32]*sceneEntry
	mapMembers map[int32]map[int32]struct{}
}

// GlobalSceneHub 全局场景广播中心
var GlobalSceneHub = NewSceneBroadcastHub()

func NewSceneBroadcastHub() *SceneBroadcastHub {
	return &SceneBroadcastHub{
		entries:    make(map[int32]*sceneEntry),
		mapMembers: make(map[int32]map[int32]struct{}),
	}
}

// Reset 清空全部场景索引
func (h *SceneBroadcastHub) Reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.entries = make(map[int32]*sceneEntry)
	h.mapMembers = make(map[int32]map[int32]struct{})
}

// RegisterOrUpdate 登记或更新玩家场景数据
func (h *SceneBroadcastHub) RegisterOrUpdate(s *GameSession, snap scenePlayerSnapshot) {
	if s == nil || snap.CharID <= 0 {
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if old, exists := h.entries[snap.CharID]; exists && old.snapshot.MapID != snap.MapID {
		h.removeMapMemberLocked(old.snapshot.MapID, snap.CharID)
	}
	h.entries[snap.CharID] = &sceneEntry{
		session:  s,
		snapshot: snap,
	}
	h.addMapMemberLocked(snap.MapID, snap.CharID)
}

// UpdateRealmBadge 更新玩家实力徽章，返回所在地图及是否变化
func (h *SceneBroadcastHub) UpdateRealmBadge(charID int32, badge int8) (int32, bool) {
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
func (h *SceneBroadcastHub) UpdateInBattle(charID int32, inBattle bool) (int32, bool, bool) {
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
func (h *SceneBroadcastHub) UpdateSpectating(charID int32, spectating bool) (int32, bool, bool) {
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
func (h *SceneBroadcastHub) UpdatePosition(charID, mapID int32, x, y int16) {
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
func (h *SceneBroadcastHub) SwitchMap(s *GameSession, oldMapID int32, snap scenePlayerSnapshot) []*GameSession {
	if s == nil || snap.CharID <= 0 {
		return nil
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	var oldRecipients []*GameSession
	if oldMapID > 0 && oldMapID != snap.MapID {
		oldRecipients = h.collectSessionsLocked(oldMapID, snap.CharID)
		h.removeMapMemberLocked(oldMapID, snap.CharID)
	}
	if old, exists := h.entries[snap.CharID]; exists && old.snapshot.MapID != oldMapID && old.snapshot.MapID != snap.MapID {
		h.removeMapMemberLocked(old.snapshot.MapID, snap.CharID)
	}

	h.entries[snap.CharID] = &sceneEntry{
		session:  s,
		snapshot: snap,
	}
	h.addMapMemberLocked(snap.MapID, snap.CharID)
	return oldRecipients
}

// Unregister 注销玩家会话，返回原地图 ID 与需通知离场的会话列表
func (h *SceneBroadcastHub) Unregister(s *GameSession, charID int32) (int32, []*GameSession) {
	if charID <= 0 {
		return 0, nil
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	entry, ok := h.entries[charID]
	if !ok || (s != nil && entry.session != s) {
		return 0, nil
	}
	mapID := entry.snapshot.MapID
	delete(h.entries, charID)
	h.removeMapMemberLocked(mapID, charID)
	recipients := h.collectSessionsLocked(mapID, charID)
	return mapID, recipients
}

// GetSession 按角色 ID 获取活跃会话
func (h *SceneBroadcastHub) GetSession(charID int32) (*GameSession, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	entry, ok := h.entries[charID]
	if !ok || entry.session == nil {
		return nil, false
	}
	return entry.session, true
}

// GetSnapshot 获取角色当前场景数据
func (h *SceneBroadcastHub) GetSnapshot(charID int32) (scenePlayerSnapshot, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	entry, ok := h.entries[charID]
	if !ok {
		return scenePlayerSnapshot{}, false
	}
	return entry.snapshot, true
}

// ListOtherPlayers 返回同地图其他在线玩家
func (h *SceneBroadcastHub) ListOtherPlayers(mapID, excludeCharID int32) []scenePlayerSnapshot {
	h.mu.RLock()
	defer h.mu.RUnlock()

	members := h.mapMembers[mapID]
	if len(members) == 0 {
		return nil
	}
	result := make([]scenePlayerSnapshot, 0, len(members))
	for id := range members {
		if id == excludeCharID {
			continue
		}
		if entry, ok := h.entries[id]; ok && entry.session != nil {
			result = append(result, entry.snapshot)
		}
	}
	return result
}

// ListOtherSessions 返回同地图其他在线会话
func (h *SceneBroadcastHub) ListOtherSessions(mapID, excludeCharID int32) []*GameSession {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.collectSessionsLocked(mapID, excludeCharID)
}

// ListOtherEntries 返回同地图其他玩家的会话与数据
func (h *SceneBroadcastHub) ListOtherEntries(mapID, excludeCharID int32) []sceneEntry {
	h.mu.RLock()
	defer h.mu.RUnlock()

	members := h.mapMembers[mapID]
	if len(members) == 0 {
		return nil
	}
	result := make([]sceneEntry, 0, len(members))
	for id := range members {
		if id == excludeCharID {
			continue
		}
		if entry, ok := h.entries[id]; ok && entry != nil && entry.session != nil {
			result = append(result, *entry)
		}
	}
	return result
}

// ListAllEntries 返回除指定角色外的所有在线玩家条目
func (h *SceneBroadcastHub) ListAllEntries(excludeCharID int32) []sceneEntry {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if len(h.entries) == 0 {
		return nil
	}
	result := make([]sceneEntry, 0, len(h.entries))
	for id, entry := range h.entries {
		if id == excludeCharID || entry == nil || entry.session == nil {
			continue
		}
		result = append(result, *entry)
	}
	return result
}

// FindItemDetailByInstanceID 在场景活跃会话中按物品实例 ID 查找详情
func (h *SceneBroadcastHub) FindItemDetailByInstanceID(id int64) (int32, string, bool) {
	return h.FindItemDetailByInstanceIDForViewer(id, 0)
}

// FindItemDetailByInstanceIDForViewer 按查看者门派在场景活跃会话中查找物品详情
func (h *SceneBroadcastHub) FindItemDetailByInstanceIDForViewer(id int64, viewerSect int8) (int32, string, bool) {
	if h == nil || id <= 0 {
		return 0, "", false
	}

	h.mu.RLock()
	sessions := make([]*GameSession, 0, len(h.entries))
	for _, entry := range h.entries {
		if entry != nil && entry.session != nil {
			sessions = append(sessions, entry.session)
		}
	}
	h.mu.RUnlock()

	for _, sess := range sessions {
		if sess.isClosed() {
			continue
		}
		if p := sess.currentPlayer(); p != nil {
			if protoID, desc, ok := p.FormatItemDetailByInstanceIDForViewer(id, viewerSect); ok {
				return protoID, desc, true
			}
		}
	}
	return 0, "", false
}

func (s *GameSession) currentPlayer() *Player {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	p := s.player
	s.mu.Unlock()
	return p
}

// FindEntryByName 按角色名忽略大小写查找在线玩家
func (h *SceneBroadcastHub) FindEntryByName(name string) (sceneEntry, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return sceneEntry{}, false
	}

	h.mu.RLock()
	defer h.mu.RUnlock()

	for _, entry := range h.entries {
		if entry != nil && entry.session != nil && strings.EqualFold(entry.snapshot.Name, name) {
			return *entry, true
		}
	}
	return sceneEntry{}, false
}

func (h *SceneBroadcastHub) addMapMemberLocked(mapID, charID int32) {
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

func (h *SceneBroadcastHub) removeMapMemberLocked(mapID, charID int32) {
	members, ok := h.mapMembers[mapID]
	if !ok {
		return
	}
	delete(members, charID)
	if len(members) == 0 {
		delete(h.mapMembers, mapID)
	}
}

func (h *SceneBroadcastHub) collectSessionsLocked(mapID, excludeCharID int32) []*GameSession {
	members := h.mapMembers[mapID]
	if len(members) == 0 {
		return nil
	}
	sessions := make([]*GameSession, 0, len(members))
	for id := range members {
		if id == excludeCharID {
			continue
		}
		if entry, ok := h.entries[id]; ok && entry.session != nil {
			sessions = append(sessions, entry.session)
		}
	}
	return sessions
}

// ResetMultiplayerStateForTest 重置场景、队伍与切磋状态（测试用）
func ResetMultiplayerStateForTest() {
	GlobalSceneHub.Reset()
	GlobalTeamHub.Reset()
	GlobalSparHub.Reset()
}

// OnlineSceneSessionCount 返回指定地图的在线人数
func OnlineSceneSessionCount(mapID int32) int {
	GlobalSceneHub.mu.RLock()
	defer GlobalSceneHub.mu.RUnlock()
	return len(GlobalSceneHub.mapMembers[mapID])
}

// SyncSceneForTest 将测试会话加入场景并互推外观
func (s *GameSession) SyncSceneForTest() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.registerAndSyncSceneEntry()
}

func (s *GameSession) snapshotFromPlayer() (scenePlayerSnapshot, bool) {
	if s.player == nil {
		return scenePlayerSnapshot{}, false
	}
	p := s.player
	mapID := p.MapID
	if s.scene != nil && s.scene.MapID > 0 {
		mapID = s.scene.MapID
	}
	modelID := p.SpriteID
	if modelID <= 0 {
		modelID = trialPlayerModelID
	}
	sectCode := p.SectCode
	if sectCode <= 0 || sectCode > 8 {
		sectCode = 1
	}
	weaponClass, weaponImageID, weaponEffectID := resolvePlayerWeaponAppearance(p)
	armorVisual := resolvePlayerArmorAppearance(p)
	wingEquipped, wingMainID, wingMirrorID, wingAccentID := resolvePlayerWingAppearance(p)
	return scenePlayerSnapshot{
		CharID:         p.CharID,
		Name:           p.Name,
		SpriteID:       modelID,
		SectID:         p.SectID,
		SectCode:       sectCode,
		MapID:          mapID,
		X:              p.X,
		Y:              p.Y,
		Level:          p.Level,
		PKMode:         p.PK.Mode,
		Title:          p.Title,
		RealmBadge:     p.RealmBadge,
		WeaponClass:    weaponClass,
		WeaponImageID:  weaponImageID,
		WeaponEffectID: weaponEffectID,
		ArmorVisual:    armorVisual,
		WingEquipped:   wingEquipped,
		WingMainID:     wingMainID,
		WingMirrorID:   wingMirrorID,
		WingAccentID:   wingAccentID,
		InBattle:       s.battle != nil && s.battle.active,
		Spectating:     s.spectating != nil,
	}, true
}

// computeScenePlayerFlags 汇总玩家当前在场景中的头顶状态位掩码（队长、战斗、观战等）
func computeScenePlayerFlags(charID int32, inBattle, spectating bool) int32 {
	var flags int32
	if GlobalTeamHub.Leader(charID) == charID {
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

func newOtherPlayerAppearancePacket(p scenePlayerSnapshot) *protocol.Packet {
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
	flags := computeScenePlayerFlags(p.CharID, p.InBattle, p.Spectating)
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

// resolveWingVisualByItem 按羽翼等级、羽翼类型与品质解析客户端翅膀动画图层：
// 39 级统一 9010000 单层；59 级统一 9010000 双层；79 级起按类型区分样式且为单层；100/110/120 级按类型区分样式且为双层；
// 精品羽翼默认统一 9020000 外圈，79 级以上冰翅膀/影彩采用 9030000+9040000；仙品羽翼采用各自高阶外圈，79 级以上冰翅膀/影彩采用 9090000+9100000
func resolveWingVisualByItem(item *Item) (mainID, mirrorID, accentID int32) {
	if item == nil {
		return 0, 0, 0
	}

	wingLevel := item.RequiredLevel
	name := item.Name
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		if tpl.RequiredLevel > 0 {
			wingLevel = tpl.RequiredLevel
		}
		if tpl.Name != "" {
			name = tpl.Name
		}
	}

	suffix := item.TemplateID % 100
	isIceWing := suffix == 2 || suffix == 4 || strings.Contains(name, "寒冰") || strings.Contains(name, "影彩")
	isLuoxiang := suffix == 1 || strings.Contains(name, "罗象")
	isYaobeng := suffix == 0 || strings.Contains(name, "曜崩")

	immortalAccent := int32(9020000)
	switch {
	case isIceWing:
		immortalAccent = 9100000
	case isLuoxiang:
		immortalAccent = 9060000
	case isYaobeng:
		immortalAccent = 9080000
	}

	baseID := int32(9010000)
	dualLayer := false

	switch {
	case wingLevel < 59:
		baseID = 9010000
		dualLayer = false
	case wingLevel < 79:
		baseID = 9010000
		dualLayer = true
	default:
		dualLayer = wingLevel >= 100
		switch {
		case isIceWing:
			if item.Quality >= config.QualityImmortal {
				baseID = 9090000
			} else {
				baseID = 9030000
			}
		case isLuoxiang:
			baseID = 9050000
		case isYaobeng:
			baseID = 9070000
		}
	}

	if dualLayer {
		mirrorID = baseID
	}
	if item.Quality >= config.QualityImmortal {
		accentID = immortalAccent
	} else if item.Quality == config.QualityExquisite {
		if isIceWing && wingLevel >= 79 {
			accentID = 9040000
		} else {
			accentID = 9020000
		}
	}
	return baseID, mirrorID, accentID
}

func resolvePlayerWingAppearance(p *Player) (equipped bool, mainID, mirrorID, accentID int32) {
	if p == nil || p.Equipment == nil {
		return false, 0, 0, 0
	}
	p.Equipment.mu.RLock()
	wingItem := p.Equipment.Slots[int16(EquipSlotWing)]
	if wingItem == nil {
		p.Equipment.mu.RUnlock()
		return false, 0, 0, 0
	}
	mainID, mirrorID, accentID = resolveWingVisualByItem(wingItem)
	p.Equipment.mu.RUnlock()
	return true, mainID, mirrorID, accentID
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
	if weaponClass < SectWushuang || weaponClass > SectTianxuan {
		weaponClass = SectShushan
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
		if cls < SectWushuang || cls > SectTianxuan {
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
	defaultClass := defaultSpriteWeaponClass(spriteID)
	addClear(defaultClass)
	for _, cls := range extraClearClasses {
		addClear(cls)
	}

	if weaponImageID > 0 && weaponClass >= SectWushuang && weaponClass <= SectTianxuan {
		pkts = append(pkts, newPlayerWeaponAppearancePacket(charID, weaponClass, weaponImageID, weaponEffectID, wingEquipped))
	}
	return pkts
}

func newPlayerArmorAppearancePacket(charID int32, visual PlayerArmorAppearance, wingEquipped bool) *protocol.Packet {
	posture := int8(0)
	if wingEquipped {
		posture = 2
	}
	return protocol.NewPacket(protocol.OpAppearance).
		AddByte(1).
		AddInt(charID).
		AddByte(0).
		AddByte(5).
		AddByte(int8(EquipSlotArmor)).
		AddInt(visual.ArmorID).
		AddByte(int8(EquipSlotBelt)).
		AddInt(visual.BeltID).
		AddByte(int8(EquipSlotPants)).
		AddInt(visual.PantsID).
		AddByte(int8(EquipSlotCloak)).
		AddInt(visual.CloakID).
		AddByte(int8(EquipSlotGloves)).
		AddInt(visual.GlovesID).
		AddByte(posture)
}

func sendPlayerAppearanceLayers(dst *GameSession, snap scenePlayerSnapshot) {
	if dst == nil || snap.CharID <= 0 {
		return
	}
	_ = dst.SendPacket(newPlayerWingAppearancePacket(snap.CharID, snap.WingEquipped, snap.WingMainID, snap.WingMirrorID, snap.WingAccentID))
	_ = dst.SendPacket(newPlayerArmorAppearancePacket(snap.CharID, snap.ArmorVisual, snap.WingEquipped))
	for _, pkt := range buildPlayerWeaponAppearancePackets(snap.CharID, snap.SpriteID, snap.WeaponClass, snap.WeaponImageID, snap.WeaponEffectID, snap.WingEquipped) {
		_ = dst.SendPacket(pkt)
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

func sendOtherPlayerToSession(dst *GameSession, other scenePlayerSnapshot) {
	if dst == nil {
		return
	}
	_ = dst.SendPacket(newOtherPlayerAppearancePacket(other))
	_ = dst.SendPacket(newPlayerPlacementPacket(other.CharID, other.X, other.Y, other.MapID, 3))
	sendPlayerAppearanceLayers(dst, other)
}

func broadcastPlayerLeaveToSessions(recipients []*GameSession, charID, mapID int32) {
	if len(recipients) == 0 || charID <= 0 {
		return
	}
	leavePkt := newPlayerLeavePacket(charID)
	despawnPkt := newPlayerPlacementPacket(charID, sceneDespawnCoord, sceneDespawnCoord, mapID, 3)
	for _, dst := range recipients {
		if dst != nil {
			_ = dst.SendPacket(leavePkt)
			_ = dst.SendPacket(despawnPkt)
		}
	}
}

func (s *GameSession) isClosed() bool {
	return s == nil || s.closed.Load()
}

// registerAndSyncSceneEntry 登记玩家入图并与同图其他玩家互推外观与坐标
func (s *GameSession) registerAndSyncSceneEntry() {
	snap, ok := s.snapshotFromPlayer()
	if !ok {
		return
	}
	GlobalSceneHub.RegisterOrUpdate(s, snap)
	s.syncSceneEntryBroadcast(snap)
}

// syncSceneEntryBroadcast 与同图其他玩家互推外观与坐标（调用方不应持有 s.mu）
func (s *GameSession) syncSceneEntryBroadcast(snap scenePlayerSnapshot) {
	others := GlobalSceneHub.ListOtherPlayers(snap.MapID, snap.CharID)
	for _, other := range others {
		if peer, exists := GlobalSceneHub.GetSession(other.CharID); exists && !peer.isClosed() {
			sendOtherPlayerToSession(s, other)
		}
	}

	peers := GlobalSceneHub.ListOtherSessions(snap.MapID, snap.CharID)
	for _, peer := range peers {
		if !peer.isClosed() {
			sendOtherPlayerToSession(peer, snap)
		}
	}
}

// syncExistingScenePlayersToSelf 向当前会话补发同图其他玩家
func (s *GameSession) syncExistingScenePlayersToSelf() {
	snap, ok := s.snapshotFromPlayer()
	if !ok {
		return
	}
	GlobalSceneHub.RegisterOrUpdate(s, snap)

	others := GlobalSceneHub.ListOtherPlayers(snap.MapID, snap.CharID)
	for _, other := range others {
		if peer, exists := GlobalSceneHub.GetSession(other.CharID); exists && !peer.isClosed() {
			sendOtherPlayerToSession(s, other)
		}
	}
}

// broadcastSceneMovement 广播移动坐标，跨越 18 格视野边界时补推外观
func (s *GameSession) broadcastSceneMovement(mapID, charID int32, oldX, oldY, x, y int16) {
	GlobalSceneHub.UpdatePosition(charID, mapID, x, y)
	selfSnap, hasSelf := s.snapshotFromPlayer()
	s.broadcastSceneMovementWithSnapshot(mapID, charID, oldX, oldY, x, y, selfSnap, hasSelf)
}

// broadcastSceneMovementWithSnapshot 按 AOI 视野范围广播移动并预编码移动帧（调用方不应持有 s.mu）
func (s *GameSession) broadcastSceneMovementWithSnapshot(mapID, charID int32, oldX, oldY, x, y int16, selfSnap scenePlayerSnapshot, hasSelf bool) {
	others := GlobalSceneHub.ListOtherEntries(mapID, charID)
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
		selfAppearPkt = newOtherPlayerAppearancePacket(selfSnap)
	}

	for _, other := range others {
		if other.session == nil || other.session.isClosed() {
			continue
		}
		wasIn := withinSceneAOI(oldX, oldY, other.snapshot.X, other.snapshot.Y)
		nowIn := withinSceneAOI(x, y, other.snapshot.X, other.snapshot.Y)
		if !wasIn && !nowIn {
			continue
		}
		if !wasIn && nowIn {
			sendOtherPlayerToSession(s, other.snapshot)
			if hasSelf && selfAppearPkt != nil {
				_ = other.session.SendPacket(selfAppearPkt)
				sendPlayerAppearanceLayers(other.session, selfSnap)
			}
		}
		_ = other.session.sendEncodedFrame(moveFrame)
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

func broadcastSceneStatusFlags(charID, mapID int32, inBattle, spectating bool) {
	if mapID <= 0 {
		return
	}
	peers := GlobalSceneHub.ListOtherSessions(mapID, charID)
	if len(peers) == 0 {
		return
	}
	pkt := newPlayerStatusFlagsPacket(charID, computeScenePlayerFlags(charID, inBattle, spectating))
	frame, err := protocol.EncodeFrame(pkt)
	if err != nil {
		return
	}
	for _, peer := range peers {
		if !peer.isClosed() {
			_ = peer.sendEncodedFrame(frame)
		}
	}
}

// broadcastPlayerCombatFlag 在玩家进出战斗时向同地图其他玩家同步头顶双剑闪烁状态
func broadcastPlayerCombatFlag(charID int32, inBattle bool) {
	if charID <= 0 {
		return
	}
	mapID, spectating, changed := GlobalSceneHub.UpdateInBattle(charID, inBattle)
	if !changed {
		return
	}
	broadcastSceneStatusFlags(charID, mapID, inBattle, spectating)
}

// broadcastPlayerSpectateFlag 在玩家进出观战时向同地图其他玩家同步头顶眼睛图标状态
func broadcastPlayerSpectateFlag(charID int32, spectating bool) {
	if charID <= 0 {
		return
	}
	mapID, inBattle, changed := GlobalSceneHub.UpdateSpectating(charID, spectating)
	if !changed {
		return
	}
	broadcastSceneStatusFlags(charID, mapID, inBattle, spectating)
}

// syncSceneRealmBadge 实力徽章变更时向同图其他玩家广播属性 39
func (s *GameSession) syncSceneRealmBadge() {
	if s.stage != StageInWorld || s.player == nil || s.player.CharID <= 0 {
		return
	}
	mapID, changed := GlobalSceneHub.UpdateRealmBadge(s.player.CharID, s.player.RealmBadge)
	if !changed || mapID <= 0 {
		return
	}
	peers := GlobalSceneHub.ListOtherSessions(mapID, s.player.CharID)
	if len(peers) == 0 {
		return
	}
	pkt := newRealmBadgeUpdatePacket(s.player.CharID, s.player.RealmBadge)
	for _, peer := range peers {
		if !peer.isClosed() {
			_ = peer.SendPacket(pkt)
		}
	}
}

// broadcastPlayerAppearance 向同图其他玩家广播羽翼、防具与武器外观变更
func (s *GameSession) broadcastPlayerAppearance(extraClearClasses ...int8) {
	if s.stage != StageInWorld || s.player == nil {
		return
	}
	snap, ok := s.snapshotFromPlayer()
	if !ok || snap.MapID <= 0 {
		return
	}
	GlobalSceneHub.RegisterOrUpdate(s, snap)
	for _, peer := range GlobalSceneHub.ListOtherSessions(snap.MapID, snap.CharID) {
		if !peer.isClosed() {
			_ = peer.SendPacket(newPlayerWingAppearancePacket(snap.CharID, snap.WingEquipped, snap.WingMainID, snap.WingMirrorID, snap.WingAccentID))
			_ = peer.SendPacket(newPlayerArmorAppearancePacket(snap.CharID, snap.ArmorVisual, snap.WingEquipped))
			for _, pkt := range buildPlayerWeaponAppearancePackets(snap.CharID, snap.SpriteID, snap.WeaponClass, snap.WeaponImageID, snap.WeaponEffectID, snap.WingEquipped, extraClearClasses...) {
				_ = peer.SendPacket(pkt)
			}
		}
	}
}

// handleOtherPlayerAppearanceQuery 处理客户端按需查询其他玩家外观（OpCode 1014）
func (s *GameSession) handleOtherPlayerAppearanceQuery(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || pkt == nil || len(pkt.Elements) == 0 {
		return
	}

	targetVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	targetID := int32(targetVal)
	if targetID <= 0 || targetID == s.player.CharID {
		return
	}

	selfSnap, ok := s.snapshotFromPlayer()
	if !ok {
		return
	}

	targetSnap, found := GlobalSceneHub.GetSnapshot(targetID)
	if !found || targetSnap.MapID != selfSnap.MapID {
		return
	}

	sendOtherPlayerToSession(s, targetSnap)
}
