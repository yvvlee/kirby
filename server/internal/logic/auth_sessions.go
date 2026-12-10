package logic

import (
	"context"
	"time"

	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
)

func (l *AuthLogic) persistSession(ctx context.Context, token *model.RefreshToken, now time.Time) error {
	rows, err := l.users.TouchLogin(ctx, token.UserID, now)
	if err != nil {
		return err
	}
	if rows == 0 {
		return repository.ErrUserNotFound
	}
	return writeModel("refresh token", l.refresh.Insert, ctx, token)
}
func (l *AuthLogic) rotateSession(ctx context.Context, hash []byte, next *model.RefreshToken, now time.Time) (*model.RefreshToken, error) {
	current, err := l.refresh.LockByField(ctx, model.RefreshToken_Cols().TokenHash(), hash)
	if err != nil {
		return nil, repository.WrapDatabaseError(err)
	}
	if err := checkRotation(current, now); err != nil {
		return nil, err
	}
	next.UserID = current.UserID
	next.SessionID = current.SessionID
	if err := writeModel("refresh token", l.refresh.Insert, ctx, next); err != nil {
		return nil, err
	}
	current.LastUsedAt = &now
	current.RevokedAt = &now
	current.ReplacedByID = &next.ID
	if err := writeModel("refresh token", l.refresh.Update, ctx, current); err != nil {
		return nil, err
	}
	return next, nil
}
func checkRotation(current *model.RefreshToken, now time.Time) error {
	if current == nil {
		return repository.ErrRefreshTokenNotFound
	}
	if current.RevokedAt == nil && !now.Before(current.ExpiresAt) {
		return repository.ErrRefreshTokenExpired
	}
	if current.RevokedAt == nil {
		return nil
	}
	if current.ReplacedByID == nil {
		return repository.ErrRefreshTokenNotFound
	}
	return repository.ErrRefreshTokenReplay
}
func (l *AuthLogic) revokeSessionTokens(ctx context.Context, hash []byte, now time.Time) error {
	current, err := l.refresh.LockByField(ctx, model.RefreshToken_Cols().TokenHash(), hash)
	if err != nil {
		return repository.WrapDatabaseError(err)
	}
	if current == nil {
		return nil
	}
	_, err = l.refresh.RevokeSession(ctx, current.UserID, current.SessionID, now)
	return err
}
