package tw_map

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
)

// createStoredZip 打包 STORE 模式无压缩单文件 ZIP
func createStoredZip(filename string, payload []byte) []byte {
	fnLen := len(filename)
	totalLen := 30 + fnLen + len(payload)
	buf := make([]byte, totalLen)

	buf[0] = 0x50
	buf[1] = 0x4B
	buf[2] = 0x03
	buf[3] = 0x04

	buf[4] = 20
	buf[5] = 0

	binary.LittleEndian.PutUint32(buf[14:18], crc32.ChecksumIEEE(payload))
	pLen := uint32(len(payload))
	binary.LittleEndian.PutUint32(buf[18:22], pLen)
	binary.LittleEndian.PutUint32(buf[22:26], pLen)

	binary.LittleEndian.PutUint16(buf[26:28], uint16(fnLen))

	copy(buf[30:], []byte(filename))
	copy(buf[30+fnLen:], payload)

	return buf
}

// GenerateSyntheticMapAssets 将 MapScene 序列化为客户端所需的 map.c（图元组件）与 map.g（地表与碰撞网格）
func GenerateSyntheticMapAssets(scene *MapScene) ([]byte, []byte) {
	if scene == nil {
		scene = NewChanganCityMap()
	}

	paletteCount := int16(len(scene.Palette))
	if paletteCount == 0 {
		scene.Palette = []TilePaletteItem{{PaletteIndex: 0, ImageID: 110, LayerType: 0, GridWidth: 1, GridHeight: 1}}
		paletteCount = 1
	}

	// map.c：图元切片组件字典
	bufC := new(bytes.Buffer)
	_ = binary.Write(bufC, binary.BigEndian, uint16(paletteCount))
	_ = binary.Write(bufC, binary.BigEndian, uint16(610))

	for _, item := range scene.Palette {
		bufC.WriteByte(0)

		layer := byte(item.LayerType)
		if layer == 0 {
			layer = 2
		}
		bufC.WriteByte(layer)

		gridW := uint8(item.GridWidth)
		if gridW == 0 {
			gridW = 1
		}
		gridH := uint8(item.GridHeight)
		if gridH == 0 {
			gridH = 1
		}
		bufC.WriteByte(gridW)
		bufC.WriteByte(gridH)

		if len(item.Pieces) == 0 {
			bufC.WriteByte(1)
			_ = binary.Write(bufC, binary.BigEndian, uint16(item.ImageID))
			bufC.WriteByte(0xF6) // X 偏移 -10，对齐 20px 宽菱形瓦片中心
			bufC.WriteByte(0xF6) // Y 偏移 -10，抵消客户端 aa.java 传入的 +d 底角基准
			bufC.WriteByte(0)
		} else {
			bufC.WriteByte(byte(len(item.Pieces)))
			for _, p := range item.Pieces {
				_ = binary.Write(bufC, binary.BigEndian, uint16(p.ImageID))
				bufC.WriteByte(byte(p.OffsetX))
				bufC.WriteByte(byte(p.OffsetY))
				bufC.WriteByte(byte(p.Transform))
			}
		}
	}
	zipC := createStoredZip("map.c", bufC.Bytes())

	// map.g：地表索引阵列与碰撞位图
	gridW := int(scene.GridWidth)
	gridH := int(scene.GridHeight)
	gridCells := gridW * gridH
	bitmaskBytes := (gridCells + 7) / 8

	bufG := new(bytes.Buffer)
	bufG.WriteByte(byte(paletteCount))

	for _, item := range scene.Palette {
		_ = binary.Write(bufG, binary.BigEndian, uint16(item.PaletteIndex))
	}

	bufG.WriteByte(0)
	bufG.WriteByte(byte(gridW))
	bufG.WriteByte(byte(gridH))
	bufG.WriteByte(byte(scene.TileWidth))
	bufG.WriteByte(byte(scene.TileHeight))

	for y := 0; y < gridH; y++ {
		for x := 0; x < gridW; x++ {
			var val int16 = 0
			if y < len(scene.TerrainMatrix) && x < len(scene.TerrainMatrix[y]) {
				val = scene.TerrainMatrix[y][x]
			}
			bufG.WriteByte(byte(val))
		}
	}

	obsArray := make([]byte, bitmaskBytes)
	for y := 0; y < gridH; y++ {
		for x := 0; x < gridW; x++ {
			if scene.IsObstacle(int16(x), int16(y)) {
				idx := y*gridW + x
				obsArray[idx/8] |= (1 << uint(idx%8))
			}
		}
	}
	bufG.Write(obsArray)

	shadowArray := make([]byte, bitmaskBytes)
	bufG.Write(shadowArray)

	zipG := createStoredZip("map.g", bufG.Bytes())
	return zipC, zipG
}
