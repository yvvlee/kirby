package logic

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	credential "github.com/yvvlee/kirby/server/internal/auth/api_key"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
)

type repositoryFake struct {
	repository.ProjectAPIKeyRepository
	item          *model.ProjectAPIKey
	createdDigest []byte
	findHash      []byte
}

func (r *repositoryFake) Insert(_ context.Context, item *model.ProjectAPIKey) (rowsAffected int64, err error) {
	item.ID = 41

	r.createdDigest = append([]byte(nil), item.SecretHash...)
	clone := *item
	clone.SecretHash = append([]byte(nil), item.SecretHash...)
	r.item = &clone
	return 1, nil
}

func (r *repositoryFake) List(context.Context, int64, int64) ([]model.ProjectAPIKey, error) {
	if r.item == nil {
		return nil, nil
	}
	return []model.ProjectAPIKey{*r.item}, nil
}

func (r *repositoryFake) FindByID(context.Context, int64, int64, int64) (*model.ProjectAPIKey, error) {
	if r.item == nil {
		return nil, errors.New("missing test key")
	}
	clone := *r.item
	r.findHash = append([]byte(nil), clone.SecretHash...)
	return &clone, nil
}

func (r *repositoryFake) LockByID(context.Context, int64, int64, int64) (*model.ProjectAPIKey, error) {
	clone := *r.item
	return &clone, nil
}

func (r *repositoryFake) Update(_ context.Context, item *model.ProjectAPIKey) (int64, error) {
	clone := *item
	r.item = &clone
	return 1, nil
}

type apiKeyAuthorizerFake struct {
	allowed map[string]bool
	seen    []string
}

func (a *apiKeyAuthorizerFake) Require(_ context.Context, _, _ int64, required ...string) error {
	a.seen = append(a.seen, required...)
	for _, key := range required {
		if !a.allowed[key] {
			return permission.ErrForbidden
		}
	}
	return nil
}

type auditFake struct {
	repository.AuditLogRepository
	actions []string
	items   []*model.AuditLog
}

func (a *auditFake) Insert(_ context.Context, item *model.AuditLog) (rowsAffected int64, err error) {
	a.actions = append(a.actions, item.Action)
	a.items = append(a.items, item)
	return
}

func newLogicForTest(t *testing.T, repository *repositoryFake, authorizer *apiKeyAuthorizerFake, audits *auditFake) *APIKeyLogic {
	t.Helper()
	manager, err := credential.New("01234567890123456789012345678901")
	require.NoError(t, err)
	logicLayer := NewAPIKeyLogic(creationProjectsFake{}, repository, manager, authorizer, audits, directTransactions{})
	return logicLayer
}

func TestCreateReturnsSecretOnceAndNeverReturnsDigest(t *testing.T) {
	repository := &repositoryFake{}
	authorizer := &apiKeyAuthorizerFake{
		allowed: map[string]bool{
			permission.ProjectAPIKeyManage: true,
			permission.ProjectAPIKeyRead:   true,
		},
	}
	audits := &auditFake{}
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
	repository := &repositoryFake{}
	authorizer := &apiKeyAuthorizerFake{allowed: map[string]bool{permission.ProjectAPIKeyManage: true}}
	audits := &auditFake{}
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
	repository := &repositoryFake{}
	authorizer := &apiKeyAuthorizerFake{allowed: map[string]bool{permission.ProjectAPIKeyRead: true}}
	logicLayer := newLogicForTest(t, repository, authorizer, &auditFake{})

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
