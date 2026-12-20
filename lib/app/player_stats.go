package app

import (
	"fmt"
	"log"
	"math"

	"tw_wind/lib/protocol"
)

// 种族编码
const (
	RaceHuman   int8 = 1 // 人族：体质与物防均衡
	RaceDemon   int8 = 2 // 妖族：物攻与气血成长最高
	RaceSea     int8 = 3 // 海族：双防成长最高
	RaceFeather int8 = 4 // 羽族：法攻成长最高
)

// 门派编码
const (
	SectWushuang int8 = 1 // 无双：长枪
	SectYingwu   int8 = 2 // 影舞：双刃
	SectBiyun    int8 = 3 // 碧云：灵弓
	SectShushan  int8 = 4 // 蜀山：飞剑
	SectKunlun   int8 = 5 // 昆仑：法杖
	SectPenglai  int8 = 6 // 蓬莱：灵环
	SectXinghun  int8 = 7 // 星魂：引魂幡
	SectTianxuan int8 = 8 // 天玄：短杖
)

func RaceName(race int8) string {
	switch race {
	case RaceHuman:
		return "人族"
	case RaceDemon:
		return "妖族"
	case RaceSea:
		return "海族"
	case RaceFeather:
		return "羽族"
	default:
		return "未知种族"
	}
}

func SectName(sect int8) string {
	switch sect {
	case SectWushuang:
		return "无双"
	case SectYingwu:
		return "影舞"
	case SectBiyun:
		return "碧云"
	case SectShushan:
		return "蜀山"
	case SectKunlun:
		return "昆仑"
	case SectPenglai:
		return "蓬莱"
	case SectXinghun:
		return "星魂"
	case SectTianxuan:
		return "天玄"
	default:
		return "未知门派"
	}
}

func SectDescription(sect int) string {
	code := sect / 10
	if code == 0 {
		code = sect
	}
	switch int8(code) {
	case SectWushuang:
		return "无双善使枪术，推荐加点：力量、防御、体力"
	case SectYingwu:
		return "影舞善使刃术，推荐加点：力量、敏捷、体力"
	case SectBiyun:
		return "碧云善使弓术，推荐加点：力量、敏捷、体力"
	case SectShushan:
		return "蜀山善使剑术，推荐加点：力量、体力、智力"
	case SectKunlun:
		return "昆仑善使杖术，推荐加点：智力、防御、体力"
	case SectPenglai:
		return "蓬莱善使环术，推荐加点：智力、体力、防御"
	case SectXinghun:
		return "星魂善使幡术，推荐加点：智力、敏捷、防御"
	case SectTianxuan:
		return "天玄善使短杖，推荐加点：智力、防御、体力"
	default:
		return "门派资料暂未收录"
	}
}

// RaceCoefficients 五维加点对战斗属性的种族成长系数
type RaceCoefficients struct {
	StrengthAttack float64
	StrengthSpeed  float64
	DefensePDef    float64
	DefenseMDef    float64
	DefenseSpeed   float64
	VitalityHP     float64
	VitalityMDef   float64
	VitalitySpeed  float64
	IntellectAtk   float64
	IntellectSpeed float64
	AgilitySpeed   float64
	AgilityEvasion float64
}

// GetRaceCoefficients 返回种族属性成长系数
func GetRaceCoefficients(race int8) RaceCoefficients {
	switch race {
	case RaceHuman:
		return RaceCoefficients{
			StrengthAttack: 2.0, StrengthSpeed: 0.1,
			DefensePDef: 3.15, DefenseMDef: 1.9, DefenseSpeed: 0.1,
			VitalityHP: 10.5, VitalityMDef: 1.25, VitalitySpeed: 0.1,
			IntellectAtk: 2.0, IntellectSpeed: 0,
			AgilitySpeed: 0.7, AgilityEvasion: 1.0,
		}
	case RaceDemon:
		return RaceCoefficients{
			StrengthAttack: 2.1, StrengthSpeed: 0.1,
			DefensePDef: 3.0, DefenseMDef: 1.9, DefenseSpeed: 0.1,
			VitalityHP: 11.0, VitalityMDef: 1.1, VitalitySpeed: 0.1,
			IntellectAtk: 2.0, IntellectSpeed: 0,
			AgilitySpeed: 0.7, AgilityEvasion: 1.0,
		}
	case RaceSea:
		return RaceCoefficients{
			StrengthAttack: 1.9, StrengthSpeed: 0.1,
			DefensePDef: 3.3, DefenseMDef: 1.9, DefenseSpeed: 0.1,
			VitalityHP: 10.5, VitalityMDef: 1.4, VitalitySpeed: 0.1,
			IntellectAtk: 1.9, IntellectSpeed: 0,
			AgilitySpeed: 0.7, AgilityEvasion: 1.0,
		}
	case RaceFeather:
		return RaceCoefficients{
			StrengthAttack: 2.0, StrengthSpeed: 0.1,
			DefensePDef: 3.0, DefenseMDef: 1.9, DefenseSpeed: 0.1,
			VitalityHP: 10.0, VitalityMDef: 1.4, VitalitySpeed: 0.1,
			IntellectAtk: 2.1, IntellectSpeed: 0,
			AgilitySpeed: 0.7, AgilityEvasion: 1.0,
		}
	default:
		return RaceCoefficients{
			StrengthAttack: 2.0, StrengthSpeed: 0.1,
			DefensePDef: 3.0, DefenseMDef: 1.9, DefenseSpeed: 0.1,
			VitalityHP: 10.0, VitalityMDef: 1.25, VitalitySpeed: 0.1,
			IntellectAtk: 2.0, IntellectSpeed: 0,
			AgilitySpeed: 0.7, AgilityEvasion: 1.0,
		}
	}
}

// BaseCritDamageBP 暴击伤害基础倍率万分比（20000 代表 200%）
const BaseCritDamageBP int16 = 20000

// CombatStats 战斗单位攻防与元素属性
type CombatStats struct {
	MaxHP            int32
	MaxMP            int32
	MaxSP            int16 // 怒气上限，固定 100
	PhysAtk          int32
	MagAtk           int32
	PhysDef          int32
	MagDef           int32
	Speed            int16
	Hit              int16
	Dodge            int16
	PhysCrit         int16 // 物理暴击，万分比 (500 = 5%)
	MagCrit          int16 // 法术暴击，万分比
	CritDamage       int16 // 暴击伤害倍率，万分比 (基础 20000 = 200%)
	CritDamageResist int16 // 暴击伤害回避，万分比
	PhysCritResist   int16 // 万分比
	MagCritResist    int16 // 万分比
	SealHit          int16 // 万分比
	SealResist       int16 // 万分比
	CurseResist      int16 // 万分比 (1000 = 10%)
	HealPower        int16

	DamageBonus      int16 // 全系最终增伤，万分比
	PhysDamageBonus  int16 // 物理增伤，万分比
	MagDamageBonus   int16 // 法术增伤，万分比
	DamageReduce     int16 // 全系最终减伤，万分比
	PhysDamageReduce int16 // 物理减伤，万分比
	MagDamageReduce  int16 // 法术减伤，万分比
	PhysFlatDamage   int32
	MagFlatDamage    int32

	HPRegen int32
	MPRegen int32

	// 元素暴击 (百分比)
	LightningCrit int8
	WindCrit      int8
	FireCrit      int8
	WaterCrit     int8
	EarthCrit     int8

	// 元素附加攻击点数
	LightningAtk int32
	WindAtk      int32
	FireAtk      int32
	WaterAtk     int32
	EarthAtk     int32

	// 元素抗性 (万分比)
	LightningResist int16
	WindResist      int16
	FireResist      int16
	WaterResist     int16
	EarthResist     int16

	MaxHPPercent int16 // 万分比 (500 = +5%)
	MaxMPPercent int16 // 万分比

	CounterRate       int16 // 反击几率，万分比
	CounterDamageRate int16 // 反击伤害倍率，万分比 (基础 10000 = 100%)
	ReflectRate       int16 // 反震几率，万分比
	ReflectDamageRate int16 // 反震伤害比例，万分比 (基础 5000 = 50%)
	LifestealRate     int16 // 吸血比例，万分比
	SPCostReduce      int16 // 特技怒气消耗降低比例，万分比 (如愤怒 2000 = -20%)
	GodBlessRate      int16 // 神佑复活几率，万分比
	PhysPenetrate     int16 // 物理穿透，万分比
	MagPenetrate      int16 // 法术穿透，万分比
}

func (s *CombatStats) Add(other CombatStats) {
	s.MaxHP += other.MaxHP
	s.MaxMP += other.MaxMP
	s.MaxSP += other.MaxSP
	s.PhysAtk += other.PhysAtk
	s.MagAtk += other.MagAtk
	s.PhysDef += other.PhysDef
	s.MagDef += other.MagDef
	s.Speed += other.Speed
	s.Hit += other.Hit
	s.Dodge += other.Dodge
	s.PhysCrit += other.PhysCrit
	s.MagCrit += other.MagCrit
	s.CritDamage += other.CritDamage
	s.CritDamageResist += other.CritDamageResist
	s.PhysCritResist += other.PhysCritResist
	s.MagCritResist += other.MagCritResist
	s.SealHit += other.SealHit
	s.SealResist += other.SealResist
	s.CurseResist += other.CurseResist
	s.HealPower += other.HealPower
	s.DamageBonus += other.DamageBonus
	s.PhysDamageBonus += other.PhysDamageBonus
	s.MagDamageBonus += other.MagDamageBonus
	s.DamageReduce += other.DamageReduce
	s.PhysDamageReduce += other.PhysDamageReduce
	s.MagDamageReduce += other.MagDamageReduce
	s.PhysFlatDamage += other.PhysFlatDamage
	s.MagFlatDamage += other.MagFlatDamage
	s.HPRegen += other.HPRegen
	s.MPRegen += other.MPRegen
	s.LightningCrit += other.LightningCrit
	s.WindCrit += other.WindCrit
	s.FireCrit += other.FireCrit
	s.WaterCrit += other.WaterCrit
	s.EarthCrit += other.EarthCrit
	s.LightningAtk += other.LightningAtk
	s.WindAtk += other.WindAtk
	s.FireAtk += other.FireAtk
	s.WaterAtk += other.WaterAtk
	s.EarthAtk += other.EarthAtk
	s.LightningResist += other.LightningResist
	s.WindResist += other.WindResist
	s.FireResist += other.FireResist
	s.WaterResist += other.WaterResist
	s.EarthResist += other.EarthResist
	s.MaxHPPercent += other.MaxHPPercent
	s.MaxMPPercent += other.MaxMPPercent
	s.CounterRate += other.CounterRate
	s.CounterDamageRate += other.CounterDamageRate
	s.ReflectRate += other.ReflectRate
	s.ReflectDamageRate += other.ReflectDamageRate
	s.LifestealRate += other.LifestealRate
	s.SPCostReduce += other.SPCostReduce
	s.GodBlessRate += other.GodBlessRate
	s.PhysPenetrate += other.PhysPenetrate
	s.MagPenetrate += other.MagPenetrate
}

// DefaultCurseResist 默认诅咒抗性（1000 = 10%）
const DefaultCurseResist int16 = 1000

// StatModifier 为角色提供属性加成的组件接口
type StatModifier interface {
	GetBonusStats() CombatStats
}

// StatPoints 五维加点
type StatPoints struct {
	Strength         int16
	Defense          int16
	Vitality         int16
	Intellect        int16
	Agility          int16
	UnassignedPoints int16
}

// ToCombatStats 按种族成长系数将五维点数折算为战斗属性
func (p *StatPoints) ToCombatStats(raceCode int8, level int8) CombatStats {
	coeff := GetRaceCoefficients(raceCode)

	// 等级基础点数：24 + 等级
	hiddenBase := int64(24 + int(level))

	totalStrength := hiddenBase + int64(p.Strength)
	totalDefense := hiddenBase + int64(p.Defense)
	totalVitality := hiddenBase + int64(p.Vitality)
	totalIntellect := hiddenBase + int64(p.Intellect)
	totalAgility := hiddenBase + int64(p.Agility)

	var s CombatStats
	s.MaxHP = int32(math.Round(float64(totalVitality) * coeff.VitalityHP))
	s.MaxMP = 80
	s.MaxSP = 100

	s.PhysAtk = int32(math.Round(float64(totalStrength) * coeff.StrengthAttack))
	s.MagAtk = int32(math.Round(float64(totalIntellect) * coeff.IntellectAtk))
	s.PhysDef = int32(math.Round(float64(totalDefense) * coeff.DefensePDef))
	s.MagDef = int32(math.Round(float64(totalDefense)*coeff.DefenseMDef + float64(totalVitality)*coeff.VitalityMDef))

	spd := float64(totalStrength)*coeff.StrengthSpeed +
		float64(totalDefense)*coeff.DefenseSpeed +
		float64(totalVitality)*coeff.VitalitySpeed +
		float64(totalIntellect)*coeff.IntellectSpeed +
		float64(totalAgility)*coeff.AgilitySpeed

	s.Speed = int16(math.Round(spd))
	s.Hit = 100
	s.Dodge = int16(math.Round(float64(totalAgility) * coeff.AgilityEvasion))
	s.CritDamage = BaseCritDamageBP
	s.CounterDamageRate = 10000
	s.ReflectDamageRate = 5000
	return s
}

// TotalPoints 返回该属性方案已分配与未分配的总潜能点数
func (sp StatPoints) TotalPoints() int16 {
	return sp.Strength + sp.Defense + sp.Vitality + sp.Intellect + sp.Agility + sp.UnassignedPoints
}

// ExpectedSpecTotalPoints 计算当前角色每套属性方案应有的总潜能点数
func (p *Player) ExpectedSpecTotalPoints() int16 {
	if p == nil {
		return 0
	}
	lvl := int16(p.Level)
	if lvl < 1 {
		lvl = 1
	}
	potential := p.PotentialPoints
	if potential < 0 {
		potential = 0
	}
	base := lvl*5 + potential
	oneTotal := p.Build.BuildOne.TotalPoints()
	if oneTotal > base {
		return oneTotal
	}
	return base
}

// DualBuild 双心法加点方案
type DualBuild struct {
	BuildOne       StatPoints
	BuildTwo       StatPoints
	ActiveSpec     int8 // 0:方案一, 1:方案二
	SpecUnlocked   bool
	EquipmentBonus StatPoints // 装备附加五维（面板绿字）
}

// GetBonusStats 按当前激活方案计算基础战斗属性
func (db *DualBuild) GetBonusStats(raceCode int8, level int8) CombatStats {
	points := db.BuildOne
	if db.ActiveSpec == 1 {
		points = db.BuildTwo
	}
	combined := StatPoints{
		Strength:  points.Strength + db.EquipmentBonus.Strength,
		Defense:   points.Defense + db.EquipmentBonus.Defense,
		Vitality:  points.Vitality + db.EquipmentBonus.Vitality,
		Intellect: points.Intellect + db.EquipmentBonus.Intellect,
		Agility:   points.Agility + db.EquipmentBonus.Agility,
	}
	return combined.ToCombatStats(raceCode, level)
}

// CultivationLevel 攻防与抗封修炼等级
type CultivationLevel struct {
	AttackLevel  int8
	DefenseLevel int8
	MagDefLevel  int8
	SealResLevel int8
}

// GetBonusStats 计算修炼等级加成的属性（每级 +2% 增减伤或抗封，及 +5 点对应攻防）
func (c CultivationLevel) GetBonusStats() CombatStats {
	var s CombatStats

	if c.AttackLevel > 0 {
		lvl := int16(c.AttackLevel)
		s.DamageBonus += lvl * 200
		s.PhysAtk += int32(lvl) * 5
		s.MagAtk += int32(lvl) * 5
		s.PhysCrit += lvl * 20
		s.MagCrit += lvl * 20
	}

	if c.DefenseLevel > 0 {
		lvl := int16(c.DefenseLevel)
		s.PhysDamageReduce += lvl * 200
		s.PhysDef += int32(lvl) * 5
		s.PhysCritResist += lvl * 20
	}

	if c.MagDefLevel > 0 {
		lvl := int16(c.MagDefLevel)
		s.MagDamageReduce += lvl * 200
		s.MagDef += int32(lvl) * 5
		s.MagCritResist += lvl * 20
	}

	if c.SealResLevel > 0 {
		s.SealResist += int16(c.SealResLevel) * 200
	}

	return s
}

const (
	// StatRespecPillTemplateID 背包道具洗髓丹模板编号
	StatRespecPillTemplateID int32 = 3000001
	// StatRespecFormID 客户端原生人物洗点窗体编号
	StatRespecFormID int32 = 122
	// StatRespecMenuResource 人物属性面板洗点按钮对应的动态表单资源编号
	StatRespecMenuResource int32 = 122099
	// StatRespecModeCode 客户端区分人物洗点面板的功能标识
	StatRespecModeCode int16 = 2838
	// StatRespecUnitCost 人物洗点每改动 1 点消耗的货币数量（优先扣除储备金，不足补银两）
	StatRespecUnitCost int64 = 100000
	// StatRespecClientDisplayUnitCost 下发给客户端 2403/1 的单点费用展示上限（受客户端 ay/short 读取约束）
	StatRespecClientDisplayUnitCost int16 = 32767
)

// ActiveStatPoints 返回当前激活方案对应的潜能分配结构
func (p *Player) ActiveStatPoints() *StatPoints {
	if p == nil {
		return nil
	}
	if p.Build.ActiveSpec == 1 {
		return &p.Build.BuildTwo
	}
	return &p.Build.BuildOne
}

// CalcStatRespecChangedPoints 计算本次洗点向下收回的总点数（与客户端 v.g 保持一致）
func CalcStatRespecChangedPoints(oldSP StatPoints, str, def, vit, intel, agi int16) int16 {
	var changed int32
	if oldSP.Strength > str {
		changed += int32(oldSP.Strength - str)
	}
	if oldSP.Defense > def {
		changed += int32(oldSP.Defense - def)
	}
	if oldSP.Vitality > vit {
		changed += int32(oldSP.Vitality - vit)
	}
	if oldSP.Intellect > intel {
		changed += int32(oldSP.Intellect - intel)
	}
	if oldSP.Agility > agi {
		changed += int32(oldSP.Agility - agi)
	}
	return int16(changed)
}

// ResetAllocatedPoints 将当前方案全部已分配属性点退回未分配潜能点
func (p *Player) ResetAllocatedPoints() (int16, bool) {
	if p == nil {
		return 0, false
	}
	p.mu.Lock()
	sp := p.ActiveStatPoints()
	if sp == nil {
		p.mu.Unlock()
		return 0, false
	}
	allocated := sp.Strength + sp.Defense + sp.Vitality + sp.Intellect + sp.Agility
	if allocated <= 0 {
		p.mu.Unlock()
		return 0, false
	}
	sp.UnassignedPoints += allocated
	sp.Strength = 0
	sp.Defense = 0
	sp.Vitality = 0
	sp.Intellect = 0
	sp.Agility = 0
	p.mu.Unlock()

	p.RecalculateStats()
	return allocated, true
}

// ApplyStatRespec 校验并应用人物洗点后的五维与剩余潜能点分配（不扣费版本）
func (p *Player) ApplyStatRespec(str, def, vit, intel, agi, unassigned int16) error {
	_, _, _, _, err := p.ApplyStatRespecWithCost(str, def, vit, intel, agi, unassigned, 0)
	return err
}

// ApplyStatRespecWithCost 校验洗点方案并按单点费用优先扣除储备金后应用五维重分配
func (p *Player) ApplyStatRespecWithCost(str, def, vit, intel, agi, unassigned int16, unitCost int64) (changedPoints int16, totalCost int64, usedReserve int64, usedSilver int64, err error) {
	if p == nil {
		return 0, 0, 0, 0, fmt.Errorf("角色状态异常，无法洗点")
	}
	if str < 0 || def < 0 || vit < 0 || intel < 0 || agi < 0 || unassigned < 0 {
		return 0, 0, 0, 0, fmt.Errorf("洗点参数非法，属性点不能小于 0")
	}

	p.mu.Lock()
	sp := p.ActiveStatPoints()
	if sp == nil {
		p.mu.Unlock()
		return 0, 0, 0, 0, fmt.Errorf("角色潜能方案异常")
	}
	oldTotal := int32(sp.Strength) + int32(sp.Defense) + int32(sp.Vitality) +
		int32(sp.Intellect) + int32(sp.Agility) + int32(sp.UnassignedPoints)
	newTotal := int32(str) + int32(def) + int32(vit) +
		int32(intel) + int32(agi) + int32(unassigned)
	if newTotal != oldTotal {
		p.mu.Unlock()
		return 0, 0, 0, 0, fmt.Errorf("洗点总点数不匹配，请重新操作")
	}
	if sp.Strength == str && sp.Defense == def && sp.Vitality == vit &&
		sp.Intellect == intel && sp.Agility == agi && sp.UnassignedPoints == unassigned {
		p.mu.Unlock()
		return 0, 0, 0, 0, fmt.Errorf("未检测到属性点变化")
	}

	changedPoints = CalcStatRespecChangedPoints(*sp, str, def, vit, intel, agi)
	if unitCost > 0 && changedPoints > 0 {
		totalCost = int64(changedPoints) * unitCost
		var ok bool
		usedReserve, usedSilver, _, ok = p.SpendCoinWithReserveFirst(totalCost, true)
		if !ok {
			reserve := p.Wealth.ReserveCoins
			silver := p.Wealth.SilverCoins
			p.mu.Unlock()
			return 0, totalCost, 0, 0, fmt.Errorf("资金不足！本次洗点改动 %d 点需消耗 %d（当前储备金 %d，银两 %d）",
				changedPoints, totalCost, reserve, silver)
		}
	}

	sp.Strength = str
	sp.Defense = def
	sp.Vitality = vit
	sp.Intellect = intel
	sp.Agility = agi
	sp.UnassignedPoints = unassigned
	p.mu.Unlock()

	p.RecalculateStats()
	return changedPoints, totalCost, usedReserve, usedSilver, nil
}

// OpenStatRespecPanel 打开客户端原生人物洗点界面（Form 122）并同步当前五维与潜能点
func (s *GameSession) OpenStatRespecPanel() {
	if s == nil || s.player == nil {
		return
	}
	if s.battle != nil && s.battle.active {
		s.SendFloatingNotice("战斗中无法进行洗点操作")
		return
	}

	s.player.mu.RLock()
	x := s.player.X
	y := s.player.Y
	charID := s.player.CharID
	s.player.mu.RUnlock()

	openPkt := protocol.NewPacket(protocol.OpCameraAnchor)
	openPkt.AddInt(0)
	openPkt.AddInt(charID)
	openPkt.AddShort(x)
	openPkt.AddShort(StatRespecModeCode)
	openPkt.AddShort(y)
	openPkt.AddInt(StatRespecFormID)
	openPkt.AddShort(186)
	_ = s.SendPacket(openPkt)

	s.sendStatRespecSnapshot()
	s.SendSystemNotice("人物洗点每改动 1 点消耗 100000，优先扣除储备金，不足部分扣除银两。")
}

// sendStatRespecSnapshot 下发人物洗点初始数据（OpCode 2403 SubCmd 1）
func (s *GameSession) sendStatRespecSnapshot() {
	if s == nil || s.player == nil {
		return
	}
	s.player.mu.RLock()
	sp := *s.player.ActiveStatPoints()
	s.player.mu.RUnlock()

	pkt := protocol.NewPacket(protocol.OpStatRespec)
	pkt.AddByte(1)
	pkt.AddShort(sp.Strength)
	pkt.AddShort(sp.Defense)
	pkt.AddShort(sp.Vitality)
	pkt.AddShort(sp.Intellect)
	pkt.AddShort(sp.Agility)
	pkt.AddShort(sp.UnassignedPoints)
	pkt.AddShort(StatRespecClientDisplayUnitCost)
	pkt.AddInt(math.MaxInt32)
	_ = s.SendPacket(pkt)
}

// handleStatRespec 处理人物洗点请求（OpCode 2403）
func (s *GameSession) handleStatRespec(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil || len(pkt.Elements) == 0 {
		return
	}
	subCmd, ok := pkt.GetInteger(0)
	if !ok {
		return
	}

	switch subCmd {
	case 1:
		s.sendStatRespecSnapshot()
	case 2:
		if s.battle != nil && s.battle.active {
			s.sendStatRespecResult(3, "战斗中无法洗点")
			return
		}
		if len(pkt.Elements) < 7 {
			s.sendStatRespecResult(3, "洗点数据格式错误")
			return
		}
		vStr, ok1 := pkt.GetInteger(1)
		vDef, ok2 := pkt.GetInteger(2)
		vVit, ok3 := pkt.GetInteger(3)
		vInt, ok4 := pkt.GetInteger(4)
		vAgi, ok5 := pkt.GetInteger(5)
		vUn, ok6 := pkt.GetInteger(6)
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
			s.sendStatRespecResult(3, "洗点数值解析失败")
			return
		}

		changedPoints, totalCost, usedReserve, usedSilver, err := s.player.ApplyStatRespecWithCost(
			int16(vStr), int16(vDef), int16(vVit), int16(vInt), int16(vAgi), int16(vUn),
			StatRespecUnitCost,
		)
		if err != nil {
			s.sendStatRespecResult(3, err.Error())
			return
		}

		s.SyncWealth()
		s.SyncVitals()
		msg := formatStatRespecSuccessMessage(changedPoints, totalCost, usedReserve, usedSilver)
		s.sendStatRespecResult(2, msg)
		log.Printf("[respec] 玩家 %s 完成洗点: 攻=%d 防=%d 血=%d 灵=%d 敏=%d 剩余=%d 改动=%d 消耗储备=%d 银两=%d",
			s.player.Name, vStr, vDef, vVit, vInt, vAgi, vUn, changedPoints, usedReserve, usedSilver)
	}
}

func formatStatRespecSuccessMessage(changedPoints int16, totalCost, usedReserve, usedSilver int64) string {
	if totalCost <= 0 {
		return "洗点成功！属性点已重新分配。"
	}
	if usedSilver > 0 && usedReserve > 0 {
		return fmt.Sprintf("洗点成功！改动 %d 点，共消耗储备金 %d、银两 %d。", changedPoints, usedReserve, usedSilver)
	}
	if usedSilver > 0 {
		return fmt.Sprintf("洗点成功！改动 %d 点，共消耗银两 %d。", changedPoints, usedSilver)
	}
	return fmt.Sprintf("洗点成功！改动 %d 点，共消耗储备金 %d。", changedPoints, usedReserve)
}

func (s *GameSession) sendStatRespecResult(subCmd int8, msg string) {
	pkt := protocol.NewPacket(protocol.OpStatRespec)
	pkt.AddByte(subCmd)
	pkt.AddString(msg)
	_ = s.SendPacket(pkt)
}

// useStatRespecPill 使用背包中的洗髓丹重置当前全部已分配属性点
func (s *GameSession) useStatRespecPill(instanceID int64) {
	if s == nil || s.player == nil {
		return
	}
	if s.battle != nil && s.battle.active {
		s.SendFloatingNotice("战斗中无法使用洗髓丹")
		return
	}

	item, bagSlot, ok := s.player.FindBagItem(instanceID)
	if !ok || item == nil || item.TemplateID != StatRespecPillTemplateID {
		s.SendFloatingNotice("未找到可用的洗髓丹")
		return
	}

	refunded, changed := s.player.ResetAllocatedPoints()
	if !changed {
		s.SendFloatingNotice("当前尚未分配任何属性点，无需使用洗髓丹")
		return
	}

	var removedID int64
	var updatedItem *Item
	var updatedGrid int16
	s.player.Bag.mu.Lock()
	if cur := s.player.Bag.Slots[bagSlot]; cur != nil && (cur.InstanceID == instanceID || int32(cur.InstanceID) == int32(instanceID)) {
		if cur.Count > 1 {
			cur.Count--
			updatedItem = cur
			updatedGrid = bagSlot - 1
			if updatedGrid < 0 {
				updatedGrid = 0
			}
		} else {
			delete(s.player.Bag.Slots, bagSlot)
			removedID = cur.InstanceID
		}
	}
	s.player.Bag.mu.Unlock()

	if removedID > 0 {
		ackPkt := protocol.NewPacket(protocol.OpInventoryAction)
		ackPkt.AddShort(3)
		ackPkt.AddInt(int32(removedID))
		_ = s.SendPacket(ackPkt)
	} else if updatedItem != nil {
		s.sendItemSyncPacket(updatedItem, 0, updatedGrid)
	}

	_ = s.SavePlayer()
	s.sendCharacterAttributesPanel()
	s.SyncVitals()
	notice := fmt.Sprintf("使用【洗髓丹】成功，已重置 %d 点已分配属性点！", refunded)
	s.SendFloatingNotice(notice)
	s.SendSystemNotice(notice)
}
