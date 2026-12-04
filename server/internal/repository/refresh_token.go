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
	LockByHash(ctx context.Context, hash []byte) (*model.RefreshToken, error)
	RevokeSession(ctx context.Context, userID int64, sessionID string, at time.Time) (int64, error)
	RevokeUser(ctx context.Context, userID int64, at time.Time) (int64, error)
}

type RefreshTokenRepositoryImpl struct {
	*lorm.Repository[*model.RefreshToken]
}

// NewRefreshTokenRepository binds the RefreshTokenRepository to the application database.
//
// Parameters: storage supplies the shared CoreDB engine and its transaction context.
// Returns: the configured RefreshTokenRepository.
// Throws: none.
func NewRefreshTokenRepository(storage *infra.Storage) *RefreshTokenRepositoryImpl {
	return &RefreshTokenRepositoryImpl{
		Repository: storage.CoreDB.Repository[*model.RefreshToken](),
	}
}

// LockByHash locks a refresh token before a session mutation.
// Parameters: ctx carries the transaction; hash identifies the token.
// Returns: the token, nil when absent, or a database error.
// Throws: none.
func (r *RefreshTokenRepositoryImpl) LockByHash(ctx context.Context, hash []byte) (*model.RefreshToken, error) {
	item, _, err := r.Engine().Query[*model.RefreshToken]().Where(builder.Eq{"token_hash": hash}).Suffix("FOR UPDATE").Get(ctx)
	return item, WrapDatabaseError(err)
}

// RevokeSession updates all active tokens belonging to one session.
// Parameters: ctx carries the transaction; userID and sessionID select tokens; at records revocation time.
// Returns: affected rows or a database error.
// Throws: none.
func (r *RefreshTokenRepositoryImpl) RevokeSession(ctx context.Context, userID int64, sessionID string, at time.Time) (int64, error) {
	return r.revoke(ctx, builder.Eq{
		"user_id":    userID,
		"session_id": sessionID,
	}, at)
}

// RevokeUser updates all active tokens belonging to an account.
// Parameters: ctx carries the transaction; userID selects tokens; at records revocation time.
// Returns: affected rows or a database error.
// Throws: none.
func (r *RefreshTokenRepositoryImpl) RevokeUser(ctx context.Context, userID int64, at time.Time) (int64, error) {
	return r.revoke(ctx, builder.Eq{"user_id": userID}, at)
}
func (r *RefreshTokenRepositoryImpl) revoke(ctx context.Context, scope builder.Sqlizer, at time.Time) (int64, error) {
	rows, err := r.Engine().Update[*model.RefreshToken]().Where(scope).Where(builder.IsNull("revoked_at")).SetMap(map[string]any{
		"revoked_at": at,
		"updated_at": at,
	}).Exec(ctx)
	return rows, WrapDatabaseError(err)
}

var _ RefreshTokenRepository = (*RefreshTokenRepositoryImpl)(nil)
