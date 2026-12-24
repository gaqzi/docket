package main

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"docket/internal/listen"

	"github.com/stretchr/testify/require"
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
	require.NoError(t, err, "expected to listen on a free port")
	addr, ok := l.Addr().(*net.TCPAddr)
	require.True(t, ok, "expected a TCP address, got %v", l.Addr())
	require.NoError(t, l.Close(), "expected the free port to be released")
	return addr.Port
}

type running struct {
	stderr *syncBuffer
	// done holds what run returned, to be received once.
	done chan error
	// returned is closed once run has returned.
	returned chan struct{}
	serving  sync.WaitGroup
	cancel   context.CancelFunc
}

func noNames(netip.Addr) []string { return nil }

func start(t *testing.T, interfaces func() ([]listen.Interface, error), args ...string) *running {
	t.Helper()
	return startNamed(t, interfaces, noNames, args...)
}

func startNamed(t *testing.T, interfaces func() ([]listen.Interface, error), lookup func(netip.Addr) []string, args ...string) *running {
	t.Helper()
	stderr := &syncBuffer{}
	args = append(args, "-log", filepath.Join(t.TempDir(), "log.jsonl"))
	return launch(t, stderr, func(ctx context.Context) error {
		return run(ctx, args, interfaces, lookup, stderr)
	})
}

// launch calls serveUntil in the background with a context that stop cancels.
// stderr is what waitForLines reads.
func launch(t *testing.T, stderr *syncBuffer, serveUntil func(context.Context) error) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	r := &running{stderr: stderr, done: make(chan error, 1), returned: make(chan struct{}), cancel: cancel}
	r.serving.Go(func() {
		defer close(r.returned)
		r.done <- serveUntil(ctx)
	})
	t.Cleanup(func() {
		cancel()
		select {
		case <-r.returned:
			r.serving.Wait()
		case <-time.After(5 * time.Second):
			require.FailNow(t, "expected run to return after its context was cancelled")
		}
	})
	return r
}

func (r *running) waitForLines(t *testing.T, n int) []string {
	t.Helper()
	var lines []string
	require.Eventually(t, func() bool {
		lines = r.stderr.lines()
		return len(lines) >= n
	}, 5*time.Second, 10*time.Millisecond, "expected %d start-up lines within 5s, got %q", n, r.stderr)
	return lines
}

// result is what run returned; it fails the test with timedOut if run has not
// returned within 5s.
func (r *running) result(t *testing.T, timedOut string) error {
	t.Helper()
	select {
	case err := <-r.done:
		r.serving.Wait()
		return err
	case <-time.After(5 * time.Second):
		require.FailNow(t, timedOut)
		return nil
	}
}

func (r *running) stop(t *testing.T) error {
	t.Helper()
	r.cancel()
	return r.result(t, "expected run to return after its context was cancelled")
}

func finish(t *testing.T, r *running) error {
	t.Helper()
	return r.result(t, "expected run to return an error")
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
	require.Equal(t, want, lines, "expected these start-up lines")
	require.NoError(t, err, "expected run to return nil after the context is cancelled")
}

// requireServedOn requires line to be the start-up line of host on an actual
// port, and docket to answer there.
func requireServedOn(t *testing.T, line, host string) {
	t.Helper()
	want := "docket on http://" + host + ":<port>/"
	m := startLine.FindStringSubmatch(line)
	require.NotNil(t, m, "expected the line %q on an actual port, got %q", want, line)
	require.Equal(t, host, m[1], "expected the line %q on an actual port, got %q", want, line)
	require.NotEqual(t, "0", m[2], "expected the actual port, not 0, in %q", line)
	res, err := http.Get("http://" + net.JoinHostPort(host, m[2]) + "/api/board")
	require.NoError(t, err, "expected docket to answer on %s:%s", host, m[2])
	defer func() { _ = res.Body.Close() }()
}

func TestRun_prints_one_line_per_address_with_the_actual_port_and_serves_on_each(t *testing.T) {
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-listen", "127.0.0.2", "-port", "0")

	lines := r.waitForLines(t, 2)

	requireServedOn(t, lines[0], "127.0.0.1")
	requireServedOn(t, lines[1], "127.0.0.2")
	require.Len(t, lines, 2, "expected exactly two start-up lines and no warning")
	require.NoError(t, r.stop(t), "expected nil on cancel")
}

func TestRun_with_one_listen_flag_prints_only_its_start_line_and_no_Tailscale_warning(t *testing.T) {
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-port", "0")

	lines := r.waitForLines(t, 1)
	err := r.stop(t)

	require.Len(t, lines, 1, "expected exactly one line %q on an actual port", "docket on http://127.0.0.1:<port>/")
	require.Regexp(t, startLine, lines[0], "expected the line %q on an actual port", "docket on http://127.0.0.1:<port>/")
	require.True(t, strings.HasPrefix(lines[0], "docket on http://127.0.0.1:"), "expected the line %q on an actual port, got %q", "docket on http://127.0.0.1:<port>/", lines[0])
	require.NotContains(t, r.stderr.String(), "no Tailscale address found", "expected no warning when -listen names the address")
	require.NoError(t, err, "expected nil on cancel")
}

func TestRun_with_tailnet_and_a_Tailscale_address_does_not_warn(t *testing.T) {
	port := strconv.Itoa(freePort(t))
	r := start(t, tailnetAndLoopback, "-tailnet", "-port", port)

	lines, err := r.settle(t)

	requireTailscaleFirst(t, err, lines, port)
	require.NotContains(t, r.stderr.String(), "no Tailscale address found", "expected no warning when a Tailscale address exists")
}

func TestRun_tells_a_session_posting_to_any_address_the_first_listeners_url(t *testing.T) {
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-listen", "127.0.0.2", "-port", "0")
	lines := r.waitForLines(t, 2)
	first := startLine.FindStringSubmatch(lines[0])
	second := startLine.FindStringSubmatch(lines[1])
	require.NotNil(t, first, "expected two start-up lines on actual ports, got %q", lines)
	require.NotNil(t, second, "expected two start-up lines on actual ports, got %q", lines)
	body := `{"session":"s1","project":"/work/shop","source":"story-1","kind":"story","briefing":"b","asks":[{"question":"Q?","options":["a","b"],"recommendation":"a","why":"w"}]}`

	res, err := http.Post("http://"+net.JoinHostPort("127.0.0.2", second[2])+"/api/asks", "application/json", strings.NewReader(body))

	require.NoError(t, err, "expected docket to answer on 127.0.0.2:%s", second[2])
	defer func() { _ = res.Body.Close() }()
	var answer struct {
		URL string `json:"url"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&answer), "expected a JSON answer (status %d)", res.StatusCode)
	require.Equal(t, "http://127.0.0.1:"+first[2]+"/", answer.URL, "expected the answer's url to be the first listener's")
}

// settle waits until run has returned or printed both start-up lines.
func (r *running) settle(t *testing.T) ([]string, error) {
	t.Helper()
	var lines []string
	var err error
	require.Eventually(t, func() bool {
		select {
		case err = <-r.done:
			lines = r.stderr.lines()
			return true
		default:
		}
		lines = r.stderr.lines()
		return len(lines) >= 2
	}, 5*time.Second, 10*time.Millisecond, "expected run to return or to print two start-up lines within 5s, got %q", r.stderr)
	return lines, err
}

// requireTailscaleThenHost accepts a host that cannot listen on the Tailscale
// address; otherwise it requires the two start-up lines.
func requireTailscaleThenHost(t *testing.T, err error, lines []string, host, port string) {
	t.Helper()
	prefix := "cannot listen on 100.89.80.60:" + port + ": "
	if err != nil {
		require.True(t, strings.HasPrefix(err.Error(), prefix), "expected %q or two start-up lines, got err %v", prefix, err)
		return
	}
	want := []string{"docket on http://100.89.80.60:" + port + "/", "docket on http://" + host + ":" + port + "/"}
	require.Equal(t, want, lines, "expected these start-up lines")
}

// requireTailscaleFirst is requireTailscaleThenHost with the loopback host, and
// requires the loopback page when docket is listening.
func requireTailscaleFirst(t *testing.T, err error, lines []string, port string) {
	t.Helper()
	requireTailscaleThenHost(t, err, lines, "127.0.0.1", port)
	if err != nil {
		return
	}
	res, getErr := http.Get("http://127.0.0.1:" + port + "/api/board")
	require.NoError(t, getErr, "expected docket to answer on 127.0.0.1:%s", port)
	defer func() { _ = res.Body.Close() }()
	require.Equal(t, http.StatusOK, res.StatusCode, "expected status 200 from /api/board")
}

func TestRun_an_address_that_cannot_be_listened_on_returns_the_system_reason(t *testing.T) {
	r := start(t, loopbackOnly, "-listen", "203.0.113.9", "-port", "5000")

	err := finish(t, r)

	prefix := "cannot listen on 203.0.113.9:5000: "
	require.Error(t, err, "expected %q followed by the system's reason", prefix)
	require.True(t, strings.HasPrefix(err.Error(), prefix), "expected %q followed by the system's reason, got %v", prefix, err)
	require.Greater(t, len(err.Error()), len(prefix), "expected %q followed by the system's reason, got %v", prefix, err)
}

func TestRun_when_a_later_address_fails_the_ones_already_opened_are_closed(t *testing.T) {
	port := freePort(t)
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-listen", "203.0.113.9", "-port", strconv.Itoa(port))

	err := finish(t, r)

	require.Error(t, err, "expected the second address to fail")
	require.True(t, strings.HasPrefix(err.Error(), "cannot listen on 203.0.113.9:"+strconv.Itoa(port)+": "), "expected the second address to fail, got %v", err)
	again, listenErr := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	require.NoError(t, listenErr, "expected 127.0.0.1:%d to be closed again", port)
	require.NoError(t, again.Close(), "expected 127.0.0.1:%d to be released", port)
}

func TestRun_a_listen_flag_with_a_port_is_a_usage_error(t *testing.T) {
	r := start(t, loopbackOnly, "-listen", "127.0.0.1:5000")

	err := finish(t, r)

	var usage usageError
	require.ErrorAs(t, err, &usage, "expected a usage error")
	require.ErrorContains(t, err, "-listen", "expected the usage error to name the flag")
	require.ErrorContains(t, err, "127.0.0.1:5000", "expected the usage error to name the value given")
}

func TestRun_refuses_a_request_with_a_foreign_host_header_on_a_listening_address(t *testing.T) {
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-port", "0")
	lines := r.waitForLines(t, 1)
	m := startLine.FindStringSubmatch(lines[0])
	require.NotNil(t, m, "expected a start-up line on an actual port, got %q", lines)
	address := net.JoinHostPort("127.0.0.1", m[2])
	foreign, err := http.NewRequest("GET", "http://"+address+"/api/board", nil)
	require.NoError(t, err, "expected a request with a foreign Host")
	foreign.Host = "attacker.example"
	own, err := http.NewRequest("GET", "http://"+address+"/api/board", nil)
	require.NoError(t, err, "expected a request with the address as Host")

	refused, err := http.DefaultClient.Do(foreign)
	require.NoError(t, err, "expected docket to answer on %s", address)
	defer func() { _ = refused.Body.Close() }()
	served, err := http.DefaultClient.Do(own)
	require.NoError(t, err, "expected docket to answer on %s", address)
	defer func() { _ = served.Body.Close() }()

	require.Equal(t, []int{http.StatusForbidden, http.StatusOK}, []int{refused.StatusCode, served.StatusCode},
		"expected 403 for Host attacker.example and 200 for Host %s", address)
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

// status is the status host gets from GET /api/board on address.
func status(t *testing.T, address, host string) int {
	t.Helper()
	req, err := http.NewRequest("GET", "http://"+address+"/api/board", nil)
	require.NoError(t, err, "expected a request for %s", address)
	req.Host = host
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err, "expected docket to answer on %s", address)
	defer func() { _ = res.Body.Close() }()
	return res.StatusCode
}

// statuses is the status each Host gets from GET /api/board on address.
func statuses(t *testing.T, address string, hosts ...string) map[string]int {
	t.Helper()
	got := map[string]int{}
	for _, host := range hosts {
		got[host] = status(t, address, host)
	}
	return got
}

func TestRun_a_wildcard_listen_allows_the_machines_own_addresses_as_host(t *testing.T) {
	r := startNamed(t, tailnetLoopbackAndLan, noNames, "-listen", "0.0.0.0", "-port", "0")
	lines := r.waitForLines(t, 1)
	m := wildcardStartLine.FindStringSubmatch(lines[0])
	require.NotNil(t, m, "expected a start-up line for 0.0.0.0 on an actual port, got %q", lines)
	p := m[1]

	got := statuses(t, "127.0.0.1:"+p, "127.0.0.1:"+p, "192.168.1.5:"+p, "100.89.80.60:"+p, "attacker.example:"+p)

	want := map[string]int{"127.0.0.1:" + p: 200, "192.168.1.5:" + p: 200, "100.89.80.60:" + p: 200, "attacker.example:" + p: 403}
	require.Equal(t, want, got, "expected this status of each Host")
}

func TestRun_allows_the_magicdns_name_its_first_label_and_a_host_flag_name_as_host(t *testing.T) {
	r := startNamed(t, tailnetLoopbackAndLan, magicDNS, "-listen", "0.0.0.0", "-port", "0", "-host", "mybox.example")
	lines := r.waitForLines(t, 1)
	m := wildcardStartLine.FindStringSubmatch(lines[0])
	require.NotNil(t, m, "expected a start-up line for 0.0.0.0 on an actual port, got %q", lines)
	p := m[1]

	got := statuses(t, "127.0.0.1:"+p, "coder.feist-wage.ts.net:"+p, "coder:"+p, "mybox.example:"+p, "attacker.example:"+p, "coder.feist-wage.ts.net.:"+p)

	want := map[string]int{
		"coder.feist-wage.ts.net:" + p:  200,
		"coder:" + p:                    200,
		"mybox.example:" + p:            200,
		"attacker.example:" + p:         403,
		"coder.feist-wage.ts.net.:" + p: 403,
	}
	require.Equal(t, want, got, "expected this status of each Host")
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
		require.NoError(t, l.Close(), "expected port %d to be released", port)
		return strconv.Itoa(port)
	}
	require.FailNow(t, "expected a free port from 5000 to 9999")
	return ""
}

// fiveDigitPort is a free port of five digits; it skips the test when the
// system gives a shorter one.
func fiveDigitPort(t *testing.T) string {
	t.Helper()
	port := strconv.Itoa(freePort(t))
	if len(port) != 5 {
		t.Skipf("the system gave port %s, not one of five digits", port)
	}
	return port
}

// startOnWildcard starts docket on port of every address of a machine with a
// MagicDNS name, and waits until it serves.
func startOnWildcard(t *testing.T, port string, flags ...string) {
	t.Helper()
	r := startNamed(t, tailnetLoopbackAndLan, magicDNS, append([]string{"-listen", "0.0.0.0", "-port", port}, flags...)...)
	r.waitForLines(t, 1)
	require.Equal(t, []string{"docket on http://0.0.0.0:" + port + "/"}, r.stderr.lines(), "expected only this output line")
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

	require.Equal(t, want, got, "expected this status of each Host")
}

func TestRun_without_tailnet_refuses_the_ts_net_name_on_the_https_port(t *testing.T) {
	p := fourDigitPort(t)
	startOnWildcard(t, p)

	got := statuses(t, "127.0.0.1:"+p, "coder.feist-wage.ts.net:"+p, "coder.feist-wage.ts.net:3"+p)

	want := map[string]int{"coder.feist-wage.ts.net:" + p: 200, "coder.feist-wage.ts.net:3" + p: 403}
	require.Equal(t, want, got, "expected this status of each Host")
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
			require.NoError(t, err, "expected a request for 127.0.0.1:%s", p)
			req.Host = tt.host + p
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", tt.origin+p)

			res, err := http.DefaultClient.Do(req)

			require.NoError(t, err, "expected docket to answer on 127.0.0.1:%s", p)
			defer func() { _ = res.Body.Close() }()
			require.Equal(t, tt.want, res.StatusCode, "expected this status for Host %s and Origin %s", req.Host, tt.origin+p)
		})
	}
}

func TestRun_tailnet_on_a_five_digit_port_starts_and_allows_no_https_port(t *testing.T) {
	p := fiveDigitPort(t)
	startOnWildcard(t, p, "-tailnet")

	got := statuses(t, "127.0.0.1:"+p, "coder.feist-wage.ts.net:"+p, "coder.feist-wage.ts.net:3"+p)

	want := map[string]int{"coder.feist-wage.ts.net:" + p: 200, "coder.feist-wage.ts.net:3" + p: 403}
	require.Equal(t, want, got, "expected this status of each Host")
}

func TestRun_a_cancel_during_the_name_lookup_is_acted_on_only_once_the_lookup_ends(t *testing.T) {
	entered := make(chan struct{})
	held := make(chan struct{})
	enter := sync.OnceFunc(func() { close(entered) })
	release := sync.OnceFunc(func() { close(held) })
	lookup := func(netip.Addr) []string {
		enter()
		<-held
		return nil
	}
	r := startNamed(t, tailnetLoopbackAndLan, lookup, "-listen", "0.0.0.0", "-port", "0")
	t.Cleanup(release)
	requireClosed(t, entered, "expected run to look up the names of the Tailscale address")

	r.cancel()
	require.Never(t, r.hasReturned, 200*time.Millisecond, 10*time.Millisecond,
		"expected run not to return while the name lookup is still running")
	release()
	err := r.result(t, "expected run to return once the name lookup has ended")

	require.NoError(t, err, "expected nil on cancel")
}

func TestRun_without_a_flag_listens_on_loopback_and_prints_one_line_without_a_warning(t *testing.T) {
	port := freePort(t)
	r := start(t, tailnetLoopbackAndLan, "-port", strconv.Itoa(port))

	lines := r.waitForLines(t, 1)
	res, getErr := http.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/api/board")
	require.NoError(t, getErr, "expected docket to answer on 127.0.0.1:%d", port)
	defer func() { _ = res.Body.Close() }()
	err := r.stop(t)

	want := []string{"docket on http://127.0.0.1:" + strconv.Itoa(port) + "/"}
	require.Equal(t, want, r.stderr.lines(), "expected only this output line")
	require.Equal(t, want, lines, "expected only this start-up line")
	require.NoError(t, err, "expected nil on cancel")
}

func TestRun_tailnet_together_with_listen_adds_the_Tailscale_address_in_front_of_the_host(t *testing.T) {
	port := strconv.Itoa(freePort(t))
	r := start(t, tailnetAndLoopback, "-tailnet", "-listen", "127.0.0.2", "-port", port)

	lines, err := r.settle(t)

	requireTailscaleThenHost(t, err, lines, "127.0.0.2", port)
}

func TestRun_tailnet_together_with_listen_and_no_Tailscale_address_warns_and_serves_on_the_host(t *testing.T) {
	port := strconv.Itoa(freePort(t))
	r := start(t, loopbackOnly, "-tailnet", "-listen", "127.0.0.2", "-port", port)

	lines := r.waitForLines(t, 2)
	res, getErr := http.Get("http://127.0.0.2:" + port + "/api/board")
	require.NoError(t, getErr, "expected docket to answer on 127.0.0.2:%s", port)
	defer func() { _ = res.Body.Close() }()
	err := r.stop(t)

	want := []string{
		"no Tailscale address found; listening on 127.0.0.2:" + port + " only",
		"docket on http://127.0.0.2:" + port + "/",
	}
	require.Equal(t, want, lines, "expected these start-up lines")
	require.NoError(t, err, "expected nil on cancel")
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

			require.NoError(t, err, "expected docket to answer on 127.0.0.1:%s", port)
			defer func() { _ = res.Body.Close() }()
			var answer struct {
				URL string `json:"url"`
			}
			require.NoError(t, json.NewDecoder(res.Body).Decode(&answer), "expected a JSON answer (status %d)", res.StatusCode)
			require.Equal(t, "http://"+tt.wantHost+":"+port+"/", answer.URL, "expected this url in the answer")
		})
	}
}

func lanAndLoopback() ([]listen.Interface, error) {
	return []listen.Interface{
		{Up: true, Addrs: []netip.Addr{netip.MustParseAddr("127.0.0.1")}},
		{Up: true, Addrs: []netip.Addr{netip.MustParseAddr("192.168.1.5")}},
	}, nil
}

// failingStderr records what is written to it and fails every write.
type failingStderr struct{ written syncBuffer }

var errStderr = errors.New("stderr is closed")

func (w *failingStderr) Write(p []byte) (int, error) {
	n, err := w.written.Write(p)
	return n, errors.Join(err, errStderr)
}

func TestRun_serves_although_every_write_of_a_start_up_line_fails(t *testing.T) {
	stderr := &failingStderr{}
	args := []string{"-tailnet", "-port", "0", "-log", filepath.Join(t.TempDir(), "log.jsonl")}
	r := launch(t, &stderr.written, func(ctx context.Context) error {
		return run(ctx, args, loopbackOnly, noNames, stderr)
	})
	lines, runErr := r.settle(t)
	require.NoError(t, runErr, "expected run to serve on although stderr fails")
	require.Len(t, lines, 2, "expected both start-up lines to be written")
	m := startLine.FindStringSubmatch(lines[1])
	require.NotNil(t, m, "expected a start-up line on an actual port, got %q", lines)
	port := m[2]
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+"/api/board", nil)
	require.NoError(t, err, "expected a request for 127.0.0.1:%s", port)

	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err, "expected docket to serve although stderr fails")
	defer func() { _ = res.Body.Close() }()
	stopErr := r.stop(t)

	want := []string{
		"no Tailscale address found; listening on 127.0.0.1:0 only",
		"docket on http://127.0.0.1:" + port + "/",
	}
	require.Equal(t, want, lines, "expected both start-up lines to be written")
	require.Equal(t, http.StatusOK, res.StatusCode, "expected status 200 from /api/board")
	require.NoError(t, stopErr, "expected nil on cancel")
}
