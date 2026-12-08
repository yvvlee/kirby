package server

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yvvlee/kirby/server/internal/auth/password"
	"github.com/yvvlee/kirby/server/internal/conf"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/infra/mock_infra"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
	"github.com/yvvlee/kirby/server/internal/service"
	"go.uber.org/mock/gomock"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	kratosgrpc "github.com/go-kratos/kratos/v3/transport/grpc"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"

	adminv1 "github.com/yvvlee/kirby/server/api/admin"
	errorsv1 "github.com/yvvlee/kirby/server/api/errors"
	runtimev1 "github.com/yvvlee/kirby/server/api/runtime"
	authsession "github.com/yvvlee/kirby/server/internal/auth/session"
	"github.com/yvvlee/kirby/server/internal/testutil/cachetest"
)

type testRuntimeService struct {
	runtimev1.UnimplementedApiServer
}

func TestHTTPJSONUsesPublicCamelCaseContract(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	err := kratoshttp.DefaultResponseEncoder(response, request, &adminv1.LoginReply{
		AccessToken: "token",
		ExpiresIn:   60,
	})
	require.NoError(t, err)
	assert.Equal(t, "application/json", response.Header().Get("Content-Type"))
	assert.JSONEq(t, `{"accessToken":"token","expiresIn":60,"user":null}`, response.Body.String())
}

func TestLocalizedErrorEncoderUsesAcceptLanguage(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	request.Header.Set("Accept-Language", "en-US")
	localizedErrorEncoder(response, request, errorsv1.ErrorUnauthorized("authentication failed"))
	assert.Equal(t, http.StatusUnauthorized, response.Code)
	assert.Contains(t, response.Body.String(), "authentication failed")
	assert.Contains(t, response.Body.String(), "\"reason\":\"Unauthorized\"")
}

func TestLocalizedNotFoundHandlerUsesDefaultChinese(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/missing", nil)
	localizedNotFoundHandler(response, request)
	assert.Equal(t, http.StatusNotFound, response.Code)
	assert.Contains(t, response.Body.String(), "请求的资源不存在")
}

func TestLocalizedMethodNotAllowedUsesHTTPMethodStatus(t *testing.T) {
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPut, "/api/method", nil)
	localizedMethodNotAllowedHandler(response, request)
	assert.Equal(t, http.StatusMethodNotAllowed, response.Code)
	assert.Contains(t, response.Body.String(), "不支持此请求方法")
	assert.Contains(t, response.Body.String(), "METHOD_NOT_ALLOWED")
}

func TestGRPCErrorUsesAcceptLanguageMetadata(t *testing.T) {
	err := errorsv1.ErrorUnauthorized("authentication failed")
	localized := kratoserrors.FromError(localizeGRPCError(err, metadata.Pairs("accept-language", "en-US")))
	assert.Equal(t, "authentication failed", localized.Message)
	assert.Equal(t, int32(http.StatusUnauthorized), localized.Code)
	assert.Equal(t, "Unauthorized", localized.Reason)
}

func TestHTTPJSONIgnoresUnknownFields(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"accessToken":"token","expiresIn":60,"unknown":true}`))
	request.Header.Set("Content-Type", "application/json")
	var reply adminv1.LoginReply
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

func TestRuntimeGRPCServiceListExcludesKirbyAdmin(t *testing.T) {
	transport := kratosgrpc.NewServer()
	registerGRPC(transport, testRuntimeService{})
	services := transport.GetServiceInfo()
	require.Contains(t, services, "kirby.runtime.v1.Api")
	require.Contains(t, services, "grpc.health.v1.Health")
	for name := range services {
		assert.False(t, strings.HasPrefix(name, "kirby.admin.v1."), name)
		assert.Contains(t, []string{
			"kirby.runtime.v1.Api",
			"grpc.health.v1.Health",
			"kratos.api.Metadata",
			"grpc.channelz.v1.Channelz",
			"grpc.reflection.v1.ServerReflection",
			"grpc.reflection.v1alpha.ServerReflection",
		}, name)
	}
}

func TestSameOriginNeedsNoDomainConfiguration(t *testing.T) {
	origins, err := authsession.NewOriginValidator(nil)
	require.NoError(t, err)
	handler := SameOrigin(origins)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))
	for _, origin := range []string{"", "https://kirby.example.com"} {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "https://kirby.example.com/api/auth/login", nil)
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		handler.ServeHTTP(response, request)
		assert.Equal(t, http.StatusNoContent, response.Code)
		assert.Empty(t, response.Header().Get("Access-Control-Allow-Origin"))
		assert.Empty(t, response.Header().Get("Access-Control-Allow-Credentials"))
	}
}

func TestSameOriginRejectsCrossOriginAndOpaqueOrigins(t *testing.T) {
	origins, err := authsession.NewOriginValidator(nil)
	require.NoError(t, err)
	handler := SameOrigin(origins)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))
	for _, origin := range []string{
		"null",
		"https://kirby.example.com.evil",
		"http://kirby.example.com",
		"https://kirby.example.com:8443",
	} {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodOptions, "https://kirby.example.com/api/auth/login", nil)
		request.Header.Set("Origin", origin)
		handler.ServeHTTP(response, request)
		assert.Equal(t, http.StatusForbidden, response.Code, origin)
		assert.Empty(t, response.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestHTTPBoundaryDoesNotLogQueryOrHeaders(t *testing.T) {
	var output bytes.Buffer
	logger, err := infra.NewLoggerWithWriter(&output, conf.LogConfig{Level: "info"})
	require.NoError(t, err)
	handler := HTTPBoundary(logger, conf.S3Config{Endpoint: "minio:9000"})(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(writer, "ok")
	}))
	request := httptest.NewRequest(http.MethodPut, "/api/assets/upload?token=secret-query", nil)
	request.Header.Set("Authorization", "Bearer secret-header")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	assert.Equal(t, http.StatusOK, response.Code)
	assert.NotEmpty(t, response.Header().Get(requestIDHeader))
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

func TestSameOriginDefaultsToExternalHTTPSProxyAddress(t *testing.T) {
	origins, err := authsession.NewOriginValidator(nil)
	require.NoError(t, err)
	handler := SameOrigin(origins)(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))
	request := httptest.NewRequest(http.MethodPost, "http://kirby:8080/api/auth/login", nil)
	request.RemoteAddr = "172.20.0.2:12345"
	request.Header.Set("Origin", "https://kirby.example.com")
	request.Header.Set("X-Forwarded-Proto", "https")
	request.Header.Set("X-Forwarded-Host", "kirby.example.com")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	assert.Equal(t, http.StatusNoContent, response.Code)
	assert.Empty(t, response.Header().Get("Access-Control-Allow-Origin"))
}

type serverSetupRepositoryFixture struct {
	*mock_repository.MockSetupRepository

	initialized bool
}

type serverSetupUsersFixture struct {
	*mock_repository.MockUserRepository
}

type exhaustedSetupRateCacheFixture struct {
	*mock_infra.MockCache
	Store infra.Cache
}

func TestInitialAdministratorCreationUsesAuthenticationRateLimit(t *testing.T) {
	cfg := &conf.Config{
		HTTP: conf.ListenerConfig{
			Port:    0,
			Timeout: 1000,
		},
	}
	logger, err := infra.NewLoggerWithWriter(io.Discard, conf.LogConfig{Level: "info"})
	require.NoError(t, err)
	server, err := NewHTTPServer(&Dependencies{
		Config: cfg,
		Logger: logger,
		Cache:  newExhaustedSetupRateCacheFixture(t, &exhaustedSetupRateCacheFixture{Store: cachetest.New(t)}),
	}, nil, nil)
	require.NoError(t, err)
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
		HTTP: conf.ListenerConfig{
			Port:    0,
			Timeout: 1000,
		},
	}
	logger, err := infra.NewLoggerWithWriter(io.Discard, conf.LogConfig{Level: "info"})
	require.NoError(t, err)
	store := cachetest.New(t)
	setupLogic := logic.NewSetupLogic(newServerSetupRepositoryFixture(t, &serverSetupRepositoryFixture{}), password.NewDefault(), newServerTransactionsFixture(t, &serverTransactionsFixture{}), newServerSetupUsersFixture(t, &serverSetupUsersFixture{}))
	setupService, err := service.NewSetupService(cfg, setupLogic)
	require.NoError(t, err)
	server, err := NewHTTPServer(&Dependencies{
		Config: cfg,
		Logger: logger,
		Cache:  store,
		Setup:  setupService,
	}, nil, nil)
	require.NoError(t, err)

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
	policy := contentSecurityPolicy(conf.S3Config{
		Endpoint:       "minio:9000",
		UploadEndpoint: "https://uploads.example.test",
	})
	assert.Contains(t, policy, "connect-src 'self' https://uploads.example.test;")
	assert.NotContains(t, policy, "minio:9000")
	policy = contentSecurityPolicy(conf.S3Config{
		Endpoint: "s3.example.test",
		UseSSL:   true,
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
func newExhaustedSetupRateCacheFixture(t *testing.T, state *exhaustedSetupRateCacheFixture) *exhaustedSetupRateCacheFixture {
	t.Helper()
	m := mock_infra.NewMockCache(gomock.NewController(t))
	state.MockCache = m
	m.EXPECT().Increment(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, time.Duration) (int64, error) {
		return authRateLimit + 1, nil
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
	m.EXPECT().Lock(gomock.Any()).DoAndReturn(func(context.Context) (*model.ApplicationSecrets, error) {
		return state.Get(context.Background(), 1)
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, secrets *model.ApplicationSecrets) (int64, error) {
		state.initialized = secrets.AdminInitialized
		return 1, nil
	}).AnyTimes()
	return state
}
