package app

import (
	"log"
	"net"
	"strings"
	"sync"
)

// PlayerManager 在线玩家与会话表
type PlayerManager struct {
	mu       sync.RWMutex
	players  map[int64]*Player
	sessions map[int64]*GameSession
}

var OnlinePlayers = &PlayerManager{
	players:  make(map[int64]*Player),
	sessions: make(map[int64]*GameSession),
}

// OnPlayerLogin 登记在线角色，若同账号已有旧连接则断开旧连接
func (pm *PlayerManager) OnPlayerLogin(accountID int64, newPlayer *Player) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if oldPlayer, exists := pm.players[accountID]; exists && oldPlayer != nil {
		if oldPlayer.Conn != nil {
			log.Printf("[player_mgr] 账号 %d 顶号，断开旧连接: %s", accountID, oldPlayer.Conn.RemoteAddr())
			_ = oldPlayer.Conn.Close()
		}
	}

	pm.players[accountID] = newPlayer
	log.Printf("[player_mgr] 账号 %d 上线: %s (%s-%s Lv.%d)",
		accountID, newPlayer.Name, newPlayer.RaceName(), newPlayer.SectName(), newPlayer.Level)
}

// OnPlayerLogout 移除账号的在线记录
func (pm *PlayerManager) OnPlayerLogout(accountID int64) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	delete(pm.players, accountID)
	delete(pm.sessions, accountID)
	log.Printf("[player_mgr] 账号 %d 下线", accountID)
}

// KickExistingSession 断开同账号已有会话并等待其存档结束
func (pm *PlayerManager) KickExistingSession(accountID int64, current *GameSession) {
	if accountID <= 0 {
		return
	}
	pm.mu.Lock()
	oldSession := pm.sessions[accountID]
	var oldConn net.Conn
	if oldSession != nil && oldSession != current {
		delete(pm.sessions, accountID)
		delete(pm.players, accountID)
	} else if oldSession == nil {
		if oldPlayer, ok := pm.players[accountID]; ok && oldPlayer != nil && oldPlayer.Conn != nil && (current == nil || oldPlayer.Conn != current.conn) {
			oldConn = oldPlayer.Conn
			delete(pm.players, accountID)
		}
	}
	pm.mu.Unlock()

	if oldSession != nil && oldSession != current {
		log.Printf("[player_mgr] 账号 %d 顶号，关闭旧会话", accountID)
		oldSession.Close()
		return
	}
	if oldConn != nil {
		_ = oldConn.Close()
	}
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
