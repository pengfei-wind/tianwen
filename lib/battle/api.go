package battle

import (
	"tw_wind/config"
	"tw_wind/lib/fuben"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

// CloseCleanup 会话断开时需在解锁后执行的战斗与观战清理动作
type CloseCleanup struct {
	SoloTowerHook    *fuben.BattleHook
	activeSpar       *SparBattle
	activeTeamBattle *TeamBattle
	activeSpectating *spectateSession
	soloSpectators   []*spectateSession
}

// DetachOnCloseLocked 在已持有会话锁的状态下摘除当前会话关联的战斗与观战引用
func (e *Env) DetachOnCloseLocked(s Session) CloseCleanup {
	var c CloseCleanup
	if isNilSession(s) {
		return c
	}
	st := s.BattleState()
	c.activeSpectating = st.Spectating
	st.Spectating = nil
	if st.Battle != nil {
		st.Battle.stopAutoTimer()
		if st.Battle.spar != nil {
			c.activeSpar = st.Battle.spar
		}
		if st.Battle.team != nil {
			c.activeTeamBattle = st.Battle.team
		}
		if st.Battle.spar == nil && st.Battle.team == nil {
			st.Battle.ackCtrl.stopLocked()
			st.Battle.manualTurnCtrl.stopLocked()
			c.SoloTowerHook = st.Battle.towerHook
			st.Battle.active = false
			c.soloSpectators = st.Battle.drainSpectators()
			st.Battle = nil
		}
	}
	return c
}

// Finish 在释放会话锁后完成观战退出与切磋/组队断线通知
func (c CloseCleanup) Finish(s Session) {
	if c.activeSpectating != nil {
		detachSpectateFromBattle(c.activeSpectating)
		c.activeSpectating.exitByViewer(false)
	}
	if len(c.soloSpectators) > 0 {
		finishSpectators(c.soloSpectators, "观战的战斗已结束。")
	}
	if c.activeSpar != nil {
		c.activeSpar.HandleDisconnect(s)
	}
	if c.activeTeamBattle != nil {
		c.activeTeamBattle.HandleDisconnect(s)
	}
}

// HandleBattleControlPacket 处理战斗准备、逃跑与动画确认控制包（OpCode 1040）
func (e *Env) HandleBattleControlPacket(s Session, pkt *protocol.Packet) {
	e.handleBattleControlPacket(s, pkt)
}

// HandleBattleCommandPacket 处理回合制战斗指令提交（OpCode 1041）
func (e *Env) HandleBattleCommandPacket(s Session, pkt *protocol.Packet) {
	e.handleBattleCommandPacket(s, pkt)
}

// HandleSparPacket 处理切磋邀请与应答协议（OpCode 1152）
func (e *Env) HandleSparPacket(s Session, pkt *protocol.Packet) {
	e.handleSparPacket(s, pkt)
}

// HandleBattleInteractPacket 处理强杀与观战交互协议（OpCode 1158）
func (e *Env) HandleBattleInteractPacket(s Session, pkt *protocol.Packet) {
	e.handleBattleInteractPacket(s, pkt)
}

// StartBattleWithEnemiesAndHook 启动单人指定敌群战斗（可附带副本回调钩子）
func (e *Env) StartBattleWithEnemiesAndHook(s Session, npcDef *npc.Definition, enemies []BattleEnemyCombatant, hook *fuben.BattleHook) bool {
	return e.startBattleWithEnemiesAndHook(s, npcDef, enemies, hook)
}

// StartTeamBattleWithEnemiesAndHook 启动组队指定敌群战斗（可附带副本回调钩子）
func (e *Env) StartTeamBattleWithEnemiesAndHook(s Session, npcDef *npc.Definition, enemies []BattleEnemyCombatant, followerIDs []int32, hook *fuben.BattleHook) bool {
	return e.startTeamBattleWithEnemiesAndHook(s, npcDef, enemies, followerIDs, hook)
}

// OnActiveToggleSkillChanged 在技能面板切换常驻开关技能时同步给进行中的战斗实例
func (e *Env) OnActiveToggleSkillChanged(s Session, activeName string) {
	if isNilSession(s) {
		return
	}
	b := s.BattleState().Battle
	if b == nil || !b.active {
		return
	}
	if activeName != "" {
		if b.spar != nil {
			if logic := config.GetSkillLogic(activeName); logic != nil {
				lvl, _ := e.LookupLearnedSkillLevel(s, activeName, logic.ClientID)
				if lvl <= 0 {
					lvl = 1
				}
				b.spar.ApplyToggleSkill(s, activeName, logic, lvl)
			}
		} else if b.team != nil {
			if logic := config.GetSkillLogic(activeName); logic != nil {
				lvl, _ := e.LookupLearnedSkillLevel(s, activeName, logic.ClientID)
				if lvl <= 0 {
					lvl = 1
				}
				b.team.ApplyToggleSkill(s, activeName, logic, lvl)
			}
		} else {
			e.applyStartOfBattleToggleSkill(s)
		}
		return
	}
	if b.spar != nil {
		b.spar.ClearToggleSkill(s)
	} else if b.team != nil {
		b.team.ClearToggleSkill(s)
	} else {
		e.applyStartOfBattleToggleSkill(s)
	}
}

// OnBattleAutoSkillUpdated 在技能面板变更自动技能勾选时通知当前战斗更新自动招式状态
func (e *Env) OnBattleAutoSkillUpdated(s Session, clientID int32, enabled bool) {
	e.onBattleAutoSkillUpdated(s, clientID, enabled)
}

// ResolveToggleSkillNameLocked 读取当前生效的常驻开关技能名称
func (e *Env) ResolveToggleSkillNameLocked(s Session) string {
	return e.resolveToggleSkillNameLocked(s)
}
