package app

import (
	"tw_wind/lib/mohun"
	"tw_wind/lib/pet"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/wuhun"
)

var _ wuhun.SessionBridge = (*wuhunSessionAdapter)(nil)

type wuhunSessionAdapter struct {
	s *GameSession
}

func (a *wuhunSessionAdapter) SendPacket(pkt *protocol.Packet) error {
	return a.s.SendPacket(pkt)
}

func (a *wuhunSessionAdapter) SendNotice(msg string) {
	a.s.SendNotice(msg)
}

func (a *wuhunSessionAdapter) SendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string) {
	a.s.sendUIFormOpen(formID, fileName, uiBytes, popupMenus...)
}

func (a *wuhunSessionAdapter) SendUIFormClose(formID int32) {
	a.s.sendUIFormClose(formID)
}

func (a *wuhunSessionAdapter) SendUIText(widgetID int32, text string) {
	a.s.sendUIText(widgetID, text)
}

func (a *wuhunSessionAdapter) CloseMutuallyExclusivePanels() {
	a.s.closeMutuallyExclusivePanels()
}

func (a *wuhunSessionAdapter) ClearSilverFallbackConfirm() {
	a.s.clearSilverFallbackConfirm()
}

func (a *wuhunSessionAdapter) SyncWealth() {
	a.s.SyncWealth()
}

func (a *wuhunSessionAdapter) SyncVitals() {
	a.s.SyncVitals()
}

func (a *wuhunSessionAdapter) SavePlayer() error {
	return a.s.SavePlayer()
}

func (a *wuhunSessionAdapter) EnsureSlotStars() []int16 {
	return a.s.player.EnsureMartialSoul().SlotStars
}

func (a *wuhunSessionAdapter) SlotEquipInfo(slotIdx int) (string, wuhun.StatVector) {
	if a.s.player == nil || slotIdx < 0 || slotIdx >= WuhunSlotCount {
		return "", wuhun.StatVector{}
	}
	ms := a.s.player.EnsureMartialSoul()
	def := WuhunSlotDefs[slotIdx]
	equipped := a.s.player.Equipment.GetSlotItem(def.EquipSlot)
	if equipped == nil {
		return "", wuhun.StatVector{}
	}
	bonus := player.WuhunSlotEquipmentBonus(a.s.player.Equipment, slotIdx, ms.SlotStars[slotIdx])
	return equipped.Name, player.ToWuhunStatVector(bonus)
}

func (a *wuhunSessionAdapter) TotalEquipmentBonus(slotStars []int16) wuhun.StatVector {
	if a.s.player == nil {
		return wuhun.StatVector{}
	}
	return player.ToWuhunStatVector(player.ComputeWuhunEquipmentBonus(a.s.player.Equipment, slotStars))
}

func (a *wuhunSessionAdapter) GetReserveCoins() int64 {
	return a.s.player.GetReserveCoins()
}

func (a *wuhunSessionAdapter) GetSilver() int64 {
	return a.s.player.GetSilver()
}

func (a *wuhunSessionAdapter) RollChance() int {
	return wuhun.RollChance()
}

func (a *wuhunSessionAdapter) UpgradeSlotWithConfirm(slot int, successRoll, dropRoll int, allowSilverFallback bool) (wuhun.UpgradeResult, int64, int64, bool, error) {
	res, usedReserve, usedSilver, needConfirm, err := a.s.player.UpgradeWuhunSlotWithRollConfirm(slot, successRoll, dropRoll, allowSilverFallback)
	return wuhun.UpgradeResult{
		Slot:        wuhun.SlotDefs[slot],
		OldLevel:    res.OldLevel,
		NewLevel:    res.NewLevel,
		Dropped:     res.Dropped,
		CostSilver:  res.CostSilver,
		SuccessRate: res.SuccessRate,
		Succeeded:   res.Succeeded,
		Protected:   res.Protected,
	}, usedReserve, usedSilver, needConfirm, err
}

// OpenWuhunPanel 打开人物武魂界面（Form 365，菜单 365099）
func (s *GameSession) OpenWuhunPanel() bool {
	if s == nil || s.player == nil {
		return false
	}
	return wuhun.OpenPanel(&wuhunSessionAdapter{s: s}, &s.wuhunUI, true)
}

func (s *GameSession) handleWuhunUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	wuhun.HandleUIForm(&wuhunSessionAdapter{s: s}, &s.wuhunUI, pkt, subCmd, resourceID, extra)
}

// 魔魂系统常量、类型别名与测试兼容导出，具体实现位于 lib/mohun
const (
	MohunEquipSlotCount         = mohun.EquipSlotCount
	MohunBagCols                = mohun.BagCols
	MohunHuntBagRows            = mohun.HuntBagRows
	MohunHuntBagCapacity        = mohun.HuntBagCapacity
	MohunExPageSize             = mohun.ExPageSize
	MohunHuntBatchCount         = mohun.HuntBatchCount
	MohunHuntRollBase           = mohun.HuntRollBase
	MohunMaxExpandCount   int8  = mohun.MaxExpandCount
	MohunMaxLevel         int16 = mohun.MaxLevel
	MohunFragMaxStack     int32 = mohun.FragMaxStack
	MohunKindExpPill      int32 = mohun.KindExpPill
	MohunExpPillValue     int32 = mohun.ExpPillValue
	MohunImmortalLv1UpExp int32 = mohun.ImmortalLv1UpExp
	MohunImmortalBaseSell int32 = mohun.ImmortalBaseSell
	MohunExCostExquisite  int32 = mohun.ExCostExquisite
	MohunExCostImmortal   int32 = mohun.ExCostImmortal
	MohunExCostExpPill    int32 = mohun.ExCostExpPill
)

type MohunKindDef = mohun.KindDef
type MohunOrb = mohun.Orb
type MohunSystem = mohun.System
type MohunHuntBatchResult = mohun.HuntBatchResult
type MohunExchangeEntry = mohun.ExchangeEntry

var (
	MohunKinds              = mohun.Kinds
	MohunFragmentProtoID    = mohun.FragmentProtoID
	MohunExpPillProtoID     = mohun.ExpPillProtoID
	MohunHuntTierCosts      = mohun.HuntTierCosts
	MohunHuntPortraitIDs    = mohun.HuntPortraitIDs
	MohunExpandCrystalCosts = mohun.ExpandCrystalCosts
	MohunImmortalUpgradeExp = mohun.ImmortalUpgradeExp
)

func FindMohunKind(kindID int32) (MohunKindDef, bool) {
	return mohun.FindKind(kindID)
}

func MohunClientProtoID(quality int8, atlasXX, frameFF int) int32 {
	return mohun.ClientProtoID(quality, atlasXX, frameFF)
}

func MohunQualityMultiplier(quality int8) float64 {
	return mohun.QualityMultiplier(quality)
}

func MohunExpRequiredForQuality(quality int8, level int16) int32 {
	return mohun.ExpRequiredForQuality(quality, level)
}

func MohunExpRequired(level int16) int32 {
	return mohun.ExpRequired(level)
}

func MohunBaseSellExp(quality int8) int32 {
	return mohun.BaseSellExp(quality)
}

func MohunSellFragments(quality int8) int32 {
	return mohun.SellFragments(quality)
}

func NewMohunExpPill() *MohunOrb {
	return mohun.NewExpPill()
}

func NewMohunOrb(kindID int32, quality int8) *MohunOrb {
	return mohun.NewOrb(kindID, quality)
}

func MohunRollFragmentCount(roll int) int32 {
	return mohun.RollFragmentCount(roll)
}

func MohunExchangeCatalog() []MohunExchangeEntry {
	return mohun.ExchangeCatalog()
}

func MohunExchangeTotalPages() int {
	return mohun.ExchangeTotalPages()
}

func MohunExchangeTableFillText(entries []MohunExchangeEntry, startIdx int) string {
	return mohun.ExchangeTableFillText(entries, startIdx)
}

func FormatMohunStatDesc(orb *MohunOrb) string {
	return mohun.FormatStatDesc(orb)
}

func FormatMohunItemDetail(orb *MohunOrb) (int32, string) {
	return mohun.FormatItemDetail(orb)
}

func FormatMohunExchangeItemDetail(entry MohunExchangeEntry) (int32, string) {
	return mohun.FormatExchangeItemDetail(entry)
}

var _ mohun.SessionBridge = (*mohunSessionAdapter)(nil)

type mohunSessionAdapter struct {
	s *GameSession
}

func (a *mohunSessionAdapter) SendPacket(pkt *protocol.Packet) error {
	return a.s.SendPacket(pkt)
}

func (a *mohunSessionAdapter) SendNotice(msg string) {
	a.s.SendNotice(msg)
}

func (a *mohunSessionAdapter) SendFloatingNotice(msg string) {
	a.s.SendFloatingNotice(msg)
}

func (a *mohunSessionAdapter) SendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string) {
	a.s.sendUIFormOpen(formID, fileName, uiBytes, popupMenus...)
}

func (a *mohunSessionAdapter) SendUIFormClose(formID int32) {
	a.s.sendUIFormClose(formID)
}

func (a *mohunSessionAdapter) SendUIText(widgetID int32, text string) {
	a.s.sendUIText(widgetID, text)
}

func (a *mohunSessionAdapter) SendItemDetailPacket(protoID int32, desc string) {
	a.s.sendItemDetailPacket(protoID, desc)
}

func (a *mohunSessionAdapter) SendConfirmDialogPacket(dialogID int32, prompt string) {
	a.s.sendConfirmDialogPacket(dialogID, prompt)
}

func (a *mohunSessionAdapter) CloseMutuallyExclusivePanels() {
	a.s.closeMutuallyExclusivePanels()
}

func (a *mohunSessionAdapter) SyncWealth() {
	a.s.SyncWealth()
}

func (a *mohunSessionAdapter) SyncVitals() {
	a.s.SyncVitals()
}

func (a *mohunSessionAdapter) SyncActivePetVitals() {
	a.s.syncActivePetVitals()
}

func (a *mohunSessionAdapter) SendCharacterAttributesPanel() {
	a.s.sendCharacterAttributesPanel()
}

func (a *mohunSessionAdapter) SavePlayer() error {
	return a.s.SavePlayer()
}

func (a *mohunSessionAdapter) EnsureMohun() *MohunSystem {
	return a.s.player.EnsureMohun()
}

func (a *mohunSessionAdapter) GetTongBao() int32 {
	return a.s.player.GetTongBao()
}

func (a *mohunSessionAdapter) GetCrystals() int32 {
	return a.s.player.GetCrystals()
}

func (a *mohunSessionAdapter) ExpandBag() (int, int32, error) {
	return a.s.player.ExpandMohunBag()
}

func (a *mohunSessionAdapter) EquipOrb(tab int, instanceID int64) (*MohunOrb, int, error) {
	return a.s.player.EquipMohunOrb(tab, instanceID)
}

func (a *mohunSessionAdapter) UnequipSlot(tab int, slot int) (*MohunOrb, error) {
	return a.s.player.UnequipMohunSlot(tab, slot)
}

func (a *mohunSessionAdapter) UpgradeOrb(tab int, equipped bool, slotOrID int64) (*MohunOrb, int32, error) {
	return a.s.player.UpgradeMohun(tab, equipped, slotOrID)
}

func (a *mohunSessionAdapter) HuntTierWithPayment(tier int, roll int, fragRoll int, allowCrystal bool) (*MohunOrb, int32, int32, int32, error) {
	return a.s.player.HuntMohunTierWithPayment(tier, roll, fragRoll, allowCrystal)
}

func (a *mohunSessionAdapter) HuntTierBatchPayment(tier int, count int, allowCrystal bool) (*MohunHuntBatchResult, error) {
	return a.s.player.HuntMohunTierBatchPayment(tier, count, allowCrystal)
}

func (a *mohunSessionAdapter) SelfSpriteID() int32 {
	if a.s.player == nil {
		return 100411
	}
	return a.s.player.SpriteID
}

func (a *mohunSessionAdapter) SelfPetModelID() int32 {
	target := a.s.player
	if target == nil {
		return pet.DefaultModelID
	}
	target.RLock()
	defer target.RUnlock()
	for _, entry := range target.Pets {
		if entry != nil && entry.Active && entry.ModelID > 0 {
			return entry.ModelID
		}
	}
	for _, entry := range target.Pets {
		if entry != nil && entry.ModelID > 0 {
			return entry.ModelID
		}
	}
	return pet.DefaultModelID
}

func (a *mohunSessionAdapter) TargetMohunInfo(targetID int32, targetName string) (bool, *MohunSystem, int32, string, *protocol.Packet) {
	target := a.s.resolveInspectTargetPlayer(targetID, targetName)
	if target == nil {
		return false, nil, 0, "", nil
	}
	ms := target.EnsureMohun()
	var photoPkt *protocol.Packet
	if a.s.player == nil || target.CharID != a.s.player.CharID {
		photoPkt = newSeePlayerEquipPhotoPacket(target)
	}
	return true, ms, target.SpriteID, formatSeePlayerTalismanNoticeText(target), photoPkt
}

// OpenMohunPanel 打开魔魂主界面（Form 360）
func (s *GameSession) OpenMohunPanel() bool {
	return s.OpenMohunPanelOnTab(mohun.TabPlayerIdx)
}

// OpenMohunPanelOnTab 按指定页签打开魔魂界面（Form 360）
func (s *GameSession) OpenMohunPanelOnTab(tab int) bool {
	if s == nil || s.player == nil {
		return false
	}
	return mohun.OpenPanelOnTab(&mohunSessionAdapter{s: s}, &s.mohunUI, tab)
}

// OpenMohunHuntPage 打开猎魔界面（Form 360，菜单 361000）
func (s *GameSession) OpenMohunHuntPage() bool {
	if s == nil || s.player == nil {
		return false
	}
	return mohun.OpenHuntPage(&mohunSessionAdapter{s: s}, &s.mohunUI)
}

// OpenSeePlayerMohunPanel 以只读模式打开目标玩家的法宝魔魂界面
func (s *GameSession) OpenSeePlayerMohunPanel(target *Player) bool {
	if s == nil || s.player == nil || target == nil {
		return false
	}
	return mohun.OpenInspectView(&mohunSessionAdapter{s: s}, &s.mohunUI, &s.mohunInspectUI, target.CharID, target.Name, 0)
}

func (s *GameSession) handleMohunHuntCrystalConfirm() {
	if s == nil || s.player == nil {
		return
	}
	mohun.HandleHuntCrystalConfirm(&mohunSessionAdapter{s: s}, &s.mohunUI)
}

func (s *GameSession) handleMohunUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	mohun.HandleUIForm(&mohunSessionAdapter{s: s}, &s.mohunUI, &s.mohunInspectUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) clearMohunInspectState() {
	if s != nil {
		s.mohunInspectUI = mohun.InspectState{}
	}
}
