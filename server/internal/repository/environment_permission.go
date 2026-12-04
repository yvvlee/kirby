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

// NewEnvironmentPermissionRepository enforces environment permission boundaries.
// Parameters: context and the explicitly scoped input or dependencies.
// Returns: the requested result or a persistence or authorization error.
// Throws: none; failures are returned.
func NewEnvironmentPermissionRepository(storage *infra.Storage) *EnvironmentPermissionRepositoryImpl {
	return &EnvironmentPermissionRepositoryImpl{Repository: storage.CoreDB.Repository[*model.EnvironmentPermissionGrant]()}
}

// List enforces environment permission boundaries.
// Parameters: context and the explicitly scoped input or dependencies.
// Returns: the requested result or a persistence or authorization error.
// Throws: none; failures are returned.
func (r *EnvironmentPermissionRepositoryImpl) List(ctx context.Context, environmentID int64) ([]model.EnvironmentPermissionGrant, error) {
	f := new(model.EnvironmentPermissionGrant).LormCols()
	items, err := r.Engine().Query[*model.EnvironmentPermissionGrant]().Where(builder.Eq{f.EnvironmentID(): environmentID}).Asc(f.ID()).Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return modelValues(items), nil
}

// DeleteRole performs a model-scoped persistence operation.
// Parameters: ctx carries the transaction; environmentID and role select grants.
// Returns: the number of removed grants or a database error.
// Throws: none; errors are returned.
func (r *EnvironmentPermissionRepositoryImpl) DeleteRole(ctx context.Context, environmentID int64, role string) (int64, error) {
	rows, err := r.Engine().Delete[*model.EnvironmentPermissionGrant]().Where(builder.Eq{
		"environment_id": environmentID,
		"role":           role,
	}).Exec(ctx)
	return rows, WrapDatabaseError(err)
}
