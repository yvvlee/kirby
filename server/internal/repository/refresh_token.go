package repository

import (
	"context"
	"errors"
	"time"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

var (
	ErrRefreshTokenNotFound = errors.New("refresh token not found")
	ErrRefreshTokenExpired  = errors.New("refresh token expired")
	ErrRefreshTokenReplay   = errors.New("refresh token replay detected")
)

type RefreshTokenRepository interface {
	Insert(ctx context.Context, token *model.RefreshToken) (int64, error)
	Update(ctx context.Context, token *model.RefreshToken) (int64, error)
	LockByField(ctx context.Context, field string, value any) (*model.RefreshToken, error)
	RevokeSession(ctx context.Context, userID int64, sessionID string, at time.Time) (int64, error)
	RevokeUser(ctx context.Context, userID int64, at time.Time) (int64, error)
}

type RefreshTokenRepositoryImpl struct {
	*lorm.Repository[*model.RefreshToken]
}

// NewRefreshTokenRepository binds RefreshTokenRepository to the shared database engine.
func NewRefreshTokenRepository(db *infra.DB) *RefreshTokenRepositoryImpl {
	return &RefreshTokenRepositoryImpl{
		Repository: db.Repository[*model.RefreshToken](),
	}
}

// RevokeSession revokes all active refresh tokens belonging to one session.
func (r *RefreshTokenRepositoryImpl) RevokeSession(ctx context.Context, userID int64, sessionID string, at time.Time) (int64, error) {
	fields := model.RefreshToken_Cols()
	return r.revoke(ctx, builder.Eq{
		fields.UserID():    userID,
		fields.SessionID(): sessionID,
	}, at)
}

// RevokeUser revokes all active refresh tokens belonging to an account.
func (r *RefreshTokenRepositoryImpl) RevokeUser(ctx context.Context, userID int64, at time.Time) (int64, error) {
	fields := model.RefreshToken_Cols()
	return r.revoke(ctx, builder.Eq{fields.UserID(): userID}, at)
}

func (r *RefreshTokenRepositoryImpl) revoke(ctx context.Context, scope builder.Sqlizer, at time.Time) (int64, error) {
	fields := model.RefreshToken_Cols()
	rows, err := r.UpdateStmt().Where(scope).Where(builder.IsNull(fields.RevokedAt())).SetMap(map[string]any{
		fields.RevokedAt(): at,
		fields.UpdatedAt(): at,
	}).Exec(ctx)
	if err != nil {
		return 0, WrapDatabaseError(err)
	}
	return rows, nil
}

var _ RefreshTokenRepository = (*RefreshTokenRepositoryImpl)(nil)
