package tower

import (
	"fmt"

	"tw_wind/lib/fuben"
	"tw_wind/lib/protocol"
)

const (
	DialogNone     int8 = 0
	DialogEntry    int8 = 1
	DialogEarthGod int8 = 2
	DialogBoss     int8 = 3
)

// PanelState 妖塔副本 Form 6 对话框上下文
type PanelState struct {
	PendingDialog int8
	NpcID         int32
	EntityID      int32
	MapID         int32
}

// Reset 重置妖塔对话框上下文状态
func (st *PanelState) Reset() {
	*st = PanelState{}
}

// SessionBridge 妖塔 NPC 菜单与交互依赖的会话操作接口
type SessionBridge interface {
	SendPacket(pkt *protocol.Packet) error
	SendTaskDialogPacket(npcID int16, idxTask int8, status int8, text string)
	ClearOtherTaskDialogsForTower()
}

// MobAppearancePacket 构造巡逻小鬼火的移动实体外观包（OpCode 1014）
func MobAppearancePacket(ent Entity, level int16, sectCode int8) *protocol.Packet {
	modelID := ent.MapModelID
	if modelID <= 0 {
		modelID = MobMapModelID
	}
	if level < 1 {
		level = 1
	}
	return protocol.NewPacket(protocol.OpOtherPlayerAppearance).
		AddInt(ent.ID).
		AddInt(modelID).
		AddInt(0).
		AddInt(0).
		AddInt(0).
		AddInt(0).
		AddShort(level).
		AddShort(ent.X).
		AddShort(ent.Y).
		AddShort(0).
		AddInt(0).
		AddInt(0).
		AddByte(0).
		AddInt(0).
		AddByte(0).
		AddInt(0).
		AddByte(0).
		AddShort(0).
		AddString(ent.Name).
		AddByte(0).
		AddByte(sectCode).
		AddByte(0).
		AddByte(0).
		AddInt(0).
		AddString("").
		AddByte(0).
		AddByte(0).
		AddByte(0).
		AddString("").
		AddByte(0)
}

// OpenEntryMenu 打开李靖元神的玲珑妖塔入口菜单
func OpenEntryMenu(s SessionBridge, st *PanelState, npcID int32) {
	if s == nil || st == nil {
		return
	}
	s.ClearOtherTaskDialogsForTower()
	*st = PanelState{
		PendingDialog: DialogEntry,
		NpcID:         npcID,
	}
	s.SendTaskDialogPacket(0, 0, 1, "李靖元神：玲珑妖塔重重凶险，镇守诸般妖魔；另有太虚四象阵现世。请先结成队伍，再由队长引路历练。")
	s.SendTaskDialogPacket(0, 1, 2, "率队进入【玲珑妖塔·第1层】")
	s.SendTaskDialogPacket(0, 2, 2, "率队进入【太虚四象阵】")
	s.SendTaskDialogPacket(0, 3, 2, "稍后再来")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

// OpenEarthGodMenu 打开入口旁土地公对话菜单，提供返回长安城选项
func OpenEarthGodMenu(mgr *Manager, s SessionBridge, st *PanelState, mapID, earthGodID int32) {
	if mgr == nil || s == nil || st == nil {
		return
	}
	mobs, bosses, floor, ok := mgr.RemainingCounts(mapID)
	if !ok {
		return
	}
	s.ClearOtherTaskDialogsForTower()
	*st = PanelState{
		PendingDialog: DialogEarthGod,
		NpcID:         earthGodID,
		EntityID:      earthGodID,
		MapID:         mapID,
	}
	var prompt string
	if mobs == 0 && bosses == 0 {
		prompt = fmt.Sprintf("土地公：道友已肃清【玲珑妖塔·第%d层】妖魔，北端传送阵可前往下一层。若要暂且离塔，老朽可送诸位返回长安城。", floor)
	} else {
		prompt = fmt.Sprintf("土地公：此处乃【玲珑妖塔·第%d层】，塔内尚余妖魔 %d 处。沿塔道可至北端传送阵前往下一层，如需离塔，老朽可送诸位返回长安城。", floor, mobs+bosses)
	}
	s.SendTaskDialogPacket(0, 0, 1, prompt)
	s.SendTaskDialogPacket(0, 1, 2, "返回长安城")
	s.SendTaskDialogPacket(0, 2, 2, "继续留在当前层")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

// OpenBossDialog 打开妖王挑战对话菜单
func OpenBossDialog(mgr *Manager, s SessionBridge, st *PanelState, mapID, entityID int32) {
	if mgr == nil || s == nil || st == nil {
		return
	}
	ent, _, ok := mgr.GetEntitySnapshot(mapID, entityID)
	if !ok {
		return
	}
	s.ClearOtherTaskDialogsForTower()
	*st = PanelState{
		PendingDialog: DialogBoss,
		NpcID:         entityID,
		EntityID:      entityID,
		MapID:         mapID,
	}
	prompt := fmt.Sprintf("%s（%s）：擅闯玲珑妖塔者，先过吾这一关！", ent.Name, ent.Title)
	s.SendTaskDialogPacket(0, 0, 1, prompt)
	s.SendTaskDialogPacket(0, 1, 2, "迎战妖王")
	s.SendTaskDialogPacket(0, 2, 2, "暂且退避")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

// HandleNPCInteract 处理妖塔内土地公、大怪与巡逻小怪的点击交互
func HandleNPCInteract(mgr *Manager, s SessionBridge, st *PanelState, mapID, npcID int32) (handled bool, triggerMobID int32) {
	if mgr == nil || s == nil || st == nil || !fuben.IsFubenMapID(mapID) {
		return false, 0
	}
	ent, _, ok := mgr.GetEntitySnapshot(mapID, npcID)
	if !ok {
		return false, 0
	}
	receipt := protocol.NewPacket(protocol.OpNPCInteract)
	receipt.AddByte(3)
	_ = s.SendPacket(receipt)
	switch ent.Kind {
	case MonsterEarthGod:
		OpenEarthGodMenu(mgr, s, st, mapID, ent.ID)
		return true, 0
	case MonsterAttackBoss, MonsterDefenseBoss:
		OpenBossDialog(mgr, s, st, mapID, ent.ID)
		return true, 0
	case MonsterMinion:
		return true, ent.ID
	default:
		return true, 0
	}
}
