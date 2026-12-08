package logic

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/yvvlee/kirby/server/internal/testutil/headertest"

	"go.uber.org/mock/gomock"

	adminv1 "github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/middleware/mock_middleware"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
	"github.com/yvvlee/kirby/server/internal/testutil/mock_transport"

	kratosmiddleware "github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	jwtlib "github.com/golang-jwt/jwt/v5"

	authjwt "github.com/yvvlee/kirby/server/internal/auth/jwt"
	adminmiddleware "github.com/yvvlee/kirby/server/internal/middleware"
	"github.com/yvvlee/kirby/server/internal/model"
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

func membershipContext(t *testing.T) context.Context {
	header := actorHeader{}
	header.Set("Authorization", "Bearer token")
	ctx := transport.NewServerContext(context.Background(), newActorTransportFixture(t, &actorTransportFixture{header: header}))
	users := wireTestContainer(t).AuthLogic.users.(*mock_repository.MockUserRepository)
	(&actorUsersFixture{}).configure(t, users)
	var result context.Context
	_, err := adminmiddleware.AdminAuth(newActorVerifierFixture(t, &actorVerifierFixture{}), users)(kratosmiddleware.Handler(func(
		ctx context.Context,
		_ any,
	) (any, error) {
		result = ctx
		return nil, nil
	}))(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

type memberRejectRepoFixture struct {
	*mock_repository.MockProjectMemberRepository

	actor    string
	target   string
	getErr   error
	countErr error
}

func TestMemberMutationsRejectUnauthorizedTargets(t *testing.T) {
	ctx := membershipContext(t)
	cases := []struct {
		name    string
		actor   string
		target  string
		project int64
	}{
		{"member", "MEMBER", "GUEST", 1},
		{"guest", "GUEST", "GUEST", 1},
		{"maintainer-owner", "MAINTAINER", "OWNER", 1},
		{"last-owner", "OWNER", "OWNER", 1},
		{"other-project", "OWNER", "GUEST", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			container := wireTestContainer(t)

			(&memberRejectRepoFixture{
				actor:  tc.actor,
				target: tc.target,
			}).configure(t, container.ProjectMemberLogic.members.(*mock_repository.MockProjectMemberRepository))
			l := container.ProjectMemberLogic

			_, err := l.mutateUpdateProjectMemberRole(ctx, &adminv1.UpdateProjectMemberRoleRequest{ProjectID: tc.project, UserID: 8, Role: "GUEST"})
			if err == nil {
				t.Fatal("role mutation allowed")
			}
			_, err = l.mutateRemoveProjectMember(ctx, &adminv1.ProjectMemberTargetRequest{ProjectID: tc.project, UserID: 8})
			if err == nil {
				t.Fatal("removal allowed")
			}
		})
	}
}
func TestMemberMutationPreservesDatabaseError(t *testing.T) {
	expected := errors.New("database unavailable")
	container := wireTestContainer(t)

	(&memberRejectRepoFixture{getErr: expected}).configure(t, container.ProjectMemberLogic.members.(*mock_repository.MockProjectMemberRepository))
	l := container.ProjectMemberLogic

	_, err := l.mutateAddProjectMember(membershipContext(t), &adminv1.AddProjectMemberRequest{ProjectID: 1, UserID: 8, Role: "GUEST"})
	if !errors.Is(err, expected) {
		t.Fatalf("error lost: %v", err)
	}
}
func (state *memberRejectRepoFixture) configure(t *testing.T, m *mock_repository.MockProjectMemberRepository) {
	t.Helper()

	state.MockProjectMemberRepository = m
	m.EXPECT().Get(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		projectID, userID int64,
	) (*model.ProjectMember, error) {
		if state.getErr != nil {
			return nil, state.getErr
		}
		if projectID != 1 {
			return nil, nil
		}
		role := state.target
		if userID == 7 {
			role = state.actor
		}
		return &model.ProjectMember{Role: role}, nil
	}).AnyTimes()
	m.EXPECT().CountOwners(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64) (int64, error) {
		return 1, state.countErr
	}).AnyTimes()
}
func (state *actorUsersFixture) configure(t *testing.T, m *mock_repository.MockUserRepository) {
	t.Helper()

	state.MockUserRepository = m
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (*model.User, error) {
		return &model.User{Meta: model.Meta{ID: 7}, Enabled: true}, nil
	}).AnyTimes()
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
