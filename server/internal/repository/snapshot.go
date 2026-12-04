package repository

import (
	"context"
	"time"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"
	"github.com/yvvlee/lorm/builder/try"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

type SnapshotFilter struct {
	ProjectID int64
	ConfigID  int64
	Status    *model.SnapshotStatus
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
//
// Parameters: storage supplies the shared database engine.
// Returns: *SnapshotRepositoryImpl.
// Throws: none.
func NewSnapshotRepository(storage *infra.Storage) *SnapshotRepositoryImpl {
	return &SnapshotRepositoryImpl{
		Repository: storage.CoreDB.Repository[*model.Snapshot](),
	}
}

// FindByID loads a resource only when it belongs to the requested scope.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; snapshotID selects the snapshot.
// Returns: the live row, or nil when the ID is missing, deleted, or outside the environment.
// Throws: none.
func (r *SnapshotRepositoryImpl) FindByID(ctx context.Context, environmentID, snapshotID int64) (*model.Snapshot, error) {
	snapshot, has, err := r.scope().
		Where(builder.Eq{
			"e.id": environmentID,
			"s.id": snapshotID,
		}).
		Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !has {
		return nil, nil
	}
	return snapshot, nil
}

// List returns the resources visible in the selected scope.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; filter restricts the returned rows; page contains pagination bounds.
// Returns: the scoped page, total row count, normalized page number and limit, or a database error.
// Throws: none.
func (r *SnapshotRepositoryImpl) List(ctx context.Context, environmentID int64, filter SnapshotFilter, page PageRequest) (PageResult[model.Snapshot], error) {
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
	// #nosec G115 -- NormalizePage guarantees positive page and limit values.
	rows, total, err := r.scope().Where(cond).OrderBy("s.id DESC").Page(ctx, uint64(page.Page), uint64(page.Limit))
	return pageResult[model.Snapshot](rows, total, page, err)
}

// FindReleasedForConfig finds the published snapshot in the requested configuration scope.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; configID selects the configuration.
// Returns: the newest released snapshot, or nil if none is visible in the scope.
// Throws: none.
func (r *SnapshotRepositoryImpl) FindReleasedForConfig(ctx context.Context, environmentID, configID int64) (*model.Snapshot, error) {
	return r.findForConfig(ctx, environmentID, configID, builder.Eq{"s.status": model.SnapshotStatusReleased})
}

// FindCurrentForConfig finds the current snapshot in the requested configuration scope.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; configID selects the configuration.
// Returns: the current snapshot, or nil if no selection is visible in the scope.
// Throws: none.
func (r *SnapshotRepositoryImpl) FindCurrentForConfig(ctx context.Context, environmentID, configID int64) (*model.Snapshot, error) {
	return r.findForConfig(ctx, environmentID, configID, builder.Eq{"s.is_using": true})
}

// FindAnyForConfig checks for snapshots before allowing configuration deletion.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; configID selects the configuration.
// Returns: the newest live snapshot, or nil when deletion has no snapshot dependency.
// Throws: none.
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
	snapshot, has, err := db.OrderBy("s.id DESC").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !has {
		return nil, nil
	}
	return snapshot, nil
}

// ListReleasedConfigIDs lists configuration IDs that have a visible published snapshot.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; projectID selects the project.
// Returns: distinct configuration IDs with live released snapshots, in ascending order.
// Throws: none.
func (r *SnapshotRepositoryImpl) ListReleasedConfigIDs(ctx context.Context, environmentID, projectID int64) ([]int64, error) {
	ids, err := r.scope().Select("s.config_id").Distinct().Where(builder.Eq{
		"e.id":     environmentID,
		"p.id":     projectID,
		"s.status": model.SnapshotStatusReleased,
	}).Asc("s.config_id").FindCols[int64](ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return ids, nil
}

// LockByID locks a scoped resource so concurrent writes share the same order.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; snapshotID selects the snapshot.
// Returns: the locked live row, or nil for a missing or inaccessible resource; requires the caller’s transaction.
// Throws: none.
func (r *SnapshotRepositoryImpl) LockByID(ctx context.Context, environmentID, snapshotID int64) (*model.Snapshot, error) {
	snapshot, has, err := r.scope().
		Where(builder.Eq{
			"e.id": environmentID,
			"s.id": snapshotID,
		}).
		Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !has {
		return nil, nil
	}
	return snapshot, nil
}

var _ SnapshotRepository = (*SnapshotRepositoryImpl)(nil)

// scope selects only this model’s columns so joined rows cannot overwrite its fields.
func (r *SnapshotRepositoryImpl) scope() *lorm.SelectStmt[*model.Snapshot] {
	return r.Engine().Query[*model.Snapshot]().Select("s.*").From("snapshots AS s").
		InnerJoin("configs AS c ON c.id = s.config_id AND c.project_id = s.project_id").
		InnerJoin("projects AS p ON p.id = s.project_id").
		InnerJoin("environments AS e ON e.project_id = p.id AND e.id = c.environment_id")
}

// ClearCurrent performs a model-scoped persistence operation.
// Parameters: ctx carries the parent lock; configID selects snapshots; exceptID keeps the selected row; updatedBy records the actor.
// Returns: the number of cleared selections or a database error.
// Throws: none; errors are returned.
func (r *SnapshotRepositoryImpl) ClearCurrent(ctx context.Context, configID, exceptID, updatedBy int64) (int64, error) {
	rows, err := r.Engine().Update[*model.Snapshot]().Where(builder.Eq{
		"config_id": configID,
		"is_using":  true,
	}).Where(builder.NotEq{"id": exceptID}).Set("version", builder.Expr("version + 1")).SetMap(map[string]any{
		"is_using":   false,
		"updated_by": updatedBy,
		"updated_at": time.Now(),
	}).Exec(ctx)
	return rows, WrapDatabaseError(err)
}

// FindReleasedSnapshot locks the latest live release for the authenticated configuration.
//
// Parameters: ctx carries the runtime transaction; projectID and configID select the release scope.
// Returns: the latest released snapshot, nil when absent, or a database error.
// Throws: none; failures are returned as errors.
func (r *SnapshotRepositoryImpl) FindReleasedSnapshot(ctx context.Context, projectID, configID int64) (*model.Snapshot, error) {
	fields := new(model.Snapshot).LormCols()
	snapshot, found, err := r.Engine().Query[*model.Snapshot]().Where(builder.Eq{
		fields.ProjectID(): projectID,
		fields.ConfigID():  configID,
		fields.Status():    model.SnapshotStatusReleased,
	}).Desc(fields.ID()).Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !found {
		return nil, nil
	}
	return snapshot, nil
}

// LockForConfig 按ID升序锁定配置下全部存活快照。
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; configID selects the configuration.
// Returns: live snapshots locked in ascending ID order, or a database error.
// Throws: none.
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
