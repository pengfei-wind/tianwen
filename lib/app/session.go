package app

import (
	"errors"
	"io"
	"log"
	"math"
	"net"
	"sync"
	"sync/atomic"
	"time"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/npc"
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
)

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

var nextGameSessionID uint64

// skillPanelState 技能面板翻页与详情状态
type skillPanelState struct {
	pageOpen          bool
	listPage          int
	listTab           int
	detailOpen        bool
	detailRow         int
	activeToggleSkill string
}

func (st *skillPanelState) reset() {
	st.pageOpen = false
	st.listPage = 0
	st.listTab = 0
	st.detailOpen = false
	st.detailRow = 0
}

func (st *skillPanelState) close() {
	st.pageOpen = false
	st.detailOpen = false
}

// forgePanelState 锻造与装备融合面板选中状态
type forgePanelState struct {
	pageOpen      bool
	pendingDialog int8
	subView       int8
	tab           int
	page          int
	detailOpen    bool
	targetID      int64
	gemID         int64
	sacrificeID   int64
	npcID         int32
}

func (st *forgePanelState) reset() {
	*st = forgePanelState{}
}

func (st *forgePanelState) close() {
	st.pageOpen = false
	st.pendingDialog = 0
	st.subView = 0
	st.detailOpen = false
	st.targetID = 0
	st.gemID = 0
	st.sacrificeID = 0
}

// wingExpertPanelState 羽翼合成与分解界面状态
type wingExpertPanelState struct {
	pageOpen  bool
	leftID    int64
	inspectID int64
	npcID     int32
}

func (st *wingExpertPanelState) reset() {
	*st = wingExpertPanelState{}
}

func (st *wingExpertPanelState) close() {
	st.pageOpen = false
	st.leftID = 0
	st.inspectID = 0
}

// equipCraftPanelState 装备锻造大师目录与配方界面状态
type equipCraftPanelState struct {
	pageOpen           bool
	pendingDialog      int8
	subView            int8
	bagTab             int8
	npcID              int32
	groupIdx           int
	tabIdx             int
	page               int
	selectedTemplateID int32
	targetTemplateID   int32
	matItemID          int64
}

func (st *equipCraftPanelState) reset() {
	*st = equipCraftPanelState{}
}

func (st *equipCraftPanelState) close() {
	st.pageOpen = false
	st.pendingDialog = equipCraftDialogNone
	st.subView = 0
	st.bagTab = 0
	st.selectedTemplateID = 0
	st.targetTemplateID = 0
	st.matItemID = 0
}

// giftPanelState 赠送界面状态
type giftPanelState struct {
	pageOpen   bool
	targetID   int32
	targetName string
}

func (st *giftPanelState) reset() {
	*st = giftPanelState{}
}

// wuhunPanelState 武魂界面状态
type wuhunPanelState struct {
	pageOpen           bool
	selectedSlot       int
	subView            int
	silverConfirmState int8
}

func (st *wuhunPanelState) reset() {
	*st = wuhunPanelState{}
}

func (st *wuhunPanelState) close() {
	st.pageOpen = false
	st.subView = wuhunSubViewMain
}

// mohunPanelState 魔魂与猎魔界面状态
type mohunPanelState struct {
	pageOpen            bool
	tab                 int
	subView             int
	selectedID          int64
	selectedEquipped    bool
	selectedInHunt      bool
	selectedInExchange  bool
	selectedSlot        int
	huntTier            int
	exchangePage        int
	exchangeSelectedIdx int
	pendingHuntConfirm  bool
	pendingHuntTier     int
	pendingHuntCount    int
}

func (st *mohunPanelState) reset() {
	*st = mohunPanelState{}
}

func (st *mohunPanelState) close() {
	st.pageOpen = false
	st.subView = mohunSubViewMain
	st.selectedInHunt = false
	st.selectedInExchange = false
	st.pendingHuntConfirm = false
}

// advancedPanelState 人物高级属性面板状态
type advancedPanelState struct {
	pageOpen bool
	tab      int
}

func (st *advancedPanelState) reset() {
	*st = advancedPanelState{}
}

// seePlayerPanelState 查看他人信息面板状态
type seePlayerPanelState struct {
	pageOpen   bool
	tab        int
	subView    int
	targetID   int32
	targetName string
}

func (st *seePlayerPanelState) reset() {
	*st = seePlayerPanelState{}
}

func (st *seePlayerPanelState) close() {
	st.pageOpen = false
	st.subView = seePlayerSubViewMain
}

// synthPanelState 材料合成与批量使用弹窗状态
type synthPanelState struct {
	pendingBatchConsumableID int64
	pendingDialog            int8
	pendingNPCID             int32
	quickMode                bool
	cancelMu                 sync.Mutex
	cancelCh                 chan struct{}
}

func (st *synthPanelState) reset() {
	st.pendingBatchConsumableID = 0
	st.pendingDialog = synthDialogNone
	st.pendingNPCID = 0
	st.quickMode = false
}

// shopConfirmState 商店储备金不足时的二次确认状态
type shopConfirmState struct {
	silverConfirmKey string
	shopPending      bool
	npcID            int32
	protoID          int32
	qty              int32
}

func (st *shopConfirmState) reset() {
	*st = shopConfirmState{}
}

// warehousePanelState 仓库对话菜单状态
type warehousePanelState struct {
	menuOpen bool
	npcID    int32
}

func (st *warehousePanelState) reset() {
	*st = warehousePanelState{}
}

// bulkAllocPanelState 批量加点界面状态与输入框缓存
type bulkAllocPanelState struct {
	pageOpen      bool
	pendingInputs [5]string
}

func (st *bulkAllocPanelState) close() {
	st.pageOpen = false
	st.pendingInputs = [5]string{}
}

func (st *bulkAllocPanelState) reset() {
	st.close()
}

// GameSession 单个客户端 TCP 会话
type GameSession struct {
	id                uint64
	conn              net.Conn
	stage             SessionStage
	accountID         int64
	accountStatus     int8
	username          string
	player            *Player
	scene             *tw_map.MapScene
	sceneReady        bool
	loginNoticeSent   bool
	mu                sync.Mutex
	writeMu           sync.Mutex
	closed            atomic.Bool
	closeOnce         sync.Once
	closeDone         chan struct{}
	lastWorldChatAt   time.Time
	mutedChatChannels map[int16]bool

	skillUI      skillPanelState
	forgeUI      forgePanelState
	wingExpertUI wingExpertPanelState
	equipCraftUI equipCraftPanelState
	giftUI       giftPanelState
	wuhunUI      wuhunPanelState
	mohunUI      mohunPanelState
	advancedUI   advancedPanelState
	seePlayerUI  seePlayerPanelState
	synthUI      synthPanelState
	shopConfirm  shopConfirmState
	warehouseUI  warehousePanelState
	bulkAllocUI  bulkAllocPanelState

	battle                      *BattleSession
	spectating                  *spectateSession
	suppressNextBattleMapReload bool
	hasSyncedRealmBadge         bool
	lastSyncedRealmBadge        int8
}

func (s *GameSession) closeMutuallyExclusivePanels() {
	s.skillUI.close()
	s.forgeUI.close()
	s.wingExpertUI.close()
	s.equipCraftUI.close()
	s.giftUI.reset()
	s.wuhunUI.close()
	s.mohunUI.close()
	s.seePlayerUI.close()
	s.advancedUI.pageOpen = false
	s.clearMohunInspectState()
	s.clearPetMountOwnState()
	s.warehouseUI.reset()
	s.bulkAllocUI.close()
	s.clearSilverFallbackConfirm()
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

func (s *GameSession) SetPlayerForTest(p *Player) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.player = p
}

func (s *GameSession) SetStageForTest(stage SessionStage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stage = stage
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
	return s.battle != nil && s.battle.active
}

// HandleGameConnection 处理连入游戏端口的 TCP 连接
func HandleGameConnection(conn net.Conn) {
	session := NewGameSession(conn)
	session.Run()
}

// Run 运行会话读包与分发循环
func (s *GameSession) Run() {
	defer s.Close()

	remoteAddr := s.conn.RemoteAddr().String()
	log.Printf("[session] 连接建立: %s", remoteAddr)

	if err := s.readHandshake(); err != nil {
		log.Printf("[session] 握手失败 (%s): %v", remoteAddr, err)
		return
	}

	s.mu.Lock()
	s.stage = StageAuthWait
	s.mu.Unlock()

	for {
		_ = s.conn.SetReadDeadline(time.Now().Add(sessionIdleTimeout))
		pkt, err := protocol.ReadFrame(s.conn)
		if err != nil {
			if errors.Is(err, io.EOF) {
				log.Printf("[session] 客户端断开: %s", remoteAddr)
			} else {
				log.Printf("[session] 读包失败 (%s): %v", remoteAddr, err)
			}
			break
		}

		s.Dispatch(pkt)
	}
}

// readHandshake 读取 2 字节握手头
func (s *GameSession) readHandshake() error {
	_ = s.conn.SetReadDeadline(time.Now().Add(sessionHandshakeTimeout))
	var handshake [2]byte
	_, err := io.ReadFull(s.conn, handshake[:])
	return err
}

// SendPacket 线程安全地发送数据包
func (s *GameSession) SendPacket(pkt *protocol.Packet) error {
	if pkt == nil {
		return nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return protocol.WriteFrame(s.conn, pkt)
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

	case protocol.OpCameraAnchor:
		s.handleCameraAnchor(pkt)

	case protocol.OpSceneResource:
		s.handleSceneResource(pkt)

	case protocol.OpAnnouncementQuery:
		s.handleAnnouncementQuery(pkt)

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

	case protocol.OpPetData:
		s.handlePetDataPacket(pkt)

	case protocol.OpPetControl:
		s.handlePetControlPacket(pkt)

	case protocol.OpPetAttr:
		s.handlePetDataPacket(pkt)

	case protocol.OpMallPacket:
		s.handleMallPacket(pkt)

	case protocol.OpActivityPoll, protocol.OpMailPoll:
		// 活动与邮件轮询暂无待处理事件，忽略

	default:
		log.Printf("[dispatch] 未处理 OpCode=%d elems=%d", pkt.OpCode, len(pkt.Elements))
	}
}

// Close 注销会话、广播离场、保存角色并关闭连接
func (s *GameSession) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		if s.closeDone != nil {
			defer close(s.closeDone)
		}
		s.mu.Lock()
		if s.closed.Load() {
			s.mu.Unlock()
			return
		}
		s.closed.Store(true)
		s.stage = StageClosed
		s.cancelPendingSynth()
		s.warehouseUI.reset()

		var activeSpar *SparBattle
		var activeTeamBattle *TeamBattle
		var soloSpectators []*spectateSession
		activeSpectating := s.spectating
		s.spectating = nil
		if s.battle != nil {
			s.battle.stopAutoTurnTimer()
			if s.battle.spar != nil {
				activeSpar = s.battle.spar
			}
			if s.battle.team != nil {
				activeTeamBattle = s.battle.team
			}
			if s.battle.spar == nil && s.battle.team == nil {
				s.battle.active = false
				soloSpectators = s.battle.drainSpectators()
				s.battle = nil
			}
		}
		s.mu.Unlock()

		if activeSpectating != nil {
			detachSpectateFromBattle(activeSpectating)
			activeSpectating.exitByViewer(false)
		}
		if len(soloSpectators) > 0 {
			finishSpectators(soloSpectators, "观战的战斗已结束。")
		}
		if activeSpar != nil {
			activeSpar.HandleDisconnect(s)
		}
		if activeTeamBattle != nil {
			activeTeamBattle.HandleDisconnect(s)
		}

		var charID int32
		var charName string
		var accountID int64
		var playerRef *Player
		s.mu.Lock()
		accountID = s.accountID
		if s.player != nil {
			charID = s.player.CharID
			charName = s.player.Name
			s.player.Team = TeamInfo{}
			playerRef = s.player
			if accountID > 0 && GlobalStore != nil {
				if err := s.SavePlayer(); err != nil {
					log.Printf("[session] 玩家 %s 存档失败: %v", s.player.Name, err)
				} else {
					log.Printf("[session] 玩家 %s (ID:%d) 下线已存档", s.player.Name, charID)
				}
			}
		}
		s.mu.Unlock()

		if accountID > 0 {
			OnlinePlayers.UnregisterSession(accountID, s, playerRef)
		}
		if charID > 0 {
			s.broadcastTeamLeave(charID, charName)
			npc.ClearPending(charID)
			GlobalSparHub.ClearCharacter(charID)
			leftMapID, peers := GlobalSceneHub.Unregister(s, charID)
			broadcastPlayerLeaveToSessions(peers, charID, leftMapID)
		}

		if s.conn != nil {
			_ = s.conn.Close()
		}
	})
	if s.closeDone != nil {
		<-s.closeDone
	}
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

// SyncWealth 同步货币、背包装备与属性面板（OpCode 1017）
func (s *GameSession) SyncWealth() {
	if s.player == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpPlayerWealth)
	pkt.AddByte(0)
	pkt.AddInt(s.player.CharID)
	pkt.AddInt(3)
	pkt.AddInt(15)
	pkt.AddInt(clampInt64ToInt32(s.player.Wealth.SilverCoins))
	pkt.AddInt(40)
	pkt.AddInt(clampInt64ToInt32(s.player.Wealth.ReserveCoins))
	pkt.AddInt(17)
	pkt.AddInt(s.player.Wealth.ImmortalCrystals)
	_ = s.SendPacket(pkt)

	s.sendPlayerEquips()
	s.sendCharacterAttributesPanel()

	_ = s.SavePlayer()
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
	pkt.AddInt(10)
	pkt.AddInt(p.HP)
	pkt.AddInt(11)
	pkt.AddInt(p.TotalStats.MaxHP)
	pkt.AddInt(12)
	pkt.AddInt(p.MP)
	pkt.AddInt(13)
	pkt.AddInt(p.TotalStats.MaxMP)
	pkt.AddInt(14)
	pkt.AddInt(int32(p.SP))
	pkt.AddInt(39)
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
	pkt.AddInt(45)
	pkt.AddInt(clampInt64ToInt32(s.player.Exp))
	pkt.AddInt(5)
	pkt.AddInt(int32(s.player.Level))
	_ = s.SendPacket(pkt)

	_ = s.SavePlayer()
}

// SavePlayer 保存角色数据并更新版本号
func (s *GameSession) SavePlayer() error {
	store := GlobalStore
	if s.player == nil || store == nil {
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
		}
	}()
	if err := store.SaveCharacter(rec); err != nil {
		log.Printf("[session] 玩家 %s (ID:%d) 存档失败: %v", s.player.Name, s.player.CharID, err)
		return err
	}
	s.player.Revision = rec.Revision
	return nil
}
