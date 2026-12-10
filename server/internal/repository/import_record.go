package repository

import (
	"context"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

type ImportRecordRepository interface {
	DeleteByField(ctx context.Context, field string, value any) (int64, error)
	Insert(ctx context.Context, record *model.ImportRecord) (int64, error)
	FindByRequest(ctx context.Context, userID, environmentID int64, key string) (*model.ImportRecord, error)
	Update(ctx context.Context, item *model.ImportRecord) (int64, error)
}

type ImportRecordRepositoryImpl struct {
	*lorm.Repository[*model.ImportRecord]
}

// NewImportRecordRepository creates ImportRecordRepositoryImpl with its shared database engine.
func NewImportRecordRepository(db *infra.DB) *ImportRecordRepositoryImpl {
	return &ImportRecordRepositoryImpl{
		Repository: db.Repository[*model.ImportRecord](),
	}
}

// FindByRequest reads the result associated with an import idempotency key.
func (r *ImportRecordRepositoryImpl) FindByRequest(ctx context.Context, userID, environmentID int64, key string) (*model.ImportRecord, error) {
	fields := model.ImportRecord_Cols()
	record, err := r.QueryStmt().Where(builder.Eq{
		fields.UserID():              userID,
		fields.TargetEnvironmentID(): environmentID,
		fields.IdempotencyKey():      key,
	}).Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return record, nil
}

var _ ImportRecordRepository = (*ImportRecordRepositoryImpl)(nil)
