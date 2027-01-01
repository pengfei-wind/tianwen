package battle

import (
	"math"
	"math/rand"
	"sync"

	"tw_wind/config"
	"tw_wind/lib/player"
)

var (
	battleRandFloatMu sync.RWMutex
	battleRandFloat   = rand.Float64
)

// SetBattleRandFloatForTest 替换战斗随机源并返回恢复函数（测试用）
func SetBattleRandFloatForTest(fn func() float64) func() {
	battleRandFloatMu.Lock()
	prev := battleRandFloat
	if fn != nil {
		battleRandFloat = fn
	} else {
		battleRandFloat = rand.Float64
	}
	battleRandFloatMu.Unlock()
	restoreConfig := config.SetSkillRandFloatForTest(fn)
	return func() {
		battleRandFloatMu.Lock()
		battleRandFloat = prev
		battleRandFloatMu.Unlock()
		restoreConfig()
	}
}

func rollBattleRandFloat() float64 {
	battleRandFloatMu.RLock()
	fn := battleRandFloat
	battleRandFloatMu.RUnlock()
	if fn == nil {
		return rand.Float64()
	}
	return fn()
}

func resolveCurseResist(val int16) int16 {
	if val <= 0 {
		return player.DefaultCurseResist
	}
	return val
}

func isFrozenBuffs(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeFreeze && bf.RemainingTurns > 0 {
			return true
		}
	}
	return false
}

func isSleepingBuffs(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeSleep && bf.RemainingTurns > 0 {
			return true
		}
	}
	return false
}

func isRestingBuffs(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeRest && bf.RemainingTurns > 0 {
			return true
		}
	}
	return false
}

func isStunnedBuffs(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeStun && bf.RemainingTurns > 0 {
			return true
		}
	}
	return false
}

func isSilencedBuffs(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeSilence && bf.RemainingTurns > 0 {
			return true
		}
	}
	return false
}

func isPhysSealedBuffs(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypePhysSeal && bf.RemainingTurns > 0 {
			return true
		}
	}
	return false
}

// isSkillSealedByBuffs 检查技能是否被封法或封物状态阻止施放（忽略封印与祭宝特技不受限制）
func isSkillSealedByBuffs(buffs []ActiveBuff, logic *config.SkillLogic) (bool, string) {
	if logic == nil || logic.ShouldFallbackToNormalAttack() || logic.IgnoreSeal || isSpecialStuntSkill(logic) {
		return false, ""
	}
	if isSilencedBuffs(buffs) {
		return true, "当前处于封法状态，无法使用法术，改用普通攻击。"
	}
	if isPhysSealedBuffs(buffs) && logic.Formula.EffectType == config.EffectTypePhysicalDamage {
		return true, "当前处于物理封印状态，无法使用物理技能，改用普通攻击。"
	}
	return false, ""
}

func hasShadowStepBuff(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeShadowStep && (bf.RemainingTurns > 0 || bf.IsPermanent) {
			return true
		}
	}
	return false
}

func isIncapacitatedBuffs(buffs []ActiveBuff) bool {
	return isFrozenBuffs(buffs) || isSleepingBuffs(buffs) || isRestingBuffs(buffs) || isStunnedBuffs(buffs)
}

func incapacitatedActionName(buffs []ActiveBuff) string {
	if isFrozenBuffs(buffs) {
		return "冰冻"
	}
	if isSleepingBuffs(buffs) {
		return "昏睡"
	}
	if isStunnedBuffs(buffs) {
		return "昏迷"
	}
	if isRestingBuffs(buffs) {
		return "休息"
	}
	return "无法行动"
}

// applyShadowStepBuff 按残影诀配置与指定等级挂载或刷新残影诀状态
func applyShadowStepBuff(unitID int32, buffs *[]ActiveBuff, skillLevel int16) BattleEffect {
	if skillLevel < 1 {
		skillLevel = 1
	}
	logic := config.GetSkillLogic("残影诀")
	var ab ActiveBuff
	if logic != nil && logic.Buff != nil {
		ab = buildActiveBuffFromSkill(logic, "残影诀", skillLevel)
	} else {
		ab = ActiveBuff{
			Name:           "残影诀状态",
			RemainingTurns: 99,
			DisplayText:    "影",
			SkillLevel:     int32(skillLevel),
		}
	}
	ab.BuffType = config.BuffTypeShadowStep
	ab.IsPermanent = false
	ab.Undispellable = true
	ab.SkipNextTick = false
	ab.DisplayVisual = 10
	if ab.DisplayText == "" {
		ab.DisplayText = "影"
	}
	return applyTimedBuffWithVisual(unitID, buffs, ab, ab.DisplayText)
}

// consumeShadowStepBuff 移除残影诀状态并在无同图标残留时返回清除表现效果
func consumeShadowStepBuff(unitID int32, buffs *[]ActiveBuff) (BattleEffect, bool) {
	if buffs == nil || len(*buffs) == 0 {
		return BattleEffect{}, false
	}
	var removed []ActiveBuff
	kept := make([]ActiveBuff, 0, len(*buffs))
	for _, bf := range *buffs {
		if bf.BuffType == config.BuffTypeShadowStep {
			removed = append(removed, bf)
			continue
		}
		kept = append(kept, bf)
	}
	if len(removed) == 0 {
		return BattleEffect{}, false
	}
	*buffs = kept
	if clears := clearExpiredVisuals(unitID, removed, kept); len(clears) > 0 {
		return clears[0], true
	}
	return BattleEffect{}, false
}

// applyStartOfBattleShadowHeart 在开战时为已学会残影心法的存活角色自动挂载 1 级残影诀
func applyStartOfBattleShadowHeart(unitID int32, hp int32, p *player.Player, buffs *[]ActiveBuff) []BattleEffect {
	if hp <= 0 || p == nil || buffs == nil || p.Skills.Skills == nil {
		return nil
	}
	learned := false
	for _, sk := range p.Skills.Skills {
		if sk != nil && sk.Name == "残影心法" && sk.Level > 0 {
			learned = true
			break
		}
	}
	if !learned {
		return nil
	}
	eff := applyShadowStepBuff(unitID, buffs, 1)
	eff.Trailing = 0
	return []BattleEffect{eff}
}

// applyPostHitStunAndSilence 在暗影突袭等技能命中存活目标后施加昏迷与封法状态
func applyPostHitStunAndSilence(logic *config.SkillLogic, targetID int32, targetHP int32, targetBuffs *[]ActiveBuff, targetAlreadyActed bool) []BattleEffect {
	if logic == nil || targetHP <= 0 || targetBuffs == nil {
		return nil
	}
	var effects []BattleEffect
	if logic.PostHitStunTurns > 0 {
		ab := ActiveBuff{
			SkillID:        logic.ClientID,
			Name:           logic.Name + "昏迷",
			BuffType:       config.BuffTypeStun,
			RemainingTurns: logic.PostHitStunTurns,
			SkipNextTick:   targetAlreadyActed,
			DisplayText:    "昏迷",
			DisplayVisual:  42,
			SkillLevel:     1,
		}
		effects = append(effects, applyTimedBuffWithVisual(targetID, targetBuffs, ab, ab.DisplayText))
	}
	if logic.PostHitSilenceTurns > 0 {
		ab := ActiveBuff{
			SkillID:        logic.ClientID,
			Name:           logic.Name + "封法",
			BuffType:       config.BuffTypeSilence,
			RemainingTurns: logic.PostHitSilenceTurns,
			SkipNextTick:   targetAlreadyActed,
			DisplayText:    "封法",
			DisplayVisual:  20,
			SkillLevel:     1,
		}
		effects = append(effects, applyTimedBuffWithVisual(targetID, targetBuffs, ab, ab.DisplayText))
	}
	return effects
}

// resolveControlHitChance 计算考虑施法者诅咒掌控与目标坚韧掌控抵消后的最终控制命中率
func resolveControlHitChance(baseChance float64, casterSealHit, targetCurseResist, targetSealResist int16) float64 {
	resist := resolveCurseResist(targetCurseResist)
	effective := baseChance + float64(int32(casterSealHit)-int32(targetSealResist)-int32(resist))/10000.0
	if effective < 0.05 {
		return 0.05
	}
	if effective > 0.95 {
		return 0.95
	}
	return effective
}

// applyPostHitPhysSeal 在天雷斩等技能命中存活目标后按几率与诅咒抗性施加物理技能封印
func applyPostHitPhysSeal(logic *config.SkillLogic, skillLevel int16, targetID int32, targetHP int32, targetCurseResist int16, targetBuffs *[]ActiveBuff, targetAlreadyActed bool) []BattleEffect {
	return applyPostHitPhysSealWithMastery(logic, skillLevel, targetID, targetHP, 0, targetCurseResist, 0, targetBuffs, targetAlreadyActed)
}

// applyPostHitPhysSealWithMastery 在天雷斩等技能命中存活目标后结合诅咒掌控与坚韧掌控施加物理技能封印
func applyPostHitPhysSealWithMastery(logic *config.SkillLogic, skillLevel int16, targetID int32, targetHP int32, casterSealHit, targetCurseResist, targetSealResist int16, targetBuffs *[]ActiveBuff, targetAlreadyActed bool) []BattleEffect {
	if logic == nil || logic.PostHitPhysSealTurns <= 0 || targetHP <= 0 || targetBuffs == nil {
		return nil
	}
	lvl := int32(skillLevel)
	if lvl < 1 {
		lvl = 1
	}
	baseChance := logic.PostHitPhysSealBaseChance + logic.PostHitPhysSealChanceGrowth*float64(lvl-1)
	if !rollSleepByControlMastery(baseChance, casterSealHit, targetCurseResist, targetSealResist) {
		return []BattleEffect{textBattleEffect(targetID, "抵抗")}
	}
	ab := ActiveBuff{
		SkillID:        logic.ClientID,
		Name:           logic.Name + "封物",
		BuffType:       config.BuffTypePhysSeal,
		RemainingTurns: logic.PostHitPhysSealTurns,
		SkipNextTick:   targetAlreadyActed,
		DisplayText:    "封物",
		DisplayVisual:  20,
		SkillLevel:     lvl,
	}
	return []BattleEffect{applyTimedBuffWithVisual(targetID, targetBuffs, ab, ab.DisplayText)}
}

func resolveSleepBaseChance(logic *config.SkillLogic, skillLevel int16) float64 {
	if skillLevel < 1 {
		skillLevel = 1
	}
	if logic != nil && logic.Buff != nil {
		for _, eff := range logic.Buff.Effects {
			if eff.EffectKey == "昏睡率" {
				if v := eff.Calc(int32(skillLevel)); v > 0 {
					return v
				}
			}
		}
		if logic.Buff.Rate > 0 {
			return logic.Buff.Rate
		}
	}
	return 0.60
}

func rollSleepByControlMastery(baseChance float64, casterSealHit, targetCurseResist, targetSealResist int16) bool {
	if baseChance <= 0 {
		baseChance = 0.60
	}
	return battleRandFloat() < resolveControlHitChance(baseChance, casterSealHit, targetCurseResist, targetSealResist)
}

func rollSleepByCurseResist(baseChance float64, targetCurseResist int16) bool {
	return rollSleepByControlMastery(baseChance, 0, targetCurseResist, 0)
}

// applySleepBuffToTarget 按昏睡率与诅咒抗性判定昏睡命中，返回状态或抵抗飘字效果
func applySleepBuffToTarget(targetID int32, targetBuffs *[]ActiveBuff, curseResist int16, logic *config.SkillLogic, skillName string, skillLevel int16) BattleEffect {
	return applySleepBuffToTargetWithMastery(targetID, targetBuffs, 0, curseResist, 0, logic, skillName, skillLevel)
}

// applySleepBuffToTargetWithMastery 按昏睡率、诅咒掌控与坚韧掌控抵消判定昏睡命中
func applySleepBuffToTargetWithMastery(targetID int32, targetBuffs *[]ActiveBuff, casterSealHit, curseResist, targetSealResist int16, logic *config.SkillLogic, skillName string, skillLevel int16) BattleEffect {
	baseChance := resolveSleepBaseChance(logic, skillLevel)
	if rollSleepByControlMastery(baseChance, casterSealHit, curseResist, targetSealResist) {
		ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
		ab.BuffType = config.BuffTypeSleep
		ab.IsPermanent = false
		if ab.RemainingTurns <= 0 {
			ab.RemainingTurns = 2
		}
		if ab.DisplayVisual <= 0 {
			ab.DisplayVisual = 43
		}
		if ab.DisplayText == "" {
			ab.DisplayText = "昏睡"
		}
		ab.SkipNextTick = false
		return applyTimedBuffWithVisual(targetID, targetBuffs, ab, ab.DisplayText)
	}
	return textBattleEffect(targetID, "抵抗")
}

// wakeSleepingBuffs 受到直接气血伤害后清除昏睡状态并同步移除头顶表现
func wakeSleepingBuffs(targetID int32, buffs *[]ActiveBuff) []BattleEffect {
	if buffs == nil || len(*buffs) == 0 {
		return nil
	}
	var removed []ActiveBuff
	kept := make([]ActiveBuff, 0, len(*buffs))
	for _, bf := range *buffs {
		if bf.BuffType == config.BuffTypeSleep && bf.RemainingTurns > 0 {
			removed = append(removed, bf)
			continue
		}
		kept = append(kept, bf)
	}
	if len(removed) == 0 {
		return nil
	}
	*buffs = kept
	return clearExpiredVisuals(targetID, removed, kept)
}

func isCharmedActionActive(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeCharm && bf.RemainingTurns > 0 {
			return true
		}
	}
	return false
}

func resolveCharmBaseChance(logic *config.SkillLogic, skillLevel int16) float64 {
	if skillLevel < 1 {
		skillLevel = 1
	}
	if logic != nil && logic.Buff != nil {
		for _, eff := range logic.Buff.Effects {
			if eff.EffectKey == "魅惑率" {
				if v := eff.Calc(int32(skillLevel)); v > 0 {
					return v
				}
			}
		}
		if logic.Buff.Rate > 0 {
			return logic.Buff.Rate
		}
	}
	return 0.60
}

func rollCharmByControlMastery(baseChance float64, casterSealHit, targetCurseResist, targetSealResist int16) bool {
	if baseChance <= 0 {
		baseChance = 0.60
	}
	return battleRandFloat() < resolveControlHitChance(baseChance, casterSealHit, targetCurseResist, targetSealResist)
}

func rollCharmByCurseResist(baseChance float64, targetCurseResist int16) bool {
	return rollCharmByControlMastery(baseChance, 0, targetCurseResist, 0)
}

// applyCharmBuffToTarget 按魅惑率与诅咒抗性判定魅惑命中，返回状态或抵抗飘字效果
func applyCharmBuffToTarget(targetID int32, targetBuffs *[]ActiveBuff, curseResist int16, logic *config.SkillLogic, skillName string, skillLevel int16) BattleEffect {
	return applyCharmBuffToTargetWithMastery(targetID, targetBuffs, 0, curseResist, 0, logic, skillName, skillLevel)
}

// applyCharmBuffToTargetWithMastery 按魅惑率、诅咒掌控与坚韧掌控抵消判定魅惑命中
func applyCharmBuffToTargetWithMastery(targetID int32, targetBuffs *[]ActiveBuff, casterSealHit, curseResist, targetSealResist int16, logic *config.SkillLogic, skillName string, skillLevel int16) BattleEffect {
	baseChance := resolveCharmBaseChance(logic, skillLevel)
	if rollCharmByControlMastery(baseChance, casterSealHit, curseResist, targetSealResist) {
		ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
		ab.BuffType = config.BuffTypeCharm
		ab.IsPermanent = false
		if ab.RemainingTurns <= 0 {
			ab.RemainingTurns = 3
		}
		if ab.DisplayVisual <= 0 {
			ab.DisplayVisual = 44
		}
		if ab.DisplayText == "" {
			ab.DisplayText = "魅惑"
		}
		ab.SkipNextTick = true
		return applyTimedBuffWithVisual(targetID, targetBuffs, ab, ab.DisplayText)
	}
	return textBattleEffect(targetID, "抵抗")
}

func resolveFreezeBaseChance(logic *config.SkillLogic) float64 {
	if logic != nil && logic.Buff != nil {
		for _, eff := range logic.Buff.Effects {
			if eff.EffectKey == "冰冻率" {
				if v := eff.Calc(1); v > 0 {
					return v
				}
			}
		}
		if logic.Buff.Rate > 0 {
			return logic.Buff.Rate
		}
	}
	return 0.80
}

// rollFreezeByControlMastery 按基础冰冻率、诅咒掌控与坚韧掌控抵消判定冰冻命中与持续回合数
func rollFreezeByControlMastery(baseChance float64, casterSealHit, targetCurseResist, targetSealResist int16) (frozen bool, turns int) {
	if baseChance <= 0 {
		baseChance = 0.80
	}
	if battleRandFloat() >= resolveControlHitChance(baseChance, casterSealHit, targetCurseResist, targetSealResist) {
		return false, 0
	}

	r := battleRandFloat()
	switch {
	case r < 0.50:
		return true, 3
	case r < 0.80:
		return true, 2
	default:
		return true, 1
	}
}

// rollFreezeByCurseResist 按基础冰冻率与诅咒抗性判定冰冻命中与持续回合数
func rollFreezeByCurseResist(baseChance float64, targetCurseResist int16) (frozen bool, turns int) {
	return rollFreezeByControlMastery(baseChance, 0, targetCurseResist, 0)
}

func resolveCounterParamsFromEffects(effects []config.BuffEffectStat, lvl int32, name string, customVisual int32) (rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	if lvl < 1 {
		lvl = 1
	}
	hasRate, hasAtkRate, hasFlat := false, false, false
	for _, eff := range effects {
		switch eff.EffectKey {
		case "反击率":
			rate = eff.Calc(lvl)
			hasRate = true
		case "反击系数":
			atkRate = eff.Calc(lvl)
			hasAtkRate = true
		case "反击提成":
			flatBonus = int32(math.Round(eff.Calc(lvl)))
			hasFlat = true
		}
	}
	if !hasRate {
		rate = 0.10 + 0.01*float64(lvl)
	}
	if rate > 0.30 {
		rate = 0.30
	}
	if !hasAtkRate {
		atkRate = 0.30
	}
	if !hasFlat {
		flatBonus = 40 + 15*int32(lvl-1)
	}
	if name == "" {
		name = "神龙摆尾"
	}
	return rate, atkRate, flatBonus, name, int16(lvl), customVisual
}

func resolveCounterSpec(buffs []ActiveBuff) (ok bool, rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	for _, bf := range buffs {
		if bf.BuffType != config.BuffTypeCounter {
			continue
		}
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		name := "神龙摆尾"
		var customVis int32
		if bf.SkillID > 0 {
			if logic := config.GetSkillLogicByID(bf.SkillID); logic != nil {
				name = logic.Name
				customVis = logic.Visuals.TargetEffect
			}
		} else if logic := config.GetSkillLogic(name); logic != nil {
			customVis = logic.Visuals.TargetEffect
		}
		rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveCounterParamsFromEffects(bf.Effects, bf.SkillLevel, name, customVis)
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	return false, 0, 0, 0, "", 0, 0
}

// resolveEffectiveCounterSpec 优先读取身上的反击状态，未挂时查找已学被动反击技能（如神龙摆尾）
func resolveEffectiveCounterSpec(p *player.Player, skills map[int32]*player.LearnedSkill, buffs []ActiveBuff) (ok bool, rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	if ok, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveCounterSpec(buffs); ok {
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	if skills == nil && p != nil {
		skills = p.Skills.Skills
	}
	for _, sk := range skills {
		if sk == nil || sk.Level <= 0 {
			continue
		}
		logic := config.GetSkillLogic(sk.Name)
		if logic == nil && sk.SkillID > 0 {
			logic = config.GetSkillLogicByID(sk.SkillID)
		}
		if logic == nil || !logic.IsPassive || logic.Buff == nil || logic.Buff.BuffType != config.BuffTypeCounter {
			continue
		}
		name := logic.Name
		if name == "" {
			name = sk.Name
		}
		rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveCounterParamsFromEffects(logic.Buff.Effects, int32(sk.Level), name, logic.Visuals.TargetEffect)
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	return false, 0, 0, 0, "", 0, 0
}

// resolveCounterAttackVisuals 返回反击动作编码与特效，未单独配置时复用普攻
type parryCounterSpec struct {
	Rate         float64
	AtkRate      float64
	FlatBonus    int32
	Element      string
	SkillName    string
	SkillLevel   int16
	TargetEffect int32
}

func resolveParryCounterParams(effects []config.BuffEffectStat, lvl int32, name, elem string, customVisual int32) parryCounterSpec {
	if lvl < 1 {
		lvl = 1
	}
	var rate, atkRate float64
	var flatBonus int32
	hasRate, hasAtkRate, hasFlat := false, false, false
	for _, eff := range effects {
		switch eff.EffectKey {
		case "招架率":
			rate = eff.Calc(lvl)
			hasRate = true
		case "招架系数", "反击系数":
			atkRate = eff.Calc(lvl)
			hasAtkRate = true
		case "招架提成", "反击提成":
			flatBonus = int32(math.Round(eff.Calc(lvl)))
			hasFlat = true
		}
	}
	if !hasRate {
		rate = 0.036 * float64(lvl)
	}
	if rate < 0 {
		rate = 0
	} else if rate > 1 {
		rate = 1
	}
	if !hasAtkRate {
		atkRate = 0.30
	}
	if !hasFlat {
		flatBonus = 30 * lvl
	}
	if name == "" {
		name = "心剑回锋"
	}
	if elem == "" {
		elem = "雷"
	}
	targetEffect := customVisual
	if targetEffect <= 0 {
		targetEffect = config.VisualSoulSword
	}
	return parryCounterSpec{
		Rate:         rate,
		AtkRate:      atkRate,
		FlatBonus:    flatBonus,
		Element:      elem,
		SkillName:    name,
		SkillLevel:   int16(lvl),
		TargetEffect: targetEffect,
	}
}

// resolveEffectiveParryCounterSpec 优先读取激活中的招架反击状态，其次查找已学被动招架技能（如心剑回锋）
func resolveEffectiveParryCounterSpec(p *player.Player, skills map[int32]*player.LearnedSkill, buffs []ActiveBuff) (parryCounterSpec, bool) {
	for _, bf := range buffs {
		if bf.BuffType != config.BuffTypeParryCounter {
			continue
		}
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		name := "心剑回锋"
		elem := bf.Element
		var customVis int32
		if bf.SkillID > 0 {
			if logic := config.GetSkillLogicByID(bf.SkillID); logic != nil {
				name = logic.Name
				if elem == "" {
					elem = logic.Element
				}
				customVis = logic.Visuals.TargetEffect
			}
		} else if logic := config.GetSkillLogic(name); logic != nil {
			if elem == "" {
				elem = logic.Element
			}
			customVis = logic.Visuals.TargetEffect
		}
		return resolveParryCounterParams(bf.Effects, bf.SkillLevel, name, elem, customVis), true
	}
	if skills == nil && p != nil {
		skills = p.Skills.Skills
	}
	for _, sk := range skills {
		if sk == nil || sk.Level <= 0 {
			continue
		}
		logic := config.GetSkillLogic(sk.Name)
		if logic == nil && sk.SkillID > 0 {
			logic = config.GetSkillLogicByID(sk.SkillID)
		}
		if logic == nil || !logic.IsPassive || logic.Buff == nil || logic.Buff.BuffType != config.BuffTypeParryCounter {
			continue
		}
		name := logic.Name
		if name == "" {
			name = sk.Name
		}
		return resolveParryCounterParams(logic.Buff.Effects, int32(sk.Level), name, logic.Element, logic.Visuals.TargetEffect), true
	}
	return parryCounterSpec{}, false
}

// pvpParryRateMultiplier 玩家对战时招架触发概率倍率，降低 50%
const pvpParryRateMultiplier = 0.5

// tryRollParryWithMultiplier 按指定倍率判定存活且未受控单位是否触发招架免伤与法术还击
func tryRollParryWithMultiplier(p *player.Player, skills map[int32]*player.LearnedSkill, buffs []ActiveBuff, hp int32, rateMultiplier float64) (parryCounterSpec, bool) {
	if hp <= 0 || isIncapacitatedBuffs(buffs) || rateMultiplier <= 0 {
		return parryCounterSpec{}, false
	}
	spec, ok := resolveEffectiveParryCounterSpec(p, skills, buffs)
	if !ok || spec.Rate <= 0 {
		return parryCounterSpec{}, false
	}
	rate := spec.Rate * rateMultiplier
	if rate <= 0 {
		return parryCounterSpec{}, false
	}
	if rate > 1 {
		rate = 1
	}
	if battleRandFloat() < rate {
		return spec, true
	}
	return parryCounterSpec{}, false
}

// isParryableSkill 判断技能伤害类型是否为可被心剑回锋招架的物理伤害
func isParryableSkill(logic *config.SkillLogic) bool {
	return logic != nil && logic.Formula.EffectType == config.EffectTypePhysicalDamage
}

// tryRollParry 在单位存活且未受控时判定 PvE 物理攻击招架免伤与法术还击
func tryRollParry(p *player.Player, skills map[int32]*player.LearnedSkill, buffs []ActiveBuff, hp int32) (parryCounterSpec, bool) {
	return tryRollParryWithMultiplier(p, skills, buffs, hp, 1.0)
}

// tryRollSparParry 在玩家对战中按 50% 衰减倍率判定物理攻击招架免伤与法术还击
func tryRollSparParry(p *player.Player, skills map[int32]*player.LearnedSkill, buffs []ActiveBuff, hp int32) (parryCounterSpec, bool) {
	return tryRollParryWithMultiplier(p, skills, buffs, hp, pvpParryRateMultiplier)
}

// tryRollSkillParry 仅在技能造成物理伤害时判定 PvE 招架免伤与法术还击
func tryRollSkillParry(logic *config.SkillLogic, p *player.Player, skills map[int32]*player.LearnedSkill, buffs []ActiveBuff, hp int32) (parryCounterSpec, bool) {
	if !isParryableSkill(logic) {
		return parryCounterSpec{}, false
	}
	return tryRollParry(p, skills, buffs, hp)
}

// tryRollSparSkillParry 仅在技能造成物理伤害时判定玩家对战招架免伤与法术还击
func tryRollSparSkillParry(logic *config.SkillLogic, p *player.Player, skills map[int32]*player.LearnedSkill, buffs []ActiveBuff, hp int32) (parryCounterSpec, bool) {
	if !isParryableSkill(logic) {
		return parryCounterSpec{}, false
	}
	return tryRollSparParry(p, skills, buffs, hp)
}

func resolveCounterAttackVisuals(p *player.Player, customTargetEffect int32) (actionType, attackerEffect, targetEffect int32) {
	var sectCode, weaponClass int8
	if p != nil {
		sectCode = p.SectCode
		weaponClass, _, _ = player.ResolvePlayerWeaponAppearance(p)
	}
	actionType, attackerEffect, targetEffect = resolveNormalAttackVisuals(sectCode, weaponClass)
	if customTargetEffect > 0 {
		targetEffect = customTargetEffect
	}
	return actionType, attackerEffect, targetEffect
}

func resolveFollowUpParams(effects []config.BuffEffectStat, lvl int32, name string, customVisual int32) (rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	if lvl < 1 {
		lvl = 1
	}
	hasRate, hasAtkRate, hasFlat := false, false, false
	for _, eff := range effects {
		switch eff.EffectKey {
		case "追击率":
			rate = eff.Calc(lvl)
			hasRate = true
		case "追击系数":
			atkRate = eff.Calc(lvl)
			hasAtkRate = true
		case "追击提成":
			flatBonus = int32(math.Round(eff.Calc(lvl)))
			hasFlat = true
		}
	}
	if !hasRate {
		rate = 0.10 + 0.01*float64(lvl)
	}
	if rate < 0 {
		rate = 0
	} else if rate > 0.30 {
		rate = 0.30
	}
	if !hasAtkRate {
		atkRate = 0.30
	}
	if !hasFlat {
		flatBonus = 40 + 15*int32(lvl-1)
	}
	if name == "" {
		name = "回马枪"
	}
	targetEffect = customVisual
	if targetEffect <= 0 {
		if ref := config.GetSkillLogic("威震四方"); ref != nil && ref.Visuals.TargetEffect > 0 {
			targetEffect = ref.Visuals.TargetEffect
		}
	}
	if targetEffect <= 0 {
		targetEffect = config.VisualWeizhen
	}
	return rate, atkRate, flatBonus, name, int16(lvl), targetEffect
}

func resolveAttackFollowUpSpec(buffs []ActiveBuff) (ok bool, rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	for _, bf := range buffs {
		if bf.BuffType != config.BuffTypeAttackFollowUp {
			continue
		}
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		name := "回马枪"
		var customVis int32
		if bf.SkillID > 0 {
			if logic := config.GetSkillLogicByID(bf.SkillID); logic != nil {
				name = logic.Name
				customVis = logic.Visuals.TargetEffect
			}
		} else if logic := config.GetSkillLogic(name); logic != nil {
			customVis = logic.Visuals.TargetEffect
		}
		rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveFollowUpParams(bf.Effects, bf.SkillLevel, name, customVis)
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	return false, 0, 0, 0, "", 0, 0
}

// resolveEffectiveAttackFollowUpSpec 优先读取身上的追击状态，未挂时查找已学被动追击技能（如回马枪）
func resolveEffectiveAttackFollowUpSpec(p *player.Player, skills map[int32]*player.LearnedSkill, buffs []ActiveBuff) (ok bool, rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	if ok, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveAttackFollowUpSpec(buffs); ok {
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	if skills == nil && p != nil {
		skills = p.Skills.Skills
	}
	for _, sk := range skills {
		if sk == nil || sk.Level <= 0 {
			continue
		}
		logic := config.GetSkillLogic(sk.Name)
		if logic == nil && sk.SkillID > 0 {
			logic = config.GetSkillLogicByID(sk.SkillID)
		}
		if logic == nil || !logic.IsPassive || logic.Buff == nil || logic.Buff.BuffType != config.BuffTypeAttackFollowUp {
			continue
		}
		name := logic.Name
		if name == "" {
			name = sk.Name
		}
		rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveFollowUpParams(logic.Buff.Effects, int32(sk.Level), name, logic.Visuals.TargetEffect)
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	return false, 0, 0, 0, "", 0, 0
}

func isGroupFollowUpSkill(logic *config.SkillLogic) bool {
	if logic == nil {
		return false
	}
	switch logic.TargetMode {
	case config.SkillTargetMulti, config.SkillTargetAll, config.SkillTargetRandom:
		return true
	}
	return false
}

// sampleFollowUpIndices 在 1~min(hitCount, eligibleCount) 范围内随机抽取不重复的追击目标索引
func sampleFollowUpIndices(hitCount, eligibleCount int) []int {
	if hitCount <= 0 || eligibleCount <= 0 {
		return nil
	}
	maxPick := hitCount
	if eligibleCount < maxPick {
		maxPick = eligibleCount
	}
	pickCount := 1
	if maxPick > 1 {
		r := int(battleRandFloat() * float64(maxPick))
		if r < 0 {
			r = 0
		} else if r >= maxPick {
			r = maxPick - 1
		}
		pickCount = r + 1
	}
	indices := make([]int, eligibleCount)
	for i := range indices {
		indices[i] = i
	}
	if pickCount < eligibleCount {
		for i := 0; i < pickCount; i++ {
			j := i + int(battleRandFloat()*float64(eligibleCount-i))
			if j < i {
				j = i
			} else if j >= eligibleCount {
				j = eligibleCount - 1
			}
			indices[i], indices[j] = indices[j], indices[i]
		}
	}
	return indices[:pickCount]
}

func resolveMagicDamageHealParams(effects []config.BuffEffectStat, lvl int32, name string, customVisual int32) (rate float64, healAmount int32, skillName string, targetEffect int32) {
	if lvl < 1 {
		lvl = 1
	}
	hasRate, hasHeal := false, false
	for _, eff := range effects {
		switch eff.EffectKey {
		case "法伤回血率":
			rate = eff.Calc(lvl)
			hasRate = true
		case "法伤回血":
			healAmount = int32(math.Round(eff.Calc(lvl)))
			hasHeal = true
		}
	}
	if !hasRate {
		rate = 0.30
	}
	if rate < 0 {
		rate = 0
	} else if rate > 1 {
		rate = 1
	}
	if !hasHeal {
		healAmount = 100 * lvl
	}
	if name == "" {
		name = "倒转乾坤"
	}
	targetEffect = customVisual
	if targetEffect <= 0 {
		targetEffect = config.VisualTaiji
	}
	return rate, healAmount, name, targetEffect
}

// resolveEffectiveMagicDamageHealSpec 优先读取身上的受法伤回血状态，未挂时查找已学被动技能（如倒转乾坤）
func resolveEffectiveMagicDamageHealSpec(p *player.Player, skills map[int32]*player.LearnedSkill, buffs []ActiveBuff) (ok bool, rate float64, healAmount int32, skillName string, targetEffect int32) {
	for _, bf := range buffs {
		if bf.BuffType != config.BuffTypeMagicDamageHeal {
			continue
		}
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		name := "倒转乾坤"
		var customVis int32
		if bf.SkillID > 0 {
			if logic := config.GetSkillLogicByID(bf.SkillID); logic != nil {
				name = logic.Name
				customVis = logic.Visuals.TargetEffect
			}
		} else if logic := config.GetSkillLogic(name); logic != nil {
			customVis = logic.Visuals.TargetEffect
		}
		rate, healAmount, skillName, targetEffect = resolveMagicDamageHealParams(bf.Effects, bf.SkillLevel, name, customVis)
		if rate > 0 && healAmount > 0 {
			return true, rate, healAmount, skillName, targetEffect
		}
	}
	if skills == nil && p != nil {
		skills = p.Skills.Skills
	}
	for _, sk := range skills {
		if sk == nil || sk.Level <= 0 {
			continue
		}
		logic := config.GetSkillLogic(sk.Name)
		if logic == nil && sk.SkillID > 0 {
			logic = config.GetSkillLogicByID(sk.SkillID)
		}
		if logic == nil || !logic.IsPassive || logic.Buff == nil || logic.Buff.BuffType != config.BuffTypeMagicDamageHeal {
			continue
		}
		name := logic.Name
		if name == "" {
			name = sk.Name
		}
		rate, healAmount, skillName, targetEffect = resolveMagicDamageHealParams(logic.Buff.Effects, int32(sk.Level), name, logic.Visuals.TargetEffect)
		if rate > 0 && healAmount > 0 {
			return true, rate, healAmount, skillName, targetEffect
		}
	}
	return false, 0, 0, "", 0
}

// tryTriggerMagicDamageHeal 判定并结算受到法术伤害时的被动回血，倒地或未回血时不触发
func tryTriggerMagicDamageHeal(p *player.Player, skills map[int32]*player.LearnedSkill, buffs []ActiveBuff, hp *int32, maxHP int32) (actualHeal int32, skillName string, targetEffect int32, triggered bool) {
	if hp == nil || *hp <= 0 {
		return 0, "", 0, false
	}
	ok, rate, healAmount, name, vis := resolveEffectiveMagicDamageHealSpec(p, skills, buffs)
	if !ok || battleRandFloat() >= rate {
		return 0, "", 0, false
	}
	actual := applyBattleHealToHP(hp, effectiveBattleMaxHP(maxHP, buffs), healAmount)
	if actual <= 0 {
		return 0, "", 0, false
	}
	return actual, name, vis, true
}
