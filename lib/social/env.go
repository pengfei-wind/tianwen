package social

import (
	"sort"
	"time"

	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/storage"
)

const trialPlayerModelID int32 = 100411

// OrderedLockable 支持按唯一递增序号顺序加锁的会话抽象
type OrderedLockable interface {
	IsNil() bool
	SessionOrderID() uint64
	SessionLock()
	SessionUnlock()
}

// Session 社交与场景广播子系统依赖的在线会话接口
type Session interface {
	comparable
	OrderedLockable
	IsClosed() bool
	IsInWorld() bool
	IsInWorldAtomic() bool
	Player() *player.Player
	PlayerAtomic() *player.Player
	SceneMapID() int32
	AccountStatus() int8
	VipLevel() int8
	InBattle() bool
	IsSpectatingLocked() bool
	MutedChatChannels() map[int16]bool
	IsChatChannelMuted(channel int16) bool
	LastWorldChatAt() time.Time
	SetLastWorldChatAt(t time.Time)
	SendPacket(pkt *protocol.Packet) error
	SendEncodedFrame(frame []byte) error
	SendSystemNotice(msg string)
	SavePlayer() error
	HandlePlayerTrumpetChat(msg string)
	SendTowerWanderingMobByID(mapID, entityID int32) bool
	SwitchMap(mapID int32, x, y int16) bool
}

// Env 聚合社交与场景广播子系统的全部共享 Hub 与外部运行时钩子
type Env[S Session] struct {
	Scene     *SceneHub[S]
	Team      *TeamHub
	Friend    *FriendHub
	ChatLinks *ChatItemLinkStore

	GetStore                func() storage.Store
	FindOnlineByCharID      func(charID int32) (S, bool)
	FindOnlineByName        func(name string) (S, bool)
	FindOnlinePlayerByID    func(charID int32) (*player.Player, bool)
	ListOnlineSessions      func() []S
	OnTeamMembershipChanged func(removed, remaining []int32, disbanded bool)
}

// NewEnv 创建并初始化一套完整的社交与场景广播运行时环境
func NewEnv[S Session]() *Env[S] {
	e := &Env[S]{
		Team:      NewTeamHub(),
		Friend:    NewFriendHub(),
		ChatLinks: NewChatItemLinkStore(defaultChatItemLinkCapacity),
	}
	e.Scene = NewSceneHub[S](e)
	return e
}

func (e *Env[S]) store() storage.Store {
	if e != nil && e.GetStore != nil {
		return e.GetStore()
	}
	return nil
}

func (e *Env[S]) isSessionClosed(s S) bool {
	return s.IsNil() || s.IsClosed()
}

func (e *Env[S]) findOnlinePlayerByID(charID int32) (*player.Player, bool) {
	if e != nil && e.FindOnlinePlayerByID != nil {
		return e.FindOnlinePlayerByID(charID)
	}
	return nil, false
}

func (e *Env[S]) notifyTeamMembershipChanged(removed, remaining []int32, disbanded bool) {
	if e != nil && e.OnTeamMembershipChanged != nil {
		e.OnTeamMembershipChanged(removed, remaining, disbanded)
	}
}

// LockSessionsInOrder 按会话序号升序去重加锁，避免多会话并发交叉加锁导致死锁
func LockSessionsInOrder[S OrderedLockable](sessions []S) []S {
	unique := make([]S, 0, len(sessions))
	seen := make(map[uint64]bool, len(sessions))
	for _, s := range sessions {
		if s.IsNil() {
			continue
		}
		id := s.SessionOrderID()
		if seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, s)
	}
	sort.Slice(unique, func(i, j int) bool {
		return unique[i].SessionOrderID() < unique[j].SessionOrderID()
	})
	for _, s := range unique {
		s.SessionLock()
	}
	return unique
}

// UnlockSessionsInOrder 按加锁逆序释放会话锁
func UnlockSessionsInOrder[S OrderedLockable](locked []S) {
	for i := len(locked) - 1; i >= 0; i-- {
		locked[i].SessionUnlock()
	}
}

func lockSessionsInOrderSlice[S Session](sessions []S) []S {
	return LockSessionsInOrder(sessions)
}

func unlockSessionsInOrderSlice[S Session](locked []S) {
	UnlockSessionsInOrder(locked)
}
