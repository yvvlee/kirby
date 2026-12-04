package logic

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	authjwt "github.com/yvvlee/kirby/server/internal/auth/jwt"
	"github.com/yvvlee/kirby/server/internal/auth/password"
	authsession "github.com/yvvlee/kirby/server/internal/auth/session"
	"github.com/yvvlee/kirby/server/internal/conf"
	"github.com/yvvlee/kirby/server/internal/infra/cache"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/internal/testutil/cachetest"
)

type authTestUsers struct {
	repository.UserRepository
	user                   *model.User
	previousHash, nextHash string
}

func (r *authTestUsers) FindByIdentifier(context.Context, string) (*model.User, error) {
	user := *r.user
	return &user, nil
}

func (r *authTestUsers) UpdatePasswordHash(_ context.Context, _ int64, previous, next string) (rowsAffected int64, err error) {
	r.previousHash, r.nextHash = previous, next
	return
}

type authTestRefreshTokens struct {
	repository.RefreshTokenRepository
	created     *model.RefreshToken
	rotateErr   error
	revokeErr   error
	revokedHash []byte
	revokedAt   time.Time
}

func (*authTestUsers) TouchLogin(context.Context, int64, time.Time) (int64, error) { return 1, nil }
func (r *authTestRefreshTokens) Insert(_ context.Context, token *model.RefreshToken) (int64, error) {
	r.created = token
	return 1, nil
}
func (r *authTestRefreshTokens) LockByHash(_ context.Context, hash []byte) (*model.RefreshToken, error) {
	r.revokedHash = hash
	if r.rotateErr == repository.ErrRefreshTokenReplay {
		now := time.Now()
		nextID := int64(2)
		return &model.RefreshToken{
			UserID:       1,
			SessionID:    "session",
			RevokedAt:    &now,
			ReplacedByID: &nextID,
		}, nil
	}
	return r.created, r.rotateErr
}
func (r *authTestRefreshTokens) RevokeSession(_ context.Context, _ int64, _ string, now time.Time) (int64, error) {
	r.revokedAt = now
	return 1, r.revokeErr
}

func newAuthTestLogic(t *testing.T, users *authTestUsers, refresh *authTestRefreshTokens) *AuthLogic {
	t.Helper()
	hasher, err := password.New(password.Params{
		MemoryKiB:   16 * 1024,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	})
	require.NoError(t, err)
	cfg := &conf.Config{
		JWT: conf.JWTConfig{
			Issuer:     "auth-test",
			AccessTTL:  15 * 60 * 1000,
			RefreshTTL: 7 * 24 * 60 * 60 * 1000,
		},
	}
	tokens, err := authjwt.New(authjwt.Config{
		Issuer:    cfg.JWT.Issuer,
		ActiveKID: "primary",
		AccessTTL: time.Duration(cfg.JWT.AccessTTL) * time.Millisecond,
		Keys: map[string]string{
			"primary": "01234567890123456789012345678901",
		},
	})
	require.NoError(t, err)
	logic, err := NewAuthLogic(cfg, users, refresh, cachetest.New(t), directTransactions{}, hasher, tokens, nil, nil)
	require.NoError(t, err)
	return logic
}

func TestAuthLoginRehashesPasswordAndUsesRefreshClock(t *testing.T) {
	oldHasher, err := password.New(password.Params{
		MemoryKiB:   8 * 1024,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	})
	require.NoError(t, err)
	oldHash, err := oldHasher.Hash("correct password")
	require.NoError(t, err)
	users := &authTestUsers{
		user: &model.User{
			Meta: model.Meta{
				ID:      1,
				Version: 2,
			},
			Username:     "alice",
			PasswordHash: oldHash,
			Enabled:      true,
		},
	}
	refresh := &authTestRefreshTokens{}
	logic := newAuthTestLogic(t, users, refresh)
	before := time.Now()
	result, err := logic.Login(context.Background(), " alice ", "correct password", "192.0.2.1")
	require.NoError(t, err)
	require.Equal(t, oldHash, users.previousHash)
	require.NotEqual(t, oldHash, users.nextHash)
	matched, rehash, err := logic.passwords.Verify(users.nextHash, "correct password")
	require.NoError(t, err)
	require.True(t, matched)
	require.False(t, rehash)
	require.Equal(t, uint32(3), result.User.Version)
	require.True(t, !result.RefreshExpiresAt.Before(before.UTC().Add(7*24*time.Hour)))
	require.True(t, result.RefreshExpiresAt.Before(time.Now().UTC().Add(7*24*time.Hour).Add(time.Minute)))
	require.Equal(t, 15*time.Minute, result.AccessTTL)
	require.Equal(t, authsession.Hash(result.RefreshToken), refresh.created.TokenHash)
	require.Equal(t, result.RefreshExpiresAt, refresh.created.ExpiresAt)
}

func TestAuthRefreshReplayRevokesSessionAndClearsCredential(t *testing.T) {
	refresh := &authTestRefreshTokens{rotateErr: repository.ErrRefreshTokenReplay}
	logic := newAuthTestLogic(t, &authTestUsers{}, refresh)
	result, err := logic.Refresh(context.Background(), "replayed-refresh-token")
	require.ErrorIs(t, err, ErrAuthFailed)
	require.True(t, result.ClearRefresh)
	require.Equal(t, authsession.Hash("replayed-refresh-token"), refresh.revokedHash)
	require.False(t, refresh.revokedAt.IsZero())
}

type authFailingCache struct {
	cache.Store
	failure error
}

func (c authFailingCache) Increment(context.Context, string, time.Duration) (int64, error) {
	return 0, c.failure
}

func TestAuthLoginPreservesRateLimitStorageCause(t *testing.T) {
	failure := errors.New("rate limit storage unavailable")
	logic := newAuthTestLogic(t, &authTestUsers{}, &authTestRefreshTokens{})
	logic.cache = authFailingCache{failure: failure}
	_, err := logic.Login(context.Background(), "alice", "plain password", "192.0.2.1")
	require.ErrorIs(t, err, ErrAuthUnavailable)
	require.ErrorIs(t, err, failure)
	require.NotContains(t, err.Error(), "plain password")
}

func TestAuthRefreshReplayRevocationFailureIsUnavailable(t *testing.T) {
	failure := errors.New("session revocation failed")
	refresh := &authTestRefreshTokens{
		rotateErr: repository.ErrRefreshTokenReplay,
		revokeErr: failure,
	}
	logic := newAuthTestLogic(t, &authTestUsers{}, refresh)
	result, err := logic.Refresh(context.Background(), "replayed-credential")
	require.ErrorIs(t, err, ErrAuthUnavailable)
	require.ErrorIs(t, err, failure)
	require.ErrorIs(t, err, repository.ErrRefreshTokenReplay)
	require.NotErrorIs(t, err, ErrAuthFailed)
	require.True(t, result.ClearRefresh)
	require.NotContains(t, err.Error(), "replayed-credential")
}
