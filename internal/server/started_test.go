// Docket starting on a log whose first line is log.started. Which rows are
// read, what is refused and the seqs that run on are rules of internal/log;
// card ids and the refusal texts of cards not held are rules of internal/thread,
// batch ids of internal/session and report ids of internal/report. Here is one
// test for each reply they change.

package server_test

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/server"
)

const closedName = "log-2026-03-10.jsonl"

// row is one line of the closed file, but for its seq.
type row struct{ session, action, data string }

// otherRows is n rows that change nothing on the board.
func otherRows(n int) []row {
	rows := make([]row, n)
	for i := range rows {
		rows[i] = row{"p1", "file.opened", `{"session":"s1","project":"/work/shop","path":"a.go","status":200}`}
	}
	return rows
}

func askRow(card string) row {
	return row{"s1", "asks.posted", `{"project":"/work/shop","source":"story-1","briefing":"b","asks":[{"id":"` + card + `","question":"Which port?","options":["8080","9090"],"recommendation":"r","why":"w","details":[]}]}`}
}

func reportRow(id, words string) row {
	return row{"p1", "report.filed", `{"id":"` + id + `","text":"` + words + `","build":"abc123","attachments":[],"model":{},"messages":[],"scroll":{}}`}
}

// named is the list of rows of the closed file with the seqs.
func named(seqs ...int) string {
	if len(seqs) == 0 {
		return "[]"
	}
	texts := make([]string, len(seqs))
	for i, seq := range seqs {
		texts[i] = strconv.Itoa(seq)
	}
	return `[{"file":"` + closedName + `","seqs":[` + strings.Join(texts, ",") + `]}]`
}

// startedLog writes a closed file of the rows, from seq 1, and beside it the
// log.jsonl that follows it, and returns the latter's path. last holds the
// fields of the last ids given, apply and repeats the rows its first line names,
// and after the lines of log.jsonl after its first.
func startedLog(t *testing.T, rows []row, last, apply, repeats string, after ...row) string {
	t.Helper()
	lineOf := func(seq int, r row) string {
		return fmt.Sprintf(`{"seq":%d,"at":"2026-12-17T10:00:00Z","session":%q,"action":%q,"data":%s}`+"\n", seq, r.session, r.action, r.data)
	}
	var closed strings.Builder
	for i, r := range rows {
		closed.WriteString(lineOf(i+1, r))
	}
	first := row{"", "log.started", fmt.Sprintf(`{"closed":%q,"seq":%d,%s"apply":%s,"repeats":%s}`, closedName, len(rows), last, apply, repeats)}
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, filepath.Join(filepath.Dir(path), closedName), closed.String())
	var current strings.Builder
	for i, r := range append([]row{first}, after...) {
		current.WriteString(lineOf(len(rows)+1+i, r))
	}
	writeFile(t, path, current.String())
	return path
}

func TestServer_an_answer_no_session_has_picked_up_survives_a_restart(t *testing.T) {
	t.Parallel()
	e := start(t, startedLog(t, []row{
		askRow("c12"),
		{"p1", "card.answered", `{"card":"c12","answer":"Port 8080"}`},
		{"p1", "session.sent", `{"session":"s1","batch":"b5"}`},
	}, `"card":"c12","batch":"b5",`, named(1, 2, 3), named()))

	claimed := e.claim("s1")
	got := e.shape(e.getBoard("", ""))

	e.requireJSON(`{"batch":"b5","text":"c12: Port 8080\n"}`, claimed, 200)
	require.Equal(t, sinceBoard{Whole: true, Seq: 5, Sessions: []sinceSession{session("s1")}}, got, "expected no card on the board")
}

func TestServer_a_repeat_from_the_file_before_is_answered_as_the_first_time(t *testing.T) {
	t.Parallel()
	e := start(t, startedLog(t, []row{
		askRow("c12"),
		{"p1", "card.answered", `{"card":"c12","answer":"8080","change":"k1","format":"change"}`},
		{"p1", "session.sent", `{"session":"s1","batch":"b5"}`},
		{"s1", "batch.claimed", `{"batch":"b5"}`},
	}, `"card":"c12","batch":"b5",`, named(), named(2)))
	repeat := changed("k1", answerRequest("c12", "8080"))

	seq := e.changeSeq(repeat)
	again := e.exec(repeat)
	got := e.shape(e.getBoard("", ""))

	require.Equal(t, "2", seq, "expected Docket-Seq of the first reply")
	e.requireJSON(`{}`, again, 200)
	require.Len(t, e.logged(), 1, "expected no line written")
	require.Equal(t, sinceBoard{Whole: true, Seq: 5, Sessions: []sinceSession{}}, got, "expected no card on the board")
}

func TestServer_a_repeat_from_two_files_back_is_refused_as_already_sent(t *testing.T) {
	t.Parallel()
	e := start(t, startedLog(t, otherRows(1), `"card":"c12",`, named(), named()))

	got := e.exec(changed("k1", answerRequest("c12", "8080")))

	e.requireJSON(`{"error":"thread c12 was already sent or withdrawn"}`, got, 409)
	require.Len(t, e.logged(), 1, "expected no line written")
}

func TestServer_card_and_batch_ids_go_on_from_the_closed_file(t *testing.T) {
	t.Parallel()
	e := start(t, startedLog(t, otherRows(1), `"card":"c12","batch":"b5",`, named(), named()))

	posted := e.post("s1", "story-1", "Which port?")
	e.answer("c13", "8080")
	sent := e.send("s1")

	e.requireJSON(`{"ids":["c13"],"url":"`+docketURL+`"}`, posted, 200)
	e.requireJSON(`{"batch":"b6"}`, sent, 200)
}

func TestServer_a_report_not_yet_reviewed_stays_and_a_reviewed_one_goes(t *testing.T) {
	t.Parallel()
	e := start(t, startedLog(t, []row{
		reportRow("r2", "The total is off"),
		reportRow("r3", "The list jumps"),
	}, `"report":"r3",`, named(2), named()))

	kept := e.do("GET", "/api/reports/r3", "p1", "")
	gone := e.do("GET", "/api/reports/r2", "p1", "")
	next := e.fileReport(text("again"), page(pageJSON))

	require.Equal(t, 200, kept.status, "expected r3 to be found, got %s", kept.body)
	require.Equal(t, "The list jumps", decodeFiled(t, kept.body).Text, "expected r3's text")
	e.requireJSON(`{"error":"No report r2"}`, gone, 404)
	e.requireJSON(`{"id":"r4"}`, next, 200)
}

func TestServer_a_page_from_before_the_new_file_gets_the_whole_board(t *testing.T) {
	t.Parallel()
	open := sinceSession{Session: "s1", Cards: []sinceCard{{ID: "c13", Status: "open"}}}
	// Row 30 is named, so the board has a line at seq 30; the first line is 41.
	rows := append(otherRows(28), askRow("c12"), reportRow("r1", "look"))
	rows = append(rows, otherRows(10)...)
	tests := []struct {
		name  string
		after []row
		since string
		want  sinceBoard
	}{
		{"since a named row", nil, "30", sinceBoard{Whole: true, Seq: 42, Sessions: []sinceSession{open}}},
		{"since the last seq of the closed file", nil, "40", sinceBoard{Whole: true, Seq: 42, Sessions: []sinceSession{open}}},
		{"since the first line, the seq at the start", nil, "41", sinceBoard{Whole: true, Seq: 42, Sessions: []sinceSession{open}}},
		{"since a line after the first, read at the start", otherRows(2), "42", sinceBoard{Whole: true, Seq: 44, Sessions: []sinceSession{open}}},
		{"since a line written after the start", nil, "42", sinceBoard{Whole: nil, Seq: 42, Sessions: []sinceSession{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := start(t, startedLog(t, rows, `"card":"c12","report":"r1",`, named(30), named(), tt.after...))
			e.post("s1", "story-1", "Which port?")

			got := e.shape(e.getBoard("?since="+tt.since, ""))

			require.Equal(t, tt.want, got, "expected the board since seq %s", tt.since)
		})
	}
}

func TestBacklog_lists_the_folders_the_first_line_of_the_log_names_that_exist(t *testing.T) {
	t.Parallel()
	b := startBead(t, "")
	shop := b.project("shop", "sh")
	gone := filepath.Join(b.root, "projects", "gone")
	writeFile(t, filepath.Join(b.root, "log.jsonl"), fmt.Sprintf(`{"seq":1,"at":"2026-12-17T10:00:00Z","session":"","action":"log.started",`+
		`"data":{"closed":%q,"seq":0,"apply":[],"repeats":[],"projects":[%q,%q]}}`+"\n", closedName, shop, gone))

	restarted := serveBead(t, b.root, "", nil, bdLimit)

	restarted.awaitBacklog(backlogOf(listedProject(shop)))
}

func TestBoard_logs_no_status_line_for_a_unit_whose_named_status_row_is_unchanged(t *testing.T) {
	t.Parallel()
	sessions, cwd := t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	writeRecord(t, filepath.Join(cwd, ".dispatch/dk-9-x/work-status/dk-9"),
		unitRecord("dk-9", "/p/docket", "standing: working\nstate: running\n"))
	path := startedLog(t, []row{
		{"s-live", "status", `{"unit":"dk-9","project":"/p/docket","standing":"working","state":"running"}`},
	}, "", named(1), named())
	srv, l := startOnLog(t, path, sessions)

	got := boardUnitNames(t, srv)

	require.Equal(t, []string{"dk-9"}, got, "expected the server to scan and list the unit")
	require.Empty(t, statusLines(t, l), "expected no new status line")
}

func TestServer_New_refuses_a_named_row_the_board_refuses_naming_the_file_and_seq(t *testing.T) {
	t.Parallel()
	answerRow := row{"p1", "card.answered", `{"card":"c12","answer":"8080"}`}
	tests := []struct {
		name    string
		apply   string
		repeats string
	}{
		{"an answer to apply with no ask", named(1), named()},
		{"a repeat with no change id", named(), named(1)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := startedLog(t, []row{answerRow}, `"card":"c12",`, tt.apply, tt.repeats)
			l, err := log.Open(path, logline.Turn, func(int, int) {})
			require.NoError(t, err, "expected the log to open")

			_, err = server.New(l, &testClock{}, docketURL, filepath.Join(t.TempDir(), "reports"), pathBd, pathGit, noRex, http.DefaultClient, server.WithBuild(reportBuild))

			require.ErrorContains(t, err, closedName, "expected the error to name the file")
			require.ErrorContains(t, err, "seq 1", "expected the error to name the seq")
		})
	}
}
