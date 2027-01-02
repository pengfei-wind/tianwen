package panel

import (
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	vipSubViewMain    int8 = 0
	vipSubViewTrumpet int8 = 1
	vipSubViewDesc    int8 = 2
	vipSubViewOffline int8 = 3
	vipSubViewTongbao int8 = 4
	vipSubViewWelfare int8 = 5

	vipDialogNone  int8 = 0
	vipDialogEquip int8 = 1
	vipDialogFabao int8 = 2
	vipDialogShop  int8 = 3

	vipTrumpetMaxRunes         = 40
	vipOfflineMinMinutes int32 = 10
	vipOfflineMaxMinutes int32 = 720
)

// vipPanelState VIP 特权窗体（Form 322）及子菜单状态
type vipPanelState struct {
	pageOpen        bool
	subView         int8
	pendingDialog   int8
	lastFocusBtn    int32
	remoteShopNPCID int32
	trumpetDraft    string
}

func (st *vipPanelState) reset() {
	*st = vipPanelState{}
}

func (st *vipPanelState) close() {
	st.pageOpen = false
	st.subView = vipSubViewMain
	st.trumpetDraft = ""
}

// VipFreeTrumpetQuota 返回指定 VIP 等级每日可发送的千里传音上限（V1 每日 1 条，V9 每日 9 条）
func VipFreeTrumpetQuota(vip int8) int32 {
	clamped := player.ClampVipLevel(vip)
	if clamped <= 0 {
		return 0
	}
	return int32(clamped)
}

// VipWelfareRewards 返回指定 VIP 等级每日可领取的福利数值
func VipWelfareRewards(vip int8) (reserve int64, crystals int32, cultivation int32) {
	clamped := player.ClampVipLevel(vip)
	if clamped <= 0 {
		return 0, 0, 0
	}
	v := int32(clamped)
	return int64(v) * 50000, v * 20, v * 2000
}

// VipTongbaoReward 返回指定 VIP 等级每日通宝神符奖励
func VipTongbaoReward(vip int8) int32 {
	clamped := player.ClampVipLevel(vip)
	if clamped <= 0 {
		return 0
	}
	return int32(clamped) * 5000
}

// VipOfflineRewards 计算指定等级、VIP 等级与离线分钟数对应的补偿经验与储备金
func VipOfflineRewards(level, vip int8, minutes int32) (exp int64, reserve int64) {
	clamped := player.ClampVipLevel(vip)
	if clamped <= 0 || minutes < vipOfflineMinMinutes {
		return 0, 0
	}
	if minutes > vipOfflineMaxMinutes {
		minutes = vipOfflineMaxMinutes
	}
	lvl := int64(level)
	if lvl < 1 {
		lvl = 1
	}
	pct := int64(100 + (int(clamped)-1)*15)
	exp = (lvl * 120 * int64(minutes) * pct) / 100
	reserve = (lvl * 25 * int64(minutes) * pct) / 100
	return exp, reserve
}

func (e *Env[S]) effectiveVipLevel(s S) int8 {
	if s.IsNil() {
		return 0
	}
	var vip int8
	if s.Player() != nil {
		s.Player().RLock()
		vip = player.ClampVipLevel(s.Player().VipLevel)
		s.Player().RUnlock()
	}
	if vip == 0 && s.VipLevel() > 0 {
		vip = player.ClampVipLevel(s.VipLevel())
	}
	return vip
}

func vipTodayKey(now time.Time) string {
	return now.Format("2006-01-02")
}

func (e *Env[S]) requireVipMember(s S, featureName string) (int8, bool) {
	vip := e.effectiveVipLevel(s)
	if vip <= 0 {
		msg := fmt.Sprintf("【%s】需要 VIP1 及以上特权才能使用。", featureName)
		e.refreshActiveVipViewInPlace(s)
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return 0, false
	}
	return vip, true
}

func (e *Env[S]) refreshActiveVipViewInPlace(s S) {
	if s.Player() == nil || !s.PanelState().VipUI.pageOpen {
		return
	}
	switch s.PanelState().VipUI.subView {
	case vipSubViewMain:
		e.refreshVipMainStatusInPlace(s)
	case vipSubViewTrumpet:
		e.refreshVipTrumpetInPlace(s)
	case vipSubViewDesc, vipSubViewOffline, vipSubViewTongbao, vipSubViewWelfare:
		title, bodyText, actionLabel := e.buildVipSubPageContent(s, s.PanelState().VipUI.subView)
		e.refreshVipSubPageInPlace(s, title, bodyText, actionLabel)
	default:
		e.refreshVipMainStatusInPlace(s)
	}
}

// OpenVipPanel 打开 VIP 特权主面板（Form 322，菜单 322000）
func (e *Env[S]) OpenVipPanel(s S) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	if s.InBattle() {
		s.SendFloatingNotice("战斗中无法打开 VIP 特权面板")
		return
	}
	s.CloseMutuallyExclusivePanels()
	s.PanelState().VipUI.pendingDialog = vipDialogNone
	s.PanelState().VipUI.pageOpen = true
	s.PanelState().VipUI.subView = vipSubViewMain
	if s.PanelState().VipUI.lastFocusBtn <= 0 {
		s.PanelState().VipUI.lastFocusBtn = ui.VipBtnTrumpet
	}
	e.renderVipMainView(s)
}

func (e *Env[S]) closeVipPanel(s S) {
	s.PanelState().VipUI.close()
	s.PanelState().VipUI.pendingDialog = vipDialogNone
	s.SendUIFormClose(ui.VipFormID)
}

func (e *Env[S]) renderVipMainView(s S) {
	if s.Player() == nil {
		return
	}
	s.PanelState().VipUI.pageOpen = true
	s.PanelState().VipUI.subView = vipSubViewMain
	s.PanelState().VipUI.trumpetDraft = ""
	if s.PanelState().VipUI.lastFocusBtn <= 0 {
		s.PanelState().VipUI.lastFocusBtn = ui.VipBtnTrumpet
	}

	uiBytes := ui.BuildVipMainUI(s.PanelState().VipUI.lastFocusBtn)
	s.SendUIFormOpen(ui.VipFormID, "322.ui", uiBytes)
	_ = s.SendPacket(ui.VipMainFlagsPacket())
	e.refreshVipMainStatusInPlace(s)
}

func (e *Env[S]) refreshVipMainStatusInPlace(s S) {
	if s.Player() == nil {
		return
	}
	batch := ui.NewTextBatch().Add(ui.VipFormBase, "VIP特权_@确定_@返回")
	for _, btn := range ui.VipMenuButtons() {
		batch.Add(btn.ID, "0"+btn.Label)
	}
	_ = s.SendPacket(batch.Packet())
}

// openNativeTrumpetForm 刷新 VIP 主界面文本以解除等待锁，并弹出原生千里传音窗体（Form 151）
func (e *Env[S]) openNativeTrumpetForm(s S) {
	if s.IsNil() || s.Player() == nil {
		return
	}
	e.refreshVipMainStatusInPlace(s)
	_ = s.SendPacket(ui.OpenFormPacket(ui.TrumpetFormID))
}

func extractTrumpetVisibleText(cleaned string) string {
	body := cleaned
	if len(body) >= 2 && body[0] == '*' && body[1] >= '0' && body[1] <= '9' {
		body = body[2:]
	}
	body = strings.TrimPrefix(body, "说")
	return strings.TrimSpace(body)
}

// handlePlayerTrumpetChat 处理原生千里传音窗体（Form 151）上行的 2010 频道消息
func (e *Env[S]) handlePlayerTrumpetChat(s S, rawMessage string) {
	s.SessionLock()
	if !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	vip := e.effectiveVipLevel(s)
	if vip <= 0 {
		s.SessionUnlock()
		msg := "【千里传音】需要 VIP1 及以上特权才能使用。"
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return
	}
	s.Player().RLock()
	playerMuted := s.Player().AccountStatus == 1
	playerName := s.Player().Name
	s.Player().RUnlock()
	if s.AccountStatus() == 1 || playerMuted {
		s.SessionUnlock()
		s.SendFloatingNotice("你的账号已被禁言，无法使用千里传音")
		return
	}

	cleaned := sanitizeVipTrumpetText(rawMessage)
	visible := extractTrumpetVisibleText(cleaned)
	if visible == "" {
		s.SessionUnlock()
		s.SendFloatingNotice("请先输入传音内容")
		return
	}
	if utf8.RuneCountInString(visible) > vipTrumpetMaxRunes {
		s.SessionUnlock()
		s.SendFloatingNotice(fmt.Sprintf("传音内容不能超过 %d 个字", vipTrumpetMaxRunes))
		return
	}

	today := vipTodayKey(time.Now())
	quota := VipFreeTrumpetQuota(vip)
	s.Player().Lock()
	s.Player().SyncVipTrumpetDay(today)
	if s.Player().VipPrivilege.TrumpetUsed >= quota {
		s.Player().Unlock()
		s.SessionUnlock()
		msg := fmt.Sprintf("今日千里传音次数已用尽（%s 每日限 %d 条），请明日再来", player.FormatVipLabel(vip), quota)
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return
	}
	s.Player().VipPrivilege.TrumpetUsed++
	remain := quota - s.Player().VipPrivilege.TrumpetUsed
	s.Player().Unlock()
	if remain < 0 {
		remain = 0
	}
	_ = s.SavePlayer()
	s.SessionUnlock()

	delivered := e.BroadcastPlayerTrumpet(playerName, vip, cleaned)
	if delivered == 0 {
		s.SendPlayerTrumpetNotice(playerName, vip, cleaned)
	}
	s.SendFloatingNotice(fmt.Sprintf("发送成功，阁下今日还可以%d次免费千里传音。", remain))
}

func (e *Env[S]) renderVipTrumpetView(s S) {
	e.openNativeTrumpetForm(s)
}

func (e *Env[S]) refreshVipTrumpetInPlace(s S) {
	if s.Player() == nil {
		return
	}
	vip := e.effectiveVipLevel(s)
	today := vipTodayKey(time.Now())

	s.Player().Lock()
	s.Player().SyncVipTrumpetDay(today)
	used := s.Player().VipPrivilege.TrumpetUsed
	s.Player().Unlock()

	quota := VipFreeTrumpetQuota(vip)
	remain := quota - used
	if remain < 0 {
		remain = 0
	}

	batch := ui.NewTextBatch().
		Add(ui.VipFormBase, "千里传音_@_@返回").
		Add(ui.VipTrumpetInfoLabel, fmt.Sprintf("9%s 今日剩余传音：%d/%d 条", player.FormatVipLabel(vip), remain, quota)).
		Add(ui.VipTrumpetInput, s.PanelState().VipUI.trumpetDraft).
		Add(ui.VipTrumpetHintLabel, fmt.Sprintf("0最多输入%d字，全服滚屏广播", vipTrumpetMaxRunes)).
		Add(ui.VipTrumpetActionTable, "9发送传音@21@1_@9返回特权@21@2")
	_ = s.SendPacket(batch.Packet())
}

func extractVipTrumpetAction(pkt *protocol.Packet, extra int32) int32 {
	return extractFirstTableAction(pkt, extra, func(a int32) bool {
		return a == ui.VipTrumpetActionSend || a == ui.VipTrumpetActionBack
	}, func(cellIdx int64) int32 {
		if cellIdx == 0 {
			return ui.VipTrumpetActionSend
		}
		if cellIdx == 1 {
			return ui.VipTrumpetActionBack
		}
		return 0
	})
}

func (e *Env[S]) handleVipTrumpetTextBatch(s S, pkt *protocol.Packet) {
	if !s.PanelState().VipUI.pageOpen || s.PanelState().VipUI.subView != vipSubViewTrumpet || len(pkt.Elements) < 4 {
		return
	}
	batchIdx, okBatch := pkt.GetInteger(1)
	count, okCount := pkt.GetInteger(2)
	if !okBatch || !okCount || batchIdx != 0 || count < 1 {
		return
	}
	if val, ok := pkt.GetString(3); ok {
		s.PanelState().VipUI.trumpetDraft = val
	}
}

func sanitizeVipTrumpetText(raw string) string {
	s := strings.ReplaceAll(raw, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return strings.TrimSpace(s)
}

func (e *Env[S]) submitVipTrumpet(s S) {
	vip, ok := e.requireVipMember(s, "千里传音")
	if !ok {
		return
	}
	s.Player().RLock()
	playerMuted := s.Player().AccountStatus == 1
	playerName := s.Player().Name
	s.Player().RUnlock()
	if s.AccountStatus() == 1 || playerMuted {
		e.refreshVipTrumpetInPlace(s)
		s.SendFloatingNotice("你的账号已被禁言，无法使用千里传音")
		return
	}
	content := sanitizeVipTrumpetText(s.PanelState().VipUI.trumpetDraft)
	if content == "" {
		e.refreshVipTrumpetInPlace(s)
		s.SendFloatingNotice("请先输入传音内容")
		return
	}
	if utf8.RuneCountInString(content) > vipTrumpetMaxRunes {
		e.refreshVipTrumpetInPlace(s)
		s.SendFloatingNotice(fmt.Sprintf("传音内容不能超过 %d 个字", vipTrumpetMaxRunes))
		return
	}

	today := vipTodayKey(time.Now())
	quota := VipFreeTrumpetQuota(vip)
	s.Player().Lock()
	s.Player().SyncVipTrumpetDay(today)
	if s.Player().VipPrivilege.TrumpetUsed >= quota {
		s.Player().Unlock()
		msg := fmt.Sprintf("今日千里传音次数已用尽（%s 每日限 %d 条），请明日再来", player.FormatVipLabel(vip), quota)
		e.refreshVipTrumpetInPlace(s)
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return
	}
	s.Player().VipPrivilege.TrumpetUsed++
	remain := quota - s.Player().VipPrivilege.TrumpetUsed
	s.Player().Unlock()
	if remain < 0 {
		remain = 0
	}

	delivered := e.BroadcastPlayerTrumpet(playerName, vip, content)
	if delivered == 0 {
		s.SendPlayerTrumpetNotice(playerName, vip, content)
	}
	s.PanelState().VipUI.trumpetDraft = ""
	_ = s.SavePlayer()
	e.refreshVipTrumpetInPlace(s)
	s.SendFloatingNotice(fmt.Sprintf("千里传音已发送（今日剩余 %d/%d 条）", remain, quota))
}

func (e *Env[S]) buildVipSubPageContent(s S, subView int8) (title, bodyText, actionLabel string) {
	vip := e.effectiveVipLevel(s)
	today := vipTodayKey(time.Now())

	s.Player().RLock()
	level := s.Player().Level
	pending := s.Player().VipPrivilege.OfflinePendingMinutes
	tongbao := s.Player().Wealth.TongBao
	tongbaoClaimed := s.Player().VipPrivilege.TongbaoDate == today
	welfareClaimed := s.Player().VipPrivilege.WelfareDate == today
	s.Player().RUnlock()

	switch subView {
	case vipSubViewDesc:
		lines := []string{
			fmt.Sprintf("*9当前VIP等级：*6%s", player.FormatVipLabel(vip)),
			"*0VIP1 起解锁全部 11 项特权快捷入口：",
			"*9千里传音：*0每日免费发送全服滚屏传音，等级越高次数越多",
			"*9装备/法宝/羽翼养成：*0随身直达锻造、魔魂、武魂与羽翼",
			"*9随身商店/寄售/仓库：*0随时打开商城、寄售与个人仓库",
			"*9VIP福利：*0每日领取储备金、仙晶与修为，随等级提升",
			"*9通宝神符：*0每日领取通宝奖励，随等级提升",
			"*9离线补偿：*0累计离线时长可领取经验与储备金，等级越高加成越高",
		}
		return "特权说明", strings.Join(lines, "_"), ""
	case vipSubViewOffline:
		exp, reserve := VipOfflineRewards(level, vip, pending)
		lines := []string{
			fmt.Sprintf("*9当前等级：*6%s  *9角色：*4Lv.%d", player.FormatVipLabel(vip), level),
			fmt.Sprintf("*9待领离线时长：*4%d 分钟（上限 %d 分钟）", pending, vipOfflineMaxMinutes),
			fmt.Sprintf("*9预计补偿经验：*4%d", exp),
			fmt.Sprintf("*9预计补偿储备金：*4%d", reserve),
			"*0每满 10 分钟可领取一次，VIP 等级越高加成越高。",
		}
		action := ""
		if pending >= vipOfflineMinMinutes {
			action = "领取补偿"
		} else {
			lines = append(lines, "*3离线满 10 分钟后可领取。")
		}
		return "离线补偿", strings.Join(lines, "_"), action
	case vipSubViewTongbao:
		reward := VipTongbaoReward(vip)
		lines := []string{
			fmt.Sprintf("*9当前VIP等级：*6%s", player.FormatVipLabel(vip)),
			fmt.Sprintf("*9当前通宝：*4%d", tongbao),
			fmt.Sprintf("*9今日神符奖励：*4%d 通宝", reward),
		}
		action := "领取通宝"
		if tongbaoClaimed {
			lines = append(lines, "*3今日通宝神符已领取，请明日再来。")
			action = ""
		} else {
			lines = append(lines, "*0每日可领取一次，用于魔魂猎魔与兑换。")
		}
		return "通宝神符", strings.Join(lines, "_"), action
	case vipSubViewWelfare:
		reserve, crystals, cultivation := VipWelfareRewards(vip)
		lines := []string{
			fmt.Sprintf("*9当前VIP等级：*6%s", player.FormatVipLabel(vip)),
			fmt.Sprintf("*9储备金：*4+%d", reserve),
			fmt.Sprintf("*9仙晶：*4+%d", crystals),
			fmt.Sprintf("*9修为：*4+%d", cultivation),
		}
		action := "领取福利"
		if welfareClaimed {
			lines = append(lines, "*3今日 VIP 福利已领取，请明日再来。")
			action = ""
		} else {
			lines = append(lines, "*0每日可领取一次，随 VIP 等级提升。")
		}
		return "VIP福利", strings.Join(lines, "_"), action
	default:
		return "VIP特权", "", ""
	}
}

func (e *Env[S]) renderVipSubPage(s S, subView int8, title, bodyText, actionLabel string) {
	if s.Player() == nil {
		return
	}
	s.PanelState().VipUI.pageOpen = true
	s.PanelState().VipUI.subView = subView
	uiBytes := ui.BuildVipSubPageUI(bodyText, actionLabel)
	s.SendUIFormOpen(ui.VipFormID, "322.ui", uiBytes)
	_ = s.SendPacket(ui.VipSubPageFlagsPacket(actionLabel != ""))
	e.refreshVipSubPageInPlace(s, title, bodyText, actionLabel)
}

func (e *Env[S]) refreshVipSubPageInPlace(s S, title, bodyText, actionLabel string) {
	chrome := title + "_@_@返回"
	if actionLabel != "" {
		chrome = title + "_@领取_@返回"
	}

	pkt := protocol.NewPacket(protocol.OpUITextInjector)
	pkt.AddByte(0)
	pkt.AddInt(ui.VipFormBase)
	pkt.AddShort(1)
	pkt.AddString(chrome)

	pkt.AddInt(ui.VipSubBody)
	pkt.AddShort(1)
	pkt.AddString(bodyText)

	if actionLabel != "" {
		pkt.AddInt(ui.VipSubActionBtn)
		pkt.AddShort(1)
		pkt.AddString("9" + actionLabel)
	}
	_ = s.SendPacket(pkt)
}

func (e *Env[S]) renderVipDescView(s S) {
	title, bodyText, actionLabel := e.buildVipSubPageContent(s, vipSubViewDesc)
	e.renderVipSubPage(s, vipSubViewDesc, title, bodyText, actionLabel)
}

func (e *Env[S]) renderVipOfflineView(s S) {
	title, bodyText, actionLabel := e.buildVipSubPageContent(s, vipSubViewOffline)
	e.renderVipSubPage(s, vipSubViewOffline, title, bodyText, actionLabel)
}

func (e *Env[S]) claimVipOfflineReward(s S) {
	vip, ok := e.requireVipMember(s, "离线补偿")
	if !ok {
		return
	}
	s.Player().Lock()
	pending := s.Player().VipPrivilege.OfflinePendingMinutes
	if pending < vipOfflineMinMinutes {
		s.Player().Unlock()
		e.refreshActiveVipViewInPlace(s)
		s.SendFloatingNotice("暂无可领取的离线补偿（需满 10 分钟）")
		return
	}
	level := s.Player().Level
	s.Player().VipPrivilege.OfflinePendingMinutes = 0
	s.Player().Unlock()

	exp, reserve := VipOfflineRewards(level, vip, pending)
	s.Player().AddExp(exp)
	s.Player().AddReserveCoins(reserve)
	s.SyncExperience()
	s.SyncWealth()
	_ = s.SavePlayer()
	e.renderVipOfflineView(s)
	s.SendNotice(fmt.Sprintf("领取离线补偿（%d分钟）：获得经验 %d、储备金 %d", pending, exp, reserve))
}

func (e *Env[S]) renderVipTongbaoView(s S) {
	title, bodyText, actionLabel := e.buildVipSubPageContent(s, vipSubViewTongbao)
	e.renderVipSubPage(s, vipSubViewTongbao, title, bodyText, actionLabel)
}

func (e *Env[S]) claimVipTongbaoReward(s S) {
	vip, ok := e.requireVipMember(s, "通宝神符")
	if !ok {
		return
	}
	today := vipTodayKey(time.Now())
	reward := VipTongbaoReward(vip)

	s.Player().Lock()
	if s.Player().VipPrivilege.TongbaoDate == today {
		s.Player().Unlock()
		e.refreshActiveVipViewInPlace(s)
		s.SendFloatingNotice("今日通宝神符已领取")
		return
	}
	s.Player().VipPrivilege.TongbaoDate = today
	s.Player().Wealth.TongBao += reward
	s.Player().Unlock()

	s.SyncWealth()
	_ = s.SavePlayer()
	e.renderVipTongbaoView(s)
	s.SendNotice(fmt.Sprintf("领取通宝神符：获得通宝 %d", reward))
}

func (e *Env[S]) renderVipWelfareView(s S) {
	title, bodyText, actionLabel := e.buildVipSubPageContent(s, vipSubViewWelfare)
	e.renderVipSubPage(s, vipSubViewWelfare, title, bodyText, actionLabel)
}

func (e *Env[S]) claimVipWelfareReward(s S) {
	vip, ok := e.requireVipMember(s, "VIP福利")
	if !ok {
		return
	}
	today := vipTodayKey(time.Now())
	reserve, crystals, cultivation := VipWelfareRewards(vip)

	s.Player().Lock()
	if s.Player().VipPrivilege.WelfareDate == today {
		s.Player().Unlock()
		e.refreshActiveVipViewInPlace(s)
		s.SendFloatingNotice("今日 VIP 福利已领取")
		return
	}
	s.Player().VipPrivilege.WelfareDate = today
	s.Player().Wealth.Cultivation += cultivation
	s.Player().Unlock()

	s.Player().AddReserveCoins(reserve)
	s.Player().AddCrystals(crystals)
	s.SyncWealth()
	_ = s.SavePlayer()
	e.renderVipWelfareView(s)
	s.SendNotice(fmt.Sprintf("领取 %s 每日福利：储备金 %d、仙晶 %d、修为 %d", player.FormatVipLabel(vip), reserve, crystals, cultivation))
}

func (e *Env[S]) handleVipSoftLeft(s S) {
	today := vipTodayKey(time.Now())
	switch s.PanelState().VipUI.subView {
	case vipSubViewOffline:
		s.Player().RLock()
		claimable := s.Player().VipPrivilege.OfflinePendingMinutes >= vipOfflineMinMinutes
		s.Player().RUnlock()
		if claimable {
			e.claimVipOfflineReward(s)
			return
		}
	case vipSubViewTongbao:
		s.Player().RLock()
		claimable := s.Player().VipPrivilege.TongbaoDate != today
		s.Player().RUnlock()
		if claimable {
			e.claimVipTongbaoReward(s)
			return
		}
	case vipSubViewWelfare:
		s.Player().RLock()
		claimable := s.Player().VipPrivilege.WelfareDate != today
		s.Player().RUnlock()
		if claimable {
			e.claimVipWelfareReward(s)
			return
		}
	}
	e.refreshActiveVipViewInPlace(s)
}

func (e *Env[S]) resetOtherTaskDialogsForVip(s S) {
	s.ClearAllPendingNPCDialogs()
}

func (e *Env[S]) openVipEquipMenu(s S) {
	e.closeVipPanel(s)
	e.resetOtherTaskDialogsForVip(s)
	s.PanelState().VipUI.pendingDialog = vipDialogEquip

	s.SendTaskDialog(0, 0, 1, "【VIP装备养成】请选择要办理的业务：")
	s.SendTaskDialog(0, 1, 2, "装备锻造")
	s.SendTaskDialog(0, 2, 2, "天工铸造")
	s.SendTaskDialog(0, 3, 2, "装备融合")
	s.SendTaskDialog(0, 4, 2, "装备追加")
	s.SendTaskDialog(0, 5, 2, "材料合成与分解")
	s.SendTaskDialog(0, 6, 2, "时装洗炼")
	s.SendTaskDialog(0, 7, 2, "返回VIP特权")
	s.SendTaskDialog(0, 0, 100, "")
}

func (e *Env[S]) openVipFabaoMenu(s S) {
	e.closeVipPanel(s)
	e.resetOtherTaskDialogsForVip(s)
	s.PanelState().VipUI.pendingDialog = vipDialogFabao

	s.SendTaskDialog(0, 0, 1, "【VIP法宝养成】请选择要进入的功能：")
	s.SendTaskDialog(0, 1, 2, "人物魔魂")
	s.SendTaskDialog(0, 2, 2, "猎魔抽取")
	s.SendTaskDialog(0, 3, 2, "人物武魂")
	s.SendTaskDialog(0, 4, 2, "人物法宝")
	s.SendTaskDialog(0, 5, 2, "法宝大师")
	s.SendTaskDialog(0, 6, 2, "返回VIP特权")
	s.SendTaskDialog(0, 0, 100, "")
}

func (e *Env[S]) openVipShopMenu(s S) {
	e.closeVipPanel(s)
	e.resetOtherTaskDialogsForVip(s)
	s.PanelState().VipUI.pendingDialog = vipDialogShop

	s.SendTaskDialog(0, 0, 1, "【VIP随身商店】请选择要打开的商铺：")
	s.SendTaskDialog(0, 1, 2, "仙晶商城")
	s.SendTaskDialog(0, 2, 2, "贵宾补给")
	s.SendTaskDialog(0, 3, 2, "杂货铺")
	s.SendTaskDialog(0, 4, 2, "兑换商店")
	s.SendTaskDialog(0, 5, 2, "返回VIP特权")
	s.SendTaskDialog(0, 0, 100, "")
}

func (e *Env[S]) handleVipTaskDialog(s S, idxTask int8) {
	dialog := s.PanelState().VipUI.pendingDialog
	s.PanelState().VipUI.pendingDialog = vipDialogNone

	if s.InBattle() {
		s.SendFloatingNotice("战斗中无法使用 VIP 特权功能")
		return
	}

	switch dialog {
	case vipDialogEquip:
		if idxTask == 7 {
			e.OpenVipPanel(s)
			return
		}
		if idxTask >= 1 && idxTask <= 6 {
			if _, ok := e.requireVipMember(s, "装备养成"); !ok {
				return
			}
		}
		switch idxTask {
		case 1:
			e.OpenEquipCraftMenu(s, npc.EquipCraftNPCID)
		case 2:
			e.OpenForgeMenu(s, npc.CraftMasterNPCID)
		case 3:
			npcDef, _ := npc.GetNPC(npc.CraftMasterNPCID)
			e.OpenForgeFuseWorkshop(s, npcDef)
		case 4:
			e.OpenEquipAppendPanel(s, npc.CraftMasterNPCID)
		case 5:
			s.OpenMaterialSynthMenu(npc.MaterialSynthNPCID)
		case 6:
			e.OpenCostumeReforgePanel(s, npc.CostumeReforgeNPCID)
		}
	case vipDialogFabao:
		if idxTask == 6 {
			e.OpenVipPanel(s)
			return
		}
		if idxTask >= 1 && idxTask <= 5 {
			if _, ok := e.requireVipMember(s, "法宝养成"); !ok {
				return
			}
		}
		switch idxTask {
		case 1:
			s.OpenMohunPanelOnTab(ui.MohunTabPlayerIdx)
		case 2:
			s.OpenMohunHuntPage()
		case 3:
			s.OpenWuhunPanel()
		case 4:
			s.OpenFabaoPanel()
		case 5:
			s.OpenFabaoMasterMenu(npc.FabaoMasterNPCID)
		}
	case vipDialogShop:
		if idxTask == 5 {
			e.OpenVipPanel(s)
			return
		}
		var shopNPCID int32
		var shopLabel string
		switch idxTask {
		case 1:
			shopNPCID, shopLabel = npc.CrystalMallNPCID, "仙晶商城"
		case 2:
			shopNPCID, shopLabel = npc.VipSupplyVirtualNPCID, "贵宾补给"
		case 3:
			shopNPCID, shopLabel = 70037, "杂货铺"
		case 4:
			shopNPCID, shopLabel = npc.VipExchangeVirtualNPCID, "兑换商店"
		default:
			return
		}
		if _, ok := e.requireVipMember(s, "随身商店"); !ok {
			return
		}
		s.PanelState().VipUI.remoteShopNPCID = shopNPCID
		if err := npc.DispatchClickRemote(s.NPCSession(), shopNPCID, 1); err != nil {
			log.Printf("[vip] 玩家 %s 打开%s失败: %v", s.Player().Name, shopLabel, err)
			s.SendFloatingNotice(fmt.Sprintf("打开%s失败，请稍后重试", shopLabel))
		}
	}
}

func (e *Env[S]) handleVipUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.Player() == nil || subCmd != 2 || !s.PanelState().VipUI.pageOpen {
		return
	}
	if s.InBattle() {
		e.closeVipPanel(s)
		s.SendFloatingNotice("战斗中无法操作 VIP 特权面板")
		return
	}
	if resourceID == ui.VipSoftRight {
		if s.PanelState().VipUI.subView != vipSubViewMain {
			e.renderVipMainView(s)
		} else {
			e.closeVipPanel(s)
		}
		return
	}
	if resourceID == ui.VipSoftLeft {
		e.handleVipSoftLeft(s)
		return
	}

	if s.PanelState().VipUI.subView == vipSubViewTrumpet {
		if resourceID == ui.VipTrumpetActionTable {
			switch extractVipTrumpetAction(pkt, extra) {
			case ui.VipTrumpetActionSend:
				e.submitVipTrumpet(s)
			case ui.VipTrumpetActionBack:
				e.renderVipMainView(s)
			default:
				e.refreshVipTrumpetInPlace(s)
			}
		} else {
			e.refreshVipTrumpetInPlace(s)
		}
		return
	}

	if s.PanelState().VipUI.subView != vipSubViewMain {
		if resourceID == ui.VipSubActionBtn {
			switch s.PanelState().VipUI.subView {
			case vipSubViewOffline:
				e.claimVipOfflineReward(s)
			case vipSubViewTongbao:
				e.claimVipTongbaoReward(s)
			case vipSubViewWelfare:
				e.claimVipWelfareReward(s)
			default:
				e.refreshActiveVipViewInPlace(s)
			}
			return
		}
		e.refreshActiveVipViewInPlace(s)
		return
	}

	switch resourceID {
	case ui.VipBtnTrumpet:
		s.PanelState().VipUI.lastFocusBtn = resourceID
		if _, ok := e.requireVipMember(s, "千里传音"); ok {
			e.openNativeTrumpetForm(s)
		}
	case ui.VipBtnEquip:
		s.PanelState().VipUI.lastFocusBtn = resourceID
		if _, ok := e.requireVipMember(s, "装备养成"); ok {
			e.openVipEquipMenu(s)
		}
	case ui.VipBtnFabao:
		s.PanelState().VipUI.lastFocusBtn = resourceID
		if _, ok := e.requireVipMember(s, "法宝养成"); ok {
			e.openVipFabaoMenu(s)
		}
	case ui.VipBtnWing:
		s.PanelState().VipUI.lastFocusBtn = resourceID
		if _, ok := e.requireVipMember(s, "羽翼养成"); ok {
			e.closeVipPanel(s)
			e.OpenWingExpertMenu(s, npc.WingExpertNPCID)
		}
	case ui.VipBtnShop:
		s.PanelState().VipUI.lastFocusBtn = resourceID
		if _, ok := e.requireVipMember(s, "随身商店"); ok {
			e.openVipShopMenu(s)
		}
	case ui.VipBtnConsign:
		s.PanelState().VipUI.lastFocusBtn = resourceID
		if _, ok := e.requireVipMember(s, "随身寄售"); ok {
			e.closeVipPanel(s)
			s.PanelState().VipUI.remoteShopNPCID = npc.VipConsignVirtualNPCID
			if err := npc.DispatchClickRemote(s.NPCSession(), npc.VipConsignVirtualNPCID, 1); err != nil {
				log.Printf("[vip] 玩家 %s 打开随身寄售失败: %v", s.Player().Name, err)
				s.SendFloatingNotice("随身寄售暂不可用，请稍后重试")
			}
		}
	case ui.VipBtnDesc:
		s.PanelState().VipUI.lastFocusBtn = resourceID
		e.renderVipDescView(s)
	case ui.VipBtnStorage:
		s.PanelState().VipUI.lastFocusBtn = resourceID
		if _, ok := e.requireVipMember(s, "随身仓库"); ok {
			e.closeVipPanel(s)
			s.OpenNativeWarehouseForm()
		}
	case ui.VipBtnOffline:
		s.PanelState().VipUI.lastFocusBtn = resourceID
		if _, ok := e.requireVipMember(s, "离线补偿"); ok {
			e.renderVipOfflineView(s)
		}
	case ui.VipBtnTongbao:
		s.PanelState().VipUI.lastFocusBtn = resourceID
		if _, ok := e.requireVipMember(s, "通宝神符"); ok {
			e.renderVipTongbaoView(s)
		}
	case ui.VipBtnWelfare:
		s.PanelState().VipUI.lastFocusBtn = resourceID
		if _, ok := e.requireVipMember(s, "VIP福利"); ok {
			e.renderVipWelfareView(s)
		}
	default:
		e.refreshActiveVipViewInPlace(s)
	}
}

const (
	giftBagTabMain     int8 = 0
	giftBagTabMaterial int8 = 1
)

// OpenGiftPanel 打开赠送物品界面（Form 191）
func (e *Env[S]) OpenGiftPanel(s S, target *player.Player) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}
	if target == nil {
		s.SendFloatingNotice("目标玩家已下线或不存在")
		return false
	}
	if target.CharID == s.Player().CharID {
		s.SendFloatingNotice("不能给自己赠送物品")
		return false
	}
	if targetSess := e.findOnlineSessionForPlayer(target); targetSess.IsNil() {
		s.SendFloatingNotice("目标玩家已下线，无法赠送")
		return false
	}

	targetID := target.CharID
	targetName := target.Name

	e.closeSeePlayerPanel(s)
	s.CloseMutuallyExclusivePanels()

	s.PanelState().GiftUI.pageOpen = true
	s.PanelState().GiftUI.bagTab = giftBagTabMain
	s.PanelState().GiftUI.targetID = targetID
	s.PanelState().GiftUI.targetName = targetName

	e.renderGiftPanelForm(s)
	return true
}

func (e *Env[S]) currentGiftBagRowCount(s S) int {
	if s.PanelState().GiftUI.bagTab == giftBagTabMaterial {
		return equipCraftMaterialBagRowCount(s.Player())
	}
	return forgeBagRowCount(s.Player())
}

func (e *Env[S]) renderGiftPanelForm(s S) {
	if s.Player() == nil {
		return
	}
	uiBytes := ui.BuildGiftBagUI(e.currentGiftBagRowCount(s))
	s.SendUIFormOpen(ui.GiftFormID, "191.ui", uiBytes, ui.GiftBagPopupMenuSpec)
	_ = s.SendPacket(ui.GiftPlainFlagsPacket())
	e.refreshGiftPanelInPlace(s)
}

func (e *Env[S]) refreshGiftPanelInPlace(s S) {
	if s.Player() == nil {
		return
	}

	s.SendUIText(ui.GiftFormBase, "赠送物品_@_@返回")
	s.SendUIText(ui.GiftTargetLabel, "9赠送对象："+s.PanelState().GiftUI.targetName)

	if s.PanelState().GiftUI.bagTab == giftBagTabMaterial {
		s.SendUIText(ui.GiftTabMainBag, "0背包")
		s.SendUIText(ui.GiftTabMatBag, "3材料")
		grid := e.buildEquipCraftMaterialBagCells(s)
		cells := make([]string, len(grid))
		for i, it := range grid {
			if it == nil {
				cells[i] = "&"
				continue
			}
			badge := int32(0)
			if it.Count > 1 {
				badge = it.Count
			}
			cells[i] = fmt.Sprintf("#%d@%d@0@%d", uint32(it.TemplateID), badge, it.InstanceID)
		}
		s.SendUIText(ui.GiftBagGridTable, strings.Join(cells, "_@"))
		return
	}

	s.SendUIText(ui.GiftTabMainBag, "3背包")
	s.SendUIText(ui.GiftTabMatBag, "0材料")

	grid := e.buildForgeBagGridCells(s)
	cells := make([]string, len(grid))
	for i, it := range grid {
		if it == nil {
			cells[i] = "&"
			continue
		}
		cProto := it.TemplateID
		if it.Type == player.ItemTypeEquip || it.Slot != player.EquipSlotNone {
			it.SyncMetaFromTemplate()
			cProto = config.ClientPrototypeID(it.TemplateID, it.Quality)
		} else if !config.IsCraftedFeatherTemplateID(it.TemplateID) && !config.IsFeatherTemplateID(it.TemplateID) {
			cProto = config.NormalizeItemTemplateID(it.TemplateID)
		}
		badge := int32(0)
		if it.Count > 1 {
			badge = it.Count
		}
		cells[i] = fmt.Sprintf("#%d@%d@0@%d", uint32(cProto), badge, it.InstanceID)
	}
	s.SendUIText(ui.GiftBagGridTable, strings.Join(cells, "_@"))
}

func (e *Env[S]) closeGiftPanel(s S) {
	s.PanelState().GiftUI.reset()
	s.SendUIFormClose(ui.GiftFormID)
}

func (e *Env[S]) handleGiftUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.Player() == nil {
		return
	}
	if subCmd == 5 {
		s.PanelState().GiftUI.reset()
		return
	}
	if !s.PanelState().GiftUI.pageOpen {
		s.PanelState().GiftUI.pageOpen = true
	}

	if resourceID == ui.GiftSoftRight || resourceID == ui.SkillSoftRight {
		e.closeGiftPanel(s)
		return
	}

	if resourceID == ui.GiftTabMainBag {
		if s.PanelState().GiftUI.bagTab != giftBagTabMain {
			s.PanelState().GiftUI.bagTab = giftBagTabMain
			e.renderGiftPanelForm(s)
		} else {
			e.refreshGiftPanelInPlace(s)
		}
		return
	}

	if resourceID == ui.GiftTabMatBag {
		if s.PanelState().GiftUI.bagTab != giftBagTabMaterial {
			s.PanelState().GiftUI.bagTab = giftBagTabMaterial
			e.renderGiftPanelForm(s)
		} else {
			e.refreshGiftPanelInPlace(s)
		}
		return
	}

	if resourceID == ui.GiftBagGridTable {
		e.handleGiftBagCellClick(s, pkt, extra)
		return
	}

	e.refreshGiftPanelInPlace(s)
}

func (e *Env[S]) handleGiftBagCellClick(s S, pkt *protocol.Packet, extra int32) {
	isMatTab := s.PanelState().GiftUI.bagTab == giftBagTabMaterial
	var grid []*player.Item
	if isMatTab {
		grid = e.buildEquipCraftMaterialBagCells(s)
	} else {
		grid = e.buildForgeBagGridCells(s)
	}
	var selected *player.Item

	if len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok {
			idx := int(cellVal)
			if idx >= 0 && idx < len(grid) {
				selected = grid[idx]
			}
		}
	}

	if selected == nil && len(pkt.Elements) >= 4 {
		if idVal, ok := pkt.GetInteger(3); ok && idVal > 0 {
			if isMatTab {
				if it, _, found := s.Player().FindMaterialBagItem(idVal); found {
					selected = it
				}
			} else {
				if it, _, found := s.Player().FindBagItem(idVal); found {
					selected = it
				}
			}
		}
	}

	if selected == nil && len(pkt.Elements) < 9 && extra >= 0 && int(extra) < len(grid) {
		selected = grid[int(extra)]
	}

	if selected == nil {
		s.SendNotice("该格子为空")
		e.refreshGiftPanelInPlace(s)
		return
	}

	actionCode := int64(0)
	if len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	switch actionCode {
	case 0, 1:
		e.sendForgeItemDetail(s, selected)
	case 2:
		if isMatTab {
			e.giftMaterialToTarget(s, selected)
		} else {
			e.giftItemToTarget(s, selected)
		}
	case 3:
		if isMatTab {
			e.giftDropMaterialItem(s, selected)
		} else {
			e.giftDropBagItem(s, selected)
		}
	default:
		e.refreshGiftPanelInPlace(s)
	}
}

func (e *Env[S]) clearRemovedBagSelectionRefs(s S, removedID int64) {
	s.ClearRemovedItemRefs(removedID)
}

func (e *Env[S]) giftDropBagItem(s S, selected *player.Item) {
	if s.Player() == nil || selected == nil {
		return
	}
	droppedItem, _, err := s.Player().RemoveBagItem(selected.InstanceID)
	if err != nil {
		s.SendNotice(err.Error())
		e.refreshGiftPanelInPlace(s)
		return
	}

	e.clearRemovedBagSelectionRefs(s, droppedItem.InstanceID)

	s.SendInventoryRemove(droppedItem.InstanceID)

	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("已丢弃【%s】", droppedItem.Name))
	e.refreshGiftPanelInPlace(s)
}

func (e *Env[S]) giftDropMaterialItem(s S, selected *player.Item) {
	if s.Player() == nil || selected == nil {
		return
	}
	droppedItem, _, err := s.Player().RemoveMaterialBagItem(selected.InstanceID)
	if err != nil {
		s.SendNotice(err.Error())
		e.refreshGiftPanelInPlace(s)
		return
	}

	e.clearRemovedBagSelectionRefs(s, droppedItem.InstanceID)

	s.SendInventoryRemove(droppedItem.InstanceID)

	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("已丢弃【%s】", droppedItem.Name))
	e.refreshGiftPanelInPlace(s)
}

func (e *Env[S]) rollbackGiftItem(s S, item *player.Item, origSlot int16, oldInstanceID int64) {
	if s.Player() == nil || s.Player().Bag == nil || item == nil {
		return
	}
	item.InstanceID = oldInstanceID
	s.Player().Bag.Lock()
	if origSlot >= 1 && s.Player().Bag.Slots[origSlot] == nil {
		s.Player().Bag.Slots[origSlot] = item
		s.Player().Bag.Unlock()
		return
	}
	s.Player().Bag.Unlock()
	_, _ = s.Player().AddBagItem(item)
}

func (e *Env[S]) rollbackGiftMaterialItem(s S, item *player.Item, origSlot int16, oldInstanceID int64) {
	if s.Player() == nil || item == nil {
		return
	}
	item.InstanceID = oldInstanceID
	matBag := s.Player().EnsureMaterialBag()
	if matBag != nil {
		matBag.Lock()
		if origSlot >= 1 && matBag.Slots[origSlot] == nil {
			matBag.Slots[origSlot] = item
			matBag.Unlock()
			return
		}
		matBag.Unlock()
	}
	cnt := item.Count
	if cnt <= 0 {
		cnt = 1
	}
	_, _ = s.Player().AddMaterialStack(item.TemplateID, item.Name, cnt, item.IsBind)
}

func formatGiftItemLabel(item *player.Item) string {
	if item == nil {
		return ""
	}
	isEquip := item.Type == player.ItemTypeEquip || item.Slot != player.EquipSlotNone || config.IsCraftedFeatherTemplateID(item.TemplateID)
	if !isEquip && item.Count > 1 {
		return fmt.Sprintf("【%s】x%d", item.Name, item.Count)
	}
	return fmt.Sprintf("【%s】", item.Name)
}

func (e *Env[S]) giftMaterialToTarget(s S, selected *player.Item) {
	if s.Player() == nil || selected == nil {
		return
	}
	if selected.IsBind {
		s.SendNotice("绑定物品无法赠送")
		e.refreshGiftPanelInPlace(s)
		return
	}
	targetID := s.PanelState().GiftUI.targetID
	if targetID <= 0 || targetID == s.Player().CharID {
		s.SendNotice("赠送目标无效")
		return
	}
	selectedID := selected.InstanceID

	targetSess := e.findOnlineSessionForPlayer(&player.Player{CharID: targetID})
	if targetSess.IsNil() || targetSess == s {
		s.SendNotice("目标玩家已下线，无法赠送")
		return
	}

	// 按 session.id 升序同时锁住双方会话，防止互赠并发死锁或存档 Revision 冲突
	s.SessionUnlock()
	locked := lockSessionsInOrderSlice([]S{s, targetSess})

	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		unlockSessionsInOrderSlice(locked)
		s.SessionLock()
		return
	}
	if targetSess.IsClosed() || !targetSess.IsInWorld() || targetSess.Player() == nil || targetSess.Player().CharID != targetID {
		unlockSessionsInOrderSlice(locked)
		s.SessionLock()
		s.SendNotice("目标玩家已下线，无法赠送")
		return
	}

	senderPlayer := s.Player()
	targetPlayer := targetSess.Player()
	senderName := senderPlayer.Name
	targetName := targetPlayer.Name

	removedItem, origSlot, err := senderPlayer.RemoveMaterialBagItem(selectedID)
	if err != nil {
		unlockSessionsInOrderSlice(locked)
		s.SessionLock()
		s.SendNotice(err.Error())
		e.refreshGiftPanelInPlace(s)
		return
	}
	if removedItem.IsBind {
		e.rollbackGiftMaterialItem(s, removedItem, origSlot, removedItem.InstanceID)
		unlockSessionsInOrderSlice(locked)
		s.SessionLock()
		s.SendNotice("绑定物品无法赠送")
		e.refreshGiftPanelInPlace(s)
		return
	}

	oldInstanceID := removedItem.InstanceID
	count := removedItem.Count
	if count <= 0 {
		count = 1
	}

	synced, addErr := targetPlayer.AddMaterialStack(removedItem.TemplateID, removedItem.Name, count, removedItem.IsBind)
	if addErr != nil {
		e.rollbackGiftMaterialItem(s, removedItem, origSlot, oldInstanceID)
		unlockSessionsInOrderSlice(locked)
		s.SessionLock()
		s.SendNotice(fmt.Sprintf("玩家%s的材料背包已满，无法赠送", targetName))
		e.refreshGiftPanelInPlace(s)
		return
	}

	e.clearRemovedBagSelectionRefs(s, oldInstanceID)
	var senderIntimacy, targetIntimacy int32
	var intimacyChanged bool
	senderID := senderPlayer.CharID
	if senderPlayer.HasFriend(targetID) && targetPlayer.HasFriend(senderID) {
		var ok1, ok2 bool
		senderIntimacy, ok1 = senderPlayer.AddFriendIntimacy(targetID, friendGiftIntimacyDelta)
		targetIntimacy, ok2 = targetPlayer.AddFriendIntimacy(senderID, friendGiftIntimacyDelta)
		intimacyChanged = ok1 || ok2
	}
	_ = s.SavePlayer()
	_ = targetSess.SavePlayer()

	targetSyncPkts := make([]*protocol.Packet, 0, len(synced))
	for _, entry := range synced {
		if entry.Item != nil {
			if pkt := targetSess.BuildItemSyncPacket(1, entry.Item, 0, entry.GridSlot, -1, nil); pkt != nil {
				targetSyncPkts = append(targetSyncPkts, pkt)
			}
		}
	}

	unlockSessionsInOrderSlice(locked)

	for _, pkt := range targetSyncPkts {
		_ = targetSess.SendPacket(pkt)
	}
	if intimacyChanged {
		_ = targetSess.SendPacket(newFriendIntimacyPacket(senderID, targetIntimacy))
	}
	itemLabel := formatGiftItemLabel(removedItem)
	targetSess.SendNotice(fmt.Sprintf("玩家%s向您赠送了%s", senderName, itemLabel))

	s.SessionLock()
	if intimacyChanged {
		_ = s.SendPacket(newFriendIntimacyPacket(targetID, senderIntimacy))
	}
	s.SendInventoryRemove(oldInstanceID)
	s.SendNotice(fmt.Sprintf("已向玩家%s赠送了%s", targetName, itemLabel))
	e.refreshGiftPanelInPlace(s)
}

func (e *Env[S]) giftItemToTarget(s S, selected *player.Item) {
	if s.Player() == nil || selected == nil {
		return
	}
	if selected.IsBind {
		s.SendNotice("绑定物品无法赠送")
		e.refreshGiftPanelInPlace(s)
		return
	}
	targetID := s.PanelState().GiftUI.targetID
	if targetID <= 0 || targetID == s.Player().CharID {
		s.SendNotice("赠送目标无效")
		return
	}
	selectedID := selected.InstanceID

	targetSess := e.findOnlineSessionForPlayer(&player.Player{CharID: targetID})
	if targetSess.IsNil() || targetSess == s {
		s.SendNotice("目标玩家已下线，无法赠送")
		return
	}

	// 按 session.id 升序同时锁住双方会话，防止互赠并发死锁或存档 Revision 冲突
	s.SessionUnlock()
	locked := lockSessionsInOrderSlice([]S{s, targetSess})

	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		unlockSessionsInOrderSlice(locked)
		s.SessionLock()
		return
	}
	if targetSess.IsClosed() || !targetSess.IsInWorld() || targetSess.Player() == nil || targetSess.Player().CharID != targetID {
		unlockSessionsInOrderSlice(locked)
		s.SessionLock()
		s.SendNotice("目标玩家已下线，无法赠送")
		return
	}

	senderPlayer := s.Player()
	targetPlayer := targetSess.Player()
	senderName := senderPlayer.Name
	targetName := targetPlayer.Name

	removedItem, origSlot, err := senderPlayer.RemoveBagItem(selectedID)
	if err != nil {
		unlockSessionsInOrderSlice(locked)
		s.SessionLock()
		s.SendNotice(err.Error())
		e.refreshGiftPanelInPlace(s)
		return
	}
	if removedItem.IsBind {
		e.rollbackGiftItem(s, removedItem, origSlot, removedItem.InstanceID)
		unlockSessionsInOrderSlice(locked)
		s.SessionLock()
		s.SendNotice("绑定物品无法赠送")
		e.refreshGiftPanelInPlace(s)
		return
	}

	oldInstanceID := removedItem.InstanceID
	removedItem.InstanceID = player.NextItemInstanceID()

	var syncedItem *player.Item
	dstSlot, addErr := targetPlayer.AddBagItem(removedItem)
	if addErr == nil {
		syncedItem = removedItem
	} else {
		mergedSlot, mergedItem, mergedOK := targetPlayer.TryMergeStackToExistingBagSlot(removedItem)
		if !mergedOK {
			e.rollbackGiftItem(s, removedItem, origSlot, oldInstanceID)
			unlockSessionsInOrderSlice(locked)
			s.SessionLock()
			s.SendNotice(fmt.Sprintf("玩家%s的随身背包已满，无法赠送", targetName))
			e.refreshGiftPanelInPlace(s)
			return
		}
		dstSlot = mergedSlot
		syncedItem = mergedItem
	}

	e.clearRemovedBagSelectionRefs(s, oldInstanceID)
	var senderIntimacy, targetIntimacy int32
	var intimacyChanged bool
	senderID := senderPlayer.CharID
	if senderPlayer.HasFriend(targetID) && targetPlayer.HasFriend(senderID) {
		var ok1, ok2 bool
		senderIntimacy, ok1 = senderPlayer.AddFriendIntimacy(targetID, friendGiftIntimacyDelta)
		targetIntimacy, ok2 = targetPlayer.AddFriendIntimacy(senderID, friendGiftIntimacyDelta)
		intimacyChanged = ok1 || ok2
	}
	_ = s.SavePlayer()
	_ = targetSess.SavePlayer()

	targetSyncPkt := targetSess.BuildItemSyncPacket(1, syncedItem, 0, dstSlot-1, -1, nil)

	unlockSessionsInOrderSlice(locked)

	if targetSyncPkt != nil {
		_ = targetSess.SendPacket(targetSyncPkt)
	}
	if intimacyChanged {
		_ = targetSess.SendPacket(newFriendIntimacyPacket(senderID, targetIntimacy))
	}
	itemLabel := formatGiftItemLabel(removedItem)
	targetSess.SendNotice(fmt.Sprintf("玩家%s向您赠送了%s", senderName, itemLabel))

	s.SessionLock()
	if intimacyChanged {
		_ = s.SendPacket(newFriendIntimacyPacket(targetID, senderIntimacy))
	}
	s.SendInventoryRemove(oldInstanceID)
	s.SendNotice(fmt.Sprintf("已向玩家%s赠送了%s", targetName, itemLabel))
	e.refreshGiftPanelInPlace(s)
}
