package logic

import (
	"context"
	"errors"
	"fmt"
	"time"

	credential "github.com/yvvlee/kirby/server/internal/auth/api_key"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
)

var ErrUnauthenticated = errors.New("runtime API key authentication failed")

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
	configKey      string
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
	request := runtimeRead{
		secretHash:     secretHash,
		fullCredential: fullCredential,
		configKey:      configKey,
	}
	var result *RuntimeResult
	err = l.transactions.TX(ctx, func(txctx context.Context) error {
		key, err := l.authenticate(txctx, request)
		if err != nil {
			return err
		}
		result, err = l.readConfig(txctx, key.EnvironmentID, key.ProjectID, request.configKey)
		return err
	})
	if err != nil {
		return nil, err
	}
	if _, err := l.repository.MarkUsed(ctx, secretHash, time.Now().UTC()); err != nil {
		return nil, err
	}
	return result, nil
}

func (l *RuntimeLogic) authenticate(ctx context.Context, request runtimeRead) (*model.ProjectAPIKey, error) {
	key, err := l.repository.LockRuntimeCredential(ctx, request.secretHash)
	if err != nil {
		return nil, err
	}
	if key == nil || !l.credentials.Verify(request.fullCredential, key.SecretHash) || key.RevokedAt != nil {
		return nil, ErrUnauthenticated
	}
	project, err := l.projects.FindRuntimeProject(ctx, key.EnvironmentID, key.ProjectID)
	if err != nil {
		return nil, err
	}
	if project == nil {
		return nil, ErrUnauthenticated
	}
	return key, nil
}

func (l *RuntimeLogic) readConfig(ctx context.Context, environmentID, projectID int64, configKey string) (*RuntimeResult, error) {
	config, err := l.configs.FindRuntimeConfig(ctx, environmentID, projectID, configKey)
	if err != nil {
		return nil, err
	}
	if config == nil {
		return nil, repository.Missing("config")
	}
	if config.RuntimeVersion < 0 {
		return nil, fmt.Errorf("invalid runtime version")
	}
	version := uint64(config.RuntimeVersion)
	content, err := l.getPublishedConfigVersion(ctx, config.ID, config.Key, config.RuntimeVersion)
	if err == nil {
		return &RuntimeResult{
			Content: string(content),
			Version: version,
		}, nil
	}
	if !errors.Is(err, infra.ErrNotFound) {
		return nil, fmt.Errorf("read runtime content cache: %w", err)
	}
	value, err := l.releasedContent(ctx, config)
	if err != nil {
		return nil, err
	}
	if err := l.setPublishedConfigVersion(ctx, config.ID, config.Key, config.RuntimeVersion, []byte(value)); err != nil {
		return nil, fmt.Errorf("write runtime content cache: %w", err)
	}
	return &RuntimeResult{
		Content: value,
		Version: version,
	}, nil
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
