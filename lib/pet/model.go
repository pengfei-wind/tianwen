package pet

import (
	"fmt"
	"strings"
)

const (
	// DefaultModelID 默认宠物精灵龙外观模型编号
	DefaultModelID int32 = 312800
	// DefaultName 默认宠物名称
	DefaultName = "精灵龙"
	// DefaultLevel 默认宠物初始等级（不高于人物等级 + 6，避免客户端出战限制）
	DefaultLevel int16 = 1

	// 宠物基础固定战斗属性（除生命、双攻、双防外其余基础属性均为 0）
	BaseMaxHP   int32 = 15000
	BasePhysAtk int32 = 5000
	BaseMagAtk  int32 = 5000
	BasePhysDef int32 = 5000
	BaseMagDef  int32 = 5000

	// UnitIDBase 宠物全局单位编号起始偏移，防止多人战场宠物 ID 冲突
	UnitIDBase int32 = 500000

	// DefaultSlotCapacity 默认下发给客户端的宠物栏位容量
	DefaultSlotCapacity int16 = 10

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
	Active    bool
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

// DefaultUnitID 生成与角色一一对应的宠物唯一单位编号
func DefaultUnitID(charID int32) int32 {
	if charID <= 0 {
		return UnitIDBase + 1
	}
	return UnitIDBase + charID
}

// NormalizeMeta 补齐宠物编号、名称、模型与初始等级的缺省值
func NormalizeMeta(id, charID int32, idx int, name string, modelID int32, level int16) (int32, string, int32, int16) {
	if id <= 0 {
		id = DefaultUnitID(charID) + int32(idx)
	}
	if strings.TrimSpace(name) == "" {
		name = DefaultName
	}
	if modelID <= 0 {
		modelID = DefaultModelID
	}
	if level <= 0 {
		level = DefaultLevel
	}
	return id, name, modelID, level
}

// ResolveHPMP 重算宠物属性上限后按满血继承或上限裁剪当前气血与法力
func ResolveHPMP(oldMaxHP, curHP, curMP, newMaxHP, newMaxMP int32, wasFullHP bool) (hp, mp int32) {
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

	if curMP > newMaxMP {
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
			lines = append(lines, fmt.Sprintf("*9出战宠物：*6%s（%d级）", p.Name, p.Level))
		} else {
			lines = append(lines, fmt.Sprintf("*9携带宠物：*0%s（休息中，%d级）", p.Name, p.Level))
		}
		lines = append(lines,
			fmt.Sprintf("*9气血：*2%d / %d", p.HP, p.MaxHP),
			fmt.Sprintf("*9物攻 / 法攻：*0%d / %d", p.PhysAtk, p.MagAtk),
			fmt.Sprintf("*9物防 / 法防：*0%d / %d", p.PhysDef, p.MagDef),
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
