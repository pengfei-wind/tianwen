package battle

import (
	"time"

	"tw_wind/config"
	"tw_wind/lib/player"
)

func (sb *SparBattle) handleManualTurnTimeout(expectedRound int32) {
	if sb == nil {
		return
	}
	type timeoutEntry struct {
		sess       Session
		needPlayer bool
		needPet    bool
		playerCmd  BattleCommand
		petCmd     BattleCommand
	}
	var entries []timeoutEntry

	sb.mu.Lock()
	if sb.finished || sb.awaitingAck || sb.pendingEnd || sb.round != expectedRound {
		sb.mu.Unlock()
		return
	}
	sb.manualTurnCtrl.stopLocked()
	for _, f := range sb.fighters {
		if !sb.isActiveFighter(f) || f.session.IsClosed() {
			continue
		}
		manualOpen := !f.autoBattle && !f.session.IsClosed()
		needPlayer := (f.hp > 0 || manualOpen) && f.pendingCmd == nil
		needPet := f.pet != nil && (f.pet.HP > 0 || manualOpen) && f.pendingPetCmd == nil
		if !needPlayer && !needPet {
			continue
		}
		opp := sb.firstLivingEnemyLocked(f.camp)
		var oppID int32
		var oppPos int16
		if opp != nil {
			oppID = opp.unitID
			oppPos = opp.position
		} else if _, oppPet := sb.firstLivingEnemyPetLocked(f.camp); oppPet != nil {
			oppID = oppPet.ID
			oppPos = oppPet.Position
		}
		f.stopAutoTimer()
		f.autoBattle = true
		f.restoreClientAuto = true
		f.preserveRestoredPetAuto = shouldPreserveRestoredPetAuto(f.autoPetCmd)
		entry := timeoutEntry{
			sess:       f.session,
			needPlayer: needPlayer,
			needPet:    needPet,
		}
		if needPlayer {
			if f.autoCmd != nil {
				entry.playerCmd = *f.autoCmd
			} else {
				entry.playerCmd = BattleCommand{
					Action:         battleActionNormal,
					ActorID:        f.unitID,
					ActorPosition:  1,
					TargetID:       oppID,
					TargetPosition: int32(oppPos),
					Confirmed:      1,
				}
			}
			entry.playerCmd.Side = int8(sb.round)
			entry.playerCmd.ActorID = f.unitID
			entry.playerCmd.ActorPosition = 1
			entry.playerCmd.Manual = false
			entry.playerCmd.Legacy = false
		}
		if needPet {
			if f.autoPetCmd != nil {
				entry.petCmd = *f.autoPetCmd
			} else {
				entry.petCmd = BattleCommand{
					Action:         battleActionNormal,
					ActorID:        f.pet.ID,
					ActorPosition:  2,
					TargetID:       oppID,
					TargetPosition: int32(oppPos),
					Confirmed:      1,
				}
			}
			entry.petCmd.Side = int8(sb.round)
			entry.petCmd.ActorID = f.pet.ID
			entry.petCmd.ActorPosition = 2
			entry.petCmd.Manual = false
			entry.petCmd.Legacy = false
		}
		entries = append(entries, entry)
	}
	sb.mu.Unlock()

	for _, ent := range entries {
		ent.sess.SessionLock()
		if ent.sess.IsClosed() || ent.sess.BattleState().Battle == nil || !ent.sess.BattleState().Battle.active || ent.sess.BattleState().Battle.spar != sb {
			ent.sess.SessionUnlock()
			continue
		}
		var playerSub, petSub *battleSubmittedCommand
		if ent.needPlayer {
			sb.env.applyConfiguredAutoSkillToCommand(ent.sess, &ent.playerCmd)
			playerSub = sb.env.buildSubmittedCmdLocked(ent.sess, ent.playerCmd)
			playerSub.isAuto = true
			playerSub.fromServerTimer = true
		}
		if ent.needPet {
			petSub = sb.env.buildSubmittedCmdOptLocked(ent.sess, ent.petCmd, sb.isPetCharmedForSession(ent.sess))
			petSub.isAuto = true
			petSub.fromServerTimer = true
		}
		ent.sess.SessionUnlock()
		if playerSub != nil {
			sb.SubmitCommand(ent.sess, playerSub)
		}
		if petSub != nil {
			sb.SubmitPetCommand(ent.sess, petSub)
		}
	}
}

func (sb *SparBattle) scheduleFighterAutoTurnLocked(idx int, expectedRound int32) {
	if sb == nil || idx < 0 || idx >= len(sb.fighters) {
		return
	}
	f := sb.fighters[idx]
	if !sb.isActiveFighter(f) || !f.autoBattle || sb.finished || sb.awaitingAck || sb.pendingEnd {
		return
	}
	f.stopAutoTimer()
	delay := getAutoBattleTurnDelay()
	if f.restoreClientAuto {
		delay = getClientAutoRestoreDelay()
	}
	f.autoTimer = time.AfterFunc(delay, func() {
		sb.executeScheduledAutoTurn(idx, expectedRound)
	})
}

func (sb *SparBattle) executeScheduledAutoTurn(idx int, expectedRound int32) {
	if sb == nil || idx < 0 {
		return
	}
	sb.mu.Lock()
	if sb.finished || sb.awaitingAck || sb.pendingEnd || sb.round != expectedRound || idx >= len(sb.fighters) {
		sb.mu.Unlock()
		return
	}
	f := sb.fighters[idx]
	opp := sb.firstLivingEnemyLocked(f.camp)
	var oppID int32
	var oppPos int16
	if opp != nil {
		oppID = opp.unitID
		oppPos = opp.position
	} else if _, oppPet := sb.firstLivingEnemyPetLocked(f.camp); oppPet != nil {
		oppID = oppPet.ID
		oppPos = oppPet.Position
	}
	needPlayer := f.hp > 0 && f.pendingCmd == nil
	needPet := f.pet != nil && f.pet.HP > 0 && f.pendingPetCmd == nil
	if !sb.isActiveFighter(f) || (!needPlayer && !needPet) || oppID == 0 || !f.autoBattle {
		sb.mu.Unlock()
		return
	}
	f.stopAutoTimer()
	var autoCmd BattleCommand
	if needPlayer {
		if f.autoCmd != nil {
			autoCmd = *f.autoCmd
		} else {
			autoCmd = BattleCommand{
				Action:         battleActionNormal,
				ActorID:        f.unitID,
				ActorPosition:  1,
				TargetID:       oppID,
				TargetPosition: int32(oppPos),
				Confirmed:      1,
			}
		}
	}
	var autoPet BattleCommand
	if needPet {
		if f.autoPetCmd != nil {
			autoPet = *f.autoPetCmd
		} else {
			autoPet = BattleCommand{
				Action:         battleActionNormal,
				ActorID:        f.pet.ID,
				ActorPosition:  2,
				TargetID:       oppID,
				TargetPosition: int32(oppPos),
				Confirmed:      1,
			}
		}
	}
	sess := f.session
	sb.mu.Unlock()

	if sess == nil || sess.IsClosed() {
		return
	}
	sess.SessionLock()
	if sess.IsClosed() || sess.BattleState().Battle == nil || !sess.BattleState().Battle.active || sess.BattleState().Battle.spar != sb {
		sess.SessionUnlock()
		return
	}
	var sub *battleSubmittedCommand
	if needPlayer {
		autoCmd.Side = int8(expectedRound)
		autoCmd.ActorID = sess.BattleState().Battle.playerUnitID
		if autoCmd.TargetID == 0 || autoCmd.TargetID == autoCmd.ActorID {
			autoCmd.TargetID = oppID
			autoCmd.TargetPosition = int32(oppPos)
		}
		autoCmd.Manual = false
		autoCmd.Legacy = false
		sb.env.applyConfiguredAutoSkillToCommand(sess, &autoCmd)
		autoCopy := autoCmd
		sess.BattleState().Battle.autoBattle = true
		sess.BattleState().Battle.autoCmd = &autoCopy
		sub = sb.env.buildSubmittedCmdLocked(sess, autoCmd)
		sub.isAuto = true
		sub.fromServerTimer = true
	}
	var petSub *battleSubmittedCommand
	if needPet {
		autoPet.Side = int8(expectedRound)
		autoPet.ActorPosition = 2
		if autoPet.TargetID == 0 {
			autoPet.TargetID = oppID
			autoPet.TargetPosition = int32(oppPos)
		}
		autoPet.Manual = false
		autoPet.Legacy = false
		petCopy := autoPet
		sess.BattleState().Battle.autoBattle = true
		sess.BattleState().Battle.autoPetCmd = &petCopy
		petSub = sb.env.buildSubmittedCmdOptLocked(sess, autoPet, sb.isPetCharmedForSession(sess))
		petSub.isAuto = true
		petSub.fromServerTimer = true
	}
	sess.SessionUnlock()

	if sub != nil {
		sb.SubmitCommand(sess, sub)
	}
	if petSub != nil {
		sb.SubmitPetCommand(sess, petSub)
	}
}

func (sb *SparBattle) releaseSingleSparFighter(f *sparFighter, notice string) {
	if f == nil || f.session == nil {
		return
	}
	sess := f.session
	sess.SessionLock()
	if f.player != nil {
		f.player.HP = clampPositiveInt32(f.savedHP, 1, f.player.TotalStats.MaxHP)
		f.player.MP = clampNonNegativeInt32(f.savedMP, f.player.TotalStats.MaxMP)
		f.player.SP = clampInt16(int32(f.savedSP), 0, int32(resolvePlayerMaxSP(f.player)))
		f.player.State = player.StateNone
		if f.pet != nil {
			f.player.RestoreActivePetAfterBattle(0, true)
		}
	}
	sess.BattleState().Battle = nil
	sess.SetSuppressNextBattleMapReload(true)
	alive := !sess.IsClosed()
	sess.SessionUnlock()
	sb.env.broadcastCombatFlag(f.unitID, false)

	if !alive {
		return
	}
	_ = sess.SendPacket(newBattleFinishPacket(f.unitID))
	var petModelID int32
	if f.pet != nil {
		petModelID = f.pet.ModelID
	}
	for _, resetPkt := range buildSkillAvailResetPackets(&f.skillAvail, f.player, petModelID) {
		_ = sess.SendPacket(resetPkt)
	}
	sess.SessionLock()
	sess.SyncVitals()
	sess.SyncWealth()
	if notice != "" {
		sess.SendSystemNotice(notice)
		sess.SendFloatingNotice(notice)
	}
	sess.SessionUnlock()
	if f.pet != nil {
		sess.SyncActivePetVitals()
	}
}

// SubmitCommand 提交切磋回合指令，全员就绪后结算整回合
func (sb *SparBattle) SubmitCommand(s Session, sub *battleSubmittedCommand) {
	if sb == nil || s == nil || sub == nil {
		return
	}

	sb.mu.Lock()
	if sb.finished {
		sb.mu.Unlock()
		return
	}
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		sb.mu.Unlock()
		return
	}
	actor := sb.fighters[idx]
	if !sb.isActiveFighter(actor) {
		sb.mu.Unlock()
		return
	}
	actor.stopAutoTimer()

	if isBattleFleeAction(sub.cmd.Action) {
		sub.cmd.Action = battleActionClientFlee
		sub.cmd.ActorID = actor.unitID
		sub.cmd.ActorPosition = 1
		sub.cmd.Manual = true
		sub.isAuto = false
	}

	if sb.pendingEnd {
		sb.mu.Unlock()
		return
	}

	sb.normalizeFighterCommandLocked(actor, sub)

	if sb.awaitingAck {
		var out []battleOutboundPacket
		actor.handleAwaitingAckSubmit(sub, actor.hp, actor.session, false, &out)
		sb.mu.Unlock()
		flushBattleOutboundPackets(out)
		return
	}

	var readyOut []battleOutboundPacket
	if pkt, ok := actor.consumeClientAutoRestore(sub.isAuto, sub.fromServerTimer, actor.session); ok {
		readyOut = append(readyOut, battleOutboundPacket{dst: actor.session, pkt: pkt})
	}

	if actor.hp <= 0 {
		if actor.handleDeadPlayerPreSubmit(sub, actor.session, &actor.pendingCmd, &readyOut) {
			sb.emitAllActiveLocked(&readyOut, newBattleReadyPacket(actor.unitID))
		}
		var fledFighters []*sparFighter
		if sb.allLivingReadyLocked() {
			var roundOut []battleOutboundPacket
			roundOut, fledFighters = sb.completeRoundLocked()
			out := make([]battleOutboundPacket, 0, len(readyOut)+len(roundOut))
			out = append(out, readyOut...)
			out = append(out, roundOut...)
			toggleSyncs := sb.drainPendingToggleSyncsLocked()
			sb.mu.Unlock()
			flushBattleOutboundPackets(out)
			flushPendingToggleSyncs(toggleSyncs)
			for _, ff := range fledFighters {
				sb.releaseSingleSparFighter(ff, "你在切磋中逃跑（判负），已主动撤离切磋，状态已恢复。")
			}
			return
		}
		sb.mu.Unlock()
		flushBattleOutboundPackets(readyOut)
		return
	}

	actor.needTurnReopen = false
	if actor.pendingCmd != nil {
		if sub.isAuto {
			refundSubmittedBattleConsumable(actor.session, actor.pendingCmd, &readyOut)
			actor.autoBattle = true
			cmdCopy := sub.cmd
			actor.autoCmd = &cmdCopy
			actor.pendingCmd = sub
			if sb.allLivingReadyLocked() {
				roundOut, fledFighters := sb.completeRoundLocked()
				out := make([]battleOutboundPacket, 0, len(readyOut)+len(roundOut))
				out = append(out, readyOut...)
				out = append(out, roundOut...)
				toggleSyncs := sb.drainPendingToggleSyncsLocked()
				sb.mu.Unlock()
				flushBattleOutboundPackets(out)
				flushPendingToggleSyncs(toggleSyncs)
				for _, ff := range fledFighters {
					sb.releaseSingleSparFighter(ff, "你在切磋中逃跑（判负），已主动撤离切磋，状态已恢复。")
				}
				return
			}
			if !sub.fromServerTimer && actor.pet != nil && actor.pet.HP > 0 && actor.pendingPetCmd == nil {
				sb.scheduleFighterAutoTurnLocked(idx, sb.round)
			}
		} else if sub.cmd.Manual {
			refundSubmittedBattleConsumable(actor.session, actor.pendingCmd, &readyOut)
			actor.clearManualAuto()
			actor.pendingCmd = sub
			if sb.allLivingReadyLocked() {
				roundOut, fledFighters := sb.completeRoundLocked()
				out := make([]battleOutboundPacket, 0, len(readyOut)+len(roundOut))
				out = append(out, readyOut...)
				out = append(out, roundOut...)
				toggleSyncs := sb.drainPendingToggleSyncsLocked()
				sb.mu.Unlock()
				flushBattleOutboundPackets(out)
				flushPendingToggleSyncs(toggleSyncs)
				for _, ff := range fledFighters {
					sb.releaseSingleSparFighter(ff, "你在切磋中逃跑（判负），已主动撤离切磋，状态已恢复。")
				}
				return
			}
		} else {
			refundSubmittedBattleConsumable(actor.session, sub, &readyOut)
		}
		sb.mu.Unlock()
		flushBattleOutboundPackets(readyOut)
		return
	}

	if sub.isAuto {
		actor.autoBattle = true
		cmdCopy := sub.cmd
		actor.autoCmd = &cmdCopy
	} else if sub.cmd.Manual {
		actor.clearManualAuto()
	}
	actor.pendingCmd = sub

	sb.emitAllActiveLocked(&readyOut, newBattleReadyPacket(actor.unitID))

	if !sb.allLivingReadyLocked() {
		if sub.isAuto && !sub.fromServerTimer && actor.pet != nil && actor.pet.HP > 0 && actor.pendingPetCmd == nil {
			sb.scheduleFighterAutoTurnLocked(idx, sb.round)
		}
		sb.mu.Unlock()
		flushBattleOutboundPackets(readyOut)
		return
	}

	roundOut, fledFighters := sb.completeRoundLocked()
	out := make([]battleOutboundPacket, 0, len(readyOut)+len(roundOut))
	out = append(out, readyOut...)
	out = append(out, roundOut...)
	toggleSyncs := sb.drainPendingToggleSyncsLocked()
	sb.mu.Unlock()

	flushBattleOutboundPackets(out)
	flushPendingToggleSyncs(toggleSyncs)
	for _, ff := range fledFighters {
		sb.releaseSingleSparFighter(ff, "你在切磋中逃跑（判负），已主动撤离切磋，状态已恢复。")
	}
}

func (sb *SparBattle) normalizeFighterCommandLocked(actor *sparFighter, sub *battleSubmittedCommand) {
	if actor == nil || sub == nil {
		return
	}
	sub.cmd.ActorID = actor.unitID
	sub.cmd.ActorPosition = 1
	if sub.cmd.Action == battleActionSkill && sub.logic != nil &&
		!sub.logic.ShouldFallbackToNormalAttack() &&
		(sub.logic.Scope == config.SkillScopeSelf || sub.logic.Scope == config.SkillScopeAlly) {
		if sub.logic.TargetOwnPet {
			if actor.pet != nil && actor.pet.HP > 0 {
				sub.cmd.TargetID = actor.pet.ID
				return
			}
		} else if sub.logic.Scope == config.SkillScopeSelf {
			sub.cmd.TargetID = actor.unitID
			return
		} else if sub.logic.IsRevive {
			var rt *sparFighter
			var rp *battlePetCombatant
			if sub.isAuto || !sub.cmd.Manual {
				rt, rp = sb.pickSparPlayerReviveTargetLocked(actor)
			} else {
				rt, rp = sb.resolveAllyReviveTargetLocked(actor, sub.cmd.TargetID)
			}
			if rt != nil {
				sub.cmd.TargetID = rt.unitID
			} else if rp != nil {
				sub.cmd.TargetID = rp.ID
			}
			return
		} else {
			if (sub.logic.TargetMode == config.SkillTargetSingle || sub.logic.IsDispel) && sub.cmd.TargetID > 0 {
				if pOwner, tPet := sb.findPetByUnitIDLocked(sub.cmd.TargetID); pOwner != nil && pOwner.camp == actor.camp && tPet != nil && tPet.HP > 0 {
					sub.cmd.TargetID = tPet.ID
					return
				}
			}
			ally := sb.firstLivingAllyOrSelfLocked(actor, sub.cmd.TargetID)
			sub.cmd.TargetID = ally.unitID
			return
		}
	}
	if sub.cmd.Action == battleActionSkill && sub.logic != nil &&
		!sub.logic.ShouldFallbackToNormalAttack() &&
		sub.logic.TargetEnemyPet {
		if sub.cmd.TargetID == 0 {
			if _, oppPet := sb.firstLivingEnemyPetLocked(actor.camp); oppPet != nil {
				sub.cmd.TargetID = oppPet.ID
			}
		}
		return
	}
	if sub.cmd.Action == battleActionNormal || sub.cmd.Action == battleActionSkill {
		t := sb.findFighterByUnitIDLocked(sub.cmd.TargetID)
		pOwner, tPet := sb.findPetByUnitIDLocked(sub.cmd.TargetID)
		validEnemyFighter := t != nil && t.camp != actor.camp && sb.canActFighter(t)
		validEnemyPet := pOwner != nil && pOwner.camp != actor.camp && tPet != nil && sb.canActPet(pOwner)
		if !validEnemyFighter && !validEnemyPet {
			if opp := sb.firstLivingEnemyLocked(actor.camp); opp != nil {
				sub.cmd.TargetID = opp.unitID
			} else if _, oppPet := sb.firstLivingEnemyPetLocked(actor.camp); oppPet != nil {
				sub.cmd.TargetID = oppPet.ID
			}
		}
	}
}

func (sb *SparBattle) normalizePetCommandLocked(actor *sparFighter, sub *battleSubmittedCommand) {
	if actor == nil || actor.pet == nil || sub == nil {
		return
	}
	sub.cmd.ActorID = actor.pet.ID
	sub.cmd.ActorPosition = 2
	if sub.cmd.Action == battleActionNormal || sub.cmd.Action == battleActionSkill || sub.cmd.Action == 0 {
		if shouldSkipPetEnemyTargetRewrite(sub.cmd) {
			logic := config.GetPetSkillLogicByID(sub.cmd.SkillID)
			tf := sb.findFighterByUnitIDLocked(sub.cmd.TargetID)
			pOwner, tPet := sb.findPetByUnitIDLocked(sub.cmd.TargetID)
			validAllyFighter := tf != nil && tf.camp == actor.camp && sb.isActiveFighter(tf) && (logic.IsRevive || tf.hp > 0)
			validAllyPet := pOwner != nil && pOwner.camp == actor.camp && sb.isActiveFighter(pOwner) && tPet != nil && (logic.IsRevive || tPet.HP > 0)
			if logic.IsRevive && (sub.isAuto || !sub.cmd.Manual || (!validAllyFighter && !validAllyPet)) {
				sub.cmd.TargetID = sb.pickSparPetReviveTargetLocked(actor)
			} else if !validAllyFighter && !validAllyPet {
				if actor.hp > 0 {
					sub.cmd.TargetID = actor.unitID
				} else {
					sub.cmd.TargetID = actor.pet.ID
				}
			}
			return
		}
		t := sb.findFighterByUnitIDLocked(sub.cmd.TargetID)
		pOwner, tPet := sb.findPetByUnitIDLocked(sub.cmd.TargetID)
		validEnemyFighter := t != nil && t.camp != actor.camp && sb.canActFighter(t)
		validEnemyPet := pOwner != nil && pOwner.camp != actor.camp && tPet != nil && sb.canActPet(pOwner)
		if !validEnemyFighter && !validEnemyPet {
			if opp := sb.firstLivingEnemyLocked(actor.camp); opp != nil {
				sub.cmd.TargetID = opp.unitID
			} else if _, oppPet := sb.firstLivingEnemyPetLocked(actor.camp); oppPet != nil {
				sub.cmd.TargetID = oppPet.ID
			}
		}
	}
}

// SubmitPetCommand 提交切磋中出战宠物的回合指令
func (sb *SparBattle) SubmitPetCommand(s Session, sub *battleSubmittedCommand) {
	if sb == nil || s == nil || sub == nil {
		return
	}
	sb.mu.Lock()
	if sb.finished || sb.pendingEnd {
		sb.mu.Unlock()
		return
	}
	idx := sb.fighterIndexLocked(s)
	if idx < 0 {
		sb.mu.Unlock()
		return
	}
	actor := sb.fighters[idx]
	if actor.pet == nil {
		sb.mu.Unlock()
		return
	}
	actor.consumePreservedPetAuto(sub.isAuto, sub.fromServerTimer, &sub.cmd)
	sb.normalizePetCommandLocked(actor, sub)

	if sb.awaitingAck {
		var out []battleOutboundPacket
		actor.handleAwaitingAckSubmit(sub, actor.hp, actor.session, true, &out)
		sb.mu.Unlock()
		flushBattleOutboundPackets(out)
		return
	}
	var readyOut []battleOutboundPacket
	if pkt, ok := actor.consumeClientAutoRestore(sub.isAuto, sub.fromServerTimer, actor.session); ok {
		readyOut = append(readyOut, battleOutboundPacket{dst: actor.session, pkt: pkt})
	}
	actor.needTurnReopen = false
	if actor.pendingPetCmd != nil {
		if sub.isAuto {
			actor.autoBattle = true
			cmdCopy := sub.cmd
			actor.autoPetCmd = &cmdCopy
			refundSubmittedBattleConsumable(actor.session, actor.pendingPetCmd, &readyOut)
			actor.pendingPetCmd = sub
			if sb.allLivingReadyLocked() {
				roundOut, fledFighters := sb.completeRoundLocked()
				out := make([]battleOutboundPacket, 0, len(readyOut)+len(roundOut))
				out = append(out, readyOut...)
				out = append(out, roundOut...)
				toggleSyncs := sb.drainPendingToggleSyncsLocked()
				sb.mu.Unlock()
				flushBattleOutboundPackets(out)
				flushPendingToggleSyncs(toggleSyncs)
				for _, ff := range fledFighters {
					sb.releaseSingleSparFighter(ff, "你在切磋中逃跑（判负），已主动撤离切磋，状态已恢复。")
				}
				return
			}
		} else if sub.cmd.Manual {
			refundSubmittedBattleConsumable(actor.session, actor.pendingPetCmd, &readyOut)
			actor.clearManualAuto()
			actor.pendingPetCmd = sub
			if sb.allLivingReadyLocked() {
				roundOut, fledFighters := sb.completeRoundLocked()
				out := make([]battleOutboundPacket, 0, len(readyOut)+len(roundOut))
				out = append(out, readyOut...)
				out = append(out, roundOut...)
				toggleSyncs := sb.drainPendingToggleSyncsLocked()
				sb.mu.Unlock()
				flushBattleOutboundPackets(out)
				flushPendingToggleSyncs(toggleSyncs)
				for _, ff := range fledFighters {
					sb.releaseSingleSparFighter(ff, "你在切磋中逃跑（判负），已主动撤离切磋，状态已恢复。")
				}
				return
			}
		} else {
			refundSubmittedBattleConsumable(actor.session, sub, &readyOut)
		}
		sb.mu.Unlock()
		flushBattleOutboundPackets(readyOut)
		return
	}
	if sub.isAuto {
		actor.autoBattle = true
		cmdCopy := sub.cmd
		actor.autoPetCmd = &cmdCopy
	} else if sub.cmd.Manual {
		actor.clearManualAuto()
	}
	actor.pendingPetCmd = sub

	sb.emitAllActiveLocked(&readyOut, newBattleReadyPacket(actor.pet.ID))
	if !sb.allLivingReadyLocked() {
		sb.mu.Unlock()
		flushBattleOutboundPackets(readyOut)
		return
	}

	roundOut, fledFighters := sb.completeRoundLocked()
	out := make([]battleOutboundPacket, 0, len(readyOut)+len(roundOut))
	out = append(out, readyOut...)
	out = append(out, roundOut...)
	toggleSyncs := sb.drainPendingToggleSyncsLocked()
	sb.mu.Unlock()
	flushBattleOutboundPackets(out)
	flushPendingToggleSyncs(toggleSyncs)
	for _, ff := range fledFighters {
		sb.releaseSingleSparFighter(ff, "你在切磋中逃跑（判负），已主动撤离切磋，状态已恢复。")
	}
}

func (f *sparFighter) toCombatStats(isMagical bool) config.BattleStats {
	snap := f.baseStats
	snap.Position = f.position
	snap.HP = f.hp
	snap.MP = f.mp
	return buildConfigBattleStats(snap, f.buffs, isMagical)
}

func (f *sparFighter) effectiveSpeed() int32 {
	return effectiveBattleSpeed(int32(f.speed), f.buffs)
}

type sparActorEntry struct {
	fighterIdx int
	isPet      bool
	speed      int32
}

func (sb *SparBattle) resolveSparGuardTargetLocked(camp int16, selfUnitID, desiredTargetID, fallbackTargetID int32) int32 {
	checkCandidate := func(targetID int32) bool {
		if targetID <= 0 || targetID == selfUnitID {
			return false
		}
		if tf := sb.findFighterByUnitIDLocked(targetID); tf != nil && tf.camp == camp && sb.canActFighter(tf) {
			return true
		}
		if pOwner, pet := sb.findPetByUnitIDLocked(targetID); pOwner != nil && pOwner.camp == camp && pet != nil && sb.canActPet(pOwner) {
			return true
		}
		return false
	}
	if checkCandidate(desiredTargetID) {
		return desiredTargetID
	}
	if checkCandidate(fallbackTargetID) {
		return fallbackTargetID
	}
	for _, f := range sb.fighters {
		if f != nil && f.camp == camp && sb.canActFighter(f) && f.unitID != selfUnitID {
			return f.unitID
		}
		if f != nil && f.camp == camp && sb.canActPet(f) && f.pet.ID != selfUnitID {
			return f.pet.ID
		}
	}
	return 0
}

type sparGuardRef struct {
	unitID  int32
	hp      *int32
	fighter *sparFighter
	pet     *battlePetCombatant
}

func (sb *SparBattle) applySparFighterDamageLocked(target *sparFighter, dmg int32, applyLowHP, grantHitSP bool) []BattleEffect {
	if target == nil {
		return nil
	}
	effects, diedNow := applyCombatantPlayerDamage(dmg, playerDamageOptions{
		TargetID:     target.unitID,
		HP:           &target.hp,
		MaxHP:        target.maxHP,
		SP:           &target.sp,
		MaxSP:        target.maxSP,
		EquipEffects: target.baseStats.EquipEffects,
		GodBlessUsed: &target.godBlessUsed,
		ApplyLowHP:   applyLowHP,
		GrantHitSP:   grantHitSP,
	}, &target.buffs)
	if diedNow {
		target.diedThisRound = true
	}
	return effects
}

func (sb *SparBattle) applySparGuardDamageLocked(guard sparGuardRef, guardDmg int32) []BattleEffect {
	if guard.fighter != nil {
		return sb.applySparFighterDamageLocked(guard.fighter, guardDmg, true, true)
	}
	if guard.pet != nil {
		return applyBattleDamageToPetWithBuffs(guard.pet, guardDmg)
	}
	if guard.hp == nil {
		return nil
	}
	return applyBattleDamageToPet(guard.unitID, guard.hp, guardDmg)
}

func (sb *SparBattle) findActiveGuardForTargetLocked(camp int16, targetID int32, hitIdx int, breakGuardAfterFirst bool) (sparGuardRef, bool) {
	return sb.findGuardWithExclusionsLocked(camp, targetID, hitIdx, breakGuardAfterFirst, false, nil)
}

func (sb *SparBattle) currentRound() int32 {
	if sb == nil {
		return 0
	}
	sb.mu.Lock()
	r := sb.round
	sb.mu.Unlock()
	return r
}

func (sb *SparBattle) findGuardWithExclusionsLocked(
	camp int16,
	targetID int32,
	hitIdx int,
	breakGuardAfterFirst bool,
	isGroupAttack bool,
	hitTargets map[int32]bool,
) (sparGuardRef, bool) {
	candidates := make([]battleGuardCandidate, 0, len(sb.fighters))
	for _, f := range sb.fighters {
		if f == nil || f.camp != camp || f.fled || f.disconnected {
			continue
		}
		candidates = append(candidates, battleGuardCandidate{
			unitID:        f.unitID,
			hp:            &f.hp,
			guardTargetID: &f.guardTargetID,
			buffs:         f.buffs,
			pet:           f.pet,
			ref:           f,
		})
	}
	gid, ghp, ownerRef, found := findActiveBattleGuard(candidates, targetID, hitIdx, breakGuardAfterFirst, isGroupAttack, hitTargets)
	if !found {
		return sparGuardRef{}, false
	}
	owner, _ := ownerRef.(*sparFighter)
	var guardPet *battlePetCombatant
	if owner == nil {
		for _, f := range sb.fighters {
			if f != nil && f.pet != nil && f.pet.ID == gid {
				guardPet = f.pet
				break
			}
		}
	}
	return sparGuardRef{unitID: gid, hp: ghp, fighter: owner, pet: guardPet}, true
}

func (sb *SparBattle) applySparConsumableLocked(
	out *[]battleOutboundPacket,
	camp int16,
	actorID int32,
	actorHealRate float64,
	defaultFighter *sparFighter,
	defaultHP *int32,
	defaultMaxHP int32,
	defaultMP *int32,
	defaultMaxMP int32,
	defaultBuffs *[]ActiveBuff,
	sub *battleSubmittedCommand,
) {
	if sub.itemHeal <= 0 && sub.itemMana <= 0 {
		sb.queueActionWithEffectsLocked(
			out,
			actorID,
			battleActionClientInstant,
			0,
			actorID,
			0,
			"空包",
			actionMarkerBattleEffect(actorID),
		)
		return
	}
	targetID := actorID
	targetHP := defaultHP
	targetMaxHP := defaultMaxHP
	targetMP := defaultMP
	targetMaxMP := defaultMaxMP
	targetBuffs := defaultBuffs
	targetFighter := defaultFighter
	var targetPet *battlePetCombatant

	desired := sub.cmd.TargetID
	resolved := false
	if desired > 0 {
		if tf := sb.findFighterByUnitIDLocked(desired); tf != nil && tf.camp == camp && sb.isActiveFighter(tf) {
			if sub.itemIsRevive || tf.hp > 0 {
				targetID = tf.unitID
				targetHP = &tf.hp
				targetMaxHP = tf.maxHP
				targetMP = &tf.mp
				targetMaxMP = tf.maxMP
				targetBuffs = &tf.buffs
				targetFighter = tf
				resolved = true
			}
		} else if pOwner, pet := sb.findPetByUnitIDLocked(desired); pOwner != nil && pOwner.camp == camp && sb.isActiveFighter(pOwner) && pet != nil {
			if sub.itemIsRevive || pet.HP > 0 {
				targetID = pet.ID
				targetHP = &pet.HP
				targetMaxHP = pet.MaxHP
				targetMP = &pet.MP
				targetMaxMP = pet.MaxMP
				targetBuffs = &pet.Buffs
				targetFighter = nil
				targetPet = pet
				resolved = true
			}
		}
	}
	if !resolved && sub.itemIsRevive {
		for _, f := range sb.fighters {
			if f == nil || f.camp != camp || !sb.isActiveFighter(f) {
				continue
			}
			if f.hp <= 0 {
				targetID = f.unitID
				targetHP = &f.hp
				targetMaxHP = f.maxHP
				targetMP = &f.mp
				targetMaxMP = f.maxMP
				targetBuffs = &f.buffs
				targetFighter = f
				resolved = true
				break
			}
			if f.pet != nil && f.pet.HP <= 0 {
				targetID = f.pet.ID
				targetHP = &f.pet.HP
				targetMaxHP = f.pet.MaxHP
				targetMP = &f.pet.MP
				targetMaxMP = f.pet.MaxMP
				targetBuffs = &f.pet.Buffs
				targetFighter = nil
				targetPet = f.pet
				resolved = true
				break
			}
		}
	}

	targetHealRate := 0.0
	if targetFighter != nil {
		targetHealRate = targetFighter.baseStats.EquipEffects.HealBonusRate()
	}
	wasDead := targetHP != nil && *targetHP <= 0
	effects := applyConsumableRestoreEffects(targetID, targetHP, targetMaxHP, targetMP, targetMaxMP, targetBuffs, sub.itemHeal, sub.itemMana, sub.itemIsRevive, actorHealRate, targetHealRate)
	if sub.itemIsRevive && wasDead && targetHP != nil && *targetHP > 0 {
		if targetFighter != nil {
			targetFighter.defending = false
			targetFighter.guardTargetID = 0
		} else if targetPet != nil {
			targetPet.defending = false
			targetPet.guardTargetID = 0
		}
	}
	itemName := sub.itemName
	if itemName == "" {
		itemName = "金创药"
	}
	actType, targetEff := resolveBattleConsumableActionVisual(sub.itemIsRevive, hasReviveBattleEffect(effects))
	sb.queueActionWithEffectsLocked(
		out,
		actorID,
		actType,
		0,
		targetID,
		targetEff,
		itemName,
		effects...,
	)
	if actType == battleActionSkill {
		var ownerID, ownPetID int32
		if f := sb.findFighterByUnitIDLocked(actorID); f != nil {
			ownerID = f.unitID
			if f.pet != nil {
				ownPetID = f.pet.ID
			}
		} else if owner, pet := sb.findPetByUnitIDLocked(actorID); owner != nil && pet != nil {
			ownerID = owner.unitID
			ownPetID = pet.ID
		}
		if unlocks := collectSameOwnerUnlockEffects(actorID, ownerID, ownPetID, effects); len(unlocks) > 0 {
			sb.queueActionWithEffectsLocked(out, 0, battleActionClientFloat, 0, 0, 0, itemName, unlocks...)
		}
	}
}

func (sb *SparBattle) buildSparRevivedPlayerCmdLocked(f *sparFighter) *battleSubmittedCommand {
	if f == nil {
		return nil
	}
	target, targetPet := sb.resolveEnemyTargetLocked(f.camp, 0)
	var targetID int32
	var targetPos int32 = 4
	if target != nil {
		targetID = target.unitID
		targetPos = 1
	} else if targetPet != nil {
		targetID = targetPet.ID
		targetPos = 2
	} else {
		return nil
	}
	cmd := BattleCommand{
		Action:         battleActionNormal,
		Side:           int8(sb.round),
		ActorID:        f.unitID,
		ActorPosition:  1,
		TargetID:       targetID,
		TargetPosition: targetPos,
		Confirmed:      1,
	}
	if f.autoBattle && f.autoCmd != nil && f.autoCmd.Action == battleActionDefend {
		cmd.Action = battleActionDefend
		cmd.TargetID = f.unitID
		cmd.TargetPosition = 1
		return &battleSubmittedCommand{cmd: cmd, isAuto: true}
	}
	if f.autoBattle && f.autoCmd != nil && f.autoCmd.Action == battleActionSkill && f.autoCmd.SkillID > 0 {
		if logic := config.GetSkillLogicByID(f.autoCmd.SkillID); logic != nil && !logic.ShouldFallbackToNormalAttack() && logic.Scope == config.SkillScopeEnemy {
			cmd.Action = battleActionSkill
			cmd.SkillID = logic.ClientID
			skillLvl := int16(1)
			if f.skills != nil {
				if sk, ok := f.skills[logic.ClientID]; ok && sk != nil && sk.Level > 0 {
					skillLvl = sk.Level
				}
			}
			cmd.SkillLevel = int32(skillLvl)
			return &battleSubmittedCommand{
				cmd:       cmd,
				logic:     logic,
				skillName: logic.Name,
				skillLvl:  skillLvl,
				isAuto:    true,
			}
		}
	}
	return &battleSubmittedCommand{cmd: cmd, isAuto: true}
}

func (sb *SparBattle) buildSparRevivedPetAttackCmdLocked(f *sparFighter) *battleSubmittedCommand {
	if f == nil || f.pet == nil {
		return nil
	}
	target, targetPet := sb.resolveEnemyTargetLocked(f.camp, 0)
	var targetID int32
	var targetPos int32 = 4
	if target != nil {
		targetID = target.unitID
		targetPos = 1
	} else if targetPet != nil {
		targetID = targetPet.ID
		targetPos = 2
	} else {
		return nil
	}
	cmd := BattleCommand{
		Action:         battleActionNormal,
		Side:           int8(sb.round),
		ActorID:        f.pet.ID,
		ActorPosition:  2,
		TargetID:       targetID,
		TargetPosition: targetPos,
		Confirmed:      1,
	}
	if f.autoBattle && f.autoPetCmd != nil && f.autoPetCmd.Action == battleActionDefend {
		cmd.Action = battleActionDefend
		cmd.TargetID = f.pet.ID
		cmd.TargetPosition = 2
		return &battleSubmittedCommand{cmd: cmd, isAuto: true}
	}
	if f.autoBattle && f.autoPetCmd != nil && f.autoPetCmd.Action == battleActionSkill && f.autoPetCmd.SkillID > 0 {
		if logic := config.GetPetSkillLogicByID(f.autoPetCmd.SkillID); logic != nil && config.PetOwnsSkill(f.pet.ModelID, logic.ClientID) {
			cmd = *f.autoPetCmd
			cmd.Side = int8(sb.round)
			cmd.ActorID = f.pet.ID
			cmd.ActorPosition = 2
			cmd.Manual = false
			cmd.Legacy = false
			if logic.Scope == config.SkillScopeEnemy {
				cmd.TargetID = targetID
				cmd.TargetPosition = targetPos
			}
		}
	}
	return &battleSubmittedCommand{
		cmd:    cmd,
		isAuto: true,
	}
}

func (sb *SparBattle) tickStartOfRoundPeriodicBuffsLocked(out *[]battleOutboundPacket) {
	var startEffects []BattleEffect
	for _, f := range sb.fighters {
		if f == nil || f.fled || f.disconnected {
			continue
		}
		effs, diedNow := tickCombatantUnitStartOfRound(combatantRoundTickUnit{
			UnitID:       f.unitID,
			HP:           &f.hp,
			MaxHP:        f.maxHP,
			MP:           &f.mp,
			MaxMP:        f.maxMP,
			Buffs:        &f.buffs,
			EquipEffects: f.baseStats.EquipEffects,
			GodBlessUsed: &f.godBlessUsed,
			Pet:                f.pet,
			MinDotDamage:       sparMinDotDamage,
			PoisonDamageReduce: f.baseStats.PoisonDamageReduce,
		})
		startEffects = append(startEffects, effs...)
		if diedNow {
			f.diedThisRound = true
		}
	}
	if len(startEffects) > 0 {
		var tickActor *sparFighter
		for _, f := range sb.fighters {
			if sb.isActiveFighter(f) {
				tickActor = f
				break
			}
		}
		if tickActor == nil {
			for _, f := range sb.fighters {
				if f != nil {
					tickActor = f
					break
				}
			}
		}
		if tickActor != nil {
			oppID := tickActor.unitID
			if opp := sb.firstLivingEnemyLocked(tickActor.camp); opp != nil {
				oppID = opp.unitID
			} else if oppLead := sb.campLeaderLocked(oppositeSparCamp(tickActor.camp)); oppLead != nil {
				oppID = oppLead.unitID
			}
			sb.queueActionWithEffectsLocked(
				out,
				tickActor.unitID,
				battleActionClientInstant,
				0,
				oppID,
				0,
				"状态结算",
				startEffects...,
			)
		}
	}
	camp1Alive := sb.campAliveCountLocked(1)
	camp2Alive := sb.campAliveCountLocked(2)
	if !sb.pendingEnd && (camp1Alive == 0 || camp2Alive == 0) {
		sb.pendingEnd = true
		switch {
		case camp1Alive == 0 && camp2Alive == 0:
			sb.winnerCamp = 0
		case camp1Alive == 0:
			sb.winnerCamp = 2
		default:
			sb.winnerCamp = 1
		}
	}
}
