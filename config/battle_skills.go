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
		CostMP:         s.CostMP,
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
	if s.SelectLowestHPPercent {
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

// registerDefaultSectBattleSkillLogics 注册八大门派默认战斗招式逻辑，用于表格未配置具体数值时的默认实现
func registerDefaultSectBattleSkillLogics() {
	registerKunlunBattleSkills()
	registerShushanBattleSkills()
	registerPenglaiBattleSkills()
	registerWushuangBattleSkills()
	registerBiyunBattleSkills()
	registerYingwuBattleSkills()
	registerXinghunBattleSkills()
	registerTianxuanBattleSkills()
	registerFabaoBattleSkills()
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
			BaseAmount:      0,
			AttackRate:      0,
			TargetMaxHPRate: 0.20,
			LevelScaling:    0,
			Variance:        0,
			CanCrit:         false,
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
		ClientID:      FabaoSkillIDGuiXin,
		Sect:          "法宝",
		Name:          "秘祝·归心",
		Scope:         SkillScopeAlly,
		TargetMode:    SkillTargetSingle,
		TargetCount:   1,
		CostMP:        0,
		CooldownTurns: 0,
		IsDispel:      true,
		DispelMode:    DispelModeAll,
		Formula: SkillFormula{
			EffectType:      EffectTypeHealHP,
			BaseAmount:      0,
			AttackRate:      0,
			TargetMaxHPRate: 0.40,
			LevelScaling:    0,
			Variance:        0,
			CanCrit:         false,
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

func registerKunlunBattleSkills() {
	RegisterSkillLogicByName("火神护体", &SkillLogic{
		Sect:       "昆仑",
		Name:       "火神护体",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     120,
		Element:    "火",
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   150,
			AttackRate:   0.0,
			LevelScaling: 20,
			Variance:     0.0,
			CanCrit:      true,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    true,
			Name:          "火神护体",
			BuffType:      BuffTypeElementBonus,
			Element:       "火",
			Rate:          0.25,
			Duration:      4,
			DisplayText:   "火强+25%",
			DisplayVisual: 10,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualAegisStars,
		},
	})

	RegisterSkillLogicByName("三昧真火", &SkillLogic{
		Sect:       "昆仑",
		Name:       "三昧真火",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     20,
		Element:    "火",
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   260,
			AttackRate:   1.40,
			LevelScaling: 25,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualFirePillar,
		},
	})

	RegisterSkillLogicByName("天火燎原", &SkillLogic{
		Sect:                  "昆仑",
		Name:                  "天火燎原",
		Scope:                 SkillScopeEnemy,
		TargetMode:            SkillTargetAll,
		TargetCount:           10,
		CostMP:                25,
		AutoCastWithoutTarget: false,
		Element:               "火",
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   180,
			AttackRate:   1.05,
			LevelScaling: 18,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualFireGround,
		},
	})

	RegisterSkillLogicByName("唤雷咒", &SkillLogic{
		Sect:       "昆仑",
		Name:       "唤雷咒",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     20,
		Element:    "雷",
		Formula: SkillFormula{
			EffectType: 0,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    true,
			Name:          "唤雷咒状态",
			BuffType:      BuffTypeDamageBonus,
			TargetSkills:  []string{"九天神雷", "雷霆万钧"},
			Rate:          0.30,
			Duration:      4,
			DisplayText:   "雷法+30%",
			DisplayVisual: 10,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualLightning,
		},
	})

	RegisterSkillLogicByName("火海刀山", &SkillLogic{
		Sect:                  "昆仑",
		Name:                  "火海刀山",
		Scope:                 SkillScopeEnemy,
		TargetMode:            SkillTargetAll,
		TargetCount:           10,
		CostMP:                30,
		AutoCastWithoutTarget: false,
		Element:               "火",
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   150,
			AttackRate:   0.90,
			LevelScaling: 15,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualFirePillars,
		},
	})

	RegisterSkillLogicByName("离火攻心", &SkillLogic{
		Sect:       "昆仑",
		Name:       "离火攻心",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     18,
		Element:    "火",
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   230,
			AttackRate:   1.30,
			LevelScaling: 22,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualGoldDragon,
		},
	})

	RegisterSkillLogicByName("飞仙护体", &SkillLogic{
		Sect:        "昆仑",
		Name:        "飞仙护体",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetAll,
		TargetCount: 10,
		CostMP:      0,
		Formula: SkillFormula{
			EffectType: 0,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "飞仙护体",
			BuffType:      BuffTypeDefenseBonus,
			IsPermanent:   true,
			Duration:      99,
			DisplayText:   "仙",
			DisplayVisual: 10,
			Effects: []BuffEffectStat{
				{EffectKey: "减伤", BaseValue: 0.05, LevelGrowth: 0.002, IsPercent: true},
				{EffectKey: "回血", BaseValue: 50, LevelGrowth: 5, IsPercent: false},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("雷神护体", &SkillLogic{
		Sect:        "昆仑",
		Name:        "雷神护体",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetAll,
		TargetCount: 10,
		CostMP:      0,
		Element:     "雷",
		Formula: SkillFormula{
			EffectType: 0,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "雷神护体",
			BuffType:      BuffTypeMagicalBonus,
			Element:       "法术",
			IsPermanent:   true,
			Duration:      99,
			DisplayText:   "雷",
			DisplayVisual: 10,
			Effects: []BuffEffectStat{
				{EffectKey: "法攻", BaseValue: 50, LevelGrowth: 2, IsPercent: false},
				{EffectKey: "法暴", BaseValue: 0.10, LevelGrowth: 0.002, IsPercent: true},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("九天神雷", &SkillLogic{
		Sect:        "昆仑",
		Name:        "九天神雷",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 5,
		CostMP:      25,
		Element:     "雷",
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   210,
			AttackRate:   1.15,
			LevelScaling: 22,
			Variance:     0.06,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualLightning,
		},
	})

	RegisterSkillLogicByName("雷霆万钧", &SkillLogic{
		Sect:       "昆仑",
		Name:       "雷霆万钧",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     20,
		Element:    "雷",
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   300,
			AttackRate:   1.50,
			LevelScaling: 30,
			Variance:     0.06,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualLightning,
		},
	})

	RegisterSkillLogicByName("腾云驾雾", &SkillLogic{
		Sect:       "昆仑",
		Name:       "腾云驾雾",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     10,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   120,
			AttackRate:   0.60,
			LevelScaling: 15,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHalo,
		},
	})
}

func registerShushanBattleSkills() {
	RegisterSkillLogicByName("御剑诀", &SkillLogic{
		Sect:       "蜀山",
		ClientID:   111081,
		Name:       "御剑诀",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   200,
			AttackRate:   1.30,
			LevelScaling: 20,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionDash,
			TargetEffect: VisualYellowSlash,
		},
	})

	RegisterSkillLogicByName("万剑归宗", &SkillLogic{
		Sect:        "蜀山",
		Name:        "万剑归宗",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 5,
		TargetCountFunc: func(level int32) int {
			if level < 5 {
				return 3
			}
			if level < 10 {
				return 4
			}
			return 5
		},
		CostMP: 25,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   160,
			AttackRate:   1.10,
			LevelScaling: 16,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualFlySwords,
		},
	})

	RegisterSkillLogicByName("剑气纵横", &SkillLogic{
		Sect:        "蜀山",
		Name:        "剑气纵横",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 3,
		CostMP:      20,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   185,
			AttackRate:   1.20,
			LevelScaling: 18,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("仙剑护体", &SkillLogic{
		Sect:       "蜀山",
		Name:       "仙剑护体",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   200,
			AttackRate:   0.85,
			LevelScaling: 25,
			CanCrit:      true,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    true,
			Name:          "仙剑护体",
			BuffType:      BuffTypeDefenseBonus,
			IsPermanent:   true,
			Duration:      99,
			DisplayText:   "剑",
			DisplayVisual: 10,
			Effects: []BuffEffectStat{
				{EffectKey: "减伤", BaseValue: 0.08, LevelGrowth: 0.005, IsPercent: true},
				{EffectKey: "物攻", BaseValue: 40, LevelGrowth: 5, IsPercent: false},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("人剑合一", &SkillLogic{
		Sect:       "蜀山",
		Name:       "人剑合一",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   220,
			AttackRate:   0.95,
			LevelScaling: 28,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("断岳斩", &SkillLogic{
		Sect:       "蜀山",
		Name:       "断岳斩",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     20,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   290,
			AttackRate:   1.55,
			LevelScaling: 28,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionDash,
			TargetEffect: VisualBlade,
		},
	})

	RegisterSkillLogicByName("无极天罡", &SkillLogic{
		Sect:        "蜀山",
		Name:        "无极天罡",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetSingle,
		TargetCount: 1,
		CostMP:      18,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   0,
			AttackRate:   0.01,
			LevelScaling: 0,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualTaiji,
		},
	})

	RegisterSkillLogicByName("紫霄剑芒", &SkillLogic{
		Sect:        "蜀山",
		Name:        "紫霄剑芒",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetSingle,
		TargetCount: 1,
		CostMP:      22,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   0,
			AttackRate:   0.01,
			LevelScaling: 0,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualPurpleStar,
		},
	})

	RegisterSkillLogicByName("化境归真", &SkillLogic{
		Sect:        "蜀山",
		Name:        "化境归真",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetSingle,
		TargetCount: 1,
		CostMP:      15,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   0,
			AttackRate:   0.01,
			LevelScaling: 0,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})
}

func registerPenglaiBattleSkills() {
	RegisterSkillLogicByName("海纳百川", &SkillLogic{
		Sect:          "蓬莱",
		Name:          "海纳百川",
		Scope:         SkillScopeSelf,
		TargetMode:    SkillTargetSingle,
		TargetCount:   1,
		CostMP:        35,
		CooldownTurns: 5,
		Formula: SkillFormula{
			EffectType:      EffectTypeHealHP,
			TargetMaxHPRate: 1.0,
			Variance:        0,
			CanCrit:         false,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    true,
			Name:          "海纳百川状态",
			BuffType:      BuffTypeDefenseMod,
			Duration:      5,
			Undispellable: true,
			DisplayText:   "破防",
			DisplayVisual: 20,
			Effects: []BuffEffectStat{
				{EffectKey: "全防", BaseValue: -0.50, IsPercent: true},
			},
		},
		ExtraBuffs: []*SkillBuffConfig{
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
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHealCross,
		},
	})

	RegisterSkillLogicByName("明镜止水", &SkillLogic{
		Sect:         "蓬莱",
		Name:         "明镜止水",
		Scope:        SkillScopeSelf,
		TargetMode:   SkillTargetSingle,
		TargetCount:  1,
		CostMP:       0,
		ConsumeAllSP: true,
		Formula: SkillFormula{
			EffectType:            EffectTypeHealMP,
			TargetMaxMPRate:       0.30,
			TargetMaxMPRateGrowth: 0.05,
			Variance:              0,
			CanCrit:               false,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("烈风舞", &SkillLogic{
		Sect:        "蓬莱",
		Name:        "烈风舞",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 5,
		CostMP:      22,
		Element:     "风",
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   12,
			AttackRate:   0.85,
			LevelScaling: 12,
			Variance:     DefaultDamageVariance,
			CanCrit:      true,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "烈风舞状态",
			BuffType:      BuffTypeDotDamage,
			Duration:      3,
			DisplayText:   "风蚀",
			DisplayVisual: DotMarkDisplayVisual,
			Effects: []BuffEffectStat{
				{EffectKey: "持续伤害", BaseValue: 0, LevelGrowth: 4, IsPercent: false},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualBlade,
		},
	})

	RegisterSkillLogicByName("自在逍遥", &SkillLogic{
		Sect:        "蓬莱",
		Name:        "自在逍遥",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetSingle,
		TargetCount: 1,
		CostMP:      30,
		IsDispel:    true,
		DispelMode:  DispelModeSealOnly,
		Formula: SkillFormula{
			EffectType: 0,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("乙木仙遁", &SkillLogic{
		Sect:      "蓬莱",
		Name:      "乙木仙遁",
		Scope:     SkillScopeSelf,
		IsPassive: true,
	})

	RegisterSkillLogicByName("回魂咒", &SkillLogic{
		Sect:        "蓬莱",
		Name:        "回魂咒",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetSingle,
		TargetCount: 1,
		CostMP:      25,
		IsRevive:    true,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   100,
			AttackRate:   0.15,
			LevelScaling: 50,
			Variance:     DefaultDamageVariance,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("如沐春风", &SkillLogic{
		Sect:        "蓬莱",
		Name:        "如沐春风",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetAll,
		TargetCount: 10,
		CostMP:      30,
		IsDispel:    true,
		DispelMode:  DispelModeCategorizedOneEach,
		Formula: SkillFormula{
			EffectType: 0,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("三花聚顶", &SkillLogic{
		Sect:        "蓬莱",
		Name:        "三花聚顶",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetAll,
		TargetCount: 10,
		CostMP:      36,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   200,
			AttackRate:   0.075,
			LevelScaling: 80,
			Variance:     DefaultDamageVariance,
			CanCrit:      true,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "三花聚顶状态",
			BuffType:      BuffTypeRegenHP,
			Duration:      3,
			DisplayText:   "回春",
			DisplayVisual: 10,
			Effects: []BuffEffectStat{
				{EffectKey: "回血", BaseValue: 50, LevelGrowth: 20, IsPercent: false, UsesLevelMinusOne: true},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHealCross,
		},
	})

	RegisterSkillLogicByName("甘露咒", &SkillLogic{
		Sect:       "蓬莱",
		Name:       "甘露咒",
		Scope:      SkillScopeAlly,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   400,
			AttackRate:   1.80,
			LevelScaling: 40,
			Variance:     0.03,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHealCross,
		},
	})

	RegisterSkillLogicByName("梦境缠绕", &SkillLogic{
		Sect:        "蓬莱",
		Name:        "梦境缠绕",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetSingle,
		TargetCount: 1,
		CostMP:      26,
		Formula: SkillFormula{
			EffectType: 0,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "梦境缠绕状态",
			BuffType:      BuffTypeSleep,
			Duration:      2,
			DisplayText:   "昏睡",
			DisplayVisual: 43,
			Effects: []BuffEffectStat{
				{EffectKey: "昏睡率", BaseValue: 0.55, LevelGrowth: 0.03, IsPercent: true},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualPurpleStar,
		},
	})

	RegisterSkillLogicByName("五朝元气", &SkillLogic{
		Sect:        "蓬莱",
		Name:        "五朝元气",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetAll,
		TargetCount: 10,
		CostMP:      0,
		Formula: SkillFormula{
			EffectType: 0,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "五朝元气状态",
			BuffType:      BuffTypeDamageBonus,
			IsPermanent:   true,
			Duration:      99,
			DisplayText:   "气",
			DisplayVisual: 10,
			Effects: []BuffEffectStat{
				{EffectKey: "生命上限", BaseValue: 0, LevelGrowth: 50, IsPercent: false},
				{EffectKey: "回血", BaseValue: 0, LevelGrowth: 50, IsPercent: false},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("醍醐灌顶", &SkillLogic{
		Sect:        "蓬莱",
		Name:        "醍醐灌顶",
		Scope:       SkillScopeSelf,
		TargetMode:  SkillTargetSingle,
		TargetCount: 1,
		CostMP:      40,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   1000,
			AttackRate:   0.15,
			LevelScaling: 150,
			Variance:     DefaultDamageVariance,
			CanCrit:      true,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    true,
			Name:          "醍醐灌顶状态",
			BuffType:      BuffTypeRegenHP,
			Duration:      10,
			DisplayText:   "醍醐",
			DisplayVisual: 10,
			Effects: []BuffEffectStat{
				{EffectKey: "回血", BaseValue: 300, LevelGrowth: 30, IsPercent: false, UsesLevelMinusOne: true},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHealCross,
		},
	})
}

func registerWushuangBattleSkills() {
	RegisterSkillLogicByName("无懈可击", &SkillLogic{
		Sect:          "无双",
		Name:          "无懈可击",
		Scope:         SkillScopeSelf,
		TargetMode:    SkillTargetSingle,
		TargetCount:   1,
		CostMP:        45,
		CooldownTurns: 5,
		Buff: &SkillBuffConfig{
			TargetSelf:    true,
			Name:          "无懈可击状态",
			BuffType:      BuffTypeDefenseBonus,
			Duration:      5,
			SkipFirstTick: true,
			DisplayText:   "无懈",
			DisplayVisual: 10,
			Effects: []BuffEffectStat{
				{EffectKey: "减伤", BaseValue: 0.32, LevelGrowth: 0.33 / 9.0, IsPercent: true, UsesLevelMinusOne: true},
				{EffectKey: "全攻", BaseValue: -0.48, LevelGrowth: 0, IsPercent: true},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("东风破", &SkillLogic{
		Sect:        "无双",
		Name:        "东风破",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetSingle,
		TargetCount: 1,
		CostMP:      22,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   20,
			AttackRate:   1.00,
			LevelScaling: 20,
			Variance:     0.05,
			CanCrit:      true,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "东风破状态",
			BuffType:      BuffTypeDefenseMod,
			Duration:      3,
			SkipFirstTick: true,
			DisplayText:   "破防",
			DisplayVisual: 20,
			Effects: []BuffEffectStat{
				{EffectKey: "物防", BaseValue: 0, LevelGrowth: -0.01, IsPercent: true},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: 0,
		},
	})

	RegisterSkillLogicByName("无双突", &SkillLogic{
		Sect:       "无双",
		Name:       "无双突",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   280,
			AttackRate:   1.45,
			LevelScaling: 26,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionDash,
			TargetEffect: VisualIceThrust,
		},
	})

	RegisterSkillLogicByName("万岳朝宗", &SkillLogic{
		Sect:                 "无双",
		Name:                 "万岳朝宗",
		Scope:                SkillScopeEnemy,
		TargetMode:           SkillTargetSingle,
		TargetCount:          1,
		CostMP:               30,
		RestAfterCastTurns:   1,
		HitRates:             []float64{0.55, 0.55, 0.55},
		ContinuousMeleeCombo: true,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   160,
			AttackRate:   0.55,
			LevelScaling: 16,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:     SkillMotionDash,
			AttackerEffect: 0,
			TargetEffect:   0,
		},
	})

	RegisterSkillLogicByName("横扫千军", &SkillLogic{
		Sect:                 "无双",
		Name:                 "横扫千军",
		Scope:                SkillScopeEnemy,
		TargetMode:           SkillTargetSingle,
		TargetCount:          1,
		CostMP:               0,
		CostMaxHPRate:        0.30,
		MinHPRate:            0.50,
		RestAfterCastTurns:   1,
		HitRates:             []float64{0.60, 0.60, 0.60, 0.60},
		ContinuousMeleeCombo: true,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   190,
			AttackRate:   0.60,
			LevelScaling: 18,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:     SkillMotionDash,
			AttackerEffect: 0,
			TargetEffect:   0,
		},
	})

	RegisterSkillLogicByName("千里神行", &SkillLogic{
		Sect:       "无双",
		Name:       "千里神行",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     12,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   160,
			AttackRate:   0.70,
			LevelScaling: 20,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHalo,
		},
	})

	RegisterSkillLogicByName("回马枪", &SkillLogic{
		Sect:       "无双",
		Name:       "回马枪",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		IsPassive:  true,
		CostMP:     0,
		Buff: &SkillBuffConfig{
			TargetSelf:    true,
			Name:          "回马枪状态",
			BuffType:      BuffTypeAttackFollowUp,
			Duration:      99,
			IsPermanent:   true,
			DisplayText:   "回马枪",
			DisplayVisual: 41,
			Effects: []BuffEffectStat{
				{EffectKey: "追击率", BaseValue: 0.10, LevelGrowth: 0.01, IsPercent: true},
				{EffectKey: "追击系数", BaseValue: 0.30, LevelGrowth: 0, IsPercent: true},
				{EffectKey: "追击提成", BaseValue: 40, LevelGrowth: 15, IsPercent: false, UsesLevelMinusOne: true},
			},
		},
		Visuals: SkillVisuals{
			ActionType:     SkillMotionCast,
			AttackerEffect: 0,
			TargetEffect:   VisualWeizhen,
		},
	})

	RegisterSkillLogicByName("威震四方", &SkillLogic{
		Sect:        "无双",
		Name:        "威震四方",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 5,
		CostMP:      25,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   170,
			AttackRate:   1.05,
			LevelScaling: 16,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualSkull,
		},
	})

	RegisterSkillLogicByName("勇者无惧", &SkillLogic{
		Sect:       "无双",
		Name:       "勇者无惧",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		IsPassive:  true,
		CostMP:     0,
		PassivePanelEffects: []BuffEffectStat{
			{EffectKey: "物攻", BaseValue: 0, LevelGrowth: 20, IsPercent: false},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: 0,
		},
	})

	RegisterSkillLogicByName("热血沸腾", &SkillLogic{
		Sect:       "无双",
		Name:       "热血沸腾",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		IsPassive:  true,
		CostMP:     0,
		PassivePanelEffects: []BuffEffectStat{
			{EffectKey: "生命上限", BaseValue: 0, LevelGrowth: 50, IsPercent: false},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: 0,
		},
	})
}

func registerBiyunBattleSkills() {
	RegisterSkillLogicByName("暴雨梨花", &SkillLogic{
		Sect:        "碧云",
		Name:        "暴雨梨花",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 4,
		CostMP:      20,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   150,
			AttackRate:   1.00,
			LevelScaling: 15,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualColorRain,
		},
	})

	RegisterSkillLogicByName("金钟罩", &SkillLogic{
		Sect:       "碧云",
		Name:       "金钟罩",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   200,
			AttackRate:   0.85,
			LevelScaling: 25,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualAegis,
		},
	})

	RegisterSkillLogicByName("百步穿杨", &SkillLogic{
		Sect:       "碧云",
		Name:       "百步穿杨",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     22,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   240,
			AttackRate:   1.35,
			LevelScaling: 25,
			Variance:     0.04,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:     SkillMotionCast,
			AttackerEffect: 0,
			TargetEffect:   VisualFireGround,
		},
	})

	RegisterSkillLogicByName("乘风破浪", &SkillLogic{
		Sect:        "碧云",
		Name:        "乘风破浪",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 3,
		CostMP:      20,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   180,
			AttackRate:   1.10,
			LevelScaling: 18,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionDash,
			TargetEffect: VisualTornado,
		},
	})

	RegisterSkillLogicByName("漫天星雨", &SkillLogic{
		Sect:        "碧云",
		Name:        "漫天星雨",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 5,
		CostMP:      25,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   160,
			AttackRate:   1.05,
			LevelScaling: 16,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualPurpleStar,
		},
	})

	RegisterSkillLogicByName("龙息术", &SkillLogic{
		Sect:       "碧云",
		Name:       "龙息术",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     18,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   220,
			AttackRate:   1.25,
			LevelScaling: 20,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualGoldDragon,
		},
	})

	RegisterSkillLogicByName("龙啸九天", &SkillLogic{
		Sect:           "碧云",
		Name:           "龙啸九天",
		Scope:          SkillScopeEnemy,
		TargetEnemyPet: true,
		TargetMode:     SkillTargetSingle,
		TargetCount:    1,
		CostMP:         40,
		Formula: SkillFormula{
			EffectType: 0,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "龙啸九天状态",
			BuffType:      BuffTypeCharm,
			Duration:      3,
			IsPermanent:   false,
			DisplayText:   "魅惑",
			DisplayVisual: 44,
			Effects: []BuffEffectStat{
				{EffectKey: "魅惑率", BaseValue: 0.55, LevelGrowth: 0.03, IsPercent: true},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHeart,
		},
	})

	RegisterSkillLogicByName("双龙之箭", &SkillLogic{
		Sect:                    "碧云",
		Name:                    "双龙之箭",
		Scope:                   SkillScopeEnemy,
		TargetMode:              SkillTargetSingle,
		TargetCount:             1,
		CostMP:                  28,
		HitRates:                []float64{0.60, 0.45},
		HitBaseAmounts:          []int32{100, 100},
		HitLevelScalings:        []int32{15, 15},
		HitEffects:              []int32{201000, 201001},
		BreakGuardAfterFirstHit: true,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   100,
			AttackRate:   0.60,
			LevelScaling: 15,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:     SkillMotionCast,
			AttackerEffect: 3,
			TargetEffect:   201000,
		},
	})

	RegisterSkillLogicByName("流星赶月", &SkillLogic{
		Sect:        "碧云",
		Name:        "流星赶月",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 5,
		CostMP:      55,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   200,
			AttackRate:   0.90,
			LevelScaling: 10,
			Variance:     0.05,
			CanCrit:      true,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "流星赶月状态",
			BuffType:      BuffTypeSpeedMod,
			Duration:      3,
			DisplayText:   "减速",
			DisplayVisual: 20,
			Effects: []BuffEffectStat{
				{EffectKey: "速度", BaseValue: 0, LevelGrowth: -10},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: 206006,
		},
	})

	RegisterSkillLogicByName("潜龙勿用", &SkillLogic{
		Sect:       "碧云",
		Name:       "潜龙勿用",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     12,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   180,
			AttackRate:   0.80,
			LevelScaling: 20,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHalo,
		},
	})

	RegisterSkillLogicByName("神龙摆尾", &SkillLogic{
		Sect:       "碧云",
		Name:       "神龙摆尾",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		IsPassive:  true,
		CostMP:     0,
		Buff: &SkillBuffConfig{
			TargetSelf:    true,
			Name:          "神龙摆尾状态",
			BuffType:      BuffTypeCounter,
			Duration:      99,
			IsPermanent:   true,
			DisplayText:   "神龙摆尾",
			DisplayVisual: 41,
			Effects: []BuffEffectStat{
				{EffectKey: "反击率", BaseValue: 0.10, LevelGrowth: 0.01, IsPercent: true},
				{EffectKey: "反击系数", BaseValue: 0.30, LevelGrowth: 0, IsPercent: true},
				{EffectKey: "反击提成", BaseValue: 40, LevelGrowth: 15, IsPercent: false},
			},
		},
		Visuals: SkillVisuals{
			ActionType:     SkillMotionCast,
			AttackerEffect: 0,
			TargetEffect:   0,
		},
	})

	RegisterSkillLogicByName("亢龙有悔", &SkillLogic{
		Sect:                  "碧云",
		Name:                  "亢龙有悔",
		Scope:                 SkillScopeAlly,
		TargetOwnPet:          true,
		AutoCastWithoutTarget: true,
		TargetMode:            SkillTargetSingle,
		TargetCount:           1,
		CostMP:                25,
		Formula: SkillFormula{
			EffectType:      EffectTypeHealHP,
			TargetMaxHPRate: 0.30,
			BaseAmount:      300,
			AttackRate:      0,
			LevelScaling:    300,
			Variance:        0.05,
			CanCrit:         true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHealCross,
		},
	})

	RegisterSkillLogicByName("逆鳞诀", &SkillLogic{
		Sect:       "碧云",
		Name:       "逆鳞诀",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   220,
			AttackRate:   0.95,
			LevelScaling: 25,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualAegisStars,
		},
	})

	RegisterSkillLogicByName("凝霜之箭", &SkillLogic{
		Sect:          "碧云",
		Name:          "凝霜之箭",
		Scope:         SkillScopeEnemy,
		TargetMode:    SkillTargetSingle,
		CostMP:        26,
		CooldownTurns: 5,
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "凝霜之箭状态",
			BuffType:      BuffTypeFreeze,
			Duration:      3,
			DisplayText:   "冰冻",
			DisplayVisual: 47,
			Effects: []BuffEffectStat{
				{EffectKey: "冰冻率", BaseValue: 0.80, LevelGrowth: 0, IsPercent: true},
			},
		},
		Visuals: SkillVisuals{
			ActionType:     SkillMotionCast,
			AttackerEffect: 0,
			TargetEffect:   304000,
		},
	})
}

func registerYingwuBattleSkills() {
	RegisterSkillLogicByName("丧魂斩", &SkillLogic{
		Sect:       "影舞",
		Name:       "丧魂斩",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   240,
			AttackRate:   1.35,
			LevelScaling: 24,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionDash,
			TargetEffect: VisualBlade,
		},
	})

	RegisterSkillLogicByName("无影催命", &SkillLogic{
		Sect:        "影舞",
		Name:        "无影催命",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 3,
		CostMP:      20,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   170,
			AttackRate:   1.10,
			LevelScaling: 17,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionDash,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("残影诀", &SkillLogic{
		Sect:       "影舞",
		Name:       "残影诀",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     18,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   220,
			AttackRate:   1.30,
			LevelScaling: 22,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionDash,
			TargetEffect: VisualBlade,
		},
	})

	RegisterSkillLogicByName("移行换影", &SkillLogic{
		Sect:       "影舞",
		Name:       "移行换影",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     12,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   180,
			AttackRate:   0.80,
			LevelScaling: 20,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHalo,
		},
	})

	RegisterSkillLogicByName("残影心法", &SkillLogic{
		Sect:       "影舞",
		Name:       "残影心法",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   210,
			AttackRate:   0.90,
			LevelScaling: 24,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualAegis,
		},
	})

	RegisterSkillLogicByName("疾影索魂", &SkillLogic{
		Sect:        "影舞",
		Name:        "疾影索魂",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 5,
		CostMP:      25,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   160,
			AttackRate:   1.00,
			LevelScaling: 16,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualTaiji,
		},
	})

	RegisterSkillLogicByName("血影狂刀", &SkillLogic{
		Sect:       "影舞",
		Name:       "血影狂刀",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     22,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   295,
			AttackRate:   1.55,
			LevelScaling: 30,
			Variance:     0.06,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionDash,
			TargetEffect: VisualBlade,
		},
	})

	RegisterSkillLogicByName("天目", &SkillLogic{
		Sect:       "影舞",
		Name:       "天目",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   190,
			AttackRate:   0.85,
			LevelScaling: 22,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualAegisStars,
		},
	})

	RegisterSkillLogicByName("空冥", &SkillLogic{
		Sect:       "影舞",
		Name:       "空冥",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   220,
			AttackRate:   0.95,
			LevelScaling: 25,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHeart,
		},
	})

	RegisterSkillLogicByName("暗影突袭", &SkillLogic{
		Sect:       "影舞",
		Name:       "暗影突袭",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     20,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   270,
			AttackRate:   1.48,
			LevelScaling: 26,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionDash,
			TargetEffect: VisualIceThrust,
		},
	})

	RegisterSkillLogicByName("绝影身法", &SkillLogic{
		Sect:       "影舞",
		Name:       "绝影身法",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   200,
			AttackRate:   0.90,
			LevelScaling: 24,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})
}

func registerXinghunBattleSkills() {
	RegisterSkillLogicByName("裂地咒", &SkillLogic{
		Sect:       "星魂",
		Name:       "裂地咒",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   250,
			AttackRate:   1.35,
			LevelScaling: 25,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualRockFall,
		},
	})

	RegisterSkillLogicByName("碎石破", &SkillLogic{
		Sect:       "星魂",
		Name:       "碎石破",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     18,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   270,
			AttackRate:   1.42,
			LevelScaling: 26,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualBoulders,
		},
	})

	RegisterSkillLogicByName("土灵咒", &SkillLogic{
		Sect:        "星魂",
		Name:        "土灵咒",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 3,
		CostMP:      20,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   190,
			AttackRate:   1.15,
			LevelScaling: 19,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualRockFall,
		},
	})

	RegisterSkillLogicByName("地狱锢魂", &SkillLogic{
		Sect:       "星魂",
		Name:       "地狱锢魂",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     20,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   220,
			AttackRate:   1.25,
			LevelScaling: 22,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualSkull,
		},
	})

	RegisterSkillLogicByName("催眠符", &SkillLogic{
		Sect:       "星魂",
		Name:       "催眠符",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     18,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   180,
			AttackRate:   1.10,
			LevelScaling: 18,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualPurpleStar,
		},
	})

	RegisterSkillLogicByName("杀气诀", &SkillLogic{
		Sect:       "星魂",
		Name:       "杀气诀",
		Scope:      SkillScopeAlly,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   220,
			AttackRate:   1.00,
			LevelScaling: 25,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualAegisStars,
		},
	})

	RegisterSkillLogicByName("斗转星移", &SkillLogic{
		Sect:       "星魂",
		Name:       "斗转星移",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   210,
			AttackRate:   0.95,
			LevelScaling: 24,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualTaiji,
		},
	})

	RegisterSkillLogicByName("天外魔音", &SkillLogic{
		Sect:        "星魂",
		Name:        "天外魔音",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 4,
		CostMP:      22,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   180,
			AttackRate:   1.12,
			LevelScaling: 18,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualPoison,
		},
	})

	RegisterSkillLogicByName("飞沙走石", &SkillLogic{
		Sect:        "星魂",
		Name:        "飞沙走石",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 4,
		CostMP:      20,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   175,
			AttackRate:   1.10,
			LevelScaling: 18,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualRockFall,
		},
	})

	RegisterSkillLogicByName("冥王暴杀", &SkillLogic{
		Sect:        "星魂",
		Name:        "冥王暴杀",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 5,
		CostMP:      25,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   210,
			AttackRate:   1.25,
			LevelScaling: 22,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualBoulders,
		},
	})
}

func registerTianxuanBattleSkills() {
	RegisterSkillLogicByName("气冲霄汉", &SkillLogic{
		Sect:       "天玄",
		Name:       "气冲霄汉",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   230,
			AttackRate:   1.30,
			LevelScaling: 22,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualFirework,
		},
	})

	RegisterSkillLogicByName("风卷残云", &SkillLogic{
		Sect:        "天玄",
		Name:        "风卷残云",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 3,
		CostMP:      20,
		Element:     "风",
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   180,
			AttackRate:   1.15,
			LevelScaling: 19,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualTornado,
		},
	})

	RegisterSkillLogicByName("莹雪追风", &SkillLogic{
		Sect:        "天玄",
		Name:        "莹雪追风",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetAll,
		TargetCount: 10,
		CostMP:      38,
		Formula: SkillFormula{
			EffectType: 0,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "莹雪追风状态",
			BuffType:      BuffTypeSpeedMod,
			Duration:      3,
			DisplayText:   "速",
			DisplayVisual: 10,
			Effects: []BuffEffectStat{
				{EffectKey: "速度", BaseValue: 0, LevelGrowth: 20, IsPercent: false},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("倒转乾坤", &SkillLogic{
		Sect:       "天玄",
		Name:       "倒转乾坤",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		IsPassive:  true,
		CostMP:     0,
		Buff: &SkillBuffConfig{
			TargetSelf:    true,
			Name:          "倒转乾坤状态",
			BuffType:      BuffTypeMagicDamageHeal,
			Duration:      99,
			IsPermanent:   true,
			DisplayText:   "倒转乾坤",
			DisplayVisual: 44,
			Effects: []BuffEffectStat{
				{EffectKey: "法伤回血率", BaseValue: 0.30, IsPercent: true},
				{EffectKey: "法伤回血", BaseValue: 0, LevelGrowth: 100, IsPercent: false},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualTaiji,
		},
	})

	RegisterSkillLogicByName("踏雪无踪", &SkillLogic{
		Sect:       "天玄",
		Name:       "踏雪无踪",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     12,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   180,
			AttackRate:   0.80,
			LevelScaling: 20,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHalo,
		},
	})

	RegisterSkillLogicByName("轮回决", &SkillLogic{
		Sect:          "天玄",
		Name:          "轮回决",
		Scope:         SkillScopeAlly,
		TargetMode:    SkillTargetSingle,
		TargetCount:   1,
		CostMP:        25,
		CooldownTurns: 3,
		IsRevive:      true,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   150,
			AttackRate:   0.10,
			LevelScaling: 50,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("乾坤妙法", &SkillLogic{
		Sect:         "天玄",
		Name:         "乾坤妙法",
		Scope:        SkillScopeAlly,
		TargetMode:   SkillTargetAll,
		TargetCount:  10,
		CostMP:       0,
		ConsumeAllSP: true,
		Formula: SkillFormula{
			EffectType: 0,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "乾坤妙法状态",
			BuffType:      BuffTypeDamageBonus,
			Duration:      3,
			DisplayText:   "伤",
			DisplayVisual: 10,
			Effects: []BuffEffectStat{
				{EffectKey: "增伤", BaseValue: 0, LevelGrowth: 0.015, IsPercent: true},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("冰心诀", &SkillLogic{
		Sect:                  "天玄",
		Name:                  "冰心诀",
		Scope:                 SkillScopeAlly,
		TargetMode:            SkillTargetMulti,
		TargetCount:           4,
		CostMP:                36,
		SelectLowestHPPercent: true,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   960,
			AttackRate:   0.30,
			LevelScaling: 25,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHealCross,
		},
	})

	RegisterSkillLogicByName("灵动九天", &SkillLogic{
		Sect:        "天玄",
		Name:        "灵动九天",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetAll,
		TargetCount: 10,
		CostMP:      0,
		Formula: SkillFormula{
			EffectType: 0,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "灵动九天状态",
			BuffType:      BuffTypeMagicalCritRate,
			Element:       "法术",
			IsPermanent:   true,
			Duration:      99,
			DisplayText:   "灵",
			DisplayVisual: 10,
			Effects: []BuffEffectStat{
				{EffectKey: "法攻", BaseValue: 0, LevelGrowth: 40, IsPercent: false},
				{EffectKey: "法暴", BaseValue: 0, LevelGrowth: 0.01, IsPercent: true},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("苍云之刃", &SkillLogic{
		Sect:       "天玄",
		Name:       "苍云之刃",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     22,
		Element:    "风",
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   500,
			AttackRate:   1.10,
			LevelScaling: 40,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:     SkillMotionDash,
			AttackerEffect: 2,
			TargetEffect:   206006,
		},
	})

	RegisterSkillLogicByName("寒露化雨", &SkillLogic{
		Sect:        "天玄",
		Name:        "寒露化雨",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetAll,
		TargetCount: 10,
		CostMP:      0,
		Formula: SkillFormula{
			EffectType: 0,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "寒露化雨状态",
			BuffType:      BuffTypeRegenMP,
			Element:       "法术",
			IsPermanent:   true,
			Duration:      99,
			DisplayText:   "露",
			DisplayVisual: 10,
			Effects: []BuffEffectStat{
				{EffectKey: "回蓝", BaseValue: 0, LevelGrowth: 4, IsPercent: false},
				{EffectKey: "暴伤回避", BaseValue: 0, LevelGrowth: 0.03, IsPercent: true},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("天霜落", &SkillLogic{
		Sect:        "天玄",
		Name:        "天霜落",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetSingle,
		TargetCount: 1,
		CostMP:      25,
		Element:     "水",
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   195,
			AttackRate:   1.20,
			LevelScaling: 20,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualIceCones,
		},
	})

	RegisterSkillLogicByName("玄晶斩", &SkillLogic{
		Sect:       "天玄",
		Name:       "玄晶斩",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     20,
		Element:    "水",
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   280,
			AttackRate:   1.48,
			LevelScaling: 28,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionDash,
			TargetEffect: VisualIceThrust,
		},
	})

	RegisterSkillLogicByName("甘泽心法", &SkillLogic{
		Sect:        "天玄",
		Name:        "甘泽心法",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetAll,
		TargetCount: 10,
		CostMP:      30,
		IsDispel:    true,
		Formula: SkillFormula{
			EffectType: 0,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})
}
