package app

import (
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
	"tw_wind/lib/battle"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/npc"
	"tw_wind/lib/fuben/sixiang"
	"tw_wind/lib/protocol"
)

// SessionStage 会话连接阶段
type SessionStage int8

const (
	StageHandshake  SessionStage = 0 // 等待握手
	StageAuthWait   SessionStage = 1 // 等待门票校验
	StageRoleSelect SessionStage = 2 // 选角与创角
	StageInWorld    SessionStage = 3 // 已进入场景
	StageClosed     SessionStage = 4 // 已关闭

	sessionHandshakeTimeout = 15 * time.Second
	sessionIdleTimeout      = 5 * time.Minute
	sessionSendQueueSize    = 2048
)

var (
	// SessionWriteTimeout 单次写帧超时阈值，超时后主动断开慢连接
	SessionWriteTimeout    = 60 * time.Second
	teamReconnectLoadGrace = 8 * time.Second
	// ErrSendQueueFull 异步发送队列已满时返回
	ErrSendQueueFull = errors.New("session: 发送队列已满")
)

var teamReconnectLoadGraceMu sync.RWMutex

func getTeamReconnectLoadGrace() time.Duration {
	teamReconnectLoadGraceMu.RLock()
	d := teamReconnectLoadGrace
	teamReconnectLoadGraceMu.RUnlock()
	if d <= 0 {
		return 8 * time.Second
	}
	return d
}

// SetTeamReconnectLoadGraceForTest 调整重连归队地图加载保护窗口并返回恢复函数（测试用）
func SetTeamReconnectLoadGraceForTest(d time.Duration) func() {
	teamReconnectLoadGraceMu.Lock()
	prev := teamReconnectLoadGrace
	if d > 0 {
		teamReconnectLoadGrace = d
	}
	teamReconnectLoadGraceMu.Unlock()
	return func() {
		teamReconnectLoadGraceMu.Lock()
		teamReconnectLoadGrace = prev
		teamReconnectLoadGraceMu.Unlock()
	}
}

// MapManager 地图场景表
type MapManager struct {
	mu     sync.RWMutex
	scenes map[int32]*tw_map.MapScene
}

// GlobalMaps 全局地图管理器
var GlobalMaps = NewMapManager()

// NewMapManager 初始化地图管理器并注册默认场景
func NewMapManager() *MapManager {
	mgr := &MapManager{
		scenes: make(map[int32]*tw_map.MapScene),
	}
	mgr.Register(tw_map.NewChanganCityMap())
	mgr.Register(tw_map.NewWestChanganMap())
	return mgr
}

// Register 注册地图场景
func (m *MapManager) Register(scene *tw_map.MapScene) {
	if scene == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.scenes[scene.MapID] = scene
}

// GetMap 按地图 ID 获取场景
func (m *MapManager) GetMap(mapID int32) (*tw_map.MapScene, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.scenes[mapID]
	return s, ok
}

// Unregister 注销指定动态地图场景
func (m *MapManager) Unregister(mapID int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.scenes, mapID)
}

var nextGameSessionID uint64

// GameSession 单个客户端 TCP 会话
type GameSession struct {
	id                       uint64
	conn                     net.Conn
	stage                    SessionStage
	accountID                int64
	accountStatus            int8
	vipLevel                 int8
	username                 string
	player                   *Player
	scene                    *tw_map.MapScene
	sceneReady               bool
	loginNoticeSent          bool
	loginBulletinSent        bool
	friendSynced             bool
	buybackSynced            bool
	pendingTeamReconnectSync bool
	reconnectLoadingUntil    time.Time
	deferredSceneReadySync   bool
	mu                       sync.Mutex
	writeMu                  sync.Mutex
	sendMu                   sync.RWMutex
	sendCh                   chan []byte
	sendClosed               bool
	writeLoopWG              sync.WaitGroup
	slowAborted              atomic.Bool
	closed                   atomic.Bool
	skipSaveOnClose          atomic.Bool
	logCharID                atomic.Int32
	closeOnce                sync.Once
	closeDone                chan struct{}
	lastWorldChatAt          time.Time
	chatPrefMu               sync.RWMutex
	mutedChatChannels        map[int16]bool
	inWorld                  atomic.Bool
	playerPtr                atomic.Pointer[Player]

	sessionPanels

	battleState                 battle.SessionState
	suppressNextBattleMapReload bool
	hasSyncedRealmBadge         bool
	lastSyncedRealmBadge        int8
}

// NewGameSession 创建会话
func NewGameSession(conn net.Conn) *GameSession {
	return &GameSession{
		id:        atomic.AddUint64(&nextGameSessionID, 1),
		conn:      conn,
		stage:     StageHandshake,
		closeDone: make(chan struct{}),
	}
}

func (s *GameSession) setStageLocked(stage SessionStage) {
	s.stage = stage
	s.inWorld.Store(stage == StageInWorld)
}

func (s *GameSession) setPlayerLocked(p *Player) {
	s.player = p
	s.playerPtr.Store(p)
}

func (s *GameSession) setChatChannelMuted(channel int16, enabled bool) {
	s.chatPrefMu.Lock()
	if s.mutedChatChannels == nil {
		s.mutedChatChannels = make(map[int16]bool)
	}
	if enabled {
		delete(s.mutedChatChannels, channel)
	} else {
		s.mutedChatChannels[channel] = true
	}
	s.chatPrefMu.Unlock()
}

func (s *GameSession) SetPlayerForTest(p *Player) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setPlayerLocked(p)
}

func (s *GameSession) SetStageForTest(stage SessionStage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setStageLocked(stage)
}

func (s *GameSession) SetSceneForTest(scene *tw_map.MapScene) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.scene = scene
}

// IsInBattle 返回会话是否正在战斗中
func (s *GameSession) IsInBattle() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.battleState.IsInBattle()
}

// ForceEndBattleForTest 清理会话的战斗挂载状态，供集成测试推进后续场景流程
func (s *GameSession) ForceEndBattleForTest() {
	s.mu.Lock()
	s.battleState.ResetForTest()
	if s.player != nil {
		s.player.State = StateNone
	}
	s.mu.Unlock()
}

// HandleGameConnection 处理连入游戏端口的 TCP 连接
func HandleGameConnection(conn net.Conn) {
	session := NewGameSession(conn)
	session.Run()
}

// Run 运行会话读包与分发循环
func (s *GameSession) Run() {
	remoteAddr := ""
	if s.conn != nil && s.conn.RemoteAddr() != nil {
		remoteAddr = s.conn.RemoteAddr().String()
	}

	defer s.Close()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[session] 连接处理异常 (%s): %v\n%s", remoteAddr, r, debug.Stack())
		}
	}()

	log.Printf("[session] 连接建立: %s", remoteAddr)
	s.startWriteLoop()

	if err := s.readHandshake(); err != nil {
		log.Printf("[session] 握手失败 (%s): %v", remoteAddr, err)
		return
	}

	s.mu.Lock()
	s.setStageLocked(StageAuthWait)
	s.mu.Unlock()

	for {
		_ = s.conn.SetReadDeadline(time.Now().Add(sessionIdleTimeout))
		pkt, err := protocol.ReadClientFrame(s.conn)
		if err != nil {
			if errors.Is(err, io.EOF) {
				log.Printf("[session] 客户端断开: %s", s.logIdentity())
			} else if !s.closed.Load() && !s.slowAborted.Load() {
				log.Printf("[session] 读包失败 (%s): %v", s.logIdentity(), err)
			}
			break
		}

		s.Dispatch(pkt)
	}
}

func (s *GameSession) logIdentity() string {
	addr := ""
	if s != nil && s.conn != nil && s.conn.RemoteAddr() != nil {
		addr = s.conn.RemoteAddr().String()
	}
	if s == nil {
		return addr
	}
	if charID := s.logCharID.Load(); charID > 0 {
		return fmt.Sprintf("%s charID=%d", addr, charID)
	}
	return addr
}

func (s *GameSession) effectiveWriteTimeout() time.Duration {
	if SessionWriteTimeout > 0 {
		return SessionWriteTimeout
	}
	return 60 * time.Second
}

func writeAll(conn net.Conn, data []byte) error {
	for len(data) > 0 {
		n, err := conn.Write(data)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

func (s *GameSession) startWriteLoop() {
	if s == nil || s.conn == nil {
		return
	}
	s.sendMu.Lock()
	if s.sendClosed || s.sendCh != nil {
		s.sendMu.Unlock()
		return
	}
	ch := make(chan []byte, sessionSendQueueSize)
	s.sendCh = ch
	s.writeLoopWG.Add(1)
	s.sendMu.Unlock()

	go s.writeLoop(ch)
}

func (s *GameSession) writeLoop(ch <-chan []byte) {
	defer s.writeLoopWG.Done()

	for frame := range ch {
		if len(frame) == 0 {
			continue
		}
		if s.conn == nil {
			break
		}
		_ = s.conn.SetWriteDeadline(time.Now().Add(s.effectiveWriteTimeout()))
		if err := writeAll(s.conn, frame); err != nil {
			s.sendMu.Lock()
			if s.sendCh == ch {
				s.sendCh = nil
			}
			s.sendClosed = true
			s.sendMu.Unlock()
			if !s.closed.Load() && !s.slowAborted.Load() {
				log.Printf("[session] 写包失败，断开连接 (%s): %v", s.logIdentity(), err)
			}
			_ = s.conn.Close()
			return
		}
	}
}

func (s *GameSession) abortSlowConnection() {
	if s == nil {
		return
	}
	if s.slowAborted.CompareAndSwap(false, true) {
		log.Printf("[session] 发送队列已满，主动断开慢连接: %s", s.logIdentity())
	}
	s.sendMu.Lock()
	s.sendClosed = true
	s.sendMu.Unlock()
	if s.conn != nil {
		_ = s.conn.Close()
	}
}

func (s *GameSession) stopWriteLoop(drain bool) {
	if s == nil {
		return
	}
	if !drain && s.conn != nil {
		_ = s.conn.Close()
	}

	s.sendMu.Lock()
	ch := s.sendCh
	s.sendCh = nil
	s.sendClosed = true
	s.sendMu.Unlock()

	if ch != nil {
		close(ch)
	}
	s.writeLoopWG.Wait()

	if drain && s.conn != nil {
		_ = s.conn.Close()
	}
}

// flushAndCloseConn 排空已入队响应后关闭底层连接，避免拒绝提示被提前截断
func (s *GameSession) flushAndCloseConn() {
	if s == nil {
		return
	}
	s.stopWriteLoop(true)
}

// readHandshake 读取 2 字节握手头
func (s *GameSession) readHandshake() error {
	_ = s.conn.SetReadDeadline(time.Now().Add(sessionHandshakeTimeout))
	_, err := protocol.ReadHandshake(s.conn)
	return err
}

// sendEncodedFrame 发送预编码帧：Run 启动后走非阻塞异步队列，未启动时同步直写以兼容单元测试
func (s *GameSession) sendEncodedFrame(frame []byte) error {
	if s == nil || len(frame) == 0 {
		return nil
	}
	if s.closed.Load() {
		return net.ErrClosed
	}

	s.sendMu.RLock()
	if s.sendClosed {
		s.sendMu.RUnlock()
		return net.ErrClosed
	}
	if ch := s.sendCh; ch != nil {
		select {
		case ch <- frame:
			s.sendMu.RUnlock()
			return nil
		default:
			s.sendMu.RUnlock()
			s.abortSlowConnection()
			return ErrSendQueueFull
		}
	}
	s.sendMu.RUnlock()

	if s.conn == nil {
		return net.ErrClosed
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = s.conn.SetWriteDeadline(time.Now().Add(s.effectiveWriteTimeout()))
	return writeAll(s.conn, frame)
}

// SendPacket 线程安全地发送数据包
func (s *GameSession) SendPacket(pkt *protocol.Packet) error {
	if s == nil || pkt == nil {
		return nil
	}
	if s.closed.Load() {
		return net.ErrClosed
	}
	frame, err := protocol.EncodeFrame(pkt)
	if err != nil {
		return err
	}
	if len(frame) > math.MaxInt16 {
		log.Printf("[session] 单帧长度超过客户端有符号短整型上限 (%s): op=%d len=%d", s.logIdentity(), pkt.OpCode, len(frame))
	}
	return s.sendEncodedFrame(frame)
}

// SendSystemNotice 发送系统提示
func (s *GameSession) SendSystemNotice(msg string) {
	if s == nil || msg == "" {
		return
	}
	pkt := protocol.NewPacket(protocol.OpSystemNotice)
	pkt.AddInt(0)
	pkt.AddInt(0)
	pkt.AddString(msg)
	pkt.AddInt(0)
	_ = s.SendPacket(pkt)
}

// Dispatch 按 OpCode 分发客户端请求
func (s *GameSession) Dispatch(pkt *protocol.Packet) {
	if pkt == nil {
		return
	}

	switch pkt.OpCode {
	case protocol.OpHeartbeat:
		s.handleHeartbeat(pkt)

	case protocol.OpLoginGateway:
		s.handleTicketAuth(pkt)

	case protocol.OpSectDescription:
		s.handleSectDescription(pkt)

	case protocol.OpCreateCharacter:
		s.handleCreateCharacter(pkt)

	case protocol.OpChat:
		s.handleChatPacket(pkt)

	case protocol.OpSelectCharacter:
		s.handleSelectCharacter(pkt)

	case protocol.OpMovement:
		s.handleMovement(pkt)

	case protocol.OpOtherPlayerAppearance:
		s.handleOtherPlayerAppearanceQuery(pkt)

	case protocol.OpAllocatePoints:
		s.handleAllocatePoints(pkt)

	case protocol.OpManualLevelUp:
		s.handleManualLevelUp(pkt)

	case protocol.OpPlayerBaseData:
		s.handlePlayerBaseDataQuery(pkt)

	case protocol.OpSkillPacket:
		s.handleSkillPacket(pkt)

	case protocol.OpUIForm:
		s.handleUIForm(pkt)

	case protocol.OpDynamicMenu:
		s.handleDynamicMenu(pkt)

	case protocol.OpCameraAnchor:
		s.handleCameraAnchor(pkt)

	case protocol.OpSceneResource:
		s.handleSceneResource(pkt)

	case protocol.OpAnnouncementQuery:
		s.handleAnnouncementQuery(pkt)

	case protocol.OpActivityPoll:
		s.handleActivityPollPacket(pkt)

	case protocol.OpBulletinBoard:
		s.handleBulletinBoardPacket(pkt)

	case protocol.OpNPCInteract:
		s.handleNPCInteract(pkt)

	case protocol.OpNPCDialog:
		s.handleNPCDialog(pkt)

	case protocol.OpTaskDialog:
		s.handleTaskDialog(pkt)

	case protocol.OpShopPacket:
		s.handleShopPacket(pkt)

	case protocol.OpItemDetail:
		s.handleItemDetail(pkt)

	case protocol.OpInventoryAction:
		s.handleInventoryAction(pkt)

	case protocol.OpMaterialSynth:
		s.handleMaterialSynth(pkt)

	case protocol.OpShortcut:
		s.handleShortcutPacket(pkt)

	case protocol.OpStatRespec:
		s.handleStatRespec(pkt)

	case protocol.OpBattleControl:
		s.handleBattleControlPacket(pkt)

	case protocol.OpBattleCommand:
		s.handleBattleCommandPacket(pkt)

	case protocol.OpSparPacket:
		s.handleSparPacket(pkt)

	case protocol.OpBattleInteract:
		s.handleBattleInteractPacket(pkt)

	case protocol.OpTeamControl:
		s.handleTeamPacket(pkt)

	case protocol.OpFriend:
		s.handleFriendPacket(pkt)

	case protocol.OpPetData:
		s.handlePetDataPacket(pkt)

	case protocol.OpPetControl:
		s.handlePetControlPacket(pkt)

	case protocol.OpPetAttr:
		s.handlePetDataPacket(pkt)

	case protocol.OpMallPacket:
		s.handleMallPacket(pkt)

	case protocol.OpSpecialShop:
		s.handleSpecialShopPacket(pkt)

	case protocol.OpMailPoll:
		// 邮件轮询暂无待处理事件，忽略

	default:
		log.Printf("[dispatch] 未处理 OpCode=%d elems=%d", pkt.OpCode, len(pkt.Elements))
	}
}

// CloseWithoutSave 强制关闭会话并跳过存档，用于后台已覆盖写入数据库的场景
func (s *GameSession) CloseWithoutSave() {
	if s == nil {
		return
	}
	s.skipSaveOnClose.Store(true)
	s.Close()
}

// Close 先断开底层连接与写循环，再摘除场景索引、清理关联状态并存档
func (s *GameSession) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		if s.closeDone != nil {
			defer close(s.closeDone)
		}

		// 先关闭 socket 并停止写循环，防止旧连接阻塞在 I/O 上拖死顶号与停服流程
		s.stopWriteLoop(false)

		s.mu.Lock()
		if s.closed.Load() {
			s.mu.Unlock()
			return
		}
		s.closed.Store(true)
		s.setStageLocked(StageClosed)
		s.cancelPendingSynth()
		s.resetAllPanelStates()

		var charID int32
		var charName string
		accountID := s.accountID
		playerRef := s.player
		if playerRef != nil {
			charID = playerRef.CharID
			charName = playerRef.Name
			playerRef.Lock()
			playerRef.Team = TeamInfo{}
			playerRef.Unlock()
		}

		battleCleanup := battleEnv.DetachOnCloseLocked(s)
		s.mu.Unlock()

		if battleCleanup.SoloTowerHook != nil {
			if battleCleanup.SoloTowerHook.FubenID == sixiang.FubenID {
				GlobalSixiangHub.ReleaseEntityBattleLock(battleCleanup.SoloTowerHook.MapID, battleCleanup.SoloTowerHook.EntityID)
			} else {
				GlobalTowerHub.ReleaseEntityBattleLock(battleCleanup.SoloTowerHook.MapID, battleCleanup.SoloTowerHook.EntityID)
			}
		}

		// 仅当摘除的是当前活跃会话时才执行离队与社交清理，避免旧会话延迟关闭误踢重连后的新会话
		if charID > 0 {
			leftMapID, peers, removed := GlobalSceneHub.Unregister(s, charID)
			if removed {
				broadcastPlayerLeaveToSessions(peers, charID, leftMapID)
				s.handleTeamDisconnect(charID, charName)
				npc.ClearPending(charID)
				GlobalSparHub.ClearCharacter(charID)
				GlobalFriendHub.ClearCharacter(charID)
				notifyFriendsOnlineStatus(charID, charName, false)
			}
		}

		battleCleanup.Finish(s)

		s.mu.Lock()
		if s.player != nil && s.accountID > 0 && GlobalStore != nil {
			if s.skipSaveOnClose.Load() {
				log.Printf("[session] 玩家 %s (ID:%d) 已被后台覆盖下线，跳过旧状态存档", s.player.Name, s.player.CharID)
			} else if err := s.SavePlayer(); err != nil {
				log.Printf("[session] 玩家 %s 存档失败: %v", s.player.Name, err)
			} else {
				log.Printf("[session] 玩家 %s (ID:%d) 下线已存档", s.player.Name, s.player.CharID)
			}
		}
		s.mu.Unlock()

		if accountID > 0 {
			OnlinePlayers.UnregisterSession(accountID, s, playerRef)
		}
	})
	if s.closeDone != nil {
		<-s.closeDone
	}
}

func clampNonNegativeInt64ToInt32(v int64) int32 {
	if v < 0 {
		return 0
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}

func clampInt64ToInt32(v int64) int32 {
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	if v < math.MinInt32 {
		return math.MinInt32
	}
	return int32(v)
}

// syncCurrencyOnly 仅下发角色银两、储备金与仙晶同步包（OpCode 1017）
func (s *GameSession) syncCurrencyOnly() {
	if s.player == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpPlayerWealth)
	pkt.AddByte(0)
	pkt.AddInt(s.player.CharID)
	pkt.AddInt(3)
	s.appendCurrencyAttrs(pkt)
	_ = s.SendPacket(pkt)
}

func (s *GameSession) appendCurrencyAttrs(pkt *protocol.Packet) {
	pkt.AddInt(protocol.WealthAttrSilver)
	pkt.AddInt(clampNonNegativeInt64ToInt32(s.player.Wealth.SilverCoins))
	pkt.AddInt(protocol.WealthAttrReserve)
	pkt.AddInt(clampNonNegativeInt64ToInt32(s.player.Wealth.ReserveCoins))
	pkt.AddInt(protocol.WealthAttrCrystal)
	pkt.AddInt(clampNonNegativeInt64ToInt32(int64(s.player.Wealth.ImmortalCrystals)))
}

// SyncWealth 同步货币、背包装备与属性面板（OpCode 1017）
func (s *GameSession) SyncWealth() {
	if s.player == nil {
		return
	}
	s.syncCurrencyOnly()
	s.sendPlayerEquips()
	s.sendCharacterAttributesPanel()
}

// SyncVitals 同步气血、法力、怒气与实力徽章（OpCode 1017）
func (s *GameSession) SyncVitals() {
	if s.player == nil {
		return
	}
	p := s.player
	pkt := protocol.NewPacket(protocol.OpPlayerWealth)
	pkt.AddByte(0)
	pkt.AddInt(p.CharID)
	pkt.AddInt(6)
	pkt.AddInt(protocol.WealthAttrHP)
	pkt.AddInt(p.HP)
	pkt.AddInt(protocol.WealthAttrMaxHP)
	pkt.AddInt(p.TotalStats.MaxHP)
	pkt.AddInt(protocol.WealthAttrMP)
	pkt.AddInt(p.MP)
	pkt.AddInt(protocol.WealthAttrMaxMP)
	pkt.AddInt(p.TotalStats.MaxMP)
	pkt.AddInt(protocol.WealthAttrSP)
	pkt.AddInt(int32(p.SP))
	pkt.AddInt(protocol.WealthAttrRealmBadge)
	pkt.AddInt(int32(p.RealmBadge))
	_ = s.SendPacket(pkt)
	s.hasSyncedRealmBadge = true
	s.lastSyncedRealmBadge = p.RealmBadge
	s.syncSceneRealmBadge()
	s.broadcastTeamVitals(p.CharID, pkt)
}

// SyncExperience 同步角色经验与等级（OpCode 1017）
func (s *GameSession) SyncExperience() {
	if s.player == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpPlayerWealth)
	pkt.AddByte(0)
	pkt.AddInt(s.player.CharID)
	pkt.AddInt(2)
	pkt.AddInt(protocol.WealthAttrExp)
	pkt.AddInt(clampInt64ToInt32(s.player.Exp))
	pkt.AddInt(protocol.WealthAttrLevel)
	pkt.AddInt(int32(s.player.Level))
	_ = s.SendPacket(pkt)
}

// SavePlayer 保存角色数据并更新版本号
func (s *GameSession) SavePlayer() (err error) {
	store := getGlobalStore()
	if s.player == nil || store == nil {
		return nil
	}
	if s.skipSaveOnClose.Load() {
		return nil
	}
	s.player.LastSaveTime = time.Now().UnixMilli()
	rec, err := s.player.ToRecord()
	if err != nil {
		return err
	}
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[session] 玩家 %s 存档 panic: %v", s.player.Name, r)
			err = fmt.Errorf("session: 玩家 %s 存档异常: %v", s.player.Name, r)
		}
	}()
	if saveErr := store.SaveCharacter(rec); saveErr != nil {
		log.Printf("[session] 玩家 %s (ID:%d) 存档失败: %v", s.player.Name, s.player.CharID, saveErr)
		return saveErr
	}
	s.player.Revision = rec.Revision
	return nil
}
