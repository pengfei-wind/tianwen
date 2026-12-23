package tw_map

import "fmt"

// 玲珑妖塔地图规格与关键点坐标
const (
	// TowerPortalTargetMapID 下发给 OpMapPortals 的目标编号
	TowerPortalTargetMapID int32 = 4
	// TowerInstanceMapIDBase 动态塔层实例地图编号起始偏移
	TowerInstanceMapIDBase int32 = 10000
	// TowerStyleCount 循环切换的妖塔地图样式数量
	TowerStyleCount = 3

	TowerGridWidth   int16 = 48
	TowerGridHeight  int16 = 48
	TowerPlayableMin int16 = 3
	TowerPlayableMax int16 = 44

	// 入口与出口分置最远两端
	TowerSpawnX int16 = 38
	TowerSpawnY int16 = 38
	TowerExitX  int16 = 5
	TowerExitY  int16 = 5

	// TowerEarthGodX 与 TowerEarthGodY 为入口旁土地公站位
	TowerEarthGodX int16 = 40
	TowerEarthGodY int16 = 36
)

type walkableRect struct {
	x0, y0, x1, y1 int16
}

// IsTowerMapID 判断地图编号是否属于副本实例段
func IsTowerMapID(mapID int32) bool {
	return mapID > TowerInstanceMapIDBase
}

// TowerFloorStyle 返回指定塔层循环使用的地图样式索引（0、1、2）
func TowerFloorStyle(floor int32) int {
	if floor < 1 {
		floor = 1
	}
	return int((floor - 1) % TowerStyleCount)
}

// TowerFloorMapName 返回指定塔层的展示名称
func TowerFloorMapName(floor int32) string {
	if floor < 1 {
		floor = 1
	}
	return fmt.Sprintf("玲珑妖塔·第%d层", floor)
}

func towerPillarPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{
		standingSprite(changanPillarBase, 5, 17, ox, oy, 0),
		standingSprite(changanPalacePillar, 4, 16, ox, oy-8, 0),
		standingSprite(changanPalacePillar, 4, 16, ox, oy-22, 0),
	}
}

func fillTowerWaterBackground(scene *MapScene) {
	scene.SetMapBackground(changanWater)
	scene.forEachCell(0, 0, TowerGridWidth-1, TowerGridHeight-1, func(x, y int16) {
		tex := changanWater
		if (x+2*y)%5 == 0 {
			tex = changanWaterRipple
		}
		scene.fillRect(x, y, x, y, tex, true)
	})
}

func paintTowerRoute(scene *MapScene, rects []walkableRect, edgeTex, bodyTex, centerTex int16) {
	for _, r := range rects {
		scene.fillRect(r.x0, r.y0, r.x1, r.y1, edgeTex, false)
	}
	for _, r := range rects {
		if r.x1-r.x0 >= 2 && r.y1-r.y0 >= 2 {
			scene.fillRect(r.x0+1, r.y0+1, r.x1-1, r.y1-1, bodyTex, false)
		}
	}
	for _, r := range rects {
		if r.x1-r.x0 > r.y1-r.y0 && r.y1-r.y0 >= 4 {
			midY := (r.y0 + r.y1) / 2
			scene.fillRect(r.x0+1, midY, r.x1-1, midY, centerTex, false)
		} else if r.y1-r.y0 > r.x1-r.x0 && r.x1-r.x0 >= 4 {
			midX := (r.x0 + r.x1) / 2
			scene.fillRect(midX, r.y0+1, midX, r.y1-1, centerTex, false)
		}
	}
}

func paintTowerWaterBanks(scene *MapScene, rects []walkableRect) {
	for _, r := range rects {
		for x := r.x0; x <= r.x1; x++ {
			if r.y1+1 < TowerGridHeight && scene.IsObstacle(x, r.y1+1) && x%2 == 0 {
				scene.fillRect(x, r.y1+1, x, r.y1+1, changanBankFace, true)
			}
		}
		for y := r.y0; y <= r.y1; y++ {
			if r.x1+1 < TowerGridWidth && scene.IsObstacle(r.x1+1, y) && y%2 == 0 {
				scene.fillRect(r.x1+1, y, r.x1+1, y, changanBankFace, true)
			}
		}
	}
}

func applyTowerPadsAndFinalize(scene *MapScene, rects []walkableRect) {
	scene.fillRect(TowerSpawnX-2, TowerSpawnY-2, TowerSpawnX+2, TowerSpawnY+2, changanPlotBorder, false)
	scene.fillRect(TowerSpawnX-1, TowerSpawnY-1, TowerSpawnX+1, TowerSpawnY+1, changanArenaTop, false)
	scene.fillRect(TowerExitX-1, TowerExitY-1, TowerExitX+2, TowerExitY+2, changanPlotBorder, false)
	scene.fillRect(TowerExitX, TowerExitY, TowerExitX+1, TowerExitY+1, changanArenaTop, false)

	// 统一放开路径通行权，确保隔离带始终阻挡且主路完全畅通
	for _, r := range rects {
		scene.setObstacleRect(r.x0, r.y0, r.x1, r.y1, false)
	}
	scene.setObstacleRect(0, 0, TowerGridWidth-1, TowerPlayableMin-1, true)
	scene.setObstacleRect(0, TowerPlayableMax+1, TowerGridWidth-1, TowerGridHeight-1, true)
	scene.setObstacleRect(0, 0, TowerPlayableMin-1, TowerGridHeight-1, true)
	scene.setObstacleRect(TowerPlayableMax+1, 0, TowerGridWidth-1, TowerGridHeight-1, true)

	scene.SetCoordContent(TowerSpawnX, TowerSpawnY, "spawn")
	scene.SetCoordContent(TowerExitX, TowerExitY, "portal", TowerPortalTargetMapID, TowerSpawnX, TowerSpawnY, "玲珑妖塔·通往下一层")
}

// buildTowerStyleBridge 构建玄水曲桥（横向折返绕行路线）
func buildTowerStyleBridge(scene *MapScene) {
	fillTowerWaterBackground(scene)
	route := []walkableRect{
		{34, 34, 42, 42},
		{6, 36, 38, 40},
		{6, 22, 10, 40},
		{6, 22, 40, 26},
		{36, 5, 40, 26},
		{4, 5, 40, 9},
		{4, 4, 11, 11},
	}
	paintTowerRoute(scene, route, changanCurb, changanGravel, changanBridgeDeck)
	paintTowerWaterBanks(scene, route)

	// 隔离水域中的立柱、灯笼与盘龙装饰
	for _, c := range [][2]int16{
		{16, 31}, {24, 31}, {31, 31},
		{16, 15}, {24, 15}, {31, 15},
	} {
		scene.placeScenery(c[0], c[1], 1, 1, towerPillarPieces(0, 2)...)
	}
	for _, c := range [][2]int16{
		{20, 31}, {28, 15},
	} {
		scene.placeScenery(c[0], c[1], 1, 1, lanternPolePieces(0, 2)...)
	}
	scene.placeScenery(13, 30, 1, 1, jadeDragonPieces(-2, 0)...)
	scene.placeScenery(33, 16, 1, 1, jadeDragonPieces(0, 2)...)

	applyTowerPadsAndFinalize(scene, route)
}

// buildTowerStyleCorridor 构建青岩回廊（纵向折返绕行路线）
func buildTowerStyleCorridor(scene *MapScene) {
	scene.SetMapBackground(changanHallPlinth)
	scene.forEachCell(0, 0, TowerGridWidth-1, TowerGridHeight-1, func(x, y int16) {
		tex := changanHallPlinth
		if (x+y)%4 == 0 {
			tex = changanHallWallRed
		} else if (x*3+y)%7 == 0 {
			tex = changanGravel
		}
		scene.fillRect(x, y, x, y, tex, true)
	})

	route := []walkableRect{
		{34, 34, 42, 42},
		{36, 6, 40, 40},
		{22, 6, 40, 10},
		{22, 6, 26, 40},
		{5, 36, 26, 40},
		{5, 5, 9, 40},
		{4, 4, 11, 11},
	}
	paintTowerRoute(scene, route, changanCurb, changanSandClearing, changanBridgeDeck)

	// 两条纵向石墙隔离带上的秋枫、石狮与灯笼装饰
	for _, c := range [][2]int16{
		{31, 16}, {31, 24}, {31, 31},
		{15, 12}, {15, 22}, {15, 31},
	} {
		scene.placeScenery(c[0], c[1], 1, 1, towerPillarPieces(0, 2)...)
	}
	for _, c := range [][2]int16{
		{30, 20}, {16, 17},
	} {
		scene.placeScenery(c[0], c[1], 1, 1, lanternPolePieces(0, 2)...)
	}
	scene.placeScenery(32, 28, 1, 1, jadeDragonPieces(0, 2)...)
	scene.placeScenery(14, 27, 1, 1, jadeDragonPieces(-2, 0)...)

	applyTowerPadsAndFinalize(scene, route)
}

// buildTowerStylePalace 构建琉璃玄宫（盘旋迷廊绕行路线）
func buildTowerStylePalace(scene *MapScene) {
	fillTowerWaterBackground(scene)
	route := []walkableRect{
		{35, 35, 41, 41},
		{5, 37, 41, 41},
		{5, 14, 9, 41},
		{5, 14, 28, 18},
		{24, 14, 28, 30},
		{24, 26, 41, 30},
		{37, 5, 41, 30},
		{5, 5, 41, 9},
		{4, 4, 11, 9},
	}
	paintTowerRoute(scene, route, changanPlotBorder, changanArenaTop, changanBridgeDeck)
	paintTowerWaterBanks(scene, route)

	// 宫殿内院水域隔离带景物装饰
	for _, c := range [][2]int16{
		{14, 23}, {18, 28}, {14, 32},
		{32, 13}, {32, 20},
	} {
		scene.placeScenery(c[0], c[1], 1, 1, towerPillarPieces(0, 2)...)
	}
	for _, c := range [][2]int16{
		{18, 23}, {32, 17},
	} {
		scene.placeScenery(c[0], c[1], 1, 1, lanternPolePieces(0, 2)...)
	}
	scene.placeScenery(12, 27, 1, 1, jadeDragonPieces(-2, 0)...)
	scene.placeScenery(34, 22, 1, 1, jadeDragonPieces(0, 2)...)

	applyTowerPadsAndFinalize(scene, route)
}

// NewTowerFloorMap 根据塔层循环构建 3 套风格迥异且带强制绕行路线的妖塔地图
func NewTowerFloorMap(mapID int32, floor int32) *MapScene {
	scene := NewMapScene(mapID, TowerFloorMapName(floor))
	scene.SetMapSize(TowerGridWidth, TowerGridHeight)
	scene.SetMapBackground(changanWater)

	switch TowerFloorStyle(floor) {
	case 1:
		buildTowerStyleCorridor(scene)
	case 2:
		buildTowerStylePalace(scene)
	default:
		buildTowerStyleBridge(scene)
	}
	return scene
}
