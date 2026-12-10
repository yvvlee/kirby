package repository

import (
	"context"
	"errors"

	errorsv1 "github.com/yvvlee/kirby/server/proto/errors"
)

// WrapDatabaseError preserves cancellation and wraps storage failures with ErrDatabase.
func WrapDatabaseError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return errorsv1.ErrorDatabaseError("database error").WithCause(err)
}

func modelValues[T any](rows []*T) []T {
	values := make([]T, len(rows))
	for index, row := range rows {
		values[index] = *row
	}
	return values
}
