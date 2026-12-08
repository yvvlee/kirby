package logic

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/permission/mock_permission"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
)

type scopedConfigReaderFixture struct {
	*mock_repository.MockConfigRepository

	environmentID int64
	item          *model.Config
}

func TestChildCRUDRejectsForeignEnvironmentBeforeWrites(t *testing.T) {
	for _, foreignProject := range []bool{false, true} {
		t.Run(map[bool]string{
			false: "sibling_environment",
			true:  "foreign_project",
		}[foreignProject], func(t *testing.T) {
			assertForeignChildCRUDRejected(t, foreignProject)
		})
	}
}

func assertForeignChildCRUDRejected(t *testing.T, foreignProject bool) {
	t.Helper()
	projectID := int64(1)
	if foreignProject {
		projectID = 2
	}
	order := []string{}
	configs := &scopedConfigReaderFixture{
		environmentID: 2,
		item: &model.Config{
			Meta: model.Meta{
				ID: 7,
			},
			ProjectID:     projectID,
			EnvironmentID: 2,
		},
	}
	structures := &structureRepositoryFixture{
		order: &order,
		item: &model.Structure{
			Meta: model.Meta{
				ID: 8,
			},
			ConfigID: 7,
		},
	}
	enums := &enumRepositoryFixture{
		order: &order,
		item: &model.ConfigEnum{
			Meta: model.Meta{
				ID: 9,
			},
			ConfigID: 7,
		},
	}

	container1 := wireTestContainer(t)

	structures.configure(t, container1.StructureLogic.structures.(*mock_repository.MockStructureRepository))
	configs.configure(t, container1.StructureLogic.configs.(*mock_repository.MockConfigRepository))
	enums.configure(t, container1.StructureLogic.enums.(*mock_repository.MockConfigEnumRepository))
	(&structureAuthorizerFixture{}).configure(t, container1.StructureLogic.permissions.(*mock_permission.MockAuthorizer))
	container1.injectDirectTransactions()
	structureLogic := container1.StructureLogic

	container2 := wireTestContainer(t)

	enums.configure(t, container2.EnumLogic.enums.(*mock_repository.MockConfigEnumRepository))
	configs.configure(t, container2.EnumLogic.configs.(*mock_repository.MockConfigRepository))
	structures.configure(t, container2.EnumLogic.structures.(*mock_repository.MockStructureRepository))
	(&enumAuthorizerFixture{}).configure(t, container2.EnumLogic.permissions.(*mock_permission.MockAuthorizer))
	container2.injectDirectTransactions()
	enumLogic := container2.EnumLogic

	actor := permission.Actor{
		UserID: 1,
	}
	_, err := structureLogic.Update(context.Background(), &entity.UpdateStructureParam{
		Actor:         actor,
		EnvironmentID: 1,
		StructureID:   8,
	})
	require.ErrorIs(t, err, repository.ErrNotFound)
	require.ErrorIs(t, structureLogic.Delete(context.Background(), actor, 1, 8), repository.ErrNotFound)
	_, err = enumLogic.Update(context.Background(), &entity.UpdateEnumParam{
		Actor:         actor,
		EnvironmentID: 1,
		EnumID:        9,
	})
	require.ErrorIs(t, err, repository.ErrNotFound)
	require.ErrorIs(t, enumLogic.Delete(context.Background(), actor, 1, 9), repository.ErrNotFound)
	require.Equal(t, []string{"structure.find", "structure.find", "enum.find", "enum.find"}, order)
}

func TestStructureUpdateRejectsStaleVersionBeforeMutation(t *testing.T) {
	order := []string{}
	item := &model.Structure{
		Meta: model.Meta{
			ID:      8,
			Version: 4,
		},
		ConfigID: 7,
		Name:     "original",
	}
	structures := &structureRepositoryFixture{
		order: &order,
		item:  item,
	}
	configs := &scopedConfigReaderFixture{
		environmentID: 1,
		item: &model.Config{
			Meta: model.Meta{
				ID: 7,
			},
		},
	}
	container := wireTestContainer(t)

	structures.configure(t, container.StructureLogic.structures.(*mock_repository.MockStructureRepository))
	configs.configure(t, container.StructureLogic.configs.(*mock_repository.MockConfigRepository))
	l := container.StructureLogic

	err := l.saveUpdate(context.Background(), permission.Actor{}, 1, structureUpdateOperation{
		input: &entity.UpdateStructureParam{
			StructureID: 8,
			Version:     3,
			Name:        "changed",
		},
	})
	require.ErrorIs(t, err, repository.ErrNoRowsAffected)
	require.Equal(t, "original", item.Name)
	require.Equal(t, []string{"structure.find"}, order)
}

func TestDefaultEnvironmentGrants(t *testing.T) {
	env := &model.Environment{
		Meta: model.Meta{
			ID:        7,
			CreatedBy: 9,
		},
	}
	expected := map[string][]string{
		"OWNER":      {"READ", "WRITE", "PUBLISH", "API_KEY_MANAGE"},
		"MAINTAINER": {"READ", "WRITE", "PUBLISH", "API_KEY_MANAGE"},
		"MEMBER":     {"READ", "WRITE"},
		"GUEST":      {"READ"},
	}
	for role, names := range expected {
		grants := defaultEnvironmentGrants(env, role)
		actual := make([]string, 0, len(grants))
		for _, grant := range grants {
			require.Equal(t, int64(7), grant.EnvironmentID)
			require.Equal(t, int64(9), grant.CreatedBy)
			require.Equal(t, role, grant.Role)
			actual = append(actual, grant.Permission)
		}
		require.Equal(t, names, actual)
	}
}
func (state *scopedConfigReaderFixture) configure(t *testing.T, m *mock_repository.MockConfigRepository) {
	t.Helper()

	state.MockConfigRepository = m
	m.EXPECT().FindByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, environmentID, id int64) (*model.Config, error) {
		if environmentID != state.environmentID || id != state.item.ID {
			return nil, nil
		}
		return state.item, nil
	}).AnyTimes()
}
