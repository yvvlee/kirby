package logic

import (
	"context"
	"errors"
	"testing"

	adminv1 "github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
)

type matrixEnvironments struct {
	repository.EnvironmentRepository
}

func (matrixEnvironments) Get(context.Context, any) (*model.Environment, error) {
	return &model.Environment{ProjectID: 7}, nil
}

type matrixMembers struct {
	repository.ProjectMemberRepository
	projectID int64
}

func (m matrixMembers) Get(_ context.Context, projectID, _ int64) (*model.ProjectMember, error) {
	if projectID != m.projectID {
		return nil, nil
	}
	return &model.ProjectMember{Role: "OWNER"}, nil
}

type matrixGrants struct {
	repository.EnvironmentPermissionRepository
	items  []model.EnvironmentPermissionGrant
	locked bool
}

func (g *matrixGrants) List(context.Context, int64) ([]model.EnvironmentPermissionGrant, error) {
	return g.items, nil
}
func (g *matrixGrants) DeleteRole(context.Context, int64, string) (int64, error) {
	g.items = nil
	return 1, nil
}
func (g *matrixGrants) InsertAll(_ context.Context, items []*model.EnvironmentPermissionGrant) (int64, error) {
	for _, item := range items {
		g.items = append(g.items, *item)
	}
	return int64(len(items)), nil
}
func (matrixEnvironments) LockByID(context.Context, int64) (*model.Environment, error) {
	return &model.Environment{ProjectID: 7}, nil
}
func (matrixEnvironments) Update(context.Context, *model.Environment) (int64, error) { return 1, nil }

type matrixProjects struct {
	repository.ProjectRepository
	grants *matrixGrants
}

func (m matrixProjects) LockByID(context.Context, int64, int64) (*model.Project, error) {
	m.grants.locked = true
	return &model.Project{}, nil
}

type matrixTX struct{}

func (matrixTX) TX(ctx context.Context, f func(context.Context) error) error { return f(ctx) }
func TestMatrixProjectBoundaryAndReplacement(t *testing.T) {
	grants := &matrixGrants{}
	logic := NewEnvironmentPermissionLogic(grants, matrixEnvironments{}, matrixMembers{projectID: 8}, matrixTX{}, matrixProjects{grants: grants})
	_, err := logic.Update(context.Background(), permission.Actor{UserID: 1}, 2, nil)
	if !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("cross-project access: %v", err)
	}
	logic.members = matrixMembers{projectID: 7}
	for _, points := range [][]string{{"READ", "WRITE"}, {}, {"WRITE"}} {
		result, err := logic.Update(context.Background(), permission.Actor{UserID: 1}, 2, []*adminv1.EnvironmentPermissionRole{{Role: "MEMBER", Permissions: points}})
		if err != nil {
			t.Fatal(err)
		}
		if len(result) != 4 || len(result[2].Permissions) != len(points) || len(result[0].Permissions) != 4 || !grants.locked {
			t.Fatalf("unexpected matrix: %v", result)
		}
	}
}
