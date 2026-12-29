package battle

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"sync"

	"tw_wind/config"
	"tw_wind/lib/fuben"
	"tw_wind/lib/fuben/tower"
	"tw_wind/lib/npc"
	"tw_wind/lib/player"
	"tw_wind/lib/skill"
)

// resolveToggleSkillNameLocked 获取当前激活的战内常驻开关技名称
func (e *Env) resolveToggleSkillNameLocked(s Session) string {
	if s == nil {
		return ""
	}
	if s.ActiveToggleSkill() != "" {
		return s.ActiveToggleSkill()
	}
	if s.Player() != nil && s.Player().Skills.Skills != nil {
		for _, sk := range s.Player().Skills.Skills {
			if sk != nil && sk.AutoCast && skill.IsToggleable(sk.Name) {
				return sk.Name
			}
		}
	}
	return ""
}

// buildSubmittedCmdLocked 解析并构建同步战场单回合指令
func (e *Env) buildSubmittedCmdLocked(s Session, cmd BattleCommand) *battleSubmittedCommand {
	return e.buildSubmittedCmdOptLocked(s, cmd, false)
}

// buildSubmittedCmdOptLocked 构建同步战场指令，按需跳过道具消耗
func (e *Env) buildSubmittedCmdOptLocked(s Session, cmd BattleCommand, ignoreItem bool) *battleSubmittedCommand {
	sub := &battleSubmittedCommand{cmd: cmd}
	switch cmd.Action {
	case battleActionSkill:
		logic, skillName, skillLevel := e.resolveBattleSkill(s, cmd)
		sub.logic = logic
		sub.skillName = skillName
		sub.skillLvl = skillLevel
	case battleActionUseItem:
		if !ignoreItem && cmd.SkillID > 0 {
			if item, remaining, gridSlot, ok := s.Player().ConsumeBagConsumableWithSync(int64(cmd.SkillID)); ok && item != nil {
				e.syncConsumedBagItem(s, item, remaining, gridSlot)
				sub.itemName = item.Name
				sub.itemHeal, sub.itemMana = resolveBattleConsumableEffects(item)
				sub.itemIsRevive = isReviveConsumable(item)
				sub.consumedItem = item
				sub.consumedGridSlot = gridSlot
			}
		}
	}
	return sub
}

// refundSubmittedBattleConsumable 退回因单位中途被控而取消结算的已扣消耗品，并排队下发背包同步包
func refundSubmittedBattleConsumable(sess Session, sub *battleSubmittedCommand, out *[]battleOutboundPacket) {
	if sess == nil || sess.Player() == nil || sub == nil || sub.consumedItem == nil {
		return
	}
	item := sub.consumedItem
	gridSlot := sub.consumedGridSlot
	sub.consumedItem = nil
	restored, restoredSlot, ok := sess.Player().RestoreConsumedBagItem(item, gridSlot)
	if !ok || restored == nil || sess.IsClosed() || out == nil {
		return
	}
	if pkt := sess.BuildItemSyncPacket(1, restored, 0, restoredSlot, -1, nil); pkt != nil {
		*out = append(*out, battleOutboundPacket{dst: sess, pkt: pkt})
	}
}

// canActAfterEnemiesDead 判断敌方全灭后该动作是否仍需执行完毕再退出战斗
func canActAfterEnemiesDead(cmd BattleCommand, logic *config.SkillLogic) bool {
	if cmd.Action == battleActionUseItem {
		return true
	}
	if cmd.Action == battleActionSkill && logic != nil && !logic.ShouldFallbackToNormalAttack() && !logic.TargetEnemyPet {
		return logic.TargetOwnPet || logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf
	}
	return false
}

// canCastAllySkillPostVictory 校验敌方全灭后施放己方或自身技能的条件，避免法力不足、冷却或祭宝次数耗尽时回退普攻
func canCastAllySkillPostVictory(logic *config.SkillLogic, mp int32, cooldowns map[int32]*skillCooldownState, ownPet *battlePetCombatant, player *player.Player, fabaoUsed map[int32]int32) bool {
	if logic == nil || logic.ShouldFallbackToNormalAttack() || logic.ConsumeAllSP {
		return false
	}
	if blocked, _ := checkFabaoSkillCastLimit(player, fabaoUsed, logic); blocked {
		return false
	}
	costMP := defaultBattleSkillMPCost
	if skill.IsToggleable(logic.Name) && logic.CostMP == 0 {
		costMP = 0
	} else if logic.CostMP > 0 {
		costMP = logic.CostMP
	}
	if mp < costMP || getSkillCooldownRemaining(cooldowns, logic.ClientID) > 0 {
		return false
	}
	if logic.TargetOwnPet && (ownPet == nil || ownPet.HP <= 0) {
		return false
	}
	return true
}

// battleAutoSkillState 自动战斗客户端指令与技能面板自动勾选项状态
type battleAutoSkillState struct {
	autoSkillCleared      bool
	preferPanelAutoSkill  bool
	hasAutoClientCmd      bool
	lastAutoClientAction  int32
	lastAutoClientSkillID int32
}

// recordClientSelection 记录客户端自动战斗选中的招式
func (st *battleAutoSkillState) recordClientSelection(cmd BattleCommand) {
	if st == nil {
		return
	}
	if st.hasAutoClientCmd && (cmd.Action != st.lastAutoClientAction || cmd.SkillID != st.lastAutoClientSkillID) {
		st.preferPanelAutoSkill = false
		if cmd.Action == battleActionSkill && cmd.SkillID > 0 {
			st.autoSkillCleared = false
		} else if (cmd.Action == battleActionNormal || cmd.Action == 0) && st.lastAutoClientAction == battleActionSkill {
			st.autoSkillCleared = true
		} else if cmd.Action == battleActionDefend {
			st.autoSkillCleared = false
		}
	} else if !st.hasAutoClientCmd && cmd.Action == battleActionSkill && cmd.SkillID > 0 {
		// 首次收到客户端自动设置窗口显式选定的技能时，不被战前或面板残余清空标记覆盖
		st.preferPanelAutoSkill = false
		st.autoSkillCleared = false
	}
	st.hasAutoClientCmd = true
	st.lastAutoClientAction = cmd.Action
	st.lastAutoClientSkillID = cmd.SkillID
}

// applyConfiguredSkill 将面板勾选的自动招式应用到战斗指令
func (st battleAutoSkillState) applyConfiguredSkill(s Session, cmd *BattleCommand, selfID, fallbackEnemyID int32) {
	if s == nil || cmd == nil {
		return
	}
	// 防御、护卫与使用道具属于明确指令，不能被自动攻击招式覆盖
	if cmd.Action != battleActionNormal && cmd.Action != 0 && cmd.Action != battleActionSkill {
		return
	}
	if !st.preferPanelAutoSkill && (cmd.Action != battleActionNormal && cmd.Action != 0 || st.autoSkillCleared) {
		if st.autoSkillCleared && cmd.Action == battleActionSkill {
			cmd.Action = battleActionNormal
			cmd.SkillID = 0
			cmd.SkillLevel = 0
		}
		return
	}
	if sk, logic := getConfiguredAutoBattleSkill(s); sk != nil {
		skillID := sk.SkillID
		if logic != nil && logic.ClientID > 0 {
			skillID = logic.ClientID
		}
		lvl := int32(sk.Level)
		if lvl <= 0 {
			lvl = 1
		}
		cmd.Action = battleActionSkill
		cmd.SkillID = skillID
		cmd.SkillLevel = lvl
		if logic != nil && !logic.ShouldFallbackToNormalAttack() && (logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf) {
			cmd.TargetID = selfID
			cmd.TargetPosition = 1
		} else if fallbackEnemyID > 0 {
			cmd.TargetID = fallbackEnemyID
			cmd.TargetPosition = 4
		}
		return
	}
	if st.autoSkillCleared && cmd.Action == battleActionSkill {
		cmd.Action = battleActionNormal
		cmd.SkillID = 0
		cmd.SkillLevel = 0
	}
	if fallbackEnemyID > 0 {
		cmd.TargetID = fallbackEnemyID
		cmd.TargetPosition = 4
	}
}

// battleDropEntry 描述战后横幅展示的单项道具掉落
type battleDropEntry struct {
	name  string
	count int32
}

// pveVictoryRewardResult 汇总单名参战者 PvE 胜利后的数值收益与道具掉落
type pveVictoryRewardResult struct {
	exp         int64
	silver      int64
	cultivation int32
	drops       []battleDropEntry
	itemSyncs   []player.ConsumableSlotSync
	fullNotices []string
}

func formatBattleDropBannerText(drops []battleDropEntry) string {
	if len(drops) == 0 {
		return ""
	}
	parts := make([]string, 0, len(drops))
	for _, d := range drops {
		if d.name == "" || d.count <= 0 {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s×%d", d.name, d.count))
	}
	if len(parts) == 0 {
		return ""
	}
	return "*4获得：" + strings.Join(parts, " ")
}

func (r pveVictoryRewardResult) hasBannerContent() bool {
	return r.exp > 0 || r.silver > 0 || r.cultivation > 0 || len(r.drops) > 0
}

func applyPvEVictoryRewards(
	p *player.Player,
	npcDef *npc.Definition,
	towerHook *fuben.BattleHook,
	sharedFireTier int8,
	hasSharedFireDrop bool,
	rollFirePerPlayer bool,
) pveVictoryRewardResult {
	var out pveVictoryRewardResult
	if p == nil {
		return out
	}
	if npcDef != nil && npcDef.Battle != nil {
		if npcDef.Battle.WinExp > 0 {
			p.AddExp(npcDef.Battle.WinExp)
			out.exp = npcDef.Battle.WinExp
		}
		if npcDef.Battle.WinSilver > 0 {
			p.AddSilver(npcDef.Battle.WinSilver)
			out.silver = npcDef.Battle.WinSilver
		}
		if npcDef.Battle.WinCultivation > 0 {
			p.AddCultivation(npcDef.Battle.WinCultivation)
			out.cultivation = npcDef.Battle.WinCultivation
		}
	}

	if rollFirePerPlayer {
		if res, ok := applyTrialFireEssenceDrop(p, npcDef); ok {
			if res.full {
				if res.notice != "" {
					out.fullNotices = append(out.fullNotices, res.notice)
				}
			} else {
				out.itemSyncs = append(out.itemSyncs, res.syncs...)
				if res.itemName != "" {
					out.drops = append(out.drops, battleDropEntry{name: res.itemName, count: 1})
				}
			}
		}
	} else if hasSharedFireDrop {
		if res, ok := grantTrialFireEssenceTier(p, sharedFireTier); ok {
			if res.full {
				if res.notice != "" {
					out.fullNotices = append(out.fullNotices, res.notice)
				}
			} else {
				out.itemSyncs = append(out.itemSyncs, res.syncs...)
				if res.itemName != "" {
					out.drops = append(out.drops, battleDropEntry{name: res.itemName, count: 1})
				}
			}
		}
	}

	if towerHook != nil && towerHook.FubenID == tower.FubenID {
		for _, drop := range tower.RollFloorDrops(towerHook.Floor, tower.MonsterKind(towerHook.Kind)) {
			if drop.TemplateID == 0 || drop.Count <= 0 {
				continue
			}
			syncs, err := p.AddBagStackWithBind(drop.TemplateID, drop.Name, drop.Count, false)
			if err != nil {
				out.fullNotices = append(out.fullNotices, fmt.Sprintf("随身背包已满，未能获得【%s】×%d，请及时清理。", drop.Name, drop.Count))
			} else {
				out.itemSyncs = append(out.itemSyncs, syncs...)
				out.drops = append(out.drops, battleDropEntry{name: drop.Name, count: drop.Count})
			}
		}
	} else if towerHook != nil && towerHook.RollDrops != nil {
		for _, drop := range towerHook.RollDrops() {
			if drop.TemplateID == 0 || drop.Count <= 0 {
				continue
			}
			syncs, err := p.AddBagStackWithBind(drop.TemplateID, drop.Name, drop.Count, drop.IsBind)
			if err != nil {
				out.fullNotices = append(out.fullNotices, fmt.Sprintf("随身背包已满，未能获得【%s】×%d，请及时清理。", drop.Name, drop.Count))
			} else {
				out.itemSyncs = append(out.itemSyncs, syncs...)
				out.drops = append(out.drops, battleDropEntry{name: drop.Name, count: drop.Count})
			}
		}
	}
	return out
}

// resolveEnemyAllyHeal 为敌方友军治疗技能挑选气血比例最低的存活友方并回血
func resolveEnemyAllyHeal(enemies []BattleEnemyCombatant, caster *BattleEnemyCombatant, logic *config.SkillLogic) (int32, []BattleEffect) {
	if caster == nil || logic == nil || len(enemies) == 0 {
		return 0, nil
	}
	indices := make([]int, 0, len(enemies))
	for i := range enemies {
		if enemies[i].HP > 0 && enemies[i].MaxHP > 0 {
			indices = append(indices, i)
		}
	}
	if len(indices) == 0 {
		return 0, nil
	}
	sort.Slice(indices, func(i, j int) bool {
		ei := enemies[indices[i]]
		ej := enemies[indices[j]]
		ri := float64(ei.HP) / float64(ei.MaxHP)
		rj := float64(ej.HP) / float64(ej.MaxHP)
		if ri != rj {
			return ri < rj
		}
		return ei.Position < ej.Position
	})

	maxTargets := logic.TargetCount
	if logic.TargetMode == config.SkillTargetAll {
		maxTargets = len(indices)
	} else if maxTargets <= 0 {
		maxTargets = 1
	}
	if maxTargets > len(indices) {
		maxTargets = len(indices)
	}

	casterStats := buildEnemyConfigBattleStats(*caster, true)
	spec := config.SkillHitSpec(logic.Formula, 1)
	var primaryTargetID int32
	effects := make([]BattleEffect, 0, maxTargets)
	for _, idx := range indices[:maxTargets] {
		target := &enemies[idx]
		if primaryTargetID == 0 {
			primaryTargetID = target.ID
		}
		targetStats := buildEnemyConfigBattleStats(*target, true)
		hit := config.ResolveDamageHit(casterStats, targetStats, spec)
		healAmt := hit.Amount
		if healAmt < 0 {
			healAmt = 0
		}
		room := target.MaxHP - target.HP
		if room < 0 {
			room = 0
		}
		actualHeal := healAmt
		if actualHeal > room {
			actualHeal = room
		}
		target.HP += actualHeal
		effects = append(effects, healingBattleEffect(target.ID, actualHeal))
	}
	return primaryTargetID, effects
}

func (e *Env) sendPvEVictoryRewardBanner(s Session, res pveVictoryRewardResult) {
	if s == nil || !res.hasBannerContent() {
		return
	}
	pkt := newBattleRewardPacket(
		clampBattleRewardInt32(res.exp),
		0,
		0,
		clampBattleRewardInt32(res.silver),
		res.cultivation,
		0,
		formatBattleDropBannerText(res.drops),
	)
	_ = s.SendPacket(pkt)
}

func (e *Env) sendPvEVictoryDropSyncs(s Session, res pveVictoryRewardResult) {
	if s == nil {
		return
	}
	for _, entry := range res.itemSyncs {
		if entry.Item != nil {
			s.SendItemSync(entry.Item, 0, entry.GridSlot)
		}
	}
	for _, notice := range res.fullNotices {
		if notice != "" {
			s.SendSystemNotice(notice)
			s.SendFloatingNotice(notice)
		}
	}
}

// sendPvEBattleOutcomeNotices 下发 PvE 战后经验银两同步与失利/撤退提示
func (e *Env) sendPvEBattleOutcomeNotices(s Session, outcome int8, enemyName string, npcDef *npc.Definition) {
	switch outcome {
	case BattleOutcomeVictory:
		s.SyncExperience()
		s.SyncWealth()
	case BattleOutcomeDefeat:
		s.SyncWealth()
		s.SendSystemNotice(fmt.Sprintf("战斗失利：不敌【%s】，已为你保住一缕元气。", enemyName))
	case BattleOutcomeFled:
		s.SyncWealth()
		s.SendSystemNotice(fmt.Sprintf("已脱离与【%s】的战斗。", enemyName))
	default:
		s.SyncWealth()
	}
}

// TrialFireEssenceDropRate 试炼战斗胜利后掉落火精的概率
const TrialFireEssenceDropRate = 0.50

var (
	trialFireEssenceRollMu sync.RWMutex
	trialFireEssenceRoll   = func() (float64, int) {
		return rand.Float64(), rand.Intn(100)
	}
)

// SetTrialFireEssenceRollForTest 替换试炼火精掉落随机源并返回恢复函数（测试用）
func SetTrialFireEssenceRollForTest(fn func() (dropRoll float64, tierRoll int)) func() {
	trialFireEssenceRollMu.Lock()
	prev := trialFireEssenceRoll
	if fn != nil {
		trialFireEssenceRoll = fn
	} else {
		trialFireEssenceRoll = func() (float64, int) {
			return rand.Float64(), rand.Intn(100)
		}
	}
	trialFireEssenceRollMu.Unlock()
	return func() {
		trialFireEssenceRollMu.Lock()
		trialFireEssenceRoll = prev
		trialFireEssenceRollMu.Unlock()
	}
}

func isTrialBattleNPC(npcDef *npc.Definition) bool {
	return npcDef != nil && npcDef.Battle != nil && strings.Contains(npcDef.Battle.BattleType, "试炼")
}

func rollTrialFireEssenceDrop() (int8, bool) {
	trialFireEssenceRollMu.RLock()
	fn := trialFireEssenceRoll
	trialFireEssenceRollMu.RUnlock()
	dropRoll, tierRoll := fn()
	if dropRoll >= TrialFireEssenceDropRate {
		return 0, false
	}
	switch {
	case tierRoll < 60:
		return 3, true
	case tierRoll < 90:
		return 4, true
	default:
		return 5, true
	}
}

type trialFireEssenceDropResult struct {
	syncs    []player.ConsumableSlotSync
	itemName string
	notice   string
	full     bool
}

func grantTrialFireEssenceTier(p *player.Player, tier int8) (trialFireEssenceDropResult, bool) {
	if p == nil {
		return trialFireEssenceDropResult{}, false
	}
	tpl, found := config.GetFireEssenceTemplateByTier(tier)
	if !found || tpl == nil {
		return trialFireEssenceDropResult{}, false
	}
	syncs, err := p.AddMaterialStack(tpl.TemplateID, tpl.Name, 1, false)
	if err != nil {
		return trialFireEssenceDropResult{
			itemName: tpl.Name,
			notice:   fmt.Sprintf("试炼掉落【%s】，但材料背包已满，请及时清理。", tpl.Name),
			full:     true,
		}, true
	}
	return trialFireEssenceDropResult{
		syncs:    syncs,
		itemName: tpl.Name,
		notice:   fmt.Sprintf("试炼掉落：获得【%s】x1（已存入材料背包）！", tpl.Name),
	}, true
}

func applyTrialFireEssenceDrop(p *player.Player, npcDef *npc.Definition) (trialFireEssenceDropResult, bool) {
	if p == nil || !isTrialBattleNPC(npcDef) {
		return trialFireEssenceDropResult{}, false
	}
	tier, ok := rollTrialFireEssenceDrop()
	if !ok {
		return trialFireEssenceDropResult{}, false
	}
	return grantTrialFireEssenceTier(p, tier)
}
