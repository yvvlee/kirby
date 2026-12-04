package repository

import (
	"context"

	"github.com/yvvlee/lorm"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

type AuditLogRepository interface {
	Insert(ctx context.Context, log *model.AuditLog) (int64, error)
}

type AuditLogRepositoryImpl struct {
	*lorm.Repository[*model.AuditLog]
}

// NewAuditLogRepository creates AuditLogRepositoryImpl with its shared database engine.
//
// Parameters: storage supplies the shared database engine.
// Returns: *AuditLogRepositoryImpl.
// Throws: none.
func NewAuditLogRepository(storage *infra.Storage) *AuditLogRepositoryImpl {
	return &AuditLogRepositoryImpl{
		Repository: storage.CoreDB.Repository[*model.AuditLog](),
	}
}

var _ AuditLogRepository = (*AuditLogRepositoryImpl)(nil)
