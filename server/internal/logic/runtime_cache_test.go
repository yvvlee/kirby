package logic

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/testutil/cachetest"
)

func TestRuntimeCacheDeletionPreservesOtherScopesAndGenerations(t *testing.T) {
	ctx := context.Background()
	container := wireTestContainer(t)
	container.injectCache(cachetest.New(t))
	content := container.RuntimeLogic

	entries := []struct {
		configID int64
		key      string
		version  int64
		value    string
	}{
		{
			configID: 10,
			key:      "feature",
			version:  1,
			value:    "old",
		},
		{
			configID: 10,
			key:      "feature",
			version:  2,
			value:    "current",
		},
		{
			configID: 11,
			key:      "feature",
			version:  1,
			value:    "other environment",
		},
		{
			configID: 10,
			key:      "other",
			version:  1,
			value:    "other key",
		},
	}
	for _, entry := range entries {
		var cached string
		cacheKey := content.contentCacheKey(entry.configID, entry.key, entry.version)
		require.NoError(t, content.cache.Once(ctx, cacheKey, &cached, contentTTL, func(context.Context) (any, error) {
			return entry.value, nil
		}))
	}
	require.NoError(t, content.deletePublishedConfigVersion(ctx, 10, "feature", 1))

	reloaded := false
	var got string
	require.NoError(t, content.cache.Once(ctx, content.contentCacheKey(10, "feature", 1), &got, contentTTL, func(context.Context) (any, error) {
		reloaded = true
		return "reloaded", nil
	}))
	require.True(t, reloaded)
	require.Equal(t, "reloaded", got)

	for _, entry := range entries[1:] {
		called := false
		var value string
		require.NoError(t, content.cache.Once(ctx, content.contentCacheKey(entry.configID, entry.key, entry.version), &value, contentTTL, func(context.Context) (any, error) {
			called = true
			return "unexpected", nil
		}))
		require.False(t, called)
		require.Equal(t, entry.value, value)
	}
}
