package app

import (
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"tw_wind/config"
	"tw_wind/lib/protocol"
)

const (
	chatChannelWorld         int16 = 2021 // 世界频道
	chatChannelPrivate       int16 = 2001 // 私聊频道
	chatChannelPrivateAlt    int16 = 2026 // 私聊兼容频道
	chatChannelGeneral       int16 = 2000 // 综合与同图频道
	chatChannelGuild         int16 = 2004 // 帮派频道
	chatChannelTeam          int16 = 2003 // 队伍频道
	chatChannelFamily        int16 = 2006 // 家族频道
	chatChannelFamilyAlt     int16 = 2022 // 家族兼容频道
	chatChannelFamilyWhisper int16 = 2009 // 家族密语频道
	chatChannelHelp          int16 = 2010 // 问答求助频道
	chatChannelNotice        int16 = 2023 // 系统公告频道

	maxChatRunes       = 500
	worldChatCooldown  = time.Minute
	accountStatusMuted = int8(1)
)

// handleChatPacket 处理客户端聊天请求（OpCode 1004）
func (s *GameSession) handleChatPacket(pkt *protocol.Packet) {
	s.mu.Lock()
	if s.stage != StageInWorld || s.player == nil {
		s.mu.Unlock()
		s.SendSystemNotice("请先选择角色。")
		return
	}
	senderPlayer := s.player
	senderID := s.player.CharID
	senderName := s.player.Name
	accountStatus := s.accountStatus
	playerStatus := s.player.AccountStatus
	mapID := s.player.MapID
	if s.scene != nil && s.scene.MapID > 0 {
		mapID = s.scene.MapID
	}
	teamID := s.player.Team.TeamID
	var senderBlacklist []int32
	if len(s.player.Social.Blacklist) > 0 {
		senderBlacklist = make([]int32, len(s.player.Social.Blacklist))
		copy(senderBlacklist, s.player.Social.Blacklist)
	}
	s.mu.Unlock()

	if pkt == nil || len(pkt.Elements) < 7 {
		log.Printf("[chat] 丢弃不完整聊天包: elems=%d", chatElementCount(pkt))
		s.SendSystemNotice("聊天发送失败。")
		return
	}

	channelValue, ok := pkt.GetInteger(1)
	if !ok || channelValue < 0 || channelValue > 32767 {
		log.Printf("[chat] 丢弃无效频道聊天包")
		s.SendSystemNotice("聊天发送失败。")
		return
	}
	channel := int16(channelValue)
	targetName, _ := pkt.GetString(5)
	message, ok := pkt.GetString(6)
	if !ok {
		log.Printf("[chat] 丢弃空内容聊天包")
		s.SendSystemNotice("聊天发送失败。")
		return
	}

	message = strings.TrimSpace(message)
	if message == "" {
		s.SendSystemNotice("无法发送空消息")
		return
	}
	if utf8.RuneCountInString(message) > maxChatRunes {
		s.SendSystemNotice("您所输入的字符超过了当前规定的字符上限,请重新输入")
		return
	}
	if accountStatus == accountStatusMuted || playerStatus == accountStatusMuted {
		s.SendSystemNotice("你已被禁言")
		return
	}

	recordChatSharedItems(senderPlayer, message)

	switch channel {
	case 0, chatChannelWorld:
		s.broadcastWorldChat(senderID, senderName, targetName, message)
	case chatChannelPrivate, chatChannelPrivateAlt, chatChannelFamilyWhisper:
		s.deliverPrivateChat(senderID, senderName, strings.TrimSpace(targetName), message, channel, senderBlacklist)
	case chatChannelGeneral:
		s.broadcastGeneralChat(senderID, senderName, mapID, targetName, message)
	case chatChannelTeam:
		s.broadcastTeamChat(senderID, senderName, teamID, targetName, message)
	case chatChannelGuild, chatChannelFamily, chatChannelFamilyAlt, chatChannelHelp:
		s.SendSystemNotice("该频道尚未开放。")
	default:
		s.broadcastGeneralChat(senderID, senderName, mapID, targetName, message)
	}
}

// broadcastWorldChat 发送世界频道消息（1 分钟冷却）
func (s *GameSession) broadcastWorldChat(senderID int32, senderName, targetName, message string) {
	now := time.Now()
	s.mu.Lock()
	if !s.lastWorldChatAt.IsZero() && now.Sub(s.lastWorldChatAt) < worldChatCooldown {
		s.mu.Unlock()
		s.SendSystemNotice("对不起，世界消息每分钟只可以发送一条消息")
		return
	}
	s.lastWorldChatAt = now
	s.mu.Unlock()

	s.deliverBroadcastChat(
		chatChannelWorld,
		senderID,
		senderName,
		targetName,
		message,
		fmt.Sprintf("[世]%s说：%s", senderName, message),
		func(entry sceneEntry) bool {
			return entry.session.shouldReceiveChat(chatChannelWorld, senderID)
		},
	)
}

// broadcastGeneralChat 发送同图综合频道消息
func (s *GameSession) broadcastGeneralChat(senderID int32, senderName string, mapID int32, targetName, message string) {
	s.deliverBroadcastChat(
		chatChannelGeneral,
		senderID,
		senderName,
		targetName,
		message,
		fmt.Sprintf("[综]%s说：%s", senderName, message),
		func(entry sceneEntry) bool {
			return entry.snapshot.MapID == mapID && entry.session.shouldReceiveChat(chatChannelGeneral, senderID)
		},
	)
}

// broadcastTeamChat 发送队伍频道消息
func (s *GameSession) broadcastTeamChat(senderID int32, senderName string, teamID int64, targetName, message string) {
	if teamID <= 0 {
		s.SendSystemNotice("您不在队伍中")
		return
	}

	s.deliverBroadcastChat(
		chatChannelTeam,
		senderID,
		senderName,
		targetName,
		message,
		fmt.Sprintf("[队]%s说：%s", senderName, message),
		func(entry sceneEntry) bool {
			return entry.session.isInTeamAndReceivesChat(teamID, chatChannelTeam, senderID)
		},
	)
}

// deliverBroadcastChat 向发送方与满足条件的在线玩家发送聊天包与顶部横幅
func (s *GameSession) deliverBroadcastChat(channel int16, senderID int32, senderName, targetName, message, hud string, allow func(sceneEntry) bool) {
	chatFrame, err := protocol.EncodeFrame(newChatPacket(channel, senderName, targetName, message))
	if err != nil {
		return
	}
	hudFrame, err := protocol.EncodeFrame(newChatHUDPacket(hud))
	if err != nil {
		return
	}

	_ = s.sendEncodedFrame(chatFrame)
	_ = s.sendEncodedFrame(hudFrame)

	for _, entry := range GlobalSceneHub.ListAllEntries(senderID) {
		if entry.session == nil || entry.session.isClosed() {
			continue
		}
		if allow != nil && !allow(entry) {
			continue
		}
		_ = entry.session.sendEncodedFrame(chatFrame)
		_ = entry.session.sendEncodedFrame(hudFrame)
	}
}

// deliverPrivateChat 校验目标在线状态与黑名单并发送私聊
func (s *GameSession) deliverPrivateChat(senderID int32, senderName, targetName, message string, channel int16, senderBlacklist []int32) {
	if targetName == "" {
		s.SendSystemNotice("请输入私聊玩家名字！")
		return
	}
	if strings.EqualFold(targetName, senderName) {
		s.SendSystemNotice("您现在操作的是自己！")
		return
	}

	var targetSess *GameSession
	var targetCharID int32
	var targetCanonicalName string

	if entry, found := GlobalSceneHub.FindEntryByName(targetName); found && !entry.session.isClosed() {
		targetSess = entry.session
		targetCharID = entry.snapshot.CharID
		targetCanonicalName = entry.snapshot.Name
	} else if GlobalStore != nil {
		rec, err := GlobalStore.GetCharacterByName(targetName)
		if err != nil || rec == nil {
			s.SendSystemNotice("目标不存在！")
			return
		}
		sess, online := GlobalSceneHub.GetSession(rec.CharID)
		if !online || sess.isClosed() {
			s.SendSystemNotice("对方不在线")
			return
		}
		targetSess = sess
		targetCharID = rec.CharID
		targetCanonicalName = rec.Name
	} else {
		s.SendSystemNotice("对方不在线")
		return
	}

	if targetSess.hasBlockedChar(senderID) {
		s.SendSystemNotice("对方不在线")
		return
	}
	if containsCharID(senderBlacklist, targetCharID) {
		s.SendSystemNotice("目标不存在！")
		return
	}

	chatPkt := newChatPacket(channel, senderName, targetCanonicalName, message)
	hudPkt := newChatHUDPacket(fmt.Sprintf("[私]%s对%s说：%s", senderName, targetCanonicalName, message))

	// 客户端 ad.b 发私聊时已在本地绘制“我对xxx说”，服务端不向发送方回显 1004/1044
	if targetSess.isClosed() || targetSess.SendPacket(chatPkt) != nil {
		s.SendSystemNotice("对方不在线")
		return
	}
	_ = targetSess.SendPacket(hudPkt)
}

func newChatPacket(channel int16, sender, target, message string) *protocol.Packet {
	return protocol.NewPacket(protocol.OpChat).
		AddInt(0).
		AddShort(channel).
		AddShort(0).
		AddInt(0).
		AddString(sender).
		AddString(target).
		AddString(message).
		AddByte(0)
}

func newChatHUDPacket(text string) *protocol.Packet {
	return protocol.NewPacket(protocol.OpSystemNotice).
		AddInt(0).
		AddInt(0).
		AddString(text).
		AddInt(0)
}

func newFloatingNoticePacket(message string) *protocol.Packet {
	return protocol.NewPacket(protocol.OpChat).
		AddInt(0).
		AddShort(chatChannelNotice).
		AddShort(0).
		AddInt(0).
		AddString("").
		AddString("").
		AddString(message).
		AddByte(0)
}

// SendFloatingNotice 通过频道 2023 发送屏幕飘字提示
func (s *GameSession) SendFloatingNotice(msg string) {
	if s == nil || msg == "" {
		return
	}
	_ = s.SendPacket(newFloatingNoticePacket(msg))
}

func formatSystemChatText(msg string) string {
	if strings.HasPrefix(msg, "*") {
		return msg
	}
	return "*0" + msg
}

// SendPrivateSystemNotice 向指定会话综合频道（2000）发送系统消息
func (s *GameSession) SendPrivateSystemNotice(targetName string, msg string) {
	if s == nil || msg == "" || s.isClosed() {
		return
	}
	_ = s.SendPacket(newChatPacket(chatChannelGeneral, "系统", "", formatSystemChatText(msg)))
}

// FormatLoginBroadcastMessage 生成玩家登录全服播报文案（*2 高亮玩家名）
func FormatLoginBroadcastMessage(playerName string) string {
	return fmt.Sprintf("*0忽见遥远东方一阵金光闪现，定睛一看，原来是当今99大霸主之一的*2%s*0乘风而至!", playerName)
}

// broadcastGeneralSystemNotice 向在线玩家综合频道（2000）广播系统消息
func broadcastGeneralSystemNotice(msg string, extraSessions ...*GameSession) {
	if msg == "" {
		return
	}
	frame, err := protocol.EncodeFrame(newChatPacket(chatChannelGeneral, "系统", "", formatSystemChatText(msg)))
	if err != nil {
		return
	}
	delivered := make(map[*GameSession]bool)

	for _, entry := range GlobalSceneHub.ListAllEntries(0) {
		if entry.session == nil || delivered[entry.session] {
			continue
		}
		if entry.session.shouldReceiveChat(chatChannelGeneral, 0) {
			_ = entry.session.sendEncodedFrame(frame)
			delivered[entry.session] = true
		}
	}

	for _, sess := range extraSessions {
		if sess == nil || delivered[sess] {
			continue
		}
		if sess.shouldReceiveChat(chatChannelGeneral, 0) {
			_ = sess.sendEncodedFrame(frame)
			delivered[sess] = true
		}
	}
}

func chatElementCount(pkt *protocol.Packet) int {
	if pkt == nil {
		return 0
	}
	return len(pkt.Elements)
}

func containsCharID(list []int32, targetID int32) bool {
	if targetID <= 0 || len(list) == 0 {
		return false
	}
	for _, id := range list {
		if id == targetID {
			return true
		}
	}
	return false
}

// parseChatChannelToggle 解析 OpCode 1528 聊天频道开关
func parseChatChannelToggle(pkt *protocol.Packet) (channel int16, enabled bool, ok bool) {
	if pkt == nil || len(pkt.Elements) < 3 {
		return 0, false, false
	}
	if pkt.Elements[0].Tag != protocol.TagByte ||
		(pkt.Elements[1].Tag != protocol.TagShort1 && pkt.Elements[1].Tag != protocol.TagShort2) ||
		pkt.Elements[2].Tag != protocol.TagByte {
		return 0, false, false
	}
	subCmd, okSub := pkt.GetInteger(0)
	if !okSub || subCmd != 1 {
		return 0, false, false
	}
	chVal, okCh := pkt.GetInteger(1)
	if !okCh {
		return 0, false, false
	}
	switch int16(chVal) {
	case chatChannelWorld, chatChannelPrivate, chatChannelGeneral, chatChannelGuild, chatChannelTeam, chatChannelFamily, chatChannelFamilyAlt:
	default:
		return 0, false, false
	}
	enabledVal, okEn := pkt.GetInteger(2)
	if !okEn {
		return 0, false, false
	}
	return int16(chVal), enabledVal != 0, true
}

func (s *GameSession) shouldReceiveChat(channel int16, senderID int32) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() || s.stage != StageInWorld || s.player == nil {
		return false
	}
	if s.mutedChatChannels[channel] {
		return false
	}
	if containsCharID(s.player.Social.Blacklist, senderID) {
		return false
	}
	return true
}

func (s *GameSession) isInTeamAndReceivesChat(teamID int64, channel int16, senderID int32) bool {
	if s == nil || teamID <= 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() || s.stage != StageInWorld || s.player == nil {
		return false
	}
	if s.player.Team.TeamID != teamID {
		return false
	}
	if s.mutedChatChannels[channel] {
		return false
	}
	if containsCharID(s.player.Social.Blacklist, senderID) {
		return false
	}
	return true
}

func (s *GameSession) hasBlockedChar(charID int32) bool {
	if s == nil || charID <= 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.player == nil {
		return false
	}
	return containsCharID(s.player.Social.Blacklist, charID)
}

const (
	defaultChatItemLinkCapacity = 2048
	minChatItemLinkProtoID      = int64(301)
	maxChatItemLinkProtoID      = int64(1000005211616)
	maxChatItemLinkInstanceID   = int64(1000000000)
)

type chatItemDetailSnapshot struct {
	ProtoID      int32
	Desc         string
	RequiredSect int8
}

// chatItemLinkStore 缓存聊天频道分享过的物品详情，避免发送者丢弃或离线后无法查看
type chatItemLinkStore struct {
	mu         sync.RWMutex
	maxEntries int
	order      []int32
	entries    map[int32]chatItemDetailSnapshot
}

// GlobalChatItemLinks 全局聊天物品链接缓存
var GlobalChatItemLinks = newChatItemLinkStore(defaultChatItemLinkCapacity)

func newChatItemLinkStore(maxEntries int) *chatItemLinkStore {
	if maxEntries <= 0 {
		maxEntries = defaultChatItemLinkCapacity
	}
	return &chatItemLinkStore{
		maxEntries: maxEntries,
		order:      make([]int32, 0, maxEntries),
		entries:    make(map[int32]chatItemDetailSnapshot, maxEntries),
	}
}

// RecordWithSect 写入或更新带门派限制的物品详情缓存，超出上限时按 FIFO 淘汰
func (s *chatItemLinkStore) RecordWithSect(instanceID int32, protoID int32, desc string, requiredSect int8) {
	if s == nil || instanceID <= 0 || desc == "" {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.entries[instanceID]; !exists {
		if len(s.order) >= s.maxEntries {
			evictID := s.order[0]
			s.order = s.order[1:]
			delete(s.entries, evictID)
		}
		s.order = append(s.order, instanceID)
	}
	s.entries[instanceID] = chatItemDetailSnapshot{
		ProtoID:      protoID,
		Desc:         desc,
		RequiredSect: requiredSect,
	}
}

// LookupForViewer 按查看者门派查询物品详情并调整门派限制文字颜色
func (s *chatItemLinkStore) LookupForViewer(instanceID int32, viewerSect int8) (int32, string, bool) {
	if s == nil || instanceID <= 0 {
		return 0, "", false
	}

	s.mu.RLock()
	snap, ok := s.entries[instanceID]
	s.mu.RUnlock()
	if !ok {
		return 0, "", false
	}
	return snap.ProtoID, config.ApplyViewerSectColor(snap.Desc, snap.RequiredSect, viewerSect), true
}

// Reset 清空聊天物品链接缓存
func (s *chatItemLinkStore) Reset() {
	if s == nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.order = s.order[:0]
	s.entries = make(map[int32]chatItemDetailSnapshot, s.maxEntries)
}

// extractChatItemLinkInstanceIDs 提取聊天正文 #(protoOrIcon,instanceID) 中的去重物品实例 ID
func extractChatItemLinkInstanceIDs(message string) []int32 {
	if message == "" {
		return nil
	}

	var result []int32
	seen := make(map[int32]struct{})
	rest := message

	for {
		start := strings.Index(rest, "#(")
		if start == -1 {
			break
		}
		rest = rest[start+2:]
		closeIdx := strings.IndexByte(rest, ')')
		if closeIdx == -1 {
			break
		}
		token := rest[:closeIdx]
		if nestedIdx := strings.Index(token, "#("); nestedIdx != -1 {
			rest = rest[nestedIdx:]
			continue
		}

		commaIdx := strings.IndexByte(token, ',')
		if commaIdx > 0 && commaIdx < len(token)-1 {
			leftVal, errLeft := strconv.ParseInt(token[:commaIdx], 10, 64)
			rightVal, errRight := strconv.ParseInt(token[commaIdx+1:], 10, 64)
			if errLeft == nil && errRight == nil &&
				leftVal >= minChatItemLinkProtoID && leftVal <= maxChatItemLinkProtoID &&
				rightVal > 0 && rightVal <= maxChatItemLinkInstanceID {
				instID := int32(rightVal)
				if _, dup := seen[instID]; !dup {
					seen[instID] = struct{}{}
					result = append(result, instID)
				}
			}
		}
		rest = rest[closeIdx+1:]
	}

	return result
}

// recordChatSharedItems 记录发送者在聊天消息中引用的物品详情
func recordChatSharedItems(sender *Player, message string) {
	if sender == nil || message == "" {
		return
	}
	for _, instID := range extractChatItemLinkInstanceIDs(message) {
		if protoID, desc, reqSect, ok := sender.FormatItemDetailSnapshotByInstanceID(int64(instID), 0); ok {
			GlobalChatItemLinks.RecordWithSect(instID, protoID, desc, reqSect)
		}
	}
}
