package report_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logline"
	"docket/internal/report"
)

// told returns the Reports told each of the lines, and the Set that tells it
// more.
func told(t *testing.T, lines ...log.Line) (*report.Reports, *projection.Set) {
	t.Helper()
	r := report.New()
	set := projection.New(unchanged, r.Projection())
	for _, l := range lines {
		require.NoError(t, set.Apply(l), "expected line %d to apply", l.Seq)
	}
	return r, set
}

// requireInvalid checks that err refuses a line as invalid.
func requireInvalid(t *testing.T, err error) {
	t.Helper()
	var refusal *log.RefusalError
	require.ErrorAs(t, err, &refusal, "expected the line to be refused with a RefusalError")
	require.Equal(t, log.Invalid, refusal.Kind, "expected the line to be refused as invalid")
}

// reviewed is the line that says the report went into the bead, none for a
// dropped one.
func reviewed(seq int, id, bead string) log.Line {
	return line(seq, "", logline.ActionReviewed, `{"id":"`+id+`","format":"outcome","bead":"`+bead+`"}`)
}

func TestReports_Filed_returns_the_data_in_canonical_form(t *testing.T) {
	r := apply(t, line(1, "p1", logline.ActionReportFiled, `{ "id": "r1",  "text": "a < b" }`))
	canonical := `{"id":"r1","text":"a \u003c b"}`

	got, _ := r.Filed("r1")

	require.Equal(t, canonical, string(got), "expected Filed to return the data as json.Marshal writes it")
}

func TestReports_a_reports_recovered_line_with_data_that_is_no_object_is_refused(t *testing.T) {
	r, set := told(t)

	err := set.Apply(line(1, "", logline.ActionReportsRecovered, `[1]`))

	requireInvalid(t, err)
	require.False(t, r.AllRecovered(), "expected the older reports not to count as gone through")
}

func TestReports_Open_returns_the_ids_sorted(t *testing.T) {
	r := apply(t, reportFiled(1, "r7"), reportFiled(2, "r3"), reportFiled(3, "r11"), reportFiled(4, "r1"),
		reportFiled(5, "r9"), reportFiled(6, "r2"), reportFiled(7, "r12"), reportFiled(8, "r5"),
		reportFiled(9, "r10"), reportFiled(10, "r4"), reportFiled(11, "r8"), reportFiled(12, "r6"))

	got := r.Open()

	require.Equal(t, []string{"r1", "r10", "r11", "r12", "r2", "r3", "r4", "r5", "r6", "r7", "r8", "r9"}, got, "expected Open to return the ids sorted")
}

func TestReports_Listed_hands_out_a_copy_of_a_report_s_files(t *testing.T) {
	r := apply(t, filedReport(1, "r1", "", `["card.png"]`), reviewed(2, "r1", "dk-7"))
	first := r.Listed()
	require.Equal(t, []string{"card.png"}, first[0].Files, "expected the files of r1")

	first[0].Files[0] = "other.png"

	require.Equal(t, []string{"card.png"}, r.Listed()[0].Files, "expected the next Listed to show the files as they were")
}

func TestReports_Holds_a_report_not_reviewed_or_in_a_bead(t *testing.T) {
	tests := []struct {
		name, id string
		want     bool
	}{
		{name: "not reviewed", id: "r1", want: true},
		{name: "in a bead", id: "r2", want: true},
		{name: "dropped", id: "r3", want: false},
		{name: "unknown", id: "r9", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := apply(t, reportFiled(1, "r1"), reportFiled(2, "r2"), reportFiled(3, "r3"),
				reviewed(4, "r2", "dk-7"), reviewed(5, "r3", ""))

			got := r.Holds(tt.id)

			require.Equal(t, tt.want, got, "expected Holds(%q)", tt.id)
		})
	}
}

func TestReports_a_reviewed_line_of_a_report_not_open_puts_nothing_in_a_bead(t *testing.T) {
	r, set := told(t)

	err := set.Apply(reviewed(1, "r1", "dk-7"))

	require.NoError(t, err, "expected the line to be taken")
	require.Equal(t, map[string]string{}, r.InBeads(), "expected no report in a bead")
}

func TestReports_a_line_with_data_it_cannot_read_is_refused_and_changes_nothing(t *testing.T) {
	tests := []struct {
		name, action, data string
	}{
		{name: "filed with a number for a text", action: logline.ActionReportFiled, data: `{"id":"r3","text":5}`},
		{name: "reviewed with a number for a format", action: logline.ActionReviewed, data: `{"id":"r1","bead":"dk-8","format":5}`},
		{name: "closed with a number for a bead", action: logline.ActionReportClosed, data: `{"id":"r2","bead":5}`},
		{name: "recovered with a number for a text", action: logline.ActionReportRecovered, data: `{"id":"r4","bead":"dk-8","text":5}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, set := told(t, reportFiled(1, "r1"), reportFiled(2, "r2"), reviewed(3, "r2", "dk-7"))
			before := r.Listed()

			err := set.Apply(line(4, "", tt.action, tt.data))

			requireInvalid(t, err)
			require.Equal(t, before, r.Listed(), "expected the reports to stay as they were")
		})
	}
}
