package server

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/auth/password"
	"github.com/yvvlee/kirby/server/internal/conf"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/infra/mock_infra"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/middleware"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
	"github.com/yvvlee/kirby/server/internal/service"

	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/api/runtime"
	"github.com/yvvlee/kirby/server/internal/httputil"
	"github.com/yvvlee/kirby/server/internal/testutil/cachetest"
)

type testRuntimeService struct {
	runtime.UnimplementedApiServer
}

func TestHTTPJSONUsesPublicCamelCaseContract(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	err := kratoshttp.DefaultResponseEncoder(response, request, &admin.LoginReply{
		AccessToken:  "token",
		ExpiresIn:    60,
		RefreshToken: "refresh",
	})
	require.NoError(t, err)
	assert.Equal(t, "application/json", response.Header().Get("Content-Type"))
	assert.JSONEq(t, `{"accessToken":"token","expiresIn":60,"user":null,"refreshToken":"refresh"}`, response.Body.String())
}

func TestNotFoundHandlerReturnsStructuredError(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/missing", nil)
	notFoundHandler(response, request)
	assert.Equal(t, http.StatusNotFound, response.Code)
	assert.Contains(t, response.Body.String(), `"reason":"NotFound"`)
}

func TestMethodNotAllowedUsesHTTPMethodStatus(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, "/api/method", nil)
	methodNotAllowedHandler(response, request)
	assert.Equal(t, http.StatusMethodNotAllowed, response.Code)
	assert.Contains(t, response.Body.String(), "METHOD_NOT_ALLOWED")
}

func TestHTTPJSONIgnoresUnknownFields(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"accessToken":"token","expiresIn":60,"unknown":true}`))
	request.Header.Set("Content-Type", "application/json")
	var reply admin.LoginReply
	require.NoError(t, kratoshttp.DefaultRequestDecoder(request, &reply))
	assert.Equal(t, "token", reply.AccessToken)
	assert.EqualValues(t, 60, reply.ExpiresIn)
}

func TestRegisterHTTPIncludesEveryBoundary(t *testing.T) {
	transport := kratoshttp.NewServer()
	registerHTTP(transport, &Dependencies{})
	routes := make(map[string]struct{})
	require.NoError(t, transport.WalkRoute(func(route kratoshttp.RouteInfo) error {
		routes[route.Method+" "+route.Path] = struct{}{}
		return nil
	}))
	for _, route := range []string{
		"POST /auth/login",
		"GET /setup/status",
		"POST /setup/admin",
		"GET /admin/environments",
		"POST /admin/environments/{environmentID}/projects/{projectID}/assets/presign",
		"POST /admin/environments/{environmentID}/snapshots/{snapshotID}/publish",
		"POST /admin/environments/{targetEnvironmentID}/snapshot-imports",
		"POST /admin/environments/{environmentID}/projects/{projectID}/api-keys",
		"GET /v1/config",
	} {
		_, ok := routes[route]
		assert.True(t, ok, "route not registered: %s", route)
	}
	assert.GreaterOrEqual(t, len(routes), 55)
}

func TestHTTPBoundaryDoesNotLogQueryOrHeaders(t *testing.T) {
	var output bytes.Buffer
	logger, err := infra.NewLoggerWithWriter(&output, &conf.LogConfig{Level: "info"})
	require.NoError(t, err)
	handler := HTTPBoundary(logger, &conf.S3Config{Endpoint: "minio:9000"})(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(writer, "ok")
	}))
	request := httptest.NewRequest(http.MethodPut, "/api/assets/upload?token=secret-query", nil)
	request.Header.Set("Authorization", "Bearer secret-header")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	assert.Equal(t, http.StatusOK, response.Code)
	assert.NotEmpty(t, response.Header().Get(httputil.RequestIDHeader))
	assert.NotEmpty(t, response.Header().Get("Content-Security-Policy"))
	assert.Equal(t, "no-referrer", response.Header().Get("Referrer-Policy"))
	assert.Equal(t, "DENY", response.Header().Get("X-Frame-Options"))
	assert.NotContains(t, output.String(), "secret-query")
	assert.NotContains(t, output.String(), "secret-header")
}

func TestAPIPrefixStripsGeneratedPaths(t *testing.T) {
	handler := APIPrefix()(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		assert.True(t, isAPIRequest(request))
		_, _ = io.WriteString(writer, request.URL.RequestURI())
	}))

	for _, test := range []struct {
		requestPath string
		wantPath    string
	}{
		{
			requestPath: "/api/auth/login?next=1",
			wantPath:    "/auth/login?next=1",
		},
		{
			requestPath: "/api/assets/upload?token=value",
			wantPath:    "/assets/upload?token=value",
		},
		{
			requestPath: "/api/assets/objects/example",
			wantPath:    "/assets/objects/example",
		},
	} {
		t.Run(test.requestPath, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.requestPath, nil))
			assert.Equal(t, test.wantPath, response.Body.String())
		})
	}
}

func TestAPIPrefixRejectsUnprefixedManagementRoutes(t *testing.T) {
	handler := APIPrefix()(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))

	for _, requestPath := range []string{"/auth/login", "/admin/users", "/setup/status", "/setup/admin"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, requestPath, nil))
		assert.Equal(t, http.StatusNotFound, response.Code)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v1/config", nil))
	assert.Equal(t, http.StatusNoContent, response.Code)
}

type serverSetupRepositoryFixture struct {
	*mock_repository.MockSetupRepository

	initialized bool
}

type serverSetupUsersFixture struct {
	*mock_repository.MockUserRepository
}

type exhaustedSetupRateLimiterFixture struct {
	*mock_infra.MockRateLimiter
}

func TestInitialAdministratorCreationUsesAuthenticationRateLimit(t *testing.T) {
	cfg := &conf.Config{
		Http: &conf.ListenerConfig{
			Port:    0,
			Timeout: 1000,
		},
	}
	logger, err := infra.NewLoggerWithWriter(io.Discard, &conf.LogConfig{Level: "info"})
	require.NoError(t, err)
	server := NewHTTPServer(&Dependencies{
		Config:   cfg,
		Logger:   logger,
		Selector: middleware.NewSelector(cfg, newExhaustedSetupRateLimiterFixture(t, &exhaustedSetupRateLimiterFixture{}), nil, nil, nil),
	}, nil, nil)
	request := httptest.NewRequest(http.MethodPost, "https://kirby.example.com/api/setup/admin", strings.NewReader(`{"username":"owner","nickname":"Owner","email":"owner@example.com","password":"initial-password"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "https://kirby.example.com")
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	assert.Equal(t, http.StatusTooManyRequests, response.Code, response.Body.String())
}

func TestInvitationTokensAreExcludedFromRequestLogs(t *testing.T) {
	assert.Equal(t, "/api/invitations/[redacted]", logRequestPath("/api/invitations/private-token/accept"))
	assert.Equal(t, "/invitations/[redacted]", logRequestPath("/invitations/private-token"))
	assert.Equal(t, "/projects", logRequestPath("/projects"))
}

func TestSetupHTTPIsPublicAndClosesAfterInitialAdministrator(t *testing.T) {
	cfg := &conf.Config{
		Http: &conf.ListenerConfig{
			Port:    0,
			Timeout: 1000,
		},
	}
	logger, err := infra.NewLoggerWithWriter(io.Discard, &conf.LogConfig{Level: "info"})
	require.NoError(t, err)
	limiter := cachetest.NewRateLimiter(t)
	setupLogic := logic.NewSetupLogic(newServerSetupRepositoryFixture(t, &serverSetupRepositoryFixture{}), password.NewDefault(), newServerTransactionsFixture(t, &serverTransactionsFixture{}), newServerSetupUsersFixture(t, &serverSetupUsersFixture{}))
	setupService := service.NewSetupService(setupLogic)
	server := NewHTTPServer(&Dependencies{
		Config:   cfg,
		Logger:   logger,
		Selector: middleware.NewSelector(cfg, limiter, nil, nil, nil),
		Setup:    setupService,
	}, nil, nil)

	status := httptest.NewRecorder()
	server.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "https://kirby.example.com/api/setup/status", nil))
	assert.Equal(t, http.StatusOK, status.Code)
	assert.JSONEq(t, `{"initialized":false}`, status.Body.String())

	for _, expected := range []int{http.StatusOK, http.StatusConflict} {
		request := httptest.NewRequest(http.MethodPost, "https://kirby.example.com/api/setup/admin", strings.NewReader(`{"username":"owner","nickname":"Owner","email":"owner@example.com","password":"initial-password"}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "https://kirby.example.com")
		response := httptest.NewRecorder()
		server.ServeHTTP(response, request)
		assert.Equal(t, expected, response.Code, response.Body.String())
		assert.Empty(t, response.Header().Get("Set-Cookie"))
	}

	status = httptest.NewRecorder()
	server.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "https://kirby.example.com/api/setup/status", nil))
	assert.Equal(t, http.StatusOK, status.Code)
	assert.JSONEq(t, `{"initialized":true}`, status.Body.String())
}

func TestAPIPrefixAllowsSetupPageAndRequiresAPINamespaceForSetupEndpoints(t *testing.T) {
	handler := APIPrefix()(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(writer, request.URL.Path)
	}))
	for _, path := range []string{"/setup", "/setup/"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Equal(t, http.StatusAccepted, response.Code, path)
		assert.Equal(t, path, response.Body.String())
	}
	for _, path := range []string{"/setup/status", "/setup/status/", "/setup/admin", "/setup/admin/"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Equal(t, http.StatusNotFound, response.Code, path)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/setup/status", nil))
	assert.Equal(t, http.StatusAccepted, response.Code)
	assert.Equal(t, "/setup/status", response.Body.String())
}

func TestContentSecurityPolicyAllowsOnlyConfiguredUploadOrigin(t *testing.T) {
	policy := contentSecurityPolicy(&conf.S3Config{
		Endpoint:       "minio:9000",
		UploadEndpoint: "https://uploads.example.test",
		PublicBaseUrl:  "https://cdn.example.test/kirby",
	})
	assert.Contains(t, policy, "connect-src 'self' https://uploads.example.test;")
	assert.Contains(t, policy, "img-src 'self' data: blob: https://cdn.example.test;")
	assert.NotContains(t, policy, "minio:9000")
	policy = contentSecurityPolicy(&conf.S3Config{
		Endpoint: "s3.example.test",
		UseSsl:   "on",
	})
	assert.Contains(t, policy, "connect-src 'self' https://s3.example.test;")
}
func newServerSetupUsersFixture(t *testing.T, state *serverSetupUsersFixture) *serverSetupUsersFixture {
	t.Helper()
	m := mock_repository.NewMockUserRepository(gomock.NewController(t))
	state.MockUserRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *model.User) (int64, error) {
		return 1, nil
	}).AnyTimes()
	return state
}
func newExhaustedSetupRateLimiterFixture(t *testing.T, state *exhaustedSetupRateLimiterFixture) *exhaustedSetupRateLimiterFixture {
	t.Helper()
	m := mock_infra.NewMockRateLimiter(gomock.NewController(t))
	state.MockRateLimiter = m
	m.EXPECT().Allow(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		context.Context,
		string,
		infra.RateLimit,
	) (infra.RateLimitResult, error) {
		return infra.RateLimitResult{Allowed: false}, nil
	}).AnyTimes()
	return state
}
func newServerSetupRepositoryFixture(t *testing.T, state *serverSetupRepositoryFixture) *serverSetupRepositoryFixture {
	t.Helper()
	m := mock_repository.NewMockSetupRepository(gomock.NewController(t))
	state.MockSetupRepository = m
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (*model.ApplicationSecrets, error) {
		return &model.ApplicationSecrets{AdminInitialized: state.initialized}, nil
	}).AnyTimes()
	m.EXPECT().Lock(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (*model.ApplicationSecrets, error) {
		return state.Get(context.Background(), 1)
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, secrets *model.ApplicationSecrets) (int64, error) {
		state.initialized = secrets.AdminInitialized
		return 1, nil
	}).AnyTimes()
	return state
}
