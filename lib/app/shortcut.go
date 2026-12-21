package app

import (
	"strconv"
	"strings"

	"tw_wind/lib/protocol"
	"tw_wind/lib/skill"
)

// ShortcutSlotCount 快捷栏槽位总数，对应客户端 v.c 数组长度（0~9 键、* 键与 # 键）
const ShortcutSlotCount = 12

// ShortcutSlot 单个快捷栏槽位配置，字段顺序对应客户端 OpCode 1523 四元组
type ShortcutSlot struct {
	ActionID int32  `json:"action_id"`
	KeyIndex int8   `json:"key_index"`
	Name     string `json:"name"`
	Extra    int32  `json:"extra"`
}

// DefaultWorldShortcuts 返回主界面默认 12 个快捷栏槽位
// 前五格对应地图与上、下、左、右移动，后续依次为人物属性、背包、聊天、选择对象等常用入口
func DefaultWorldShortcuts() []ShortcutSlot {
	return []ShortcutSlot{
		{ActionID: 6, KeyIndex: 0, Name: "地图", Extra: 0},
		{ActionID: 14, KeyIndex: 1, Name: "上", Extra: 0},
		{ActionID: 15, KeyIndex: 2, Name: "下", Extra: 0},
		{ActionID: 12, KeyIndex: 3, Name: "左", Extra: 0},
		{ActionID: 13, KeyIndex: 4, Name: "右", Extra: 0},
		{ActionID: 28, KeyIndex: 5, Name: "人物属性", Extra: 0},
		{ActionID: 1, KeyIndex: 6, Name: "背包", Extra: 12},
		{ActionID: 10, KeyIndex: 7, Name: "聊天", Extra: 21},
		{ActionID: 11, KeyIndex: 8, Name: "选择对象", Extra: 0},
		{ActionID: 7, KeyIndex: 9, Name: "画质", Extra: 0},
		{ActionID: 8, KeyIndex: 10, Name: "搜索", Extra: 15},
		{ActionID: 30, KeyIndex: 11, Name: "宠物", Extra: 0},
	}
}

// DefaultBattleShortcuts 返回战斗内默认 12 个快捷栏槽位
func DefaultBattleShortcuts() []ShortcutSlot {
	return []ShortcutSlot{
		{ActionID: 20, KeyIndex: 0, Name: "攻击", Extra: 0},
		{ActionID: 21, KeyIndex: 1, Name: "防御", Extra: 0},
		{ActionID: 22, KeyIndex: 2, Name: "保护", Extra: 0},
		{ActionID: 23, KeyIndex: 3, Name: "捕捉", Extra: 0},
		{ActionID: 24, KeyIndex: 4, Name: "道具", Extra: 0},
		{ActionID: 25, KeyIndex: 5, Name: "召唤", Extra: 0},
		{ActionID: 26, KeyIndex: 6, Name: "逃跑", Extra: 0},
		{ActionID: 0, KeyIndex: 7, Name: "", Extra: 0},
		{ActionID: 0, KeyIndex: 8, Name: "", Extra: 0},
		{ActionID: 0, KeyIndex: 9, Name: "", Extra: 0},
		{ActionID: 0, KeyIndex: 10, Name: "", Extra: 0},
		{ActionID: 0, KeyIndex: 11, Name: "", Extra: 0},
	}
}

func normalizeShortcutSlice(slots []ShortcutSlot, defaults []ShortcutSlot) []ShortcutSlot {
	if len(slots) != ShortcutSlotCount {
		out := make([]ShortcutSlot, len(defaults))
		copy(out, defaults)
		return out
	}
	for i := range slots {
		slots[i].KeyIndex = int8(i)
	}
	return slots
}

// EnsureWorldShortcuts 确保角色持有完整的 12 格主界面快捷栏配置
func (p *Player) EnsureWorldShortcuts() []ShortcutSlot {
	if p == nil {
		return DefaultWorldShortcuts()
	}
	p.Config.WorldShortcuts = normalizeShortcutSlice(p.Config.WorldShortcuts, DefaultWorldShortcuts())
	return p.Config.WorldShortcuts
}

// EnsureBattleShortcuts 确保角色持有完整的 12 格战斗快捷栏配置
func (p *Player) EnsureBattleShortcuts() []ShortcutSlot {
	if p == nil {
		return DefaultBattleShortcuts()
	}
	p.Config.BattleShortcuts = normalizeShortcutSlice(p.Config.BattleShortcuts, DefaultBattleShortcuts())
	return p.Config.BattleShortcuts
}

type shortcutMeta struct {
	name  string
	extra int32
}

var builtinShortcutMeta = map[int32]shortcutMeta{
	1:  {name: "背包", extra: 12},
	4:  {name: "坐骑", extra: 0},
	5:  {name: "自动导航", extra: 0},
	6:  {name: "地图", extra: 0},
	7:  {name: "画质", extra: 0},
	8:  {name: "搜索", extra: 15},
	9:  {name: "好友", extra: 12},
	10: {name: "聊天", extra: 21},
	11: {name: "选择对象", extra: 0},
	12: {name: "左", extra: 0},
	13: {name: "右", extra: 0},
	14: {name: "上", extra: 0},
	15: {name: "下", extra: 0},
	16: {name: "信件", extra: 0},
	17: {name: "设置", extra: 0},
	20: {name: "攻击", extra: 0},
	21: {name: "防御", extra: 0},
	22: {name: "保护", extra: 0},
	23: {name: "捕捉", extra: 0},
	24: {name: "道具", extra: 0},
	25: {name: "召唤", extra: 0},
	26: {name: "逃跑", extra: 0},
	27: {name: "自动行走", extra: 0},
	28: {name: "人物属性", extra: 0},
	29: {name: "法宝", extra: 0},
	30: {name: "宠物", extra: 0},
	31: {name: "状态", extra: 0},
	32: {name: "显名", extra: 0},
	33: {name: "显聊", extra: 0},
	34: {name: "原地挂机", extra: 0},
}

func resolveShortcutActionMeta(p *Player, actionID int32) (string, int32) {
	if meta, ok := builtinShortcutMeta[actionID]; ok {
		return meta.name, meta.extra
	}
	if actionID <= 0 {
		return "", 0
	}

	idStr := strconv.FormatInt(int64(actionID), 10)
	if strings.HasPrefix(idStr, "8") && p != nil && p.Bag != nil {
		targetPrefix := uint32(actionID % 1000000)
		p.Bag.mu.RLock()
		defer p.Bag.mu.RUnlock()
		for _, it := range p.Bag.Slots {
			if it == nil || it.Count <= 0 {
				continue
			}
			proto := uint32(it.TemplateID)
			if proto/10000 == targetPrefix {
				return it.Name, it.TemplateID
			}
		}
		return "道具", 0
	}

	if strings.HasPrefix(idStr, "9") && p != nil {
		skillID := (actionID % 90000000) / 10
		records := skill.BuildBattleRecords(int(p.SectCode), func(clientID int32, name string) (int16, bool) {
			if p.Skills.Skills == nil {
				return 0, false
			}
			if sk, ok := p.Skills.Skills[clientID]; ok && sk != nil {
				return sk.Level, sk.AutoCast
			}
			for _, sk := range p.Skills.Skills {
				if sk != nil && sk.Name == name {
					return sk.Level, sk.AutoCast
				}
			}
			return 0, false
		})
		for _, rec := range records {
			if rec.ClientID == skillID {
				return rec.Name, rec.IconID
			}
		}
		if p.Skills.Skills != nil {
			if sk, ok := p.Skills.Skills[skillID]; ok && sk != nil {
				return sk.Name, skillID
			}
		}
		return "技能", skillID
	}

	return "", 0
}

func buildShortcutListPacket(subCmd int8, slots []ShortcutSlot) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpShortcut)
	pkt.AddByte(subCmd)
	pkt.AddByte(int8(len(slots)))
	for _, slot := range slots {
		pkt.AddInt(slot.ActionID)
		pkt.AddByte(slot.KeyIndex)
		pkt.AddString(slot.Name)
		pkt.AddInt(slot.Extra)
	}
	return pkt
}

func buildShortcutUpdatePacket(subCmd int8, slot ShortcutSlot) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpShortcut)
	pkt.AddByte(subCmd)
	pkt.AddInt(slot.ActionID)
	pkt.AddByte(slot.KeyIndex)
	pkt.AddString(slot.Name)
	pkt.AddInt(slot.Extra)
	return pkt
}

func (s *GameSession) sendWorldShortcuts() {
	if s == nil || s.player == nil {
		return
	}
	slots := s.player.EnsureWorldShortcuts()
	_ = s.SendPacket(buildShortcutListPacket(1, slots))
}

func (s *GameSession) sendBattleShortcuts() {
	if s == nil || s.player == nil {
		return
	}
	slots := s.player.EnsureBattleShortcuts()
	_ = s.SendPacket(buildShortcutListPacket(6, slots))
}

func (s *GameSession) handleShortcutPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || pkt == nil || len(pkt.Elements) < 1 {
		return
	}
	subVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	switch int8(subVal) {
	case 4:
		s.sendWorldShortcuts()
	case 9:
		s.sendBattleShortcuts()
	case 2:
		resp := protocol.NewPacket(protocol.OpShortcut)
		resp.AddByte(2)
		resp.AddByte(0)
		_ = s.SendPacket(resp)
	case 3:
		s.applyShortcutUpdate(pkt, false)
	case 7:
		s.applyShortcutUpdate(pkt, true)
	}
}

func (s *GameSession) applyShortcutUpdate(pkt *protocol.Packet, battleMode bool) {
	if len(pkt.Elements) < 3 {
		return
	}
	actionVal, okAct := pkt.GetInteger(1)
	keyVal, okKey := pkt.GetInteger(2)
	if !okAct || !okKey {
		return
	}
	keyIdx := int(keyVal)
	if keyIdx < 0 || keyIdx >= ShortcutSlotCount {
		return
	}

	actionID := int32(actionVal)
	name, extra := resolveShortcutActionMeta(s.player, actionID)
	updated := ShortcutSlot{
		ActionID: actionID,
		KeyIndex: int8(keyIdx),
		Name:     name,
		Extra:    extra,
	}

	var respSubCmd int8
	if battleMode {
		slots := s.player.EnsureBattleShortcuts()
		slots[keyIdx] = updated
		respSubCmd = 8
	} else {
		slots := s.player.EnsureWorldShortcuts()
		slots[keyIdx] = updated
		respSubCmd = 0
	}

	_ = s.SavePlayer()
	_ = s.SendPacket(buildShortcutUpdatePacket(respSubCmd, updated))
}
