package panel

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"tw_wind/lib/fabao"
	"tw_wind/lib/pet"
	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	powerRankCacheTTL   = 30 * time.Second
	powerRankMaxDisplay = 100

	powerRankSubViewMenu   = 0
	powerRankSubViewList   = 1
	powerRankSubViewFilter = 2

	petRankCatOther  = 0
	petRankCatSnake  = 1
	petRankCatDragon = 2

	mountRankCatOther = 0
	mountRankCatCloud = 1
	mountRankCatHorse = 2
	mountRankCatSheep = 3
	mountRankCatGourd = 4
	mountRankCatSword = 5
	mountRankCatCrane = 6
)

// PetRankSnapshot 宠物排行单条快照
type PetRankSnapshot struct {
	PetID    int32
	Name     string
	ModelID  int32
	Level    int16
	Score    int32
	Category int
}

// MountRankSnapshot 坐骑排行单条快照
type MountRankSnapshot struct {
	MountID  int32
	Name     string
	Score    int32
	Category int
}

// FabaoRankSnapshot 法宝排行单条快照
type FabaoRankSnapshot struct {
	InstanceID    int64
	TemplateID    int32
	ProtoID       int32
	KindIndex     int8
	Name          string
	DisplayTitle  string
	Quality       int8
	RequiredLevel int16
	SocketCount   int8
	AppendLevel   int16
}

// PowerRankEntry 排行榜单条角色快照
type PowerRankEntry struct {
	CharID            int32
	Name              string
	SectCode          int8
	SectName          string
	RaceCode          int8
	RaceName          string
	Level             int8
	Reincarnation     int8
	Exp               int64
	BaseTotal         int
	ExtraTotal        int
	GrandTotal        int
	Wealth            int64
	ImmortalCrystals  int32
	TitleCount        int
	Popularity        int32
	ChivalryPoints    int32
	ArenaPoints       int32
	GuildName         string
	GuildContribution int32
	Badge             int8
	Online            bool
	Pets              []PetRankSnapshot
	Mounts            []MountRankSnapshot
	Fabaos            []FabaoRankSnapshot
}

type guildRankSnapshot struct {
	Name    string
	Power   int
	Wealth  int64
	Members int
}

type rankMenuItem struct {
	label    string
	kind     int
	isFilter bool
}

type rankFilterOption struct {
	label string
	value int
}

type rankListMeta struct {
	title     string
	layout    ui.PowerRankLayoutMode
	col1      string
	col2      string
	col3      string
	col4      string
	isGuild   bool
	filterTag int
}

type rankDisplayRow struct {
	charID int32
	name   string
	cells  []string
}

var powerRankMenuByTab = [8][]rankMenuItem{
	ui.PowerRankTabIdxPower: {
		{label: "人物实力总排行榜", kind: ui.PowerRankKindPower},
		{label: "门派实力排行榜", kind: ui.PowerRankKindSectPower, isFilter: true},
		{label: "种族实力排行榜", kind: ui.PowerRankKindRacePower, isFilter: true},
		{label: "1到39级实力排行榜", kind: ui.PowerRankKindPower1To39},
		{label: "40到59级实力排行榜", kind: ui.PowerRankKindPower40To59},
		{label: "60到79级实力排行榜", kind: ui.PowerRankKindPower60To79},
		{label: "80到100级实力排行榜", kind: ui.PowerRankKindPower80To100},
		{label: "101级以上实力排行榜", kind: ui.PowerRankKindPower101Plus},
	},
	ui.PowerRankTabIdxLevel: {
		{label: "玩家等级总排行", kind: ui.PowerRankKindLevel},
		{label: "门派等级排行榜", kind: ui.PowerRankKindSectLevel, isFilter: true},
		{label: "种族等级排行榜", kind: ui.PowerRankKindRaceLevel, isFilter: true},
	},
	ui.PowerRankTabIdxAchievement: {
		{label: "称号数量排行榜", kind: ui.PowerRankKindTitleCount},
		{label: "人气排行榜", kind: ui.PowerRankKindPopularity},
		{label: "侠义值排行榜", kind: ui.PowerRankKindChivalry},
		{label: "擂台积分排行榜", kind: ui.PowerRankKindArena},
	},
	ui.PowerRankTabIdxPet: {
		{label: "宠物评分排行榜", kind: ui.PowerRankKindPetAll},
		{label: "宠物类型评分排行榜", kind: ui.PowerRankKindPetByType, isFilter: true},
		{label: "蛇女类型评分排行榜", kind: ui.PowerRankKindPetSnake},
		{label: "精灵龙类型评分排行榜", kind: ui.PowerRankKindPetDragon},
	},
	ui.PowerRankTabIdxMount: {
		{label: "坐骑评分排行榜", kind: ui.PowerRankKindMountAll},
		{label: "浮云类坐骑评分排行榜", kind: ui.PowerRankKindMountCloud},
		{label: "宝马类坐骑排行榜", kind: ui.PowerRankKindMountHorse},
		{label: "神羊类坐骑排行榜", kind: ui.PowerRankKindMountSheep},
		{label: "葫芦类坐骑排行榜", kind: ui.PowerRankKindMountGourd},
		{label: "飞剑类坐骑排行榜", kind: ui.PowerRankKindMountSword},
		{label: "仙鹤类坐骑排行榜", kind: ui.PowerRankKindMountCrane},
	},
	ui.PowerRankTabIdxGuild: {
		{label: "帮派实力排行榜", kind: ui.PowerRankKindGuildPower},
		{label: "帮派财富排行榜", kind: ui.PowerRankKindGuildWealth},
		{label: "个人帮贡排行榜", kind: ui.PowerRankKindGuildContrib},
	},
	ui.PowerRankTabIdxWealth: {
		{label: "玩家财富排行", kind: ui.PowerRankKindWealth},
		{label: "玩家仙晶排行", kind: ui.PowerRankKindCrystal},
	},
	ui.PowerRankTabIdxFabao: {
		{label: "人物法宝排行", kind: ui.PowerRankKindFabaoAll},
		{label: "昊天塔排行榜", kind: ui.PowerRankKindFabaoHaoTianTa},
		{label: "东皇钟排行榜", kind: ui.PowerRankKindFabaoDongHuang},
		{label: "昆仑镜排行榜", kind: ui.PowerRankKindFabaoKunLunJing},
		{label: "崆峒印排行榜", kind: ui.PowerRankKindFabaoKongTongYin},
		{label: "炼妖壶排行榜", kind: ui.PowerRankKindFabaoLianYaoHu},
	},
}

var powerRankSectFilters = []rankFilterOption{
	{label: "无双门派排行榜", value: int(player.SectWushuang)},
	{label: "影舞门派排行榜", value: int(player.SectYingwu)},
	{label: "碧云门派排行榜", value: int(player.SectBiyun)},
	{label: "蜀山门派排行榜", value: int(player.SectShushan)},
	{label: "昆仑门派排行榜", value: int(player.SectKunlun)},
	{label: "蓬莱门派排行榜", value: int(player.SectPenglai)},
	{label: "星魂门派排行榜", value: int(player.SectXinghun)},
	{label: "天玄门派排行榜", value: int(player.SectTianxuan)},
}

var powerRankRaceFilters = []rankFilterOption{
	{label: "人族排行榜", value: int(player.RaceHuman)},
	{label: "妖族排行榜", value: int(player.RaceDemon)},
	{label: "海族排行榜", value: int(player.RaceSea)},
	{label: "羽族排行榜", value: int(player.RaceFeather)},
}

var powerRankPetTypeFilters = []rankFilterOption{
	{label: "蛇女类宠物排行榜", value: petRankCatSnake},
	{label: "精灵龙类宠物排行榜", value: petRankCatDragon},
}

type powerRankCache struct {
	mu        sync.Mutex
	entries   []PowerRankEntry
	updatedAt time.Time
}

func (c *powerRankCache) invalidate() {
	c.mu.Lock()
	c.entries = nil
	c.updatedAt = time.Time{}
	c.mu.Unlock()
}

type powerRankPanelState struct {
	pageOpen      bool
	subView       int
	activeTab     int
	kind          int
	filter        int
	fromFilter    bool
	page          int
	tableCols     int
	lastMenuFocus int32
	pageCharIDs   []int32
	pageCharNames []string
}

func (st *powerRankPanelState) close() {
	st.pageOpen = false
	st.pageCharIDs = nil
	st.pageCharNames = nil
}

func (st *powerRankPanelState) reset() {
	*st = powerRankPanelState{}
}

func sanitizeRankLabel(raw string) string {
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case '_', '@', '*', '#', '$', '%', '^', '&':
			return -1
		default:
			return r
		}
	}, raw)
	return strings.TrimSpace(cleaned)
}

func truncateRankRunes(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes])
}

func powerRankTabForKind(kind int) int {
	switch kind {
	case ui.PowerRankKindLevel, ui.PowerRankKindSectLevel, ui.PowerRankKindRaceLevel:
		return ui.PowerRankTabIdxLevel
	case ui.PowerRankKindTitleCount, ui.PowerRankKindPopularity, ui.PowerRankKindChivalry, ui.PowerRankKindArena:
		return ui.PowerRankTabIdxAchievement
	case ui.PowerRankKindPetAll, ui.PowerRankKindPetByType, ui.PowerRankKindPetSnake, ui.PowerRankKindPetDragon:
		return ui.PowerRankTabIdxPet
	case ui.PowerRankKindMountAll, ui.PowerRankKindMountCloud, ui.PowerRankKindMountHorse,
		ui.PowerRankKindMountSheep, ui.PowerRankKindMountGourd, ui.PowerRankKindMountSword, ui.PowerRankKindMountCrane:
		return ui.PowerRankTabIdxMount
	case ui.PowerRankKindGuildPower, ui.PowerRankKindGuildWealth, ui.PowerRankKindGuildContrib:
		return ui.PowerRankTabIdxGuild
	case ui.PowerRankKindWealth, ui.PowerRankKindCrystal:
		return ui.PowerRankTabIdxWealth
	case ui.PowerRankKindFabaoAll, ui.PowerRankKindFabaoHaoTianTa, ui.PowerRankKindFabaoDongHuang,
		ui.PowerRankKindFabaoKunLunJing, ui.PowerRankKindFabaoKongTongYin, ui.PowerRankKindFabaoLianYaoHu:
		return ui.PowerRankTabIdxFabao
	default:
		return ui.PowerRankTabIdxPower
	}
}

func isPowerRankFilterKind(kind int) bool {
	switch kind {
	case ui.PowerRankKindSectPower, ui.PowerRankKindRacePower,
		ui.PowerRankKindSectLevel, ui.PowerRankKindRaceLevel,
		ui.PowerRankKindPetByType:
		return true
	default:
		return false
	}
}

func filterOptionsForKind(kind int) (title string, options []rankFilterOption) {
	switch kind {
	case ui.PowerRankKindSectPower:
		return "门派实力排行榜", powerRankSectFilters
	case ui.PowerRankKindRacePower:
		return "种族实力排行榜", powerRankRaceFilters
	case ui.PowerRankKindSectLevel:
		return "门派等级排行榜", powerRankSectFilters
	case ui.PowerRankKindRaceLevel:
		return "种族等级排行榜", powerRankRaceFilters
	case ui.PowerRankKindPetByType:
		return "宠物类型评分排行榜", powerRankPetTypeFilters
	default:
		return "排行榜", nil
	}
}

func sectShortTitle(sectCode int) string {
	name := player.SectName(int8(sectCode))
	if name == "" || name == "未知门派" {
		return "门派"
	}
	return name
}

func raceShortTitle(raceCode int) string {
	name := player.RaceName(int8(raceCode))
	if name == "" || name == "未知种族" {
		return "种族"
	}
	return name
}

func classifyPetCategory(modelID int32, name string) int {
	if modelID == pet.MedusaModelID || strings.Contains(name, "美杜莎") || strings.Contains(name, "蛇女") {
		return petRankCatSnake
	}
	if modelID == pet.DefaultModelID || modelID == pet.LegacyDefaultModelID || strings.Contains(name, "精灵龙") {
		return petRankCatDragon
	}
	return petRankCatOther
}

func classifyMountCategory(name string) int {
	switch {
	case strings.Contains(name, "浮云"), strings.Contains(name, "祥云"), strings.Contains(name, "云"):
		return mountRankCatCloud
	case strings.Contains(name, "宝马"), strings.Contains(name, "乌驹"), strings.Contains(name, "马"):
		return mountRankCatHorse
	case strings.Contains(name, "神羊"), strings.Contains(name, "羊"):
		return mountRankCatSheep
	case strings.Contains(name, "葫芦"):
		return mountRankCatGourd
	case strings.Contains(name, "飞剑"), strings.Contains(name, "剑"):
		return mountRankCatSword
	case strings.Contains(name, "仙鹤"), strings.Contains(name, "鹤"):
		return mountRankCatCrane
	default:
		return mountRankCatOther
	}
}

func computeMountScore(m *player.Mount) int32 {
	if m == nil {
		return 0
	}
	b := m.StatBonus
	score := b.MaxHP/10 + b.MaxMP/20 + b.PhysAtk*3 + b.MagAtk*3 + b.PhysDef*3 + b.MagDef*3 + int32(b.Speed)*20
	if score < 1000 {
		score = 1000
	}
	return score
}

func snapshotFabaoItem(item *player.Item) (FabaoRankSnapshot, bool) {
	if item == nil || item.IsCostume() || !item.IsFabao() {
		return FabaoRankSnapshot{}, false
	}
	tpl, ok := fabao.GetTemplate(item.TemplateID)
	var kindIdx int8
	name := item.Name
	if ok && tpl != nil {
		kindIdx = tpl.KindIndex
		if name == "" {
			name = tpl.Name
		}
	}
	if name == "" {
		name = "法宝"
	}
	reqLvl := item.RequiredLevel
	if reqLvl <= 0 && tpl != nil {
		reqLvl = tpl.RequiredLevel
	}
	appendLv := item.FabaoAppendLevel
	if appendLv <= 0 {
		appendLv = int16(item.AppendLevel)
	}
	if appendLv < 0 {
		appendLv = 0
	}
	q := item.Quality
	if q <= 0 && tpl != nil {
		q = tpl.Quality
	}
	return FabaoRankSnapshot{
		InstanceID:    item.InstanceID,
		TemplateID:    item.TemplateID,
		ProtoID:       item.FabaoProtoID(),
		KindIndex:     kindIdx,
		Name:          name,
		DisplayTitle:  fabao.FormatFabaoDisplayTitle(name, reqLvl, 0),
		Quality:       q,
		RequiredLevel: reqLvl,
		SocketCount:   item.SocketCount,
		AppendLevel:   appendLv,
	}, true
}

func buildPowerRankEntryFromPlayer(p *player.Player, online bool) (PowerRankEntry, bool) {
	if p == nil {
		return PowerRankEntry{}, false
	}
	if online {
		p.RLock()
		defer p.RUnlock()
	}
	if p.CharID <= 0 || strings.TrimSpace(p.Name) == "" {
		return PowerRankEntry{}, false
	}
	pb := player.ComputePlayerPowerBreakdown(p)
	silver := p.Wealth.SilverCoins
	if silver < 0 {
		silver = 0
	}
	storageSilver := p.Wealth.StorageSilver
	if storageSilver < 0 {
		storageSilver = 0
	}
	crystals := p.Wealth.ImmortalCrystals
	if crystals < 0 {
		crystals = 0
	}

	pets := make([]PetRankSnapshot, 0, len(p.Pets))
	for _, pt := range p.Pets {
		if pt == nil {
			continue
		}
		pName := strings.TrimSpace(pt.Name)
		if pName == "" {
			pName = pet.DefaultName
		}
		pets = append(pets, PetRankSnapshot{
			PetID:    pt.ID,
			Name:     pName,
			ModelID:  pt.ModelID,
			Level:    pt.Level,
			Score:    pet.NormalizeAuraScore(pt.AuraScore),
			Category: classifyPetCategory(pt.ModelID, pName),
		})
	}

	mounts := make([]MountRankSnapshot, 0, len(p.Mounts)+1)
	seenMountPtr := make(map[*player.Mount]bool, len(p.Mounts)+1)
	seenMountID := make(map[int32]bool, len(p.Mounts)+1)
	addMount := func(m *player.Mount) {
		if m == nil || seenMountPtr[m] {
			return
		}
		if m.MountID > 0 && seenMountID[m.MountID] {
			return
		}
		seenMountPtr[m] = true
		if m.MountID > 0 {
			seenMountID[m.MountID] = true
		}
		mName := strings.TrimSpace(m.Name)
		if mName == "" {
			mName = "坐骑"
		}
		mounts = append(mounts, MountRankSnapshot{
			MountID:  m.MountID,
			Name:     mName,
			Score:    computeMountScore(m),
			Category: classifyMountCategory(mName),
		})
	}
	addMount(p.CurrentMount)
	for _, m := range p.Mounts {
		addMount(m)
	}

	fabaos := make([]FabaoRankSnapshot, 0, player.FabaoEquipSlotCount+1)
	seenFabaoID := make(map[int64]bool, player.FabaoEquipSlotCount+1)
	addFabao := func(it *player.Item) {
		snap, ok := snapshotFabaoItem(it)
		if !ok {
			return
		}
		if snap.InstanceID > 0 {
			if seenFabaoID[snap.InstanceID] {
				return
			}
			seenFabaoID[snap.InstanceID] = true
		}
		fabaos = append(fabaos, snap)
	}
	if p.Fabao != nil {
		for _, it := range p.Fabao.Slots {
			addFabao(it)
		}
	}
	if p.Equipment != nil {
		p.Equipment.RLock()
		addFabao(p.Equipment.Slots[int16(player.EquipSlotTalisman)])
		p.Equipment.RUnlock()
	}

	return PowerRankEntry{
		CharID:            p.CharID,
		Name:              p.Name,
		SectCode:          p.SectCode,
		SectName:          p.SectName(),
		RaceCode:          p.RaceCode,
		RaceName:          p.RaceName(),
		Level:             p.Level,
		Reincarnation:     p.Reincarnation,
		Exp:               p.Exp,
		BaseTotal:         pb.BaseTotal,
		ExtraTotal:        pb.ExtraTotal,
		GrandTotal:        pb.GrandTotal,
		Wealth:            silver + storageSilver,
		ImmortalCrystals:  crystals,
		TitleCount:        len(p.UnlockedTitles),
		Popularity:        p.Wealth.Popularity,
		ChivalryPoints:    p.Wealth.ChivalryPoints,
		ArenaPoints:       p.Wealth.ArenaPoints,
		GuildName:         sanitizeRankLabel(p.Social.GuildName),
		GuildContribution: p.Wealth.GuildContribution,
		Badge:             player.StrengthBadgeFromBreakdown(pb),
		Online:            online,
		Pets:              pets,
		Mounts:            mounts,
		Fabaos:            fabaos,
	}, true
}

func (e *Env[S]) collectPowerRankEntries(forceRefresh bool) []PowerRankEntry {
	now := time.Now()
	if !forceRefresh {
		e.rankCache.mu.Lock()
		if e.rankCache.entries != nil && now.Sub(e.rankCache.updatedAt) < powerRankCacheTTL {
			cached := make([]PowerRankEntry, len(e.rankCache.entries))
			copy(cached, e.rankCache.entries)
			e.rankCache.mu.Unlock()
			return cached
		}
		e.rankCache.mu.Unlock()
	}

	byCharID := make(map[int32]PowerRankEntry)
	if st := e.store(); st != nil {
		if records, err := st.ListAllActiveCharacters(); err == nil {
			for _, rec := range records {
				if rec == nil || rec.Status != 0 {
					continue
				}
				loaded, loadErr := player.NewPlayerFromRecord(rec)
				if loadErr != nil || loaded == nil {
					continue
				}
				if entry, ok := buildPowerRankEntryFromPlayer(loaded, false); ok {
					byCharID[entry.CharID] = entry
				}
			}
		}
	}

	if e.ListOnlinePlayers != nil {
		for _, op := range e.ListOnlinePlayers() {
			if op == nil {
				continue
			}
			if entry, ok := buildPowerRankEntryFromPlayer(op, true); ok {
				byCharID[entry.CharID] = entry
			}
		}
	}

	entries := make([]PowerRankEntry, 0, len(byCharID))
	for _, entry := range byCharID {
		entries = append(entries, entry)
	}

	e.rankCache.mu.Lock()
	e.rankCache.entries = make([]PowerRankEntry, len(entries))
	copy(e.rankCache.entries, entries)
	e.rankCache.updatedAt = now
	e.rankCache.mu.Unlock()

	return entries
}

func sortPowerRankEntries(entries []PowerRankEntry, kind int) []PowerRankEntry {
	sorted := make([]PowerRankEntry, len(entries))
	copy(sorted, entries)
	sort.Slice(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if kind == ui.PowerRankKindWealth {
			if a.Wealth != b.Wealth {
				return a.Wealth > b.Wealth
			}
		} else {
			if a.GrandTotal != b.GrandTotal {
				return a.GrandTotal > b.GrandTotal
			}
		}
		if a.Level != b.Level {
			return a.Level > b.Level
		}
		if a.Reincarnation != b.Reincarnation {
			return a.Reincarnation > b.Reincarnation
		}
		return a.CharID < b.CharID
	})
	return sorted
}

func comparePlayerTieBreak(a, b PowerRankEntry) bool {
	if a.Level != b.Level {
		return a.Level > b.Level
	}
	if a.Reincarnation != b.Reincarnation {
		return a.Reincarnation > b.Reincarnation
	}
	if a.GrandTotal != b.GrandTotal {
		return a.GrandTotal > b.GrandTotal
	}
	return a.CharID < b.CharID
}

func rankListMetaFor(kind, filter int) rankListMeta {
	switch kind {
	case ui.PowerRankKindPower:
		return rankListMeta{title: "玩家实力总排行", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "实力", col3: "门派", col4: "等级"}
	case ui.PowerRankKindSectPower:
		return rankListMeta{title: sectShortTitle(filter) + "实力排行", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "实力", col3: "门派", col4: "等级"}
	case ui.PowerRankKindRacePower:
		return rankListMeta{title: raceShortTitle(filter) + "实力排行", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "实力", col3: "种族", col4: "等级"}
	case ui.PowerRankKindPower1To39:
		return rankListMeta{title: "1-39级实力排行榜", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "实力", col3: "门派", col4: "等级"}
	case ui.PowerRankKindPower40To59:
		return rankListMeta{title: "40-59级实力排行榜", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "实力", col3: "门派", col4: "等级"}
	case ui.PowerRankKindPower60To79:
		return rankListMeta{title: "60-79级实力排行榜", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "实力", col3: "门派", col4: "等级"}
	case ui.PowerRankKindPower80To100:
		return rankListMeta{title: "80-100级实力排行榜", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "实力", col3: "门派", col4: "等级"}
	case ui.PowerRankKindPower101Plus:
		return rankListMeta{title: "101级以上实力排行", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "实力", col3: "门派", col4: "等级"}

	case ui.PowerRankKindLevel:
		return rankListMeta{title: "玩家等级总排行", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "等级", col3: "门派", col4: "实力"}
	case ui.PowerRankKindSectLevel:
		return rankListMeta{title: sectShortTitle(filter) + "等级排行", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "等级", col3: "门派", col4: "实力"}
	case ui.PowerRankKindRaceLevel:
		return rankListMeta{title: raceShortTitle(filter) + "等级排行", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "等级", col3: "种族", col4: "实力"}

	case ui.PowerRankKindTitleCount:
		return rankListMeta{title: "称号数量排行榜", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "称号", col3: "门派", col4: "等级"}
	case ui.PowerRankKindPopularity:
		return rankListMeta{title: "人气排行榜", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "人气", col3: "门派", col4: "等级"}
	case ui.PowerRankKindChivalry:
		return rankListMeta{title: "侠义值排行榜", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "侠义", col3: "门派", col4: "等级"}
	case ui.PowerRankKindArena:
		return rankListMeta{title: "擂台积分排行榜", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "积分", col3: "门派", col4: "等级"}

	case ui.PowerRankKindPetAll:
		return rankListMeta{title: "宠物评分排行榜", layout: ui.PowerRankLayoutPetMount4, col1: "宠物名", col2: "玩家名", col3: "评分"}
	case ui.PowerRankKindPetByType:
		if filter == petRankCatSnake {
			return rankListMeta{title: "蛇女类宠物排行", layout: ui.PowerRankLayoutPetMount4, col1: "宠物名", col2: "玩家名", col3: "评分", filterTag: petRankCatSnake}
		}
		return rankListMeta{title: "精灵龙类宠物排行", layout: ui.PowerRankLayoutPetMount4, col1: "宠物名", col2: "玩家名", col3: "评分", filterTag: petRankCatDragon}
	case ui.PowerRankKindPetSnake:
		return rankListMeta{title: "蛇女类宠物排行", layout: ui.PowerRankLayoutPetMount4, col1: "宠物名", col2: "玩家名", col3: "评分", filterTag: petRankCatSnake}
	case ui.PowerRankKindPetDragon:
		return rankListMeta{title: "精灵龙类宠物排行", layout: ui.PowerRankLayoutPetMount4, col1: "宠物名", col2: "玩家名", col3: "评分", filterTag: petRankCatDragon}

	case ui.PowerRankKindMountAll:
		return rankListMeta{title: "坐骑评分排行榜", layout: ui.PowerRankLayoutPetMount4, col1: "坐骑名", col2: "玩家名", col3: "评分"}
	case ui.PowerRankKindMountCloud:
		return rankListMeta{title: "浮云类坐骑排行", layout: ui.PowerRankLayoutPetMount4, col1: "坐骑名", col2: "玩家名", col3: "评分", filterTag: mountRankCatCloud}
	case ui.PowerRankKindMountHorse:
		return rankListMeta{title: "宝马类坐骑排行", layout: ui.PowerRankLayoutPetMount4, col1: "坐骑名", col2: "玩家名", col3: "评分", filterTag: mountRankCatHorse}
	case ui.PowerRankKindMountSheep:
		return rankListMeta{title: "神羊类坐骑排行", layout: ui.PowerRankLayoutPetMount4, col1: "坐骑名", col2: "玩家名", col3: "评分", filterTag: mountRankCatSheep}
	case ui.PowerRankKindMountGourd:
		return rankListMeta{title: "葫芦类坐骑排行", layout: ui.PowerRankLayoutPetMount4, col1: "坐骑名", col2: "玩家名", col3: "评分", filterTag: mountRankCatGourd}
	case ui.PowerRankKindMountSword:
		return rankListMeta{title: "飞剑类坐骑排行", layout: ui.PowerRankLayoutPetMount4, col1: "坐骑名", col2: "玩家名", col3: "评分", filterTag: mountRankCatSword}
	case ui.PowerRankKindMountCrane:
		return rankListMeta{title: "仙鹤类坐骑排行", layout: ui.PowerRankLayoutPetMount4, col1: "坐骑名", col2: "玩家名", col3: "评分", filterTag: mountRankCatCrane}

	case ui.PowerRankKindGuildPower:
		return rankListMeta{title: "帮派实力排行榜", layout: ui.PowerRankLayoutGuild4, col1: "帮派名", col2: "实力", col3: "人数", isGuild: true}
	case ui.PowerRankKindGuildWealth:
		return rankListMeta{title: "帮派财富排行榜", layout: ui.PowerRankLayoutGuild4, col1: "帮派名", col2: "财富", col3: "人数", isGuild: true}
	case ui.PowerRankKindGuildContrib:
		return rankListMeta{title: "个人帮贡排行榜", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "帮贡", col3: "门派", col4: "等级"}

	case ui.PowerRankKindWealth:
		return rankListMeta{title: "玩家财富排行", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "财富", col3: "门派", col4: "等级"}
	case ui.PowerRankKindCrystal:
		return rankListMeta{title: "玩家仙晶排行", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "仙晶", col3: "门派", col4: "等级"}

	case ui.PowerRankKindFabaoAll:
		return rankListMeta{title: "人物法宝排行", layout: ui.PowerRankLayoutFabao5, col1: "人物名字", col2: "法宝", col3: "追加"}
	case ui.PowerRankKindFabaoHaoTianTa:
		return rankListMeta{title: "昊天塔排行榜", layout: ui.PowerRankLayoutFabao5, col1: "人物名字", col2: "法宝", col3: "追加", filterTag: 1}
	case ui.PowerRankKindFabaoDongHuang:
		return rankListMeta{title: "东皇钟排行榜", layout: ui.PowerRankLayoutFabao5, col1: "人物名字", col2: "法宝", col3: "追加", filterTag: 2}
	case ui.PowerRankKindFabaoKunLunJing:
		return rankListMeta{title: "昆仑镜排行榜", layout: ui.PowerRankLayoutFabao5, col1: "人物名字", col2: "法宝", col3: "追加", filterTag: 3}
	case ui.PowerRankKindFabaoKongTongYin:
		return rankListMeta{title: "崆峒印排行榜", layout: ui.PowerRankLayoutFabao5, col1: "人物名字", col2: "法宝", col3: "追加", filterTag: 4}
	case ui.PowerRankKindFabaoLianYaoHu:
		return rankListMeta{title: "炼妖壶排行榜", layout: ui.PowerRankLayoutFabao5, col1: "人物名字", col2: "法宝", col3: "追加", filterTag: 6}

	default:
		return rankListMeta{title: "玩家实力总排行", layout: ui.PowerRankLayoutPlayer5, col1: "姓名", col2: "实力", col3: "门派", col4: "等级"}
	}
}

func buildRankRows(entries []PowerRankEntry, viewerID int32, viewerGuild string, kind, filter int) (meta rankListMeta, rows []rankDisplayRow, selfRank int) {
	meta = rankListMetaFor(kind, filter)
	viewerGuild = sanitizeRankLabel(viewerGuild)

	switch kind {
	case ui.PowerRankKindPetAll, ui.PowerRankKindPetByType, ui.PowerRankKindPetSnake, ui.PowerRankKindPetDragon:
		type petRow struct {
			owner PowerRankEntry
			pet   PetRankSnapshot
		}
		items := make([]petRow, 0)
		for _, entry := range entries {
			for _, pt := range entry.Pets {
				if meta.filterTag > 0 && pt.Category != meta.filterTag {
					continue
				}
				items = append(items, petRow{owner: entry, pet: pt})
			}
		}
		sort.Slice(items, func(i, j int) bool {
			a, b := items[i], items[j]
			if a.pet.Score != b.pet.Score {
				return a.pet.Score > b.pet.Score
			}
			if a.pet.Level != b.pet.Level {
				return a.pet.Level > b.pet.Level
			}
			if a.owner.CharID != b.owner.CharID {
				return a.owner.CharID < b.owner.CharID
			}
			return a.pet.PetID < b.pet.PetID
		})
		for idx, it := range items {
			if selfRank == 0 && it.owner.CharID == viewerID {
				selfRank = idx + 1
			}
			if idx >= powerRankMaxDisplay {
				continue
			}
			petName := truncateRankRunes(sanitizeRankLabel(it.pet.Name), 5)
			if petName == "" {
				petName = "宠物"
			}
			ownerName := truncateRankRunes(sanitizeRankLabel(it.owner.Name), 5)
			if ownerName == "" {
				ownerName = "无名"
			}
			rows = append(rows, rankDisplayRow{
				charID: it.owner.CharID,
				name:   it.owner.Name,
				cells: []string{
					fmt.Sprintf("9%d@0@%d", idx+1, it.owner.CharID),
					fmt.Sprintf("0%s@0@%d", petName, it.owner.CharID),
					fmt.Sprintf("0%s@0@%d", ownerName, it.owner.CharID),
					fmt.Sprintf("0%d@0@%d", it.pet.Score, it.owner.CharID),
				},
			})
		}
		return meta, rows, selfRank

	case ui.PowerRankKindMountAll, ui.PowerRankKindMountCloud, ui.PowerRankKindMountHorse,
		ui.PowerRankKindMountSheep, ui.PowerRankKindMountGourd, ui.PowerRankKindMountSword, ui.PowerRankKindMountCrane:
		type mountRow struct {
			owner PowerRankEntry
			mount MountRankSnapshot
		}
		items := make([]mountRow, 0)
		for _, entry := range entries {
			for _, m := range entry.Mounts {
				if meta.filterTag > 0 && m.Category != meta.filterTag {
					continue
				}
				items = append(items, mountRow{owner: entry, mount: m})
			}
		}
		sort.Slice(items, func(i, j int) bool {
			a, b := items[i], items[j]
			if a.mount.Score != b.mount.Score {
				return a.mount.Score > b.mount.Score
			}
			if a.owner.CharID != b.owner.CharID {
				return a.owner.CharID < b.owner.CharID
			}
			return a.mount.MountID < b.mount.MountID
		})
		for idx, it := range items {
			if selfRank == 0 && it.owner.CharID == viewerID {
				selfRank = idx + 1
			}
			if idx >= powerRankMaxDisplay {
				continue
			}
			mName := truncateRankRunes(sanitizeRankLabel(it.mount.Name), 5)
			if mName == "" {
				mName = "坐骑"
			}
			ownerName := truncateRankRunes(sanitizeRankLabel(it.owner.Name), 5)
			if ownerName == "" {
				ownerName = "无名"
			}
			rows = append(rows, rankDisplayRow{
				charID: it.owner.CharID,
				name:   it.owner.Name,
				cells: []string{
					fmt.Sprintf("9%d@0@%d", idx+1, it.owner.CharID),
					fmt.Sprintf("0%s@0@%d", mName, it.owner.CharID),
					fmt.Sprintf("0%s@0@%d", ownerName, it.owner.CharID),
					fmt.Sprintf("0%d@0@%d", it.mount.Score, it.owner.CharID),
				},
			})
		}
		return meta, rows, selfRank

	case ui.PowerRankKindFabaoAll, ui.PowerRankKindFabaoHaoTianTa, ui.PowerRankKindFabaoDongHuang,
		ui.PowerRankKindFabaoKunLunJing, ui.PowerRankKindFabaoKongTongYin, ui.PowerRankKindFabaoLianYaoHu:
		type fabaoRow struct {
			owner PowerRankEntry
			fb    FabaoRankSnapshot
		}
		items := make([]fabaoRow, 0)
		for _, entry := range entries {
			for _, fb := range entry.Fabaos {
				if meta.filterTag > 0 && int(fb.KindIndex) != meta.filterTag {
					continue
				}
				items = append(items, fabaoRow{owner: entry, fb: fb})
			}
		}
		sort.Slice(items, func(i, j int) bool {
			a, b := items[i], items[j]
			if a.fb.AppendLevel != b.fb.AppendLevel {
				return a.fb.AppendLevel > b.fb.AppendLevel
			}
			if a.fb.Quality != b.fb.Quality {
				return a.fb.Quality > b.fb.Quality
			}
			if a.fb.RequiredLevel != b.fb.RequiredLevel {
				return a.fb.RequiredLevel > b.fb.RequiredLevel
			}
			if a.fb.SocketCount != b.fb.SocketCount {
				return a.fb.SocketCount > b.fb.SocketCount
			}
			if a.owner.CharID != b.owner.CharID {
				return a.owner.CharID < b.owner.CharID
			}
			return a.fb.InstanceID < b.fb.InstanceID
		})
		for idx, it := range items {
			if selfRank == 0 && it.owner.CharID == viewerID {
				selfRank = idx + 1
			}
			if idx >= powerRankMaxDisplay {
				continue
			}
			ownerName := truncateRankRunes(sanitizeRankLabel(it.owner.Name), 4)
			if ownerName == "" {
				ownerName = "无名"
			}
			fbTitle := sanitizeRankLabel(it.fb.DisplayTitle)
			if fbTitle == "" {
				fbTitle = "法宝"
			}
			colorDigit := forgeTitleColorDigit(it.fb.Quality)
			appendText := fmt.Sprintf("%d", it.fb.AppendLevel)
			rows = append(rows, rankDisplayRow{
				charID: it.owner.CharID,
				name:   it.owner.Name,
				cells: []string{
					fmt.Sprintf("9%d@0@%d", idx+1, it.owner.CharID),
					fmt.Sprintf("0%s@0@%d", ownerName, it.owner.CharID),
					fmt.Sprintf("#%d@0@0@%d", uint32(it.fb.ProtoID), it.owner.CharID),
					fmt.Sprintf("%d%s@0@%d", colorDigit, fbTitle, it.owner.CharID),
					fmt.Sprintf("0%s@0@%d", appendText, it.owner.CharID),
				},
			})
		}
		return meta, rows, selfRank

	case ui.PowerRankKindGuildPower, ui.PowerRankKindGuildWealth:
		byGuild := make(map[string]*guildRankSnapshot)
		for _, entry := range entries {
			if entry.GuildName == "" {
				continue
			}
			g := byGuild[entry.GuildName]
			if g == nil {
				g = &guildRankSnapshot{Name: entry.GuildName}
				byGuild[entry.GuildName] = g
			}
			g.Power += entry.GrandTotal
			g.Wealth += entry.Wealth
			g.Members++
		}
		guilds := make([]guildRankSnapshot, 0, len(byGuild))
		for _, g := range byGuild {
			guilds = append(guilds, *g)
		}
		sort.Slice(guilds, func(i, j int) bool {
			a, b := guilds[i], guilds[j]
			if kind == ui.PowerRankKindGuildWealth {
				if a.Wealth != b.Wealth {
					return a.Wealth > b.Wealth
				}
			} else {
				if a.Power != b.Power {
					return a.Power > b.Power
				}
			}
			if a.Members != b.Members {
				return a.Members > b.Members
			}
			return a.Name < b.Name
		})
		for idx, g := range guilds {
			if selfRank == 0 && viewerGuild != "" && g.Name == viewerGuild {
				selfRank = idx + 1
			}
			if idx >= powerRankMaxDisplay {
				continue
			}
			valText := fmt.Sprintf("%d", g.Power)
			if kind == ui.PowerRankKindGuildWealth {
				valText = fmt.Sprintf("%d", g.Wealth)
			}
			gName := truncateRankRunes(g.Name, 6)
			rows = append(rows, rankDisplayRow{
				charID: 0,
				name:   g.Name,
				cells: []string{
					fmt.Sprintf("9%d@0@%d", idx+1, idx+1),
					fmt.Sprintf("0%s@0@%d", gName, idx+1),
					fmt.Sprintf("0%s@0@%d", valText, idx+1),
					fmt.Sprintf("0%d@0@%d", g.Members, idx+1),
				},
			})
		}
		return meta, rows, selfRank
	}

	// 五列人物榜单：筛选与排序
	filtered := make([]PowerRankEntry, 0, len(entries))
	for _, entry := range entries {
		switch kind {
		case ui.PowerRankKindSectPower, ui.PowerRankKindSectLevel:
			if filter > 0 && int(entry.SectCode) != filter {
				continue
			}
		case ui.PowerRankKindRacePower, ui.PowerRankKindRaceLevel:
			if filter > 0 && int(entry.RaceCode) != filter {
				continue
			}
		case ui.PowerRankKindPower1To39:
			if entry.Level < 1 || entry.Level > 39 {
				continue
			}
		case ui.PowerRankKindPower40To59:
			if entry.Level < 40 || entry.Level > 59 {
				continue
			}
		case ui.PowerRankKindPower60To79:
			if entry.Level < 60 || entry.Level > 79 {
				continue
			}
		case ui.PowerRankKindPower80To100:
			if entry.Level < 80 || entry.Level > 100 {
				continue
			}
		case ui.PowerRankKindPower101Plus:
			if entry.Level < 101 {
				continue
			}
		}
		filtered = append(filtered, entry)
	}

	sort.Slice(filtered, func(i, j int) bool {
		a, b := filtered[i], filtered[j]
		switch kind {
		case ui.PowerRankKindLevel, ui.PowerRankKindSectLevel, ui.PowerRankKindRaceLevel:
			if a.Level != b.Level {
				return a.Level > b.Level
			}
			if a.Exp != b.Exp {
				return a.Exp > b.Exp
			}
			if a.GrandTotal != b.GrandTotal {
				return a.GrandTotal > b.GrandTotal
			}
			return a.CharID < b.CharID
		case ui.PowerRankKindTitleCount:
			if a.TitleCount != b.TitleCount {
				return a.TitleCount > b.TitleCount
			}
			return comparePlayerTieBreak(a, b)
		case ui.PowerRankKindPopularity:
			if a.Popularity != b.Popularity {
				return a.Popularity > b.Popularity
			}
			return comparePlayerTieBreak(a, b)
		case ui.PowerRankKindChivalry:
			if a.ChivalryPoints != b.ChivalryPoints {
				return a.ChivalryPoints > b.ChivalryPoints
			}
			return comparePlayerTieBreak(a, b)
		case ui.PowerRankKindArena:
			if a.ArenaPoints != b.ArenaPoints {
				return a.ArenaPoints > b.ArenaPoints
			}
			return comparePlayerTieBreak(a, b)
		case ui.PowerRankKindGuildContrib:
			if a.GuildContribution != b.GuildContribution {
				return a.GuildContribution > b.GuildContribution
			}
			return comparePlayerTieBreak(a, b)
		case ui.PowerRankKindWealth:
			if a.Wealth != b.Wealth {
				return a.Wealth > b.Wealth
			}
			return comparePlayerTieBreak(a, b)
		case ui.PowerRankKindCrystal:
			if a.ImmortalCrystals != b.ImmortalCrystals {
				return a.ImmortalCrystals > b.ImmortalCrystals
			}
			return comparePlayerTieBreak(a, b)
		default:
			if a.GrandTotal != b.GrandTotal {
				return a.GrandTotal > b.GrandTotal
			}
			return comparePlayerTieBreak(a, b)
		}
	})

	useRaceCol := kind == ui.PowerRankKindRacePower || kind == ui.PowerRankKindRaceLevel
	isLevelPrimary := kind == ui.PowerRankKindLevel || kind == ui.PowerRankKindSectLevel || kind == ui.PowerRankKindRaceLevel
	for idx, entry := range filtered {
		if selfRank == 0 && entry.CharID == viewerID {
			selfRank = idx + 1
		}
		if idx >= powerRankMaxDisplay {
			continue
		}
		displayName := truncateRankRunes(sanitizeRankLabel(entry.Name), 4)
		if displayName == "" {
			displayName = "无名"
		}
		thirdCol := truncateRankRunes(sanitizeRankLabel(entry.SectName), 2)
		if useRaceCol {
			thirdCol = truncateRankRunes(sanitizeRankLabel(entry.RaceName), 2)
		}
		if thirdCol == "" {
			thirdCol = "-"
		}
		var valText, fourthCol string
		if isLevelPrimary {
			valText = fmt.Sprintf("%d", entry.Level)
			fourthCol = fmt.Sprintf("%d", entry.GrandTotal)
		} else {
			fourthCol = fmt.Sprintf("%d", entry.Level)
			switch kind {
			case ui.PowerRankKindTitleCount:
				valText = fmt.Sprintf("%d", entry.TitleCount)
			case ui.PowerRankKindPopularity:
				valText = fmt.Sprintf("%d", entry.Popularity)
			case ui.PowerRankKindChivalry:
				valText = fmt.Sprintf("%d", entry.ChivalryPoints)
			case ui.PowerRankKindArena:
				valText = fmt.Sprintf("%d", entry.ArenaPoints)
			case ui.PowerRankKindGuildContrib:
				valText = fmt.Sprintf("%d", entry.GuildContribution)
			case ui.PowerRankKindWealth:
				valText = fmt.Sprintf("%d", entry.Wealth)
			case ui.PowerRankKindCrystal:
				valText = fmt.Sprintf("%d", entry.ImmortalCrystals)
			default:
				valText = fmt.Sprintf("%d", entry.GrandTotal)
			}
		}
		rows = append(rows, rankDisplayRow{
			charID: entry.CharID,
			name:   entry.Name,
			cells: []string{
				fmt.Sprintf("9%d@0@%d", idx+1, entry.CharID),
				fmt.Sprintf("0%s@0@%d", displayName, entry.CharID),
				fmt.Sprintf("0%s@0@%d", valText, entry.CharID),
				fmt.Sprintf("0%s@0@%d", thirdCol, entry.CharID),
				fmt.Sprintf("0%s@0@%d", fourthCol, entry.CharID),
			},
		})
	}
	return meta, rows, selfRank
}

func (e *Env[S]) lookupPlayerPowerRank(charID int32) int {
	if charID <= 0 {
		return 0
	}
	sorted := sortPowerRankEntries(e.collectPowerRankEntries(true), ui.PowerRankKindPower)
	for i, entry := range sorted {
		if entry.CharID == charID {
			return i + 1
		}
	}
	return 0
}

func (e *Env[S]) openPowerRankMenu(s S) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}
	s.CloseMutuallyExclusivePanels()
	st := &s.PanelState().PowerRankUI
	st.reset()
	st.pageOpen = true
	st.subView = powerRankSubViewMenu
	st.activeTab = ui.PowerRankTabIdxPower
	st.lastMenuFocus = ui.PowerRankMenuBtnPower
	e.renderPowerRankMenuForm(s)
	return true
}

func (e *Env[S]) renderPowerRankMenuForm(s S) {
	if s.Player() == nil {
		return
	}
	st := &s.PanelState().PowerRankUI
	if st.activeTab < 0 || st.activeTab >= len(powerRankMenuByTab) {
		st.activeTab = ui.PowerRankTabIdxPower
	}
	st.pageOpen = true
	st.subView = powerRankSubViewMenu
	st.fromFilter = false
	st.filter = 0
	st.pageCharIDs = nil
	st.pageCharNames = nil

	items := powerRankMenuByTab[st.activeTab]
	s.SendUIFormOpen(ui.PowerRankFormID, "246.ui", ui.BuildPowerRankMainMenuUI(st.activeTab, len(items)))
	_ = s.SendPacket(ui.PowerRankMainMenuStyleFlagsPacket(len(items) > 0))

	tabLabels := [8]string{"实力", "等级", "成就", "宠物", "坐骑", "帮派", "财富", "法宝"}
	batch := ui.NewTextBatch().Add(ui.PowerRankFormBase, "排行榜_@确定_@返回")
	for i, tabID := range ui.PowerRankTabIDs {
		prefix := "9"
		if i == st.activeTab {
			prefix = "6"
		}
		batch.Add(tabID, prefix+tabLabels[i])
	}
	if len(items) > 0 {
		cells := make([]string, 0, len(items))
		for i, it := range items {
			cells = append(cells, fmt.Sprintf("9%s@%d@%d", it.label, ui.PowerRankDirectActionCode, i+1))
		}
		batch.Add(ui.PowerRankMenuTable, strings.Join(cells, "_@"))
	} else {
		batch.Add(ui.PowerRankEmptyLabel, "9暂无榜单")
	}
	_ = s.SendPacket(batch.Packet())
}

func (e *Env[S]) renderPowerRankFilterMenu(s S, kind int) {
	if s.Player() == nil {
		return
	}
	title, options := filterOptionsForKind(kind)
	if len(options) == 0 {
		e.renderPowerRankMenuForm(s)
		return
	}
	st := &s.PanelState().PowerRankUI
	st.pageOpen = true
	st.subView = powerRankSubViewFilter
	st.activeTab = powerRankTabForKind(kind)
	st.kind = kind
	st.filter = 0
	st.pageCharIDs = nil
	st.pageCharNames = nil

	s.SendUIFormOpen(ui.PowerRankFormID, "246.ui", ui.BuildPowerRankFilterMenuUI(len(options)))
	_ = s.SendPacket(ui.PowerRankFilterMenuStyleFlagsPacket(true))

	cells := make([]string, 0, len(options))
	for i, opt := range options {
		cells = append(cells, fmt.Sprintf("9%s@%d@%d", opt.label, ui.PowerRankDirectActionCode, i+1))
	}
	batch := ui.NewTextBatch().
		Add(ui.PowerRankFormBase, title+"_@确定_@返回").
		Add(ui.PowerRankMenuTable, strings.Join(cells, "_@"))
	_ = s.SendPacket(batch.Packet())
}

func (e *Env[S]) openPowerRankListAt(s S, kind, filter, page int, forceRefresh bool) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}
	if page < 0 {
		page = 0
	}
	s.CloseMutuallyExclusivePanels()
	st := &s.PanelState().PowerRankUI
	st.reset()
	st.pageOpen = true
	st.subView = powerRankSubViewList
	st.activeTab = powerRankTabForKind(kind)
	st.kind = kind
	st.filter = filter
	st.fromFilter = isPowerRankFilterKind(kind) && filter > 0
	st.page = page
	if kind == ui.PowerRankKindWealth {
		st.lastMenuFocus = ui.PowerRankMenuBtnWealth
	} else {
		st.lastMenuFocus = ui.PowerRankMenuBtnPower
	}
	e.renderPowerRankListForm(s, forceRefresh)
	return true
}

func (e *Env[S]) renderPowerRankListForm(s S, forceRefresh bool) {
	viewer := s.Player()
	if viewer == nil {
		return
	}
	st := &s.PanelState().PowerRankUI
	st.pageOpen = true
	st.subView = powerRankSubViewList
	st.activeTab = powerRankTabForKind(st.kind)

	allEntries := e.collectPowerRankEntries(forceRefresh)
	meta, allRows, selfRank := buildRankRows(allEntries, viewer.CharID, viewer.Social.GuildName, st.kind, st.filter)
	st.tableCols = len(ui.PowerRankLayoutCols(meta.layout))

	totalPages := 1
	if len(allRows) > 0 {
		totalPages = (len(allRows) + ui.PowerRankPageSize - 1) / ui.PowerRankPageSize
	}
	if st.page < 0 {
		st.page = 0
	}
	if st.page >= totalPages {
		st.page = totalPages - 1
	}

	start := st.page * ui.PowerRankPageSize
	end := start + ui.PowerRankPageSize
	if end > len(allRows) {
		end = len(allRows)
	}
	var pageRows []rankDisplayRow
	if start < len(allRows) {
		pageRows = allRows[start:end]
	}
	rowCount := len(pageRows)

	st.pageCharIDs = make([]int32, 0, rowCount)
	st.pageCharNames = make([]string, 0, rowCount)

	if rowCount > 0 {
		popupSpec := ui.PowerRankRowPopupMenuSpec
		if meta.isGuild {
			popupSpec = ui.PowerRankGuildPopupMenuSpec
		}
		s.SendUIFormOpen(ui.PowerRankFormID, "246.ui", ui.BuildPowerRankListUIByLayout(meta.layout, rowCount), popupSpec)
	} else {
		s.SendUIFormOpen(ui.PowerRankFormID, "246.ui", ui.BuildPowerRankListUIByLayout(meta.layout, 0))
	}
	_ = s.SendPacket(ui.PowerRankListStyleFlagsPacketByLayout(meta.layout, rowCount > 0))

	title := fmt.Sprintf("%s_@操作_@返回_@%d/%d", meta.title, st.page+1, totalPages)
	selfText := "*9您当前未进入排行榜，还需努力"
	if selfRank > 0 {
		selfText = fmt.Sprintf("*9您当前排名：*0第%d位", selfRank)
	}

	batch := ui.NewTextBatch().
		Add(ui.PowerRankFormBase, title).
		Add(ui.PowerRankSelfLabel, selfText).
		Add(ui.PowerRankColName, "9"+meta.col1).
		Add(ui.PowerRankColValue, "9"+meta.col2).
		Add(ui.PowerRankColSect, "9"+meta.col3)
	if meta.layout == ui.PowerRankLayoutPlayer5 {
		batch.Add(ui.PowerRankColLevel, "9"+meta.col4)
	}

	if rowCount > 0 {
		cells := make([]string, 0, rowCount*st.tableCols)
		for _, r := range pageRows {
			st.pageCharIDs = append(st.pageCharIDs, r.charID)
			st.pageCharNames = append(st.pageCharNames, r.name)
			cells = append(cells, r.cells...)
		}
		batch.Add(ui.PowerRankListTable, strings.Join(cells, "_@"))
	} else {
		batch.Add(ui.PowerRankEmptyLabel, "9暂无排行数据")
	}

	_ = s.SendPacket(batch.Packet())
}

func resolvePowerRankMenuRow(pkt *protocol.Packet, extra int32, count int) int {
	if count <= 0 {
		return -1
	}
	if pkt != nil && len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok && cellVal >= 0 && int(cellVal) < count {
			return int(cellVal)
		}
	}
	if pkt != nil && len(pkt.Elements) >= 4 {
		if tokVal, ok := pkt.GetInteger(3); ok && tokVal >= 1 && int(tokVal) <= count {
			return int(tokVal) - 1
		}
	}
	if extra != ui.PowerRankDirectActionCode && extra >= ui.PowerRankRowClickBase && int(extra-ui.PowerRankRowClickBase) < count {
		return int(extra - ui.PowerRankRowClickBase)
	}
	if extra >= 0 && int(extra) < count {
		return int(extra)
	}
	return -1
}

func resolvePowerRankClick(pkt *protocol.Packet, extra int32, tableCols int, pageCharIDs []int32) (rowIdx int, actionCode int64) {
	if tableCols <= 0 {
		tableCols = ui.PowerRankTableCols
	}
	if pkt != nil && len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}
	if pkt != nil && len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok && cellVal >= 0 {
			idx := int(cellVal) / tableCols
			if idx >= 0 && idx < len(pageCharIDs) {
				return idx, actionCode
			}
		}
	}
	if pkt != nil && len(pkt.Elements) >= 4 {
		if tokVal, ok := pkt.GetInteger(3); ok && tokVal > 0 {
			for i, cid := range pageCharIDs {
				if cid > 0 && cid == int32(tokVal) {
					return i, actionCode
				}
			}
			if int(tokVal) >= 0 && int(tokVal) < len(pageCharIDs) {
				return int(tokVal), actionCode
			}
		}
	}
	if extra >= ui.PowerRankRowClickBase && extra < ui.PowerRankRowClickBase+ui.PowerRankPageSize {
		idx := int(extra - ui.PowerRankRowClickBase)
		if idx >= 0 && idx < len(pageCharIDs) {
			return idx, actionCode
		}
	}
	if extra >= 0 && int(extra) < len(pageCharIDs) {
		return int(extra), actionCode
	}
	return -1, actionCode
}

func (e *Env[S]) closePowerRankPanel(s S) {
	s.PanelState().PowerRankUI.close()
	s.SendUIFormClose(ui.PowerRankFormID)
}

func (e *Env[S]) handlePowerRankUIForm(s S, pkt *protocol.Packet, subCmd, resourceID, extra int32) {
	if s.Player() == nil {
		return
	}
	st := &s.PanelState().PowerRankUI
	if subCmd == 5 {
		st.close()
		return
	}
	if subCmd == 1 {
		switch st.subView {
		case powerRankSubViewList:
			e.renderPowerRankListForm(s, false)
		case powerRankSubViewFilter:
			e.renderPowerRankFilterMenu(s, st.kind)
		default:
			e.renderPowerRankMenuForm(s)
		}
		return
	}
	if subCmd != 2 {
		return
	}

	// 兼容旧版直接触发的实力/财富快捷按钮
	if resourceID == ui.PowerRankMenuBtnPower {
		st.lastMenuFocus = ui.PowerRankMenuBtnPower
		st.activeTab = ui.PowerRankTabIdxPower
		st.kind = ui.PowerRankKindPower
		st.filter = 0
		st.fromFilter = false
		st.page = 0
		e.renderPowerRankListForm(s, false)
		return
	}
	if resourceID == ui.PowerRankMenuBtnWealth {
		st.lastMenuFocus = ui.PowerRankMenuBtnWealth
		st.activeTab = ui.PowerRankTabIdxWealth
		st.kind = ui.PowerRankKindWealth
		st.filter = 0
		st.fromFilter = false
		st.page = 0
		e.renderPowerRankListForm(s, false)
		return
	}

	if st.subView == powerRankSubViewMenu {
		for i, tabID := range ui.PowerRankTabIDs {
			if resourceID == tabID {
				st.activeTab = i
				e.renderPowerRankMenuForm(s)
				return
			}
		}
		switch resourceID {
		case ui.PowerRankMenuTable:
			items := powerRankMenuByTab[st.activeTab]
			idx := resolvePowerRankMenuRow(pkt, extra, len(items))
			if idx < 0 || idx >= len(items) {
				return
			}
			chosen := items[idx]
			if chosen.isFilter {
				e.renderPowerRankFilterMenu(s, chosen.kind)
				return
			}
			st.kind = chosen.kind
			st.filter = 0
			st.fromFilter = false
			st.page = 0
			e.renderPowerRankListForm(s, false)
		case ui.PowerRankSoftLeft:
			items := powerRankMenuByTab[st.activeTab]
			if len(items) == 0 {
				return
			}
			chosen := items[0]
			if chosen.isFilter {
				e.renderPowerRankFilterMenu(s, chosen.kind)
				return
			}
			st.kind = chosen.kind
			st.filter = 0
			st.fromFilter = false
			st.page = 0
			e.renderPowerRankListForm(s, false)
		case ui.PowerRankSoftRight, ui.SkillSoftRight:
			e.closePowerRankPanel(s)
		}
		return
	}

	if st.subView == powerRankSubViewFilter {
		switch resourceID {
		case ui.PowerRankMenuTable:
			_, options := filterOptionsForKind(st.kind)
			idx := resolvePowerRankMenuRow(pkt, extra, len(options))
			if idx < 0 || idx >= len(options) {
				return
			}
			st.filter = options[idx].value
			st.fromFilter = true
			st.page = 0
			e.renderPowerRankListForm(s, false)
		case ui.PowerRankSoftLeft:
			_, options := filterOptionsForKind(st.kind)
			if len(options) == 0 {
				return
			}
			st.filter = options[0].value
			st.fromFilter = true
			st.page = 0
			e.renderPowerRankListForm(s, false)
		case ui.PowerRankSoftRight, ui.SkillSoftRight:
			e.renderPowerRankMenuForm(s)
		}
		return
	}

	switch resourceID {
	case ui.PowerRankSoftRight, ui.SkillSoftRight:
		if st.fromFilter && isPowerRankFilterKind(st.kind) {
			e.renderPowerRankFilterMenu(s, st.kind)
			return
		}
		e.renderPowerRankMenuForm(s)
	case ui.PowerRankSoftLeft:
		e.renderPowerRankListForm(s, true)
		s.SendFloatingNotice("排行榜已刷新")
	case ui.PowerRankPagePrev:
		if extra > 0 && int(extra) != st.page+1 {
			return
		}
		if st.page > 0 {
			st.page--
		}
		e.renderPowerRankListForm(s, false)
	case ui.PowerRankPageNext:
		if extra > 0 && int(extra) != st.page+1 {
			return
		}
		st.page++
		e.renderPowerRankListForm(s, false)
	case ui.PowerRankListTable:
		row, actionCode := resolvePowerRankClick(pkt, extra, st.tableCols, st.pageCharIDs)
		if actionCode == ui.PowerRankActionRefresh {
			e.renderPowerRankListForm(s, true)
			s.SendFloatingNotice("排行榜已刷新")
			return
		}
		if row < 0 || row >= len(st.pageCharIDs) {
			return
		}
		targetID := st.pageCharIDs[row]
		if targetID <= 0 {
			return
		}
		retKind := st.kind
		retFilter := st.filter
		retPage := st.page
		targetName := ""
		if row < len(st.pageCharNames) {
			targetName = st.pageCharNames[row]
		}
		if e.OpenSeePlayerPanel(s, targetID, targetName) {
			seeSt := &s.PanelState().SeePlayerUI
			seeSt.returnToPowerRank = true
			seeSt.returnPowerRankTab = retKind
			seeSt.returnPowerRankFilter = retFilter
			seeSt.returnPowerRankPage = retPage
		}
	}
}
