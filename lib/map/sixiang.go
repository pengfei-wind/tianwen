package tw_map

// 太虚四象阵地图规格与关键点位坐标
const (
	SixiangGridWidth   int16 = 49
	SixiangGridHeight  int16 = 49
	SixiangPlayableMin int16 = 3
	SixiangPlayableMax int16 = 45

	SixiangSpawnX      int16 = 24
	SixiangSpawnY      int16 = 43
	SixiangGuideX      int16 = 26
	SixiangGuideY      int16 = 42
	SixiangExitPortalX int16 = 24
	SixiangExitPortalY int16 = 45

	SixiangCenterBossX int16 = 24
	SixiangCenterBossY int16 = 24
	SixiangChestX      int16 = 24
	SixiangChestY      int16 = 26
	SixiangHeartDemonX int16 = 24
	SixiangHeartDemonY int16 = 21

	SixiangAzureX     int16 = 40
	SixiangAzureY     int16 = 24
	SixiangWhiteX     int16 = 8
	SixiangWhiteY     int16 = 24
	SixiangBlackX     int16 = 24
	SixiangBlackY     int16 = 8
	SixiangVermilionX int16 = 40
	SixiangVermilionY int16 = 40
)

func fillSixiangWaterBackground(scene *MapScene) {
	scene.SetMapBackground(changanWater)
	scene.forEachCell(0, 0, SixiangGridWidth-1, SixiangGridHeight-1, func(x, y int16) {
		tex := changanWater
		if (x+2*y)%5 == 0 {
			tex = changanWaterRipple
		}
		scene.fillRect(x, y, x, y, tex, true)
	})
}

func paintSixiangWaterBanks(scene *MapScene, rects []walkableRect) {
	for _, r := range rects {
		for x := r.x0; x <= r.x1; x++ {
			if r.y1+1 < SixiangGridHeight && scene.IsObstacle(x, r.y1+1) && x%2 == 0 {
				scene.fillRect(x, r.y1+1, x, r.y1+1, changanBankFace, true)
			}
		}
		for y := r.y0; y <= r.y1; y++ {
			if r.x1+1 < SixiangGridWidth && scene.IsObstacle(x1Plus(r.x1), y) && y%2 == 0 {
				scene.fillRect(r.x1+1, y, r.x1+1, y, changanBankFace, true)
			}
		}
	}
}

func x1Plus(x int16) int16 {
	return x + 1
}

// NewSixiangMap 构建太虚四象阵对称箱庭秘境地图
func NewSixiangMap(mapID int32) *MapScene {
	scene := NewMapScene(mapID, "太虚四象阵")
	scene.SetMapSize(SixiangGridWidth, SixiangGridHeight)
	fillSixiangWaterBackground(scene)

	southPad := walkableRect{21, 40, 27, 45}
	southBridge := walkableRect{23, 28, 25, 40}
	southVermilionBridge := walkableRect{27, 41, 37, 43}
	vermilionIsland := walkableRect{37, 37, 44, 44}
	centerAltar := walkableRect{20, 20, 28, 28}
	eastBridge := walkableRect{28, 23, 37, 25}
	azureIsland := walkableRect{37, 20, 44, 28}
	westBridge := walkableRect{12, 23, 20, 25}
	whiteIsland := walkableRect{5, 20, 12, 28}
	northBridge := walkableRect{23, 12, 25, 20}
	blackIsland := walkableRect{20, 5, 28, 12}

	allWalkable := []walkableRect{
		southPad,
		southBridge,
		southVermilionBridge,
		vermilionIsland,
		centerAltar,
		eastBridge,
		azureIsland,
		westBridge,
		whiteIsland,
		northBridge,
		blackIsland,
	}

	// 石桥底色与中心纹路
	for _, br := range []walkableRect{southBridge, southVermilionBridge, eastBridge, westBridge, northBridge} {
		scene.fillRect(br.x0, br.y0, br.x1, br.y1, changanCurb, false)
		if br.x1-br.x0 > br.y1-br.y0 {
			midY := (br.y0 + br.y1) / 2
			scene.fillRect(br.x0, midY, br.x1, midY, changanBridgeDeck, false)
		} else {
			midX := (br.x0 + br.x1) / 2
			scene.fillRect(midX, br.y0, midX, br.y1, changanBridgeDeck, false)
		}
	}

	// 南岸入口台与中央太虚琉璃主坛
	scene.fillRect(southPad.x0, southPad.y0, southPad.x1, southPad.y1, changanPlotBorder, false)
	scene.fillRect(southPad.x0+1, southPad.y0+1, southPad.x1-1, southPad.y1-1, changanArenaTop, false)

	scene.fillRect(centerAltar.x0, centerAltar.y0, centerAltar.x1, centerAltar.y1, changanPlotBorder, false)
	scene.fillRect(centerAltar.x0+1, centerAltar.y0+1, centerAltar.x1-1, centerAltar.y1-1, changanArenaTop, false)
	scene.fillRect(centerAltar.x0+3, centerAltar.y0+3, centerAltar.x1-3, centerAltar.y1-3, changanBridgeDeck, false)

	// 四象浮岛主题地表
	scene.fillRect(azureIsland.x0, azureIsland.y0, azureIsland.x1, azureIsland.y1, changanPlotBorder, false)
	scene.fillRect(azureIsland.x0+1, azureIsland.y0+1, azureIsland.x1-1, azureIsland.y1-1, changanGrass, false)

	scene.fillRect(whiteIsland.x0, whiteIsland.y0, whiteIsland.x1, whiteIsland.y1, changanCurb, false)
	scene.fillRect(whiteIsland.x0+1, whiteIsland.y0+1, whiteIsland.x1-1, whiteIsland.y1-1, changanSandClearing, false)

	scene.fillRect(vermilionIsland.x0, vermilionIsland.y0, vermilionIsland.x1, vermilionIsland.y1, changanPlotBorder, false)
	scene.fillRect(vermilionIsland.x0+1, vermilionIsland.y0+1, vermilionIsland.x1-1, vermilionIsland.y1-1, changanSandClearing, false)
	scene.fillRect(vermilionIsland.x0+2, vermilionIsland.y0+2, vermilionIsland.x1-2, vermilionIsland.y1-2, changanArenaTop, false)

	scene.fillRect(blackIsland.x0, blackIsland.y0, blackIsland.x1, blackIsland.y1, changanCurb, false)
	scene.fillRect(blackIsland.x0+1, blackIsland.y0+1, blackIsland.x1-1, blackIsland.y1-1, changanGravel, false)

	paintSixiangWaterBanks(scene, allWalkable)

	// 装饰仅放置在阻挡水域格中，避免占用任何可行走桥面或浮岛
	for _, c := range [][2]int16{
		{16, 16}, {32, 16}, {16, 32}, {32, 32},
		{15, 36}, {33, 10}, {15, 10},
	} {
		scene.placeScenery(c[0], c[1], 1, 1, towerPillarPieces(0, 2)...)
	}
	for _, c := range [][2]int16{
		{18, 18}, {30, 18}, {18, 30}, {30, 30},
	} {
		scene.placeScenery(c[0], c[1], 1, 1, lanternPolePieces(0, 2)...)
	}
	scene.placeScenery(17, 13, 1, 1, jadeDragonPieces(-2, 0)...)
	scene.placeScenery(31, 35, 1, 1, jadeDragonPieces(0, 2)...)

	// 统一放开所有主路与浮岛通行权，并锁死外围边界
	for _, r := range allWalkable {
		scene.setObstacleRect(r.x0, r.y0, r.x1, r.y1, false)
	}
	scene.setObstacleRect(0, 0, SixiangGridWidth-1, SixiangPlayableMin-1, true)
	scene.setObstacleRect(0, SixiangPlayableMax+1, SixiangGridWidth-1, SixiangGridHeight-1, true)
	scene.setObstacleRect(0, 0, SixiangPlayableMin-1, SixiangGridHeight-1, true)
	scene.setObstacleRect(SixiangPlayableMax+1, 0, SixiangGridWidth-1, SixiangGridHeight-1, true)

	scene.SetCoordContent(SixiangSpawnX, SixiangSpawnY, "spawn")
	scene.SetCoordContent(SixiangExitPortalX, SixiangExitPortalY, "portal", ChanganMapID, int16(24), int16(21), "太虚四象阵·返回长安")
	return scene
}
