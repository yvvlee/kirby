package infra

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-redis/redis_rate/v10"
	"github.com/redis/go-redis/v9"

	"github.com/yvvlee/kirby/server/internal/conf"
)

// ErrInvalidRateLimit indicates a non-positive rate, burst, or period.
var ErrInvalidRateLimit = errors.New("rate limit rate, burst, and period must be greater than zero")

// RateLimit defines a GCRA rate-limiting quota.
type RateLimit struct {
	Rate   int
	Burst  int
	Period time.Duration
}

// RateLimitResult reports the outcome of a single rate-limit check.
type RateLimitResult struct {
	Allowed    bool
	Remaining  int
	RetryAfter time.Duration
	ResetAfter time.Duration
}

// RateLimiter provides distributed rate limiting backed by Redis.
type RateLimiter interface {
	Allow(ctx context.Context, key string, limit RateLimit) (RateLimitResult, error)
	Reset(ctx context.Context, key string) error
}

// RedisRateLimiter implements RateLimiter using github.com/go-redis/redis_rate/v10
// over the shared *redis.Client.
type RedisRateLimiter struct {
	limiter *redis_rate.Limiter
	prefix  string
}

// NewRedisRateLimiter constructs a RateLimiter backed by go-redis/redis_rate/v10
// sharing the provided Redis client.
func NewRedisRateLimiter(client *redis.Client, cfg *conf.RedisConfig) (*RedisRateLimiter, error) {
	if client == nil {
		return nil, fmt.Errorf("redis client is required")
	}
	prefix := ""
	if cfg != nil {
		prefix = cfg.KeyPrefix
	}
	return &RedisRateLimiter{
		limiter: redis_rate.NewLimiter(client),
		prefix:  prefix,
	}, nil
}

// Allow checks and consumes one unit against the GCRA quota for key.
func (l *RedisRateLimiter) Allow(ctx context.Context, key string, limit RateLimit) (RateLimitResult, error) {
	if limit.Rate <= 0 || limit.Burst <= 0 || limit.Period <= 0 {
		return RateLimitResult{}, ErrInvalidRateLimit
	}
	res, err := l.limiter.Allow(ctx, l.prefix+key, redis_rate.Limit{
		Rate:   limit.Rate,
		Burst:  limit.Burst,
		Period: limit.Period,
	})
	if err != nil {
		return RateLimitResult{}, fmt.Errorf("evaluate Redis rate limit: %w", err)
	}
	return RateLimitResult{
		Allowed:    res.Allowed > 0,
		Remaining:  res.Remaining,
		RetryAfter: res.RetryAfter,
		ResetAfter: res.ResetAfter,
	}, nil
}

// Reset clears the rate-limit state for key.
func (l *RedisRateLimiter) Reset(ctx context.Context, key string) error {
	if err := l.limiter.Reset(ctx, l.prefix+key); err != nil {
		return fmt.Errorf("reset Redis rate limit: %w", err)
	}
	return nil
}

var _ RateLimiter = (*RedisRateLimiter)(nil)
