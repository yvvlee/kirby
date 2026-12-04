package repository

import (
	"context"
	"math"
	"time"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"
	"github.com/yvvlee/lorm/builder/try"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

type ConfigFilter struct {
	ProjectID  *int64
	ProjectKey *string
	Key        *string
}

type ConfigRepository interface {
	FindRuntimeConfig(ctx context.Context, environmentID, projectID int64, configKey string) (*model.Config, error)

	IncrementRuntimeVersion(ctx context.Context, environmentID, configID int64) (int64, error)
	DeleteByField(ctx context.Context, field string, value any) (int64, error)
	ListForProject(ctx context.Context, projectID int64) ([]*model.Config, error)
	Update(ctx context.Context, item *model.Config) (int64, error)
	Delete(ctx context.Context, id any) (int64, error)
	Insert(ctx context.Context, item *model.Config) (int64, error)
	FindByID(ctx context.Context, environmentID, configID int64) (*model.Config, error)
	List(ctx context.Context, environmentID int64, filter ConfigFilter, page PageRequest) (PageResult[model.Config], error)
	LockByID(ctx context.Context, environmentID, configID int64) (*model.Config, error)
}

type ConfigRepositoryImpl struct {
	*lorm.Repository[*model.Config]
}

// NewConfigRepository creates ConfigRepositoryImpl with its shared database engine.
//
// Parameters: storage supplies the shared database engine.
// Returns: *ConfigRepositoryImpl.
// Throws: none.
func NewConfigRepository(storage *infra.Storage) *ConfigRepositoryImpl {
	return &ConfigRepositoryImpl{
		Repository: storage.CoreDB.Repository[*model.Config](),
	}
}

// FindByID loads a resource only when it belongs to the requested scope.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; configID selects the configuration.
// Returns: the live row, or nil when the ID is missing, deleted, or outside the environment.
// Throws: none.
func (r *ConfigRepositoryImpl) FindByID(ctx context.Context, environmentID, configID int64) (*model.Config, error) {
	config, has, err := r.scope().
		Where(builder.Eq{
			"e.id": environmentID,
			"c.id": configID,
		}).
		Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !has {
		return nil, nil
	}
	return config, nil
}

// List returns the resources visible in the selected scope.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; filter restricts the returned rows; page contains pagination bounds.
// Returns: the scoped page, total row count, normalized page number and limit, or a database error.
// Throws: none.
func (r *ConfigRepositoryImpl) List(ctx context.Context, environmentID int64, filter ConfigFilter, page PageRequest) (PageResult[model.Config], error) {
	cond := builder.And{
		builder.Eq{"e.id": environmentID},
		try.Equal("p.id", filter.ProjectID),
		try.Equal("p.key", filter.ProjectKey),
		try.Equal("c.key", filter.Key),
	}
	page = NormalizePage(page)
	// #nosec G115 -- NormalizePage guarantees positive page and limit values.
	rows, total, err := r.scope().Where(cond).OrderBy("c.id DESC").Page(ctx, uint64(page.Page), uint64(page.Limit))
	return pageResult[model.Config](rows, total, page, err)
}

// LockByID locks a scoped resource so concurrent writes share the same order.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; configID selects the configuration.
// Returns: the locked live row, or nil for a missing or inaccessible resource; requires the caller’s transaction.
// Throws: none.
func (r *ConfigRepositoryImpl) LockByID(ctx context.Context, environmentID, configID int64) (*model.Config, error) {
	config, has, err := r.scope().
		Where(builder.Eq{
			"e.id": environmentID,
			"c.id": configID,
		}).
		Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !has {
		return nil, nil
	}
	return config, nil
}

var _ ConfigRepository = (*ConfigRepositoryImpl)(nil)

// scope selects only this model’s columns so joined rows cannot overwrite its fields.
func (r *ConfigRepositoryImpl) scope() *lorm.SelectStmt[*model.Config] {
	return r.Engine().Query[*model.Config]().Select("c.*").From("configs AS c").
		InnerJoin("projects AS p ON p.id = c.project_id").
		InnerJoin("environments AS e ON e.project_id = p.id AND e.id = c.environment_id")
}

// IncrementRuntimeVersion advances the runtime cache generation without integer overflow.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; configID selects the configuration.
// Returns: rowsAffected after advancing the runtime generation and UTC update time while retaining the edit version; ErrNoRowsAffected at the integer limit.
// Throws: none.
func (r *ConfigRepositoryImpl) IncrementRuntimeVersion(ctx context.Context, environmentID, configID int64) (rowsAffected int64, err error) {
	fields := new(model.Config).LormCols()
	rowsAffected, err = r.Engine().Update[*model.Config]().ID(configID).
		Where(builder.Eq{fields.EnvironmentID(): environmentID}).
		Where(builder.Lt("runtime_version", int64(math.MaxInt64))).
		Set(fields.RuntimeVersion(), builder.Expr("runtime_version + 1")).
		Set(fields.UpdatedAt(), time.Now()).
		Exec(ctx)
	if err != nil {
		err = WrapDatabaseError(err)
		return
	}
	if rowsAffected == 0 {
		err = Unchanged("config runtime version")
		return
	}
	return
}

// ListForProject performs a model-scoped persistence operation.
// Parameters: ctx controls reads; projectID selects ownership.
// Returns: matching configurations or a database error.
// Throws: none; errors are returned.
func (r *ConfigRepositoryImpl) ListForProject(ctx context.Context, projectID int64) ([]*model.Config, error) {
	items, err := r.Engine().Query[*model.Config]().Where(builder.Eq{"project_id": projectID}).Find(ctx)
	return items, WrapDatabaseError(err)
}

// FindRuntimeConfig locks a live configuration within the authenticated project.
//
// Parameters: ctx carries the runtime transaction; environmentID and projectID define ownership; configKey selects the configuration.
// Returns: the locked configuration, nil when absent, or a database error.
// Throws: none; failures are returned as errors.
func (r *ConfigRepositoryImpl) FindRuntimeConfig(ctx context.Context, environmentID, projectID int64, configKey string) (*model.Config, error) {
	fields := new(model.Config).LormCols()
	config, found, err := r.Engine().Query[*model.Config]().Where(builder.Eq{
		fields.ProjectID():     projectID,
		fields.Key():           configKey,
		fields.EnvironmentID(): environmentID,
	}).Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !found {
		return nil, nil
	}
	return config, nil
}
