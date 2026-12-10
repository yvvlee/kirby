package repository

import (
	"context"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

type ConfigEnumFilter struct {
	ProjectID int64
	ConfigID  int64
}

type ConfigEnumRepository interface {
	Get(ctx context.Context, id any) (*model.ConfigEnum, error)
	Insert(ctx context.Context, item *model.ConfigEnum) (int64, error)
	Update(ctx context.Context, item *model.ConfigEnum) (int64, error)
	DeleteByField(ctx context.Context, field string, value any) (int64, error)
	Delete(ctx context.Context, id any) (int64, error)
	List(ctx context.Context, environmentID int64, filter ConfigEnumFilter, page PageRequest) (PageResult[model.ConfigEnum], error)
	ListForConfig(ctx context.Context, environmentID, configID int64) ([]model.ConfigEnum, error)
}

type ConfigEnumRepositoryImpl struct {
	*lorm.Repository[*model.ConfigEnum]
}

// NewConfigEnumRepository creates ConfigEnumRepositoryImpl with its shared database engine.
func NewConfigEnumRepository(db *infra.DB) *ConfigEnumRepositoryImpl {
	return &ConfigEnumRepositoryImpl{
		Repository: db.Repository[*model.ConfigEnum](),
	}
}

// List returns enums visible in the selected scope.
func (r *ConfigEnumRepositoryImpl) List(ctx context.Context, environmentID int64, filter ConfigEnumFilter, page PageRequest) (PageResult[model.ConfigEnum], error) {
	condition := builder.Eq{
		"env.id": environmentID,
		"p.id":   filter.ProjectID,
		"c.id":   filter.ConfigID,
	}
	page = NormalizePage(page)
	rows, total, err := r.scope().Where(condition).Asc("e.id").Page(ctx, uint64(page.Page), uint64(page.Limit))
	return pageResult[model.ConfigEnum](rows, total, page, err)
}

// ListForConfig locks enum rows for a configuration in ascending ID order.
func (r *ConfigEnumRepositoryImpl) ListForConfig(ctx context.Context, environmentID, configID int64) ([]model.ConfigEnum, error) {
	rows, err := r.scope().Where(builder.Eq{
		"env.id": environmentID,
		"c.id":   configID,
	}).Asc("e.id").Suffix("FOR UPDATE").Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return modelValues(rows), nil
}

// scope selects only this model's columns so joined rows cannot overwrite its fields.
func (r *ConfigEnumRepositoryImpl) scope() *lorm.SelectStmt[*model.ConfigEnum] {
	return r.QueryStmt().Select("e.*").From("config_enums AS e").
		InnerJoin("configs AS c ON c.id = e.config_id").
		InnerJoin("projects AS p ON p.id = c.project_id").
		InnerJoin("environments AS env ON env.project_id = p.id AND env.id = c.environment_id")
}

var _ ConfigEnumRepository = (*ConfigEnumRepositoryImpl)(nil)
