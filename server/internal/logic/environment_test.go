package logic

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/permission/mock_permission"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
)

type environmentRepositoryFixture struct {
	*mock_repository.MockEnvironmentRepository

	items    []model.Environment
	assigned []model.Environment
}

type environmentUsersFixture struct {
	*mock_repository.MockUserRepository

	assigned []model.Environment
}

type environmentAuthorizerFixture struct {
	*mock_permission.MockAuthorizer
	system        bool
	allowed       map[int64]bool
	invalidated   [][2]int64
	invalidateErr error
}

func TestListUsesMembershipForOrdinaryUsersAndSystemAdmins(t *testing.T) {
	all := []model.Environment{{Meta: model.Meta{ID: 1}}, {Meta: model.Meta{ID: 2}}}
	assigned := []model.Environment{{Meta: model.Meta{ID: 2}}}
	environments := &environmentRepositoryFixture{items: all, assigned: assigned}
	users := &environmentUsersFixture{assigned: assigned}
	authorizer := &environmentAuthorizerFixture{allowed: map[int64]bool{}}

	container := wireTestContainer(t)

	(&environmentAuditFixture{}).configure(t, container.EnvironmentLogic.audits.(*mock_repository.MockAuditLogRepository))
	(&environmentGrantsFixture{}).configure(t, container.EnvironmentLogic.grants.(*mock_repository.MockEnvironmentPermissionRepository))
	environments.configure(t, container.EnvironmentLogic.environments.(*mock_repository.MockEnvironmentRepository))
	users.configure(t, container.EnvironmentLogic.users.(*mock_repository.MockUserRepository))
	authorizer.configure(t, container.EnvironmentLogic.permissions.(*mock_permission.MockAuthorizer))
	container.injectDirectTransactions()

	(&memberRejectRepoFixture{actor: "OWNER"}).configure(t, container.EnvironmentLogic.projectMembers.(*mock_repository.MockProjectMemberRepository))
	logic := container.EnvironmentLogic

	items, err := logic.List(context.Background(), permission.Actor{UserID: 7})
	if err != nil || len(items) != 1 || items[0].Id != 2 {
		t.Fatalf("ordinary list = %#v, err=%v", items, err)
	}
	authorizer.system = true
	items, err = logic.List(context.Background(), permission.Actor{UserID: 7})
	if err != nil || len(items) != 1 || items[0].Id != 2 {
		t.Fatalf("system list = %#v, err=%v", items, err)
	}
}

func TestEnvironmentManagementRequiresProjectOwner(t *testing.T) {
	for _, role := range []string{"MAINTAINER", "MEMBER", "GUEST", "UNKNOWN"} {
		t.Run(role, func(t *testing.T) {
			container2 := wireTestContainer(t)

			(&memberRejectRepoFixture{
				actor: role,
			}).configure(t, container2.EnvironmentLogic.projectMembers.(*mock_repository.MockProjectMemberRepository))
			l := container2.EnvironmentLogic

			_, err := l.Create(context.Background(), &entity.CreateEnvironmentParam{
				Actor:     permission.Actor{UserID: 7},
				ProjectID: 1,
			})
			if !errors.Is(err, permission.ErrForbidden) {
				t.Fatalf("create allowed for %s: %v", role, err)
			}
		})
	}
	container3 := wireTestContainer(t)

	(&memberRejectRepoFixture{actor: "OWNER"}).configure(t, container3.EnvironmentLogic.projectMembers.(*mock_repository.MockProjectMemberRepository))
	l := container3.EnvironmentLogic

	if err := l.requireProjectOwner(context.Background(), 7, 2); err == nil {
		t.Fatal("cross-project owner accepted")
	}
}

type environmentAuditFixture struct {
	*mock_repository.MockAuditLogRepository
}

type environmentGrantsFixture struct {
	*mock_repository.MockEnvironmentPermissionRepository
}

func (state *environmentGrantsFixture) configure(t *testing.T, m *mock_repository.MockEnvironmentPermissionRepository) {
	t.Helper()

	state.MockEnvironmentPermissionRepository = m
	m.EXPECT().InsertAll(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, items []*model.EnvironmentPermissionGrant) (int64, error) {
		return int64(len(items)), nil
	}).AnyTimes()
}
func (state *environmentAuthorizerFixture) configure(t *testing.T, m *mock_permission.MockAuthorizer) {
	t.Helper()

	state.MockAuthorizer = m
	m.EXPECT().Resolve(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) ([]string, bool, error) {
		return []string{permission.ProjectRead}, false, nil
	}).AnyTimes()
	m.EXPECT().Require(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		_, environmentID int64,
		_ ...string,
	) error {
		if state.allowed[environmentID] {
			return nil
		}
		return permission.ErrForbidden
	}).AnyTimes()
	m.EXPECT().RequireSystem(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, string) error {
		if state.system {
			return nil
		}
		return permission.ErrForbidden
	}).AnyTimes()
	m.EXPECT().Invalidate(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, userID, environmentID int64) error {
		state.invalidated = append(state.invalidated, [2]int64{userID, environmentID})
		return state.invalidateErr
	}).AnyTimes()
}
func (state *environmentAuditFixture) configure(t *testing.T, m *mock_repository.MockAuditLogRepository) {
	t.Helper()

	state.MockAuditLogRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, audit *model.AuditLog) (int64, error) {
		if audit.Action != "environment.create" || audit.RequestID == "" || audit.ResourceID == "" || audit.EnvironmentID == nil || *audit.EnvironmentID == 0 {
			return 0, errors.New("invalid create audit")
		}
		return 1, nil
	}).AnyTimes()
}
func (state *environmentRepositoryFixture) configure(t *testing.T, m *mock_repository.MockEnvironmentRepository) {
	t.Helper()

	state.MockEnvironmentRepository = m
	m.EXPECT().List(gomock.Any()).DoAndReturn(func(context.Context) ([]model.Environment, error) {
		return append([]model.Environment(nil), state.items...), nil
	}).AnyTimes()
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, id any) (*model.Environment, error) {
		for index := range state.items {
			if state.items[index].ID == id {
				item := state.items[index]
				return &item, nil
			}
		}
		return nil, errors.New("not found")
	}).AnyTimes()
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.Environment) (rowsAffected int64, err error) {
		item.ID = 99
		state.items = append(state.items, *item)
		return 1, nil
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *model.Environment) (rowsAffected int64, err error) {
		return
	}).AnyTimes()
	m.EXPECT().ListForUser(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64) ([]model.Environment, error) {
		return append([]model.Environment(nil), state.assigned...), nil
	}).AnyTimes()
}
func (state *environmentUsersFixture) configure(t *testing.T, m *mock_repository.MockUserRepository) {
	t.Helper()

	state.MockUserRepository = m
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, id any) (*model.User, error) {
		return &model.User{
			Meta:    model.Meta{ID: id.(int64)},
			Enabled: true,
		}, nil
	}).AnyTimes()
}
