package repository

import (
	"errors"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/yvvlee/kirby/server/proto/errs"
)

var ErrKeyConflict = errs.ErrorResourceKeyConflict("resource key conflict")

func keyConflict(resource string) error {
	return errs.ErrorResourceKeyConflict("%s key conflict", resource).WithMetadata(map[string]string{
		"resource": resource,
	})
}

// ClassifyKeyWriteError preserves duplicate-key classification for ORM writes.
func ClassifyKeyWriteError(resource string, err error) error {
	if err == nil {
		return nil
	}
	if isDuplicateKeyError(err) {
		return keyConflict(resource)
	}
	return WrapDatabaseError(err)
}

func isDuplicateKeyError(err error) bool {
	var mysqlError *mysql.MySQLError
	if errors.As(err, &mysqlError) && mysqlError.Number == 1062 {
		return true
	}
	var postgresError *pgconn.PgError
	return errors.As(err, &postgresError) && postgresError.Code == "23505"
}
