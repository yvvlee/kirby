package cache

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/yvvlee/kirby/server/internal/conf"
)

func TestRedisUsesConfiguredPrefix(t *testing.T) {
	server := miniredis.RunT(t)
	ctx := context.Background()
	store, err := Open(ctx, conf.CacheConfig{
		Driver: "redis",
		Redis: conf.RedisConfig{
			Address:   server.Addr(),
			KeyPrefix: "kirby:",
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	require.NoError(t, store.Set(ctx, "environment:1", []byte("value"), 0))
	stored, err := server.Get("kirby:environment:1")
	require.NoError(t, err)
	assert.Equal(t, "value", stored)
}

func TestRedisIncrementIsAtomicAndKeepsFirstTTL(t *testing.T) {
	server := miniredis.RunT(t)
	ctx := context.Background()
	store, err := Open(ctx, conf.CacheConfig{
		Driver: "redis",
		Redis: conf.RedisConfig{
			Address:   server.Addr(),
			KeyPrefix: "kirby:",
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	value, err := store.Increment(ctx, "login:user-1", time.Minute)
	require.NoError(t, err)
	assert.Equal(t, int64(1), value)
	assert.Equal(t, time.Minute, server.TTL("kirby:login:user-1"))

	server.FastForward(30 * time.Second)
	value, err = store.Increment(ctx, "login:user-1", time.Minute)
	require.NoError(t, err)
	assert.Equal(t, int64(2), value)
	assert.Equal(t, 30*time.Second, server.TTL("kirby:login:user-1"))

	server.FastForward(31 * time.Second)
	value, err = store.Increment(ctx, "login:user-1", time.Minute)
	require.NoError(t, err)
	assert.Equal(t, int64(1), value)
	assert.Equal(t, time.Minute, server.TTL("kirby:login:user-1"))
}

func TestRedisIncrementIsAtomicUnderConcurrency(t *testing.T) {
	const workers = 100
	server := miniredis.RunT(t)
	ctx := context.Background()
	store, err := Open(ctx, conf.CacheConfig{
		Driver: "redis",
		Redis: conf.RedisConfig{
			Address:   server.Addr(),
			KeyPrefix: "kirby:",
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	results := make(chan int64, workers)
	errors := make(chan error, workers)
	var group sync.WaitGroup
	group.Add(workers)
	for range workers {
		go func() {
			defer group.Done()
			value, incrementErr := store.Increment(ctx, "login:user-1", time.Minute)
			if incrementErr != nil {
				errors <- incrementErr
				return
			}
			results <- value
		}()
	}
	group.Wait()
	close(results)
	close(errors)
	for incrementErr := range errors {
		require.NoError(t, incrementErr)
	}
	seen := make(map[int64]struct{}, workers)
	for result := range results {
		seen[result] = struct{}{}
	}
	assert.Len(t, seen, workers)
	assert.Equal(t, time.Minute, server.TTL("kirby:login:user-1"))
}

func TestIncrementRequiresPositiveTTL(t *testing.T) {
	server := miniredis.RunT(t)
	store, err := Open(context.Background(), conf.CacheConfig{
		Driver: "redis",
		Redis: conf.RedisConfig{
			Address:   server.Addr(),
			KeyPrefix: "test:",
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	_, err = store.Increment(context.Background(), "key", 0)
	assert.ErrorIs(t, err, ErrInvalidTTL)
}

func TestRedisValuesExpireAndDelete(t *testing.T) {
	server := miniredis.RunT(t)
	ctx := context.Background()
	store, err := Open(ctx, conf.CacheConfig{
		Driver: "redis",
		Redis: conf.RedisConfig{
			Address:   server.Addr(),
			KeyPrefix: "test:",
		},
	})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })

	require.NoError(t, store.Set(ctx, "key", []byte("value"), time.Minute))
	value, err := store.Get(ctx, "key")
	require.NoError(t, err)
	assert.Equal(t, []byte("value"), value)

	server.FastForward(time.Minute)
	_, err = store.Get(ctx, "key")
	require.ErrorIs(t, err, ErrNotFound)

	require.NoError(t, store.Set(ctx, "key", []byte("value"), 0))
	require.NoError(t, store.Delete(ctx, "key"))
	_, err = store.Get(ctx, "key")
	require.ErrorIs(t, err, ErrNotFound)
}
