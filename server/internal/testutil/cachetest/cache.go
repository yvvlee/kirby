// Package cachetest provides isolated Redis-backed stores for tests.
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

// New exercises the production Redis adapter against an isolated test server.
//
// Parameters: t owns the server and connection lifecycle.
// Returns: a Redis-backed cache.
// Throws: fails the test when initialization or cleanup fails.
func New(t testing.TB) infra.Cache {
	t.Helper()
	server := miniredis.RunT(t)
	store, cleanup, err := infra.NewRedis(context.Background(), &conf.RedisConfig{
		Address:   server.Addr(),
		KeyPrefix: "test:",
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)
	t.Cleanup(cleanup)
	return store
}
