package logic

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	adminv1 "github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
)

type matrixEnvironmentsFixture struct {
	*mock_repository.MockEnvironmentRepository
}

type matrixMembersFixture struct {
	*mock_repository.MockProjectMemberRepository

	projectID int64
}

type matrixGrantsFixture struct {
	*mock_repository.MockEnvironmentPermissionRepository

	items  []model.EnvironmentPermissionGrant
	locked bool
}

type matrixProjectsFixture struct {
	*mock_repository.MockProjectRepository

	grants *matrixGrantsFixture
}

func TestMatrixProjectBoundaryAndReplacement(t *testing.T) {
	grants := &matrixGrantsFixture{}

	container := wireTestContainer(t)

	grants.configure(t, container.EnvironmentPermissionLogic.grants.(*mock_repository.MockEnvironmentPermissionRepository))
	(&matrixEnvironmentsFixture{}).configure(t, container.EnvironmentPermissionLogic.environments.(*mock_repository.MockEnvironmentRepository))
	members := &matrixMembersFixture{projectID: 8}
	members.configure(t, container.EnvironmentPermissionLogic.members.(*mock_repository.MockProjectMemberRepository))
	container.injectDirectTransactions()

	(&matrixProjectsFixture{grants: grants}).configure(t, container.EnvironmentPermissionLogic.projects.(*mock_repository.MockProjectRepository))
	logic := container.EnvironmentPermissionLogic

	_, err := logic.Update(context.Background(), permission.Actor{UserID: 1}, 2, nil)
	if !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("cross-project access: %v", err)
	}
	members.projectID = 7
	for _, points := range [][]string{{"READ", "WRITE"}, {}, {"WRITE"}} {
		result, err := logic.Update(context.Background(), permission.Actor{UserID: 1}, 2, []*adminv1.EnvironmentPermissionRole{
			{
				Role:        "MEMBER",
				Permissions: points,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(result) != 4 || len(result[2].Permissions) != len(points) || len(result[0].Permissions) != 4 || !grants.locked {
			t.Fatalf("unexpected matrix: %v", result)
		}
	}
}
func (state *matrixEnvironmentsFixture) configure(t *testing.T, m *mock_repository.MockEnvironmentRepository) {
	t.Helper()

	state.MockEnvironmentRepository = m
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (*model.Environment, error) {
		return &model.Environment{ProjectID: 7}, nil
	}).AnyTimes()
	m.EXPECT().LockByID(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64) (*model.Environment, error) {
		return &model.Environment{ProjectID: 7}, nil
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *model.Environment) (int64, error) {
		return 1, nil
	}).AnyTimes()
}
func (state *matrixGrantsFixture) configure(t *testing.T, m *mock_repository.MockEnvironmentPermissionRepository) {
	t.Helper()

	state.MockEnvironmentPermissionRepository = m
	m.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64) ([]model.EnvironmentPermissionGrant, error) {
		return state.items, nil
	}).AnyTimes()
	m.EXPECT().DeleteRole(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, string) (int64, error) {
		state.items = nil
		return 1, nil
	}).AnyTimes()
	m.EXPECT().InsertAll(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, items []*model.EnvironmentPermissionGrant) (int64, error) {
		for _, item := range items {
			state.items = append(state.items, *item)
		}
		return int64(len(items)), nil
	}).AnyTimes()
}
func (state *matrixProjectsFixture) configure(t *testing.T, m *mock_repository.MockProjectRepository) {
	t.Helper()

	state.MockProjectRepository = m
	m.EXPECT().LockByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) (*model.Project, error) {
		state.grants.locked = true
		return &model.Project{}, nil
	}).AnyTimes()
}
func (state *matrixMembersFixture) configure(t *testing.T, m *mock_repository.MockProjectMemberRepository) {
	t.Helper()

	state.MockProjectMemberRepository = m
	m.EXPECT().Get(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, projectID, _ int64) (*model.ProjectMember, error) {
		if projectID != state.projectID {
			return nil, nil
		}
		return &model.ProjectMember{Role: "OWNER"}, nil
	}).AnyTimes()
}
