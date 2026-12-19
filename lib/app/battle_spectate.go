package app

import (
	"fmt"
	"sync"

	"tw_wind/lib/protocol"
)

const (
	battleInteractSubPK       int8 = 2
	battleInteractSubSpectate int8 = 3
	battleInteractSubPKAccept int8 = 6
)

// spectateSession 单个观战者的会话状态与有序发包通道
type spectateSession struct {
	mu            sync.Mutex
	viewer        *GameSession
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

	if sp.closed || sp.viewer == nil || sp.viewer.isClosed() {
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

	if sp.closed || sp.viewer == nil || sp.viewer.isClosed() {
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
	if viewer != nil && !viewer.isClosed() {
		_ = viewer.SendPacket(newBattleFinishPacket(viewerCharID))
		if notice != "" {
			_ = viewer.SendPacket(newSystemNoticePacket(notice))
		}
	}
	sp.mu.Unlock()

	if viewer != nil {
		cleared := false
		viewer.mu.Lock()
		if viewer.spectating == sp {
			viewer.spectating = nil
			viewer.suppressNextBattleMapReload = true
			cleared = true
		}
		viewer.mu.Unlock()
		if cleared {
			broadcastPlayerSpectateFlag(viewerCharID, false)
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
	shouldSend := sendFinish && sp.entered && sp.viewer != nil && !sp.viewer.isClosed()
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
	for _, bf := range buffs {
		if hp <= 0 && !bf.IsPermanent {
			continue
		}
		if !bf.IsPermanent && bf.RemainingTurns <= 0 {
			continue
		}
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
		appendBattlePlayerPackets(
			&unitPackets,
			tf.charID, tf.modelID, tf.level, tf.avatarID, 1,
			tf.hp, tf.maxHP, tf.mp, tf.maxMP,
			tf.name, tf.sp, tf.position, tf.player,
		)
		immEffects = append(immEffects, collectSpectateUnitImmediateEffects(tf.charID, tf.hp, tf.buffs)...)
		if tf.pet != nil {
			unitPackets = append(unitPackets, newBattlePetCombatantPacket(tf.pet))
			immEffects = append(immEffects, collectSpectateUnitImmediateEffects(tf.pet.ID, tf.pet.HP, tf.pet.Buffs)...)
		}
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
		appendBattlePlayerPackets(
			&unitPackets,
			f.unitID, f.modelID, f.level, f.avatarID, f.camp,
			f.hp, f.maxHP, f.mp, f.maxMP,
			f.name, f.sp, f.position, f.player,
		)
		immEffects = append(immEffects, collectSpectateUnitImmediateEffects(f.unitID, f.hp, f.buffs)...)
		if f.pet != nil {
			unitPackets = append(unitPackets, newBattlePetCombatantPacket(f.pet))
			immEffects = append(immEffects, collectSpectateUnitImmediateEffects(f.pet.ID, f.pet.HP, f.pet.Buffs)...)
		}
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
func (s *GameSession) IsSpectating() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.spectating != nil
}

// handleBattleInteractPacket 处理强杀与观战交互协议（OpCode 1158）
func (s *GameSession) handleBattleInteractPacket(pkt *protocol.Packet) {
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
		targetID, ok := s.extractBattleInteractTargetID(pkt)
		if !ok || targetID <= 0 {
			return
		}
		s.startSpectate(targetID)
	case battleInteractSubPK, battleInteractSubPKAccept:
		s.SendSystemNotice("强杀功能暂未开放。")
	}
}

func (s *GameSession) extractBattleInteractTargetID(pkt *protocol.Packet) (int32, bool) {
	if pkt == nil || len(pkt.Elements) < 2 {
		return 0, false
	}
	s.mu.Lock()
	var selfID int32
	if s.player != nil {
		selfID = s.player.CharID
	}
	s.mu.Unlock()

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

func (s *GameSession) startSpectate(targetID int32) {
	s.mu.Lock()
	if s.closed.Load() || s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	if s.battle != nil && s.battle.active {
		s.mu.Unlock()
		s.SendSystemNotice("战斗中无法观战。")
		return
	}
	if s.spectating != nil {
		s.mu.Unlock()
		s.SendSystemNotice("你已经在观战中了。")
		return
	}
	selfID := s.player.CharID
	if targetID <= 0 || targetID == selfID {
		s.mu.Unlock()
		s.SendSystemNotice("无法观战自己。")
		return
	}
	selfMapID := s.player.MapID
	if s.scene != nil && s.scene.MapID > 0 {
		selfMapID = s.scene.MapID
	}

	spec := &spectateSession{
		viewer:       s,
		viewerCharID: selfID,
		targetID:     targetID,
	}
	s.spectating = spec
	s.suppressNextBattleMapReload = false
	s.mu.Unlock()

	abort := func(notice string) {
		spec.mu.Lock()
		spec.closed = true
		spec.pending = nil
		spec.mu.Unlock()

		s.mu.Lock()
		if s.spectating == spec {
			s.spectating = nil
		}
		s.mu.Unlock()

		if notice != "" {
			s.SendSystemNotice(notice)
		}
	}

	targetSess, found := GlobalSceneHub.GetSession(targetID)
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

	targetSess.mu.Lock()
	if targetSess.closed.Load() || targetSess.stage != StageInWorld || targetSess.player == nil {
		targetSess.mu.Unlock()
		abort("目标玩家已离开场景，无法观战。")
		return
	}
	targetMapID := targetSess.player.MapID
	if targetSess.scene != nil && targetSess.scene.MapID > 0 {
		targetMapID = targetSess.scene.MapID
	}
	if targetMapID != selfMapID {
		targetSess.mu.Unlock()
		abort("目标玩家不在当前场景，无法观战。")
		return
	}
	if targetSess.battle == nil || !targetSess.battle.active {
		targetSess.mu.Unlock()
		abort("目标玩家当前不在战斗中，无法观战。")
		return
	}

	targetName = targetSess.player.Name
	switch {
	case targetSess.battle.team != nil:
		teamBattle = targetSess.battle.team
		targetSess.mu.Unlock()
		unitPackets, immEffects, round, awaitingAck, attached = teamBattle.attachSpectator(spec)

	case targetSess.battle.spar != nil:
		sparBattle = targetSess.battle.spar
		targetSess.mu.Unlock()
		unitPackets, immEffects, round, awaitingAck, attached = sparBattle.attachSpectator(spec, targetID)

	default:
		solo := targetSess.battle
		p := targetSess.player
		spec.campID = 1
		spec.solo = solo
		unitPackets = targetSess.buildSoloBattleCombatantPacketsLocked()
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
		targetSess.mu.Unlock()
	}

	if !attached {
		abort("目标战斗已结束，无法观战。")
		return
	}

	entered, finishedDuringEntry := spec.enterWithSnapshot(unitPackets, immEffects, round, awaitingAck)
	if !entered {
		detachSpectateFromBattle(spec)
		s.mu.Lock()
		if s.spectating == spec {
			s.spectating = nil
			if finishedDuringEntry {
				s.suppressNextBattleMapReload = true
			}
		}
		s.mu.Unlock()
		return
	}

	broadcastPlayerSpectateFlag(selfID, true)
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

func (s *GameSession) exitSpectate(sendFinish bool) {
	s.mu.Lock()
	spec := s.spectating
	if spec == nil {
		s.mu.Unlock()
		return
	}
	s.spectating = nil
	if sendFinish {
		s.suppressNextBattleMapReload = true
	}
	s.mu.Unlock()

	broadcastPlayerSpectateFlag(spec.viewerCharID, false)
	detachSpectateFromBattle(spec)
	spec.exitByViewer(sendFinish)
}
