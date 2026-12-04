// Package cache provides Redis-backed byte caches.
package cache

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/yvvlee/kirby/server/internal/conf"
)

var (
	ErrNotFound   = errors.New("cache entry not found")
	ErrInvalidTTL = errors.New("cache TTL must be greater than zero")
)

// Store is the cache contract used by repositories and runtime delivery.
type Store interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Increment(ctx context.Context, key string, ttl time.Duration) (int64, error)
	Delete(ctx context.Context, key string) error
	Close() error
}

// Open creates the selected cache and checks shared Redis connectivity.
//
// Parameters: ctx controls the connectivity check; cfg selects and configures the backend.
// Returns: the configured cache store.
// Throws: an error for invalid settings or failed Redis connectivity.
func Open(ctx context.Context, cfg conf.CacheConfig) (Store, error) {
	switch cfg.Driver {
	case "redis":
		if cfg.Redis.Address == "" {
			return nil, fmt.Errorf("redis address is required")
		}
		if cfg.Redis.KeyPrefix == "" {
			return nil, fmt.Errorf("redis key prefix is required")
		}
		client := redis.NewClient(&redis.Options{
			Addr:     cfg.Redis.Address,
			Username: cfg.Redis.Username,
			Password: cfg.Redis.Password,
			DB:       cfg.Redis.DB,
		})
		if err := client.Ping(ctx).Err(); err != nil {
			_ = client.Close()
			return nil, fmt.Errorf("connect to Redis: %w", err)
		}
		return &redisStore{
			client: client,
			prefix: cfg.Redis.KeyPrefix,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported cache driver %q", cfg.Driver)
	}
}

type redisStore struct {
	client *redis.Client
	prefix string
}

var incrementScript = redis.NewScript(`
local value = redis.call("INCR", KEYS[1])
if value == 1 then
  redis.call("PEXPIRE", KEYS[1], ARGV[1])
end
return value
`)

// Get retrieves unexpired data without exposing the stored byte slice for mutation.
//
// Parameters: ctx controls the operation; key selects the entry.
// Returns: the cached bytes.
// Throws: ErrNotFound for absent or expired entries, or an operation error.
func (s *redisStore) Get(ctx context.Context, key string) ([]byte, error) {
	value, err := s.client.Get(ctx, s.prefix+key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read Redis cache: %w", err)
	}
	return value, nil
}

// Set stores data with optional expiration.
//
// Parameters: ctx controls the operation; key selects the entry; value is copied; ttl sets expiry, with zero meaning no expiry.
// Returns: nil when the write succeeds.
// Throws: a negative-TTL, context, or backend write error.
func (s *redisStore) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if ttl < 0 {
		return fmt.Errorf("cache TTL cannot be negative")
	}
	if err := s.client.Set(ctx, s.prefix+key, value, ttl).Err(); err != nil {
		return fmt.Errorf("write Redis cache: %w", err)
	}
	return nil
}

// Increment preserves the first expiry so rate-limit windows cannot be extended by requests.
//
// Parameters: ctx controls the operation; key selects the counter; ttl sets its first expiry.
// Returns: the incremented counter.
// Throws: an invalid TTL, context, counter-conversion, or backend error.
func (s *redisStore) Increment(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	if ttl <= 0 {
		return 0, ErrInvalidTTL
	}
	ttlMilliseconds := ttl.Milliseconds()
	if ttlMilliseconds < 1 {
		ttlMilliseconds = 1
	}
	value, err := incrementScript.Run(ctx, s.client, []string{s.prefix + key}, ttlMilliseconds).Int64()
	if err != nil {
		return 0, fmt.Errorf("increment Redis cache: %w", err)
	}
	return value, nil
}

// Delete invalidates an entry without treating an absent key as failure.
//
// Parameters: ctx controls the operation; key selects the entry.
// Returns: nil when the key no longer exists.
// Throws: a context or backend deletion error.
func (s *redisStore) Delete(ctx context.Context, key string) error {
	if err := s.client.Del(ctx, s.prefix+key).Err(); err != nil {
		return fmt.Errorf("delete Redis cache: %w", err)
	}
	return nil
}

// Close releases resources owned by this cache backend.
//
// Parameters: none.
// Returns: nil on successful shutdown.
// Throws: a backend close error.
func (s *redisStore) Close() error {
	return s.client.Close()
}
