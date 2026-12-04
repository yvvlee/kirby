package repository

import (
	"context"

	"github.com/yvvlee/lorm"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

type ApplicationSettingsRepository interface {
	Get(ctx context.Context, id any) (*model.ApplicationSettings, error)
	Update(ctx context.Context, item *model.ApplicationSettings) (int64, error)
}

type ApplicationSettingsRepositoryImpl struct {
	*lorm.Repository[*model.ApplicationSettings]
}

// NewApplicationSettingsRepository uses the shared database to keep settings consistent across servers.
// Parameters: dependencies provide persistence and authorization.
// Returns: the configured component.
// Throws: none; errors are returned.
func NewApplicationSettingsRepository(storage *infra.Storage) *ApplicationSettingsRepositoryImpl {
	return &ApplicationSettingsRepositoryImpl{Repository: storage.CoreDB.Repository[*model.ApplicationSettings]()}
}

var _ ApplicationSettingsRepository = (*ApplicationSettingsRepositoryImpl)(nil)
