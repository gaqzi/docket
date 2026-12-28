package report_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/report"
)

// requireListedEveryTime checks that Listed gives want time after time: the
// reports are held in a map, whose order differs from one call to the next.
func requireListedEveryTime(t *testing.T, r *report.Reports, want []report.Entry) {
	t.Helper()
	for range 200 {
		require.Equal(t, want, r.Listed(), "expected Listed to give the reports in this order every time")
	}
}

func TestReports_Listed_orders_reports_with_the_same_number_by_id(t *testing.T) {
	first, second := int64(1798192860000), int64(1798192920000)
	r := apply(t, filedReport(1, "r7", "The row is cut", `[]`), filedReport(2, "r007", "The tab is blank", `[]`))

	want := []report.Entry{
		{ID: "r007", AtMillis: &second, Text: "The tab is blank"},
		{ID: "r7", AtMillis: &first, Text: "The row is cut"},
	}

	requireListedEveryTime(t, r, want)
}
