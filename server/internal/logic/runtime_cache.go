package logic

import (
	"context"
	"encoding/hex"
	"strconv"
	"time"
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

func runtimeConfigCacheKey(environmentID, projectID int64, configKey string) string {
	return "runtime:config:" + strconv.FormatInt(environmentID, 10) + ":" + strconv.FormatInt(projectID, 10) + ":" + configKey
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

func (l *RuntimeLogic) loadPublishedConfig(ctx context.Context, environmentID, projectID int64, configKey string) (*RuntimeResult, error) {
	var result RuntimeResult
	key := runtimeConfigCacheKey(environmentID, projectID, configKey)
	err := l.cache.Once(ctx, key, &result, contentTTL, func(loadCtx context.Context) (any, error) {
		return l.readConfig(loadCtx, environmentID, projectID, configKey)
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (l *RuntimeLogic) deletePublishedConfig(ctx context.Context, environmentID, projectID int64, configKey string) error {
	return l.cache.Delete(ctx, runtimeConfigCacheKey(environmentID, projectID, configKey))
}
