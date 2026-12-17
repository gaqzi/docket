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
)

func TestTailscaleResolver_always_dials_the_tailscale_resolver(t *testing.T) {
	var dialled []string
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		dialled = append(dialled, address)
		return nil, errors.New("no network in this test")
	}

	_, err := tailscaleResolver(dial).LookupAddr(t.Context(), "100.89.80.60")

	if err == nil {
		t.Fatal("expected the lookup to fail as the fake dial fails")
	}
	if len(dialled) == 0 {
		t.Fatal("expected the lookup to dial the Tailscale resolver, it dialled nothing")
	}
	for _, address := range dialled {
		if address != "100.100.100.100:53" {
			t.Fatalf("expected every dial to go to 100.100.100.100:53, got %q", address)
		}
	}
}

var _ func(netip.Addr) []string = magicDNSNames
