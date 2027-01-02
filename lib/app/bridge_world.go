package app

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"
	"tw_wind/lib/player"

	"tw_wind/lib/announce"
	"tw_wind/lib/economy"
	"tw_wind/lib/npc"
	"tw_wind/lib/pet"
	"tw_wind/lib/protocol"
	"tw_wind/lib/storage"
)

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
	notice := player.FormatActiveSetActivationNotice(s.player)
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
	s.chefuUI.reset()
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

// 车夫传送菜单桥梁实现，底层对接 npc.ChefuMenuBridge
var _ npc.ChefuMenuBridge = (*GameSession)(nil)

const (
	chefuDialogNone    int8 = 0
	chefuDialogMain    int8 = 1
	chefuDialogStarter int8 = 2
)

type chefuPanelState struct {
	pendingDialog int8
	npcID         int32
}

func (st *chefuPanelState) reset() {
	if st == nil {
		return
	}
	st.pendingDialog = chefuDialogNone
	st.npcID = 0
}

type chefuDestination struct {
	name     string
	minLevel int
}

var chefuMainDestinations = []chefuDestination{
	{name: "普陀山", minLevel: 20},
	{name: "灵仙岛", minLevel: 30},
	{name: "七星林", minLevel: 45},
	{name: "无妄海", minLevel: 60},
}

// OpenChefuMenu 打开长安城车夫主传送菜单（Form 6 第一页）
func (s *GameSession) OpenChefuMenu(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	s.synthUI.PendingDialog = economy.SynthDialogNone
	s.synthUI.PendingBatchConsumableID = 0
	s.warehouseUI.Reset()
	s.panelUI.ClearPendingDialogs(false)
	s.fabaoMasterUI.ClearPendingDialog()
	s.yunyouUI.reset()
	s.towerUI.Reset()
	s.sixiangUI.Reset()
	s.clearSilverFallbackConfirm()

	s.chefuUI.pendingDialog = chefuDialogMain
	if npcID > 0 {
		s.chefuUI.npcID = npcID
	} else {
		s.chefuUI.npcID = npc.ChefuNPCID
	}

	s.sendTaskDialogPacket(0, 0, 1, "阁下想去哪里?")
	s.sendTaskDialogPacket(0, 1, 2, "普陀山(限20级)。")
	s.sendTaskDialogPacket(0, 2, 2, "灵仙岛(限30级)。")
	s.sendTaskDialogPacket(0, 3, 2, "七星林(限45级)。")
	s.sendTaskDialogPacket(0, 4, 2, "无妄海(限60级)。")
	s.sendTaskDialogPacket(0, 5, 2, "下一页")
	s.sendTaskDialogPacket(0, 6, 2, "我想去新手村。")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) openChefuStarterMenu() {
	s.chefuUI.pendingDialog = chefuDialogStarter
	s.sendTaskDialogPacket(0, 0, 1, "阁下想去哪个新手村?")
	s.sendTaskDialogPacket(0, 1, 2, "侠隐村(人族)。")
	s.sendTaskDialogPacket(0, 2, 2, "磐石谷(妖族)。")
	s.sendTaskDialogPacket(0, 3, 2, "无忧海(海族)。")
	s.sendTaskDialogPacket(0, 4, 2, "踏云城(羽族)。")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) handleChefuDialog(idxTask int8) {
	if s == nil || s.player == nil {
		return
	}
	stage := s.chefuUI.pendingDialog
	switch stage {
	case chefuDialogMain:
		if idxTask >= 1 && int(idxTask) <= len(chefuMainDestinations) {
			dest := chefuMainDestinations[idxTask-1]
			s.chefuUI.reset()
			if int(s.player.Level) < dest.minLevel {
				s.SendFloatingNotice(fmt.Sprintf("等级不足%d级，无法前往%s。", dest.minLevel, dest.name))
				return
			}
			s.SendFloatingNotice("目标场景暂未开放。")
			return
		}
		if idxTask == 5 {
			s.chefuUI.reset()
			s.SendFloatingNotice("更多场景暂未开放。")
			return
		}
		if idxTask == 6 {
			s.openChefuStarterMenu()
			return
		}
		s.chefuUI.reset()
	case chefuDialogStarter:
		s.chefuUI.reset()
		if idxTask >= 1 && idxTask <= 4 {
			s.SendFloatingNotice("目标场景暂未开放。")
		}
	default:
		s.chefuUI.reset()
	}
}
