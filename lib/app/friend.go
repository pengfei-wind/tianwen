package app

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"tw_wind/lib/protocol"
)

const (
	// 客户端上行好友子命令（OpCode 1019）
	friendCmdRequest     int8 = 10 // 发起加友请求
	friendCmdAccept      int8 = 11 // 同意加友请求
	friendCmdRemove      int8 = 14 // 断交或删除好友
	friendCmdRemoveTemp  int8 = 18 // 删除临时好友条目
	friendCmdReject      int8 = 20 // 拒绝加友请求
	friendCmdAddBlack    int8 = 29 // 加入黑名单
	friendCmdRemoveBlack int8 = 30 // 移出黑名单

	// 服务端下行好友子命令（OpCode 1019）
	friendPushAck          int8 = 0  // 解除客户端加友请求发起后的等待锁定
	friendPushRequest      int8 = 10 // 推送加友确认弹窗
	friendPushOnline       int8 = 12 // 好友上线通知
	friendPushOffline      int8 = 13 // 好友下线通知
	friendPushAddFriends   int8 = 15 // 添加或同步正式好友列表
	friendPushRemoveFriend int8 = 22 // 移除好友列表条目
	friendPushRemoveBlack  int8 = 30 // 移除黑名单列表条目
	friendPushAddBlack     int8 = 32 // 添加或同步黑名单列表
	friendPushIntimacy     int8 = 33 // 更新好友度

	// 好友系统容量与数值约束
	MaxFriends              = 100
	MaxBlacklist            = 50
	MaxFriendIntimacy int32 = 99999
	friendRequestTTL        = 2 * time.Minute
	friendGiftIntimacyDelta = int32(5)
	quickMatchMaxResults    = 3
)

type friendRequest struct {
	requesterID   int32
	requesterName string
	level         int8
	sectCode      int8
	createdAt     time.Time
}

type friendSyncEntry struct {
	charID   int32
	name     string
	online   bool
	level    int8
	intimacy int32
}

// FriendHub 管理在线玩家之间待处理的加友请求
type FriendHub struct {
	mu      sync.Mutex
	pending map[int32]map[int32]friendRequest
}

// GlobalFriendHub 全局加友请求中心
var GlobalFriendHub = NewFriendHub()

// NewFriendHub 创建空的好友请求中心
func NewFriendHub() *FriendHub {
	return &FriendHub{
		pending: make(map[int32]map[int32]friendRequest),
	}
}

// Reset 清空所有待处理加友请求，供测试隔离使用
func (h *FriendHub) Reset() {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pending = make(map[int32]map[int32]friendRequest)
}

func (h *FriendHub) pruneExpiredLocked(targetID int32, now time.Time) {
	reqs := h.pending[targetID]
	if len(reqs) == 0 {
		delete(h.pending, targetID)
		return
	}
	for reqID, req := range reqs {
		if now.Sub(req.createdAt) >= friendRequestTTL {
			delete(reqs, reqID)
		}
	}
	if len(reqs) == 0 {
		delete(h.pending, targetID)
	}
}

// AddRequest 登记加友请求，若同一对玩家之间已有未过期请求则返回 false
func (h *FriendHub) AddRequest(targetID int32, req friendRequest) bool {
	if h == nil || targetID <= 0 || req.requesterID <= 0 {
		return false
	}
	now := time.Now()
	if req.createdAt.IsZero() {
		req.createdAt = now
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	h.pruneExpiredLocked(targetID, now)

	reqs := h.pending[targetID]
	if reqs == nil {
		reqs = make(map[int32]friendRequest)
		h.pending[targetID] = reqs
	}
	if _, exists := reqs[req.requesterID]; exists {
		return false
	}
	reqs[req.requesterID] = req
	return true
}

// TakeRequest 消费并返回指定发起人的待处理加友请求
func (h *FriendHub) TakeRequest(targetID, requesterID int32) (friendRequest, bool) {
	if h == nil || targetID <= 0 || requesterID <= 0 {
		return friendRequest{}, false
	}
	now := time.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pruneExpiredLocked(targetID, now)

	reqs := h.pending[targetID]
	if reqs == nil {
		return friendRequest{}, false
	}
	req, ok := reqs[requesterID]
	if !ok {
		return friendRequest{}, false
	}
	delete(reqs, requesterID)
	if len(reqs) == 0 {
		delete(h.pending, targetID)
	}
	return req, true
}

// TakeRequestByName 在客户端未传发起人 ID 时按角色名匹配并消费请求
func (h *FriendHub) TakeRequestByName(targetID int32, requesterName string) (friendRequest, bool) {
	trimmed := strings.TrimSpace(requesterName)
	if h == nil || targetID <= 0 || trimmed == "" {
		return friendRequest{}, false
	}
	now := time.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pruneExpiredLocked(targetID, now)

	reqs := h.pending[targetID]
	if reqs == nil {
		return friendRequest{}, false
	}
	for reqID, req := range reqs {
		if req.requesterName == trimmed {
			delete(reqs, reqID)
			if len(reqs) == 0 {
				delete(h.pending, targetID)
			}
			return req, true
		}
	}
	return friendRequest{}, false
}

// ClearCharacter 移除与指定角色相关的全部待处理加友请求
func (h *FriendHub) ClearCharacter(charID int32) {
	if h == nil || charID <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.pending, charID)
	for targetID, reqs := range h.pending {
		if _, ok := reqs[charID]; ok {
			delete(reqs, charID)
			if len(reqs) == 0 {
				delete(h.pending, targetID)
			}
		}
	}
}

// HasFriend 判断角色是否已将目标加入正式好友列表
func (p *Player) HasFriend(charID int32) bool {
	if p == nil || charID <= 0 {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return containsCharID(p.Social.Friends, charID)
}

// HasBlocked 判断角色是否已将目标加入黑名单
func (p *Player) HasBlocked(charID int32) bool {
	if p == nil || charID <= 0 {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return containsCharID(p.Social.Blacklist, charID)
}

// GetFriendIntimacy 读取与指定好友的好友度
func (p *Player) GetFriendIntimacy(charID int32) int32 {
	if p == nil || charID <= 0 {
		return 0
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.Social.FriendIntimacy == nil {
		return 0
	}
	return p.Social.FriendIntimacy[charID]
}

// AddFriendEntry 添加正式好友并清理同 ID 的黑名单占位
func (p *Player) AddFriendEntry(charID int32) bool {
	if p == nil || charID <= 0 || charID == p.CharID {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if containsCharID(p.Social.Friends, charID) {
		return false
	}
	p.Social.Friends = append(p.Social.Friends, charID)
	if p.Social.FriendIntimacy == nil {
		p.Social.FriendIntimacy = make(map[int32]int32)
	}
	if _, ok := p.Social.FriendIntimacy[charID]; !ok {
		p.Social.FriendIntimacy[charID] = 0
	}
	return true
}

// RemoveFriendEntry 从正式好友列表移除目标并清除好友度记录
func (p *Player) RemoveFriendEntry(charID int32) bool {
	if p == nil || charID <= 0 {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !containsCharID(p.Social.Friends, charID) {
		return false
	}
	filtered := make([]int32, 0, len(p.Social.Friends))
	for _, id := range p.Social.Friends {
		if id != charID {
			filtered = append(filtered, id)
		}
	}
	p.Social.Friends = filtered
	if p.Social.FriendIntimacy != nil {
		delete(p.Social.FriendIntimacy, charID)
	}
	return true
}

// AddBlacklistEntry 将目标加入黑名单，若已存在则返回 false
func (p *Player) AddBlacklistEntry(charID int32) bool {
	if p == nil || charID <= 0 || charID == p.CharID {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if containsCharID(p.Social.Blacklist, charID) {
		return false
	}
	p.Social.Blacklist = append(p.Social.Blacklist, charID)
	return true
}

// RemoveBlacklistEntry 将目标移出黑名单
func (p *Player) RemoveBlacklistEntry(charID int32) bool {
	if p == nil || charID <= 0 {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !containsCharID(p.Social.Blacklist, charID) {
		return false
	}
	filtered := make([]int32, 0, len(p.Social.Blacklist))
	for _, id := range p.Social.Blacklist {
		if id != charID {
			filtered = append(filtered, id)
		}
	}
	p.Social.Blacklist = filtered
	return true
}

// AddFriendIntimacy 增加与正式好友的好友度，结果裁剪在 MaxFriendIntimacy 内
func (p *Player) AddFriendIntimacy(charID int32, delta int32) (int32, bool) {
	if p == nil || charID <= 0 || delta <= 0 {
		return 0, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !containsCharID(p.Social.Friends, charID) {
		return 0, false
	}
	if p.Social.FriendIntimacy == nil {
		p.Social.FriendIntimacy = make(map[int32]int32)
	}
	cur := p.Social.FriendIntimacy[charID]
	next := cur + delta
	if next > MaxFriendIntimacy {
		next = MaxFriendIntimacy
	}
	p.Social.FriendIntimacy[charID] = next
	return next, next != cur
}

func newFriendAckPacket() *protocol.Packet {
	return protocol.NewPacket(protocol.OpFriend).AddByte(friendPushAck)
}

func newFriendRequestPushPacket(reqID int32, reqName string, reqLevel, reqSect int8) *protocol.Packet {
	return protocol.NewPacket(protocol.OpFriend).
		AddByte(friendPushRequest).
		AddInt(reqID).
		AddString(reqName).
		AddShort(int16(reqLevel)).
		AddInt(int32(reqSect))
}

func newFriendOnlinePacket(charID int32, online bool) *protocol.Packet {
	sub := friendPushOffline
	if online {
		sub = friendPushOnline
	}
	return protocol.NewPacket(protocol.OpFriend).
		AddByte(sub).
		AddInt(charID)
}

// newFriendSyncPacket 构造好友或黑名单同步包
// 数量字段必须使用 TagByte 以匹配客户端 z.a:(I)B，在线标记必须使用 TagByte 以匹配 (t)afArray[2]，其余数值字段必须使用 TagInt1 匹配 (am)
func newFriendSyncPacket(subCmd int8, entries []friendSyncEntry) *protocol.Packet {
	if len(entries) > 127 {
		entries = entries[:127]
	}
	pkt := protocol.NewPacket(protocol.OpFriend).
		AddByte(subCmd).
		AddByte(int8(len(entries)))
	for _, e := range entries {
		onlineByte := int8(0)
		if e.online {
			onlineByte = 1
		}
		pkt.AddInt(e.charID).
			AddString(e.name).
			AddByte(onlineByte).
			AddInt(int32(e.level)).
			AddInt(e.intimacy)
	}
	return pkt
}

const friendSyncBatchSize = 50

func (s *GameSession) sendFriendSyncBatches(subCmd int8, entries []friendSyncEntry) {
	if s == nil || len(entries) == 0 {
		return
	}
	for start := 0; start < len(entries); start += friendSyncBatchSize {
		end := start + friendSyncBatchSize
		if end > len(entries) {
			end = len(entries)
		}
		_ = s.SendPacket(newFriendSyncPacket(subCmd, entries[start:end]))
	}
}

func newFriendRemovePacket(charID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpFriend).
		AddByte(friendPushRemoveFriend).
		AddInt(charID)
}

func newBlacklistRemovePacket(charID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpFriend).
		AddByte(friendPushRemoveBlack).
		AddInt(charID)
}

func newFriendIntimacyPacket(charID, intimacy int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpFriend).
		AddByte(friendPushIntimacy).
		AddInt(charID).
		AddInt(intimacy)
}

func findOnlineSessionByCharID(charID int32) *GameSession {
	if charID <= 0 {
		return nil
	}
	if sess, ok := GlobalSceneHub.GetSession(charID); ok && sess != nil && !sess.isClosed() {
		return sess
	}
	if OnlinePlayers != nil {
		OnlinePlayers.mu.RLock()
		for _, sess := range OnlinePlayers.sessions {
			if sess != nil && !sess.isClosed() && sess.player != nil && sess.player.CharID == charID {
				OnlinePlayers.mu.RUnlock()
				return sess
			}
		}
		OnlinePlayers.mu.RUnlock()
	}
	return nil
}

func findOnlineSessionByName(name string) *GameSession {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil
	}
	if entry, ok := GlobalSceneHub.FindEntryByName(trimmed); ok && entry.session != nil && !entry.session.isClosed() {
		return entry.session
	}
	if OnlinePlayers != nil {
		OnlinePlayers.mu.RLock()
		for _, sess := range OnlinePlayers.sessions {
			if sess != nil && !sess.isClosed() && sess.player != nil && sess.player.Name == trimmed {
				OnlinePlayers.mu.RUnlock()
				return sess
			}
		}
		OnlinePlayers.mu.RUnlock()
	}
	return nil
}

func listAllOnlineSessions(excludeCharID int32) []*GameSession {
	seen := make(map[*GameSession]bool)
	result := make([]*GameSession, 0)
	add := func(sess *GameSession) {
		if sess == nil || sess.isClosed() || seen[sess] {
			return
		}
		if sess.player == nil || (excludeCharID > 0 && sess.player.CharID == excludeCharID) {
			return
		}
		seen[sess] = true
		result = append(result, sess)
	}

	for _, entry := range GlobalSceneHub.ListAllEntries(excludeCharID) {
		add(entry.session)
	}
	if OnlinePlayers != nil {
		OnlinePlayers.mu.RLock()
		for _, sess := range OnlinePlayers.sessions {
			add(sess)
		}
		OnlinePlayers.mu.RUnlock()
	}
	return result
}

func (s *GameSession) sendFriendNotice(msg string) {
	if s == nil || msg == "" {
		return
	}
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)
}

// resolveOfflinePlayerMeta 从数据库查询离线角色的基础摘要
func resolveOfflinePlayerMeta(charID int32, charName string) (friendSyncEntry, bool) {
	if GlobalStore == nil {
		return friendSyncEntry{}, false
	}
	if charID > 0 {
		if rec, err := GlobalStore.GetCharacter(charID); err == nil && rec != nil {
			return friendSyncEntry{
				charID: rec.CharID,
				name:   rec.Name,
				level:  rec.Level,
			}, true
		}
	}
	trimmed := strings.TrimSpace(charName)
	if trimmed != "" {
		if rec, err := GlobalStore.GetCharacterByName(trimmed); err == nil && rec != nil {
			return friendSyncEntry{
				charID: rec.CharID,
				name:   rec.Name,
				level:  rec.Level,
			}, true
		}
	}
	return friendSyncEntry{}, false
}

func buildFriendEntryForPlayer(p *Player, online bool, intimacy int32) friendSyncEntry {
	if p == nil {
		return friendSyncEntry{}
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return friendSyncEntry{
		charID:   p.CharID,
		name:     p.Name,
		online:   online,
		level:    p.Level,
		intimacy: intimacy,
	}
}

func removeFriendFromOfflineRecord(targetID, selfID int32) {
	if GlobalStore == nil || targetID <= 0 || selfID <= 0 {
		return
	}
	rec, err := GlobalStore.GetCharacter(targetID)
	if err != nil || rec == nil {
		return
	}
	loaded, err := NewPlayerFromRecord(rec)
	if err != nil || loaded == nil {
		return
	}
	if !loaded.RemoveFriendEntry(selfID) {
		return
	}
	updated, err := loaded.ToRecord()
	if err != nil {
		return
	}
	_ = GlobalStore.SaveCharacter(updated)
}

func addFriendToOfflineRecord(targetID, selfID int32) {
	if GlobalStore == nil || targetID <= 0 || selfID <= 0 {
		return
	}
	rec, err := GlobalStore.GetCharacter(targetID)
	if err != nil || rec == nil {
		return
	}
	loaded, err := NewPlayerFromRecord(rec)
	if err != nil || loaded == nil {
		return
	}
	if loaded.HasBlocked(selfID) || len(loaded.Social.Friends) >= MaxFriends {
		return
	}
	if !loaded.AddFriendEntry(selfID) {
		return
	}
	updated, err := loaded.ToRecord()
	if err != nil {
		return
	}
	_ = GlobalStore.SaveCharacter(updated)
}

// handleFriendPacket 分发客户端好友系统请求（OpCode 1019）
func (s *GameSession) handleFriendPacket(pkt *protocol.Packet) {
	if pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	s.mu.Lock()
	if s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()

	subVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	subCmd := int8(subVal)

	targetID := int32(0)
	if len(pkt.Elements) >= 2 {
		if idVal, ok := pkt.GetInteger(1); ok {
			targetID = int32(idVal)
		}
	}
	targetName := ""
	if len(pkt.Elements) >= 3 {
		if name, ok := pkt.GetString(2); ok {
			targetName = strings.TrimSpace(name)
		}
	}

	switch subCmd {
	case friendCmdRequest:
		s.handleFriendRequest(targetID, targetName)
	case friendCmdAccept:
		s.handleFriendAccept(targetID, targetName)
	case friendCmdReject:
		s.handleFriendReject(targetID, targetName)
	case friendCmdRemove:
		s.handleFriendRemove(targetID, targetName)
	case friendCmdRemoveTemp:
		s.sendFriendNotice("已移除临时好友记录")
	case friendCmdAddBlack:
		s.handleFriendAddBlacklist(targetID, targetName)
	case friendCmdRemoveBlack:
		s.handleFriendRemoveBlacklist(targetID, targetName)
	}
}

// handleFriendRequest 处理发起加友请求，无论成败都回发 Ack 解除客户端等待状态
func (s *GameSession) handleFriendRequest(targetID int32, targetName string) {
	if s == nil {
		return
	}
	defer func() {
		_ = s.SendPacket(newFriendAckPacket())
	}()

	s.mu.Lock()
	if s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	selfPlayer := s.player
	selfID := selfPlayer.CharID
	selfName := selfPlayer.Name
	selfLevel := selfPlayer.Level
	selfSect := selfPlayer.SectCode
	s.mu.Unlock()

	if (targetID > 0 && targetID == selfID) || (targetName != "" && targetName == selfName) {
		s.sendFriendNotice("您现在操作的是自己！")
		return
	}

	var targetSess *GameSession
	if targetID > 0 {
		targetSess = findOnlineSessionByCharID(targetID)
	}
	if targetSess == nil && targetName != "" {
		targetSess = findOnlineSessionByName(targetName)
	}
	if targetSess == nil {
		if _, exists := resolveOfflinePlayerMeta(targetID, targetName); exists {
			s.sendFriendNotice("对方不在线，无法发送好友请求")
		} else {
			s.sendFriendNotice("目标不存在！")
		}
		return
	}
	if targetSess == s {
		s.sendFriendNotice("您现在操作的是自己！")
		return
	}

	targetSess.mu.Lock()
	if targetSess.stage != StageInWorld || targetSess.player == nil {
		targetSess.mu.Unlock()
		s.sendFriendNotice("对方不在线，无法发送好友请求")
		return
	}
	tPlayer := targetSess.player
	tID := tPlayer.CharID
	tName := tPlayer.Name
	tReject := tPlayer.Social.RejectFriendAdd
	tFriendCount := len(tPlayer.Social.Friends)
	tBlockedSelf := tPlayer.HasBlocked(selfID)
	targetSess.mu.Unlock()

	if selfPlayer.HasFriend(tID) {
		s.sendFriendNotice(fmt.Sprintf("【%s】已在您的好友列表中", tName))
		return
	}
	if selfPlayer.HasBlocked(tID) {
		s.sendFriendNotice(fmt.Sprintf("请先将【%s】移出黑名单后再加好友", tName))
		return
	}
	if tBlockedSelf {
		s.sendFriendNotice("对方已拒绝添加好友")
		return
	}
	if tReject {
		s.sendFriendNotice(fmt.Sprintf("【%s】当前已关闭加友请求", tName))
		return
	}

	selfPlayer.mu.RLock()
	selfFriendCount := len(selfPlayer.Social.Friends)
	selfPlayer.mu.RUnlock()
	if selfFriendCount >= MaxFriends {
		s.sendFriendNotice("您的好友数量已达上限")
		return
	}
	if tFriendCount >= MaxFriends {
		s.sendFriendNotice("对方好友数量已达上限")
		return
	}

	req := friendRequest{
		requesterID:   selfID,
		requesterName: selfName,
		level:         selfLevel,
		sectCode:      selfSect,
		createdAt:     time.Now(),
	}
	if !GlobalFriendHub.AddRequest(tID, req) {
		s.sendFriendNotice(fmt.Sprintf("已向【%s】发送过好友请求，请耐心等待", tName))
		return
	}

	_ = targetSess.SendPacket(newFriendRequestPushPacket(selfID, selfName, selfLevel, selfSect))
	s.sendFriendNotice(fmt.Sprintf("已向【%s】发送加为好友请求，请等待对方确认", tName))
}

// handleFriendAccept 处理同意加友请求，在线双方按会话顺序加锁建立双向好友
func (s *GameSession) handleFriendAccept(requesterID int32, requesterName string) {
	s.mu.Lock()
	if s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	selfID := s.player.CharID
	s.mu.Unlock()

	var (
		req friendRequest
		ok  bool
	)
	if requesterID > 0 {
		req, ok = GlobalFriendHub.TakeRequest(selfID, requesterID)
	} else {
		req, ok = GlobalFriendHub.TakeRequestByName(selfID, requesterName)
	}
	if !ok {
		s.sendFriendNotice("好友请求已过期或不存在")
		return
	}

	reqSess := findOnlineSessionByCharID(req.requesterID)
	if reqSess != nil && reqSess != s {
		locked := lockSessionsInOrderSlice([]*GameSession{s, reqSess})
		if s.isClosed() || s.stage != StageInWorld || s.player == nil {
			unlockSessionsInOrderSlice(locked)
			return
		}
		if reqSess.isClosed() || reqSess.stage != StageInWorld || reqSess.player == nil || reqSess.player.CharID != req.requesterID {
			unlockSessionsInOrderSlice(locked)
			reqSess = nil
		} else {
			selfPlayer := s.player
			reqPlayer := reqSess.player
			if selfPlayer.HasBlocked(reqPlayer.CharID) || reqPlayer.HasBlocked(selfPlayer.CharID) {
				unlockSessionsInOrderSlice(locked)
				s.sendFriendNotice("无法与黑名单中的玩家结为好友")
				return
			}
			if len(selfPlayer.Social.Friends) >= MaxFriends && !selfPlayer.HasFriend(reqPlayer.CharID) {
				unlockSessionsInOrderSlice(locked)
				s.sendFriendNotice("您的好友数量已达上限")
				reqSess.sendFriendNotice(fmt.Sprintf("【%s】的好友数量已达上限", selfPlayer.Name))
				return
			}
			if len(reqPlayer.Social.Friends) >= MaxFriends && !reqPlayer.HasFriend(selfPlayer.CharID) {
				unlockSessionsInOrderSlice(locked)
				s.sendFriendNotice("对方好友数量已达上限")
				reqSess.sendFriendNotice("您的好友数量已达上限")
				return
			}

			selfAdded := selfPlayer.AddFriendEntry(reqPlayer.CharID)
			reqAdded := reqPlayer.AddFriendEntry(selfPlayer.CharID)
			if selfAdded {
				_ = s.SavePlayer()
			}
			if reqAdded {
				_ = reqSess.SavePlayer()
			}

			selfName := selfPlayer.Name
			reqName := reqPlayer.Name
			entryForSelf := buildFriendEntryForPlayer(reqPlayer, true, selfPlayer.GetFriendIntimacy(reqPlayer.CharID))
			entryForReq := buildFriendEntryForPlayer(selfPlayer, true, reqPlayer.GetFriendIntimacy(selfPlayer.CharID))
			unlockSessionsInOrderSlice(locked)

			if selfAdded {
				_ = s.SendPacket(newFriendSyncPacket(friendPushAddFriends, []friendSyncEntry{entryForSelf}))
			}
			if reqAdded {
				_ = reqSess.SendPacket(newFriendSyncPacket(friendPushAddFriends, []friendSyncEntry{entryForReq}))
			}
			s.sendFriendNotice(fmt.Sprintf("已与【%s】结为好友！", reqName))
			reqSess.sendFriendNotice(fmt.Sprintf("【%s】已同意您的好友请求，你们现在是好友了！", selfName))
			return
		}
	}

	s.mu.Lock()
	if s.isClosed() || s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	if s.player.HasBlocked(req.requesterID) {
		s.mu.Unlock()
		s.sendFriendNotice("无法与黑名单中的玩家结为好友")
		return
	}
	if len(s.player.Social.Friends) >= MaxFriends && !s.player.HasFriend(req.requesterID) {
		s.mu.Unlock()
		s.sendFriendNotice("您的好友数量已达上限")
		return
	}
	added := s.player.AddFriendEntry(req.requesterID)
	if added {
		_ = s.SavePlayer()
	}
	selfID = s.player.CharID
	intimacy := s.player.GetFriendIntimacy(req.requesterID)
	s.mu.Unlock()

	addFriendToOfflineRecord(req.requesterID, selfID)

	entry := friendSyncEntry{
		charID:   req.requesterID,
		name:     req.requesterName,
		online:   false,
		level:    req.level,
		intimacy: intimacy,
	}
	if meta, ok := resolveOfflinePlayerMeta(req.requesterID, req.requesterName); ok {
		entry.name = meta.name
		entry.level = meta.level
	}
	if added {
		_ = s.SendPacket(newFriendSyncPacket(friendPushAddFriends, []friendSyncEntry{entry}))
	}
	s.sendFriendNotice(fmt.Sprintf("已与【%s】结为好友！", entry.name))
}

// handleFriendReject 处理拒绝加友请求
func (s *GameSession) handleFriendReject(requesterID int32, requesterName string) {
	s.mu.Lock()
	if s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	selfID := s.player.CharID
	selfName := s.player.Name
	s.mu.Unlock()

	var (
		req friendRequest
		ok  bool
	)
	if requesterID > 0 {
		req, ok = GlobalFriendHub.TakeRequest(selfID, requesterID)
	} else {
		req, ok = GlobalFriendHub.TakeRequestByName(selfID, requesterName)
	}
	if !ok {
		return
	}

	s.sendFriendNotice(fmt.Sprintf("已拒绝【%s】的好友请求", req.requesterName))
	if reqSess := findOnlineSessionByCharID(req.requesterID); reqSess != nil && reqSess != s {
		reqSess.sendFriendNotice(fmt.Sprintf("【%s】拒绝了您的好友请求", selfName))
	}
}

func resolveSocialTargetID(targetID int32, targetName string) (int32, string, *GameSession) {
	var sess *GameSession
	if targetID > 0 {
		sess = findOnlineSessionByCharID(targetID)
	}
	if sess == nil && targetName != "" {
		sess = findOnlineSessionByName(targetName)
	}
	if sess != nil && sess.player != nil {
		sess.player.mu.RLock()
		id, name := sess.player.CharID, sess.player.Name
		sess.player.mu.RUnlock()
		return id, name, sess
	}
	if meta, ok := resolveOfflinePlayerMeta(targetID, targetName); ok {
		return meta.charID, meta.name, nil
	}
	return targetID, targetName, nil
}

// handleFriendRemove 处理断交与双向删除好友
func (s *GameSession) handleFriendRemove(targetID int32, targetName string) {
	resolvedID, resolvedName, targetSess := resolveSocialTargetID(targetID, targetName)
	if resolvedID <= 0 {
		s.sendFriendNotice("目标不存在！")
		return
	}

	if targetSess != nil && targetSess != s {
		locked := lockSessionsInOrderSlice([]*GameSession{s, targetSess})
		if s.isClosed() || s.stage != StageInWorld || s.player == nil {
			unlockSessionsInOrderSlice(locked)
			return
		}
		selfPlayer := s.player
		selfID := selfPlayer.CharID
		selfName := selfPlayer.Name

		selfRemoved := selfPlayer.RemoveFriendEntry(resolvedID)
		targetRemoved := false
		if !targetSess.isClosed() && targetSess.stage == StageInWorld && targetSess.player != nil && targetSess.player.CharID == resolvedID {
			if resolvedName == "" {
				resolvedName = targetSess.player.Name
			}
			targetRemoved = targetSess.player.RemoveFriendEntry(selfID)
			if targetRemoved {
				_ = targetSess.SavePlayer()
			}
		}
		if selfRemoved {
			_ = s.SavePlayer()
		}
		unlockSessionsInOrderSlice(locked)

		if selfRemoved {
			_ = s.SendPacket(newFriendRemovePacket(resolvedID))
			if resolvedName == "" {
				resolvedName = fmt.Sprintf("ID:%d", resolvedID)
			}
			s.sendFriendNotice(fmt.Sprintf("已与【%s】断交", resolvedName))
		} else {
			s.sendFriendNotice("对方不在您的好友列表中")
		}
		if targetRemoved {
			_ = targetSess.SendPacket(newFriendRemovePacket(selfID))
			targetSess.sendFriendNotice(fmt.Sprintf("【%s】已与您解除好友关系", selfName))
		}
		return
	}

	s.mu.Lock()
	if s.isClosed() || s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	selfID := s.player.CharID
	removed := s.player.RemoveFriendEntry(resolvedID)
	if removed {
		_ = s.SavePlayer()
	}
	s.mu.Unlock()

	if !removed {
		s.sendFriendNotice("对方不在您的好友列表中")
		return
	}
	removeFriendFromOfflineRecord(resolvedID, selfID)
	_ = s.SendPacket(newFriendRemovePacket(resolvedID))
	if resolvedName == "" {
		resolvedName = fmt.Sprintf("ID:%d", resolvedID)
	}
	s.sendFriendNotice(fmt.Sprintf("已与【%s】断交", resolvedName))
}

// handleFriendAddBlacklist 处理加入黑名单，若原先为好友则同步解除双方好友关系
func (s *GameSession) handleFriendAddBlacklist(targetID int32, targetName string) {
	resolvedID, resolvedName, targetSess := resolveSocialTargetID(targetID, targetName)
	if resolvedID <= 0 {
		s.sendFriendNotice("目标不存在！")
		return
	}

	s.mu.Lock()
	if s.isClosed() || s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	if resolvedID == s.player.CharID {
		s.mu.Unlock()
		s.sendFriendNotice("您现在操作的是自己！")
		return
	}
	if s.player.HasBlocked(resolvedID) {
		s.mu.Unlock()
		if resolvedName == "" {
			resolvedName = fmt.Sprintf("ID:%d", resolvedID)
		}
		s.sendFriendNotice(fmt.Sprintf("【%s】已在您的黑名单中", resolvedName))
		return
	}
	if len(s.player.Social.Blacklist) >= MaxBlacklist {
		s.mu.Unlock()
		s.sendFriendNotice("黑名单人数已达上限")
		return
	}
	s.mu.Unlock()

	var (
		selfFriendRemoved   bool
		targetFriendRemoved bool
		blackEntry          friendSyncEntry
		selfID              int32
		selfName            string
	)

	if targetSess != nil && targetSess != s {
		locked := lockSessionsInOrderSlice([]*GameSession{s, targetSess})
		if s.isClosed() || s.stage != StageInWorld || s.player == nil {
			unlockSessionsInOrderSlice(locked)
			return
		}
		selfPlayer := s.player
		selfID = selfPlayer.CharID
		selfName = selfPlayer.Name
		if selfPlayer.HasBlocked(resolvedID) {
			unlockSessionsInOrderSlice(locked)
			return
		}
		selfFriendRemoved = selfPlayer.RemoveFriendEntry(resolvedID)
		selfPlayer.AddBlacklistEntry(resolvedID)
		_ = s.SavePlayer()

		if !targetSess.isClosed() && targetSess.stage == StageInWorld && targetSess.player != nil && targetSess.player.CharID == resolvedID {
			blackEntry = buildFriendEntryForPlayer(targetSess.player, true, 0)
			targetFriendRemoved = targetSess.player.RemoveFriendEntry(selfID)
			if targetFriendRemoved {
				_ = targetSess.SavePlayer()
			}
		} else {
			blackEntry = friendSyncEntry{charID: resolvedID, name: resolvedName}
		}
		unlockSessionsInOrderSlice(locked)

		if selfFriendRemoved {
			_ = s.SendPacket(newFriendRemovePacket(resolvedID))
		}
		if targetFriendRemoved {
			_ = targetSess.SendPacket(newFriendRemovePacket(selfID))
			targetSess.sendFriendNotice(fmt.Sprintf("【%s】已与您解除好友关系", selfName))
		}
	} else {
		meta, exists := resolveOfflinePlayerMeta(resolvedID, resolvedName)
		if !exists {
			s.sendFriendNotice("目标不存在！")
			return
		}
		blackEntry = meta
		s.mu.Lock()
		if s.isClosed() || s.stage != StageInWorld || s.player == nil {
			s.mu.Unlock()
			return
		}
		selfID = s.player.CharID
		if s.player.HasBlocked(meta.charID) {
			s.mu.Unlock()
			s.sendFriendNotice(fmt.Sprintf("【%s】已在您的黑名单中", meta.name))
			return
		}
		selfFriendRemoved = s.player.RemoveFriendEntry(meta.charID)
		s.player.AddBlacklistEntry(meta.charID)
		_ = s.SavePlayer()
		s.mu.Unlock()

		if selfFriendRemoved {
			_ = s.SendPacket(newFriendRemovePacket(meta.charID))
			removeFriendFromOfflineRecord(meta.charID, selfID)
		}
	}

	_ = s.SendPacket(newFriendSyncPacket(friendPushAddBlack, []friendSyncEntry{blackEntry}))
	s.sendFriendNotice(fmt.Sprintf("已将【%s】加入黑名单", blackEntry.name))
}

// handleFriendRemoveBlacklist 处理移出黑名单
func (s *GameSession) handleFriendRemoveBlacklist(targetID int32, targetName string) {
	resolvedID, resolvedName, _ := resolveSocialTargetID(targetID, targetName)
	if resolvedID <= 0 {
		s.sendFriendNotice("目标不存在！")
		return
	}

	s.mu.Lock()
	if s.isClosed() || s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	removed := s.player.RemoveBlacklistEntry(resolvedID)
	if removed {
		_ = s.SavePlayer()
	}
	s.mu.Unlock()

	if !removed {
		s.sendFriendNotice("对方不在您的黑名单中")
		return
	}
	_ = s.SendPacket(newBlacklistRemovePacket(resolvedID))
	if resolvedName == "" {
		resolvedName = fmt.Sprintf("ID:%d", resolvedID)
	}
	s.sendFriendNotice(fmt.Sprintf("已将【%s】移出黑名单", resolvedName))
}

func (s *GameSession) resolveSyncEntries(ids []int32, includeIntimacy bool) []friendSyncEntry {
	if s == nil || s.player == nil || len(ids) == 0 {
		return nil
	}
	entries := make([]friendSyncEntry, 0, len(ids))
	seen := make(map[int32]bool, len(ids))
	for _, cid := range ids {
		if cid <= 0 || seen[cid] {
			continue
		}
		seen[cid] = true
		intimacy := int32(0)
		if includeIntimacy {
			intimacy = s.player.GetFriendIntimacy(cid)
		}
		if onlineSess := findOnlineSessionByCharID(cid); onlineSess != nil && onlineSess.player != nil {
			entries = append(entries, buildFriendEntryForPlayer(onlineSess.player, true, intimacy))
			continue
		}
		if onlinePlayer, ok := OnlinePlayers.FindPlayerByCharID(cid); ok && onlinePlayer != nil {
			entries = append(entries, buildFriendEntryForPlayer(onlinePlayer, true, intimacy))
			continue
		}
		if meta, ok := resolveOfflinePlayerMeta(cid, ""); ok {
			meta.online = false
			meta.intimacy = intimacy
			entries = append(entries, meta)
		}
	}
	return entries
}

// syncFriendsAndBlacklistOnLogin 在地图加载完成时同步好友与黑名单列表及实时在线状态
func (s *GameSession) syncFriendsAndBlacklistOnLogin() {
	if s == nil || s.player == nil {
		return
	}
	s.player.mu.RLock()
	friendIDs := append([]int32(nil), s.player.Social.Friends...)
	blackIDs := append([]int32(nil), s.player.Social.Blacklist...)
	s.player.mu.RUnlock()

	if friendEntries := s.resolveSyncEntries(friendIDs, true); len(friendEntries) > 0 {
		s.sendFriendSyncBatches(friendPushAddFriends, friendEntries)
	}
	if blackEntries := s.resolveSyncEntries(blackIDs, false); len(blackEntries) > 0 {
		s.sendFriendSyncBatches(friendPushAddBlack, blackEntries)
	}
}

// notifyFriendsOnlineStatus 向在线好友推送状态变更并在综合频道发送上下线提示
func notifyFriendsOnlineStatus(charID int32, charName string, online bool) {
	if charID <= 0 {
		return
	}
	statusPkt := newFriendOnlinePacket(charID, online)
	noticeMsg := ""
	if charName != "" {
		if online {
			noticeMsg = fmt.Sprintf("你的好友%s进入游戏。", charName)
		} else {
			noticeMsg = fmt.Sprintf("你的好友%s离开游戏。", charName)
		}
	}
	for _, sess := range listAllOnlineSessions(charID) {
		if sess.player == nil || !sess.player.HasFriend(charID) {
			continue
		}
		_ = sess.SendPacket(statusPkt)
		if noticeMsg != "" {
			sess.SendPrivateSystemNotice("", noticeMsg)
		}
	}
}

// handleQuickMatchFriends 处理菜单一键征友（Form 1608 资源 288000）
func (s *GameSession) handleQuickMatchFriends() {
	if s == nil || s.player == nil {
		return
	}
	selfID := s.player.CharID
	candidates := make([]string, 0, quickMatchMaxResults)
	for _, sess := range listAllOnlineSessions(selfID) {
		if sess.player == nil {
			continue
		}
		other := sess.player
		other.mu.RLock()
		oID := other.CharID
		oName := other.Name
		oLevel := other.Level
		oReject := other.Social.RejectFriendAdd
		other.mu.RUnlock()
		if oID <= 0 || oID == selfID || oReject {
			continue
		}
		if s.player.HasFriend(oID) || s.player.HasBlocked(oID) || other.HasBlocked(selfID) {
			continue
		}
		candidates = append(candidates, fmt.Sprintf("%s(%d级)", oName, oLevel))
		if len(candidates) >= quickMatchMaxResults {
			break
		}
	}
	if len(candidates) == 0 {
		s.sendFriendNotice("当前暂无可推荐的在线仙友")
		return
	}
	s.sendFriendNotice("推荐仙友：" + strings.Join(candidates, "、"))
}
