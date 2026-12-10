package logic

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	credential "github.com/yvvlee/kirby/server/internal/auth/api_key"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/infra/mock_infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/permission/mock_permission"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
)

type repositoryFixture struct {
	*mock_repository.MockProjectAPIKeyRepository

	item          *model.ProjectAPIKey
	createdDigest []byte
	findHash      []byte
}

type apiKeyAuthorizerFixture struct {
	*mock_permission.MockAuthorizer
	allowed map[string]bool
	seen    []string
}

type auditFixture struct {
	*mock_repository.MockAuditLogRepository

	actions []string
	items   []*model.AuditLog
}

func newLogicForTest(t *testing.T, repository *repositoryFixture, authorizer *apiKeyAuthorizerFixture, audits *auditFixture) *APIKeyLogic {
	t.Helper()
	manager, err := credential.New("01234567890123456789012345678901")
	require.NoError(t, err)

	container := wireTestContainer(t)

	container.injectProjectLock()
	repository.configure(t, container.APIKeyLogic.repository.(*mock_repository.MockProjectAPIKeyRepository))
	container.APIKeyLogic.credentials = manager
	authorizer.configure(t, container.APIKeyLogic.permissions.(*mock_permission.MockAuthorizer))
	audits.configure(t, container.APIKeyLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectDirectTransactions()
	container.APIKeyLogic.cache.(*mock_infra.MockCache).EXPECT().Delete(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	logicLayer := container.APIKeyLogic

	return logicLayer
}

func TestCreateReturnsSecretOnceAndNeverReturnsDigest(t *testing.T) {
	repository := &repositoryFixture{}
	authorizer := &apiKeyAuthorizerFixture{
		allowed: map[string]bool{
			permission.ProjectAPIKeyManage: true,
			permission.ProjectAPIKeyRead:   true,
		},
	}
	audits := &auditFixture{}
	logicLayer := newLogicForTest(t, repository, authorizer, audits)

	created, err := logicLayer.Create(context.Background(), &entity.CreateAPIKeyParam{
		Actor: permission.Actor{
			UserID:    9,
			RequestID: "request",
		},
		EnvironmentID: 5,
		ProjectID:     20,
		Name:          "production",
	})
	require.NoError(t, err)
	assert.NotEmpty(t, created.Secret)
	assert.NotContains(t, created.Key.String(), string(repository.createdDigest))
	assert.Len(t, repository.createdDigest, 32)
	assert.NotContains(t, string(repository.createdDigest), created.Secret)
	assert.Equal(t, []string{"project_api_key.create"}, audits.actions)
	require.NotNil(t, audits.items[0].EnvironmentID)
	assert.Equal(t, int64(5), *audits.items[0].EnvironmentID)

	listed, err := logicLayer.List(context.Background(), permission.Actor{UserID: 9}, 5, 20)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.NotContains(t, listed[0].String(), string(repository.createdDigest))
	assert.Equal(t, created.Key.SecretSuffix, listed[0].SecretSuffix)
}

func TestRotateInvalidatesOldSecretAndRevokeIsTerminal(t *testing.T) {
	repository := &repositoryFixture{}
	authorizer := &apiKeyAuthorizerFixture{allowed: map[string]bool{permission.ProjectAPIKeyManage: true}}
	audits := &auditFixture{}
	logicLayer := newLogicForTest(t, repository, authorizer, audits)
	created, err := logicLayer.Create(context.Background(), &entity.CreateAPIKeyParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 5,
		ProjectID:     20,
		Name:          "production",
	})
	require.NoError(t, err)

	rotated, err := logicLayer.Rotate(context.Background(), &entity.RotateAPIKeyParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 5,
		ProjectID:     20,
		KeyID:         created.Key.Id,
	})
	require.NoError(t, err)
	assert.NotEqual(t, created.Secret, rotated.Secret)
	assert.NotEqual(t, created.Secret, rotated.Secret)
	assert.NotContains(t, rotated.Key.String(), "secret_hash")

	require.NoError(t, logicLayer.Revoke(context.Background(), &entity.RevokeAPIKeyParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 5,
		ProjectID:     20,
		KeyID:         created.Key.Id,
	}))
	_, err = logicLayer.Rotate(context.Background(), &entity.RotateAPIKeyParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 5,
		ProjectID:     20,
		KeyID:         created.Key.Id,
	})
	assert.ErrorIs(t, err, entity.ErrConflict)
	assert.Equal(t, []string{"project_api_key.create", "project_api_key.rotate", "project_api_key.revoke"}, audits.actions)
}

func TestManagementPermissionsAreDistinct(t *testing.T) {
	repository := &repositoryFixture{}
	authorizer := &apiKeyAuthorizerFixture{allowed: map[string]bool{permission.ProjectAPIKeyRead: true}}
	logicLayer := newLogicForTest(t, repository, authorizer, &auditFixture{})

	_, err := logicLayer.List(context.Background(), permission.Actor{UserID: 9}, 5, 20)
	require.NoError(t, err)
	_, err = logicLayer.Create(context.Background(), &entity.CreateAPIKeyParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 5,
		ProjectID:     20,
		Name:          "denied",
	})
	assert.ErrorIs(t, err, permission.ErrForbidden)
}
func (state *auditFixture) configure(t *testing.T, m *mock_repository.MockAuditLogRepository) {
	t.Helper()

	state.MockAuditLogRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.AuditLog) (rowsAffected int64, err error) {
		state.actions = append(state.actions, item.Action)
		state.items = append(state.items, item)
		return
	}).AnyTimes()
}
func (state *apiKeyAuthorizerFixture) configure(t *testing.T, m *mock_permission.MockAuthorizer) {
	t.Helper()

	state.MockAuthorizer = m
	m.EXPECT().Require(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		_, _ int64,
		required ...string,
	) error {
		state.seen = append(state.seen, required...)
		for _, key := range required {
			if !state.allowed[key] {
				return permission.ErrForbidden
			}
		}
		return nil
	}).AnyTimes()
}
func (state *repositoryFixture) configure(t *testing.T, m *mock_repository.MockProjectAPIKeyRepository) {
	t.Helper()

	state.MockProjectAPIKeyRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.ProjectAPIKey) (rowsAffected int64, err error) {
		item.ID = 41

		state.createdDigest = append([]byte(nil), item.SecretHash...)
		clone := *item
		clone.SecretHash = append([]byte(nil), item.SecretHash...)
		state.item = &clone
		return 1, nil
	}).AnyTimes()
	m.EXPECT().List(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) ([]model.ProjectAPIKey, error) {
		if state.item == nil {
			return nil, nil
		}
		return []model.ProjectAPIKey{*state.item}, nil
	}).AnyTimes()
	m.EXPECT().FindByID(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		context.Context,
		int64,
		int64,
		int64,
	) (*model.ProjectAPIKey, error) {
		if state.item == nil {
			return nil, errors.New("missing test key")
		}
		clone := *state.item
		state.findHash = append([]byte(nil), clone.SecretHash...)
		return &clone, nil
	}).AnyTimes()
	m.EXPECT().LockByID(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		context.Context,
		int64,
		int64,
		int64,
	) (*model.ProjectAPIKey, error) {
		clone := *state.item
		return &clone, nil
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.ProjectAPIKey) (int64, error) {
		clone := *item
		state.item = &clone
		return 1, nil
	}).AnyTimes()
}
