package battle

import (
	"math"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/skill"
)

func addOrRefreshBuffInSlice(list *[]ActiveBuff, buff ActiveBuff) {
	if list == nil {
		return
	}
	for i := range *list {
		if (*list)[i].Name == buff.Name {
			(*list)[i] = buff
			return
		}
	}
	*list = append(*list, buff)
}

func toggleBuffHasSource(bf ActiveBuff, sourceUnitID int32) bool {
	if len(bf.ToggleSources) > 0 {
		_, ok := bf.ToggleSources[sourceUnitID]
		return ok
	}
	return bf.SourceUnitID == sourceUnitID
}

func syncToggleBuffPrimarySource(bf *ActiveBuff) {
	if bf == nil || len(bf.ToggleSources) == 0 {
		return
	}
	var bestID int32
	var bestLvl int32
	first := true
	for uid, lvl := range bf.ToggleSources {
		if first || lvl > bestLvl || (lvl == bestLvl && uid < bestID) {
			bestID = uid
			bestLvl = lvl
			first = false
		}
	}
	bf.SourceUnitID = bestID
	bf.SkillLevel = bestLvl
}

// setToggleBuffWithOpts 按施法者维护常驻开关状态来源，仅在该状态最后一个来源移除时下发清除效果
func setToggleBuffWithOpts(unitID, sourceUnitID int32, buffs *[]ActiveBuff, newBuff *ActiveBuff, emitIfAlreadyPresent bool) []BattleEffect {
	if buffs == nil {
		return nil
	}
	var effects []BattleEffect
	kept := make([]ActiveBuff, 0, len(*buffs)+1)
	for _, bf := range *buffs {
		if bf.IsToggleBuff && toggleBuffHasSource(bf, sourceUnitID) && (newBuff == nil || bf.Name != newBuff.Name) {
			if len(bf.ToggleSources) > 0 {
				delete(bf.ToggleSources, sourceUnitID)
			}
			if len(bf.ToggleSources) == 0 {
				effects = append(effects, buffTickBattleEffect(unitID, bf))
				continue
			}
			syncToggleBuffPrimarySource(&bf)
		}
		kept = append(kept, bf)
	}
	*buffs = kept
	if newBuff != nil {
		for i := range *buffs {
			if (*buffs)[i].Name != newBuff.Name {
				continue
			}
			(*buffs)[i].IsToggleBuff = true
			if (*buffs)[i].ToggleSources == nil {
				(*buffs)[i].ToggleSources = make(map[int32]int32)
				if (*buffs)[i].SourceUnitID > 0 {
					(*buffs)[i].ToggleSources[(*buffs)[i].SourceUnitID] = (*buffs)[i].SkillLevel
				}
			}
			(*buffs)[i].ToggleSources[sourceUnitID] = newBuff.SkillLevel
			syncToggleBuffPrimarySource(&(*buffs)[i])
			if emitIfAlreadyPresent {
				effects = append(effects, buffBattleEffect(unitID, (*buffs)[i], (*buffs)[i].DisplayText))
			}
			return effects
		}
		ab := *newBuff
		ab.IsToggleBuff = true
		ab.SourceUnitID = sourceUnitID
		ab.ToggleSources = map[int32]int32{sourceUnitID: ab.SkillLevel}
		*buffs = append(*buffs, ab)
		effects = append(effects, buffBattleEffect(unitID, ab, ab.DisplayText))
	}
	return effects
}

// applyOrClearToggleBuffInSlice 仅替换或清除同一施法者挂载的常驻开关状态，并返回需要同步给客户端的效果列表
func applyOrClearToggleBuffInSlice(unitID, sourceUnitID int32, buffs *[]ActiveBuff, newBuff *ActiveBuff) []BattleEffect {
	return setToggleBuffWithOpts(unitID, sourceUnitID, buffs, newBuff, false)
}

// applyActiveToggleBuffInSlice 主动施放开关技能时替换或重挂常驻状态，并将新增效果标记为触发特效播放
func applyActiveToggleBuffInSlice(unitID, sourceUnitID int32, buffs *[]ActiveBuff, newBuff *ActiveBuff) []BattleEffect {
	effects := setToggleBuffWithOpts(unitID, sourceUnitID, buffs, newBuff, true)
	for i := range effects {
		if effects[i].Delta > 0 {
			effects[i].Trailing = 1
		}
	}
	return effects
}

func maxHPBattleEffect(targetID, delta int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectMaxHP,
		Delta:      delta,
		Text:       "",
		Trailing:   0,
	}
}

// applyOrClearToggleBuffWithMaxHP 切换或清除常驻开关状态，并同步最大生命上限变化而不额外回血
func applyOrClearToggleBuffWithMaxHP(unitID, sourceUnitID int32, hp *int32, baseMaxHP int32, buffs *[]ActiveBuff, newBuff *ActiveBuff, emitIfAlreadyPresent bool) []BattleEffect {
	if buffs == nil {
		return nil
	}
	oldMax := effectiveBattleMaxHP(baseMaxHP, *buffs)
	effects := setToggleBuffWithOpts(unitID, sourceUnitID, buffs, newBuff, emitIfAlreadyPresent)
	newMax := effectiveBattleMaxHP(baseMaxHP, *buffs)
	if delta := newMax - oldMax; delta != 0 {
		effects = append(effects, maxHPBattleEffect(unitID, delta))
		if delta < 0 && hp != nil && *hp > newMax {
			*hp = newMax
		}
	}
	return effects
}

// applyActiveToggleBuffWithMaxHP 主动施放常驻开关技能时同步最大生命上限变化并标记特效播放
func applyActiveToggleBuffWithMaxHP(unitID, sourceUnitID int32, hp *int32, baseMaxHP int32, buffs *[]ActiveBuff, newBuff *ActiveBuff) []BattleEffect {
	effects := applyOrClearToggleBuffWithMaxHP(unitID, sourceUnitID, hp, baseMaxHP, buffs, newBuff, true)
	for i := range effects {
		if effects[i].EffectType == battleEffectStatus && effects[i].Delta > 0 {
			effects[i].Trailing = 1
		}
	}
	return effects
}

// isToggleBattleSkill 判断技能是否为带常驻状态配置的门派开关技能
func isToggleBattleSkill(logic *config.SkillLogic, skillName string) bool {
	if logic == nil || logic.Buff == nil {
		return false
	}
	return skill.IsToggleable(skillName) || skill.IsToggleable(logic.Name)
}

type pendingToggleSync struct {
	session   Session
	skillName string
}

func syncActiveToggleSkillLocked(s Session, skillName string) {
	if s == nil {
		return
	}
	s.SetActiveToggleSkill(skillName)
	if s.Player() != nil && s.Player().Skills.Skills != nil {
		for _, sk := range s.Player().Skills.Skills {
			if sk != nil && skill.IsToggleable(sk.Name) {
				sk.AutoCast = (sk.Name == skillName)
			}
		}
	}
}

func flushPendingToggleSyncs(syncs []pendingToggleSync) {
	for _, item := range syncs {
		if item.session == nil || item.session.IsClosed() {
			continue
		}
		item.session.SessionLock()
		syncActiveToggleSkillLocked(item.session, item.skillName)
		item.session.SessionUnlock()
		item.session.SendCharacterSkillList()
	}
}

// isTeamWideToggleLogic 判断常驻开关技能是否作用于己方全体队友
func isTeamWideToggleLogic(logic *config.SkillLogic) bool {
	if logic == nil || logic.Scope != config.SkillScopeAlly {
		return false
	}
	return logic.TargetMode == config.SkillTargetAll || logic.TargetMode == config.SkillTargetMulti || logic.TargetCount > 1
}

// collectStartOfRoundManaRegenEffects 在回合开始前结算单位身上的持续回蓝状态
func collectStartOfRoundManaRegenEffects(unitID int32, hp int32, mp *int32, maxMP int32, buffs []ActiveBuff, equipEffects battleEquipEffects) []BattleEffect {
	if hp <= 0 || mp == nil || maxMP <= 0 || len(buffs) == 0 {
		return nil
	}
	healBonus := equipEffects.HealBonusRate()
	var effects []BattleEffect
	for _, bf := range buffs {
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		matchedEffect := false
		for _, eff := range bf.Effects {
			if eff.EffectKey != "回蓝" {
				continue
			}
			matchedEffect = true
			v := eff.Calc(bf.SkillLevel)
			mana := int32(math.Round(v))
			if eff.IsPercent {
				mana = int32(math.Round(float64(maxMP) * v))
			}
			if mana > 0 {
				mana = config.ApplyHealBonus(mana, 0, healBonus)
				if actual := applyBattleHealToHP(mp, maxMP, mana); actual > 0 {
					effects = append(effects, manaRestoreBattleEffect(unitID, actual))
				}
			}
		}
		if !matchedEffect && bf.BuffType == config.BuffTypeRegenMP && bf.Value > 0 {
			mana := config.ApplyHealBonus(bf.Value, 0, healBonus)
			if actual := applyBattleHealToHP(mp, maxMP, mana); actual > 0 {
				effects = append(effects, manaRestoreBattleEffect(unitID, actual))
			}
		}
	}
	return effects
}

func buildActiveBuffFromConfig(cfg *config.SkillBuffConfig, clientSkillID int32, skillName string, skillLevel int16) ActiveBuff {
	duration := cfg.Duration
	if cfg.IsPermanent || duration <= 0 {
		duration = 99
	}
	ab := ActiveBuff{
		SkillID:        clientSkillID,
		Name:           cfg.Name,
		BuffType:       cfg.BuffType,
		Element:        cfg.Element,
		TargetSkills:   cfg.TargetSkills,
		Rate:           cfg.Rate,
		Value:          cfg.Value,
		RemainingTurns: duration,
		SkipNextTick:   cfg.SkipFirstTick,
		IsPermanent:    cfg.IsPermanent,
		Undispellable:  cfg.Undispellable,
		DisplayText:    cfg.DisplayText,
		DisplayVisual:  cfg.DisplayVisual,
		SkillLevel:     int32(skillLevel),
		Stacks:         1,
		MaxStacks:      cfg.MaxStacks,
		Effects:        cfg.Effects,
	}
	if ab.Name == "" {
		ab.Name = skillName
	}
	if ab.DisplayText == "" {
		ab.DisplayText = skillName
	}
	return ab
}

func buildActiveBuffFromSkill(logic *config.SkillLogic, skillName string, skillLevel int16) ActiveBuff {
	return buildActiveBuffFromConfig(logic.Buff, logic.ClientID, skillName, skillLevel)
}

func appendSelfExtraBuffEffects(effects *[]BattleEffect, casterID int32, casterBuffs *[]ActiveBuff, logic *config.SkillLogic, skillName string, skillLevel int16) {
	if effects == nil || casterBuffs == nil || logic == nil || len(logic.ExtraBuffs) == 0 {
		return
	}
	for _, cfg := range logic.ExtraBuffs {
		if cfg == nil {
			continue
		}
		ab := buildActiveBuffFromConfig(cfg, logic.ClientID, skillName, skillLevel)
		if ab.BuffType == config.BuffTypeDefenseMod {
			ab.SkipNextTick = true
		}
		markSelfDebuffUndispellable(&ab)
		*effects = append(*effects, applyTimedBuffWithVisual(casterID, casterBuffs, ab, ab.DisplayText))
	}
}

func calcSkillDamageBonusFromBuffs(buffs []ActiveBuff, logic *config.SkillLogic) float64 {
	if logic == nil || len(buffs) == 0 {
		return 0
	}

	bonus := 0.0
	for _, bf := range buffs {
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		if len(bf.TargetSkills) > 0 {
			for _, ts := range bf.TargetSkills {
				if ts == logic.Name || strings.Contains(logic.Name, ts) {
					if bf.Rate != 0 {
						bonus += bf.Rate
					}
					break
				}
			}
		}

		for _, eff := range bf.Effects {
			if !eff.IsPercent {
				continue
			}
			switch eff.EffectKey {
			case "雷伤":
				if logic.Formula.EffectType == config.EffectTypeMagicalDamage && logic.Element == "雷" {
					bonus += eff.Calc(bf.SkillLevel)
				}
			case "法伤":
				if logic.Formula.EffectType == config.EffectTypeMagicalDamage {
					bonus += eff.Calc(bf.SkillLevel)
				}
			case "物伤":
				if logic.Formula.EffectType == config.EffectTypePhysicalDamage {
					bonus += eff.Calc(bf.SkillLevel)
				}
			}
		}

		if len(bf.Effects) == 0 && len(bf.TargetSkills) == 0 {
			switch bf.BuffType {
			case config.BuffTypeMagicalBonus:
				if logic.Formula.EffectType == config.EffectTypeMagicalDamage {
					bonus += bf.Rate
				}
			case config.BuffTypePhysicalBonus:
				if logic.Formula.EffectType == config.EffectTypePhysicalDamage {
					bonus += bf.Rate
				}
			case config.BuffTypeElementBonus:
				if bf.Element != "" && (bf.Element == logic.Element || strings.Contains(logic.Name, bf.Element)) {
					bonus += bf.Rate
				}
			}
		}
	}
	return bonus
}

// calcNormalAttackDamageBonusFromBuffs 计算生效状态对普通攻击的伤害百分比加成（物伤或法伤）
func calcNormalAttackDamageBonusFromBuffs(buffs []ActiveBuff, isMagical bool) float64 {
	if len(buffs) == 0 {
		return 0
	}
	bonus := 0.0
	for _, bf := range buffs {
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		for _, eff := range bf.Effects {
			if !eff.IsPercent {
				continue
			}
			if isMagical && eff.EffectKey == "法伤" {
				bonus += eff.Calc(bf.SkillLevel)
			} else if !isMagical && eff.EffectKey == "物伤" {
				bonus += eff.Calc(bf.SkillLevel)
			}
		}
	}
	return bonus
}

func applyBuffsToCombatStats(buffs []ActiveBuff, base config.BattleStats, isMagical bool) config.BattleStats {
	out := base
	var physAtkPct, magAtkPct, physDefPct, magDefPct float64

	for _, bf := range buffs {
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		for _, eff := range bf.Effects {
			v := eff.Calc(bf.SkillLevel)
			switch eff.EffectKey {
			case "物攻":
				if eff.IsPercent {
					physAtkPct += v
				} else {
					out.PhysicalAttack += int32(math.Round(v))
				}
			case "法攻":
				if eff.IsPercent {
					magAtkPct += v
				} else {
					out.MagicalAttack += int32(math.Round(v))
				}
			case "全攻":
				if eff.IsPercent {
					physAtkPct += v
					magAtkPct += v
				} else {
					delta := int32(math.Round(v))
					out.PhysicalAttack += delta
					out.MagicalAttack += delta
				}
			case "物防":
				if eff.IsPercent {
					physDefPct += v
				} else {
					out.PhysicalDefense += int32(math.Round(v))
				}
			case "法防":
				if eff.IsPercent {
					magDefPct += v
				} else {
					out.MagicalDefense += int32(math.Round(v))
				}
			case "全防":
				if eff.IsPercent {
					physDefPct += v
					magDefPct += v
				} else {
					delta := int32(math.Round(v))
					out.PhysicalDefense += delta
					out.MagicalDefense += delta
				}
			case "物暴":
				if !isMagical {
					out.CritRate += v
				}
			case "法暴":
				if isMagical {
					out.CritRate += v
				}
			case "暴击":
				out.CritRate += v
			case "暴伤":
				out.CritDamageBonus += v
			case "暴伤回避":
				out.CritDamageResist += v
			case "物暴伤回避":
				out.PhysCritDamageResist += v
			case "闪避":
				out.DodgeRate += v
			case "减伤":
				out.DefenseBonus += v
			case "法术减伤":
				out.MagicDefenseBonus += v
			case "增伤":
				out.DamageBonus += v
			}
		}

		if len(bf.Effects) == 0 {
			switch bf.BuffType {
			case config.BuffTypeDamageBonus:
				if len(bf.TargetSkills) == 0 {
					out.DamageBonus += bf.Rate
				}
			case config.BuffTypeDefenseBonus:
				out.DefenseBonus += bf.Rate
			case config.BuffTypeCritRateBonus:
				out.CritRate += bf.Rate
			case config.BuffTypePhysicalCritRate:
				if !isMagical {
					out.CritRate += bf.Rate
				}
			case config.BuffTypeMagicalCritRate:
				if isMagical {
					out.CritRate += bf.Rate
				}
			case config.BuffTypeCritDamageBonus:
				out.CritDamageBonus += bf.Rate
			}
		}
	}

	if physAtkPct != 0 {
		out.PhysicalAttack = int32(math.Round(float64(out.PhysicalAttack) * (1.0 + physAtkPct)))
	}
	if magAtkPct != 0 {
		out.MagicalAttack = int32(math.Round(float64(out.MagicalAttack) * (1.0 + magAtkPct)))
	}
	if physDefPct != 0 {
		out.PhysicalDefense = int32(math.Round(float64(out.PhysicalDefense) * (1.0 + physDefPct)))
	}
	if magDefPct != 0 {
		out.MagicalDefense = int32(math.Round(float64(out.MagicalDefense) * (1.0 + magDefPct)))
	}
	if out.PhysicalAttack < 0 {
		out.PhysicalAttack = 0
	}
	if out.MagicalAttack < 0 {
		out.MagicalAttack = 0
	}
	if out.PhysicalDefense < 0 {
		out.PhysicalDefense = 0
	}
	if out.MagicalDefense < 0 {
		out.MagicalDefense = 0
	}
	return out
}

func buffCode(buff ActiveBuff) int32 {
	if buff.IsToggleBuff {
		if buff.SkillID > 0 {
			return 1000 + buff.SkillID
		}
		var h uint32 = 2166136261
		for i := 0; i < len(buff.Name); i++ {
			h ^= uint32(buff.Name[i])
			h *= 16777619
		}
		return 2000 + int32(h&0x7fff)
	}
	if !buff.IsToggleBuff && (buff.BuffType == config.BuffTypeSpeedMod || buff.BuffType == config.BuffTypeDamageBonus || buff.BuffType == config.BuffTypeShadowStep) && !isNegativeBuff(buff) {
		return 150 + int32(buff.BuffType)
	}
	code := int32(100 + buff.BuffType)
	if code == 2 || code == 10 {
		code = 101
	}
	return code
}

func buffDisplay(buff ActiveBuff) int32 {
	if buff.DisplayVisual > 0 {
		return buff.DisplayVisual
	}
	switch buff.BuffType {
	case config.BuffTypeDotDamage:
		return config.DotMarkDisplayVisual
	case config.BuffTypeFreeze:
		return 47
	case config.BuffTypeSleep:
		return 43
	case config.BuffTypeCharm:
		return 44
	case config.BuffTypeCounter, config.BuffTypeAttackFollowUp, config.BuffTypeParryCounter:
		return 41
	case config.BuffTypeMagicDamageHeal:
		return 44
	case config.BuffTypeMaxHPWeaken, config.BuffTypeRest, config.BuffTypeSilence, config.BuffTypePhysSeal:
		return 20
	case config.BuffTypeStun:
		return 42
	case config.BuffTypeShadowStep:
		return 10
	case config.BuffTypeDefenseMod:
		if hasNegativeBuffEffect(buff) {
			return 20
		}
		return 10
	case config.BuffTypeSpeedMod:
		if isSpeedDebuff(buff) {
			return 20
		}
		return 10
	default:
		if buff.Rate < 0 {
			return 20
		}
		return 10
	}
}

type buffVisualKey struct {
	Display int32
	Code    int32
}

func activeBuffVisualKey(buff ActiveBuff) buffVisualKey {
	return buffVisualKey{
		Display: buffDisplay(buff),
		Code:    buffCode(buff),
	}
}

func hasActiveBuffVisualKey(buffs []ActiveBuff, key buffVisualKey) bool {
	for _, bf := range buffs {
		if (bf.RemainingTurns > 0 || bf.IsPermanent) && activeBuffVisualKey(bf) == key {
			return true
		}
	}
	return false
}

// applyTimedBuffWithVisual 施加或刷新限时状态，仅在目标尚无相同头顶图标时下发 EffectType=50 避免层数叠加
func applyTimedBuffWithVisual(targetID int32, targetBuffs *[]ActiveBuff, ab ActiveBuff, displayText string) BattleEffect {
	alreadyPresent := targetBuffs != nil && hasActiveBuffVisualKey(*targetBuffs, activeBuffVisualKey(ab))
	addOrRefreshBuffInSlice(targetBuffs, ab)
	if !alreadyPresent {
		return buffBattleEffect(targetID, ab, displayText)
	}
	if displayText == "" {
		displayText = ab.DisplayText
	}
	if displayText == "" {
		displayText = ab.Name
	}
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: 0,
		Delta:      0,
		Text:       displayText,
		Trailing:   1,
	}
}

// applyStackableDotBuffWithVisual 施加或叠加持续伤害状态，达到上限后仍刷新持续回合而不重复下发头顶图标
func applyStackableDotBuffWithVisual(targetID int32, targetBuffs *[]ActiveBuff, dotBuff ActiveBuff) BattleEffect {
	if dotBuff.Stacks <= 0 {
		dotBuff.Stacks = 1
	}
	if dotBuff.MaxStacks > 1 && targetBuffs != nil {
		for i := range *targetBuffs {
			bf := &(*targetBuffs)[i]
			if bf.Name != dotBuff.Name || (bf.RemainingTurns <= 0 && !bf.IsPermanent) {
				continue
			}
			curStacks := bf.Stacks
			if curStacks <= 0 {
				curStacks = 1
			}
			if curStacks < dotBuff.MaxStacks {
				curStacks++
			}
			bf.Stacks = curStacks
			bf.MaxStacks = dotBuff.MaxStacks
			bf.RemainingTurns = dotBuff.RemainingTurns
			bf.SkipNextTick = dotBuff.SkipNextTick
			if dotBuff.SkillLevel > bf.SkillLevel {
				bf.SkillLevel = dotBuff.SkillLevel
			}
			if dotBuff.DotDamageBonus > bf.DotDamageBonus {
				bf.DotDamageBonus = dotBuff.DotDamageBonus
			}
			return textBattleEffect(targetID, dotBuff.DisplayText)
		}
	}
	return applyTimedBuffWithVisual(targetID, targetBuffs, dotBuff, dotBuff.DisplayText)
}

// buildSkillDotBuff 根据技能持续掉血配置构造中毒或风蚀等 DOT 状态
func buildSkillDotBuff(logic *config.SkillLogic, skillLevel int32) (ActiveBuff, bool) {
	return buildSkillDotBuffWithBonus(logic, skillLevel, 0)
}

// buildSkillDotBuffWithBonus 根据技能持续掉血配置及攻方毒系掌控附加值构造 DOT 状态
func buildSkillDotBuffWithBonus(logic *config.SkillLogic, skillLevel int32, poisonDmgBonus int32) (ActiveBuff, bool) {
	if logic == nil || logic.Buff == nil || logic.Buff.BuffType != config.BuffTypeDotDamage || logic.Buff.Duration <= 0 {
		return ActiveBuff{}, false
	}
	if skillLevel < 1 {
		skillLevel = 1
	}
	displayVis := logic.Buff.DisplayVisual
	if displayVis <= 0 {
		displayVis = config.DotMarkDisplayVisual
	}
	return ActiveBuff{
		SkillID:        logic.ClientID,
		Name:           logic.Buff.Name,
		BuffType:       config.BuffTypeDotDamage,
		Rate:           logic.Buff.Rate,
		Value:          logic.Buff.Value,
		RemainingTurns: logic.Buff.Duration,
		SkipNextTick:   false,
		Undispellable:  logic.Buff.Undispellable,
		DisplayText:    logic.Buff.DisplayText,
		DisplayVisual:  displayVis,
		SkillLevel:     skillLevel,
		Stacks:         1,
		MaxStacks:      logic.Buff.MaxStacks,
		DotDamageBonus: poisonDmgBonus,
		Effects:        logic.Buff.Effects,
	}, true
}

// buildCasterMagicDotBuff 根据施法者法术攻击与指定元素伤害比例构建每回合均摊的持续掉血状态（如夺魂斩）
func buildCasterMagicDotBuff(
	casterSnap battleCombatantStats,
	casterBuffs []ActiveBuff,
	targetBase config.BattleStats,
	targetElementSnap *battleCombatantStats,
	logic *config.SkillLogic,
	skillLevel int16,
) (ActiveBuff, bool) {
	if logic == nil || logic.Buff == nil || logic.Buff.BuffType != config.BuffTypeDotDamage || logic.Buff.Duration <= 0 {
		return ActiveBuff{}, false
	}
	if skillLevel < 1 {
		skillLevel = 1
	}
	magCaster := buildConfigBattleStats(casterSnap, casterBuffs, true)
	applySkillElementBonusToCaster(&magCaster, casterSnap, logic.Buff.Element)
	targetStats := targetBase
	if targetElementSnap != nil {
		applySkillElementResistToTarget(&targetStats, *targetElementSnap, logic.Buff.Element)
	}
	fullHit := config.ResolveDamageHit(magCaster, targetStats, config.HitSpec{
		EffectType: config.EffectTypeMagicalDamage,
		AttackRate: 1.0,
		SkillLevel: int32(skillLevel),
		Variance:   0,
		CanCrit:    false,
	})
	rate := logic.Buff.Rate
	if rate <= 0 {
		rate = 0.50
	}
	perTurn := int32(math.Round(float64(fullHit.Amount) * rate / float64(logic.Buff.Duration)))
	if perTurn < 1 {
		perTurn = 1
	}
	displayVis := logic.Buff.DisplayVisual
	if displayVis <= 0 {
		displayVis = config.DotMarkDisplayVisual
	}
	return ActiveBuff{
		SkillID:        logic.ClientID,
		Name:           logic.Buff.Name,
		BuffType:       config.BuffTypeDotDamage,
		Value:          perTurn,
		RemainingTurns: logic.Buff.Duration,
		SkipNextTick:   false,
		Undispellable:  logic.Buff.Undispellable,
		DisplayText:    logic.Buff.DisplayText,
		DisplayVisual:  displayVis,
		SkillLevel:     int32(skillLevel),
		Stacks:         1,
		MaxStacks:      1,
		DotDamageBonus: casterSnap.PoisonDamageBonus,
	}, true
}

// applyFreezeBuffToTarget 按诅咒抗性判定冰冻命中，返回状态或抵抗飘字效果
func applyFreezeBuffToTarget(targetID int32, targetBuffs *[]ActiveBuff, curseResist int16, logic *config.SkillLogic, skillName string, skillLevel int16) BattleEffect {
	return applyFreezeBuffToTargetWithMastery(targetID, targetBuffs, 0, curseResist, 0, logic, skillName, skillLevel)
}

// applyFreezeBuffToTargetWithMastery 按冰冻率、诅咒掌控与坚韧掌控抵消判定冰冻命中
func applyFreezeBuffToTargetWithMastery(targetID int32, targetBuffs *[]ActiveBuff, casterSealHit, curseResist, targetSealResist int16, logic *config.SkillLogic, skillName string, skillLevel int16) BattleEffect {
	baseChance := resolveFreezeBaseChance(logic)
	if frozen, turns := rollFreezeByControlMastery(baseChance, casterSealHit, curseResist, targetSealResist); frozen {
		ab := resolveBuffFreezeEffect(logic, skillName, skillLevel, turns)
		return applyTimedBuffWithVisual(targetID, targetBuffs, ab, ab.DisplayText)
	}
	return textBattleEffect(targetID, "抵抗")
}

type buffTickOptions struct {
	UnitID             int32
	HP                 *int32
	MaxHP              int32
	MP                 *int32
	MaxMP              int32
	MinDotDamage       int32
	PoisonDamageReduce int32
	AllowTypedRegen    bool
	SkipEffectRegen    bool
	EquipEffects       battleEquipEffects
	GodBlessUsed       *bool
}

func hasBuffEffectKey(effects []config.BuffEffectStat, key string) bool {
	for _, eff := range effects {
		if eff.EffectKey == key {
			return true
		}
	}
	return false
}

// isStartOfRoundPeriodicTimedBuff 判断是否为在回合最开始结算并递减回合的限时周期状态
func isStartOfRoundPeriodicTimedBuff(bf ActiveBuff) bool {
	return !bf.IsPermanent && (bf.BuffType == config.BuffTypeDotDamage || bf.BuffType == config.BuffTypeRegenHP)
}

// tickBuffsStartOfRound 在回合最开始结算持续回血、持续伤害及对应限时周期状态的衰减与过期清理
func tickBuffsStartOfRound(buffs *[]ActiveBuff, opts buffTickOptions) []BattleEffect {
	if buffs == nil || len(*buffs) == 0 {
		return nil
	}
	healBonus := opts.EquipEffects.HealBonusRate()
	var tickEffects []BattleEffect
	var expiredVisuals []ActiveBuff
	dotKilled := false
	kept := make([]ActiveBuff, 0, len(*buffs))
	for i := range *buffs {
		bf := (*buffs)[i]
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		if !bf.IsPermanent && bf.SkipNextTick && isStartOfRoundPeriodicTimedBuff(bf) {
			bf.SkipNextTick = false
			kept = append(kept, bf)
			continue
		}
		matchedEffectRegen := false
		if !opts.SkipEffectRegen && opts.HP != nil && *opts.HP > 0 {
			effMaxHP := effectiveBattleMaxHP(opts.MaxHP, *buffs)
			for _, eff := range bf.Effects {
				if eff.EffectKey != "回血" {
					continue
				}
				matchedEffectRegen = true
				v := eff.Calc(bf.SkillLevel)
				heal := int32(math.Round(v))
				if eff.IsPercent && effMaxHP > 0 {
					heal = int32(math.Round(float64(effMaxHP) * v))
				}
				if heal > 0 {
					heal = config.ApplyHealBonus(heal, 0, healBonus)
					if actual := applyBattleHealToHP(opts.HP, effMaxHP, heal); actual > 0 {
						tickEffects = append(tickEffects, healingBattleEffect(opts.UnitID, actual))
					}
				}
			}
		}
		if !matchedEffectRegen && !bf.IsPermanent && opts.AllowTypedRegen && opts.HP != nil && *opts.HP > 0 && bf.BuffType == config.BuffTypeRegenHP {
			if bf.Value > 0 {
				effMaxHP := effectiveBattleMaxHP(opts.MaxHP, *buffs)
				heal := config.ApplyHealBonus(bf.Value, 0, healBonus)
				if actual := applyBattleHealToHP(opts.HP, effMaxHP, heal); actual > 0 {
					tickEffects = append(tickEffects, healingBattleEffect(opts.UnitID, actual))
				}
			}
		}
		if opts.HP != nil && *opts.HP > 0 && (bf.BuffType == config.BuffTypeDotDamage || hasBuffEffectKey(bf.Effects, "持续伤害")) {
			var dmg int32
			for _, eff := range bf.Effects {
				if eff.EffectKey != "持续伤害" {
					continue
				}
				v := eff.Calc(bf.SkillLevel)
				if eff.IsPercent {
					dmg = int32(math.Round(float64(*opts.HP) * v))
				} else {
					dmg = int32(math.Round(v))
				}
				if dmg < 1 && v > 0 {
					dmg = 1
				}
				break
			}
			if dmg <= 0 {
				if bf.Rate > 0 {
					dmg = int32(math.Round(float64(*opts.HP) * bf.Rate))
					if dmg < 1 {
						dmg = 1
					}
				} else {
					dmg = bf.Value
				}
			}
			if dmg <= 0 {
				dmg = opts.MinDotDamage
			}
			if bf.Stacks > 1 && dmg > 0 {
				dmg *= int32(bf.Stacks)
			}
			if dmg > 0 && (bf.DotDamageBonus > 0 || opts.PoisonDamageReduce > 0) {
				dmg += bf.DotDamageBonus - opts.PoisonDamageReduce
				if dmg < 1 {
					dmg = 1
				}
			}
			if dmg > 0 {
				prevHP := *opts.HP
				if opts.GodBlessUsed != nil || opts.EquipEffects.HasNiZhuan || opts.EquipEffects.HasShenYou {
					tickEffects = append(tickEffects, applyBattleDamageToPlayer(dmg, playerDamageOptions{
						TargetID:     opts.UnitID,
						HP:           opts.HP,
						MaxHP:        opts.MaxHP,
						EquipEffects: opts.EquipEffects,
						GodBlessUsed: opts.GodBlessUsed,
						ApplyLowHP:   true,
						GrantHitSP:   false,
					})...)
				} else {
					tickEffects = append(tickEffects, applyBattleDamageToHP(opts.UnitID, opts.HP, dmg))
				}
				if prevHP > 0 && *opts.HP <= 0 {
					dotKilled = true
				}
			}
		}

		if isStartOfRoundPeriodicTimedBuff(bf) {
			bf.RemainingTurns--
			if shouldEmitBuffTick(bf) {
				expiredVisuals = append(expiredVisuals, bf)
			}
			if bf.RemainingTurns > 0 {
				kept = append(kept, bf)
			}
			continue
		}
		kept = append(kept, bf)
	}
	*buffs = kept
	if dotKilled {
		tickEffects = append(tickEffects, clearExpiredVisuals(opts.UnitID, expiredVisuals, *buffs)...)
		tickEffects = append(tickEffects, clearNonPermanentBuffsExcluding(opts.UnitID, buffs, expiredVisuals)...)
		return tickEffects
	}
	tickEffects = append(tickEffects, clearExpiredVisuals(opts.UnitID, expiredVisuals, kept)...)
	return tickEffects
}

// tickBuffsEndOfRound 回合末处理非周期限时状态的衰减、虚弱恢复与过期清理
func tickBuffsEndOfRound(buffs *[]ActiveBuff, opts buffTickOptions) []BattleEffect {
	if buffs == nil || len(*buffs) == 0 {
		return nil
	}
	var tickEffects []BattleEffect
	var expiredWeakHeal int32
	var expiredVisuals []ActiveBuff
	kept := make([]ActiveBuff, 0, len(*buffs))
	for i := range *buffs {
		bf := (*buffs)[i]
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		if bf.IsPermanent || isStartOfRoundPeriodicTimedBuff(bf) || bf.BuffType == config.BuffTypeShadowStep {
			kept = append(kept, bf)
			continue
		}
		if bf.SkipNextTick {
			bf.SkipNextTick = false
			kept = append(kept, bf)
			continue
		}

		bf.RemainingTurns--
		if bf.BuffType == config.BuffTypeMaxHPWeaken && bf.RemainingTurns <= 0 {
			expiredWeakHeal += bf.Value
			expiredVisuals = append(expiredVisuals, bf)
			continue
		}
		if shouldEmitBuffTick(bf) {
			expiredVisuals = append(expiredVisuals, bf)
		}
		if bf.RemainingTurns > 0 {
			kept = append(kept, bf)
		}
	}
	*buffs = kept
	tickEffects = append(tickEffects, clearExpiredVisuals(opts.UnitID, expiredVisuals, kept)...)
	if expiredWeakHeal > 0 && opts.HP != nil && *opts.HP > 0 {
		if actual := applyBattleHealToHP(opts.HP, effectiveBattleMaxHP(opts.MaxHP, kept), expiredWeakHeal); actual > 0 {
			tickEffects = append(tickEffects, healingBattleEffect(opts.UnitID, actual))
		}
	}
	return tickEffects
}
