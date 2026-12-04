package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"github.com/yvvlee/kirby/server/internal/infra"
)

func TestQueriesDistinguishAbsenceFromDatabaseFailure(t *testing.T) {
	for _, test := range absentQueryCases() {
		t.Run(test.name, func(t *testing.T) {
			checkAbsentQuery(t, test.query)
		})
	}
}

func checkAbsentQuery(t *testing.T, query func(context.Context, *infra.Storage) (any, error)) {
	t.Helper()
	storage, mock := newSmokeEngine(t)
	mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	result, err := query(context.Background(), storage)
	require.NoError(t, err)
	require.Nil(t, result)
	failure := errors.New("database disconnected")
	mock.ExpectQuery("SELECT").WillReturnError(failure)
	_, err = query(context.Background(), storage)
	require.ErrorIs(t, err, failure)
	require.NoError(t, mock.ExpectationsWereMet())
}

type absentQueryCase struct {
	name  string
	query func(context.Context, *infra.Storage) (any, error)
}

func absentQueryCases() []absentQueryCase {
	return []absentQueryCase{
		{
			name: "project",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewProjectRepository(storage).FindByID(ctx, 1, 2)
			},
		},
		{
			name: "locked project",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewProjectRepository(storage).LockByID(ctx, 1, 2)
			},
		},
		{
			name: "config",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewConfigRepository(storage).FindByID(ctx, 1, 2)
			},
		},
		{
			name: "locked config",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewConfigRepository(storage).LockByID(ctx, 1, 2)
			},
		},
		{
			name: "snapshot",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewSnapshotRepository(storage).FindByID(ctx, 1, 2)
			},
		},
		{
			name: "locked snapshot",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewSnapshotRepository(storage).LockByID(ctx, 1, 2)
			},
		},
		{
			name: "current snapshot",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewSnapshotRepository(storage).FindCurrentForConfig(ctx, 1, 2)
			},
		},
		{
			name: "released snapshot",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewSnapshotRepository(storage).FindReleasedForConfig(ctx, 1, 2)
			},
		},
		{
			name: "any snapshot",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewSnapshotRepository(storage).FindAnyForConfig(ctx, 1, 2)
			},
		},
		{
			name: "API key",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewProjectAPIKeyRepository(storage).FindByID(ctx, 1, 2, 3)
			},
		},
		{
			name: "locked API key",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewProjectAPIKeyRepository(storage).LockByID(ctx, 1, 2, 3)
			},
		},
		{
			name: "runtime credential",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewProjectAPIKeyRepository(storage).LockRuntimeCredential(ctx, []byte("hash"))
			},
		},
		{
			name: "runtime project",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewProjectRepository(storage).FindRuntimeProject(ctx, 1, 2)
			},
		},
		{
			name: "runtime config",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewConfigRepository(storage).FindRuntimeConfig(ctx, 1, 2, "key")
			},
		},
		{
			name: "runtime snapshot",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewSnapshotRepository(storage).FindReleasedSnapshot(ctx, 1, 2)
			},
		},
		{
			name: "member",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewProjectMemberRepository(storage).Get(ctx, 1, 2)
			},
		},
		{
			name: "locked member",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewProjectMemberRepository(storage).GetForUpdate(ctx, 1, 2)
			},
		},
		{
			name: "invitation",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewProjectInvitationRepository(storage).GetActive(ctx, []byte("hash"), time.Now())
			},
		},
		{
			name: "user",
			query: func(ctx context.Context, storage *infra.Storage) (any, error) {
				return NewUserRepository(storage).FindByIdentifier(ctx, "unknown")
			},
		},
	}
}
