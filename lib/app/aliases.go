package app

import (
	"net"

	"tw_wind/config"
	"tw_wind/lib/player"
	"tw_wind/lib/storage"
	"tw_wind/lib/wuhun"
)

// 玩家核心领域模型、容器、装备、属性与养成类型别名，底层实现位于 lib/player
type (
	Player                      = player.Player
	Pet                         = player.Pet
	MartialSoul                 = player.MartialSoul
	Wing                        = player.Wing
	Mount                       = player.Mount
	TitleDefinition             = player.TitleDefinition
	Wealth                      = player.Wealth
	LearnedSkill                = player.LearnedSkill
	SkillBook                   = player.SkillBook
	QuestStatus                 = player.QuestStatus
	PlayerQuest                 = player.PlayerQuest
	AutoHealConfig              = player.AutoHealConfig
	ClientGameConfig            = player.ClientGameConfig
	PKSystem                    = player.PKSystem
	TeamInfo                    = player.TeamInfo
	SocialInfo                  = player.SocialInfo
	BattleState                 = player.BattleState
	VipPrivilegeState           = player.VipPrivilegeState
	StatPoints                  = player.StatPoints
	DualBuild                   = player.DualBuild
	CultivationLevel            = player.CultivationLevel
	CombatStats                 = player.CombatStats
	RaceCoefficients            = player.RaceCoefficients
	StatModifier                = player.StatModifier
	ItemType                    = player.ItemType
	EquipSlot                   = player.EquipSlot
	InlaidGem                   = player.InlaidGem
	Item                        = player.Item
	Inventory                   = player.Inventory
	ConsumableSlotSync          = player.ConsumableSlotSync
	ConsumableUseResult         = player.ConsumableUseResult
	PostBattleAutoRestoreResult = player.PostBattleAutoRestoreResult
	MoveBagItemResult           = player.MoveBagItemResult
	SplitBagItemResult          = player.SplitBagItemResult
	OrganizeInventoryResult     = player.OrganizeInventoryResult
	EquipAppendResult           = player.EquipAppendResult
	FabaoSystem                 = player.FabaoSystem
	FabaoAppendResult           = player.FabaoAppendResult
	WingReforgeResult           = player.WingReforgeResult
	AppearanceDefinition        = player.AppearanceDefinition
	PlayerArmorAppearance       = player.PlayerArmorAppearance
	CharacterListAppearance     = player.CharacterListAppearance
	BattleEquipEffects          = player.BattleEquipEffects
	PlayerPowerBreakdown        = player.PlayerPowerBreakdown
	ShopBuybackEntry            = player.ShopBuybackEntry
	WuhunSlotDef                = player.WuhunSlotDef
	WuhunUpgradeResult          = player.WuhunUpgradeResult
)

// 玩家领域核心常量重导出
const (
	RaceHuman   = player.RaceHuman
	RaceDemon   = player.RaceDemon
	RaceSea     = player.RaceSea
	RaceFeather = player.RaceFeather

	SectWushuang = player.SectWushuang
	SectYingwu   = player.SectYingwu
	SectBiyun    = player.SectBiyun
	SectShushan  = player.SectShushan
	SectKunlun   = player.SectKunlun
	SectPenglai  = player.SectPenglai
	SectXinghun  = player.SectXinghun
	SectTianxuan = player.SectTianxuan

	BaseCritDamageBP                = player.BaseCritDamageBP
	DefaultCurseResist              = player.DefaultCurseResist
	StatRespecUnitCost              = player.StatRespecUnitCost
	StatRespecClientDisplayUnitCost = player.StatRespecClientDisplayUnitCost
	StatRespecPillTemplateID        = player.StatRespecPillTemplateID
	StatRespecFormID                = player.StatRespecFormID
	StatRespecModeCode              = player.StatRespecModeCode
	StatRespecMenuResource          = player.StatRespecMenuResource

	MaxVipLevel = player.MaxVipLevel

	QuestStatusAvailable = player.QuestStatusAvailable
	QuestStatusAccepted  = player.QuestStatusAccepted
	QuestStatusReady     = player.QuestStatusReady
	QuestStatusCompleted = player.QuestStatusCompleted

	StateNone            = player.StateNone
	StateWaitingCommand  = player.StateWaitingCommand
	StateExecutingAction = player.StateExecutingAction
	StateRoundEnd        = player.StateRoundEnd
	StateBattleEnded     = player.StateBattleEnded

	ItemTypeGeneral    = player.ItemTypeGeneral
	ItemTypeEquip      = player.ItemTypeEquip
	ItemTypeConsumable = player.ItemTypeConsumable
	ItemTypeEssence    = player.ItemTypeEssence
	ItemTypeSoul       = player.ItemTypeSoul

	EquipSlotNone     = player.EquipSlotNone
	EquipSlotHelmet   = player.EquipSlotHelmet
	EquipSlotShoulder = player.EquipSlotShoulder
	EquipSlotArmor    = player.EquipSlotArmor
	EquipSlotBelt     = player.EquipSlotBelt
	EquipSlotPants    = player.EquipSlotPants
	EquipSlotNecklace = player.EquipSlotNecklace
	EquipSlotCloak    = player.EquipSlotCloak
	EquipSlotBracer   = player.EquipSlotBracer
	EquipSlotGloves   = player.EquipSlotGloves
	EquipSlotShoes    = player.EquipSlotShoes
	EquipSlotRingLeft = player.EquipSlotRingLeft
	EquipSlotRingRgt  = player.EquipSlotRingRgt
	EquipSlotWeapon   = player.EquipSlotWeapon
	EquipSlotTalisman = player.EquipSlotTalisman
	EquipSlotArtifact = player.EquipSlotArtifact
	EquipSlotCostume  = player.EquipSlotCostume
	EquipSlotWing     = player.EquipSlotWing

	BagTabMain                = player.BagTabMain
	BagTabMaterial            = player.BagTabMaterial
	BagTabQuest               = player.BagTabQuest
	BagTabTemp                = player.BagTabTemp
	DefaultBagRows            = player.DefaultBagRows
	DefaultMaterialRows       = player.DefaultMaterialRows
	BagSlotsPerRow            = player.BagSlotsPerRow
	DefaultBagCapacity        = player.DefaultBagCapacity
	DefaultMaterialCapacity   = player.DefaultMaterialCapacity
	MaxBagExpandCount         = player.MaxBagExpandCount
	MaxMaterialExpandCount    = player.MaxMaterialExpandCount
	MaterialBagGridSlotOffset = player.MaterialBagGridSlotOffset

	FabaoEquipSlotCount      = player.FabaoEquipSlotCount
	MaxShopBuybackItems      = player.MaxShopBuybackItems
	itemMonopolySkipAutoSell = player.ItemMonopolySkipAutoSell
	itemMonopolyStackable    = player.ItemMonopolyStackable

	StorageSlotTag         = player.StorageSlotTag
	DefaultStorageRows     = player.DefaultStorageRows
	StorageSlotsPerRow     = player.StorageSlotsPerRow
	DefaultStorageCapacity = player.DefaultStorageCapacity
	MaxStorageExpandCount  = player.MaxStorageExpandCount

	MaxFriendIntimacy = player.MaxFriendIntimacy

	WuhunSlotCount           = player.WuhunSlotCount
	WuhunMaxLevel            = player.WuhunMaxLevel
	WuhunBaseCostSilver      = player.WuhunBaseCostSilver
	WuhunCostGrowth          = player.WuhunCostGrowth
	WuhunSafeSuccessMaxLevel = player.WuhunSafeSuccessMaxLevel
	WuhunProtectStep         = player.WuhunProtectStep
	WuhunSetStep             = player.WuhunSetStep
	WuhunBatchUpgradeCount   = player.WuhunBatchUpgradeCount
)

var (
	Appearances   = player.Appearances
	WuhunSlotDefs = player.WuhunSlotDefs
)

// SetWuhunUpgradeRollForTest 替换武魂强化随机源并返回恢复函数（测试用）
func SetWuhunUpgradeRollForTest(fn func() int) func() {
	return wuhun.SetUpgradeRollForTest(fn)
}

// 玩家领域构造、查询与计算函数重导出
func NewPlayer(conn net.Conn, accountID int64, slotIndex int8, charID int32, name string, sectID int16, gender int8, spriteID int32) *Player {
	return player.NewPlayer(conn, accountID, slotIndex, charID, name, sectID, gender, spriteID)
}

func NewPlayerFromRecord(rec *storage.CharacterRecord) (*Player, error) {
	return player.NewPlayerFromRecord(rec)
}

func NewInventory(name string, capacity int16) *Inventory {
	return player.NewInventory(name, capacity)
}

func NextItemInstanceID() int64 {
	return player.NextItemInstanceID()
}

func CloneItem(src *Item, newInstanceID int64, count int32) *Item {
	return player.CloneItem(src, newInstanceID, count)
}

func NewCostumeItemFromTemplate(templateID int32) (*Item, error) {
	return player.NewCostumeItemFromTemplate(templateID)
}

func NewEquipmentItemFromTemplate(templateID int32, qualityTier int8) (*Item, error) {
	return player.NewEquipmentItemFromTemplate(templateID, qualityTier)
}

func ExperienceRequiredForLevel(level int) int64 {
	return player.ExperienceRequiredForLevel(level)
}

func MaxPotentialPointsForLevel(level int8) int16 {
	return player.MaxPotentialPointsForLevel(level)
}

func PotentialPointExpCost(pointIndex int16) int64 {
	return player.PotentialPointExpCost(pointIndex)
}

func PotentialPointsTotalExpCost(currentPotential, count int16) int64 {
	return player.PotentialPointsTotalExpCost(currentPotential, count)
}

func ResolvePlayerAvatarID(spriteID int32, raceCode, gender int8) int16 {
	return player.ResolvePlayerAvatarID(spriteID, raceCode, gender)
}

func StarterWeaponWorldImage(sectCode int) int32 {
	return player.StarterWeaponWorldImage(sectCode)
}

func ResolveWeaponAppearance(sectCode int8, requiredLevel int16) (weaponClass int8, imageID int32) {
	return player.ResolveWeaponAppearance(sectCode, requiredLevel)
}

func ResolveWeaponEffectAppearance(sectCode int8, quality int8) int32 {
	return player.ResolveWeaponEffectAppearance(sectCode, quality)
}

func ResolveArmorAppearance(slot EquipSlot, spriteID int32, gender int8, equipped bool, requiredLevel int16) int32 {
	return player.ResolveArmorAppearance(slot, spriteID, gender, equipped, requiredLevel)
}

func GemCombatStatsFromTemplate(tpl *config.GemTemplate) CombatStats {
	return player.GemCombatStatsFromTemplate(tpl)
}

func EvaluateEquipmentSets(eq *Inventory) []config.EquipSetEntry {
	return player.EvaluateEquipmentSets(eq)
}

func ApplyFabaoAttackPetModifiers(defender *config.BattleStats, atkPlayer *Player, atkFabaoActive bool) {
	player.ApplyFabaoAttackPetModifiers(defender, atkPlayer, atkFabaoActive)
}

func ApplyFabaoDefendPetModifiers(defender *config.BattleStats, defPlayer *Player, defFabaoActive bool) {
	player.ApplyFabaoDefendPetModifiers(defender, defPlayer, defFabaoActive)
}

func ApplyFabaoRandomAttackModifiers(defender *config.BattleStats, atkPlayer *Player, isMagical, targetIsPlayer, targetIsBackRow bool) {
	player.ApplyFabaoRandomAttackModifiers(defender, atkPlayer, isMagical, targetIsPlayer, targetIsBackRow)
}

func ApplyFabaoRandomDefendModifiers(defender *config.BattleStats, defPlayer *Player, isMagical, attackerIsPlayer, attackerIsBackRow bool) {
	player.ApplyFabaoRandomDefendModifiers(defender, defPlayer, isMagical, attackerIsPlayer, attackerIsBackRow)
}

func IsAutoSellEligibleEquipment(item *Item) bool {
	return player.IsAutoSellEligibleEquipment(item)
}

func CalculateItemSellPrice(item *Item, qty int32) int64 {
	return player.CalculateItemSellPrice(item, qty)
}

func ComputePlayerPowerBreakdown(p *Player) PlayerPowerBreakdown {
	return player.ComputePlayerPowerBreakdown(p)
}

func StrengthBadgeFromBaseAndTotal(baseTotal, grandTotal int) int8 {
	return player.StrengthBadgeFromBaseAndTotal(baseTotal, grandTotal)
}

func StrengthBadgeFromBreakdown(pb PlayerPowerBreakdown) int8 {
	return player.StrengthBadgeFromBreakdown(pb)
}

func StrengthBadgeFromPower(grandTotal int) int8 {
	return player.StrengthBadgeFromPower(grandTotal)
}

func StrengthBadgeName(badge int8) string {
	return player.StrengthBadgeName(badge)
}

func StrengthBadgeTitle(badge int8) string {
	return player.StrengthBadgeTitle(badge)
}

func WuhunQualityTier(level int16) (quality int8, tierName string, colorDigit byte) {
	return player.WuhunQualityTier(level)
}

func WuhunGlowCode(level int16) int {
	return player.WuhunGlowCode(level)
}

func WuhunSlotCellSpec(slotIdx int, level int16) string {
	return player.WuhunSlotCellSpec(slotIdx, level)
}

func WuhunSetTier(slotLevels []int16) int16 {
	return player.WuhunSetTier(slotLevels)
}

func WuhunSetBonusPercent(setTier int16) float64 {
	return player.WuhunSetBonusPercent(setTier)
}

func ApplyWuhunSetBonus(stats *CombatStats, setTier int16) {
	player.ApplyWuhunSetBonus(stats, setTier)
}

func WuhunUpgradeCostSilver(curLevel int16) int64 {
	return player.WuhunUpgradeCostSilver(curLevel)
}

func WuhunUpgradeSuccessRate(curLevel int16) int {
	return player.WuhunUpgradeSuccessRate(curLevel)
}

func DefaultLearnedSkillsForSect(sectCode int) []*LearnedSkill {
	return player.DefaultLearnedSkillsForSect(sectCode)
}

type (
	SectConvertWeaponScope      = player.SectConvertWeaponScope
	ConvertedWeaponSummary      = player.ConvertedWeaponSummary
	SectConvertResult           = player.SectConvertResult
	UnequippedGenderItemSummary = player.UnequippedGenderItemSummary
	GenderConvertResult         = player.GenderConvertResult
)

const (
	GenderFemale = player.GenderFemale
	GenderMale   = player.GenderMale

	SectConvertWeaponsNone           = player.SectConvertWeaponsNone
	SectConvertWeaponsEquipped       = player.SectConvertWeaponsEquipped
	SectConvertWeaponsEquippedAndBag = player.SectConvertWeaponsEquippedAndBag
	SectConvertWeaponsAll            = player.SectConvertWeaponsAll
)

func ParseSectConvertWeaponScope(raw string) (SectConvertWeaponScope, error) {
	return player.ParseSectConvertWeaponScope(raw)
}
