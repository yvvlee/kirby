package server

import (
	"strconv"
	"time"

	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/middleware/selector"
	kratosgrpc "github.com/go-kratos/kratos/v3/transport/grpc"

	runtimev1 "github.com/yvvlee/kirby/server/api/runtime"
	adminmiddleware "github.com/yvvlee/kirby/server/internal/middleware"
)

// NewGRPCServer registers the runtime service and its authentication boundary.
func NewGRPCServer(deps *Dependencies) *kratosgrpc.Server {
	limits := deps.Config.RateLimit.WithDefaults()
	runtimeRate := adminmiddleware.RateLimit(deps.RateLimiter, "runtime", rateLimitQuota(limits.Runtime), adminmiddleware.RuntimeIdentityWithResolver(deps.ClientIPs))
	runtimeGRPCSelector := selector.Server(runtimeRate).Path(runtimev1.OperationApiConfig).Build()
	grpcServer := kratosgrpc.NewServer(
		kratosgrpc.Address(":"+strconv.Itoa(deps.Config.GRPC.Port)),
		kratosgrpc.Timeout(time.Duration(deps.Config.GRPC.Timeout)*time.Millisecond),
		kratosgrpc.Middleware(
			recovery.Recovery(),
			adminmiddleware.ValidateRequest(),
			adminmiddleware.TransportLog(deps.Logger),
			runtimeGRPCSelector,
		),
		kratosgrpc.UnaryInterceptor(adminmiddleware.UnaryAPIKey),
	)
	runtimev1.RegisterApiServer(grpcServer, deps.Runtime)
	return grpcServer
}
