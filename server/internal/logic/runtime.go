package logic

import (
	"context"
	"fmt"

	credential "github.com/yvvlee/kirby/server/internal/auth/api_key"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/proto/errs"
)

var ErrUnauthenticated = errs.ErrorAPIKeyAuthFailed("API key authentication failed")

type RuntimeResult struct {
	Content string
	Version uint64
}

type RuntimeLogic struct {
	projects     repository.ProjectRepository
	configs      repository.ConfigRepository
	snapshots    repository.SnapshotRepository
	repository   repository.ProjectAPIKeyRepository
	credentials  *credential.Manager
	transactions infra.Transactor
	cache        infra.Cache
}

// NewRuntimeLogic creates RuntimeLogic with its configuration dependencies.
//
// Parameters: repository loads runtime API keys and published content; credentials verifies runtime API credentials; transactions commits state changes and audit events together; contentCache stores immutable published-content generations.
// Returns: *RuntimeLogic.
// Throws: none.
//
//revive:disable-next-line:argument-limit Wire constructors list their injected dependencies explicitly.
func NewRuntimeLogic(
	repository repository.ProjectAPIKeyRepository,
	credentials *credential.Manager,
	transactions infra.Transactor,
	contentCache infra.Cache,
	projects repository.ProjectRepository,
	configs repository.ConfigRepository,
	snapshots repository.SnapshotRepository,
) *RuntimeLogic {
	return &RuntimeLogic{
		projects:     projects,
		configs:      configs,
		snapshots:    snapshots,
		repository:   repository,
		credentials:  credentials,
		transactions: transactions,
		cache:        contentCache,
	}
}

type runtimeRead struct {
	secretHash     []byte
	fullCredential string
}

// Read authenticates the API key before reading the published configuration.
//
// Parameters: ctx carries cancellation and transaction state; fullCredential contains the presented API credential; configKey selects the configuration key.
// Returns: the published value and runtime generation, or a credential, cache, decoding, or repository error.
// Throws: none.
func (l *RuntimeLogic) Read(ctx context.Context, fullCredential, configKey string) (*RuntimeResult, error) {
	secretHash, err := l.credentials.LookupHash(fullCredential)
	if err != nil {
		return nil, ErrUnauthenticated
	}
	scope, err := l.loadRuntimeCredential(ctx, runtimeRead{
		secretHash:     secretHash,
		fullCredential: fullCredential,
	})
	if err != nil {
		return nil, err
	}
	return l.loadPublishedConfig(ctx, scope.EnvironmentID, scope.ProjectID, configKey)
}

func (l *RuntimeLogic) authenticate(ctx context.Context, request runtimeRead) (*model.ProjectAPIKey, error) {
	var authenticated *model.ProjectAPIKey
	err := l.transactions.TX(ctx, func(txctx context.Context) error {
		key, err := l.repository.LockByField(txctx, model.ProjectAPIKey_Cols().SecretHash(), request.secretHash)
		if err != nil {
			return repository.WrapDatabaseError(err)
		}
		if key == nil || !l.credentials.Verify(request.fullCredential, key.SecretHash) || key.RevokedAt != nil {
			return ErrUnauthenticated
		}
		project, err := l.projects.FindRuntimeProject(txctx, key.EnvironmentID, key.ProjectID)
		if err != nil {
			return err
		}
		if project == nil {
			return ErrUnauthenticated
		}
		authenticated = key
		return nil
	})
	return authenticated, err
}

func (l *RuntimeLogic) readConfig(ctx context.Context, environmentID, projectID int64, configKey string) (*RuntimeResult, error) {
	var result *RuntimeResult
	err := l.transactions.TX(ctx, func(txctx context.Context) error {
		config, err := l.configs.FindRuntimeConfig(txctx, environmentID, projectID, configKey)
		if err != nil {
			return err
		}
		if config == nil {
			return repository.Missing("config")
		}
		if config.RuntimeVersion < 0 {
			return fmt.Errorf("invalid runtime version")
		}
		value, err := l.releasedContent(txctx, config)
		if err != nil {
			return err
		}
		result = &RuntimeResult{
			Content: value,
			Version: uint64(config.RuntimeVersion),
		}
		return nil
	})
	return result, err
}

func (l *RuntimeLogic) releasedContent(ctx context.Context, config *model.Config) (string, error) {
	snapshot, err := l.snapshots.FindReleasedSnapshot(ctx, config.ProjectID, config.ID)
	if err != nil {
		return "", err
	}
	if snapshot == nil {
		return "", repository.Missing("snapshot")
	}
	decoded, err := entity.DecodeConfigSnapshot(snapshot.Content)
	if err != nil {
		return "", fmt.Errorf("decode released runtime snapshot: %w", err)
	}
	if decoded.Config.GetId() != config.ID || decoded.Config.GetProjectID() != config.ProjectID || decoded.Config.GetKey() != config.Key {
		return "", fmt.Errorf("released runtime snapshot scope does not match config")
	}
	return decoded.Config.GetValue(), nil
}
