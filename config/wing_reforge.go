package config

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
)

// 仙级梧桐晶模板编号与洗练上限参数（无符号 2300002505，对应 5251616.png 第 5 帧）
const (
	WingWutongCrystalID           int32 = -1994964791
	WingWutongCrystalName               = "仙级梧桐晶"
	WingWutongCrystalPriceCrystal int32 = 5
	WingWutongMaxBonusPoints      int16 = 120
	WingWutongSingleStatCap       int16 = 50
)

// IsWingWutongCrystalID 判断模板编号是否为仙级梧桐晶
func IsWingWutongCrystalID(templateID int32) bool {
	return templateID == WingWutongCrystalID
}

// FormatWingWutongCrystalDetailDescription 生成仙级梧桐晶在商店或背包中的详情文本（OpCode 1032）
func FormatWingWutongCrystalDetailDescription(count int32) string {
	lines := []string{
		WingWutongCrystalName,
		"*9位置：*0随身",
	}
	if count > 0 {
		lines = append(lines, fmt.Sprintf("*9数量：*0%d", count))
	}
	lines = append(lines, fmt.Sprintf("*9售价：*0%d 仙晶", WingWutongCrystalPriceCrystal))
	lines = append(lines, "*9描述：*0可在羽翼专家处或直接使用打开羽翼洗练界面，为羽翼随机重铸附加属性")
	return strings.Join(lines, "_")
}

// WingWutongMaxBonusForLevel 返回指定穿戴等级羽翼可洗练出的附加属性总点数上限
func WingWutongMaxBonusForLevel(wingLevel int16) int16 {
	if wingLevel <= 0 {
		return 0
	}
	if wingLevel > WingWutongMaxBonusPoints {
		return WingWutongMaxBonusPoints
	}
	return wingLevel
}

// RollWingWutongBonusPointsWithRand 使用指定随机源为羽翼抽取仙级梧桐晶附加五维属性点
// 高数值按累计概率分档（>=50 为 10%，其中 >=60 占 50%、>=70 占 30%、>=80 占 15%、>=90 占 4%、100~120 占 1%）；
// 总点数达到 2 点及以上时与装备锻造一致有概率分为两条不同属性，超过 50 点必为两条，低于 120 级的羽翼按同一难度曲线等比例缩放至等级上限
func RollWingWutongBonusPointsWithRand(wingLevel int16, r *rand.Rand) EquipmentBonusPoints {
	maxTotal := WingWutongMaxBonusForLevel(wingLevel)
	if maxTotal <= 0 {
		return EquipmentBonusPoints{}
	}

	roll := intNWithRand(r, 10000)
	var raw int16
	switch {
	case roll < 3000:
		return EquipmentBonusPoints{}
	case roll < 6600:
		raw = int16(1 + intNWithRand(r, 15))
	case roll < 8200:
		raw = int16(16 + intNWithRand(r, 15))
	case roll < 9000:
		raw = int16(31 + intNWithRand(r, 19))
	case roll < 9500:
		raw = int16(50 + intNWithRand(r, 10))
	case roll < 9700:
		raw = int16(60 + intNWithRand(r, 10))
	case roll < 9850:
		raw = int16(70 + intNWithRand(r, 10))
	case roll < 9960:
		raw = int16(80 + intNWithRand(r, 10))
	case roll < 9990:
		raw = int16(90 + intNWithRand(r, 10))
	default:
		raw = int16(100 + intNWithRand(r, 21))
	}

	total := raw
	if maxTotal != WingWutongMaxBonusPoints {
		total = int16(math.Round(float64(raw) * float64(maxTotal) / float64(WingWutongMaxBonusPoints)))
		if total < 1 {
			total = 1
		}
		if total > maxTotal {
			total = maxTotal
		}
	}

	var bp EquipmentBonusPoints
	firstIdx := intNWithRand(r, 5)
	if total == 1 {
		addBonusPointByIndex(&bp, firstIdx, total)
		return bp
	}

	if total <= WingWutongSingleStatCap {
		if intNWithRand(r, 2) == 0 {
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

	singleCap := WingWutongSingleStatCap
	if total > singleCap*2 {
		singleCap = (WingWutongMaxBonusPoints + 1) / 2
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

// RollWingWutongBonusPoints 为羽翼随机抽取仙级梧桐晶附加五维属性点
func RollWingWutongBonusPoints(wingLevel int16) EquipmentBonusPoints {
	return RollWingWutongBonusPointsWithRand(wingLevel, nil)
}
