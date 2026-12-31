// When docket starts a new log file, and what a restart from the new file
// shows. Which day is a later one is a rule of internal/log, and what the state
// files hold is a rule of the thing each is about; here is one test for each
// thing the server wires. A session's rows, a land and a restart of a session
// are in newfile_sessions_test.go.

package server_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log/projection"
	"docket/internal/server"
)

// headRow is the first line of a file whose earlier files gave the last ids.
func headRow(last string) row {
	return row{"", "log.started", `{"closed":"log-2026-03-09.jsonl","seq":0,` + last + `"apply":[],"repeats":[]}`}
}

func TestServer_the_first_line_written_with_the_board_empty_is_the_last_of_its_file(t *testing.T) {
	t.Parallel()
	rows := append([]row{headRow(`"card":"c11","batch":"b4","report":"r2",`)}, otherRows(33)...)
	rows = append(rows, askRow("c12"),
		row{"p1", "card.answered", `{"card":"c12","answer":"8080"}`},
		row{"p1", "session.sent", `{"session":"s1","batch":"b5"}`},
		row{"s1", "batch.claimed", `{"batch":"b5"}`},
		reportRow("r3", "The list jumps"))
	path := datedLog(t, append(rows, otherRows(1)...)...)
	old := readText(t, path)
	e := startDaily(t, path, heldAt(dayAfter))

	e.trigger()
	actions, opened := e.fileActions(), e.logged()[0]
	e = e.restartDaily()
	posted := e.post("s1", "story-1", "Which port?")
	e.requireOK(e.answer("c13", "8080"))
	sent := e.send("s1")
	filed := e.fileReport(text("again"), page(pageJSON))

	require.Equal(t, []string{"log-2026-03-10.jsonl", "log.jsonl"}, e.logFiles(), "expected FILE closed under its day")
	closed := readText(t, filepath.Join(filepath.Dir(path), closedName))
	require.True(t, strings.HasPrefix(closed, old), "expected the closed file to hold the old lines, byte for byte")
	require.Contains(t, strings.TrimPrefix(closed, old), "session.docket-off", "expected the line after them")
	require.Equal(t, []string{"log.opened"}, actions, "expected nothing but the first line in the new file")
	require.Equal(t, 42, opened.Seq, "expected the seqs to run on")
	require.JSONEq(t, `{}`, string(opened.Data), "expected no state in the first line")
	e.requireJSON(`{"ids":["c13"],"url":"`+docketURL+`"}`, posted, 200)
	e.requireJSON(`{"batch":"b6"}`, sent, 200)
	e.requireJSON(`{"id":"r4"}`, filed, 200)
}

func TestServer_sending_the_last_answer_starts_the_new_file(t *testing.T) {
	t.Parallel()
	rows := append(otherRows(38), askRow("c12"), row{"p1", "card.answered", `{"card":"c12","answer":"Port 8080"}`})
	path := datedLog(t, rows...)
	sessions := t.TempDir()
	runningFile(t, sessions, "s1")
	e := startDaily(t, path, heldAt(dayAfter), server.WithSessionsDir(sessions))

	sent := e.send("s1")

	e.requireJSON(`{"batch":"b1"}`, sent, 200)
	closed := loggedIn(t, filepath.Join(filepath.Dir(path), closedName))
	last := closed[len(closed)-1]
	require.Equal(t, []any{41, "session.sent"}, []any{last.Seq, last.Action}, "expected the closed file to end with the send")
	var data struct {
		Answers []map[string]string `json:"answers"`
	}
	require.NoError(t, json.Unmarshal(last.Data, &data), "expected the data of the send to decode")
	require.Equal(t, []map[string]string{{"card": "c12", "answer": "Port 8080", "reply": "Port 8080"}}, data.Answers, "expected the answers in the line")
	require.Equal(t, []string{"log.opened"}, e.fileActions(), "expected the new file to hold its first line alone")
	require.Equal(t, 42, e.logged()[0].Seq, "expected the seqs to run on")
	require.JSONEq(t, `{}`, string(e.logged()[0].Data), "expected no data in the first line")
}

func TestServer_a_day_of_the_log_ends_at_midnight_in_the_server_s_zone(t *testing.T) {
	t.Parallel()
	zone := time.FixedZone("UTC+2", 2*60*60)
	path := filepath.Join(t.TempDir(), "log.jsonl")
	// Its one line was written on 03-10 in the zone and on 03-09 in UTC.
	writeFile(t, path, `{"seq":1,"at":"2026-03-09T23:00:00Z","session":"other","action":"session.docket-off","data":{}}`+"\n")
	clk := &testClock{}
	e := startDaily(t, path, clk, server.WithDailyLog(zone, projection.Beside(path)))

	// Each line switches another session off, as a repeat writes none.
	clk.hold(time.Date(2026, 3, 10, 21, 59, 59, 0, time.UTC))
	e.requireOK(e.do("POST", "/api/sessions/s1/off", "", `{}`))
	lines, before := e.fileActions(), e.logFiles()
	clk.hold(time.Date(2026, 3, 10, 22, 0, 0, 0, time.UTC))
	e.requireOK(e.do("POST", "/api/sessions/s2/off", "", `{}`))

	require.Len(t, lines, 2, "expected the line a second before midnight to be written")
	require.Equal(t, []string{"log.jsonl"}, before, "expected no file closed a second before midnight in the zone")
	require.Equal(t, []string{"log-2026-03-10.jsonl", "log.jsonl"}, e.logFiles(), "expected FILE closed at midnight, under its day in the zone")
}

// A header may hold bytes that are not text, which the log does not keep.
func TestServer_starts_a_new_file_after_a_change_from_a_page_whose_id_is_not_text(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e := freshDaily(t, server.WithStderr(stderr))
	e.post("s1", "story-1", "Which port?")
	answer := changed("p1:1", answerRequest("c1", "8080"))
	answer.headers["Docket-Page"] = "p\xff"

	got := e.exec(answer)
	e.requireOK(e.send("s1"))
	e.clock.advance(aDayOn)
	e.trigger()

	e.requireJSON(`{}`, got, 200)
	require.Empty(t, stderr.String(), "expected nothing to tell")
	e.requireNewFile()
}

// fiveDays writes a log of 2700 lines from 2026-03-06 to 2026-03-10.
func fiveDays(t *testing.T) string {
	t.Helper()
	var text strings.Builder
	for i, day := range []string{"2026-03-06", "2026-03-07", "2026-03-08", "2026-03-09", "2026-03-10"} {
		text.WriteString(logText(1+540*i, day, otherRows(540)))
	}
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, text.String())
	return path
}

func TestServer_the_log_from_before_daily_files_is_closed_under_its_first_day(t *testing.T) {
	t.Parallel()
	path := fiveDays(t)
	old := readText(t, path)
	e := startDaily(t, path, heldAt(dayAfter))
	atStart := projectionOf(t, filepath.Dir(path))

	e.trigger()
	e.post("s1", "story-1", "Which port?")
	seq := e.logged()[0].Seq
	got := e.restartDaily().statuses()

	require.True(t, strings.HasPrefix(readText(t, filepath.Join(filepath.Dir(path), "log-2026-03-06.jsonl")), old), "expected the closed file to hold the 2700 lines")
	require.Equal(t, 2702, seq, "expected the seq of the new file's first line")
	require.Equal(t, map[string]string{"c1": "open"}, got, "expected the ask on the board after a restart")
	require.Len(t, atStart, 11, "expected the state files written at the first start")
}

func TestServer_goes_on_in_the_same_log_file(t *testing.T) {
	t.Parallel()
	answeredRow := row{"p1", "card.answered", `{"card":"c1","answer":"8080"}`}
	tests := []struct {
		name  string
		rows  []row
		start func(t *testing.T, path string) *env
	}{
		{"while a card is open", []row{askRow("c1")}, func(t *testing.T, path string) *env {
			t.Helper()
			return onTheDayAfter(t, path)
		}},
		{"while a card is parked", []row{askRow("c1"), {"p1", "card.later", `{"card":"c1"}`}}, func(t *testing.T, path string) *env {
			t.Helper()
			return onTheDayAfter(t, path)
		}},
		{"while a card is answered and not sent", []row{askRow("c1"), answeredRow}, func(t *testing.T, path string) *env {
			t.Helper()
			return onTheDayAfter(t, path)
		}},
		{"on the day of its first line", otherRows(1), func(t *testing.T, path string) *env {
			t.Helper()
			return startDaily(t, path, heldAt(time.Date(2026, 3, 10, 23, 59, 59, 0, time.UTC)))
		}},
		{"with no daily log asked for", otherRows(1), func(t *testing.T, path string) *env {
			t.Helper()
			return start(t, path)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := tt.start(t, datedLog(t, tt.rows...))

			e.trigger()

			require.Equal(t, []string{"log.jsonl"}, e.logFiles(), "expected no file closed")
		})
	}
}

func onTheDayAfter(t *testing.T, path string) *env {
	t.Helper()
	return startDaily(t, path, heldAt(dayAfter))
}

func TestServer_an_answer_not_picked_up_is_handed_out_after_a_new_file_and_a_restart(t *testing.T) {
	t.Parallel()
	e := freshDaily(t)
	e.post("s1", "story-1", "Which port?")
	e.requireJSON(`{}`, e.answer("c1", "Port 8080"), 200)
	e.requireJSON(`{"batch":"b1"}`, e.send("s1"), 200)
	e.startNewFile()
	e = e.restartDaily()

	claimed := e.claim("s1")
	got := e.shape(e.getBoard("", ""))

	e.requireJSON(`{"batch":"b1","text":"c1: Port 8080\n"}`, claimed, 200)
	require.Equal(t, []sinceSession{session("s1")}, got.Sessions, "expected no card on the board")
}

func TestServer_an_answer_beside_a_withdrawal_across_two_asks_and_an_undo_is_handed_out_after_a_restart(t *testing.T) {
	t.Parallel()
	e := freshDaily(t)
	e.ask("s1", "story-1", "Which port?", "Which host?")
	e.ask("s1", "story-1", "Which name?", "Which disk?")
	e.requireJSON(`{"withdrawn":["c1","c3"]}`, e.withdraw("s1", `["c1","c3"]`), 200)
	e.requireOK(e.answer("c4", "ssd"))
	e.requireOK(e.send("s1"))
	e.requireOK(e.claim("s1"))
	e.requireOK(e.answer("c2", "Port 8080"))
	e.requireOK(e.answer("c2", "Port 9090"))
	e.requireOK(e.undo())
	e.requireOK(e.send("s1"))
	e.startNewFile()
	e = e.restartDaily()

	claimed := e.claim("s1")
	got := e.shape(e.getBoard("", ""))
	again := e.claim("s1")

	e.requireJSON(`{"batch":"b2","text":"c2: Port 8080\n"}`, claimed, 200)
	require.Equal(t, []sinceSession{session("s1")}, got.Sessions, "expected no card on the board")
	require.Equal(t, 204, again.status, "expected nothing more to claim, got %s", again.body)
}

func TestServer_after_a_new_file_a_restart_keeps_the_reports_not_reviewed(t *testing.T) {
	t.Parallel()
	attached := row{"p1", "report.filed", `{"id":"r3","text":"The list jumps","build":"abc123","attachments":["reviewed"],"model":{},"messages":[],"scroll":{}}`}
	path := datedLog(t, reportRow("r1", "The total is off"), reportRow("r2", "The row is cut"), attached, reportRow("r4", "The tab is blank"))
	reports := filepath.Join(filepath.Dir(path), "reports")
	require.NoError(t, os.MkdirAll(filepath.Join(reports, "r1"), 0o700), "setup: make r1's folder")
	require.NoError(t, os.MkdirAll(filepath.Join(reports, "r3"), 0o700), "setup: make r3's folder")
	writeFile(t, filepath.Join(reports, "r1", "reviewed"), "dk-7\n")
	writeFile(t, filepath.Join(reports, "r3", "reviewed"), "an attachment of that name")
	// r4's folder cannot be looked into.
	writeFile(t, filepath.Join(reports, "r4"), "")
	e := onTheDayAfter(t, path)
	e.trigger()
	e.requireNewFile()
	e = e.restartDaily()

	got := e.reportStatuses("r1", "r2", "r3", "r4")

	require.Equal(t, []int{404, 200, 200, 200}, got, "expected r1 alone to be gone")
}

// reportStatuses is the status each report is answered with.
func (e *env) reportStatuses(ids ...string) []int {
	e.t.Helper()
	statuses := []int{}
	for _, id := range ids {
		statuses = append(statuses, e.do("GET", "/api/reports/"+id, "p1", "").status)
	}
	return statuses
}

// blockedRecord is the fields of a unit that waits on the owner.
const blockedRecord = "standing: blocked\nstate: waiting on the human\nwaiting on: human\nwhy: 1 question\n"

// workFolders is a sessions folder with the live session s-live, its working
// folder, and the path of its record of unit dk-1 there.
func workFolders(t *testing.T) (sessions, cwd, record string) {
	t.Helper()
	sessions, cwd = t.TempDir(), t.TempDir()
	liveSession(t, sessions, cwd)
	return sessions, cwd, filepath.Join(cwd, ".dispatch/a/work-status/dk-1")
}

type unitStanding struct {
	Unit     string `json:"unit"`
	Standing string `json:"standing"`
}

// units is the units of the board.
func (e *env) units() []unitStanding {
	e.t.Helper()
	got := e.board()
	var b struct {
		Units []unitStanding `json:"units"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &b), "expected a JSON board, got %d %q", got.status, got.body)
	return b.Units
}

// statusesLogged is "<unit> <standing>" of each status line of FILE.
func (e *env) statusesLogged() []string {
	e.t.Helper()
	return standings(e.t, e.logged())
}

// standings is "<unit> <standing>" of each status row.
func standings(t *testing.T, rows []logged) []string {
	t.Helper()
	got := []string{}
	for _, r := range rows {
		if r.Action != "status" {
			continue
		}
		var data unitStanding
		require.NoError(t, json.Unmarshal(r.Data, &data), "expected the status data to decode")
		got = append(got, data.Unit+" "+data.Standing)
	}
	return got
}

func TestServer_after_a_new_file_a_restart_keeps_the_latest_status_of_work_still_going_on(t *testing.T) {
	t.Parallel()
	sessions, cwd, record := workFolders(t)
	writeRecord(t, record, unitRecord("dk-1", cwd, "standing: working\n"))
	writeRecord(t, filepath.Join(cwd, ".dispatch/b/work-status/dk-2"), unitRecord("dk-2", cwd, "standing: landed\n"))
	e := freshDaily(t, server.WithSessionsDir(sessions))
	e.units()
	writeRecord(t, record, unitRecord("dk-1", cwd, blockedRecord))
	e.clock.advance(pastScanAge)
	e.units()
	e.startNewFile()
	require.NoError(t, os.Remove(filepath.Join(sessions, strconv.Itoa(os.Getpid())+".json")), "setup: remove the session file")
	e = e.restartDaily(server.WithSessionsDir(sessions))

	got := e.units()

	require.Equal(t, []unitStanding{{"dk-1", "blocked"}}, got, "expected dk-1 as blocked")
	require.Empty(t, e.statusesLogged(), "expected no status line in the new file")
}

func TestServer_a_docket_that_has_not_scanned_looks_for_units_before_it_starts_a_new_file(t *testing.T) {
	t.Parallel()
	sessions, cwd, record := workFolders(t)
	// The unit has changed since docket last logged it.
	writeRecord(t, record, unitRecord("dk-1", cwd, blockedRecord))
	path := datedLog(t, row{"s-live", "status", `{"unit":"dk-1","project":"` + cwd + `","standing":"working"}`})
	e := startDaily(t, path, heldAt(dayAfter), server.WithSessionsDir(sessions))

	e.trigger()
	atFirst := e.fileActions()
	e.units()

	require.NotContains(t, atFirst, "unit.left", "expected the unit found")
	require.NotContains(t, atFirst, "status", "expected the look for the new file to log no status")
	require.Equal(t, []string{"dk-1 blocked"}, e.statusesLogged(), "expected the next board request to log the change")
}

func TestServer_a_unit_no_look_finds_as_the_file_starts_is_logged_anew_when_found_again(t *testing.T) {
	t.Parallel()
	sessions, cwd, record := workFolders(t)
	text := unitRecord("dk-1", cwd, "standing: working\n")
	writeRecord(t, record, text)
	e := freshDaily(t, server.WithSessionsDir(sessions))
	e.units()
	require.NoError(t, os.Remove(record), "setup: remove the record")
	e.clock.advance(pastScanAge)
	e.units()
	e.startNewFile()
	writeRecord(t, record, text)

	e.clock.advance(pastScanAge)
	e.units()

	require.Equal(t, []string{"dk-1 working"}, e.statusesLogged(), "expected the status to be logged in the new file")
}

func TestServer_a_new_file_keeps_the_folders_of_the_scanned_units(t *testing.T) {
	t.Parallel()
	sessions, cwd, record := workFolders(t)
	writeRecord(t, record, unitRecord("dk-1", cwd, "standing: working\n"))
	// Its record does not lie under the project it claims.
	writeRecord(t, filepath.Join(cwd, ".dispatch/b/work-status/dk-2"), unitRecord("dk-2", "/p/elsewhere", "standing: working\n"))
	e := freshDaily(t, server.WithSessionsDir(sessions))
	e.post("s1", "story-1", "Which port?")
	e.requireOK(e.answer("c1", "8080"))
	e.requireOK(e.send("s1"))
	e.units()

	e.startNewFile()

	known := slices.DeleteFunc(e.logged(), func(l logged) bool { return l.Action != "project.known" })
	require.Len(t, known, 1, "expected one folder, as s1's is kept already")
	require.JSONEq(t, mustJSONString(map[string]string{"dir": cwd}), string(known[0].Data), "expected the folder of dk-1")
}

// afterANewFile is what a page finds: the docket that started the file, or one
// restarted since.
var afterANewFile = []struct {
	name  string
	after func(e *env) *env
}{
	{"of the docket that started the file", func(e *env) *env { return e }},
	{"after a restart", func(e *env) *env { return e.restartDaily() }},
}

func TestServer_a_page_open_since_before_the_new_file_drops_the_cards_that_are_gone(t *testing.T) {
	t.Parallel()
	for _, tt := range afterANewFile {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := freshDaily(t)
			e.post("s1", "story-1", "Which port?")
			e.given(changed("k1", answerRequest("c1", "8080")))
			e.requireOK(e.send("s1"))
			e.requireOK(e.claim("s1"))
			e.startNewFile()
			e = tt.after(e)

			got := e.shape(e.getBoard("?since=2", ""))

			require.Equal(t, sinceBoard{Whole: true, Seq: 6, Sessions: []sinceSession{session("s1")}}, got, "expected the whole board, without c1")
		})
	}
}

func TestServer_a_page_at_the_last_seq_of_a_new_file_gets_the_changes_alone(t *testing.T) {
	t.Parallel()
	for _, tt := range afterANewFile {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _ := answeredAndPickedUp(t)
			e.startNewFile()
			held := e.getBoard("", "")
			e = tt.after(e)

			idle := e.getBoard("?since=6", held.etag)
			e.post("s1", "story-1", "Which port?")
			later := e.getBoard("?since=6", held.etag)

			require.Equal(t, 304, idle.status, "expected 304 while nothing changes, got %s", idle.body)
			added := session("s1", sinceCard{ID: "c2", Status: "open"})
			require.Equal(t, sinceBoard{Seq: 7, Sessions: []sinceSession{added}}, e.shape(later), "expected the change alone")
		})
	}
}

func TestBacklog_after_a_new_file_and_a_restart_lists_the_folder_of_a_session_that_left(t *testing.T) {
	t.Parallel()
	root := standInBdRoot(t)
	path := filepath.Join(root, "log.jsonl")
	shop := filepath.Join(root, "projects", "shop")
	writeFile(t, path, logText(1, "2026-03-10", []row{
		{"s1", "asks.posted", `{"project":"` + shop + `","source":"story-1","briefing":"b","asks":[{"id":"c1","question":"Which port?","options":["8080","9090"],"recommendation":"r","why":"w","details":[]}]}`},
		{"s1", "cards.withdrawn", `{"cards":["c1"]}`},
	}))
	// Its files tell that no session runs.
	sessions := t.TempDir()
	b := serveBeadWith(t, root, sessions, nil, bdLimit, []server.Option{daily(path)})
	b.project("shop", "sh")
	b.requireOK(b.do("POST", "/api/sessions/s2/off", "", `{}`))
	left := loggedIn(t, path)

	restarted := serveBeadWith(t, root, sessions, nil, bdLimit, []server.Option{daily(path)})

	require.Contains(t, actionsLogged(left), "session.left", "expected s1 to have left")
	// With no units scan yet, the reply leaves holding out.
	restarted.awaitBacklog(fmt.Sprintf(`{"projects":[%s],"reportBeads":[]}`, listedProject(shop)))
}

func dailyNotifying(path string) func(*notifySetup) {
	return func(s *notifySetup) { s.opts = append(s.opts, daily(path)) }
}

func TestServer_notifications_go_on_after_a_new_file_without_a_new_sign_up(t *testing.T) {
	t.Parallel()
	p := newPushService(t)
	clk := &testClock{}
	path := filepath.Join(t.TempDir(), "log.jsonl")
	e := startNotifying(t, path, p, withClock(clk), dailyNotifying(path))
	on, off := p.device(t, "on"), p.device(t, "off")
	e.turnOn("p1:1", on)
	e.turnOn("p1:2", off)
	e.requireJSON(`{}`, e.exec(offRequest("p1:3", off)), 200)
	key := e.notifications().Key
	clk.advance(aDayOn)
	e.trigger()
	actions := e.fileActions()
	e = e.restartNotifying(p, withClock(clk), dailyNotifying(path))

	e.ask("s1", "story-1", "Which port?")

	signedClaims(t, p.messages(t, on)[on.path], key)
	require.Equal(t, []string{"log.opened"}, actions, "expected no copy of the key or of a device in the new file")
}

func TestServer_a_signing_key_logged_as_docket_starts_after_midnight_ends_the_old_file(t *testing.T) {
	t.Parallel()
	path := datedLog(t, otherRows(1)...)

	e := startNotifying(t, path, newPushService(t), withClock(heldAt(dayAfter)), dailyNotifying(path))

	require.Equal(t, []string{"log.opened"}, e.fileActions(), "expected a new file after the key")
}

// answeredAndPickedUp is a docket where the answer to c1, sent with the change
// id k1 and returned here, was taken, sent and picked up.
func answeredAndPickedUp(t *testing.T) (*env, request) {
	t.Helper()
	e := freshDaily(t)
	e.post("s1", "story-1", "Which port?")
	answer := changed("k1", answerRequest("c1", "8080"))
	e.given(answer)
	e.requireOK(e.send("s1"))
	e.requireOK(e.claim("s1"))
	return e, answer
}

func TestServer_a_repeat_after_a_new_file_is_answered_as_the_first_time(t *testing.T) {
	t.Parallel()
	for _, tt := range afterANewFile {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, answer := answeredAndPickedUp(t)
			e.startNewFile()
			e = tt.after(e)
			lines := e.logged()

			seq := e.changeSeq(answer)
			again := e.exec(answer)

			require.Equal(t, "2", seq, "expected Docket-Seq of the first reply")
			e.requireJSON(`{}`, again, 200)
			require.Equal(t, lines, e.logged(), "expected no line written")
		})
	}
}

func TestServer_a_repeat_from_two_new_files_back_is_refused_after_a_restart(t *testing.T) {
	t.Parallel()
	e, answer := answeredAndPickedUp(t)
	e.startNewFile()
	e.startNewFile()
	e = e.restartDaily()
	lines := e.logged()

	got := e.exec(answer)

	e.requireJSON(`{"error":"thread c1 was already sent or withdrawn"}`, got, 409)
	require.Equal(t, lines, e.logged(), "expected no line written")
}

// committedPage is the page part of a report that names its page's commit.
const committedPage = `{"model":{},"messages":[],"scroll":{},"commit":"abc123"}`

func TestServer_after_a_new_file_a_restart_serves_reports_that_name_their_pages_commit_as_before(t *testing.T) {
	t.Parallel()
	e := freshDaily(t)
	e.requireJSON(`{"id":"r1"}`, e.exec(changed("p1:r1", multipartReport(t, text("cards jump"), page(committedPage)))), 200)
	e.requireJSON(`{"id":"r2"}`, e.fileReport(text("tab is blank"), page(committedPage)), 200)
	before := []reply{e.do("GET", "/api/reports/r1", "p1", ""), e.do("GET", "/api/reports/r2", "p1", "")}
	e.startNewFile()

	e = e.restartDaily()
	got := []reply{e.do("GET", "/api/reports/r1", "p1", ""), e.do("GET", "/api/reports/r2", "p1", "")}

	require.Contains(t, before[0].body, `"pageCommit":"abc123"`, "expected r1 served with its page's commit")
	require.Contains(t, before[1].body, `"pageCommit":"abc123"`, "expected r2 served with its page's commit")
	e.requireJSON(before[0].body, got[0], 200)
	e.requireJSON(before[1].body, got[1], 200)
}

// startNewFiles starts that many new files, one after another.
func (e *env) startNewFiles(n int) {
	e.t.Helper()
	for range n {
		e.startNewFile()
	}
}

func TestServer_a_resent_report_after_new_files_is_answered_as_the_first_time(t *testing.T) {
	t.Parallel()
	open := func(*env) {}
	reviewed := func(e *env) { writeFile(e.t, filepath.Join(e.reports, "r1", "reviewed"), "dk-7\n") }
	tests := []struct {
		name     string
		review   func(e *env)
		newFiles int
	}{
		{"not reviewed, after one new file", open, 1},
		{"not reviewed, after two new files", open, 2},
		{"reviewed, after one new file", reviewed, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := freshDaily(t)
			report := changed("p1:r1", multipartReport(t, text("cards jump"), page(committedPage)))
			e.given(report)
			tt.review(e)
			e.startNewFiles(tt.newFiles)
			e = e.restartDaily()
			lines := e.logged()

			seq := e.changeSeq(report)
			again := e.exec(report)

			require.Equal(t, "1", seq, "expected Docket-Seq of the first reply")
			e.requireJSON(`{"id":"r1"}`, again, 200)
			require.Equal(t, lines, e.logged(), "expected no line written")
		})
	}
}

func TestServer_after_a_new_file_a_restart_refuses_to_withdraw_a_card_picked_up_with_its_answer(t *testing.T) {
	t.Parallel()
	e, _ := answeredAndPickedUp(t)
	e.startNewFile()
	e = e.restartDaily()

	got := e.withdraw("s1", `["c1"]`)

	e.requireJSON(`{"error":"thread c1 was already answered: a"}`, got, 409)
}

func TestServer_after_a_new_file_a_restart_refuses_to_withdraw_a_card_not_picked_up_with_its_answer(t *testing.T) {
	t.Parallel()
	e := freshDaily(t)
	e.post("s1", "story-1", "Which port?")
	e.requireOK(e.answer("c1", "Port 8080"))
	e.requireOK(e.send("s1"))
	e.startNewFile()
	e = e.restartDaily()

	got := e.withdraw("s1", `["c1"]`)
	claimed := e.claim("s1")

	e.requireJSON(`{"error":"thread c1 was already answered: Port 8080"}`, got, 409)
	e.requireJSON(`{"batch":"b1","text":"c1: Port 8080\n"}`, claimed, 200)
}

func TestServer_after_a_new_file_a_restart_refuses_to_withdraw_a_withdrawn_card_as_such(t *testing.T) {
	t.Parallel()
	e := freshDaily(t)
	e.post("s1", "story-1", "Which port?")
	e.requireOK(e.withdraw("s1", `["c1"]`))
	e.startNewFile()
	e = e.restartDaily()

	got := e.withdraw("s1", `["c1"]`)

	e.requireJSON(`{"error":"thread c1 was already withdrawn"}`, got, 409)
}

// everyRow is a log that uses every action and leaves no card unsettled. s1 and
// s2 are sessions docket did not start; s2's answer is not picked up. The others
// run in tabs docket started: s3's land was called off and the next one failed;
// s4 landed and the page closed it; s5's restart failed; s6 was replaced by s7;
// s9 is landing and could not be asked for its hand-off; s11 and s13 have landed
// and their tabs are open. s8 is removed. s14 is a session docket did not start,
// idle with its message and its prompt in different rows, and has a message not
// picked up. s2 and s14 have names.
func everyRow() []row {
	of := func(session, action string) row { return row{session, action, `{}`} }
	state := func(session, data string) row { return row{session, "session.state", data} }
	tab := func(by, tabLabel string) row {
		return row{by, "session.started", `{"token":"` + tabLabel + `","window":"window:w1","project":"shop","dir":"/work/shop","mode":"auto","prompt":"Build it"}`}
	}
	linked := func(session, tabLabel string) row {
		return row{session, "session.linked", `{"tab":"` + tabLabel + `"}`}
	}
	// typed is a session in a tab of its own with "land the plane" typed into it.
	typed := func(session, tabLabel string) []row {
		return []row{tab("p1", tabLabel), linked(session, tabLabel), of(session, "land.requested"), of(session, "land.typed")}
	}
	complete := func(session, handOff string) row {
		return row{session, "handoff.complete", `{"handoff":"` + handOff + `"}`}
	}
	ask := func(session, card string) row {
		r := askRow(card)
		r.session = session
		return r
	}
	return slices.Concat([]row{
		headRow(""),
		{"docket", "notifications.keys", `{"private":"abc"}`},
		{"p1", "notifications.on", `{"host":"docket","endpoint":"https://push.example/a","p256dh":"p","auth":"a"}`},
		{"p1", "notifications.off", `{"endpoint":"https://push.example/a"}`},
		{"docket", "notifications.forgotten", `{"endpoint":"https://push.example/a"}`},

		ask("s1", "c1"),
		{"p1", "card.later", `{"card":"c1"}`},
		{"p1", "card.undone", `{"card":"c1"}`},
		{"p1", "card.answered", `{"card":"c1","answer":"8080"}`},
		{"p1", "session.sent", `{"session":"s1","batch":"b1"}`},
		{"s1", "batch.claimed", `{"batch":"b1"}`},
		state("s1", `{"status":"busy","lastMessage":"Running","project":"/work/shop"}`),
		ask("s1", "c2"),
		{"s1", "cards.withdrawn", `{"cards":["c2"]}`},

		ask("s2", "c3"),
		{"p1", "card.answered", `{"card":"c3","answer":"9090"}`},
		{"p1", "session.sent", `{"session":"s2","batch":"b2"}`},
		of("s2", "session.ended"),
		{"s2", "session.named", `{"name":"Fix fonts"}`},

		state("s14", `{"status":"busy","lastMessage":"Done","lastPrompt":"Make it red","project":"/work/shop"}`),
		state("s14", `{"status":"idle","sameMessage":true,"lastPrompt":"Make it blue","project":"/work/shop"}`),
		{"s14", "session.named", `{"name":"Fix colours"}`},
		{"p1", "session.messaged", `{"session":"s14","batch":"b3","text":"Continue"}`},
		{"p1", "session.renamed", `{"change":"p1:7","session":"s14","name":"Dark theme"}`},
		{"s14", "session.rename-settled", `{"change":"p1:7"}`},
	}, typed("s3", "dk-3"), []row{
		ask("s3", "c4"),
		{"s3", "land.called-off", `{"card":"c4"}`},
		{"s3", "cards.withdrawn", `{"cards":["c4"]}`},
		of("s3", "land.requested"),
		of("s3", "land.failed"),
		of("s3", "session.docket-off"),
		state("s3", `{"status":"waiting","waitingFor":"permission prompt","lastMessage":"May I?","project":"/work/shop"}`),
	}, typed("s4", "dk-4"), []row{
		complete("s4", ""),
		{"p1", "session.closed", `{"session":"s4","window":"window:w1"}`},
		of("s4", "session.ended"),
	}, typed("s5", "dk-5"), []row{
		complete("s5", "go on"),
		{"s5", "restart.opening", `{"tab":"dk-55"}`},
		{"s5", "restart.failed", `{"error":"no tab"}`},
	}, typed("s6", "dk-6"), []row{
		complete("s6", "go on"),
		{"s6", "restart.opening", `{"tab":"dk-7"}`},
		tab("s6", "dk-7"),
		{"s6", "session.closed", `{"window":"window:w1"}`},
		{"s6", "session.replaced", `{"tab":"dk-7"}`},
		of("s6", "session.ended"),
		linked("s7", "dk-7"),

		ask("s8", "c5"),
		{"p1", "session.removed", `{"session":"s8"}`},
	}, typed("s9", "dk-9"), []row{
		{"s9", "handoff.pasted", `{"block":"block:b1"}`},
		of("s9", "handoff.asked-again"),
		{"s9", "handoff.ask-failed", `{"error":"no tab"}`},
	}, typed("s11", "dk-11"), []row{
		complete("s11", ""),
	}, typed("s13", "dk-13"), []row{
		complete("s13", ""),
		{"s13", "session.close-failed", `{"error":"rex could not close the tab: no server running"}`},
	}, typed("s15", "dk-15"), []row{
		complete("s15", ""),
		{"s15", "session.close-left", `{}`},

		reportRow("r1", "look"),
		reportRow("r2", "The row is cut"),
		{"", "report.reviewed", `{"id":"r2","bead":"dk-abc1"}`},
		{"", "report.closed", `{"id":"r2","bead":"dk-abc1"}`},
		{"", "report.recovered", `{"id":"r9","bead":"dk-abc2"}`},
		{"", "reports.recovered", `{}`},
		{"docket", "status", `{"unit":"dk-1","project":"/work/shop","standing":"working"}`},
		{"p1", "file.opened", `{"session":"s1","project":"/work/shop","path":"a.go","status":200}`},
		{"p1", "bead.prioritized", `{"id":"al-1","project":"/work/shop","priority":0,"change":"p1:5"}`},
		{"p1", "scheduler.switched", `{"on":true}`},
		{"p1", "scheduler.slots", `{"slots":3}`},
		{"scheduler", "scheduler.started", `{"epic":"al-9","title":"A story","project":"/work/shop","token":"dk-30","window":"window:w1","session":"s13"}`},
		{"scheduler", "scheduler.pasted", `{"epic":"al-9","block":"block:b1","text":"continue"}`},
		{"scheduler", "scheduler.nudged", `{"epic":"al-9","token":"dk-30"}`},
		{"scheduler", "scheduler.ended", `{"epic":"al-9","why":"tab gone"}`},
		{"scheduler", "scheduler.defined", `{"epic":"al-9"}`},
		{"s1", "feed.posted", `{"id":"f1","project":"/work/shop","name":"","title":"Landed shop-12 on main","text":"All green."}`},
		{"s2", "feed.posted", `{"id":"f2","project":"/work/shop","name":"Fix fonts","title":"Landed shop-13 on main","text":"All green."}`},
		{"p1", "feed.read", `{"id":"f1"}`},
		{"s2", "feed.noted", `{"event":"tab-open","id":"f3","project":"/work/shop","name":"Fix fonts","title":"The tab of Fix fonts is still open","text":"The session is done."}`},
		{"s2", "feed.settled", `{"id":"f3"}`},
		{"s1", "merge.requested", `{"project":"/work/shop","branch":"fonts","commit":"1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b"}`},
		{"s1", "merge.landed", `{"project":"/work/shop","branch":"fonts","commit":"1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b","tests":1}`},
		{"s1", "merge.finished", `{"project":"/work/shop","branch":"fonts","push":"none","batch":"b99","text":"fonts landed"}`},
		{"s1", "merge.requested", `{"project":"/work/shop","branch":"menu","commit":"1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b"}`},
		{"s1", "merge.returned", `{"project":"/work/shop","branch":"menu","outcome":"gone","batch":"b100","text":"menu is gone"}`},
		{"", "bead.cost", `{"project":"/work/shop","bead":"al-1","title":"Count","type":"task","closedAt":"2026-03-09T10:00:00Z","deliveryMinutes":null,"workingMinutes":3,"models":{},"roles":[]}`},
		{"", "transcripts.cost", `{"project":"/work/shop","transcripts":[{"id":"s1","session":"s1","bead":"","role":"main","description":"","startedAt":"2026-03-09T10:00:00Z","endedAt":"2026-03-09T10:00:00Z","turns":1,"workingMinutes":0,"size":1,"days":[]}]}`},
	})
}

// actionConstant is the declaration of an action of a log line.
var actionConstant = regexp.MustCompile(`(?m)^(?:const|\s)\s*Action\w+\s*=\s*"([^"]+)"`)

// requireEveryAction requires the rows to use each action docket logs or an
// earlier docket logged: each Action constant of internal/logline and
// internal/log.
// The lines docket writes only as it starts a new file are not asked for: the
// log is of one file, and internal/things takes each of them.
func requireEveryAction(t *testing.T, rows []row) {
	t.Helper()
	var logged []string
	used := []string{"log.opened", "report.reviewed", "session.left", "unit.left", "project.known", "scheduler.left"}
	for _, pattern := range []string{"../logline/*.go", "../log/*.go"} {
		files, err := filepath.Glob(pattern)
		require.NoError(t, err, "expected to list %s", pattern)
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			for _, found := range actionConstant.FindAllStringSubmatch(readText(t, path), -1) {
				logged = append(logged, found[1])
			}
		}
	}
	for _, r := range rows {
		used = append(used, r.action)
	}
	require.NotEmpty(t, logged, "expected to find the Action constants")
	require.Subset(t, used, logged, "expected the run to use every action")
}

// visible is the board as a page first loads it, without the sessions named.
func (e *env) visible(without ...string) map[string]any {
	e.t.Helper()
	got := e.do("GET", "/api/snapshot", "", "")
	require.Equal(e.t, 200, got.status, "expected a board, got %s", got.body)
	b := decodeMap(e.t, got.body)
	sessions, ok := b["sessions"].([]any)
	require.True(e.t, ok, "expected the board to list sessions, got %s", got.body)
	b["sessions"] = slices.DeleteFunc(sessions, func(s any) bool {
		stack, _ := s.(map[string]any)
		id, _ := stack["session"].(string)
		return slices.Contains(without, id)
	})
	return b
}

func TestServer_after_every_action_a_new_file_and_a_restart_show_the_board_as_before(t *testing.T) {
	t.Parallel()
	rows := everyRow()
	requireEveryAction(t, rows)
	sessions := t.TempDir()
	runningFiles(t, sessions, "s3", "s5", "s7", "s11", "s13", "s14")
	e, _ := startLand(t, dailyRex(sessions), func(s *rexSetup) {
		writeFile(t, filepath.Join(filepath.Dir(s.home), "log.jsonl"), logText(1, "2026-03-10", rows))
	})
	// window:w1, the window of every tab of the rows.
	e.standIn("windows", "shop\n")
	e.startNewFile()

	e.requireOK(e.state("s3", `{"status":"waiting","waitingFor":"input needed","lastMessage":"May I?","project":"/work/shop"}`))
	e.requireOK(e.reportIn("s10", "dk-5"))
	e.landed("s7")
	e.requireNotLanded("Already landing.", e.land("s9"))
	e.requireOK(e.close("p1:21", "s11"))
	e.requireNotClosed("s5 has not landed", e.close("p1:22", "s5"))
	e.removed("p1:23", "s11")
	e.ask("s12", "story-12", "Which port?", "Which host?", "Which name?")
	e.requireOK(e.answer("c6", "8080"))
	e.requireOK(e.send("s12"))
	e.requireOK(e.claim("s12"))
	e.requireOK(e.answer("c7", "8080"))
	e.requireOK(e.undo())
	e.requireOK(e.later("c7"))
	e.requireOK(e.withdraw("s12", `["c8"]`))
	want, report := e.visible(), e.do("GET", "/api/reports/r1", "p1", "")
	e.restarted()

	got := e.visible()

	require.Equal(t, want, got, "expected the board of the restarted docket to be the running one's")
	e.requireJSON(report.body, e.do("GET", "/api/reports/r1", "p1", ""), report.status)
	e.requireJSON(`{"batch":"b2","text":"c3: b\n"}`, e.claim("s2"), 200)
	e.requireJSON(`{"batch":"b3","text":"Continue","kind":"message"}`, e.claim("s14"), 200)
}
