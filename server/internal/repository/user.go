package repository

import (
	"context"
	"time"

	"github.com/yvvlee/lorm"
	"github.com/yvvlee/lorm/builder"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	errorsv1 "github.com/yvvlee/kirby/server/proto/errors"
)

var (
	ErrUserNotFound = errorsv1.ErrorResourceNotFound("user not found").WithMetadata(map[string]string{
		"resource": "user",
	})
	ErrLastSystemAdmin     = errorsv1.ErrorLastSystemAdmin("cannot remove the last enabled system administrator")
	ErrUserVersionConflict = errorsv1.ErrorResourceVersionConflict("user version conflict").WithMetadata(map[string]string{
		"resource": "user",
	})
	ErrUserListLimit = errorsv1.ErrorUserListLimitExceeded("user list exceeds fixed limit")
)

const managedUserListLimit = 1000

// UserRepository reads and writes local user accounts.
type UserRepository interface {
	Update(ctx context.Context, user *model.User) (int64, error)
	Lock(ctx context.Context, id any) (*model.User, error)
	LockByField(ctx context.Context, field string, value any) (*model.User, error)
	LockEnabledAdmins(ctx context.Context) ([]model.User, error)
	TouchLogin(ctx context.Context, userID int64, at time.Time) (int64, error)
	Get(ctx context.Context, id any) (*model.User, error)
	Insert(ctx context.Context, item *model.User) (int64, error)
	FindByIdentifier(ctx context.Context, identifier string) (*model.User, error)
	ListManagedUsers(ctx context.Context) ([]model.User, error)
}

type UserRepositoryImpl struct {
	*lorm.Repository[*model.User]
}

// NewUserRepository binds UserRepository to the shared database engine.
func NewUserRepository(db *infra.DB) *UserRepositoryImpl {
	return &UserRepositoryImpl{
		Repository: db.Repository[*model.User](),
	}
}

// ListManagedUsers returns active users in ascending ID order with a fixed management-list limit.
func (r *UserRepositoryImpl) ListManagedUsers(ctx context.Context) ([]model.User, error) {
	fields := model.User_Cols()
	users, err := r.QueryStmt().Asc(fields.ID()).Limit(managedUserListLimit + 1).Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	if len(users) > managedUserListLimit {
		return nil, ErrUserListLimit
	}
	return modelValues(users), nil
}

// FindByIdentifier loads an account by its username or normalized email.
func (r *UserRepositoryImpl) FindByIdentifier(ctx context.Context, identifier string) (*model.User, error) {
	fields := model.User_Cols()
	user, err := r.QueryStmt().Where(builder.Or{
		builder.Eq{fields.Username(): identifier},
		builder.Eq{fields.Email(): identifier},
	}).Get(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return user, nil
}

// LockEnabledAdmins locks up to two enabled administrators in ascending ID order.
func (r *UserRepositoryImpl) LockEnabledAdmins(ctx context.Context) ([]model.User, error) {
	fields := model.User_Cols()
	users, err := r.QueryStmt().Where(builder.Eq{
		fields.Enabled():       true,
		fields.IsSystemAdmin(): true,
	}).Asc(fields.ID()).Limit(2).Suffix("FOR UPDATE").Find(ctx)
	if err != nil {
		return nil, WrapDatabaseError(err)
	}
	return modelValues(users), nil
}

// TouchLogin records login time only while the account remains enabled.
func (r *UserRepositoryImpl) TouchLogin(ctx context.Context, userID int64, at time.Time) (int64, error) {
	fields := model.User_Cols()
	rows, err := r.UpdateStmt().ID(userID).Where(builder.Eq{fields.Enabled(): true}).SetMap(map[string]any{
		fields.LastLoginAt(): at,
		fields.UpdatedAt():   at,
	}).Exec(ctx)
	if err != nil {
		return 0, WrapDatabaseError(err)
	}
	return rows, nil
}

var _ UserRepository = (*UserRepositoryImpl)(nil)
