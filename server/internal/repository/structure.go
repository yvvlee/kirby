package repository

import (
	"context"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"
	"github.com/yvvlee/lorm/builder/try"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

type StructureFilter struct {
	ProjectID          int64
	ConfigID           int64
	IgnoreDependencyID *int64
}

type StructureRepository interface {
	Get(ctx context.Context, id any) (*model.Structure, error)
	Insert(ctx context.Context, item *model.Structure) (int64, error)
	Update(ctx context.Context, item *model.Structure) (int64, error)
	DeleteByField(ctx context.Context, field string, value any) (int64, error)
	Delete(ctx context.Context, id any) (int64, error)
	List(ctx context.Context, environmentID int64, filter StructureFilter, page PageRequest) (PageResult[model.Structure], error)
	ListForConfig(ctx context.Context, environmentID, configID int64) ([]model.Structure, error)
}

type StructureRepositoryImpl struct {
	*lorm.Repository[*model.Structure]
}

// NewStructureRepository creates StructureRepositoryImpl with its shared database engine.
//
// Parameters: storage supplies the shared database engine.
// Returns: *StructureRepositoryImpl.
// Throws: none.
func NewStructureRepository(storage *infra.Storage) *StructureRepositoryImpl {
	return &StructureRepositoryImpl{
		Repository: storage.CoreDB.Repository[*model.Structure](),
	}
}

// List returns the resources visible in the selected scope.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; filter restricts the returned rows; page contains pagination bounds.
// Returns: the scoped page, total row count, normalized page number and limit, or a database error.
// Throws: none.
func (r *StructureRepositoryImpl) List(ctx context.Context, environmentID int64, filter StructureFilter, page PageRequest) (PageResult[model.Structure], error) {
	condition := builder.And{
		builder.Eq{
			"e.id": environmentID,
			"p.id": filter.ProjectID,
			"c.id": filter.ConfigID,
		},
		try.NotEqual("s.id", filter.IgnoreDependencyID),
	}
	query := r.scope().Where(condition).Asc("s.id")
	page = NormalizePage(page)
	// #nosec G115 -- NormalizePage guarantees positive page and limit values.
	rows, total, err := query.Page(ctx, uint64(page.Page), uint64(page.Limit))
	return pageResult[model.Structure](rows, total, page, err)
}

// ListForConfig locks rows in primary-key order.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; configID selects the configuration.
// Returns: live children in ID order after locking, or a database error.
// Throws: none.
func (r *StructureRepositoryImpl) ListForConfig(ctx context.Context, environmentID, configID int64) ([]model.Structure, error) {
	rows, err := r.scope().Where(builder.Eq{
		"e.id": environmentID,
		"c.id": configID,
	}).Asc("s.id").Suffix("FOR UPDATE").Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return modelValues(rows), nil
}

var _ StructureRepository = (*StructureRepositoryImpl)(nil)

// scope selects only this model’s columns so joined rows cannot overwrite its fields.
func (r *StructureRepositoryImpl) scope() *lorm.SelectStmt[*model.Structure] {
	return r.Engine().Query[*model.Structure]().Select("s.*").From("structures AS s").
		InnerJoin("configs AS c ON c.id = s.config_id").
		InnerJoin("projects AS p ON p.id = c.project_id").
		InnerJoin("environments AS e ON e.project_id = p.id AND e.id = c.environment_id")
}
