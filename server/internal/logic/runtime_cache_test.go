package logic

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/infra"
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
		require.NoError(t, content.setPublishedConfigVersion(ctx, entry.configID, entry.key, entry.version, []byte(entry.value)))
	}
	require.NoError(t, content.deletePublishedConfigVersion(ctx, 10, "feature", 1))
	_, err := content.getPublishedConfigVersion(ctx, 10, "feature", 1)
	require.ErrorIs(t, err, infra.ErrNotFound)
	for _, entry := range entries[1:] {
		value, err := content.getPublishedConfigVersion(ctx, entry.configID, entry.key, entry.version)
		require.NoError(t, err)
		require.Equal(t, entry.value, string(value))
	}
}
