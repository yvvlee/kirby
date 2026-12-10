package server

import (
	"net/http"
	"strconv"
	"time"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/middleware/recovery"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/api/runtime"
	"github.com/yvvlee/kirby/server/internal/health"
	"github.com/yvvlee/kirby/server/internal/middleware"
	"github.com/yvvlee/kirby/server/proto/errs"
)

// NewHTTPServer registers management, setup, runtime, health, and web routes.
func NewHTTPServer(deps *Dependencies, webHandler http.Handler, probe *health.Probe) *kratoshttp.Server {
	httpServer := kratoshttp.NewServer(
		kratoshttp.Address(":"+strconv.Itoa(int(deps.Config.GetHttp().GetPort()))),
		kratoshttp.Timeout(time.Duration(deps.Config.GetHttp().GetTimeout())*time.Millisecond),
		kratoshttp.Filter(HTTPBoundary(deps.Logger, deps.Config.GetObjectStorage().GetS3()), APIPrefix()),
		kratoshttp.Middleware(
			recovery.Recovery(),
			middleware.ValidateRequest(),
			deps.Selector.Auth(),
			deps.Selector.Admin(),
			deps.Selector.RuntimeHTTP(),
		),
		kratoshttp.NotFoundHandler(http.HandlerFunc(notFoundHandler)),
		kratoshttp.MethodNotAllowedHandler(http.HandlerFunc(methodNotAllowedHandler)),
	)
	registerHTTP(httpServer, deps)
	health.Register(httpServer, probe)
	registerWebRoutes(httpServer, webHandler)

	return httpServer
}

func notFoundHandler(writer http.ResponseWriter, request *http.Request) {
	kratoshttp.DefaultErrorEncoder(writer, request, errs.ErrorNotFound("resource not found"))
}

func methodNotAllowedHandler(writer http.ResponseWriter, request *http.Request) {
	err := kratoserrors.New(http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
	kratoshttp.DefaultErrorEncoder(writer, request, err)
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
