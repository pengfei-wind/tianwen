package fabao

import (
	"fmt"
	"strings"

	"tw_wind/config"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	// DefaultMasterNPCID 法宝大师默认 NPC 编号（西长安城）
	DefaultMasterNPCID int32 = 71008

	masterDialogNone               int8 = 0
	masterDialogMain               int8 = 1
	masterDialogCraftChooseType    int8 = 2
	masterDialogCraftConfirm       int8 = 3
	masterDialogExchangeSand       int8 = 4
	masterDialogExchangeConfirm    int8 = 5
	masterDialogChangeChooseSource int8 = 6
	masterDialogChangeChooseTarget int8 = 7
	masterDialogChangeConfirm      int8 = 8

	changeSourcePageSize = 5

	// emptySlotIconID 单张空槽底图，避免传入多帧图集导致整条切片平铺
	emptySlotIconID int32 = 5610000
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

// MasterPanelState 法宝大师菜单与升级、追加、洗炼、制造、兑换界面状态
type MasterPanelState struct {
	PageOpen               bool
	ActiveForm             int32
	PendingDialog          int8
	NpcID                  int32
	TargetID               int64
	CraftFabaoTemplateID   int32
	ExchangeSandTier       int8
	ChangeSourceID         int64
	ChangeTargetTemplateID int32
	ChangeCandidateIDs     []int64
	ChangeTargetOptions    []int32
	ChangePage             int
	ChangeReturnToCraft    bool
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
}

// ClearPendingDialog 清空法宝大师 Form 6 功能选择菜单标志
func (st *MasterPanelState) ClearPendingDialog() {
	st.PendingDialog = masterDialogNone
	st.CraftFabaoTemplateID = 0
	st.ExchangeSandTier = 0
	st.ChangeSourceID = 0
	st.ChangeTargetTemplateID = 0
	st.ChangeCandidateIDs = nil
	st.ChangeTargetOptions = nil
	st.ChangePage = 0
	st.ChangeReturnToCraft = false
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
	SkillName      string
	Effects        []EffectEntry
	IsEquipped     bool
}

// SessionBridge 法宝主界面与法宝大师工作台依赖的会话接口
type SessionBridge interface {
	SendPacket(pkt *protocol.Packet) error
	SendNotice(msg string)
	SendFloatingNotice(msg string)
	BroadcastGeneralSystemNotice(msg string)
	PlayerName() string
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
	SavePlayer() error
	InBattleLocked() bool
	BroadcastFabaoAppearance()

	GetReserveCoins() int64
	GetSilver() int64
	GetCultivation() int32
	GetAura() int32
	ForgeBagRowCount() int
	RenderEquipAppendBagCells() string
	CountFireEssenceByTier(tier int8) int32
	CountBagTemplate(templateID int32) int32

	EquippedFabaos() (slots [EquipSlotCount]*ItemView, displaySlot int8)
	BagFabaos() []*ItemView
	FindFabaoView(instanceID int64) (*ItemView, bool)
	InspectItemByID(instanceID int64)

	EquipToSlot(instanceID int64, slotIdx int) (name string, syncPkt *protocol.Packet, displayChanged bool, err error)
	UnequipSlot(slotIdx int) (name string, syncPkt *protocol.Packet, hidDisplay bool, err error)
	SetDisplaySlot(slotIdx int) (name string, err error)

	HandleMasterBagClick(pkt *protocol.Packet, extra int32) (pickedFabaoID int64, handledNotice string, inspected bool)
	DrillSocket(instanceID int64) (name string, sockets int8, isEquipped bool, err error)
	AppendFabao(instanceID int64, allowSilver bool) (name string, oldLvl, newLvl, dropped int16, succeeded, protected bool, syncPkts []*protocol.Packet, isEquipped bool, needConfirm bool, err error)
	ReforgeEffects(instanceID int64, allowSilver bool) (name string, skillName string, effects []EffectEntry, isEquipped bool, needConfirm bool, err error)
	CraftFabao(fabaoTemplateID int32) (name string, quality int8, level int16, syncPkts []*protocol.Packet, err error)
	ChangeFabaoTemplate(instanceID int64, targetTemplateID int32) (oldName, newName string, syncPkts []*protocol.Packet, isEquipped bool, displayChanged bool, err error)
	UpgradeFabaoLevel(instanceID int64) (name string, oldTier, newTier int, oldLvl, newLvl int16, syncPkts []*protocol.Packet, isEquipped bool, err error)
	UpgradeFabaoQuality(instanceID int64) (name string, oldQuality, newQuality int8, syncPkts []*protocol.Packet, isEquipped bool, err error)
	ExchangePolishForSand(sandTier int8) (sandName string, polishCost int32, syncPkts []*protocol.Packet, err error)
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
	s.SendTaskDialogPacket(0, 1, 2, "法宝升级")
	s.SendTaskDialogPacket(0, 2, 2, "法宝追加")
	s.SendTaskDialogPacket(0, 3, 2, "法宝洗炼")
	s.SendTaskDialogPacket(0, 4, 2, "法宝制造")
	s.SendTaskDialogPacket(0, 5, 2, "兑换法宝砂")
	s.SendTaskDialogPacket(0, 6, 2, "法宝更换")
	s.SendTaskDialogPacket(0, 7, 2, "再见。")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

func openExchangeSandMenu(s SessionBridge, st *MasterPanelState) {
	st.PendingDialog = masterDialogExchangeSand
	st.ExchangeSandTier = 0

	s.SendTaskDialogPacket(0, 0, 1, "消耗法宝打磨石可兑换法宝砂，请选择：")
	s.SendTaskDialogPacket(0, 1, 2, "一等法宝砂")
	s.SendTaskDialogPacket(0, 2, 2, "二等法宝砂")
	s.SendTaskDialogPacket(0, 3, 2, "三等法宝砂")
	s.SendTaskDialogPacket(0, 4, 2, "四等法宝砂")
	s.SendTaskDialogPacket(0, 5, 2, "返回上级")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

func openExchangeSandConfirmMenu(s SessionBridge, st *MasterPanelState, sandTier int8) {
	spec, ok := GetSandSpecByTier(sandTier)
	if !ok || spec == nil || spec.ExchangePolishCost <= 0 {
		openExchangeSandMenu(s, st)
		return
	}
	st.PendingDialog = masterDialogExchangeConfirm
	st.ExchangeSandTier = sandTier

	ownedPolish := s.CountBagTemplate(PolishStoneID)
	prompt := fmt.Sprintf("兑换1个%s%s*0需要消耗%d个法宝打磨石，当前拥有%d个，确定兑换吗？",
		config.QualityColorTag(spec.Quality), spec.Name, spec.ExchangePolishCost, ownedPolish)
	s.SendTaskDialogPacket(0, 0, 1, prompt)
	s.SendTaskDialogPacket(0, 1, 2, "确定兑换")
	s.SendTaskDialogPacket(0, 2, 2, "返回上级")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

func doMasterExchangeSand(s SessionBridge, st *MasterPanelState) {
	sandTier := st.ExchangeSandTier
	st.ClearPendingDialog()

	sandName, polishCost, syncPkts, err := s.ExchangePolishForSand(sandTier)
	if err != nil {
		s.SendNotice(err.Error())
		return
	}
	for _, pkt := range syncPkts {
		if pkt != nil {
			_ = s.SendPacket(pkt)
		}
	}
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("消耗%d个法宝打磨石，成功兑换1个【%s】！", polishCost, sandName))
}

func openCraftChooseTypeMenu(s SessionBridge, st *MasterPanelState) {
	st.PendingDialog = masterDialogCraftChooseType
	st.CraftFabaoTemplateID = 0

	s.SendTaskDialogPacket(0, 0, 1, "制造法宝需消耗1个一等法宝砂与50个法宝打磨石，请选择：")
	s.SendTaskDialogPacket(0, 1, 2, "昊天塔")
	s.SendTaskDialogPacket(0, 2, 2, "东皇钟")
	s.SendTaskDialogPacket(0, 3, 2, "昆仑镜")
	s.SendTaskDialogPacket(0, 4, 2, "崆峒印")
	s.SendTaskDialogPacket(0, 5, 2, "炼妖壶")
	s.SendTaskDialogPacket(0, 6, 2, "法宝更换")
	s.SendTaskDialogPacket(0, 7, 2, "返回上级")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

type changeSourceEntry struct {
	view  *ItemView
	label string
}

func collectChangeSourceEntries(s SessionBridge) []changeSourceEntry {
	slots, _ := s.EquippedFabaos()
	entries := make([]changeSourceEntry, 0, EquipSlotCount+len(s.BagFabaos()))
	for i, it := range slots {
		if it == nil {
			continue
		}
		entries = append(entries, changeSourceEntry{
			view:  it,
			label: fmt.Sprintf("%s(已佩%d栏 %s%d级)", it.Name, i+1, config.QualityTierName(it.Quality), it.RequiredLevel),
		})
	}
	for _, it := range s.BagFabaos() {
		if it == nil {
			continue
		}
		entries = append(entries, changeSourceEntry{
			view:  it,
			label: fmt.Sprintf("%s(背包 %s%d级)", it.Name, config.QualityTierName(it.Quality), it.RequiredLevel),
		})
	}
	return entries
}

func openChangeChooseSourceMenu(s SessionBridge, st *MasterPanelState, page int, returnToCraft bool) {
	entries := collectChangeSourceEntries(s)
	if len(entries) == 0 {
		s.SendNotice("当前未拥有可更换的法宝")
		if returnToCraft {
			openCraftChooseTypeMenu(s, st)
		} else {
			OpenMasterMenu(s, st, st.NpcID)
		}
		return
	}

	totalPages := (len(entries) + changeSourcePageSize - 1) / changeSourcePageSize
	if page < 0 {
		page = 0
	}
	if page >= totalPages {
		page = totalPages - 1
	}
	start := page * changeSourcePageSize
	end := start + changeSourcePageSize
	if end > len(entries) {
		end = len(entries)
	}

	st.PendingDialog = masterDialogChangeChooseSource
	st.ChangeSourceID = 0
	st.ChangeTargetTemplateID = 0
	st.ChangeTargetOptions = nil
	st.ChangePage = page
	st.ChangeReturnToCraft = returnToCraft
	st.ChangeCandidateIDs = make([]int64, 0, end-start)

	s.SendTaskDialogPacket(0, 0, 1, fmt.Sprintf("消耗%d个法宝打磨石可将法宝更换为其他法宝，请选择要更换的法宝：", ChangeTemplatePolishCost))
	idx := int8(1)
	for _, entry := range entries[start:end] {
		st.ChangeCandidateIDs = append(st.ChangeCandidateIDs, entry.view.InstanceID)
		s.SendTaskDialogPacket(0, idx, 2, entry.label)
		idx++
	}
	if page > 0 {
		s.SendTaskDialogPacket(0, idx, 2, "上一页")
		idx++
	}
	if end < len(entries) {
		s.SendTaskDialogPacket(0, idx, 2, "下一页")
		idx++
	}
	s.SendTaskDialogPacket(0, idx, 2, "返回上级")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

func openChangeChooseTargetMenu(s SessionBridge, st *MasterPanelState, sourceID int64) {
	srcView, ok := s.FindFabaoView(sourceID)
	if !ok || srcView == nil {
		openChangeChooseSourceMenu(s, st, st.ChangePage, st.ChangeReturnToCraft)
		return
	}
	srcKind := TemplateKindIndex(srcView.ProtoID)
	st.PendingDialog = masterDialogChangeChooseTarget
	st.ChangeSourceID = srcView.InstanceID
	st.ChangeTargetTemplateID = 0
	st.ChangeTargetOptions = make([]int32, 0, len(templates))

	s.SendTaskDialogPacket(0, 0, 1, fmt.Sprintf("已选择【%s】，请选择要更换成的目标法宝：", srcView.Name))
	idx := int8(1)
	for _, tpl := range AllTemplates() {
		if tpl == nil || tpl.KindIndex == srcKind {
			continue
		}
		st.ChangeTargetOptions = append(st.ChangeTargetOptions, tpl.TemplateID)
		s.SendTaskDialogPacket(0, idx, 2, tpl.Name)
		idx++
	}
	s.SendTaskDialogPacket(0, idx, 2, "返回上级")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

func openChangeConfirmMenu(s SessionBridge, st *MasterPanelState, targetTemplateID int32) {
	srcView, okSrc := s.FindFabaoView(st.ChangeSourceID)
	targetTpl, okTpl := GetTemplate(targetTemplateID)
	if !okSrc || srcView == nil || !okTpl || targetTpl == nil {
		openChangeChooseSourceMenu(s, st, st.ChangePage, st.ChangeReturnToCraft)
		return
	}
	st.PendingDialog = masterDialogChangeConfirm
	st.ChangeTargetTemplateID = targetTpl.TemplateID

	qTag := config.QualityColorTag(srcView.Quality)
	ownedPolish := s.CountBagTemplate(PolishStoneID)
	prompt := fmt.Sprintf("将%s%s*0更换为%s%s*0需要消耗%d个法宝打磨石，当前拥有%d个，确定更换吗？",
		qTag, srcView.Name, qTag, targetTpl.Name, ChangeTemplatePolishCost, ownedPolish)
	s.SendTaskDialogPacket(0, 0, 1, prompt)
	s.SendTaskDialogPacket(0, 1, 2, "确定更换")
	s.SendTaskDialogPacket(0, 2, 2, "返回上级")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

func doMasterChangeFabao(s SessionBridge, st *MasterPanelState) {
	sourceID := st.ChangeSourceID
	targetTplID := st.ChangeTargetTemplateID
	st.ClearPendingDialog()

	oldName, newName, syncPkts, isEquipped, displayChanged, err := s.ChangeFabaoTemplate(sourceID, targetTplID)
	if err != nil {
		s.SendNotice(err.Error())
		return
	}
	for _, pkt := range syncPkts {
		if pkt != nil {
			_ = s.SendPacket(pkt)
		}
	}
	if isEquipped {
		s.SyncVitals()
		s.SyncSceneRealmBadge()
		s.SendCharacterSkillList()
	}
	if displayChanged {
		s.BroadcastFabaoAppearance()
	}
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("法宝更换成功！消耗%d个法宝打磨石，【%s】已更换为【%s】！", ChangeTemplatePolishCost, oldName, newName))
}

func openCraftConfirmMenu(s SessionBridge, st *MasterPanelState, fabaoTemplateID int32) {
	tpl, okTpl := GetTemplate(fabaoTemplateID)
	sandSpec, okSand := GetSandSpecByTier(1)
	if !okTpl || tpl == nil || !okSand || sandSpec == nil {
		openCraftChooseTypeMenu(s, st)
		return
	}
	st.PendingDialog = masterDialogCraftConfirm
	st.CraftFabaoTemplateID = tpl.TemplateID

	qTag := config.QualityColorTag(config.QualityGood)
	qName := config.QualityTierName(config.QualityGood)
	prompt := fmt.Sprintf("制造%s%s*0【%s】需要%d个%s和%d个法宝打磨石，确定制造吗？",
		qTag, qName, tpl.Name, CraftSandCost, sandSpec.Name, CraftPolishStoneCost)
	s.SendTaskDialogPacket(0, 0, 1, prompt)
	s.SendTaskDialogPacket(0, 1, 2, "我要制造")
	s.SendTaskDialogPacket(0, 2, 2, "返回上级")
	s.SendTaskDialogPacket(0, 0, 100, "")
}

func doMasterCraftFabao(s SessionBridge, st *MasterPanelState) {
	fabaoTplID := st.CraftFabaoTemplateID
	st.ClearPendingDialog()

	name, quality, level, syncPkts, err := s.CraftFabao(fabaoTplID)
	if err != nil {
		s.SendNotice(err.Error())
		return
	}
	for _, pkt := range syncPkts {
		if pkt != nil {
			_ = s.SendPacket(pkt)
		}
	}
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("法宝制造成功！获得 %d 级%s【%s】，已放入随身背包！", level, config.QualityTierName(quality), name))
}

// HandleMasterDialog 处理法宝大师 Form 6 对话选项点击
func HandleMasterDialog(s SessionBridge, st *MasterPanelState, idxTask int8) {
	if s == nil || st == nil {
		return
	}
	npcID := st.NpcID
	dialog := st.PendingDialog

	switch dialog {
	case masterDialogMain:
		st.ClearPendingDialog()
		switch idxTask {
		case 1:
			OpenMasterForm(s, st, UpgradeFormID, npcID)
		case 2:
			OpenMasterForm(s, st, AppendFormID, npcID)
		case 3:
			OpenMasterForm(s, st, ReforgeFormID, npcID)
		case 4:
			openCraftChooseTypeMenu(s, st)
		case 5:
			openExchangeSandMenu(s, st)
		case 6:
			openChangeChooseSourceMenu(s, st, 0, false)
		}

	case masterDialogCraftChooseType:
		switch idxTask {
		case 1:
			openCraftConfirmMenu(s, st, TemplateHaoTianTaID)
		case 2:
			openCraftConfirmMenu(s, st, TemplateDongHuangID)
		case 3:
			openCraftConfirmMenu(s, st, TemplateKunLunJingID)
		case 4:
			openCraftConfirmMenu(s, st, TemplateKongTongYinID)
		case 5:
			openCraftConfirmMenu(s, st, TemplateLianYaoHuID)
		case 6:
			openChangeChooseSourceMenu(s, st, 0, true)
		case 7:
			OpenMasterMenu(s, st, npcID)
		default:
			st.ClearPendingDialog()
		}

	case masterDialogCraftConfirm:
		switch idxTask {
		case 1:
			doMasterCraftFabao(s, st)
		case 2:
			openCraftChooseTypeMenu(s, st)
		default:
			st.ClearPendingDialog()
		}

	case masterDialogExchangeSand:
		switch idxTask {
		case 1, 2, 3, 4:
			openExchangeSandConfirmMenu(s, st, idxTask)
		case 5:
			OpenMasterMenu(s, st, npcID)
		default:
			st.ClearPendingDialog()
		}

	case masterDialogExchangeConfirm:
		switch idxTask {
		case 1:
			doMasterExchangeSand(s, st)
		case 2:
			openExchangeSandMenu(s, st)
		default:
			st.ClearPendingDialog()
		}

	case masterDialogChangeChooseSource:
		candCount := len(st.ChangeCandidateIDs)
		entries := collectChangeSourceEntries(s)
		hasPrev := st.ChangePage > 0
		hasNext := (st.ChangePage+1)*changeSourcePageSize < len(entries)
		if idxTask >= 1 && int(idxTask) <= candCount {
			openChangeChooseTargetMenu(s, st, st.ChangeCandidateIDs[idxTask-1])
			return
		}
		curIdx := int8(candCount + 1)
		if hasPrev {
			if idxTask == curIdx {
				openChangeChooseSourceMenu(s, st, st.ChangePage-1, st.ChangeReturnToCraft)
				return
			}
			curIdx++
		}
		if hasNext {
			if idxTask == curIdx {
				openChangeChooseSourceMenu(s, st, st.ChangePage+1, st.ChangeReturnToCraft)
				return
			}
			curIdx++
		}
		if idxTask == curIdx {
			if st.ChangeReturnToCraft {
				openCraftChooseTypeMenu(s, st)
			} else {
				OpenMasterMenu(s, st, npcID)
			}
			return
		}
		st.ClearPendingDialog()

	case masterDialogChangeChooseTarget:
		optCount := len(st.ChangeTargetOptions)
		if idxTask >= 1 && int(idxTask) <= optCount {
			openChangeConfirmMenu(s, st, st.ChangeTargetOptions[idxTask-1])
			return
		}
		if idxTask == int8(optCount+1) {
			openChangeChooseSourceMenu(s, st, st.ChangePage, st.ChangeReturnToCraft)
			return
		}
		st.ClearPendingDialog()

	case masterDialogChangeConfirm:
		switch idxTask {
		case 1:
			doMasterChangeFabao(s, st)
		case 2:
			openChangeChooseTargetMenu(s, st, st.ChangeSourceID)
		default:
			st.ClearPendingDialog()
		}

	default:
		st.ClearPendingDialog()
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

func selectInitialMasterFabao(s SessionBridge) int64 {
	if id := selectInitialEquippedFabao(s); id > 0 {
		return id
	}
	for _, it := range s.BagFabaos() {
		if it != nil {
			return it.InstanceID
		}
	}
	return 0
}

func cycleAllFabaoTarget(s SessionBridge, st *MasterPanelState) bool {
	slots, _ := s.EquippedFabaos()
	candidates := make([]*ItemView, 0, EquipSlotCount+len(s.BagFabaos()))
	for _, it := range slots {
		if it != nil {
			candidates = append(candidates, it)
		}
	}
	for _, it := range s.BagFabaos() {
		if it != nil {
			candidates = append(candidates, it)
		}
	}
	if len(candidates) == 0 {
		s.SendNotice("当前没有可追加的法宝")
		return false
	}
	nextIdx := 0
	for i, it := range candidates {
		if it.InstanceID == st.TargetID || int32(it.InstanceID) == int32(st.TargetID) {
			nextIdx = (i + 1) % len(candidates)
			break
		}
	}
	st.TargetID = candidates[nextIdx].InstanceID
	return true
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
	case AppendFormID:
		st.TargetID = selectInitialMasterFabao(s)
		s.SendUIFormOpen(
			AppendFormID,
			"197.ui",
			BuildAppendUI(bagRows),
			AppendSlotPopupMenuSpec,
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
	case UpgradeFormID:
		s.SendUIFormOpen(
			UpgradeFormID,
			"199.ui",
			BuildUpgradeUI(bagRows),
			UpgradeSlotPopupMenuSpec,
			UpgradeBagPopupMenuSpec,
		)
		_ = s.SendPacket(UpgradePlainFlagsPacket())
		refreshUpgradeInPlace(s, st)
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

func refreshAppendInPlace(s SessionBridge, st *MasterPanelState) {
	target := findSelectedMasterTarget(s, st)
	if target == nil {
		st.TargetID = 0
	}

	s.SendUIText(AppendFormBase, "法宝追加_@确定_@返回")
	s.SendUIText(AppendBtnDo, "0确认追加")
	s.SendUIText(AppendBtnAutoProtect, "0自动添加保护符")
	s.SendUIText(AppendCostTitleLabel, "0追加消耗:")
	s.SendUIText(AppendProtectTitleLabel, "0追加保护符:")
	s.SendUIText(AppendProtectSlotTable, fmt.Sprintf("$%d@0@25", emptySlotIconID))
	s.SendUIText(AppendProtectDescLabel, "*0法宝追加保护符，可保护法宝_追加失败时不掉追加等级")

	owned := s.CountBagTemplate(AppendStoneID)
	stoneID := AppendStoneID
	fireSpec := fmt.Sprintf("#%d@0@25@%d", uint32(stoneID), stoneID)
	slotSpec := fmt.Sprintf("$%d@0@25", emptySlotIconID)
	statusText := "0请先选择法宝"
	costText := fmt.Sprintf("0法宝追加石×0 【剩余%d】", owned)
	dropText := "0失败等级降至: 0级"

	if target != nil {
		slotSpec = formatMasterSlotSpec(target)
		colorDigit := forgeTitleColorDigit(target.Quality)
		statusText = fmt.Sprintf("%d%s", colorDigit, FormatFabaoDisplayTitle(target.Name, target.RequiredLevel, target.AppendLevel))

		if _, stoneCount, coinCost, ok := AppendCost(target.AppendLevel); ok {
			totalCoins := s.GetReserveCoins() + s.GetSilver()
			prefix := "0"
			if owned < stoneCount || totalCoins < coinCost {
				prefix = "2"
			}
			costText = fmt.Sprintf("%s法宝追加石×%d 【剩余%d】", prefix, stoneCount, owned)
			dropText = fmt.Sprintf("0失败等级降至: %d级", AppendFailDisplayLevel(target.AppendLevel))
		} else {
			costText = "3已达追加上限"
			dropText = fmt.Sprintf("0失败等级降至: %d级", MaxAppendLevel)
		}
	}

	s.SendUIText(AppendSlotTable, slotSpec)
	s.SendUIText(AppendFireSlotTable, fireSpec)
	s.SendUIText(AppendStatusLabel, statusText)
	s.SendUIText(AppendCostLabel, costText)
	s.SendUIText(AppendDropLabel, dropText)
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
		if target.SkillName != "" {
			statusText = fmt.Sprintf("%d%s%s 特技:%s", colorDigit, target.Name, formatMasterLocationSuffix(target.IsEquipped), target.SkillName)
		} else {
			statusText = fmt.Sprintf("%d%s%s %d级", colorDigit, target.Name, formatMasterLocationSuffix(target.IsEquipped), target.RequiredLevel)
		}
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
	costText := fmt.Sprintf("%s需灵气%d 币%d", costPrefix, ReforgeAuraCost, ReforgeCoinCost)

	s.SendUIText(ReforgeSlotTable, formatMasterSlotSpec(target))
	s.SendUIText(ReforgeStatusLabel, statusText)
	s.SendUIText(ReforgeEffectLabel, effectText)
	s.SendUIText(ReforgeCostLabel, costText)
	s.SendUIText(ReforgeBagTable, s.RenderEquipAppendBagCells())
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
		handleMasterBagClick(s, st, pkt, extra, func() { refreshAppendInPlace(s, st) })
	case AppendSlotTable:
		handleAppendSlotClick(s, st, pkt)
	case AppendFireSlotTable:
		handleAppendFireSlotClick(s, st)
	case AppendBtnAutoProtect, AppendProtectSlotTable:
		s.SendNotice("法宝追加保护符暂未开放")
		refreshAppendInPlace(s, st)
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
		handleMasterBagClick(s, st, pkt, extra, func() { refreshReforgeInPlace(s, st) })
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

func handleMasterBagClick(s SessionBridge, st *MasterPanelState, pkt *protocol.Packet, extra int32, refresh func()) {
	s.ClearSilverFallbackConfirm()
	pickedFabaoID, notice, inspected := s.HandleMasterBagClick(pkt, extra)
	if inspected {
		return
	}
	if pickedFabaoID > 0 {
		st.TargetID = pickedFabaoID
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

func handleAppendSlotClick(s SessionBridge, st *MasterPanelState, pkt *protocol.Packet) {
	actionCode := int64(0)
	if pkt != nil && len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}

	target := findSelectedMasterTarget(s, st)
	if target == nil || actionCode == 4 {
		s.ClearSilverFallbackConfirm()
		if cycleAllFabaoTarget(s, st) {
			refreshAppendInPlace(s, st)
		}
		return
	}

	switch actionCode {
	case 1:
		doMasterAppend(s, st)
	case 2:
		s.ClearSilverFallbackConfirm()
		s.InspectItemByID(target.InstanceID)
	case 3:
		s.ClearSilverFallbackConfirm()
		st.TargetID = 0
		refreshAppendInPlace(s, st)
	default:
		s.InspectItemByID(target.InstanceID)
	}
}

func handleAppendFireSlotClick(s SessionBridge, st *MasterPanelState) {
	if spec, ok := GetMaterialSpec(AppendStoneID); ok && spec != nil {
		owned := s.CountBagTemplate(AppendStoneID)
		s.SendItemDetailPacket(spec.TemplateID, FormatMaterialDetailDescription(spec, owned))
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
		refreshUpgradeInPlace(s, st)
		return
	}

	name, newSockets, isEquipped, err := s.DrillSocket(target.InstanceID)
	if err != nil {
		s.SendNotice(err.Error())
		refreshUpgradeInPlace(s, st)
		return
	}
	if isEquipped {
		s.SyncSceneRealmBadge()
	}
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("【%s】开孔成功，当前凹槽：%d/%d", name, newSockets, config.MaxEquipmentSockets))
	refreshUpgradeInPlace(s, st)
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
	name, oldLvl, newLvl, dropped, succeeded, protected, syncPkts, isEquipped, needConfirm, err := s.AppendFabao(target.InstanceID, allowSilver)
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
	switch {
	case succeeded:
		s.SendNotice(fmt.Sprintf("【%s】追加成功：%d级 → %d级", name, oldLvl, newLvl))
		if ShouldBroadcastAppendMilestone(newLvl, succeeded) {
			s.BroadcastGeneralSystemNotice(FormatAppendMilestoneBroadcast(s.PlayerName(), name, newLvl))
		}
	case dropped > 0 && protected:
		s.SendNotice(fmt.Sprintf("【%s】追加失败，触发保级保护：%d级 → %d级", name, oldLvl, newLvl))
	case dropped > 0:
		s.SendNotice(fmt.Sprintf("【%s】追加失败，等级回落：%d级 → %d级", name, oldLvl, newLvl))
	case protected:
		s.SendNotice(fmt.Sprintf("【%s】追加失败，触发保级保护维持 %d级", name, newLvl))
	default:
		s.SendNotice(fmt.Sprintf("【%s】追加失败，等级维持 %d级", name, newLvl))
	}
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
	name, skillName, newEffs, isEquipped, needConfirm, err := s.ReforgeEffects(target.InstanceID, allowSilver)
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
		s.SendCharacterSkillList()
		s.SyncSceneRealmBadge()
	}
	_ = s.SavePlayer()
	parts := make([]string, 0, len(newEffs))
	for _, ef := range newEffs {
		parts = append(parts, FormatEffectLine(ef))
	}
	if skillName != "" {
		s.SendNotice(fmt.Sprintf("【%s】洗炼完成：特技【%s】，%s", name, skillName, strings.Join(parts, "，")))
	} else {
		s.SendNotice(fmt.Sprintf("【%s】法宝洗炼完成：%s", name, strings.Join(parts, "，")))
	}
	refreshReforgeInPlace(s, st)
}

func sandShortName(tier int8) string {
	switch tier {
	case 1:
		return "一等砂"
	case 2:
		return "二等砂"
	case 3:
		return "三等砂"
	case 4:
		return "四等砂"
	default:
		return "法宝砂"
	}
}

func refreshUpgradeInPlace(s SessionBridge, st *MasterPanelState) {
	target := findSelectedMasterTarget(s, st)
	if target == nil {
		st.TargetID = 0
	}

	s.SendUIText(UpgradeFormBase, "法宝升级_@操作_@返回")
	s.SendUIText(UpgradeBtnDo, "0法宝升级")
	s.SendUIText(UpgradeBtnQuality, "0法宝升品")
	s.SendUIText(UpgradeBtnSocket, "0开启凹槽")

	ownedPolish := s.CountBagTemplate(PolishStoneID)
	polishID := PolishStoneID
	polishSpec := fmt.Sprintf("#%d@%d@0@%d", uint32(polishID), ownedPolish, polishID)
	statusText := "0请放入法宝或点击下方背包选择"
	costText := "9升级：—"
	resText := fmt.Sprintf("9打磨石:%d", ownedPolish)

	if target != nil {
		colorDigit := forgeTitleColorDigit(target.Quality)
		curTier, _, _, polishCost, ok := UpgradeCost(target.RequiredLevel)
		statusText = fmt.Sprintf("%d%s%s %d阶%d级 孔:%d/%d",
			colorDigit, target.Name, formatMasterLocationSuffix(target.IsEquipped), curTier, target.RequiredLevel, target.SocketCount, config.MaxEquipmentSockets)
		if ok {
			prefix := "0"
			if ownedPolish < polishCost {
				prefix = "2"
			}
			costText = fmt.Sprintf("%s升级:打磨石 %d/%d", prefix, ownedPolish, polishCost)
		} else {
			costText = fmt.Sprintf("3已达最高阶 %d阶%d级", MaxTier, MaxLevel)
		}

		if target.Quality < config.QualityImmortal {
			qTier := target.Quality
			if qTier < config.QualityCommon {
				qTier = config.QualityCommon
			}
			if sandSpec, okSand := GetSandSpecByTier(qTier); okSand && sandSpec != nil {
				ownedSand := s.CountBagTemplate(sandSpec.TemplateID)
				qPrefix := "0"
				if ownedSand < QualitySandCost {
					qPrefix = "2"
				}
				resText = fmt.Sprintf("%s升品:%s %d/%d",
					qPrefix, sandShortName(qTier), ownedSand, QualitySandCost)
			}
		} else {
			resText = fmt.Sprintf("9已达仙品  打磨石:%d", ownedPolish)
		}
	}

	s.SendUIText(UpgradeSlotTable, formatMasterSlotSpec(target))
	s.SendUIText(UpgradePolishSlotTable, polishSpec)
	s.SendUIText(UpgradeStatusLabel, statusText)
	s.SendUIText(UpgradeCostLabel, costText)
	s.SendUIText(UpgradeResLabel, resText)
	s.SendUIText(UpgradeBagTable, s.RenderEquipAppendBagCells())
}

// HandleUpgradeUIForm 处理 Form 199 法宝升级窗体交互事件（含法宝升级、法宝升品、开启凹槽）
func HandleUpgradeUIForm(s SessionBridge, st *MasterPanelState, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s == nil || st == nil {
		return
	}
	if subCmd == 5 {
		st.Close()
		s.ClearSilverFallbackConfirm()
		return
	}
	st.PageOpen = true
	st.ActiveForm = UpgradeFormID

	if resourceID == UpgradeSoftRight || resourceID == ui.SkillSoftRight {
		closeMasterPage(s, st)
		return
	}

	switch resourceID {
	case UpgradeBagTable:
		handleMasterBagClick(s, st, pkt, extra, func() { refreshUpgradeInPlace(s, st) })
	case UpgradeSlotTable:
		handleUpgradeSlotClick(s, st, pkt)
	case UpgradePolishSlotTable:
		handleUpgradePolishSlotClick(s)
	case UpgradeBtnDo, UpgradeSoftLeft:
		doMasterUpgrade(s, st)
	case UpgradeBtnQuality:
		doMasterQualityUpgrade(s, st)
	case UpgradeBtnSocket:
		doMasterSocket(s, st)
	case UpgradeBtnInspect:
		inspectSelectedMasterTarget(s, st, func() { refreshUpgradeInPlace(s, st) })
	case UpgradeBtnClear:
		st.TargetID = 0
		refreshUpgradeInPlace(s, st)
	default:
		refreshUpgradeInPlace(s, st)
	}
}

func handleUpgradeSlotClick(s SessionBridge, st *MasterPanelState, pkt *protocol.Packet) {
	actionCode := int64(0)
	if pkt != nil && len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}
	switch actionCode {
	case 5:
		doMasterQualityUpgrade(s, st)
		return
	case 6:
		doMasterSocket(s, st)
		return
	}
	handleMasterSlotClick(s, st, pkt, func() { doMasterUpgrade(s, st) }, func() { refreshUpgradeInPlace(s, st) })
}

func handleUpgradePolishSlotClick(s SessionBridge) {
	if spec, ok := GetMaterialSpec(PolishStoneID); ok && spec != nil {
		owned := s.CountBagTemplate(PolishStoneID)
		s.SendItemDetailPacket(spec.TemplateID, FormatMaterialDetailDescription(spec, owned))
	}
}

func doMasterUpgrade(s SessionBridge, st *MasterPanelState) {
	target := findSelectedMasterTarget(s, st)
	if target == nil {
		st.TargetID = 0
		s.SendNotice("请先选择一件法宝")
		refreshUpgradeInPlace(s, st)
		return
	}

	name, oldTier, newTier, oldLvl, newLvl, syncPkts, isEquipped, err := s.UpgradeFabaoLevel(target.InstanceID)
	if err != nil {
		s.SendNotice(err.Error())
		refreshUpgradeInPlace(s, st)
		return
	}
	for _, p := range syncPkts {
		if p != nil {
			_ = s.SendPacket(p)
		}
	}
	if isEquipped {
		s.SyncSceneRealmBadge()
		s.SyncVitals()
	}
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("【%s】升级成功：%d阶(%d级) → %d阶(%d级)", name, oldTier, oldLvl, newTier, newLvl))
	refreshUpgradeInPlace(s, st)
}

func doMasterQualityUpgrade(s SessionBridge, st *MasterPanelState) {
	target := findSelectedMasterTarget(s, st)
	if target == nil {
		st.TargetID = 0
		s.SendNotice("请先选择一件法宝")
		refreshUpgradeInPlace(s, st)
		return
	}

	name, oldQ, newQ, syncPkts, isEquipped, err := s.UpgradeFabaoQuality(target.InstanceID)
	if err != nil {
		s.SendNotice(err.Error())
		refreshUpgradeInPlace(s, st)
		return
	}
	for _, p := range syncPkts {
		if p != nil {
			_ = s.SendPacket(p)
		}
	}
	if isEquipped {
		s.SyncVitals()
		s.SyncSceneRealmBadge()
	}
	_ = s.SavePlayer()
	s.SendNotice(fmt.Sprintf("法宝升品成功！【%s】由%s进阶为%s！", name, config.QualityTierName(oldQ), config.QualityTierName(newQ)))
	refreshUpgradeInPlace(s, st)
}
