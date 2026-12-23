//go:debug netdns=cgo

package main

// This test is in package main because tailscaleResolver is unexported and no
// black-box path can reach the address its resolver dials.

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
)

// requireEveryDialTo requires each dialled address to be want.
func requireEveryDialTo(t *testing.T, want string, dialled []string) {
	t.Helper()
	for _, address := range dialled {
		require.Equal(t, want, address, "expected every dial to go to %s", want)
	}
}

func TestTailscaleResolver_always_dials_the_tailscale_resolver(t *testing.T) {
	var dialled []string
	dial := func(_ context.Context, _, address string) (net.Conn, error) {
		dialled = append(dialled, address)
		return nil, errors.New("no network in this test")
	}

	_, err := tailscaleResolver(dial).LookupAddr(t.Context(), "100.89.80.60")

	require.Error(t, err, "expected the lookup to fail as the fake dial fails")
	require.NotEmpty(t, dialled, "expected the lookup to dial the Tailscale resolver, it dialled nothing")
	requireEveryDialTo(t, "100.100.100.100:53", dialled)
}

var _ func(netip.Addr) []string = magicDNSNames
