// Package listen chooses the addresses docket listens on.
package listen

import (
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// Interface is one network interface of the machine: whether it is up and
// the addresses it carries.
type Interface struct {
	Up    bool
	Addrs []netip.Addr
}

var tailscaleRange = netip.MustParsePrefix("100.64.0.0/10")

// Tailnet returns the host:port addresses for -tailnet: every Tailscale
// address on an up interface, in interface order, then 127.0.0.1, all on port.
func Tailnet(ifaces []Interface, port int) []string {
	p := strconv.Itoa(port)
	var out []string
	for _, a := range tailscaleAddrs(ifaces) {
		out = append(out, net.JoinHostPort(a.String(), p))
	}
	return append(out, net.JoinHostPort("127.0.0.1", p))
}

// tailscaleAddrs returns every IPv4 address in 100.64.0.0/10 on an up
// interface, in interface order.
func tailscaleAddrs(ifaces []Interface) []netip.Addr {
	var out []netip.Addr
	for _, iface := range ifaces {
		if !iface.Up {
			continue
		}
		for _, a := range iface.Addrs {
			if a.Is4() && tailscaleRange.Contains(a) {
				out = append(out, a)
			}
		}
	}
	return out
}

// URL returns the page address for a bound host:port. When the host is an
// unspecified address it is the first Tailscale address on an up interface,
// else 127.0.0.1, on the same port; otherwise it is bound itself.
func URL(ifaces []Interface, bound string) string {
	host, port, err := net.SplitHostPort(bound)
	if err != nil {
		return "http://" + bound + "/"
	}
	if a, err := netip.ParseAddr(host); err != nil || !a.IsUnspecified() {
		return "http://" + bound + "/"
	}
	pageHost := "127.0.0.1"
	if tailscale := tailscaleAddrs(ifaces); len(tailscale) > 0 {
		pageHost = tailscale[0].String()
	}
	return "http://" + net.JoinHostPort(pageHost, port) + "/"
}

// Hosts returns the host:port names a browser may send as Host for the listen
// addresses: each address itself; for a wildcard address, every address of an
// up interface on its port; for each Tailscale address, the names lookup
// returns that end in .ts.net (any case), without the trailing dot, and the
// first label of each; and each extra host on the port of every listen
// address.
func Hosts(listenAddrs []string, ifaces []Interface, lookup func(netip.Addr) []string, extra []string) []string {
	var out []string
	allow := func(hostPort string) {
		if !slices.Contains(out, hostPort) {
			out = append(out, hostPort)
		}
	}
	add := func(host, port string) { allow(net.JoinHostPort(host, port)) }
	for _, listenAddr := range listenAddrs {
		allow(listenAddr)
		host, port, err := net.SplitHostPort(listenAddr)
		if err != nil {
			continue
		}
		var addrs []netip.Addr
		if a, err := netip.ParseAddr(host); err == nil && a.IsUnspecified() {
			for _, iface := range ifaces {
				if iface.Up {
					addrs = append(addrs, iface.Addrs...)
				}
			}
		} else if err == nil {
			addrs = append(addrs, a)
		}
		for _, a := range addrs {
			add(a.String(), port)
			if !a.Is4() || !tailscaleRange.Contains(a) {
				continue
			}
			for _, name := range lookup(a) {
				name = strings.TrimSuffix(name, ".")
				if !strings.HasSuffix(strings.ToLower(name), ".ts.net") {
					continue
				}
				add(name, port)
				add(strings.SplitN(name, ".", 2)[0], port)
			}
		}
		for _, host := range extra {
			add(host, port)
		}
	}
	return out
}
