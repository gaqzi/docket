package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"docket/internal/listen"
	"docket/internal/testsetup"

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

type running struct {
	// log is the absolute path run was given as -log.
	log    string
	stderr *syncBuffer
	// returned is closed once run has returned.
	returned chan struct{}
	// err is what run returned, to be read only after returned is closed.
	err     error
	serving sync.WaitGroup
	cancel  context.CancelFunc
}

func noNames(netip.Addr) []string { return nil }

func start(t *testing.T, interfaces func() ([]listen.Interface, error), args ...string) *running {
	t.Helper()
	return startNamed(t, interfaces, noNames, args...)
}

func startNamed(t *testing.T, interfaces func() ([]listen.Interface, error), lookup func(netip.Addr) []string, args ...string) *running {
	t.Helper()
	return startNamedOn(t, filepath.Join(t.TempDir(), "log.jsonl"), interfaces, lookup, args...)
}

// startNamedOn is startNamed on the log given, such as that of a docket stopped.
func startNamedOn(t *testing.T, log string, interfaces func() ([]listen.Interface, error), lookup func(netip.Addr) []string, args ...string) *running {
	t.Helper()
	stderr := &syncBuffer{}
	args = append(args, "-log", log)
	r := launch(t, stderr, func(ctx context.Context) error {
		return run(ctx, args, interfaces, lookup, stderr)
	})
	r.log = log
	return r
}

// launch calls serveUntil in the background with a context that stop cancels.
// stderr is what waitForLines reads.
func launch(t *testing.T, stderr *syncBuffer, serveUntil func(context.Context) error) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	r := &running{stderr: stderr, returned: make(chan struct{}), cancel: cancel}
	r.serving.Go(func() {
		defer close(r.returned)
		r.err = serveUntil(ctx)
	})
	t.Cleanup(func() {
		cancel()
		select {
		case <-r.returned:
			r.serving.Wait()
			// A later test's docket may get the same port, and a POST on a
			// pooled connection to the earlier server fails with EOF.
			http.DefaultClient.CloseIdleConnections()
		case <-time.After(5 * time.Second):
			require.FailNow(t, "expected run to return after its context was cancelled")
		}
	})
	return r
}

// await waits until enough holds for the lines of stderr or run has returned,
// and gives the lines and the error run returned, nil while it still runs.
func (r *running) await(t *testing.T, enough func(lines []string) bool) ([]string, error) {
	t.Helper()
	var lines []string
	var err error
	require.Eventually(t, func() bool {
		// Before the lines are read, so that a returned run's lines are all there.
		returned := r.hasReturned()
		if returned {
			err = r.err
		}
		lines = r.stderr.lines()
		return returned || enough(lines)
	}, 5*time.Second, 10*time.Millisecond, "expected the start-up lines or run to return within 5s, got %q", r.stderr)
	return lines, err
}

func (r *running) waitForLines(t *testing.T, n int) []string {
	t.Helper()
	lines, err := r.await(t, func(lines []string) bool { return len(lines) >= n })
	require.NoError(t, err, "expected %d start-up lines, got %q", n, r.stderr)
	require.GreaterOrEqual(t, len(lines), n, "expected %d start-up lines, got %q", n, r.stderr)
	return lines
}

// portLine is a start-up line on an actual port, which is never 0.
var portLine = regexp.MustCompile(`^docket on http://[0-9.]+:([1-9]\d*)/$`)

// portOf is the port of the first start-up line among lines, or "".
func portOf(lines []string) string {
	for _, line := range lines {
		if m := portLine.FindStringSubmatch(line); m != nil {
			return m[1]
		}
	}
	return ""
}

// waitForPort waits for a start-up line, which a warning may come before, and
// returns its port.
func (r *running) waitForPort(t *testing.T) string {
	t.Helper()
	lines, err := r.await(t, func(lines []string) bool { return portOf(lines) != "" })
	require.NoError(t, err, "expected a start-up line on an actual port, got %q", r.stderr)
	port := portOf(lines)
	require.NotEmpty(t, port, "expected a start-up line on an actual port, got %q", r.stderr)
	return port
}

// result is what run returned; it fails the test with timedOut if run has not
// returned within 5s.
func (r *running) result(t *testing.T, timedOut string) error {
	t.Helper()
	select {
	case <-r.returned:
		r.serving.Wait()
		return r.err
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
	t.Parallel()
	r := start(t, loopbackOnly, "-tailnet", "-port", "0")

	lines := r.waitForLines(t, 2)
	port := r.waitForPort(t)
	err := r.stop(t)

	want := []string{
		"no Tailscale address found; listening on 127.0.0.1:0 only",
		"docket on http://127.0.0.1:" + port + "/",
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
	t.Parallel()
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-listen", "127.0.0.2", "-port", "0")

	lines := r.waitForLines(t, 2)

	requireServedOn(t, lines[0], "127.0.0.1")
	requireServedOn(t, lines[1], "127.0.0.2")
	require.Len(t, lines, 2, "expected exactly two start-up lines and no warning")
	require.NoError(t, r.stop(t), "expected nil on cancel")
}

func TestRun_with_one_listen_flag_prints_only_its_start_line_and_no_Tailscale_warning(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	r, port, lines, err := startTailnetOnFourDigitPort(t)

	requireTailscaleFirst(t, err, lines, port)
	require.NotContains(t, r.stderr.String(), "no Tailscale address found", "expected no warning when a Tailscale address exists")
}

func TestRun_tells_a_session_posting_to_any_address_the_first_listeners_url(t *testing.T) {
	t.Parallel()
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
	return r.await(t, func(lines []string) bool { return len(lines) >= 2 })
}

// startTailnetOnFourDigitPort starts docket with -tailnet on a machine with a
// Tailscale address, on a four-digit port, and settles it.
func startTailnetOnFourDigitPort(t *testing.T, flags ...string) (r *running, port string, lines []string, err error) {
	t.Helper()
	port, err = onFourDigitPort(t, func(port string) error {
		r = start(t, tailnetAndLoopback, append([]string{"-tailnet", "-port", port}, flags...)...)
		var runErr error
		lines, runErr = r.settle(t)
		return runErr
	})
	return r, port, lines, err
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
	t.Parallel()
	r := start(t, loopbackOnly, "-listen", "203.0.113.9", "-port", "5000")

	err := finish(t, r)

	prefix := "cannot listen on 203.0.113.9:5000: "
	require.Error(t, err, "expected %q followed by the system's reason", prefix)
	require.True(t, strings.HasPrefix(err.Error(), prefix), "expected %q followed by the system's reason, got %v", prefix, err)
	require.Greater(t, len(err.Error()), len(prefix), "expected %q followed by the system's reason, got %v", prefix, err)
}

// onFourDigitPort calls open with a port from 5000 to 9999, which a 3 fits in
// front of, and returns that port and open's error. The port is picked at random
// and not probed, so nothing can take it between a test finding it and docket
// opening it; only a port already taken moves on to another.
//
// Three tests of the start-up lines and listeners use such a random port instead
// of -port 0, only until bead dk-x7u is done:
// TestRun_with_tailnet_and_a_Tailscale_address_does_not_warn,
// TestRun_tailnet_together_with_listen_adds_the_Tailscale_address_in_front_of_the_host
// and TestRun_when_a_later_address_fails_the_ones_already_opened_are_closed.
func onFourDigitPort(t *testing.T, open func(port string) error) (string, error) {
	t.Helper()
	var err error
	for range 50 {
		port := strconv.Itoa(5000 + rand.IntN(5000))
		err = open(port)
		if !errors.Is(err, syscall.EADDRINUSE) {
			return port, err
		}
	}
	require.FailNow(t, "expected a free port from 5000 to 9999 within 50 picks", "last error: %v", err)
	return "", nil
}

// keepLeakedListenersOpen turns garbage collection off until the test ends, so
// that the finalizer of a listener docket left open cannot close it and free its
// port. Call it before docket starts: the listener is garbage once run returns.
func keepLeakedListenersOpen(t *testing.T) {
	t.Helper()
	percent := debug.SetGCPercent(-1)
	t.Cleanup(func() { debug.SetGCPercent(percent) })
}

// requireListenableAgain requires 127.0.0.1:port to be free within 1s: a port
// can stay taken for a short while after Close of its listener has returned.
func requireListenableAgain(t *testing.T, port string) {
	t.Helper()
	var last testsetup.LastSeen
	require.Eventually(t, func() bool {
		again, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
		if err == nil {
			err = again.Close()
		}
		last.Set("%v", err)
		return err == nil
	}, time.Second, 10*time.Millisecond, "expected 127.0.0.1:%s to be closed again, got %v", port, &last)
}

func TestRun_when_a_later_address_fails_the_ones_already_opened_are_closed(t *testing.T) {
	keepLeakedListenersOpen(t)
	port, err := onFourDigitPort(t, func(port string) error {
		return finish(t, start(t, loopbackOnly, "-listen", "127.0.0.1", "-listen", "203.0.113.9", "-port", port))
	})

	require.Error(t, err, "expected the second address to fail")
	require.True(t, strings.HasPrefix(err.Error(), "cannot listen on 203.0.113.9:"+port+": "), "expected the second address to fail, got %v", err)
	requireListenableAgain(t, port)
}

func TestRun_a_listen_flag_with_a_port_is_a_usage_error(t *testing.T) {
	t.Parallel()
	r := start(t, loopbackOnly, "-listen", "127.0.0.1:5000")

	err := finish(t, r)

	var usage usageError
	require.ErrorAs(t, err, &usage, "expected a usage error")
	require.ErrorContains(t, err, "-listen", "expected the usage error to name the flag")
	require.ErrorContains(t, err, "127.0.0.1:5000", "expected the usage error to name the value given")
}

func TestRun_refuses_a_request_with_a_foreign_host_header_on_a_listening_address(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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

// startOnFourDigitPort starts docket on a four-digit port of every address of a
// machine with a MagicDNS name, waits until it serves and returns the port.
func startOnFourDigitPort(t *testing.T, flags ...string) string {
	t.Helper()
	var r *running
	port, err := onFourDigitPort(t, func(port string) error {
		r = startNamed(t, tailnetLoopbackAndLan, magicDNS, append([]string{"-listen", "0.0.0.0", "-port", port}, flags...)...)
		_, err := r.await(t, func(lines []string) bool { return len(lines) >= 1 })
		return err
	})
	require.NoError(t, err, "expected docket to start on port %s, got %q", port, r.stderr)
	require.Equal(t, []string{"docket on http://0.0.0.0:" + port + "/"}, r.stderr.lines(), "expected only this output line")
	return port
}

// skipUnlessFiveDigits skips the test when the system gave a shorter port.
func skipUnlessFiveDigits(t *testing.T, port string) {
	t.Helper()
	if len(port) != 5 {
		t.Skipf("the system gave port %s, not one of five digits", port)
	}
}

func TestRun_tailnet_allows_only_the_machines_ts_net_name_as_host_on_the_https_port(t *testing.T) {
	t.Parallel()
	p := startOnFourDigitPort(t, "-tailnet", "-host", "mybox.example", "-host", "other.feist-wage.ts.net")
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
	t.Parallel()
	p := startOnFourDigitPort(t)

	got := statuses(t, "127.0.0.1:"+p, "coder.feist-wage.ts.net:"+p, "coder.feist-wage.ts.net:3"+p)

	want := map[string]int{"coder.feist-wage.ts.net:" + p: 200, "coder.feist-wage.ts.net:3" + p: 403}
	require.Equal(t, want, got, "expected this status of each Host")
}

func TestRun_a_post_from_the_https_port_is_accepted_only_from_the_ts_net_name_with_tailnet(t *testing.T) {
	t.Parallel()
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
			p := startOnFourDigitPort(t, "-tailnet="+strconv.FormatBool(tt.tailnet))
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
	t.Parallel()
	p := startForPort(t, "-tailnet")
	skipUnlessFiveDigits(t, p)

	got := statuses(t, "127.0.0.1:"+p, "coder.feist-wage.ts.net:"+p, "coder.feist-wage.ts.net:3"+p)

	want := map[string]int{"coder.feist-wage.ts.net:" + p: 200, "coder.feist-wage.ts.net:3" + p: 403}
	require.Equal(t, want, got, "expected this status of each Host")
}

// requireClosedWhileRunning is requireClosed, failing at once with run's error
// when run returns first.
func (r *running) requireClosedWhileRunning(t *testing.T, ch <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-ch:
	case <-r.returned:
		require.FailNow(t, message, "run returned: %v", r.err)
	case <-time.After(5 * time.Second):
		require.FailNow(t, message)
	}
}

func TestRun_a_cancel_during_the_name_lookup_is_acted_on_only_once_the_lookup_ends(t *testing.T) {
	t.Parallel()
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
	r.requireClosedWhileRunning(t, entered, "expected run to look up the names of the Tailscale address")

	r.cancel()
	require.Never(t, r.hasReturned, 200*time.Millisecond, 10*time.Millisecond,
		"expected run not to return while the name lookup is still running")
	release()
	err := r.result(t, "expected run to return once the name lookup has ended")

	require.NoError(t, err, "expected nil on cancel")
}

func TestRun_without_a_flag_listens_on_loopback_and_prints_one_line_without_a_warning(t *testing.T) {
	t.Parallel()
	r := start(t, tailnetLoopbackAndLan, "-port", "0")

	lines := r.waitForLines(t, 1)
	port := r.waitForPort(t)
	res, getErr := http.Get("http://127.0.0.1:" + port + "/api/board")
	require.NoError(t, getErr, "expected docket to answer on 127.0.0.1:%s", port)
	defer func() { _ = res.Body.Close() }()
	err := r.stop(t)

	want := []string{"docket on http://127.0.0.1:" + port + "/"}
	require.Equal(t, want, r.stderr.lines(), "expected only this output line")
	require.Equal(t, want, lines, "expected only this start-up line")
	require.NoError(t, err, "expected nil on cancel")
}

func TestRun_tailnet_together_with_listen_adds_the_Tailscale_address_in_front_of_the_host(t *testing.T) {
	t.Parallel()
	_, port, lines, err := startTailnetOnFourDigitPort(t, "-listen", "127.0.0.2")

	requireTailscaleThenHost(t, err, lines, "127.0.0.2", port)
}

func TestRun_tailnet_together_with_listen_and_no_Tailscale_address_warns_and_serves_on_the_host(t *testing.T) {
	t.Parallel()
	r := start(t, loopbackOnly, "-tailnet", "-listen", "127.0.0.2", "-port", "0")

	lines := r.waitForLines(t, 2)
	port := r.waitForPort(t)
	res, getErr := http.Get("http://127.0.0.2:" + port + "/api/board")
	require.NoError(t, getErr, "expected docket to answer on 127.0.0.2:%s", port)
	defer func() { _ = res.Body.Close() }()
	err := r.stop(t)

	want := []string{
		"no Tailscale address found; listening on 127.0.0.2:0 only",
		"docket on http://127.0.0.2:" + port + "/",
	}
	require.Equal(t, want, lines, "expected these start-up lines")
	require.NoError(t, err, "expected nil on cancel")
}

func TestRun_tells_a_session_the_url_of_the_address_its_page_is_reached_on(t *testing.T) {
	t.Parallel()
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
			r := start(t, tt.interfaces, append([]string{"-port", "0"}, tt.flags...)...)
			port := r.waitForPort(t)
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
	t.Parallel()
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

// startOnLog starts docket on a free loopback port with logFile as its log.
func startOnLog(t *testing.T, logFile string, flags ...string) *running {
	t.Helper()
	args := append([]string{"-port", "0", "-log", logFile, "-sessions", t.TempDir()}, flags...)
	stderr := &syncBuffer{}
	return launch(t, stderr, func(ctx context.Context) error {
		return run(ctx, args, loopbackOnly, noNames, stderr)
	})
}

// logHolding writes content as a log file and returns its path.
func logHolding(t *testing.T, content string) string {
	t.Helper()
	logFile := filepath.Join(t.TempDir(), "log.jsonl")
	require.NoError(t, os.WriteFile(logFile, []byte(content), 0o600), "expected to write the log")
	return logFile
}

// cutOffLine is the first 40 bytes of a line whose write was cut off.
const cutOffLine = `{"seq":2,"at":"2026-12-17T10:00:00Z","se`

func TestRun_on_a_log_with_a_cut_off_last_line_drops_it_says_so_and_serves(t *testing.T) {
	tests := []struct {
		name  string
		flags []string
		// at dates the whole line. A line written on a later day starts a new
		// file, so a case that writes one dates it on a day that is never over.
		at        string
		wantAdded string
	}{
		{name: "with no name that notifies", flags: nil, at: "2026-12-17T10:00:00Z", wantAdded: `^$`},
		{name: "with a name that notifies, which logs a signing key while starting", flags: []string{"-host", "docket.example"}, at: "2999-12-17T10:00:00Z", wantAdded: `^\{"seq":2,[^\n]*"data":\{"private":"[^"]+"\}\}\n$`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			whole := `{"seq":1,"at":"` + tt.at + `","session":"s1","action":"session.state","data":{"status":"idle"}}` + "\n"
			logFile := logHolding(t, whole+cutOffLine)
			r := startOnLog(t, logFile, tt.flags...)

			port := r.waitForPort(t)
			lines := r.stderr.lines()
			err := r.stop(t)

			want := []string{
				"log line 2 was cut off: dropped its 40 bytes",
				"docket on http://127.0.0.1:" + port + "/",
			}
			require.Equal(t, want, lines, "expected these start-up lines")
			kept, readErr := os.ReadFile(logFile)
			require.NoError(t, readErr, "expected to read the log")
			require.True(t, strings.HasPrefix(string(kept), whole), "expected the whole line kept, got %q", kept)
			require.Regexp(t, tt.wantAdded, strings.TrimPrefix(string(kept), whole), "expected this after the whole line")
			require.NoError(t, err, "expected nil on cancel")
		})
	}
}

func TestRun_on_a_line_the_board_refuses_leaves_a_cut_off_last_line_in_place(t *testing.T) {
	refused := `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"s1","action":"batch.claimed","data":{"batch":"b1","format":"later"}}` + "\n"
	logFile := logHolding(t, refused+cutOffLine)
	r := startOnLog(t, logFile)

	err := finish(t, r)

	require.Error(t, err, "expected run to refuse the unknown format")
	require.Regexp(t, `^cannot read log line 1: .*unknown format "later"`, err.Error(), "expected the error to name line 1 and its format")
	kept, readErr := os.ReadFile(logFile)
	require.NoError(t, readErr, "expected to read the log")
	require.Equal(t, refused+cutOffLine, string(kept), "expected the log as it was")
}

// startLanded runs docket with the stand-in rex, starts a session, links it as
// claude-1 and lands it. It returns docket and the stand-in's directory.
func startLanded(t *testing.T) (*running, string) {
	t.Helper()
	rexDir, workspace := t.TempDir(), t.TempDir()
	script, err := filepath.Abs("../../internal/server/testdata/rex")
	if err != nil {
		t.Fatal(err)
	}
	rex := filepath.Join(rexDir, "rex")
	if err := os.Symlink(script, rex); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(workspace, "shop"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := start(t, loopbackOnly, "-listen", "127.0.0.1", "-port", "0", "-sessions", t.TempDir(), "-rex", rex, "-workspace", workspace)
	m := startLine.FindStringSubmatch(r.waitForLines(t, 1)[0])
	if m == nil {
		t.Fatalf("expected a start-up line, got %q", r.stderr.String())
	}
	base := "http://127.0.0.1:" + m[2]
	var started struct {
		Token string `json:"token"`
	}
	body := postAsPage(t, base+"/api/sessions/start", `{"project":"shop","mode":"auto","prompt":"fix it"}`)
	if err := json.Unmarshal([]byte(body), &started); err != nil {
		t.Fatalf("expected a started session, got %q", body)
	}
	postAsPage(t, base+"/api/sessions/claude-1/started", `{"tab":"`+started.Token+`"}`)
	postAsPage(t, base+"/api/sessions/claude-1/land", `{}`)
	return r, rexDir
}

func TestRun_names_the_hand_off_file_of_a_land_beside_the_log(t *testing.T) {
	t.Parallel()
	r, rexDir := startLanded(t)

	calls, err := os.ReadFile(filepath.Join(rexDir, "calls"))

	require.NoError(t, err, "expected to read the calls of the stand-in rex")
	want := "write your hand-off to " + filepath.Join(filepath.Dir(r.log), "handovers", "claude-1.md") + " with the Write tool"
	require.Contains(t, string(calls), want, "expected rex to be sent a message naming the hand-off file")
}

func TestRun_reads_the_hand_off_of_a_landed_session_while_it_serves(t *testing.T) {
	t.Parallel()
	r, _ := startLanded(t)
	handOffs := filepath.Join(filepath.Dir(r.log), "handovers")
	require.NoError(t, os.MkdirAll(handOffs, 0o700), "expected to make the hand-off directory")

	err := os.WriteFile(filepath.Join(handOffs, "claude-1.md"), []byte("NOTHING TO HAND OVER\nEND OF HANDOVER\n"), 0o600)

	require.NoError(t, err, "expected to write the hand-off")
	var last testsetup.LastSeen
	var failed error
	require.Eventually(t, func() bool {
		logged, err := os.ReadFile(r.log)
		last.Set("%s", logged)
		// Off the test's goroutine: a failure ends the wait, and is asserted on
		// below.
		failed = err
		return err != nil || strings.Contains(string(logged), `"handoff.complete"`)
	}, 10*time.Second, 50*time.Millisecond, "expected a handoff.complete line within 10s, got %v", &last)
	require.NoError(t, failed, "expected to read the log")
}

// postAsPage posts body as the page does, requires 200 and returns the reply.
func postAsPage(t *testing.T, url, body string) string {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "POST", url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Docket-Page", "p1")
	req.Header.Set("Docket-Change", "p1:1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	got, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected %s to answer 200, got %d %s", url, res.StatusCode, got)
	}
	return string(got)
}
