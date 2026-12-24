package listen_test

import (
	"net/netip"
	"slices"
	"testing"

	"docket/internal/listen"
)

func up(addrs ...string) listen.Interface {
	i := listen.Interface{Up: true}
	for _, a := range addrs {
		i.Addrs = append(i.Addrs, netip.MustParseAddr(a))
	}
	return i
}

func down(addrs ...string) listen.Interface {
	i := up(addrs...)
	i.Up = false
	return i
}

func TestAddresses(t *testing.T) {
	loopback := up("127.0.0.1")
	lan := up("192.168.1.5")
	tests := []struct {
		name        string
		ifaces      []listen.Interface
		hosts       []string
		tailnet     bool
		port        int
		wantAddrs   []string
		wantWarning string
	}{
		{
			name:      "no host and no tailnet listens on loopback alone",
			ifaces:    []listen.Interface{loopback, lan, up("100.89.80.60")},
			port:      4747,
			wantAddrs: []string{"127.0.0.1:4747"},
		},
		{
			name:      "a host replaces the default",
			ifaces:    []listen.Interface{loopback, lan},
			hosts:     []string{"192.168.1.5"},
			port:      4747,
			wantAddrs: []string{"192.168.1.5:4747"},
		},
		{
			name:      "every host is listened on, in the order given",
			ifaces:    []listen.Interface{loopback, lan},
			hosts:     []string{"192.168.1.5", "127.0.0.1"},
			port:      4747,
			wantAddrs: []string{"192.168.1.5:4747", "127.0.0.1:4747"},
		},
		{
			name:      "without tailnet a Tailscale address is not listened on",
			ifaces:    []listen.Interface{loopback, lan, up("100.89.80.60")},
			hosts:     []string{"0.0.0.0"},
			port:      4747,
			wantAddrs: []string{"0.0.0.0:4747"},
		},
		{
			name:      "tailnet puts a Tailscale address in front of loopback",
			ifaces:    []listen.Interface{loopback, lan, up("100.89.80.60")},
			tailnet:   true,
			port:      4747,
			wantAddrs: []string{"100.89.80.60:4747", "127.0.0.1:4747"},
		},
		{
			name:      "the lowest address of the range counts",
			ifaces:    []listen.Interface{loopback, up("100.64.0.1")},
			tailnet:   true,
			port:      4747,
			wantAddrs: []string{"100.64.0.1:4747", "127.0.0.1:4747"},
		},
		{
			name:      "the highest address of the range counts",
			ifaces:    []listen.Interface{loopback, up("100.127.255.254")},
			tailnet:   true,
			port:      4747,
			wantAddrs: []string{"100.127.255.254:4747", "127.0.0.1:4747"},
		},
		{
			name:        "the address just below the range does not",
			ifaces:      []listen.Interface{loopback, up("100.63.255.255")},
			tailnet:     true,
			port:        4747,
			wantAddrs:   []string{"127.0.0.1:4747"},
			wantWarning: "no Tailscale address found; listening on 127.0.0.1:4747 only",
		},
		{
			name:        "the address just above the range does not",
			ifaces:      []listen.Interface{loopback, up("100.128.0.1")},
			tailnet:     true,
			port:        4747,
			wantAddrs:   []string{"127.0.0.1:4747"},
			wantWarning: "no Tailscale address found; listening on 127.0.0.1:4747 only",
		},
		{
			name:        "a down interface does not count",
			ifaces:      []listen.Interface{loopback, down("100.89.80.60")},
			tailnet:     true,
			port:        4747,
			wantAddrs:   []string{"127.0.0.1:4747"},
			wantWarning: "no Tailscale address found; listening on 127.0.0.1:4747 only",
		},
		{
			name:        "an IPv6 address is ignored",
			ifaces:      []listen.Interface{loopback, up("fd7a:115c:a1e0::1", "::ffff:100.89.80.60")},
			tailnet:     true,
			port:        4747,
			wantAddrs:   []string{"127.0.0.1:4747"},
			wantWarning: "no Tailscale address found; listening on 127.0.0.1:4747 only",
		},
		{
			name:      "every Tailscale address is listened on, in interface order",
			ifaces:    []listen.Interface{up("100.100.0.2"), loopback, up("100.70.0.9", "100.65.0.1"), up("100.99.0.3")},
			tailnet:   true,
			port:      4747,
			wantAddrs: []string{"100.100.0.2:4747", "100.70.0.9:4747", "100.65.0.1:4747", "100.99.0.3:4747", "127.0.0.1:4747"},
		},
		{
			name:      "the port is the one given",
			ifaces:    []listen.Interface{loopback, up("100.89.80.60")},
			tailnet:   true,
			port:      5000,
			wantAddrs: []string{"100.89.80.60:5000", "127.0.0.1:5000"},
		},
		{
			name:      "tailnet with a host puts the Tailscale address in front of it",
			ifaces:    []listen.Interface{loopback, lan, up("100.89.80.60")},
			hosts:     []string{"192.168.1.5"},
			tailnet:   true,
			port:      4747,
			wantAddrs: []string{"100.89.80.60:4747", "192.168.1.5:4747"},
		},
		{
			name:      "a Tailscale address is not added again when a host is it",
			ifaces:    []listen.Interface{loopback, up("100.89.80.60")},
			hosts:     []string{"100.89.80.60"},
			tailnet:   true,
			port:      4747,
			wantAddrs: []string{"100.89.80.60:4747"},
		},
		{
			name:      "a host that is a Tailscale address moves to the front",
			ifaces:    []listen.Interface{loopback, lan, up("100.89.80.60")},
			hosts:     []string{"192.168.1.5", "100.89.80.60"},
			tailnet:   true,
			port:      4747,
			wantAddrs: []string{"100.89.80.60:4747", "192.168.1.5:4747"},
		},
		{
			name:      "a Tailscale address is not added when a host is 0.0.0.0",
			ifaces:    []listen.Interface{loopback, lan, up("100.89.80.60")},
			hosts:     []string{"0.0.0.0"},
			tailnet:   true,
			port:      4747,
			wantAddrs: []string{"0.0.0.0:4747"},
		},
		{
			name:        "tailnet with a host of 0.0.0.0 and no Tailscale address still warns",
			ifaces:      []listen.Interface{loopback, lan},
			hosts:       []string{"0.0.0.0"},
			tailnet:     true,
			port:        4747,
			wantAddrs:   []string{"0.0.0.0:4747"},
			wantWarning: "no Tailscale address found; listening on 0.0.0.0:4747 only",
		},
		{
			name:      "a Tailscale address is not added when 0.0.0.0 is one of several hosts",
			ifaces:    []listen.Interface{loopback, up("100.89.80.60")},
			hosts:     []string{"127.0.0.2", "0.0.0.0"},
			tailnet:   true,
			port:      4747,
			wantAddrs: []string{"127.0.0.2:4747", "0.0.0.0:4747"},
		},
		{
			name:        "tailnet with no Tailscale address names the hosts in the warning",
			ifaces:      []listen.Interface{loopback, lan},
			hosts:       []string{"192.168.1.5", "127.0.0.1"},
			tailnet:     true,
			port:        4747,
			wantAddrs:   []string{"192.168.1.5:4747", "127.0.0.1:4747"},
			wantWarning: "no Tailscale address found; listening on 192.168.1.5:4747, 127.0.0.1:4747 only",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotAddrs, gotWarning := listen.Addresses(tt.ifaces, tt.hosts, tt.tailnet, tt.port)

			if !slices.Equal(tt.wantAddrs, gotAddrs) {
				t.Fatalf("expected addresses %v, got %v", tt.wantAddrs, gotAddrs)
			}
			if tt.wantWarning != gotWarning {
				t.Fatalf("expected warning %q, got %q", tt.wantWarning, gotWarning)
			}
		})
	}
}

func names(byAddr map[string][]string) func(netip.Addr) []string {
	return func(a netip.Addr) []string { return byAddr[a.String()] }
}

func TestHosts(t *testing.T) {
	loopback := up("127.0.0.1")
	magic := names(map[string][]string{
		"100.89.80.60": {"coder.feist-wage.ts.net."},
		"192.168.1.5":  {"router.lan."},
	})
	tests := []struct {
		name   string
		listen []string
		ifaces []listen.Interface
		lookup func(netip.Addr) []string
		extra  []string
		want   []string
	}{
		{
			name:   "a loopback listen address is allowed as it is",
			listen: []string{"127.0.0.1:4747"},
			ifaces: []listen.Interface{loopback},
			lookup: magic,
			want:   []string{"127.0.0.1:4747"},
		},
		{
			name:   "a Tailscale address adds its name without the trailing dot and its first label",
			listen: []string{"100.89.80.60:4747", "127.0.0.1:4747"},
			ifaces: []listen.Interface{loopback, up("100.89.80.60")},
			lookup: magic,
			want:   []string{"100.89.80.60:4747", "127.0.0.1:4747", "coder.feist-wage.ts.net:4747", "coder:4747"},
		},
		{
			name:   "a Tailscale address with no name adds none",
			listen: []string{"100.89.80.60:4747"},
			ifaces: []listen.Interface{up("100.89.80.60")},
			lookup: names(nil),
			want:   []string{"100.89.80.60:4747"},
		},
		{
			name:   "an address outside the Tailscale range is never looked up",
			listen: []string{"192.168.1.5:4747"},
			ifaces: []listen.Interface{up("192.168.1.5")},
			lookup: magic,
			want:   []string{"192.168.1.5:4747"},
		},
		{
			name:   "each extra host is allowed on the port of the listen addresses",
			listen: []string{"127.0.0.1:4747"},
			ifaces: []listen.Interface{loopback},
			lookup: names(nil),
			extra:  []string{"mybox.example", "other.example"},
			want:   []string{"127.0.0.1:4747", "mybox.example:4747", "other.example:4747"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := listen.Hosts(tt.listen, tt.ifaces, tt.lookup, tt.extra)

			slices.Sort(got)
			slices.Sort(tt.want)
			if !slices.Equal(tt.want, got) {
				t.Fatalf("expected %v, got %v", tt.want, got)
			}
		})
	}
}

func TestHosts_a_wildcard_listen_address_allows_every_address_of_an_up_interface(t *testing.T) {
	ifaces := []listen.Interface{up("127.0.0.1"), up("192.168.1.5", "fd7a:115c:a1e0::1"), down("10.0.0.9"), up("100.89.80.60")}
	lookup := names(map[string][]string{"100.89.80.60": {"coder.feist-wage.ts.net."}})
	for _, wildcard := range []string{"0.0.0.0:4747", "[::]:4747"} {
		t.Run(wildcard, func(t *testing.T) {
			got := listen.Hosts([]string{wildcard}, ifaces, lookup, nil)

			for _, want := range []string{"127.0.0.1:4747", "192.168.1.5:4747", "[fd7a:115c:a1e0::1]:4747", "100.89.80.60:4747", "coder.feist-wage.ts.net:4747", "coder:4747"} {
				if !slices.Contains(got, want) {
					t.Errorf("expected %q to be allowed for %s, got %v", want, wildcard, got)
				}
			}
			if slices.Contains(got, "10.0.0.9:4747") {
				t.Errorf("expected the down interface's address not to be allowed, got %v", got)
			}
		})
	}
}

func TestHosts_only_names_under_ts_net_are_allowed_from_a_lookup(t *testing.T) {
	lookup := names(map[string][]string{"100.89.80.60": {"attacker.example.", "Coder.Feist-Wage.TS.NET."}})

	got := listen.Hosts([]string{"100.89.80.60:4747"}, []listen.Interface{up("100.89.80.60")}, lookup, nil)

	slices.Sort(got)
	want := []string{"100.89.80.60:4747", "Coder.Feist-Wage.TS.NET:4747", "Coder:4747"}
	if !slices.Equal(want, got) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func TestHTTPSHosts_are_only_the_looked_up_ts_net_names_on_the_port_with_a_3_in_front(t *testing.T) {
	ifaces := []listen.Interface{up("127.0.0.1"), up("192.168.1.5"), up("100.89.80.60")}
	lookup := names(map[string][]string{
		"100.89.80.60": {"coder.feist-wage.ts.net.", "Box.Feist-Wage.TS.NET.", "attacker.example."},
	})
	tests := []struct {
		name  string
		bound []string
		want  []string
	}{
		{name: "port 4747", bound: []string{"100.89.80.60:4747", "127.0.0.1:4747"}, want: []string{"coder.feist-wage.ts.net:34747", "Box.Feist-Wage.TS.NET:34747"}},
		{name: "port 5000", bound: []string{"100.89.80.60:5000", "127.0.0.1:5000"}, want: []string{"coder.feist-wage.ts.net:35000", "Box.Feist-Wage.TS.NET:35000"}},
		{name: "the wildcard address", bound: []string{"0.0.0.0:4747"}, want: []string{"coder.feist-wage.ts.net:34747", "Box.Feist-Wage.TS.NET:34747"}},
		{name: "loopback alone", bound: []string{"127.0.0.1:4747"}},
		{name: "a five-digit port, which leaves no valid port", bound: []string{"100.89.80.60:10000"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := listen.HTTPSHosts(tt.bound, ifaces, lookup)

			if !slices.Equal(tt.want, got) {
				t.Fatalf("expected %v, got %v", tt.want, got)
			}
		})
	}
}

func TestTSNetNames_are_the_hosts_under_ts_net_without_the_port(t *testing.T) {
	got := listen.TSNetNames([]string{"127.0.0.1:4747", "coder.feist-wage.ts.net:4747", "coder:4747", "attacker.example:4747"})

	if want := []string{"coder.feist-wage.ts.net"}; !slices.Equal(want, got) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func TestURL(t *testing.T) {
	loopback := up("127.0.0.1")
	tests := []struct {
		name   string
		ifaces []listen.Interface
		bound  string
		want   string
	}{
		{
			name:   "a wildcard names the Tailscale address when there is one",
			ifaces: []listen.Interface{loopback, up("192.168.1.5"), up("100.89.80.60")},
			bound:  "0.0.0.0:4747",
			want:   "http://100.89.80.60:4747/",
		},
		{
			name:   "a wildcard names the first Tailscale address in interface order",
			ifaces: []listen.Interface{loopback, up("100.70.0.9"), up("100.89.80.60")},
			bound:  "0.0.0.0:4747",
			want:   "http://100.70.0.9:4747/",
		},
		{
			name:   "a wildcard names loopback when there is no Tailscale address",
			ifaces: []listen.Interface{loopback, up("192.168.1.5")},
			bound:  "0.0.0.0:4747",
			want:   "http://127.0.0.1:4747/",
		},
		{
			name:   "a wildcard ignores a Tailscale address on a down interface",
			ifaces: []listen.Interface{loopback, down("100.89.80.60")},
			bound:  "0.0.0.0:4747",
			want:   "http://127.0.0.1:4747/",
		},
		{
			name:   "a wildcard keeps the port it was given",
			ifaces: []listen.Interface{loopback, up("100.89.80.60")},
			bound:  "0.0.0.0:5000",
			want:   "http://100.89.80.60:5000/",
		},
		{
			name:   "the IPv6 wildcard names the Tailscale address like the IPv4 one",
			ifaces: []listen.Interface{loopback, up("100.89.80.60")},
			bound:  "[::]:4747",
			want:   "http://100.89.80.60:4747/",
		},
		{
			name:   "the IPv6 wildcard names loopback when there is no Tailscale address",
			ifaces: []listen.Interface{loopback, up("192.168.1.5")},
			bound:  "[::]:4747",
			want:   "http://127.0.0.1:4747/",
		},
		{
			name:   "a named address stays itself",
			ifaces: []listen.Interface{loopback, up("192.168.1.5"), up("100.89.80.60")},
			bound:  "192.168.1.5:4747",
			want:   "http://192.168.1.5:4747/",
		},
		{
			name:   "loopback stays itself",
			ifaces: []listen.Interface{loopback, up("100.89.80.60")},
			bound:  "127.0.0.1:4747",
			want:   "http://127.0.0.1:4747/",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := listen.URL(tt.ifaces, tt.bound)

			if got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}
