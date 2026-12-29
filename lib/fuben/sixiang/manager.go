package sixiang

import (
	"fmt"
	"sync"

	"tw_wind/lib/fuben"
	tw_map "tw_wind/lib/map"
)

// BattleFinishResult 战斗结算回写太虚四象阵实例后的状态摘要
type BattleFinishResult struct {
	Valid              bool
	DefeatedKind       EntityKind
	DefeatedName       string
	TriggeredBlessing  bool
	RemainingSeals     int
	BossDefeated       bool
	BossClearedSeals   int
	HeartDemonUnlocked bool
	SpawnedNPCs        []tw_map.MapNPC
}

// BlessingResult 选择灵坛天机赐福后的最新叠加状态
type BlessingResult struct {
	Choice      BlessingKind
	HealStacks  int
	FuryStacks  int
	GreedStacks int
}

// ChestClaimResult 开启太虚灵匣的计算结果
type ChestClaimResult struct {
	Count    int32
	CritMult int
}

// InstanceSnapshot 用于面板文案展示的实例只读快照
type InstanceSnapshot struct {
	MapID             int32
	LeaderID          int32
	ActiveSeals       []EntityKind
	HealStacks        int
	FuryStacks        int
	GreedStacks       int
	PendingBlessings  int
	BossDefeated      bool
	BossClearedSeals  int
	HeartDemonSpawned bool
}

// Manager 并发安全管理所有活跃太虚四象阵副本实例
type Manager struct {
	mu         sync.Mutex
	instances  map[int32]*Instance
	teamActive map[int32]int32
}

// NewManager 创建太虚四象阵实例管理器
func NewManager() *Manager {
	return &Manager{
		instances:  make(map[int32]*Instance),
		teamActive: make(map[int32]int32),
	}
}

// Reset 清空所有实例并返回需要从全局地图注销的地图编号列表
func (m *Manager) Reset() []int32 {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	mapIDs := make([]int32, 0, len(m.instances))
	for id := range m.instances {
		mapIDs = append(mapIDs, id)
	}
	m.instances = make(map[int32]*Instance)
	m.teamActive = make(map[int32]int32)
	return mapIDs
}

func entityToMapNPC(ent *Entity) tw_map.MapNPC {
	return tw_map.MapNPC{
		ID:              ent.ID,
		Name:            ent.Name,
		ModelID:         ent.MapModelID,
		X:               ent.X,
		Y:               ent.Y,
		InteractionType: 3,
	}
}

// CreateInstance 为指定队伍创建一座全新的太虚四象阵实例
func (m *Manager) CreateInstance(teamID, leaderID int32, avgLevel ...int16) *Instance {
	avg := normalizeAvgLevel(avgLevel...)
	mapID := fuben.AllocInstanceMapID()
	idBase := EntityIDBase(mapID)
	scene := tw_map.NewSixiangMap(mapID)
	entities, order := BuildInitialEntities(idBase)
	for _, id := range order {
		if ent := entities[id]; ent != nil {
			scene.AddNPC(entityToMapNPC(ent))
		}
	}

	inst := &Instance{
		MapID:        mapID,
		TeamID:       teamID,
		LeaderID:     leaderID,
		AvgLevel:     avg,
		Scene:        scene,
		Entities:     entities,
		Order:        order,
		ClaimedChest: make(map[int32]bool),
	}

	m.mu.Lock()
	m.instances[mapID] = inst
	if teamID > 0 {
		m.teamActive[teamID] = mapID
	}
	m.mu.Unlock()
	return inst
}

// HasInstance 判断地图编号是否属于活跃太虚四象阵实例
func (m *Manager) HasInstance(mapID int32) bool {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.instances[mapID]
	return ok
}

// GetInstance 获取指定地图的实例引用
func (m *Manager) GetInstance(mapID int32) (*Instance, bool) {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[mapID]
	return inst, ok
}

// TeamActiveMapID 返回指定队伍当前活跃的太虚四象阵地图编号
func (m *Manager) TeamActiveMapID(teamID int32) int32 {
	if m == nil || teamID <= 0 {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.teamActive[teamID]
}

// DestroyInstance 销毁指定太虚四象阵实例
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
	delete(m.instances, mapID)
	if inst != nil && inst.TeamID > 0 && m.teamActive[inst.TeamID] == mapID {
		delete(m.teamActive, inst.TeamID)
	}
	return true
}

// SnapshotInstance 返回实例当前状态的并发安全只读快照
func (m *Manager) SnapshotInstance(mapID int32) (InstanceSnapshot, bool) {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return InstanceSnapshot{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[mapID]
	if !ok || inst == nil {
		return InstanceSnapshot{}, false
	}
	return InstanceSnapshot{
		MapID:             inst.MapID,
		LeaderID:          inst.LeaderID,
		ActiveSeals:       inst.ActiveSeals(),
		HealStacks:        inst.HealStacks,
		FuryStacks:        inst.FuryStacks,
		GreedStacks:       inst.GreedStacks,
		PendingBlessings:  inst.PendingBlessings,
		BossDefeated:      inst.BossDefeated,
		BossClearedSeals:  inst.BossClearedSeals,
		HeartDemonSpawned: inst.HeartDemonSpawned,
	}, true
}

// GetEntitySnapshot 获取阵内指定存活实体的副本与实例快照
func (m *Manager) GetEntitySnapshot(mapID, entityID int32) (Entity, InstanceSnapshot, bool) {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return Entity{}, InstanceSnapshot{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[mapID]
	if !ok || inst == nil {
		return Entity{}, InstanceSnapshot{}, false
	}
	ent := inst.Entities[entityID]
	if ent == nil || ent.Defeated {
		return Entity{}, InstanceSnapshot{}, false
	}
	snap := InstanceSnapshot{
		MapID:             inst.MapID,
		LeaderID:          inst.LeaderID,
		ActiveSeals:       inst.ActiveSeals(),
		HealStacks:        inst.HealStacks,
		FuryStacks:        inst.FuryStacks,
		GreedStacks:       inst.GreedStacks,
		PendingBlessings:  inst.PendingBlessings,
		BossDefeated:      inst.BossDefeated,
		BossClearedSeals:  inst.BossClearedSeals,
		HeartDemonSpawned: inst.HeartDemonSpawned,
	}
	return *ent, snap, true
}

// TryLockEntityForBattle 原子锁定可战斗实体并生成当场敌方阵容与掉落快照参数
func (m *Manager) TryLockEntityForBattle(mapID, entityID int32, unitIDBase int32) (entCopy Entity, specs []fuben.EnemySpec, remainingSeals int, greedStacks int, avgLevel int16, ok bool) {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return Entity{}, nil, 0, 0, 0, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, exists := m.instances[mapID]
	if !exists || inst == nil {
		return Entity{}, nil, 0, 0, 0, false
	}
	ent := inst.Entities[entityID]
	if ent == nil || ent.Defeated || ent.InBattle {
		return Entity{}, nil, 0, 0, 0, false
	}
	if ent.Kind == EntityGuide || ent.Kind == EntityChest {
		return Entity{}, nil, 0, 0, 0, false
	}
	ent.InBattle = true
	entCopy = *ent
	remainingSeals = len(inst.ActiveSeals())
	greedStacks = inst.GreedStacks
	avgLevel = inst.AvgLevel
	specs = BuildBattleSpecs(inst, ent, unitIDBase)
	return entCopy, specs, remainingSeals, greedStacks, avgLevel, true
}

// ReleaseEntityBattleLock 释放实体的战斗锁定状态
func (m *Manager) ReleaseEntityBattleLock(mapID, entityID int32) {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[mapID]
	if !ok || inst == nil {
		return
	}
	if ent := inst.Entities[entityID]; ent != nil {
		ent.InBattle = false
	}
}

// FinishBattleState 回写战斗结果并在击败九天幻尊后生成太虚灵匣及满足条件时的太虚心魔
func (m *Manager) FinishBattleState(mapID, entityID int32, victory bool) BattleFinishResult {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return BattleFinishResult{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[mapID]
	if !ok || inst == nil {
		return BattleFinishResult{}
	}
	ent := inst.Entities[entityID]
	if ent == nil {
		return BattleFinishResult{}
	}
	ent.InBattle = false
	if !victory {
		return BattleFinishResult{
			Valid:          true,
			DefeatedKind:   ent.Kind,
			DefeatedName:   ent.Name,
			RemainingSeals: len(inst.ActiveSeals()),
		}
	}
	if ent.Defeated {
		return BattleFinishResult{}
	}

	ent.Defeated = true
	if inst.Scene != nil {
		inst.Scene.RemoveNPC(ent.ID)
	}

	res := BattleFinishResult{
		Valid:          true,
		DefeatedKind:   ent.Kind,
		DefeatedName:   ent.Name,
		RemainingSeals: len(inst.ActiveSeals()),
	}

	if ent.Kind.IsGuardian() {
		inst.PendingBlessings++
		res.TriggeredBlessing = true
		return res
	}

	if ent.Kind == EntityFinalBoss {
		remaining := len(inst.ActiveSeals())
		inst.BossDefeated = true
		inst.BossClearedSeals = remaining
		res.BossDefeated = true
		res.BossClearedSeals = remaining

		idBase := EntityIDBase(inst.MapID)
		chest := &Entity{
			ID:            idBase + int32(EntityChest),
			Kind:          EntityChest,
			Name:          "太虚灵匣",
			Title:         "秘境宝匣",
			MapModelID:    chestModelID,
			BattleModelID: chestModelID,
			X:             tw_map.SixiangChestX,
			Y:             tw_map.SixiangChestY,
		}
		inst.Entities[chest.ID] = chest
		inst.Order = append(inst.Order, chest.ID)
		npcChest := entityToMapNPC(chest)
		if inst.Scene != nil {
			inst.Scene.AddNPC(npcChest)
		}
		res.SpawnedNPCs = append(res.SpawnedNPCs, npcChest)

		if (remaining >= 2 || inst.GreedStacks >= 2) && !inst.HeartDemonSpawned {
			inst.HeartDemonSpawned = true
			demon := &Entity{
				ID:            idBase + int32(EntityHeartDemon),
				Kind:          EntityHeartDemon,
				Name:          "太虚心魔",
				Title:         "隐藏魔影",
				MapModelID:    heartDemonModelID,
				BattleModelID: heartDemonBattle,
				X:             tw_map.SixiangHeartDemonX,
				Y:             tw_map.SixiangHeartDemonY,
			}
			inst.Entities[demon.ID] = demon
			inst.Order = append(inst.Order, demon.ID)
			npcDemon := entityToMapNPC(demon)
			if inst.Scene != nil {
				inst.Scene.AddNPC(npcDemon)
			}
			res.SpawnedNPCs = append(res.SpawnedNPCs, npcDemon)
			res.HeartDemonUnlocked = true
		}
	}
	return res
}

// ApplyBlessing 消费一次待选赐福次数并叠加对应灵坛天机效果
func (m *Manager) ApplyBlessing(mapID int32, choice BlessingKind) (BlessingResult, bool) {
	if m == nil || !fuben.IsFubenMapID(mapID) {
		return BlessingResult{}, false
	}
	if choice != BlessingHeal && choice != BlessingFury && choice != BlessingGreed {
		return BlessingResult{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[mapID]
	if !ok || inst == nil || inst.PendingBlessings <= 0 {
		return BlessingResult{}, false
	}
	inst.PendingBlessings--
	switch choice {
	case BlessingHeal:
		inst.HealStacks++
	case BlessingFury:
		inst.FuryStacks++
	case BlessingGreed:
		inst.GreedStacks++
	}
	return BlessingResult{
		Choice:      choice,
		HealStacks:  inst.HealStacks,
		FuryStacks:  inst.FuryStacks,
		GreedStacks: inst.GreedStacks,
	}, true
}

// ClaimChest 为角色标记并抽取一次太虚灵匣奖励（若背包空间不足可调用 UnclaimChest 回滚）
func (m *Manager) ClaimChest(mapID, charID int32) (ChestClaimResult, error) {
	if m == nil || !fuben.IsFubenMapID(mapID) || charID <= 0 {
		return ChestClaimResult{}, fmt.Errorf("灵匣不存在")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[mapID]
	if !ok || inst == nil || !inst.BossDefeated {
		return ChestClaimResult{}, fmt.Errorf("太虚灵匣尚未显现")
	}
	if inst.ClaimedChest == nil {
		inst.ClaimedChest = make(map[int32]bool)
	}
	if inst.ClaimedChest[charID] {
		return ChestClaimResult{}, fmt.Errorf("已开启过此处的太虚灵匣")
	}
	inst.ClaimedChest[charID] = true
	cnt, critMult := RollChestDrops(inst.GreedStacks)
	return ChestClaimResult{Count: cnt, CritMult: critMult}, nil
}

// UnclaimChest 在角色背包已满发放失败时回滚太虚灵匣领取状态
func (m *Manager) UnclaimChest(mapID, charID int32) {
	if m == nil || !fuben.IsFubenMapID(mapID) || charID <= 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.instances[mapID]
	if !ok || inst == nil || inst.ClaimedChest == nil {
		return
	}
	delete(inst.ClaimedChest, charID)
}

// UpdateLeaderOnMaps 在队伍队长变更时同步刷新匹配地图的队长编号
func (m *Manager) UpdateLeaderOnMaps(match func(mapID int32) bool, newLeader int32) []int32 {
	if m == nil || match == nil || newLeader <= 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	affected := make([]int32, 0)
	for mapID, inst := range m.instances {
		if inst != nil && match(mapID) {
			inst.LeaderID = newLeader
			affected = append(affected, mapID)
		}
	}
	return affected
}
