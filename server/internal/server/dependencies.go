package server

import (
	"log/slog"

	authjwt "github.com/yvvlee/kirby/server/internal/auth/jwt"
	"github.com/yvvlee/kirby/server/internal/conf"
	"github.com/yvvlee/kirby/server/internal/httputil"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/internal/service"
)

// Dependencies contains the services and shared resources used by the transports.
type Dependencies struct {
	Config      *conf.Config
	Logger      *slog.Logger
	RateLimiter infra.RateLimiter
	ClientIPs   *httputil.ClientIPResolver
	Tokens      *authjwt.Manager
	Users       repository.UserRepository

	APIKeys                *service.APIKeyService
	Assets                 *service.AssetService
	Auth                   *service.AuthService
	Setup                  *service.SetupService
	Configs                *service.ConfigService
	Enums                  *service.EnumService
	Environments           *service.EnvironmentService
	EnvironmentPermissions *service.EnvironmentPermissionService
	Projects               *service.ProjectService
	ProjectInvitations     *service.ProjectInvitationService
	ProjectMembers         *service.ProjectMemberService
	Publications           *service.PublishService
	Runtime                *service.RuntimeService
	Snapshots              *service.SnapshotService
	Structures             *service.StructureService
	Transfers              *service.TransferService
	UsersService           *service.UserService
	SystemSettings         *service.SystemSettingsService
}
