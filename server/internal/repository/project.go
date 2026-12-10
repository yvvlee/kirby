package repository

import (
	"context"
	"strings"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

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
func NewProjectRepository(db *infra.DB) *ProjectRepositoryImpl {
	return &ProjectRepositoryImpl{
		Repository: db.Repository[*model.Project](),
	}
}

// FindByID loads a project only when it belongs to the requested scope.
func (r *ProjectRepositoryImpl) FindByID(ctx context.Context, environmentID, projectID int64) (*model.Project, error) {
	var query *lorm.SelectStmt[*model.Project]
	if environmentID > 0 {
		query = r.scope().Where(builder.Eq{
			"e.id": environmentID,
			"p.id": projectID,
		})
	} else {
		query = r.QueryStmt().ID(projectID)
	}
	project, err := query.Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return project, nil
}

// List returns projects visible in the selected scope.
func (r *ProjectRepositoryImpl) List(ctx context.Context, environmentID int64, keyword string, page PageRequest) (PageResult[model.Project], error) {
	query := r.QueryStmt().Select("p.*").From("projects AS p")
	if environmentID > 0 {
		query = r.scope().Where(builder.Eq{"e.id": environmentID})
	}
	if keyword != "" {
		pattern := "%" + escapeLikePattern(keyword) + "%"
		query = query.Where(builder.Or{
			builder.Like("p.name", pattern),
			builder.Like("p.description", pattern),
		})
	}
	page = NormalizePage(page)
	rows, total, err := query.Desc("p.id").Page(ctx, uint64(page.Page), uint64(page.Limit))
	return pageResult[model.Project](rows, total, page, err)
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func escapeLikePattern(value string) string {
	return likeEscaper.Replace(value)
}

// LockByID locks a scoped project so concurrent writes share the same order.
func (r *ProjectRepositoryImpl) LockByID(ctx context.Context, environmentID, projectID int64) (*model.Project, error) {
	query := r.QueryStmt().ID(projectID)
	if environmentID > 0 {
		query = r.scope().Where(builder.Eq{
			"e.id": environmentID,
			"p.id": projectID,
		})
	}
	project, err := query.Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return project, nil
}

// FindRuntimeProject requires a live project with an enabled environment before runtime access.
func (r *ProjectRepositoryImpl) FindRuntimeProject(ctx context.Context, environmentID, projectID int64) (*model.Project, error) {
	project, err := r.QueryStmt().
		Select("p.*").
		From("projects p").
		InnerJoin("environments e ON e.project_id = p.id AND e.enabled = TRUE").
		Where(builder.Eq{
			"p.id": projectID,
			"e.id": environmentID,
		}).Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return project, nil
}

// scope selects only this model's columns so joined rows cannot overwrite its fields.
func (r *ProjectRepositoryImpl) scope() *lorm.SelectStmt[*model.Project] {
	return r.QueryStmt().
		Select("p.*").
		From("projects AS p").
		InnerJoin("environments AS e ON e.project_id = p.id")
}

var _ ProjectRepository = (*ProjectRepositoryImpl)(nil)
