package metrics_test

import (
	"net/http"
	"net/http/httptest"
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
	if got := exposition(t, p); got != want {
		t.Fatalf("expected the exposition\n%s\ngot\n%s", want, got)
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
