package service

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"strings"
	"time"

	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/protobuf/types/known/emptypb"

	adminv1 "github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/auth/passwordpolicy"
	"github.com/yvvlee/kirby/server/internal/httputil"
	"github.com/yvvlee/kirby/server/internal/logic"
	adminmiddleware "github.com/yvvlee/kirby/server/internal/middleware"
	"github.com/yvvlee/kirby/server/internal/repository"
	commonv1 "github.com/yvvlee/kirby/server/proto/common"
	errorsv1 "github.com/yvvlee/kirby/server/proto/errors"
)

type authLogic interface {
	Login(ctx context.Context, username, plainPassword, clientIP string) (*logic.AuthResult, error)
	Register(ctx context.Context, username, nickname, email, password string) (*logic.AuthResult, error)
	Refresh(ctx context.Context, refreshToken string) (*logic.AuthResult, error)
	Logout(ctx context.Context, refreshToken string) error
	Me(ctx context.Context, userID int64) (*logic.AuthProfile, error)
}

// AuthService adapts authentication logic to HTTP handlers.
type AuthService struct {
	authLogic authLogic
	clientIPs *httputil.ClientIPResolver
}

var _ adminv1.AuthServiceHTTPServer = (*AuthService)(nil)

// NewAuthService wires authentication with the shared client IP resolver.
func NewAuthService(clientIPs *httputil.ClientIPResolver, authLogic *logic.AuthLogic) *AuthService {
	return &AuthService{
		authLogic: authLogic,
		clientIPs: clientIPs,
	}
}

// Register creates an account while public registration is enabled.
func (s *AuthService) Register(ctx context.Context, request *adminv1.RegisterRequest) (*adminv1.LoginReply, error) {
	if err := passwordpolicy.Validate(request.Password); err != nil {
		return nil, errorsv1.ErrorPasswordPolicyViolation("%s", err.Error())
	}
	result, err := s.authLogic.Register(ctx, request.Username, request.Nickname, request.Email, request.Password)
	if err != nil {
		return nil, authAPIError(ctx, err)
	}
	return loginReply(result.AccessToken, result.RefreshToken, result.AccessTTL, result.User)
}

// Login authenticates credentials and returns access and refresh tokens.
func (s *AuthService) Login(ctx context.Context, request *adminv1.LoginRequest) (*adminv1.LoginReply, error) {
	identifier := strings.TrimSpace(request.Username)
	if identifier == "" || request.Password == "" {
		return nil, authenticationFailed()
	}
	clientIP := "unknown"
	if httpRequest, ok := kratoshttp.RequestFromServerContext(ctx); ok {
		clientAddress, err := s.clientIPs.Resolve(httpRequest)
		if err != nil {
			return nil, errorsv1.ErrorBadRequest("client address is invalid")
		}
		clientIP = clientAddress.String()
	}
	result, err := s.authLogic.Login(ctx, identifier, request.Password, clientIP)
	if err != nil {
		return nil, authAPIError(ctx, err)
	}
	return loginReply(result.AccessToken, result.RefreshToken, result.AccessTTL, result.User)
}

// Refresh rotates the refresh token and returns a fresh access token.
func (s *AuthService) Refresh(ctx context.Context, request *adminv1.RefreshRequest) (*adminv1.LoginReply, error) {
	token := strings.TrimSpace(request.GetRefreshToken())
	if token == "" {
		return nil, authenticationFailed()
	}
	result, err := s.authLogic.Refresh(ctx, token)
	if err != nil {
		return nil, authAPIError(ctx, err)
	}
	return loginReply(result.AccessToken, result.RefreshToken, result.AccessTTL, result.User)
}

// Logout revokes the session associated with the presented refresh token.
func (s *AuthService) Logout(ctx context.Context, request *adminv1.LogoutRequest) (*emptypb.Empty, error) {
	if token := strings.TrimSpace(request.GetRefreshToken()); token != "" {
		if err := s.authLogic.Logout(ctx, token); err != nil {
			return nil, authAPIError(ctx, err)
		}
	}
	return &emptypb.Empty{}, nil
}

// Me returns the authenticated account with its visible environments.
func (s *AuthService) Me(ctx context.Context, _ *emptypb.Empty) (*adminv1.MeReply, error) {
	principal, ok := adminmiddleware.PrincipalFromContext(ctx)
	if !ok {
		return nil, authenticationFailed()
	}
	profile, err := s.authLogic.Me(ctx, principal.UserID)
	if err != nil {
		return nil, authAPIError(ctx, err)
	}
	return &adminv1.MeReply{
		User:         profile.User,
		Environments: profile.Environments,
	}, nil
}

func authenticationFailed() error {
	return errorsv1.ErrorAuthFailed("authentication failed")
}

func loginReply(accessToken, refreshToken string, ttl time.Duration, user *commonv1.User) (*adminv1.LoginReply, error) {
	seconds := ttl / time.Second
	if seconds < 0 || seconds > math.MaxUint32 {
		return nil, errorsv1.ErrorInternal("token lifetime exceeds supported range")
	}
	return &adminv1.LoginReply{
		AccessToken:  accessToken,
		ExpiresIn:    uint32(seconds),
		User:         user,
		RefreshToken: refreshToken,
	}, nil
}

func authAPIError(ctx context.Context, err error) error {
	if errors.Is(err, repository.ErrKeyConflict) {
		return errorsv1.ErrorUserAlreadyExists("username or email already exists")
	}
	mapped := apiError(err)
	if errorsv1.IsInternal(mapped) || errorsv1.IsDatabaseError(mapped) {
		slog.ErrorContext(ctx, "authenticate request", "operation", "authenticate request", "error", err)
		return errorsv1.ErrorInternal("authentication is unavailable")
	}
	return mapped
}
