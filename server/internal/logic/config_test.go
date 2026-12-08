package logic

import (
	"context"
	"errors"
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

func TestUpdateValueUsesCanonicalTransactionLockOrder(t *testing.T) {
	fieldType := &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_STRING}}
	typeJSON, err := converter.EncodeFieldType(fieldType)
	require.NoError(t, err)
	order := make([]string, 0)
	configs := &configRepositoryFixture{
		order: &order,
		item: &model.Config{
			Meta: model.Meta{
				ID:      7,
				Version: 3,
			},
			ProjectID: 2,
			Key:       "message",
			TypeJSON:  typeJSON,
			Value:     `"old"`,
		},
	}

	container := wireTestContainer(t)

	container.injectProjectLock()
	configs.configure(t, container.ConfigLogic.configs.(*mock_repository.MockConfigRepository))
	(&configStructureRepositoryFixture{order: &order}).configure(t, container.ConfigLogic.structures.(*mock_repository.MockStructureRepository))
	(&configEnumRepositoryFixture{order: &order}).configure(t, container.ConfigLogic.enums.(*mock_repository.MockConfigEnumRepository))
	(&configSnapshotRepositoryFixture{}).configure(t, container.ConfigLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	(&configAuthorizerFixture{}).configure(t, container.ConfigLogic.permissions.(*mock_permission.MockAuthorizer))
	(&configAuditRepositoryFixture{order: &order}).configure(t, container.ConfigLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectDirectTransactions()
	logicLayer := container.ConfigLogic

	updated, err := logicLayer.UpdateValue(context.Background(), &entity.UpdateConfigValueParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 1,
		ConfigID:      7,
		Value:         `"new"`,
		Version:       3,
	})
	require.NoError(t, err)
	assert.Equal(t, `"new"`, updated.Value)
	assert.Equal(t, []string{"config.lock", "structure.lock", "enum.lock", "config.update", "audit", "config.find"}, order)
}

func TestMetadataUpdateNeverOverwritesConfigValue(t *testing.T) {
	oldType := &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_STRING}}
	oldTypeJSON, err := converter.EncodeFieldType(oldType)
	require.NoError(t, err)
	order := make([]string, 0)
	configs := &configRepositoryFixture{
		order: &order,
		item: &model.Config{
			Meta: model.Meta{
				ID:      7,
				Version: 3,
			},
			ProjectID: 2,
			Key:       "message",
			TypeJSON:  oldTypeJSON,
			Value:     `"must-survive"`,
		},
	}

	container := wireTestContainer(t)

	container.injectProjectLock()
	configs.configure(t, container.ConfigLogic.configs.(*mock_repository.MockConfigRepository))
	(&configStructureRepositoryFixture{order: &order}).configure(t, container.ConfigLogic.structures.(*mock_repository.MockStructureRepository))
	(&configEnumRepositoryFixture{order: &order}).configure(t, container.ConfigLogic.enums.(*mock_repository.MockConfigEnumRepository))
	(&configSnapshotRepositoryFixture{}).configure(t, container.ConfigLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	(&configAuthorizerFixture{}).configure(t, container.ConfigLogic.permissions.(*mock_permission.MockAuthorizer))
	(&configAuditRepositoryFixture{order: &order}).configure(t, container.ConfigLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectDirectTransactions()
	logicLayer := container.ConfigLogic

	_, err = logicLayer.Update(context.Background(), &entity.UpdateConfigParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 1,
		ConfigID:      7,
		Description:   "description",
		FieldType:     &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_INT}},
		IsArray:       false,
		Version:       3,
	})
	require.NoError(t, err)
	assert.Equal(t, `"must-survive"`, configs.item.Value)
	assert.Contains(t, order, "config.update")
}

func TestUpdateValueRevalidatesConcurrentEnumChangeInsideTransaction(t *testing.T) {
	fieldType := &commonv1.Field_Type{Kind: &commonv1.Field_Type_EnumKey{EnumKey: "Status"}}
	typeJSON, err := converter.EncodeFieldType(fieldType)
	require.NoError(t, err)
	valuesJSON, err := converter.EncodeOptions([]*commonv1.SelectOption{
		{
			Label: "Disabled",
			Value: "DISABLED",
		},
	})
	require.NoError(t, err)
	order := make([]string, 0)
	configs := &configRepositoryFixture{
		order: &order,
		item: &model.Config{
			Meta: model.Meta{
				ID:      7,
				Version: 3,
			},
			ProjectID: 2,
			Key:       "status",
			TypeJSON:  typeJSON,
			Value:     `"ACTIVE"`,
		},
	}
	enums := &configEnumRepositoryFixture{
		order: &order,
		items: []model.ConfigEnum{
			{
				Meta: model.Meta{
					ID:      8,
					Version: 4,
				},
				ConfigID:   7,
				Key:        "Status",
				Name:       "Status",
				ValuesJSON: valuesJSON,
			},
		},
	}

	container := wireTestContainer(t)

	container.injectProjectLock()
	configs.configure(t, container.ConfigLogic.configs.(*mock_repository.MockConfigRepository))
	(&configStructureRepositoryFixture{order: &order}).configure(t, container.ConfigLogic.structures.(*mock_repository.MockStructureRepository))
	enums.configure(t, container.ConfigLogic.enums.(*mock_repository.MockConfigEnumRepository))
	(&configSnapshotRepositoryFixture{}).configure(t, container.ConfigLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	(&configAuthorizerFixture{}).configure(t, container.ConfigLogic.permissions.(*mock_permission.MockAuthorizer))
	(&configAuditRepositoryFixture{order: &order}).configure(t, container.ConfigLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectDirectTransactions()
	logicLayer := container.ConfigLogic

	_, err = logicLayer.UpdateValue(context.Background(), &entity.UpdateConfigValueParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 1,
		ConfigID:      7,
		Value:         `"ACTIVE"`,
		Version:       3,
	})
	assert.True(t, errors.Is(err, entity.ErrInvalid), "validation must see the enum version locked inside the transaction")
	assert.Equal(t, []string{"config.lock", "structure.lock", "enum.lock"}, order)
}

func TestWriteOnlyRoleCanCreateEmptyConfigButCannotReceiveUpdatedConfig(t *testing.T) {
	order := make([]string, 0)
	configs := &configRepositoryFixture{order: &order}

	container := wireTestContainer(t)

	container.injectProjectLock()
	configs.configure(t, container.ConfigLogic.configs.(*mock_repository.MockConfigRepository))
	(&configStructureRepositoryFixture{order: &order}).configure(t, container.ConfigLogic.structures.(*mock_repository.MockStructureRepository))
	(&configEnumRepositoryFixture{order: &order}).configure(t, container.ConfigLogic.enums.(*mock_repository.MockConfigEnumRepository))
	(&configSnapshotRepositoryFixture{}).configure(t, container.ConfigLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	(&configWriteOnlyAuthorizerFixture{}).configure(t, container.ConfigLogic.permissions.(*mock_permission.MockAuthorizer))
	(&configAuditRepositoryFixture{order: &order}).configure(t, container.ConfigLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectDirectTransactions()
	logicLayer := container.ConfigLogic

	created, err := logicLayer.Create(context.Background(), &entity.CreateConfigParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 1,
		ProjectID:     2,
		Key:           "message",
		Description:   "",
	})
	require.NoError(t, err, "create returns only the known empty initial value")
	assert.Equal(t, `""`, created.Value)

	order = order[:0]
	_, err = logicLayer.Update(context.Background(), &entity.UpdateConfigParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 1,
		ConfigID:      created.Id,
		Description:   "",
		FieldType:     &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_STRING}},
		IsArray:       false,
		Version:       0,
	})
	assert.ErrorIs(t, err, permission.ErrForbidden)
	assert.Empty(t, order)
	_, err = logicLayer.UpdateValue(context.Background(), &entity.UpdateConfigValueParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 1,
		ConfigID:      created.Id,
		Value:         `"secret"`,
		Version:       0,
	})
	assert.ErrorIs(t, err, permission.ErrForbidden)
	assert.Empty(t, order)
}

func TestDeleteRejectsConfigWithAnySnapshot(t *testing.T) {
	order := make([]string, 0)
	configs := &configRepositoryFixture{
		order: &order,
		item: &model.Config{
			Meta:      model.Meta{ID: 7},
			ProjectID: 2,
		},
	}
	snapshots := &configSnapshotRepositoryFixture{
		order: &order,
		any: &model.Snapshot{
			Meta:     model.Meta{ID: 11},
			ConfigID: 7,
			Status:   model.SnapshotStatusUnreleased,
		},
	}

	container := wireTestContainer(t)

	container.injectProjectLock()
	configs.configure(t, container.ConfigLogic.configs.(*mock_repository.MockConfigRepository))
	(&configStructureRepositoryFixture{order: &order}).configure(t, container.ConfigLogic.structures.(*mock_repository.MockStructureRepository))
	(&configEnumRepositoryFixture{order: &order}).configure(t, container.ConfigLogic.enums.(*mock_repository.MockConfigEnumRepository))
	snapshots.configure(t, container.ConfigLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	(&configAuthorizerFixture{}).configure(t, container.ConfigLogic.permissions.(*mock_permission.MockAuthorizer))
	(&configAuditRepositoryFixture{order: &order}).configure(t, container.ConfigLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectDirectTransactions()
	logicLayer := container.ConfigLogic

	err := logicLayer.Delete(context.Background(), permission.Actor{UserID: 9}, 1, 7)
	assert.ErrorIs(t, err, entity.ErrConflict)
	assert.Equal(t, []string{"config.lock", "snapshot.any"}, order)
}

type configAuthorizerFixture struct {
	*mock_permission.MockAuthorizer
}

type configWriteOnlyAuthorizerFixture struct {
	*mock_permission.MockAuthorizer
}

type configAuditRepositoryFixture struct {
	*mock_repository.MockAuditLogRepository

	order *[]string
}

type configRepositoryFixture struct {
	*mock_repository.MockConfigRepository

	order *[]string
	item  *model.Config
}

type configStructureRepositoryFixture struct {
	*mock_repository.MockStructureRepository

	order *[]string
}

type configEnumRepositoryFixture struct {
	*mock_repository.MockConfigEnumRepository

	order *[]string
	items []model.ConfigEnum
}

type configSnapshotRepositoryFixture struct {
	*mock_repository.MockSnapshotRepository

	order *[]string
	any   *model.Snapshot
}

func (state *configEnumRepositoryFixture) configure(t *testing.T, m *mock_repository.MockConfigEnumRepository) {
	t.Helper()

	state.MockConfigEnumRepository = m
	m.EXPECT().List(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		context.Context,
		int64,
		repository.ConfigEnumFilter,
		repository.PageRequest,
	) (repository.PageResult[model.ConfigEnum], error) {
		return repository.PageResult[model.ConfigEnum]{}, nil
	}).AnyTimes()
	m.EXPECT().ListForConfig(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) ([]model.ConfigEnum, error) {
		*state.order = append(*state.order, "enum.lock")
		return state.items, nil
	}).AnyTimes()
	m.EXPECT().DeleteByField(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, any) (int64, error) {
		return 0, nil
	}).AnyTimes()
}
func (state *configAuditRepositoryFixture) configure(t *testing.T, m *mock_repository.MockAuditLogRepository) {
	t.Helper()

	state.MockAuditLogRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *model.AuditLog) (rowsAffected int64, err error) {
		*state.order = append(*state.order, "audit")
		return
	}).AnyTimes()
}
func (state *configAuthorizerFixture) configure(t *testing.T, m *mock_permission.MockAuthorizer) {
	t.Helper()

	state.MockAuthorizer = m
	m.EXPECT().Require(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64, ...string) error {
		return nil
	}).AnyTimes()
}
func (state *configWriteOnlyAuthorizerFixture) configure(t *testing.T, m *mock_permission.MockAuthorizer) {
	t.Helper()

	state.MockAuthorizer = m
	m.EXPECT().Require(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		_, _ int64,
		required ...string,
	) error {
		for _, key := range required {
			if key != permission.ConfigWrite {
				return permission.ErrForbidden
			}
		}
		return nil
	}).AnyTimes()
}
func (state *configRepositoryFixture) configure(t *testing.T, m *mock_repository.MockConfigRepository) {
	t.Helper()

	state.MockConfigRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.Config) (rowsAffected int64, err error) {
		item.ID = 7
		state.item = item
		return 1, nil
	}).AnyTimes()
	m.EXPECT().FindByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) (*model.Config, error) {
		*state.order = append(*state.order, "config.find")
		clone := *state.item
		return &clone, nil
	}).AnyTimes()
	m.EXPECT().List(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		context.Context,
		int64,
		repository.ConfigFilter,
		repository.PageRequest,
	) (repository.PageResult[model.Config], error) {
		return repository.PageResult[model.Config]{}, nil
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, item *model.Config) (int64, error) {
		*state.order = append(*state.order, "config.update")
		item.Version++
		clone := *item
		state.item = &clone
		return 1, nil
	}).AnyTimes()
	m.EXPECT().Delete(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (rowsAffected int64, err error) {
		*state.order = append(*state.order, "config.delete")
		return 1, nil
	}).AnyTimes()
	m.EXPECT().LockByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) (*model.Config, error) {
		*state.order = append(*state.order, "config.lock")
		clone := *state.item
		return &clone, nil
	}).AnyTimes()
}
func (state *configStructureRepositoryFixture) configure(t *testing.T, m *mock_repository.MockStructureRepository) {
	t.Helper()

	state.MockStructureRepository = m
	m.EXPECT().List(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		context.Context,
		int64,
		repository.StructureFilter,
		repository.PageRequest,
	) (repository.PageResult[model.Structure], error) {
		return repository.PageResult[model.Structure]{}, nil
	}).AnyTimes()
	m.EXPECT().ListForConfig(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) ([]model.Structure, error) {
		*state.order = append(*state.order, "structure.lock")
		return nil, nil
	}).AnyTimes()
	m.EXPECT().DeleteByField(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, string, any) (int64, error) {
		return 0, nil
	}).AnyTimes()
}
func (state *configSnapshotRepositoryFixture) configure(t *testing.T, m *mock_repository.MockSnapshotRepository) {
	t.Helper()

	state.MockSnapshotRepository = m
	m.EXPECT().FindReleasedForConfig(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		context.Context,
		int64,
		int64,
	) (*model.Snapshot, error) {
		return nil, nil
	}).AnyTimes()
	m.EXPECT().FindAnyForConfig(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) (*model.Snapshot, error) {
		if state.order != nil {
			*state.order = append(*state.order, "snapshot.any")
		}
		if state.any == nil {
			return nil, nil
		}
		return state.any, nil
	}).AnyTimes()
	m.EXPECT().ListReleasedConfigIDs(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) ([]int64, error) {
		return nil, nil
	}).AnyTimes()
}
