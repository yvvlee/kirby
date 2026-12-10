//go:build wireinject

package logic

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/wire"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	credential "github.com/yvvlee/kirby/server/internal/auth/api_key"
	authjwt "github.com/yvvlee/kirby/server/internal/auth/jwt"
	"github.com/yvvlee/kirby/server/internal/auth/password"
	"github.com/yvvlee/kirby/server/internal/auth/password/mock_password"
	"github.com/yvvlee/kirby/server/internal/conf"
	"github.com/yvvlee/kirby/server/internal/infra/mock_infra"
	"github.com/yvvlee/kirby/server/internal/permission/mock_permission"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
)

type TestContainer struct {
	Controller                 *gomock.Controller
	APIKeyLogic                *APIKeyLogic
	AccountChanges             *AccountChanges
	AssetLogic                 *AssetLogic
	AuthLogic                  *AuthLogic
	ConfigLogic                *ConfigLogic
	EnumLogic                  *EnumLogic
	EnvironmentLogic           *EnvironmentLogic
	EnvironmentPermissionLogic *EnvironmentPermissionLogic
	ExportLogic                *ExportLogic
	ImportLogic                *ImportLogic
	ProjectLogic               *ProjectLogic
	ProjectMemberLogic         *ProjectMemberLogic
	PublishLogic               *PublishLogic
	RuntimeLogic               *RuntimeLogic
	SetupLogic                 *SetupLogic
	SnapshotLogic              *SnapshotLogic
	StructureLogic             *StructureLogic
	UserLogic                  *UserLogic
	SystemSettingsLogic        *SystemSettingsLogic
}

func suiteLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func suiteConfig() *conf.Config {
	return &conf.Config{
		Jwt: &conf.JWTConfig{
			Issuer:     "logic-test",
			AccessTtl:  int32((15 * time.Minute) / time.Millisecond),
			RefreshTtl: int32(refreshTokenTTL / time.Millisecond),
		},
	}
}

func suiteTokens(t *testing.T) *authjwt.Manager {
	t.Helper()
	manager, err := authjwt.New(authjwt.Config{
		Issuer:    "logic-test",
		ActiveKID: "primary",
		AccessTTL: 15 * time.Minute,
		Keys: map[string]string{
			"primary": "01234567890123456789012345678901",
		},
	})
	require.NoError(t, err)
	return manager
}

func suiteCredentials(t *testing.T) *credential.Manager {
	t.Helper()
	manager, err := credential.New("01234567890123456789012345678901")
	require.NoError(t, err)
	return manager
}

func suiteController(t *testing.T) *gomock.Controller { return gomock.NewController(t) }

func buildTestContainer(t *testing.T) (*TestContainer, error) {
	panic(wire.Build(
		mock_repository.ProviderSet,
		mock_permission.ProviderSet,
		mock_infra.ProviderSet,
		mock_password.NewMockHasher,
		suiteHasher,
		ProviderSet,
		suiteController,
		suiteConfig,
		suiteTokens,
		suiteCredentials,
		suiteLogger,
		wire.Struct(new(TestContainer), "*"),
	))
}

func wireTestContainer(t *testing.T) *TestContainer {
	t.Helper()
	container, err := buildTestContainer(t)
	require.NoError(t, err)
	return container
}

func suiteHasher(mock *mock_password.MockHasher) password.Hasher {
	// AuthLogic hashes a dummy password during construction, before test-specific expectations exist.
	mock.EXPECT().Hash("kirby-dummy-password-that-is-never-valid").Return("test-dummy-hash", nil).Times(1)
	return mock
}
