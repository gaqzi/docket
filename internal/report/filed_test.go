package report_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logjson"
	"docket/internal/logline"
	"docket/internal/report"
)

func unchanged(l log.Line) (log.Line, error) { return l, nil }

func line(seq int, session, action, data string) log.Line {
	return log.Line{Seq: seq, Session: session, Action: action, Data: jsontext.Value(data)}
}

// apply returns the Reports told each of the lines.
func apply(t *testing.T, lines ...log.Line) *report.Reports {
	t.Helper()
	r := report.New()
	set := projection.New(unchanged, r.Projection())
	for _, l := range lines {
		require.NoError(t, set.Apply(l), "expected line %d to apply", l.Seq)
	}
	return r
}

// reportFiled is the line that filed the report, with what the page sends.
func reportFiled(seq int, id string) log.Line {
	return line(seq, "p1", "report.filed", `{"id":"`+id+`","text":"look","build":"abc123","attachments":["card.png"],`+
		`"model":{"page":"p1"},"messages":[{"type":"Started"}],"scroll":{"x":0,"y":120}}`)
}

func TestState_NextReportID_counts_the_reports_held_plus_one(t *testing.T) {
	empty := report.New()
	one := apply(t, reportFiled(1, "r1"))
	two := apply(t, reportFiled(1, "r1"), reportFiled(2, "r2"))

	require.Equal(t, []string{"r1", "r2", "r3"}, []string{empty.NextID(), one.NextID(), two.NextID()}, "expected ids r1, r2 and r3")
}

func TestState_Report_returns_the_data_of_the_line_that_filed_it(t *testing.T) {
	s := apply(t, reportFiled(1, "r1"), reportFiled(2, "r2"))

	got, ok := s.Filed("r2")

	require.True(t, ok, "expected r2 to be held")
	var want, have any
	require.NoError(t, json.Unmarshal([]byte(reportFiled(2, "r2").Data), &want, logjson.Reading), "expected the line's data to be JSON")
	require.NoError(t, json.Unmarshal(got, &have), "expected report data to be JSON")
	require.Equal(t, want, have, "expected the data of r2's line")
}

func TestState_Report_of_an_id_not_filed_is_not_found(t *testing.T) {
	s := apply(t, reportFiled(1, "r1"))

	_, ok := s.Filed("r9")

	require.False(t, ok, "expected r9 not to be held")
}

// markRead refuses a line whose mark cannot be read, as the board does before it
// tells a line to the projections.
func markRead(l log.Line) (log.Line, error) {
	_, err := logline.ReadMark(l)
	return l, err
}

func TestState_Check_and_Apply_refuse_a_report_that_cannot_be_held(t *testing.T) {
	cases := []struct {
		name string
		line log.Line
		kind log.RefusalKind
	}{
		{"an id already held", reportFiled(2, "r1"), log.Conflict},
		{"an empty id", line(2, "p1", "report.filed", `{"id":"","text":"look"}`), log.Invalid},
		{"no id", line(2, "p1", "report.filed", `{"text":"look"}`), log.Invalid},
		{"data of the wrong shape", line(2, "p1", "report.filed", `[1]`), log.Invalid},
		{"a tarball page", line(2, "p1", "report.filed", `{"id":"r2","page":"tarball"}`), log.Invalid},
		{"an empty page", line(2, "p1", "report.filed", `{"id":"r2","page":""}`), log.Invalid},
		{"a null page", line(2, "p1", "report.filed", `{"id":"r2","page":null}`), log.Invalid},
		{"the page-commit format with no page commit", line(2, "p1", "report.filed", `{"id":"r2","page":"folder","format":"page-commit"}`), log.Invalid},
		{"the page-commit-change format with no page commit", line(2, "p1", "report.filed", `{"id":"r2","page":"folder","change":"p1:4","format":"page-commit-change"}`), log.Invalid},
		{"the page-commit-change format with no change", line(2, "p1", "report.filed", `{"id":"r2","page":"folder","pageCommit":"abc123","format":"page-commit-change"}`), log.Invalid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := report.New()
			s := projection.New(markRead, r.Projection())
			require.NoError(t, s.Apply(reportFiled(1, "r1")), "expected r1 to be filed")

			checked := s.Check(c.line)
			applied := s.Apply(c.line)

			var gotChecked, gotApplied *log.RefusalError
			require.ErrorAs(t, checked, &gotChecked, "expected Check to refuse with a RefusalError")
			require.ErrorAs(t, applied, &gotApplied, "expected Apply to refuse with a RefusalError")
			require.Equal(t, c.kind, gotChecked.Kind, "expected Check's refusal kind")
			require.Equal(t, c.kind, gotApplied.Kind, "expected Apply's refusal kind")
			require.Equal(t, "r2", r.NextID(), "expected the refused line not to be held")
		})
	}
}
