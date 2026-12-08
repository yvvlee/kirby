package logic

import (
	"context"
	"fmt"

	commonv1 "github.com/yvvlee/kirby/server/api/common"
	"github.com/yvvlee/kirby/server/internal/auth/password"
	"github.com/yvvlee/kirby/server/internal/converter"
	"github.com/yvvlee/kirby/server/internal/entity"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
)

type UserLogic struct {
	accounts     *AccountChanges
	audits       repository.AuditLogRepository
	users        repository.UserRepository
	permissions  permission.Authorizer
	passwords    password.Hasher
	transactions infra.Transactor
}

// NewUserLogic constructs the UserLogic with explicit application dependencies.
//
// Parameters: audits records account changes; users persists accounts; permissions enforces administrative access; passwords hashes credentials; transactions commits account changes and audits together.
// Returns: the configured UserLogic.
// Throws: none.
//
//revive:disable-next-line:argument-limit Wire constructors list their injected dependencies explicitly.
func NewUserLogic(
	audits repository.AuditLogRepository,
	users repository.UserRepository,
	permissions permission.Authorizer,
	passwords password.Hasher,
	transactions infra.Transactor,
	accounts *AccountChanges,
) *UserLogic {
	return &UserLogic{
		accounts:     accounts,
		audits:       audits,
		users:        users,
		permissions:  permissions,
		passwords:    passwords,
		transactions: transactions,
	}
}

// List limits account management data to system user managers.
//
// Parameters: ctx controls reads; actor identifies the requester.
// Returns: the bounded live-user list, or an authorization, repository, or conversion error.
// Throws: none; failures are returned as errors.
func (l *UserLogic) List(ctx context.Context, actor permission.Actor) ([]*commonv1.User, error) {
	if err := l.permissions.RequireSystem(ctx, actor.UserID, permission.SystemUserManage); err != nil {
		return nil, err
	}
	items, err := l.users.ListManagedUsers(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]*commonv1.User, 0, len(items))
	for index := range items {
		converted, err := converter.UserToProto(&items[index])
		if err != nil {
			return nil, err
		}
		result = append(result, converted)
	}
	return result, nil
}

// Create hashes a new account password before committing the audited creation.
//
// Parameters: ctx controls the operation; param carries the caller identity and the requested account fields including the plain password.
// Returns: the persisted user, or an authorization, hashing, transaction, or conversion error.
// Throws: none; failures are returned as errors.
func (l *UserLogic) Create(ctx context.Context, param *entity.UserCreateParam) (*commonv1.User, error) {
	actor := param.Actor
	if err := l.permissions.RequireSystem(ctx, actor.UserID, permission.SystemUserManage); err != nil {
		return nil, err
	}
	hash, err := l.passwords.Hash(param.PlainPassword)
	if err != nil {
		return nil, fmt.Errorf("hash managed user password: %w", err)
	}
	user := &model.User{
		Username:      param.Username,
		Email:         param.Email,
		Nickname:      param.Nickname,
		PasswordHash:  hash,
		Enabled:       true,
		IsSystemAdmin: param.SystemAdmin,
		CreatedBy:     actor.UserID,
		UpdatedBy:     actor.UserID,
	}
	if err := l.transactions.TX(ctx, func(txctx context.Context) error {
		err := writeModel("user", l.users.Insert, txctx, user)
		if err != nil {
			return err
		}
		return l.recordUserAudit(txctx, actor, "user.create", user.ID)
	}); err != nil {
		return nil, err
	}
	created, err := l.users.Get(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if created == nil {
		return nil, repository.ErrUserNotFound
	}
	return converter.UserToProto(created)
}

// Update commits a version-guarded account edit under system user-management permission.
//
// Parameters: ctx controls the operation; param carries the caller identity, target account, and expected version.
// Returns: the updated user, or an authorization, version, last-administrator, transaction, or conversion error.
// Throws: none; failures are returned as errors.
func (l *UserLogic) Update(ctx context.Context, param *entity.UserUpdateParam) (*commonv1.User, error) {
	actor := param.Actor
	if err := l.permissions.RequireSystem(ctx, actor.UserID, permission.SystemUserManage); err != nil {
		return nil, err
	}
	var updated *model.User
	if err := l.transactions.TX(ctx, func(txctx context.Context) error {
		var err error
		updated, err = l.accounts.update(txctx, ManagedUserUpdate{
			UserID:      param.UserID,
			Nickname:    param.Nickname,
			SystemAdmin: param.SystemAdmin,
			Version:     param.Version,
			ActorID:     actor.UserID,
		})
		if err != nil {
			return err
		}
		return l.recordUserAudit(txctx, actor, "user.update", param.UserID)
	}); err != nil {
		return nil, err
	}
	return converter.UserToProto(updated)
}

// UpdatePassword allows self-service password changes and requires system permission for other accounts.
//
// Parameters: ctx controls the operation; actor identifies the editor; userID selects the account; plainPassword is hashed before persistence.
// Returns: nil after the password, session revocations, and audit commit, or an authorization, hashing, or transaction error.
// Throws: none; failures are returned as errors.
func (l *UserLogic) UpdatePassword(ctx context.Context, actor permission.Actor, userID int64, plainPassword string) error {
	if actor.UserID != userID {
		if err := l.permissions.RequireSystem(ctx, actor.UserID, permission.SystemUserManage); err != nil {
			return err
		}
	}
	hash, err := l.passwords.Hash(plainPassword)
	if err != nil {
		return fmt.Errorf("hash managed user password: %w", err)
	}
	return l.transactions.TX(ctx, func(txctx context.Context) error {
		err := l.accounts.password(txctx, userID, hash, actor.UserID)
		if err != nil {
			return err
		}
		return l.recordUserAudit(txctx, actor, "user.password.update", userID)
	})
}

// UpdateStatus requires system user-management permission before changing account availability.
//
// Parameters: ctx controls the operation; param carries the caller identity, target account, desired status, and expected version.
// Returns: the updated user, or an authorization, version, last-administrator, transaction, or conversion error.
// Throws: none; failures are returned as errors.
func (l *UserLogic) UpdateStatus(ctx context.Context, param *entity.UpdateUserStatusParam) (*commonv1.User, error) {
	actor := param.Actor
	if err := l.permissions.RequireSystem(ctx, actor.UserID, permission.SystemUserManage); err != nil {
		return nil, err
	}
	var updated *model.User
	if err := l.transactions.TX(ctx, func(txctx context.Context) error {
		var err error
		updated, err = l.accounts.status(txctx, ManagedUserStatusUpdate{
			UserID:  param.UserID,
			Enabled: param.Enabled,
			Version: param.Version,
			ActorID: actor.UserID,
		})
		if err != nil {
			return err
		}
		return l.recordUserAudit(txctx, actor, "user.status.update", param.UserID)
	}); err != nil {
		return nil, err
	}
	return converter.UserToProto(updated)
}

func userAudit(actor permission.Actor, action string) *model.AuditLog {
	actorID := actor.UserID
	return &model.AuditLog{
		ActorUserID:  &actorID,
		Action:       action,
		ResourceType: "user",
		Result:       model.AuditResultSucceeded,
		RequestID:    actor.RequestID,
	}
}

// recordUserAudit is called inside the same transaction as the account change.
func (l *UserLogic) recordUserAudit(ctx context.Context, actor permission.Actor, action string, userID int64) error {
	audit := userAudit(actor, action)
	audit.ResourceID = fmt.Sprintf("%d", userID)
	_, err := l.audits.Insert(ctx, audit)
	return err
}
