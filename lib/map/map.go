package tw_map

import (
	"fmt"
	"strings"
	"sync"
)

// SpritePiece 单个等角瓦片切片的拼接参数
type SpritePiece struct {
	ImageID   int16 `json:"image_id"`
	OffsetX   int8  `json:"offset_x"`  // 相对锚点 X 偏移（像素）
	OffsetY   int8  `json:"offset_y"`  // 相对锚点 Y 偏移（像素）
	Transform int8  `json:"transform"` // 0 常规绘制，1 水平镜像
}

// TilePaletteItem 地图调色板条目，对应单瓦片或由 Pieces 拼接的复合建筑
type TilePaletteItem struct {
	PaletteIndex int16         `json:"palette_index"`
	ImageID      int16         `json:"image_id"`   // 单瓦片贴图 ID，Pieces 非空时忽略
	LayerType    int8          `json:"layer_type"` // 渲染层级：0 地表，1 纵深建筑，2 地表装饰
	GridWidth    int8          `json:"grid_width"`
	GridHeight   int8          `json:"grid_height"`
	Pieces       []SpritePiece `json:"pieces"`
}

// PortalZone 地图传送点
type PortalZone struct {
	SourceX     int16  `json:"source_x"`
	SourceY     int16  `json:"source_y"`
	TargetMapID int32  `json:"target_map_id"`
	TargetX     int16  `json:"target_x"`
	TargetY     int16  `json:"target_y"`
	PortalName  string `json:"portal_name"`
}

// NPCAppearancePart NPC 附加外观部件
type NPCAppearancePart struct {
	Slot    int8  `json:"slot"`
	ImageID int32 `json:"image_id"`
}

// MapNPC 地图场景中的 NPC
type MapNPC struct {
	ID              int32               `json:"id"`
	Name            string              `json:"name"`
	ModelID         int32               `json:"model_id"`
	X               int16               `json:"x"`
	Y               int16               `json:"y"`
	InteractionType int16               `json:"interaction_type"`        // 交互类型：1 商店（客户端直接弹出 Form 7），2/3 对话与功能，200/201 原生巡逻怪
	WanderRadius    int32               `json:"wander_radius,omitempty"` // 非零时配合交互类型 200/201 启用客户端围绕出生点自主巡逻
	WeaponClass     int16               `json:"weapon_class,omitempty"`
	Parts           []NPCAppearancePart `json:"parts,omitempty"`
}

// MapScene 地图场景数据，包含 20x10 等角地形、碰撞矩阵、传送点与 NPC
type MapScene struct {
	mu                sync.RWMutex      `json:"-"`
	MapID             int32             `json:"map_id"`
	MapName           string            `json:"map_name"`
	GridWidth         int16             `json:"grid_width"`
	GridHeight        int16             `json:"grid_height"`
	TileWidth         int16             `json:"tile_width"`  // 等角瓦片宽度（默认 20 像素）
	TileHeight        int16             `json:"tile_height"` // 等角瓦片高度（默认 10 像素）
	DefaultSpawnX     int16             `json:"default_spawn_x"`
	DefaultSpawnY     int16             `json:"default_spawn_y"`
	Palette           []TilePaletteItem `json:"palette"`
	TerrainMatrix     [][]int16         `json:"terrain_matrix"`  // 各地格对应的调色板索引
	ObstacleMatrix    [][]bool          `json:"obstacle_matrix"` // true 表示不可通行
	Portals           []PortalZone      `json:"portals"`
	NPCs              []MapNPC          `json:"npcs"`
	BackgroundMusicID int16             `json:"background_music_id"`
}

// NewMapScene 创建空白地图场景
func NewMapScene(mapID int32, mapName string) *MapScene {
	return &MapScene{
		MapID:             mapID,
		MapName:           mapName,
		TileWidth:         20,
		TileHeight:        10,
		BackgroundMusicID: 10,
		Palette:           make([]TilePaletteItem, 0),
		Portals:           make([]PortalZone, 0),
		NPCs:              make([]MapNPC, 0),
	}
}

// SetMapSize 初始化地图尺寸并重置地形与碰撞矩阵
func (m *MapScene) SetMapSize(width, height int16) *MapScene {
	m.GridWidth = width
	m.GridHeight = height
	m.TerrainMatrix = make([][]int16, height)
	m.ObstacleMatrix = make([][]bool, height)
	for i := int16(0); i < height; i++ {
		m.TerrainMatrix[i] = make([]int16, width)
		m.ObstacleMatrix[i] = make([]bool, width)
	}
	return m
}

// SetMapBackground 用指定贴图铺满地表并设为可通行
func (m *MapScene) SetMapBackground(textureImageID int16) *MapScene {
	idx := m.registerSingleTilePalette(textureImageID, 0, 1, 1)
	for y := int16(0); y < m.GridHeight; y++ {
		for x := int16(0); x < m.GridWidth; x++ {
			m.TerrainMatrix[y][x] = idx
			m.ObstacleMatrix[y][x] = false
		}
	}
	return m
}

// SetCoordContent 设置指定坐标的地块类型（spawn/road/obstacle/portal）
func (m *MapScene) SetCoordContent(x, y int16, contentKind string, args ...any) *MapScene {
	if !m.InBounds(x, y) {
		return m
	}

	switch strings.ToLower(contentKind) {
	case "spawn", "起点", "出生点":
		m.DefaultSpawnX = x
		m.DefaultSpawnY = y
		m.ObstacleMatrix[y][x] = false

	case "road", "地面", "道路":
		texID := int16(110)
		if len(args) >= 1 {
			if id, ok := toInt16(args[0]); ok {
				texID = id
			}
		}
		idx := m.registerSingleTilePalette(texID, 0, 1, 1)
		m.TerrainMatrix[y][x] = idx
		m.ObstacleMatrix[y][x] = false

	case "obstacle", "障碍":
		texID := int16(17)
		if len(args) >= 1 {
			if id, ok := toInt16(args[0]); ok {
				texID = id
			}
		}
		idx := m.registerSingleTilePalette(texID, 2, 1, 1)
		m.TerrainMatrix[y][x] = idx
		m.ObstacleMatrix[y][x] = true

	case "portal", "传送", "出口":
		targetID := int32(1)
		targetX := int16(10)
		targetY := int16(10)
		name := "前往 外城"
		if len(args) >= 1 {
			if id, ok := toInt32(args[0]); ok {
				targetID = id
			}
		}
		if len(args) >= 2 {
			if tx, ok := toInt16(args[1]); ok {
				targetX = tx
			}
		}
		if len(args) >= 3 {
			if ty, ok := toInt16(args[2]); ok {
				targetY = ty
			}
		}
		if len(args) >= 4 {
			if str, ok := args[3].(string); ok {
				name = str
			}
		}
		m.Portals = append(m.Portals, PortalZone{
			SourceX:     x,
			SourceY:     y,
			TargetMapID: targetID,
			TargetX:     targetX,
			TargetY:     targetY,
			PortalName:  name,
		})
		m.ObstacleMatrix[y][x] = false
	}
	return m
}

// SetCoordSplicedComponent 在指定坐标放置多切片拼接组件
func (m *MapScene) SetCoordSplicedComponent(x, y int16, isObstacle bool, layerType, gridW, gridH int8, pieces ...SpritePiece) *MapScene {
	if !m.InBounds(x, y) {
		return m
	}
	idx := m.registerSplicedPalette(layerType, gridW, gridH, pieces)
	m.TerrainMatrix[y][x] = idx
	m.ObstacleMatrix[y][x] = isObstacle
	return m
}

// AddNPC 添加或更新场景内的 NPC
func (m *MapScene) AddNPC(npc MapNPC) *MapScene {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.NPCs {
		if m.NPCs[i].ID == npc.ID {
			m.NPCs[i] = npc
			return m
		}
	}
	m.NPCs = append(m.NPCs, npc)
	return m
}

// GetNPC 按 ID 查找场景内的 NPC
func (m *MapScene) GetNPC(npcID int32) (*MapNPC, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, n := range m.NPCs {
		if n.ID == npcID {
			return &n, true
		}
	}
	return nil, false
}

// SnapshotNPCs 返回场景内 NPC 列表的并发安全副本
func (m *MapScene) SnapshotNPCs() []MapNPC {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]MapNPC, len(m.NPCs))
	for i, n := range m.NPCs {
		if len(n.Parts) > 0 {
			parts := make([]NPCAppearancePart, len(n.Parts))
			copy(parts, n.Parts)
			n.Parts = parts
		}
		out[i] = n
	}
	return out
}

// RemoveNPC 按 ID 移除场景内指定 NPC
func (m *MapScene) RemoveNPC(npcID int32) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.NPCs {
		if m.NPCs[i].ID == npcID {
			m.NPCs = append(m.NPCs[:i], m.NPCs[i+1:]...)
			return true
		}
	}
	return false
}

// UpdateNPCPosition 更新场景内指定 NPC 的坐标
func (m *MapScene) UpdateNPCPosition(npcID int32, x, y int16) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	for i := range m.NPCs {
		if m.NPCs[i].ID == npcID {
			m.NPCs[i].X = x
			m.NPCs[i].Y = y
			return true
		}
	}
	return false
}

// InBounds 判断坐标是否在地图范围内
func (m *MapScene) InBounds(x, y int16) bool {
	return m != nil && x >= 0 && y >= 0 && x < m.GridWidth && y < m.GridHeight
}

// IsObstacle 判断坐标是否不可通行
func (m *MapScene) IsObstacle(x, y int16) bool {
	if !m.InBounds(x, y) {
		return true
	}
	return m.ObstacleMatrix[y][x]
}

// FindNearestWalkable 从指定坐标向外逐圈查找最近的可通行且非死角坐标，未找到时返回默认出生点
func (m *MapScene) FindNearestWalkable(x, y int16) (int16, int16) {
	if m == nil {
		return x, y
	}
	if !m.IsObstacle(x, y) {
		return x, y
	}
	cx, cy := x, y
	if cx < 0 {
		cx = 0
	} else if cx >= m.GridWidth {
		cx = m.GridWidth - 1
	}
	if cy < 0 {
		cy = 0
	} else if cy >= m.GridHeight {
		cy = m.GridHeight - 1
	}
	hasExit := func(tx, ty int16) bool {
		return !m.IsObstacle(tx-1, ty) || !m.IsObstacle(tx+1, ty) || !m.IsObstacle(tx, ty-1) || !m.IsObstacle(tx, ty+1)
	}
	maxRadius := m.GridWidth
	if m.GridHeight > maxRadius {
		maxRadius = m.GridHeight
	}
	for r := int16(0); r <= maxRadius; r++ {
		bestDist := int32(1 << 30)
		var bestX, bestY int16
		found := false
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if dx != -r && dx != r && dy != -r && dy != r {
					continue
				}
				nx, ny := cx+dx, cy+dy
				if m.IsObstacle(nx, ny) || !hasExit(nx, ny) {
					continue
				}
				dist := int32(dx)*int32(dx) + int32(dy)*int32(dy)
				if dist < bestDist {
					bestDist = dist
					bestX, bestY = nx, ny
					found = true
				}
			}
		}
		if found {
			return bestX, bestY
		}
	}
	return m.DefaultSpawnX, m.DefaultSpawnY
}

// GetPortal 查找指定坐标上的传送点
func (m *MapScene) GetPortal(x, y int16) (*PortalZone, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, p := range m.Portals {
		if p.SourceX == x && p.SourceY == y {
			return &p, true
		}
	}
	return nil, false
}

// FormatToProtocol1617String 生成 1617 协议格式的传送点描述串
func (m *MapScene) FormatToProtocol1617String() string {
	if len(m.Portals) == 0 {
		return "0_0@0_0"
	}
	var res []string
	for _, p := range m.Portals {
		res = append(res, fmt.Sprintf("%d_%d_%d_%d_%d", p.SourceX, p.SourceY, p.TargetMapID, p.TargetX, p.TargetY))
	}
	return strings.Join(res, "@")
}

func (m *MapScene) registerSingleTilePalette(imageID int16, layer, gridW, gridH int8) int16 {
	for _, it := range m.Palette {
		if len(it.Pieces) == 0 && it.ImageID == imageID && it.LayerType == layer {
			return it.PaletteIndex
		}
	}
	newIdx := int16(len(m.Palette))
	m.Palette = append(m.Palette, TilePaletteItem{
		PaletteIndex: newIdx,
		ImageID:      imageID,
		LayerType:    layer,
		GridWidth:    gridW,
		GridHeight:   gridH,
	})
	return newIdx
}

func (m *MapScene) registerSplicedPalette(layer, gridW, gridH int8, pieces []SpritePiece) int16 {
	for _, it := range m.Palette {
		if len(it.Pieces) > 0 && it.LayerType == layer && it.GridWidth == gridW && it.GridHeight == gridH && spritePiecesEqual(it.Pieces, pieces) {
			return it.PaletteIndex
		}
	}
	newIdx := int16(len(m.Palette))
	m.Palette = append(m.Palette, TilePaletteItem{
		PaletteIndex: newIdx,
		ImageID:      0,
		LayerType:    layer,
		GridWidth:    gridW,
		GridHeight:   gridH,
		Pieces:       pieces,
	})
	return newIdx
}

func spritePiecesEqual(a, b []SpritePiece) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (m *MapScene) forEachCell(x0, y0, x1, y1 int16, visit func(x, y int16)) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if m.InBounds(x, y) {
				visit(x, y)
			}
		}
	}
}

func (m *MapScene) fillRect(x0, y0, x1, y1, imageID int16, blocked bool) {
	paletteIndex := m.registerSingleTilePalette(imageID, 0, 1, 1)
	m.forEachCell(x0, y0, x1, y1, func(x, y int16) {
		m.TerrainMatrix[y][x] = paletteIndex
		m.ObstacleMatrix[y][x] = blocked
	})
}

func (m *MapScene) clearRect(x0, y0, x1, y1 int16) {
	m.forEachCell(x0, y0, x1, y1, func(x, y int16) {
		m.TerrainMatrix[y][x] = -1
		m.ObstacleMatrix[y][x] = true
	})
}

func (m *MapScene) setObstacleRect(x0, y0, x1, y1 int16, blocked bool) {
	m.forEachCell(x0, y0, x1, y1, func(x, y int16) {
		m.ObstacleMatrix[y][x] = blocked
	})
}

func (m *MapScene) singleImageAt(x, y int16) int16 {
	if !m.InBounds(x, y) {
		return 0
	}
	index := m.TerrainMatrix[y][x]
	if index < 0 || int(index) >= len(m.Palette) || len(m.Palette[index].Pieces) > 0 {
		return 0
	}
	return m.Palette[index].ImageID
}

func (m *MapScene) hasNeighbour(x, y int16, match func(x, y int16) bool) bool {
	for dy := int16(-1); dy <= 1; dy++ {
		for dx := int16(-1); dx <= 1; dx++ {
			if (dx != 0 || dy != 0) && m.InBounds(x+dx, y+dy) && match(x+dx, y+dy) {
				return true
			}
		}
	}
	return false
}

func toInt16(v any) (int16, bool) {
	switch val := v.(type) {
	case int16:
		return val, true
	case int:
		return int16(val), true
	case int32:
		return int16(val), true
	case int64:
		return int16(val), true
	case uint16:
		return int16(val), true
	case float64:
		return int16(val), true
	}
	return 0, false
}

func toInt32(v any) (int32, bool) {
	switch val := v.(type) {
	case int32:
		return val, true
	case int:
		return int32(val), true
	case int16:
		return int32(val), true
	case int64:
		return int32(val), true
	case uint32:
		return int32(val), true
	case float64:
		return int32(val), true
	}
	return 0, false
}
