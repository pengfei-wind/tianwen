package skill

import (
	"fmt"

	"tw_wind/config"
)

var descriptionTable = map[string]string{
	"剑气通天": "消耗全部怒气，治疗友方单体生命，并附加每回合回复生命的治疗效果，持续5回合。",
	"心剑回锋": "招架对方攻击时还击，造成雷系法术伤害。",
	"五岳剑阵": "坚如五岳的剑阵，令己方全员攻击、防御值提高，并降低受到的物理暴击伤害。每人同一时间只能施放一种剑阵，且同类剑阵效果不能叠加。",
	"剑气纵横": "消耗全部怒气，纵横无尽的剑气，令己方全员攻击与物理伤害提高，持续4回合。多个剑气纵横效果不叠加。",
	"飞云剑阵": "仙风云体的剑阵，令己方全员速度与物理暴击几率提高。每人同一时间只能施放一种剑阵，且同类剑阵效果不能叠加。",
	"五雷轰法": "蜀山最强守护飞剑，消耗全部怒气，令己方全体受到的所有伤害减少，持续4回合。",
	"御剑飞天": "平时使用，可瞬间返回自己的门派。",
	"万剑归宗": "召唤万千飞剑齐落，对敌方至多3个目标造成群体物理剑伤。",
	"静心咒":  "运转清心咒诀，为己方单个目标回复生命并解除所有不良效果。",
	"天雷斩":  "引动九天玄雷劈击敌方单体造成雷系法术伤害，并有几率封印目标物理技能2回合。",
	"夺魂斩":  "蜀山斩妖剑法，单体2连击并导致目标在3回合内持续掉血，冷却4回合，此技能不受物理与法术技能封印影响。",
	"神剑闪华": "御使飞剑化作剑芒倾泻而下，对敌方至多5个目标造成群体物理剑伤。",
	"剑宗专精": "蜀山独有的派系技能，以剑驭气，自身物攻不变，能将自身的一定比例的物理攻击转化为法术攻击。",
	"无双突":  "疾驰突刺敌方单体目标，造成高额物理穿刺伤害。",
	"东风破":  "凝聚劲风直击敌方单体造成物理伤害，并降低目标物理防御持续三回合。",
	"无懈可击": "运转护体罡气大幅降低自身受到的所有伤害，期间自身攻击力有所降低。",
	"勇者无惧": "被动常驻心法，习得后直接提升自身物理攻击力，随技能等级提升而增强。",
	"热血沸腾": "被动常驻体术，习得后直接提升自身生命上限，随技能等级提升而增强。",
	"万岳朝宗": "凝聚内力连续冲刺攻击敌方单体三次，施放后自身需休息一回合。",
	"横扫千军": "消耗自身气血连续冲刺攻击敌方单体四次，施放后自身需休息一回合。",
	"回马枪":  "被动常驻枪法，攻击敌方时有一定几率追加一次回马枪伤害，不占用战斗出手。",
	"威震四方": "震荡真气横扫敌方至多5个目标，威慑四方。",
	"丧魂斩":  "攻击敌方至多5个目标，造成75%物理伤害并附带额外伤害。",
	"毒牙斩":  "攻击敌方单体，提高伤害并使对方中毒，中毒效果最高可叠加3层，持续5回合。",
	"无影催命": "攻击敌方单体的暗杀刀法，提高伤害，需要残影诀状态。",
	"残影诀":  "影舞门暗杀身法，使用后遁入暗影并提高速度，残影诀状态下可使用各种后续技能。",
	"移行换影": "平时使用，可瞬间返回自己的门派。",
	"残影心法": "影舞门暗杀心法，学习后可在进入战斗时自动使用1级残影诀。",
	"疾影索魂": "攻击敌方一排的暗杀刀法，造成110%普通攻击+额外伤害。需要残影诀状态，技能使用后休息一回合。",
	"血影狂刀": "连续攻击单体6次的暗杀刀法，需要残影诀状态，使用后休息一回合，并脱离残影诀状态。",
	"天目":   "开启后仅对自身生效，提高必杀攻击值，提升物理暴击几率。",
	"空冥":   "开启后仅对自身生效，提高自身法术防御力。",
	"暗影突袭": "攻击敌方单体的暗杀刀法，令目标昏迷1回合且2回合内无法使用法术（不包含装备特技），使用后脱离残影诀状态。",
	"绝影身法": "消耗全部怒气，降低自身受到的所有法术伤害，持续4回合。",
	"百步穿杨": "百步之外张弓连射敌方单体，箭矢精准致命。",
	"双龙之箭": "连发双矢直取敌方单体，两段独立计算暴击，防御与护卫仅能格挡第一箭。",
	"神龙摆尾": "被动常驻身法，受敌方攻击后有一定几率以弓箭反击攻击者，不占用战斗出手。",
	"凝霜之箭": "射出寒霜箭矢攻击敌方，有几率冻结目标1至3回合。",
	"龙啸九天": "发出摄魂龙啸魅惑敌方出战宠物。",
	"亢龙有悔": "运转龙息灵韵滋养己方出战宠物，立即为其恢复30%气血上限及随技能等级提升的额外气血。",
	"乘风破浪": "借风势催动箭雨破浪而出，攻击敌方多个目标。",
	"流星赶月": "连射星矢打击敌方至多5个目标，并降低目标速度3回合。",
	"漫天星雨": "万箭化作星雨倾泻而下，同时打击敌方至多5个目标。",
	"三昧真火": "攻击敌方单个目标，造成120%的法术攻击+额外伤害。",
	"天火燎原": "攻击敌方九个目标，对每个目标造成50%的法术攻击+额外伤害。",
	"唤雷咒":  "使自身雷系法术伤害提升，无法被驱散，持续4回合，冷却5回合。",
	"火海刀山": "攻击敌方单个目标，造成110%的法术攻击+额外伤害。",
	"离火攻心": "攻击敌方多个目标，对每个目标造成90%的法术攻击+额外伤害。",
	"九天神雷": "攻击敌方五个目标，对每个目标造成90%的法术攻击+额外伤害。",
	"雷霆万钧": "攻击敌方单个目标，造成120%的法术攻击+额外伤害。",
	"飞仙护体": "开启后全队获得仙灵护体，兼顾减伤与每回合气血恢复。",
	"雷神护体": "开启后全队受雷神庇佑，显著提升法术攻击与法术暴击。",
	"海纳百川": "消耗法力恢复自身全部气血，并在随后3回合内每回合自动恢复四分之一气血，自身物防与法防减半持续5回合，期间无法清除且5回合内无法再次施放。",
	"明镜止水": "消耗自身全部怒气，回复自身法力。",
	"烈风舞":  "对敌方至多5个目标施放风行法术攻击，并造成持续3回合的持续伤害效果。",
	"自在逍遥": "解除己方单体的法术封印效果。",
	"乙木仙遁": "平时使用，可瞬间返回自己的门派。",
	"回魂咒":  "复活己方单体并回复其生命，对存活友方使用则直接治疗。",
	"如沐春风": "清除己方全员1个不良法术效果、1个不良诅咒效果、1个不良毒性效果。",
	"三花聚顶": "回复己方全体生命，并附加持续3回合的持续治疗效果。",
	"甘露咒":  "引天地甘露垂降，瞬间为己方单个目标回复丰沛生命。",
	"梦境缠绕": "令敌方单体昏睡，持续2回合，受到攻击后自动苏醒。",
	"五朝元气": "蓬莱守护法阵，开启后提高己方全员生命上限并每回合恢复生命，同类法阵效果不可叠加。",
	"醍醐灌顶": "回复自身气血，并附加持续10回合的持续治疗效果。",
	"神秘咒语": "运转神秘咒诀，为己方单个目标回复生命并解除所有不良效果。",
	"裂地咒":  "裂地催动土石重压敌方单体，造成强力土系法术伤害。",
	"飞沙走石": "卷动飞沙走石席卷敌阵多个目标，造成群体法术伤害。",
	"冥王暴杀": "引冥府杀意轰击敌方至多5个目标，造成毁灭法伤。",
	"气冲霄汉": "催动浩然灵气直贯敌方单体，造成凌厉法术打击。",
	"风卷残云": "卷起霜风横扫敌方多个目标，造成范围风属性法术伤害。",
	"莹雪追风": "施展追风秘术，提升己方全员行动速度。",
	"倒转乾坤": "被动常驻秘法，受到法术伤害时有30%几率回复自身固定生命值。",
	"苍云之刃": "疾冲至敌方单体身前挥刃直击，造成强力风属性法术伤害。",
	"天霜落":  "水属性法术重击敌方单体，首次命中额外造成10%最大生命的无视防御真实伤害并施加3回合虚弱。",
	"玄晶斩":  "凝聚玄晶水波攻击敌方多个目标，造成范围水属性法术伤害，并有30%几率驱散目标一个随机增益效果。",
	"冰心诀":  "运转冰心灵气，为生命值百分比最低的4个己方单位恢复气血。",
	"轮回决":  "施展轮回秘法复活一名倒地的友方单位并恢复气血，对存活友方使用则直接治疗，冷却3回合。",
	"乾坤妙法": "消耗自身全部怒气，提升己方全员造成的伤害。",
	"甘泽心法": "运转甘泽灵韵，清除己方全员身上的所有负面状态。",
	"灵动九天": "开启后全队获得常驻增益，提升己方全员法术攻击力与法术暴击几率。",
	"寒露化雨": "开启后全队获得常驻增益，降低己方全员受到的暴击伤害并于每回合开始前自动回复法力。",
	"强身术":  "夯实周身筋骨底蕴，永久提升气血上限。",
	"冥想法":  "静心凝神吐纳灵气，永久拓展法力上限。",
	"遁地术":  "施展土行遁法，瞬间传回门派或安全区域。",
	"炼药术":  "研习草木丹方与火候，提升炼制各类丹药的品质。",
	"烹饪术":  "精通佳肴烹调之法，产出恢复生命与法力的美食。",
	"锻造术":  "锤炼神兵宝甲的根基技艺，助力打造高阶神装。",
}

// Description 返回技能详情页展示的招式说明文案
func Description(name string, tab int, logic *config.SkillLogic, canToggle bool) string {
	if spec, ok := LookupTongXiuSpec(name); ok {
		if spec.CustomDesc != "" {
			return spec.CustomDesc
		}
		return fmt.Sprintf("永久提升自身%s，每级提升%d点。", spec.EffectUnitLabel, spec.EffectPerLevel)
	}
	if desc, ok := descriptionTable[name]; ok {
		return desc
	}
	if logic != nil {
		targetText := "单体目标"
		switch logic.TargetMode {
		case config.SkillTargetMulti:
			if logic.TargetCount > 1 {
				targetText = fmt.Sprintf("%d个目标", logic.TargetCount)
			} else {
				targetText = "多个目标"
			}
		case config.SkillTargetAll:
			targetText = "全体目标"
		case config.SkillTargetRandom:
			targetText = "随机目标"
		}
		if logic.Buff != nil && logic.Formula.EffectType == 0 {
			if canToggle || logic.Buff.IsPermanent {
				return fmt.Sprintf("开启后于战斗中自动生效，持续强化己方%s作战能力。", targetText)
			}
			return fmt.Sprintf("施加持续增益状态，强化己方%s战斗属性。", targetText)
		}
		switch logic.Formula.EffectType {
		case config.EffectTypePhysicalDamage:
			return fmt.Sprintf("消耗%d法力攻击敌方%s，造成物理伤害。", logic.CostMP, targetText)
		case config.EffectTypeMagicalDamage:
			return fmt.Sprintf("消耗%d法力施法攻击敌方%s，造成法术伤害。", logic.CostMP, targetText)
		case config.EffectTypeHealHP:
			return fmt.Sprintf("消耗%d法力滋养己方%s，恢复生命值。", logic.CostMP, targetText)
		case config.EffectTypeHealMP:
			return fmt.Sprintf("消耗%d法力调和灵脉，为己方%s恢复法力值。", logic.CostMP, targetText)
		}
	}
	switch tab {
	case TabMenXiu:
		return "门派心法修行，研习等级越高则基础战力提升越显著。"
	case TabTongXiu:
		return "修真界通用秘术，提升人物基础底蕴与生存能力。"
	case TabLife:
		return "日常采集与制作技艺，提升生活产出与专精等级。"
	default:
		return "本门传承秘技，随技能等级提升逐步增强实战威力。"
	}
}

func chineseTargetCountWord(n int) string {
	switch n {
	case 1:
		return "单"
	case 2:
		return "两"
	case 3:
		return "三"
	case 4:
		return "四"
	case 5:
		return "五"
	case 6:
		return "六"
	case 7:
		return "七"
	case 8:
		return "八"
	case 9:
		return "九"
	case 10:
		return "十"
	default:
		return fmt.Sprintf("%d", n)
	}
}

func skillFormulaExtraDamage(logic *config.SkillLogic, fallbackBase, fallbackScale int32, lvl int32) int32 {
	if logic != nil {
		return logic.Formula.BaseAmount + logic.Formula.LevelScaling*(lvl-1)
	}
	return fallbackBase + fallbackScale*(lvl-1)
}

func skillFormulaRatePercent(logic *config.SkillLogic, fallback int) int {
	if logic != nil && logic.Formula.AttackRate > 0 {
		return int(logic.Formula.AttackRate*100 + 0.5)
	}
	return fallback
}

// DescriptionAtLevel 返回技能在指定等级下的动态效果描述
func DescriptionAtLevel(name string, tab int, level int16, logic *config.SkillLogic, canToggle bool) string {
	lvl := int32(level)
	if lvl < 1 {
		lvl = 1
	}
	if spec, ok := LookupTongXiuSpec(name); ok {
		if spec.CustomLevelDesc != nil {
			return spec.CustomLevelDesc(lvl)
		}
		return fmt.Sprintf("%s提升%d点。", spec.EffectUnitLabel, spec.EffectPerLevel*lvl)
	}
	switch name {
	case "离火攻心":
		targets := 2
		if logic != nil && logic.TargetCountFunc != nil {
			targets = logic.TargetCountFunc(lvl)
		} else if lvl >= 6 {
			targets = 3
		}
		ratePct := skillFormulaRatePercent(logic, 90)
		extra := skillFormulaExtraDamage(logic, 48, 48, lvl)
		return fmt.Sprintf("攻击敌方%s个目标，对每个目标造成%d%%的法术攻击+额外%d点伤害。", chineseTargetCountWord(targets), ratePct, extra)
	case "唤雷咒":
		pct := 40 + int(lvl)
		dur := 4
		cd := 5
		if logic != nil {
			if logic.Buff != nil {
				for _, eff := range logic.Buff.Effects {
					if eff.EffectKey == "雷伤" {
						pct = int(eff.Calc(lvl)*100 + 0.5)
						break
					}
				}
				if logic.Buff.Duration > 0 {
					dur = logic.Buff.Duration
				}
			}
			if logic.CooldownTurns > 0 {
				cd = logic.CooldownTurns
			}
		}
		return fmt.Sprintf("使自身雷系法术伤害提升%d%%，无法被驱散，持续%d回合，冷却%d回合。", pct, dur, cd)
	case "九天神雷":
		ratePct := skillFormulaRatePercent(logic, 90)
		extra := skillFormulaExtraDamage(logic, 50, 50, lvl)
		return fmt.Sprintf("攻击敌方五个目标，对每个目标造成%d%%的法术攻击+额外%d点伤害。", ratePct, extra)
	case "雷霆万钧":
		ratePct := skillFormulaRatePercent(logic, 120)
		extra := skillFormulaExtraDamage(logic, 70, 70, lvl)
		return fmt.Sprintf("攻击敌方单个目标，造成%d%%的法术攻击+额外%d点伤害。", ratePct, extra)
	case "三昧真火":
		ratePct := skillFormulaRatePercent(logic, 120)
		extra := skillFormulaExtraDamage(logic, 60, 60, lvl)
		return fmt.Sprintf("攻击敌方单个目标，造成%d%%的法术攻击+额外%d点伤害。", ratePct, extra)
	case "天火燎原":
		ratePct := skillFormulaRatePercent(logic, 50)
		extra := skillFormulaExtraDamage(logic, 40, 40, lvl)
		return fmt.Sprintf("攻击敌方九个目标，对每个目标造成%d%%的法术攻击+额外%d点伤害。", ratePct, extra)
	case "火海刀山":
		ratePct := skillFormulaRatePercent(logic, 110)
		extra := skillFormulaExtraDamage(logic, 55, 55, lvl)
		return fmt.Sprintf("攻击敌方单个目标，造成%d%%的法术攻击+额外%d点伤害。", ratePct, extra)
	case "飞仙护体":
		reducePct := 5.0 + 0.2*float64(lvl)
		regen := 50 + 5*int(lvl)
		return fmt.Sprintf("开启后己方全员受到伤害降低%.1f%%，每回合回复%d点生命。", reducePct, regen)
	case "雷神护体":
		magAtk := 50 + 2*int(lvl)
		critPct := 10.0 + 0.2*float64(lvl)
		return fmt.Sprintf("开启后己方全员法术攻击提升%d点，法术暴击几率提升%.1f%%。", magAtk, critPct)
	case "疾影索魂":
		ratePct := skillFormulaRatePercent(logic, 110)
		extra := skillFormulaExtraDamage(logic, 45, 45, lvl)
		return fmt.Sprintf("攻击敌方一排的暗杀刀法，造成%d%%普通攻击+%d点伤害。需要残影诀状态，技能使用后休息一回合。", ratePct, extra)
	default:
		return Description(name, tab, logic, canToggle)
	}
}

// UpgradeRequirement 返回指定等级升级所需的角色等级、银两与修为
func UpgradeRequirement(level int16) (reqLevel int, silverCost, cultCost int32) {
	reqLevel = int(level)*3 + 1
	cost := NormalTongXiuCoinAndCultCost(int(level) + 1)
	silverCost = int32(cost)
	cultCost = int32(cost)
	return reqLevel, silverCost, cultCost
}
