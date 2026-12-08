package logic

import (
	"context"

	"go.uber.org/mock/gomock"

	"github.com/yvvlee/kirby/server/internal/auth/password"
	"github.com/yvvlee/kirby/server/internal/auth/password/mock_password"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/infra/mock_infra"
	"github.com/yvvlee/kirby/server/internal/model"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
)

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
