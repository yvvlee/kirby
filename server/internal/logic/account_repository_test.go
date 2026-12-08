package logic

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
)

func TestLastEnabledSystemAdministratorCannotBeRemoved(t *testing.T) {
	admins := []model.User{
		{
			Meta:          model.Meta{ID: 7},
			Enabled:       true,
			IsSystemAdmin: true,
		},
	}
	if err := ensureSystemAdminSurvives(admins, 7); !errors.Is(err, repository.ErrLastSystemAdmin) {
		t.Fatalf("last administrator removal error = %v", err)
	}

	admins = append(admins, model.User{
		Meta:          model.Meta{ID: 8},
		Enabled:       true,
		IsSystemAdmin: true,
	})
	if err := ensureSystemAdminSurvives(admins, 7); err != nil {
		t.Fatalf("removing one of two administrators failed: %v", err)
	}
}

func TestDisabledAdministratorsDoNotSatisfyProtection(t *testing.T) {
	admins := []model.User{
		{
			Meta:          model.Meta{ID: 1},
			Enabled:       true,
			IsSystemAdmin: true,
		},
		{
			Meta:          model.Meta{ID: 2},
			Enabled:       false,
			IsSystemAdmin: true,
		},
	}
	if err := ensureSystemAdminSurvives(admins, 1); !errors.Is(err, repository.ErrLastSystemAdmin) {
		t.Fatalf("unusable administrators bypassed protection: %v", err)
	}
}

func TestUnknownLoginIdentifierReturnsNil(t *testing.T) {
	storage, mock := newSmokeEngine(t)
	mock.ExpectQuery("SELECT .* FROM `users`").WithArgs("unknown@example.test", "unknown@example.test").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	user, err := repository.NewUserRepository(storage).FindByIdentifier(context.Background(), "unknown@example.test")
	require.NoError(t, err)
	require.Nil(t, user)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestResetSystemAdminPasswordRejectsNonAdmin(t *testing.T) {
	storage, mock := newSmokeEngine(t)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `users`").WithArgs("member").WillReturnRows(sqlmock.NewRows([]string{
		"id",
		"created_by",
		"updated_by",
		"created_at",
		"updated_at",
		"version",
		"username",
		"email",
		"nickname",
		"password_hash",
		"enabled",
		"is_system_admin",
		"must_change_password",
		"last_login_at",
	}).AddRow(1, 0, 0, time.Now(), time.Now(), 1, "member", "member@example.test", "Member", "hash", true, false, false, nil))
	mock.ExpectRollback()

	container := wireTestContainer(t)
	container.AccountChanges.users = repository.NewUserRepository(storage)
	container.AccountChanges.sessions = repository.NewRefreshTokenRepository(storage)
	container.AccountChanges.transactor = storage
	err := container.AccountChanges.ResetSystemAdminPassword(context.Background(), "member", "hash")
	require.EqualError(t, err, "account is not a system administrator")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestResetSystemAdminPasswordRejectsMissingUser(t *testing.T) {
	storage, mock := newSmokeEngine(t)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `users`").WithArgs("missing").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectRollback()

	container := wireTestContainer(t)
	container.AccountChanges.users = repository.NewUserRepository(storage)
	container.AccountChanges.sessions = repository.NewRefreshTokenRepository(storage)
	container.AccountChanges.transactor = storage
	err := container.AccountChanges.ResetSystemAdminPassword(context.Background(), "missing", "hash")
	require.ErrorIs(t, err, repository.ErrUserNotFound)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestResetSystemAdminPasswordUpdatesHashAndRevokesSessions(t *testing.T) {
	storage, mock := newSmokeEngine(t)
	mock.ExpectBegin()
	rows := sqlmock.NewRows([]string{
		"id",
		"created_by",
		"updated_by",
		"created_at",
		"updated_at",
		"version",
		"username",
		"email",
		"nickname",
		"password_hash",
		"enabled",
		"is_system_admin",
		"must_change_password",
		"last_login_at",
	}).AddRow(1, 0, 0, time.Now(), time.Now(), 1, "admin", "admin@example.test", "Admin", "old-hash", true, true, false, nil)
	mock.ExpectQuery("SELECT .* FROM `users`").WithArgs("admin").WillReturnRows(rows)
	mock.ExpectExec("UPDATE `users`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE `refresh_tokens`").WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectCommit()

	container := wireTestContainer(t)
	container.AccountChanges.users = repository.NewUserRepository(storage)
	container.AccountChanges.sessions = repository.NewRefreshTokenRepository(storage)
	container.AccountChanges.transactor = storage
	err := container.AccountChanges.ResetSystemAdminPassword(context.Background(), "admin", "new-hash")
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestResetSystemAdminPasswordRollsBackWhenSessionRevocationFails(t *testing.T) {
	storage, mock := newSmokeEngine(t)
	failure := errors.New("session revocation failed")
	user := &model.User{
		Meta: model.Meta{
			ID:      1,
			Version: 1,
		},
		Username:      "admin",
		PasswordHash:  "old-hash",
		Enabled:       true,
		IsSystemAdmin: true,
	}
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `users`.*FOR UPDATE").WithArgs("admin").WillReturnRows(smokeModelRows(t, user))
	mock.ExpectExec("UPDATE `users`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE `refresh_tokens`").WillReturnError(failure)
	mock.ExpectRollback()

	container := wireTestContainer(t)
	container.AccountChanges.users = repository.NewUserRepository(storage)
	container.AccountChanges.sessions = repository.NewRefreshTokenRepository(storage)
	container.AccountChanges.transactor = storage
	changes := container.AccountChanges

	require.ErrorIs(t, changes.ResetSystemAdminPassword(context.Background(), "admin", "new-hash"), failure)
	require.NoError(t, mock.ExpectationsWereMet())
}
