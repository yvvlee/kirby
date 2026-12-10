package repository

import (
	"context"

	"github.com/yvvlee/lorm"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	errorsv1 "github.com/yvvlee/kirby/server/proto/errors"
)

// ErrAlreadyInitialized prevents the public setup endpoint from reopening.
var ErrAlreadyInitialized = errorsv1.ErrorSetupAlreadyInitialized("administrator setup is already complete")

// SetupRepository persists the installation's permanent initialization state.
type SetupRepository interface {
	Get(ctx context.Context, id any) (*model.ApplicationSecrets, error)
	Update(ctx context.Context, state *model.ApplicationSecrets) (int64, error)
	Lock(ctx context.Context, id any) (*model.ApplicationSecrets, error)
}

// SetupRepositoryImpl serializes administrator initialization across instances.
type SetupRepositoryImpl struct {
	*lorm.Repository[*model.ApplicationSecrets]
}

// NewSetupRepository binds SetupRepository to the shared database engine.
func NewSetupRepository(db *infra.DB) *SetupRepositoryImpl {
	return &SetupRepositoryImpl{
		Repository: db.Repository[*model.ApplicationSecrets](),
	}
}

var _ SetupRepository = (*SetupRepositoryImpl)(nil)
