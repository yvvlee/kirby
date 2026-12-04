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
//
// Parameters: storage supplies the shared database engine.
// Returns: *ImportRecordRepositoryImpl.
// Throws: none.
func NewImportRecordRepository(storage *infra.Storage) *ImportRecordRepositoryImpl {
	return &ImportRecordRepositoryImpl{
		Repository: storage.CoreDB.Repository[*model.ImportRecord](),
	}
}

// FindByRequest reads the result associated with an import retry key.
// Parameters: ctx controls the read; userID, environmentID and key identify the request.
// Returns: the matching record, nil when absent, or a database error.
// Throws: none; errors are returned.
func (r *ImportRecordRepositoryImpl) FindByRequest(ctx context.Context, userID, environmentID int64, key string) (*model.ImportRecord, error) {
	fields := new(model.ImportRecord).LormCols()
	record, found, err := r.Engine().Query[*model.ImportRecord]().Where(builder.Eq{
		fields.UserID():              userID,
		fields.TargetEnvironmentID(): environmentID,
		fields.IdempotencyKey():      key,
	}).Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !found {
		return nil, nil
	}
	return record, nil
}

var _ ImportRecordRepository = (*ImportRecordRepositoryImpl)(nil)
