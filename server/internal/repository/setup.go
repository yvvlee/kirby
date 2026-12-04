package repository

import (
	"context"
	"errors"

	"github.com/yvvlee/lorm"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

// ErrAlreadyInitialized prevents the public setup endpoint from reopening.
var ErrAlreadyInitialized = errors.New("installation administrator already initialized")

// SetupRepository persists the installation's permanent initialization state.
type SetupRepository interface {
	Get(ctx context.Context, id any) (*model.ApplicationSecrets, error)
	Update(ctx context.Context, state *model.ApplicationSecrets) (int64, error)
	Lock(ctx context.Context) (*model.ApplicationSecrets, error)
}

// SetupRepositoryImpl serializes administrator initialization across instances.
type SetupRepositoryImpl struct {
	*lorm.Repository[*model.ApplicationSecrets]
}

// NewSetupRepository shares the database transaction used by the caller.
//
// Parameters: storage supplies the relational database.
// Returns: the installation setup repository.
// Throws: none.
func NewSetupRepository(storage *infra.Storage) *SetupRepositoryImpl {
	return &SetupRepositoryImpl{
		Repository: storage.CoreDB.Repository[*model.ApplicationSecrets](),
	}
}

// Lock serializes first-run setup across application instances.
// Parameters: ctx carries the caller's transaction.
// Returns: the locked installation state, nil when absent, or a database error.
// Throws: none.
func (r *SetupRepositoryImpl) Lock(ctx context.Context) (*model.ApplicationSecrets, error) {
	state, _, err := r.Engine().Query[*model.ApplicationSecrets]().ID(1).Suffix("FOR UPDATE").Get(ctx)
	return state, WrapDatabaseError(err)
}
