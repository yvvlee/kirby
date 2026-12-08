package middleware

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/yvvlee/kirby/server/internal/testutil/headertest"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	kratosmiddleware "github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	"go.uber.org/mock/gomock"

	authjwt "github.com/yvvlee/kirby/server/internal/auth/jwt"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
	"github.com/yvvlee/kirby/server/internal/testutil/mock_transport"
)

type middlewareUsersFixture struct {
	*mock_repository.MockUserRepository
	user *model.User
	err  error
}

type middlewareTransportFixture struct {
	*mock_transport.MockTransporter
	header header
}

type header = http.Header

func TestAdminAuthAddsStablePrincipal(t *testing.T) {
	now := time.Now().UTC()
	manager, err := authjwt.New(authjwt.Config{
		Issuer:    "test",
		ActiveKID: "primary",
		AccessTTL: 15 * time.Minute,
		Keys: map[string]string{
			"primary": "01234567890123456789012345678901",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = now
	encoded, _, err := manager.Issue(11, "session-id")
	if err != nil {
		t.Fatal(err)
	}
	h := header{}
	h.Set("Authorization", "Bearer "+encoded)
	ctx := transport.NewServerContext(context.Background(), newMiddlewareTransportFixture(t, &middlewareTransportFixture{header: h}))
	var got Principal
	next := func(ctx context.Context, _ any) (any, error) {
		var ok bool
		got, ok = PrincipalFromContext(ctx)
		if !ok {
			t.Fatal("principal missing")
		}
		return "ok", nil
	}
	result, err := AdminAuth(manager, newMiddlewareUsersFixture(t, &middlewareUsersFixture{
		user: &model.User{
			Meta:    model.Meta{ID: 11},
			Enabled: true,
		},
	}))(kratosmiddleware.Handler(next))(ctx, nil)
	if err != nil || result != "ok" || got.UserID != 11 || got.SessionID != "session-id" {
		t.Fatalf("result=%v principal=%+v err=%v", result, got, err)
	}
}

func TestAdminAuthUsesUniformUnauthorizedResponse(t *testing.T) {
	manager, err := authjwt.New(authjwt.Config{
		Issuer:    "test",
		ActiveKID: "primary",
		AccessTTL: 15 * time.Minute,
		Keys: map[string]string{
			"primary": "01234567890123456789012345678901",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	cases := []header{
		{},
		{"Authorization": []string{"Bearer invalid"}},
	}
	for _, h := range cases {
		ctx := transport.NewServerContext(context.Background(), newMiddlewareTransportFixture(t, &middlewareTransportFixture{header: h}))
		_, err := AdminAuth(manager, newMiddlewareUsersFixture(t, &middlewareUsersFixture{
			user: &model.User{Enabled: true},
		}))(func(context.Context, any) (any, error) { return nil, nil })(ctx, nil)
		kratosErr := kratoserrors.FromError(err)
		if kratosErr.Code != http.StatusUnauthorized || kratosErr.Message != "authentication failed" {
			t.Fatalf("unexpected auth error: %+v", kratosErr)
		}
	}
}

func TestAdminAuthRejectsMissingUserWithValidToken(t *testing.T) {
	manager, err := authjwt.New(authjwt.Config{
		Issuer:    "test",
		ActiveKID: "primary",
		AccessTTL: 15 * time.Minute,
		Keys: map[string]string{
			"primary": "01234567890123456789012345678901",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _, err := manager.Issue(11, "session-id")
	if err != nil {
		t.Fatal(err)
	}
	h := header{}
	h.Set("Authorization", "Bearer "+encoded)
	ctx := transport.NewServerContext(context.Background(), newMiddlewareTransportFixture(t, &middlewareTransportFixture{
		header: h,
	}))
	_, err = AdminAuth(manager, newMiddlewareUsersFixture(t, &middlewareUsersFixture{}))(func(context.Context, any) (any, error) {
		t.Fatal("missing user reached protected handler")
		return nil, nil
	})(ctx, nil)
	if kratoserrors.FromError(err).Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthorized for missing user, got %v", err)
	}
}
func newMiddlewareTransportFixture(t *testing.T, state *middlewareTransportFixture) *middlewareTransportFixture {
	t.Helper()
	m := mock_transport.NewMockTransporter(gomock.NewController(t))
	state.MockTransporter = m
	m.EXPECT().Kind().DoAndReturn(func() transport.Kind {
		return transport.KindHTTP
	}).AnyTimes()
	m.EXPECT().Endpoint().DoAndReturn(func() string {
		return "http://localhost"
	}).AnyTimes()
	m.EXPECT().Operation().DoAndReturn(func() string {
		return "test"
	}).AnyTimes()
	m.EXPECT().RequestHeader().DoAndReturn(func() transport.Header {
		return headertest.New(t, state.header)
	}).AnyTimes()
	m.EXPECT().ReplyHeader().DoAndReturn(func() transport.Header {
		return headertest.New(t, header{})
	}).AnyTimes()
	return state
}
func newMiddlewareUsersFixture(t *testing.T, state *middlewareUsersFixture) *middlewareUsersFixture {
	t.Helper()
	m := mock_repository.NewMockUserRepository(gomock.NewController(t))
	state.MockUserRepository = m
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (*model.User, error) {
		return state.user, state.err
	}).AnyTimes()
	return state
}
