package sixiang

import (
	"fmt"
	"strings"

	"tw_wind/lib/fuben"
	"tw_wind/lib/protocol"
)

// 太虚四象阵 Form 6 对话框类型常量
const (
	DialogNone      int8 = 0
	DialogGuide     int8 = 1
	DialogChallenge int8 = 2
	DialogBlessing  int8 = 3
	DialogChest     int8 = 4
)

// PanelState 太虚四象阵对话框上下文状态
type PanelState struct {
	PendingDialog    int8
	NpcID            int32
	EntityID         int32
	MapID            int32
	GuideHasBlessing bool
}

// Reset 重置对话框上下文
func (st *PanelState) Reset() {
	*st = PanelState{}
}

// SessionBridge 太虚四象阵对话交互依赖的会话接口
type SessionBridge interface {
	SendPacket(pkt *protocol.Packet) error
	SendTaskDialogPacket(npcID int16, idxTask int8, status int8, text string)
	ClearOtherTaskDialogsForSixiang()
}

func formatSealListText(seals []EntityKind) string {
	if len(seals) == 0 {
		return "四象封印已尽数破除"
	}
	names := make([]string, 0, len(seals))
	for _, s := range seals {
		if name := s.SealName(); name != "" {
			names = append(names, name)
		}
	}
	return "尚存封印：" + strings.Join(names, "、")
}

func formatBlessingSummary(snap InstanceSnapshot) string {
	parts := make([]string, 0, 3)
	if snap.HealStacks > 0 {
		parts = append(parts, fmt.Sprintf("灵泉回春×%d", snap.HealStacks))
	}
	if snap.FuryStacks > 0 {
		parts = append(parts, fmt.Sprintf("破军战意×%d", snap.FuryStacks))
	}
	if snap.GreedStacks > 0 {
		parts = append(parts, fmt.Sprintf("天机贪婪×%d", snap.GreedStacks))
	}
	if len(parts) == 0 {
		return "暂无天机赐福"
	}
	return "已得赐福：" + strings.Join(parts, "、")
}

// OpenGuideMenu 打开秘境仙使对话菜单，查看封印与赐福状态或离开秘境
func OpenGuideMenu(mgr *Manager, s SessionBridge, st *PanelState, mapID, guideID int32) {
	if mgr == nil || s == nil || st == nil {
		return
	}
	snap, ok := mgr.SnapshotInstance(mapID)
	if !ok {
		return
	}
	s.ClearOtherTaskDialogsForSixiang()
	*st = PanelState{
		PendingDialog:    DialogGuide,
		NpcID:            guideID,
		EntityID:         guideID,
		MapID:            mapID,
		GuideHasBlessing: snap.PendingBlessings > 0,
	}

	var prompt string
	if snap.BossDefeated {
		prompt = fmt.Sprintf("秘境仙使：九天幻尊已伏诛，主坛灵匣现世，道友可开启灵匣或随吾返回长安城。%s。", formatBlessingSummary(snap))
	} else {
		prompt = fmt.Sprintf("秘境仙使：此处乃太虚四象阵，%s。%s。道友可先破四方灵将削其威势，亦可径赴中坛直面幻尊。", formatSealListText(snap.ActiveSeals), formatBlessingSummary(snap))
	}

	s.SendTaskDialogPacket(0, 0, 1, prompt)
	nextIdx := int8(1)
	if snap.PendingBlessings > 0 {
		s.SendTaskDialogPacket(0, nextIdx, 2, "灵坛天机抉择")
		nextIdx++
	}
	s.SendTaskDialogPacket(0, nextIdx, 2, "返回长安城")
	nextIdx++
	s.SendTaskDialogPacket(0, nextIdx, 2, "继续留在阵中")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

// OpenChallengeDialog 打开四象灵将、九天幻尊或太虚心魔挑战确认对话框
func OpenChallengeDialog(mgr *Manager, s SessionBridge, st *PanelState, mapID, entityID int32) {
	if mgr == nil || s == nil || st == nil {
		return
	}
	ent, snap, ok := mgr.GetEntitySnapshot(mapID, entityID)
	if !ok {
		return
	}
	s.ClearOtherTaskDialogsForSixiang()
	*st = PanelState{
		PendingDialog: DialogChallenge,
		NpcID:         entityID,
		EntityID:      entityID,
		MapID:         mapID,
	}

	var prompt string
	switch ent.Kind {
	case EntityFinalBoss:
		if len(snap.ActiveSeals) == 0 {
			prompt = "九天幻尊（太虚主宰）：四象封印尽破……既如此，便以真身会一会诸位道友！"
		} else {
			prompt = fmt.Sprintf("九天幻尊（太虚主宰）：%s！凭尔等也敢径入中坛惊吾清修？", formatSealListText(snap.ActiveSeals))
		}
	case EntityHeartDemon:
		prompt = "太虚心魔（隐藏魔影）：执念不散，心魔自生。能引吾现世者，皆有过人胆魄！"
	default:
		prompt = fmt.Sprintf("%s（%s）：镇守%s乃吾之责，来者休想越雷池一步！", ent.Name, ent.Title, ent.Kind.SealName())
	}

	s.SendTaskDialogPacket(0, 0, 1, prompt)
	s.SendTaskDialogPacket(0, 1, 2, "迎战")
	s.SendTaskDialogPacket(0, 2, 2, "暂且退避")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

// OpenBlessingDialog 打开灵坛天机三选一赐福弹窗
func OpenBlessingDialog(mgr *Manager, s SessionBridge, st *PanelState, mapID int32) {
	if mgr == nil || s == nil || st == nil {
		return
	}
	snap, ok := mgr.SnapshotInstance(mapID)
	if !ok || snap.PendingBlessings <= 0 {
		return
	}
	s.ClearOtherTaskDialogsForSixiang()
	*st = PanelState{
		PendingDialog: DialogBlessing,
		MapID:         mapID,
	}
	s.SendTaskDialogPacket(0, 0, 1, "灵坛震荡，天机显现！请队长择一道赐福佑助全队：")
	s.SendTaskDialogPacket(0, 1, 2, "灵泉回春（恢复气血法力并得四象护佑）")
	s.SendTaskDialogPacket(0, 2, 2, "破军战意（破甲疾攻，险中求胜）")
	s.SendTaskDialogPacket(0, 3, 2, "天机贪婪（敌势更盛，灵晶机缘大增）")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

// OpenChestDialog 打开太虚灵匣开启确认弹窗
func OpenChestDialog(mgr *Manager, s SessionBridge, st *PanelState, mapID, chestID int32) {
	if mgr == nil || s == nil || st == nil {
		return
	}
	if _, _, ok := mgr.GetEntitySnapshot(mapID, chestID); !ok {
		return
	}
	s.ClearOtherTaskDialogsForSixiang()
	*st = PanelState{
		PendingDialog: DialogChest,
		NpcID:         chestID,
		EntityID:      chestID,
		MapID:         mapID,
	}
	s.SendTaskDialogPacket(0, 0, 1, "太虚灵匣光华流转，内蕴霓裳灵晶。是否立即开启？")
	s.SendTaskDialogPacket(0, 1, 2, "开启灵匣")
	s.SendTaskDialogPacket(0, 2, 2, "稍后再开")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

// HandleNPCInteract 处理太虚四象阵内仙使、灵将、幻尊、灵匣与心魔的点击交互
func HandleNPCInteract(mgr *Manager, s SessionBridge, st *PanelState, mapID, npcID int32) bool {
	if mgr == nil || s == nil || st == nil || !fuben.IsFubenMapID(mapID) {
		return false
	}
	ent, _, ok := mgr.GetEntitySnapshot(mapID, npcID)
	if !ok {
		return false
	}
	receipt := protocol.NewPacket(protocol.OpNPCInteract)
	receipt.AddByte(3)
	_ = s.SendPacket(receipt)
	switch ent.Kind {
	case EntityGuide:
		OpenGuideMenu(mgr, s, st, mapID, ent.ID)
	case EntityChest:
		OpenChestDialog(mgr, s, st, mapID, ent.ID)
	default:
		OpenChallengeDialog(mgr, s, st, mapID, ent.ID)
	}
	return true
}
