package infra

import (
	"github.com/google/wire"

	"github.com/yvvlee/kirby/server/internal/infra/object"
)

// ProviderSet provides shared infrastructure dependencies. Each provider owns
// and releases exactly the resources it creates.
var ProviderSet = wire.NewSet(
	NewLogger,
	NewDB, wire.Bind(new(Transactor), new(*DB)),
	NewRedis, wire.Bind(new(Cache), new(*Redis)),

	ProvideApplicationSecrets,
	object.NewS3Storage, wire.Bind(new(object.ObjectStorage), new(*object.S3Storage)),
)
