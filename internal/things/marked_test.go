package things_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
)

// filedReport is the line that filed the report, its text and attachments as
// JSON, at the minute of its seq.
func filedReport(seq int, id, text, attachments string) log.Line {
	return timed(line(seq, "p1", logline.ActionReportFiled, `{"id":"`+id+`","text":"`+text+`","build":"abc123","attachments":`+attachments+`}`))[0]
}

func TestState_Marked_gives_a_report_s_line_with_only_the_data_its_reply_takes(t *testing.T) {
	t.Parallel()
	s := apply(t, changed(filedReport(1, "r1", "The row is cut", `[]`), "k1"))

	got, ok := s.Marked("k1")

	require.True(t, ok, "expected a line for k1")
	require.JSONEq(t, `{"id":"r1"}`, string(got.Data), "expected the data cut down to the report's id")
}
