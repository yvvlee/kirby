package logic

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	authjwt "github.com/yvvlee/kirby/server/internal/auth/jwt"
	"github.com/yvvlee/kirby/server/internal/auth/password"
	authsession "github.com/yvvlee/kirby/server/internal/auth/session"
	"github.com/yvvlee/kirby/server/internal/conf"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/infra/mock_infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
	"github.com/yvvlee/kirby/server/internal/testutil/cachetest"
)

type authTestUsersFixture struct {
	*mock_repository.MockUserRepository

	user                   *model.User
	previousHash, nextHash string
}

type authTestRefreshTokensFixture struct {
	*mock_repository.MockRefreshTokenRepository

	created     *model.RefreshToken
	rotateErr   error
	revokeErr   error
	revokedHash []byte
	revokedAt   time.Time
}

func newAuthTestLogic(t *testing.T, users *authTestUsersFixture, refresh *authTestRefreshTokensFixture) *AuthLogic {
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

	container := wireTestContainer(t)
	container.AuthLogic.refreshTTL = time.Duration(cfg.JWT.RefreshTTL) * time.Millisecond

	users.configure(t, container.AuthLogic.users.(*mock_repository.MockUserRepository))
	refresh.configure(t, container.AuthLogic.refresh.(*mock_repository.MockRefreshTokenRepository))
	container.injectCache(cachetest.New(t))
	container.injectDirectTransactions()
	container.AuthLogic.passwords = hasher
	container.AuthLogic.tokens = tokens
	logic := container.AuthLogic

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
	users := &authTestUsersFixture{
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
	refresh := &authTestRefreshTokensFixture{}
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
	refresh := &authTestRefreshTokensFixture{rotateErr: repository.ErrRefreshTokenReplay}
	logic := newAuthTestLogic(t, &authTestUsersFixture{}, refresh)
	result, err := logic.Refresh(context.Background(), "replayed-refresh-token")
	require.ErrorIs(t, err, ErrAuthFailed)
	require.True(t, result.ClearRefresh)
	require.Equal(t, authsession.Hash("replayed-refresh-token"), refresh.revokedHash)
	require.False(t, refresh.revokedAt.IsZero())
}

type authFailingCacheFixture struct {
	*mock_infra.MockCache
	Store   infra.Cache
	failure error
}

func TestAuthLoginPreservesRateLimitStorageCause(t *testing.T) {
	failure := errors.New("rate limit storage unavailable")
	logic := wireTestContainer(t).AuthLogic
	(&authFailingCacheFixture{failure: failure}).configure(t, logic.cache.(*mock_infra.MockCache))
	_, err := logic.Login(context.Background(), "alice", "plain password", "192.0.2.1")
	require.ErrorIs(t, err, ErrAuthUnavailable)
	require.ErrorIs(t, err, failure)
	require.NotContains(t, err.Error(), "plain password")
}

func TestAuthRefreshReplayRevocationFailureIsUnavailable(t *testing.T) {
	failure := errors.New("session revocation failed")
	refresh := &authTestRefreshTokensFixture{
		rotateErr: repository.ErrRefreshTokenReplay,
		revokeErr: failure,
	}
	logic := newAuthTestLogic(t, &authTestUsersFixture{}, refresh)
	result, err := logic.Refresh(context.Background(), "replayed-credential")
	require.ErrorIs(t, err, ErrAuthUnavailable)
	require.ErrorIs(t, err, failure)
	require.ErrorIs(t, err, repository.ErrRefreshTokenReplay)
	require.NotErrorIs(t, err, ErrAuthFailed)
	require.True(t, result.ClearRefresh)
	require.NotContains(t, err.Error(), "replayed-credential")
}
func (state *authTestRefreshTokensFixture) configure(t *testing.T, m *mock_repository.MockRefreshTokenRepository) {
	t.Helper()

	state.MockRefreshTokenRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, token *model.RefreshToken) (int64, error) {
		state.created = token
		return 1, nil
	}).AnyTimes()
	m.EXPECT().LockByHash(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, hash []byte) (*model.RefreshToken, error) {
		state.revokedHash = hash
		if state.rotateErr == repository.ErrRefreshTokenReplay {
			now := time.Now()
			nextID := int64(2)
			return &model.RefreshToken{
				UserID:       1,
				SessionID:    "session",
				RevokedAt:    &now,
				ReplacedByID: &nextID,
			}, nil
		}
		return state.created, state.rotateErr
	}).AnyTimes()
	m.EXPECT().RevokeSession(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		_ int64,
		_ string,
		now time.Time,
	) (int64, error) {
		state.revokedAt = now
		return 1, state.revokeErr
	}).AnyTimes()
}
func (state *authFailingCacheFixture) configure(t *testing.T, m *mock_infra.MockCache) {
	t.Helper()

	state.MockCache = m
	m.EXPECT().Increment(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, time.Duration) (int64, error) {
		return 0, state.failure
	}).AnyTimes()
}
func (state *authTestUsersFixture) configure(t *testing.T, m *mock_repository.MockUserRepository) {
	t.Helper()

	state.MockUserRepository = m
	m.EXPECT().FindByIdentifier(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string) (*model.User, error) {
		user := *state.user
		return &user, nil
	}).AnyTimes()
	m.EXPECT().UpdatePasswordHash(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		_ int64,
		previous, next string,
	) (rowsAffected int64, err error) {
		state.previousHash, state.nextHash = previous, next
		return
	}).AnyTimes()
	m.EXPECT().TouchLogin(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, time.Time) (int64, error) {
		return 1, nil
	}).AnyTimes()
}
