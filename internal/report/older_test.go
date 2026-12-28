package report_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/report"
)

func TestRecovered_returns_the_reports_by_id_in_order(t *testing.T) {
	older := map[string]string{"r7": "dk-7", "r3": "dk-3", "r11": "dk-11", "r1": "dk-1", "r9": "dk-9", "r2": "dk-2",
		"r12": "dk-12", "r5": "dk-5", "r10": "dk-10", "r4": "dk-4", "r8": "dk-8", "r6": "dk-6"}

	got, err := report.Recovered(older, nil, nil)

	require.NoError(t, err, "expected Recovered to succeed")
	want := []logline.ReportRecovered{
		{ID: "r1", Bead: "dk-1"}, {ID: "r10", Bead: "dk-10"}, {ID: "r11", Bead: "dk-11"}, {ID: "r12", Bead: "dk-12"},
		{ID: "r2", Bead: "dk-2"}, {ID: "r3", Bead: "dk-3"}, {ID: "r4", Bead: "dk-4"}, {ID: "r5", Bead: "dk-5"},
		{ID: "r6", Bead: "dk-6"}, {ID: "r7", Bead: "dk-7"}, {ID: "r8", Bead: "dk-8"}, {ID: "r9", Bead: "dk-9"},
	}
	require.Equal(t, want, got, "expected the reports by id")
}

func TestRecovered_leaves_out_a_report_with_an_attachment_named_reviewed(t *testing.T) {
	filed := map[string]log.Line{"r1": line(1, "p1", logline.ActionReportFiled, `{"id":"r1","text":"look","attachments":["reviewed"]}`)}

	got, err := report.Recovered(map[string]string{"r1": "dk-1", "r2": "dk-2"}, filed, nil)

	require.NoError(t, err, "expected Recovered to succeed")
	require.Equal(t, []logline.ReportRecovered{{ID: "r2", Bead: "dk-2"}}, got, "expected r2 alone")
}

func TestRecovered_of_a_line_it_cannot_decode_names_the_report_and_returns_nothing(t *testing.T) {
	filed := map[string]log.Line{"r7": line(1, "p1", logline.ActionReportFiled, `{"id":"r7","text":5}`)}

	got, err := report.Recovered(map[string]string{"r1": "dk-1", "r7": "dk-7"}, filed, nil)

	require.ErrorContains(t, err, "report r7", "expected the error of Recovered to name r7")
	require.Nil(t, got, "expected Recovered to return no report")
}
