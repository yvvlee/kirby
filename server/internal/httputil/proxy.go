// Package httputil provides shared HTTP proxy, origin, client IP, and request ID utilities.
package httputil

import (
	"fmt"
	"net/netip"
)

func isTrustedAddr(trusted []netip.Prefix, address netip.Addr) bool {
	for _, prefix := range trusted {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

func parseRemoteAddr(value string) (netip.Addr, error) {
	if addressPort, err := netip.ParseAddrPort(value); err == nil {
		address := addressPort.Addr()
		if address.Zone() == "" {
			return address.Unmap(), nil
		}
	}
	address, err := netip.ParseAddr(value)
	if err != nil || address.Zone() != "" {
		return netip.Addr{}, fmt.Errorf("RemoteAddr does not contain a valid IP address")
	}
	return address.Unmap(), nil
}
