package battle

import (
	"math"

	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/social"
)

func actionMarkerBattleEffect(targetID int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      0,
		Text:       "",
		Trailing:   0,
	}
}

func appendBattleEffect(pkt *protocol.Packet, effect BattleEffect) {
	pkt.AddInt(effect.EntityID).
		AddInt(effect.Display).
		AddInt(effect.Code).
		AddInt(effect.EffectType).
		AddInt(effect.Delta).
		AddString(effect.Text).
		AddInt(effect.Trailing)
}

// battleBusyUnlockEffect 构造零副作用的客户端忙碌锁解除效果（EffectType=0 不会改动气血、真气、怒气或状态）
func battleBusyUnlockEffect(entityID int32) BattleEffect {
	return BattleEffect{
		EntityID:   entityID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: 0,
		Delta:      0,
		Text:       "",
		Trailing:   0,
	}
}

// collectSameOwnerUnlockEffects 收集因动作 99 跳过同归属受击回调而可能卡住的单位解除脉冲列表
func collectSameOwnerUnlockEffects(actorID, ownerID, petID int32, effects []BattleEffect) []BattleEffect {
	if len(effects) == 0 || ownerID <= 0 {
		return nil
	}
	var peerID int32
	if petID > 0 {
		switch actorID {
		case ownerID:
			peerID = petID
		case petID:
			peerID = ownerID
		}
	}
	var hasActor, hasPeer, hasOtherOwner bool
	for _, eff := range effects {
		if eff.EntityID <= 0 {
			continue
		}
		if eff.EntityID == actorID {
			hasActor = true
		}
		if peerID > 0 && eff.EntityID == peerID {
			hasPeer = true
		}
		if eff.EntityID != ownerID && (petID <= 0 || eff.EntityID != petID) {
			hasOtherOwner = true
		}
	}
	if !hasPeer {
		return nil
	}
	unlocks := make([]BattleEffect, 0, 2)
	unlocks = append(unlocks, battleBusyUnlockEffect(peerID))
	if !hasOtherOwner && hasActor {
		unlocks = append(unlocks, battleBusyUnlockEffect(actorID))
	}
	return unlocks
}

func appendUniqueUnlockEffect(unlocks []BattleEffect, unitID int32) []BattleEffect {
	if unitID <= 0 {
		return unlocks
	}
	for _, u := range unlocks {
		if u.EntityID == unitID {
			return unlocks
		}
	}
	return append(unlocks, battleBusyUnlockEffect(unitID))
}

// prepareSelfCastActionVisual 将包含施法者尾标的技能特效改走攻击方特效通道（n3 = targetEffect * 10），
// 规避原生客户端 x.java 在施法者与目标相同时跳过自身特效绘制的问题
func prepareSelfCastActionVisual(
	actType, attackerID, attackerEffect, targetEffect int32,
	effects []BattleEffect,
	helperUnitID int32,
	helperNeedsUnlock bool,
) (int32, int32, []BattleEffect, int32) {
	if actType != battleActionSkill || attackerID <= 0 || attackerEffect != 0 || targetEffect <= 100 || targetEffect >= 1000000 || len(effects) == 0 {
		return attackerEffect, targetEffect, effects, 0
	}
	hasSelfTrailing := false
	otherTrailing := make(map[int32]bool)
	for _, eff := range effects {
		if eff.EntityID <= 0 || eff.Trailing != 1 {
			continue
		}
		if eff.EntityID == attackerID {
			hasSelfTrailing = true
		} else {
			otherTrailing[eff.EntityID] = true
		}
	}
	if !hasSelfTrailing || len(otherTrailing) >= 2 {
		return attackerEffect, targetEffect, effects, 0
	}
	if len(otherTrailing) == 0 && (helperUnitID <= 0 || helperUnitID == attackerID) {
		return attackerEffect, targetEffect, effects, 0
	}
	out := make([]BattleEffect, len(effects), len(effects)+1)
	copy(out, effects)
	for i := range out {
		if out[i].EntityID == attackerID {
			out[i].Trailing = 0
		}
	}
	if len(otherTrailing) == 1 {
		return targetEffect * 10, targetEffect, out, 0
	}
	out = append(out, BattleEffect{
		EntityID:   helperUnitID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: 0,
		Delta:      0,
		Text:       "",
		Trailing:   1,
	})
	var extraUnlock int32
	if helperNeedsUnlock {
		extraUnlock = helperUnitID
	}
	return targetEffect * 10, 0, out, extraUnlock
}

// battleRoundSyncTracker 追踪单回合内客户端动画锁与状态结算参与单位，用于生成护卫/复活保护节拍与回合末同步屏障
type battleRoundSyncTracker struct {
	hasAnimatedAction       bool
	unitOrder               []int32
	unitSeen                map[int32]bool
	dotKilled               map[int32]bool
	lastAnimatedAttacker    int32
	lastMonsterAttacker     int32
	lastSameOwnerVisualUnit int32
	pendingInstantAnimUnits map[int32]bool
}

func (t *battleRoundSyncTracker) reset() {
	*t = battleRoundSyncTracker{}
}

func (t *battleRoundSyncTracker) addUnit(unitID int32) {
	if unitID <= 0 {
		return
	}
	if t.unitSeen == nil {
		t.unitSeen = make(map[int32]bool)
	}
	if t.unitSeen[unitID] {
		return
	}
	t.unitSeen[unitID] = true
	t.unitOrder = append(t.unitOrder, unitID)
}

func (t *battleRoundSyncTracker) pacerActorForNextAction(attackerID, actionType int32, attackerIsMonster bool, effects []BattleEffect) int32 {
	if len(t.pendingInstantAnimUnits) == 0 || !attackerIsMonster {
		return 0
	}
	if actionType != battleActionNormal && actionType != battleActionSkill {
		return 0
	}
	var matched int32
	if t.pendingInstantAnimUnits[attackerID] {
		matched = attackerID
	} else {
		for _, eff := range effects {
			if t.pendingInstantAnimUnits[eff.EntityID] {
				matched = eff.EntityID
				break
			}
		}
	}
	if matched == 0 {
		return 0
	}
	t.pendingInstantAnimUnits = nil
	return matched
}

func (t *battleRoundSyncTracker) recordAction(attackerID, actionType, targetEffect int32, attackerIsMonster bool, effects []BattleEffect) {
	switch {
	case attackerID == 0:
		// 同归属解锁脉冲在客户端本身等待 800ms，足以让瞬时动作抵达打击帧
		t.pendingInstantAnimUnits = nil
		for _, eff := range effects {
			if eff.EntityID > 0 && (eff.Code == battleLethalEffectCode || eff.Code == 10) {
				if t.dotKilled == nil {
					t.dotKilled = make(map[int32]bool)
				}
				t.dotKilled[eff.EntityID] = true
			}
		}
		if len(effects) > 0 && effects[0].EntityID > 0 && effects[0].EffectType == 0 && !t.dotKilled[effects[0].EntityID] {
			t.lastSameOwnerVisualUnit = effects[0].EntityID
		}
	case actionType == battleActionNormal || actionType == battleActionSkill:
		t.hasAnimatedAction = true
		t.lastSameOwnerVisualUnit = 0
		if attackerID > 0 {
			t.addUnit(attackerID)
			t.lastAnimatedAttacker = attackerID
			if attackerIsMonster {
				t.lastMonsterAttacker = attackerID
			} else {
				t.pendingInstantAnimUnits = nil
			}
		}
		for _, eff := range effects {
			t.addUnit(eff.EntityID)
		}
	case actionType == battleActionClientInstant:
		if hasReviveBattleEffect(effects) {
			t.hasAnimatedAction = true
			t.lastSameOwnerVisualUnit = 0
			if attackerID > 0 {
				t.addUnit(attackerID)
				t.lastAnimatedAttacker = attackerID
				if t.pendingInstantAnimUnits == nil {
					t.pendingInstantAnimUnits = make(map[int32]bool)
				}
				t.pendingInstantAnimUnits[attackerID] = true
			}
			for _, eff := range effects {
				t.addUnit(eff.EntityID)
			}
			return
		}
		for _, eff := range effects {
			if eff.EntityID > 0 && (eff.Code == battleLethalEffectCode || eff.Code == 10) {
				if t.dotKilled == nil {
					t.dotKilled = make(map[int32]bool)
				}
				t.dotKilled[eff.EntityID] = true
			}
		}
		if attackerID > 0 && !attackerIsMonster {
			t.pendingInstantAnimUnits = nil
		}
	default:
		if attackerID > 0 && !attackerIsMonster {
			t.pendingInstantAnimUnits = nil
		}
	}
}

func (t *battleRoundSyncTracker) buildRoundEndBarrier(fallbackActorID int32) (int32, []BattleEffect, bool) {
	if !t.hasAnimatedAction {
		return 0, nil, false
	}
	effects := make([]BattleEffect, 0, len(t.unitOrder))
	for _, uid := range t.unitOrder {
		if t.dotKilled[uid] {
			continue
		}
		effects = append(effects, battleBusyUnlockEffect(uid))
	}
	if len(effects) == 0 {
		return 0, nil, false
	}
	candidates := []int32{
		t.lastSameOwnerVisualUnit,
		t.lastMonsterAttacker,
		t.lastAnimatedAttacker,
		fallbackActorID,
		effects[0].EntityID,
	}
	var actorID int32
	for _, cid := range candidates {
		if cid > 0 && !t.dotKilled[cid] {
			actorID = cid
			break
		}
	}
	if actorID == 0 {
		return 0, nil, false
	}
	return actorID, effects, true
}

func newBattleEffectsPacket(effectKey int16, effects ...BattleEffect) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpBattleEffect).
		AddShort(effectKey).
		AddInt(int32(len(effects)))
	var seenTrailing map[int32]bool
	for _, effect := range effects {
		if effect.Trailing == 1 {
			if seenTrailing == nil {
				seenTrailing = make(map[int32]bool, len(effects))
			}
			if seenTrailing[effect.EntityID] {
				effect.Trailing = 0
			} else {
				seenTrailing[effect.EntityID] = true
			}
		}
		appendBattleEffect(pkt, effect)
	}
	return pkt
}

func newBattleImmediateEffectsPacket(effects ...BattleEffect) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpBattleInstant).
		AddInt(0).
		AddShort(int16(len(effects)))
	for _, effect := range effects {
		pkt.AddInt(effect.EntityID).
			AddInt(effect.Display).
			AddInt(effect.Code).
			AddShort(int16(effect.EffectType)).
			AddInt(effect.Delta).
			AddString(effect.Text).
			AddInt(effect.Trailing)
	}
	return pkt
}

func newBattleResetPacket(playerID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdReset).
		AddInt(playerID).
		AddByte(0).
		AddInt(0).
		AddInt(0).
		AddInt(0).
		AddInt(0).
		AddByte(0)
}

func newEnterTurnCountdownPacket(playerID, round, countdown int32) *protocol.Packet {
	if countdown <= 0 {
		countdown = 30
	}
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdEnterTurn).
		AddInt(playerID).
		AddByte(0).
		AddInt(round).
		AddInt(countdown).
		AddInt(0).
		AddInt(0)
}

func newBattleEnterTurnPacket(playerID, round int32) *protocol.Packet {
	return newEnterTurnCountdownPacket(playerID, round, 30)
}

const (
	battleAutoFormID int32 = 108

	battleAutoWidgetBox       int32 = 108001
	battleAutoWidgetTitle     int32 = 108002
	battleAutoWidgetSetting   int32 = 108003
	battleAutoWidgetCancel    int32 = 108004
	battleAutoWidgetHide      int32 = 108005
	battleAutoWidgetRounds    int32 = 108006
	battleAutoWidgetMiniPanel int32 = 108007
	battleAutoWidgetMiniText  int32 = 108009
)

// newBattleShowAutoBoxPacket 将客户端已打开的 Form 108 自动战斗栏从最小化展开为完整选择框
func newBattleShowAutoBoxPacket() *protocol.Packet {
	return protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).
		AddInt(battleAutoFormID).
		AddByte(6).
		AddInt(battleAutoWidgetBox).
		AddInt(battleAutoWidgetTitle).
		AddInt(battleAutoWidgetSetting).
		AddInt(battleAutoWidgetCancel).
		AddInt(battleAutoWidgetHide).
		AddInt(battleAutoWidgetRounds).
		AddByte(2).
		AddInt(battleAutoWidgetMiniPanel).
		AddInt(battleAutoWidgetMiniText).
		AddByte(1).
		AddInt(battleAutoWidgetSetting).
		AddByte(0).
		AddByte(0).
		AddByte(0)
}

// shouldPreserveRestoredPetAuto 判断死亡重置后是否需要保留先前缓存的宠物自动技能或防御指令
func shouldPreserveRestoredPetAuto(saved *BattleCommand) bool {
	if saved == nil {
		return false
	}
	return (saved.Action == battleActionSkill && saved.SkillID > 0) || saved.Action == battleActionDefend
}

// restorePetAutoCmdIfClientReset 在死亡重置后恢复客户端默认回退为普攻的宠物自动技能或防御
func restorePetAutoCmdIfClientReset(incoming, saved *BattleCommand) {
	if incoming == nil || saved == nil {
		return
	}
	if incoming.Action != battleActionNormal || incoming.SkillID != 0 {
		return
	}
	if saved.Action == battleActionSkill && saved.SkillID > 0 {
		incoming.Action = saved.Action
		incoming.SkillID = saved.SkillID
		incoming.SkillLevel = saved.SkillLevel
		incoming.TargetID = saved.TargetID
		incoming.TargetPosition = saved.TargetPosition
	} else if saved.Action == battleActionDefend {
		incoming.Action = battleActionDefend
		incoming.SkillID = 0
		incoming.SkillLevel = 0
	}
}

func newBattleRoundPlayPacket(round int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdPlayRound).
		AddInt(1500).
		AddByte(0).
		AddInt(1500).
		AddInt(round).
		AddInt(0).
		AddInt(0)
}

func newBattleFinishPacket(playerID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdFinish).
		AddInt(playerID).
		AddByte(0).
		AddInt(0).
		AddInt(0).
		AddInt(0).
		AddInt(0)
}

func clampBattleRewardInt32(v int64) int32 {
	if v <= 0 {
		return 0
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}

// newBattleRewardPacket 构造客户端原版战后顶部奖励横幅封包（OpCode 1049，子命令 3）
// 该封包须在 OpBattleFinish 之前下发，退出战斗后由客户端自动弹出顶部横幅
func newBattleRewardPacket(exp, petExp, mountExp, silver, cultivation, popularity int32, dropText string) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleReward).
		AddByte(3).
		AddInt(exp).
		AddInt(petExp).
		AddInt(mountExp).
		AddInt(silver).
		AddInt(cultivation).
		AddInt(popularity).
		AddString(dropText).
		AddByte(0).
		AddString("").
		AddString("")
}

func newBattleSpectateEnterPacket(spectatorID int32, campID int16) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdSpectate).
		AddInt(spectatorID).
		AddByte(0).
		AddInt(0).
		AddInt(int32(campID)).
		AddInt(0).
		AddInt(0)
}

func newBattleUnitFledPacket(unitID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdUnitFled).
		AddInt(unitID).
		AddByte(0).
		AddInt(0).
		AddInt(0).
		AddInt(0).
		AddInt(0)
}

func newBattleReadyPacket(unitID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleCommand).AddInt(101).AddInt(unitID)
}

func newBattleActionPacket(
	round, attackerID, targetID, actionType, attackerEffect, targetEffect int32,
	effectKey int16,
	actionName string,
) *protocol.Packet {
	return newBattleActionPacketWithHits(
		round, attackerID, targetID, actionType, 1, attackerEffect, targetEffect, effectKey, actionName,
	)
}

// continuousComboHitCount 计算连续近战普攻下发给客户端的挥砍次数
// 客户端后续伤害包固定间隔 800ms，8 帧普攻约 480ms，3/4 段伤害需多 1 次挥砍覆盖末段弹伤时机，避免提前回位后才弹出伤害
func continuousComboHitCount(executedHits int) int32 {
	if executedHits <= 0 {
		return 1
	}
	if executedHits >= 3 {
		return int32(executedHits + 1)
	}
	return int32(executedHits)
}

// emitContinuousComboWaves 按单波段数拆分连续近战多段动作并下发，波次之间插入零副作用回位屏障以确保客户端完成回位后再发起下一波冲刺
func emitContinuousComboWaves(
	casterID, targetID int32,
	skillName string,
	steps [][]BattleEffect,
	waveSize int,
	emit func(attackerID, actionType, hitCount, attackerEffect, targetID, targetEffect int32, actionName string, effects ...BattleEffect),
) {
	if len(steps) == 0 || emit == nil {
		return
	}
	if waveSize <= 0 || waveSize >= len(steps) {
		waveSize = len(steps)
	}
	for start := 0; start < len(steps); start += waveSize {
		if start > 0 {
			// 下发零挥砍次数的回位屏障，使客户端先清零残留连击计数并完成回位停顿，再触发下一波冲刺
			emit(casterID, battleActionClientFloat, 0, 0, 0, 0, skillName, battleBusyUnlockEffect(casterID))
		}
		end := start + waveSize
		if end > len(steps) {
			end = len(steps)
		}
		wave := steps[start:end]
		emit(casterID, battleActionNormal, continuousComboHitCount(len(wave)), 0, targetID, 0, skillName, wave[0]...)
		for i := 1; i < len(wave); i++ {
			emit(0, battleActionClientFloat, 0, 0, targetID, 0, skillName, wave[i]...)
		}
	}
}

func newBattleActionPacketWithHits(
	round, attackerID, targetID, actionType, hitCount, attackerEffect, targetEffect int32,
	effectKey int16,
	actionName string,
) *protocol.Packet {
	if actionType == battleActionNormal || actionType == battleActionSkill {
		if hitCount <= 0 {
			hitCount = 1
		}
	} else {
		// 非动画动作在客户端不会触发动画结束回调清零 x2.m，写入 0 可确保 m.java:927/973 主动归零，避免污染后续多段连击冲刺
		hitCount = 0
	}
	return protocol.NewPacket(protocol.OpBattleAction).
		AddInt(round).
		AddInt(attackerID).
		AddInt(targetID).
		AddInt(0).
		AddInt(0).
		AddInt(actionType).
		AddInt(0).
		AddInt(hitCount).
		AddInt(attackerEffect).
		AddInt(targetEffect).
		AddInt(int32(effectKey)).
		AddString(actionName)
}

func newBattleCombatantPacket(
	entityID, modelID int32,
	level int16,
	avatarID, camp int16,
	currentHP, maxHP, currentMP, maxMP, unitID int32,
	name string,
	currentSP, combatantType, position int16,
) *protocol.Packet {
	return newBattleCombatantPacketWithAura(
		entityID, modelID, level, avatarID, camp,
		currentHP, maxHP, currentMP, maxMP, unitID,
		name, currentSP, combatantType, position, 0,
	)
}

func newBattleCombatantPacketWithAura(
	entityID, modelID int32,
	level int16,
	avatarID, camp int16,
	currentHP, maxHP, currentMP, maxMP, unitID int32,
	name string,
	currentSP, combatantType, position int16,
	auraScore int32,
) *protocol.Packet {
	controlMarker := int8(1)
	if combatantType == 2 {
		// 参战宠物的状态标志需大于 99 以禁止手动捕捉，同时避免对 100 取模等于 2，
		// 防止勾选“捕捉宝宝”时客户端将出战宠物误判为野生宝宝而改发自动捕捉包
		controlMarker = 101
	}
	return protocol.NewPacket(protocol.OpBattleUnit).
		AddInt(entityID).
		AddInt(modelID).
		AddInt(0).
		AddInt(auraScore).
		AddInt(currentHP).
		AddByte(clampBattleUnitLevel(level)).
		AddShort(avatarID).
		AddShort(camp).
		AddInt(0).
		AddShort(0).
		AddString(name).
		AddShort(currentSP).
		AddShort(combatantType).
		AddShort(position).
		AddInt(unitID).
		AddInt(currentMP).
		AddInt(maxHP).
		AddInt(maxMP).
		AddByte(controlMarker).
		AddInt(0).
		AddByte(0)
}

// appendBattlePlayerPackets 追加参战角色单位封包及防具、武器外观包
func appendBattlePlayerPackets(
	out *[]*protocol.Packet,
	unitID, battleModel int32,
	level, avatarID, camp int16,
	hp, maxHP, mp, maxMP int32,
	name string,
	sp, position int16,
	p *player.Player,
) {
	*out = append(*out, newBattleCombatantPacket(
		unitID, battleModel, level, avatarID, camp,
		hp, maxHP, mp, maxMP, unitID, name, sp, 1, position,
	))
	*out = append(*out, social.NewPlayerArmorAppearancePacket(unitID, player.ResolvePlayerArmorAppearance(p), false))
	weaponClass, weaponImageID, weaponEffectID := player.ResolvePlayerWeaponAppearance(p)
	*out = append(*out, social.BuildPlayerWeaponAppearancePackets(unitID, battleModel, weaponClass, weaponImageID, weaponEffectID, false)...)
}

func newBattleEnemyCombatantPacket(enemy BattleEnemyCombatant, fallbackPos int16) *protocol.Packet {
	pos := enemy.Position
	if pos < 1 {
		pos = fallbackPos
	}
	modelID := enemy.ModelID
	if modelID <= 0 {
		modelID = trialPlayerModelID
	}
	return newBattleCombatantPacket(
		enemy.ID,
		modelID,
		enemy.Level,
		resolveBattleEnemyAvatarID(modelID),
		2,
		enemy.HP,
		enemy.MaxHP,
		enemy.MP,
		enemy.MaxMP,
		enemy.ID,
		enemy.Name,
		0,
		4,
		pos,
	)
}

func clampBattleUnitLevel(level int16) int8 {
	if level < 1 {
		return 1
	}
	if level > maxBattleUnitDisplayLevel {
		return maxBattleUnitDisplayLevel
	}
	return int8(level)
}

func scaleTrialMonsterStat(base int32, level int16, ratePerLevel float64) int32 {
	if base <= 0 {
		return 0
	}
	delta := int(level) - 1
	if delta <= 0 {
		return base
	}
	scaled := math.Round(float64(base) * (1.0 + ratePerLevel*float64(delta)))
	if scaled < 1 {
		return 1
	}
	if scaled >= float64(math.MaxInt32) {
		return math.MaxInt32
	}
	return int32(scaled)
}

func resolveBattleEnemyAvatarID(modelID int32) int16 {
	if modelID >= 100000 && modelID < 300000 {
		tail := modelID % 100
		if (modelID < 200000 && tail >= 11 && tail <= 14) || (modelID >= 200000 && tail >= 21 && tail <= 24) {
			return int16(tail)
		}
	}
	return 0
}

func clampInt16(val, minVal, maxVal int32) int16 {
	if val < minVal {
		return int16(minVal)
	}
	if val > maxVal {
		return int16(maxVal)
	}
	return int16(val)
}

func clampPositiveInt32(val, minVal, maxVal int32) int32 {
	if val < minVal {
		val = minVal
	}
	if maxVal > 0 && val > maxVal {
		val = maxVal
	}
	return val
}

func clampNonNegativeInt32(val, maxVal int32) int32 {
	if val < 0 {
		val = 0
	}
	if maxVal > 0 && val > maxVal {
		val = maxVal
	}
	return val
}
