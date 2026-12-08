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

func TestUpdateAllowsSchemaFirstValueSecondEvolution(t *testing.T) {
	fieldType := &commonv1.Field_Type{Kind: &commonv1.Field_Type_StructureKey{StructureKey: "User"}}
	typeJSON, err := converter.EncodeFieldType(fieldType)
	require.NoError(t, err)
	oldFields := []*commonv1.Field{
		{
			Key:  "name",
			Name: "Name",
			Type: baseType(commonv1.Field_STRING),
		},
	}
	fieldsJSON, err := converter.EncodeFields(oldFields)
	require.NoError(t, err)
	order := make([]string, 0)
	structures := &structureRepositoryFixture{
		order: &order,
		item: &model.Structure{
			Meta: model.Meta{
				ID:      8,
				Version: 2,
			},
			ConfigID:   7,
			Key:        "User",
			Name:       "User",
			FieldsJSON: fieldsJSON,
		},
	}
	configs := &structureConfigRepositoryFixture{
		order: &order,
		item: &model.Config{
			Meta: model.Meta{
				ID:      7,
				Version: 1,
			},
			ProjectID: 3,
			Key:       "user",
			TypeJSON:  typeJSON,
			Value:     `{"name":"Ada"}`,
		},
	}

	container := wireTestContainer(t)

	structures.configure(t, container.StructureLogic.structures.(*mock_repository.MockStructureRepository))
	configs.configure(t, container.StructureLogic.configs.(*mock_repository.MockConfigRepository))
	(&structureEnumRepositoryFixture{order: &order}).configure(t, container.StructureLogic.enums.(*mock_repository.MockConfigEnumRepository))
	(&structureAuthorizerFixture{}).configure(t, container.StructureLogic.permissions.(*mock_permission.MockAuthorizer))
	(&structureAuditRepositoryFixture{order: &order}).configure(t, container.StructureLogic.audits.(*mock_repository.MockAuditLogRepository))
	container.injectDirectTransactions()
	logicLayer := container.StructureLogic

	newFields := append(oldFields, &commonv1.Field{
		Key:  "age",
		Name: "Age",
		Type: baseType(commonv1.Field_INT),
	})
	_, err = logicLayer.Update(context.Background(), &entity.UpdateStructureParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 1,
		StructureID:   8,
		Key:           "User",
		Name:          "User",
		Description:   "",
		Fields:        newFields,
		Version:       2,
	})
	require.NoError(t, err, "adding a required field must not force an impossible simultaneous value update")
	assert.Equal(t, []string{
		"structure.find",
		"config.lock",
		"structure.lock",
		"enum.lock",
		"structure.find",
		"structure.update",
		"audit",
		"structure.find",
	}, order)
	order = order[:0]
	_, err = logicLayer.Update(context.Background(), &entity.UpdateStructureParam{
		Actor:         permission.Actor{UserID: 9},
		EnvironmentID: 1,
		StructureID:   8,
		Key:           "UserRenamed",
		Name:          "User",
		Version:       3,
	})
	require.ErrorIs(t, err, entity.ErrConflict)
	assert.Equal(t, []string{"structure.find", "config.lock", "structure.lock", "enum.lock"}, order)
	assert.Equal(t, "User", structures.item.Key)
}

func baseType(value commonv1.Field_BaseType) *commonv1.Field_Type {
	return &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: value}}
}

type structureAuthorizerFixture struct {
	*mock_permission.MockAuthorizer
}

type structureAuditRepositoryFixture struct {
	*mock_repository.MockAuditLogRepository

	order *[]string
}

type structureConfigRepositoryFixture struct {
	*mock_repository.MockConfigRepository

	order *[]string
	item  *model.Config
}

type structureRepositoryFixture struct {
	*mock_repository.MockStructureRepository

	order *[]string
	item  *model.Structure
}

type structureEnumRepositoryFixture struct {
	*mock_repository.MockConfigEnumRepository

	order *[]string
}

func (state *structureEnumRepositoryFixture) configure(t *testing.T, m *mock_repository.MockConfigEnumRepository) {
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
		return nil, nil
	}).AnyTimes()
}
func (state *structureAuditRepositoryFixture) configure(t *testing.T, m *mock_repository.MockAuditLogRepository) {
	t.Helper()

	state.MockAuditLogRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *model.AuditLog) (rowsAffected int64, err error) {
		*state.order = append(*state.order, "audit")
		return
	}).AnyTimes()
}
func (state *structureAuthorizerFixture) configure(t *testing.T, m *mock_permission.MockAuthorizer) {
	t.Helper()

	state.MockAuthorizer = m
	m.EXPECT().Require(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64, ...string) error {
		return nil
	}).AnyTimes()
}
func (state *structureRepositoryFixture) configure(t *testing.T, m *mock_repository.MockStructureRepository) {
	t.Helper()

	state.MockStructureRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *model.Structure) (rowsAffected int64, err error) {
		return
	}).AnyTimes()
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (*model.Structure, error) {
		*state.order = append(*state.order, "structure.find")
		clone := *state.item
		return &clone, nil
	}).AnyTimes()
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
		return []model.Structure{*state.item}, nil
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, update *model.Structure) (rowsAffected int64, err error) {
		*state.order = append(*state.order, "structure.update")
		state.item.Key, state.item.Name, state.item.Description, state.item.FieldsJSON = update.Key, update.Name, update.Description, update.FieldsJSON
		state.item.Version++
		return 1, nil
	}).AnyTimes()
	m.EXPECT().Delete(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (rowsAffected int64, err error) {
		return
	}).AnyTimes()
}
func (state *structureConfigRepositoryFixture) configure(t *testing.T, m *mock_repository.MockConfigRepository) {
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
