// Black-box budget: none; each test is one server rule of what a stack says its
// session was about: the name on the board, read from the files of the sessions
// folder and kept in the log as session.named, and the owner's last message and
// the session's last response, posted with its state and shown while it is
// flagged as idle. The page is tested with the page and in the browser,
// e2e/sessions/remove.spec.ts, and which prompt counts with the mod.

package server_test

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/server"
)

// aboutEnv is a server with a sessions folder of its own.
type aboutEnv struct {
	*env

	sessions string
	stderr   *syncBuffer
}

// startAbout starts a server on a log that holds lines, after given has filled
// the sessions folder.
func startAbout(t *testing.T, lines string, given ...func(*aboutEnv)) *aboutEnv {
	t.Helper()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, lines)
	e := &aboutEnv{env: &env{t: t, path: path}, sessions: t.TempDir(), stderr: &syncBuffer{}}
	for _, g := range given {
		g(e)
	}
	e.serve()
	return e
}

func (e *aboutEnv) serve() {
	e.t.Helper()
	l, err := log.Open(e.path, func(int, int) {})
	require.NoError(e.t, err, "expected the log to open")
	e.log = &failingLog{Log: l}
	e.clock = &testClock{}
	e.reports = filepath.Join(filepath.Dir(e.path), "reports")
	srv := httptest.NewTestServer(e.t, nil)
	h, err := server.New(e.log, e.clock, docketURL, e.reports, pathBd, pathGit, noRex, http.DefaultClient,
		server.WithBuild(reportBuild), server.WithAddresses([]string{ownAddress(srv)}),
		server.WithSessionsDir(e.sessions), server.WithStderr(e.stderr))
	require.NoError(e.t, err, "expected the server to start")
	srv.Config.Handler = h
	startServer(srv)
	e.srv = srv
	e.t.Cleanup(h.Close)
	e.t.Cleanup(srv.Close)
}

func (e *aboutEnv) restarted() {
	e.t.Helper()
	e.srv.Close()
	e.serve()
}

// file writes a file of the sessions folder.
func (e *aboutEnv) file(name, body string) {
	e.t.Helper()
	writeFile(e.t, filepath.Join(e.sessions, name), body)
}

func (e *aboutEnv) removeFile(name string) {
	e.t.Helper()
	require.NoError(e.t, os.Remove(filepath.Join(e.sessions, name)), "expected the session file %s to be removed", name)
}

// rescan has the next board load read the sessions folder again.
func (e *aboutEnv) rescan() { e.clock.advance(pastScanAge) }

// load is a board load that reads the sessions folder.
func (e *aboutEnv) load() {
	e.t.Helper()
	e.rescan()
	got := e.board()
	require.Equal(e.t, 200, got.status, "expected the board, got %q", got.body)
}

// fileNaming is a session file of the session with the name.
func fileNaming(session, name string) string {
	return mustJSONString(map[string]any{"sessionId": session, "name": name, "cwd": "/work/shop"})
}

// fileFormerlyNaming is a session file of another session, s7, holding a name
// the session had until then, in unix milliseconds.
func fileFormerlyNaming(session, name string, until int64) string {
	return mustJSONString(map[string]any{
		"sessionId": "s7", "name": "Seven", "cwd": "/work/shop",
		"formerNames": []map[string]any{{"sessionId": session, "name": name, "until": until}},
	})
}

// sessionEntries lists the sessions of the board at path as the reply holds
// them.
func (e *aboutEnv) sessionEntries(path string) []map[string]any {
	e.t.Helper()
	got := e.do("GET", path, "", "")
	var b struct {
		Sessions []map[string]any `json:"sessions"`
	}
	require.Equal(e.t, 200, got.status, "expected a board from %s, got %q", path, got.body)
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &b), "expected a JSON board from %s, got %q", path, got.body)
	return b.Sessions
}

// named lists "<session>: <name>" for each session of the board at path, and
// "<session>, no name" for one whose entry has no name key.
func (e *aboutEnv) named(path string) []string {
	e.t.Helper()
	return headings(e.sessionEntries(path))
}

func headings(entries []map[string]any) []string {
	got := []string{}
	for _, s := range entries {
		session, _ := s["session"].(string)
		name, ok := s["name"].(string)
		if !ok {
			got = append(got, session+", no name")
			continue
		}
		got = append(got, session+": "+name)
	}
	return got
}

// addedLine is what a test reads of a log line.
type addedLine struct {
	Session string
	Action  string
	Data    map[string]any
}

// linesAfter lists the lines of the log after the first n.
func (e *aboutEnv) linesAfter(n int) []addedLine {
	e.t.Helper()
	got := []addedLine{}
	for _, l := range e.logged()[n:] {
		got = append(got, addedLine{l.Session, l.Action, decodeMap(e.t, string(l.Data))})
	}
	return got
}

// namedLines lists the session.named lines of the log.
func (e *aboutEnv) namedLines() []addedLine {
	e.t.Helper()
	got := []addedLine{}
	for _, l := range e.linesAfter(0) {
		if l.Action == "session.named" {
			got = append(got, l)
		}
	}
	return got
}

func namedLine(session, name string) addedLine {
	return addedLine{session, "session.named", map[string]any{"name": name}}
}

// nameAs is how named lists s1 under the name, "" for none, and the lines that
// log it.
func nameAs(name string) ([]string, []addedLine) {
	if name == "" {
		return []string{"s1, no name"}, []addedLine{}
	}
	return []string{"s1: " + name}, []addedLine{namedLine("s1", name)}
}

func TestServer_the_first_board_load_names_a_session_by_its_session_files(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		files map[string]string
		// want is the name of s1, "" for none.
		want string
	}{
		{"a file of its id", map[string]string{"1.json": `{"sessionId":"s1","name":"Plan the backlog"}`}, "Plan the backlog"},
		{"a file of its id beside an older name of it", map[string]string{
			"1.json": `{"sessionId":"s1","name":"Plan the backlog","statusUpdatedAt":100,"formerNames":[{"sessionId":"s1","name":"Plan","until":900}]}`,
		}, "Plan the backlog"},
		{"a file with no name", map[string]string{"1.json": `{"sessionId":"s1"}`}, ""},
		{"a file with an empty name", map[string]string{"1.json": `{"sessionId":"s1","name":""}`}, ""},
		{"a file with a blank name", map[string]string{"1.json": `{"sessionId":"s1","name":"  "}`}, ""},
		{"a file with no name over a former name", map[string]string{
			"1.json": `{"sessionId":"s1"}`,
			"2.json": `{"sessionId":"s7","name":"Seven","formerNames":[{"sessionId":"s1","name":"Then","until":900}]}`,
		}, "Then"},
		{"a file with an empty name over a former name", map[string]string{
			"1.json": `{"sessionId":"s1","name":""}`,
			"2.json": `{"sessionId":"s7","name":"Seven","formerNames":[{"sessionId":"s1","name":"Then","until":900}]}`,
		}, "Then"},
		{"a file with a blank name over a former name", map[string]string{
			"1.json": `{"sessionId":"s1","name":"  "}`,
			"2.json": `{"sessionId":"s7","name":"Seven","formerNames":[{"sessionId":"s1","name":"Then","until":900}]}`,
		}, "Then"},
		{"a blank former name and no other", map[string]string{
			"1.json": `{"sessionId":"s1"}`,
			"2.json": `{"sessionId":"s7","name":"Seven","formerNames":[{"sessionId":"s1","name":"  ","until":900}]}`,
		}, ""},
		{"no file of it", map[string]string{"1.json": `{"sessionId":"s9","name":"Other"}`}, ""},
		{"the later statusUpdatedAt in the first file", map[string]string{
			"1.json": `{"sessionId":"s1","name":"Later","statusUpdatedAt":200}`,
			"2.json": `{"sessionId":"s1","name":"Earlier","statusUpdatedAt":100}`,
		}, "Later"},
		{"the later statusUpdatedAt in the second file", map[string]string{
			"1.json": `{"sessionId":"s1","name":"Earlier","statusUpdatedAt":100}`,
			"2.json": `{"sessionId":"s1","name":"Later","statusUpdatedAt":200}`,
		}, "Later"},
		{"the latest until of its former names", map[string]string{
			"1.json": `{"sessionId":"s7","name":"Seven","formerNames":[{"sessionId":"s1","name":"First","until":100}]}`,
			"2.json": `{"sessionId":"s8","name":"Eight","formerNames":[{"sessionId":"s1","name":"Last","until":300},{"sessionId":"s1","name":"Second","until":200}]}`,
			"3.json": `{"sessionId":"s9","name":"Nine","formerNames":[{"sessionId":"s1","name":"Third","until":250}]}`,
		}, "Last"},
		{"a file of its id over a later former name elsewhere", map[string]string{
			"1.json": `{"sessionId":"s1","name":"Now","statusUpdatedAt":100}`,
			"2.json": `{"sessionId":"s7","name":"Seven","formerNames":[{"sessionId":"s1","name":"Then","until":900}]}`,
		}, "Now"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startAbout(t, "", func(e *aboutEnv) {
				for name, body := range tt.files {
					e.file(name, body)
				}
			})
			e.post("s1", "story-1", "Which port?")
			want, wantLines := nameAs(tt.want)

			got := e.named("/api/snapshot")

			require.Equal(t, want, got, "expected the name of s1 on the first load")
			require.Equal(t, wantLines, e.namedLines(), "expected the session.named lines")
		})
	}
}

// does runs each step in order.
func (e *aboutEnv) does(steps []func(e *aboutEnv)) {
	for _, step := range steps {
		step(e)
	}
}

// posts posts each state of s1 in order.
func (e *aboutEnv) posts(states []string) {
	e.t.Helper()
	for _, body := range states {
		e.requireJSON(`{}`, e.state("s1", body), 200)
	}
}

// requireChanged checks the changes since seq, when the case wants any.
func (e *aboutEnv) requireChanged(want []string, seq int) {
	e.t.Helper()
	if want == nil {
		return
	}
	require.Equal(e.t, want, e.named(since(seq)), "expected the name to bring no removed stack back")
}

func TestServer_a_scan_names_every_session_docket_knows_and_no_other(t *testing.T) {
	t.Parallel()
	asked := func(e *aboutEnv) { e.post("s1", "story-1", "Which port?") }
	stated := func(body string) func(e *aboutEnv) {
		return func(e *aboutEnv) { e.requireJSON(`{}`, e.state("s1", body), 200) }
	}
	remove := func(e *aboutEnv) { e.requireJSON(`{}`, e.exec(removeRequest(removeChange, "s1")), 200) }
	tests := []struct {
		name  string
		given []func(e *aboutEnv)
		// shown is the board after the scan, changed the changes since before it
		// for a removed session, nil where the case says nothing of them.
		shown   []string
		changed []string
	}{
		{"on the board", []func(*aboutEnv){asked}, []string{"s1: Fix fonts"}, nil},
		{"posted only a busy state", []func(*aboutEnv){stated(busy)}, []string{}, nil},
		{"flagged idle from its states alone", []func(*aboutEnv){stated(idle)}, []string{"s1: Fix fonts"}, nil},
		{"removed from the board", []func(*aboutEnv){asked, remove}, []string{}, []string{}},
		{"removed, known only from states", []func(*aboutEnv){stated(idle), remove}, []string{}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startAbout(t, "")
			e.does(tt.given)
			e.file("1.json", fileNaming("s1", "Fix fonts"))
			e.file("2.json", fileNaming("s9", "Unknown to docket"))
			before := len(e.logged())

			shown := e.named("/api/snapshot")

			require.Equal(t, []addedLine{namedLine("s1", "Fix fonts")}, e.linesAfter(before), "expected one line, for s1")
			require.Equal(t, tt.shown, shown, "expected the stacks shown")
			e.requireChanged(tt.changed, before)
		})
	}
}

func TestServer_the_entry_of_a_removed_session_holds_its_name(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		given func(e *aboutEnv)
	}{
		{"on the board", func(e *aboutEnv) { e.post("s1", "story-1", "Which port?") }},
		{"known only from states", func(e *aboutEnv) { e.requireJSON(`{}`, e.state("s1", idle), 200) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startAbout(t, "")
			e.file("1.json", fileNaming("s1", "Fix fonts"))
			tt.given(e)
			e.load()
			before := len(e.logged())
			e.requireJSON(`{}`, e.exec(removeRequest(removeChange, "s1")), 200)

			got := e.sessionEntries(since(before))

			require.Equal(t, []map[string]any{
				{"session": "s1", "name": "Fix fonts", "project": "/work/shop", "cards": []any{}, "removed": true},
			}, got, "expected the removed entry of s1 to hold its name")
		})
	}
}

func TestServer_a_state_post_logs_the_session_s_name_with_no_page_open(t *testing.T) {
	t.Parallel()
	const both = `{"status":"idle","lastPrompt":"Make it red","lastMessage":"Done.","project":"/work/shop"}`
	tests := []struct {
		name string
		// then changes the sessions folder before the same state is posted again.
		then func(e *aboutEnv)
		want []addedLine
	}{
		{"the file has a new name", func(e *aboutEnv) { e.file("1.json", fileNaming("s1", "Fix colours")) },
			[]addedLine{namedLine("s1", "Fix colours")}},
		{"the file has the same name", func(*aboutEnv) {}, []addedLine{}},
		{"the file has a blank name", func(e *aboutEnv) { e.file("1.json", fileNaming("s1", " ")) }, []addedLine{}},
		{"the file is gone", func(e *aboutEnv) { e.removeFile("1.json") }, []addedLine{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startAbout(t, "")
			e.file("1.json", fileNaming("s1", "Fix fonts"))
			e.requireJSON(`{}`, e.state("s1", both), 200)
			first := e.linesAfter(0)
			tt.then(e)
			before := len(e.logged())

			got := e.state("s1", both)

			require.Len(t, first, 2, "expected the state line and the name of the first post")
			require.Equal(t, []string{"session.state", "session.named"}, []string{first[0].Action, first[1].Action}, "expected the name after the state line")
			require.Equal(t, namedLine("s1", "Fix fonts"), first[1], "expected the name of s1")
			e.requireJSON(`{}`, got, 200)
			require.Equal(t, tt.want, e.linesAfter(before), "expected the lines of the repeated post")
		})
	}
}

func TestServer_a_name_that_changes_while_docket_runs_reaches_the_changes_reply(t *testing.T) {
	t.Parallel()
	asked := func(e *aboutEnv) { e.post("s1", "story-1", "Which port?") }
	flagged := func(e *aboutEnv) { e.requireJSON(`{}`, e.state("s1", idle), 200) }
	// scanned makes the changes poll read the folder, posted leaves the scan
	// fresh and posts the state again.
	scanned := func(e *aboutEnv) { e.rescan() }
	posted := func(e *aboutEnv) { e.requireJSON(`{}`, e.state("s1", idle), 200) }
	tests := []struct {
		name        string
		given, then func(e *aboutEnv)
	}{
		{"a stack with a card, at a scan", asked, scanned},
		{"a stack of states alone, at a scan", flagged, scanned},
		{"a stack of states alone, at a repeated state post", flagged, posted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startAbout(t, "")
			e.file("1.json", fileNaming("s1", "Fix fonts"))
			tt.given(e)
			loaded := e.getBoard("", "")
			before := len(e.logged())
			e.file("1.json", fileNaming("s1", "Fix colours"))

			tt.then(e)
			got := e.getBoard(since(before)[len("/api/snapshot"):], loaded.etag)

			require.Equal(t, 200, got.status, "expected changes, not an unchanged board")
			var b struct {
				Sessions []map[string]any `json:"sessions"`
			}
			require.NoError(t, json.Unmarshal([]byte(got.body), &b), "expected a JSON reply, got %q", got.body)
			require.Equal(t, []string{"s1: Fix colours"}, headings(b.Sessions), "expected the new name in the changes")
			require.Equal(t, []addedLine{namedLine("s1", "Fix fonts"), namedLine("s1", "Fix colours")}, e.namedLines(), "expected a line for each name")
		})
	}
}

func TestServer_a_session_keeps_the_last_name_it_had(t *testing.T) {
	t.Parallel()
	gone := func(e *aboutEnv) { e.removeFile("1.json") }
	unnamed := func(e *aboutEnv) { e.file("1.json", `{"sessionId":"s1"}`) }
	blank := func(e *aboutEnv) { e.file("1.json", fileNaming("s1", " ")) }
	scan := func(*aboutEnv) {}
	restart := func(e *aboutEnv) { e.restarted() }
	renamed := func(e *aboutEnv) { e.file("1.json", fileNaming("s1", "Fix colours")) }
	// formerly has another file hold a name s1 had until then, in unix
	// milliseconds, before the change to its own file.
	formerly := func(name string, until int64, change func(e *aboutEnv)) func(e *aboutEnv) {
		return func(e *aboutEnv) {
			e.file("2.json", fileFormerlyNaming("s1", name, until))
			change(e)
		}
	}
	const longAgo, farAhead = 100, 4102444800000 // 2100-01-01
	load := (*aboutEnv).load
	tests := []struct {
		name        string
		then, after func(e *aboutEnv)
		want        []string
		wantLines   []addedLine
	}{
		{"when its file is gone", gone, scan, []string{"s1: Fix fonts"}, []addedLine{namedLine("s1", "Fix fonts")}},
		{"when its file loses the name", unnamed, scan, []string{"s1: Fix fonts"}, []addedLine{namedLine("s1", "Fix fonts")}},
		{"when its file's name is blank", blank, scan, []string{"s1: Fix fonts"}, []addedLine{namedLine("s1", "Fix fonts")}},
		{"after a restart once its file is gone", gone, restart, []string{"s1: Fix fonts"}, []addedLine{namedLine("s1", "Fix fonts")}},
		{"with no second line after a restart", scan, restart, []string{"s1: Fix fonts"}, []addedLine{namedLine("s1", "Fix fonts")}},
		{"until the first load after a restart finds a new one", renamed, restart, []string{"s1: Fix colours"},
			[]addedLine{namedLine("s1", "Fix fonts"), namedLine("s1", "Fix colours")}},
		{"when its file is gone beside an older former name", formerly("Fix tabs", longAgo, gone), scan,
			[]string{"s1: Fix fonts"}, []addedLine{namedLine("s1", "Fix fonts")}},
		{"when its file's name is blank beside an older former name", formerly("Fix tabs", longAgo, blank), scan,
			[]string{"s1: Fix fonts"}, []addedLine{namedLine("s1", "Fix fonts")}},
		{"after a restart beside an older former name once its file is gone", formerly("Fix tabs", longAgo, gone), restart,
			[]string{"s1: Fix fonts"}, []addedLine{namedLine("s1", "Fix fonts")}},
		{"until a later former name replaces it, logged once", formerly("Fix colours", farAhead, gone), load,
			[]string{"s1: Fix colours"}, []addedLine{namedLine("s1", "Fix fonts"), namedLine("s1", "Fix colours")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startAbout(t, "")
			e.file("1.json", fileNaming("s1", "Fix fonts"))
			e.post("s1", "story-1", "Which port?")
			e.load()

			tt.then(e)
			tt.after(e)
			e.rescan()
			got := e.named("/api/snapshot")

			require.Equal(t, tt.want, got, "expected the name of s1")
			require.Equal(t, tt.wantLines, e.namedLines(), "expected the session.named lines")
		})
	}
}

func TestServer_a_former_name_replaces_a_logged_one_only_when_it_lasted_past_its_last_line(t *testing.T) {
	t.Parallel()
	const logged = postedLine +
		`{"seq":2,"at":"2026-12-17T09:00:00Z","session":"s1","action":"session.named","data":{"name":"Fix tabs"}}` + "\n" +
		`{"seq":3,"at":"2026-12-17T10:00:00Z","session":"s1","action":"session.named","data":{"name":"Fix fonts"}}` + "\n"
	tests := []struct {
		name string
		// until is that of the former name, in unix milliseconds.
		until int64
		want  []string
	}{
		{"until the time of that line", 1797501600000, []string{"s1: Fix fonts"}},
		{"until a millisecond after it", 1797501600001, []string{"s1: Fix colours"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startAbout(t, logged, func(e *aboutEnv) {
				e.file("2.json", fileFormerlyNaming("s1", "Fix colours", tt.until))
			})

			got := e.named("/api/snapshot")

			require.Equal(t, tt.want, got, "expected the name of s1")
		})
	}
}

func TestServer_after_a_clear_the_old_id_keeps_the_name_that_session_had(t *testing.T) {
	t.Parallel()
	e := startAbout(t, "")
	e.file("1.json", fileNaming("s1", "Fix fonts"))
	e.post("s1", "story-1", "Which port?")
	e.load()

	e.file("1.json", `{"sessionId":"s2","name":"Tidy logs","formerNames":[{"sessionId":"s1","name":"Fix fonts","until":100}]}`)
	e.post("s2", "story-1", "Which disk?")
	e.rescan()
	got := e.named("/api/snapshot")

	require.Equal(t, []string{"s1: Fix fonts", "s2: Tidy logs"}, got, "expected each stack under its own name")
	require.Equal(t, []addedLine{namedLine("s1", "Fix fonts"), namedLine("s2", "Tidy logs")}, e.namedLines(), "expected one line for each")
}

func TestServer_a_name_that_cannot_be_logged_is_reported_and_tried_again(t *testing.T) {
	t.Parallel()
	load := func(e *aboutEnv) {
		e.rescan()
		got := e.board()
		require.Equal(e.t, 200, got.status, "expected the board, got %q", got.body)
	}
	post := func(e *aboutEnv) { e.requireJSON(`{}`, e.state("s1", idle), 200) }
	tests := []struct {
		name string
		look func(e *aboutEnv)
	}{
		{"at a scan", load},
		{"at a repeated state post", post},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startAbout(t, "")
			e.requireJSON(`{}`, e.state("s1", idle), 200)
			e.file("1.json", fileNaming("s1", "Fix fonts"))
			e.log.fail = true

			tt.look(e)
			reported := e.stderr.String()
			e.log.fail = false
			tt.look(e)

			require.Contains(t, reported, "disk full", "expected the failed write on stderr")
			require.Contains(t, reported, "s1", "expected the report to name the session")
			require.Equal(t, []addedLine{namedLine("s1", "Fix fonts")}, e.namedLines(), "expected the name logged by the next look")
			require.Equal(t, []string{"s1: Fix fonts"}, e.named("/api/snapshot"), "expected the name on the board")
		})
	}
}

func TestServer_undo_takes_back_the_owner_s_pick_and_never_a_session_s_name(t *testing.T) {
	t.Parallel()
	e := startAbout(t, "")
	e.post("s1", "story-1", "Which port?")
	e.answer("c1", "8080")
	e.file("1.json", fileNaming("s1", "Fix fonts"))
	e.load()
	before := len(e.logged())

	got := e.undo()

	e.requireJSON(`{"card":"c1"}`, got, 200)
	require.Equal(t, "card.undone", e.linesAfter(before)[0].Action, "expected the pick taken back")
	require.Equal(t, []string{"s1: Fix fonts"}, e.named("/api/snapshot"), "expected the name to stay")
	require.Equal(t, map[string]string{"c1": "open"}, e.statuses(), "expected c1 open again")
}

// stateWith is a state post of s1's project with the two messages, each left
// out when "".
func stateWith(status, lastPrompt, lastMessage string) string {
	body := map[string]any{"status": status, "project": "/work/shop"}
	if lastPrompt != "" {
		body["lastPrompt"] = lastPrompt
	}
	if lastMessage != "" {
		body["lastMessage"] = lastMessage
	}
	return mustJSONString(body)
}

// messages is what the entry says of the two messages, each key only when the
// entry holds it.
func messages(entry map[string]any) map[string]any {
	got := map[string]any{}
	for _, key := range []string{"lastPrompt", "lastMessageDoc"} {
		if v, ok := entry[key]; ok {
			got[key] = v
		}
	}
	return got
}

func (e *aboutEnv) messagesAt(path string) []map[string]any {
	e.t.Helper()
	got := []map[string]any{}
	for _, s := range e.sessionEntries(path) {
		got = append(got, messages(s))
	}
	return got
}

// paraDoc is the decoded tree of a text of one plain line.
func paraDoc(text string) []any {
	return []any{map[string]any{"kind": "paragraph", "inlines": []any{map[string]any{"kind": "text", "text": text}}}}
}

// stackWithSentCard gives s1 a stack that nothing keeps from being flagged.
func (e *aboutEnv) stackWithSentCard() {
	e.t.Helper()
	e.post("s1", "story-1", "Which port?")
	e.answer("c1", "8080")
	got := e.send("s1")
	require.Equal(e.t, 200, got.status, "expected the answer to be sent, got %q", got.body)
}

func TestServer_the_board_holds_the_two_messages_only_while_the_session_is_flagged_idle(t *testing.T) {
	t.Parallel()
	const response = "Done: the headings are **20 px** now."
	doc := []any{map[string]any{"kind": "paragraph", "inlines": []any{
		map[string]any{"kind": "text", "text": "Done: the headings are "},
		map[string]any{"kind": "strong", "inlines": []any{map[string]any{"kind": "text", "text": "20 px"}}},
		map[string]any{"kind": "text", "text": " now."},
	}}}
	none := map[string]any{}
	tests := []struct {
		name  string
		state string
		then  func(e *aboutEnv)
		want  map[string]any
	}{
		{"idle with both", stateWith("idle", "Make them smaller\nAnd **bold**.", response), func(*aboutEnv) {},
			map[string]any{"lastPrompt": "Make them smaller\nAnd **bold**.", "lastMessageDoc": doc}},
		{"idle with a message of the owner only", stateWith("idle", "Make them smaller", ""), func(*aboutEnv) {},
			map[string]any{"lastPrompt": "Make them smaller"}},
		{"idle with a response only", stateWith("idle", "", response), func(*aboutEnv) {},
			map[string]any{"lastMessageDoc": doc}},
		{"idle with neither", stateWith("idle", "", ""), func(*aboutEnv) {}, none},
		{"busy", stateWith("busy", "Make them smaller", response), func(*aboutEnv) {}, none},
		{"waiting", stateWith("waiting", "Make them smaller", response), func(*aboutEnv) {}, none},
		{"idle with an open card", stateWith("idle", "Make them smaller", response),
			func(e *aboutEnv) { e.post("s1", "story-1", "Which host?") }, none},
		{"idle, then docket off", stateWith("idle", "Make them smaller", response),
			func(e *aboutEnv) { e.requireJSON(`{}`, e.exec(docketOffRequest("s1")), 200) }, none},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startAbout(t, "")
			e.stackWithSentCard()
			e.requireJSON(`{}`, e.state("s1", tt.state), 200)
			tt.then(e)

			shown := e.messagesAt("/api/snapshot")
			e.restarted()

			require.Equal(t, []map[string]any{tt.want}, shown, "expected the messages of s1")
			require.Equal(t, []map[string]any{tt.want}, e.messagesAt("/api/snapshot"), "expected them after a restart")
		})
	}
}

func TestServer_a_change_of_the_messages_reaches_the_changes_reply(t *testing.T) {
	t.Parallel()
	both := stateWith("idle", "Make it red", "Done.")
	flagged := map[string]any{"lastPrompt": "Make it red", "lastMessageDoc": paraDoc("Done.")}
	tests := []struct {
		name        string
		given, then func(e *aboutEnv)
		want        map[string]any
	}{
		{"a new message of the owner",
			func(e *aboutEnv) { e.requireJSON(`{}`, e.state("s1", both), 200) },
			func(e *aboutEnv) {
				e.requireJSON(`{}`, e.state("s1", stateWith("idle", "Make it blue", "Done.")), 200)
			},
			map[string]any{"lastPrompt": "Make it blue", "lastMessageDoc": paraDoc("Done.")}},
		{"the last open card withdrawn",
			func(e *aboutEnv) {
				e.post("s1", "story-1", "Which host?")
				e.requireJSON(`{}`, e.state("s1", both), 200)
			},
			func(e *aboutEnv) {
				got := e.withdraw("s1", `["c2"]`)
				require.Equal(e.t, 200, got.status, "expected c2 withdrawn, got %q", got.body)
			},
			flagged},
		{"the session busy again",
			func(e *aboutEnv) { e.requireJSON(`{}`, e.state("s1", both), 200) },
			func(e *aboutEnv) {
				e.requireJSON(`{}`, e.state("s1", stateWith("busy", "Make it red", "Done.")), 200)
			},
			map[string]any{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startAbout(t, "")
			e.stackWithSentCard()
			tt.given(e)
			before := len(e.logged())

			tt.then(e)

			require.Equal(t, []map[string]any{tt.want}, e.messagesAt(since(before)), "expected the messages in the changes")
		})
	}
}

func TestServer_a_state_line_holds_the_owner_s_message_in_the_format_prompt(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		first, next string
		// want is the data of the line of next.
		want string
	}{
		{"a first message", stateWith("busy", "", ""), stateWith("idle", "Make it red", ""),
			`{"status":"idle","format":"prompt","lastPrompt":"Make it red","project":"/work/shop"}`},
		{"a changed message", stateWith("idle", "Make it red", ""), stateWith("idle", "Make it blue", ""),
			`{"status":"idle","format":"prompt","lastPrompt":"Make it blue","project":"/work/shop"}`},
		{"an unchanged message", stateWith("busy", "Make it red", ""), stateWith("idle", "Make it red", ""),
			`{"status":"idle","format":"prompt","samePrompt":true,"project":"/work/shop"}`},
		{"both unchanged", stateWith("busy", "Make it red", "Done."), stateWith("idle", "Make it red", "Done."),
			`{"status":"idle","format":"prompt","samePrompt":true,"sameMessage":true,"project":"/work/shop"}`},
		{"a new message beside an unchanged response", stateWith("busy", "Make it red", "Done."), stateWith("busy", "Make it blue", "Done."),
			`{"status":"busy","format":"prompt","lastPrompt":"Make it blue","sameMessage":true,"project":"/work/shop"}`},
		{"no message of the owner", stateWith("idle", "Make it red", ""), stateWith("busy", "", "Done."),
			`{"status":"busy","lastMessage":"Done.","project":"/work/shop"}`},
		{"a format and a samePrompt sent by the client", stateWith("idle", "Make it red", ""),
			`{"status":"busy","format":"prompt","samePrompt":true,"project":"/work/shop"}`,
			`{"status":"busy","project":"/work/shop"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startAbout(t, "")
			e.requireJSON(`{}`, e.state("s1", tt.first), 200)
			before := len(e.logged())

			got := e.state("s1", tt.next)

			e.requireJSON(`{}`, got, 200)
			lines := e.linesAfter(before)
			require.Len(t, lines, 1, "expected one line for the state")
			require.Equal(t, decodeMap(t, tt.want), lines[0].Data, "expected the line's data")
		})
	}
}

func TestServer_logs_a_state_again_only_when_the_owner_s_message_changes_too(t *testing.T) {
	t.Parallel()
	red := stateWith("idle", "Make it red", "Done.")
	tests := []struct {
		name string
		// posts are made in order; want is the state lines they leave.
		posts []string
		want  int
	}{
		{"the same state", []string{red, red}, 1},
		{"the same state after a line with both unchanged", []string{stateWith("busy", "Make it red", "Done."), red, red}, 2},
		{"another message of the owner", []string{red, stateWith("idle", "Make it blue", "Done.")}, 2},
		{"the message of the owner dropped", []string{red, stateWith("idle", "", "Done.")}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startAbout(t, "")
			last := len(tt.posts) - 1
			e.posts(tt.posts[:last])
			e.restarted()

			got := e.state("s1", tt.posts[last])

			e.requireJSON(`{}`, got, 200)
			require.Equal(t, tt.want, e.stateLines(), "expected the session.state lines in the log")
		})
	}
}

func TestServer_starts_on_a_log_from_before_the_owner_s_message_was_kept(t *testing.T) {
	t.Parallel()
	const old = `{"seq":1,"at":"2026-12-17T10:00:00Z","session":"s3","action":"session.state","data":{"status":"idle","lastMessage":"All green.","project":"/work/shop"}}` + "\n"
	const later = `{"seq":2,"at":"2026-12-17T10:01:00Z","session":"s1","action":"session.state","data":{"status":"busy","format":"prompt","lastPrompt":"Make it red","lastMessage":"Done.","project":"/work/shop"}}` + "\n" +
		`{"seq":3,"at":"2026-12-17T10:02:00Z","session":"s1","action":"session.state","data":{"status":"idle","format":"prompt","samePrompt":true,"sameMessage":true,"project":"/work/shop"}}` + "\n" +
		`{"seq":4,"at":"2026-12-17T10:02:00Z","session":"s1","action":"session.named","data":{"name":"Fix fonts"}}` + "\n"
	e := startAbout(t, old+later)

	got := e.sessionEntries("/api/snapshot")

	require.Equal(t, []string{"s3, no name", "s1: Fix fonts"}, headings(got), "expected the stacks, named from the log")
	require.Equal(t, []map[string]any{
		{"lastMessageDoc": paraDoc("All green.")},
		{"lastPrompt": "Make it red", "lastMessageDoc": paraDoc("Done.")},
	}, []map[string]any{messages(got[0]), messages(got[1])}, "expected the messages of each")
}

func TestServer_New_refuses_a_state_line_it_cannot_read_naming_the_line(t *testing.T) {
	t.Parallel()
	// The line before the refused one leaves s1 no message of the owner.
	const before = `{"seq":2,"at":"2026-12-17T10:00:00Z","session":"s1","action":"session.state","data":{"status":"busy","project":"/work/shop"}}` + "\n"
	tests := []struct {
		name string
		// fields are those of the refused line beside its status and project.
		fields string
		want   string
	}{
		{"a format of a later docket", `"format":"prompt-v9","lastPrompt":"Make it red"`, `format "prompt-v9"`},
		{"a null format", `"format":null,"lastPrompt":"Make it red"`, "format null"},
		{"a samePrompt with no message to keep", `"format":"prompt","samePrompt":true`, "samePrompt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			lines := postedLine + before + `{"seq":3,"at":"2026-12-17T10:00:00Z","session":"s1","action":"session.state","data":{"status":"idle",` +
				tt.fields + `,"project":"/work/shop"}}` + "\n"

			err := refusedStart(t, lines)

			requireErrorPrefix(t, err, "cannot read log line 3:")
			require.ErrorContains(t, err, tt.want, "expected the error to say why the line is refused")
		})
	}
}
