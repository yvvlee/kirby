// Package cachetest provides isolated Redis-backed cache and rate limiter instances for tests.
package cachetest

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/conf"
	"github.com/yvvlee/kirby/server/internal/infra"
)

// New returns a Redis-backed infra.Cache against an isolated miniredis server.
func New(t testing.TB) infra.Cache {
	t.Helper()
	store, _ := NewPair(t)
	return store
}

// NewRateLimiter returns a Redis-backed infra.RateLimiter against an isolated miniredis server.
func NewRateLimiter(t testing.TB) infra.RateLimiter {
	t.Helper()
	_, limiter := NewPair(t)
	return limiter
}

// NewPair returns a Cache and RateLimiter sharing the same Redis client and miniredis server.
func NewPair(t testing.TB) (infra.Cache, infra.RateLimiter) {
	t.Helper()
	server := miniredis.RunT(t)
	cfg := &conf.RedisConfig{
		Address:   server.Addr(),
		KeyPrefix: "test:",
	}
	client, cleanup, err := infra.NewRedisClient(context.Background(), cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)
	t.Cleanup(cleanup)

	store, err := infra.NewRedisCache(client, cfg)
	require.NoError(t, err)
	limiter, err := infra.NewRedisRateLimiter(client, cfg)
	require.NoError(t, err)
	return store, limiter
}
