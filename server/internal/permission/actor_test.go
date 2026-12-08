package permission

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/yvvlee/kirby/server/internal/testutil/headertest"

	kratosmiddleware "github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	jwtlib "github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	authjwt "github.com/yvvlee/kirby/server/internal/auth/jwt"
	adminmiddleware "github.com/yvvlee/kirby/server/internal/middleware"
	"github.com/yvvlee/kirby/server/internal/middleware/mock_middleware"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
	"github.com/yvvlee/kirby/server/internal/testutil/mock_transport"
)

type actorVerifierFixture struct {
	*mock_middleware.MockAccessTokenVerifier
}

type actorUsersFixture struct {
	*mock_repository.MockUserRepository
}

type actorTransportFixture struct {
	*mock_transport.MockTransporter
	header actorHeader
}

type actorHeader = http.Header

func actorFromRequestID(t *testing.T, requestID string) Actor {
	t.Helper()
	header := actorHeader{}
	header.Set("Authorization", "Bearer access-token")
	header.Set("X-Request-ID", requestID)
	ctx := transport.NewServerContext(context.Background(), newActorTransportFixture(t, &actorTransportFixture{header: header}))
	var actor Actor
	handler := func(ctx context.Context, _ any) (any, error) {
		var err error
		actor, err = ActorFromContext(ctx)
		return nil, err
	}
	_, err := adminmiddleware.AdminAuth(newActorVerifierFixture(t, &actorVerifierFixture{}), newActorUsersFixture(t, &actorUsersFixture{}))(kratosmiddleware.Handler(handler))(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	return actor
}

func TestActorFromContextAcceptsOnlySafeRequestID(t *testing.T) {
	valid := "request.AZ_09:part-1"
	if actor := actorFromRequestID(t, valid); actor.RequestID != valid {
		t.Fatalf("valid request id replaced: %q", actor.RequestID)
	}
	for _, invalid := range []string{"line\nbreak", "space id", "非ASCII", strings.Repeat("a", 129)} {
		actor := actorFromRequestID(t, invalid)
		if actor.RequestID == invalid {
			t.Fatalf("unsafe request id retained: %q", invalid)
		}
		if _, err := uuid.Parse(actor.RequestID); err != nil {
			t.Fatalf("replacement request id %q is not a UUID: %v", actor.RequestID, err)
		}
	}
}
func newActorUsersFixture(t *testing.T, state *actorUsersFixture) *actorUsersFixture {
	t.Helper()
	m := mock_repository.NewMockUserRepository(gomock.NewController(t))
	state.MockUserRepository = m
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (*model.User, error) {
		return &model.User{Meta: model.Meta{ID: 7}, Enabled: true}, nil
	}).AnyTimes()
	return state
}
func newActorTransportFixture(t *testing.T, state *actorTransportFixture) *actorTransportFixture {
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
		return headertest.New(t, actorHeader{})
	}).AnyTimes()
	return state
}
func newActorVerifierFixture(t *testing.T, state *actorVerifierFixture) *actorVerifierFixture {
	t.Helper()
	m := mock_middleware.NewMockAccessTokenVerifier(gomock.NewController(t))
	state.MockAccessTokenVerifier = m
	m.EXPECT().Verify(gomock.Any()).DoAndReturn(func(string) (*authjwt.Claims, error) {
		return &authjwt.Claims{SessionID: "session", RegisteredClaims: jwtlib.RegisteredClaims{Subject: "7"}}, nil
	}).AnyTimes()
	return state
}
