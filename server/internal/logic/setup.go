package logic

import (
	"context"
	"fmt"

	"github.com/yvvlee/kirby/server/internal/auth/password"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
)

// SetupLogic creates the first administrator through the shared database lock.
type SetupLogic struct {
	users        repository.UserRepository
	repo         repository.SetupRepository
	passwords    password.Hasher
	transactions infra.Transactor
}

// NewSetupLogic wires first-run setup without process-local initialization state.
// Parameters: repo persists setup state; hasher hashes passwords; transactions runs atomic database operations.
// Returns: the initial administrator setup logic.
// Throws: none.
func NewSetupLogic(
	repo repository.SetupRepository,
	hasher password.Hasher,
	transactions infra.Transactor,
	users repository.UserRepository,
) *SetupLogic {
	return &SetupLogic{
		users:        users,
		repo:         repo,
		passwords:    hasher,
		transactions: transactions,
	}
}

// GetSetupStatus reads persistent state so every instance sees the same result.
// Parameters: ctx controls the database read.
// Returns: whether administrator setup has completed.
// Throws: the repository error when persistent state cannot be read.
func (l *SetupLogic) GetSetupStatus(ctx context.Context) (bool, error) {
	state, err := l.repo.Get(ctx, 1)
	if err != nil {
		return false, err
	}
	if state == nil {
		return false, fmt.Errorf("installation initialization state is missing")
	}
	return state.AdminInitialized, nil
}

// CreateInitialAdmin hashes credentials before acquiring the database setup lock.
// Parameters: ctx controls the transaction; username, nickname, and plainPassword are validated inputs.
// Returns: nil when the first administrator and permanent setup marker are committed.
// Throws: password hashing, transaction, repository, or already initialized errors.
func (l *SetupLogic) CreateInitialAdmin(ctx context.Context, username, nickname, plainPassword, email string) error {
	hash, err := l.passwords.Hash(plainPassword)
	if err != nil {
		return fmt.Errorf("hash initial administrator password: %w", err)
	}
	user := &model.User{
		Username:      username,
		Email:         email,
		Nickname:      nickname,
		PasswordHash:  hash,
		Enabled:       true,
		IsSystemAdmin: true,
	}
	return l.transactions.TX(ctx, func(txctx context.Context) error {
		return l.initialize(txctx, user)
	})
}

func (l *SetupLogic) initialize(ctx context.Context, user *model.User) error {
	state, err := l.repo.Lock(ctx, int64(1))
	if err != nil {
		return repository.WrapDatabaseError(err)
	}
	if state == nil {
		return fmt.Errorf("installation initialization state is missing")
	}
	if state.AdminInitialized {
		return repository.ErrAlreadyInitialized
	}
	if err := writeModel("initial administrator", l.users.Insert, ctx, user); err != nil {
		return err
	}
	state.AdminInitialized = true
	return writeModel("installation state", l.repo.Update, ctx, state)
}
