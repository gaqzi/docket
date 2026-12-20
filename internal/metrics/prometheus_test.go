package metrics_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"docket/internal/metrics"
)

func exposition(t *testing.T, p *metrics.Prometheus) string {
	t.Helper()
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected the exposition to answer 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/plain; version=0.0.4; charset=utf-8" {
		t.Fatalf("expected the Prometheus text content type, got %q", got)
	}
	return rec.Body.String()
}

func TestPrometheus_ObserveRequest_counts_each_duration_in_every_bucket_it_fits_cumulatively(t *testing.T) {
	p := metrics.NewPrometheus()

	p.ObserveRequest("GET /api/board", 200, 250*time.Millisecond)
	p.ObserveRequest("GET /api/board", 200, 500*time.Millisecond)
	p.ObserveRequest("GET /api/board", 200, 20*time.Second)

	want := `# HELP docket_http_request_seconds Time taken to serve an HTTP request, by route pattern and status code.
# TYPE docket_http_request_seconds histogram
docket_http_request_seconds_bucket{route="GET /api/board",code="200",le="0.005"} 0
docket_http_request_seconds_bucket{route="GET /api/board",code="200",le="0.01"} 0
docket_http_request_seconds_bucket{route="GET /api/board",code="200",le="0.025"} 0
docket_http_request_seconds_bucket{route="GET /api/board",code="200",le="0.05"} 0
docket_http_request_seconds_bucket{route="GET /api/board",code="200",le="0.1"} 0
docket_http_request_seconds_bucket{route="GET /api/board",code="200",le="0.25"} 1
docket_http_request_seconds_bucket{route="GET /api/board",code="200",le="0.5"} 2
docket_http_request_seconds_bucket{route="GET /api/board",code="200",le="1"} 2
docket_http_request_seconds_bucket{route="GET /api/board",code="200",le="2.5"} 2
docket_http_request_seconds_bucket{route="GET /api/board",code="200",le="5"} 2
docket_http_request_seconds_bucket{route="GET /api/board",code="200",le="10"} 2
docket_http_request_seconds_bucket{route="GET /api/board",code="200",le="+Inf"} 3
docket_http_request_seconds_sum{route="GET /api/board",code="200"} 20.75
docket_http_request_seconds_count{route="GET /api/board",code="200"} 3
`
	if got := exposition(t, p); !strings.Contains(got, want) {
		t.Fatalf("expected the exposition to hold\n%s\ngot\n%s", want, got)
	}
}

func TestPrometheus_ObserveRequest_escapes_backslash_quote_and_newline_in_a_label_value(t *testing.T) {
	p := metrics.NewPrometheus()

	p.ObserveRequest("a\"b\\c\nd", 200, time.Second)

	want := `docket_http_request_seconds_count{route="a\"b\\c\nd",code="200"} 1`
	if got := exposition(t, p); !containsLine(got, want) {
		t.Fatalf("expected a line %q in\n%s", want, got)
	}
}

func TestPrometheus_ObserveRequest_counts_requests_finishing_at_once(t *testing.T) {
	p := metrics.NewPrometheus()
	var wg sync.WaitGroup

	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				p.ObserveRequest("GET /x", 200, time.Millisecond)
			}
		}()
	}
	wg.Wait()

	want := `docket_http_request_seconds_count{route="GET /x",code="200"} 1000`
	if got := exposition(t, p); !containsLine(got, want) {
		t.Fatalf("expected a line %q in\n%s", want, got)
	}
}

func containsLine(body, line string) bool {
	for start := 0; start < len(body); {
		end := start
		for end < len(body) && body[end] != '\n' {
			end++
		}
		if body[start:end] == line {
			return true
		}
		start = end + 1
	}
	return false
}

func TestPrometheus_before_any_scan_holds_a_zero_scan_histogram_and_zero_gauges(t *testing.T) {
	p := metrics.NewPrometheus()

	got := exposition(t, p)

	want := `# HELP docket_work_status_scan_seconds Time taken by one work-status scan.
# TYPE docket_work_status_scan_seconds histogram
docket_work_status_scan_seconds_bucket{le="0.005"} 0
docket_work_status_scan_seconds_bucket{le="0.01"} 0
docket_work_status_scan_seconds_bucket{le="0.025"} 0
docket_work_status_scan_seconds_bucket{le="0.05"} 0
docket_work_status_scan_seconds_bucket{le="0.1"} 0
docket_work_status_scan_seconds_bucket{le="0.25"} 0
docket_work_status_scan_seconds_bucket{le="0.5"} 0
docket_work_status_scan_seconds_bucket{le="1"} 0
docket_work_status_scan_seconds_bucket{le="2.5"} 0
docket_work_status_scan_seconds_bucket{le="5"} 0
docket_work_status_scan_seconds_bucket{le="10"} 0
docket_work_status_scan_seconds_bucket{le="+Inf"} 0
docket_work_status_scan_seconds_sum 0
docket_work_status_scan_seconds_count 0
`
	if !strings.Contains(got, want) {
		t.Fatalf("expected the exposition to hold\n%s\ngot\n%s", want, got)
	}
	for _, line := range []string{
		"# HELP docket_work_status_scan_session_files Session files the latest work-status scan read.",
		"# TYPE docket_work_status_scan_session_files gauge",
		"docket_work_status_scan_session_files 0",
		"# HELP docket_work_status_scan_dirs Work-status directories the latest scan listed.",
		"# TYPE docket_work_status_scan_dirs gauge",
		"docket_work_status_scan_dirs 0",
		"# HELP docket_work_status_scan_records Records the latest work-status scan read.",
		"# TYPE docket_work_status_scan_records gauge",
		"docket_work_status_scan_records 0",
	} {
		if !containsLine(got, line) {
			t.Fatalf("expected a line %q in\n%s", line, got)
		}
	}
}

func TestPrometheus_ObserveScan_counts_every_duration_and_keeps_the_latest_scans_counts(t *testing.T) {
	p := metrics.NewPrometheus()

	p.ObserveScan(250*time.Millisecond, 2, 2, 3)
	p.ObserveScan(20*time.Second, 1, 1, 2)

	got := exposition(t, p)
	want := `# HELP docket_work_status_scan_seconds Time taken by one work-status scan.
# TYPE docket_work_status_scan_seconds histogram
docket_work_status_scan_seconds_bucket{le="0.005"} 0
docket_work_status_scan_seconds_bucket{le="0.01"} 0
docket_work_status_scan_seconds_bucket{le="0.025"} 0
docket_work_status_scan_seconds_bucket{le="0.05"} 0
docket_work_status_scan_seconds_bucket{le="0.1"} 0
docket_work_status_scan_seconds_bucket{le="0.25"} 1
docket_work_status_scan_seconds_bucket{le="0.5"} 1
docket_work_status_scan_seconds_bucket{le="1"} 1
docket_work_status_scan_seconds_bucket{le="2.5"} 1
docket_work_status_scan_seconds_bucket{le="5"} 1
docket_work_status_scan_seconds_bucket{le="10"} 1
docket_work_status_scan_seconds_bucket{le="+Inf"} 2
docket_work_status_scan_seconds_sum 20.25
docket_work_status_scan_seconds_count 2
`
	if !strings.Contains(got, want) {
		t.Fatalf("expected the exposition to hold\n%s\ngot\n%s", want, got)
	}
	for _, line := range []string{
		"# HELP docket_work_status_scan_session_files Session files the latest work-status scan read.",
		"# TYPE docket_work_status_scan_session_files gauge",
		"docket_work_status_scan_session_files 1",
		"# HELP docket_work_status_scan_dirs Work-status directories the latest scan listed.",
		"# TYPE docket_work_status_scan_dirs gauge",
		"docket_work_status_scan_dirs 1",
		"# HELP docket_work_status_scan_records Records the latest work-status scan read.",
		"# TYPE docket_work_status_scan_records gauge",
		"docket_work_status_scan_records 2",
	} {
		if !containsLine(got, line) {
			t.Fatalf("expected a line %q in\n%s", line, got)
		}
	}
}

func TestPrometheus_ObserveLinesWithoutColon_adds_each_count_to_one_counter(t *testing.T) {
	p := metrics.NewPrometheus()

	p.ObserveLinesWithoutColon(2)
	p.ObserveLinesWithoutColon(3)

	got := exposition(t, p)
	for _, line := range []string{
		"# HELP docket_work_status_lines_without_colon_total Work-status record lines with no colon, each reported once.",
		"# TYPE docket_work_status_lines_without_colon_total counter",
		"docket_work_status_lines_without_colon_total 5",
	} {
		if !containsLine(got, line) {
			t.Fatalf("expected a line %q in\n%s", line, got)
		}
	}
}

func TestPrometheus_serves_the_lines_without_colon_counter_as_zero_before_any_observation(t *testing.T) {
	got := exposition(t, metrics.NewPrometheus())

	if !containsLine(got, "docket_work_status_lines_without_colon_total 0") {
		t.Fatalf("expected the counter at 0 in\n%s", got)
	}
}
