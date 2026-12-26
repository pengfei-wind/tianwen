package pet

import (
	"fmt"
	"strings"
)

const (
	// DefaultModelID 默认宠物精灵龙五阶外观模型编号（对应资源 1280000.dat）
	DefaultModelID int32 = 312805
	// LegacyDefaultModelID 旧版精灵龙初始外观模型编号，用于存档平滑升级
	LegacyDefaultModelID int32 = 312800
	// DefaultName 默认宠物名称
	DefaultName = "精灵龙"
	// DefaultLevel 默认宠物初始等级（不高于人物等级 + 6，避免客户端出战限制）
	DefaultLevel int16 = 1

	// MedusaModelID 美杜莎五阶人形蛇尾外观模型编号（对应资源 1260000.dat）
	MedusaModelID int32 = 312605
	// MedusaName 美杜莎宠物名称
	MedusaName = "美杜莎"

	// 精灵龙基础固定战斗属性（未列出的其余基础属性均为 0）
	BaseMaxHP   int32 = 100000
	BaseMaxMP   int32 = 50000
	BasePhysAtk int32 = 200
	BaseMagAtk  int32 = 3000
	BasePhysDef int32 = 2000
	BaseMagDef  int32 = 2000
	BaseSpeed   int16 = 45

	// 美杜莎基础固定战斗属性
	MedusaBaseMaxHP   int32 = 20000
	MedusaBaseMaxMP   int32 = 50000
	MedusaBasePhysAtk int32 = 200
	MedusaBaseMagAtk  int32 = 2500
	MedusaBasePhysDef int32 = 2500
	MedusaBaseMagDef  int32 = 2500
	MedusaBaseSpeed   int16 = 300

	// DefaultStarLevel 默认宠物星级
	DefaultStarLevel int16 = 20
	// StarScoreDivisor 星级除数（对应客户端 1130 SubCmd 61 的 av.b）
	StarScoreDivisor int16 = 1000
	// DefaultAuraScore 默认宠物光环分值，严格大于 20000 触发五彩圈 2320000 且整除 1000 得 20 星
	DefaultAuraScore int32 = 20001

	// UnitIDBase 默认宠物全局单位编号起始偏移，防止多人战场宠物 ID 冲突
	UnitIDBase int32 = 500000
	// ExtraUnitIDBase 额外携带宠物单位编号起始偏移，按角色编号隔离避免多人冲突
	ExtraUnitIDBase int32 = 50000000

	// DefaultSlotCapacity 保留兼容导出，实际下发给 1130 SubCmd 61 的是星级除数 StarScoreDivisor
	DefaultSlotCapacity int16 = StarScoreDivisor

	// 宠物出战状态码（对应客户端 1130/10 与 1127/1）
	StatusRest  int8 = 0
	StatusFront int8 = 1
	StatusBack  int8 = 3

	// Form 8 宠物属性详情面板控件编号
	FormAttrBannerWidgetID int32 = 8021
	FormAttrTabsWidgetID   int32 = 8005
)

// Info 宠物基础展示与同步信息
type Info struct {
	ID        int32
	OwnerID   int32
	Name      string
	ModelID   int32
	Level     int16
	StarLevel int16
	AuraScore int32
	Active    bool
	BackRow   bool
	Following bool
	HP        int32
	MaxHP     int32
	MP        int32
	MaxMP     int32
}

// AttrSummary 宠物面板展示所需的属性快照
type AttrSummary struct {
	Info
	PhysAtk      int32
	MagAtk       int32
	PhysDef      int32
	MagDef       int32
	Speed        int16
	Hit          int16
	Dodge        int16
	PhysCrit     int16
	MagCrit      int16
	CritDamage   int16
	DamageBonus  int16
	DamageReduce int16
}

// CultivationSummary 宠物修炼等级快照
type CultivationSummary struct {
	AttackLevel  int16
	DefenseLevel int16
	MagDefLevel  int16
	SealResLevel int16
}

// MohunDetailItem 单条宠物已装配魔魂展示信息
type MohunDetailItem struct {
	SlotIndex int
	Name      string
	Level     int16
	StatDesc  string
}

// DetailView 查询玩家宠物详情页渲染视图
type DetailView struct {
	OwnerName     string
	HasPet        bool
	Pet           AttrSummary
	Cultivation   CultivationSummary
	EquippedMohun []MohunDetailItem
}

// StatusByte 返回同步给客户端的宠物出战站位状态字节
func (i Info) StatusByte() int8 {
	if !i.Active {
		return StatusRest
	}
	if i.BackRow {
		return StatusBack
	}
	return StatusFront
}

// DefaultUnitID 生成与角色一一对应的宠物唯一单位编号
func DefaultUnitID(charID int32) int32 {
	if charID <= 0 {
		return UnitIDBase + 1
	}
	return UnitIDBase + charID
}

// NextUnitID 为角色新获得的宠物分配不与已有宠物和其他角色冲突的单位编号
func NextUnitID(charID int32, used map[int32]bool) int32 {
	defID := DefaultUnitID(charID)
	if !used[defID] {
		return defID
	}
	normCharID := charID
	if normCharID <= 0 {
		normCharID = 1
	}
	for seq := int32(1); ; seq++ {
		candidate := ExtraUnitIDBase + normCharID*100 + seq
		if !used[candidate] {
			return candidate
		}
	}
}

// NormalizeAuraScore 规整宠物光环分值，未配置时默认返回 20 星五彩圈分值
func NormalizeAuraScore(score int32) int32 {
	if score <= 0 {
		return DefaultAuraScore
	}
	return score
}

// StarLevelFromScore 按客户端除数计算宠物展示星级
func StarLevelFromScore(score int32) int16 {
	norm := NormalizeAuraScore(score)
	if StarScoreDivisor <= 0 {
		return DefaultStarLevel
	}
	stars := int16(norm / int32(StarScoreDivisor))
	if stars < 1 {
		return 1
	}
	return stars
}

// NormalizeMeta 补齐宠物编号、名称、模型与初始等级的缺省值
func NormalizeMeta(id, charID int32, idx int, name string, modelID int32, level int16) (int32, string, int32, int16) {
	if id <= 0 {
		if idx <= 0 {
			id = DefaultUnitID(charID)
		} else {
			normCharID := charID
			if normCharID <= 0 {
				normCharID = 1
			}
			id = ExtraUnitIDBase + normCharID*100 + int32(idx)
		}
	}
	if modelID <= 0 || modelID == LegacyDefaultModelID {
		modelID = DefaultModelID
	}
	if strings.TrimSpace(name) == "" {
		if modelID == MedusaModelID {
			name = MedusaName
		} else {
			name = DefaultName
		}
	}
	if level <= 0 {
		level = DefaultLevel
	}
	return id, name, modelID, level
}

// ResolveHPMP 重算宠物属性上限后按满血满蓝继承或上限裁剪当前气血与法力
func ResolveHPMP(oldMaxHP, curHP, oldMaxMP, curMP, newMaxHP, newMaxMP int32, wasFullHP, wasFullMP bool) (hp, mp int32) {
	if oldMaxHP <= 0 || wasFullHP {
		hp = newMaxHP
	} else if curHP > newMaxHP {
		hp = newMaxHP
	} else {
		hp = curHP
	}
	if hp < 0 {
		hp = 0
	}

	if oldMaxMP <= 0 || wasFullMP {
		mp = newMaxMP
	} else if curMP > newMaxMP {
		mp = newMaxMP
	} else {
		mp = curMP
	}
	if mp < 0 {
		mp = 0
	}
	return hp, mp
}

// ClampPostBattleHP 计算战后保留的宠物气血并保证非零存活
func ClampPostBattleHP(battleHP, maxHP int32) int32 {
	if battleHP <= 0 {
		return 1
	}
	if battleHP > maxHP {
		return maxHP
	}
	return battleHP
}

// FormatDetailText 格式化查询玩家宠物与修炼详情页富文本
func FormatDetailText(view DetailView) string {
	lines := []string{
		fmt.Sprintf("*9【%s】宠物与修炼详情", view.OwnerName),
	}
	if view.HasPet {
		p := view.Pet
		if p.Active {
			posText := "前方"
			if p.BackRow {
				posText = "后方"
			}
			lines = append(lines, fmt.Sprintf("*9出战宠物（%s）：*6%s（%d级）", posText, p.Name, p.Level))
		} else {
			lines = append(lines, fmt.Sprintf("*9携带宠物：*0%s（休息中，%d级）", p.Name, p.Level))
		}
		lines = append(lines,
			fmt.Sprintf("*9星级：*6%d星", StarLevelFromScore(p.AuraScore)),
			fmt.Sprintf("*9气血：*2%d / %d", p.HP, p.MaxHP),
			fmt.Sprintf("*9真气：*4%d / %d", p.MP, p.MaxMP),
			fmt.Sprintf("*9物攻 / 法攻：*0%d / %d", p.PhysAtk, p.MagAtk),
			fmt.Sprintf("*9物防 / 法防：*0%d / %d", p.PhysDef, p.MagDef),
			fmt.Sprintf("*9速度：*0%d", p.Speed),
		)
	} else {
		lines = append(lines, "*9出战宠物：*0暂无出战宠物")
	}

	cult := view.Cultivation
	lines = append(lines,
		fmt.Sprintf("*9宠物修炼：*0攻法%d级  物防%d级  法防%d级  抗封%d级", cult.AttackLevel, cult.DefenseLevel, cult.MagDefLevel, cult.SealResLevel),
		"*9宠物魔魂装配：",
	)
	if len(view.EquippedMohun) == 0 {
		lines = append(lines, "*0  暂未装配宠物魔魂")
	} else {
		for _, item := range view.EquippedMohun {
			lines = append(lines, fmt.Sprintf("*0  %d号位：%s（%d级 %s）", item.SlotIndex+1, item.Name, item.Level, item.StatDesc))
		}
	}
	return strings.Join(lines, "_")
}
