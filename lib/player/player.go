package player

import (
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"tw_wind/config"
	"tw_wind/lib/pet"
	"tw_wind/lib/skill"
)

type MartialSoul struct {
	SoulID    int32
	Name      string
	Stage     int16   // 武魂套装档位
	Star      int16   // 最高槽位等级
	SlotStars []int16 // 十三星宿槽位等级
	Bonus     CombatStats
	Skills    []int32
	ExtFields map[string]any
}

// GetBonusStats 返回武魂提供的属性加成
func (ms *MartialSoul) GetBonusStats() CombatStats {
	if ms == nil {
		return CombatStats{}
	}
	return ms.Bonus
}

// EnsureMartialSoul 初始化武魂数据结构并对齐十三星宿槽位
func (p *Player) EnsureMartialSoul() *MartialSoul {
	if p == nil {
		return nil
	}
	if p.Soul == nil {
		p.Soul = &MartialSoul{
			SoulID: 1,
			Name:   "天梁",
		}
	}
	if len(p.Soul.SlotStars) < WuhunSlotCount {
		padded := make([]int16, WuhunSlotCount)
		copy(padded, p.Soul.SlotStars)
		p.Soul.SlotStars = padded
	} else if len(p.Soul.SlotStars) > WuhunSlotCount {
		p.Soul.SlotStars = p.Soul.SlotStars[:WuhunSlotCount]
	}
	p.SyncMartialSoulSummary()
	return p.Soul
}

// SyncMartialSoulSummary 同步武魂名称、套装档位与附体属性加成
func (p *Player) SyncMartialSoulSummary() {
	if p == nil || p.Soul == nil {
		return
	}
	ms := p.Soul
	var maxLevel int16
	var maxSlot int
	for idx, lvl := range ms.SlotStars {
		if lvl < 0 {
			ms.SlotStars[idx] = 0
			lvl = 0
		} else if lvl > WuhunMaxLevel {
			ms.SlotStars[idx] = WuhunMaxLevel
			lvl = WuhunMaxLevel
		}
		if lvl > maxLevel {
			maxLevel = lvl
			maxSlot = idx
		}
	}
	ms.Stage = WuhunSetTier(ms.SlotStars)
	ms.Star = maxLevel
	if maxSlot >= 0 && maxSlot < len(WuhunSlotDefs) {
		ms.Name = WuhunSlotDefs[maxSlot].StarName
	}
	ms.Bonus = ComputeWuhunEquipmentBonus(p.Equipment, ms.SlotStars)
}

// Wing 羽翼数据，对应协议 1603 三层羽翼外观
type Wing struct {
	WingID       int32
	Name         string
	Level        int16
	SpriteID     int32
	StatBonus    CombatStats
	Skills       []int32
	MirrorPartID int8
	AccentPartID int8
}

// GetBonusStats 返回羽翼属性加成
func (w *Wing) GetBonusStats() CombatStats {
	if w == nil {
		return CombatStats{}
	}
	return w.StatBonus
}

// Mount 坐骑数据
type Mount struct {
	MountID   int32
	Name      string
	SpriteID  int32
	IsRiding  bool
	StatBonus CombatStats
}

// GetBonusStats 骑乘状态下返回坐骑属性加成
func (m *Mount) GetBonusStats() CombatStats {
	if m != nil && m.IsRiding {
		return m.StatBonus
	}
	return CombatStats{}
}

// TitleDefinition 称号配置
type TitleDefinition struct {
	TitleID     int32
	Name        string
	Bonus       CombatStats
	Description string
}

// Wealth 角色货币与生产精力
type Wealth struct {
	SilverCoins       int64
	StorageSilver     int64
	ReserveCoins      int64 // 绑定消费货币，锻造、武魂淬炼、羽毛合成及部分商店优先扣除
	ImmortalCrystals  int32
	TongBao           int32 // 通宝，用于猎魔等消费
	RechargePoints    int32
	Cultivation       int32 // 修为，用于提升门派技能
	Aura              int32 // 灵气
	Stamina           int16
	MaxStamina        int16
	VitalityEnergy    int16
	MaxVitalityEnergy int16
	SectContribution  int32
	GuildContribution int32
	Popularity        int32
	ChivalryPoints    int32
	ArenaPoints       int32
}

// LearnedSkill 已习得技能
type LearnedSkill struct {
	SkillID     int32
	Name        string
	Level       int16
	Proficiency int32
	CostType    int8 // 0:MP, 1:HP, 2:SP
	CostValue   int32
	AutoCast    bool
	BonusStats  CombatStats // 技能等级提供的常驻属性
}

// SkillBook 技能列表与默认挂机动作
type SkillBook struct {
	Skills        map[int32]*LearnedSkill
	DefaultAction int32 // 0 代表普通攻击
}

// QuestStatus 任务状态
type QuestStatus int8

const (
	QuestStatusAvailable QuestStatus = 0 // 可接取
	QuestStatusAccepted  QuestStatus = 1 // 进行中
	QuestStatusReady     QuestStatus = 2 // 待交付
	QuestStatusCompleted QuestStatus = 3 // 已完成
)

// PlayerQuest 任务进度
type PlayerQuest struct {
	QuestID  string
	Name     string
	Status   QuestStatus
	Progress map[string]int32
}

// AutoHealConfig 挂机自动吃药与战后自动回复储备配置
type AutoHealConfig struct {
	Enabled     bool
	HPThreshold int8
	MPThreshold int8
	AutoHPPool  int64 // 大红药包剩余自动回血储备
	AutoMPPool  int64 // 大蓝药包剩余自动回蓝储备
	AutoHPUsed  int64 // 大红药包累计已用回血量
	AutoMPUsed  int64 // 大蓝药包累计已用回蓝量
}

// ClientGameConfig 客户端基础设置
type ClientGameConfig struct {
	EnableMusic      bool
	EnableSFX        bool
	ReceiveWorldChat bool
	WorldShortcuts   []ShortcutSlot `json:"world_shortcuts,omitempty"`
	BattleShortcuts  []ShortcutSlot `json:"battle_shortcuts,omitempty"`
}

// PKSystem PK 模式与红名值
type PKSystem struct {
	Mode    int8 // 0:和平, 1:善恶组队, 2:自由混战
	PKValue int16
}

// TeamInfo 组队信息
type TeamInfo struct {
	TeamID      int64
	IsLeader    bool
	LeaderID    int32
	FormationID int16
	IsFollowing bool
}

// SocialInfo 社交与宗族信息
type SocialInfo struct {
	Spouse          string
	GuildID         int64
	GuildName       string
	FamilyName      string
	PreviousName    string
	Friends         []int32
	Blacklist       []int32
	FriendIntimacy  map[int32]int32 `json:"friend_intimacy,omitempty"`
	RejectFriendAdd bool            `json:"reject_friend_add,omitempty"`
}

// BattleState 战斗状态
type BattleState int8

const (
	StateNone            BattleState = 0 // 非战斗
	StateWaitingCommand  BattleState = 1 // 等待下达指令
	StateExecutingAction BattleState = 2 // 执行动作
	StateRoundEnd        BattleState = 3 // 回合结算
	StateBattleEnded     BattleState = 4 // 战斗结束
)

// MaxVipLevel 客户端 6141616.png 对应的 VIP 等级上限（0 为无 VIP，1..9 为 V1..V9）
const MaxVipLevel int8 = 9

// ClampVipLevel 将 VIP 等级裁剪至客户端支持的 0..9 范围
func ClampVipLevel(v int8) int8 {
	if v < 0 {
		return 0
	}
	if v > MaxVipLevel {
		return MaxVipLevel
	}
	return v
}

// FormatVipLabel 格式化 VIP 等级展示文本
func FormatVipLabel(v int8) string {
	clamped := ClampVipLevel(v)
	if clamped <= 0 {
		return "无"
	}
	return fmt.Sprintf("V%d", clamped)
}

// VipPrivilegeState 记录账号角色在 VIP 特权面板中的每日配额与离线补偿状态
type VipPrivilegeState struct {
	TrumpetDate           string `json:"trumpet_date,omitempty"`
	TrumpetUsed           int32  `json:"trumpet_used,omitempty"`
	WelfareDate           string `json:"welfare_date,omitempty"`
	TongbaoDate           string `json:"tongbao_date,omitempty"`
	OfflinePendingMinutes int32  `json:"offline_pending_minutes,omitempty"`
	LastOfflineCalcAt     int64  `json:"last_offline_calc_at,omitempty"`
}

// Player 玩家角色数据
type Player struct {
	mu sync.RWMutex `json:"-"`

	Conn                  net.Conn `json:"-"`
	AccountID             int64
	SlotIndex             int8 // 选角栏位 (0..2)
	Username              string
	AuthToken             string
	AccountStatus         int8 // 0:正常, 1:禁言, 2:封禁
	VipLevel              int8
	IsSafetyLocked        bool
	CreateTime            int64
	LastLoginTime         int64
	LastSaveTime          int64
	Revision              int64      // 乐观锁版本号
	needsPersistenceFlush bool       `json:"-"`
	ConnLock              sync.Mutex `json:"-"`

	CharID         int32
	Name           string
	SectID         int16 // 门派与种族复合编号，十位代表门派，个位代表种族
	SectCode       int8  // 门派编号 (1..8)
	RaceCode       int8  // 种族编号 (1人族, 2妖族, 3海族, 4羽族)
	Gender         int8  // 0:女, 1:男
	SpriteID       int32
	AvatarID       int32
	HairID         int32
	Title          string
	TitleID        int32
	TitleBonus     CombatStats
	UnlockedTitles map[int32]int64
	RealmBadge     int8 // 实力徽章等级 (0「民」..13「天」)
	Reincarnation  int8

	HP int32
	MP int32
	SP int16

	TotalStats CombatStats

	Level           int8
	Exp             int64
	NextLevelExp    int64
	PotentialPoints int16 // 已通过经验兑换获得的潜能点数（上限等于当前等级）

	MapID        int32
	X            int16
	Y            int16
	Direction    int16
	MountVisible bool

	Build DualBuild

	Bag                 *Inventory
	MaterialBag         *Inventory
	Equipment           *Inventory
	Storage             *Inventory
	EssenceSlot         *Inventory
	ShopBuyback         []*ShopBuybackEntry `json:"shop_buyback,omitempty"`
	BagExpandCount      int8                // 随身背包扩容次数 (0..3，每次 +9 格)
	MaterialExpandCount int8                // 材料背包扩容次数 (0..5，每次 +9 格)
	StorageExpandCount  int8                // 仓库扩容次数 (0..8，对应 18..90 格)

	Mounts       []*Mount
	CurrentMount *Mount
	Pets         []*Pet
	Soul         *MartialSoul
	Mohun        *MohunSystem
	Fabao        *FabaoSystem `json:"fabao,omitempty"`
	Wing         *Wing

	Wealth           Wealth
	Skills           SkillBook
	LifeSkills       map[int32]int16
	Cultivations     CultivationLevel
	PetCultivations  CultivationLevel
	Quests           map[string]*PlayerQuest
	AutoHeal         AutoHealConfig
	AutoBattle       bool
	Config           ClientGameConfig
	PK               PKSystem
	Team             TeamInfo
	Social           SocialInfo
	VipPrivilege     VipPrivilegeState `json:"vip_privilege,omitempty"`
	TowerLastEntryAt   int64             `json:"tower_last_entry_at,omitempty"`
	SixiangLastEntryAt int64             `json:"sixiang_last_entry_at,omitempty"`

	State BattleState `json:"-"`

	Modifiers  []StatModifier `json:"-"`
	Components map[string]any
	ExtData    map[string]any
}

// ExperienceRequiredForLevel 计算升到下一级所需经验
func ExperienceRequiredForLevel(level int) int64 {
	if level < 1 || level >= 125 {
		return 0
	}
	return int64(100 * level * level)
}

// NewPlayer 创建 1 级初始角色
func NewPlayer(conn net.Conn, accountID int64, slotIndex int8, charID int32, name string, sectID int16, gender int8, spriteID int32) *Player {
	sectCode := int8(sectID / 10)
	raceCode := int8(sectID % 10)

	now := time.Now()
	p := &Player{
		Conn:          conn,
		AccountID:     accountID,
		SlotIndex:     slotIndex,
		Revision:      1,
		CharID:        charID,
		Name:          name,
		AccountStatus: 0,
		CreateTime:    now.UnixMilli(),
		SectID:        sectID,
		SectCode:      sectCode,
		RaceCode:      raceCode,
		Gender:        gender,
		SpriteID:      spriteID,
		HairID:        spriteID,
		AvatarID:      int32(ResolvePlayerAvatarID(spriteID, raceCode, gender)),
		Title:         "新秀",
		TitleID:       1001,
		TitleBonus:    CombatStats{MaxHP: 50},
		UnlockedTitles: map[int32]int64{
			1001: now.Unix(),
		},
		Level:        1,
		Exp:          0,
		NextLevelExp: ExperienceRequiredForLevel(1),
		MapID:        2,
		X:            41,
		Y:            40,
		Direction:    2,
		MountVisible: true,

		Build: DualBuild{
			BuildOne: StatPoints{
				Strength:         0,
				Defense:          0,
				Vitality:         0,
				Intellect:        0,
				Agility:          0,
				UnassignedPoints: 5,
			},
			SpecUnlocked: false,
		},

		Bag:         NewInventory("随身背包", DefaultBagCapacity),
		MaterialBag: NewInventory("材料背包", DefaultMaterialRows*BagSlotsPerRow),
		Equipment:   NewInventory("已穿装备", 16),
		Storage:     NewInventory("随身仓库", DefaultStorageCapacity),
		EssenceSlot: NewInventory("魔精镶嵌槽", 8),

		Mounts: make([]*Mount, 0),

		Wealth: Wealth{
			SilverCoins:       1000,
			ReserveCoins:      5000,
			ImmortalCrystals:  0,
			RechargePoints:    0,
			Cultivation:       0,
			Stamina:           100,
			MaxStamina:        100,
			VitalityEnergy:    100,
			MaxVitalityEnergy: 100,
			SectContribution:  0,
			GuildContribution: 0,
			Popularity:        100,
			ChivalryPoints:    0,
			ArenaPoints:       0,
		},

		Skills: SkillBook{
			Skills: make(map[int32]*LearnedSkill),
		},
		LifeSkills: make(map[int32]int16),
		Quests:     make(map[string]*PlayerQuest),

		AutoHeal: AutoHealConfig{
			Enabled:     true,
			HPThreshold: 30,
			MPThreshold: 20,
		},
		AutoBattle: false,
		Config: ClientGameConfig{
			EnableMusic:      true,
			EnableSFX:        true,
			ReceiveWorldChat: true,
		},
		PK: PKSystem{
			Mode:    0,
			PKValue: 0,
		},
		Social: SocialInfo{
			Friends:        make([]int32, 0),
			Blacklist:      make([]int32, 0),
			FriendIntimacy: make(map[int32]int32),
		},

		Components: make(map[string]any),
		ExtData:    make(map[string]any),
	}

	p.RegisterModifier(p.Equipment)
	p.RegisterModifier(p.EssenceSlot)

	p.RecalculateStats()
	p.HP = p.TotalStats.MaxHP
	p.MP = p.TotalStats.MaxMP
	p.SP = 0

	return p
}

// AllocatePoints 分配心法潜能点（OpCode 1128）
func (p *Player) AllocatePoints(spec int8, str, def, vit, intel, agi int16) error {
	if spec != 0 && spec != 1 {
		return errors.New("无效的属性方案编号")
	}
	if str < 0 || def < 0 || vit < 0 || intel < 0 || agi < 0 {
		return errors.New("分配点数不能为负数")
	}
	totalCost := str + def + vit + intel + agi
	if totalCost <= 0 {
		return errors.New("分配点数必须大于零")
	}

	if spec == 1 && !p.Build.SpecUnlocked {
		return errors.New("第二套心法方案尚未解锁")
	}

	targetBuild := &p.Build.BuildOne
	if spec == 1 {
		targetBuild = &p.Build.BuildTwo
	}

	if targetBuild.UnassignedPoints < totalCost {
		return fmt.Errorf("潜能点不足，当前剩余: %d，请求分配: %d", targetBuild.UnassignedPoints, totalCost)
	}

	targetBuild.UnassignedPoints -= totalCost
	targetBuild.Strength += str
	targetBuild.Defense += def
	targetBuild.Vitality += vit
	targetBuild.Intellect += intel
	targetBuild.Agility += agi

	p.RecalculateStats()
	return nil
}

// UnlockSecondBuild 开启第二套属性方案并补足对应的初始可分配潜能点
func (p *Player) UnlockSecondBuild() (int16, error) {
	if p == nil {
		return 0, errors.New("角色实例为空")
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.Build.SpecUnlocked {
		return p.Build.BuildTwo.UnassignedPoints, errors.New("第二套属性方案已经开启")
	}
	if p.Build.BuildTwo.TotalPoints() <= 0 {
		p.Build.BuildTwo = StatPoints{UnassignedPoints: p.ExpectedSpecTotalPoints()}
	}
	p.Build.SpecUnlocked = true
	return p.Build.BuildTwo.UnassignedPoints, nil
}

// SwitchActiveSpec 在已开启的第一套与第二套属性方案之间切换并重算属性
func (p *Player) SwitchActiveSpec(targetSpec int8) (bool, error) {
	if p == nil {
		return false, errors.New("角色实例为空")
	}
	if targetSpec != 0 && targetSpec != 1 {
		return false, errors.New("无效的属性方案编号")
	}

	p.mu.Lock()
	if targetSpec == 1 && !p.Build.SpecUnlocked {
		p.mu.Unlock()
		return false, errors.New("第二套属性方案尚未开启")
	}
	if p.Build.ActiveSpec == targetSpec {
		p.mu.Unlock()
		return false, nil
	}
	p.Build.ActiveSpec = targetSpec
	p.mu.Unlock()

	p.RecalculateStats()
	return true, nil
}

// LevelUp 角色升级，发放 5 点潜能并回满气血法力
func (p *Player) LevelUp() {
	if p.Level >= 125 {
		return
	}
	p.Level++
	p.Build.BuildOne.UnassignedPoints += 5
	if p.Build.SpecUnlocked {
		p.Build.BuildTwo.UnassignedPoints += 5
	}
	p.NextLevelExp = ExperienceRequiredForLevel(int(p.Level))

	p.RecalculateStats()
	p.HP = p.TotalStats.MaxHP
	p.MP = p.TotalStats.MaxMP

	log.Printf("[player] %s 升级至 Lv.%d", p.Name, p.Level)
}

func (p *Player) SectName() string {
	return SectName(p.SectCode)
}

func (p *Player) RaceName() string {
	return RaceName(p.RaceCode)
}

// SectConvertWeaponScope 门派转换时同步转换武器的容器范围
type SectConvertWeaponScope string

const (
	SectConvertWeaponsNone           SectConvertWeaponScope = "none"
	SectConvertWeaponsEquipped       SectConvertWeaponScope = "equipped"
	SectConvertWeaponsEquippedAndBag SectConvertWeaponScope = "equipped_and_bag"
	SectConvertWeaponsAll            SectConvertWeaponScope = "all"
)

// ParseSectConvertWeaponScope 解析门派转换武器范围，空字符串默认转换已装备与背包原门派武器
func ParseSectConvertWeaponScope(raw string) (SectConvertWeaponScope, error) {
	switch SectConvertWeaponScope(strings.TrimSpace(raw)) {
	case "", SectConvertWeaponsEquippedAndBag:
		return SectConvertWeaponsEquippedAndBag, nil
	case SectConvertWeaponsNone:
		return SectConvertWeaponsNone, nil
	case SectConvertWeaponsEquipped:
		return SectConvertWeaponsEquipped, nil
	case SectConvertWeaponsAll:
		return SectConvertWeaponsAll, nil
	default:
		return "", fmt.Errorf("无效的武器转换范围: %s", raw)
	}
}

// ConvertedWeaponSummary 单件已转换武器的变更摘要
type ConvertedWeaponSummary struct {
	Container     string `json:"container"`
	Slot          int16  `json:"slot"`
	InstanceID    int64  `json:"instance_id"`
	OldTemplateID int32  `json:"old_template_id"`
	OldName       string `json:"old_name"`
	NewTemplateID int32  `json:"new_template_id"`
	NewName       string `json:"new_name"`
	RequiredLevel int16  `json:"required_level"`
	Quality       int8   `json:"quality"`
}

// SectConvertResult 门派转换执行结果摘要
type SectConvertResult struct {
	OldSectCode      int8                     `json:"old_sect_code"`
	NewSectCode      int8                     `json:"new_sect_code"`
	OldSectID        int16                    `json:"old_sect_id"`
	NewSectID        int16                    `json:"new_sect_id"`
	WeaponScope      SectConvertWeaponScope   `json:"weapon_scope"`
	ConvertedWeapons []ConvertedWeaponSummary `json:"converted_weapons"`
}

// ConvertSect 转换角色门派，同步复合门派编号、门派技能、快捷栏与对应武器，并重算战斗属性
func (p *Player) ConvertSect(newSect int8, weaponScope SectConvertWeaponScope) (*SectConvertResult, error) {
	if p == nil {
		return nil, fmt.Errorf("角色对象为空")
	}
	if newSect < SectWushuang || newSect > SectTianxuan {
		return nil, fmt.Errorf("无效的门派编号: %d", newSect)
	}
	scope, err := ParseSectConvertWeaponScope(string(weaponScope))
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	oldSect := p.SectCode
	if oldSect <= 0 && p.SectID >= 10 {
		oldSect = int8(p.SectID / 10)
	}
	oldSectID := p.SectID
	race := p.RaceCode
	if race < RaceHuman || race > RaceFeather {
		if p.SectID >= 10 {
			race = int8(p.SectID % 10)
		}
		if race < RaceHuman || race > RaceFeather {
			race = RaceHuman
		}
	}

	p.SectCode = newSect
	p.RaceCode = race
	p.SectID = int16(newSect)*10 + int16(race)

	p.migrateSectSkillsLocked(oldSect, newSect)
	converted := p.convertWeaponsForSectLocked(oldSect, newSect, scope)
	newSectID := p.SectID
	p.mu.Unlock()

	p.RecalculateStats()
	if converted == nil {
		converted = make([]ConvertedWeaponSummary, 0)
	}
	return &SectConvertResult{
		OldSectCode:      oldSect,
		NewSectCode:      newSect,
		OldSectID:        oldSectID,
		NewSectID:        newSectID,
		WeaponScope:      scope,
		ConvertedWeapons: converted,
	}, nil
}

func findLearnedSkillLevelByEntry(skills map[int32]*LearnedSkill, entry skill.CatalogEntry) int16 {
	if len(skills) == 0 {
		return 0
	}
	shown := entry.ShownName()
	for _, sk := range skills {
		if sk == nil {
			continue
		}
		if sk.Name == entry.Name || (shown != "" && sk.Name == shown) {
			return sk.Level
		}
	}
	return 0
}

func (p *Player) migrateSectSkillsLocked(oldSect, newSect int8) {
	oldSkills := p.Skills.Skills
	rebuilt := make(map[int32]*LearnedSkill)

	for id, sk := range oldSkills {
		if sk == nil {
			continue
		}
		if skill.IsUniversalSkillName(sk.Name) {
			rebuilt[id] = sk
		}
	}

	oldMenJi := skill.SectSkillEntries(int(oldSect), skill.TabMenJi)
	oldMenJiLevels := make([]int16, len(oldMenJi))
	for i, entry := range oldMenJi {
		oldMenJiLevels[i] = findLearnedSkillLevelByEntry(oldSkills, entry)
	}

	oldMenXiu := skill.SectSkillEntries(int(oldSect), skill.TabMenXiu)
	oldMenXiuLevels := make([]int16, len(oldMenXiu))
	for i, entry := range oldMenXiu {
		oldMenXiuLevels[i] = findLearnedSkillLevelByEntry(oldSkills, entry)
	}

	newMenJiEntries := skill.SectSkillEntries(int(newSect), skill.TabMenJi)
	for i, sk := range DefaultLearnedSkillsForSect(int(newSect)) {
		if sk == nil {
			continue
		}
		sk.AutoCast = false
		if i < len(oldMenJiLevels) && oldMenJiLevels[i] > 0 {
			lvl := oldMenJiLevels[i]
			if i < len(newMenJiEntries) && newMenJiEntries[i].MaxLevel > 0 && lvl > newMenJiEntries[i].MaxLevel {
				lvl = newMenJiEntries[i].MaxLevel
			}
			sk.Level = lvl
		}
		rebuilt[sk.SkillID] = sk
	}

	newMenXiuEntries := skill.SectSkillEntries(int(newSect), skill.TabMenXiu)
	for i, entry := range newMenXiuEntries {
		if i >= len(oldMenXiuLevels) || oldMenXiuLevels[i] <= 0 {
			continue
		}
		lvl := oldMenXiuLevels[i]
		if entry.MaxLevel > 0 && lvl > entry.MaxLevel {
			lvl = entry.MaxLevel
		}
		clientID := skill.ResolveClientID(int(newSect), skill.TabMenXiu, i/skill.RowsPerPage, i%skill.RowsPerPage, entry.Name)
		rebuilt[clientID] = &LearnedSkill{
			SkillID:   clientID,
			Name:      entry.Name,
			Level:     lvl,
			CostType:  0,
			CostValue: 0,
			AutoCast:  false,
		}
	}

	p.Skills.Skills = rebuilt
	cleanInvalidSkillShortcuts(p.Config.BattleShortcuts, rebuilt)
	cleanInvalidSkillShortcuts(p.Config.WorldShortcuts, rebuilt)
}

func cleanInvalidSkillShortcuts(slots []ShortcutSlot, skills map[int32]*LearnedSkill) {
	for i := range slots {
		actionID := slots[i].ActionID
		if actionID <= 0 {
			continue
		}
		idStr := strconv.FormatInt(int64(actionID), 10)
		if !strings.HasPrefix(idStr, "9") {
			continue
		}
		skillID := (actionID % 90000000) / 10
		if _, ok := skills[skillID]; !ok {
			slots[i].ActionID = 0
			slots[i].Name = ""
			slots[i].Extra = 0
		}
	}
}

func convertWeaponItemForSect(it *Item, targetSect int8, container string, slot int16) (*ConvertedWeaponSummary, bool) {
	if it == nil {
		return nil, false
	}
	it.SyncMetaFromTemplate()
	if it.Slot != EquipSlotWeapon || it.IsFabao() || it.IsWing() {
		return nil, false
	}
	oldTpl, ok := config.GetEquipmentTemplate(it.TemplateID)
	if !ok || oldTpl == nil || oldTpl.Slot != 13 {
		return nil, false
	}
	oldReqSect := config.ParseSectCode(oldTpl.RequiredSect)
	if oldReqSect == targetSect {
		return nil, false
	}
	newTpl, ok := config.FindWeaponTemplateForSect(oldTpl, targetSect)
	if !ok || newTpl == nil {
		return nil, false
	}

	crossAttackType := config.IsPhysicalSect(oldReqSect) != config.IsPhysicalSect(targetSect)
	targetIsMagic := config.IsMagicSect(targetSect)

	oldTemplateID := it.TemplateID
	oldName := it.Name

	it.TemplateID = newTpl.TemplateID
	it.Name = newTpl.Name
	it.Slot = EquipSlot(newTpl.Slot)
	it.RequiredLevel = newTpl.RequiredLevel
	it.RequiredSect = targetSect
	if newTpl.MaxDurability > 0 {
		it.MaxDurability = newTpl.MaxDurability
		if it.Durability <= 0 || it.Durability > newTpl.MaxDurability {
			it.Durability = newTpl.MaxDurability
		}
	}

	if it.IsIdentified && len(it.Qualifications) > 0 {
		it.Qualifications = config.AdaptQualificationsForSectSwitch(newTpl, it.Quality, it.Qualifications, crossAttackType)
	}

	if it.AppendLevel > 0 {
		key := strings.TrimSpace(it.AppendStatKey)
		if crossAttackType {
			switch {
			case targetIsMagic && key == "phys_atk":
				key = "mag_atk"
			case !targetIsMagic && key == "mag_atk":
				key = "phys_atk"
			case !targetIsMagic && key == "max_mp":
				key = "phys_atk"
			}
		}
		allowed := newTpl.AvailableAppendStats(it.Quality)
		matched := false
		for _, def := range allowed {
			if def.Key == key {
				matched = true
				break
			}
		}
		if matched {
			it.AppendStatKey = key
		} else if len(allowed) > 0 {
			it.AppendStatKey = allowed[0].Key
		} else {
			it.AppendStatKey = ""
			it.AppendLevel = 0
		}
	}

	if len(it.SpecialEffects) > 0 {
		remapped := make([]int32, 0, len(it.SpecialEffects))
		for _, effID := range it.SpecialEffects {
			if crossAttackType {
				if targetIsMagic && effID == config.EquipEffectBiZhong {
					effID = config.EquipEffectFaNu
				} else if !targetIsMagic && effID == config.EquipEffectFaNu {
					effID = config.EquipEffectBiZhong
				}
			}
			if config.IsEquipSpecialEffectAllowed(newTpl, effID) {
				remapped = append(remapped, effID)
			}
		}
		it.SpecialEffects = config.NormalizeEquipSpecialEffects(remapped)
	}

	it.SyncMetaFromTemplate()
	it.CalculateScore()

	return &ConvertedWeaponSummary{
		Container:     container,
		Slot:          slot,
		InstanceID:    it.InstanceID,
		OldTemplateID: oldTemplateID,
		OldName:       oldName,
		NewTemplateID: it.TemplateID,
		NewName:       it.Name,
		RequiredLevel: it.RequiredLevel,
		Quality:       it.Quality,
	}, true
}

func (p *Player) convertWeaponsInInventoryLocked(inv *Inventory, container string, oldSect, newSect int8, out *[]ConvertedWeaponSummary) {
	if inv == nil {
		return
	}
	inv.mu.Lock()
	defer inv.mu.Unlock()
	if len(inv.Slots) == 0 {
		return
	}
	slots := make([]int16, 0, len(inv.Slots))
	for slot, it := range inv.Slots {
		if it != nil {
			slots = append(slots, slot)
		}
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })
	for _, slot := range slots {
		it := inv.Slots[slot]
		if it == nil {
			continue
		}
		itemSect := it.RequiredSect
		if tpl, ok := config.GetEquipmentTemplate(it.TemplateID); ok && tpl != nil && tpl.Slot == 13 {
			itemSect = config.ParseSectCode(tpl.RequiredSect)
		}
		if itemSect != oldSect {
			continue
		}
		if summary, changed := convertWeaponItemForSect(it, newSect, container, slot); changed && summary != nil {
			*out = append(*out, *summary)
		}
	}
}

func (p *Player) convertWeaponsForSectLocked(oldSect, newSect int8, scope SectConvertWeaponScope) []ConvertedWeaponSummary {
	if scope == SectConvertWeaponsNone {
		return nil
	}
	out := make([]ConvertedWeaponSummary, 0, 2)
	if p.Equipment != nil {
		p.Equipment.mu.Lock()
		weapon := p.Equipment.Slots[int16(EquipSlotWeapon)]
		if weapon != nil {
			if summary, changed := convertWeaponItemForSect(weapon, newSect, "equip", int16(EquipSlotWeapon)); changed && summary != nil {
				out = append(out, *summary)
			}
		}
		p.Equipment.mu.Unlock()
	}
	if scope == SectConvertWeaponsEquippedAndBag || scope == SectConvertWeaponsAll {
		p.convertWeaponsInInventoryLocked(p.Bag, "bag", oldSect, newSect, &out)
	}
	if scope == SectConvertWeaponsAll {
		p.convertWeaponsInInventoryLocked(p.Storage, "storage", oldSect, newSect, &out)
	}
	return out
}

// ConvertRace 转换角色种族并同步复合门派编号、骨骼外观与战斗属性
func (p *Player) ConvertRace(newRace int8) error {
	if p == nil {
		return fmt.Errorf("角色对象为空")
	}
	if newRace < RaceHuman || newRace > RaceFeather {
		return fmt.Errorf("无效的种族编号: %d", newRace)
	}
	def, ok := ResolveAppearanceForRace(newRace, p.Gender)
	if !ok {
		return fmt.Errorf("未找到种族 %d 与性别 %d 对应的外观定义", newRace, p.Gender)
	}

	p.mu.Lock()
	if p.SectCode <= 0 && p.SectID >= 10 {
		p.SectCode = int8(p.SectID / 10)
	}
	p.RaceCode = newRace
	p.SectID = int16(p.SectCode)*10 + int16(newRace)
	p.SpriteID = def.SpriteID
	p.AvatarID = def.AvatarID
	p.HairID = def.AvatarID
	p.mu.Unlock()

	p.RecalculateStats()
	return nil
}

// 角色性别编码，与存档及客户端协议保持一致
const (
	GenderFemale int8 = 0
	GenderMale   int8 = 1
)

// UnequippedGenderItemSummary 记录因性别限制不兼容而自动卸下的装备或时装
type UnequippedGenderItemSummary struct {
	Slot            int16  `json:"slot"`
	InstanceID      int64  `json:"instance_id"`
	TemplateID      int32  `json:"template_id"`
	Name            string `json:"name"`
	TargetContainer string `json:"target_container"`
	TargetSlot      int16  `json:"target_slot"`
}

// GenderConvertResult 记录性别转换前后的外观变化与自动卸下物品清单
type GenderConvertResult struct {
	OldGender       int8                          `json:"old_gender"`
	NewGender       int8                          `json:"new_gender"`
	OldSpriteID     int32                         `json:"old_sprite_id"`
	NewSpriteID     int32                         `json:"new_sprite_id"`
	OldAvatarID     int32                         `json:"old_avatar_id"`
	NewAvatarID     int32                         `json:"new_avatar_id"`
	UnequippedItems []UnequippedGenderItemSummary `json:"unequipped_items,omitempty"`
}

func isItemGenderIncompatible(item *Item, newGender int8) bool {
	if item == nil {
		return false
	}
	item.SyncMetaFromTemplate()
	return (item.RequiredGender == 1 && newGender == GenderFemale) ||
		(item.RequiredGender == 2 && newGender == GenderMale)
}

func countFreeSlotsLocked(inv *Inventory, capacity int16) int {
	if inv == nil || capacity <= 0 {
		return 0
	}
	free := 0
	for slot := int16(1); slot <= capacity; slot++ {
		if it, ok := inv.Slots[slot]; !ok || it == nil {
			free++
		}
	}
	return free
}

// ConvertGender 转换角色性别，自动卸下不兼容的性别限定装备或时装并同步外观与属性
func (p *Player) ConvertGender(newGender int8) (*GenderConvertResult, error) {
	if p == nil {
		return nil, fmt.Errorf("角色对象为空")
	}
	if newGender != GenderFemale && newGender != GenderMale {
		return nil, fmt.Errorf("无效的性别编号: %d", newGender)
	}

	storage := p.EnsureStorage()

	p.mu.Lock()
	raceCode := p.RaceCode
	if raceCode < RaceHuman || raceCode > RaceFeather {
		if p.SectID >= 10 {
			raceCode = int8(p.SectID % 10)
		}
		if raceCode < RaceHuman || raceCode > RaceFeather {
			raceCode = RaceHuman
		}
	}
	def, ok := ResolveAppearanceForRace(raceCode, newGender)
	if !ok {
		p.mu.Unlock()
		return nil, fmt.Errorf("未找到种族 %d 与性别 %d 对应的外观定义", raceCode, newGender)
	}

	if p.Bag == nil {
		p.Bag = NewInventory("随身背包", DefaultBagCapacity)
	}
	bag := p.Bag
	equip := p.Equipment

	var unequipped []UnequippedGenderItemSummary
	if equip != nil {
		equip.mu.Lock()
		if len(equip.Slots) > 0 {
			slots := make([]int16, 0, len(equip.Slots))
			for slot, it := range equip.Slots {
				if it != nil {
					slots = append(slots, slot)
				}
			}
			sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })

			incompatibleSlots := make([]int16, 0)
			for _, slot := range slots {
				if isItemGenderIncompatible(equip.Slots[slot], newGender) {
					incompatibleSlots = append(incompatibleSlots, slot)
				}
			}

			if len(incompatibleSlots) > 0 {
				bag.mu.Lock()
				if bag.Slots == nil {
					bag.Slots = make(map[int16]*Item)
				}
				lockStorage := storage != nil && storage != bag
				if lockStorage {
					storage.mu.Lock()
					if storage.Slots == nil {
						storage.Slots = make(map[int16]*Item)
					}
				}

				bagCap := bag.Capacity
				if bagCap <= 0 {
					bagCap = DefaultBagCapacity
				}
				storageCap := int16(0)
				if lockStorage {
					storageCap = storage.Capacity
					if storageCap <= 0 {
						storageCap = DefaultStorageCapacity
					}
				}

				bagFree := countFreeSlotsLocked(bag, bagCap)
				storageFree := 0
				if lockStorage {
					storageFree = countFreeSlotsLocked(storage, storageCap)
				}
				if bagFree+storageFree < len(incompatibleSlots) {
					if lockStorage {
						storage.mu.Unlock()
					}
					bag.mu.Unlock()
					equip.mu.Unlock()
					p.mu.Unlock()
					return nil, fmt.Errorf("随身背包与仓库空位不足，无法卸下不兼容的性别限定装备/时装")
				}

				unequipped = make([]UnequippedGenderItemSummary, 0, len(incompatibleSlots))
				for _, slot := range incompatibleSlots {
					it := equip.Slots[slot]
					var targetContainer string
					var targetSlot int16
					if dstSlot, ok := findLowestFreeSlot(bag, bagCap); ok {
						bag.Slots[dstSlot] = it
						targetContainer = "bag"
						targetSlot = dstSlot
					} else if lockStorage {
						if dstSlot, ok := findLowestFreeSlot(storage, storageCap); ok {
							storage.Slots[dstSlot] = it
							targetContainer = "storage"
							targetSlot = dstSlot
						}
					}
					delete(equip.Slots, slot)
					unequipped = append(unequipped, UnequippedGenderItemSummary{
						Slot:            slot,
						InstanceID:      it.InstanceID,
						TemplateID:      it.TemplateID,
						Name:            it.Name,
						TargetContainer: targetContainer,
						TargetSlot:      targetSlot,
					})
				}

				if lockStorage {
					storage.mu.Unlock()
				}
				bag.mu.Unlock()
			}
		}
		equip.mu.Unlock()
	}

	result := &GenderConvertResult{
		OldGender:       p.Gender,
		NewGender:       newGender,
		OldSpriteID:     p.SpriteID,
		NewSpriteID:     def.SpriteID,
		OldAvatarID:     p.AvatarID,
		NewAvatarID:     def.AvatarID,
		UnequippedItems: unequipped,
	}
	p.Gender = newGender
	p.SpriteID = def.SpriteID
	p.AvatarID = def.AvatarID
	p.HairID = def.AvatarID
	p.mu.Unlock()

	p.RecalculateStats()
	return result, nil
}

func (p *Player) RegisterModifier(mod StatModifier) {
	if mod != nil {
		p.Modifiers = append(p.Modifiers, mod)
	}
}

// ReincarnationDescription 返回转世阶数文本
func (p *Player) ReincarnationDescription() string {
	switch p.Reincarnation {
	case 0:
		return "未转世"
	case 1:
		return "一转破凡"
	case 2:
		return "二转伏魔"
	case 3:
		return "三转飞仙"
	default:
		return fmt.Sprintf("%d转金仙", p.Reincarnation)
	}
}

// 角色基础体力上限与基础活力上限
const (
	BaseMaxStamina        int16 = 100
	BaseMaxVitalityEnergy int16 = 100
)

// RecalculateStats 重算角色总属性与战力徽章，并限制气血法力不超过上限
func (p *Player) RecalculateStats() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.Equipment != nil {
		p.Build.EquipmentBonus = p.Equipment.GetBonusPoints()
	}
	p.TotalStats = p.computeTotalStatsLocked()
	p.RealmBadge = StrengthBadgeFromBreakdown(ComputePlayerPowerBreakdown(p))

	staminaBonus, vitalityBonus := ComputeTongXiuEnergyBonus(p.Skills.Skills)
	newMaxStamina := BaseMaxStamina + staminaBonus
	if p.Wealth.MaxStamina > 0 && newMaxStamina > p.Wealth.MaxStamina {
		p.Wealth.Stamina += newMaxStamina - p.Wealth.MaxStamina
	}
	p.Wealth.MaxStamina = newMaxStamina
	if p.Wealth.Stamina > p.Wealth.MaxStamina {
		p.Wealth.Stamina = p.Wealth.MaxStamina
	}
	newMaxVitality := BaseMaxVitalityEnergy + vitalityBonus
	if p.Wealth.MaxVitalityEnergy > 0 && newMaxVitality > p.Wealth.MaxVitalityEnergy {
		p.Wealth.VitalityEnergy += newMaxVitality - p.Wealth.MaxVitalityEnergy
	}
	p.Wealth.MaxVitalityEnergy = newMaxVitality
	if p.Wealth.VitalityEnergy > p.Wealth.MaxVitalityEnergy {
		p.Wealth.VitalityEnergy = p.Wealth.MaxVitalityEnergy
	}

	if p.HP > p.TotalStats.MaxHP || p.HP == 0 {
		p.HP = p.TotalStats.MaxHP
	}
	if p.MP > p.TotalStats.MaxMP || p.MP == 0 {
		p.MP = p.TotalStats.MaxMP
	}
	if p.SP > p.TotalStats.MaxSP {
		p.SP = p.TotalStats.MaxSP
	}
	p.recalculatePetsLocked()
}

// GetTotalStats 返回角色当前总战斗属性
func (p *Player) GetTotalStats() CombatStats {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.computeTotalStatsLocked()
}

// ComputeTongXiuBonusStats 汇总角色已学通修技能提供的常驻面板与元素属性加成（按技能名去重）
func ComputeTongXiuBonusStats(skills map[int32]*LearnedSkill) CombatStats {
	var bonus CombatStats
	if len(skills) == 0 {
		return bonus
	}
	seen := make(map[string]bool)
	for _, sk := range skills {
		if sk == nil || sk.Level <= 0 || seen[sk.Name] {
			continue
		}
		spec, ok := skill.LookupTongXiuSpec(sk.Name)
		if !ok {
			continue
		}
		seen[sk.Name] = true
		lvl := int32(sk.Level)
		bonus.PhysAtk += spec.PhysAtkPerLevel * lvl
		bonus.MagAtk += spec.MagAtkPerLevel * lvl
		bonus.PhysDef += spec.PhysDefPerLevel * lvl
		bonus.MagDef += spec.MagDefPerLevel * lvl
		bonus.MaxHP += spec.MaxHPPerLevel * lvl
		bonus.MaxHPPercent += spec.MaxHPPercentPerLevel * lvl
		bonus.MaxMP += spec.CalcMaxMPBonus(sk.Level)
		bonus.LightningAtk += spec.LightningAtkPerLevel * lvl
		bonus.WindResist += int16(int32(spec.WindResistPerLevel) * lvl)
		bonus.LightningResist += int16(int32(spec.LightningResistPerLevel) * lvl)
		bonus.WaterResist += int16(int32(spec.WaterResistPerLevel) * lvl)
		bonus.FireResist += int16(int32(spec.FireResistPerLevel) * lvl)
		bonus.EarthResist += int16(int32(spec.EarthResistPerLevel) * lvl)
		bonus.SealHit += int16(int32(spec.SealHitPerLevel) * lvl)
		bonus.SealResist += int16(int32(spec.SealResistPerLevel) * lvl)
		bonus.PoisonDamageBonus += spec.PoisonDmgBonusPerLevel * lvl
		bonus.PoisonDamageReduce += spec.PoisonDmgReducePerLevel * lvl
	}
	return bonus
}

// ComputeTongXiuEnergyBonus 汇总已学生活/通修技能提供的体力上限与活力上限加成（按技能名去重）
func ComputeTongXiuEnergyBonus(skills map[int32]*LearnedSkill) (maxStaminaBonus, maxVitalityBonus int16) {
	if len(skills) == 0 {
		return 0, 0
	}
	seen := make(map[string]bool)
	for _, sk := range skills {
		if sk == nil || sk.Level <= 0 || seen[sk.Name] {
			continue
		}
		spec, ok := skill.LookupTongXiuSpec(sk.Name)
		if !ok {
			continue
		}
		seen[sk.Name] = true
		lvl := int32(sk.Level)
		if spec.MaxStaminaPerLevel > 0 {
			maxStaminaBonus += int16(int32(spec.MaxStaminaPerLevel) * lvl)
		}
		if spec.MaxVitalityPerLevel > 0 {
			maxVitalityBonus += int16(int32(spec.MaxVitalityPerLevel) * lvl)
		}
	}
	return maxStaminaBonus, maxVitalityBonus
}

func scalePositiveInt32(val int32, rate float64) int32 {
	if val <= 0 || rate <= 0 {
		return 0
	}
	return int32(math.Round(float64(val) * rate))
}

func scalePositiveInt16(val int16, rate float64) int16 {
	if val <= 0 || rate <= 0 {
		return 0
	}
	return int16(math.Round(float64(val) * rate))
}

func scalePositiveInt8(val int8, rate float64) int8 {
	if val <= 0 || rate <= 0 {
		return 0
	}
	return int8(math.Round(float64(val) * rate))
}

func scaleCombatStatsByRate(base CombatStats, rate float64) CombatStats {
	if rate <= 0 {
		return CombatStats{}
	}
	return CombatStats{
		MaxHP:            scalePositiveInt32(base.MaxHP, rate),
		MaxMP:            scalePositiveInt32(base.MaxMP, rate),
		PhysAtk:          scalePositiveInt32(base.PhysAtk, rate),
		MagAtk:           scalePositiveInt32(base.MagAtk, rate),
		PhysDef:          scalePositiveInt32(base.PhysDef, rate),
		MagDef:           scalePositiveInt32(base.MagDef, rate),
		Speed:            scalePositiveInt16(base.Speed, rate),
		Hit:              scalePositiveInt16(base.Hit, rate),
		Dodge:            scalePositiveInt16(base.Dodge, rate),
		PhysCrit:         scalePositiveInt16(base.PhysCrit, rate),
		MagCrit:          scalePositiveInt16(base.MagCrit, rate),
		CritDamage:       scalePositiveInt16(base.CritDamage, rate),
		CritDamageResist: scalePositiveInt16(base.CritDamageResist, rate),
		PhysCritResist:   scalePositiveInt16(base.PhysCritResist, rate),
		MagCritResist:    scalePositiveInt16(base.MagCritResist, rate),
		SealHit:          scalePositiveInt16(base.SealHit, rate),
		SealResist:       scalePositiveInt16(base.SealResist, rate),
		CurseResist:      scalePositiveInt16(base.CurseResist, rate),
		HealPower:        scalePositiveInt16(base.HealPower, rate),
		DamageBonus:      scalePositiveInt16(base.DamageBonus, rate),
		PhysDamageBonus:  scalePositiveInt16(base.PhysDamageBonus, rate),
		MagDamageBonus:   scalePositiveInt16(base.MagDamageBonus, rate),
		DamageReduce:     scalePositiveInt16(base.DamageReduce, rate),
		PhysDamageReduce: scalePositiveInt16(base.PhysDamageReduce, rate),
		MagDamageReduce:  scalePositiveInt16(base.MagDamageReduce, rate),
		PhysFlatDamage:   scalePositiveInt32(base.PhysFlatDamage, rate),
		MagFlatDamage:    scalePositiveInt32(base.MagFlatDamage, rate),
		LightningCrit:    scalePositiveInt8(base.LightningCrit, rate),
		WindCrit:         scalePositiveInt8(base.WindCrit, rate),
		FireCrit:         scalePositiveInt8(base.FireCrit, rate),
		WaterCrit:        scalePositiveInt8(base.WaterCrit, rate),
		EarthCrit:        scalePositiveInt8(base.EarthCrit, rate),
		LightningAtk:     scalePositiveInt32(base.LightningAtk, rate),
		WindAtk:          scalePositiveInt32(base.WindAtk, rate),
		FireAtk:          scalePositiveInt32(base.FireAtk, rate),
		WaterAtk:         scalePositiveInt32(base.WaterAtk, rate),
		EarthAtk:         scalePositiveInt32(base.EarthAtk, rate),
		LightningResist:  scalePositiveInt16(base.LightningResist, rate),
		WindResist:       scalePositiveInt16(base.WindResist, rate),
		FireResist:       scalePositiveInt16(base.FireResist, rate),
		WaterResist:      scalePositiveInt16(base.WaterResist, rate),
		EarthResist:      scalePositiveInt16(base.EarthResist, rate),
		MaxHPPercent:     scalePositiveInt32(base.MaxHPPercent, rate),
		MaxMPPercent:     scalePositiveInt16(base.MaxMPPercent, rate),
		PhysPenetrate:    scalePositiveInt16(base.PhysPenetrate, rate),
		MagPenetrate:     scalePositiveInt16(base.MagPenetrate, rate),
		DefenseEnhance:   scalePositiveInt16(base.DefenseEnhance, rate),
		MagDefEnhance:    scalePositiveInt16(base.MagDefEnhance, rate),
	}
}

// ComputeTongXiuEquipmentBonus 按归元护体、灵力精通、人兵合一、金钟罡气对对应部位已穿戴装备按百分比增幅
func ComputeTongXiuEquipmentBonus(equip *Inventory, skills map[int32]*LearnedSkill) CombatStats {
	var total CombatStats
	if equip == nil || len(skills) == 0 {
		return total
	}
	seen := make(map[string]bool)
	for _, sk := range skills {
		if sk == nil || sk.Level <= 0 || seen[sk.Name] {
			continue
		}
		spec, ok := skill.LookupTongXiuSpec(sk.Name)
		if !ok || spec.EquipPercentPerLevel <= 0 || len(spec.EquipSlots) == 0 {
			continue
		}
		seen[sk.Name] = true
		lvl := sk.Level
		if spec.MaxLevel > 0 && lvl > spec.MaxLevel {
			lvl = spec.MaxLevel
		}
		rate := float64(int32(lvl)*int32(spec.EquipPercentPerLevel)) / 100.0
		for _, slotID := range spec.EquipSlots {
			item := equip.GetSlotItem(EquipSlot(slotID))
			if item == nil {
				continue
			}
			total.Add(scaleCombatStatsByRate(item.GetTotalStats(), rate))
		}
	}
	return total
}

// LearnTongXiuSkill 原子校验并扣除修为、经验与货币（储备金优先），提升指定通修技能等级并重算属性
func (p *Player) LearnTongXiuSkill(spec skill.TongXiuSpec, addLevels int16, cultCost int32, expCost, coinCost int64, allowSilverFallback bool) (newLevel int16, usedReserve, usedSilver int64, err error) {
	if p == nil {
		return 0, 0, 0, fmt.Errorf("角色尚未就绪")
	}
	if addLevels <= 0 {
		return 0, 0, 0, fmt.Errorf("升级级数非法")
	}

	p.mu.Lock()
	if p.Skills.Skills == nil {
		p.Skills.Skills = make(map[int32]*LearnedSkill)
	}
	var target *LearnedSkill
	for _, sk := range p.Skills.Skills {
		if sk != nil && sk.Name == spec.Name {
			target = sk
			break
		}
	}
	var curLevel int16
	if target != nil {
		curLevel = target.Level
	}
	if curLevel >= spec.MaxLevel {
		p.mu.Unlock()
		return curLevel, 0, 0, fmt.Errorf("【%s】已达到最高等级（%d级），无法继续升级", spec.Name, spec.MaxLevel)
	}
	effectiveCap := skill.TongXiuEffectiveCap(spec, int(p.Level))
	if curLevel >= effectiveCap {
		curPlayerLv := int(p.Level)
		p.mu.Unlock()
		if spec.MaxLevel > 0 && spec.MaxLevel <= 12 {
			return curLevel, 0, 0, fmt.Errorf("角色等级不足，升级【%s】至 %d 级需要角色达到 %d 级（当前 %d 级）", spec.Name, curLevel+1, (int(curLevel)+1)*10, curPlayerLv)
		}
		return curLevel, 0, 0, fmt.Errorf("角色等级不足，【%s】当前最高可学习至 %d 级（不能超过角色等级）", spec.Name, effectiveCap)
	}
	if int(curLevel)+int(addLevels) > int(effectiveCap) {
		addLevels = effectiveCap - curLevel
	}
	if p.Wealth.Cultivation < cultCost {
		curCult := p.Wealth.Cultivation
		p.mu.Unlock()
		return curLevel, 0, 0, fmt.Errorf("修为不足，升级【%s】需要 %d 修为（当前 %d）", spec.Name, cultCost, curCult)
	}
	if p.Exp < expCost {
		curExp := p.Exp
		p.mu.Unlock()
		return curLevel, 0, 0, fmt.Errorf("经验不足，升级【%s】需要 %d 经验（当前 %d）", spec.Name, expCost, curExp)
	}
	if coinCost > 0 {
		var ok bool
		usedReserve, usedSilver, _, ok = p.SpendCoinWithReserveFirst(coinCost, allowSilverFallback)
		if !ok {
			curReserve := p.Wealth.ReserveCoins
			curSilver := p.Wealth.SilverCoins
			p.mu.Unlock()
			return curLevel, 0, 0, fmt.Errorf("储备金与银两合计不足，升级【%s】需要 %d（当前储备金 %d，银两 %d）", spec.Name, coinCost, curReserve, curSilver)
		}
	}
	p.Wealth.Cultivation -= cultCost
	p.Exp -= expCost
	if target == nil {
		target = &LearnedSkill{
			SkillID: spec.SkillID,
			Name:    spec.Name,
			Level:   0,
		}
		p.Skills.Skills[spec.SkillID] = target
	}
	target.Level += addLevels
	newLevel = target.Level
	p.mu.Unlock()

	p.RecalculateStats()
	return newLevel, usedReserve, usedSilver, nil
}

func (p *Player) computeTotalStatsLocked() CombatStats {
	build := p.Build
	if p.Equipment != nil {
		build.EquipmentBonus = p.Equipment.GetBonusPoints()
	}

	total := build.GetBonusStats(p.RaceCode, p.Level)

	for _, mod := range p.Modifiers {
		if mod != nil {
			total.Add(mod.GetBonusStats())
		}
	}

	if p.Soul != nil {
		if len(p.Soul.SlotStars) > 0 {
			total.Add(ComputeWuhunEquipmentBonus(p.Equipment, p.Soul.SlotStars))
		} else {
			total.Add(p.Soul.Bonus)
		}
	}

	if p.Mohun != nil {
		total.Add(ComputeMohunEquippedBonus(p.Mohun))
	}

	if p.Fabao != nil {
		total.Add(ComputeFabaoBonusStats(p))
	}

	if p.Wing != nil {
		total.Add(p.Wing.GetBonusStats())
	}

	if p.CurrentMount != nil {
		total.Add(p.CurrentMount.GetBonusStats())
	}

	total.Add(p.TitleBonus)
	total.Add(p.Cultivations.GetBonusStats())
	total.Add(ComputeTongXiuBonusStats(p.Skills.Skills))
	total.Add(ComputeTongXiuEquipmentBonus(p.Equipment, p.Skills.Skills))

	for _, sk := range p.Skills.Skills {
		if sk != nil {
			total.Add(sk.BonusStats)
			if sk.Level > 0 {
				physAtk, magAtk, maxHP := config.CalcPassivePanelBonus(sk.Name, sk.Level)
				total.PhysAtk += physAtk
				total.MagAtk += magAtk
				total.MaxHP += maxHP
			}
		}
	}

	// 强身术按百分比提升气血上限，冥想术按固定点数提升法力上限
	if fitnessLvl, ok := p.LifeSkills[skill.LifeSkillFitness]; ok && fitnessLvl > 0 {
		rate := float64(fitnessLvl) * 0.01
		total.MaxHP += int32(math.Round(float64(total.MaxHP) * rate))
	}
	if medLvl, ok := p.LifeSkills[skill.LifeSkillMeditation]; ok && medLvl > 0 {
		total.MaxMP += int32(medLvl) * 20
	}

	// 万分比生命与法力上限加成
	if total.MaxHPPercent > 0 {
		total.MaxHP += int32(math.Round(float64(total.MaxHP) * float64(total.MaxHPPercent) / 10000.0))
	}
	if total.MaxMPPercent > 0 {
		total.MaxMP += int32(math.Round(float64(total.MaxMP) * float64(total.MaxMPPercent) / 10000.0))
	}

	if p.Equipment != nil {
		total.Add(ComputeEquipmentSetBonus(p.Equipment))
	}

	// 武魂套装五维百分比加成
	if p.Soul != nil && len(p.Soul.SlotStars) > 0 {
		ApplyWuhunSetBonus(&total, WuhunSetTier(p.Soul.SlotStars))
	}

	// 被动门修按最终物理攻击力比例转化为法术攻击力（如剑宗专精）
	var physToMagRate float64
	for _, sk := range p.Skills.Skills {
		if sk != nil && sk.Level > 0 {
			physToMagRate += config.CalcPassivePhysToMagAtkRate(sk.Name, sk.Level)
		}
	}
	if physToMagRate > 0 && total.PhysAtk > 0 {
		total.MagAtk += int32(math.Round(float64(total.PhysAtk) * physToMagRate))
	}

	return total
}

// FormatAttributeTabStrings 生成人物属性面板四大页签文本（Screen 8 Element 8005）
func (p *Player) FormatAttributeTabStrings() []string {
	stats := p.TotalStats
	if stats.MaxHP == 0 {
		stats = p.GetTotalStats()
	}

	power := p.CalculateCombatPower()
	tab0 := fmt.Sprintf("0*9等级：*0%d_*9战力：*0%d_*9称号：*0%s_*9生命：*0%d/%d_*9法力：*0%d/%d_*9怒气：*0%d/%d_*9转世：*0%s_*9升级经验：*0%d_*9实际经验：*0%d",
		p.Level,
		power,
		p.Title,
		p.HP, stats.MaxHP,
		p.MP, stats.MaxMP,
		p.SP, stats.MaxSP,
		p.ReincarnationDescription(),
		p.NextLevelExp,
		p.Exp,
	)

	tab1Parts := []string{
		fmt.Sprintf("1*9攻击：*0%d", stats.PhysAtk),
		fmt.Sprintf("*9法攻：*0%d", stats.MagAtk),
		fmt.Sprintf("*9防御：*0%d", stats.PhysDef),
		fmt.Sprintf("*9法防：*0%d", stats.MagDef),
		fmt.Sprintf("*9速度：*0%d", stats.Speed),
		fmt.Sprintf("*9命中：*0%d", stats.Hit),
		fmt.Sprintf("*9闪躲：*0%d", stats.Dodge),
	}

	critDmgBonusBP := int16(0)
	if stats.CritDamage > BaseCritDamageBP {
		critDmgBonusBP = stats.CritDamage - BaseCritDamageBP
	}

	// 攻防扩展与法宝属性按固定槽位顺序展示，存在（>0）则显示，否则隐藏
	optionalPctSlots := []struct {
		label string
		valBP int32
	}{
		{label: "物暴几率", valBP: int32(stats.PhysCrit)},
		{label: "法暴几率", valBP: int32(stats.MagCrit)},
		{label: "物暴加强", valBP: int32(critDmgBonusBP)},
		{label: "法暴加强", valBP: int32(critDmgBonusBP)},
		{label: "物暴回避", valBP: int32(stats.PhysCritResist)},
		{label: "法暴回避", valBP: int32(stats.MagCritResist)},
		{label: "暴伤回避", valBP: int32(stats.CritDamageResist)},
		{label: "攻击强化", valBP: int32(stats.PhysDamageBonus)},
		{label: "法攻强化", valBP: int32(stats.MagDamageBonus)},
		{label: "防御强化", valBP: int32(stats.DefenseEnhance)},
		{label: "法防强化", valBP: int32(stats.MagDefEnhance)},
		{label: "物理免伤", valBP: int32(stats.PhysDamageReduce)},
		{label: "法术免伤", valBP: int32(stats.MagDamageReduce)},
		{label: "防御忽视", valBP: int32(stats.PhysPenetrate)},
		{label: "法防忽视", valBP: int32(stats.MagPenetrate)},
	}
	shownOptional := 0
	for _, slot := range optionalPctSlots {
		if slot.valBP <= 0 {
			continue
		}
		// 闪躲后前 3 条紧挨展示，第 4 条起每条前插入一行空白行，与客户端布局一致
		if shownOptional >= 3 {
			tab1Parts = append(tab1Parts, " ")
		}
		tab1Parts = append(tab1Parts, fmt.Sprintf("*9%s：*0%.1f%%", slot.label, float64(slot.valBP)/100.0))
		shownOptional++
	}
	tab1 := strings.Join(tab1Parts, "_")

	elemSpecs := []struct {
		name   string
		atk    int32
		resist int16
		crit   int8
	}{
		{name: "雷", atk: stats.LightningAtk, resist: stats.LightningResist, crit: stats.LightningCrit},
		{name: "风", atk: stats.WindAtk, resist: stats.WindResist, crit: stats.WindCrit},
		{name: "火", atk: stats.FireAtk, resist: stats.FireResist, crit: stats.FireCrit},
		{name: "水", atk: stats.WaterAtk, resist: stats.WaterResist, crit: stats.WaterCrit},
		{name: "土", atk: stats.EarthAtk, resist: stats.EarthResist, crit: stats.EarthCrit},
	}
	tab2Parts := make([]string, 0, len(elemSpecs)*4+2)
	for _, e := range elemSpecs {
		if e.atk > 0 {
			tab2Parts = append(tab2Parts, fmt.Sprintf("*9%s攻：*0+%d", e.name, e.atk))
		}
		if e.resist > 0 {
			tab2Parts = append(tab2Parts, fmt.Sprintf("*9%s防：*0+%d", e.name, e.resist))
		}
		if critBP := int32(stats.MagCrit) + int32(e.crit)*100; critBP > 0 {
			tab2Parts = append(tab2Parts, fmt.Sprintf("*9%s暴几率：*0%.1f%%", e.name, float64(critBP)/100.0))
		}
		if critResBP := int32(stats.MagCritResist); critResBP > 0 {
			tab2Parts = append(tab2Parts, fmt.Sprintf("*9%s暴回避：*0%.1f%%", e.name, float64(critResBP)/100.0))
		}
	}
	if stats.PoisonDamageBonus > 0 {
		tab2Parts = append(tab2Parts, fmt.Sprintf("*9毒伤：*0+%d", stats.PoisonDamageBonus))
	}
	if stats.PoisonDamageReduce > 0 {
		tab2Parts = append(tab2Parts, fmt.Sprintf("*9毒防：*0+%d", stats.PoisonDamageReduce))
	}
	tab2 := "2*0"
	if len(tab2Parts) > 0 {
		tab2 = "2" + strings.Join(tab2Parts, "_")
	}

	tab3 := fmt.Sprintf("3*9银两：*0%d_*9储备金：*0%d_*9充值积分：*0%d_*9仙晶：*0%d_*9修为：*0%d_*9体力：*0%d/%d_*9活力：*0%d/%d_*9门贡：*0%d_*9人气(功德)：*0%d_*9PK值：*0%d_*9配偶：*0%s_*9帮派：*0%s_*9家族：*0%s_*9曾用名：*0%s",
		p.Wealth.SilverCoins,
		p.Wealth.ReserveCoins,
		p.Wealth.RechargePoints,
		p.Wealth.ImmortalCrystals,
		p.Wealth.Cultivation,
		p.Wealth.Stamina, p.Wealth.MaxStamina,
		p.Wealth.VitalityEnergy, p.Wealth.MaxVitalityEnergy,
		p.Wealth.SectContribution,
		p.Wealth.Popularity,
		p.PK.PKValue,
		p.Social.Spouse,
		p.Social.GuildName,
		p.Social.FamilyName,
		p.Social.PreviousName,
	)

	return []string{tab0, tab1, tab2, tab3}
}

func (p *Player) GetID() int32 {
	return p.CharID
}

func (p *Player) GetName() string {
	return p.Name
}

func (p *Player) GetLevel() int8 {
	return p.Level
}

func addInt32Saturated(cur, amount int32) int32 {
	if cur < 0 {
		cur = 0
	}
	if amount <= 0 {
		return cur
	}
	sum := int64(cur) + int64(amount)
	if sum > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(sum)
}

func addInt64Saturated(cur, amount int64) int64 {
	if cur < 0 {
		cur = 0
	}
	if amount <= 0 {
		return cur
	}
	if cur > math.MaxInt64-amount {
		return math.MaxInt64
	}
	return cur + amount
}

func (p *Player) GetSilver() int64 {
	return p.Wealth.SilverCoins
}

func (p *Player) AddSilver(amount int64) {
	if p == nil || amount <= 0 {
		return
	}
	p.Wealth.SilverCoins = addInt64Saturated(p.Wealth.SilverCoins, amount)
}

// AddCultivation 增加角色修为值（带上限保护）
func (p *Player) AddCultivation(amount int32) {
	if p == nil || amount <= 0 {
		return
	}
	if int64(p.Wealth.Cultivation)+int64(amount) > math.MaxInt32 {
		p.Wealth.Cultivation = math.MaxInt32
		return
	}
	p.Wealth.Cultivation += amount
}

func (p *Player) DeductSilver(amount int64) bool {
	if amount <= 0 {
		return true
	}
	if p.Wealth.SilverCoins < amount {
		return false
	}
	p.Wealth.SilverCoins -= amount
	return true
}

func (p *Player) GetReserveCoins() int64 {
	if p == nil {
		return 0
	}
	return p.Wealth.ReserveCoins
}

func (p *Player) AddReserveCoins(amount int64) {
	if p == nil || amount <= 0 {
		return
	}
	p.Wealth.ReserveCoins = addInt64Saturated(p.Wealth.ReserveCoins, amount)
}

// DeductReserveCoins 扣除指定数量储备金，余额不足时返回 false
func (p *Player) DeductReserveCoins(amount int64) bool {
	if amount <= 0 {
		return true
	}
	if p == nil || p.Wealth.ReserveCoins < amount {
		return false
	}
	p.Wealth.ReserveCoins -= amount
	return true
}

// RefundCoins 按原扣款来源退回储备金与银两
func (p *Player) RefundCoins(reserveAmount, silverAmount int64) {
	if p == nil {
		return
	}
	if reserveAmount > 0 {
		p.Wealth.ReserveCoins = addInt64Saturated(p.Wealth.ReserveCoins, reserveAmount)
	}
	if silverAmount > 0 {
		p.Wealth.SilverCoins = addInt64Saturated(p.Wealth.SilverCoins, silverAmount)
	}
}

// SpendCoinWithReserveFirst 优先扣储备金，不足时按 allowSilverFallback 决定要求二次确认或用银两补足差额
func (p *Player) SpendCoinWithReserveFirst(amount int64, allowSilverFallback bool) (usedReserve int64, usedSilver int64, needConfirm bool, ok bool) {
	if amount <= 0 {
		return 0, 0, false, true
	}
	if p == nil {
		return 0, 0, false, false
	}

	reserve := p.Wealth.ReserveCoins
	if reserve < 0 {
		reserve = 0
	}
	silver := p.Wealth.SilverCoins
	if silver < 0 {
		silver = 0
	}

	if reserve >= amount {
		p.Wealth.ReserveCoins -= amount
		return amount, 0, false, true
	}
	if reserve+silver < amount {
		return 0, 0, false, false
	}
	if !allowSilverFallback {
		return 0, 0, true, false
	}

	usedReserve = reserve
	usedSilver = amount - usedReserve
	p.Wealth.ReserveCoins -= usedReserve
	p.Wealth.SilverCoins -= usedSilver
	return usedReserve, usedSilver, false, true
}

func (p *Player) GetExp() int64 {
	return p.Exp
}

func (p *Player) AddExp(amount int64) {
	if p == nil || amount <= 0 {
		return
	}
	p.Exp = addInt64Saturated(p.Exp, amount)
}

func (p *Player) GetPosition() (int32, int16, int16) {
	return p.MapID, p.X, p.Y
}

func (p *Player) GetCrystals() int32 {
	if p == nil || p.Wealth.ImmortalCrystals < 0 {
		return 0
	}
	return p.Wealth.ImmortalCrystals
}

func (p *Player) AddCrystals(amount int32) {
	if p == nil || amount <= 0 {
		return
	}
	p.Wealth.ImmortalCrystals = addInt32Saturated(p.Wealth.ImmortalCrystals, amount)
}

func (p *Player) DeductCrystals(amount int32) bool {
	if amount <= 0 {
		return true
	}
	if p.Wealth.ImmortalCrystals < amount {
		return false
	}
	p.Wealth.ImmortalCrystals -= amount
	return true
}

func (p *Player) GetTongBao() int32 {
	return p.Wealth.TongBao
}

func (p *Player) AddTongBao(amount int32) {
	if p == nil || amount <= 0 {
		return
	}
	p.Wealth.TongBao = addInt32Saturated(p.Wealth.TongBao, amount)
}

func (p *Player) DeductTongBao(amount int32) bool {
	if amount <= 0 {
		return true
	}
	if p.Wealth.TongBao < amount {
		return false
	}
	p.Wealth.TongBao -= amount
	return true
}

// CalculateCombatPower 计算角色战斗力评分
func (p *Player) CalculateCombatPower() int32 {
	stats := p.TotalStats
	if stats.MaxHP == 0 {
		stats = p.GetTotalStats()
	}

	power := int32(0)
	power += stats.PhysAtk * 2
	power += stats.MagAtk * 2
	power += int32(float64(stats.PhysDef) * 1.5)
	power += int32(float64(stats.MagDef) * 1.5)
	power += stats.MaxHP / 5
	power += stats.MaxMP / 10
	power += int32(stats.Speed) * 2
	power += int32(stats.Hit) + int32(stats.Dodge)
	power += int32(stats.PhysCrit+stats.MagCrit) / 10

	if p.Equipment != nil {
		p.Equipment.mu.RLock()
		for _, item := range p.Equipment.Slots {
			if item != nil {
				power += item.CalculateScore()
			}
		}
		p.Equipment.mu.RUnlock()
	}

	return power
}

func (p *Player) dailyClaimCountLocked(key string) int {
	if p.ExtData == nil {
		return 0
	}
	raw, ok := p.ExtData["daily_claims"]
	if !ok || raw == nil {
		return 0
	}
	switch claims := raw.(type) {
	case map[string]int:
		return claims[key]
	case map[string]any:
		switch val := claims[key].(type) {
		case float64:
			return int(val)
		case int:
			return val
		case int64:
			return int(val)
		}
	}
	return 0
}

// CanClaimDailyReward 检查今日在该 NPC 处的领取次数是否未达上限
func (p *Player) CanClaimDailyReward(npcID int32, maxDaily int) bool {
	if p == nil || maxDaily <= 0 {
		return true
	}
	p.mu.RLock()
	defer p.mu.RUnlock()

	key := fmt.Sprintf("%s:%d", time.Now().Format("2006-01-02"), npcID)
	return p.dailyClaimCountLocked(key) < maxDaily
}

// RecordDailyRewardClaim 记录今日在该 NPC 处的领取次数
func (p *Player) RecordDailyRewardClaim(npcID int32) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.ExtData == nil {
		p.ExtData = make(map[string]any)
	}
	key := fmt.Sprintf("%s:%d", time.Now().Format("2006-01-02"), npcID)
	claims := make(map[string]int)
	switch existing := p.ExtData["daily_claims"].(type) {
	case map[string]int:
		for k, v := range existing {
			claims[k] = v
		}
	case map[string]any:
		for k, v := range existing {
			switch val := v.(type) {
			case float64:
				claims[k] = int(val)
			case int:
				claims[k] = val
			case int64:
				claims[k] = int(val)
			}
		}
	}
	claims[key]++
	p.ExtData["daily_claims"] = claims
}

func (p *Player) GetCombatPower() int32 {
	return p.CalculateCombatPower()
}

// Pet 角色携带的宠物实例
type Pet struct {
	ID           int32       `json:"id"`
	Name         string      `json:"name"`
	ModelID      int32       `json:"model_id"`
	Level        int16       `json:"level"`
	AuraScore    int32       `json:"aura_score,omitempty"`
	Active       bool        `json:"active"`
	BackRow      bool        `json:"back_row,omitempty"`
	Following    bool        `json:"following"`
	FollowHidden bool        `json:"follow_hidden,omitempty"`
	HP           int32       `json:"hp"`
	MaxHP        int32       `json:"max_hp"`
	MP           int32       `json:"mp"`
	MaxMP        int32       `json:"max_mp"`
	TotalStats   CombatStats `json:"-"`
}

// PetBaseStats 返回默认宠物精灵龙固定基础属性
func PetBaseStats() CombatStats {
	return CombatStats{
		MaxHP:   pet.BaseMaxHP,
		MaxMP:   pet.BaseMaxMP,
		PhysAtk: pet.BasePhysAtk,
		MagAtk:  pet.BaseMagAtk,
		PhysDef: pet.BasePhysDef,
		MagDef:  pet.BaseMagDef,
		Speed:   pet.BaseSpeed,
	}
}

// PetBaseStatsForModel 按宠物模型编号返回固定基础属性
func PetBaseStatsForModel(modelID int32) CombatStats {
	if modelID == pet.MedusaModelID {
		return CombatStats{
			MaxHP:   pet.MedusaBaseMaxHP,
			MaxMP:   pet.MedusaBaseMaxMP,
			PhysAtk: pet.MedusaBasePhysAtk,
			MagAtk:  pet.MedusaBaseMagAtk,
			PhysDef: pet.MedusaBasePhysDef,
			MagDef:  pet.MedusaBaseMagDef,
			Speed:   pet.MedusaBaseSpeed,
		}
	}
	return PetBaseStats()
}

// NewPetByModel 按模型编号创建宠物实例并完成属性计算
func NewPetByModel(charID, petID, modelID int32, active bool, ms *MohunSystem) *Pet {
	name := pet.DefaultName
	if modelID == pet.MedusaModelID {
		name = pet.MedusaName
	}
	p := &Pet{
		ID:        petID,
		Name:      name,
		ModelID:   modelID,
		Level:     pet.DefaultLevel,
		AuraScore: pet.DefaultAuraScore,
		Active:    active,
		Following: active,
	}
	p.RecalculateStats(ms)
	p.HP = p.MaxHP
	p.MP = p.MaxMP
	return p
}

// NewDefaultPet 创建默认出战宠物并完成属性计算
func NewDefaultPet(charID int32, ms *MohunSystem) *Pet {
	return NewPetByModel(charID, pet.DefaultUnitID(charID), pet.DefaultModelID, true, ms)
}

// AddPetByModel 为角色新增一只指定模型的宠物并分配唯一单位编号
func (p *Player) AddPetByModel(modelID int32) *Pet {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	used := make(map[int32]bool, len(p.Pets))
	for _, entry := range p.Pets {
		if entry != nil && entry.ID > 0 {
			used[entry.ID] = true
		}
	}
	petID := pet.NextUnitID(p.CharID, used)
	active := p.ActivePetLocked() == nil
	created := NewPetByModel(p.CharID, petID, modelID, active, p.Mohun)
	p.Pets = append(p.Pets, created)
	p.recalculatePetsLocked()
	return created
}

// RecalculateStats 按固定基础属性与宠物魔魂加成重算宠物战斗属性
func (p *Pet) RecalculateStats(ms *MohunSystem) {
	if p == nil {
		return
	}
	wasFullHP := p.MaxHP > 0 && p.HP >= p.MaxHP
	oldMaxHP := p.MaxHP
	wasFullMP := p.MaxMP <= 0 || p.MP >= p.MaxMP
	oldMaxMP := p.MaxMP

	total := PetBaseStatsForModel(p.ModelID)
	total.Add(ComputePetMohunEquippedBonus(ms))
	if total.MaxHPPercent > 0 {
		total.MaxHP += int32(math.Round(float64(total.MaxHP) * float64(total.MaxHPPercent) / 10000.0))
	}
	if total.MaxMPPercent > 0 {
		total.MaxMP += int32(math.Round(float64(total.MaxMP) * float64(total.MaxMPPercent) / 10000.0))
	}

	p.AuraScore = pet.NormalizeAuraScore(p.AuraScore)
	p.TotalStats = total
	p.MaxHP = total.MaxHP
	p.MaxMP = total.MaxMP
	p.HP, p.MP = pet.ResolveHPMP(oldMaxHP, p.HP, oldMaxMP, p.MP, p.MaxHP, p.MaxMP, wasFullHP, wasFullMP)
}

// ToInfo 转换宠物基础信息用于协议下发
func (p *Pet) ToInfo(ownerCharID int32) pet.Info {
	if p == nil {
		return pet.Info{OwnerID: ownerCharID}
	}
	auraScore := pet.NormalizeAuraScore(p.AuraScore)
	return pet.Info{
		ID:        p.ID,
		OwnerID:   ownerCharID,
		Name:      p.Name,
		ModelID:   p.ModelID,
		Level:     p.Level,
		StarLevel: pet.StarLevelFromScore(auraScore),
		AuraScore: auraScore,
		Active:    p.Active,
		BackRow:   p.BackRow,
		Following: p.Following,
		HP:        p.HP,
		MaxHP:     p.MaxHP,
		MP:        p.MP,
		MaxMP:     p.MaxMP,
	}
}

// ToAttrSummary 转换宠物属性面板摘要用于协议下发
func (p *Pet) ToAttrSummary(ownerCharID int32) pet.AttrSummary {
	st := p.TotalStats
	return pet.AttrSummary{
		Info:         p.ToInfo(ownerCharID),
		PhysAtk:      st.PhysAtk,
		MagAtk:       st.MagAtk,
		PhysDef:      st.PhysDef,
		MagDef:       st.MagDef,
		Speed:        st.Speed,
		Hit:          st.Hit,
		Dodge:        st.Dodge,
		PhysCrit:     st.PhysCrit,
		MagCrit:      st.MagCrit,
		CritDamage:   st.CritDamage,
		DamageBonus:  st.DamageBonus,
		DamageReduce: st.DamageReduce,
	}
}

// EnsureDefaultPet 确保角色至少拥有一只默认宠物，并补全编号与最新魔魂属性
func (p *Player) EnsureDefaultPet() *Pet {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if len(p.Pets) == 0 {
		created := NewDefaultPet(p.CharID, p.Mohun)
		p.Pets = []*Pet{created}
		return created
	}
	p.recalculatePetsLocked()
	return p.ActivePetLocked()
}

// ActivePet 返回角色当前处于出战状态的宠物
func (p *Player) ActivePet() *Pet {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.ActivePetLocked()
}

// ActivePetLocked 在已持锁上下文中获取当前出战宠物
func (p *Player) ActivePetLocked() *Pet {
	for _, entry := range p.Pets {
		if entry != nil && entry.Active {
			return entry
		}
	}
	return nil
}

// RecalculatePetStats 重算角色名下所有宠物的魔魂加成与属性上限
func (p *Player) RecalculatePetStats() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.recalculatePetsLocked()
}

func (p *Player) recalculatePetsLocked() {
	for idx, entry := range p.Pets {
		if entry == nil {
			continue
		}
		entry.ID, entry.Name, entry.ModelID, entry.Level = pet.NormalizeMeta(entry.ID, p.CharID, idx, entry.Name, entry.ModelID, entry.Level)
		entry.AuraScore = pet.NormalizeAuraScore(entry.AuraScore)
		if entry.Active && !entry.FollowHidden {
			entry.Following = true
		} else if !entry.Active {
			entry.Following = false
		}
		entry.RecalculateStats(p.Mohun)
	}
}

// SetActivePet 切换指定宠物的出战或休息状态（默认前方出战）
func (p *Player) SetActivePet(petID int32, active bool) (*Pet, bool) {
	return p.SetActivePetWithPosition(petID, active, false)
}

// SetActivePetWithPosition 切换指定宠物的出战/休息状态并记录前后排站位
func (p *Player) SetActivePetWithPosition(petID int32, active bool, backRow bool) (*Pet, bool) {
	if p == nil {
		return nil, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	var target *Pet
	for _, entry := range p.Pets {
		if entry == nil {
			continue
		}
		if entry.ID == petID || (petID == 0 && target == nil) {
			target = entry
		}
	}
	if target == nil {
		return nil, false
	}
	if active {
		for _, entry := range p.Pets {
			if entry != nil {
				entry.Active = (entry == target)
				entry.Following = (entry == target && !entry.FollowHidden)
			}
		}
		target.BackRow = backRow
		if target.HP <= 0 {
			target.HP = target.MaxHP
		}
		if target.MP <= 0 {
			target.MP = target.MaxMP
		}
	} else {
		target.Active = false
		target.Following = false
	}
	p.recalculatePetsLocked()
	return target, true
}

// RestoreActivePetAfterBattle 战后恢复或校正出战宠物气血并保证非零存活
func (p *Player) RestoreActivePetAfterBattle(battleHP int32, fullRestore bool) {
	p.RestoreActivePetVitalsAfterBattle(battleHP, -1, fullRestore)
}

// RestoreActivePetVitalsAfterBattle 战后恢复或同步出战宠物气血与真气
func (p *Player) RestoreActivePetVitalsAfterBattle(battleHP, battleMP int32, fullRestore bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	entry := p.ActivePetLocked()
	if entry == nil {
		return
	}
	entry.RecalculateStats(p.Mohun)
	if fullRestore {
		entry.HP = entry.MaxHP
		entry.MP = entry.MaxMP
		return
	}
	entry.HP = pet.ClampPostBattleHP(battleHP, entry.MaxHP)
	if battleMP >= 0 {
		if battleMP > entry.MaxMP {
			entry.MP = entry.MaxMP
		} else {
			entry.MP = battleMP
		}
	}
}

type AppearanceDefinition struct {
	Race      int8  // 1人族, 2妖族, 3海族, 4羽族
	Gender    int8  // 0女, 1男
	ModelCode int   // 创角模型代号 (1..8)
	SpriteID  int32 // 骨骼资源 ID
	AvatarID  int32 // 头像 ID
}

// ResolvePlayerAvatarID 计算主界面左上角头像编号
func ResolvePlayerAvatarID(spriteID int32, raceCode, gender int8) int16 {
	for _, app := range Appearances {
		if app.SpriteID == spriteID {
			return int16(app.AvatarID)
		}
	}
	if spriteID >= 100000 && spriteID < 300000 {
		tail := spriteID % 100
		if (spriteID < 200000 && tail >= 11 && tail <= 14) || (spriteID >= 200000 && tail >= 21 && tail <= 24) {
			return int16(tail)
		}
	}

	var raceDigit int16
	switch raceCode {
	case RaceHuman:
		raceDigit = 1
	case RaceFeather:
		raceDigit = 2
	case RaceSea:
		raceDigit = 3
	case RaceDemon:
		raceDigit = 4
	default:
		raceDigit = 1
	}

	if gender == 0 {
		return 20 + raceDigit
	}
	return 10 + raceDigit
}

// Appearances 创角模型与资源映射表
var Appearances = [...]AppearanceDefinition{
	{Race: 1, Gender: 1, ModelCode: 1, SpriteID: 100411, AvatarID: 11}, // 人族男性
	{Race: 2, Gender: 1, ModelCode: 2, SpriteID: 100414, AvatarID: 14}, // 妖族男性
	{Race: 3, Gender: 1, ModelCode: 3, SpriteID: 100413, AvatarID: 13}, // 海族男性
	{Race: 4, Gender: 1, ModelCode: 4, SpriteID: 100412, AvatarID: 12}, // 羽族男性
	{Race: 1, Gender: 0, ModelCode: 5, SpriteID: 200421, AvatarID: 21}, // 人族女性
	{Race: 2, Gender: 0, ModelCode: 6, SpriteID: 200424, AvatarID: 24}, // 妖族女性
	{Race: 3, Gender: 0, ModelCode: 7, SpriteID: 200423, AvatarID: 23}, // 海族女性
	{Race: 4, Gender: 0, ModelCode: 8, SpriteID: 200422, AvatarID: 22}, // 羽族女性
}

// ResolveAppearanceForRace 按目标种族与性别返回标准角色外观定义
func ResolveAppearanceForRace(raceCode, gender int8) (AppearanceDefinition, bool) {
	normGender := int8(1)
	if gender == 0 {
		normGender = 0
	}
	for _, item := range Appearances {
		if item.Race == raceCode && item.Gender == normGender {
			return item, true
		}
	}
	return AppearanceDefinition{}, false
}

// ResolveAvatarID 根据模型资源 ID 与性别推导头像编号
func ResolveAvatarID(spriteID int32, gender int8) int32 {
	if spriteID >= 100000 && spriteID < 300000 {
		tail := spriteID % 100
		if (spriteID < 200000 && tail >= 11 && tail <= 14) || (spriteID >= 200000 && tail >= 21 && tail <= 24) {
			return tail
		}
	}
	switch spriteID {
	case 100411:
		return 11
	case 100414:
		return 14
	case 100413:
		return 13
	case 100412:
		return 12
	case 200421:
		return 21
	case 200424:
		return 24
	case 200423:
		return 23
	case 200422:
		return 22
	default:
		if gender == 0 {
			return 21
		}
		return 11
	}
}

// StarterWeaponWorldImage 返回各门派 0-39 级初始武器贴图 ID
func StarterWeaponWorldImage(sectCode int) int32 {
	_, img := ResolveWeaponAppearance(int8(sectCode), 1)
	return img
}

// ResolveWeaponAppearance 按门派和武器需求等级返回武器大类与贴图 ID（0/40/60/80 级对应 +0/+10000/+20000/+30000）
func ResolveWeaponAppearance(sectCode int8, requiredLevel int16) (weaponClass int8, imageID int32) {
	if sectCode < SectWushuang || sectCode > SectTianxuan {
		sectCode = SectShushan
	}
	var tier int32
	switch {
	case requiredLevel >= 80:
		tier = 3
	case requiredLevel >= 60:
		tier = 2
	case requiredLevel >= 40:
		tier = 1
	default:
		tier = 0
	}
	return sectCode, 100000000 + int32(sectCode)*1000000 + tier*10000
}

// ResolveWeaponEffectAppearance 返回武器光效贴图 ID（slot 16），仅仙品及以上返回 126000000..133000000
func ResolveWeaponEffectAppearance(sectCode int8, quality int8) int32 {
	if quality < config.QualityImmortal {
		return 0
	}
	if sectCode < SectWushuang || sectCode > SectTianxuan {
		sectCode = SectShushan
	}
	return 125000000 + int32(sectCode)*1000000
}

// DefaultSpriteWeaponClass 根据模型 ID 推导默认武器类别
func DefaultSpriteWeaponClass(spriteID int32) int8 {
	cls := int8((spriteID % 100000) / 100)
	if cls < SectWushuang || cls > SectTianxuan {
		return SectShushan
	}
	return cls
}

func weaponClassFromTemplateTail(templateID int32) int8 {
	tail := templateID % 100
	if tail < 0 || tail > 79 {
		return 0
	}
	return int8(tail/10) + 1
}

// ResolveWeaponVisualByItem 根据武器物品解析武器类别、外观与光效
func ResolveWeaponVisualByItem(item *Item, fallbackSect int8) (weaponClass int8, imageID int32, effectID int32) {
	if item == nil {
		return 0, 0, 0
	}
	reqLevel := item.RequiredLevel
	sectCode := item.RequiredSect
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil {
		if tpl.RequiredLevel > 0 {
			reqLevel = tpl.RequiredLevel
		}
		if parsed := config.ParseSectCode(tpl.RequiredSect); parsed > 0 {
			sectCode = parsed
		}
	}
	if sectCode < SectWushuang || sectCode > SectTianxuan {
		if inferred := weaponClassFromTemplateTail(item.TemplateID); inferred > 0 {
			sectCode = inferred
		} else if fallbackSect >= SectWushuang && fallbackSect <= SectTianxuan {
			sectCode = fallbackSect
		} else {
			sectCode = SectShushan
		}
	}
	weaponClass, imageID = ResolveWeaponAppearance(sectCode, reqLevel)
	effectID = ResolveWeaponEffectAppearance(weaponClass, item.Quality)
	return weaponClass, imageID, effectID
}

// ResolvePlayerWeaponAppearance 解析玩家主手武器外观
func ResolvePlayerWeaponAppearance(p *Player) (weaponClass int8, imageID int32, effectID int32) {
	if p == nil || p.Equipment == nil {
		return 0, 0, 0
	}
	p.Equipment.mu.RLock()
	weapon := p.Equipment.Slots[int16(EquipSlotWeapon)]
	if weapon != nil {
		weaponClass, imageID, effectID = ResolveWeaponVisualByItem(weapon, p.SectCode)
	}
	p.Equipment.mu.RUnlock()
	return weaponClass, imageID, effectID
}

// PlayerArmorAppearance 身体部位防具贴图 ID（常规五部位及套装覆盖时的头、肩、鞋）
type PlayerArmorAppearance struct {
	HelmetID          int32
	ShoulderID        int32
	ArmorID           int32
	BeltID            int32
	PantsID           int32
	CloakID           int32
	GlovesID          int32
	ShoesID           int32
	IncludeFullLayers bool // 穿戴套装或卸下套装需重置头盔、护肩与鞋子时为 true
}

// DefaultHeadSpriteID 返回角色种族与性别对应的默认头部发型贴图 ID
func DefaultHeadSpriteID(spriteID int32, gender int8) int32 {
	avatar := ResolveAvatarID(spriteID, gender)
	if isFemaleAppearance(spriteID, gender) {
		return 110000000 + avatar*10000 + 3030
	}
	return 109000000 + avatar*10000 + 3030
}

// DefaultShoesSpriteID 返回角色性别对应的默认鞋子贴图 ID
func DefaultShoesSpriteID(spriteID int32, gender int8) int32 {
	if isFemaleAppearance(spriteID, gender) {
		return 116000000
	}
	return 115000000
}

type armorTierEntry struct {
	minLevel int16
	spriteID int32
}

type armorSlotVisualSpec struct {
	unequippedMale   int32
	unequippedFemale int32
	maleTiers        []armorTierEntry
	femaleTiers      []armorTierEntry
}

var armorVisualSpecs = map[EquipSlot]armorSlotVisualSpec{
	EquipSlotArmor: {
		unequippedMale:   111000000,
		unequippedFemale: 112000000,
		maleTiers: []armorTierEntry{
			{0, 111000000},
			{40, 111010000},
			{60, 111020000},
			{80, 111030000},
			{100, 111040000},
			{110, 111050000},
		},
		femaleTiers: []armorTierEntry{
			{0, 112000000},
			{40, 112010000},
			{60, 112020000},
			{80, 112030000},
			{100, 112040000},
		},
	},
	EquipSlotBelt: {
		unequippedMale:   121000000,
		unequippedFemale: 121000000,
		maleTiers: []armorTierEntry{
			{0, 121020000},
			{40, 121030000},
			{60, 121040000},
			{80, 121050000},
			{100, 121060000},
		},
	},
	EquipSlotPants: {
		unequippedMale:   113000000,
		unequippedFemale: 114000000,
		maleTiers: []armorTierEntry{
			{0, 113000000},
			{40, 113010000},
			{60, 113020000},
			{80, 113030000},
			{100, 113050000},
			{110, 113060000},
		},
		femaleTiers: []armorTierEntry{
			{0, 114000000},
			{40, 114010000},
			{60, 114020000},
			{80, 114030000},
			{100, 114040000},
			{110, 114050000},
			{115, 114060000},
			{120, 114070000},
		},
	},
	EquipSlotCloak: {
		unequippedMale:   0,
		unequippedFemale: 0,
		maleTiers: []armorTierEntry{
			{0, 122000000},
			{40, 122010000},
			{60, 122020000},
			{80, 122030000},
		},
	},
	EquipSlotGloves: {
		unequippedMale:   120000000,
		unequippedFemale: 120010000,
		maleTiers: []armorTierEntry{
			{0, 120020000},
			{40, 120030000},
			{60, 120040000},
			{80, 120050000},
			{100, 120060000},
		},
	},
}

func isFemaleAppearance(spriteID int32, gender int8) bool {
	if spriteID >= 200000 && spriteID < 300000 {
		return true
	}
	if spriteID >= 100000 && spriteID < 200000 {
		return false
	}
	return gender == 0
}

// IsVisualEquipSlot 判断装备槽位是否影响地图外显
func IsVisualEquipSlot(slot EquipSlot) bool {
	if slot == EquipSlotWeapon || slot == EquipSlotWing || slot == EquipSlotCostume {
		return true
	}
	_, ok := armorVisualSpecs[slot]
	return ok
}

func pickArmorTierSprite(tiers []armorTierEntry, requiredLevel int16) int32 {
	if len(tiers) == 0 {
		return 0
	}
	chosen := tiers[0].spriteID
	for _, entry := range tiers {
		if requiredLevel >= entry.minLevel {
			chosen = entry.spriteID
		}
	}
	return chosen
}

// ResolveArmorAppearance 返回骨骼防具贴图 ID（衣服 111/112、护腿 113/114、手套 120、腰带 121、披风 122）
func ResolveArmorAppearance(slot EquipSlot, spriteID int32, gender int8, equipped bool, requiredLevel int16) int32 {
	spec, ok := armorVisualSpecs[slot]
	if !ok {
		return 0
	}
	female := isFemaleAppearance(spriteID, gender)
	if !equipped {
		if female {
			return spec.unequippedFemale
		}
		return spec.unequippedMale
	}
	tiers := spec.maleTiers
	if female && len(spec.femaleTiers) > 0 {
		tiers = spec.femaleTiers
	}
	return pickArmorTierSprite(tiers, requiredLevel)
}

func resolveEquipmentRequiredLevel(item *Item) int16 {
	if item == nil {
		return 0
	}
	reqLevel := item.RequiredLevel
	if tpl, ok := config.GetEquipmentTemplate(item.TemplateID); ok && tpl != nil && tpl.RequiredLevel > 0 {
		reqLevel = tpl.RequiredLevel
	}
	return reqLevel
}

// ResolvePlayerArmorAppearance 解析玩家防具外观；若穿戴套装时装则覆盖全部八个部位
func ResolvePlayerArmorAppearance(p *Player) PlayerArmorAppearance {
	if p == nil || p.Equipment == nil {
		return PlayerArmorAppearance{}
	}
	defaultHead := DefaultHeadSpriteID(p.SpriteID, p.Gender)
	defaultShoes := DefaultShoesSpriteID(p.SpriteID, p.Gender)

	p.Equipment.mu.RLock()
	if costume := p.Equipment.Slots[int16(EquipSlotCostume)]; costume != nil && costume.IsCostume() {
		if tpl, ok := config.GetCostumeTemplate(costume.TemplateID); ok && tpl != nil {
			app := tpl.Male
			if isFemaleAppearance(p.SpriteID, p.Gender) {
				app = tpl.Female
			}
			helmetID := app.HelmetID
			if helmetID == 0 {
				helmetID = defaultHead
			}
			p.Equipment.mu.RUnlock()
			return PlayerArmorAppearance{
				HelmetID:          helmetID,
				ShoulderID:        app.ShoulderID,
				ArmorID:           app.ArmorID,
				BeltID:            app.BeltID,
				PantsID:           app.PantsID,
				CloakID:           app.CloakID,
				GlovesID:          app.GlovesID,
				ShoesID:           app.ShoesID,
				IncludeFullLayers: true,
			}
		}
	}

	resolveSlot := func(slot EquipSlot) int32 {
		it := p.Equipment.Slots[int16(slot)]
		if it == nil {
			return ResolveArmorAppearance(slot, p.SpriteID, p.Gender, false, 0)
		}
		return ResolveArmorAppearance(slot, p.SpriteID, p.Gender, true, resolveEquipmentRequiredLevel(it))
	}

	visual := PlayerArmorAppearance{
		HelmetID:   defaultHead,
		ShoulderID: 0,
		ArmorID:    resolveSlot(EquipSlotArmor),
		BeltID:     resolveSlot(EquipSlotBelt),
		PantsID:    resolveSlot(EquipSlotPants),
		CloakID:    resolveSlot(EquipSlotCloak),
		GlovesID:   resolveSlot(EquipSlotGloves),
		ShoesID:    defaultShoes,
	}
	p.Equipment.mu.RUnlock()
	return visual
}

// ResolveCharacterListSpriteID 去掉选角模型编号中的默认蜀山兵器位，保留性别与种族编码
func ResolveCharacterListSpriteID(spriteID int32) int32 {
	if spriteID >= 100000 && spriteID < 300000 {
		return (spriteID/100000)*100000 + spriteID%100
	}
	return spriteID
}

// CharacterListAppearance 选角界面单槽位的外观资源编号
type CharacterListAppearance struct {
	Armor          PlayerArmorAppearance
	WeaponImageID  int32
	WeaponEffectID int32
	WingMainID     int32
	WingMirrorID   int32
	WingAccentID   int32
}

// ResolvePlayerCharacterListAppearance 供跨包选角列表解析角色外观
func ResolvePlayerCharacterListAppearance(p *Player) CharacterListAppearance {
	if p == nil {
		return CharacterListAppearance{}
	}
	_, weaponImageID, weaponEffectID := ResolvePlayerWeaponAppearance(p)
	wingEquipped, wingMainID, wingMirrorID, wingAccentID := resolvePlayerWingAppearance(p)
	if !wingEquipped {
		wingMainID, wingMirrorID, wingAccentID = 0, 0, 0
	}
	return CharacterListAppearance{
		Armor:          ResolvePlayerArmorAppearance(p),
		WeaponImageID:  weaponImageID,
		WeaponEffectID: weaponEffectID,
		WingMainID:     wingMainID,
		WingMirrorID:   wingMirrorID,
		WingAccentID:   wingAccentID,
	}
}

// DefaultCharacterListAppearance 供跨包选角列表构建默认外观
func DefaultCharacterListAppearance(spriteID int32, gender int8) CharacterListAppearance {
	return CharacterListAppearance{
		Armor: PlayerArmorAppearance{
			ArmorID:  ResolveArmorAppearance(EquipSlotArmor, spriteID, gender, false, 0),
			BeltID:   ResolveArmorAppearance(EquipSlotBelt, spriteID, gender, false, 0),
			PantsID:  ResolveArmorAppearance(EquipSlotPants, spriteID, gender, false, 0),
			CloakID:  ResolveArmorAppearance(EquipSlotCloak, spriteID, gender, false, 0),
			GlovesID: ResolveArmorAppearance(EquipSlotGloves, spriteID, gender, false, 0),
		},
	}
}

// ResolveBattleSpriteID 按当前手持武器类别（未持武时按门派）切换骨骼百位，匹配八大门派普攻与施法动画
func ResolveBattleSpriteID(spriteID int32, weaponClass, sectCode int8) int32 {
	if spriteID < 100000 || spriteID >= 300000 {
		return spriteID
	}
	targetClass := weaponClass
	if targetClass < SectWushuang || targetClass > SectTianxuan {
		targetClass = sectCode
	}
	if targetClass < SectWushuang || targetClass > SectTianxuan {
		return spriteID
	}
	return (spriteID/100000)*100000 + int32(targetClass)*100 + (spriteID % 100)
}

// sectCodeToName 门派编码转中文名
func sectCodeToName(sectCode int8) string {
	return config.SectShortName(sectCode)
}
