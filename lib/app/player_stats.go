package app

import (
	"math"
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

// CombatStats 战斗单位攻防与元素属性
type CombatStats struct {
	MaxHP          int32
	MaxMP          int32
	MaxSP          int16 // 怒气上限，固定 150
	PhysAtk        int32
	MagAtk         int32
	PhysDef        int32
	MagDef         int32
	Speed          int16
	Hit            int16
	Dodge          int16
	PhysCrit       int16 // 物理暴击，万分比 (500 = 5%)
	MagCrit        int16 // 法术暴击，万分比
	CritDamage     int16 // 暴击伤害倍率，万分比 (基础 15000 = 150%)
	PhysCritResist int16 // 万分比
	MagCritResist  int16 // 万分比
	SealHit        int16 // 万分比
	SealResist     int16 // 万分比
	CurseResist    int16 // 万分比 (1000 = 10%)
	HealPower      int16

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
	s.MaxSP = 150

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
	s.CritDamage = 15000
	s.CounterDamageRate = 10000
	s.ReflectDamageRate = 5000
	return s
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
