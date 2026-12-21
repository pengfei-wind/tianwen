package app

import (
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	vipSubViewMain     int8 = 0
	vipSubViewTrumpet  int8 = 1
	vipSubViewDesc     int8 = 2
	vipSubViewOffline  int8 = 3
	vipSubViewTongbao  int8 = 4
	vipSubViewWelfare  int8 = 5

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
	clamped := ClampVipLevel(vip)
	if clamped <= 0 {
		return 0
	}
	return int32(clamped)
}

// VipWelfareRewards 返回指定 VIP 等级每日可领取的福利数值
func VipWelfareRewards(vip int8) (reserve int64, crystals int32, cultivation int32) {
	clamped := ClampVipLevel(vip)
	if clamped <= 0 {
		return 0, 0, 0
	}
	v := int32(clamped)
	return int64(v) * 50000, v * 20, v * 2000
}

// VipTongbaoReward 返回指定 VIP 等级每日通宝神符奖励
func VipTongbaoReward(vip int8) int32 {
	clamped := ClampVipLevel(vip)
	if clamped <= 0 {
		return 0
	}
	return int32(clamped) * 5000
}

// VipOfflineRewards 计算指定等级、VIP 等级与离线分钟数对应的补偿经验与储备金
func VipOfflineRewards(level, vip int8, minutes int32) (exp int64, reserve int64) {
	clamped := ClampVipLevel(vip)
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

// AccrueOfflineMinutes 在角色登录时按距上次存档的间隔累计离线补偿时长（幂等防重算）
func (p *Player) AccrueOfflineMinutes(now time.Time) int32 {
	if p == nil {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.LastSaveTime <= 0 {
		return 0
	}
	nowUnix := now.Unix()
	lastSaveSec := p.LastSaveTime / 1000
	if lastSaveSec <= 0 || lastSaveSec <= p.VipPrivilege.LastOfflineCalcAt {
		return 0
	}
	elapsedMin64 := (now.UnixMilli() - p.LastSaveTime) / 60000
	if elapsedMin64 < int64(vipOfflineMinMinutes) {
		return 0
	}
	if elapsedMin64 > int64(vipOfflineMaxMinutes) {
		elapsedMin64 = int64(vipOfflineMaxMinutes)
	}
	prev := p.VipPrivilege.OfflinePendingMinutes
	next := prev + int32(elapsedMin64)
	if next > vipOfflineMaxMinutes {
		next = vipOfflineMaxMinutes
	}
	p.VipPrivilege.OfflinePendingMinutes = next
	p.VipPrivilege.LastOfflineCalcAt = nowUnix
	return next - prev
}

func (s *GameSession) effectiveVipLevel() int8 {
	if s == nil {
		return 0
	}
	var vip int8
	if s.player != nil {
		s.player.mu.RLock()
		vip = ClampVipLevel(s.player.VipLevel)
		s.player.mu.RUnlock()
	}
	if vip == 0 && s.vipLevel > 0 {
		vip = ClampVipLevel(s.vipLevel)
	}
	return vip
}

func vipTodayKey(now time.Time) string {
	return now.Format("2006-01-02")
}

func (p *Player) syncVipTrumpetDay(today string) {
	if p.VipPrivilege.TrumpetDate != today {
		p.VipPrivilege.TrumpetDate = today
		p.VipPrivilege.TrumpetUsed = 0
	}
}

func (s *GameSession) requireVipMember(featureName string) (int8, bool) {
	vip := s.effectiveVipLevel()
	if vip <= 0 {
		msg := fmt.Sprintf("【%s】需要 VIP1 及以上特权才能使用。", featureName)
		s.refreshActiveVipViewInPlace()
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return 0, false
	}
	return vip, true
}

func (s *GameSession) refreshActiveVipViewInPlace() {
	if s.player == nil || !s.vipUI.pageOpen {
		return
	}
	switch s.vipUI.subView {
	case vipSubViewMain:
		s.refreshVipMainStatusInPlace()
	case vipSubViewTrumpet:
		s.refreshVipTrumpetInPlace()
	case vipSubViewDesc, vipSubViewOffline, vipSubViewTongbao, vipSubViewWelfare:
		title, bodyText, actionLabel := s.buildVipSubPageContent(s.vipUI.subView)
		s.refreshVipSubPageInPlace(title, bodyText, actionLabel)
	default:
		s.refreshVipMainStatusInPlace()
	}
}

// OpenVipPanel 打开 VIP 特权主面板（Form 322，菜单 322000）
func (s *GameSession) OpenVipPanel() {
	if s == nil || s.player == nil {
		return
	}
	if s.battle != nil && s.battle.active {
		s.SendFloatingNotice("战斗中无法打开 VIP 特权面板")
		return
	}
	s.closeMutuallyExclusivePanels()
	s.vipUI.pendingDialog = vipDialogNone
	s.vipUI.pageOpen = true
	s.vipUI.subView = vipSubViewMain
	if s.vipUI.lastFocusBtn <= 0 {
		s.vipUI.lastFocusBtn = ui.VipBtnTrumpet
	}
	s.renderVipMainView()
}

func (s *GameSession) closeVipPanel() {
	s.vipUI.close()
	s.vipUI.pendingDialog = vipDialogNone
	s.sendUIFormClose(ui.VipFormID)
}

func (s *GameSession) renderVipMainView() {
	if s.player == nil {
		return
	}
	s.vipUI.pageOpen = true
	s.vipUI.subView = vipSubViewMain
	s.vipUI.trumpetDraft = ""
	if s.vipUI.lastFocusBtn <= 0 {
		s.vipUI.lastFocusBtn = ui.VipBtnTrumpet
	}

	uiBytes := ui.BuildVipMainUI(s.vipUI.lastFocusBtn)
	s.sendUIFormOpen(ui.VipFormID, "322.ui", uiBytes)
	_ = s.SendPacket(ui.VipMainFlagsPacket())
	s.refreshVipMainStatusInPlace()
}

func (s *GameSession) refreshVipMainStatusInPlace() {
	if s.player == nil {
		return
	}
	batch := ui.NewTextBatch().Add(ui.VipFormBase, "VIP特权_@确定_@返回")
	for _, btn := range ui.VipMenuButtons() {
		batch.Add(btn.ID, "0"+btn.Label)
	}
	_ = s.SendPacket(batch.Packet())
}

// openNativeTrumpetForm 刷新 VIP 主界面文本以解除等待锁，并弹出原生千里传音窗体（Form 151）
func (s *GameSession) openNativeTrumpetForm() {
	if s == nil || s.player == nil {
		return
	}
	s.refreshVipMainStatusInPlace()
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
func (s *GameSession) handlePlayerTrumpetChat(rawMessage string) {
	s.mu.Lock()
	if s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		return
	}
	vip := s.effectiveVipLevel()
	if vip <= 0 {
		s.mu.Unlock()
		msg := "【千里传音】需要 VIP1 及以上特权才能使用。"
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return
	}
	s.player.mu.RLock()
	playerMuted := s.player.AccountStatus == 1
	playerName := s.player.Name
	s.player.mu.RUnlock()
	if s.accountStatus == 1 || playerMuted {
		s.mu.Unlock()
		s.SendFloatingNotice("你的账号已被禁言，无法使用千里传音")
		return
	}

	cleaned := sanitizeVipTrumpetText(rawMessage)
	visible := extractTrumpetVisibleText(cleaned)
	if visible == "" {
		s.mu.Unlock()
		s.SendFloatingNotice("请先输入传音内容")
		return
	}
	if utf8.RuneCountInString(visible) > vipTrumpetMaxRunes {
		s.mu.Unlock()
		s.SendFloatingNotice(fmt.Sprintf("传音内容不能超过 %d 个字", vipTrumpetMaxRunes))
		return
	}

	today := vipTodayKey(time.Now())
	quota := VipFreeTrumpetQuota(vip)
	s.player.mu.Lock()
	s.player.syncVipTrumpetDay(today)
	if s.player.VipPrivilege.TrumpetUsed >= quota {
		s.player.mu.Unlock()
		s.mu.Unlock()
		msg := fmt.Sprintf("今日千里传音次数已用尽（%s 每日限 %d 条），请明日再来", FormatVipLabel(vip), quota)
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return
	}
	s.player.VipPrivilege.TrumpetUsed++
	remain := quota - s.player.VipPrivilege.TrumpetUsed
	s.player.mu.Unlock()
	if remain < 0 {
		remain = 0
	}
	_ = s.SavePlayer()
	s.mu.Unlock()

	delivered := OnlinePlayers.BroadcastPlayerTrumpet(playerName, vip, cleaned)
	if delivered == 0 {
		s.SendPlayerTrumpetNotice(playerName, vip, cleaned)
	}
	s.SendFloatingNotice(fmt.Sprintf("发送成功，阁下今日还可以%d次免费千里传音。", remain))
}

func (s *GameSession) renderVipTrumpetView() {
	s.openNativeTrumpetForm()
}

func (s *GameSession) refreshVipTrumpetInPlace() {
	if s.player == nil {
		return
	}
	vip := s.effectiveVipLevel()
	today := vipTodayKey(time.Now())

	s.player.mu.Lock()
	s.player.syncVipTrumpetDay(today)
	used := s.player.VipPrivilege.TrumpetUsed
	s.player.mu.Unlock()

	quota := VipFreeTrumpetQuota(vip)
	remain := quota - used
	if remain < 0 {
		remain = 0
	}

	batch := ui.NewTextBatch().
		Add(ui.VipFormBase, "千里传音_@_@返回").
		Add(ui.VipTrumpetInfoLabel, fmt.Sprintf("9%s 今日剩余传音：%d/%d 条", FormatVipLabel(vip), remain, quota)).
		Add(ui.VipTrumpetInput, s.vipUI.trumpetDraft).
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

func (s *GameSession) handleVipTrumpetTextBatch(pkt *protocol.Packet) {
	if !s.vipUI.pageOpen || s.vipUI.subView != vipSubViewTrumpet || len(pkt.Elements) < 4 {
		return
	}
	batchIdx, okBatch := pkt.GetInteger(1)
	count, okCount := pkt.GetInteger(2)
	if !okBatch || !okCount || batchIdx != 0 || count < 1 {
		return
	}
	if val, ok := pkt.GetString(3); ok {
		s.vipUI.trumpetDraft = val
	}
}

func sanitizeVipTrumpetText(raw string) string {
	s := strings.ReplaceAll(raw, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return strings.TrimSpace(s)
}

func (s *GameSession) submitVipTrumpet() {
	vip, ok := s.requireVipMember("千里传音")
	if !ok {
		return
	}
	s.player.mu.RLock()
	playerMuted := s.player.AccountStatus == 1
	playerName := s.player.Name
	s.player.mu.RUnlock()
	if s.accountStatus == 1 || playerMuted {
		s.refreshVipTrumpetInPlace()
		s.SendFloatingNotice("你的账号已被禁言，无法使用千里传音")
		return
	}
	content := sanitizeVipTrumpetText(s.vipUI.trumpetDraft)
	if content == "" {
		s.refreshVipTrumpetInPlace()
		s.SendFloatingNotice("请先输入传音内容")
		return
	}
	if utf8.RuneCountInString(content) > vipTrumpetMaxRunes {
		s.refreshVipTrumpetInPlace()
		s.SendFloatingNotice(fmt.Sprintf("传音内容不能超过 %d 个字", vipTrumpetMaxRunes))
		return
	}

	today := vipTodayKey(time.Now())
	quota := VipFreeTrumpetQuota(vip)
	s.player.mu.Lock()
	s.player.syncVipTrumpetDay(today)
	if s.player.VipPrivilege.TrumpetUsed >= quota {
		s.player.mu.Unlock()
		msg := fmt.Sprintf("今日千里传音次数已用尽（%s 每日限 %d 条），请明日再来", FormatVipLabel(vip), quota)
		s.refreshVipTrumpetInPlace()
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return
	}
	s.player.VipPrivilege.TrumpetUsed++
	remain := quota - s.player.VipPrivilege.TrumpetUsed
	s.player.mu.Unlock()
	if remain < 0 {
		remain = 0
	}

	delivered := OnlinePlayers.BroadcastPlayerTrumpet(playerName, vip, content)
	if delivered == 0 {
		s.SendPlayerTrumpetNotice(playerName, vip, content)
	}
	s.vipUI.trumpetDraft = ""
	_ = s.SavePlayer()
	s.refreshVipTrumpetInPlace()
	s.SendFloatingNotice(fmt.Sprintf("千里传音已发送（今日剩余 %d/%d 条）", remain, quota))
}

func (s *GameSession) buildVipSubPageContent(subView int8) (title, bodyText, actionLabel string) {
	vip := s.effectiveVipLevel()
	today := vipTodayKey(time.Now())

	s.player.mu.RLock()
	level := s.player.Level
	pending := s.player.VipPrivilege.OfflinePendingMinutes
	tongbao := s.player.Wealth.TongBao
	tongbaoClaimed := s.player.VipPrivilege.TongbaoDate == today
	welfareClaimed := s.player.VipPrivilege.WelfareDate == today
	s.player.mu.RUnlock()

	switch subView {
	case vipSubViewDesc:
		lines := []string{
			fmt.Sprintf("*9当前VIP等级：*6%s", FormatVipLabel(vip)),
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
			fmt.Sprintf("*9当前等级：*6%s  *9角色：*4Lv.%d", FormatVipLabel(vip), level),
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
			fmt.Sprintf("*9当前VIP等级：*6%s", FormatVipLabel(vip)),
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
			fmt.Sprintf("*9当前VIP等级：*6%s", FormatVipLabel(vip)),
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

func (s *GameSession) renderVipSubPage(subView int8, title, bodyText, actionLabel string) {
	if s.player == nil {
		return
	}
	s.vipUI.pageOpen = true
	s.vipUI.subView = subView
	uiBytes := ui.BuildVipSubPageUI(bodyText, actionLabel)
	s.sendUIFormOpen(ui.VipFormID, "322.ui", uiBytes)
	_ = s.SendPacket(ui.VipSubPageFlagsPacket(actionLabel != ""))
	s.refreshVipSubPageInPlace(title, bodyText, actionLabel)
}

func (s *GameSession) refreshVipSubPageInPlace(title, bodyText, actionLabel string) {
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

func (s *GameSession) renderVipDescView() {
	title, bodyText, actionLabel := s.buildVipSubPageContent(vipSubViewDesc)
	s.renderVipSubPage(vipSubViewDesc, title, bodyText, actionLabel)
}

func (s *GameSession) renderVipOfflineView() {
	title, bodyText, actionLabel := s.buildVipSubPageContent(vipSubViewOffline)
	s.renderVipSubPage(vipSubViewOffline, title, bodyText, actionLabel)
}

func (s *GameSession) claimVipOfflineReward() {
	vip, ok := s.requireVipMember("离线补偿")
	if !ok {
		return
	}
	s.player.mu.Lock()
	pending := s.player.VipPrivilege.OfflinePendingMinutes
	if pending < vipOfflineMinMinutes {
		s.player.mu.Unlock()
		s.refreshActiveVipViewInPlace()
		s.SendFloatingNotice("暂无可领取的离线补偿（需满 10 分钟）")
		return
	}
	level := s.player.Level
	s.player.VipPrivilege.OfflinePendingMinutes = 0
	s.player.mu.Unlock()

	exp, reserve := VipOfflineRewards(level, vip, pending)
	s.player.AddExp(exp)
	s.player.AddReserveCoins(reserve)
	s.SyncExperience()
	s.SyncWealth()
	_ = s.SavePlayer()
	s.renderVipOfflineView()
	s.SendNotice(fmt.Sprintf("领取离线补偿（%d分钟）：获得经验 %d、储备金 %d", pending, exp, reserve))
}

func (s *GameSession) renderVipTongbaoView() {
	title, bodyText, actionLabel := s.buildVipSubPageContent(vipSubViewTongbao)
	s.renderVipSubPage(vipSubViewTongbao, title, bodyText, actionLabel)
}

func (s *GameSession) claimVipTongbaoReward() {
	vip, ok := s.requireVipMember("通宝神符")
	if !ok {
		return
	}
	today := vipTodayKey(time.Now())
	reward := VipTongbaoReward(vip)

	s.player.mu.Lock()
	if s.player.VipPrivilege.TongbaoDate == today {
		s.player.mu.Unlock()
		s.refreshActiveVipViewInPlace()
		s.SendFloatingNotice("今日通宝神符已领取")
		return
	}
	s.player.VipPrivilege.TongbaoDate = today
	s.player.Wealth.TongBao += reward
	s.player.mu.Unlock()

	s.SyncWealth()
	_ = s.SavePlayer()
	s.renderVipTongbaoView()
	s.SendNotice(fmt.Sprintf("领取通宝神符：获得通宝 %d", reward))
}

func (s *GameSession) renderVipWelfareView() {
	title, bodyText, actionLabel := s.buildVipSubPageContent(vipSubViewWelfare)
	s.renderVipSubPage(vipSubViewWelfare, title, bodyText, actionLabel)
}

func (s *GameSession) claimVipWelfareReward() {
	vip, ok := s.requireVipMember("VIP福利")
	if !ok {
		return
	}
	today := vipTodayKey(time.Now())
	reserve, crystals, cultivation := VipWelfareRewards(vip)

	s.player.mu.Lock()
	if s.player.VipPrivilege.WelfareDate == today {
		s.player.mu.Unlock()
		s.refreshActiveVipViewInPlace()
		s.SendFloatingNotice("今日 VIP 福利已领取")
		return
	}
	s.player.VipPrivilege.WelfareDate = today
	s.player.Wealth.Cultivation += cultivation
	s.player.mu.Unlock()

	s.player.AddReserveCoins(reserve)
	s.player.AddCrystals(crystals)
	s.SyncWealth()
	_ = s.SavePlayer()
	s.renderVipWelfareView()
	s.SendNotice(fmt.Sprintf("领取 %s 每日福利：储备金 %d、仙晶 %d、修为 %d", FormatVipLabel(vip), reserve, crystals, cultivation))
}

func (s *GameSession) handleVipSoftLeft() {
	today := vipTodayKey(time.Now())
	switch s.vipUI.subView {
	case vipSubViewOffline:
		s.player.mu.RLock()
		claimable := s.player.VipPrivilege.OfflinePendingMinutes >= vipOfflineMinMinutes
		s.player.mu.RUnlock()
		if claimable {
			s.claimVipOfflineReward()
			return
		}
	case vipSubViewTongbao:
		s.player.mu.RLock()
		claimable := s.player.VipPrivilege.TongbaoDate != today
		s.player.mu.RUnlock()
		if claimable {
			s.claimVipTongbaoReward()
			return
		}
	case vipSubViewWelfare:
		s.player.mu.RLock()
		claimable := s.player.VipPrivilege.WelfareDate != today
		s.player.mu.RUnlock()
		if claimable {
			s.claimVipWelfareReward()
			return
		}
	}
	s.refreshActiveVipViewInPlace()
}

func (s *GameSession) resetOtherTaskDialogsForVip() {
	s.clearAllPendingNPCDialogs()
}

func (s *GameSession) openVipEquipMenu() {
	s.closeVipPanel()
	s.resetOtherTaskDialogsForVip()
	s.vipUI.pendingDialog = vipDialogEquip

	s.sendTaskDialogPacket(0, 0, 1, "【VIP装备养成】请选择要办理的业务：")
	s.sendTaskDialogPacket(0, 1, 2, "装备锻造")
	s.sendTaskDialogPacket(0, 2, 2, "装备升级与打孔")
	s.sendTaskDialogPacket(0, 3, 2, "装备融合")
	s.sendTaskDialogPacket(0, 4, 2, "装备追加")
	s.sendTaskDialogPacket(0, 5, 2, "材料合成与分解")
	s.sendTaskDialogPacket(0, 6, 2, "返回VIP特权")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) openVipFabaoMenu() {
	s.closeVipPanel()
	s.resetOtherTaskDialogsForVip()
	s.vipUI.pendingDialog = vipDialogFabao

	s.sendTaskDialogPacket(0, 0, 1, "【VIP法宝养成】请选择要进入的功能：")
	s.sendTaskDialogPacket(0, 1, 2, "人物魔魂")
	s.sendTaskDialogPacket(0, 2, 2, "猎魔抽取")
	s.sendTaskDialogPacket(0, 3, 2, "人物武魂")
	s.sendTaskDialogPacket(0, 4, 2, "返回VIP特权")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) openVipShopMenu() {
	s.closeVipPanel()
	s.resetOtherTaskDialogsForVip()
	s.vipUI.pendingDialog = vipDialogShop

	s.sendTaskDialogPacket(0, 0, 1, "【VIP随身商店】请选择要打开的商铺：")
	s.sendTaskDialogPacket(0, 1, 2, "仙晶商城")
	s.sendTaskDialogPacket(0, 2, 2, "贵宾补给")
	s.sendTaskDialogPacket(0, 3, 2, "杂货铺")
	s.sendTaskDialogPacket(0, 4, 2, "兑换商店")
	s.sendTaskDialogPacket(0, 5, 2, "返回VIP特权")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) handleVipTaskDialog(idxTask int8) {
	dialog := s.vipUI.pendingDialog
	s.vipUI.pendingDialog = vipDialogNone

	if s.battle != nil && s.battle.active {
		s.SendFloatingNotice("战斗中无法使用 VIP 特权功能")
		return
	}

	switch dialog {
	case vipDialogEquip:
		if idxTask == 6 {
			s.OpenVipPanel()
			return
		}
		if idxTask >= 1 && idxTask <= 5 {
			if _, ok := s.requireVipMember("装备养成"); !ok {
				return
			}
		}
		switch idxTask {
		case 1:
			s.OpenEquipCraftMenu(npc.EquipCraftNPCID)
		case 2:
			npcDef, _ := npc.GetNPC(70038)
			s.OpenForgeWorkshop(npcDef)
		case 3:
			npcDef, _ := npc.GetNPC(70038)
			s.OpenForgeFuseWorkshop(npcDef)
		case 4:
			s.OpenEquipAppendPanel(70038)
		case 5:
			s.OpenMaterialSynthMenu(70035)
		}
	case vipDialogFabao:
		if idxTask == 4 {
			s.OpenVipPanel()
			return
		}
		if idxTask >= 1 && idxTask <= 3 {
			if _, ok := s.requireVipMember("法宝养成"); !ok {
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
		}
	case vipDialogShop:
		if idxTask == 5 {
			s.OpenVipPanel()
			return
		}
		var shopNPCID int32
		var shopLabel string
		switch idxTask {
		case 1:
			shopNPCID, shopLabel = npc.CrystalMallNPCID, "仙晶商城"
		case 2:
			shopNPCID, shopLabel = 70012, "贵宾补给"
		case 3:
			shopNPCID, shopLabel = 70037, "杂货铺"
		case 4:
			shopNPCID, shopLabel = 70034, "兑换商店"
		default:
			return
		}
		if _, ok := s.requireVipMember("随身商店"); !ok {
			return
		}
		s.vipUI.remoteShopNPCID = shopNPCID
		if err := npc.DispatchClickRemote(s, shopNPCID, 1); err != nil {
			log.Printf("[vip] 玩家 %s 打开%s失败: %v", s.player.Name, shopLabel, err)
			s.SendFloatingNotice(fmt.Sprintf("打开%s失败，请稍后重试", shopLabel))
		}
	}
}

func (s *GameSession) handleVipUIForm(pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.player == nil || subCmd != 2 || !s.vipUI.pageOpen {
		return
	}
	if s.battle != nil && s.battle.active {
		s.closeVipPanel()
		s.SendFloatingNotice("战斗中无法操作 VIP 特权面板")
		return
	}
	if resourceID == ui.VipSoftRight {
		if s.vipUI.subView != vipSubViewMain {
			s.renderVipMainView()
		} else {
			s.closeVipPanel()
		}
		return
	}
	if resourceID == ui.VipSoftLeft {
		s.handleVipSoftLeft()
		return
	}

	if s.vipUI.subView == vipSubViewTrumpet {
		if resourceID == ui.VipTrumpetActionTable {
			switch extractVipTrumpetAction(pkt, extra) {
			case ui.VipTrumpetActionSend:
				s.submitVipTrumpet()
			case ui.VipTrumpetActionBack:
				s.renderVipMainView()
			default:
				s.refreshVipTrumpetInPlace()
			}
		} else {
			s.refreshVipTrumpetInPlace()
		}
		return
	}

	if s.vipUI.subView != vipSubViewMain {
		if resourceID == ui.VipSubActionBtn {
			switch s.vipUI.subView {
			case vipSubViewOffline:
				s.claimVipOfflineReward()
			case vipSubViewTongbao:
				s.claimVipTongbaoReward()
			case vipSubViewWelfare:
				s.claimVipWelfareReward()
			default:
				s.refreshActiveVipViewInPlace()
			}
			return
		}
		s.refreshActiveVipViewInPlace()
		return
	}

	switch resourceID {
	case ui.VipBtnTrumpet:
		s.vipUI.lastFocusBtn = resourceID
		if _, ok := s.requireVipMember("千里传音"); ok {
			s.openNativeTrumpetForm()
		}
	case ui.VipBtnEquip:
		s.vipUI.lastFocusBtn = resourceID
		if _, ok := s.requireVipMember("装备养成"); ok {
			s.openVipEquipMenu()
		}
	case ui.VipBtnFabao:
		s.vipUI.lastFocusBtn = resourceID
		if _, ok := s.requireVipMember("法宝养成"); ok {
			s.openVipFabaoMenu()
		}
	case ui.VipBtnWing:
		s.vipUI.lastFocusBtn = resourceID
		if _, ok := s.requireVipMember("羽翼养成"); ok {
			s.closeVipPanel()
			s.OpenWingExpertMenu(70013)
		}
	case ui.VipBtnShop:
		s.vipUI.lastFocusBtn = resourceID
		if _, ok := s.requireVipMember("随身商店"); ok {
			s.openVipShopMenu()
		}
	case ui.VipBtnConsign:
		s.vipUI.lastFocusBtn = resourceID
		if _, ok := s.requireVipMember("随身寄售"); ok {
			s.closeVipPanel()
			s.vipUI.remoteShopNPCID = 70020
			if err := npc.DispatchClickRemote(s, 70020, 1); err != nil {
				log.Printf("[vip] 玩家 %s 打开随身寄售失败: %v", s.player.Name, err)
				s.SendFloatingNotice("随身寄售暂不可用，请稍后重试")
			}
		}
	case ui.VipBtnDesc:
		s.vipUI.lastFocusBtn = resourceID
		s.renderVipDescView()
	case ui.VipBtnStorage:
		s.vipUI.lastFocusBtn = resourceID
		if _, ok := s.requireVipMember("随身仓库"); ok {
			s.closeVipPanel()
			s.openNativeWarehouseForm()
		}
	case ui.VipBtnOffline:
		s.vipUI.lastFocusBtn = resourceID
		if _, ok := s.requireVipMember("离线补偿"); ok {
			s.renderVipOfflineView()
		}
	case ui.VipBtnTongbao:
		s.vipUI.lastFocusBtn = resourceID
		if _, ok := s.requireVipMember("通宝神符"); ok {
			s.renderVipTongbaoView()
		}
	case ui.VipBtnWelfare:
		s.vipUI.lastFocusBtn = resourceID
		if _, ok := s.requireVipMember("VIP福利"); ok {
			s.renderVipWelfareView()
		}
	default:
		s.refreshActiveVipViewInPlace()
	}
}
