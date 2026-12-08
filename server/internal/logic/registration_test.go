package logic

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
)

type registrationSettingsFixture struct {
	*mock_repository.MockApplicationSettingsRepository

	enabled bool
	missing bool
	err     error
}

func TestRegistrationDisabledDoesNotTouchUsersOrHasher(t *testing.T) {
	container := wireTestContainer(t)

	(&registrationSettingsFixture{enabled: false}).configure(t, container.AuthLogic.settings.(*mock_repository.MockApplicationSettingsRepository))
	l := container.AuthLogic

	_, err := l.Register(context.Background(), "new", "New", "new@example.com", "long-password")
	require.ErrorIs(t, err, ErrRegistrationDisabled)
}
func TestRegistrationStatusPropagatesStorageFailure(t *testing.T) {
	expected := errors.New("database offline")

	container := wireTestContainer(t)

	(&registrationSettingsFixture{err: expected}).configure(t, container.SystemSettingsLogic.repo.(*mock_repository.MockApplicationSettingsRepository))
	l := container.SystemSettingsLogic

	_, err := l.RegistrationStatus(context.Background())
	require.ErrorIs(t, err, expected)
}
func TestRegistrationStatusReportsEnabledFlag(t *testing.T) {
	container := wireTestContainer(t)

	(&registrationSettingsFixture{enabled: true}).configure(t, container.SystemSettingsLogic.repo.(*mock_repository.MockApplicationSettingsRepository))
	l := container.SystemSettingsLogic

	enabled, err := l.RegistrationStatus(context.Background())
	require.NoError(t, err)
	require.True(t, enabled)
}

func TestRegistrationReportsSettingsStorageFailure(t *testing.T) {
	failure := errors.New("database offline")
	container := wireTestContainer(t)

	(&registrationSettingsFixture{err: failure}).configure(t, container.AuthLogic.settings.(*mock_repository.MockApplicationSettingsRepository))
	l := container.AuthLogic

	_, err := l.Register(context.Background(), "new", "New", "new@example.com", "long-password")
	require.ErrorIs(t, err, ErrAuthUnavailable)
	require.ErrorIs(t, err, failure)
}

func TestMissingSettingsFailsInsteadOfEnablingRegistration(t *testing.T) {
	settings := &registrationSettingsFixture{
		missing: true,
	}

	container5 := wireTestContainer(t)

	settings.configure(t, container5.SystemSettingsLogic.repo.(*mock_repository.MockApplicationSettingsRepository))
	status := container5.SystemSettingsLogic

	_, err := status.RegistrationStatus(context.Background())
	require.ErrorIs(t, err, repository.ErrNotFound)
	container6 := wireTestContainer(t)

	settings.configure(t, container6.AuthLogic.settings.(*mock_repository.MockApplicationSettingsRepository))
	auth := container6.AuthLogic

	_, err = auth.Register(context.Background(), "new", "New", "new@example.com", "Password123!")
	require.ErrorIs(t, err, repository.ErrNotFound)
}
func (state *registrationSettingsFixture) configure(t *testing.T, m *mock_repository.MockApplicationSettingsRepository) {
	t.Helper()

	state.MockApplicationSettingsRepository = m
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(func(context.Context, any) (*model.ApplicationSettings, error) {
		if state.missing {
			return nil, nil
		}
		return &model.ApplicationSettings{AllowSelfRegistration: state.enabled}, state.err
	}).AnyTimes()
}
