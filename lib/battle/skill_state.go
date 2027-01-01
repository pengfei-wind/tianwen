package battle

import (
	"sort"

	"tw_wind/config"
	"tw_wind/lib/fabao"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/skill"
)

type skillCooldownState struct {
	RemainingTurns int32
	SkipNextTick   bool
}

func getSkillCooldownRemaining(cds map[int32]*skillCooldownState, clientSkillID int32) int32 {
	if clientSkillID <= 0 || len(cds) == 0 {
		return 0
	}
	if st := cds[clientSkillID]; st != nil && st.RemainingTurns > 0 {
		return st.RemainingTurns
	}
	return 0
}

func skillCooldownApplyEffect(casterID, clientSkillID, turns int32) BattleEffect {
	return BattleEffect{
		EntityID:   casterID,
		Display:    0,
		Code:       clientSkillID * 1000,
		EffectType: battleEffectSkillCooldown,
		Delta:      turns,
		Text:       "",
		Trailing:   0,
	}
}

func skillCooldownTickEffect(unitID, clientSkillID int32) BattleEffect {
	return BattleEffect{
		EntityID:   unitID,
		Display:    0,
		Code:       clientSkillID * 1000,
		EffectType: battleEffectSkillCooldown,
		Delta:      0,
		Text:       "",
		Trailing:   0,
	}
}

func appendSkillCooldownApplyEffect(effects *[]BattleEffect, casterID int32, logic *config.SkillLogic) {
	if effects == nil || casterID <= 0 || logic == nil || logic.CooldownTurns <= 0 || logic.ClientID <= 0 {
		return
	}
	*effects = append(*effects, skillCooldownApplyEffect(casterID, logic.ClientID, int32(logic.CooldownTurns)))
}

func applySkillCooldown(cds *map[int32]*skillCooldownState, logic *config.SkillLogic) {
	if cds == nil || logic == nil || logic.CooldownTurns <= 0 || logic.ClientID <= 0 {
		return
	}
	if *cds == nil {
		*cds = make(map[int32]*skillCooldownState)
	}
	(*cds)[logic.ClientID] = &skillCooldownState{
		RemainingTurns: int32(logic.CooldownTurns),
		SkipNextTick:   true,
	}
}

func tickSkillCooldownsEndOfRound(unitID int32, cds map[int32]*skillCooldownState) []BattleEffect {
	if len(cds) == 0 {
		return nil
	}
	skillIDs := make([]int32, 0, len(cds))
	for skillID := range cds {
		skillIDs = append(skillIDs, skillID)
	}
	sort.Slice(skillIDs, func(i, j int) bool { return skillIDs[i] < skillIDs[j] })

	var effects []BattleEffect
	for _, skillID := range skillIDs {
		st := cds[skillID]
		if st == nil || st.RemainingTurns <= 0 {
			delete(cds, skillID)
			continue
		}
		if st.SkipNextTick {
			st.SkipNextTick = false
			continue
		}
		st.RemainingTurns--
		if unitID > 0 {
			effects = append(effects, skillCooldownTickEffect(unitID, skillID))
		}
		if st.RemainingTurns <= 0 {
			delete(cds, skillID)
		}
	}
	return effects
}

type battleSkillAvailState struct {
	playerDisabled  map[int32]bool
	specialDisabled map[int32]bool
	petDisabled     map[int32]bool
}

func (st *battleSkillAvailState) reset() {
	st.playerDisabled = nil
	st.specialDisabled = nil
	st.petDisabled = nil
}

type battleSkillAvailContext struct {
	Player            *player.Player
	HP                int32
	MaxHP             int32
	MP                int32
	SP                int16
	MaxSP             int16
	Cooldowns         map[int32]*skillCooldownState
	FabaoUsedCounts   map[int32]int32
	OwnPet            *battlePetCombatant
	HasLivingEnemyPet bool
	Buffs             []ActiveBuff
}

func normalizedBattleSectCode(p *player.Player) int {
	if p == nil {
		return int(skill.SectShushan)
	}
	sect := int(p.SectCode)
	if sect < 1 || sect > 8 {
		return int(skill.SectShushan)
	}
	return sect
}

func lookupPlayerSkillForBattlePacket(p *player.Player) func(clientID int32, name string) (int16, bool) {
	return func(clientID int32, name string) (int16, bool) {
		if p == nil || p.Skills.Skills == nil {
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
	}
}

func isBattleSkillTemporarilyUnavailable(logic *config.SkillLogic, skillName string, skillLevel int16, ctx battleSkillAvailContext) bool {
	if logic == nil || logic.ShouldFallbackToNormalAttack() || logic.IsPassive {
		return false
	}
	if getSkillCooldownRemaining(ctx.Cooldowns, logic.ClientID) > 0 {
		return false
	}
	if blocked, _ := isSkillSealedByBuffs(ctx.Buffs, logic); blocked {
		return true
	}
	if logic.RequiresShadowStep && !hasShadowStepBuff(ctx.Buffs) {
		return true
	}
	if logic.TargetOwnPet && (ctx.OwnPet == nil || ctx.OwnPet.HP <= 0) {
		return true
	}
	if logic.TargetEnemyPet && !ctx.HasLivingEnemyPet {
		return true
	}
	if logic.ConsumeAllSP {
		maxSP := ctx.MaxSP
		if maxSP <= 0 {
			maxSP = defaultBattleMaxSP
		}
		return ctx.SP < maxSP
	}
	if logic.MinHPRate > 0 && !logic.MeetsMinHPRequirement(ctx.HP, ctx.MaxHP) {
		return true
	}
	if logic.CostMaxHPRate > 0 {
		costHP := logic.CalcHPCost(ctx.MaxHP)
		if !logic.AllowLowHPCast && costHP > 0 && ctx.HP <= costHP {
			return true
		}
		if logic.CostMP == 0 {
			return false
		}
	}
	costMP := defaultBattleSkillMPCost
	if skill.IsToggleable(skillName) && logic.CostMP == 0 {
		costMP = 0
	} else if effCost := logic.EffectiveCostMP(int32(skillLevel)); effCost > 0 {
		costMP = effCost
	}
	return costMP > 0 && ctx.MP < costMP
}

func isPetSkillTempUnavailable(logic *config.SkillLogic, pet *battlePetCombatant) bool {
	if logic == nil || pet == nil {
		return false
	}
	if getSkillCooldownRemaining(pet.Cooldowns, logic.ClientID) > 0 {
		return false
	}
	if blocked, _ := isSkillSealedByBuffs(pet.Buffs, logic); blocked {
		return true
	}
	return logic.CostMP > 0 && pet.MP < logic.CostMP
}

func boolMapEqual(a, b map[int32]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		if b[k] != va {
			return false
		}
	}
	return true
}

func buildBattleSkillAvailabilityPackets(state *battleSkillAvailState, ctx battleSkillAvailContext) []*protocol.Packet {
	if state == nil || ctx.Player == nil {
		return nil
	}
	sect := normalizedBattleSectCode(ctx.Player)
	records := skill.BuildBattleRecords(sect, lookupPlayerSkillForBattlePacket(ctx.Player))
	newPlayerDisabled := make(map[int32]bool)
	newSpecialDisabled := make(map[int32]bool)
	var pkts []*protocol.Packet

	specialRecords := make([]skill.Record, 0, len(records))
	for i := range records {
		rec := records[i]
		logic := config.GetSkillLogicByID(rec.ClientID)
		if logic == nil {
			logic = config.GetSkillLogic(rec.Name)
		}
		disabled := isBattleSkillTemporarilyUnavailable(logic, rec.Name, rec.Level, ctx)
		rec.Disabled = disabled
		if disabled {
			newPlayerDisabled[rec.ClientID] = true
			newSpecialDisabled[rec.ClientID] = true
		}
		if state.playerDisabled[rec.ClientID] != disabled {
			pkts = append(pkts, skill.BattleSkillPacket(rec))
		}
		rec.Group = 0
		specialRecords = append(specialRecords, rec)
	}

	for _, fbSkill := range ctx.Player.CollectEquippedFabaoSkills() {
		kind := int8(11)
		if logic := config.GetSkillLogicByID(fbSkill.SkillID); logic != nil {
			kind = config.DetermineSkillKind(logic)
		}
		disabled := ctx.FabaoUsedCounts[fbSkill.SkillID] < 1 && fbSkill.CostMP > 0 && ctx.MP < fbSkill.CostMP
		if disabled {
			newSpecialDisabled[fbSkill.SkillID] = true
		}
		specialRecords = append(specialRecords, skill.Record{
			Name:         fbSkill.Name,
			ClientID:     fbSkill.SkillID,
			Level:        1,
			IconID:       fbSkill.IconID,
			ResourceType: 0,
			Cost:         fbSkill.CostMP*10 + 2,
			Category:     6,
			Kind:         kind,
			AutoCast:     false,
			Disabled:     disabled,
			Group:        1,
		})
	}
	if !boolMapEqual(state.specialDisabled, newSpecialDisabled) {
		pkts = append(pkts, skill.SpecialListPacket(specialRecords))
	}

	newPetDisabled := make(map[int32]bool)
	if ctx.OwnPet != nil {
		petRecords := skill.BuildPetBattleRecordsForModel(ctx.OwnPet.ModelID)
		for i := range petRecords {
			logic := config.GetPetSkillLogicByID(petRecords[i].ClientID)
			if isPetSkillTempUnavailable(logic, ctx.OwnPet) {
				petRecords[i].Disabled = true
				newPetDisabled[petRecords[i].ClientID] = true
			}
		}
		if !boolMapEqual(state.petDisabled, newPetDisabled) {
			pkts = append(pkts, skill.PetSkillListPacket(petRecords))
		}
	}

	state.playerDisabled = newPlayerDisabled
	state.specialDisabled = newSpecialDisabled
	state.petDisabled = newPetDisabled
	return pkts
}

func buildSkillAvailResetPackets(state *battleSkillAvailState, p *player.Player, petModelID int32) []*protocol.Packet {
	if state == nil || (len(state.playerDisabled) == 0 && len(state.specialDisabled) == 0 && len(state.petDisabled) == 0) {
		return nil
	}
	var pkts []*protocol.Packet
	if p != nil {
		sect := normalizedBattleSectCode(p)
		records := skill.BuildBattleRecords(sect, lookupPlayerSkillForBattlePacket(p))
		for _, rec := range records {
			if state.playerDisabled[rec.ClientID] {
				pkts = append(pkts, skill.BattleSkillPacket(rec))
			}
		}
		if len(state.specialDisabled) > 0 {
			specialRecords := make([]skill.Record, 0, len(records))
			for _, rec := range records {
				rec.Group = 0
				specialRecords = append(specialRecords, rec)
			}
			for _, fbSkill := range p.CollectEquippedFabaoSkills() {
				kind := int8(11)
				if logic := config.GetSkillLogicByID(fbSkill.SkillID); logic != nil {
					kind = config.DetermineSkillKind(logic)
				}
				specialRecords = append(specialRecords, skill.Record{
					Name:         fbSkill.Name,
					ClientID:     fbSkill.SkillID,
					Level:        1,
					IconID:       fbSkill.IconID,
					ResourceType: 0,
					Cost:         fbSkill.CostMP*10 + 2,
					Category:     6,
					Kind:         kind,
					AutoCast:     false,
					Group:        1,
				})
			}
			pkts = append(pkts, skill.SpecialListPacket(specialRecords))
		}
	}
	if len(state.petDisabled) > 0 && petModelID > 0 {
		pkts = append(pkts, skill.PetSkillListPacket(skill.BuildPetBattleRecordsForModel(petModelID)))
	}
	state.reset()
	return pkts
}

func checkFabaoSkillCastLimit(player *player.Player, usedCounts map[int32]int32, logic *config.SkillLogic) (bool, string) {
	if logic == nil || !fabao.IsSkillID(logic.ClientID) {
		return false, ""
	}
	var maxUses int32
	if player != nil {
		maxUses = player.CountEquippedFabaoSkillUses(logic.ClientID)
	}
	return fabao.CheckCastLimit(logic.ClientID, logic.Name, maxUses, usedCounts)
}

const fabaoEffectDurationTurns int32 = 3

type fabaoEffectState struct {
	RemainingTurns int32
	SkipNextTick   bool
}

func activateFabaoEffect(st *fabaoEffectState) {
	if st == nil {
		return
	}
	st.RemainingTurns = fabaoEffectDurationTurns
	st.SkipNextTick = true
}

func tickFabaoEffectEndOfRound(st *fabaoEffectState) {
	if st == nil || st.RemainingTurns <= 0 {
		return
	}
	if st.SkipNextTick {
		st.SkipNextTick = false
		return
	}
	st.RemainingTurns--
}

func isFabaoEffectActive(st fabaoEffectState) bool {
	return st.RemainingTurns > 0
}

func recordFabaoSkillCast(usedCounts *map[int32]int32, effectState *fabaoEffectState, logic *config.SkillLogic) {
	if logic == nil || !fabao.IsSkillID(logic.ClientID) {
		return
	}
	fabao.RecordCast(usedCounts, logic.ClientID)
	activateFabaoEffect(effectState)
}

// appendFabaoCastGrayEffect 释放法宝特技后向客户端下发冷却置灰效果（EffectType 37），使该技能在本场战斗内灰掉不可再选
func appendFabaoCastGrayEffect(effects *[]BattleEffect, casterID int32, logic *config.SkillLogic) {
	if effects == nil || logic == nil || !fabao.IsSkillID(logic.ClientID) {
		return
	}
	*effects = append(*effects, BattleEffect{
		EntityID:   casterID,
		Display:    0,
		Code:       logic.ClientID * 1000,
		EffectType: battleEffectSkillCooldown,
		Delta:      99,
		Text:       "",
		Trailing:   0,
	})
}

func newSystemNoticePacket(msg string) *protocol.Packet {
	return protocol.NewPacket(protocol.OpSystemNotice).
		AddInt(0).
		AddInt(0).
		AddString(msg).
		AddInt(0)
}

// defendBattleEffect 防御姿态效果，使用 SP 类型 33 避免触发客户端 0 伤害数字
func defendBattleEffect(targetID int32, spGain int16) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      int32(spGain),
		Text:       "防御",
		Trailing:   0,
	}
}

// guardTextBattleEffect 护卫飘字效果，使用 SP 类型 33 仅浮现文字而不触发 0 伤害数字
func guardTextBattleEffect(targetID int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      0,
		Text:       "护卫",
		Trailing:   0,
	}
}

// guardBlockBattleEffects 构造护卫者冲至被护卫者身前格挡的效果列表
// 目标条目使用 0 血量复活动作码触发客户端冲锋位移动画，并由瞬时动作类型立即释放双方忙碌锁，
// 使紧随其后的敌方攻击无需等待 800ms 即可在同帧冲锋碰撞并结算双份受击
func guardBlockBattleEffects(guardID, targetID int32) []BattleEffect {
	return []BattleEffect{
		{
			EntityID:   targetID,
			Display:    0,
			Code:       battleNormalEffectCode,
			EffectType: battleEffectRevive,
			Delta:      0,
			Text:       "",
			Trailing:   0,
		},
		guardTextBattleEffect(guardID),
	}
}

// resolveGuardedAttackVisuals 将触发护卫分摊的普攻动作转为技能近身冲锋编码，使客户端同步展示目标与护卫者的双份受击与扣血
func resolveGuardedAttackVisuals(actionType, attackerEffect int32) (int32, int32) {
	if actionType == battleActionNormal {
		if attackerEffect == 0 {
			return battleActionSkill, 2
		}
		return battleActionSkill, attackerEffect
	}
	return actionType, attackerEffect
}

// collectSkillHitTargetSet 收集本次攻击命中的所有去重目标单位编号
func collectSkillHitTargetSet(hits []config.SkillHitResult, fallbackTargetID int32) map[int32]bool {
	set := make(map[int32]bool, len(hits))
	for _, hit := range hits {
		if hit.IsHeal {
			continue
		}
		tid := hit.TargetID
		if tid == 0 {
			tid = fallbackTargetID
		}
		if tid != 0 {
			set[tid] = true
		}
	}
	return set
}

// isGroupSkillAttack 判断本次技能攻击是否属于群体攻击
func isGroupSkillAttack(logic *config.SkillLogic, hitTargets map[int32]bool) bool {
	if len(hitTargets) > 1 {
		return true
	}
	if logic == nil {
		return false
	}
	return logic.TargetMode == config.SkillTargetMulti || logic.TargetMode == config.SkillTargetAll
}

// canGuardApplyToHit 判断指定护卫者是否可对本次受击触发护卫
// 群体攻击若已直接命中护卫者自身则无法护卫，其余情况均可正常护卫
func canGuardApplyToHit(isGroupAttack bool, hitTargets map[int32]bool, guardID int32) bool {
	if guardID <= 0 {
		return false
	}
	if isGroupAttack && hitTargets[guardID] {
		return false
	}
	return true
}
