package skill

import (
	"math"

	"tw_wind/config"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

// Record 单条用于协议下发的角色技能条目
type Record struct {
	Name         string
	ClientID     int32
	Level        int16
	IconID       int32
	ResourceType int8
	Cost         int32
	Category     int8
	Kind         int8
	AutoCast     bool
	Disabled     bool // 战中暂时不可用时置位，客户端置灰并禁止选中
	Group        int8
}

// BuildDisplayRows 组装 Form 187 技能列表页签展示行
func BuildDisplayRows(sectCode, tab, page int, activeToggle string, lookup func(name, shownName string) (level int16, autoCast bool)) []ui.SkillDisplayRow {
	catalogRows := ListRows(sectCode, tab, page)
	if len(catalogRows) == 0 {
		return nil
	}
	rows := make([]ui.SkillDisplayRow, len(catalogRows))
	for i, cat := range catalogRows {
		level := int16(1)
		if tab == TabMenXiu || tab == TabTongXiu || tab == TabLife {
			level = 0
		}
		isToggled := false
		if lookup != nil {
			lvl, autoCast := lookup(cat.Name, cat.ShownName())
			if lvl > 0 {
				level = lvl
			}
			if autoCast {
				isToggled = true
			}
		}
		if activeToggle != "" && cat.Name == activeToggle {
			isToggled = true
		}

		canBindShortcut := false
		if tab == TabMenJi && !cat.CanToggle {
			logic := config.GetSkillLogic(cat.Name)
			canBindShortcut = logic == nil || !logic.IsPassive
		}

		rows[i] = ui.SkillDisplayRow{
			Name:            cat.Name,
			Level:           level,
			MaxLevel:        cat.MaxLevel,
			IconID:          cat.IconID,
			DisplayName:     cat.ShownName(),
			CanToggle:       cat.CanToggle,
			IsToggled:       isToggled,
			CanBindShortcut: canBindShortcut,
		}
	}
	return rows
}

// BuildBattleRecords 构建指定门派全部可下发的主动战斗招式记录
func BuildBattleRecords(sectCode int, lookup func(clientID int32, name string) (level int16, autoCast bool)) []Record {
	records := make([]Record, 0)
	pageCount := PageCount(sectCode, TabMenJi)
	for page := 0; page < pageCount; page++ {
		catalogRows := ListRows(sectCode, TabMenJi, page)
		for idx, cat := range catalogRows {
			logic := config.GetSkillLogic(cat.Name)
			if logic != nil && logic.IsPassive {
				continue
			}
			clientID := ResolveClientID(sectCode, TabMenJi, page, idx, cat.Name)
			lvl := int16(1)
			autoCast := false
			if lookup != nil {
				gotLvl, gotAuto := lookup(clientID, cat.Name)
				if gotLvl > 0 {
					lvl = gotLvl
				}
				autoCast = gotAuto
			}

			kind := int8(21)
			group := int8(0)
			resourceType := int8(0)
			cost := int32(1202)
			if cat.CanToggle {
				group = 1
				kind = 11
			}
			if logic != nil {
				if logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf || (logic.Buff != nil && logic.Formula.EffectType == 0) {
					group = 1
				}
				kind = config.DetermineSkillKind(logic)
				if logic.ConsumeAllSP {
					resourceType = 2
					cost = 10004
				} else if logic.CostMaxHPRate > 0 {
					resourceType = 1
					permille := int32(math.Round(logic.CostMaxHPRate * 1000))
					if permille < 10 {
						permille = 10
					}
					cost = permille*10 + 4
				} else if effCost := logic.EffectiveCostMP(int32(lvl)); effCost > 0 {
					cost = effCost*10 + 2
				}
			}

			records = append(records, Record{
				Name:         cat.ShownName(),
				ClientID:     clientID,
				Level:        lvl,
				IconID:       cat.IconID,
				ResourceType: resourceType,
				Cost:         cost,
				Category:     6,
				Kind:         kind,
				AutoCast:     autoCast,
				Group:        group,
			})
		}
	}
	return records
}

func appendSkillRecord(pkt *protocol.Packet, rec Record) {
	autoVal := int8(0)
	if rec.AutoCast {
		autoVal = 1
	}
	disabledVal := int8(0)
	if rec.Disabled {
		disabledVal = 1
	}
	pkt.AddString(rec.Name)
	pkt.AddInt(rec.ClientID)
	pkt.AddByte(int8(rec.Level))
	pkt.AddInt(0)
	pkt.AddInt(rec.IconID)
	pkt.AddByte(rec.ResourceType)
	pkt.AddInt(rec.Cost)
	pkt.AddByte(rec.Category)
	pkt.AddByte(rec.Kind)
	pkt.AddByte(0)
	pkt.AddByte(autoVal)
	pkt.AddByte(disabledVal)
	pkt.AddByte(rec.Group)
}

// SpecialListPacket 构造角色特技与法宝分组列表包（OpCode 1103 SubCmd 16）
func SpecialListPacket(records []Record) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpSkillPacket)
	pkt.AddByte(16)
	pkt.AddByte(int8(len(records)))
	for _, rec := range records {
		appendSkillRecord(pkt, rec)
	}
	return pkt
}

// BattleSkillPacket 构造单条角色战斗主动技能同步包（OpCode 1103 SubCmd 0）
func BattleSkillPacket(rec Record) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpSkillPacket)
	pkt.AddByte(0)
	pkt.AddByte(1)
	appendSkillRecord(pkt, rec)
	return pkt
}

// BuildPetBattleRecords 构建默认出战宠物战斗技能记录（写入客户端 ax.t）
func BuildPetBattleRecords() []Record {
	return BuildPetBattleRecordsForModel(0)
}

// BuildPetBattleRecordsForModel 按宠物模型编号构建对应主动技能记录（写入客户端 ax.t）
func BuildPetBattleRecordsForModel(modelID int32) []Record {
	skills := config.PetSkillsForModel(modelID)
	records := make([]Record, 0, len(skills))
	for _, logic := range skills {
		if logic == nil {
			continue
		}
		// 客户端 as.java 置灰检查对末位 2/4 一律读取人物蓝量，宠物技能用末位 0 保留耗蓝文本同时避免人物空蓝导致变灰
		cost := int32(0)
		if logic.CostMP > 0 {
			cost = logic.CostMP * 10
		}
		records = append(records, Record{
			Name:         logic.Name,
			ClientID:     logic.ClientID,
			Level:        10,
			IconID:       config.PetSkillIconID(logic.ClientID),
			ResourceType: 0,
			Cost:         cost,
			Category:     6,
			Kind:         config.DetermineSkillKind(logic),
			AutoCast:     false,
			Group:        1,
		})
	}
	return records
}

// PetSkillListPacket 构造宠物战斗技能列表包（OpCode 1103 SubCmd 14，写入客户端 ax.t）
func PetSkillListPacket(records []Record) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpSkillPacket)
	pkt.AddByte(14)
	pkt.AddByte(int8(len(records)))
	for _, rec := range records {
		appendSkillRecord(pkt, rec)
	}
	return pkt
}

// AssistListPacket 保留兼容别名，构造 OpCode 1103 SubCmd 14 列表包
func AssistListPacket(records []Record) *protocol.Packet {
	return PetSkillListPacket(records)
}

// AutoToggleAckPacket 构造自动施放开关回执封包（OpCode 1103 SubCmd 12）
func AutoToggleAckPacket(clientID int32, enabled int8) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpSkillPacket)
	pkt.AddByte(12)
	pkt.AddInt(clientID)
	pkt.AddByte(enabled)
	return pkt
}
