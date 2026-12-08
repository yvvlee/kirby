package logic

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/auth/password/mock_password"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/permission/mock_permission"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
)

type userRepositoryFixture struct {
	*mock_repository.MockUserRepository

	created *model.User
	audit   *model.AuditLog
}

type userAuthorizerFixture struct {
	*mock_permission.MockAuthorizer
	allowed bool
}

type passwordHasherFixture struct {
	*mock_password.MockHasher
	input string
	hash  string
}

func TestCreateHashesPasswordAndWritesAudit(t *testing.T) {
	users := new(userRepositoryFixture)
	hasher := &passwordHasherFixture{hash: "$argon2id$hash"}

	container := wireTestContainer(t)

	(&accountAuditFixture{user: users}).configure(t, container.UserLogic.audits.(*mock_repository.MockAuditLogRepository))
	users.configure(t, container.UserLogic.users.(*mock_repository.MockUserRepository))
	(&userAuthorizerFixture{allowed: true}).configure(t, container.UserLogic.permissions.(*mock_permission.MockAuthorizer))
	hasher.configure(t, container.UserLogic.passwords.(*mock_password.MockHasher))
	container.injectDirectTransactions()
	logic := container.UserLogic

	actor := permission.Actor{
		UserID:    9,
		RequestID: "request-4",
	}
	created, err := logic.Create(context.Background(), &entity.UserCreateParam{
		Actor:         actor,
		Username:      "alice",
		Nickname:      "Alice",
		PlainPassword: "plain",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Id != 17 || hasher.input != "plain" || users.created.PasswordHash != hasher.hash || users.created.PasswordHash == hasher.input {
		t.Fatalf("password was not safely transformed: %#v", users.created)
	}
	if users.audit == nil || users.audit.EnvironmentID != nil || users.audit.Action != "user.create" || users.audit.RequestID != actor.RequestID || users.audit.ActorUserID == nil || *users.audit.ActorUserID != actor.UserID {
		t.Fatalf("unexpected audit: %#v", users.audit)
	}
}

func TestOrdinaryUserCannotCreateGlobalUser(t *testing.T) {
	users := new(userRepositoryFixture)
	hasher := &passwordHasherFixture{hash: "hash"}

	container := wireTestContainer(t)

	(&accountAuditFixture{user: users}).configure(t, container.UserLogic.audits.(*mock_repository.MockAuditLogRepository))
	users.configure(t, container.UserLogic.users.(*mock_repository.MockUserRepository))
	(&userAuthorizerFixture{}).configure(t, container.UserLogic.permissions.(*mock_permission.MockAuthorizer))
	hasher.configure(t, container.UserLogic.passwords.(*mock_password.MockHasher))
	container.injectDirectTransactions()
	logic := container.UserLogic

	_, err := logic.Create(context.Background(), &entity.UserCreateParam{
		Actor:         permission.Actor{UserID: 3},
		Username:      "alice",
		Nickname:      "Alice",
		PlainPassword: "plain",
	})
	if !errors.Is(err, permission.ErrForbidden) || users.created != nil || hasher.input != "" {
		t.Fatalf("unauthorized create error=%v user=%#v hash-input=%q", err, users.created, hasher.input)
	}
}

type accountAuditFixture struct {
	*mock_repository.MockAuditLogRepository

	user *userRepositoryFixture
}

func (state *userAuthorizerFixture) configure(t *testing.T, m *mock_permission.MockAuthorizer) {
	t.Helper()

	state.MockAuthorizer = m
	m.EXPECT().RequireSystem(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, int64, string) error {
		if state.allowed {
			return nil
		}
		return permission.ErrForbidden
	}).AnyTimes()
}
func (state *passwordHasherFixture) configure(t *testing.T, m *mock_password.MockHasher) {
	t.Helper()

	state.MockHasher = m
	m.EXPECT().Hash(gomock.Any()).DoAndReturn(func(value string) (string, error) {
		state.input = value
		return state.hash, nil
	}).AnyTimes()
}
func (state *accountAuditFixture) configure(t *testing.T, m *mock_repository.MockAuditLogRepository) {
	t.Helper()

	state.MockAuditLogRepository = m
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, audit *model.AuditLog) (int64, error) {
		state.user.audit = audit
		return 1, nil
	}).AnyTimes()
}
func (state *userRepositoryFixture) configure(t *testing.T, m *mock_repository.MockUserRepository) {
	t.Helper()

	state.MockUserRepository = m
	m.EXPECT().ListManagedUsers(gomock.Any()).DoAndReturn(func(context.Context) ([]model.User, error) {
		return nil, nil
	}).AnyTimes()
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, id any) (*model.User, error) {
		result := *state.created
		result.ID = id.(int64)
		return &result, nil
	}).AnyTimes()
	m.EXPECT().Insert(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, user *model.User) (rowsAffected int64, err error) {
		state.created = user
		state.created.ID = 17
		return 1, nil
	}).AnyTimes()
}
