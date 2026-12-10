package infra

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/conf"
)

func newTestRedisPair(t *testing.T) (*miniredis.Miniredis, *RedisCache, *RedisRateLimiter) {
	t.Helper()
	server := miniredis.RunT(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &conf.RedisConfig{
		Address:   server.Addr(),
		KeyPrefix: "kirby:",
	}
	client, cleanup, err := NewRedisClient(context.Background(), cfg, logger)
	require.NoError(t, err)
	t.Cleanup(cleanup)

	cacheStore, err := NewRedisCache(client, cfg)
	require.NoError(t, err)
	limiter, err := NewRedisRateLimiter(client, cfg)
	require.NoError(t, err)
	return server, cacheStore, limiter
}

func TestRedisCacheOnceUsesConfiguredPrefixAndCaches(t *testing.T) {
	server, store, _ := newTestRedisPair(t)
	ctx := context.Background()

	loads := 0
	loader := func(context.Context) (any, error) {
		loads++
		return "value", nil
	}

	var got string
	require.NoError(t, store.Once(ctx, "environment:1", &got, time.Minute, loader))
	assert.Equal(t, "value", got)
	assert.Equal(t, 1, loads)
	assert.True(t, server.Exists("kirby:environment:1"))

	got = ""
	require.NoError(t, store.Once(ctx, "environment:1", &got, time.Minute, loader))
	assert.Equal(t, "value", got)
	assert.Equal(t, 1, loads)
}

func TestRedisCacheOnceExpiresAndDeletes(t *testing.T) {
	server, store, _ := newTestRedisPair(t)
	ctx := context.Background()

	loads := 0
	loader := func(context.Context) (any, error) {
		loads++
		return "value", nil
	}

	var got string
	require.NoError(t, store.Once(ctx, "key", &got, time.Minute, loader))
	assert.Equal(t, 1, loads)

	server.FastForward(time.Minute + time.Second)
	require.NoError(t, store.Once(ctx, "key", &got, time.Minute, loader))
	assert.Equal(t, 2, loads)

	require.NoError(t, store.Delete(ctx, "key"))
	require.NoError(t, store.Once(ctx, "key", &got, time.Minute, loader))
	assert.Equal(t, 3, loads)
}

func TestRedisAllowsEmptyKeyPrefix(t *testing.T) {
	server := miniredis.RunT(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := &conf.RedisConfig{Address: server.Addr()}

	client, cleanup, err := NewRedisClient(context.Background(), cfg, logger)
	require.NoError(t, err)
	t.Cleanup(cleanup)

	store, err := NewRedisCache(client, cfg)
	require.NoError(t, err)
	limiter, err := NewRedisRateLimiter(client, cfg)
	require.NoError(t, err)

	var got string
	require.NoError(t, store.Once(context.Background(), "plain-key", &got, time.Minute, func(context.Context) (any, error) {
		return "ok", nil
	}))
	assert.Equal(t, "ok", got)
	assert.True(t, server.Exists("plain-key"))

	res, err := limiter.Allow(context.Background(), "plain-rate", RateLimit{
		Rate:   1,
		Burst:  1,
		Period: time.Minute,
	})
	require.NoError(t, err)
	assert.True(t, res.Allowed)
}

func TestRedisRateLimiterEnforcesBurstAndResets(t *testing.T) {
	_, _, limiter := newTestRedisPair(t)
	ctx := context.Background()
	quota := RateLimit{
		Rate:   2,
		Burst:  2,
		Period: time.Minute,
	}

	first, err := limiter.Allow(ctx, "login:user-1", quota)
	require.NoError(t, err)
	assert.True(t, first.Allowed)

	second, err := limiter.Allow(ctx, "login:user-1", quota)
	require.NoError(t, err)
	assert.True(t, second.Allowed)

	third, err := limiter.Allow(ctx, "login:user-1", quota)
	require.NoError(t, err)
	assert.False(t, third.Allowed)
	assert.Greater(t, third.RetryAfter, time.Duration(0))

	require.NoError(t, limiter.Reset(ctx, "login:user-1"))
	afterReset, err := limiter.Allow(ctx, "login:user-1", quota)
	require.NoError(t, err)
	assert.True(t, afterReset.Allowed)
}

func TestRedisRateLimiterIsAtomicUnderConcurrency(t *testing.T) {
	_, _, limiter := newTestRedisPair(t)
	const workers = 16
	const burst = 5
	quota := RateLimit{
		Rate:   burst,
		Burst:  burst,
		Period: time.Minute,
	}

	var allowed atomic.Int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			res, err := limiter.Allow(context.Background(), "concurrent:user-1", quota)
			require.NoError(t, err)
			if res.Allowed {
				allowed.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	assert.EqualValues(t, burst, allowed.Load())
}

func TestRedisRateLimiterRejectsInvalidQuota(t *testing.T) {
	_, _, limiter := newTestRedisPair(t)
	_, err := limiter.Allow(context.Background(), "key", RateLimit{
		Rate:   0,
		Burst:  1,
		Period: time.Minute,
	})
	assert.ErrorIs(t, err, ErrInvalidRateLimit)
}
