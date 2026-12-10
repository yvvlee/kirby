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

	adminv1 "github.com/yvvlee/kirby/server/api/admin"
	runtimev1 "github.com/yvvlee/kirby/server/api/runtime"
	"github.com/yvvlee/kirby/server/internal/health"
	"github.com/yvvlee/kirby/server/internal/httputil"
	adminmiddleware "github.com/yvvlee/kirby/server/internal/middleware"
	errorsv1 "github.com/yvvlee/kirby/server/proto/errors"
)

// NewHTTPServer registers management, setup, runtime, health, and web routes.
func NewHTTPServer(deps *Dependencies, webHandler http.Handler, probe *health.Probe) (*kratoshttp.Server, error) {
	clientIPs := deps.ClientIPs
	if clientIPs == nil {
		var err error
		clientIPs, err = httputil.NewClientIPResolver(deps.Config.Security.TrustedProxies)
		if err != nil {
			return nil, err
		}
	}
	limits := deps.Config.RateLimit.WithDefaults()
	adminAuth := adminmiddleware.AdminAuth(deps.Tokens, deps.Users)
	adminRate := adminmiddleware.RateLimit(deps.RateLimiter, "admin", rateLimitQuota(limits.Admin), adminmiddleware.AuthorizationIdentityWithResolver(clientIPs))
	authRate := adminmiddleware.RateLimit(deps.RateLimiter, "auth", rateLimitQuota(limits.Auth), adminmiddleware.ClientIdentityWithResolver(clientIPs))
	runtimeRate := adminmiddleware.RateLimit(deps.RateLimiter, "runtime", rateLimitQuota(limits.Runtime), adminmiddleware.RuntimeIdentityWithResolver(clientIPs))

	adminSelector := selector.Server(adminRate, adminAuth).Match(func(_ context.Context, operation string) bool {
		return strings.HasPrefix(operation, "/kirby.admin.v1.") && !publicManagementOperation(operation)
	}).Build()
	authSelector := selector.Server(authRate).Path(adminv1.OperationAuthServiceRegister, adminv1.OperationAuthServiceLogin, adminv1.OperationAuthServiceRefresh, adminv1.OperationSetupServiceCreateInitialAdmin).Build()
	runtimeHTTPSelector := selector.Server(runtimeRate, adminmiddleware.HTTPAPIKey).Path(runtimev1.OperationApiConfig).Build()

	httpServer := kratoshttp.NewServer(
		kratoshttp.Address(":"+strconv.Itoa(deps.Config.HTTP.Port)),
		kratoshttp.Timeout(time.Duration(deps.Config.HTTP.Timeout)*time.Millisecond),
		kratoshttp.Filter(HTTPBoundary(deps.Logger, deps.Config.ObjectStorage.S3), APIPrefix()),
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
	kratoshttp.DefaultErrorEncoder(writer, request, errorsv1.ErrorNotFound("resource not found"))
}

func methodNotAllowedHandler(writer http.ResponseWriter, request *http.Request) {
	err := kratoserrors.New(http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
	kratoshttp.DefaultErrorEncoder(writer, request, err)
}

func publicManagementOperation(operation string) bool {
	switch operation {
	case adminv1.OperationSystemSettingsServiceGetRegistrationStatus,
		adminv1.OperationProjectInvitationServiceGetProjectInvitation,
		adminv1.OperationAuthServiceLogin,
		adminv1.OperationAuthServiceRegister,
		adminv1.OperationAuthServiceRefresh,
		adminv1.OperationAuthServiceLogout,
		adminv1.OperationSetupServiceGetSetupStatus,
		adminv1.OperationSetupServiceCreateInitialAdmin:
		return true
	default:
		return false
	}
}

func registerHTTP(server *kratoshttp.Server, deps *Dependencies) {
	adminv1.RegisterProjectInvitationServiceHTTPServer(server, deps.ProjectInvitations)
	adminv1.RegisterAuthServiceHTTPServer(server, deps.Auth)
	adminv1.RegisterSetupServiceHTTPServer(server, deps.Setup)
	adminv1.RegisterEnvironmentServiceHTTPServer(server, deps.Environments)
	adminv1.RegisterEnvironmentPermissionServiceHTTPServer(server, deps.EnvironmentPermissions)
	adminv1.RegisterUserServiceHTTPServer(server, deps.UsersService)
	adminv1.RegisterSystemSettingsServiceHTTPServer(server, deps.SystemSettings)
	adminv1.RegisterProjectMemberServiceHTTPServer(server, deps.ProjectMembers)
	adminv1.RegisterProjectServiceHTTPServer(server, deps.Projects)
	adminv1.RegisterConfigServiceHTTPServer(server, deps.Configs)
	adminv1.RegisterStructureServiceHTTPServer(server, deps.Structures)
	adminv1.RegisterEnumServiceHTTPServer(server, deps.Enums)
	adminv1.RegisterSnapshotServiceHTTPServer(server, deps.Snapshots)
	adminv1.RegisterPublicationServiceHTTPServer(server, deps.Publications)
	adminv1.RegisterAssetServiceHTTPServer(server, deps.Assets)
	adminv1.RegisterProjectApiKeyServiceHTTPServer(server, deps.APIKeys)
	adminv1.RegisterSnapshotTransferServiceHTTPServer(server, deps.Transfers)
	runtimev1.RegisterApiHTTPServer(server, deps.Runtime)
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
