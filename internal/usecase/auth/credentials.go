package auth

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/open-wallet-auth/open-wallet-auth/internal/domain"
	"github.com/open-wallet-auth/open-wallet-auth/internal/domain/audit"
	"github.com/open-wallet-auth/open-wallet-auth/internal/domain/user"
	"github.com/open-wallet-auth/open-wallet-auth/internal/repository"
	"github.com/open-wallet-auth/open-wallet-auth/internal/usecase/clientaccess"
)

// Login verifies email/password credentials and issues a token pair.
// Login 校验邮箱密码并签发访问令牌与刷新令牌。
func (s *Service) Login(ctx context.Context, req LoginRequest) (*LoginResult, error) {
	req.ClientID = defaultClientID(req.ClientID)
	req.Email = strings.TrimSpace(req.Email)
	if err := s.checkLoginLimit(ctx, req.ClientID, req.Email); err != nil {
		return nil, err
	}

	client, err := s.clients.FindByClientID(ctx, req.ClientID)
	if err != nil || client == nil || !client.IsActive() {
		s.recordFailedLogin(ctx, "", req.ClientID, audit.LoginMethodPassword, ErrInvalidClient, req.IP, req.UserAgent)
		return nil, domain.NewError(ErrInvalidClient, "invalid client")
	}
	if err := clientaccess.ValidateReturnURI(client, req.ReturnURI, false); err != nil {
		return nil, domain.NewError("AUTH_INVALID_RETURN_URI", "回调地址未授权，请联系应用管理员")
	}

	u, err := s.users.FindByEmail(ctx, req.Email)
	if err != nil || u == nil || !u.IsActive() {
		userID := ""
		if u != nil {
			userID = u.ID
		}
		s.recordFailedLogin(ctx, userID, client.ClientID, audit.LoginMethodPassword, ErrInvalidCredentials, req.IP, req.UserAgent)
		return nil, domain.NewError(ErrInvalidCredentials, "invalid email or password")
	}

	passwordOK, err := s.verifyPassword(ctx, u.ID, u.PasswordHash, req.Password)
	if err != nil {
		return nil, err
	}
	if !passwordOK {
		s.recordFailedLogin(ctx, u.ID, client.ClientID, audit.LoginMethodPassword, ErrInvalidCredentials, req.IP, req.UserAgent)
		return nil, domain.NewError(ErrInvalidCredentials, "invalid email or password")
	}

	claims, err := s.authorizedClientClaims(ctx, u, client)
	if err != nil {
		s.recordFailedLogin(ctx, u.ID, client.ClientID, audit.LoginMethodPassword, errCode(err), req.IP, req.UserAgent)
		return nil, err
	}
	pair, err := s.issuer.IssuePair(ctx, claims)
	if err != nil {
		return nil, err
	}
	if err := s.storeRefreshToken(ctx, u.ID, client.ClientID, pair.RefreshToken, req.IP, req.UserAgent); err != nil {
		return nil, err
	}

	if err := s.users.UpdateLoginInfo(ctx, u.ID); err != nil {
		return nil, err
	}
	if err := s.recordSuccessfulLogin(ctx, u.ID, client.ClientID, audit.LoginMethodPassword, req.IP, req.UserAgent); err != nil {
		return nil, err
	}

	return &LoginResult{
		UserID:   u.ID,
		Username: u.Username,
		Email:    u.Email,
		Token:    pair,
	}, nil
}

// Register creates a password user and immediately issues a token pair.
// Register 创建邮箱密码用户，并在注册成功后直接签发 token。
func (s *Service) Register(ctx context.Context, req RegisterRequest) (*RegisterResult, error) {
	req.ClientID = defaultClientID(req.ClientID)
	req.Email = strings.TrimSpace(req.Email)
	req.Username = strings.TrimSpace(req.Username)

	if req.Email == "" || req.Password == "" {
		return nil, domain.NewError(ErrInvalidInput, "email and password are required")
	}
	if req.Username == "" {
		req.Username = strings.Split(req.Email, "@")[0]
	}

	client, err := s.clients.FindByClientID(ctx, req.ClientID)
	if err != nil || client == nil || !client.IsActive() {
		return nil, domain.NewError(ErrInvalidClient, "invalid client")
	}
	if err := clientaccess.ValidateReturnURI(client, req.ReturnURI, false); err != nil {
		return nil, domain.NewError("AUTH_INVALID_RETURN_URI", "回调地址未授权，请联系应用管理员")
	}

	existing, err := s.users.FindByEmail(ctx, req.Email)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	if existing != nil {
		return nil, domain.NewError(ErrEmailAlreadyExists, "email already exists")
	}

	hash, err := s.hasher.Hash(req.Password)
	if err != nil {
		return nil, err
	}

	u := &user.User{
		Username:     req.Username,
		Email:        req.Email,
		PasswordHash: hash,
		Status:       user.StatusActive,
	}
	if err := s.users.Create(ctx, u); err != nil {
		if errors.Is(err, repository.ErrEmailAlreadyExists) {
			return nil, domain.NewError(ErrEmailAlreadyExists, "email already exists")
		}
		return nil, err
	}

	claims, err := s.authorizedClientClaims(ctx, u, client)
	if err != nil {
		s.recordFailedLogin(ctx, u.ID, client.ClientID, audit.LoginMethodPassword, errCode(err), req.IP, req.UserAgent)
		return nil, err
	}
	pair, err := s.issuer.IssuePair(ctx, claims)
	if err != nil {
		return nil, err
	}
	if err := s.storeRefreshToken(ctx, u.ID, client.ClientID, pair.RefreshToken, req.IP, req.UserAgent); err != nil {
		return nil, err
	}
	if err := s.recordSuccessfulLogin(ctx, u.ID, client.ClientID, audit.LoginMethodPassword, req.IP, req.UserAgent); err != nil {
		return nil, err
	}

	return &RegisterResult{
		UserID:   u.ID,
		Username: u.Username,
		Email:    u.Email,
		Token:    pair,
	}, nil
}

// Refresh rotates a valid refresh token and returns a fresh token pair.
// Refresh 轮换有效刷新令牌，旧令牌吊销后签发新的 token 组合。
func (s *Service) Refresh(ctx context.Context, req RefreshRequest) (*RefreshResult, error) {
	raw := strings.TrimSpace(req.RefreshToken)
	if raw == "" {
		return nil, domain.NewError(ErrInvalidRefreshToken, "invalid refresh token")
	}

	refreshToken, err := s.refreshTokens.FindByHash(ctx, s.tokenHasher.HashToken(raw))
	if err != nil || refreshToken == nil {
		return nil, domain.NewError(ErrInvalidRefreshToken, "invalid refresh token")
	}
	now := time.Now().UTC()
	if refreshToken.IsRevoked() || refreshToken.IsExpired(now) {
		return nil, domain.NewError(ErrInvalidRefreshToken, "invalid refresh token")
	}

	u, err := s.users.FindByID(ctx, refreshToken.UserID)
	if err != nil || u == nil || !u.IsActive() {
		return nil, domain.NewError(ErrInvalidRefreshToken, "invalid refresh token")
	}

	client, err := s.clients.FindByClientID(ctx, refreshToken.ClientID)
	if err != nil || client == nil || !client.IsActive() {
		return nil, domain.NewError(ErrInvalidRefreshToken, "invalid refresh token")
	}

	claims, err := s.authorizedClientClaims(ctx, u, client)
	if err != nil {
		return nil, err
	}
	pair, err := s.issuer.IssuePair(ctx, claims)
	if err != nil {
		return nil, err
	}
	if err := s.rotateRefreshToken(ctx, refreshToken.ID, u.ID, client.ClientID, pair.RefreshToken, req.IP, req.UserAgent); err != nil {
		return nil, err
	}
	if err := s.recordSuccessfulLogin(ctx, u.ID, client.ClientID, audit.LoginMethodRefresh, req.IP, req.UserAgent); err != nil {
		return nil, err
	}

	return &RefreshResult{
		UserID:   u.ID,
		Username: u.Username,
		Email:    u.Email,
		Token:    pair,
	}, nil
}

// SessionStatus validates the central auth session without issuing a new token.
// SessionStatus 只校验中台登录会话，不签发新的业务 token。
func (s *Service) SessionStatus(ctx context.Context, req SessionStatusRequest) (*SessionStatusResult, error) {
	req.ClientID = defaultClientID(req.ClientID)
	if err := s.ensureActiveClient(ctx, req.ClientID); err != nil {
		return nil, err
	}
	u, _, err := s.validSessionUser(ctx, req.SessionToken)
	if err != nil {
		return nil, err
	}
	var methods []string
	if req.IncludeLoginMethods && u.PasswordHash == "" {
		bindings, err := s.loginBindings(ctx, u)
		if err != nil {
			return nil, err
		}
		if u.Phone != "" {
			methods = append(methods, "phone")
		}
		if len(bindings.wallets) > 0 {
			methods = append(methods, "wallet")
		}
		for _, account := range bindings.accounts {
			if !slices.Contains(methods, account.Provider) {
				methods = append(methods, account.Provider)
			}
		}
	}
	return &SessionStatusResult{
		LoginMethods: methods,
		HasPassword:  u.PasswordHash != "",
		Phone:        u.Phone, Avatar: u.Avatar,
		UserID:   u.ID,
		Username: u.Username,
		Email:    u.Email,
	}, nil
}

// LoginWithSession exchanges a valid central session for a client-scoped token pair.
// LoginWithSession 使用有效的中台会话为指定业务系统签发 token 组合。
func (s *Service) LoginWithSession(ctx context.Context, req SessionLoginRequest) (*SessionLoginResult, error) {
	req.ClientID = defaultClientID(req.ClientID)
	u, _, err := s.validSessionUser(ctx, req.SessionToken)
	if err != nil {
		return nil, err
	}

	client, err := s.clients.FindByClientID(ctx, req.ClientID)
	if err != nil || client == nil || !client.IsActive() {
		s.recordFailedLogin(ctx, u.ID, req.ClientID, audit.LoginMethodRefresh, ErrInvalidClient, req.IP, req.UserAgent)
		return nil, domain.NewError(ErrInvalidClient, "invalid client")
	}
	if err := clientaccess.ValidateReturnURI(client, req.ReturnURI, false); err != nil {
		return nil, domain.NewError("AUTH_INVALID_RETURN_URI", "回调地址未授权，请联系应用管理员")
	}

	claims, err := s.authorizedClientClaims(ctx, u, client)
	if err != nil {
		s.recordFailedLogin(ctx, u.ID, client.ClientID, audit.LoginMethodRefresh, errCode(err), req.IP, req.UserAgent)
		return nil, err
	}
	pair, err := s.issuer.IssuePair(ctx, claims)
	if err != nil {
		return nil, err
	}
	if err := s.storeRefreshToken(ctx, u.ID, client.ClientID, pair.RefreshToken, req.IP, req.UserAgent); err != nil {
		return nil, err
	}
	if err := s.users.UpdateLoginInfo(ctx, u.ID); err != nil {
		return nil, err
	}
	if err := s.recordSuccessfulLogin(ctx, u.ID, client.ClientID, audit.LoginMethodRefresh, req.IP, req.UserAgent); err != nil {
		return nil, err
	}

	return &SessionLoginResult{
		UserID:   u.ID,
		Username: u.Username,
		Email:    u.Email,
		Token:    pair,
	}, nil
}

// Logout revokes a refresh token so it can no longer be rotated.
// Logout 吊销刷新令牌，使其无法继续换取新的 token。
func (s *Service) Logout(ctx context.Context, req LogoutRequest) error {
	raw := strings.TrimSpace(req.RefreshToken)
	if raw == "" {
		return domain.NewError(ErrInvalidRefreshToken, "invalid refresh token")
	}

	refreshToken, err := s.refreshTokens.FindByHash(ctx, s.tokenHasher.HashToken(raw))
	if err != nil || refreshToken == nil {
		return domain.NewError(ErrInvalidRefreshToken, "invalid refresh token")
	}
	if refreshToken.IsRevoked() {
		return nil
	}
	return s.refreshTokens.Revoke(ctx, refreshToken.ID)
}
