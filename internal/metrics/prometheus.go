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
	scan   series // route and code unused
	// latest scan's counts
	scanSessionFiles, scanDirs, scanRecords int
	linesWithoutColon                       int
	unreadableProgressValues                int
	incompleteProgressGroups                int
}

// NewPrometheus returns an empty Prometheus.
func NewPrometheus() *Prometheus {
	return &Prometheus{series: map[string]*series{}, scan: series{buckets: make([]uint64, len(bucketBounds))}}
}

// ObserveScan counts the scan's duration and keeps its counts as the latest.
func (p *Prometheus) ObserveScan(d time.Duration, sessionFiles, dirs, records int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.scan.observe(d.Seconds())
	p.scanSessionFiles, p.scanDirs, p.scanRecords = sessionFiles, dirs, records
}

// ObserveLinesWithoutColon adds n to the lines-without-colon counter.
func (p *Prometheus) ObserveLinesWithoutColon(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.linesWithoutColon += n
}

// ObserveUnreadableProgressValues adds n to the unreadable-progress-values
// counter.
func (p *Prometheus) ObserveUnreadableProgressValues(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.unreadableProgressValues += n
}

// ObserveIncompleteProgressGroups adds n to the incomplete-progress-groups
// counter.
func (p *Prometheus) ObserveIncompleteProgressGroups(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.incompleteProgressGroups += n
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
	scan := p.scan
	scan.buckets = slices.Clone(p.scan.buckets)
	files, dirs, records := p.scanSessionFiles, p.scanDirs, p.scanRecords
	noColon := p.linesWithoutColon
	unreadableValues := p.unreadableProgressValues
	incompleteGroups := p.incompleteProgressGroups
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
	b.WriteString("# HELP docket_work_status_scan_seconds Time taken by one work-status scan.\n")
	b.WriteString("# TYPE docket_work_status_scan_seconds histogram\n")
	for i, bound := range bucketBounds {
		fmt.Fprintf(&b, "docket_work_status_scan_seconds_bucket{le=\"%s\"} %d\n", strconv.FormatFloat(bound, 'g', -1, 64), scan.buckets[i])
	}
	fmt.Fprintf(&b, "docket_work_status_scan_seconds_bucket{le=\"+Inf\"} %d\n", scan.count)
	fmt.Fprintf(&b, "docket_work_status_scan_seconds_sum %s\n", strconv.FormatFloat(scan.sum, 'g', -1, 64))
	fmt.Fprintf(&b, "docket_work_status_scan_seconds_count %d\n", scan.count)
	writeGauge(&b, "docket_work_status_scan_session_files", "Session files the latest work-status scan read.", files)
	writeGauge(&b, "docket_work_status_scan_dirs", "Work-status directories the latest scan listed.", dirs)
	writeGauge(&b, "docket_work_status_scan_records", "Records the latest work-status scan read.", records)
	fmt.Fprintf(&b, "# HELP docket_work_status_lines_without_colon_total Work-status record lines with no colon, each reported once.\n# TYPE docket_work_status_lines_without_colon_total counter\ndocket_work_status_lines_without_colon_total %d\n", noColon)
	fmt.Fprintf(&b, "# HELP docket_work_status_unreadable_progress_values_total Work-status record progress values docket cannot read, each reported once.\n# TYPE docket_work_status_unreadable_progress_values_total counter\ndocket_work_status_unreadable_progress_values_total %d\n", unreadableValues)
	fmt.Fprintf(&b, "# HELP docket_work_status_incomplete_progress_groups_total Reports of a work-status record progress group that lacks a required line.\n# TYPE docket_work_status_incomplete_progress_groups_total counter\ndocket_work_status_incomplete_progress_groups_total %d\n", incompleteGroups)
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = w.Write([]byte(b.String())) //nolint:errcheck // the scraper has gone (agreed write-failure-dropped)
}

var labelEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

func escapeLabel(v string) string { return labelEscaper.Replace(v) }

func writeGauge(b *strings.Builder, name, help string, value int) {
	fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s gauge\n%s %d\n", name, help, name, name, value)
}
