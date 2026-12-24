// Black-box budget: the happy path is a counted request with its sum and
// buckets, the unhappy path is a raw path with an id that must never become a
// label. The unmatched path, the report POST, the profiles, the host guard and
// the log are one rule each.

package server_test

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type scrape struct {
	status      int
	contentType string
	body        string
}

func (s scrape) lines() []string { return strings.Split(s.body, "\n") }

func (e *env) scrape() scrape {
	e.t.Helper()
	res, err := e.srv.Client().Get(e.srv.URL + "/metrics")
	require.NoError(e.t, err, "expected GET /metrics to be answered")
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	require.NoError(e.t, err, "expected the metrics to be read")
	return scrape{status: res.StatusCode, contentType: res.Header.Get("Content-Type"), body: string(b)}
}

func requireLine(t *testing.T, s scrape, want string) {
	t.Helper()
	require.Contains(t, s.lines(), want, "expected a line %q in\n%s", want, s.body)
}

// requireBuckets checks that the scrape holds a bucket of GET /api/board for
// every bound.
func requireBuckets(t *testing.T, s scrape) {
	t.Helper()
	for _, le := range []string{"0.005", "0.01", "0.025", "0.05", "0.1", "0.25", "0.5", "1", "2.5", "5", "10"} {
		require.Contains(t, s.body, `docket_http_request_seconds_bucket{route="GET /api/board",code="200",le="`+le+`"} `,
			"expected a bucket le=%q for GET /api/board", le)
	}
}

func TestServer_a_requests_duration_is_counted_under_its_route_pattern_and_code(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.board()
	e.board()

	got := e.scrape()

	require.Equal(t, 200, got.status, "expected GET /metrics to answer 200")
	require.Equal(t, "text/plain; version=0.0.4; charset=utf-8", got.contentType, "expected the Prometheus text content type")
	require.Regexp(t, `(?m)^# HELP docket_http_request_seconds `, got.body, "expected a HELP line for docket_http_request_seconds")
	requireLine(t, got, "# TYPE docket_http_request_seconds histogram")
	requireLine(t, got, `docket_http_request_seconds_count{route="GET /api/board",code="200"} 2`)
	requireLine(t, got, `docket_http_request_seconds_bucket{route="GET /api/board",code="200",le="+Inf"} 2`)
	require.Regexp(t, `(?m)^docket_http_request_seconds_sum\{route="GET /api/board",code="200"\} [0-9.e+-]+$`, got.body, "expected a sum line for GET /api/board")
	requireBuckets(t, got)
}

func TestServer_a_path_with_an_id_is_labelled_by_its_pattern_never_the_raw_path(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.do("POST", "/api/cards/c-17/answer", "", `{"answer":"x"}`)

	got := e.scrape()

	requireLine(t, got, `docket_http_request_seconds_count{route="POST /api/cards/{id}/answer",code="400"} 1`)
	require.NotContains(t, got.body, "c-17", "expected no line to hold the raw id c-17")
}

func TestServer_a_path_no_route_matches_is_labelled_unmatched(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.exec(request{method: "GET", path: "/no/such/path"})

	got := e.scrape()

	requireLine(t, got, `docket_http_request_seconds_count{route="unmatched",code="404"} 1`)
	require.NotContains(t, got.body, "/no/such/path", "expected no line to hold the raw path")
}

func TestServer_a_session_reports_post_is_counted_under_its_route(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	require.Equal(t, 200, e.fileReport(text("It hangs"), page(pageJSON)).status, "expected the report to be filed")

	got := e.scrape()

	requireLine(t, got, `docket_http_request_seconds_count{route="POST /api/reports",code="200"} 1`)
}

func TestServer_a_request_that_never_writes_a_status_is_counted_as_200(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	require.Equal(t, 200, e.exec(request{method: "GET", path: "/debug/pprof/"}).status, "expected GET /debug/pprof/ to answer 200")

	got := e.scrape()

	requireLine(t, got, `docket_http_request_seconds_count{route="GET /debug/pprof/",code="200"} 1`)
}

func TestServer_serves_an_index_of_the_profiles(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	got := e.exec(request{method: "GET", path: "/debug/pprof/"})

	require.Equal(t, 200, got.status, "expected GET /debug/pprof/ to answer 200")
	require.Contains(t, got.body, "goroutine", "expected the index to list goroutine")
}

func TestServer_serves_gzipped_profiles_of_the_running_server(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		path string
	}{
		{name: "the heap profile", path: "/debug/pprof/heap"},
		{name: "a one second CPU profile", path: "/debug/pprof/profile?seconds=1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)

			got := e.exec(request{method: "GET", path: tt.path})

			require.Equal(t, 200, got.status, "expected GET "+tt.path+" to answer 200")
			require.True(t, strings.HasPrefix(got.body, "\x1f\x8b"), "expected GET %s to start with the gzip magic, got %d bytes", tt.path, len(got.body))
			require.Greater(t, len(got.body), 2, "expected GET %s to hold a profile", tt.path)
		})
	}
}

func TestServer_refuses_a_profile_from_a_browser_on_another_site(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		path    string
		headers map[string]string
	}{
		{name: "a cross-site fetch", path: "/debug/pprof/", headers: map[string]string{"Sec-Fetch-Site": "cross-site"}},
		{name: "a same-site fetch", path: "/debug/pprof/", headers: map[string]string{"Sec-Fetch-Site": "same-site"}},
		{name: "a cross-site trace", path: "/debug/pprof/trace?seconds=1", headers: map[string]string{"Sec-Fetch-Site": "cross-site"}},
		{name: "a foreign Origin", path: "/debug/pprof/heap", headers: map[string]string{"Origin": "http://attacker.example"}},
		{name: "a foreign Referer", path: "/debug/pprof/heap", headers: map[string]string{"Referer": "http://attacker.example/page"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)

			got := e.exec(request{method: "GET", path: tt.path, headers: tt.headers})

			require.Equal(t, 403, got.status, "expected GET "+tt.path+" with "+tt.name+" to be refused")
		})
	}
}

func TestServer_serves_a_profile_to_a_request_that_is_not_from_another_site(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	tests := []struct {
		name    string
		headers map[string]string
	}{
		{name: "no browser headers, as curl and go tool pprof send", headers: nil},
		{name: "same-origin", headers: map[string]string{"Sec-Fetch-Site": "same-origin"}},
		{name: "none, a typed address", headers: map[string]string{"Sec-Fetch-Site": "none"}},
		{name: "an Origin of an allowed host", headers: map[string]string{"Origin": e.srv.URL}},
		{name: "a Referer of an allowed host", headers: map[string]string{"Referer": e.srv.URL + "/"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := e.exec(request{method: "GET", path: "/debug/pprof/heap", headers: tt.headers})

			require.Equal(t, 200, got.status, "expected GET /debug/pprof/heap to be served")
		})
	}
}

func TestServer_leaves_a_get_outside_the_profiles_to_another_site(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	got := e.exec(request{method: "GET", path: "/api/board", headers: map[string]string{"Sec-Fetch-Site": "cross-site"}})

	require.Equal(t, 200, got.status, "expected GET /api/board with Sec-Fetch-Site cross-site to be served")
}

func TestServer_refuses_a_profile_that_runs_longer_than_a_minute(t *testing.T) {
	t.Parallel()
	for _, path := range []string{
		"/debug/pprof/profile?seconds=61",
		"/debug/pprof/trace?seconds=86400",
		"/debug/pprof/trace?seconds=86400.0",
		"/debug/pprof/trace?seconds=8.64e4",
	} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)

			client := e.srv.Client()
			client.Timeout = 5 * time.Second

			res, err := client.Get(e.srv.URL + path)

			require.NoError(t, err, "expected GET %s to be refused at once with 400", path)
			defer func() { _ = res.Body.Close() }()
			require.Equal(t, 400, res.StatusCode, "expected GET "+path+" to be refused")
		})
	}
}

func TestServer_refuses_a_profile_whose_seconds_is_not_a_finite_number(t *testing.T) {
	t.Parallel()
	for _, path := range []string{
		"/debug/pprof/trace?seconds=abc",
		"/debug/pprof/trace?seconds=NaN",
		"/debug/pprof/trace?seconds=Inf",
	} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)

			client := e.srv.Client()
			client.Timeout = 5 * time.Second

			res, err := client.Get(e.srv.URL + path)

			require.NoError(t, err, "expected GET %s to be refused at once with 400", path)
			defer func() { _ = res.Body.Close() }()
			require.Equal(t, 400, res.StatusCode, "expected GET "+path+" to be refused")
		})
	}
}

func TestServer_refuses_metrics_and_profiles_to_a_foreign_host(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/metrics", "/debug/pprof/"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			e := fresh(t)

			got := e.exec(request{method: "GET", path: path, host: "attacker.example"})

			require.Equal(t, 403, got.status, "expected GET "+path+" from a foreign host to be refused")
		})
	}
}

func TestServer_does_not_count_a_request_the_host_guard_refuses(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	require.Equal(t, 403, e.exec(request{method: "GET", path: "/api/board", host: "attacker.example"}).status, "expected the foreign host to be refused")

	got := e.scrape()

	require.NotContains(t, got.body, `code="403"`, "expected the refused request not to be counted")
	require.NotContains(t, got.body, "/api/board", "expected the refused request not to be counted")
}

func TestServer_logs_nothing_for_requesting_metrics_or_profiles(t *testing.T) {
	t.Parallel()
	e := fresh(t)
	e.scrape()
	e.exec(request{method: "GET", path: "/debug/pprof/"})
	e.exec(request{method: "GET", path: "/debug/pprof/heap"})

	got := e.logged()

	require.Equal(t, []logged(nil), got, "expected no log line from /metrics or /debug/pprof/")
}

func TestServer_before_any_scan_the_scan_metrics_are_zero(t *testing.T) {
	t.Parallel()
	e := fresh(t)

	got := e.scrape()

	requireLine(t, got, "docket_work_status_scan_seconds_count 0")
	requireLine(t, got, "docket_work_status_scan_session_files 0")
	requireLine(t, got, "docket_work_status_scan_dirs 0")
	requireLine(t, got, "docket_work_status_scan_records 0")
}

// metricsFixture seeds two sessions and three work records, and serves them.
func metricsFixture(t *testing.T) (srv *httptest.Server, cwd string) {
	t.Helper()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	require.NoError(t, os.WriteFile(filepath.Join(sessions, "other.json"), []byte(`{"pid":1,"sessionId":"s-other","cwd":"/p/other"}`), 0o644), "setup: write the other session file")
	working := "version: 1\nstanding: working\nproject: /p/docket\ntitle: T\nstep: s\n" + liveRecord
	writeRecord(t, filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-9"), working)
	writeRecord(t, filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-10"), working)
	writeRecord(t, filepath.Join(cwd, ".claude/worktrees/dk-8-y/.dispatch/dk-8-y/work-status/dk-8"), "version: 2\nstanding: working\n")
	return startWithSessions(t, sessions), cwd
}

func metricsScrape(t *testing.T, srv *httptest.Server) scrape {
	t.Helper()
	res, err := srv.Client().Get(srv.URL + "/metrics")
	require.NoError(t, err, "expected GET /metrics to be answered")
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	require.NoError(t, err, "expected the metrics to be read")
	return scrape{status: res.StatusCode, body: string(b)}
}

func TestServer_a_scans_time_and_what_it_read_are_on_metrics(t *testing.T) {
	t.Parallel()
	srv, _ := metricsFixture(t)
	boardUnits(t, srv)

	got := metricsScrape(t, srv)

	requireLine(t, got, "docket_work_status_scan_seconds_count 1")
	requireLine(t, got, "docket_work_status_scan_session_files 2")
	requireLine(t, got, "docket_work_status_scan_dirs 2")
	requireLine(t, got, "docket_work_status_scan_records 3")
	m := regexp.MustCompile(`(?m)^docket_work_status_scan_seconds_sum ([0-9.e+-]+)$`).FindStringSubmatch(got.body)
	require.NotNil(t, m, "expected a scan sum line in\n%s", got.body)
	sum, err := strconv.ParseFloat(m[1], 64)
	require.NoError(t, err, "expected the scan sum to be a number, got %q", m[1])
	require.Positive(t, sum, "expected the scan to take some time, got sum %q", m[1])
}

func TestServer_the_scan_counts_are_the_latest_scans_and_the_duration_counts_every_scan(t *testing.T) {
	t.Parallel()
	srv, cwd := metricsFixture(t)
	boardUnits(t, srv)
	require.NoError(t, os.Remove(filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-10")), "setup: remove a record")
	time.Sleep(3200 * time.Millisecond)
	boardUnits(t, srv)

	got := metricsScrape(t, srv)

	requireLine(t, got, "docket_work_status_scan_seconds_count 2")
	requireLine(t, got, "docket_work_status_scan_records 2")
}
