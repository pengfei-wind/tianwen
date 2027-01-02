package panel

import (
	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/social"
	"tw_wind/lib/storage"
	"tw_wind/lib/ui"
)

// Session 各业务 UI 面板依赖的在线会话接口
type Session interface {
	comparable
	social.OrderedLockable
	IsClosed() bool
	IsInWorld() bool
	Player() *player.Player
	NPCSession() npc.SessionBridge
	AccountStatus() int8
	VipLevel() int8
	InBattle() bool
	PanelState() *State

	SendPacket(pkt *protocol.Packet) error
	SendNotice(msg string)
	SendSystemNotice(msg string)
	SendFloatingNotice(msg string)
	SendPrivateSystemNotice(sender, msg string)
	SendPlayerTrumpetNotice(sender string, vipLevel int8, msg string)
	SendFriendNotice(msg string)
	SendTaskDialog(npcID int16, idx int8, optType int8, text string)
	SendItemDetail(protoID int32, desc string)
	SendItemSync(item *player.Item, slotTag int8, gridSlot int16)
	BuildItemSyncPacket(subCmd int8, item *player.Item, slotTag int8, gridSlot int16, priceOverride int32, useReserve *bool) *protocol.Packet
	SendInventoryRemove(instanceID int64)
	SendUIFormOpen(formID int32, uiFile string, uiBytes []byte, menus ...string)
	SendUIFormClose(formID int32)
	SendUIText(resID int32, text string)
	SendCharacterAttributesPanel()
	SendPlayerPets()

	SavePlayer() error
	SyncVitals()
	SyncWealth()
	SyncExperience()
	SyncSceneRealmBadge()

	CloseMutuallyExclusivePanels()
	ClearAllPendingNPCDialogs()
	ClearAllPendingNPCDialogsExcept(keepEquipAppend bool)
	ClearSilverFallbackConfirm()
	ClearRemovedItemRefs(instanceID int64)
	ClearMohunInspectState()
	ArmSilverFallbackConfirm(actionKey string)
	ConsumeSilverFallbackConfirm(actionKey string) bool
	TrySpendCoins(actionKey string, cost int64, actionDesc string) (usedReserve, usedSilver int64, ok bool)

	HandleFriendRequest(targetID int32, targetName string)
	HandleTeamInvite(selfID, targetID int32)
	OpenNativeWarehouseForm()
	OpenMaterialSynthMenu(npcID int32)
	OpenWuhunPanel() bool
	OpenMohunPanelOnTab(tab int) bool
	OpenMohunHuntPage() bool
	OpenSeePlayerMohunPanel(target *player.Player) bool
	OpenFabaoPanel() bool
	OpenFabaoMasterMenu(npcID int32)
	OpenInlayPanel(equipInstanceID int64)
}

// Env 面板控制器运行时环境与外部查询钩子
type Env[S Session] struct {
	GetStore               func() storage.Store
	FindOnlinePlayerByID   func(charID int32) (*player.Player, bool)
	FindOnlinePlayerByName func(name string) (*player.Player, bool)
	FindOnlineSessionByID  func(charID int32) (S, bool)
	FindOnlineSessionFor   func(target *player.Player) (S, bool)
	FindSceneSessionByID   func(charID int32) (S, bool)
	FindScenePlayerByName  func(name string) (*player.Player, bool)
	ListOnlineSessions     func() []S
	ListOnlinePlayers      func() []*player.Player
	RemoveOfflineFriend    func(targetID, selfID int32)
	BroadcastPlayerTrumpet func(sender string, vipLevel int8, msg string) int
	ResolveItemDetail      func(p *player.Player, itemID int32) (int32, string)
	rankCache              powerRankCache
}

func lockSessionsInOrderSlice[S Session](sessions []S) []S {
	return social.LockSessionsInOrder(sessions)
}

func unlockSessionsInOrderSlice[S Session](locked []S) {
	social.UnlockSessionsInOrder(locked)
}

// NewEnv 创建面板运行时环境
func NewEnv[S Session]() *Env[S] {
	return &Env[S]{}
}

func (e *Env[S]) store() storage.Store {
	if e != nil && e.GetStore != nil {
		return e.GetStore()
	}
	return nil
}

// State 汇总属于 lib/panel 管理的全部业务窗体状态
type State struct {
	ForgeUI       forgePanelState
	WingExpertUI     wingExpertPanelState
	WingReforgeUI    wingReforgePanelState
	CostumeReforgeUI costumeReforgePanelState
	EquipCraftUI     equipCraftPanelState
	EquipAppendUI    equipAppendPanelState
	EquipSocketUI    equipSocketPanelState
	GiftUI           giftPanelState
	AdvancedUI    advancedPanelState
	PowerRankUI   powerRankPanelState
	SeePlayerUI   seePlayerPanelState
	PetMountUI    petMountSessionState
	VipUI         vipPanelState
	BulkAllocUI   bulkAllocPanelState
}

// Reset 重置全部业务面板状态
func (st *State) Reset() {
	if st == nil {
		return
	}
	st.ForgeUI.reset()
	st.WingExpertUI.reset()
	st.WingReforgeUI.reset()
	st.CostumeReforgeUI.reset()
	st.EquipCraftUI.reset()
	st.EquipAppendUI.reset()
	st.EquipSocketUI.reset()
	st.GiftUI.reset()
	st.AdvancedUI.reset()
	st.PowerRankUI.reset()
	st.SeePlayerUI.reset()
	st.PetMountUI.reset()
	st.VipUI.reset()
	st.BulkAllocUI.reset()
}

// ClearPendingDialogs 清理全部等待中的 NPC 对话菜单状态
func (st *State) ClearPendingDialogs(keepEquipAppend bool) {
	if st == nil {
		return
	}
	st.WingExpertUI.pendingDialog = wingExpertDialogNone
	st.CostumeReforgeUI.pendingDialog = costumeReforgeDialogNone
	st.EquipCraftUI.pendingDialog = equipCraftDialogNone
	if !keepEquipAppend {
		st.EquipAppendUI.clearPendingDialog()
	}
	st.EquipSocketUI.clearPendingDialog()
	st.ForgeUI.pendingDialog = forgeDialogNone
	st.VipUI.pendingDialog = vipDialogNone
}

// ClearRemovedItemRefs 清理各面板对已被消耗或移除物品实例的残留引用
func (st *State) ClearRemovedItemRefs(instanceID int64) {
	if st == nil || instanceID == 0 {
		return
	}
	same := func(id int64) bool {
		return id == instanceID || int32(id) == int32(instanceID)
	}
	if same(st.ForgeUI.targetID) {
		st.ForgeUI.targetID = 0
	}
	if same(st.ForgeUI.gemID) {
		st.ForgeUI.gemID = 0
	}
	if same(st.ForgeUI.sacrificeID) {
		st.ForgeUI.sacrificeID = 0
	}
	if same(st.WingExpertUI.leftID) {
		st.WingExpertUI.leftID = 0
	}
	if same(st.WingExpertUI.inspectID) {
		st.WingExpertUI.inspectID = 0
	}
	if same(st.WingReforgeUI.targetID) {
		st.WingReforgeUI.targetID = 0
	}
	if same(st.CostumeReforgeUI.targetID) {
		st.CostumeReforgeUI.targetID = 0
	}
	if same(st.EquipCraftUI.matItemID) {
		st.EquipCraftUI.matItemID = 0
	}
	if same(st.EquipAppendUI.targetID) {
		st.EquipAppendUI.targetID = 0
	}
	if same(st.EquipSocketUI.targetID) {
		st.EquipSocketUI.targetID = 0
	}
	if same(st.EquipSocketUI.pendingTargetID) {
		st.EquipSocketUI.clearPendingDialog()
	}
}

// RemoteShopNPCID 返回当前 VIP 远程商店绑定的 NPC 编号
func (st *State) RemoteShopNPCID() int32 {
	if st == nil {
		return 0
	}
	return st.VipUI.remoteShopNPCID
}

// HasPendingForgeDialog 返回是否有待处理的锻造大师对话
func (st *State) HasPendingForgeDialog() bool {
	return st != nil && st.ForgeUI.pendingDialog != forgeDialogNone
}

// HasPendingWingExpertDialog 返回是否有待处理的羽翼大师对话
func (st *State) HasPendingWingExpertDialog() bool {
	return st != nil && st.WingExpertUI.pendingDialog != wingExpertDialogNone
}

// HasPendingCostumeReforgeDialog 返回是否有待处理的时装洗炼对话
func (st *State) HasPendingCostumeReforgeDialog() bool {
	return st != nil && st.CostumeReforgeUI.pendingDialog != costumeReforgeDialogNone
}

// HasPendingEquipCraftDialog 返回是否有待处理的装备锻造大师对话
func (st *State) HasPendingEquipCraftDialog() bool {
	return st != nil && st.EquipCraftUI.pendingDialog != equipCraftDialogNone
}

// HasPendingEquipAppendDialog 返回是否有待处理的装备追加对话
func (st *State) HasPendingEquipAppendDialog() bool {
	return st != nil && st.EquipAppendUI.pendingDialog != equipAppendDialogNone
}

// HasPendingEquipSocketDialog 返回是否有待处理的装备开孔确认对话
func (st *State) HasPendingEquipSocketDialog() bool {
	return st != nil && st.EquipSocketUI.pendingDialog != equipSocketDialogNone
}

// HasPendingVipDialog 返回是否有待处理的 VIP 特权子菜单对话
func (st *State) HasPendingVipDialog() bool {
	return st != nil && st.VipUI.pendingDialog != vipDialogNone
}

// IsForgePageOpen 判断锻造面板是否开启
func (st *State) IsForgePageOpen() bool { return st != nil && st.ForgeUI.pageOpen }

// IsWingExpertPageOpen 判断羽翼专家面板是否开启
func (st *State) IsWingExpertPageOpen() bool { return st != nil && st.WingExpertUI.pageOpen }

// IsWingReforgePageOpen 判断羽翼洗练面板是否开启
func (st *State) IsWingReforgePageOpen() bool { return st != nil && st.WingReforgeUI.pageOpen }

// IsCostumeReforgePageOpen 判断时装洗炼面板是否开启
func (st *State) IsCostumeReforgePageOpen() bool { return st != nil && st.CostumeReforgeUI.pageOpen }

// IsEquipCraftPageOpen 判断装备锻造大师面板是否开启
func (st *State) IsEquipCraftPageOpen() bool { return st != nil && st.EquipCraftUI.pageOpen }

// IsEquipAppendPageOpen 判断装备追加面板是否开启
func (st *State) IsEquipAppendPageOpen() bool { return st != nil && st.EquipAppendUI.pageOpen }

// IsEquipAppendSelectOpen 判断装备追加属性选择弹窗是否开启
func (st *State) IsEquipAppendSelectOpen() bool { return st != nil && st.EquipAppendUI.selectOpen }

// IsEquipSocketPageOpen 判断装备开孔面板是否开启
func (st *State) IsEquipSocketPageOpen() bool { return st != nil && st.EquipSocketUI.pageOpen }

// IsGiftPageOpen 判断赠礼面板是否开启
func (st *State) IsGiftPageOpen() bool { return st != nil && st.GiftUI.pageOpen }

// IsAdvancedPageOpen 判断人物高级属性面板是否开启
func (st *State) IsAdvancedPageOpen() bool { return st != nil && st.AdvancedUI.pageOpen }

// IsPowerRankPageOpen 判断实力排行榜面板是否开启
func (st *State) IsPowerRankPageOpen() bool { return st != nil && st.PowerRankUI.pageOpen }

// IsSeePlayerPageOpen 判断查看他人面板是否开启
func (st *State) IsSeePlayerPageOpen() bool { return st != nil && st.SeePlayerUI.pageOpen }

// IsVipPageOpen 判断 VIP 特权面板是否开启
func (st *State) IsVipPageOpen() bool { return st != nil && st.VipUI.pageOpen }

// IsBulkAllocPageOpen 判断批量加点面板是否开启
func (st *State) IsBulkAllocPageOpen() bool { return st != nil && st.BulkAllocUI.pageOpen }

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

func (st *forgePanelState) reset() { *st = forgePanelState{} }
func (st *forgePanelState) close() {
	st.pageOpen = false
	st.pendingDialog = 0
	st.subView = 0
	st.detailOpen = false
	st.targetID = 0
	st.gemID = 0
	st.sacrificeID = 0
}

type wingExpertPanelState struct {
	pageOpen      bool
	pendingDialog int8
	leftID        int64
	inspectID     int64
	npcID         int32
}

func (st *wingExpertPanelState) reset() { *st = wingExpertPanelState{} }
func (st *wingExpertPanelState) close() {
	st.pageOpen = false
	st.pendingDialog = wingExpertDialogNone
	st.leftID = 0
	st.inspectID = 0
}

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

func (st *equipCraftPanelState) reset() { *st = equipCraftPanelState{} }
func (st *equipCraftPanelState) close() {
	st.pageOpen = false
	st.pendingDialog = equipCraftDialogNone
	st.subView = 0
	st.bagTab = 0
	st.selectedTemplateID = 0
	st.targetTemplateID = 0
	st.matItemID = 0
}

type equipAppendPanelState struct {
	pageOpen        bool
	selectOpen      bool
	wingMode        bool
	npcID           int32
	targetID        int64
	pendingDialog   int8
	pendingTargetID int64
	pendingOptions  []config.EquipAppendStatDef
	pendingStatKey  string
}

func (st *equipAppendPanelState) clearPendingDialog() {
	st.selectOpen = false
	st.pendingDialog = equipAppendDialogNone
	st.pendingTargetID = 0
	st.pendingOptions = nil
	st.pendingStatKey = ""
}

func (st *equipAppendPanelState) reset() {
	*st = equipAppendPanelState{}
	st.clearPendingDialog()
}

func (st *equipAppendPanelState) close() {
	st.pageOpen = false
	st.wingMode = false
	st.targetID = 0
	st.clearPendingDialog()
}

type wingReforgePanelState struct {
	pageOpen bool
	npcID    int32
	targetID int64
}

func (st *wingReforgePanelState) reset() { *st = wingReforgePanelState{} }
func (st *wingReforgePanelState) close() {
	st.pageOpen = false
	st.targetID = 0
}

type giftPanelState struct {
	pageOpen   bool
	bagTab     int8
	targetID   int32
	targetName string
}

func (st *giftPanelState) reset() { *st = giftPanelState{} }

type advancedPanelState struct {
	pageOpen        bool
	tab             int
	powerSubView    int8
	powerDetailKind int8
}

func (st *advancedPanelState) reset() { *st = advancedPanelState{} }

type seePlayerPanelState struct {
	pageOpen              bool
	tab                   int
	subView               int
	targetID              int32
	targetName            string
	returnToPowerRank     bool
	returnPowerRankTab    int
	returnPowerRankFilter int
	returnPowerRankPage   int
}

func (st *seePlayerPanelState) reset() { *st = seePlayerPanelState{} }
func (st *seePlayerPanelState) close() {
	st.pageOpen = false
	st.subView = ui.SeePlayerSubViewMain
	st.returnToPowerRank = false
	st.returnPowerRankTab = 0
	st.returnPowerRankFilter = 0
	st.returnPowerRankPage = 0
}

type bulkAllocPanelState struct {
	pageOpen      bool
	pendingInputs [5]string
}

func (st *bulkAllocPanelState) close() {
	st.pageOpen = false
	st.pendingInputs = [5]string{}
}

func (st *bulkAllocPanelState) reset() { st.close() }

// 好友封包快捷引用（委托给 lib/social）
type friendSyncEntry = social.FriendSyncEntry

const (
	friendPushAddFriends    = social.FriendPushAddFriends
	friendPushAddBlack      = social.FriendPushAddBlack
	friendGiftIntimacyDelta = social.FriendGiftIntimacyDelta
	MaxFriends              = social.MaxFriends
	MaxBlacklist            = social.MaxBlacklist
)

func buildFriendEntryForPlayer(p *player.Player, online bool, intimacy int32) friendSyncEntry {
	return social.BuildFriendEntryForPlayer(p, online, intimacy)
}

func newFriendSyncPacket(subCmd int8, entries []friendSyncEntry) *protocol.Packet {
	return social.NewFriendSyncPacket(subCmd, entries)
}

func newFriendRemovePacket(charID int32) *protocol.Packet {
	return social.NewFriendRemovePacket(charID)
}

func newFriendIntimacyPacket(charID, intimacy int32) *protocol.Packet {
	return social.NewFriendIntimacyPacket(charID, intimacy)
}
