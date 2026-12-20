// Package metrics counts how long the docket takes to serve requests and
// exposes the counts in the Prometheus text format.
package metrics

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Recorder takes one observation per served request.
type Recorder interface {
	// ObserveRequest records that a request matching the route pattern was
	// answered with the status code after the duration.
	ObserveRequest(route string, code int, d time.Duration)
}

var bucketBounds = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type series struct {
	route   string
	code    int
	buckets []uint64 // cumulative counts per bound, parallel to bucketBounds
	count   uint64
	sum     float64
}

// Prometheus records request durations as a histogram and serves them as the
// Prometheus text exposition. It is safe for concurrent use; create it with
// NewPrometheus.
type Prometheus struct {
	mu     sync.Mutex
	series map[string]*series
}

// NewPrometheus returns an empty Prometheus.
func NewPrometheus() *Prometheus {
	return &Prometheus{series: map[string]*series{}}
}

// ObserveRequest counts the request under its route and code.
func (p *Prometheus) ObserveRequest(route string, code int, d time.Duration) {
	seconds := d.Seconds()
	p.mu.Lock()
	defer p.mu.Unlock()
	key := route + "\x00" + strconv.Itoa(code)
	s, ok := p.series[key]
	if !ok {
		s = &series{route: route, code: code, buckets: make([]uint64, len(bucketBounds))}
		p.series[key] = s
	}
	s.observe(seconds)
}

func (s *series) observe(seconds float64) {
	for i, bound := range bucketBounds {
		if seconds <= bound {
			s.buckets[i]++
		}
	}
	s.count++
	s.sum += seconds
}

// ServeHTTP answers with every series observed so far.
func (p *Prometheus) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	p.mu.Lock()
	all := make([]series, 0, len(p.series))
	for _, s := range p.series {
		c := *s
		c.buckets = slices.Clone(s.buckets)
		all = append(all, c)
	}
	p.mu.Unlock()
	slices.SortFunc(all, func(a, b series) int {
		if c := strings.Compare(a.route, b.route); c != 0 {
			return c
		}
		return a.code - b.code
	})

	var b strings.Builder
	b.WriteString("# HELP docket_http_request_seconds Time taken to serve an HTTP request, by route pattern and status code.\n")
	b.WriteString("# TYPE docket_http_request_seconds histogram\n")
	for _, s := range all {
		labels := fmt.Sprintf(`route="%s",code="%d"`, escapeLabel(s.route), s.code)
		for i, bound := range bucketBounds {
			fmt.Fprintf(&b, "docket_http_request_seconds_bucket{%s,le=\"%s\"} %d\n", labels, strconv.FormatFloat(bound, 'g', -1, 64), s.buckets[i])
		}
		fmt.Fprintf(&b, "docket_http_request_seconds_bucket{%s,le=\"+Inf\"} %d\n", labels, s.count)
		fmt.Fprintf(&b, "docket_http_request_seconds_sum{%s} %s\n", labels, strconv.FormatFloat(s.sum, 'g', -1, 64))
		fmt.Fprintf(&b, "docket_http_request_seconds_count{%s} %d\n", labels, s.count)
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}

var labelEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

func escapeLabel(v string) string { return labelEscaper.Replace(v) }
