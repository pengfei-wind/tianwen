package economy

import (
	"fmt"
	"log"
	"math"

	"tw_wind/config"
	"tw_wind/lib/fabao"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
)

const (
	// TongBaoShopMenuResource 客户端主菜单「商城 -> 其他商店 -> 通宝商店」发送的 OpCode 1608 资源号
	TongBaoShopMenuResource int32 = 65034
	// TongBaoShopRequiredVipLevel 通宝商店准入所需的最低 VIP 等级
	TongBaoShopRequiredVipLevel int8 = player.MaxVipLevel

	// 原生商店窗体（Form 7）特殊商店模式（v.f = 5）协议常量
	tongBaoShopFormID       int32 = 7
	tongBaoShopOpenSubCmd   int16 = 186
	tongBaoShopModeCode     int16 = 2900
	tongBaoShopCurrencyIdx  int8  = 1
	tongBaoShopBuySubCmd    int8  = 3
	tongBaoShopSpecialType  int8  = 40
	tongBaoShopListSubCmd   int8  = 2
	tongBaoShopAttrSubCmd   int8  = 6
	tongBaoShopMaxBuyPerReq int32 = 99
)

// TongBaoShopGoods 通宝商店单件上架商品定义
type TongBaoShopGoods struct {
	PrototypeID  int32
	Name         string
	PriceTongBao int32
	Slot         player.EquipSlot
	Quality      int8
	MaxBuyCount  int32
	Description  string
}

var tongBaoShopCatalog = []TongBaoShopGoods{
	{
		PrototypeID:  fabao.TemplateHaoTianTaID,
		Name:         "昊天塔",
		PriceTongBao: 200,
		Slot:         player.EquipSlotTalisman,
		Quality:      config.QualityImmortal,
		MaxBuyCount:  tongBaoShopMaxBuyPerReq,
		Description:  "赤炎宝塔法宝，附带生命与防御忽视。",
	},
	{
		PrototypeID:  fabao.TemplateDongHuangID,
		Name:         "东皇钟",
		PriceTongBao: 200,
		Slot:         player.EquipSlotTalisman,
		Quality:      config.QualityImmortal,
		MaxBuyCount:  tongBaoShopMaxBuyPerReq,
		Description:  "古铜仙钟法宝，附带生命与防御强化。",
	},
	{
		PrototypeID:  fabao.TemplateKunLunJingID,
		Name:         "昆仑镜",
		PriceTongBao: 200,
		Slot:         player.EquipSlotTalisman,
		Quality:      config.QualityImmortal,
		MaxBuyCount:  tongBaoShopMaxBuyPerReq,
		Description:  "翠芒仙镜法宝，附带生命与法防强化。",
	},
	{
		PrototypeID:  fabao.TemplateKongTongYinID,
		Name:         "崆峒印",
		PriceTongBao: 200,
		Slot:         player.EquipSlotTalisman,
		Quality:      config.QualityImmortal,
		MaxBuyCount:  tongBaoShopMaxBuyPerReq,
		Description:  "紫龙仙语法宝，附带生命与法防忽视。",
	},
	{
		PrototypeID:  fabao.TemplateLianYaoHuID,
		Name:         "炼妖壶",
		PriceTongBao: 200,
		Slot:         player.EquipSlotTalisman,
		Quality:      config.QualityImmortal,
		MaxBuyCount:  tongBaoShopMaxBuyPerReq,
		Description:  "仙葫芦法宝，附带生命与生命百分比。",
	},
	{
		PrototypeID:  fabao.SandTier1ID,
		Name:         "一等法宝砂",
		PriceTongBao: 20,
		Quality:      config.QualityGood,
		MaxBuyCount:  tongBaoShopMaxBuyPerReq,
		Description:  "一等法宝砂，搭配50个法宝打磨石可在法宝大师处制造良品法宝。",
	},
	{
		PrototypeID:  fabao.SandTier2ID,
		Name:         "二等法宝砂",
		PriceTongBao: 40,
		Quality:      config.QualityFine,
		MaxBuyCount:  tongBaoShopMaxBuyPerReq,
		Description:  "二等法宝砂，可将良品法宝升品为上品法宝。",
	},
	{
		PrototypeID:  fabao.SandTier3ID,
		Name:         "三等法宝砂",
		PriceTongBao: 80,
		Quality:      config.QualityExquisite,
		MaxBuyCount:  tongBaoShopMaxBuyPerReq,
		Description:  "三等法宝砂，可将上品法宝升品为精品法宝。",
	},
	{
		PrototypeID:  fabao.SandTier4ID,
		Name:         "四等法宝砂",
		PriceTongBao: 150,
		Quality:      config.QualityImmortal,
		MaxBuyCount:  tongBaoShopMaxBuyPerReq,
		Description:  "四等法宝砂，可将精品法宝升品为仙品法宝。",
	},
	{
		PrototypeID:  fabao.PolishStoneID,
		Name:         "法宝打磨石",
		PriceTongBao: 1,
		Quality:      config.QualityCommon,
		MaxBuyCount:  tongBaoShopMaxBuyPerReq,
		Description:  "用于法宝升级、制造以及兑换法宝砂的灵石。",
	},
	{
		PrototypeID:  fabao.AppendStoneID,
		Name:         "法宝追加石",
		PriceTongBao: 5,
		Quality:      config.QualityFine,
		MaxBuyCount:  tongBaoShopMaxBuyPerReq,
		Description:  "用于法宝追加的灵石。",
	},
}

// TongBaoShopCatalog 返回通宝商店当前上架商品副本
func TongBaoShopCatalog() []TongBaoShopGoods {
	out := make([]TongBaoShopGoods, len(tongBaoShopCatalog))
	copy(out, tongBaoShopCatalog)
	return out
}

func findTongBaoShopGoods(protoID int32) (TongBaoShopGoods, bool) {
	for _, g := range tongBaoShopCatalog {
		if g.PrototypeID == protoID {
			return g, true
		}
	}
	return TongBaoShopGoods{}, false
}

// SendTongBaoCurrencySyncPacket 通过 OpCode 1006 SubCmd 6 下发特殊商店自定义货币表 ax.b（索引 1 = 通宝）
func SendTongBaoCurrencySyncPacket(s SessionBridge) {
	p := s.Player()
	if s == nil || p == nil {
		return
	}
	pkt := protocol.NewPacket(protocol.OpPlayerBaseData)
	pkt.AddByte(tongBaoShopAttrSubCmd)
	pkt.AddByte(1)
	pkt.AddString("通宝")
	pkt.AddInt(int32(tongBaoShopCurrencyIdx))
	pkt.AddInt(p.GetTongBao())
	_ = s.SendPacket(pkt)
}

// OpenTongBaoShop 打开原生商店页面（Form 7, v.f=5 特殊商店），仅限 VIP9 贵宾进入
func OpenTongBaoShop(s SessionBridge) bool {
	p := s.Player()
	if s == nil || p == nil {
		return false
	}
	if s.InBattle() {
		s.SendFloatingNotice("战斗中无法打开通宝商店")
		return false
	}
	if s.EffectiveVipLevel() < TongBaoShopRequiredVipLevel {
		msg := "通宝商店仅限 VIP9 贵宾进入！"
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return false
	}

	// 先下发 OpCode 1006 SubCmd 6 初始化客户端 ax.b 自定义货币表（通宝与余额）
	SendTongBaoCurrencySyncPacket(s)

	// 再发 OpCode 1010 SubCmd 186 (mode=2900, formID=7) 打开原生 Form 7 并切到特殊商店模式 v.f=5
	p.RLock()
	charID := p.CharID
	anchorX := p.X
	anchorY := p.Y
	p.RUnlock()

	openPkt := protocol.NewPacket(protocol.OpCameraAnchor)
	openPkt.AddInt(0)
	openPkt.AddInt(charID)
	openPkt.AddShort(anchorX)
	openPkt.AddShort(tongBaoShopModeCode)
	openPkt.AddShort(anchorY)
	openPkt.AddInt(tongBaoShopFormID)
	openPkt.AddShort(tongBaoShopOpenSubCmd)
	_ = s.SendPacket(openPkt)

	// 下发 OpCode 1601 SubCmd 2 填充 Form 7 特殊商店商品列表
	// 客户端 s.a(z2, false, at2) 字节码指令 28 调用 z.a:(I)B 读取商品数量，Element[2] 必须为 TagByte
	listPkt := protocol.NewPacket(protocol.OpSpecialShop)
	listPkt.AddByte(tongBaoShopListSubCmd)
	listPkt.AddInt(p.GetTongBao())
	listPkt.AddByte(int8(len(tongBaoShopCatalog)))
	for idx, g := range tongBaoShopCatalog {
		listPkt.AddInt(g.PrototypeID)
		listPkt.AddByte(1)
		listPkt.AddInt(0)
		listPkt.AddByte(tongBaoShopCurrencyIdx)
		listPkt.AddInt(g.PriceTongBao)
		listPkt.AddShort(int16(idx))
		listPkt.AddString(g.Name)
		listPkt.AddShort(1)
		listPkt.AddByte(g.Quality)
		listPkt.AddString("")
		listPkt.AddInt(g.PrototypeID)
		listPkt.AddInt(0)
	}
	_ = s.SendPacket(listPkt)
	return true
}

// HandleSpecialShopPacket 处理原生 Form 7 特殊商店购买请求（OpCode 1601）
func HandleSpecialShopPacket(s SessionBridge, pkt *protocol.Packet) {
	if s == nil || pkt == nil || len(pkt.Elements) < 4 {
		return
	}
	s.LockSession()
	defer s.UnlockSession()

	p := s.Player()
	if !s.IsInWorld() || p == nil {
		return
	}

	subVal, okSub := pkt.GetInteger(0)
	shopTypeVal, okType := pkt.GetInteger(1)
	protoVal, okProto := pkt.GetInteger(2)
	qtyVal, okQty := pkt.GetInteger(3)
	if !okSub || !okType || !okProto || !okQty {
		return
	}
	if int8(subVal) != tongBaoShopBuySubCmd || int8(shopTypeVal) != tongBaoShopSpecialType {
		log.Printf("[tongbao_shop] 未处理 1601 请求: sub=%d type=%d elems=%v", subVal, shopTypeVal, pkt.Elements)
		return
	}

	if s.InBattle() {
		s.SendFloatingNotice("战斗中无法在通宝商店购买物品")
		return
	}
	if s.EffectiveVipLevel() < TongBaoShopRequiredVipLevel {
		msg := "通宝商店仅限 VIP9 贵宾使用！"
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return
	}

	prototypeID := int32(protoVal)
	quantity := int32(qtyVal)
	if quantity <= 0 {
		s.SendNotice("购买失败：购买数量必须大于零。")
		return
	}

	goods, found := findTongBaoShopGoods(prototypeID)
	if !found {
		s.SendNotice("购买失败：该货品已下架或不存在。")
		return
	}
	if goods.MaxBuyCount > 0 && quantity > goods.MaxBuyCount {
		s.SendNotice(fmt.Sprintf("购买失败：单次购买数量超出限购上限（最多 %d 件）。", goods.MaxBuyCount))
		return
	}

	isGear := goods.Slot > 0
	if canFit, maxCanFit, neededSlots, freeSlots := p.CheckBagCapacityForPurchase(goods.PrototypeID, isGear, quantity); !canFit {
		if isGear {
			s.SendNotice(fmt.Sprintf("购买失败：随身背包空间不足！购买【%s】x%d 需要 %d 个空位，当前仅剩 %d 格。", goods.Name, quantity, neededSlots, freeSlots))
		} else {
			s.SendNotice(fmt.Sprintf("购买失败：随身背包空间不足！购买【%s】x%d 需要 %d 个空位，当前空余 %d 格（最多还可容纳 %d 个）。", goods.Name, quantity, neededSlots, freeSlots, maxCanFit))
		}
		return
	}

	total64 := int64(goods.PriceTongBao) * int64(quantity)
	if total64 <= 0 || total64 > math.MaxInt32 {
		s.SendNotice("购买失败：购买数量异常，请重新确认。")
		return
	}
	totalCost := int32(total64)
	if !p.DeductTongBao(totalCost) {
		msg := fmt.Sprintf("购买失败：通宝不足！购买【%s】x%d 需要 %d 通宝，当前仅剩 %d 通宝。", goods.Name, quantity, totalCost, p.GetTongBao())
		s.SendFloatingNotice(msg)
		s.SendSystemNotice(msg)
		return
	}

	purchasedQty := quantity
	if isGear {
		addedCount := int32(0)
		for q := int32(0); q < quantity; q++ {
			item := &player.Item{
				InstanceID:    player.NextItemInstanceID(),
				TemplateID:    goods.PrototypeID,
				Name:          goods.Name,
				Type:          player.ItemTypeEquip,
				Slot:          goods.Slot,
				Quality:       goods.Quality,
				Count:         1,
				MaxStack:      1,
				Durability:    200,
				MaxDurability: 200,
			}
			item.SyncMetaFromTemplate()
			item.CalculateScore()
			bagSlot, err := p.AddBagItem(item)
			if err != nil {
				s.SendNotice("购买失败：随身背包已满，未能容纳全部购买物品！")
				break
			}
			s.SendItemSync(item, 0, bagSlot-1)
			addedCount++
		}
		if addedCount < quantity {
			refund := (quantity - addedCount) * goods.PriceTongBao
			p.AddTongBao(refund)
			if addedCount == 0 {
				return
			}
			purchasedQty = addedCount
			totalCost = goods.PriceTongBao * addedCount
		}
	} else {
		syncs, err := p.AddBagStackWithBind(goods.PrototypeID, goods.Name, quantity, false)
		if err != nil {
			p.AddTongBao(totalCost)
			s.SendNotice("购买失败：随身背包已满，未能容纳购买的道具！")
			return
		}
		for _, entry := range syncs {
			if entry.Item != nil {
				s.SendItemSync(entry.Item, 0, entry.GridSlot)
			}
		}
	}

	SendTongBaoCurrencySyncPacket(s)
	s.SyncWealth()
	_ = s.SavePlayer()

	msg := fmt.Sprintf("购买成功：消耗 %d 通宝购得【%s】x%d 并放入随身背包（剩余通宝 %d）！", totalCost, goods.Name, purchasedQty, p.GetTongBao())
	s.SendFloatingNotice(msg)
	s.SendSystemNotice(msg)
	log.Printf("[tongbao_shop] 玩家 %s (VIP%d) 消耗 %d 通宝购得 %s x%d (proto=%d)", p.Name, s.EffectiveVipLevel(), totalCost, goods.Name, purchasedQty, goods.PrototypeID)
}
