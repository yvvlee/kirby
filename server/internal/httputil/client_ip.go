package httputil

import (
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/yvvlee/kirby/server/internal/conf"
)

// MaxForwardedForHops bounds work and memory used to parse one proxy chain.
const MaxForwardedForHops = 32

// ClientIPResolver reads the client address supplied by a reverse proxy.
// Forwarding headers are accepted by default for Nginx and ingress deployments.
type ClientIPResolver struct {
	trusted []netip.Prefix
}

// NewClientIPResolver constructs a client IP resolver for the configured trusted proxy CIDRs.
// A nil list trusts all IPv4 and IPv6 peers; an explicit empty list selects direct connections.
func NewClientIPResolver(trustedCIDRs []string) (*ClientIPResolver, error) {
	prefixes, err := conf.ParseTrustedProxyCIDRs(trustedCIDRs)
	if err != nil {
		return nil, err
	}
	return &ClientIPResolver{trusted: prefixes}, nil
}

// Resolve extracts the effective client address from direct or forwarded HTTP requests.
func (r *ClientIPResolver) Resolve(request *http.Request) (netip.Addr, error) {
	if r == nil {
		return netip.Addr{}, fmt.Errorf("client IP resolver is nil")
	}
	if request == nil {
		return netip.Addr{}, fmt.Errorf("HTTP request is nil")
	}
	remote, err := parseRemoteAddr(request.RemoteAddr)
	if err != nil {
		return netip.Addr{}, err
	}
	if !isTrustedAddr(r.trusted, remote) {
		return remote, nil
	}

	values := request.Header.Values("X-Forwarded-For")
	if len(values) == 0 {
		return remote, nil
	}
	parts := strings.Split(strings.Join(values, ","), ",")
	if len(parts) == 0 || len(parts) > MaxForwardedForHops {
		return netip.Addr{}, fmt.Errorf("X-Forwarded-For chain must contain between 1 and %d addresses", MaxForwardedForHops)
	}
	chain := make([]netip.Addr, len(parts))
	for index, part := range parts {
		value := strings.TrimSpace(part)
		address, parseErr := netip.ParseAddr(value)
		if value == "" || parseErr != nil || address.Zone() != "" {
			return netip.Addr{}, fmt.Errorf("X-Forwarded-For contains invalid IP at position %d", index+1)
		}
		chain[index] = address.Unmap()
	}

	for _, c := range slices.Backward(chain) {
		if !isTrustedAddr(r.trusted, c) {
			return c, nil
		}
	}
	return chain[0], nil
}
