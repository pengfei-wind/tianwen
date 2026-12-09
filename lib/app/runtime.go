package app

import (
	"sync"
	"tw_wind/lib/storage"
	"tw_wind/lib/user"
)

// Runtime 服务端运行时依赖集合
type Runtime struct {
	mu            sync.RWMutex
	Store         storage.Store
	Players       *PlayerManager
	Maps          *MapManager
	SceneHub      *SceneBroadcastHub
	SparHub       *SparInviteHub
	TeamHub       *TeamHub
	ChatItemLinks *chatItemLinkStore
}

// DefaultRuntime 默认运行时实例，指向包级共享组件
var DefaultRuntime = &Runtime{
	Players:       OnlinePlayers,
	Maps:          GlobalMaps,
	SceneHub:      GlobalSceneHub,
	SparHub:       GlobalSparHub,
	TeamHub:       GlobalTeamHub,
	ChatItemLinks: GlobalChatItemLinks,
}

// SetStore 设置存储后端；为默认运行时时同步更新全局存储
func (r *Runtime) SetStore(s storage.Store) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.Store = s
	r.mu.Unlock()

	if r == DefaultRuntime {
		GlobalStore = s
		user.SetDefaultStore(s)
	}
}

// ResetHubs 清空场景、切磋、组队与聊天物品链接缓存
func (r *Runtime) ResetHubs() {
	if r == nil {
		return
	}
	if r.SceneHub != nil {
		r.SceneHub.Reset()
	}
	if r.SparHub != nil {
		r.SparHub.Reset()
	}
	if r.TeamHub != nil {
		r.TeamHub.Reset()
	}
	if r.ChatItemLinks != nil {
		r.ChatItemLinks.Reset()
	}
}

// Close 断开所有在线会话并关闭存储连接
func (r *Runtime) Close() error {
	if r == nil {
		return nil
	}
	if r.Players != nil {
		r.Players.CloseAllSessions()
	}

	r.mu.Lock()
	store := r.Store
	if store == nil && r == DefaultRuntime {
		store = GlobalStore
	}
	r.Store = nil
	if r == DefaultRuntime {
		GlobalStore = nil
	}
	r.mu.Unlock()

	if r == DefaultRuntime {
		user.SetDefaultStore(nil)
	}
	if store != nil {
		return store.Close()
	}
	return nil
}
