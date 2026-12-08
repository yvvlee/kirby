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

func TestUpdateAllowsEnumFirstValueSecondEvolution(t *testing.T) {
	fieldType := &commonv1.Field_Type{Kind: &commonv1.Field_Type_EnumKey{EnumKey: "Status"}}
	typeJSON, err := converter.EncodeFieldType(fieldType)
	require.NoError(t, err)
	oldValues, err := converter.EncodeOptions([]*commonv1.SelectOption{
		{
			Label: "Active",
			Value: "ACTIVE",
		},
	})
	require.NoError(t, err)
	order := make([]string, 0)
	enums := &enumRepositoryFixture{
		order: &order,
		item: &model.ConfigEnum{
			Meta: model.Meta{
				ID:      8,
				Version: 2,
			},
			ConfigID:   7,
			Key:        "Status",
			Name:       "Status",
			ValuesJSON: oldValues,
		},
	}
	configs := &enumConfigRepositoryFixture{
		order: &order,
		item: &model.Config{
			Meta: model.Meta{
				ID:      7,
				Version: 1,
			},
			ProjectID: 3,
			Key:       "status",
			TypeJSON:  typeJSON,
			Value:     `"ACTIVE"`,
		},
	}

	container := wireTestContainer(t)

	enums.configure(t, container.EnumLogic.enums.(*mock_repository.MockConfigEnumRepository))
	configs.configure(t, container.EnumLogic.configs.(*mock_repository.MockConfigRepository))
	(&enumStructureRepositoryFixture{order: &order}).configure(t, container.EnumLogic.structures.(*mock_repository.MockStructureRepository))
	(&enumAuthorizerFixture{}).configure(t, container.EnumLogic.permissions.(*mock_permission.MockAuthorizer))
	(&enumAuditRepositoryFixture{order: &order}).configure(t, container.EnumLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectDirectTransactions()
	logicLayer := container.EnumLogic

	_, err = logicLayer.Update(context.Background(), &entity.UpdateEnumParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 1,
		EnumID:        8,
		Key:           "Status",
		Name:          "Status",
		Description:   "",
		Values: []*commonv1.SelectOption{
			{
				Label: "Disabled",
				Value: "DISABLED",
			},
		},
		Version: 2,
	})
	require.NoError(t, err, "enum changes must be possible before the draft value is repaired")
	assert.Equal(t, []string{"enum.find", "config.lock", "structure.lock", "enum.lock", "enum.find", "enum.update", "audit", "enum.find"}, order)
	order = order[:0]
	_, err = logicLayer.Update(context.Background(), &entity.UpdateEnumParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 1,
		EnumID:        8,
		Key:           "StatusRenamed",
		Name:          "Status",
		Version:       3,
	})
	require.ErrorIs(t, err, entity.ErrConflict)
	assert.Equal(t, []string{"enum.find", "config.lock", "structure.lock", "enum.lock"}, order)
	assert.Equal(t, "Status", enums.item.Key)
}

type enumAuthorizerFixture struct {
	*mock_permission.MockAuthorizer
}

type enumAuditRepositoryFixture struct {
	*mock_repository.MockAuditLogRepository

	order *[]string
}

type enumConfigRepositoryFixture struct {
	*mock_repository.MockConfigRepository

	order *[]string
	item  *model.Config
}

type enumStructureRepositoryFixture struct {
	*mock_repository.MockStructureRepository

	order *[]string
}

type enumRepositoryFixture struct {
	*mock_repository.MockConfigEnumRepository

	order *[]string
	item  *model.ConfigEnum
}

func (state *enumStructureRepositoryFixture) configure(t *testing.T, m *mock_repository.MockStructureRepository) {
	t.Helper()

	state.MockStructureRepository = m
	m.EXPECT().ListForConfig(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) ([]model.Structure, error) {
		*state.order = append(*state.order, "structure.lock")
		return nil, nil
	}).AnyTimes()
}
func (state *enumAuthorizerFixture) configure(t *testing.T, m *mock_permission.MockAuthorizer) {
	t.Helper()

	state.MockAuthorizer = m
	m.EXPECT().Require(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64, ...string) error {
		return nil
	}).AnyTimes()
}
func (state *enumRepositoryFixture) configure(t *testing.T, m *mock_repository.MockConfigEnumRepository) {
	t.Helper()

	state.MockConfigEnumRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *model.ConfigEnum) (rowsAffected int64, err error) {
		return
	}).AnyTimes()
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (*model.ConfigEnum, error) {
		*state.order = append(*state.order, "enum.find")
		clone := *state.item
		return &clone, nil
	}).AnyTimes()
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
		return []model.ConfigEnum{*state.item}, nil
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, update *model.ConfigEnum) (rowsAffected int64, err error) {
		*state.order = append(*state.order, "enum.update")
		state.item.Key, state.item.Name, state.item.Description, state.item.ValuesJSON = update.Key, update.Name, update.Description, update.ValuesJSON
		state.item.Version++
		return 1, nil
	}).AnyTimes()
	m.EXPECT().Delete(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (rowsAffected int64, err error) {
		return
	}).AnyTimes()
}
func (state *enumAuditRepositoryFixture) configure(t *testing.T, m *mock_repository.MockAuditLogRepository) {
	t.Helper()

	state.MockAuditLogRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *model.AuditLog) (rowsAffected int64, err error) {
		*state.order = append(*state.order, "audit")
		return
	}).AnyTimes()
}
func (state *enumConfigRepositoryFixture) configure(t *testing.T, m *mock_repository.MockConfigRepository) {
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
}
