package logic

import (
	"bytes"
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	credential "github.com/yvvlee/kirby/server/internal/auth/api_key"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
	"github.com/yvvlee/kirby/server/internal/testutil/cachetest"
	"github.com/yvvlee/kirby/server/proto/common"
)

type runtimeState struct {
	mu             sync.Mutex
	key            model.ProjectAPIKey
	project        model.Project
	projectMissing bool
	config         model.Config
	snapshot       model.Snapshot
	configReads    int
	snapshotReads  int
}

func (s *runtimeState) tx(_ context.Context, operation func(context.Context) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return operation(context.Background())
}

type stateRepositoryFixture struct {
	*mock_repository.MockProjectAPIKeyRepository

	state *runtimeState
}

func snapshotContent(t *testing.T, value string) string {
	t.Helper()
	fieldType := &common.Field_Type{Kind: &common.Field_Type_BaseType{BaseType: common.Field_STRING}}
	content, err := entity.EncodeConfigSnapshot(&entity.ConfigSnapshot{
		Config: &common.Config{
			Id:        10,
			ProjectID: 20,
			Key:       "feature",
			Type:      fieldType,
			Value:     value,
		},
		Tree: &common.TreeNode{
			Value: &common.Field{
				Key:  "feature",
				Name: "Feature",
				Type: fieldType,
			},
		},
	})
	require.NoError(t, err)
	return content
}

func newRuntimeFixture(t *testing.T) (*credential.Manager, *runtimeState, string, infra.Cache) {
	t.Helper()
	manager, err := credential.New("01234567890123456789012345678901")
	require.NoError(t, err)
	generated, err := manager.Generate()
	require.NoError(t, err)
	state := &runtimeState{
		key: model.ProjectAPIKey{
			RecordMeta: model.RecordMeta{ID: 30},
			ProjectID:  20,
			SecretHash: generated.Hash,
		},
		project: model.Project{
			Meta: model.Meta{ID: 20},
			Key:  "website",
		},
		config: model.Config{
			Meta:           model.Meta{ID: 10},
			ProjectID:      20,
			Key:            "feature",
			RuntimeVersion: 1,
		},
		snapshot: model.Snapshot{
			Meta:      model.Meta{ID: 40},
			ProjectID: 20,
			ConfigID:  10,
			ConfigKey: "feature",
			Status:    common.Snapshot_RELEASED,
			Content:   snapshotContent(t, `"one"`),
		},
	}
	contentCache := cachetest.New(t)
	return manager, state, generated.Full, contentCache
}

func newRuntimeLogic(t *testing.T, manager *credential.Manager, state *runtimeState, contentCache infra.Cache) *RuntimeLogic {
	t.Helper()
	store := state.tx

	container := wireTestContainer(t)

	(&stateRepositoryFixture{state: state}).configure(t, container.RuntimeLogic.repository.(*mock_repository.MockProjectAPIKeyRepository))
	container.RuntimeLogic.credentials = manager
	container.injectTransactions(store)
	container.injectCache(contentCache)

	(&runtimeProjectsFixture{state: state}).configure(t, container.RuntimeLogic.projects.(*mock_repository.MockProjectRepository))
	(&runtimeConfigsFixture{state: state}).configure(t, container.RuntimeLogic.configs.(*mock_repository.MockConfigRepository))
	(&runtimeSnapshotsFixture{state: state}).configure(t, container.RuntimeLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	return container.RuntimeLogic
}

func TestRuntimeCachesCredentialAndConfigAcrossInstances(t *testing.T) {
	manager, state, full, contentCache := newRuntimeFixture(t)
	firstInstance := newRuntimeLogic(t, manager, state, contentCache)
	secondInstance := newRuntimeLogic(t, manager, state, contentCache)

	first, err := firstInstance.Read(context.Background(), full, "feature")
	require.NoError(t, err)
	assert.Equal(t, `"one"`, first.Content)
	assert.Equal(t, uint64(1), first.Version)

	cached, err := secondInstance.Read(context.Background(), full, "feature")
	require.NoError(t, err)
	assert.Equal(t, `"one"`, cached.Content)
	assert.Equal(t, uint64(1), cached.Version)

	state.mu.Lock()
	assert.Equal(t, 1, state.configReads, "second request hits shared config cache without reading database")
	assert.Equal(t, 1, state.snapshotReads, "second request hits shared config cache without reading snapshot")
	state.config.RuntimeVersion = 2
	state.snapshot.Content = snapshotContent(t, `"two"`)
	state.mu.Unlock()

	require.NoError(t, firstInstance.deletePublishedConfig(context.Background(), state.config.EnvironmentID, state.config.ProjectID, "feature"))
	second, err := secondInstance.Read(context.Background(), full, "feature")
	require.NoError(t, err)
	assert.Equal(t, `"two"`, second.Content)
	assert.Equal(t, uint64(2), second.Version)

	state.mu.Lock()
	assert.Equal(t, 2, state.configReads, "cache invalidation reloads config from database")
	assert.Equal(t, 2, state.snapshotReads, "cache invalidation reloads snapshot from database")
	state.mu.Unlock()
}

func TestRuntimeRejectsRotatedAndRevokedKeys(t *testing.T) {
	manager, state, oldFull, contentCache := newRuntimeFixture(t)
	logicLayer := newRuntimeLogic(t, manager, state, contentCache)

	replacement, err := manager.Generate()
	require.NoError(t, err)
	state.mu.Lock()
	state.key.SecretHash = replacement.Hash
	state.mu.Unlock()
	_, err = logicLayer.Read(context.Background(), oldFull, "feature")
	assert.ErrorIs(t, err, ErrUnauthenticated)
	_, err = logicLayer.Read(context.Background(), replacement.Full, "feature")
	require.NoError(t, err)

	revokedAt := time.Now().UTC()
	state.mu.Lock()
	state.key.RevokedAt = &revokedAt
	state.mu.Unlock()
	require.NoError(t, contentCache.Delete(context.Background(), runtimeAPIKeyCacheKey(replacement.Hash)))
	_, err = logicLayer.Read(context.Background(), replacement.Full, "feature")
	assert.ErrorIs(t, err, ErrUnauthenticated)
}

func TestRuntimeReloadsContentAfterCacheDeletion(t *testing.T) {
	manager, state, full, contentCache := newRuntimeFixture(t)
	logicLayer := newRuntimeLogic(t, manager, state, contentCache)
	_, err := logicLayer.Read(context.Background(), full, "feature")
	require.NoError(t, err)
	container := wireTestContainer(t)
	container.injectCache(contentCache)
	require.NoError(t, (container.RuntimeLogic).deletePublishedConfig(context.Background(), state.config.EnvironmentID, state.config.ProjectID, "feature"))

	_, err = logicLayer.Read(context.Background(), full, "feature")
	require.NoError(t, err)
	state.mu.Lock()
	assert.Equal(t, 2, state.snapshotReads)
	state.mu.Unlock()
}

func TestRuntimeRejectsSnapshotWhoseEmbeddedConfigHasDifferentScope(t *testing.T) {
	manager, state, full, contentCache := newRuntimeFixture(t)
	state.snapshot.Content = snapshotContent(t, `"value"`)
	decoded, err := entity.DecodeConfigSnapshot(state.snapshot.Content)
	require.NoError(t, err)
	decoded.Config.Id = 999
	state.snapshot.Content, err = entity.EncodeConfigSnapshot(decoded)
	require.NoError(t, err)

	_, err = newRuntimeLogic(t, manager, state, contentCache).Read(context.Background(), full, "feature")
	assert.ErrorContains(t, err, "scope does not match")
}

func TestRuntimeCacheIsolatesSameProjectAndKeyAcrossEnvironments(t *testing.T) {
	manager, first, full, shared := newRuntimeFixture(t)
	_, second, secondFull, _ := newRuntimeFixture(t)
	second.key.EnvironmentID = 2
	second.config.EnvironmentID = 2
	second.config.ID = first.config.ID + 1
	firstLogic := newRuntimeLogic(t, manager, first, shared)
	secondLogic := newRuntimeLogic(t, manager, second, shared)
	_, err := firstLogic.Read(context.Background(), full, first.config.Key)
	require.NoError(t, err)
	second.snapshot.Content = "invalid snapshot"
	_, err = secondLogic.Read(context.Background(), secondFull, second.config.Key)
	require.Error(t, err)
	require.Equal(t, 1, second.snapshotReads)
}

func TestRuntimeCredentialDeterminesProjectAndEnvironment(t *testing.T) {
	manager, first, firstSecret, shared := newRuntimeFixture(t)
	_, second, secondSecret, _ := newRuntimeFixture(t)
	second.key.ProjectID = 21
	second.key.EnvironmentID = 2
	second.project.ID = 21
	second.project.Key = "other-project"
	second.config.ProjectID = 21
	second.config.EnvironmentID = 2
	second.config.ID = 11
	decoded, err := entity.DecodeConfigSnapshot(second.snapshot.Content)
	require.NoError(t, err)
	decoded.Config.Id = second.config.ID
	decoded.Config.ProjectID = second.config.ProjectID
	decoded.Config.Value = `"other-environment"`
	second.snapshot.Content, err = entity.EncodeConfigSnapshot(decoded)
	require.NoError(t, err)
	firstLogic := newRuntimeLogic(t, manager, first, shared)
	secondLogic := newRuntimeLogic(t, manager, second, shared)
	firstResult, err := firstLogic.Read(context.Background(), firstSecret, "feature")
	require.NoError(t, err)
	secondResult, err := secondLogic.Read(context.Background(), secondSecret, "feature")
	require.NoError(t, err)
	assert.Equal(t, `"one"`, firstResult.Content)
	assert.Equal(t, `"other-environment"`, secondResult.Content)
	require.NoError(t, shared.Delete(context.Background(), runtimeAPIKeyCacheKey(first.key.SecretHash)))
	_, err = secondLogic.Read(context.Background(), firstSecret, "feature")
	require.ErrorIs(t, err, ErrUnauthenticated)
}

func TestRuntimeRejectsUnavailableCredentialScopeAfterCacheInvalidation(t *testing.T) {
	manager, state, secret, shared := newRuntimeFixture(t)
	runtime := newRuntimeLogic(t, manager, state, shared)
	_, err := runtime.Read(context.Background(), secret, "feature")
	require.NoError(t, err)
	state.projectMissing = true
	require.NoError(t, shared.Delete(context.Background(), runtimeAPIKeyCacheKey(state.key.SecretHash)))
	_, err = runtime.Read(context.Background(), secret, "feature")
	require.ErrorIs(t, err, ErrUnauthenticated)
	assert.Equal(t, 1, state.configReads)
}

type runtimeProjectsFixture struct {
	*mock_repository.MockProjectRepository

	state *runtimeState
}

type runtimeConfigsFixture struct {
	*mock_repository.MockConfigRepository

	state *runtimeState
}

type runtimeSnapshotsFixture struct {
	*mock_repository.MockSnapshotRepository

	state *runtimeState
}

func (state *stateRepositoryFixture) configure(t *testing.T, m *mock_repository.MockProjectAPIKeyRepository) {
	t.Helper()

	state.MockProjectAPIKeyRepository = m
	m.EXPECT().LockByField(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _ string, value any) (*model.ProjectAPIKey, error) {
		secretHash, _ := value.([]byte)
		if !bytes.Equal(secretHash, state.state.key.SecretHash) {
			return nil, nil
		}
		clone := state.state.key
		clone.SecretHash = append([]byte(nil), state.state.key.SecretHash...)
		return &clone, nil
	}).AnyTimes()
}
func (state *runtimeConfigsFixture) configure(t *testing.T, m *mock_repository.MockConfigRepository) {
	t.Helper()

	state.MockConfigRepository = m
	m.EXPECT().FindRuntimeConfig(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		environmentID, projectID int64,
		key string,
	) (*model.Config, error) {
		state.state.configReads++
		if environmentID != state.state.config.EnvironmentID || projectID != state.state.config.ProjectID || key != state.state.config.Key {
			return nil, nil
		}
		clone := state.state.config
		return &clone, nil
	}).AnyTimes()
}
func (state *runtimeSnapshotsFixture) configure(t *testing.T, m *mock_repository.MockSnapshotRepository) {
	t.Helper()

	state.MockSnapshotRepository = m
	m.EXPECT().FindReleasedSnapshot(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) (*model.Snapshot, error) {
		state.state.snapshotReads++
		clone := state.state.snapshot
		return &clone, nil
	}).AnyTimes()
}
func (state *runtimeProjectsFixture) configure(t *testing.T, m *mock_repository.MockProjectRepository) {
	t.Helper()

	state.MockProjectRepository = m
	m.EXPECT().FindRuntimeProject(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) (*model.Project, error) {
		clone := state.state.project
		if state.state.projectMissing {
			return nil, nil
		}
		return &clone, nil
	}).AnyTimes()
}
