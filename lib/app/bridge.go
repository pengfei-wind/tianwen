package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"tw_wind/config"
	"tw_wind/lib/announce"
	"tw_wind/lib/battle"
	"tw_wind/lib/economy"
	"tw_wind/lib/fabao"
	"tw_wind/lib/fuben"
	"tw_wind/lib/fuben/tower"
	"tw_wind/lib/mail"
	tw_map "tw_wind/lib/map"
	"tw_wind/lib/mohun"
	"tw_wind/lib/npc"
	"tw_wind/lib/panel"
	"tw_wind/lib/pet"
	"tw_wind/lib/protocol"
	"tw_wind/lib/skill"
	"tw_wind/lib/social"
	"tw_wind/lib/storage"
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
	bonus := WuhunSlotEquipmentBonus(a.s.player.Equipment, slotIdx, ms.SlotStars[slotIdx])
	return equipped.Name, toWuhunStatVector(bonus)
}

func (a *wuhunSessionAdapter) TotalEquipmentBonus(slotStars []int16) wuhun.StatVector {
	if a.s.player == nil {
		return wuhun.StatVector{}
	}
	return toWuhunStatVector(ComputeWuhunEquipmentBonus(a.s.player.Equipment, slotStars))
}

func (a *wuhunSessionAdapter) GetReserveCoins() int64 {
	return a.s.player.GetReserveCoins()
}

func (a *wuhunSessionAdapter) GetSilver() int64 {
	return a.s.player.GetSilver()
}

func (a *wuhunSessionAdapter) RollChance() int {
	return rollWuhunChance()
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

// 邮件系统常量与桥梁实现，具体实现位于 lib/mail
const MailMaxInboxCount = mail.MaxInboxCount

func newMailBadgePacket(unreadCount int) *protocol.Packet {
	return mail.NewBadgePacket(unreadCount)
}

func (s *GameSession) notifyUnreadMailsOnLogin() {
	if s == nil || s.player == nil {
		return
	}
	mail.NotifyUnreadOnLogin(&mailSessionAdapter{s: s})
}

func (s *GameSession) OpenMailSendPanel(prefillTo, prefillTitle string) {
	if s == nil || s.player == nil {
		return
	}
	mail.OpenSendPanel(&mailSessionAdapter{s: s}, &s.mailSendUI, prefillTo, prefillTitle)
}

func (s *GameSession) OpenMailInboxPanel() {
	if s == nil || s.player == nil {
		return
	}
	mail.OpenInboxPanel(&mailSessionAdapter{s: s}, &s.mailInboxUI)
}

func (s *GameSession) OpenMailClaimAllPanel() {
	if s == nil || s.player == nil {
		return
	}
	mail.OpenClaimAllPanel(&mailSessionAdapter{s: s}, &s.mailClaimAllUI)
}

func (s *GameSession) ConfirmClaimAllMails() {
	if s == nil || s.player == nil {
		return
	}
	mail.ConfirmClaimAll(&mailSessionAdapter{s: s}, &s.mailClaimAllUI, &s.mailInboxUI)
}

func (s *GameSession) ClaimAllMails() {
	if s == nil || s.player == nil {
		return
	}
	mail.ClaimAll(&mailSessionAdapter{s: s}, &s.mailInboxUI, false)
}

func (s *GameSession) DeleteAllClaimedMails() {
	if s == nil || s.player == nil {
		return
	}
	mail.DeleteAllClaimed(&mailSessionAdapter{s: s}, &s.mailInboxUI)
}

func (s *GameSession) handleMailSendTextBatch(pkt *protocol.Packet) {
	mail.HandleSendTextBatch(&s.mailSendUI, pkt)
}

func (s *GameSession) handleMailQtyUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	mail.HandleQtyUIForm(&mailSessionAdapter{s: s}, &s.mailSendUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleMailSendUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	mail.HandleSendUIForm(&mailSessionAdapter{s: s}, &s.mailSendUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleMailInboxUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	mail.HandleInboxUIForm(&mailSessionAdapter{s: s}, &s.mailInboxUI, &s.mailSendUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleMailClaimAllUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	mail.HandleClaimAllUIForm(&mailSessionAdapter{s: s}, &s.mailClaimAllUI, &s.mailInboxUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleMailSendConfirmDialog() {
	if s == nil || s.player == nil {
		return
	}
	mail.HandleSendConfirmDialog(&mailSessionAdapter{s: s}, &s.mailSendUI)
}

var _ mail.SessionBridge = (*mailSessionAdapter)(nil)

type mailSessionAdapter struct {
	s *GameSession
}

func (a *mailSessionAdapter) SendPacket(pkt *protocol.Packet) error {
	return a.s.SendPacket(pkt)
}

func (a *mailSessionAdapter) SendFloatingNotice(msg string) {
	a.s.SendFloatingNotice(msg)
}

func (a *mailSessionAdapter) SendSystemNotice(msg string) {
	a.s.SendSystemNotice(msg)
}

func (a *mailSessionAdapter) SendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string) {
	a.s.sendUIFormOpen(formID, fileName, uiBytes, popupMenus...)
}

func (a *mailSessionAdapter) SendUIFormClose(formID int32) {
	a.s.sendUIFormClose(formID)
}

func (a *mailSessionAdapter) SendUIText(widgetID int32, text string) {
	a.s.sendUIText(widgetID, text)
}

func (a *mailSessionAdapter) SendConfirmDialogPacket(dialogID int32, prompt string) {
	a.s.sendConfirmDialogPacket(dialogID, prompt)
}

func (a *mailSessionAdapter) CloseMutuallyExclusivePanels() {
	a.s.closeMutuallyExclusivePanels()
}

func (a *mailSessionAdapter) ClearAllPendingNPCDialogs() {
	a.s.clearAllPendingNPCDialogs()
}

func (a *mailSessionAdapter) ClearRemovedBagSelectionRefs(removedID int64) {
	a.s.clearRemovedBagSelectionRefs(removedID)
}

func (a *mailSessionAdapter) SyncWealth() {
	a.s.SyncWealth()
}

func (a *mailSessionAdapter) SavePlayer() error {
	return a.s.SavePlayer()
}

func (a *mailSessionAdapter) Store() storage.Store {
	return GlobalStore
}

func (a *mailSessionAdapter) InBattleBlocked() bool {
	return a.s.InBattle()
}

func (a *mailSessionAdapter) CharID() int32 {
	if a.s.player == nil {
		return 0
	}
	return a.s.player.CharID
}

func (a *mailSessionAdapter) CharName() string {
	if a.s.player == nil {
		return ""
	}
	return a.s.player.Name
}

func (a *mailSessionAdapter) SilverCoins() int64 {
	if a.s.player == nil {
		return 0
	}
	a.s.player.RLock()
	defer a.s.player.RUnlock()
	return a.s.player.Wealth.SilverCoins
}

func (a *mailSessionAdapter) DeductSilver(amount int64) bool {
	if a.s.player == nil || amount <= 0 {
		return false
	}
	a.s.player.Lock()
	defer a.s.player.Unlock()
	if a.s.player.Wealth.SilverCoins < amount {
		return false
	}
	a.s.player.Wealth.SilverCoins -= amount
	return true
}

func (a *mailSessionAdapter) AddSilver(amount int64) {
	if a.s.player == nil || amount <= 0 {
		return
	}
	a.s.player.Lock()
	a.s.player.Wealth.SilverCoins += amount
	a.s.player.Unlock()
}

func (a *mailSessionAdapter) ResolveReceiver(name string) (int32, string, bool) {
	targetName := strings.TrimSpace(name)
	if targetName == "" {
		return 0, "", false
	}
	if online, ok := OnlinePlayers.FindPlayerByName(targetName); ok && online != nil {
		return online.CharID, online.Name, true
	}
	if GlobalStore != nil {
		if rec, err := GlobalStore.GetCharacterByName(targetName); err == nil && rec != nil {
			return rec.CharID, rec.Name, true
		}
	}
	return 0, "", false
}

func (a *mailSessionAdapter) NotifyOnlineReceiver(receiverID int32, unread int, senderName, title string) {
	if receiverID <= 0 || receiverID == a.CharID() {
		return
	}
	target, ok := OnlinePlayers.FindPlayerByCharID(receiverID)
	if !ok || target == nil {
		return
	}
	targetSess := findOnlineSessionForPlayer(target)
	if targetSess == nil || targetSess == a.s {
		return
	}
	_ = targetSess.SendPacket(mail.NewBadgePacket(unread))
	notify := fmt.Sprintf("您收到来自 %s 的新信件《%s》", senderName, title)
	targetSess.SendFloatingNotice(notify)
	targetSess.SendSystemNotice(notify)
}

func (a *mailSessionAdapter) CollectFriendEntries() []mail.FriendEntry {
	if a.s.player == nil {
		return nil
	}
	a.s.player.RLock()
	friendIDs := make([]int32, len(a.s.player.Social.Friends))
	copy(friendIDs, a.s.player.Social.Friends)
	a.s.player.RUnlock()

	entries := make([]mail.FriendEntry, 0, len(friendIDs))
	seen := make(map[int32]bool, len(friendIDs))
	for _, cid := range friendIDs {
		if cid <= 0 || seen[cid] {
			continue
		}
		seen[cid] = true
		intimacy := a.s.player.GetFriendIntimacy(cid)
		if online, ok := OnlinePlayers.FindPlayerByCharID(cid); ok && online != nil {
			online.RLock()
			name, lvl := online.Name, online.Level
			online.RUnlock()
			if name != "" {
				entries = append(entries, mail.FriendEntry{Name: name, Level: lvl, Intimacy: intimacy})
			}
			continue
		}
		if GlobalStore != nil {
			if rec, err := GlobalStore.GetCharacter(cid); err == nil && rec != nil && rec.Name != "" {
				entries = append(entries, mail.FriendEntry{Name: rec.Name, Level: rec.Level, Intimacy: intimacy})
			}
		}
	}
	return entries
}

func (a *mailSessionAdapter) FindAttachCandidate(instanceID int64, bagKind int8) (mail.AttachCandidate, bool) {
	if a.s.player == nil || instanceID <= 0 {
		return mail.AttachCandidate{}, false
	}
	var it *Item
	var ok bool
	if bagKind == mail.AttachMaterial {
		it, _, ok = a.s.player.FindMaterialBagItem(instanceID)
	} else {
		it, _, ok = a.s.player.FindBagItem(instanceID)
	}
	if !ok || it == nil {
		return mail.AttachCandidate{}, false
	}
	var cProto int32
	if bagKind == mail.AttachMaterial {
		cProto = it.TemplateID
	} else {
		cProto = resolveItemClientProtoID(it)
	}
	return mail.AttachCandidate{
		InstanceID: it.InstanceID,
		Name:       it.Name,
		Count:      it.Count,
		IsBind:     it.IsBind,
		ProtoID:    cProto,
	}, true
}

func (a *mailSessionAdapter) InspectAttachCandidate(instanceID int64, bagKind int8) {
	if a.s.player == nil || instanceID <= 0 {
		return
	}
	var it *Item
	var ok bool
	if bagKind == mail.AttachMaterial {
		it, _, ok = a.s.player.FindMaterialBagItem(instanceID)
	} else {
		it, _, ok = a.s.player.FindBagItem(instanceID)
	}
	if ok && it != nil {
		a.s.sendForgeItemDetail(it)
	}
}

func (a *mailSessionAdapter) InspectAttachmentJSON(raw []byte) {
	if len(raw) == 0 {
		a.s.SendFloatingNotice("该信件没有物品附件")
		return
	}
	var item Item
	if err := json.Unmarshal(raw, &item); err != nil {
		a.s.SendFloatingNotice("附件数据解析失败")
		return
	}
	item.InstanceID = 0
	a.s.sendForgeItemDetail(&item)
}

func (a *mailSessionAdapter) PrepareSendAttachment(bagKind int8, itemID int64, count int32) (mail.PreparedAttachment, error) {
	if a.s.player == nil {
		return mail.PreparedAttachment{}, fmt.Errorf("角色状态异常")
	}
	var (
		detached  *Item
		remaining *Item
		origSlot  int16
		err       error
	)
	if bagKind == mail.AttachMaterial {
		detached, remaining, origSlot, err = a.s.player.RemoveMaterialBagItemCount(itemID, count)
	} else {
		detached, remaining, origSlot, err = a.s.player.RemoveBagItemCount(itemID, count)
	}
	if err != nil {
		return mail.PreparedAttachment{}, err
	}

	rollback := func() {
		if detached == nil {
			return
		}
		if remaining != nil {
			inv := a.s.player.Bag
			if bagKind == mail.AttachMaterial {
				inv = a.s.player.MaterialBag
			}
			if inv != nil {
				inv.Lock()
				remaining.Count += detached.Count
				inv.Unlock()
			}
			return
		}
		if bagKind == mail.AttachMaterial {
			a.s.rollbackGiftMaterialItem(detached, origSlot, itemID)
			return
		}
		a.s.rollbackGiftItem(detached, origSlot, itemID)
	}

	attachData, err := json.Marshal(detached)
	if err != nil {
		rollback()
		return mail.PreparedAttachment{}, fmt.Errorf("附件序列化失败，发送已取消")
	}

	attachCount := detached.Count
	if attachCount <= 0 {
		attachCount = 1
	}

	var syncPkts []*protocol.Packet
	var removedIDs []int64
	if remaining != nil {
		gridSlot := origSlot - 1
		if bagKind == mail.AttachMaterial {
			gridSlot = MaterialBagGridSlotOffset + origSlot - 1
			if gridSlot < MaterialBagGridSlotOffset {
				gridSlot = MaterialBagGridSlotOffset
			}
		} else if gridSlot < 0 {
			gridSlot = 0
		}
		if pkt := a.s.buildItemSyncPacket(1, remaining, 0, gridSlot, -1, nil); pkt != nil {
			syncPkts = append(syncPkts, pkt)
		}
	} else {
		removedIDs = append(removedIDs, itemID)
		syncPkts = append(syncPkts, protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(itemID)))
	}

	return mail.PreparedAttachment{
		AttachType:   bagKind,
		AttachName:   detached.Name,
		AttachCount:  attachCount,
		AttachData:   attachData,
		SyncPackets:  syncPkts,
		RemovedIDs:   removedIDs,
		RollbackFunc: rollback,
	}, nil
}

func canFitMailRegularBagItem(p *Player, item *Item) bool {
	if p == nil || p.Bag == nil || item == nil {
		return false
	}
	p.Bag.RLock()
	defer p.Bag.RUnlock()

	capacity := p.Bag.Capacity
	if capacity <= 0 {
		capacity = DefaultBagCapacity
	}
	isStackable := item.Type != ItemTypeEquip && item.Slot == EquipSlotNone && !config.IsCraftedFeatherTemplateID(item.TemplateID) && item.MaxStack != 1
	addCount := item.Count
	if addCount <= 0 {
		addCount = 1
	}
	targetNorm := config.NormalizeItemTemplateID(item.TemplateID)

	for slot := int16(1); slot <= capacity; slot++ {
		existing := p.Bag.Slots[slot]
		if existing == nil {
			return true
		}
		if !isStackable {
			continue
		}
		if existing.Type != item.Type || existing.Slot != EquipSlotNone || existing.IsBind != item.IsBind {
			continue
		}
		if config.NormalizeItemTemplateID(existing.TemplateID) != targetNorm {
			continue
		}
		maxStack := existing.MaxStack
		if maxStack <= 0 {
			maxStack = 99
		}
		if existing.Count+addCount <= maxStack {
			return true
		}
	}
	return false
}

func (a *mailSessionAdapter) ClaimSingleMailAttachment(store storage.Store, m *storage.MailRecord) (mail.ClaimResult, error) {
	var res mail.ClaimResult
	if a.s.player == nil || store == nil || m == nil {
		return res, fmt.Errorf("邮件服务暂不可用")
	}
	if m.IsClaimed {
		return res, storage.ErrMailAlreadyClaimed
	}

	hasItem := m.AttachmentType != mail.AttachNone && len(m.AttachmentData) > 0
	var attachItem Item
	if hasItem {
		if err := json.Unmarshal(m.AttachmentData, &attachItem); err != nil {
			return res, fmt.Errorf("附件数据损坏，无法领取")
		}
		canFit := false
		if m.AttachmentType == mail.AttachMaterial {
			cnt := attachItem.Count
			if cnt <= 0 {
				cnt = 1
			}
			canFit = a.s.player.CanFitSynthOutput(attachItem.TemplateID, true, cnt, attachItem.IsBind)
		} else {
			canFit = canFitMailRegularBagItem(a.s.player, &attachItem)
		}
		if !canFit {
			if m.AttachmentType == mail.AttachMaterial {
				return res, fmt.Errorf("材料背包已满，请先清理空位")
			}
			return res, fmt.Errorf("随身背包已满，请先清理空位")
		}
	}

	claimed, err := store.ClaimMailAttachment(m.MailID, a.s.player.CharID)
	if err != nil {
		return res, err
	}

	if claimed.SilverCoins > 0 {
		a.AddSilver(claimed.SilverCoins)
		res.SilverAdded = claimed.SilverCoins
	}

	if hasItem {
		if claimed.AttachmentType == mail.AttachMaterial {
			cnt := attachItem.Count
			if cnt <= 0 {
				cnt = 1
			}
			synced, addErr := a.s.player.AddMaterialStack(attachItem.TemplateID, attachItem.Name, cnt, attachItem.IsBind)
			if addErr != nil {
				if claimed.SilverCoins > 0 {
					a.DeductSilver(claimed.SilverCoins)
				}
				_ = store.UnclaimMailAttachment(claimed.MailID, a.s.player.CharID)
				return mail.ClaimResult{}, fmt.Errorf("材料背包已满，请先清理空位")
			}
			for _, entry := range synced {
				if entry.Item != nil {
					if p := a.s.buildItemSyncPacket(1, entry.Item, 0, entry.GridSlot, -1, nil); p != nil {
						res.ItemSyncPkts = append(res.ItemSyncPkts, p)
					}
				}
			}
			res.ItemLabel = formatGiftItemLabel(&attachItem)
		} else {
			attachItem.InstanceID = NextItemInstanceID()
			var syncedItem *Item
			dstSlot, addErr := a.s.player.AddBagItem(&attachItem)
			if addErr == nil {
				syncedItem = &attachItem
			} else {
				mergedSlot, mergedItem, mergedOK := a.s.player.TryMergeStackToExistingBagSlot(&attachItem)
				if !mergedOK {
					if claimed.SilverCoins > 0 {
						a.DeductSilver(claimed.SilverCoins)
					}
					_ = store.UnclaimMailAttachment(claimed.MailID, a.s.player.CharID)
					return mail.ClaimResult{}, fmt.Errorf("随身背包已满，请先清理空位")
				}
				dstSlot = mergedSlot
				syncedItem = mergedItem
			}
			if p := a.s.buildItemSyncPacket(1, syncedItem, 0, dstSlot-1, -1, nil); p != nil {
				res.ItemSyncPkts = append(res.ItemSyncPkts, p)
			}
			res.ItemLabel = formatGiftItemLabel(&attachItem)
		}
	}

	return res, nil
}

// 法宝主界面与法宝大师工作台桥梁实现，具体实现位于 lib/fabao
var _ npc.FabaoMasterMenuBridge = (*GameSession)(nil)
var _ fabao.SessionBridge = (*fabaoSessionAdapter)(nil)

// BroadcastFabaoAppearance 向当前玩家与同场景玩家同步法宝地图环绕外观
func (s *GameSession) BroadcastFabaoAppearance() {
	if s == nil || s.player == nil {
		return
	}
	item, slot := s.player.DisplayedFabao()
	var pkt *protocol.Packet
	if item != nil && slot >= 0 {
		pkt = fabao.FloatingPacket(s.player.CharID, true, item.FabaoProtoID(), item.FabaoFloatingSpriteID())
	} else {
		pkt = fabao.FloatingPacket(s.player.CharID, false, 0, 0)
	}
	_ = s.SendPacket(pkt)
	for _, other := range GlobalSceneHub.ListOtherSessions(s.player.MapID, s.player.CharID) {
		if other != nil {
			_ = other.SendPacket(pkt)
		}
	}
}

// OpenFabaoPanel 打开人物法宝主界面（Form 223）
func (s *GameSession) OpenFabaoPanel() bool {
	if s == nil || s.player == nil {
		return false
	}
	return fabao.OpenPanel(&fabaoSessionAdapter{s: s}, &s.fabaoUI)
}

// OpenFabaoMasterMenu 打开法宝大师 Form 6 功能选择菜单
func (s *GameSession) OpenFabaoMasterMenu(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.OpenMasterMenu(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, npcID)
}

// OpenFabaoAppendPanel 打开法宝追加界面（Form 197）
func (s *GameSession) OpenFabaoAppendPanel(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.OpenMasterForm(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, fabao.AppendFormID, npcID)
}

// OpenFabaoReforgePanel 打开法宝洗炼界面（Form 198）
func (s *GameSession) OpenFabaoReforgePanel(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.OpenMasterForm(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, fabao.ReforgeFormID, npcID)
}

// OpenFabaoUpgradePanel 打开法宝升级界面（Form 199，集成升级、升品与开孔）
func (s *GameSession) OpenFabaoUpgradePanel(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.OpenMasterForm(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, fabao.UpgradeFormID, npcID)
}

func (s *GameSession) handleFabaoMasterDialog(idxTask int8) {
	if s == nil || s.player == nil {
		return
	}
	fabao.HandleMasterDialog(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, idxTask)
}

func (s *GameSession) handleFabaoUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.HandleUIForm(&fabaoSessionAdapter{s: s}, &s.fabaoUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleFabaoAppendUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.HandleAppendUIForm(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleFabaoReforgeUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.HandleReforgeUIForm(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, pkt, subCmd, resourceID, extra)
}

func (s *GameSession) handleFabaoUpgradeUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	fabao.HandleUpgradeUIForm(&fabaoSessionAdapter{s: s}, &s.fabaoMasterUI, pkt, subCmd, resourceID, extra)
}

type fabaoSessionAdapter struct {
	s *GameSession
}

func (a *fabaoSessionAdapter) toItemView(it *Item, isEquipped bool) *fabao.ItemView {
	if it == nil {
		return nil
	}
	it.SyncMetaFromTemplate()
	var effects []fabao.EffectEntry
	if len(it.FabaoEffects) > 0 {
		effects = make([]fabao.EffectEntry, len(it.FabaoEffects))
		copy(effects, it.FabaoEffects)
	}
	var skillName string
	if sk, ok := fabao.GetSkillSpec(it.FabaoSkillID); ok {
		skillName = sk.Name
	}
	return &fabao.ItemView{
		InstanceID:     it.InstanceID,
		ProtoID:        it.FabaoProtoID(),
		Name:           it.Name,
		Quality:        it.Quality,
		RequiredLevel:  it.RequiredLevel,
		SocketCount:    it.SocketCount,
		InlaidGemCount: len(it.InlaidGems),
		AppendLevel:    it.FabaoAppendLevel,
		SkillName:      skillName,
		Effects:        effects,
		IsEquipped:     isEquipped,
	}
}

func (a *fabaoSessionAdapter) SendPacket(pkt *protocol.Packet) error {
	return a.s.SendPacket(pkt)
}

func (a *fabaoSessionAdapter) SendNotice(msg string) {
	a.s.SendNotice(msg)
}

func (a *fabaoSessionAdapter) SendFloatingNotice(msg string) {
	a.s.SendFloatingNotice(msg)
}

func (a *fabaoSessionAdapter) SendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string) {
	a.s.sendUIFormOpen(formID, fileName, uiBytes, popupMenus...)
}

func (a *fabaoSessionAdapter) SendUIFormClose(formID int32) {
	a.s.sendUIFormClose(formID)
}

func (a *fabaoSessionAdapter) SendUIText(widgetID int32, text string) {
	a.s.sendUIText(widgetID, text)
}

func (a *fabaoSessionAdapter) SendTaskDialogPacket(npcID int32, idxTask int8, status int8, text string) {
	a.s.sendTaskDialogPacket(int16(npcID), idxTask, status, text)
}

func (a *fabaoSessionAdapter) SendItemDetailPacket(protoID int32, desc string) {
	a.s.sendItemDetailPacket(protoID, desc)
}

func (a *fabaoSessionAdapter) SendFireEssenceTemplateDetail(tpl *config.MaterialTemplate) {
	a.s.sendFireEssenceTemplateDetail(tpl)
}

func (a *fabaoSessionAdapter) CloseMutuallyExclusivePanels() {
	a.s.closeMutuallyExclusivePanels()
}

func (a *fabaoSessionAdapter) ClearAllPendingNPCDialogs() {
	a.s.clearAllPendingNPCDialogs()
}

func (a *fabaoSessionAdapter) ClearSilverFallbackConfirm() {
	a.s.clearSilverFallbackConfirm()
}

func (a *fabaoSessionAdapter) ArmSilverFallbackConfirm(actionKey string) {
	a.s.ArmSilverFallbackConfirm(actionKey)
}

func (a *fabaoSessionAdapter) ConsumeSilverFallbackConfirm(actionKey string) bool {
	return a.s.ConsumeSilverFallbackConfirm(actionKey)
}

func (a *fabaoSessionAdapter) SyncWealth() {
	a.s.SyncWealth()
}

func (a *fabaoSessionAdapter) SyncVitals() {
	a.s.SyncVitals()
}

func (a *fabaoSessionAdapter) SyncSceneRealmBadge() {
	a.s.syncSceneRealmBadge()
}

func (a *fabaoSessionAdapter) SendCharacterSkillList() {
	a.s.sendCharacterSkillList()
}

func (a *fabaoSessionAdapter) SavePlayer() error {
	return a.s.SavePlayer()
}

func (a *fabaoSessionAdapter) InBattleLocked() bool {
	return a.s.InBattle()
}

func (a *fabaoSessionAdapter) BroadcastFabaoAppearance() {
	a.s.BroadcastFabaoAppearance()
}

func (a *fabaoSessionAdapter) GetReserveCoins() int64 {
	return a.s.player.GetReserveCoins()
}

func (a *fabaoSessionAdapter) GetSilver() int64 {
	return a.s.player.GetSilver()
}

func (a *fabaoSessionAdapter) GetCultivation() int32 {
	a.s.player.RLock()
	val := a.s.player.Wealth.Cultivation
	a.s.player.RUnlock()
	return val
}

func (a *fabaoSessionAdapter) GetAura() int32 {
	if a.s.player == nil {
		return 0
	}
	return a.s.player.Wealth.Aura
}

func (a *fabaoSessionAdapter) ForgeBagRowCount() int {
	return forgeBagRowCount(a.s.player)
}

func (a *fabaoSessionAdapter) RenderEquipAppendBagCells() string {
	return a.s.renderEquipAppendBagCells()
}

func (a *fabaoSessionAdapter) CountFireEssenceByTier(tier int8) int32 {
	return a.s.player.CountFireEssenceByTier(tier)
}

func (a *fabaoSessionAdapter) CountBagTemplate(templateID int32) int32 {
	return a.s.player.CountBagTemplate(templateID)
}

func (a *fabaoSessionAdapter) EquippedFabaos() (slots [fabao.EquipSlotCount]*fabao.ItemView, displaySlot int8) {
	fb := a.s.player.EnsureFabao()
	for i := 0; i < fabao.EquipSlotCount; i++ {
		slots[i] = a.toItemView(fb.Slots[i], true)
	}
	return slots, fb.DisplaySlot
}

func (a *fabaoSessionAdapter) BagFabaos() []*fabao.ItemView {
	items := a.s.player.ListBagFabaoItems()
	out := make([]*fabao.ItemView, 0, len(items))
	for _, it := range items {
		if it != nil {
			out = append(out, a.toItemView(it, false))
		}
	}
	return out
}

func (a *fabaoSessionAdapter) FindFabaoView(instanceID int64) (*fabao.ItemView, bool) {
	it, eqSlot, _, found := a.s.player.FindFabaoItemByInstanceID(instanceID)
	if !found || it == nil {
		return nil, false
	}
	return a.toItemView(it, eqSlot >= 0), true
}

func (a *fabaoSessionAdapter) InspectItemByID(instanceID int64) {
	if a.s.player == nil || instanceID == 0 {
		return
	}
	if it, _, _, ok := a.s.player.FindFabaoItemByInstanceID(instanceID); ok && it != nil {
		a.s.sendForgeItemDetail(it)
		return
	}
	if it, _, ok := a.s.player.FindBagItem(instanceID); ok && it != nil {
		a.s.sendForgeItemDetail(it)
		return
	}
	protoID, desc := resolveItemDetail(a.s.player, int32(instanceID))
	a.s.sendItemDetailPacket(protoID, desc)
}

func (a *fabaoSessionAdapter) EquipToSlot(instanceID int64, slotIdx int) (string, *protocol.Packet, bool, error) {
	equipped, swapped, bagGrid, err := a.s.player.EquipFabaoToSlot(instanceID, slotIdx)
	if err != nil {
		return "", nil, false, err
	}
	var syncPkt *protocol.Packet
	if swapped != nil {
		syncPkt = a.s.buildItemSyncPacket(1, swapped, 0, bagGrid, -1, nil)
	} else {
		syncPkt = protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(equipped.InstanceID))
	}
	displayChanged := int(a.s.player.EnsureFabao().DisplaySlot) == slotIdx
	return equipped.Name, syncPkt, displayChanged, nil
}

func (a *fabaoSessionAdapter) UnequipSlot(slotIdx int) (string, *protocol.Packet, bool, error) {
	unequipped, bagGrid, hidDisplay, err := a.s.player.UnequipFabaoSlot(slotIdx)
	if err != nil {
		return "", nil, false, err
	}
	syncPkt := a.s.buildItemSyncPacket(1, unequipped, 0, bagGrid, -1, nil)
	return unequipped.Name, syncPkt, hidDisplay, nil
}

func (a *fabaoSessionAdapter) SetDisplaySlot(slotIdx int) (string, error) {
	item, _, err := a.s.player.SetFabaoDisplaySlot(slotIdx)
	if err != nil {
		return "", err
	}
	if item == nil {
		return "", nil
	}
	return item.Name, nil
}

func (a *fabaoSessionAdapter) HandleMasterBagClick(pkt *protocol.Packet, extra int32) (int64, string, bool) {
	grid := a.s.buildForgeBagGridCells()
	selected, actionCode := resolveBagGridClick(pkt, extra, grid, a.s.player.FindBagItem)
	if selected == nil {
		return 0, "该格子为空", false
	}
	if actionCode == 2 {
		a.s.sendForgeItemDetail(selected)
		return 0, "", true
	}
	if selected.IsFabao() {
		return selected.InstanceID, "", false
	}
	return 0, "只能放入法宝", false
}

func (a *fabaoSessionAdapter) DrillSocket(instanceID int64) (string, int8, bool, error) {
	it, newSockets, isEquipped, err := a.s.player.DrillFabaoSocket(instanceID)
	if err != nil {
		return "", 0, isEquipped, err
	}
	return it.Name, newSockets, isEquipped, nil
}

func (a *fabaoSessionAdapter) AppendFabao(instanceID int64, allowSilver bool) (string, int16, int16, int16, bool, bool, []*protocol.Packet, bool, bool, error) {
	res, needConfirm, err := a.s.player.AppendFabao(instanceID, allowSilver)
	if err != nil {
		return "", 0, 0, 0, false, false, nil, false, needConfirm, err
	}
	var pkts []*protocol.Packet
	for _, rmID := range res.RemovedMatIDs {
		pkts = append(pkts, protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(rmID)))
	}
	for _, upd := range res.UpdatedMats {
		if upd.Item != nil {
			if p := a.s.buildItemSyncPacket(1, upd.Item, 0, upd.GridSlot, -1, nil); p != nil {
				pkts = append(pkts, p)
			}
		}
	}
	return res.Item.Name, res.OldLevel, res.NewLevel, res.Dropped, res.Succeeded, res.Protected, pkts, res.IsEquipped, false, nil
}

func (a *fabaoSessionAdapter) ReforgeEffects(instanceID int64, allowSilver bool) (string, string, []fabao.EffectEntry, bool, bool, error) {
	it, newEffs, isEquipped, needConfirm, err := a.s.player.ReforgeFabaoEffects(instanceID, allowSilver)
	if err != nil {
		return "", "", nil, isEquipped, needConfirm, err
	}
	var skillName string
	if sk, ok := fabao.GetSkillSpec(it.FabaoSkillID); ok {
		skillName = sk.Name
	}
	return it.Name, skillName, newEffs, isEquipped, false, nil
}

func (a *fabaoSessionAdapter) CraftFabao(fabaoTemplateID int32) (string, int8, int16, []*protocol.Packet, error) {
	res, err := a.s.player.CraftFabao(fabaoTemplateID)
	if err != nil {
		return "", 0, 0, nil, err
	}
	var pkts []*protocol.Packet
	for _, rmID := range res.RemovedMatIDs {
		pkts = append(pkts, protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(rmID)))
	}
	for _, upd := range res.UpdatedMats {
		if upd.Item != nil {
			if p := a.s.buildItemSyncPacket(1, upd.Item, 0, upd.GridSlot, -1, nil); p != nil {
				pkts = append(pkts, p)
			}
		}
	}
	if res.Item != nil {
		if p := a.s.buildItemSyncPacket(1, res.Item, 0, res.BagGridSlot, -1, nil); p != nil {
			pkts = append(pkts, p)
		}
	}
	return res.Item.Name, res.Item.Quality, res.Item.RequiredLevel, pkts, nil
}

func (a *fabaoSessionAdapter) ChangeFabaoTemplate(instanceID int64, targetTemplateID int32) (string, string, []*protocol.Packet, bool, bool, error) {
	res, err := a.s.player.ChangeFabaoTemplate(instanceID, targetTemplateID)
	if err != nil {
		return "", "", nil, false, false, err
	}
	var pkts []*protocol.Packet
	for _, rmID := range res.RemovedMatIDs {
		pkts = append(pkts, protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(rmID)))
	}
	for _, upd := range res.UpdatedMats {
		if upd.Item != nil {
			if p := a.s.buildItemSyncPacket(1, upd.Item, 0, upd.GridSlot, -1, nil); p != nil {
				pkts = append(pkts, p)
			}
		}
	}
	if res.Item != nil && !res.IsEquipped && res.BagGridSlot >= 0 {
		if p := a.s.buildItemSyncPacket(1, res.Item, 0, res.BagGridSlot, -1, nil); p != nil {
			pkts = append(pkts, p)
		}
	}
	displayChanged := res.IsEquipped && int(a.s.player.EnsureFabao().DisplaySlot) == res.EquipSlot
	return res.OldName, res.NewName, pkts, res.IsEquipped, displayChanged, nil
}

func (a *fabaoSessionAdapter) UpgradeFabaoLevel(instanceID int64) (string, int, int, int16, int16, []*protocol.Packet, bool, error) {
	res, err := a.s.player.UpgradeFabaoLevel(instanceID)
	if err != nil {
		return "", 0, 0, 0, 0, nil, false, err
	}
	var pkts []*protocol.Packet
	for _, rmID := range res.RemovedMatIDs {
		pkts = append(pkts, protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(rmID)))
	}
	for _, upd := range res.UpdatedMats {
		if upd.Item != nil {
			if p := a.s.buildItemSyncPacket(1, upd.Item, 0, upd.GridSlot, -1, nil); p != nil {
				pkts = append(pkts, p)
			}
		}
	}
	if res.Item != nil && !res.IsEquipped && res.BagGridSlot >= 0 {
		if p := a.s.buildItemSyncPacket(1, res.Item, 0, res.BagGridSlot, -1, nil); p != nil {
			pkts = append(pkts, p)
		}
	}
	return res.Item.Name, res.OldTier, res.NewTier, res.OldLevel, res.NewLevel, pkts, res.IsEquipped, nil
}

func (a *fabaoSessionAdapter) UpgradeFabaoQuality(instanceID int64) (string, int8, int8, []*protocol.Packet, bool, error) {
	res, err := a.s.player.UpgradeFabaoQuality(instanceID)
	if err != nil {
		return "", 0, 0, nil, false, err
	}
	var pkts []*protocol.Packet
	for _, rmID := range res.RemovedMatIDs {
		pkts = append(pkts, protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(rmID)))
	}
	for _, upd := range res.UpdatedMats {
		if upd.Item != nil {
			if p := a.s.buildItemSyncPacket(1, upd.Item, 0, upd.GridSlot, -1, nil); p != nil {
				pkts = append(pkts, p)
			}
		}
	}
	if res.Item != nil && !res.IsEquipped && res.BagGridSlot >= 0 {
		if p := a.s.buildItemSyncPacket(1, res.Item, 0, res.BagGridSlot, -1, nil); p != nil {
			pkts = append(pkts, p)
		}
	}
	return res.Item.Name, res.OldQuality, res.NewQuality, pkts, res.IsEquipped, nil
}

func (a *fabaoSessionAdapter) ExchangePolishForSand(sandTier int8) (string, int32, []*protocol.Packet, error) {
	res, err := a.s.player.ExchangePolishForSand(sandTier)
	if err != nil {
		return "", 0, nil, err
	}
	var pkts []*protocol.Packet
	for _, rmID := range res.RemovedMatIDs {
		pkts = append(pkts, protocol.NewPacket(protocol.OpInventoryAction).AddShort(3).AddInt(int32(rmID)))
	}
	for _, upd := range res.UpdatedMats {
		if upd.Item != nil {
			if p := a.s.buildItemSyncPacket(1, upd.Item, 0, upd.GridSlot, -1, nil); p != nil {
				pkts = append(pkts, p)
			}
		}
	}
	return res.SandName, res.PolishConsumed, pkts, nil
}

// 技能面板与快捷栏桥梁实现，具体实现位于 lib/skill
const ShortcutSlotCount = skill.ShortcutSlotCount

type ShortcutSlot = skill.ShortcutSlot

func DefaultWorldShortcuts() []ShortcutSlot {
	return skill.DefaultWorldShortcuts()
}

func DefaultBattleShortcuts() []ShortcutSlot {
	return skill.DefaultBattleShortcuts()
}


func (s *GameSession) sendWorldShortcuts() {
	if s == nil || s.player == nil {
		return
	}
	_ = s.SendPacket(skill.BuildShortcutListPacket(1, s.player.EnsureWorldShortcuts()))
}

func (s *GameSession) sendBattleShortcuts() {
	if s == nil || s.player == nil {
		return
	}
	_ = s.SendPacket(skill.BuildShortcutListPacket(6, s.player.EnsureBattleShortcuts()))
}

func (s *GameSession) handleShortcutPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stage != StageInWorld || s.player == nil {
		return
	}
	skill.HandleShortcutPacket(&skillSessionAdapter{s: s}, pkt)
}

func (s *GameSession) ensureCharacterSkills() bool {
	if s.player == nil {
		return false
	}
	p := s.player
	if p.Skills.Skills == nil {
		p.Skills.Skills = make(map[int32]*LearnedSkill)
	}
	sect := int(p.SectCode)
	if sect < 1 || sect > 8 {
		sect = int(SectShushan)
	}
	defaults := DefaultLearnedSkillsForSect(sect)
	changed := false
	for _, sk := range defaults {
		if _, exists := p.Skills.Skills[sk.SkillID]; !exists {
			foundByName := false
			for _, existing := range p.Skills.Skills {
				if existing != nil && existing.Name == sk.Name {
					foundByName = true
					break
				}
			}
			if !foundByName {
				p.Skills.Skills[sk.SkillID] = sk
				changed = true
			}
		}
	}
	if changed {
		p.RecalculateStats()
		if s.stage == StageInWorld {
			s.SyncVitals()
		}
		_ = s.SavePlayer()
	}
	return changed
}

func (s *GameSession) sendPetSkillList() {
	if s == nil || s.player == nil {
		return
	}
	skill.SendPetSkillList(&skillSessionAdapter{s: s})
}

func (s *GameSession) sendCharacterSkillList() {
	if s == nil || s.player == nil {
		return
	}
	skill.SendCharacterSkillList(&skillSessionAdapter{s: s})
}

func (s *GameSession) openSkillPage() {
	if s == nil || s.player == nil {
		return
	}
	skill.OpenPanel(&skillSessionAdapter{s: s}, &s.skillUI)
}

func (s *GameSession) closeSkillPage() {
	if s == nil || s.player == nil {
		return
	}
	skill.ClosePanel(&skillSessionAdapter{s: s}, &s.skillUI)
}

func (s *GameSession) closeSkillDetail() {
	if s == nil || s.player == nil {
		return
	}
	skill.CloseDetail(&skillSessionAdapter{s: s}, &s.skillUI)
}

func (s *GameSession) handleSkillPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stage != StageInWorld || s.player == nil {
		return
	}
	skill.HandlePacket(&skillSessionAdapter{s: s}, &s.skillUI, pkt)
}

func (s *GameSession) handleSkillPanelAction(pkt *protocol.Packet, resourceID, extra int32) {
	if s == nil || s.player == nil {
		return
	}
	skill.HandlePanelAction(&skillSessionAdapter{s: s}, &s.skillUI, pkt, resourceID, extra)
}

var (
	_ skill.ShortcutBridge = (*skillSessionAdapter)(nil)
	_ skill.SessionBridge  = (*skillSessionAdapter)(nil)
)

type skillSessionAdapter struct {
	s *GameSession
}

func (a *skillSessionAdapter) SendPacket(pkt *protocol.Packet) error {
	return a.s.SendPacket(pkt)
}

func (a *skillSessionAdapter) SendSystemNotice(msg string) {
	a.s.SendSystemNotice(msg)
}

func (a *skillSessionAdapter) SendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string) {
	a.s.sendUIFormOpen(formID, fileName, uiBytes, popupMenus...)
}

func (a *skillSessionAdapter) SendUIFormClose(formID int32) {
	a.s.sendUIFormClose(formID)
}

func (a *skillSessionAdapter) SendOpenNativeForm(formID int32, mode int16, subCmd int16) {
	a.s.sendOpenNativeFormPacket(formID, mode, subCmd)
}

func (a *skillSessionAdapter) CloseMutuallyExclusivePanels() {
	a.s.closeMutuallyExclusivePanels()
}

func (a *skillSessionAdapter) SavePlayer() error {
	return a.s.SavePlayer()
}

func (a *skillSessionAdapter) SectCode() int {
	if a.s.player == nil {
		return 0
	}
	return int(a.s.player.SectCode)
}

func (a *skillSessionAdapter) NormalizedSectCode() int {
	sect := a.SectCode()
	if sect < 1 || sect > 8 {
		return int(SectShushan)
	}
	return sect
}

func (a *skillSessionAdapter) LookupSkillByClientID(clientID int32) (string, bool) {
	if a.s.player == nil || a.s.player.Skills.Skills == nil {
		return "", false
	}
	if sk, ok := a.s.player.Skills.Skills[clientID]; ok && sk != nil {
		return sk.Name, true
	}
	return "", false
}

func (a *skillSessionAdapter) LookupLearnedSkill(clientID int32, name string) (int16, bool) {
	if a.s.player == nil || a.s.player.Skills.Skills == nil {
		return 0, false
	}
	if sk, ok := a.s.player.Skills.Skills[clientID]; ok && sk != nil {
		return sk.Level, sk.AutoCast
	}
	for _, sk := range a.s.player.Skills.Skills {
		if sk != nil && sk.Name == name {
			return sk.Level, sk.AutoCast
		}
	}
	return 0, false
}

func (a *skillSessionAdapter) LookupDisplaySkill(name, shownName string) (int16, bool) {
	if a.s.player == nil || a.s.player.Skills.Skills == nil {
		return 0, false
	}
	for _, sk := range a.s.player.Skills.Skills {
		if sk != nil && (sk.Name == name || sk.Name == shownName) {
			return sk.Level, sk.AutoCast
		}
	}
	return 0, false
}

func (a *skillSessionAdapter) LookupBattleSkill(clientID int32, name string) (int16, bool) {
	return a.LookupLearnedSkill(clientID, name)
}

func (a *skillSessionAdapter) FindBagItemByProtoPrefix(prefix uint32) (string, int32, bool) {
	p := a.s.player
	if p == nil || p.Bag == nil {
		return "", 0, false
	}
	p.Bag.RLock()
	defer p.Bag.RUnlock()
	for _, it := range p.Bag.Slots {
		if it == nil || it.Count <= 0 {
			continue
		}
		if uint32(it.TemplateID)/10000 == prefix {
			return it.Name, it.TemplateID, true
		}
	}
	return "", 0, false
}

func (a *skillSessionAdapter) WorldShortcuts() []ShortcutSlot {
	return a.s.player.EnsureWorldShortcuts()
}

func (a *skillSessionAdapter) BattleShortcuts() []ShortcutSlot {
	return a.s.player.EnsureBattleShortcuts()
}

func (a *skillSessionAdapter) HasActivePet() bool {
	return a.s.player != nil && a.s.player.ActivePet() != nil
}

func (a *skillSessionAdapter) ActivePetModelID() int32 {
	if a.s.player == nil {
		return 0
	}
	if ap := a.s.player.ActivePet(); ap != nil {
		return ap.ModelID
	}
	return 0
}

func (a *skillSessionAdapter) EnsureCharacterSkills() bool {
	return a.s.ensureCharacterSkills()
}

func (a *skillSessionAdapter) CollectFabaoSkills() []skill.FabaoSkillEntry {
	specs := a.s.player.CollectEquippedFabaoSkills()
	out := make([]skill.FabaoSkillEntry, 0, len(specs))
	for _, sp := range specs {
		out = append(out, skill.FabaoSkillEntry{
			SkillID:     sp.SkillID,
			Name:        sp.Name,
			Description: sp.Description,
			IconID:      sp.IconID,
			CostMP:      sp.CostMP,
		})
	}
	return out
}

func (a *skillSessionAdapter) ResolveActiveToggleSkillName() string {
	return a.s.resolveToggleSkillNameLocked()
}

func (a *skillSessionAdapter) UpdateToggleAutoCast(activeName string) {
	if a.s.player != nil && a.s.player.Skills.Skills != nil {
		for _, sk := range a.s.player.Skills.Skills {
			if sk != nil && skill.IsToggleable(sk.Name) {
				sk.AutoCast = (sk.Name == activeName)
			}
		}
	}
}

func (a *skillSessionAdapter) SetSkillAutoCast(clientID int32, enabled bool) (bool, bool, string) {
	if a.s.player == nil || a.s.player.Skills.Skills == nil {
		return false, false, ""
	}
	var target *LearnedSkill
	if sk, ok := a.s.player.Skills.Skills[clientID]; ok {
		target = sk
	} else if logic := config.GetSkillLogicByID(clientID); logic != nil {
		for _, sk := range a.s.player.Skills.Skills {
			if sk != nil && sk.Name == logic.Name {
				target = sk
				break
			}
		}
	}
	if target == nil {
		return false, false, ""
	}
	if skill.IsToggleable(target.Name) {
		return true, true, target.Name
	}
	if enabled {
		for _, sk := range a.s.player.Skills.Skills {
			if sk != nil && !skill.IsToggleable(sk.Name) {
				sk.AutoCast = false
			}
		}
	}
	target.AutoCast = enabled
	return true, false, target.Name
}

func (a *skillSessionAdapter) UpgradeLearnedSkill(skillName string, addLevel, maxLevel int16, toMax bool) (int16, bool) {
	var target *LearnedSkill
	for _, sk := range a.s.player.Skills.Skills {
		if sk.Name == skillName {
			target = sk
			break
		}
	}
	if target == nil {
		target = &LearnedSkill{
			SkillID:   int32(110000 + len(a.s.player.Skills.Skills) + 1),
			Name:      skillName,
			Level:     1,
			CostType:  0,
			CostValue: 15,
		}
		a.s.player.Skills.Skills[target.SkillID] = target
	}
	if target.Level >= maxLevel {
		return target.Level, true
	}
	if toMax {
		target.Level = maxLevel
	} else {
		target.Level += addLevel
		if target.Level > maxLevel {
			target.Level = maxLevel
		}
	}
	if a.s.player != nil {
		a.s.player.RecalculateStats()
		a.s.SyncVitals()
		a.s.syncSceneRealmBadge()
	}
	return target.Level, false
}

func (a *skillSessionAdapter) SyncBattleAutoSkill(clientID int32, enabled bool) {
	if a.s.InBattle() {
		battleEnv.OnBattleAutoSkillUpdated(a.s, clientID, enabled)
	}
}

func (a *skillSessionAdapter) SyncBattleToggleSkill(activeName string) {
	battleEnv.OnActiveToggleSkillChanged(a.s, activeName)
}

// 公告与登录公告桥梁实现，底层实现位于 lib/announce
const (
	AnnouncementTriggerDaily    = announce.TriggerDaily
	AnnouncementTriggerOnce     = announce.TriggerOnce
	AnnouncementTriggerInterval = announce.TriggerInterval
	AnnouncementTriggerLogin    = announce.TriggerLogin
	SettingKeyLoginAnnouncement = announce.SettingKeyLoginAnnouncement
)

type (
	LoginAnnouncementConfig = announce.LoginConfig
	BulletinParagraph       = announce.BulletinParagraph
)

func NormalizeAnnouncementMode(mode string) (string, bool) {
	return announce.NormalizeMode(mode)
}

func ValidateAnnouncementTask(rec *storage.AnnouncementTaskRecord) error {
	return announce.ValidateTask(rec)
}

func TickAnnouncementTasks(store storage.Store, now time.Time) int {
	return announce.TickTasks(store, now, func(msg, mode string) { OnlinePlayers.BroadcastNotice(msg, mode) })
}

func StartAnnouncementScheduler(ctx context.Context, store storage.Store) func() {
	return announce.StartScheduler(ctx, store, func(msg, mode string) { OnlinePlayers.BroadcastNotice(msg, mode) })
}

func SetLoginAnnouncement(cfg LoginAnnouncementConfig) {
	announce.SetLoginConfig(cfg)
}

func ResetLoginAnnouncementCache() {
	announce.ResetLoginConfigCache()
}

func LoadLoginAnnouncement(store storage.Store) (LoginAnnouncementConfig, error) {
	return announce.LoadLoginConfig(store)
}

func SaveLoginAnnouncement(store storage.Store, cfg LoginAnnouncementConfig) (LoginAnnouncementConfig, error) {
	return announce.SaveLoginConfig(store, cfg)
}

func GetActiveLoginAnnouncement() LoginAnnouncementConfig {
	return announce.GetActiveLoginConfig(GlobalStore)
}

func DefaultLoginBulletinParagraphs() []BulletinParagraph {
	return announce.DefaultLoginBulletinParagraphs()
}

func (s *GameSession) sendLoginBulletinPopup() {
	if s == nil || s.isClosed() {
		return
	}
	for _, pkt := range announce.BuildBulletinPackets(announce.DefaultLoginBulletinParagraphs()) {
		_ = s.SendPacket(pkt)
	}
}

func (s *GameSession) sendActiveSetActivationNotice() {
	if s == nil || s.player == nil || s.isClosed() {
		return
	}
	notice := FormatActiveSetActivationNotice(s.player)
	if notice == "" {
		return
	}
	s.SendFloatingNotice(notice)
}

func (s *GameSession) handleActivityPollPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	if s.stage == StageInWorld && s.player != nil && !s.loginBulletinSent {
		s.loginBulletinSent = true
	}
	s.mu.Unlock()
}

func (s *GameSession) handleBulletinBoardPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	ready := s.stage == StageInWorld && s.player != nil
	s.mu.Unlock()
	if !ready || pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	subCmd, ok := pkt.GetInteger(0)
	if ok && subCmd == 6 {
		s.sendLoginBulletinPopup()
		return
	}
	log.Printf("[bulletin] 未处理 1533 请求: elems=%v", pkt.Elements)
}

func (s *GameSession) deliverLoginAutoAnnouncement() {
	announce.DeliverLoginNotices(GlobalStore, s.SendConfiguredNotice)
}

// 宠物系统桥梁实现，底层实现位于 lib/pet
var _ pet.SessionBridge = (*GameSession)(nil)

func (s *GameSession) IsInBattleLocked() bool {
	return s.InBattle()
}

func (s *GameSession) ListPetInfos() []pet.Info {
	if s.player == nil {
		return nil
	}
	s.player.RecalculatePetStats()

	s.player.RLock()
	ownerCharID := s.player.CharID
	out := make([]pet.Info, 0, len(s.player.Pets))
	for _, entry := range s.player.Pets {
		if entry != nil {
			out = append(out, entry.ToInfo(ownerCharID))
		}
	}
	s.player.RUnlock()
	return out
}

func (s *GameSession) ActivePetInfo() (pet.Info, bool) {
	if s.player == nil {
		return pet.Info{}, false
	}
	entry := s.player.ActivePet()
	if entry == nil {
		return pet.Info{}, false
	}
	s.player.RLock()
	info := entry.ToInfo(s.player.CharID)
	s.player.RUnlock()
	return info, true
}

func (s *GameSession) FindPetAttrSummary(petID int32) (pet.AttrSummary, bool) {
	if s.player == nil {
		return pet.AttrSummary{}, false
	}
	s.player.RecalculatePetStats()

	s.player.RLock()
	defer s.player.RUnlock()
	var target *Pet
	for _, entry := range s.player.Pets {
		if entry != nil && (entry.ID == petID || (petID <= 0 && entry.Active)) {
			target = entry
			break
		}
	}
	if target == nil && len(s.player.Pets) > 0 {
		target = s.player.Pets[0]
	}
	if target == nil {
		return pet.AttrSummary{}, false
	}
	return target.ToAttrSummary(s.player.CharID), true
}

func (s *GameSession) SetActivePetByID(petID int32, active bool) (pet.Info, bool) {
	return s.SetActivePetWithPositionByID(petID, active, false)
}

func (s *GameSession) SetActivePetWithPositionByID(petID int32, active bool, backRow bool) (pet.Info, bool) {
	if s.player == nil {
		return pet.Info{}, false
	}
	target, changed := s.player.SetActivePetWithPosition(petID, active, backRow)
	if !changed || target == nil {
		return pet.Info{}, false
	}
	s.player.RLock()
	info := target.ToInfo(s.player.CharID)
	s.player.RUnlock()
	return info, true
}

func (s *GameSession) SetPetFollowingByID(petID int32, following bool) (pet.Info, bool) {
	if s.player == nil {
		return pet.Info{}, false
	}
	s.player.Lock()
	defer s.player.Unlock()
	for _, entry := range s.player.Pets {
		if entry != nil && entry.ID == petID {
			entry.Following = following && entry.Active
			entry.FollowHidden = !following
			return entry.ToInfo(s.player.CharID), true
		}
	}
	return pet.Info{}, false
}

func (s *GameSession) SyncPetSkills() {
	s.sendPetSkillList()
}

func (s *GameSession) RenamePetByID(petID int32, newName string) (pet.Info, bool) {
	if s.player == nil {
		return pet.Info{}, false
	}
	trimmed := strings.TrimSpace(newName)
	if trimmed == "" {
		return pet.Info{}, false
	}
	s.player.Lock()
	defer s.player.Unlock()
	for _, entry := range s.player.Pets {
		if entry != nil && entry.ID == petID {
			entry.Name = trimmed
			return entry.ToInfo(s.player.CharID), true
		}
	}
	return pet.Info{}, false
}

func (s *GameSession) sendPlayerPets() {
	if s == nil || s.player == nil {
		return
	}
	pet.SendAll(s)
}

func (s *GameSession) syncActivePetVitals() {
	if s == nil || s.player == nil {
		return
	}
	pet.SendActiveVitals(s)
}

func (s *GameSession) handlePetDataPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stage != StageInWorld || s.player == nil || pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	pet.HandleDataPacket(s, pkt)
}

func (s *GameSession) handlePetControlPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stage != StageInWorld || s.player == nil || pkt == nil || len(pkt.Elements) == 0 {
		return
	}
	pet.HandleControlPacket(s, pkt)
}

// 云游真人潜能兑换桥梁实现，底层对接 npc.YunyouPotentialBridge
var _ npc.YunyouPotentialBridge = (*GameSession)(nil)

const (
	yunyouDialogNone     int8 = 0
	yunyouDialogExchange int8 = 1
)

type yunyouPotentialPanelState struct {
	pendingDialog int8
	npcID         int32
}

func (st *yunyouPotentialPanelState) reset() {
	if st == nil {
		return
	}
	st.pendingDialog = yunyouDialogNone
	st.npcID = 0
}

// OpenYunyouPotentialMenu 打开云游真人潜能兑换弹窗
func (s *GameSession) OpenYunyouPotentialMenu(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	s.synthUI.PendingDialog = economy.SynthDialogNone
	s.synthUI.PendingBatchConsumableID = 0
	s.warehouseUI.Reset()
	s.panelUI.ClearPendingDialogs(false)
	s.fabaoMasterUI.ClearPendingDialog()
	s.clearSilverFallbackConfirm()

	s.yunyouUI.pendingDialog = yunyouDialogExchange
	if npcID > 0 {
		s.yunyouUI.npcID = npcID
	} else {
		s.yunyouUI.npcID = npc.YunyouNPCID
	}

	if s.player.PotentialPoints >= MaxPotentialPointsForLevel(s.player.Level) {
		s.sendTaskDialogPacket(0, 0, 1, "云游真人：此境潜能已满。")
		s.sendTaskDialogPacket(0, 1, 2, "再见。")
		s.sendTaskDialogPacket(0, 0, 100, "")
		return
	}

	s.sendTaskDialogPacket(0, 0, 1, "云游真人：请输入要兑换的潜能点数：")
	s.sendTaskDialogPacket(4, 0, 3, "")
	s.sendTaskDialogPacket(0, 1, 2, "兑换潜能")
	s.sendTaskDialogPacket(0, 2, 2, "全部兑换")
	s.sendTaskDialogPacket(0, 3, 2, "再见。")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) handleYunyouPotentialDialog(idxTask int8, rawInput string) {
	if s == nil || s.player == nil {
		return
	}
	if s.yunyouUI.pendingDialog != yunyouDialogExchange {
		s.yunyouUI.reset()
		return
	}

	if s.player.PotentialPoints >= MaxPotentialPointsForLevel(s.player.Level) {
		s.yunyouUI.reset()
		return
	}

	switch idxTask {
	case 1:
		trimmed := strings.TrimSpace(rawInput)
		qty := int16(1)
		if trimmed != "" {
			n, err := strconv.Atoi(trimmed)
			if err != nil || n <= 0 {
				s.yunyouUI.reset()
				s.SendFloatingNotice("请输入大于 0 的数量")
				return
			}
			if n > 32767 {
				n = 32767
			}
			qty = int16(n)
		}
		s.executeYunyouPotentialExchange(qty)
	case 2:
		maxCan, _ := s.player.MaxAffordablePotentialExchange()
		if maxCan <= 0 {
			s.yunyouUI.reset()
			nextCost := PotentialPointExpCost(s.player.PotentialPoints + 1)
			msg := fmt.Sprintf("经验不足，需要 %d 经验", nextCost)
			s.SendFloatingNotice(msg)
			s.SendSystemNotice(msg)
			return
		}
		s.executeYunyouPotentialExchange(maxCan)
	default:
		s.yunyouUI.reset()
	}
}

func (s *GameSession) executeYunyouPotentialExchange(count int16) {
	s.yunyouUI.reset()
	if s.InBattle() {
		s.SendFloatingNotice("战斗中无法兑换潜能")
		return
	}

	exchanged, expSpent, err := s.player.ExchangeExpForPotential(count)
	if err != nil {
		s.SendFloatingNotice(err.Error())
		s.SendSystemNotice(err.Error())
		return
	}

	_ = s.SavePlayer()
	s.sendCharacterAttributesPanel()
	s.SyncVitals()

	msg := fmt.Sprintf("兑换成功，获得 %d 点潜能，消耗 %d 经验。", exchanged, expSpent)
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)
}

// 玲珑妖塔副本桥梁实现，具体领域与对话逻辑位于 lib/fuben/tower
const (
	TowerMinTeamMembers = tower.MinTeamMembers
	TowerEarthGodNPCID  = tower.EarthGodNPCID
	TowerBossIDBase     = tower.BossIDBase
	TowerMobIDBase      = tower.MobIDBase
	TowerMinionName     = tower.MinionName
	TowerEarthGodName   = tower.EarthGodName
)

type (
	TowerMonsterKind   = tower.MonsterKind
	TowerFloorStats    = tower.FloorStats
	TowerEntity        = tower.Entity
	TowerFloorInstance = tower.FloorInstance
	towerBattleHook    = fuben.BattleHook
)

const (
	TowerMonsterEarthGod    = tower.MonsterEarthGod
	TowerMonsterAttackBoss  = tower.MonsterAttackBoss
	TowerMonsterDefenseBoss = tower.MonsterDefenseBoss
	TowerMonsterMinion      = tower.MonsterMinion
)

func SetTowerRandIntnForTest(fn func(int) int) func() {
	return tower.SetRandIntnForTest(fn)
}

func SetTowerWanderIntervalForTest(d time.Duration) func() {
	return tower.SetWanderIntervalForTest(d)
}

func CalcTowerFloorStats(floor int32, avgLevel ...int16) TowerFloorStats {
	return tower.CalcFloorStats(floor, avgLevel...)
}

func toBattleEnemies(specs []fuben.EnemySpec) []BattleEnemyCombatant {
	enemies := make([]BattleEnemyCombatant, len(specs))
	for i, sp := range specs {
		var skillNames []string
		if len(sp.SkillNames) > 0 {
			skillNames = make([]string, len(sp.SkillNames))
			copy(skillNames, sp.SkillNames)
		}
		enemies[i] = BattleEnemyCombatant{
			ID:              sp.ID,
			NPCID:           sp.NPCID,
			Position:        sp.Position,
			Name:            sp.Name,
			Title:           sp.Title,
			Level:           sp.Level,
			Sect:            sp.Sect,
			ModelID:         sp.ModelID,
			HP:              sp.HP,
			MaxHP:           sp.MaxHP,
			MP:              sp.MP,
			MaxMP:           sp.MaxMP,
			PhysAtk:         sp.PhysAtk,
			MagAtk:          sp.MagAtk,
			PhysDef:         sp.PhysDef,
			MagDef:          sp.MagDef,
			Speed:           sp.Speed,
			SkillName:       sp.SkillName,
			SkillNames:      skillNames,
			SkillCastChance: sp.SkillCastChance,
		}
	}
	return enemies
}

func BuildTowerMinionEnemies(floor int32, npcID int32, avgLevel ...int16) []BattleEnemyCombatant {
	return toBattleEnemies(tower.BuildMinionSpecs(floor, npcID, trialEnemyUnitID, avgLevel...))
}

func BuildTowerBossEnemies(floor int32, entity *TowerEntity, avgLevel ...int16) []BattleEnemyCombatant {
	return toBattleEnemies(tower.BuildBossSpecs(floor, entity, trialEnemyUnitID, avgLevel...))
}

func calcPartyAverageLevel(leader *GameSession, followers []*GameSession) int16 {
	var total, count int64
	addSession := func(sess *GameSession) {
		if sess == nil || sess.isClosed() {
			return
		}
		sess.mu.Lock()
		if sess.player != nil {
			lv := int64(sess.player.Level)
			if lv < 1 {
				lv = 1
			} else if lv > 120 {
				lv = 120
			}
			total += lv
			count++
		}
		sess.mu.Unlock()
	}
	addSession(leader)
	for _, fs := range followers {
		addSession(fs)
	}
	if count == 0 {
		return tower.DefaultAvgLevel
	}
	avg := total / count
	if avg < 1 {
		return 1
	}
	if avg > 120 {
		return 120
	}
	return int16(avg)
}

// TowerHub 负责将 lib/fuben/tower 的妖塔实例状态与在线会话、场景广播及战斗系统对接
type TowerHub struct {
	mgr *tower.Manager
}

// GlobalTowerHub 全局妖塔副本调度器
var GlobalTowerHub = NewTowerHub()

func NewTowerHub() *TowerHub {
	return &TowerHub{mgr: tower.NewManager()}
}

func (h *TowerHub) Reset() {
	if h == nil || h.mgr == nil {
		return
	}
	for _, mapID := range h.mgr.Reset() {
		GlobalMaps.Unregister(mapID)
	}
	fuben.ResetInstanceMapIDForTest()
}

func (h *TowerHub) GetInstance(mapID int32) (*TowerFloorInstance, bool) {
	if h == nil || h.mgr == nil {
		return nil, false
	}
	return h.mgr.GetInstance(mapID)
}

func (h *TowerHub) GetInstanceFloor(mapID int32) (int32, bool) {
	if h == nil || h.mgr == nil {
		return 0, false
	}
	return h.mgr.GetInstanceFloor(mapID)
}

func (h *TowerHub) TeamActiveMapID(teamID int32) int32 {
	if h == nil || h.mgr == nil {
		return 0
	}
	return h.mgr.TeamActiveMapID(teamID)
}

func (h *TowerHub) RemainingCounts(mapID int32) (mobs int, bosses int, floor int32, ok bool) {
	if h == nil || h.mgr == nil {
		return 0, 0, 0, false
	}
	return h.mgr.RemainingCounts(mapID)
}

func (h *TowerHub) GetEntitySnapshot(mapID, entityID int32) (TowerEntity, int32, bool) {
	if h == nil || h.mgr == nil {
		return TowerEntity{}, 0, false
	}
	return h.mgr.GetEntitySnapshot(mapID, entityID)
}

func (h *TowerHub) CreateFloorInstance(teamID, leaderID, floor int32, avgLevel ...int16) *TowerFloorInstance {
	inst := h.mgr.CreateFloorInstance(teamID, leaderID, floor, nil, avgLevel...)
	GlobalMaps.Register(inst.Scene)
	h.mgr.StartWander(inst.MapID, func(mapID int32) bool {
		return h.StepWanderOnce(mapID)
	})
	return inst
}

func (h *TowerHub) DestroyInstance(mapID int32) {
	if h == nil || h.mgr == nil {
		return
	}
	if h.mgr.DestroyInstance(mapID) {
		GlobalMaps.Unregister(mapID)
	}
}

func (h *TowerHub) StepWanderOnce(mapID int32) bool {
	_, aggroLeaderID, aggroMobID, active := h.mgr.StepWander(mapID, func(leaderID int32) (bool, int16, int16) {
		leaderSnap, hasLeader := GlobalSceneHub.GetSnapshot(leaderID)
		if !hasLeader || leaderSnap.MapID != mapID || leaderSnap.InBattle || leaderSnap.Spectating {
			return false, 0, 0
		}
		return true, leaderSnap.X, leaderSnap.Y
	})
	if !active {
		return false
	}

	if aggroLeaderID > 0 && aggroMobID > 0 {
		if leaderSess, exists := GlobalSceneHub.GetSession(aggroLeaderID); exists && leaderSess != nil && !leaderSess.isClosed() {
			h.TriggerEntityBattle(leaderSess, mapID, aggroMobID)
		}
	}
	return true
}

func (h *TowerHub) TriggerEntityBattle(leader *GameSession, mapID, entityID int32) bool {
	if leader == nil || !fuben.IsFubenMapID(mapID) {
		return false
	}

	leader.mu.Lock()
	if leader.closed.Load() || leader.stage != StageInWorld || leader.player == nil ||
		leader.InBattle() || leader.IsSpectatingLocked() {
		leader.mu.Unlock()
		return false
	}
	charID := leader.player.CharID
	leader.mu.Unlock()

	if GlobalTeamHub.IsFollowingMember(charID) {
		leader.SendNotice("组队状态下只有队长才能打怪。")
		return false
	}

	entCopy, floor, ok := h.mgr.TryLockEntityForBattle(mapID, entityID)
	if !ok {
		return false
	}

	avgLevel := h.mgr.GetInstanceAvgLevel(mapID)
	var enemies []BattleEnemyCombatant
	if entCopy.Kind == TowerMonsterMinion {
		enemies = BuildTowerMinionEnemies(floor, entCopy.ID, avgLevel)
	} else {
		enemies = BuildTowerBossEnemies(floor, &entCopy, avgLevel)
	}
	npcDef := tower.BuildNPCDef(floor, &entCopy, avgLevel)
	hook := &towerBattleHook{
		FubenID:  tower.FubenID,
		MapID:    mapID,
		Floor:    floor,
		EntityID: entCopy.ID,
		Kind:     int8(entCopy.Kind),
	}

	if !leader.startBattleWithEnemiesAndHook(npcDef, enemies, hook) {
		h.ReleaseEntityBattleLock(mapID, entityID)
		return false
	}
	return true
}

func (h *TowerHub) ReleaseEntityBattleLock(mapID, entityID int32) {
	if h == nil || h.mgr == nil {
		return
	}
	h.mgr.ReleaseEntityBattleLock(mapID, entityID)
}

func (h *TowerHub) ResolveEntityBattleOutcomeForTest(mapID, entityID int32, outcome int8, leader *GameSession) {
	var kind int8
	var floor int32
	if ent, fl, ok := h.GetEntitySnapshot(mapID, entityID); ok {
		kind = int8(ent.Kind)
		floor = fl
	}
	h.HandleBattleFinished(&towerBattleHook{
		FubenID:  tower.FubenID,
		MapID:    mapID,
		Floor:    floor,
		EntityID: entityID,
		Kind:     kind,
	}, outcome, leader)
}

func (h *TowerHub) HandleBattleFinished(hook *towerBattleHook, outcome int8, leaderSess *GameSession) {
	if h == nil || h.mgr == nil || hook == nil || !fuben.IsFubenMapID(hook.MapID) {
		return
	}
	res := h.mgr.FinishBattleState(hook.MapID, hook.EntityID, outcome == BattleOutcomeVictory)
	if !res.Valid {
		return
	}

	if outcome == BattleOutcomeVictory {
		sessions := GlobalSceneHub.ListOtherSessions(hook.MapID, 0)
		leavePkt := newPlayerLeavePacket(hook.EntityID)
		for _, sess := range sessions {
			if sess == nil || sess.isClosed() {
				continue
			}
			_ = sess.SendPacket(leavePkt)
			if res.ClearedAll {
				sess.SendNotice(fmt.Sprintf("已击败本层全部妖魔（最后击败：%s），可前往北端传送阵进入下一层！", res.DefeatedName))
			} else {
				sess.SendSysMsg(fmt.Sprintf("击败【%s】！本层剩余巡逻随从 %d 队、镇层妖王 %d 位。", res.DefeatedName, res.RemainingMobs, res.RemainingBosses))
			}
		}
		return
	}

	if outcome == BattleOutcomeDefeat || (outcome == BattleOutcomeFled && TowerMonsterKind(hook.Kind) == TowerMonsterMinion) {
		h.repositionPartyToEntrance(hook.MapID, leaderSess)
	}
}

func (s *GameSession) sendTowerWanderingMobs() {
	// 巡逻随从已统一走 OpNPCData (2030) 原生巡逻 NPC 通道，由 sendMapNPCs 下发
}

func (s *GameSession) sendTowerWanderingMobByID(mapID, entityID int32) bool {
	return false
}

func (h *TowerHub) repositionPartyToEntrance(mapID int32, leader *GameSession) {
	sessions := GlobalSceneHub.ListOtherSessions(mapID, 0)
	if len(sessions) == 0 && leader != nil {
		sessions = []*GameSession{leader}
	}
	for _, sess := range sessions {
		if sess == nil || sess.isClosed() {
			continue
		}
		sess.mu.Lock()
		if !sess.closed.Load() && sess.player != nil && sess.player.MapID == mapID {
			sess.player.X = tw_map.TowerSpawnX
			sess.player.Y = tw_map.TowerSpawnY
			charID := sess.player.CharID
			sess.sendMovement(charID, tw_map.TowerSpawnX, tw_map.TowerSpawnY, mapID)
			sess.mu.Unlock()
			GlobalSceneHub.UpdatePosition(charID, mapID, tw_map.TowerSpawnX, tw_map.TowerSpawnY)
			continue
		}
		sess.mu.Unlock()
	}
}

func (h *TowerHub) CheckWanderingAggro(leader *GameSession, mapID int32, x, y int16) bool {
	if leader == nil || !fuben.IsFubenMapID(mapID) {
		return false
	}
	leader.mu.Lock()
	if leader.closed.Load() || leader.player == nil || leader.InBattle() || leader.IsSpectatingLocked() {
		leader.mu.Unlock()
		return false
	}
	charID := leader.player.CharID
	leader.mu.Unlock()

	if GlobalTeamHub.IsFollowingMember(charID) {
		return false
	}

	mobID := h.mgr.FindAggroMob(mapID, x, y)
	if mobID == 0 {
		return false
	}
	return h.TriggerEntityBattle(leader, mapID, mobID)
}

func switchSessionsToMap(leader *GameSession, followers []*GameSession, targetMapID int32, targetX, targetY int16) bool {
	if leader == nil {
		return false
	}
	leader.mu.Lock()
	if leader.closed.Load() || leader.stage != StageInWorld || leader.player == nil {
		leader.mu.Unlock()
		return false
	}
	switched := leader.switchMap(targetMapID, targetX, targetY)
	leader.mu.Unlock()
	if !switched {
		return false
	}

	for _, fs := range followers {
		if fs == nil || fs == leader || fs.isClosed() {
			continue
		}
		fs.mu.Lock()
		memberSwitched := false
		memberID := int32(0)
		if !fs.closed.Load() && fs.stage == StageInWorld && fs.player != nil &&
			!fs.InBattle() && !fs.IsSpectatingLocked() {
			memberID = fs.player.CharID
			memberSwitched = fs.switchMap(targetMapID, targetX, targetY)
		}
		fs.mu.Unlock()
		if memberSwitched && memberID > 0 {
			enableTeamFollow(memberID)
		}
	}
	return true
}

func (h *TowerHub) EnterTowerFromLiJing(leader *GameSession) bool {
	if leader == nil {
		return false
	}
	leader.mu.Lock()
	if leader.closed.Load() || leader.stage != StageInWorld || leader.player == nil {
		leader.mu.Unlock()
		return false
	}
	if leader.InBattle() {
		leader.mu.Unlock()
		leader.SendNotice("战斗中无法进入玲珑妖塔。")
		return false
	}
	charID := leader.player.CharID
	srcMapID := leader.player.MapID
	leader.mu.Unlock()

	teamID := GlobalTeamHub.TeamID(charID)
	if teamID == 0 {
		leader.SendNotice("进入玲珑妖塔必须先组队！请与道友组队后再由队长前来开启。")
		return false
	}
	if GlobalTeamHub.Leader(charID) != charID {
		leader.SendNotice("只有队长才能带领队伍进入玲珑妖塔副本。")
		return false
	}

	followerIDs := GlobalTeamHub.Followers(charID)
	readyFollowers := make([]*GameSession, 0, len(followerIDs))
	for _, fid := range followerIDs {
		fs, ok := GlobalSceneHub.GetSession(fid)
		if !ok || fs == nil || fs == leader || fs.isClosed() {
			continue
		}
		fs.mu.Lock()
		eligible := !fs.closed.Load() && fs.stage == StageInWorld && fs.player != nil &&
			fs.player.MapID == srcMapID && !fs.InBattle() && !fs.IsSpectatingLocked()
		fs.mu.Unlock()
		if eligible {
			readyFollowers = append(readyFollowers, fs)
		}
	}
	if 1+len(readyFollowers) < TowerMinTeamMembers {
		leader.SendNotice("玲珑妖塔凶险万分，请先结成队伍再由队长开启。")
		return false
	}

	now := time.Now()
	boundary := EffectiveFubenBoundary(now)
	leader.mu.Lock()
	leaderEntered := leader.player != nil && leader.player.HasEnteredTowerSince(boundary)
	leader.mu.Unlock()
	if leaderEntered {
		leader.SendNotice("今日已进入过玲珑妖塔，请明日再来。")
		return false
	}
	for _, fs := range readyFollowers {
		fs.mu.Lock()
		memberEntered := fs.player != nil && fs.player.HasEnteredTowerSince(boundary)
		memberName := ""
		if fs.player != nil {
			memberName = fs.player.Name
		}
		fs.mu.Unlock()
		if memberEntered {
			leader.SendNotice(fmt.Sprintf("队员【%s】今日已进入过玲珑妖塔，无法重复进入。", memberName))
			fs.SendNotice("今日已进入过玲珑妖塔，无法重复进入。")
			return false
		}
	}

	oldMapID := h.mgr.TeamActiveMapID(teamID)
	avgLevel := calcPartyAverageLevel(leader, readyFollowers)
	inst := h.CreateFloorInstance(teamID, charID, 1, avgLevel)
	if !switchSessionsToMap(leader, readyFollowers, inst.MapID, tw_map.TowerSpawnX, tw_map.TowerSpawnY) {
		h.DestroyInstance(inst.MapID)
		return false
	}
	if oldMapID > 0 && oldMapID != inst.MapID {
		h.DestroyInstance(oldMapID)
	}

	leader.mu.Lock()
	if leader.player != nil {
		leader.player.MarkTowerEntered(now)
		_ = leader.SavePlayer()
	}
	leader.mu.Unlock()
	for _, fs := range readyFollowers {
		fs.mu.Lock()
		if fs.player != nil {
			fs.player.MarkTowerEntered(now)
			_ = fs.SavePlayer()
		}
		fs.mu.Unlock()
	}

	enterMsg := "已踏入【玲珑妖塔·第1层】，沿塔道绕行可抵北端传送阵前往下一层，如需返回长安可与入口旁土地公对话。"
	leader.SendNotice(enterMsg)
	for _, fs := range readyFollowers {
		fs.SendNotice(enterMsg)
	}
	return true
}

func (h *TowerHub) AdvanceTowerFloor(leader *GameSession, curMapID int32) bool {
	if leader == nil || !fuben.IsFubenMapID(curMapID) {
		return false
	}
	leader.mu.Lock()
	if leader.closed.Load() || leader.stage != StageInWorld || leader.player == nil {
		leader.mu.Unlock()
		return false
	}
	charID := leader.player.CharID
	if leader.InBattle() {
		leader.mu.Unlock()
		leader.SendNotice("战斗中无法进入下一层。")
		return false
	}
	leader.mu.Unlock()

	if GlobalTeamHub.IsFollowingMember(charID) {
		leader.SendNotice("请由队长踏入北端传送阵前往下一层。")
		return false
	}

	inst, ok := h.mgr.GetInstance(curMapID)
	if !ok || inst == nil {
		return false
	}
	remMobs, remBosses, curFloor, remOK := h.mgr.RemainingCounts(curMapID)
	if !remOK {
		return false
	}
	cleared := remMobs == 0 && remBosses == 0
	teamID := inst.TeamID

	if teamID > 0 && GlobalTeamHub.Leader(charID) != charID {
		leader.SendNotice("请由队长踏入北端传送阵前往下一层。")
		return false
	}

	followers := make([]*GameSession, 0)
	for _, fid := range GlobalTeamHub.Followers(charID) {
		fs, ok := GlobalSceneHub.GetSession(fid)
		if !ok || fs == nil || fs == leader || fs.isClosed() {
			continue
		}
		fs.mu.Lock()
		eligible := !fs.closed.Load() && fs.stage == StageInWorld && fs.player != nil &&
			fs.player.MapID == curMapID && !fs.InBattle() && !fs.IsSpectatingLocked()
		fs.mu.Unlock()
		if eligible {
			followers = append(followers, fs)
		}
	}

	avgLevel := calcPartyAverageLevel(leader, followers)
	nextInst := h.CreateFloorInstance(teamID, charID, curFloor+1, avgLevel)
	if !switchSessionsToMap(leader, followers, nextInst.MapID, tw_map.TowerSpawnX, tw_map.TowerSpawnY) {
		h.DestroyInstance(nextInst.MapID)
		return false
	}
	h.DestroyInstance(curMapID)

	var msg string
	if cleared {
		msg = fmt.Sprintf("全灭第%d层妖魔，神威赫赫！已踏入【%s】！", curFloor, nextInst.Scene.MapName)
	} else {
		msg = fmt.Sprintf("已踏入【%s】，此层妖气更盛，诸位道友务必小心。", nextInst.Scene.MapName)
	}
	leader.SendNotice(msg)
	for _, fs := range followers {
		fs.SendNotice(msg)
	}
	return true
}

func (h *TowerHub) ExitTowerToChangan(actor *GameSession, curMapID int32) bool {
	if actor == nil || !fuben.IsFubenMapID(curMapID) {
		return false
	}
	actor.mu.Lock()
	if actor.closed.Load() || actor.player == nil {
		actor.mu.Unlock()
		return false
	}
	charID := actor.player.CharID
	actor.mu.Unlock()

	if _, ok := h.mgr.GetInstance(curMapID); !ok {
		return false
	}

	followers := make([]*GameSession, 0)
	if GlobalTeamHub.Leader(charID) == charID {
		for _, fid := range GlobalTeamHub.Followers(charID) {
			if fs, exists := GlobalSceneHub.GetSession(fid); exists && fs != nil && fs != actor && !fs.isClosed() {
				followers = append(followers, fs)
			}
		}
	}

	switchSessionsToMap(actor, followers, tw_map.ChanganMapID, 24, 21)
	if len(GlobalSceneHub.ListOtherSessions(curMapID, 0)) == 0 {
		h.DestroyInstance(curMapID)
	}
	actor.SendNotice("已离开玲珑妖塔，返回长安城李靖元神处。")
	for _, fs := range followers {
		fs.SendNotice("队长已带领队伍离开玲珑妖塔，返回长安城。")
	}
	return true
}

func (h *TowerHub) OnTeamMembershipChanged(departedIDs []int32, remainingIDs []int32, disbanded bool) {
	if h == nil || h.mgr == nil {
		return
	}
	checkedMaps := make(map[int32]struct{})
	evictMembers := func(ids []int32, notice string) {
		for _, cid := range ids {
			sess, ok := GlobalSceneHub.GetSession(cid)
			if !ok || sess == nil || sess.isClosed() {
				continue
			}
			sess.mu.Lock()
			var curMap int32
			if sess.player != nil && fuben.IsFubenMapID(sess.player.MapID) {
				curMap = sess.player.MapID
				if !sess.InBattle() {
					sess.switchMap(tw_map.ChanganMapID, 24, 21)
				}
			}
			sess.mu.Unlock()
			if curMap > 0 {
				checkedMaps[curMap] = struct{}{}
				sess.SendNotice(notice)
			}
		}
	}

	evictMembers(departedIDs, "已脱离妖塔队伍，传送回长安城。")
	if disbanded {
		evictMembers(remainingIDs, "队伍已解散，已传送回长安城。")
	} else if len(remainingIDs) > 0 {
		if newLeader := GlobalTeamHub.Leader(remainingIDs[0]); newLeader > 0 {
			affected := h.mgr.UpdateLeaderOnMaps(func(mapID int32) bool {
				for _, rid := range remainingIDs {
					if snap, ok := GlobalSceneHub.GetSnapshot(rid); ok && snap.MapID == mapID {
						return true
					}
				}
				return false
			}, newLeader)
			for _, mapID := range affected {
				checkedMaps[mapID] = struct{}{}
			}
		}
	}

	for mapID := range checkedMaps {
		if len(GlobalSceneHub.ListOtherSessions(mapID, 0)) == 0 {
			h.DestroyInstance(mapID)
		}
	}
}

var (
	_ npc.TowerEntryBridge = (*GameSession)(nil)
	_ tower.SessionBridge  = (*towerSessionAdapter)(nil)
)

type towerSessionAdapter struct {
	s *GameSession
}

func (a *towerSessionAdapter) SendPacket(pkt *protocol.Packet) error {
	return a.s.SendPacket(pkt)
}

func (a *towerSessionAdapter) SendTaskDialogPacket(npcID int16, idxTask int8, status int8, text string) {
	a.s.sendTaskDialogPacket(npcID, idxTask, status, text)
}

func (a *towerSessionAdapter) ClearOtherTaskDialogsForTower() {
	a.s.ClearOtherTaskDialogsForTower()
}

func (s *GameSession) ClearOtherTaskDialogsForTower() {
	s.synthUI.PendingDialog = economy.SynthDialogNone
	s.synthUI.PendingBatchConsumableID = 0
	s.warehouseUI.Reset()
	s.yunyouUI.reset()
	s.panelUI.ClearPendingDialogs(false)
	s.fabaoMasterUI.ClearPendingDialog()
	s.clearSilverFallbackConfirm()
}

func (s *GameSession) OpenTowerEntryMenu(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	tower.OpenEntryMenu(&towerSessionAdapter{s: s}, &s.towerUI, npcID)
}

func (s *GameSession) handleTowerDialogUnlocked(state tower.PanelState, idxTask int8) {
	switch state.PendingDialog {
	case tower.DialogEntry:
		if idxTask == 1 {
			GlobalTowerHub.EnterTowerFromLiJing(s)
		}
	case tower.DialogEarthGod:
		if idxTask == 1 {
			GlobalTowerHub.ExitTowerToChangan(s, state.MapID)
		}
	case tower.DialogBoss:
		if idxTask == 1 {
			GlobalTowerHub.TriggerEntityBattle(s, state.MapID, state.EntityID)
		}
	}
}

// 商业、仓库与材料合成桥接，具体实现位于 lib/economy
const ShopSilverConfirmDialogID = economy.ShopSilverConfirmDialogID

var (
	MaterialSynthStepInterval = economy.SynthStepInterval
	MaterialSynthUnlockDelay  = economy.SynthUnlockDelay
	MaterialSynthRollFunc     func() int
)

var (
	_ economy.SessionBridge   = (*economySessionAdapter)(nil)
	_ npc.WarehouseBridge     = (*GameSession)(nil)
	_ npc.MaterialSynthBridge = (*GameSession)(nil)
)

type economySessionAdapter struct {
	s *GameSession
}

func (a *economySessionAdapter) LockSession()            { a.s.mu.Lock() }
func (a *economySessionAdapter) UnlockSession()          { a.s.mu.Unlock() }
func (a *economySessionAdapter) IsClosed() bool          { return a.s.isClosed() }
func (a *economySessionAdapter) IsInWorld() bool         { return a.s.stage == StageInWorld }
func (a *economySessionAdapter) InBattle() bool          { return a.s.InBattle() }
func (a *economySessionAdapter) Player() *Player         { return a.s.player }
func (a *economySessionAdapter) NPCSession() npc.SessionBridge { return a.s }
func (a *economySessionAdapter) EffectiveVipLevel() int8 { return a.s.effectiveVipLevel() }
func (a *economySessionAdapter) RemoteShopNPCID() int32  { return a.s.panelUI.RemoteShopNPCID() }
func (a *economySessionAdapter) BuybackSynced() bool     { return a.s.buybackSynced }
func (a *economySessionAdapter) SetBuybackSynced(v bool) { a.s.buybackSynced = v }
func (a *economySessionAdapter) ShopConfirmState() *economy.ShopConfirmState {
	return &a.s.shopConfirm
}
func (a *economySessionAdapter) WarehouseState() *economy.WarehouseState {
	return &a.s.warehouseUI
}
func (a *economySessionAdapter) SynthState() *economy.SynthState {
	return &a.s.synthUI
}
func (a *economySessionAdapter) ClearOtherPendingDialogs() {
	a.s.ClearOtherTaskDialogsForTower()
}
func (a *economySessionAdapter) ClearRemovedItemRefs(instanceID int64) {
	a.s.clearRemovedItemRefs(instanceID)
}
func (a *economySessionAdapter) SendPacket(pkt *protocol.Packet) error { return a.s.SendPacket(pkt) }
func (a *economySessionAdapter) SendSystemNotice(msg string)           { a.s.SendSystemNotice(msg) }
func (a *economySessionAdapter) SendFloatingNotice(msg string)         { a.s.SendFloatingNotice(msg) }
func (a *economySessionAdapter) SendNotice(msg string)                 { a.s.SendNotice(msg) }
func (a *economySessionAdapter) SendTaskDialog(npcID int16, idx int8, optType int8, text string) {
	a.s.sendTaskDialogPacket(npcID, idx, optType, text)
}
func (a *economySessionAdapter) SendConfirmDialog(dialogID int32, prompt string) {
	a.s.sendConfirmDialogPacket(dialogID, prompt)
}
func (a *economySessionAdapter) SendOpenNativeForm(formID int32, mode int16, subCmd int16) {
	a.s.sendOpenNativeFormPacket(formID, mode, subCmd)
}
func (a *economySessionAdapter) SendItemSync(item *Item, slotTag int8, gridSlot int16) {
	a.s.sendItemSyncPacket(item, slotTag, gridSlot)
}
func (a *economySessionAdapter) BuildItemSyncPacket(subCmd int8, item *Item, slotTag int8, gridSlot int16, priceOverride int32, useReserve *bool) *protocol.Packet {
	return a.s.buildItemSyncPacket(subCmd, item, slotTag, gridSlot, priceOverride, useReserve)
}
func (a *economySessionAdapter) SendInventoryRemove(instanceID int64) {
	a.s.sendInventoryRemovePacket(instanceID)
}
func (a *economySessionAdapter) SyncCurrencyOnly() { a.s.syncCurrencyOnly() }
func (a *economySessionAdapter) SyncWealth()       { a.s.SyncWealth() }
func (a *economySessionAdapter) SavePlayer() error { return a.s.SavePlayer() }

func (s *GameSession) sendInventoryRemovePacket(instanceID int64) {
	pkt := protocol.NewPacket(protocol.OpInventoryAction)
	pkt.AddShort(3)
	pkt.AddInt(int32(instanceID))
	_ = s.SendPacket(pkt)
}

func (s *GameSession) handleMallPacket(pkt *protocol.Packet) {
	economy.HandleMallPacket(&economySessionAdapter{s: s}, pkt)
}

func (s *GameSession) OpenTongBaoShop() bool {
	if s == nil {
		return false
	}
	return economy.OpenTongBaoShop(&economySessionAdapter{s: s})
}

func (s *GameSession) handleSpecialShopPacket(pkt *protocol.Packet) {
	if s == nil {
		return
	}
	economy.HandleSpecialShopPacket(&economySessionAdapter{s: s}, pkt)
}

func (s *GameSession) handleShopPacket(pkt *protocol.Packet) {
	economy.HandleShopPacket(&economySessionAdapter{s: s}, pkt)
}

func (s *GameSession) ArmSilverFallbackConfirm(actionKey string) {
	if s == nil {
		return
	}
	economy.ArmSilverFallbackConfirm(&economySessionAdapter{s: s}, actionKey)
}

func (s *GameSession) ConsumeSilverFallbackConfirm(actionKey string) bool {
	if s == nil {
		return false
	}
	return economy.ConsumeSilverFallbackConfirm(&economySessionAdapter{s: s}, actionKey)
}

func (s *GameSession) clearSilverFallbackConfirm() {
	if s == nil {
		return
	}
	economy.ClearSilverFallbackConfirm(&economySessionAdapter{s: s})
}

func (s *GameSession) PromptShopSilverFallback(npcID, prototypeID, quantity int32, prompt string) {
	if s == nil {
		return
	}
	economy.PromptShopSilverFallback(&economySessionAdapter{s: s}, npcID, prototypeID, quantity, prompt)
}

func (s *GameSession) handleShopSilverConfirm() {
	if s == nil {
		return
	}
	economy.HandleShopSilverConfirm(&economySessionAdapter{s: s})
}

func formatCoinSpendDesc(usedReserve, usedSilver int64) string {
	return economy.FormatCoinSpendDesc(usedReserve, usedSilver)
}

func (s *GameSession) trySpendCoins(actionKey string, cost int64, actionDesc string) (usedReserve, usedSilver int64, ok bool) {
	if s == nil {
		return 0, 0, false
	}
	return economy.TrySpendCoins(&economySessionAdapter{s: s}, actionKey, cost, actionDesc)
}

func (s *GameSession) syncShopBuybackOnce() {
	if s == nil {
		return
	}
	economy.SyncShopBuybackOnce(&economySessionAdapter{s: s})
}

func (s *GameSession) OpenWarehouseMenu(npcID int32) {
	if s == nil {
		return
	}
	economy.OpenWarehouseMenu(&economySessionAdapter{s: s}, npcID)
}

func (s *GameSession) handleWarehouseDialog(idxTask int8) {
	if s == nil {
		return
	}
	economy.HandleWarehouseDialog(&economySessionAdapter{s: s}, idxTask)
}

func (s *GameSession) openNativeWarehouseForm() {
	if s == nil {
		return
	}
	economy.OpenNativeWarehouseForm(&economySessionAdapter{s: s})
}

func (s *GameSession) handleWarehouseDepositItem(instanceID int64) {
	if s == nil {
		return
	}
	economy.HandleWarehouseDepositItem(&economySessionAdapter{s: s}, instanceID)
}

func (s *GameSession) handleWarehouseWithdrawItem(instanceID int64) {
	if s == nil {
		return
	}
	economy.HandleWarehouseWithdrawItem(&economySessionAdapter{s: s}, instanceID)
}

func (s *GameSession) handleWarehouseDepositSilver(amount int64) {
	if s == nil {
		return
	}
	economy.HandleWarehouseDepositSilver(&economySessionAdapter{s: s}, amount)
}

func (s *GameSession) handleWarehouseWithdrawSilver(amount int64) {
	if s == nil {
		return
	}
	economy.HandleWarehouseWithdrawSilver(&economySessionAdapter{s: s}, amount)
}

func (s *GameSession) handleWarehouseExpand() {
	if s == nil {
		return
	}
	economy.HandleWarehouseExpand(&economySessionAdapter{s: s})
}

func (s *GameSession) handleWarehouseOrganize() {
	if s == nil {
		return
	}
	economy.HandleWarehouseOrganize(&economySessionAdapter{s: s})
}

func (s *GameSession) cancelPendingSynth() {
	if s == nil {
		return
	}
	s.synthUI.CancelPending()
}

func (s *GameSession) OpenMaterialSynthMenu(npcID int32) {
	if s == nil {
		return
	}
	economy.OpenMaterialSynthMenu(&economySessionAdapter{s: s}, npcID)
}

func (s *GameSession) handleMaterialSynthDialog(idxTask int8, text string) {
	if s == nil {
		return
	}
	economy.HandleMaterialSynthDialog(&economySessionAdapter{s: s}, idxTask, text)
}

func (s *GameSession) handleMaterialSynth(pkt *protocol.Packet) {
	if s == nil {
		return
	}
	economy.SynthStepInterval = MaterialSynthStepInterval
	economy.SynthUnlockDelay = MaterialSynthUnlockDelay
	economy.SynthRollFunc = MaterialSynthRollFunc
	economy.HandleMaterialSynth(&economySessionAdapter{s: s}, pkt)
}

// 社交、聊天、好友、组队与场景广播桥接，具体实现位于 lib/social
type (
	SceneBroadcastHub   = social.SceneHub[*GameSession]
	TeamHub             = social.TeamHub
	FriendHub           = social.FriendHub
	chatItemLinkStore   = social.ChatItemLinkStore
	scenePlayerSnapshot = social.ScenePlayerSnapshot
	friendSyncEntry     = social.FriendSyncEntry
)

const (
	chatChannelWorld        = social.ChatChannelWorld
	friendPushAddFriends    = social.FriendPushAddFriends
	friendPushAddBlack      = social.FriendPushAddBlack
	friendGiftIntimacyDelta = social.FriendGiftIntimacyDelta
	sceneDespawnCoord       = social.SceneDespawnCoord
	maxTeamMembers          = social.MaxTeamMembers
	MaxFriends              = social.MaxFriends
	MaxBlacklist            = social.MaxBlacklist
)

var (
	socialEnv           = social.NewEnv[*GameSession]()
	GlobalSceneHub      = socialEnv.Scene
	GlobalTeamHub       = socialEnv.Team
	GlobalFriendHub     = socialEnv.Friend
	GlobalChatItemLinks = socialEnv.ChatLinks
)

func init() {
	socialEnv.GetStore = getGlobalStore
	socialEnv.FindOnlineByCharID = func(charID int32) (*GameSession, bool) {
		if OnlinePlayers == nil {
			return nil, false
		}
		OnlinePlayers.mu.RLock()
		defer OnlinePlayers.mu.RUnlock()
		for _, sess := range OnlinePlayers.sessions {
			if sess != nil && !sess.isClosed() && sess.player != nil && sess.player.CharID == charID {
				return sess, true
			}
		}
		return nil, false
	}
	socialEnv.FindOnlineByName = func(name string) (*GameSession, bool) {
		if OnlinePlayers == nil {
			return nil, false
		}
		OnlinePlayers.mu.RLock()
		defer OnlinePlayers.mu.RUnlock()
		for _, sess := range OnlinePlayers.sessions {
			if sess != nil && !sess.isClosed() && sess.player != nil && sess.player.Name == name {
				return sess, true
			}
		}
		return nil, false
	}
	socialEnv.FindOnlinePlayerByID = func(charID int32) (*Player, bool) {
		if OnlinePlayers == nil {
			return nil, false
		}
		return OnlinePlayers.FindPlayerByCharID(charID)
	}
	socialEnv.ListOnlineSessions = func() []*GameSession {
		if OnlinePlayers == nil {
			return nil
		}
		OnlinePlayers.mu.RLock()
		defer OnlinePlayers.mu.RUnlock()
		out := make([]*GameSession, 0, len(OnlinePlayers.sessions))
		for _, sess := range OnlinePlayers.sessions {
			out = append(out, sess)
		}
		return out
	}
	socialEnv.OnTeamMembershipChanged = func(removed, remaining []int32, disbanded bool) {
		GlobalTowerHub.OnTeamMembershipChanged(removed, remaining, disbanded)
	}
}

func (s *GameSession) IsNil() bool               { return s == nil }
func (s *GameSession) SessionPtrID() uintptr     { return uintptr(unsafe.Pointer(s)) }
func (s *GameSession) SessionLock()              { s.mu.Lock() }
func (s *GameSession) SessionUnlock()            { s.mu.Unlock() }
func (s *GameSession) IsClosed() bool            { return s == nil || s.closed.Load() }
func (s *GameSession) IsInWorld() bool           { return s.stage == StageInWorld }
func (s *GameSession) Player() *Player           { return s.player }
func (s *GameSession) AccountStatus() int8       { return s.accountStatus }
func (s *GameSession) VipLevel() int8            { return s.vipLevel }
func (s *GameSession) InBattle() bool            { return s.battleState.IsInBattle() }
func (s *GameSession) IsSpectatingLocked() bool  { return s.battleState.IsSpectatingLocked() }
func (s *GameSession) MutedChatChannels() map[int16]bool {
	return s.mutedChatChannels
}
func (s *GameSession) LastWorldChatAt() time.Time     { return s.lastWorldChatAt }
func (s *GameSession) SetLastWorldChatAt(t time.Time) { s.lastWorldChatAt = t }
func (s *GameSession) SceneMapID() int32 {
	if s.scene != nil {
		return s.scene.MapID
	}
	return 0
}
func (s *GameSession) SendEncodedFrame(frame []byte) error {
	return s.sendEncodedFrame(frame)
}
func (s *GameSession) HandlePlayerTrumpetChat(msg string) {
	s.handlePlayerTrumpetChat(msg)
}
func (s *GameSession) SendTowerWanderingMobByID(mapID, entityID int32) bool {
	return s.sendTowerWanderingMobByID(mapID, entityID)
}
func (s *GameSession) SwitchMap(mapID int32, x, y int16) bool {
	return s.switchMap(mapID, x, y)
}
func (s *GameSession) isClosed() bool {
	return s == nil || s.closed.Load()
}

func NewTeamHub() *TeamHub {
	return social.NewTeamHub()
}

func FormatLoginBroadcastMessage(playerName string, rank int) string {
	return social.FormatLoginBroadcastMessage(playerName, rank)
}

// LookupPlayerPowerRank 查询角色当前在实力排行榜中的名次（从 1 开始，未上榜返回 0）
func LookupPlayerPowerRank(charID int32) int {
	return panelEnv.LookupPlayerPowerRank(charID)
}

func OnlineSceneSessionCount(mapID int32) int {
	return GlobalSceneHub.OnlineCount(mapID)
}

func ResetMultiplayerStateForTest() {
	GlobalSceneHub.Reset()
	GlobalTeamHub.Reset()
	GlobalSparHub.Reset()
	panelEnv.InvalidatePowerRankCache()
}

func parseChatChannelToggle(pkt *protocol.Packet) (channel int16, enabled bool, ok bool) {
	return social.ParseChatChannelToggle(pkt)
}

func broadcastGeneralSystemNotice(msg string, extraSessions ...*GameSession) {
	socialEnv.BroadcastGeneralSystemNotice(msg, extraSessions...)
}

func (s *GameSession) handleChatPacket(pkt *protocol.Packet) {
	socialEnv.HandleChatPacket(s, pkt)
}

func (s *GameSession) SendFloatingNotice(msg string) {
	socialEnv.SendFloatingNotice(s, msg)
}

func (s *GameSession) SendPrivateSystemNotice(sender, msg string) {
	socialEnv.SendPrivateSystemNotice(s, sender, msg)
}

func (s *GameSession) SendPlayerTrumpetNotice(sender string, vipLevel int8, msg string) {
	socialEnv.SendPlayerTrumpetNotice(s, sender, vipLevel, msg)
}

func (s *GameSession) SendTrumpetNotice(sender, msg string) {
	socialEnv.SendTrumpetNotice(s, sender, msg)
}

func (s *GameSession) SendMarqueeNotice(msg string) {
	socialEnv.SendMarqueeNotice(s, msg)
}

func (s *GameSession) SendConfiguredNotice(message, mode string) {
	socialEnv.SendConfiguredNotice(s, message, mode)
}

func (s *GameSession) handleFriendPacket(pkt *protocol.Packet) {
	socialEnv.HandleFriendPacket(s, pkt)
}

func (s *GameSession) handleFriendRequest(targetID int32, targetName string) {
	socialEnv.HandleFriendRequest(s, targetID, targetName)
}

func (s *GameSession) handleQuickMatchFriends() {
	socialEnv.HandleQuickMatchFriends(s)
}

func (s *GameSession) sendFriendNotice(msg string) {
	socialEnv.SendFriendNotice(s, msg)
}

func (s *GameSession) syncFriendsAndBlacklistOnLogin() {
	socialEnv.SyncFriendsAndBlacklistOnLogin(s)
}

func notifyFriendsOnlineStatus(charID int32, charName string, online bool) {
	socialEnv.NotifyFriendsOnlineStatus(charID, charName, online)
}

func removeFriendFromOfflineRecord(targetID, selfID int32) {
	socialEnv.RemoveFriendFromOfflineRecord(targetID, selfID)
}

func buildFriendEntryForPlayer(p *Player, online bool, intimacy int32) friendSyncEntry {
	return social.BuildFriendEntryForPlayer(p, online, intimacy)
}

func newFriendSyncPacket(subCmd int8, entries []friendSyncEntry) *protocol.Packet {
	return social.NewFriendSyncPacket(subCmd, entries)
}

func newFriendRemovePacket(charID int32) *protocol.Packet {
	return social.NewFriendRemovePacket(charID)
}

func newFriendIntimacyPacket(charID, intimacy int32) *protocol.Packet {
	return social.NewFriendIntimacyPacket(charID, intimacy)
}

func (s *GameSession) handleTeamPacket(pkt *protocol.Packet) {
	socialEnv.HandleTeamPacket(s, pkt)
}

func (s *GameSession) handleTeamInvite(selfID, targetID int32) {
	socialEnv.HandleTeamInvite(s, selfID, targetID)
}

func (s *GameSession) broadcastTeamLeave(charID int32, charName string) {
	socialEnv.BroadcastTeamLeave(s, charID, charName)
}

func (s *GameSession) handleTeamDisconnect(charID int32, charName string) {
	socialEnv.HandleTeamDisconnect(s, charID, charName)
}

func (s *GameSession) tryReconnectTeam(charID int32, charName string) bool {
	return socialEnv.TryReconnectTeam(s, charID, charName)
}

func (s *GameSession) syncExistingTeamOnLogin(charID int32) bool {
	return socialEnv.SyncExistingTeamOnLogin(s, charID)
}

func (s *GameSession) resyncTeamState(charID int32) {
	socialEnv.ResyncTeamState(charID)
}

func (s *GameSession) syncSelfTeamStatusFlags(charID int32) {
	socialEnv.SyncSelfStatusFlags(charID)
}

func (s *GameSession) broadcastTeamVitals(charID int32, pkt *protocol.Packet) {
	socialEnv.BroadcastTeamVitals(s, charID, pkt)
}

func enableTeamFollow(charID int32) {
	socialEnv.EnableTeamFollow(charID)
}

func (s *GameSession) leadTeamFollow(leaderID, mapID int32, oldX, oldY, newX, newY int16) {
	socialEnv.LeadTeamFollow(s, leaderID, mapID, oldX, oldY, newX, newY)
}

func (s *GameSession) leadTeamThroughPortal(leaderID, targetMapID int32, targetX, targetY int16) {
	socialEnv.LeadTeamThroughPortal(s, leaderID, targetMapID, targetX, targetY)
}

func (s *GameSession) SyncSceneForTest() {
	socialEnv.SyncSceneForTest(s)
}

func (s *GameSession) snapshotFromPlayer() (scenePlayerSnapshot, bool) {
	return socialEnv.SnapshotFromPlayer(s)
}

func (s *GameSession) broadcastPlayerAppearance(extraClearClasses ...int8) {
	socialEnv.BroadcastPlayerAppearance(s, extraClearClasses...)
}

func (s *GameSession) broadcastSceneMovementWithSnapshot(mapID, charID int32, oldX, oldY, x, y int16, selfSnap scenePlayerSnapshot, hasSelf bool) {
	socialEnv.BroadcastSceneMovementWithSnapshot(s, mapID, charID, oldX, oldY, x, y, selfSnap, hasSelf)
}

func (s *GameSession) handleOtherPlayerAppearanceQuery(pkt *protocol.Packet) {
	socialEnv.HandleOtherPlayerAppearanceQuery(s, pkt)
}

func (s *GameSession) registerAndSyncSceneEntry() {
	socialEnv.RegisterAndSyncSceneEntry(s)
}

func (s *GameSession) syncExistingScenePlayersToSelf() {
	socialEnv.SyncExistingScenePlayersToSelf(s)
}

func (s *GameSession) syncSceneEntryBroadcast(snap scenePlayerSnapshot) {
	socialEnv.SyncSceneEntryBroadcast(s, snap)
}

func (s *GameSession) syncSceneRealmBadge() {
	socialEnv.SyncSceneRealmBadge(s)
}

func broadcastPlayerCombatFlag(charID int32, inBattle bool) {
	socialEnv.BroadcastPlayerCombatFlag(charID, inBattle)
}

func broadcastPlayerSpectateFlag(charID int32, spectating bool) {
	socialEnv.BroadcastPlayerSpectateFlag(charID, spectating)
}

func broadcastPlayerLeaveToSessions(recipients []*GameSession, charID, mapID int32) {
	socialEnv.BroadcastPlayerLeaveToSessions(recipients, charID, mapID)
}

func newPlayerWingAppearancePacket(charID int32, equipped bool, mainID, mirrorID, accentID int32) *protocol.Packet {
	return social.NewPlayerWingAppearancePacket(charID, equipped, mainID, mirrorID, accentID)
}

func buildPlayerWeaponAppearancePackets(charID, spriteID int32, weaponClass int8, weaponImageID, weaponEffectID int32, wingEquipped bool, extraClearClasses ...int8) []*protocol.Packet {
	return social.BuildPlayerWeaponAppearancePackets(charID, spriteID, weaponClass, weaponImageID, weaponEffectID, wingEquipped, extraClearClasses...)
}

func newPlayerArmorAppearancePacket(charID int32, visual PlayerArmorAppearance, wingEquipped bool) *protocol.Packet {
	return social.NewPlayerArmorAppearancePacket(charID, visual, wingEquipped)
}

func newPlayerPlacementPacket(charID int32, x, y int16, mapID int32, mode int8) *protocol.Packet {
	return social.NewPlayerPlacementPacket(charID, x, y, mapID, mode)
}

func newPlayerLeavePacket(charID int32) *protocol.Packet {
	return social.NewPlayerLeavePacket(charID)
}

func newRealmBadgeUpdatePacket(charID int32, badge int8) *protocol.Packet {
	return social.NewRealmBadgeUpdatePacket(charID, badge)
}

// 业务 UI 面板交互桥接，具体实现位于 lib/panel
var (
	_ npc.ForgeMenuBridge      = (*GameSession)(nil)
	_ npc.WingExpertMenuBridge = (*GameSession)(nil)
	_ npc.EquipCraftBridge     = (*GameSession)(nil)
)

var panelEnv = panel.NewEnv[*GameSession]()

func init() {
	panelEnv.GetStore = getGlobalStore
	panelEnv.FindOnlinePlayerByID = func(charID int32) (*Player, bool) {
		if OnlinePlayers == nil {
			return nil, false
		}
		return OnlinePlayers.FindPlayerByCharID(charID)
	}
	panelEnv.FindOnlinePlayerByName = func(name string) (*Player, bool) {
		if OnlinePlayers == nil {
			return nil, false
		}
		return OnlinePlayers.FindPlayerByName(name)
	}
	panelEnv.FindSceneSessionByID = func(charID int32) (*GameSession, bool) {
		return GlobalSceneHub.GetSession(charID)
	}
	panelEnv.FindScenePlayerByName = func(name string) (*Player, bool) {
		if entry, ok := GlobalSceneHub.FindEntryByName(name); ok && entry.Session() != nil && entry.Session().player != nil {
			return entry.Session().player, true
		}
		return nil, false
	}
	panelEnv.FindOnlineSessionFor = func(target *Player) (*GameSession, bool) {
		if target == nil || OnlinePlayers == nil {
			return nil, false
		}
		OnlinePlayers.mu.RLock()
		defer OnlinePlayers.mu.RUnlock()
		if target.AccountID > 0 {
			if sess := OnlinePlayers.sessions[target.AccountID]; sess != nil && !sess.isClosed() {
				if sess.player == target || (target.CharID > 0 && sess.player != nil && sess.player.CharID == target.CharID) {
					return sess, true
				}
			}
		}
		for _, sess := range OnlinePlayers.sessions {
			if sess != nil && !sess.isClosed() && sess.player != nil &&
				((target.CharID > 0 && sess.player.CharID == target.CharID) || sess.player == target) {
				return sess, true
			}
		}
		return nil, false
	}
	panelEnv.ListOnlineSessions = func() []*GameSession {
		if OnlinePlayers == nil {
			return nil
		}
		OnlinePlayers.mu.RLock()
		defer OnlinePlayers.mu.RUnlock()
		out := make([]*GameSession, 0, len(OnlinePlayers.sessions))
		for _, sess := range OnlinePlayers.sessions {
			out = append(out, sess)
		}
		return out
	}
	panelEnv.ListOnlinePlayers = func() []*Player {
		if OnlinePlayers == nil {
			return nil
		}
		return OnlinePlayers.ListOnlinePlayers()
	}
	panelEnv.RemoveOfflineFriend = removeFriendFromOfflineRecord
	panelEnv.BroadcastPlayerTrumpet = func(sender string, vipLevel int8, msg string) int {
		if OnlinePlayers == nil {
			return 0
		}
		return OnlinePlayers.BroadcastPlayerTrumpet(sender, vipLevel, msg)
	}
	panelEnv.ResolveItemDetail = resolveItemDetail
}

func (s *GameSession) NPCSession() npc.SessionBridge { return s }
func (s *GameSession) PanelState() *panel.State      { return &s.panelUI }
func (s *GameSession) SendFriendNotice(msg string)   { s.sendFriendNotice(msg) }
func (s *GameSession) SendTaskDialog(npcID int16, idx int8, optType int8, text string) {
	s.sendTaskDialogPacket(npcID, idx, optType, text)
}
func (s *GameSession) SendItemDetail(protoID int32, desc string) { s.sendItemDetailPacket(protoID, desc) }
func (s *GameSession) SendItemSync(item *Item, slotTag int8, gridSlot int16) {
	s.sendItemSyncPacket(item, slotTag, gridSlot)
}
func (s *GameSession) BuildItemSyncPacket(subCmd int8, item *Item, slotTag int8, gridSlot int16, priceOverride int32, useReserve *bool) *protocol.Packet {
	return s.buildItemSyncPacket(subCmd, item, slotTag, gridSlot, priceOverride, useReserve)
}
func (s *GameSession) SendInventoryRemove(instanceID int64) { s.sendInventoryRemovePacket(instanceID) }
func (s *GameSession) SendUIFormOpen(formID int32, uiFile string, uiBytes []byte, menus ...string) {
	s.sendUIFormOpen(formID, uiFile, uiBytes, menus...)
}
func (s *GameSession) SendUIFormClose(formID int32)         { s.sendUIFormClose(formID) }
func (s *GameSession) SendUIText(resID int32, text string)  { s.sendUIText(resID, text) }
func (s *GameSession) SendCharacterAttributesPanel()        { s.sendCharacterAttributesPanel() }
func (s *GameSession) SendPlayerPets()                      { s.sendPlayerPets() }
func (s *GameSession) SyncSceneRealmBadge()                 { s.syncSceneRealmBadge() }
func (s *GameSession) CloseMutuallyExclusivePanels()        { s.closeMutuallyExclusivePanels() }
func (s *GameSession) ClearAllPendingNPCDialogs()           { s.clearAllPendingNPCDialogs() }
func (s *GameSession) ClearAllPendingNPCDialogsExcept(k bool) { s.clearAllPendingNPCDialogsExcept(k) }
func (s *GameSession) ClearSilverFallbackConfirm()          { s.clearSilverFallbackConfirm() }
func (s *GameSession) ClearRemovedItemRefs(id int64)        { s.clearRemovedItemRefs(id) }
func (s *GameSession) ClearMohunInspectState()              { s.clearMohunInspectState() }
func (s *GameSession) TrySpendCoins(actionKey string, cost int64, actionDesc string) (int64, int64, bool) {
	return s.trySpendCoins(actionKey, cost, actionDesc)
}
func (s *GameSession) HandleFriendRequest(targetID int32, targetName string) {
	s.handleFriendRequest(targetID, targetName)
}
func (s *GameSession) HandleTeamInvite(selfID, targetID int32) { s.handleTeamInvite(selfID, targetID) }
func (s *GameSession) OpenNativeWarehouseForm()                { s.openNativeWarehouseForm() }

func BuildAdvancedCurrencyRows(p *Player) ([]panel.AdvancedCurrencyRow, []panel.AdvancedCurrencyRow) {
	return panel.BuildAdvancedCurrencyRows(p)
}

func FormatAdvancedTabBody(p *Player, tab int) string {
	return panel.FormatAdvancedTabBody(p, tab)
}

func VipFreeTrumpetQuota(vip int8) int32 {
	return panel.VipFreeTrumpetQuota(vip)
}

func VipWelfareRewards(vip int8) (reserve int64, crystals int32, cultivation int32) {
	return panel.VipWelfareRewards(vip)
}

func VipTongbaoReward(vip int8) int32 {
	return panel.VipTongbaoReward(vip)
}

func VipOfflineRewards(vip int8, level int8, minutes int32) (exp int64, reserve int64) {
	return panel.VipOfflineRewards(vip, level, minutes)
}

func resolveItemClientProtoID(it *Item) int32 {
	return panel.ResolveItemClientProtoID(it)
}

func formatInventoryGridCells(grid []*Item, tag int) string {
	return panel.FormatInventoryGridCells(grid, tag)
}

func resolveBagGridClick(pkt *protocol.Packet, extra int32, grid []*Item, findByID func(int64) (*Item, int16, bool)) (*Item, int32) {
	return panel.ResolveBagGridClick(pkt, extra, grid, findByID)
}

func formatSilverFallbackConfirmPrompt(cost, curReserve int64, actionDesc, suffix string) string {
	return panel.FormatSilverFallbackConfirmPrompt(cost, curReserve, actionDesc, suffix)
}

func extractFirstTableAction(pkt *protocol.Packet, extra int32, valid func(int32) bool, fromCell func(int64) int32) int32 {
	return panel.ExtractFirstTableAction(pkt, extra, valid, fromCell)
}

func forgeBagRowCount(p *Player) int {
	return panel.ForgeBagRowCount(p)
}

func forgeTitleColorDigit(quality int8) int {
	return panel.ForgeTitleColorDigit(quality)
}

func (s *GameSession) OpenAdvancedPanel() bool {
	return panelEnv.OpenAdvancedPanel(s)
}

func (s *GameSession) OpenAdvancedPanelOnTab(tab int) bool {
	return panelEnv.OpenAdvancedPanelOnTab(s, tab)
}

func (s *GameSession) OpenGiftPanel(target *Player) bool {
	return panelEnv.OpenGiftPanel(s, target)
}

func (s *GameSession) refreshAdvancedPanelInPlace() {
	panelEnv.RefreshAdvancedPanelInPlace(s)
}

func (s *GameSession) OpenBulkAllocPanel() {
	panelEnv.OpenBulkAllocPanel(s)
}

func (s *GameSession) OpenPetMountPanel(tab int) bool {
	return panelEnv.OpenPetMountPanel(s, tab)
}

func (s *GameSession) OpenSeePlayerPanel(targetID int32, targetName string) bool {
	return panelEnv.OpenSeePlayerPanel(s, targetID, targetName)
}

func (s *GameSession) OpenStatRespecPanel() {
	panelEnv.OpenStatRespecPanel(s)
}

func (s *GameSession) handleStatRespec(pkt *protocol.Packet) {
	panelEnv.HandleStatRespec(s, pkt)
}

func (s *GameSession) useStatRespecPill(instanceID int64) {
	panelEnv.UseStatRespecPill(s, instanceID)
}

func (s *GameSession) OpenVipPanel() {
	panelEnv.OpenVipPanel(s)
}

// OpenPowerRankPanel 打开实力排行榜窗体（Form 246）
func (s *GameSession) OpenPowerRankPanel() bool {
	return panelEnv.OpenPowerRankPanel(s)
}

func (s *GameSession) OpenForgeWorkshop(npcDef *npc.Definition) bool {
	return panelEnv.OpenForgeWorkshop(s, npcDef)
}

func (s *GameSession) OpenWingExpertWorkshop(npcDef *npc.Definition) bool {
	return panelEnv.OpenWingExpertWorkshop(s, npcDef)
}

func (s *GameSession) resolveInspectTargetPlayer(charID int32, name string) *Player {
	return panelEnv.ResolveInspectTargetPlayer(s, charID, name)
}

func findOnlineSessionForPlayer(target *Player) *GameSession {
	return panelEnv.FindOnlineSessionForPlayer(target)
}

func formatSeePlayerTalismanNoticeText(target *Player) string {
	return panel.FormatSeePlayerTalismanNoticeText(target)
}

func newSeePlayerEquipPhotoPacket(target *Player) *protocol.Packet {
	return panel.NewSeePlayerEquipPhotoPacket(target)
}

func (s *GameSession) clearRemovedBagSelectionRefs(removedID int64) {
	panelEnv.ClearRemovedBagSelectionRefs(s, removedID)
}

func (s *GameSession) rollbackGiftItem(item *Item, origSlot int16, oldInstanceID int64) {
	panelEnv.RollbackGiftItem(s, item, origSlot, oldInstanceID)
}

func (s *GameSession) rollbackGiftMaterialItem(item *Item, origSlot int16, oldInstanceID int64) {
	panelEnv.RollbackGiftMaterialItem(s, item, origSlot, oldInstanceID)
}

func formatGiftItemLabel(item *Item) string {
	return panel.FormatGiftItemLabel(item)
}

func (s *GameSession) renderEquipAppendBagCells() string {
	return panelEnv.RenderEquipAppendBagCells(s)
}

func (s *GameSession) effectiveVipLevel() int8 {
	return panelEnv.EffectiveVipLevel(s)
}

func (s *GameSession) handlePlayerTrumpetChat(message string) {
	panelEnv.HandlePlayerTrumpetChat(s, message)
}

func (s *GameSession) handleVipTaskDialog(idxTask int8) {
	panelEnv.HandleVipTaskDialog(s, idxTask)
}

func (s *GameSession) OpenForgeMenu(npcID int32) {
	panelEnv.OpenForgeMenu(s, npcID)
}

func (s *GameSession) handleForgeDialog(idxTask int8) {
	panelEnv.HandleForgeDialog(s, idxTask)
}

func (s *GameSession) sendForgeItemDetail(item *Item) {
	panelEnv.SendForgeItemDetail(s, item)
}

func (s *GameSession) buildForgeBagGridCells() []*Item {
	return panelEnv.BuildForgeBagGridCells(s)
}

func (s *GameSession) OpenWingExpertMenu(npcID int32) {
	panelEnv.OpenWingExpertMenu(s, npcID)
}

func (s *GameSession) handleWingExpertDialog(idxTask int8) {
	panelEnv.HandleWingExpertDialog(s, idxTask)
}

func (s *GameSession) OpenWingReforgePanel(npcID int32) {
	panelEnv.OpenWingReforgePanel(s, npcID)
}

func (s *GameSession) OpenEquipCraftMenu(npcID int32) {
	panelEnv.OpenEquipCraftMenu(s, npcID)
}

func (s *GameSession) handleEquipCraftDialog(idxTask int8) {
	panelEnv.HandleEquipCraftDialog(s, idxTask)
}

func (s *GameSession) OpenEquipAppendPanel(npcID int32) {
	panelEnv.OpenEquipAppendPanel(s, npcID)
}

func (s *GameSession) OpenWingAppendPanel(npcID int32) {
	panelEnv.OpenWingAppendPanel(s, npcID)
}

func (s *GameSession) sendFireEssenceTemplateDetail(tpl *config.MaterialTemplate) {
	panelEnv.SendFireEssenceTemplateDetail(s, tpl)
}

// 回合制战斗、组队战、切磋与观战桥接，具体实现位于 lib/battle
type (
	BattleSession        = battle.BattleSession
	TeamBattle           = battle.TeamBattle
	SparBattle           = battle.SparBattle
	SparInviteHub        = battle.SparInviteHub
	BattleEnemyCombatant = battle.BattleEnemyCombatant
)

const (
	BattleOutcomeContinue = battle.BattleOutcomeContinue
	BattleOutcomeVictory  = battle.BattleOutcomeVictory
	BattleOutcomeDefeat   = battle.BattleOutcomeDefeat
	BattleOutcomeFled     = battle.BattleOutcomeFled
	trialEnemyUnitID      = int32(70901)
)

var (
	battleEnv     = battle.NewEnv()
	GlobalSparHub = battleEnv.SparHub
)

func init() {
	battleEnv.GetSceneSession = func(charID int32) (battle.Session, bool) {
		sess, ok := GlobalSceneHub.GetSession(charID)
		if !ok || sess == nil {
			return nil, false
		}
		return sess, true
	}
	battleEnv.UpdateSceneInBattle = func(charID int32, inBattle bool) {
		GlobalSceneHub.UpdateInBattle(charID, inBattle)
	}
	battleEnv.UpdateScenePosition = func(charID, mapID int32, x, y int16) {
		GlobalSceneHub.UpdatePosition(charID, mapID, x, y)
	}
	battleEnv.TeamMembers = func(charID int32) []int32 {
		return GlobalTeamHub.Members(charID)
	}
	battleEnv.TeamFollowers = func(charID int32) []int32 {
		return GlobalTeamHub.Followers(charID)
	}
	battleEnv.TeamLeader = func(charID int32) int32 {
		return GlobalTeamHub.Leader(charID)
	}
	battleEnv.TeamIsAway = func(charID int32) bool {
		return GlobalTeamHub.IsAway(charID)
	}
	battleEnv.TeamIsFollowingMember = func(charID int32) bool {
		return GlobalTeamHub.IsFollowingMember(charID)
	}
	battleEnv.BroadcastCombatFlag = broadcastPlayerCombatFlag
	battleEnv.BroadcastSpectateFlag = broadcastPlayerSpectateFlag
	battleEnv.BroadcastGeneralNotice = func(msg string, extra ...battle.Session) {
		sessions := make([]*GameSession, 0, len(extra))
		for _, s := range extra {
			if gs, ok := s.(*GameSession); ok && gs != nil {
				sessions = append(sessions, gs)
			}
		}
		broadcastGeneralSystemNotice(msg, sessions...)
	}
	battleEnv.OnTowerBattleFinished = func(hook *fuben.BattleHook, outcome int8, leader battle.Session) {
		gs, _ := leader.(*GameSession)
		GlobalTowerHub.HandleBattleFinished(hook, outcome, gs)
	}
}

var _ battle.Session = (*GameSession)(nil)

func (s *GameSession) BattleState() *battle.SessionState       { return &s.battleState }
func (s *GameSession) ActiveToggleSkill() string               { return s.skillUI.ActiveToggleSkill }
func (s *GameSession) SetActiveToggleSkill(name string)        { s.skillUI.ActiveToggleSkill = name }
func (s *GameSession) IsBattleJoinReadyLocked() bool {
	if s == nil {
		return false
	}
	if s.sceneReady {
		return true
	}
	if s.pendingTeamReconnectSync && !s.reconnectLoadingUntil.IsZero() && time.Now().Before(s.reconnectLoadingUntil) {
		return false
	}
	return true
}

func (s *GameSession) SetSuppressNextBattleMapReload(v bool) {
	if v && s.deferredSceneReadySync {
		s.deferredSceneReadySync = false
		s.suppressNextBattleMapReload = false
		return
	}
	s.suppressNextBattleMapReload = v
}
func (s *GameSession) SendCharacterSkillList()                 { s.sendCharacterSkillList() }
func (s *GameSession) EnsureCharacterSkills()                  { s.ensureCharacterSkills() }
func (s *GameSession) SyncActivePetVitals()                    { s.syncActivePetVitals() }
func (s *GameSession) SendPostBattleAutoRestoreNotice(res PostBattleAutoRestoreResult) {
	s.sendPostBattleAutoRestoreNotice(res)
}
func (s *GameSession) SnapshotFromPlayer() (social.ScenePlayerSnapshot, bool) {
	return s.snapshotFromPlayer()
}

func (s *GameSession) IsSpectating() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.battleState.IsSpectatingLocked()
}

func (s *GameSession) StartTrialBattle(npcDef *npc.Definition) bool {
	return battleEnv.StartTrialBattle(s, npcDef)
}

func (s *GameSession) StartBattleWithEnemies(npcDef *npc.Definition, enemies []BattleEnemyCombatant) bool {
	return battleEnv.StartBattleWithEnemies(s, npcDef, enemies)
}

func (s *GameSession) StartTeamBattleWithEnemies(npcDef *npc.Definition, enemies []BattleEnemyCombatant, followerIDs []int32) bool {
	return battleEnv.StartTeamBattleWithEnemiesAndHook(s, npcDef, enemies, followerIDs, nil)
}

func (s *GameSession) startBattleWithEnemiesAndHook(npcDef *npc.Definition, enemies []BattleEnemyCombatant, hook *towerBattleHook) bool {
	return battleEnv.StartBattleWithEnemiesAndHook(s, npcDef, enemies, hook)
}

func (s *GameSession) startTeamBattleWithEnemiesAndHook(npcDef *npc.Definition, enemies []BattleEnemyCombatant, followerIDs []int32, hook *towerBattleHook) bool {
	return battleEnv.StartTeamBattleWithEnemiesAndHook(s, npcDef, enemies, followerIDs, hook)
}

func (s *GameSession) handleBattleControlPacket(pkt *protocol.Packet) {
	battleEnv.HandleBattleControlPacket(s, pkt)
}

func (s *GameSession) handleBattleCommandPacket(pkt *protocol.Packet) {
	battleEnv.HandleBattleCommandPacket(s, pkt)
}

func (s *GameSession) handleSparPacket(pkt *protocol.Packet) {
	battleEnv.HandleSparPacket(s, pkt)
}

func (s *GameSession) handleBattleInteractPacket(pkt *protocol.Packet) {
	battleEnv.HandleBattleInteractPacket(s, pkt)
}

func (s *GameSession) LookupLearnedSkillLevel(skillName string, skillID int32) (int16, bool) {
	return battleEnv.LookupLearnedSkillLevel(s, skillName, skillID)
}

func (s *GameSession) GetSparFighterVitals() (selfHP, selfMP int32, selfSP int16, oppHP, oppMP int32, ok bool) {
	return battleEnv.GetSparFighterVitals(s)
}

func (s *GameSession) resolveToggleSkillNameLocked() string {
	return battleEnv.ResolveToggleSkillNameLocked(s)
}

func FormatSparBroadcastMessage(winnerName, loserName string, winnerCount, loserCount int) string {
	return battle.FormatSparBroadcastMessage(winnerName, loserName, winnerCount, loserCount)
}

func SetBattleAckTimeoutForTest(d time.Duration) func() {
	return battle.SetBattleAckTimeoutForTest(d)
}

func SetBattleManualTurnTimeoutForTest(d time.Duration) func() {
	return battle.SetBattleManualTurnTimeoutForTest(d)
}

func SetAutoBattleTurnDelayForTest(d time.Duration) func() {
	return battle.SetAutoBattleTurnDelayForTest(d)
}

func SetClientAutoRestoreDelayForTest(d time.Duration) func() {
	return battle.SetClientAutoRestoreDelayForTest(d)
}

func SetBattleRandFloatForTest(fn func() float64) func() {
	return battle.SetBattleRandFloatForTest(fn)
}

func SetBattleGodBlessRandFloat(fn func() float64) func() {
	return battle.SetBattleGodBlessRandFloat(fn)
}

func SetBattleFleeRandFloat(fn func() float64) func() {
	return battle.SetBattleFleeRandFloat(fn)
}

func SetBattleEnemySkillRandFloat(fn func() float64) func() {
	return battle.SetBattleEnemySkillRandFloat(fn)
}

func SetBattleEnemyTargetRandIntn(fn func(n int) int) func() {
	return battle.SetBattleEnemyTargetRandIntn(fn)
}

func SetTrialFireEssenceRollForTest(fn func() (dropRoll float64, tierRoll int)) func() {
	return battle.SetTrialFireEssenceRollForTest(fn)
}

func (s *GameSession) handleTowerNPCInteract(mapID, npcID int32) (handled bool, triggerMobID int32) {
	if s == nil {
		return false, 0
	}
	return tower.HandleNPCInteract(GlobalTowerHub.mgr, &towerSessionAdapter{s: s}, &s.towerUI, mapID, npcID)
}
