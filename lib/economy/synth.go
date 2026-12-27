package economy

import (
	"fmt"
	"math/rand"
	"sort"
	"sync"
	"time"

	"tw_wind/config"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
)

const (
	// DefaultSynthStepInterval 批量合成默认每轮间隔，确保先展示结果弹窗再露出下一轮进度条
	DefaultSynthStepInterval = 2 * time.Second
	// DefaultSynthUnlockDelay 末尾结果下发后默认延迟解锁合成面板的时长
	DefaultSynthUnlockDelay = 1100 * time.Millisecond
)

var (
	synthConfigMu     sync.RWMutex
	synthStepInterval = DefaultSynthStepInterval
	synthUnlockDelay  = DefaultSynthUnlockDelay
	synthRollFunc     func() int
)

// GetSynthStepInterval 返回当前生效的批量合成单步间隔
func GetSynthStepInterval() time.Duration {
	synthConfigMu.RLock()
	d := synthStepInterval
	synthConfigMu.RUnlock()
	return d
}

// GetSynthUnlockDelay 返回当前生效的合成完成面板解锁延迟
func GetSynthUnlockDelay() time.Duration {
	synthConfigMu.RLock()
	d := synthUnlockDelay
	synthConfigMu.RUnlock()
	return d
}

// SetSynthTimingForTest 替换材料合成节拍参数并返回恢复函数（测试用）
func SetSynthTimingForTest(stepInterval, unlockDelay time.Duration) func() {
	synthConfigMu.Lock()
	prevStep := synthStepInterval
	prevDelay := synthUnlockDelay
	synthStepInterval = stepInterval
	synthUnlockDelay = unlockDelay
	synthConfigMu.Unlock()
	return func() {
		synthConfigMu.Lock()
		synthStepInterval = prevStep
		synthUnlockDelay = prevDelay
		synthConfigMu.Unlock()
	}
}

// SetSynthRollForTest 替换材料合成成功率随机源并返回恢复函数（测试用）
func SetSynthRollForTest(fn func() int) func() {
	synthConfigMu.Lock()
	prev := synthRollFunc
	synthRollFunc = fn
	synthConfigMu.Unlock()
	return func() {
		synthConfigMu.Lock()
		synthRollFunc = prev
		synthConfigMu.Unlock()
	}
}

const (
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

func rollMaterialSynthChance() int {
	synthConfigMu.RLock()
	fn := synthRollFunc
	synthConfigMu.RUnlock()
	if fn != nil {
		return fn()
	}
	return rand.Intn(100)
}

// OpenMaterialSynthMenu 打开材料合成宗师 Form 6 主菜单
func OpenMaterialSynthMenu(s SessionBridge, npcID int32) {
	if s == nil || s.Player() == nil {
		return
	}
	s.ClearOtherPendingDialogs()
	st := s.SynthState()
	st.PendingBatchConsumableID = 0
	st.PendingDialog = SynthDialogMain
	st.PendingNPCID = npcID

	s.SendTaskDialog(0, 0, 1, "所谓一生二，二生三，三生万物。理解这个道理，就可逆而行之，令万物化一。")
	s.SendTaskDialog(0, 1, 2, "我想合成物品。")
	s.SendTaskDialog(0, 2, 2, "我想快速合成物品。")
	s.SendTaskDialog(0, 3, 2, "什么是合成物品？")
	s.SendTaskDialog(0, 4, 2, "我要分解材料。")
	s.SendTaskDialog(0, 5, 2, "再见。")
	s.SendTaskDialog(0, 0, 100, "")
}

func openMaterialSynthHelpMenu(s SessionBridge) {
	if s == nil || s.Player() == nil {
		return
	}
	st := s.SynthState()
	st.PendingBatchConsumableID = 0
	st.PendingDialog = SynthDialogHelp

	s.SendTaskDialog(0, 0, 1, "放入 3/4/5 个同等级材料或灵石合成更高一等，成功率分别为 60%/80%/100%；随身背包灵石可由 1~8 等逐级合成至 9 等，材料背包普通材料可由 1~6 等合成至 7 等，青铜可由 1~5 等合成至 6 等，且均支持高阶材料 1 拆 3 分解为低一等材料。")
	s.SendTaskDialog(0, 1, 2, "返回上一页")
	s.SendTaskDialog(0, 2, 2, "再见。")
	s.SendTaskDialog(0, 0, 100, "")
}

// HandleMaterialSynthDialog 处理材料合成宗师对话菜单点击
func HandleMaterialSynthDialog(s SessionBridge, idxTask int8, _ string) {
	if s == nil || s.Player() == nil {
		return
	}
	st := s.SynthState()
	switch st.PendingDialog {
	case SynthDialogMain:
		switch idxTask {
		case 1:
			st.QuickMode = false
			st.PendingDialog = SynthDialogNone
			s.SendOpenNativeForm(materialSynthFormID, materialSynthModeSynth, materialSynthOpenSubCmd)
		case 2:
			st.QuickMode = true
			st.PendingDialog = SynthDialogNone
			s.SendOpenNativeForm(materialSynthFormID, materialSynthModeSynth, materialSynthOpenSubCmd)
		case 3:
			openMaterialSynthHelpMenu(s)
		case 4:
			st.QuickMode = false
			st.PendingDialog = SynthDialogNone
			s.SendOpenNativeForm(materialSynthFormID, materialSynthModeDecomp, materialSynthOpenSubCmd)
		default:
			st.PendingDialog = SynthDialogNone
		}

	case SynthDialogHelp:
		if idxTask == 1 {
			OpenMaterialSynthMenu(s, st.PendingNPCID)
			return
		}
		st.PendingDialog = SynthDialogNone

	default:
		st.PendingDialog = SynthDialogNone
	}
}

func sendSynthPacket(s SessionBridge, subCmd int8) {
	pkt := protocol.NewPacket(protocol.OpMaterialSynth)
	pkt.AddByte(subCmd)
	_ = s.SendPacket(pkt)
}

func sendSynthResultPacket(s SessionBridge, isLast bool, success bool) {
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

// HandleMaterialSynth 处理材料合成与分解协议（OpCode 1520）
func HandleMaterialSynth(s SessionBridge, pkt *protocol.Packet) {
	if s == nil || pkt == nil || len(pkt.Elements) == 0 {
		return
	}

	subCmdVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	subCmd := int8(subCmdVal)

	if subCmd == synthSubCmdCancel {
		s.SynthState().CancelPending()
		s.LockSession()
		ready := s.IsInWorld() && s.Player() != nil
		s.UnlockSession()
		if ready {
			sendSynthPacket(s, synthSubCmdCancel)
		}
		return
	}

	s.LockSession()
	defer s.UnlockSession()

	if !s.IsInWorld() || s.Player() == nil {
		return
	}

	switch subCmd {
	case synthSubCmdNormal, synthSubCmdBind:
		handleMaterialSynthCraft(s, pkt, subCmd == synthSubCmdBind)
	case synthSubCmdDecomp:
		handleMaterialDecomp(s, pkt)
	}
}

func handleMaterialSynthCraft(s SessionBridge, pkt *protocol.Packet, bindOnly bool) {
	p := s.Player()
	itemUID, okUID := pkt.GetInteger(1)
	baseCountVal, okBase := pkt.GetInteger(2)
	batchCountVal, okBatch := pkt.GetInteger(3)
	if !okUID || !okBase || !okBatch {
		sendSynthPacket(s, synthSubCmdUnlock)
		s.SendNotice("材料数量不足！")
		return
	}

	rate, okRate := config.SynthSuccessRate(int16(baseCountVal))
	if !okRate || batchCountVal <= 0 {
		sendSynthPacket(s, synthSubCmdUnlock)
		s.SendNotice("材料数量不足！")
		return
	}

	srcItem, srcIsMatBag, _, found := p.FindSynthSourceItem(itemUID)
	if !found || srcItem == nil {
		sendSynthPacket(s, synthSubCmdUnlock)
		s.SendNotice("未找到可合成的材料")
		return
	}
	if srcItem.IsBind != bindOnly {
		sendSynthPacket(s, synthSubCmdUnlock)
		s.SendNotice("材料绑定状态不匹配，请切换对应标签页后再试")
		return
	}

	srcTemplateID := srcItem.TemplateID
	nextID, nextName, expectedMatBag, okNext := config.GetSynthNextTemplate(srcTemplateID)
	if !okNext {
		sendSynthPacket(s, synthSubCmdUnlock)
		s.SendNotice("该材料已达最高等级，无法继续合成")
		return
	}
	if expectedMatBag != srcIsMatBag {
		sendSynthPacket(s, synthSubCmdUnlock)
		s.SendNotice("该物品所在背包不支持此合成操作")
		return
	}

	baseCount := int32(baseCountVal)
	avail := p.CountSynthMaterials(srcTemplateID, srcIsMatBag, bindOnly)
	maxAttempts := int(avail / baseCount)
	if maxAttempts <= 0 {
		sendSynthPacket(s, synthSubCmdUnlock)
		s.SendNotice("材料数量不足！")
		return
	}

	attempts := int(batchCountVal)
	if attempts > maxAttempts {
		attempts = maxAttempts
	}

	if !canFitSynthAfterConsume(p, itemUID, srcTemplateID, nextID, srcIsMatBag, bindOnly, baseCount, 1) {
		sendSynthPacket(s, synthSubCmdFull)
		s.SendNotice("背包已满，无法合成")
		return
	}

	stepInterval := GetSynthStepInterval()
	unlockDelay := GetSynthUnlockDelay()
	cancelCh := s.SynthState().ResetCancelChannel()

	if s.SynthState().QuickMode {
		executeQuickMaterialSynth(s, cancelCh, itemUID, srcTemplateID, nextID, nextName, srcIsMatBag, bindOnly, baseCount, rate, attempts)
		return
	}

	if stepInterval <= 0 {
		doneCount := 0
		stoppedByFull := false
		cancelled := false
		for i := 0; i < attempts; i++ {
			done, full, cancel := executeSingleSynthStep(s, cancelCh, itemUID, srcTemplateID, nextID, nextName, srcIsMatBag, bindOnly, baseCount, rate, i == attempts-1)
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
			sendSynthPacket(s, synthSubCmdUnlock)
			return
		}
		time.AfterFunc(unlockDelay, func() {
			if isSynthCancelled(cancelCh) || s.IsClosed() {
				return
			}
			sendSynthPacket(s, synthSubCmdUnlock)
		})
		return
	}

	go runMaterialSynthBatch(s, cancelCh, stepInterval, unlockDelay, itemUID, srcTemplateID, nextID, nextName, srcIsMatBag, bindOnly, baseCount, rate, attempts)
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

func waitSynthDelay(s SessionBridge, d time.Duration, cancelCh <-chan struct{}) bool {
	if isSynthCancelled(cancelCh) || s.IsClosed() {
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
		return !s.IsClosed()
	}
}

func executeQuickMaterialSynth(s SessionBridge, cancelCh <-chan struct{}, itemUID int64, srcTemplateID, nextID int32, nextName string, srcIsMatBag, bindOnly bool, baseCount int32, rate, attempts int) {
	p := s.Player()
	if isSynthCancelled(cancelCh) || s.IsClosed() || !s.IsInWorld() || p == nil {
		return
	}

	successCount := 0
	failCount := 0
	stoppedByFull := false

	removedOrder := make([]int64, 0, attempts)
	removedSet := make(map[int64]bool)
	syncOrder := make([]int64, 0, attempts+2)
	syncMap := make(map[int64]player.ConsumableSlotSync)

	recordRemoved := func(id int64) {
		if !removedSet[id] {
			removedSet[id] = true
			removedOrder = append(removedOrder, id)
		}
		delete(syncMap, id)
	}
	recordSync := func(entry player.ConsumableSlotSync) {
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
		if !canFitSynthAfterConsume(p, itemUID, srcTemplateID, nextID, srcIsMatBag, bindOnly, baseCount, 1) {
			stoppedByFull = true
			break
		}
		removedIDs, updatedSrc, err := p.ConsumeSynthMaterials(itemUID, srcTemplateID, srcIsMatBag, bindOnly, baseCount)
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
				addedOut []player.ConsumableSlotSync
				addErr   error
			)
			if srcIsMatBag {
				addedOut, addErr = p.AddMaterialStack(nextID, nextName, 1, bindOnly)
			} else {
				addedOut, addErr = p.AddBagStackWithBind(nextID, nextName, 1, bindOnly)
			}
			if addErr != nil {
				var refundOut []player.ConsumableSlotSync
				if srcIsMatBag {
					refundOut, _ = p.AddMaterialStack(srcTemplateID, "", baseCount, bindOnly)
				} else {
					refundOut, _ = p.AddBagStackWithBind(srcTemplateID, "", baseCount, bindOnly)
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
			s.SendInventoryRemove(rmID)
		}
	}
	for _, id := range syncOrder {
		if removedSet[id] {
			continue
		}
		if entry, ok := syncMap[id]; ok && entry.Item != nil {
			s.SendItemSync(entry.Item, 0, entry.GridSlot)
		}
	}

	_ = s.SavePlayer()
	sendSynthPacket(s, synthSubCmdUnlock)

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

func sendCloseSynthToast(s SessionBridge) {
	pkt := protocol.NewPacket(protocol.OpUIForm)
	pkt.AddShort(5)
	pkt.AddInt(materialSynthToastFormID)
	_ = s.SendPacket(pkt)
}

func runMaterialSynthBatch(s SessionBridge, cancelCh <-chan struct{}, stepInterval, unlockDelay time.Duration, itemUID int64, srcTemplateID, nextID int32, nextName string, srcIsMatBag, bindOnly bool, baseCount int32, rate, attempts int) {
	progressWait := stepInterval / 2
	popupWait := stepInterval - progressWait

	for i := 0; i < attempts; i++ {
		if i > 0 {
			if !waitSynthDelay(s, popupWait, cancelCh) {
				return
			}
			sendCloseSynthToast(s)
		}
		if !waitSynthDelay(s, progressWait, cancelCh) {
			return
		}
		s.LockSession()
		done, stoppedByFull, cancelled := executeSingleSynthStep(s, cancelCh, itemUID, srcTemplateID, nextID, nextName, srcIsMatBag, bindOnly, baseCount, rate, i == attempts-1)
		s.UnlockSession()
		if stoppedByFull || cancelled || !done {
			return
		}
	}

	if !waitSynthDelay(s, unlockDelay, cancelCh) {
		return
	}
	sendSynthPacket(s, synthSubCmdUnlock)
}

func executeSingleSynthStep(s SessionBridge, cancelCh <-chan struct{}, itemUID int64, srcTemplateID, nextID int32, nextName string, srcIsMatBag, bindOnly bool, baseCount int32, rate int, isLast bool) (done bool, stoppedByFull bool, cancelled bool) {
	p := s.Player()
	if isSynthCancelled(cancelCh) || s.IsClosed() || !s.IsInWorld() || p == nil {
		return false, false, true
	}

	if !canFitSynthAfterConsume(p, itemUID, srcTemplateID, nextID, srcIsMatBag, bindOnly, baseCount, 1) {
		sendSynthPacket(s, synthSubCmdFull)
		s.SendNotice("背包已满，无法合成")
		return false, true, false
	}

	removedIDs, updatedSrc, err := p.ConsumeSynthMaterials(itemUID, srcTemplateID, srcIsMatBag, bindOnly, baseCount)
	if err != nil {
		sendSynthPacket(s, synthSubCmdUnlock)
		s.SendNotice("材料数量不足！")
		return false, false, false
	}
	for _, rmID := range removedIDs {
		s.SendInventoryRemove(rmID)
	}
	for _, entry := range updatedSrc {
		s.SendItemSync(entry.Item, 0, entry.GridSlot)
	}

	success := rollMaterialSynthChance() < rate
	if success {
		var (
			addedOut []player.ConsumableSlotSync
			addErr   error
		)
		if srcIsMatBag {
			addedOut, addErr = p.AddMaterialStack(nextID, nextName, 1, bindOnly)
		} else {
			addedOut, addErr = p.AddBagStackWithBind(nextID, nextName, 1, bindOnly)
		}
		if addErr != nil {
			_ = s.SavePlayer()
			sendSynthPacket(s, synthSubCmdFull)
			s.SendNotice("背包已满，无法合成")
			return false, true, false
		}
		for _, entry := range addedOut {
			s.SendItemSync(entry.Item, 0, entry.GridSlot)
		}
	}

	sendSynthResultPacket(s, isLast, success)
	_ = s.SavePlayer()
	return true, false, false
}

func handleMaterialDecomp(s SessionBridge, pkt *protocol.Packet) {
	p := s.Player()
	itemUID, okUID := pkt.GetInteger(1)
	if !okUID {
		sendSynthPacket(s, synthSubCmdClear)
		s.SendNotice("未找到可分解的材料")
		return
	}

	decompCount := int32(1)
	if cntVal, okCnt := pkt.GetInteger(2); okCnt && cntVal > 0 {
		decompCount = int32(cntVal)
	}

	srcItem, isMatBag, _, found := p.FindSynthSourceItem(itemUID)
	if !found || srcItem == nil || !isMatBag {
		sendSynthPacket(s, synthSubCmdClear)
		s.SendNotice("未找到可分解的材料")
		return
	}

	prevID, prevName, okPrev := config.GetDecompPrevTemplate(srcItem.TemplateID)
	if !okPrev {
		sendSynthPacket(s, synthSubCmdClear)
		s.SendNotice("该材料已是最低等级，无法分解")
		return
	}

	srcTemplateID := srcItem.TemplateID
	srcName := srcItem.Name
	isBind := srcItem.IsBind
	totalAvailable := p.CountSynthMaterials(srcTemplateID, true, isBind)
	if decompCount > totalAvailable {
		decompCount = totalAvailable
	}
	if decompCount <= 0 {
		sendSynthPacket(s, synthSubCmdClear)
		s.SendNotice("材料数量不足，无法分解")
		return
	}

	outCount := decompCount * 3

	if !canFitSynthAfterConsume(p, itemUID, srcTemplateID, prevID, true, isBind, decompCount, outCount) {
		sendSynthPacket(s, synthSubCmdFull)
		s.SendNotice("材料背包空间不足，无法分解")
		return
	}

	removedIDs, updatedSrc, err := p.ConsumeSynthMaterials(itemUID, srcTemplateID, true, isBind, decompCount)
	if err != nil {
		sendSynthPacket(s, synthSubCmdClear)
		s.SendNotice(err.Error())
		return
	}

	addedOut, err := p.AddMaterialStack(prevID, prevName, outCount, isBind)
	if err != nil {
		_, _ = p.AddMaterialStack(srcTemplateID, "", decompCount, isBind)
		sendSynthPacket(s, synthSubCmdFull)
		s.SendNotice("材料背包空间不足，无法分解")
		return
	}

	for _, rmID := range removedIDs {
		s.SendInventoryRemove(rmID)
	}
	for _, entry := range updatedSrc {
		s.SendItemSync(entry.Item, 0, entry.GridSlot)
	}
	for _, entry := range addedOut {
		s.SendItemSync(entry.Item, 0, entry.GridSlot)
	}

	_ = s.SavePlayer()
	sendSynthPacket(s, synthSubCmdClear)
	remainSrc := p.CountSynthMaterials(srcTemplateID, true, isBind)
	if remainSrc > 0 {
		s.SendNotice(fmt.Sprintf("分解成功！消耗【%s】x%d，获得【%s】x%d（背包内剩余%s %d）", srcName, decompCount, prevName, outCount, srcName, remainSrc))
	} else {
		s.SendNotice(fmt.Sprintf("分解成功！获得【%s】x%d", prevName, outCount))
	}
}

func canFitSynthAfterConsume(p *player.Player, primaryInstanceID int64, srcTemplateID, outTemplateID int32, isMaterialBag bool, bind bool, consumeCount, outCount int32) bool {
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
		inv        *player.Inventory
		defaultCap int16
	)
	if isMaterialBag {
		inv = p.EnsureMaterialBag()
		defaultCap = p.ExpectedMaterialBagCapacity()
	} else {
		inv = p.Bag
		defaultCap = player.DefaultBagCapacity
	}
	if inv == nil {
		return false
	}

	normSrc := player.NormalizeStackTemplateID(srcTemplateID)
	normOut := player.NormalizeStackTemplateID(outTemplateID)

	inv.RLock()
	defer inv.RUnlock()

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
			existingRoom += int64(player.DefaultSynthMaxStack)
			continue
		}
		if it.Type == player.ItemTypeEquip || it.Slot != player.EquipSlotNone || it.IsBind != bind {
			continue
		}
		normID := player.NormalizeStackTemplateID(it.TemplateID)
		if normID == normOut {
			maxStack := it.MaxStack
			if maxStack <= 0 {
				maxStack = player.DefaultSynthMaxStack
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

	return existingRoom+freedSlots*int64(player.DefaultSynthMaxStack) >= int64(outCount)
}
