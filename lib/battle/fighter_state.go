package battle

import (
	"time"

	"tw_wind/lib/protocol"
)

// fighterAutoState 参战角色自动战斗、倒地恢复提示与回合重开公共状态机
type fighterAutoState struct {
	autoBattle              bool
	restoreClientAuto       bool
	preserveRestoredPetAuto bool
	autoCmd                 *BattleCommand
	autoPetCmd              *BattleCommand
	autoTimer               *time.Timer
	needTurnReopen          bool
}

func (st *fighterAutoState) stopAutoTimer() {
	if st != nil && st.autoTimer != nil {
		st.autoTimer.Stop()
		st.autoTimer = nil
	}
}

// clearManualAuto 手动提交指令或逃跑时终止自动计时并清空缓存的自动指令
func (st *fighterAutoState) clearManualAuto() {
	if st == nil {
		return
	}
	st.stopAutoTimer()
	st.autoBattle = false
	st.restoreClientAuto = false
	st.preserveRestoredPetAuto = false
	st.autoCmd = nil
	st.autoPetCmd = nil
}

func (st *fighterAutoState) recordPlayerAuto(cmd BattleCommand) {
	if st == nil {
		return
	}
	st.autoBattle = true
	cp := cmd
	st.autoCmd = &cp
}

func (st *fighterAutoState) recordPetAuto(cmd BattleCommand) {
	if st == nil {
		return
	}
	st.autoBattle = true
	cp := cmd
	st.autoPetCmd = &cp
}

// markAutoRestoreOnDeath 角色阵亡时停止自动计时，并记录下次自动回包时是否需通知客户端恢复自动框与宠物技能
func (st *fighterAutoState) markAutoRestoreOnDeath() {
	if st == nil {
		return
	}
	st.stopAutoTimer()
	if st.autoBattle {
		st.restoreClientAuto = true
		st.preserveRestoredPetAuto = st.autoPetCmd != nil &&
			st.autoPetCmd.Action == battleActionSkill &&
			st.autoPetCmd.SkillID > 0
		return
	}
	st.restoreClientAuto = false
	st.preserveRestoredPetAuto = false
}

// consumeClientAutoRestore 在客户端自动上报指令时消费一次恢复自动框状态
func (st *fighterAutoState) consumeClientAutoRestore(isAuto, fromServerTimer bool, sess Session) (*protocol.Packet, bool) {
	if st == nil || !isAuto || fromServerTimer || !st.restoreClientAuto {
		return nil, false
	}
	if sess == nil || sess.IsClosed() {
		return nil, false
	}
	st.restoreClientAuto = false
	return newBattleShowAutoBoxPacket(), true
}

// consumePreservedPetAuto 在客户端因角色倒地重置宠物自动普攻时恢复原先缓存的宠物自动技能
func (st *fighterAutoState) consumePreservedPetAuto(isAuto, fromServerTimer bool, cmd *BattleCommand) {
	if st == nil || cmd == nil || !isAuto || fromServerTimer || !st.preserveRestoredPetAuto {
		return
	}
	st.preserveRestoredPetAuto = false
	restorePetAutoCmdIfClientReset(cmd, st.autoPetCmd)
}

// handleAwaitingAckSubmit 处理等待回合动画确认期间收到的自动战斗状态更新
func (st *fighterAutoState) handleAwaitingAckSubmit(
	sub *battleSubmittedCommand,
	ownerHP int32,
	sess Session,
	isPet bool,
	out *[]battleOutboundPacket,
) {
	if st == nil || sub == nil || !sub.isAuto {
		return
	}
	if pkt, ok := st.consumeClientAutoRestore(true, sub.fromServerTimer, sess); ok && out != nil {
		*out = append(*out, battleOutboundPacket{dst: sess, pkt: pkt})
	}
	if ownerHP > 0 {
		if isPet {
			st.recordPetAuto(sub.cmd)
		} else {
			st.recordPlayerAuto(sub.cmd)
		}
	}
}

// handleDeadPlayerPreSubmit 处理倒地角色提交的自动状态缓存或手动预输入指令（同回合被复活后可立即出手）
func (st *fighterAutoState) handleDeadPlayerPreSubmit(
	sub *battleSubmittedCommand,
	sess Session,
	pendingCmd **battleSubmittedCommand,
	out *[]battleOutboundPacket,
) (emitReady bool) {
	if st == nil || sub == nil {
		return false
	}
	if sub.isAuto {
		st.recordPlayerAuto(sub.cmd)
		return false
	}
	if !sub.cmd.Manual {
		return false
	}
	st.clearManualAuto()
	if pendingCmd == nil {
		return false
	}
	wasReady := *pendingCmd != nil
	if wasReady {
		refundSubmittedBattleConsumable(sess, *pendingCmd, out)
	}
	*pendingCmd = sub
	return !wasReady
}
