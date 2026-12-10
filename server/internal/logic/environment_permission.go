package logic

import (
	"context"
	"fmt"

	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
)

// EnvironmentPermissionRole represents the permission points assigned to one project role in an environment.
type EnvironmentPermissionRole struct {
	Role        string
	Permissions []string
}

// EnvironmentPermissionLogic manages per-environment role permission matrices.
type EnvironmentPermissionLogic struct {
	projects     repository.ProjectRepository
	grants       repository.EnvironmentPermissionRepository
	environments repository.EnvironmentRepository
	members      repository.ProjectMemberRepository
	transactions infra.Transactor
}

// NewEnvironmentPermissionLogic constructs EnvironmentPermissionLogic.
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

// Matrix returns the full permission matrix for an environment.
func (l *EnvironmentPermissionLogic) Matrix(
	ctx context.Context,
	actor permission.Actor,
	environmentID int64,
) ([]EnvironmentPermissionRole, error) {
	if err := l.requireManager(ctx, actor.UserID, environmentID); err != nil {
		return nil, err
	}
	items, err := l.grants.List(ctx, environmentID)
	if err != nil {
		return nil, err
	}
	return buildPermissionMatrix(items), nil
}

// Update validates and atomically replaces the environment permission matrix.
func (l *EnvironmentPermissionLogic) Update(
	ctx context.Context,
	actor permission.Actor,
	environmentID int64,
	roles []EnvironmentPermissionRole,
) ([]EnvironmentPermissionRole, error) {
	if err := validatePermissionMatrix(roles); err != nil {
		return nil, err
	}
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

func validatePermissionMatrix(roles []EnvironmentPermissionRole) error {
	seen := make(map[string]bool, len(roles))
	for _, role := range roles {
		if seen[role.Role] {
			return fmt.Errorf("%w: duplicate role", entity.ErrInvalid)
		}
		seen[role.Role] = true
		if err := validateRolePermissions(role); err != nil {
			return err
		}
	}
	return nil
}

func validateRolePermissions(role EnvironmentPermissionRole) error {
	switch permission.ProjectRole(role.Role) {
	case permission.ProjectRoleOwner, permission.ProjectRoleMaintainer, permission.ProjectRoleMember, permission.ProjectRoleGuest:
	default:
		return fmt.Errorf("%w: unknown role", entity.ErrInvalid)
	}
	seen := make(map[string]bool, len(role.Permissions))
	for _, point := range role.Permissions {
		if seen[point] {
			return fmt.Errorf("%w: duplicate permission", entity.ErrInvalid)
		}
		seen[point] = true
		switch permission.EnvironmentPermission(point) {
		case permission.EnvironmentPermissionRead,
			permission.EnvironmentPermissionWrite,
			permission.EnvironmentPermissionPublish,
			permission.EnvironmentPermissionAPIKeyManage:
		default:
			return fmt.Errorf("%w: unknown permission", entity.ErrInvalid)
		}
	}
	if permission.ProjectRole(role.Role) == permission.ProjectRoleOwner && len(seen) != 4 {
		return fmt.Errorf("%w: owner permissions cannot be restricted", entity.ErrInvalid)
	}
	return nil
}

func (l *EnvironmentPermissionLogic) replaceRoles(
	ctx context.Context,
	actorID, environmentID int64,
	roles []EnvironmentPermissionRole,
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

func buildPermissionMatrix(items []model.EnvironmentPermissionGrant) []EnvironmentPermissionRole {
	result := make([]EnvironmentPermissionRole, 0, 4)
	indexByRole := make(map[string]int, 4)
	for _, key := range []string{
		string(permission.ProjectRoleOwner),
		string(permission.ProjectRoleMaintainer),
		string(permission.ProjectRoleMember),
		string(permission.ProjectRoleGuest),
	} {
		indexByRole[key] = len(result)
		result = append(result, EnvironmentPermissionRole{
			Role:        key,
			Permissions: []string{},
		})
	}
	for _, item := range items {
		if index, ok := indexByRole[item.Role]; ok {
			result[index].Permissions = append(result[index].Permissions, item.Permission)
		}
	}
	result[indexByRole[string(permission.ProjectRoleOwner)]].Permissions = []string{
		string(permission.EnvironmentPermissionRead),
		string(permission.EnvironmentPermissionWrite),
		string(permission.EnvironmentPermissionPublish),
		string(permission.EnvironmentPermissionAPIKeyManage),
	}
	return result
}

func (l *EnvironmentPermissionLogic) replaceRole(ctx context.Context, actorID, environmentID int64, role EnvironmentPermissionRole) error {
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
	environment, err = l.environments.Lock(ctx, environmentID)
	if err != nil {
		return nil, repository.WrapDatabaseError(err)
	}
	if environment == nil {
		return nil, repository.Missing("environment")
	}
	return environment, nil
}
