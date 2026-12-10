package middleware

import (
	"context"
	"testing"
	"time"

	kratoserrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/infra"
	"github.com/yvvlee/kirby/server/internal/testutil/cachetest"
)

func TestRateLimitSharesRedisQuota(t *testing.T) {
	limiter := cachetest.NewRateLimiter(t)
	limit := RateLimit(limiter, "test", infra.RateLimit{
		Rate:   2,
		Burst:  2,
		Period: time.Minute,
	}, func(context.Context) string { return "same-client" })
	handler := limit(func(context.Context, any) (any, error) { return "ok", nil })
	for range 2 {
		result, err := handler(context.Background(), nil)
		require.NoError(t, err)
		assert.Equal(t, "ok", result)
	}
	_, err := handler(context.Background(), nil)
	require.Error(t, err)
	assert.Equal(t, int32(429), kratoserrors.FromError(err).Code)
}
