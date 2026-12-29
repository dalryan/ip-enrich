package providers

import (
	"net"

	"github.com/dalryan/ip-enrich/internal/provider"
)

func validateResponseIP(requested, returned string) error {
	if returned == "" {
		return provider.ErrMissingIP
	}
	ip := net.ParseIP(returned)
	if ip == nil {
		return provider.ErrInvalidIP
	}
	if !ip.Equal(net.ParseIP(requested)) {
		return provider.ErrIPMismatch
	}
	return nil
}
