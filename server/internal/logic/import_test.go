package logic

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/go-sql-driver/mysql"
	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/infra/mock_infra"
	"github.com/yvvlee/kirby/server/internal/permission/mock_permission"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/proto/common"
)

var importErrAudit = errors.New("audit failed")

type scopedTestProject struct {
	model.Project
	EnvironmentID int64
}

type importState struct {
	mu              sync.Mutex
	projects        map[int64]scopedTestProject
	configs         map[int64]model.Config
	structures      map[int64][]model.Structure
	enums           map[int64][]model.ConfigEnum
	snapshots       map[int64]model.Snapshot
	snapshotEnv     map[int64]int64
	records         map[string]model.ImportRecord
	audits          []model.AuditLog
	nextConfigID    int64
	nextStructureID int64
	nextEnumID      int64
	nextSnapshotID  int64
	nextRecordID    int64
	failAudit       error
}

type stateCopy struct {
	projects        map[int64]scopedTestProject
	configs         map[int64]model.Config
	structures      map[int64][]model.Structure
	enums           map[int64][]model.ConfigEnum
	snapshots       map[int64]model.Snapshot
	snapshotEnv     map[int64]int64
	records         map[string]model.ImportRecord
	audits          []model.AuditLog
	nextConfigID    int64
	nextStructureID int64
	nextEnumID      int64
	nextSnapshotID  int64
	nextRecordID    int64
}

func newImportState(t *testing.T) *importState {
	t.Helper()
	return &importState{
		projects: map[int64]scopedTestProject{
			11: importProject(11, 1, "source"),
			20: importProject(20, 2, "target"),
		},
		configs:    map[int64]model.Config{},
		structures: map[int64][]model.Structure{},
		enums:      map[int64][]model.ConfigEnum{},
		snapshots: map[int64]model.Snapshot{
			12: {
				Meta:      model.Meta{ID: 12},
				ProjectID: 11,
				ConfigID:  10,
				ConfigKey: "feature",
				Content:   sourceContent(t),
				Status:    common.Snapshot_UNRELEASED,
			},
		},
		snapshotEnv:     map[int64]int64{12: 1},
		records:         map[string]model.ImportRecord{},
		nextConfigID:    100,
		nextStructureID: 200,
		nextEnumID:      300,
		nextSnapshotID:  400,
		nextRecordID:    500,
	}
}

func sourceContent(t *testing.T) string {
	t.Helper()
	structureType := &common.Field_Type{Kind: &common.Field_Type_StructureKey{StructureKey: "Profile"}}
	enumType := &common.Field_Type{Kind: &common.Field_Type_EnumKey{EnumKey: "Status"}}
	content, err := entity.EncodeConfigSnapshot(&entity.ConfigSnapshot{
		Config: &common.Config{
			Id:          10,
			ProjectID:   11,
			Key:         "feature",
			Description: "source config",
			Type:        structureType,
			Value:       `{"status":"ACTIVE"}`,
		},
		Structures: []*common.Structure{
			{
				Id:       101,
				ConfigID: 10,
				Key:      "Profile",
				Name:     "Profile",
				Fields: []*common.Field{
					{
						Key:  "status",
						Name: "Status",
						Type: enumType,
					},
				},
			},
		},
		Enums: []*common.ConfigEnum{
			{
				Id:       201,
				ConfigID: 10,
				Key:      "Status",
				Name:     "Status",
				Values: []*common.SelectOption{
					{
						Label: "Active",
						Value: "ACTIVE",
					},
				},
			},
		},
		Tree: &common.TreeNode{
			Value: &common.Field{
				Key:  "feature",
				Name: "Config",
				Type: structureType,
			},
		},
	})
	require.NoError(t, err)
	return content
}

func cloneMap[K comparable, V any](source map[K]V) map[K]V {
	result := make(map[K]V, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func (s *importState) snapshot() stateCopy {
	structures := make(map[int64][]model.Structure, len(s.structures))
	for key, value := range s.structures {
		structures[key] = append([]model.Structure(nil), value...)
	}
	enums := make(map[int64][]model.ConfigEnum, len(s.enums))
	for key, value := range s.enums {
		enums[key] = append([]model.ConfigEnum(nil), value...)
	}
	return stateCopy{
		projects:        cloneMap(s.projects),
		configs:         cloneMap(s.configs),
		structures:      structures,
		enums:           enums,
		snapshots:       cloneMap(s.snapshots),
		snapshotEnv:     cloneMap(s.snapshotEnv),
		records:         cloneMap(s.records),
		audits:          append([]model.AuditLog(nil), s.audits...),
		nextConfigID:    s.nextConfigID,
		nextStructureID: s.nextStructureID,
		nextEnumID:      s.nextEnumID,
		nextSnapshotID:  s.nextSnapshotID,
		nextRecordID:    s.nextRecordID,
	}
}

func (s *importState) restore(copy stateCopy) {
	s.projects, s.configs, s.structures, s.enums = copy.projects, copy.configs, copy.structures, copy.enums
	s.snapshots, s.snapshotEnv, s.records, s.audits = copy.snapshots, copy.snapshotEnv, copy.records, copy.audits
	s.nextConfigID, s.nextStructureID, s.nextEnumID = copy.nextConfigID, copy.nextStructureID, copy.nextEnumID
	s.nextSnapshotID, s.nextRecordID = copy.nextSnapshotID, copy.nextRecordID
}

func (s *importState) tx(_ context.Context, operation func(context.Context) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	before := s.snapshot()
	if err := operation(context.Background()); err != nil {
		s.restore(before)
		return err
	}
	return nil
}

type stateImportsFixture struct {
	*mock_repository.MockImportRecordRepository

	state *importState
}

func importRecordKey(record *model.ImportRecord) string {
	return fmt.Sprintf("%d:%d:%s", record.UserID, record.TargetEnvironmentID, record.IdempotencyKey)
}

type stateProjectsFixture struct {
	*mock_repository.MockProjectRepository

	state *importState
}

type stateConfigsFixture struct {
	*mock_repository.MockConfigRepository

	state *importState
}

type stateStructuresFixture struct {
	*mock_repository.MockStructureRepository

	state *importState
}

type stateEnumsFixture struct {
	*mock_repository.MockConfigEnumRepository

	state *importState
}

type stateSnapshotsFixture struct {
	*mock_repository.MockSnapshotRepository

	state *importState
}

type statePermissionsFixture struct {
	*mock_permission.MockAuthorizer
	mu     sync.Mutex
	denied map[string]bool
	checks []string
}

type stateAuditsFixture struct {
	*mock_repository.MockAuditLogRepository

	state *importState
}

type importCleanupCall struct {
	environmentID, projectID int64
	key                      string
}
type stateCacheFixture struct {
	*mock_infra.MockCache
	Store infra.Cache
	mu    sync.Mutex
	calls []importCleanupCall
}

func newImporter(t *testing.T, state *importState, permissions *statePermissionsFixture, cache *stateCacheFixture) *ImportLogic {
	t.Helper()
	store := state.tx

	container := wireTestContainer(t)

	(&stateImportsFixture{state: state}).configure(t, container.ImportLogic.imports.(*mock_repository.MockImportRecordRepository))
	(&stateProjectsFixture{state: state}).configure(t, container.ImportLogic.projects.(*mock_repository.MockProjectRepository))
	(&stateConfigsFixture{state: state}).configure(t, container.ImportLogic.configs.(*mock_repository.MockConfigRepository))
	(&stateStructuresFixture{state: state}).configure(t, container.ImportLogic.structures.(*mock_repository.MockStructureRepository))
	(&stateEnumsFixture{state: state}).configure(t, container.ImportLogic.enums.(*mock_repository.MockConfigEnumRepository))
	(&stateSnapshotsFixture{state: state}).configure(t, container.ImportLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	permissions.configure(t, container.ImportLogic.permissions.(*mock_permission.MockAuthorizer))
	(&stateAuditsFixture{state: state}).configure(t, container.ImportLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectTransactions(store)

	cache.configure(t, container.ImportLogic.runtime.cache.(*mock_infra.MockCache))
	return container.ImportLogic
}

func importRequest() *entity.ImportSnapshotParam {
	return &entity.ImportSnapshotParam{
		Actor:               permission.Actor{UserID: 9},
		SourceEnvironmentID: 1,
		SourceSnapshotID:    12,
		TargetEnvironmentID: 2,
		TargetProjectID:     20,
		Description:         "Imported snapshot",
		Tags:                []common.Snapshot_Tag{common.Snapshot_REUSE},
		IdempotencyKey:      "request-00000001",
		ConflictStrategy:    StrategyFail,
	}
}

func TestImportCreatesMappedTargetAndReplaysOriginalResult(t *testing.T) {
	state := newImportState(t)
	permissions := &statePermissionsFixture{denied: map[string]bool{}}
	cache := &stateCacheFixture{}
	logicLayer := newImporter(t, state, permissions, cache)

	firstRequest := importRequest()
	firstRequest.Actor = permission.Actor{
		UserID:    9,
		RequestID: "request",
	}
	first, err := logicLayer.Import(context.Background(), firstRequest)
	require.NoError(t, err)
	assert.False(t, first.Replayed)
	decoded, err := entity.DecodeConfigSnapshot(first.Snapshot.Content)
	require.NoError(t, err)
	assert.Equal(t, int64(20), decoded.Config.ProjectID)
	assert.NotEqual(t, int64(10), decoded.Config.Id)
	require.Len(t, decoded.Structures, 1)
	require.Len(t, decoded.Enums, 1)
	assert.Equal(t, decoded.Config.Id, decoded.Structures[0].ConfigID)
	assert.Equal(t, decoded.Config.Id, decoded.Enums[0].ConfigID)
	assert.NotEqual(t, int64(101), decoded.Structures[0].Id)
	assert.Equal(t, "feature", decoded.Tree.Value.Key)

	replayRequest := importRequest()
	replayRequest.Actor = permission.Actor{
		UserID:    9,
		RequestID: "retry",
	}
	replayed, err := logicLayer.Import(context.Background(), replayRequest)
	require.NoError(t, err)
	assert.True(t, replayed.Replayed)
	assert.Equal(t, first.Snapshot.Id, replayed.Snapshot.Id)
	state.mu.Lock()
	assert.Len(t, state.configs, 1)
	assert.Len(t, state.audits, 1)
	state.mu.Unlock()
	cache.mu.Lock()
	assert.Len(t, cache.calls, 1)
	cache.mu.Unlock()
}

func TestConcurrentImportReplayCreatesOneTarget(t *testing.T) {
	state := newImportState(t)
	logicLayer := newImporter(t, state, &statePermissionsFixture{denied: map[string]bool{}}, &stateCacheFixture{})
	const workers = 8
	results := make(chan *ImportResult, workers)
	errorsChannel := make(chan error, workers)
	var group sync.WaitGroup
	for index := 0; index < workers; index++ {
		group.Add(1)
		go func() {
			defer group.Done()
			result, err := logicLayer.Import(context.Background(), importRequest())
			results <- result
			errorsChannel <- err
		}()
	}
	group.Wait()
	close(results)
	close(errorsChannel)
	for err := range errorsChannel {
		require.NoError(t, err)
	}
	created := 0
	for result := range results {
		if !result.Replayed {
			created++
		}
	}
	assert.Equal(t, 1, created)
	state.mu.Lock()
	assert.Len(t, state.configs, 1)
	assert.Len(t, state.records, 1)
	state.mu.Unlock()
}

func TestIdempotencyKeyRejectsDifferentRequest(t *testing.T) {
	state := newImportState(t)
	logicLayer := newImporter(t, state, &statePermissionsFixture{denied: map[string]bool{}}, &stateCacheFixture{})
	_, err := logicLayer.Import(context.Background(), importRequest())
	require.NoError(t, err)
	changed := importRequest()
	changed.Description = "Different request"
	_, err = logicLayer.Import(context.Background(), changed)
	assert.ErrorIs(t, err, entity.ErrConflict)
}

func TestImportPermissionChecksBothEnvironments(t *testing.T) {
	for _, denied := range []string{"1:" + permission.ConfigRead, "2:" + permission.ConfigWrite} {
		state := newImportState(t)
		permissions := &statePermissionsFixture{denied: map[string]bool{denied: true}}
		logicLayer := newImporter(t, state, permissions, &stateCacheFixture{})
		_, err := logicLayer.Import(context.Background(), importRequest())
		assert.ErrorIs(t, err, permission.ErrForbidden)
		state.mu.Lock()
		assert.Empty(t, state.records)
		state.mu.Unlock()
	}
}

func TestImportSupportsSameEnvironment(t *testing.T) {
	state := newImportState(t)
	project := state.projects[20]
	project.EnvironmentID = 1
	state.projects[20] = project
	request := importRequest()
	request.TargetEnvironmentID = 1
	result, err := newImporter(t, state, &statePermissionsFixture{denied: map[string]bool{}}, &stateCacheFixture{}).Import(context.Background(), request)
	require.NoError(t, err)
	assert.False(t, result.Replayed)
}

func TestReplaceRequiresExplicitTargetAndPreservesTargetKey(t *testing.T) {
	state := newImportState(t)
	request := importRequest()
	state.configs[50] = model.Config{
		Meta: model.Meta{
			ID:      50,
			Version: 3,
		},
		EnvironmentID:  request.TargetEnvironmentID,
		ProjectID:      20,
		Key:            "existingFeature",
		RuntimeVersion: 7,
	}
	request.ConflictStrategy = StrategyReplace
	targetID := int64(50)
	request.TargetConfigID = &targetID
	cache := &stateCacheFixture{}
	result, err := newImporter(t, state, &statePermissionsFixture{denied: map[string]bool{}}, cache).Import(context.Background(), request)
	require.NoError(t, err)
	decoded, err := entity.DecodeConfigSnapshot(result.Snapshot.Content)
	require.NoError(t, err)
	assert.Equal(t, "existingFeature", decoded.Config.Key)
	assert.Equal(t, uint64(7), decoded.Config.RuntimeVersion)
	state.mu.Lock()
	assert.Equal(t, int64(4), state.configs[50].Version)
	state.mu.Unlock()
	cache.mu.Lock()
	assert.Equal(t, []importCleanupCall{
		{
			environmentID: request.TargetEnvironmentID,
			projectID:     20,
			key:           "existingFeature",
		},
	}, cache.calls)
	cache.mu.Unlock()

	request.TargetConfigID = nil
	request.IdempotencyKey = "request-00000002"
	_, err = newImporter(t, state, &statePermissionsFixture{denied: map[string]bool{}}, &stateCacheFixture{}).Import(context.Background(), request)
	assert.ErrorIs(t, err, entity.ErrInvalid)
}

func TestAuditFailureRollsBackBusinessAndIdempotencyRecord(t *testing.T) {
	state := newImportState(t)
	state.failAudit = importErrAudit
	_, err := newImporter(t, state, &statePermissionsFixture{denied: map[string]bool{}}, &stateCacheFixture{}).Import(context.Background(), importRequest())
	assert.ErrorIs(t, err, importErrAudit)
	state.mu.Lock()
	assert.Empty(t, state.configs)
	assert.Empty(t, state.records)
	assert.Len(t, state.snapshots, 1)
	state.mu.Unlock()
}

func TestFailStrategyReturnsConflictForExistingConfigKey(t *testing.T) {
	state := newImportState(t)
	state.configs[50] = model.Config{
		Meta:      model.Meta{ID: 50},
		ProjectID: 20,
		Key:       "feature",
	}
	_, err := newImporter(t, state, &statePermissionsFixture{denied: map[string]bool{}}, &stateCacheFixture{}).Import(context.Background(), importRequest())
	assert.ErrorIs(t, err, repository.ErrKeyConflict)
}

func TestReplaceRejectsConfigFromDifferentTargetProject(t *testing.T) {
	state := newImportState(t)
	state.projects[21] = importProject(21, 2, "other-target")
	state.configs[50] = model.Config{
		Meta:      model.Meta{ID: 50},
		ProjectID: 21,
		Key:       "feature",
	}
	targetID := int64(50)
	request := importRequest()
	request.ConflictStrategy = StrategyReplace
	request.TargetConfigID = &targetID
	_, err := newImporter(t, state, &statePermissionsFixture{denied: map[string]bool{}}, &stateCacheFixture{}).Import(context.Background(), request)
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestImportRejectsConflictingSourceSchemaBeforeTargetWrites(t *testing.T) {
	state := newImportState(t)
	source := state.snapshots[12]
	decoded, err := entity.DecodeConfigSnapshot(source.Content)
	require.NoError(t, err)
	decoded.Structures = append(decoded.Structures, decoded.Structures[0])
	source.Content, err = entity.EncodeConfigSnapshot(decoded)
	require.NoError(t, err)
	state.snapshots[12] = source
	_, err = newImporter(t, state, &statePermissionsFixture{denied: map[string]bool{}}, &stateCacheFixture{}).Import(context.Background(), importRequest())
	assert.ErrorIs(t, err, entity.ErrConflict)
	state.mu.Lock()
	assert.Empty(t, state.configs)
	assert.Empty(t, state.records)
	state.mu.Unlock()
}

func importProject(id, environmentID int64, key string) scopedTestProject {
	project := scopedTestProject{
		Project: model.Project{
			Meta: model.Meta{ID: id},
			Key:  key,
		},
	}
	project.EnvironmentID = environmentID
	return project
}
func (state *stateProjectsFixture) configure(t *testing.T, m *mock_repository.MockProjectRepository) {
	t.Helper()

	state.MockProjectRepository = m
	m.EXPECT().LockByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		environmentID, projectID int64,
	) (*model.Project, error) {
		item, ok := state.state.projects[projectID]
		if !ok || item.EnvironmentID != environmentID {
			return nil, nil
		}
		return &item.Project, nil
	}).AnyTimes()
}
func (state *stateImportsFixture) configure(t *testing.T, m *mock_repository.MockImportRecordRepository) {
	t.Helper()

	state.MockImportRecordRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, record *model.ImportRecord) (int64, error) {
		key := importRecordKey(record)
		if _, ok := state.state.records[key]; ok {
			return 0, &mysql.MySQLError{Number: 1062}
		}
		record.ID = state.state.nextRecordID
		state.state.nextRecordID++
		clone := *record
		clone.RequestHash = append([]byte(nil), record.RequestHash...)
		state.state.records[key] = clone
		return 1, nil
	}).AnyTimes()
	m.EXPECT().FindByRequest(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		userID, environmentID int64,
		key string,
	) (*model.ImportRecord, error) {
		state.state.mu.Lock()
		defer state.state.mu.Unlock()
		record, found := state.state.records[fmt.Sprintf("%d:%d:%s", userID, environmentID, key)]
		if !found {
			return nil, nil
		}
		return &record, nil
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.ImportRecord) (int64, error) {
		state.state.records[importRecordKey(item)] = *item
		return 1, nil
	}).AnyTimes()
}
func (state *stateStructuresFixture) configure(t *testing.T, m *mock_repository.MockStructureRepository) {
	t.Helper()

	state.MockStructureRepository = m
	m.EXPECT().ListForConfig(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		_ int64,
		configID int64,
	) ([]model.Structure, error) {
		return state.state.structures[configID], nil
	}).AnyTimes()
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.Structure) (int64, error) {
		item.ID = state.state.nextStructureID
		state.state.nextStructureID++
		state.state.structures[item.ConfigID] = append(state.state.structures[item.ConfigID], *item)
		return 1, nil
	}).AnyTimes()
}
func (state *stateCacheFixture) configure(t *testing.T, m *mock_infra.MockCache) {
	t.Helper()

	state.MockCache = m
	m.EXPECT().Delete(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, cacheKey string) error {
		parts := strings.Split(cacheKey, ":")
		environmentID, _ := strconv.ParseInt(parts[2], 10, 64)
		projectID, _ := strconv.ParseInt(parts[3], 10, 64)
		key := parts[4]
		state.mu.Lock()
		state.calls = append(state.calls, importCleanupCall{
			environmentID,
			projectID,
			key,
		})
		state.mu.Unlock()
		return nil
	}).AnyTimes()
}
func (state *statePermissionsFixture) configure(t *testing.T, m *mock_permission.MockAuthorizer) {
	t.Helper()

	state.MockAuthorizer = m
	m.EXPECT().Require(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		_ int64,
		environmentID int64,
		required ...string,
	) error {
		state.mu.Lock()
		defer state.mu.Unlock()
		for _, key := range required {
			state.checks = append(state.checks, fmt.Sprintf("%d:%s", environmentID, key))
			if state.denied[fmt.Sprintf("%d:%s", environmentID, key)] {
				return permission.ErrForbidden
			}
		}
		return nil
	}).AnyTimes()
}
func (state *stateSnapshotsFixture) configure(t *testing.T, m *mock_repository.MockSnapshotRepository) {
	t.Helper()

	state.MockSnapshotRepository = m
	m.EXPECT().FindByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		environmentID, snapshotID int64,
	) (*model.Snapshot, error) {
		state.state.mu.Lock()
		defer state.state.mu.Unlock()
		item, ok := state.state.snapshots[snapshotID]
		if !ok || state.state.snapshotEnv[snapshotID] != environmentID {
			return nil, nil
		}
		return &item, nil
	}).AnyTimes()
	m.EXPECT().LockByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		environmentID, snapshotID int64,
	) (*model.Snapshot, error) {
		item, ok := state.state.snapshots[snapshotID]
		if !ok || state.state.snapshotEnv[snapshotID] != environmentID {
			return nil, nil
		}
		return &item, nil
	}).AnyTimes()
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.Snapshot) (rowsAffected int64, err error) {
		item.ID = state.state.nextSnapshotID
		state.state.nextSnapshotID++

		state.state.snapshots[item.ID] = *item
		state.state.snapshotEnv[item.ID] = state.state.projects[item.ProjectID].EnvironmentID
		return 1, nil
	}).AnyTimes()
	m.EXPECT().ClearCurrent(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		configID, exceptID, _ int64,
	) (int64, error) {
		for id, item := range state.state.snapshots {
			if item.ConfigID == configID && id != exceptID && item.IsUsing {
				item.IsUsing = false
				state.state.snapshots[id] = item
			}
		}
		return 1, nil
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.Snapshot) (int64, error) {
		state.state.snapshots[item.ID] = *item
		return 1, nil
	}).AnyTimes()
}
func (state *stateConfigsFixture) configure(t *testing.T, m *mock_repository.MockConfigRepository) {
	t.Helper()

	state.MockConfigRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.Config) (rowsAffected int64, err error) {
		environmentID, projectID := item.EnvironmentID, item.ProjectID
		if state.state.projects[projectID].EnvironmentID != environmentID {
			err = repository.Missing("project")
			return
		}
		for _, existing := range state.state.configs {
			if existing.ProjectID == projectID && existing.Key == item.Key {
				err = repository.ErrKeyConflict
				return
			}
		}
		item.ID = state.state.nextConfigID
		state.state.nextConfigID++
		item.ProjectID = projectID
		state.state.configs[item.ID] = *item
		return 1, nil
	}).AnyTimes()
	m.EXPECT().LockByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		environmentID, configID int64,
	) (*model.Config, error) {
		item, ok := state.state.configs[configID]
		project, projectOK := state.state.projects[item.ProjectID]
		if !ok || !projectOK || project.EnvironmentID != environmentID {
			return nil, nil
		}
		return &item, nil
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.Config) (int64, error) {
		current := state.state.configs[item.ID]
		if current.Version != item.Version {
			return 0, nil
		}
		item.Version++
		state.state.configs[item.ID] = *item
		return 1, nil
	}).AnyTimes()
}
func (state *stateEnumsFixture) configure(t *testing.T, m *mock_repository.MockConfigEnumRepository) {
	t.Helper()

	state.MockConfigEnumRepository = m
	m.EXPECT().ListForConfig(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		_ int64,
		configID int64,
	) ([]model.ConfigEnum, error) {
		return state.state.enums[configID], nil
	}).AnyTimes()
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.ConfigEnum) (int64, error) {
		item.ID = state.state.nextEnumID
		state.state.nextEnumID++
		state.state.enums[item.ConfigID] = append(state.state.enums[item.ConfigID], *item)
		return 1, nil
	}).AnyTimes()
}
func (state *stateAuditsFixture) configure(t *testing.T, m *mock_repository.MockAuditLogRepository) {
	t.Helper()

	state.MockAuditLogRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.AuditLog) (rowsAffected int64, err error) {
		if state.state.failAudit != nil {
			err = state.state.failAudit
			return
		}
		state.state.audits = append(state.state.audits, *item)
		return
	}).AnyTimes()
}
