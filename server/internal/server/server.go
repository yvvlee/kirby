// Package server exposes Kirby's management HTTP and runtime HTTP/gRPC transports.
package server

import (
	"context"
	"net/http"

	"github.com/go-kratos/kratos/v3"

	"github.com/yvvlee/kirby/server/internal/conf"
	"github.com/yvvlee/kirby/server/internal/health"
	"github.com/yvvlee/kirby/server/internal/infra"
)

// ApplicationVersion identifies the release supplied by the executable entry point.
// A distinct type keeps Wire from confusing it with filesystem paths.
type ApplicationVersion string

func rateLimitQuota(rule *conf.RateLimitRuleConfig) infra.RateLimit {
	return infra.RateLimit{
		Rate:   int(rule.GetRate()),
		Burst:  int(rule.GetBurst()),
		Period: rule.WindowDuration(),
	}
}

// NewApplication registers every public transport before any listener starts.
//
// Parameters: ctx controls construction; deps supplies shared services; webHandler serves the optional browser app; version identifies the release.
// Returns: the configured Kratos application.
// Throws: an error when a transport cannot be configured.
func NewApplication(ctx context.Context, deps *Dependencies, webHandler http.Handler, version ApplicationVersion) (*kratos.App, error) {
	probe := health.NewProbe()
	httpServer, err := NewHTTPServer(deps, webHandler, probe)
	if err != nil {
		return nil, err
	}
	grpcServer := NewGRPCServer(deps)
	name := "kirby"
	if deps.Config.App != nil && deps.Config.App.Name != "" {
		name = deps.Config.App.Name
	}
	return kratos.New(
		kratos.Name(name), kratos.Version(string(version)), kratos.Context(ctx),
		kratos.Server(httpServer, grpcServer),
		kratos.Logger(deps.Logger),
		kratos.AfterStart(func(context.Context) error { probe.SetReady(true); return nil }),
		kratos.BeforeStop(func(context.Context) error { probe.SetReady(false); return nil }),
	), nil
}
