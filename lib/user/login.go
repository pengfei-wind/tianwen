package user

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"tw_wind/lib/protocol"
	"tw_wind/lib/storage"
)

// Account 登录账号信息
type Account struct {
	AccountID int64
	Username  string
	Password  string
	VipLevel  int8
	Status    int8 // 0 正常，1 禁言，2 封禁
	CreatedAt int64
}

// TicketSession 登录成功后发放的一次性连接票据
type TicketSession struct {
	Ticket    int32
	AccountID int64
	Username  string
	ExpiresAt time.Time
}

// AccountManager 账号认证与登录票据管理，未配置 store 时使用内存存储
type AccountManager struct {
	mu           sync.RWMutex
	store        storage.Store
	accounts     map[string]*Account
	accountsByID map[int64]*Account
	tickets      map[int32]TicketSession
	nextID       int64
}

// DefaultAccounts 全局默认账号管理器
var DefaultAccounts = NewAccountManager()

// SetDefaultStore 为默认账号管理器配置存储后端
func SetDefaultStore(s storage.Store) {
	DefaultAccounts.SetStore(s)
}

// NewAccountManager 创建账号管理器，可选传入持久化存储
func NewAccountManager(store ...storage.Store) *AccountManager {
	mgr := &AccountManager{
		accounts:     make(map[string]*Account),
		accountsByID: make(map[int64]*Account),
		tickets:      make(map[int32]TicketSession),
		nextID:       10001,
	}
	if len(store) > 0 && store[0] != nil {
		mgr.store = store[0]
	}
	return mgr
}

func (m *AccountManager) SetStore(s storage.Store) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.store = s
}

// AuthenticateOrRegister 校验用户名与密码，账号不存在时自动注册
func (m *AccountManager) AuthenticateOrRegister(username, password string) (*Account, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, errors.New("用户名不能为空")
	}

	m.mu.RLock()
	store := m.store
	m.mu.RUnlock()

	if store != nil {
		stAcc, err := store.AuthenticateAccount(username, password)
		if err == nil {
			if stAcc.Status == 2 {
				return nil, errors.New("账号处于封禁状态")
			}
			_ = store.UpdateLastLogin(stAcc.AccountID)
			return &Account{
				AccountID: stAcc.AccountID,
				Username:  stAcc.Username,
				VipLevel:  stAcc.VipLevel,
				Status:    stAcc.Status,
				CreatedAt: stAcc.CreatedAt,
			}, nil
		}

		if errors.Is(err, storage.ErrInvalidCredentials) {
			return nil, errors.New("密码不匹配")
		}

		if errors.Is(err, storage.ErrNotFound) {
			newAcc, createErr := store.CreateAccount(username, password)
			if errors.Is(createErr, storage.ErrDuplicateUsername) {
				// 并发首登创建同名账号时回退重试校验，保证幂等
				stAcc, authErr := store.AuthenticateAccount(username, password)
				if authErr != nil {
					if errors.Is(authErr, storage.ErrInvalidCredentials) {
						return nil, errors.New("密码不匹配")
					}
					return nil, authErr
				}
				if stAcc.Status == 2 {
					return nil, errors.New("账号处于封禁状态")
				}
				_ = store.UpdateLastLogin(stAcc.AccountID)
				return &Account{
					AccountID: stAcc.AccountID,
					Username:  stAcc.Username,
					VipLevel:  stAcc.VipLevel,
					Status:    stAcc.Status,
					CreatedAt: stAcc.CreatedAt,
				}, nil
			}
			if createErr != nil {
				return nil, createErr
			}
			log.Printf("[Account] 自动注册账号: %s (id=%d)", username, newAcc.AccountID)
			return &Account{
				AccountID: newAcc.AccountID,
				Username:  newAcc.Username,
				VipLevel:  newAcc.VipLevel,
				Status:    newAcc.Status,
				CreatedAt: newAcc.CreatedAt,
			}, nil
		}

		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// 未配置持久化存储时退回内存账号表
	if acc, exists := m.accounts[username]; exists {
		if acc.Password != password {
			return nil, errors.New("密码不匹配")
		}
		if acc.Status == 2 {
			return nil, errors.New("账号处于封禁状态")
		}
		return acc, nil
	}

	acc := &Account{
		AccountID: m.nextID,
		Username:  username,
		Password:  password,
		VipLevel:  1,
		Status:    0,
		CreatedAt: time.Now().UnixMilli(),
	}
	m.nextID++
	m.accounts[username] = acc
	m.accountsByID[acc.AccountID] = acc
	log.Printf("[Account] 自动注册账号: %s (id=%d)", username, acc.AccountID)
	return acc, nil
}

// RegisterAccount 注册新账号并检查重名
func (m *AccountManager) RegisterAccount(username, password string, securityPassword ...string) (*Account, error) {
	username = strings.TrimSpace(username)
	if username == "" {
		return nil, errors.New("用户名不能为空")
	}

	var secPwd string
	if len(securityPassword) > 0 {
		secPwd = strings.TrimSpace(securityPassword[0])
	}

	m.mu.RLock()
	store := m.store
	m.mu.RUnlock()

	if store != nil {
		stAcc, err := store.CreateAccount(username, password)
		if err != nil {
			if errors.Is(err, storage.ErrDuplicateUsername) {
				return nil, errors.New("该用户名已被注册")
			}
			return nil, err
		}
		if secPwd != "" {
			if err := store.SetSecurityPassword(stAcc.AccountID, secPwd); err != nil {
				return nil, err
			}
		}
		log.Printf("[Account] 注册账号: %s (id=%d)", username, stAcc.AccountID)
		return &Account{
			AccountID: stAcc.AccountID,
			Username:  stAcc.Username,
			VipLevel:  stAcc.VipLevel,
			Status:    stAcc.Status,
			CreatedAt: stAcc.CreatedAt,
		}, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.accounts[username]; exists {
		return nil, errors.New("该用户名已被注册")
	}

	acc := &Account{
		AccountID: m.nextID,
		Username:  username,
		Password:  password,
		VipLevel:  1,
		Status:    0,
		CreatedAt: time.Now().UnixMilli(),
	}
	m.nextID++
	m.accounts[username] = acc
	m.accountsByID[acc.AccountID] = acc
	log.Printf("[Account] 注册账号: %s (id=%d)", username, acc.AccountID)
	return acc, nil
}

// RegisterAccount 调用默认账号管理器注册新账号
func RegisterAccount(username, password string, securityPassword ...string) (*Account, error) {
	return DefaultAccounts.RegisterAccount(username, password, securityPassword...)
}

// IssueTicket 为账号生成一次性连接票据，有效期 5 分钟
func (m *AccountManager) IssueTicket(accountID int64, username string) (int32, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	for t, session := range m.tickets {
		if now.After(session.ExpiresAt) {
			delete(m.tickets, t)
		}
	}

	for attempt := 0; attempt < 16; attempt++ {
		var raw [4]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return 0, err
		}
		ticket := int32(binary.BigEndian.Uint32(raw[:]) & 0x7fffffff)
		if ticket <= 0 {
			ticket = 100001
		}
		if _, exists := m.tickets[ticket]; exists {
			continue
		}
		m.tickets[ticket] = TicketSession{
			Ticket:    ticket,
			AccountID: accountID,
			Username:  username,
			ExpiresAt: now.Add(5 * time.Minute),
		}
		return ticket, nil
	}
	return 0, errors.New("生成登录票据碰撞异常")
}

var (
	maintenanceCheckerMu sync.RWMutex
	maintenanceChecker   func() (enabled bool, message string)
)

// SetMaintenanceChecker 注册登录维护状态检查回调（由 app 层注入）
func SetMaintenanceChecker(fn func() (enabled bool, message string)) {
	maintenanceCheckerMu.Lock()
	maintenanceChecker = fn
	maintenanceCheckerMu.Unlock()
}

func checkMaintenance() (bool, string) {
	maintenanceCheckerMu.RLock()
	fn := maintenanceChecker
	maintenanceCheckerMu.RUnlock()
	if fn == nil {
		return false, ""
	}
	return fn()
}

// ClearTickets 清除当前所有待消费的登录票据（开启维护时调用）
func (m *AccountManager) ClearTickets() {
	if m == nil {
		return
	}
	m.mu.Lock()
	clear(m.tickets)
	m.mu.Unlock()
}

// VerifyTicket 校验并消费一次性连接票据
func (m *AccountManager) VerifyTicket(ticket int32) (*Account, bool) {
	m.mu.Lock()
	session, exists := m.tickets[ticket]
	if !exists {
		m.mu.Unlock()
		return nil, false
	}
	if time.Now().After(session.ExpiresAt) {
		delete(m.tickets, ticket)
		m.mu.Unlock()
		return nil, false
	}
	delete(m.tickets, ticket)
	store := m.store
	memAcc, hasMemAcc := m.accountsByID[session.AccountID]
	m.mu.Unlock()

	if store != nil {
		stAcc, err := store.GetAccountByID(session.AccountID)
		if err != nil || stAcc == nil || stAcc.Status == 2 {
			return nil, false
		}
		return &Account{
			AccountID: stAcc.AccountID,
			Username:  stAcc.Username,
			VipLevel:  stAcc.VipLevel,
			Status:    stAcc.Status,
			CreatedAt: stAcc.CreatedAt,
		}, true
	}

	acc := memAcc
	if !hasMemAcc || acc == nil {
		acc = &Account{
			AccountID: session.AccountID,
			Username:  session.Username,
			VipLevel:  1,
			Status:    0,
			CreatedAt: time.Now().UnixMilli(),
		}
	}
	if acc.Status == 2 {
		return nil, false
	}
	return acc, true
}

// GetAccount 根据账号 ID 查询账号
func (m *AccountManager) GetAccount(accountID int64) (*Account, bool) {
	m.mu.RLock()
	store := m.store
	memAcc, hasMemAcc := m.accountsByID[accountID]
	m.mu.RUnlock()

	if store != nil {
		stAcc, err := store.GetAccountByID(accountID)
		if err == nil && stAcc != nil {
			return &Account{
				AccountID: stAcc.AccountID,
				Username:  stAcc.Username,
				VipLevel:  stAcc.VipLevel,
				Status:    stAcc.Status,
				CreatedAt: stAcc.CreatedAt,
			}, true
		}
	}

	return memAcc, hasMemAcc
}

func VerifyTicket(ticket int32) (*Account, bool) {
	return DefaultAccounts.VerifyTicket(ticket)
}

func extractCredentials(pkt *protocol.Packet) (username, password string, ok bool) {
	if pkt == nil {
		return "", "", false
	}
	u, uok := pkt.GetString(0)
	p, pok := pkt.GetString(1)
	if !uok || !pok {
		return "", "", false
	}
	return u, p, true
}

func resolveHost(r *http.Request) string {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host == "" || host == "localhost" {
		host = "127.0.0.1"
	}
	return host
}

// HandleLogin 处理 HTTP 登录与区服列表请求（端口 5911）
func HandleLogin(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if r.Body != nil {
		_ = r.Body.Close()
	}
	if err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	log.Printf("[HTTP 5911] 收到请求，长度: %d", len(body))

	envelope, err := protocol.ParseHTTPEnvelope(body)
	if err != nil {
		log.Printf("[HTTP 5911] 非信封请求，下发服务器列表: %v", err)
		_ = protocol.WriteHTTPResponse(w, 888888, 100001, protocol.NewServerListPacket())
		return
	}

	var request *protocol.Packet
	if len(envelope.Packets) > 0 {
		request = envelope.Packets[0]
	}

	if request == nil || (request.OpCode != protocol.OpClientLogin && request.OpCode != protocol.OpQueryLogin) {
		_ = protocol.WriteHTTPResponse(w, envelope.Session, envelope.Counter, protocol.NewServerListPacket())
		return
	}

	if inMaint, maintMsg := checkMaintenance(); inMaint {
		if strings.TrimSpace(maintMsg) == "" {
			maintMsg = "服务器正在维护中，请稍后再试。"
		}
		log.Printf("[HTTP 5911] 维护模式拦截登录请求")
		_ = protocol.WriteHTTPResponse(w, envelope.Session, envelope.Counter, protocol.NewFloatingNoticePacket(maintMsg), protocol.NewLoginFailurePacket())
		return
	}

	username, password, ok := extractCredentials(request)
	if !ok {
		_ = protocol.WriteHTTPResponse(w, envelope.Session, envelope.Counter, protocol.NewFloatingNoticePacket("账号或密码错误"), protocol.NewLoginFailurePacket())
		return
	}

	account, err := DefaultAccounts.AuthenticateOrRegister(username, password)
	if err != nil {
		log.Printf("[HTTP 5911] 账号 %s 认证失败: %v", username, err)
		noticeMsg := "账号或密码错误"
		if strings.Contains(err.Error(), "封禁") {
			noticeMsg = "账号已被封禁"
		}
		_ = protocol.WriteHTTPResponse(w, envelope.Session, envelope.Counter, protocol.NewFloatingNoticePacket(noticeMsg), protocol.NewLoginFailurePacket())
		return
	}

	ticket, err := DefaultAccounts.IssueTicket(account.AccountID, account.Username)
	if err != nil {
		log.Printf("[HTTP 5911] 账号 %s 生成票据失败: %v", username, err)
		_ = protocol.WriteHTTPResponse(w, envelope.Session, envelope.Counter, protocol.NewLoginFailurePacket())
		return
	}

	host := resolveHost(r)
	const tcpPort int32 = 5912

	log.Printf("[HTTP 5911] 账号 %s (id=%d) 登录成功，ticket=%d，网关 %s:%d",
		account.Username, account.AccountID, ticket, host, tcpPort)

	respPkt := protocol.NewLoginSuccessPacket(account.AccountID, ticket, host, tcpPort)
	_ = protocol.WriteHTTPResponse(w, envelope.Session, envelope.Counter, respPkt)
}
