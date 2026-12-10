package repository

import (
	"context"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

type EnvironmentRepository interface {
	ListForUser(ctx context.Context, userID int64) ([]model.Environment, error)
	Lock(ctx context.Context, id any) (*model.Environment, error)
	DeleteByField(ctx context.Context, field string, value any) (int64, error)
	ListForProject(ctx context.Context, projectID int64) ([]*model.Environment, error)
	List(ctx context.Context) ([]model.Environment, error)
	Get(ctx context.Context, id any) (*model.Environment, error)
	Insert(ctx context.Context, item *model.Environment) (int64, error)
	Update(ctx context.Context, item *model.Environment) (int64, error)
}

type EnvironmentRepositoryImpl struct {
	*lorm.Repository[*model.Environment]
}

// NewEnvironmentRepository binds EnvironmentRepository to the shared database engine.
func NewEnvironmentRepository(db *infra.DB) *EnvironmentRepositoryImpl {
	return &EnvironmentRepositoryImpl{
		Repository: db.Repository[*model.Environment](),
	}
}

// List returns environments in ascending ID order.
func (r *EnvironmentRepositoryImpl) List(ctx context.Context) ([]model.Environment, error) {
	fields := model.Environment_Cols()
	environments, err := r.QueryStmt().Asc(fields.ID()).Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return modelValues(environments), nil
}

// ListForProject returns all environments belonging to a project.
func (r *EnvironmentRepositoryImpl) ListForProject(ctx context.Context, projectID int64) ([]*model.Environment, error) {
	fields := model.Environment_Cols()
	items, err := r.QueryStmt().Where(builder.Eq{fields.ProjectID(): projectID}).Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return items, nil
}

// ListForUser returns enabled environments visible to the given user.
func (r *EnvironmentRepositoryImpl) ListForUser(ctx context.Context, userID int64) ([]model.Environment, error) {
	environments, err := r.QueryStmt().
		From("environments e").
		Select("e.*").
		InnerJoin("project_members pm ON pm.project_id = e.project_id").
		Where(builder.Eq{
			"e.enabled":  true,
			"pm.user_id": userID,
		}).
		Asc("e.id").
		Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return modelValues(environments), nil
}

var _ EnvironmentRepository = (*EnvironmentRepositoryImpl)(nil)
