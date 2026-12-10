package repository

import (
	"context"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

type EnvironmentPermissionRepository interface {
	InsertAll(ctx context.Context, items []*model.EnvironmentPermissionGrant) (int64, error)
	List(ctx context.Context, environmentID int64) ([]model.EnvironmentPermissionGrant, error)
	DeleteRole(ctx context.Context, environmentID int64, role string) (int64, error)
	DeleteByField(ctx context.Context, field string, value any) (int64, error)
}

type EnvironmentPermissionRepositoryImpl struct {
	*lorm.Repository[*model.EnvironmentPermissionGrant]
}

// NewEnvironmentPermissionRepository binds EnvironmentPermissionRepository to the shared database engine.
func NewEnvironmentPermissionRepository(db *infra.DB) *EnvironmentPermissionRepositoryImpl {
	return &EnvironmentPermissionRepositoryImpl{
		Repository: db.Repository[*model.EnvironmentPermissionGrant](),
	}
}

// List returns all permission grants for an environment in ascending ID order.
func (r *EnvironmentPermissionRepositoryImpl) List(ctx context.Context, environmentID int64) ([]model.EnvironmentPermissionGrant, error) {
	fields := model.EnvironmentPermissionGrant_Cols()
	items, err := r.QueryStmt().Where(builder.Eq{fields.EnvironmentID(): environmentID}).Asc(fields.ID()).Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return modelValues(items), nil
}

// DeleteRole removes all grants for a single role in an environment.
func (r *EnvironmentPermissionRepositoryImpl) DeleteRole(ctx context.Context, environmentID int64, role string) (int64, error) {
	fields := model.EnvironmentPermissionGrant_Cols()
	rows, err := r.DeleteStmt().Where(builder.Eq{
		fields.EnvironmentID(): environmentID,
		fields.Role():          role,
	}).Exec(ctx)
	if err != nil {
		return 0, WrapDatabaseError(err)
	}
	return rows, nil
}

var _ EnvironmentPermissionRepository = (*EnvironmentPermissionRepositoryImpl)(nil)
