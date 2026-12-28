// The reports not closed, on GET /api/board and GET /api/backlog. The black-box
// case of this story, the list opened from the page, is in
// e2e/reports/list.spec.ts, and how a report's line reads is in
// internal/report. Here each rule of the server is one test: what each content
// of the file "reviewed" does, and how much of it is read; a bd show answer
// that is not of the bead asked for; what stderr says of a bead bd could not
// read; a log with old and new lines; what the backlog
// says of each bead; a lookup still running; a bead that closed, with the
// server's lock held, and staying closed where the older reports had nothing to
// go through at first; the limit on bd runs; the older reports, going on after a
// stop, with nothing to do, and what they wait for; and Close with a bd show
// running. The stand-in bd is in beads_test.go.

package server_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/server"
)

// field is the member of the JSON reply, as JSON.
func (e *env) field(name string, got reply) string {
	e.t.Helper()
	require.Equal(e.t, 200, got.status, "expected a reply holding %s, got %s", name, got.body)
	var members map[string]json.RawMessage
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &members), "expected JSON, got %q", got.body)
	require.Contains(e.t, members, name, "expected the reply to hold %s", name)
	return string(members[name])
}

func (e *env) listedReports() string {
	e.t.Helper()
	return e.field("reports", e.board())
}

func (b *beadEnv) reportBeads() string {
	b.t.Helper()
	return b.field("reportBeads", b.backlog())
}

// dataOf is the data of each line of FILE with the action, sorted, as a JSON
// list.
func (e *env) dataOf(action string) string {
	e.t.Helper()
	data := []string{}
	for _, l := range e.lines(action) {
		data = append(data, string(l.Data))
	}
	slices.Sort(data)
	return "[" + strings.Join(data, ",") + "]"
}

// recoveryActions is the action of each line of FILE about the older reports.
func (e *env) recoveryActions() []string {
	e.t.Helper()
	return slices.DeleteFunc(e.fileActions(), func(action string) bool { return !strings.HasSuffix(action, ".recovered") })
}

func (e *env) awaitLines(action string, n int) {
	e.t.Helper()
	awaitCount(e.t, n, action+" lines", func() (int, error) {
		raw, err := os.ReadFile(e.path)
		return strings.Count(string(raw), `"action":"`+action+`"`), err
	})
}

// neverMoreLines watches FILE and fails once it holds more than n lines whose
// action contains the text.
func (e *env) neverMoreLines(text string, n int) {
	e.t.Helper()
	require.Never(e.t, func() bool {
		raw, err := os.ReadFile(e.path)
		return err != nil || strings.Count(string(raw), text+`","data"`) > n
	}, 300*time.Millisecond, 20*time.Millisecond, "expected no more than %d %s lines", n, text)
}

func (e *env) reviewedFile(report, content string) {
	e.t.Helper()
	folder := filepath.Join(filepath.Dir(e.path), "reports", report)
	require.NoError(e.t, os.MkdirAll(folder, 0o700), "setup: make the folder of %s", report)
	writeFile(e.t, filepath.Join(folder, "reviewed"), content)
}

// reviewedFiles writes the file "reviewed" of each report.
func (e *env) reviewedFiles(byReport map[string]string) {
	e.t.Helper()
	for report, content := range byReport {
		e.reviewedFile(report, content)
	}
}

// shotRow is a report filed with one attachment.
func shotRow(id, words string) row {
	return row{"p1", "report.filed", `{"id":"` + id + `","text":"` + words + `","build":"abc123","attachments":["shot.png"],"model":{},"messages":[],"scroll":{}}`}
}

// seenReviewed is the line of a report reviewed, from before it named the bead.
func seenReviewed(id string) row {
	return row{"", "report.reviewed", `{"id":"` + id + `"}`}
}

func wentInto(id, bead string) row {
	return row{"", "report.reviewed", `{"id":"` + id + `","format":"outcome","bead":"` + bead + `"}`}
}

// inBead is a report filed and gone into the bead.
func inBead(id, bead string) []row {
	return []row{reportRow(id, "look"), wentInto(id, bead)}
}

// askedIn is a card asked in the project, which makes docket know it.
func askedIn(project string) row {
	r := askRow("c1")
	r.data = strings.Replace(r.data, "/work/shop", project, 1)
	return r
}

// beadRoot is a stand-in's root whose log holds the rows, and the directory of
// its project al.
func beadRoot(t *testing.T, rows ...row) (root, al string) {
	t.Helper()
	root = standInBdRoot(t)
	al = filepath.Join(root, "projects", "al")
	writeFile(t, filepath.Join(root, "log.jsonl"), logText(1, "2026-03-10", rows))
	return root, al
}

// knowing is a server on the root that knows the project al.
func knowing(t *testing.T, root string, opts ...server.Option) *beadEnv {
	t.Helper()
	b := serveBeadWith(t, root, "", nil, bdLimit, opts)
	b.ask("s1", b.project("al", "al"))
	b.awaitPrefixes("al")
	return b
}

func TestServer_takes_a_report_as_reviewed_only_on_an_outcome_in_its_reviewed_file(t *testing.T) {
	t.Parallel()
	const unhandled = `[{"id":"r1","at":1773136800000,"text":"The total is off"}]`
	tests := []struct {
		name, content, lines, listed string
	}{
		{"a bead", "dk-7\n", `[{"id":"r1","format":"outcome","bead":"dk-7"}]`,
			`[{"id":"r1","at":1773136800000,"text":"The total is off","bead":"dk-7"}]`},
		{"dropped", "dropped: no longer needed\n", `[{"id":"r1","format":"outcome"}]`, `[]`},
		{"nothing yet", "", `[]`, unhandled},
		{"no outcome", "soon\n", `[]`, unhandled},
		{"dropped with no why", "dropped:\n", `[]`, unhandled},
		{"an outcome of 1 MiB with its newline", "dropped: " + strings.Repeat("x", 1<<20-10) + "\n", `[{"id":"r1","format":"outcome"}]`, `[]`},
		{"an outcome of 1 MiB and one byte", "dropped: " + strings.Repeat("x", 1<<20-9) + "\n", `[]`, unhandled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := datedLog(t, reportRow("r1", "The total is off"))
			e := startDaily(t, path, heldAt(time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)), server.WithSessionsDir(t.TempDir()))
			e.reviewedFile("r1", tt.content)

			got := e.listedReports()

			require.JSONEq(t, tt.listed, got, "expected the reports the board lists")
			require.JSONEq(t, tt.lines, e.dataOf("report.reviewed"), "expected the report.reviewed lines")
		})
	}
}

func TestServer_lists_the_reports_of_a_log_with_old_and_new_lines_also_after_a_new_file(t *testing.T) {
	t.Parallel()
	path := datedLog(t,
		reportRow("r1", "The total is off"), reportRow("r2", "The row is cut"), reportRow("r3", "The tab is blank"),
		reportRow("r4", "The key is dead"), reportRow("r5", "The font is small"), reportRow("r6", "The list jumps"),
		seenReviewed("r1"), seenReviewed("r2"), wentInto("r3", "dk-abc3"),
		row{"", "report.reviewed", `{"id":"r4","format":"outcome"}`},
		wentInto("r5", "dk-abc5"), row{"", "report.closed", `{"id":"r5","bead":"dk-abc5"}`},
		row{"", "report.recovered", `{"id":"r1","at":"2026-03-01T09:00:00Z","text":"The total is off","files":["shot.png"],"bead":"dk-abc1"}`},
		row{"", "report.recovered", `{"id":"r2","bead":"dk-abc2"}`},
		row{"", "reports.recovered", `{}`})
	const want = `[{"id":"r1","at":1772355600000,"text":"The total is off","bead":"dk-abc1"},
		{"id":"r2","bead":"dk-abc2"},
		{"id":"r3","at":1773136800000,"text":"The tab is blank","bead":"dk-abc3"},
		{"id":"r6","at":1773136800000,"text":"The list jumps"}]`
	e := onTheDayAfter(t, path)

	before := e.listedReports()
	e.trigger()
	e.requireNewFile()
	after := e.restartDaily().listedReports()

	require.JSONEq(t, want, before, "expected the reports of the old and the new lines")
	require.JSONEq(t, want, after, "expected them kept over the new file")
}

func TestBacklog_says_of_each_bead_of_the_reports_how_far_it_is(t *testing.T) {
	t.Parallel()
	root, al := beadRoot(t, slices.Concat(inBead("r1", "al-listed"), inBead("r2", "al-listed"), inBead("r3", "al-fb"),
		inBead("r4", "al-shown"), inBead("r5", "al-gone"), inBead("r6", "al-bad"), inBead("r7", "bs-aqew"), inBead("r8", "bt-1"))...)
	b := serveBead(t, root, "", nil, bdLimit)
	b.project("al", "al")
	beta := b.project("beta", "bt")
	b.write(al, ".list.json", `[{"id":"al-listed","title":"Read the Feed","status":"in_progress","priority":1,"issue_type":"task"},
		{"id":"al-fb","title":"Stop narrating","status":"open","priority":2,"issue_type":"task","labels":["feedback"]}]`)
	b.bead(al, "al-shown", "Rename a session")
	b.write(al, "al-bad.json", "not JSON")
	b.write(beta, ".listfail", "Error: database is locked\n")
	b.ask("s1", al)
	b.ask("s2", beta)
	b.awaitPrefixes("al", "bt")
	const want = `[{"id":"al-bad","error":"bd could not say how far it is"},
		{"id":"al-fb","title":"Stop narrating","status":"open"},
		{"id":"al-gone","error":"not found"},
		{"id":"al-listed","title":"Read the Feed","status":"in_progress"},
		{"id":"al-shown","title":"Rename a session","status":"open"},
		{"id":"bs-aqew","error":"docket does not know its project"},
		{"id":"bt-1","error":"bd could not say how far it is"}]`

	first := b.reportBeads()
	second := b.reportBeads()

	require.JSONEq(t, want, first, "expected one entry for each bead, by id")
	require.JSONEq(t, want, second, "expected the same at the next read")
	show := al + "|show\x00--json\x00--\x00"
	require.Equal(t, []string{show + "al-bad", show + "al-bad", show + "al-gone", show + "al-shown", show + "al-shown"}, sorted(b.shows()),
		"expected bd asked for each bead no list holds, and only once for one not found")
	require.Equal(t, `[]`, b.dataOf("report.closed"), "expected no report closed")

	b = b.restartBead()
	b.awaitPrefixes("al", "bt")
	b.reportBeads()

	require.Len(t, callsOfKind(b.shows(), "al-gone"), 2, "expected the bead not found asked for again after a restart")
}

func TestBacklog_gives_the_id_alone_of_a_report_s_bead_while_a_prefix_is_looked_up(t *testing.T) {
	t.Parallel()
	root, al := beadRoot(t, inBead("r1", "al-1")...)
	b := serveBead(t, root, "", nil, heldBdLimit)
	b.project("al", "al")
	b.write(al, ".holdprefix", "")
	b.releaser(".holdprefix", al)
	b.ask("s1", al)

	got := b.reportBeads()

	require.JSONEq(t, `[{"id":"al-1"}]`, got, "expected the id with no state and no error")
	require.Empty(t, b.shows(), "expected bd not asked for the bead")
}

func TestBacklog_logs_once_for_each_report_that_its_bead_is_closed(t *testing.T) {
	t.Parallel()
	root, al := beadRoot(t, slices.Concat(inBead("r1", "al-done"), inBead("r2", "al-done"), inBead("r3", "al-open"))...)
	b := serveBead(t, root, "", nil, bdLimit)
	b.project("al", "al")
	b.write(al, "al-done.json", `[{"id":"al-done","title":"Shipped","status":"closed"}]`)
	b.write(al, ".list.json", `[{"id":"al-open","title":"Not yet","status":"open","priority":1,"issue_type":"task"}]`)
	b.ask("s1", al)
	b.awaitPrefixes("al")

	b.reportBeads()
	b.awaitLines("report.closed", 2)
	b.reportBeads()
	closed, listed := b.dataOf("report.closed"), b.listedReports()
	b = b.restartBead()
	b.awaitPrefixes("al")
	b.reportBeads()

	require.JSONEq(t, `[{"id":"r1","bead":"al-done"},{"id":"r2","bead":"al-done"}]`, closed, "expected a line for r1 and r2")
	require.Contains(t, listed, `"r3"`, "expected r3 listed")
	require.NotContains(t, listed, "al-done", "expected the reports of the closed bead gone")
	b.neverMoreLines("report.closed", 2)
	require.Equal(t, listed, b.listedReports(), "expected the same list after a restart")
	require.Len(t, b.shows(), 1, "expected bd asked once for the closed bead")
}

// bd show resolves a shortened id to the one bead it matches. r1 is read with
// the backlog, r2 with the older reports.
func TestBacklog_counts_as_not_found_a_bd_show_answer_that_is_not_of_the_report_s_bead(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, answer string
	}{
		{"another bead that is closed", `[{"id":"al-done","title":"Shipped","status":"closed"}]`},
		{"no bead", `[]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root, al := beadRoot(t, slices.Concat(inBead("r1", "al-don"), []row{reportRow("r2", "The row is cut"), seenReviewed("r2")})...)
			b := knowing(t, root)
			b.reviewedFile("r2", "al-don\n")
			b.write(al, "al-don.json", tt.answer)

			b.reportBeads()
			b.awaitLines("reports.recovered", 1)
			got := b.reportBeads()

			require.JSONEq(t, `[{"id":"al-don","error":"not found"}]`, got, "expected no bead of that id")
			require.JSONEq(t, `[{"id":"r2","at":"2026-03-10T10:00:00Z","text":"The row is cut","bead":"al-don"}]`,
				b.dataOf("report.recovered"), "expected the older report put in its bead")
			b.neverMoreLines("report.closed", 0)
			require.JSONEq(t, `[{"id":"r1","at":1773136800000,"text":"look","bead":"al-don"},
				{"id":"r2","at":1773136800000,"text":"The row is cut","bead":"al-don"}]`, b.listedReports(), "expected both reports listed")
		})
	}
}

type stderrLine struct{ bead, reason string }

// linesFor is a line for each of the reasons of each bead, by bead.
func linesFor(reasons []string, beads ...string) []stderrLine {
	var want []stderrLine
	for _, bead := range beads {
		for _, reason := range reasons {
			want = append(want, stderrLine{bead, reason})
		}
	}
	return want
}

// requireStderrLines checks that text is one line for each of want, in their
// order, each naming its bead, the project and its reason.
func requireStderrLines(t *testing.T, project string, want []stderrLine, lines []string) {
	t.Helper()
	require.Len(t, lines, len(want), "expected a stderr line for each bead and reason, got %q", lines)
	for i, w := range want {
		for _, fact := range []string{w.bead, project, w.reason} {
			require.Contains(t, lines[i], fact, "expected stderr line %d to name %q", i+1, fact)
		}
	}
}

// linesOf is the lines of the text, none for a blank one.
func linesOf(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == '\n' })
}

func (b *beadEnv) writeFiles(dir string, files map[string]string) {
	b.t.Helper()
	for name, content := range files {
		b.write(dir, name, content)
	}
}

// readFailing reads the backlog once for each text, with bd show failing in dir
// and writing it to stderr.
func (b *beadEnv) readFailing(dir string, stderrs ...string) {
	b.t.Helper()
	for _, stderr := range stderrs {
		b.write(dir, ".fail", stderr)
		b.reportBeads()
	}
}

// requireShortLines checks that each line is one reason cut to 500 bytes, past
// the bead and the project, and holds nothing of a text marked "detail".
func requireShortLines(t *testing.T, project string, lines []string) {
	t.Helper()
	for _, line := range lines {
		require.LessOrEqual(t, len(line), 500+len(project)+64, "expected a bounded line")
		require.NotContains(t, line, "detail", "expected only bd's first useful line")
	}
}

func TestBacklog_writes_to_stderr_once_for_each_bead_why_bd_could_not_say_how_far_it_is(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		files  map[string]string
		reason string
	}{
		{"bd show fails", map[string]string{".fail": "Error: database is locked\n"}, "Error: database is locked"},
		{"bd show answers with what cannot be parsed", map[string]string{"al-1.json": "not JSON", "al-2.json": "not JSON"}, "invalid character"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root, al := beadRoot(t, slices.Concat(inBead("r1", "al-1"), inBead("r2", "al-2"))...)
			stderr := &syncBuffer{}
			b := serveBead(t, root, "", stderr, bdLimit)
			b.ask("s1", b.project("al", "al"))
			b.awaitPrefixes("al")
			b.writeFiles(al, tt.files)

			first := b.reportBeads()
			b.reportBeads()

			require.JSONEq(t, `[{"id":"al-1","error":"bd could not say how far it is"},{"id":"al-2","error":"bd could not say how far it is"}]`,
				first, "expected the page's words for both beads")
			requireStderrLines(t, al, []stderrLine{{"al-1", tt.reason}, {"al-2", tt.reason}}, sorted(linesOf(stderr.String())))
		})
	}
}

func TestBacklog_writes_each_report_bead_s_new_reason_to_stderr_as_one_short_line_and_at_most_5(t *testing.T) {
	t.Parallel()
	long := "Error: ambiguous ID " + strings.Repeat("x", 2000)
	tests := []struct {
		name    string
		stderrs []string
		reasons []string
	}{
		{"a new reason once more", []string{"Error: database is locked\n", "Error: disk I/O error\n", "Error: database is locked\n"},
			[]string{"Error: database is locked", "Error: disk I/O error"}},
		{"no more than 5 reasons", []string{"Error: 1\n", "Error: 2\n", "Error: 3\n", "Error: 4\n", "Error: 5\n", "Error: 6\n", "Error: 7\n"},
			[]string{"Error: 1", "Error: 2", "Error: 3", "Error: 4", "Error: 5"}},
		{"a long text of many lines", []string{long + "\nmatches detail al-1a\nmatches detail al-1b\n"},
			[]string{"Error: ambiguous ID xxxxxxxx"}},
		{"a later line that differs", []string{"Error: database is locked\nheld by detail 1\n", "Error: database is locked\nheld by detail 2\n"},
			[]string{"Error: database is locked"}},
		{"a warning before the reason", []string{"Warning: detail 1\nError: database is locked\n", "Warning: detail 2\nError: database is locked\n"},
			[]string{"Error: database is locked"}},
		{"nothing written by bd", []string{""}, []string{"exit status 1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root, al := beadRoot(t, slices.Concat(inBead("r1", "al-1"), inBead("r2", "al-2"))...)
			stderr := &syncBuffer{}
			b := serveBead(t, root, "", stderr, bdLimit)
			b.ask("s1", b.project("al", "al"))
			b.awaitPrefixes("al")

			b.readFailing(al, tt.stderrs...)

			lines := sorted(linesOf(stderr.String()))
			requireStderrLines(t, al, linesFor(tt.reasons, "al-1", "al-2"), lines)
			requireShortLines(t, al, lines)
		})
	}
}

func TestBacklog_writes_nothing_to_stderr_of_a_report_bead_bd_does_not_find(t *testing.T) {
	t.Parallel()
	root, _ := beadRoot(t, inBead("r1", "al-gone")...)
	stderr := &syncBuffer{}
	b := serveBead(t, root, "", stderr, bdLimit)
	b.ask("s1", b.project("al", "al"))
	b.awaitPrefixes("al")

	got := b.reportBeads()

	require.JSONEq(t, `[{"id":"al-gone","error":"not found"}]`, got, "expected al-gone not found")
	require.Empty(t, stderr.String(), "expected nothing on stderr")
}

// A log write that hangs holds the server's lock.
func TestBacklog_answers_with_a_closed_report_bead_without_waiting_for_the_servers_lock(t *testing.T) {
	t.Parallel()
	root, al := beadRoot(t, inBead("r1", "al-done")...)
	b := knowing(t, root)
	b.write(al, "al-done.json", `[{"id":"al-done","title":"Shipped","status":"closed"}]`)
	held, free := make(chan struct{}), make(chan struct{})
	b.env.log.fail = true
	b.env.log.onFail = sync.OnceFunc(func() {
		close(held)
		<-free
	})
	asked := b.sendLater(asksRequest(okCall(okAsk("Which disk?"))))
	t.Cleanup(func() {
		close(free)
		<-asked
	})
	requireClosed(t, held, "expected the ask to reach the log")

	got := b.received(b.sendLater(jsonRequest("GET", "/api/backlog", "", "")))

	require.JSONEq(t, `[{"id":"al-done","title":"Shipped","status":"closed"}]`, b.field("reportBeads", got),
		"expected the backlog answered with the closed bead while the lock is held")
}

// The first read of the backlog finds no folder that names a bead.
func TestServer_keeps_a_closed_report_gone_after_a_restart_when_no_folder_named_a_bead_at_first(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, file, content string
	}{
		{"the bead is opened again", "al-done.json", `[{"id":"al-done","title":"Shipped","status":"open"}]`},
		{"bd list fails", ".listfail", "Error: database is locked\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root, al := beadRoot(t, reportRow("r1", "The total is off"))
			b := knowing(t, root, server.WithSessionsDir(t.TempDir()))
			b.reportBeads()
			// No line tells that the first read's background work is over.
			b.neverMoreLines(".recovered", 0)
			b.write(al, "al-done.json", `[{"id":"al-done","title":"Shipped","status":"closed"}]`)
			b.reviewedFile("r1", "al-done\n")
			// Past the age at which the board reads the folders again.
			b.clock.advance(time.Minute)
			b.listedReports()
			b.reportBeads()
			b.awaitLines("report.closed", 1)
			b.awaitLines("reports.recovered", 1)

			b = b.restartBead()
			b.write(al, tt.file, tt.content)
			b.awaitPrefixes("al")
			b.reportBeads()

			b.neverMoreLines(".recovered", 1)
			require.JSONEq(t, `[]`, b.listedReports(), "expected the closed report to stay gone")
		})
	}
}

func TestBacklog_asks_bd_for_at_most_4_report_beads_at_once_and_still_lets_a_bead_be_read(t *testing.T) {
	t.Parallel()
	root, al := beadRoot(t, slices.Concat(inBead("r1", "al-1"), inBead("r2", "al-2"), inBead("r3", "al-3"), inBead("r4", "al-4"), inBead("r5", "al-5"))...)
	b := serveBead(t, root, "", nil, heldBdLimit)
	b.project("al", "al")
	beta := b.project("beta", "bt")
	b.bead(beta, "bt-1", "Ship the cart")
	b.ask("s1", al)
	b.ask("s2", beta)
	b.awaitPrefixes("al", "bt")
	b.write(al, ".block", "")

	read := b.backlogLater()
	awaitCount(t, 4, "bd show runs", func() (int, error) {
		calls, err := b.tryCalls()
		return len(callsOfKind(calls, showCall)), err
	})
	b.neverMoreRuns(4, 300*time.Millisecond, "bd show runs", func(calls []string) int { return len(callsOfKind(calls, showCall)) })
	got := b.show("bt-1", beta)
	b.write(al, ".release", "")

	b.requireBead(wantBead("bt-1", "Ship the cart"), got)
	require.Equal(t, 200, (<-read).status, "expected the backlog answered")
}

// The closed log file holds the lines of the reports reviewed before the story,
// and r7's line is in no file.
func TestServer_puts_the_older_reports_whose_bead_is_not_closed_in_it(t *testing.T) {
	t.Parallel()
	root, al := beadRoot(t,
		shotRow("r1", "Shipped"), shotRow("r2", "The row is cut"), shotRow("r3", "The tab is blank"), shotRow("r4", "The key is dead"),
		shotRow("r5", "Dropped"), shotRow("r8", "The list jumps"), shotRow("r10", "Not reviewed"), shotRow("r11", "Placed"),
		seenReviewed("r1"), seenReviewed("r2"), seenReviewed("r3"), seenReviewed("r4"), seenReviewed("r5"), seenReviewed("r8"),
		wentInto("r11", "al-open"))
	opt := daily(filepath.Join(root, "log.jsonl"))
	b := serveBeadWith(t, root, "", nil, bdLimit, []server.Option{opt})
	b.startNewFile()
	b.reviewedFiles(map[string]string{"r1": "al-shut\n", "r2": "al-open\n", "r3": "al-gone\n", "r4": "bs-x\n",
		"r5": "dropped: no longer needed\n", "r7": "al-lost\n", "r8": "al-bad\n", "r10": "", "r11": "al-open\n"})
	b.project("al", "al")
	b.write(al, "al-shut.json", `[{"id":"al-shut","title":"Shipped","status":"closed"}]`)
	b.bead(al, "al-open", "Rename a session")
	b.write(al, "al-bad.json", "not JSON")
	b.ask("s1", al)
	b.awaitPrefixes("al")
	early := b.recoveryActions()
	const listed = `[{"id":"r2","at":1773136800000,"text":"The row is cut","bead":"al-open"},
		{"id":"r3","at":1773136800000,"text":"The tab is blank","bead":"al-gone"},
		{"id":"r4","at":1773136800000,"text":"The key is dead","bead":"bs-x"},
		{"id":"r7","bead":"al-lost"},
		{"id":"r8","at":1773136800000,"text":"The list jumps","bead":"al-bad"},
		{"id":"r10","at":1773136800000,"text":"Not reviewed"},
		{"id":"r11","at":1773136800000,"text":"Placed","bead":"al-open"}]`

	b.reportBeads()
	b.awaitLines("reports.recovered", 1)

	require.Empty(t, early, "expected nothing recovered before the backlog is read")
	require.JSONEq(t, `[{"id":"r2","at":"2026-03-10T10:00:00Z","text":"The row is cut","files":["shot.png"],"bead":"al-open"},
		{"id":"r3","at":"2026-03-10T10:00:00Z","text":"The tab is blank","files":["shot.png"],"bead":"al-gone"},
		{"id":"r4","at":"2026-03-10T10:00:00Z","text":"The key is dead","files":["shot.png"],"bead":"bs-x"},
		{"id":"r7","bead":"al-lost"},
		{"id":"r8","at":"2026-03-10T10:00:00Z","text":"The list jumps","files":["shot.png"],"bead":"al-bad"}]`,
		b.dataOf("report.recovered"), "expected a line for each older report whose bead is not said closed")
	recovered := []string{"report.recovered", "report.recovered", "report.recovered", "report.recovered", "report.recovered", "reports.recovered"}
	require.Equal(t, recovered, b.recoveryActions(), "expected reports.recovered last")
	require.JSONEq(t, listed, b.listedReports(), "expected them listed")
}

func TestServer_goes_on_with_the_older_reports_after_a_stop_and_logs_none_twice(t *testing.T) {
	t.Parallel()
	root, _ := beadRoot(t, shotRow("r2", "The row is cut"), shotRow("r3", "The tab is blank"), seenReviewed("r2"), seenReviewed("r3"),
		row{"", "report.recovered", `{"id":"r2","bead":"al-open"}`})
	b := knowing(t, root)
	b.reviewedFile("r2", "al-open\n")
	b.reviewedFile("r3", "al-open\n")

	b.reportBeads()
	b.awaitLines("reports.recovered", 1)
	b = b.restartBead()
	b.awaitPrefixes("al")
	b.reportBeads()

	b.neverMoreLines(".recovered", 3)
	require.Equal(t, []string{"report.recovered", "report.recovered", "reports.recovered"}, b.recoveryActions(), "expected r3 alone added")
}

func TestServer_logs_nothing_about_older_reports_when_no_folder_names_a_bead(t *testing.T) {
	t.Parallel()
	root, _ := beadRoot(t, reportRow("r1", "Dropped"), seenReviewed("r1"))
	b := knowing(t, root)
	b.reviewedFile("r1", "dropped: no longer needed\n")

	b.reportBeads()
	b.reportBeads()

	b.neverMoreLines(".recovered", 0)
}

func TestServer_goes_through_the_older_reports_only_once_no_prefix_lookup_runs(t *testing.T) {
	t.Parallel()
	root, al := beadRoot(t, reportRow("r1", "look"), seenReviewed("r1"))
	b := serveBead(t, root, "", nil, heldBdLimit)
	b.reviewedFile("r1", "al-gone\n")
	b.project("al", "al")
	b.write(al, ".holdprefix", "")
	release := b.releaser(".holdprefix", al)
	b.ask("s1", al)

	b.reportBeads()
	b.neverMoreLines(".recovered", 0)
	release()
	b.awaitPrefixes("al")
	b.reportBeads()

	b.awaitLines("reports.recovered", 1)
}

func TestServer_goes_through_the_older_reports_only_after_the_first_units_scan(t *testing.T) {
	t.Parallel()
	root := standInBdRoot(t)
	al := filepath.Join(root, "projects", "al")
	writeFile(t, filepath.Join(root, "log.jsonl"), logText(1, "2026-03-10", []row{askedIn(al), reportRow("r1", "look"), seenReviewed("r1")}))
	writeFile(t, filepath.Join(al, ".prefix"), "al\n")
	b := serveBead(t, root, t.TempDir(), nil, bdLimit)
	b.reviewedFile("r1", "al-gone\n")

	b.awaitBacklog(backlogOf(listedProject(al)))
	b.neverMoreLines(".recovered", 0)
	b.awaitPrefixes("al")
	b.reportBeads()

	b.awaitLines("reports.recovered", 1)
}

func TestServer_Close_ends_a_bd_show_run_for_the_reports_and_says_nothing_of_it(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		rows []row
	}{
		{"one for a read of the backlog", inBead("r1", "al-1")},
		{"one for the older reports", []row{reportRow("r1", "look"), seenReviewed("r1")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root, al := beadRoot(t, tt.rows...)
			stderr := &syncBuffer{}
			b := serveBead(t, root, "", stderr, heldBdLimit)
			b.reviewedFile("r1", "al-1\n")
			b.project("al", "al")
			b.ask("s1", al)
			b.awaitPrefixes("al")
			pids := filepath.Join(al, ".hungshows")
			b.write(al, ".hungshows", "")
			b.write(al, ".hangshow", "")
			t.Cleanup(func() { killAll(t, pids) })
			before := len(b.logged())

			b.backlogLater()
			awaitCount(t, 1, "hung bd show runs", func() (int, error) {
				got, err := pidsIn(pids)
				return len(got), err
			})
			b.stopping()
			requireStops(t, b.stop)

			requireGone(t, pids)
			require.Len(t, b.logged(), before, "expected no line logged")
			require.Empty(t, stderr.String(), "expected nothing on stderr")
		})
	}
}
