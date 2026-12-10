package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/model"
	commonv1 "github.com/yvvlee/kirby/server/proto/common"
)

func TestCreateInitializesVersionAndTimestamps(t *testing.T) {
	storage, mock := newSmokeEngine(t)
	mock.ExpectExec("INSERT INTO `projects`").WillReturnResult(sqlmock.NewResult(41, 1))
	project := &model.Project{
		Key: "application",
	}
	_, err := NewProjectRepository(storage).Insert(context.Background(), project)
	require.NoError(t, err)
	require.EqualValues(t, 41, project.ID)
	require.EqualValues(t, 0, project.Version)
	require.False(t, project.CreatedAt.IsZero())
	require.False(t, project.UpdatedAt.IsZero())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestConfigDeleteAndRecreateInsertsFreshRow(t *testing.T) {
	storage, mock := newSmokeEngine(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `configs`").WillReturnResult(sqlmock.NewResult(42, 1))
	mock.ExpectExec("DELETE FROM `configs` WHERE `id` = \\?").
		WithArgs(int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO `configs`").WillReturnResult(sqlmock.NewResult(43, 1))
	mock.ExpectCommit()
	repository := NewConfigRepository(storage)
	original := &model.Config{
		ProjectID: 3,
		Key:       "feature",
		Type:      &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_STRING}},
		Value:     `""`,
	}
	replacement := &model.Config{
		ProjectID: 3,
		Key:       "feature",
		Type:      &commonv1.Field_Type{Kind: &commonv1.Field_Type_BaseType{BaseType: commonv1.Field_STRING}},
		Value:     `""`,
	}
	err := storage.TX(context.Background(), func(ctx context.Context) error {
		if _, err := repository.Insert(ctx, original); err != nil {
			return err
		}
		if _, err := repository.Delete(ctx, original.ID); err != nil {
			return err
		}
		_, err := repository.Insert(ctx, replacement)
		return err
	})
	require.NoError(t, err)
	require.EqualValues(t, 42, original.ID)
	require.EqualValues(t, 0, original.Version)
	require.EqualValues(t, 43, replacement.ID)
	require.NotEqual(t, original.ID, replacement.ID)
	require.EqualValues(t, 0, replacement.Version)
	require.False(t, replacement.CreatedAt.IsZero())
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestConfigUpdateRejectsStaleVersion(t *testing.T) {
	storage, mock := newSmokeEngine(t)
	mock.ExpectExec("UPDATE `configs` SET .* WHERE \\(`id` = \\?\\) AND \\(`version` = \\?\\)").
		WillReturnResult(sqlmock.NewResult(0, 0))
	rows, err := NewConfigRepository(storage).Update(context.Background(), &model.Config{
		Meta: model.Meta{
			ID:      42,
			Version: 3,
		},
		Value: `"changed"`,
	})
	require.NoError(t, err)
	require.Zero(t, rows)

	require.NoError(t, mock.ExpectationsWereMet())
}
