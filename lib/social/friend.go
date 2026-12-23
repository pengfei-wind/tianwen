package social

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"tw_wind/lib/player"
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
	friendRequestTTL        = 2 * time.Minute
	friendGiftIntimacyDelta       = int32(5)
	quickMatchMaxResults          = 3
)

type friendRequest struct {
	requesterID   int32
	requesterName string
	level         int8
	sectCode      int8
	createdAt     time.Time
}

type FriendSyncEntry struct {
	CharID   int32
	Name     string
	Online   bool
	Level    int8
	Intimacy int32
}

// FriendHub 管理在线玩家之间待处理的加友请求
type FriendHub struct {
	mu      sync.Mutex
	pending map[int32]map[int32]friendRequest
}

// e.Friend 全局加友请求中心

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
func newFriendSyncPacket(subCmd int8, entries []FriendSyncEntry) *protocol.Packet {
	if len(entries) > 127 {
		entries = entries[:127]
	}
	pkt := protocol.NewPacket(protocol.OpFriend).
		AddByte(subCmd).
		AddByte(int8(len(entries)))
	for _, e := range entries {
		onlineByte := int8(0)
		if e.Online {
			onlineByte = 1
		}
		pkt.AddInt(e.CharID).
			AddString(e.Name).
			AddByte(onlineByte).
			AddInt(int32(e.Level)).
			AddInt(e.Intimacy)
	}
	return pkt
}

const friendSyncBatchSize = 50

func (e *Env[S]) sendFriendSyncBatches(s S, subCmd int8, entries []FriendSyncEntry) {
	if s.IsNil() || len(entries) == 0 {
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

func (e *Env[S]) findOnlineSessionByCharID(charID int32) S {
	var zero S
	if charID <= 0 {
		return zero
	}
	if sess, ok := e.Scene.GetSession(charID); ok && !sess.IsNil() && !sess.IsClosed() {
		return sess
	}
	if e.FindOnlineByCharID != nil {
		if sess, ok := e.FindOnlineByCharID(charID); ok && !sess.IsNil() && !sess.IsClosed() {
			return sess
		}
	}
	return zero
}

func (e *Env[S]) findOnlineSessionByName(name string) S {
	var zero S
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return zero
	}
	if entry, ok := e.Scene.FindEntryByName(trimmed); ok && !entry.session.IsNil() && !entry.session.IsClosed() {
		return entry.session
	}
	if e.FindOnlineByName != nil {
		if sess, ok := e.FindOnlineByName(trimmed); ok && !sess.IsNil() && !sess.IsClosed() {
			return sess
		}
	}
	return zero
}

func (e *Env[S]) listAllOnlineSessions(excludeCharID int32) []S {
	seen := make(map[S]bool)
	result := make([]S, 0)
	add := func(sess S) {
		if sess.IsNil() || sess.IsClosed() || seen[sess] {
			return
		}
		if sess.Player() == nil || (excludeCharID > 0 && sess.Player().CharID == excludeCharID) {
			return
		}
		seen[sess] = true
		result = append(result, sess)
	}

	for _, entry := range e.Scene.ListAllEntries(excludeCharID) {
		add(entry.session)
	}
	if e.ListOnlineSessions != nil {
		for _, sess := range e.ListOnlineSessions() {
			add(sess)
		}
	}
	return result
}

func (e *Env[S]) sendFriendNotice(s S, msg string) {
	if s.IsNil() || msg == "" {
		return
	}
	e.SendFloatingNotice(s, msg)
	s.SendSystemNotice(msg)
}

// resolveOfflinePlayerMeta 从数据库查询离线角色的基础摘要
func (e *Env[S]) resolveOfflinePlayerMeta(charID int32, charName string) (FriendSyncEntry, bool) {
	st := e.store()
	if st == nil {
		return FriendSyncEntry{}, false
	}
	if charID > 0 {
		if rec, err := st.GetCharacter(charID); err == nil && rec != nil {
			return FriendSyncEntry{
				CharID: rec.CharID,
				Name:   rec.Name,
				Level:  rec.Level,
			}, true
		}
	}
	trimmed := strings.TrimSpace(charName)
	if trimmed != "" {
		if rec, err := st.GetCharacterByName(trimmed); err == nil && rec != nil {
			return FriendSyncEntry{
				CharID: rec.CharID,
				Name:   rec.Name,
				Level:  rec.Level,
			}, true
		}
	}
	return FriendSyncEntry{}, false
}

// BuildFriendEntryForPlayer 从角色实体构建好友同步条目
func BuildFriendEntryForPlayer(p *player.Player, online bool, intimacy int32) FriendSyncEntry {
	if p == nil {
		return FriendSyncEntry{}
	}
	p.RLock()
	defer p.RUnlock()
	return FriendSyncEntry{
		CharID:   p.CharID,
		Name:     p.Name,
		Online:   online,
		Level:    p.Level,
		Intimacy: intimacy,
	}
}

// RemoveFriendFromOfflineRecord 从离线角色存档中移除单向好友记录
func (e *Env[S]) RemoveFriendFromOfflineRecord(targetID, selfID int32) {
	st := e.store()
	if st == nil || targetID <= 0 || selfID <= 0 {
		return
	}
	rec, err := st.GetCharacter(targetID)
	if err != nil || rec == nil {
		return
	}
	loaded, err := player.NewPlayerFromRecord(rec)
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
	_ = st.SaveCharacter(updated)
}

func (e *Env[S]) addFriendToOfflineRecord(targetID, selfID int32) {
	st := e.store()
	if st == nil || targetID <= 0 || selfID <= 0 {
		return
	}
	rec, err := st.GetCharacter(targetID)
	if err != nil || rec == nil {
		return
	}
	loaded, err := player.NewPlayerFromRecord(rec)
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
	_ = st.SaveCharacter(updated)
}

// handleFriendPacket 分发客户端好友系统请求（OpCode 1019）
func (e *Env[S]) handleFriendPacket(s S, pkt *protocol.Packet) {
	if pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	s.SessionLock()
	if !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	s.SessionUnlock()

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
		e.handleFriendRequest(s, targetID, targetName)
	case friendCmdAccept:
		e.handleFriendAccept(s, targetID, targetName)
	case friendCmdReject:
		e.handleFriendReject(s, targetID, targetName)
	case friendCmdRemove:
		e.handleFriendRemove(s, targetID, targetName)
	case friendCmdRemoveTemp:
		e.sendFriendNotice(s, "已移除临时好友记录")
	case friendCmdAddBlack:
		e.handleFriendAddBlacklist(s, targetID, targetName)
	case friendCmdRemoveBlack:
		e.handleFriendRemoveBlacklist(s, targetID, targetName)
	}
}

// handleFriendRequest 处理发起加友请求，无论成败都回发 Ack 解除客户端等待状态
func (e *Env[S]) handleFriendRequest(s S, targetID int32, targetName string) {
	if s.IsNil() {
		return
	}
	defer func() {
		_ = s.SendPacket(newFriendAckPacket())
	}()

	s.SessionLock()
	if !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	selfPlayer := s.Player()
	selfID := selfPlayer.CharID
	selfName := selfPlayer.Name
	selfLevel := selfPlayer.Level
	selfSect := selfPlayer.SectCode
	s.SessionUnlock()

	if (targetID > 0 && targetID == selfID) || (targetName != "" && targetName == selfName) {
		e.sendFriendNotice(s, "您现在操作的是自己！")
		return
	}

	var targetSess S
	if targetID > 0 {
		targetSess = e.findOnlineSessionByCharID(targetID)
	}
	if targetSess.IsNil() && targetName != "" {
		targetSess = e.findOnlineSessionByName(targetName)
	}
	if targetSess.IsNil() {
		if _, exists := e.resolveOfflinePlayerMeta(targetID, targetName); exists {
			e.sendFriendNotice(s, "对方不在线，无法发送好友请求")
		} else {
			e.sendFriendNotice(s, "目标不存在！")
		}
		return
	}
	if targetSess == s {
		e.sendFriendNotice(s, "您现在操作的是自己！")
		return
	}

	targetSess.SessionLock()
	if !targetSess.IsInWorld() || targetSess.Player() == nil {
		targetSess.SessionUnlock()
		e.sendFriendNotice(s, "对方不在线，无法发送好友请求")
		return
	}
	tPlayer := targetSess.Player()
	tID := tPlayer.CharID
	tName := tPlayer.Name
	tReject := tPlayer.Social.RejectFriendAdd
	tFriendCount := len(tPlayer.Social.Friends)
	tBlockedSelf := tPlayer.HasBlocked(selfID)
	targetSess.SessionUnlock()

	if selfPlayer.HasFriend(tID) {
		e.sendFriendNotice(s, fmt.Sprintf("【%s】已在您的好友列表中", tName))
		return
	}
	if selfPlayer.HasBlocked(tID) {
		e.sendFriendNotice(s, fmt.Sprintf("请先将【%s】移出黑名单后再加好友", tName))
		return
	}
	if tBlockedSelf {
		e.sendFriendNotice(s, "对方已拒绝添加好友")
		return
	}
	if tReject {
		e.sendFriendNotice(s, fmt.Sprintf("【%s】当前已关闭加友请求", tName))
		return
	}

	selfPlayer.RLock()
	selfFriendCount := len(selfPlayer.Social.Friends)
	selfPlayer.RUnlock()
	if selfFriendCount >= MaxFriends {
		e.sendFriendNotice(s, "您的好友数量已达上限")
		return
	}
	if tFriendCount >= MaxFriends {
		e.sendFriendNotice(s, "对方好友数量已达上限")
		return
	}

	req := friendRequest{
		requesterID:   selfID,
		requesterName: selfName,
		level:         selfLevel,
		sectCode:      selfSect,
		createdAt:     time.Now(),
	}
	if !e.Friend.AddRequest(tID, req) {
		e.sendFriendNotice(s, fmt.Sprintf("已向【%s】发送过好友请求，请耐心等待", tName))
		return
	}

	_ = targetSess.SendPacket(newFriendRequestPushPacket(selfID, selfName, selfLevel, selfSect))
	e.sendFriendNotice(s, fmt.Sprintf("已向【%s】发送加为好友请求，请等待对方确认", tName))
}

// handleFriendAccept 处理同意加友请求，在线双方按会话顺序加锁建立双向好友
func (e *Env[S]) handleFriendAccept(s S, requesterID int32, requesterName string) {
	s.SessionLock()
	if !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	selfID := s.Player().CharID
	s.SessionUnlock()

	var (
		req friendRequest
		ok  bool
	)
	if requesterID > 0 {
		req, ok = e.Friend.TakeRequest(selfID, requesterID)
	} else {
		req, ok = e.Friend.TakeRequestByName(selfID, requesterName)
	}
	if !ok {
		e.sendFriendNotice(s, "好友请求已过期或不存在")
		return
	}

	reqSess := e.findOnlineSessionByCharID(req.requesterID)
	if !reqSess.IsNil() && reqSess != s {
		locked := lockSessionsInOrderSlice([]S{s, reqSess})
		if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
			unlockSessionsInOrderSlice(locked)
			return
		}
		if reqSess.IsClosed() || !reqSess.IsInWorld() || reqSess.Player() == nil || reqSess.Player().CharID != req.requesterID {
			unlockSessionsInOrderSlice(locked)
			var zeroS S; reqSess = zeroS
		} else {
			selfPlayer := s.Player()
			reqPlayer := reqSess.Player()
			if selfPlayer.HasBlocked(reqPlayer.CharID) || reqPlayer.HasBlocked(selfPlayer.CharID) {
				unlockSessionsInOrderSlice(locked)
				e.sendFriendNotice(s, "无法与黑名单中的玩家结为好友")
				return
			}
			if len(selfPlayer.Social.Friends) >= MaxFriends && !selfPlayer.HasFriend(reqPlayer.CharID) {
				unlockSessionsInOrderSlice(locked)
				e.sendFriendNotice(s, "您的好友数量已达上限")
				e.sendFriendNotice(reqSess, fmt.Sprintf("【%s】的好友数量已达上限", selfPlayer.Name))
				return
			}
			if len(reqPlayer.Social.Friends) >= MaxFriends && !reqPlayer.HasFriend(selfPlayer.CharID) {
				unlockSessionsInOrderSlice(locked)
				e.sendFriendNotice(s, "对方好友数量已达上限")
				e.sendFriendNotice(reqSess, "您的好友数量已达上限")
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
			entryForSelf := BuildFriendEntryForPlayer(reqPlayer, true, selfPlayer.GetFriendIntimacy(reqPlayer.CharID))
			entryForReq := BuildFriendEntryForPlayer(selfPlayer, true, reqPlayer.GetFriendIntimacy(selfPlayer.CharID))
			unlockSessionsInOrderSlice(locked)

			if selfAdded {
				_ = s.SendPacket(newFriendSyncPacket(friendPushAddFriends, []FriendSyncEntry{entryForSelf}))
			}
			if reqAdded {
				_ = reqSess.SendPacket(newFriendSyncPacket(friendPushAddFriends, []FriendSyncEntry{entryForReq}))
			}
			e.sendFriendNotice(s, fmt.Sprintf("已与【%s】结为好友！", reqName))
			e.sendFriendNotice(reqSess, fmt.Sprintf("【%s】已同意您的好友请求，你们现在是好友了！", selfName))
			return
		}
	}

	s.SessionLock()
	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	if s.Player().HasBlocked(req.requesterID) {
		s.SessionUnlock()
		e.sendFriendNotice(s, "无法与黑名单中的玩家结为好友")
		return
	}
	if len(s.Player().Social.Friends) >= MaxFriends && !s.Player().HasFriend(req.requesterID) {
		s.SessionUnlock()
		e.sendFriendNotice(s, "您的好友数量已达上限")
		return
	}
	added := s.Player().AddFriendEntry(req.requesterID)
	if added {
		_ = s.SavePlayer()
	}
	selfID = s.Player().CharID
	intimacy := s.Player().GetFriendIntimacy(req.requesterID)
	s.SessionUnlock()

	e.addFriendToOfflineRecord(req.requesterID, selfID)

	entry := FriendSyncEntry{
		CharID:   req.requesterID,
		Name:     req.requesterName,
		Online:   false,
		Level:    req.level,
		Intimacy: intimacy,
	}
	if meta, ok := e.resolveOfflinePlayerMeta(req.requesterID, req.requesterName); ok {
		entry.Name = meta.Name
		entry.Level = meta.Level
	}
	if added {
		_ = s.SendPacket(newFriendSyncPacket(friendPushAddFriends, []FriendSyncEntry{entry}))
	}
	e.sendFriendNotice(s, fmt.Sprintf("已与【%s】结为好友！", entry.Name))
}

// handleFriendReject 处理拒绝加友请求
func (e *Env[S]) handleFriendReject(s S, requesterID int32, requesterName string) {
	s.SessionLock()
	if !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	selfID := s.Player().CharID
	selfName := s.Player().Name
	s.SessionUnlock()

	var (
		req friendRequest
		ok  bool
	)
	if requesterID > 0 {
		req, ok = e.Friend.TakeRequest(selfID, requesterID)
	} else {
		req, ok = e.Friend.TakeRequestByName(selfID, requesterName)
	}
	if !ok {
		return
	}

	e.sendFriendNotice(s, fmt.Sprintf("已拒绝【%s】的好友请求", req.requesterName))
	if reqSess := e.findOnlineSessionByCharID(req.requesterID); !reqSess.IsNil() && reqSess != s {
		e.sendFriendNotice(reqSess, fmt.Sprintf("【%s】拒绝了您的好友请求", selfName))
	}
}

func (e *Env[S]) resolveSocialTargetID(targetID int32, targetName string) (int32, string, S) {
	var zero S
	var sess S
	if targetID > 0 {
		sess = e.findOnlineSessionByCharID(targetID)
	}
	if sess.IsNil() && targetName != "" {
		sess = e.findOnlineSessionByName(targetName)
	}
	if !sess.IsNil() && sess.Player() != nil {
		sess.Player().RLock()
		id, name := sess.Player().CharID, sess.Player().Name
		sess.Player().RUnlock()
		return id, name, sess
	}
	if meta, ok := e.resolveOfflinePlayerMeta(targetID, targetName); ok {
		return meta.CharID, meta.Name, zero
	}
	return targetID, targetName, zero
}

// handleFriendRemove 处理断交与双向删除好友
func (e *Env[S]) handleFriendRemove(s S, targetID int32, targetName string) {
	resolvedID, resolvedName, targetSess := e.resolveSocialTargetID(targetID, targetName)
	if resolvedID <= 0 {
		e.sendFriendNotice(s, "目标不存在！")
		return
	}

	if !targetSess.IsNil() && targetSess != s {
		locked := lockSessionsInOrderSlice([]S{s, targetSess})
		if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
			unlockSessionsInOrderSlice(locked)
			return
		}
		selfPlayer := s.Player()
		selfID := selfPlayer.CharID
		selfName := selfPlayer.Name

		selfRemoved := selfPlayer.RemoveFriendEntry(resolvedID)
		targetRemoved := false
		if !targetSess.IsClosed() && targetSess.IsInWorld() && targetSess.Player() != nil && targetSess.Player().CharID == resolvedID {
			if resolvedName == "" {
				resolvedName = targetSess.Player().Name
			}
			targetRemoved = targetSess.Player().RemoveFriendEntry(selfID)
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
			e.sendFriendNotice(s, fmt.Sprintf("已与【%s】断交", resolvedName))
		} else {
			e.sendFriendNotice(s, "对方不在您的好友列表中")
		}
		if targetRemoved {
			_ = targetSess.SendPacket(newFriendRemovePacket(selfID))
			e.sendFriendNotice(targetSess, fmt.Sprintf("【%s】已与您解除好友关系", selfName))
		}
		return
	}

	s.SessionLock()
	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	selfID := s.Player().CharID
	removed := s.Player().RemoveFriendEntry(resolvedID)
	if removed {
		_ = s.SavePlayer()
	}
	s.SessionUnlock()

	if !removed {
		e.sendFriendNotice(s, "对方不在您的好友列表中")
		return
	}
	e.RemoveFriendFromOfflineRecord(resolvedID, selfID)
	_ = s.SendPacket(newFriendRemovePacket(resolvedID))
	if resolvedName == "" {
		resolvedName = fmt.Sprintf("ID:%d", resolvedID)
	}
	e.sendFriendNotice(s, fmt.Sprintf("已与【%s】断交", resolvedName))
}

// handleFriendAddBlacklist 处理加入黑名单，若原先为好友则同步解除双方好友关系
func (e *Env[S]) handleFriendAddBlacklist(s S, targetID int32, targetName string) {
	resolvedID, resolvedName, targetSess := e.resolveSocialTargetID(targetID, targetName)
	if resolvedID <= 0 {
		e.sendFriendNotice(s, "目标不存在！")
		return
	}

	s.SessionLock()
	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	if resolvedID == s.Player().CharID {
		s.SessionUnlock()
		e.sendFriendNotice(s, "您现在操作的是自己！")
		return
	}
	if s.Player().HasBlocked(resolvedID) {
		s.SessionUnlock()
		if resolvedName == "" {
			resolvedName = fmt.Sprintf("ID:%d", resolvedID)
		}
		e.sendFriendNotice(s, fmt.Sprintf("【%s】已在您的黑名单中", resolvedName))
		return
	}
	if len(s.Player().Social.Blacklist) >= MaxBlacklist {
		s.SessionUnlock()
		e.sendFriendNotice(s, "黑名单人数已达上限")
		return
	}
	s.SessionUnlock()

	var (
		selfFriendRemoved   bool
		targetFriendRemoved bool
		blackEntry          FriendSyncEntry
		selfID              int32
		selfName            string
	)

	if !targetSess.IsNil() && targetSess != s {
		locked := lockSessionsInOrderSlice([]S{s, targetSess})
		if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
			unlockSessionsInOrderSlice(locked)
			return
		}
		selfPlayer := s.Player()
		selfID = selfPlayer.CharID
		selfName = selfPlayer.Name
		if selfPlayer.HasBlocked(resolvedID) {
			unlockSessionsInOrderSlice(locked)
			return
		}
		selfFriendRemoved = selfPlayer.RemoveFriendEntry(resolvedID)
		selfPlayer.AddBlacklistEntry(resolvedID)
		_ = s.SavePlayer()

		if !targetSess.IsClosed() && targetSess.IsInWorld() && targetSess.Player() != nil && targetSess.Player().CharID == resolvedID {
			blackEntry = BuildFriendEntryForPlayer(targetSess.Player(), true, 0)
			targetFriendRemoved = targetSess.Player().RemoveFriendEntry(selfID)
			if targetFriendRemoved {
				_ = targetSess.SavePlayer()
			}
		} else {
			blackEntry = FriendSyncEntry{CharID: resolvedID, Name: resolvedName}
		}
		unlockSessionsInOrderSlice(locked)

		if selfFriendRemoved {
			_ = s.SendPacket(newFriendRemovePacket(resolvedID))
		}
		if targetFriendRemoved {
			_ = targetSess.SendPacket(newFriendRemovePacket(selfID))
			e.sendFriendNotice(targetSess, fmt.Sprintf("【%s】已与您解除好友关系", selfName))
		}
	} else {
		meta, exists := e.resolveOfflinePlayerMeta(resolvedID, resolvedName)
		if !exists {
			e.sendFriendNotice(s, "目标不存在！")
			return
		}
		blackEntry = meta
		s.SessionLock()
		if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
			s.SessionUnlock()
			return
		}
		selfID = s.Player().CharID
		if s.Player().HasBlocked(meta.CharID) {
			s.SessionUnlock()
			e.sendFriendNotice(s, fmt.Sprintf("【%s】已在您的黑名单中", meta.Name))
			return
		}
		selfFriendRemoved = s.Player().RemoveFriendEntry(meta.CharID)
		s.Player().AddBlacklistEntry(meta.CharID)
		_ = s.SavePlayer()
		s.SessionUnlock()

		if selfFriendRemoved {
			_ = s.SendPacket(newFriendRemovePacket(meta.CharID))
			e.RemoveFriendFromOfflineRecord(meta.CharID, selfID)
		}
	}

	_ = s.SendPacket(newFriendSyncPacket(friendPushAddBlack, []FriendSyncEntry{blackEntry}))
	e.sendFriendNotice(s, fmt.Sprintf("已将【%s】加入黑名单", blackEntry.Name))
}

// handleFriendRemoveBlacklist 处理移出黑名单
func (e *Env[S]) handleFriendRemoveBlacklist(s S, targetID int32, targetName string) {
	resolvedID, resolvedName, _ := e.resolveSocialTargetID(targetID, targetName)
	if resolvedID <= 0 {
		e.sendFriendNotice(s, "目标不存在！")
		return
	}

	s.SessionLock()
	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	removed := s.Player().RemoveBlacklistEntry(resolvedID)
	if removed {
		_ = s.SavePlayer()
	}
	s.SessionUnlock()

	if !removed {
		e.sendFriendNotice(s, "对方不在您的黑名单中")
		return
	}
	_ = s.SendPacket(newBlacklistRemovePacket(resolvedID))
	if resolvedName == "" {
		resolvedName = fmt.Sprintf("ID:%d", resolvedID)
	}
	e.sendFriendNotice(s, fmt.Sprintf("已将【%s】移出黑名单", resolvedName))
}

func (e *Env[S]) resolveSyncEntries(s S, ids []int32, includeIntimacy bool) []FriendSyncEntry {
	if s.IsNil() || s.Player() == nil || len(ids) == 0 {
		return nil
	}
	entries := make([]FriendSyncEntry, 0, len(ids))
	seen := make(map[int32]bool, len(ids))
	for _, cid := range ids {
		if cid <= 0 || seen[cid] {
			continue
		}
		seen[cid] = true
		intimacy := int32(0)
		if includeIntimacy {
			intimacy = s.Player().GetFriendIntimacy(cid)
		}
		if onlineSess := e.findOnlineSessionByCharID(cid); !onlineSess.IsNil() && onlineSess.Player() != nil {
			entries = append(entries, BuildFriendEntryForPlayer(onlineSess.Player(), true, intimacy))
			continue
		}
		if onlinePlayer, ok := e.findOnlinePlayerByID(cid); ok && onlinePlayer != nil {
			entries = append(entries, BuildFriendEntryForPlayer(onlinePlayer, true, intimacy))
			continue
		}
		if meta, ok := e.resolveOfflinePlayerMeta(cid, ""); ok {
			meta.Online = false
			meta.Intimacy = intimacy
			entries = append(entries, meta)
		}
	}
	return entries
}

// syncFriendsAndBlacklistOnLogin 在地图加载完成时同步好友与黑名单列表及实时在线状态
func (e *Env[S]) syncFriendsAndBlacklistOnLogin(s S) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	s.Player().RLock()
	friendIDs := append([]int32(nil), s.Player().Social.Friends...)
	blackIDs := append([]int32(nil), s.Player().Social.Blacklist...)
	s.Player().RUnlock()

	if friendEntries := e.resolveSyncEntries(s, friendIDs, true); len(friendEntries) > 0 {
		e.sendFriendSyncBatches(s, friendPushAddFriends, friendEntries)
	}
	if blackEntries := e.resolveSyncEntries(s, blackIDs, false); len(blackEntries) > 0 {
		e.sendFriendSyncBatches(s, friendPushAddBlack, blackEntries)
	}
}

// notifyFriendsOnlineStatus 向在线好友推送状态变更并在综合频道发送上下线提示
func (e *Env[S]) NotifyFriendsOnlineStatus(charID int32, charName string, online bool) {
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
	for _, sess := range e.listAllOnlineSessions(charID) {
		if sess.Player() == nil || !sess.Player().HasFriend(charID) {
			continue
		}
		_ = sess.SendPacket(statusPkt)
		if noticeMsg != "" {
			e.SendPrivateSystemNotice(sess, "", noticeMsg)
		}
	}
}

// handleQuickMatchFriends 处理菜单一键征友（Form 1608 资源 288000）
func (e *Env[S]) handleQuickMatchFriends(s S) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	selfID := s.Player().CharID
	candidates := make([]string, 0, quickMatchMaxResults)
	for _, sess := range e.listAllOnlineSessions(selfID) {
		if sess.Player() == nil {
			continue
		}
		other := sess.Player()
		other.RLock()
		oID := other.CharID
		oName := other.Name
		oLevel := other.Level
		oReject := other.Social.RejectFriendAdd
		other.RUnlock()
		if oID <= 0 || oID == selfID || oReject {
			continue
		}
		if s.Player().HasFriend(oID) || s.Player().HasBlocked(oID) || other.HasBlocked(selfID) {
			continue
		}
		candidates = append(candidates, fmt.Sprintf("%s(%d级)", oName, oLevel))
		if len(candidates) >= quickMatchMaxResults {
			break
		}
	}
	if len(candidates) == 0 {
		e.sendFriendNotice(s, "当前暂无可推荐的在线仙友")
		return
	}
	e.sendFriendNotice(s, "推荐仙友：" + strings.Join(candidates, "、"))
}
