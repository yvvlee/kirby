package middleware

import (
	"context"
	"errors"
	"strings"

	kratosmiddleware "github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"

	authjwt "github.com/yvvlee/kirby/server/internal/auth/jwt"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
	errorsv1 "github.com/yvvlee/kirby/server/proto/errors"
)

type principalKey struct{}

// Principal is the stable identity extracted from an access token. It has no
// environment or authorization claims.
type Principal struct {
	UserID    int64
	SessionID string
}

// PrincipalFromContext returns the authenticated administrator identity.
//
// Parameters: ctx is the incoming request context.
// Returns: the administrator principal and whether it exists.
// Throws: none.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalKey{}).(Principal)
	return principal, ok
}

type AccessTokenVerifier interface {
	Verify(encoded string) (*authjwt.Claims, error)
}

type AuthenticatedUserReader interface {
	Get(ctx context.Context, userID any) (*model.User, error)
}

// AdminAuth validates access JWTs and current user status. A later selector
// must omit this middleware from login and refresh endpoints.
//
// Parameters: tokens verifies access tokens; users reads current users.
// Returns: the authentication middleware.
// Throws: returns unauthorized, forbidden, or unavailable responses from the handler.
func AdminAuth(tokens AccessTokenVerifier, users AuthenticatedUserReader) kratosmiddleware.Middleware {
	return func(next kratosmiddleware.Handler) kratosmiddleware.Handler {
		return func(ctx context.Context, request any) (any, error) {
			serverTransport, ok := transport.FromServerContext(ctx)
			if !ok {
				return nil, errorsv1.ErrorAuthFailed("authentication failed")
			}
			parts := strings.Fields(serverTransport.RequestHeader().Get("Authorization"))
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				return nil, errorsv1.ErrorAuthFailed("authentication failed")
			}
			claims, err := tokens.Verify(parts[1])
			if err != nil {
				return nil, errorsv1.ErrorAuthFailed("authentication failed")
			}
			userID, err := claims.UserID()
			if err != nil {
				return nil, errorsv1.ErrorAuthFailed("authentication failed")
			}
			user, err := users.Get(ctx, userID)
			if err != nil {
				if errors.Is(err, repository.ErrUserNotFound) {
					return nil, errorsv1.ErrorAuthFailed("authentication failed")
				}
				return nil, errorsv1.ErrorInternal("authentication is unavailable")
			}
			if user == nil || !user.Enabled {
				return nil, errorsv1.ErrorAuthFailed("authentication failed")
			}
			if user.MustChangePassword && serverTransport.Operation() != "/kirby.admin.v1.UserService/UpdateUserPassword" {
				return nil, errorsv1.ErrorPasswordChangeRequired("password change required")
			}
			ctx = context.WithValue(ctx, principalKey{}, Principal{
				UserID:    userID,
				SessionID: claims.SessionID,
			})
			return next(ctx, request)
		}
	}
}
