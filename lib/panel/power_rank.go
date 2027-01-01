package panel

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
	"tw_wind/lib/ui"
)

const (
	powerRankCacheTTL   = 30 * time.Second
	powerRankMaxDisplay = 100

	powerRankSubViewMenu = 0
	powerRankSubViewList = 1
)

// PowerRankEntry 排行榜单条角色快照
type PowerRankEntry struct {
	CharID        int32
	Name          string
	SectCode      int8
	SectName      string
	Level         int8
	Reincarnation int8
	BaseTotal     int
	ExtraTotal    int
	GrandTotal    int
	Wealth        int64
	Badge         int8
	Online        bool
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
	kind          int
	page          int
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

func normalizePowerRankKind(kind int) int {
	if kind == ui.PowerRankKindWealth {
		return ui.PowerRankKindWealth
	}
	return ui.PowerRankKindPower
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
	return PowerRankEntry{
		CharID:        p.CharID,
		Name:          p.Name,
		SectCode:      p.SectCode,
		SectName:      p.SectName(),
		Level:         p.Level,
		Reincarnation: p.Reincarnation,
		BaseTotal:     pb.BaseTotal,
		ExtraTotal:    pb.ExtraTotal,
		GrandTotal:    pb.GrandTotal,
		Wealth:        silver + storageSilver,
		Badge:         player.StrengthBadgeFromBreakdown(pb),
		Online:        online,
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
	st.lastMenuFocus = ui.PowerRankMenuBtnPower
	e.renderPowerRankMenuForm(s)
	return true
}

func (e *Env[S]) renderPowerRankMenuForm(s S) {
	if s.Player() == nil {
		return
	}
	st := &s.PanelState().PowerRankUI
	st.pageOpen = true
	st.subView = powerRankSubViewMenu
	st.pageCharIDs = nil
	st.pageCharNames = nil
	if st.lastMenuFocus != ui.PowerRankMenuBtnPower && st.lastMenuFocus != ui.PowerRankMenuBtnWealth {
		st.lastMenuFocus = ui.PowerRankMenuBtnPower
	}

	s.SendUIFormOpen(ui.PowerRankFormID, "246.ui", ui.BuildPowerRankMenuUI(st.lastMenuFocus))
	_ = s.SendPacket(ui.PowerRankMenuStyleFlagsPacket())

	batch := ui.NewTextBatch().
		Add(ui.PowerRankFormBase, "排行榜_@确定_@返回").
		Add(ui.PowerRankMenuBtnPower, "0实力排行榜").
		Add(ui.PowerRankMenuBtnWealth, "0财富排行榜")
	_ = s.SendPacket(batch.Packet())
}

func (e *Env[S]) openPowerRankListAt(s S, kind, page int, forceRefresh bool) bool {
	if s.IsNil() || s.Player() == nil {
		return false
	}
	if page < 0 {
		page = 0
	}
	kind = normalizePowerRankKind(kind)
	s.CloseMutuallyExclusivePanels()
	st := &s.PanelState().PowerRankUI
	st.reset()
	st.pageOpen = true
	st.subView = powerRankSubViewList
	st.kind = kind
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
	st.kind = normalizePowerRankKind(st.kind)

	allEntries := e.collectPowerRankEntries(forceRefresh)
	sorted := sortPowerRankEntries(allEntries, st.kind)

	selfRank := 0
	for idx, entry := range sorted {
		if entry.CharID == viewer.CharID {
			selfRank = idx + 1
			break
		}
	}

	display := sorted
	if len(display) > powerRankMaxDisplay {
		display = display[:powerRankMaxDisplay]
	}

	totalPages := 1
	if len(display) > 0 {
		totalPages = (len(display) + ui.PowerRankPageSize - 1) / ui.PowerRankPageSize
	}
	if st.page < 0 {
		st.page = 0
	}
	if st.page >= totalPages {
		st.page = totalPages - 1
	}

	start := st.page * ui.PowerRankPageSize
	end := start + ui.PowerRankPageSize
	if end > len(display) {
		end = len(display)
	}
	var pageEntries []PowerRankEntry
	if start < len(display) {
		pageEntries = display[start:end]
	}
	rowCount := len(pageEntries)

	st.pageCharIDs = make([]int32, 0, rowCount)
	st.pageCharNames = make([]string, 0, rowCount)

	if rowCount > 0 {
		s.SendUIFormOpen(ui.PowerRankFormID, "246.ui", ui.BuildPowerRankListUI(st.kind, rowCount), ui.PowerRankRowPopupMenuSpec)
	} else {
		s.SendUIFormOpen(ui.PowerRankFormID, "246.ui", ui.BuildPowerRankListUI(st.kind, 0))
	}
	_ = s.SendPacket(ui.PowerRankListStyleFlagsPacket(rowCount > 0))

	title := fmt.Sprintf("玩家实力总排行_@操作_@返回_@%d/%d", st.page+1, totalPages)
	nameColHeader := "9名称"
	valueColHeader := "9实力"
	nameMaxRunes := 5
	if st.kind == ui.PowerRankKindWealth {
		title = fmt.Sprintf("玩家财富排行_@操作_@返回_@%d/%d", st.page+1, totalPages)
		nameColHeader = "9姓名"
		valueColHeader = "9财富"
		nameMaxRunes = 4
	}

	selfText := "0您当前排名：未上榜"
	if selfRank > 0 {
		selfText = fmt.Sprintf("0您当前排名：第%d位", selfRank)
	}

	batch := ui.NewTextBatch().
		Add(ui.PowerRankFormBase, title).
		Add(ui.PowerRankSelfLabel, selfText).
		Add(ui.PowerRankColName, nameColHeader).
		Add(ui.PowerRankColValue, valueColHeader).
		Add(ui.PowerRankColSect, "9门派").
		Add(ui.PowerRankColLevel, "9等级")

	if rowCount > 0 {
		cells := make([]string, 0, rowCount*ui.PowerRankTableCols)
		for row, entry := range pageEntries {
			st.pageCharIDs = append(st.pageCharIDs, entry.CharID)
			st.pageCharNames = append(st.pageCharNames, entry.Name)

			rank := start + row + 1
			displayName := truncateRankRunes(sanitizeRankLabel(entry.Name), nameMaxRunes)
			if displayName == "" {
				displayName = "无名"
			}
			displaySect := truncateRankRunes(sanitizeRankLabel(entry.SectName), 2)
			if displaySect == "" {
				displaySect = "-"
			}
			var valText string
			if st.kind == ui.PowerRankKindWealth {
				valText = fmt.Sprintf("%d", entry.Wealth)
			} else {
				valText = fmt.Sprintf("%d", entry.GrandTotal)
			}

			cells = append(cells,
				fmt.Sprintf("0%d@0@%d", rank, entry.CharID),
				fmt.Sprintf("0%s@0@%d", displayName, entry.CharID),
				fmt.Sprintf("0%s@0@%d", valText, entry.CharID),
				fmt.Sprintf("0%s@0@%d", displaySect, entry.CharID),
				fmt.Sprintf("0%d@0@%d", entry.Level, entry.CharID),
			)
		}
		batch.Add(ui.PowerRankListTable, strings.Join(cells, "_@"))
	} else {
		batch.Add(ui.PowerRankEmptyLabel, "9暂无排行数据")
	}

	_ = s.SendPacket(batch.Packet())
}

func resolvePowerRankClick(pkt *protocol.Packet, extra int32, pageCharIDs []int32) (rowIdx int, actionCode int64) {
	if pkt != nil && len(pkt.Elements) >= 7 {
		if actVal, ok := pkt.GetInteger(6); ok {
			actionCode = actVal
		}
	}
	if pkt != nil && len(pkt.Elements) >= 9 {
		if cellVal, ok := pkt.GetInteger(8); ok && cellVal >= 0 {
			idx := int(cellVal) / ui.PowerRankTableCols
			if idx >= 0 && idx < len(pageCharIDs) {
				return idx, actionCode
			}
		}
	}
	if pkt != nil && len(pkt.Elements) >= 4 {
		if tokVal, ok := pkt.GetInteger(3); ok && tokVal > 0 {
			for i, cid := range pageCharIDs {
				if cid == int32(tokVal) {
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
		if st.subView == powerRankSubViewList {
			e.renderPowerRankListForm(s, false)
		} else {
			e.renderPowerRankMenuForm(s)
		}
		return
	}
	if subCmd != 2 {
		return
	}

	if st.subView == powerRankSubViewMenu {
		switch resourceID {
		case ui.PowerRankMenuBtnPower:
			st.lastMenuFocus = ui.PowerRankMenuBtnPower
			st.kind = ui.PowerRankKindPower
			st.page = 0
			e.renderPowerRankListForm(s, false)
		case ui.PowerRankMenuBtnWealth:
			st.lastMenuFocus = ui.PowerRankMenuBtnWealth
			st.kind = ui.PowerRankKindWealth
			st.page = 0
			e.renderPowerRankListForm(s, false)
		case ui.PowerRankSoftLeft:
			if st.lastMenuFocus == ui.PowerRankMenuBtnWealth {
				st.kind = ui.PowerRankKindWealth
			} else {
				st.kind = ui.PowerRankKindPower
			}
			st.page = 0
			e.renderPowerRankListForm(s, false)
		case ui.PowerRankSoftRight, ui.SkillSoftRight:
			e.closePowerRankPanel(s)
		}
		return
	}

	switch resourceID {
	case ui.PowerRankSoftRight, ui.SkillSoftRight:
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
		row, actionCode := resolvePowerRankClick(pkt, extra, st.pageCharIDs)
		if actionCode == ui.PowerRankActionRefresh {
			e.renderPowerRankListForm(s, true)
			s.SendFloatingNotice("排行榜已刷新")
			return
		}
		if row < 0 || row >= len(st.pageCharIDs) {
			return
		}
		retKind := st.kind
		retPage := st.page
		targetID := st.pageCharIDs[row]
		targetName := ""
		if row < len(st.pageCharNames) {
			targetName = st.pageCharNames[row]
		}
		if e.OpenSeePlayerPanel(s, targetID, targetName) {
			seeSt := &s.PanelState().SeePlayerUI
			seeSt.returnToPowerRank = true
			seeSt.returnPowerRankTab = retKind
			seeSt.returnPowerRankPage = retPage
		}
	}
}
