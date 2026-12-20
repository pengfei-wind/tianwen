package skill

import (
	"fmt"

	"tw_wind/config"
)

var descriptionTable = map[string]string{
	"御剑诀":  "御使飞剑直击敌方单个目标，造成凌厉物理剑伤。",
	"万剑归宗": "召唤万千飞剑齐落，对敌方至多5个目标造成群体剑气伤害。",
	"剑气纵横": "催动护身剑气激荡而出，重创近身之敌。",
	"仙剑护体": "开战后自动运转护体剑罡，为己方全员提供减伤与灵力守护。",
	"人剑合一": "凝剑气于一瞬间爆发，追求极致穿透杀伤。",
	"无双突":  "疾驰突刺敌方单体目标，造成高额物理穿刺伤害。",
	"横扫千军": "挥舞长兵横扫千军之势，猛烈打击敌方目标。",
	"威震四方": "震荡真气横扫敌方至多5个目标，威慑四方。",
	"丧魂斩":  "隐匿身形暴起一斩，对敌方单体造成凌厉物理重击。",
	"百步穿杨": "百步之外张弓连射敌方单体，箭矢精准致命。",
	"双龙之箭": "连发双矢直取敌方单体，两段独立计算暴击，防御与护卫仅能格挡第一箭。",
	"神龙摆尾": "被动常驻身法，受敌方攻击后有一定几率以弓箭反击攻击者，不占用战斗出手。",
	"凝霜之箭": "射出寒霜箭矢攻击敌方，有几率冻结目标1至3回合。",
	"龙啸九天": "发出摄魂龙啸魅惑敌方出战宠物，有几率使其在接下来3回合无视主人指令，每回合以普通攻击攻击己方人物（仅对宠物生效）。",
	"亢龙有悔": "运转龙息灵韵滋养己方出战宠物，立即为其恢复30%气血上限及随技能等级提升的额外气血。",
	"乘风破浪": "借风势催动箭雨破浪而出，攻击敌方多个目标。",
	"流星赶月": "连射星矢打击敌方至多5个目标，并降低目标速度3回合。",
	"漫天星雨": "万箭化作星雨倾泻而下，同时打击敌方至多5个目标。",
	"三昧真火": "凝聚三昧真火灼烧敌方单体，造成炽烈法术伤害。",
	"天火燎原": "唤动天火焚烧敌阵全体，造成范围法术灼伤。",
	"九天神雷": "引九霄神雷劈落，对敌方至多5个目标造成雷系法伤。",
	"雷霆万钧": "汇聚雷霆万钧之力轰击敌方单体，爆发极高雷系法伤。",
	"飞仙护体": "开启后全队获得仙灵护体，兼顾减伤与每回合气血恢复。",
	"雷神护体": "开启后全队受雷神庇佑，显著提升法术攻击与法术暴击。",
	"海纳百川": "运转柔和水元灵气，大幅恢复己方单个目标的气血。",
	"烈风舞":  "卷起狂风袭扰敌方至多5个目标，造成范围风系法伤。",
	"如沐春风": "指定驱散己方1个目标所有不良状态，一定几率额外驱散己方其他目标所有不良状态。",
	"三花聚顶": "汇聚三花灵韵润泽己方至多5个目标，群体恢复大量气血。",
	"甘露咒":  "引天地甘露垂降，瞬间为己方单个目标回复丰沛生命。",
	"裂地咒":  "裂地催动土石重压敌方单体，造成强力土系法术伤害。",
	"飞沙走石": "卷动飞沙走石席卷敌阵多个目标，造成群体法术伤害。",
	"冥王暴杀": "引冥府杀意轰击敌方至多5个目标，造成毁灭法伤。",
	"气冲霄汉": "催动浩然灵气直贯敌方单体，造成凌厉法术打击。",
	"风卷残云": "卷起霜风横扫敌方多个目标，造成范围风属性法术伤害。",
	"莹雪追风": "施展追风秘术，提升己方全员行动速度。",
	"倒转乾坤": "被动常驻秘法，受到法术伤害时有30%几率回复自身固定生命值。",
	"苍云之刃": "疾冲至敌方单体身前挥刃直击，造成强力风属性法术伤害。",
	"天霜落":  "水属性法术重击敌方单体，首次命中额外造成10%最大生命的无视防御真实伤害（不会致死，最低保留1点生命）并施加3回合虚弱，多名天玄各自独立计算与叠加。",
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

// UpgradeRequirement 返回指定等级升级所需的角色等级、银两与修为
func UpgradeRequirement(level int16) (reqLevel int, silverCost, cultCost int32) {
	reqLevel = int(level)*3 + 1
	silverCost = int32(level)*1200 + 800
	cultCost = int32(level)*300 + 200
	return reqLevel, silverCost, cultCost
}
