package logic

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/permission/mock_permission"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
	commonv1 "github.com/yvvlee/kirby/server/proto/common"
)

type snapshotFixture struct {
	*mock_repository.MockSnapshotRepository

	item *model.Snapshot
}

type permissionFixture struct {
	*mock_permission.MockAuthorizer
	required []string
	err      error
}

func exportSnapshot(t *testing.T) *model.Snapshot {
	t.Helper()
	fieldType := &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_STRING}}
	content, err := entity.EncodeConfigSnapshot(&entity.ConfigSnapshot{
		Config: &commonv1.Config{
			Id:        10,
			ProjectID: 11,
			Key:       "feature",
			Type:      fieldType,
			Value:     `"on"`,
		},
		Tree: &commonv1.TreeNode{
			Value: &commonv1.Field{
				Key:  "tampered",
				Name: "Tampered",
				Type: fieldType,
			},
		},
	})
	require.NoError(t, err)
	return &model.Snapshot{
		Meta:      model.Meta{ID: 12},
		ProjectID: 11,
		ConfigID:  10,
		ConfigKey: "feature",
		Content:   content,
		Status:    commonv1.Snapshot_UNRELEASED,
		Tags:      []commonv1.Snapshot_Tag{},
	}
}

func TestExportRequiresAllSourceReadPermissionsAndRebuildsTree(t *testing.T) {
	permissions := &permissionFixture{}

	container := wireTestContainer(t)

	(&snapshotFixture{item: exportSnapshot(t)}).configure(t, container.ExportLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	permissions.configure(t, container.ExportLogic.permissions.(*mock_permission.MockAuthorizer))
	logicLayer := container.ExportLogic

	result, err := logicLayer.Export(context.Background(), &entity.ExportSnapshotParam{
		Actor:               permission.Actor{UserID: 9},
		SourceEnvironmentID: 1,
		SnapshotID:          12,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{
		permission.SnapshotExport,
		permission.SnapshotRead,
		permission.ConfigRead,
		permission.StructureRead,
		permission.EnumRead,
	}, permissions.required)
	decoded, err := entity.DecodeConfigSnapshot(result.Content)
	require.NoError(t, err)
	assert.Equal(t, "feature", decoded.Tree.Value.Key)
}

func TestValidateSnapshotRejectsMismatchedEmbeddedScope(t *testing.T) {
	snapshot := exportSnapshot(t)
	snapshot.ConfigID = 999
	_, err := ValidateSnapshot(snapshot)
	assert.ErrorIs(t, err, entity.ErrConflict)
}

func TestExportStopsBeforeReadingWhenPermissionIsDenied(t *testing.T) {
	permissions := &permissionFixture{err: permission.ErrForbidden}

	container := wireTestContainer(t)

	(&snapshotFixture{item: exportSnapshot(t)}).configure(t, container.ExportLogic.snapshots.(*mock_repository.MockSnapshotRepository))
	permissions.configure(t, container.ExportLogic.permissions.(*mock_permission.MockAuthorizer))
	logicLayer := container.ExportLogic

	_, err := logicLayer.Export(context.Background(), &entity.ExportSnapshotParam{
		Actor:               permission.Actor{UserID: 9},
		SourceEnvironmentID: 1,
		SnapshotID:          12,
	})
	assert.ErrorIs(t, err, permission.ErrForbidden)
}

func TestExportRejectsFieldsOutsideFixedSnapshotContract(t *testing.T) {
	snapshot := exportSnapshot(t)
	snapshot.Content = `{"config":{},"structures":[],"enums":[],"tree":{},"apiKey":"secret"}`
	_, err := ValidateSnapshot(snapshot)
	assert.Error(t, err)
}
func (state *snapshotFixture) configure(t *testing.T, m *mock_repository.MockSnapshotRepository) {
	t.Helper()

	state.MockSnapshotRepository = m
	m.EXPECT().FindByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, int64) (*model.Snapshot, error) {
		return state.item, nil
	}).AnyTimes()
}
func (state *permissionFixture) configure(t *testing.T, m *mock_permission.MockAuthorizer) {
	t.Helper()

	state.MockAuthorizer = m
	m.EXPECT().Require(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		_, _ int64,
		required ...string,
	) error {
		state.required = append(state.required, required...)
		return state.err
	}).AnyTimes()
}
