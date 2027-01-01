package battle

import (
	"math/rand"
	"sync"

	"tw_wind/config"
	"tw_wind/lib/pet"
	"tw_wind/lib/player"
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
	battleActionClientFlee    int32 = 6
	battleActionClientFloat   int32 = 7
	battleActionGuard         int32 = 9
	battleActionExitSpectate  int32 = 10
	battleActionSkill         int32 = 99
	battleActionFlee          int32 = 201

	// 客户端 8 字段宠物召唤与召回指令码（OpBattleCommand 入站），区别于 OpBattleAction 出站动作码
	battleCmdSummonPet int32 = 7
	battleCmdRecallPet int32 = 8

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
	defaultBattleDefendSPGain      int16 = 5
	defaultBattleMaxSP             int16 = 150
	sparInitialSP                  int16 = 50

	battleHitSPGain                int32 = 25
	battleFenNuHitSPGain           int32 = 50
	battleGodBlessTriggerRate          = 0.30
	battleGodBlessHealRate             = 0.30
	battleNiZhuanDamageReduce          = 0.30
	battleFaNuCritDamageBonus          = 0.30
	battleShenNongHealBonus            = 0.30
	defaultBattleFleeSuccessRate       = 0.80
)

var (
	battleGodBlessRandMu    sync.RWMutex
	battleGodBlessRand      = rand.Float64
	battleFleeRandMu        sync.RWMutex
	battleFleeRand          = rand.Float64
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
	Stacks         int   // 当前叠加层数（默认 1）
	MaxStacks      int   // 最大叠加层数（0 或 1 表示不可叠加）
	DotDamageBonus int32 // 施法者毒系掌控附加的固定持续伤害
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
		Position:         pet.Position,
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
	UnitID               int32
	Position             int16
	Level                int16
	HP                   int32
	MaxHP                int32
	MP                   int32
	MaxMP                int32
	PhysAtk              int32
	MagAtk               int32
	PhysDef              int32
	MagDef               int32
	PhysCrit             int16
	MagCrit              int16
	CritDamage           int16
	CritDamageResist     int16
	PhysCritResist       int16
	MagCritResist        int16
	DamageBonus          int16
	PhysDamageBonus      int16
	MagDamageBonus       int16
	DamageReduce         int16
	PhysDamageReduce     int16
	MagDamageReduce      int16
	PhysFlatDamage       int32
	MagFlatDamage        int32
	PhysPenetrate        int16
	MagPenetrate         int16
	FabaoDamageBonus     int16
	FabaoPhysDamageBonus int16
	FabaoMagDamageBonus  int16
	FabaoPhysPenetrate   int16
	FabaoMagPenetrate    int16
	DefenseEnhance       int16
	MagDefEnhance        int16
	LightningCrit        int8
	WindCrit             int8
	FireCrit             int8
	WaterCrit            int8
	EarthCrit            int8
	LightningAtk         int32
	WindAtk              int32
	FireAtk              int32
	WaterAtk             int32
	EarthAtk             int32
	LightningResist      int16
	WindResist           int16
	FireResist           int16
	WaterResist          int16
	EarthResist          int16
	SealHit              int16
	SealResist           int16
	PoisonDamageBonus    int32
	PoisonDamageReduce   int32
	EquipEffects         battleEquipEffects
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
		LightningCrit:        p.TotalStats.LightningCrit,
		WindCrit:             p.TotalStats.WindCrit,
		FireCrit:             p.TotalStats.FireCrit,
		WaterCrit:            p.TotalStats.WaterCrit,
		EarthCrit:            p.TotalStats.EarthCrit,
		LightningAtk:         p.TotalStats.LightningAtk,
		WindAtk:              p.TotalStats.WindAtk,
		FireAtk:              p.TotalStats.FireAtk,
		WaterAtk:             p.TotalStats.WaterAtk,
		EarthAtk:             p.TotalStats.EarthAtk,
		LightningResist:      p.TotalStats.LightningResist,
		WindResist:           p.TotalStats.WindResist,
		FireResist:           p.TotalStats.FireResist,
		WaterResist:          p.TotalStats.WaterResist,
		EarthResist:          p.TotalStats.EarthResist,
		SealHit:              p.TotalStats.SealHit,
		SealResist:           p.TotalStats.SealResist,
		PoisonDamageBonus:    p.TotalStats.PoisonDamageBonus,
		PoisonDamageReduce:   p.TotalStats.PoisonDamageReduce,
		EquipEffects:         player.CollectPlayerEquipEffects(p),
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
		Position:             snap.Position,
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
		Position:        e.Position,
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
