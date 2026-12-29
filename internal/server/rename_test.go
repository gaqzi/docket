// The black-box test of renaming a session is the story's browser test, which
// drives the button, the claim and a lost reply. Each test here is one server
// rule of POST /api/sessions/{session}/name, of claiming a rename, of the names
// the session files give while it waits, or of what keeps and passes on the
// name. What the state files of each format hold is in internal/things.
//
// rex is the stand-in of start_test.go.

package server_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	chosen = "Beads order"
	// tabLabelName is what Claude calls a session before it is renamed.
	tabLabelName = "dk-f7192d9d"
	// claimsRenames is the claim of a mod that says it renames.
	claimsRenames = `{"on":true,"renames":true}`
	// year2100 is a time past every line of a test, in unix milliseconds.
	year2100 = 4102444800000
)

func namePath(session string) string { return "/api/sessions/" + session + "/name" }

// renameRequest is the page's rename of the session under the change id.
func renameRequest(change, session, name string) request {
	return changed(change, pageRequest(namePath(session), mustJSONString(map[string]string{"name": name})))
}

// rename renames the session and requires the reply of a change done.
func (e *env) rename(change, session, name string) {
	e.t.Helper()
	e.requireJSON(`{}`, e.exec(renameRequest(change, session, name)), 200)
}

// ran is the claim of a mod that has run the rename of the change id.
func ran(change string) string {
	return mustJSONString(map[string]any{"on": true, "renames": true, "renamed": change})
}

// renameOf is the reply to a claim that gives the rename.
func renameOf(change, name string) string {
	return mustJSONString(map[string]string{"kind": "rename", "change": change, "name": name})
}

func settledLine(session, change string) loggedLine {
	return loggedLine{session, "session.rename-settled", map[string]any{"change": change}}
}

func TestServer_a_rename_is_answered_as_done_and_logged_with_its_trimmed_name(t *testing.T) {
	t.Parallel()
	hundred := strings.Repeat("😀", 100)
	tests := []struct {
		name, given, want string
	}{
		{"a plain name", chosen, chosen},
		{"white space around it", " \t" + chosen + " \n", chosen},
		{"100 code points in more bytes", hundred, hundred},
		{"100 characters with white space around them", " " + strings.Repeat("a", 100) + " ", strings.Repeat("a", 100)},
		{"quotes, a slash, a leading hyphen, emoji and a shell expansion", `-"a" 'b' /c 🚀 $(x)`, `-"a" 'b' /c 🚀 $(x)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.requireOK(e.state("s1", busyShop))
			lines := len(e.lines())

			got, seq := e.sendWithSeq(renameRequest("p1:2", "s1", tt.given))

			e.requireJSON(`{}`, got, 200)
			require.Equal(t, "2", seq, "Docket-Seq of the rename's line")
			require.Equal(t, []loggedLine{{"p1", "session.renamed",
				map[string]any{"change": "p1:2", "format": "change", "session": "s1", "name": tt.want}}},
				e.newLines(lines), "the one line of the rename")
		})
	}
}

func TestServer_refuses_a_rename_that_is_not_well_formed(t *testing.T) {
	t.Parallel()
	headers := func(contentType, page string) map[string]string {
		return map[string]string{"Content-Type": contentType, "Docket-Page": page, "Docket-Change": "p1:2"}
	}
	nameBody := func(name string) string { return mustJSONString(map[string]string{"name": name}) }
	path, ok := namePath("s1"), headers("application/json", "p1")
	const control = "name must not contain control characters such as line breaks or tabs."
	tests := []struct {
		name    string
		path    string
		headers map[string]string
		body    string
		status  int
		want    string
	}{
		{"not posted as JSON", path, headers("text/plain", "p1"), nameBody("Go"), 415, "Content-Type must be application/json"},
		{"a session id that is not one", namePath("a%20b"), ok, nameBody("Go"), 400,
			"session must be 1 to 128 letters, digits, dots, underscores or hyphens"},
		{"no page named", path, headers("application/json", ""), nameBody("Go"), 400, "missing Docket-Page header"},
		{"no name", path, ok, `{}`, 400, "name must not be blank"},
		{"white space only", path, ok, nameBody(" \n\t "), 400, "name must not be blank"},
		{"a blank name to an unknown session", namePath("s9"), ok, nameBody(""), 400, "name must not be blank"},
		{"a line break", path, ok, nameBody("Beads\norder"), 400, control},
		{"another control character", path, ok, nameBody("Beads\aorder"), 400, control},
		{"a line separator", path, ok, nameBody("Beads\u2028order"), 400, control},
		{"101 code points", path, ok, nameBody(strings.Repeat("é", 101)), 400, "name is 101 characters; the limit is 100"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.requireOK(e.state("s1", busyShop))
			lines := e.logged()

			got := e.exec(request{method: "POST", path: tt.path, headers: tt.headers, body: tt.body})

			e.requireRefused(got, tt.status, tt.want)
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

func TestServer_refuses_a_rename_of_a_session_that_takes_no_message(t *testing.T) {
	t.Parallel()
	plainRex := func(t *testing.T) *rexEnv {
		t.Helper()
		return startRex(t)
	}
	replaced := func(t *testing.T) *rexEnv {
		t.Helper()
		e, logDir := landedEnv(t)
		e.requireOK(e.state("claude-1", busyShop))
		e.replaced(logDir)
		return e
	}
	tests := []struct {
		name   string
		start  func(t *testing.T) *rexEnv
		given  func(e *rexEnv)
		status int
		want   string
	}{
		{"never heard of", plainRex, func(*rexEnv) {}, 404, "unknown session claude-1"},
		{"removed", plainRex, func(e *rexEnv) {
			e.asks("claude-1", "Which port?")
			e.removed(removeChange, "claude-1")
		}, 404, "unknown session claude-1"},
		{"replaced", replaced, func(*rexEnv) {}, 409, "session claude-1 was replaced"},
		{"ended", plainRex, func(e *rexEnv) {
			e.requireOK(e.state("claude-1", busyShop))
			e.ends("claude-1")
		}, 409, "session claude-1 has ended"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := tt.start(t)
			tt.given(e)
			lines := e.logged()

			got := e.exec(renameRequest("p1:9", "claude-1", chosen))

			e.requireRefused(got, tt.status, tt.want)
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

func TestServer_a_resent_rename_is_logged_once_and_answered_as_the_first(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		between func(e *rexEnv)
	}{
		{"sent again at once", func(*rexEnv) {}},
		{"after a docket restart", func(e *rexEnv) { e.restarted() }},
		{"after the session has ended", func(e *rexEnv) { e.ends("s1") }},
		{"after the session has run it", func(e *rexEnv) { e.claimWith("s1", ran("p1:2")) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.asks("s1", "Which port?")
			first, firstSeq := e.sendWithSeq(renameRequest("p1:2", "s1", chosen))
			tt.between(e)
			lines := e.logged()

			got, seq := e.sendWithSeq(renameRequest("p1:2", "s1", chosen))

			e.requireJSON(`{}`, first, 200)
			require.Equal(t, first, got, "the first reply")
			require.Equal(t, firstSeq, seq, "Docket-Seq of the first rename's line")
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

func TestServer_a_claim_that_renames_is_given_the_last_rename_until_it_names_it(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		given func(e *rexEnv)
		body  string
	}{
		{"a session with a thread", func(e *rexEnv) { e.asks("s1", "Which port?") }, claimsRenames},
		{"a session with no thread", func(e *rexEnv) { e.requireOK(e.state("s1", busyShop)) }, claimsRenames},
		{"with docket off in the session", func(e *rexEnv) { e.requireOK(e.state("s1", busyShop)) }, `{"on":false,"renames":true}`},
		{"a claim that names an earlier rename", func(e *rexEnv) {
			e.asks("s1", "Which port?")
			e.rename("p1:1", "s1", "Scheduler")
		}, ran("p1:1")},
		{"after an earlier rename is settled", func(e *rexEnv) {
			e.asks("s1", "Which port?")
			e.rename("p1:1", "s1", "Scheduler")
			e.claimWith("s1", ran("p1:1"))
		}, claimsRenames},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			tt.given(e)
			e.rename("p1:2", "s1", chosen)
			lines := e.logged()

			first, again := e.claimWith("s1", tt.body), e.claimWith("s1", tt.body)

			e.requireJSON(renameOf("p1:2", chosen), first, 200)
			e.requireJSON(renameOf("p1:2", chosen), again, 200)
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

// The session file calls s1 by the last name all along: Claude has been given
// the first rename and has not run it.
func TestServer_a_rename_back_to_the_name_claude_still_has_replaces_a_claimed_one(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	writeSession(t, sessions, os.Getpid(), `"sessionId":"s1","cwd":"/w/shop","name":`+mustJSONString(tabLabelName))
	e := startRex(t, scanning(sessions))
	e.asks("s1", "Which port?")
	e.requireOK(e.state("s1", busyShop))
	e.scan()
	e.rename("p1:1", "s1", chosen)
	e.requireJSON(renameOf("p1:1", chosen), e.claimWith("s1", claimsRenames), 200)

	e.rename("p1:2", "s1", tabLabelName)
	claimed := e.claimWith("s1", claimsRenames)
	shown, running := e.sessionsAt("/api/snapshot"), e.running()

	e.requireJSON(renameOf("p1:2", tabLabelName), claimed, 200)
	require.Equal(t, []string{"s1: " + tabLabelName}, headings(shown), "expected the last name on the stack of s1")
	require.Len(t, running, 1, "expected the line of s1")
	require.Equal(t, tabLabelName, running[0]["name"], "expected the last name on the line of s1")
}

func TestServer_a_claim_that_does_not_say_it_renames_is_given_no_rename(t *testing.T) {
	t.Parallel()
	asked := func(e *rexEnv) { e.asks("s1", "Which port?") }
	stated := func(e *rexEnv) { e.requireOK(e.state("s1", busyShop)) }
	tests := []struct {
		name   string
		given  func(e *rexEnv)
		body   string
		status int
	}{
		{"with no body", asked, "", 204},
		{"with renames false", asked, `{"on":true,"renames":false}`, 204},
		{"of a session with no thread", stated, `{"on":true}`, 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			tt.given(e)
			e.rename("p1:2", "s1", chosen)

			got := e.claimWith("s1", tt.body)

			require.Equal(t, tt.status, got.status, "expected no rename, got %q", got.body)
		})
	}
}

func TestServer_answers_and_messages_that_wait_are_claimed_before_a_rename(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.asks("s1", "Which port?")
	e.rename("p1:2", "s1", chosen)
	e.requireOK(e.answer("c1", "8080"))
	e.requireOK(e.send("s1"))
	e.messaged("s1", "Continue")

	first, second := e.claimWith("s1", claimsRenames), e.claimWith("s1", claimsRenames)
	third := e.claimWith("s1", claimsRenames)

	e.requireJSON(`{"batch":"b1","text":`+mustJSONString(answers1)+`}`, first, 200)
	e.requireJSON(`{"batch":"b2","text":"Continue","kind":"message"}`, second, 200)
	e.requireJSON(renameOf("p1:2", chosen), third, 200)
}

func TestServer_a_claim_that_names_the_last_rename_settles_it_once(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.asks("s1", "Which port?")
	e.rename("p1:2", "s1", chosen)
	lines := len(e.lines())

	named, again := e.claimWith("s1", ran("p1:2")), e.claimWith("s1", ran("p1:2"))
	after := e.claimWith("s1", claimsRenames)
	e.restarted()
	restarted := e.claimWith("s1", claimsRenames)

	require.Equal(t, reply{status: 204}, named, "expected no rename once it is run")
	require.Equal(t, reply{status: 204}, again, "expected nothing for a claim that names it again")
	require.Equal(t, reply{status: 204}, after, "expected no rename once it is settled")
	require.Equal(t, reply{status: 204}, restarted, "expected it settled after a restart")
	require.Equal(t, []loggedLine{settledLine("s1", "p1:2")}, e.newLines(lines), "one line of the settling")
}

func TestServer_a_claim_that_names_the_last_rename_settles_it_and_gives_what_waits(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.asks("s1", "Which port?")
	e.rename("p1:2", "s1", chosen)
	e.messaged("s1", "Continue")
	lines := len(e.lines())

	got := e.claimWith("s1", ran("p1:2"))

	e.requireJSON(`{"batch":"b1","text":"Continue","kind":"message"}`, got, 200)
	require.Contains(t, e.newLines(lines), settledLine("s1", "p1:2"), "expected the rename settled")
}

func TestServer_a_rename_shows_on_the_sessions_stack_at_once(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.asks("s1", "Which port?")
	before := len(e.lines())

	e.rename("p1:2", "s1", chosen)
	whole, changes := e.sessionsAt("/api/snapshot"), e.sessionsAt(since(before))
	e.restarted()

	require.Equal(t, []string{"s1: " + chosen}, headings(whole), "on the whole board")
	require.Equal(t, []string{"s1: " + chosen}, headings(changes), "in the changes since before it")
	require.Equal(t, []string{"s1: " + chosen}, headings(e.sessionsAt("/api/snapshot")), "after a restart")
}

func TestServer_the_running_list_shows_a_renamed_session_by_the_right_name(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		after func(e *rexEnv, fileNames func(string))
		want  string
	}{
		{"at once", func(*rexEnv, func(string)) {}, chosen},
		{"while a scan still finds the old name", func(e *rexEnv, _ func(string)) { e.scan() }, chosen},
		{"after a restart", func(e *rexEnv, _ func(string)) { e.restarted() }, chosen},
		{"once settled, before the file is read again", func(e *rexEnv, fileNames func(string)) {
			fileNames(chosen)
			e.claimWith("claude-1", ran("p1:2"))
		}, chosen},
		{"once settled, a later name of the terminal", func(e *rexEnv, fileNames func(string)) {
			e.claimWith("claude-1", ran("p1:2"))
			fileNames("Scheduler")
			e.scan()
		}, "Scheduler"},
		{"once Claude has refused it", func(e *rexEnv, _ func(string)) {
			e.claimWith("claude-1", ran("p1:2"))
			e.scan()
		}, tabLabelName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sessions := t.TempDir()
			fileNames := func(name string) {
				writeSession(t, sessions, os.Getpid(), `"sessionId":"claude-1","cwd":"/w/docket","name":`+mustJSONString(name))
			}
			fileNames(tabLabelName)
			e := startRex(t, scanning(sessions))
			e.requireOK(e.state("claude-1", busyShop))
			e.scan()
			e.rename("p1:2", "claude-1", chosen)

			tt.after(e, fileNames)
			got := e.running()

			require.Len(t, got, 1, "the line of claude-1")
			require.Equal(t, tt.want, got[0]["name"], "the name on the line of claude-1")
		})
	}
}

// renamedAbout is a server on which s1, which the session files call by its
// tab label, has a thread and was renamed, the rename not yet run.
func renamedAbout(t *testing.T) *aboutEnv {
	t.Helper()
	e := startAbout(t, "")
	e.file("1.json", fileNaming("s1", tabLabelName))
	e.post("s1", "story-1", "Which port?")
	e.posts([]string{busy})
	e.load()
	e.rename("p1:2", "s1", chosen)
	return e
}

func TestServer_the_session_files_change_no_name_while_a_rename_waits(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		then func(e *aboutEnv)
	}{
		{"the old name at a scan", func(*aboutEnv) {}},
		{"the old name at a posted state", func(e *aboutEnv) { e.posts([]string{idle}) }},
		{"the old name at a repeated state", func(e *aboutEnv) { e.posts([]string{busy}) }},
		{"the old name after a restart", func(e *aboutEnv) { e.restarted() }},
		{"a new name of the terminal", func(e *aboutEnv) { e.file("1.json", fileNaming("s1", "Scheduler")) }},
		{"a former name lasting past the rename", func(e *aboutEnv) {
			e.removeFile("1.json")
			e.file("2.json", fileFormerlyNaming("s1", "Scheduler", year2100))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := renamedAbout(t)

			tt.then(e)
			e.rescan()
			got := e.named("/api/snapshot")

			require.Equal(t, []string{"s1: " + chosen}, got, "expected the chosen name")
			require.Equal(t, []addedLine{namedLine("s1", tabLabelName)}, e.namedLines(), "expected no name logged after the rename")
		})
	}
}

func TestServer_every_name_in_the_session_files_counts_once_a_rename_is_settled(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// file is what the session files call s1 once it has run the rename.
		file      string
		then      func(e *aboutEnv)
		want      string
		wantLines []addedLine
	}{
		{"the chosen one", chosen, func(*aboutEnv) {}, chosen, []addedLine{namedLine("s1", tabLabelName)}},
		{"a later one", "Scheduler", func(*aboutEnv) {}, "Scheduler",
			[]addedLine{namedLine("s1", tabLabelName), namedLine("s1", "Scheduler")}},
		{"a later one after a restart", "Scheduler", func(e *aboutEnv) { e.restarted() }, "Scheduler",
			[]addedLine{namedLine("s1", tabLabelName), namedLine("s1", "Scheduler")}},
		{"the old tab label name, typed again", tabLabelName, func(*aboutEnv) {}, tabLabelName,
			[]addedLine{namedLine("s1", tabLabelName), namedLine("s1", tabLabelName)}},
		{"the old name of a refused rename, at a posted state", tabLabelName, func(e *aboutEnv) { e.posts([]string{idle}) }, tabLabelName,
			[]addedLine{namedLine("s1", tabLabelName), namedLine("s1", tabLabelName)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := renamedAbout(t)
			e.claimWith("s1", ran("p1:2"))
			e.file("1.json", fileNaming("s1", tt.file))

			tt.then(e)
			e.rescan()
			got := e.named("/api/snapshot")

			require.Equal(t, []string{"s1: " + tt.want}, got, "expected the name of s1")
			require.Equal(t, tt.wantLines, e.namedLines(), "expected the session.named lines")
		})
	}
}

func TestServer_a_rename_leaves_the_last_message_of_an_idle_session(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.requireOK(e.state("s1", stateWith("idle", "Make it red", "Done.")))

	e.rename("p1:2", "s1", chosen)
	claimed := e.claimWith("s1", claimsRenames)
	got := e.sessionsAt("/api/snapshot")

	e.requireJSON(renameOf("p1:2", chosen), claimed, 200)
	require.Equal(t, []map[string]any{{"session": "s1"}}, e.messagesAt("/api/snapshot"), "expected no message shown")
	require.Len(t, got, 1, "the entry of s1")
	require.Equal(t, map[string]any{"lastPrompt": "Make it red", "lastMessageDoc": paraDoc("Done.")}, messages(got[0]), "the last messages of s1")
}

func TestServer_a_rename_does_not_keep_the_tab_of_a_landed_session_open(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, claim string
	}{
		{"claimed", claimsRenames},
		{"run", ran("p1:2")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _, _ := landedInTab(t)
			e.says("claude-1", e.onLandMessage(busy))
			e.rename("p1:2", "claude-1", chosen)
			e.claimWith("claude-1", tt.claim)
			e.says("claude-1", e.onLandMessage(idle))
			calls := len(e.rexCalls())

			e.looks()

			require.Equal(t, ownClose("window:w1"), e.rexCallsAfter(calls), "rex asked once to close the tab")
		})
	}
}

// namedArgs is the arguments of windowArgs with the session started by the name
// in place of its tab label.
func namedArgs(args []string, name string) []string {
	return append(args[:len(args)-2], "--name="+name)
}

func TestServer_the_session_that_takes_over_is_started_with_the_name(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 101)
	renamedTo := func(name string) func(*rexEnv, func(string)) {
		return func(e *rexEnv, _ func(string)) { e.rename("p1:9", "claude-1", name) }
	}
	terminal := func(name string) func(*rexEnv, func(string)) {
		return func(e *rexEnv, fileNames func(string)) {
			fileNames(name)
			e.requireOK(e.state("claude-1", idleState))
		}
	}
	tests := []struct {
		name  string
		given func(e *rexEnv, fileNames func(string))
		want  string
	}{
		{"chosen on the page, not yet run", renamedTo(chosen), chosen},
		{"chosen on the page and run, a landing not called off", func(e *rexEnv, _ func(string)) {
			e.rename("p1:9", "claude-1", chosen)
			e.claimWith("claude-1", ran("p1:9"))
		}, chosen},
		{"with a leading hyphen and a shell expansion", renamedTo(`-"a" $(x)`), `-"a" $(x)`},
		{"given in the terminal", terminal("Scheduler"), "Scheduler"},
		{"of over 100 characters, given in the terminal", terminal(long), long},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sessions := t.TempDir()
			fileNames := func(name string) {
				writeSession(t, sessions, os.Getpid(), `"sessionId":"claude-1","cwd":"/w/docket","name":`+mustJSONString(name))
			}
			e, logDir := landedEnv(t, scanning(sessions))
			e.requireOK(e.state("claude-1", busyShop))
			tt.given(e, fileNames)

			e.replaced(logDir)

			want := namedArgs(windowArgs(e.openedTabLabel(), filepath.Join(e.workspace, "docket"), "auto", restartPrompt), tt.want)
			require.Equal(t, want, e.lastWindowNew(), "the new tab, labelled by its tab label")
		})
	}
}

func TestServer_the_session_that_takes_over_one_named_by_its_tab_label_is_called_by_its_own(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		given func(e *rexEnv, old string, fileNames func(string))
	}{
		{"given in the terminal", func(e *rexEnv, old string, fileNames func(string)) {
			fileNames(old)
			e.requireOK(e.state("claude-1", idleState))
		}},
		{"chosen on the page", func(e *rexEnv, old string, _ func(string)) { e.rename("p1:9", "claude-1", old) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sessions := t.TempDir()
			e, logDir := landedEnv(t, scanning(sessions))
			e.requireOK(e.state("claude-1", busyShop))
			tt.given(e, e.openedTabLabel(), func(name string) {
				writeSession(t, sessions, os.Getpid(), `"sessionId":"claude-1","cwd":"/w/docket","name":`+mustJSONString(name))
			})

			e.replaced(logDir)

			want := windowArgs(e.openedTabLabel(), filepath.Join(e.workspace, "docket"), "auto", restartPrompt)
			require.Equal(t, want, e.lastWindowNew(), "the new tab, its session called by its tab label")
		})
	}
}

func TestServer_a_log_of_older_lines_and_a_renamed_one_starts_with_the_name_to_give(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writeFile(t, path, logText(1, "2026-03-10", []row{
		{"s1", "session.state", `{"status":"idle","project":"/work/shop"}`},
		{"s1", "session.named", `{"name":"` + tabLabelName + `"}`},
		askRow("c1"),
		{"p1", "session.renamed", `{"change":"p1:1","format":"change","session":"s1","name":"` + chosen + `"}`},
	}))
	e := start(t, path)

	shown := e.sessionsAt("/api/snapshot")
	claimed := e.claimWith("s1", claimsRenames)

	require.Equal(t, []string{"s1: " + chosen}, headings(shown), "expected the chosen name")
	e.requireJSON(renameOf("p1:1", chosen), claimed, 200)
}

func TestServer_a_new_log_file_keeps_the_chosen_name_and_whether_it_is_run(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		given func(e *rexEnv)
		// file is what the session files call s1.
		file string
		want func(e *rexEnv, got reply)
	}{
		{"not yet run", func(*rexEnv) {}, tabLabelName,
			func(e *rexEnv, got reply) { e.requireJSON(renameOf("p1:2", chosen), got, 200) }},
		{"run", func(e *rexEnv) { e.claimWith("s1", ran("p1:2")) }, chosen,
			func(e *rexEnv, got reply) {
				require.Equal(e.t, reply{status: 204}, got, "expected no rename once it is run")
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sessions := t.TempDir()
			writeSession(t, sessions, os.Getpid(), `"sessionId":"s1","cwd":"/w/shop","name":`+mustJSONString(tt.file))
			e := startRex(t, dailyRex(sessions))
			e.asks("s1", "Which port?")
			e.requireOK(e.answer("c1", "8080"))
			e.requireOK(e.send("s1"))
			e.claim("s1")
			e.requireOK(e.state("s1", idleState))
			e.rename("p1:2", "s1", chosen)
			tt.given(e)
			e.startNewFile()
			e.restarted()
			e.scan()

			shown := e.sessionsAt("/api/snapshot")
			claimed := e.claimWith("s1", claimsRenames)

			require.Equal(t, []string{"s1: " + chosen}, headings(shown), "expected the chosen name")
			tt.want(e, claimed)
		})
	}
}

func TestServer_a_rename_never_run_does_not_keep_a_session_that_is_gone(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	e := startRex(t, dailyRex(sessions))
	e.requireOK(e.state("s1", idleState))
	e.rename("p1:2", "s1", chosen)
	e.ends("s1")

	e.leaves("s1", leftPlain)
	e.runsAgain(sessions, "s1")
	got := e.claimWith("s1", claimsRenames)

	e.requireRefused(got, 404, "unknown session s1")
}
