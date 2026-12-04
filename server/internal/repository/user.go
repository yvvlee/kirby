package repository

import (
	"context"
	"errors"
	"time"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
)

var (
	ErrUserNotFound        = errors.New("user not found")
	ErrLastSystemAdmin     = errors.New("cannot remove the last enabled system administrator")
	ErrUserVersionConflict = errors.New("user version conflict")
	ErrUserListLimit       = errors.New("user list exceeds fixed limit")
)

const managedUserListLimit = 1000

// UserRepository 读写本地管理员身份。
type UserRepository interface {
	Update(ctx context.Context, user *model.User) (int64, error)
	LockByID(ctx context.Context, userID int64) (*model.User, error)
	LockByUsername(ctx context.Context, username string) (*model.User, error)
	LockEnabledAdmins(ctx context.Context) ([]model.User, error)
	TouchLogin(ctx context.Context, userID int64, at time.Time) (int64, error)
	Get(ctx context.Context, id any) (*model.User, error)
	Insert(ctx context.Context, item *model.User) (int64, error)
	FindByIdentifier(ctx context.Context, identifier string) (*model.User, error)
	ListManagedUsers(ctx context.Context) ([]model.User, error)
	UpdatePasswordHash(ctx context.Context, userID int64, previousHash, nextHash string) (rowsAffected int64, err error)
}

type UserRepositoryImpl struct {
	*lorm.Repository[*model.User]
}

// NewUserRepository binds the UserRepository to the application database.
//
// Parameters: storage supplies the shared CoreDB engine and its transaction context.
// Returns: the configured UserRepository.
// Throws: none.
func NewUserRepository(storage *infra.Storage) *UserRepositoryImpl {
	return &UserRepositoryImpl{
		Repository: storage.CoreDB.Repository[*model.User](),
	}
}

// ListManagedUsers returns active users in ascending ID order with a fixed management-list limit.
//
// Parameters: ctx controls the database read.
// Returns: active users; ErrUserListLimit when more than 1000 users exist, or the database error.
// Throws: none; failures are returned as errors.
func (r *UserRepositoryImpl) ListManagedUsers(ctx context.Context) ([]model.User, error) {
	fields := new(model.User).LormCols()
	users, err := r.Engine().Query[*model.User]().
		Asc(fields.ID()).Limit(managedUserListLimit + 1).Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if len(users) > managedUserListLimit {
		return nil, ErrUserListLimit
	}
	return modelValues(users), nil
}

// FindByIdentifier loads an account by its username or email.
// FindByIdentifier resolves username or normalized email to the same account.
// Parameters: ctx carries cancellation and identity; remaining inputs identify the requested operation.
// Returns: the operation result or an error when authorization or persistence fails.
// Throws: none; errors are returned.
func (r *UserRepositoryImpl) FindByIdentifier(ctx context.Context, identifier string) (*model.User, error) {
	fields := new(model.User).LormCols()
	user, found, err := r.Engine().Query[*model.User]().Where(builder.Or{
		builder.Eq{fields.Username(): identifier},
		builder.Eq{fields.Email(): identifier},
	}).Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if !found {
		return nil, nil
	}
	return user, nil
}

// UpdatePasswordHash guards a password-hash upgrade against concurrent account changes.
//
// Parameters: ctx controls the write; userID identifies the account; previousHash is the expected hash; nextHash is the replacement.
// Returns: rowsAffected after one enabled account changes, ErrUserVersionConflict, or a database error.
// Throws: none; failures are returned as errors.
func (r *UserRepositoryImpl) UpdatePasswordHash(ctx context.Context, userID int64, previousHash, nextHash string) (rowsAffected int64, err error) {
	fields := new(model.User).LormCols()
	rowsAffected, err = r.Engine().Update[*model.User]().ID(userID).
		Where(builder.Eq{
			fields.PasswordHash(): previousHash,
			fields.Enabled():      true,
		}).
		Set(fields.Version(), builder.Expr("version + 1")).
		SetMap(map[string]any{
			fields.PasswordHash(): nextHash,
			fields.UpdatedAt():    time.Now(),
		}).Exec(ctx)
	if err != nil {
		err = WrapDatabaseError(err)
		return
	}
	if rowsAffected != 1 {
		err = ErrUserVersionConflict
		return
	}
	return
}

var _ UserRepository = (*UserRepositoryImpl)(nil)

// LockByID serializes account edits.
// Parameters: ctx carries the transaction; userID selects the account.
// Returns: the locked account, nil when absent, or a database error.
// Throws: none.
func (r *UserRepositoryImpl) LockByID(ctx context.Context, userID int64) (*model.User, error) {
	user, _, err := r.Engine().Query[*model.User]().ID(userID).Suffix("FOR UPDATE").Get(ctx)
	return user, WrapDatabaseError(err)
}

// LockByUsername serializes administrator password resets.
// Parameters: ctx carries the transaction; username selects the account.
// Returns: the locked account, nil when absent, or a database error.
// Throws: none.
func (r *UserRepositoryImpl) LockByUsername(ctx context.Context, username string) (*model.User, error) {
	user, _, err := r.Engine().Query[*model.User]().Where(builder.Eq{"username": username}).Suffix("FOR UPDATE").Get(ctx)
	return user, WrapDatabaseError(err)
}

// LockEnabledAdmins locks up to two enabled administrators in a stable order.
// Parameters: ctx carries the transaction.
// Returns: the locked accounts or a database error.
// Throws: none.
func (r *UserRepositoryImpl) LockEnabledAdmins(ctx context.Context) ([]model.User, error) {
	users, err := r.Engine().Query[*model.User]().Where(builder.Eq{
		"enabled":         true,
		"is_system_admin": true,
	}).Asc("id").Limit(2).Suffix("FOR UPDATE").Find(ctx)
	return modelValues(users), WrapDatabaseError(err)
}

// TouchLogin records login time only while the account remains enabled.
// Parameters: ctx carries the transaction; userID selects the account; at is the login time.
// Returns: the affected row count or a database error.
// Throws: none.
func (r *UserRepositoryImpl) TouchLogin(ctx context.Context, userID int64, at time.Time) (int64, error) {
	rows, err := r.Engine().Update[*model.User]().ID(userID).Where(builder.Eq{"enabled": true}).SetMap(map[string]any{
		"last_login_at": at,
		"updated_at":    at,
	}).Exec(ctx)
	return rows, WrapDatabaseError(err)
}
