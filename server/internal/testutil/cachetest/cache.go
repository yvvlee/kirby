// Package cachetest provides isolated Redis-backed stores for tests.
package cachetest

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/conf"
	"github.com/yvvlee/kirby/server/internal/infra/cache"
)

// New exercises the production Redis adapter against an isolated test server.
//
// Parameters: t owns the server and connection lifecycle.
// Returns: a Redis-backed cache.
// Throws: fails the test when initialization or cleanup fails.
func New(t testing.TB) cache.Store {
	t.Helper()
	server := miniredis.RunT(t)
	store, err := cache.Open(context.Background(), conf.CacheConfig{
		Driver: "redis",
		Redis: conf.RedisConfig{
			Address:   server.Addr(),
			KeyPrefix: "test:",
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	return store
}
