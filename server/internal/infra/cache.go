package infra

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/yvvlee/kirby/server/internal/conf"
)

var (
	ErrNotFound   = errors.New("cache entry not found")
	ErrInvalidTTL = errors.New("cache TTL must be greater than zero")
)

// Cache provides shared cached values and atomic rate-limit counters.
// Connection lifecycle belongs to the provider, not its consumers.
type Cache interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Increment(ctx context.Context, key string, ttl time.Duration) (int64, error)
	Delete(ctx context.Context, key string) error
}

// NewRedis creates the selected cache and checks shared Redis connectivity.
//
// Parameters: ctx controls the connectivity check; cfg configures Redis; logger records cleanup failures.
// Returns: the configured Redis client, its cleanup function, or an initialization error.
// Throws: an error for invalid settings or failed Redis connectivity.
func NewRedis(ctx context.Context, config *conf.Config, logger *slog.Logger) (*Redis, func(), error) {
	cfg := config.Redis
	if cfg.Address == "" {
		return nil, nil, fmt.Errorf("redis address is required")
	}
	if cfg.KeyPrefix == "" {
		return nil, nil, fmt.Errorf("redis key prefix is required")
	}
	client := redis.NewClient(&redis.Options{
		Addr:     cfg.Address,
		Username: cfg.Username,
		Password: cfg.Password,
		DB:       cfg.DB,
	})
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, nil, fmt.Errorf("connect to Redis: %w", err)
	}
	return &Redis{
		client: client,
		prefix: cfg.KeyPrefix,
	}, func() {
		if err := client.Close(); err != nil {
			logger.Error("close Redis", "error", err)
		}
	}, nil
}

type Redis struct {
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
func (s *Redis) Get(ctx context.Context, key string) ([]byte, error) {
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
func (s *Redis) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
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
func (s *Redis) Increment(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	if ttl <= 0 {
		return 0, ErrInvalidTTL
	}
	ttlMilliseconds := max(ttl.Milliseconds(), 1)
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
func (s *Redis) Delete(ctx context.Context, key string) error {
	if err := s.client.Del(ctx, s.prefix+key).Err(); err != nil {
		return fmt.Errorf("delete Redis cache: %w", err)
	}
	return nil
}
