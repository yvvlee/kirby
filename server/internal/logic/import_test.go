package logic

import (
	"context"
	"errors"
	"fmt"
	"github.com/go-sql-driver/mysql"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	commonv1 "github.com/yvvlee/kirby/server/api/common"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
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
				Status:    model.SnapshotStatusUnreleased,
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
	structureType := &commonv1.Field_Type{Kind: &commonv1.Field_Type_StructureKey{StructureKey: "Profile"}}
	enumType := &commonv1.Field_Type{Kind: &commonv1.Field_Type_EnumKey{EnumKey: "Status"}}
	content, err := entity.EncodeConfigSnapshot(&entity.ConfigSnapshot{
		Config: &commonv1.Config{
			Id:          10,
			ProjectId:   11,
			Key:         "feature",
			Description: "source config",
			Type:        structureType,
			Value:       `{"status":"ACTIVE"}`,
		},
		Structures: []*commonv1.Structure{{
			Id:       101,
			ConfigId: 10,
			Key:      "Profile",
			Name:     "Profile",
			Fields: []*commonv1.Field{{
				Key:  "status",
				Name: "Status",
				Type: enumType,
			}},
		}},
		Enums: []*commonv1.ConfigEnum{{
			Id:       201,
			ConfigId: 10,
			Key:      "Status",
			Name:     "Status",
			Values: []*commonv1.SelectOption{{
				Label: "Active",
				Value: "ACTIVE",
			}},
		}},
		Tree: &commonv1.TreeNode{
			Value: &commonv1.Field{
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

type stateImports struct {
	repository.ImportRecordRepository
	state *importState
}

func importRecordKey(record *model.ImportRecord) string {
	return fmt.Sprintf("%d:%d:%s", record.UserID, record.TargetEnvironmentID, record.IdempotencyKey)
}

func (r stateImports) Insert(_ context.Context, record *model.ImportRecord) (int64, error) {
	key := importRecordKey(record)
	if _, ok := r.state.records[key]; ok {
		return 0, &mysql.MySQLError{Number: 1062}
	}
	record.ID = r.state.nextRecordID
	r.state.nextRecordID++
	clone := *record
	clone.RequestHash = append([]byte(nil), record.RequestHash...)
	r.state.records[key] = clone
	return 1, nil
}

func (r stateImports) FindByRequest(_ context.Context, userID, environmentID int64, key string) (*model.ImportRecord, error) {
	r.state.mu.Lock()
	defer r.state.mu.Unlock()
	record, found := r.state.records[fmt.Sprintf("%d:%d:%s", userID, environmentID, key)]
	if !found {
		return nil, nil
	}
	return &record, nil
}

func (r stateImports) Update(_ context.Context, item *model.ImportRecord) (int64, error) {
	r.state.records[importRecordKey(item)] = *item
	return 1, nil
}

type stateProjects struct {
	repository.ProjectRepository
	state *importState
}

func (r stateProjects) LockByID(_ context.Context, environmentID, projectID int64) (*model.Project, error) {
	item, ok := r.state.projects[projectID]
	if !ok || item.EnvironmentID != environmentID {
		return nil, nil
	}
	return &item.Project, nil
}

type stateConfigs struct {
	repository.ConfigRepository
	state *importState
}

func (r stateConfigs) Insert(_ context.Context, item *model.Config) (rowsAffected int64, err error) {
	environmentID, projectID := item.EnvironmentID, item.ProjectID
	if r.state.projects[projectID].EnvironmentID != environmentID {
		err = repository.Missing("project")
		return
	}
	for _, existing := range r.state.configs {
		if existing.ProjectID == projectID && existing.Key == item.Key {
			err = repository.ErrKeyConflict
			return
		}
	}
	item.ID = r.state.nextConfigID
	r.state.nextConfigID++
	item.ProjectID = projectID
	r.state.configs[item.ID] = *item
	return 1, nil
}

func (r stateConfigs) LockByID(_ context.Context, environmentID, configID int64) (*model.Config, error) {
	item, ok := r.state.configs[configID]
	project, projectOK := r.state.projects[item.ProjectID]
	if !ok || !projectOK || project.EnvironmentID != environmentID {
		return nil, nil
	}
	return &item, nil
}

func (r stateConfigs) Update(_ context.Context, item *model.Config) (int64, error) {
	current := r.state.configs[item.ID]
	if current.Version != item.Version {
		return 0, nil
	}
	item.Version++
	r.state.configs[item.ID] = *item
	return 1, nil
}

type stateStructures struct {
	repository.StructureRepository
	state *importState
}

func (r stateStructures) ListForConfig(_ context.Context, _ int64, configID int64) ([]model.Structure, error) {
	return r.state.structures[configID], nil
}
func (r stateStructures) Insert(_ context.Context, item *model.Structure) (int64, error) {
	item.ID = r.state.nextStructureID
	r.state.nextStructureID++
	r.state.structures[item.ConfigID] = append(r.state.structures[item.ConfigID], *item)
	return 1, nil
}

type stateEnums struct {
	repository.ConfigEnumRepository
	state *importState
}

func (r stateEnums) ListForConfig(_ context.Context, _ int64, configID int64) ([]model.ConfigEnum, error) {
	return r.state.enums[configID], nil
}
func (r stateEnums) Insert(_ context.Context, item *model.ConfigEnum) (int64, error) {
	item.ID = r.state.nextEnumID
	r.state.nextEnumID++
	r.state.enums[item.ConfigID] = append(r.state.enums[item.ConfigID], *item)
	return 1, nil
}

type stateSnapshots struct {
	repository.SnapshotRepository
	state *importState
}

func (r stateSnapshots) FindByID(_ context.Context, environmentID, snapshotID int64) (*model.Snapshot, error) {
	r.state.mu.Lock()
	defer r.state.mu.Unlock()
	item, ok := r.state.snapshots[snapshotID]
	if !ok || r.state.snapshotEnv[snapshotID] != environmentID {
		return nil, nil
	}
	return &item, nil
}

func (r stateSnapshots) LockByID(_ context.Context, environmentID, snapshotID int64) (*model.Snapshot, error) {
	item, ok := r.state.snapshots[snapshotID]
	if !ok || r.state.snapshotEnv[snapshotID] != environmentID {
		return nil, nil
	}
	return &item, nil
}

func (r stateSnapshots) Insert(_ context.Context, item *model.Snapshot) (rowsAffected int64, err error) {
	item.ID = r.state.nextSnapshotID
	r.state.nextSnapshotID++

	r.state.snapshots[item.ID] = *item
	r.state.snapshotEnv[item.ID] = r.state.projects[item.ProjectID].EnvironmentID
	return 1, nil
}

func (r stateSnapshots) ClearCurrent(_ context.Context, configID, exceptID, _ int64) (int64, error) {
	for id, item := range r.state.snapshots {
		if item.ConfigID == configID && id != exceptID && item.IsUsing {
			item.IsUsing = false
			r.state.snapshots[id] = item
		}
	}
	return 1, nil
}
func (r stateSnapshots) Update(_ context.Context, item *model.Snapshot) (int64, error) {
	r.state.snapshots[item.ID] = *item
	return 1, nil
}

type statePermissions struct {
	mu     sync.Mutex
	denied map[string]bool
	checks []string
}

func (p *statePermissions) Require(_ context.Context, _ int64, environmentID int64, required ...string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, key := range required {
		p.checks = append(p.checks, fmt.Sprintf("%d:%s", environmentID, key))
		if p.denied[fmt.Sprintf("%d:%s", environmentID, key)] {
			return permission.ErrForbidden
		}
	}
	return nil
}

type stateAudits struct {
	repository.AuditLogRepository
	state *importState
}

func (a stateAudits) Insert(_ context.Context, item *model.AuditLog) (rowsAffected int64, err error) {
	if a.state.failAudit != nil {
		err = a.state.failAudit
		return
	}
	a.state.audits = append(a.state.audits, *item)
	return
}

type importCleanupCall struct {
	projectID, version int64
	key                string
}
type stateCache struct {
	mu    sync.Mutex
	calls []importCleanupCall
}

func (c *stateCache) DeletePublishedConfigVersion(_ context.Context, projectID int64, key string, version int64) error {
	c.mu.Lock()
	c.calls = append(c.calls, importCleanupCall{
		projectID,
		version,
		key,
	})
	c.mu.Unlock()
	return nil
}

func newImporter(t *testing.T, state *importState, permissions *statePermissions, cache *stateCache) *ImportLogic {
	t.Helper()
	store := transactionFunc(state.tx)
	return NewImportLogic(stateImports{state: state}, stateProjects{state: state}, stateConfigs{state: state}, stateStructures{state: state}, stateEnums{state: state}, stateSnapshots{state: state}, permissions, stateAudits{state: state}, store, cache, newContentTestLogger(t))
}

func importRequest() *entity.ImportSnapshotParam {
	return &entity.ImportSnapshotParam{
		Actor:               permission.Actor{UserID: 9},
		SourceEnvironmentID: 1,
		SourceSnapshotID:    12,
		TargetEnvironmentID: 2,
		TargetProjectID:     20,
		Description:         "Imported snapshot",
		Tags:                []commonv1.Snapshot_Tag{commonv1.Snapshot_REUSE},
		IdempotencyKey:      "request-00000001",
		ConflictStrategy:    StrategyFail,
	}
}

func TestImportCreatesMappedTargetAndReplaysOriginalResult(t *testing.T) {
	state := newImportState(t)
	permissions := &statePermissions{denied: map[string]bool{}}
	cache := &stateCache{}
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
	assert.Equal(t, int64(20), decoded.Config.ProjectId)
	assert.NotEqual(t, int64(10), decoded.Config.Id)
	require.Len(t, decoded.Structures, 1)
	require.Len(t, decoded.Enums, 1)
	assert.Equal(t, decoded.Config.Id, decoded.Structures[0].ConfigId)
	assert.Equal(t, decoded.Config.Id, decoded.Enums[0].ConfigId)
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
	logicLayer := newImporter(t, state, &statePermissions{denied: map[string]bool{}}, &stateCache{})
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
	logicLayer := newImporter(t, state, &statePermissions{denied: map[string]bool{}}, &stateCache{})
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
		permissions := &statePermissions{denied: map[string]bool{denied: true}}
		logicLayer := newImporter(t, state, permissions, &stateCache{})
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
	result, err := newImporter(t, state, &statePermissions{denied: map[string]bool{}}, &stateCache{}).Import(context.Background(), request)
	require.NoError(t, err)
	assert.False(t, result.Replayed)
}

func TestReplaceRequiresExplicitTargetAndPreservesTargetKey(t *testing.T) {
	state := newImportState(t)
	state.configs[50] = model.Config{
		Meta: model.Meta{
			ID:      50,
			Version: 3,
		},
		ProjectID:      20,
		Key:            "existingFeature",
		RuntimeVersion: 7,
	}
	request := importRequest()
	request.ConflictStrategy = StrategyReplace
	targetID := int64(50)
	request.TargetConfigID = &targetID
	cache := &stateCache{}
	result, err := newImporter(t, state, &statePermissions{denied: map[string]bool{}}, cache).Import(context.Background(), request)
	require.NoError(t, err)
	decoded, err := entity.DecodeConfigSnapshot(result.Snapshot.Content)
	require.NoError(t, err)
	assert.Equal(t, "existingFeature", decoded.Config.Key)
	assert.Equal(t, uint64(7), decoded.Config.RuntimeVersion)
	state.mu.Lock()
	assert.Equal(t, int64(4), state.configs[50].Version)
	state.mu.Unlock()
	cache.mu.Lock()
	assert.Equal(t, []importCleanupCall{{
		projectID: 50,
		version:   7,
		key:       "existingFeature",
	}}, cache.calls)
	cache.mu.Unlock()

	request.TargetConfigID = nil
	request.IdempotencyKey = "request-00000002"
	_, err = newImporter(t, state, &statePermissions{denied: map[string]bool{}}, &stateCache{}).Import(context.Background(), request)
	assert.ErrorIs(t, err, entity.ErrInvalid)
}

func TestAuditFailureRollsBackBusinessAndIdempotencyRecord(t *testing.T) {
	state := newImportState(t)
	state.failAudit = importErrAudit
	_, err := newImporter(t, state, &statePermissions{denied: map[string]bool{}}, &stateCache{}).Import(context.Background(), importRequest())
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
	_, err := newImporter(t, state, &statePermissions{denied: map[string]bool{}}, &stateCache{}).Import(context.Background(), importRequest())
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
	_, err := newImporter(t, state, &statePermissions{denied: map[string]bool{}}, &stateCache{}).Import(context.Background(), request)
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
	_, err = newImporter(t, state, &statePermissions{denied: map[string]bool{}}, &stateCache{}).Import(context.Background(), importRequest())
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
