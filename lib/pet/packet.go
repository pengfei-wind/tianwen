package pet

import (
	"fmt"
	"strings"

	"tw_wind/lib/protocol"
)

// StarDivisorPacket 构造宠物星级除数封包（OpCode 1130 SubCmd 61，对应客户端 av.b）
func StarDivisorPacket(divisor int16) *protocol.Packet {
	return protocol.NewPacket(protocol.OpPetControl).
		AddShort(61).
		AddShort(divisor)
}

// SlotCapacityPacket 兼容旧调用，实际下发宠物星级除数封包（OpCode 1130 SubCmd 61）
func SlotCapacityPacket(capacity int16) *protocol.Packet {
	return StarDivisorPacket(capacity)
}

// InfoPacket 构造客户端宠物列表条目数据包（OpCode 1127 SubCmd 1）
func InfoPacket(info Info) *protocol.Packet {
	status := info.StatusByte()
	following := int8(0)
	if info.Following {
		following = 1
	}
	modelID := info.ModelID
	if modelID <= 0 || modelID == LegacyDefaultModelID {
		modelID = DefaultModelID
	}

	auraScore := NormalizeAuraScore(info.AuraScore)

	pkt := protocol.NewPacket(protocol.OpPetData)
	pkt.AddShort(1)
	pkt.AddInt(info.ID)
	pkt.AddInt(modelID)
	pkt.AddInt(info.OwnerID)
	pkt.AddString(info.Name)
	pkt.AddShort(info.Level)
	pkt.AddByte(status)
	pkt.AddByte(0)
	pkt.AddByte(following)
	pkt.AddInt(0)
	pkt.AddInt(auraScore)
	pkt.AddShort(0)
	pkt.AddInt(0)
	pkt.AddInt(0)
	pkt.AddByte(0)
	pkt.AddInt(0)
	pkt.AddByte(0)
	pkt.AddInt(0)
	return pkt
}

// VitalsPacket 构造客户端宠物气血法力同步包（OpCode 1127 SubCmd 14）
func VitalsPacket(info Info) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpPetData)
	pkt.AddShort(14)
	pkt.AddInt(info.ID)
	pkt.AddInt(info.HP)
	pkt.AddInt(info.MaxHP)
	pkt.AddInt(info.MP)
	pkt.AddInt(info.MaxMP)
	pkt.AddByte(0)
	return pkt
}

// StatusAckPacket 构造客户端宠物出战或休息状态回执（OpCode 1130 SubCmd 10）
func StatusAckPacket(petID int32, status int8) *protocol.Packet {
	return protocol.NewPacket(protocol.OpPetControl).
		AddShort(10).
		AddInt(petID).
		AddByte(status)
}

// RenameAckPacket 构造宠物改名回执封包（OpCode 1130 SubCmd 15）
func RenameAckPacket(petID int32, name string) *protocol.Packet {
	return protocol.NewPacket(protocol.OpPetControl).
		AddShort(15).
		AddInt(petID).
		AddString(name)
}

// FollowShowPacket 构造地图场景显示跟随宠物的封包（OpCode 1127 SubCmd 13）
func FollowShowPacket(info Info) *protocol.Packet {
	modelID := info.ModelID
	if modelID <= 0 || modelID == LegacyDefaultModelID {
		modelID = DefaultModelID
	}
	auraScore := NormalizeAuraScore(info.AuraScore)
	return protocol.NewPacket(protocol.OpPetData).
		AddShort(13).
		AddInt(info.ID).
		AddInt(modelID).
		AddInt(info.OwnerID).
		AddString(info.Name).
		AddInt(auraScore).
		AddByte(0)
}

// FollowHidePacket 构造地图场景隐藏跟随宠物的封包（OpCode 1010 SubCmd 102）
func FollowHidePacket(ownerCharID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpCameraAnchor).
		AddInt(0).
		AddInt(ownerCharID).
		AddShort(0).
		AddShort(0).
		AddShort(0).
		AddInt(0).
		AddShort(102)
}

// AttributesPacket 构造宠物基础属性数据结构封包（OpCode 1127，索引 9 需保持 short，索引 10 为光环分值）
func AttributesPacket(subCmd int16, info Info) *protocol.Packet {
	modelID := info.ModelID
	if modelID <= 0 || modelID == LegacyDefaultModelID {
		modelID = DefaultModelID
	}
	auraScore := NormalizeAuraScore(info.AuraScore)
	return protocol.NewPacket(protocol.OpPetData).
		AddShort(subCmd).
		AddInt(info.ID).
		AddInt(modelID).
		AddShort(info.Level).
		AddShort(0).
		AddShort(0).
		AddShort(0).
		AddShort(0).
		AddShort(0).
		AddShort(0).
		AddInt(auraScore).
		AddShort(0)
}

// FormatAttributesTabs 生成宠物属性面板横幅与四个页签文本
func FormatAttributesTabs(summary AttrSummary) (banner, tab0, tab1, tab2, tab3 string) {
	stateText := "休息"
	if summary.Active {
		if summary.BackRow {
			stateText = "出战（后方）"
		} else {
			stateText = "出战（前方）"
		}
	}
	banner = fmt.Sprintf("0%s@%d@1_@0%s_@0", summary.Name, summary.ID, stateText)

	starLevel := summary.StarLevel
	if starLevel <= 0 {
		starLevel = StarLevelFromScore(summary.AuraScore)
	}
	basicLines := []string{
		fmt.Sprintf("名称：%s", summary.Name),
		fmt.Sprintf("状态：%s", stateText),
		fmt.Sprintf("等级：%d", summary.Level),
		fmt.Sprintf("星级：%d星", starLevel),
		fmt.Sprintf("气血：%d/%d", summary.HP, summary.MaxHP),
	}
	if summary.MaxMP > 0 {
		basicLines = append(basicLines, fmt.Sprintf("真气：%d/%d", summary.MP, summary.MaxMP))
	}
	tab0 = "0*0" + strings.Join(basicLines, "_")

	combatLines := []string{
		fmt.Sprintf("气血上限：%d", summary.MaxHP),
		fmt.Sprintf("物理攻击：%d", summary.PhysAtk),
		fmt.Sprintf("法术攻击：%d", summary.MagAtk),
		fmt.Sprintf("物理防御：%d", summary.PhysDef),
		fmt.Sprintf("法术防御：%d", summary.MagDef),
	}
	if summary.MaxMP > 0 {
		combatLines = append(combatLines, fmt.Sprintf("真气上限：%d", summary.MaxMP))
	}
	if summary.Speed > 0 {
		combatLines = append(combatLines, fmt.Sprintf("速度：%d", summary.Speed))
	}
	if summary.Hit > 0 {
		combatLines = append(combatLines, fmt.Sprintf("命中：%d", summary.Hit))
	}
	if summary.Dodge > 0 {
		combatLines = append(combatLines, fmt.Sprintf("闪避：%d", summary.Dodge))
	}
	if summary.PhysCrit > 0 {
		combatLines = append(combatLines, fmt.Sprintf("物理暴击：%.2f%%", float64(summary.PhysCrit)/100.0))
	}
	if summary.MagCrit > 0 {
		combatLines = append(combatLines, fmt.Sprintf("法术暴击：%.2f%%", float64(summary.MagCrit)/100.0))
	}
	if summary.CritDamage > 0 {
		combatLines = append(combatLines, fmt.Sprintf("暴击伤害：%.2f%%", float64(summary.CritDamage)/100.0))
	}
	if summary.DamageBonus > 0 {
		combatLines = append(combatLines, fmt.Sprintf("伤害加成：%.2f%%", float64(summary.DamageBonus)/100.0))
	}
	if summary.DamageReduce > 0 {
		combatLines = append(combatLines, fmt.Sprintf("伤害减免：%.2f%%", float64(summary.DamageReduce)/100.0))
	}
	tab1 = "1*0" + strings.Join(combatLines, "_")
	tab2 = "2*0"
	tab3 = "3*0"
	return banner, tab0, tab1, tab2, tab3
}

// AttributesTextPacket 构造 Form 8 宠物多页签属性文本注入包（OpCode 2500）
func AttributesTextPacket(summary AttrSummary) *protocol.Packet {
	banner, tab0, tab1, tab2, tab3 := FormatAttributesTabs(summary)
	return protocol.NewPacket(protocol.OpUITextInjector).
		AddByte(0).
		AddInt(FormAttrBannerWidgetID).
		AddShort(1).
		AddString(banner).
		AddInt(FormAttrTabsWidgetID).
		AddShort(4).
		AddString(tab0).
		AddString(tab1).
		AddString(tab2).
		AddString(tab3)
}
