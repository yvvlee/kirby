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
	errorsv1 "github.com/yvvlee/kirby/server/api/errors"
	runtimev1 "github.com/yvvlee/kirby/server/api/runtime"
	authsession "github.com/yvvlee/kirby/server/internal/auth/session"
	"github.com/yvvlee/kirby/server/internal/health"
	"github.com/yvvlee/kirby/server/internal/i18n"
	adminmiddleware "github.com/yvvlee/kirby/server/internal/middleware"
)

// NewHTTPServer registers management, setup, runtime, health, and web routes.
// Parameters: deps supplies services; webHandler serves the browser app; probe reports health.
// Returns: the configured HTTP transport.
// Throws: errors for invalid proxy policy or object storage proxy configuration.
func NewHTTPServer(deps *Dependencies, webHandler http.Handler, probe *health.Probe) (*kratoshttp.Server, error) {
	origins, err := authsession.NewOriginValidator(deps.Config.Security.TrustedProxies)
	if err != nil {
		return nil, err
	}
	adminAuth := adminmiddleware.AdminAuth(deps.Tokens, deps.Users)
	adminRate := adminmiddleware.FixedWindowRateLimit(deps.Cache, "admin", adminRateLimit, rateWindow, adminmiddleware.AuthorizationIdentity)
	authRate := adminmiddleware.FixedWindowRateLimit(deps.Cache, "auth", authRateLimit, rateWindow, adminmiddleware.ClientIdentity)
	runtimeRate := adminmiddleware.FixedWindowRateLimit(deps.Cache, "runtime", runtimeRateLimit, rateWindow, adminmiddleware.RuntimeIdentity)

	adminSelector := selector.Server(adminRate, adminAuth).Match(func(_ context.Context, operation string) bool {
		return strings.HasPrefix(operation, "/kirby.admin.v1.") && !publicManagementOperation(operation)
	}).Build()
	authSelector := selector.Server(authRate).Path(adminv1.OperationAuthServiceRegister, adminv1.OperationAuthServiceLogin, adminv1.OperationAuthServiceRefresh, adminv1.OperationSetupServiceCreateInitialAdmin).Build()
	runtimeHTTPSelector := selector.Server(runtimeRate, adminmiddleware.HTTPAPIKey).Path(runtimev1.OperationApiConfig).Build()

	httpServer := kratoshttp.NewServer(
		kratoshttp.Address(":"+strconv.Itoa(deps.Config.HTTP.Port)),
		kratoshttp.Timeout(time.Duration(deps.Config.HTTP.Timeout)*time.Millisecond),
		kratoshttp.Filter(HTTPBoundary(deps.Logger, deps.Config.ObjectStorage.S3), APIPrefix(), SameOrigin(origins)),
		kratoshttp.Middleware(recovery.Recovery(), adminmiddleware.ValidateRequest(), authSelector, adminSelector, runtimeHTTPSelector),
		kratoshttp.ErrorEncoder(localizedErrorEncoder),
		kratoshttp.NotFoundHandler(http.HandlerFunc(localizedNotFoundHandler)),
		kratoshttp.MethodNotAllowedHandler(http.HandlerFunc(localizedMethodNotAllowedHandler)),
	)
	registerHTTP(httpServer, deps)
	health.Register(httpServer, probe)
	if deps.Config.ObjectStorage.S3.Endpoint != "" {
		proxy, prefix, err := newObjectStorageProxy(deps.Config.ObjectStorage.S3, deps.Logger)
		if err != nil {
			return nil, err
		}
		registerObjectStorageProxy(httpServer, prefix, proxy)
	}
	registerWebRoutes(httpServer, webHandler)

	return httpServer, nil
}

func localizedErrorEncoder(writer http.ResponseWriter, request *http.Request, err error) {
	kratoshttp.DefaultErrorEncoder(writer, request, i18n.LocalizeError(err, i18n.Negotiate(request.Header.Get("Accept-Language"))))
}

func localizedNotFoundHandler(writer http.ResponseWriter, request *http.Request) {
	localizedErrorEncoder(writer, request, errorsv1.ErrorNotFound("resource not found"))
}

func localizedMethodNotAllowedHandler(writer http.ResponseWriter, request *http.Request) {
	err := kratoserrors.New(http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
	localizedErrorEncoder(writer, request, err)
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

func registerObjectStorageProxy(server *kratoshttp.Server, prefix string, handler http.Handler) {
	// Prefix must be registered first. Kratos uses StrictSlash, so placing the
	// exact route first would redirect POST /bucket/ to GET /bucket.
	server.HandlePrefix(prefix+"/", handler)
	server.Handle(prefix, handler)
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
			localizedNotFoundHandler(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			localizedMethodNotAllowedHandler(w, r)
			return
		}
		handler.ServeHTTP(w, r)
	})
}
