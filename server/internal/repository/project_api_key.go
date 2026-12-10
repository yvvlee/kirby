package repository

import (
	"context"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

type ProjectAPIKeyRepository interface {
	Update(ctx context.Context, item *model.ProjectAPIKey) (int64, error)
	DeleteByField(ctx context.Context, field string, value any) (int64, error)
	Insert(ctx context.Context, item *model.ProjectAPIKey) (int64, error)
	List(ctx context.Context, environmentID, projectID int64) ([]model.ProjectAPIKey, error)
	FindByID(ctx context.Context, environmentID, projectID, keyID int64) (*model.ProjectAPIKey, error)
	LockByID(ctx context.Context, environmentID, projectID, keyID int64) (*model.ProjectAPIKey, error)
	LockByField(ctx context.Context, field string, value any) (*model.ProjectAPIKey, error)
}

type ProjectAPIKeyRepositoryImpl struct {
	*lorm.Repository[*model.ProjectAPIKey]
}

// NewProjectAPIKeyRepository binds ProjectAPIKeyRepository to the shared database engine.
func NewProjectAPIKeyRepository(db *infra.DB) *ProjectAPIKeyRepositoryImpl {
	return &ProjectAPIKeyRepositoryImpl{
		Repository: db.Repository[*model.ProjectAPIKey](),
	}
}

// List returns credentials within a live project and environment scope.
func (r *ProjectAPIKeyRepositoryImpl) List(ctx context.Context, environmentID, projectID int64) ([]model.ProjectAPIKey, error) {
	items, err := r.scope().Where(builder.Eq{
		"e.id": environmentID,
		"p.id": projectID,
	}).Desc("k.id").Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return modelValues(items), nil
}

// FindByID loads a credential only within its environment and project scope.
func (r *ProjectAPIKeyRepositoryImpl) FindByID(ctx context.Context, environmentID, projectID, keyID int64) (*model.ProjectAPIKey, error) {
	key, err := r.scope().Where(builder.Eq{
		"e.id": environmentID,
		"p.id": projectID,
		"k.id": keyID,
	}).Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return key, nil
}

// LockByID locks a scoped credential so competing rotation and revocation serialize.
func (r *ProjectAPIKeyRepositoryImpl) LockByID(ctx context.Context, environmentID, projectID, keyID int64) (*model.ProjectAPIKey, error) {
	key, err := r.scope().Where(builder.Eq{
		"e.id": environmentID,
		"p.id": projectID,
		"k.id": keyID,
	}).Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return key, nil
}

// scope selects only this model's columns so joined rows cannot overwrite its fields.
func (r *ProjectAPIKeyRepositoryImpl) scope() *lorm.SelectStmt[*model.ProjectAPIKey] {
	return r.QueryStmt().Select("k.*").From("project_api_keys AS k").
		InnerJoin("projects AS p ON p.id = k.project_id").
		InnerJoin("environments AS e ON e.project_id = p.id AND e.id = k.environment_id")
}

var _ ProjectAPIKeyRepository = (*ProjectAPIKeyRepositoryImpl)(nil)
