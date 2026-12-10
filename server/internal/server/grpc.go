package server

import (
	"strconv"
	"time"

	"github.com/go-kratos/kratos/v3/middleware/recovery"
	kratosgrpc "github.com/go-kratos/kratos/v3/transport/grpc"

	"github.com/yvvlee/kirby/server/api/runtime"
	"github.com/yvvlee/kirby/server/internal/middleware"
)

// NewGRPCServer registers the runtime service and its authentication boundary.
func NewGRPCServer(deps *Dependencies) *kratosgrpc.Server {
	grpcServer := kratosgrpc.NewServer(
		kratosgrpc.Address(":"+strconv.Itoa(int(deps.Config.GetGrpc().GetPort()))),
		kratosgrpc.Timeout(time.Duration(deps.Config.GetGrpc().GetTimeout())*time.Millisecond),
		kratosgrpc.Middleware(
			recovery.Recovery(),
			middleware.ValidateRequest(),
			middleware.TransportLog(deps.Logger),
			deps.Selector.RuntimeGRPC(),
		),
		kratosgrpc.UnaryInterceptor(middleware.UnaryAPIKey),
	)
	runtime.RegisterApiServer(grpcServer, deps.Runtime)
	return grpcServer
}
