package app

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

const (
	trialEnemyUnitID      int32 = 70002
	trialPlayerModelID    int32 = 100411
	trialNormalAttackName       = "普通攻击"

	battleNormalEffectCode int32 = 0
	battleLethalEffectCode int32 = 2

	battleActionNormal        int32 = 1
	battleActionDefend        int32 = 2
	battleActionUseItem       int32 = 3
	battleActionClientInstant int32 = 4
	battleActionClientFloat   int32 = 7
	battleActionGuard         int32 = 9
	battleActionExitSpectate  int32 = 10
	battleActionSkill         int32 = 99
	battleActionFlee          int32 = 201

	battleEffectCurrentHP int32 = 22
	battleEffectCurrentMP int32 = 31
	battleEffectMaxMP     int32 = 32
	battleEffectCurrentSP int32 = 33
	battleEffectCooldown  int32 = 37
	battleEffectStatus    int32 = 50
	battleAutoTimeout           = 25 * time.Second

	battleSubCmdReset     int8 = 0
	battleSubCmdEnterTurn int8 = 1
	battleSubCmdPlayRound int8 = 2
	battleSubCmdFinish    int8 = 4
	battleSubCmdSpectate  int8 = 5
	battleSubCmdUnitFled  int8 = 6

	BattleOutcomeContinue int8 = 0
	BattleOutcomeVictory  int8 = 1
	BattleOutcomeDefeat   int8 = 2
	BattleOutcomeFled     int8 = 3

	defaultBattlePlayerHitDamage int32 = 240
	defaultBattleSkillHitDamage  int32 = 320
	defaultBattleEnemyHitDamage  int32 = 36
	defaultBattleDefendDamage    int32 = 12
	defaultBattleHealAmount      int32 = 240

	trialMonsterHPPercentPerLevel        = 0.30
	trialMonsterAtkPercentPerLevel       = 0.05
	maxBattleUnitDisplayLevel            = 127 // 参战封包单字节可承载的最高显示等级
	defaultBattleSkillMPCost       int32 = 15
	defaultBattleSkillSPGain       int16 = 15
	defaultBattleAttackSPGain      int16 = 10
	defaultBattleDefendSPGain      int16 = 5
)

var (
	battleAckTimeout    = 10 * time.Second
	autoBattleTurnDelay = 500 * time.Millisecond
)

// SetAutoBattleTurnDelayForTest 调整自动战斗回合延迟并返回恢复函数（测试用）
func SetAutoBattleTurnDelayForTest(d time.Duration) func() {
	prev := autoBattleTurnDelay
	if d > 0 {
		autoBattleTurnDelay = d
	}
	return func() {
		autoBattleTurnDelay = prev
	}
}

// ActiveBuff 参战单位身上的持续状态效果
type ActiveBuff struct {
	SkillID        int32
	Name           string
	BuffType       config.BuffType
	Element        string
	TargetSkills   []string
	Rate           float64
	Value          int32
	RemainingTurns int
	IsPermanent    bool
	SkipNextTick   bool // 当回合新施加的状态跳过本回合末的第一次衰减
	DisplayText    string
	DisplayVisual  int32
	SkillLevel     int32
	Effects        []config.BuffEffectStat
}

// BattleAllyCombatant 我方参战角色或组队盟友
type BattleAllyCombatant struct {
	ID            int32 // 战场单位编号（与 CharID 一致）
	CharacterID   int32
	Position      int16 // 我方阵位（1至5为角色，6至10为宠物）
	Name          string
	Title         string
	Level         int16
	Sect          int16 // 门派与种族复合码
	Gender        int8
	ModelID       int32
	HairID        int32
	WeaponImageID int32
	HP            int32
	MaxHP         int32
	MP            int32
	MaxMP         int32
	SP            int16
	MaxSP         int16
	PhysAtk       int32
	MagAtk        int32
	PhysDef       int32
	MagDef        int32
	PhysCrit      int16 // 物理暴击（万分比）
	MagCrit       int16 // 法术暴击（万分比）
	Buffs         []ActiveBuff
}

// BattleEnemyCombatant 敌方参战单位
type BattleEnemyCombatant struct {
	ID          int32
	NPCID       int32
	Position    int16 // 敌方阵位（1至10）
	Name        string
	Title       string
	Level       int16
	Sect        int16
	ModelID     int32
	HP          int32
	MaxHP       int32
	MP          int32
	MaxMP       int32
	PhysAtk     int32
	MagAtk      int32
	PhysDef     int32
	MagDef      int32
	Speed       int16
	CurseResist int16  // 诅咒抗性（万分比，0 时按默认值处理）
	SkillName   string // 指定技能名（为空时普攻）
	Buffs       []ActiveBuff
}

// BattleCommand 客户端通过 OpCode 1041 提交的战斗指令
type BattleCommand struct {
	Action         int32 // 动作类型（普攻 1、防御 2、道具 3、护卫 9、技能 99、逃跑/自动 201）
	Side           int8
	ActorID        int32
	ActorPosition  int32 // 行动者阵位类型（1=人物，2=宠物）
	TargetID       int32
	TargetPosition int32 // 目标阵位类型（1=人物，2=宠物，4=敌方）
	SkillID        int32
	SkillLevel     int32
	Confirmed      int8
	Manual         bool // 是否为手动 10 字段指令
	Trailing       int32
	Legacy         bool // 是否为测试/旧版简化指令
	IsReady101     bool // 是否为 1041/101 就绪确认
}

// BattleEffect OpCode 1059 与 OpCode 1060 中的单条战斗效果记录
type BattleEffect struct {
	EntityID   int32
	Display    int32  // 客户端状态光效编号（非状态数值变动必须为 0）
	Code       int32  // 动作结果码（0=普通，2=致死，100+=状态唯一码）
	EffectType int32  // 效果类型（22=HP，31=MP，32=MaxMP，33=SP，37=冷却，50=头顶状态）
	Delta      int32  // 变动量（负数扣血/扣蓝，正数恢复或状态回合*10）
	Text       string // 飘字文本（如 "-300"、"+200"、"仙剑护体"）
	Trailing   int32  // 尾部标志（通常为 1）
}

// battleSubmittedCommand 同步战场（切磋/组队战）中已解析的玩家回合指令
type battleSubmittedCommand struct {
	cmd       BattleCommand
	logic     *config.SkillLogic
	skillName string
	skillLvl  int16
	itemHeal  int32
	itemMana  int32
	itemName  string
	isAuto    bool
}

// battleOutboundPacket 待在战场锁外发送的封包
type battleOutboundPacket struct {
	dst  *GameSession
	spec *spectateSession
	pkt  *protocol.Packet
}

func flushBattleOutboundPackets(out []battleOutboundPacket) {
	for _, item := range out {
		if item.pkt == nil {
			continue
		}
		if item.spec != nil {
			item.spec.deliver(item.pkt)
			continue
		}
		if item.dst != nil && !item.dst.isClosed() {
			_ = item.dst.SendPacket(item.pkt)
		}
	}
}

// nextBattleEffectKey 生成单场战斗内循环使用的效果序号（1 至 32767）
func nextBattleEffectKey(nextKey *int16) int16 {
	if nextKey == nil {
		return 1
	}
	key := *nextKey
	if key <= 0 {
		key = 1
	}
	if key == 32767 {
		*nextKey = 1
	} else {
		*nextKey = key + 1
	}
	return key
}

// normalizeBattleActionMeta 补齐战斗动作的默认编码与名称
func normalizeBattleActionMeta(actionType, targetEffect int32, actionName string) (int32, string) {
	if actionName == "" {
		actionName = trialNormalAttackName
	}
	if actionType <= 0 {
		if targetEffect > 100 {
			actionType = battleActionSkill
		} else {
			actionType = battleActionNormal
		}
	}
	return actionType, actionName
}

// battleCombatantStats 战斗公式计算用的单位攻防属性
type battleCombatantStats struct {
	UnitID           int32
	Level            int16
	HP               int32
	MaxHP            int32
	MP               int32
	MaxMP            int32
	PhysAtk          int32
	MagAtk           int32
	PhysDef          int32
	MagDef           int32
	PhysCrit         int16
	MagCrit          int16
	CritDamage       int16
	PhysCritResist   int16
	MagCritResist    int16
	DamageBonus      int16
	PhysDamageBonus  int16
	MagDamageBonus   int16
	DamageReduce     int16
	PhysDamageReduce int16
	MagDamageReduce  int16
	PhysFlatDamage   int32
	MagFlatDamage    int32
}

// capturePlayerCombatantStats 提取角色战斗属性，clampMinAtk 为 true 时按 PvE 规则补足最低攻击
func capturePlayerCombatantStats(p *Player, unitID int32, clampMinAtk bool) battleCombatantStats {
	if p == nil {
		return battleCombatantStats{UnitID: unitID}
	}
	physAtk := p.TotalStats.PhysAtk
	magAtk := p.TotalStats.MagAtk
	if clampMinAtk {
		if physAtk < 180 {
			physAtk = 180 + int32(p.Level)*15
		}
		if magAtk < 180 {
			magAtk = 180 + int32(p.Level)*15
		}
	}
	return battleCombatantStats{
		UnitID:           unitID,
		Level:            int16(p.Level),
		HP:               p.HP,
		MaxHP:            p.TotalStats.MaxHP,
		MP:               p.MP,
		MaxMP:            p.TotalStats.MaxMP,
		PhysAtk:          physAtk,
		MagAtk:           magAtk,
		PhysDef:          p.TotalStats.PhysDef,
		MagDef:           p.TotalStats.MagDef,
		PhysCrit:         p.TotalStats.PhysCrit,
		MagCrit:          p.TotalStats.MagCrit,
		CritDamage:       p.TotalStats.CritDamage,
		PhysCritResist:   p.TotalStats.PhysCritResist,
		MagCritResist:    p.TotalStats.MagCritResist,
		DamageBonus:      p.TotalStats.DamageBonus,
		PhysDamageBonus:  p.TotalStats.PhysDamageBonus,
		MagDamageBonus:   p.TotalStats.MagDamageBonus,
		DamageReduce:     p.TotalStats.DamageReduce,
		PhysDamageReduce: p.TotalStats.PhysDamageReduce,
		MagDamageReduce:  p.TotalStats.MagDamageReduce,
		PhysFlatDamage:   p.TotalStats.PhysFlatDamage,
		MagFlatDamage:    p.TotalStats.MagFlatDamage,
	}
}

// populateBattleEnhanceAndCritResist 写入暴击伤害、抗暴与增减伤属性
func populateBattleEnhanceAndCritResist(dst *config.BattleStats, stats CombatStats, isMagical bool) {
	if dst == nil {
		return
	}
	if stats.CritDamage > 15000 {
		dst.CritDamageBonus += float64(stats.CritDamage-15000) / 10000.0
	}
	if isMagical {
		dst.CritResist = float64(stats.MagCritResist) / 10000.0
		dst.EnhanceBonus = float64(stats.MagDamageBonus+stats.DamageBonus) / 10000.0
		dst.EnhanceReduction = float64(stats.MagDamageReduce+stats.DamageReduce) / 10000.0
		return
	}
	dst.CritResist = float64(stats.PhysCritResist) / 10000.0
	dst.EnhanceBonus = float64(stats.PhysDamageBonus+stats.DamageBonus) / 10000.0
	dst.EnhanceReduction = float64(stats.PhysDamageReduce+stats.DamageReduce) / 10000.0
}

// buildConfigBattleStats 合成单位数值与持续状态为 BattleStats
func buildConfigBattleStats(snap battleCombatantStats, buffs []ActiveBuff, isMagical bool) config.BattleStats {
	critRate := 0.08 + float64(snap.PhysCrit)/10000.0
	flatDamage := snap.PhysFlatDamage
	if isMagical {
		critRate = 0.08 + float64(snap.MagCrit)/10000.0
		flatDamage = snap.MagFlatDamage
	}
	base := config.BattleStats{
		ID:              snap.UnitID,
		Level:           int32(snap.Level),
		HP:              snap.HP,
		MaxHP:           snap.MaxHP,
		MP:              snap.MP,
		MaxMP:           snap.MaxMP,
		PhysicalAttack:  snap.PhysAtk,
		MagicalAttack:   snap.MagAtk,
		PhysicalDefense: snap.PhysDef,
		MagicalDefense:  snap.MagDef,
		CritRate:        critRate,
		FlatDamage:      flatDamage,
	}
	populateBattleEnhanceAndCritResist(&base, CombatStats{
		CritDamage:       snap.CritDamage,
		PhysCritResist:   snap.PhysCritResist,
		MagCritResist:    snap.MagCritResist,
		DamageBonus:      snap.DamageBonus,
		PhysDamageBonus:  snap.PhysDamageBonus,
		MagDamageBonus:   snap.MagDamageBonus,
		DamageReduce:     snap.DamageReduce,
		PhysDamageReduce: snap.PhysDamageReduce,
		MagDamageReduce:  snap.MagDamageReduce,
	}, isMagical)
	return applyBuffsToCombatStats(buffs, base, isMagical)
}

// buildEnemyConfigBattleStats 合成敌方单位属性与状态为 BattleStats
func buildEnemyConfigBattleStats(e BattleEnemyCombatant, isMagical bool) config.BattleStats {
	base := config.BattleStats{
		ID:              e.ID,
		Level:           int32(e.Level),
		HP:              e.HP,
		MaxHP:           e.MaxHP,
		MP:              e.MP,
		MaxMP:           e.MaxMP,
		PhysicalAttack:  e.PhysAtk,
		MagicalAttack:   e.MagAtk,
		PhysicalDefense: e.PhysDef,
		MagicalDefense:  e.MagDef,
	}
	return applyBuffsToCombatStats(e.Buffs, base, isMagical)
}

// calcPvENormalAttackDamage 计算我方 PvE 普通攻击伤害
func calcPvENormalAttackDamage(buffedAttacker config.BattleStats, actorLevel int16, physFlatDamage int32, enemy *BattleEnemyCombatant) int32 {
	def := int32(40)
	if enemy != nil && enemy.PhysDef > 0 {
		def = enemy.PhysDef
	}
	dmg := buffedAttacker.PhysicalAttack - def/2 + int32(actorLevel)*12
	if physFlatDamage > 0 {
		dmg += physFlatDamage
	}
	dmg = int32(math.Round(config.ApplyFinalEnhanceDiff(float64(dmg), buffedAttacker.EnhanceBonus, 0)))
	if dmg < defaultBattlePlayerHitDamage {
		dmg = defaultBattlePlayerHitDamage
	}
	return dmg
}

// calcEnemyNormalAttackDamage 计算 PvE 敌方普通攻击伤害
func calcEnemyNormalAttackDamage(enemyPhysAtk int32, buffedTarget config.BattleStats, targetDefending bool, physDamageReduce, damageReduce int16) int32 {
	baseDmg := enemyPhysAtk - buffedTarget.PhysicalDefense/3
	if baseDmg < defaultBattleEnemyHitDamage {
		baseDmg = defaultBattleEnemyHitDamage
	}
	playerDmg := baseDmg
	if targetDefending {
		playerDmg = int32(math.Max(1, float64(playerDmg)*0.3))
	}
	if buffedTarget.DefenseBonus > 0 {
		reduce := buffedTarget.DefenseBonus
		if reduce > 0.85 {
			reduce = 0.85
		}
		playerDmg = int32(math.Max(1, math.Round(float64(playerDmg)*(1.0-reduce))))
	}
	defReduce := physDamageReduce + damageReduce
	if defReduce > 0 {
		blockRate := float64(defReduce) / 10000.0
		if blockRate > 0.85 {
			blockRate = 0.85
		}
		playerDmg = int32(math.Max(1, math.Round(float64(playerDmg)*(1.0-blockRate))))
	}
	return playerDmg
}

// calcSparNormalAttackDamage 计算切磋普通攻击伤害
func calcSparNormalAttackDamage(attacker, defender config.BattleStats, actorLevel int16, targetDefending bool, minDamage int32) int32 {
	dmg := attacker.PhysicalAttack - defender.PhysicalDefense/2 + int32(actorLevel)*4
	if defender.DefenseBonus > 0 {
		dmg = int32(math.Round(float64(dmg) * math.Max(0.2, 1.0-defender.DefenseBonus)))
	}
	if targetDefending {
		dmg = (dmg + 1) / 2
	}
	dmg = int32(math.Round(config.ApplyFinalEnhanceDiff(float64(dmg), attacker.EnhanceBonus, defender.EnhanceReduction)))
	if dmg < minDamage {
		dmg = minDamage
	}
	return dmg
}

// normalizeBattleEnemies 为敌方列表补齐默认编号、站位、模型、门派与生命下限
func normalizeBattleEnemies(enemies []BattleEnemyCombatant) {
	for i := range enemies {
		if enemies[i].ID == 0 {
			enemies[i].ID = trialEnemyUnitID + int32(i)
		}
		if enemies[i].Position <= 0 {
			enemies[i].Position = int16(i + 1)
		}
		if enemies[i].ModelID <= 0 {
			enemies[i].ModelID = trialPlayerModelID
		}
		if enemies[i].Sect == 0 {
			enemies[i].Sect = 41
		}
		if enemies[i].MaxHP <= 0 {
			enemies[i].MaxHP = 600
		}
		if enemies[i].HP <= 0 {
			enemies[i].HP = enemies[i].MaxHP
		}
		if enemies[i].Level <= 0 {
			enemies[i].Level = 1
		}
	}
}

func firstLivingBattleEnemy(enemies []BattleEnemyCombatant) *BattleEnemyCombatant {
	for i := range enemies {
		if enemies[i].HP > 0 {
			return &enemies[i]
		}
	}
	return nil
}

func findLivingBattleEnemy(enemies []BattleEnemyCombatant, id int32) *BattleEnemyCombatant {
	for i := range enemies {
		if enemies[i].ID == id && enemies[i].HP > 0 {
			return &enemies[i]
		}
	}
	return firstLivingBattleEnemy(enemies)
}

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

func buildActiveBuffFromSkill(logic *config.SkillLogic, skillName string, skillLevel int16) ActiveBuff {
	duration := logic.Buff.Duration
	if logic.Buff.IsPermanent || duration <= 0 {
		duration = 99
	}
	ab := ActiveBuff{
		SkillID:        logic.ClientID,
		Name:           logic.Buff.Name,
		BuffType:       logic.Buff.BuffType,
		Element:        logic.Buff.Element,
		TargetSkills:   logic.Buff.TargetSkills,
		Rate:           logic.Buff.Rate,
		Value:          logic.Buff.Value,
		RemainingTurns: duration,
		IsPermanent:    logic.Buff.IsPermanent,
		DisplayText:    logic.Buff.DisplayText,
		DisplayVisual:  logic.Buff.DisplayVisual,
		SkillLevel:     int32(skillLevel),
		Effects:        logic.Buff.Effects,
	}
	if ab.Name == "" {
		ab.Name = skillName
	}
	if ab.DisplayText == "" {
		ab.DisplayText = skillName
	}
	return ab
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
			case "增伤":
				bonus += eff.Calc(bf.SkillLevel)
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
			case config.BuffTypeDamageBonus:
				bonus += bf.Rate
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
			case "闪避":
				out.DodgeRate += v
			case "减伤":
				out.DefenseBonus += v
			case "增伤":
				out.DamageBonus += v
			}
		}

		if len(bf.Effects) == 0 {
			switch bf.BuffType {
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
	return out
}

func buffCode(buff ActiveBuff) int32 {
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
	case config.BuffTypeRegenHP:
		return 44
	case config.BuffTypeDefenseBonus:
		return 41
	case config.BuffTypeCritRateBonus, config.BuffTypeCritDamageBonus, config.BuffTypeMagicalCritRate, config.BuffTypePhysicalCritRate:
		return 40
	case config.BuffTypeRegenMP:
		return 30
	case config.BuffTypeDotDamage:
		return 23
	case config.BuffTypeFreeze:
		return 47
	case config.BuffTypeCounter:
		return 41
	default:
		if buff.Rate < 0 {
			return 20
		}
		return 10
	}
}

// applyFreezeBuffToTarget 按诅咒抗性判定冰冻命中，返回状态或抵抗飘字效果
func applyFreezeBuffToTarget(targetID int32, targetBuffs *[]ActiveBuff, curseResist int16, logic *config.SkillLogic, skillName string, skillLevel int16) BattleEffect {
	baseChance := resolveFreezeBaseChance(logic)
	if frozen, turns := rollFreezeByCurseResist(baseChance, curseResist); frozen {
		ab := resolveBuffFreezeEffect(logic, skillName, skillLevel, turns)
		addOrRefreshBuffInSlice(targetBuffs, ab)
		return buffBattleEffect(targetID, ab, ab.DisplayText)
	}
	return textBattleEffect(targetID, "抵抗")
}

type buffTickOptions struct {
	UnitID          int32
	HP              *int32
	MaxHP           int32
	MP              *int32
	MaxMP           int32
	MinDotDamage    int32
	AllowTypedRegen bool
	SkipEffectRegen bool
}

// tickBuffsEndOfRound 回合末处理状态回血/掉血、衰减与过期清理
func tickBuffsEndOfRound(buffs *[]ActiveBuff, opts buffTickOptions) []BattleEffect {
	if buffs == nil || len(*buffs) == 0 {
		return nil
	}
	var tickEffects []BattleEffect
	kept := make([]ActiveBuff, 0, len(*buffs))
	for i := range *buffs {
		bf := (*buffs)[i]
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		if !opts.SkipEffectRegen && opts.HP != nil && *opts.HP > 0 {
			for _, eff := range bf.Effects {
				v := eff.Calc(bf.SkillLevel)
				switch eff.EffectKey {
				case "回血":
					heal := int32(math.Round(v))
					if eff.IsPercent && opts.MaxHP > 0 {
						heal = int32(math.Round(float64(opts.MaxHP) * v))
					}
					if heal > 0 {
						if actual := applyBattleHealToHP(opts.HP, opts.MaxHP, heal); actual > 0 {
							tickEffects = append(tickEffects, healingBattleEffect(opts.UnitID, actual))
						}
					}
				case "回蓝":
					if opts.MP != nil {
						mana := int32(math.Round(v))
						if eff.IsPercent && opts.MaxMP > 0 {
							mana = int32(math.Round(float64(opts.MaxMP) * v))
						}
						if mana > 0 {
							if actual := applyBattleHealToHP(opts.MP, opts.MaxMP, mana); actual > 0 {
								tickEffects = append(tickEffects, manaTickBattleEffect(opts.UnitID, actual))
							}
						}
					}
				}
			}
		}
		if bf.IsPermanent {
			kept = append(kept, bf)
			continue
		}
		if bf.SkipNextTick {
			bf.SkipNextTick = false
			kept = append(kept, bf)
			continue
		}
		if opts.AllowTypedRegen && opts.HP != nil && *opts.HP > 0 {
			switch bf.BuffType {
			case config.BuffTypeRegenHP:
				if bf.Value > 0 {
					if actual := applyBattleHealToHP(opts.HP, opts.MaxHP, bf.Value); actual > 0 {
						tickEffects = append(tickEffects, healingBattleEffect(opts.UnitID, actual))
					}
				}
			case config.BuffTypeRegenMP:
				if bf.Value > 0 && opts.MP != nil {
					if actual := applyBattleHealToHP(opts.MP, opts.MaxMP, bf.Value); actual > 0 {
						tickEffects = append(tickEffects, manaTickBattleEffect(opts.UnitID, actual))
					}
				}
			case config.BuffTypeDotDamage:
				dmg := bf.Value
				if dmg <= 0 {
					dmg = opts.MinDotDamage
				}
				tickEffects = append(tickEffects, applyBattleDamageToHP(opts.UnitID, opts.HP, dmg))
			}
		}

		bf.RemainingTurns--
		if shouldEmitBuffTick(bf) {
			tickEffects = append(tickEffects, buffTickBattleEffect(opts.UnitID, bf))
		}
		if bf.RemainingTurns > 0 {
			kept = append(kept, bf)
		}
	}
	*buffs = kept
	return tickEffects
}

func damageBattleEffect(targetID, damage, effectCode int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       effectCode,
		EffectType: battleEffectCurrentHP,
		Delta:      -damage,
		Text:       fmt.Sprintf("-%d", damage),
		Trailing:   1,
	}
}

func healingBattleEffect(targetID, heal int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       0,
		EffectType: battleEffectCurrentHP,
		Delta:      heal,
		Text:       fmt.Sprintf("+%d", heal),
		Trailing:   1,
	}
}

func manaRestoreBattleEffect(targetID, amount int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       0,
		EffectType: battleEffectCurrentMP,
		Delta:      amount,
		Text:       fmt.Sprintf("+%d", amount),
		Trailing:   1,
	}
}

func manaTickBattleEffect(targetID, amount int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       0,
		EffectType: battleEffectCurrentMP,
		Delta:      amount,
		Text:       fmt.Sprintf("+%d", amount),
		Trailing:   0,
	}
}

func textBattleEffect(targetID int32, text string) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		EffectType: battleEffectCurrentHP,
		Text:       text,
		Trailing:   1,
	}
}

func applyBattleDamageToHP(targetID int32, hp *int32, dmg int32) BattleEffect {
	*hp -= dmg
	effCode := battleNormalEffectCode
	if *hp <= 0 {
		*hp = 0
		effCode = battleLethalEffectCode
	}
	return damageBattleEffect(targetID, dmg, effCode)
}

func applyBattleHealToHP(val *int32, maxVal, amount int32) int32 {
	actual := amount
	if *val+actual > maxVal {
		actual = maxVal - *val
	}
	if actual < 0 {
		actual = 0
	}
	*val += actual
	return actual
}

func resolveBattleConsumableEffects(item *Item) (healAmount, manaAmount int32) {
	hpGain, mpGain := resolveConsumableRestore(item)
	if hpGain <= 0 && mpGain <= 0 {
		return defaultBattleHealAmount, 0
	}
	return hpGain, mpGain
}

func applyConsumableRestoreEffects(targetID int32, hp *int32, maxHP int32, mp *int32, maxMP int32, itemHeal, itemMana int32) []BattleEffect {
	if itemHeal <= 0 && itemMana <= 0 {
		itemHeal = defaultBattleHealAmount
	}
	effects := make([]BattleEffect, 0, 2)
	if itemHeal > 0 {
		heal := applyBattleHealToHP(hp, maxHP, itemHeal)
		effects = append(effects, healingBattleEffect(targetID, heal))
	}
	if itemMana > 0 {
		mana := applyBattleHealToHP(mp, maxMP, itemMana)
		effects = append(effects, manaRestoreBattleEffect(targetID, mana))
	}
	return effects
}

func resourceBattleEffect(targetID int32, resourceType string, cost int32) (BattleEffect, bool) {
	if cost <= 0 {
		return BattleEffect{}, false
	}
	effectType := battleEffectCurrentMP
	switch resourceType {
	case "HP":
		effectType = battleEffectCurrentHP
	case "MP":
		effectType = battleEffectCurrentMP
	case "SP":
		effectType = battleEffectCurrentSP
	default:
		return BattleEffect{}, false
	}
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       0,
		EffectType: effectType,
		Delta:      -cost,
		Text:       fmt.Sprintf("-%d", cost),
		Trailing:   0,
	}, true
}

func buffBattleEffect(targetID int32, buff ActiveBuff, displayText string) BattleEffect {
	duration := int32(buff.RemainingTurns)
	if buff.IsPermanent {
		duration = 99
	} else if duration <= 0 {
		duration = 3
	}
	if displayText == "" {
		displayText = buff.DisplayText
	}
	if displayText == "" {
		displayText = buff.Name
	}
	return BattleEffect{
		EntityID:   targetID,
		Display:    buffDisplay(buff),
		Code:       buffCode(buff),
		EffectType: battleEffectStatus,
		Delta:      duration * 10,
		Text:       displayText,
		Trailing:   1,
	}
}

func buffTickBattleEffect(targetID int32, buff ActiveBuff) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    buffDisplay(buff),
		Code:       buffCode(buff),
		EffectType: battleEffectStatus,
		Delta:      0,
		Text:       "",
		Trailing:   0,
	}
}

func cooldownBattleEffect(targetID, packedSkillID, rounds int32) BattleEffect {
	trailing := int32(0)
	if rounds > 0 {
		trailing = 1
	}
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       packedSkillID,
		EffectType: battleEffectCooldown,
		Delta:      rounds,
		Text:       "",
		Trailing:   trailing,
	}
}

type skillCooldownState struct {
	RemainingTurns int32
	SkipNextTick   bool
}

func getSkillCooldownRemaining(cds map[int32]*skillCooldownState, clientSkillID int32) int32 {
	if clientSkillID <= 0 || len(cds) == 0 {
		return 0
	}
	if st := cds[clientSkillID]; st != nil && st.RemainingTurns > 0 {
		return st.RemainingTurns
	}
	return 0
}

func applySkillCooldown(cds *map[int32]*skillCooldownState, actorID int32, logic *config.SkillLogic) (BattleEffect, bool) {
	if cds == nil || logic == nil || logic.CooldownTurns <= 0 || logic.ClientID <= 0 {
		return BattleEffect{}, false
	}
	if *cds == nil {
		*cds = make(map[int32]*skillCooldownState)
	}
	rounds := int32(logic.CooldownTurns)
	(*cds)[logic.ClientID] = &skillCooldownState{
		RemainingTurns: rounds,
		SkipNextTick:   true,
	}
	return cooldownBattleEffect(actorID, logic.ClientID*1000, rounds), true
}

func tickSkillCooldownsEndOfRound(cds map[int32]*skillCooldownState, actorID int32) []BattleEffect {
	if len(cds) == 0 {
		return nil
	}
	keys := make([]int32, 0, len(cds))
	for k := range cds {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })

	var effects []BattleEffect
	for _, skillID := range keys {
		st := cds[skillID]
		if st == nil || st.RemainingTurns <= 0 {
			delete(cds, skillID)
			continue
		}
		if st.SkipNextTick {
			st.SkipNextTick = false
			continue
		}
		st.RemainingTurns--
		if st.RemainingTurns <= 0 {
			delete(cds, skillID)
		}
		effects = append(effects, cooldownBattleEffect(actorID, skillID*1000, 0))
	}
	return effects
}

func newSystemNoticePacket(msg string) *protocol.Packet {
	return protocol.NewPacket(protocol.OpSystemNotice).
		AddInt(0).
		AddInt(0).
		AddString(msg).
		AddInt(0)
}

// defendBattleEffect 防御姿态效果，使用 SP 类型 33 避免触发客户端 0 伤害数字
func defendBattleEffect(targetID int32, spGain int16) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      int32(spGain),
		Text:       "防御",
		Trailing:   0,
	}
}

func actionMarkerBattleEffect(targetID int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      0,
		Text:       "",
		Trailing:   0,
	}
}

func appendBattleEffect(pkt *protocol.Packet, effect BattleEffect) {
	pkt.AddInt(effect.EntityID).
		AddInt(effect.Display).
		AddInt(effect.Code).
		AddInt(effect.EffectType).
		AddInt(effect.Delta).
		AddString(effect.Text).
		AddInt(effect.Trailing)
}

func newBattleEffectsPacket(effectKey int16, effects ...BattleEffect) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpBattleEffect).
		AddShort(effectKey).
		AddInt(int32(len(effects)))
	for _, effect := range effects {
		appendBattleEffect(pkt, effect)
	}
	return pkt
}

func newBattleImmediateEffectsPacket(effects ...BattleEffect) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpBattleInstant).
		AddInt(0).
		AddShort(int16(len(effects)))
	for _, effect := range effects {
		pkt.AddInt(effect.EntityID).
			AddInt(effect.Display).
			AddInt(effect.Code).
			AddShort(int16(effect.EffectType)).
			AddInt(effect.Delta).
			AddString(effect.Text).
			AddInt(effect.Trailing)
	}
	return pkt
}

func newBattleResetPacket(playerID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdReset).
		AddInt(playerID).
		AddByte(0).
		AddInt(0).
		AddInt(0).
		AddInt(0).
		AddInt(0).
		AddByte(0)
}

func newBattleEnterTurnPacket(playerID, round int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdEnterTurn).
		AddInt(playerID).
		AddByte(0).
		AddInt(round).
		AddInt(30).
		AddInt(0).
		AddInt(0)
}

func newBattleRoundPlayPacket(round int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdPlayRound).
		AddInt(1500).
		AddByte(0).
		AddInt(1500).
		AddInt(round).
		AddInt(0).
		AddInt(0)
}

func newBattleFinishPacket(playerID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdFinish).
		AddInt(playerID).
		AddByte(0).
		AddInt(0).
		AddInt(0).
		AddInt(0).
		AddInt(0)
}

func newBattleSpectateEnterPacket(spectatorID int32, campID int16) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdSpectate).
		AddInt(spectatorID).
		AddByte(0).
		AddInt(0).
		AddInt(int32(campID)).
		AddInt(0).
		AddInt(0)
}

func newBattleUnitFledPacket(unitID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdUnitFled).
		AddInt(unitID).
		AddByte(0).
		AddInt(0).
		AddInt(0).
		AddInt(0).
		AddInt(0)
}

func newBattleReadyPacket(unitID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleCommand).AddInt(101).AddInt(unitID)
}

func newBattleActionPacket(
	round, attackerID, targetID, actionType, attackerEffect, targetEffect int32,
	effectKey int16,
	actionName string,
) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleAction).
		AddInt(round).
		AddInt(attackerID).
		AddInt(targetID).
		AddInt(0).
		AddInt(0).
		AddInt(actionType).
		AddInt(0).
		AddInt(1).
		AddInt(attackerEffect).
		AddInt(targetEffect).
		AddInt(int32(effectKey)).
		AddString(actionName)
}

func newBattleCombatantPacket(
	entityID, modelID int32,
	level int16,
	avatarID, camp int16,
	currentHP, maxHP, currentMP, maxMP, unitID int32,
	name string,
	currentSP, combatantType, position int16,
) *protocol.Packet {
	controlMarker := int8(1)
	if combatantType == 2 {
		controlMarker = 102
	}
	return protocol.NewPacket(protocol.OpBattleUnit).
		AddInt(entityID).
		AddInt(modelID).
		AddInt(0).
		AddInt(0).
		AddInt(currentHP).
		AddByte(clampBattleUnitLevel(level)).
		AddShort(avatarID).
		AddShort(camp).
		AddInt(0).
		AddShort(0).
		AddString(name).
		AddShort(currentSP).
		AddShort(combatantType).
		AddShort(position).
		AddInt(unitID).
		AddInt(currentMP).
		AddInt(maxHP).
		AddInt(maxMP).
		AddByte(controlMarker).
		AddInt(0).
		AddByte(0)
}

// appendBattlePlayerPackets 追加参战角色单位封包及防具、武器外观包
func appendBattlePlayerPackets(
	out *[]*protocol.Packet,
	unitID, battleModel int32,
	level, avatarID, camp int16,
	hp, maxHP, mp, maxMP int32,
	name string,
	sp, position int16,
	p *Player,
) {
	*out = append(*out, newBattleCombatantPacket(
		unitID, battleModel, level, avatarID, camp,
		hp, maxHP, mp, maxMP, unitID, name, sp, 1, position,
	))
	*out = append(*out, newPlayerArmorAppearancePacket(unitID, resolvePlayerArmorAppearance(p), false))
	weaponClass, weaponImageID, weaponEffectID := resolvePlayerWeaponAppearance(p)
	*out = append(*out, buildPlayerWeaponAppearancePackets(unitID, battleModel, weaponClass, weaponImageID, weaponEffectID, false)...)
}

func newBattleEnemyCombatantPacket(enemy BattleEnemyCombatant, fallbackPos int16) *protocol.Packet {
	pos := enemy.Position
	if pos < 1 {
		pos = fallbackPos
	}
	modelID := enemy.ModelID
	if modelID <= 0 {
		modelID = trialPlayerModelID
	}
	return newBattleCombatantPacket(
		enemy.ID,
		modelID,
		enemy.Level,
		resolveBattleEnemyAvatarID(modelID),
		2,
		enemy.HP,
		enemy.MaxHP,
		enemy.MP,
		enemy.MaxMP,
		enemy.ID,
		enemy.Name,
		0,
		4,
		pos,
	)
}

func clampBattleUnitLevel(level int16) int8 {
	if level < 1 {
		return 1
	}
	if level > maxBattleUnitDisplayLevel {
		return maxBattleUnitDisplayLevel
	}
	return int8(level)
}

func scaleTrialMonsterStat(base int32, level int16, ratePerLevel float64) int32 {
	if base <= 0 {
		return 0
	}
	delta := int(level) - 1
	if delta <= 0 {
		return base
	}
	scaled := math.Round(float64(base) * (1.0 + ratePerLevel*float64(delta)))
	if scaled < 1 {
		return 1
	}
	if scaled >= float64(math.MaxInt32) {
		return math.MaxInt32
	}
	return int32(scaled)
}

func resolveBattleEnemyAvatarID(modelID int32) int16 {
	if modelID >= 100000 && modelID < 300000 {
		tail := modelID % 100
		if (modelID < 200000 && tail >= 11 && tail <= 14) || (modelID >= 200000 && tail >= 21 && tail <= 24) {
			return int16(tail)
		}
	}
	return 0
}

func clampInt16(val, minVal, maxVal int32) int16 {
	if val < minVal {
		return int16(minVal)
	}
	if val > maxVal {
		return int16(maxVal)
	}
	return int16(val)
}

func clampPositiveInt32(val, minVal, maxVal int32) int32 {
	if val < minVal {
		val = minVal
	}
	if maxVal > 0 && val > maxVal {
		val = maxVal
	}
	return val
}

func clampNonNegativeInt32(val, maxVal int32) int32 {
	if val < 0 {
		val = 0
	}
	if maxVal > 0 && val > maxVal {
		val = maxVal
	}
	return val
}

// resolveToggleSkillNameLocked 获取当前激活的战内常驻开关技名称
func (s *GameSession) resolveToggleSkillNameLocked() string {
	if s == nil {
		return ""
	}
	if s.skillUI.activeToggleSkill != "" {
		return s.skillUI.activeToggleSkill
	}
	if s.player != nil && s.player.Skills.Skills != nil {
		for _, sk := range s.player.Skills.Skills {
			if sk != nil && sk.AutoCast && IsSkillToggleable(sk.Name) {
				return sk.Name
			}
		}
	}
	return ""
}

// buildBattleSubmittedCommandLocked 解析并构建同步战场单回合指令
func (s *GameSession) buildBattleSubmittedCommandLocked(cmd BattleCommand) *battleSubmittedCommand {
	sub := &battleSubmittedCommand{cmd: cmd}
	switch cmd.Action {
	case battleActionSkill:
		logic, skillName, skillLevel := s.resolveBattleSkill(cmd)
		sub.logic = logic
		sub.skillName = skillName
		sub.skillLvl = skillLevel
	case battleActionUseItem:
		if cmd.SkillID > 0 {
			if item, remaining, gridSlot, ok := s.player.ConsumeBagConsumableWithSync(int64(cmd.SkillID)); ok && item != nil {
				s.syncConsumedBagItem(item, remaining, gridSlot)
				sub.itemName = item.Name
				sub.itemHeal, sub.itemMana = resolveBattleConsumableEffects(item)
			}
		}
	}
	return sub
}

// battleAutoSkillState 自动战斗客户端指令与技能面板自动勾选项状态
type battleAutoSkillState struct {
	autoSkillCleared      bool
	preferPanelAutoSkill  bool
	hasAutoClientCmd      bool
	lastAutoClientAction  int32
	lastAutoClientSkillID int32
}

// recordClientSelection 记录客户端自动战斗选中的招式
func (st *battleAutoSkillState) recordClientSelection(cmd BattleCommand) {
	if st == nil {
		return
	}
	if st.hasAutoClientCmd && (cmd.Action != st.lastAutoClientAction || cmd.SkillID != st.lastAutoClientSkillID) {
		st.preferPanelAutoSkill = false
		if cmd.Action == battleActionSkill && cmd.SkillID > 0 {
			st.autoSkillCleared = false
		} else if (cmd.Action == battleActionNormal || cmd.Action == 0) && st.lastAutoClientAction == battleActionSkill {
			st.autoSkillCleared = true
		}
	}
	st.hasAutoClientCmd = true
	st.lastAutoClientAction = cmd.Action
	st.lastAutoClientSkillID = cmd.SkillID
}

// applyConfiguredSkill 将面板勾选的自动招式应用到战斗指令
func (st battleAutoSkillState) applyConfiguredSkill(s *GameSession, cmd *BattleCommand, selfID, fallbackEnemyID int32) {
	if s == nil || cmd == nil {
		return
	}
	if !st.preferPanelAutoSkill && (cmd.Action != battleActionNormal && cmd.Action != 0 || st.autoSkillCleared) {
		if st.autoSkillCleared && cmd.Action == battleActionSkill {
			cmd.Action = battleActionNormal
			cmd.SkillID = 0
			cmd.SkillLevel = 0
		}
		return
	}
	if sk, logic := s.getConfiguredAutoBattleSkill(); sk != nil {
		skillID := sk.SkillID
		if logic != nil && logic.ClientID > 0 {
			skillID = logic.ClientID
		}
		lvl := int32(sk.Level)
		if lvl <= 0 {
			lvl = 1
		}
		cmd.Action = battleActionSkill
		cmd.SkillID = skillID
		cmd.SkillLevel = lvl
		if logic != nil && (logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf) {
			cmd.TargetID = selfID
			cmd.TargetPosition = 1
		} else if fallbackEnemyID > 0 {
			cmd.TargetID = fallbackEnemyID
			cmd.TargetPosition = 4
		}
		return
	}
	if st.autoSkillCleared && cmd.Action == battleActionSkill {
		cmd.Action = battleActionNormal
		cmd.SkillID = 0
		cmd.SkillLevel = 0
	}
	if fallbackEnemyID > 0 {
		cmd.TargetID = fallbackEnemyID
		cmd.TargetPosition = 4
	}
}

// sendPvEBattleOutcomeNotices 下发 PvE 战后胜负提示与经验银两通知
func (s *GameSession) sendPvEBattleOutcomeNotices(outcome int8, enemyName string, npcDef *npc.Definition) {
	switch outcome {
	case BattleOutcomeVictory:
		if npcDef != nil && npcDef.Battle != nil {
			battleCfg := npcDef.Battle
			s.SyncExperience()
			s.SyncWealth()
			s.SendSystemNotice(fmt.Sprintf("试炼大捷！战胜【%s】，获得修为经验 %d 点，银两 %d 两！",
				enemyName, battleCfg.WinExp, battleCfg.WinSilver))
			if battleCfg.DefeatMessage != "" {
				s.SendSystemNotice(battleCfg.DefeatMessage)
			}
		} else {
			s.SyncWealth()
			s.SendSystemNotice(fmt.Sprintf("战斗胜利：成功击败【%s】！", enemyName))
		}
	case BattleOutcomeDefeat:
		s.SyncWealth()
		s.SendSystemNotice(fmt.Sprintf("战斗失利：不敌【%s】，已为你保住一缕元气。", enemyName))
	case BattleOutcomeFled:
		s.SyncWealth()
		s.SendSystemNotice(fmt.Sprintf("已脱离与【%s】的战斗。", enemyName))
	default:
		s.SyncWealth()
	}
}
