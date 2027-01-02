package config

import "sort"

// SkillActionPlan 一次技能施放生成的动作指令与多目标命中结果
type SkillActionPlan struct {
	SkillID        int32 // 客户端技能 ID
	SkillName      string
	Scope          SkillScope
	ActionType     int32 // 施法动作类型（冲刺或原地施法）
	AttackerEffect int32 // 施法者特效编号
	TargetEffect   int32 // 受击目标特效编号
	CostMP         int32
	Hits           []SkillHitResult
}

// CalculateSingleHit 计算技能对单个目标的伤害或恢复结果
func (s *SkillLogic) CalculateSingleHit(caster, target BattleStats, skillLevel int32) SkillHitResult {
	if s == nil {
		return SkillHitResult{
			TargetID: target.ID,
			RemainHP: target.HP,
			RemainMP: target.MP,
		}
	}
	return ResolveDamageHit(caster, target, SkillHitSpec(s.Formula, skillLevel))
}

// ClientAttackerEffect 返回下发客户端的施法者动作码，冲刺技能个位保持为 2
func (s *SkillLogic) ClientAttackerEffect() int32 {
	if s == nil {
		return 0
	}
	eff := s.Visuals.AttackerEffect
	if s.Visuals.ActionType == SkillMotionDash && eff%10 != 2 {
		return eff/10*10 + 2
	}
	return eff
}

// EffectiveCostMP 返回技能在指定等级下的实际法力消耗
func (s *SkillLogic) EffectiveCostMP(skillLevel int32) int32 {
	if s == nil {
		return 0
	}
	if skillLevel < 1 {
		skillLevel = 1
	}
	cost := s.CostMP + s.CostMPPerLevel*(skillLevel-1)
	if cost < 0 {
		return 0
	}
	return cost
}

// Execute 筛选目标并生成技能结算计划
func (s *SkillLogic) Execute(caster BattleStats, skillLevel int32, primaryTargetID int32, candidates []BattleStats) SkillActionPlan {
	actionType := s.Visuals.ActionType
	if actionType == 0 {
		actionType = SkillMotionCast
	}

	plan := SkillActionPlan{
		SkillID:        s.ClientID,
		SkillName:      s.Name,
		Scope:          s.Scope,
		ActionType:     actionType,
		AttackerEffect: s.ClientAttackerEffect(),
		TargetEffect:   s.Visuals.TargetEffect,
		CostMP:         s.EffectiveCostMP(skillLevel),
	}

	if s.Scope == SkillScopeSelf {
		hit := s.CalculateSingleHit(caster, caster, skillLevel)
		plan.Hits = []SkillHitResult{hit}
		return plan
	}

	pool := make([]BattleStats, 0, len(candidates))
	for _, c := range candidates {
		if s.IsRevive || c.HP > 0 {
			pool = append(pool, c)
		}
	}
	if len(pool) == 0 {
		return plan
	}

	maxTargets := s.TargetCount
	if s.TargetCountFunc != nil {
		maxTargets = s.TargetCountFunc(skillLevel)
	}
	if s.TargetMode == SkillTargetSingle || maxTargets <= 0 {
		maxTargets = 1
	}
	if s.TargetMode == SkillTargetAll || maxTargets > len(pool) {
		maxTargets = len(pool)
	}

	selected := make([]BattleStats, 0, maxTargets)
	if s.TargetSameRow {
		primaryIdx := 0
		for i, c := range pool {
			if c.ID == primaryTargetID {
				primaryIdx = i
				break
			}
		}
		primary := pool[primaryIdx]
		primaryBack := primary.Position <= 5
		selected = append(selected, primary)
		for i, c := range pool {
			if i == primaryIdx {
				continue
			}
			isBack := c.Position <= 5
			if isBack == primaryBack {
				selected = append(selected, c)
			}
		}
	} else if s.SelectLowestHPPercent {
		sort.SliceStable(pool, func(i, j int) bool {
			ai, aj := pool[i], pool[j]
			maxI, maxJ := int64(ai.MaxHP), int64(aj.MaxHP)
			hpI, hpJ := int64(ai.HP), int64(aj.HP)
			if maxI <= 0 {
				hpI, maxI = 1, 1
			}
			if maxJ <= 0 {
				hpJ, maxJ = 1, 1
			}
			lhs := hpI * maxJ
			rhs := hpJ * maxI
			if lhs != rhs {
				return lhs < rhs
			}
			return ai.ID == primaryTargetID && aj.ID != primaryTargetID
		})
		selected = append(selected, pool[:maxTargets]...)
	} else {
		primaryIdx := -1
		for i, c := range pool {
			if c.ID == primaryTargetID {
				primaryIdx = i
				break
			}
		}

		if primaryIdx >= 0 {
			selected = append(selected, pool[primaryIdx])
		}

		for i, c := range pool {
			if len(selected) >= maxTargets {
				break
			}
			if i == primaryIdx {
				continue
			}
			selected = append(selected, c)
		}
	}

	plan.Hits = make([]SkillHitResult, 0, len(selected))
	for _, target := range selected {
		hit := s.CalculateSingleHit(caster, target, skillLevel)
		plan.Hits = append(plan.Hits, hit)
	}

	return plan
}

const (
	FabaoSkillIDGuiMing  int32 = 910001 // 秘祝·归命
	FabaoSkillIDGuiXin   int32 = 910002 // 秘祝·归心
	FabaoSkillSlotStride int32 = 10
	FabaoMaxEquipSlots   int   = 3
)

// FabaoSkillIDForOccurrence 按同名祭宝特技在已佩戴法宝中的序号返回独立战斗技能编号
func FabaoSkillIDForOccurrence(baseID int32, occ int) int32 {
	if occ <= 0 {
		return baseID
	}
	return baseID + int32(occ)*FabaoSkillSlotStride
}

// BaseFabaoSkillID 解析祭宝特技编号对应的基础编号与同技能槽位序号
func BaseFabaoSkillID(skillID int32) (baseID int32, occ int, ok bool) {
	bases := [2]int32{FabaoSkillIDGuiMing, FabaoSkillIDGuiXin}
	for _, base := range bases {
		for i := 0; i < FabaoMaxEquipSlots; i++ {
			if skillID == FabaoSkillIDForOccurrence(base, i) {
				return base, i, true
			}
		}
	}
	return 0, 0, false
}

// registerFabaoBattleSkills 注册法宝祭宝主动特技战斗逻辑
func registerFabaoBattleSkills() {
	guiMing := &SkillLogic{
		ClientID:              FabaoSkillIDGuiMing,
		Sect:                  "法宝",
		Name:                  "秘祝·归命",
		Scope:                 SkillScopeAlly,
		TargetMode:            SkillTargetAll,
		TargetCount:           10,
		CostMP:                0,
		CooldownTurns:         0,
		AutoCastWithoutTarget: true,
		IsDispel:              true,
		DispelMode:            DispelModeAll,
		Formula: SkillFormula{
			EffectType:      EffectTypeHealHP,
			TargetMaxHPRate: 0.20,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHealCross,
		},
	}
	RegisterSkillLogic(guiMing)
	for occ := 1; occ < FabaoMaxEquipSlots; occ++ {
		clone := *guiMing
		clone.ClientID = FabaoSkillIDForOccurrence(guiMing.ClientID, occ)
		RegisterSkillLogicByIDOnly(&clone)
	}

	guiXin := &SkillLogic{
		ClientID:    FabaoSkillIDGuiXin,
		Sect:        "法宝",
		Name:        "秘祝·归心",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetSingle,
		TargetCount: 1,
		CostMP:      0,
		IsDispel:    true,
		DispelMode:  DispelModeAll,
		Formula: SkillFormula{
			EffectType:      EffectTypeHealHP,
			TargetMaxHPRate: 0.40,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHealCross,
		},
	}
	RegisterSkillLogic(guiXin)
	for occ := 1; occ < FabaoMaxEquipSlots; occ++ {
		clone := *guiXin
		clone.ClientID = FabaoSkillIDForOccurrence(guiXin.ClientID, occ)
		RegisterSkillLogicByIDOnly(&clone)
	}
}

// skillElementByName 门派五行法术元素归属映射
var skillElementByName = map[string]string{
	"天霜落":  "水",
	"玄晶斩":  "水",
	"苍云之刃": "风",
	"风卷残云": "风",
	"烈风舞":  "风",
	"三昧真火": "火",
	"天火燎原": "火",
	"火海刀山": "火",
	"火神护体": "火",
	"离火攻心": "火",
	"雷霆万钧": "雷",
	"九天神雷": "雷",
	"唤雷咒":  "雷",
	"雷神护体": "雷",
	"天雷斩":  "雷",
	"心剑回锋": "雷",
	"裂地咒":  "土",
	"飞沙走石": "土",
}

// skillSpecialTraits 集中声明表格列无法直接表达的特殊战斗机制钩子（数值均由 skills.csv 驱动）
var skillSpecialTraits = map[string]func(logic *SkillLogic, r SkillConfigRow){
	"剑气通天": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.ConsumeAllSP = true
		logic.Formula.TargetMaxHPRate = 0.20
		logic.Formula.TargetMaxHPRateGrowth = 0.20
		logic.Formula.Variance = 0
		logic.Formula.CanCrit = false
		if logic.Buff != nil {
			logic.Buff.TargetSelf = false
			logic.Buff.BuffType = BuffTypeRegenHP
			logic.Buff.Duration = 5
			logic.Buff.IsPermanent = false
		}
	},
	"剑气纵横": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.ConsumeAllSP = true
	},
	"五雷轰法": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.ConsumeAllSP = true
		if logic.Buff != nil {
			logic.Buff.SkipFirstTick = true
			logic.Buff.Duration = 4
			logic.Buff.TargetSelf = false
		}
	},
	"静心咒": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.IsDispel = true
		logic.DispelMode = DispelModeAll
	},
	"天雷斩": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.PostHitPhysSealTurns = 2
		logic.PostHitPhysSealBaseChance = 0.565
		logic.PostHitPhysSealChanceGrowth = 0.015
	},
	"夺魂斩": func(logic *SkillLogic, r SkillConfigRow) {
		hitRate := r.AttackRate
		if hitRate <= 0 {
			hitRate = 0.80
		}
		logic.HitRates = []float64{hitRate, hitRate}
		logic.BreakGuardAfterFirstHit = true
		logic.IgnoreSeal = true
		if logic.Buff != nil {
			logic.Buff.BuffType = BuffTypeDotDamage
			logic.Buff.Element = "雷"
			logic.Buff.Rate = 0.50
			logic.Buff.Duration = 3
			logic.Buff.MaxStacks = 1
			logic.Buff.DotUsesCasterMagicDamage = true
		}
	},
	"冰心诀": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.SelectLowestHPPercent = true
	},
	"轮回决": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.IsRevive = true
	},
	"乾坤妙法": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.ConsumeAllSP = true
	},
	"明镜止水": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.ConsumeAllSP = true
	},
	"如沐春风": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.IsDispel = true
		logic.DispelMode = DispelModeCategorizedOneEach
	},
	"自在逍遥": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.IsDispel = true
		logic.DispelMode = DispelModeSealOnly
	},
	"甘泽心法": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.IsDispel = true
		logic.DispelMode = DispelModeAll
	},
	"双龙之箭": func(logic *SkillLogic, r SkillConfigRow) {
		if len(logic.HitRates) == 0 {
			firstRate := r.AttackRate
			if firstRate <= 0 {
				firstRate = 0.60
			}
			secondRate := r.SecondAttackRate
			if secondRate <= 0 {
				secondRate = 0.45
			}
			secondBase := r.BaseAmount
			if r.HasSecondBaseAmount {
				secondBase = r.SecondBaseAmount
			}
			secondScale := r.LevelScaling
			if r.HasSecondLevelScaling {
				secondScale = r.SecondLevelScaling
			}
			firstEff := logic.Visuals.TargetEffect
			secondEff := firstEff
			if r.SecondTargetEffect > 0 {
				secondEff = NormalizeBattleEffectID(r.SecondTargetEffect)
			}
			logic.HitRates = []float64{firstRate, secondRate}
			logic.HitBaseAmounts = []int32{r.BaseAmount, secondBase}
			logic.HitLevelScalings = []int32{r.LevelScaling, secondScale}
			logic.HitEffects = []int32{firstEff, secondEff}
			logic.BreakGuardAfterFirstHit = true
		}
		logic.PostCastSelfDebuff = &SkillBuffConfig{
			TargetSelf:    true,
			Name:          "双龙疲惫",
			BuffType:      BuffTypeDamageBonus,
			TargetSkills:  []string{logic.Name},
			Rate:          -0.20,
			Duration:      3,
			DisplayText:   "*2弱*3",
			DisplayVisual: 20,
			Undispellable: true,
		}
	},
	"万岳朝宗": func(logic *SkillLogic, r SkillConfigRow) {
		hitRate := r.AttackRate
		if hitRate <= 0 {
			hitRate = 0.55
		}
		logic.HitRates = []float64{hitRate, hitRate, hitRate}
		logic.ContinuousMeleeCombo = true
		logic.RestAfterCastTurns = 1
	},
	"横扫千军": func(logic *SkillLogic, r SkillConfigRow) {
		hitRate := r.AttackRate
		if hitRate <= 0 {
			hitRate = 0.60
		}
		logic.HitRates = []float64{hitRate, hitRate, hitRate, hitRate}
		logic.ContinuousMeleeCombo = true
		logic.CostMaxHPRate = 0.30
		logic.MinHPRate = 0.50
		logic.RestAfterCastTurns = 1
	},
	"海纳百川": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.Formula.TargetMaxHPRate = 1.0
		logic.Formula.Variance = 0
		logic.Formula.CanCrit = false
		logic.ConsumeAllSP = false
		if logic.Buff != nil {
			logic.Buff.Undispellable = true
		}
		logic.ExtraBuffs = []*SkillBuffConfig{
			{
				TargetSelf:    true,
				Name:          "海纳百川回春",
				BuffType:      BuffTypeRegenHP,
				Duration:      3,
				DisplayText:   "回春",
				DisplayVisual: 10,
				Effects: []BuffEffectStat{
					{EffectKey: "回血", BaseValue: 0.25, IsPercent: true},
				},
			},
		}
	},
	"无懈可击": func(logic *SkillLogic, _ SkillConfigRow) {
		if logic.Buff != nil {
			logic.Buff.SkipFirstTick = true
		}
	},
	"天霜落": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.PostHitMaxHPWeaken = &SkillBuffConfig{
			Name:          "天霜虚弱",
			BuffType:      BuffTypeMaxHPWeaken,
			Rate:          0.10,
			Duration:      3,
			DisplayText:   "*2弱*3",
			DisplayVisual: 20,
		}
	},
	"玄晶斩": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.DispelPositiveRate = 0.30
	},
	"毒牙斩": func(logic *SkillLogic, _ SkillConfigRow) {
		if logic.Buff != nil {
			logic.Buff.MaxStacks = 3
		}
	},
	"残影诀": func(logic *SkillLogic, _ SkillConfigRow) {
		if logic.Buff != nil {
			logic.Buff.BuffType = BuffTypeShadowStep
			logic.Buff.IsPermanent = false
			logic.Buff.Undispellable = true
			logic.Buff.Duration = 99
			logic.Buff.DisplayVisual = 10
		}
	},
	"无影催命": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.RequiresShadowStep = true
	},
	"疾影索魂": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.TargetSameRow = true
		logic.RequiresShadowStep = true
		logic.RestAfterCastTurns = 1
	},
	"血影狂刀": func(logic *SkillLogic, r SkillConfigRow) {
		hitRate := r.AttackRate
		if hitRate <= 0 {
			hitRate = 0.55
		}
		logic.HitRates = []float64{hitRate, hitRate, hitRate, hitRate, hitRate, hitRate}
		logic.ContinuousMeleeCombo = true
		logic.ContinuousMeleeComboWaveSize = 3
		logic.RequiresShadowStep = true
		logic.ConsumesShadowStep = true
		logic.RestAfterCastTurns = 1
	},
	"暗影突袭": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.RequiresShadowStep = true
		logic.ConsumesShadowStep = true
		logic.PostHitStunTurns = 1
		logic.PostHitSilenceTurns = 2
	},
	"绝影身法": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.ConsumeAllSP = true
		if logic.Buff != nil {
			logic.Buff.SkipFirstTick = true
		}
	},
	"唤雷咒": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.CostMPPerLevel = 5
		if logic.Buff != nil {
			logic.Buff.Undispellable = true
			logic.Buff.Element = "雷"
		}
	},
	"离火攻心": func(logic *SkillLogic, _ SkillConfigRow) {
		logic.TargetCountFunc = func(level int32) int {
			if level >= 6 {
				return 3
			}
			return 2
		}
	},
}

func applySkillSpecialTraits(logic *SkillLogic, r SkillConfigRow) {
	if logic == nil {
		return
	}
	if elem, ok := skillElementByName[r.Name]; ok && logic.Element == "" {
		logic.Element = elem
	}
	if fn, ok := skillSpecialTraits[r.Name]; ok {
		fn(logic, r)
	}
}
