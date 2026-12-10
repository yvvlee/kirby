package middleware

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	kratosmiddleware "github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"

	"github.com/yvvlee/kirby/server/internal/httputil"
)

// TransportLog assigns a request ID and logs only transport metadata.
//
// Parameters: logger is the process logger.
// Returns: middleware that logs duration, operation, and status.
// Throws: propagates downstream handler errors.
func TransportLog(logger *slog.Logger) kratosmiddleware.Middleware {
	return func(next kratosmiddleware.Handler) kratosmiddleware.Handler {
		return func(ctx context.Context, request any) (reply any, err error) {
			serverTransport, ok := transport.FromServerContext(ctx)
			if !ok {
				return next(ctx, request)
			}
			requestID := serverTransport.RequestHeader().Get(httputil.RequestIDHeader)
			if !httputil.ValidRequestID(requestID) {
				requestID = uuid.New().String()
			}
			serverTransport.RequestHeader().Set(httputil.RequestIDHeader, requestID)
			serverTransport.ReplyHeader().Set(httputil.RequestIDHeader, requestID)
			started := time.Now()
			reply, err = next(ctx, request)
			logger.InfoContext(ctx, "transport request", "request_id", requestID, "kind", serverTransport.Kind().String(), "operation", serverTransport.Operation(), "duration", time.Since(started), "error", err)
			return reply, err
		}
	}
}
