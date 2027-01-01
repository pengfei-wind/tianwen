package sixiang

import (
	"fmt"
	"math"
	"math/rand"
	"sync"

	"tw_wind/config"
	"tw_wind/lib/fuben"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/npc"
)

const (
	// FubenID 太虚四象阵在全局副本目录中的唯一标识
	FubenID = "taixu_sixiang"
	// FubenName 太虚四象阵中文名称
	FubenName = "太虚四象阵"
	// EntryNPCID 长安城入口 NPC 编号（李靖元神）
	EntryNPCID int32 = npc.LiJingTowerNPCID
	// MinTeamMembers 最低入场队伍人数
	MinTeamMembers = 1
	// DefaultAvgLevel 未传入队伍平均等级时的参考等级
	DefaultAvgLevel int16 = 20

	npcEntityIDStart  int32 = 180000
	npcEntityIDStride int32 = 10
	npcEntityIDWrap   int32 = 10000

	guideModelID      int32 = 430207
	azureModelID      int32 = 430121
	azureBattleID     int32 = 100414
	whiteModelID      int32 = 430321
	whiteBattleID     int32 = 100413
	vermilionModelID  int32 = 430222
	vermilionBattleID int32 = 100412
	blackModelID      int32 = 430203
	blackBattleID     int32 = 100411
	finalBossModelID  int32 = 430326
	finalBossBattleID int32 = 100414
	chestModelID      int32 = 430227
	heartDemonModelID int32 = 430323
	heartDemonBattle  int32 = 100412
	attendantModelID  int32 = 310001

	bossSkillCastChance float64 = 0.78
)

// 阵中灵将、幻尊与心魔专属技能名称
const (
	SkillAzureThunder    = "苍雷御天诀"
	SkillAzureGale       = "疾风裂空阵"
	SkillWhiteSlash      = "白虎破军斩"
	SkillWhiteFang       = "庚金噬魂击"
	SkillVermilionFlame  = "离火焚天舞"
	SkillVermilionHeal   = "涅槃灵焰诀"
	SkillBlackWave       = "玄溟镇海印"
	SkillBlackQuake      = "磐石震岳击"
	SkillSovereignVoid   = "太虚幻灭诀"
	SkillHeartDemonSlash = "心魔噬灵斩"
	SkillHeartDemonFlame = "九幽幻灭焰"
)

// EntityKind 太虚四象阵内的实体类型
type EntityKind int8

const (
	EntityGuide         EntityKind = 0
	EntityAzureDragon   EntityKind = 1
	EntityWhiteTiger    EntityKind = 2
	EntityVermilionBird EntityKind = 3
	EntityBlackTortoise EntityKind = 4
	EntityFinalBoss     EntityKind = 5
	EntityChest         EntityKind = 6
	EntityHeartDemon    EntityKind = 7
)

// IsGuardian 判断实体是否为四象护阵灵将
func (k EntityKind) IsGuardian() bool {
	return k == EntityAzureDragon || k == EntityWhiteTiger || k == EntityVermilionBird || k == EntityBlackTortoise
}

// SealName 返回护阵灵将对应的四象封印名称
func (k EntityKind) SealName() string {
	switch k {
	case EntityAzureDragon:
		return "青龙印"
	case EntityWhiteTiger:
		return "白虎印"
	case EntityVermilionBird:
		return "朱雀印"
	case EntityBlackTortoise:
		return "玄武印"
	default:
		return ""
	}
}

// BlessingKind 灵坛天机三选一赐福类型
type BlessingKind int8

const (
	BlessingNone  BlessingKind = 0
	BlessingHeal  BlessingKind = 1 // 灵泉回春
	BlessingFury  BlessingKind = 2 // 破军战意
	BlessingGreed BlessingKind = 3 // 天机贪婪
)

// Name 返回赐福展示名称
func (b BlessingKind) Name() string {
	switch b {
	case BlessingHeal:
		return "灵泉回春"
	case BlessingFury:
		return "破军战意"
	case BlessingGreed:
		return "天机贪婪"
	default:
		return ""
	}
}

// Entity 阵内单个可交互或可战斗实体
type Entity struct {
	ID            int32
	Kind          EntityKind
	Name          string
	Title         string
	MapModelID    int32
	BattleModelID int32
	X             int16
	Y             int16
	Defeated      bool
	InBattle      bool
}

// Instance 单支队伍独占的太虚四象阵副本实例
type Instance struct {
	MapID             int32
	TeamID            int32
	LeaderID          int32
	AvgLevel          int16
	Scene             *tw_map.MapScene
	Entities          map[int32]*Entity
	Order             []int32
	HealStacks        int
	FuryStacks        int
	GreedStacks       int
	PendingBlessings  int
	BossDefeated      bool
	BossClearedSeals  int
	HeartDemonSpawned bool
	ClaimedChest      map[int32]bool
}

var canonicalSealOrder = []EntityKind{
	EntityAzureDragon,
	EntityWhiteTiger,
	EntityVermilionBird,
	EntityBlackTortoise,
}

// ActiveSeals 按青龙、白虎、朱雀、玄武顺序返回尚未击破的四象封印
func (inst *Instance) ActiveSeals() []EntityKind {
	if inst == nil {
		return nil
	}
	seals := make([]EntityKind, 0, len(canonicalSealOrder))
	for _, want := range canonicalSealOrder {
		for _, id := range inst.Order {
			if ent := inst.Entities[id]; ent != nil && ent.Kind == want && !ent.Defeated {
				seals = append(seals, want)
				break
			}
		}
	}
	return seals
}

func (inst *Instance) hasSeal(kind EntityKind) bool {
	for _, s := range inst.ActiveSeals() {
		if s == kind {
			return true
		}
	}
	return false
}

// BaseStats 阵内怪物随队伍平均等级缩放的基准属性
type BaseStats struct {
	AvgLevel    int16
	Level       int16
	BossHP      int32
	GuardianHP  int32
	SubBossHP   int32
	MinionHP    int32
	BossAtk     int32
	GuardianAtk int32
	SubBossAtk  int32
	MinionAtk   int32
	BossDef     int32
	GuardianDef int32
	SubBossDef  int32
	MinionDef   int32
	BossSpeed   int16
	MinionSpeed int16
}

func registerSkills() {
	config.RegisterSkillLogicByName(SkillAzureThunder, &config.SkillLogic{
		Sect:        "四象",
		Name:        SkillAzureThunder,
		Scope:       config.SkillScopeEnemy,
		TargetMode:  config.SkillTargetMulti,
		TargetCount: 5,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypeMagicalDamage,
			BaseAmount:   180,
			AttackRate:   1.12,
			LevelScaling: 22,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionCast,
			TargetEffect: config.VisualLightning,
		},
	})
	config.RegisterSkillLogicByName(SkillAzureGale, &config.SkillLogic{
		Sect:        "四象",
		Name:        SkillAzureGale,
		Scope:       config.SkillScopeEnemy,
		TargetMode:  config.SkillTargetMulti,
		TargetCount: 4,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypeMagicalDamage,
			BaseAmount:   160,
			AttackRate:   1.02,
			LevelScaling: 18,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionCast,
			TargetEffect: config.VisualTornado,
		},
	})
	config.RegisterSkillLogicByName(SkillWhiteSlash, &config.SkillLogic{
		Sect:        "四象",
		Name:        SkillWhiteSlash,
		Scope:       config.SkillScopeEnemy,
		TargetMode:  config.SkillTargetMulti,
		TargetCount: 3,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypePhysicalDamage,
			BaseAmount:   210,
			AttackRate:   1.22,
			LevelScaling: 24,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionCast,
			TargetEffect: config.VisualBlade,
		},
	})
	config.RegisterSkillLogicByName(SkillWhiteFang, &config.SkillLogic{
		Sect:        "四象",
		Name:        SkillWhiteFang,
		Scope:       config.SkillScopeEnemy,
		TargetMode:  config.SkillTargetSingle,
		TargetCount: 1,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypePhysicalDamage,
			BaseAmount:   260,
			AttackRate:   1.38,
			LevelScaling: 26,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionDash,
			TargetEffect: config.VisualYellowSlash,
		},
	})
	config.RegisterSkillLogicByName(SkillVermilionFlame, &config.SkillLogic{
		Sect:        "四象",
		Name:        SkillVermilionFlame,
		Scope:       config.SkillScopeEnemy,
		TargetMode:  config.SkillTargetAll,
		TargetCount: 10,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypeMagicalDamage,
			BaseAmount:   190,
			AttackRate:   1.04,
			LevelScaling: 22,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionCast,
			TargetEffect: config.VisualFirePillars,
		},
	})
	config.RegisterSkillLogicByName(SkillVermilionHeal, &config.SkillLogic{
		Sect:        "四象",
		Name:        SkillVermilionHeal,
		Scope:       config.SkillScopeAlly,
		TargetMode:  config.SkillTargetMulti,
		TargetCount: 3,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypeHealHP,
			BaseAmount:   2000,
			AttackRate:   2.2,
			LevelScaling: 30,
			Variance:     0.04,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionCast,
			TargetEffect: config.VisualHealCross,
		},
	})
	config.RegisterSkillLogicByName(SkillBlackWave, &config.SkillLogic{
		Sect:        "四象",
		Name:        SkillBlackWave,
		Scope:       config.SkillScopeEnemy,
		TargetMode:  config.SkillTargetMulti,
		TargetCount: 5,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypeMagicalDamage,
			BaseAmount:   170,
			AttackRate:   1.05,
			LevelScaling: 20,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionCast,
			TargetEffect: config.VisualWaterfall,
		},
	})
	config.RegisterSkillLogicByName(SkillBlackQuake, &config.SkillLogic{
		Sect:        "四象",
		Name:        SkillBlackQuake,
		Scope:       config.SkillScopeEnemy,
		TargetMode:  config.SkillTargetAll,
		TargetCount: 10,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypePhysicalDamage,
			BaseAmount:   180,
			AttackRate:   0.98,
			LevelScaling: 18,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionCast,
			TargetEffect: config.VisualBoulders,
		},
	})
	config.RegisterSkillLogicByName(SkillSovereignVoid, &config.SkillLogic{
		Sect:        "四象",
		Name:        SkillSovereignVoid,
		Scope:       config.SkillScopeEnemy,
		TargetMode:  config.SkillTargetAll,
		TargetCount: 10,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypeMagicalDamage,
			BaseAmount:   240,
			AttackRate:   1.10,
			LevelScaling: 24,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionCast,
			TargetEffect: config.VisualPurpleStar,
		},
	})
	config.RegisterSkillLogicByName(SkillHeartDemonSlash, &config.SkillLogic{
		Sect:        "四象",
		Name:        SkillHeartDemonSlash,
		Scope:       config.SkillScopeEnemy,
		TargetMode:  config.SkillTargetMulti,
		TargetCount: 5,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypePhysicalDamage,
			BaseAmount:   230,
			AttackRate:   1.20,
			LevelScaling: 26,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionCast,
			TargetEffect: config.VisualFlySwords,
		},
	})
	config.RegisterSkillLogicByName(SkillHeartDemonFlame, &config.SkillLogic{
		Sect:        "四象",
		Name:        SkillHeartDemonFlame,
		Scope:       config.SkillScopeEnemy,
		TargetMode:  config.SkillTargetAll,
		TargetCount: 10,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypeMagicalDamage,
			BaseAmount:   240,
			AttackRate:   1.12,
			LevelScaling: 26,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionCast,
			TargetEffect: config.VisualFirework,
		},
	})
}

func init() {
	fuben.Register(fuben.Meta{
		ID:             FubenID,
		Name:           FubenName,
		EntryNPCID:     EntryNPCID,
		MinTeamMembers: MinTeamMembers,
		Description:    "四象封印箱庭秘境，可自由破印或直挑九天幻尊，赢取霓裳灵晶。",
	})
	registerSkills()
}

var (
	randMu   sync.RWMutex
	randIntn = rand.Intn
)

// SetRandIntnForTest 替换灵匣暴击等随机源并返回恢复函数（测试用）
func SetRandIntnForTest(fn func(int) int) func() {
	randMu.Lock()
	prev := randIntn
	if fn != nil {
		randIntn = fn
	} else {
		randIntn = rand.Intn
	}
	randMu.Unlock()
	return func() {
		randMu.Lock()
		randIntn = prev
		randMu.Unlock()
	}
}

func rollIntn(n int) int {
	if n <= 1 {
		return 0
	}
	randMu.RLock()
	fn := randIntn
	randMu.RUnlock()
	if fn == nil {
		return rand.Intn(n)
	}
	v := fn(n)
	if v < 0 {
		return 0
	}
	if v >= n {
		return n - 1
	}
	return v
}

func normalizeAvgLevel(avgLevel ...int16) int16 {
	if len(avgLevel) == 0 || avgLevel[0] <= 0 {
		return DefaultAvgLevel
	}
	if avgLevel[0] > 120 {
		return 120
	}
	return avgLevel[0]
}

// EntityIDBase 按实例地图编号计算太虚四象阵 NPC 实体编号起始值
func EntityIDBase(mapID int32) int32 {
	offset := mapID - fuben.InstanceMapIDBase
	if offset < 1 {
		offset = 1
	}
	slot := (offset - 1) % npcEntityIDWrap
	return npcEntityIDStart + slot*npcEntityIDStride
}

func clampInt32(v int64) int32 {
	if v < 1 {
		return 1
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}

func clampInt16(v int64, maxVal int64) int16 {
	if v < 1 {
		return 1
	}
	if v > maxVal {
		return int16(maxVal)
	}
	return int16(v)
}

func scaleInt32(base int32, factor float64) int32 {
	return clampInt32(int64(math.Round(float64(base) * factor)))
}

func scaleInt16(base int16, factor float64, maxVal int64) int16 {
	return clampInt16(int64(math.Round(float64(base)*factor)), maxVal)
}

// CalcBaseStats 按队伍平均等级计算阵内各类怪物的基准属性，按五人满级高战队伍标定
func CalcBaseStats(avgLevel int16) BaseStats {
	avg := normalizeAvgLevel(avgLevel)
	lv := int64(avg)

	t := float64(avg) / 120.0
	curve := 0.08 + 0.92*t*t

	bossHP := scaleInt32(1400000, curve)
	guardianHP := scaleInt32(750000, curve)
	subBossHP := scaleInt32(450000, curve)
	minionHP := scaleInt32(220000, curve)

	bossAtk := scaleInt32(22000, curve)
	guardianAtk := scaleInt32(18500, curve)
	subBossAtk := scaleInt32(16500, curve)
	minionAtk := scaleInt32(14000, curve)

	bossDef := scaleInt32(14500, curve)
	guardianDef := scaleInt32(13000, curve)
	subBossDef := scaleInt32(12000, curve)
	minionDef := scaleInt32(10500, curve)

	bossSpeedBonus := int64(math.Round(200.0 * t * t))
	minionSpeedBonus := int64(math.Round(120.0 * t * t))

	return BaseStats{
		AvgLevel:    avg,
		Level:       clampInt16(lv+2, 120),
		BossHP:      bossHP,
		GuardianHP:  guardianHP,
		SubBossHP:   subBossHP,
		MinionHP:    minionHP,
		BossAtk:     bossAtk,
		GuardianAtk: guardianAtk,
		SubBossAtk:  subBossAtk,
		MinionAtk:   minionAtk,
		BossDef:     bossDef,
		GuardianDef: guardianDef,
		SubBossDef:  subBossDef,
		MinionDef:   minionDef,
		BossSpeed:   clampInt16(80+lv*2+bossSpeedBonus, 5000),
		MinionSpeed: clampInt16(60+lv*2+minionSpeedBonus, 4500),
	}
}

// BuildInitialEntities 构造太虚四象阵开局所需的秘境仙使、四象灵将与九天幻尊
func BuildInitialEntities(idBase int32) (map[int32]*Entity, []int32) {
	list := []*Entity{
		{
			ID:            idBase + int32(EntityGuide),
			Kind:          EntityGuide,
			Name:          "秘境仙使",
			Title:         "太虚引路灵仙",
			MapModelID:    guideModelID,
			BattleModelID: guideModelID,
			X:             tw_map.SixiangGuideX,
			Y:             tw_map.SixiangGuideY,
		},
		{
			ID:            idBase + int32(EntityAzureDragon),
			Kind:          EntityAzureDragon,
			Name:          "青龙星将",
			Title:         "东苍雷尊",
			MapModelID:    azureModelID,
			BattleModelID: azureBattleID,
			X:             tw_map.SixiangAzureX,
			Y:             tw_map.SixiangAzureY,
		},
		{
			ID:            idBase + int32(EntityWhiteTiger),
			Kind:          EntityWhiteTiger,
			Name:          "白虎星将",
			Title:         "西肃剑煞",
			MapModelID:    whiteModelID,
			BattleModelID: whiteBattleID,
			X:             tw_map.SixiangWhiteX,
			Y:             tw_map.SixiangWhiteY,
		},
		{
			ID:            idBase + int32(EntityVermilionBird),
			Kind:          EntityVermilionBird,
			Name:          "朱雀星将",
			Title:         "南离炎灵",
			MapModelID:    vermilionModelID,
			BattleModelID: vermilionBattleID,
			X:             tw_map.SixiangVermilionX,
			Y:             tw_map.SixiangVermilionY,
		},
		{
			ID:            idBase + int32(EntityBlackTortoise),
			Kind:          EntityBlackTortoise,
			Name:          "玄武星将",
			Title:         "北冥磐尊",
			MapModelID:    blackModelID,
			BattleModelID: blackBattleID,
			X:             tw_map.SixiangBlackX,
			Y:             tw_map.SixiangBlackY,
		},
		{
			ID:            idBase + int32(EntityFinalBoss),
			Kind:          EntityFinalBoss,
			Name:          "九天幻尊",
			Title:         "太虚主宰",
			MapModelID:    finalBossModelID,
			BattleModelID: finalBossBattleID,
			X:             tw_map.SixiangCenterBossX,
			Y:             tw_map.SixiangCenterBossY,
		},
	}

	entities := make(map[int32]*Entity, len(list))
	order := make([]int32, 0, len(list))
	for _, ent := range list {
		entities[ent.ID] = ent
		order = append(order, ent.ID)
	}
	return entities, order
}

func applyBlessingToEnemyStats(spec *fuben.EnemySpec, healStacks, furyStacks, greedStacks int) {
	if spec == nil {
		return
	}
	atkMult := 1.0
	defMult := 1.0
	hpMult := 1.0

	if healStacks > 0 {
		red := 0.12 * float64(healStacks)
		if red > 0.36 {
			red = 0.36
		}
		atkMult *= 1.0 - red
	}
	if furyStacks > 0 {
		defRed := 0.15 * float64(furyStacks)
		if defRed > 0.45 {
			defRed = 0.45
		}
		hpRed := 0.10 * float64(furyStacks)
		if hpRed > 0.30 {
			hpRed = 0.30
		}
		defMult *= 1.0 - defRed
		hpMult *= 1.0 - hpRed
		atkMult *= 1.0 + 0.12*float64(furyStacks)
	}
	if greedStacks > 0 {
		boost := 1.0 + 0.15*float64(greedStacks)
		hpMult *= boost
		atkMult *= boost
		defMult *= boost
	}

	spec.MaxHP = scaleInt32(spec.MaxHP, hpMult)
	spec.HP = spec.MaxHP
	spec.PhysAtk = scaleInt32(spec.PhysAtk, atkMult)
	spec.MagAtk = scaleInt32(spec.MagAtk, atkMult)
	spec.PhysDef = scaleInt32(spec.PhysDef, defMult)
	spec.MagDef = scaleInt32(spec.MagDef, defMult)
}

func buildAttendantSpec(unitID, npcID int32, pos int16, name, title string, base BaseStats, hpMult, atkMult, defMult float64, skills []string) fuben.EnemySpec {
	hp := scaleInt32(base.MinionHP, hpMult)
	atk := scaleInt32(base.MinionAtk, atkMult)
	def := scaleInt32(base.MinionDef, defMult)
	firstSkill := ""
	castChance := 0.0
	if len(skills) > 0 {
		firstSkill = skills[0]
		castChance = 0.55
	}
	return fuben.EnemySpec{
		ID:              unitID,
		NPCID:           npcID,
		Position:        pos,
		Name:            name,
		Title:           title,
		Level:           base.Level,
		Sect:            41,
		ModelID:         attendantModelID,
		HP:              hp,
		MaxHP:           hp,
		MP:              800,
		MaxMP:           800,
		PhysAtk:         atk,
		MagAtk:          atk,
		PhysDef:         def,
		MagDef:          def,
		Speed:           base.MinionSpeed,
		SkillName:       firstSkill,
		SkillNames:      skills,
		SkillCastChance: castChance,
	}
}

func buildCoBossSpec(unitID, npcID int32, pos int16, name, title string, modelID int32, base BaseStats, hpMult, physAtkMult, magAtkMult, defMult, spdMult float64, skills []string, castChance float64) fuben.EnemySpec {
	hp := scaleInt32(base.SubBossHP, hpMult)
	firstSkill := ""
	if len(skills) > 0 {
		firstSkill = skills[0]
	}
	if castChance <= 0 && len(skills) > 0 {
		castChance = 0.72
	}
	return fuben.EnemySpec{
		ID:              unitID,
		NPCID:           npcID,
		Position:        pos,
		Name:            name,
		Title:           title,
		Level:           base.Level,
		Sect:            41,
		ModelID:         modelID,
		HP:              hp,
		MaxHP:           hp,
		MP:              2800,
		MaxMP:           2800,
		PhysAtk:         scaleInt32(base.SubBossAtk, physAtkMult),
		MagAtk:          scaleInt32(base.SubBossAtk, magAtkMult),
		PhysDef:         scaleInt32(base.SubBossDef, defMult),
		MagDef:          scaleInt32(base.SubBossDef, defMult),
		Speed:           scaleInt16(base.BossSpeed, spdMult, 5000),
		SkillName:       firstSkill,
		SkillNames:      skills,
		SkillCastChance: castChance,
	}
}

// BuildBattleSpecs 根据当前封印与赐福状态构造多首领协同的敌方战斗阵容规格
func BuildBattleSpecs(inst *Instance, entity *Entity, unitIDBase int32) []fuben.EnemySpec {
	if entity == nil {
		return nil
	}
	avgLevel := DefaultAvgLevel
	healStacks, furyStacks, greedStacks := 0, 0, 0
	var activeSeals []EntityKind
	if inst != nil {
		avgLevel = inst.AvgLevel
		healStacks = inst.HealStacks
		furyStacks = inst.FuryStacks
		greedStacks = inst.GreedStacks
		activeSeals = inst.ActiveSeals()
	}
	base := CalcBaseStats(avgLevel)
	modelID := entity.BattleModelID
	if modelID <= 0 {
		modelID = finalBossBattleID
	}

	var enemies []fuben.EnemySpec
	nextID := unitIDBase
	allocID := func() int32 {
		id := nextID
		nextID++
		return id
	}

	switch entity.Kind {
	case EntityAzureDragon:
		main := fuben.EnemySpec{
			ID:              allocID(),
			NPCID:           entity.ID,
			Position:        6,
			Name:            entity.Name,
			Title:           entity.Title,
			Level:           base.Level,
			Sect:            41,
			ModelID:         modelID,
			HP:              base.GuardianHP,
			MaxHP:           base.GuardianHP,
			MP:              3000,
			MaxMP:           3000,
			PhysAtk:         scaleInt32(base.GuardianAtk, 0.90),
			MagAtk:          scaleInt32(base.GuardianAtk, 1.15),
			PhysDef:         base.GuardianDef,
			MagDef:          base.GuardianDef,
			Speed:           scaleInt16(base.BossSpeed, 1.25, 5000),
			SkillName:       SkillAzureThunder,
			SkillNames:      []string{SkillAzureThunder, SkillAzureGale},
			SkillCastChance: bossSkillCastChance,
		}
		enemies = append(enemies,
			main,
			buildCoBossSpec(allocID(), entity.ID, 7, "巽风雷使", "东苍副帅", vermilionBattleID, base, 1.0, 0.85, 1.12, 0.95, 1.20, []string{SkillAzureGale, SkillAzureThunder}, 0.74),
			buildCoBossSpec(allocID(), entity.ID, 8, "沧溟电尊", "东苍雷将", whiteBattleID, base, 1.05, 0.85, 1.08, 1.0, 1.10, []string{SkillAzureThunder}, 0.72),
		)
		for i := 0; i < 3; i++ {
			enemies = append(enemies, buildAttendantSpec(allocID(), entity.ID, int16(i+1), "青雷灵侍", "东苍护法", base, 0.95, 1.0, 0.9, []string{SkillAzureGale}))
		}

	case EntityWhiteTiger:
		main := fuben.EnemySpec{
			ID:              allocID(),
			NPCID:           entity.ID,
			Position:        6,
			Name:            entity.Name,
			Title:           entity.Title,
			Level:           base.Level,
			Sect:            41,
			ModelID:         modelID,
			HP:              base.GuardianHP,
			MaxHP:           base.GuardianHP,
			MP:              3000,
			MaxMP:           3000,
			PhysAtk:         scaleInt32(base.GuardianAtk, 1.30),
			MagAtk:          scaleInt32(base.GuardianAtk, 0.85),
			PhysDef:         scaleInt32(base.GuardianDef, 0.95),
			MagDef:          scaleInt32(base.GuardianDef, 0.92),
			Speed:           scaleInt16(base.BossSpeed, 1.10, 5000),
			SkillName:       SkillWhiteSlash,
			SkillNames:      []string{SkillWhiteSlash, SkillWhiteFang},
			SkillCastChance: bossSkillCastChance,
		}
		enemies = append(enemies,
			main,
			buildCoBossSpec(allocID(), entity.ID, 7, "破军剑魔", "西肃副帅", azureBattleID, base, 1.0, 1.22, 0.80, 0.92, 1.08, []string{SkillWhiteSlash}, 0.75),
			buildCoBossSpec(allocID(), entity.ID, 8, "血煞战狂", "西肃狂将", blackBattleID, base, 1.08, 1.28, 0.80, 0.95, 1.02, []string{SkillWhiteFang}, 0.75),
		)
		for i := 0; i < 3; i++ {
			enemies = append(enemies, buildAttendantSpec(allocID(), entity.ID, int16(i+1), "庚金剑侍", "西肃护法", base, 0.92, 1.12, 0.88, []string{SkillWhiteFang}))
		}

	case EntityVermilionBird:
		main := fuben.EnemySpec{
			ID:              allocID(),
			NPCID:           entity.ID,
			Position:        6,
			Name:            entity.Name,
			Title:           entity.Title,
			Level:           base.Level,
			Sect:            41,
			ModelID:         modelID,
			HP:              scaleInt32(base.GuardianHP, 1.05),
			MaxHP:           scaleInt32(base.GuardianHP, 1.05),
			MP:              3400,
			MaxMP:           3400,
			PhysAtk:         scaleInt32(base.GuardianAtk, 0.90),
			MagAtk:          scaleInt32(base.GuardianAtk, 1.15),
			PhysDef:         base.GuardianDef,
			MagDef:          base.GuardianDef,
			Speed:           scaleInt16(base.BossSpeed, 1.05, 5000),
			SkillName:       SkillVermilionFlame,
			SkillNames:      []string{SkillVermilionFlame, SkillVermilionHeal},
			SkillCastChance: bossSkillCastChance,
		}
		enemies = append(enemies,
			main,
			buildCoBossSpec(allocID(), entity.ID, 7, "赤炎圣女", "南离司命", whiteBattleID, base, 1.0, 0.85, 1.08, 1.0, 1.05, []string{SkillVermilionHeal, SkillVermilionFlame}, 0.80),
			buildCoBossSpec(allocID(), entity.ID, 8, "焚天炎尊", "南离炎帅", azureBattleID, base, 1.05, 0.88, 1.18, 0.96, 1.02, []string{SkillVermilionFlame}, 0.76),
		)
		for i := 0; i < 3; i++ {
			enemies = append(enemies, buildAttendantSpec(allocID(), entity.ID, int16(i+1), "焚天雀影", "南离护法", base, 0.92, 1.05, 0.90, []string{SkillVermilionFlame}))
		}

	case EntityBlackTortoise:
		main := fuben.EnemySpec{
			ID:              allocID(),
			NPCID:           entity.ID,
			Position:        6,
			Name:            entity.Name,
			Title:           entity.Title,
			Level:           base.Level,
			Sect:            41,
			ModelID:         modelID,
			HP:              scaleInt32(base.GuardianHP, 1.25),
			MaxHP:           scaleInt32(base.GuardianHP, 1.25),
			MP:              3000,
			MaxMP:           3000,
			PhysAtk:         scaleInt32(base.GuardianAtk, 0.92),
			MagAtk:          scaleInt32(base.GuardianAtk, 0.98),
			PhysDef:         scaleInt32(base.GuardianDef, 1.32),
			MagDef:          scaleInt32(base.GuardianDef, 1.32),
			Speed:           scaleInt16(base.BossSpeed, 0.92, 5000),
			SkillName:       SkillBlackWave,
			SkillNames:      []string{SkillBlackWave, SkillBlackQuake},
			SkillCastChance: bossSkillCastChance,
		}
		enemies = append(enemies,
			main,
			buildCoBossSpec(allocID(), entity.ID, 7, "镇岳巨灵", "北冥重将", azureBattleID, base, 1.18, 1.05, 0.85, 1.25, 0.88, []string{SkillBlackQuake}, 0.74),
			buildCoBossSpec(allocID(), entity.ID, 8, "玄冥水君", "北冥水帅", vermilionBattleID, base, 1.12, 0.85, 1.08, 1.20, 0.95, []string{SkillBlackWave}, 0.74),
		)
		for i := 0; i < 3; i++ {
			enemies = append(enemies, buildAttendantSpec(allocID(), entity.ID, int16(i+1), "玄溟盾卫", "北冥护法", base, 1.15, 0.88, 1.25, []string{SkillBlackQuake}))
		}

	case EntityFinalBoss:
		hp := base.BossHP
		physAtk := base.BossAtk
		magAtk := base.BossAtk
		physDef := base.BossDef
		magDef := base.BossDef
		speed := base.BossSpeed
		skillNames := []string{SkillSovereignVoid}

		for _, seal := range activeSeals {
			switch seal {
			case EntityAzureDragon:
				speed = scaleInt16(speed, 1.40, 5000)
				magAtk = scaleInt32(magAtk, 1.30)
				skillNames = append(skillNames, SkillAzureThunder)
			case EntityWhiteTiger:
				physAtk = scaleInt32(physAtk, 1.35)
				skillNames = append(skillNames, SkillWhiteSlash)
			case EntityVermilionBird:
				hp = scaleInt32(hp, 1.50)
				skillNames = append(skillNames, SkillVermilionFlame, SkillVermilionHeal)
			case EntityBlackTortoise:
				physDef = scaleInt32(physDef, 1.45)
				magDef = scaleInt32(magDef, 1.45)
				skillNames = append(skillNames, SkillBlackWave)
			}
		}

		main := fuben.EnemySpec{
			ID:              allocID(),
			NPCID:           entity.ID,
			Position:        6,
			Name:            entity.Name,
			Title:           entity.Title,
			Level:           base.Level,
			Sect:            41,
			ModelID:         modelID,
			HP:              hp,
			MaxHP:           hp,
			MP:              5000,
			MaxMP:           5000,
			PhysAtk:         physAtk,
			MagAtk:          magAtk,
			PhysDef:         physDef,
			MagDef:          magDef,
			Speed:           speed,
			SkillName:       skillNames[0],
			SkillNames:      skillNames,
			SkillCastChance: 0.84,
		}
		enemies = append(enemies, main)

		nextFrontPos := int16(7)
		coBossCount := 0
		for _, seal := range activeSeals {
			if nextFrontPos > 10 {
				break
			}
			switch seal {
			case EntityAzureDragon:
				enemies = append(enemies, buildCoBossSpec(allocID(), entity.ID, nextFrontPos, "青龙真灵", "四象印灵", azureBattleID, base, 1.25, 0.90, 1.20, 1.0, 1.28, []string{SkillAzureThunder, SkillAzureGale}, 0.78))
			case EntityWhiteTiger:
				enemies = append(enemies, buildCoBossSpec(allocID(), entity.ID, nextFrontPos, "白虎真灵", "四象印灵", whiteBattleID, base, 1.25, 1.28, 0.85, 0.98, 1.10, []string{SkillWhiteSlash, SkillWhiteFang}, 0.78))
			case EntityVermilionBird:
				enemies = append(enemies, buildCoBossSpec(allocID(), entity.ID, nextFrontPos, "朱雀真灵", "四象印灵", vermilionBattleID, base, 1.25, 0.88, 1.18, 1.0, 1.06, []string{SkillVermilionFlame, SkillVermilionHeal}, 0.82))
			case EntityBlackTortoise:
				enemies = append(enemies, buildCoBossSpec(allocID(), entity.ID, nextFrontPos, "玄武真灵", "四象印灵", blackBattleID, base, 1.55, 0.90, 0.96, 1.40, 0.94, []string{SkillBlackWave, SkillBlackQuake}, 0.78))
			}
			nextFrontPos++
			coBossCount++
		}

		// 若破印较多导致协同真灵不足两位，补齐太虚左右使保证终局仍为多首领阵型
		if coBossCount < 2 {
			enemies = append(enemies, buildCoBossSpec(allocID(), entity.ID, nextFrontPos, "太虚左使", "幻尊护法", vermilionBattleID, base, 1.05, 1.0, 1.12, 1.02, 1.06, []string{SkillSovereignVoid, SkillAzureGale}, 0.76))
			nextFrontPos++
			coBossCount++
		}
		if coBossCount < 2 {
			enemies = append(enemies, buildCoBossSpec(allocID(), entity.ID, nextFrontPos, "太虚右使", "幻尊护法", whiteBattleID, base, 1.05, 1.15, 0.95, 1.02, 1.04, []string{SkillWhiteSlash, SkillBlackQuake}, 0.76))
			nextFrontPos++
		}

		for i := 0; i < 3; i++ {
			enemies = append(enemies, buildAttendantSpec(allocID(), entity.ID, int16(i+1), "太虚护法", "幻尊近卫", base, 1.10, 1.0, 1.05, []string{SkillSovereignVoid}))
		}

	case EntityHeartDemon:
		main := fuben.EnemySpec{
			ID:              allocID(),
			NPCID:           entity.ID,
			Position:        6,
			Name:            entity.Name,
			Title:           entity.Title,
			Level:           clampInt16(int64(base.Level)+2, 120),
			Sect:            41,
			ModelID:         modelID,
			HP:              scaleInt32(base.BossHP, 1.25),
			MaxHP:           scaleInt32(base.BossHP, 1.25),
			MP:              4000,
			MaxMP:           4000,
			PhysAtk:         scaleInt32(base.BossAtk, 1.18),
			MagAtk:          scaleInt32(base.BossAtk, 1.18),
			PhysDef:         scaleInt32(base.BossDef, 1.10),
			MagDef:          scaleInt32(base.BossDef, 1.10),
			Speed:           scaleInt16(base.BossSpeed, 1.15, 5000),
			SkillName:       SkillHeartDemonSlash,
			SkillNames:      []string{SkillHeartDemonSlash, SkillHeartDemonFlame},
			SkillCastChance: 0.85,
		}
		enemies = append(enemies,
			main,
			buildCoBossSpec(allocID(), entity.ID, 7, "贪嗔魔尊", "心魔左使", azureBattleID, base, 1.20, 1.18, 1.05, 1.08, 1.10, []string{SkillHeartDemonSlash, SkillWhiteSlash}, 0.78),
			buildCoBossSpec(allocID(), entity.ID, 8, "业火魔君", "心魔右使", blackBattleID, base, 1.20, 0.95, 1.20, 1.06, 1.06, []string{SkillHeartDemonFlame, SkillVermilionFlame}, 0.78),
			buildCoBossSpec(allocID(), entity.ID, 9, "幽冥医煞", "心魔司命", whiteBattleID, base, 1.20, 0.90, 1.10, 1.05, 1.04, []string{SkillVermilionHeal, SkillHeartDemonFlame}, 0.82),
		)
		for i := 0; i < 3; i++ {
			enemies = append(enemies, buildAttendantSpec(allocID(), entity.ID, int16(i+1), "幻魇残影", "心魔随侍", base, 1.05, 1.12, 0.98, []string{SkillHeartDemonFlame}))
		}
	}

	for i := range enemies {
		applyBlessingToEnemyStats(&enemies[i], healStacks, furyStacks, greedStacks)
	}
	return enemies
}

// BuildNPCDef 为战斗日志与数值奖励构建临时 NPC 定义
func BuildNPCDef(ent *Entity, avgLevel int16, remainingSeals int) *npc.Definition {
	if ent == nil {
		return nil
	}
	base := CalcBaseStats(avgLevel)
	winExp := int64(2200)
	winSilver := int64(5000)
	winCult := int32(260)
	hp := base.GuardianHP

	switch ent.Kind {
	case EntityFinalBoss:
		mult := SealDropMultiplier(remainingSeals)
		winExp = int64(math.Round(6000 * mult))
		winSilver = int64(math.Round(15000 * mult))
		winCult = int32(math.Round(700 * mult))
		hp = base.BossHP
	case EntityHeartDemon:
		winExp = 9000
		winSilver = 24000
		winCult = 1000
		hp = scaleInt32(base.BossHP, 1.15)
	}

	return &npc.Definition{
		ID:       ent.ID,
		Name:     ent.Name,
		Title:    ent.Title,
		ModelID:  ent.MapModelID,
		Category: npc.CategoryBattle,
		Stats: npc.CombatStats{
			Level: base.Level,
			HP:    hp,
			MaxHP: hp,
		},
		Battle: &npc.BattleConfig{
			BattleType:     FubenName,
			WinExp:         winExp,
			WinSilver:      winSilver,
			WinCultivation: winCult,
			DefeatMessage:  fmt.Sprintf("成功击败【%s】！", ent.Name),
		},
	}
}

// SealDropMultiplier 返回保留指定数量封印时挑战九天幻尊的收益倍率
func SealDropMultiplier(remainingSeals int) float64 {
	switch {
	case remainingSeals <= 0:
		return 1.0
	case remainingSeals == 1:
		return 1.5
	case remainingSeals == 2:
		return 2.2
	case remainingSeals == 3:
		return 3.0
	default:
		return 4.0
	}
}

func greedMultiplier(greedStacks int) float64 {
	if greedStacks <= 0 {
		return 1.0
	}
	return 1.0 + 0.5*float64(greedStacks)
}

func crystalDrop(count int32) []fuben.DropItem {
	if count <= 0 {
		return nil
	}
	return []fuben.DropItem{
		{
			TemplateID: config.CostumeReforgeCrystalID,
			Name:       config.CostumeReforgeCrystalName,
			Count:      count,
			IsBind:     false,
		},
	}
}

// RollGuardianDrops 计算击败一位四象护阵灵将的霓裳灵晶掉落
func RollGuardianDrops(greedStacks int) []fuben.DropItem {
	cnt := int32(math.Round(2.0 * greedMultiplier(greedStacks)))
	return crystalDrop(cnt)
}

// RollFinalBossDrops 计算击败九天幻尊时按留印与天机贪婪层数缩放的霓裳灵晶掉落
func RollFinalBossDrops(remainingSeals, greedStacks int) []fuben.DropItem {
	cnt := int32(math.Round(5.0 * SealDropMultiplier(remainingSeals) * greedMultiplier(greedStacks)))
	return crystalDrop(cnt)
}

// RollHeartDemonDrops 计算击败隐藏首领太虚心魔的霓裳灵晶掉落
func RollHeartDemonDrops(greedStacks int) []fuben.DropItem {
	cnt := int32(math.Round(6.0 * greedMultiplier(greedStacks)))
	return crystalDrop(cnt)
}

// RollChestDrops 计算开启太虚灵匣获得的霓裳灵晶数量及暴击倍数
func RollChestDrops(greedStacks int) (count int32, critMult int) {
	base := int32(math.Round(3.0 * greedMultiplier(greedStacks)))
	roll := rollIntn(100)
	switch {
	case roll < 65:
		critMult = 1
	case roll < 90:
		critMult = 2
	default:
		critMult = 3
	}
	return base * int32(critMult), critMult
}
