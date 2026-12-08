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
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
)

func TestPermissionReplacementFailureRollsBackDeletedGrants(t *testing.T) {
	storage, mock := newSmokeEngine(t)
	failure := errors.New("grant insert failed")
	grants := repository.NewEnvironmentPermissionRepository(storage)

	container := wireTestContainer(t)
	container.EnvironmentPermissionLogic.grants = grants
	(&matrixEnvironmentsFixture{}).configure(t, container.EnvironmentPermissionLogic.environments.(*mock_repository.MockEnvironmentRepository))
	(&matrixMembersFixture{projectID: 7}).configure(t, container.EnvironmentPermissionLogic.members.(*mock_repository.MockProjectMemberRepository))
	container.EnvironmentPermissionLogic.transactions = storage
	(&matrixProjectsFixture{grants: &matrixGrantsFixture{}}).configure(t, container.EnvironmentPermissionLogic.projects.(*mock_repository.MockProjectRepository))
	logic := container.EnvironmentPermissionLogic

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

	container := wireTestContainer(t)
	container.AccountChanges.users = repository.NewUserRepository(storage)
	container.AccountChanges.sessions = repository.NewRefreshTokenRepository(storage)
	container.AccountChanges.transactor = storage
	changes := container.AccountChanges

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
	err := storage.TX(context.Background(), func(ctx context.Context) error {
		return changes.password(ctx, 7, "new hash", 7)
	})
	require.ErrorIs(t, err, failure)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestLastAdministratorCannotBeDisabled(t *testing.T) {
	storage, mock := newSmokeEngine(t)

	container := wireTestContainer(t)
	container.AccountChanges.users = repository.NewUserRepository(storage)
	container.AccountChanges.sessions = repository.NewRefreshTokenRepository(storage)
	container.AccountChanges.transactor = storage
	changes := container.AccountChanges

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
	err := storage.TX(context.Background(), func(ctx context.Context) error {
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
	deletion := &ProjectLogic{
		configs:      repository.NewConfigRepository(storage),
		structures:   repository.NewStructureRepository(storage),
		enums:        repository.NewConfigEnumRepository(storage),
		snapshots:    repository.NewSnapshotRepository(storage),
		environments: repository.NewEnvironmentRepository(storage),
		grants:       repository.NewEnvironmentPermissionRepository(storage),
		keys:         repository.NewProjectAPIKeyRepository(storage),
		invitations:  repository.NewProjectInvitationRepository(storage),
		imports:      repository.NewImportRecordRepository(storage),
		members:      repository.NewProjectMemberRepository(storage),
	}

	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `configs`").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectQuery("SELECT .* FROM `environments`").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectExec("DELETE FROM `import_records`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("DELETE FROM `snapshots`").WillReturnError(failure)
	mock.ExpectRollback()
	err := storage.TX(context.Background(), func(ctx context.Context) error {
		return deletion.removeChildren(ctx, 7)
	})
	require.ErrorIs(t, err, failure)
	require.NoError(t, mock.ExpectationsWereMet())
}
