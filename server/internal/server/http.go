package server

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	"github.com/go-kratos/kratos/v3/middleware/selector"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/api/runtime"
	"github.com/yvvlee/kirby/server/internal/health"
	"github.com/yvvlee/kirby/server/internal/httputil"
	adminmiddleware "github.com/yvvlee/kirby/server/internal/middleware"
	"github.com/yvvlee/kirby/server/proto/errs"
)

// NewHTTPServer registers management, setup, runtime, health, and web routes.
func NewHTTPServer(deps *Dependencies, webHandler http.Handler, probe *health.Probe) (*kratoshttp.Server, error) {
	clientIPs := deps.ClientIPs
	if clientIPs == nil {
		var err error
		clientIPs, err = httputil.NewClientIPResolver(deps.Config.GetSecurity().GetTrustedProxies())
		if err != nil {
			return nil, err
		}
	}
	limits := deps.Config.GetRateLimit().WithDefaults()
	adminAuth := adminmiddleware.AdminAuth(deps.Tokens, deps.Users)
	adminRate := adminmiddleware.RateLimit(deps.RateLimiter, "admin", rateLimitQuota(limits.GetAdmin()), adminmiddleware.AuthorizationIdentityWithResolver(clientIPs))
	authRate := adminmiddleware.RateLimit(deps.RateLimiter, "auth", rateLimitQuota(limits.GetAuth()), adminmiddleware.ClientIdentityWithResolver(clientIPs))
	runtimeRate := adminmiddleware.RateLimit(deps.RateLimiter, "runtime", rateLimitQuota(limits.GetRuntime()), adminmiddleware.RuntimeIdentityWithResolver(clientIPs))

	adminSelector := selector.Server(adminRate, adminAuth).Match(func(_ context.Context, operation string) bool {
		return strings.HasPrefix(operation, "/kirby.admin.v1.") && !publicManagementOperation(operation)
	}).Build()
	authSelector := selector.Server(authRate).Path(admin.OperationAuthServiceRegister, admin.OperationAuthServiceLogin, admin.OperationAuthServiceRefresh, admin.OperationSetupServiceCreateInitialAdmin).Build()
	runtimeHTTPSelector := selector.Server(runtimeRate, adminmiddleware.HTTPAPIKey).Path(runtime.OperationApiConfig).Build()

	httpServer := kratoshttp.NewServer(
		kratoshttp.Address(":"+strconv.Itoa(int(deps.Config.GetHttp().GetPort()))),
		kratoshttp.Timeout(time.Duration(deps.Config.GetHttp().GetTimeout())*time.Millisecond),
		kratoshttp.Filter(HTTPBoundary(deps.Logger, deps.Config.GetObjectStorage().GetS3()), APIPrefix()),
		kratoshttp.Middleware(recovery.Recovery(), adminmiddleware.ValidateRequest(), authSelector, adminSelector, runtimeHTTPSelector),
		kratoshttp.NotFoundHandler(http.HandlerFunc(notFoundHandler)),
		kratoshttp.MethodNotAllowedHandler(http.HandlerFunc(methodNotAllowedHandler)),
	)
	registerHTTP(httpServer, deps)
	health.Register(httpServer, probe)
	registerWebRoutes(httpServer, webHandler)

	return httpServer, nil
}

func notFoundHandler(writer http.ResponseWriter, request *http.Request) {
	kratoshttp.DefaultErrorEncoder(writer, request, errs.ErrorNotFound("resource not found"))
}

func methodNotAllowedHandler(writer http.ResponseWriter, request *http.Request) {
	err := kratoserrors.New(http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
	kratoshttp.DefaultErrorEncoder(writer, request, err)
}

func publicManagementOperation(operation string) bool {
	switch operation {
	case admin.OperationSystemSettingsServiceGetRegistrationStatus,
		admin.OperationProjectInvitationServiceGetProjectInvitation,
		admin.OperationAuthServiceLogin,
		admin.OperationAuthServiceRegister,
		admin.OperationAuthServiceRefresh,
		admin.OperationAuthServiceLogout,
		admin.OperationSetupServiceGetSetupStatus,
		admin.OperationSetupServiceCreateInitialAdmin:
		return true
	default:
		return false
	}
}

func registerHTTP(server *kratoshttp.Server, deps *Dependencies) {
	admin.RegisterProjectInvitationServiceHTTPServer(server, deps.ProjectInvitations)
	admin.RegisterAuthServiceHTTPServer(server, deps.Auth)
	admin.RegisterSetupServiceHTTPServer(server, deps.Setup)
	admin.RegisterEnvironmentServiceHTTPServer(server, deps.Environments)
	admin.RegisterEnvironmentPermissionServiceHTTPServer(server, deps.EnvironmentPermissions)
	admin.RegisterUserServiceHTTPServer(server, deps.UsersService)
	admin.RegisterSystemSettingsServiceHTTPServer(server, deps.SystemSettings)
	admin.RegisterProjectMemberServiceHTTPServer(server, deps.ProjectMembers)
	admin.RegisterProjectServiceHTTPServer(server, deps.Projects)
	admin.RegisterConfigServiceHTTPServer(server, deps.Configs)
	admin.RegisterStructureServiceHTTPServer(server, deps.Structures)
	admin.RegisterEnumServiceHTTPServer(server, deps.Enums)
	admin.RegisterSnapshotServiceHTTPServer(server, deps.Snapshots)
	admin.RegisterPublicationServiceHTTPServer(server, deps.Publications)
	admin.RegisterAssetServiceHTTPServer(server, deps.Assets)
	admin.RegisterProjectApiKeyServiceHTTPServer(server, deps.APIKeys)
	admin.RegisterSnapshotTransferServiceHTTPServer(server, deps.Transfers)
	runtime.RegisterApiHTTPServer(server, deps.Runtime)
}

func registerWebRoutes(server *kratoshttp.Server, files http.Handler) {
	if files == nil {
		return
	}
	index := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cloned := r.Clone(r.Context())
		cloned.URL.Path = "/index.html"
		files.ServeHTTP(w, cloned)
	})
	entry := webRoute(cacheWebFiles(index, "no-cache"))
	server.Handle("/", entry)
	server.Handle("/index.html", entry)
	server.HandlePrefix("/assets/", webRoute(cacheWebFiles(files, immutableCacheControl)))
}

func webRoute(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// API prefix rewriting must not expose web routes through /api.
		if isAPIRequest(r) {
			notFoundHandler(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			methodNotAllowedHandler(w, r)
			return
		}
		handler.ServeHTTP(w, r)
	})
}
