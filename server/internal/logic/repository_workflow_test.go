package logic

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	adminv1 "github.com/yvvlee/kirby/server/api/admin"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
)

func TestPermissionReplacementFailureRollsBackDeletedGrants(t *testing.T) {
	storage, mock := newSmokeEngine(t)
	failure := errors.New("grant insert failed")
	grants := repository.NewEnvironmentPermissionRepository(storage)
	logic := NewEnvironmentPermissionLogic(grants, matrixEnvironments{}, matrixMembers{projectID: 7}, storage.CoreDB, matrixProjects{grants: &matrixGrants{}})
	mock.ExpectBegin()
	mock.ExpectExec("DELETE FROM `environment_permission_grants`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec("INSERT INTO `environment_permission_grants`").WillReturnError(failure)
	mock.ExpectRollback()
	_, err := logic.Update(context.Background(), permission.Actor{UserID: 1}, 2, []*adminv1.EnvironmentPermissionRole{
		{
			Role:        "MEMBER",
			Permissions: []string{"READ"},
		},
	})
	require.ErrorIs(t, err, failure)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPasswordChangeRollsBackWhenSessionRevocationFails(t *testing.T) {
	storage, mock := newSmokeEngine(t)
	failure := errors.New("session revocation failed")
	changes := NewAccountChanges(repository.NewUserRepository(storage), repository.NewRefreshTokenRepository(storage))
	user := &model.User{
		Meta: model.Meta{
			ID:      7,
			Version: 1,
		},
		PasswordHash: "old hash",
		Enabled:      true,
	}
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `users`.*FOR UPDATE").WillReturnRows(smokeModelRows(t, user))
	mock.ExpectExec("UPDATE `users`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE `refresh_tokens`").WillReturnError(failure)
	mock.ExpectRollback()
	err := storage.CoreDB.TX(context.Background(), func(ctx context.Context) error {
		return changes.password(ctx, 7, "new hash", 7)
	})
	require.ErrorIs(t, err, failure)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestLastAdministratorCannotBeDisabled(t *testing.T) {
	storage, mock := newSmokeEngine(t)
	changes := NewAccountChanges(repository.NewUserRepository(storage), repository.NewRefreshTokenRepository(storage))
	user := &model.User{
		Meta: model.Meta{
			ID:      7,
			Version: 1,
		},
		Enabled:       true,
		IsSystemAdmin: true,
	}
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `users`.*FOR UPDATE").WillReturnRows(smokeModelRows(t, user))
	mock.ExpectQuery("SELECT .* FROM `users`.*FOR UPDATE").WillReturnRows(smokeModelRows(t, user))
	mock.ExpectRollback()
	err := storage.CoreDB.TX(context.Background(), func(ctx context.Context) error {
		_, err := changes.status(ctx, ManagedUserStatusUpdate{
			UserID:  7,
			Version: 1,
			Enabled: false,
			ActorID: 7,
		})
		return err
	})
	require.ErrorIs(t, err, repository.ErrLastSystemAdmin)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestProjectDeletionRollsBackWhenAChildDeleteFails(t *testing.T) {
	storage, mock := newSmokeEngine(t)
	failure := errors.New("snapshot delete failed")
	deletion := NewProjectDeletion(
		repository.NewConfigRepository(storage),
		repository.NewStructureRepository(storage),
		repository.NewConfigEnumRepository(storage),
		repository.NewSnapshotRepository(storage),
		repository.NewEnvironmentRepository(storage),
		repository.NewEnvironmentPermissionRepository(storage),
		repository.NewProjectAPIKeyRepository(storage),
		repository.NewProjectInvitationRepository(storage),
		repository.NewImportRecordRepository(storage),
		repository.NewProjectMemberRepository(storage),
	)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `configs`").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery("SELECT .* FROM `environments`").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectExec("DELETE FROM `import_records`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM `snapshots`").WillReturnError(failure)
	mock.ExpectRollback()
	err := storage.CoreDB.TX(context.Background(), func(ctx context.Context) error {
		return deletion.removeChildren(ctx, 7)
	})
	require.ErrorIs(t, err, failure)
	require.NoError(t, mock.ExpectationsWereMet())
}
