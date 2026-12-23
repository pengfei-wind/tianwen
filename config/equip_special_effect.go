package config

import (
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
)

// 装备特效编号与随机抽取参数
const (
	EquipEffectWuJiBie  int32 = 1  // 无级别：穿戴不受等级限制，禁止升级/降级/提升品质（武器不可出现）
	EquipEffectJianYi   int32 = 2  // 简易：穿戴等级要求降低 5 级
	EquipEffectZhenBao  int32 = 3  // 珍宝：装备属性额外提升 5%，与资质百分比先叠加后生效
	EquipEffectShenYou  int32 = 4  // 神佑：武器专用，受到致死攻击时有 30% 概率免死一次并回复 30% 生命值
	EquipEffectNiZhuan  int32 = 5  // 逆转：武器专用，生命值低于 30% 时受到的伤害降低 30%
	EquipEffectBiZhong  int32 = 6  // 必中：物理门派武器专用，攻击无视目标闪避必定命中
	EquipEffectFaNu     int32 = 7  // 法怒：法术门派武器专用，法术暴击时暴击伤害额外提升 30%
	EquipEffectMiZong   int32 = 8  // 迷踪：鞋子专用，战斗中逃跑必定成功
	EquipEffectFenNu    int32 = 9  // 愤怒：腰带专用，受击时获得额外怒气
	EquipEffectShenNong int32 = 10 // 神农：项链专用，使用或受到回复效果时回复量提升 30%

	MaxEquipSpecialEffects = 2

	EquipSpecialEffectSecondRate  = 0.30
	EquipSpecialEffectDefaultRate = 0.02
	WuJiBieBaseRate               = 0.01
	WuJiBieMinRate                = 0.0001
)

// EquipSpecialEffectMeta 装备特效元数据定义
type EquipSpecialEffectMeta struct {
	ID          int32  `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
}

var equipSpecialEffectMetas = []EquipSpecialEffectMeta{
	{
		ID:          EquipEffectWuJiBie,
		Name:        "无级别",
		Category:    "通用",
		Description: "穿戴不受等级限制，但无法升级、降级或提升品质（武器不可出现）",
	},
	{
		ID:          EquipEffectJianYi,
		Name:        "简易",
		Category:    "通用",
		Description: "穿戴等级要求降低5级",
	},
	{
		ID:          EquipEffectZhenBao,
		Name:        "珍宝",
		Category:    "通用",
		Description: "装备基础属性额外提升5%，与鉴定资质百分比先累加后生效",
	},
	{
		ID:          EquipEffectShenYou,
		Name:        "神佑",
		Category:    "专用",
		Description: "武器专用：受到致死攻击时有30%概率免死一次并回复30%生命值",
	},
	{
		ID:          EquipEffectNiZhuan,
		Name:        "逆转",
		Category:    "专用",
		Description: "武器专用：生命值低于30%时受到的伤害降低30%",
	},
	{
		ID:          EquipEffectBiZhong,
		Name:        "必中",
		Category:    "专用",
		Description: "物理门派武器专用：攻击无视目标闪避，必定命中",
	},
	{
		ID:          EquipEffectFaNu,
		Name:        "法怒",
		Category:    "专用",
		Description: "法术门派武器专用：法术暴击时暴击伤害额外提升30%",
	},
	{
		ID:          EquipEffectMiZong,
		Name:        "迷踪",
		Category:    "专用",
		Description: "鞋子专用：战斗中逃跑必定成功",
	},
	{
		ID:          EquipEffectFenNu,
		Name:        "愤怒",
		Category:    "专用",
		Description: "腰带专用：受击时额外增加怒气",
	},
	{
		ID:          EquipEffectShenNong,
		Name:        "神农",
		Category:    "专用",
		Description: "项链专用：使用或受到回复效果时回复量提升30%",
	},
}

var (
	equipSpecialEffectByID   map[int32]EquipSpecialEffectMeta
	equipSpecialEffectByName map[string]int32
)

func init() {
	equipSpecialEffectByID = make(map[int32]EquipSpecialEffectMeta, len(equipSpecialEffectMetas))
	equipSpecialEffectByName = make(map[string]int32, len(equipSpecialEffectMetas))
	for _, meta := range equipSpecialEffectMetas {
		equipSpecialEffectByID[meta.ID] = meta
		equipSpecialEffectByName[meta.Name] = meta.ID
	}
}

// AllEquipSpecialEffectMetas 返回全部装备特效元数据列表副本
func AllEquipSpecialEffectMetas() []EquipSpecialEffectMeta {
	out := make([]EquipSpecialEffectMeta, len(equipSpecialEffectMetas))
	copy(out, equipSpecialEffectMetas)
	return out
}

// GetEquipSpecialEffectMeta 按编号查询装备特效元数据
func GetEquipSpecialEffectMeta(id int32) (EquipSpecialEffectMeta, bool) {
	meta, ok := equipSpecialEffectByID[id]
	return meta, ok
}

// EquipSpecialEffectName 根据特效编号返回展示名称，非法编号返回空字符串
func EquipSpecialEffectName(id int32) string {
	if meta, ok := equipSpecialEffectByID[id]; ok {
		return meta.Name
	}
	return ""
}

// ParseEquipSpecialEffectName 将特效中文名称解析为特效编号
func ParseEquipSpecialEffectName(name string) (int32, bool) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return 0, false
	}
	id, ok := equipSpecialEffectByName[trimmed]
	return id, ok
}

// ParseEquipSpecialEffectsCSV 解析逗号或分号分隔的特效文本（支持名称与数字编号），并规范化为最多两条去重编号
func ParseEquipSpecialEffectsCSV(raw string) []int32 {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	tokens := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == '、'
	})
	parsed := make([]int32, 0, len(tokens))
	for _, tok := range tokens {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		if id, ok := ParseEquipSpecialEffectName(tok); ok {
			parsed = append(parsed, id)
			continue
		}
		if v, err := strconv.ParseInt(tok, 10, 32); err == nil {
			id := int32(v)
			if _, ok := equipSpecialEffectByID[id]; ok {
				parsed = append(parsed, id)
			}
		}
	}
	return NormalizeEquipSpecialEffects(parsed)
}

// NormalizeEquipSpecialEffects 过滤非法特效编号、去重并截断至上限数量
func NormalizeEquipSpecialEffects(ids []int32) []int32 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int32]struct{}, MaxEquipSpecialEffects)
	out := make([]int32, 0, MaxEquipSpecialEffects)
	for _, id := range ids {
		if _, ok := equipSpecialEffectByID[id]; !ok {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
		if len(out) >= MaxEquipSpecialEffects {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// FormatEquipSpecialEffectNames 将特效编号列表格式化为展示名称切片
func FormatEquipSpecialEffectNames(ids []int32) []string {
	normalized := NormalizeEquipSpecialEffects(ids)
	if len(normalized) == 0 {
		return nil
	}
	names := make([]string, 0, len(normalized))
	for _, id := range normalized {
		if name := EquipSpecialEffectName(id); name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	return names
}

// HasEquipSpecialEffect 判断特效编号列表中是否包含指定特效
func HasEquipSpecialEffect(ids []int32, effectID int32) bool {
	for _, id := range ids {
		if id == effectID {
			return true
		}
	}
	return false
}

func isSpecialEffectEligibleTemplate(tpl *EquipmentTemplate) bool {
	if tpl == nil {
		return false
	}
	if tpl.Slot < 1 || tpl.Slot > 13 {
		return false
	}
	if IsWingTemplate(tpl) {
		return false
	}
	return strings.TrimSpace(tpl.PartName) != "法宝"
}

// IsEquipSpecialEffectAllowed 判断指定装备模板是否允许出现某个特效
func IsEquipSpecialEffectAllowed(tpl *EquipmentTemplate, effectID int32) bool {
	if !isSpecialEffectEligibleTemplate(tpl) {
		return false
	}
	switch effectID {
	case EquipEffectWuJiBie:
		return tpl.Slot != 13
	case EquipEffectJianYi, EquipEffectZhenBao:
		return true
	case EquipEffectShenYou, EquipEffectNiZhuan:
		return tpl.Slot == 13
	case EquipEffectBiZhong:
		return tpl.Slot == 13 && IsPhysicalSect(ParseSectCode(tpl.RequiredSect))
	case EquipEffectFaNu:
		return tpl.Slot == 13 && IsMagicSect(ParseSectCode(tpl.RequiredSect))
	case EquipEffectMiZong:
		return tpl.Slot == 10
	case EquipEffectFenNu:
		return tpl.Slot == 4
	case EquipEffectShenNong:
		return tpl.Slot == 6
	default:
		return false
	}
}

// EligibleEquipSpecialEffects 返回指定装备模板允许随机或配置的所有合法特效编号列表
func EligibleEquipSpecialEffects(tpl *EquipmentTemplate) []int32 {
	if !isSpecialEffectEligibleTemplate(tpl) {
		return nil
	}
	out := make([]int32, 0, len(equipSpecialEffectMetas))
	for _, meta := range equipSpecialEffectMetas {
		if IsEquipSpecialEffectAllowed(tpl, meta.ID) {
			out = append(out, meta.ID)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// WuJiBieDropRate 计算无级别特效随装备需求等级指数衰减的产出概率
// 30 级及以下固定为 1%，125 级精确衰减至 0.1%，高于 125 级保底不低于 0.01%
func WuJiBieDropRate(requiredLevel int) float64 {
	if requiredLevel <= 30 {
		return WuJiBieBaseRate
	}
	rate := WuJiBieBaseRate * math.Pow(0.1, float64(requiredLevel-30)/95.0)
	if rate < WuJiBieMinRate {
		return WuJiBieMinRate
	}
	return rate
}

// EquipSpecialEffectDropRate 返回指定特效在对应装备需求等级下的产出概率
func EquipSpecialEffectDropRate(effectID int32, requiredLevel int) float64 {
	if _, ok := equipSpecialEffectByID[effectID]; !ok {
		return 0
	}
	if effectID == EquipEffectWuJiBie {
		return WuJiBieDropRate(requiredLevel)
	}
	return EquipSpecialEffectDefaultRate
}

// RollEquipSpecialEffects 为装备模板随机抽取打造特效（最多两条且不重复）
func RollEquipSpecialEffects(tpl *EquipmentTemplate) []int32 {
	return RollEquipSpecialEffectsWithRand(tpl, nil)
}

// RollEquipSpecialEffectsWithRand 使用指定浮点随机源为装备模板随机抽取打造特效
func RollEquipSpecialEffectsWithRand(tpl *EquipmentTemplate, randFloat func() float64) []int32 {
	eligible := EligibleEquipSpecialEffects(tpl)
	if len(eligible) == 0 {
		return nil
	}
	if randFloat == nil {
		randFloat = rand.Float64
	}

	reqLevel := int(tpl.RequiredLevel)
	rates := make([]float64, len(eligible))
	totalRate := 0.0
	for i, id := range eligible {
		r := EquipSpecialEffectDropRate(id, reqLevel)
		if r < 0 {
			r = 0
		}
		rates[i] = r
		totalRate += r
	}
	if totalRate <= 0 {
		return nil
	}

	triggerRate := totalRate
	if triggerRate > 1.0 {
		triggerRate = 1.0
	}
	if randFloat() >= triggerRate {
		return nil
	}

	pickWeighted := func(ids []int32, weights []float64, weightSum float64) (int32, int) {
		r := randFloat()
		if r < 0 {
			r = 0
		}
		if r >= 1.0 {
			r = math.Nextafter(1.0, 0.0)
		}
		target := r * weightSum
		acc := 0.0
		for i, w := range weights {
			acc += w
			if target < acc {
				return ids[i], i
			}
		}
		last := len(ids) - 1
		return ids[last], last
	}

	firstID, firstIdx := pickWeighted(eligible, rates, totalRate)
	if len(eligible) <= 1 || MaxEquipSpecialEffects <= 1 {
		return []int32{firstID}
	}

	remIDs := make([]int32, 0, len(eligible)-1)
	remWeights := make([]float64, 0, len(eligible)-1)
	remSum := 0.0
	for i, id := range eligible {
		if i == firstIdx {
			continue
		}
		remIDs = append(remIDs, id)
		remWeights = append(remWeights, rates[i])
		remSum += rates[i]
	}

	if len(remIDs) > 0 && remSum > 0 && randFloat() < EquipSpecialEffectSecondRate {
		secondID, _ := pickWeighted(remIDs, remWeights, remSum)
		return []int32{firstID, secondID}
	}
	return []int32{firstID}
}
