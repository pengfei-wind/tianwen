package app

import (
	"sync"
	"time"

	"tw_wind/lib/protocol"
)

var (
	battleTimerCfgMu        sync.RWMutex
	battleAckTimeout        = 10 * time.Second
	autoBattleTurnDelay     = 500 * time.Millisecond
	battleManualTurnTimeout = 30 * time.Second
)

func getBattleAckTimeout() time.Duration {
	battleTimerCfgMu.RLock()
	d := battleAckTimeout
	battleTimerCfgMu.RUnlock()
	if d <= 0 {
		return 10 * time.Second
	}
	return d
}

func getAutoBattleTurnDelay() time.Duration {
	battleTimerCfgMu.RLock()
	d := autoBattleTurnDelay
	battleTimerCfgMu.RUnlock()
	if d <= 0 {
		return 500 * time.Millisecond
	}
	return d
}

func getBattleManualTurnTimeout() time.Duration {
	battleTimerCfgMu.RLock()
	d := battleManualTurnTimeout
	battleTimerCfgMu.RUnlock()
	if d <= 0 {
		return 30 * time.Second
	}
	return d
}

// SetBattleManualTurnTimeoutForTest 调整手动回合超时自动攻击时限并返回恢复函数（测试用）
func SetBattleManualTurnTimeoutForTest(d time.Duration) func() {
	battleTimerCfgMu.Lock()
	prev := battleManualTurnTimeout
	if d > 0 {
		battleManualTurnTimeout = d
	}
	battleTimerCfgMu.Unlock()
	return func() {
		battleTimerCfgMu.Lock()
		battleManualTurnTimeout = prev
		battleTimerCfgMu.Unlock()
	}
}

// SetAutoBattleTurnDelayForTest 调整自动战斗回合延迟并返回恢复函数（测试用）
func SetAutoBattleTurnDelayForTest(d time.Duration) func() {
	battleTimerCfgMu.Lock()
	prev := autoBattleTurnDelay
	if d > 0 {
		autoBattleTurnDelay = d
	}
	battleTimerCfgMu.Unlock()
	return func() {
		battleTimerCfgMu.Lock()
		autoBattleTurnDelay = prev
		battleTimerCfgMu.Unlock()
	}
}

// battleAckController 统一管理单人、组队与切磋的动画播放确认超时定时器
type battleAckController struct {
	timer *time.Timer
}

func (c *battleAckController) stopLocked() {
	if c != nil && c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
}

func (c *battleAckController) scheduleLocked(canSchedule bool, onTimeout func()) {
	c.scheduleAfterLocked(canSchedule, getBattleAckTimeout(), onTimeout)
}

func (c *battleAckController) scheduleAfterLocked(canSchedule bool, delay time.Duration, onTimeout func()) {
	if c == nil || !canSchedule || delay <= 0 || onTimeout == nil {
		return
	}
	c.stopLocked()
	c.timer = time.AfterFunc(delay, onTimeout)
}

// battleFighterSnapshot 统一参战角色的初始外观与基础属性快照
type battleFighterSnapshot struct {
	name        string
	sectID      int16
	avatarID    int16
	level       int16
	modelID     int32
	maxHP       int32
	maxMP       int32
	maxSP       int16
	position    int16
	speed       int16
	curseResist int16
	baseStats   battleCombatantStats
	pet         *battlePetCombatant
}

func captureBattleFighterSnapshot(p *Player, camp, slot int16, isSpar bool) battleFighterSnapshot {
	p.RecalculateStats()
	modelID := p.SpriteID
	if modelID <= 0 {
		modelID = trialPlayerModelID
	}
	weaponClass, _, _ := resolvePlayerWeaponAppearance(p)
	modelID = resolveBattleSpriteID(modelID, weaponClass, p.SectCode)

	name := p.Name
	if name == "" {
		name = "玩家"
	}
	speed := p.TotalStats.Speed
	if !isSpar && speed <= 0 {
		speed = 100
	}
	playerPos, _ := resolvePlayerAndPetBattlePositions(p, slot)
	return battleFighterSnapshot{
		name:        name,
		sectID:      p.SectID,
		avatarID:    ResolvePlayerAvatarID(p.SpriteID, p.RaceCode, p.Gender),
		level:       int16(p.Level),
		modelID:     modelID,
		maxHP:       p.TotalStats.MaxHP,
		maxMP:       p.TotalStats.MaxMP,
		maxSP:       resolvePlayerMaxSP(p),
		position:    playerPos,
		speed:       speed,
		curseResist: p.TotalStats.CurseResist,
		baseStats:   capturePlayerCombatantStats(p, p.CharID),
		pet:         newBattlePetCombatantFromPlayer(p, camp, slot, isSpar),
	}
}

// battleGuardCandidate 描述可参与护卫拦截的角色及其出战宠物
type battleGuardCandidate struct {
	unitID        int32
	hp            *int32
	guardTargetID *int32
	buffs         []ActiveBuff
	pet           *battlePetCombatant
	ref           any
}

// findActiveBattleGuard 在候选列表内查找当前生效且未受冰冻/魅惑影响的护卫单位
func findActiveBattleGuard(
	candidates []battleGuardCandidate,
	targetID int32,
	hitIdx int,
	breakGuardAfterFirst bool,
	isGroupAttack bool,
	hitTargets map[int32]bool,
) (guardUnitID int32, guardHP *int32, guardOwnerRef any, found bool) {
	if targetID <= 0 || (hitIdx > 0 && breakGuardAfterFirst) {
		return 0, nil, nil, false
	}
	for _, c := range candidates {
		if c.hp != nil && *c.hp > 0 && c.guardTargetID != nil && *c.guardTargetID == targetID &&
			c.unitID != targetID && !isFrozenBuffs(c.buffs) &&
			canGuardApplyToHit(isGroupAttack, hitTargets, c.unitID) {
			if breakGuardAfterFirst && hitIdx == 0 {
				*c.guardTargetID = 0
			}
			return c.unitID, c.hp, c.ref, true
		}
		if c.pet != nil && c.pet.HP > 0 && c.pet.guardTargetID == targetID &&
			c.pet.ID != targetID && !isFrozenBuffs(c.pet.Buffs) && !isCharmedActionActive(c.pet.Buffs) &&
			canGuardApplyToHit(isGroupAttack, hitTargets, c.pet.ID) {
			if breakGuardAfterFirst && hitIdx == 0 {
				c.pet.guardTargetID = 0
			}
			return c.pet.ID, &c.pet.HP, nil, true
		}
	}
	return 0, nil, nil, false
}

// appendSpectateFighterSnapshot 追加观战入场所需的参战角色与出战宠物初始化封包及即时状态
func appendSpectateFighterSnapshot(
	unitPackets *[]*protocol.Packet,
	immEffects *[]BattleEffect,
	unitID, modelID int32,
	level, avatarID, camp int16,
	hp, maxHP, mp, maxMP int32,
	name string,
	sp int16,
	position int16,
	player *Player,
	buffs []ActiveBuff,
	pet *battlePetCombatant,
) {
	appendBattlePlayerPackets(
		unitPackets,
		unitID, modelID, level, avatarID, camp,
		hp, maxHP, mp, maxMP,
		name, sp, position, player,
	)
	*immEffects = append(*immEffects, collectSpectateUnitImmediateEffects(unitID, hp, buffs)...)
	if pet != nil {
		*unitPackets = append(*unitPackets, newBattlePetCombatantPacket(pet))
		*immEffects = append(*immEffects, collectSpectateUnitImmediateEffects(pet.ID, pet.HP, pet.Buffs)...)
	}
}
