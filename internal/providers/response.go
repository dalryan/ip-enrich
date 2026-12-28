package providers

import (
	"errors"
	"fmt"
	"net"
)

func validateResponseIP(requested, returned string) error {
	if returned == "" {
		return errors.New("response missing IP address")
	}
	ip := net.ParseIP(returned)
	if ip == nil {
		return errors.New("invalid IP address in response")
	}
	if !ip.Equal(net.ParseIP(requested)) {
		return fmt.Errorf("response IP %s does not match requested IP %s", ip, requested)
	}
	return nil
}
