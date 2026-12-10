package httputil

import (
	"github.com/google/wire"

	"github.com/yvvlee/kirby/server/internal/conf"
)

// ProviderSet wires shared HTTP proxy utilities.
var ProviderSet = wire.NewSet(
	ProvideClientIPResolver,
)

// ProvideClientIPResolver builds the ClientIPResolver from application security settings.
func ProvideClientIPResolver(cfg *conf.Config) (*ClientIPResolver, error) {
	return NewClientIPResolver(cfg.GetSecurity().GetTrustedProxies())
}
