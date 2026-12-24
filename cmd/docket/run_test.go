package main

import (
	"context"
	"encoding/json"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"docket/internal/listen"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *syncBuffer) lines() []string {
	s := strings.TrimSpace(b.String())
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func loopbackOnly() ([]listen.Interface, error) {
	return []listen.Interface{{Up: true, Addrs: []netip.Addr{netip.MustParseAddr("127.0.0.1")}}}, nil
}

func tailnetAndLoopback() ([]listen.Interface, error) {
	return []listen.Interface{
		{Up: true, Addrs: []netip.Addr{netip.MustParseAddr("127.0.0.1")}},
		{Up: true, Addrs: []netip.Addr{netip.MustParseAddr("100.89.80.60")}},
	}, nil
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

type running struct {
	stderr *syncBuffer
	done   chan error
	cancel context.CancelFunc
}

func noNames(netip.Addr) []string { return nil }

func start(t *testing.T, interfaces func() ([]listen.Interface, error), args ...string) *running {
	t.Helper()
	return startNamed(t, interfaces, noNames, args...)
}

func startNamed(t *testing.T, interfaces func() ([]listen.Interface, error), lookup func(netip.Addr) []string, args ...string) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	r := &running{stderr: &syncBuffer{}, done: make(chan error, 1), cancel: cancel}
	args = append(args, "-log", filepath.Join(t.TempDir(), "log.jsonl"))
	go func() { r.done <- run(ctx, args, interfaces, lookup, r.stderr) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-r.done:
		case <-time.After(5 * time.Second):
		}
	})
	return r
}

func (r *running) waitForLines(t *testing.T, n int) []string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if lines := r.stderr.lines(); len(lines) >= n {
			return lines
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected %d start-up lines within 5s, got %q", n, r.stderr.String())
	return nil
}

func (r *running) stop(t *testing.T) error {
	t.Helper()
	r.cancel()
	select {
	case err := <-r.done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("expected run to return after its context was cancelled")
		return nil
	}
}

func finish(t *testing.T, r *running) error {
	t.Helper()
	select {
	case err := <-r.done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("expected run to return an error")
		return nil
	}
}

var startLine = regexp.MustCompile(`^docket on http://(127\.0\.0\.\d):(\d+)/$`)

func TestRun_with_tailnet_and_no_Tailscale_address_warns_first_then_serves_on_loopback(t *testing.T) {
	port := freePort(t)
	r := start(t, loopbackOnly, "-tailnet", "-port", strconv.Itoa(port))

	lines := r.waitForLines(t, 2)
	err := r.stop(t)

	want := []string{
		"no Tailscale address found; listening on 127.0.0.1:" + strconv.Itoa(port) + " only",
		"docket on http://127.0.0.1:" + strconv.Itoa(port) + "/",
	}
	if len(lines) != 2 || lines[0] != want[0] || lines[1] != want[1] {
		t.Fatalf("expected start-up lines %q, got %q", want, lines)
	}
	if err != nil {
		t.Fatalf("expected run to return nil after the context is cancelled, got %v", err)
	}
}

func TestRun_prints_one_line_per_address_with_the_actual_port_and_serves_on_each(t *testing.T) {
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-listen", "127.0.0.2", "-port", "0")

	lines := r.waitForLines(t, 2)

	var got []string
	for i, host := range []string{"127.0.0.1", "127.0.0.2"} {
		m := startLine.FindStringSubmatch(lines[i])
		if m == nil || m[1] != host {
			t.Fatalf("expected line %d to be %q on an actual port, got %q", i+1, "docket on http://"+host+":<port>/", lines[i])
		}
		if m[2] == "0" {
			t.Fatalf("expected the actual port, not 0, in %q", lines[i])
		}
		res, err := http.Get("http://" + net.JoinHostPort(host, m[2]) + "/api/board")
		if err != nil {
			t.Fatalf("expected docket to answer on %s:%s: %v", host, m[2], err)
		}
		res.Body.Close()
		got = append(got, lines[i])
	}
	if len(lines) != 2 {
		t.Fatalf("expected exactly two start-up lines and no warning, got %q", got)
	}
	if err := r.stop(t); err != nil {
		t.Fatalf("expected nil on cancel, got %v", err)
	}
}

func TestRun_with_one_listen_flag_prints_only_its_start_line_and_no_Tailscale_warning(t *testing.T) {
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-port", "0")

	lines := r.waitForLines(t, 1)
	err := r.stop(t)

	if len(lines) != 1 || !startLine.MatchString(lines[0]) || !strings.HasPrefix(lines[0], "docket on http://127.0.0.1:") {
		t.Fatalf("expected exactly one line %q on an actual port, got %q", "docket on http://127.0.0.1:<port>/", lines)
	}
	if strings.Contains(r.stderr.String(), "no Tailscale address found") {
		t.Fatalf("expected no warning when -listen names the address, got %q", r.stderr.String())
	}
	if err != nil {
		t.Fatalf("expected nil on cancel, got %v", err)
	}
}

func TestRun_with_tailnet_and_a_Tailscale_address_does_not_warn(t *testing.T) {
	port := strconv.Itoa(freePort(t))
	r := start(t, tailnetAndLoopback, "-tailnet", "-port", port)

	err, lines := r.settle()

	requireTailscaleFirst(t, err, lines, port)
	if strings.Contains(r.stderr.String(), "no Tailscale address found") {
		t.Fatalf("expected no warning when a Tailscale address exists, got %q", r.stderr.String())
	}
}

func TestRun_tells_a_session_posting_to_any_address_the_first_listeners_url(t *testing.T) {
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-listen", "127.0.0.2", "-port", "0")
	lines := r.waitForLines(t, 2)
	first := startLine.FindStringSubmatch(lines[0])
	second := startLine.FindStringSubmatch(lines[1])
	if first == nil || second == nil {
		t.Fatalf("expected two start-up lines on actual ports, got %q", lines)
	}
	body := `{"session":"s1","project":"/work/shop","source":"story-1","kind":"story","briefing":"b","asks":[{"question":"Q?","options":["a","b"],"recommendation":"a","why":"w"}]}`

	res, err := http.Post("http://"+net.JoinHostPort("127.0.0.2", second[2])+"/api/asks", "application/json", strings.NewReader(body))

	if err != nil {
		t.Fatalf("expected docket to answer on 127.0.0.2:%s: %v", second[2], err)
	}
	defer res.Body.Close()
	var answer struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil {
		t.Fatalf("expected a JSON answer, got %v (status %d)", err, res.StatusCode)
	}
	want := "http://127.0.0.1:" + first[2] + "/"
	if answer.URL != want {
		t.Fatalf("expected the answer's url %q, got %q", want, answer.URL)
	}
}

// settle waits until run has returned or printed both start-up lines.
func (r *running) settle() (error, []string) {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-r.done:
			return err, r.stderr.lines()
		default:
		}
		if lines := r.stderr.lines(); len(lines) >= 2 {
			return nil, lines
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil, r.stderr.lines()
}

// requireTailscaleFirst accepts a host that cannot listen on the Tailscale
// address; otherwise it requires the two start-up lines and the loopback page.
func requireTailscaleFirst(t *testing.T, err error, lines []string, port string) {
	t.Helper()
	prefix := "cannot listen on 100.89.80.60:" + port + ": "
	if err != nil {
		if !strings.HasPrefix(err.Error(), prefix) {
			t.Fatalf("expected %q or two start-up lines, got err %v", prefix, err)
		}
		return
	}
	want := []string{"docket on http://100.89.80.60:" + port + "/", "docket on http://127.0.0.1:" + port + "/"}
	if !slices.Equal(want, lines) {
		t.Fatalf("expected start-up lines %q, got %q", want, lines)
	}
	res, getErr := http.Get("http://127.0.0.1:" + port + "/api/board")
	if getErr != nil {
		t.Fatalf("expected docket to answer on 127.0.0.1:%s: %v", port, getErr)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200 from /api/board, got %d", res.StatusCode)
	}
}

func TestRun_an_address_that_cannot_be_listened_on_returns_the_system_reason(t *testing.T) {
	r := start(t, loopbackOnly, "-listen", "203.0.113.9", "-port", "5000")

	err := finish(t, r)

	if err == nil || !strings.HasPrefix(err.Error(), "cannot listen on 203.0.113.9:5000: ") || len(err.Error()) <= len("cannot listen on 203.0.113.9:5000: ") {
		t.Fatalf("expected %q followed by the system's reason, got %v", "cannot listen on 203.0.113.9:5000: ", err)
	}
}

func TestRun_when_a_later_address_fails_the_ones_already_opened_are_closed(t *testing.T) {
	port := freePort(t)
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-listen", "203.0.113.9", "-port", strconv.Itoa(port))

	err := finish(t, r)

	if err == nil || !strings.HasPrefix(err.Error(), "cannot listen on 203.0.113.9:"+strconv.Itoa(port)+": ") {
		t.Fatalf("expected the second address to fail, got %v", err)
	}
	again, listenErr := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if listenErr != nil {
		t.Fatalf("expected 127.0.0.1:%d to be closed again, got %v", port, listenErr)
	}
	again.Close()
}

func TestRun_a_listen_flag_with_a_port_is_a_usage_error(t *testing.T) {
	r := start(t, loopbackOnly, "-listen", "127.0.0.1:5000")

	err := finish(t, r)

	if err == nil || err.Error() != "-listen takes a host without a port: 127.0.0.1:5000" {
		t.Fatalf("expected the usage error %q, got %v", "-listen takes a host without a port: 127.0.0.1:5000", err)
	}
}

func TestRun_refuses_a_request_with_a_foreign_host_header_on_a_listening_address(t *testing.T) {
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-port", "0")
	lines := r.waitForLines(t, 1)
	m := startLine.FindStringSubmatch(lines[0])
	if m == nil {
		t.Fatalf("expected a start-up line on an actual port, got %q", lines)
	}
	address := net.JoinHostPort("127.0.0.1", m[2])
	foreign, err := http.NewRequest("GET", "http://"+address+"/api/board", nil)
	if err != nil {
		t.Fatal(err)
	}
	foreign.Host = "attacker.example"
	real, err := http.NewRequest("GET", "http://"+address+"/api/board", nil)
	if err != nil {
		t.Fatal(err)
	}

	refused, err := http.DefaultClient.Do(foreign)
	if err != nil {
		t.Fatalf("expected docket to answer on %s: %v", address, err)
	}
	defer refused.Body.Close()
	served, err := http.DefaultClient.Do(real)
	if err != nil {
		t.Fatalf("expected docket to answer on %s: %v", address, err)
	}
	defer served.Body.Close()

	if refused.StatusCode != http.StatusForbidden || served.StatusCode != http.StatusOK {
		t.Fatalf("expected 403 for Host attacker.example and 200 for Host %s, got %d and %d", address, refused.StatusCode, served.StatusCode)
	}
}

var wildcardStartLine = regexp.MustCompile(`^docket on http://0\.0\.0\.0:(\d+)/$`)

func tailnetLoopbackAndLan() ([]listen.Interface, error) {
	return []listen.Interface{
		{Up: true, Addrs: []netip.Addr{netip.MustParseAddr("127.0.0.1")}},
		{Up: true, Addrs: []netip.Addr{netip.MustParseAddr("192.168.1.5")}},
		{Up: true, Addrs: []netip.Addr{netip.MustParseAddr("100.89.80.60")}},
	}, nil
}

func magicDNS(addr netip.Addr) []string {
	if addr == netip.MustParseAddr("100.89.80.60") {
		return []string{"coder.feist-wage.ts.net."}
	}
	return nil
}

// statuses is the status each Host gets from GET /api/board on address.
func statuses(t *testing.T, address string, hosts ...string) map[string]int {
	t.Helper()
	got := map[string]int{}
	for _, host := range hosts {
		req, err := http.NewRequest("GET", "http://"+address+"/api/board", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("expected docket to answer on %s: %v", address, err)
		}
		res.Body.Close()
		got[host] = res.StatusCode
	}
	return got
}

func TestRun_a_wildcard_listen_allows_the_machines_own_addresses_as_host(t *testing.T) {
	r := startNamed(t, tailnetLoopbackAndLan, noNames, "-listen", "0.0.0.0", "-port", "0")
	lines := r.waitForLines(t, 1)
	m := wildcardStartLine.FindStringSubmatch(lines[0])
	if m == nil {
		t.Fatalf("expected a start-up line for 0.0.0.0 on an actual port, got %q", lines)
	}
	p := m[1]

	got := statuses(t, "127.0.0.1:"+p, "127.0.0.1:"+p, "192.168.1.5:"+p, "100.89.80.60:"+p, "attacker.example:"+p)

	want := map[string]int{"127.0.0.1:" + p: 200, "192.168.1.5:" + p: 200, "100.89.80.60:" + p: 200, "attacker.example:" + p: 403}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the status of each Host %v, got %v", want, got)
	}
}

func TestRun_allows_the_magicdns_name_its_first_label_and_a_host_flag_name_as_host(t *testing.T) {
	r := startNamed(t, tailnetLoopbackAndLan, magicDNS, "-listen", "0.0.0.0", "-port", "0", "-host", "mybox.example")
	lines := r.waitForLines(t, 1)
	m := wildcardStartLine.FindStringSubmatch(lines[0])
	if m == nil {
		t.Fatalf("expected a start-up line for 0.0.0.0 on an actual port, got %q", lines)
	}
	p := m[1]

	got := statuses(t, "127.0.0.1:"+p, "coder.feist-wage.ts.net:"+p, "coder:"+p, "mybox.example:"+p, "attacker.example:"+p, "coder.feist-wage.ts.net.:"+p)

	want := map[string]int{
		"coder.feist-wage.ts.net:" + p:  200,
		"coder:" + p:                    200,
		"mybox.example:" + p:            200,
		"attacker.example:" + p:         403,
		"coder.feist-wage.ts.net.:" + p: 403,
	}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the status of each Host %v, got %v", want, got)
	}
}

// fourDigitPort is a free port below 10000 that is not 4747, so that a 3 in
// front of it is a valid port and not 34747.
func fourDigitPort(t *testing.T) string {
	t.Helper()
	for port := 5000; port < 10000; port++ {
		l, err := net.Listen("tcp4", "0.0.0.0:"+strconv.Itoa(port))
		if err != nil {
			continue
		}
		l.Close()
		return strconv.Itoa(port)
	}
	t.Fatal("expected a free port from 5000 to 9999")
	return ""
}

// startOnWildcard starts docket on port of every address of a machine with a
// MagicDNS name, and waits until it serves.
func startOnWildcard(t *testing.T, port string, flags ...string) {
	t.Helper()
	r := startNamed(t, tailnetLoopbackAndLan, magicDNS, append([]string{"-listen", "0.0.0.0", "-port", port}, flags...)...)
	r.waitForLines(t, 1)
	if want := []string{"docket on http://0.0.0.0:" + port + "/"}; !slices.Equal(want, r.stderr.lines()) {
		t.Fatalf("expected the only output line %q, got %q", want, r.stderr.lines())
	}
}

func TestRun_tailnet_allows_only_the_machines_ts_net_name_as_host_on_the_https_port(t *testing.T) {
	p := fourDigitPort(t)
	startOnWildcard(t, p, "-tailnet", "-host", "mybox.example", "-host", "other.feist-wage.ts.net")
	want := map[string]int{
		"coder.feist-wage.ts.net:" + p:  200,
		"coder.feist-wage.ts.net:3" + p: 200,
		"Coder.Feist-Wage.TS.NET:3" + p: 200,
		"coder.feist-wage.ts.net:2" + p: 403,
		"coder.feist-wage.ts.net:34747": 403,
		"coder.feist-wage.ts.net":       403,
		"attacker.example:3" + p:        403,
		"mybox.example:3" + p:           403,
		"other.feist-wage.ts.net:3" + p: 403,
		"coder:3" + p:                   403,
		"localhost:3" + p:               403,
		"127.0.0.1:3" + p:               403,
		"192.168.1.5:3" + p:             403,
		"100.89.80.60:3" + p:            403,
	}

	got := statuses(t, "127.0.0.1:"+p, slices.Collect(maps.Keys(want))...)

	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the status of each Host %v, got %v", want, got)
	}
}

func TestRun_without_tailnet_refuses_the_ts_net_name_on_the_https_port(t *testing.T) {
	p := fourDigitPort(t)
	startOnWildcard(t, p)

	got := statuses(t, "127.0.0.1:"+p, "coder.feist-wage.ts.net:"+p, "coder.feist-wage.ts.net:3"+p)

	want := map[string]int{"coder.feist-wage.ts.net:" + p: 200, "coder.feist-wage.ts.net:3" + p: 403}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the status of each Host %v, got %v", want, got)
	}
}

func TestRun_a_post_from_the_https_port_is_accepted_only_from_the_ts_net_name_with_tailnet(t *testing.T) {
	const name = "coder.feist-wage.ts.net"
	tests := []struct {
		name    string
		tailnet bool
		// host and origin end in a prefix that the listen port completes.
		host   string
		origin string
		want   int
	}{
		{name: "the page on the https port", tailnet: true, host: name + ":3", origin: "https://" + name + ":3", want: 200},
		{name: "the staging port on the name", tailnet: true, host: name + ":", origin: "https://" + name + ":2", want: 403},
		{name: "another name on the https port", tailnet: true, host: name + ":", origin: "https://attacker.example:3", want: 403},
		{name: "localhost on the https port", tailnet: true, host: name + ":", origin: "https://localhost:3", want: 403},
		{name: "an address on the https port", tailnet: true, host: name + ":", origin: "https://100.89.80.60:3", want: 403},
		{name: "the https port without tailnet", host: name + ":", origin: "https://" + name + ":3", want: 403},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := fourDigitPort(t)
			startOnWildcard(t, p, "-tailnet="+strconv.FormatBool(tt.tailnet))
			body := `{"session":"s1","project":"/work/shop","source":"story-1","kind":"story","briefing":"b","asks":[{"question":"Q?","options":["a","b"],"recommendation":"a","why":"w"}]}`
			req, err := http.NewRequest("POST", "http://127.0.0.1:"+p+"/api/asks", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			req.Host = tt.host + p
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", tt.origin+p)

			res, err := http.DefaultClient.Do(req)

			if err != nil {
				t.Fatalf("expected docket to answer on 127.0.0.1:%s: %v", p, err)
			}
			res.Body.Close()
			if res.StatusCode != tt.want {
				t.Fatalf("expected %d for Host %s and Origin %s, got %d", tt.want, req.Host, tt.origin+p, res.StatusCode)
			}
		})
	}
}

func TestRun_tailnet_on_a_five_digit_port_starts_and_allows_no_https_port(t *testing.T) {
	p := strconv.Itoa(freePort(t))
	if len(p) != 5 {
		t.Skipf("the system gave port %s, not one of five digits", p)
	}
	startOnWildcard(t, p, "-tailnet")

	got := statuses(t, "127.0.0.1:"+p, "coder.feist-wage.ts.net:"+p, "coder.feist-wage.ts.net:3"+p)

	want := map[string]int{"coder.feist-wage.ts.net:" + p: 200, "coder.feist-wage.ts.net:3" + p: 403}
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("expected the status of each Host %v, got %v", want, got)
	}
}

func TestRun_without_a_flag_listens_on_loopback_and_prints_one_line_without_a_warning(t *testing.T) {
	port := freePort(t)
	r := start(t, tailnetLoopbackAndLan, "-port", strconv.Itoa(port))

	lines := r.waitForLines(t, 1)
	res, getErr := http.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/api/board")
	if getErr != nil {
		t.Fatalf("expected docket to answer on 127.0.0.1:%d: %v", port, getErr)
	}
	res.Body.Close()
	err := r.stop(t)

	want := []string{"docket on http://127.0.0.1:" + strconv.Itoa(port) + "/"}
	if !slices.Equal(want, r.stderr.lines()) || !slices.Equal(want, lines) {
		t.Fatalf("expected the only output line %q, got %q", want, r.stderr.lines())
	}
	if err != nil {
		t.Fatalf("expected nil on cancel, got %v", err)
	}
}

func TestRun_tailnet_together_with_listen_adds_the_Tailscale_address_in_front_of_the_host(t *testing.T) {
	port := strconv.Itoa(freePort(t))
	r := start(t, tailnetAndLoopback, "-tailnet", "-listen", "127.0.0.2", "-port", port)

	err, lines := r.settle()

	prefix := "cannot listen on 100.89.80.60:" + port + ": "
	if err != nil {
		if !strings.HasPrefix(err.Error(), prefix) {
			t.Fatalf("expected %q or two start-up lines, got err %v", prefix, err)
		}
		return
	}
	want := []string{"docket on http://100.89.80.60:" + port + "/", "docket on http://127.0.0.2:" + port + "/"}
	if !slices.Equal(want, lines) {
		t.Fatalf("expected start-up lines %q, got %q", want, lines)
	}
}

func TestRun_tailnet_together_with_listen_and_no_Tailscale_address_warns_and_serves_on_the_host(t *testing.T) {
	port := strconv.Itoa(freePort(t))
	r := start(t, loopbackOnly, "-tailnet", "-listen", "127.0.0.2", "-port", port)

	lines := r.waitForLines(t, 2)
	res, getErr := http.Get("http://127.0.0.2:" + port + "/api/board")
	if getErr != nil {
		t.Fatalf("expected docket to answer on 127.0.0.2:%s: %v", port, getErr)
	}
	res.Body.Close()
	err := r.stop(t)

	want := []string{
		"no Tailscale address found; listening on 127.0.0.2:" + port + " only",
		"docket on http://127.0.0.2:" + port + "/",
	}
	if !slices.Equal(want, lines) {
		t.Fatalf("expected start-up lines %q, got %q", want, lines)
	}
	if err != nil {
		t.Fatalf("expected nil on cancel, got %v", err)
	}
}

func TestRun_tells_a_session_the_url_of_the_address_its_page_is_reached_on(t *testing.T) {
	tests := []struct {
		name       string
		interfaces func() ([]listen.Interface, error)
		flags      []string
		wantHost   string
	}{
		{name: "loopback with no flag even when the machine has a Tailscale address", interfaces: tailnetLoopbackAndLan, wantHost: "127.0.0.1"},
		{name: "loopback with tailnet and no Tailscale address", interfaces: lanAndLoopback, flags: []string{"-tailnet"}, wantHost: "127.0.0.1"},
		{name: "the Tailscale address for a wildcard when there is one", interfaces: tailnetLoopbackAndLan, flags: []string{"-listen", "0.0.0.0"}, wantHost: "100.89.80.60"},
		{name: "loopback for a wildcard when there is no Tailscale address", interfaces: lanAndLoopback, flags: []string{"-listen", "0.0.0.0"}, wantHost: "127.0.0.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			port := strconv.Itoa(freePort(t))
			r := start(t, tt.interfaces, append([]string{"-port", port}, tt.flags...)...)
			r.waitForLines(t, 1)
			body := `{"session":"s1","project":"/work/shop","source":"story-1","kind":"story","briefing":"b","asks":[{"question":"Q?","options":["a","b"],"recommendation":"a","why":"w"}]}`

			res, err := http.Post("http://127.0.0.1:"+port+"/api/asks", "application/json", strings.NewReader(body))

			if err != nil {
				t.Fatalf("expected docket to answer on 127.0.0.1:%s: %v", port, err)
			}
			defer res.Body.Close()
			var answer struct {
				URL string `json:"url"`
			}
			if err := json.NewDecoder(res.Body).Decode(&answer); err != nil {
				t.Fatalf("expected a JSON answer, got %v (status %d)", err, res.StatusCode)
			}
			want := "http://" + tt.wantHost + ":" + port + "/"
			if answer.URL != want {
				t.Fatalf("expected the answer's url %q, got %q", want, answer.URL)
			}
		})
	}
}

func lanAndLoopback() ([]listen.Interface, error) {
	return []listen.Interface{
		{Up: true, Addrs: []netip.Addr{netip.MustParseAddr("127.0.0.1")}},
		{Up: true, Addrs: []netip.Addr{netip.MustParseAddr("192.168.1.5")}},
	}, nil
}
