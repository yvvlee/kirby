package repository

import (
	"context"
	"time"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"
	"github.com/yvvlee/lorm/builder/try"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	commonv1 "github.com/yvvlee/kirby/server/proto/common"
)

type SnapshotFilter struct {
	ProjectID int64
	ConfigID  int64
	Status    *commonv1.Snapshot_Status
	IsUsing   *bool
}

type SnapshotRepository interface {
	LockForConfig(ctx context.Context, environmentID, configID int64) ([]model.Snapshot, error)
	FindReleasedSnapshot(ctx context.Context, projectID, configID int64) (*model.Snapshot, error)
	Insert(ctx context.Context, item *model.Snapshot) (int64, error)
	FindByID(ctx context.Context, environmentID, snapshotID int64) (*model.Snapshot, error)
	List(ctx context.Context, environmentID int64, filter SnapshotFilter, page PageRequest) (PageResult[model.Snapshot], error)
	FindReleasedForConfig(ctx context.Context, environmentID, configID int64) (*model.Snapshot, error)
	FindCurrentForConfig(ctx context.Context, environmentID, configID int64) (*model.Snapshot, error)
	FindAnyForConfig(ctx context.Context, environmentID, configID int64) (*model.Snapshot, error)
	ListReleasedConfigIDs(ctx context.Context, environmentID, projectID int64) ([]int64, error)
	Delete(ctx context.Context, id any) (int64, error)
	LockByID(ctx context.Context, environmentID, snapshotID int64) (*model.Snapshot, error)
	ClearCurrent(ctx context.Context, configID, exceptID, updatedBy int64) (int64, error)
	Update(ctx context.Context, item *model.Snapshot) (int64, error)
	DeleteByField(ctx context.Context, field string, value any) (int64, error)
}

type SnapshotRepositoryImpl struct {
	*lorm.Repository[*model.Snapshot]
}

// NewSnapshotRepository creates SnapshotRepositoryImpl with its shared database engine.
func NewSnapshotRepository(db *infra.DB) *SnapshotRepositoryImpl {
	return &SnapshotRepositoryImpl{
		Repository: db.Repository[*model.Snapshot](),
	}
}

// FindByID loads a snapshot only when it belongs to the requested environment scope.
func (r *SnapshotRepositoryImpl) FindByID(ctx context.Context, environmentID, snapshotID int64) (*model.Snapshot, error) {
	snapshot, err := r.scope().
		Where(builder.Eq{
			"e.id": environmentID,
			"s.id": snapshotID,
		}).
		Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return snapshot, nil
}

// List returns snapshots visible in the selected scope.
func (r *SnapshotRepositoryImpl) List(
	ctx context.Context,
	environmentID int64,
	filter SnapshotFilter,
	page PageRequest,
) (PageResult[model.Snapshot], error) {
	cond := builder.And{
		builder.Eq{
			"e.id": environmentID,
			"p.id": filter.ProjectID,
			"c.id": filter.ConfigID,
		},
		try.Equal("s.status", filter.Status),
		try.Equal("s.is_using", filter.IsUsing),
	}
	page = NormalizePage(page)
	rows, total, err := r.scope().Where(cond).OrderBy("s.id DESC").Page(ctx, uint64(page.Page), uint64(page.Limit))
	return pageResult[model.Snapshot](rows, total, page, err)
}

// FindReleasedForConfig finds the latest released snapshot in the requested configuration scope.
func (r *SnapshotRepositoryImpl) FindReleasedForConfig(ctx context.Context, environmentID, configID int64) (*model.Snapshot, error) {
	return r.findForConfig(ctx, environmentID, configID, builder.Eq{"s.status": commonv1.Snapshot_RELEASED})
}

// FindCurrentForConfig finds the current snapshot in the requested configuration scope.
func (r *SnapshotRepositoryImpl) FindCurrentForConfig(ctx context.Context, environmentID, configID int64) (*model.Snapshot, error) {
	return r.findForConfig(ctx, environmentID, configID, builder.Eq{"s.is_using": true})
}

// FindAnyForConfig checks for any snapshot before allowing configuration deletion.
func (r *SnapshotRepositoryImpl) FindAnyForConfig(ctx context.Context, environmentID, configID int64) (*model.Snapshot, error) {
	return r.findForConfig(ctx, environmentID, configID, nil)
}

func (r *SnapshotRepositoryImpl) findForConfig(ctx context.Context, environmentID, configID int64, cond builder.Sqlizer) (*model.Snapshot, error) {
	db := r.scope().Where(builder.Eq{
		"e.id": environmentID,
		"c.id": configID,
	})
	if cond != nil {
		db = db.Where(cond)
	}
	snapshot, err := db.OrderBy("s.id DESC").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return snapshot, nil
}

// ListReleasedConfigIDs lists distinct configuration IDs that have a released snapshot.
func (r *SnapshotRepositoryImpl) ListReleasedConfigIDs(ctx context.Context, environmentID, projectID int64) ([]int64, error) {
	ids, err := r.scope().Select("s.config_id").Distinct().Where(builder.Eq{
		"e.id":     environmentID,
		"p.id":     projectID,
		"s.status": commonv1.Snapshot_RELEASED,
	}).Asc("s.config_id").FindCols[int64](ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return ids, nil
}

// LockByID locks a scoped snapshot so concurrent writes share the same order.
func (r *SnapshotRepositoryImpl) LockByID(ctx context.Context, environmentID, snapshotID int64) (*model.Snapshot, error) {
	snapshot, err := r.scope().
		Where(builder.Eq{
			"e.id": environmentID,
			"s.id": snapshotID,
		}).
		Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return snapshot, nil
}

// ClearCurrent unmarks previously active snapshots for a configuration except exceptID.
func (r *SnapshotRepositoryImpl) ClearCurrent(ctx context.Context, configID, exceptID, updatedBy int64) (int64, error) {
	fields := model.Snapshot_Cols()
	rows, err := r.UpdateStmt().Where(builder.Eq{
		fields.ConfigID(): configID,
		fields.IsUsing():  true,
	}).Where(builder.NotEq{fields.ID(): exceptID}).
		Set(fields.Version(), builder.Expr("version + 1")).
		SetMap(map[string]any{
			fields.IsUsing():   false,
			fields.UpdatedBy(): updatedBy,
			fields.UpdatedAt(): time.Now().UTC(),
		}).Exec(ctx)
	if err != nil {
		return 0, WrapDatabaseError(err)
	}
	return rows, nil
}

// FindReleasedSnapshot locks the latest released snapshot for runtime reads.
func (r *SnapshotRepositoryImpl) FindReleasedSnapshot(ctx context.Context, projectID, configID int64) (*model.Snapshot, error) {
	fields := model.Snapshot_Cols()
	snapshot, err := r.QueryStmt().Where(builder.Eq{
		fields.ProjectID(): projectID,
		fields.ConfigID():  configID,
		fields.Status():    commonv1.Snapshot_RELEASED,
	}).Desc(fields.ID()).Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return snapshot, nil
}

// LockForConfig locks all snapshots of a configuration in ascending ID order.
func (r *SnapshotRepositoryImpl) LockForConfig(ctx context.Context, environmentID, configID int64) ([]model.Snapshot, error) {
	items, err := r.scope().
		Where(builder.Eq{
			"e.id": environmentID,
			"c.id": configID,
		}).
		OrderBy("s.id ASC").Suffix("FOR UPDATE").
		Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return modelValues(items), nil
}

// scope selects only this model's columns so joined rows cannot overwrite its fields.
func (r *SnapshotRepositoryImpl) scope() *lorm.SelectStmt[*model.Snapshot] {
	return r.QueryStmt().Select("s.*").From("snapshots AS s").
		InnerJoin("configs AS c ON c.id = s.config_id AND c.project_id = s.project_id").
		InnerJoin("projects AS p ON p.id = s.project_id").
		InnerJoin("environments AS e ON e.project_id = p.id AND e.id = c.environment_id")
}

var _ SnapshotRepository = (*SnapshotRepositoryImpl)(nil)
