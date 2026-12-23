package fabao

import (
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	// DefaultMasterNPCID 法宝大师默认 NPC 编号
	DefaultMasterNPCID int32 = 70031

	masterDialogNone int8 = 0
	masterDialogMain int8 = 1

	emptySlotIconID int32 = 5241616
)

// PanelState 人物法宝窗体（Form 223）交互状态
type PanelState struct {
	PageOpen      bool
	FocusedItemID int64
}

// Reset 重置人物法宝主界面状态
func (st *PanelState) Reset() {
	*st = PanelState{}
}

// Close 关闭人物法宝主界面
func (st *PanelState) Close() {
	st.PageOpen = false
	st.FocusedItemID = 0
}

// MasterPanelState 法宝大师菜单与改良、追加、洗炼界面状态
type MasterPanelState struct {
	PageOpen      bool
	ActiveForm    int32
	PendingDialog int8
	NpcID         int32
	TargetID      int64
	GemID         int64
}

// Reset 重置法宝大师界面全部状态
func (st *MasterPanelState) Reset() {
	*st = MasterPanelState{}
}

// Close 关闭法宝大师工作台面板（保留待选对话框标志由调用方决定）
func (st *MasterPanelState) Close() {
	st.PageOpen = false
	st.ActiveForm = 0
	st.TargetID = 0
	st.GemID = 0
}

// ClearPendingDialog 清空法宝大师 Form 6 功能选择菜单标志
func (st *MasterPanelState) ClearPendingDialog() {
	st.PendingDialog = masterDialogNone
}

// ItemView 法宝面板渲染与操作所需的精简法宝摘要
type ItemView struct {
	InstanceID     int64
	ProtoID        int32
	Name           string
	Quality        int8
	RequiredLevel  int16
	SocketCount    int8
	InlaidGemCount int
	AppendLevel    int16
	Effects        []EffectEntry
	IsEquipped     bool
}

// BagGemView 法宝改良面板选中灵石摘要
type BagGemView struct {
	InstanceID int64
	TemplateID int32
	Name       string
	Count      int32
}

// SessionBridge 法宝主界面与法宝大师工作台依赖的会话接口
type SessionBridge interface {
	SendPacket(pkt *protocol.Packet) error
	SendNotice(msg string)
	SendFloatingNotice(msg string)
	SendUIFormOpen(formID int32, fileName string, uiBytes []byte, popupMenus ...string)
	SendUIFormClose(formID int32)
	SendUIText(widgetID int32, text string)
	SendTaskDialogPacket(npcID int32, idxTask int8, status int8, text string)
	SendItemDetailPacket(protoID int32, desc string)
	SendFireEssenceTemplateDetail(tpl *config.MaterialTemplate)
	CloseMutuallyExclusivePanels()
	ClearAllPendingNPCDialogs()
	ClearSilverFallbackConfirm()
	ArmSilverFallbackConfirm(actionKey string)
	ConsumeSilverFallbackConfirm(actionKey string) bool
	SyncWealth()
	SyncVitals()
	SyncSceneRealmBadge()
	SendCharacterSkillList()
	SendEquipPhotoPacket()
	SavePlayer() error
	InBattleLocked() bool
	BroadcastFabaoAppearance()

	GetReserveCoins() int64
	GetSilver() int64
	GetAura() int32
	ForgeBagRowCount() int
	RenderEquipAppendBagCells() string
	CountFireEssenceByTier(tier int8) int32

	EquippedFabaos() (slots [EquipSlotCount]*ItemView, displaySlot int8)
	BagFabaos() []*ItemView
	FindFabaoView(instanceID int64) (*ItemView, bool)
	FindBagGemView(gemID int64) (*BagGemView, bool)
	InspectItemByID(instanceID int64)

	EquipToSlot(instanceID int64, slotIdx int) (name string, syncPkt *protocol.Packet, displayChanged bool, err error)
	UnequipSlot(slotIdx int) (name string, syncPkt *protocol.Packet, hidDisplay bool, err error)
	SetDisplaySlot(slotIdx int) (name string, err error)

	HandleMasterBagClick(pkt *protocol.Packet, extra int32, allowGem bool) (pickedFabaoID int64, pickedGemID int64, handledNotice string, inspected bool)
	DrillSocket(instanceID int64) (name string, sockets int8, isEquipped bool, err error)
	InlayGem(fabaoID int64, gemID int64) (fabaoName string, slotIdx int8, gemName string, syncPkt *protocol.Packet, gemConsumed bool, isEquipped bool, err error)
	ExtractGem(fabaoID int64) (fabaoName string, slotIdx int8, gemName string, syncPkt *protocol.Packet, isEquipped bool, err error)
	AppendFabao(instanceID int64, allowSilver bool) (name string, oldLvl, newLvl int16, syncPkts []*protocol.Packet, isEquipped bool, needConfirm bool, err error)
	ReforgeEffects(instanceID int64, allowSilver bool) (name string, effects []EffectEntry, isEquipped bool, needConfirm bool, err error)
}

func forgeTitleColorDigit(quality int8) int {
	switch quality {
	case config.QualityGood:
		return 3
	case config.QualityFine:
		return 4
	case config.QualityExquisite:
		return 7
	case config.QualityImmortal:
		return 5
	default:
		return 0
	}
}

// OpenPanel 打开人物法宝主界面（Form 223）
func OpenPanel(s SessionBridge, st *PanelState) bool {
	if s == nil || st == nil {
		return false
	}
	if s.InBattleLocked() {
		s.SendFloatingNotice("战斗中无法打开人物法宝界面")
		return false
	}
	s.CloseMutuallyExclusivePanels()
	st.PageOpen = true
	st.FocusedItemID = 0

	bagRows := fabaoBagRowCount(s)
	uiBytes := BuildMainUI(bagRows)
	s.SendUIFormOpen(
		FormID,
		"223.ui",
		uiBytes,
		BagPopupMenuSpec,
		EquipPopupShowSpec,
		SlotSelectMenuSpec,
		EquipPopupHideSpec,
	)
	_ = s.SendPacket(MainFlagsPacket())
	RefreshMainInPlace(s, st)
	return true
}

func fabaoBagRowCount(s SessionBridge) int {
	n := len(s.BagFabaos())
	rows := (n + BagCols - 1) / BagCols
	if rows < 1 {
		rows = 1
	}
	if rows > 4 {
		rows = 4
	}
	return rows
}

func closeMainPanel(s SessionBridge, st *PanelState) {
	st.Close()
	s.SendUIFormClose(FormID)
}

func formatNameLabelText(v *ItemView) string {
	if v == nil {
		return FormatNameLabel(0, "")
	}
	return FormatNameLabel(v.Quality, v.Name)
}

func formatItemCell(v *ItemView, tag int) string {
	if v == nil {
		return FormatEmptyCell()
	}
	return FormatCell(v.ProtoID, tag, v.InstanceID)
}

// RefreshMainInPlace 原地刷新人物法宝主界面装备栏与背包格
func RefreshMainInPlace(s SessionBridge, st *PanelState) {
	slots, displaySlot := s.EquippedFabaos()
	s.SendUIText(FormBase, "人物法宝_@操作_@返回")
	s.SendUIText(AvatarWidget, "^0@0@0@1")
	s.SendEquipPhotoPacket()

	equipCells := make([]string, EquipSlots)
	var focused *ItemView
	for i := 0; i < EquipSlots; i++ {
		it := slots[i]
		if it == nil {
			equipCells[i] = formatItemCell(nil, 0)
			continue
		}
		tag := TagEquipShow
		if int(displaySlot) == i {
			tag = TagEquipHide
		}
		equipCells[i] = formatItemCell(it, tag)
		if st.FocusedItemID > 0 && (it.InstanceID == st.FocusedItemID || int32(it.InstanceID) == int32(st.FocusedItemID)) {
			focused = it
		}
	}
	s.SendUIText(EquipTable, strings.Join(equipCells, "_@"))

	bagItems := s.BagFabaos()
	totalCells := fabaoBagRowCount(s) * BagCols
	bagCells := make([]string, totalCells)
	for i := 0; i < totalCells; i++ {
		if i < len(bagItems) && bagItems[i] != nil {
			it := bagItems[i]
			bagCells[i] = formatItemCell(it, TagBag)
			if focused == nil && st.FocusedItemID > 0 && (it.InstanceID == st.FocusedItemID || int32(it.InstanceID) == int32(st.FocusedItemID)) {
				focused = it
			}
		} else {
			bagCells[i] = "&"
		}
	}
	s.SendUIText(BagTable, strings.Join(bagCells, "_@"))
	s.SendUIText(NameLabel, formatNameLabelText(focused))
}

func handleMainTableAction(s SessionBridge, st *PanelState, resourceID int32, pkt *protocol.Packet) {
	var tagVal, tokenVal int64
	if pkt != nil && len(pkt.Elements) >= 3 {
		tagVal, _ = pkt.GetInteger(2)
	}
	if pkt != nil && len(pkt.Elements) >= 4 {
		tokenVal, _ = pkt.GetInteger(3)
	}

	if pkt == nil || len(pkt.Elements) < 7 {
		if tokenVal != 0 {
			st.FocusedItemID = tokenVal
			if v, ok := s.FindFabaoView(tokenVal); ok && v != nil {
				s.SendUIText(NameLabel, formatNameLabelText(v))
				return
			}
		}
		s.SendUIText(NameLabel, "名称:")
		return
	}

	actionVal, _ := pkt.GetInteger(6)
	action := int32(actionVal)
	tag := int(tagVal)

	if tokenVal == 0 {
		return
	}
	st.FocusedItemID = tokenVal

	if action == ActionView {
		s.InspectItemByID(tokenVal)
		return
	}

	if resourceID == BagTable && action >= ActionEquipSlot && action < ActionEquipSlot+EquipSlots {
		slotIdx := int(action - ActionEquipSlot)
		name, syncPkt, displayChanged, err := s.EquipToSlot(tokenVal, slotIdx)
		if err != nil {
			s.SendFloatingNotice(err.Error())
			RefreshMainInPlace(s, st)
			return
		}
		if syncPkt != nil {
			_ = s.SendPacket(syncPkt)
		}
		s.SyncSceneRealmBadge()
		s.SyncVitals()
		s.SendCharacterSkillList()
		if displayChanged {
			s.BroadcastFabaoAppearance()
		}
		_ = s.SavePlayer()
		RefreshMainInPlace(s, st)
		s.SendFloatingNotice(fmt.Sprintf("已将【%s】佩戴至第%d栏", name, slotIdx+1))
		return
	}

	if resourceID == EquipTable && (tag == TagEquipShow || tag == TagEquipHide) {
		slots, _ := s.EquippedFabaos()
		slotIdx := -1
		for i, it := range slots {
			if it != nil && (it.InstanceID == tokenVal || int32(it.InstanceID) == int32(tokenVal)) {
				slotIdx = i
				break
			}
		}
		if slotIdx < 0 {
			RefreshMainInPlace(s, st)
			return
		}
		switch action {
		case ActionUnequip:
			name, syncPkt, hidDisplay, err := s.UnequipSlot(slotIdx)
			if err != nil {
				s.SendFloatingNotice(err.Error())
				RefreshMainInPlace(s, st)
				return
			}
			if syncPkt != nil {
				_ = s.SendPacket(syncPkt)
			}
			s.SyncSceneRealmBadge()
			s.SyncVitals()
			s.SendCharacterSkillList()
			if hidDisplay {
				s.BroadcastFabaoAppearance()
			}
			_ = s.SavePlayer()
			RefreshMainInPlace(s, st)
			s.SendFloatingNotice(fmt.Sprintf("已卸下【%s】", name))
		case ActionShow:
			name, err := s.SetDisplaySlot(slotIdx)
			if err != nil {
				s.SendFloatingNotice(err.Error())
				return
			}
			s.BroadcastFabaoAppearance()
			_ = s.SavePlayer()
			RefreshMainInPlace(s, st)
			s.SendFloatingNotice(fmt.Sprintf("已开启【%s】地图环绕效果", name))
		case ActionHide:
			_, _ = s.SetDisplaySlot(-1)
			s.BroadcastFabaoAppearance()
			_ = s.SavePlayer()
			RefreshMainInPlace(s, st)
			s.SendFloatingNotice("已隐藏法宝地图环绕效果")
		}
	}
}

// HandleUIForm 处理 Form 223 人物法宝主界面交互事件
func HandleUIForm(s SessionBridge, st *PanelState, pkt *protocol.Packet, subCmd, resourceID, _ int32) {
	if s == nil || st == nil || subCmd != 2 {
		return
	}
	if s.InBattleLocked() {
		closeMainPanel(s, st)
		s.SendFloatingNotice("战斗中无法操作人物法宝界面")
		return
	}
	if resourceID == SoftRight {
		closeMainPanel(s, st)
		return
	}
	if resourceID == SoftLeft {
		RefreshMainInPlace(s, st)
		return
	}
	if resourceID == EquipTable || resourceID == BagTable {
		handleMainTableAction(s, st, resourceID, pkt)
	}
}

// OpenMasterMenu 打开法宝大师 Form 6 功能选择菜单
func OpenMasterMenu(s SessionBridge, st *MasterPanelState, npcID int32) {
	if s == nil || st == nil {
		return
	}
	s.ClearAllPendingNPCDialogs()
	st.PendingDialog = masterDialogMain
	if npcID > 0 {
		st.NpcID = npcID
	} else {
		st.NpcID = DefaultMasterNPCID
	}

	s.SendTaskDialogPacket(0, 0, 1, "灵宝通玄，淬炼成仙！少侠今日需要办理哪项法宝业务？")
	s.SendTaskDialogPacket(0, 1, 2, "法宝改良")
	s.SendTaskDialogPacket(0, 2, 2, "法宝追加")
	s.SendTaskDialogPacket(0, 3, 2, "法宝洗炼")
	s.SendTaskDialogPacket(0, 4, 2, "再见。")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

// HandleMasterDialog 处理法宝大师 Form 6 对话选项点击
func HandleMasterDialog(s SessionBridge, st *MasterPanelState, idxTask int8) {
	if s == nil || st == nil {
		return
	}
	npcID := st.NpcID
	st.PendingDialog = masterDialogNone
	switch idxTask {
	case 1:
		OpenMasterForm(s, st, ImproveFormID, npcID)
	case 2:
		OpenMasterForm(s, st, AppendFormID, npcID)
	case 3:
		OpenMasterForm(s, st, ReforgeFormID, npcID)
	}
}

func selectInitialEquippedFabao(s SessionBridge) int64 {
	slots, _ := s.EquippedFabaos()
	for _, it := range slots {
		if it != nil {
			return it.InstanceID
		}
	}
	return 0
}

func cycleEquippedTarget(s SessionBridge, st *MasterPanelState) bool {
	slots, _ := s.EquippedFabaos()
	equipped := make([]*ItemView, 0, EquipSlotCount)
	for _, it := range slots {
		if it != nil {
			equipped = append(equipped, it)
		}
	}
	if len(equipped) == 0 {
		s.SendNotice("当前未佩戴法宝，请在下方背包中选择法宝放入")
		return false
	}
	nextIdx := 0
	for i, it := range equipped {
		if it.InstanceID == st.TargetID || int32(it.InstanceID) == int32(st.TargetID) {
			nextIdx = (i + 1) % len(equipped)
			break
		}
	}
	st.TargetID = equipped[nextIdx].InstanceID
	return true
}

func findSelectedMasterTarget(s SessionBridge, st *MasterPanelState) *ItemView {
	if st.TargetID <= 0 {
		return nil
	}
	v, ok := s.FindFabaoView(st.TargetID)
	if !ok || v == nil {
		return nil
	}
	return v
}

func formatMasterSlotSpec(v *ItemView) string {
	if v == nil {
		return fmt.Sprintf("$%d@0@0", emptySlotIconID)
	}
	return fmt.Sprintf("#%d@0@0@%d", uint32(v.ProtoID), v.InstanceID)
}

func formatMasterLocationSuffix(isEquipped bool) string {
	if isEquipped {
		return "(已佩戴)"
	}
	return "(背包)"
}

// OpenMasterForm 打开法宝大师的改良（196）、追加（197）或洗炼（198）窗体
func OpenMasterForm(s SessionBridge, st *MasterPanelState, formID int32, npcID int32) {
	if s == nil || st == nil {
		return
	}
	s.CloseMutuallyExclusivePanels()
	st.Reset()
	st.PageOpen = true
	st.ActiveForm = formID
	if npcID > 0 {
		st.NpcID = npcID
	} else {
		st.NpcID = DefaultMasterNPCID
	}
	st.TargetID = selectInitialEquippedFabao(s)

	bagRows := s.ForgeBagRowCount()
	switch formID {
	case ImproveFormID:
		s.SendUIFormOpen(
			ImproveFormID,
			"196.ui",
			BuildImproveUI(bagRows),
			ImproveSlotPopupMenuSpec,
			ImproveBagPopupMenuSpec,
			ImproveGemPopupMenuSpec,
		)
		_ = s.SendPacket(ImprovePlainFlagsPacket())
		refreshImproveInPlace(s, st)
	case AppendFormID:
		s.SendUIFormOpen(
			AppendFormID,
			"197.ui",
			BuildAppendUI(bagRows),
			AppendSlotPopupMenuSpec,
			AppendBagPopupMenuSpec,
		)
		_ = s.SendPacket(AppendPlainFlagsPacket())
		refreshAppendInPlace(s, st)
	case ReforgeFormID:
		s.SendUIFormOpen(
			ReforgeFormID,
			"198.ui",
			BuildReforgeUI(bagRows),
			ReforgeSlotPopupMenuSpec,
			ReforgeBagPopupMenuSpec,
		)
		_ = s.SendPacket(ReforgePlainFlagsPacket())
		refreshReforgeInPlace(s, st)
	}
}

func closeMasterPage(s SessionBridge, st *MasterPanelState) {
	activeForm := st.ActiveForm
	st.Close()
	s.ClearSilverFallbackConfirm()
	if activeForm > 0 {
		s.SendUIFormClose(activeForm)
	}
}

func refreshImproveInPlace(s SessionBridge, st *MasterPanelState) {
	target := findSelectedMasterTarget(s, st)
	if target == nil {
		st.TargetID = 0
	}

	var selectedGem *BagGemView
	if st.GemID > 0 {
		if g, ok := s.FindBagGemView(st.GemID); ok && g != nil && g.Count > 0 {
			selectedGem = g
		} else {
			st.GemID = 0
		}
	}

	s.SendUIText(ImproveFormBase, "法宝改良_@操作_@返回")
	s.SendUIText(ImproveBtnSocket, "0开启凹槽")
	s.SendUIText(ImproveBtnInlay, "0镶嵌灵石")
	s.SendUIText(ImproveBtnExtract, "0摘除灵石")

	statusText := "0请放入法宝或点击下方背包选择"
	if target != nil {
		colorDigit := forgeTitleColorDigit(target.Quality)
		statusText = fmt.Sprintf("%d%s%s 凹槽:%d/%d 灵石:%d",
			colorDigit, target.Name, formatMasterLocationSuffix(target.IsEquipped), target.SocketCount, config.MaxEquipmentSockets, target.InlaidGemCount)
	}

	gemSpec := fmt.Sprintf("$%d@0@0", emptySlotIconID)
	gemText := "9灵石：未选择"
	if selectedGem != nil {
		badge := int32(0)
		if selectedGem.Count > 1 {
			badge = selectedGem.Count
		}
		gemProto := config.NormalizeGemTemplateID(selectedGem.TemplateID)
		gemSpec = fmt.Sprintf("#%d@%d@2@%d", uint32(gemProto), badge, selectedGem.InstanceID)
		gemText = fmt.Sprintf("3已选灵石：%s x%d", selectedGem.Name, selectedGem.Count)
	}

	silverText := fmt.Sprintf("9储备:%d  银两:%d", s.GetReserveCoins(), s.GetSilver())

	s.SendUIText(ImproveSlotTable, formatMasterSlotSpec(target))
	s.SendUIText(ImproveGemSlotTable, gemSpec)
	s.SendUIText(ImproveStatusLabel, statusText)
	s.SendUIText(ImproveGemLabel, gemText)
	s.SendUIText(ImproveSilverLabel, silverText)
	s.SendUIText(ImproveBagTable, s.RenderEquipAppendBagCells())
}

func refreshAppendInPlace(s SessionBridge, st *MasterPanelState) {
	target := findSelectedMasterTarget(s, st)
	if target == nil {
		st.TargetID = 0
	}

	s.SendUIText(AppendFormBase, "法宝追加_@操作_@返回")
	s.SendUIText(AppendBtnDo, "0追加法宝")

	fireSpec := fmt.Sprintf("$%d@0@0", emptySlotIconID)
	statusText := "0请放入法宝或点击下方背包选择"
	costText := "9消耗：—"

	if target != nil {
		colorDigit := forgeTitleColorDigit(target.Quality)
		statusText = fmt.Sprintf("%d%s%s 追加:%d/%d级",
			colorDigit, target.Name, formatMasterLocationSuffix(target.IsEquipped), target.AppendLevel, MaxAppendLevel)

		if fireTier, fireCount, coinCost, ok := AppendCost(target.AppendLevel); ok {
			if fireTpl, okTpl := config.GetFireEssenceTemplateByTier(fireTier); okTpl && fireTpl != nil {
				owned := s.CountFireEssenceByTier(fireTier)
				fireSpec = fmt.Sprintf("#%d@%d@0@%d", uint32(fireTpl.TemplateID), owned, fireTpl.TemplateID)
				totalCoins := s.GetReserveCoins() + s.GetSilver()
				prefix := "0"
				if owned < fireCount || totalCoins < coinCost {
					prefix = "2"
				}
				costText = fmt.Sprintf("%s需%sx%d 币%d", prefix, fireTpl.Name, fireCount, coinCost)
			}
		} else {
			costText = fmt.Sprintf("3已达追加上限(%d级)", MaxAppendLevel)
			if fireTpl, okTpl := config.GetFireEssenceTemplateByTier(5); okTpl && fireTpl != nil {
				owned := s.CountFireEssenceByTier(5)
				fireSpec = fmt.Sprintf("#%d@%d@0@%d", uint32(fireTpl.TemplateID), owned, fireTpl.TemplateID)
			}
		}
	}

	silverText := fmt.Sprintf("9储备:%d  银两:%d", s.GetReserveCoins(), s.GetSilver())

	s.SendUIText(AppendSlotTable, formatMasterSlotSpec(target))
	s.SendUIText(AppendFireSlotTable, fireSpec)
	s.SendUIText(AppendStatusLabel, statusText)
	s.SendUIText(AppendCostLabel, costText)
	s.SendUIText(AppendSilverLabel, silverText)
	s.SendUIText(AppendBagTable, s.RenderEquipAppendBagCells())
}

func refreshReforgeInPlace(s SessionBridge, st *MasterPanelState) {
	target := findSelectedMasterTarget(s, st)
	if target == nil {
		st.TargetID = 0
	}

	s.SendUIText(ReforgeFormBase, "法宝洗炼_@操作_@返回")
	s.SendUIText(ReforgeBtnDo, "0洗炼法宝")

	statusText := "0请放入法宝或点击下方背包选择"
	effectText := "9特效：—"
	if target != nil {
		colorDigit := forgeTitleColorDigit(target.Quality)
		statusText = fmt.Sprintf("%d%s%s %d级", colorDigit, target.Name, formatMasterLocationSuffix(target.IsEquipped), target.RequiredLevel)
		if len(target.Effects) > 0 {
			parts := make([]string, 0, len(target.Effects))
			for _, eff := range target.Effects {
				parts = append(parts, FormatEffectLine(eff))
			}
			effectText = "4特效：" + strings.Join(parts, " ")
		} else {
			effectText = "9特效：暂无祭宝特效"
		}
	}

	totalCoins := s.GetReserveCoins() + s.GetSilver()
	costPrefix := "0"
	if s.GetAura() < ReforgeAuraCost || totalCoins < ReforgeCoinCost {
		costPrefix = "2"
	}
	costText := fmt.Sprintf("%s需灵气%d 币%d (灵:%d 储:%d)",
		costPrefix, ReforgeAuraCost, ReforgeCoinCost, s.GetAura(), s.GetReserveCoins())

	s.SendUIText(ReforgeSlotTable, formatMasterSlotSpec(target))
	s.SendUIText(ReforgeStatusLabel, statusText)
	s.SendUIText(ReforgeEffectLabel, effectText)
	s.SendUIText(ReforgeCostLabel, costText)
	s.SendUIText(ReforgeBagTable, s.RenderEquipAppendBagCells())
}

// HandleImproveUIForm 处理 Form 196 法宝改良窗体交互事件
func HandleImproveUIForm(s SessionBridge, st *MasterPanelState, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || st == nil {
		return
	}
	if subCmd == 5 {
		st.Close()
		s.ClearSilverFallbackConfirm()
		return
	}
	st.PageOpen = true
	st.ActiveForm = ImproveFormID

	if resourceID == ImproveSoftRight || resourceID == ui.SkillSoftRight {
		closeMasterPage(s, st)
		return
	}

	switch resourceID {
	case ImproveBagTable:
		handleMasterBagClick(s, st, pkt, extra, true, func() { refreshImproveInPlace(s, st) })
	case ImproveSlotTable:
		handleMasterSlotClick(s, st, pkt, func() { doMasterSocket(s, st) }, func() { refreshImproveInPlace(s, st) })
	case ImproveGemSlotTable:
		handleImproveGemSlotClick(s, st, pkt)
	case ImproveBtnSocket, ImproveSoftLeft:
		doMasterSocket(s, st)
	case ImproveBtnInlay:
		doMasterInlay(s, st)
	case ImproveBtnExtract:
		doMasterExtract(s, st)
	case ImproveBtnInspect:
		inspectSelectedMasterTarget(s, st, func() { refreshImproveInPlace(s, st) })
	case ImproveBtnClear:
		s.ClearSilverFallbackConfirm()
		st.TargetID = 0
		st.GemID = 0
		refreshImproveInPlace(s, st)
	default:
		refreshImproveInPlace(s, st)
	}
}

// HandleAppendUIForm 处理 Form 197 法宝追加窗体交互事件
func HandleAppendUIForm(s SessionBridge, st *MasterPanelState, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || st == nil {
		return
	}
	if subCmd == 5 {
		st.Close()
		s.ClearSilverFallbackConfirm()
		return
	}
	st.PageOpen = true
	st.ActiveForm = AppendFormID

	if resourceID == AppendSoftRight || resourceID == ui.SkillSoftRight {
		closeMasterPage(s, st)
		return
	}

	switch resourceID {
	case AppendBagTable:
		handleMasterBagClick(s, st, pkt, extra, false, func() { refreshAppendInPlace(s, st) })
	case AppendSlotTable:
		handleMasterSlotClick(s, st, pkt, func() { doMasterAppend(s, st) }, func() { refreshAppendInPlace(s, st) })
	case AppendFireSlotTable:
		handleAppendFireSlotClick(s, st)
	case AppendBtnDo, AppendSoftLeft:
		doMasterAppend(s, st)
	case AppendBtnInspect:
		inspectSelectedMasterTarget(s, st, func() { refreshAppendInPlace(s, st) })
	case AppendBtnClear:
		s.ClearSilverFallbackConfirm()
		st.TargetID = 0
		refreshAppendInPlace(s, st)
	default:
		refreshAppendInPlace(s, st)
	}
}

// HandleReforgeUIForm 处理 Form 198 法宝洗炼窗体交互事件
func HandleReforgeUIForm(s SessionBridge, st *MasterPanelState, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || st == nil {
		return
	}
	if subCmd == 5 {
		st.Close()
		s.ClearSilverFallbackConfirm()
		return
	}
	st.PageOpen = true
	st.ActiveForm = ReforgeFormID

	if resourceID == ReforgeSoftRight || resourceID == ui.SkillSoftRight {
		closeMasterPage(s, st)
		return
	}

	switch resourceID {
	case ReforgeBagTable:
		handleMasterBagClick(s, st, pkt, extra, false, func() { refreshReforgeInPlace(s, st) })
	case ReforgeSlotTable:
		handleMasterSlotClick(s, st, pkt, func() { doMasterReforge(s, st) }, func() { refreshReforgeInPlace(s, st) })
	case ReforgeBtnDo, ReforgeSoftLeft:
		doMasterReforge(s, st)
	case ReforgeBtnInspect:
		inspectSelectedMasterTarget(s, st, func() { refreshReforgeInPlace(s, st) })
	case ReforgeBtnClear:
		s.ClearSilverFallbackConfirm()
		st.TargetID = 0
		refreshReforgeInPlace(s, st)
	default:
		refreshReforgeInPlace(s, st)
	}
}

func handleMasterBagClick(s SessionBridge, st *MasterPanelState, pkt *protocol.Packet, extra int32, allowGem bool, refresh func()) {
	s.ClearSilverFallbackConfirm()
	pickedFabaoID, pickedGemID, notice, inspected := s.HandleMasterBagClick(pkt, extra, allowGem)
	if inspected {
		return
	}
	if pickedFabaoID > 0 {
		st.TargetID = pickedFabaoID
		refresh()
		return
	}
	if pickedGemID > 0 {
		st.GemID = pickedGemID
		refresh()
		return
	}
	if notice != "" {
		s.SendNotice(notice)
	}
	refresh()
}

func handleMasterSlotClick(s SessionBridge, st *MasterPanelState, pkt *protocol.Packet, primaryAction func(), refresh func()) {
	actionCode := int64(0)
	if pkt != nil && len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	if actionCode == 4 {
		s.ClearSilverFallbackConfirm()
		if cycleEquippedTarget(s, st) {
			refresh()
		}
		return
	}

	target := findSelectedMasterTarget(s, st)
	if target == nil {
		st.TargetID = 0
		s.SendNotice("请先放入法宝或切换已佩戴法宝")
		refresh()
		return
	}

	switch actionCode {
	case 1:
		primaryAction()
	case 2:
		s.ClearSilverFallbackConfirm()
		s.InspectItemByID(target.InstanceID)
	case 3:
		s.ClearSilverFallbackConfirm()
		st.TargetID = 0
		refresh()
	default:
		s.InspectItemByID(target.InstanceID)
	}
}

func handleImproveGemSlotClick(s SessionBridge, st *MasterPanelState, pkt *protocol.Packet) {
	if st.GemID <= 0 {
		s.SendNotice("请先在下方背包选择要镶嵌的灵石")
		refreshImproveInPlace(s, st)
		return
	}

	actionCode := int64(0)
	if pkt != nil && len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	switch actionCode {
	case 1:
		doMasterInlay(s, st)
	case 2:
		if gem, ok := s.FindBagGemView(st.GemID); ok && gem != nil {
			s.InspectItemByID(gem.InstanceID)
		} else {
			st.GemID = 0
			refreshImproveInPlace(s, st)
		}
	case 3:
		st.GemID = 0
		refreshImproveInPlace(s, st)
	default:
		refreshImproveInPlace(s, st)
	}
}

func handleAppendFireSlotClick(s SessionBridge, st *MasterPanelState) {
	fireTier := int8(1)
	if target := findSelectedMasterTarget(s, st); target != nil {
		if t, _, _, ok := AppendCost(target.AppendLevel); ok {
			fireTier = t
		} else {
			fireTier = 5
		}
	}
	if fireTpl, ok := config.GetFireEssenceTemplateByTier(fireTier); ok && fireTpl != nil {
		s.SendFireEssenceTemplateDetail(fireTpl)
	}
}

func inspectSelectedMasterTarget(s SessionBridge, st *MasterPanelState, refresh func()) {
	s.ClearSilverFallbackConfirm()
	target := findSelectedMasterTarget(s, st)
	if target == nil {
		s.SendNotice("请先放入要查看的法宝")
		refresh()
		return
	}
	s.InspectItemByID(target.InstanceID)
}

func doMasterSocket(s SessionBridge, st *MasterPanelState) {
	target := findSelectedMasterTarget(s, st)
	if target == nil {
		st.TargetID = 0
		s.SendNotice("请先选择一件法宝")
		refreshImproveInPlace(s, st)
		return
	}

	name, newSockets, isEquipped, err := s.DrillSocket(target.InstanceID)
	if err != nil {
		s.SendNotice(err.Error())
		refreshImproveInPlace(s, st)
		return
	}
	if isEquipped {
		s.SyncSceneRealmBadge()
	}
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("【%s】开孔成功，当前凹槽：%d/%d", name, newSockets, config.MaxEquipmentSockets))
	refreshImproveInPlace(s, st)
}

func doMasterInlay(s SessionBridge, st *MasterPanelState) {
	target := findSelectedMasterTarget(s, st)
	if target == nil {
		st.TargetID = 0
		s.SendNotice("请先选择一件法宝")
		refreshImproveInPlace(s, st)
		return
	}
	if st.GemID <= 0 {
		s.SendNotice("请先在下方背包选择一颗灵石")
		refreshImproveInPlace(s, st)
		return
	}

	gemID := st.GemID
	fabaoName, slotIdx, gemName, syncPkt, gemConsumed, isEquipped, err := s.InlayGem(target.InstanceID, gemID)
	if err != nil {
		s.SendNotice(err.Error())
		refreshImproveInPlace(s, st)
		return
	}
	if syncPkt != nil {
		_ = s.SendPacket(syncPkt)
	}
	if gemConsumed {
		st.GemID = 0
	}
	if isEquipped {
		s.SyncSceneRealmBadge()
		s.SyncVitals()
	}
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("成功将【%s】镶嵌至【%s】凹槽%d", gemName, fabaoName, slotIdx))
	refreshImproveInPlace(s, st)
}

func doMasterExtract(s SessionBridge, st *MasterPanelState) {
	target := findSelectedMasterTarget(s, st)
	if target == nil {
		st.TargetID = 0
		s.SendNotice("请先选择一件法宝")
		refreshImproveInPlace(s, st)
		return
	}

	fabaoName, slotIdx, gemName, syncPkt, isEquipped, err := s.ExtractGem(target.InstanceID)
	if err != nil {
		s.SendNotice(err.Error())
		refreshImproveInPlace(s, st)
		return
	}
	if syncPkt != nil {
		_ = s.SendPacket(syncPkt)
	}
	if isEquipped {
		s.SyncSceneRealmBadge()
		s.SyncVitals()
	}
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("已从【%s】凹槽%d摘除【%s】并放回背包", fabaoName, slotIdx, gemName))
	refreshImproveInPlace(s, st)
}

func doMasterAppend(s SessionBridge, st *MasterPanelState) {
	target := findSelectedMasterTarget(s, st)
	if target == nil {
		st.TargetID = 0
		s.SendNotice("请先选择一件法宝")
		refreshAppendInPlace(s, st)
		return
	}

	confirmKey := fmt.Sprintf("fabao_append:%d", target.InstanceID)
	allowSilver := s.ConsumeSilverFallbackConfirm(confirmKey)
	name, oldLvl, newLvl, syncPkts, isEquipped, needConfirm, err := s.AppendFabao(target.InstanceID, allowSilver)
	if err != nil {
		if needConfirm {
			s.ArmSilverFallbackConfirm(confirmKey)
		}
		s.SendNotice(err.Error())
		refreshAppendInPlace(s, st)
		return
	}
	for _, p := range syncPkts {
		if p != nil {
			_ = s.SendPacket(p)
		}
	}
	s.SyncWealth()
	if isEquipped {
		s.SyncSceneRealmBadge()
		s.SyncVitals()
	}
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("【%s】追加成功：%d级 → %d级", name, oldLvl, newLvl))
	refreshAppendInPlace(s, st)
}

func doMasterReforge(s SessionBridge, st *MasterPanelState) {
	target := findSelectedMasterTarget(s, st)
	if target == nil {
		st.TargetID = 0
		s.SendNotice("请先选择一件法宝")
		refreshReforgeInPlace(s, st)
		return
	}

	confirmKey := fmt.Sprintf("fabao_reforge:%d", target.InstanceID)
	allowSilver := s.ConsumeSilverFallbackConfirm(confirmKey)
	name, newEffs, isEquipped, needConfirm, err := s.ReforgeEffects(target.InstanceID, allowSilver)
	if err != nil {
		if needConfirm {
			s.ArmSilverFallbackConfirm(confirmKey)
		}
		s.SendNotice(err.Error())
		refreshReforgeInPlace(s, st)
		return
	}
	s.SyncWealth()
	if isEquipped {
		s.SyncSceneRealmBadge()
	}
	_ = s.SavePlayer()
	parts := make([]string, 0, len(newEffs))
	for _, ef := range newEffs {
		parts = append(parts, FormatEffectLine(ef))
	}
	s.SendNotice(fmt.Sprintf("【%s】法宝洗炼完成：%s", name, strings.Join(parts, "，")))
	refreshReforgeInPlace(s, st)
}
