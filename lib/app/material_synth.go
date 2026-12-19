package app

import (
	"fmt"
	"math/rand"
	"sort"
	"time"

	"tw_wind/config"
	"tw_wind/lib/npc"
	"tw_wind/lib/protocol"
)

var _ npc.MaterialSynthBridge = (*GameSession)(nil)

// MaterialSynthStepInterval 批量合成每轮间隔，确保先展示结果弹窗再露出下一轮进度条
var MaterialSynthStepInterval = 2 * time.Second

// MaterialSynthUnlockDelay 末尾结果下发后延迟解锁合成面板的时长
// 客户端收到末尾结果 1000ms 后弹结束提示，延后至 1100ms 再解锁避免提示被覆盖
var MaterialSynthUnlockDelay = 1100 * time.Millisecond

// MaterialSynthRollFunc 材料合成成功率随机钩子（0 至 99）
var MaterialSynthRollFunc func() int

const (
	synthDialogNone     int8 = 0
	synthDialogMain     int8 = 1
	synthDialogHelp     int8 = 2
	synthDialogExchange int8 = 3

	materialSynthFormID      int32 = 51
	materialSynthToastFormID int32 = 50
	materialSynthOpenSubCmd  int16 = 186
	materialSynthModeSynth   int16 = 0
	materialSynthModeDecomp  int16 = 1

	synthSubCmdNormal int8 = 1
	synthSubCmdCancel int8 = 2
	synthSubCmdResult int8 = 3
	synthSubCmdUnlock int8 = 4
	synthSubCmdFull   int8 = 5
	synthSubCmdBind   int8 = 6
	synthSubCmdDecomp int8 = 7
	synthSubCmdClear  int8 = 9
)

type materialSynthExchangeOption struct {
	idx           int8
	label         string
	templateID    int32
	name          string
	count         int32
	isMaterialBag bool
	isBind        bool
	cost          int64
}

var materialSynthExchangeOptions = []materialSynthExchangeOption{
	{
		idx:           1,
		label:         "5000 储备金/银两兑换 一等纯银 x10（材料背包）",
		templateID:    config.MaterialSilverTier1ID,
		name:          "一等纯银",
		count:         10,
		isMaterialBag: true,
		isBind:        false,
		cost:          5000,
	},
	{
		idx:           2,
		label:         "5000 储备金/银两兑换 一等玄铁 x10（材料背包）",
		templateID:    config.MaterialIronTier1ID,
		name:          "一等玄铁",
		count:         10,
		isMaterialBag: true,
		isBind:        false,
		cost:          5000,
	},
	{
		idx:           3,
		label:         "5000 储备金/银两兑换 一等灵木 x10（材料背包）",
		templateID:    config.MaterialWoodTier1ID,
		name:          "一等灵木",
		count:         10,
		isMaterialBag: true,
		isBind:        false,
		cost:          5000,
	},
	{
		idx:           4,
		label:         "5000 储备金/银两兑换 绑定一等攻击石 x5（测试绑定合成）",
		templateID:    config.GemPhysAtkLevel1ID,
		name:          "一等攻击石",
		count:         5,
		isMaterialBag: false,
		isBind:        true,
		cost:          5000,
	},
	{
		idx:           5,
		label:         "5000 储备金/银两兑换 绑定一等法攻石 x5（测试绑定合成）",
		templateID:    config.GemMagAtkLevel1ID,
		name:          "一等法攻石",
		count:         5,
		isMaterialBag: false,
		isBind:        true,
		cost:          5000,
	},
}

func rollMaterialSynthChance() int {
	if MaterialSynthRollFunc != nil {
		return MaterialSynthRollFunc()
	}
	return rand.Intn(100)
}

func (s *GameSession) resetSynthCancelChannel() chan struct{} {
	s.synthUI.cancelMu.Lock()
	defer s.synthUI.cancelMu.Unlock()
	if s.synthUI.cancelCh != nil {
		close(s.synthUI.cancelCh)
	}
	ch := make(chan struct{})
	s.synthUI.cancelCh = ch
	return ch
}

func (s *GameSession) cancelPendingSynth() {
	s.synthUI.cancelMu.Lock()
	defer s.synthUI.cancelMu.Unlock()
	if s.synthUI.cancelCh != nil {
		close(s.synthUI.cancelCh)
		s.synthUI.cancelCh = nil
	}
}

// OpenMaterialSynthMenu 打开材料合成宗师 Form 6 主菜单
func (s *GameSession) OpenMaterialSynthMenu(npcID int32) {
	if s == nil || s.player == nil {
		return
	}
	s.synthUI.pendingBatchConsumableID = 0
	s.warehouseUI.reset()
	s.wingExpertUI.pendingDialog = wingExpertDialogNone
	s.equipCraftUI.pendingDialog = equipCraftDialogNone
	s.equipAppendUI.clearPendingDialog()
	s.forgeUI.pendingDialog = forgeDialogNone
	s.clearSilverFallbackConfirm()
	s.synthUI.pendingDialog = synthDialogMain
	s.synthUI.pendingNPCID = npcID

	s.sendTaskDialogPacket(0, 0, 1, "所谓一生二，二生三，三生万物。理解这个道理，就可逆而行之，令万物化一。")
	s.sendTaskDialogPacket(0, 1, 2, "我想合成物品。")
	s.sendTaskDialogPacket(0, 2, 2, "我想快速合成物品。")
	s.sendTaskDialogPacket(0, 3, 2, "什么是合成物品？")
	s.sendTaskDialogPacket(0, 4, 2, "我要兑换材料。")
	s.sendTaskDialogPacket(0, 5, 2, "我要分解材料。")
	s.sendTaskDialogPacket(0, 6, 2, "再见。")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) openMaterialSynthHelpMenu() {
	if s == nil || s.player == nil {
		return
	}
	s.synthUI.pendingBatchConsumableID = 0
	s.synthUI.pendingDialog = synthDialogHelp

	s.sendTaskDialogPacket(0, 0, 1, "放入 3/4/5 个同等级材料或灵石合成更高一等，成功率分别为 60%/80%/100%；随身背包灵石可由 1~8 等逐级合成至 9 等，材料背包普通材料可由 1~6 等合成至 7 等，青铜可由 1~5 等合成至 6 等，且均支持高阶材料 1 拆 3 分解为低一等材料。")
	s.sendTaskDialogPacket(0, 1, 2, "返回上一页")
	s.sendTaskDialogPacket(0, 2, 2, "再见。")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) openMaterialSynthExchangeMenu() {
	if s == nil || s.player == nil {
		return
	}
	s.synthUI.pendingBatchConsumableID = 0
	s.synthUI.pendingDialog = synthDialogExchange

	s.sendTaskDialogPacket(0, 0, 1, "请选择需要兑换的打造材料或绑定灵石（优先扣除储备金，不足时可确认使用银两补足）：")
	for _, opt := range materialSynthExchangeOptions {
		s.sendTaskDialogPacket(0, opt.idx, 2, opt.label)
	}
	s.sendTaskDialogPacket(0, 6, 2, "返回上一页")
	s.sendTaskDialogPacket(0, 7, 2, "再见。")
	s.sendTaskDialogPacket(0, 0, 100, "")
}

func (s *GameSession) handleMaterialSynthDialog(idxTask int8, _ string) {
	if s == nil || s.player == nil {
		return
	}
	state := s.synthUI.pendingDialog
	switch state {
	case synthDialogMain:
		switch idxTask {
		case 1:
			s.synthUI.quickMode = false
			s.synthUI.pendingDialog = synthDialogNone
			s.sendOpenMaterialSynthForm(materialSynthModeSynth)
		case 2:
			s.synthUI.quickMode = true
			s.synthUI.pendingDialog = synthDialogNone
			s.sendOpenMaterialSynthForm(materialSynthModeSynth)
		case 3:
			s.openMaterialSynthHelpMenu()
		case 4:
			s.openMaterialSynthExchangeMenu()
		case 5:
			s.synthUI.quickMode = false
			s.synthUI.pendingDialog = synthDialogNone
			s.sendOpenMaterialSynthForm(materialSynthModeDecomp)
		default:
			s.synthUI.pendingDialog = synthDialogNone
		}

	case synthDialogHelp:
		if idxTask == 1 {
			s.OpenMaterialSynthMenu(s.synthUI.pendingNPCID)
			return
		}
		s.synthUI.pendingDialog = synthDialogNone

	case synthDialogExchange:
		switch idxTask {
		case 1, 2, 3, 4, 5:
			s.handleMaterialSynthExchange(idxTask)
		case 6:
			s.OpenMaterialSynthMenu(s.synthUI.pendingNPCID)
		default:
			s.synthUI.pendingDialog = synthDialogNone
		}

	default:
		s.synthUI.pendingDialog = synthDialogNone
	}
}

func (s *GameSession) handleMaterialSynthExchange(idxTask int8) {
	var target *materialSynthExchangeOption
	for i := range materialSynthExchangeOptions {
		if materialSynthExchangeOptions[i].idx == idxTask {
			target = &materialSynthExchangeOptions[i]
			break
		}
	}
	if target == nil {
		s.synthUI.pendingDialog = synthDialogNone
		return
	}

	if !s.player.CanFitSynthOutput(target.templateID, target.isMaterialBag, target.count, target.isBind) {
		if target.isMaterialBag {
			s.SendNotice("材料背包空间不足，无法兑换该材料")
		} else {
			s.SendNotice("随身背包空间不足，无法兑换该物品")
		}
		s.openMaterialSynthExchangeMenu()
		return
	}

	actionKey := fmt.Sprintf("synth:exchange:%d", target.idx)
	usedReserve, usedSilver, coinOK := s.trySpendCoins(actionKey, target.cost, fmt.Sprintf("兑换 %s x%d", target.name, target.count))
	if !coinOK {
		s.openMaterialSynthExchangeMenu()
		return
	}

	var (
		synced []ConsumableSlotSync
		err    error
	)
	if target.isMaterialBag {
		synced, err = s.player.AddMaterialStack(target.templateID, target.name, target.count, target.isBind)
	} else {
		synced, err = s.player.AddBagStackWithBind(target.templateID, target.name, target.count, target.isBind)
	}
	if err != nil {
		s.player.RefundCoins(usedReserve, usedSilver)
		s.SendNotice(err.Error())
		s.openMaterialSynthExchangeMenu()
		return
	}

	for _, entry := range synced {
		s.sendItemSyncPacket(entry.Item, 0, entry.GridSlot)
	}
	s.SyncWealth()
	s.SyncVitals()
	_ = s.SavePlayer()

	bindPrefix := ""
	if target.isBind {
		bindPrefix = "绑定"
	}
	s.SendNotice(fmt.Sprintf("兑换成功！获得【%s%s】x%d（%s）", bindPrefix, target.name, target.count, formatCoinSpendDesc(usedReserve, usedSilver)))
	s.openMaterialSynthExchangeMenu()
}

// sendOpenMaterialSynthForm 下发 OpCode 1010 SubCmd 186 打开 Form 51 合成/分解界面
func (s *GameSession) sendOpenMaterialSynthForm(mode int16) {
	pkt := protocol.NewPacket(protocol.OpCameraAnchor)
	pkt.AddInt(0)
	pkt.AddInt(0)
	pkt.AddShort(0)
	pkt.AddShort(mode)
	pkt.AddShort(0)
	pkt.AddInt(materialSynthFormID)
	pkt.AddShort(materialSynthOpenSubCmd)
	_ = s.SendPacket(pkt)
}

// sendSynthPacket 下发 OpCode 1520 单字节控制包（客户端按 TagByte 解析）
func (s *GameSession) sendSynthPacket(subCmd int8) {
	pkt := protocol.NewPacket(protocol.OpMaterialSynth)
	pkt.AddByte(subCmd)
	_ = s.SendPacket(pkt)
}

// sendSynthResultPacket 下发 OpCode 1520 SubCmd 3 单次合成结果
func (s *GameSession) sendSynthResultPacket(isLast bool, success bool) {
	lastShort := int16(0)
	if isLast {
		lastShort = 1
	}
	successByte := int8(0)
	if success {
		successByte = 1
	}
	pkt := protocol.NewPacket(protocol.OpMaterialSynth)
	pkt.AddByte(synthSubCmdResult)
	pkt.AddShort(lastShort)
	pkt.AddByte(successByte)
	_ = s.SendPacket(pkt)
}

func (s *GameSession) sendInventoryRemovePacket(instanceID int64) {
	pkt := protocol.NewPacket(protocol.OpInventoryAction)
	pkt.AddShort(3)
	pkt.AddInt(int32(instanceID))
	_ = s.SendPacket(pkt)
}

// handleMaterialSynth 处理材料合成与分解协议（OpCode 1520）
func (s *GameSession) handleMaterialSynth(pkt *protocol.Packet) {
	if s == nil || pkt == nil || len(pkt.Elements) == 0 {
		return
	}

	subCmdVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	subCmd := int8(subCmdVal)

	if subCmd == synthSubCmdCancel {
		s.cancelPendingSynth()
		s.mu.Lock()
		ready := s.stage == StageInWorld && s.player != nil
		s.mu.Unlock()
		if ready {
			s.sendSynthPacket(synthSubCmdCancel)
		}
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stage != StageInWorld || s.player == nil {
		return
	}

	switch subCmd {
	case synthSubCmdNormal, synthSubCmdBind:
		s.handleMaterialSynthCraft(pkt, subCmd == synthSubCmdBind)
	case synthSubCmdDecomp:
		s.handleMaterialDecomp(pkt)
	}
}

func (s *GameSession) handleMaterialSynthCraft(pkt *protocol.Packet, bindOnly bool) {
	itemUID, okUID := pkt.GetInteger(1)
	baseCountVal, okBase := pkt.GetInteger(2)
	batchCountVal, okBatch := pkt.GetInteger(3)
	if !okUID || !okBase || !okBatch {
		s.sendSynthPacket(synthSubCmdUnlock)
		s.SendNotice("材料数量不足！")
		return
	}

	rate, okRate := config.SynthSuccessRate(int16(baseCountVal))
	if !okRate || batchCountVal <= 0 {
		s.sendSynthPacket(synthSubCmdUnlock)
		s.SendNotice("材料数量不足！")
		return
	}

	srcItem, srcIsMatBag, _, found := s.player.FindSynthSourceItem(itemUID)
	if !found || srcItem == nil {
		s.sendSynthPacket(synthSubCmdUnlock)
		s.SendNotice("未找到可合成的材料")
		return
	}
	if srcItem.IsBind != bindOnly {
		s.sendSynthPacket(synthSubCmdUnlock)
		s.SendNotice("材料绑定状态不匹配，请切换对应标签页后再试")
		return
	}

	srcTemplateID := srcItem.TemplateID
	nextID, nextName, expectedMatBag, okNext := config.GetSynthNextTemplate(srcTemplateID)
	if !okNext {
		s.sendSynthPacket(synthSubCmdUnlock)
		s.SendNotice("该材料已达最高等级，无法继续合成")
		return
	}
	if expectedMatBag != srcIsMatBag {
		s.sendSynthPacket(synthSubCmdUnlock)
		s.SendNotice("该物品所在背包不支持此合成操作")
		return
	}

	baseCount := int32(baseCountVal)
	avail := s.player.CountSynthMaterials(srcTemplateID, srcIsMatBag, bindOnly)
	maxAttempts := int(avail / baseCount)
	if maxAttempts <= 0 {
		s.sendSynthPacket(synthSubCmdUnlock)
		s.SendNotice("材料数量不足！")
		return
	}

	attempts := int(batchCountVal)
	if attempts > maxAttempts {
		attempts = maxAttempts
	}

	if !canFitSynthAfterConsume(s.player, itemUID, srcTemplateID, nextID, srcIsMatBag, bindOnly, baseCount, 1) {
		s.sendSynthPacket(synthSubCmdFull)
		s.SendNotice("背包已满，无法合成")
		return
	}

	stepInterval := MaterialSynthStepInterval
	unlockDelay := MaterialSynthUnlockDelay
	cancelCh := s.resetSynthCancelChannel()

	if s.synthUI.quickMode {
		s.executeQuickMaterialSynth(cancelCh, itemUID, srcTemplateID, nextID, nextName, srcIsMatBag, bindOnly, baseCount, rate, attempts)
		return
	}

	if stepInterval <= 0 {
		doneCount := 0
		stoppedByFull := false
		cancelled := false
		for i := 0; i < attempts; i++ {
			done, full, cancel := s.executeSingleSynthStep(cancelCh, itemUID, srcTemplateID, nextID, nextName, srcIsMatBag, bindOnly, baseCount, rate, i == attempts-1)
			if done {
				doneCount++
			}
			if full {
				stoppedByFull = true
				break
			}
			if cancel || !done {
				cancelled = true
				break
			}
		}
		if stoppedByFull || cancelled || doneCount == 0 {
			return
		}
		if unlockDelay <= 0 {
			s.sendSynthPacket(synthSubCmdUnlock)
			return
		}
		time.AfterFunc(unlockDelay, func() {
			if isSynthCancelled(cancelCh) || s.isClosed() {
				return
			}
			s.sendSynthPacket(synthSubCmdUnlock)
		})
		return
	}

	go s.runMaterialSynthBatch(cancelCh, stepInterval, unlockDelay, itemUID, srcTemplateID, nextID, nextName, srcIsMatBag, bindOnly, baseCount, rate, attempts)
}

func isSynthCancelled(cancelCh <-chan struct{}) bool {
	if cancelCh == nil {
		return false
	}
	select {
	case <-cancelCh:
		return true
	default:
		return false
	}
}

func (s *GameSession) waitSynthDelay(d time.Duration, cancelCh <-chan struct{}) bool {
	if isSynthCancelled(cancelCh) || s.isClosed() {
		return false
	}
	if d <= 0 {
		return true
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-cancelCh:
		return false
	case <-timer.C:
		return !s.isClosed()
	}
}

// executeQuickMaterialSynth 快速合成模式下一次结算全部轮次并弹出汇总提示
func (s *GameSession) executeQuickMaterialSynth(cancelCh <-chan struct{}, itemUID int64, srcTemplateID, nextID int32, nextName string, srcIsMatBag, bindOnly bool, baseCount int32, rate, attempts int) {
	if isSynthCancelled(cancelCh) || s.isClosed() || s.stage != StageInWorld || s.player == nil {
		return
	}

	successCount := 0
	failCount := 0
	stoppedByFull := false

	removedOrder := make([]int64, 0, attempts)
	removedSet := make(map[int64]bool)
	syncOrder := make([]int64, 0, attempts+2)
	syncMap := make(map[int64]ConsumableSlotSync)

	recordRemoved := func(id int64) {
		if !removedSet[id] {
			removedSet[id] = true
			removedOrder = append(removedOrder, id)
		}
		delete(syncMap, id)
	}
	recordSync := func(entry ConsumableSlotSync) {
		if entry.Item == nil {
			return
		}
		id := entry.Item.InstanceID
		delete(removedSet, id)
		if _, exists := syncMap[id]; !exists {
			syncOrder = append(syncOrder, id)
		}
		syncMap[id] = entry
	}

	for i := 0; i < attempts; i++ {
		if !canFitSynthAfterConsume(s.player, itemUID, srcTemplateID, nextID, srcIsMatBag, bindOnly, baseCount, 1) {
			stoppedByFull = true
			break
		}
		removedIDs, updatedSrc, err := s.player.ConsumeSynthMaterials(itemUID, srcTemplateID, srcIsMatBag, bindOnly, baseCount)
		if err != nil {
			break
		}
		for _, rmID := range removedIDs {
			recordRemoved(rmID)
		}
		for _, entry := range updatedSrc {
			recordSync(entry)
		}

		if rollMaterialSynthChance() < rate {
			var (
				addedOut []ConsumableSlotSync
				addErr   error
			)
			if srcIsMatBag {
				addedOut, addErr = s.player.AddMaterialStack(nextID, nextName, 1, bindOnly)
			} else {
				addedOut, addErr = s.player.AddBagStackWithBind(nextID, nextName, 1, bindOnly)
			}
			if addErr != nil {
				var refundOut []ConsumableSlotSync
				if srcIsMatBag {
					refundOut, _ = s.player.AddMaterialStack(srcTemplateID, "", baseCount, bindOnly)
				} else {
					refundOut, _ = s.player.AddBagStackWithBind(srcTemplateID, "", baseCount, bindOnly)
				}
				for _, entry := range refundOut {
					recordSync(entry)
				}
				stoppedByFull = true
				break
			}
			for _, entry := range addedOut {
				recordSync(entry)
			}
			successCount++
		} else {
			failCount++
		}
	}

	for _, rmID := range removedOrder {
		if removedSet[rmID] {
			s.sendInventoryRemovePacket(rmID)
		}
	}
	for _, id := range syncOrder {
		if removedSet[id] {
			continue
		}
		if entry, ok := syncMap[id]; ok && entry.Item != nil {
			s.sendItemSyncPacket(entry.Item, 0, entry.GridSlot)
		}
	}

	_ = s.SavePlayer()
	s.sendSynthPacket(synthSubCmdUnlock)

	var summary string
	if successCount > 0 {
		summary = fmt.Sprintf("快速合成完毕！成功 %d 个，失败 %d 个（获得【%s】x%d）", successCount, failCount, nextName, successCount)
	} else {
		summary = fmt.Sprintf("快速合成完毕！成功 0 个，失败 %d 个", failCount)
	}
	if stoppedByFull {
		summary += "，背包已满已中止剩余合成"
	}
	s.SendNotice(summary)
}

func (s *GameSession) sendCloseSynthToast() {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(5)
	pkt.AddInt(materialSynthToastFormID)
	_ = s.SendPacket(pkt)
}

func (s *GameSession) runMaterialSynthBatch(cancelCh <-chan struct{}, stepInterval, unlockDelay time.Duration, itemUID int64, srcTemplateID, nextID int32, nextName string, srcIsMatBag, bindOnly bool, baseCount int32, rate, attempts int) {
	progressWait := stepInterval / 2
	popupWait := stepInterval - progressWait

	for i := 0; i < attempts; i++ {
		if i > 0 {
			if !s.waitSynthDelay(popupWait, cancelCh) {
				return
			}
			s.sendCloseSynthToast()
		}
		if !s.waitSynthDelay(progressWait, cancelCh) {
			return
		}
		s.mu.Lock()
		done, stoppedByFull, cancelled := s.executeSingleSynthStep(cancelCh, itemUID, srcTemplateID, nextID, nextName, srcIsMatBag, bindOnly, baseCount, rate, i == attempts-1)
		s.mu.Unlock()
		if stoppedByFull || cancelled || !done {
			return
		}
	}

	if !s.waitSynthDelay(unlockDelay, cancelCh) {
		return
	}
	s.sendSynthPacket(synthSubCmdUnlock)
}

func (s *GameSession) executeSingleSynthStep(cancelCh <-chan struct{}, itemUID int64, srcTemplateID, nextID int32, nextName string, srcIsMatBag, bindOnly bool, baseCount int32, rate int, isLast bool) (done bool, stoppedByFull bool, cancelled bool) {
	if isSynthCancelled(cancelCh) || s.isClosed() || s.stage != StageInWorld || s.player == nil {
		return false, false, true
	}

	if !canFitSynthAfterConsume(s.player, itemUID, srcTemplateID, nextID, srcIsMatBag, bindOnly, baseCount, 1) {
		s.sendSynthPacket(synthSubCmdFull)
		s.SendNotice("背包已满，无法合成")
		return false, true, false
	}

	removedIDs, updatedSrc, err := s.player.ConsumeSynthMaterials(itemUID, srcTemplateID, srcIsMatBag, bindOnly, baseCount)
	if err != nil {
		s.sendSynthPacket(synthSubCmdUnlock)
		s.SendNotice("材料数量不足！")
		return false, false, false
	}
	for _, rmID := range removedIDs {
		s.sendInventoryRemovePacket(rmID)
	}
	for _, entry := range updatedSrc {
		s.sendItemSyncPacket(entry.Item, 0, entry.GridSlot)
	}

	success := rollMaterialSynthChance() < rate
	if success {
		var (
			addedOut []ConsumableSlotSync
			addErr   error
		)
		if srcIsMatBag {
			addedOut, addErr = s.player.AddMaterialStack(nextID, nextName, 1, bindOnly)
		} else {
			addedOut, addErr = s.player.AddBagStackWithBind(nextID, nextName, 1, bindOnly)
		}
		if addErr != nil {
			_ = s.SavePlayer()
			s.sendSynthPacket(synthSubCmdFull)
			s.SendNotice("背包已满，无法合成")
			return false, true, false
		}
		for _, entry := range addedOut {
			s.sendItemSyncPacket(entry.Item, 0, entry.GridSlot)
		}
	}

	s.sendSynthResultPacket(isLast, success)
	_ = s.SavePlayer()
	return true, false, false
}

func (s *GameSession) handleMaterialDecomp(pkt *protocol.Packet) {
	itemUID, okUID := pkt.GetInteger(1)
	if !okUID {
		s.sendSynthPacket(synthSubCmdClear)
		s.SendNotice("未找到可分解的材料")
		return
	}

	decompCount := int32(1)
	if cntVal, okCnt := pkt.GetInteger(2); okCnt && cntVal > 0 {
		decompCount = int32(cntVal)
	}

	srcItem, isMatBag, _, found := s.player.FindSynthSourceItem(itemUID)
	if !found || srcItem == nil || !isMatBag {
		s.sendSynthPacket(synthSubCmdClear)
		s.SendNotice("未找到可分解的材料")
		return
	}

	prevID, prevName, okPrev := config.GetDecompPrevTemplate(srcItem.TemplateID)
	if !okPrev {
		s.sendSynthPacket(synthSubCmdClear)
		s.SendNotice("该材料已是最低等级，无法分解")
		return
	}

	srcTemplateID := srcItem.TemplateID
	srcName := srcItem.Name
	isBind := srcItem.IsBind
	totalAvailable := s.player.CountSynthMaterials(srcTemplateID, true, isBind)
	if decompCount > totalAvailable {
		decompCount = totalAvailable
	}
	if decompCount <= 0 {
		s.sendSynthPacket(synthSubCmdClear)
		s.SendNotice("材料数量不足，无法分解")
		return
	}

	outCount := decompCount * 3

	if !canFitSynthAfterConsume(s.player, itemUID, srcTemplateID, prevID, true, isBind, decompCount, outCount) {
		s.sendSynthPacket(synthSubCmdFull)
		s.SendNotice("材料背包空间不足，无法分解")
		return
	}

	removedIDs, updatedSrc, err := s.player.ConsumeSynthMaterials(itemUID, srcTemplateID, true, isBind, decompCount)
	if err != nil {
		s.sendSynthPacket(synthSubCmdClear)
		s.SendNotice(err.Error())
		return
	}

	addedOut, err := s.player.AddMaterialStack(prevID, prevName, outCount, isBind)
	if err != nil {
		_, _ = s.player.AddMaterialStack(srcTemplateID, "", decompCount, isBind)
		s.sendSynthPacket(synthSubCmdFull)
		s.SendNotice("材料背包空间不足，无法分解")
		return
	}

	for _, rmID := range removedIDs {
		s.sendInventoryRemovePacket(rmID)
	}
	for _, entry := range updatedSrc {
		s.sendItemSyncPacket(entry.Item, 0, entry.GridSlot)
	}
	for _, entry := range addedOut {
		s.sendItemSyncPacket(entry.Item, 0, entry.GridSlot)
	}

	_ = s.SavePlayer()
	s.sendSynthPacket(synthSubCmdClear)
	remainSrc := s.player.CountSynthMaterials(srcTemplateID, true, isBind)
	if remainSrc > 0 {
		s.SendNotice(fmt.Sprintf("分解成功！消耗【%s】x%d，获得【%s】x%d（背包内剩余%s %d）", srcName, decompCount, prevName, outCount, srcName, remainSrc))
	} else {
		s.SendNotice(fmt.Sprintf("分解成功！获得【%s】x%d", prevName, outCount))
	}
}

// canFitSynthAfterConsume 检查消耗源材料后目标容器是否有足够空间容纳产物
func canFitSynthAfterConsume(p *Player, primaryInstanceID int64, srcTemplateID, outTemplateID int32, isMaterialBag bool, bind bool, consumeCount, outCount int32) bool {
	if p == nil {
		return false
	}
	if outCount <= 0 {
		return true
	}
	if p.CanFitSynthOutput(outTemplateID, isMaterialBag, outCount, bind) {
		return true
	}

	var (
		inv        *Inventory
		defaultCap int16
	)
	if isMaterialBag {
		inv = p.EnsureMaterialBag()
		defaultCap = p.expectedMaterialBagCapacity()
	} else {
		inv = p.Bag
		defaultCap = DefaultBagCapacity
	}
	if inv == nil {
		return false
	}

	normSrc := normalizeStackTemplateID(srcTemplateID)
	normOut := normalizeStackTemplateID(outTemplateID)

	inv.mu.RLock()
	defer inv.mu.RUnlock()

	capacity := inv.Capacity
	if capacity <= 0 {
		capacity = defaultCap
	}

	type srcStack struct {
		slot  int16
		count int32
	}
	var primary *srcStack
	var others []srcStack
	var existingRoom int64

	for slot := int16(1); slot <= capacity; slot++ {
		it, exists := inv.Slots[slot]
		if !exists || it == nil {
			existingRoom += int64(defaultSynthMaxStack)
			continue
		}
		if it.Type == ItemTypeEquip || it.Slot != EquipSlotNone || it.IsBind != bind {
			continue
		}
		normID := normalizeStackTemplateID(it.TemplateID)
		if normID == normOut {
			maxStack := it.MaxStack
			if maxStack <= 0 {
				maxStack = defaultSynthMaxStack
			}
			if it.Count < maxStack {
				existingRoom += int64(maxStack - it.Count)
			}
		}
		if normID == normSrc && it.Count > 0 {
			if primaryInstanceID > 0 && primary == nil && (it.InstanceID == primaryInstanceID || int32(it.InstanceID) == int32(primaryInstanceID)) {
				entry := srcStack{slot: slot, count: it.Count}
				primary = &entry
			} else {
				others = append(others, srcStack{slot: slot, count: it.Count})
			}
		}
	}

	sort.Slice(others, func(i, j int) bool {
		return others[i].slot < others[j].slot
	})

	ordered := make([]srcStack, 0, len(others)+1)
	if primary != nil {
		ordered = append(ordered, *primary)
	}
	ordered = append(ordered, others...)

	remain := consumeCount
	var freedSlots int64
	for _, st := range ordered {
		if remain <= 0 {
			break
		}
		if st.count <= remain {
			remain -= st.count
			freedSlots++
		} else {
			remain = 0
		}
	}

	return existingRoom+freedSlots*int64(defaultSynthMaxStack) >= int64(outCount)
}
