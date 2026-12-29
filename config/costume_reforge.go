package config

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

// 霓裳灵晶模板编号与洗炼上限参数（无符号 2300702102，对应 5211616.png 第 2 帧蓝色晶石）
const (
	CostumeReforgeCrystalID       int32 = -1994265194
	LegacyCostumeReforgeCrystalID int32 = -1994265188 // 旧版 2300702108，读取与归一化时自动迁移
	CostumeReforgeCrystalName           = "霓裳灵晶"

	CostumeReforgeMaxBonusPoints  int16 = 120
	CostumeReforgeSingleStatCap   int16 = 80
	CostumeReforgeDualStatPercent       = 75
)

// IsCostumeReforgeCrystalID 判断模板编号是否为霓裳灵晶（兼容旧版编号）
func IsCostumeReforgeCrystalID(templateID int32) bool {
	return templateID == CostumeReforgeCrystalID || templateID == LegacyCostumeReforgeCrystalID
}

// NormalizeCostumeReforgeCrystalID 将旧版霓裳灵晶编号迁移至现行编号
func NormalizeCostumeReforgeCrystalID(templateID int32) int32 {
	if templateID == LegacyCostumeReforgeCrystalID {
		return CostumeReforgeCrystalID
	}
	return templateID
}

// FormatCostumeReforgeCrystalDetailDescription 生成霓裳灵晶在背包与查看弹窗中的详情文本（OpCode 1032）
func FormatCostumeReforgeCrystalDetailDescription(count int32) string {
	lines := []string{
		CostumeReforgeCrystalName,
		"*9位置：*0随身",
	}
	if count > 0 {
		lines = append(lines, fmt.Sprintf("*9数量：*0%d", count))
	}
	lines = append(lines, "*9描述：*0太虚四象阵凝聚而成的霓裳灵晶，可在天工铸造师处或直接使用打开时装洗炼界面，为时装随机重铸附加属性。")
	return strings.Join(lines, "_")
}

// RollCostumeReforgeBonusPointsWithRand 使用指定随机源为时装抽取附加五维属性点（数值上限与羽翼一致，高档概率低于羽翼）
func RollCostumeReforgeBonusPointsWithRand(r *rand.Rand) EquipmentBonusPoints {
	roll := intNWithRand(r, 10000)
	var total int16
	switch {
	case roll < 600:
		return EquipmentBonusPoints{}
	case roll < 2000:
		total = int16(1 + intNWithRand(r, 19))
	case roll < 4400:
		total = int16(20 + intNWithRand(r, 20))
	case roll < 6600:
		total = int16(40 + intNWithRand(r, 10))
	case roll < 8200:
		total = int16(50 + intNWithRand(r, 10))
	case roll < 9200:
		total = int16(60 + intNWithRand(r, 10))
	case roll < 9700:
		total = int16(70 + intNWithRand(r, 10))
	case roll < 9900:
		total = int16(80 + intNWithRand(r, 10))
	case roll < 9975:
		total = int16(90 + intNWithRand(r, 10))
	default:
		total = int16(100 + intNWithRand(r, 21))
	}

	var bp EquipmentBonusPoints
	firstIdx := intNWithRand(r, 5)
	if total == 1 {
		addBonusPointByIndex(&bp, firstIdx, total)
		return bp
	}

	if total <= CostumeReforgeSingleStatCap {
		if intNWithRand(r, 100) >= CostumeReforgeDualStatPercent {
			addBonusPointByIndex(&bp, firstIdx, total)
			return bp
		}
		v1 := int16(1 + intNWithRand(r, int(total-1)))
		v2 := total - v1
		secondIdx := (firstIdx + 1 + intNWithRand(r, 4)) % 5
		addBonusPointByIndex(&bp, firstIdx, v1)
		addBonusPointByIndex(&bp, secondIdx, v2)
		return bp
	}

	singleCap := CostumeReforgeSingleStatCap
	if total > singleCap*2 {
		singleCap = (total + 1) / 2
	}
	minV1 := int(total - singleCap)
	maxV1 := int(singleCap)
	v1 := int16(minV1 + intNWithRand(r, maxV1-minV1+1))
	v2 := total - v1
	secondIdx := (firstIdx + 1 + intNWithRand(r, 4)) % 5
	addBonusPointByIndex(&bp, firstIdx, v1)
	addBonusPointByIndex(&bp, secondIdx, v2)
	return bp
}

// RollCostumeReforgeBonusPoints 为时装随机抽取附加五维属性点
func RollCostumeReforgeBonusPoints() EquipmentBonusPoints {
	return RollCostumeReforgeBonusPointsWithRand(nil)
}
