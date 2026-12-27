package npc

// Category NPC 功能分类
type Category string

const (
	CategoryShop     Category = "shop"     // 商店
	CategoryBattle   Category = "battle"   // 战斗试炼
	CategoryReward   Category = "reward"   // 奖励与福利
	CategoryRealm    Category = "realm"    // 秘境传送
	CategoryDialogue Category = "dialogue" // 剧情对话
	CategoryFunction Category = "function" // 功能服务
)

// AppearancePart NPC 附加外观部件
type AppearancePart struct {
	Slot    int8  `json:"slot"`
	ImageID int32 `json:"image_id"`
}

// CombatStats 基础战斗属性
type CombatStats struct {
	Level   int16 `json:"level"`
	HP      int32 `json:"hp"`
	MaxHP   int32 `json:"max_hp"`
	MP      int32 `json:"mp"`
	MaxMP   int32 `json:"max_mp"`
	PhysAtk int32 `json:"phys_atk"`
	PhysDef int32 `json:"phys_def"`
	MagAtk  int32 `json:"mag_atk"`
	MagDef  int32 `json:"mag_def"`
	Speed   int16 `json:"speed"`
}

// ShopGoods 商店商品条目
type ShopGoods struct {
	PrototypeID  int32       `json:"prototype_id"`
	Name         string      `json:"name"`
	PriceSilver  int32       `json:"price_silver"`   // 银两售价
	PriceCrystal int32       `json:"price_crystal"`  // 仙晶售价（大于 0 时优先用仙晶结算）
	Slot         int8        `json:"slot,omitempty"` // 装备栏位，非装备为 0
	EquipStats   CombatStats `json:"equip_stats"`    // 装备附带属性
	MaxBuyCount  int32       `json:"max_buy"`
	IconID       int32       `json:"icon_id"`
	Description  string      `json:"description"`
}

// ShopConfig 商店配置
type ShopConfig struct {
	ShopType   string      `json:"shop_type"`
	StoreTitle string      `json:"title"`
	Goods      []ShopGoods `json:"goods"`
}

// RewardItem 奖励道具条目
type RewardItem struct {
	PrototypeID int32  `json:"prototype_id"`
	Name        string `json:"name"`
	Count       int32  `json:"count"`
}

// RewardConfig 奖励类 NPC 配置
type RewardConfig struct {
	RewardType     string       `json:"reward_type"`
	ExpReward      int64        `json:"exp_reward"`
	SilverReward   int64        `json:"silver"`
	ReserveReward  int64        `json:"reserve_reward"`
	CrystalReward  int32        `json:"crystal_reward"`
	Items          []RewardItem `json:"items"`
	Prompt         string       `json:"prompt"`
	MinLevel       int16        `json:"min_level"`
	MaxDailyClaims int          `json:"daily_max"` // 每日限领次数，0 表示不限
	ClaimMessage   string       `json:"claim_msg"`
}

// EquippedItemInfo 玩家装备信息
type EquippedItemInfo struct {
	InstanceID   int64       `json:"instance_id"`
	TemplateID   int32       `json:"template_id"`
	Name         string      `json:"name"`
	Slot         int8        `json:"slot"`
	EnhanceLevel int16       `json:"enhance_level"`
	Score        int32       `json:"score"`
	Stats        CombatStats `json:"stats"`
}

// BattleConfig 战斗试炼配置
type BattleConfig struct {
	BattleType     string      `json:"battle_type"`
	EnemyStats     CombatStats `json:"enemy_stats"`
	Prompt         string      `json:"prompt"`
	WinExp         int64       `json:"win_exp"`
	WinSilver      int64       `json:"win_silver"`
	WinCultivation int32       `json:"win_cultivation"`
	IntroMessage   string      `json:"intro"`
	DefeatMessage  string      `json:"defeat"`
}

// RealmConfig 秘境传送配置
type RealmConfig struct {
	RealmType     string `json:"realm_type"`
	TargetMapID   int32  `json:"target_map"`
	TargetMapName string `json:"target_name"`
	TargetX       int16  `json:"target_x"`
	TargetY       int16  `json:"target_y"`
	MinLevel      int16  `json:"min_level"`
	Prompt        string `json:"prompt"`
	Description   string `json:"description"`
}

// DialogueConfig 对话配置
type DialogueConfig struct {
	DialogLines []string `json:"dialog_lines"`
	Prompt      string   `json:"prompt"`
}

// Definition NPC 完整定义
type Definition struct {
	ID              int32            `json:"id"`
	Name            string           `json:"name"`
	Title           string           `json:"title,omitempty"`
	ModelID         int32            `json:"model_id"`
	MapID           int32            `json:"map_id"`
	X               int16            `json:"x"`
	Y               int16            `json:"y"`
	InteractionType int16            `json:"interaction_type"` // 协议交互类型：1 商店，2/3 对话与功能
	WeaponClass     int16            `json:"weapon_class,omitempty"`
	Parts           []AppearancePart `json:"parts,omitempty"`
	Stats           CombatStats      `json:"stats"`
	Category        Category         `json:"category"`
	Greeting        string           `json:"greeting,omitempty"`

	Shop     *ShopConfig     `json:"shop,omitempty"`
	Battle   *BattleConfig   `json:"battle,omitempty"`
	Reward   *RewardConfig   `json:"reward,omitempty"`
	Realm    *RealmConfig    `json:"realm,omitempty"`
	Dialogue *DialogueConfig `json:"dialogue,omitempty"`
}

// MapNPCSpec 地图层与网络同步使用的 NPC 精简结构
type MapNPCSpec struct {
	ID              int32
	Name            string
	ModelID         int32
	X               int16
	Y               int16
	InteractionType int16
	WeaponClass     int16
	Parts           []AppearancePart
}

// ToMapNPCSpec 转为地图层所需的精简规格
func (d *Definition) ToMapNPCSpec() MapNPCSpec {
	return MapNPCSpec{
		ID:              d.ID,
		Name:            d.Name,
		ModelID:         d.ModelID,
		X:               d.X,
		Y:               d.Y,
		InteractionType: d.InteractionType,
		WeaponClass:     d.WeaponClass,
		Parts:           d.Parts,
	}
}
