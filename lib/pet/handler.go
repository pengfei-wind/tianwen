package pet

import (
	"fmt"
	"strings"

	"tw_wind/lib/protocol"
)

// SessionBridge 宠物协议处理器依赖的会话操作接口
type SessionBridge interface {
	SendPacket(pkt *protocol.Packet) error
	SendFloatingNotice(msg string)
	SavePlayer() error
	IsInBattleLocked() bool
	ListPetInfos() []Info
	ActivePetInfo() (Info, bool)
	FindPetAttrSummary(petID int32) (AttrSummary, bool)
	SetActivePetByID(petID int32, active bool) (Info, bool)
	SetActivePetWithPositionByID(petID int32, active bool, backRow bool) (Info, bool)
	SetPetFollowingByID(petID int32, following bool) (Info, bool)
	RenamePetByID(petID int32, newName string) (Info, bool)
	SyncPetSkills()
}

// SendAll 下发宠物星级除数、全部宠物资料、当前出战宠物气血法力、跟随外显与宠物技能列表
func SendAll(s SessionBridge) {
	if s == nil {
		return
	}
	_ = s.SendPacket(StarDivisorPacket(StarScoreDivisor))
	for _, info := range s.ListPetInfos() {
		_ = s.SendPacket(InfoPacket(info))
		if info.Active {
			_ = s.SendPacket(VitalsPacket(info))
			if info.Following {
				_ = s.SendPacket(FollowShowPacket(info))
			}
		}
	}
	s.SyncPetSkills()
}

// SendActiveVitals 同步当前出战宠物气血与法力
func SendActiveVitals(s SessionBridge) {
	if s == nil {
		return
	}
	if info, ok := s.ActivePetInfo(); ok {
		_ = s.SendPacket(VitalsPacket(info))
	}
}

// SendAttributesPanel 下发宠物属性面板封包与四页签文本
func SendAttributesPanel(s SessionBridge, subCmd int16, petID int32) {
	if s == nil {
		return
	}
	summary, ok := s.FindPetAttrSummary(petID)
	if !ok {
		return
	}
	_ = s.SendPacket(AttributesPacket(subCmd, summary.Info))
	_ = s.SendPacket(AttributesTextPacket(summary))
}

// HandleDataPacket 分发宠物资料与属性查询请求（OpCode 1127）
func HandleDataPacket(s SessionBridge, pkt *protocol.Packet) {
	if s == nil || pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	subCmd, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	petID := int32(0)
	if len(pkt.Elements) >= 2 {
		if idVal, okID := pkt.GetInteger(1); okID {
			petID = int32(idVal)
		}
	}

	switch subCmd {
	case 9, 16, 17, 27, 28:
		SendAttributesPanel(s, int16(subCmd), petID)
	default:
		SendAll(s)
	}
}

// HandleControlPacket 分发宠物出战、休息、改名与列表查询请求（OpCode 1130）
func HandleControlPacket(s SessionBridge, pkt *protocol.Packet) {
	if s == nil || pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	subCmd, ok := pkt.GetInteger(0)
	if !ok {
		return
	}

	switch subCmd {
	case 1:
		SendAll(s)
	case 10:
		if len(pkt.Elements) < 3 {
			return
		}
		petIDVal, okID := pkt.GetInteger(1)
		statusVal, okSt := pkt.GetInteger(2)
		if !okID || !okSt {
			return
		}
		if s.IsInBattleLocked() {
			s.SendFloatingNotice("战斗中无法直接切换宠物出战状态")
			return
		}
		active := statusVal == int64(StatusFront) || statusVal == int64(StatusBack)
		backRow := statusVal == int64(StatusBack)
		info, changed := s.SetActivePetWithPositionByID(int32(petIDVal), active, backRow)
		if !changed {
			s.SendFloatingNotice("未找到对应宠物")
			return
		}
		ackStatus := info.StatusByte()
		_ = s.SendPacket(StatusAckPacket(info.ID, ackStatus))
		if !info.Active {
			_ = s.SendPacket(FollowHidePacket(info.OwnerID))
		}
		SendAll(s)
		_ = s.SavePlayer()
		if info.Active {
			if info.BackRow {
				s.SendFloatingNotice(fmt.Sprintf("宠物【%s】已出战（后方）", info.Name))
			} else {
				s.SendFloatingNotice(fmt.Sprintf("宠物【%s】已出战（前方）", info.Name))
			}
		} else {
			s.SendFloatingNotice(fmt.Sprintf("宠物【%s】已休息", info.Name))
		}
	case 48:
		if len(pkt.Elements) < 3 {
			return
		}
		petIDVal, okID := pkt.GetInteger(1)
		flagVal, okFlag := pkt.GetInteger(2)
		if !okID || !okFlag {
			return
		}
		following := flagVal == 1
		info, ok := s.SetPetFollowingByID(int32(petIDVal), following)
		if !ok {
			s.SendFloatingNotice("未找到对应宠物")
			return
		}
		_ = s.SendPacket(InfoPacket(info))
		if following {
			_ = s.SendPacket(FollowShowPacket(info))
			s.SendFloatingNotice(fmt.Sprintf("已显示跟随宠物【%s】", info.Name))
		} else {
			_ = s.SendPacket(FollowHidePacket(info.OwnerID))
			s.SendFloatingNotice(fmt.Sprintf("已隐藏跟随宠物【%s】", info.Name))
		}
		_ = s.SavePlayer()
	case 15:
		if len(pkt.Elements) < 3 {
			return
		}
		petIDVal, okID := pkt.GetInteger(1)
		newName, okName := pkt.GetString(2)
		newName = strings.TrimSpace(newName)
		if !okID || !okName || newName == "" {
			return
		}
		info, ok := s.RenamePetByID(int32(petIDVal), newName)
		if !ok {
			return
		}
		_ = s.SendPacket(RenameAckPacket(info.ID, info.Name))
		_ = s.SendPacket(InfoPacket(info))
		_ = s.SavePlayer()
		s.SendFloatingNotice(fmt.Sprintf("宠物已改名为【%s】", info.Name))
	default:
		SendAll(s)
	}
}
