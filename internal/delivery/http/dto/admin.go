package dto

// AdminLoginRequest is the request body for management-console login.
// AdminLoginRequest 是认证管理后台登录请求体。
type AdminLoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

// AdminLoginResponse contains the management session credential used by the console.
// AdminLoginResponse 返回管理后台后续调用接口所需的会话凭证。
type AdminLoginResponse struct {
	TokenType  string `json:"token_type"`
	AdminToken string `json:"admin_token"`
}

type AdminCreateUserRequest struct {
	Email    string `json:"email" binding:"required"`
	Username string `json:"username"`
	Password string `json:"password" binding:"required"`
}

// AdminUserResponse is the management view of an identity user.
// AdminUserResponse 是身份用户的管理视图。
type AdminUserResponse struct {
	ID           string                      `json:"id"`
	Username     string                      `json:"username"`
	Email        string                      `json:"email,omitempty"`
	Phone        string                      `json:"phone,omitempty"`
	Avatar       string                      `json:"avatar,omitempty"`
	Status       string                      `json:"status"`
	LoginMethods []string                    `json:"login_methods"`
	Wallets      []AdminWalletResponse       `json:"wallets,omitempty"`
	Accounts     []AdminOAuthAccountResponse `json:"oauth_accounts,omitempty"`
	LastLoginAt  string                      `json:"last_login_at,omitempty"`
	CreatedAt    string                      `json:"created_at"`
	UpdatedAt    string                      `json:"updated_at"`
}

// AdminUserListResponse is the paginated identity-user list response.
// AdminUserListResponse 是分页身份用户列表响应。
type AdminUserListResponse struct {
	Items    []AdminUserResponse `json:"items"`
	Total    int64               `json:"total"`
	Page     int                 `json:"page"`
	PageSize int                 `json:"page_size"`
}

// AdminUpdateUserStatusRequest is the request body for changing identity status.
// AdminUpdateUserStatusRequest 是修改身份用户状态的请求体。
type AdminUpdateUserStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

// AdminSetUserPasswordRequest is the request body for admin password reset.
// AdminSetUserPasswordRequest 是管理后台重置身份用户密码的请求体。
type AdminSetUserPasswordRequest struct {
	Password string `json:"password" binding:"required,min=8"`
}

// AdminResetLoginRateLimitRequest optionally scopes a reset to one application client.
// AdminResetLoginRateLimitRequest 可选指定只清除某个接入应用的登录限流。
type AdminResetLoginRateLimitRequest struct {
	ClientID string `json:"client_id"`
}

// AdminResetLoginRateLimitResponse describes counters removed by an admin action.
// AdminResetLoginRateLimitResponse 返回本次实际清除的计数及应用范围。
type AdminResetLoginRateLimitResponse struct {
	Cleared   int      `json:"cleared"`
	ClientIDs []string `json:"client_ids"`
}

// AdminUserClientResponse describes one business system a user has logged into.
// AdminUserClientResponse 描述用户登录过的一个业务系统。
type AdminUserClientResponse struct {
	ClientID     string `json:"client_id"`
	FirstLoginAt string `json:"first_login_at"`
	LastLoginAt  string `json:"last_login_at"`
	LoginCount   int64  `json:"login_count"`
	Status       string `json:"status"`
}

// AdminWalletResponse describes one wallet binding.
// AdminWalletResponse 描述一个钱包绑定关系。
type AdminWalletResponse struct {
	ID         string `json:"id"`
	ChainType  string `json:"chain_type"`
	Address    string `json:"address"`
	IsPrimary  bool   `json:"is_primary"`
	VerifiedAt string `json:"verified_at"`
	CreatedAt  string `json:"created_at"`
}

// AdminOAuthAccountResponse describes one third-party account binding.
// AdminOAuthAccountResponse 描述一个第三方账号绑定关系。
type AdminOAuthAccountResponse struct {
	ID                string `json:"id"`
	Provider          string `json:"provider"`
	ProviderSubject   string `json:"provider_subject"`
	ProviderEmail     string `json:"provider_email,omitempty"`
	ProviderUsername  string `json:"provider_username,omitempty"`
	ProviderAvatarURL string `json:"provider_avatar_url,omitempty"`
	CreatedAt         string `json:"created_at"`
}

// AdminUserDetailResponse aggregates identity, client, wallet, and OAuth data.
// AdminUserDetailResponse 聚合身份、业务系统、钱包和第三方账号数据。
type AdminUserDetailResponse struct {
	User     AdminUserResponse           `json:"user"`
	Clients  []AdminUserClientResponse   `json:"clients"`
	Wallets  []AdminWalletResponse       `json:"wallets"`
	Accounts []AdminOAuthAccountResponse `json:"accounts"`
	Sessions []AdminSessionResponse      `json:"sessions"`
}

// AdminSessionResponse is the management view of one refresh-token session.
// AdminSessionResponse 是单个刷新令牌会话的管理视图。
type AdminSessionResponse struct {
	ID         string `json:"id"`
	UserID     string `json:"user_id"`
	ClientID   string `json:"client_id"`
	IP         string `json:"ip,omitempty"`
	UserAgent  string `json:"user_agent,omitempty"`
	Active     bool   `json:"active"`
	Current    bool   `json:"current"`
	ExpiresAt  string `json:"expires_at"`
	RevokedAt  string `json:"revoked_at,omitempty"`
	LastUsedAt string `json:"last_used_at,omitempty"`
	CreatedAt  string `json:"created_at"`
}

// AdminSessionListResponse is the token-session list response.
// AdminSessionListResponse 是 token 会话列表响应。
type AdminSessionListResponse struct {
	Items []AdminSessionResponse `json:"items"`
}

// AdminRevokeSessionsResponse describes revoked session count.
// AdminRevokeSessionsResponse 描述已吊销的会话数量。
type AdminRevokeSessionsResponse struct {
	Revoked int64 `json:"revoked"`
}

// AdminLoginLogResponse is the management view of one login audit event.
// AdminLoginLogResponse 是单条登录审计事件的管理视图。
type AdminLoginLogResponse struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id"`
	ClientID    string `json:"client_id"`
	LoginMethod string `json:"login_method"`
	IP          string `json:"ip,omitempty"`
	UserAgent   string `json:"user_agent,omitempty"`
	Success     bool   `json:"success"`
	FailureCode string `json:"failure_code,omitempty"`
	CreatedAt   string `json:"created_at"`
}

// AdminLoginLogListResponse is the paginated login-log response.
// AdminLoginLogListResponse 是分页登录日志响应。
type AdminLoginLogListResponse struct {
	Items    []AdminLoginLogResponse `json:"items"`
	Total    int64                   `json:"total"`
	Page     int                     `json:"page"`
	PageSize int                     `json:"page_size"`
}

// AdminSecurityEventResponse is the management view of one sensitive-operation event.
// AdminSecurityEventResponse 是单条敏感操作审计事件的管理视图。
type AdminSecurityEventResponse struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id"`
	EventType   string `json:"event_type"`
	TargetType  string `json:"target_type,omitempty"`
	TargetID    string `json:"target_id,omitempty"`
	IP          string `json:"ip,omitempty"`
	UserAgent   string `json:"user_agent,omitempty"`
	Success     bool   `json:"success"`
	FailureCode string `json:"failure_code,omitempty"`
	CreatedAt   string `json:"created_at"`
}

// AdminSecurityEventListResponse is the paginated security-event response.
// AdminSecurityEventListResponse 是分页安全操作审计响应。
type AdminSecurityEventListResponse struct {
	Items    []AdminSecurityEventResponse `json:"items"`
	Total    int64                        `json:"total"`
	Page     int                          `json:"page"`
	PageSize int                          `json:"page_size"`
}
