package logic

import (
	"context"

	"github.com/yvvlee/kirby/server/internal/repository"
)

// writeModel keeps write-result policy out of repositories that embed lorm CRUD.
func writeModel[T any](resource string, write func(context.Context, T) (int64, error), ctx context.Context, item T) error {
	rows, err := write(ctx, item)
	if err != nil {
		return repository.ClassifyKeyWriteError(resource, err)
	}
	if rows == 0 {
		return repository.Unchanged(resource)
	}
	return nil
}

func deleteModel(resource string, remove func(context.Context, any) (int64, error), ctx context.Context, id int64) error {
	return writeModel(resource, remove, ctx, any(id))
}

// replacementScope carries the parent and actor shared by a schema replacement.
type replacementScope struct {
	environmentID int64
	configID      int64
	actorID       int64
}
