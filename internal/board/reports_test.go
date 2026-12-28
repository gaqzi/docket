package board_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
	"docket/internal/logline"
)

// filedReport is the line that filed the report, its text and attachments as
// JSON, at the minute of its seq.
func filedReport(seq int, id, text, attachments string) log.Line {
	return timed(line(seq, "p1", logline.ActionReportFiled, `{"id":"`+id+`","text":"`+text+`","build":"abc123","attachments":`+attachments+`}`))[0]
}

func TestState_ListedReports_shows_the_first_line_of_a_report_s_text_or_else_its_files(t *testing.T) {
	t.Parallel()
	at := int64(1798192860000)
	whole := strings.Repeat("é", 140)
	tests := []struct {
		name, text string
		want       board.ListedReport
	}{
		{"the first line that is not blank, trimmed", `\n  \n  Rename the sessions  \nand the tabs`,
			board.ListedReport{ID: "r1", AtMillis: &at, Text: "Rename the sessions"}},
		{"140 characters whole", whole, board.ListedReport{ID: "r1", AtMillis: &at, Text: whole}},
		{"141 characters cut", whole + "é", board.ListedReport{ID: "r1", AtMillis: &at, Text: whole + "…"}},
		{"the files of a blank text", `  \n `, board.ListedReport{ID: "r1", AtMillis: &at, Files: []string{"card.png", "log.txt"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := apply(t, filedReport(1, "r1", tt.text, `["card.png","log.txt"]`))

			got := s.ListedReports()

			require.Equal(t, []board.ListedReport{tt.want}, got, "expected r1 as the list shows it")
		})
	}
}

func TestState_ListedReports_orders_the_reports_in_and_not_in_a_bead_by_number(t *testing.T) {
	t.Parallel()
	first, second := int64(1798192860000), int64(1798192920000)
	s := apply(t, filedReport(1, "r2", "The row is cut", `[]`), filedReport(2, "r10", "The tab is blank", `[]`),
		line(3, "", logline.ActionReviewed, `{"id":"r10","format":"outcome","bead":"dk-7"}`))

	got := s.ListedReports()

	want := []board.ListedReport{
		{ID: "r2", AtMillis: &first, Text: "The row is cut"},
		{ID: "r10", AtMillis: &second, Text: "The tab is blank", Bead: "dk-7"},
	}
	require.Equal(t, want, got, "expected r2 before r10")
}
