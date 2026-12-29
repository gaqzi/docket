package metrics_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"docket/internal/metrics"

	"github.com/stretchr/testify/require"
)

func exposition(t *testing.T, p *metrics.Prometheus) string {
	t.Helper()
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil))
	require.Equal(t, http.StatusOK, rec.Code, "expected the exposition to answer 200")
	require.Equal(t, "text/plain; version=0.0.4; charset=utf-8", rec.Header().Get("Content-Type"),
		"expected the Prometheus text content type")
	return rec.Body.String()
}

func TestPrometheus_ObserveRequest_counts_each_duration_in_every_bucket_it_fits_cumulatively(t *testing.T) {
	p := metrics.NewPrometheus()

	p.ObserveRequest("GET /api/snapshot", 200, 250*time.Millisecond)
	p.ObserveRequest("GET /api/snapshot", 200, 500*time.Millisecond)
	p.ObserveRequest("GET /api/snapshot", 200, 20*time.Second)

	want := `# HELP docket_http_request_seconds Time taken to serve an HTTP request, by route pattern and status code.
# TYPE docket_http_request_seconds histogram
docket_http_request_seconds_bucket{route="GET /api/snapshot",code="200",le="0.005"} 0
docket_http_request_seconds_bucket{route="GET /api/snapshot",code="200",le="0.01"} 0
docket_http_request_seconds_bucket{route="GET /api/snapshot",code="200",le="0.025"} 0
docket_http_request_seconds_bucket{route="GET /api/snapshot",code="200",le="0.05"} 0
docket_http_request_seconds_bucket{route="GET /api/snapshot",code="200",le="0.1"} 0
docket_http_request_seconds_bucket{route="GET /api/snapshot",code="200",le="0.25"} 1
docket_http_request_seconds_bucket{route="GET /api/snapshot",code="200",le="0.5"} 2
docket_http_request_seconds_bucket{route="GET /api/snapshot",code="200",le="1"} 2
docket_http_request_seconds_bucket{route="GET /api/snapshot",code="200",le="2.5"} 2
docket_http_request_seconds_bucket{route="GET /api/snapshot",code="200",le="5"} 2
docket_http_request_seconds_bucket{route="GET /api/snapshot",code="200",le="10"} 2
docket_http_request_seconds_bucket{route="GET /api/snapshot",code="200",le="+Inf"} 3
docket_http_request_seconds_sum{route="GET /api/snapshot",code="200"} 20.75
docket_http_request_seconds_count{route="GET /api/snapshot",code="200"} 3
`
	require.Contains(t, exposition(t, p), want, "expected the exposition to hold this block")
}

func TestPrometheus_ObserveRequest_escapes_backslash_quote_and_newline_in_a_label_value(t *testing.T) {
	p := metrics.NewPrometheus()

	p.ObserveRequest("a\"b\\c\nd", 200, time.Second)

	want := `docket_http_request_seconds_count{route="a\"b\\c\nd",code="200"} 1`
	require.Contains(t, strings.Split(exposition(t, p), "\n"), want, "expected the exposition to hold this line")
}

func observeAtOnce(p *metrics.Prometheus, goroutines, each int) {
	var wg sync.WaitGroup
	for range goroutines {
		wg.Go(func() {
			for range each {
				p.ObserveRequest("GET /x", 200, time.Millisecond)
			}
		})
	}
	wg.Wait()
}

func TestPrometheus_ObserveRequest_counts_requests_finishing_at_once(t *testing.T) {
	p := metrics.NewPrometheus()

	observeAtOnce(p, 50, 20)

	want := `docket_http_request_seconds_count{route="GET /x",code="200"} 1000`
	require.Contains(t, strings.Split(exposition(t, p), "\n"), want, "expected the exposition to hold this line")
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
	require.Contains(t, got, want, "expected the exposition to hold this block")
	require.Subset(t, strings.Split(got, "\n"), []string{
		"# HELP docket_work_status_scan_session_files Session files the latest work-status scan read.",
		"# TYPE docket_work_status_scan_session_files gauge",
		"docket_work_status_scan_session_files 0",
		"# HELP docket_work_status_scan_dirs Work-status directories the latest scan listed.",
		"# TYPE docket_work_status_scan_dirs gauge",
		"docket_work_status_scan_dirs 0",
		"# HELP docket_work_status_scan_records Records the latest work-status scan read.",
		"# TYPE docket_work_status_scan_records gauge",
		"docket_work_status_scan_records 0",
	}, "expected the exposition to hold each of these lines")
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
	require.Contains(t, got, want, "expected the exposition to hold this block")
	require.Subset(t, strings.Split(got, "\n"), []string{
		"# HELP docket_work_status_scan_session_files Session files the latest work-status scan read.",
		"# TYPE docket_work_status_scan_session_files gauge",
		"docket_work_status_scan_session_files 1",
		"# HELP docket_work_status_scan_dirs Work-status directories the latest scan listed.",
		"# TYPE docket_work_status_scan_dirs gauge",
		"docket_work_status_scan_dirs 1",
		"# HELP docket_work_status_scan_records Records the latest work-status scan read.",
		"# TYPE docket_work_status_scan_records gauge",
		"docket_work_status_scan_records 2",
	}, "expected the exposition to hold each of these lines")
}

func TestPrometheus_ObserveLinesWithoutColon_adds_each_count_to_one_counter(t *testing.T) {
	p := metrics.NewPrometheus()

	p.ObserveLinesWithoutColon(2)
	p.ObserveLinesWithoutColon(3)

	got := exposition(t, p)
	require.Subset(t, strings.Split(got, "\n"), []string{
		"# HELP docket_work_status_lines_without_colon_total Work-status record lines with no colon, each reported once.",
		"# TYPE docket_work_status_lines_without_colon_total counter",
		"docket_work_status_lines_without_colon_total 5",
	}, "expected the exposition to hold each of these lines")
}

func TestPrometheus_ObserveUnreadableProgressValues_adds_each_count_to_one_counter(t *testing.T) {
	p := metrics.NewPrometheus()

	p.ObserveUnreadableProgressValues(2)
	p.ObserveUnreadableProgressValues(3)

	got := exposition(t, p)
	require.Subset(t, strings.Split(got, "\n"), []string{
		"# HELP docket_work_status_unreadable_progress_values_total Work-status record progress values docket cannot read, each reported once.",
		"# TYPE docket_work_status_unreadable_progress_values_total counter",
		"docket_work_status_unreadable_progress_values_total 5",
	}, "expected the exposition to hold each of these lines")
}

func TestPrometheus_serves_each_report_counter_as_zero_before_any_observation(t *testing.T) {
	tests := []struct {
		name string
		want string
	}{
		{name: "lines without colon", want: "docket_work_status_lines_without_colon_total 0"},
		{name: "unreadable progress values", want: "docket_work_status_unreadable_progress_values_total 0"},
		{name: "incomplete progress groups", want: "docket_work_status_incomplete_progress_groups_total 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := exposition(t, metrics.NewPrometheus())

			require.Contains(t, strings.Split(got, "\n"), tt.want, "expected the exposition to hold the counter at 0")
		})
	}
}
