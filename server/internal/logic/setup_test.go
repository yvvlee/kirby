package logic

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/auth/password"
	"github.com/yvvlee/kirby/server/internal/auth/password/mock_password"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
)

type setupTestRepositoryFixture struct {
	*mock_repository.MockSetupRepository

	initialized bool
	statusErr   error
	createErr   error
	created     *model.User
	createCtx   context.Context
}

type setupTestUsersFixture struct {
	*mock_repository.MockUserRepository

	state *setupTestRepositoryFixture
}

type setupTestHasherFixture struct {
	*mock_password.MockHasher
	err error
}

func setupTestPasswordHasher(t *testing.T) password.Hasher {
	t.Helper()
	hasher, err := password.New(password.Params{
		MemoryKiB:   8 * 1024,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	})
	if err != nil {
		t.Fatal(err)
	}
	return hasher
}

func TestSetupStatusPropagatesDatabaseFailure(t *testing.T) {
	failure := errors.New("database unavailable")
	repo := &setupTestRepositoryFixture{statusErr: failure}

	container := wireTestContainer(t)

	repo.configure(t, container.SetupLogic.repo.(*mock_repository.MockSetupRepository))
	container.injectHasher(setupTestPasswordHasher(t))
	container.injectDirectTransactions()

	(&setupTestUsersFixture{state: repo}).configure(t, container.SetupLogic.users.(*mock_repository.MockUserRepository))
	setup := container.SetupLogic

	if _, err := setup.GetSetupStatus(context.Background()); !errors.Is(err, failure) {
		t.Fatalf("status error = %v", err)
	}
}

func TestSetupCreatesAdminWithHashedPasswordInsideTransaction(t *testing.T) {
	repo := &setupTestRepositoryFixture{}
	hasher := setupTestPasswordHasher(t)
	type transactionKey struct{}
	txctx := context.WithValue(context.Background(), transactionKey{}, true)
	called := false
	store := (func(_ context.Context, fn func(context.Context) error) error {
		called = true
		return fn(txctx)
	})

	container := wireTestContainer(t)

	repo.configure(t, container.SetupLogic.repo.(*mock_repository.MockSetupRepository))
	container.injectHasher(hasher)
	container.injectTransactions(store)

	(&setupTestUsersFixture{state: repo}).configure(t, container.SetupLogic.users.(*mock_repository.MockUserRepository))
	setup := container.SetupLogic

	if err := setup.CreateInitialAdmin(context.Background(), "owner", "Owner", "initial-password", "owner@example.com"); err != nil {
		t.Fatal(err)
	}
	if !called || repo.createCtx != txctx {
		t.Fatal("repository was called outside the setup transaction")
	}
	user := repo.created
	if user.Username != "owner" || user.Nickname != "Owner" || !user.Enabled || !user.IsSystemAdmin || user.MustChangePassword {
		t.Fatalf("unexpected initial administrator: %+v", user)
	}
	match, _, err := hasher.Verify(user.PasswordHash, "initial-password")
	if err != nil || !match {
		t.Fatalf("initial password was not hashed: match=%v err=%v", match, err)
	}
}

func TestSetupStopsBeforeTransactionWhenHashFails(t *testing.T) {
	failure := errors.New("random source unavailable")
	repo := &setupTestRepositoryFixture{}
	called := false
	store := (func(context.Context, func(context.Context) error) error {
		called = true
		return nil
	})

	container := wireTestContainer(t)

	repo.configure(t, container.SetupLogic.repo.(*mock_repository.MockSetupRepository))
	container.injectHasher(setupTestPasswordHasher(t))
	container.injectTransactions(store)

	(&setupTestUsersFixture{state: repo}).configure(t, container.SetupLogic.users.(*mock_repository.MockUserRepository))
	setup := container.SetupLogic

	setup = wireTestContainer(t).SetupLogic
	(&setupTestHasherFixture{err: failure}).configure(t, setup.passwords.(*mock_password.MockHasher))
	if err := setup.CreateInitialAdmin(context.Background(), "owner", "Owner", "initial-password", "owner@example.com"); !errors.Is(err, failure) {
		t.Fatalf("hash error = %v", err)
	}
	if called || repo.created != nil {
		t.Fatal("setup touched persistence after hashing failed")
	}
}

func TestSetupPropagatesTransactionAndAlreadyInitializedErrors(t *testing.T) {
	failure := errors.New("transaction commit failed")
	repo := &setupTestRepositoryFixture{}

	container := wireTestContainer(t)

	repo.configure(t, container.SetupLogic.repo.(*mock_repository.MockSetupRepository))
	container.injectHasher(setupTestPasswordHasher(t))
	container.injectTransactions((func(
		context.Context,
		func(context.Context) error,
	) error {
		return failure
	}))

	(&setupTestUsersFixture{state: repo}).configure(t, container.SetupLogic.users.(*mock_repository.MockUserRepository))
	setup := container.SetupLogic

	if err := setup.CreateInitialAdmin(context.Background(), "owner", "Owner", "initial-password", "owner@example.com"); !errors.Is(err, failure) {
		t.Fatalf("transaction error = %v", err)
	}
	if repo.created != nil {
		t.Fatal("repository called after transaction start failed")
	}
	repo.createErr = repository.ErrAlreadyInitialized
	container = wireTestContainer(t)
	setup = container.SetupLogic
	repo.configure(t, setup.repo.(*mock_repository.MockSetupRepository))
	container.injectHasher(setupTestPasswordHasher(t))
	container.injectDirectTransactions()
	if err := setup.CreateInitialAdmin(context.Background(), "owner", "Owner", "initial-password", "owner@example.com"); !errors.Is(err, repository.ErrAlreadyInitialized) {
		t.Fatalf("closed setup error = %v", err)
	}
}
func (state *setupTestRepositoryFixture) configure(t *testing.T, m *mock_repository.MockSetupRepository) {
	t.Helper()

	state.MockSetupRepository = m
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (*model.ApplicationSecrets, error) {
		return &model.ApplicationSecrets{AdminInitialized: state.initialized}, state.statusErr
	}).AnyTimes()
	m.EXPECT().Lock(gomock.Any()).DoAndReturn(func(context.Context) (*model.ApplicationSecrets, error) {
		return &model.ApplicationSecrets{AdminInitialized: state.initialized}, state.createErr
	}).AnyTimes()
	m.EXPECT().Update(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, *model.ApplicationSecrets) (int64, error) {
		return 1, nil
	}).AnyTimes()
}
func (state *setupTestUsersFixture) configure(t *testing.T, m *mock_repository.MockUserRepository) {
	t.Helper()

	state.MockUserRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, user *model.User) (int64, error) {
		state.state.created = user
		state.state.createCtx = ctx
		return 1, nil
	}).AnyTimes()
}
func (state *setupTestHasherFixture) configure(t *testing.T, m *mock_password.MockHasher) {
	t.Helper()

	state.MockHasher = m
	m.EXPECT().Hash(gomock.Any()).DoAndReturn(func(string) (string, error) {
		return "", state.err
	}).AnyTimes()
}
