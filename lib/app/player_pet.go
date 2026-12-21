package app

import (
	"math"
	"strings"

	"tw_wind/lib/pet"
	"tw_wind/lib/protocol"
)

var _ pet.SessionBridge = (*GameSession)(nil)

// Pet 角色携带的宠物实例
type Pet struct {
	ID           int32       `json:"id"`
	Name         string      `json:"name"`
	ModelID      int32       `json:"model_id"`
	Level        int16       `json:"level"`
	AuraScore    int32       `json:"aura_score,omitempty"`
	Active       bool        `json:"active"`
	BackRow      bool        `json:"back_row,omitempty"`
	Following    bool        `json:"following"`
	FollowHidden bool        `json:"follow_hidden,omitempty"`
	HP           int32       `json:"hp"`
	MaxHP        int32       `json:"max_hp"`
	MP           int32       `json:"mp"`
	MaxMP        int32       `json:"max_mp"`
	TotalStats   CombatStats `json:"-"`
}

// PetBaseStats 返回宠物固定基础属性（含基础气血、真气、双攻、双防与速度）
func PetBaseStats() CombatStats {
	return CombatStats{
		MaxHP:   pet.BaseMaxHP,
		MaxMP:   pet.BaseMaxMP,
		PhysAtk: pet.BasePhysAtk,
		MagAtk:  pet.BaseMagAtk,
		PhysDef: pet.BasePhysDef,
		MagDef:  pet.BaseMagDef,
		Speed:   pet.BaseSpeed,
	}
}

// NewDefaultPet 创建默认出战宠物并完成属性计算
func NewDefaultPet(charID int32, ms *MohunSystem) *Pet {
	p := &Pet{
		ID:        pet.DefaultUnitID(charID),
		Name:      pet.DefaultName,
		ModelID:   pet.DefaultModelID,
		Level:     pet.DefaultLevel,
		AuraScore: pet.DefaultAuraScore,
		Active:    true,
		Following: true,
	}
	p.RecalculateStats(ms)
	p.HP = p.MaxHP
	p.MP = p.MaxMP
	return p
}

// RecalculateStats 按固定基础属性与宠物魔魂加成重算宠物战斗属性
func (p *Pet) RecalculateStats(ms *MohunSystem) {
	if p == nil {
		return
	}
	wasFullHP := p.MaxHP > 0 && p.HP >= p.MaxHP
	oldMaxHP := p.MaxHP
	wasFullMP := p.MaxMP <= 0 || p.MP >= p.MaxMP
	oldMaxMP := p.MaxMP

	total := PetBaseStats()
	total.Add(ComputePetMohunEquippedBonus(ms))
	if total.MaxHPPercent > 0 {
		total.MaxHP += int32(math.Round(float64(total.MaxHP) * float64(total.MaxHPPercent) / 10000.0))
	}
	if total.MaxMPPercent > 0 {
		total.MaxMP += int32(math.Round(float64(total.MaxMP) * float64(total.MaxMPPercent) / 10000.0))
	}

	p.AuraScore = pet.NormalizeAuraScore(p.AuraScore)
	p.TotalStats = total
	p.MaxHP = total.MaxHP
	p.MaxMP = total.MaxMP
	p.HP, p.MP = pet.ResolveHPMP(oldMaxHP, p.HP, oldMaxMP, p.MP, p.MaxHP, p.MaxMP, wasFullHP, wasFullMP)
}

func (p *Pet) toInfo(ownerCharID int32) pet.Info {
	if p == nil {
		return pet.Info{OwnerID: ownerCharID}
	}
	auraScore := pet.NormalizeAuraScore(p.AuraScore)
	return pet.Info{
		ID:        p.ID,
		OwnerID:   ownerCharID,
		Name:      p.Name,
		ModelID:   p.ModelID,
		Level:     p.Level,
		StarLevel: pet.StarLevelFromScore(auraScore),
		AuraScore: auraScore,
		Active:    p.Active,
		BackRow:   p.BackRow,
		Following: p.Following,
		HP:        p.HP,
		MaxHP:     p.MaxHP,
		MP:        p.MP,
		MaxMP:     p.MaxMP,
	}
}

func (p *Pet) toAttrSummary(ownerCharID int32) pet.AttrSummary {
	st := p.TotalStats
	return pet.AttrSummary{
		Info:         p.toInfo(ownerCharID),
		PhysAtk:      st.PhysAtk,
		MagAtk:       st.MagAtk,
		PhysDef:      st.PhysDef,
		MagDef:       st.MagDef,
		Speed:        st.Speed,
		Hit:          st.Hit,
		Dodge:        st.Dodge,
		PhysCrit:     st.PhysCrit,
		MagCrit:      st.MagCrit,
		CritDamage:   st.CritDamage,
		DamageBonus:  st.DamageBonus,
		DamageReduce: st.DamageReduce,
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
		created := NewDefaultPet(p.CharID, p.Mohun)
		p.Pets = []*Pet{created}
		return created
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
	for _, entry := range p.Pets {
		if entry != nil && entry.Active {
			return entry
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
	for idx, entry := range p.Pets {
		if entry == nil {
			continue
		}
		entry.ID, entry.Name, entry.ModelID, entry.Level = pet.NormalizeMeta(entry.ID, p.CharID, idx, entry.Name, entry.ModelID, entry.Level)
		entry.AuraScore = pet.NormalizeAuraScore(entry.AuraScore)
		if entry.Active && !entry.FollowHidden {
			entry.Following = true
		} else if !entry.Active {
			entry.Following = false
		}
		entry.RecalculateStats(p.Mohun)
	}
}

// SetActivePet 切换指定宠物的出战或休息状态（默认前方出战）
func (p *Player) SetActivePet(petID int32, active bool) (*Pet, bool) {
	return p.SetActivePetWithPosition(petID, active, false)
}

// SetActivePetWithPosition 切换指定宠物的出战/休息状态并记录前后排站位
func (p *Player) SetActivePetWithPosition(petID int32, active bool, backRow bool) (*Pet, bool) {
	if p == nil {
		return nil, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	var target *Pet
	for _, entry := range p.Pets {
		if entry == nil {
			continue
		}
		if entry.ID == petID || (petID == 0 && target == nil) {
			target = entry
		}
	}
	if target == nil {
		return nil, false
	}
	if active {
		for _, entry := range p.Pets {
			if entry != nil {
				entry.Active = (entry == target)
				entry.Following = (entry == target && !entry.FollowHidden)
			}
		}
		target.BackRow = backRow
		if target.HP <= 0 {
			target.HP = target.MaxHP
		}
		if target.MP <= 0 {
			target.MP = target.MaxMP
		}
	} else {
		target.Active = false
		target.Following = false
	}
	p.recalculatePetsLocked()
	return target, true
}

// RestoreActivePetAfterBattle 战后恢复或校正出战宠物气血并保证非零存活
func (p *Player) RestoreActivePetAfterBattle(battleHP int32, fullRestore bool) {
	p.RestoreActivePetVitalsAfterBattle(battleHP, -1, fullRestore)
}

// RestoreActivePetVitalsAfterBattle 战后恢复或同步出战宠物气血与真气
func (p *Player) RestoreActivePetVitalsAfterBattle(battleHP, battleMP int32, fullRestore bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	entry := p.activePetLocked()
	if entry == nil {
		return
	}
	entry.RecalculateStats(p.Mohun)
	if fullRestore {
		entry.HP = entry.MaxHP
		entry.MP = entry.MaxMP
		return
	}
	entry.HP = pet.ClampPostBattleHP(battleHP, entry.MaxHP)
	if battleMP >= 0 {
		if battleMP > entry.MaxMP {
			entry.MP = entry.MaxMP
		} else {
			entry.MP = battleMP
		}
	}
}

func (s *GameSession) IsInBattleLocked() bool {
	return s.battle != nil && s.battle.active
}

func (s *GameSession) ListPetInfos() []pet.Info {
	if s.player == nil {
		return nil
	}
	s.player.RecalculatePetStats()

	s.player.mu.RLock()
	ownerCharID := s.player.CharID
	out := make([]pet.Info, 0, len(s.player.Pets))
	for _, entry := range s.player.Pets {
		if entry != nil {
			out = append(out, entry.toInfo(ownerCharID))
		}
	}
	s.player.mu.RUnlock()
	return out
}

func (s *GameSession) ActivePetInfo() (pet.Info, bool) {
	if s.player == nil {
		return pet.Info{}, false
	}
	entry := s.player.ActivePet()
	if entry == nil {
		return pet.Info{}, false
	}
	s.player.mu.RLock()
	info := entry.toInfo(s.player.CharID)
	s.player.mu.RUnlock()
	return info, true
}

func (s *GameSession) FindPetAttrSummary(petID int32) (pet.AttrSummary, bool) {
	if s.player == nil {
		return pet.AttrSummary{}, false
	}
	s.player.RecalculatePetStats()

	s.player.mu.RLock()
	defer s.player.mu.RUnlock()
	var target *Pet
	for _, entry := range s.player.Pets {
		if entry != nil && (entry.ID == petID || (petID <= 0 && entry.Active)) {
			target = entry
			break
		}
	}
	if target == nil && len(s.player.Pets) > 0 {
		target = s.player.Pets[0]
	}
	if target == nil {
		return pet.AttrSummary{}, false
	}
	return target.toAttrSummary(s.player.CharID), true
}

func (s *GameSession) SetActivePetByID(petID int32, active bool) (pet.Info, bool) {
	return s.SetActivePetWithPositionByID(petID, active, false)
}

func (s *GameSession) SetActivePetWithPositionByID(petID int32, active bool, backRow bool) (pet.Info, bool) {
	if s.player == nil {
		return pet.Info{}, false
	}
	target, changed := s.player.SetActivePetWithPosition(petID, active, backRow)
	if !changed || target == nil {
		return pet.Info{}, false
	}
	s.player.mu.RLock()
	info := target.toInfo(s.player.CharID)
	s.player.mu.RUnlock()
	return info, true
}

func (s *GameSession) SetPetFollowingByID(petID int32, following bool) (pet.Info, bool) {
	if s.player == nil {
		return pet.Info{}, false
	}
	s.player.mu.Lock()
	defer s.player.mu.Unlock()
	for _, entry := range s.player.Pets {
		if entry != nil && entry.ID == petID {
			entry.Following = following && entry.Active
			entry.FollowHidden = !following
			return entry.toInfo(s.player.CharID), true
		}
	}
	return pet.Info{}, false
}

func (s *GameSession) SyncPetSkills() {
	s.sendPetSkillList()
}

func (s *GameSession) RenamePetByID(petID int32, newName string) (pet.Info, bool) {
	if s.player == nil {
		return pet.Info{}, false
	}
	trimmed := strings.TrimSpace(newName)
	if trimmed == "" {
		return pet.Info{}, false
	}
	s.player.mu.Lock()
	defer s.player.mu.Unlock()
	for _, entry := range s.player.Pets {
		if entry != nil && entry.ID == petID {
			entry.Name = trimmed
			return entry.toInfo(s.player.CharID), true
		}
	}
	return pet.Info{}, false
}

// sendPlayerPets 向客户端同步宠物栏位容量、全部宠物基础资料与当前气血
func (s *GameSession) sendPlayerPets() {
	if s == nil || s.player == nil {
		return
	}
	pet.SendAll(s)
}

// syncActivePetVitals 向客户端推送当前出战宠物气血法力
func (s *GameSession) syncActivePetVitals() {
	if s == nil || s.player == nil {
		return
	}
	pet.SendActiveVitals(s)
}

// handlePetDataPacket 处理宠物属性面板查询请求（OpCode 1127）
func (s *GameSession) handlePetDataPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	pet.HandleDataPacket(s, pkt)
}

// handlePetControlPacket 处理宠物出战、休息、改名与列表查询请求（OpCode 1130）
func (s *GameSession) handlePetControlPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	pet.HandleControlPacket(s, pkt)
}
