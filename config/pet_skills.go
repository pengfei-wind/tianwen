package config

const (
	// PetSkillReviveID 宠物回魂咒独立客户端技能编号
	PetSkillReviveID int32 = 120001
	// PetSkillHealID 宠物甘霖独立客户端技能编号
	PetSkillHealID int32 = 120002
	// PetSkillPoisonFangID 美杜莎毒牙独立客户端技能编号
	PetSkillPoisonFangID int32 = 120003

	// PetModelMedusaID 美杜莎宠物外观模型编号，与 lib/pet.MedusaModelID 保持一致
	PetModelMedusaID int32 = 312605

	PetSkillReviveName     = "回魂咒"
	PetSkillHealName       = "甘霖"
	PetSkillPoisonFangName = "毒牙"

	// PetSkillReviveFixedHP 宠物回魂咒固定恢复气血值
	PetSkillReviveFixedHP int32 = 500
	// PetSkillHealFixedHP 宠物甘霖固定恢复气血值
	PetSkillHealFixedHP int32 = 1000

	// PetPoisonDisplayVisual 中毒状态表现编号，同时映射头顶紫圈与周身绿毒光效
	PetPoisonDisplayVisual int32 = 33

	// 宠物技能图标索引（sheet/10000*100 + frame）
	PetSkillReviveIconID     int32 = 58716
	PetSkillHealIconID       int32 = 58706
	PetSkillPoisonFangIconID int32 = 58722
)

var (
	petSkillLogics       []*SkillLogic
	medusaPetSkillLogics []*SkillLogic
	petSkillLogicsByID   = make(map[int32]*SkillLogic)
)

func init() {
	revive := &SkillLogic{
		Sect:          "宠物",
		ClientID:      PetSkillReviveID,
		Name:          PetSkillReviveName,
		Scope:         SkillScopeAlly,
		TargetMode:    SkillTargetSingle,
		TargetCount:   1,
		CostMP:        30,
		CooldownTurns: 0,
		IsRevive:      true,
		Formula: SkillFormula{
			EffectType:      EffectTypeHealHP,
			BaseAmount:      PetSkillReviveFixedHP,
			AttackRate:      0,
			TargetMaxHPRate: 0,
			LevelScaling:    0,
			Variance:        0,
			CanCrit:         false,
			FixedAmount:     true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualCrescent,
		},
	}

	heal := &SkillLogic{
		Sect:                  "宠物",
		ClientID:              PetSkillHealID,
		Name:                  PetSkillHealName,
		Scope:                 SkillScopeAlly,
		TargetMode:            SkillTargetMulti,
		TargetCount:           4,
		SelectLowestHPPercent: true,
		CostMP:                40,
		CooldownTurns:         0,
		IsDispel:              true,
		DispelMode:            DispelModeAll,
		Formula: SkillFormula{
			EffectType:      EffectTypeHealHP,
			BaseAmount:      PetSkillHealFixedHP,
			AttackRate:      0,
			TargetMaxHPRate: 0,
			LevelScaling:    0,
			Variance:        0,
			CanCrit:         false,
			FixedAmount:     true,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualHealCross,
		},
	}

	poisonFang := &SkillLogic{
		Sect:          "宠物",
		ClientID:      PetSkillPoisonFangID,
		Name:          PetSkillPoisonFangName,
		Scope:         SkillScopeEnemy,
		TargetMode:    SkillTargetMulti,
		TargetCount:   3,
		CostMP:        40,
		CooldownTurns: 0,
		Formula: SkillFormula{
			EffectType:          EffectTypeMagicalDamage,
			BaseAmount:          0,
			AttackRate:          0.80,
			TargetCurrentHPRate: 0.05,
			LevelScaling:        0,
			Variance:            DefaultDamageVariance,
			CanCrit:             true,
		},
		Buff: &SkillBuffConfig{
			TargetSelf:    false,
			Name:          "中毒",
			BuffType:      BuffTypeDotDamage,
			Rate:          0.005,
			Duration:      3,
			DisplayText:   "中毒",
			DisplayVisual: PetPoisonDisplayVisual,
		},
		Visuals: SkillVisuals{
			ActionType:   SkillMotionCast,
			TargetEffect: VisualThreeArrows,
		},
	}

	petSkillLogics = []*SkillLogic{revive, heal}
	medusaPetSkillLogics = []*SkillLogic{poisonFang}
	for _, sk := range petSkillLogics {
		petSkillLogicsByID[sk.ClientID] = sk
	}
	for _, sk := range medusaPetSkillLogics {
		petSkillLogicsByID[sk.ClientID] = sk
	}
}

// DefaultPetSkills 返回出战宠物默认携带的主动技能列表副本
func DefaultPetSkills() []*SkillLogic {
	return clonePetSkillLogics(petSkillLogics)
}

// PetSkillsForModel 按宠物模型编号返回该宠物专属主动技能列表副本
func PetSkillsForModel(modelID int32) []*SkillLogic {
	if modelID == PetModelMedusaID {
		return clonePetSkillLogics(medusaPetSkillLogics)
	}
	return clonePetSkillLogics(petSkillLogics)
}

// PetOwnsSkill 判断指定模型的宠物是否拥有该技能编号
func PetOwnsSkill(modelID, skillID int32) bool {
	for _, sk := range PetSkillsForModel(modelID) {
		if sk != nil && sk.ClientID == skillID {
			return true
		}
	}
	return false
}

func clonePetSkillLogics(list []*SkillLogic) []*SkillLogic {
	out := make([]*SkillLogic, 0, len(list))
	for _, sk := range list {
		if sk == nil {
			continue
		}
		cp := *sk
		if sk.Buff != nil {
			buffCopy := *sk.Buff
			cp.Buff = &buffCopy
		}
		out = append(out, &cp)
	}
	return out
}

// GetPetSkillLogicByID 按客户端技能编号查找宠物专属技能逻辑
func GetPetSkillLogicByID(clientID int32) *SkillLogic {
	sk, ok := petSkillLogicsByID[clientID]
	if !ok || sk == nil {
		return nil
	}
	cp := *sk
	if sk.Buff != nil {
		buffCopy := *sk.Buff
		cp.Buff = &buffCopy
	}
	return &cp
}

// IsPetSkillID 判断技能编号是否属于宠物专属技能
func IsPetSkillID(clientID int32) bool {
	_, ok := petSkillLogicsByID[clientID]
	return ok
}

// PetSkillIconID 返回指定宠物技能的图标索引
func PetSkillIconID(clientID int32) int32 {
	switch clientID {
	case PetSkillReviveID:
		return PetSkillReviveIconID
	case PetSkillHealID:
		return PetSkillHealIconID
	case PetSkillPoisonFangID:
		return PetSkillPoisonFangIconID
	default:
		return PetSkillHealIconID
	}
}
