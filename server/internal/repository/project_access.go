package repository

import (
	"context"
	"fmt"
	"math"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

// ProjectMemberRepository persists project membership and fixed roles.
type ProjectMemberRepository interface {
	DeleteByField(ctx context.Context, field string, value any) (int64, error)
	Insert(ctx context.Context, item *model.ProjectMember) (int64, error)
	GetForUpdate(ctx context.Context, projectID, userID int64) (*model.ProjectMember, error)
	IsMember(ctx context.Context, projectID, userID int64) (bool, error)
	ListProjectIDs(ctx context.Context, userID int64) ([]int64, error)
	Get(ctx context.Context, projectID, userID int64) (*model.ProjectMember, error)
	List(ctx context.Context, projectID int64) ([]model.ProjectMember, error)
	Update(ctx context.Context, member *model.ProjectMember) (int64, error)
	Delete(ctx context.Context, id any) (int64, error)
	CountOwners(ctx context.Context, projectID int64) (int64, error)
}

// Get maintains project membership boundaries.
//
// Parameters: dependencies or request context and project-scoped input.
// Returns: the requested result or an authorization or persistence error.
// Throws: none; errors are returned.
func (r *ProjectMemberRepositoryImpl) Get(ctx context.Context, projectID, userID int64) (*model.ProjectMember, error) {
	f := new(model.ProjectMember).LormCols()
	item, found, err := r.Engine().Query[*model.ProjectMember]().Where(builder.Eq{
		f.ProjectID(): projectID,
		f.UserID():    userID,
	}).Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !found {
		return nil, nil
	}
	return item, nil
}

// List maintains project membership boundaries.
//
// Parameters: dependencies or request context and project-scoped input.
// Returns: the requested result or an authorization or persistence error.
// Throws: none; errors are returned.
func (r *ProjectMemberRepositoryImpl) List(ctx context.Context, projectID int64) ([]model.ProjectMember, error) {
	f := new(model.ProjectMember).LormCols()
	items, err := r.Engine().Query[*model.ProjectMember]().Where(builder.Eq{f.ProjectID(): projectID}).Asc(f.ID()).Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return modelValues(items), nil
}

// CountOwners maintains project membership boundaries.
//
// Parameters: dependencies or request context and project-scoped input.
// Returns: the requested result or an authorization or persistence error.
// Throws: none; errors are returned.
func (r *ProjectMemberRepositoryImpl) CountOwners(ctx context.Context, projectID int64) (int64, error) {
	f := new(model.ProjectMember).LormCols()
	count, err := r.Engine().Query[*model.ProjectMember]().Where(builder.Eq{
		f.ProjectID(): projectID,
		f.Role():      "OWNER",
	}).Count(ctx)
	if err != nil {
		return 0, WrapDatabaseError(err)
	}
	if count > math.MaxInt64 {
		return 0, fmt.Errorf("database count exceeds supported range")
	}
	return int64(count), nil
}

type ProjectMemberRepositoryImpl struct {
	*lorm.Repository[*model.ProjectMember]
}

// NewProjectMemberRepository creates the project membership repository.
// NewProjectMemberRepository maintains project membership boundaries.
//
// Parameters: dependencies or request context and project-scoped input.
// Returns: the requested result or an authorization or persistence error.
// Throws: none; errors are returned.
func NewProjectMemberRepository(storage *infra.Storage) *ProjectMemberRepositoryImpl {
	return &ProjectMemberRepositoryImpl{
		Repository: storage.CoreDB.Repository[*model.ProjectMember](),
	}
}

// IsMember maintains project membership boundaries.
//
// Parameters: dependencies or request context and project-scoped input.
// Returns: the requested result or an authorization or persistence error.
// Throws: none; errors are returned.
func (r *ProjectMemberRepositoryImpl) IsMember(ctx context.Context, projectID, userID int64) (bool, error) {
	fields := new(model.ProjectMember).LormCols()
	found, err := r.Engine().Query[*model.ProjectMember]().Where(builder.Eq{
		fields.ProjectID(): projectID,
		fields.UserID():    userID,
	}).Exist(ctx)
	if err != nil {
		return false, WrapDatabaseError(err)
	}
	return found, nil
}

// ListProjectIDs maintains project membership boundaries.
//
// Parameters: dependencies or request context and project-scoped input.
// Returns: the requested result or an authorization or persistence error.
// Throws: none; errors are returned.
func (r *ProjectMemberRepositoryImpl) ListProjectIDs(ctx context.Context, userID int64) ([]int64, error) {
	fields := new(model.ProjectMember).LormCols()
	ids, err := r.Engine().Query[*model.ProjectMember]().Select(fields.ProjectID()).Where(builder.Eq{
		fields.UserID(): userID,
	}).Asc(fields.ProjectID()).FindCols[int64](ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return ids, nil
}

var _ ProjectMemberRepository = (*ProjectMemberRepositoryImpl)(nil)

// GetForUpdate reads current membership after the project lock is acquired.
// Parameters: ctx carries a transaction; projectID and userID identify membership.
// Returns: the current locked membership.
// Throws: database errors; missing membership returns nil.
func (r *ProjectMemberRepositoryImpl) GetForUpdate(ctx context.Context, projectID, userID int64) (*model.ProjectMember, error) {
	f := new(model.ProjectMember).LormCols()
	item, found, err := r.Engine().Query[*model.ProjectMember]().Where(builder.Eq{
		f.ProjectID(): projectID,
		f.UserID():    userID,
	}).Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !found {
		return nil, nil
	}
	return item, nil
}
