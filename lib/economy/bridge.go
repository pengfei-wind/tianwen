package economy

import (
	"math"
	"sync"

	"tw_wind/lib/npc"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
)

// ShopSilverConfirmDialogID 商店储备金不足转银两二次确认弹窗编号
const ShopSilverConfirmDialogID int32 = 360901

const (
	SynthDialogNone int8 = 0
	SynthDialogMain int8 = 1
	SynthDialogHelp int8 = 2
)

// ShopConfirmState 商店储备金不足时的二次确认状态
type ShopConfirmState struct {
	SilverConfirmKey string
	ShopPending      bool
	NPCID            int32
	ProtoID          int32
	Qty              int32
}

// Reset 重置商店二次确认状态
func (st *ShopConfirmState) Reset() {
	if st == nil {
		return
	}
	*st = ShopConfirmState{}
}

// WarehouseState 仓库对话菜单状态
type WarehouseState struct {
	MenuOpen bool
	NPCID    int32
}

// Reset 重置仓库对话菜单状态
func (st *WarehouseState) Reset() {
	if st == nil {
		return
	}
	*st = WarehouseState{}
}

// SynthState 材料合成与批量使用弹窗状态
type SynthState struct {
	PendingBatchConsumableID int64
	PendingDialog            int8
	PendingNPCID             int32
	QuickMode                bool
	cancelMu                 sync.Mutex
	cancelCh                 chan struct{}
}

// Reset 重置材料合成界面弹窗状态
func (st *SynthState) Reset() {
	if st == nil {
		return
	}
	st.PendingBatchConsumableID = 0
	st.PendingDialog = SynthDialogNone
	st.PendingNPCID = 0
	st.QuickMode = false
}

// ResetCancelChannel 取消上一批合成并返回新的取消信号通道
func (st *SynthState) ResetCancelChannel() chan struct{} {
	st.cancelMu.Lock()
	defer st.cancelMu.Unlock()
	if st.cancelCh != nil {
		close(st.cancelCh)
	}
	ch := make(chan struct{})
	st.cancelCh = ch
	return ch
}

// CancelPending 取消当前进行中的材料合成批处理
func (st *SynthState) CancelPending() {
	st.cancelMu.Lock()
	defer st.cancelMu.Unlock()
	if st.cancelCh != nil {
		close(st.cancelCh)
		st.cancelCh = nil
	}
}

// SessionBridge 商业、仓库与材料合成子系统依赖的会话操作接口
type SessionBridge interface {
	LockSession()
	UnlockSession()
	IsClosed() bool
	IsInWorld() bool
	InBattle() bool
	Player() *player.Player
	NPCSession() npc.SessionBridge
	EffectiveVipLevel() int8
	RemoteShopNPCID() int32
	BuybackSynced() bool
	SetBuybackSynced(v bool)
	ShopConfirmState() *ShopConfirmState
	WarehouseState() *WarehouseState
	SynthState() *SynthState
	ClearOtherPendingDialogs()
	ClearRemovedItemRefs(instanceID int64)
	SendPacket(pkt *protocol.Packet) error
	SendSystemNotice(msg string)
	SendFloatingNotice(msg string)
	SendNotice(msg string)
	SendTaskDialog(npcID int16, idx int8, optType int8, text string)
	SendConfirmDialog(dialogID int32, prompt string)
	SendOpenNativeForm(formID int32, mode int16, subCmd int16)
	SendItemSync(item *player.Item, slotTag int8, gridSlot int16)
	BuildItemSyncPacket(subCmd int8, item *player.Item, slotTag int8, gridSlot int16, priceOverride int32, useReserve *bool) *protocol.Packet
	SendInventoryRemove(instanceID int64)
	SyncCurrencyOnly()
	SyncWealth()
	SavePlayer() error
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

func clampNonNegativeInt64ToInt32(v int64) int32 {
	if v < 0 {
		return 0
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}
