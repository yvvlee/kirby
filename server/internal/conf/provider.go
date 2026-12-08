package conf

import (
	"github.com/google/wire"
)

// ProviderSet provides the configuration source and its cleanup.
var ProviderSet = wire.NewSet(
	NewConfig,
	// Taking fields from *Config also provides their addresses without copying configuration.
	wire.FieldsOf(new(*Config), "Redis", "Database", "ObjectStorage"),
)
