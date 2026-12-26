package tower

import (
	"fmt"
	"math"
	"math/rand"
	"sync"
	"time"

	"tw_wind/config"
	"tw_wind/lib/fabao"
	"tw_wind/lib/fuben"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/npc"
)

const (
	// FubenID 玲珑妖塔在副本目录中的唯一标识
	FubenID = "linglong_tower"
	// FubenName 玲珑妖塔中文名称
	FubenName = "玲珑妖塔"
	// EntryNPCID 长安城入口 NPC 编号
	EntryNPCID int32 = npc.LiJingTowerNPCID
	// MinTeamMembers 玲珑妖塔最低入场队伍人数
	MinTeamMembers = 1

	// EarthGodNPCID 默认土地公 NPC 编号
	EarthGodNPCID int32 = 88000
	// BossIDBase 默认妖王编号起始值
	BossIDBase int32 = 88101
	// MobIDBase 默认巡逻随从编号起始值
	MobIDBase int32 = 88201

	// MinionName 地图巡逻与战斗随从的统一名称
	MinionName = "随从"
	// EarthGodName 每层土地公名称
	EarthGodName = "土地公"

	// MobMapModelID 巡逻小鬼火地图模型编号
	MobMapModelID int32 = 310001
	// MobBattleModelID 巡逻小鬼火战斗模型编号
	MobBattleModelID int32 = 310001
	// MobWanderInteractionType 客户端原生巡逻怪交互类型（200/201 启用客户端自主巡逻与点击开战）
	MobWanderInteractionType int16 = 201
	// MobWanderRadius 客户端原生巡逻怪围绕出生点的巡逻半径
	MobWanderRadius int32 = 3
	// MobEncounterRange 触发遭遇战的切比雪夫距离阈值
	MobEncounterRange int16 = 2

	earthGodModelID  int32 = 430207
	defaultBossModel int32 = 100411

	// DefaultAvgLevel 未传入队伍平均等级时的参考等级
	DefaultAvgLevel int16 = 20

	// 妖王轮换技能名称
	BossSkillSplitSky     = "妖塔裂空斩"
	BossSkillScorchAll    = "焚天灭世焰"
	BossSkillSoulThunder  = "九霄灭魂雷"
	BossSkillEarthShatter = "镇狱崩山击"

	npcEntityIDStart    int32   = 180000
	npcEntityIDStride   int32   = 10
	npcEntityIDWrap     int32   = 10000
	bossIDOffset        int32   = 1
	mobIDOffset         int32   = 5
	bossSkillCastChance float64 = 0.50
)

func registerBossSkills() {
	config.RegisterSkillLogicByName(BossSkillSplitSky, &config.SkillLogic{
		Sect:        "妖塔",
		Name:        BossSkillSplitSky,
		Scope:       config.SkillScopeEnemy,
		TargetMode:  config.SkillTargetMulti,
		TargetCount: 5,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypePhysicalDamage,
			BaseAmount:   200,
			AttackRate:   1.15,
			LevelScaling: 25,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionCast,
			TargetEffect: config.VisualFlySwords,
		},
	})
	config.RegisterSkillLogicByName(BossSkillScorchAll, &config.SkillLogic{
		Sect:        "妖塔",
		Name:        BossSkillScorchAll,
		Scope:       config.SkillScopeEnemy,
		TargetMode:  config.SkillTargetAll,
		TargetCount: 10,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypeMagicalDamage,
			BaseAmount:   220,
			AttackRate:   1.05,
			LevelScaling: 25,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionCast,
			TargetEffect: config.VisualFirePillars,
		},
	})
	config.RegisterSkillLogicByName(BossSkillSoulThunder, &config.SkillLogic{
		Sect:        "妖塔",
		Name:        BossSkillSoulThunder,
		Scope:       config.SkillScopeEnemy,
		TargetMode:  config.SkillTargetMulti,
		TargetCount: 5,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypeMagicalDamage,
			BaseAmount:   220,
			AttackRate:   1.20,
			LevelScaling: 25,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionCast,
			TargetEffect: config.VisualLightning,
		},
	})
	config.RegisterSkillLogicByName(BossSkillEarthShatter, &config.SkillLogic{
		Sect:        "妖塔",
		Name:        BossSkillEarthShatter,
		Scope:       config.SkillScopeEnemy,
		TargetMode:  config.SkillTargetAll,
		TargetCount: 10,
		Formula: config.SkillFormula{
			EffectType:   config.EffectTypePhysicalDamage,
			BaseAmount:   200,
			AttackRate:   1.00,
			LevelScaling: 20,
			Variance:     0.05,
			CanCrit:      true,
		},
		Visuals: config.SkillVisuals{
			ActionType:   config.SkillMotionCast,
			TargetEffect: config.VisualBoulders,
		},
	})
}

func normalizeAvgLevel(avgLevel ...int16) int16 {
	if len(avgLevel) == 0 || avgLevel[0] <= 0 {
		return DefaultAvgLevel
	}
	if avgLevel[0] > 120 {
		return 120
	}
	return avgLevel[0]
}

// EntityIDBase 按副本实例地图编号计算该层 NPC 实体编号起始值（180000..279999，符合客户端 NPC 消隐区间）
func EntityIDBase(mapID int32) int32 {
	offset := mapID - fuben.InstanceMapIDBase
	if offset < 1 {
		offset = 1
	}
	slot := (offset - 1) % npcEntityIDWrap
	return npcEntityIDStart + slot*npcEntityIDStride
}

// MobEntityIDBase 按副本实例地图编号计算该层巡逻随从编号起始值（紧随土地公与妖王之后，落在客户端 NPC 消隐区间 [1,299999] 内）
func MobEntityIDBase(mapID int32) int32 {
	return EntityIDBase(mapID) + mobIDOffset
}

func init() {
	fuben.Register(fuben.Meta{
		ID:             FubenID,
		Name:           FubenName,
		EntryNPCID:     EntryNPCID,
		MinTeamMembers: MinTeamMembers,
		Description:    "无限高塔组队试炼副本，每层驻有土地公、巡逻随从与镇层妖王。",
	})
	registerBossSkills()
}

// MonsterKind 塔内实体类型
type MonsterKind int8

const (
	MonsterEarthGod    MonsterKind = 0 // 土地公
	MonsterAttackBoss  MonsterKind = 1 // 偏攻型妖王
	MonsterDefenseBoss MonsterKind = 2 // 偏防型妖王
	MonsterMinion      MonsterKind = 3 // 随从
)

// FloorStats 指定塔层的怪物基准属性
type FloorStats struct {
	Floor       int32
	AvgLevel    int16
	Level       int16
	BossHP      int32
	MinionHP    int32
	HighAtk     int32 // 偏攻型妖王攻击
	LowAtk      int32 // 偏防型妖王攻击
	MinionAtk   int32 // 随从攻击
	HighDef     int32 // 偏防型妖王防御
	LowDef      int32 // 偏攻型妖王与随从防御
	BossSpeed   int16
	MinionSpeed int16
}

// Entity 塔层内单个动态实体（土地公、站桩大怪或巡逻小怪）
type Entity struct {
	ID            int32
	Kind          MonsterKind
	Name          string
	Title         string
	MapModelID    int32
	BattleModelID int32
	X             int16
	Y             int16
	PatrolMinX    int16
	PatrolMaxX    int16
	PatrolMinY    int16
	PatrolMaxY    int16
	PatrolPath    [][2]int16 // 定向往返巡逻路径点序列
	PatrolIndex   int        // 当前所在路径点下标
	PatrolDir     int        // 行进方向：1 正向，-1 反向
	Defeated      bool
	InBattle      bool
}

// FloorInstance 单支队伍独占的某层妖塔实例
type FloorInstance struct {
	MapID      int32
	Floor      int32
	TeamID     int32
	LeaderID   int32
	AvgLevel   int16
	EarthGodID int32
	Scene      *tw_map.MapScene
	Entities   map[int32]*Entity
	Order      []int32
	stopCh     chan struct{}
	stopped    bool
}

// BossIDs 按实体顺序返回当前塔层所有站桩大怪编号
func (inst *FloorInstance) BossIDs() []int32 {
	if inst == nil {
		return nil
	}
	ids := make([]int32, 0, len(bossTemplatesByStyle[0]))
	for _, id := range inst.Order {
		if ent := inst.Entities[id]; ent != nil && (ent.Kind == MonsterAttackBoss || ent.Kind == MonsterDefenseBoss) {
			ids = append(ids, id)
		}
	}
	return ids
}

// MobIDs 按实体顺序返回当前塔层所有巡逻随从编号
func (inst *FloorInstance) MobIDs() []int32 {
	if inst == nil {
		return nil
	}
	ids := make([]int32, 0, len(mobTemplatesByStyle[0]))
	for _, id := range inst.Order {
		if ent := inst.Entities[id]; ent != nil && ent.Kind == MonsterMinion {
			ids = append(ids, id)
		}
	}
	return ids
}

var attackBossNames = []string{
	"赤焰修罗", "破军魔将", "裂空剑妖", "血煞鬼王",
	"雷狱凶神", "焚天妖皇", "断魂罗刹", "九幽噬魔",
	"狂澜夜叉", "天煞孤狼", "灭世炎魔", "噬星妖尊",
}

var defenseBossNames = []string{
	"玄武石尊", "镇岳巨魔", "金刚护法", "磐石妖帅",
	"铁壁魔君", "玄甲神将", "不动明妖", "泰山傀儡",
	"厚土灵王", "铜墙魔尊", "镇塔石皇", "玄铁巨兽",
}

type bossTemplate struct {
	id            int32
	kind          MonsterKind
	x, y          int16
	mapModelID    int32
	battleModelID int32
	title         string
}

type mobTemplate struct {
	id            int32
	path          [][2]int16
	mapModelID    int32
	battleModelID int32
}

var bossTemplatesByStyle = [tw_map.TowerStyleCount][]bossTemplate{
	// 样式 0：玄水曲桥
	{
		{id: BossIDBase + 0, kind: MonsterAttackBoss, x: 24, y: 38, mapModelID: 430121, battleModelID: 100414, title: "镇塔凶煞"},
		{id: BossIDBase + 1, kind: MonsterDefenseBoss, x: 8, y: 29, mapModelID: 430321, battleModelID: 100413, title: "玄甲守尊"},
		{id: BossIDBase + 2, kind: MonsterAttackBoss, x: 23, y: 24, mapModelID: 430222, battleModelID: 100412, title: "破阵妖将"},
		{id: BossIDBase + 3, kind: MonsterDefenseBoss, x: 38, y: 15, mapModelID: 430203, battleModelID: 100411, title: "镇岳巨灵"},
	},
	// 样式 1：青岩回廊
	{
		{id: BossIDBase + 0, kind: MonsterAttackBoss, x: 38, y: 22, mapModelID: 430121, battleModelID: 100414, title: "镇塔凶煞"},
		{id: BossIDBase + 1, kind: MonsterDefenseBoss, x: 24, y: 15, mapModelID: 430321, battleModelID: 100413, title: "玄甲守尊"},
		{id: BossIDBase + 2, kind: MonsterAttackBoss, x: 24, y: 30, mapModelID: 430222, battleModelID: 100412, title: "破阵妖将"},
		{id: BossIDBase + 3, kind: MonsterDefenseBoss, x: 7, y: 22, mapModelID: 430203, battleModelID: 100411, title: "镇岳巨灵"},
	},
	// 样式 2：琉璃玄宫
	{
		{id: BossIDBase + 0, kind: MonsterAttackBoss, x: 20, y: 39, mapModelID: 430121, battleModelID: 100414, title: "镇塔凶煞"},
		{id: BossIDBase + 1, kind: MonsterDefenseBoss, x: 7, y: 25, mapModelID: 430321, battleModelID: 100413, title: "玄甲守尊"},
		{id: BossIDBase + 2, kind: MonsterAttackBoss, x: 26, y: 22, mapModelID: 430222, battleModelID: 100412, title: "破阵妖将"},
		{id: BossIDBase + 3, kind: MonsterDefenseBoss, x: 39, y: 16, mapModelID: 430203, battleModelID: 100411, title: "镇岳巨灵"},
	},
}

var mobTemplatesByStyle = [tw_map.TowerStyleCount][]mobTemplate{
	// 样式 0：玄水曲桥
	{
		{
			id:            MobIDBase + 0,
			path:          [][2]int16{{32, 37}, {31, 37}, {30, 37}, {29, 37}, {28, 37}, {27, 37}},
			mapModelID:    MobMapModelID,
			battleModelID: MobBattleModelID,
		},
		{
			id:            MobIDBase + 1,
			path:          [][2]int16{{19, 39}, {18, 39}, {17, 39}, {16, 39}, {15, 39}, {14, 39}},
			mapModelID:    MobMapModelID,
			battleModelID: MobBattleModelID,
		},
		{
			id:            MobIDBase + 2,
			path:          [][2]int16{{15, 23}, {16, 23}, {17, 23}, {18, 23}, {19, 23}, {20, 23}},
			mapModelID:    MobMapModelID,
			battleModelID: MobBattleModelID,
		},
		{
			id:            MobIDBase + 3,
			path:          [][2]int16{{27, 7}, {26, 7}, {25, 7}, {24, 7}, {23, 7}, {22, 7}},
			mapModelID:    MobMapModelID,
			battleModelID: MobBattleModelID,
		},
	},
	// 样式 1：青岩回廊
	{
		{
			id:            MobIDBase + 0,
			path:          [][2]int16{{37, 33}, {37, 32}, {37, 31}, {37, 30}, {37, 29}, {37, 28}},
			mapModelID:    MobMapModelID,
			battleModelID: MobBattleModelID,
		},
		{
			id:            MobIDBase + 1,
			path:          [][2]int16{{32, 8}, {31, 8}, {30, 8}, {29, 8}, {28, 8}},
			mapModelID:    MobMapModelID,
			battleModelID: MobBattleModelID,
		},
		{
			id:            MobIDBase + 2,
			path:          [][2]int16{{18, 38}, {17, 38}, {16, 38}, {15, 38}, {14, 38}},
			mapModelID:    MobMapModelID,
			battleModelID: MobBattleModelID,
		},
		{
			id:            MobIDBase + 3,
			path:          [][2]int16{{8, 17}, {8, 16}, {8, 15}, {8, 14}, {8, 13}},
			mapModelID:    MobMapModelID,
			battleModelID: MobBattleModelID,
		},
	},
	// 样式 2：琉璃玄宫
	{
		{
			id:            MobIDBase + 0,
			path:          [][2]int16{{31, 38}, {30, 38}, {29, 38}, {28, 38}, {27, 38}},
			mapModelID:    MobMapModelID,
			battleModelID: MobBattleModelID,
		},
		{
			id:            MobIDBase + 1,
			path:          [][2]int16{{13, 16}, {14, 16}, {15, 16}, {16, 16}, {17, 16}, {18, 16}},
			mapModelID:    MobMapModelID,
			battleModelID: MobBattleModelID,
		},
		{
			id:            MobIDBase + 2,
			path:          [][2]int16{{31, 28}, {32, 28}, {33, 28}, {34, 28}, {35, 28}},
			mapModelID:    MobMapModelID,
			battleModelID: MobBattleModelID,
		},
		{
			id:            MobIDBase + 3,
			path:          [][2]int16{{25, 7}, {24, 7}, {23, 7}, {22, 7}, {21, 7}},
			mapModelID:    MobMapModelID,
			battleModelID: MobBattleModelID,
		},
	},
}

var (
	randMu   sync.RWMutex
	randIntn = rand.Intn

	configMu       sync.RWMutex
	wanderInterval = 800 * time.Millisecond
)

// IsTowerMapID 判断地图编号是否属于副本实例段
func IsTowerMapID(mapID int32) bool {
	return tw_map.IsTowerMapID(mapID)
}

// FloorMapName 返回指定塔层的展示名称
func FloorMapName(floor int32) string {
	return tw_map.TowerFloorMapName(floor)
}

// NewFloorMap 构建单层玲珑妖塔场景地图
func NewFloorMap(mapID int32, floor int32) *tw_map.MapScene {
	return tw_map.NewTowerFloorMap(mapID, floor)
}

// SetRandIntnForTest 替换妖塔随从人数与巡逻随机源并返回恢复函数
func SetRandIntnForTest(fn func(int) int) func() {
	randMu.Lock()
	prev := randIntn
	if fn != nil {
		randIntn = fn
	} else {
		randIntn = rand.Intn
	}
	randMu.Unlock()
	return func() {
		randMu.Lock()
		randIntn = prev
		randMu.Unlock()
	}
}

// SetWanderIntervalForTest 调整妖塔小怪巡逻周期并返回恢复函数
func SetWanderIntervalForTest(d time.Duration) func() {
	configMu.Lock()
	prev := wanderInterval
	if d > 0 {
		wanderInterval = d
	}
	configMu.Unlock()
	return func() {
		configMu.Lock()
		wanderInterval = prev
		configMu.Unlock()
	}
}

// GetWanderInterval 获取当前配置的巡逻小怪移动间隔
func GetWanderInterval() time.Duration {
	configMu.RLock()
	d := wanderInterval
	configMu.RUnlock()
	if d <= 0 {
		return 800 * time.Millisecond
	}
	return d
}

func rollIntn(n int) int {
	if n <= 1 {
		return 0
	}
	randMu.RLock()
	fn := randIntn
	randMu.RUnlock()
	if fn == nil {
		return rand.Intn(n)
	}
	v := fn(n)
	if v < 0 {
		return 0
	}
	if v >= n {
		return n - 1
	}
	return v
}

func clampStatInt32(v int64) int32 {
	if v < 1 {
		return 1
	}
	if v > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(v)
}

func clampStatInt16(v int64, maxVal int64) int16 {
	if v < 1 {
		return 1
	}
	if v > maxVal {
		return int16(maxVal)
	}
	return int16(v)
}

// CalcFloorStats 按塔层与队伍平均等级计算怪物数值
func CalcFloorStats(floor int32, avgLevel ...int16) FloorStats {
	if floor < 1 {
		floor = 1
	}
	avg := normalizeAvgLevel(avgLevel...)
	step := int64(floor - 1)

	baseFloorAtk := int64(1000) + step*600
	levelMult := 1.0 + float64(avg-1)*0.005
	lowAtk := clampStatInt32(int64(math.Round(float64(baseFloorAtk) * levelMult)))
	highAtk := clampStatInt32(int64(math.Round(float64(lowAtk) * 1.8)))
	minionAtk := clampStatInt32(int64(math.Round(float64(highAtk) * 0.60)))

	bossHP64 := (int64(10000) + int64(avg)*300) + step*(int64(3000)+int64(avg)*80)
	if bossHP64 > math.MaxInt32 {
		bossHP64 = math.MaxInt32
	}
	minionHP64 := bossHP64 / 10
	if minionHP64 < 1 {
		minionHP64 = 1
	}

	lowDef64 := (int64(400) + int64(avg)*10) + step*(int64(160)+int64(avg)*3)
	highDef64 := lowDef64 * 24 / 10

	return FloorStats{
		Floor:       floor,
		AvgLevel:    avg,
		Level:       clampStatInt16(int64(avg)+step*2, 120),
		BossHP:      int32(bossHP64),
		MinionHP:    int32(minionHP64),
		HighAtk:     highAtk,
		LowAtk:      lowAtk,
		MinionAtk:   minionAtk,
		HighDef:     clampStatInt32(highDef64),
		LowDef:      clampStatInt32(lowDef64),
		BossSpeed:   clampStatInt16(int64(80)+int64(avg)*2+step*6, 5000),
		MinionSpeed: clampStatInt16(int64(60)+int64(avg)*2+step*5, 4500),
	}
}

func resolveBossName(floor int32, kind MonsterKind, slotIndex int) string {
	if floor < 1 {
		floor = 1
	}
	if slotIndex < 0 {
		slotIndex = 0
	}
	if kind == MonsterAttackBoss {
		idx := (int(floor-1)*2 + slotIndex) % len(attackBossNames)
		return attackBossNames[idx]
	}
	idx := (int(floor-1)*2 + slotIndex) % len(defenseBossNames)
	return defenseBossNames[idx]
}

// BuildFloorEntities 构造单层妖塔所需的土地公、妖王与巡逻随从实体表；传入 (npcBase, mobBase) 时按两类区间分别分配独立编号
func BuildFloorEntities(floor int32, idBase ...int32) (map[int32]*Entity, []int32) {
	style := tw_map.TowerFloorStyle(floor)
	bossTemplates := bossTemplatesByStyle[style]
	mobTemplates := mobTemplatesByStyle[style]
	entities := make(map[int32]*Entity, 1+len(bossTemplates)+len(mobTemplates))
	order := make([]int32, 0, 1+len(bossTemplates)+len(mobTemplates))

	useCustomBase := len(idBase) > 0 && idBase[0] > 0
	useCustomMobBase := len(idBase) > 1 && idBase[1] > 0
	earthGodID := EarthGodNPCID
	if useCustomBase {
		earthGodID = idBase[0]
	}

	earthGod := &Entity{
		ID:            earthGodID,
		Kind:          MonsterEarthGod,
		Name:          EarthGodName,
		Title:         "妖塔守层灵仙",
		MapModelID:    earthGodModelID,
		BattleModelID: earthGodModelID,
		X:             tw_map.TowerEarthGodX,
		Y:             tw_map.TowerEarthGodY,
	}
	entities[earthGod.ID] = earthGod
	order = append(order, earthGod.ID)

	atkIdx, defIdx := 0, 0
	for i, tpl := range bossTemplates {
		slotIdx := 0
		if tpl.kind == MonsterAttackBoss {
			slotIdx = atkIdx
			atkIdx++
		} else {
			slotIdx = defIdx
			defIdx++
		}
		entID := tpl.id
		if useCustomBase {
			entID = idBase[0] + bossIDOffset + int32(i)
		}
		name := resolveBossName(floor, tpl.kind, slotIdx)
		ent := &Entity{
			ID:            entID,
			Kind:          tpl.kind,
			Name:          name,
			Title:         tpl.title,
			MapModelID:    tpl.mapModelID,
			BattleModelID: tpl.battleModelID,
			X:             tpl.x,
			Y:             tpl.y,
		}
		entities[ent.ID] = ent
		order = append(order, ent.ID)
	}

	for i, tpl := range mobTemplates {
		pathCopy := make([][2]int16, len(tpl.path))
		copy(pathCopy, tpl.path)
		startX, startY := pathCopy[0][0], pathCopy[0][1]
		minX, maxX := startX, startX
		minY, maxY := startY, startY
		for _, pt := range pathCopy[1:] {
			if pt[0] < minX {
				minX = pt[0]
			}
			if pt[0] > maxX {
				maxX = pt[0]
			}
			if pt[1] < minY {
				minY = pt[1]
			}
			if pt[1] > maxY {
				maxY = pt[1]
			}
		}
		entID := tpl.id
		if useCustomMobBase {
			entID = idBase[1] + int32(i)
		} else if useCustomBase {
			entID = idBase[0] + mobIDOffset + int32(i)
		}
		ent := &Entity{
			ID:            entID,
			Kind:          MonsterMinion,
			Name:          MinionName,
			Title:         "巡塔随从",
			MapModelID:    tpl.mapModelID,
			BattleModelID: tpl.battleModelID,
			X:             startX,
			Y:             startY,
			PatrolMinX:    minX,
			PatrolMaxX:    maxX,
			PatrolMinY:    minY,
			PatrolMaxY:    maxY,
			PatrolPath:    pathCopy,
			PatrolIndex:   0,
			PatrolDir:     1,
		}
		entities[ent.ID] = ent
		order = append(order, ent.ID)
	}

	return entities, order
}

// BuildNPCDef 为战斗日志与结算构造对应的临时 NPC 定义
func BuildNPCDef(floor int32, ent *Entity, avgLevel ...int16) *npc.Definition {
	if ent == nil {
		return nil
	}
	stats := CalcFloorStats(floor, avgLevel...)
	isBoss := ent.Kind == MonsterAttackBoss || ent.Kind == MonsterDefenseBoss
	winExp := int64(800) + int64(floor-1)*250
	winSilver := int64(2000) + int64(floor-1)*600
	winCult := int32(100) + int32(floor-1)*40
	if isBoss {
		winExp *= 3
		winSilver *= 3
		winCult *= 3
	}
	return &npc.Definition{
		ID:       ent.ID,
		Name:     ent.Name,
		Title:    ent.Title,
		ModelID:  ent.MapModelID,
		Category: npc.CategoryBattle,
		Stats: npc.CombatStats{
			Level: stats.Level,
			HP:    stats.BossHP,
			MaxHP: stats.BossHP,
		},
		Battle: &npc.BattleConfig{
			BattleType:     FloorMapName(floor),
			WinExp:         winExp,
			WinSilver:      winSilver,
			WinCultivation: winCult,
			DefeatMessage:  fmt.Sprintf("成功击败【%s】！", ent.Name),
		},
	}
}

var (
	bossPolishRollMu sync.RWMutex
	bossPolishRollFn = func(floor int32) int32 {
		if floor <= 1 {
			return 1
		}
		return 1 + int32(rand.Intn(int(floor)))
	}
)

// SetBossPolishRollForTest 替换妖塔 Boss 法宝打磨石掉落随机源并返回恢复函数（测试用）
func SetBossPolishRollForTest(fn func(floor int32) int32) func() {
	bossPolishRollMu.Lock()
	prev := bossPolishRollFn
	if fn != nil {
		bossPolishRollFn = fn
	} else {
		bossPolishRollFn = func(floor int32) int32 {
			if floor <= 1 {
				return 1
			}
			return 1 + int32(rand.Intn(int(floor)))
		}
	}
	bossPolishRollMu.Unlock()
	return func() {
		bossPolishRollMu.Lock()
		bossPolishRollFn = prev
		bossPolishRollMu.Unlock()
	}
}

// RollFloorDrop 返回玲珑妖塔指定层与怪物类型的绑定道具产出
// FloorDrop 玲珑妖塔单条战斗掉落项
type FloorDrop struct {
	TemplateID int32
	Name       string
	Count      int32
}

// RollFloorDrops 计算指定层数与怪物类型的绑定掉落清单
// 小怪固定产出与层数相等的法宝追加石，Boss 产出 3 倍层数的法宝追加石以及 1..floor 个法宝打磨石
func RollFloorDrops(floor int32, kind MonsterKind) []FloorDrop {
	if floor < 1 {
		floor = 1
	}
	if kind == MonsterMinion {
		return []FloorDrop{
			{TemplateID: fabao.AppendStoneID, Name: "法宝追加石", Count: floor},
		}
	}
	bossPolishRollMu.RLock()
	fn := bossPolishRollFn
	bossPolishRollMu.RUnlock()
	cnt := fn(floor)
	if cnt < 1 {
		cnt = 1
	}
	if cnt > floor {
		cnt = floor
	}
	return []FloorDrop{
		{TemplateID: fabao.AppendStoneID, Name: "法宝追加石", Count: floor * 3},
		{TemplateID: fabao.PolishStoneID, Name: "法宝打磨石", Count: cnt},
	}
}

// RollFloorDrop 兼容旧调用，返回小怪的追加石或 Boss 的打磨石单条掉落
func RollFloorDrop(floor int32, kind MonsterKind) (templateID int32, name string, count int32) {
	drops := RollFloorDrops(floor, kind)
	if len(drops) == 0 {
		return 0, "", 0
	}
	chosen := drops[len(drops)-1]
	return chosen.TemplateID, chosen.Name, chosen.Count
}

func makeMinionSpec(stats FloorStats, unitID int32, npcID int32, pos int16) fuben.EnemySpec {
	return fuben.EnemySpec{
		ID:       unitID,
		NPCID:    npcID,
		Position: pos,
		Name:     MinionName,
		Title:    "巡塔随从",
		Level:    stats.Level,
		Sect:     41,
		ModelID:  MobBattleModelID,
		HP:       stats.MinionHP,
		MaxHP:    stats.MinionHP,
		MP:       500,
		MaxMP:    500,
		PhysAtk:  stats.MinionAtk,
		MagAtk:   stats.MinionAtk,
		PhysDef:  stats.LowDef,
		MagDef:   stats.LowDef,
		Speed:    stats.MinionSpeed,
	}
}

// BuildMinionSpecs 生成巡逻随从的敌方阵容规格
func BuildMinionSpecs(floor int32, npcID, unitIDBase int32, avgLevel ...int16) []fuben.EnemySpec {
	stats := CalcFloorStats(floor, avgLevel...)
	const minionCount = 10
	enemies := make([]fuben.EnemySpec, minionCount)
	for i := 0; i < minionCount; i++ {
		enemies[i] = makeMinionSpec(stats, unitIDBase+int32(i), npcID, int16(i+1))
	}
	return enemies
}

func rollBossPartySize() int {
	if rollIntn(2) == 0 {
		return 1
	}
	return 2 + rollIntn(5)
}

// BuildBossSpecs 生成妖王战斗规格，妖王居中前排，随从列阵后排
func BuildBossSpecs(floor int32, entity *Entity, unitIDBase int32, avgLevel ...int16) []fuben.EnemySpec {
	if entity == nil {
		return nil
	}
	stats := CalcFloorStats(floor, avgLevel...)
	totalCount := rollBossPartySize()
	if totalCount < 1 {
		totalCount = 1
	}
	if totalCount > 6 {
		totalCount = 6
	}

	atk := stats.HighAtk
	def := stats.LowDef
	skillNames := []string{BossSkillSplitSky, BossSkillScorchAll}
	if entity.Kind == MonsterDefenseBoss {
		atk = stats.LowAtk
		def = stats.HighDef
		skillNames = []string{BossSkillSoulThunder, BossSkillEarthShatter}
	}
	modelID := entity.BattleModelID
	if modelID <= 0 {
		modelID = defaultBossModel
	}

	enemies := make([]fuben.EnemySpec, 0, totalCount)
	enemies = append(enemies, fuben.EnemySpec{
		ID:              unitIDBase,
		NPCID:           entity.ID,
		Position:        6,
		Name:            entity.Name,
		Title:           entity.Title,
		Level:           stats.Level,
		Sect:            41,
		ModelID:         modelID,
		HP:              stats.BossHP,
		MaxHP:           stats.BossHP,
		MP:              2000,
		MaxMP:           2000,
		PhysAtk:         atk,
		MagAtk:          atk,
		PhysDef:         def,
		MagDef:          def,
		Speed:           stats.BossSpeed,
		SkillName:       skillNames[0],
		SkillNames:      skillNames,
		SkillCastChance: bossSkillCastChance,
	})

	for i := 1; i < totalCount; i++ {
		enemies = append(enemies, makeMinionSpec(stats, unitIDBase+int32(i), entity.ID, int16(i)))
	}
	return enemies
}
