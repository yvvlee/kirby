package infra

import (
	"context"
	"fmt"
	"time"

	rediscache "github.com/go-redis/cache/v9"
	"github.com/redis/go-redis/v9"

	"github.com/yvvlee/kirby/server/internal/conf"
)

// Cache provides read-through caching and invalidation backed by Redis.
// Connection lifecycle belongs to the Redis client provider, not its consumers.
type Cache interface {
	Once(ctx context.Context, key string, value any, ttl time.Duration, fn func(context.Context) (any, error)) error
	Delete(ctx context.Context, key string) error
}

// RedisCache implements Cache using github.com/go-redis/cache/v9 over a shared *redis.Client.
type RedisCache struct {
	cache  *rediscache.Cache
	prefix string
}

// NewRedisCache constructs a Cache backed by go-redis/cache/v9 sharing the provided Redis client.
func NewRedisCache(client *redis.Client, cfg *conf.RedisConfig) (*RedisCache, error) {
	if client == nil {
		return nil, fmt.Errorf("redis client is required")
	}
	prefix := ""
	if cfg != nil {
		prefix = cfg.KeyPrefix
	}
	return &RedisCache{
		cache: rediscache.New(&rediscache.Options{
			Redis: client,
		}),
		prefix: prefix,
	}, nil
}

// Once populates value from cache for key, or invokes fn once per in-flight key,
// caches its result for ttl using go-redis/cache's default codec, and populates value.
func (s *RedisCache) Once(ctx context.Context, key string, value any, ttl time.Duration, fn func(context.Context) (any, error)) error {
	if ttl < 0 {
		return fmt.Errorf("cache TTL cannot be negative")
	}
	if fn == nil {
		return fmt.Errorf("cache loader function is required")
	}
	return s.cache.Once(&rediscache.Item{
		Ctx:   ctx,
		Key:   s.prefix + key,
		Value: value,
		TTL:   ttl,
		Do: func(item *rediscache.Item) (any, error) {
			return fn(item.Context())
		},
	})
}

// Delete invalidates a cached entry without treating an absent key as failure.
func (s *RedisCache) Delete(ctx context.Context, key string) error {
	if err := s.cache.Delete(ctx, s.prefix+key); err != nil {
		return fmt.Errorf("delete Redis cache: %w", err)
	}
	return nil
}

var _ Cache = (*RedisCache)(nil)
