package tw_map

import "tw_wind/lib/npc"

// 长安城地图规格与出生点
const (
	ChanganMapID  int32 = 2  // 长安城地图 ID
	ChanganSpawnX int16 = 41 // 默认出生点 X
	ChanganSpawnY int16 = 40 // 默认出生点 Y

	changanMapWidth   int16 = 76 // 地图总宽度
	changanMapHeight  int16 = 84 // 地图总高度
	changanPlayableX1 int16 = 67 // 可行走最大 X
	changanPlayableY1 int16 = 77 // 可行走最大 Y

	changanPlaza        int16 = 471 // 主城中央石板广场地表纹理
	changanGrass        int16 = 474 // 绿化草坪地表纹理
	changanPlotBorder   int16 = 348 // 草坪外沿黄色镶边与运河沿岸压顶砖
	changanHerringbone  int16 = 314 // 人字形铺石路面
	changanCurb         int16 = 238 // 人字石路外围镶边马路牙石
	changanStoneStrip   int16 = 238 // 广场条形石道
	changanSandClearing int16 = 16  // 西北草坪菜摊前浅色沙土地面
	changanWater        int16 = 20  // 运河流动水面
	changanWaterRipple  int16 = 21  // 运河微波水面
	changanBankFace     int16 = 349 // 运河跌水侧立面金带装饰

	changanLotusFull        int16 = 65  // 运河盛开粉荷
	changanLotusMid         int16 = 66  // 运河中号粉荷
	changanLotusBud         int16 = 67  // 运河粉荷花苞
	changanRockery          int16 = 41  // 灰白假山石
	changanMossShrub        int16 = 73  // 苔石景观灌木
	changanFencePost        int16 = 117 // 矮木栅栏浅色立桩
	changanFenceRail        int16 = 138 // 矮木栅栏横杆
	changanRedJar           int16 = 209 // 暗红釉陶坛
	changanGatePillar       int16 = 438 // 城门石础朱红立柱
	changanBridgeDeck       int16 = 237 // 拱桥青石桥面
	changanBridgeRiser      int16 = 233 // 桥阶梯竖立面
	changanBridgeSideFace   int16 = 235 // 石台东侧立面
	changanBridgeSideWall   int16 = 79  // 桥身东侧青石外立面
	changanBridgeArch       int16 = 88  // 水上拱洞洞门
	changanBridgeStairRail  int16 = 78  // 桥阶斜坡石护栏与望柱
	changanBridgeBalustrade int16 = 80  // 汉白玉桥侧石护栏
	changanBridgePost       int16 = 81  // 桥端汉白玉望柱

	changanStatue        int16 = 301 // 汉白玉武将雕像
	changanPot           int16 = 93  // 雕花花盆
	changanPotFlowers    int16 = 39  // 盆中粉红名花
	changanFlowerOrange  int16 = 37  // 橙色小花
	changanFlowerRed     int16 = 38  // 红花绿叶
	changanFlowerWhite   int16 = 40  // 白色灵花
	changanFlowerPurple  int16 = 266 // 紫红丛花
	changanFlowerViolet  int16 = 267 // 淡紫碎花
	changanSunflower     int16 = 421 // 向日葵
	changanGrassSpecks   int16 = 264 // 草地点缀嫩草斑点
	changanMapleTrunk    int16 = 260 // 秋枫主干
	changanMapleLeafA    int16 = 463 // 橙红枫叶冠簇左
	changanMapleLeafB    int16 = 464 // 橙红枫叶冠簇右
	changanMapleLeafTop  int16 = 465 // 金橙枫顶叶簇
	changanMapleLeafMid  int16 = 467 // 浓橙枫叶中簇
	changanMapleLeafLow  int16 = 468 // 枫叶垂枝细簇
	changanMapleLeafSide int16 = 469 // 枫叶侧枝点缀
	changanGreenTrunk    int16 = 444 // 翠绿大树主干
	changanGreenLeafA    int16 = 445 // 浅翠树冠叶簇左
	changanGreenLeafB    int16 = 446 // 浅翠树冠叶簇右
	changanGreenLeafC    int16 = 447 // 深翠树冠叶簇左
	changanGreenLeafD    int16 = 448 // 深翠树冠叶簇右
	changanJadeDragon    int16 = 440 // 碧玉盘龙镇物雕像
	changanStoneLion     int16 = 559 // 守门石狮
	changanLanternPole   int16 = 212 // 朱红灯笼立杆
	changanLantern       int16 = 270 // 红色悬挂圆灯笼
	changanSignPole      int16 = 211 // 店铺招牌立杆
	changanHangingSign   int16 = 239 // 垂挂式幌子题匾
	changanGravel        int16 = 216 // 深色碎石小广场
	changanArenaFace     int16 = 351 // 擂台金蓝拱拱立面
	changanArenaTop      int16 = 352 // 擂台青碧琉璃台面
	changanArenaCorner   int16 = 354 // 擂台转角琉璃台面
	changanArenaEdge     int16 = 357 // 擂台边沿琉璃台面
	changanArenaSide     int16 = 355 // 擂台侧翼琉璃台面
	changanGoldUmbrella  int16 = 436 // 金黄集市遮阳伞
	changanStallCrate    int16 = 424 // 蔬果木箱货摊
	changanBokChoy       int16 = 102 // 青菜白菜堆
	changanPeppers       int16 = 105 // 悬挂红辣椒串
	changanShrub         int16 = 423 // 观赏景观灌木
	changanBasket        int16 = 413 // 竹制草编篓
	changanPebbles       int16 = 46  // 散落鹅卵石

	changanHallRoof      int16 = 288 // 厅堂红色琉璃瓦坡面
	changanHallRidge     int16 = 245 // 厅堂白色山墙折角屋脊
	changanHallRidgeBeam int16 = 246 // 厅堂白色直段屋脊
	changanHallHorn      int16 = 324 // 屋脊翘角
	changanHallLattice   int16 = 218 // 金色花格窗扇
	changanHallDoor      int16 = 222 // 朱红雕花门扇
	changanHallPlinth    int16 = 256 // 墙基青灰砖
	changanHallGableCap  int16 = 255 // 山墙顶层浅灰砖
	changanHallWallRed   int16 = 258 // 山墙深红砖木墙
	changanHallWallTrim  int16 = 259 // 山墙红白收边墙
	changanPillarBase    int16 = 321 // 立柱石础
	changanPillarShaft   int16 = 309 // 朱红立柱柱身
	changanCourtGrey     int16 = 238 // 庭院灰色条石
	changanPalaceEaveEnd int16 = 441 // 皇城门楼金色飞檐端头
	changanPalaceEaveMid int16 = 442 // 皇城门楼金色屋脊中段
	changanPalacePillar  int16 = 439 // 皇城门楼朱红立柱
	changanGreenTub      int16 = 71  // 集市竹编青菜簸箕
	changanVeggieTray    int16 = 72  // 竹编圆形菜筐
	changanSmallJar      int16 = 94  // 路边小陶坛
	changanWoodTableLeft    int16 = 97  // 东市路边木案台左半
	changanWoodTable        int16 = 99  // 东市路边木案台右半
	changanClothBanner   int16 = 109 // 檐下竖幅白布幌子
	changanRackPost      int16 = 118 // 菜架木立柱
	changanDarkLattice   int16 = 219 // 深木格栅方窗
	changanSmallLantern  int16 = 240 // 檐下悬挂小灯笼
	changanVerandaEave   int16 = 242 // 廊檐灰瓦平段
	changanVerandaCorner int16 = 243 // 廊檐灰瓦转角
	changanDarkRoof      int16 = 247 // 青灰深色瓦顶坡面
	changanCreamFill     int16 = 419 // 山墙米白素面填补墙板
	changanCreamWall     int16 = 453 // 米白灰泥立墙
	changanCreamGable    int16 = 455 // 山墙上部灰泥墙段
	changanWoodBowl      int16 = 391 // 案台陶盆
	changanClothRack     int16 = 390 // 东市蓝布晾架
	changanQuenchTub     int16 = 569 // 铁匠淬火木桶
	changanWoodChair     int16 = 302 // 西北木案旁竖条靠背木椅
	changanWoodCrate     int16 = 414 // 东市堆叠木货箱
	changanClayJar       int16 = 210 // 路边陶瓮

	pieceMirror         int8  = 1  // 水平镜像翻转掩码
	changanBridgeNorthY int16 = 16 // 拱桥北端起始 Y 坐标
)

// changanBridgeProfile 拱桥各行像素高度，两端各三级引桥递增至平直桥面
var changanBridgeProfile = []int16{4, 8, 12, 12, 12, 12, 12, 12, 12, 12, 12, 8, 4}

// changanGrassPlots 草坪区域 [x0, y0, x1, y1]
var changanGrassPlots = [][4]int16{
	{0, 0, 0, 43},
	{0, 50, 0, 77},
	{1, 73, 25, 77},
	{1, 0, 14, 4},
	{6, 4, 14, 28},
	{6, 29, 10, 43},
	{15, 7, 21, 9},
	{11, 29, 19, 37},
	{20, 31, 24, 35},
	{6, 50, 10, 51},
	{6, 52, 8, 54},
	{6, 55, 16, 59},
	{6, 60, 25, 67},
	{42, 32, 55, 37},
	{44, 0, 56, 9},
	{57, 8, 59, 9},
	{44, 8, 59, 14},
	{53, 15, 59, 37},
	{57, 38, 59, 43},
	{65, 8, 67, 43},
	{65, 51, 67, 72},
	{51, 55, 59, 67},
	{42, 61, 59, 67},
	{42, 73, 67, 77},
}

// changanStonePavings 人字石路路段
var changanStonePavings = [][][4]int16{
	{{1, 5, 5, 43}, {3, 15, 11, 21}},
	{{1, 50, 5, 72}, {1, 68, 25, 72}},
	{{60, 8, 64, 43}},
	{{60, 51, 64, 72}, {42, 68, 64, 72}},
}

// changanCanals 运河水体与擂台四面环形护城河区域
var changanCanals = [][4]int16{
	{16, 0, 17, 5},
	{18, 3, 21, 5},
	{17, 12, 22, 13},
	{17, 14, 18, 17},
	{17, 18, 51, 26},
	{28, 8, 32, 8},
	{28, 12, 32, 12},
	{28, 9, 28, 11},
	{32, 9, 32, 11},
	{44, 6, 49, 7},
	{47, 2, 49, 7},
	{44, 12, 51, 13},
}

// changanBridges 跨运河的三座拱桥 X 范围，相邻护栏间保留两格开阔蓝水
var changanBridges = [][2]int16{{21, 24}, {29, 35}, {40, 43}}

// changanLotusSpots 运河开阔水面点缀的荷花与花苞坐标
var changanLotusSpots = []struct {
	x, y  int16
	image int16
}{
	{17, 15, changanLotusBud},
	{19, 12, changanLotusFull},
	{19, 20, changanLotusFull},
	{19, 23, changanLotusBud},
	{27, 20, changanLotusBud},
	{27, 23, changanLotusFull},
	{37, 19, changanLotusFull},
	{38, 24, changanLotusBud},
	{46, 22, changanLotusMid},
	{49, 19, changanLotusBud},
	{48, 6, changanLotusBud},
	{46, 6, changanLotusMid},
	{48, 12, changanLotusBud},
}

var changanGravelSquare = [4]int16{52, 64, 55, 67}
var changanNwGravelSquare = [4]int16{6, 15, 10, 20}
var changanArena = [4]int16{31, 11, 3, 3}
var changanNorthApron = [4]int16{20, -3, 43, -1}

// changanPalaceWing 城门金檐殿宇配置
type changanPalaceWing struct {
	x, y, span, liftY int16
	withPillars       bool
}

// changanPalaceWings 北门主殿与左右配殿
var changanPalaceWings = []changanPalaceWing{
	{x: 27, y: 0, span: 6, liftY: 0, withPillars: true},
	{x: 39, y: 1, span: 9, liftY: 14, withPillars: true},
	{x: 40, y: 2, span: 3, liftY: 0, withPillars: true},
}

// changanSouthGateWings 南门三段门楼（沿 y=77 排布）
var changanSouthGateWings = []changanPalaceWing{
	{x: 27, y: 77, span: 5, liftY: 0, withPillars: true},
	{x: 34, y: 77, span: 7, liftY: 10, withPillars: true},
	{x: 38, y: 77, span: 4, liftY: 0, withPillars: true},
}

// changanWestGateWing 西门纵轴门楼配置
type changanWestGateWing struct {
	x, y, span, liftY int16
	withPillars       bool
	shiftX, shiftY    int16
}

// changanWestGateWings 西门三段门楼，居中跨于西门广场 y=45..48
var changanWestGateWings = []changanWestGateWing{
	{x: 0, y: 44, span: 3, liftY: 0, withPillars: true, shiftX: -18, shiftY: -8},
	{x: 0, y: 48, span: 4, liftY: 8, withPillars: true, shiftX: -18, shiftY: -10},
	{x: 0, y: 51, span: 3, liftY: 0, withPillars: true, shiftX: -18, shiftY: -10},
}

// changanEastHouseAnchors 东北角九开间红瓦府邸的三段锚点（均位于 y=2，避免视口裁剪）
var changanEastHouseAnchors = [3][2]int16{{58, 2}, {61, 2}, {62, 2}}

// changanHouseCourt 东北角府邸门前条石庭院
var changanHouseCourt = [4]int16{56, 3, 67, 7}

type changanFlowerBed struct {
	patch, bed [4]int16
	perSide    int16
	flowers    []int16
}

// changanGridFlowerBeds 逐格铺设的花坛，直接刷入网格以防卷轴裁剪
var changanGridFlowerBeds = []changanFlowerBed{
	{patch: [4]int16{52, 56, 57, 59}, bed: [4]int16{53, 57, 56, 58}, perSide: 2, flowers: []int16{changanFlowerPurple, changanFlowerViolet, changanPotFlowers}},
	{patch: [4]int16{44, 62, 47, 65}, bed: [4]int16{45, 63, 46, 64}, perSide: 2, flowers: []int16{changanFlowerOrange, changanFlowerRed}},
	{patch: [4]int16{11, 56, 15, 59}, bed: [4]int16{12, 57, 14, 58}, perSide: 2, flowers: []int16{changanFlowerPurple, changanFlowerViolet, changanPotFlowers}},
	{patch: [4]int16{21, 61, 24, 64}, bed: [4]int16{22, 62, 23, 63}, perSide: 2, flowers: []int16{changanFlowerOrange, changanFlowerRed}},
}

type changanFlowerSpot struct {
	x, y, image int16
}

var changanFlowerSpots = func() []changanFlowerSpot {
	spots := []changanFlowerSpot{
		{47, 61, changanFlowerWhite},
		{48, 61, changanPebbles},
		{50, 62, changanFlowerOrange}, {51, 63, changanFlowerOrange},
		{53, 73, changanFlowerOrange}, {57, 76, changanFlowerOrange}, {66, 52, changanFlowerOrange}, {66, 53, changanFlowerOrange},
		{65, 76, changanFlowerWhite}, {66, 76, changanFlowerWhite}, {67, 75, changanFlowerWhite},
		{21, 34, changanFlowerRed}, {22, 34, changanFlowerRed}, {22, 35, changanFlowerRed},
		{21, 33, changanPotFlowers}, {23, 34, changanFlowerRed},
		{14, 14, changanPotFlowers}, {14, 16, changanFlowerRed}, {15, 13, changanPotFlowers},
		{18, 37, changanFlowerOrange}, {19, 36, changanFlowerOrange}, {18, 29, changanFlowerOrange},
		{13, 28, changanFlowerOrange}, {14, 27, changanFlowerOrange},
		{55, 31, changanPotFlowers}, {55, 30, changanFlowerOrange}, {56, 31, changanFlowerOrange}, {52, 35, changanFlowerOrange},
		{66, 8, changanFlowerOrange}, {67, 8, changanFlowerWhite}, {65, 9, changanFlowerWhite}, {66, 9, changanFlowerWhite}, {67, 9, changanFlowerWhite},
		{66, 20, changanFlowerOrange}, {66, 34, changanFlowerWhite}, {67, 34, changanFlowerWhite},
		{65, 73, changanPebbles},
		{6, 43, changanFlowerOrange}, {9, 41, changanFlowerOrange}, {10, 39, changanFlowerOrange},
		{10, 50, changanFlowerOrange}, {14, 65, changanFlowerOrange},
		{13, 75, changanFlowerRed}, {15, 75, changanFlowerOrange}, {19, 75, changanFlowerOrange},
		{43, 74, changanFlowerOrange}, {44, 76, changanFlowerOrange},
		{42, 33, changanFlowerRed}, {43, 33, changanPotFlowers}, {42, 34, changanFlowerRed}, {43, 34, changanFlowerRed}, {44, 34, changanFlowerRed},
	}
	for _, c := range [][2]int16{
		{48, 65}, {49, 64}, {49, 65}, {50, 63}, {50, 64}, {51, 64},
		{49, 74}, {49, 75}, {50, 73}, {50, 74}, {51, 73}, {51, 74}, {52, 74}, {52, 75}, {53, 74}, {55, 74}, {55, 76},
		{57, 66}, {58, 65}, {57, 73}, {61, 75}, {61, 76}, {63, 74}, {64, 75}, {59, 58}, {59, 62}, {65, 58}, {65, 66}, {66, 61}, {66, 62}, {66, 65},
		{14, 23}, {14, 25}, {14, 26}, {16, 31}, {19, 30}, {19, 31}, {19, 32}, {23, 35},
		{7, 37}, {8, 38}, {9, 37}, {9, 39}, {8, 41}, {9, 42},
		{7, 51}, {8, 51}, {8, 52}, {9, 51}, {7, 52}, {8, 53},
		{7, 55}, {8, 56}, {9, 57}, {10, 55},
		{11, 64}, {13, 65}, {16, 65}, {18, 64}, {19, 65}, {21, 65}, {23, 65},
		{17, 74}, {18, 75}, {20, 75}, {22, 74}, {43, 75}, {44, 74},
		{42, 35}, {42, 37}, {43, 37},
		{49, 36}, {50, 35}, {51, 36}, {53, 37},
		{56, 13}, {57, 12}, {58, 17}, {59, 18}, {59, 24}, {59, 25},
	} {
		spots = append(spots, changanFlowerSpot{c[0], c[1], changanGrassSpecks})
	}
	return spots
}()

type changanSceneryItem struct {
	x, y, footW, footH int16
	pieces             []SpritePiece
}

func changanScenery() []changanSceneryItem {
	return []changanSceneryItem{
		{43, 48, 2, 2, statuePedestalPieces(0, 4)},
		{25, 48, 2, 2, statuePedestalPieces(0, 4)},
		{22, 2, 2, 2, stoneLionPieces(4, -3, false)},
		{45, 4, 2, 2, stoneLionPieces(-6, -2, true)},
		{43, 61, 1, 1, jadeDragonPieces(-2, -2)},
		{26, 61, 1, 1, jadeDragonPieces(6, -3)},
		{56, 50, 1, 1, lanternPolePieces(0, 2)},
		{56, 44, 1, 1, lanternPolePieces(0, 2)},
		{5, 44, 1, 1, lanternPolePieces(0, 2)},
		{5, 49, 1, 1, lanternPolePieces(0, 2)},
		{65, 51, 1, 1, signPolePieces(0, 2)},
		{19, 29, 1, 1, signPolePieces(0, 2)},
		{45, 28, 1, 1, signPolePieces(0, 2)},
		{25, 35, 1, 1, cornerStonePierPieces()},
		{41, 31, 1, 1, cornerStonePierPieces()},
		{14, 1, 1, 1, woodChairPieces(0, -4)},
		{18, 1, 1, 1, plainWoodTablePieces(6, -6)},
		{55, 21, 1, 1, umbrellaStallPieces(0, 2)},
		{56, 19, 1, 1, veggieTrayPieces(0, 2)},
		{57, 20, 1, 1, veggieTrayPieces(0, 2)},
		{53, 3, 1, 1, neCargoClusterPieces()},
		{66, 27, 1, 1, clothRackPieces(0, 4)},
		{66, 29, 1, 1, woodTablePieces(0, 4)},
		{66, 31, 1, 1, quenchTubPieces(0, 4)},
		{67, 32, 1, 1, clayJarPieces(-4, 4)},
		{54, 32, 1, 1, basketPieces(2, -4)},
		{67, 74, 1, 1, shrubPieces(2, -4)},
		{10, 31, 1, 1, greenTubPieces(0, 2)},
		{12, 30, 1, 1, greenTubPieces(0, 2)},
		{13, 29, 1, 1, shiftPieces(nwVeggieRackPieces(), 4, -4)},
		{14, 30, 1, 1, shiftPieces(nwVeggieSideTrayPieces(), 10, 6)},
		{12, 62, 2, 2, bigGreenTreePieces()},
		{16, 63, 1, 1, swParkPropsPieces()},
		{16, 75, 1, 1, swOuterTubsPieces()},
		{53, 76, 1, 1, seOuterVeggieFencePieces()},
		{62, 76, 1, 1, seOuterRedJarsPieces()},
	}
}

// changanNPCs 从 NPC 注册表加载长安城常驻 NPC
func changanNPCs() []MapNPC {
	specs := npc.GetMapSpecs(ChanganMapID)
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

// NewChanganCityMap 构建长安城地图（MapID: 2）
func NewChanganCityMap() *MapScene {
	scene := NewMapScene(ChanganMapID, "长安城一线")
	scene.SetMapSize(changanMapWidth, changanMapHeight)
	scene.SetMapBackground(changanPlaza)
	scene.clearRect(changanPlayableX1+1, 0, changanMapWidth-1, changanMapHeight-1)
	scene.clearRect(0, changanPlayableY1+1, changanMapWidth-1, changanMapHeight-1)

	for _, plot := range changanGrassPlots {
		scene.fillRect(plot[0], plot[1], plot[2], plot[3], changanGrass, false)
	}
	borderPlots(scene, changanPlaza, changanGrass, changanPlotBorder)

	for _, paving := range changanStonePavings {
		placeStonePaving(scene, paving...)
	}
	// 东侧预留出口通道（y=45..49）上下黄边贯通，断开人字石路直通东边界
	scene.fillRect(60, 44, 64, 44, changanPlotBorder, false)
	scene.fillRect(60, 50, 64, 50, changanPlotBorder, false)
	scene.fillRect(59, 50, 59, 54, changanPlotBorder, false)
	// 西侧出口广场（y=45..48）上下黄边封口，南门广场两侧人字石路端头黄边收口
	scene.fillRect(0, 44, 5, 44, changanPlotBorder, false)
	scene.fillRect(0, 49, 5, 49, changanPlotBorder, false)
	scene.fillRect(26, 68, 26, 72, changanPlotBorder, false)
	scene.fillRect(41, 68, 41, 72, changanPlotBorder, false)
	// 双雕像底座 3x3 黄色菱形砖垫
	scene.fillRect(24, 47, 26, 49, changanPlotBorder, false)
	scene.fillRect(42, 47, 44, 49, changanPlotBorder, false)
	// 西北草坪菜摊前、北侧空地及东市遮阳伞南侧的浅色沙土地面，西北街区与东草坪各嵌碎石方坪
	scene.fillRect(11, 31, 14, 34, changanSandClearing, false)
	scene.fillRect(7, 1, 11, 3, changanSandClearing, false)
	scene.fillRect(53, 21, 56, 24, changanSandClearing, false)
	scene.fillRect(changanNwGravelSquare[0], changanNwGravelSquare[1], changanNwGravelSquare[2], changanNwGravelSquare[3], changanGravel, false)
	scene.fillRect(52, 34, 52, 34, changanGravel, false)

	scene.fillRect(25, 0, 25, 15, changanStoneStrip, false)
	scene.fillRect(39, 0, 39, 15, changanStoneStrip, false)

	placeNorthApron(scene, changanNorthApron[0], changanNorthApron[1], changanNorthApron[2], changanNorthApron[3])
	placeWestApron(scene, 0, changanPlayableY1)

	for _, canal := range changanCanals {
		paintCanal(scene, canal[0], canal[1], canal[2], canal[3])
	}
	finishCanalBanks(scene)
	scene.fillRect(44, 3, 45, 4, changanPlotBorder, false)
	placeCanalLotuses(scene)

	for _, bridge := range changanBridges {
		placeArchedBridge(scene, bridge[0], bridge[1], changanBridgeNorthY)
	}

	scene.fillRect(changanGravelSquare[0], changanGravelSquare[1], changanGravelSquare[2], changanGravelSquare[3], changanGravel, false)

	placeArena(scene, changanArena[0], changanArena[1], changanArena[2], changanArena[3])

	scene.fillRect(56, 0, 65, 2, changanPlotBorder, true)
	scene.clearRect(66, 0, 67, 2)
	for y := changanHouseCourt[1]; y <= changanHouseCourt[3]; y++ {
		image := changanPlotBorder
		if y%2 == 0 {
			image = changanCourtGrey
		}
		scene.fillRect(changanHouseCourt[0], y, changanHouseCourt[2], y, image, false)
	}

	for _, wing := range changanPalaceWings {
		scene.placeSceneryPreservingDecor(wing.x, wing.y, wing.span, 1, palaceGatePieces(wing.span, wing.liftY, wing.withPillars)...)
	}
	for _, wing := range changanWestGateWings {
		scene.placeSceneryPreservingDecor(wing.x, wing.y, 1, wing.span, westPalaceGatePieces(wing)...)
	}
	for _, wing := range changanSouthGateWings {
		scene.placeSceneryPreservingDecor(wing.x, wing.y, wing.span, 1, southPalaceGatePieces(wing.span, wing.liftY, wing.withPillars)...)
	}
	scene.placeSceneryPreservingDecor(1, 2, 1, 2, nwNorthGardenClusterB()...)
	scene.placeSceneryPreservingDecor(0, 6, 1, 2, nwNorthGardenClusterA()...)
	scene.placeSceneryPreservingDecor(0, 21, 1, 5, nwDarkHousePieces()...)
	scene.placeSceneryPreservingDecor(0, 25, 1, 1, westHouseFlowersPieces()...)
	scene.placeSceneryPreservingDecor(0, 27, 1, 1, twinSunflowerPieces()...)
	scene.placeSceneryPreservingDecor(0, 33, 1, 2, mapleTreePieces()...)
	scene.placeSceneryPreservingDecor(0, 58, 1, 4, swRedHousePieces()...)
	scene.placeSceneryPreservingDecor(0, 61, 1, 1, swOuterJarsPieces()...)
	scene.placeSceneryPreservingDecor(0, 69, 1, 1, shiftPieces(bigGreenTreePieces(), -14, 0)...)

	houseA1, houseA2, houseA3 := redHallSections()
	scene.placeSceneryKeepDecorDepth(changanEastHouseAnchors[0][0], changanEastHouseAnchors[0][1], 3, 3, 3, houseA1...)
	scene.placeSceneryKeepDecorDepth(changanEastHouseAnchors[1][0], changanEastHouseAnchors[1][1], 3, 3, 3, houseA2...)
	scene.placeSceneryKeepDecorDepth(changanEastHouseAnchors[2][0], changanEastHouseAnchors[2][1], 3, 3, 3, houseA3...)
	scene.setObstacleRect(56, 0, 65, 2, true)

	for _, s := range changanScenery() {
		placeScenery(scene, s.x, s.y, s.footW, s.footH, s.pieces...)
	}

	for _, bed := range changanGridFlowerBeds {
		placeGridFlowerBed(scene, bed)
	}

	for _, spot := range changanFlowerSpots {
		placeGroundDecor(scene, spot.x, spot.y, 1, 1, flowerPieces(0, 0, 0, 0, 1, spot.image)...)
	}

	// 北门传送点 -> 蜀灵神州（MapID 3），西门传送点 -> 西长安城一线（MapID 6）
	scene.SetCoordContent(32, 5, "portal", int32(3), int16(12), int16(12), "长安城北门·蜀灵神州")
	scene.SetCoordContent(2, 47, "portal", WestChanganMapID, WestChanganSpawnX, WestChanganSpawnY, "长安城西门·西长安城")

	// 地图四周边界设为不可通行
	scene.setObstacleRect(0, 0, changanPlayableX1, 0, true)
	scene.setObstacleRect(0, changanPlayableY1, changanPlayableX1, changanPlayableY1, true)
	scene.setObstacleRect(0, 0, 0, changanPlayableY1, true)
	scene.setObstacleRect(changanPlayableX1, 0, changanPlayableX1, changanPlayableY1, true)

	scene.SetCoordContent(ChanganSpawnX, ChanganSpawnY, "spawn")

	for _, npc := range changanNPCs() {
		scene.AddNPC(npc)
	}

	return scene
}

func borderPlots(m *MapScene, baseImageID, plotImageID, borderImageID int16) {
	var border [][2]int16
	m.forEachCell(0, 0, m.GridWidth-1, m.GridHeight-1, func(x, y int16) {
		if m.singleImageAt(x, y) == baseImageID && m.hasNeighbour(x, y, func(nx, ny int16) bool {
			return m.singleImageAt(nx, ny) == plotImageID
		}) {
			border = append(border, [2]int16{x, y})
		}
	})
	for _, cell := range border {
		m.fillRect(cell[0], cell[1], cell[0], cell[1], borderImageID, false)
	}
}

func placeStonePaving(m *MapScene, rects ...[4]int16) {
	inside := func(x, y int16) bool {
		for _, r := range rects {
			if x >= r[0] && x <= r[2] && y >= r[1] && y <= r[3] {
				return true
			}
		}
		return false
	}
	for _, r := range rects {
		m.forEachCell(r[0], r[1], r[2], r[3], func(x, y int16) {
			image := changanHerringbone
			if !inside(x-1, y) || !inside(x+1, y) || !inside(x, y-1) || !inside(x, y+1) {
				image = changanCurb
			}
			m.fillRect(x, y, x, y, image, false)
		})
	}
}

func paintCanal(m *MapScene, x0, y0, x1, y1 int16) {
	m.forEachCell(x0, y0, x1, y1, func(x, y int16) {
		image := changanWater
		if (x+2*y)%5 == 0 {
			image = changanWaterRipple
		}
		m.fillRect(x, y, x, y, image, true)
	})
}

func cellIsWater(m *MapScene, x, y int16) bool {
	if !m.InBounds(x, y) {
		return false
	}
	idx := m.TerrainMatrix[y][x]
	if idx < 0 || int(idx) >= len(m.Palette) {
		return false
	}
	item := m.Palette[idx]
	image := item.ImageID
	if len(item.Pieces) > 0 {
		image = item.Pieces[0].ImageID
	}
	return image == changanWater || image == changanWaterRipple
}

func isChanganBridgeCell(x, y int16) bool {
	if y < changanBridgeNorthY || y >= changanBridgeNorthY+int16(len(changanBridgeProfile)) {
		return false
	}
	for _, b := range changanBridges {
		if x >= b[0] && x <= b[1] {
			return true
		}
	}
	return false
}

// finishCanalBanks 铺设运河沿岸压顶砖，并将跌水侧立面放到对应水面格的地表层，防止遮挡拱桥护栏
func finishCanalBanks(m *MapScene) {
	type bank struct {
		x, y int16
	}
	var banks []bank
	m.forEachCell(0, 0, m.GridWidth-1, m.GridHeight-1, func(x, y int16) {
		if m.TerrainMatrix[y][x] < 0 || cellIsWater(m, x, y) || !m.hasNeighbour(x, y, func(nx, ny int16) bool { return cellIsWater(m, nx, ny) }) {
			return
		}
		banks = append(banks, bank{x: x, y: y})
	})

	bankFaces := make(map[[2]int16][]SpritePiece)
	addFace := func(wx, wy int16, piece SpritePiece) {
		key := [2]int16{wx, wy}
		bankFaces[key] = append(bankFaces[key], piece)
	}

	for _, b := range banks {
		m.fillRect(b.x, b.y, b.x, b.y, changanPlotBorder, false)
		if isChanganBridgeCell(b.x, b.y) {
			continue
		}
		south := cellIsWater(m, b.x, b.y+1) && !isChanganBridgeCell(b.x, b.y+1)
		east := cellIsWater(m, b.x+1, b.y) && !isChanganBridgeCell(b.x+1, b.y)
		diagOK := cellIsWater(m, b.x+1, b.y+1) && !isChanganBridgeCell(b.x+1, b.y+1)
		if south {
			if diagOK {
				addFace(b.x+1, b.y+1, SpritePiece{ImageID: changanBankFace, OffsetX: -10, OffsetY: -15})
			} else {
				addFace(b.x, b.y+1, SpritePiece{ImageID: changanBankFace, OffsetX: 0, OffsetY: -10})
			}
		}
		if east {
			if diagOK {
				addFace(b.x+1, b.y+1, mirroredIsometricSprite(changanBankFace, 10, 0, 5, -1, -1))
			} else {
				addFace(b.x+1, b.y, mirroredIsometricSprite(changanBankFace, 10, 0, 5, -1, 0))
			}
		}
	}

	m.forEachCell(0, 0, m.GridWidth-1, m.GridHeight-1, func(x, y int16) {
		faces := bankFaces[[2]int16{x, y}]
		if len(faces) == 0 {
			return
		}
		appendWaterOverlay(m, x, y, 2, 2, 2, faces...)
	})
}

func appendWaterOverlay(m *MapScene, x, y int16, layerType, gridW, gridH int8, extra ...SpritePiece) {
	if !m.InBounds(x, y) {
		return
	}
	var base []SpritePiece
	if idx := m.TerrainMatrix[y][x]; idx >= 0 && int(idx) < len(m.Palette) {
		item := m.Palette[idx]
		if item.GridWidth > gridW {
			gridW = item.GridWidth
		}
		if item.GridHeight > gridH {
			gridH = item.GridHeight
		}
		if len(item.Pieces) > 0 {
			base = append(base, item.Pieces...)
		} else if item.ImageID != 0 {
			base = append(base, groundPiece(item.ImageID))
		}
	}
	if len(base) == 0 || (len(base) == 1 && base[0].ImageID == changanWaterRipple) {
		base = []SpritePiece{groundPiece(changanWater)}
	}
	combined := make([]SpritePiece, 0, len(base)+len(extra))
	combined = append(combined, base...)
	combined = append(combined, extra...)
	m.SetCoordSplicedComponent(x, y, true, layerType, gridW, gridH, combined...)
}

// placeCanalLotuses 在开阔水面点缀荷花与花苞，共用统一水底以控制调色板数量
func placeCanalLotuses(m *MapScene) {
	for _, spot := range changanLotusSpots {
		if !cellIsWater(m, spot.x, spot.y) || isChanganBridgeCell(spot.x, spot.y) {
			continue
		}
		var bx, by int16
		switch spot.image {
		case changanLotusFull:
			bx, by = 11, 10
		case changanLotusMid:
			bx, by = 7, 8
		default:
			bx, by = 4, 8
		}
		m.SetCoordSplicedComponent(spot.x, spot.y, true, 2, 1, 1,
			groundPiece(changanWater),
			standingSprite(spot.image, bx, by, 0, 2, 0),
		)
	}
}

// placeArchedBridge 逐格放置五格宽拱桥，桥面编码高程抬升角色站姿，护栏放到临桥水面格以防卷轴裁剪
func placeArchedBridge(m *MapScene, x0, x1, y0 int16) {
	const bridgeRailLayer int8 = (30 << 2) | 2
	waterRows := 0
	firstWaterRow := -1
	lastWaterRow := -1

	for row, h := range changanBridgeProfile {
		y := y0 + int16(row)
		isWaterRow := cellIsWater(m, x1, y)
		if isWaterRow {
			waterRows++
			if firstWaterRow < 0 {
				firstWaterRow = row
			}
			lastWaterRow = row
		}
		archHere := isWaterRow && (waterRows == 4 || waterRows == 7)
		m.setObstacleRect(x0, y, x1, y, false)

		for x := x0; x <= x1; x++ {
			ground := groundUnder(m, x, y)
			if cellIsWater(m, x, y) {
				ground = changanWater
			}
			isLeft := x == x0
			isRight := x == x1
			hasNorthBankFace := isLeft && row == firstWaterRow && !cellIsWater(m, x-1, y-1) && cellIsWater(m, x-1, y)
			gridH := int8(2)
			if archHere && isRight {
				gridH = 4
			}
			layerType := int8((h << 2) | 2)
			m.SetCoordSplicedComponent(x, y, false, layerType, 2, gridH, bridgeCellPieces(isRight, row, ground, archHere && isRight, hasNorthBankFace)...)
		}
	}

	if firstWaterRow < 0 {
		return
	}

	lx := x0 - 1
	rx := x1 + 1
	for row := firstWaterRow; row <= lastWaterRow; row++ {
		y := y0 + int16(row)
		h := changanBridgeProfile[row]

		var leftPieces []SpritePiece
		leftGW, leftGH := int8(2), int8(2)
		switch row {
		case firstWaterRow:
			leftPieces = []SpritePiece{
				isometricSprite(changanBridgePost, -10, -23-changanBridgeProfile[0], 1, -2, 0),
				flatTop(changanBridgeDeck)(1, -2, changanBridgeProfile[0]),
				isometricSprite(changanBridgeBalustrade, -11, -20-changanBridgeProfile[1], 1, -1, 0),
				flatTop(changanBridgeDeck)(1, -1, changanBridgeProfile[1]),
				isometricSprite(changanBridgeBalustrade, -11, -20-h, 1, 0, 0),
			}
			leftGH = 4
		case lastWaterRow:
			leftPieces = []SpritePiece{
				isometricSprite(changanBridgeBalustrade, -11, -20-h, 1, 0, 0),
				isometricSprite(changanBridgeStairRail, -21, -27-changanBridgeProfile[row+1], 1, 1, 0),
			}
			leftGW = 3
		default:
			leftPieces = []SpritePiece{
				isometricSprite(changanBridgeBalustrade, -11, -20-h, 1, 0, 0),
			}
		}
		appendWaterOverlay(m, lx, y, bridgeRailLayer, leftGW, leftGH, leftPieces...)

		var rightPieces []SpritePiece
		rightLayer, rightGW, rightGH := bridgeRailLayer, int8(2), int8(2)
		switch row {
		case firstWaterRow:
			rightPieces = []SpritePiece{
				isometricSprite(changanBridgePost, 0, -18-changanBridgeProfile[0], -1, -2, 0),
				isometricSprite(changanBridgeBalustrade, -1, -15-changanBridgeProfile[1], -1, -1, 0),
				isometricSprite(changanBridgeBalustrade, -1, -15-h, -1, 0, 0),
			}
			rightGH = 3
		case lastWaterRow:
			rightPieces = []SpritePiece{
				isometricSprite(changanBridgeBalustrade, -1, -15-h, -1, 0, 0),
				isometricSprite(changanBridgeStairRail, -11, -22-changanBridgeProfile[row+1], -1, 1, 0),
			}
			rightLayer, rightGW, rightGH = 1, 1, 1
		default:
			rightPieces = []SpritePiece{
				isometricSprite(changanBridgeBalustrade, -1, -15-h, -1, 0, 0),
			}
		}
		appendWaterOverlay(m, rx, y, rightLayer, rightGW, rightGH, rightPieces...)
	}
}

// bridgeCellPieces 生成拱桥单格所需的地面、桥面、双级细阶立面、东侧外墙与拱洞切片
func bridgeCellPieces(isRight bool, row int, groundImageID int16, archHere, hasNorthBankFace bool) []SpritePiece {
	h := changanBridgeProfile[row]
	hasRiser := !(row+1 < len(changanBridgeProfile) && changanBridgeProfile[row+1] >= h)
	pieces := []SpritePiece{groundPiece(groundImageID)}
	if hasNorthBankFace {
		pieces = append(pieces, SpritePiece{ImageID: changanBankFace, OffsetX: -10, OffsetY: -15})
	}
	if hasRiser {
		// 南引桥单格叠加后半高踏步，使双行引桥呈现四级石阶
		pieces = append(pieces,
			SpritePiece{ImageID: changanBridgeDeck, OffsetX: -5, OffsetY: int8(-h - 15)},
			SpritePiece{ImageID: changanBridgeRiser, OffsetX: -5, OffsetY: int8(-h - 10)},
		)
	}
	pieces = append(pieces, flatTop(changanBridgeDeck)(0, 0, h))
	if hasRiser {
		pieces = append(pieces, isometricSprite(changanBridgeRiser, -10, 5-h, 0, 0, 0))
	}
	if isRight {
		pieces = append(pieces, isometricSprite(changanBridgeSideWall, 0, 5-h, 0, 0, 0))
	}
	if archHere {
		prevH := changanBridgeProfile[row-1]
		pieces = append(pieces, isometricSprite(changanBridgeArch, -2, 2-prevH, 0, -1, 0))
	}
	return pieces
}

func placeArena(m *MapScene, x, y, w, d int16) {
	m.forEachCell(x-w+1, y-d+1, x, y, func(cx, cy int16) {
		m.fillRect(cx, cy, cx, cy, groundUnder(m, cx, cy), false)
	})
	m.placeGroundDecor(x, y, w, d, raisedBoxPieces(w, d, 14, arenaSkin(w, d))...)
}

func (m *MapScene) placeGroundDecor(x, y, footW, footH int16, pieces ...SpritePiece) {
	m.placeGroundedOnLayer(x, y, groundUnder(m, x, y), false, 2, int8(footW), int8(footH), pieces...)
}

func (m *MapScene) placeScenery(x, y, footW, footH int16, pieces ...SpritePiece) {
	m.placeGroundedOnLayer(x, y, groundUnder(m, x, y), true, 1, int8(footW), int8(footH), pieces...)
	m.setObstacleRect(x-footW+1, y-footH+1, x, y, true)
}

// placeSceneryPreservingDecor 放置纵深建筑并保留该格已有地表装饰，避免北沿地面缺口
func (m *MapScene) placeSceneryPreservingDecor(x, y, footW, footH int16, pieces ...SpritePiece) {
	m.placeSceneryKeepDecorDepth(x, y, footW, footH, footH, pieces...)
}

// placeSceneryKeepDecorDepth 放置带遮挡纵深 sortH 的建筑，碰撞仅作用于 footW*footH
func (m *MapScene) placeSceneryKeepDecorDepth(x, y, footW, footH, sortH int16, pieces ...SpritePiece) {
	var base []SpritePiece
	if m.InBounds(x, y) {
		if idx := m.TerrainMatrix[y][x]; idx >= 0 && int(idx) < len(m.Palette) && len(m.Palette[idx].Pieces) > 0 {
			base = append(base, m.Palette[idx].Pieces...)
		}
	}
	if len(base) == 0 {
		base = append(base, groundPiece(groundUnder(m, x, y)))
	}
	combined := make([]SpritePiece, 0, len(base)+len(pieces))
	combined = append(combined, base...)
	combined = append(combined, pieces...)
	m.SetCoordSplicedComponent(x, y, true, 1, int8(footW), int8(sortH), combined...)
	m.setObstacleRect(x-footW+1, y-footH+1, x, y, true)
}

func placeScenery(m *MapScene, x, y, footW, footH int16, pieces ...SpritePiece) {
	m.placeScenery(x, y, footW, footH, pieces...)
}

func placeGroundDecor(m *MapScene, x, y, footW, footH int16, pieces ...SpritePiece) {
	m.placeGroundDecor(x, y, footW, footH, pieces...)
}

func (m *MapScene) placeGroundedOnLayer(x, y, groundImageID int16, blocked bool, layerType, gridW, gridH int8, pieces ...SpritePiece) {
	grounded := make([]SpritePiece, 0, len(pieces)+1)
	grounded = append(grounded, groundPiece(groundImageID))
	grounded = append(grounded, pieces...)
	m.SetCoordSplicedComponent(x, y, blocked, layerType, gridW, gridH, grounded...)
}

func groundUnder(m *MapScene, x, y int16) int16 {
	if image := m.singleImageAt(x, y); image != 0 {
		return image
	}
	return changanPlaza
}

func placeNorthApron(m *MapScene, x0, y0, x1, y1 int16) {
	edge := make(map[int16]int16)
	for x := x0; x <= x1-y0; x++ {
		edge[x] = groundUnder(m, x, 0)
	}
	for ax := x0 - y1; ax <= x1-y0; ax++ {
		var pieces []SpritePiece
		for vy := y0; vy <= y1; vy++ {
			if vx := ax + vy; vx >= x0 && vx <= x1 {
				pieces = append(pieces, flatTop(edge[vx])(vy, vy, 0))
			}
		}
		m.placeGroundedOnLayer(ax, 0, edge[ax], true, 2, 1, 1, pieces...)
	}
}

// placeWestApron 在西边界 x=0 外延两格地表裙边，用高程编码与四格宽度避免卷轴边缘裁剪
func placeWestApron(m *MapScene, y0, y1 int16) {
	const westApronLayer int8 = (16 << 2) | 2
	for y := y0; y <= y1; y++ {
		g := groundUnder(m, 0, y)
		pieces := []SpritePiece{
			flatTop(g)(-2, 0, 0),
			flatTop(g)(-1, 0, 0),
			flatTop(g)(0, 0, 0),
		}
		m.SetCoordSplicedComponent(0, y, true, westApronLayer, 4, 2, pieces...)
	}
}

// placeGridFlowerBed 将花坛边框与草坪直接刷入网格，内侧逐格铺设花卉以防多格重绘裁剪
func placeGridFlowerBed(m *MapScene, b changanFlowerBed) {
	m.fillRect(b.patch[0], b.patch[1], b.patch[2], b.patch[3], changanPlotBorder, false)
	m.fillRect(b.bed[0], b.bed[1], b.bed[2], b.bed[3], changanGrass, false)
	flowers := flowerPieces(0, 0, 0, 0, b.perSide, b.flowers...)
	if b.perSide > 1 {
		flowers = shiftPieces(flowers, 0, 2)
	}
	for y := b.bed[1]; y <= b.bed[3]; y++ {
		for x := b.bed[0]; x <= b.bed[2]; x++ {
			placeGroundDecor(m, x, y, 2, 2, flowers...)
		}
	}
}

type boxSkin struct {
	top       func(dx, dy, h int16) SpritePiece
	leftFace  func(dx, h int16) []SpritePiece
	rightFace func(dy, h int16) []SpritePiece
}

var stoneBoxSkin = boxSkin{
	top: flatTop(changanBridgeDeck),
	leftFace: func(dx, h int16) []SpritePiece {
		return []SpritePiece{isometricSprite(changanBridgeRiser, -10, 5-h, dx, 0, 0)}
	},
	rightFace: func(dy, h int16) []SpritePiece {
		return []SpritePiece{mirroredIsometricSprite(changanBridgeSideFace, 10, 0, 5-h, 0, dy)}
	},
}

func arenaSkin(w, d int16) boxSkin {
	plain := flatTop(changanArenaTop)
	top := func(dx, dy, h int16) SpritePiece {
		back, left := dy == -(d-1), dx == -(w-1)
		front, right := dy == 0, dx == 0
		switch {
		case back && left:
			return isometricSprite(changanArenaCorner, -10, -h-2, dx, dy, 0)
		case left && front:
			return isometricSprite(changanArenaSide, -10, -h-2, dx, dy, 0)
		case back && right:
			return mirroredIsometricSprite(changanArenaSide, 20, -10, -h-2, dx, dy)
		case front && right:
			return isometricSprite(356, -10, -h, dx, dy, 0)
		case left:
			return isometricSprite(changanArenaEdge, -10, -h-2, dx, dy, 0)
		case back:
			return mirroredIsometricSprite(changanArenaEdge, 20, -10, -h-2, dx, dy)
		case front:
			return isometricSprite(353, -10, -h, dx, dy, 0)
		case right:
			return mirroredIsometricSprite(353, 20, -10, -h, dx, dy)
		}
		return plain(dx, dy, h)
	}
	return boxSkin{
		top: top,
		leftFace: func(dx, h int16) []SpritePiece {
			pieces := []SpritePiece{isometricSprite(changanBridgeRiser, -10, 5-h, dx, 0, 0)}
			if dx == 0 && w == 3 {
				// 3x3 擂台西南立面均布四道金蓝拱面
				for _, arch := range [4][2]int16{{-30, -h - 16}, {-23, -h - 12}, {-15, -h - 9}, {-8, -h - 5}} {
					pieces = append(pieces, SpritePiece{ImageID: changanArenaFace, OffsetX: int8(arch[0]), OffsetY: int8(arch[1])})
				}
			} else if w != 3 {
				pieces = append(pieces, isometricSprite(changanArenaFace, -9, 5-h, dx, 0, 0))
			}
			return pieces
		},
		rightFace: func(dy, h int16) []SpritePiece {
			pieces := []SpritePiece{mirroredIsometricSprite(changanBridgeSideFace, 10, 0, 5-h, 0, dy)}
			if dy == 0 && d == 3 {
				// 3x3 擂台东南立面均布四道镜像金蓝拱面
				for _, arch := range [4][2]int16{{1, -h - 5}, {8, -h - 9}, {15, -h - 12}, {22, -h - 16}} {
					pieces = append(pieces, SpritePiece{ImageID: changanArenaFace, OffsetX: int8(-arch[0] - 8), OffsetY: int8(arch[1]), Transform: pieceMirror})
				}
			} else if d != 3 {
				pieces = append(pieces, mirroredIsometricSprite(changanArenaFace, 8, 1, 5-h, 0, dy))
			}
			return pieces
		},
	}
}

func flatTop(imageID int16) func(dx, dy, h int16) SpritePiece {
	return func(dx, dy, h int16) SpritePiece {
		return isometricSprite(imageID, -10, -h, dx, dy, 0)
	}
}

func raisedBoxPieces(w, d, h int16, skin boxSkin) []SpritePiece {
	var pieces []SpritePiece
	for dy := -(d - 1); dy <= 0; dy++ {
		for dx := -(w - 1); dx <= 0; dx++ {
			pieces = append(pieces, skin.top(dx, dy, h))
		}
	}
	if skin.leftFace != nil {
		for dx := -(w - 1); dx <= 0; dx++ {
			pieces = append(pieces, skin.leftFace(dx, h)...)
		}
	}
	if skin.rightFace != nil {
		for dy := -(d - 1); dy <= 0; dy++ {
			pieces = append(pieces, skin.rightFace(dy, h)...)
		}
	}
	return pieces
}

func isometricSprite(imageID, baseX, baseY, dx, dy int16, transform int8) SpritePiece {
	return SpritePiece{
		ImageID:   imageID,
		OffsetX:   int8(baseX + 10*(dx-dy)),
		OffsetY:   int8(baseY - 10 + 5*(dx+dy)),
		Transform: transform,
	}
}

func mirroredIsometricSprite(imageID, width, baseX, baseY, dx, dy int16) SpritePiece {
	piece := isometricSprite(imageID, baseX, baseY, dx, dy, pieceMirror)
	piece.OffsetX = int8(-int16(piece.OffsetX) - width)
	return piece
}

func groundPiece(imageID int16) SpritePiece {
	return SpritePiece{ImageID: imageID, OffsetX: -10, OffsetY: -10}
}

func standingSprite(imageID, bx, by, ox, oy, mirrorWidth int16) SpritePiece {
	if mirrorWidth > 0 {
		left := ox - (mirrorWidth - 1 - bx)
		return SpritePiece{ImageID: imageID, OffsetX: int8(-left - mirrorWidth), OffsetY: int8(oy - by - 10), Transform: pieceMirror}
	}
	return SpritePiece{ImageID: imageID, OffsetX: int8(ox - bx), OffsetY: int8(oy - by - 10)}
}

func stoneLionPieces(ox, oy int16, mirrored bool) []SpritePiece {
	mirrorWidth := int16(0)
	if mirrored {
		mirrorWidth = 42
	}
	return []SpritePiece{standingSprite(changanStoneLion, 24, 56, ox, oy, mirrorWidth)}
}

func jadeDragonPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{standingSprite(changanJadeDragon, 12, 61, ox, oy, 0)}
}

func lanternPolePieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{
		standingSprite(changanLanternPole, 9, 50, ox, oy, 0),
		standingSprite(changanLantern, 12, 30, ox, oy-37, 0),
	}
}

func signPolePieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{
		standingSprite(changanSignPole, 6, 56, ox, oy, 0),
		standingSprite(changanHangingSign, 5, 0, ox+9, oy-54, 0),
	}
}

func flowerPotPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{
		standingSprite(changanPot, 7, 15, ox, oy, 0),
		standingSprite(changanPotFlowers, 8, 16, ox, oy-10, 0),
	}
}

var changanFlowerBase = map[int16][2]int16{
	changanFlowerOrange: {8, 11}, changanFlowerRed: {8, 14}, changanPotFlowers: {8, 16},
	changanFlowerWhite: {8, 15}, changanFlowerPurple: {9, 13}, changanFlowerViolet: {8, 10},
	changanGrassSpecks: {5, 6}, changanPebbles: {7, 8},
}

func flowerPieces(dx0, dy0, dx1, dy1, perSide int16, images ...int16) []SpritePiece {
	n := 2 * perSide
	var pieces []SpritePiece
	for sum := n * (dx0 + dy0); sum <= n*(dx1+dy1+2); sum++ {
		for p := n * dx0; p < n*(dx1+1); p++ {
			q := sum - p
			if p%2 == 0 || q%2 == 0 || q < n*dy0 || q >= n*(dy1+1) {
				continue
			}
			image := images[len(pieces)%len(images)]
			base := changanFlowerBase[image]
			pieces = append(pieces, standingSprite(image, base[0], base[1], 10*(p-q)/n, 5*(p+q)/n, 0))
		}
	}
	return pieces
}

func umbrellaStallPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{
		standingSprite(changanPeppers, 4, 18, ox-6, oy-18, 0),
		standingSprite(changanStallCrate, 17, 24, ox, oy, 0),
		standingSprite(changanBokChoy, 5, 14, ox-5, oy-15, 0),
		standingSprite(changanBokChoy, 5, 14, ox+3, oy-15, 0),
		standingSprite(changanGoldUmbrella, 27, 25, ox+14, oy-35, 0),
	}
}

func shrubPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{standingSprite(changanShrub, 19, 28, ox, oy, 0)}
}

func basketPieces(ox, oy int16) []SpritePiece {
	var pieces []SpritePiece
	for _, b := range [][2]int16{{-11, -8}, {10, -9}, {0, 0}} {
		pieces = append(pieces, standingSprite(changanBasket, 8, 22, ox+b[0], oy+b[1], 0))
	}
	return pieces
}

// neCargoClusterPieces 东市北端堆叠木箱、木桶、陶坛与花卉组合货堆
func neCargoClusterPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(changanBasket, 8, 22, 6, -10, 0),
		standingSprite(changanBasket, 8, 22, 19, -4, 0),
		standingSprite(changanRedJar, 8, 14, -2, -4, 0),
		standingSprite(changanRedJar, 8, 14, 24, 2, 0),
		standingSprite(changanSmallJar, 7, 16, 4, 2, 0),
		standingSprite(changanFlowerRed, 8, 14, 14, 6, 0),
		standingSprite(changanPotFlowers, 8, 14, 18, 4, 0),
		standingSprite(changanSmallJar, 7, 16, 28, 8, 0),
		standingSprite(changanWoodCrate, 8, 17, -14, 10, 0),
		standingSprite(changanWoodCrate, 8, 17, -2, 14, 0),
		standingSprite(changanWoodCrate, 8, 17, -8, -1, 0),
	}
}

// woodChairPieces 西北木案西北侧竖条靠背木椅
func woodChairPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{standingSprite(changanWoodChair, 7, 21, ox, oy, 0)}
}

func greenTubPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{standingSprite(changanGreenTub, 18, 14, ox, oy, 0)}
}

func veggieTrayPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{standingSprite(changanVeggieTray, 11, 14, ox, oy, 0)}
}

func woodTablePieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{
		standingSprite(changanWoodTable, 10, 24, ox, oy, 0),
		standingSprite(changanWoodBowl, 9, 13, ox, oy-14, 0),
	}
}

func plainWoodTablePieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{
		standingSprite(changanWoodTableLeft, 23, 24, ox, oy, 0),
		standingSprite(changanWoodTable, 10, 24, ox, oy, 0),
	}
}

// cornerStonePierPieces 草坪黄边凸角 1x1 凸起灰石墩
func cornerStonePierPieces() []SpritePiece {
	return raisedBoxPieces(1, 1, 14, stoneBoxSkin)
}

func gatePillarColumn(ox, oy int16) []SpritePiece {
	return []SpritePiece{
		standingSprite(changanGatePillar, 10, 31, ox, oy, 0),
		standingSprite(changanPalacePillar, 4, 16, ox, oy-24, 0),
	}
}

func clothRackPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{standingSprite(changanClothRack, 10, 36, ox, oy, 0)}
}

func quenchTubPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{standingSprite(changanQuenchTub, 13, 24, ox, oy, 0)}
}

func clayJarPieces(ox, oy int16) []SpritePiece {
	return []SpritePiece{standingSprite(changanClayJar, 8, 14, ox, oy, 0)}
}

// palaceGatePieces 北侧皇城门楼切片，金飞檐先于屋瓦绘制以显露红琉璃瓦坡面
func palaceGatePieces(spanTiles, liftY int16, withPillars bool) []SpritePiece {
	var pieces []SpritePiece
	if withPillars {
		for _, step := range []int16{spanTiles - 1, 0} {
			ox := 10*(-step) + 12
			oy := 5*(-step) + 22 - liftY
			pieces = append(pieces, gatePillarColumn(ox, oy)...)
		}
	}
	for step := spanTiles - 1; step >= 1; step-- {
		pieces = append(pieces, mirroredIsometricSprite(changanPalaceEaveMid, 56, -24, -46-liftY, -step, 0))
	}
	pieces = append(pieces, mirroredIsometricSprite(changanPalaceEaveEnd, 66, -24, -46-liftY, 0, 0))
	for step := spanTiles - 1; step >= 0; step-- {
		pieces = append(pieces, isometricSprite(changanHallRoof, -24, -43-liftY, -step, 0, 0))
	}
	return shiftPieces(pieces, 20, -10)
}

// southPalaceGatePieces 南侧城门翼楼切片，金飞檐先于屋瓦绘制以显露红琉璃瓦坡面
func southPalaceGatePieces(spanTiles, liftY int16, withPillars bool) []SpritePiece {
	var pieces []SpritePiece
	if withPillars {
		for _, step := range []int16{spanTiles - 1, 0} {
			ox := 10*(-step) + 6
			oy := 5*(-step) + 18 - liftY
			pieces = append(pieces, gatePillarColumn(ox, oy)...)
		}
	}
	for step := spanTiles - 1; step >= 1; step-- {
		pieces = append(pieces, mirroredIsometricSprite(changanPalaceEaveMid, 56, -24, -46-liftY, -step, 0))
	}
	pieces = append(pieces, mirroredIsometricSprite(changanPalaceEaveEnd, 66, -24, -46-liftY, 0, 0))
	for step := spanTiles - 1; step >= 0; step-- {
		pieces = append(pieces, isometricSprite(changanHallRoof, -24, -43-liftY, -step, 0, 0))
	}
	return shiftPieces(pieces, 16, -6)
}

// westPalaceGatePieces 西侧城门翼楼切片，金飞檐先于屋瓦绘制以显露红琉璃瓦坡面
func westPalaceGatePieces(wing changanWestGateWing) []SpritePiece {
	var pieces []SpritePiece
	if wing.withPillars {
		for _, dyP := range [2]int16{-(wing.span - 1), 0} {
			ox := -10*dyP - 6
			oy := 5*dyP + 12 - wing.liftY
			pieces = append(pieces, gatePillarColumn(ox, oy)...)
		}
	}
	for step := wing.span - 1; step >= 1; step-- {
		pieces = append(pieces, isometricSprite(changanPalaceEaveMid, -32, -46-wing.liftY, 0, -step, 0))
	}
	pieces = append(pieces, isometricSprite(changanPalaceEaveEnd, -42, -46-wing.liftY, 0, 0, 0))
	for step := wing.span - 1; step >= 0; step-- {
		pieces = append(pieces, mirroredIsometricSprite(changanHallRoof, 34, -8, -41-wing.liftY, 0, -step))
	}
	return shiftPieces(pieces, wing.shiftX, wing.shiftY)
}

// nwDarkHousePieces 西市北段青灰重檐阁楼切片，严格按 2:1 等距拼合
func nwDarkHousePieces() []SpritePiece {
	return []SpritePiece{
		{ImageID: changanCreamFill, OffsetX: 27, OffsetY: -34, Transform: pieceMirror},
		{ImageID: changanCreamFill, OffsetX: 17, OffsetY: -29, Transform: pieceMirror},
		{ImageID: changanDarkLattice, OffsetX: 26, OffsetY: -36, Transform: pieceMirror},
		{ImageID: changanCreamFill, OffsetX: -18, OffsetY: -29, Transform: 0},
		{ImageID: changanCreamFill, OffsetX: -8, OffsetY: -34, Transform: 0},
		{ImageID: changanCreamFill, OffsetX: 2, OffsetY: -39, Transform: 0},
		{ImageID: changanCreamFill, OffsetX: 12, OffsetY: -44, Transform: 0},
		{ImageID: changanDarkLattice, OffsetX: -8, OffsetY: -38, Transform: 0},
		{ImageID: changanVerandaCorner, OffsetX: -32, OffsetY: -36, Transform: 0},
		{ImageID: changanVerandaEave, OffsetX: -11, OffsetY: -41, Transform: pieceMirror},
		{ImageID: changanVerandaEave, OffsetX: -21, OffsetY: -46, Transform: pieceMirror},
		{ImageID: changanVerandaEave, OffsetX: -31, OffsetY: -51, Transform: pieceMirror},
		{ImageID: changanPillarBase, OffsetX: -22, OffsetY: -20, Transform: 0},
		{ImageID: changanPalacePillar, OffsetX: -21, OffsetY: -32, Transform: 0},
		{ImageID: changanPalacePillar, OffsetX: -21, OffsetY: -42, Transform: 0},
		{ImageID: changanPillarBase, OffsetX: 18, OffsetY: -40, Transform: 0},
		{ImageID: changanPalacePillar, OffsetX: 19, OffsetY: -52, Transform: 0},
		{ImageID: changanPalacePillar, OffsetX: 19, OffsetY: -62, Transform: 0},
		{ImageID: changanPalaceEaveMid, OffsetX: -20, OffsetY: -78, Transform: 0},
		{ImageID: changanPalaceEaveMid, OffsetX: -30, OffsetY: -73, Transform: 0},
		{ImageID: changanPalaceEaveMid, OffsetX: -40, OffsetY: -68, Transform: 0},
		{ImageID: changanPalaceEaveEnd, OffsetX: -60, OffsetY: -66, Transform: 0},
		{ImageID: changanDarkRoof, OffsetX: -36, OffsetY: -77, Transform: pieceMirror},
		{ImageID: changanDarkRoof, OffsetX: -26, OffsetY: -72, Transform: pieceMirror},
		{ImageID: changanDarkRoof, OffsetX: -16, OffsetY: -67, Transform: pieceMirror},
		{ImageID: changanDarkRoof, OffsetX: -6, OffsetY: -62, Transform: pieceMirror},
		{ImageID: changanDarkRoof, OffsetX: 4, OffsetY: -57, Transform: pieceMirror},
		{ImageID: changanClothBanner, OffsetX: -53, OffsetY: -46, Transform: 0},
		{ImageID: changanSmallLantern, OffsetX: -57, OffsetY: -45, Transform: 0},
		{ImageID: changanSmallLantern, OffsetX: -20, OffsetY: -30, Transform: 0},
		{ImageID: changanSmallLantern, OffsetX: 20, OffsetY: -50, Transform: 0},
	}
}

// swRedHousePieces 西门南侧红瓦铺面民居切片，严格按 2:1 等距拼合
func swRedHousePieces() []SpritePiece {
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
		{ImageID: changanSmallLantern, OffsetX: -20, OffsetY: -30, Transform: 0},
		{ImageID: changanSmallLantern, OffsetX: 10, OffsetY: -45, Transform: 0},
		{ImageID: changanClayJar, OffsetX: -59, OffsetY: -22, Transform: 0},
	}
}

// westHouseFlowersPieces 西市阁楼南侧墙根花卉
func westHouseFlowersPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(changanFlowerPurple, 9, 13, -14, 0, 0),
		standingSprite(changanFlowerRed, 8, 14, -4, 4, 0),
	}
}

// twinSunflowerPieces 西市路旁双株向日葵
func twinSunflowerPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(changanSunflower, 13, 38, -16, -2, 0),
		standingSprite(changanSunflower, 13, 38, -26, 3, 0),
	}
}

// mapleTreePieces 西市北街口秋枫树
func mapleTreePieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(changanMapleTrunk, 28, 66, -16, -4, 0),
		standingSprite(changanMapleLeafA, 24, 22, -28, -40, 0),
		standingSprite(changanMapleLeafB, 24, 22, -6, -44, 0),
		standingSprite(changanMapleLeafMid, 19, 28, -26, -54, 0),
		standingSprite(changanMapleLeafTop, 14, 24, -14, -62, 0),
		standingSprite(changanMapleLeafB, 24, 22, -20, -50, 0),
		standingSprite(changanMapleLeafLow, 12, 12, -2, -36, 0),
		standingSprite(changanMapleLeafSide, 11, 16, -32, -52, 0),
	}
}

// bigGreenTreePieces 西南绿地大树
func bigGreenTreePieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(changanGreenTrunk, 15, 45, 0, 4, 0),
		standingSprite(changanGreenLeafC, 19, 22, -18, -22, 0),
		standingSprite(changanGreenLeafD, 20, 26, 16, -22, 0),
		standingSprite(changanGreenLeafC, 19, 22, 0, -28, 0),
		standingSprite(changanGreenLeafA, 19, 22, -14, -38, 0),
		standingSprite(changanGreenLeafB, 20, 26, 10, -40, 0),
		standingSprite(changanGreenLeafA, 19, 22, -2, -54, 0),
		standingSprite(changanGreenLeafB, 20, 26, 0, -44, 0),
	}
}

// swOuterJarsPieces 西南红瓦民居外侧草坪上的陶坛组
func swOuterJarsPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(changanRedJar, 8, 14, -14, 0, 0),
		standingSprite(changanRedJar, 8, 14, -6, 6, 0),
		standingSprite(changanClayJar, 8, 14, -2, -4, 0),
	}
}

// nwVeggieRackPieces 西北草坪三层晾菜木架与陶坛
func nwVeggieRackPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(changanSmallJar, 7, 16, -12, -16, 0),
		standingSprite(changanVeggieTray, 11, 14, 0, 0, 0),
		standingSprite(changanVeggieTray, 11, 14, 0, -10, 0),
		standingSprite(changanVeggieTray, 11, 14, 0, -20, 0),
		standingSprite(changanRackPost, 2, 12, -9, 2, 0),
		standingSprite(changanRackPost, 2, 12, -9, -10, 0),
		standingSprite(changanRackPost, 2, 12, 9, 2, 0),
		standingSprite(changanRackPost, 2, 12, 9, -10, 0),
	}
}

// nwVeggieSideTrayPieces 西北菜架右侧菜筐与红花
func nwVeggieSideTrayPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(changanVeggieTray, 11, 14, 4, 2, 0),
		standingSprite(changanFlowerRed, 8, 14, -8, -8, 0),
	}
}

// swParkPropsPieces 西南大树下竹篓、陶坛、盆花与碎石组合
func swParkPropsPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(changanBasket, 8, 22, -6, -8, 0),
		standingSprite(changanRedJar, 8, 14, 0, -10, 0),
		standingSprite(changanPotFlowers, 8, 14, -8, -10, 0),
		standingSprite(changanClayJar, 8, 15, -6, 0, 0),
		standingSprite(changanClayJar, 8, 15, 6, -2, 0),
		standingSprite(changanSmallJar, 7, 16, 2, 6, 0),
		standingSprite(changanSmallJar, 7, 16, 13, 2, 0),
		standingSprite(changanPebbles, 7, 8, 16, 10, 0),
	}
}

// swOuterTubsPieces 西南外侧草坪路边双联青菜簸箕
func swOuterTubsPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(changanGreenTub, 18, 14, 0, 0, 0),
		standingSprite(changanVeggieTray, 11, 14, 16, 6, 0),
	}
}

// nwNorthGardenClusterA 西北街区北沿菜架、向日葵与苔石灌木组合
func nwNorthGardenClusterA() []SpritePiece {
	pieces := shiftPieces(nwVeggieRackPieces(), -26, 6)
	pieces = append(pieces,
		standingSprite(changanSunflower, 13, 38, -8, -10, 0),
		standingSprite(changanMossShrub, 16, 26, 20, -4, 0),
		standingSprite(changanPotFlowers, 8, 16, 16, -14, 0),
	)
	return pieces
}

// nwNorthGardenClusterB 西北街区北沿假山石与双座三层菜架组合
func nwNorthGardenClusterB() []SpritePiece {
	pieces := []SpritePiece{
		standingSprite(changanRockery, 15, 26, -12, 2, 0),
	}
	pieces = append(pieces, shiftPieces(nwVeggieRackPieces(), 14, -8)...)
	pieces = append(pieces, shiftPieces(nwVeggieRackPieces(), 30, -16)...)
	return pieces
}

// seOuterVeggieFencePieces 南外草坪双只菜簸箕与矮木栅栏
func seOuterVeggieFencePieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(changanGreenTub, 18, 14, -18, 0, 0),
		standingSprite(changanVeggieTray, 11, 14, -2, 6, 0),
		standingSprite(changanFenceRail, 5, 3, 12, -2, 0),
		standingSprite(changanFenceRail, 5, 3, 22, 3, 0),
		standingSprite(changanFencePost, 2, 11, 7, 2, 0),
		standingSprite(changanFencePost, 2, 11, 17, 7, 0),
		standingSprite(changanFencePost, 2, 11, 27, 12, 0),
	}
}

// seOuterRedJarsPieces 南外草坪黑边斜排三只暗红釉陶坛、白花及东南角灌木与小陶坛
func seOuterRedJarsPieces() []SpritePiece {
	return []SpritePiece{
		standingSprite(changanRedJar, 8, 14, -14, -6, 0),
		standingSprite(changanRedJar, 8, 14, -2, 0, 0),
		standingSprite(changanRedJar, 8, 14, 10, 6, 0),
		standingSprite(changanFlowerWhite, 8, 15, 22, 10, 0),
		standingSprite(changanShrub, 19, 28, 38, 12, 0),
		standingSprite(changanSmallJar, 7, 16, 48, 16, 0),
	}
}

// redHallSections 分三个视口安全锚点 (60,2)、(63,2)、(64,2) 构建东北角九开间红瓦府邸
func redHallSections() ([]SpritePiece, []SpritePiece, []SpritePiece) {
	const originX, originY int16 = 67, 2
	var a1, a2, a3 []SpritePiece

	// 用 int16 计算锚点坐标，防止中间结果 int8 溢出
	isoAt := func(imageID, baseX, baseY, dx, dy, ax, ay int16) SpritePiece {
		return isometricSprite(imageID, baseX, baseY, dx+(originX-ax), dy+(originY-ay), 0)
	}
	misoAt := func(imageID, width, baseX, baseY, dx, dy, ax, ay int16) SpritePiece {
		return mirroredIsometricSprite(imageID, width, baseX, baseY, dx+(originX-ax), dy+(originY-ay))
	}
	standAt := func(imageID, bx, by, ox, oy, ax, ay int16) SpritePiece {
		ddx := 10 * ((originX - originY) - (ax - ay))
		ddy := 5 * ((originX + originY) - (ax + ay))
		return standingSprite(imageID, bx, by, ox+ddx, oy+ddy, 0)
	}

	// 右侧深红砖木山墙与白灰山尖
	for dy := int16(-2); dy <= 0; dy++ {
		a3 = append(a3,
			misoAt(changanHallWallRed, 10, 0, -3, -1, dy, 64, 2),
			misoAt(changanHallWallRed, 10, 0, -14, -1, dy, 64, 2),
			misoAt(changanHallWallTrim, 10, 0, -25, -1, dy, 64, 2),
			misoAt(changanHallGableCap, 10, 0, -35, -1, dy, 64, 2),
			misoAt(changanHallGableCap, 10, 0, -42, -1, dy, 64, 2),
		)
	}
	a3 = append(a3,
		misoAt(changanHallGableCap, 10, 0, -47, -1, -1, 64, 2),
		misoAt(changanHallGableCap, 10, 0, -49, -1, -2, 64, 2),
	)

	// 正面墙基与九扇完整对称立面（三花格窗 + 三雕花门 + 三花格窗）
	for dx := int16(-9); dx < 0; dx++ {
		panel := changanHallLattice
		if dx >= -6 && dx <= -4 {
			panel = changanHallDoor
		}
		switch {
		case dx <= -7:
			a1 = append(a1, isoAt(changanHallPlinth, -10, -4, dx, 0, 60, 2), misoAt(panel, 10, -10, -34, dx, 0, 60, 2))
		case dx <= -4:
			a2 = append(a2, isoAt(changanHallPlinth, -10, -4, dx, 0, 63, 2), misoAt(panel, 10, -10, -34, dx, 0, 63, 2))
		default:
			a3 = append(a3, isoAt(changanHallPlinth, -10, -4, dx, 0, 64, 2), misoAt(panel, 10, -10, -34, dx, 0, 64, 2))
		}
	}

	// 左右两根前檐朱红立柱
	for _, pillar := range [2]struct {
		ox, oy, ax, ay int16
		isLeft         bool
	}{{-99, -40, 60, 2, true}, {-8, 5, 64, 2, false}} {
		col := []SpritePiece{
			standAt(changanPillarBase, 5, 17, pillar.ox, pillar.oy, pillar.ax, pillar.ay),
			standAt(changanPillarShaft, 4, 11, pillar.ox, pillar.oy-9, pillar.ax, pillar.ay),
			standAt(changanPillarShaft, 4, 11, pillar.ox, pillar.oy-19, pillar.ax, pillar.ay),
			standAt(changanPillarShaft, 4, 11, pillar.ox, pillar.oy-29, pillar.ax, pillar.ay),
			standAt(changanPillarShaft, 4, 11, pillar.ox, pillar.oy-36, pillar.ax, pillar.ay),
		}
		if pillar.isLeft {
			a1 = append(a1, col...)
		} else {
			a3 = append(a3, col...)
		}
	}

	// 右侧收边白脊与前后双层深坡红瓦
	a3 = append(a3,
		misoAt(changanHallRidgeBeam, 18, 2, -60, -1, -1, 64, 2),
		misoAt(changanHallRidgeBeam, 18, -3, -51, -1, 0, 64, 2),
	)
	for dx := int16(-9); dx < 0; dx++ {
		switch {
		case dx <= -7:
			a1 = append(a1, isoAt(changanHallRoof, -14, -64, dx, -1, 60, 2), isoAt(changanHallRoof, -14, -57, dx, 0, 60, 2))
		case dx <= -4:
			a2 = append(a2, isoAt(changanHallRoof, -14, -64, dx, -1, 63, 2), isoAt(changanHallRoof, -14, -57, dx, 0, 63, 2))
		default:
			a3 = append(a3, isoAt(changanHallRoof, -14, -64, dx, -1, 64, 2), isoAt(changanHallRoof, -14, -57, dx, 0, 64, 2))
		}
	}

	// 左侧折角脊、通长顶脊与左端翘角（各段随对应锚点绘制，避免被后一锚点红瓦遮盖）
	a1 = append(a1,
		isoAt(changanHallRidge, -16, -68, -9, -1, 60, 2),
		isoAt(changanHallHorn, 2, -82, -9, -1, 60, 2),
	)
	for dx := int16(-8); dx < 0; dx++ {
		switch {
		case dx <= -7:
			a1 = append(a1, isoAt(changanHallRidgeBeam, -2, -68, dx, -1, 60, 2))
		case dx <= -4:
			a2 = append(a2, isoAt(changanHallRidgeBeam, -2, -68, dx, -1, 63, 2))
		default:
			a3 = append(a3, isoAt(changanHallRidgeBeam, -2, -68, dx, -1, 64, 2))
		}
	}

	return a1, a2, a3
}

func statuePedestalPieces(shiftX, shiftY int16) []SpritePiece {
	h := int16(14)
	pieces := flowerPotPieces(0, -14)
	pieces = append(pieces, raisedBoxPieces(2, 2, h, stoneBoxSkin)...)
	pieces = append(pieces, standingSprite(changanStatue, 27, 78, 0, 2-h, 0))
	for _, pot := range [][2]int16{{-20, -4}, {20, -4}, {0, 6}} {
		pieces = append(pieces, flowerPotPieces(pot[0], pot[1])...)
	}
	return shiftPieces(pieces, shiftX, shiftY)
}

func shiftPieces(pieces []SpritePiece, dx, dy int16) []SpritePiece {
	for i := range pieces {
		if pieces[i].Transform&pieceMirror != 0 {
			pieces[i].OffsetX -= int8(dx)
		} else {
			pieces[i].OffsetX += int8(dx)
		}
		pieces[i].OffsetY += int8(dy)
	}
	return pieces
}
