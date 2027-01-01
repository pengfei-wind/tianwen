package social

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"tw_wind/lib/player"
	"tw_wind/lib/protocol"
)

const (
	teamCmdCreate        int32 = 0  // 创建队伍
	teamCmdLeave         int32 = 1  // 主动离开队伍
	teamCmdInvite        int32 = 2  // 邀请指定角色入队
	teamCmdAcceptInvite  int32 = 3  // 同意入队邀请
	teamCmdRejectInvite  int32 = 4  // 拒绝入队邀请
	teamCmdAutoReject    int32 = 5  // 开启自动拒绝邀请时触发的拒绝反馈
	teamCmdApply         int32 = 6  // 申请加入目标队伍或玩家
	teamCmdAcceptApply   int32 = 7  // 队长同意入队申请
	teamCmdRejectApply   int32 = 8  // 队长拒绝入队申请
	teamCmdClearApply    int32 = 9  // 清空入队申请列表
	teamCmdAutoAccept    int32 = 10 // 开启自动批准后触发的自动入队确认
	teamCmdDisband       int32 = 11 // 队长解散队伍
	teamCmdKick          int32 = 12 // 队长请离指定队员
	teamCmdAutoApplyOn   int32 = 13 // 开启自动批准入队申请
	teamCmdAutoApplyOff  int32 = 14 // 关闭自动批准入队申请
	teamCmdAutoInviteOn  int32 = 15 // 开启自动拒绝组队邀请
	teamCmdAutoInviteOff int32 = 16 // 关闭自动拒绝组队邀请
	teamCmdFollow        int32 = 17 // 启用跟随队长移动
	teamCmdUnfollow      int32 = 18 // 取消跟随队长移动
	teamCmdTransfer      int32 = 34 // 队长移交
	teamCmdNearbyInvite  int32 = 41 // 快捷邀请附近玩家
	teamCmdRecruit       int32 = 50 // 查询周围活跃队伍
	teamCmdRecruitPing   int32 = 52 // 队伍招募心跳或轮询上报
	teamCmdInviteByName  int32 = 53 // 按角色名发起组队邀请（聊天点击组队）
	teamCmdFollowMove    int32 = 54 // 同步跟随移动
	teamCmdReturn        int32 = 55 // 暂离归队
	teamCmdAway          int32 = 56 // 队员暂离

	teamPushLeave    int32 = 1  // 通知成员离队
	teamPushInvite   int32 = 2  // 推送组队邀请弹窗
	teamPushApply    int32 = 6  // 推送入队申请给队长
	teamPushDisband  int32 = 11 // 通知队伍解散
	teamPushKick     int32 = 12 // 通知成员被请离
	teamPushTransfer int32 = 34 // 通知队长已移交

	teamRosterJoin int8 = 0 // 追加新入队成员
	teamRosterFull int8 = 2 // 下发完整队伍成员名单

	maxTeamMembers      = 5
	maxTeamApplications = 6

	defaultTeamReconnectGrace = 10 * time.Minute
)

var (
	errAlreadyInTeam    = errors.New("already in team")
	errTargetInTeam     = errors.New("target already in team")
	errNotInTeam        = errors.New("not in team")
	errNotLeader        = errors.New("not leader")
	errTeamFull         = errors.New("team full")
	errNotMember        = errors.New("not a member")
	errInviteGone       = errors.New("invite expired")
	errApplyGone        = errors.New("apply expired")
	errTeamSelf         = errors.New("cannot team with self")
	errLeaderCannotAway = errors.New("leader cannot go away")
)

// teamReconnectRecord 记录组队掉线成员的原队伍归属，用于在保留期内重连自动归队
type teamReconnectRecord struct {
	teamID    int32
	wasLeader bool
	expiresAt time.Time
}

// TeamParty 在线队伍状态
type TeamParty struct {
	id         int32
	leaderID   int32
	members    []int32
	autoAccept bool
	away       map[int32]bool
}

// TeamHub 管理在线队伍、邀请、入队申请与掉线重连归队保留
type TeamHub struct {
	mu             sync.Mutex
	nextID         int32
	teams          map[int32]*TeamParty
	byChar         map[int32]int32
	invites        map[int32]int32
	apps           map[int32]map[int32]struct{}
	reconnects     map[int32]teamReconnectRecord
	reconnectGrace time.Duration
}

// e.Team 全局组队管理器

func NewTeamHub() *TeamHub {
	return &TeamHub{
		nextID:         1,
		teams:          make(map[int32]*TeamParty),
		byChar:         make(map[int32]int32),
		invites:        make(map[int32]int32),
		apps:           make(map[int32]map[int32]struct{}),
		reconnects:     make(map[int32]teamReconnectRecord),
		reconnectGrace: defaultTeamReconnectGrace,
	}
}

func (h *TeamHub) Reset() {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nextID = 1
	h.teams = make(map[int32]*TeamParty)
	h.byChar = make(map[int32]int32)
	h.invites = make(map[int32]int32)
	h.apps = make(map[int32]map[int32]struct{})
	h.reconnects = make(map[int32]teamReconnectRecord)
	h.reconnectGrace = defaultTeamReconnectGrace
}

// SetReconnectGraceForTest 设置掉线自动归队保留时长并返回恢复函数（测试用）
func (h *TeamHub) SetReconnectGraceForTest(d time.Duration) func() {
	if h == nil {
		return func() {}
	}
	h.mu.Lock()
	prev := h.reconnectGrace
	h.reconnectGrace = d
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		h.reconnectGrace = prev
		h.mu.Unlock()
	}
}

func (h *TeamHub) teamOfLocked(charID int32) *TeamParty {
	id, ok := h.byChar[charID]
	if !ok {
		return nil
	}
	return h.teams[id]
}

func (h *TeamHub) Members(charID int32) []int32 {
	if h == nil || charID <= 0 {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	team := h.teamOfLocked(charID)
	if team == nil {
		return nil
	}
	out := make([]int32, len(team.members))
	copy(out, team.members)
	return out
}

func (h *TeamHub) Leader(charID int32) int32 {
	if h == nil || charID <= 0 {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	team := h.teamOfLocked(charID)
	if team == nil {
		return 0
	}
	return team.leaderID
}

func (h *TeamHub) TeamID(charID int32) int32 {
	if h == nil || charID <= 0 {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	team := h.teamOfLocked(charID)
	if team == nil {
		return 0
	}
	return team.id
}

func (h *TeamHub) InTeam(charID int32) bool {
	return h.Leader(charID) != 0
}

func (h *TeamHub) IsAway(charID int32) bool {
	if h == nil || charID <= 0 {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	team := h.teamOfLocked(charID)
	if team == nil {
		return false
	}
	return team.away[charID]
}

// IsFollowingMember 判断角色是否处于组队跟随状态（在队内、非队长且未暂离）
func (h *TeamHub) IsFollowingMember(charID int32) bool {
	if h == nil || charID <= 0 {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	team := h.teamOfLocked(charID)
	return team != nil && team.leaderID != charID && !team.away[charID]
}

// Followers 返回指定队长下当前处于跟随状态的队员 ID 列表
func (h *TeamHub) Followers(leaderID int32) []int32 {
	if h == nil || leaderID <= 0 {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	team := h.teamOfLocked(leaderID)
	if team == nil || team.leaderID != leaderID {
		return nil
	}
	out := make([]int32, 0, len(team.members))
	for _, id := range team.members {
		if id == leaderID || team.away[id] {
			continue
		}
		out = append(out, id)
	}
	return out
}

func (h *TeamHub) snapshotCharState(charID int32) (teamID int32, leaderID int32, away bool) {
	if h == nil || charID <= 0 {
		return 0, 0, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	team := h.teamOfLocked(charID)
	if team == nil {
		return 0, 0, false
	}
	return team.id, team.leaderID, team.away[charID]
}

// Create 为指定角色创建单人队伍
func (h *TeamHub) Create(leaderID int32) (int32, []int32, error) {
	if h == nil || leaderID <= 0 {
		return 0, nil, errNotInTeam
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pruneExpiredReconnectsLocked(time.Now())
	if h.teamOfLocked(leaderID) != nil {
		return 0, nil, errAlreadyInTeam
	}
	team, members := h.createLocked(leaderID)
	return team.id, members, nil
}

func (h *TeamHub) createLocked(leaderID int32) (*TeamParty, []int32) {
	id := h.nextID
	h.nextID++
	team := &TeamParty{
		id:       id,
		leaderID: leaderID,
		members:  []int32{leaderID},
		away:     make(map[int32]bool),
	}
	h.teams[id] = team
	h.byChar[leaderID] = id
	delete(h.reconnects, leaderID)
	return team, []int32{leaderID}
}

// Invite 由队长邀请无队伍玩家，若发起方未建队则自动创建单人队伍
func (h *TeamHub) Invite(inviter, invitee int32) (teamID int32, created bool, err error) {
	if h == nil || inviter <= 0 || invitee <= 0 {
		return 0, false, errInviteGone
	}
	if inviter == invitee {
		return 0, false, errTeamSelf
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pruneExpiredReconnectsLocked(time.Now())

	if h.teamOfLocked(invitee) != nil {
		return 0, false, errTargetInTeam
	}
	team := h.teamOfLocked(inviter)
	if team == nil {
		team, _ = h.createLocked(inviter)
		created = true
	} else if team.leaderID != inviter {
		return 0, false, errNotLeader
	}
	if len(team.members) >= maxTeamMembers {
		return 0, false, errTeamFull
	}
	h.invites[invitee] = inviter
	return team.id, created, nil
}

// RejectInvite 拒绝并清除指定邀请人发来的邀请，返回原邀请人 ID
func (h *TeamHub) RejectInvite(invitee, inviter int32) int32 {
	if h == nil || invitee <= 0 {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	stored, ok := h.invites[invitee]
	if !ok {
		return 0
	}
	if inviter > 0 && stored != inviter {
		return 0
	}
	delete(h.invites, invitee)
	return stored
}

type teamJoinResult struct {
	teamID   int32
	leaderID int32
	joined   []int32
	existing []int32
	created  bool
}

// AcceptInvite 接受邀请并将受邀方编入队伍
func (h *TeamHub) AcceptInvite(invitee, inviter int32) (teamJoinResult, error) {
	var result teamJoinResult
	if h == nil || invitee <= 0 {
		return result, errInviteGone
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pruneExpiredReconnectsLocked(time.Now())

	stored, ok := h.invites[invitee]
	if !ok {
		return result, errInviteGone
	}
	if inviter > 0 && stored != inviter {
		return result, errInviteGone
	}
	delete(h.invites, invitee)

	if h.teamOfLocked(invitee) != nil {
		return result, errAlreadyInTeam
	}
	host := h.teamOfLocked(stored)
	if host == nil {
		host, _ = h.createLocked(stored)
		result.created = true
	} else if host.leaderID != stored {
		return result, errInviteGone
	}
	if len(host.members) >= maxTeamMembers {
		return result, errTeamFull
	}

	result.existing = append([]int32(nil), host.members...)
	host.members = append(host.members, invitee)
	h.byChar[invitee] = host.id
	delete(h.apps, invitee)
	delete(h.reconnects, invitee)
	result.teamID = host.id
	result.leaderID = host.leaderID
	result.joined = append([]int32(nil), host.members...)
	return result, nil
}

// Apply 提交入队申请，返回目标队伍队长 ID 及是否触发自动批准
func (h *TeamHub) Apply(applicant, target int32) (hostID int32, auto bool, err error) {
	if h == nil || applicant <= 0 || target <= 0 {
		return 0, false, errApplyGone
	}
	if applicant == target {
		return 0, false, errTeamSelf
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pruneExpiredReconnectsLocked(time.Now())

	if h.teamOfLocked(applicant) != nil {
		return 0, false, errAlreadyInTeam
	}
	team := h.teamOfLocked(target)
	if team != nil {
		if len(team.members) >= maxTeamMembers {
			return 0, false, errTeamFull
		}
		hostID = team.leaderID
		auto = team.autoAccept
	} else {
		hostID = target
	}

	pending := h.apps[hostID]
	if pending == nil {
		pending = make(map[int32]struct{})
		h.apps[hostID] = pending
	}
	if _, exists := pending[applicant]; exists {
		return hostID, auto, nil
	}
	if len(pending) >= maxTeamApplications {
		return 0, false, errTeamFull
	}
	pending[applicant] = struct{}{}
	return hostID, auto, nil
}

// RejectApply 队长拒绝指定玩家的入队申请
func (h *TeamHub) RejectApply(hostID, applicant int32) bool {
	if h == nil || hostID <= 0 || applicant <= 0 {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.consumeApplyLocked(hostID, applicant)
}

// AcceptApply 队长同意入队申请并将申请方编入队伍
func (h *TeamHub) AcceptApply(hostID, applicant int32) (teamJoinResult, error) {
	var result teamJoinResult
	if h == nil || hostID <= 0 || applicant <= 0 {
		return result, errApplyGone
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pruneExpiredReconnectsLocked(time.Now())

	if !h.consumeApplyLocked(hostID, applicant) {
		return result, errApplyGone
	}
	if h.teamOfLocked(applicant) != nil {
		return result, errTargetInTeam
	}
	host := h.teamOfLocked(hostID)
	if host == nil {
		host, _ = h.createLocked(hostID)
		result.created = true
	} else if host.leaderID != hostID {
		return result, errNotLeader
	}
	if len(host.members) >= maxTeamMembers {
		return result, errTeamFull
	}

	result.existing = append([]int32(nil), host.members...)
	host.members = append(host.members, applicant)
	h.byChar[applicant] = host.id
	delete(h.invites, applicant)
	delete(h.apps, applicant)
	delete(h.reconnects, applicant)
	result.teamID = host.id
	result.leaderID = host.leaderID
	result.joined = append([]int32(nil), host.members...)
	return result, nil
}

func (h *TeamHub) consumeApplyLocked(hostID, applicant int32) bool {
	pending := h.apps[hostID]
	if pending == nil {
		return false
	}
	if _, ok := pending[applicant]; !ok {
		return false
	}
	delete(pending, applicant)
	if len(pending) == 0 {
		delete(h.apps, hostID)
	}
	return true
}

func (h *TeamHub) clearInvitesFromLocked(inviterID int32) {
	for invitee, storedInviter := range h.invites {
		if storedInviter == inviterID {
			delete(h.invites, invitee)
		}
	}
}

// Kick 队长请离指定队员，返回剩余队员列表
func (h *TeamHub) Kick(leaderID, targetID int32) ([]int32, error) {
	if h == nil || leaderID <= 0 || targetID <= 0 {
		return nil, errNotInTeam
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	team := h.teamOfLocked(leaderID)
	if team == nil {
		return nil, errNotInTeam
	}
	if team.leaderID != leaderID {
		return nil, errNotLeader
	}
	if targetID == leaderID {
		return nil, errTeamSelf
	}
	if !h.removeMemberLocked(team, targetID) {
		return nil, errNotMember
	}
	return append([]int32(nil), team.members...), nil
}

// Disband 队长解散队伍并清理邀请与申请记录
func (h *TeamHub) Disband(leaderID int32) ([]int32, error) {
	if h == nil || leaderID <= 0 {
		return nil, errNotInTeam
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	team := h.teamOfLocked(leaderID)
	if team == nil {
		return nil, errNotInTeam
	}
	if team.leaderID != leaderID {
		return nil, errNotLeader
	}
	members := append([]int32(nil), team.members...)
	h.deleteTeamLocked(team)
	return members, nil
}

// Transfer 队长将职责移交给同队成员并置其于队首
func (h *TeamHub) Transfer(leaderID, targetID int32) ([]int32, error) {
	if h == nil || leaderID <= 0 || targetID <= 0 {
		return nil, errNotInTeam
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	team := h.teamOfLocked(leaderID)
	if team == nil {
		return nil, errNotInTeam
	}
	if team.leaderID != leaderID {
		return nil, errNotLeader
	}
	if targetID == leaderID {
		return nil, errTeamSelf
	}
	idx := -1
	for i, id := range team.members {
		if id == targetID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, errNotMember
	}

	team.members[0], team.members[idx] = team.members[idx], team.members[0]
	team.leaderID = targetID
	delete(team.away, targetID)
	delete(h.apps, leaderID)
	h.clearInvitesFromLocked(leaderID)
	return append([]int32(nil), team.members...), nil
}

// SetAutoAccept 设置是否自动批准入队申请
func (h *TeamHub) SetAutoAccept(leaderID int32, on bool) error {
	if h == nil || leaderID <= 0 {
		return errNotInTeam
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	team := h.teamOfLocked(leaderID)
	if team == nil {
		return errNotInTeam
	}
	if team.leaderID != leaderID {
		return errNotLeader
	}
	team.autoAccept = on
	return nil
}

// SetAway 更新队员暂离或归队状态（队长不可暂离）
func (h *TeamHub) SetAway(charID int32, away bool) error {
	if h == nil || charID <= 0 {
		return errNotInTeam
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	team := h.teamOfLocked(charID)
	if team == nil {
		return errNotInTeam
	}
	if away {
		if team.leaderID == charID {
			return errLeaderCannotAway
		}
		team.away[charID] = true
		return nil
	}
	delete(team.away, charID)
	return nil
}

// ClearApplies 清空指定角色的待处理入队申请
func (h *TeamHub) ClearApplies(hostID int32) {
	if h == nil || hostID <= 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.apps, hostID)
}

type teamLeaveResult struct {
	left      bool
	leaver    int32
	wasLeader bool
	disbanded bool
	newLeader int32
	remaining []int32
}

// Leave 处理主动离队，清空掉线归队记录；队长离开且有余员时自动顺延队长
func (h *TeamHub) Leave(charID int32) teamLeaveResult {
	return h.leaveInternal(charID, false, time.Time{})
}

// Disconnect 处理角色掉线离队；若原队伍仍有其他在线成员，则保留其原队伍归属供重连自动归队
func (h *TeamHub) Disconnect(charID int32, now time.Time) teamLeaveResult {
	if now.IsZero() {
		now = time.Now()
	}
	return h.leaveInternal(charID, true, now)
}

func (h *TeamHub) hasActiveReconnectForTeamLocked(teamID int32, now time.Time) bool {
	if teamID <= 0 {
		return false
	}
	for _, rec := range h.reconnects {
		if rec.teamID == teamID && !now.After(rec.expiresAt) {
			return true
		}
	}
	return false
}

func (h *TeamHub) pruneExpiredReconnectsLocked(now time.Time) {
	if now.IsZero() {
		now = time.Now()
	}
	for cid, rec := range h.reconnects {
		if now.After(rec.expiresAt) {
			delete(h.reconnects, cid)
		}
	}
	for tid, team := range h.teams {
		if team == nil {
			delete(h.teams, tid)
			continue
		}
		if len(team.members) == 0 && !h.hasActiveReconnectForTeamLocked(tid, now) {
			delete(h.apps, team.leaderID)
			delete(h.teams, tid)
		}
	}
}

func (h *TeamHub) leaveInternal(charID int32, saveReconnect bool, now time.Time) teamLeaveResult {
	var result teamLeaveResult
	if h == nil || charID <= 0 {
		return result
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	if !now.IsZero() {
		h.pruneExpiredReconnectsLocked(now)
	}

	delete(h.invites, charID)
	h.clearInvitesFromLocked(charID)
	delete(h.apps, charID)
	for host, pending := range h.apps {
		delete(pending, charID)
		if len(pending) == 0 {
			delete(h.apps, host)
		}
	}
	if !saveReconnect {
		delete(h.reconnects, charID)
	}

	team := h.teamOfLocked(charID)
	if team == nil {
		return result
	}
	teamID := team.id
	result.left = true
	result.leaver = charID
	result.wasLeader = team.leaderID == charID
	h.removeMemberLocked(team, charID)
	if len(team.members) == 0 {
		if saveReconnect && h.hasActiveReconnectForTeamLocked(teamID, now) {
			grace := h.reconnectGrace
			if grace <= 0 {
				grace = defaultTeamReconnectGrace
			}
			team.leaderID = 0
			team.members = nil
			if h.reconnects == nil {
				h.reconnects = make(map[int32]teamReconnectRecord)
			}
			h.reconnects[charID] = teamReconnectRecord{
				teamID:    teamID,
				wasLeader: result.wasLeader,
				expiresAt: now.Add(grace),
			}
			return result
		}
		result.disbanded = true
		h.deleteTeamLocked(team)
		return result
	}
	result.newLeader = team.leaderID
	if result.wasLeader {
		delete(team.away, team.leaderID)
	}
	result.remaining = append([]int32(nil), team.members...)
	if saveReconnect {
		grace := h.reconnectGrace
		if grace <= 0 {
			grace = defaultTeamReconnectGrace
		}
		if h.reconnects == nil {
			h.reconnects = make(map[int32]teamReconnectRecord)
		}
		h.reconnects[charID] = teamReconnectRecord{
			teamID:    teamID,
			wasLeader: result.wasLeader,
			expiresAt: now.Add(grace),
		}
	}
	return result
}

// PeekReconnectTarget 查询掉线角色是否仍有可自动归队的原队伍及当前队长 ID
func (h *TeamHub) PeekReconnectTarget(charID int32, now time.Time) (teamID int32, leaderID int32, ok bool) {
	if h == nil || charID <= 0 {
		return 0, 0, false
	}
	if now.IsZero() {
		now = time.Now()
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	h.pruneExpiredReconnectsLocked(now)

	rec, exists := h.reconnects[charID]
	if !exists {
		return 0, 0, false
	}
	if h.teamOfLocked(charID) != nil || now.After(rec.expiresAt) {
		delete(h.reconnects, charID)
		return 0, 0, false
	}
	team, teamExists := h.teams[rec.teamID]
	if !teamExists || team == nil || len(team.members) >= maxTeamMembers {
		delete(h.reconnects, charID)
		return 0, 0, false
	}
	return team.id, team.leaderID, true
}

// ConsumeReconnect 消费掉线归队记录并将角色重新编入原队伍（自动进入跟随状态；若全员均已短暂掉线则以首位回归者重建队长）
func (h *TeamHub) ConsumeReconnect(charID int32, now time.Time) (teamJoinResult, bool) {
	var result teamJoinResult
	if h == nil || charID <= 0 {
		return result, false
	}
	if now.IsZero() {
		now = time.Now()
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	h.pruneExpiredReconnectsLocked(now)

	rec, exists := h.reconnects[charID]
	if !exists {
		return result, false
	}
	delete(h.reconnects, charID)

	if h.teamOfLocked(charID) != nil || now.After(rec.expiresAt) {
		return result, false
	}
	team, teamExists := h.teams[rec.teamID]
	if !teamExists || team == nil || len(team.members) >= maxTeamMembers {
		return result, false
	}

	if len(team.members) == 0 {
		team.members = []int32{charID}
		team.leaderID = charID
		result.created = true
	} else {
		result.existing = append([]int32(nil), team.members...)
		team.members = append(team.members, charID)
	}
	h.byChar[charID] = team.id
	delete(team.away, charID)
	delete(h.invites, charID)
	delete(h.apps, charID)
	result.teamID = team.id
	result.leaderID = team.leaderID
	result.joined = append([]int32(nil), team.members...)
	return result, true
}

func (h *TeamHub) removeMemberLocked(team *TeamParty, charID int32) bool {
	idx := -1
	for i, id := range team.members {
		if id == charID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	team.members = append(team.members[:idx], team.members[idx+1:]...)
	delete(h.byChar, charID)
	delete(team.away, charID)
	delete(h.invites, charID)
	delete(h.reconnects, charID)
	h.clearInvitesFromLocked(charID)
	if team.leaderID == charID && len(team.members) > 0 {
		team.leaderID = team.members[0]
		delete(team.away, team.leaderID)
	}
	return true
}

func (h *TeamHub) deleteTeamLocked(team *TeamParty) {
	for _, id := range team.members {
		delete(h.byChar, id)
		delete(h.invites, id)
		h.clearInvitesFromLocked(id)
		delete(h.apps, id)
	}
	for cid, rec := range h.reconnects {
		if rec.teamID == team.id {
			delete(h.reconnects, cid)
		}
	}
	delete(h.teams, team.id)
	delete(h.apps, team.leaderID)
}

func (e *Env[S]) syncMembersTeamInfo(memberIDs ...int32) {
	for _, charID := range memberIDs {
		if charID <= 0 {
			continue
		}
		teamID, leaderID, away := e.Team.snapshotCharState(charID)
		sess, ok := e.Scene.GetSession(charID)
		if !ok || sess.IsNil() || sess.IsClosed() {
			continue
		}
		sess.SessionLock()
		if p := sess.Player(); p != nil {
			p.Lock()
			p.Team = player.TeamInfo{
				TeamID:      int64(teamID),
				IsLeader:    teamID > 0 && leaderID == charID,
				LeaderID:    leaderID,
				IsFollowing: teamID > 0 && leaderID != charID && !away,
			}
			p.Unlock()
		}
		sess.SessionUnlock()
		e.syncSelfStatusFlags(charID)
	}
}

func (e *Env[S]) teamSessionSnapshot(charID int32) (sess S, snap ScenePlayerSnapshot, hp, maxHP, mp, maxMP int32, gender int8, ok bool) {
	if charID <= 0 {
		var zero S
		return zero, ScenePlayerSnapshot{}, 0, 0, 0, 0, 0, false
	}
	sess, found := e.Scene.GetSession(charID)
	if !found || sess.IsNil() || sess.IsClosed() {
		var zero S
		return zero, ScenePlayerSnapshot{}, 0, 0, 0, 0, 0, false
	}
	sess.SessionLock()
	defer sess.SessionUnlock()
	if !sess.IsInWorld() || sess.Player() == nil {
		var zero S
		return zero, ScenePlayerSnapshot{}, 0, 0, 0, 0, 0, false
	}
	snap, hasSnap := e.snapshotFromPlayer(sess)
	if !hasSnap {
		var zero S
		return zero, ScenePlayerSnapshot{}, 0, 0, 0, 0, 0, false
	}
	return sess, snap, sess.Player().HP, sess.Player().TotalStats.MaxHP, sess.Player().MP, sess.Player().TotalStats.MaxMP, sess.Player().Gender, true
}

// handleTeamPacket 处理组队指令（OpCode 1023）
func (e *Env[S]) handleTeamPacket(s S, pkt *protocol.Packet) {
	if s.IsNil() || pkt == nil || len(pkt.Elements) < 1 {
		return
	}
	subCmdVal, ok := pkt.GetInteger(0)
	if !ok {
		return
	}
	subCmd := int32(subCmdVal)

	s.SessionLock()
	if s.IsClosed() || !s.IsInWorld() || s.Player() == nil {
		s.SessionUnlock()
		return
	}
	selfID := s.Player().CharID
	selfName := s.Player().Name
	selfMapID := s.Player().MapID
	if mid := s.SceneMapID(); mid > 0 {
		selfMapID = mid
	}
	s.SessionUnlock()

	var targetID int32
	if len(pkt.Elements) >= 2 {
		if targetVal, ok := pkt.GetInteger(1); ok {
			targetID = int32(targetVal)
		}
	}

	switch subCmd {
	case teamCmdCreate:
		e.handleTeamCreate(s, selfID)
	case teamCmdLeave:
		e.broadcastTeamLeave(s, selfID, selfName)
	case teamCmdInvite, teamCmdNearbyInvite:
		e.handleTeamInvite(s, selfID, targetID)
	case teamCmdInviteByName:
		targetName, _ := pkt.GetString(2)
		e.handleTeamInviteByName(s, selfID, targetName)
	case teamCmdAcceptInvite:
		e.handleTeamAcceptInvite(s, selfID, targetID)
	case teamCmdRejectInvite, teamCmdAutoReject:
		e.handleTeamRejectInvite(s, selfID, targetID)
	case teamCmdApply:
		e.handleTeamApply(s, selfID, targetID)
	case teamCmdAcceptApply, teamCmdAutoAccept:
		e.handleTeamAcceptApply(s, selfID, targetID)
	case teamCmdRejectApply:
		e.handleTeamRejectApply(s, selfID, targetID)
	case teamCmdClearApply:
		e.Team.ClearApplies(selfID)
	case teamCmdDisband:
		e.handleTeamDisband(s, selfID)
	case teamCmdKick:
		e.handleTeamKick(s, selfID, targetID)
	case teamCmdAutoApplyOn:
		e.setTeamAutoAccept(s, selfID, true)
	case teamCmdAutoApplyOff:
		e.setTeamAutoAccept(s, selfID, false)
	case teamCmdTransfer:
		e.handleTeamTransfer(s, selfID, targetID)
	case teamCmdAway:
		e.handleTeamAway(s, selfID, true)
	case teamCmdReturn:
		e.handleTeamAway(s, selfID, false)
	case teamCmdFollow:
		e.enableTeamFollow(selfID)
	case teamCmdUnfollow:
		e.disableTeamFollow(selfID)
	case teamCmdRecruit:
		e.handleTeamRecruit(s, selfID, selfMapID)
	case teamCmdAutoInviteOn, teamCmdAutoInviteOff, teamCmdFollowMove, teamCmdRecruitPing:
		return
	default:
		return
	}
}

func (e *Env[S]) handleTeamCreate(s S, selfID int32) {
	_, members, err := e.Team.Create(selfID)
	if err != nil {
		e.SendFloatingNotice(s, teamErrorMessage(err))
		return
	}
	e.syncMembersTeamInfo(members...)
	e.sendTeamRoster(selfID, members)
	e.refreshTeamAppearances(members)
}

func (e *Env[S]) handleTeamInviteByName(s S, selfID int32, targetName string) {
	targetName = strings.TrimSpace(targetName)
	if targetName == "" {
		e.SendFloatingNotice(s, "目标不存在！")
		return
	}
	entry, found := e.Scene.FindEntryByName(targetName)
	if !found || entry.session.IsNil() || entry.session.IsClosed() {
		e.SendFloatingNotice(s, "对方不在线")
		return
	}
	e.handleTeamInvite(s, selfID, entry.snapshot.CharID)
}

func (e *Env[S]) handleTeamInvite(s S, selfID, targetID int32) {
	if targetID <= 0 {
		e.SendFloatingNotice(s, "目标不存在！")
		return
	}
	if targetID == selfID {
		e.SendFloatingNotice(s, "您现在操作的是自己！")
		return
	}
	targetSess, _, _, _, _, _, _, targetOnline := e.teamSessionSnapshot(targetID)
	if !targetOnline {
		e.SendFloatingNotice(s, "对方不在线")
		return
	}
	if e.rejectIfTeamBlocked(s, selfID, targetSess, targetID) {
		return
	}

	_, selfSnap, _, _, _, _, selfGender, selfOK := e.teamSessionSnapshot(selfID)
	if !selfOK {
		return
	}

	_, created, err := e.Team.Invite(selfID, targetID)
	if err != nil {
		e.SendFloatingNotice(s, teamErrorMessage(err))
		return
	}
	if created {
		e.syncMembersTeamInfo(selfID)
		e.sendTeamRoster(selfID, []int32{selfID})
		e.refreshTeamAppearances([]int32{selfID})
	}

	invitePkt := newTeamInvitePacket(selfSnap, selfGender)
	if targetSess.IsClosed() || targetSess.SendPacket(invitePkt) != nil {
		e.SendFloatingNotice(s, "对方不在线")
		return
	}
	e.SendFloatingNotice(s, "组队邀请已发送。")
}

func (e *Env[S]) handleTeamAcceptInvite(s S, selfID, inviterID int32) {
	result, err := e.Team.AcceptInvite(selfID, inviterID)
	if err != nil {
		e.SendFloatingNotice(s, teamErrorMessage(err))
		return
	}
	e.pushTeamJoin(result, selfID)
}

func (e *Env[S]) handleTeamRejectInvite(s S, selfID, inviterID int32) {
	inviter := e.Team.RejectInvite(selfID, inviterID)
	if inviter <= 0 {
		return
	}
	if inviterSess, ok := e.Scene.GetSession(inviter); ok && !inviterSess.IsClosed() {
		e.SendFloatingNotice(inviterSess, "对方拒绝了您的邀请")
	}
}

func (e *Env[S]) handleTeamApply(s S, selfID, targetID int32) {
	if targetID <= 0 {
		e.SendFloatingNotice(s, "目标不存在！")
		return
	}
	if targetID == selfID {
		e.SendFloatingNotice(s, "您现在操作的是自己！")
		return
	}
	targetSess, _, _, _, _, _, _, targetOnline := e.teamSessionSnapshot(targetID)
	if !targetOnline {
		e.SendFloatingNotice(s, "对方不在线")
		return
	}
	if e.rejectIfTeamBlocked(s, selfID, targetSess, targetID) {
		return
	}

	hostID, auto, err := e.Team.Apply(selfID, targetID)
	if err != nil {
		e.SendFloatingNotice(s, teamErrorMessage(err))
		return
	}
	if auto {
		result, acceptErr := e.Team.AcceptApply(hostID, selfID)
		if acceptErr != nil {
			e.SendFloatingNotice(s, teamErrorMessage(acceptErr))
			return
		}
		e.pushTeamJoin(result, selfID)
		return
	}

	_, selfSnap, _, _, _, _, selfGender, selfOK := e.teamSessionSnapshot(selfID)
	if !selfOK {
		return
	}
	hostSess, ok := e.Scene.GetSession(hostID)
	if !ok || hostSess.IsClosed() || hostSess.SendPacket(newTeamApplyPacket(selfSnap, selfGender)) != nil {
		e.SendFloatingNotice(s, "对方不在线")
		return
	}
	e.SendFloatingNotice(s, "入队申请已发送。")
}

func (e *Env[S]) handleTeamAcceptApply(s S, selfID, applicantID int32) {
	if applicantID <= 0 {
		e.SendFloatingNotice(s, "目标不存在！")
		return
	}
	if _, _, _, _, _, _, _, online := e.teamSessionSnapshot(applicantID); !online {
		e.Team.RejectApply(selfID, applicantID)
		e.SendFloatingNotice(s, "对方不在线")
		return
	}
	result, err := e.Team.AcceptApply(selfID, applicantID)
	if err != nil {
		e.SendFloatingNotice(s, teamErrorMessage(err))
		return
	}
	e.pushTeamJoin(result, applicantID)
}

func (e *Env[S]) handleTeamRejectApply(s S, selfID, applicantID int32) {
	if !e.Team.RejectApply(selfID, applicantID) {
		return
	}
	if appSess, ok := e.Scene.GetSession(applicantID); ok && !appSess.IsClosed() {
		e.SendFloatingNotice(appSess, "对方拒绝了您的申请")
	}
}

func (e *Env[S]) handleTeamKick(s S, selfID, targetID int32) {
	remaining, err := e.Team.Kick(selfID, targetID)
	if err != nil {
		e.SendFloatingNotice(s, teamErrorMessage(err))
		return
	}
	affected := make([]int32, 0, 1+len(remaining))
	affected = append(affected, targetID)
	affected = append(affected, remaining...)
	e.syncMembersTeamInfo(affected...)

	kickPkt := newTeamControlPacket(teamPushKick, targetID)
	for _, id := range affected {
		if dst, ok := e.Scene.GetSession(id); ok && !dst.IsClosed() {
			_ = dst.SendPacket(kickPkt)
		}
	}
	if kickedSess, ok := e.Scene.GetSession(targetID); ok && !kickedSess.IsClosed() {
		e.SendFloatingNotice(kickedSess, "您被请离了队伍")
	}
	e.refreshTeamAppearances(affected)
	e.notifyTeamMembershipChanged([]int32{targetID}, remaining, false)
}

func (e *Env[S]) handleTeamDisband(s S, selfID int32) {
	members, err := e.Team.Disband(selfID)
	if err != nil {
		e.SendFloatingNotice(s, teamErrorMessage(err))
		return
	}
	e.syncMembersTeamInfo(members...)

	disbandPkt := newTeamControlPacket(teamPushDisband, selfID)
	for _, id := range members {
		if dst, ok := e.Scene.GetSession(id); ok && !dst.IsClosed() {
			_ = dst.SendPacket(disbandPkt)
		}
	}
	e.refreshTeamAppearances(members)
	e.notifyTeamMembershipChanged(nil, members, true)
}

func (e *Env[S]) handleTeamTransfer(s S, selfID, targetID int32) {
	members, err := e.Team.Transfer(selfID, targetID)
	if err != nil {
		e.SendFloatingNotice(s, teamErrorMessage(err))
		return
	}
	e.syncMembersTeamInfo(members...)

	transferPkt := newTeamControlPacket(teamPushTransfer, targetID)
	for _, id := range members {
		if dst, ok := e.Scene.GetSession(id); ok && !dst.IsClosed() {
			_ = dst.SendPacket(transferPkt)
		}
	}
	e.refreshTeamAppearances(members)
}

func (e *Env[S]) setTeamAutoAccept(s S, selfID int32, on bool) {
	if err := e.Team.SetAutoAccept(selfID, on); err != nil {
		e.SendFloatingNotice(s, teamErrorMessage(err))
	}
}

func (e *Env[S]) handleTeamAway(s S, selfID int32, away bool) {
	if err := e.Team.SetAway(selfID, away); err != nil {
		e.SendFloatingNotice(s, teamErrorMessage(err))
		return
	}
	e.syncMembersTeamInfo(selfID)
	if away {
		e.disableTeamFollow(selfID)
		return
	}

	leaderID := e.Team.Leader(selfID)
	if leaderSnap, ok := e.Scene.GetSnapshot(leaderID); ok {
		selfSess, selfSnap, _, _, _, _, _, selfOK := e.teamSessionSnapshot(selfID)
		if selfOK && selfSnap.MapID == leaderSnap.MapID {
			e.snapTeamFollower(selfSess, selfID, selfSnap.MapID, leaderSnap.X, leaderSnap.Y, true)
		}
	}
	e.enableTeamFollow(selfID)
}

func (e *Env[S]) handleTeamRecruit(s S, selfID, mapID int32) {
	if e.Team.InTeam(selfID) {
		e.SendFloatingNotice(s, "您已经有队伍了")
		return
	}
	nearbyLeaders := 0
	for _, other := range e.Scene.ListOtherPlayers(mapID, selfID) {
		if e.Team.Leader(other.CharID) == other.CharID {
			nearbyLeaders++
		}
	}
	if nearbyLeaders == 0 {
		e.SendFloatingNotice(s, "当前场景暂无其他队伍。")
		return
	}
	e.SendFloatingNotice(s, fmt.Sprintf("当前场景共有 %d 支队伍正在历练。", nearbyLeaders))
}

func (e *Env[S]) broadcastTeamLeave(s S, charID int32, charName string) {
	e.finishTeamDeparture(e.Team.Leave(charID), charID, charName, false)
}

func (e *Env[S]) handleTeamDisconnect(s S, charID int32, charName string) {
	e.finishTeamDeparture(e.Team.Disconnect(charID, time.Now()), charID, charName, true)
}

func (e *Env[S]) finishTeamDeparture(result teamLeaveResult, charID int32, charName string, isDisconnect bool) {
	if !result.left {
		return
	}
	affected := make([]int32, 0, 1+len(result.remaining))
	affected = append(affected, charID)
	affected = append(affected, result.remaining...)
	e.syncMembersTeamInfo(affected...)

	if result.wasLeader && !result.disbanded && result.newLeader > 0 {
		transferPkt := newTeamControlPacket(teamPushTransfer, result.newLeader)
		for _, id := range result.remaining {
			if dst, ok := e.Scene.GetSession(id); ok && !dst.IsClosed() {
				_ = dst.SendPacket(transferPkt)
			}
		}
	}

	if charName == "" {
		if snap, ok := e.Scene.GetSnapshot(charID); ok {
			charName = snap.Name
		}
	}
	leavePkt := newTeamControlPacket(teamPushLeave, charID).AddString(charName)
	for _, id := range affected {
		if dst, ok := e.Scene.GetSession(id); ok && !dst.IsClosed() {
			_ = dst.SendPacket(leavePkt)
		}
	}
	if isDisconnect && !result.disbanded && len(result.remaining) > 0 && charName != "" {
		notice := fmt.Sprintf("队员【%s】已掉线，10分钟内重新上线将自动归队。", charName)
		if result.wasLeader {
			notice = fmt.Sprintf("原队长【%s】已掉线，队长已自动移交，10分钟内重新上线将自动归队。", charName)
		}
		for _, id := range result.remaining {
			if dst, ok := e.Scene.GetSession(id); ok && !dst.IsClosed() {
				dst.SendSystemNotice(notice)
			}
		}
	}
	e.refreshTeamAppearances(affected)
	e.notifyTeamMembershipChanged([]int32{charID}, result.remaining, result.disbanded)
}

func (e *Env[S]) syncReconnectMapWithLeader(s S, charID, leaderID int32) {
	if s.IsNil() || s.IsClosed() || charID <= 0 || leaderID <= 0 || leaderID == charID {
		return
	}
	leaderSnap, hasLeader := e.Scene.GetSnapshot(leaderID)
	selfSnap, hasSelf := e.Scene.GetSnapshot(charID)
	if !hasLeader || !hasSelf || leaderSnap.MapID <= 0 {
		return
	}
	if leaderSnap.MapID != selfSnap.MapID {
		s.SessionLock()
		if !s.IsClosed() && s.IsInWorld() && s.Player() != nil && !s.InBattle() && !s.IsSpectatingLocked() {
			s.SwitchMap(leaderSnap.MapID, leaderSnap.X, leaderSnap.Y)
		}
		s.SessionUnlock()
		return
	}
	if selfSnap.X != leaderSnap.X || selfSnap.Y != leaderSnap.Y {
		e.snapTeamFollower(s, charID, selfSnap.MapID, leaderSnap.X, leaderSnap.Y, true)
	}
}

// tryReconnectTeam 尝试在角色重新上线后自动恢复原队伍并开启跟随
func (e *Env[S]) tryReconnectTeam(s S, charID int32, charName string) bool {
	result, ok := e.Team.ConsumeReconnect(charID, time.Now())
	if !ok {
		return false
	}
	e.syncReconnectMapWithLeader(s, charID, result.leaderID)
	e.pushTeamJoinInternal(result, charID, true)
	if !s.IsNil() && !s.IsClosed() {
		if len(result.existing) == 0 {
			e.SendFloatingNotice(s, "已恢复原队伍，等待队友重新上线归队。")
			s.SendSystemNotice("已恢复原队伍，等待队友重新上线归队。")
		} else {
			e.SendFloatingNotice(s, "已自动归队，继续跟随队长行动。")
			s.SendSystemNotice("已自动归队，继续跟随队长行动。")
		}
	}
	if charName != "" && len(result.existing) > 0 {
		rejoinMsg := fmt.Sprintf("队员【%s】已重新上线并自动归队。", charName)
		for _, id := range result.existing {
			if id == charID {
				continue
			}
			if dst, found := e.Scene.GetSession(id); found && !dst.IsClosed() {
				dst.SendSystemNotice(rejoinMsg)
			}
		}
	}
	return true
}

// syncExistingTeamOnLogin 在角色登录进图时若服务端仍保留其队伍关系，则同步坐标、状态位与最新名单
func (e *Env[S]) syncExistingTeamOnLogin(s S, charID int32) bool {
	if s.IsNil() || s.IsClosed() || charID <= 0 {
		return false
	}
	members := e.Team.Members(charID)
	if len(members) == 0 {
		return false
	}
	leaderID := e.Team.Leader(charID)
	e.syncReconnectMapWithLeader(s, charID, leaderID)
	e.syncMembersTeamInfo(charID)
	if dst, ok := e.Scene.GetSession(charID); ok && !dst.IsClosed() {
		_ = dst.SendPacket(newTeamControlPacket(teamPushDisband, charID))
	}
	e.sendTeamRoster(charID, members)
	e.enableTeamFollow(charID)
	e.refreshTeamAppearances(members)
	return true
}

// resyncTeamState 在客户端地图加载完成后同步自身组队状态位与跟随标记
func (e *Env[S]) resyncTeamState(charID int32) {
	if charID <= 0 {
		return
	}
	members := e.Team.Members(charID)
	if len(members) == 0 {
		return
	}
	e.syncSelfStatusFlags(charID)
	e.enableTeamFollow(charID)
}

func (e *Env[S]) rejectIfTeamBlocked(s S, selfID int32, targetSess S, targetID int32) bool {
	if !targetSess.IsNil() && e.hasBlockedChar(targetSess, selfID) {
		e.SendFloatingNotice(s, "对方不在线")
		return true
	}
	if e.hasBlockedChar(s, targetID) {
		e.SendFloatingNotice(s, "目标不存在！")
		return true
	}
	return false
}

func (e *Env[S]) pushTeamJoin(result teamJoinResult, newcomer int32) {
	e.pushTeamJoinInternal(result, newcomer, false)
}

func (e *Env[S]) pushTeamJoinInternal(result teamJoinResult, newcomer int32, resetNewcomerRoster bool) {
	e.syncMembersTeamInfo(result.joined...)
	if resetNewcomerRoster {
		// 先静默清空客户端残留的旧队伍列表，避免同会话重登时 1026 SubCmd 2 重复追加队员
		if dst, ok := e.Scene.GetSession(newcomer); ok && !dst.IsClosed() {
			_ = dst.SendPacket(newTeamControlPacket(teamPushDisband, newcomer))
		}
	}
	e.sendTeamRoster(newcomer, result.joined)

	if result.created {
		for _, id := range result.existing {
			if id != newcomer {
				e.sendTeamRoster(id, result.joined)
			}
		}
	} else if joinPkt := e.newTeamJoinPacket(newcomer); joinPkt != nil {
		for _, id := range result.existing {
			if id == newcomer {
				continue
			}
			if dst, ok := e.Scene.GetSession(id); ok && !dst.IsClosed() {
				_ = dst.SendPacket(joinPkt)
			}
		}
	}

	e.enableTeamFollow(newcomer)
	e.refreshTeamAppearances(result.joined)
}

func (e *Env[S]) sendTeamRoster(toCharID int32, members []int32) {
	if toCharID <= 0 {
		return
	}
	pkt := e.newTeamRosterPacket(members)
	if pkt == nil {
		return
	}
	if dst, ok := e.Scene.GetSession(toCharID); ok && !dst.IsClosed() {
		_ = dst.SendPacket(pkt)
	}
}

func (e *Env[S]) refreshTeamAppearances(memberIDs []int32) {
	for _, id := range memberIDs {
		_, snap, _, _, _, _, _, ok := e.teamSessionSnapshot(id)
		if !ok {
			continue
		}
		pkt := e.newOtherPlayerAppearancePacket(snap)
		for _, peer := range e.Scene.ListOtherSessions(snap.MapID, id) {
			if !peer.IsClosed() {
				_ = peer.SendPacket(pkt)
			}
		}
	}
}

func (e *Env[S]) enableTeamFollow(charID int32) {
	leaderID := e.Team.Leader(charID)
	if leaderID == 0 || leaderID == charID || e.Team.IsAway(charID) {
		return
	}
	if dst, ok := e.Scene.GetSession(charID); ok && !dst.IsClosed() {
		_ = dst.SendPacket(newTeamControlPacket(teamCmdFollow, leaderID))
	}
}

func (e *Env[S]) disableTeamFollow(charID int32) {
	leaderID := e.Team.Leader(charID)
	if leaderID == 0 {
		leaderID = charID
	}
	if dst, ok := e.Scene.GetSession(charID); ok && !dst.IsClosed() {
		_ = dst.SendPacket(newTeamControlPacket(teamCmdUnfollow, leaderID))
	}
}

func (e *Env[S]) broadcastTeamVitals(s S, charID int32, pkt *protocol.Packet) {
	if pkt == nil || charID <= 0 {
		return
	}
	for _, id := range e.Team.Members(charID) {
		if id == charID {
			continue
		}
		if dst, ok := e.Scene.GetSession(id); ok && !dst.IsClosed() {
			_ = dst.SendPacket(pkt)
		}
	}
}

func (e *Env[S]) snapTeamFollower(member S, memberID, mapID int32, x, y int16, snapSelf bool) (prevX, prevY int16, moved bool) {
	if member.IsNil() || member.IsClosed() {
		return 0, 0, false
	}
	member.SessionLock()
	if member.IsClosed() || !member.IsInWorld() || member.Player() == nil ||
		member.InBattle() || member.IsSpectatingLocked() || member.Player().MapID != mapID {
		member.SessionUnlock()
		return 0, 0, false
	}
	prevX, prevY = member.Player().X, member.Player().Y
	member.Player().X = x
	member.Player().Y = y
	member.SessionUnlock()

	e.Scene.UpdatePosition(memberID, mapID, x, y)
	mode := int8(0)
	if snapSelf {
		mode = 3
	}
	movePkt := newPlayerPlacementPacket(memberID, x, y, mapID, mode)
	if frame, err := protocol.EncodeFrame(movePkt); err == nil {
		for _, peer := range e.Scene.ListOtherPlayers(mapID, memberID) {
			if peer.CharID == memberID || (!withinSceneAOI(x, y, peer.X, peer.Y) && !withinSceneAOI(prevX, prevY, peer.X, peer.Y)) {
				continue
			}
			if sess, ok := e.Scene.GetSession(peer.CharID); ok && !sess.IsNil() && !sess.IsClosed() {
				_ = sess.SendEncodedFrame(frame)
			}
		}
		if snapSelf {
			_ = member.SendEncodedFrame(frame)
		}
	}
	return prevX, prevY, true
}

func (e *Env[S]) leadTeamFollow(s S, leaderID, mapID int32, oldX, oldY, newX, newY int16) {
	if s.IsNil() || leaderID <= 0 || e.Team.Leader(leaderID) != leaderID {
		return
	}
	followers := e.Team.Followers(leaderID)
	if len(followers) == 0 {
		return
	}

	type followerTarget struct {
		id   int32
		sess S
	}
	active := make([]followerTarget, 0, len(followers))
	activeIDs := make([]int32, 0, len(followers))
	for _, id := range followers {
		sess, ok := e.Scene.GetSession(id)
		if !ok || sess.IsNil() || sess.IsClosed() {
			continue
		}
		sess.SessionLock()
		eligible := !sess.IsClosed() && sess.IsInWorld() && sess.Player() != nil &&
			!sess.InBattle() && !sess.IsSpectatingLocked() && sess.Player().MapID == mapID
		sess.SessionUnlock()
		if !eligible {
			continue
		}
		active = append(active, followerTarget{id: id, sess: sess})
		activeIDs = append(activeIDs, id)
	}
	if len(active) == 0 {
		return
	}

	followPkt := newTeamFollowMovePacket(leaderID, 0, newX, newY, activeIDs)
	chainX, chainY := oldX, oldY
	for _, f := range active {
		prevX, prevY, ok := e.snapTeamFollower(f.sess, f.id, mapID, chainX, chainY, false)
		if !ok {
			continue
		}
		_ = f.sess.SendPacket(followPkt)
		chainX, chainY = prevX, prevY
	}
}

func (e *Env[S]) leadTeamThroughPortal(s S, leaderID, targetMapID int32, targetX, targetY int16) {
	if s.IsNil() || leaderID <= 0 || e.Team.Leader(leaderID) != leaderID {
		return
	}
	for _, memberID := range e.Team.Followers(leaderID) {
		member, ok := e.Scene.GetSession(memberID)
		if !ok || member.IsNil() || member.IsClosed() {
			continue
		}
		member.SessionLock()
		switched := false
		if !member.IsClosed() && member.IsInWorld() && member.Player() != nil &&
			!member.InBattle() && !member.IsSpectatingLocked() {
			switched = member.SwitchMap(targetMapID, targetX, targetY)
		}
		member.SessionUnlock()
		if switched {
			e.enableTeamFollow(memberID)
		}
	}
}

func (e *Env[S]) newTeamRosterPacket(members []int32) *protocol.Packet {
	if len(members) == 0 {
		return nil
	}
	if len(members) > maxTeamMembers {
		members = members[:maxTeamMembers]
	}
	pkt := protocol.NewPacket(protocol.OpTeamRoster).AddByte(teamRosterFull).AddByte(int8(len(members)))
	for _, id := range members {
		e.appendTeamMember(pkt, id)
	}
	return pkt
}

func (e *Env[S]) newTeamJoinPacket(charID int32) *protocol.Packet {
	if charID <= 0 {
		return nil
	}
	pkt := protocol.NewPacket(protocol.OpTeamRoster).AddByte(teamRosterJoin).AddByte(1)
	e.appendTeamMember(pkt, charID)
	return pkt
}

func (e *Env[S]) appendTeamMember(pkt *protocol.Packet, charID int32) {
	_, snap, hp, maxHP, mp, maxMP, _, ok := e.teamSessionSnapshot(charID)
	name := ""
	var sect, level int16 = 1, 1
	if ok {
		name = snap.Name
		charID = snap.CharID
		sect = int16(snap.SectCode)
		if sect <= 0 || sect > 8 {
			sect = 1
		}
		level = int16(snap.Level)
		if level < 1 {
			level = 1
		}
	}
	pkt.AddString(name).
		AddInt(charID).
		AddInt(maxHP).
		AddInt(hp).
		AddShort(sect).
		AddShort(level).
		AddInt(mp).
		AddInt(maxMP)
}

func newTeamRequestPacket(subCmd int16, from ScenePlayerSnapshot, gender int8, trailingZero bool) *protocol.Packet {
	level := int16(from.Level)
	if level < 1 {
		level = 1
	}
	sectCode := from.SectCode
	if sectCode <= 0 || sectCode > 8 {
		sectCode = 1
	}
	pkt := protocol.NewPacket(protocol.OpTeamControl).
		AddShort(subCmd).
		AddInt(from.CharID).
		AddString(from.Name).
		AddShort(level).
		AddByte(gender).
		AddByte(sectCode)
	if trailingZero {
		pkt.AddInt(0)
	}
	return pkt
}

func newTeamInvitePacket(from ScenePlayerSnapshot, gender int8) *protocol.Packet {
	return newTeamRequestPacket(int16(teamPushInvite), from, gender, false)
}

func newTeamApplyPacket(from ScenePlayerSnapshot, gender int8) *protocol.Packet {
	return newTeamRequestPacket(int16(teamPushApply), from, gender, true)
}

func newTeamControlPacket(subCmd, charID int32) *protocol.Packet {
	return protocol.NewPacket(protocol.OpTeamControl).AddShort(int16(subCmd)).AddInt(charID)
}

func newTeamFollowMovePacket(leaderID int32, dir int8, x, y int16, followerIDs []int32) *protocol.Packet {
	if len(followerIDs) > maxTeamMembers {
		followerIDs = followerIDs[:maxTeamMembers]
	}
	pkt := protocol.NewPacket(protocol.OpTeamFollowMove).
		AddInt(leaderID).
		AddByte(dir).
		AddByte(0).
		AddShort(x).
		AddShort(y).
		AddByte(int8(len(followerIDs)))
	for _, id := range followerIDs {
		pkt.AddInt(id)
	}
	return pkt
}

func teamErrorMessage(err error) string {
	switch {
	case errors.Is(err, errTeamSelf):
		return "您现在操作的是自己！"
	case errors.Is(err, errAlreadyInTeam):
		return "您已经有队伍了"
	case errors.Is(err, errTargetInTeam):
		return "对方已经有队伍了"
	case errors.Is(err, errTeamFull):
		return "队伍人数已达上限"
	case errors.Is(err, errNotInTeam):
		return "您不在队伍中"
	case errors.Is(err, errNotLeader):
		return "只有队长才能进行此操作"
	case errors.Is(err, errNotMember):
		return "对方不在您的队伍中"
	case errors.Is(err, errInviteGone):
		return "邀请已失效"
	case errors.Is(err, errApplyGone):
		return "申请已失效"
	case errors.Is(err, errLeaderCannotAway):
		return "队长无法暂离队伍"
	default:
		return fmt.Sprintf("操作失败：%v", err)
	}
}
