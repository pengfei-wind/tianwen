package app

import (
	"log"
	"net"
	"sort"
	"strings"
	"sync"
	"tw_wind/lib/player"
)

// OnlinePlayerSnapshot 在线玩家状态只读快照
type OnlinePlayerSnapshot struct {
	AccountID     int64  `json:"account_id"`
	Username      string `json:"username"`
	VipLevel      int8   `json:"vip_level"`
	CharID        int32  `json:"char_id"`
	CharName      string `json:"char_name"`
	SlotIndex     int8   `json:"slot_index"`
	Level         int8   `json:"level"`
	Reincarnation int8   `json:"reincarnation"`
	SectCode      int8   `json:"sect_code"`
	RaceCode      int8   `json:"race_code"`
	Gender        int8   `json:"gender"`
	MapID         int32  `json:"map_id"`
	MapName       string `json:"map_name,omitempty"`
	X             int16  `json:"x"`
	Y             int16  `json:"y"`
	RemoteAddr    string `json:"remote_addr,omitempty"`
	LoginTime     int64  `json:"login_time,omitempty"`
}

// PlayerManager 在线玩家与会话表
type PlayerManager struct {
	mu       sync.RWMutex
	players  map[int64]*Player
	sessions map[int64]*GameSession
	closing  map[int64]*GameSession
}

var OnlinePlayers = &PlayerManager{
	players:  make(map[int64]*Player),
	sessions: make(map[int64]*GameSession),
	closing:  make(map[int64]*GameSession),
}

// kickAccountSession 串行移除账号在线记录并等待旧会话完整关闭，防止并发顶号交错触发断线清理
func (pm *PlayerManager) kickAccountSession(accountID int64, current *GameSession, skipSave bool, logReason string) {
	if accountID <= 0 {
		return
	}
	for {
		pm.mu.Lock()
		if pm.closing == nil {
			pm.closing = make(map[int64]*GameSession)
		}
		oldSession := pm.sessions[accountID]
		if oldSession != nil && oldSession != current {
			delete(pm.sessions, accountID)
			delete(pm.players, accountID)
			pm.closing[accountID] = oldSession
			pm.mu.Unlock()

			if logReason != "" {
				log.Printf("[player_mgr] 账号 %d %s", accountID, logReason)
			}
			if skipSave {
				oldSession.CloseWithoutSave()
			} else {
				oldSession.Close()
			}

			pm.mu.Lock()
			if pm.closing[accountID] == oldSession {
				delete(pm.closing, accountID)
			}
			pm.mu.Unlock()
			continue
		}

		if closingSess := pm.closing[accountID]; closingSess != nil && closingSess != current {
			pm.mu.Unlock()
			closingSess.Close()
			continue
		}

		var oldConn net.Conn
		if oldSession == nil {
			if oldPlayer, ok := pm.players[accountID]; ok && oldPlayer != nil && oldPlayer.Conn != nil && (current == nil || oldPlayer.Conn != current.conn) {
				oldConn = oldPlayer.Conn
				delete(pm.players, accountID)
			}
		}
		pm.mu.Unlock()

		if oldConn != nil {
			_ = oldConn.Close()
		}
		return
	}
}

// KickExistingSession 断开同账号已有会话并等待其存档结束
func (pm *PlayerManager) KickExistingSession(accountID int64, current *GameSession) {
	pm.kickAccountSession(accountID, current, false, "顶号，关闭旧会话")
}

// KickExistingSessionWithoutSave 强制断开指定账号已有会话并跳过存档，避免后台覆盖后旧会话回写触发版本冲突
func (pm *PlayerManager) KickExistingSessionWithoutSave(accountID int64) {
	pm.kickAccountSession(accountID, nil, true, "已被后台覆盖，强制关闭旧会话（跳过存档）")
}

// RegisterSession 登记账号对应的会话与角色
func (pm *PlayerManager) RegisterSession(accountID int64, s *GameSession, newPlayer *Player) {
	if accountID <= 0 || newPlayer == nil {
		return
	}
	pm.mu.Lock()
	var staleConn net.Conn
	if oldPlayer, exists := pm.players[accountID]; exists && oldPlayer != nil && oldPlayer != newPlayer && oldPlayer.Conn != nil {
		if s == nil || oldPlayer.Conn != s.conn {
			staleConn = oldPlayer.Conn
		}
	}
	pm.players[accountID] = newPlayer
	if s != nil {
		pm.sessions[accountID] = s
	}
	pm.mu.Unlock()

	if staleConn != nil {
		_ = staleConn.Close()
	}
	log.Printf("[player_mgr] 账号 %d 上线: %s (%s-%s Lv.%d)",
		accountID, newPlayer.Name, newPlayer.RaceName(), newPlayer.SectName(), newPlayer.Level)
}

// UnregisterSession 注销当前会话或角色（仅匹配时移除，避免旧连接误删新会话）
func (pm *PlayerManager) UnregisterSession(accountID int64, s *GameSession, p *Player) {
	if accountID <= 0 {
		return
	}
	removed := false
	pm.mu.Lock()
	if curSess, ok := pm.sessions[accountID]; ok && curSess == s {
		delete(pm.sessions, accountID)
		removed = true
	}
	if curPlayer, ok := pm.players[accountID]; ok && (p == nil || curPlayer == p) {
		delete(pm.players, accountID)
		removed = true
	}
	pm.mu.Unlock()

	if removed {
		log.Printf("[player_mgr] 账号 %d 下线", accountID)
	}
}

// CloseAllSessions 关闭所有在线会话并触发存档
func (pm *PlayerManager) CloseAllSessions() {
	pm.mu.RLock()
	active := make([]*GameSession, 0, len(pm.sessions))
	for _, s := range pm.sessions {
		if s != nil {
			active = append(active, s)
		}
	}
	pm.mu.RUnlock()

	for _, s := range active {
		s.Close()
	}
}

// FindItemDetailByInstanceID 在在线角色中按物品实例 ID 查找详情
func (pm *PlayerManager) FindItemDetailByInstanceID(id int64) (int32, string, bool) {
	return pm.FindItemDetailByInstanceIDForViewer(id, 0)
}

// FindItemDetailByInstanceIDForViewer 按查看者门派在在线角色中查找物品详情
func (pm *PlayerManager) FindItemDetailByInstanceIDForViewer(id int64, viewerSect int8) (int32, string, bool) {
	if pm == nil || id <= 0 {
		return 0, "", false
	}

	pm.mu.RLock()
	online := make([]*Player, 0, len(pm.players))
	for _, p := range pm.players {
		if p != nil {
			online = append(online, p)
		}
	}
	pm.mu.RUnlock()

	for _, p := range online {
		if protoID, desc, ok := p.FormatItemDetailByInstanceIDForViewer(id, viewerSect); ok {
			return protoID, desc, true
		}
	}
	return 0, "", false
}

// ListOnlinePlayers 返回当前在线的去重角色实例快照
func (pm *PlayerManager) ListOnlinePlayers() []*Player {
	if pm == nil {
		return nil
	}
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	out := make([]*Player, 0, len(pm.players))
	seen := make(map[int32]bool, len(pm.players))
	for _, p := range pm.players {
		if p != nil && p.CharID > 0 && !seen[p.CharID] {
			seen[p.CharID] = true
			out = append(out, p)
		}
	}
	for _, sess := range pm.sessions {
		if sess != nil && sess.player != nil && sess.player.CharID > 0 && !seen[sess.player.CharID] {
			seen[sess.player.CharID] = true
			out = append(out, sess.player)
		}
	}
	return out
}

// FindPlayerByCharID 按角色 ID 查找在线玩家
func (pm *PlayerManager) FindPlayerByCharID(charID int32) (*Player, bool) {
	if pm == nil || charID <= 0 {
		return nil, false
	}
	pm.mu.RLock()
	for _, p := range pm.players {
		if p != nil && p.CharID == charID {
			pm.mu.RUnlock()
			return p, true
		}
	}
	for _, sess := range pm.sessions {
		if sess != nil && sess.player != nil && sess.player.CharID == charID {
			p := sess.player
			pm.mu.RUnlock()
			return p, true
		}
	}
	pm.mu.RUnlock()
	return nil, false
}

// FindPlayerByName 按角色名查找在线玩家
func (pm *PlayerManager) FindPlayerByName(name string) (*Player, bool) {
	targetName := strings.TrimSpace(name)
	if pm == nil || targetName == "" {
		return nil, false
	}
	pm.mu.RLock()
	for _, p := range pm.players {
		if p != nil && p.Name == targetName {
			pm.mu.RUnlock()
			return p, true
		}
	}
	for _, sess := range pm.sessions {
		if sess != nil && sess.player != nil && sess.player.Name == targetName {
			p := sess.player
			pm.mu.RUnlock()
			return p, true
		}
	}
	pm.mu.RUnlock()
	return nil, false
}

// GetPlayer 按账号 ID 获取在线玩家
func (pm *PlayerManager) GetPlayer(accountID int64) (*Player, bool) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	p, ok := pm.players[accountID]
	return p, ok
}

type onlineEntryRef struct {
	accountID int64
	player    *Player
	session   *GameSession
}

func buildOnlineSnapshot(ref onlineEntryRef) (OnlinePlayerSnapshot, bool) {
	p := ref.player
	if p == nil && ref.session != nil {
		ref.session.mu.Lock()
		p = ref.session.player
		ref.session.mu.Unlock()
	}
	if p == nil {
		return OnlinePlayerSnapshot{}, false
	}

	snap := OnlinePlayerSnapshot{
		AccountID: ref.accountID,
	}

	p.RLock()
	if snap.AccountID == 0 {
		snap.AccountID = p.AccountID
	}
	snap.Username = p.Username
	snap.VipLevel = player.ClampVipLevel(p.VipLevel)
	snap.CharID = p.CharID
	snap.CharName = p.Name
	snap.SlotIndex = p.SlotIndex
	snap.Level = p.Level
	snap.Reincarnation = p.Reincarnation
	snap.SectCode = p.SectCode
	snap.RaceCode = p.RaceCode
	snap.Gender = p.Gender
	snap.MapID = p.MapID
	snap.X = p.X
	snap.Y = p.Y
	snap.LoginTime = p.LastLoginTime
	if p.Conn != nil && p.Conn.RemoteAddr() != nil {
		snap.RemoteAddr = p.Conn.RemoteAddr().String()
	}
	p.RUnlock()

	if ref.session != nil {
		ref.session.mu.Lock()
		if snap.Username == "" {
			snap.Username = ref.session.username
		}
		if snap.VipLevel == 0 && ref.session.vipLevel > 0 {
			snap.VipLevel = player.ClampVipLevel(ref.session.vipLevel)
		}
		if snap.RemoteAddr == "" && ref.session.conn != nil && ref.session.conn.RemoteAddr() != nil {
			snap.RemoteAddr = ref.session.conn.RemoteAddr().String()
		}
		if ref.session.scene != nil {
			snap.MapName = ref.session.scene.MapName
		}
		ref.session.mu.Unlock()
	}

	return snap, true
}

func (pm *PlayerManager) snapshotOnlineRefs() []onlineEntryRef {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	refs := make([]onlineEntryRef, 0, len(pm.players)+len(pm.sessions))
	seen := make(map[int64]struct{}, len(pm.players)+len(pm.sessions))
	for accID, p := range pm.players {
		if p != nil {
			seen[accID] = struct{}{}
			refs = append(refs, onlineEntryRef{accountID: accID, player: p, session: pm.sessions[accID]})
		}
	}
	for accID, sess := range pm.sessions {
		if sess == nil {
			continue
		}
		if _, ok := seen[accID]; ok {
			continue
		}
		refs = append(refs, onlineEntryRef{accountID: accID, session: sess})
	}
	return refs
}

func (pm *PlayerManager) snapshotUniqueSessions() []*GameSession {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	active := make([]*GameSession, 0, len(pm.sessions))
	seen := make(map[*GameSession]struct{}, len(pm.sessions))
	for _, sess := range pm.sessions {
		if sess == nil {
			continue
		}
		if _, dup := seen[sess]; dup {
			continue
		}
		seen[sess] = struct{}{}
		active = append(active, sess)
	}
	return active
}

// OnlineCount 返回当前去重后的在线账号数量
func (pm *PlayerManager) OnlineCount() int {
	if pm == nil {
		return 0
	}
	refs := pm.snapshotOnlineRefs()
	count := 0
	for _, ref := range refs {
		if ref.player != nil {
			count++
			continue
		}
		ref.session.mu.Lock()
		hasPlayer := ref.session.player != nil
		ref.session.mu.Unlock()
		if hasPlayer {
			count++
		}
	}
	return count
}

// SnapshotOnlinePlayers 返回所有在线玩家的只读快照（按账号 ID 升序）
func (pm *PlayerManager) SnapshotOnlinePlayers() []OnlinePlayerSnapshot {
	out := make([]OnlinePlayerSnapshot, 0)
	if pm == nil {
		return out
	}
	for _, ref := range pm.snapshotOnlineRefs() {
		if snap, ok := buildOnlineSnapshot(ref); ok {
			out = append(out, snap)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].AccountID < out[j].AccountID
	})
	return out
}

// GetOnlineSnapshot 获取指定账号的在线快照
func (pm *PlayerManager) GetOnlineSnapshot(accountID int64) (OnlinePlayerSnapshot, bool) {
	if pm == nil || accountID <= 0 {
		return OnlinePlayerSnapshot{}, false
	}
	pm.mu.RLock()
	ref := onlineEntryRef{
		accountID: accountID,
		player:    pm.players[accountID],
		session:   pm.sessions[accountID],
	}
	pm.mu.RUnlock()
	if ref.player == nil && ref.session == nil {
		return OnlinePlayerSnapshot{}, false
	}
	return buildOnlineSnapshot(ref)
}

// UpdateAccountVipLevel 同步更新在线账号及其角色的 VIP 等级
func (pm *PlayerManager) UpdateAccountVipLevel(accountID int64, vipLevel int8) {
	if pm == nil || accountID <= 0 {
		return
	}
	clamped := player.ClampVipLevel(vipLevel)
	pm.mu.RLock()
	p := pm.players[accountID]
	sess := pm.sessions[accountID]
	pm.mu.RUnlock()

	if p != nil {
		p.Lock()
		p.VipLevel = clamped
		p.Unlock()
	}
	if sess != nil {
		sess.mu.Lock()
		sess.vipLevel = clamped
		sess.mu.Unlock()
	}
}

// BroadcastNotice 向所有在线会话发送千里传音、顶部滚动条或飘字公告，返回实际触达人数
func (pm *PlayerManager) BroadcastNotice(message, mode string) int {
	msg := strings.TrimSpace(message)
	if pm == nil || msg == "" {
		return 0
	}
	sendMode := strings.ToLower(strings.TrimSpace(mode))
	if sendMode == "" {
		sendMode = "trumpet"
	}

	delivered := 0
	for _, sess := range pm.snapshotUniqueSessions() {
		if sess.closed.Load() {
			continue
		}
		sess.SendConfiguredNotice(msg, sendMode)
		delivered++
	}
	return delivered
}

// BroadcastPlayerTrumpet 向所有在线会话发送带 VIP 图标的玩家千里传音（顶部滚动条 + 综合频道）
func (pm *PlayerManager) BroadcastPlayerTrumpet(sender string, vipLevel int8, message string) int {
	msg := strings.TrimSpace(message)
	if pm == nil || msg == "" {
		return 0
	}

	delivered := 0
	for _, sess := range pm.snapshotUniqueSessions() {
		if sess.closed.Load() {
			continue
		}
		sess.SendPlayerTrumpetNotice(sender, vipLevel, msg)
		delivered++
	}
	return delivered
}

// NotifyNewMail 向在线收件角色推送未读邮件角标与新邮件提醒
func (pm *PlayerManager) NotifyNewMail(charID int32, senderName, title string, unreadCount int) bool {
	if pm == nil || charID <= 0 {
		return false
	}

	pm.mu.RLock()
	var target *GameSession
	for _, sess := range pm.sessions {
		if sess == nil || sess.closed.Load() {
			continue
		}
		if sess.player != nil && sess.player.CharID == charID {
			target = sess
			break
		}
	}
	pm.mu.RUnlock()

	if target == nil {
		return false
	}
	if unreadCount <= 0 {
		unreadCount = 1
	}
	sender := strings.TrimSpace(senderName)
	if sender == "" {
		sender = "系统"
	}
	_ = target.SendPacket(newMailBadgePacket(unreadCount))
	notify := "您收到来自 " + sender + " 的新信件《" + strings.TrimSpace(title) + "》"
	target.SendFloatingNotice(notify)
	target.SendSystemNotice(notify)
	return true
}

// KickAccountWithReason 向指定在线账号发送原因提示并安全存档踢下线
func (pm *PlayerManager) KickAccountWithReason(accountID int64, reason string) bool {
	if pm == nil || accountID <= 0 {
		return false
	}

	pm.mu.Lock()
	sess := pm.sessions[accountID]
	var conn net.Conn
	if sess != nil {
		delete(pm.sessions, accountID)
		delete(pm.players, accountID)
	} else if p := pm.players[accountID]; p != nil {
		conn = p.Conn
		delete(pm.players, accountID)
	}
	pm.mu.Unlock()

	if sess == nil && conn == nil {
		return false
	}
	if sess != nil {
		if msg := strings.TrimSpace(reason); msg != "" && !sess.closed.Load() {
			sess.SendFloatingNotice(msg)
			sess.SendSystemNotice(msg)
			sess.flushAndCloseConn()
		}
		sess.Close()
		return true
	}
	_ = conn.Close()
	return true
}

// KickAllWithReason 向所有在线玩家发送提示并安全存档踢下线，返回踢出人数
func (pm *PlayerManager) KickAllWithReason(reason string) int {
	if pm == nil {
		return 0
	}

	pm.mu.Lock()
	sessions := make([]*GameSession, 0, len(pm.sessions))
	conns := make([]net.Conn, 0)
	seenSess := make(map[*GameSession]struct{}, len(pm.sessions))
	for accID, sess := range pm.sessions {
		if sess != nil {
			if _, dup := seenSess[sess]; !dup {
				seenSess[sess] = struct{}{}
				sessions = append(sessions, sess)
			}
		} else if p := pm.players[accID]; p != nil && p.Conn != nil {
			conns = append(conns, p.Conn)
		}
	}
	for accID, p := range pm.players {
		if _, hasSess := pm.sessions[accID]; !hasSess && p != nil && p.Conn != nil {
			conns = append(conns, p.Conn)
		}
	}
	pm.sessions = make(map[int64]*GameSession)
	pm.players = make(map[int64]*Player)
	pm.mu.Unlock()

	msg := strings.TrimSpace(reason)
	kicked := 0
	for _, sess := range sessions {
		if msg != "" && !sess.closed.Load() {
			sess.SendFloatingNotice(msg)
			sess.SendSystemNotice(msg)
			sess.flushAndCloseConn()
		}
		sess.Close()
		kicked++
	}
	for _, conn := range conns {
		_ = conn.Close()
		kicked++
	}
	return kicked
}

// ClearAllOnlineTowerEntry 清空当前所有在线角色的当日副本进入记录并立即落盘
func (pm *PlayerManager) ClearAllOnlineTowerEntry() int {
	if pm == nil {
		return 0
	}
	cleared := 0
	for _, sess := range pm.snapshotUniqueSessions() {
		if sess == nil || sess.closed.Load() {
			continue
		}
		sess.mu.Lock()
		p := sess.player
		if p != nil && (p.TowerLastEntryAt > 0 || p.SixiangLastEntryAt > 0) {
			p.ResetTowerEntry()
			p.ResetSixiangEntry()
			_ = sess.SavePlayer()
			cleared++
		}
		sess.mu.Unlock()
	}
	return cleared
}

// ResetOnlinePlayerTowerEntry 清空指定在线角色的当日副本进入记录并立即落盘
func (pm *PlayerManager) ResetOnlinePlayerTowerEntry(charID int32) bool {
	if pm == nil || charID <= 0 {
		return false
	}
	for _, sess := range pm.snapshotUniqueSessions() {
		if sess == nil || sess.closed.Load() {
			continue
		}
		sess.mu.Lock()
		if sess.player != nil && sess.player.CharID == charID {
			sess.player.ResetTowerEntry()
			sess.player.ResetSixiangEntry()
			_ = sess.SavePlayer()
			sess.mu.Unlock()
			return true
		}
		sess.mu.Unlock()
	}
	return false
}
