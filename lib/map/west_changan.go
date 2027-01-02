package tw_map

import "tw_wind/lib/npc"

const (
	WestChanganMapID  int32 = 6  // 西长安城一线地图 ID（避开 70030 占用的 MapID 5）
	WestChanganSpawnX int16 = 41 // 自长安西门进入西长安城的默认出生 X（门楼东侧路面）
	WestChanganSpawnY int16 = 31 // 自长安西门进入西长安城的默认出生 Y
	WestChanganExitX  int16 = 44 // 西长安城返回长安城的传送格 X（大路东端官方传送阵位置）
	WestChanganExitY  int16 = 31 // 西长安城返回长安城的传送格 Y
	westChanganWidth  int16 = 51 // 西长安城地图总宽
	westChanganHeight int16 = 48 // 西长安城地图总高
	westChanganPlayX1 int16 = 49 // 西长安城可游玩最大 X
	westChanganPlayY1 int16 = 46 // 西长安城可游玩最大 Y

	wcGrassBase      int16 = 473 // 翠绿草坪底纹
	wcSandLight      int16 = 483 // 浅色土坪瓦片
	wcSandWarm       int16 = 479 // 暖色土坪瓦片
	wcSandEdgeA      int16 = 488 // 土坪夹草过渡瓦片甲
	wcSandEdgeB      int16 = 489 // 土坪夹草过渡瓦片乙
	wcSandEdgeC      int16 = 490 // 土坪夹草过渡瓦片丙
	wcDarkSoil       int16 = 401 // 栅栏下深色土带
	wcRoadMidA       int16 = 491 // 大路中段红砖甲
	wcRoadMidB       int16 = 492 // 大路中段红砖乙
	wcRoadCurbA      int16 = 495 // 大路路沿红砖甲
	wcRoadCurbB      int16 = 496 // 大路路沿红砖乙
	wcWallMerlonSeg  int16 = 560 // 西北红褐砖城墙带白石垛口段
	wcWallFlatSeg    int16 = 561 // 西北红褐砖城墙平顶白石压顶段
	wcWallCorner     int16 = 562 // 西北红褐砖城墙北转角段
	wcPlasterCap     int16 = 252 // 东北灰泥围墙青砖压顶
	wcPlasterSmooth  int16 = 254 // 东北灰泥围墙素面抹灰中段
	wcPlasterBase    int16 = 257 // 东北灰泥围墙灰砖下段
	wcStoneStepL     int16 = 76  // 东北墙下石阶左扶手
	wcStoneStepR     int16 = 78  // 东北墙下石阶右扶手
	wcStoneDrum      int16 = 422 // 东北石阶抱鼓石
	wcBigLanternTop  int16 = 270 // 立杆大红宫灯灯笼
	wcYellowLeafA    int16 = 449 // 黄绿大树冠片甲
	wcYellowLeafB    int16 = 450 // 黄绿大树冠片乙
	wcYellowLeafC    int16 = 451 // 黄绿大树冠片丙
	wcYellowLeafD    int16 = 452 // 黄绿大树冠片丁
	wcYellowTrunk    int16 = 444 // 黄绿大树树干
	wcTreeTrunk      int16 = 260 // 通用棕色树干
	wcPinkBlossomA   int16 = 266 // 桃花簇甲
	wcPinkBlossomB   int16 = 267 // 桃花簇乙
	wcWeaponRack     int16 = 412 // 兵器木架
	wcCauldron       int16 = 273 // 黑漆丹炉
	wcStoneAnvil     int16 = 334 // 铁匠石砧
	wcFernPlant      int16 = 417 // 阔叶蕨丛
	wcBoardFace      int16 = 268 // 棕色木质告示牌板面
	wcWoodPost       int16 = 120 // 棕色圆木立柱
	wcPicketTip      int16 = 122 // 尖顶木栅立桩尖头
	wcCrossBar       int16 = 136 // 灯架斜伸横梁
	wcRailBack       int16 = 139 // 木框反斜横木
	wcCrossedLogs    int16 = 140 // 交叉原木堆
	wcGreyRockA      int16 = 43  // 栅栏脚浅灰圆石甲
	wcGreyRockB      int16 = 44  // 栅栏脚浅灰圆石乙
	wcFenceX         int16 = 392 // 木叉栅栏
	wcWoodWall       int16 = 287 // 东侧木屋立墙
	wcBrownRoofRidge int16 = 443 // 褐瓦屋面金脊段
	wcBluePillarLamp int16 = 416 // 蓝顶石柱灯罩
	wcStoneBaseA     int16 = 233 // 蓝顶石灯灰石基座甲
	wcStoneBaseB     int16 = 235 // 蓝顶石灯灰石基座乙
	wcStoneWell      int16 = 319 // 远东南古石井
	wcSunflower      int16 = 421 // 向日葵
	wcShrubBush      int16 = 423 // 矮灌木
	wcLowGreenBush   int16 = 261 // 墙根翠绿灌丛
	wcWheatClump     int16 = 159 // 金黄麦丛
	wcWheatStalk     int16 = 36  // 高株麦穗
	wcLowBrickWall   int16 = 284 // 南侧麦地灰砖矮墙
)

// wcGateWings 东南跨路三段式红瓦门楼配置，大路自中翼下方穿过
var wcGateWings = []changanWestGateWing{
	{x: 39, y: 26, span: 4, liftY: 0, withPillars: true, shiftX: 0, shiftY: 0},
	{x: 39, y: 32, span: 5, liftY: 8, withPillars: true, shiftX: 0, shiftY: 0},
	{x: 39, y: 35, span: 3, liftY: 0, withPillars: true, shiftX: 0, shiftY: 0},
}

// NewWestChanganMap 构建西长安城一线地图（MapID: 6）
func NewWestChanganMap() *MapScene {
	scene := NewMapScene(WestChanganMapID, "西长安城一线")
	scene.SetMapSize(westChanganWidth, westChanganHeight)
	scene.SetMapBackground(wcGrassBase)
	scene.clearRect(westChanganPlayX1+1, 0, westChanganWidth-1, westChanganHeight-1)
	scene.clearRect(0, westChanganPlayY1+1, westChanganWidth-1, westChanganHeight-1)

	// 中央土坪与东市土院（内层 2x2 棋盘交替斑驳，外圈土夹草过渡瓦片形成参差边缘）
	paintMottledSand(scene, 6, 6, 25, 24)
	paintMottledSand(scene, 32, 12, 46, 21)
	scene.fillRect(23, 11, 24, 18, wcDarkSoil, false)

	// 东北花坛前单排黄砖台沿与前缘青石条阶，后方保持翠绿花圃底色
	scene.fillRect(8, 4, 16, 4, changanPlotBorder, false)
	scene.fillRect(7, 5, 16, 5, changanBridgeDeck, false)

	// 红棕砖大路（上下沿深色路沿砖，中间三行交替浅红砖）
	for x := int16(1); x <= 47; x++ {
		curbTop := wcRoadCurbA
		curbBot := wcRoadCurbB
		if x%2 == 1 {
			curbTop = wcRoadCurbB
			curbBot = wcRoadCurbA
		}
		scene.fillRect(x, 29, x, 29, curbTop, false)
		scene.fillRect(x, 33, x, 33, curbBot, false)
		for y := int16(30); y <= 32; y++ {
			tile := wcRoadMidA
			if (x+y)%2 == 1 {
				tile = wcRoadMidB
			}
			scene.fillRect(x, y, x, y, tile, false)
		}
	}

	// 西南双层立体灰石阶梯平台
	scene.fillRect(15, 39, 21, 46, changanCourtGrey, false)
	placeGroundDecor(scene, 20, 45, 5, 5, raisedBoxPieces(5, 5, 6, stoneBoxSkin)...)
	placeGroundDecor(scene, 19, 45, 3, 4, raisedBoxPieces(3, 4, 12, stoneBoxSkin)...)

	// 西北连续红褐砖白石垛口城墙（两格一垛口无缝衔接至石狮后方）与东北连续素面灰泥围墙
	scene.placeSceneryPreservingDecor(0, 0, 1, 1, wcCornerWallPieces()...)
	for y := int16(2); y <= 28; y += 2 {
		scene.placeSceneryPreservingDecor(0, y, 1, 2, wcWestWallMerlonPieces()...)
	}
	for x := int16(1); x <= 40; x++ {
		scene.placeSceneryPreservingDecor(x, 0, 1, 1, wcNorthWallSegPieces()...)
	}

	// 东北墙下左右石阶、双立杆红宫灯、花圃红幡与双小灯笼木T架
	placeScenery(scene, 7, 2, 1, 1,
		standingSprite(wcStoneStepL, 4, 27, -6, 0, 0),
		standingSprite(wcStoneStepR, 6, 39, 6, 4, 0),
	)
	placeScenery(scene, 17, 3, 1, 1,
		standingSprite(wcStoneDrum, 8, 22, -4, 4, 0),
		standingSprite(wcStoneStepL, 4, 27, -2, -2, 0),
		standingSprite(wcStoneStepR, 6, 39, 8, 2, 0),
	)
	placeScenery(scene, 8, 1, 1, 1, wcPalaceLanternPieces()...)
	placeScenery(scene, 16, 1, 1, 1, wcPalaceLanternPieces()...)
	placeScenery(scene, 9, 3, 1, 1, signPolePieces(0, 2)...)
	placeScenery(scene, 14, 3, 1, 1, signPolePieces(0, 2)...)
	placeScenery(scene, 12, 2, 1, 1,
		standingSprite(wcSunflower, 5, 39, -12, 0, 0),
		standingSprite(wcSunflower, 5, 39, 4, 4, 0),
	)
	placeScenery(scene, 19, 2, 1, 1, shiftPieces(wcLanternTPostPieces(), 0, -10)...)

	// 西北白山墙青灰瓦小屋、盛开桃花树、木桌木椅、双兵器架、阔叶蕨、丹炉、石砧与秋枫
	scene.placeSceneryPreservingDecor(2, 6, 2, 4, wcNorthGrayCottagePieces()...)
	placeScenery(scene, 4, 3, 1, 1, wcPeachTreePieces()...)
	placeScenery(scene, 5, 6, 1, 1,
		standingSprite(changanWoodTableLeft, 23, 24, -4, 0, 0),
		standingSprite(changanWoodTable, 10, 24, -4, 0, 0),
	)
	placeScenery(scene, 6, 6, 1, 1, standingSprite(changanWoodChair, 7, 21, 0, 2, 0))
	placeScenery(scene, 2, 8, 1, 1, standingSprite(wcFernPlant, 20, 31, 0, 2, 0))
	placeScenery(scene, 1, 10, 1, 1, standingSprite(wcWeaponRack, 20, 43, 0, 0, 0))
	placeScenery(scene, 1, 12, 1, 1, standingSprite(wcLowGreenBush, 12, 14, 2, 2, 0))
	placeScenery(scene, 2, 14, 1, 1, standingSprite(wcCauldron, 15, 28, 0, 2, 0))
	placeScenery(scene, 3, 15, 1, 1, standingSprite(wcStoneAnvil, 14, 14, 0, 2, 0))
	placeScenery(scene, 1, 16, 1, 1, mapleTreePieces()...)
	placeScenery(scene, 3, 19, 1, 1, standingSprite(wcWeaponRack, 16, 42, 0, 2, 0))

	// 黄绿大树、东厢褐瓦木屋、双层圆形竹菜架、竹簸箕与木桩护栏
	placeScenery(scene, 21, 3, 1, 1, wcYellowTreePieces()...)
	scene.placeSceneryPreservingDecor(34, 6, 3, 2, wcEastWoodHousePieces()...)
	placeScenery(scene, 31, 8, 1, 1, wcTallBambooRackPieces()...)
	placeScenery(scene, 30, 9, 1, 1, wcTallBambooRackPieces()...)
	placeScenery(scene, 29, 10, 1, 1, wcLowBambooTubPieces()...)
	placeScenery(scene, 27, 12, 1, 1, wcWoodPostFencePieces()...)

	// 中部稀疏木叉栅栏、鹅卵石脚石、交叉原木与第二株秋枫
	for _, fy := range []int16{11, 13, 15, 17} {
		placeScenery(scene, 23, fy, 1, 1, wcSingleXFencePieces(fy%4 == 3)...)
	}
	placeGroundDecor(scene, 24, 15, 1, 1, standingSprite(wcCrossedLogs, 10, 12, 0, 0, 0))
	placeScenery(scene, 26, 12, 1, 1, mapleTreePieces()...)

	// 熊猫红瓦铺（去除左侧多余黑陶瓮）、并排双木桶与东南古石井
	scene.placeSceneryPreservingDecor(30, 20, 3, 2, wcPandaShopPieces()...)
	placeScenery(scene, 29, 22, 1, 1, standingSprite(changanBasket, 8, 22, -4, 2, 0))
	placeScenery(scene, 30, 22, 1, 1, standingSprite(changanBasket, 8, 22, 2, 4, 0))
	placeScenery(scene, 44, 17, 1, 1, standingSprite(wcStoneWell, 14, 20, 0, 2, 0))

	// 金石狮、三座棕色立柱木告示牌与三桩尖顶木栅栏
	placeScenery(scene, 3, 26, 2, 2, stoneLionPieces(4, -2, false)...)
	placeScenery(scene, 2, 24, 1, 1, standingSprite(wcLowGreenBush, 12, 14, 0, 2, 0))
	placeScenery(scene, 4, 24, 1, 1, wcNoticeBoardPieces(true)...)
	placeScenery(scene, 8, 33, 1, 1, wcNoticeBoardPieces(false)...)
	placeScenery(scene, 19, 34, 1, 1, wcNoticeBoardPieces(false)...)
	placeScenery(scene, 21, 34, 1, 1, wcPicketFencePieces()...)

	// 东南跨路三段式红瓦门楼，放置后重新打开路面通道
	for _, wing := range wcGateWings {
		scene.placeSceneryPreservingDecor(wing.x, wing.y, 1, wing.span, westPalaceGatePieces(wing)...)
	}
	scene.setObstacleRect(39, 29, 39, 33, false)

	// 南侧褐瓦左厢与红瓦右厢联排民居、门前青陶坛及第三株秋枫
	scene.placeSceneryPreservingDecor(25, 42, 2, 2, wcSouthBrownWingPieces()...)
	scene.placeSceneryPreservingDecor(26, 40, 2, 2, wcPandaShopPieces()...)
	placeScenery(scene, 28, 40, 1, 1, standingSprite(changanSmallJar, 6, 17, 4, 2, 0))
	placeScenery(scene, 37, 38, 1, 1, mapleTreePieces()...)

	// 蓝顶石柱灯与南侧金黄麦田
	for _, p := range [][2]int16{{27, 36}, {35, 38}, {41, 39}, {43, 37}, {44, 25}} {
		placeScenery(scene, p[0], p[1], 1, 1, wcBluePillarPieces()...)
	}
	for _, wh := range [][2]int16{{41, 41}, {42, 40}, {43, 39}} {
		placeGroundDecor(scene, wh[0], wh[1], 1, 1,
			standingSprite(wcWheatClump, 13, 19, 0, 2, 0),
			standingSprite(wcWheatStalk, 12, 29, -4, 0, 0),
		)
	}

	// 东界边缘绿植（避开东南门楼、蓝顶石灯与出口大路）
	for _, t := range [][2]int16{{48, 8}, {48, 13}} {
		placeScenery(scene, t[0], t[1], 2, 2, bigGreenTreePieces()...)
	}
	for _, sh := range [][2]int16{{45, 23}, {25, 35}} {
		placeScenery(scene, sh[0], sh[1], 1, 1, standingSprite(wcShrubBush, 19, 28, 0, 2, 0))
	}

	// 东北花圃繁花与草坪点缀（避开左右石阶与立杆占格，东市土院保持洁净沙面）
	for _, s := range []changanFlowerSpot{
		{9, 2, changanFlowerOrange}, {10, 2, changanFlowerRed}, {10, 3, changanPotFlowers},
		{13, 3, wcPinkBlossomA}, {15, 2, changanFlowerRed}, {15, 3, changanFlowerOrange},
		{28, 12, wcPinkBlossomA}, {28, 13, changanPotFlowers},
		{19, 35, changanFlowerOrange}, {41, 29, changanFlowerOrange},
		{10, 12, changanGrassSpecks}, {14, 18, changanGrassSpecks}, {18, 14, changanGrassSpecks},
		{12, 22, changanGrassSpecks}, {6, 28, changanGrassSpecks}, {31, 14, changanGrassSpecks},
		{35, 11, changanGrassSpecks}, {34, 24, changanGrassSpecks}, {4, 35, changanGrassSpecks},
		{12, 37, changanGrassSpecks}, {32, 36, changanGrassSpecks}, {39, 27, changanGrassSpecks},
	} {
		placeGroundDecor(scene, s.x, s.y, 1, 1, flowerPieces(0, 0, 0, 0, 1, s.image)...)
	}

	// 传送门置于大路东端门楼东侧官方传送阵位置 (44, 31)，返回长安城西门内侧 (5, 47)
	scene.SetCoordContent(WestChanganExitX, WestChanganExitY, "portal", ChanganMapID, int16(5), int16(47), "西长安城·长安城")

	// 四周边界封闭阻挡
	scene.setObstacleRect(0, 0, westChanganPlayX1, 0, true)
	scene.setObstacleRect(0, westChanganPlayY1, westChanganPlayX1, westChanganPlayY1, true)
	scene.setObstacleRect(0, 0, 0, westChanganPlayY1, true)
	scene.setObstacleRect(westChanganPlayX1, 0, westChanganPlayX1, westChanganPlayY1, true)

	scene.SetCoordContent(WestChanganSpawnX, WestChanganSpawnY, "spawn")

	for _, n := range loadMapNPCsFromRegistry(WestChanganMapID) {
		scene.AddNPC(n)
	}
	return scene
}

// paintMottledSand 铺设带 2x2 深浅棋盘感及参差土夹草边缘的土坪区域
func paintMottledSand(scene *MapScene, x0, y0, x1, y1 int16) {
	edges := [3]int16{wcSandEdgeA, wcSandEdgeB, wcSandEdgeC}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if x == x0 || x == x1 || y == y0 || y == y1 {
				if (x*5+y*3)%4 == 0 {
					continue
				}
				scene.fillRect(x, y, x, y, edges[(x*7+y*13)%3], false)
				continue
			}
			tile := wcSandWarm
			if ((x/2)+(y/2))%2 == 0 {
				tile = wcSandLight
			}
			scene.fillRect(x, y, x, y, tile, false)
		}
	}
}

// loadMapNPCsFromRegistry 从 NPC 注册表加载指定地图的常驻 NPC 列表
func loadMapNPCsFromRegistry(mapID int32) []MapNPC {
	specs := npc.GetMapSpecs(mapID)
	result := make([]MapNPC, 0, len(specs))
	for _, spec := range specs {
		var parts []NPCAppearancePart
		if len(spec.Parts) > 0 {
			parts = make([]NPCAppearancePart, 0, len(spec.Parts))
			for _, pt := range spec.Parts {
				parts = append(parts, NPCAppearancePart{
					Slot:    pt.Slot,
					ImageID: pt.ImageID,
				})
			}
		}
		result = append(result, MapNPC{
			ID:              spec.ID,
			Name:            spec.Name,
			ModelID:         spec.ModelID,
			X:               spec.X,
			Y:               spec.Y,
			InteractionType: spec.InteractionType,
			WeaponClass:     spec.WeaponClass,
			Parts:           parts,
		})
	}
	return result
}

// wcCornerWallPieces 西北城墙北端转角红褐砖垛口切片
func wcCornerWallPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(wcWallCorner, 19, 51, 0, 0, 0),
	}
}

// wcWestWallFlatPieces 西北红褐砖城墙平顶白石压顶段切片
func wcWestWallFlatPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(wcWallFlatSeg, 0, 42, -10, 0, 0),
	}
}

// wcWestWallMerlonPieces 西北红褐砖城墙凸起白石垛口段切片
func wcWestWallMerlonPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(wcWallMerlonSeg, 0, 57, -10, 0, 0),
	}
}

// wcNorthWallSegPieces 东北连续灰砖底素面抹灰青瓦压顶围墙单格双列切片
func wcNorthWallSegPieces() []SpritePiece {
	var pieces []SpritePiece
	for _, col := range [2][2]int16{{-10, -5}, {0, 0}} {
		ox, oy := col[0], col[1]
		pieces = append(pieces,
			standingSprite(wcPlasterBase, 0, 9, ox, oy, 0),
			standingSprite(wcPlasterBase, 0, 9, ox, oy-9, 0),
			standingSprite(wcPlasterSmooth, 0, 9, ox, oy-18, 0),
			standingSprite(wcPlasterCap, 0, 9, ox, oy-27, 0),
		)
	}
	return pieces
}

// wcNorthGrayCottagePieces 西北白灰山墙青灰瓦顶民居切片（锚于前左角 (2,6) 以避免被西侧城墙遮盖）
func wcNorthGrayCottagePieces() []SpritePiece {
	raw := []SpritePiece{
		{ImageID: changanCreamFill, OffsetX: 27, OffsetY: -34, Transform: pieceMirror},
		{ImageID: changanCreamFill, OffsetX: 17, OffsetY: -29, Transform: pieceMirror},
		{ImageID: changanCreamGable, OffsetX: 22, OffsetY: -47, Transform: pieceMirror},
		{ImageID: changanCreamFill, OffsetX: -18, OffsetY: -29, Transform: 0},
		{ImageID: changanCreamFill, OffsetX: -8, OffsetY: -34, Transform: 0},
		{ImageID: changanCreamFill, OffsetX: 2, OffsetY: -39, Transform: 0},
		{ImageID: changanCreamFill, OffsetX: 12, OffsetY: -44, Transform: 0},
		{ImageID: changanDarkLattice, OffsetX: -14, OffsetY: -33, Transform: 0},
		{ImageID: changanHallLattice, OffsetX: 8, OffsetY: -43, Transform: 0},
		{ImageID: changanDarkRoof, OffsetX: -36, OffsetY: -72, Transform: pieceMirror},
		{ImageID: changanDarkRoof, OffsetX: -26, OffsetY: -67, Transform: pieceMirror},
		{ImageID: changanDarkRoof, OffsetX: -16, OffsetY: -62, Transform: pieceMirror},
		{ImageID: changanDarkRoof, OffsetX: -6, OffsetY: -57, Transform: pieceMirror},
		{ImageID: changanDarkRoof, OffsetX: 4, OffsetY: -52, Transform: pieceMirror},
		{ImageID: changanHallRidgeBeam, OffsetX: -34, OffsetY: -76, Transform: pieceMirror},
		{ImageID: changanHallRidgeBeam, OffsetX: -24, OffsetY: -71, Transform: pieceMirror},
		{ImageID: changanHallRidgeBeam, OffsetX: -14, OffsetY: -66, Transform: pieceMirror},
		{ImageID: changanHallRidge, OffsetX: -52, OffsetY: -66, Transform: 0},
	}
	return shiftPieces(raw, 0, -10)
}

// wcLanternTPostPieces 东北围墙旁悬挂双小红灯笼的木质横梁立架
func wcLanternTPostPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(wcWoodPost, 2, 12, 0, 2, 0),
		standingSprite(wcWoodPost, 2, 12, 0, -9, 0),
		standingSprite(wcWoodPost, 2, 12, 0, -20, 0),
		standingSprite(wcWoodPost, 2, 12, 0, -31, 0),
		standingSprite(wcCrossBar, 0, 8, -4, -36, 0),
		standingSprite(wcCrossBar, 0, 8, 3, -40, 0),
		standingSprite(wcCrossBar, 0, 8, 10, -44, 0),
		standingSprite(changanSmallLantern, 3, 19, 4, -23, 0),
		standingSprite(changanSmallLantern, 3, 19, 12, -27, 0),
	}
}

// wcNoticeBoardPieces 棕色双木柱横梁告示牌，可选延伸右侧拴马矮横栏
func wcNoticeBoardPieces(withSideRail bool) []SpritePiece {
	pieces := []SpritePiece{
		standingSprite(wcWoodPost, 2, 12, -8, -4, 0),
		standingSprite(wcWoodPost, 2, 12, -8, -15, 0),
		standingSprite(wcWoodPost, 2, 12, -8, -26, 0),
		{ImageID: wcBoardFace, OffsetX: -8, OffsetY: -44, Transform: 0},
		standingSprite(changanFenceRail, 0, 2, -8, -36, 0),
		standingSprite(changanFenceRail, 0, 2, 0, -32, 0),
		standingSprite(wcWoodPost, 2, 12, 8, 4, 0),
		standingSprite(wcWoodPost, 2, 12, 8, -7, 0),
		standingSprite(wcWoodPost, 2, 12, 8, -18, 0),
	}
	if withSideRail {
		pieces = append(pieces,
			standingSprite(changanFenceRail, 0, 2, 9, -2, 0),
			standingSprite(wcWoodPost, 2, 12, 18, 9, 0),
		)
	}
	return pieces
}

// wcPicketFencePieces 第三座告示牌东南侧的三桩尖顶竖木栅栏
func wcPicketFencePieces() []SpritePiece {
	var pieces []SpritePiece
	for i, step := range [3][2]int16{{-8, -4}, {0, 0}, {8, 4}} {
		ox, oy := step[0], step[1]
		if i < 2 {
			pieces = append(pieces, standingSprite(changanFenceRail, 0, 2, ox+1, oy-9, 0))
		}
		pieces = append(pieces,
			standingSprite(wcWoodPost, 2, 12, ox, oy, 0),
			standingSprite(wcPicketTip, 3, 13, ox, oy-11, 0),
		)
	}
	return pieces
}

// wcSingleXFencePieces 中央土坪东侧单组木叉护栏与脚边浅灰鹅卵石
func wcSingleXFencePieces(withRock bool) []SpritePiece {
	pieces := []SpritePiece{
		standingSprite(changanFenceRail, 5, 3, -5, -10, 0),
		standingSprite(changanFenceRail, 5, 3, 5, -15, 0),
		standingSprite(wcFenceX, 10, 28, 0, 2, 0),
	}
	if withRock {
		pieces = append(pieces,
			standingSprite(wcGreyRockA, 7, 14, 7, 4, 0),
			standingSprite(wcGreyRockB, 4, 10, -7, 5, 0),
		)
	}
	return pieces
}

// wcTallBambooRackPieces 东厢褐瓦屋前双层大圆竹匾晾菜木架
func wcTallBambooRackPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(changanGreenTub, 19, 19, 0, 0, 0),
		standingSprite(changanGreenTub, 19, 19, 0, -13, 0),
		standingSprite(wcWoodPost, 2, 12, -16, 1, 0),
		standingSprite(wcWoodPost, 2, 12, -16, -11, 0),
		standingSprite(wcWoodPost, 2, 12, 16, 1, 0),
		standingSprite(wcWoodPost, 2, 12, 16, -11, 0),
		standingSprite(wcWoodPost, 2, 12, -2, 6, 0),
		standingSprite(wcWoodPost, 2, 12, -2, -6, 0),
	}
}

// wcLowBambooTubPieces 东厢菜架西南侧带木脚的单层大圆青菜竹匾
func wcLowBambooTubPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(wcWoodPost, 2, 12, -12, 2, 0),
		standingSprite(wcWoodPost, 2, 12, 10, 2, 0),
		standingSprite(changanGreenTub, 19, 19, 0, -4, 0),
	}
}

// wcWoodPostFencePieces 西市仙子身后连接枫树与菜架的竖桩木护栏
func wcWoodPostFencePieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(wcWoodPost, 2, 12, -8, 4, 0),
		standingSprite(wcRailBack, 5, 3, -3, -4, 0),
		standingSprite(wcWoodPost, 2, 12, 2, -1, 0),
		standingSprite(wcRailBack, 5, 3, 7, -9, 0),
		standingSprite(wcWoodPost, 2, 12, 12, -6, 0),
	}
}

// wcBluePillarPieces 蓝顶灰石基座宫灯柱
func wcBluePillarPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(wcStoneBaseB, 5, 13, -3, 2, 0),
		standingSprite(wcStoneBaseA, 5, 13, 3, 2, 0),
		standingSprite(wcStoneBaseB, 5, 13, -3, -8, 0),
		standingSprite(wcStoneBaseA, 5, 13, 3, -8, 0),
		standingSprite(wcBluePillarLamp, 17, 30, 0, -14, 0),
	}
}

// wcPalaceLanternPieces 东北围墙前朱红高杆大宫灯
func wcPalaceLanternPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(changanLanternPole, 8, 49, 0, 2, 0),
		standingSprite(wcBigLanternTop, 12, 29, 0, -28, 0),
	}
}

// wcPeachTreePieces 西北屋右繁花似锦的粉红大桃树
func wcPeachTreePieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(wcTreeTrunk, 27, 68, 0, 4, 0),
		standingSprite(wcPinkBlossomA, 9, 13, -22, -24, 0),
		standingSprite(wcPinkBlossomB, 8, 10, 22, -24, 0),
		standingSprite(wcPinkBlossomA, 9, 13, -12, -30, 0),
		standingSprite(wcPinkBlossomB, 8, 10, 12, -30, 0),
		standingSprite(wcPinkBlossomA, 9, 13, 0, -32, 0),
		standingSprite(wcPinkBlossomB, 8, 10, -24, -36, 0),
		standingSprite(wcPinkBlossomA, 9, 13, 20, -38, 0),
		standingSprite(wcPinkBlossomA, 9, 13, -10, -40, 0),
		standingSprite(wcPinkBlossomB, 8, 10, 10, -40, 0),
		standingSprite(wcPinkBlossomA, 9, 13, -18, -46, 0),
		standingSprite(wcPinkBlossomB, 8, 10, 16, -46, 0),
		standingSprite(wcPinkBlossomA, 9, 13, 0, -48, 0),
		standingSprite(wcPinkBlossomA, 9, 13, -10, -54, 0),
		standingSprite(wcPinkBlossomB, 8, 10, 10, -54, 0),
		standingSprite(wcPinkBlossomA, 9, 13, 0, -60, 0),
		standingSprite(changanFlowerRed, 8, 13, -16, -34, 0),
		standingSprite(changanFlowerRed, 8, 13, 14, -32, 0),
		standingSprite(changanPotFlowers, 8, 14, -6, -44, 0),
		standingSprite(changanPotFlowers, 8, 14, 10, -44, 0),
	}
}

// wcYellowTreePieces 东北右石阶旁探出粉花枝的黄绿冠大树
func wcYellowTreePieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(wcYellowTrunk, 15, 46, 0, 4, 0),
		standingSprite(wcYellowLeafC, 19, 24, -14, -24, 0),
		standingSprite(wcYellowLeafD, 20, 28, 14, -24, 0),
		standingSprite(wcYellowLeafA, 19, 24, -8, -40, 0),
		standingSprite(wcYellowLeafB, 20, 28, 8, -42, 0),
		standingSprite(wcPinkBlossomA, 9, 13, -22, -30, 0),
		standingSprite(wcPinkBlossomB, 8, 10, -28, -26, 0),
	}
}

// wcPandaShopPieces 熊猫摊主红瓦金脊小铺切片（不含左外侧黑陶瓮）
func wcPandaShopPieces() []SpritePiece {
	return []SpritePiece{
		{ImageID: changanCreamFill, OffsetX: 27, OffsetY: -34, Transform: pieceMirror},
		{ImageID: changanCreamFill, OffsetX: 17, OffsetY: -29, Transform: pieceMirror},
		{ImageID: changanDarkLattice, OffsetX: 26, OffsetY: -36, Transform: pieceMirror},
		{ImageID: changanCreamFill, OffsetX: -18, OffsetY: -29, Transform: 0},
		{ImageID: changanCreamFill, OffsetX: -8, OffsetY: -34, Transform: 0},
		{ImageID: changanCreamFill, OffsetX: 2, OffsetY: -39, Transform: 0},
		{ImageID: changanHallDoor, OffsetX: -12, OffsetY: -33, Transform: 0},
		{ImageID: changanPillarBase, OffsetX: -22, OffsetY: -20, Transform: 0},
		{ImageID: changanPalacePillar, OffsetX: -21, OffsetY: -32, Transform: 0},
		{ImageID: changanPalacePillar, OffsetX: -21, OffsetY: -42, Transform: 0},
		{ImageID: changanPillarBase, OffsetX: 8, OffsetY: -35, Transform: 0},
		{ImageID: changanPalacePillar, OffsetX: 9, OffsetY: -47, Transform: 0},
		{ImageID: changanPalacePillar, OffsetX: 9, OffsetY: -57, Transform: 0},
		{ImageID: changanPalaceEaveMid, OffsetX: -30, OffsetY: -68, Transform: 0},
		{ImageID: changanPalaceEaveMid, OffsetX: -40, OffsetY: -63, Transform: 0},
		{ImageID: changanPalaceEaveEnd, OffsetX: -60, OffsetY: -61, Transform: 0},
		{ImageID: changanHallRoof, OffsetX: -26, OffsetY: -67, Transform: pieceMirror},
		{ImageID: changanHallRoof, OffsetX: -16, OffsetY: -62, Transform: pieceMirror},
		{ImageID: changanHallRoof, OffsetX: -6, OffsetY: -57, Transform: pieceMirror},
		{ImageID: changanHallRoof, OffsetX: 4, OffsetY: -52, Transform: pieceMirror},
		{ImageID: changanSmallLantern, OffsetX: -48, OffsetY: -32, Transform: 0},
		{ImageID: changanSmallLantern, OffsetX: -20, OffsetY: -30, Transform: 0},
		{ImageID: changanSmallLantern, OffsetX: 10, OffsetY: -45, Transform: 0},
	}
}

// wcEastWoodHousePieces 东厢金脊深褐瓦木屋切片（保留 441..443 原生深褐瓦面，不覆红瓦）
func wcEastWoodHousePieces() []SpritePiece {
	return []SpritePiece{
		{ImageID: wcWoodWall, OffsetX: -38, OffsetY: -34, Transform: 0},
		{ImageID: wcWoodWall, OffsetX: -28, OffsetY: -29, Transform: 0},
		{ImageID: wcBrownRoofRidge, OffsetX: -26, OffsetY: -36, Transform: 0},
		{ImageID: wcWoodWall, OffsetX: -18, OffsetY: -29, Transform: 0},
		{ImageID: wcWoodWall, OffsetX: -8, OffsetY: -34, Transform: 0},
		{ImageID: wcWoodWall, OffsetX: 2, OffsetY: -39, Transform: 0},
		{ImageID: changanHallLattice, OffsetX: -28, OffsetY: -38, Transform: 0},
		{ImageID: changanHallDoor, OffsetX: -10, OffsetY: -33, Transform: 0},
		{ImageID: changanHallLattice, OffsetX: 0, OffsetY: -38, Transform: 0},
		{ImageID: wcBrownRoofRidge, OffsetX: -22, OffsetY: -72, Transform: 0},
		{ImageID: changanPalaceEaveMid, OffsetX: -32, OffsetY: -67, Transform: 0},
		{ImageID: changanPalaceEaveMid, OffsetX: -42, OffsetY: -62, Transform: 0},
		{ImageID: changanPalaceEaveEnd, OffsetX: -60, OffsetY: -60, Transform: 0},
	}
}

// wcSouthBrownWingPieces 南侧联排民居左翼金脊深褐瓦木厢切片
func wcSouthBrownWingPieces() []SpritePiece {
	return []SpritePiece{
		{ImageID: wcWoodWall, OffsetX: -36, OffsetY: -32, Transform: 0},
		{ImageID: wcWoodWall, OffsetX: -24, OffsetY: -27, Transform: 0},
		{ImageID: wcBrownRoofRidge, OffsetX: -24, OffsetY: -34, Transform: 0},
		{ImageID: wcWoodWall, OffsetX: -14, OffsetY: -29, Transform: 0},
		{ImageID: wcWoodWall, OffsetX: -4, OffsetY: -34, Transform: 0},
		{ImageID: changanDarkLattice, OffsetX: -14, OffsetY: -32, Transform: 0},
		{ImageID: wcBrownRoofRidge, OffsetX: -20, OffsetY: -70, Transform: 0},
		{ImageID: changanPalaceEaveMid, OffsetX: -30, OffsetY: -65, Transform: 0},
		{ImageID: changanPalaceEaveMid, OffsetX: -40, OffsetY: -60, Transform: 0},
		{ImageID: changanPalaceEaveEnd, OffsetX: -58, OffsetY: -58, Transform: 0},
	}
}
