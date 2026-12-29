package fuben

import (
	"sort"
	"sync"
	"sync/atomic"

	tw_map "tw_wind/lib/map"
)

// InstanceMapIDBase 所有副本动态实例地图编号起始偏移
const InstanceMapIDBase int32 = tw_map.TowerInstanceMapIDBase

var nextInstanceMapID int32 = InstanceMapIDBase

// IsFubenMapID 判断地图编号是否属于副本动态实例段
func IsFubenMapID(mapID int32) bool {
	return mapID > InstanceMapIDBase
}

// AllocInstanceMapID 全局递增分配唯一的副本实例地图编号，避免多副本间冲突
func AllocInstanceMapID() int32 {
	return atomic.AddInt32(&nextInstanceMapID, 1)
}

// ResetInstanceMapIDForTest 重置实例地图编号分配器，仅用于单元测试清理
func ResetInstanceMapIDForTest() {
	atomic.StoreInt32(&nextInstanceMapID, InstanceMapIDBase)
}

// Meta 单个副本的注册元数据
type Meta struct {
	ID             string
	Name           string
	EntryNPCID     int32
	MinTeamMembers int
	Description    string
}

var (
	registryMu sync.RWMutex
	registry   = make(map[string]Meta)
)

// Register 向全局副本目录注册一个副本定义
func Register(meta Meta) {
	if meta.ID == "" {
		return
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[meta.ID] = meta
}

// Unregister 移除指定编号的副本注册记录
func Unregister(id string) {
	if id == "" {
		return
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	delete(registry, id)
}

// Get 按副本唯一标识查询元数据
func Get(id string) (Meta, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	meta, ok := registry[id]
	return meta, ok
}

// ListByEntryNPC 返回指定入口 NPC 关联的全部副本元数据（按 ID 升序排列）
func ListByEntryNPC(npcID int32) []Meta {
	if npcID <= 0 {
		return nil
	}
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]Meta, 0)
	for _, meta := range registry {
		if meta.EntryNPCID == npcID {
			out = append(out, meta)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}

// GetByEntryNPC 按入口 NPC 编号查询对应副本元数据（多个副本共用入口时按 ID 升序稳定返回首项）
func GetByEntryNPC(npcID int32) (Meta, bool) {
	list := ListByEntryNPC(npcID)
	if len(list) == 0 {
		return Meta{}, false
	}
	return list[0], true
}

// All 返回按 ID 排序的全部已注册副本元数据副本
func All() []Meta {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]Meta, 0, len(registry))
	for _, meta := range registry {
		out = append(out, meta)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}

// EnemySpec 跨副本通用的敌方参战单位规格，由主逻辑层转换为战斗单位
type EnemySpec struct {
	ID              int32
	NPCID           int32
	Position        int16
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
	SkillName       string   // 单一指定技能名（为空时普通攻击）
	SkillNames      []string // 多技能轮换池（随从留空表示仅普通攻击）
	SkillCastChance float64  // 技能施放概率（取值 0 至 1 之间时随机施放技能或普通攻击）
}

// DropItem 副本战斗结算通用道具掉落项
type DropItem struct {
	TemplateID int32
	Name       string
	Count      int32
	IsBind     bool
}

// BattleHook 副本战斗结束时回写实例状态的通用上下文
type BattleHook struct {
	FubenID   string
	MapID     int32
	Floor     int32
	EntityID  int32
	Kind      int8
	RollDrops func() []DropItem
}

// MoveEvent 副本内巡逻怪物位移事件
type MoveEvent struct {
	EntityID int32
	X        int16
	Y        int16
}

// BattleResult 副本战斗结算后的状态变更摘要
type BattleResult struct {
	Valid           bool
	ClearedAll      bool
	DefeatedName    string
	RemainingMobs   int
	RemainingBosses int
}
