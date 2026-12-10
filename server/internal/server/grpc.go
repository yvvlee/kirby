package server

import (
	"strconv"
	"time"

	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/middleware/selector"
	kratosgrpc "github.com/go-kratos/kratos/v3/transport/grpc"

	"github.com/yvvlee/kirby/server/api/runtime"
	adminmiddleware "github.com/yvvlee/kirby/server/internal/middleware"
)

// NewGRPCServer registers the runtime service and its authentication boundary.
func NewGRPCServer(deps *Dependencies) *kratosgrpc.Server {
	limits := deps.Config.GetRateLimit().WithDefaults()
	runtimeRate := adminmiddleware.RateLimit(deps.RateLimiter, "runtime", rateLimitQuota(limits.GetRuntime()), adminmiddleware.RuntimeIdentityWithResolver(deps.ClientIPs))
	runtimeGRPCSelector := selector.Server(runtimeRate).Path(runtime.OperationApiConfig).Build()
	grpcServer := kratosgrpc.NewServer(
		kratosgrpc.Address(":"+strconv.Itoa(int(deps.Config.GetGrpc().GetPort()))),
		kratosgrpc.Timeout(time.Duration(deps.Config.GetGrpc().GetTimeout())*time.Millisecond),
		kratosgrpc.Middleware(
			recovery.Recovery(),
			adminmiddleware.ValidateRequest(),
			adminmiddleware.TransportLog(deps.Logger),
			runtimeGRPCSelector,
		),
		kratosgrpc.UnaryInterceptor(adminmiddleware.UnaryAPIKey),
	)
	runtime.RegisterApiServer(grpcServer, deps.Runtime)
	return grpcServer
}
