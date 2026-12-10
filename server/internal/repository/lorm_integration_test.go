package repository

import (
	"bytes"
	"context"
	"errors"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"
	"github.com/yvvlee/lorm"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	commonv1 "github.com/yvvlee/kirby/server/proto/common"
)

// Real dialects catch joined scopes, nullable writes, RETURNING, and row-count
// semantics that SQL mocks cannot validate. Every case rolls back its fixture.
func TestLormRepositoriesIntegration(t *testing.T) {
	databases := []struct {
		name   string
		driver string
		dsnEnv string
	}{
		{
			name:   "mysql",
			driver: "mysql",
			dsnEnv: "KIRBY_TEST_MYSQL_DSN",
		},
		{
			name:   "postgres",
			driver: "pgx",
			dsnEnv: "KIRBY_TEST_PGSQL_DSN",
		},
	}
	for _, database := range databases {
		t.Run(database.name, func(t *testing.T) {
			runLormIntegrationDatabase(t, database.driver, database.dsnEnv)
		})
	}
}

func runLormIntegrationDatabase(t *testing.T, driver, dsnEnv string) {
	t.Helper()
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		t.Skip("set " + dsnEnv + " to an initialized disposable database")
	}
	// One connection makes any repository that loses the transaction context
	// fail by timeout instead of silently committing outside the fixture.
	engine, err := lorm.NewEngine(driver, dsn, lorm.WithLogger(nil), lorm.WithMaxOpenConns(1))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, engine.Close()) })
	cases := []struct {
		name string
		run  func(*lormIntegrationFixture)
	}{
		{
			name: "sibling_environment",
			run:  verifyLormSiblingEnvironment,
		},
		{
			name: "project_environment",
			run:  verifyLormProjectEnvironment,
		},
		{
			name: "config",
			run:  verifyLormConfig,
		},
		{
			name: "structure",
			run:  verifyLormStructure,
		},
		{
			name: "enum",
			run:  verifyLormEnum,
		},
		{
			name: "snapshot",
			run:  verifyLormSnapshot,
		},
		{
			name: "api_key",
			run:  verifyLormAPIKey,
		},
		{
			name: "insert_timestamps",
			run:  verifyLormInsertTimestamps,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			runLormIntegrationTransaction(t, engine, test.run)
		})
	}
}

type lormIntegrationFixture struct {
	t           *testing.T
	ctx         context.Context
	storage     *infra.DB
	project     *model.Project
	environment *model.Environment
	foreign     *model.Environment
	config      *model.Config
}

func runLormIntegrationTransaction(t *testing.T, engine *lorm.Engine, verify func(*lormIntegrationFixture)) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rollback := errors.New("roll back integration fixture")
	var projectID int64
	err := engine.TX(ctx, func(txCtx context.Context) error {
		fixture := newLormIntegrationFixture(t, txCtx, engine)
		projectID = fixture.project.ID
		verify(fixture)
		return rollback
	})
	require.ErrorIs(t, err, rollback)
	project, err := engine.Query[*model.Project]().ID(projectID).Get(ctx)
	require.NoError(t, err)
	require.Nil(t, project, "fixture must not escape the transaction context")
}

func newLormIntegrationFixture(t *testing.T, ctx context.Context, engine *lorm.Engine) *lormIntegrationFixture {
	t.Helper()
	fixture := &lormIntegrationFixture{
		t:   t,
		ctx: ctx,
		storage: &infra.DB{
			Engine: engine,
		},
	}
	fixture.project, fixture.environment = fixture.createScope()
	_, fixture.foreign = fixture.createScope()
	fixture.config = &model.Config{
		ProjectID:   fixture.project.ID,
		Key:         "settings",
		Description: "initial description",
		IsArray:     true,
		Type:        &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_STRING}},
		Value:       "initial value",
	}
	fixture.config.EnvironmentID = fixture.environment.ID
	_, err := NewConfigRepository(fixture.storage).Insert(ctx, fixture.config)
	require.NoError(t, err)
	requireInsertedMeta(t, fixture.config.Meta)
	return fixture
}

func (f *lormIntegrationFixture) createScope() (*model.Project, *model.Environment) {
	f.t.Helper()
	project := &model.Project{
		Key:         "integration-" + uuid.New().String(),
		Name:        "integration project",
		Description: "initial description",
	}
	_, err := NewProjectRepository(f.storage).Insert(f.ctx, project)
	require.NoError(f.t, err)
	requireInsertedMeta(f.t, project.Meta)
	environment := &model.Environment{
		Enabled:     true,
		ProjectID:   project.ID,
		Key:         "integration-" + uuid.New().String(),
		Name:        "integration environment",
		Description: "initial description",
	}
	_, err = NewEnvironmentRepository(f.storage).Insert(f.ctx, environment)
	require.NoError(f.t, err)
	requireInsertedMeta(f.t, environment.Meta)
	return project, environment
}

func integrationAudit() *model.AuditLog {
	return &model.AuditLog{
		Action:       "integration.test",
		ResourceType: "integration",
		Result:       model.AuditResultSucceeded,
	}
}

func requireInsertedMeta(t *testing.T, meta model.Meta) {
	t.Helper()
	require.Positive(t, meta.ID)
	require.EqualValues(t, 0, meta.Version)
	require.False(t, meta.CreatedAt.IsZero())
	require.False(t, meta.UpdatedAt.IsZero())
}

func verifyLormProjectEnvironment(f *lormIntegrationFixture) {
	projects := NewProjectRepository(f.storage)
	_, err := projects.LockByID(f.ctx, f.environment.ID, f.project.ID)
	require.NoError(f.t, err)
	missing1, err := projects.FindByID(f.ctx, f.foreign.ID, f.project.ID)
	require.NoError(f.t, err)
	require.Nil(f.t, missing1)
	page, err := projects.List(f.ctx, f.environment.ID, "", PageRequest{})
	require.NoError(f.t, err)
	require.EqualValues(f.t, 1, page.Total)
	require.Len(f.t, page.Items, 1)
	f.project.Description = ""
	_, err = projects.Update(f.ctx, f.project)
	require.NoError(f.t, err)
	project, err := projects.FindByID(f.ctx, f.environment.ID, f.project.ID)
	require.NoError(f.t, err)
	require.WithinDuration(f.t, f.project.CreatedAt, project.CreatedAt, time.Microsecond)
	require.WithinDuration(f.t, time.Now(), project.UpdatedAt, time.Second)
	require.Empty(f.t, project.Description)
	require.EqualValues(f.t, 1, project.Version)
	environments := NewEnvironmentRepository(f.storage)
	f.environment.Description = ""
	f.environment.Enabled = false
	_, err = environments.Update(f.ctx, f.environment)
	require.NoError(f.t, err)
	environment, err := environments.Get(f.ctx, f.environment.ID)
	require.NoError(f.t, err)
	require.Empty(f.t, environment.Description)
	require.False(f.t, environment.Enabled)
	require.EqualValues(f.t, 1, environment.Version)
}

func verifyLormConfig(f *lormIntegrationFixture) {
	repository := NewConfigRepository(f.storage)
	_, err := repository.LockByID(f.ctx, f.environment.ID, f.config.ID)
	require.NoError(f.t, err)
	missing2, err := repository.FindByID(f.ctx, f.foreign.ID, f.config.ID)
	require.NoError(f.t, err)
	require.Nil(f.t, missing2)
	update := *f.config
	update.Type = &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_STRING}}
	update.Description = ""
	update.IsArray = false
	stale := update
	_, err = repository.Update(f.ctx, &update)
	require.NoError(f.t, err)
	affected, err := repository.Update(f.ctx, &stale)
	require.NoError(f.t, err)
	require.Zero(f.t, affected)
	config, err := repository.FindByID(f.ctx, f.environment.ID, f.config.ID)
	require.NoError(f.t, err)
	require.False(f.t, config.IsArray)
	require.Empty(f.t, config.Description)
	require.EqualValues(f.t, 1, config.Version)
	config.Value = ""
	_, err = repository.Update(f.ctx, config)
	require.NoError(f.t, err)
	config, err = repository.FindByID(f.ctx, f.environment.ID, config.ID)
	require.NoError(f.t, err)
	require.Empty(f.t, config.Value)
	require.EqualValues(f.t, 2, config.Version)
	_, err = repository.Delete(f.ctx, config.ID)
	require.NoError(f.t, err)
	missing3, err := repository.FindByID(f.ctx, f.environment.ID, config.ID)
	require.NoError(f.t, err)
	require.Nil(f.t, missing3)
	replacement := &model.Config{
		EnvironmentID: f.environment.ID,
		ProjectID:     f.project.ID,
		Key:           f.config.Key,
		Type:          &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_STRING}},
	}
	_, err = repository.Insert(f.ctx, replacement)
	require.NoError(f.t, err)
	require.NotEqual(f.t, config.ID, replacement.ID)
	require.EqualValues(f.t, 0, replacement.Version)
	structures, err := NewStructureRepository(f.storage).ListForConfig(f.ctx, f.environment.ID, config.ID)
	require.NoError(f.t, err)
	require.Empty(f.t, structures)
	enums, err := NewConfigEnumRepository(f.storage).ListForConfig(f.ctx, f.environment.ID, config.ID)
	require.NoError(f.t, err)
	require.Empty(f.t, enums)
	page, err := repository.List(f.ctx, f.environment.ID, ConfigFilter{
		ProjectID: &f.project.ID,
	}, PageRequest{})
	require.NoError(f.t, err)
	require.EqualValues(f.t, 1, page.Total)
}

func (f *lormIntegrationFixture) createStructure() *model.Structure {
	item := &model.Structure{
		ConfigID:    f.config.ID,
		Key:         "structure",
		Name:        "Structure",
		Description: "initial description",
		Fields: []*commonv1.Field{
			{
				Key:  "field",
				Name: "field",
			},
		},
	}
	_, err := NewStructureRepository(f.storage).Insert(f.ctx, item)
	require.NoError(f.t, err)
	requireInsertedMeta(f.t, item.Meta)
	return item
}

func verifyLormStructure(f *lormIntegrationFixture) {
	repository := NewStructureRepository(f.storage)
	item := f.createStructure()
	item.Name = ""
	item.Description = ""
	item.Fields = []*commonv1.Field{}
	_, err := repository.Update(f.ctx, item)
	require.NoError(f.t, err)
	updated, err := repository.Get(f.ctx, item.ID)
	require.NoError(f.t, err)
	require.Empty(f.t, updated.Name)
	require.Empty(f.t, updated.Description)
	require.Empty(f.t, updated.Fields)
	require.EqualValues(f.t, 1, updated.Version)
	_, err = repository.Delete(f.ctx, item.ID)
	require.NoError(f.t, err)
	deleted, err := repository.Get(f.ctx, item.ID)
	require.NoError(f.t, err)
	require.Nil(f.t, deleted)
	replacement := &model.Structure{
		ConfigID: f.config.ID,
		Key:      item.Key,
		Fields:   []*commonv1.Field{},
	}
	_, err = repository.Insert(f.ctx, replacement)
	require.NoError(f.t, err)
	require.NotEqual(f.t, item.ID, replacement.ID)
	require.EqualValues(f.t, 0, replacement.Version)
	page, err := repository.List(f.ctx, f.environment.ID, StructureFilter{
		ProjectID: f.project.ID,
		ConfigID:  f.config.ID,
	}, PageRequest{})
	require.NoError(f.t, err)
	require.EqualValues(f.t, 1, page.Total)
	require.Len(f.t, page.Items, 1)
	require.Equal(f.t, replacement.ID, page.Items[0].ID)
	require.EqualValues(f.t, 0, page.Items[0].Version)
}

func (f *lormIntegrationFixture) createEnum() *model.ConfigEnum {
	item := &model.ConfigEnum{
		ConfigID:    f.config.ID,
		Key:         "enum",
		Name:        "Enum",
		Description: "initial description",
		Values: []*commonv1.SelectOption{
			{
				Label: "initial",
				Value: "INITIAL",
			},
		},
	}
	_, err := NewConfigEnumRepository(f.storage).Insert(f.ctx, item)
	require.NoError(f.t, err)
	requireInsertedMeta(f.t, item.Meta)
	return item
}

func verifyLormEnum(f *lormIntegrationFixture) {
	repository := NewConfigEnumRepository(f.storage)
	item := f.createEnum()
	item.Name = ""
	item.Description = ""
	item.Values = []*commonv1.SelectOption{}
	_, err := repository.Update(f.ctx, item)
	require.NoError(f.t, err)
	updated, err := repository.Get(f.ctx, item.ID)
	require.NoError(f.t, err)
	require.Empty(f.t, updated.Name)
	require.Empty(f.t, updated.Description)
	require.Empty(f.t, updated.Values)
	require.EqualValues(f.t, 1, updated.Version)
	_, err = repository.Delete(f.ctx, item.ID)
	require.NoError(f.t, err)
	deleted, err := repository.Get(f.ctx, item.ID)
	require.NoError(f.t, err)
	require.Nil(f.t, deleted)
	replacement := &model.ConfigEnum{
		ConfigID: f.config.ID,
		Key:      item.Key,
		Values:   []*commonv1.SelectOption{},
	}
	_, err = repository.Insert(f.ctx, replacement)
	require.NoError(f.t, err)
	require.NotEqual(f.t, item.ID, replacement.ID)
	require.EqualValues(f.t, 0, replacement.Version)
	page, err := repository.List(f.ctx, f.environment.ID, ConfigEnumFilter{
		ProjectID: f.project.ID,
		ConfigID:  f.config.ID,
	}, PageRequest{})
	require.NoError(f.t, err)
	require.EqualValues(f.t, 1, page.Total)
	require.Len(f.t, page.Items, 1)
	require.Equal(f.t, replacement.ID, page.Items[0].ID)
	require.EqualValues(f.t, 0, page.Items[0].Version)
}

func (f *lormIntegrationFixture) createSnapshot() *model.Snapshot {
	item := &model.Snapshot{
		Status:    commonv1.Snapshot_UNRELEASED,
		ProjectID: f.project.ID,
		ConfigID:  f.config.ID,
		ConfigKey: f.config.Key,
		Content:   "{}",
		Tags:      []commonv1.Snapshot_Tag{},
	}
	_, err := NewSnapshotRepository(f.storage).Insert(f.ctx, item)
	require.NoError(f.t, err)
	requireInsertedMeta(f.t, item.Meta)
	return item
}

func verifyLormSnapshot(f *lormIntegrationFixture) {
	repository := NewSnapshotRepository(f.storage)
	first := f.createSnapshot()
	second := f.createSnapshot()
	_, err := repository.LockByID(f.ctx, f.environment.ID, first.ID)
	require.NoError(f.t, err)
	missing4, err := repository.FindByID(f.ctx, f.foreign.ID, first.ID)
	require.NoError(f.t, err)
	require.Nil(f.t, missing4)
	first.IsUsing = true
	_, err = repository.Update(f.ctx, first)
	require.NoError(f.t, err)
	_, err = repository.ClearCurrent(f.ctx, f.config.ID, second.ID, 0)
	require.NoError(f.t, err)
	second.IsUsing = true
	_, err = repository.Update(f.ctx, second)
	require.NoError(f.t, err)
	previous, err := repository.FindByID(f.ctx, f.environment.ID, first.ID)
	require.NoError(f.t, err)
	require.False(f.t, previous.IsUsing)
	require.EqualValues(f.t, 2, previous.Version)
	require.Nil(f.t, previous.PublishedAt)
	require.Nil(f.t, previous.PublishedBy)
	current, err := repository.FindCurrentForConfig(f.ctx, f.environment.ID, f.config.ID)
	require.NoError(f.t, err)
	require.Equal(f.t, second.ID, current.ID)
	require.EqualValues(f.t, 1, current.Version)
	verifyLormPublicationTimes(f, current)
	_, err = repository.Delete(f.ctx, first.ID)
	require.NoError(f.t, err)
	missing5, err := repository.FindByID(f.ctx, f.environment.ID, first.ID)
	require.NoError(f.t, err)
	require.Nil(f.t, missing5)
	page, err := repository.List(f.ctx, f.environment.ID, SnapshotFilter{
		ProjectID: f.project.ID,
		ConfigID:  f.config.ID,
	}, PageRequest{})
	require.NoError(f.t, err)
	require.EqualValues(f.t, 1, page.Total)
}

func verifyLormPublicationTimes(f *lormIntegrationFixture, snapshot *model.Snapshot) {
	snapshots := NewSnapshotRepository(f.storage)
	changedAt := time.Now().UTC()
	oldVersion := snapshot.Version
	snapshot.Status = commonv1.Snapshot_RELEASED
	snapshot.PublishedAt = &changedAt
	_, err := snapshots.Update(f.ctx, snapshot)
	require.NoError(f.t, err)
	released, err := snapshots.FindByID(f.ctx, f.environment.ID, snapshot.ID)
	require.NoError(f.t, err)
	require.WithinDuration(f.t, changedAt, *released.PublishedAt, time.Microsecond)
	require.Equal(f.t, oldVersion+1, released.Version)
	released.Status = commonv1.Snapshot_UNRELEASED
	released.PublishedAt = nil
	released.PublishedBy = nil
	_, err = snapshots.Update(f.ctx, released)
	require.NoError(f.t, err)
	unreleased, err := snapshots.FindByID(f.ctx, f.environment.ID, snapshot.ID)
	require.NoError(f.t, err)
	require.Nil(f.t, unreleased.PublishedAt)
	require.Nil(f.t, unreleased.PublishedBy)
	require.Equal(f.t, oldVersion+2, unreleased.Version)
	verifyLormRuntimeVersionTime(f)
}

func verifyLormRuntimeVersionTime(f *lormIntegrationFixture) {
	fields := model.Config_Cols()
	previous := time.Date(2024, time.January, 2, 3, 4, 5, 0, time.UTC)
	_, err := f.storage.Update[*model.Config]().ID(f.config.ID).
		Set(fields.UpdatedAt(), previous).Exec(f.ctx)
	require.NoError(f.t, err)
	_, err = NewConfigRepository(f.storage).IncrementRuntimeVersion(f.ctx, f.environment.ID, f.config.ID)
	require.NoError(f.t, err)
	updated, err := NewConfigRepository(f.storage).FindByID(f.ctx, f.environment.ID, f.config.ID)
	require.NoError(f.t, err)
	require.Equal(f.t, f.config.RuntimeVersion+1, updated.RuntimeVersion)
	require.Equal(f.t, f.config.Version, updated.Version)
	require.WithinDuration(f.t, time.Now(), updated.UpdatedAt, time.Second)
}

func verifyLormAPIKey(f *lormIntegrationFixture) {
	repository := NewProjectAPIKeyRepository(f.storage)
	key := &model.ProjectAPIKey{
		EnvironmentID: f.environment.ID,
		ProjectID:     f.project.ID,
		Name:          "integration credential",
		SecretHash:    bytes.Repeat([]byte{1}, 32),
		SecretSuffix:  "1234",
	}
	_, err := repository.Insert(f.ctx, key)
	require.NoError(f.t, err)
	require.Positive(f.t, key.ID)
	require.False(f.t, key.CreatedAt.IsZero())
	keys, err := repository.List(f.ctx, f.environment.ID, f.project.ID)
	require.NoError(f.t, err)
	require.Len(f.t, keys, 1)
	_, err = repository.LockByID(f.ctx, f.environment.ID, f.project.ID, key.ID)
	require.NoError(f.t, err)
	missing6, err := repository.FindByID(f.ctx, f.foreign.ID, f.project.ID, key.ID)
	require.NoError(f.t, err)
	require.Nil(f.t, missing6)
	usedAt := time.Now().In(time.FixedZone("integration UTC+8", 8*60*60))
	_, err = repository.MarkUsed(f.ctx, key.SecretHash, usedAt)
	require.NoError(f.t, err)
	used, err := repository.FindByID(f.ctx, f.environment.ID, f.project.ID, key.ID)
	require.NoError(f.t, err)
	require.NotNil(f.t, used.LastUsedAt)
	require.WithinDuration(f.t, usedAt, *used.LastUsedAt, time.Microsecond)
	require.WithinDuration(f.t, usedAt, used.UpdatedAt, time.Microsecond)
	replacement := *used
	replacement.SecretHash = bytes.Repeat([]byte{2}, 32)
	replacement.SecretSuffix = "5678"
	replacement.LastUsedAt = nil
	_, err = repository.Update(f.ctx, &replacement)
	require.NoError(f.t, err)
	rotated, err := repository.FindByID(f.ctx, f.environment.ID, f.project.ID, key.ID)
	require.NoError(f.t, err)
	require.Equal(f.t, replacement.SecretHash, rotated.SecretHash)
	require.Nil(f.t, rotated.LastUsedAt)
	revokedAt := time.Now().UTC()
	rotated.RevokedAt = &revokedAt
	_, err = repository.Update(f.ctx, rotated)
	require.NoError(f.t, err)
	revoked, err := repository.FindByID(f.ctx, f.environment.ID, f.project.ID, key.ID)
	require.NoError(f.t, err)
	require.WithinDuration(f.t, revokedAt, *revoked.RevokedAt, time.Microsecond)

}

func verifyLormInsertTimestamps(f *lormIntegrationFixture) {
	zone := time.FixedZone("integration UTC+8", 8*60*60)
	createdAt := time.Date(2024, time.June, 3, 17, 21, 19, 123000, zone)
	updatedAt := createdAt.Add(time.Hour)
	project := &model.Project{
		Meta: model.Meta{
			CreatedAt: createdAt,
			UpdatedAt: updatedAt,
		},
		Key:  "timestamp-" + uuid.New().String(),
		Name: "timestamp project",
	}
	projects := NewProjectRepository(f.storage)
	_, err := projects.Insert(f.ctx, project)
	require.NoError(f.t, err)
	loadedProject, err := projects.FindByID(f.ctx, 0, project.ID)
	require.NoError(f.t, err)
	require.WithinDuration(f.t, createdAt, loadedProject.CreatedAt, time.Microsecond)
	require.WithinDuration(f.t, updatedAt, loadedProject.UpdatedAt, time.Microsecond)
	key := &model.ProjectAPIKey{
		EnvironmentID: f.environment.ID,
		ProjectID:     f.project.ID,
		RecordMeta: model.RecordMeta{
			CreatedAt: createdAt,
			UpdatedAt: updatedAt,
		},
		Name:         "timestamp credential",
		SecretHash:   bytes.Repeat([]byte{3}, 32),
		SecretSuffix: "9012",
	}
	keys := NewProjectAPIKeyRepository(f.storage)
	_, err = keys.Insert(f.ctx, key)
	require.NoError(f.t, err)
	loadedKey, err := keys.FindByID(f.ctx, f.environment.ID, f.project.ID, key.ID)
	require.NoError(f.t, err)
	require.WithinDuration(f.t, createdAt, loadedKey.CreatedAt, time.Microsecond)
	require.WithinDuration(f.t, updatedAt, loadedKey.UpdatedAt, time.Microsecond)
	record := &model.ImportRecord{
		WorkflowMeta: model.WorkflowMeta{
			CreatedAt: createdAt,
			UpdatedAt: updatedAt,
		},
		SourceEnvironmentID: f.foreign.ID,
		TargetEnvironmentID: f.environment.ID,
		TargetProjectID:     f.project.ID,
		IdempotencyKey:      uuid.New().String(),
		RequestHash:         bytes.Repeat([]byte{4}, 32),
		Status:              model.ImportStatusPending,
	}
	rows, err := NewImportRecordRepository(f.storage).Insert(f.ctx, record)
	require.NoError(f.t, err)
	require.EqualValues(f.t, 1, rows)
	loadedRecord, err := f.storage.Repository[*model.ImportRecord]().Get(f.ctx, record.ID)
	require.NoError(f.t, err)
	require.WithinDuration(f.t, createdAt, loadedRecord.CreatedAt, time.Microsecond)
	require.WithinDuration(f.t, updatedAt, loadedRecord.UpdatedAt, time.Microsecond)
}

func verifyLormSiblingEnvironment(f *lormIntegrationFixture) {
	sibling := &model.Environment{
		ProjectID: f.project.ID,
		Key:       "sibling",
		Name:      "Sibling",
		Enabled:   true,
	}
	_, err := NewEnvironmentRepository(f.storage).Insert(f.ctx, sibling)
	require.NoError(f.t, err)
	configs := NewConfigRepository(f.storage)
	missing7, err := configs.FindByID(f.ctx, sibling.ID, f.config.ID)
	require.NoError(f.t, err)
	require.Nil(f.t, missing7)
	other := &model.Config{
		EnvironmentID: sibling.ID,
		ProjectID:     f.project.ID,
		Key:           f.config.Key,
		Value:         "sibling value",
		Type:          &commonv1.Field_Type{},
	}
	_, err = configs.Insert(f.ctx, other)
	require.NoError(f.t, err)
	require.NotEqual(f.t, f.config.ID, other.ID)
	snapshot := f.createSnapshot()
	missing8, err := NewSnapshotRepository(f.storage).FindByID(f.ctx, sibling.ID, snapshot.ID)
	require.NoError(f.t, err)
	require.Nil(f.t, missing8)
	keys := NewProjectAPIKeyRepository(f.storage)
	key := &model.ProjectAPIKey{
		EnvironmentID: f.environment.ID,
		ProjectID:     f.project.ID,
		Name:          "isolated",
		SecretHash:    make([]byte, 32),
		SecretSuffix:  "test",
	}
	_, err = keys.Insert(f.ctx, key)
	require.NoError(f.t, err)
	missing9, err := keys.FindByID(f.ctx, sibling.ID, f.project.ID, key.ID)
	require.NoError(f.t, err)
	require.Nil(f.t, missing9)
	listed, err := keys.List(f.ctx, sibling.ID, f.project.ID)
	require.NoError(f.t, err)
	require.Empty(f.t, listed)
	selected, err := NewConfigRepository(f.storage).FindRuntimeConfig(f.ctx, sibling.ID, f.project.ID, other.Key)
	require.NoError(f.t, err)
	require.Equal(f.t, other.ID, selected.ID)
	locked, err := keys.LockByID(f.ctx, sibling.ID, f.project.ID, key.ID)
	require.NoError(f.t, err)
	require.Nil(f.t, locked)
	_, err = NewProjectRepository(f.storage).FindRuntimeProject(f.ctx, sibling.ID, f.project.ID)
	require.NoError(f.t, err)
	sibling.Enabled = false
	_, err = NewEnvironmentRepository(f.storage).Update(f.ctx, sibling)
	require.NoError(f.t, err)
	missing10, err := NewProjectRepository(f.storage).FindRuntimeProject(f.ctx, sibling.ID, f.project.ID)
	require.NoError(f.t, err)
	require.Nil(f.t, missing10)
}
