package logic

import (
	"context"
	"fmt"
	"time"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
)

type ManagedUserUpdate struct {
	UserID      int64
	Nickname    string
	SystemAdmin bool
	Version     int64
	ActorID     int64
}

type ManagedUserStatusUpdate struct {
	UserID  int64
	Enabled bool
	Version int64
	ActorID int64
}

// AccountChanges coordinates account writes with administrator and session rules.
type AccountChanges struct {
	transactor infra.Transactor
	users      repository.UserRepository
	sessions   repository.RefreshTokenRepository
}

// NewAccountChanges shares the database engine so account resets own their transaction.
// Parameters: users persists accounts; sessions persists refresh tokens; transactor provides transactions.
// Returns: account mutation operations.
// Throws: none.
func NewAccountChanges(users repository.UserRepository, sessions repository.RefreshTokenRepository, transactor infra.Transactor) *AccountChanges {
	return &AccountChanges{
		transactor: transactor,
		users:      users,
		sessions:   sessions,
	}
}
func (l *AccountChanges) update(ctx context.Context, input ManagedUserUpdate) (*model.User, error) {
	user, err := l.loadVersion(ctx, input.UserID, input.Version)
	if err != nil {
		return nil, err
	}
	if user.Enabled && user.IsSystemAdmin && !input.SystemAdmin {
		if err := l.requireAnotherAdmin(ctx, user.ID); err != nil {
			return nil, err
		}
	}
	user.Nickname = input.Nickname
	user.IsSystemAdmin = input.SystemAdmin
	user.UpdatedBy = input.ActorID
	if err := writeModel("user", l.users.Update, ctx, user); err != nil {
		return nil, err
	}
	return user, nil
}
func (l *AccountChanges) status(ctx context.Context, input ManagedUserStatusUpdate) (*model.User, error) {
	user, err := l.loadVersion(ctx, input.UserID, input.Version)
	if err != nil {
		return nil, err
	}
	if user.Enabled && user.IsSystemAdmin && !input.Enabled {
		if err := l.requireAnotherAdmin(ctx, user.ID); err != nil {
			return nil, err
		}
	}
	user.Enabled = input.Enabled
	user.UpdatedBy = input.ActorID
	if err := writeModel("user", l.users.Update, ctx, user); err != nil {
		return nil, err
	}
	if !user.Enabled {
		if _, err := l.sessions.RevokeUser(ctx, user.ID, time.Now()); err != nil {
			return nil, err
		}
	}
	return user, nil
}
func (l *AccountChanges) password(ctx context.Context, userID int64, hash string, actorID int64) error {
	user, err := l.users.Lock(ctx, userID)
	if err != nil {
		return repository.WrapDatabaseError(err)
	}
	if user == nil {
		return repository.ErrUserNotFound
	}
	user.UpdatedBy = actorID
	return l.savePassword(ctx, user, hash)
}
func (l *AccountChanges) savePassword(ctx context.Context, user *model.User, hash string) error {
	user.PasswordHash = hash
	user.MustChangePassword = false
	if err := writeModel("user", l.users.Update, ctx, user); err != nil {
		return err
	}
	_, err := l.sessions.RevokeUser(ctx, user.ID, time.Now())
	return err
}
func (l *AccountChanges) loadVersion(ctx context.Context, userID, version int64) (*model.User, error) {
	user, err := l.users.Lock(ctx, userID)
	if err != nil {
		return nil, repository.WrapDatabaseError(err)
	}
	if user == nil {
		return nil, repository.ErrUserNotFound
	}
	if user.Version != version {
		return nil, repository.ErrUserVersionConflict
	}
	return user, nil
}
func (l *AccountChanges) requireAnotherAdmin(ctx context.Context, userID int64) error {
	admins, err := l.users.LockEnabledAdmins(ctx)
	if err != nil {
		return err
	}
	return ensureSystemAdminSurvives(admins, userID)
}

// ResetSystemAdminPassword changes credentials and revokes sessions without promoting accounts.
// Parameters: ctx controls the transaction; username selects the administrator; hash is the prepared password hash.
// Returns: an authorization or persistence error, or nil.
// Throws: none.
func (l *AccountChanges) ResetSystemAdminPassword(ctx context.Context, username, hash string) error {
	return l.transactor.TX(ctx, func(ctx context.Context) error {
		return l.resetSystemAdminPassword(ctx, username, hash)
	})
}

func (l *AccountChanges) resetSystemAdminPassword(ctx context.Context, username, hash string) error {
	user, err := l.users.LockByField(ctx, model.User_Cols().Username(), username)
	if err != nil {
		return repository.WrapDatabaseError(err)
	}
	if user == nil {
		return repository.ErrUserNotFound
	}
	if !user.IsSystemAdmin {
		return fmt.Errorf("account is not a system administrator")
	}
	return l.savePassword(ctx, user, hash)
}
func ensureSystemAdminSurvives(admins []model.User, removingID int64) error {
	remaining := 0
	for _, admin := range admins {
		if admin.ID != removingID && admin.Enabled && admin.IsSystemAdmin {
			remaining++
		}
	}
	if remaining == 0 {
		return repository.ErrLastSystemAdmin
	}
	return nil
}
