//go:debug netdns=cgo

package main

// These tests are in package main because tailscaleResolver and magicDNSNames
// are unexported and no black-box path can reach the address the resolver dials
// or make its lookup fail.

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

func TestMagicDNSNames_a_lookup_that_fails_gives_no_names(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	names := magicDNSNames(ctx)(netip.MustParseAddr("100.89.80.60"))

	require.Empty(t, names, "expected no names from a lookup whose context has ended")
}

var _ func(context.Context) func(netip.Addr) []string = magicDNSNames
