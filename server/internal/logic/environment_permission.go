package logic

import (
	"context"

	adminv1 "github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
)

type EnvironmentPermissionLogic struct {
	projects     repository.ProjectRepository
	grants       repository.EnvironmentPermissionRepository
	environments repository.EnvironmentRepository
	members      repository.ProjectMemberRepository
	transactions infra.Transactor
}

// NewEnvironmentPermissionLogic enforces environment permission boundaries.
// Parameters: context and the explicitly scoped input or dependencies.
// Returns: the requested result or a persistence or authorization error.
// Throws: none; failures are returned.
func NewEnvironmentPermissionLogic(
	grants repository.EnvironmentPermissionRepository,
	environments repository.EnvironmentRepository,
	members repository.ProjectMemberRepository,
	transactions infra.Transactor,
	projects repository.ProjectRepository,
) *EnvironmentPermissionLogic {
	return &EnvironmentPermissionLogic{
		projects:     projects,
		grants:       grants,
		environments: environments,
		members:      members,
		transactions: transactions,
	}
}

// Matrix enforces environment permission boundaries.
// Parameters: context and the explicitly scoped input or dependencies.
// Returns: the requested result or a persistence or authorization error.
// Throws: none; failures are returned.
func (l *EnvironmentPermissionLogic) Matrix(
	ctx context.Context,
	actor permission.Actor,
	environmentID int64,
) ([]*adminv1.EnvironmentPermissionRole, error) {
	if err := l.requireManager(ctx, actor.UserID, environmentID); err != nil {
		return nil, err
	}
	items, err := l.grants.List(ctx, environmentID)
	if err != nil {
		return nil, err
	}
	return matrixToProto(items), nil
}

// Update enforces environment permission boundaries.
// Parameters: context and the explicitly scoped input or dependencies.
// Returns: the requested result or a persistence or authorization error.
// Throws: none; failures are returned.
func (l *EnvironmentPermissionLogic) Update(
	ctx context.Context,
	actor permission.Actor,
	environmentID int64,
	roles []*adminv1.EnvironmentPermissionRole,
) ([]*adminv1.EnvironmentPermissionRole, error) {
	err := l.transactions.TX(ctx, func(txctx context.Context) error {
		environment, err := l.lockEnvironment(txctx, environmentID)
		if err != nil {
			return err
		}
		if err := l.requireManager(txctx, actor.UserID, environmentID); err != nil {
			return err
		}
		if err := l.replaceRoles(txctx, actor.UserID, environmentID, roles); err != nil {
			return err
		}
		environment.UpdatedBy = actor.UserID
		return writeModel("environment", l.environments.Update, txctx, environment)
	})
	if err != nil {
		return nil, err
	}
	return l.Matrix(ctx, actor, environmentID)
}

func (l *EnvironmentPermissionLogic) replaceRoles(
	ctx context.Context,
	actorID, environmentID int64,
	roles []*adminv1.EnvironmentPermissionRole,
) error {
	for _, role := range roles {
		if err := l.replaceRole(ctx, actorID, environmentID, role); err != nil {
			return err
		}
	}
	return nil
}

func (l *EnvironmentPermissionLogic) requireManager(ctx context.Context, userID, environmentID int64) error {
	environment, err := l.environments.Get(ctx, environmentID)
	if err != nil {
		return err
	}
	if environment == nil {
		return repository.Missing("environment")
	}
	member, err := l.members.Get(ctx, environment.ProjectID, userID)
	if err != nil {
		return err
	}
	if member == nil {
		return permission.ErrForbidden
	}
	if member.Role != string(permission.ProjectRoleOwner) && member.Role != string(permission.ProjectRoleMaintainer) {
		return permission.ErrForbidden
	}
	return nil
}

func matrixToProto(items []model.EnvironmentPermissionGrant) []*adminv1.EnvironmentPermissionRole {
	result := make([]*adminv1.EnvironmentPermissionRole, 0, 4)
	byRole := map[string]*adminv1.EnvironmentPermissionRole{}
	for _, key := range []string{"OWNER", "MAINTAINER", "MEMBER", "GUEST"} {
		role := &adminv1.EnvironmentPermissionRole{
			Role:        key,
			Permissions: []string{},
		}
		byRole[key] = role
		result = append(result, role)
	}
	for _, item := range items {
		byRole[item.Role].Permissions = append(byRole[item.Role].Permissions, item.Permission)
	}
	byRole["OWNER"].Permissions = []string{"READ", "WRITE", "PUBLISH", "API_KEY_MANAGE"}
	return result
}

func (l *EnvironmentPermissionLogic) replaceRole(ctx context.Context, actorID, environmentID int64, role *adminv1.EnvironmentPermissionRole) error {
	if _, err := l.grants.DeleteRole(ctx, environmentID, role.Role); err != nil {
		return err
	}
	grants := make([]*model.EnvironmentPermissionGrant, 0, len(role.Permissions))
	for _, point := range role.Permissions {
		grants = append(grants, &model.EnvironmentPermissionGrant{
			EnvironmentID: environmentID,
			Role:          role.Role,
			Permission:    point,
			CreatedBy:     actorID,
		})
	}
	if len(grants) == 0 {
		return nil
	}
	return writeModel("environment grants", l.grants.InsertAll, ctx, grants)
}

func (l *EnvironmentPermissionLogic) lockEnvironment(ctx context.Context, environmentID int64) (*model.Environment, error) {
	environment, err := l.environments.Get(ctx, environmentID)
	if err != nil {
		return nil, err
	}
	if environment == nil {
		return nil, repository.Missing("environment")
	}
	project, err := l.projects.LockByID(ctx, 0, environment.ProjectID)
	if err != nil {
		return nil, err
	}
	if project == nil {
		return nil, repository.Missing("project")
	}
	environment, err = l.environments.LockByID(ctx, environmentID)
	if err != nil {
		return nil, err
	}
	if environment == nil {
		return nil, repository.Missing("environment")
	}
	return environment, nil
}
