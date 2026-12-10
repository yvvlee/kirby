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

type ProjectMemberRepositoryImpl struct {
	*lorm.Repository[*model.ProjectMember]
}

// NewProjectMemberRepository creates the project membership repository.
func NewProjectMemberRepository(db *infra.DB) *ProjectMemberRepositoryImpl {
	return &ProjectMemberRepositoryImpl{
		Repository: db.Repository[*model.ProjectMember](),
	}
}

// Get loads a project member by project and user ID.
func (r *ProjectMemberRepositoryImpl) Get(ctx context.Context, projectID, userID int64) (*model.ProjectMember, error) {
	fields := model.ProjectMember_Cols()
	item, err := r.QueryStmt().Where(builder.Eq{
		fields.ProjectID(): projectID,
		fields.UserID():    userID,
	}).Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return item, nil
}

// GetForUpdate locks a project member row by project and user ID.
func (r *ProjectMemberRepositoryImpl) GetForUpdate(ctx context.Context, projectID, userID int64) (*model.ProjectMember, error) {
	fields := model.ProjectMember_Cols()
	item, err := r.QueryStmt().Where(builder.Eq{
		fields.ProjectID(): projectID,
		fields.UserID():    userID,
	}).Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return item, nil
}

// List returns all members of a project in ascending ID order.
func (r *ProjectMemberRepositoryImpl) List(ctx context.Context, projectID int64) ([]model.ProjectMember, error) {
	fields := model.ProjectMember_Cols()
	items, err := r.QueryStmt().Where(builder.Eq{fields.ProjectID(): projectID}).Asc(fields.ID()).Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return modelValues(items), nil
}

// CountOwners returns the number of owners in a project.
func (r *ProjectMemberRepositoryImpl) CountOwners(ctx context.Context, projectID int64) (int64, error) {
	fields := model.ProjectMember_Cols()
	count, err := r.QueryStmt().Where(builder.Eq{
		fields.ProjectID(): projectID,
		fields.Role():      "OWNER",
	}).Count(ctx)
	if err != nil {
		return 0, WrapDatabaseError(err)
	}
	if count > math.MaxInt64 {
		return 0, fmt.Errorf("database count exceeds supported range")
	}
	return int64(count), nil
}

// IsMember reports whether a user belongs to a project.
func (r *ProjectMemberRepositoryImpl) IsMember(ctx context.Context, projectID, userID int64) (bool, error) {
	fields := model.ProjectMember_Cols()
	found, err := r.QueryStmt().Where(builder.Eq{
		fields.ProjectID(): projectID,
		fields.UserID():    userID,
	}).Exist(ctx)
	if err != nil {
		return false, WrapDatabaseError(err)
	}
	return found, nil
}

// ListProjectIDs returns project IDs that the given user belongs to.
func (r *ProjectMemberRepositoryImpl) ListProjectIDs(ctx context.Context, userID int64) ([]int64, error) {
	fields := model.ProjectMember_Cols()
	ids, err := r.QueryStmt().Select(fields.ProjectID()).Where(builder.Eq{
		fields.UserID(): userID,
	}).Asc(fields.ProjectID()).FindCols[int64](ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return ids, nil
}

var _ ProjectMemberRepository = (*ProjectMemberRepositoryImpl)(nil)
