package logic

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/testutil/cachetest"
)

func TestRuntimeCacheDeletionPreservesOtherScopes(t *testing.T) {
	ctx := context.Background()
	container := wireTestContainer(t)
	container.injectCache(cachetest.New(t))
	content := container.RuntimeLogic

	entries := []struct {
		environmentID int64
		projectID     int64
		key           string
		result        RuntimeResult
	}{
		{
			environmentID: 1,
			projectID:     20,
			key:           "feature",
			result: RuntimeResult{
				Content: `"old"`,
				Version: 1,
			},
		},
		{
			environmentID: 2,
			projectID:     20,
			key:           "feature",
			result: RuntimeResult{
				Content: `"other environment"`,
				Version: 1,
			},
		},
		{
			environmentID: 1,
			projectID:     21,
			key:           "feature",
			result: RuntimeResult{
				Content: `"other project"`,
				Version: 1,
			},
		},
		{
			environmentID: 1,
			projectID:     20,
			key:           "other",
			result: RuntimeResult{
				Content: `"other key"`,
				Version: 1,
			},
		},
	}
	for _, entry := range entries {
		var cached RuntimeResult
		cacheKey := runtimeConfigCacheKey(entry.environmentID, entry.projectID, entry.key)
		require.NoError(t, content.cache.Once(ctx, cacheKey, &cached, contentTTL, func(context.Context) (any, error) {
			return entry.result, nil
		}))
	}
	require.NoError(t, content.deletePublishedConfig(ctx, 1, 20, "feature"))

	reloaded := false
	var got RuntimeResult
	require.NoError(t, content.cache.Once(ctx, runtimeConfigCacheKey(1, 20, "feature"), &got, contentTTL, func(context.Context) (any, error) {
		reloaded = true
		return RuntimeResult{
			Content: `"reloaded"`,
			Version: 2,
		}, nil
	}))
	require.True(t, reloaded)
	require.Equal(t, RuntimeResult{
		Content: `"reloaded"`,
		Version: 2,
	}, got)

	for _, entry := range entries[1:] {
		called := false
		var value RuntimeResult
		require.NoError(t, content.cache.Once(ctx, runtimeConfigCacheKey(entry.environmentID, entry.projectID, entry.key), &value, contentTTL, func(context.Context) (any, error) {
			called = true
			return RuntimeResult{
				Content: `"unexpected"`,
				Version: 99,
			}, nil
		}))
		require.False(t, called)
		require.Equal(t, entry.result, value)
	}
}
