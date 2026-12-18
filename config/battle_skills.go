package config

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

	alive := make([]BattleStats, 0, len(candidates))
	for _, c := range candidates {
		if c.HP > 0 {
			alive = append(alive, c)
		}
	}
	if len(alive) == 0 {
		return plan
	}

	maxTargets := s.TargetCount
	if s.TargetCountFunc != nil {
		maxTargets = s.TargetCountFunc(skillLevel)
	}
	if s.TargetMode == SkillTargetSingle || maxTargets <= 0 {
		maxTargets = 1
	}
	if s.TargetMode == SkillTargetAll || maxTargets > len(alive) {
		maxTargets = len(alive)
	}

	selected := make([]BattleStats, 0, maxTargets)
	primaryIdx := -1
	for i, c := range alive {
		if c.ID == primaryTargetID {
			primaryIdx = i
			break
		}
	}

	if primaryIdx >= 0 {
		selected = append(selected, alive[primaryIdx])
	}

	for i, c := range alive {
		if len(selected) >= maxTargets {
			break
		}
		if i == primaryIdx {
			continue
		}
		selected = append(selected, c)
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
			TargetEffect: VisualFirework,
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
			DisplayText:   "飞仙",
			DisplayVisual: 41,
			Effects: []BuffEffectStat{
				{EffectKey: "减伤", BaseValue: 0.05, LevelGrowth: 0.002, IsPercent: true},
				{EffectKey: "回血", BaseValue: 50, LevelGrowth: 5, IsPercent: false},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualAegis,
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
			DisplayText:   "雷神",
			DisplayVisual: 10,
			Effects: []BuffEffectStat{
				{EffectKey: "法攻", BaseValue: 50, LevelGrowth: 2, IsPercent: false},
				{EffectKey: "法暴", BaseValue: 0.10, LevelGrowth: 0.002, IsPercent: true},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualLightning,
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
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    true,
			Name:          "仙剑护体",
			BuffType:      BuffTypeDefenseBonus,
			IsPermanent:   true,
			Duration:      99,
			DisplayText:   "仙剑护体",
			DisplayVisual: 41,
			Effects: []BuffEffectStat{
				{EffectKey: "减伤", BaseValue: 0.08, LevelGrowth: 0.005, IsPercent: true},
				{EffectKey: "物攻", BaseValue: 40, LevelGrowth: 5, IsPercent: false},
			},
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualAegis,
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
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualAegisStars,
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
		Sect:       "蜀山",
		Name:       "无极天罡",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     18,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   240,
			AttackRate:   1.00,
			LevelScaling: 30,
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
		TargetMode:  SkillTargetMulti,
		TargetCount: 4,
		CostMP:      22,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   195,
			AttackRate:   1.22,
			LevelScaling: 20,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualPurpleStar,
		},
	})

	RegisterSkillLogicByName("化境归真", &SkillLogic{
		Sect:       "蜀山",
		Name:       "化境归真",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   260,
			AttackRate:   1.10,
			LevelScaling: 30,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHealFlash,
		},
	})
}

func registerPenglaiBattleSkills() {
	RegisterSkillLogicByName("海纳百川", &SkillLogic{
		Sect:       "蓬莱",
		Name:       "海纳百川",
		Scope:      SkillScopeAlly,
		TargetMode: SkillTargetSingle,
		CostMP:     20,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   300,
			AttackRate:   1.50,
			LevelScaling: 35,
			Variance:     0.03,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHeal,
		},
	})

	RegisterSkillLogicByName("明镜止水", &SkillLogic{
		Sect:       "蓬莱",
		Name:       "明镜止水",
		Scope:      SkillScopeAlly,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   240,
			AttackRate:   1.20,
			LevelScaling: 28,
			Variance:     0.03,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualAegis,
		},
	})

	RegisterSkillLogicByName("烈风舞", &SkillLogic{
		Sect:        "蓬莱",
		Name:        "烈风舞",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 5,
		CostMP:      20,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   240,
			AttackRate:   1.30,
			LevelScaling: 22,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualTornado,
		},
	})

	RegisterSkillLogicByName("自在逍遥", &SkillLogic{
		Sect:       "蓬莱",
		Name:       "自在逍遥",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   220,
			AttackRate:   1.00,
			LevelScaling: 25,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHeart,
		},
	})

	RegisterSkillLogicByName("乙木仙遁", &SkillLogic{
		Sect:       "蓬莱",
		Name:       "乙木仙遁",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     10,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   180,
			AttackRate:   0.80,
			LevelScaling: 20,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHalo,
		},
	})

	RegisterSkillLogicByName("回魂咒", &SkillLogic{
		Sect:       "蓬莱",
		Name:       "回魂咒",
		Scope:      SkillScopeAlly,
		TargetMode: SkillTargetSingle,
		CostMP:     25,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   350,
			AttackRate:   1.60,
			LevelScaling: 40,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHealFlash,
		},
	})

	RegisterSkillLogicByName("如沐春风", &SkillLogic{
		Sect:        "蓬莱",
		Name:        "如沐春风",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetMulti,
		TargetCount: 3,
		CostMP:      25,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   200,
			AttackRate:   1.10,
			LevelScaling: 25,
			Variance:     0.03,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHeal,
		},
	})

	RegisterSkillLogicByName("三花聚顶", &SkillLogic{
		Sect:        "蓬莱",
		Name:        "三花聚顶",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetAll,
		TargetCount: 5,
		CostMP:      30,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   250,
			AttackRate:   1.20,
			LevelScaling: 30,
			Variance:     0.03,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHealFlash,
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
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHeal,
		},
	})

	RegisterSkillLogicByName("梦境缠绕", &SkillLogic{
		Sect:       "蓬莱",
		Name:       "梦境缠绕",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     18,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   190,
			AttackRate:   1.15,
			LevelScaling: 20,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualPurpleStar,
		},
	})

	RegisterSkillLogicByName("五朝元气", &SkillLogic{
		Sect:       "蓬莱",
		Name:       "五朝元气",
		Scope:      SkillScopeAlly,
		TargetMode: SkillTargetSingle,
		CostMP:     20,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   280,
			AttackRate:   1.40,
			LevelScaling: 32,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualAegisStars,
		},
	})

	RegisterSkillLogicByName("醍醐灌顶", &SkillLogic{
		Sect:       "蓬莱",
		Name:       "醍醐灌顶",
		Scope:      SkillScopeAlly,
		TargetMode: SkillTargetSingle,
		CostMP:     20,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   320,
			AttackRate:   1.50,
			LevelScaling: 35,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualWaterfall,
		},
	})
}

func registerWushuangBattleSkills() {
	RegisterSkillLogicByName("无懈可击", &SkillLogic{
		Sect:       "无双",
		Name:       "无懈可击",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   210,
			AttackRate:   0.90,
			LevelScaling: 25,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualAegis,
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
		Sect:        "无双",
		Name:        "万岳朝宗",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 3,
		CostMP:      22,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   200,
			AttackRate:   1.20,
			LevelScaling: 20,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualBoulders,
		},
	})

	RegisterSkillLogicByName("横扫千军", &SkillLogic{
		Sect:        "无双",
		Name:        "横扫千军",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetSingle,
		TargetCount: 1,
		CostMP:      20,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   190,
			AttackRate:   1.15,
			LevelScaling: 18,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionDash,
			TargetEffect: VisualYellowSlash,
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
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHalo,
		},
	})

	RegisterSkillLogicByName("回马枪", &SkillLogic{
		Sect:       "无双",
		Name:       "回马枪",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     18,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   260,
			AttackRate:   1.50,
			LevelScaling: 25,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionDash,
			TargetEffect: VisualIceThrust,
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
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   240,
			AttackRate:   1.00,
			LevelScaling: 28,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHeart,
		},
	})
}

func registerBiyunBattleSkills() {
	RegisterSkillLogicByName("东风破", &SkillLogic{
		Sect:       "碧云",
		Name:       "东风破",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   210,
			AttackRate:   1.35,
			LevelScaling: 22,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionDash,
			TargetEffect: VisualBoomerang,
		},
	})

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
		Sect:       "碧云",
		Name:       "流星赶月",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     20,
		Formula: SkillFormula{
			EffectType:   EffectTypePhysicalDamage,
			BaseAmount:   270,
			AttackRate:   1.45,
			LevelScaling: 26,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionDash,
			TargetEffect: VisualCrescent,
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
				{EffectKey: "反击率", BaseValue: 0.45, LevelGrowth: 0.02, IsPercent: true},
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
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHalo,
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
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHalo,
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
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 4,
		CostMP:      20,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   165,
			AttackRate:   1.05,
			LevelScaling: 17,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualIceCones,
		},
	})

	RegisterSkillLogicByName("倒转乾坤", &SkillLogic{
		Sect:       "天玄",
		Name:       "倒转乾坤",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     22,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   265,
			AttackRate:   1.42,
			LevelScaling: 26,
			Variance:     0.05,
			CanCrit:      true,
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
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHalo,
		},
	})

	RegisterSkillLogicByName("轮回决", &SkillLogic{
		Sect:       "天玄",
		Name:       "轮回决",
		Scope:      SkillScopeAlly,
		TargetMode: SkillTargetSingle,
		CostMP:     20,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   290,
			AttackRate:   1.45,
			LevelScaling: 32,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHealFlash,
		},
	})

	RegisterSkillLogicByName("乾坤妙法", &SkillLogic{
		Sect:       "天玄",
		Name:       "乾坤妙法",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   220,
			AttackRate:   1.00,
			LevelScaling: 25,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualAegis,
		},
	})

	RegisterSkillLogicByName("冰心诀", &SkillLogic{
		Sect:       "天玄",
		Name:       "冰心诀",
		Scope:      SkillScopeAlly,
		TargetMode: SkillTargetSingle,
		CostMP:     18,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   260,
			AttackRate:   1.30,
			LevelScaling: 28,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHeal,
		},
	})

	RegisterSkillLogicByName("灵动九天", &SkillLogic{
		Sect:       "天玄",
		Name:       "灵动九天",
		Scope:      SkillScopeAlly,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   240,
			AttackRate:   1.15,
			LevelScaling: 26,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualAegisStars,
		},
	})

	RegisterSkillLogicByName("苍云之刃", &SkillLogic{
		Sect:       "天玄",
		Name:       "苍云之刃",
		Scope:      SkillScopeEnemy,
		TargetMode: SkillTargetSingle,
		CostMP:     18,
		Formula: SkillFormula{
			EffectType:   EffectTypeMagicalDamage,
			BaseAmount:   245,
			AttackRate:   1.35,
			LevelScaling: 24,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	})

	RegisterSkillLogicByName("寒露化雨", &SkillLogic{
		Sect:        "天玄",
		Name:        "寒露化雨",
		Scope:       SkillScopeAlly,
		TargetMode:  SkillTargetMulti,
		TargetCount: 3,
		CostMP:      25,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   210,
			AttackRate:   1.15,
			LevelScaling: 25,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualWaterfall,
		},
	})

	RegisterSkillLogicByName("天霜落", &SkillLogic{
		Sect:        "天玄",
		Name:        "天霜落",
		Scope:       SkillScopeEnemy,
		TargetMode:  SkillTargetMulti,
		TargetCount: 5,
		CostMP:      25,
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
		Sect:       "天玄",
		Name:       "甘泽心法",
		Scope:      SkillScopeSelf,
		TargetMode: SkillTargetSingle,
		CostMP:     15,
		Formula: SkillFormula{
			EffectType:   EffectTypeHealHP,
			BaseAmount:   200,
			AttackRate:   0.90,
			LevelScaling: 22,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHeart,
		},
	})
}
