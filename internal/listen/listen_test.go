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

func TestTailnet(t *testing.T) {
	loopback := up("127.0.0.1")
	tests := []struct {
		name   string
		ifaces []listen.Interface
		port   int
		want   []string
	}{
		{
			name:   "a Tailscale address comes before loopback",
			ifaces: []listen.Interface{loopback, up("192.168.1.5"), up("100.89.80.60")},
			port:   4747,
			want:   []string{"100.89.80.60:4747", "127.0.0.1:4747"},
		},
		{
			name:   "no Tailscale address leaves loopback alone",
			ifaces: []listen.Interface{loopback, up("192.168.1.5")},
			port:   4747,
			want:   []string{"127.0.0.1:4747"},
		},
		{
			name:   "the lowest address of the range counts",
			ifaces: []listen.Interface{loopback, up("100.64.0.1")},
			port:   4747,
			want:   []string{"100.64.0.1:4747", "127.0.0.1:4747"},
		},
		{
			name:   "the highest address of the range counts",
			ifaces: []listen.Interface{loopback, up("100.127.255.254")},
			port:   4747,
			want:   []string{"100.127.255.254:4747", "127.0.0.1:4747"},
		},
		{
			name:   "the address just below the range does not",
			ifaces: []listen.Interface{loopback, up("100.63.255.255")},
			port:   4747,
			want:   []string{"127.0.0.1:4747"},
		},
		{
			name:   "the address just above the range does not",
			ifaces: []listen.Interface{loopback, up("100.128.0.1")},
			port:   4747,
			want:   []string{"127.0.0.1:4747"},
		},
		{
			name:   "a down interface does not count",
			ifaces: []listen.Interface{loopback, down("100.89.80.60")},
			port:   4747,
			want:   []string{"127.0.0.1:4747"},
		},
		{
			name:   "an IPv6 address is ignored",
			ifaces: []listen.Interface{loopback, up("fd7a:115c:a1e0::1", "::ffff:100.89.80.60")},
			port:   4747,
			want:   []string{"127.0.0.1:4747"},
		},
		{
			name:   "every Tailscale address is listened on, in interface order",
			ifaces: []listen.Interface{up("100.100.0.2"), loopback, up("100.70.0.9", "100.65.0.1"), up("100.99.0.3")},
			port:   4747,
			want:   []string{"100.100.0.2:4747", "100.70.0.9:4747", "100.65.0.1:4747", "100.99.0.3:4747", "127.0.0.1:4747"},
		},
		{
			name:   "the port is the one given",
			ifaces: []listen.Interface{loopback, up("100.89.80.60")},
			port:   5000,
			want:   []string{"100.89.80.60:5000", "127.0.0.1:5000"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := listen.Tailnet(tt.ifaces, tt.port)

			if len(got) != len(tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, got)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf("expected %v, got %v", tt.want, got)
				}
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
