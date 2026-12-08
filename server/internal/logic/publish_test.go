package logic

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/infra/mock_infra"
	"github.com/yvvlee/kirby/server/internal/permission/mock_permission"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"

	"github.com/yvvlee/kirby/server/internal/conf"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	commonv1 "github.com/yvvlee/kirby/server/api/common"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
)

var (
	errDenied       = errors.New("denied")
	publishErrAudit = errors.New("audit failed")
	errCache        = errors.New("cache failed")
	errRuntime      = errors.New("runtime version failed")
	fixedTestTime   = time.Date(2026, time.August, 17, 5, 6, 7, 0, time.UTC)
)

type publishState struct {
	mu            sync.Mutex
	environmentID int64
	config        model.Config
	snapshots     map[int64]model.Snapshot
	lockOrder     []string
	audits        []model.AuditLog
	failAudit     error
	failRuntime   error
}

func newPublishState(t *testing.T) *publishState {
	t.Helper()
	content := validSnapshotContent(t)
	return &publishState{
		environmentID: 5,
		config: model.Config{
			Meta: model.Meta{
				ID:      10,
				Version: 4,
			},
			ProjectID:      20,
			Key:            "feature",
			RuntimeVersion: 0,
		},
		snapshots: map[int64]model.Snapshot{
			100: snapshotRecord(100, model.SnapshotStatusUnreleased, 0, content),
			101: snapshotRecord(101, model.SnapshotStatusUnreleased, 0, content),
		},
	}
}

func snapshotRecord(id int64, status model.SnapshotStatus, version int64, content string) model.Snapshot {
	return model.Snapshot{
		Meta: model.Meta{
			ID:        id,
			CreatedBy: 3,
			UpdatedBy: 3,
			CreatedAt: time.Now().Add(-time.Hour),
			UpdatedAt: time.Now().Add(-time.Hour),
			Version:   version,
		},
		ProjectID:   20,
		ConfigID:    10,
		ConfigKey:   "feature",
		Content:     content,
		Description: "snapshot",
		TagsJSON:    "[]",
		Status:      status,
	}
}

func validSnapshotContent(t *testing.T) string {
	t.Helper()
	fieldType := &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_STRING}}
	content, err := entity.EncodeConfigSnapshot(&entity.ConfigSnapshot{
		Config: &commonv1.Config{
			Id:        10,
			ProjectID: 20,
			Key:       "feature",
			Type:      fieldType,
			Value:     `"on"`,
		},
		Structures: []*commonv1.Structure{},
		Enums:      []*commonv1.ConfigEnum{},
		Tree: &commonv1.TreeNode{
			Value: &commonv1.Field{
				Key:  "feature",
				Name: "Feature",
				Type: fieldType,
			},
		},
	})
	require.NoError(t, err)
	return content
}

func snapshotContentWithMissingEnum(t *testing.T) string {
	t.Helper()
	fieldType := &commonv1.Field_Type{Kind: &commonv1.Field_Type_EnumKey{EnumKey: "Missing"}}
	content, err := entity.EncodeConfigSnapshot(&entity.ConfigSnapshot{
		Config: &commonv1.Config{
			Id:        10,
			ProjectID: 20,
			Key:       "feature",
			Type:      fieldType,
			Value:     `"VALUE"`,
		},
		Structures: []*commonv1.Structure{},
		Enums:      []*commonv1.ConfigEnum{},
		Tree: &commonv1.TreeNode{
			Value: &commonv1.Field{
				Key:  "feature",
				Name: "Feature",
				Type: fieldType,
			},
		},
	})
	require.NoError(t, err)
	return content
}

func (s *publishState) cloneDatabaseState() (model.Config, map[int64]model.Snapshot) {
	config := s.config
	snapshots := make(map[int64]model.Snapshot, len(s.snapshots))
	for id, snapshot := range s.snapshots {
		snapshots[id] = snapshot
	}
	return config, snapshots
}

func (s *publishState) tx(_ context.Context, operation func(context.Context) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	config, snapshots := s.cloneDatabaseState()
	if err := operation(context.Background()); err != nil {
		s.config = config
		s.snapshots = snapshots
		return err
	}
	return nil
}

type stateConfigRepositoryFixture struct {
	*mock_repository.MockConfigRepository

	state *publishState
}

type stateStructureRepositoryFixture struct {
	*mock_repository.MockStructureRepository

	state *publishState
}

type stateEnumRepositoryFixture struct {
	*mock_repository.MockConfigEnumRepository

	state *publishState
}

type stateSnapshotReaderFixture struct {
	*mock_repository.MockSnapshotRepository

	state *publishState
}

type stateAuditRepositoryFixture struct {
	*mock_repository.MockAuditLogRepository

	state *publishState
}

type testAuthorizerFixture struct {
	*mock_permission.MockAuthorizer
	err   error
	mu    sync.Mutex
	calls [][]string
}

type publishCleanupCall struct {
	projectID      int64
	configKey      string
	runtimeVersion int64
}

type testCacheFixture struct {
	*mock_infra.MockCache
	Store infra.Cache
	mu    sync.Mutex
	err   error
	calls []publishCleanupCall
}

func publishNewTestLogic(t *testing.T, state *publishState, authorizer *testAuthorizerFixture, cache *testCacheFixture) *PublishLogic {
	t.Helper()
	store := state.tx

	container := wireTestContainer(t)

	(&stateConfigRepositoryFixture{state: state}).configure(t, container.PublishLogic.configs.(*mock_repository.MockConfigRepository))
	(&stateStructureRepositoryFixture{state: state}).configure(t, container.PublishLogic.structures.(*mock_repository.MockStructureRepository))
	(&stateEnumRepositoryFixture{state: state}).configure(t, container.PublishLogic.enums.(*mock_repository.MockConfigEnumRepository))
	(&stateSnapshotReaderFixture{state: state}).configure(t, container.PublishLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	authorizer.configure(t, container.PublishLogic.permissions.(*mock_permission.MockAuthorizer))
	(&stateAuditRepositoryFixture{state: state}).configure(t, container.PublishLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectTransactions(store)

	cache.configure(t, container.PublishLogic.runtime.cache.(*mock_infra.MockCache))
	logicLayer := container.PublishLogic

	return logicLayer
}

func TestPublishSwitchesReleaseWithStableLockOrder(t *testing.T) {
	state := newPublishState(t)
	previous := state.snapshots[100]
	previous.Status = model.SnapshotStatusReleased
	previous.Version = 2
	state.snapshots[100] = previous
	target := state.snapshots[101]
	target.Version = 3
	state.snapshots[101] = target
	cache := &testCacheFixture{}
	logicLayer := publishNewTestLogic(t, state, &testAuthorizerFixture{}, cache)

	result, err := logicLayer.Publish(context.Background(), &entity.PublishSnapshotParam{
		Actor: permission.Actor{
			UserID:    7,
			RequestID: "request-1",
		},
		EnvironmentID:   5,
		SnapshotID:      101,
		ExpectedVersion: 3,
	})

	require.NoError(t, err)
	assert.Equal(t, commonv1.Snapshot_RELEASED, result.Status)
	assert.Equal(t, uint32(4), result.Version)
	assert.Equal(t, "7", result.UpdatedBy)
	assert.Equal(t, model.SnapshotStatusUnreleased, state.snapshots[100].Status)
	assert.Equal(t, int64(3), state.snapshots[100].Version)
	assert.Equal(t, int64(1), state.config.RuntimeVersion)
	assert.Equal(t, []string{"config", "structures", "enums", "snapshots"}, state.lockOrder)
	require.Len(t, state.audits, 1)
	assert.Equal(t, "snapshot.publish", state.audits[0].Action)
	assert.Equal(t, "request-1", state.audits[0].RequestID)
	require.Len(t, cache.calls, 1)
	assert.Equal(t, publishCleanupCall{
		projectID:      10,
		configKey:      "feature",
		runtimeVersion: 0,
	}, cache.calls[0])
}

func TestConcurrentPublishLeavesExactlyOneReleasedSnapshot(t *testing.T) {
	state := newPublishState(t)
	logicLayer := publishNewTestLogic(t, state, &testAuthorizerFixture{}, &testCacheFixture{})
	errorsByCall := make(chan error, 2)
	var group sync.WaitGroup
	for _, snapshotID := range []int64{100, 101} {
		group.Add(1)
		go func(id int64) {
			defer group.Done()
			_, err := logicLayer.Publish(context.Background(), &entity.PublishSnapshotParam{
				Actor:           permission.Actor{UserID: 7},
				EnvironmentID:   5,
				SnapshotID:      id,
				ExpectedVersion: 0,
			})
			errorsByCall <- err
		}(snapshotID)
	}
	group.Wait()
	close(errorsByCall)
	for err := range errorsByCall {
		require.NoError(t, err)
	}

	state.mu.Lock()
	defer state.mu.Unlock()
	released := 0
	for _, snapshot := range state.snapshots {
		if snapshot.Status == model.SnapshotStatusReleased {
			released++
		}
	}
	assert.Equal(t, 1, released)
	assert.Equal(t, int64(2), state.config.RuntimeVersion)
	assert.Len(t, state.audits, 2)
	assert.Equal(t, []string{
		"config", "structures", "enums", "snapshots",
		"config", "structures", "enums", "snapshots",
	}, state.lockOrder)
}

func TestPublishRejectsRepeatedAndStaleOperations(t *testing.T) {
	tests := []struct {
		name      string
		status    model.SnapshotStatus
		version   int64
		expected  uint32
		unpublish bool
	}{
		{
			name:     "already released",
			status:   model.SnapshotStatusReleased,
			version:  2,
			expected: 2,
		},
		{
			name:      "already unreleased",
			status:    model.SnapshotStatusUnreleased,
			version:   2,
			expected:  2,
			unpublish: true,
		},
		{
			name:     "stale publish",
			status:   model.SnapshotStatusUnreleased,
			version:  2,
			expected: 1,
		},
		{
			name:      "stale unpublish",
			status:    model.SnapshotStatusReleased,
			version:   2,
			expected:  1,
			unpublish: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			state := newPublishState(t)
			target := state.snapshots[100]
			target.Status, target.Version = test.status, test.version
			state.snapshots[100] = target
			cache := &testCacheFixture{}
			logicLayer := publishNewTestLogic(t, state, &testAuthorizerFixture{}, cache)
			var err error
			if test.unpublish {
				_, err = logicLayer.Unpublish(context.Background(), &entity.UnpublishSnapshotParam{
					Actor:           permission.Actor{UserID: 7},
					EnvironmentID:   5,
					SnapshotID:      100,
					ExpectedVersion: test.expected,
				})
			} else {
				_, err = logicLayer.Publish(context.Background(), &entity.PublishSnapshotParam{
					Actor:           permission.Actor{UserID: 7},
					EnvironmentID:   5,
					SnapshotID:      100,
					ExpectedVersion: test.expected,
				})
			}
			assert.ErrorIs(t, err, entity.ErrConflict)
			assert.Equal(t, int64(0), state.config.RuntimeVersion)
			assert.Empty(t, state.audits)
			assert.Empty(t, cache.calls)
		})
	}
}

func TestPublishRejectsPermissionAndForeignEnvironment(t *testing.T) {
	state := newPublishState(t)
	authorizer := &testAuthorizerFixture{err: errDenied}
	logicLayer := publishNewTestLogic(t, state, authorizer, &testCacheFixture{})

	_, err := logicLayer.Publish(context.Background(), &entity.PublishSnapshotParam{
		Actor:           permission.Actor{UserID: 7},
		EnvironmentID:   5,
		SnapshotID:      100,
		ExpectedVersion: 0,
	})
	assert.ErrorIs(t, err, errDenied)
	assert.Empty(t, state.lockOrder)
	require.Len(t, authorizer.calls, 1)
	assert.Equal(t, []string{permission.SnapshotPublish}, authorizer.calls[0])

	authorizer.err = nil
	_, err = logicLayer.Publish(context.Background(), &entity.PublishSnapshotParam{
		Actor:           permission.Actor{UserID: 7},
		EnvironmentID:   99,
		SnapshotID:      100,
		ExpectedVersion: 0,
	})
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.Empty(t, state.lockOrder)
}

func TestPublishRejectsInvalidSnapshotBeforeWrites(t *testing.T) {
	tests := []struct {
		name    string
		content func(*testing.T) string
	}{
		{
			name:    "malformed content",
			content: func(*testing.T) string { return `{"config":` },
		},
		{
			name:    "missing enum reference",
			content: snapshotContentWithMissingEnum,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			state := newPublishState(t)
			target := state.snapshots[100]
			target.Content = test.content(t)
			state.snapshots[100] = target
			logicLayer := publishNewTestLogic(t, state, &testAuthorizerFixture{}, &testCacheFixture{})

			_, err := logicLayer.Publish(context.Background(), &entity.PublishSnapshotParam{
				Actor:           permission.Actor{UserID: 7},
				EnvironmentID:   5,
				SnapshotID:      100,
				ExpectedVersion: 0,
			})

			assert.ErrorIs(t, err, entity.ErrInvalid)
			assert.Equal(t, model.SnapshotStatusUnreleased, state.snapshots[100].Status)
			assert.Equal(t, int64(0), state.config.RuntimeVersion)
			assert.Empty(t, state.audits)
		})
	}
}

func TestPublishRejectsMultipleReleasedSnapshots(t *testing.T) {
	state := newPublishState(t)
	first := state.snapshots[100]
	first.Status = model.SnapshotStatusReleased
	state.snapshots[100] = first
	second := state.snapshots[101]
	second.Status = model.SnapshotStatusReleased
	state.snapshots[101] = second
	logicLayer := publishNewTestLogic(t, state, &testAuthorizerFixture{}, &testCacheFixture{})

	_, err := logicLayer.Unpublish(context.Background(), &entity.UnpublishSnapshotParam{
		Actor:           permission.Actor{UserID: 7},
		EnvironmentID:   5,
		SnapshotID:      100,
		ExpectedVersion: 0,
	})

	assert.ErrorIs(t, err, entity.ErrConflict)
	assert.Equal(t, int64(0), state.config.RuntimeVersion)
	assert.Empty(t, state.audits)
}

func TestPublishRejectsUnsupportedSnapshotStatus(t *testing.T) {
	state := newPublishState(t)
	target := state.snapshots[100]
	target.Status = model.SnapshotStatus(2)
	state.snapshots[100] = target
	logicLayer := publishNewTestLogic(t, state, &testAuthorizerFixture{}, &testCacheFixture{})

	_, err := logicLayer.Publish(context.Background(), &entity.PublishSnapshotParam{
		Actor:           permission.Actor{UserID: 7},
		EnvironmentID:   5,
		SnapshotID:      100,
		ExpectedVersion: 0,
	})

	assert.ErrorIs(t, err, entity.ErrConflict)
	assert.Equal(t, int64(0), state.config.RuntimeVersion)
	assert.Empty(t, state.audits)
}

func TestPublishRollsBackStateAndAuditTogether(t *testing.T) {
	state := newPublishState(t)
	previous := state.snapshots[101]
	previous.Status = model.SnapshotStatusReleased
	previous.Version = 2
	state.snapshots[101] = previous
	state.failAudit = publishErrAudit
	cache := &testCacheFixture{}
	logicLayer := publishNewTestLogic(t, state, &testAuthorizerFixture{}, cache)

	_, err := logicLayer.Publish(context.Background(), &entity.PublishSnapshotParam{
		Actor:           permission.Actor{UserID: 7},
		EnvironmentID:   5,
		SnapshotID:      100,
		ExpectedVersion: 0,
	})

	assert.ErrorIs(t, err, publishErrAudit)
	assert.Equal(t, model.SnapshotStatusUnreleased, state.snapshots[100].Status)
	assert.Equal(t, int64(0), state.snapshots[100].Version)
	assert.Equal(t, model.SnapshotStatusReleased, state.snapshots[101].Status)
	assert.Equal(t, int64(2), state.snapshots[101].Version)
	assert.Equal(t, int64(0), state.config.RuntimeVersion)
	assert.Empty(t, state.audits)
	assert.Empty(t, cache.calls)
}

func TestPublishRollsBackWhenRuntimeVersionCannotAdvance(t *testing.T) {
	state := newPublishState(t)
	state.failRuntime = errRuntime
	logicLayer := publishNewTestLogic(t, state, &testAuthorizerFixture{}, &testCacheFixture{})

	_, err := logicLayer.Publish(context.Background(), &entity.PublishSnapshotParam{
		Actor:           permission.Actor{UserID: 7},
		EnvironmentID:   5,
		SnapshotID:      100,
		ExpectedVersion: 0,
	})

	assert.ErrorIs(t, err, errRuntime)
	assert.Equal(t, model.SnapshotStatusUnreleased, state.snapshots[100].Status)
	assert.Equal(t, int64(0), state.snapshots[100].Version)
	assert.Equal(t, int64(0), state.config.RuntimeVersion)
	assert.Empty(t, state.audits)
}

func TestCacheCleanupFailureDoesNotChangeCommittedResult(t *testing.T) {
	state := newPublishState(t)
	cache := &testCacheFixture{err: errCache}
	logicLayer := publishNewTestLogic(t, state, &testAuthorizerFixture{}, cache)
	var logs bytes.Buffer
	logger, loggerErr := infra.NewLoggerWithWriter(&logs, conf.LogConfig{})
	require.NoError(t, loggerErr)
	logicLayer.logger = logger

	result, err := logicLayer.Publish(context.Background(), &entity.PublishSnapshotParam{
		Actor:           permission.Actor{UserID: 7},
		EnvironmentID:   5,
		SnapshotID:      100,
		ExpectedVersion: 0,
	})

	require.NoError(t, err)
	assert.Equal(t, commonv1.Snapshot_RELEASED, result.Status)
	assert.Equal(t, model.SnapshotStatusReleased, state.snapshots[100].Status)
	assert.Equal(t, int64(1), state.config.RuntimeVersion)
	require.Len(t, state.audits, 1)
	require.Len(t, cache.calls, 1)
	require.Contains(t, logs.String(), "清理发布后的配置缓存失败")
	require.Contains(t, logs.String(), errCache.Error())
}

func TestUnpublishCommitsExplicitTargetAndRuntimeVersion(t *testing.T) {
	state := newPublishState(t)
	target := state.snapshots[100]
	target.Status = model.SnapshotStatusReleased
	target.Version = 3
	target.PublishedAt = &fixedTestTime
	publisher := int64(6)
	target.PublishedBy = &publisher
	state.snapshots[100] = target
	cache := &testCacheFixture{}
	logicLayer := publishNewTestLogic(t, state, &testAuthorizerFixture{}, cache)

	result, err := logicLayer.Unpublish(context.Background(), &entity.UnpublishSnapshotParam{
		Actor: permission.Actor{
			UserID:    7,
			RequestID: "request-2",
		},
		EnvironmentID:   5,
		SnapshotID:      100,
		ExpectedVersion: 3,
	})

	require.NoError(t, err)
	assert.Equal(t, commonv1.Snapshot_UNRELEASED, result.Status)
	assert.Equal(t, uint32(4), result.Version)
	assert.Equal(t, int64(1), state.config.RuntimeVersion)
	require.Len(t, state.audits, 1)
	assert.Equal(t, "snapshot.unpublish", state.audits[0].Action)
	require.Len(t, cache.calls, 1)
}
func (state *stateStructureRepositoryFixture) configure(t *testing.T, m *mock_repository.MockStructureRepository) {
	t.Helper()

	state.MockStructureRepository = m
	m.EXPECT().ListForConfig(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		environmentID, configID int64,
	) ([]model.Structure, error) {
		state.state.lockOrder = append(state.state.lockOrder, "structures")
		if environmentID != state.state.environmentID || configID != state.state.config.ID {
			return nil, repository.Missing("config")
		}
		return []model.Structure{}, nil
	}).AnyTimes()
}
func (state *testAuthorizerFixture) configure(t *testing.T, m *mock_permission.MockAuthorizer) {
	t.Helper()

	state.MockAuthorizer = m
	m.EXPECT().Require(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		_ int64,
		_ int64,
		keys ...string,
	) error {
		state.mu.Lock()
		state.calls = append(state.calls, append([]string(nil), keys...))
		state.mu.Unlock()
		return state.err
	}).AnyTimes()
}
func (state *stateEnumRepositoryFixture) configure(t *testing.T, m *mock_repository.MockConfigEnumRepository) {
	t.Helper()

	state.MockConfigEnumRepository = m
	m.EXPECT().ListForConfig(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		environmentID, configID int64,
	) ([]model.ConfigEnum, error) {
		state.state.lockOrder = append(state.state.lockOrder, "enums")
		if environmentID != state.state.environmentID || configID != state.state.config.ID {
			return nil, repository.Missing("config")
		}
		return []model.ConfigEnum{}, nil
	}).AnyTimes()
}
func (state *stateAuditRepositoryFixture) configure(t *testing.T, m *mock_repository.MockAuditLogRepository) {
	t.Helper()

	state.MockAuditLogRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, audit *model.AuditLog) (rowsAffected int64, err error) {
		if state.state.failAudit != nil {
			err = state.state.failAudit
			return
		}
		if audit.EnvironmentID == nil || *audit.EnvironmentID != state.state.environmentID {
			err = repository.Missing("environment")
			return
		}
		state.state.audits = append(state.state.audits, *audit)
		return
	}).AnyTimes()
}
func (state *testCacheFixture) configure(t *testing.T, m *mock_infra.MockCache) {
	t.Helper()

	state.MockCache = m
	m.EXPECT().Delete(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, cacheKey string) error {
		parts := strings.Split(cacheKey, ":")
		projectID, _ := strconv.ParseInt(parts[2], 10, 64)
		configKey := parts[3]
		runtimeVersion, _ := strconv.ParseInt(parts[4], 10, 64)
		state.mu.Lock()
		state.calls = append(state.calls, publishCleanupCall{
			projectID:      projectID,
			configKey:      configKey,
			runtimeVersion: runtimeVersion,
		})
		state.mu.Unlock()
		return state.err
	}).AnyTimes()
}
func (state *stateSnapshotReaderFixture) configure(t *testing.T, m *mock_repository.MockSnapshotRepository) {
	t.Helper()

	state.MockSnapshotRepository = m
	m.EXPECT().FindByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		environmentID, snapshotID int64,
	) (*model.Snapshot, error) {
		state.state.mu.Lock()
		defer state.state.mu.Unlock()
		if environmentID != state.state.environmentID {
			return nil, nil
		}
		snapshot, exists := state.state.snapshots[snapshotID]
		if !exists {
			return nil, nil
		}
		return &snapshot, nil
	}).AnyTimes()
	m.EXPECT().LockForConfig(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		environmentID, configID int64,
	) ([]model.Snapshot, error) {
		state.state.lockOrder = append(state.state.lockOrder, "snapshots")
		if environmentID != state.state.environmentID || configID != state.state.config.ID {
			return nil, repository.Missing("config")
		}
		ids := make([]int64, 0, len(state.state.snapshots))
		for id, snapshot := range state.state.snapshots {
			if snapshot.ConfigID == configID {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		items := make([]model.Snapshot, 0, len(ids))
		for _, id := range ids {
			items = append(items, state.state.snapshots[id])
		}
		return items, nil
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.Snapshot) (int64, error) {
		current, exists := state.state.snapshots[item.ID]
		if !exists || current.Version != item.Version {
			return 0, nil
		}
		item.Version++
		state.state.snapshots[item.ID] = *item
		return 1, nil
	}).AnyTimes()
}
func (state *stateConfigRepositoryFixture) configure(t *testing.T, m *mock_repository.MockConfigRepository) {
	t.Helper()

	state.MockConfigRepository = m
	m.EXPECT().LockByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		environmentID, configID int64,
	) (*model.Config, error) {
		state.state.lockOrder = append(state.state.lockOrder, "config")
		if environmentID != state.state.environmentID || configID != state.state.config.ID {
			return nil, nil
		}
		copy := state.state.config
		return &copy, nil
	}).AnyTimes()
	m.EXPECT().IncrementRuntimeVersion(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		environmentID, configID int64,
	) (rowsAffected int64, err error) {
		if state.state.failRuntime != nil {
			err = state.state.failRuntime
			return
		}
		if environmentID != state.state.environmentID || configID != state.state.config.ID {
			err = repository.Unchanged("config runtime version")
			return
		}
		state.state.config.RuntimeVersion++
		return
	}).AnyTimes()
}
