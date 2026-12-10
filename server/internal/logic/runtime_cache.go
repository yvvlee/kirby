package logic

import (
	"context"
	"encoding/hex"
	"strconv"
	"time"

	"github.com/yvvlee/kirby/server/internal/model"
)

const (
	contentTTL       = 24 * time.Hour
	runtimeAPIKeyTTL = time.Minute
)

type runtimeCredentialScope struct {
	EnvironmentID int64
	ProjectID     int64
}

func runtimeAPIKeyCacheKey(secretHash []byte) string {
	return "runtime:api-key:" + hex.EncodeToString(secretHash)
}

func (l *RuntimeLogic) loadRuntimeCredential(ctx context.Context, request runtimeRead) (runtimeCredentialScope, error) {
	var scope runtimeCredentialScope
	err := l.cache.Once(ctx, runtimeAPIKeyCacheKey(request.secretHash), &scope, runtimeAPIKeyTTL, func(loadCtx context.Context) (any, error) {
		key, err := l.authenticate(loadCtx, request)
		if err != nil {
			return nil, err
		}
		return runtimeCredentialScope{
			EnvironmentID: key.EnvironmentID,
			ProjectID:     key.ProjectID,
		}, nil
	})
	return scope, err
}

func (l *RuntimeLogic) loadPublishedConfigVersion(ctx context.Context, config *model.Config) (string, error) {
	var content string
	key := l.contentCacheKey(config.ID, config.Key, config.RuntimeVersion)
	err := l.cache.Once(ctx, key, &content, contentTTL, func(loadCtx context.Context) (any, error) {
		return l.releasedContent(loadCtx, config)
	})
	return content, err
}

func (l *RuntimeLogic) deletePublishedConfigVersion(ctx context.Context, configID int64, configKey string, runtimeVersion int64) error {
	return l.cache.Delete(ctx, l.contentCacheKey(configID, configKey, runtimeVersion))
}

func (l *RuntimeLogic) contentCacheKey(configID int64, configKey string, runtimeVersion int64) string {
	return "runtime:scoped-config:" + strconv.FormatInt(configID, 10) + ":" + configKey + ":" + strconv.FormatInt(runtimeVersion, 10)
}
