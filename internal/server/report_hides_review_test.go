package server_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

func TestServer_does_not_log_as_reviewed_a_report_with_an_attachment_named_reviewed(t *testing.T) {
	t.Parallel()
	path := datedLog(t,
		row{"p1", "report.filed", `{"id":"r1","text":"look","build":"abc123","attachments":["reviewed"],"model":{},"messages":[],"scroll":{}}`},
		reportRow("r2", "The row is cut"))
	e := startDaily(t, path, heldAt(time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)), server.WithSessionsDir(t.TempDir()))
	e.reviewedFiles(map[string]string{"r1": "dk-7\n", "r2": "dk-8\n"})

	e.listedReports()

	require.JSONEq(t, `[{"id":"r2","format":"outcome","bead":"dk-8"}]`, e.dataOf("report.reviewed"), "expected r2 alone to be logged as reviewed")
}

func TestServer_refuses_a_report_with_nothing_in_it_before_it_looks_at_the_page(t *testing.T) {
	e := fresh(t)

	got := e.fileReport(text(""), page("{"))

	require.Equal(t, "a report needs text or a file", e.errorText(got, 400), "expected the refusal of an empty report")
}
