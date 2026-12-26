package fabao

import "fmt"

// CheckCastLimit 校验祭宝特技在当前战斗内是否仍有可用次数（每件佩戴的法宝对应一次独立祭宝）
func CheckCastLimit(skillID int32, skillName string, maxUses int32, usedCounts map[int32]int32) (bool, string) {
	_, occ, ok := BaseSkillID(skillID)
	if !ok {
		return false, ""
	}
	if maxUses <= int32(occ) {
		return true, fmt.Sprintf("当前未佩戴对应法宝，无法施放%s，改用普通攻击。", skillName)
	}
	if usedCounts[skillID] >= 1 {
		return true, fmt.Sprintf("%s每场战斗仅限使用一次，改用普通攻击。", skillName)
	}
	return false, ""
}

// RecordCast 记录一次祭宝特技施放次数
func RecordCast(usedCounts *map[int32]int32, skillID int32) {
	if usedCounts == nil || !IsSkillID(skillID) {
		return
	}
	if *usedCounts == nil {
		*usedCounts = make(map[int32]int32)
	}
	(*usedCounts)[skillID]++
}
