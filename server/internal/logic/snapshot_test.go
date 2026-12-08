package logic

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	commonv1 "github.com/yvvlee/kirby/server/api/common"
	"github.com/yvvlee/kirby/server/internal/converter"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/permission/mock_permission"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
)

func TestCreateRejectsInvalidDraftThenSucceedsAfterValueRepair(t *testing.T) {
	typeJSON, err := converter.EncodeFieldType(&commonv1.Field_Type{Kind: &commonv1.Field_Type_StructureKey{StructureKey: "User"}})
	require.NoError(t, err)
	fieldsJSON, err := converter.EncodeFields([]*commonv1.Field{
		{
			Key:  "name",
			Name: "Name",
			Type: &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_STRING}},
		},
		{
			Key:  "age",
			Name: "Age",
			Type: &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_INT}},
		},
	})
	require.NoError(t, err)
	order := make([]string, 0)
	configs := &snapshotConfigRepositoryFixture{
		order: &order,
		item: &model.Config{
			Meta: model.Meta{
				ID:      7,
				Version: 2,
			},
			ProjectID: 3,
			Key:       "user",
			TypeJSON:  typeJSON,
			Value:     `{"name":"Ada"}`,
		},
	}
	structures := &snapshotStructureRepositoryFixture{
		order: &order,
		items: []model.Structure{
			{
				Meta: model.Meta{
					ID:      8,
					Version: 1,
				},
				ConfigID:   7,
				Key:        "User",
				Name:       "User",
				FieldsJSON: fieldsJSON,
			},
		},
	}
	snapshots := &snapshotRepositoryFixture{order: &order}
	audits := &snapshotAuditRepositoryFixture{order: &order}

	container := wireTestContainer(t)

	configs.configure(t, container.SnapshotLogic.configs.(*mock_repository.MockConfigRepository))
	structures.configure(t, container.SnapshotLogic.structures.(*mock_repository.MockStructureRepository))
	(&snapshotEnumRepositoryFixture{order: &order}).configure(t, container.SnapshotLogic.enums.(*mock_repository.MockConfigEnumRepository))
	snapshots.configure(t, container.SnapshotLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	(&snapshotAuthorizerFixture{}).configure(t, container.SnapshotLogic.permissions.(*mock_permission.MockAuthorizer))
	audits.configure(t, container.SnapshotLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectDirectTransactions()
	logicLayer := container.SnapshotLogic

	_, err = logicLayer.Create(context.Background(), &entity.CreateSnapshotParam{
		Actor: permission.Actor{
			UserID:    9,
			RequestID: "request-1",
		},
		EnvironmentID: 1,
		ProjectID:     3,
		ConfigID:      7,
		Description:   "first snapshot",
		Tags:          nil,
	})
	assert.ErrorIs(t, err, entity.ErrInvalid)
	assert.False(t, snapshots.created, "invalid data must never enter a snapshot")

	configs.item.Value = `{"name":"Ada","age":42}`
	order = order[:0]
	created, err := logicLayer.Create(context.Background(), &entity.CreateSnapshotParam{
		Actor: permission.Actor{
			UserID:    9,
			RequestID: "request-1",
		},
		EnvironmentID: 1,
		ProjectID:     3,
		ConfigID:      7,
		Description:   "first snapshot",
		Tags:          []commonv1.Snapshot_Tag{commonv1.Snapshot_REVIEW},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(11), created.Id)
	assert.Equal(t, []string{"config.lock", "structure.lock", "enum.lock", "snapshot.create", "snapshot.current", "audit", "snapshot.find"}, order)
	decoded, err := entity.DecodeConfigSnapshot(created.Content)
	require.NoError(t, err)
	assert.Equal(t, configs.item.Value, decoded.Config.Value)
	require.NotNil(t, audits.last.EnvironmentID)
	assert.Equal(t, int64(1), *audits.last.EnvironmentID)
	assert.Nil(t, audits.last.DetailsJSON, "audit details must not copy raw config content")
}

func TestLoadRejectsSnapshotFromDifferentConfigBeforeWriting(t *testing.T) {
	order := make([]string, 0)
	snapshots := &snapshotRepositoryFixture{
		order: &order,
		item: &model.Snapshot{
			Meta: model.Meta{
				ID:      11,
				Version: 1,
			},
			ProjectID: 3,
			ConfigID:  99,
			Status:    model.SnapshotStatusUnreleased,
			TagsJSON:  "[]",
		},
	}
	configs := &snapshotConfigRepositoryFixture{
		order: &order,
		item: &model.Config{
			Meta: model.Meta{
				ID:      7,
				Version: 1,
			},
			ProjectID: 3,
		},
	}

	container := wireTestContainer(t)

	configs.configure(t, container.SnapshotLogic.configs.(*mock_repository.MockConfigRepository))
	(&snapshotStructureRepositoryFixture{order: &order}).configure(t, container.SnapshotLogic.structures.(*mock_repository.MockStructureRepository))
	(&snapshotEnumRepositoryFixture{order: &order}).configure(t, container.SnapshotLogic.enums.(*mock_repository.MockConfigEnumRepository))
	snapshots.configure(t, container.SnapshotLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	(&snapshotAuthorizerFixture{}).configure(t, container.SnapshotLogic.permissions.(*mock_permission.MockAuthorizer))
	(&snapshotAuditRepositoryFixture{order: &order}).configure(t, container.SnapshotLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectDirectTransactions()
	logicLayer := container.SnapshotLogic

	_, err := logicLayer.Load(context.Background(), &entity.LoadSnapshotParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 1,
		ConfigID:      7,
		SnapshotID:    11,
	})
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.Equal(t, []string{"snapshot.find"}, order)
}

func TestWriteOnlyRoleCannotLoadSnapshotContent(t *testing.T) {
	order := make([]string, 0)

	container := wireTestContainer(t)

	(&snapshotConfigRepositoryFixture{order: &order}).configure(t, container.SnapshotLogic.configs.(*mock_repository.MockConfigRepository))
	(&snapshotStructureRepositoryFixture{order: &order}).configure(t, container.SnapshotLogic.structures.(*mock_repository.MockStructureRepository))
	(&snapshotEnumRepositoryFixture{order: &order}).configure(t, container.SnapshotLogic.enums.(*mock_repository.MockConfigEnumRepository))
	(&snapshotRepositoryFixture{order: &order}).configure(t, container.SnapshotLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	(&snapshotWriteOnlyAuthorizerFixture{}).configure(t, container.SnapshotLogic.permissions.(*mock_permission.MockAuthorizer))
	(&snapshotAuditRepositoryFixture{order: &order}).configure(t, container.SnapshotLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectDirectTransactions()
	logicLayer := container.SnapshotLogic

	_, err := logicLayer.Load(context.Background(), &entity.LoadSnapshotParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 1,
		ConfigID:      7,
		SnapshotID:    11,
	})
	assert.ErrorIs(t, err, permission.ErrForbidden)
	assert.Empty(t, order)
}

func TestDeleteRejectsCurrentSnapshot(t *testing.T) {
	order := make([]string, 0)
	item := &model.Snapshot{
		Meta: model.Meta{
			ID:      11,
			Version: 1,
		},
		ProjectID: 3,
		ConfigID:  7,
		Status:    model.SnapshotStatusUnreleased,
		IsUsing:   true,
		TagsJSON:  "[]",
	}

	container := wireTestContainer(t)

	(&snapshotConfigRepositoryFixture{
		order: &order,
		item: &model.Config{
			Meta:      model.Meta{ID: 7},
			ProjectID: 3,
		},
	}).configure(t, container.SnapshotLogic.configs.(*mock_repository.MockConfigRepository))
	(&snapshotStructureRepositoryFixture{order: &order}).configure(t, container.SnapshotLogic.structures.(*mock_repository.MockStructureRepository))
	(&snapshotEnumRepositoryFixture{order: &order}).configure(t, container.SnapshotLogic.enums.(*mock_repository.MockConfigEnumRepository))
	(&snapshotRepositoryFixture{
		order: &order,
		item:  item,
	}).configure(t, container.SnapshotLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	(&snapshotAuthorizerFixture{}).configure(t, container.SnapshotLogic.permissions.(*mock_permission.MockAuthorizer))
	(&snapshotAuditRepositoryFixture{order: &order}).configure(t, container.SnapshotLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectDirectTransactions()
	logicLayer := container.SnapshotLogic

	err := logicLayer.Delete(context.Background(), permission.Actor{UserID: 9}, 1, 11)
	assert.ErrorIs(t, err, entity.ErrConflict)
	assert.Equal(t, []string{"snapshot.find", "config.lock", "snapshot.lock"}, order)
}

func TestLoadAutoSavesValidDraftWhenCurrentSnapshotIsMissing(t *testing.T) {
	typeJSON, err := converter.EncodeFieldType(&commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_STRING}})
	require.NoError(t, err)
	currentConfig := &model.Config{
		Meta: model.Meta{
			ID:      7,
			Version: 2,
		},
		ProjectID: 3,
		Key:       "message",
		TypeJSON:  typeJSON,
		Value:     `"draft"`,
	}
	targetContent, err := entity.EncodeConfigSnapshot(&entity.ConfigSnapshot{
		Config: &commonv1.Config{
			Id:        7,
			ProjectID: 3,
			Key:       "message",
			Type:      &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_STRING}},
			Value:     `"old"`,
		},
		Tree: &commonv1.TreeNode{
			Value: &commonv1.Field{
				Key:  "message",
				Name: "配置值",
				Type: &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_STRING}},
			},
		},
	})
	require.NoError(t, err)
	order := make([]string, 0)
	snapshots := &snapshotRepositoryFixture{
		order: &order,
		item: &model.Snapshot{
			Meta: model.Meta{
				ID:      11,
				Version: 1,
			},
			ProjectID: 3,
			ConfigID:  7,
			ConfigKey: "message",
			Content:   targetContent,
			Status:    model.SnapshotStatusUnreleased,
			TagsJSON:  "[]",
		},
	}
	audits := &snapshotAuditRepositoryFixture{order: &order}

	container := wireTestContainer(t)

	(&snapshotConfigRepositoryFixture{
		order: &order,
		item:  currentConfig,
	}).configure(t, container.SnapshotLogic.configs.(*mock_repository.MockConfigRepository))
	(&snapshotStructureRepositoryFixture{order: &order}).configure(t, container.SnapshotLogic.structures.(*mock_repository.MockStructureRepository))
	(&snapshotEnumRepositoryFixture{order: &order}).configure(t, container.SnapshotLogic.enums.(*mock_repository.MockConfigEnumRepository))
	snapshots.configure(t, container.SnapshotLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	(&snapshotAuthorizerFixture{}).configure(t, container.SnapshotLogic.permissions.(*mock_permission.MockAuthorizer))
	audits.configure(t, container.SnapshotLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectDirectTransactions()
	logicLayer := container.SnapshotLogic

	_, err = logicLayer.Load(context.Background(), &entity.LoadSnapshotParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 1,
		ConfigID:      7,
		SnapshotID:    11,
	})
	require.NoError(t, err)
	require.Len(t, snapshots.createdItems, 1)
	autoSaved, err := entity.DecodeConfigSnapshot(snapshots.createdItems[0].Content)
	require.NoError(t, err)
	assert.Equal(t, `"draft"`, autoSaved.Config.Value)
	require.Len(t, audits.items, 2)
	assert.Equal(t, "snapshot.autosave", audits.items[0].Action)
	assert.Equal(t, "snapshot.load", audits.items[1].Action)
	assert.Nil(t, audits.items[0].DetailsJSON)
}

type snapshotAuthorizerFixture struct {
	*mock_permission.MockAuthorizer
}

type snapshotWriteOnlyAuthorizerFixture struct {
	*mock_permission.MockAuthorizer
}

type snapshotAuditRepositoryFixture struct {
	*mock_repository.MockAuditLogRepository

	order *[]string
	last  *model.AuditLog
	items []*model.AuditLog
}

type snapshotConfigRepositoryFixture struct {
	*mock_repository.MockConfigRepository

	order *[]string
	item  *model.Config
}

type snapshotStructureRepositoryFixture struct {
	*mock_repository.MockStructureRepository

	order *[]string
	items []model.Structure
}

type snapshotEnumRepositoryFixture struct {
	*mock_repository.MockConfigEnumRepository

	order *[]string
	items []model.ConfigEnum
}

type snapshotRepositoryFixture struct {
	*mock_repository.MockSnapshotRepository

	order        *[]string
	item         *model.Snapshot
	current      *model.Snapshot
	created      bool
	createdItems []*model.Snapshot
}

func (state *snapshotEnumRepositoryFixture) configure(t *testing.T, m *mock_repository.MockConfigEnumRepository) {
	t.Helper()

	state.MockConfigEnumRepository = m
	m.EXPECT().ListForConfig(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) ([]model.ConfigEnum, error) {
		*state.order = append(*state.order, "enum.lock")
		return state.items, nil
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.ConfigEnum) (int64, error) {
		*state.order = append(*state.order, "enum.update")
		item.Version++
		return 1, nil
	}).AnyTimes()
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _ *model.ConfigEnum) (int64, error) {
		*state.order = append(*state.order, "enum.insert")
		return 1, nil
	}).AnyTimes()
	m.EXPECT().Delete(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (int64, error) {
		*state.order = append(*state.order, "enum.delete")
		return 1, nil
	}).AnyTimes()
}
func (state *snapshotWriteOnlyAuthorizerFixture) configure(t *testing.T, m *mock_permission.MockAuthorizer) {
	t.Helper()

	state.MockAuthorizer = m
	m.EXPECT().Require(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		_, _ int64,
		required ...string,
	) error {
		allowed := map[string]struct{}{
			permission.SnapshotWrite: {}, permission.ConfigWrite: {}, permission.StructureWrite: {}, permission.EnumWrite: {},
		}
		for _, key := range required {
			if _, ok := allowed[key]; !ok {
				return permission.ErrForbidden
			}
		}
		return nil
	}).AnyTimes()
}
func (state *snapshotAuthorizerFixture) configure(t *testing.T, m *mock_permission.MockAuthorizer) {
	t.Helper()

	state.MockAuthorizer = m
	m.EXPECT().Require(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64, ...string) error {
		return nil
	}).AnyTimes()
}
func (state *snapshotAuditRepositoryFixture) configure(t *testing.T, m *mock_repository.MockAuditLogRepository) {
	t.Helper()

	state.MockAuditLogRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.AuditLog) (rowsAffected int64, err error) {
		*state.order = append(*state.order, "audit")
		state.last = item
		state.items = append(state.items, item)
		return
	}).AnyTimes()
}
func (state *snapshotStructureRepositoryFixture) configure(t *testing.T, m *mock_repository.MockStructureRepository) {
	t.Helper()

	state.MockStructureRepository = m
	m.EXPECT().ListForConfig(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) ([]model.Structure, error) {
		*state.order = append(*state.order, "structure.lock")
		return state.items, nil
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.Structure) (int64, error) {
		*state.order = append(*state.order, "structure.update")
		item.Version++
		return 1, nil
	}).AnyTimes()
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, _ *model.Structure) (int64, error) {
		*state.order = append(*state.order, "structure.insert")
		return 1, nil
	}).AnyTimes()
	m.EXPECT().Delete(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (int64, error) {
		*state.order = append(*state.order, "structure.delete")
		return 1, nil
	}).AnyTimes()
}
func (state *snapshotRepositoryFixture) configure(t *testing.T, m *mock_repository.MockSnapshotRepository) {
	t.Helper()

	state.MockSnapshotRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.Snapshot) (rowsAffected int64, err error) {
		*state.order = append(*state.order, "snapshot.create")
		state.created = true
		item.ID = int64(11 + len(state.createdItems))
		if state.item != nil {
			item.ID = int64(100 + len(state.createdItems))
		}
		item.Version, item.Status = 0, model.SnapshotStatusUnreleased
		state.createdItems = append(state.createdItems, item)
		if state.item == nil {
			state.item = item
		}
		return 1, nil
	}).AnyTimes()
	m.EXPECT().FindByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) (*model.Snapshot, error) {
		*state.order = append(*state.order, "snapshot.find")
		if state.item == nil {
			return nil, nil
		}
		clone := *state.item
		return &clone, nil
	}).AnyTimes()
	m.EXPECT().List(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		context.Context,
		int64,
		repository.SnapshotFilter,
		repository.PageRequest,
	) (repository.PageResult[model.Snapshot], error) {
		return repository.PageResult[model.Snapshot]{}, nil
	}).AnyTimes()
	m.EXPECT().FindReleasedForConfig(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		context.Context,
		int64,
		int64,
	) (*model.Snapshot, error) {
		return nil, nil
	}).AnyTimes()
	m.EXPECT().FindCurrentForConfig(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) (*model.Snapshot, error) {
		*state.order = append(*state.order, "snapshot.current.find")
		if state.current == nil {
			return nil, nil
		}
		clone := *state.current
		return &clone, nil
	}).AnyTimes()
	m.EXPECT().Delete(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (rowsAffected int64, err error) {
		return 1, nil
	}).AnyTimes()
	m.EXPECT().LockByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) (*model.Snapshot, error) {
		*state.order = append(*state.order, "snapshot.lock")
		if state.item == nil {
			return nil, nil
		}
		clone := *state.item
		return &clone, nil
	}).AnyTimes()
	m.EXPECT().ClearCurrent(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		context.Context,
		int64,
		int64,
		int64,
	) (int64, error) {
		return 1, nil
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.Snapshot) (int64, error) {
		*state.order = append(*state.order, "snapshot.current")
		state.current = item
		state.item = item
		return 1, nil
	}).AnyTimes()
}
func (state *snapshotConfigRepositoryFixture) configure(t *testing.T, m *mock_repository.MockConfigRepository) {
	t.Helper()

	state.MockConfigRepository = m
	m.EXPECT().FindByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) (*model.Config, error) {
		clone := *state.item
		return &clone, nil
	}).AnyTimes()
	m.EXPECT().LockByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) (*model.Config, error) {
		*state.order = append(*state.order, "config.lock")
		clone := *state.item
		return &clone, nil
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.Config) (rowsAffected int64, err error) {
		*state.order = append(*state.order, "config.update")
		item.Version++
		return 1, nil
	}).AnyTimes()
}
