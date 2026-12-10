//go:build wireinject

package main

import (
	"context"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"

	"github.com/yvvlee/kirby/server/internal/auth"
	"github.com/yvvlee/kirby/server/internal/conf"
	"github.com/yvvlee/kirby/server/internal/httputil"
	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/logic"
	"github.com/yvvlee/kirby/server/internal/middleware"
	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository"
	"github.com/yvvlee/kirby/server/internal/server"
	"github.com/yvvlee/kirby/server/internal/service"
)

func wireServer(ctx context.Context, webRoot string, version server.ApplicationVersion) (*kratos.App, func(), error) {
	panic(wire.Build(
		conf.ProviderSet,
		httputil.ProviderSet,
		infra.ProviderSet,
		auth.ProviderSet,
		permission.ProviderSet,
		repository.ProviderSet,
		logic.ProviderSet,
		middleware.ProviderSet,
		service.ProviderSet,
		server.ProviderSet,
		server.NewWebHandler,
	))
}

func wireAdminPasswordReset(ctx context.Context) (*adminPasswordReset, func(), error) {
	panic(wire.Build(
		conf.ProviderSet,
		infra.ProviderSet,
		auth.ProviderSet,
		repository.ProviderSet,
		logic.ProviderSet,
		wire.Struct(new(adminPasswordReset), "*"),
	))
}
