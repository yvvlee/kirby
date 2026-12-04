package logic

import (
	"database/sql/driver"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/lorm"
	"testing"
)

func newSmokeEngine(t *testing.T) (*infra.Storage, sqlmock.Sqlmock) {
	t.Helper()
	return newDialectSmokeEngine(t, "mysql")
}

func newDialectSmokeEngine(t *testing.T, dialect string) (*infra.Storage, sqlmock.Sqlmock) {
	t.Helper()
	dsn := uuid.NewString()
	db, mock, err := sqlmock.NewWithDSN(dsn)
	require.NoError(t, err)
	engine, err := lorm.NewEngine("sqlmock", dsn, lorm.WithDialectConfig(lorm.DefaultDialectConfig(dialect)), lorm.WithLogger(nil))
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = engine.Close()
		_ = db.Close()
	})
	return &infra.Storage{
		CoreDB: engine,
	}, mock
}

func smokeModelRows(t testing.TB, item interface {
	lorm.Model
	lorm.ModelFieldValueAccessor
}) *sqlmock.Rows {
	t.Helper()
	fields := item.LormModelDescriptor().Fields
	columns := make([]string, len(fields))
	values := make([]driver.Value, len(fields))
	for index, field := range fields {
		columns[index] = field.DBField
		value, err := driver.DefaultParameterConverter.ConvertValue(item.LormFieldValue(field.DBField))
		require.NoError(t, err)
		values[index] = value
	}
	return sqlmock.NewRows(columns).AddRow(values...)
}

// TestSmokeGeneratedSQL校验关键链式查询生成的SQL形状：环境作用域JOIN与受保护更新。
func testSetupLogic(storage *infra.Storage) *SetupLogic {
	return &SetupLogic{
		repo:         repository.NewSetupRepository(storage),
		users:        repository.NewUserRepository(storage),
		transactions: storage.CoreDB,
	}
}
