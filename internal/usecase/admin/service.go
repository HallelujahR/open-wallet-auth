package admin

import (
	"context"
	"errors"
	"net/mail"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/open-wallet-auth/open-wallet-auth/internal/domain"
	"github.com/open-wallet-auth/open-wallet-auth/internal/domain/audit"
	"github.com/open-wallet-auth/open-wallet-auth/internal/domain/oauth"
	"github.com/open-wallet-auth/open-wallet-auth/internal/domain/token"
	"github.com/open-wallet-auth/open-wallet-auth/internal/domain/user"
	"github.com/open-wallet-auth/open-wallet-auth/internal/domain/wallet"
	"github.com/open-wallet-auth/open-wallet-auth/internal/repository"
)

const (
	ErrEmailAlreadyExists = "ADMIN_EMAIL_ALREADY_EXISTS"
	ErrInvalidInput       = "ADMIN_INVALID_INPUT"
	ErrUserNotFound       = "ADMIN_USER_NOT_FOUND"
	ErrBindingNotFound    = "ADMIN_BINDING_NOT_FOUND"
)

// Service orchestrates identity-management queries and commands.
// Service 编排统一身份管理的查询和操作，不处理具体 HTTP 或数据库细节。
type Service struct {
	dashboard repository.DashboardRepository
	users     repository.AdminUserRepository
	activity  repository.AdminActivityRepository
	wallets   repository.AdminWalletRepository
	accounts  repository.AdminOAuthAccountRepository
	sessions  repository.AdminRefreshTokenRepository
	clients   repository.ClientRepository
	limits    repository.RateLimitResetter
	hasher    PasswordHasher
}

// Dependencies contains external ports required by identity management.
// Dependencies 汇总身份管理用例需要的仓储端口。
type Dependencies struct {
	Dashboard repository.DashboardRepository
	Users     repository.AdminUserRepository
	Activity  repository.AdminActivityRepository
	Wallets   repository.AdminWalletRepository
	Accounts  repository.AdminOAuthAccountRepository
	Sessions  repository.AdminRefreshTokenRepository
	Clients   repository.ClientRepository
	Limits    repository.RateLimitResetter
	Hasher    PasswordHasher
}

// PasswordHasher hashes user passwords before persistence.
// PasswordHasher 是管理端重置密码使用的哈希端口，避免用例层依赖具体算法。
type PasswordHasher interface {
	Hash(plain string) (string, error)
}

type CreateUserRequest struct {
	Email     string
	Username  string
	Password  string
	IP        string
	UserAgent string
}

// UserListRequest is the input for listing identity users.
// UserListRequest 是查询身份用户列表的用例输入。
type UserListRequest struct {
	Keyword  string
	Status   string
	Page     int
	PageSize int
}

// UserListResult contains paginated identity users.
// UserListResult 返回分页后的身份用户列表。
type UserListResult struct {
	Users    []user.User
	Wallets  map[string][]wallet.UserWallet
	Accounts map[string][]oauth.Account
	Total    int64
	Page     int
	PageSize int
}

// UserDetailResult aggregates one identity user's login and binding data.
// UserDetailResult 聚合单个身份用户的登录系统和绑定信息。
type UserDetailResult struct {
	User     user.User
	Clients  []audit.UserClient
	Wallets  []wallet.UserWallet
	Accounts []oauth.Account
	Sessions []token.RefreshToken
}

// UpdateUserStatusRequest is the input for enabling or disabling an identity.
// UpdateUserStatusRequest 是启用或禁用身份用户的用例输入。
type UpdateUserStatusRequest struct {
	UserID string
	Status string
}

// SetUserPasswordRequest is the input for admin password reset.
// SetUserPasswordRequest 是管理后台为身份用户重置密码的用例输入。
type SetUserPasswordRequest struct {
	UserID    string
	Password  string
	IP        string
	UserAgent string
}

// LoginLogListRequest is the input for listing login audit logs.
// LoginLogListRequest 是查询登录审计日志的用例输入。
type LoginLogListRequest struct {
	UserID   string
	ClientID string
	Page     int
	PageSize int
}

// LoginLogListResult contains paginated login audit logs.
// LoginLogListResult 返回分页后的登录审计日志。
type LoginLogListResult struct {
	Logs     []audit.LoginLog
	Total    int64
	Page     int
	PageSize int
}

// SecurityEventListRequest is the input for listing sensitive-operation audit events.
// SecurityEventListRequest 是查询敏感操作审计事件的用例输入。
type SecurityEventListRequest struct {
	UserID    string
	EventType string
	Page      int
	PageSize  int
}

// SecurityEventListResult contains paginated sensitive-operation audit events.
// SecurityEventListResult 返回分页后的敏感操作审计事件。
type SecurityEventListResult struct {
	Events   []audit.SecurityEvent
	Total    int64
	Page     int
	PageSize int
}

// SessionListRequest is the input for listing refresh-token sessions.
// SessionListRequest 是查询刷新令牌会话的用例输入。
type SessionListRequest struct {
	UserID     string
	ClientID   string
	ActiveOnly bool
}

// SessionListResult contains refresh-token sessions.
// SessionListResult 返回刷新令牌会话列表。
type SessionListResult struct {
	Sessions []token.RefreshToken
}

// RevokeUserSessionsRequest is the input for revoking user sessions.
// RevokeUserSessionsRequest 是吊销用户会话的用例输入。
type RevokeUserSessionsRequest struct {
	UserID   string
	ClientID string
}

// RevokeSessionsResult describes how many sessions were revoked.
// RevokeSessionsResult 描述本次吊销的会话数量。
type RevokeSessionsResult struct {
	Revoked int64
}

// ResetLoginRateLimitRequest is the input for clearing password-login counters.
// ResetLoginRateLimitRequest 是清除身份用户密码登录限流计数的输入。
type ResetLoginRateLimitRequest struct {
	UserID    string
	ClientID  string
	IP        string
	UserAgent string
}

// ResetLoginRateLimitResult describes the cleared login counters.
// ResetLoginRateLimitResult 描述本次实际清除的登录限流计数。
type ResetLoginRateLimitResult struct {
	Cleared   int
	ClientIDs []string
}

// UnbindRequest is the input for removing a login-method binding.
// UnbindRequest 是移除登录方式绑定的用例输入。
type UnbindRequest struct {
	UserID    string
	BindingID string
}

// NewService creates the identity-management usecase service.
// NewService 创建身份管理用例服务，并注入外部端口。
func NewService(deps Dependencies) *Service {
	return &Service{
		dashboard: deps.Dashboard,
		users:     deps.Users,
		activity:  deps.Activity,
		wallets:   deps.Wallets,
		accounts:  deps.Accounts,
		sessions:  deps.Sessions,
		clients:   deps.Clients,
		limits:    deps.Limits,
		hasher:    deps.Hasher,
	}
}

// CreateUser provisions an email/password identity without issuing a session.
func (s *Service) CreateUser(ctx context.Context, req CreateUserRequest) (*user.User, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 255 {
		return nil, domain.NewError(ErrInvalidInput, "请输入有效的邮箱地址")
	}
	username := strings.TrimSpace(req.Username)
	if username == "" {
		username, _, _ = strings.Cut(email, "@")
	}
	if utf8.RuneCountInString(username) > 128 {
		return nil, domain.NewError(ErrInvalidInput, "用户名最多 128 个字符")
	}
	if utf8.RuneCountInString(strings.TrimSpace(req.Password)) < 8 || len(req.Password) > 72 {
		return nil, domain.NewError(ErrInvalidInput, "密码至少 8 个字符，最多 72 字节")
	}
	hash, err := s.hasher.Hash(req.Password)
	if err != nil {
		return nil, err
	}
	u := &user.User{Username: username, Email: email, PasswordHash: hash, Status: user.StatusActive}
	if err := s.users.Create(ctx, u); err != nil {
		if errors.Is(err, repository.ErrEmailAlreadyExists) {
			return nil, domain.NewError(ErrEmailAlreadyExists, "该邮箱已存在")
		}
		return nil, err
	}
	s.recordSecurityEvent(ctx, audit.SecurityEvent{
		UserID: u.ID, EventType: audit.SecurityEventAdminCreateUser, TargetType: "user", TargetID: u.ID,
		IP: req.IP, UserAgent: req.UserAgent, Success: true,
	})
	return u, nil
}

// ListUsers returns identity users with pagination and simple search.
// ListUsers 按分页和关键字查询统一身份用户。
func (s *Service) ListUsers(ctx context.Context, req UserListRequest) (*UserListResult, error) {
	page, pageSize := normalizePage(req.Page, req.PageSize)
	status := user.Status(strings.TrimSpace(req.Status))
	if status != "" && !validStatus(status) {
		return nil, domain.NewError(ErrInvalidInput, "invalid user status")
	}
	users, total, err := s.users.List(ctx, repository.UserListFilter{
		Keyword:  strings.TrimSpace(req.Keyword),
		Status:   status,
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		return nil, err
	}
	wallets, accounts, err := s.identityBindings(ctx, users)
	if err != nil {
		return nil, err
	}
	return &UserListResult{Users: users, Wallets: wallets, Accounts: accounts, Total: total, Page: page, PageSize: pageSize}, nil
}

// identityBindings loads wallet and OAuth summaries for a paginated user set.
// identityBindings 为当前分页用户加载钱包和第三方账号摘要，供列表直接展示登录方式。
func (s *Service) identityBindings(ctx context.Context, users []user.User) (map[string][]wallet.UserWallet, map[string][]oauth.Account, error) {
	wallets := make(map[string][]wallet.UserWallet, len(users))
	accounts := make(map[string][]oauth.Account, len(users))
	for _, item := range users {
		userWallets, err := s.wallets.ListByUserID(ctx, item.ID)
		if err != nil {
			return nil, nil, err
		}
		userAccounts, err := s.accounts.ListByUserID(ctx, item.ID)
		if err != nil {
			return nil, nil, err
		}
		wallets[item.ID] = userWallets
		accounts[item.ID] = userAccounts
	}
	return wallets, accounts, nil
}

// GetUserDetail returns one identity user with login clients and linked accounts.
// GetUserDetail 查询单个身份用户，并返回登录系统和账号绑定信息。
func (s *Service) GetUserDetail(ctx context.Context, userID string) (*UserDetailResult, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, domain.NewError(ErrInvalidInput, "user_id is required")
	}
	u, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if !errors.Is(err, repository.ErrNotFound) {
			return nil, err
		}
		return nil, domain.NewError(ErrUserNotFound, "user not found")
	}
	clients, err := s.activity.ListUserClients(ctx, userID)
	if err != nil {
		return nil, err
	}
	wallets, err := s.wallets.ListByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	accounts, err := s.accounts.ListByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	sessions, err := s.sessions.List(ctx, repository.RefreshTokenListFilter{UserID: userID, ActiveOnly: false})
	if err != nil {
		return nil, err
	}
	return &UserDetailResult{User: *u, Clients: clients, Wallets: wallets, Accounts: accounts, Sessions: sessions}, nil
}

// UpdateUserStatus changes whether an identity can authenticate.
// UpdateUserStatus 修改身份用户是否允许继续登录。
func (s *Service) UpdateUserStatus(ctx context.Context, req UpdateUserStatusRequest) error {
	userID := strings.TrimSpace(req.UserID)
	status := user.Status(strings.TrimSpace(req.Status))
	if userID == "" || !validStatus(status) {
		return domain.NewError(ErrInvalidInput, "user_id and valid status are required")
	}
	if err := s.users.UpdateStatus(ctx, userID, status); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return domain.NewError(ErrUserNotFound, "user not found")
		}
		return err
	}
	return nil
}

// SetUserPassword replaces one identity user's password from the admin console.
// SetUserPassword 由管理后台重置身份用户密码，并吊销该用户现有刷新会话。
func (s *Service) SetUserPassword(ctx context.Context, req SetUserPasswordRequest) error {
	userID := strings.TrimSpace(req.UserID)
	password := req.Password
	if userID == "" || len(strings.TrimSpace(password)) < 8 {
		return domain.NewError(ErrInvalidInput, "user_id and a password with at least 8 characters are required")
	}
	if s.hasher == nil {
		return domain.NewError(ErrInvalidInput, "password hasher is not configured")
	}
	if _, err := s.users.FindByID(ctx, userID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return domain.NewError(ErrUserNotFound, "user not found")
		}
		return err
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return err
	}
	if err := s.users.UpdatePassword(ctx, userID, hash); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return domain.NewError(ErrUserNotFound, "user not found")
		}
		return err
	}

	// 管理员重置密码后吊销刷新会话，避免旧设备继续长期保持登录。
	if s.sessions != nil {
		if _, err := s.sessions.RevokeByUserID(ctx, userID); err != nil {
			return err
		}
	}
	s.recordSecurityEvent(ctx, audit.SecurityEvent{
		UserID:     userID,
		EventType:  audit.SecurityEventAdminSetPassword,
		TargetType: "user_password",
		TargetID:   userID,
		IP:         req.IP,
		UserAgent:  req.UserAgent,
		Success:    true,
	})
	return nil
}

// ListLoginLogs returns login audit logs with pagination.
// ListLoginLogs 按分页查询登录审计日志。
func (s *Service) ListLoginLogs(ctx context.Context, req LoginLogListRequest) (*LoginLogListResult, error) {
	page, pageSize := normalizePage(req.Page, req.PageSize)
	logs, total, err := s.activity.ListLoginLogs(ctx, repository.LoginLogFilter{
		UserID:   strings.TrimSpace(req.UserID),
		ClientID: strings.TrimSpace(req.ClientID),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		return nil, err
	}
	return &LoginLogListResult{Logs: logs, Total: total, Page: page, PageSize: pageSize}, nil
}

// ListSecurityEvents returns sensitive-operation audit events with pagination.
// ListSecurityEvents 按分页查询敏感操作审计事件。
func (s *Service) ListSecurityEvents(ctx context.Context, req SecurityEventListRequest) (*SecurityEventListResult, error) {
	page, pageSize := normalizePage(req.Page, req.PageSize)
	events, total, err := s.activity.ListSecurityEvents(ctx, repository.SecurityEventFilter{
		UserID:    strings.TrimSpace(req.UserID),
		EventType: strings.TrimSpace(req.EventType),
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		return nil, err
	}
	return &SecurityEventListResult{Events: events, Total: total, Page: page, PageSize: pageSize}, nil
}

// ListSessions returns refresh-token sessions for management.
// ListSessions 查询刷新令牌会话，用于管理端查看登录状态。
func (s *Service) ListSessions(ctx context.Context, req SessionListRequest) (*SessionListResult, error) {
	sessions, err := s.sessions.List(ctx, repository.RefreshTokenListFilter{
		UserID:     strings.TrimSpace(req.UserID),
		ClientID:   strings.TrimSpace(req.ClientID),
		ActiveOnly: req.ActiveOnly,
	})
	if err != nil {
		return nil, err
	}
	return &SessionListResult{Sessions: sessions}, nil
}

// RevokeSession revokes one refresh-token session.
// RevokeSession 吊销单个刷新令牌会话。
func (s *Service) RevokeSession(ctx context.Context, sessionID string) error {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return domain.NewError(ErrInvalidInput, "session_id is required")
	}
	return s.sessions.Revoke(ctx, sessionID)
}

// RevokeUserSessions revokes all or client-scoped refresh-token sessions for a user.
// RevokeUserSessions 吊销某个用户的全部或指定业务系统会话。
func (s *Service) RevokeUserSessions(ctx context.Context, req RevokeUserSessionsRequest) (*RevokeSessionsResult, error) {
	userID := strings.TrimSpace(req.UserID)
	clientID := strings.TrimSpace(req.ClientID)
	if userID == "" {
		return nil, domain.NewError(ErrInvalidInput, "user_id is required")
	}
	var count int64
	var err error
	if clientID == "" {
		count, err = s.sessions.RevokeByUserID(ctx, userID)
	} else {
		count, err = s.sessions.RevokeByUserAndClient(ctx, userID, clientID)
	}
	if err != nil {
		return nil, err
	}
	return &RevokeSessionsResult{Revoked: count}, nil
}

// ResetLoginRateLimit clears one user's password-login counters for one or all clients.
// ResetLoginRateLimit 清除指定身份用户在单个或全部接入应用下的密码登录限流计数。
func (s *Service) ResetLoginRateLimit(ctx context.Context, req ResetLoginRateLimitRequest) (*ResetLoginRateLimitResult, error) {
	userID := strings.TrimSpace(req.UserID)
	if userID == "" {
		return nil, domain.NewError(ErrInvalidInput, "user_id is required")
	}
	u, err := s.users.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, domain.NewError(ErrUserNotFound, "user not found")
		}
		return nil, err
	}
	email := strings.ToLower(strings.TrimSpace(u.Email))
	if email == "" {
		return nil, domain.NewError(ErrInvalidInput, "user does not have an email login")
	}
	if s.limits == nil {
		return nil, domain.NewError(ErrInvalidInput, "rate-limit resetter is not configured")
	}

	clientIDs, err := s.loginRateLimitClientIDs(ctx, userID, req.ClientID)
	if err != nil {
		return nil, err
	}
	clearedClients := make([]string, 0, len(clientIDs))
	for _, clientID := range clientIDs {
		cleared, err := s.limits.Reset(ctx, repository.PasswordLoginRateLimitKey(clientID, email))
		if err != nil {
			return nil, err
		}
		if cleared {
			clearedClients = append(clearedClients, clientID)
		}
	}
	s.recordSecurityEvent(ctx, audit.SecurityEvent{
		UserID:     userID,
		EventType:  audit.SecurityEventResetLoginLimit,
		TargetType: "login_rate_limit",
		TargetID:   email,
		IP:         req.IP,
		UserAgent:  req.UserAgent,
		Success:    true,
	})
	return &ResetLoginRateLimitResult{Cleared: len(clearedClients), ClientIDs: clearedClients}, nil
}

// loginRateLimitClientIDs resolves the exact keys to clear without exposing arbitrary Redis patterns.
// loginRateLimitClientIDs 汇总注册应用与用户历史应用，避免向管理接口暴露任意 Redis 模式删除能力。
func (s *Service) loginRateLimitClientIDs(ctx context.Context, userID string, requestedClientID string) ([]string, error) {
	requestedClientID = strings.TrimSpace(requestedClientID)
	if requestedClientID != "" {
		if s.clients != nil {
			item, err := s.clients.FindByClientID(ctx, requestedClientID)
			if err != nil {
				if errors.Is(err, repository.ErrNotFound) {
					return nil, domain.NewError(ErrInvalidInput, "client not found")
				}
				return nil, err
			}
			if item == nil {
				return nil, domain.NewError(ErrInvalidInput, "client not found")
			}
		}
		return []string{requestedClientID}, nil
	}

	seen := map[string]struct{}{"default": {}}
	if s.clients != nil {
		items, err := s.clients.List(ctx)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if clientID := strings.TrimSpace(item.ClientID); clientID != "" {
				seen[clientID] = struct{}{}
			}
		}
	}
	if s.activity != nil {
		items, err := s.activity.ListUserClients(ctx, userID)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if clientID := strings.TrimSpace(item.ClientID); clientID != "" {
				seen[clientID] = struct{}{}
			}
		}
	}
	clientIDs := make([]string, 0, len(seen))
	for clientID := range seen {
		clientIDs = append(clientIDs, clientID)
	}
	sort.Strings(clientIDs)
	return clientIDs, nil
}

// UnbindWallet removes one wallet binding from an identity user.
// UnbindWallet 从身份用户上解绑一个钱包。
func (s *Service) UnbindWallet(ctx context.Context, req UnbindRequest) error {
	userID, bindingID, err := normalizeBindingInput(req)
	if err != nil {
		return err
	}
	if err := s.wallets.DeleteByID(ctx, userID, bindingID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return domain.NewError(ErrBindingNotFound, "wallet binding not found")
		}
		return err
	}
	return nil
}

// UnbindOAuthAccount removes one OAuth account binding from an identity user.
// UnbindOAuthAccount 从身份用户上解绑一个第三方账号。
func (s *Service) UnbindOAuthAccount(ctx context.Context, req UnbindRequest) error {
	userID, bindingID, err := normalizeBindingInput(req)
	if err != nil {
		return err
	}
	if err := s.accounts.DeleteByID(ctx, userID, bindingID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return domain.NewError(ErrBindingNotFound, "oauth account binding not found")
		}
		return err
	}
	return nil
}

// recordSecurityEvent writes admin security audit data without blocking the main change.
// recordSecurityEvent 以尽力而为方式记录管理端安全审计，审计失败不影响主操作。
func (s *Service) recordSecurityEvent(ctx context.Context, event audit.SecurityEvent) {
	if s.activity == nil {
		return
	}
	_ = s.activity.RecordSecurityEvent(ctx, &event)
}

// normalizeBindingInput validates user and binding ids for unlink operations.
// normalizeBindingInput 校验解绑操作中的用户 ID 和绑定 ID。
func normalizeBindingInput(req UnbindRequest) (string, string, error) {
	userID := strings.TrimSpace(req.UserID)
	bindingID := strings.TrimSpace(req.BindingID)
	if userID == "" || bindingID == "" {
		return "", "", domain.NewError(ErrInvalidInput, "user_id and binding_id are required")
	}
	return userID, bindingID, nil
}

// normalizePage returns bounded pagination values for management lists.
// normalizePage 返回受限制的分页参数，避免管理接口一次性查询过多数据。
func normalizePage(page int, pageSize int) (int, int) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

// validStatus reports whether a user status is accepted by management APIs.
// validStatus 判断管理接口是否接受该用户状态。
func validStatus(status user.Status) bool {
	return status == user.StatusActive || status == user.StatusSuspended || status == user.StatusDeleted
}
