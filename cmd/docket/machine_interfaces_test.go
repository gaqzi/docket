package main

import (
	"net/netip"
	"testing"

	"docket/internal/listen"

	"github.com/stretchr/testify/require"
)

// addressesOf is every address of every interface.
func addressesOf(interfaces []listen.Interface) []netip.Addr {
	var addrs []netip.Addr
	for _, iface := range interfaces {
		addrs = append(addrs, iface.Addrs...)
	}
	return addrs
}

func TestMachineInterfaces_ReportsIPv4AddressesAsIPv4(t *testing.T) {
	interfaces, err := machineInterfaces()
	require.NoError(t, err, "expected the machine's interfaces to be listed")
	addrs := addressesOf(interfaces)

	loopback := netip.MustParseAddr("127.0.0.1")

	require.Contains(t, addrs, loopback, "expected the loopback interface to carry %v as a plain IPv4 address (Is4), not 4-in-6", loopback)
}
