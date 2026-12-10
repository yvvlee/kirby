package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

func TestQueriesDistinguishAbsenceFromDatabaseFailure(t *testing.T) {
	for _, test := range absentQueryCases() {
		t.Run(test.name, func(t *testing.T) {
			checkAbsentQuery(t, test)
		})
	}
}

func checkAbsentQuery(t *testing.T, tc absentQueryCase) {
	t.Helper()
	storage, mock := newSmokeEngine(t)
	run := func(ctx context.Context) (any, error) {
		if !tc.inTx {
			return tc.query(ctx, storage)
		}
		var result any
		err := storage.TX(ctx, func(txctx context.Context) error {
			var err error
			result, err = tc.query(txctx, storage)
			return err
		})
		return result, err
	}
	if tc.inTx {
		mock.ExpectBegin()
	}
	mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	if tc.inTx {
		mock.ExpectCommit()
	}
	result, err := run(context.Background())
	require.NoError(t, err)
	require.Nil(t, result)
	failure := errors.New("database disconnected")
	if tc.inTx {
		mock.ExpectBegin()
	}
	mock.ExpectQuery("SELECT").WillReturnError(failure)
	if tc.inTx {
		mock.ExpectRollback()
	}
	_, err = run(context.Background())
	require.ErrorIs(t, err, failure)
	require.NoError(t, mock.ExpectationsWereMet())
}

type absentQueryCase struct {
	name  string
	inTx  bool
	query func(context.Context, *infra.DB) (any, error)
}

func absentQueryCases() []absentQueryCase {
	return []absentQueryCase{
		{
			name: "project",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewProjectRepository(storage).FindByID(ctx, 1, 2)
			},
		},
		{
			name: "locked project",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewProjectRepository(storage).LockByID(ctx, 1, 2)
			},
		},
		{
			name: "config",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewConfigRepository(storage).FindByID(ctx, 1, 2)
			},
		},
		{
			name: "locked config",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewConfigRepository(storage).LockByID(ctx, 1, 2)
			},
		},
		{
			name: "snapshot",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewSnapshotRepository(storage).FindByID(ctx, 1, 2)
			},
		},
		{
			name: "locked snapshot",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewSnapshotRepository(storage).LockByID(ctx, 1, 2)
			},
		},
		{
			name: "current snapshot",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewSnapshotRepository(storage).FindCurrentForConfig(ctx, 1, 2)
			},
		},
		{
			name: "released snapshot",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewSnapshotRepository(storage).FindReleasedForConfig(ctx, 1, 2)
			},
		},
		{
			name: "any snapshot",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewSnapshotRepository(storage).FindAnyForConfig(ctx, 1, 2)
			},
		},
		{
			name: "API key",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewProjectAPIKeyRepository(storage).FindByID(ctx, 1, 2, 3)
			},
		},
		{
			name: "locked API key",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewProjectAPIKeyRepository(storage).LockByID(ctx, 1, 2, 3)
			},
		},
		{
			name: "runtime credential",
			inTx: true,
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewProjectAPIKeyRepository(storage).LockByField(ctx, model.ProjectAPIKey_Cols().SecretHash(), []byte("hash"))
			},
		},
		{
			name: "runtime project",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewProjectRepository(storage).FindRuntimeProject(ctx, 1, 2)
			},
		},
		{
			name: "runtime config",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewConfigRepository(storage).FindRuntimeConfig(ctx, 1, 2, "key")
			},
		},
		{
			name: "runtime snapshot",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewSnapshotRepository(storage).FindReleasedSnapshot(ctx, 1, 2)
			},
		},
		{
			name: "member",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewProjectMemberRepository(storage).Get(ctx, 1, 2)
			},
		},
		{
			name: "locked member",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewProjectMemberRepository(storage).GetForUpdate(ctx, 1, 2)
			},
		},
		{
			name: "invitation",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewProjectInvitationRepository(storage).GetActive(ctx, []byte("hash"), time.Now())
			},
		},
		{
			name: "user",
			query: func(ctx context.Context, storage *infra.DB) (any, error) {
				return NewUserRepository(storage).FindByIdentifier(ctx, "unknown")
			},
		},
	}
}
