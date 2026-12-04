package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

func TestImportInsertReturnsDriverErrors(t *testing.T) {
	cases := []struct {
		dialect   string
		duplicate error
	}{
		{
			dialect:   "mysql",
			duplicate: &mysql.MySQLError{Number: 1062},
		},
		{
			dialect:   "pgx",
			duplicate: &pgconn.PgError{Code: "23505"},
		},
	}
	for _, test := range cases {
		t.Run(test.dialect, func(t *testing.T) {
			checkImportInsertErrors(t, test.dialect, test.duplicate)
		})
	}
}

func checkImportInsertErrors(t *testing.T, dialect string, duplicate error) {
	t.Helper()
	storage, mock := newDialectSmokeEngine(t, dialect)
	for _, failure := range []error{duplicate, errors.New("database unavailable")} {
		if dialect == "pgx" {
			mock.ExpectQuery("INSERT INTO").WillReturnError(failure)
		} else {
			mock.ExpectExec("INSERT INTO").WillReturnError(failure)
		}
		_, err := NewImportRecordRepository(storage).Insert(context.Background(), claimRecordForSmoke())
		require.ErrorIs(t, err, failure)
	}
	require.NoError(t, mock.ExpectationsWereMet())
}
