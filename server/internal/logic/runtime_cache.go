package logic

import (
	"context"
	"strconv"
	"time"
)

const contentTTL = 24 * time.Hour

// deletePublishedConfigVersion removes the stale cache generation after a committed write.
//
// Parameters: ctx carries cancellation and transaction state; configID selects the environment-owned configuration; configKey selects its key; runtimeVersion selects the immutable runtime cache generation.
// Returns: the cache deletion error, or nil when the generation was removed.
// Throws: none.
func (l *RuntimeLogic) deletePublishedConfigVersion(ctx context.Context, configID int64, configKey string, runtimeVersion int64) error {
	return l.cache.Delete(ctx, l.contentCacheKey(configID, configKey, runtimeVersion))
}

// getPublishedConfigVersion reads an immutable generation without crossing configuration scope.
//
// Parameters: ctx controls the read; configID identifies the configuration; configKey selects its key; runtimeVersion selects the generation.
// Returns: cached content or a cache error, including infra.ErrNotFound on a miss.
// Throws: none.
func (l *RuntimeLogic) getPublishedConfigVersion(ctx context.Context, configID int64, configKey string, runtimeVersion int64) ([]byte, error) {
	return l.cache.Get(ctx, l.contentCacheKey(configID, configKey, runtimeVersion))
}

// setPublishedConfigVersion caches an immutable generation with a bounded lifetime.
//
// Parameters: ctx controls the write; configID identifies the configuration; configKey selects its key; runtimeVersion selects the generation; content contains the published value.
// Returns: a cache write error, or nil.
// Throws: none.
func (l *RuntimeLogic) setPublishedConfigVersion(ctx context.Context, configID int64, configKey string, runtimeVersion int64, content []byte) error {
	return l.cache.Set(ctx, l.contentCacheKey(configID, configKey, runtimeVersion), content, contentTTL)
}

func (l *RuntimeLogic) contentCacheKey(configID int64, configKey string, runtimeVersion int64) string {
	return "runtime:scoped-config:" + strconv.FormatInt(configID, 10) + ":" + configKey + ":" + strconv.FormatInt(runtimeVersion, 10)
}
