package npc

import (
	"fmt"
	"math"
	"strings"
	"tw_wind/config"
	"tw_wind/lib/protocol"
)

// SessionBridge NPC 交互所需的会话操作接口
type SessionBridge interface {
	SendPacket(pkt *protocol.Packet) error
	SendNotice(msg string)
	SendSysMsg(msg string)
	GetPlayer() PlayerBridge
	SwitchScene(targetMapID int32, targetX, targetY int16) bool
	SyncWealth()
	SyncExperience()
	SavePlayer() error
	StartTrialBattle(npc *Definition) bool
	OpenForgeWorkshop(npc *Definition) bool
	OpenWingExpertWorkshop(npc *Definition) bool
	ArmSilverFallbackConfirm(actionKey string)
	ConsumeSilverFallbackConfirm(actionKey string) bool
}

// SilverFallbackDialogBridge 储备金不足改用银两扣款时的确认弹窗接口
type SilverFallbackDialogBridge interface {
	PromptShopSilverFallback(npcID, prototypeID, quantity int32, prompt string)
}

// BagCapacityChecker 购买前的背包容量校验接口
type BagCapacityChecker interface {
	CheckBagCapacityForPurchase(prototypeID int32, isGear bool, quantity int32) (canFit bool, maxCanFit int32, neededSlots int, freeSlots int)
}

// MaterialSynthBridge 打开材料合成与分解菜单的会话扩展接口
type MaterialSynthBridge interface {
	OpenMaterialSynthMenu(npcID int32)
}

// WarehouseBridge 打开仓库管家菜单的会话扩展接口
type WarehouseBridge interface {
	OpenWarehouseMenu(npcID int32)
}

// EquipCraftBridge 打开装备锻造大师目录菜单的会话扩展接口
type EquipCraftBridge interface {
	OpenEquipCraftMenu(npcID int32)
}

// YunyouPotentialBridge 打开云游真人潜能兑换菜单的会话扩展接口
type YunyouPotentialBridge interface {
	OpenYunyouPotentialMenu(npcID int32)
}

// ForgeMenuBridge 打开天工铸造师功能选择菜单的会话扩展接口
type ForgeMenuBridge interface {
	OpenForgeMenu(npcID int32)
}

// AppraiseMasterMenuBridge 打开长安城鉴定大师功能菜单的会话扩展接口
type AppraiseMasterMenuBridge interface {
	OpenAppraiseMasterMenu(npcID int32)
}

// WingExpertMenuBridge 打开羽翼专家功能选择菜单的会话扩展接口
type WingExpertMenuBridge interface {
	OpenWingExpertMenu(npcID int32)
}

// FabaoMasterMenuBridge 打开法宝大师功能选择菜单的会话扩展接口
type FabaoMasterMenuBridge interface {
	OpenFabaoMasterMenu(npcID int32)
}

// TowerEntryBridge 打开玲珑妖塔副本入口菜单的会话扩展接口
type TowerEntryBridge interface {
	OpenTowerEntryMenu(npcID int32)
}

// ChefuMenuBridge 打开车夫传送菜单的会话扩展接口
type ChefuMenuBridge interface {
	OpenChefuMenu(npcID int32)
}

// CostumeReforgeMenuBridge 打开时装洗炼菜单或面板的会话扩展接口
type CostumeReforgeMenuBridge interface {
	OpenCostumeReforgeMenu(npcID int32)
}

// CostumeReforgePanelBridge 直接打开时装洗炼面板的会话扩展接口
type CostumeReforgePanelBridge interface {
	OpenCostumeReforgePanel(npcID int32)
}

// PlayerBridge NPC 交互所需的玩家数据读写接口
type PlayerBridge interface {
	GetID() int32
	GetName() string
	GetLevel() int8
	GetSilver() int64
	AddSilver(amount int64)
	DeductSilver(amount int64) bool
	GetReserveCoins() int64
	AddReserveCoins(amount int64)
	SpendCoinWithReserveFirst(amount int64, allowSilverFallback bool) (usedReserve int64, usedSilver int64, needConfirm bool, ok bool)
	GetCrystals() int32
	AddCrystals(amount int32)
	DeductCrystals(amount int32) bool
	GetExp() int64
	AddExp(amount int64)
	GetPosition() (mapID int32, x, y int16)
	EquipGear(info EquippedItemInfo) error
	AddBagGear(info EquippedItemInfo) error
	AddBagConsumable(prototypeID int32, name string, count int32, description string) error
	CanClaimDailyReward(npcID int32, maxDaily int) bool
	RecordDailyRewardClaim(npcID int32)
	GetFirstGear() (*EquippedItemInfo, bool)
	EnhanceGear() (*EquippedItemInfo, error)
	GetCombatPower() int32
}

// ActionContext 单次 NPC 交互上下文
type ActionContext struct {
	Session SessionBridge
	Player  PlayerBridge
	NPC     *Definition
	SubCmd  int8
}

// ActionHandler NPC 交互处理器接口
type ActionHandler interface {
	Category() Category
	OnClick(ctx *ActionContext) error
	OnConfirm(ctx *ActionContext) error
	OnPurchase(ctx *ActionContext, prototypeID int32, quantity int32) error
}

// BaseHandler ActionHandler 的默认空实现
type BaseHandler struct {
	cat Category
}

func (h *BaseHandler) Category() Category {
	return h.cat
}

func (h *BaseHandler) OnClick(ctx *ActionContext) error {
	return nil
}

func (h *BaseHandler) OnConfirm(ctx *ActionContext) error {
	return nil
}

func (h *BaseHandler) OnPurchase(ctx *ActionContext, prototypeID int32, quantity int32) error {
	ctx.Session.SendNotice("该角色暂不支持商品选购。")
	return nil
}

// sendInteractionReceipt 发送交互确认包（OpCode 2405 SubCmd 3）
func sendInteractionReceipt(session SessionBridge) error {
	pkt := protocol.NewPacket(protocol.OpNPCInteract)
	pkt.AddByte(3)
	return session.SendPacket(pkt)
}

// sendConfirmationDialog 发送 NPC 确认弹窗（OpCode 1176 SubCmd 4）
func sendConfirmationDialog(session SessionBridge, npcID int32, prompt string) error {
	pkt := protocol.NewPacket(protocol.OpNPCDialog)
	pkt.AddByte(4)
	pkt.AddInt(npcID)
	pkt.AddString(prompt)
	return session.SendPacket(pkt)
}

// ShopActionHandler 商店类 NPC 处理器
type ShopActionHandler struct {
	BaseHandler
}

func NewShopActionHandler() *ShopActionHandler {
	return &ShopActionHandler{BaseHandler: BaseHandler{cat: CategoryShop}}
}

// OnClick 发送交互确认、相机窗口包及商店货单
func (h *ShopActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}

	if ctx.NPC.Shop == nil || len(ctx.NPC.Shop.Goods) == 0 {
		ctx.Session.SendNotice("掌柜盘点存货中，暂无货品上架。")
		return nil
	}

	anchorX, anchorY := ctx.NPC.X, ctx.NPC.Y
	if ctx.NPC.MapID == 0 {
		_, anchorX, anchorY = ctx.Player.GetPosition()
	}

	// 打开商店窗体（OpCode 1010，Form 7，SubCmd 250）
	openPkt := protocol.NewPacket(protocol.OpCameraAnchor)
	openPkt.AddInt(ctx.NPC.ID)
	openPkt.AddInt(ctx.Player.GetID())
	openPkt.AddShort(anchorX)
	openPkt.AddShort(0)
	openPkt.AddShort(anchorY)
	openPkt.AddInt(7)
	openPkt.AddShort(250)
	if err := ctx.Session.SendPacket(openPkt); err != nil {
		return err
	}

	goods := ctx.NPC.Shop.Goods
	isCrystalShop := len(goods) > 0 && goods[0].PriceCrystal > 0 && goods[0].PriceSilver <= 0
	if isCrystalShop {
		// 仙晶商店使用 OpCode 1508 SubCmd 2 切到仙晶结算模式（v.f = 4），再用 SubCmd 1 下发商品；
		// 不能发 OpCode 1033，否则客户端 s.B(z2) 会触发 7032/7034/7035 按键导致顶部重叠
		modePkt := protocol.NewPacket(protocol.OpMallPacket)
		modePkt.AddByte(2)
		if err := ctx.Session.SendPacket(modePkt); err != nil {
			return err
		}

		mallListPkt := protocol.NewPacket(protocol.OpMallPacket)
		mallListPkt.AddByte(1)
		mallListPkt.AddByte(int8(len(goods)))
		for idx, item := range goods {
			price := item.PriceCrystal
			if price <= 0 {
				price = item.PriceSilver
			}
			mallListPkt.AddInt(item.PrototypeID)
			mallListPkt.AddByte(1)
			mallListPkt.AddInt(price)
			mallListPkt.AddShort(int16(idx))
			mallListPkt.AddString(item.Name)
			mallListPkt.AddShort(1)
			mallListPkt.AddByte(3)
			mallListPkt.AddString("")
			mallListPkt.AddInt(0)
			mallListPkt.AddInt(item.PrototypeID)
			mallListPkt.AddInt(0)
			mallListPkt.AddString("")
			mallListPkt.AddByte(0)
		}
		return ctx.Session.SendPacket(mallListPkt)
	}

	// 普通银两商店下发商品清单（OpCode 1033）
	listPkt := protocol.NewPacket(protocol.OpShopPacket)
	listPkt.AddInt(ctx.NPC.ID)
	listPkt.AddInt(0)
	listPkt.AddInt(0)
	listPkt.AddInt(0)
	listPkt.AddShort(int16(len(goods)))
	for _, item := range goods {
		price := item.PriceSilver
		name := item.Name
		if price <= 0 && item.PriceCrystal > 0 {
			price = item.PriceCrystal
		}
		listPkt.AddInt(item.PrototypeID)
		listPkt.AddInt(price)
		listPkt.AddString(name)
		listPkt.AddShort(0)
		listPkt.AddShort(1)
		listPkt.AddInt(0)
		listPkt.AddInt(0)
	}
	for i := 0; i < 6; i++ {
		listPkt.AddInt(0)
	}
	return ctx.Session.SendPacket(listPkt)
}

// OnPurchase 校验限购与背包空间后扣款并派发装备或道具
func (h *ShopActionHandler) OnPurchase(ctx *ActionContext, prototypeID int32, quantity int32) error {
	if quantity <= 0 {
		ctx.Session.SendNotice("购买失败：购买数量必须大于零。")
		return nil
	}

	if ctx.NPC.Shop == nil {
		ctx.Session.SendNotice("购买失败：该商家尚未营业。")
		return nil
	}

	var targetGoods *ShopGoods
	for i := range ctx.NPC.Shop.Goods {
		if ctx.NPC.Shop.Goods[i].PrototypeID == prototypeID {
			targetGoods = &ctx.NPC.Shop.Goods[i]
			break
		}
	}
	if targetGoods == nil {
		ctx.Session.SendNotice("购买失败：该货品已下架或不存在。")
		return nil
	}
	if targetGoods.MaxBuyCount > 0 && quantity > targetGoods.MaxBuyCount {
		ctx.Session.SendNotice(fmt.Sprintf("购买失败：单次购买数量超出限购上限（最多 %d 件）。", targetGoods.MaxBuyCount))
		return nil
	}

	bagLabel := "随身背包"
	if targetGoods.Slot <= 0 && config.IsMaterialTemplateID(targetGoods.PrototypeID) {
		bagLabel = "材料背包"
	}

	if checker, ok := ctx.Player.(BagCapacityChecker); ok {
		canFit, maxCanFit, neededSlots, freeSlots := checker.CheckBagCapacityForPurchase(targetGoods.PrototypeID, targetGoods.Slot > 0, quantity)
		if !canFit {
			if targetGoods.Slot > 0 {
				ctx.Session.SendNotice(fmt.Sprintf("购买失败：%s空间不足！购买【%s】x%d 需要 %d 个空位，当前仅剩 %d 格。", bagLabel, targetGoods.Name, quantity, neededSlots, freeSlots))
			} else {
				ctx.Session.SendNotice(fmt.Sprintf("购买失败：%s空间不足！购买【%s】x%d 需要 %d 个空位，当前空余 %d 格（最多还可容纳 %d 个）。", bagLabel, targetGoods.Name, quantity, neededSlots, freeSlots, maxCanFit))
			}
			return nil
		}
	}

	if targetGoods.PriceCrystal > 0 {
		total64 := int64(targetGoods.PriceCrystal) * int64(quantity)
		if total64 <= 0 || total64 > math.MaxInt32 {
			ctx.Session.SendNotice("购买失败：购买数量异常，请重新确认。")
			return nil
		}
		totalCrystal := int32(total64)
		if !ctx.Player.DeductCrystals(totalCrystal) {
			ctx.Session.SendNotice(fmt.Sprintf("购买失败：仙晶不足！购买【%s】x%d 需要 %d 仙晶，当前仅剩 %d 仙晶。", targetGoods.Name, quantity, totalCrystal, ctx.Player.GetCrystals()))
			return nil
		}

		purchasedQty := quantity
		if targetGoods.Slot > 0 {
			info := EquippedItemInfo{
				InstanceID: 0,
				TemplateID: targetGoods.PrototypeID,
				Name:       targetGoods.Name,
				Slot:       targetGoods.Slot,
				Stats:      targetGoods.EquipStats,
			}
			addedCount := int32(0)
			for q := int32(0); q < quantity; q++ {
				if err := ctx.Player.AddBagGear(info); err != nil {
					ctx.Session.SendNotice("购买失败：随身背包已满，未能容纳全部购买神装！")
					break
				}
				addedCount++
			}
			if addedCount < quantity {
				refund := (quantity - addedCount) * targetGoods.PriceCrystal
				ctx.Player.AddCrystals(refund)
				if addedCount == 0 {
					return nil
				}
				purchasedQty = addedCount
				totalCrystal = targetGoods.PriceCrystal * addedCount
			}
		} else {
			if err := ctx.Player.AddBagConsumable(targetGoods.PrototypeID, targetGoods.Name, quantity, targetGoods.Description); err != nil {
				ctx.Player.AddCrystals(totalCrystal)
				ctx.Session.SendNotice(fmt.Sprintf("购买失败：%s已满，未能容纳购买的道具！", bagLabel))
				return nil
			}
		}

		ctx.Session.SyncWealth()
		_ = ctx.Session.SavePlayer()
		ctx.Session.SendNotice(fmt.Sprintf("购买成功：消耗 %d 仙晶购得【%s】x%d 并放入%s！", totalCrystal, targetGoods.Name, purchasedQty, bagLabel))
		ctx.Session.SendSysMsg(fmt.Sprintf("你在 %s 处消耗 %d 仙晶购得【%s】x%d，已放入%s。", ctx.NPC.Name, totalCrystal, targetGoods.Name, purchasedQty, bagLabel))
		return nil
	}

	// 优先扣储备金，不足时弹窗提示并经确认后用储备金+银两组合抵扣
	totalCost := int64(targetGoods.PriceSilver) * int64(quantity)
	if targetGoods.PriceSilver > 0 && (totalCost <= 0 || totalCost/int64(quantity) != int64(targetGoods.PriceSilver)) {
		ctx.Session.SendNotice("购买失败：购买数量异常，请重新确认。")
		return nil
	}
	var usedReserve, usedSilver int64
	if totalCost > 0 {
		confirmKey := fmt.Sprintf("shop:%d:%d:%d", ctx.NPC.ID, targetGoods.PrototypeID, quantity)
		allowFallback := ctx.Session.ConsumeSilverFallbackConfirm(confirmKey)
		var needConfirm, ok bool
		usedReserve, usedSilver, needConfirm, ok = ctx.Player.SpendCoinWithReserveFirst(totalCost, allowFallback)
		if !ok {
			if needConfirm {
				currentReserve := ctx.Player.GetReserveCoins()
				if currentReserve < 0 {
					currentReserve = 0
				}
				needSilver := totalCost - currentReserve
				if needSilver < 0 {
					needSilver = 0
				}
				var prompt string
				if currentReserve > 0 {
					prompt = fmt.Sprintf("储备金不足！购买【%s】x%d 需 %d，是否使用储备金 %d、银两 %d 抵扣购买？", targetGoods.Name, quantity, totalCost, currentReserve, needSilver)
				} else {
					prompt = fmt.Sprintf("储备金不足！购买【%s】x%d 需 %d（当前储备金为 0），是否直接使用银两 %d 抵扣购买？", targetGoods.Name, quantity, totalCost, needSilver)
				}
				ctx.Session.ArmSilverFallbackConfirm(confirmKey)
				if dialogBridge, hasDialog := ctx.Session.(SilverFallbackDialogBridge); hasDialog {
					dialogBridge.PromptShopSilverFallback(ctx.NPC.ID, targetGoods.PrototypeID, quantity, prompt)
				} else {
					ctx.Session.SendNotice(prompt)
				}
				return nil
			}
			curReserve := ctx.Player.GetReserveCoins()
			if curReserve < 0 {
				curReserve = 0
			}
			curSilver := ctx.Player.GetSilver()
			if curSilver < 0 {
				curSilver = 0
			}
			ctx.Session.SendNotice(fmt.Sprintf("购买失败：余额不足！购买【%s】x%d 需花费 %d，当前储备金 %d、银两 %d（合计 %d）。", targetGoods.Name, quantity, totalCost, curReserve, curSilver, curReserve+curSilver))
			return nil
		}
	}

	// 发放道具或装备，背包满时按原扣款比例退还储备金与银两
	purchasedQty := quantity
	if targetGoods.Slot > 0 {
		info := EquippedItemInfo{
			InstanceID: 0,
			TemplateID: targetGoods.PrototypeID,
			Name:       targetGoods.Name,
			Slot:       targetGoods.Slot,
			Stats:      targetGoods.EquipStats,
		}
		addedCount := int32(0)
		for q := int32(0); q < quantity; q++ {
			if err := ctx.Player.AddBagGear(info); err != nil {
				ctx.Session.SendNotice("购买失败：随身背包已满，未能容纳全部购买道具！")
				break
			}
			addedCount++
		}
		if addedCount < quantity {
			if addedCount == 0 {
				refundSpentCoins(ctx.Player, usedReserve, usedSilver)
				return nil
			}
			refundTotal := int64(quantity-addedCount) * int64(targetGoods.PriceSilver)
			refundSilver := refundTotal
			if refundSilver > usedSilver {
				refundSilver = usedSilver
			}
			refundReserve := refundTotal - refundSilver
			if refundReserve > usedReserve {
				refundReserve = usedReserve
			}
			refundSpentCoins(ctx.Player, refundReserve, refundSilver)
			usedReserve -= refundReserve
			usedSilver -= refundSilver
			purchasedQty = addedCount
		}
	} else {
		if err := ctx.Player.AddBagConsumable(targetGoods.PrototypeID, targetGoods.Name, quantity, targetGoods.Description); err != nil {
			refundSpentCoins(ctx.Player, usedReserve, usedSilver)
			ctx.Session.SendNotice(fmt.Sprintf("购买失败：%s已满，未能容纳购买的道具！", bagLabel))
			return nil
		}
	}

	costDesc := formatCoinSpendDesc(usedReserve, usedSilver)
	ctx.Session.SyncWealth()
	_ = ctx.Session.SavePlayer()
	ctx.Session.SendNotice(fmt.Sprintf("购买成功：获得【%s】x%d，%s，已放入%s。", targetGoods.Name, purchasedQty, costDesc, bagLabel))
	ctx.Session.SendSysMsg(fmt.Sprintf("你在 %s 处购得【%s】x%d（%s），已放入%s。", ctx.NPC.Name, targetGoods.Name, purchasedQty, costDesc, bagLabel))
	return nil
}

// refundSpentCoins 按原扣款比例退回储备金与银两
func refundSpentCoins(player PlayerBridge, reserveAmount, silverAmount int64) {
	if reserveAmount > 0 {
		player.AddReserveCoins(reserveAmount)
	}
	if silverAmount > 0 {
		player.AddSilver(silverAmount)
	}
}

// formatCoinSpendDesc 格式化储备金与银两消耗明细
func formatCoinSpendDesc(usedReserve, usedSilver int64) string {
	switch {
	case usedReserve > 0 && usedSilver > 0:
		return fmt.Sprintf("消耗储备金 %d、银两 %d", usedReserve, usedSilver)
	case usedReserve > 0:
		return fmt.Sprintf("消耗储备金 %d", usedReserve)
	default:
		return fmt.Sprintf("消耗银两 %d", usedSilver)
	}
}

// BattleActionHandler 战斗试炼类 NPC 处理器
type BattleActionHandler struct {
	BaseHandler
}

func NewBattleActionHandler() *BattleActionHandler {
	return &BattleActionHandler{BaseHandler: BaseHandler{cat: CategoryBattle}}
}

// OnClick 弹出试炼开战确认框
func (h *BattleActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}

	prompt := "是否开始试炼战斗？"
	if ctx.NPC.Battle != nil && ctx.NPC.Battle.Prompt != "" {
		prompt = ctx.NPC.Battle.Prompt
	}
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

// OnConfirm 确认后启动回合试炼，未接入战斗引擎时直接结算奖励
func (h *BattleActionHandler) OnConfirm(ctx *ActionContext) error {
	battle := ctx.NPC.Battle
	if battle == nil {
		ctx.Session.SendNotice("该对手当前不在试炼状态。")
		return nil
	}

	if battle.IntroMessage != "" {
		ctx.Session.SendSysMsg(battle.IntroMessage)
	}

	if ctx.Session.StartTrialBattle(ctx.NPC) {
		return nil
	}

	// 未接入战斗引擎时的直接结算分支
	ctx.Player.AddExp(battle.WinExp)
	ctx.Player.AddSilver(battle.WinSilver)
	ctx.Session.SyncExperience()
	ctx.Session.SyncWealth()

	victoryMsg := fmt.Sprintf("试炼大捷！战胜【%s】，获得修为经验 %d 点，银两 %d 两！", ctx.NPC.Name, battle.WinExp, battle.WinSilver)
	ctx.Session.SendNotice(victoryMsg)
	if battle.DefeatMessage != "" {
		ctx.Session.SendSysMsg(battle.DefeatMessage)
	}
	return nil
}

// RewardActionHandler 奖励与福利类 NPC 处理器
type RewardActionHandler struct {
	BaseHandler
}

func NewRewardActionHandler() *RewardActionHandler {
	return &RewardActionHandler{BaseHandler: BaseHandler{cat: CategoryReward}}
}

// OnClick 校验领取条件后弹出确认框
func (h *RewardActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}

	reward := ctx.NPC.Reward
	if reward == nil {
		ctx.Session.SendNotice("暂无可领取的修行补给。")
		return nil
	}

	if int16(ctx.Player.GetLevel()) < reward.MinLevel {
		ctx.Session.SendNotice(fmt.Sprintf("少侠修为尚浅，需达到 %d 级方可领取。", reward.MinLevel))
		return nil
	}
	if reward.MaxDailyClaims > 0 && !ctx.Player.CanClaimDailyReward(ctx.NPC.ID, reward.MaxDailyClaims) {
		ctx.Session.SendNotice("今日已领取过该奖励，请明日再来。")
		return nil
	}

	prompt := "是否领取修行奖励？"
	if reward.Prompt != "" {
		prompt = reward.Prompt
	}
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

// OnConfirm 发放经验、银两、储备金与仙晶奖励
func (h *RewardActionHandler) OnConfirm(ctx *ActionContext) error {
	reward := ctx.NPC.Reward
	if reward == nil {
		ctx.Session.SendNotice("暂无可领取的修行补给。")
		return nil
	}

	if int16(ctx.Player.GetLevel()) < reward.MinLevel {
		ctx.Session.SendNotice(fmt.Sprintf("少侠修为尚浅，需达到 %d 级方可领取。", reward.MinLevel))
		return nil
	}
	if reward.MaxDailyClaims > 0 && !ctx.Player.CanClaimDailyReward(ctx.NPC.ID, reward.MaxDailyClaims) {
		ctx.Session.SendNotice("今日已领取过该奖励，请明日再来。")
		return nil
	}

	ctx.Player.AddExp(reward.ExpReward)
	ctx.Player.AddSilver(reward.SilverReward)
	if reward.ReserveReward > 0 {
		ctx.Player.AddReserveCoins(reward.ReserveReward)
	}
	if reward.CrystalReward > 0 {
		ctx.Player.AddCrystals(reward.CrystalReward)
	}
	if reward.MaxDailyClaims > 0 {
		ctx.Player.RecordDailyRewardClaim(ctx.NPC.ID)
	}
	ctx.Session.SyncExperience()
	ctx.Session.SyncWealth()

	claimMsg := reward.ClaimMessage
	if claimMsg == "" {
		claimMsg = formatDefaultRewardClaimMessage(reward)
	}
	ctx.Session.SendNotice(claimMsg)
	ctx.Session.SendSysMsg(fmt.Sprintf("你自【%s】处领得修行补给。", ctx.NPC.Name))
	return nil
}

func formatDefaultRewardClaimMessage(reward *RewardConfig) string {
	var parts []string
	if reward.CrystalReward > 0 {
		parts = append(parts, fmt.Sprintf("仙晶 %d 颗", reward.CrystalReward))
	}
	parts = append(parts, fmt.Sprintf("经验 %d 点", reward.ExpReward))
	parts = append(parts, fmt.Sprintf("银两 %d 两", reward.SilverReward))
	if reward.ReserveReward > 0 {
		parts = append(parts, fmt.Sprintf("储备金 %d", reward.ReserveReward))
	}
	return "领取成功！获得" + strings.Join(parts, "，") + "。"
}

// RealmActionHandler 秘境传送类 NPC 处理器
type RealmActionHandler struct {
	BaseHandler
}

func NewRealmActionHandler() *RealmActionHandler {
	return &RealmActionHandler{BaseHandler: BaseHandler{cat: CategoryRealm}}
}

// OnClick 校验等级后弹出传送确认框
func (h *RealmActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}

	realm := ctx.NPC.Realm
	if realm == nil {
		ctx.Session.SendNotice("秘境法阵处于沉寂之中，暂未开启。")
		return nil
	}

	if int16(ctx.Player.GetLevel()) < realm.MinLevel {
		ctx.Session.SendNotice(fmt.Sprintf("秘境凶险异常，需达到 %d 级方准踏入！", realm.MinLevel))
		return nil
	}

	prompt := fmt.Sprintf("是否传送至【%s】？", realm.TargetMapName)
	if realm.Prompt != "" {
		prompt = realm.Prompt
	}
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

// OnConfirm 执行跨图传送
func (h *RealmActionHandler) OnConfirm(ctx *ActionContext) error {
	realm := ctx.NPC.Realm
	if realm == nil {
		ctx.Session.SendNotice("传送法阵失灵。")
		return nil
	}

	if int16(ctx.Player.GetLevel()) < realm.MinLevel {
		ctx.Session.SendNotice(fmt.Sprintf("秘境凶险异常，需达到 %d 级方准踏入！", realm.MinLevel))
		return nil
	}

	if !ctx.Session.SwitchScene(realm.TargetMapID, realm.TargetX, realm.TargetY) {
		return nil
	}
	ctx.Session.SendNotice(fmt.Sprintf("法阵运转，你已降临【%s】！", realm.TargetMapName))
	ctx.Session.SendSysMsg(fmt.Sprintf("你穿过传送法阵，顺利进入场景：%s。", realm.TargetMapName))
	return nil
}

// DialogueActionHandler 对话类 NPC 处理器
type DialogueActionHandler struct {
	BaseHandler
}

func NewDialogueActionHandler() *DialogueActionHandler {
	return &DialogueActionHandler{BaseHandler: BaseHandler{cat: CategoryDialogue}}
}

// OnClick 弹出 NPC 对白
func (h *DialogueActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}

	prompt := ctx.NPC.Greeting
	if ctx.NPC.Dialogue != nil && ctx.NPC.Dialogue.Prompt != "" {
		prompt = ctx.NPC.Dialogue.Prompt
	}
	if prompt == "" {
		prompt = fmt.Sprintf("%s：少侠一路行来辛苦，长安天朗气清，多加珍重。", ctx.NPC.Name)
	}
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

func (h *DialogueActionHandler) OnConfirm(ctx *ActionContext) error {
	return nil
}

// WingExpertActionHandler 羽翼专家处理器，打开精羽合成与镶嵌界面
type WingExpertActionHandler struct {
	BaseHandler
}

// ForgeActionHandler 兼容旧引用的别名
type ForgeActionHandler = WingExpertActionHandler

func NewWingExpertActionHandler() *WingExpertActionHandler {
	return &WingExpertActionHandler{BaseHandler: BaseHandler{cat: CategoryFunction}}
}

func NewForgeActionHandler() *ForgeActionHandler {
	return NewWingExpertActionHandler()
}

// OnClick 优先打开羽翼专家功能菜单或工坊，无对应界面时弹出引导提示
func (h *WingExpertActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}

	if bridge, ok := ctx.Session.(WingExpertMenuBridge); ok {
		bridge.OpenWingExpertMenu(ctx.NPC.ID)
		return nil
	}

	if ctx.Session.OpenWingExpertWorkshop(ctx.NPC) {
		return nil
	}

	prompt := "羽翼专家：可在此进行精羽合成、羽翼追加与羽翼羽毛镶嵌，请前往羽翼专家界面中选择操作。"
	if ctx.NPC != nil && ctx.NPC.Dialogue != nil && ctx.NPC.Dialogue.Prompt != "" {
		prompt = ctx.NPC.Dialogue.Prompt
	}
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

// OnConfirm 打开羽翼专家功能菜单或界面，未接入界面时发送提示
func (h *WingExpertActionHandler) OnConfirm(ctx *ActionContext) error {
	if bridge, ok := ctx.Session.(WingExpertMenuBridge); ok {
		bridge.OpenWingExpertMenu(ctx.NPC.ID)
		return nil
	}
	if ctx.Session.OpenWingExpertWorkshop(ctx.NPC) {
		return nil
	}
	ctx.Session.SendNotice("请在长安羽翼专家界面中进行精羽合成、羽翼追加或羽翼羽毛镶嵌！")
	return nil
}

// CraftMasterActionHandler 天工铸造师处理器，打开锻造工坊界面
type CraftMasterActionHandler struct {
	BaseHandler
}

func NewCraftMasterActionHandler() *CraftMasterActionHandler {
	return &CraftMasterActionHandler{BaseHandler: BaseHandler{cat: CategoryFunction}}
}

// OnClick 优先打开天工铸造师功能选择菜单（装备升级 / 装备融合），未实现菜单接口时直接打开锻造工坊
func (h *CraftMasterActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}

	if bridge, ok := ctx.Session.(ForgeMenuBridge); ok {
		bridge.OpenForgeMenu(ctx.NPC.ID)
		return nil
	}

	if ctx.Session.OpenForgeWorkshop(ctx.NPC) {
		return nil
	}

	gear, ok := ctx.Player.GetFirstGear()
	if !ok || gear == nil {
		prompt := "天工铸造师：少侠尚未穿戴装备。请先购买凡品装备穿戴，或前往城中锻造工坊开启打造！"
		return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
	}

	prompt := fmt.Sprintf("天工铸造师：可为【%s】进行升阶、降级、提品、鉴定、开孔、镶嵌灵石或装备融合，请在锻造界面中选择操作。", gear.Name)
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

// OnConfirm 打开功能菜单或锻造工坊
func (h *CraftMasterActionHandler) OnConfirm(ctx *ActionContext) error {
	if bridge, ok := ctx.Session.(ForgeMenuBridge); ok {
		bridge.OpenForgeMenu(ctx.NPC.ID)
		return nil
	}
	if ctx.Session.OpenForgeWorkshop(ctx.NPC) {
		return nil
	}
	ctx.Session.SendNotice("请在长安天工铸造师锻造界面中选择装备升级或装备融合！")
	return nil
}

func openMenuOrGreet(ctx *ActionContext, fallbackGreeting string, tryOpen func(SessionBridge, int32) bool) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}
	if ctx.NPC != nil && tryOpen(ctx.Session, ctx.NPC.ID) {
		return nil
	}
	prompt := ""
	if ctx.NPC != nil {
		prompt = ctx.NPC.Greeting
	}
	if prompt == "" {
		prompt = fallbackGreeting
	}
	ctx.Session.SendNotice(prompt)
	return nil
}

// MaterialSynthActionHandler 材料合成宗师处理器，打开合成与分解菜单
type MaterialSynthActionHandler struct {
	BaseHandler
}

func NewMaterialSynthActionHandler() *MaterialSynthActionHandler {
	return &MaterialSynthActionHandler{BaseHandler: BaseHandler{cat: CategoryFunction}}
}

func (h *MaterialSynthActionHandler) Category() Category {
	return CategoryFunction
}

// OnClick 发送交互确认并打开材料合成菜单
func (h *MaterialSynthActionHandler) OnClick(ctx *ActionContext) error {
	return openMenuOrGreet(ctx, "所谓一生二，二生三，三生万物。理解这个道理，就可逆而行之，令万物化一。", func(sess SessionBridge, npcID int32) bool {
		if bridge, ok := sess.(MaterialSynthBridge); ok {
			bridge.OpenMaterialSynthMenu(npcID)
			return true
		}
		return false
	})
}

// WarehouseActionHandler 仓库管家处理器，打开仓库菜单
type WarehouseActionHandler struct {
	BaseHandler
}

func NewWarehouseActionHandler() *WarehouseActionHandler {
	return &WarehouseActionHandler{BaseHandler: BaseHandler{cat: CategoryFunction}}
}

func (h *WarehouseActionHandler) Category() Category {
	return CategoryFunction
}

// OnClick 发送交互确认并打开仓库菜单
func (h *WarehouseActionHandler) OnClick(ctx *ActionContext) error {
	return openMenuOrGreet(ctx, "在我这里存放东西是最安全的！", func(sess SessionBridge, npcID int32) bool {
		if bridge, ok := sess.(WarehouseBridge); ok {
			bridge.OpenWarehouseMenu(npcID)
			return true
		}
		return false
	})
}

// EquipCraftActionHandler 装备锻造大师处理器，打开装备锻造目录菜单
type EquipCraftActionHandler struct {
	BaseHandler
}

func NewEquipCraftActionHandler() *EquipCraftActionHandler {
	return &EquipCraftActionHandler{BaseHandler: BaseHandler{cat: CategoryFunction}}
}

func (h *EquipCraftActionHandler) Category() Category {
	return CategoryFunction
}

// OnClick 发送交互确认并打开装备锻造大师菜单
func (h *EquipCraftActionHandler) OnClick(ctx *ActionContext) error {
	return openMenuOrGreet(ctx, "炉火燃千载，青铜铸神兵！少侠可在此消耗青铜亲手锻造各部位神装！", func(sess SessionBridge, npcID int32) bool {
		if bridge, ok := sess.(EquipCraftBridge); ok {
			bridge.OpenEquipCraftMenu(npcID)
			return true
		}
		return false
	})
}

// YunyouActionHandler 云游真人处理器，打开经验兑换潜能点菜单
type YunyouActionHandler struct {
	BaseHandler
}

func NewYunyouActionHandler() *YunyouActionHandler {
	return &YunyouActionHandler{BaseHandler: BaseHandler{cat: CategoryFunction}}
}

func (h *YunyouActionHandler) Category() Category {
	return CategoryFunction
}

// OnClick 发送交互确认并打开云游真人潜能兑换菜单
func (h *YunyouActionHandler) OnClick(ctx *ActionContext) error {
	return openMenuOrGreet(ctx, "闲看庭前花开花落，漫随天外云卷云舒。", func(sess SessionBridge, npcID int32) bool {
		if bridge, ok := sess.(YunyouPotentialBridge); ok {
			bridge.OpenYunyouPotentialMenu(npcID)
			return true
		}
		return false
	})
}

// FabaoMasterActionHandler 法宝大师处理器，打开法宝改良、追加与洗炼菜单
type FabaoMasterActionHandler struct {
	BaseHandler
}

func NewFabaoMasterActionHandler() *FabaoMasterActionHandler {
	return &FabaoMasterActionHandler{BaseHandler: BaseHandler{cat: CategoryFunction}}
}

func (h *FabaoMasterActionHandler) Category() Category {
	return CategoryFunction
}

// OnClick 发送交互确认并打开法宝大师菜单，未接入菜单时回退提示弹窗
func (h *FabaoMasterActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}
	if bridge, ok := ctx.Session.(FabaoMasterMenuBridge); ok {
		bridge.OpenFabaoMasterMenu(ctx.NPC.ID)
		return nil
	}
	prompt := "法宝大师：灵宝通玄，少侠可在此办理法宝升级、法宝追加、法宝洗炼与法宝制造。"
	if ctx.NPC != nil && ctx.NPC.Dialogue != nil && ctx.NPC.Dialogue.Prompt != "" {
		prompt = ctx.NPC.Dialogue.Prompt
	}
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

// OnConfirm 打开法宝大师功能菜单，未接入菜单时发送引导通知
func (h *FabaoMasterActionHandler) OnConfirm(ctx *ActionContext) error {
	if bridge, ok := ctx.Session.(FabaoMasterMenuBridge); ok {
		bridge.OpenFabaoMasterMenu(ctx.NPC.ID)
		return nil
	}
	ctx.Session.SendNotice("请在长安法宝大师处办理法宝改良、法宝追加或法宝洗炼！")
	return nil
}

// LiJingTowerActionHandler 李靖元神处理器，将玩家引导至玲珑妖塔组队副本入口
type LiJingTowerActionHandler struct {
	BaseHandler
}

func NewLiJingTowerActionHandler() *LiJingTowerActionHandler {
	return &LiJingTowerActionHandler{BaseHandler: BaseHandler{cat: CategoryRealm}}
}

// OnClick 若会话接入妖塔菜单接口则弹出入口对话，否则回退标准秘境传送弹窗
func (h *LiJingTowerActionHandler) OnClick(ctx *ActionContext) error {
	if bridge, ok := ctx.Session.(TowerEntryBridge); ok {
		if err := sendInteractionReceipt(ctx.Session); err != nil {
			return err
		}
		bridge.OpenTowerEntryMenu(ctx.NPC.ID)
		return nil
	}
	return NewRealmActionHandler().OnClick(ctx)
}

// OnConfirm 若会话接入妖塔菜单接口则打开入口对话，否则回退标准秘境传送确认
func (h *LiJingTowerActionHandler) OnConfirm(ctx *ActionContext) error {
	if bridge, ok := ctx.Session.(TowerEntryBridge); ok {
		bridge.OpenTowerEntryMenu(ctx.NPC.ID)
		return nil
	}
	return NewRealmActionHandler().OnConfirm(ctx)
}

// ChefuActionHandler 长安城车夫处理器，打开车夫传送选项菜单
type ChefuActionHandler struct {
	BaseHandler
}

func NewChefuActionHandler() *ChefuActionHandler {
	return &ChefuActionHandler{BaseHandler: BaseHandler{cat: CategoryFunction}}
}

// OnClick 发送交互确认并打开车夫传送菜单，未接入菜单时回退提示弹窗
func (h *ChefuActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}
	if bridge, ok := ctx.Session.(ChefuMenuBridge); ok {
		bridge.OpenChefuMenu(ctx.NPC.ID)
		return nil
	}
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, "阁下想去哪里?")
}

// OnConfirm 打开车夫传送菜单，未接入菜单时发送提示
func (h *ChefuActionHandler) OnConfirm(ctx *ActionContext) error {
	if bridge, ok := ctx.Session.(ChefuMenuBridge); ok {
		bridge.OpenChefuMenu(ctx.NPC.ID)
		return nil
	}
	ctx.Session.SendNotice("车夫传送功能暂未开放。")
	return nil
}

// CostumeReforgeActionHandler 时装洗炼处理器，打开时装洗炼选择菜单或面板
type CostumeReforgeActionHandler struct {
	BaseHandler
}

func NewCostumeReforgeActionHandler() *CostumeReforgeActionHandler {
	return &CostumeReforgeActionHandler{BaseHandler: BaseHandler{cat: CategoryFunction}}
}

// OnClick 发送交互确认并优先打开时装洗炼菜单
func (h *CostumeReforgeActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}
	if bridge, ok := ctx.Session.(CostumeReforgeMenuBridge); ok {
		bridge.OpenCostumeReforgeMenu(ctx.NPC.ID)
		return nil
	}
	if bridge, ok := ctx.Session.(CostumeReforgePanelBridge); ok {
		bridge.OpenCostumeReforgePanel(ctx.NPC.ID)
		return nil
	}
	prompt := "西市仙子：霓裳流彩映仙姿，少侠可在此消耗霓裳灵晶重洗时装附加属性。"
	if ctx.NPC != nil && ctx.NPC.Dialogue != nil && ctx.NPC.Dialogue.Prompt != "" {
		prompt = ctx.NPC.Dialogue.Prompt
	}
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

// OnConfirm 打开时装洗炼菜单或面板
func (h *CostumeReforgeActionHandler) OnConfirm(ctx *ActionContext) error {
	if bridge, ok := ctx.Session.(CostumeReforgeMenuBridge); ok {
		bridge.OpenCostumeReforgeMenu(ctx.NPC.ID)
		return nil
	}
	if bridge, ok := ctx.Session.(CostumeReforgePanelBridge); ok {
		bridge.OpenCostumeReforgePanel(ctx.NPC.ID)
		return nil
	}
	ctx.Session.SendNotice("请前往西长安城西市仙子处办理时装洗炼！")
	return nil
}

// AppraiseMasterActionHandler 长安城鉴定大师处理器，打开装备鉴定菜单
type AppraiseMasterActionHandler struct {
	BaseHandler
}

func NewAppraiseMasterActionHandler() *AppraiseMasterActionHandler {
	return &AppraiseMasterActionHandler{BaseHandler: BaseHandler{cat: CategoryFunction}}
}

func (h *AppraiseMasterActionHandler) Category() Category {
	return CategoryFunction
}

// OnClick 发送交互回执并打开装备鉴定菜单
func (h *AppraiseMasterActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}
	if bridge, ok := ctx.Session.(AppraiseMasterMenuBridge); ok {
		bridge.OpenAppraiseMasterMenu(ctx.NPC.ID)
		return nil
	}
	prompt := "慧眼识珍宝，紫气辨神兵！少侠若有未鉴定的装备，尽可交由老夫鉴定资质。"
	if ctx.NPC != nil && ctx.NPC.Dialogue != nil && ctx.NPC.Dialogue.Prompt != "" {
		prompt = ctx.NPC.Dialogue.Prompt
	}
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, prompt)
}

// OnConfirm 打开装备鉴定菜单
func (h *AppraiseMasterActionHandler) OnConfirm(ctx *ActionContext) error {
	if bridge, ok := ctx.Session.(AppraiseMasterMenuBridge); ok {
		bridge.OpenAppraiseMasterMenu(ctx.NPC.ID)
		return nil
	}
	ctx.Session.SendNotice("请前往长安城鉴定大师处鉴定装备！")
	return nil
}

// GemWorkshopActionHandler 西长安城锻造大师处理器，直接打开装备开孔与灵石镶嵌工坊
type GemWorkshopActionHandler struct {
	BaseHandler
}

func NewGemWorkshopActionHandler() *GemWorkshopActionHandler {
	return &GemWorkshopActionHandler{BaseHandler: BaseHandler{cat: CategoryFunction}}
}

// OnClick 发送交互确认并打开灵石镶嵌与开孔工坊界面
func (h *GemWorkshopActionHandler) OnClick(ctx *ActionContext) error {
	if err := sendInteractionReceipt(ctx.Session); err != nil {
		return err
	}
	if ctx.Session.OpenForgeWorkshop(ctx.NPC) {
		return nil
	}
	if bridge, ok := ctx.Session.(ForgeMenuBridge); ok {
		bridge.OpenForgeMenu(ctx.NPC.ID)
		return nil
	}
	return sendConfirmationDialog(ctx.Session, ctx.NPC.ID, "锻造大师：少侠可在此为装备开启凹槽、镶嵌或摘除灵石。")
}

// OnConfirm 打开灵石镶嵌与开孔工坊界面
func (h *GemWorkshopActionHandler) OnConfirm(ctx *ActionContext) error {
	if ctx.Session.OpenForgeWorkshop(ctx.NPC) {
		return nil
	}
	if bridge, ok := ctx.Session.(ForgeMenuBridge); ok {
		bridge.OpenForgeMenu(ctx.NPC.ID)
		return nil
	}
	ctx.Session.SendNotice("请前往西长安城锻造大师处办理开孔与灵石镶嵌！")
	return nil
}
