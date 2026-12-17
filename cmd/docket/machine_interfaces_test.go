package main

import (
	"net/netip"
	"slices"
	"testing"
)

func TestMachineInterfaces_ReportsIPv4AddressesAsIPv4(t *testing.T) {
	interfaces, err := machineInterfaces()
	if err != nil {
		t.Fatalf("expected the machine's interfaces to be listed, got error: %v", err)
	}
	var addrs []netip.Addr
	for _, iface := range interfaces {
		addrs = append(addrs, iface.Addrs...)
	}

	loopback := netip.MustParseAddr("127.0.0.1")

	if !slices.Contains(addrs, loopback) {
		t.Errorf("expected the loopback interface to carry %v as a plain IPv4 address (Is4), not 4-in-6; got %v", loopback, addrs)
	}
}
