package logic

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
)

type scopedConfigReader struct {
	repository.ConfigRepository
	environmentID int64
	item          *model.Config
}

func (r scopedConfigReader) FindByID(_ context.Context, environmentID, id int64) (*model.Config, error) {
	if environmentID != r.environmentID || id != r.item.ID {
		return nil, nil
	}
	return r.item, nil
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
	configs := scopedConfigReader{
		environmentID: 2,
		item: &model.Config{
			Meta: model.Meta{
				ID: 7,
			},
			ProjectID:     projectID,
			EnvironmentID: 2,
		},
	}
	structures := &structureRepositoryFake{
		order: &order,
		item: &model.Structure{
			Meta: model.Meta{
				ID: 8,
			},
			ConfigID: 7,
		},
	}
	enums := &enumRepositoryFake{
		order: &order,
		item: &model.ConfigEnum{
			Meta: model.Meta{
				ID: 9,
			},
			ConfigID: 7,
		},
	}
	structureLogic := NewStructureLogic(structures, configs, enums, structureAuthorizerFake{}, nil, directTransactions{})
	enumLogic := NewEnumLogic(enums, configs, structures, enumAuthorizerFake{}, nil, directTransactions{})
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
	structures := &structureRepositoryFake{
		order: &order,
		item:  item,
	}
	configs := scopedConfigReader{
		environmentID: 1,
		item: &model.Config{
			Meta: model.Meta{
				ID: 7,
			},
		},
	}
	l := &StructureLogic{
		structures: structures,
		configs:    configs,
	}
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
