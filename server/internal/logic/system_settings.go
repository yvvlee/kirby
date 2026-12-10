package logic

import (
	"context"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
)

// SystemSettingsLogic manages global application registration settings.
type SystemSettingsLogic struct {
	repo         repository.ApplicationSettingsRepository
	permissions  permission.Authorizer
	transactions infra.Transactor
}

// NewSystemSettingsLogic binds settings persistence to system administrator authorization.
func NewSystemSettingsLogic(
	repo repository.ApplicationSettingsRepository,
	permissions permission.Authorizer,
	transactions infra.Transactor,
) *SystemSettingsLogic {
	return &SystemSettingsLogic{
		repo:         repo,
		permissions:  permissions,
		transactions: transactions,
	}
}

// Get reads the persisted registration policy rather than trusting client state.
func (l *SystemSettingsLogic) Get(ctx context.Context, actor permission.Actor) (bool, error) {
	if err := l.permissions.RequireSystem(ctx, actor.UserID, permission.SystemUserManage); err != nil {
		return false, err
	}
	item, err := l.repo.Get(ctx, defaultSettingsID)
	if err != nil {
		return false, repository.WrapDatabaseError(err)
	}
	if item == nil {
		return false, repository.Missing("application settings")
	}
	return item.AllowSelfRegistration, nil
}

// Update requires system administrator authority before changing registration policy.
func (l *SystemSettingsLogic) Update(ctx context.Context, actor permission.Actor, enabled bool) (bool, error) {
	if err := l.permissions.RequireSystem(ctx, actor.UserID, permission.SystemUserManage); err != nil {
		return false, err
	}
	err := l.transactions.TX(ctx, func(txctx context.Context) error {
		item, err := l.repo.Get(txctx, defaultSettingsID)
		if err != nil {
			return repository.WrapDatabaseError(err)
		}
		if item == nil {
			return repository.Missing("application settings")
		}
		item.AllowSelfRegistration = enabled
		item.UpdatedBy = actor.UserID
		return writeModel("application settings", l.repo.Update, txctx, item)
	})
	if err != nil {
		return false, err
	}
	return enabled, nil
}

// RegistrationStatus exposes only the registration switch to anonymous clients.
func (l *SystemSettingsLogic) RegistrationStatus(ctx context.Context) (bool, error) {
	item, err := l.repo.Get(ctx, defaultSettingsID)
	if err != nil {
		return false, repository.WrapDatabaseError(err)
	}
	if item == nil {
		return false, repository.Missing("application settings")
	}
	return item.AllowSelfRegistration, nil
}
