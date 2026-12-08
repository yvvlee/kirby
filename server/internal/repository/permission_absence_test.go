package repository

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"github.com/yvvlee/kirby/server/internal/model"
)

func TestPermissionIdentityMissingUser(t *testing.T) {
	db, mock := newSmokeEngine(t)
	mock.ExpectQuery("SELECT .* FROM `users`").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	identity, err := NewPermissionRepository(db).Identity(context.Background(), 7, 5)
	require.NoError(t, err)
	require.Equal(t, PermissionIdentity{}, identity)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPermissionIdentityMissingMembership(t *testing.T) {
	for _, environmentExists := range []bool{false, true} {
		t.Run(map[bool]string{false: "missing environment", true: "existing environment"}[environmentExists], func(t *testing.T) {
			checkMissingPermissionMembership(t, environmentExists)
		})
	}
}

func checkMissingPermissionMembership(t *testing.T, environmentExists bool) {
	t.Helper()
	db, mock := newSmokeEngine(t)
	mock.ExpectQuery("SELECT .* FROM `users`").WillReturnRows(smokeModelRows(t, &model.User{
		Meta:    model.Meta{ID: 7},
		Enabled: true,
	}))
	rows := sqlmock.NewRows([]string{"id"})
	if environmentExists {
		rows = smokeModelRows(t, &model.Environment{
			Meta: model.Meta{
				ID:      5,
				Version: 4,
			},
			Enabled: true,
		})
	}
	mock.ExpectQuery("SELECT .* FROM `environments`").WillReturnRows(rows)
	mock.ExpectQuery("SELECT .* FROM project_members pm").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	identity, err := NewPermissionRepository(db).Identity(context.Background(), 7, 5)
	require.NoError(t, err)
	require.False(t, identity.EnvironmentMember)
	require.Empty(t, identity.ProjectRole)
	require.Equal(t, environmentExists, identity.EnvironmentEnabled)
	if environmentExists {
		require.Equal(t, int64(5), identity.EnvironmentID)
		require.Equal(t, int64(4), identity.EnvironmentVersion)
	}
	require.NoError(t, mock.ExpectationsWereMet())
}
