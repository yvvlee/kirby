package server

import (
	"context"
	"strconv"
	"time"

	kratosmiddleware "github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/middleware/selector"
	kratosgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	"google.golang.org/grpc/metadata"

	runtimev1 "github.com/yvvlee/kirby/server/api/runtime"
	"github.com/yvvlee/kirby/server/internal/i18n"
	adminmiddleware "github.com/yvvlee/kirby/server/internal/middleware"
)

// NewGRPCServer registers the runtime service and its authentication boundary.
//
// Parameters: deps supplies configuration, services, storage, and logging.
// Returns: the configured Kratos gRPC server with managed health and lifecycle.
// Throws: none.
func NewGRPCServer(deps *Dependencies) *kratosgrpc.Server {
	runtimeRate := adminmiddleware.FixedWindowRateLimit(deps.Cache, "runtime", runtimeRateLimit, rateWindow, adminmiddleware.RuntimeIdentity)
	runtimeGRPCSelector := selector.Server(runtimeRate).Path(runtimev1.OperationApiConfig).Build()
	grpcServer := kratosgrpc.NewServer(
		kratosgrpc.Address(":"+strconv.Itoa(deps.Config.GRPC.Port)),
		kratosgrpc.Timeout(time.Duration(deps.Config.GRPC.Timeout)*time.Millisecond),
		kratosgrpc.Middleware(
			localizeGRPC,
			recovery.Recovery(),
			adminmiddleware.ValidateRequest(),
			adminmiddleware.TransportLog(deps.Logger),
			runtimeGRPCSelector,
		),
		kratosgrpc.UnaryInterceptor(adminmiddleware.UnaryAPIKey),
	)
	registerGRPC(grpcServer, deps.Runtime)
	return grpcServer
}

func registerGRPC(server *kratosgrpc.Server, runtimeService runtimev1.ApiServer) {
	runtimev1.RegisterApiServer(server, runtimeService)
}

// Translation wraps all other middleware so validation, rate limits, and
// authentication failures use the same language as service errors.
func localizeGRPC(next kratosmiddleware.Handler) kratosmiddleware.Handler {
	return func(ctx context.Context, request any) (any, error) {
		reply, err := next(ctx, request)
		incoming, _ := metadata.FromIncomingContext(ctx)
		return reply, localizeGRPCError(err, incoming)
	}
}

func localizeGRPCError(err error, incoming metadata.MD) error {
	languages := incoming.Get("accept-language")
	language := ""
	if len(languages) > 0 {
		language = languages[0]
	}
	return i18n.LocalizeError(err, i18n.Negotiate(language))
}
