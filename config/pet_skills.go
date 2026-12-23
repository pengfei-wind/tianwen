package config

const (
	// PetSkillReviveID 宠物回魂咒独立客户端技能编号
	PetSkillReviveID int32 = 120001
	// PetSkillHealID 宠物甘霖独立客户端技能编号
	PetSkillHealID int32 = 120002

	PetSkillReviveName = "回魂咒"
	PetSkillHealName   = "甘霖"

	// PetSkillReviveFixedHP 宠物回魂咒固定恢复气血值
	PetSkillReviveFixedHP int32 = 500
	// PetSkillHealFixedHP 宠物甘霖固定恢复气血值
	PetSkillHealFixedHP int32 = 1000

	// 宠物技能图标索引（sheet/10000*100 + frame）
	PetSkillReviveIconID int32 = 58716
	PetSkillHealIconID   int32 = 58706
)

var (
	petSkillLogics     []*SkillLogic
	petSkillLogicsByID = make(map[int32]*SkillLogic)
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

	petSkillLogics = []*SkillLogic{revive, heal}
	for _, sk := range petSkillLogics {
		petSkillLogicsByID[sk.ClientID] = sk
	}
}

// DefaultPetSkills 返回出战宠物默认携带的主动技能列表副本
func DefaultPetSkills() []*SkillLogic {
	out := make([]*SkillLogic, 0, len(petSkillLogics))
	for _, sk := range petSkillLogics {
		cp := *sk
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
	default:
		return PetSkillHealIconID
	}
}
