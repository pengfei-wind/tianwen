package config

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SkillScope 技能作用阵营
type SkillScope int

const (
	SkillScopeEnemy SkillScope = 1 // 敌方目标
	SkillScopeAlly  SkillScope = 2 // 友方目标
	SkillScopeSelf  SkillScope = 3 // 施法者自身
)

// SkillTargetMode 技能目标选择模式
type SkillTargetMode int

const (
	SkillTargetSingle SkillTargetMode = 1 // 单体
	SkillTargetMulti  SkillTargetMode = 2 // 多目标
	SkillTargetAll    SkillTargetMode = 3 // 全体存活目标
	SkillTargetRandom SkillTargetMode = 4 // 随机目标
)

// SkillEffectType 技能结算类型
type SkillEffectType int

const (
	EffectTypePhysicalDamage SkillEffectType = 1 // 物理伤害
	EffectTypeMagicalDamage  SkillEffectType = 2 // 法术伤害
	EffectTypeHealHP         SkillEffectType = 3 // 气血恢复
	EffectTypeHealMP         SkillEffectType = 4 // 法力恢复
	EffectTypeTrueDamage     SkillEffectType = 5 // 真实伤害
)

const (
	SkillMotionDash int32 = 1  // 冲刺出招
	SkillMotionCast int32 = 99 // 原地施法
)

const (
	VisualBurst       int32 = 201000 // 星爆
	VisualYellowSlash int32 = 201002 // 黄斩
	VisualHeal        int32 = 205000 // 葫芦加血
	VisualHealFlash   int32 = 205001 // 葫芦闪光
	VisualHealCross   int32 = 207002 // 绿色加号回血
	VisualFireGround  int32 = 206002 // 地面火爆
	VisualFirePillar  int32 = 206003 // 火柱
	VisualFirePillars int32 = 206004 // 三火柱
	VisualFirework    int32 = 206005 // 烟花爆
	VisualWeizhen     int32 = 201009 // 威震四方
	VisualIceThrust   int32 = 207004 // 冰剑突刺
	VisualFlySwords   int32 = 207005 // 飞剑四散
	VisualCrescent    int32 = 207010 // 新月星芒
	VisualBlade       int32 = 207011 // 弧斩刀光
	VisualTaiji       int32 = 207017 // 太极
	VisualLightning   int32 = 208000 // 落雷
	VisualTornado     int32 = 208001 // 龙卷
	VisualWaterfall   int32 = 208002 // 水瀑
	VisualRockFall    int32 = 209000 // 落石
	VisualBoulders    int32 = 209003 // 巨石轰击
	VisualPurpleStar  int32 = 209004 // 紫星阵
	VisualIceCones    int32 = 209007 // 冰锥突起
	VisualColorRain   int32 = 209019 // 彩雨箭
	VisualThreeArrows int32 = 201003 // 毒牙
	VisualBoomerang   int32 = 209023 // 回旋刃
	VisualGoldDragon  int32 = 209027 // 金龙卷
	VisualAegis       int32 = 216000 // 阵盘护盾
	VisualAegisStars  int32 = 216001 // 三星护体
	VisualHeart       int32 = 305000 // 红心恢复
	VisualSkull       int32 = 306000 // 牛头威慑
	VisualPoison      int32 = 307000 // 绿毒云
	VisualHalo        int32 = 309000 // 黄环光环
	// DotMarkDisplayVisual 持续伤害头顶毒标记状态编号（30 显示头顶紫色毒圈，不触发底部 3070000 绿毒雾）
	DotMarkDisplayVisual int32 = 30
)

// BuffType 增益或异常状态类型
type BuffType int

const (
	BuffTypeCustom           BuffType = 0
	BuffTypeDamageBonus      BuffType = 1  // 全伤害提升百分比
	BuffTypeMagicalBonus     BuffType = 2  // 法术伤害提升百分比
	BuffTypePhysicalBonus    BuffType = 3  // 物理伤害提升百分比
	BuffTypeElementBonus     BuffType = 4  // 指定属性法伤加成
	BuffTypeDefenseBonus     BuffType = 5  // 减伤百分比
	BuffTypeCritRateBonus    BuffType = 6  // 暴击几率提升
	BuffTypeCritDamageBonus  BuffType = 7  // 暴击伤害倍率提升
	BuffTypeRegenHP          BuffType = 8  // 每回合回血
	BuffTypeRegenMP          BuffType = 9  // 每回合回蓝
	BuffTypeDotDamage        BuffType = 10 // 每回合持续掉血
	BuffTypeMagicalCritRate  BuffType = 11 // 法术暴击几率提升
	BuffTypePhysicalCritRate BuffType = 12 // 物理暴击几率提升
	BuffTypeFreeze           BuffType = 13 // 冰冻控制（客户端对应 3040000 冰晶光效）
	BuffTypeCounter          BuffType = 14 // 反击姿态
	BuffTypeCharm            BuffType = 15 // 魅惑控制（仅对敌方宠物生效，客户端对应红心特效 3050000 与头顶状态 44）
	BuffTypeMaxHPWeaken      BuffType = 16 // 最大生命临时削减虚弱（到期恢复）
	BuffTypeSpeedMod         BuffType = 17 // 速度增减状态
	BuffTypeMagicDamageHeal  BuffType = 18 // 受到法术伤害时按概率回复自身固定气血
	BuffTypeSleep            BuffType = 19 // 昏睡控制（客户端状态表现 43，受击苏醒）
	BuffTypeDefenseMod       BuffType = 20 // 物防与法防百分比增减状态
	BuffTypeAttackFollowUp   BuffType = 21 // 攻击敌方时按概率追加额外物理追击伤害
	BuffTypeRest             BuffType = 22 // 施法后休息状态，无法行动且不可驱散
)

// SkillDispelMode 净化或驱散技能的清除范围
type SkillDispelMode int

const (
	DispelModeNone               SkillDispelMode = 0
	DispelModeAll                SkillDispelMode = 1 // 清除全部可驱散负面状态
	DispelModeCategorizedOneEach SkillDispelMode = 2 // 法术、诅咒、毒性负面各至多清除 1 个
	DispelModeSealOnly           SkillDispelMode = 3 // 仅清除冰冻、昏睡、魅惑等封印控制状态
)

// BuffEffectStat 复合增益中的单个属性项
type BuffEffectStat struct {
	EffectKey         string // 属性关键字（如 法攻、法暴、减伤、回血）
	BaseValue         float64
	LevelGrowth       float64
	IsPercent         bool
	UsesLevelMinusOne bool // 是否按 level-1 计算成长
}

// Calc 按技能等级计算实际数值
func (s BuffEffectStat) Calc(level int32) float64 {
	if level < 1 {
		level = 1
	}
	lvlFactor := float64(level)
	if s.UsesLevelMinusOne {
		lvlFactor = float64(level - 1)
	}
	return s.BaseValue + s.LevelGrowth*lvlFactor
}

// SkillBuffConfig 技能附带的持续状态配置
type SkillBuffConfig struct {
	TargetSelf    bool
	Name          string
	BuffType      BuffType
	Element       string
	TargetSkills  []string // 受增益生效的技能列表
	Rate          float64  // 比例加成
	Value         int32    // 固定点数加成
	Duration      int
	SkipFirstTick bool   // 当回合施加后跳过本回合末首次结算，确保自下一回合起完整触发规定回合数
	IsPermanent   bool   // 是否常驻整场战斗
	Undispellable bool   // 是否免疫净化与驱散
	DisplayText   string // 头顶飘字文本
	DisplayVisual int32  // 头顶光效编号
	Effects       []BuffEffectStat
}

// SkillFormula 技能伤害与治疗数值公式
type SkillFormula struct {
	EffectType            SkillEffectType
	BaseAmount            int32
	AttackRate            float64
	TargetMaxHPRate       float64 // 按目标气血上限比例附加的治疗系数
	TargetMaxMPRate       float64 // 按目标法力上限比例附加的回蓝基础系数
	TargetMaxMPRateGrowth float64 // 按技能等级附加的法力上限回蓝系数（乘 level-1）
	TargetCurrentHPRate   float64 // 按目标当前气血比例附加的伤害系数
	LevelScaling          int32
	Variance              float64 // 浮动比例
	CanCrit               bool
	FixedAmount           bool // 固定按基础数值结算，不受暴击、增伤、强化与回复加成影响
}

// SkillVisuals 技能动作与特效配置
type SkillVisuals struct {
	ActionType     int32
	AttackerEffect int32
	TargetEffect   int32
}

// SkillLogic 技能战斗逻辑
type SkillLogic struct {
	Sect                    string
	ClientID                int32 // 客户端下发协议编号
	Name                    string
	Scope                   SkillScope
	TargetOwnPet            bool // 仅作用于施法者自身的出战宠物
	TargetEnemyPet          bool // 仅作用于敌方出战宠物
	TargetMode              SkillTargetMode
	TargetCount             int
	TargetCountFunc         func(level int32) int // 按技能等级动态计算目标数
	CostMP                  int32
	CostMaxHPRate           float64 // 施放时按自身最大生命值比例消耗气血
	MinHPRate               float64 // 施放所需最低当前生命值比例，低于该比例时置灰不可用并回退普攻
	RestAfterCastTurns      int     // 施放后自身进入休息状态的回合数
	CooldownTurns           int     // 冷却回合数，0 为无冷却
	AutoCastWithoutTarget   bool // 免选目标直接施放
	TargetKindOverride      int8 // 覆盖客户端目标交互模式 Kind
	Element                 string
	Formula                 SkillFormula
	HitRates                []float64 // 多段连击每段攻击系数，如双龙之箭为 [0.60, 0.45]
	HitBaseAmounts          []int32   // 多段连击每段基础威力，不足时取 Formula.BaseAmount
	HitLevelScalings        []int32   // 多段连击每段成长，不足时取 Formula.LevelScaling
	HitEffects              []int32   // 多段连击每段目标特效，未配置时取 Visuals.TargetEffect
	ContinuousMeleeCombo    bool      // 冲刺至目标身前原地连续普攻多段后再返回
	BreakGuardAfterFirstHit bool      // 多段连击首段后是否无视减伤与护卫
	SelectLowestHPPercent   bool      // 优先按当前生命值百分比升序选取目标（如冰心诀）
	IsRevive                bool            // 复活技能，允许选取倒地友方并触发起身复活
	ConsumeAllSP            bool            // 施放时消耗自身全部怒气（如乾坤妙法、明镜止水）
	IsDispel                bool            // 净化技能，清除友方目标身上的负面状态（如甘泽心法、如沐春风、自在逍遥）
	DispelMode              SkillDispelMode // 净化清除策略
	IsPassive               bool             // 纯被动技能（战斗主动列表隐藏，入战或受击生效）
	PassivePanelEffects     []BuffEffectStat // 纯被动技能习得后直接叠加到人物面板的属性项
	FallbackToNormalAttack  bool             // 配置未识别或无有效战斗效果，战斗中统一回退为普通攻击
	Buff                    *SkillBuffConfig
	ExtraBuffs              []*SkillBuffConfig // 除主状态外附加的独立持续状态
	Visuals                 SkillVisuals
}

// ShouldFallbackToNormalAttack 返回技能在战斗中是否应统一回退为普通攻击
func (s *SkillLogic) ShouldFallbackToNormalAttack() bool {
	if s == nil || s.IsPassive || s.FallbackToNormalAttack {
		return true
	}
	return s.Formula.EffectType == 0 && s.Buff == nil && !s.IsDispel
}

// CalcHPCost 按自身最大生命值计算技能需要消耗的气血点数
func (s *SkillLogic) CalcHPCost(maxHP int32) int32 {
	if s == nil || s.CostMaxHPRate <= 0 || maxHP <= 0 {
		return 0
	}
	cost := int32(math.Round(float64(maxHP) * s.CostMaxHPRate))
	if cost < 1 {
		return 1
	}
	return cost
}

// MeetsMinHPRequirement 返回当前气血是否满足技能最低生命值比例要求
func (s *SkillLogic) MeetsMinHPRequirement(hp, maxHP int32) bool {
	if s == nil || s.MinHPRate <= 0 || maxHP <= 0 {
		return true
	}
	minHP := int32(math.Ceil(float64(maxHP) * s.MinHPRate))
	return hp >= minHP
}

// CalcPassivePanelBonus 返回被动技能按等级直接叠加到人物面板的物攻、法攻与生命上限加成
func CalcPassivePanelBonus(skillName string, level int16) (physAtk, magAtk, maxHP int32) {
	if level <= 0 {
		return 0, 0, 0
	}
	logic := GetSkillLogic(skillName)
	if logic == nil || !logic.IsPassive || len(logic.PassivePanelEffects) == 0 {
		return 0, 0, 0
	}
	for _, eff := range logic.PassivePanelEffects {
		if eff.IsPercent {
			continue
		}
		v := int32(math.Round(eff.Calc(int32(level))))
		switch eff.EffectKey {
		case "物攻":
			physAtk += v
		case "法攻":
			magAtk += v
		case "生命上限":
			maxHP += v
		}
	}
	return physAtk, magAtk, maxHP
}

// MultiHitStepParams 返回多段连击第 hitIdx 段的攻击系数、基础威力、每级成长与受击目标特效编号
func (s *SkillLogic) MultiHitStepParams(hitIdx int) (rate float64, baseAmount int32, levelScaling int32, targetEffect int32) {
	if s == nil {
		return 0, 0, 0, 0
	}
	rate = s.Formula.AttackRate
	if hitIdx >= 0 && hitIdx < len(s.HitRates) && s.HitRates[hitIdx] > 0 {
		rate = s.HitRates[hitIdx]
	}
	baseAmount = s.Formula.BaseAmount
	if hitIdx >= 0 && hitIdx < len(s.HitBaseAmounts) {
		baseAmount = s.HitBaseAmounts[hitIdx]
	}
	levelScaling = s.Formula.LevelScaling
	if hitIdx >= 0 && hitIdx < len(s.HitLevelScalings) {
		levelScaling = s.HitLevelScalings[hitIdx]
	}
	targetEffect = s.Visuals.TargetEffect
	if hitIdx >= 0 && hitIdx < len(s.HitEffects) && s.HitEffects[hitIdx] > 0 {
		targetEffect = s.HitEffects[hitIdx]
	}
	return rate, baseAmount, levelScaling, targetEffect
}

// SkillConfigRow 对应 skills.csv 的单行配置
type SkillConfigRow struct {
	Sect                  string  `csv:"门派"`
	Name                  string  `csv:"技能名称"`
	TargetMode            string  `csv:"目标模式"`
	TargetCount           int     `csv:"目标人数"`
	Scope                 string  `csv:"作用对象"`
	EffectType            string  `csv:"伤害类型"`
	CostMP                int32   `csv:"消耗MP"`
	BaseAmount            int32   `csv:"基础威力"`
	AttackRate            float64 `csv:"加成系数"`
	LevelScaling          int32   `csv:"每级成长"`
	TargetEffect          int32   `csv:"特效编号"`
	TargetEffectStr       string
	BuffDisplayVisual     int32
	ActionType            string `csv:"施法动作"`
	BuffTarget            string `csv:"增益目标"`
	TargetSkills          string `csv:"作用技能"`
	BuffRateStr           string `csv:"增益加成"`
	BuffRate              float64
	BuffDurationStr       string `csv:"持续回合"`
	BuffDuration          int
	BuffText              string `csv:"增益飘字"`
	BuffName              string `csv:"增益名称"`
	BuffType              string `csv:"增益类型"` // 兼容旧表格列
	Tab                   string `csv:"页签"`   // Form 187 技能面板页签（门技、门修、通修、生活）
	Page                  int    `csv:"页码"`   // 面板内分页（从 0 开始）
	Slot                  int    `csv:"槽位"`   // 分页内行槽位（0~4）
	MaxLevel              int16  `csv:"等级上限"`
	IconID                int32  `csv:"图标编号"` // 客户端贴图编号（sheet/10000*100 + frame）
	CanToggle             bool   `csv:"常驻开关"` // 入战自动施放、不占回合
	DisplayName           string `csv:"显示别名"`
	SecondBaseAmountStr   string
	SecondBaseAmount      int32 `csv:"二段威力"`
	HasSecondBaseAmount   bool
	SecondAttackRateStr   string
	SecondAttackRate      float64 `csv:"二段系数"`
	SecondLevelScalingStr string
	SecondLevelScaling    int32 `csv:"二段成长"`
	HasSecondLevelScaling bool
	SecondTargetEffect    int32 `csv:"二段特效"`
	SecondTargetEffectStr string
	CasterEffect          int32 `csv:"起手特效"`
	CasterEffectStr       string
	CooldownTurns         int `csv:"冷却回合"`
	HasCooldownTurns      bool
}

type keyAliasInfo struct {
	canonical string
	aliases   []string
	isPercent bool
}

var effectKeyTable = []keyAliasInfo{
	{
		canonical: "法暴",
		aliases:   []string{"法术暴击率", "法术暴击几率", "法术暴击", "法暴率", "法暴"},
		isPercent: true,
	},
	{
		canonical: "法伤回血率",
		aliases:   []string{"法伤回血率", "法伤回血概率", "魔伤回血率", "法术受击回血率"},
		isPercent: true,
	},
	{
		canonical: "法伤回血",
		aliases:   []string{"法伤回血量", "法伤回血", "魔伤回血", "法术受击回血"},
		isPercent: false,
	},
	{
		canonical: "法伤",
		aliases:   []string{"法术伤害加成", "法术伤害", "法术加成", "法强加成", "全法伤害", "法伤", "法强"},
		isPercent: true,
	},
	{
		canonical: "全攻",
		aliases:   []string{"全攻", "双攻", "攻击降低", "降低攻击", "攻击力降低", "降低攻击力"},
		isPercent: true,
	},
	{
		canonical: "法攻",
		aliases:   []string{"法术攻击力", "法术攻击", "法攻点数", "法术点数", "法攻"},
		isPercent: false,
	},
	{
		canonical: "物暴",
		aliases:   []string{"物理暴击率", "物理暴击几率", "物理暴击", "物暴率", "物暴"},
		isPercent: true,
	},
	{
		canonical: "物伤",
		aliases:   []string{"物理伤害加成", "物理伤害", "物理加成", "物强加成", "全物伤害", "物伤", "物强"},
		isPercent: true,
	},
	{
		canonical: "物攻",
		aliases:   []string{"物理攻击力", "物理攻击", "物攻点数", "物理点数", "物攻", "攻击力"},
		isPercent: false,
	},
	{
		canonical: "暴伤回避",
		aliases:   []string{"暴击伤害回避", "暴伤回避", "暴伤减免", "暴击伤害减免", "抗暴伤"},
		isPercent: true,
	},
	{
		canonical: "暴伤",
		aliases:   []string{"暴击伤害加成", "暴击伤害倍率", "暴击伤害", "暴伤加成", "暴伤倍率", "暴伤"},
		isPercent: true,
	},
	{
		canonical: "暴击",
		aliases:   []string{"暴击率", "暴击几率", "全暴击", "暴击"},
		isPercent: true,
	},
	{
		canonical: "全防",
		aliases:   []string{"双防降低", "双防", "全防", "物防法防"},
		isPercent: true,
	},
	{
		canonical: "物防",
		aliases:   []string{"物理防御力", "物理防御", "物防降低", "降低物防", "物防", "防御降低", "降低防御"},
		isPercent: true,
	},
	{
		canonical: "法防",
		aliases:   []string{"法术防御力", "法术防御", "法防降低", "降低法防", "法防"},
		isPercent: true,
	},
	{
		canonical: "生命上限",
		aliases:   []string{"生命最大值", "最大生命", "生命上限", "气血上限"},
		isPercent: false,
	},
	{
		canonical: "减伤",
		aliases:   []string{"受到伤害减免", "伤害减免", "防御减免", "减伤", "免伤", "护盾", "金钟"},
		isPercent: true,
	},
	{
		canonical: "回血",
		aliases:   []string{"每回合回血", "生命恢复", "自动回血", "持续回血", "回血点数", "回春", "回血"},
		isPercent: false,
	},
	{
		canonical: "回蓝",
		aliases:   []string{"每回合回蓝", "真气恢复", "自动回蓝", "持续回蓝", "回蓝点数", "聚气", "回蓝"},
		isPercent: false,
	},
	{
		canonical: "持续伤害",
		aliases:   []string{"每回合掉血", "持续掉血", "中毒伤害", "持续伤害", "流血", "灼烧", "中毒", "掉血", "毒"},
		isPercent: false,
	},
	{
		canonical: "增伤",
		aliases:   []string{"造成伤害提升", "伤害提升", "全伤害加成", "全伤害", "增伤", "全增伤"},
		isPercent: true,
	},
	{
		canonical: "冰冻率",
		aliases:   []string{"冰冻概率", "冻结率", "冻结概率", "冰冻率", "冰冻", "冻结"},
		isPercent: true,
	},
	{
		canonical: "昏睡率",
		aliases:   []string{"昏睡概率", "睡眠概率", "昏睡率", "睡眠率", "昏睡", "睡眠"},
		isPercent: true,
	},
	{
		canonical: "魅惑率",
		aliases:   []string{"魅惑概率", "魅惑率", "魅惑"},
		isPercent: true,
	},
	{
		canonical: "反击率",
		aliases:   []string{"反击概率", "触发概率", "反击率", "反击"},
		isPercent: true,
	},
	{
		canonical: "反击系数",
		aliases:   []string{"反击攻击比例", "反击倍率", "反击系数"},
		isPercent: true,
	},
	{
		canonical: "反击提成",
		aliases:   []string{"反击附加伤害", "反击加成", "反击提成"},
		isPercent: false,
	},
	{
		canonical: "追击率",
		aliases:   []string{"追击概率", "追击几率", "追击率"},
		isPercent: true,
	},
	{
		canonical: "追击系数",
		aliases:   []string{"追击攻击比例", "追击倍率", "追击系数"},
		isPercent: true,
	},
	{
		canonical: "追击提成",
		aliases:   []string{"追击附加伤害", "追击加成", "追击提成"},
		isPercent: false,
	},
	{
		canonical: "闪避",
		aliases:   []string{"闪避率", "闪避几率", "闪躲", "闪避"},
		isPercent: true,
	},
	{
		canonical: "速度",
		aliases:   []string{"降低速度", "速度降低", "速度下降", "减速", "加速", "速度"},
		isPercent: false,
	},
}

func parseRateOrValue(raw string) (rate float64, val int32) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, 0
	}
	isPercent := strings.HasSuffix(s, "%")
	s = strings.TrimPrefix(s, "+")
	s = strings.TrimSuffix(s, "%")
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, 0
	}
	if isPercent {
		return f / 100.0, 0
	}
	if f > 0 && f <= 1.0 {
		return f, 0
	}
	return f / 100.0, int32(f)
}

func splitCompositeFormula(raw string) []string {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		return nil
	}
	clean = strings.NewReplacer("；", ";", "，", ";", ",", ";", "|", ";", "\n", ";").Replace(clean)

	runes := []rune(clean)
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '-' {
			sub := strings.TrimSpace(string(runes[i+1:]))
			isSeparator := false
			for _, info := range effectKeyTable {
				for _, alias := range info.aliases {
					if strings.HasPrefix(sub, alias) {
						isSeparator = true
						break
					}
				}
				if isSeparator {
					break
				}
			}
			if isSeparator {
				b.WriteRune(';')
				continue
			}
		}
		b.WriteRune(r)
	}

	parts := strings.Split(b.String(), ";")
	var results []string
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			results = append(results, trimmed)
		}
	}
	return results
}

func parseSingleBuffEffect(item string) *BuffEffectStat {
	item = strings.TrimSpace(item)
	item = strings.Trim(item, "\"'")
	if item == "" {
		return nil
	}

	matchedKey := ""
	isDefaultPercent := false
	remainder := ""

	for _, info := range effectKeyTable {
		for _, alias := range info.aliases {
			if strings.HasPrefix(item, alias) {
				matchedKey = info.canonical
				isDefaultPercent = info.isPercent
				remainder = strings.TrimSpace(item[len(alias):])
				break
			}
		}
		if matchedKey != "" {
			break
		}
	}

	if matchedKey == "" && (strings.Contains(item, ":") || strings.Contains(item, "：")) {
		sep := ":"
		if !strings.Contains(item, ":") {
			sep = "："
		}
		pair := strings.SplitN(item, sep, 2)
		left := strings.TrimSpace(pair[0])
		for _, info := range effectKeyTable {
			for _, alias := range info.aliases {
				if strings.Contains(left, alias) {
					matchedKey = info.canonical
					isDefaultPercent = info.isPercent
					remainder = strings.TrimSpace(pair[1])
					break
				}
			}
			if matchedKey != "" {
				break
			}
		}
	}

	if matchedKey == "" {
		return nil
	}

	formula := strings.TrimLeft(remainder, ":：= \t")
	if formula == "" {
		return nil
	}

	hasLevelTerm := strings.Contains(formula, "级") ||
		strings.Contains(formula, "等级") ||
		strings.Contains(strings.ToLower(formula), "level") ||
		strings.Contains(strings.ToLower(formula), "lv") ||
		strings.Contains(formula, "*L") ||
		strings.Contains(formula, "*l")

	usesMinusOne := strings.Contains(formula, "级-1") ||
		strings.Contains(formula, "level-1") ||
		strings.Contains(formula, "lv-1") ||
		strings.Contains(formula, "L-1") ||
		strings.Contains(formula, "l-1")

	cleanFormula := formula
	replacements := []string{
		"*(级-1)", "", "*（级-1）", "", "*(level-1)", "", "*(lv-1)", "", "*(L-1)", "", "*(l-1)", "",
		"*级", "", "*等级", "", "*level", "", "*lv", "", "*L", "", "*l", "",
		"/级", "", "/等级", "",
		"级", "", "等级", "", "level", "", "lv", "",
	}
	for i := 0; i < len(replacements); i += 2 {
		cleanFormula = strings.ReplaceAll(cleanFormula, replacements[i], replacements[i+1])
	}
	cleanFormula = strings.TrimSpace(cleanFormula)
	cleanFormula = strings.TrimPrefix(cleanFormula, "+")

	basePart := ""
	growthPart := ""
	if idx := strings.Index(cleanFormula, "+"); idx >= 0 {
		basePart = strings.TrimSpace(cleanFormula[:idx])
		growthPart = strings.TrimSpace(cleanFormula[idx+1:])
	} else if idx := strings.LastIndex(cleanFormula, "-"); idx > 0 {
		basePart = strings.TrimSpace(cleanFormula[:idx])
		growthPart = strings.TrimSpace(cleanFormula[idx:])
	} else if hasLevelTerm {
		basePart = "0"
		growthPart = cleanFormula
	} else {
		basePart = cleanFormula
	}

	isPercent := isDefaultPercent
	if strings.HasSuffix(basePart, "%") {
		isPercent = true
	}
	cleanBase := strings.TrimSuffix(strings.TrimSpace(basePart), "%")
	cleanBase = strings.TrimPrefix(cleanBase, "+")
	baseVal, err := strconv.ParseFloat(cleanBase, 64)
	if err != nil {
		return nil
	}
	if isPercent {
		if strings.HasSuffix(basePart, "%") || math.Abs(baseVal) > 1.0 {
			baseVal = baseVal / 100.0
		}
	}

	growthVal := float64(0)
	if growthPart != "" {
		growthHasPercent := strings.HasSuffix(growthPart, "%")
		cleanGrowth := strings.TrimSuffix(strings.TrimSpace(growthPart), "%")
		cleanGrowth = strings.TrimPrefix(cleanGrowth, "+")
		gVal, gErr := strconv.ParseFloat(cleanGrowth, 64)
		if gErr == nil {
			if growthHasPercent {
				growthVal = gVal / 100.0
			} else if isPercent {
				if gVal > 0.5 {
					growthVal = gVal / 100.0
				} else {
					growthVal = gVal
				}
			} else {
				growthVal = gVal
			}
		}
	}

	return &BuffEffectStat{
		EffectKey:         matchedKey,
		BaseValue:         baseVal,
		LevelGrowth:       growthVal,
		IsPercent:         isPercent,
		UsesLevelMinusOne: usesMinusOne,
	}
}

// ParseCompositeBuffEffects 解析复合增益表达式
func ParseCompositeBuffEffects(raw string) []BuffEffectStat {
	parts := splitCompositeFormula(raw)
	if len(parts) == 0 {
		return nil
	}
	var results []BuffEffectStat
	for _, p := range parts {
		if stat := parseSingleBuffEffect(p); stat != nil {
			results = append(results, *stat)
		}
	}
	return results
}

func isEffectKeyword(s string) bool {
	s = strings.TrimSpace(s)
	switch s {
	case "复合", "所有", "全部", "全", "全体", "友方", "敌方", "自身", "增益", "被动", "状态", "属性",
		"法术", "物理", "法攻", "法暴", "法伤", "物攻", "物暴", "物伤", "减伤", "暴伤", "暴伤回避", "暴击", "闪避",
		"回血", "回蓝", "持续伤害", "增伤", "治疗", "中毒", "护盾", "金钟", "聚气", "回春",
		"冰冻", "冻结", "冰冻率", "昏睡", "睡眠", "昏睡率", "反击", "反击率", "反击系数", "反击提成",
		"追击", "追击率", "追击系数", "追击提成",
		"法伤回血", "法伤回血率", "魔伤回血",
		"双防", "全防", "物防", "法防", "破防", "全攻", "双攻", "面板", "不可清除", "无法清除", "生命上限", "气血上限", "最大生命",
		"速度", "减速", "加速",
		"雷", "火", "水", "风", "冰", "毒":
		return true
	}
	return false
}

// resolveActionAndCasterEffect 解析施法动作文本并合入施法者起手特效编号
func resolveActionAndCasterEffect(actionText string, casterEffect int32) (actionType, attackerEffect int32) {
	actionType = SkillMotionCast
	actStr := strings.TrimSpace(actionText)
	if val, ok := parseFlexibleInt64(actStr); ok && val > 0 {
		attackerEffect = int32(val)
		if attackerEffect%10 == 2 {
			actionType = SkillMotionDash
		}
	} else if strings.Contains(actStr, "冲") || strings.Contains(strings.ToLower(actStr), "dash") {
		actionType = SkillMotionDash
		attackerEffect = 2
	} else if strings.Contains(actStr, "射") || strings.Contains(actStr, "弓") || strings.Contains(actStr, "瞄") {
		// 碧云拉弓瞄准射击对应客户端动作码 0（16 帧蓄力射箭动作 100300045）
		actionType = SkillMotionCast
		attackerEffect = 0
	} else if strings.Contains(actStr, "挥") || strings.Contains(actStr, "砍") || strings.Contains(actStr, "攻击") {
		// 原地近战挥击对应客户端动作码 3（8 帧挥击动作）
		actionType = SkillMotionCast
		attackerEffect = 3
	}
	if casterEffect > 0 && attackerEffect < 100 {
		if normCaster := NormalizeBattleEffectID(casterEffect); normCaster > 0 {
			attackerEffect = normCaster*10 + (attackerEffect % 10)
		}
	}
	return actionType, attackerEffect
}

// IsNormalAttackRow 判断配置行是否为门派普攻外观配置
func IsNormalAttackRow(row SkillConfigRow) bool {
	return strings.TrimSpace(row.Name) == "普通攻击" || strings.TrimSpace(row.Tab) == "普攻"
}
func NormalizeBattleEffectID(id int32) int32 {
	if id >= 1_000_000 && id%10_000 == 0 {
		return id / 10
	}
	return id
}

func parseSkillScope(raw string) (scope SkillScope, targetOwnPet bool, targetEnemyPet bool, recognized bool) {
	scopeStr := strings.TrimSpace(raw)
	if scopeStr == "" {
		return SkillScopeEnemy, false, false, false
	}
	switch {
	case (strings.Contains(scopeStr, "敌") && strings.Contains(scopeStr, "宠")) || strings.EqualFold(scopeStr, "EnemyPet"):
		return SkillScopeEnemy, false, true, true
	case strings.Contains(scopeStr, "宠") || strings.EqualFold(scopeStr, "Pet"):
		return SkillScopeAlly, true, false, true
	case strings.Contains(scopeStr, "友") || strings.Contains(scopeStr, "己") || strings.EqualFold(scopeStr, "Ally"):
		return SkillScopeAlly, false, false, true
	case strings.Contains(scopeStr, "自") || strings.EqualFold(scopeStr, "Self"):
		return SkillScopeSelf, false, false, true
	case strings.Contains(scopeStr, "敌") || strings.EqualFold(scopeStr, "Enemy"):
		return SkillScopeEnemy, false, false, true
	default:
		return SkillScopeEnemy, false, false, false
	}
}

func parseSkillTargetMode(raw string, targetCount int) (mode SkillTargetMode, isPassive bool, recognized bool) {
	modeStr := strings.TrimSpace(raw)
	if modeStr == "" {
		return SkillTargetSingle, false, false
	}
	switch {
	case strings.Contains(modeStr, "被动") || strings.EqualFold(modeStr, "Passive"):
		return SkillTargetSingle, true, true
	case strings.Contains(modeStr, "全") || strings.EqualFold(modeStr, "All"):
		return SkillTargetAll, false, true
	case strings.Contains(modeStr, "多") || strings.Contains(modeStr, "排") || strings.Contains(modeStr, "范围") || strings.EqualFold(modeStr, "Multi"):
		return SkillTargetMulti, false, true
	case strings.Contains(modeStr, "随机") || strings.EqualFold(modeStr, "Random"):
		return SkillTargetRandom, false, true
	case strings.Contains(modeStr, "单") || strings.Contains(modeStr, "普攻") || strings.EqualFold(modeStr, "Single"):
		mode = SkillTargetSingle
		if targetCount >= 10 {
			mode = SkillTargetAll
		} else if targetCount > 1 {
			mode = SkillTargetMulti
		}
		return mode, false, true
	default:
		return SkillTargetSingle, false, false
	}
}

func parseSkillEffectType(r SkillConfigRow) (effectType SkillEffectType, recognized bool) {
	typeStr := strings.TrimSpace(r.EffectType)
	if typeStr == "" {
		return 0, false
	}
	switch {
	// 被动及无伤害类型的门修/通修技能在战斗中不产生直接伤害或治疗
	case typeStr == "无" || typeStr == "被动":
		return 0, true
	case strings.Contains(typeStr, "净化") || strings.Contains(typeStr, "驱散"):
		return 0, true
	case strings.Contains(typeStr, "增益") || strings.Contains(typeStr, "buff") || strings.Contains(typeStr, "状态"):
		return 0, true
	// 纯减益或控制技能若未配置基础威力与攻击系数，不附加默认法术伤害
	case strings.Contains(typeStr, "减益"):
		if r.BaseAmount == 0 && r.AttackRate == 0 {
			return 0, true
		}
		return EffectTypeMagicalDamage, true
	case strings.Contains(typeStr, "回蓝") || strings.Contains(typeStr, "法力"):
		return EffectTypeHealMP, true
	case strings.Contains(typeStr, "复活") || strings.Contains(typeStr, "疗") || strings.Contains(typeStr, "血") || strings.EqualFold(typeStr, "Heal"):
		return EffectTypeHealHP, true
	case strings.Contains(typeStr, "物") || strings.EqualFold(typeStr, "Physical"):
		return EffectTypePhysicalDamage, true
	case strings.Contains(typeStr, "法") || strings.Contains(typeStr, "魔") || strings.EqualFold(typeStr, "Magical"):
		return EffectTypeMagicalDamage, true
	default:
		return 0, false
	}
}

// inferDefaultSkillElement 根据技能名称推导默认五行元素属性
func inferDefaultSkillElement(name string) string {
	switch name {
	case "天霜落", "玄晶斩":
		return "水"
	case "苍云之刃", "风卷残云", "烈风舞":
		return "风"
	case "三昧真火", "天火燎原", "火海刀山", "火神护体", "离火攻心":
		return "火"
	case "雷霆万钧", "九天神雷", "唤雷咒", "雷神护体":
		return "雷"
	case "裂地咒", "飞沙走石":
		return "土"
	default:
		return ""
	}
}

// ToSkillLogic 将单行 CSV 配置转为 SkillLogic
func (r SkillConfigRow) ToSkillLogic() *SkillLogic {
	logic := &SkillLogic{
		Sect:          r.Sect,
		Name:          r.Name,
		CostMP:        r.CostMP,
		CooldownTurns: r.CooldownTurns,
		Element:       inferDefaultSkillElement(r.Name),
	}

	scopeStr := strings.TrimSpace(r.Scope)
	parsedScope, targetOwnPet, targetEnemyPet, scopeRecognized := parseSkillScope(scopeStr)
	logic.Scope = parsedScope
	logic.TargetOwnPet = targetOwnPet
	logic.TargetEnemyPet = targetEnemyPet
	if targetOwnPet {
		logic.AutoCastWithoutTarget = true
	}

	if (strings.Contains(r.EffectType, "增益") || strings.Contains(r.EffectType, "buff")) && (strings.Contains(r.BuffTarget, "自") || scopeStr == "") {
		logic.Scope = SkillScopeSelf
		scopeRecognized = true
	}

	logic.TargetCount = r.TargetCount
	if logic.TargetCount <= 0 {
		logic.TargetCount = 1
	}
	modeStr := strings.TrimSpace(r.TargetMode)
	parsedMode, modeIsPassive, modeRecognized := parseSkillTargetMode(modeStr, logic.TargetCount)
	logic.TargetMode = parsedMode
	if !modeIsPassive {
		if logic.TargetCount >= 10 {
			logic.TargetMode = SkillTargetAll
		} else if logic.TargetCount > 1 && logic.TargetMode == SkillTargetSingle {
			logic.TargetMode = SkillTargetMulti
		}
	}

	logic.IsPassive = modeIsPassive || strings.TrimSpace(r.EffectType) == "被动"

	if r.Name == "万剑归宗" {
		logic.TargetCountFunc = func(level int32) int {
			if level < 5 {
				return 3
			} else if level < 10 {
				return 4
			}
			return 5
		}
	}
	if r.Name == "冰心诀" {
		logic.SelectLowestHPPercent = true
	}
	if strings.Contains(strings.TrimSpace(r.EffectType), "复活") || r.Name == "轮回决" {
		logic.IsRevive = true
	}
	if r.Name == "乾坤妙法" || r.Name == "明镜止水" {
		logic.ConsumeAllSP = true
	}
	if r.Name == "如沐春风" {
		logic.IsDispel = true
		logic.DispelMode = DispelModeCategorizedOneEach
	} else if r.Name == "自在逍遥" {
		logic.IsDispel = true
		logic.DispelMode = DispelModeSealOnly
	} else if strings.Contains(strings.TrimSpace(r.EffectType), "净化") || strings.Contains(strings.TrimSpace(r.EffectType), "驱散") || r.Name == "甘泽心法" {
		logic.IsDispel = true
		logic.DispelMode = DispelModeAll
	}

	effectType, effectRecognized := parseSkillEffectType(r)

	atkRate := r.AttackRate
	if atkRate <= 0 && effectType != EffectTypeHealHP && effectType != EffectTypeHealMP && effectType != 0 {
		atkRate = 1.00
	}

	logic.Formula = SkillFormula{
		EffectType:   effectType,
		BaseAmount:   r.BaseAmount,
		AttackRate:   atkRate,
		LevelScaling: r.LevelScaling,
		Variance:     DefaultDamageVariance,
		CanCrit:      effectType != 0 && effectType != EffectTypeHealMP,
	}

	action, attackerEffect := resolveActionAndCasterEffect(r.ActionType, r.CasterEffect)

	logic.Visuals = SkillVisuals{
		ActionType:     action,
		AttackerEffect: attackerEffect,
		TargetEffect:   NormalizeBattleEffectID(r.TargetEffect),
	}

	if r.SecondAttackRate > 0 || r.HasSecondBaseAmount || r.HasSecondLevelScaling || r.SecondTargetEffect > 0 || r.Name == "双龙之箭" {
		firstRate := r.AttackRate
		if firstRate <= 0 {
			if r.Name == "双龙之箭" {
				firstRate = 0.60
			} else {
				firstRate = atkRate
			}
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
	if r.Name == "万岳朝宗" {
		hitRate := r.AttackRate
		if hitRate <= 0 {
			hitRate = 0.55
		}
		logic.HitRates = []float64{hitRate, hitRate, hitRate}
		logic.ContinuousMeleeCombo = true
		logic.RestAfterCastTurns = 1
	}
	if r.Name == "横扫千军" {
		hitRate := r.AttackRate
		if hitRate <= 0 {
			hitRate = 0.60
		}
		logic.HitRates = []float64{hitRate, hitRate, hitRate, hitRate}
		logic.ContinuousMeleeCombo = true
		logic.CostMaxHPRate = 0.30
		logic.MinHPRate = 0.50
		logic.RestAfterCastTurns = 1
	}

	rate, val := parseRateOrValue(r.BuffRateStr)
	if rate == 0 && r.BuffRate != 0 {
		rate = r.BuffRate
	}

	targetSkillsStr := strings.TrimSpace(r.TargetSkills)
	if targetSkillsStr == "" {
		targetSkillsStr = strings.TrimSpace(r.BuffType)
	}

	// 治疗技能未配置增益属性名且仅填写百分比比例时，作为目标气血上限治疗系数使用
	isHealMaxHPRateOnly := effectType == EffectTypeHealHP &&
		strings.TrimSpace(r.BuffTarget) == "" &&
		targetSkillsStr == "" &&
		strings.TrimSpace(r.BuffText) == "" &&
		strings.TrimSpace(r.BuffName) == "" &&
		strings.TrimSpace(r.BuffRateStr) != ""
	if isHealMaxHPRateOnly && rate > 0 {
		logic.Formula.TargetMaxHPRate = rate
	}

	// 回蓝技能仅填写百分比表达式时，解析为目标法力上限回复系数与每级成长
	isHealMPRateOnly := effectType == EffectTypeHealMP &&
		strings.TrimSpace(r.BuffTarget) == "" &&
		targetSkillsStr == "" &&
		strings.TrimSpace(r.BuffText) == "" &&
		strings.TrimSpace(r.BuffName) == "" &&
		strings.TrimSpace(r.BuffRateStr) != ""
	if isHealMPRateOnly {
		if stat := parseSingleBuffEffect("回蓝:" + r.BuffRateStr); stat != nil && stat.IsPercent {
			logic.Formula.TargetMaxMPRate = stat.BaseValue
			logic.Formula.TargetMaxMPRateGrowth = stat.LevelGrowth
		} else if rate > 0 {
			logic.Formula.TargetMaxMPRate = rate
		}
		logic.Formula.Variance = 0
		logic.Formula.CanCrit = false
	}

	if r.Name == "海纳百川" {
		logic.Formula.TargetMaxHPRate = 1.0
		logic.Formula.Variance = 0
		logic.Formula.CanCrit = false
		logic.ConsumeAllSP = false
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
	}

	undispellable := strings.Contains(targetSkillsStr, "不可清除") || strings.Contains(targetSkillsStr, "无法清除")

	if logic.IsPassive && strings.Contains(strings.TrimSpace(r.TargetSkills), "面板") {
		panelEffects := ParseCompositeBuffEffects(r.BuffRateStr)
		if len(panelEffects) == 0 {
			panelEffects = ParseCompositeBuffEffects(targetSkillsStr)
		}
		logic.PassivePanelEffects = panelEffects
		logic.Buff = nil
		logic.Visuals.TargetEffect = 0
	} else if !isHealMaxHPRateOnly && !isHealMPRateOnly && (rate != 0 || val != 0 || r.BuffText != "" || targetSkillsStr != "" || r.BuffName != "") {
		bType := BuffTypeDamageBonus
		elem := ""
		displayVisual := int32(10)
		if r.BuffDisplayVisual > 0 {
			displayVisual = r.BuffDisplayVisual
		}
		var targetSkillList []string

		cleanSkills := strings.NewReplacer("-", ",", "－", ",", "，", ",", "、", ",", "；", ",", ";", ",", "|", ",").Replace(targetSkillsStr)
		if strings.Contains(cleanSkills, ",") {
			parts := strings.Split(cleanSkills, ",")
			for _, p := range parts {
				if trimmed := strings.TrimSpace(p); trimmed != "" && !isEffectKeyword(trimmed) {
					targetSkillList = append(targetSkillList, trimmed)
				}
			}
		}

		dispText := strings.TrimSpace(r.BuffText)

		if len(targetSkillList) > 0 {
			bType = BuffTypeDamageBonus
			displayVisual = 10
		} else if targetSkillsStr != "" {
			switch {
			case strings.Contains(targetSkillsStr, "法伤回血") || strings.Contains(targetSkillsStr, "魔伤回血"):
				bType = BuffTypeMagicDamageHeal
				displayVisual = 44
				if dispText == "" {
					dispText = "倒转乾坤"
				}
			case strings.Contains(targetSkillsStr, "回血") || strings.Contains(targetSkillsStr, "自动回血") || strings.Contains(targetSkillsStr, "生命恢复") || strings.Contains(targetSkillsStr, "回春") || strings.Contains(targetSkillsStr, "持续回血"):
				bType = BuffTypeRegenHP
				displayVisual = 10
				if dispText == "" {
					if val > 0 {
						dispText = fmt.Sprintf("回春+%d", val)
					} else if rate > 0 {
						dispText = fmt.Sprintf("回春+%.0f%%", rate*100)
					}
				}
			case strings.Contains(targetSkillsStr, "回蓝") || strings.Contains(targetSkillsStr, "自动回蓝") || strings.Contains(targetSkillsStr, "真气恢复") || strings.Contains(targetSkillsStr, "聚气") || strings.Contains(targetSkillsStr, "持续回蓝"):
				bType = BuffTypeRegenMP
				displayVisual = 10
				if dispText == "" {
					if val > 0 {
						dispText = fmt.Sprintf("聚气+%d", val)
					} else if rate > 0 {
						dispText = fmt.Sprintf("聚气+%.0f%%", rate*100)
					}
				}
			case strings.Contains(targetSkillsStr, "毒") || strings.Contains(targetSkillsStr, "持续伤害") || strings.Contains(targetSkillsStr, "流血") || strings.Contains(targetSkillsStr, "灼烧"):
				bType = BuffTypeDotDamage
				displayVisual = DotMarkDisplayVisual
				if dispText == "" {
					if val > 0 {
						dispText = fmt.Sprintf("中毒-%d", val)
					} else if rate > 0 {
						dispText = fmt.Sprintf("中毒-%.0f%%", rate*100)
					}
				}
			case strings.Contains(targetSkillsStr, "冰冻") || strings.Contains(targetSkillsStr, "冻结"):
				bType = BuffTypeFreeze
				displayVisual = 47
				if dispText == "" {
					dispText = "冰冻"
				}
			case strings.Contains(targetSkillsStr, "昏睡") || strings.Contains(targetSkillsStr, "睡眠"):
				bType = BuffTypeSleep
				displayVisual = 43
				if dispText == "" {
					dispText = "昏睡"
				}
			case strings.Contains(targetSkillsStr, "魅惑") || strings.Contains(targetSkillsStr, "迷魂"):
				bType = BuffTypeCharm
				displayVisual = 44
				if dispText == "" {
					dispText = "魅惑"
				}
			case strings.Contains(targetSkillsStr, "反击"):
				bType = BuffTypeCounter
				displayVisual = 41
				if dispText == "" {
					dispText = "神龙摆尾"
				}
			case strings.Contains(targetSkillsStr, "追击"):
				bType = BuffTypeAttackFollowUp
				displayVisual = 41
				if dispText == "" {
					dispText = "回马枪"
				}
			case strings.Contains(targetSkillsStr, "减速") || strings.Contains(targetSkillsStr, "降低速度"):
				bType = BuffTypeSpeedMod
				displayVisual = 20
				if dispText == "" {
					dispText = "减速"
				}
			case strings.Contains(targetSkillsStr, "加速") || strings.Contains(targetSkillsStr, "速度"):
				bType = BuffTypeSpeedMod
				displayVisual = 10
				if dispText == "" {
					dispText = "加速"
				}
			case strings.Contains(targetSkillsStr, "法术暴击") || strings.Contains(targetSkillsStr, "法暴"):
				bType = BuffTypeMagicalCritRate
				elem = "法术"
				displayVisual = 10
				if dispText == "" {
					if rate > 0 {
						dispText = fmt.Sprintf("法暴+%.0f%%", rate*100)
					} else if val > 0 {
						dispText = fmt.Sprintf("法暴+%d%%", val)
					}
				}
			case strings.Contains(targetSkillsStr, "物理暴击") || strings.Contains(targetSkillsStr, "物暴"):
				bType = BuffTypePhysicalCritRate
				elem = "物理"
				displayVisual = 10
				if dispText == "" {
					if rate > 0 {
						dispText = fmt.Sprintf("物暴+%.0f%%", rate*100)
					} else if val > 0 {
						dispText = fmt.Sprintf("物暴+%d%%", val)
					}
				}
			case strings.Contains(targetSkillsStr, "暴伤") || strings.Contains(targetSkillsStr, "暴击伤害"):
				bType = BuffTypeCritDamageBonus
				displayVisual = 10
				if dispText == "" && rate > 0 {
					dispText = fmt.Sprintf("暴伤+%.0f%%", rate*100)
				}
			case strings.Contains(targetSkillsStr, "暴"):
				bType = BuffTypeCritRateBonus
				displayVisual = 10
				if dispText == "" && rate > 0 {
					dispText = fmt.Sprintf("暴击+%.0f%%", rate*100)
				}
			case strings.Contains(targetSkillsStr, "防") || strings.Contains(targetSkillsStr, "减伤") || strings.Contains(targetSkillsStr, "金钟") || strings.Contains(targetSkillsStr, "护盾"):
				bType = BuffTypeDefenseBonus
				displayVisual = 10
				if dispText == "" && rate > 0 {
					dispText = fmt.Sprintf("减伤+%.0f%%", rate*100)
				}
			case targetSkillsStr == "雷" || strings.Contains(targetSkillsStr, "雷系") || strings.Contains(targetSkillsStr, "雷法"):
				bType = BuffTypeElementBonus
				elem = "雷"
				displayVisual = 10
			case targetSkillsStr == "火" || strings.Contains(targetSkillsStr, "火系") || strings.Contains(targetSkillsStr, "火法"):
				bType = BuffTypeElementBonus
				elem = "火"
				displayVisual = 10
			case targetSkillsStr == "水" || strings.Contains(targetSkillsStr, "水系") || strings.Contains(targetSkillsStr, "水法") || strings.Contains(targetSkillsStr, "冰"):
				bType = BuffTypeElementBonus
				elem = "水"
				displayVisual = 10
			case targetSkillsStr == "风" || strings.Contains(targetSkillsStr, "风系") || strings.Contains(targetSkillsStr, "风法"):
				bType = BuffTypeElementBonus
				elem = "风"
				displayVisual = 10
			case strings.Contains(targetSkillsStr, "法术") || strings.Contains(targetSkillsStr, "全法") || strings.Contains(targetSkillsStr, "法攻") || strings.Contains(targetSkillsStr, "法强") || strings.Contains(targetSkillsStr, "法伤"):
				bType = BuffTypeMagicalBonus
				elem = "法术"
				displayVisual = 10
				if dispText == "" {
					if val > 0 && !strings.HasSuffix(strings.TrimSpace(r.BuffRateStr), "%") {
						dispText = fmt.Sprintf("法攻+%d", val)
					} else if rate > 0 {
						dispText = fmt.Sprintf("法强+%.0f%%", rate*100)
					}
				}
			case strings.Contains(targetSkillsStr, "物理") || strings.Contains(targetSkillsStr, "全物") || strings.Contains(targetSkillsStr, "物攻") || strings.Contains(targetSkillsStr, "物伤"):
				bType = BuffTypePhysicalBonus
				elem = "物理"
				displayVisual = 10
				if dispText == "" {
					if val > 0 && !strings.HasSuffix(strings.TrimSpace(r.BuffRateStr), "%") {
						dispText = fmt.Sprintf("物攻+%d", val)
					} else if rate > 0 {
						dispText = fmt.Sprintf("物攻+%.0f%%", rate*100)
					}
				}
			case strings.Contains(targetSkillsStr, "全") || strings.Contains(targetSkillsStr, "所有"):
				bType = BuffTypeDamageBonus
				displayVisual = 10
			case isEffectKeyword(targetSkillsStr):
				targetSkillList = nil
				bType = BuffTypeDamageBonus
				displayVisual = 10
			default:
				targetSkillList = []string{targetSkillsStr}
				bType = BuffTypeDamageBonus
				displayVisual = 10
			}
		}

		if (bType == BuffTypeMagicalBonus || bType == BuffTypePhysicalBonus) && val > 0 && !strings.HasSuffix(strings.TrimSpace(r.BuffRateStr), "%") {
			rate = 0
		}

		durStr := strings.TrimSpace(r.BuffDurationStr)
		isPermanent := false
		duration := r.BuffDuration
		if strings.Contains(durStr, "永久") || strings.Contains(durStr, "整场") || strings.Contains(durStr, "无限") || strings.Contains(durStr, "常驻") || durStr == "0" || durStr == "-1" || durStr == "99" || strings.Contains(r.BuffRateStr, "永久") {
			isPermanent = true
			duration = 99
		} else if durStr == "" {
			if bType == BuffTypeRegenHP || bType == BuffTypeRegenMP || bType == BuffTypeCritRateBonus || bType == BuffTypeCritDamageBonus || bType == BuffTypeDefenseBonus || bType == BuffTypeMagicalCritRate || bType == BuffTypePhysicalCritRate {
				isPermanent = true
				duration = 99
			} else if duration <= 0 {
				duration = 3
			}
		} else if duration <= 0 {
			duration = 3
		}

		buffName := r.BuffName
		if buffName == "" {
			buffName = r.Name + "状态"
		}

		targetSelf := true
		targetStr := strings.TrimSpace(r.BuffTarget)
		if strings.Contains(targetStr, "敌") || strings.Contains(targetStr, "目") || strings.EqualFold(targetStr, "target") {
			targetSelf = false
		} else if strings.Contains(targetStr, "友") || strings.Contains(targetStr, "己") || strings.Contains(targetStr, "队") || strings.Contains(targetStr, "全") || strings.Contains(targetStr, "众") || strings.Contains(targetStr, "所有") || strings.EqualFold(targetStr, "team") || strings.EqualFold(targetStr, "ally") || strings.EqualFold(targetStr, "all") {
			targetSelf = false
		} else if logic.Scope == SkillScopeAlly && !strings.Contains(targetStr, "自") && !strings.EqualFold(targetStr, "self") {
			targetSelf = false
		}

		compositeEffects := ParseCompositeBuffEffects(r.BuffRateStr)
		if len(compositeEffects) == 0 {
			compositeEffects = ParseCompositeBuffEffects(targetSkillsStr)
		}

		hasEffect := func(key string) bool {
			for _, eff := range compositeEffects {
				if eff.EffectKey == key {
					return true
				}
			}
			return false
		}

		if r.BaseAmount > 0 || r.LevelScaling > 0 {
			if (strings.Contains(targetSkillsStr, "法攻") || strings.Contains(targetSkillsStr, "法术")) && !hasEffect("法攻") {
				compositeEffects = append(compositeEffects, BuffEffectStat{
					EffectKey:   "法攻",
					BaseValue:   float64(r.BaseAmount),
					LevelGrowth: float64(r.LevelScaling),
					IsPercent:   false,
				})
			}
			if (strings.Contains(targetSkillsStr, "物攻") || strings.Contains(targetSkillsStr, "物理")) && !hasEffect("物攻") {
				compositeEffects = append(compositeEffects, BuffEffectStat{
					EffectKey:   "物攻",
					BaseValue:   float64(r.BaseAmount),
					LevelGrowth: float64(r.LevelScaling),
					IsPercent:   false,
				})
			}
			if (strings.Contains(targetSkillsStr, "回血") || strings.Contains(targetSkillsStr, "治疗")) && !hasEffect("回血") {
				compositeEffects = append(compositeEffects, BuffEffectStat{
					EffectKey:   "回血",
					BaseValue:   float64(r.BaseAmount),
					LevelGrowth: float64(r.LevelScaling),
					IsPercent:   false,
				})
			}
		}

		if len(compositeEffects) > 0 {
			if isEffectKeyword(targetSkillsStr) {
				targetSkillList = nil
			}
			hasCrit := false
			hasDef := false
			hasHeal := false
			hasMana := false
			hasDot := false
			hasAtk := false
			hasFreeze := false
			hasSleep := false
			hasCharm := false
			hasCounter := false
			hasFollowUp := false
			hasSpeedDown := false
			hasSpeedUp := false
			hasDefDown := false
			hasMaxHP := false
			for _, eff := range compositeEffects {
				switch eff.EffectKey {
				case "法攻", "物攻", "攻击", "增伤":
					hasAtk = true
				case "全攻":
					if eff.BaseValue > 0 || eff.LevelGrowth > 0 {
						hasAtk = true
					}
				case "法暴", "物暴", "暴击":
					hasCrit = true
				case "减伤", "防御":
					hasDef = true
				case "全防", "物防", "法防":
					if eff.BaseValue < 0 || eff.LevelGrowth < 0 {
						hasDefDown = true
					} else {
						hasDef = true
					}
				case "生命上限":
					hasMaxHP = true
				case "回血", "治疗", "法伤回血率", "法伤回血":
					hasHeal = true
				case "回蓝":
					hasMana = true
				case "持续伤害":
					hasDot = true
				case "冰冻率":
					hasFreeze = true
				case "昏睡率":
					hasSleep = true
				case "魅惑率":
					hasCharm = true
				case "反击率", "反击系数", "反击提成":
					hasCounter = true
				case "追击率", "追击系数", "追击提成":
					hasFollowUp = true
				case "速度":
					if eff.BaseValue < 0 || eff.LevelGrowth < 0 {
						hasSpeedDown = true
					} else {
						hasSpeedUp = true
					}
				}
			}
			if hasSleep {
				bType = BuffTypeSleep
			} else if hasFollowUp {
				bType = BuffTypeAttackFollowUp
			} else if hasDefDown {
				bType = BuffTypeDefenseMod
			} else if hasDef && !hasAtk && !hasHeal && !hasCrit && !hasMana && !hasMaxHP {
				bType = BuffTypeDefenseBonus
			}
			if r.BuffDisplayVisual > 0 {
				displayVisual = r.BuffDisplayVisual
			} else {
				if hasFreeze {
					displayVisual = 47
				} else if hasSleep {
					displayVisual = 43
				} else if hasCharm {
					displayVisual = 44
				} else if hasCounter || hasFollowUp {
					displayVisual = 41
				} else if hasSpeedDown || hasDefDown {
					displayVisual = 20
				} else if hasSpeedUp || hasAtk || hasDef || hasHeal || hasCrit || hasMana || hasMaxHP {
					displayVisual = 10
				} else if hasDot {
					displayVisual = DotMarkDisplayVisual
				} else {
					displayVisual = 10
				}
			}
		}

		if dispText == "" {
			if rate > 0 {
				label := elem + "强"
				if elem == "" {
					label = "增伤"
				}
				dispText = fmt.Sprintf("%s+%.0f%%", label, rate*100)
			}
		}

		logic.Buff = &SkillBuffConfig{
			TargetSelf:    targetSelf,
			Name:          buffName,
			BuffType:      bType,
			Element:       elem,
			TargetSkills:  targetSkillList,
			Rate:          rate,
			Value:         val,
			Duration:      duration,
			SkipFirstTick: r.Name == "无懈可击" || bType == BuffTypeDefenseMod,
			IsPermanent:   isPermanent,
			Undispellable: undispellable || r.Name == "海纳百川",
			DisplayText:   dispText,
			DisplayVisual: displayVisual,
			Effects:       compositeEffects,
		}
	}

	if !logic.IsPassive && logic.Visuals.TargetEffect == 0 && (logic.Scope == SkillScopeSelf || logic.Scope == SkillScopeAlly) && (strings.Contains(r.EffectType, "增益") || (logic.Buff != nil && logic.Formula.EffectType == 0)) {
		logic.Visuals.TargetEffect = VisualCrescent
	}

	hasUnrecognizedConfig := (scopeStr != "" && !scopeRecognized) ||
		(modeStr != "" && !modeRecognized) ||
		!effectRecognized
	if !logic.IsPassive && (hasUnrecognizedConfig || (logic.Formula.EffectType == 0 && logic.Buff == nil && !logic.IsDispel)) {
		logic.FallbackToNormalAttack = true
		logic.Scope = SkillScopeEnemy
		logic.TargetOwnPet = false
		logic.TargetEnemyPet = false
		logic.AutoCastWithoutTarget = false
		logic.Formula.EffectType = 0
		logic.Buff = nil
	}

	return logic
}

// DetermineSkillKind 返回下发给客户端的目标选择模式 Kind
func DetermineSkillKind(logic *SkillLogic) int8 {
	if logic == nil {
		return 21
	}
	if logic.TargetKindOverride != 0 {
		return logic.TargetKindOverride
	}
	isAlly := (logic.Scope == SkillScopeAlly || logic.Scope == SkillScopeSelf)
	if isAlly {
		if logic.Scope == SkillScopeSelf || logic.AutoCastWithoutTarget {
			return 2
		}
		return 11
	}
	if logic.AutoCastWithoutTarget {
		return 3
	}
	return 21
}

// DeriveSkillVisuals 推导技能目标特效与施法动作模式
func DeriveSkillVisuals(name string, sect int) (int32, int32) {
	if logic := GetSkillLogic(name); logic != nil && logic.Visuals.TargetEffect > 0 {
		castType := int32(0)
		if logic.Visuals.ActionType == SkillMotionDash {
			castType = 2
		}
		return logic.Visuals.TargetEffect, castType
	}
	if strings.Contains(name, "御剑") || strings.Contains(name, "剑") {
		return VisualYellowSlash, 0
	}
	if strings.Contains(name, "枪") || strings.Contains(name, "突") || strings.Contains(name, "横扫") || strings.Contains(name, "无双") {
		return VisualIceThrust, 2
	}
	if strings.Contains(name, "火") || strings.Contains(name, "焰") || strings.Contains(name, "阳") {
		return VisualFirePillar, 0
	}
	if strings.Contains(name, "雷") || strings.Contains(name, "电") {
		return VisualLightning, 0
	}
	if strings.Contains(name, "风") {
		return VisualTornado, 0
	}
	if strings.Contains(name, "水") || strings.Contains(name, "冰") || strings.Contains(name, "霜") {
		return VisualIceCones, 0
	}
	if strings.Contains(name, "露") || strings.Contains(name, "春") ||
		strings.Contains(name, "回魂") || strings.Contains(name, "海纳") {
		return VisualHealCross, 0
	}
	if strings.Contains(name, "龙") {
		return VisualGoldDragon, 0
	}
	if strings.Contains(name, "箭") || strings.Contains(name, "穿杨") {
		return VisualBlade, 2
	}
	return VisualBurst, 0
}

var (
	skillMu                       sync.RWMutex
	registeredSkillsByName        = make(map[string]*SkillConfigRow)
	registeredSkillsBySect        = make(map[string][]*SkillConfigRow)
	registeredNormalAttacksBySect = make(map[string]*SkillConfigRow)
	registeredSkillLogics         = make(map[string]*SkillLogic)
	registeredSkillLogicsByID     = make(map[int32]*SkillLogic)
	registeredSkillsList          []*SkillConfigRow
	lastLoadedCSVPath             string
	lastLoadedModTime             time.Time
	lastLoadedCSVRowCount         int
)

// RegisterSkillLogic 注册或更新技能战斗逻辑，同步更新名称与客户端编号索引
func RegisterSkillLogic(logic *SkillLogic) {
	if logic == nil {
		return
	}
	skillMu.Lock()
	defer skillMu.Unlock()
	if logic.Name != "" {
		registeredSkillLogics[logic.Name] = logic
	}
	if logic.ClientID != 0 {
		registeredSkillLogicsByID[logic.ClientID] = logic
	}
}

// RegisterSkillLogicByName 按名称注册技能战斗逻辑，保留已有客户端编号
func RegisterSkillLogicByName(name string, logic *SkillLogic) {
	if logic == nil || name == "" {
		return
	}
	skillMu.Lock()
	defer skillMu.Unlock()
	logic.Name = name
	if old, exists := registeredSkillLogics[name]; exists && old != nil && old.ClientID != 0 && logic.ClientID == 0 {
		logic.ClientID = old.ClientID
	}
	registeredSkillLogics[name] = logic
	if logic.ClientID != 0 {
		registeredSkillLogicsByID[logic.ClientID] = logic
	}
}

// RegisterSkillLogicByIDOnly 仅按客户端编号注册技能逻辑，不覆盖按名称索引的主记录
func RegisterSkillLogicByIDOnly(logic *SkillLogic) {
	if logic == nil || logic.ClientID == 0 {
		return
	}
	skillMu.Lock()
	defer skillMu.Unlock()
	registeredSkillLogicsByID[logic.ClientID] = logic
}

// GetSkillLogicByID 按客户端技能编号查询战斗逻辑
func GetSkillLogicByID(clientID int32) *SkillLogic {
	skillMu.RLock()
	logic := registeredSkillLogicsByID[clientID]
	skillMu.RUnlock()
	if logic != nil {
		return logic
	}
	return GetPetSkillLogicByID(clientID)
}

// RegisterSkillRow 注册单条技能配置并更新战斗逻辑
func RegisterSkillRow(row SkillConfigRow) {
	skillMu.Lock()
	defer skillMu.Unlock()
	registerSkillRowLocked(row)
}

func registerSkillRowLocked(row SkillConfigRow) {

	if IsNormalAttackRow(row) {
		rCopy := row
		registeredNormalAttacksBySect[strings.TrimSpace(row.Sect)] = &rCopy
		return
	}

	rCopy := row
	registeredSkillsByName[row.Name] = &rCopy

	hasCombatConfig := row.TargetMode != "" ||
		row.EffectType != "" ||
		row.BaseAmount > 0 ||
		row.AttackRate > 0 ||
		row.BuffRateStr != "" ||
		row.TargetSkills != "" ||
		row.BuffText != "" ||
		row.TargetEffect > 0 ||
		row.CasterEffect > 0
	hasDetailConfig := row.BaseAmount > 0 ||
		row.AttackRate > 0 ||
		row.LevelScaling > 0 ||
		row.HasSecondBaseAmount ||
		row.SecondAttackRate > 0 ||
		row.HasSecondLevelScaling ||
		row.SecondTargetEffect > 0 ||
		row.BuffRateStr != "" ||
		row.TargetSkills != "" ||
		row.BuffText != "" ||
		row.TargetEffect > 0 ||
		row.CasterEffect > 0

	existingLogic := registeredSkillLogics[row.Name]
	if existingLogic != nil && !hasDetailConfig {
		// 表中未填具体数值与增益字段时，保留内置战斗逻辑并同步法力消耗、冷却及表格作用域/未识别标记
		kept := *existingLogic
		if row.CostMP > 0 {
			kept.CostMP = row.CostMP
		}
		if row.HasCooldownTurns {
			kept.CooldownTurns = row.CooldownTurns
		}

		scopeStr := strings.TrimSpace(row.Scope)
		modeStr := strings.TrimSpace(row.TargetMode)
		effectStr := strings.TrimSpace(row.EffectType)
		parsedScope, parsedTargetOwnPet, parsedTargetEnemyPet, scopeRecognized := parseSkillScope(scopeStr)
		_, modeIsPassive, modeRecognized := parseSkillTargetMode(modeStr, row.TargetCount)
		parsedEffect, effectRecognized := parseSkillEffectType(row)

		if modeIsPassive || effectStr == "被动" {
			kept.IsPassive = true
		}

		hasUnrecognized := (scopeStr != "" && !scopeRecognized) ||
			(modeStr != "" && !modeRecognized) ||
			(effectStr != "" && !effectRecognized)

		if !kept.IsPassive && hasUnrecognized {
			kept.FallbackToNormalAttack = true
			kept.Scope = SkillScopeEnemy
			kept.TargetOwnPet = false
			kept.TargetEnemyPet = false
			kept.AutoCastWithoutTarget = false
			kept.Formula.EffectType = 0
			kept.Buff = nil
		} else if scopeRecognized {
			if parsedTargetOwnPet {
				kept.TargetOwnPet = true
				kept.AutoCastWithoutTarget = true
			}
			if parsedTargetEnemyPet {
				kept.TargetEnemyPet = true
			}
			if parsedScope != kept.Scope {
				kept.Scope = parsedScope
				kept.TargetOwnPet = parsedTargetOwnPet
				kept.TargetEnemyPet = parsedTargetEnemyPet
				if effectStr != "" && parsedEffect == 0 && kept.Buff == nil {
					kept.Formula.EffectType = 0
					if !kept.IsPassive {
						kept.FallbackToNormalAttack = true
						kept.Scope = SkillScopeEnemy
						kept.TargetOwnPet = false
						kept.TargetEnemyPet = false
						kept.AutoCastWithoutTarget = false
					}
				}
			}
		}

		registeredSkillLogics[row.Name] = &kept
		if kept.ClientID != 0 {
			registeredSkillLogicsByID[kept.ClientID] = &kept
		}
	} else if hasCombatConfig || existingLogic == nil {
		newLogic := row.ToSkillLogic()
		if existingLogic != nil && existingLogic.ClientID != 0 && newLogic.ClientID == 0 {
			newLogic.ClientID = existingLogic.ClientID
		}
		if newLogic.Element == "" && existingLogic != nil && existingLogic.Element != "" {
			newLogic.Element = existingLogic.Element
		}
		if newLogic.Buff == nil && existingLogic != nil && existingLogic.Buff != nil {
			newLogic.Buff = existingLogic.Buff
		}
		if newLogic.Buff != nil && !newLogic.Buff.SkipFirstTick && existingLogic != nil && existingLogic.Buff != nil && existingLogic.Buff.SkipFirstTick {
			copied := *newLogic.Buff
			copied.SkipFirstTick = true
			newLogic.Buff = &copied
		}
		if len(newLogic.PassivePanelEffects) == 0 && existingLogic != nil && len(existingLogic.PassivePanelEffects) > 0 {
			newLogic.PassivePanelEffects = existingLogic.PassivePanelEffects
		}
		if len(newLogic.ExtraBuffs) == 0 && existingLogic != nil && len(existingLogic.ExtraBuffs) > 0 {
			newLogic.ExtraBuffs = existingLogic.ExtraBuffs
		}
		if len(newLogic.HitRates) == 0 && existingLogic != nil && len(existingLogic.HitRates) > 0 {
			newLogic.HitRates = existingLogic.HitRates
			newLogic.HitBaseAmounts = existingLogic.HitBaseAmounts
			newLogic.HitLevelScalings = existingLogic.HitLevelScalings
			newLogic.HitEffects = existingLogic.HitEffects
			newLogic.BreakGuardAfterFirstHit = existingLogic.BreakGuardAfterFirstHit
		}
		if !newLogic.ContinuousMeleeCombo && existingLogic != nil && existingLogic.ContinuousMeleeCombo {
			newLogic.ContinuousMeleeCombo = true
		}
		if newLogic.CostMaxHPRate == 0 && existingLogic != nil && existingLogic.CostMaxHPRate > 0 {
			newLogic.CostMaxHPRate = existingLogic.CostMaxHPRate
		}
		if newLogic.MinHPRate == 0 && existingLogic != nil && existingLogic.MinHPRate > 0 {
			newLogic.MinHPRate = existingLogic.MinHPRate
		}
		if newLogic.RestAfterCastTurns == 0 && existingLogic != nil && existingLogic.RestAfterCastTurns > 0 {
			newLogic.RestAfterCastTurns = existingLogic.RestAfterCastTurns
		}
		registeredSkillLogics[row.Name] = newLogic
		if newLogic.ClientID != 0 {
			registeredSkillLogicsByID[newLogic.ClientID] = newLogic
		}
	}

	found := false
	for i, existing := range registeredSkillsList {
		if existing.Name == row.Name {
			registeredSkillsList[i] = &rCopy
			found = true
			break
		}
	}
	if !found {
		registeredSkillsList = append(registeredSkillsList, &rCopy)
	}

	sectList := registeredSkillsBySect[row.Sect]
	sectFound := false
	for i, existing := range sectList {
		if existing.Name == row.Name {
			sectList[i] = &rCopy
			sectFound = true
			break
		}
	}
	if !sectFound {
		registeredSkillsBySect[row.Sect] = append(sectList, &rCopy)
	}
}

// GetSkill 按技能名称查询配置行
func GetSkill(name string) (*SkillConfigRow, bool) {
	skillMu.RLock()
	defer skillMu.RUnlock()
	row, ok := registeredSkillsByName[name]
	return row, ok
}

// SetSkillClientID 在写锁保护下安全更新指定技能的 ClientID 映射
func SetSkillClientID(name string, sectName string, clientID int32) {
	if clientID == 0 || name == "" {
		return
	}
	skillMu.Lock()
	defer skillMu.Unlock()
	logic := registeredSkillLogics[name]
	if logic == nil {
		return
	}
	if logic.ClientID == 0 || logic.Sect == sectName {
		if logic.ClientID != 0 && logic.ClientID != clientID && registeredSkillLogicsByID[logic.ClientID] == logic {
			delete(registeredSkillLogicsByID, logic.ClientID)
		}
		updated := *logic
		updated.ClientID = clientID
		registeredSkillLogics[name] = &updated
		registeredSkillLogicsByID[clientID] = &updated
	}
}

// GetSkillLogic 按技能名称查询战斗逻辑
func GetSkillLogic(name string) *SkillLogic {
	skillMu.RLock()
	defer skillMu.RUnlock()
	return registeredSkillLogics[name]
}

// GetSkillsBySect 返回指定门派的技能配置副本
func GetSkillsBySect(sect string) []*SkillConfigRow {
	skillMu.RLock()
	defer skillMu.RUnlock()
	src := registeredSkillsBySect[sect]
	result := make([]*SkillConfigRow, len(src))
	copy(result, src)
	return result
}

// GetAllSkills 返回已注册技能配置副本
func GetAllSkills() []*SkillConfigRow {
	skillMu.RLock()
	defer skillMu.RUnlock()
	result := make([]*SkillConfigRow, len(registeredSkillsList))
	copy(result, registeredSkillsList)
	return result
}

// ResolveNormalAttackVisualsBySect 获取指定门派普攻的动作与特效配置
func ResolveNormalAttackVisualsBySect(sect string) (actionType, attackerEffect, targetEffect int32, ok bool) {
	skillMu.RLock()
	row := registeredNormalAttacksBySect[strings.TrimSpace(sect)]
	skillMu.RUnlock()
	if row == nil {
		return 0, 0, 0, false
	}
	targetEff := NormalizeBattleEffectID(row.TargetEffect)
	normCaster := NormalizeBattleEffectID(row.CasterEffect)
	actStr := strings.TrimSpace(row.ActionType)
	if actStr == "" || actStr == "1" || actStr == "2" ||
		strings.Contains(actStr, "近") || strings.Contains(actStr, "普攻") ||
		strings.Contains(actStr, "冲") || strings.Contains(strings.ToLower(actStr), "dash") {
		var attEff int32
		if normCaster > 0 {
			attEff = normCaster * 10
		}
		return SkillMotionDash, attEff, targetEff, true
	}
	_, attEff := resolveActionAndCasterEffect(actStr, row.CasterEffect)
	return SkillMotionCast, attEff, targetEff, true
}

// ClearSkills 清空已注册的技能配置与逻辑
func ClearSkills() {
	skillMu.Lock()
	defer skillMu.Unlock()
	registeredSkillsByName = make(map[string]*SkillConfigRow)
	registeredSkillsBySect = make(map[string][]*SkillConfigRow)
	registeredNormalAttacksBySect = make(map[string]*SkillConfigRow)
	registeredSkillLogics = make(map[string]*SkillLogic)
	registeredSkillLogicsByID = make(map[int32]*SkillLogic)
	registeredSkillsList = nil
}

// DefaultSectSkillRows 门派默认技能配置，无外部文件时使用
var DefaultSectSkillRows = []SkillConfigRow{
	{Sect: "昆仑", Name: "三昧真火", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "法术", CostMP: 20, BaseAmount: 260, AttackRate: 1.40, LevelScaling: 25, TargetEffect: 206003, ActionType: "原地"},
	{Sect: "昆仑", Name: "天火燎原", TargetMode: "全体", TargetCount: 10, Scope: "敌方", EffectType: "法术", CostMP: 25, BaseAmount: 180, AttackRate: 1.05, LevelScaling: 18, TargetEffect: 206002, ActionType: "原地"},
	{Sect: "昆仑", Name: "唤雷咒", TargetMode: "单体", TargetCount: 1, Scope: "自身", EffectType: "纯增益", CostMP: 20, BaseAmount: 220, AttackRate: 1.25, LevelScaling: 20, TargetEffect: 208000, ActionType: "原地", BuffTarget: "自身", TargetSkills: "九天神雷-雷霆万钧", BuffRateStr: "30%", BuffDuration: 4, BuffText: "雷"},
	{Sect: "昆仑", Name: "雷霆万钧", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "法术", CostMP: 20, BaseAmount: 300, AttackRate: 1.50, LevelScaling: 30, TargetEffect: 208000, ActionType: "原地"},
	{Sect: "昆仑", Name: "九天神雷", TargetMode: "多目标", TargetCount: 5, Scope: "敌方", EffectType: "法术", CostMP: 25, BaseAmount: 210, AttackRate: 1.15, LevelScaling: 22, TargetEffect: 208000, ActionType: "原地"},
	{Sect: "昆仑", Name: "火神护体", TargetMode: "单体", TargetCount: 1, Scope: "自身", EffectType: "治疗", CostMP: 120, BaseAmount: 150, AttackRate: 0.00, LevelScaling: 20, TargetEffect: 216001, ActionType: "原地"},
	{Sect: "昆仑", Name: "飞仙护体", TargetMode: "全体", TargetCount: 10, Scope: "友方", EffectType: "纯增益", CostMP: 0, BaseAmount: 0, AttackRate: 0.00, LevelScaling: 0, TargetEffect: 207010, TargetEffectStr: "207010-10", BuffDisplayVisual: 10, ActionType: "原地", BuffTarget: "友方", TargetSkills: "复合", BuffRateStr: "减伤:5%+0.2%*级-回血:50+5*级", BuffDurationStr: "永久", BuffText: "仙"},
	{Sect: "昆仑", Name: "雷神护体", TargetMode: "全体", TargetCount: 10, Scope: "友方", EffectType: "纯增益", CostMP: 0, BaseAmount: 0, AttackRate: 0.00, LevelScaling: 0, TargetEffect: 207010, TargetEffectStr: "207010-10", BuffDisplayVisual: 10, ActionType: "原地", BuffTarget: "友方", TargetSkills: "复合", BuffRateStr: "法攻:50+2*级-法暴:10%+0.2%*级", BuffDurationStr: "永久", BuffText: "雷"},
	{Sect: "昆仑", Name: "火海刀山", TargetMode: "全体", TargetCount: 10, Scope: "敌方", EffectType: "法术", CostMP: 30, BaseAmount: 150, AttackRate: 0.90, LevelScaling: 15, TargetEffect: 206004, ActionType: "原地"},

	{Sect: "蜀山", Name: "御剑诀", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "物理", CostMP: 15, BaseAmount: 200, AttackRate: 1.30, LevelScaling: 20, TargetEffect: 201002, ActionType: "冲刺"},
	{Sect: "蜀山", Name: "万剑归宗", TargetMode: "多目标", TargetCount: 5, Scope: "敌方", EffectType: "物理", CostMP: 25, BaseAmount: 160, AttackRate: 1.10, LevelScaling: 16, TargetEffect: 207005, ActionType: "原地"},

	{Sect: "蓬莱", Name: "海纳百川", TargetMode: "单体", TargetCount: 1, Scope: "自身", EffectType: "治疗", CostMP: 35, BaseAmount: 0, AttackRate: 0.00, LevelScaling: 0, TargetEffect: 207002, ActionType: "原地", BuffTarget: "自身", TargetSkills: "不可清除", BuffRateStr: "双防:-50%", BuffDuration: 5, BuffDurationStr: "5", BuffText: "破防", CooldownTurns: 5, HasCooldownTurns: true},
	{Sect: "蓬莱", Name: "明镜止水", TargetMode: "单体", TargetCount: 1, Scope: "自身", EffectType: "回蓝", CostMP: 0, BaseAmount: 0, AttackRate: 0.00, LevelScaling: 0, TargetEffect: 207010, ActionType: "原地", BuffRateStr: "30%+5%*(级-1)"},
	{Sect: "蓬莱", Name: "烈风舞", TargetMode: "多目标", TargetCount: 5, Scope: "敌方", EffectType: "法术", CostMP: 22, BaseAmount: 12, AttackRate: 0.85, LevelScaling: 12, TargetEffect: 207011, ActionType: "原地", BuffTarget: "敌方", TargetSkills: "持续伤害", BuffRateStr: "持续伤害:4*级", BuffDuration: 3, BuffDurationStr: "3", BuffText: "风蚀"},
	{Sect: "蓬莱", Name: "自在逍遥", TargetMode: "单体", TargetCount: 1, Scope: "友方", EffectType: "净化", CostMP: 30, BaseAmount: 0, AttackRate: 0.00, LevelScaling: 0, TargetEffect: 207010, ActionType: "原地"},
	{Sect: "蓬莱", Name: "乙木仙遁", TargetMode: "被动", TargetCount: 0, Scope: "", EffectType: "无", CostMP: 0},
	{Sect: "蓬莱", Name: "回魂咒", TargetMode: "单体", TargetCount: 1, Scope: "友方", EffectType: "复活", CostMP: 25, BaseAmount: 100, AttackRate: 0.15, LevelScaling: 50, TargetEffect: 207010, ActionType: "原地"},
	{Sect: "蓬莱", Name: "如沐春风", TargetMode: "全体", TargetCount: 10, Scope: "友方", EffectType: "净化", CostMP: 30, BaseAmount: 0, AttackRate: 0.00, LevelScaling: 0, TargetEffect: 207010, ActionType: "原地"},
	{Sect: "蓬莱", Name: "三花聚顶", TargetMode: "全体", TargetCount: 10, Scope: "友方", EffectType: "治疗", CostMP: 36, BaseAmount: 200, AttackRate: 0.075, LevelScaling: 80, TargetEffect: 207002, ActionType: "原地", BuffTarget: "友方", TargetSkills: "回血", BuffRateStr: "回血:50+20*(级-1)", BuffDuration: 3, BuffDurationStr: "3", BuffText: "回春"},
	{Sect: "蓬莱", Name: "甘露咒", TargetMode: "单体", TargetCount: 1, Scope: "友方", EffectType: "治疗", CostMP: 15, BaseAmount: 400, AttackRate: 1.80, LevelScaling: 40, TargetEffect: 207002, ActionType: "原地"},
	{Sect: "蓬莱", Name: "梦境缠绕", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "减益", CostMP: 26, BaseAmount: 0, AttackRate: 0.00, LevelScaling: 0, TargetEffect: 209004, ActionType: "原地", BuffTarget: "敌方", TargetSkills: "昏睡", BuffRateStr: "昏睡率:55%+3%*级", BuffDuration: 2, BuffDurationStr: "2", BuffText: "昏睡"},
	{Sect: "蓬莱", Name: "五朝元气", TargetMode: "全体", TargetCount: 10, Scope: "友方", EffectType: "纯增益", CostMP: 0, BaseAmount: 0, AttackRate: 0.00, LevelScaling: 0, TargetEffect: 207010, TargetEffectStr: "207010-10", BuffDisplayVisual: 10, ActionType: "原地", BuffTarget: "友方", TargetSkills: "复合", BuffRateStr: "生命上限:50*级-回血:50*级", BuffDurationStr: "永久", BuffText: "气", CanToggle: true},
	{Sect: "蓬莱", Name: "醍醐灌顶", TargetMode: "单体", TargetCount: 1, Scope: "自身", EffectType: "治疗", CostMP: 40, BaseAmount: 1000, AttackRate: 0.15, LevelScaling: 150, TargetEffect: 207002, ActionType: "原地", BuffTarget: "自身", TargetSkills: "回血", BuffRateStr: "回血:300+30*(级-1)", BuffDuration: 10, BuffDurationStr: "10", BuffText: "醍醐"},

	{Sect: "无双", Name: "无懈可击", TargetMode: "单体", TargetCount: 1, Scope: "自身", EffectType: "纯增益", CostMP: 45, TargetEffect: 207010, ActionType: "原地", BuffTarget: "自身", TargetSkills: "复合", BuffRateStr: "减伤:32%+3.6666667%*(级-1)-全攻:-48%", BuffDuration: 5, BuffDurationStr: "5", BuffText: "无懈", CooldownTurns: 5, HasCooldownTurns: true},
	{Sect: "无双", Name: "东风破", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "物理", CostMP: 22, BaseAmount: 20, AttackRate: 1.00, LevelScaling: 20, TargetEffect: 0, ActionType: "原地", BuffTarget: "敌方", TargetSkills: "物防", BuffRateStr: "物防:-1%*级", BuffDuration: 3, BuffDurationStr: "3", BuffText: "破防"},
	{Sect: "无双", Name: "无双突", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "物理", CostMP: 15, BaseAmount: 280, AttackRate: 1.45, LevelScaling: 26, TargetEffect: 207004, ActionType: "冲刺"},
	{Sect: "无双", Name: "万岳朝宗", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "物理", CostMP: 30, BaseAmount: 160, AttackRate: 0.55, LevelScaling: 16, TargetEffect: 0, ActionType: "冲刺"},
	{Sect: "无双", Name: "横扫千军", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "物理", CostMP: 0, BaseAmount: 190, AttackRate: 0.60, LevelScaling: 18, TargetEffect: 0, ActionType: "冲刺"},
	{Sect: "无双", Name: "威震四方", TargetMode: "多目标", TargetCount: 5, Scope: "敌方", EffectType: "物理", CostMP: 25, BaseAmount: 170, AttackRate: 1.05, LevelScaling: 16, TargetEffect: 306000, ActionType: "原地"},
	{Sect: "无双", Name: "勇者无惧", TargetMode: "被动", TargetCount: 0, Scope: "自身", EffectType: "被动", CostMP: 0, TargetEffect: 0, ActionType: "原地", BuffTarget: "自身", TargetSkills: "面板", BuffRateStr: "物攻:20*级", BuffDurationStr: "永久"},
	{Sect: "无双", Name: "热血沸腾", TargetMode: "被动", TargetCount: 0, Scope: "自身", EffectType: "被动", CostMP: 0, TargetEffect: 0, ActionType: "原地", BuffTarget: "自身", TargetSkills: "面板", BuffRateStr: "生命上限:50*级", BuffDurationStr: "永久"},

	{Sect: "碧云", Name: "暴雨梨花", TargetMode: "多目标", TargetCount: 4, Scope: "敌方", EffectType: "物理", CostMP: 20, BaseAmount: 150, AttackRate: 1.00, LevelScaling: 15, TargetEffect: 209019, ActionType: "原地"},
	{Sect: "碧云", Name: "金钟罩", TargetMode: "单体", TargetCount: 1, Scope: "自身", EffectType: "治疗", CostMP: 15, BaseAmount: 200, AttackRate: 0.00, LevelScaling: 25, TargetEffect: 216000, ActionType: "原地"},

	{Sect: "影舞", Name: "百步穿杨", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "物理", CostMP: 15, BaseAmount: 250, AttackRate: 1.50, LevelScaling: 28, TargetEffect: 207011, ActionType: "冲刺"},
	{Sect: "影舞", Name: "乘风破浪", TargetMode: "多目标", TargetCount: 3, Scope: "敌方", EffectType: "物理", CostMP: 20, BaseAmount: 180, AttackRate: 1.10, LevelScaling: 18, TargetEffect: 208001, ActionType: "冲刺"},
	{Sect: "影舞", Name: "漫天星雨", TargetMode: "多目标", TargetCount: 5, Scope: "敌方", EffectType: "物理", CostMP: 25, BaseAmount: 160, AttackRate: 1.05, LevelScaling: 16, TargetEffect: 209004, ActionType: "原地"},
	{Sect: "碧云", Name: "龙啸九天", TargetMode: "单体", TargetCount: 1, Scope: "敌方宠物", EffectType: "减益", CostMP: 40, TargetEffect: 3050000, TargetEffectStr: "3050000", ActionType: "原地", BuffTarget: "敌方宠物", TargetSkills: "魅惑", BuffRateStr: "魅惑率:55%+3%*级", BuffDuration: 3, BuffDurationStr: "3", BuffText: "魅惑"},

	{Sect: "星魂", Name: "丧魂斩", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "法术", CostMP: 15, BaseAmount: 240, AttackRate: 1.35, LevelScaling: 24, TargetEffect: 207011, ActionType: "冲刺"},
	{Sect: "星魂", Name: "无影催命", TargetMode: "多目标", TargetCount: 3, Scope: "敌方", EffectType: "法术", CostMP: 20, BaseAmount: 170, AttackRate: 1.10, LevelScaling: 17, TargetEffect: 207010, ActionType: "原地"},
	{Sect: "星魂", Name: "疾影索魂", TargetMode: "多目标", TargetCount: 5, Scope: "敌方", EffectType: "法术", CostMP: 25, BaseAmount: 160, AttackRate: 1.00, LevelScaling: 16, TargetEffect: 207017, ActionType: "原地"},

	{Sect: "天玄", Name: "裂地咒", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "法术", CostMP: 15, BaseAmount: 250, AttackRate: 1.35, LevelScaling: 25, TargetEffect: 201004, ActionType: "原地"},
	{Sect: "天玄", Name: "飞沙走石", TargetMode: "多目标", TargetCount: 4, Scope: "敌方", EffectType: "法术", CostMP: 20, BaseAmount: 175, AttackRate: 1.10, LevelScaling: 18, TargetEffect: 209000, ActionType: "原地"},
	{Sect: "天玄", Name: "冥王暴杀", TargetMode: "多目标", TargetCount: 5, Scope: "敌方", EffectType: "法术", CostMP: 25, BaseAmount: 210, AttackRate: 1.25, LevelScaling: 22, TargetEffect: 209003, ActionType: "原地"},
	{Sect: "天玄", Name: "气冲霄汉", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "法术", CostMP: 15, BaseAmount: 230, AttackRate: 1.30, LevelScaling: 22, TargetEffect: 206005, ActionType: "原地"},
	{Sect: "天玄", Name: "风卷残云", TargetMode: "多目标", TargetCount: 3, Scope: "敌方", EffectType: "法术", CostMP: 20, BaseAmount: 180, AttackRate: 1.15, LevelScaling: 19, TargetEffect: 208001, ActionType: "原地"},
	{Sect: "天玄", Name: "莹雪追风", TargetMode: "全体", TargetCount: 10, Scope: "友方", EffectType: "纯增益", CostMP: 38, TargetEffect: 207010, TargetEffectStr: "207010-10", BuffDisplayVisual: 10, ActionType: "原地", BuffTarget: "友方", TargetSkills: "速度", BuffRateStr: "速度:20*级", BuffDurationStr: "3", BuffText: "速"},
	{Sect: "天玄", Name: "苍云之刃", TargetMode: "单体", TargetCount: 1, Scope: "敌方", EffectType: "法术", CostMP: 22, BaseAmount: 500, AttackRate: 1.10, LevelScaling: 40, TargetEffect: 206006, ActionType: "冲刺"},
}

var csvHeaders = []string{
	"门派", "技能名称", "目标模式", "目标人数", "作用对象",
	"伤害类型", "消耗MP", "基础威力", "加成系数", "每级成长",
	"特效编号", "施法动作", "增益目标", "作用技能",
	"增益加成", "持续回合", "增益飘字",
	"页签", "页码", "槽位", "等级上限", "图标编号", "常驻开关", "显示别名",
	"二段威力", "二段系数", "二段成长", "二段特效", "起手特效", "冷却回合",
}

func parseSkillConfigRow(record []string, colMap map[string]int) (SkillConfigRow, bool) {
	getCol := func(names ...string) string {
		for _, name := range names {
			if idx, ok := colMap[name]; ok && idx < len(record) {
				return strings.TrimSpace(record[idx])
			}
		}
		return ""
	}

	name := getCol("技能名称", "Name", "name")
	if name == "" || strings.HasPrefix(name, "#") || strings.HasPrefix(name, "//") {
		return SkillConfigRow{}, false
	}

	row := SkillConfigRow{
		Sect:         getCol("门派", "Sect"),
		Name:         name,
		TargetMode:   getCol("目标模式", "TargetMode"),
		Scope:        getCol("作用对象", "Scope"),
		EffectType:   getCol("伤害类型", "EffectType"),
		ActionType:   getCol("施法动作", "ActionType"),
		BuffTarget:   getCol("增益目标", "BuffTarget", "加给谁"),
		TargetSkills: getCol("作用技能", "TargetSkills", "增益类型", "BuffType"),
		BuffRateStr:  getCol("增益加成", "BuffRate", "提升比例"),
		BuffText:     getCol("增益飘字", "BuffText", "飘字提示"),
		BuffName:     getCol("增益名称", "BuffName"),
	}

	if val, ok := parseFlexibleInt64(getCol("目标人数", "TargetCount")); ok {
		row.TargetCount = int(val)
	}
	if val, ok := parseFlexibleInt64(getCol("消耗MP", "CostMP")); ok {
		row.CostMP = int32(val)
	}
	if val, ok := parseFlexibleInt64(getCol("基础威力", "BaseAmount")); ok {
		row.BaseAmount = int32(val)
	}
	if val, ok := parseFlexibleFloat64(getCol("加成系数", "AttackRate"), false); ok {
		row.AttackRate = val
	}
	if val, ok := parseFlexibleInt64(getCol("每级成长", "LevelScaling")); ok {
		row.LevelScaling = int32(val)
	}
	effRaw := getCol("特效编号", "TargetEffect", "特效", "动画编号", "光效编号", "特效ID")
	row.TargetEffectStr = effRaw

	parseEffectCode := func(s string) (effectID int32, displayVisual int32, pairedSecondEffect int32) {
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, 0, 0
		}
		for _, sep := range []string{"-", ",", "/", "、", " "} {
			if strings.Contains(s, sep) {
				parts := strings.Split(s, sep)
				if len(parts) >= 2 {
					id1, ok1 := parseFlexibleInt64(parts[0])
					id2, ok2 := parseFlexibleInt64(parts[1])
					if ok1 && ok2 {
						if id1 >= 100 && id2 > 0 && id2 < 100 {
							return int32(id1), int32(id2), 0
						} else if id2 >= 100 && id1 > 0 && id1 < 100 {
							return int32(id2), int32(id1), 0
						} else if id1 >= 100 && id2 >= 100 {
							return int32(id1), 0, int32(id2)
						}
					}
				}
			}
		}

		switch {
		case strings.Contains(s, "绿箭头") || strings.Contains(s, "绿色箭头") || strings.Contains(s, "向上箭头") || strings.Contains(s, "小箭头"):
			return 10, 10, 0
		case strings.Contains(s, "红箭头") || strings.Contains(s, "红色箭头") || strings.Contains(s, "向下箭头"):
			return 20, 20, 0
		case strings.Contains(s, "聚气") || strings.Contains(s, "蓝标") || strings.Contains(s, "法力"):
			return 30, 30, 0
		case strings.Contains(s, "暴击") || strings.Contains(s, "星标"):
			return 40, 40, 0
		case strings.Contains(s, "金钟") || strings.Contains(s, "金光") || strings.Contains(s, "护盾") || strings.Contains(s, "光环"):
			return 41, 41, 0
		case strings.Contains(s, "爱心") || strings.Contains(s, "红心") || strings.Contains(s, "回春"):
			return 44, 44, 0
		case strings.Contains(s, "毒") || strings.Contains(s, "绿毒"):
			return 23, 23, 0
		}

		if val, ok := parseFlexibleInt64(s); ok {
			if row.TargetEffectStr == s {
				row.TargetEffectStr = strconv.FormatInt(val, 10)
			}
			if val > 0 && val < 100 {
				return int32(val), int32(val), 0
			}
			return int32(val), 0, 0
		}
		return 0, 0, 0
	}

	var pairedSecondEff int32
	row.TargetEffect, row.BuffDisplayVisual, pairedSecondEff = parseEffectCode(effRaw)
	if pairedSecondEff > 0 {
		row.SecondTargetEffect = pairedSecondEff
		row.SecondTargetEffectStr = strconv.FormatInt(int64(pairedSecondEff), 10)
	}
	durCol := getCol("持续回合", "BuffDuration", "持续时间")
	row.BuffDurationStr = durCol
	if val, ok := parseFlexibleInt64(durCol); ok {
		row.BuffDuration = int(val)
	}

	if row.ActionType == "友方" || row.ActionType == "己方" || row.ActionType == "自身" || row.ActionType == "敌方" || row.ActionType == "队友" || row.ActionType == "全队" {
		if row.BuffTarget == "复合" || strings.Contains(row.TargetSkills, ":") || strings.Contains(row.BuffRateStr, "永久") || strings.Contains(row.BuffRateStr, "回合") {
			row.BuffText = row.BuffDurationStr
			row.BuffDurationStr = row.BuffRateStr
			if v, ok := parseFlexibleInt64(row.BuffDurationStr); ok {
				row.BuffDuration = int(v)
			} else {
				row.BuffDuration = 0
			}
			row.BuffRateStr = row.TargetSkills
			row.TargetSkills = row.BuffTarget
			row.BuffTarget = row.ActionType
			row.ActionType = "原地"
		}
	}

	row.Tab = getCol("页签", "Tab", "标签", "类别")
	if val, ok := parseFlexibleInt64(getCol("页码", "Page", "分页面")); ok {
		row.Page = int(val)
	}
	if val, ok := parseFlexibleInt64(getCol("槽位", "Slot", "行号", "排序")); ok {
		row.Slot = int(val)
	}
	if val, ok := parseFlexibleInt64(getCol("等级上限", "MaxLevel", "满级")); ok {
		row.MaxLevel = int16(val)
	}
	if val, ok := parseFlexibleInt64(getCol("图标编号", "IconID", "图标", "切片编号")); ok {
		row.IconID = int32(val)
	}
	toggleStr := getCol("常驻开关", "CanToggle", "开关", "常驻")
	row.CanToggle = (toggleStr == "是" || toggleStr == "1" || toggleStr == "true" || toggleStr == "开")
	row.DisplayName = getCol("显示别名", "DisplayName", "别名")

	secBaseRaw := getCol("二段威力", "SecondBaseAmount", "二段基础威力")
	row.SecondBaseAmountStr = secBaseRaw
	if val, ok := parseFlexibleInt64(secBaseRaw); ok {
		row.SecondBaseAmount = int32(val)
		row.HasSecondBaseAmount = true
	}

	secRateRaw := getCol("二段系数", "SecondAttackRate", "二段加成系数")
	row.SecondAttackRateStr = secRateRaw
	if val, ok := parseFlexibleFloat64(secRateRaw, true); ok {
		if strings.Contains(secRateRaw, "%") || strings.Contains(secRateRaw, "％") {
			val = val / 100.0
		}
		row.SecondAttackRate = val
	}

	secScaleRaw := getCol("二段成长", "SecondLevelScaling", "二段每级成长")
	row.SecondLevelScalingStr = secScaleRaw
	if val, ok := parseFlexibleInt64(secScaleRaw); ok {
		row.SecondLevelScaling = int32(val)
		row.HasSecondLevelScaling = true
	}

	secEffRaw := getCol("二段特效", "SecondTargetEffect", "二段特效编号")
	if secEffRaw != "" {
		row.SecondTargetEffectStr = secEffRaw
		if secEff, _, _ := parseEffectCode(secEffRaw); secEff > 0 {
			row.SecondTargetEffect = secEff
			row.SecondTargetEffectStr = strconv.FormatInt(int64(secEff), 10)
		}
	}

	casterEffRaw := getCol("起手特效", "CasterEffect", "自身特效", "施法者特效")
	if casterEffRaw != "" {
		row.CasterEffectStr = casterEffRaw
		if cEff, _, _ := parseEffectCode(casterEffRaw); cEff > 0 {
			row.CasterEffect = cEff
			row.CasterEffectStr = strconv.FormatInt(int64(cEff), 10)
		}
	}

	cdRaw := getCol("冷却回合", "CooldownTurns", "冷却", "CD")
	if cdRaw != "" {
		if val, ok := parseFlexibleInt64(cdRaw); ok {
			if val < 0 {
				val = 0
			}
			row.CooldownTurns = int(val)
			row.HasCooldownTurns = true
		}
	}

	return row, true
}

// ReadSkillRowsFromCSV 从 CSV 读取技能配置，兼容 UTF-8(含 BOM)/UTF-16/GB18030 及逗号/制表符/分号分隔
func ReadSkillRowsFromCSV(filePath string) ([]SkillConfigRow, error) {
	rows, _, err := readSkillRowsWithMeta(filePath)
	return rows, err
}

func readSkillRowsWithMeta(filePath string) ([]SkillConfigRow, bool, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, false, err
	}

	records, _, isCanonical, err := readTabularRecords(data)
	if err != nil {
		return nil, false, fmt.Errorf("parse skills csv: %w", err)
	}
	if len(records) == 0 {
		return nil, false, fmt.Errorf("skills csv is empty: %s", filePath)
	}

	colMap := make(map[string]int)
	for i, h := range records[0] {
		cleanH := strings.Trim(strings.TrimSpace(h), "\ufeff\"'")
		if cleanH != "" {
			colMap[cleanH] = i
		}
	}

	hasNameCol := false
	for _, key := range []string{"技能名称", "Name", "name"} {
		if _, ok := colMap[key]; ok {
			hasNameCol = true
			break
		}
	}
	if !hasNameCol {
		return nil, false, fmt.Errorf("skills csv missing required header 技能名称: %s", filePath)
	}

	var rows []SkillConfigRow
	for _, record := range records[1:] {
		if len(record) == 0 {
			continue
		}
		if row, ok := parseSkillConfigRow(record, colMap); ok {
			rows = append(rows, row)
		}
	}

	return rows, isCanonical, nil
}

// SaveSkillsToCSV 将技能配置写回 UTF-8 BOM 格式的 CSV 文件
func SaveSkillsToCSV(filePath string, rows []SkillConfigRow) error {
	dir := filepath.Dir(filePath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("create dir %s: %w", dir, err)
		}
	}

	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	writer := csv.NewWriter(&buf)
	writer.UseCRLF = true
	if err := writer.Write(csvHeaders); err != nil {
		return err
	}

	for _, r := range rows {
		rateStr := r.BuffRateStr
		if rateStr == "" && r.BuffRate != 0 {
			rateStr = fmt.Sprintf("%.0f%%", r.BuffRate*100)
		}

		targetSkills := r.TargetSkills
		if targetSkills == "" {
			targetSkills = r.BuffType
		}

		durText := r.BuffDurationStr
		if durText == "" {
			if r.BuffDuration > 0 {
				durText = strconv.Itoa(r.BuffDuration)
			}
		}

		effVal := strconv.Itoa(int(r.TargetEffect))
		if r.TargetEffectStr != "" {
			effVal = r.TargetEffectStr
		} else if r.BuffDisplayVisual > 0 && r.TargetEffect > 0 && r.TargetEffect != r.BuffDisplayVisual {
			effVal = fmt.Sprintf("%d-%d", r.TargetEffect, r.BuffDisplayVisual)
		} else if r.TargetEffect == 0 && r.BuffDisplayVisual > 0 {
			effVal = strconv.Itoa(int(r.BuffDisplayVisual))
		}

		toggleStr := "否"
		if r.CanToggle {
			toggleStr = "是"
		}
		secondBaseStr := r.SecondBaseAmountStr
		if r.HasSecondBaseAmount {
			secondBaseStr = strconv.Itoa(int(r.SecondBaseAmount))
		}
		secondRateStr := r.SecondAttackRateStr
		if r.SecondAttackRate > 0 {
			secondRateStr = strconv.FormatFloat(r.SecondAttackRate, 'f', 2, 64)
		}
		secondScaleStr := r.SecondLevelScalingStr
		if r.HasSecondLevelScaling {
			secondScaleStr = strconv.Itoa(int(r.SecondLevelScaling))
		}
		secondEffStr := r.SecondTargetEffectStr
		if r.SecondTargetEffect > 0 && secondEffStr == "" {
			secondEffStr = strconv.Itoa(int(r.SecondTargetEffect))
		}
		casterEffStr := r.CasterEffectStr
		if r.CasterEffect > 0 && casterEffStr == "" {
			casterEffStr = strconv.Itoa(int(r.CasterEffect))
		}
		cooldownStr := ""
		if r.CooldownTurns > 0 {
			cooldownStr = strconv.Itoa(r.CooldownTurns)
		}
		record := []string{
			r.Sect,
			r.Name,
			r.TargetMode,
			strconv.Itoa(r.TargetCount),
			r.Scope,
			r.EffectType,
			strconv.Itoa(int(r.CostMP)),
			strconv.Itoa(int(r.BaseAmount)),
			strconv.FormatFloat(r.AttackRate, 'f', 2, 64),
			strconv.Itoa(int(r.LevelScaling)),
			effVal,
			r.ActionType,
			r.BuffTarget,
			targetSkills,
			rateStr,
			durText,
			r.BuffText,
			r.Tab,
			strconv.Itoa(r.Page),
			strconv.Itoa(r.Slot),
			strconv.Itoa(int(r.MaxLevel)),
			strconv.Itoa(int(r.IconID)),
			toggleStr,
			r.DisplayName,
			secondBaseStr,
			secondRateStr,
			secondScaleStr,
			secondEffStr,
			casterEffStr,
			cooldownStr,
		}
		if err := writer.Write(record); err != nil {
			return err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return err
	}

	return atomicWriteFile(filePath, buf.Bytes())
}

// FindSkillsCSVPath 查找技能 CSV 文件路径
func FindSkillsCSVPath() string {
	if env := os.Getenv("SKILLS_CSV_PATH"); env != "" {
		if _, err := os.Stat(env); err == nil {
			return env
		}
	}
	candidates := []string{
		filepath.Join("config", "skills.csv"),
		"skills.csv",
		filepath.Join("..", "config", "skills.csv"),
		filepath.Join("..", "..", "config", "skills.csv"),
		filepath.Join("data", "skills.csv"),
		filepath.Join("..", "data", "skills.csv"),
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return filepath.Join("config", "skills.csv")
}

var skillReloadMu sync.Mutex

// LoadSkillsFromCSV 从 CSV 加载技能并原子更新注册表，包含行数骤降保护与非标准格式自动写回
func LoadSkillsFromCSV(filePath string) (int, error) {
	rows, isCanonical, err := readSkillRowsWithMeta(filePath)
	if err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, fmt.Errorf("skills csv has no valid skill rows: %s", filePath)
	}

	if !isCanonical {
		if saveErr := SaveSkillsToCSV(filePath, rows); saveErr != nil {
			log.Printf("[SkillConfig] csv loaded, normalize writeback failed: %v", saveErr)
		} else {
			log.Printf("[SkillConfig] normalized csv to UTF-8 BOM: %s", filePath)
		}
	}

	skillMu.Lock()
	if lastLoadedCSVPath != "" && filepath.Clean(lastLoadedCSVPath) == filepath.Clean(filePath) && lastLoadedCSVRowCount >= 50 && len(rows) < 10 {
		prevCount := lastLoadedCSVRowCount
		skillMu.Unlock()
		return 0, fmt.Errorf("skills csv row count dropped abnormally (%d -> %d), keep existing data", prevCount, len(rows))
	}
	for _, row := range rows {
		registerSkillRowLocked(row)
	}
	lastLoadedCSVPath = filePath
	lastLoadedCSVRowCount = len(rows)
	if fi, err := os.Stat(filePath); err == nil {
		lastLoadedModTime = fi.ModTime()
	}
	skillMu.Unlock()

	return len(rows), nil
}

// ReloadSkills 重载技能配置表
func ReloadSkills() (int, error) {
	skillReloadMu.Lock()
	defer skillReloadMu.Unlock()
	skillMu.RLock()
	path := lastLoadedCSVPath
	skillMu.RUnlock()
	if path == "" {
		path = FindSkillsCSVPath()
	}
	return LoadSkillsFromCSV(path)
}

// CheckAndReloadIfModified 检查技能 CSV 修改时间并在变更时自动重载
func CheckAndReloadIfModified() bool {
	skillReloadMu.Lock()
	defer skillReloadMu.Unlock()

	skillMu.RLock()
	path := lastLoadedCSVPath
	prevMod := lastLoadedModTime
	skillMu.RUnlock()

	if path == "" {
		path = FindSkillsCSVPath()
	}
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}
	if !fi.ModTime().After(prevMod) {
		return false
	}
	count, err := LoadSkillsFromCSV(path)
	if err != nil {
		log.Printf("[SkillConfig] reload failed, keeping current table: %v", err)
		skillMu.Lock()
		lastLoadedModTime = fi.ModTime()
		skillMu.Unlock()
		return false
	}
	log.Printf("[SkillConfig] reloaded %s (%d skills)", path, count)
	return true
}

// InitSkills 初始化技能配置表
func InitSkills() error {
	registerDefaultSectBattleSkillLogics()
	path := FindSkillsCSVPath()
	if _, err := os.Stat(path); err == nil {
		count, err := LoadSkillsFromCSV(path)
		if err == nil {
			log.Printf("[SkillConfig] loaded %s (%d skills)", path, count)
			return nil
		}
		log.Printf("[SkillConfig] load csv failed, using defaults: %v", err)
	} else {
		if err := SaveSkillsToCSV(path, DefaultSectSkillRows); err == nil {
			log.Printf("[SkillConfig] wrote default csv: %s", path)
		}
	}

	for _, row := range DefaultSectSkillRows {
		RegisterSkillRow(row)
	}
	log.Printf("[SkillConfig] loaded %d built-in skills", len(DefaultSectSkillRows))
	return nil
}

func init() {
	registerDefaultSectBattleSkillLogics()
	for _, row := range DefaultSectSkillRows {
		RegisterSkillRow(row)
	}
	path := FindSkillsCSVPath()
	if _, err := os.Stat(path); err == nil {
		LoadSkillsFromCSV(path)
	}
}
