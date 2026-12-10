package infra

import (
	"github.com/google/wire"
)

// ProviderSet provides shared infrastructure dependencies. Each provider owns
// and releases exactly the resources it creates.
var ProviderSet = wire.NewSet(
	NewLogger,
	NewDB, wire.Bind(new(Transactor), new(*DB)),
	NewRedisClient,
	NewRedisCache, wire.Bind(new(Cache), new(*RedisCache)),
	NewRedisRateLimiter, wire.Bind(new(RateLimiter), new(*RedisRateLimiter)),

	ProvideApplicationSecrets,
	NewS3Storage, wire.Bind(new(ObjectStorage), new(*S3Storage)),
)
