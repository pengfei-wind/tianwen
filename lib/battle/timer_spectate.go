package battle

import (
	"fmt"
	"sync"
	"time"

	"tw_wind/config"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
)

var (
	battleTimerCfgMu             sync.RWMutex
	battleAckTimeout             = 15 * time.Second
	battleAckPerActionAllowance  = 2 * time.Second
	battleAckMaxTimeout          = 45 * time.Second
	autoBattleTurnDelay          = 400 * time.Millisecond
	clientAutoRestoreDelay       = 2500 * time.Millisecond
	clientAutoRestoreDelayCustom = false
	battleManualTurnTimeout      = 33 * time.Second
)

func getBattleAckTimeout() time.Duration {
	battleTimerCfgMu.RLock()
	d := battleAckTimeout
	battleTimerCfgMu.RUnlock()
	if d <= 0 {
		return 15 * time.Second
	}
	return d
}

// getBattleAckTimeoutForActions 按本回合动作数量放宽客户端动画确认超时，避免多目标集火连播时提前重开回合
func getBattleAckTimeoutForActions(actionCount int) time.Duration {
	base := getBattleAckTimeout()
	if base < time.Second || actionCount <= 0 {
		return base
	}
	total := base + time.Duration(actionCount)*battleAckPerActionAllowance
	if total > battleAckMaxTimeout {
		return battleAckMaxTimeout
	}
	return total
}

func getAutoBattleTurnDelay() time.Duration {
	battleTimerCfgMu.RLock()
	d := autoBattleTurnDelay
	battleTimerCfgMu.RUnlock()
	if d <= 0 {
		return 400 * time.Millisecond
	}
	return d
}

// getClientAutoRestoreDelay 返回死亡后等待客户端倒计时自动恢复并上报 1041 的兜底延时
func getClientAutoRestoreDelay() time.Duration {
	battleTimerCfgMu.RLock()
	custom := clientAutoRestoreDelayCustom
	d := clientAutoRestoreDelay
	autoDelay := autoBattleTurnDelay
	battleTimerCfgMu.RUnlock()
	if custom && d > 0 {
		return d
	}
	if autoDelay > 0 && autoDelay < 100*time.Millisecond {
		return autoDelay
	}
	if d <= 0 {
		return 2500 * time.Millisecond
	}
	return d
}

func getBattleManualTurnTimeout() time.Duration {
	battleTimerCfgMu.RLock()
	d := battleManualTurnTimeout
	battleTimerCfgMu.RUnlock()
	if d <= 0 {
		return 33 * time.Second
	}
	return d
}

// SetBattleAckTimeoutForTest 调整动画播放确认超时时限并返回恢复函数（测试用）
func SetBattleAckTimeoutForTest(d time.Duration) func() {
	battleTimerCfgMu.Lock()
	prev := battleAckTimeout
	if d > 0 {
		battleAckTimeout = d
	}
	battleTimerCfgMu.Unlock()
	return func() {
		battleTimerCfgMu.Lock()
		battleAckTimeout = prev
		battleTimerCfgMu.Unlock()
	}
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

// SetClientAutoRestoreDelayForTest 调整死亡后等待客户端恢复自动战斗的兜底延迟并返回恢复函数（测试用）
func SetClientAutoRestoreDelayForTest(d time.Duration) func() {
	battleTimerCfgMu.Lock()
	prev := clientAutoRestoreDelay
	prevCustom := clientAutoRestoreDelayCustom
	if d > 0 {
		clientAutoRestoreDelay = d
		clientAutoRestoreDelayCustom = true
	}
	battleTimerCfgMu.Unlock()
	return func() {
		battleTimerCfgMu.Lock()
		clientAutoRestoreDelay = prev
		clientAutoRestoreDelayCustom = prevCustom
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

func (c *battleAckController) scheduleForActionsLocked(canSchedule bool, actionCount int, onTimeout func()) {
	c.scheduleAfterLocked(canSchedule, getBattleAckTimeoutForActions(actionCount), onTimeout)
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

func captureBattleFighterSnapshot(p *player.Player, camp, slot int16, isSpar bool) battleFighterSnapshot {
	p.RecalculateStats()
	modelID := p.SpriteID
	if modelID <= 0 {
		modelID = trialPlayerModelID
	}
	weaponClass, _, _ := player.ResolvePlayerWeaponAppearance(p)
	modelID = player.ResolveBattleSpriteID(modelID, weaponClass, p.SectCode)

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
		avatarID:    player.ResolvePlayerAvatarID(p.SpriteID, p.RaceCode, p.Gender),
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
			c.unitID != targetID && !isIncapacitatedBuffs(c.buffs) &&
			canGuardApplyToHit(isGroupAttack, hitTargets, c.unitID) {
			if breakGuardAfterFirst && hitIdx == 0 {
				*c.guardTargetID = 0
			}
			return c.unitID, c.hp, c.ref, true
		}
		if c.pet != nil && c.pet.HP > 0 && c.pet.guardTargetID == targetID &&
			c.pet.ID != targetID && !isIncapacitatedBuffs(c.pet.Buffs) && !isCharmedActionActive(c.pet.Buffs) &&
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
	player *player.Player,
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

const (
	battleInteractSubPK       int8 = 2
	battleInteractSubSpectate int8 = 3
	battleInteractSubPKAccept int8 = 6
)

// spectateSession 单个观战者的会话状态与有序发包通道
type spectateSession struct {
	env           *Env
	mu            sync.Mutex
	viewer        Session
	viewerCharID  int32
	campID        int16
	targetID      int32
	solo          *BattleSession
	team          *TeamBattle
	spar          *SparBattle
	entered       bool
	closed        bool
	pending       []*protocol.Packet
	pendingFinish bool
	finishNotice  string
}

// enterWithSnapshot 向观战者下发入场快照，并按顺序补发入场期间缓存的实时回合封包
func (sp *spectateSession) enterWithSnapshot(
	unitPackets []*protocol.Packet,
	immEffects []BattleEffect,
	round int32,
	awaitingAck bool,
) (entered bool, finishedDuringEntry bool) {
	sp.mu.Lock()
	defer sp.mu.Unlock()

	if sp.closed || sp.viewer == nil || sp.viewer.IsClosed() {
		sp.closed = true
		sp.pending = nil
		return false, false
	}

	camp := sp.campID
	if camp <= 0 {
		camp = 1
	}

	// 客户端先通过 1040/5 打开观战窗体并记录视角阵营，再接收 1048 时会按该阵营自动翻转敌方人物阵位
	_ = sp.viewer.SendPacket(newBattleResetPacket(sp.viewerCharID))
	_ = sp.viewer.SendPacket(newBattleSpectateEnterPacket(sp.viewerCharID, camp))
	for _, pkt := range unitPackets {
		_ = sp.viewer.SendPacket(pkt)
	}
	if len(immEffects) > 0 {
		_ = sp.viewer.SendPacket(newBattleImmediateEffectsPacket(immEffects...))
	}
	if !awaitingAck && round > 0 {
		_ = sp.viewer.SendPacket(newBattleEnterTurnPacket(sp.viewerCharID, round))
	}
	for _, pkt := range sp.pending {
		_ = sp.viewer.SendPacket(pkt)
	}
	sp.pending = nil
	sp.entered = true

	if sp.pendingFinish {
		sp.closed = true
		_ = sp.viewer.SendPacket(newBattleFinishPacket(sp.viewerCharID))
		if sp.finishNotice != "" {
			_ = sp.viewer.SendPacket(newSystemNoticePacket(sp.finishNotice))
		}
		return false, true
	}
	return true, false
}

// deliver 按顺序向观战者投递实时战斗封包，若仍在入场阶段则暂存待发
func (sp *spectateSession) deliver(pkt *protocol.Packet) {
	if sp == nil || pkt == nil {
		return
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()

	if sp.closed || sp.viewer == nil || sp.viewer.IsClosed() {
		return
	}
	if !sp.entered {
		sp.pending = append(sp.pending, pkt)
		return
	}
	_ = sp.viewer.SendPacket(pkt)
}

// finish 在被观战的战斗结束时关闭观战并通知客户端返回地图
func (sp *spectateSession) finish(notice string) {
	if sp == nil {
		return
	}
	sp.mu.Lock()
	if sp.closed {
		sp.mu.Unlock()
		return
	}
	if !sp.entered {
		sp.pendingFinish = true
		sp.finishNotice = notice
		sp.mu.Unlock()
		return
	}
	sp.closed = true
	viewer := sp.viewer
	viewerCharID := sp.viewerCharID
	if viewer != nil && !viewer.IsClosed() {
		_ = viewer.SendPacket(newBattleFinishPacket(viewerCharID))
		if notice != "" {
			_ = viewer.SendPacket(newSystemNoticePacket(notice))
		}
	}
	sp.mu.Unlock()

	if viewer != nil {
		cleared := false
		viewer.SessionLock()
		if viewer.BattleState().Spectating == sp {
			viewer.BattleState().Spectating = nil
			viewer.SetSuppressNextBattleMapReload(true)
			cleared = true
		}
		viewer.SessionUnlock()
		if cleared {
			sp.env.broadcastSpectateFlag(viewerCharID, false)
		}
	}
}

// exitByViewer 在观战者主动退出或断线时终止观战转发
func (sp *spectateSession) exitByViewer(sendFinish bool) {
	if sp == nil {
		return
	}
	sp.mu.Lock()
	if sp.closed {
		sp.mu.Unlock()
		return
	}
	sp.closed = true
	sp.pending = nil
	shouldSend := sendFinish && sp.entered && sp.viewer != nil && !sp.viewer.IsClosed()
	viewer := sp.viewer
	viewerCharID := sp.viewerCharID
	if shouldSend {
		_ = viewer.SendPacket(newBattleFinishPacket(viewerCharID))
	}
	sp.mu.Unlock()
}

func finishSpectators(list []*spectateSession, notice string) {
	for _, sp := range list {
		sp.finish(notice)
	}
}

func addBattleSpectator(list *[]*spectateSession, sp *spectateSession) {
	if list == nil || sp == nil {
		return
	}
	for _, existing := range *list {
		if existing == sp {
			return
		}
	}
	*list = append(*list, sp)
}

func removeBattleSpectator(list *[]*spectateSession, sp *spectateSession) {
	if list == nil || sp == nil {
		return
	}
	items := *list
	for i, existing := range items {
		if existing == sp {
			copy(items[i:], items[i+1:])
			items[len(items)-1] = nil
			*list = items[:len(items)-1]
			return
		}
	}
}

func drainBattleSpectators(list *[]*spectateSession) []*spectateSession {
	if list == nil || len(*list) == 0 {
		return nil
	}
	drained := make([]*spectateSession, len(*list))
	copy(drained, *list)
	*list = nil
	return drained
}

func appendSpectatorPacket(out *[]battleOutboundPacket, list []*spectateSession, pkt *protocol.Packet) {
	if pkt == nil || len(list) == 0 {
		return
	}
	for _, sp := range list {
		if sp != nil {
			*out = append(*out, battleOutboundPacket{spec: sp, pkt: pkt})
		}
	}
}

func appendSpectatorEnterTurn(out *[]battleOutboundPacket, list []*spectateSession, round int32) {
	if len(list) == 0 {
		return
	}
	for _, sp := range list {
		if sp != nil {
			*out = append(*out, battleOutboundPacket{
				spec: sp,
				pkt:  newBattleEnterTurnPacket(sp.viewerCharID, round),
			})
		}
	}
}

func collectSpectateUnitImmediateEffects(unitID int32, hp int32, buffs []ActiveBuff) []BattleEffect {
	var out []BattleEffect
	if hp <= 0 {
		out = append(out, BattleEffect{
			EntityID: unitID,
			Code:     battleLethalEffectCode,
		})
	}
	seenVisual := make(map[buffVisualKey]bool, len(buffs))
	for _, bf := range buffs {
		if hp <= 0 && !bf.IsPermanent && bf.BuffType != config.BuffTypeShadowStep {
			continue
		}
		if !bf.IsPermanent && bf.RemainingTurns <= 0 {
			continue
		}
		key := activeBuffVisualKey(bf)
		if seenVisual[key] {
			continue
		}
		seenVisual[key] = true
		out = append(out, buffBattleEffect(unitID, bf, bf.DisplayText))
	}
	return out
}

func (b *BattleSession) addSpectator(sp *spectateSession) bool {
	if b == nil || sp == nil {
		return false
	}
	b.specMu.Lock()
	defer b.specMu.Unlock()
	if b.specClosed {
		return false
	}
	addBattleSpectator(&b.spectators, sp)
	return true
}

func (b *BattleSession) removeSpectator(sp *spectateSession) {
	if b == nil || sp == nil {
		return
	}
	b.specMu.Lock()
	defer b.specMu.Unlock()
	removeBattleSpectator(&b.spectators, sp)
}

func (b *BattleSession) deliverToSpectators(pkt *protocol.Packet) {
	if b == nil || pkt == nil {
		return
	}
	b.specMu.Lock()
	if len(b.spectators) == 0 {
		b.specMu.Unlock()
		return
	}
	snapshot := make([]*spectateSession, len(b.spectators))
	copy(snapshot, b.spectators)
	b.specMu.Unlock()

	for _, sp := range snapshot {
		sp.deliver(pkt)
	}
}

func (b *BattleSession) deliverEnterTurnToSpectators(round int32) {
	if b == nil {
		return
	}
	b.specMu.Lock()
	if len(b.spectators) == 0 {
		b.specMu.Unlock()
		return
	}
	snapshot := make([]*spectateSession, len(b.spectators))
	copy(snapshot, b.spectators)
	b.specMu.Unlock()

	for _, sp := range snapshot {
		sp.deliver(newBattleEnterTurnPacket(sp.viewerCharID, round))
	}
}

func (b *BattleSession) drainSpectators() []*spectateSession {
	if b == nil {
		return nil
	}
	b.specMu.Lock()
	defer b.specMu.Unlock()
	b.specClosed = true
	return drainBattleSpectators(&b.spectators)
}

func (tb *TeamBattle) attachSpectator(sp *spectateSession) (unitPackets []*protocol.Packet, immEffects []BattleEffect, round int32, awaitingAck bool, ok bool) {
	if tb == nil || sp == nil {
		return nil, nil, 0, false, false
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()

	if tb.finished {
		return nil, nil, 0, false, false
	}

	sp.campID = 1
	sp.team = tb
	for _, tf := range tb.fighters {
		if tf == nil || tf.fled || tf.disconnected {
			continue
		}
		appendSpectateFighterSnapshot(
			&unitPackets, &immEffects,
			tf.charID, tf.modelID, tf.level, tf.avatarID, 1,
			tf.hp, tf.maxHP, tf.mp, tf.maxMP,
			tf.name, tf.sp, tf.position, tf.player,
			tf.buffs, tf.pet,
		)
	}
	for i, enemy := range tb.enemies {
		unitPackets = append(unitPackets, newBattleEnemyCombatantPacket(enemy, int16(i+1)))
		immEffects = append(immEffects, collectSpectateUnitImmediateEffects(enemy.ID, enemy.HP, enemy.Buffs)...)
	}
	addBattleSpectator(&tb.spectators, sp)
	return unitPackets, immEffects, tb.round, tb.awaitingAck, true
}

func (tb *TeamBattle) detachSpectator(sp *spectateSession) {
	if tb == nil || sp == nil {
		return
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	removeBattleSpectator(&tb.spectators, sp)
}

func (sb *SparBattle) attachSpectator(sp *spectateSession, targetID int32) (unitPackets []*protocol.Packet, immEffects []BattleEffect, round int32, awaitingAck bool, ok bool) {
	if sb == nil || sp == nil {
		return nil, nil, 0, false, false
	}
	sb.mu.Lock()
	defer sb.mu.Unlock()

	if sb.finished {
		return nil, nil, 0, false, false
	}

	campID := int16(1)
	if targetFighter := sb.findFighterByUnitIDLocked(targetID); targetFighter != nil && targetFighter.camp > 0 {
		campID = targetFighter.camp
	}

	sp.campID = campID
	sp.spar = sb
	for _, f := range sb.fighters {
		if f == nil || f.fled || f.disconnected {
			continue
		}
		appendSpectateFighterSnapshot(
			&unitPackets, &immEffects,
			f.unitID, f.modelID, f.level, f.avatarID, f.camp,
			f.hp, f.maxHP, f.mp, f.maxMP,
			f.name, f.sp, f.position, f.player,
			f.buffs, f.pet,
		)
	}
	addBattleSpectator(&sb.spectators, sp)
	return unitPackets, immEffects, sb.round, sb.awaitingAck, true
}

func (sb *SparBattle) detachSpectator(sp *spectateSession) {
	if sb == nil || sp == nil {
		return
	}
	sb.mu.Lock()
	defer sb.mu.Unlock()
	removeBattleSpectator(&sb.spectators, sp)
}

// IsSpectating 返回会话是否处于观战状态
func (e *Env) IsSpectating(s Session) bool {
	s.SessionLock()
	defer s.SessionUnlock()
	return s.BattleState().Spectating != nil
}

// handleBattleInteractPacket 处理强杀与观战交互协议（OpCode 1158）
func (e *Env) handleBattleInteractPacket(s Session, pkt *protocol.Packet) {
	if pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	subCmdVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	subCmd := int8(subCmdVal)

	switch subCmd {
	case battleInteractSubSpectate:
		targetID, ok := e.extractBattleInteractTargetID(s, pkt)
		if !ok || targetID <= 0 {
			return
		}
		e.startSpectate(s, targetID)
	case battleInteractSubPK, battleInteractSubPKAccept:
		s.SendSystemNotice("强杀功能暂未开放。")
	}
}

func (e *Env) extractBattleInteractTargetID(s Session, pkt *protocol.Packet) (int32, bool) {
	if pkt == nil || len(pkt.Elements) < 2 {
		return 0, false
	}
	s.SessionLock()
	var selfID int32
	if s.Player() != nil {
		selfID = s.Player().CharID
	}
	s.SessionUnlock()

	if len(pkt.Elements) >= 3 {
		secondVal, ok2 := pkt.GetInteger(2)
		if ok2 && int32(secondVal) > 0 && int32(secondVal) != selfID {
			return int32(secondVal), true
		}
		firstVal, ok1 := pkt.GetInteger(1)
		if ok1 && int32(firstVal) > 0 {
			return int32(firstVal), true
		}
		if ok2 {
			return int32(secondVal), true
		}
		return 0, false
	}
	val, ok := pkt.GetInteger(1)
	if !ok {
		return 0, false
	}
	return int32(val), true
}

func (e *Env) startSpectate(s Session, targetID int32) {
	s.SessionLock()
	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	if s.BattleState().Battle != nil && s.BattleState().Battle.active {
		s.SessionUnlock()
		s.SendSystemNotice("战斗中无法观战。")
		return
	}
	if s.BattleState().Spectating != nil {
		s.SessionUnlock()
		s.SendSystemNotice("你已经在观战中了。")
		return
	}
	selfID := s.Player().CharID
	if targetID <= 0 || targetID == selfID {
		s.SessionUnlock()
		s.SendSystemNotice("无法观战自己。")
		return
	}
	selfMapID := s.Player().MapID
	if mid := s.SceneMapID(); mid > 0 {
		selfMapID = mid
	}

	spec := &spectateSession{
		env:          e,
		viewer:       s,
		viewerCharID: selfID,
		targetID:     targetID,
	}
	s.BattleState().Spectating = spec
	s.SetSuppressNextBattleMapReload(false)
	s.SessionUnlock()

	abort := func(notice string) {
		spec.mu.Lock()
		spec.closed = true
		spec.pending = nil
		spec.mu.Unlock()

		s.SessionLock()
		if s.BattleState().Spectating == spec {
			s.BattleState().Spectating = nil
		}
		s.SessionUnlock()

		if notice != "" {
			s.SendSystemNotice(notice)
		}
	}

	targetSess, found := e.getSceneSession(targetID)
	if !found || targetSess == nil || targetSess == s {
		abort("目标玩家不在当前场景，无法观战。")
		return
	}

	var (
		unitPackets []*protocol.Packet
		immEffects  []BattleEffect
		round       int32
		awaitingAck bool
		targetName  string
		teamBattle  *TeamBattle
		sparBattle  *SparBattle
		attached    bool
	)

	targetSess.SessionLock()
	if targetSess.IsClosed() || !targetSess.IsInWorld() || targetSess.Player() == nil {
		targetSess.SessionUnlock()
		abort("目标玩家已离开场景，无法观战。")
		return
	}
	targetMapID := targetSess.Player().MapID
	if mid := targetSess.SceneMapID(); mid > 0 {
		targetMapID = mid
	}
	if targetMapID != selfMapID {
		targetSess.SessionUnlock()
		abort("目标玩家不在当前场景，无法观战。")
		return
	}
	if targetSess.BattleState().Battle == nil || !targetSess.BattleState().Battle.active {
		targetSess.SessionUnlock()
		abort("目标玩家当前不在战斗中，无法观战。")
		return
	}

	targetName = targetSess.Player().Name
	switch {
	case targetSess.BattleState().Battle.team != nil:
		teamBattle = targetSess.BattleState().Battle.team
		targetSess.SessionUnlock()
		unitPackets, immEffects, round, awaitingAck, attached = teamBattle.attachSpectator(spec)

	case targetSess.BattleState().Battle.spar != nil:
		sparBattle = targetSess.BattleState().Battle.spar
		targetSess.SessionUnlock()
		unitPackets, immEffects, round, awaitingAck, attached = sparBattle.attachSpectator(spec, targetID)

	default:
		solo := targetSess.BattleState().Battle
		p := targetSess.Player()
		spec.campID = 1
		spec.solo = solo
		unitPackets = e.buildSoloCombatantPacketsLocked(targetSess)
		immEffects = append(immEffects, collectSpectateUnitImmediateEffects(solo.playerUnitID, p.HP, solo.playerBuffs)...)
		if solo.pet != nil {
			immEffects = append(immEffects, collectSpectateUnitImmediateEffects(solo.pet.ID, solo.pet.HP, solo.pet.Buffs)...)
		}
		for _, enemy := range solo.enemies {
			immEffects = append(immEffects, collectSpectateUnitImmediateEffects(enemy.ID, enemy.HP, enemy.Buffs)...)
		}
		round = solo.round
		awaitingAck = solo.awaitingAck
		attached = solo.addSpectator(spec)
		targetSess.SessionUnlock()
	}

	if !attached {
		abort("目标战斗已结束，无法观战。")
		return
	}

	entered, finishedDuringEntry := spec.enterWithSnapshot(unitPackets, immEffects, round, awaitingAck)
	if !entered {
		detachSpectateFromBattle(spec)
		s.SessionLock()
		if s.BattleState().Spectating == spec {
			s.BattleState().Spectating = nil
			if finishedDuringEntry {
				s.SetSuppressNextBattleMapReload(true)
			}
		}
		s.SessionUnlock()
		return
	}

	e.broadcastSpectateFlag(selfID, true)
	if targetName != "" {
		s.SendSystemNotice(fmt.Sprintf("你已进入【%s】的观战状态。", targetName))
	}
}

func detachSpectateFromBattle(spec *spectateSession) {
	if spec == nil {
		return
	}
	if spec.solo != nil {
		spec.solo.removeSpectator(spec)
	}
	if spec.team != nil {
		spec.team.detachSpectator(spec)
	}
	if spec.spar != nil {
		spec.spar.detachSpectator(spec)
	}
}

func (e *Env) exitSpectate(s Session, sendFinish bool) {
	s.SessionLock()
	spec := s.BattleState().Spectating
	if spec == nil {
		s.SessionUnlock()
		return
	}
	s.BattleState().Spectating = nil
	if sendFinish {
		s.SetSuppressNextBattleMapReload(true)
	}
	s.SessionUnlock()

	e.broadcastSpectateFlag(spec.viewerCharID, false)
	detachSpectateFromBattle(spec)
	spec.exitByViewer(sendFinish)
}
