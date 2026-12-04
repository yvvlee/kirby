package repository

import (
	"context"
	"time"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

type ProjectAPIKeyRepository interface {
	Update(ctx context.Context, item *model.ProjectAPIKey) (int64, error)
	DeleteByField(ctx context.Context, field string, value any) (int64, error)
	Insert(ctx context.Context, item *model.ProjectAPIKey) (int64, error)
	List(ctx context.Context, environmentID, projectID int64) ([]model.ProjectAPIKey, error)
	FindByID(ctx context.Context, environmentID, projectID, keyID int64) (*model.ProjectAPIKey, error)
	LockByID(ctx context.Context, environmentID, projectID, keyID int64) (*model.ProjectAPIKey, error)
	LockRuntimeCredential(ctx context.Context, secretHash []byte) (*model.ProjectAPIKey, error)
	MarkUsed(ctx context.Context, secretHash []byte, usedAt time.Time) (rowsAffected int64, err error)
}

type ProjectAPIKeyRepositoryImpl struct {
	*lorm.Repository[*model.ProjectAPIKey]
}

// NewProjectAPIKeyRepository binds the ProjectAPIKeyRepository to the application database.
//
// Parameters: storage supplies the shared CoreDB engine and its transaction context.
// Returns: the configured ProjectAPIKeyRepository.
// Throws: none.
func NewProjectAPIKeyRepository(storage *infra.Storage) *ProjectAPIKeyRepositoryImpl {
	return &ProjectAPIKeyRepositoryImpl{
		Repository: storage.CoreDB.Repository[*model.ProjectAPIKey](),
	}
}

// List lists credentials only through a live project and environment association.
//
// Parameters: ctx controls the read; environmentID and projectID define the scope.
// Returns: credentials ordered by descending ID, or a database error.
// Throws: none; failures are returned as errors.
func (r *ProjectAPIKeyRepositoryImpl) List(ctx context.Context, environmentID, projectID int64) ([]model.ProjectAPIKey, error) {
	items, err := r.scope().Where(builder.Eq{
		"e.id": environmentID,
		"p.id": projectID,
	}).Desc("k.id").Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return modelValues(items), nil
}

// FindByID keeps credential existence private outside its environment and project.
//
// Parameters: ctx controls the read; environmentID, projectID, and keyID identify the scoped credential.
// Returns: the credential, nil for missing or foreign resources, or a database error.
// Throws: none; failures are returned as errors.
func (r *ProjectAPIKeyRepositoryImpl) FindByID(ctx context.Context, environmentID, projectID, keyID int64) (*model.ProjectAPIKey, error) {
	key, found, err := r.scope().Where(builder.Eq{
		"e.id": environmentID,
		"p.id": projectID,
		"k.id": keyID,
	}).Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !found {
		return nil, nil
	}
	return key, nil
}

// LockByID locks a scoped credential so competing rotation and revocation serialize.
//
// Parameters: ctx carries the transaction; environmentID, projectID, and keyID identify the scoped credential.
// Returns: the locked credential, nil when absent, or a database error.
// Throws: none; failures are returned as errors.
func (r *ProjectAPIKeyRepositoryImpl) LockByID(ctx context.Context, environmentID, projectID, keyID int64) (*model.ProjectAPIKey, error) {
	key, found, err := r.scope().Where(builder.Eq{
		"e.id": environmentID,
		"p.id": projectID,
		"k.id": keyID,
	}).Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !found {
		return nil, nil
	}
	return key, nil
}

// LockRuntimeCredential prevents rotation and revocation from racing an authenticated runtime read.
//
// Parameters: ctx carries the runtime transaction; secretHash selects the credential.
// Returns: the locked credential, nil when absent, or a database error.
// Throws: none; failures are returned as errors.
func (r *ProjectAPIKeyRepositoryImpl) LockRuntimeCredential(ctx context.Context, secretHash []byte) (*model.ProjectAPIKey, error) {
	key, found, err := r.Engine().Query[*model.ProjectAPIKey]().
		Where(builder.Eq{new(model.ProjectAPIKey).LormCols().SecretHash(): secretHash}).Suffix("FOR UPDATE").Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !found {
		return nil, nil
	}
	return key, nil
}

// MarkUsed keeps usage timestamps monotonic without reviving revoked credentials.
//
// Parameters: ctx controls the write; secretHash selects the credential; usedAt is the observed access time.
// Returns: rowsAffected when the timestamp advanced, 0 when already newer or revoked, or a database error.
// Throws: none; failures are returned as errors.
func (r *ProjectAPIKeyRepositoryImpl) MarkUsed(ctx context.Context, secretHash []byte, usedAt time.Time) (rowsAffected int64, err error) {
	usedAt = usedAt.UTC()
	fields := new(model.ProjectAPIKey).LormCols()
	rowsAffected, err = r.Engine().Update[*model.ProjectAPIKey]().Where(builder.And{
		builder.Eq{
			fields.SecretHash(): secretHash,
		},
		builder.IsNull(fields.RevokedAt()),
	}).Where(builder.Or{
		builder.IsNull(fields.LastUsedAt()),
		builder.Lt(fields.LastUsedAt(), usedAt),
	}).SetMap(map[string]any{
		fields.LastUsedAt(): usedAt,
		fields.UpdatedAt():  usedAt,
	}).Exec(ctx)
	if err != nil {
		err = WrapDatabaseError(err)
	}
	return
}

var _ ProjectAPIKeyRepository = (*ProjectAPIKeyRepositoryImpl)(nil)

// scope selects only this model’s columns so joined rows cannot overwrite its fields.
func (r *ProjectAPIKeyRepositoryImpl) scope() *lorm.SelectStmt[*model.ProjectAPIKey] {
	return r.Engine().Query[*model.ProjectAPIKey]().Select("k.*").From("project_api_keys AS k").
		InnerJoin("projects AS p ON p.id = k.project_id").
		InnerJoin("environments AS e ON e.project_id = p.id AND e.id = k.environment_id")
}
