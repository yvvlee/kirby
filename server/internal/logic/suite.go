//go:build wireinject

package logic

import (
	"context"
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
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/infra/mock_infra"
	"github.com/yvvlee/kirby/server/internal/infra/object/mock_object"
	"github.com/yvvlee/kirby/server/internal/model"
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

func newTestContainer(t *testing.T) *TestContainer {
	t.Helper()
	container, err := wireTestContainer(t)
	require.NoError(t, err)
	return container
}

func suiteLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func suiteConfig() *conf.Config {
	return &conf.Config{
		JWT: conf.JWTConfig{
			Issuer:     "logic-test",
			AccessTTL:  int((15 * time.Minute) / time.Millisecond),
			RefreshTTL: int(refreshTokenTTL / time.Millisecond),
		},
	}
}

func suitePasswordHasher(t *testing.T) password.Hasher {
	t.Helper()
	hasher, err := password.New(password.Params{
		MemoryKiB:   8 * 1024,
		Iterations:  1,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	})
	require.NoError(t, err)
	return hasher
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

// injectCache keeps the Wire-created cache shared by all logic instances.
func (c *TestContainer) injectCache(store infra.Cache) {
	m := c.RuntimeLogic.cache.(*mock_infra.MockCache)
	m.EXPECT().Get(gomock.Any(), gomock.Any()).DoAndReturn(store.Get).AnyTimes()
	m.EXPECT().Set(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(store.Set).AnyTimes()
	m.EXPECT().Increment(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(store.Increment).AnyTimes()
	m.EXPECT().Delete(gomock.Any(), gomock.Any()).DoAndReturn(store.Delete).AnyTimes()
}

func (c *TestContainer) injectHasher(hasher password.Hasher) {
	c.UserLogic.passwords.(*mock_password.MockHasher).EXPECT().Hash(gomock.Any()).DoAndReturn(hasher.Hash).AnyTimes()
}

func (c *TestContainer) injectTransactions(operation func(context.Context, func(context.Context) error) error) {
	c.ConfigLogic.transactions.(*mock_infra.MockTransactor).EXPECT().TX(gomock.Any(), gomock.Any()).DoAndReturn(operation).AnyTimes()
}

func (c *TestContainer) injectDirectTransactions() {
	c.injectTransactions(func(ctx context.Context, operation func(context.Context) error) error { return operation(ctx) })
}

func (c *TestContainer) injectProjectLock() {
	c.ProjectLogic.projects.(*mock_repository.MockProjectRepository).EXPECT().LockByID(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(
		_ context.Context,
		_, projectID int64,
	) (*model.Project, error) {
		return &model.Project{
			Meta: model.Meta{
				ID: projectID,
			},
		}, nil
	}).AnyTimes()
}

func wireTestContainer(t *testing.T) (*TestContainer, error) {
	panic(wire.Build(
		mock_repository.ProviderSet,
		mock_permission.ProviderSet,
		mock_infra.ProviderSet,
		mock_object.ProviderSet,
		mock_password.ProviderSet,
		ProviderSet,
		suiteController,
		suiteConfig,
		suiteTokens,
		suiteCredentials,
		suiteLogger,
		wire.Struct(new(TestContainer), "*"),
	))
}

// suiteHasher configures the constructor's one-time dummy hash before Wire builds AuthLogic.
// Scenario expectations are installed later through TestContainer.
func suiteHasher(t *testing.T, controller *gomock.Controller) *mock_password.MockHasher {
	t.Helper()
	hasher := mock_password.NewMockHasher(controller)
	hasher.EXPECT().Hash("kirby-dummy-password-that-is-never-valid").DoAndReturn(suitePasswordHasher(t).Hash).Times(1)
	return hasher
}
