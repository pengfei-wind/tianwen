package app

import (
	"fmt"
	"math"
	"strings"

	"tw_wind/lib/protocol"
)

const (
	// DefaultPetModelID 默认宠物精灵龙外观模型编号
	DefaultPetModelID int32 = 312800
	// DefaultPetName 默认宠物名称
	DefaultPetName = "精灵龙"
	// DefaultPetLevel 默认宠物初始等级（不高于人物等级 + 6，避免客户端出战限制）
	DefaultPetLevel int16 = 1

	// 宠物基础固定战斗属性（除生命、双攻、双防外其余基础属性均为 0）
	PetBaseMaxHP   int32 = 15000
	PetBasePhysAtk int32 = 5000
	PetBaseMagAtk  int32 = 5000
	PetBasePhysDef int32 = 5000
	PetBaseMagDef  int32 = 5000

	// PetUnitIDBase 宠物全局单位编号起始偏移，防止多人战场宠物 ID 冲突
	PetUnitIDBase int32 = 500000
)

// Pet 角色携带的宠物实例
type Pet struct {
	ID         int32       `json:"id"`
	Name       string      `json:"name"`
	ModelID    int32       `json:"model_id"`
	Level      int16       `json:"level"`
	Active     bool        `json:"active"`
	Following  bool        `json:"following"`
	HP         int32       `json:"hp"`
	MaxHP      int32       `json:"max_hp"`
	MP         int32       `json:"mp"`
	MaxMP      int32       `json:"max_mp"`
	TotalStats CombatStats `json:"-"`
}

// PetBaseStats 返回宠物固定基础属性（生命 15000、双攻 5000、双防 5000，其余为 0）
func PetBaseStats() CombatStats {
	return CombatStats{
		MaxHP:   PetBaseMaxHP,
		PhysAtk: PetBasePhysAtk,
		MagAtk:  PetBaseMagAtk,
		PhysDef: PetBasePhysDef,
		MagDef:  PetBaseMagDef,
	}
}

// DefaultPetUnitID 生成与角色一一对应的宠物唯一单位编号
func DefaultPetUnitID(charID int32) int32 {
	if charID <= 0 {
		return PetUnitIDBase + 1
	}
	return PetUnitIDBase + charID
}

// NewDefaultPet 创建默认出战宠物并完成属性计算
func NewDefaultPet(charID int32, ms *MohunSystem) *Pet {
	pet := &Pet{
		ID:      DefaultPetUnitID(charID),
		Name:    DefaultPetName,
		ModelID: DefaultPetModelID,
		Level:   DefaultPetLevel,
		Active:  true,
	}
	pet.RecalculateStats(ms)
	pet.HP = pet.MaxHP
	pet.MP = pet.MaxMP
	return pet
}

// RecalculateStats 按固定基础属性与宠物魔魂加成重算宠物战斗属性
func (pet *Pet) RecalculateStats(ms *MohunSystem) {
	if pet == nil {
		return
	}
	wasFullHP := pet.MaxHP > 0 && pet.HP >= pet.MaxHP
	oldMaxHP := pet.MaxHP

	total := PetBaseStats()
	total.Add(ComputePetMohunEquippedBonus(ms))
	if total.MaxHPPercent > 0 {
		total.MaxHP += int32(math.Round(float64(total.MaxHP) * float64(total.MaxHPPercent) / 10000.0))
	}
	if total.MaxMPPercent > 0 {
		total.MaxMP += int32(math.Round(float64(total.MaxMP) * float64(total.MaxMPPercent) / 10000.0))
	}

	pet.TotalStats = total
	pet.MaxHP = total.MaxHP
	pet.MaxMP = total.MaxMP

	if oldMaxHP <= 0 || wasFullHP {
		pet.HP = pet.MaxHP
	} else if pet.HP > pet.MaxHP {
		pet.HP = pet.MaxHP
	}
	if pet.HP < 0 {
		pet.HP = 0
	}
	if pet.MP > pet.MaxMP {
		pet.MP = pet.MaxMP
	}
	if pet.MP < 0 {
		pet.MP = 0
	}
}

// EnsureDefaultPet 确保角色至少拥有一只默认宠物，并补全编号与最新魔魂属性
func (p *Player) EnsureDefaultPet() *Pet {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.Pets) == 0 {
		pet := NewDefaultPet(p.CharID, p.Mohun)
		p.Pets = []*Pet{pet}
		return pet
	}
	p.recalculatePetsLocked()
	return p.activePetLocked()
}

// ActivePet 返回角色当前处于出战状态的宠物
func (p *Player) ActivePet() *Pet {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.activePetLocked()
}

func (p *Player) activePetLocked() *Pet {
	for _, pet := range p.Pets {
		if pet != nil && pet.Active {
			return pet
		}
	}
	return nil
}

// RecalculatePetStats 重算角色名下所有宠物的魔魂加成与属性上限
func (p *Player) RecalculatePetStats() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.recalculatePetsLocked()
}

func (p *Player) recalculatePetsLocked() {
	for idx, pet := range p.Pets {
		if pet == nil {
			continue
		}
		if pet.ID <= 0 {
			pet.ID = DefaultPetUnitID(p.CharID) + int32(idx)
		}
		if strings.TrimSpace(pet.Name) == "" {
			pet.Name = DefaultPetName
		}
		if pet.ModelID <= 0 {
			pet.ModelID = DefaultPetModelID
		}
		if pet.Level <= 0 {
			pet.Level = DefaultPetLevel
		}
		pet.RecalculateStats(p.Mohun)
	}
}

// SetActivePet 切换指定宠物的出战或休息状态
func (p *Player) SetActivePet(petID int32, active bool) (*Pet, bool) {
	if p == nil {
		return nil, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	var target *Pet
	for _, pet := range p.Pets {
		if pet == nil {
			continue
		}
		if pet.ID == petID || (petID == 0 && target == nil) {
			target = pet
		}
	}
	if target == nil {
		return nil, false
	}
	if active {
		for _, pet := range p.Pets {
			if pet != nil {
				pet.Active = (pet == target)
			}
		}
		if target.HP <= 0 {
			target.HP = target.MaxHP
		}
	} else {
		target.Active = false
	}
	p.recalculatePetsLocked()
	return target, true
}

// RestoreActivePetAfterBattle 战后恢复或校正出战宠物气血并保证非零存活
func (p *Player) RestoreActivePetAfterBattle(battleHP int32, fullRestore bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	pet := p.activePetLocked()
	if pet == nil {
		return
	}
	pet.RecalculateStats(p.Mohun)
	if fullRestore {
		pet.HP = pet.MaxHP
		pet.MP = pet.MaxMP
		return
	}
	if battleHP <= 0 {
		pet.HP = 1
	} else if battleHP > pet.MaxHP {
		pet.HP = pet.MaxHP
	} else {
		pet.HP = battleHP
	}
}

// newPetInfoPacket 构造客户端宠物列表条目数据包（OpCode 1127 SubCmd 1）
func newPetInfoPacket(ownerCharID int32, pet *Pet) *protocol.Packet {
	status := int8(0)
	if pet.Active {
		status = 1
	}
	following := int8(0)
	if pet.Following {
		following = 1
	}
	modelID := pet.ModelID
	if modelID <= 0 {
		modelID = DefaultPetModelID
	}
	pkt := protocol.NewPacket(protocol.OpPetData)
	pkt.AddShort(1)
	pkt.AddInt(pet.ID)
	pkt.AddInt(modelID)
	pkt.AddInt(ownerCharID)
	pkt.AddString(pet.Name)
	pkt.AddShort(pet.Level)
	pkt.AddByte(status)
	pkt.AddByte(0)
	pkt.AddByte(following)
	pkt.AddInt(0)
	pkt.AddInt(0)
	pkt.AddShort(0)
	pkt.AddInt(0)
	pkt.AddInt(0)
	pkt.AddByte(0)
	pkt.AddInt(0)
	pkt.AddByte(0)
	pkt.AddInt(0)
	return pkt
}

// newPetVitalsPacket 构造客户端宠物气血法力同步包（OpCode 1127 SubCmd 14）
func newPetVitalsPacket(pet *Pet) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpPetData)
	pkt.AddShort(14)
	pkt.AddInt(pet.ID)
	pkt.AddInt(pet.HP)
	pkt.AddInt(pet.MaxHP)
	pkt.AddInt(pet.MP)
	pkt.AddInt(pet.MaxMP)
	pkt.AddByte(0)
	return pkt
}

// newPetStatusAckPacket 构造客户端宠物出战或休息状态回执（OpCode 1130 SubCmd 10）
func newPetStatusAckPacket(petID int32, status int8) *protocol.Packet {
	return protocol.NewPacket(protocol.OpPetControl).
		AddShort(10).
		AddInt(petID).
		AddByte(status)
}

// sendPlayerPets 向客户端同步宠物栏位容量、全部宠物基础资料与当前气血
func (s *GameSession) sendPlayerPets() {
	if s == nil || s.player == nil {
		return
	}
	s.player.RecalculatePetStats()

	capPkt := protocol.NewPacket(protocol.OpPetControl)
	capPkt.AddShort(61)
	capPkt.AddShort(10)
	_ = s.SendPacket(capPkt)

	s.player.mu.RLock()
	ownerCharID := s.player.CharID
	pets := append([]*Pet(nil), s.player.Pets...)
	s.player.mu.RUnlock()

	for _, pet := range pets {
		if pet == nil {
			continue
		}
		_ = s.SendPacket(newPetInfoPacket(ownerCharID, pet))
		if pet.Active {
			_ = s.SendPacket(newPetVitalsPacket(pet))
		}
	}
}

// syncActivePetVitals 向客户端推送当前出战宠物气血法力
func (s *GameSession) syncActivePetVitals() {
	if s == nil || s.player == nil {
		return
	}
	pet := s.player.ActivePet()
	if pet == nil {
		return
	}
	_ = s.SendPacket(newPetVitalsPacket(pet))
}

// sendPetAttributesPanel 下发宠物属性详情包（OpCode 1127 + Form 8 多页签文本）
func (s *GameSession) sendPetAttributesPanel(subCmd int16, petID int32) {
	if s == nil || s.player == nil {
		return
	}
	s.player.RecalculatePetStats()

	s.player.mu.RLock()
	var target *Pet
	for _, pet := range s.player.Pets {
		if pet != nil && (pet.ID == petID || (petID <= 0 && pet.Active)) {
			target = pet
			break
		}
	}
	if target == nil && len(s.player.Pets) > 0 {
		target = s.player.Pets[0]
	}
	s.player.mu.RUnlock()

	if target == nil {
		return
	}

	modelID := target.ModelID
	if modelID <= 0 {
		modelID = DefaultPetModelID
	}
	st := target.TotalStats
	attrPkt := protocol.NewPacket(protocol.OpPetData).
		AddShort(subCmd).
		AddInt(target.ID).
		AddInt(modelID).
		AddShort(target.Level).
		AddShort(0).
		AddShort(0).
		AddShort(0).
		AddShort(0).
		AddShort(0).
		AddShort(0).
		AddShort(0).
		AddShort(0)
	_ = s.SendPacket(attrPkt)

	stateText := "休息"
	if target.Active {
		stateText = "出战"
	}
	bannerText := fmt.Sprintf("0%s@%d@1_@0%s_@0", target.Name, target.ID, stateText)

	basicLines := []string{
		fmt.Sprintf("名称：%s", target.Name),
		fmt.Sprintf("状态：%s", stateText),
		fmt.Sprintf("等级：%d", target.Level),
		fmt.Sprintf("气血：%d/%d", target.HP, target.MaxHP),
	}
	if target.MaxMP > 0 {
		basicLines = append(basicLines, fmt.Sprintf("真气：%d/%d", target.MP, target.MaxMP))
	}
	tab0 := "0*0" + strings.Join(basicLines, "_")

	combatLines := []string{
		fmt.Sprintf("气血上限：%d", target.MaxHP),
		fmt.Sprintf("物理攻击：%d", st.PhysAtk),
		fmt.Sprintf("法术攻击：%d", st.MagAtk),
		fmt.Sprintf("物理防御：%d", st.PhysDef),
		fmt.Sprintf("法术防御：%d", st.MagDef),
	}
	if target.MaxMP > 0 {
		combatLines = append(combatLines, fmt.Sprintf("真气上限：%d", target.MaxMP))
	}
	if st.Speed > 0 {
		combatLines = append(combatLines, fmt.Sprintf("速度：%d", st.Speed))
	}
	if st.Hit > 0 {
		combatLines = append(combatLines, fmt.Sprintf("命中：%d", st.Hit))
	}
	if st.Dodge > 0 {
		combatLines = append(combatLines, fmt.Sprintf("闪避：%d", st.Dodge))
	}
	if st.PhysCrit > 0 {
		combatLines = append(combatLines, fmt.Sprintf("物理暴击：%.2f%%", float64(st.PhysCrit)/100.0))
	}
	if st.MagCrit > 0 {
		combatLines = append(combatLines, fmt.Sprintf("法术暴击：%.2f%%", float64(st.MagCrit)/100.0))
	}
	if st.CritDamage > 0 {
		combatLines = append(combatLines, fmt.Sprintf("暴击伤害：%.2f%%", float64(st.CritDamage)/100.0))
	}
	if st.DamageBonus > 0 {
		combatLines = append(combatLines, fmt.Sprintf("伤害加成：%.2f%%", float64(st.DamageBonus)/100.0))
	}
	if st.DamageReduce > 0 {
		combatLines = append(combatLines, fmt.Sprintf("伤害减免：%.2f%%", float64(st.DamageReduce)/100.0))
	}
	tab1 := "1*0" + strings.Join(combatLines, "_")
	tab2 := "2*0"
	tab3 := "3*0"

	uiPkt := protocol.NewPacket(protocol.OpUITextInjector).
		AddByte(0).
		AddInt(8021).
		AddShort(1).
		AddString(bannerText).
		AddInt(8005).
		AddShort(4).
		AddString(tab0).
		AddString(tab1).
		AddString(tab2).
		AddString(tab3)
	_ = s.SendPacket(uiPkt)
}

// handlePetDataPacket 处理宠物属性面板查询请求（OpCode 1127）
func (s *GameSession) handlePetDataPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || len(pkt.Elements) == 0 {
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
		s.sendPetAttributesPanel(int16(subCmd), petID)
	default:
		s.sendPlayerPets()
	}
}

// handlePetControlPacket 处理宠物出战、休息、改名与列表查询请求（OpCode 1130）
func (s *GameSession) handlePetControlPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || len(pkt.Elements) == 0 {
		return
	}
	subCmd, ok := pkt.GetInteger(0)
	if !ok {
		return
	}

	switch subCmd {
	case 1:
		s.sendPlayerPets()
	case 10:
		if len(pkt.Elements) < 3 {
			return
		}
		petIDVal, okID := pkt.GetInteger(1)
		statusVal, okSt := pkt.GetInteger(2)
		if !okID || !okSt {
			return
		}
		if s.battle != nil && s.battle.active {
			s.SendFloatingNotice("战斗中无法直接切换宠物出战状态")
			return
		}
		active := statusVal == 1 || statusVal == 3
		pet, changed := s.player.SetActivePet(int32(petIDVal), active)
		if !changed || pet == nil {
			s.SendFloatingNotice("未找到对应宠物")
			return
		}
		ackStatus := int8(0)
		if pet.Active {
			if statusVal == 3 {
				ackStatus = 3
			} else {
				ackStatus = 1
			}
		}
		_ = s.SendPacket(newPetStatusAckPacket(pet.ID, ackStatus))
		s.sendPlayerPets()
		_ = s.SavePlayer()
		if pet.Active {
			s.SendFloatingNotice(fmt.Sprintf("宠物【%s】已出战", pet.Name))
		} else {
			s.SendFloatingNotice(fmt.Sprintf("宠物【%s】已休息", pet.Name))
		}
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
		s.player.mu.Lock()
		ownerCharID := s.player.CharID
		var renamed *Pet
		for _, pet := range s.player.Pets {
			if pet != nil && pet.ID == int32(petIDVal) {
				pet.Name = newName
				renamed = pet
				break
			}
		}
		s.player.mu.Unlock()
		if renamed != nil {
			_ = s.SendPacket(protocol.NewPacket(protocol.OpPetControl).AddShort(15).AddInt(renamed.ID).AddString(renamed.Name))
			_ = s.SendPacket(newPetInfoPacket(ownerCharID, renamed))
			_ = s.SavePlayer()
			s.SendFloatingNotice(fmt.Sprintf("宠物已改名为【%s】", renamed.Name))
		}
	default:
		s.sendPlayerPets()
	}
}
