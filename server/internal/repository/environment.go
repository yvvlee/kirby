package repository

import (
	"context"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

type EnvironmentUpdate struct {
	Name        string
	Description string
	Enabled     bool
	UpdatedBy   int64
	Version     int64
}

type EnvironmentRepository interface {
	ListForUser(ctx context.Context, userID int64) ([]model.Environment, error)
	LockByID(ctx context.Context, id int64) (*model.Environment, error)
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

// NewEnvironmentRepository binds the EnvironmentRepository to the application database.
//
// Parameters: storage supplies the shared CoreDB engine and its transaction context.
// Returns: the configured EnvironmentRepository.
// Throws: none.
func NewEnvironmentRepository(storage *infra.Storage) *EnvironmentRepositoryImpl {
	return &EnvironmentRepositoryImpl{
		Repository: storage.CoreDB.Repository[*model.Environment](),
	}
}

// List returns environments in stable ID order for administration.
//
// Parameters: ctx controls the database read.
// Returns: environments ordered by ID, or a database error.
// Throws: none; failures are returned as errors.
func (r *EnvironmentRepositoryImpl) List(ctx context.Context) ([]model.Environment, error) {
	fields := new(model.Environment).LormCols()
	environments, err := r.Engine().Query[*model.Environment]().
		Asc(fields.ID()).Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return modelValues(environments), nil
}

var _ EnvironmentRepository = (*EnvironmentRepositoryImpl)(nil)

// LockByID performs a model-scoped persistence operation.
// Parameters: ctx carries a transaction; id selects the environment.
// Returns: the locked model, nil when absent, or a database error.
// Throws: none; errors are returned.
func (r *EnvironmentRepositoryImpl) LockByID(ctx context.Context, id int64) (*model.Environment, error) {
	item, _, err := r.Engine().Query[*model.Environment]().ID(id).Suffix("FOR UPDATE").Get(ctx)
	return item, WrapDatabaseError(err)
}

// ListForProject performs a model-scoped persistence operation.
// Parameters: ctx controls reads; projectID selects ownership.
// Returns: matching environments or a database error.
// Throws: none; errors are returned.
func (r *EnvironmentRepositoryImpl) ListForProject(ctx context.Context, projectID int64) ([]*model.Environment, error) {
	items, err := r.Engine().Query[*model.Environment]().Where(builder.Eq{"project_id": projectID}).Find(ctx)
	return items, WrapDatabaseError(err)
}

// ListForUser returns enabled environments visible to the current account.
//
// Parameters: ctx controls the read; user is the current persisted account and determines administrator visibility.
// Returns: visible environments ordered by ID, or a database error.
// Throws: none; failures are returned as errors.
func (r *EnvironmentRepositoryImpl) ListForUser(ctx context.Context, userID int64) ([]model.Environment, error) {
	query := r.Engine().Query[*model.Environment]().From("environments e").Select("e.*").
		Where(builder.Eq{
			"e.enabled": true,
		}).Asc("e.id")
	query.InnerJoin("project_members pm ON pm.project_id = e.project_id").Where(builder.Eq{"pm.user_id": userID})
	environments, err := query.Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return modelValues(environments), nil
}
