package tower

import (
	"sync"
	"time"

	"tw_wind/lib/fuben"
	tw_map "tw_wind/lib/map"
)

// Manager 并发安全管理所有活跃玲珑妖塔层实例与巡逻状态
type Manager struct {
	mu         sync.Mutex
	instances  map[int32]*FloorInstance
	teamActive map[int32]int32
}

// NewManager 创建妖塔实例管理器
func NewManager() *Manager {
	return &Manager{
		instances:  make(map[int32]*FloorInstance),
		teamActive: make(map[int32]int32),
	}
}

func stopInstanceLocked(inst *FloorInstance) {
	if inst == nil || inst.stopped {
		return
	}
	inst.stopped = true
	if inst.stopCh != nil {
		close(inst.stopCh)
	}
}

func absCoordDelta(v int16) int16 {
	if v < 0 {
		return -v
	}
	return v
}

func remainingCountsLocked(inst *FloorInstance) (mobs int, bosses int) {
	if inst == nil {
		return 0, 0
	}
	for _, ent := range inst.Entities {
		if ent == nil || ent.Defeated {
			continue
		}
		switch ent.Kind {
		case MonsterMinion:
			mobs++
		case MonsterAttackBoss, MonsterDefenseBoss:
			bosses++
		}
	}
	return mobs, bosses
}

func entityOccupiedLocked(inst *FloorInstance, skipID int32, x, y int16) bool {
	for id, ent := range inst.Entities {
		if id == skipID || ent == nil || ent.Defeated {
			continue
		}
		if ent.X == x && ent.Y == y {
			return true
		}
	}
	return false
}

// Reset 停止所有巡逻循环并清空实例表，返回需从地图表注销的地图编号列表
func (m *Manager) Reset() []int32 {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	mapIDs := make([]int32, 0, len(m.instances))
	for mapID, inst := range m.instances {
		stopInstanceLocked(inst)
		mapIDs = append(mapIDs, mapID)
	}
	m.instances = make(map[int32]*FloorInstance)
	m.teamActive = make(map[int32]int32)
	return mapIDs
}

// CreateFloorInstance 通过公共副本编号分配器创建指定塔层实例，如传入 onTick 则启动巡逻协程
func (m *Manager) CreateFloorInstance(teamID, leaderID, floor int32, onTick func(mapID int32) bool, avgLevel ...int16) *FloorInstance {
	if floor < 1 {
		floor = 1
	}
	avg := normalizeAvgLevel(avgLevel...)
	mapID := fuben.AllocInstanceMapID()

	npcBase := EntityIDBase(mapID)
	mobBase := MobEntityIDBase(mapID)
	scene := NewFloorMap(mapID, floor)
	entities, order := BuildFloorEntities(floor, npcBase, mobBase)
	// 将土地公、妖王与巡逻小鬼火统一注册进 scene.NPCs（土地公位于首项，避免客户端巡逻循环跳过 index 0）
	for _, id := range order {
		ent := entities[id]
		interactionType := int16(3)
		wanderRadius := int32(0)
		if ent.Kind == MonsterMinion {
			interactionType = MobWanderInteractionType
			wanderRadius = MobWanderRadius
		}
		scene.AddNPC(tw_map.MapNPC{
			ID:              ent.ID,
			Name:            ent.Name,
			ModelID:         ent.MapModelID,
			X:               ent.X,
			Y:               ent.Y,
			InteractionType: interactionType,
			WanderRadius:    wanderRadius,
		})
	}

	inst := &FloorInstance{
		MapID:      mapID,
		Floor:      floor,
		TeamID:     teamID,
		LeaderID:   leaderID,
		AvgLevel:   avg,
		EarthGodID: npcBase,
		Scene:      scene,
		Entities:   entities,
		Order:      order,
		stopCh:     make(chan struct{}),
	}

	m.mu.Lock()
	m.instances[mapID] = inst
	if teamID > 0 {
		m.teamActive[teamID] = mapID
	}
	m.mu.Unlock()

	if onTick != nil {
		go runWanderLoop(inst, onTick)
	}
	return inst
}

// StartWander 为已创建且尚未启动的塔层实例开启巡逻协程
func (m *Manager) StartWander(mapID int32, onTick func(mapID int32) bool) {
	if m == nil || onTick == nil || !fuben.IsFubenMapID(mapID) {
		return
	}
	m.mu.Lock()
	inst, ok := m.instances[mapID]
	if !ok || inst == nil || inst.stopped {
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()
	go runWanderLoop(inst, onTick)
}

func runWanderLoop(inst *FloorInstance, onTick func(mapID int32) bool) {
	ticker := time.NewTicker(GetWanderInterval())
	defer ticker.Stop()

	for {
		select {
		case <-inst.stopCh:
			return
		case <-ticker.C:
			if !onTick(inst.MapID) {
				return
			}
		}
	}
}

// DestroyInstance 停止指定塔层巡逻并移除实例记录
func (m *Manager) DestroyInstance(mapID int32) bool {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	inst, ok := m.instances[mapID]
	if !ok {
		return false
	}
	stopInstanceLocked(inst)
	delete(m.instances, mapID)
	if inst.TeamID > 0 && m.teamActive[inst.TeamID] == mapID {
		delete(m.teamActive, inst.TeamID)
	}
	return true
}

// GetInstance 获取指定地图编号对应的塔层实例
func (m *Manager) GetInstance(mapID int32) (*FloorInstance, bool) {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[mapID]
	return inst, ok
}

// GetInstanceFloor 返回指定塔层实例的层数
func (m *Manager) GetInstanceFloor(mapID int32) (int32, bool) {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return 0, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[mapID]
	if !ok || inst == nil {
		return 0, false
	}
	return inst.Floor, true
}

// GetInstanceAvgLevel 返回指定塔层实例记录的队伍平均等级
func (m *Manager) GetInstanceAvgLevel(mapID int32) int16 {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return DefaultAvgLevel
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[mapID]
	if !ok || inst == nil || inst.AvgLevel <= 0 {
		return DefaultAvgLevel
	}
	return inst.AvgLevel
}

// TeamActiveMapID 返回指定队伍当前所在的塔层地图编号
func (m *Manager) TeamActiveMapID(teamID int32) int32 {
	if m == nil || teamID <= 0 {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.teamActive[teamID]
}

// RemainingCounts 返回指定塔层剩余未击败的小怪队数与大怪数量
func (m *Manager) RemainingCounts(mapID int32) (mobs int, bosses int, floor int32, ok bool) {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return 0, 0, 0, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, exists := m.instances[mapID]
	if !exists || inst == nil {
		return 0, 0, 0, false
	}
	mobs, bosses = remainingCountsLocked(inst)
	return mobs, bosses, inst.Floor, true
}

// GetEntitySnapshot 返回指定塔层存活实体的只读副本
func (m *Manager) GetEntitySnapshot(mapID, entityID int32) (Entity, int32, bool) {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return Entity{}, 0, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[mapID]
	if !ok || inst == nil {
		return Entity{}, 0, false
	}
	ent, exists := inst.Entities[entityID]
	if !exists || ent == nil || ent.Defeated {
		return Entity{}, 0, false
	}
	return *ent, inst.Floor, true
}

// TryLockEntityForBattle 原子检查并锁定塔层内可战斗实体
func (m *Manager) TryLockEntityForBattle(mapID, entityID int32) (Entity, int32, bool) {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return Entity{}, 0, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[mapID]
	if !ok || inst == nil || inst.stopped {
		return Entity{}, 0, false
	}
	ent, exists := inst.Entities[entityID]
	if !exists || ent == nil || ent.Defeated || ent.InBattle {
		return Entity{}, 0, false
	}
	if ent.Kind != MonsterAttackBoss && ent.Kind != MonsterDefenseBoss && ent.Kind != MonsterMinion {
		return Entity{}, 0, false
	}
	ent.InBattle = true
	return *ent, inst.Floor, true
}

// ReleaseEntityBattleLock 释放指定塔层实体的战斗锁
func (m *Manager) ReleaseEntityBattleLock(mapID, entityID int32) {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if inst, ok := m.instances[mapID]; ok && inst != nil {
		if ent, exists := inst.Entities[entityID]; exists && ent != nil {
			ent.InBattle = false
		}
	}
}

// ListAliveWanderingMobs 返回指定塔层所有存活的巡逻小鬼火快照与当前层数
func (m *Manager) ListAliveWanderingMobs(mapID int32) ([]Entity, int32) {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return nil, 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[mapID]
	if !ok || inst == nil || inst.stopped {
		return nil, 0
	}
	out := make([]Entity, 0, len(mobTemplatesByStyle[0]))
	for _, id := range inst.Order {
		ent := inst.Entities[id]
		if ent == nil || ent.Kind != MonsterMinion || ent.Defeated {
			continue
		}
		out = append(out, *ent)
	}
	return out, inst.Floor
}

// StepWander 驱动塔层内所有存活且未交战的巡逻小鬼火沿往返路径来回移动一步，并判定是否触碰队长
func (m *Manager) StepWander(
	mapID int32,
	leaderQuery func(leaderID int32) (onMap bool, x, y int16),
) (moves []fuben.MoveEvent, aggroLeaderID int32, aggroMobID int32, active bool) {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return nil, 0, 0, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	inst, ok := m.instances[mapID]
	if !ok || inst == nil || inst.stopped {
		return nil, 0, 0, false
	}

	leaderID := inst.LeaderID
	var leaderOnMap bool
	var leaderX, leaderY int16
	if leaderQuery != nil && leaderID > 0 {
		leaderOnMap, leaderX, leaderY = leaderQuery(leaderID)
	}

	for _, id := range inst.Order {
		ent := inst.Entities[id]
		if ent == nil || ent.Kind != MonsterMinion || ent.Defeated || ent.InBattle {
			continue
		}
		if len(ent.PatrolPath) >= 2 {
			if ent.PatrolDir == 0 {
				ent.PatrolDir = 1
			}
			nextIdx := ent.PatrolIndex + ent.PatrolDir
			if nextIdx >= len(ent.PatrolPath) || nextIdx < 0 {
				ent.PatrolDir = -ent.PatrolDir
				nextIdx = ent.PatrolIndex + ent.PatrolDir
			}
			nx, ny := ent.PatrolPath[nextIdx][0], ent.PatrolPath[nextIdx][1]
			if inst.Scene.IsObstacle(nx, ny) || entityOccupiedLocked(inst, ent.ID, nx, ny) {
				ent.PatrolDir = -ent.PatrolDir
				altIdx := ent.PatrolIndex + ent.PatrolDir
				if altIdx >= 0 && altIdx < len(ent.PatrolPath) {
					ax, ay := ent.PatrolPath[altIdx][0], ent.PatrolPath[altIdx][1]
					if !inst.Scene.IsObstacle(ax, ay) && !entityOccupiedLocked(inst, ent.ID, ax, ay) {
						ent.PatrolIndex = altIdx
						ent.X = ax
						ent.Y = ay
						moves = append(moves, fuben.MoveEvent{EntityID: ent.ID, X: ax, Y: ay})
					}
				}
			} else {
				ent.PatrolIndex = nextIdx
				ent.X = nx
				ent.Y = ny
				moves = append(moves, fuben.MoveEvent{EntityID: ent.ID, X: nx, Y: ny})
			}
		}
		if leaderOnMap && aggroMobID == 0 &&
			absCoordDelta(leaderX-ent.X) <= MobEncounterRange &&
			absCoordDelta(leaderY-ent.Y) <= MobEncounterRange {
			aggroLeaderID = leaderID
			aggroMobID = ent.ID
		}
	}
	return moves, aggroLeaderID, aggroMobID, true
}

// FindAggroMob 查找指定坐标遭遇半径内的存活未交战巡逻小鬼火编号
func (m *Manager) FindAggroMob(mapID int32, x, y int16) int32 {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	inst, ok := m.instances[mapID]
	if !ok || inst == nil || inst.stopped {
		return 0
	}
	for _, id := range inst.Order {
		ent := inst.Entities[id]
		if ent == nil || ent.Kind != MonsterMinion || ent.Defeated || ent.InBattle {
			continue
		}
		if absCoordDelta(x-ent.X) <= MobEncounterRange && absCoordDelta(y-ent.Y) <= MobEncounterRange {
			return ent.ID
		}
	}
	return 0
}

// FinishBattleState 更新实体交战状态与击败标记，大怪胜利时同步从静态 NPC 列表移除
func (m *Manager) FinishBattleState(mapID, entityID int32, victory bool) fuben.BattleResult {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return fuben.BattleResult{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	inst, ok := m.instances[mapID]
	if !ok || inst == nil {
		return fuben.BattleResult{}
	}
	ent, exists := inst.Entities[entityID]
	if !exists || ent == nil {
		return fuben.BattleResult{}
	}
	ent.InBattle = false
	res := fuben.BattleResult{Valid: true}
	if victory {
		ent.Defeated = true
		res.DefeatedName = ent.Name
		inst.Scene.RemoveNPC(ent.ID)
		res.RemainingMobs, res.RemainingBosses = remainingCountsLocked(inst)
		res.ClearedAll = res.RemainingMobs == 0 && res.RemainingBosses == 0
	}
	return res
}

// UpdateLeaderOnMaps 对匹配条件的活跃实例更新队长编号并返回受影响地图编号
func (m *Manager) UpdateLeaderOnMaps(matchMap func(mapID int32) bool, newLeader int32) []int32 {
	if m == nil || matchMap == nil || newLeader <= 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	var affected []int32
	for _, inst := range m.instances {
		if matchMap(inst.MapID) {
			inst.LeaderID = newLeader
			affected = append(affected, inst.MapID)
		}
	}
	return affected
}
