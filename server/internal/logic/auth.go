package logic

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	authjwt "github.com/yvvlee/kirby/server/internal/auth/jwt"
	"github.com/yvvlee/kirby/server/internal/auth/password"
	authsession "github.com/yvvlee/kirby/server/internal/auth/session"
	"github.com/yvvlee/kirby/server/internal/conf"
	"github.com/yvvlee/kirby/server/internal/converter"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/proto/common"
	"github.com/yvvlee/kirby/server/proto/errs"
)

const (
	refreshTokenTTL = 7 * 24 * time.Hour
)

var (
	ErrRegistrationDisabled = errs.ErrorRegistrationDisabled("self registration is disabled")
	ErrAuthFailed           = errs.ErrorAuthFailed("authentication failed")
	ErrAuthUnavailable      = errs.ErrorInternal("authentication is unavailable")
	ErrAuthRateLimited      = errs.ErrorAuthRateLimited("too many authentication attempts")
)

type AuthResult struct {
	AccessToken      string
	AccessTTL        time.Duration
	User             *common.User
	RefreshToken     string
	RefreshExpiresAt time.Time
	ClearRefresh     bool
}

type AuthProfile struct {
	User         *common.User
	Environments []*common.Environment
}

type AuthLogic struct {
	environments repository.EnvironmentRepository
	users        repository.UserRepository
	refresh      repository.RefreshTokenRepository
	rateLimiter  infra.RateLimiter
	loginLimit   infra.RateLimit
	passwords    password.Hasher
	tokens       *authjwt.Manager
	transactions infra.Transactor
	refreshTTL   time.Duration
	dummyHash    string
	settings     repository.ApplicationSettingsRepository
}

// NewAuthLogic constructs AuthLogic with explicit application dependencies.
//
//revive:disable-next-line:argument-limit Wire constructors list their injected dependencies explicitly.
func NewAuthLogic(
	cfg *conf.Config,
	users repository.UserRepository,
	refresh repository.RefreshTokenRepository,
	rateLimiter infra.RateLimiter,
	transactions infra.Transactor,
	hasher password.Hasher,
	tokens *authjwt.Manager,
	settings repository.ApplicationSettingsRepository,
	environments repository.EnvironmentRepository,
) (*AuthLogic, error) {
	if time.Duration(cfg.GetJwt().GetRefreshTtl())*time.Millisecond != refreshTokenTTL {
		return nil, fmt.Errorf("refresh TTL must be %s", refreshTokenTTL)
	}
	if time.Duration(cfg.GetJwt().GetRefreshTtl())*time.Millisecond <= tokens.AccessTTL() {
		return nil, fmt.Errorf("refresh TTL must be greater than access TTL")
	}
	dummyHash, err := hasher.Hash("kirby-dummy-password-that-is-never-valid")
	if err != nil {
		return nil, fmt.Errorf("create constant-work password hash: %w", err)
	}
	loginRule := cfg.GetRateLimit().WithDefaults().GetLogin()
	return &AuthLogic{
		environments: environments,
		users:        users,
		settings:     settings,
		refresh:      refresh,
		rateLimiter:  rateLimiter,
		loginLimit: infra.RateLimit{
			Rate:   int(loginRule.GetRate()),
			Burst:  int(loginRule.GetBurst()),
			Period: loginRule.WindowDuration(),
		},
		passwords:    hasher,
		tokens:       tokens,
		transactions: transactions,
		refreshTTL:   time.Duration(cfg.GetJwt().GetRefreshTtl()) * time.Millisecond,
		dummyHash:    dummyHash,
	}, nil
}

// Register creates an account only while public registration is enabled.
// Parameters: ctx carries cancellation and identity; remaining inputs identify the requested operation.
// Returns: the operation result or an error when authorization or persistence fails.
// Throws: none; errors are returned.
func (l *AuthLogic) Register(ctx context.Context, username, nickname, email, plainPassword string) (*AuthResult, error) {
	settings, err := l.settings.Get(ctx, defaultSettingsID)
	if err != nil {
		return nil, authUnavailable("read registration settings", err)
	}
	if settings == nil {
		return nil, repository.Missing("application settings")
	}
	if !settings.AllowSelfRegistration {
		return nil, ErrRegistrationDisabled
	}
	username = strings.ToLower(strings.TrimSpace(username))
	nickname = strings.TrimSpace(nickname)
	email = strings.ToLower(strings.TrimSpace(email))
	if username == "" || nickname == "" || email == "" || plainPassword == "" {
		return nil, ErrAuthFailed
	}
	hash, err := l.passwords.Hash(plainPassword)
	if err != nil {
		return nil, authUnavailable("hash registration password", err)
	}
	user := &model.User{
		Username:     username,
		Nickname:     nickname,
		Email:        email,
		PasswordHash: hash,
		Enabled:      true,
	}
	if err := writeModel("user", l.users.Insert, ctx, user); err != nil {
		return nil, err
	}
	return l.createSession(ctx, user)
}

// Login issues credentials only after password verification and session persistence succeed.
//
// Parameters: ctx controls authentication; username and plainPassword are login credentials; clientIP scopes the attempt limit.
// Returns: access and refresh credentials with the account, or ErrAuthFailed, ErrAuthRateLimited, or ErrAuthUnavailable with its cause.
// Throws: none; failures are returned as errors.
func (l *AuthLogic) Login(ctx context.Context, username, plainPassword, clientIP string) (*AuthResult, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" || plainPassword == "" {
		return nil, ErrAuthFailed
	}
	limitKey := loginRateKey(username, clientIP)
	if err := l.checkLoginLimit(ctx, limitKey); err != nil {
		return nil, err
	}
	user, err := l.verifyLogin(ctx, username, plainPassword)
	if err != nil {
		return nil, err
	}
	result, err := l.createSession(ctx, user)
	if err != nil {
		return nil, err
	}
	if err := l.rateLimiter.Reset(ctx, limitKey); err != nil {
		revokeErr := l.revokeSession(ctx, authsession.Hash(result.RefreshToken), time.Now().UTC())
		return nil, authUnavailable("clear login rate limit", errors.Join(err, revokeErr))
	}
	return result, nil
}

func (l *AuthLogic) checkLoginLimit(ctx context.Context, key string) error {
	res, err := l.rateLimiter.Allow(ctx, key, l.loginLimit)
	if err != nil {
		return authUnavailable("increment login rate limit", err)
	}
	if !res.Allowed {
		return ErrAuthRateLimited
	}
	return nil
}

func (l *AuthLogic) verifyLogin(ctx context.Context, username, plainPassword string) (*model.User, error) {
	user, findErr := l.users.FindByIdentifier(ctx, username)
	if findErr != nil {
		return nil, authUnavailable("find login user", findErr)
	}
	encodedHash := l.dummyHash
	if user != nil {
		encodedHash = user.PasswordHash
	}
	matched, err := l.passwords.Verify(encodedHash, plainPassword)
	if err != nil {
		return nil, authUnavailable("verify login password", err)
	}
	if user == nil || !matched || !user.Enabled {
		return nil, ErrAuthFailed
	}
	return user, nil
}

func (l *AuthLogic) createSession(ctx context.Context, user *model.User) (*AuthResult, error) {
	now := time.Now().UTC()
	plainRefresh, refreshHash, err := authsession.Generate()
	if err != nil {
		return nil, authUnavailable("generate login session", err)
	}
	refreshToken := &model.RefreshToken{
		UserID:    user.ID,
		SessionID: uuid.New().String(),
		TokenHash: refreshHash,
		ExpiresAt: now.Add(l.refreshTTL),
	}
	accessToken, _, err := l.tokens.Issue(user.ID, refreshToken.SessionID)
	if err != nil {
		return nil, authUnavailable("issue login access token", err)
	}
	err = l.transactions.TX(ctx, func(txctx context.Context) error {
		err := l.persistSession(txctx, refreshToken, now)
		return err
	})
	if errors.Is(err, repository.ErrUserNotFound) {
		return nil, ErrAuthFailed
	}
	if err != nil {
		return nil, authUnavailable("persist login session", err)
	}
	protoUser, err := converter.UserToProto(user)
	if err != nil {
		return nil, authUnavailable("convert login account", err)
	}
	return &AuthResult{
		AccessToken:      accessToken,
		AccessTTL:        l.tokens.AccessTTL(),
		User:             protoUser,
		RefreshToken:     plainRefresh,
		RefreshExpiresAt: refreshToken.ExpiresAt,
	}, nil
}

// Refresh rotates the refresh credential and treats failed mandatory revocation as unavailable authentication.
//
// Parameters: ctx controls authentication; refreshToken is the browser credential.
// Returns: replacement credentials, or an authentication error; ClearRefresh requests cookie removal after invalidation.
// Throws: none; failures are returned as errors.
func (l *AuthLogic) Refresh(ctx context.Context, refreshToken string) (*AuthResult, error) {
	now := time.Now().UTC()
	plainNext, nextHash, err := authsession.Generate()
	if err != nil {
		return nil, authUnavailable("generate replacement session token", err)
	}
	next := &model.RefreshToken{
		TokenHash: nextHash,
		ExpiresAt: now.Add(l.refreshTTL),
	}
	rotated, err := l.rotateRefresh(ctx, authsession.Hash(refreshToken), next, now)
	if err != nil {
		return refreshFailure(err)
	}
	result, err := l.refreshedAccess(ctx, rotated, plainNext)
	if err == nil {
		return result, nil
	}
	if revokeErr := l.revokeSession(ctx, rotated.TokenHash, now); revokeErr != nil {
		return &AuthResult{ClearRefresh: true}, authUnavailable("revoke failed refresh session", errors.Join(err, revokeErr))
	}
	return &AuthResult{ClearRefresh: true}, err
}

func (l *AuthLogic) rotateRefresh(ctx context.Context, tokenHash []byte, next *model.RefreshToken, now time.Time) (*model.RefreshToken, error) {
	var rotated *model.RefreshToken
	err := l.transactions.TX(ctx, func(txctx context.Context) error {
		var err error
		rotated, err = l.rotateSession(txctx, tokenHash, next, now)
		return err
	})
	if !errors.Is(err, repository.ErrRefreshTokenReplay) {
		return rotated, err
	}
	// The rejected rotation rolls back. Its replay revocation must commit separately.
	if revokeErr := l.revokeSession(ctx, tokenHash, now); revokeErr != nil {
		return nil, authUnavailable("revoke replayed session", errors.Join(err, revokeErr))
	}
	return nil, err
}

func refreshFailure(err error) (*AuthResult, error) {
	if errors.Is(err, ErrAuthUnavailable) {
		return &AuthResult{ClearRefresh: true}, err
	}
	if errors.Is(err, repository.ErrRefreshTokenNotFound) || errors.Is(err, repository.ErrRefreshTokenExpired) || errors.Is(err, repository.ErrRefreshTokenReplay) {
		return &AuthResult{ClearRefresh: true}, ErrAuthFailed
	}
	return nil, authUnavailable("rotate refresh session", err)
}

func (l *AuthLogic) refreshedAccess(ctx context.Context, token *model.RefreshToken, plainRefresh string) (*AuthResult, error) {
	user, err := l.activeUser(ctx, token.UserID)
	if err != nil {
		return nil, err
	}
	accessToken, _, err := l.tokens.Issue(user.ID, token.SessionID)
	if err != nil {
		return nil, authUnavailable("issue refreshed access token", err)
	}
	protoUser, err := converter.UserToProto(user)
	if err != nil {
		return nil, authUnavailable("convert refreshed account", err)
	}
	return &AuthResult{
		AccessToken:      accessToken,
		AccessTTL:        l.tokens.AccessTTL(),
		User:             protoUser,
		RefreshToken:     plainRefresh,
		RefreshExpiresAt: token.ExpiresAt,
	}, nil
}

func (l *AuthLogic) revokeSession(ctx context.Context, tokenHash []byte, now time.Time) error {
	return l.transactions.TX(ctx, func(txctx context.Context) error {
		err := l.revokeSessionTokens(txctx, tokenHash, now)
		return err
	})
}

// Logout revokes the entire browser refresh session in a transaction.
//
// Parameters: ctx controls revocation; refreshToken identifies the browser session.
// Returns: nil for a revoked or unknown session, or ErrAuthUnavailable retaining the revocation cause.
// Throws: none; failures are returned as errors.
func (l *AuthLogic) Logout(ctx context.Context, refreshToken string) error {
	if err := l.revokeSession(ctx, authsession.Hash(refreshToken), time.Now().UTC()); err != nil {
		return authUnavailable("revoke logout session", err)
	}
	return nil
}

// Me rechecks the account and resolves its visible environments from persisted state.
//
// Parameters: ctx controls reads; userID is the authenticated token subject.
// Returns: the current account and environments, ErrAuthFailed, or ErrAuthUnavailable with its cause.
// Throws: none; failures are returned as errors.
func (l *AuthLogic) Me(ctx context.Context, userID int64) (*AuthProfile, error) {
	user, err := l.activeUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	environments, err := l.environments.ListForUser(ctx, user.ID)
	if err != nil {
		return nil, authUnavailable("list authenticated user environments", err)
	}
	protoUser, err := converter.UserToProto(user)
	if err != nil {
		return nil, authUnavailable("convert authenticated account", err)
	}
	protoEnvironments := make([]*common.Environment, 0, len(environments))
	for index := range environments {
		converted, err := converter.EnvironmentToProto(&environments[index])
		if err != nil {
			return nil, authUnavailable("convert authenticated environment", err)
		}
		protoEnvironments = append(protoEnvironments, converted)
	}
	return &AuthProfile{
		User:         protoUser,
		Environments: protoEnvironments,
	}, nil
}

func (l *AuthLogic) activeUser(ctx context.Context, userID int64) (*model.User, error) {
	user, err := l.users.Get(ctx, userID)
	if err != nil {
		return nil, authUnavailable("load authenticated user", err)
	}
	if user == nil || !user.Enabled {
		return nil, ErrAuthFailed
	}
	return user, nil
}

func authUnavailable(operation string, err error) error {
	return fmt.Errorf("%w: %s: %w", ErrAuthUnavailable, operation, err)
}

func loginRateKey(username, ip string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(username)) + "\x00" + ip))
	return "auth:login:" + fmt.Sprintf("%x", sum[:])
}
