package battle

import (
	"time"

	"tw_wind/config"
	"tw_wind/lib/pet"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/skill"
)

func (e *Env) handleSoloManualTurnTimeout(s Session, targetBattle *BattleSession, expectedRound int32) {
	if s == nil || targetBattle == nil {
		return
	}
	s.SessionLock()
	defer s.SessionUnlock()

	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		return
	}
	b := s.BattleState().Battle
	if b == nil || b != targetBattle || !b.active || b.spar != nil || b.team != nil || b.awaitingAck || b.pendingEnd || b.round != expectedRound {
		return
	}
	b.stopManualTurnTimer()
	b.stopAutoTimer()
	b.autoBattle = true
	b.restoreClientAuto = true

	var autoCmd BattleCommand
	if b.pendingPlayerCmd != nil {
		autoCmd = *b.pendingPlayerCmd
	} else if b.autoCmd != nil {
		autoCmd = *b.autoCmd
	} else {
		enemyID := b.enemyUnitID
		if enemy := b.firstLivingEnemy(); enemy != nil {
			enemyID = enemy.ID
		}
		autoCmd = BattleCommand{
			Action:         battleActionNormal,
			ActorID:        b.playerUnitID,
			ActorPosition:  1,
			TargetID:       enemyID,
			TargetPosition: 4,
			Confirmed:      1,
		}
	}
	autoCmd.Side = int8(b.round)
	autoCmd.ActorID = b.playerUnitID
	autoCmd.ActorPosition = 1
	autoCmd.Manual = false
	autoCmd.Legacy = false
	e.applyConfiguredAutoSkillToCommand(s, &autoCmd)
	if autoCmd.Action == battleActionNormal || autoCmd.Action == battleActionSkill {
		targetAlive := false
		if autoCmd.TargetID != 0 && autoCmd.TargetID != b.playerUnitID {
			for i := range b.enemies {
				if b.enemies[i].ID == autoCmd.TargetID && b.enemies[i].HP > 0 {
					targetAlive = true
					break
				}
			}
		}
		if !targetAlive {
			if enemy := b.firstLivingEnemy(); enemy != nil {
				autoCmd.TargetID = enemy.ID
				autoCmd.TargetPosition = 4
			}
		}
	}
	autoCopy := autoCmd
	b.autoCmd = &autoCopy

	var autoPet *BattleCommand
	if b.pet != nil && b.pet.HP > 0 {
		if b.pendingPetCmd != nil {
			cp := *b.pendingPetCmd
			autoPet = &cp
		} else if b.autoPetCmd != nil {
			cp := *b.autoPetCmd
			autoPet = &cp
		} else {
			enemyID := b.enemyUnitID
			if enemy := b.firstLivingEnemy(); enemy != nil {
				enemyID = enemy.ID
			}
			autoPet = &BattleCommand{
				Action:         battleActionNormal,
				Side:           int8(b.round),
				ActorID:        b.pet.ID,
				ActorPosition:  2,
				TargetID:       enemyID,
				TargetPosition: 4,
				Confirmed:      1,
			}
		}
		autoPet.Side = int8(b.round)
		autoPet.ActorID = b.pet.ID
		autoPet.ActorPosition = 2
		petCopy := *autoPet
		b.autoPetCmd = &petCopy
	} else if b.pet != nil && b.pendingPetCmd != nil {
		cp := *b.pendingPetCmd
		cp.Side = int8(b.round)
		cp.ActorID = b.pet.ID
		cp.ActorPosition = 2
		autoPet = &cp
	}
	b.preserveRestoredPetAuto = shouldPreserveRestoredPetAuto(b.autoPetCmd)
	e.completeBattleRound(s, autoCmd, autoPet)
}

func (e *Env) scheduleAutoBattleTurnLocked(s Session, expectedRound int32) {
	b := s.BattleState().Battle
	if b == nil || !b.active || b.spar != nil || !b.autoBattle || b.awaitingAck || b.pendingEnd {
		return
	}
	b.stopAutoTimer()
	delay := getAutoBattleTurnDelay()
	if b.restoreClientAuto {
		delay = getClientAutoRestoreDelay()
	}
	targetBattle := b
	b.autoTimer = time.AfterFunc(delay, func() {
		e.executeScheduledAutoTurn(s, targetBattle, expectedRound)
	})
}

func (e *Env) executeScheduledAutoTurn(s Session, targetBattle *BattleSession, expectedRound int32) {
	if s == nil || targetBattle == nil {
		return
	}
	s.SessionLock()
	defer s.SessionUnlock()

	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		return
	}
	b := s.BattleState().Battle
	if b == nil || b != targetBattle || !b.active || b.spar != nil || b.awaitingAck || b.pendingEnd || !b.autoBattle || b.round != expectedRound {
		return
	}
	b.stopAutoTimer()

	var autoCmd BattleCommand
	if b.pendingPlayerCmd != nil {
		autoCmd = *b.pendingPlayerCmd
	} else if b.autoCmd != nil {
		autoCmd = *b.autoCmd
	} else {
		autoCmd = BattleCommand{
			Action:         battleActionNormal,
			ActorID:        b.playerUnitID,
			ActorPosition:  1,
			TargetID:       b.enemyUnitID,
			TargetPosition: 4,
			Confirmed:      1,
		}
	}
	autoCmd.Side = int8(b.round)
	autoCmd.ActorID = b.playerUnitID
	autoCmd.Manual = false
	autoCmd.Legacy = false
	e.applyConfiguredAutoSkillToCommand(s, &autoCmd)

	if autoCmd.Action == battleActionNormal || autoCmd.Action == battleActionSkill {
		targetAlive := false
		if autoCmd.TargetID != 0 && autoCmd.TargetID != b.playerUnitID {
			for i := range b.enemies {
				if b.enemies[i].ID == autoCmd.TargetID && b.enemies[i].HP > 0 {
					targetAlive = true
					break
				}
			}
		}
		if !targetAlive {
			if enemy := b.firstLivingEnemy(); enemy != nil {
				autoCmd.TargetID = enemy.ID
				autoCmd.TargetPosition = 4
			}
		}
	}
	autoCopy := autoCmd
	b.autoCmd = &autoCopy

	var autoPet *BattleCommand
	if b.pet != nil && b.pet.HP > 0 {
		if b.pendingPetCmd != nil {
			cp := *b.pendingPetCmd
			autoPet = &cp
		} else if b.autoPetCmd != nil {
			cp := *b.autoPetCmd
			autoPet = &cp
		} else {
			autoPet = &BattleCommand{
				Action:        battleActionNormal,
				Side:          int8(b.round),
				ActorID:       b.pet.ID,
				ActorPosition: 2,
				TargetID:      autoCmd.TargetID,
				Confirmed:     1,
			}
		}
		autoPet.Side = int8(b.round)
		autoPet.ActorID = b.pet.ID
		petCopy := *autoPet
		b.autoPetCmd = &petCopy
	}

	e.completeBattleRound(s, autoCmd, autoPet)
}

func (e *Env) dispatchSparCommandLocked(s Session, pkt *protocol.Packet, b *BattleSession) {
	spar := b.spar
	cmd, ok := parseBattleCommandPacket(pkt, b)
	if !ok {
		s.SessionUnlock()
		spar.ReopenTurnForAutoCancel(s)
		return
	}
	if cmd.IsReady101 {
		s.SessionUnlock()
		return
	}

	if cmd.Action == battleActionClientFlee {
		cmd.ActorID = b.playerUnitID
		cmd.ActorPosition = 1
		cmd.Manual = true
		s.SessionUnlock()
		spar.SubmitCommand(s, &battleSubmittedCommand{cmd: cmd})
		return
	}

	isPetCmd := cmd.ActorPosition == 2 || cmd.ActorID == pet.DefaultUnitID(b.playerUnitID) || spar.isBattlePetUnitForSession(s, cmd.ActorID)

	if cmd.Action == battleActionFlee {
		if cmd.Manual || cmd.Legacy || cmd.TargetID < 0 {
			cmd.Action = battleActionClientFlee
			cmd.ActorID = b.playerUnitID
			cmd.ActorPosition = 1
			cmd.Manual = true
			s.SessionUnlock()
			spar.SubmitCommand(s, &battleSubmittedCommand{cmd: cmd})
			return
		}
		if isPetCmd {
			s.SessionUnlock()
			return
		}
		b.pendingPlayerCmd = nil
		b.pendingPetCmd = nil
		b.clearManualAuto()
		s.SessionUnlock()
		spar.ReopenTurnForAutoCancel(s)
		return
	}

	if isPetCmd {
		if !spar.hasBattlePetForSession(s) {
			s.SessionUnlock()
			return
		}
		cmd.ActorPosition = 2
		isAuto := !cmd.Manual && !cmd.Legacy
		if isAuto {
			b.autoBattle = true
			autoCopy := cmd
			b.autoPetCmd = &autoCopy
		} else if cmd.Manual {
			b.autoBattle = false
			b.restoreClientAuto = false
			b.preserveRestoredPetAuto = false
			b.autoPetCmd = nil
		}
		sub := e.buildSubmittedCmdOptLocked(s, cmd, spar.isPetCharmedForSession(s))
		sub.isAuto = isAuto
		s.SessionUnlock()
		spar.SubmitPetCommand(s, sub)
		return
	}

	cmd.ActorID = b.playerUnitID
	cmd.ActorPosition = 1
	if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill) && (cmd.TargetID == b.playerUnitID || cmd.TargetID == 0) {
		if enemy := b.firstLivingEnemy(); enemy != nil {
			cmd.TargetID = enemy.ID
			cmd.TargetPosition = 1
		}
	}
	isAuto := !cmd.Manual && !cmd.Legacy
	if isAuto {
		e.recordAutoClientSelection(s, cmd)
		e.applyConfiguredAutoSkillToCommand(s, &cmd)
		b.autoBattle = true
		autoCopy := cmd
		b.autoCmd = &autoCopy
	} else if cmd.Manual {
		b.autoBattle = false
		b.restoreClientAuto = false
		b.preserveRestoredPetAuto = false
		b.autoCmd = nil
	}

	sub := e.buildSubmittedCmdLocked(s, cmd)
	sub.isAuto = isAuto
	s.SessionUnlock()
	spar.SubmitCommand(s, sub)
}

// handleBattleCommandPacket 处理回合战斗操作指令（OpCode 1041）
func (e *Env) handleBattleCommandPacket(s Session, pkt *protocol.Packet) {
	s.SessionLock()
	if !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	if s.BattleState().Spectating != nil {
		shouldExit := pkt != nil && len(pkt.Elements) == 1
		if shouldExit {
			if action, ok := pkt.GetInteger(0); !ok || int32(action) != battleActionExitSpectate {
				shouldExit = false
			}
		}
		s.SessionUnlock()
		if shouldExit {
			e.exitSpectate(s, true)
		}
		return
	}
	if s.BattleState().Battle == nil || !s.BattleState().Battle.active {
		s.SessionUnlock()
		return
	}
	b := s.BattleState().Battle
	if b.spar != nil {
		e.dispatchSparCommandLocked(s, pkt, b)
		return
	}
	if b.team != nil {
		e.dispatchTeamBattleCommandLocked(s, pkt, b)
		return
	}
	var drainedSpectators []*spectateSession
	defer func() {
		s.SessionUnlock()
		if len(drainedSpectators) > 0 {
			finishSpectators(drainedSpectators, "观战的战斗已结束。")
		}
	}()

	cmd, ok := parseBattleCommandPacket(pkt, b)
	if !ok {
		if !b.awaitingAck && !b.pendingEnd {
			b.pendingPlayerCmd = nil
			b.pendingPetCmd = nil
			b.needTurnReopen = false
			_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
			e.scheduleManualTurnTimeoutLocked(s, b.round)
		}
		return
	}
	if cmd.IsReady101 {
		return
	}

	if cmd.Action == battleActionClientFlee {
		cmd.Manual = true
	} else if cmd.Action == battleActionFlee {
		// 手动 10 字段逃跑指令、旧版单字段逃跑或 TargetID < 0 撤退指令统一按人物回合逃跑入队
		if cmd.Manual || cmd.Legacy || cmd.TargetID < 0 {
			cmd.Action = battleActionClientFlee
			cmd.Manual = true
		} else {
			// 3 字段 [201, side, actorID] 为取消自动战斗通知
			b.stopAutoTimer()
			if isPetCmd := cmd.ActorPosition == 2 || (b.pet != nil && cmd.ActorID == b.pet.ID) || cmd.ActorID == pet.DefaultUnitID(b.playerUnitID); isPetCmd {
				return
			}
			b.clearManualAuto()
			if b.awaitingAck || b.pendingEnd {
				return
			}
			b.pendingPlayerCmd = nil
			b.pendingPetCmd = nil
			b.needTurnReopen = false
			_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
			e.scheduleManualTurnTimeoutLocked(s, b.round)
			return
		}
	}

	if b.pendingEnd {
		return
	}

	isPetCmd := cmd.ActorPosition == 2 || (b.pet != nil && cmd.ActorID == b.pet.ID) || cmd.ActorID == pet.DefaultUnitID(b.playerUnitID)

	if b.awaitingAck {
		// 动画播放期间在自动设定窗口修改配置，客户端只会上报一次 9 字段自动包并清空 ao.g，需保留到下一回合生效
		if !cmd.Manual && !cmd.Legacy {
			if b.restoreClientAuto {
				b.restoreClientAuto = false
				_ = s.SendPacket(newBattleShowAutoBoxPacket())
			}
			// 倒地期间客户端仍可能一次性上报自动设置更新（如自动防御），需保留到下一回合或复活后生效
			if isPetCmd {
				if b.pet != nil {
					if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill || cmd.Action == 0) &&
						!shouldSkipPetEnemyTargetRewrite(cmd) &&
						(cmd.TargetID == b.playerUnitID || cmd.TargetID == b.pet.ID || cmd.TargetID == 0) {
						if enemy := b.firstLivingEnemy(); enemy != nil {
							cmd.TargetID = enemy.ID
							cmd.TargetPosition = 4
						}
					}
					cmd.ActorID = b.pet.ID
					cmd.ActorPosition = 2
					b.autoBattle = true
					autoPetCopy := cmd
					b.autoPetCmd = &autoPetCopy
				}
			} else {
				if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill) &&
					(cmd.TargetID == b.playerUnitID || cmd.TargetID == 0) {
					if enemy := b.firstLivingEnemy(); enemy != nil {
						cmd.TargetID = enemy.ID
						cmd.TargetPosition = 4
					}
				}
				cmd.ActorID = b.playerUnitID
				cmd.ActorPosition = 1
				e.recordAutoClientSelection(s, cmd)
				e.applyConfiguredAutoSkillToCommand(s, &cmd)
				b.autoBattle = true
				autoCopy := cmd
				b.autoCmd = &autoCopy
			}
		}
		return
	}

	if isPetCmd {
		if b.pet == nil {
			return
		}
		b.needTurnReopen = false
		if !cmd.Manual && !cmd.Legacy {
			if b.restoreClientAuto {
				b.restoreClientAuto = false
				_ = s.SendPacket(newBattleShowAutoBoxPacket())
			}
			if b.preserveRestoredPetAuto {
				b.preserveRestoredPetAuto = false
				restorePetAutoCmdIfClientReset(&cmd, b.autoPetCmd)
			}
		}
		if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill || cmd.Action == 0) &&
			!shouldSkipPetEnemyTargetRewrite(cmd) &&
			(cmd.TargetID == b.playerUnitID || cmd.TargetID == b.pet.ID || cmd.TargetID == 0) {
			if enemy := b.firstLivingEnemy(); enemy != nil {
				cmd.TargetID = enemy.ID
				cmd.TargetPosition = 4
			}
		}
		cmd.ActorID = b.pet.ID
		cmd.ActorPosition = 2
		petCopy := cmd
		b.pendingPetCmd = &petCopy
		if !cmd.Manual && !cmd.Legacy {
			b.autoBattle = true
			autoPetCopy := cmd
			b.autoPetCmd = &autoPetCopy
		} else if cmd.Manual {
			b.clearManualAuto()
		}
		if b.pendingPlayerCmd != nil || (s.Player().HP <= 0 && (b.autoBattle || !cmd.Manual)) {
			var pCmd BattleCommand
			if b.pendingPlayerCmd != nil {
				pCmd = *b.pendingPlayerCmd
			}
			e.completeBattleRound(s, pCmd, b.pendingPetCmd)
		} else {
			readyPkt := newBattleReadyPacket(b.pet.ID)
			_ = s.SendPacket(readyPkt)
			b.deliverToSpectators(readyPkt)
		}
		return
	}

	// 自动战斗下客户端可能把自身作占位目标，修正为当前存活敌方
	if (cmd.Action == battleActionNormal || cmd.Action == battleActionSkill) &&
		(cmd.TargetID == b.playerUnitID || cmd.TargetID == 0) {
		if enemy := b.firstLivingEnemy(); enemy != nil {
			cmd.TargetID = enemy.ID
			cmd.TargetPosition = 4
		}
	}

	cmd.ActorID = b.playerUnitID
	cmd.ActorPosition = 1
	if !cmd.Manual && !cmd.Legacy && b.restoreClientAuto {
		b.restoreClientAuto = false
		_ = s.SendPacket(newBattleShowAutoBoxPacket())
	}
	if s.Player().HP <= 0 {
		if !cmd.Manual && !cmd.Legacy {
			e.recordAutoClientSelection(s, cmd)
			e.applyConfiguredAutoSkillToCommand(s, &cmd)
			b.autoBattle = true
			autoCopy := cmd
			b.autoCmd = &autoCopy
			b.needTurnReopen = false
			if b.pet != nil && b.pet.HP > 0 && b.pendingPetCmd == nil {
				e.scheduleAutoBattleTurnLocked(s, b.round)
				return
			}
			if b.pendingPetCmd != nil {
				e.completeBattleRound(s, cmd, b.pendingPetCmd)
			}
			return
		}
		if cmd.Manual {
			b.clearManualAuto()
		}
		b.needTurnReopen = false
		b.pendingPlayerCmd = &cmd
		if b.pet != nil && b.pendingPetCmd == nil {
			readyPkt := newBattleReadyPacket(b.playerUnitID)
			_ = s.SendPacket(readyPkt)
			b.deliverToSpectators(readyPkt)
			return
		}
		if b.pendingPetCmd != nil {
			e.completeBattleRound(s, cmd, b.pendingPetCmd)
		}
		return
	}
	if !cmd.Manual && !cmd.Legacy {
		e.recordAutoClientSelection(s, cmd)
		e.applyConfiguredAutoSkillToCommand(s, &cmd)
		b.autoBattle = true
		autoCopy := cmd
		b.autoCmd = &autoCopy
	} else if cmd.Manual {
		b.clearManualAuto()
	}
	b.needTurnReopen = false
	b.pendingPlayerCmd = &cmd

	if b.pet != nil && b.pendingPetCmd == nil && (b.pet.HP > 0 || (!b.autoBattle && cmd.Manual)) {
		readyPkt := newBattleReadyPacket(b.playerUnitID)
		_ = s.SendPacket(readyPkt)
		b.deliverToSpectators(readyPkt)
		// 重置自动计时器，避免人物与宠物两条 1041 更新包之间被 500ms 定时器打断拆成两回合
		if b.autoBattle && !cmd.Manual && !cmd.Legacy {
			e.scheduleAutoBattleTurnLocked(s, b.round)
		}
		return
	}
	playerCmd := *b.pendingPlayerCmd
	e.completeBattleRound(s, playerCmd, b.pendingPetCmd)
}

// handleBattleControlPacket 处理回合动画播放完成确认（OpCode 1040 SubCmd 2）
func (e *Env) handleBattleControlPacket(s Session, pkt *protocol.Packet) {
	s.SessionLock()

	if !s.IsInWorld() || s.Player() == nil || pkt == nil || len(pkt.Elements) == 0 {
		s.SessionUnlock()
		return
	}
	subCmd, ok := pkt.GetInteger(0)
	if !ok || int8(subCmd) != battleSubCmdPlayRound {
		s.SessionUnlock()
		return
	}
	if s.BattleState().Spectating != nil {
		s.SessionUnlock()
		return
	}
	if s.BattleState().Battle != nil && s.BattleState().Battle.active && s.BattleState().Battle.spar != nil {
		spar := s.BattleState().Battle.spar
		s.SessionUnlock()
		spar.HandleAck(s)
		return
	}
	if s.BattleState().Battle != nil && s.BattleState().Battle.active && s.BattleState().Battle.team != nil {
		tb := s.BattleState().Battle.team
		s.SessionUnlock()
		tb.HandleAck(s)
		return
	}
	if s.BattleState().Battle != nil && s.BattleState().Battle.active && !s.BattleState().Battle.awaitingAck {
		b := s.BattleState().Battle
		if b.needTurnReopen && !b.pendingEnd {
			b.needTurnReopen = false
			if b.pendingPlayerCmd == nil && !b.autoBattle {
				_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
				e.scheduleManualTurnTimeoutLocked(s, b.round)
			}
		}
		s.SessionUnlock()
		return
	}
	drainedSpectators := e.handleBattleTurnAck(s, false)
	s.SessionUnlock()
	if len(drainedSpectators) > 0 {
		finishSpectators(drainedSpectators, "观战的战斗已结束。")
	}
}

func (e *Env) handleBattleTurnAck(s Session, fromTimeout bool) []*spectateSession {
	b := s.BattleState().Battle
	if b == nil || !b.active {
		return nil
	}
	b.ackCtrl.stopLocked()
	b.awaitingAck = false
	if b.pendingEnd {
		b.needTurnReopen = false
		return e.finishBattle(s, b.outcome)
	}
	b.needTurnReopen = fromTimeout

	b.round++
	b.followUpHitThisRound = nil
	b.pendingPlayerCmd = nil
	b.pendingPetCmd = nil
	b.turnOpenedAt = time.Now()
	s.Player().State = player.StateWaitingCommand
	startEffects := collectStartOfRoundManaRegenEffects(
		b.playerUnitID,
		s.Player().HP,
		&s.Player().MP,
		s.Player().TotalStats.MaxMP,
		b.playerBuffs,
		player.CollectPlayerEquipEffects(s.Player()),
	)
	if b.pet != nil && b.pet.HP > 0 {
		startEffects = append(startEffects, collectStartOfRoundManaRegenEffects(
			b.pet.ID,
			b.pet.HP,
			&b.pet.MP,
			b.pet.MaxMP,
			b.pet.Buffs,
			battleEquipEffects{},
		)...)
	}
	if len(startEffects) > 0 {
		immPkt := newBattleImmediateEffectsPacket(startEffects...)
		_ = s.SendPacket(immPkt)
		b.deliverToSpectators(immPkt)
	}
	for _, availPkt := range buildBattleSkillAvailabilityPackets(&b.skillAvail, battleSkillAvailContext{
		Player:          s.Player(),
		HP:              s.Player().HP,
		MaxHP:           effectiveBattleMaxHP(s.Player().TotalStats.MaxHP, b.playerBuffs),
		MP:              s.Player().MP,
		SP:              s.Player().SP,
		MaxSP:           resolvePlayerMaxSP(s.Player()),
		Cooldowns:       b.cooldowns,
		FabaoUsedCounts: b.fabaoCastCounts,
		OwnPet:          b.pet,
		Buffs:           b.playerBuffs,
	}) {
		_ = s.SendPacket(availPkt)
	}
	if b.autoBattle && b.restoreClientAuto {
		_ = s.SendPacket(newEnterTurnCountdownPacket(b.playerUnitID, b.round, 1))
	} else {
		_ = s.SendPacket(newBattleEnterTurnPacket(b.playerUnitID, b.round))
	}
	b.deliverEnterTurnToSpectators(b.round)
	if b.autoBattle {
		e.scheduleAutoBattleTurnLocked(s, b.round)
	} else {
		e.scheduleManualTurnTimeoutLocked(s, b.round)
	}
	return nil
}

// getConfiguredAutoBattleSkill 获取面板勾选的自动主动技能
func getConfiguredAutoBattleSkill(s Session) (*player.LearnedSkill, *config.SkillLogic) {
	if s.Player() == nil || s.Player().Skills.Skills == nil {
		return nil, nil
	}
	for _, sk := range s.Player().Skills.Skills {
		if sk != nil && sk.AutoCast && !skill.IsToggleable(sk.Name) {
			logic := config.GetSkillLogic(sk.Name)
			if logic == nil && sk.SkillID > 0 {
				logic = config.GetSkillLogicByID(sk.SkillID)
			}
			if logic != nil && logic.IsPassive {
				continue
			}
			return sk, logic
		}
	}
	return nil, nil
}

// recordAutoClientSelection 记录客户端自动战斗选中的招式
func (e *Env) recordAutoClientSelection(s Session, cmd BattleCommand) {
	if s.BattleState().Battle == nil {
		return
	}
	s.BattleState().Battle.autoSkillState.recordClientSelection(cmd)
}

// applyConfiguredAutoSkillToCommand 将面板勾选的自动招式应用到当前战斗指令
func (e *Env) applyConfiguredAutoSkillToCommand(s Session, cmd *BattleCommand) {
	if cmd == nil || s.BattleState().Battle == nil {
		return
	}
	var enemyID int32
	if enemy := s.BattleState().Battle.firstLivingEnemy(); enemy != nil {
		enemyID = enemy.ID
	}
	s.BattleState().Battle.autoSkillState.applyConfiguredSkill(s, cmd, s.BattleState().Battle.playerUnitID, enemyID)
}

// onBattleAutoSkillUpdated 战中响应自动招式或常驻开关技能变更
func (e *Env) onBattleAutoSkillUpdated(s Session, clientID int32, enabled bool) {
	if s.BattleState().Battle == nil || !s.BattleState().Battle.active {
		return
	}
	b := s.BattleState().Battle

	if logic := config.GetSkillLogicByID(clientID); logic != nil && skill.IsToggleable(logic.Name) {
		if enabled {
			if b.spar != nil {
				lvl, _ := e.LookupLearnedSkillLevel(s, logic.Name, logic.ClientID)
				if lvl <= 0 {
					lvl = 1
				}
				b.spar.ApplyToggleSkill(s, logic.Name, logic, lvl)
			} else if b.team != nil {
				lvl, _ := e.LookupLearnedSkillLevel(s, logic.Name, logic.ClientID)
				if lvl <= 0 {
					lvl = 1
				}
				b.team.ApplyToggleSkill(s, logic.Name, logic, lvl)
			} else {
				e.applyStartOfBattleToggleSkill(s)
			}
		} else {
			if b.spar != nil {
				b.spar.ClearToggleSkill(s)
			} else if b.team != nil {
				b.team.ClearToggleSkill(s)
			} else {
				e.applyStartOfBattleToggleSkill(s)
			}
		}
		return
	}

	if b.team != nil {
		b.team.UpdateAutoSkillPreference(s, enabled)
		return
	}

	b.autoSkillState.autoSkillCleared = !enabled
	b.autoSkillState.preferPanelAutoSkill = true
	if b.autoCmd != nil {
		e.applyConfiguredAutoSkillToCommand(s, b.autoCmd)
	}
	if b.pendingPlayerCmd != nil && !b.pendingPlayerCmd.Manual && !b.pendingPlayerCmd.Legacy {
		e.applyConfiguredAutoSkillToCommand(s, b.pendingPlayerCmd)
	}
}

func (e *Env) finishBattle(s Session, outcome int8) []*spectateSession {
	if s.BattleState().Battle == nil {
		return nil
	}
	b := s.BattleState().Battle
	b.stopAutoTimer()
	b.stopManualTurnTimer()
	playerUnitID := b.playerUnitID
	enemyName := b.enemyName
	npcDef := b.npcDef
	towerHook := b.towerHook
	b.towerHook = nil
	b.active = false
	b.pendingEnd = false
	b.awaitingAck = false
	b.needTurnReopen = false
	b.roundActionCount = 0
	b.pendingPlayerCmd = nil
	b.pendingPetCmd = nil
	b.autoCmd = nil
	b.autoPetCmd = nil
	b.autoBattle = false
	b.stopAutoTimer()
	b.ackCtrl.stopLocked()
	petUnit := b.pet
	b.pet = nil
	drainedSpectators := b.drainSpectators()
	s.BattleState().Battle = nil
	if s.Player() != nil {
		s.Player().State = player.StateNone
		if s.Player().HP <= 0 {
			s.Player().HP = 1
		}
		if s.Player().MP < 0 {
			s.Player().MP = 0
		}
		s.Player().RecalculateStats()
		if petUnit != nil {
			s.Player().RestoreActivePetVitalsAfterBattle(petUnit.HP, petUnit.MP, false)
		}
	}
	s.SetSuppressNextBattleMapReload(true)

	var rewardRes pveVictoryRewardResult
	if outcome == BattleOutcomeVictory && s.Player() != nil {
		rewardRes = applyPvEVictoryRewards(s.Player(), npcDef, towerHook, 0, false, true)
		e.sendPvEVictoryRewardBanner(s, rewardRes)
	}

	_ = s.SendPacket(newBattleFinishPacket(playerUnitID))
	var petModelID int32
	if petUnit != nil {
		petModelID = petUnit.ModelID
	}
	for _, resetPkt := range buildSkillAvailResetPackets(&b.skillAvail, s.Player(), petModelID) {
		_ = s.SendPacket(resetPkt)
	}
	e.broadcastCombatFlag(playerUnitID, false)

	if outcome == BattleOutcomeVictory {
		e.sendPvEVictoryDropSyncs(s, rewardRes)
	}
	var autoRestore player.PostBattleAutoRestoreResult
	if s.Player() != nil {
		autoRestore = s.Player().ApplyPostBattleAutoRestore()
	}
	e.sendPvEBattleOutcomeNotices(s, outcome, enemyName, npcDef)
	s.SendPostBattleAutoRestoreNotice(autoRestore)

	s.SyncVitals()
	if petUnit != nil {
		s.SyncActivePetVitals()
	}
	_ = s.SavePlayer()
	if towerHook != nil {
		go e.notifyTowerBattleFinished(towerHook, outcome, s)
	}
	return drainedSpectators
}

// LookupLearnedSkillLevel 查询已学技能等级
func (e *Env) LookupLearnedSkillLevel(s Session, skillName string, skillID int32) (int16, bool) {
	if s.Player() == nil || s.Player().Skills.Skills == nil {
		return 1, false
	}
	if skillID > 0 {
		if sk, ok := s.Player().Skills.Skills[skillID]; ok && sk != nil && sk.Level > 0 {
			return sk.Level, true
		}
	}
	for _, sk := range s.Player().Skills.Skills {
		if sk != nil && sk.Name == skillName && sk.Level > 0 {
			return sk.Level, true
		}
	}
	return 1, false
}
