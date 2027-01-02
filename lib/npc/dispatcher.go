package npc

import (
	"fmt"
	"math"
	"sync"
)

// CrystalMallNPCID 仙晶商店全局虚拟商铺编号，不受地图与距离限制
const CrystalMallNPCID int32 = 79001

// VipSupplyVirtualNPCID VIP 随身贵宾补给虚拟商铺编号
const VipSupplyVirtualNPCID int32 = 79002

// VipConsignVirtualNPCID VIP 随身寄售虚拟商铺编号
const VipConsignVirtualNPCID int32 = 79003

// VipExchangeVirtualNPCID VIP 随身兑换虚拟商铺编号
const VipExchangeVirtualNPCID int32 = 79004

// MaterialSynthNPCID 材料合成宗师 NPC ID（西长安城）
const MaterialSynthNPCID int32 = 71006

// WarehouseNPCID 仓库管理员 NPC ID
const WarehouseNPCID int32 = 70039

// EquipCraftNPCID 装备制造（青铜锻造）NPC ID（西长安城锻造铁匠）
const EquipCraftNPCID int32 = 71016

// YunyouNPCID 云游真人 NPC ID
const YunyouNPCID int32 = 70033

// FabaoMasterNPCID 法宝大师 NPC ID（西长安城）
const FabaoMasterNPCID int32 = 71008

// CraftMasterNPCID 装备改良与天工铸造 NPC ID（西长安城锻造大师）
const CraftMasterNPCID int32 = 71005

// AppraiseMasterNPCID 装备鉴定大师 NPC ID（长安城）
const AppraiseMasterNPCID int32 = 70055

// WingExpertNPCID 羽翼专家 NPC ID（西长安城）
const WingExpertNPCID int32 = 71015

// CostumeReforgeNPCID 时装洗炼 NPC ID（西长安城西市仙子）
const CostumeReforgeNPCID int32 = 71010

// TrialSkeletonNPCID 白骨仙灵试炼战斗 NPC ID（长安城火精掉落）
const TrialSkeletonNPCID int32 = 70076

// LiJingTowerNPCID 李靖元神（玲珑妖塔副本入口）NPC ID
const LiJingTowerNPCID int32 = 70017

// ChefuNPCID 长安城车夫 NPC ID
const ChefuNPCID int32 = 70071

// Dispatcher 分发 NPC 点击、确认与购买事件
type Dispatcher struct {
	mu              sync.RWMutex
	catHandlers     map[Category]ActionHandler
	npcHandlers     map[int32]ActionHandler
	pendingConfirms map[int32]int32 // 玩家 ID -> 待确认的 NPC ID
}

var globalDispatcher = NewDispatcher()

// NewDispatcher 创建 NPC 事件分发器
func NewDispatcher() *Dispatcher {
	d := &Dispatcher{
		catHandlers:     make(map[Category]ActionHandler),
		npcHandlers:     make(map[int32]ActionHandler),
		pendingConfirms: make(map[int32]int32),
	}

	d.catHandlers[CategoryShop] = NewShopActionHandler()
	d.catHandlers[CategoryBattle] = NewBattleActionHandler()
	d.catHandlers[CategoryReward] = NewRewardActionHandler()
	d.catHandlers[CategoryRealm] = NewRealmActionHandler()
	d.catHandlers[CategoryDialogue] = NewDialogueActionHandler()
	d.catHandlers[CategoryFunction] = NewDialogueActionHandler()

	d.npcHandlers[WingExpertNPCID] = NewWingExpertActionHandler()           // 西长安城羽翼专家
	d.npcHandlers[MaterialSynthNPCID] = NewMaterialSynthActionHandler()     // 西长安城材料合成
	d.npcHandlers[CraftMasterNPCID] = NewCraftMasterActionHandler()         // 西长安城锻造大师（装备改良）
	d.npcHandlers[AppraiseMasterNPCID] = NewAppraiseMasterActionHandler()   // 长安城鉴定大师（装备鉴定）
	d.npcHandlers[EquipCraftNPCID] = NewEquipCraftActionHandler()           // 西长安城锻造铁匠（制造装备）
	d.npcHandlers[CostumeReforgeNPCID] = NewCostumeReforgeActionHandler()   // 西长安城西市仙子（时装洗炼）
	d.npcHandlers[WarehouseNPCID] = NewWarehouseActionHandler()             // 仓库管理员
	d.npcHandlers[YunyouNPCID] = NewYunyouActionHandler()                   // 云游真人
	d.npcHandlers[FabaoMasterNPCID] = NewFabaoMasterActionHandler()         // 西长安城法宝大师
	d.npcHandlers[LiJingTowerNPCID] = NewLiJingTowerActionHandler()         // 李靖元神（玲珑妖塔入口）
	d.npcHandlers[ChefuNPCID] = NewChefuActionHandler()                     // 长安城车夫

	return d
}

// RegisterCustomHandler 为指定 NPC 注册定制处理器
func (d *Dispatcher) RegisterCustomHandler(npcID int32, handler ActionHandler) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.npcHandlers[npcID] = handler
}

// RegisterCategoryHandler 为指定分类注册默认处理器
func (d *Dispatcher) RegisterCategoryHandler(cat Category, handler ActionHandler) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.catHandlers[cat] = handler
}

// GetHandler 查找 NPC 对应的处理器，优先使用定制处理器
func (d *Dispatcher) GetHandler(def *Definition) ActionHandler {
	d.mu.RLock()
	defer d.mu.RUnlock()

	if handler, exists := d.npcHandlers[def.ID]; exists {
		return handler
	}
	if handler, exists := d.catHandlers[def.Category]; exists {
		return handler
	}
	return d.catHandlers[CategoryDialogue]
}

// RecordPending 记录玩家待确认的 NPC ID
func (d *Dispatcher) RecordPending(playerID int32, npcID int32) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.pendingConfirms[playerID] = npcID
}

// PopPending 取出并清除玩家待确认的 NPC ID
func (d *Dispatcher) PopPending(playerID int32) (int32, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	id, ok := d.pendingConfirms[playerID]
	if ok {
		delete(d.pendingConfirms, playerID)
	}
	return id, ok
}

// ClearPending 清除玩家待确认的 NPC 记录
func (d *Dispatcher) ClearPending(playerID int32) {
	if playerID <= 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.pendingConfirms, playerID)
}

// checkDistance 校验玩家与 NPC 是否同图且在交互距离内
func checkDistance(player PlayerBridge, def *Definition) bool {
	if def.MapID == 0 {
		return true
	}
	mapID, px, py := player.GetPosition()
	if mapID != def.MapID {
		return false
	}
	dx := math.Abs(float64(px - def.X))
	dy := math.Abs(float64(py - def.Y))
	return dx <= 25 && dy <= 25
}

func (d *Dispatcher) dispatchClick(session SessionBridge, npcID int32, subCmd int8, checkDist bool) error {
	def, found := GetNPC(npcID)
	if !found {
		session.SendNotice("目标 NPC 不存在。")
		return fmt.Errorf("npc %d not found", npcID)
	}

	player := session.GetPlayer()
	if player == nil {
		return fmt.Errorf("player not found")
	}

	if checkDist && !checkDistance(player, def) {
		session.SendNotice("距离太远，请走近些再行对话。")
		return fmt.Errorf("too far from npc %d", npcID)
	}

	ctx := &ActionContext{
		Session: session,
		Player:  player,
		NPC:     def,
		SubCmd:  subCmd,
	}

	handler := d.GetHandler(def)
	if err := handler.OnClick(ctx); err != nil {
		return err
	}

	d.RecordPending(player.GetID(), npcID)
	return nil
}

// DispatchClick 处理 NPC 点击事件（OpCode 2405）
func (d *Dispatcher) DispatchClick(session SessionBridge, npcID int32, subCmd int8) error {
	return d.dispatchClick(session, npcID, subCmd, true)
}

// DispatchConfirm 处理弹窗确认事件（OpCode 1176 SubCmd 4）
func (d *Dispatcher) DispatchConfirm(session SessionBridge, npcID int32) error {
	player := session.GetPlayer()
	if player == nil {
		return fmt.Errorf("player not found")
	}

	pendingID, hasPending := d.PopPending(player.GetID())
	if !hasPending || pendingID != npcID {
		// 客户端直连确认时直接使用传入的 npcID
		pendingID = npcID
	}

	def, found := GetNPC(pendingID)
	if !found {
		return fmt.Errorf("pending npc %d not found", pendingID)
	}

	if !checkDistance(player, def) {
		session.SendNotice("距离太远，交互已取消。")
		return fmt.Errorf("too far from npc %d on confirm", pendingID)
	}

	ctx := &ActionContext{
		Session: session,
		Player:  player,
		NPC:     def,
		SubCmd:  4,
	}

	handler := d.GetHandler(def)
	return handler.OnConfirm(ctx)
}

func (d *Dispatcher) dispatchPurchase(session SessionBridge, npcID int32, prototypeID int32, quantity int32, checkDist bool) error {
	def, found := GetNPC(npcID)
	if !found {
		session.SendNotice("目标商店掌柜不存在。")
		return fmt.Errorf("shop npc %d not found", npcID)
	}

	player := session.GetPlayer()
	if player == nil {
		return fmt.Errorf("player not found")
	}

	if checkDist && !checkDistance(player, def) {
		session.SendNotice("离掌柜太远，无法挑选货品。")
		return fmt.Errorf("too far from shop npc %d", npcID)
	}

	ctx := &ActionContext{
		Session: session,
		Player:  player,
		NPC:     def,
	}

	handler := d.GetHandler(def)
	return handler.OnPurchase(ctx, prototypeID, quantity)
}

// DispatchPurchase 处理商店购买事件（OpCode 1033）
func (d *Dispatcher) DispatchPurchase(session SessionBridge, npcID int32, prototypeID int32, quantity int32) error {
	return d.dispatchPurchase(session, npcID, prototypeID, quantity, true)
}

// DispatchClickRemote 忽略距离限制触发指定 NPC 点击，供 VIP 随身商店与随身寄售使用
func (d *Dispatcher) DispatchClickRemote(session SessionBridge, npcID int32, subCmd int8) error {
	return d.dispatchClick(session, npcID, subCmd, false)
}

// DispatchPurchaseRemote 忽略距离限制处理商店购买，供 VIP 随身商店与随身寄售使用
func (d *Dispatcher) DispatchPurchaseRemote(session SessionBridge, npcID int32, prototypeID int32, quantity int32) error {
	return d.dispatchPurchase(session, npcID, prototypeID, quantity, false)
}

// DispatchClick 调用全局分发器处理 NPC 点击
func DispatchClick(session SessionBridge, npcID int32, subCmd int8) error {
	return globalDispatcher.DispatchClick(session, npcID, subCmd)
}

// DispatchClickRemote 调用全局分发器远程触发 NPC 点击
func DispatchClickRemote(session SessionBridge, npcID int32, subCmd int8) error {
	return globalDispatcher.DispatchClickRemote(session, npcID, subCmd)
}

// DispatchConfirm 调用全局分发器处理弹窗确认
func DispatchConfirm(session SessionBridge, npcID int32) error {
	return globalDispatcher.DispatchConfirm(session, npcID)
}

// DispatchPurchase 调用全局分发器处理商店购买
func DispatchPurchase(session SessionBridge, npcID int32, prototypeID int32, quantity int32) error {
	return globalDispatcher.DispatchPurchase(session, npcID, prototypeID, quantity)
}

// DispatchPurchaseRemote 调用全局分发器远程处理商店购买
func DispatchPurchaseRemote(session SessionBridge, npcID int32, prototypeID int32, quantity int32) error {
	return globalDispatcher.DispatchPurchaseRemote(session, npcID, prototypeID, quantity)
}

// RegisterCustomHandler 在全局分发器上为指定 NPC 注册定制处理器
func RegisterCustomHandler(npcID int32, handler ActionHandler) {
	globalDispatcher.RegisterCustomHandler(npcID, handler)
}

// ClearPending 清除指定玩家的待确认状态
func ClearPending(playerID int32) {
	globalDispatcher.ClearPending(playerID)
}
