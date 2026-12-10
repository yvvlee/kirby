package repository

import (
	"context"
	"errors"

	"github.com/yvvlee/kirby/server/proto/errs"
)

// WrapDatabaseError preserves cancellation and wraps storage failures with ErrDatabase.
func WrapDatabaseError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return errs.ErrorDatabaseError("database error").WithCause(err)
}

func modelValues[T any](rows []*T) []T {
	values := make([]T, len(rows))
	for index, row := range rows {
		values[index] = *row
	}
	return values
}
