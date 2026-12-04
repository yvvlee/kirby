package logic

import (
	"context"
	"errors"
	"testing"

	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
)

type fakeUserRepository struct {
	repository.UserRepository
	created *model.User
	audit   *model.AuditLog
}

func (*fakeUserRepository) ListManagedUsers(context.Context) ([]model.User, error) { return nil, nil }
func (f *fakeUserRepository) Get(_ context.Context, id any) (*model.User, error) {
	result := *f.created
	result.ID = id.(int64)
	return &result, nil
}
func (f *fakeUserRepository) Insert(_ context.Context, user *model.User) (rowsAffected int64, err error) {
	f.created = user
	f.created.ID = 17
	return 1, nil
}

func userTestStorage() TransactionRunner {
	return directTransactions{}
}

type fakeUserAuthorizer struct{ allowed bool }

func (f *fakeUserAuthorizer) RequireSystem(context.Context, int64, string) error {
	if f.allowed {
		return nil
	}
	return permission.ErrForbidden
}

type fakePasswordHasher struct {
	input string
	hash  string
}

func (f *fakePasswordHasher) Hash(value string) (string, error) {
	f.input = value
	return f.hash, nil
}

func TestCreateHashesPasswordAndWritesAudit(t *testing.T) {
	users := new(fakeUserRepository)
	hasher := &fakePasswordHasher{hash: "$argon2id$hash"}
	logic := NewUserLogic(&accountAuditFake{user: users}, users, &fakeUserAuthorizer{allowed: true}, hasher, userTestStorage(), nil)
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
	users := new(fakeUserRepository)
	hasher := &fakePasswordHasher{hash: "hash"}
	logic := NewUserLogic(&accountAuditFake{user: users}, users, &fakeUserAuthorizer{}, hasher, userTestStorage(), nil)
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

type accountAuditFake struct {
	repository.AuditLogRepository
	user *fakeUserRepository
}

func (f *accountAuditFake) Insert(_ context.Context, audit *model.AuditLog) (int64, error) {
	f.user.audit = audit
	return 1, nil
}
