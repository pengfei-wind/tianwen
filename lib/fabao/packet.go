package fabao

import (
	"fmt"

	"tw_wind/config"
	"tw_wind/lib/protocol"
)

// FloatingPacket 构造地图环绕悬浮法宝协议包（OpCode 1180）
func FloatingPacket(charID int32, show bool, protoID, spriteResID int32) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpFabaoAppearance)
	if !show || protoID == 0 {
		return pkt.AddByte(1).AddInt(charID)
	}
	if spriteResID <= 0 {
		spriteResID = FloatingSpriteID(protoID)
	}
	return pkt.AddByte(0).AddInt(charID).AddInt(0).AddInt(protoID).AddInt(spriteResID)
}

// FormatEmptyCell 返回人物法宝空槽位展示串
func FormatEmptyCell() string {
	return fmt.Sprintf("%%5801616@%d@0@0", EmptyFrame)
}

// FormatCell 返回人物法宝槽位或背包格展示串
func FormatCell(protoID int32, tag int, instanceID int64) string {
	return fmt.Sprintf("#%d@0@%d@%d", uint32(protoID), tag, instanceID)
}

// FormatNameLabel 格式化人物法宝界面下方的选中名称标签
func FormatNameLabel(quality int8, name string) string {
	if name == "" {
		return "名称:"
	}
	return fmt.Sprintf("名称: %s%s", config.QualityColorTag(quality), name)
}
