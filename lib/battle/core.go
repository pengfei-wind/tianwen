package battle

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"

	"tw_wind/config"
	"tw_wind/lib/fabao"
	"tw_wind/lib/fuben"
	"tw_wind/lib/fuben/tower"
	"tw_wind/lib/npc"
	"tw_wind/lib/pet"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/social"
	"tw_wind/lib/skill"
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
	battleActionClientFlee    int32 = 6
	battleActionClientFloat   int32 = 7
	battleActionGuard         int32 = 9
	battleActionExitSpectate  int32 = 10
	battleActionSkill         int32 = 99
	battleActionFlee          int32 = 201

	battleEffectRevive        int32 = 7
	battleEffectCurrentHP     int32 = 22
	battleEffectMaxHP         int32 = 23
	battleEffectCurrentMP     int32 = 31
	battleEffectMaxMP         int32 = 32
	battleEffectCurrentSP     int32 = 33
	battleEffectSkillCooldown int32 = 37
	battleEffectStatus        int32 = 50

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

	defaultBattleHealAmount int32 = 240

	trialMonsterHPPercentPerLevel        = 0.30
	trialMonsterAtkPercentPerLevel       = 0.05
	maxBattleUnitDisplayLevel            = 127 // 参战封包单字节可承载的最高显示等级
	defaultBattleSkillMPCost       int32 = 15
	defaultBattleSkillSPGain       int16 = 15
	defaultBattleAttackSPGain      int16 = 10
	defaultBattleDefendSPGain      int16 = 5
	defaultBattleMaxSP             int16 = 100

	battleHitSPGainPercent       int32 = 25
	battleFenNuHitSPGainPercent  int32 = 50
	battleGodBlessTriggerRate          = 0.30
	battleGodBlessHealRate             = 0.30
	battleNiZhuanDamageReduce          = 0.30
	battleFaNuCritDamageBonus          = 0.30
	battleShenNongHealBonus            = 0.30
	defaultBattleFleeSuccessRate       = 0.50
)

var (
	battleGodBlessRandMu   sync.RWMutex
	battleGodBlessRand     = rand.Float64
	battleFleeRandMu       sync.RWMutex
	battleFleeRand         = rand.Float64
	battleEnemySkillRandMu  sync.RWMutex
	battleEnemySkillRand    = rand.Float64
	battleEnemyTargetRandMu sync.RWMutex
	battleEnemyTargetRand   = rand.Intn
)

// SetBattleGodBlessRandFloat 替换神佑免死概率随机源并返回恢复函数（测试用）
func SetBattleGodBlessRandFloat(fn func() float64) (restore func()) {
	battleGodBlessRandMu.Lock()
	prev := battleGodBlessRand
	if fn != nil {
		battleGodBlessRand = fn
	} else {
		battleGodBlessRand = rand.Float64
	}
	battleGodBlessRandMu.Unlock()
	return func() {
		battleGodBlessRandMu.Lock()
		battleGodBlessRand = prev
		battleGodBlessRandMu.Unlock()
	}
}

func rollBattleGodBlessFloat() float64 {
	battleGodBlessRandMu.RLock()
	fn := battleGodBlessRand
	battleGodBlessRandMu.RUnlock()
	if fn == nil {
		return rand.Float64()
	}
	return fn()
}

// SetBattleFleeRandFloat 替换战斗逃跑成功率随机源并返回恢复函数（测试用）
func SetBattleFleeRandFloat(fn func() float64) (restore func()) {
	battleFleeRandMu.Lock()
	prev := battleFleeRand
	if fn != nil {
		battleFleeRand = fn
	} else {
		battleFleeRand = rand.Float64
	}
	battleFleeRandMu.Unlock()
	return func() {
		battleFleeRandMu.Lock()
		battleFleeRand = prev
		battleFleeRandMu.Unlock()
	}
}

func rollBattleFleeFloat() float64 {
	battleFleeRandMu.RLock()
	fn := battleFleeRand
	battleFleeRandMu.RUnlock()
	if fn == nil {
		return rand.Float64()
	}
	return fn()
}

// SetBattleEnemySkillRandFloat 替换敌方随机施法概率随机源并返回恢复函数（测试用）
func SetBattleEnemySkillRandFloat(fn func() float64) (restore func()) {
	battleEnemySkillRandMu.Lock()
	prev := battleEnemySkillRand
	if fn != nil {
		battleEnemySkillRand = fn
	} else {
		battleEnemySkillRand = rand.Float64
	}
	battleEnemySkillRandMu.Unlock()
	return func() {
		battleEnemySkillRandMu.Lock()
		battleEnemySkillRand = prev
		battleEnemySkillRandMu.Unlock()
	}
}

func rollBattleEnemySkillFloat() float64 {
	battleEnemySkillRandMu.RLock()
	fn := battleEnemySkillRand
	battleEnemySkillRandMu.RUnlock()
	if fn == nil {
		return rand.Float64()
	}
	return fn()
}

// SetBattleEnemyTargetRandIntn 替换敌方随机目标选择随机源并返回恢复函数（测试用）
func SetBattleEnemyTargetRandIntn(fn func(n int) int) (restore func()) {
	battleEnemyTargetRandMu.Lock()
	prev := battleEnemyTargetRand
	if fn != nil {
		battleEnemyTargetRand = fn
	} else {
		battleEnemyTargetRand = rand.Intn
	}
	battleEnemyTargetRandMu.Unlock()
	return func() {
		battleEnemyTargetRandMu.Lock()
		battleEnemyTargetRand = prev
		battleEnemyTargetRandMu.Unlock()
	}
}

func rollBattleEnemyTargetIntn(n int) int {
	if n <= 1 {
		return 0
	}
	battleEnemyTargetRandMu.RLock()
	fn := battleEnemyTargetRand
	battleEnemyTargetRandMu.RUnlock()
	if fn == nil {
		fn = rand.Intn
	}
	idx := fn(n)
	if idx < 0 {
		return 0
	}
	if idx >= n {
		return n - 1
	}
	return idx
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
	Undispellable  bool            // 是否免疫净化与驱散（如海纳百川破防）
	IsToggleBuff   bool            // 是否由常驻开关技挂载，切换或关闭时自动替换清理
	SourceUnitID   int32           // 施加该常驻开关状态的主施法者单位编号
	ToggleSources  map[int32]int32 // 同一常驻开关状态的所有施法者及其技能等级
	SkipNextTick   bool            // 当回合新施加的状态跳过本回合末的第一次衰减
	DisplayText    string
	DisplayVisual  int32
	SkillLevel     int32
	Effects        []config.BuffEffectStat
}

// BattleEnemyCombatant 敌方参战单位
type BattleEnemyCombatant struct {
	ID              int32
	NPCID           int32
	Position        int16 // 敌方阵位（1至10）
	Name            string
	Title           string
	Level           int16
	Sect            int16
	ModelID         int32
	HP              int32
	MaxHP           int32
	MP              int32
	MaxMP           int32
	PhysAtk         int32
	MagAtk          int32
	PhysDef         int32
	MagDef          int32
	Speed           int16
	CurseResist     int16    // 诅咒抗性（万分比，0 时按默认值处理）
	SkillName       string   // 指定技能名（为空时普攻）
	SkillNames      []string // 多技能池（为空时回退 SkillName，均为空时仅普攻）
	SkillCastChance float64  // 技能施放概率（取值 0 至 1 之间时随机决定施放技能或普通攻击）
	Buffs           []ActiveBuff
}

// resolveEnemyActionSkillName 选取敌方当回合动作技能名；配置了 (0,1) 概率时在技能与普通攻击间随机切换
func resolveEnemyActionSkillName(enemy *BattleEnemyCombatant, round int32) string {
	if enemy == nil {
		return ""
	}
	hasSkill := len(enemy.SkillNames) > 0 || enemy.SkillName != ""
	if hasSkill && enemy.SkillCastChance > 0 && enemy.SkillCastChance < 1 {
		r := rollBattleEnemySkillFloat()
		if r >= enemy.SkillCastChance {
			return ""
		}
		if len(enemy.SkillNames) > 0 {
			idx := int((r / enemy.SkillCastChance) * float64(len(enemy.SkillNames)))
			if idx < 0 {
				idx = 0
			} else if idx >= len(enemy.SkillNames) {
				idx = len(enemy.SkillNames) - 1
			}
			if name := enemy.SkillNames[idx]; name != "" {
				return name
			}
		}
		return enemy.SkillName
	}
	if len(enemy.SkillNames) > 0 {
		idx := 0
		if round > 1 {
			idx = int((round - 1) % int32(len(enemy.SkillNames)))
		}
		if name := enemy.SkillNames[idx]; name != "" {
			return name
		}
	}
	return enemy.SkillName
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
	EffectType int32  // 效果类型（22=HP，31=MP，32=MaxMP，33=SP，50=头顶状态）
	Delta      int32  // 变动量（负数扣血/扣蓝，正数恢复或状态回合*10）
	Text       string // 飘字文本（如 "-300"、"+200"、"仙剑护体"）
	Trailing   int32  // 尾部标志（通常为 1）
}

// battlePetCombatant 战场中的参战宠物状态
type battlePetCombatant struct {
	ID            int32
	OwnerID       int32
	Name          string
	ModelID       int32
	Level         int16
	AuraScore     int32
	Camp          int16
	Position      int16
	HP            int32
	MaxHP         int32
	MP            int32
	MaxMP         int32
	Stats         player.CombatStats
	Buffs         []ActiveBuff
	Cooldowns     map[int32]*skillCooldownState
	defending     bool
	guardTargetID int32
}

// isPetAllyOrReviveSkillCmd 判断宠物指令是否为作用于己方或可复活倒地友方的宠物技能
func isPetAllyOrReviveSkillCmd(cmd BattleCommand) bool {
	if cmd.Action != battleActionSkill {
		return false
	}
	logic := config.GetPetSkillLogicByID(cmd.SkillID)
	return logic != nil && (logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf || logic.IsRevive)
}

// shouldSkipPetEnemyTargetRewrite 判断该宠物指令是否应保留友方目标而不被改写为敌方
func shouldSkipPetEnemyTargetRewrite(cmd BattleCommand) bool {
	return isPetAllyOrReviveSkillCmd(cmd)
}

// resolvePlayerAndPetBattlePositions 根据宠物出战前后排设置计算人物与宠物的战斗站位（1-5 后排，6-10 前排）
func resolvePlayerAndPetBattlePositions(p *player.Player, slot int16) (playerPos, petPos int16) {
	if slot < 1 {
		slot = 1
	}
	if slot > 5 {
		slot = ((slot - 1) % 5) + 1
	}
	if p != nil {
		if active := p.ActivePet(); active != nil && active.BackRow {
			return slot + 5, slot
		}
	}
	return slot, slot + 5
}

// isBackRowBattlePos 判断战斗站位编号是否位于后排（1..5 为后排，6..10 为前排）
func isBackRowBattlePos(pos int16) bool {
	return pos > 0 && pos <= 5
}

// newBattlePetCombatantFromPlayer 从玩家当前出战宠物构造参战实体，无出战宠物返回 nil
func newBattlePetCombatantFromPlayer(p *player.Player, camp, ownerSlot int16, fullHP bool) *battlePetCombatant {
	if p == nil {
		return nil
	}
	activePet := p.ActivePet()
	if activePet == nil {
		return nil
	}
	p.RecalculatePetStats()

	_, pos := resolvePlayerAndPetBattlePositions(p, ownerSlot)

	p.RLock()
	active := p.ActivePetLocked()
	if active == nil {
		p.RUnlock()
		return nil
	}
	hp := active.HP
	maxHP := active.MaxHP
	mp := active.MP
	maxMP := active.MaxMP
	if fullHP || hp <= 0 {
		hp = maxHP
		mp = maxMP
	}
	if hp > maxHP {
		hp = maxHP
	}
	if mp > maxMP {
		mp = maxMP
	}
	unit := &battlePetCombatant{
		ID:        active.ID,
		OwnerID:   p.CharID,
		Name:      active.Name,
		ModelID:   active.ModelID,
		Level:     active.Level,
		AuraScore: pet.NormalizeAuraScore(active.AuraScore),
		Camp:      camp,
		Position:  pos,
		HP:        hp,
		MaxHP:     maxHP,
		MP:        mp,
		MaxMP:     maxMP,
		Stats:     active.TotalStats,
		Cooldowns: make(map[int32]*skillCooldownState),
	}
	p.RUnlock()
	return unit
}

// buildPetConfigBattleStats 将宠物当前属性（含宠物魔魂加成）转为战斗公式输入结构
func buildPetConfigBattleStats(pet *battlePetCombatant, isMagical bool) config.BattleStats {
	if pet == nil {
		return config.BattleStats{}
	}
	snap := battleCombatantStats{
		UnitID:           pet.ID,
		Level:            pet.Level,
		HP:               pet.HP,
		MaxHP:            pet.MaxHP,
		MP:               pet.MP,
		MaxMP:            pet.MaxMP,
		PhysAtk:          pet.Stats.PhysAtk,
		MagAtk:           pet.Stats.MagAtk,
		PhysDef:          pet.Stats.PhysDef,
		MagDef:           pet.Stats.MagDef,
		PhysCrit:         pet.Stats.PhysCrit,
		MagCrit:          pet.Stats.MagCrit,
		CritDamage:       pet.Stats.CritDamage,
		CritDamageResist: pet.Stats.CritDamageResist,
		PhysCritResist:   pet.Stats.PhysCritResist,
		MagCritResist:    pet.Stats.MagCritResist,
		DamageBonus:      pet.Stats.DamageBonus,
		PhysDamageBonus:  pet.Stats.PhysDamageBonus,
		MagDamageBonus:   pet.Stats.MagDamageBonus,
		DamageReduce:     pet.Stats.DamageReduce,
		PhysDamageReduce: pet.Stats.PhysDamageReduce,
		MagDamageReduce:  pet.Stats.MagDamageReduce,
		PhysFlatDamage:   pet.Stats.PhysFlatDamage,
		MagFlatDamage:    pet.Stats.MagFlatDamage,
		PhysPenetrate:    pet.Stats.PhysPenetrate,
		MagPenetrate:     pet.Stats.MagPenetrate,
		DefenseEnhance:   pet.Stats.DefenseEnhance,
		MagDefEnhance:    pet.Stats.MagDefEnhance,
		LightningCrit:    pet.Stats.LightningCrit,
		WindCrit:         pet.Stats.WindCrit,
		FireCrit:         pet.Stats.FireCrit,
		WaterCrit:        pet.Stats.WaterCrit,
		EarthCrit:        pet.Stats.EarthCrit,
		LightningAtk:     pet.Stats.LightningAtk,
		WindAtk:          pet.Stats.WindAtk,
		FireAtk:          pet.Stats.FireAtk,
		WaterAtk:         pet.Stats.WaterAtk,
		EarthAtk:         pet.Stats.EarthAtk,
		LightningResist:  pet.Stats.LightningResist,
		WindResist:       pet.Stats.WindResist,
		FireResist:       pet.Stats.FireResist,
		WaterResist:      pet.Stats.WaterResist,
		EarthResist:      pet.Stats.EarthResist,
	}
	return buildConfigBattleStats(snap, pet.Buffs, isMagical)
}

// newBattlePetCombatantPacket 构造宠物参战封包（OpCode 1048，combatantType=2，controlMarker=101）
func newBattlePetCombatantPacket(petUnit *battlePetCombatant) *protocol.Packet {
	if petUnit == nil {
		return nil
	}
	modelID := petUnit.ModelID
	if modelID <= 0 {
		modelID = pet.DefaultModelID
	}
	return newBattleCombatantPacketWithAura(
		petUnit.OwnerID,
		modelID,
		petUnit.Level,
		0,
		petUnit.Camp,
		petUnit.HP,
		petUnit.MaxHP,
		petUnit.MP,
		petUnit.MaxMP,
		petUnit.ID,
		petUnit.Name,
		0,
		2,
		petUnit.Position,
		pet.NormalizeAuraScore(petUnit.AuraScore),
	)
}

// battleSubmittedCommand 同步战场（切磋/组队战）中已解析的玩家回合指令
type battleSubmittedCommand struct {
	cmd              BattleCommand
	logic            *config.SkillLogic
	skillName        string
	skillLvl         int16
	itemHeal         int32
	itemMana         int32
	itemName         string
	itemIsRevive     bool
	consumedItem     *player.Item
	consumedGridSlot int16
	isAuto           bool
	fromServerTimer  bool
}

// battleOutboundPacket 待在战场锁外发送的封包
type battleOutboundPacket struct {
	dst  Session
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
		if item.dst != nil && !item.dst.IsClosed() {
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

// resolveBattleActionTargetID 确保动作主目标与效果列表中的实体匹配，避免客户端挂载目标队列后未触发动画而延迟回确认
func resolveBattleActionTargetID(actionType, targetID int32, effects []BattleEffect) int32 {
	if len(effects) == 0 {
		return targetID
	}
	if hasReviveBattleEffect(effects) {
		var firstRevive int32
		for _, eff := range effects {
			if eff.EffectType != battleEffectRevive || eff.EntityID == 0 {
				continue
			}
			if eff.EntityID == targetID {
				return targetID
			}
			if firstRevive == 0 {
				firstRevive = eff.EntityID
			}
		}
		if firstRevive != 0 {
			return firstRevive
		}
		return targetID
	}
	if actionType == battleActionSkill || actionType == battleActionNormal {
		var firstEntity int32
		for _, eff := range effects {
			if eff.EntityID == 0 {
				continue
			}
			if eff.EntityID == targetID {
				return targetID
			}
			if firstEntity == 0 {
				firstEntity = eff.EntityID
			}
		}
		if firstEntity != 0 {
			return firstEntity
		}
	}
	return targetID
}

func resolveNormalAttackVisuals(sectCode, weaponClass int8) (actionType, attackerEffect, targetEffect int32) {
	if weaponClass == player.SectBiyun && sectCode != player.SectBiyun {
		if act, att, tgt, ok := config.ResolveNormalAttackVisualsBySect("碧云"); ok {
			return act, att, tgt
		}
		return battleActionSkill, 0, 0
	}
	if sectName := config.SectShortName(sectCode); sectName != "" {
		if act, att, tgt, ok := config.ResolveNormalAttackVisualsBySect(sectName); ok {
			return act, att, tgt
		}
	}
	if sectCode == player.SectBiyun || weaponClass == player.SectBiyun {
		return battleActionSkill, 0, 0
	}
	return battleActionNormal, 0, 0
}

type battleEquipEffects = player.BattleEquipEffects

// resolvePlayerMaxSP 返回角色怒气上限，未初始化时回退到统一默认值
func resolvePlayerMaxSP(p *player.Player) int16 {
	if p != nil && p.TotalStats.MaxSP > 0 {
		return p.TotalStats.MaxSP
	}
	return defaultBattleMaxSP
}

// rollBattleFleeSuccess 判定玩家本次逃跑是否成功，佩戴迷踪鞋子时必定成功
func rollBattleFleeSuccess(p *player.Player) bool {
	if player.CollectPlayerEquipEffects(p).HasMiZong {
		return true
	}
	return rollBattleFleeFloat() < defaultBattleFleeSuccessRate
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
	CritDamageResist int16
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
	PhysPenetrate        int16
	MagPenetrate         int16
	FabaoDamageBonus     int16
	FabaoPhysDamageBonus int16
	FabaoMagDamageBonus  int16
	FabaoPhysPenetrate   int16
	FabaoMagPenetrate    int16
	DefenseEnhance       int16
	MagDefEnhance        int16
	LightningCrit    int8
	WindCrit         int8
	FireCrit         int8
	WaterCrit        int8
	EarthCrit        int8
	LightningAtk     int32
	WindAtk          int32
	FireAtk          int32
	WaterAtk         int32
	EarthAtk         int32
	LightningResist  int16
	WindResist       int16
	FireResist       int16
	WaterResist      int16
	EarthResist      int16
	EquipEffects     battleEquipEffects
}

// capturePlayerCombatantStats 提取角色当前战斗属性快照
func capturePlayerCombatantStats(p *player.Player, unitID int32) battleCombatantStats {
	if p == nil {
		return battleCombatantStats{UnitID: unitID}
	}
	fbStats := player.ComputeFabaoBonusStats(p)
	return battleCombatantStats{
		UnitID:               unitID,
		Level:                int16(p.Level),
		HP:                   p.HP,
		MaxHP:                p.TotalStats.MaxHP,
		MP:                   p.MP,
		MaxMP:                p.TotalStats.MaxMP,
		PhysAtk:              p.TotalStats.PhysAtk,
		MagAtk:               p.TotalStats.MagAtk,
		PhysDef:              p.TotalStats.PhysDef,
		MagDef:               p.TotalStats.MagDef,
		PhysCrit:             p.TotalStats.PhysCrit,
		MagCrit:              p.TotalStats.MagCrit,
		CritDamage:           p.TotalStats.CritDamage,
		CritDamageResist:     p.TotalStats.CritDamageResist,
		PhysCritResist:       p.TotalStats.PhysCritResist,
		MagCritResist:        p.TotalStats.MagCritResist,
		DamageBonus:          p.TotalStats.DamageBonus,
		PhysDamageBonus:      p.TotalStats.PhysDamageBonus,
		MagDamageBonus:       p.TotalStats.MagDamageBonus,
		DamageReduce:         p.TotalStats.DamageReduce,
		PhysDamageReduce:     p.TotalStats.PhysDamageReduce,
		MagDamageReduce:      p.TotalStats.MagDamageReduce,
		PhysFlatDamage:       p.TotalStats.PhysFlatDamage,
		MagFlatDamage:        p.TotalStats.MagFlatDamage,
		PhysPenetrate:        p.TotalStats.PhysPenetrate,
		MagPenetrate:         p.TotalStats.MagPenetrate,
		FabaoDamageBonus:     fbStats.DamageBonus,
		FabaoPhysDamageBonus: fbStats.PhysDamageBonus,
		FabaoMagDamageBonus:  fbStats.MagDamageBonus,
		FabaoPhysPenetrate:   fbStats.PhysPenetrate,
		FabaoMagPenetrate:    fbStats.MagPenetrate,
		DefenseEnhance:       p.TotalStats.DefenseEnhance,
		MagDefEnhance:        p.TotalStats.MagDefEnhance,
		LightningCrit:    p.TotalStats.LightningCrit,
		WindCrit:         p.TotalStats.WindCrit,
		FireCrit:         p.TotalStats.FireCrit,
		WaterCrit:        p.TotalStats.WaterCrit,
		EarthCrit:        p.TotalStats.EarthCrit,
		LightningAtk:     p.TotalStats.LightningAtk,
		WindAtk:          p.TotalStats.WindAtk,
		FireAtk:          p.TotalStats.FireAtk,
		WaterAtk:         p.TotalStats.WaterAtk,
		EarthAtk:         p.TotalStats.EarthAtk,
		LightningResist:  p.TotalStats.LightningResist,
		WindResist:       p.TotalStats.WindResist,
		FireResist:       p.TotalStats.FireResist,
		WaterResist:      p.TotalStats.WaterResist,
		EarthResist:      p.TotalStats.EarthResist,
		EquipEffects:     player.CollectPlayerEquipEffects(p),
	}
}

// applySkillElementBonusToCaster 根据技能元素属性叠加施法者对应的元素暴击与元素攻击力
func applySkillElementBonusToCaster(dst *config.BattleStats, snap battleCombatantStats, element string) {
	if dst == nil || element == "" {
		return
	}
	switch element {
	case "雷":
		dst.CritRate += float64(snap.LightningCrit) / 100.0
		dst.ElementAttack += snap.LightningAtk
	case "风":
		dst.CritRate += float64(snap.WindCrit) / 100.0
		dst.ElementAttack += snap.WindAtk
	case "火":
		dst.CritRate += float64(snap.FireCrit) / 100.0
		dst.ElementAttack += snap.FireAtk
	case "水":
		dst.CritRate += float64(snap.WaterCrit) / 100.0
		dst.ElementAttack += snap.WaterAtk
	case "土":
		dst.CritRate += float64(snap.EarthCrit) / 100.0
		dst.ElementAttack += snap.EarthAtk
	}
}

// applySkillElementResistToTarget 根据技能元素属性设置目标对应的元素抗性值
func applySkillElementResistToTarget(dst *config.BattleStats, snap battleCombatantStats, element string) {
	if dst == nil || element == "" {
		return
	}
	var resist int16
	switch element {
	case "雷":
		resist = snap.LightningResist
	case "风":
		resist = snap.WindResist
	case "火":
		resist = snap.FireResist
	case "水":
		resist = snap.WaterResist
	case "土":
		resist = snap.EarthResist
	}
	if resist != 0 {
		dst.ElementDefense += int32(resist)
	}
}

func petCombatantStatsSnap(pet *battlePetCombatant) battleCombatantStats {
	if pet == nil {
		return battleCombatantStats{}
	}
	return battleCombatantStats{
		UnitID:          pet.ID,
		LightningResist: pet.Stats.LightningResist,
		WindResist:      pet.Stats.WindResist,
		FireResist:      pet.Stats.FireResist,
		WaterResist:     pet.Stats.WaterResist,
		EarthResist:     pet.Stats.EarthResist,
	}
}

// populateBattleEnhanceAndCritResist 写入暴击加强、暴伤回避、抗暴、穿透与增减伤属性
func populateBattleEnhanceAndCritResist(dst *config.BattleStats, stats player.CombatStats, isMagical bool) {
	if dst == nil {
		return
	}
	if stats.CritDamage > player.BaseCritDamageBP {
		dst.CritDamageBonus += float64(stats.CritDamage-player.BaseCritDamageBP) / 10000.0
	}
	if stats.CritDamageResist > 0 {
		dst.CritDamageResist += float64(stats.CritDamageResist) / 10000.0
	}
	if isMagical {
		dst.CritResist = float64(stats.MagCritResist) / 10000.0
		dst.EnhanceBonus = float64(stats.MagDamageBonus+stats.DamageBonus) / 10000.0
		dst.EnhanceReduction = float64(stats.MagDamageReduce+stats.DamageReduce) / 10000.0
		dst.Penetrate = float64(stats.MagPenetrate) / 10000.0
		dst.DefEnhance = float64(stats.MagDefEnhance) / 10000.0
		return
	}
	dst.CritResist = float64(stats.PhysCritResist) / 10000.0
	dst.EnhanceBonus = float64(stats.PhysDamageBonus+stats.DamageBonus) / 10000.0
	dst.EnhanceReduction = float64(stats.PhysDamageReduce+stats.DamageReduce) / 10000.0
	dst.Penetrate = float64(stats.PhysPenetrate) / 10000.0
	dst.DefEnhance = float64(stats.DefenseEnhance) / 10000.0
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
		ID:                   snap.UnitID,
		Level:                int32(snap.Level),
		HP:                   snap.HP,
		MaxHP:                snap.MaxHP,
		MP:                   snap.MP,
		MaxMP:                snap.MaxMP,
		PhysicalAttack:       snap.PhysAtk,
		MagicalAttack:        snap.MagAtk,
		PhysicalDefense:      snap.PhysDef,
		MagicalDefense:       snap.MagDef,
		CritRate:             critRate,
		FlatDamage:           flatDamage,
		MustHit:              snap.EquipEffects.HasBiZhong,
		MagicCritDamageBonus: snap.EquipEffects.MagicCritDamageBonus(),
		LowHPDamageReduce:    snap.EquipEffects.LowHPDamageReduce(),
		HealBonusRate:        snap.EquipEffects.HealBonusRate(),
	}
	populateBattleEnhanceAndCritResist(&base, player.CombatStats{
		CritDamage:       snap.CritDamage,
		CritDamageResist: snap.CritDamageResist,
		PhysCritResist:   snap.PhysCritResist,
		MagCritResist:    snap.MagCritResist,
		DamageBonus:      snap.DamageBonus,
		PhysDamageBonus:  snap.PhysDamageBonus,
		MagDamageBonus:   snap.MagDamageBonus,
		DamageReduce:     snap.DamageReduce,
		PhysDamageReduce: snap.PhysDamageReduce,
		MagDamageReduce:  snap.MagDamageReduce,
		PhysPenetrate:    snap.PhysPenetrate,
		MagPenetrate:     snap.MagPenetrate,
		DefenseEnhance:   snap.DefenseEnhance,
		MagDefEnhance:    snap.MagDefEnhance,
	}, isMagical)
	if isMagical {
		base.FabaoPenetrate = float64(snap.FabaoMagPenetrate) / 10000.0
		base.FabaoEnhanceBonus = float64(snap.FabaoMagDamageBonus+snap.FabaoDamageBonus) / 10000.0
	} else {
		base.FabaoPenetrate = float64(snap.FabaoPhysPenetrate) / 10000.0
		base.FabaoEnhanceBonus = float64(snap.FabaoPhysDamageBonus+snap.FabaoDamageBonus) / 10000.0
	}
	base.MaxHP = effectiveBattleMaxHP(base.MaxHP, buffs)
	return applyBuffsToCombatStats(buffs, base, isMagical)
}

// buildEnemyConfigBattleStats 合成敌方单位属性与状态为 BattleStats
func buildEnemyConfigBattleStats(e BattleEnemyCombatant, isMagical bool) config.BattleStats {
	base := config.BattleStats{
		ID:              e.ID,
		Level:           int32(e.Level),
		HP:              e.HP,
		MaxHP:           effectiveBattleMaxHP(e.MaxHP, e.Buffs),
		MP:              e.MP,
		MaxMP:           e.MaxMP,
		PhysicalAttack:  e.PhysAtk,
		MagicalAttack:   e.MagAtk,
		PhysicalDefense: e.PhysDef,
		MagicalDefense:  e.MagDef,
	}
	return applyBuffsToCombatStats(e.Buffs, base, isMagical)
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

func toggleBuffHasSource(bf ActiveBuff, sourceUnitID int32) bool {
	if len(bf.ToggleSources) > 0 {
		_, ok := bf.ToggleSources[sourceUnitID]
		return ok
	}
	return bf.SourceUnitID == sourceUnitID
}

func syncToggleBuffPrimarySource(bf *ActiveBuff) {
	if bf == nil || len(bf.ToggleSources) == 0 {
		return
	}
	var bestID int32
	var bestLvl int32
	first := true
	for uid, lvl := range bf.ToggleSources {
		if first || lvl > bestLvl || (lvl == bestLvl && uid < bestID) {
			bestID = uid
			bestLvl = lvl
			first = false
		}
	}
	bf.SourceUnitID = bestID
	bf.SkillLevel = bestLvl
}

// applyOrClearToggleBuffInSliceWithOptions 按施法者维护常驻开关状态来源，仅在该状态最后一个来源移除时下发清除效果
func applyOrClearToggleBuffInSliceWithOptions(unitID, sourceUnitID int32, buffs *[]ActiveBuff, newBuff *ActiveBuff, emitIfAlreadyPresent bool) []BattleEffect {
	if buffs == nil {
		return nil
	}
	var effects []BattleEffect
	kept := make([]ActiveBuff, 0, len(*buffs)+1)
	for _, bf := range *buffs {
		if bf.IsToggleBuff && toggleBuffHasSource(bf, sourceUnitID) && (newBuff == nil || bf.Name != newBuff.Name) {
			if len(bf.ToggleSources) > 0 {
				delete(bf.ToggleSources, sourceUnitID)
			}
			if len(bf.ToggleSources) == 0 {
				effects = append(effects, buffTickBattleEffect(unitID, bf))
				continue
			}
			syncToggleBuffPrimarySource(&bf)
		}
		kept = append(kept, bf)
	}
	*buffs = kept
	if newBuff != nil {
		for i := range *buffs {
			if (*buffs)[i].Name != newBuff.Name {
				continue
			}
			(*buffs)[i].IsToggleBuff = true
			if (*buffs)[i].ToggleSources == nil {
				(*buffs)[i].ToggleSources = make(map[int32]int32)
				if (*buffs)[i].SourceUnitID > 0 {
					(*buffs)[i].ToggleSources[(*buffs)[i].SourceUnitID] = (*buffs)[i].SkillLevel
				}
			}
			(*buffs)[i].ToggleSources[sourceUnitID] = newBuff.SkillLevel
			syncToggleBuffPrimarySource(&(*buffs)[i])
			if emitIfAlreadyPresent {
				effects = append(effects, buffBattleEffect(unitID, (*buffs)[i], (*buffs)[i].DisplayText))
			}
			return effects
		}
		ab := *newBuff
		ab.IsToggleBuff = true
		ab.SourceUnitID = sourceUnitID
		ab.ToggleSources = map[int32]int32{sourceUnitID: ab.SkillLevel}
		*buffs = append(*buffs, ab)
		effects = append(effects, buffBattleEffect(unitID, ab, ab.DisplayText))
	}
	return effects
}

// applyOrClearToggleBuffInSlice 仅替换或清除同一施法者挂载的常驻开关状态，并返回需要同步给客户端的效果列表
func applyOrClearToggleBuffInSlice(unitID, sourceUnitID int32, buffs *[]ActiveBuff, newBuff *ActiveBuff) []BattleEffect {
	return applyOrClearToggleBuffInSliceWithOptions(unitID, sourceUnitID, buffs, newBuff, false)
}

// applyActiveToggleBuffInSlice 主动施放开关技能时替换或重挂常驻状态，并将新增效果标记为触发特效播放
func applyActiveToggleBuffInSlice(unitID, sourceUnitID int32, buffs *[]ActiveBuff, newBuff *ActiveBuff) []BattleEffect {
	effects := applyOrClearToggleBuffInSliceWithOptions(unitID, sourceUnitID, buffs, newBuff, true)
	for i := range effects {
		if effects[i].Delta > 0 {
			effects[i].Trailing = 1
		}
	}
	return effects
}

func maxHPBattleEffect(targetID, delta int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectMaxHP,
		Delta:      delta,
		Text:       "",
		Trailing:   0,
	}
}

// applyOrClearToggleBuffWithMaxHP 切换或清除常驻开关状态，并同步最大生命上限变化而不额外回血
func applyOrClearToggleBuffWithMaxHP(unitID, sourceUnitID int32, hp *int32, baseMaxHP int32, buffs *[]ActiveBuff, newBuff *ActiveBuff, emitIfAlreadyPresent bool) []BattleEffect {
	if buffs == nil {
		return nil
	}
	oldMax := effectiveBattleMaxHP(baseMaxHP, *buffs)
	effects := applyOrClearToggleBuffInSliceWithOptions(unitID, sourceUnitID, buffs, newBuff, emitIfAlreadyPresent)
	newMax := effectiveBattleMaxHP(baseMaxHP, *buffs)
	if delta := newMax - oldMax; delta != 0 {
		effects = append(effects, maxHPBattleEffect(unitID, delta))
		if delta < 0 && hp != nil && *hp > newMax {
			*hp = newMax
		}
	}
	return effects
}

// applyActiveToggleBuffWithMaxHP 主动施放常驻开关技能时同步最大生命上限变化并标记特效播放
func applyActiveToggleBuffWithMaxHP(unitID, sourceUnitID int32, hp *int32, baseMaxHP int32, buffs *[]ActiveBuff, newBuff *ActiveBuff) []BattleEffect {
	effects := applyOrClearToggleBuffWithMaxHP(unitID, sourceUnitID, hp, baseMaxHP, buffs, newBuff, true)
	for i := range effects {
		if effects[i].EffectType == battleEffectStatus && effects[i].Delta > 0 {
			effects[i].Trailing = 1
		}
	}
	return effects
}

// isToggleBattleSkill 判断技能是否为带常驻状态配置的门派开关技能
func isToggleBattleSkill(logic *config.SkillLogic, skillName string) bool {
	if logic == nil || logic.Buff == nil {
		return false
	}
	return skill.IsToggleable(skillName) || skill.IsToggleable(logic.Name)
}

type pendingToggleSync struct {
	session   Session
	skillName string
}

func syncActiveToggleSkillLocked(s Session, skillName string) {
	if s == nil {
		return
	}
	s.SetActiveToggleSkill(skillName)
	if s.Player() != nil && s.Player().Skills.Skills != nil {
		for _, sk := range s.Player().Skills.Skills {
			if sk != nil && skill.IsToggleable(sk.Name) {
				sk.AutoCast = (sk.Name == skillName)
			}
		}
	}
}

func flushPendingToggleSyncs(syncs []pendingToggleSync) {
	for _, item := range syncs {
		if item.session == nil || item.session.IsClosed() {
			continue
		}
		item.session.SessionLock()
		syncActiveToggleSkillLocked(item.session, item.skillName)
		item.session.SessionUnlock()
		item.session.SendCharacterSkillList()
	}
}

// isTeamWideToggleLogic 判断常驻开关技能是否作用于己方全体队友
func isTeamWideToggleLogic(logic *config.SkillLogic) bool {
	if logic == nil || logic.Scope != config.SkillScopeAlly {
		return false
	}
	return logic.TargetMode == config.SkillTargetAll || logic.TargetMode == config.SkillTargetMulti || logic.TargetCount > 1
}

// collectStartOfRoundManaRegenEffects 在回合开始前结算单位身上的持续回蓝状态
func collectStartOfRoundManaRegenEffects(unitID int32, hp int32, mp *int32, maxMP int32, buffs []ActiveBuff, equipEffects battleEquipEffects) []BattleEffect {
	if hp <= 0 || mp == nil || maxMP <= 0 || len(buffs) == 0 {
		return nil
	}
	healBonus := equipEffects.HealBonusRate()
	var effects []BattleEffect
	for _, bf := range buffs {
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		matchedEffect := false
		for _, eff := range bf.Effects {
			if eff.EffectKey != "回蓝" {
				continue
			}
			matchedEffect = true
			v := eff.Calc(bf.SkillLevel)
			mana := int32(math.Round(v))
			if eff.IsPercent {
				mana = int32(math.Round(float64(maxMP) * v))
			}
			if mana > 0 {
				mana = config.ApplyHealBonus(mana, 0, healBonus)
				if actual := applyBattleHealToHP(mp, maxMP, mana); actual > 0 {
					effects = append(effects, manaRestoreBattleEffect(unitID, actual))
				}
			}
		}
		if !matchedEffect && bf.BuffType == config.BuffTypeRegenMP && bf.Value > 0 {
			mana := config.ApplyHealBonus(bf.Value, 0, healBonus)
			if actual := applyBattleHealToHP(mp, maxMP, mana); actual > 0 {
				effects = append(effects, manaRestoreBattleEffect(unitID, actual))
			}
		}
	}
	return effects
}

func buildActiveBuffFromConfig(cfg *config.SkillBuffConfig, clientSkillID int32, skillName string, skillLevel int16) ActiveBuff {
	duration := cfg.Duration
	if cfg.IsPermanent || duration <= 0 {
		duration = 99
	}
	ab := ActiveBuff{
		SkillID:        clientSkillID,
		Name:           cfg.Name,
		BuffType:       cfg.BuffType,
		Element:        cfg.Element,
		TargetSkills:   cfg.TargetSkills,
		Rate:           cfg.Rate,
		Value:          cfg.Value,
		RemainingTurns: duration,
		SkipNextTick:   cfg.SkipFirstTick,
		IsPermanent:    cfg.IsPermanent,
		Undispellable:  cfg.Undispellable,
		DisplayText:    cfg.DisplayText,
		DisplayVisual:  cfg.DisplayVisual,
		SkillLevel:     int32(skillLevel),
		Effects:        cfg.Effects,
	}
	if ab.Name == "" {
		ab.Name = skillName
	}
	if ab.DisplayText == "" {
		ab.DisplayText = skillName
	}
	return ab
}

func buildActiveBuffFromSkill(logic *config.SkillLogic, skillName string, skillLevel int16) ActiveBuff {
	return buildActiveBuffFromConfig(logic.Buff, logic.ClientID, skillName, skillLevel)
}

func appendSelfExtraBuffEffects(effects *[]BattleEffect, casterID int32, casterBuffs *[]ActiveBuff, logic *config.SkillLogic, skillName string, skillLevel int16) {
	if effects == nil || casterBuffs == nil || logic == nil || len(logic.ExtraBuffs) == 0 {
		return
	}
	for _, cfg := range logic.ExtraBuffs {
		if cfg == nil {
			continue
		}
		ab := buildActiveBuffFromConfig(cfg, logic.ClientID, skillName, skillLevel)
		if ab.BuffType == config.BuffTypeDefenseMod {
			ab.SkipNextTick = true
		}
		*effects = append(*effects, applyTimedBuffWithVisual(casterID, casterBuffs, ab, ab.DisplayText))
	}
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
			case "全攻":
				if eff.IsPercent {
					physAtkPct += v
					magAtkPct += v
				} else {
					delta := int32(math.Round(v))
					out.PhysicalAttack += delta
					out.MagicalAttack += delta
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
			case "暴伤回避":
				out.CritDamageResist += v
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
			case config.BuffTypeDamageBonus:
				if len(bf.TargetSkills) == 0 {
					out.DamageBonus += bf.Rate
				}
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
	if out.PhysicalAttack < 0 {
		out.PhysicalAttack = 0
	}
	if out.MagicalAttack < 0 {
		out.MagicalAttack = 0
	}
	if out.PhysicalDefense < 0 {
		out.PhysicalDefense = 0
	}
	if out.MagicalDefense < 0 {
		out.MagicalDefense = 0
	}
	return out
}

func buffCode(buff ActiveBuff) int32 {
	if buff.IsToggleBuff {
		if buff.SkillID > 0 {
			return 1000 + buff.SkillID
		}
		var h uint32 = 2166136261
		for i := 0; i < len(buff.Name); i++ {
			h ^= uint32(buff.Name[i])
			h *= 16777619
		}
		return 2000 + int32(h&0x7fff)
	}
	if !buff.IsToggleBuff && (buff.BuffType == config.BuffTypeSpeedMod || buff.BuffType == config.BuffTypeDamageBonus) && !isNegativeBuff(buff) {
		return 150 + int32(buff.BuffType)
	}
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
	case config.BuffTypeDotDamage:
		return config.DotMarkDisplayVisual
	case config.BuffTypeFreeze:
		return 47
	case config.BuffTypeSleep:
		return 43
	case config.BuffTypeCharm:
		return 44
	case config.BuffTypeCounter, config.BuffTypeAttackFollowUp:
		return 41
	case config.BuffTypeMagicDamageHeal:
		return 44
	case config.BuffTypeMaxHPWeaken, config.BuffTypeRest:
		return 20
	case config.BuffTypeDefenseMod:
		if hasNegativeBuffEffect(buff) {
			return 20
		}
		return 10
	case config.BuffTypeSpeedMod:
		if isSpeedDebuff(buff) {
			return 20
		}
		return 10
	default:
		if buff.Rate < 0 {
			return 20
		}
		return 10
	}
}

type buffVisualKey struct {
	Display int32
	Code    int32
}

func activeBuffVisualKey(buff ActiveBuff) buffVisualKey {
	return buffVisualKey{
		Display: buffDisplay(buff),
		Code:    buffCode(buff),
	}
}

func hasActiveBuffVisualKey(buffs []ActiveBuff, key buffVisualKey) bool {
	for _, bf := range buffs {
		if (bf.RemainingTurns > 0 || bf.IsPermanent) && activeBuffVisualKey(bf) == key {
			return true
		}
	}
	return false
}

// applyTimedBuffWithVisual 施加或刷新限时状态，仅在目标尚无相同头顶图标时下发 EffectType=50 避免层数叠加
func applyTimedBuffWithVisual(targetID int32, targetBuffs *[]ActiveBuff, ab ActiveBuff, displayText string) BattleEffect {
	alreadyPresent := targetBuffs != nil && hasActiveBuffVisualKey(*targetBuffs, activeBuffVisualKey(ab))
	addOrRefreshBuffInSlice(targetBuffs, ab)
	if !alreadyPresent {
		return buffBattleEffect(targetID, ab, displayText)
	}
	if displayText == "" {
		displayText = ab.DisplayText
	}
	if displayText == "" {
		displayText = ab.Name
	}
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: 0,
		Delta:      0,
		Text:       displayText,
		Trailing:   1,
	}
}

// buildSkillDotBuff 根据技能持续掉血配置构造中毒或风蚀等 DOT 状态
func buildSkillDotBuff(logic *config.SkillLogic, skillLevel int32) (ActiveBuff, bool) {
	if logic == nil || logic.Buff == nil || logic.Buff.BuffType != config.BuffTypeDotDamage || logic.Buff.Duration <= 0 {
		return ActiveBuff{}, false
	}
	if skillLevel < 1 {
		skillLevel = 1
	}
	displayVis := logic.Buff.DisplayVisual
	if displayVis <= 0 {
		displayVis = config.DotMarkDisplayVisual
	}
	return ActiveBuff{
		SkillID:        logic.ClientID,
		Name:           logic.Buff.Name,
		BuffType:       config.BuffTypeDotDamage,
		Rate:           logic.Buff.Rate,
		Value:          logic.Buff.Value,
		RemainingTurns: logic.Buff.Duration,
		SkipNextTick:   false,
		Undispellable:  logic.Buff.Undispellable,
		DisplayText:    logic.Buff.DisplayText,
		DisplayVisual:  displayVis,
		SkillLevel:     skillLevel,
		Effects:        logic.Buff.Effects,
	}, true
}

// applyFreezeBuffToTarget 按诅咒抗性判定冰冻命中，返回状态或抵抗飘字效果
func applyFreezeBuffToTarget(targetID int32, targetBuffs *[]ActiveBuff, curseResist int16, logic *config.SkillLogic, skillName string, skillLevel int16) BattleEffect {
	baseChance := resolveFreezeBaseChance(logic)
	if frozen, turns := rollFreezeByCurseResist(baseChance, curseResist); frozen {
		ab := resolveBuffFreezeEffect(logic, skillName, skillLevel, turns)
		return applyTimedBuffWithVisual(targetID, targetBuffs, ab, ab.DisplayText)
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
	EquipEffects    battleEquipEffects
	GodBlessUsed    *bool
}

func hasBuffEffectKey(effects []config.BuffEffectStat, key string) bool {
	for _, eff := range effects {
		if eff.EffectKey == key {
			return true
		}
	}
	return false
}

// isStartOfRoundPeriodicTimedBuff 判断是否为在回合最开始结算并递减回合的限时周期状态
func isStartOfRoundPeriodicTimedBuff(bf ActiveBuff) bool {
	return !bf.IsPermanent && (bf.BuffType == config.BuffTypeDotDamage || bf.BuffType == config.BuffTypeRegenHP)
}

// tickBuffsStartOfRound 在回合最开始结算持续回血、持续伤害及对应限时周期状态的衰减与过期清理
func tickBuffsStartOfRound(buffs *[]ActiveBuff, opts buffTickOptions) []BattleEffect {
	if buffs == nil || len(*buffs) == 0 {
		return nil
	}
	healBonus := opts.EquipEffects.HealBonusRate()
	var tickEffects []BattleEffect
	var expiredVisuals []ActiveBuff
	dotKilled := false
	kept := make([]ActiveBuff, 0, len(*buffs))
	for i := range *buffs {
		bf := (*buffs)[i]
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		if !bf.IsPermanent && bf.SkipNextTick && isStartOfRoundPeriodicTimedBuff(bf) {
			bf.SkipNextTick = false
			kept = append(kept, bf)
			continue
		}
		matchedEffectRegen := false
		if !opts.SkipEffectRegen && opts.HP != nil && *opts.HP > 0 {
			effMaxHP := effectiveBattleMaxHP(opts.MaxHP, *buffs)
			for _, eff := range bf.Effects {
				if eff.EffectKey != "回血" {
					continue
				}
				matchedEffectRegen = true
				v := eff.Calc(bf.SkillLevel)
				heal := int32(math.Round(v))
				if eff.IsPercent && effMaxHP > 0 {
					heal = int32(math.Round(float64(effMaxHP) * v))
				}
				if heal > 0 {
					heal = config.ApplyHealBonus(heal, 0, healBonus)
					if actual := applyBattleHealToHP(opts.HP, effMaxHP, heal); actual > 0 {
						tickEffects = append(tickEffects, healingBattleEffect(opts.UnitID, actual))
					}
				}
			}
		}
		if !matchedEffectRegen && !bf.IsPermanent && opts.AllowTypedRegen && opts.HP != nil && *opts.HP > 0 && bf.BuffType == config.BuffTypeRegenHP {
			if bf.Value > 0 {
				effMaxHP := effectiveBattleMaxHP(opts.MaxHP, *buffs)
				heal := config.ApplyHealBonus(bf.Value, 0, healBonus)
				if actual := applyBattleHealToHP(opts.HP, effMaxHP, heal); actual > 0 {
					tickEffects = append(tickEffects, healingBattleEffect(opts.UnitID, actual))
				}
			}
		}
		if opts.HP != nil && *opts.HP > 0 && (bf.BuffType == config.BuffTypeDotDamage || hasBuffEffectKey(bf.Effects, "持续伤害")) {
			var dmg int32
			for _, eff := range bf.Effects {
				if eff.EffectKey != "持续伤害" {
					continue
				}
				v := eff.Calc(bf.SkillLevel)
				if eff.IsPercent {
					dmg = int32(math.Round(float64(*opts.HP) * v))
				} else {
					dmg = int32(math.Round(v))
				}
				if dmg < 1 && v > 0 {
					dmg = 1
				}
				break
			}
			if dmg <= 0 {
				if bf.Rate > 0 {
					dmg = int32(math.Round(float64(*opts.HP) * bf.Rate))
					if dmg < 1 {
						dmg = 1
					}
				} else {
					dmg = bf.Value
				}
			}
			if dmg <= 0 {
				dmg = opts.MinDotDamage
			}
			if dmg > 0 {
				prevHP := *opts.HP
				if opts.GodBlessUsed != nil || opts.EquipEffects.HasNiZhuan || opts.EquipEffects.HasShenYou {
					tickEffects = append(tickEffects, applyBattleDamageToPlayer(dmg, playerDamageOptions{
						TargetID:     opts.UnitID,
						HP:           opts.HP,
						MaxHP:        opts.MaxHP,
						EquipEffects: opts.EquipEffects,
						GodBlessUsed: opts.GodBlessUsed,
						ApplyLowHP:   true,
						GrantHitSP:   false,
					})...)
				} else {
					tickEffects = append(tickEffects, applyBattleDamageToHP(opts.UnitID, opts.HP, dmg))
				}
				if prevHP > 0 && *opts.HP <= 0 {
					dotKilled = true
				}
			}
		}

		if isStartOfRoundPeriodicTimedBuff(bf) {
			bf.RemainingTurns--
			if shouldEmitBuffTick(bf) {
				expiredVisuals = append(expiredVisuals, bf)
			}
			if bf.RemainingTurns > 0 {
				kept = append(kept, bf)
			}
			continue
		}
		kept = append(kept, bf)
	}
	*buffs = kept
	if dotKilled {
		tickEffects = append(tickEffects, clearExpiredVisuals(opts.UnitID, expiredVisuals, *buffs)...)
		tickEffects = append(tickEffects, clearNonPermanentBuffsExcluding(opts.UnitID, buffs, expiredVisuals)...)
		return tickEffects
	}
	tickEffects = append(tickEffects, clearExpiredVisuals(opts.UnitID, expiredVisuals, kept)...)
	return tickEffects
}

// tickBuffsEndOfRound 回合末处理非周期限时状态的衰减、虚弱恢复与过期清理
func tickBuffsEndOfRound(buffs *[]ActiveBuff, opts buffTickOptions) []BattleEffect {
	if buffs == nil || len(*buffs) == 0 {
		return nil
	}
	var tickEffects []BattleEffect
	var expiredWeakHeal int32
	var expiredVisuals []ActiveBuff
	kept := make([]ActiveBuff, 0, len(*buffs))
	for i := range *buffs {
		bf := (*buffs)[i]
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		if bf.IsPermanent || isStartOfRoundPeriodicTimedBuff(bf) {
			kept = append(kept, bf)
			continue
		}
		if bf.SkipNextTick {
			bf.SkipNextTick = false
			kept = append(kept, bf)
			continue
		}

		bf.RemainingTurns--
		if bf.BuffType == config.BuffTypeMaxHPWeaken && bf.RemainingTurns <= 0 {
			expiredWeakHeal += bf.Value
			expiredVisuals = append(expiredVisuals, bf)
			continue
		}
		if shouldEmitBuffTick(bf) {
			expiredVisuals = append(expiredVisuals, bf)
		}
		if bf.RemainingTurns > 0 {
			kept = append(kept, bf)
		}
	}
	*buffs = kept
	tickEffects = append(tickEffects, clearExpiredVisuals(opts.UnitID, expiredVisuals, kept)...)
	if expiredWeakHeal > 0 && opts.HP != nil && *opts.HP > 0 {
		if actual := applyBattleHealToHP(opts.HP, effectiveBattleMaxHP(opts.MaxHP, kept), expiredWeakHeal); actual > 0 {
			tickEffects = append(tickEffects, healingBattleEffect(opts.UnitID, actual))
		}
	}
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

// reviveBattleEffect 构造客户端倒地复活飘字与起身效果（EffectType = 7）
func reviveBattleEffect(targetID, heal int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       0,
		EffectType: battleEffectRevive,
		Delta:      heal,
		Text:       fmt.Sprintf("+%d", heal),
		Trailing:   1,
	}
}

// hasReviveBattleEffect 判断本次动作结算效果中是否包含真实的复活起身
func hasReviveBattleEffect(effects []BattleEffect) bool {
	for _, eff := range effects {
		if eff.EffectType == battleEffectRevive {
			return true
		}
	}
	return false
}

// isBattleFleeAction 判断是否为客户端或兼容测试提交的撤退指令
func isBattleFleeAction(action int32) bool {
	return action == battleActionClientFlee || action == battleActionFlee
}

// resolveBattleConsumableActionVisual 返回战斗中使用药品的动作类型与目标特效编号
// 真实触发复活起身时改用瞬时动作类型 4，避免客户端 m.java 在 n12==7 且 n5==99 分支残留忙碌标记导致卡顿
func resolveBattleConsumableActionVisual(isRevive, revived bool) (actionType, targetEffect int32) {
	if isRevive && revived {
		return battleActionClientInstant, config.VisualCrescent
	}
	if isRevive {
		return battleActionSkill, config.VisualCrescent
	}
	return battleActionClientInstant, 0
}

// isReviveConsumable 判断物品是否为战斗复活道具
func isReviveConsumable(item *player.Item) bool {
	if item == nil {
		return false
	}
	spec, ok := config.GetPotionSpec(item.TemplateID)
	return ok && spec != nil && spec.IsRevive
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

type playerDamageOptions struct {
	TargetID     int32
	HP           *int32
	MaxHP        int32
	SP           *int16
	MaxSP        int16
	EquipEffects battleEquipEffects
	GodBlessUsed *bool
	ApplyLowHP   bool
	GrantHitSP   bool
}

// calcHitSPGain 计算玩家受击后应获得的怒气增量（基础 25% 上限，佩戴愤怒腰带为 50% 上限）
func calcHitSPGain(maxSP int16, hasFenNu bool) int32 {
	if maxSP <= 0 {
		maxSP = defaultBattleMaxSP
	}
	pct := battleHitSPGainPercent
	if hasFenNu {
		pct = battleFenNuHitSPGainPercent
	}
	gain := int32(maxSP) * pct / 100
	if gain < 1 {
		gain = 1
	}
	return gain
}

// godBlessTextBattleEffect 构造神佑免死飘字效果，使用 SP 类型 33 且 Delta=0 避免客户端弹出 0 伤害数字
func godBlessTextBattleEffect(targetID int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      0,
		Text:       "神佑",
		Trailing:   0,
	}
}

// hitSPGainBattleEffect 构造受击增加怒气的客户端同步效果（EffectType = 33）
func hitSPGainBattleEffect(targetID int32, gain int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      gain,
		Text:       "",
		Trailing:   0,
	}
}

// fleeFailedBattleEffect 构造逃跑失败飘字效果，使用 SP 类型 33 且 Delta=0 避免触发 0 伤害数字
func fleeFailedBattleEffect(targetID int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      0,
		Text:       "逃跑失败",
		Trailing:   0,
	}
}

// applyBattleDamageToPlayer 统一结算玩家承伤、逆转兜底减伤、神佑免死与受击增怒
func applyBattleDamageToPlayer(dmg int32, opts playerDamageOptions) []BattleEffect {
	if opts.HP == nil || dmg <= 0 {
		return nil
	}
	if opts.ApplyLowHP && opts.EquipEffects.HasNiZhuan {
		dmg = config.ApplyLowHPDamageReduce(dmg, *opts.HP, opts.MaxHP, battleNiZhuanDamageReduce)
	}

	prevHP := *opts.HP
	triggeredGodBless := false
	if prevHP > 0 && dmg >= prevHP && opts.EquipEffects.HasShenYou && opts.GodBlessUsed != nil && !*opts.GodBlessUsed {
		if rollBattleGodBlessFloat() < battleGodBlessTriggerRate {
			triggeredGodBless = true
			*opts.GodBlessUsed = true
		}
	}

	effects := make([]BattleEffect, 0, 4)
	if triggeredGodBless {
		actualDmg := prevHP - 1
		*opts.HP = 1
		if actualDmg > 0 {
			effects = append(effects, damageBattleEffect(opts.TargetID, actualDmg, battleNormalEffectCode))
		} else {
			effects = append(effects, BattleEffect{
				EntityID:   opts.TargetID,
				Display:    0,
				Code:       battleNormalEffectCode,
				EffectType: battleEffectCurrentHP,
				Delta:      0,
				Text:       "0",
				Trailing:   1,
			})
		}
		effects = append(effects, godBlessTextBattleEffect(opts.TargetID))
		if opts.MaxHP > 0 {
			heal := int32(math.Round(float64(opts.MaxHP) * battleGodBlessHealRate))
			if heal < 1 {
				heal = 1
			}
			if actualHeal := applyBattleHealToHP(opts.HP, opts.MaxHP, heal); actualHeal > 0 {
				effects = append(effects, healingBattleEffect(opts.TargetID, actualHeal))
			}
		}
	} else {
		effects = append(effects, applyBattleDamageToHP(opts.TargetID, opts.HP, dmg))
	}

	if opts.GrantHitSP && opts.SP != nil && *opts.HP > 0 {
		maxSP := opts.MaxSP
		if maxSP <= 0 {
			maxSP = defaultBattleMaxSP
		}
		gain := calcHitSPGain(maxSP, opts.EquipEffects.HasFenNu)
		before := *opts.SP
		after := clampInt16(int32(before)+gain, 0, int32(maxSP))
		*opts.SP = after
		if actualGain := int32(after - before); actualGain > 0 {
			effects = append(effects, hitSPGainBattleEffect(opts.TargetID, actualGain))
		}
	}
	return effects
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

// applyBattleDamageToPet 结算宠物承伤，不下发 232 状态锁以保持倒地宠物的操作状态栏可用
func applyBattleDamageToPet(targetID int32, hp *int32, dmg int32) []BattleEffect {
	if hp == nil || dmg <= 0 {
		return nil
	}
	return []BattleEffect{applyBattleDamageToHP(targetID, hp, dmg)}
}

// applyBattleDamageToHPWithBuffs 结算生命伤害并在目标阵亡时移除非永久状态图标，存活时唤醒昏睡
func applyBattleDamageToHPWithBuffs(targetID int32, hp *int32, dmg int32, buffs *[]ActiveBuff) []BattleEffect {
	if hp == nil || dmg <= 0 {
		return nil
	}
	prevHP := *hp
	effects := []BattleEffect{applyBattleDamageToHP(targetID, hp, dmg)}
	if prevHP > 0 && *hp <= 0 {
		effects = append(effects, clearNonPermanentBuffs(targetID, buffs)...)
	} else if *hp > 0 {
		effects = append(effects, wakeSleepingBuffs(targetID, buffs)...)
	}
	return effects
}

// applyBattleDamageToPetWithBuffs 结算宠物承伤并在宠物阵亡时清理头顶与身上的非永久状态，存活时唤醒昏睡
func applyBattleDamageToPetWithBuffs(pet *battlePetCombatant, dmg int32) []BattleEffect {
	if pet == nil || dmg <= 0 {
		return nil
	}
	prevHP := pet.HP
	effects := applyBattleDamageToPet(pet.ID, &pet.HP, dmg)
	if prevHP > 0 && pet.HP <= 0 {
		effects = append(effects, clearNonPermanentBuffs(pet.ID, &pet.Buffs)...)
	} else if pet.HP > 0 {
		effects = append(effects, wakeSleepingBuffs(pet.ID, &pet.Buffs)...)
	}
	return effects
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

// applySkillReviveOrHealEffects 对单个友方目标结算复活技能效果：倒地目标触发起身并清理非永久状态，存活目标按常规治疗回血
func applySkillReviveOrHealEffects(targetID int32, hp *int32, maxHP int32, targetBuffs *[]ActiveBuff, healAmount int32) (effects []BattleEffect, revived bool) {
	if hp == nil {
		return nil, false
	}
	if *hp <= 0 {
		heal := healAmount
		if maxHP > 0 && heal > maxHP {
			heal = maxHP
		}
		if heal < 1 {
			heal = 1
		}
		*hp = heal
		effects = append(effects, reviveBattleEffect(targetID, heal))
		effects = append(effects, clearNonPermanentBuffs(targetID, targetBuffs)...)
		return effects, true
	}
	effMaxHP := maxHP
	if targetBuffs != nil {
		effMaxHP = effectiveBattleMaxHP(maxHP, *targetBuffs)
	}
	actual := applyBattleHealToHP(hp, effMaxHP, healAmount)
	return []BattleEffect{healingBattleEffect(targetID, actual)}, false
}

func resolveBattleConsumableEffects(item *player.Item) (healAmount, manaAmount int32) {
	hpGain, mpGain := player.ResolveConsumableRestore(item)
	if hpGain <= 0 && mpGain <= 0 {
		return defaultBattleHealAmount, 0
	}
	return hpGain, mpGain
}

// clearExpiredVisuals 按图标与编码去重生成清除效果，避免重复下发 Delta=0 导致客户端重挂状态动画
func clearExpiredVisuals(targetID int32, removed []ActiveBuff, remaining []ActiveBuff) []BattleEffect {
	if len(removed) == 0 {
		return nil
	}
	var out []BattleEffect
	emitted := make(map[buffVisualKey]bool, len(removed))
	for _, bf := range removed {
		key := activeBuffVisualKey(bf)
		if emitted[key] || hasActiveBuffVisualKey(remaining, key) {
			continue
		}
		emitted[key] = true
		out = append(out, buffTickBattleEffect(targetID, bf))
	}
	return out
}

func clearNonPermanentBuffsExcluding(targetID int32, buffs *[]ActiveBuff, alreadyEmitted []ActiveBuff) []BattleEffect {
	if buffs == nil || len(*buffs) == 0 {
		return nil
	}
	emitted := make(map[buffVisualKey]bool, len(alreadyEmitted))
	for _, bf := range alreadyEmitted {
		emitted[activeBuffVisualKey(bf)] = true
	}
	var removed []ActiveBuff
	kept := make([]ActiveBuff, 0, len(*buffs))
	for _, bf := range *buffs {
		if bf.IsPermanent {
			kept = append(kept, bf)
			continue
		}
		if bf.RemainingTurns > 0 && !emitted[activeBuffVisualKey(bf)] {
			removed = append(removed, bf)
		}
	}
	*buffs = kept
	return clearExpiredVisuals(targetID, removed, kept)
}

// clearNonPermanentBuffs 清理倒地或阵亡目标身上的非永久状态，并按唯一图标生成 Delta=0 的移除效果
func clearNonPermanentBuffs(targetID int32, buffs *[]ActiveBuff) []BattleEffect {
	return clearNonPermanentBuffsExcluding(targetID, buffs, nil)
}

// applyConsumableReviveOrRestoreEffects 根据道具类型执行战斗内复活或回血回蓝结算，并应用神农回复加成
func applyConsumableReviveOrRestoreEffects(targetID int32, hp *int32, maxHP int32, mp *int32, maxMP int32, targetBuffs *[]ActiveBuff, itemHeal, itemMana int32, isRevive bool, casterHealRate, targetHealRate float64) []BattleEffect {
	if itemHeal <= 0 && itemMana <= 0 {
		itemHeal = defaultBattleHealAmount
	}
	if itemHeal > 0 {
		itemHeal = config.ApplyHealBonus(itemHeal, casterHealRate, targetHealRate)
	}
	if itemMana > 0 {
		itemMana = config.ApplyHealBonus(itemMana, casterHealRate, targetHealRate)
	}
	if isRevive {
		if *hp <= 0 {
			heal := itemHeal
			if maxHP > 0 && heal > maxHP {
				heal = maxHP
			}
			if heal < 1 {
				heal = 1
			}
			*hp = heal
			effects := make([]BattleEffect, 0, 2)
			effects = append(effects, reviveBattleEffect(targetID, heal))
			if mp != nil && maxMP > 0 {
				halfMP := config.ApplyHealBonus(maxMP/2, casterHealRate, targetHealRate)
				if halfMP > 0 {
					mana := applyBattleHealToHP(mp, maxMP, halfMP)
					if mana > 0 {
						effects = append(effects, manaRestoreBattleEffect(targetID, mana))
					}
				}
			}
			effects = append(effects, clearNonPermanentBuffs(targetID, targetBuffs)...)
			return effects
		}
		if itemHeal > 0 {
			heal := applyBattleHealToHP(hp, maxHP, itemHeal)
			return []BattleEffect{healingBattleEffect(targetID, heal)}
		}
		return []BattleEffect{textBattleEffect(targetID, "目标未倒地")}
	}
	if *hp <= 0 {
		return []BattleEffect{textBattleEffect(targetID, "目标已倒地")}
	}
	effects := make([]BattleEffect, 0, 2)
	if itemHeal > 0 {
		effMaxHP := maxHP
		if targetBuffs != nil {
			effMaxHP = effectiveBattleMaxHP(maxHP, *targetBuffs)
		}
		heal := applyBattleHealToHP(hp, effMaxHP, itemHeal)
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
	trailing := int32(0)
	if !buff.IsPermanent && !buff.IsToggleBuff {
		trailing = 1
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
		Delta:      10,
		Text:       displayText,
		Trailing:   trailing,
	}
}

func buffTickBattleEffect(targetID int32, buff ActiveBuff) BattleEffect {
	text := ""
	if buff.BuffType == config.BuffTypeRest {
		text = "休息"
	}
	return BattleEffect{
		EntityID:   targetID,
		Display:    buffDisplay(buff),
		Code:       buffCode(buff),
		EffectType: battleEffectStatus,
		Delta:      0,
		Text:       text,
		Trailing:   0,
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

func skillCooldownApplyEffect(casterID, clientSkillID, turns int32) BattleEffect {
	return BattleEffect{
		EntityID:   casterID,
		Display:    0,
		Code:       clientSkillID * 1000,
		EffectType: battleEffectSkillCooldown,
		Delta:      turns,
		Text:       "",
		Trailing:   0,
	}
}

func skillCooldownTickEffect(unitID, clientSkillID int32) BattleEffect {
	return BattleEffect{
		EntityID:   unitID,
		Display:    0,
		Code:       clientSkillID * 1000,
		EffectType: battleEffectSkillCooldown,
		Delta:      0,
		Text:       "",
		Trailing:   0,
	}
}

func appendSkillCooldownApplyEffect(effects *[]BattleEffect, casterID int32, logic *config.SkillLogic) {
	if effects == nil || casterID <= 0 || logic == nil || logic.CooldownTurns <= 0 || logic.ClientID <= 0 {
		return
	}
	*effects = append(*effects, skillCooldownApplyEffect(casterID, logic.ClientID, int32(logic.CooldownTurns)))
}

func applySkillCooldown(cds *map[int32]*skillCooldownState, logic *config.SkillLogic) {
	if cds == nil || logic == nil || logic.CooldownTurns <= 0 || logic.ClientID <= 0 {
		return
	}
	if *cds == nil {
		*cds = make(map[int32]*skillCooldownState)
	}
	(*cds)[logic.ClientID] = &skillCooldownState{
		RemainingTurns: int32(logic.CooldownTurns),
		SkipNextTick:   true,
	}
}

func tickSkillCooldownsEndOfRound(unitID int32, cds map[int32]*skillCooldownState) []BattleEffect {
	if len(cds) == 0 {
		return nil
	}
	skillIDs := make([]int32, 0, len(cds))
	for skillID := range cds {
		skillIDs = append(skillIDs, skillID)
	}
	sort.Slice(skillIDs, func(i, j int) bool { return skillIDs[i] < skillIDs[j] })

	var effects []BattleEffect
	for _, skillID := range skillIDs {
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
		if unitID > 0 {
			effects = append(effects, skillCooldownTickEffect(unitID, skillID))
		}
		if st.RemainingTurns <= 0 {
			delete(cds, skillID)
		}
	}
	return effects
}

type battleSkillAvailState struct {
	playerDisabled  map[int32]bool
	specialDisabled map[int32]bool
	petDisabled     map[int32]bool
}

func (st *battleSkillAvailState) reset() {
	st.playerDisabled = nil
	st.specialDisabled = nil
	st.petDisabled = nil
}

type battleSkillAvailContext struct {
	Player            *player.Player
	HP                int32
	MaxHP             int32
	MP                int32
	SP                int16
	Cooldowns         map[int32]*skillCooldownState
	FabaoUsedCounts   map[int32]int32
	OwnPet            *battlePetCombatant
	HasLivingEnemyPet bool
}

func normalizedBattleSectCode(p *player.Player) int {
	if p == nil {
		return int(skill.SectShushan)
	}
	sect := int(p.SectCode)
	if sect < 1 || sect > 8 {
		return int(skill.SectShushan)
	}
	return sect
}

func lookupPlayerSkillForBattlePacket(p *player.Player) func(clientID int32, name string) (int16, bool) {
	return func(clientID int32, name string) (int16, bool) {
		if p == nil || p.Skills.Skills == nil {
			return 0, false
		}
		if sk, ok := p.Skills.Skills[clientID]; ok && sk != nil {
			return sk.Level, sk.AutoCast
		}
		for _, sk := range p.Skills.Skills {
			if sk != nil && sk.Name == name {
				return sk.Level, sk.AutoCast
			}
		}
		return 0, false
	}
}

func isBattleSkillTemporarilyUnavailable(logic *config.SkillLogic, skillName string, ctx battleSkillAvailContext) bool {
	if logic == nil || logic.ShouldFallbackToNormalAttack() || logic.IsPassive {
		return false
	}
	if getSkillCooldownRemaining(ctx.Cooldowns, logic.ClientID) > 0 {
		return false
	}
	if logic.TargetOwnPet && (ctx.OwnPet == nil || ctx.OwnPet.HP <= 0) {
		return true
	}
	if logic.TargetEnemyPet && !ctx.HasLivingEnemyPet {
		return true
	}
	if logic.ConsumeAllSP {
		return ctx.SP <= 0
	}
	if logic.MinHPRate > 0 && !logic.MeetsMinHPRequirement(ctx.HP, ctx.MaxHP) {
		return true
	}
	if logic.CostMaxHPRate > 0 {
		costHP := logic.CalcHPCost(ctx.MaxHP)
		if costHP > 0 && ctx.HP <= costHP {
			return true
		}
		if logic.CostMP == 0 {
			return false
		}
	}
	costMP := defaultBattleSkillMPCost
	if skill.IsToggleable(skillName) && logic.CostMP == 0 {
		costMP = 0
	} else if logic.CostMP > 0 {
		costMP = logic.CostMP
	}
	return costMP > 0 && ctx.MP < costMP
}

func isBattlePetSkillTemporarilyUnavailable(logic *config.SkillLogic, pet *battlePetCombatant) bool {
	if logic == nil || pet == nil {
		return false
	}
	if getSkillCooldownRemaining(pet.Cooldowns, logic.ClientID) > 0 {
		return false
	}
	return logic.CostMP > 0 && pet.MP < logic.CostMP
}

func boolMapEqual(a, b map[int32]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		if b[k] != va {
			return false
		}
	}
	return true
}

func buildBattleSkillAvailabilityPackets(state *battleSkillAvailState, ctx battleSkillAvailContext) []*protocol.Packet {
	if state == nil || ctx.Player == nil {
		return nil
	}
	sect := normalizedBattleSectCode(ctx.Player)
	records := skill.BuildBattleRecords(sect, lookupPlayerSkillForBattlePacket(ctx.Player))
	newPlayerDisabled := make(map[int32]bool)
	newSpecialDisabled := make(map[int32]bool)
	var pkts []*protocol.Packet

	specialRecords := make([]skill.Record, 0, len(records))
	for i := range records {
		rec := records[i]
		logic := config.GetSkillLogicByID(rec.ClientID)
		if logic == nil {
			logic = config.GetSkillLogic(rec.Name)
		}
		disabled := isBattleSkillTemporarilyUnavailable(logic, rec.Name, ctx)
		rec.Disabled = disabled
		if disabled {
			newPlayerDisabled[rec.ClientID] = true
			newSpecialDisabled[rec.ClientID] = true
		}
		if state.playerDisabled[rec.ClientID] != disabled {
			pkts = append(pkts, skill.BattleSkillPacket(rec))
		}
		rec.Group = 0
		specialRecords = append(specialRecords, rec)
	}

	for _, fbSkill := range ctx.Player.CollectEquippedFabaoSkills() {
		kind := int8(11)
		if logic := config.GetSkillLogicByID(fbSkill.SkillID); logic != nil {
			kind = config.DetermineSkillKind(logic)
		}
		disabled := ctx.FabaoUsedCounts[fbSkill.SkillID] < 1 && fbSkill.CostMP > 0 && ctx.MP < fbSkill.CostMP
		if disabled {
			newSpecialDisabled[fbSkill.SkillID] = true
		}
		specialRecords = append(specialRecords, skill.Record{
			Name:         fbSkill.Name,
			ClientID:     fbSkill.SkillID,
			Level:        1,
			IconID:       fbSkill.IconID,
			ResourceType: 0,
			Cost:         fbSkill.CostMP*10 + 2,
			Category:     6,
			Kind:         kind,
			AutoCast:     false,
			Disabled:     disabled,
			Group:        1,
		})
	}
	if !boolMapEqual(state.specialDisabled, newSpecialDisabled) {
		pkts = append(pkts, skill.SpecialListPacket(specialRecords))
	}

	newPetDisabled := make(map[int32]bool)
	if ctx.OwnPet != nil {
		petRecords := skill.BuildPetBattleRecordsForModel(ctx.OwnPet.ModelID)
		for i := range petRecords {
			logic := config.GetPetSkillLogicByID(petRecords[i].ClientID)
			if isBattlePetSkillTemporarilyUnavailable(logic, ctx.OwnPet) {
				petRecords[i].Disabled = true
				newPetDisabled[petRecords[i].ClientID] = true
			}
		}
		if !boolMapEqual(state.petDisabled, newPetDisabled) {
			pkts = append(pkts, skill.PetSkillListPacket(petRecords))
		}
	}

	state.playerDisabled = newPlayerDisabled
	state.specialDisabled = newSpecialDisabled
	state.petDisabled = newPetDisabled
	return pkts
}

func buildBattleSkillAvailabilityResetPackets(state *battleSkillAvailState, p *player.Player, petModelID int32) []*protocol.Packet {
	if state == nil || (len(state.playerDisabled) == 0 && len(state.specialDisabled) == 0 && len(state.petDisabled) == 0) {
		return nil
	}
	var pkts []*protocol.Packet
	if p != nil {
		sect := normalizedBattleSectCode(p)
		records := skill.BuildBattleRecords(sect, lookupPlayerSkillForBattlePacket(p))
		for _, rec := range records {
			if state.playerDisabled[rec.ClientID] {
				pkts = append(pkts, skill.BattleSkillPacket(rec))
			}
		}
		if len(state.specialDisabled) > 0 {
			specialRecords := make([]skill.Record, 0, len(records))
			for _, rec := range records {
				rec.Group = 0
				specialRecords = append(specialRecords, rec)
			}
			for _, fbSkill := range p.CollectEquippedFabaoSkills() {
				kind := int8(11)
				if logic := config.GetSkillLogicByID(fbSkill.SkillID); logic != nil {
					kind = config.DetermineSkillKind(logic)
				}
				specialRecords = append(specialRecords, skill.Record{
					Name:         fbSkill.Name,
					ClientID:     fbSkill.SkillID,
					Level:        1,
					IconID:       fbSkill.IconID,
					ResourceType: 0,
					Cost:         fbSkill.CostMP*10 + 2,
					Category:     6,
					Kind:         kind,
					AutoCast:     false,
					Group:        1,
				})
			}
			pkts = append(pkts, skill.SpecialListPacket(specialRecords))
		}
	}
	if len(state.petDisabled) > 0 && petModelID > 0 {
		pkts = append(pkts, skill.PetSkillListPacket(skill.BuildPetBattleRecordsForModel(petModelID)))
	}
	state.reset()
	return pkts
}

func checkFabaoSkillCastLimit(player *player.Player, usedCounts map[int32]int32, logic *config.SkillLogic) (bool, string) {
	if logic == nil || !fabao.IsSkillID(logic.ClientID) {
		return false, ""
	}
	var maxUses int32
	if player != nil {
		maxUses = player.CountEquippedFabaoSkillUses(logic.ClientID)
	}
	return fabao.CheckCastLimit(logic.ClientID, logic.Name, maxUses, usedCounts)
}

const fabaoEffectDurationTurns int32 = 3

type fabaoEffectState struct {
	RemainingTurns int32
	SkipNextTick   bool
}

func activateFabaoEffect(st *fabaoEffectState) {
	if st == nil {
		return
	}
	st.RemainingTurns = fabaoEffectDurationTurns
	st.SkipNextTick = true
}

func tickFabaoEffectEndOfRound(st *fabaoEffectState) {
	if st == nil || st.RemainingTurns <= 0 {
		return
	}
	if st.SkipNextTick {
		st.SkipNextTick = false
		return
	}
	st.RemainingTurns--
}

func isFabaoEffectActive(st fabaoEffectState) bool {
	return st.RemainingTurns > 0
}

func recordFabaoSkillCast(usedCounts *map[int32]int32, effectState *fabaoEffectState, logic *config.SkillLogic) {
	if logic == nil || !fabao.IsSkillID(logic.ClientID) {
		return
	}
	fabao.RecordCast(usedCounts, logic.ClientID)
	activateFabaoEffect(effectState)
}

// appendFabaoCastGrayEffect 释放法宝特技后向客户端下发冷却置灰效果（EffectType 37），使该技能在本场战斗内灰掉不可再选
func appendFabaoCastGrayEffect(effects *[]BattleEffect, casterID int32, logic *config.SkillLogic) {
	if effects == nil || logic == nil || !fabao.IsSkillID(logic.ClientID) {
		return
	}
	*effects = append(*effects, BattleEffect{
		EntityID:   casterID,
		Display:    0,
		Code:       logic.ClientID * 1000,
		EffectType: battleEffectSkillCooldown,
		Delta:      99,
		Text:       "",
		Trailing:   0,
	})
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

// guardTextBattleEffect 护卫飘字效果，使用 SP 类型 33 仅浮现文字而不触发 0 伤害数字
func guardTextBattleEffect(targetID int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      0,
		Text:       "护卫",
		Trailing:   0,
	}
}

// guardBlockBattleEffects 构造护卫者冲至被护卫者身前格挡的效果列表
// 目标条目使用 0 血量复活动作码触发客户端冲锋位移动画，并由瞬时动作类型立即释放双方忙碌锁，
// 使紧随其后的敌方攻击无需等待 800ms 即可在同帧冲锋碰撞并结算双份受击
func guardBlockBattleEffects(guardID, targetID int32) []BattleEffect {
	return []BattleEffect{
		{
			EntityID:   targetID,
			Display:    0,
			Code:       battleNormalEffectCode,
			EffectType: battleEffectRevive,
			Delta:      0,
			Text:       "",
			Trailing:   0,
		},
		guardTextBattleEffect(guardID),
	}
}

// resolveGuardedAttackVisuals 将触发护卫分摊的普攻动作转为技能近身冲锋编码，使客户端同步展示目标与护卫者的双份受击与扣血
func resolveGuardedAttackVisuals(actionType, attackerEffect int32) (int32, int32) {
	if actionType == battleActionNormal {
		if attackerEffect == 0 {
			return battleActionSkill, 2
		}
		return battleActionSkill, attackerEffect
	}
	return actionType, attackerEffect
}

// collectSkillHitTargetSet 收集本次攻击命中的所有去重目标单位编号
func collectSkillHitTargetSet(hits []config.SkillHitResult, fallbackTargetID int32) map[int32]bool {
	set := make(map[int32]bool, len(hits))
	for _, hit := range hits {
		if hit.IsHeal {
			continue
		}
		tid := hit.TargetID
		if tid == 0 {
			tid = fallbackTargetID
		}
		if tid != 0 {
			set[tid] = true
		}
	}
	return set
}

// isGroupSkillAttack 判断本次技能攻击是否属于群体攻击
func isGroupSkillAttack(logic *config.SkillLogic, hitTargets map[int32]bool) bool {
	if len(hitTargets) > 1 {
		return true
	}
	if logic == nil {
		return false
	}
	return logic.TargetMode == config.SkillTargetMulti || logic.TargetMode == config.SkillTargetAll
}

// canGuardApplyToHit 判断指定护卫者是否可对本次受击触发护卫
// 群体攻击若已直接命中护卫者自身则无法护卫，其余情况均可正常护卫
func canGuardApplyToHit(isGroupAttack bool, hitTargets map[int32]bool, guardID int32) bool {
	if guardID <= 0 {
		return false
	}
	if isGroupAttack && hitTargets[guardID] {
		return false
	}
	return true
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

// battleBusyUnlockEffect 构造零副作用的客户端忙碌锁解除效果（EffectType=0 不会改动气血、真气、怒气或状态）
func battleBusyUnlockEffect(entityID int32) BattleEffect {
	return BattleEffect{
		EntityID:   entityID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: 0,
		Delta:      0,
		Text:       "",
		Trailing:   0,
	}
}

// collectSameOwnerUnlockEffects 收集因动作 99 跳过同归属受击回调而可能卡住的单位解除脉冲列表
func collectSameOwnerUnlockEffects(actorID, ownerID, petID int32, effects []BattleEffect) []BattleEffect {
	if len(effects) == 0 || ownerID <= 0 {
		return nil
	}
	var peerID int32
	if petID > 0 {
		switch actorID {
		case ownerID:
			peerID = petID
		case petID:
			peerID = ownerID
		}
	}
	var hasActor, hasPeer, hasOtherOwner bool
	for _, eff := range effects {
		if eff.EntityID <= 0 {
			continue
		}
		if eff.EntityID == actorID {
			hasActor = true
		}
		if peerID > 0 && eff.EntityID == peerID {
			hasPeer = true
		}
		if eff.EntityID != ownerID && (petID <= 0 || eff.EntityID != petID) {
			hasOtherOwner = true
		}
	}
	if !hasPeer {
		return nil
	}
	unlocks := make([]BattleEffect, 0, 2)
	unlocks = append(unlocks, battleBusyUnlockEffect(peerID))
	if !hasOtherOwner && hasActor {
		unlocks = append(unlocks, battleBusyUnlockEffect(actorID))
	}
	return unlocks
}

// battleRoundSyncTracker 追踪单回合内客户端动画锁与状态结算参与单位，用于生成护卫/复活保护节拍与回合末同步屏障
type battleRoundSyncTracker struct {
	hasAnimatedAction       bool
	unitOrder               []int32
	unitSeen                map[int32]bool
	dotKilled               map[int32]bool
	lastAnimatedAttacker    int32
	lastMonsterAttacker     int32
	lastSameOwnerVisualUnit int32
	pendingInstantAnimUnits map[int32]bool
}

func (t *battleRoundSyncTracker) reset() {
	*t = battleRoundSyncTracker{}
}

func (t *battleRoundSyncTracker) addUnit(unitID int32) {
	if unitID <= 0 {
		return
	}
	if t.unitSeen == nil {
		t.unitSeen = make(map[int32]bool)
	}
	if t.unitSeen[unitID] {
		return
	}
	t.unitSeen[unitID] = true
	t.unitOrder = append(t.unitOrder, unitID)
}

func (t *battleRoundSyncTracker) pacerActorForNextAction(attackerID, actionType int32, attackerIsMonster bool, effects []BattleEffect) int32 {
	if len(t.pendingInstantAnimUnits) == 0 || !attackerIsMonster {
		return 0
	}
	if actionType != battleActionNormal && actionType != battleActionSkill {
		return 0
	}
	var matched int32
	if t.pendingInstantAnimUnits[attackerID] {
		matched = attackerID
	} else {
		for _, eff := range effects {
			if t.pendingInstantAnimUnits[eff.EntityID] {
				matched = eff.EntityID
				break
			}
		}
	}
	if matched == 0 {
		return 0
	}
	t.pendingInstantAnimUnits = nil
	return matched
}

func (t *battleRoundSyncTracker) recordAction(attackerID, actionType, targetEffect int32, attackerIsMonster bool, effects []BattleEffect) {
	switch {
	case attackerID == 0:
		// 同归属解锁脉冲在客户端本身等待 800ms，足以让瞬时动作抵达打击帧
		t.pendingInstantAnimUnits = nil
		for _, eff := range effects {
			if eff.EntityID > 0 && (eff.Code == battleLethalEffectCode || eff.Code == 10) {
				if t.dotKilled == nil {
					t.dotKilled = make(map[int32]bool)
				}
				t.dotKilled[eff.EntityID] = true
			}
		}
		if len(effects) > 0 && effects[0].EntityID > 0 && effects[0].EffectType == 0 && !t.dotKilled[effects[0].EntityID] {
			t.lastSameOwnerVisualUnit = effects[0].EntityID
		}
	case actionType == battleActionNormal || actionType == battleActionSkill:
		t.hasAnimatedAction = true
		t.lastSameOwnerVisualUnit = 0
		if attackerID > 0 {
			t.addUnit(attackerID)
			t.lastAnimatedAttacker = attackerID
			if attackerIsMonster {
				t.lastMonsterAttacker = attackerID
			} else {
				t.pendingInstantAnimUnits = nil
			}
		}
		for _, eff := range effects {
			t.addUnit(eff.EntityID)
		}
	case actionType == battleActionClientInstant:
		if hasReviveBattleEffect(effects) {
			t.hasAnimatedAction = true
			t.lastSameOwnerVisualUnit = 0
			if attackerID > 0 {
				t.addUnit(attackerID)
				t.lastAnimatedAttacker = attackerID
				if t.pendingInstantAnimUnits == nil {
					t.pendingInstantAnimUnits = make(map[int32]bool)
				}
				t.pendingInstantAnimUnits[attackerID] = true
			}
			for _, eff := range effects {
				t.addUnit(eff.EntityID)
			}
			return
		}
		for _, eff := range effects {
			if eff.EntityID > 0 && (eff.Code == battleLethalEffectCode || eff.Code == 10) {
				if t.dotKilled == nil {
					t.dotKilled = make(map[int32]bool)
				}
				t.dotKilled[eff.EntityID] = true
			}
		}
		if attackerID > 0 && !attackerIsMonster {
			t.pendingInstantAnimUnits = nil
		}
	default:
		if attackerID > 0 && !attackerIsMonster {
			t.pendingInstantAnimUnits = nil
		}
	}
}

func (t *battleRoundSyncTracker) buildRoundEndBarrier(fallbackActorID int32) (int32, []BattleEffect, bool) {
	if !t.hasAnimatedAction {
		return 0, nil, false
	}
	effects := make([]BattleEffect, 0, len(t.unitOrder))
	for _, uid := range t.unitOrder {
		if t.dotKilled[uid] {
			continue
		}
		effects = append(effects, battleBusyUnlockEffect(uid))
	}
	if len(effects) == 0 {
		return 0, nil, false
	}
	candidates := []int32{
		t.lastSameOwnerVisualUnit,
		t.lastMonsterAttacker,
		t.lastAnimatedAttacker,
		fallbackActorID,
		effects[0].EntityID,
	}
	var actorID int32
	for _, cid := range candidates {
		if cid > 0 && !t.dotKilled[cid] {
			actorID = cid
			break
		}
	}
	if actorID == 0 {
		return 0, nil, false
	}
	return actorID, effects, true
}

func newBattleEffectsPacket(effectKey int16, effects ...BattleEffect) *protocol.Packet {
	pkt := protocol.NewPacket(protocol.OpBattleEffect).
		AddShort(effectKey).
		AddInt(int32(len(effects)))
	var seenTrailing map[int32]bool
	for _, effect := range effects {
		if effect.Trailing == 1 {
			if seenTrailing == nil {
				seenTrailing = make(map[int32]bool, len(effects))
			}
			if seenTrailing[effect.EntityID] {
				effect.Trailing = 0
			} else {
				seenTrailing[effect.EntityID] = true
			}
		}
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

func newBattleEnterTurnPacketWithCountdown(playerID, round, countdown int32) *protocol.Packet {
	if countdown <= 0 {
		countdown = 30
	}
	return protocol.NewPacket(protocol.OpBattleControl).
		AddByte(battleSubCmdEnterTurn).
		AddInt(playerID).
		AddByte(0).
		AddInt(round).
		AddInt(countdown).
		AddInt(0).
		AddInt(0)
}

func newBattleEnterTurnPacket(playerID, round int32) *protocol.Packet {
	return newBattleEnterTurnPacketWithCountdown(playerID, round, 30)
}

const (
	battleAutoFormID int32 = 108

	battleAutoWidgetBox       int32 = 108001
	battleAutoWidgetTitle     int32 = 108002
	battleAutoWidgetSetting   int32 = 108003
	battleAutoWidgetCancel    int32 = 108004
	battleAutoWidgetHide      int32 = 108005
	battleAutoWidgetRounds    int32 = 108006
	battleAutoWidgetMiniPanel int32 = 108007
	battleAutoWidgetMiniText  int32 = 108009
)

// newBattleShowAutoBoxPacket 将客户端已打开的 Form 108 自动战斗栏从最小化展开为完整选择框
func newBattleShowAutoBoxPacket() *protocol.Packet {
	return protocol.NewPacket(protocol.OpUIForm).
		AddShort(2).
		AddInt(battleAutoFormID).
		AddByte(6).
		AddInt(battleAutoWidgetBox).
		AddInt(battleAutoWidgetTitle).
		AddInt(battleAutoWidgetSetting).
		AddInt(battleAutoWidgetCancel).
		AddInt(battleAutoWidgetHide).
		AddInt(battleAutoWidgetRounds).
		AddByte(2).
		AddInt(battleAutoWidgetMiniPanel).
		AddInt(battleAutoWidgetMiniText).
		AddByte(1).
		AddInt(battleAutoWidgetSetting).
		AddByte(0).
		AddByte(0).
		AddByte(0)
}

// restorePetAutoCmdIfClientReset 在死亡重置后恢复客户端默认回退为普攻的宠物自动技能
func restorePetAutoCmdIfClientReset(incoming, saved *BattleCommand) {
	if incoming == nil || saved == nil {
		return
	}
	if incoming.Action == battleActionNormal && incoming.SkillID == 0 && saved.Action == battleActionSkill && saved.SkillID > 0 {
		incoming.Action = saved.Action
		incoming.SkillID = saved.SkillID
		incoming.SkillLevel = saved.SkillLevel
		incoming.TargetID = saved.TargetID
		incoming.TargetPosition = saved.TargetPosition
	}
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

func clampBattleRewardInt32(v int64) int32 {
	if v <= 0 {
		return 0
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}

// newBattleRewardPacket 构造客户端原版战后顶部奖励横幅封包（OpCode 1049，子命令 3）
// 该封包须在 OpBattleFinish 之前下发，退出战斗后由客户端自动弹出顶部横幅
func newBattleRewardPacket(exp, petExp, mountExp, silver, cultivation, popularity int32, dropText string) *protocol.Packet {
	return protocol.NewPacket(protocol.OpBattleReward).
		AddByte(3).
		AddInt(exp).
		AddInt(petExp).
		AddInt(mountExp).
		AddInt(silver).
		AddInt(cultivation).
		AddInt(popularity).
		AddString(dropText).
		AddByte(0).
		AddString("").
		AddString("")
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
	return newBattleActionPacketWithHits(
		round, attackerID, targetID, actionType, 1, attackerEffect, targetEffect, effectKey, actionName,
	)
}

// continuousComboHitCount 计算连续近战普攻下发给客户端的挥砍次数
// 客户端后续伤害包固定间隔 800ms，8 帧普攻约 480ms，3/4 段伤害需多 1 次挥砍覆盖末段弹伤时机，避免提前回位后才弹出伤害
func continuousComboHitCount(executedHits int) int32 {
	if executedHits <= 0 {
		return 1
	}
	if executedHits >= 3 {
		return int32(executedHits + 1)
	}
	return int32(executedHits)
}

func newBattleActionPacketWithHits(
	round, attackerID, targetID, actionType, hitCount, attackerEffect, targetEffect int32,
	effectKey int16,
	actionName string,
) *protocol.Packet {
	if actionType == battleActionNormal || actionType == battleActionSkill {
		if hitCount <= 0 {
			hitCount = 1
		}
	} else {
		// 非动画动作在客户端不会触发动画结束回调清零 x2.m，写入 0 可确保 m.java:927/973 主动归零，避免污染后续多段连击冲刺
		hitCount = 0
	}
	return protocol.NewPacket(protocol.OpBattleAction).
		AddInt(round).
		AddInt(attackerID).
		AddInt(targetID).
		AddInt(0).
		AddInt(0).
		AddInt(actionType).
		AddInt(0).
		AddInt(hitCount).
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
	return newBattleCombatantPacketWithAura(
		entityID, modelID, level, avatarID, camp,
		currentHP, maxHP, currentMP, maxMP, unitID,
		name, currentSP, combatantType, position, 0,
	)
}

func newBattleCombatantPacketWithAura(
	entityID, modelID int32,
	level int16,
	avatarID, camp int16,
	currentHP, maxHP, currentMP, maxMP, unitID int32,
	name string,
	currentSP, combatantType, position int16,
	auraScore int32,
) *protocol.Packet {
	controlMarker := int8(1)
	if combatantType == 2 {
		// 参战宠物的状态标志需大于 99 以禁止手动捕捉，同时避免对 100 取模等于 2，
		// 防止勾选“捕捉宝宝”时客户端将出战宠物误判为野生宝宝而改发自动捕捉包
		controlMarker = 101
	}
	return protocol.NewPacket(protocol.OpBattleUnit).
		AddInt(entityID).
		AddInt(modelID).
		AddInt(0).
		AddInt(auraScore).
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
	p *player.Player,
) {
	*out = append(*out, newBattleCombatantPacket(
		unitID, battleModel, level, avatarID, camp,
		hp, maxHP, mp, maxMP, unitID, name, sp, 1, position,
	))
	*out = append(*out, social.NewPlayerArmorAppearancePacket(unitID, player.ResolvePlayerArmorAppearance(p), false))
	weaponClass, weaponImageID, weaponEffectID := player.ResolvePlayerWeaponAppearance(p)
	*out = append(*out, social.BuildPlayerWeaponAppearancePackets(unitID, battleModel, weaponClass, weaponImageID, weaponEffectID, false)...)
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
func (e *Env) resolveToggleSkillNameLocked(s Session) string {
	if s == nil {
		return ""
	}
	if s.ActiveToggleSkill() != "" {
		return s.ActiveToggleSkill()
	}
	if s.Player() != nil && s.Player().Skills.Skills != nil {
		for _, sk := range s.Player().Skills.Skills {
			if sk != nil && sk.AutoCast && skill.IsToggleable(sk.Name) {
				return sk.Name
			}
		}
	}
	return ""
}

// buildBattleSubmittedCommandLocked 解析并构建同步战场单回合指令
func (e *Env) buildBattleSubmittedCommandLocked(s Session, cmd BattleCommand) *battleSubmittedCommand {
	return e.buildBattleSubmittedCommandWithIgnoreItemLocked(s, cmd, false)
}

// buildBattleSubmittedCommandWithIgnoreItemLocked 构建同步战场指令，按需跳过道具消耗
func (e *Env) buildBattleSubmittedCommandWithIgnoreItemLocked(s Session, cmd BattleCommand, ignoreItem bool) *battleSubmittedCommand {
	sub := &battleSubmittedCommand{cmd: cmd}
	switch cmd.Action {
	case battleActionSkill:
		logic, skillName, skillLevel := e.resolveBattleSkill(s, cmd)
		sub.logic = logic
		sub.skillName = skillName
		sub.skillLvl = skillLevel
	case battleActionUseItem:
		if !ignoreItem && cmd.SkillID > 0 {
			if item, remaining, gridSlot, ok := s.Player().ConsumeBagConsumableWithSync(int64(cmd.SkillID)); ok && item != nil {
				e.syncConsumedBagItem(s, item, remaining, gridSlot)
				sub.itemName = item.Name
				sub.itemHeal, sub.itemMana = resolveBattleConsumableEffects(item)
				sub.itemIsRevive = isReviveConsumable(item)
				sub.consumedItem = item
				sub.consumedGridSlot = gridSlot
			}
		}
	}
	return sub
}

// refundSubmittedBattleConsumable 退回因单位中途被控而取消结算的已扣消耗品，并排队下发背包同步包
func refundSubmittedBattleConsumable(sess Session, sub *battleSubmittedCommand, out *[]battleOutboundPacket) {
	if sess == nil || sess.Player() == nil || sub == nil || sub.consumedItem == nil {
		return
	}
	item := sub.consumedItem
	gridSlot := sub.consumedGridSlot
	sub.consumedItem = nil
	restored, restoredSlot, ok := sess.Player().RestoreConsumedBagItem(item, gridSlot)
	if !ok || restored == nil || sess.IsClosed() || out == nil {
		return
	}
	if pkt := sess.BuildItemSyncPacket(1, restored, 0, restoredSlot, -1, nil); pkt != nil {
		*out = append(*out, battleOutboundPacket{dst: sess, pkt: pkt})
	}
}

// shouldExecuteActionAfterAllEnemiesDead 判断敌方全灭后该动作是否仍需执行完毕再退出战斗
func shouldExecuteActionAfterAllEnemiesDead(cmd BattleCommand, logic *config.SkillLogic) bool {
	if cmd.Action == battleActionUseItem {
		return true
	}
	if cmd.Action == battleActionSkill && logic != nil && !logic.ShouldFallbackToNormalAttack() && !logic.TargetEnemyPet {
		return logic.TargetOwnPet || logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf
	}
	return false
}

// canCastAllySkillPostVictory 校验敌方全灭后施放己方或自身技能的条件，避免法力不足、冷却或祭宝次数耗尽时回退普攻
func canCastAllySkillPostVictory(logic *config.SkillLogic, mp int32, cooldowns map[int32]*skillCooldownState, ownPet *battlePetCombatant, player *player.Player, fabaoUsed map[int32]int32) bool {
	if logic == nil || logic.ShouldFallbackToNormalAttack() || logic.ConsumeAllSP {
		return false
	}
	if blocked, _ := checkFabaoSkillCastLimit(player, fabaoUsed, logic); blocked {
		return false
	}
	costMP := defaultBattleSkillMPCost
	if skill.IsToggleable(logic.Name) && logic.CostMP == 0 {
		costMP = 0
	} else if logic.CostMP > 0 {
		costMP = logic.CostMP
	}
	if mp < costMP || getSkillCooldownRemaining(cooldowns, logic.ClientID) > 0 {
		return false
	}
	if logic.TargetOwnPet && (ownPet == nil || ownPet.HP <= 0) {
		return false
	}
	return true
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
		} else if cmd.Action == battleActionDefend {
			st.autoSkillCleared = false
		}
	} else if !st.hasAutoClientCmd && cmd.Action == battleActionSkill && cmd.SkillID > 0 {
		// 首次收到客户端自动设置窗口显式选定的技能时，不被战前或面板残余清空标记覆盖
		st.preferPanelAutoSkill = false
		st.autoSkillCleared = false
	}
	st.hasAutoClientCmd = true
	st.lastAutoClientAction = cmd.Action
	st.lastAutoClientSkillID = cmd.SkillID
}

// applyConfiguredSkill 将面板勾选的自动招式应用到战斗指令
func (st battleAutoSkillState) applyConfiguredSkill(s Session, cmd *BattleCommand, selfID, fallbackEnemyID int32) {
	if s == nil || cmd == nil {
		return
	}
	// 防御、护卫与使用道具属于明确指令，不能被自动攻击招式覆盖
	if cmd.Action != battleActionNormal && cmd.Action != 0 && cmd.Action != battleActionSkill {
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
	if sk, logic := getConfiguredAutoBattleSkill(s); sk != nil {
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
		if logic != nil && !logic.ShouldFallbackToNormalAttack() && (logic.Scope == config.SkillScopeAlly || logic.Scope == config.SkillScopeSelf) {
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

// battleDropEntry 描述战后横幅展示的单项道具掉落
type battleDropEntry struct {
	name  string
	count int32
}

// pveVictoryRewardResult 汇总单名参战者 PvE 胜利后的数值收益与道具掉落
type pveVictoryRewardResult struct {
	exp         int64
	silver      int64
	cultivation int32
	drops       []battleDropEntry
	itemSyncs   []player.ConsumableSlotSync
	fullNotices []string
}

func formatBattleDropBannerText(drops []battleDropEntry) string {
	if len(drops) == 0 {
		return ""
	}
	parts := make([]string, 0, len(drops))
	for _, d := range drops {
		if d.name == "" || d.count <= 0 {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s×%d", d.name, d.count))
	}
	if len(parts) == 0 {
		return ""
	}
	return "*4获得：" + strings.Join(parts, " ")
}

func (r pveVictoryRewardResult) hasBannerContent() bool {
	return r.exp > 0 || r.silver > 0 || r.cultivation > 0 || len(r.drops) > 0
}

func applyPvEVictoryRewards(
	p *player.Player,
	npcDef *npc.Definition,
	towerHook *fuben.BattleHook,
	sharedFireTier int8,
	hasSharedFireDrop bool,
	rollFirePerPlayer bool,
) pveVictoryRewardResult {
	var out pveVictoryRewardResult
	if p == nil {
		return out
	}
	if npcDef != nil && npcDef.Battle != nil {
		if npcDef.Battle.WinExp > 0 {
			p.AddExp(npcDef.Battle.WinExp)
			out.exp = npcDef.Battle.WinExp
		}
		if npcDef.Battle.WinSilver > 0 {
			p.AddSilver(npcDef.Battle.WinSilver)
			out.silver = npcDef.Battle.WinSilver
		}
		if npcDef.Battle.WinCultivation > 0 {
			p.AddCultivation(npcDef.Battle.WinCultivation)
			out.cultivation = npcDef.Battle.WinCultivation
		}
	}

	if rollFirePerPlayer {
		if res, ok := applyTrialFireEssenceDrop(p, npcDef); ok {
			if res.full {
				if res.notice != "" {
					out.fullNotices = append(out.fullNotices, res.notice)
				}
			} else {
				out.itemSyncs = append(out.itemSyncs, res.syncs...)
				if res.itemName != "" {
					out.drops = append(out.drops, battleDropEntry{name: res.itemName, count: 1})
				}
			}
		}
	} else if hasSharedFireDrop {
		if res, ok := grantTrialFireEssenceTier(p, sharedFireTier); ok {
			if res.full {
				if res.notice != "" {
					out.fullNotices = append(out.fullNotices, res.notice)
				}
			} else {
				out.itemSyncs = append(out.itemSyncs, res.syncs...)
				if res.itemName != "" {
					out.drops = append(out.drops, battleDropEntry{name: res.itemName, count: 1})
				}
			}
		}
	}

	if towerHook != nil && towerHook.FubenID == tower.FubenID {
		for _, drop := range tower.RollFloorDrops(towerHook.Floor, tower.MonsterKind(towerHook.Kind)) {
			if drop.TemplateID == 0 || drop.Count <= 0 {
				continue
			}
			syncs, err := p.AddBagStackWithBind(drop.TemplateID, drop.Name, drop.Count, false)
			if err != nil {
				out.fullNotices = append(out.fullNotices, fmt.Sprintf("随身背包已满，未能获得【%s】×%d，请及时清理。", drop.Name, drop.Count))
			} else {
				out.itemSyncs = append(out.itemSyncs, syncs...)
				out.drops = append(out.drops, battleDropEntry{name: drop.Name, count: drop.Count})
			}
		}
	}
	return out
}

func (e *Env) sendPvEVictoryRewardBanner(s Session, res pveVictoryRewardResult) {
	if s == nil || !res.hasBannerContent() {
		return
	}
	pkt := newBattleRewardPacket(
		clampBattleRewardInt32(res.exp),
		0,
		0,
		clampBattleRewardInt32(res.silver),
		res.cultivation,
		0,
		formatBattleDropBannerText(res.drops),
	)
	_ = s.SendPacket(pkt)
}

func (e *Env) sendPvEVictoryDropSyncs(s Session, res pveVictoryRewardResult) {
	if s == nil {
		return
	}
	for _, entry := range res.itemSyncs {
		if entry.Item != nil {
			s.SendItemSync(entry.Item, 0, entry.GridSlot)
		}
	}
	for _, notice := range res.fullNotices {
		if notice != "" {
			s.SendSystemNotice(notice)
			s.SendFloatingNotice(notice)
		}
	}
}

// sendPvEBattleOutcomeNotices 下发 PvE 战后经验银两同步与失利/撤退提示
func (e *Env) sendPvEBattleOutcomeNotices(s Session, outcome int8, enemyName string, npcDef *npc.Definition) {
	switch outcome {
	case BattleOutcomeVictory:
		s.SyncExperience()
		s.SyncWealth()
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

// TrialFireEssenceDropRate 试炼战斗胜利后掉落火精的概率
const TrialFireEssenceDropRate = 0.50

var (
	trialFireEssenceRollMu sync.RWMutex
	trialFireEssenceRoll   = func() (float64, int) {
		return rand.Float64(), rand.Intn(100)
	}
)

// SetTrialFireEssenceRollForTest 替换试炼火精掉落随机源并返回恢复函数（测试用）
func SetTrialFireEssenceRollForTest(fn func() (dropRoll float64, tierRoll int)) func() {
	trialFireEssenceRollMu.Lock()
	prev := trialFireEssenceRoll
	if fn != nil {
		trialFireEssenceRoll = fn
	} else {
		trialFireEssenceRoll = func() (float64, int) {
			return rand.Float64(), rand.Intn(100)
		}
	}
	trialFireEssenceRollMu.Unlock()
	return func() {
		trialFireEssenceRollMu.Lock()
		trialFireEssenceRoll = prev
		trialFireEssenceRollMu.Unlock()
	}
}

func isTrialBattleNPC(npcDef *npc.Definition) bool {
	return npcDef != nil && npcDef.Battle != nil && strings.Contains(npcDef.Battle.BattleType, "试炼")
}

func rollTrialFireEssenceDrop() (int8, bool) {
	trialFireEssenceRollMu.RLock()
	fn := trialFireEssenceRoll
	trialFireEssenceRollMu.RUnlock()
	dropRoll, tierRoll := fn()
	if dropRoll >= TrialFireEssenceDropRate {
		return 0, false
	}
	switch {
	case tierRoll < 60:
		return 3, true
	case tierRoll < 90:
		return 4, true
	default:
		return 5, true
	}
}

type trialFireEssenceDropResult struct {
	syncs    []player.ConsumableSlotSync
	itemName string
	notice   string
	full     bool
}

func grantTrialFireEssenceTier(p *player.Player, tier int8) (trialFireEssenceDropResult, bool) {
	if p == nil {
		return trialFireEssenceDropResult{}, false
	}
	tpl, found := config.GetFireEssenceTemplateByTier(tier)
	if !found || tpl == nil {
		return trialFireEssenceDropResult{}, false
	}
	syncs, err := p.AddMaterialStack(tpl.TemplateID, tpl.Name, 1, false)
	if err != nil {
		return trialFireEssenceDropResult{
			itemName: tpl.Name,
			notice:   fmt.Sprintf("试炼掉落【%s】，但材料背包已满，请及时清理。", tpl.Name),
			full:     true,
		}, true
	}
	return trialFireEssenceDropResult{
		syncs:    syncs,
		itemName: tpl.Name,
		notice:   fmt.Sprintf("试炼掉落：获得【%s】x1（已存入材料背包）！", tpl.Name),
	}, true
}

func applyTrialFireEssenceDrop(p *player.Player, npcDef *npc.Definition) (trialFireEssenceDropResult, bool) {
	if p == nil || !isTrialBattleNPC(npcDef) {
		return trialFireEssenceDropResult{}, false
	}
	tier, ok := rollTrialFireEssenceDrop()
	if !ok {
		return trialFireEssenceDropResult{}, false
	}
	return grantTrialFireEssenceTier(p, tier)
}

var (
	battleRandFloatMu sync.RWMutex
	battleRandFloat   = rand.Float64
)

// SetBattleRandFloatForTest 替换战斗随机源并返回恢复函数（测试用）
func SetBattleRandFloatForTest(fn func() float64) func() {
	battleRandFloatMu.Lock()
	prev := battleRandFloat
	if fn != nil {
		battleRandFloat = fn
	} else {
		battleRandFloat = rand.Float64
	}
	battleRandFloatMu.Unlock()
	restoreConfig := config.SetSkillRandFloatForTest(fn)
	return func() {
		battleRandFloatMu.Lock()
		battleRandFloat = prev
		battleRandFloatMu.Unlock()
		restoreConfig()
	}
}

func rollBattleRandFloat() float64 {
	battleRandFloatMu.RLock()
	fn := battleRandFloat
	battleRandFloatMu.RUnlock()
	if fn == nil {
		return rand.Float64()
	}
	return fn()
}

func resolveCurseResist(val int16) int16 {
	if val <= 0 {
		return player.DefaultCurseResist
	}
	return val
}

func isFrozenBuffs(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeFreeze && bf.RemainingTurns > 0 {
			return true
		}
	}
	return false
}

func isSleepingBuffs(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeSleep && bf.RemainingTurns > 0 {
			return true
		}
	}
	return false
}

func isRestingBuffs(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeRest && bf.RemainingTurns > 0 {
			return true
		}
	}
	return false
}

func isIncapacitatedBuffs(buffs []ActiveBuff) bool {
	return isFrozenBuffs(buffs) || isSleepingBuffs(buffs) || isRestingBuffs(buffs)
}

func incapacitatedActionName(buffs []ActiveBuff) string {
	if isFrozenBuffs(buffs) {
		return "冰冻"
	}
	if isSleepingBuffs(buffs) {
		return "昏睡"
	}
	if isRestingBuffs(buffs) {
		return "休息"
	}
	return "无法行动"
}

func resolveSleepBaseChance(logic *config.SkillLogic, skillLevel int16) float64 {
	if skillLevel < 1 {
		skillLevel = 1
	}
	if logic != nil && logic.Buff != nil {
		for _, eff := range logic.Buff.Effects {
			if eff.EffectKey == "昏睡率" {
				if v := eff.Calc(int32(skillLevel)); v > 0 {
					return v
				}
			}
		}
		if logic.Buff.Rate > 0 {
			return logic.Buff.Rate
		}
	}
	return 0.60
}

func rollSleepByCurseResist(baseChance float64, targetCurseResist int16) bool {
	if baseChance <= 0 {
		baseChance = 0.60
	}
	resist := resolveCurseResist(targetCurseResist)
	effective := baseChance - float64(resist)/10000.0
	if effective < 0.05 {
		effective = 0.05
	} else if effective > 0.95 {
		effective = 0.95
	}
	return battleRandFloat() < effective
}

// applySleepBuffToTarget 按昏睡率与诅咒抗性判定昏睡命中，返回状态或抵抗飘字效果
func applySleepBuffToTarget(targetID int32, targetBuffs *[]ActiveBuff, curseResist int16, logic *config.SkillLogic, skillName string, skillLevel int16) BattleEffect {
	baseChance := resolveSleepBaseChance(logic, skillLevel)
	if rollSleepByCurseResist(baseChance, curseResist) {
		ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
		ab.BuffType = config.BuffTypeSleep
		ab.IsPermanent = false
		if ab.RemainingTurns <= 0 {
			ab.RemainingTurns = 2
		}
		if ab.DisplayVisual <= 0 {
			ab.DisplayVisual = 43
		}
		if ab.DisplayText == "" {
			ab.DisplayText = "昏睡"
		}
		ab.SkipNextTick = false
		return applyTimedBuffWithVisual(targetID, targetBuffs, ab, ab.DisplayText)
	}
	return textBattleEffect(targetID, "抵抗")
}

// wakeSleepingBuffs 受到直接气血伤害后清除昏睡状态并同步移除头顶表现
func wakeSleepingBuffs(targetID int32, buffs *[]ActiveBuff) []BattleEffect {
	if buffs == nil || len(*buffs) == 0 {
		return nil
	}
	var removed []ActiveBuff
	kept := make([]ActiveBuff, 0, len(*buffs))
	for _, bf := range *buffs {
		if bf.BuffType == config.BuffTypeSleep && bf.RemainingTurns > 0 {
			removed = append(removed, bf)
			continue
		}
		kept = append(kept, bf)
	}
	if len(removed) == 0 {
		return nil
	}
	*buffs = kept
	return clearExpiredVisuals(targetID, removed, kept)
}

func isCharmedActionActive(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeCharm && bf.RemainingTurns > 0 {
			return true
		}
	}
	return false
}

func resolveCharmBaseChance(logic *config.SkillLogic, skillLevel int16) float64 {
	if skillLevel < 1 {
		skillLevel = 1
	}
	if logic != nil && logic.Buff != nil {
		for _, eff := range logic.Buff.Effects {
			if eff.EffectKey == "魅惑率" {
				if v := eff.Calc(int32(skillLevel)); v > 0 {
					return v
				}
			}
		}
		if logic.Buff.Rate > 0 {
			return logic.Buff.Rate
		}
	}
	return 0.60
}

func rollCharmByCurseResist(baseChance float64, targetCurseResist int16) bool {
	if baseChance <= 0 {
		baseChance = 0.60
	}
	resist := resolveCurseResist(targetCurseResist)
	effective := baseChance - float64(resist)/10000.0
	if effective < 0.05 {
		effective = 0.05
	} else if effective > 0.95 {
		effective = 0.95
	}
	return battleRandFloat() < effective
}

// applyCharmBuffToTarget 按魅惑率与诅咒抗性判定魅惑命中，返回状态或抵抗飘字效果
func applyCharmBuffToTarget(targetID int32, targetBuffs *[]ActiveBuff, curseResist int16, logic *config.SkillLogic, skillName string, skillLevel int16) BattleEffect {
	baseChance := resolveCharmBaseChance(logic, skillLevel)
	if rollCharmByCurseResist(baseChance, curseResist) {
		ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
		ab.BuffType = config.BuffTypeCharm
		ab.IsPermanent = false
		if ab.RemainingTurns <= 0 {
			ab.RemainingTurns = 3
		}
		if ab.DisplayVisual <= 0 {
			ab.DisplayVisual = 44
		}
		if ab.DisplayText == "" {
			ab.DisplayText = "魅惑"
		}
		ab.SkipNextTick = true
		return applyTimedBuffWithVisual(targetID, targetBuffs, ab, ab.DisplayText)
	}
	return textBattleEffect(targetID, "抵抗")
}

func resolveFreezeBaseChance(logic *config.SkillLogic) float64 {
	if logic != nil && logic.Buff != nil {
		for _, eff := range logic.Buff.Effects {
			if eff.EffectKey == "冰冻率" {
				if v := eff.Calc(1); v > 0 {
					return v
				}
			}
		}
		if logic.Buff.Rate > 0 {
			return logic.Buff.Rate
		}
	}
	return 0.80
}

// rollFreezeByCurseResist 按基础冰冻率与诅咒抗性判定冰冻命中与持续回合数
func rollFreezeByCurseResist(baseChance float64, targetCurseResist int16) (frozen bool, turns int) {
	if baseChance <= 0 {
		baseChance = 0.80
	}
	resist := resolveCurseResist(targetCurseResist)
	effective := baseChance - float64(resist)/10000.0
	if effective < 0.05 {
		effective = 0.05
	} else if effective > 0.95 {
		effective = 0.95
	}
	if battleRandFloat() >= effective {
		return false, 0
	}

	r := battleRandFloat()
	switch {
	case r < 0.50:
		return true, 3
	case r < 0.80:
		return true, 2
	default:
		return true, 1
	}
}

func resolveCounterParamsFromEffects(effects []config.BuffEffectStat, lvl int32, name string, customVisual int32) (rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	if lvl < 1 {
		lvl = 1
	}
	hasRate, hasAtkRate, hasFlat := false, false, false
	for _, eff := range effects {
		switch eff.EffectKey {
		case "反击率":
			rate = eff.Calc(lvl)
			hasRate = true
		case "反击系数":
			atkRate = eff.Calc(lvl)
			hasAtkRate = true
		case "反击提成":
			flatBonus = int32(math.Round(eff.Calc(lvl)))
			hasFlat = true
		}
	}
	if !hasRate {
		rate = 0.10 + 0.01*float64(lvl)
	}
	if rate > 0.30 {
		rate = 0.30
	}
	if !hasAtkRate {
		atkRate = 0.30
	}
	if !hasFlat {
		flatBonus = 40 + 15*int32(lvl-1)
	}
	if name == "" {
		name = "神龙摆尾"
	}
	return rate, atkRate, flatBonus, name, int16(lvl), customVisual
}

func resolveCounterSpec(buffs []ActiveBuff) (ok bool, rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	for _, bf := range buffs {
		if bf.BuffType != config.BuffTypeCounter {
			continue
		}
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		name := "神龙摆尾"
		var customVis int32
		if bf.SkillID > 0 {
			if logic := config.GetSkillLogicByID(bf.SkillID); logic != nil {
				name = logic.Name
				customVis = logic.Visuals.TargetEffect
			}
		} else if logic := config.GetSkillLogic(name); logic != nil {
			customVis = logic.Visuals.TargetEffect
		}
		rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveCounterParamsFromEffects(bf.Effects, bf.SkillLevel, name, customVis)
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	return false, 0, 0, 0, "", 0, 0
}

// resolveEffectiveCounterSpec 优先读取身上的反击状态，未挂时查找已学被动反击技能（如神龙摆尾）
func resolveEffectiveCounterSpec(p *player.Player, skills map[int32]*player.LearnedSkill, buffs []ActiveBuff) (ok bool, rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	if ok, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveCounterSpec(buffs); ok {
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	if skills == nil && p != nil {
		skills = p.Skills.Skills
	}
	for _, sk := range skills {
		if sk == nil || sk.Level <= 0 {
			continue
		}
		logic := config.GetSkillLogic(sk.Name)
		if logic == nil && sk.SkillID > 0 {
			logic = config.GetSkillLogicByID(sk.SkillID)
		}
		if logic == nil || !logic.IsPassive || logic.Buff == nil || logic.Buff.BuffType != config.BuffTypeCounter {
			continue
		}
		name := logic.Name
		if name == "" {
			name = sk.Name
		}
		rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveCounterParamsFromEffects(logic.Buff.Effects, int32(sk.Level), name, logic.Visuals.TargetEffect)
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	return false, 0, 0, 0, "", 0, 0
}

// resolveCounterAttackVisuals 返回反击动作编码与特效，未单独配置时复用普攻
func resolveCounterAttackVisuals(p *player.Player, customTargetEffect int32) (actionType, attackerEffect, targetEffect int32) {
	var sectCode, weaponClass int8
	if p != nil {
		sectCode = p.SectCode
		weaponClass, _, _ = player.ResolvePlayerWeaponAppearance(p)
	}
	actionType, attackerEffect, targetEffect = resolveNormalAttackVisuals(sectCode, weaponClass)
	if customTargetEffect > 0 {
		targetEffect = customTargetEffect
	}
	return actionType, attackerEffect, targetEffect
}

func resolveAttackFollowUpParamsFromEffects(effects []config.BuffEffectStat, lvl int32, name string, customVisual int32) (rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	if lvl < 1 {
		lvl = 1
	}
	hasRate, hasAtkRate, hasFlat := false, false, false
	for _, eff := range effects {
		switch eff.EffectKey {
		case "追击率":
			rate = eff.Calc(lvl)
			hasRate = true
		case "追击系数":
			atkRate = eff.Calc(lvl)
			hasAtkRate = true
		case "追击提成":
			flatBonus = int32(math.Round(eff.Calc(lvl)))
			hasFlat = true
		}
	}
	if !hasRate {
		rate = 0.10 + 0.01*float64(lvl)
	}
	if rate < 0 {
		rate = 0
	} else if rate > 0.30 {
		rate = 0.30
	}
	if !hasAtkRate {
		atkRate = 0.30
	}
	if !hasFlat {
		flatBonus = 40 + 15*int32(lvl-1)
	}
	if name == "" {
		name = "回马枪"
	}
	targetEffect = customVisual
	if targetEffect <= 0 {
		if ref := config.GetSkillLogic("威震四方"); ref != nil && ref.Visuals.TargetEffect > 0 {
			targetEffect = ref.Visuals.TargetEffect
		}
	}
	if targetEffect <= 0 {
		targetEffect = config.VisualWeizhen
	}
	return rate, atkRate, flatBonus, name, int16(lvl), targetEffect
}

func resolveAttackFollowUpSpec(buffs []ActiveBuff) (ok bool, rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	for _, bf := range buffs {
		if bf.BuffType != config.BuffTypeAttackFollowUp {
			continue
		}
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		name := "回马枪"
		var customVis int32
		if bf.SkillID > 0 {
			if logic := config.GetSkillLogicByID(bf.SkillID); logic != nil {
				name = logic.Name
				customVis = logic.Visuals.TargetEffect
			}
		} else if logic := config.GetSkillLogic(name); logic != nil {
			customVis = logic.Visuals.TargetEffect
		}
		rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveAttackFollowUpParamsFromEffects(bf.Effects, bf.SkillLevel, name, customVis)
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	return false, 0, 0, 0, "", 0, 0
}

// resolveEffectiveAttackFollowUpSpec 优先读取身上的追击状态，未挂时查找已学被动追击技能（如回马枪）
func resolveEffectiveAttackFollowUpSpec(p *player.Player, skills map[int32]*player.LearnedSkill, buffs []ActiveBuff) (ok bool, rate, atkRate float64, flatBonus int32, skillName string, skillLevel int16, targetEffect int32) {
	if ok, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveAttackFollowUpSpec(buffs); ok {
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	if skills == nil && p != nil {
		skills = p.Skills.Skills
	}
	for _, sk := range skills {
		if sk == nil || sk.Level <= 0 {
			continue
		}
		logic := config.GetSkillLogic(sk.Name)
		if logic == nil && sk.SkillID > 0 {
			logic = config.GetSkillLogicByID(sk.SkillID)
		}
		if logic == nil || !logic.IsPassive || logic.Buff == nil || logic.Buff.BuffType != config.BuffTypeAttackFollowUp {
			continue
		}
		name := logic.Name
		if name == "" {
			name = sk.Name
		}
		rate, atkRate, flatBonus, skillName, skillLevel, targetEffect = resolveAttackFollowUpParamsFromEffects(logic.Buff.Effects, int32(sk.Level), name, logic.Visuals.TargetEffect)
		return true, rate, atkRate, flatBonus, skillName, skillLevel, targetEffect
	}
	return false, 0, 0, 0, "", 0, 0
}

func isGroupFollowUpSkill(logic *config.SkillLogic) bool {
	if logic == nil {
		return false
	}
	switch logic.TargetMode {
	case config.SkillTargetMulti, config.SkillTargetAll, config.SkillTargetRandom:
		return true
	}
	return false
}

// sampleFollowUpIndices 在 1~min(hitCount, eligibleCount) 范围内随机抽取不重复的追击目标索引
func sampleFollowUpIndices(hitCount, eligibleCount int) []int {
	if hitCount <= 0 || eligibleCount <= 0 {
		return nil
	}
	maxPick := hitCount
	if eligibleCount < maxPick {
		maxPick = eligibleCount
	}
	pickCount := 1
	if maxPick > 1 {
		r := int(battleRandFloat() * float64(maxPick))
		if r < 0 {
			r = 0
		} else if r >= maxPick {
			r = maxPick - 1
		}
		pickCount = r + 1
	}
	indices := make([]int, eligibleCount)
	for i := range indices {
		indices[i] = i
	}
	if pickCount < eligibleCount {
		for i := 0; i < pickCount; i++ {
			j := i + int(battleRandFloat()*float64(eligibleCount-i))
			if j < i {
				j = i
			} else if j >= eligibleCount {
				j = eligibleCount - 1
			}
			indices[i], indices[j] = indices[j], indices[i]
		}
	}
	return indices[:pickCount]
}

func resolveMagicDamageHealParams(effects []config.BuffEffectStat, lvl int32, name string, customVisual int32) (rate float64, healAmount int32, skillName string, targetEffect int32) {
	if lvl < 1 {
		lvl = 1
	}
	hasRate, hasHeal := false, false
	for _, eff := range effects {
		switch eff.EffectKey {
		case "法伤回血率":
			rate = eff.Calc(lvl)
			hasRate = true
		case "法伤回血":
			healAmount = int32(math.Round(eff.Calc(lvl)))
			hasHeal = true
		}
	}
	if !hasRate {
		rate = 0.30
	}
	if rate < 0 {
		rate = 0
	} else if rate > 1 {
		rate = 1
	}
	if !hasHeal {
		healAmount = 100 * lvl
	}
	if name == "" {
		name = "倒转乾坤"
	}
	targetEffect = customVisual
	if targetEffect <= 0 {
		targetEffect = config.VisualTaiji
	}
	return rate, healAmount, name, targetEffect
}

// resolveEffectiveMagicDamageHealSpec 优先读取身上的受法伤回血状态，未挂时查找已学被动技能（如倒转乾坤）
func resolveEffectiveMagicDamageHealSpec(p *player.Player, skills map[int32]*player.LearnedSkill, buffs []ActiveBuff) (ok bool, rate float64, healAmount int32, skillName string, targetEffect int32) {
	for _, bf := range buffs {
		if bf.BuffType != config.BuffTypeMagicDamageHeal {
			continue
		}
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		name := "倒转乾坤"
		var customVis int32
		if bf.SkillID > 0 {
			if logic := config.GetSkillLogicByID(bf.SkillID); logic != nil {
				name = logic.Name
				customVis = logic.Visuals.TargetEffect
			}
		} else if logic := config.GetSkillLogic(name); logic != nil {
			customVis = logic.Visuals.TargetEffect
		}
		rate, healAmount, skillName, targetEffect = resolveMagicDamageHealParams(bf.Effects, bf.SkillLevel, name, customVis)
		if rate > 0 && healAmount > 0 {
			return true, rate, healAmount, skillName, targetEffect
		}
	}
	if skills == nil && p != nil {
		skills = p.Skills.Skills
	}
	for _, sk := range skills {
		if sk == nil || sk.Level <= 0 {
			continue
		}
		logic := config.GetSkillLogic(sk.Name)
		if logic == nil && sk.SkillID > 0 {
			logic = config.GetSkillLogicByID(sk.SkillID)
		}
		if logic == nil || !logic.IsPassive || logic.Buff == nil || logic.Buff.BuffType != config.BuffTypeMagicDamageHeal {
			continue
		}
		name := logic.Name
		if name == "" {
			name = sk.Name
		}
		rate, healAmount, skillName, targetEffect = resolveMagicDamageHealParams(logic.Buff.Effects, int32(sk.Level), name, logic.Visuals.TargetEffect)
		if rate > 0 && healAmount > 0 {
			return true, rate, healAmount, skillName, targetEffect
		}
	}
	return false, 0, 0, "", 0
}

// tryTriggerMagicDamageHeal 判定并结算受到法术伤害时的被动回血，倒地或未回血时不触发
func tryTriggerMagicDamageHeal(p *player.Player, skills map[int32]*player.LearnedSkill, buffs []ActiveBuff, hp *int32, maxHP int32) (actualHeal int32, skillName string, targetEffect int32, triggered bool) {
	if hp == nil || *hp <= 0 {
		return 0, "", 0, false
	}
	ok, rate, healAmount, name, vis := resolveEffectiveMagicDamageHealSpec(p, skills, buffs)
	if !ok || battleRandFloat() >= rate {
		return 0, "", 0, false
	}
	actual := applyBattleHealToHP(hp, effectiveBattleMaxHP(maxHP, buffs), healAmount)
	if actual <= 0 {
		return 0, "", 0, false
	}
	return actual, name, vis, true
}

// calcMultiHitStepDamage 计算多段连击技能（如双龙之箭）单段的命中、暴击、伤害与特效
func calcMultiHitStepDamage(logic *config.SkillLogic, hitIdx int, caster, target config.BattleStats, skillLevel int32) (config.SkillHitResult, int32) {
	rate, baseAmount, levelScaling, targetEffect := logic.MultiHitStepParams(hitIdx)
	spec := config.SkillHitSpec(logic.Formula, skillLevel)
	spec.AttackRate = rate
	spec.BaseAmount = baseAmount
	spec.LevelScaling = levelScaling
	return config.ResolveDamageHit(caster, target, spec), targetEffect
}

func resolveBuffFreezeEffect(logic *config.SkillLogic, skillName string, skillLevel int16, turns int) ActiveBuff {
	ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
	ab.BuffType = config.BuffTypeFreeze
	ab.IsPermanent = false
	ab.RemainingTurns = turns
	ab.DisplayVisual = 47
	ab.DisplayText = "冰冻"
	return ab
}

const (
	shuanglongFatigueBuffName      = "双龙疲惫"
	shuanglongFatigueDisplayText   = "*2弱*3"
	shuanglongFatigueDamagePenalty = -0.20
	shuanglongFatigueDuration      = 3
	shuanglongFatigueDisplayVisual = 20
)

func selfDebuffBattleEffect(targetID int32, buff ActiveBuff) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    buffDisplay(buff),
		Code:       buffCode(buff),
		EffectType: battleEffectStatus,
		Delta:      10,
		Text:       buff.DisplayText,
		Trailing:   0,
	}
}

// shouldEmitBuffTick 判断持续状态回合末扣减后是否下发 Delta=0 同步包
func shouldEmitBuffTick(bf ActiveBuff) bool {
	return bf.RemainingTurns <= 0
}

func hasNegativeBuffEffect(bf ActiveBuff) bool {
	if bf.Rate < 0 || bf.Value < 0 {
		return true
	}
	for _, eff := range bf.Effects {
		if eff.Calc(bf.SkillLevel) < 0 {
			return true
		}
	}
	return false
}

// isNegativeBuff 判断状态是否为可被净化驱散的负面状态
func isNegativeBuff(bf ActiveBuff) bool {
	if bf.IsPermanent || bf.IsToggleBuff {
		return false
	}
	switch bf.BuffType {
	case config.BuffTypeDotDamage,
		config.BuffTypeFreeze,
		config.BuffTypeSleep,
		config.BuffTypeCharm,
		config.BuffTypeMaxHPWeaken:
		return true
	case config.BuffTypeDefenseBonus:
		if bf.Rate >= 0 {
			for _, eff := range bf.Effects {
				if eff.EffectKey == "减伤" && eff.Calc(bf.SkillLevel) < 0 {
					return true
				}
			}
			return false
		}
		return true
	case config.BuffTypeDefenseMod:
		if hasNegativeBuffEffect(bf) {
			return true
		}
	case config.BuffTypeSpeedMod:
		if isSpeedDebuff(bf) {
			return true
		}
	}
	if bf.Name == shuanglongFatigueBuffName || hasNegativeBuffEffect(bf) {
		return true
	}
	return false
}

type negBuffCategory int

const (
	negBuffCategorySpell  negBuffCategory = 1
	negBuffCategoryCurse  negBuffCategory = 2
	negBuffCategoryPoison negBuffCategory = 3
)

func classifyNegativeBuff(bf ActiveBuff) negBuffCategory {
	switch bf.BuffType {
	case config.BuffTypeDotDamage:
		return negBuffCategoryPoison
	case config.BuffTypeFreeze, config.BuffTypeSleep, config.BuffTypeCharm:
		return negBuffCategoryCurse
	default:
		return negBuffCategorySpell
	}
}

func resolveSkillDispelMode(logic *config.SkillLogic) config.SkillDispelMode {
	if logic == nil {
		return config.DispelModeNone
	}
	if logic.DispelMode != config.DispelModeNone {
		return logic.DispelMode
	}
	if logic.IsDispel {
		return config.DispelModeAll
	}
	return config.DispelModeNone
}

// dispelBuffsFromTarget 按指定净化模式清除目标身上的可驱散负面状态，绝不清除不可清除状态
func dispelBuffsFromTarget(targetID int32, hp *int32, maxHP int32, buffs *[]ActiveBuff, mode config.SkillDispelMode) []BattleEffect {
	if buffs == nil || len(*buffs) == 0 || mode == config.DispelModeNone {
		return nil
	}
	var weakRestore int32
	var removed []ActiveBuff
	var removedSpell, removedCurse, removedPoison bool
	kept := make([]ActiveBuff, 0, len(*buffs))
	for _, bf := range *buffs {
		if bf.Undispellable || !isNegativeBuff(bf) {
			kept = append(kept, bf)
			continue
		}
		shouldRemove := false
		switch mode {
		case config.DispelModeAll:
			shouldRemove = true
		case config.DispelModeSealOnly:
			shouldRemove = classifyNegativeBuff(bf) == negBuffCategoryCurse
		case config.DispelModeCategorizedOneEach:
			switch classifyNegativeBuff(bf) {
			case negBuffCategorySpell:
				if !removedSpell {
					removedSpell = true
					shouldRemove = true
				}
			case negBuffCategoryCurse:
				if !removedCurse {
					removedCurse = true
					shouldRemove = true
				}
			case negBuffCategoryPoison:
				if !removedPoison {
					removedPoison = true
					shouldRemove = true
				}
			}
		}
		if !shouldRemove {
			kept = append(kept, bf)
			continue
		}
		if bf.BuffType == config.BuffTypeMaxHPWeaken {
			weakRestore += bf.Value
		}
		if bf.RemainingTurns > 0 {
			removed = append(removed, bf)
		}
	}
	*buffs = kept
	effects := clearExpiredVisuals(targetID, removed, kept)
	if weakRestore > 0 && hp != nil && *hp > 0 {
		if actual := applyBattleHealToHP(hp, effectiveBattleMaxHP(maxHP, kept), weakRestore); actual > 0 {
			effects = append(effects, healingBattleEffect(targetID, actual))
		}
	}
	return effects
}

// dispelNegativeBuffsFromTarget 清除目标身上的所有可驱散负面状态，天霜虚弱被净化时同时恢复气血上限对应的生命值
func dispelNegativeBuffsFromTarget(targetID int32, hp *int32, maxHP int32, buffs *[]ActiveBuff) []BattleEffect {
	return dispelBuffsFromTarget(targetID, hp, maxHP, buffs, config.DispelModeAll)
}

// dispelTargetBattleEffect 构造净化目标光效触发项，使用 SP 零变动配合 Trailing=1 通知客户端播放技能特效
func dispelTargetBattleEffect(targetID int32) BattleEffect {
	return BattleEffect{
		EntityID:   targetID,
		Display:    0,
		Code:       battleNormalEffectCode,
		EffectType: battleEffectCurrentSP,
		Delta:      0,
		Text:       "",
		Trailing:   1,
	}
}

// applyAllyTimedBuffToTarget 对友方目标施加限时增益状态，以单字绿色箭头显示且 Trailing=1 触发客户端技能光效
func applyAllyTimedBuffToTarget(targetID int32, targetBuffs *[]ActiveBuff, logic *config.SkillLogic, skillName string, skillLevel int16) BattleEffect {
	ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
	ab.SkipNextTick = true
	return applyTimedBuffWithVisual(targetID, targetBuffs, ab, ab.DisplayText)
}

// applyShuanglongFatigueIfNeeded 双龙之箭打完两段后附加或刷新三回合不可叠加减益
func applyShuanglongFatigueIfNeeded(buffs *[]ActiveBuff, casterID int32, logic *config.SkillLogic, skillLevel int32) (BattleEffect, bool) {
	if buffs == nil || logic == nil || logic.Name != "双龙之箭" {
		return BattleEffect{}, false
	}
	if skillLevel < 1 {
		skillLevel = 1
	}
	for i := range *buffs {
		if (*buffs)[i].Name == shuanglongFatigueBuffName && ((*buffs)[i].RemainingTurns > 0 || (*buffs)[i].IsPermanent) {
			(*buffs)[i].RemainingTurns = shuanglongFatigueDuration
			(*buffs)[i].SkipNextTick = true
			(*buffs)[i].SkillLevel = skillLevel
			return BattleEffect{}, false
		}
	}
	ab := ActiveBuff{
		SkillID:        logic.ClientID,
		Name:           shuanglongFatigueBuffName,
		BuffType:       config.BuffTypeDamageBonus,
		TargetSkills:   []string{"双龙之箭"},
		Rate:           shuanglongFatigueDamagePenalty,
		RemainingTurns: shuanglongFatigueDuration,
		SkipNextTick:   true,
		DisplayText:    shuanglongFatigueDisplayText,
		DisplayVisual:  shuanglongFatigueDisplayVisual,
		SkillLevel:     skillLevel,
	}
	*buffs = append(*buffs, ab)
	return selfDebuffBattleEffect(casterID, ab), true
}

// applyRestAfterCastIfNeeded 为施放后需要休息的技能附加不可驱散的休息状态
func applyRestAfterCastIfNeeded(buffs *[]ActiveBuff, casterID int32, logic *config.SkillLogic, skillLevel int32) (BattleEffect, bool) {
	if buffs == nil || logic == nil || logic.RestAfterCastTurns <= 0 {
		return BattleEffect{}, false
	}
	if skillLevel < 1 {
		skillLevel = 1
	}
	for i := range *buffs {
		if (*buffs)[i].BuffType == config.BuffTypeRest && (*buffs)[i].RemainingTurns > 0 {
			(*buffs)[i].RemainingTurns = logic.RestAfterCastTurns
			(*buffs)[i].SkipNextTick = true
			(*buffs)[i].SkillLevel = skillLevel
			return BattleEffect{}, false
		}
	}
	ab := ActiveBuff{
		SkillID:        logic.ClientID,
		Name:           "休息",
		BuffType:       config.BuffTypeRest,
		RemainingTurns: logic.RestAfterCastTurns,
		SkipNextTick:   true,
		Undispellable:  true,
		DisplayText:    "休息",
		DisplayVisual:  20,
		SkillLevel:     skillLevel,
	}
	*buffs = append(*buffs, ab)
	// Delta=11 让客户端同时上浮“休息”并在角色头顶常驻显示，直至过期或阵亡下发 Delta=0 且 Text="休息" 时清除
	eff := selfDebuffBattleEffect(casterID, ab)
	eff.Delta = 11
	return eff, true
}

const (
	tianshuangWeakBuffName      = "天霜虚弱"
	tianshuangWeakDisplayText   = "*2弱*3"
	tianshuangWeakMaxHPRate     = 0.10
	tianshuangWeakDuration      = 3
	tianshuangWeakDisplayVisual = 20
)

func isTianshuangSkill(logic *config.SkillLogic) bool {
	return logic != nil && logic.Name == "天霜落"
}

func hasActiveTianshuangWeakBySource(buffs []ActiveBuff, sourceUnitID int32) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeMaxHPWeaken && bf.SourceUnitID == sourceUnitID && (bf.RemainingTurns > 0 || bf.IsPermanent) {
			return true
		}
	}
	return false
}

func hasAnyActiveTianshuangWeak(buffs []ActiveBuff) bool {
	for _, bf := range buffs {
		if bf.BuffType == config.BuffTypeMaxHPWeaken && (bf.RemainingTurns > 0 || bf.IsPermanent) {
			return true
		}
	}
	return false
}

// applyTianshuangPostHitDamageAndWeak 在常规法术伤害结算后执行天霜落10%最大生命真实伤害（不致死，最低保留1点生命）并按施法者独立叠加3回合虚弱
func applyTianshuangPostHitDamageAndWeak(
	logic *config.SkillLogic,
	sourceUnitID, targetID int32,
	targetHP *int32,
	targetMaxHP int32,
	targetBuffs *[]ActiveBuff,
	skillLevel int32,
	dmgEffects *[]BattleEffect,
) {
	if !isTianshuangSkill(logic) || targetHP == nil || *targetHP <= 0 || targetMaxHP <= 0 || targetBuffs == nil {
		return
	}
	if skillLevel < 1 {
		skillLevel = 1
	}
	for i := range *targetBuffs {
		if (*targetBuffs)[i].BuffType == config.BuffTypeMaxHPWeaken &&
			(*targetBuffs)[i].SourceUnitID == sourceUnitID &&
			((*targetBuffs)[i].RemainingTurns > 0 || (*targetBuffs)[i].IsPermanent) {
			(*targetBuffs)[i].RemainingTurns = tianshuangWeakDuration
			(*targetBuffs)[i].SkipNextTick = true
			(*targetBuffs)[i].SkillLevel = skillLevel
			return
		}
	}

	rawSap := int32(math.Round(float64(targetMaxHP) * tianshuangWeakMaxHPRate))
	if rawSap < 1 {
		rawSap = 1
	}
	actualSap := rawSap
	if actualSap >= *targetHP {
		actualSap = *targetHP - 1
	}
	if actualSap < 0 {
		actualSap = 0
	}
	*targetHP -= actualSap

	if actualSap > 0 && dmgEffects != nil {
		merged := false
		for i := len(*dmgEffects) - 1; i >= 0; i-- {
			eff := &(*dmgEffects)[i]
			if eff.EntityID == targetID && eff.EffectType == battleEffectCurrentHP && eff.Delta < 0 && eff.Code != battleLethalEffectCode {
				eff.Delta -= actualSap
				eff.Text = fmt.Sprintf("-%d", -eff.Delta)
				merged = true
				break
			}
		}
		if !merged {
			*dmgEffects = append(*dmgEffects, damageBattleEffect(targetID, actualSap, battleNormalEffectCode))
		}
	}

	hadAnyWeak := hasAnyActiveTianshuangWeak(*targetBuffs)
	ab := ActiveBuff{
		SkillID:        logic.ClientID,
		SourceUnitID:   sourceUnitID,
		Name:           tianshuangWeakBuffName,
		BuffType:       config.BuffTypeMaxHPWeaken,
		Rate:           -tianshuangWeakMaxHPRate,
		Value:          actualSap,
		RemainingTurns: tianshuangWeakDuration,
		SkipNextTick:   true,
		DisplayText:    tianshuangWeakDisplayText,
		DisplayVisual:  tianshuangWeakDisplayVisual,
		SkillLevel:     skillLevel,
	}
	*targetBuffs = append(*targetBuffs, ab)
	if !hadAnyWeak && dmgEffects != nil {
		*dmgEffects = append(*dmgEffects, selfDebuffBattleEffect(targetID, ab))
	}
}

const xuanjingDispelPositiveRate = 0.30

func isXuanjingSkill(logic *config.SkillLogic) bool {
	return logic != nil && logic.Name == "玄晶斩"
}

func isDispellablePositiveBuff(bf ActiveBuff) bool {
	if bf.RemainingTurns <= 0 && !bf.IsPermanent {
		return false
	}
	if bf.Undispellable {
		return false
	}
	if isNegativeBuff(bf) {
		return false
	}
	if bf.BuffType == config.BuffTypeMagicDamageHeal || bf.BuffType == config.BuffTypeAttackFollowUp || bf.BuffType == config.BuffTypeRest {
		return false
	}
	return true
}

// tryDispelRandomPositiveBuffOnHit 在玄晶斩命中且目标存活时按 30% 几率随机驱散一个正面增益状态
func tryDispelRandomPositiveBuffOnHit(logic *config.SkillLogic, targetID, targetHP int32, targetBuffs *[]ActiveBuff) (BattleEffect, bool) {
	if !isXuanjingSkill(logic) || targetHP <= 0 || targetBuffs == nil || len(*targetBuffs) == 0 {
		return BattleEffect{}, false
	}
	candidates := make([]int, 0, len(*targetBuffs))
	for i := range *targetBuffs {
		if isDispellablePositiveBuff((*targetBuffs)[i]) {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return BattleEffect{}, false
	}
	if battleRandFloat() >= xuanjingDispelPositiveRate {
		return BattleEffect{}, false
	}
	pick := int(battleRandFloat() * float64(len(candidates)))
	if pick < 0 {
		pick = 0
	} else if pick >= len(candidates) {
		pick = len(candidates) - 1
	}
	idx := candidates[pick]
	removed := (*targetBuffs)[idx]
	*targetBuffs = append((*targetBuffs)[:idx], (*targetBuffs)[idx+1:]...)
	if hasActiveBuffVisualKey(*targetBuffs, activeBuffVisualKey(removed)) {
		return BattleEffect{}, false
	}
	return buffTickBattleEffect(targetID, removed), true
}

// effectiveBattleMaxHP 返回叠加生命上限增益并扣除虚弱削减后的当前有效最大生命值
func effectiveBattleMaxHP(baseMaxHP int32, buffs []ActiveBuff) int32 {
	if baseMaxHP <= 0 {
		return 0
	}
	effMax := baseMaxHP
	var pctBonus float64
	for _, bf := range buffs {
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		for _, eff := range bf.Effects {
			if eff.EffectKey != "生命上限" {
				continue
			}
			v := eff.Calc(bf.SkillLevel)
			if eff.IsPercent {
				pctBonus += v
			} else {
				effMax += int32(math.Round(v))
			}
		}
	}
	if pctBonus != 0 {
		effMax += int32(math.Round(float64(baseMaxHP) * pctBonus))
	}
	for _, bf := range buffs {
		if bf.BuffType != config.BuffTypeMaxHPWeaken || (bf.RemainingTurns <= 0 && !bf.IsPermanent) {
			continue
		}
		if bf.Rate < 0 {
			cut := int32(math.Round(float64(baseMaxHP) * (-bf.Rate)))
			if cut < 1 {
				cut = 1
			}
			effMax -= cut
		} else if bf.Value > 0 {
			effMax -= bf.Value
		}
	}
	if effMax < 1 {
		return 1
	}
	return effMax
}

func isSpeedDebuff(buff ActiveBuff) bool {
	for _, eff := range buff.Effects {
		if eff.EffectKey == "速度" && eff.Calc(buff.SkillLevel) < 0 {
			return true
		}
	}
	return buff.Value < 0 || buff.Rate < 0
}

// effectiveBattleSpeed 计算叠加所有生效中速度增益与减益后的单位行动速度
func effectiveBattleSpeed(baseSpeed int32, buffs []ActiveBuff) int32 {
	spd := baseSpeed
	for _, bf := range buffs {
		if bf.RemainingTurns <= 0 && !bf.IsPermanent {
			continue
		}
		matchedEffect := false
		for _, eff := range bf.Effects {
			if eff.EffectKey != "速度" {
				continue
			}
			matchedEffect = true
			v := eff.Calc(bf.SkillLevel)
			if eff.IsPercent {
				spd += int32(math.Round(float64(baseSpeed) * v))
			} else {
				spd += int32(math.Round(v))
			}
		}
		if !matchedEffect && bf.BuffType == config.BuffTypeSpeedMod {
			if bf.Value != 0 {
				spd += bf.Value
			} else if bf.Rate != 0 {
				spd += int32(math.Round(float64(baseSpeed) * bf.Rate))
			}
		}
	}
	if spd < 1 {
		return 1
	}
	return spd
}

// applySpeedDebuffToTarget 对目标施加或刷新速度减益，新施加时下发单层状态提示
func applySpeedDebuffToTarget(targetID int32, targetBuffs *[]ActiveBuff, logic *config.SkillLogic, skillName string, skillLevel int16) (BattleEffect, bool) {
	if targetBuffs == nil || logic == nil || logic.Buff == nil {
		return BattleEffect{}, false
	}
	ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
	ab.SkipNextTick = true
	for i := range *targetBuffs {
		if (*targetBuffs)[i].Name == ab.Name && ((*targetBuffs)[i].RemainingTurns > 0 || (*targetBuffs)[i].IsPermanent) {
			(*targetBuffs)[i].RemainingTurns = ab.RemainingTurns
			(*targetBuffs)[i].SkipNextTick = true
			(*targetBuffs)[i].SkillLevel = ab.SkillLevel
			(*targetBuffs)[i].Effects = ab.Effects
			(*targetBuffs)[i].Rate = ab.Rate
			(*targetBuffs)[i].Value = ab.Value
			return BattleEffect{}, false
		}
	}
	*targetBuffs = append(*targetBuffs, ab)
	return selfDebuffBattleEffect(targetID, ab), true
}

// applyDefenseDebuffToTarget 对目标施加或刷新防御减益，新施加时下发单层状态提示
func applyDefenseDebuffToTarget(targetID int32, targetBuffs *[]ActiveBuff, logic *config.SkillLogic, skillName string, skillLevel int16) (BattleEffect, bool) {
	if targetBuffs == nil || logic == nil || logic.Buff == nil {
		return BattleEffect{}, false
	}
	ab := buildActiveBuffFromSkill(logic, skillName, skillLevel)
	ab.SkipNextTick = true
	for i := range *targetBuffs {
		if (*targetBuffs)[i].Name == ab.Name && ((*targetBuffs)[i].RemainingTurns > 0 || (*targetBuffs)[i].IsPermanent) {
			(*targetBuffs)[i].RemainingTurns = ab.RemainingTurns
			(*targetBuffs)[i].SkipNextTick = true
			(*targetBuffs)[i].SkillLevel = ab.SkillLevel
			(*targetBuffs)[i].Effects = ab.Effects
			(*targetBuffs)[i].Rate = ab.Rate
			(*targetBuffs)[i].Value = ab.Value
			return BattleEffect{}, false
		}
	}
	*targetBuffs = append(*targetBuffs, ab)
	return selfDebuffBattleEffect(targetID, ab), true
}

var (
	battleTimerCfgMu            sync.RWMutex
	battleAckTimeout            = 15 * time.Second
	battleAckPerActionAllowance = 2 * time.Second
	battleAckMaxTimeout         = 45 * time.Second
	autoBattleTurnDelay          = 500 * time.Millisecond
	clientAutoRestoreDelay       = 2500 * time.Millisecond
	clientAutoRestoreDelayCustom = false
	battleManualTurnTimeout      = 33 * time.Second
)

func getBattleAckTimeout() time.Duration {
	battleTimerCfgMu.RLock()
	d := battleAckTimeout
	battleTimerCfgMu.RUnlock()
	if d <= 0 {
		return 15 * time.Second
	}
	return d
}

// getBattleAckTimeoutForActions 按本回合动作数量放宽客户端动画确认超时，避免多目标集火连播时提前重开回合
func getBattleAckTimeoutForActions(actionCount int) time.Duration {
	base := getBattleAckTimeout()
	if base < time.Second || actionCount <= 0 {
		return base
	}
	total := base + time.Duration(actionCount)*battleAckPerActionAllowance
	if total > battleAckMaxTimeout {
		return battleAckMaxTimeout
	}
	return total
}

func getAutoBattleTurnDelay() time.Duration {
	battleTimerCfgMu.RLock()
	d := autoBattleTurnDelay
	battleTimerCfgMu.RUnlock()
	if d <= 0 {
		return 500 * time.Millisecond
	}
	return d
}

// getClientAutoRestoreDelay 返回死亡后等待客户端倒计时自动恢复并上报 1041 的兜底延时
func getClientAutoRestoreDelay() time.Duration {
	battleTimerCfgMu.RLock()
	custom := clientAutoRestoreDelayCustom
	d := clientAutoRestoreDelay
	autoDelay := autoBattleTurnDelay
	battleTimerCfgMu.RUnlock()
	if custom && d > 0 {
		return d
	}
	if autoDelay > 0 && autoDelay < 100*time.Millisecond {
		return autoDelay
	}
	if d <= 0 {
		return 2500 * time.Millisecond
	}
	return d
}

func getBattleManualTurnTimeout() time.Duration {
	battleTimerCfgMu.RLock()
	d := battleManualTurnTimeout
	battleTimerCfgMu.RUnlock()
	if d <= 0 {
		return 33 * time.Second
	}
	return d
}

// SetBattleAckTimeoutForTest 调整动画播放确认超时时限并返回恢复函数（测试用）
func SetBattleAckTimeoutForTest(d time.Duration) func() {
	battleTimerCfgMu.Lock()
	prev := battleAckTimeout
	if d > 0 {
		battleAckTimeout = d
	}
	battleTimerCfgMu.Unlock()
	return func() {
		battleTimerCfgMu.Lock()
		battleAckTimeout = prev
		battleTimerCfgMu.Unlock()
	}
}

// SetBattleManualTurnTimeoutForTest 调整手动回合超时自动攻击时限并返回恢复函数（测试用）
func SetBattleManualTurnTimeoutForTest(d time.Duration) func() {
	battleTimerCfgMu.Lock()
	prev := battleManualTurnTimeout
	if d > 0 {
		battleManualTurnTimeout = d
	}
	battleTimerCfgMu.Unlock()
	return func() {
		battleTimerCfgMu.Lock()
		battleManualTurnTimeout = prev
		battleTimerCfgMu.Unlock()
	}
}

// SetAutoBattleTurnDelayForTest 调整自动战斗回合延迟并返回恢复函数（测试用）
func SetAutoBattleTurnDelayForTest(d time.Duration) func() {
	battleTimerCfgMu.Lock()
	prev := autoBattleTurnDelay
	if d > 0 {
		autoBattleTurnDelay = d
	}
	battleTimerCfgMu.Unlock()
	return func() {
		battleTimerCfgMu.Lock()
		autoBattleTurnDelay = prev
		battleTimerCfgMu.Unlock()
	}
}

// SetClientAutoRestoreDelayForTest 调整死亡后等待客户端恢复自动战斗的兜底延迟并返回恢复函数（测试用）
func SetClientAutoRestoreDelayForTest(d time.Duration) func() {
	battleTimerCfgMu.Lock()
	prev := clientAutoRestoreDelay
	prevCustom := clientAutoRestoreDelayCustom
	if d > 0 {
		clientAutoRestoreDelay = d
		clientAutoRestoreDelayCustom = true
	}
	battleTimerCfgMu.Unlock()
	return func() {
		battleTimerCfgMu.Lock()
		clientAutoRestoreDelay = prev
		clientAutoRestoreDelayCustom = prevCustom
		battleTimerCfgMu.Unlock()
	}
}

// battleAckController 统一管理单人、组队与切磋的动画播放确认超时定时器
type battleAckController struct {
	timer *time.Timer
}

func (c *battleAckController) stopLocked() {
	if c != nil && c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
}

func (c *battleAckController) scheduleLocked(canSchedule bool, onTimeout func()) {
	c.scheduleAfterLocked(canSchedule, getBattleAckTimeout(), onTimeout)
}

func (c *battleAckController) scheduleForActionsLocked(canSchedule bool, actionCount int, onTimeout func()) {
	c.scheduleAfterLocked(canSchedule, getBattleAckTimeoutForActions(actionCount), onTimeout)
}

func (c *battleAckController) scheduleAfterLocked(canSchedule bool, delay time.Duration, onTimeout func()) {
	if c == nil || !canSchedule || delay <= 0 || onTimeout == nil {
		return
	}
	c.stopLocked()
	c.timer = time.AfterFunc(delay, onTimeout)
}

// battleFighterSnapshot 统一参战角色的初始外观与基础属性快照
type battleFighterSnapshot struct {
	name        string
	sectID      int16
	avatarID    int16
	level       int16
	modelID     int32
	maxHP       int32
	maxMP       int32
	maxSP       int16
	position    int16
	speed       int16
	curseResist int16
	baseStats   battleCombatantStats
	pet         *battlePetCombatant
}

func captureBattleFighterSnapshot(p *player.Player, camp, slot int16, isSpar bool) battleFighterSnapshot {
	p.RecalculateStats()
	modelID := p.SpriteID
	if modelID <= 0 {
		modelID = trialPlayerModelID
	}
	weaponClass, _, _ := player.ResolvePlayerWeaponAppearance(p)
	modelID = player.ResolveBattleSpriteID(modelID, weaponClass, p.SectCode)

	name := p.Name
	if name == "" {
		name = "玩家"
	}
	speed := p.TotalStats.Speed
	if !isSpar && speed <= 0 {
		speed = 100
	}
	playerPos, _ := resolvePlayerAndPetBattlePositions(p, slot)
	return battleFighterSnapshot{
		name:        name,
		sectID:      p.SectID,
		avatarID:    player.ResolvePlayerAvatarID(p.SpriteID, p.RaceCode, p.Gender),
		level:       int16(p.Level),
		modelID:     modelID,
		maxHP:       p.TotalStats.MaxHP,
		maxMP:       p.TotalStats.MaxMP,
		maxSP:       resolvePlayerMaxSP(p),
		position:    playerPos,
		speed:       speed,
		curseResist: p.TotalStats.CurseResist,
		baseStats:   capturePlayerCombatantStats(p, p.CharID),
		pet:         newBattlePetCombatantFromPlayer(p, camp, slot, isSpar),
	}
}

// battleGuardCandidate 描述可参与护卫拦截的角色及其出战宠物
type battleGuardCandidate struct {
	unitID        int32
	hp            *int32
	guardTargetID *int32
	buffs         []ActiveBuff
	pet           *battlePetCombatant
	ref           any
}

// findActiveBattleGuard 在候选列表内查找当前生效且未受冰冻/魅惑影响的护卫单位
func findActiveBattleGuard(
	candidates []battleGuardCandidate,
	targetID int32,
	hitIdx int,
	breakGuardAfterFirst bool,
	isGroupAttack bool,
	hitTargets map[int32]bool,
) (guardUnitID int32, guardHP *int32, guardOwnerRef any, found bool) {
	if targetID <= 0 || (hitIdx > 0 && breakGuardAfterFirst) {
		return 0, nil, nil, false
	}
	for _, c := range candidates {
		if c.hp != nil && *c.hp > 0 && c.guardTargetID != nil && *c.guardTargetID == targetID &&
			c.unitID != targetID && !isIncapacitatedBuffs(c.buffs) &&
			canGuardApplyToHit(isGroupAttack, hitTargets, c.unitID) {
			if breakGuardAfterFirst && hitIdx == 0 {
				*c.guardTargetID = 0
			}
			return c.unitID, c.hp, c.ref, true
		}
		if c.pet != nil && c.pet.HP > 0 && c.pet.guardTargetID == targetID &&
			c.pet.ID != targetID && !isIncapacitatedBuffs(c.pet.Buffs) && !isCharmedActionActive(c.pet.Buffs) &&
			canGuardApplyToHit(isGroupAttack, hitTargets, c.pet.ID) {
			if breakGuardAfterFirst && hitIdx == 0 {
				c.pet.guardTargetID = 0
			}
			return c.pet.ID, &c.pet.HP, nil, true
		}
	}
	return 0, nil, nil, false
}

// appendSpectateFighterSnapshot 追加观战入场所需的参战角色与出战宠物初始化封包及即时状态
func appendSpectateFighterSnapshot(
	unitPackets *[]*protocol.Packet,
	immEffects *[]BattleEffect,
	unitID, modelID int32,
	level, avatarID, camp int16,
	hp, maxHP, mp, maxMP int32,
	name string,
	sp int16,
	position int16,
	player *player.Player,
	buffs []ActiveBuff,
	pet *battlePetCombatant,
) {
	appendBattlePlayerPackets(
		unitPackets,
		unitID, modelID, level, avatarID, camp,
		hp, maxHP, mp, maxMP,
		name, sp, position, player,
	)
	*immEffects = append(*immEffects, collectSpectateUnitImmediateEffects(unitID, hp, buffs)...)
	if pet != nil {
		*unitPackets = append(*unitPackets, newBattlePetCombatantPacket(pet))
		*immEffects = append(*immEffects, collectSpectateUnitImmediateEffects(pet.ID, pet.HP, pet.Buffs)...)
	}
}

const (
	battleInteractSubPK       int8 = 2
	battleInteractSubSpectate int8 = 3
	battleInteractSubPKAccept int8 = 6
)

// spectateSession 单个观战者的会话状态与有序发包通道
type spectateSession struct {
	env           *Env
	mu            sync.Mutex
	viewer        Session
	viewerCharID  int32
	campID        int16
	targetID      int32
	solo          *BattleSession
	team          *TeamBattle
	spar          *SparBattle
	entered       bool
	closed        bool
	pending       []*protocol.Packet
	pendingFinish bool
	finishNotice  string
}

// enterWithSnapshot 向观战者下发入场快照，并按顺序补发入场期间缓存的实时回合封包
func (sp *spectateSession) enterWithSnapshot(
	unitPackets []*protocol.Packet,
	immEffects []BattleEffect,
	round int32,
	awaitingAck bool,
) (entered bool, finishedDuringEntry bool) {
	sp.mu.Lock()
	defer sp.mu.Unlock()

	if sp.closed || sp.viewer == nil || sp.viewer.IsClosed() {
		sp.closed = true
		sp.pending = nil
		return false, false
	}

	camp := sp.campID
	if camp <= 0 {
		camp = 1
	}

	// 客户端先通过 1040/5 打开观战窗体并记录视角阵营，再接收 1048 时会按该阵营自动翻转敌方人物阵位
	_ = sp.viewer.SendPacket(newBattleResetPacket(sp.viewerCharID))
	_ = sp.viewer.SendPacket(newBattleSpectateEnterPacket(sp.viewerCharID, camp))
	for _, pkt := range unitPackets {
		_ = sp.viewer.SendPacket(pkt)
	}
	if len(immEffects) > 0 {
		_ = sp.viewer.SendPacket(newBattleImmediateEffectsPacket(immEffects...))
	}
	if !awaitingAck && round > 0 {
		_ = sp.viewer.SendPacket(newBattleEnterTurnPacket(sp.viewerCharID, round))
	}
	for _, pkt := range sp.pending {
		_ = sp.viewer.SendPacket(pkt)
	}
	sp.pending = nil
	sp.entered = true

	if sp.pendingFinish {
		sp.closed = true
		_ = sp.viewer.SendPacket(newBattleFinishPacket(sp.viewerCharID))
		if sp.finishNotice != "" {
			_ = sp.viewer.SendPacket(newSystemNoticePacket(sp.finishNotice))
		}
		return false, true
	}
	return true, false
}

// deliver 按顺序向观战者投递实时战斗封包，若仍在入场阶段则暂存待发
func (sp *spectateSession) deliver(pkt *protocol.Packet) {
	if sp == nil || pkt == nil {
		return
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()

	if sp.closed || sp.viewer == nil || sp.viewer.IsClosed() {
		return
	}
	if !sp.entered {
		sp.pending = append(sp.pending, pkt)
		return
	}
	_ = sp.viewer.SendPacket(pkt)
}

// finish 在被观战的战斗结束时关闭观战并通知客户端返回地图
func (sp *spectateSession) finish(notice string) {
	if sp == nil {
		return
	}
	sp.mu.Lock()
	if sp.closed {
		sp.mu.Unlock()
		return
	}
	if !sp.entered {
		sp.pendingFinish = true
		sp.finishNotice = notice
		sp.mu.Unlock()
		return
	}
	sp.closed = true
	viewer := sp.viewer
	viewerCharID := sp.viewerCharID
	if viewer != nil && !viewer.IsClosed() {
		_ = viewer.SendPacket(newBattleFinishPacket(viewerCharID))
		if notice != "" {
			_ = viewer.SendPacket(newSystemNoticePacket(notice))
		}
	}
	sp.mu.Unlock()

	if viewer != nil {
		cleared := false
		viewer.SessionLock()
		if viewer.BattleState().Spectating == sp {
			viewer.BattleState().Spectating = nil
			viewer.SetSuppressNextBattleMapReload(true)
			cleared = true
		}
		viewer.SessionUnlock()
		if cleared {
			sp.env.broadcastSpectateFlag(viewerCharID, false)
		}
	}
}

// exitByViewer 在观战者主动退出或断线时终止观战转发
func (sp *spectateSession) exitByViewer(sendFinish bool) {
	if sp == nil {
		return
	}
	sp.mu.Lock()
	if sp.closed {
		sp.mu.Unlock()
		return
	}
	sp.closed = true
	sp.pending = nil
	shouldSend := sendFinish && sp.entered && sp.viewer != nil && !sp.viewer.IsClosed()
	viewer := sp.viewer
	viewerCharID := sp.viewerCharID
	if shouldSend {
		_ = viewer.SendPacket(newBattleFinishPacket(viewerCharID))
	}
	sp.mu.Unlock()
}

func finishSpectators(list []*spectateSession, notice string) {
	for _, sp := range list {
		sp.finish(notice)
	}
}

func addBattleSpectator(list *[]*spectateSession, sp *spectateSession) {
	if list == nil || sp == nil {
		return
	}
	for _, existing := range *list {
		if existing == sp {
			return
		}
	}
	*list = append(*list, sp)
}

func removeBattleSpectator(list *[]*spectateSession, sp *spectateSession) {
	if list == nil || sp == nil {
		return
	}
	items := *list
	for i, existing := range items {
		if existing == sp {
			copy(items[i:], items[i+1:])
			items[len(items)-1] = nil
			*list = items[:len(items)-1]
			return
		}
	}
}

func drainBattleSpectators(list *[]*spectateSession) []*spectateSession {
	if list == nil || len(*list) == 0 {
		return nil
	}
	drained := make([]*spectateSession, len(*list))
	copy(drained, *list)
	*list = nil
	return drained
}

func appendSpectatorPacket(out *[]battleOutboundPacket, list []*spectateSession, pkt *protocol.Packet) {
	if pkt == nil || len(list) == 0 {
		return
	}
	for _, sp := range list {
		if sp != nil {
			*out = append(*out, battleOutboundPacket{spec: sp, pkt: pkt})
		}
	}
}

func appendSpectatorEnterTurn(out *[]battleOutboundPacket, list []*spectateSession, round int32) {
	if len(list) == 0 {
		return
	}
	for _, sp := range list {
		if sp != nil {
			*out = append(*out, battleOutboundPacket{
				spec: sp,
				pkt:  newBattleEnterTurnPacket(sp.viewerCharID, round),
			})
		}
	}
}

func collectSpectateUnitImmediateEffects(unitID int32, hp int32, buffs []ActiveBuff) []BattleEffect {
	var out []BattleEffect
	if hp <= 0 {
		out = append(out, BattleEffect{
			EntityID: unitID,
			Code:     battleLethalEffectCode,
		})
	}
	seenVisual := make(map[buffVisualKey]bool, len(buffs))
	for _, bf := range buffs {
		if hp <= 0 && !bf.IsPermanent {
			continue
		}
		if !bf.IsPermanent && bf.RemainingTurns <= 0 {
			continue
		}
		key := activeBuffVisualKey(bf)
		if seenVisual[key] {
			continue
		}
		seenVisual[key] = true
		out = append(out, buffBattleEffect(unitID, bf, bf.DisplayText))
	}
	return out
}

func (b *BattleSession) addSpectator(sp *spectateSession) bool {
	if b == nil || sp == nil {
		return false
	}
	b.specMu.Lock()
	defer b.specMu.Unlock()
	if b.specClosed {
		return false
	}
	addBattleSpectator(&b.spectators, sp)
	return true
}

func (b *BattleSession) removeSpectator(sp *spectateSession) {
	if b == nil || sp == nil {
		return
	}
	b.specMu.Lock()
	defer b.specMu.Unlock()
	removeBattleSpectator(&b.spectators, sp)
}

func (b *BattleSession) deliverToSpectators(pkt *protocol.Packet) {
	if b == nil || pkt == nil {
		return
	}
	b.specMu.Lock()
	if len(b.spectators) == 0 {
		b.specMu.Unlock()
		return
	}
	snapshot := make([]*spectateSession, len(b.spectators))
	copy(snapshot, b.spectators)
	b.specMu.Unlock()

	for _, sp := range snapshot {
		sp.deliver(pkt)
	}
}

func (b *BattleSession) deliverEnterTurnToSpectators(round int32) {
	if b == nil {
		return
	}
	b.specMu.Lock()
	if len(b.spectators) == 0 {
		b.specMu.Unlock()
		return
	}
	snapshot := make([]*spectateSession, len(b.spectators))
	copy(snapshot, b.spectators)
	b.specMu.Unlock()

	for _, sp := range snapshot {
		sp.deliver(newBattleEnterTurnPacket(sp.viewerCharID, round))
	}
}

func (b *BattleSession) drainSpectators() []*spectateSession {
	if b == nil {
		return nil
	}
	b.specMu.Lock()
	defer b.specMu.Unlock()
	b.specClosed = true
	return drainBattleSpectators(&b.spectators)
}

func (tb *TeamBattle) attachSpectator(sp *spectateSession) (unitPackets []*protocol.Packet, immEffects []BattleEffect, round int32, awaitingAck bool, ok bool) {
	if tb == nil || sp == nil {
		return nil, nil, 0, false, false
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()

	if tb.finished {
		return nil, nil, 0, false, false
	}

	sp.campID = 1
	sp.team = tb
	for _, tf := range tb.fighters {
		if tf == nil || tf.fled || tf.disconnected {
			continue
		}
		appendSpectateFighterSnapshot(
			&unitPackets, &immEffects,
			tf.charID, tf.modelID, tf.level, tf.avatarID, 1,
			tf.hp, tf.maxHP, tf.mp, tf.maxMP,
			tf.name, tf.sp, tf.position, tf.player,
			tf.buffs, tf.pet,
		)
	}
	for i, enemy := range tb.enemies {
		unitPackets = append(unitPackets, newBattleEnemyCombatantPacket(enemy, int16(i+1)))
		immEffects = append(immEffects, collectSpectateUnitImmediateEffects(enemy.ID, enemy.HP, enemy.Buffs)...)
	}
	addBattleSpectator(&tb.spectators, sp)
	return unitPackets, immEffects, tb.round, tb.awaitingAck, true
}

func (tb *TeamBattle) detachSpectator(sp *spectateSession) {
	if tb == nil || sp == nil {
		return
	}
	tb.mu.Lock()
	defer tb.mu.Unlock()
	removeBattleSpectator(&tb.spectators, sp)
}

func (sb *SparBattle) attachSpectator(sp *spectateSession, targetID int32) (unitPackets []*protocol.Packet, immEffects []BattleEffect, round int32, awaitingAck bool, ok bool) {
	if sb == nil || sp == nil {
		return nil, nil, 0, false, false
	}
	sb.mu.Lock()
	defer sb.mu.Unlock()

	if sb.finished {
		return nil, nil, 0, false, false
	}

	campID := int16(1)
	if targetFighter := sb.findFighterByUnitIDLocked(targetID); targetFighter != nil && targetFighter.camp > 0 {
		campID = targetFighter.camp
	}

	sp.campID = campID
	sp.spar = sb
	for _, f := range sb.fighters {
		if f == nil || f.fled || f.disconnected {
			continue
		}
		appendSpectateFighterSnapshot(
			&unitPackets, &immEffects,
			f.unitID, f.modelID, f.level, f.avatarID, f.camp,
			f.hp, f.maxHP, f.mp, f.maxMP,
			f.name, f.sp, f.position, f.player,
			f.buffs, f.pet,
		)
	}
	addBattleSpectator(&sb.spectators, sp)
	return unitPackets, immEffects, sb.round, sb.awaitingAck, true
}

func (sb *SparBattle) detachSpectator(sp *spectateSession) {
	if sb == nil || sp == nil {
		return
	}
	sb.mu.Lock()
	defer sb.mu.Unlock()
	removeBattleSpectator(&sb.spectators, sp)
}

// IsSpectating 返回会话是否处于观战状态
func (e *Env) IsSpectating(s Session) bool {
	s.SessionLock()
	defer s.SessionUnlock()
	return s.BattleState().Spectating != nil
}

// handleBattleInteractPacket 处理强杀与观战交互协议（OpCode 1158）
func (e *Env) handleBattleInteractPacket(s Session, pkt *protocol.Packet) {
	if pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	subCmdVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	subCmd := int8(subCmdVal)

	switch subCmd {
	case battleInteractSubSpectate:
		targetID, ok := e.extractBattleInteractTargetID(s, pkt)
		if !ok || targetID <= 0 {
			return
		}
		e.startSpectate(s, targetID)
	case battleInteractSubPK, battleInteractSubPKAccept:
		s.SendSystemNotice("强杀功能暂未开放。")
	}
}

func (e *Env) extractBattleInteractTargetID(s Session, pkt *protocol.Packet) (int32, bool) {
	if pkt == nil || len(pkt.Elements) < 2 {
		return 0, false
	}
	s.SessionLock()
	var selfID int32
	if s.Player() != nil {
		selfID = s.Player().CharID
	}
	s.SessionUnlock()

	if len(pkt.Elements) >= 3 {
		secondVal, ok2 := pkt.GetInteger(2)
		if ok2 && int32(secondVal) > 0 && int32(secondVal) != selfID {
			return int32(secondVal), true
		}
		firstVal, ok1 := pkt.GetInteger(1)
		if ok1 && int32(firstVal) > 0 {
			return int32(firstVal), true
		}
		if ok2 {
			return int32(secondVal), true
		}
		return 0, false
	}
	val, ok := pkt.GetInteger(1)
	if !ok {
		return 0, false
	}
	return int32(val), true
}

func (e *Env) startSpectate(s Session, targetID int32) {
	s.SessionLock()
	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	if s.BattleState().Battle != nil && s.BattleState().Battle.active {
		s.SessionUnlock()
		s.SendSystemNotice("战斗中无法观战。")
		return
	}
	if s.BattleState().Spectating != nil {
		s.SessionUnlock()
		s.SendSystemNotice("你已经在观战中了。")
		return
	}
	selfID := s.Player().CharID
	if targetID <= 0 || targetID == selfID {
		s.SessionUnlock()
		s.SendSystemNotice("无法观战自己。")
		return
	}
	selfMapID := s.Player().MapID
	if mid := s.SceneMapID(); mid > 0 {
		selfMapID = mid
	}

	spec := &spectateSession{
		env:          e,
		viewer:       s,
		viewerCharID: selfID,
		targetID:     targetID,
	}
	s.BattleState().Spectating = spec
	s.SetSuppressNextBattleMapReload(false)
	s.SessionUnlock()

	abort := func(notice string) {
		spec.mu.Lock()
		spec.closed = true
		spec.pending = nil
		spec.mu.Unlock()

		s.SessionLock()
		if s.BattleState().Spectating == spec {
			s.BattleState().Spectating = nil
		}
		s.SessionUnlock()

		if notice != "" {
			s.SendSystemNotice(notice)
		}
	}

	targetSess, found := e.getSceneSession(targetID)
	if !found || targetSess == nil || targetSess == s {
		abort("目标玩家不在当前场景，无法观战。")
		return
	}

	var (
		unitPackets []*protocol.Packet
		immEffects  []BattleEffect
		round       int32
		awaitingAck bool
		targetName  string
		teamBattle  *TeamBattle
		sparBattle  *SparBattle
		attached    bool
	)

	targetSess.SessionLock()
	if targetSess.IsClosed() || !targetSess.IsInWorld() || targetSess.Player() == nil {
		targetSess.SessionUnlock()
		abort("目标玩家已离开场景，无法观战。")
		return
	}
	targetMapID := targetSess.Player().MapID
	if mid := targetSess.SceneMapID(); mid > 0 {
		targetMapID = mid
	}
	if targetMapID != selfMapID {
		targetSess.SessionUnlock()
		abort("目标玩家不在当前场景，无法观战。")
		return
	}
	if targetSess.BattleState().Battle == nil || !targetSess.BattleState().Battle.active {
		targetSess.SessionUnlock()
		abort("目标玩家当前不在战斗中，无法观战。")
		return
	}

	targetName = targetSess.Player().Name
	switch {
	case targetSess.BattleState().Battle.team != nil:
		teamBattle = targetSess.BattleState().Battle.team
		targetSess.SessionUnlock()
		unitPackets, immEffects, round, awaitingAck, attached = teamBattle.attachSpectator(spec)

	case targetSess.BattleState().Battle.spar != nil:
		sparBattle = targetSess.BattleState().Battle.spar
		targetSess.SessionUnlock()
		unitPackets, immEffects, round, awaitingAck, attached = sparBattle.attachSpectator(spec, targetID)

	default:
		solo := targetSess.BattleState().Battle
		p := targetSess.Player()
		spec.campID = 1
		spec.solo = solo
		unitPackets = e.buildSoloBattleCombatantPacketsLocked(targetSess)
		immEffects = append(immEffects, collectSpectateUnitImmediateEffects(solo.playerUnitID, p.HP, solo.playerBuffs)...)
		if solo.pet != nil {
			immEffects = append(immEffects, collectSpectateUnitImmediateEffects(solo.pet.ID, solo.pet.HP, solo.pet.Buffs)...)
		}
		for _, enemy := range solo.enemies {
			immEffects = append(immEffects, collectSpectateUnitImmediateEffects(enemy.ID, enemy.HP, enemy.Buffs)...)
		}
		round = solo.round
		awaitingAck = solo.awaitingAck
		attached = solo.addSpectator(spec)
		targetSess.SessionUnlock()
	}

	if !attached {
		abort("目标战斗已结束，无法观战。")
		return
	}

	entered, finishedDuringEntry := spec.enterWithSnapshot(unitPackets, immEffects, round, awaitingAck)
	if !entered {
		detachSpectateFromBattle(spec)
		s.SessionLock()
		if s.BattleState().Spectating == spec {
			s.BattleState().Spectating = nil
			if finishedDuringEntry {
				s.SetSuppressNextBattleMapReload(true)
			}
		}
		s.SessionUnlock()
		return
	}

	e.broadcastSpectateFlag(selfID, true)
	if targetName != "" {
		s.SendSystemNotice(fmt.Sprintf("你已进入【%s】的观战状态。", targetName))
	}
}

func detachSpectateFromBattle(spec *spectateSession) {
	if spec == nil {
		return
	}
	if spec.solo != nil {
		spec.solo.removeSpectator(spec)
	}
	if spec.team != nil {
		spec.team.detachSpectator(spec)
	}
	if spec.spar != nil {
		spec.spar.detachSpectator(spec)
	}
}

func (e *Env) exitSpectate(s Session, sendFinish bool) {
	s.SessionLock()
	spec := s.BattleState().Spectating
	if spec == nil {
		s.SessionUnlock()
		return
	}
	s.BattleState().Spectating = nil
	if sendFinish {
		s.SetSuppressNextBattleMapReload(true)
	}
	s.SessionUnlock()

	e.broadcastSpectateFlag(spec.viewerCharID, false)
	detachSpectateFromBattle(spec)
	spec.exitByViewer(sendFinish)
}
