package repository

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/yvvlee/lorm"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

func TestImportInsertConflictCanBeReadAfterRollback(t *testing.T) {
	databases := []struct {
		driver string
		dsnEnv string
	}{
		{
			driver: "mysql",
			dsnEnv: "KIRBY_IMPORT_REPLAY_MYSQL_DSN",
		},
		{
			driver: "pgx",
			dsnEnv: "KIRBY_IMPORT_REPLAY_PGSQL_DSN",
		},
	}
	for _, database := range databases {
		t.Run(database.driver, func(t *testing.T) {
			testImportInsertRollback(t, database.driver, database.dsnEnv)
		})
	}
}

func testImportInsertRollback(t *testing.T, driver, dsnEnv string) {
	t.Helper()
	dsn := os.Getenv(dsnEnv)
	if dsn == "" {
		t.Skip("set " + dsnEnv + " to a database with Kirby tables")
	}
	engine, err := lorm.NewEngine(driver, dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close() })
	repo := NewImportRecordRepository(&infra.Storage{CoreDB: engine})
	request := claimRecordForSmoke()
	request.IdempotencyKey = uuid.NewString()
	t.Cleanup(func() {
		_, err := repo.Delete(context.Background(), request.ID)
		require.NoError(t, err)
	})
	ctx := context.Background()
	err = engine.TX(ctx, func(txctx context.Context) error {
		_, err := repo.Insert(txctx, request)
		if err != nil {
			return err
		}
		snapshotID := int64(42)
		result := `{"target_snapshot_id":42}`
		request.Status = model.ImportStatusSucceeded
		request.TargetSnapshotID = &snapshotID
		request.ResultJSON = &result
		_, err = repo.Update(txctx, request)
		return err
	})
	require.NoError(t, err)
	require.Positive(t, request.ID)
	verifyImportInsertRollback(t, ctx, repo, engine, request)
}

func verifyImportInsertRollback(t *testing.T, ctx context.Context, repo *ImportRecordRepositoryImpl, engine *lorm.Engine, request *model.ImportRecord) {
	t.Helper()
	retry := claimRecordForSmoke()
	retry.IdempotencyKey = request.IdempotencyKey
	err := engine.TX(ctx, func(txctx context.Context) error {
		_, err := repo.Insert(txctx, retry)
		return err
	})
	require.Error(t, err)
	require.True(t, isDuplicateKeyError(err))
	replayed, err := repo.FindByRequest(ctx, request.UserID, request.TargetEnvironmentID, request.IdempotencyKey)
	require.NoError(t, err)
	require.NotNil(t, replayed)
	require.Equal(t, request.ID, replayed.ID)
	require.Equal(t, model.ImportStatusSucceeded, replayed.Status)
	require.NotNil(t, replayed.TargetSnapshotID)
	require.Equal(t, int64(42), *replayed.TargetSnapshotID)
	assertRawJSONValue(t, replayed.ResultJSON, `{"target_snapshot_id":42}`)
}
