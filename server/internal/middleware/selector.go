package middleware

import (
	"context"
	"strings"

	kratosmiddleware "github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/selector"
	"github.com/google/wire"

	"github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/api/runtime"
	authjwt "github.com/yvvlee/kirby/server/internal/auth/jwt"
	"github.com/yvvlee/kirby/server/internal/conf"
	"github.com/yvvlee/kirby/server/internal/httputil"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/repository"
)

// ProviderSet wires middleware builders.
var ProviderSet = wire.NewSet(
	NewSelector,
)

// Selector builds operation-scoped Kratos selector middlewares for HTTP and gRPC transports.
type Selector struct {
	cfg         *conf.Config
	rateLimiter infra.RateLimiter
	clientIPs   *httputil.ClientIPResolver
	tokens      AccessTokenVerifier
	users       AuthenticatedUserReader
}

// NewSelector creates a Selector with the shared transport dependencies.
func NewSelector(
	cfg *conf.Config,
	rateLimiter infra.RateLimiter,
	clientIPs *httputil.ClientIPResolver,
	tokens *authjwt.Manager,
	users repository.UserRepository,
) *Selector {
	return &Selector{
		cfg:         cfg,
		rateLimiter: rateLimiter,
		clientIPs:   clientIPs,
		tokens:      tokens,
		users:       users,
	}
}

// Admin returns the rate-limit and authentication selector for protected management operations.
func (s *Selector) Admin() kratosmiddleware.Middleware {
	limits := s.cfg.GetRateLimit().WithDefaults()
	adminRate := RateLimit(s.rateLimiter, "admin", rateLimitQuota(limits.GetAdmin()), AuthorizationIdentityWithResolver(s.clientIPs))
	adminAuth := AdminAuth(s.tokens, s.users)
	return selector.Server(adminRate, adminAuth).Match(func(_ context.Context, operation string) bool {
		return strings.HasPrefix(operation, "/kirby.admin.v1.") && !publicManagementOperation(operation)
	}).Build()
}

// Auth returns the rate-limit selector for public authentication and initial setup endpoints.
func (s *Selector) Auth() kratosmiddleware.Middleware {
	limits := s.cfg.GetRateLimit().WithDefaults()
	authRate := RateLimit(s.rateLimiter, "auth", rateLimitQuota(limits.GetAuth()), ClientIdentityWithResolver(s.clientIPs))
	return selector.Server(authRate).Path(
		admin.OperationAuthServiceRegister,
		admin.OperationAuthServiceLogin,
		admin.OperationAuthServiceRefresh,
		admin.OperationSetupServiceCreateInitialAdmin,
	).Build()
}

// RuntimeHTTP returns the rate-limit and API-key selector for runtime HTTP endpoints.
func (s *Selector) RuntimeHTTP() kratosmiddleware.Middleware {
	limits := s.cfg.GetRateLimit().WithDefaults()
	runtimeRate := RateLimit(s.rateLimiter, "runtime", rateLimitQuota(limits.GetRuntime()), RuntimeIdentityWithResolver(s.clientIPs))
	return selector.Server(runtimeRate, HTTPAPIKey).Path(runtime.OperationApiConfig).Build()
}

// RuntimeGRPC returns the rate-limit selector for runtime gRPC endpoints.
func (s *Selector) RuntimeGRPC() kratosmiddleware.Middleware {
	limits := s.cfg.GetRateLimit().WithDefaults()
	runtimeRate := RateLimit(s.rateLimiter, "runtime", rateLimitQuota(limits.GetRuntime()), RuntimeIdentityWithResolver(s.clientIPs))
	return selector.Server(runtimeRate).Path(runtime.OperationApiConfig).Build()
}

func rateLimitQuota(rule *conf.RateLimitRuleConfig) infra.RateLimit {
	return infra.RateLimit{
		Rate:   int(rule.GetRate()),
		Burst:  int(rule.GetBurst()),
		Period: rule.WindowDuration(),
	}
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
