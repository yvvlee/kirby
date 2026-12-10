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
func NewConfigRepository(db *infra.DB) *ConfigRepositoryImpl {
	return &ConfigRepositoryImpl{
		Repository: db.Repository[*model.Config](),
	}
}

// FindByID loads a configuration only when it belongs to the requested environment scope.
func (r *ConfigRepositoryImpl) FindByID(ctx context.Context, environmentID, configID int64) (*model.Config, error) {
	config, err := r.scope().
		Where(builder.Eq{
			"e.id": environmentID,
			"c.id": configID,
		}).
		Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return config, nil
}

// List returns configurations visible in the selected environment scope.
func (r *ConfigRepositoryImpl) List(ctx context.Context, environmentID int64, filter ConfigFilter, page PageRequest) (PageResult[model.Config], error) {
	cond := builder.And{
		builder.Eq{"e.id": environmentID},
		try.Equal("p.id", filter.ProjectID),
		try.Equal("p.key", filter.ProjectKey),
		try.Equal("c.key", filter.Key),
	}
	page = NormalizePage(page)
	rows, total, err := r.scope().Where(cond).OrderBy("c.id DESC").Page(ctx, uint64(page.Page), uint64(page.Limit))
	return pageResult[model.Config](rows, total, page, err)
}

// LockByID locks a scoped configuration so concurrent writes share the same order.
func (r *ConfigRepositoryImpl) LockByID(ctx context.Context, environmentID, configID int64) (*model.Config, error) {
	config, err := r.scope().
		Where(builder.Eq{
			"e.id": environmentID,
			"c.id": configID,
		}).
		Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return config, nil
}

// IncrementRuntimeVersion advances the runtime cache generation without integer overflow.
func (r *ConfigRepositoryImpl) IncrementRuntimeVersion(ctx context.Context, environmentID, configID int64) (rowsAffected int64, err error) {
	fields := model.Config_Cols()
	rowsAffected, err = r.UpdateStmt().ID(configID).
		Where(builder.Eq{fields.EnvironmentID(): environmentID}).
		Where(builder.Lt(fields.RuntimeVersion(), int64(math.MaxInt64))).
		Set(fields.RuntimeVersion(), builder.Expr("runtime_version + 1")).
		Set(fields.UpdatedAt(), time.Now().UTC()).
		Exec(ctx)
	if err != nil {
		return 0, WrapDatabaseError(err)
	}
	if rowsAffected == 0 {
		return 0, Unchanged("config runtime version")
	}
	return rowsAffected, nil
}

// ListForProject returns all configurations belonging to a project.
func (r *ConfigRepositoryImpl) ListForProject(ctx context.Context, projectID int64) ([]*model.Config, error) {
	fields := model.Config_Cols()
	items, err := r.QueryStmt().Where(builder.Eq{fields.ProjectID(): projectID}).Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return items, nil
}

// FindRuntimeConfig locks a live configuration within the authenticated project.
func (r *ConfigRepositoryImpl) FindRuntimeConfig(ctx context.Context, environmentID, projectID int64, configKey string) (*model.Config, error) {
	fields := model.Config_Cols()
	config, err := r.QueryStmt().Where(builder.Eq{
		fields.ProjectID():     projectID,
		fields.Key():           configKey,
		fields.EnvironmentID(): environmentID,
	}).Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return config, nil
}

// scope selects only this model's columns so joined rows cannot overwrite its fields.
func (r *ConfigRepositoryImpl) scope() *lorm.SelectStmt[*model.Config] {
	return r.QueryStmt().Select("c.*").From("configs AS c").
		InnerJoin("projects AS p ON p.id = c.project_id").
		InnerJoin("environments AS e ON e.project_id = p.id AND e.id = c.environment_id")
}

var _ ConfigRepository = (*ConfigRepositoryImpl)(nil)
