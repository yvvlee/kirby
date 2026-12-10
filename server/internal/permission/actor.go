package permission

import (
	"context"
	"uuid"

	"github.com/go-kratos/kratos/v3/transport"

	"github.com/yvvlee/kirby/server/internal/httputil"
	adminmiddleware "github.com/yvvlee/kirby/server/internal/middleware"
)

type Actor struct {
	UserID    int64
	RequestID string
}

// ActorFromContext requires middleware-authenticated identity and creates a valid request correlation ID.
func ActorFromContext(ctx context.Context) (Actor, error) {
	principal, ok := adminmiddleware.PrincipalFromContext(ctx)
	if !ok || principal.UserID <= 0 {
		return Actor{}, ErrForbidden
	}
	requestID := ""
	if serverTransport, ok := transport.FromServerContext(ctx); ok {
		requestID = serverTransport.RequestHeader().Get(httputil.RequestIDHeader)
	}
	if !httputil.ValidRequestID(requestID) {
		requestID = uuid.New().String()
	}
	return Actor{
		UserID:    principal.UserID,
		RequestID: requestID,
	}, nil
}
