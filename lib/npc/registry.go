package npc

import (
	"sort"
	"sync"
)

// Registry NPC 配置注册表
type Registry struct {
	mu       sync.RWMutex
	npcs     map[int32]*Definition
	mapIndex map[int32][]int32
	catIndex map[Category][]int32
}

var globalRegistry = NewRegistry()

// NewRegistry 创建 NPC 注册表
func NewRegistry() *Registry {
	return &Registry{
		npcs:     make(map[int32]*Definition),
		mapIndex: make(map[int32][]int32),
		catIndex: make(map[Category][]int32),
	}
}

// Register 注册或更新 NPC 定义
func (r *Registry) Register(d Definition) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if prev, ok := r.npcs[d.ID]; ok && prev != nil {
		if prev.MapID != d.MapID {
			r.mapIndex[prev.MapID] = removeIDFromSlice(r.mapIndex[prev.MapID], d.ID)
		}
		if prev.Category != d.Category {
			r.catIndex[prev.Category] = removeIDFromSlice(r.catIndex[prev.Category], d.ID)
		}
	}

	copyDef := d
	r.npcs[d.ID] = &copyDef

	mapList := r.mapIndex[d.MapID]
	exists := false
	for _, id := range mapList {
		if id == d.ID {
			exists = true
			break
		}
	}
	if !exists {
		r.mapIndex[d.MapID] = append(mapList, d.ID)
	}

	catList := r.catIndex[d.Category]
	catExists := false
	for _, id := range catList {
		if id == d.ID {
			catExists = true
			break
		}
	}
	if !catExists {
		r.catIndex[d.Category] = append(catList, d.ID)
	}
}

func removeIDFromSlice(ids []int32, target int32) []int32 {
	out := ids[:0]
	for _, id := range ids {
		if id != target {
			out = append(out, id)
		}
	}
	return out
}

// Get 按 ID 查找 NPC
func (r *Registry) Get(id int32) (*Definition, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	def, ok := r.npcs[id]
	return def, ok
}

// GetByMap 获取指定地图上的全部 NPC
func (r *Registry) GetByMap(mapID int32) []*Definition {
	r.mu.RLock()
	defer r.mu.RUnlock()

	ids, ok := r.mapIndex[mapID]
	if !ok {
		return nil
	}

	result := make([]*Definition, 0, len(ids))
	for _, id := range ids {
		if def, found := r.npcs[id]; found {
			result = append(result, def)
		}
	}
	return result
}

// GetByCategory 获取指定分类下的全部 NPC
func (r *Registry) GetByCategory(cat Category) []*Definition {
	r.mu.RLock()
	defer r.mu.RUnlock()

	ids, ok := r.catIndex[cat]
	if !ok {
		return nil
	}

	result := make([]*Definition, 0, len(ids))
	for _, id := range ids {
		if def, found := r.npcs[id]; found {
			result = append(result, def)
		}
	}
	return result
}

// GetMapSpecs 获取地图层使用的精简 NPC 列表
func (r *Registry) GetMapSpecs(mapID int32) []MapNPCSpec {
	defs := r.GetByMap(mapID)
	if len(defs) == 0 {
		return nil
	}

	specs := make([]MapNPCSpec, 0, len(defs))
	for _, def := range defs {
		specs = append(specs, def.ToMapNPCSpec())
	}
	return specs
}

// All 返回按 ID 升序排列的全部 NPC
func (r *Registry) All() []*Definition {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*Definition, 0, len(r.npcs))
	for _, def := range r.npcs {
		result = append(result, def)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})
	return result
}

func init() {
	for _, def := range ChanganNPCDefinitions {
		globalRegistry.Register(def)
	}
	for _, def := range WestChanganNPCDefinitions {
		globalRegistry.Register(def)
	}
	globalRegistry.Register(CrystalMallDefinition)
	for _, def := range VipVirtualShopDefinitions {
		globalRegistry.Register(def)
	}
}

// Register 向全局注册表添加或更新 NPC
func Register(d Definition) {
	globalRegistry.Register(d)
}

// GetNPC 从全局注册表按 ID 查找 NPC
func GetNPC(id int32) (*Definition, bool) {
	return globalRegistry.Get(id)
}

// GetNPCsByMap 获取指定地图上的全部 NPC
func GetNPCsByMap(mapID int32) []*Definition {
	return globalRegistry.GetByMap(mapID)
}

// GetNPCsByCategory 获取指定分类下的全部 NPC
func GetNPCsByCategory(cat Category) []*Definition {
	return globalRegistry.GetByCategory(cat)
}

// GetMapSpecs 获取指定地图的精简 NPC 列表
func GetMapSpecs(mapID int32) []MapNPCSpec {
	return globalRegistry.GetMapSpecs(mapID)
}

// GetAllNPCs 获取全局注册的全部 NPC
func GetAllNPCs() []*Definition {
	return globalRegistry.All()
}
