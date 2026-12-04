package repository

import (
	"context"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

type ProjectUpdate struct {
	Name        string
	Description string
	UpdatedBy   int64
	Version     int64
}

type ProjectRepository interface {
	FindRuntimeProject(ctx context.Context, environmentID, projectID int64) (*model.Project, error)

	Insert(ctx context.Context, item *model.Project) (int64, error)
	Delete(ctx context.Context, id any) (int64, error)
	FindByID(ctx context.Context, environmentID, projectID int64) (*model.Project, error)
	List(ctx context.Context, environmentID int64, keyword string, page PageRequest) (PageResult[model.Project], error)
	Update(ctx context.Context, item *model.Project) (int64, error)
	LockByID(ctx context.Context, environmentID, projectID int64) (*model.Project, error)
}

type ProjectRepositoryImpl struct {
	*lorm.Repository[*model.Project]
}

// NewProjectRepository creates ProjectRepositoryImpl with its shared database engine.
//
// Parameters: storage supplies the shared database engine.
// Returns: *ProjectRepositoryImpl.
// Throws: none.
func NewProjectRepository(storage *infra.Storage) *ProjectRepositoryImpl {
	return &ProjectRepositoryImpl{
		Repository: storage.CoreDB.Repository[*model.Project](),
	}
}

// FindByID loads a resource only when it belongs to the requested scope.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; projectID selects the project.
// Returns: the live row, or nil when the ID is missing, deleted, or outside the environment.
// Throws: none.
func (r *ProjectRepositoryImpl) FindByID(ctx context.Context, environmentID, projectID int64) (*model.Project, error) {
	var query *lorm.SelectStmt[*model.Project]
	if environmentID > 0 {
		query = r.scope().Where(builder.Eq{
			"e.id": environmentID,
			"p.id": projectID,
		})
	} else {
		query = r.Engine().Query[*model.Project]().ID(projectID)
	}
	project, found, err := query.Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !found {
		return nil, nil
	}
	return project, nil
}

// List returns the resources visible in the selected scope.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; keyword matches project names or descriptions; page contains pagination bounds.
// Returns: the scoped page, total row count, normalized page number and limit, or a database error.
// Throws: none.
func (r *ProjectRepositoryImpl) List(ctx context.Context, environmentID int64, keyword string, page PageRequest) (PageResult[model.Project], error) {
	pattern := "%" + keyword + "%"
	condition := builder.Or{
		builder.Like("p.name", pattern),
		builder.Like("p.description", pattern),
	}
	query := r.Engine().Query[*model.Project]().Select("p.*").From("projects AS p")
	if environmentID > 0 {
		query = r.scope().Where(builder.Eq{"e.id": environmentID})
	}
	page = NormalizePage(page)
	// #nosec G115 -- NormalizePage guarantees positive page and limit values.
	rows, total, err := query.Where(condition).Desc("p.id").Page(ctx, uint64(page.Page), uint64(page.Limit))
	return pageResult[model.Project](rows, total, page, err)
}

// LockByID locks a scoped resource so concurrent writes share the same order.
//
// Parameters: ctx carries cancellation and transaction state; environmentID selects the authorized environment; projectID selects the project.
// Returns: the locked live row, or nil for a missing or inaccessible resource; requires the caller’s transaction.
// Throws: none.
func (r *ProjectRepositoryImpl) LockByID(ctx context.Context, environmentID, projectID int64) (*model.Project, error) {
	query := r.Engine().Query[*model.Project]().ID(projectID)
	if environmentID > 0 {
		query = r.scope().Where(builder.Eq{
			"e.id": environmentID,
			"p.id": projectID,
		})
	}
	project, has, err := query.Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !has {
		return nil, nil
	}
	return project, nil
}

var _ ProjectRepository = (*ProjectRepositoryImpl)(nil)

// scope selects only this model’s columns so joined rows cannot overwrite its fields.
func (r *ProjectRepositoryImpl) scope() *lorm.SelectStmt[*model.Project] {
	return r.Engine().Query[*model.Project]().Select("p.*").From("projects AS p").
		InnerJoin("environments AS e ON e.project_id = p.id")
}

// FindRuntimeProject requires a live project with an enabled environment before runtime access.
//
// Parameters: ctx carries the runtime transaction; environmentID and projectID select the credential’s environment and project.
// Returns: the locked project, nil when absent, or a database error.
// Throws: none; failures are returned as errors.
func (r *ProjectRepositoryImpl) FindRuntimeProject(ctx context.Context, environmentID, projectID int64) (*model.Project, error) {
	project, found, err := r.Engine().Query[*model.Project]().From("projects p").Select("p.*").
		InnerJoin("environments e ON e.project_id = p.id AND e.enabled = TRUE").
		Where(builder.Eq{
			"p.id": projectID,
			"e.id": environmentID,
		}).Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !found {
		return nil, nil
	}
	return project, nil
}
