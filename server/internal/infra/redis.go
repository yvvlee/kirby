package infra

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/redis/go-redis/v9"

	"github.com/yvvlee/kirby/server/internal/conf"
)

// NewRedisClient creates the shared Redis client used by cache and rate-limiting adapters.
func NewRedisClient(ctx context.Context, cfg *conf.RedisConfig, logger *slog.Logger) (*redis.Client, func(), error) {
	if cfg == nil {
		return nil, nil, fmt.Errorf("redis configuration is required")
	}
	if cfg.Address == "" {
		return nil, nil, fmt.Errorf("redis address is required")
	}
	client := redis.NewClient(&redis.Options{
		Addr:     cfg.Address,
		Username: cfg.Username,
		Password: cfg.Password,
		DB:       int(cfg.GetDb()),
	})
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, nil, fmt.Errorf("connect to Redis: %w", err)
	}
	return client, func() {
		if err := client.Close(); err != nil {
			logger.Error("close Redis", "error", err)
		}
	}, nil
}
