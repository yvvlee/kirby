package repository

import (
	"context"
	"time"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

type ProjectInvitationRepository interface {
	DeleteByField(ctx context.Context, field string, value any) (int64, error)
	Insert(ctx context.Context, item *model.ProjectInvitation) (int64, error)
	GetActive(ctx context.Context, tokenHash []byte, now time.Time) (*model.ProjectInvitation, error)
	Accept(ctx context.Context, id, userID int64, at time.Time) error
	Update(ctx context.Context, item *model.ProjectInvitation) (int64, error)
}

type ProjectInvitationRepositoryImpl struct {
	*lorm.Repository[*model.ProjectInvitation]
}

// NewProjectInvitationRepository binds ProjectInvitationRepository to the shared database engine.
func NewProjectInvitationRepository(db *infra.DB) *ProjectInvitationRepositoryImpl {
	return &ProjectInvitationRepositoryImpl{
		Repository: db.Repository[*model.ProjectInvitation](),
	}
}

// GetActive loads an unconsumed, unexpired, unrevoked invitation by token hash.
func (r *ProjectInvitationRepositoryImpl) GetActive(ctx context.Context, tokenHash []byte, now time.Time) (*model.ProjectInvitation, error) {
	fields := model.ProjectInvitation_Cols()
	item, err := r.QueryStmt().Where(builder.And{
		builder.Eq{fields.TokenHash(): tokenHash},
		builder.Gt(fields.ExpiresAt(), now),
		builder.IsNull(fields.AcceptedAt()),
		builder.IsNull(fields.RevokedAt()),
	}).Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return item, nil
}

// Accept consumes an active invitation with a conditional update to prevent reuse.
func (r *ProjectInvitationRepositoryImpl) Accept(ctx context.Context, id, userID int64, at time.Time) error {
	fields := model.ProjectInvitation_Cols()
	rows, err := r.UpdateStmt().Where(builder.And{
		builder.Eq{fields.ID(): id},
		builder.IsNull(fields.AcceptedAt()),
		builder.IsNull(fields.RevokedAt()),
		builder.Gt(fields.ExpiresAt(), at),
	}).SetMap(map[string]any{
		fields.AcceptedBy(): userID,
		fields.AcceptedAt(): at,
	}).Exec(ctx)
	if err != nil {
		return WrapDatabaseError(err)
	}
	if rows == 0 {
		return Missing("active project invitation")
	}
	return nil
}

var _ ProjectInvitationRepository = (*ProjectInvitationRepositoryImpl)(nil)
