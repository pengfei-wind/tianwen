package app

import (
	"net"

	"tw_wind/config"
	"tw_wind/lib/player"
	"tw_wind/lib/storage"
	"tw_wind/lib/wuhun"
)

func init() {
	player.WuhunUpgradeRollFunc = func() int {
		if WuhunUpgradeRollFunc != nil {
			return WuhunUpgradeRollFunc()
		}
		return wuhun.RollChance()
	}
}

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

// WuhunUpgradeRollFunc 武魂强化随机钩子（测试用，转发至 lib/player）
var WuhunUpgradeRollFunc func() int

func rollWuhunChance() int {
	if WuhunUpgradeRollFunc != nil {
		return WuhunUpgradeRollFunc()
	}
	return player.RollWuhunChance()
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

func NewDefaultPet(charID int32, ms *MohunSystem) *Pet {
	return player.NewDefaultPet(charID, ms)
}

func PetBaseStats() CombatStats {
	return player.PetBaseStats()
}

func NextItemInstanceID() int64 {
	return player.NextItemInstanceID()
}

func CloneItem(src *Item, newInstanceID int64, count int32) *Item {
	return player.CloneItem(src, newInstanceID, count)
}

func NewEquipmentItemFromTemplate(templateID int32, qualityTier int8) (*Item, error) {
	return player.NewEquipmentItemFromTemplate(templateID, qualityTier)
}

func ExperienceRequiredForLevel(level int) int64 {
	return player.ExperienceRequiredForLevel(level)
}

func ClampVipLevel(v int8) int8 {
	return player.ClampVipLevel(v)
}

func FormatVipLabel(v int8) string {
	return player.FormatVipLabel(v)
}

func RaceName(race int8) string {
	return player.RaceName(race)
}

func SectName(sect int8) string {
	return player.SectName(sect)
}

func SectDescription(sect int) string {
	return player.SectDescription(sect)
}

func GetRaceCoefficients(race int8) RaceCoefficients {
	return player.GetRaceCoefficients(race)
}

func CalcStatRespecChangedPoints(oldSP StatPoints, str, def, vit, intel, agi int16) int16 {
	return player.CalcStatRespecChangedPoints(oldSP, str, def, vit, intel, agi)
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

func ResolveAppearanceForRace(raceCode, gender int8) (AppearanceDefinition, bool) {
	return player.ResolveAppearanceForRace(raceCode, gender)
}

func ResolveAvatarID(spriteID int32, gender int8) int32 {
	return player.ResolveAvatarID(spriteID, gender)
}

func ResolvePlayerAvatarID(spriteID int32, raceCode, gender int8) int16 {
	return player.ResolvePlayerAvatarID(spriteID, raceCode, gender)
}

func ResolveCharacterListSpriteID(spriteID int32) int32 {
	return player.ResolveCharacterListSpriteID(spriteID)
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

func resolvePlayerWeaponAppearance(p *Player) (weaponClass int8, imageID int32, effectID int32) {
	return player.ResolvePlayerWeaponAppearance(p)
}

func resolvePlayerArmorAppearance(p *Player) PlayerArmorAppearance {
	return player.ResolvePlayerArmorAppearance(p)
}

func resolvePlayerCharacterListAppearance(p *Player) CharacterListAppearance {
	return player.ResolvePlayerCharacterListAppearance(p)
}

func defaultCharacterListAppearance(spriteID int32, gender int8) CharacterListAppearance {
	return player.DefaultCharacterListAppearance(spriteID, gender)
}

func resolveBattleSpriteID(spriteID int32, weaponClass, sectCode int8) int32 {
	return player.ResolveBattleSpriteID(spriteID, weaponClass, sectCode)
}

func resolveWingVisualByItem(item *Item) (mainID, mirrorID, accentID int32) {
	return player.ResolveWingVisualByItem(item)
}

func resolvePlayerWingAppearance(p *Player) (equipped bool, mainID, mirrorID, accentID int32) {
	return player.ResolvePlayerWingAppearance(p)
}

func isVisualEquipSlot(slot EquipSlot) bool {
	return player.IsVisualEquipSlot(slot)
}

func GemCombatStatsFromTemplate(tpl *config.GemTemplate) CombatStats {
	return player.GemCombatStatsFromTemplate(tpl)
}

func ClassifyEquipSetCategory(slot EquipSlot) config.EquipSetCategory {
	return player.ClassifyEquipSetCategory(slot)
}

func EvaluateEquipmentSets(eq *Inventory) []config.EquipSetEntry {
	return player.EvaluateEquipmentSets(eq)
}

func ComputeEquipmentSetBonus(eq *Inventory) CombatStats {
	return player.ComputeEquipmentSetBonus(eq)
}

func FormatEquipmentSetStatusLines(entries []config.EquipSetEntry) []string {
	return player.FormatEquipmentSetStatusLines(entries)
}

func FormatActiveSetActivationNotice(p *Player) string {
	return player.FormatActiveSetActivationNotice(p)
}

func hasNewEquipSetActivated(before, after []config.EquipSetEntry) bool {
	return player.HasNewEquipSetActivated(before, after)
}

func EnsureWingInlaidFeatherIDs(wing *Item) {
	player.EnsureWingInlaidFeatherIDs(wing)
}

func ComputeFabaoItemCombatStats(item *Item) CombatStats {
	return player.ComputeFabaoItemCombatStats(item)
}

func ComputeFabaoBonusStats(p *Player) CombatStats {
	return player.ComputeFabaoBonusStats(p)
}

func FormatFabaoItemDetail(item *Item) (int32, string, bool) {
	return player.FormatFabaoItemDetail(item)
}

func FormatFabaoSummaryLine(item *Item) string {
	return player.FormatFabaoSummaryLine(item)
}

func applyFabaoSectModifiers(attacker *config.BattleStats, atkPlayer *Player, atkFabaoActive bool, defender *config.BattleStats, defPlayer *Player, defFabaoActive bool) {
	player.ApplyFabaoSectModifiers(attacker, atkPlayer, atkFabaoActive, defender, defPlayer, defFabaoActive)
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

func EquipSlotName(slot EquipSlot) string {
	return player.EquipSlotName(slot)
}

func formatItemFallbackForViewer(item *Item, viewerSect int8) string {
	return player.FormatItemFallbackForViewer(item, viewerSect)
}

func IsAutoSellEligibleEquipment(item *Item) bool {
	return player.IsAutoSellEligibleEquipment(item)
}

func ResolveItemBasePrice(item *Item) int32 {
	return player.ResolveItemBasePrice(item)
}

func CalculateItemSellPrice(item *Item, qty int32) int64 {
	return player.CalculateItemSellPrice(item, qty)
}

func ComputePlayerPowerBreakdown(p *Player) PlayerPowerBreakdown {
	return player.ComputePlayerPowerBreakdown(p)
}

func StrengthBadgeFromPower(grandTotal int) int8 {
	return player.StrengthBadgeFromPower(grandTotal)
}

func StrengthBadgeName(badge int8) string {
	return player.StrengthBadgeName(badge)
}

func collectPlayerEquipEffects(p *Player) BattleEquipEffects {
	return player.CollectPlayerEquipEffects(p)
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

func WuhunSlotEquipmentBonus(equip *Inventory, slot int, level int16) CombatStats {
	return player.WuhunSlotEquipmentBonus(equip, slot, level)
}

func ComputeWuhunEquipmentBonus(equip *Inventory, slotLevels []int16) CombatStats {
	return player.ComputeWuhunEquipmentBonus(equip, slotLevels)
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

func WuhunProtectFloor(curLevel int16) int16 {
	return player.WuhunProtectFloor(curLevel)
}

func WuhunRollFailureDrop(roll int) int16 {
	return player.WuhunRollFailureDrop(roll)
}

func ComputeMohunEquippedBonus(ms *MohunSystem) CombatStats {
	return player.ComputeMohunEquippedBonus(ms)
}

func ComputePetMohunEquippedBonus(ms *MohunSystem) CombatStats {
	return player.ComputePetMohunEquippedBonus(ms)
}

func DefaultLearnedSkillsForSect(sectCode int) []*LearnedSkill {
	return player.DefaultLearnedSkillsForSect(sectCode)
}

type (
	SectConvertWeaponScope = player.SectConvertWeaponScope
	ConvertedWeaponSummary = player.ConvertedWeaponSummary
	SectConvertResult      = player.SectConvertResult
)

const (
	SectConvertWeaponsNone           = player.SectConvertWeaponsNone
	SectConvertWeaponsEquipped       = player.SectConvertWeaponsEquipped
	SectConvertWeaponsEquippedAndBag = player.SectConvertWeaponsEquippedAndBag
	SectConvertWeaponsAll            = player.SectConvertWeaponsAll
)

func ParseSectConvertWeaponScope(raw string) (SectConvertWeaponScope, error) {
	return player.ParseSectConvertWeaponScope(raw)
}

const defaultSynthMaxStack = player.DefaultSynthMaxStack

func toWuhunStatVector(c CombatStats) wuhun.StatVector {
	return player.ToWuhunStatVector(c)
}

func defaultSpriteWeaponClass(spriteID int32) int8 {
	return player.DefaultSpriteWeaponClass(spriteID)
}

func resolveWeaponVisualByItem(item *Item, fallbackSect int8) (weaponClass int8, imageID int32, effectID int32) {
	return player.ResolveWeaponVisualByItem(item, fallbackSect)
}

func normalizeItemLegacyGems(item *Item) {
	player.NormalizeItemLegacyGems(item)
}

func formatItemDetailSnapshot(item *Item, viewerSect int8) (int32, string) {
	return player.FormatItemDetailSnapshot(item, viewerSect)
}

func resolveConsumableRestore(item *Item) (hpGain, mpGain int32) {
	return player.ResolveConsumableRestore(item)
}

func isEquipmentItem(item *Item) bool {
	return player.IsEquipmentItem(item)
}

func effectiveEquipQuality(item *Item) int8 {
	return player.EffectiveEquipQuality(item)
}

func clampStorageExpandCount(expandCount int8) int8 {
	return player.ClampStorageExpandCount(expandCount)
}

func normalizeStackTemplateID(templateID int32) int32 {
	return player.NormalizeStackTemplateID(templateID)
}
