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

// Addresses returns the host:port addresses to listen on, all on port: each
// host in order, or 127.0.0.1 when there is none. With tailnet, every
// Tailscale address on an up interface comes first, unless a host is the
// unspecified address, which already covers them; one that is itself a host
// is listed once, in front. When tailnet finds no
// Tailscale address on an up interface, the warning says which addresses are
// used alone, even if a host is the unspecified address.
func Addresses(ifaces []Interface, hosts []string, tailnet bool, port int) (addrs []string, warning string) {
	p := strconv.Itoa(port)
	if len(hosts) == 0 {
		hosts = []string{"127.0.0.1"}
	}
	var own []string
	covered := false
	for _, host := range hosts {
		own = append(own, net.JoinHostPort(host, p))
		if a, err := netip.ParseAddr(host); err == nil && a.IsUnspecified() {
			covered = true
		}
	}
	if !tailnet {
		return own, ""
	}
	found := tailscaleAddrs(ifaces)
	if len(found) == 0 {
		return own, "no Tailscale address found; listening on " + strings.Join(own, ", ") + " only"
	}
	if covered {
		return own, ""
	}
	for _, a := range found {
		addrs = append(addrs, net.JoinHostPort(a.String(), p))
	}
	for _, addr := range own {
		if !slices.Contains(addrs, addr) {
			addrs = append(addrs, addr)
		}
	}
	return addrs, ""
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
				if !isTSNet(name) {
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

// TSNetNames returns the host of each host:port pair whose host ends in
// .ts.net, without the port.
func TSNetNames(hostPorts []string) []string {
	var out []string
	for _, hostPort := range hostPorts {
		if host, _, err := net.SplitHostPort(hostPort); err == nil && isTSNet(host) {
			out = append(out, host)
		}
	}
	return out
}

// isTSNet reports whether name ends in .ts.net, in any case.
func isTSNet(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".ts.net")
}

// HTTPSHosts returns the host:port names a browser sends as Host through the
// owner's HTTPS mapping to the bound addresses: each looked-up .ts.net name
// Hosts gives, on its port with a 3 in front. That is the owner's convention
// for production ports: 4747 is served as HTTPS on 34747. A port that leaves
// no valid port with a 3 in front adds nothing.
func HTTPSHosts(bound []string, ifaces []Interface, lookup func(netip.Addr) []string) []string {
	var out []string
	for _, hostPort := range Hosts(bound, ifaces, lookup, nil) {
		host, port, err := net.SplitHostPort(hostPort)
		if err != nil || !isTSNet(host) {
			continue
		}
		httpsPort := "3" + port
		if _, err := strconv.ParseUint(httpsPort, 10, 16); err != nil {
			continue
		}
		out = append(out, net.JoinHostPort(host, httpsPort))
	}
	return out
}
