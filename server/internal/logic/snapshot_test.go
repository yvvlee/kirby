package logic

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	commonv1 "github.com/yvvlee/kirby/server/api/common"
	"github.com/yvvlee/kirby/server/internal/converter"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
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
	configs := &snapshotConfigRepositoryFake{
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
	structures := &snapshotStructureRepositoryFake{
		order: &order,
		items: []model.Structure{{
			Meta: model.Meta{
				ID:      8,
				Version: 1,
			},
			ConfigID:   7,
			Key:        "User",
			Name:       "User",
			FieldsJSON: fieldsJSON,
		}},
	}
	snapshots := &snapshotRepositoryFake{order: &order}
	audits := &snapshotAuditRepositoryFake{order: &order}
	logicLayer := NewSnapshotLogic(configs, structures, &snapshotEnumRepositoryFake{order: &order}, snapshots, snapshotAuthorizerFake{}, audits, directTransactions{})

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
	snapshots := &snapshotRepositoryFake{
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
	configs := &snapshotConfigRepositoryFake{
		order: &order,
		item: &model.Config{
			Meta: model.Meta{
				ID:      7,
				Version: 1,
			},
			ProjectID: 3,
		},
	}
	logicLayer := NewSnapshotLogic(configs, &snapshotStructureRepositoryFake{order: &order}, &snapshotEnumRepositoryFake{order: &order}, snapshots, snapshotAuthorizerFake{}, &snapshotAuditRepositoryFake{order: &order}, directTransactions{})
	_, err := logicLayer.Load(context.Background(), &entity.LoadSnapshotParam{Actor: permission.Actor{UserID: 9}, EnvironmentID: 1, ConfigID: 7, SnapshotID: 11})
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.Equal(t, []string{"snapshot.find"}, order)
}

func TestWriteOnlyRoleCannotLoadSnapshotContent(t *testing.T) {
	order := make([]string, 0)
	logicLayer := NewSnapshotLogic(&snapshotConfigRepositoryFake{order: &order}, &snapshotStructureRepositoryFake{order: &order}, &snapshotEnumRepositoryFake{order: &order}, &snapshotRepositoryFake{order: &order}, snapshotWriteOnlyAuthorizer{}, &snapshotAuditRepositoryFake{order: &order}, directTransactions{})

	_, err := logicLayer.Load(context.Background(), &entity.LoadSnapshotParam{Actor: permission.Actor{UserID: 9}, EnvironmentID: 1, ConfigID: 7, SnapshotID: 11})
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
	logicLayer := NewSnapshotLogic(
		&snapshotConfigRepositoryFake{
			order: &order,
			item: &model.Config{
				Meta:      model.Meta{ID: 7},
				ProjectID: 3,
			},
		},
		&snapshotStructureRepositoryFake{order: &order},
		&snapshotEnumRepositoryFake{order: &order},
		&snapshotRepositoryFake{
			order: &order,
			item:  item,
		},
		snapshotAuthorizerFake{},
		&snapshotAuditRepositoryFake{order: &order},
		directTransactions{},
	)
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
			ProjectId: 3,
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
	snapshots := &snapshotRepositoryFake{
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
	audits := &snapshotAuditRepositoryFake{order: &order}
	logicLayer := NewSnapshotLogic(
		&snapshotConfigRepositoryFake{
			order: &order,
			item:  currentConfig,
		},
		&snapshotStructureRepositoryFake{order: &order},
		&snapshotEnumRepositoryFake{order: &order},
		snapshots,
		snapshotAuthorizerFake{},
		audits,
		directTransactions{},
	)
	_, err = logicLayer.Load(context.Background(), &entity.LoadSnapshotParam{Actor: permission.Actor{UserID: 9}, EnvironmentID: 1, ConfigID: 7, SnapshotID: 11})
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

type snapshotAuthorizerFake struct{}

func (snapshotAuthorizerFake) Require(context.Context, int64, int64, ...string) error { return nil }

type snapshotWriteOnlyAuthorizer struct{}

func (snapshotWriteOnlyAuthorizer) Require(_ context.Context, _, _ int64, required ...string) error {
	allowed := map[string]struct{}{
		permission.SnapshotWrite: {}, permission.ConfigWrite: {}, permission.StructureWrite: {}, permission.EnumWrite: {},
	}
	for _, key := range required {
		if _, ok := allowed[key]; !ok {
			return permission.ErrForbidden
		}
	}
	return nil
}

type snapshotAuditRepositoryFake struct {
	repository.AuditLogRepository
	order *[]string
	last  *model.AuditLog
	items []*model.AuditLog
}

func (f *snapshotAuditRepositoryFake) Insert(_ context.Context, item *model.AuditLog) (rowsAffected int64, err error) {
	*f.order = append(*f.order, "audit")
	f.last = item
	f.items = append(f.items, item)
	return
}

type snapshotConfigRepositoryFake struct {
	repository.ConfigRepository
	order *[]string
	item  *model.Config
}

func (f *snapshotConfigRepositoryFake) FindByID(context.Context, int64, int64) (*model.Config, error) {
	clone := *f.item
	return &clone, nil
}
func (f *snapshotConfigRepositoryFake) LockByID(context.Context, int64, int64) (*model.Config, error) {
	*f.order = append(*f.order, "config.lock")
	clone := *f.item
	return &clone, nil
}
func (f *snapshotConfigRepositoryFake) Update(_ context.Context, item *model.Config) (rowsAffected int64, err error) {
	*f.order = append(*f.order, "config.update")
	item.Version++
	return 1, nil
}

type snapshotStructureRepositoryFake struct {
	repository.StructureRepository
	order *[]string
	items []model.Structure
}

func (f *snapshotStructureRepositoryFake) ListForConfig(context.Context, int64, int64) ([]model.Structure, error) {
	*f.order = append(*f.order, "structure.lock")
	return f.items, nil
}
func (f *snapshotStructureRepositoryFake) Update(_ context.Context, item *model.Structure) (int64, error) {
	*f.order = append(*f.order, "structure.update")
	item.Version++
	return 1, nil
}
func (f *snapshotStructureRepositoryFake) Insert(_ context.Context, _ *model.Structure) (int64, error) {
	*f.order = append(*f.order, "structure.insert")
	return 1, nil
}
func (f *snapshotStructureRepositoryFake) Delete(context.Context, any) (int64, error) {
	*f.order = append(*f.order, "structure.delete")
	return 1, nil
}

type snapshotEnumRepositoryFake struct {
	repository.ConfigEnumRepository
	order *[]string
	items []model.ConfigEnum
}

func (f *snapshotEnumRepositoryFake) ListForConfig(context.Context, int64, int64) ([]model.ConfigEnum, error) {
	*f.order = append(*f.order, "enum.lock")
	return f.items, nil
}
func (f *snapshotEnumRepositoryFake) Update(_ context.Context, item *model.ConfigEnum) (int64, error) {
	*f.order = append(*f.order, "enum.update")
	item.Version++
	return 1, nil
}
func (f *snapshotEnumRepositoryFake) Insert(_ context.Context, _ *model.ConfigEnum) (int64, error) {
	*f.order = append(*f.order, "enum.insert")
	return 1, nil
}
func (f *snapshotEnumRepositoryFake) Delete(context.Context, any) (int64, error) {
	*f.order = append(*f.order, "enum.delete")
	return 1, nil
}

type snapshotRepositoryFake struct {
	repository.SnapshotRepository
	order        *[]string
	item         *model.Snapshot
	current      *model.Snapshot
	created      bool
	createdItems []*model.Snapshot
}

func (f *snapshotRepositoryFake) Insert(_ context.Context, item *model.Snapshot) (rowsAffected int64, err error) {
	*f.order = append(*f.order, "snapshot.create")
	f.created = true
	item.ID = int64(11 + len(f.createdItems))
	if f.item != nil {
		item.ID = int64(100 + len(f.createdItems))
	}
	item.Version, item.Status = 0, model.SnapshotStatusUnreleased
	f.createdItems = append(f.createdItems, item)
	if f.item == nil {
		f.item = item
	}
	return 1, nil
}
func (f *snapshotRepositoryFake) FindByID(context.Context, int64, int64) (*model.Snapshot, error) {
	*f.order = append(*f.order, "snapshot.find")
	if f.item == nil {
		return nil, nil
	}
	clone := *f.item
	return &clone, nil
}
func (f *snapshotRepositoryFake) List(context.Context, int64, repository.SnapshotFilter, repository.PageRequest) (repository.PageResult[model.Snapshot], error) {
	return repository.PageResult[model.Snapshot]{}, nil
}
func (f *snapshotRepositoryFake) FindReleasedForConfig(context.Context, int64, int64) (*model.Snapshot, error) {
	return nil, nil
}
func (f *snapshotRepositoryFake) FindCurrentForConfig(context.Context, int64, int64) (*model.Snapshot, error) {
	*f.order = append(*f.order, "snapshot.current.find")
	if f.current == nil {
		return nil, nil
	}
	clone := *f.current
	return &clone, nil
}
func (f *snapshotRepositoryFake) Delete(context.Context, any) (rowsAffected int64, err error) {
	return 1, nil
}
func (f *snapshotRepositoryFake) LockByID(context.Context, int64, int64) (*model.Snapshot, error) {
	*f.order = append(*f.order, "snapshot.lock")
	if f.item == nil {
		return nil, nil
	}
	clone := *f.item
	return &clone, nil
}
func (f *snapshotRepositoryFake) ClearCurrent(context.Context, int64, int64, int64) (int64, error) {
	return 1, nil
}
func (f *snapshotRepositoryFake) Update(_ context.Context, item *model.Snapshot) (int64, error) {
	*f.order = append(*f.order, "snapshot.current")
	f.current = item
	f.item = item
	return 1, nil
}
