// Black-box budget: none; each test is one server rule of what docket does
// after it typed a land: the poll of the hand-off file (Server.Poll, which the
// binary's run is tested to start in cmd/docket), Server.Watch which repeats
// it, the restart of the session from the file, its old tab closed or, split or
// not closable by rex, left to the owner, and what the board shows meanwhile. A
// stop of docket during the list of the old tab's blocks is in rex_stop_test.go,
// a removal then in remove_test.go.
//
// rex is the stand-in of start_test.go. The session claude-1 is linked in
// window:w1 (block:b1), so a restart opens window:w2.

package server_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/testsetup"
)

const (
	handedOff   = "carry on with dk-mt7.6"
	handOffFile = handedOff + "\nEND OF HANDOVER\n"
	nothingFile = "NOTHING TO HAND OVER\nEND OF HANDOVER\n"
	// restartPrompt is the first prompt of the session that replaces one started
	// with firstPrompt, from handOffFile.
	restartPrompt = "/workflow:majordomo carry on with dk-mt7.6"

	busy = `{"status":"busy","project":"/work/shop"}`

	waitingForHandOff = "waiting for hand-off"
	openFailed        = "restart failed: rex could not open the tab: Error: no server"
	closeFailed       = "rex could not close the tab: Error: no server"
	askFailed         = "rex could not ask for the hand-off: Error: no server"
)

var (
	restartCommands = []string{"ls --json", "window new", "block ls", "window close"}
	typingCommands  = []string{"window ls", "send -s", "send-key -s"}
)

func askAgainMessage(logDir, session string) string {
	return "Write your hand-off to " + logDir + "/handovers/" + session +
		".md with the Write tool: what is left of your task, or the single line NOTHING TO HAND OVER when nothing is left; make its last line exactly: END OF HANDOVER"
}

func closeArgs(window string) []string {
	return []string{"window", "close", "-s", "docket", window}
}

// landedEnv is a server whose session claude-1 docket has typed a land into,
// and the log's folder.
func landedEnv(t *testing.T, change ...func(*rexSetup)) (*rexEnv, string) {
	t.Helper()
	var logDir string
	e := startRex(t, append([]func(*rexSetup){func(s *rexSetup) {
		logDir = filepath.Dir(s.home)
		s.logDir = logDir
	}}, change...)...)
	e.linked("claude-1")
	e.landed("claude-1")
	return e, logDir
}

func handOffPath(logDir, session string) string {
	return filepath.Join(logDir, "handovers", session+".md")
}

func (e *rexEnv) writeHandOff(logDir, session, content string) {
	e.t.Helper()
	e.writeInTemp(handOffPath(logDir, session), content)
}

// writeInTemp writes path, which must be in the temporary directory.
func (e *rexEnv) writeInTemp(path, content string) {
	e.t.Helper()
	rel, err := filepath.Rel(e.root, path)
	require.NoError(e.t, err, "expected %s to be in the temporary directory", path)
	require.True(e.t, filepath.IsLocal(rel), "expected %s to be in the temporary directory", path)
	writeFile(e.t, filepath.Join(e.root, rel), content)
}

// typedAt is when the last land.typed line of the session was written.
func (e *rexEnv) typedAt(session string) time.Time {
	e.t.Helper()
	raw, err := os.ReadFile(e.path)
	if err != nil {
		e.t.Fatal(err)
	}
	var at time.Time
	for text := range strings.SplitSeq(strings.TrimSuffix(string(raw), "\n"), "\n") {
		var l struct {
			At      time.Time `json:"at"`
			Session string    `json:"session"`
			Action  string    `json:"action"`
		}
		if err := json.Unmarshal([]byte(text), &l); err != nil {
			e.t.Fatalf("expected a log line, got %q: %v", text, err)
		}
		if l.Session == session && l.Action == "land.typed" {
			at = l.At
		}
	}
	if at.IsZero() {
		e.t.Fatalf("expected a land.typed line of %s", session)
	}
	return at
}

// pastStartGrace is longer than docket types no reminder for after its start.
const pastStartGrace = 10 * time.Second

// clockAt holds the server's clock, past its start's grace, at after the land of the session was typed,
// until the returned func is called.
func (e *rexEnv) clockAt(session string, after time.Duration) (release func()) {
	e.t.Helper()
	e.clock.advance(pastStartGrace)
	e.clock.hold(e.typedAt(session).Add(after))
	return func() { e.clock.hold(time.Time{}) }
}

// poll is one poll of the hand-off files, after the land of claude-1 was typed.
func (e *rexEnv) poll(after time.Duration) {
	e.t.Helper()
	e.pollAfterLandOf("claude-1", after)
}

// pollAfterLandOf is poll, timed from the typed land of the session.
func (e *rexEnv) pollAfterLandOf(session string, after time.Duration) {
	e.t.Helper()
	defer e.clockAt(session, after)()
	e.docket.Poll(e.t.Context())
}

// pollAt is one poll of the hand-off files, past the start's grace, with the
// server's clock held at at.
func (e *rexEnv) pollAt(at time.Time) {
	e.t.Helper()
	e.clock.advance(pastStartGrace)
	e.clock.hold(at)
	defer e.clock.hold(time.Time{})
	e.docket.Poll(e.t.Context())
}

// label is what the board says of the session's landing: "landing" and
// "landNote", each only when the board holds it.
func (e *rexEnv) label(session string) map[string]any {
	e.t.Helper()
	got := e.load()
	var b struct {
		Sessions []map[string]any `json:"sessions"`
	}
	if got.status != 200 || json.Unmarshal([]byte(got.body), &b) != nil {
		e.t.Fatalf("expected a JSON board, got %d %q", got.status, got.body)
	}
	for _, s := range b.Sessions {
		if s["session"] == session {
			label := map[string]any{}
			for _, k := range []string{"landing", "landNote"} {
				if v, ok := s[k]; ok {
					label[k] = v
				}
			}
			return label
		}
	}
	e.t.Fatalf("expected the board to hold %s, got %s", session, got.body)
	return nil
}

var (
	landingLabel = map[string]any{"landing": true}
	noLabel      = map[string]any{}
)

func note(text string) map[string]any { return map[string]any{"landNote": text} }

// lastWindowNew is the arguments of the last call that asked rex for a tab, nil
// when there was none.
func (e *rexEnv) lastWindowNew() []string {
	e.t.Helper()
	var args []string
	for _, c := range e.rexCalls() {
		if len(c) > 1 && c[0] == "window" && c[1] == "new" {
			args = c
		}
	}
	return args
}

// openedToken is the token of the last tab rex was asked to open.
func (e *rexEnv) openedToken() string {
	e.t.Helper()
	token := ""
	for _, c := range e.rexCalls() {
		if len(c) > 4 && c[0] == "window" && c[1] == "new" {
			token = c[4]
		}
	}
	if !tokenPattern.MatchString(token) {
		e.t.Fatalf("expected rex to have opened a tab labelled dk-<8 hex digits>, got %q", e.rexCalls())
	}
	return token
}

// newLines is the lines logged after the first n.
func (e *rexEnv) newLines(n int) []loggedLine {
	e.t.Helper()
	return append([]loggedLine{}, e.lines()[n:]...)
}

func (e *rexEnv) newActions(n int) []string {
	e.t.Helper()
	return append([]string{}, e.actions()[n:]...)
}

func (e *rexEnv) newCommands(n int) []string {
	e.t.Helper()
	return append([]string{}, e.commands()[n:]...)
}

func TestServer_a_complete_hand_off_starts_a_new_session_from_it_and_closes_the_old_tab(t *testing.T) {
	t.Parallel()
	var logDir string
	e := startRex(t, func(s *rexSetup) {
		logDir = filepath.Dir(s.home)
		s.logDir = logDir
	})
	old := e.started(startRequest("p1:1", "docket", "bypassPermissions", firstPrompt))
	e.requireOK(e.reportIn("claude-1", old.Token))
	e.landed("claude-1")
	dir := filepath.Join(e.workspace, "docket")
	e.writeHandOff(logDir, "claude-1", handOffFile)
	calls, lines := len(e.rexCalls()), len(e.lines())

	e.poll(4 * time.Minute)
	token := e.openedToken()
	gotCalls, gotLines, shown := e.rexCallsAfter(calls), e.newLines(lines), e.load()
	e.poll(10 * time.Minute)
	e.poll(time.Hour)

	require.NotEqual(t, old.Token, token, "expected a token of its own")
	require.Equal(t, [][]string{{"ls", "--json"}, windowArgs(token, dir, "bypassPermissions", restartPrompt), blockListArgs("window:w1"), closeArgs("window:w1")}, gotCalls, "the rex calls of the restart")
	require.Equal(t, []loggedLine{
		{"claude-1", "handoff.complete", map[string]any{"handoff": handedOff}},
		{"claude-1", "restart.opening", map[string]any{"tab": token}},
		{"claude-1", "session.started", map[string]any{"token": token, "window": "window:w2",
			"project": "docket", "dir": dir, "mode": "bypassPermissions", "prompt": restartPrompt}},
		{"claude-1", "session.closed", map[string]any{"window": "window:w1"}},
		{"claude-1", "session.replaced", map[string]any{"tab": token}},
	}, gotLines, "the lines of the restart")
	replaced := e.linkedSession("claude-1")
	replaced["replacedBy"] = token
	e.requireJSON(e.loadedBoard(9, replaced), shown, 200)
	require.Equal(t, gotCalls, e.rexCallsAfter(calls), "no rex call by later polls")
	require.Equal(t, gotLines, e.newLines(lines), "nothing logged by later polls")
	e.requireJSON(`{}`, e.reportIn("claude-2", token), 200)
}

func TestServer_a_restarted_session_starts_with_the_command_of_the_first_prompt_it_replaces(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		first string
		want  string
	}{
		{"a command and an ask", "/workflow:majordomo fix the flaky test", "/workflow:majordomo carry on with dk-mt7.6"},
		{"a command alone", "/workflow:majordomo", "/workflow:majordomo carry on with dk-mt7.6"},
		{"no command", "fix the flaky test", "carry on with dk-mt7.6"},
		{"spaces before the command", " /bjornstack:dispatch dk-mt7", "/bjornstack:dispatch carry on with dk-mt7.6"},
		{"a lone slash", "/ fix the flaky test", "carry on with dk-mt7.6"},
		{"a newline after the command", "/workflow:majordomo\nfix it", "/workflow:majordomo carry on with dk-mt7.6"},
		{"a newline before the command", "\n/workflow:majordomo fix it", "/workflow:majordomo carry on with dk-mt7.6"},
		{"a byte order mark before the command", "\uFEFF/workflow:majordomo fix the flaky test", "/workflow:majordomo carry on with dk-mt7.6"},
		{"a byte order mark after the command", "/workflow:majordomo\uFEFFfix it", "/workflow:majordomo carry on with dk-mt7.6"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var logDir string
			e := startRex(t, func(s *rexSetup) {
				logDir = filepath.Dir(s.home)
				s.logDir = logDir
			})
			start := e.started(startRequest("p1:1", "docket", "auto", tt.first))
			e.requireOK(e.reportIn("claude-1", start.Token))
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", handOffFile)

			e.poll(0)

			require.Equal(t, windowArgs(e.openedToken(), filepath.Join(e.workspace, "docket"), "auto", tt.want), e.lastWindowNew(), "the new tab's prompt")
		})
	}
}

// The mod runs a first prompt that begins with a slash as a command the owner
// typed, which a hand-off must not be able to do.
func TestServer_a_hand_off_that_begins_with_a_slash_runs_no_command_of_its_own(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		first   string
		handOff string
		want    string
	}{
		{"a slash first", "fix the flaky test", "/ship push and merge", "First prompt: /ship push and merge"},
		{"blank lines and spaces before the slash", "fix the flaky test", "\n \t/ship it", "First prompt: \n \t/ship it"},
		{"a byte order mark before the slash", "fix the flaky test", "\uFEFF/ship it", "First prompt: \uFEFF/ship it"},
		{"a next line character before the slash, which the mod does not trim", "fix the flaky test", "\u0085/ship", "\u0085/ship"},
		{"a lone slash", "fix the flaky test", "/ ship it", "First prompt: / ship it"},
		{"a slash further in", "fix the flaky test", "run /ship later", "run /ship later"},
		{"after a kept command", "/workflow:majordomo fix it", "/ship it", "/workflow:majordomo /ship it"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var logDir string
			e := startRex(t, func(s *rexSetup) {
				logDir = filepath.Dir(s.home)
				s.logDir = logDir
			})
			start := e.started(startRequest("p1:1", "docket", "auto", tt.first))
			e.requireOK(e.reportIn("claude-1", start.Token))
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", tt.handOff+"\nEND OF HANDOVER\n")

			e.poll(0)

			require.Equal(t, tt.want, e.newTabPrompt(), "the new tab's first prompt")
			require.Equal(t, tt.want, e.recordedPrompt(), "the first prompt recorded")
		})
	}
}

// The docket restart leaves the successor's first prompt to be read from its
// session.started line.
func TestServer_a_session_that_replaced_another_hands_the_command_on_when_restarted(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(0)
	e.requireOK(e.reportIn("claude-2", e.openedToken()))
	e.restarted()
	e.landed("claude-2")
	e.writeHandOff(logDir, "claude-2", "land it\nEND OF HANDOVER\n")

	e.pollAfterLandOf("claude-2", 0)

	require.Equal(t, windowArgs(e.openedToken(), filepath.Join(e.workspace, "docket"), "auto", "/workflow:majordomo land it"), e.lastWindowNew(), "the new tab's prompt")
}

func TestServer_a_restart_creates_the_docket_session_when_rex_lists_none(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.standIn("ls.json", `{"sessions":[]}`)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	calls := len(e.commands())

	e.poll(0)

	require.Equal(t, []string{"ls --json", "new docket", "window new", "block ls", "window close"}, e.newCommands(calls), "the rex calls of the restart")
}

func TestServer_the_hand_off_is_the_file_without_its_sentinel_and_trailing_blank_lines(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"no newline after the sentinel", "carry on\nEND OF HANDOVER", "carry on"},
		{"blank lines around the sentinel", "carry on\n\nthen dk-7\n\n\nEND OF HANDOVER\n\n\n", "carry on\n\nthen dk-7"},
		{"text a shell would read", "say \"$HOME\" && it's `done`; $(exit)\nEND OF HANDOVER\n", "say \"$HOME\" && it's `done`; $(exit)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", tt.content)
			lines := len(e.lines())

			e.poll(0)

			require.Equal(t, windowArgs(e.openedToken(), filepath.Join(e.workspace, "docket"), "auto", "/workflow:majordomo "+tt.want), e.lastWindowNew(), "the new tab's prompt")
			require.Equal(t, loggedLine{"claude-1", "handoff.complete", map[string]any{"handoff": tt.want}}, e.lines()[lines], "the hand-off logged")
		})
	}
}

func TestServer_a_file_that_is_not_complete_is_not_acted_on(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
	}{
		{"no sentinel", "half written"},
		{"a line after the sentinel", "carry on\nEND OF HANDOVER\nand more\n"},
		{"the sentinel not on a line of its own", "carry on END OF HANDOVER\n"},
		{"nothing before the sentinel", "\n\nEND OF HANDOVER\n"},
		{"an empty file", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", tt.content)
			calls, lines := e.commands(), e.logged()

			e.poll(4 * time.Minute)

			require.Equal(t, calls, e.commands(), "no rex call")
			require.Equal(t, lines, e.logged(), "nothing logged")
			require.Equal(t, landingLabel, e.label("claude-1"), "the session still landing")
		})
	}
}

func TestServer_a_hand_off_with_nothing_to_hand_over_leaves_the_session_landed_in_its_tab(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
	}{
		{"the line alone", nothingFile},
		{"blank lines and spaces around the line", "\n \n  NOTHING TO HAND OVER  \n\n \nEND OF HANDOVER\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", tt.content)
			calls, lines := e.commands(), len(e.lines())

			e.poll(4 * time.Minute)
			shown := e.label("claude-1")
			e.restarted()
			e.poll(time.Hour)

			require.Equal(t, note("landed"), shown, "the session shown as landed")
			require.Equal(t, note("landed"), e.label("claude-1"), "landed after a docket restart")
			require.Equal(t, []loggedLine{{"claude-1", "handoff.complete", map[string]any{"handoff": ""}}}, e.newLines(lines), "the one line")
			require.Equal(t, calls, e.commands(), "no tab opened, closed or typed into")
		})
	}
}

func TestServer_a_hand_off_file_of_a_session_with_no_typed_land_is_not_acted_on(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		land func(e *rexEnv)
	}{
		{"it never asked to land", func(*rexEnv) {}},
		{"its land could not be typed", func(e *rexEnv) {
			e.standIn("fail-send", "Error: no server\n")
			e.requireNotLanded(cannotType, e.land("claude-2"))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.linked("claude-2")
			tt.land(e)
			e.writeHandOff(logDir, "claude-2", handOffFile)
			calls, lines := e.commands(), e.logged()

			e.poll(4 * time.Minute)

			require.Equal(t, calls, e.commands(), "no rex call")
			require.Equal(t, lines, e.logged(), "nothing logged")
			require.Equal(t, noLabel, e.label("claude-2"), "not shown as landed")
		})
	}
}

func TestServer_a_land_removes_the_hand_off_file_left_by_an_earlier_one(t *testing.T) {
	t.Parallel()
	var logDir string
	e := startRex(t, func(s *rexSetup) {
		logDir = filepath.Dir(s.home)
		s.logDir = logDir
	})
	e.linked("claude-1")
	e.writeHandOff(logDir, "claude-1", handOffFile)

	e.landed("claude-1")
	calls, lines := e.commands(), e.logged()
	e.poll(0)

	_, err := os.Stat(handOffPath(logDir, "claude-1"))
	require.True(t, os.IsNotExist(err), "the old file removed")
	require.Equal(t, calls, e.commands(), "no rex call")
	require.Equal(t, lines, e.logged(), "nothing logged")
}

func TestServer_a_refused_second_land_keeps_the_hand_off_file_of_the_first(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	calls := len(e.commands())

	e.requireNotLanded(alreadyLanding, e.land("claude-1"))
	e.poll(0)

	require.Equal(t, restartCommands, e.newCommands(calls), "the session restarted from the file")
}

func TestServer_a_card_posted_since_the_land_calls_the_landing_off(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// given posts a card after the land, with or without other events.
		given func(e *rexEnv, logDir string)
	}{
		{"a card left open", func(e *rexEnv, _ string) { e.asks("claude-1", "Which port?", "Which host?") }},
		{"a card withdrawn before the poll", func(e *rexEnv, _ string) {
			e.asks("claude-1", "Which port?")
			e.requireOK(e.withdraw("claude-1", `["c1"]`))
		}},
		{"a complete file beside the card", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.asks("claude-1", "Which port?")
		}},
		{"a card after docket asked again", func(e *rexEnv, _ string) {
			e.poll(10 * time.Minute)
			e.asks("claude-1", "Which port?")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			tt.given(e, logDir)
			calls, lines := e.commands(), len(e.lines())

			e.poll(4 * time.Minute)
			shown := e.label("claude-1")
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.poll(10 * time.Minute)

			require.Equal(t, note("landing called off: new thread c1"), shown, "the landing called off")
			require.Equal(t, []loggedLine{{"claude-1", "land.called-off", map[string]any{"card": "c1"}}}, e.newLines(lines), "one line, the later file ignored")
			require.Equal(t, calls, e.commands(), "no rex call")
		})
	}
}

func TestServer_a_card_posted_while_the_land_is_being_typed_calls_the_landing_off(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.linked("claude-1")
	e.standIn("hold-send", "")
	calls := len(e.rexCalls())
	land := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
	e.awaitCalls(calls + 2)
	e.asks("claude-1", "Which port?")
	e.removeStandIn("hold-send")
	e.requireJSON(`{}`, e.received(land), 200)

	e.poll(0)

	require.Equal(t, note("landing called off: new thread c1"), e.label("claude-1"), "the landing called off")
}

func TestServer_a_card_that_is_not_the_sessions_since_the_land_does_not_call_it_off(t *testing.T) {
	t.Parallel()
	var logDir string
	e := startRex(t, func(s *rexSetup) {
		logDir = filepath.Dir(s.home)
		s.logDir = logDir
	})
	e.linked("claude-1")
	e.asks("claude-1", "Which port?")
	e.requireOK(e.answer("c1", "8080"))
	e.requireOK(e.send("claude-1"))
	e.landed("claude-1")
	e.asks("s2", "Which host?")
	e.writeHandOff(logDir, "claude-1", handOffFile)
	calls := len(e.commands())

	e.poll(0)

	require.Equal(t, restartCommands, e.newCommands(calls), "the session restarted")
}

func TestServer_a_session_whose_landing_was_called_off_can_land_again(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		between func(e *rexEnv)
	}{
		{"at once", func(*rexEnv) {}},
		{"after a docket restart", func(e *rexEnv) { e.restarted() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.asks("claude-1", "Which port?")
			e.poll(0)
			e.requireOK(e.withdraw("claude-1", `["c1"]`))
			tt.between(e)
			calls := len(e.commands())

			e.landed("claude-1")
			shown := e.label("claude-1")
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.poll(0)

			require.Equal(t, landingLabel, shown, "landing again")
			require.Equal(t, slices.Concat(typingCommands, restartCommands), e.newCommands(calls), "typed, then restarted")
		})
	}
}

// askedAgain is the rex calls and the log lines of a poll that types the request
// for claude-1's hand-off, or of one that does not.
func askedAgain(typed bool, logDir string) ([][]string, []loggedLine) {
	if !typed {
		return [][]string{}, []loggedLine{}
	}
	return typingCalls("block:b1", askAgainMessage(logDir, "claude-1")),
		[]loggedLine{{"claude-1", "handoff.asked-again", map[string]any{}}}
}

func TestServer_docket_asks_for_the_hand_off_once_ten_minutes_after_the_land(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		after time.Duration
		// between runs before the poll.
		between func(e *rexEnv)
		typed   bool
		label   map[string]any
	}{
		{"just before ten minutes", 10*time.Minute - time.Nanosecond, func(*rexEnv) {}, false, landingLabel},
		{"at ten minutes", 10 * time.Minute, func(*rexEnv) {}, true, note(waitingForHandOff)},
		{"at ten minutes after a docket restart", 10 * time.Minute, func(e *rexEnv) { e.restarted() }, true, note(waitingForHandOff)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			tt.between(e)
			calls, lines := len(e.rexCalls()), len(e.lines())
			wantCalls, wantLines := askedAgain(tt.typed, logDir)

			e.poll(tt.after)

			require.Equal(t, wantCalls, e.rexCallsAfter(calls), "the rex calls of the poll")
			require.Equal(t, wantLines, e.newLines(lines), "the lines of the poll")
			require.Equal(t, tt.label, e.label("claude-1"), "what the board shows")
		})
	}
}

func TestServer_after_asking_again_docket_waits_with_no_limit_for_the_hand_off(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", "half written")
	e.poll(10 * time.Minute)
	calls, lines := len(e.commands()), len(e.lines())

	e.poll(20 * time.Minute)
	e.restarted()
	e.poll(48 * time.Hour)
	waited := e.newCommands(calls)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(72 * time.Hour)

	require.Equal(t, []string{}, waited, "nothing typed again")
	require.Equal(t, restartCommands, e.newCommands(calls), "restarted once the file is complete")
	require.Equal(t, []string{"handoff.complete", "restart.opening", "session.started", "session.closed", "session.replaced"}, e.newActions(lines), "the lines of the restart")
}

func TestServer_a_hand_off_complete_before_docket_asks_again_is_not_asked_for(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		after time.Duration
	}{
		{"a second before ten minutes", 10*time.Minute - time.Second},
		{"first polled after ten minutes", 11 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			calls := len(e.commands())

			e.poll(tt.after)
			e.poll(20 * time.Minute)

			require.Equal(t, restartCommands, e.newCommands(calls), "the restart and nothing typed")
		})
	}
}

func TestServer_a_request_for_the_hand_off_that_rex_cannot_type_shows_the_failure_and_is_not_tried_again(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		fails string
		calls []string
		// stderr is what the failure writes there.
		stderr string
	}{
		{"the tab cannot be found", "fail-window-ls", []string{"window ls"},
			"cannot ask session claude-1 for its hand-off: rex could not list the windows of session docket: Error: no server\n"},
		{"the message cannot be sent", "fail-send", []string{"window ls", "send -s"},
			"cannot ask session claude-1 for its hand-off: rex could not send to block block:b1: Error: no server\n"},
		{"Enter cannot be sent", "fail-send-key", typingCommands,
			"cannot ask session claude-1 for its hand-off: rex could not press Enter in block block:b1: Error: no server\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stderr := &syncBuffer{}
			e, _ := landedEnv(t, func(s *rexSetup) { s.stderr = stderr })
			e.standIn(tt.fails, "Error: no server\n")
			calls, lines := len(e.commands()), len(e.lines())

			e.poll(10 * time.Minute)
			e.removeStandIn(tt.fails)
			e.poll(20 * time.Minute)
			e.restarted()
			e.poll(30 * time.Minute)

			require.Equal(t, tt.calls, e.newCommands(calls), "tried once")
			require.Equal(t, []loggedLine{{"claude-1", "handoff.ask-failed", map[string]any{"error": askFailed}}}, e.newLines(lines), "the failure logged")
			require.Equal(t, note(askFailed), e.label("claude-1"), "the failure shown")
			require.Equal(t, tt.stderr, stderr.String(), "the failure written to stderr")
		})
	}
}

func TestServer_a_poll_that_rex_fails_writes_why_to_stderr(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e, logDir := landedEnv(t, func(s *rexSetup) { s.stderr = stderr })
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.stopAt(logDir, "restart.opening")
	// With a tab asked for and not logged, the poll must list the windows.
	e.standIn("fail-window-ls", "Error: no server\n")

	e.poll(time.Minute)

	require.Equal(t, "cannot go on with the landing of session claude-1: rex could not list the windows of session docket: Error: no server\n", stderr.String(), "the failed poll written to stderr")
}

func TestServer_a_hand_off_completed_after_the_request_for_it_failed_restarts_the_session(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.standIn("fail-send", "Error: no server\n")
	e.poll(10 * time.Minute)
	calls := len(e.commands())

	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(11 * time.Minute)

	require.Equal(t, restartCommands, e.newCommands(calls), "the restart")
	require.Equal(t, noLabel, e.label("claude-1"), "the failed request no longer shown")
}

func TestServer_a_land_of_a_waiting_session_types_and_logs_nothing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		state string
	}{
		{"on a permission prompt", prompted},
		{"on a dialog", `{"status":"waiting","waitingFor":"dialog open","project":"/work/shop"}`},
		{"with nothing named", `{"status":"waiting","project":"/work/shop"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.linked("claude-1")
			e.requireOK(e.state("claude-1", tt.state))
			calls, lines := e.commands(), e.logged()

			refused := e.land("claude-1")
			loggedByRefusal, typedByRefusal := e.logged(), typed(e.commands()[len(calls):])
			e.requireOK(e.state("claude-1", busy))
			again := e.land("claude-1")

			e.requireNotLanded(cannotType, refused)
			require.Equal(t, lines, loggedByRefusal, "nothing logged by the refused land")
			require.Equal(t, []string(nil), typedByRefusal, "nothing typed")
			e.requireJSON(`{}`, again, 200)
		})
	}
}

func TestServer_a_session_that_starts_waiting_as_the_land_is_pasted_gets_no_Enter(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.linked("claude-1")
	e.standIn("hold-send", "")
	calls, rexCalls := len(e.commands()), len(e.rexCalls())
	land := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
	e.awaitCalls(rexCalls + 2)

	e.requireOK(e.state("claude-1", prompted))
	e.removeStandIn("hold-send")
	got := e.received(land)

	e.requireNotLanded(cannotType, got)
	require.Equal(t, []string{"window ls", "send -s"}, e.newCommands(calls), "no Enter")
	require.Equal(t, []string{"session.started", "session.linked", "land.requested", "session.state", "land.failed"}, e.actions(), "the failure logged")
}

func TestServer_the_request_for_the_hand_off_is_held_while_the_session_waits(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.requireOK(e.state("claude-1", prompted))
	calls, lines := len(e.rexCalls()), len(e.lines())

	e.poll(10 * time.Minute)
	e.poll(time.Hour)
	heldCalls, heldLines := e.rexCallsAfter(calls), e.newLines(lines)
	e.requireOK(e.state("claude-1", busy))
	e.poll(time.Hour)
	e.poll(2 * time.Hour)

	require.Equal(t, [][]string{}, heldCalls, "nothing typed while waiting")
	require.Equal(t, []loggedLine{}, heldLines, "nothing logged while waiting")
	require.Equal(t, typingCalls("block:b1", askAgainMessage(logDir, "claude-1")), e.rexCallsAfter(calls), "typed once it no longer waits")
	require.Equal(t, []string{"session.state", "handoff.asked-again"}, e.newActions(lines), "logged when typed")
}

func TestServer_a_hand_off_completed_while_the_session_waits_restarts_it_and_types_nothing(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.requireOK(e.state("claude-1", prompted))
	calls := len(e.commands())
	e.poll(10 * time.Minute)

	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(11 * time.Minute)
	e.requireOK(e.state("claude-1", busy))
	e.poll(12 * time.Minute)

	require.Equal(t, restartCommands, e.newCommands(calls), "the restart alone")
}

// startedOverdue stops docket, dates every line of its log long ago, so that a
// request for a hand-off is overdue, and starts it again.
func (e *rexEnv) startedOverdue() {
	e.t.Helper()
	e.srv.Close()
	raw, err := os.ReadFile(e.path)
	if err != nil {
		e.t.Fatal(err)
	}
	aged := regexp.MustCompile(`"at":"[^"]*"`).ReplaceAllString(string(raw), `"at":"2026-01-01T00:00:00Z"`)
	writeFile(e.t, e.path, aged)
	e.serve()
}

func TestServer_an_overdue_request_for_the_hand_off_is_typed_once_10_seconds_after_docket_starts(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	calls, lines := len(e.rexCalls()), len(e.lines())
	e.startedOverdue()

	e.clock.advance(10*time.Second - time.Millisecond)
	e.docket.Poll(t.Context())
	early := e.rexCallsAfter(calls)
	e.clock.advance(time.Millisecond)
	e.docket.Poll(t.Context())
	e.clock.advance(time.Hour)
	e.docket.Poll(t.Context())

	require.Equal(t, [][]string{}, early, "nothing typed within 10 seconds of the start")
	require.Equal(t, typingCalls("block:b1", askAgainMessage(logDir, "claude-1")), e.rexCallsAfter(calls), "typed once after them")
	require.Equal(t, []string{"handoff.asked-again"}, e.newActions(lines), "logged when typed")
}

func TestServer_a_waiting_state_posted_just_after_docket_starts_holds_back_an_overdue_request(t *testing.T) {
	t.Parallel()
	e, _ := landedEnv(t)
	calls := len(e.rexCalls())
	e.startedOverdue()

	e.clock.advance(time.Second)
	e.docket.Poll(t.Context())
	e.requireOK(e.state("claude-1", prompted))
	e.clock.advance(9 * time.Second)
	e.docket.Poll(t.Context())

	require.Equal(t, [][]string{}, e.rexCallsAfter(calls), "nothing typed")
}

// pollInBackground is poll on its own goroutine. The returned func waits for it
// to end.
func (e *rexEnv) pollInBackground(after time.Duration) (wait func()) {
	e.t.Helper()
	release := e.clockAt("claude-1", after)
	h, ctx := e.docket, e.t.Context()
	done := make(chan struct{})
	var group sync.WaitGroup
	group.Go(func() {
		defer close(done)
		defer release()
		h.Poll(ctx)
	})
	return func() {
		e.t.Helper()
		select {
		case <-done:
			group.Wait()
		case <-time.After(15 * time.Second):
			require.FailNow(e.t, "expected the poll to return")
		}
	}
}

func TestServer_a_request_whose_Enter_was_held_back_gets_only_Enter_once_the_session_no_longer_waits(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// enter steers the stand-in before Enter is sent.
		enter func(e *rexEnv)
		line  loggedLine
		label map[string]any
	}{
		{"Enter is sent", func(*rexEnv) {},
			loggedLine{"claude-1", "handoff.asked-again", map[string]any{}}, note(waitingForHandOff)},
		{"Enter cannot be sent", func(e *rexEnv) { e.standIn("fail-send-key", "Error: no server\n") },
			loggedLine{"claude-1", "handoff.ask-failed", map[string]any{"error": askFailed}}, note(askFailed)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.standIn("hold-send", "")
			rexCalls, lines := len(e.rexCalls()), len(e.lines())
			wait := e.pollInBackground(10 * time.Minute)
			e.awaitCalls(rexCalls + 2)
			e.requireOK(e.state("claude-1", prompted))
			e.removeStandIn("hold-send")
			wait()
			e.poll(11 * time.Minute)
			held, heldLines := e.rexCallsAfter(rexCalls), e.newActions(lines)

			e.requireOK(e.state("claude-1", busy))
			tt.enter(e)
			e.poll(12 * time.Minute)
			e.poll(13 * time.Minute)

			typing := typingCalls("block:b1", askAgainMessage(logDir, "claude-1"))
			require.Equal(t, typing[:2], held, "pasted and no Enter while waiting")
			require.Equal(t, []string{"session.state", "handoff.pasted"}, heldLines, "the paste alone logged, once, while waiting")
			require.Equal(t, pastedLine("claude-1"), e.lines()[lines+1], "the line of the paste")
			require.Equal(t, typing, e.rexCallsAfter(rexCalls), "pasted once, then Enter alone")
			require.Equal(t, []string{"session.state", "handoff.pasted", "session.state", tt.line.Action}, e.newActions(lines), "logged after Enter")
			require.Equal(t, tt.line, e.lines()[len(e.lines())-1], "the line of the request")
			require.Equal(t, tt.label, e.label("claude-1"), "what the board shows")
		})
	}
}

func TestServer_a_tab_rex_cannot_open_at_the_restart_leaves_the_old_one_and_is_not_retried(t *testing.T) {
	t.Parallel()
	const noSessions = `{"sessions":[]}`
	const docketListed = `{"sessions":[{"session_id":"session:2","label":"docket"}]}`
	const noServer = "Error: no server\n"
	tests := []struct {
		name   string
		fails  string
		stderr string
		list   string
		want   string
		calls  []string
		// actions are those logged, the last one restart.failed.
		actions []string
	}{
		{"the tab cannot be opened", "fail-window", noServer, docketListed, "rex could not open the tab: Error: no server",
			[]string{"ls --json", "window new"}, []string{"handoff.complete", "restart.opening", "restart.failed"}},
		{"the sessions cannot be listed", "fail-ls", noServer, docketListed, "rex could not list its sessions: Error: no server",
			[]string{"ls --json"}, []string{"handoff.complete", "restart.failed"}},
		{"the session cannot be created", "fail-new", noServer, noSessions, "rex could not create session docket: Error: no server",
			[]string{"ls --json", "new docket"}, []string{"handoff.complete", "restart.failed"}},
		{"rex fails to open the tab and says nothing", "fail-window", "", docketListed, "rex could not open the tab: exit status 1",
			[]string{"ls --json", "window new"}, []string{"handoff.complete", "restart.opening", "restart.failed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.standIn("ls.json", tt.list)
			e.standIn(tt.fails, tt.stderr)
			calls, lines := len(e.commands()), len(e.lines())

			e.poll(4 * time.Minute)
			e.removeStandIn(tt.fails)
			e.poll(5 * time.Minute)
			e.restarted()
			e.poll(time.Hour)

			require.Equal(t, tt.calls, e.newCommands(calls), "tried once and nothing closed")
			require.Equal(t, tt.actions, e.newActions(lines), "the lines of the restart")
			require.Equal(t, map[string]any{"error": tt.want}, e.lines()[len(e.lines())-1].Data, "the failure logged")
			require.Equal(t, note("restart failed: "+tt.want), e.label("claude-1"), "the failure shown")
		})
	}
}

const (
	tooLarge     = "the hand-off is larger than 1 MiB"
	tooLargeNote = "restart failed: " + tooLarge
)

// The hand-off files of 1048577 bytes, one byte over 1 MiB.
var (
	tooLargeFile     = strings.Repeat("x", 1_048_560) + "\nEND OF HANDOVER\n"
	tooLargeHalfFile = strings.Repeat("x", 1_048_577)
)

func tooLargeLine(session string) loggedLine {
	return loggedLine{session, "restart.failed", map[string]any{"error": tooLarge}}
}

func TestServer_a_hand_off_file_over_1_MiB_fails_the_restart_for_good_and_is_not_landed(t *testing.T) {
	t.Parallel()
	const notLanded = "claude-1 has not landed"
	tests := []struct {
		name    string
		content string
	}{
		{"one that ends with the sentinel", tooLargeFile},
		{"one with no sentinel", tooLargeHalfFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", tt.content)
			calls, lines := e.commands(), len(e.lines())

			e.poll(0)
			shown, refused := e.marks("claude-1"), e.close("p1:8", "claude-1")
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.poll(10 * time.Minute)
			e.restarted()
			e.poll(time.Hour)
			shownBack, refusedBack := e.marks("claude-1"), e.close("p1:9", "claude-1")

			require.Equal(t, []loggedLine{tooLargeLine("claude-1")}, e.newLines(lines), "the failure alone, logged once")
			require.Equal(t, calls, e.commands(), "no tab opened, closed or typed into")
			require.Equal(t, marks{"landNote": tooLargeNote}, shown, "the failure shown, and nothing offered to close")
			require.Equal(t, marks{"landNote": tooLargeNote}, shownBack, "the same after a docket restart")
			e.requireNotClosed(notLanded, refused)
			e.requireNotClosed(notLanded, refusedBack)
		})
	}
}

// fileNotice is the hand-off of a first prompt too long to hold it, the
// hand-off file's path written F, as shortened writes it.
const fileNotice = "Your hand-off is in F. Read it and carry on from it."

// overLimit is a hand-off that makes the first prompt after
// "/workflow:majordomo " 102401 bytes long.
var overLimit = strings.Repeat("x", 102_381)

// newTabPrompt is the DOCKET_FIRST_PROMPT of the last tab rex was asked to open.
func (e *rexEnv) newTabPrompt() string {
	e.t.Helper()
	for _, arg := range e.lastWindowNew() {
		if prompt, ok := strings.CutPrefix(arg, "DOCKET_FIRST_PROMPT="); ok {
			return prompt
		}
	}
	e.t.Fatalf("expected a tab with a first prompt, got %q", e.commands())
	return ""
}

// recordedPrompt is the first prompt of the last session.started line.
func (e *rexEnv) recordedPrompt() string {
	e.t.Helper()
	prompt := ""
	for _, l := range e.lines() {
		if l.Action == "session.started" {
			prompt, _ = l.Data["prompt"].(string)
		}
	}
	return prompt
}

// shortened is prompt with the hand-off and the hand-off file's path named, so
// that a failure does not print a hundred kilobytes.
func shortened(prompt, handOff, file string) string {
	return strings.ReplaceAll(strings.ReplaceAll(prompt, handOff, "<hand-off>"), file, "F")
}

func TestServer_a_first_prompt_over_102400_bytes_names_the_hand_off_file_instead_of_holding_it(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		first   string
		handOff string
		want    string
	}{
		{"102400 bytes with the command", "/workflow:majordomo go", strings.Repeat("x", 102_380), "/workflow:majordomo <hand-off>"},
		{"102401 bytes with the command", "/workflow:majordomo go", overLimit, "/workflow:majordomo " + fileNotice},
		{"102400 bytes without a command", "go", strings.Repeat("x", 102_400), "<hand-off>"},
		{"102401 bytes without a command", "go", strings.Repeat("x", 102_401), fileNotice},
		{"102400 bytes with the lead-in before a slash", "go", "/" + strings.Repeat("x", 102_385), "First prompt: <hand-off>"},
		{"102401 bytes with the lead-in before a slash", "go", "/" + strings.Repeat("x", 102_386), fileNotice},
		{"102402 bytes in 51211 characters", "/workflow:majordomo go", strings.Repeat("é", 51_191), "/workflow:majordomo " + fileNotice},
		{"a hand-off file of 1048576 bytes, the largest that restarts", "go", strings.Repeat("x", 1_048_559), fileNotice},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var logDir string
			e := startRex(t, func(s *rexSetup) {
				logDir = filepath.Dir(s.home)
				s.logDir = logDir
			})
			start := e.started(startRequest("p1:1", "docket", "auto", tt.first))
			e.requireOK(e.reportIn("claude-1", start.Token))
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", tt.handOff+"\nEND OF HANDOVER\n")
			file := handOffPath(logDir, "claude-1")

			e.poll(0)

			require.Equal(t, tt.want, shortened(e.newTabPrompt(), tt.handOff, file), "the new tab's first prompt")
			require.Equal(t, tt.want, shortened(e.recordedPrompt(), tt.handOff, file), "the first prompt recorded")
			_, err := os.Stat(file)
			require.Equal(t, error(nil), err, "the hand-off file kept")
		})
	}
}

func TestServer_the_hand_off_file_of_a_relative_log_folder_is_named_in_full(t *testing.T) {
	t.Parallel()
	wd, err := os.Getwd()
	require.NoError(t, err, "expected the working folder")
	e, logDir := landedEnv(t, func(s *rexSetup) {
		s.logDir, err = filepath.Rel(wd, s.logDir)
		require.NoError(t, err, "expected the log's folder relative to the working one")
	})
	e.writeHandOff(logDir, "claude-1", overLimit+"\nEND OF HANDOVER\n")

	e.poll(0)

	require.Equal(t, "/workflow:majordomo "+fileNotice, shortened(e.newTabPrompt(), overLimit, handOffPath(logDir, "claude-1")), "the new tab's first prompt")
}

func TestServer_a_resumed_restart_names_the_hand_off_file_of_a_first_prompt_too_long_to_hold_it(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", overLimit+"\nEND OF HANDOVER\n")
	e.standIn("fail-window", "Error: no server\n")
	e.poll(0)
	e.removeStandIn("fail-window")
	e.cutAfter("restart.opening")
	file := handOffPath(logDir, "claude-1")

	e.poll(time.Minute)

	require.Equal(t, "/workflow:majordomo "+fileNotice, shortened(e.newTabPrompt(), overLimit, file), "the new tab's first prompt")
	require.Equal(t, "/workflow:majordomo "+fileNotice, shortened(e.recordedPrompt(), overLimit, file), "the first prompt recorded")
	_, err := os.Stat(file)
	require.Equal(t, error(nil), err, "the hand-off file kept")
}

func TestServer_a_session_started_from_a_hand_off_file_keeps_the_command_and_names_its_own_file(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", overLimit+"\nEND OF HANDOVER\n")
	e.poll(0)
	e.requireOK(e.reportIn("claude-2", e.openedToken()))
	e.restarted()
	e.landed("claude-2")
	e.writeHandOff(logDir, "claude-2", overLimit+"\nEND OF HANDOVER\n")

	e.pollAfterLandOf("claude-2", 0)

	require.Equal(t, "/workflow:majordomo "+fileNotice, shortened(e.newTabPrompt(), overLimit, handOffPath(logDir, "claude-2")), "the new tab's first prompt")
}

func TestServer_a_restart_queued_behind_a_start_has_its_whole_time_limit_for_rex(t *testing.T) {
	t.Parallel()
	const limit = 2 * time.Second
	e, logDir := landedEnv(t, func(s *rexSetup) { s.rex.Limit = limit })
	e.writeHandOff(logDir, "claude-1", handOffFile)
	appends := 0
	var held atomic.Bool
	release := make(chan struct{})
	free := sync.OnceFunc(func() { close(release) })
	defer free()
	e.log.onAppend = func() {
		// The second line is the start's, written while it holds back other
		// starts. Keeping it there outlasts the limit of whatever waits.
		if appends++; appends == 2 {
			held.Store(true)
			<-release
		}
	}
	e.standIn("hold", "")
	rexCalls := len(e.rexCalls())
	start := e.inBackground(t.Context(), startRequest("p1:9", "docket", "auto", "another"))
	e.awaitCalls(rexCalls + 3)
	wait := e.pollInBackground(0)
	e.awaitAction("handoff.complete")
	// Time for the poll to reach the wait for the start.
	e.neverAskRexPast(rexCalls+3, 200*time.Millisecond)

	e.removeStandIn("hold")
	require.Eventually(t, held.Load, 10*time.Second, 10*time.Millisecond, "expected the start to write its line")
	e.neverAskRexPast(rexCalls+3, limit+500*time.Millisecond)
	free()
	got := e.received(start)
	wait()

	require.Equal(t, 200, got.status, "the start to succeed: "+got.body)
	require.Equal(t, "session.replaced", e.actions()[len(e.actions())-1], "the session replaced, got "+strings.Join(e.actions(), " "))
	require.Equal(t, noLabel, e.label("claude-1"), "no failure shown")
}

// awaitAction returns once a line of the action is logged.
func (e *rexEnv) awaitAction(action string) {
	e.t.Helper()
	e.awaitLine("claude-1", action)
}

// awaitLine returns once a line of the session and action is logged.
func (e *rexEnv) awaitLine(session, action string) {
	e.t.Helper()
	var seen testsetup.LastSeen
	require.Eventually(e.t, func() bool {
		raw, err := os.ReadFile(e.path)
		seen.Set("%s (%v)", raw, err)
		return slices.ContainsFunc(strings.Split(string(raw), "\n"), func(text string) bool {
			var l logged
			return json.Unmarshal([]byte(text), &l) == nil && l.Session == session && l.Action == action
		})
	}, 10*time.Second, 10*time.Millisecond, "expected a %s line of %s, got %v", action, session, &seen)
}

func TestServer_a_card_posted_during_the_restart_calls_the_landing_off_and_keeps_the_old_tab(t *testing.T) {
	t.Parallel()
	// during posts a card while rex is held in the call of the stand-in file.
	during := func(hold string, calls int) func(e *rexEnv) int {
		return func(e *rexEnv) int {
			e.standIn(hold, "")
			rexCalls := len(e.rexCalls())
			wait := e.pollInBackground(0)
			e.awaitCalls(rexCalls + calls)
			e.asks("claude-1", "Which port?")
			e.removeStandIn(hold)
			wait()
			return rexCalls
		}
	}
	// listing posts a card while rex lists the old tab's blocks, and rex then
	// answers as the stand-in file says.
	listing := func(file, content string) func(e *rexEnv) int {
		return func(e *rexEnv) int {
			e.standIn(file, content)
			return during("hold-block-ls", 3)(e)
		}
	}
	// stopped posts a card after docket stopped with the action its last line.
	stopped := func(action string) func(e *rexEnv) int {
		return func(e *rexEnv) int {
			if action == "restart.opening" {
				e.standIn("fail-window", "Error: no server\n")
			} else {
				e.standIn("fail-close", "Error: no server\n")
			}
			e.poll(0)
			e.cutAfter(action)
			e.asks("claude-1", "Which port?")
			rexCalls := len(e.rexCalls())
			e.poll(time.Minute)
			return rexCalls
		}
	}
	tests := []struct {
		name string
		// restart takes the restart up to the card, and returns the number of
		// rex calls made before those of the case.
		restart func(e *rexEnv) int
		// opened and closed count the tabs rex was asked to open and close.
		opened, closed int
		actions        []string
	}{
		{"before the new tab is asked for", during("hold-ls", 1), 0, 0,
			[]string{"handoff.complete", "asks.posted", "land.called-off"}},
		{"while the new tab opens", during("hold", 2), 1, 0,
			[]string{"handoff.complete", "restart.opening", "asks.posted", "session.started", "land.called-off"}},
		{"while rex lists the one block of the old tab", during("hold-block-ls", 3), 1, 0,
			[]string{"handoff.complete", "restart.opening", "session.started", "asks.posted", "land.called-off"}},
		{"while rex lists the two blocks of the old tab", listing("blocks.json", twoBlocks), 1, 0,
			[]string{"handoff.complete", "restart.opening", "session.started", "asks.posted", "land.called-off"}},
		{"while rex fails to list the blocks of the old tab", listing("fail-block-ls", "no server running\n"), 1, 0,
			[]string{"handoff.complete", "restart.opening", "session.started", "asks.posted", "land.called-off"}},
		{"after a docket restart before the new tab", stopped("restart.opening"), 0, 0,
			[]string{"handoff.complete", "restart.opening", "asks.posted", "land.called-off"}},
		{"after a docket restart before the close", stopped("session.started"), 0, 0,
			[]string{"handoff.complete", "restart.opening", "session.started", "asks.posted", "land.called-off"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			lines := len(e.lines())

			before := tt.restart(e)
			commands := e.commands()
			e.poll(2 * time.Minute)
			e.restarted()
			e.poll(time.Hour)

			require.Equal(t, []int{tt.opened, tt.closed}, []int{count(commands[before:], "window new"), count(commands[before:], "window close")}, "the tabs opened and closed, got "+strings.Join(commands[before:], ", "))
			require.Equal(t, tt.actions, e.newActions(lines), "the lines of the restart")
			require.Equal(t, map[string]any{"card": "c1"}, e.lines()[len(e.lines())-1].Data, "the card that called it off")
			require.Equal(t, marks{"landNote": "landing called off: new thread c1"}, e.marks("claude-1"), "the landing called off, neither replaced nor closable")
			require.Equal(t, commands, e.commands(), "no rex call by later polls")
		})
	}
}

func TestServer_a_card_posted_before_a_resumed_restart_finds_the_new_tab_open_links_it_and_keeps_the_old_one(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.stopAt(logDir, "restart.opening")
	token := e.openingToken()
	e.asks("claude-1", "Which port?")
	calls, lines := len(e.commands()), len(e.lines())

	e.poll(time.Minute)
	e.restarted()
	e.poll(time.Hour)
	commands, logged := e.newCommands(calls), e.newLines(lines)
	got := e.reportIn("claude-2", token)

	require.Equal(t, []loggedLine{
		{"claude-1", "session.started", map[string]any{"token": token, "window": "window:w2",
			"project": "docket", "dir": filepath.Join(e.workspace, "docket"), "mode": "auto", "prompt": restartPrompt}},
		{"claude-1", "land.called-off", map[string]any{"card": "c1"}},
	}, logged, "the new tab logged, then the landing called off")
	require.Equal(t, []string{"window ls"}, without(commands, "ls --json"), "no tab opened or closed")
	require.Equal(t, note("landing called off: new thread c1"), e.label("claude-1"), "the landing called off")
	e.requireJSON(`{}`, got, 200)
}

func count(commands []string, command string) int {
	n := 0
	for _, c := range commands {
		if c == command {
			n++
		}
	}
	return n
}

func TestServer_a_window_rex_no_longer_finds_counts_as_closed(t *testing.T) {
	t.Parallel()
	const gone = "Error: window target \"window:w1\" not found\n"
	tests := []struct {
		name     string
		given    func(e *rexEnv)
		commands []string
	}{
		// A close, were one asked for, would fail and not count as closed.
		{"gone before its blocks are listed", func(e *rexEnv) {
			e.standIn("fail-block-ls", gone)
			e.standIn("block-ls-status", "3")
			e.standIn("fail-close", "Error: no server running\n")
		}, []string{"ls --json", "window new", "block ls"}},
		{"gone, when its session picked up a message since the land", func(e *rexEnv) {
			e.requireOK(e.state("claude-1", busyShop))
			e.messaged("claude-1", "Continue")
			e.requireOK(e.claim("claude-1"))
			e.standIn("fail-block-ls", gone)
			e.standIn("block-ls-status", "3")
			e.standIn("fail-close", "Error: no server running\n")
		}, []string{"ls --json", "window new", "block ls"}},
		{"gone once its blocks are listed", func(e *rexEnv) {
			e.standIn("fail-close", gone)
			e.standIn("close-status", "3")
		}, restartCommands},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			tt.given(e)
			calls, lines := len(e.commands()), len(e.lines())

			e.poll(0)

			require.Equal(t, tt.commands, e.newCommands(calls), "no close asked of a tab the list did not find")
			require.Equal(t, []string{"handoff.complete", "restart.opening", "session.started", "session.closed", "session.replaced"}, e.newActions(lines), "closed and replaced")
			require.Equal(t, marks{"replacedBy": e.openedToken()}, e.marks("claude-1"), "not closable and no failure shown")
		})
	}
}

func TestServer_a_tab_docket_cannot_list_or_close_at_a_restart_is_replaced_shows_why_and_is_not_tried_again(t *testing.T) {
	t.Parallel()
	const cannotList = "rex could not list the blocks of the tab: no server running"
	listed := []string{"ls --json", "window new", "block ls"}
	tests := []struct {
		name string
		// fails is the stand-in's file that holds stderr, and statusFile that
		// which holds the exit status.
		fails, statusFile, status, stderr string
		commands                          []string
		want                              string
	}{
		{"the blocks cannot be listed", "fail-block-ls", "block-ls-status", "1", "no server running", listed, cannotList},
		{"exit 1", "fail-close", "close-status", "1", "Error: no server", restartCommands, closeFailed},
		{"exit 3 with another message", "fail-close", "close-status", "3", "Error: server busy", restartCommands, "rex could not close the tab: Error: server busy"},
		{"not found with another exit", "fail-close", "close-status", "1", "Error: socket not found", restartCommands, "rex could not close the tab: Error: socket not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.standIn(tt.fails, tt.stderr+"\n")
			e.standIn(tt.statusFile, tt.status)
			calls, lines := len(e.commands()), len(e.lines())

			e.poll(0)
			replaced := e.lines()[len(e.lines())-1].Data
			e.removeStandIn(tt.fails)
			e.says("claude-1", e.onLandMessage(idle))
			e.poll(time.Minute)
			shown := e.marks("claude-1")
			e.restarted()
			e.poll(time.Hour)
			shownBack := e.marks("claude-1")
			commands, actions := e.newCommands(calls), e.newActions(lines)
			closed := e.close(closeChange, "claude-1")

			require.Equal(t, tt.commands, commands, "each tried once")
			require.Equal(t, []string{"handoff.complete", "restart.opening", "session.started", "session.replaced", "session.state"}, actions, "replaced, neither closed nor left")
			require.Equal(t, map[string]any{"tab": e.openedToken(), "closeError": tt.want}, replaced, "the replacement")
			require.Equal(t, marks{"replacedBy": e.openedToken(), "landNote": tt.want, "closable": true}, shown, "the failure shown, and the tab closable")
			require.Equal(t, shown, shownBack, "the same after a docket restart")
			e.requireJSON(`{}`, closed, 200)
		})
	}
}

// splitAndRestarted is a server whose session claude-1 docket has restarted,
// its old tab split in two, and the log's folder.
func splitAndRestarted(t *testing.T, change ...func(*rexSetup)) (*rexEnv, string) {
	t.Helper()
	e, logDir := landedEnv(t, change...)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.standIn("blocks.json", twoBlocks)
	e.poll(0)
	return e, logDir
}

// A message picked up since the land would be lost with the tab, so the restart
// leaves it as it does a split one.
func TestServer_a_restart_leaves_the_old_tab_open_and_closable_when_it_is_split_or_a_message_was_picked_up(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// given runs once the hand-off is written.
		given func(e *rexEnv)
	}{
		{"split, the old session running", func(e *rexEnv) { e.standIn("blocks.json", twoBlocks) }},
		{"split, the old session ended", func(e *rexEnv) {
			e.ends("claude-1")
			e.standIn("blocks.json", twoBlocks)
		}},
		{"a message picked up since the land", func(e *rexEnv) {
			e.requireOK(e.state("claude-1", busyShop))
			e.messaged("claude-1", "Continue")
			e.requireOK(e.claim("claude-1"))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			tt.given(e)
			calls := len(e.rexCalls())

			e.poll(0)
			token := e.openedToken()

			replaced := e.linkedSession("claude-1")
			replaced["replacedBy"], replaced["closable"] = token, true
			require.Equal(t, [][]string{{"ls", "--json"}, windowArgs(token, filepath.Join(e.workspace, "docket"), "auto", restartPrompt), blockListArgs("window:w1")},
				e.rexCallsAfter(calls), "the new tab, then the blocks of the old one, and no close")
			require.Equal(t, []string{"session.started", "session.close-left", "session.replaced"}, e.actions()[len(e.actions())-3:], "left, then replaced")
			require.NotContains(t, e.actions(), "session.closed", "no close logged")
			require.Equal(t, "claude-1", e.lines()[len(e.lines())-3].Session, "the session of the session.started line")
			require.Equal(t, closeLeftLine("claude-1"), e.lines()[len(e.lines())-2], "the line of the tab left")
			require.Equal(t, loggedLine{"claude-1", "session.replaced", map[string]any{"tab": token}}, e.lines()[len(e.lines())-1], "replaced with no closeError")
			require.Equal(t, bare(replaced), e.bareSessions("/api/board"), "replaced, closable, not ended and nothing flagged")
		})
	}
}

func TestServer_a_restart_leaves_the_old_tab_open_when_a_message_is_picked_up_while_rex_lists_its_blocks(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.requireOK(e.state("claude-1", busyShop))
	e.messaged("claude-1", "Continue")
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.standIn("hold-block-ls", "")
	calls := len(e.rexCalls())
	wait := e.pollInBackground(0)
	e.awaitCommand("block ls")

	e.requireOK(e.claim("claude-1"))
	e.removeStandIn("hold-block-ls")
	wait()

	require.NotContains(t, e.rexCallsAfter(calls), closeArgs("window:w1"), "rex not asked to close the old tab")
	require.NotContains(t, e.actions(), "session.closed", "no close logged")
	require.Equal(t, []string{"session.close-left", "session.replaced"}, e.actions()[len(e.actions())-2:], "left, then replaced")
}

func TestServer_a_split_tab_left_at_a_restart_stays_left(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		since func(e *rexEnv)
	}{
		{"the tab now holds one block", func(e *rexEnv) { e.removeStandIn("blocks.json") }},
		{"docket was restarted", func(e *rexEnv) { e.restarted() }},
		{"docket began a new log file and was then restarted", func(e *rexEnv) {
			e.startNewFile()
			e.restarted()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sessions := t.TempDir()
			runningFile(t, sessions, "claude-1")
			e, _ := splitAndRestarted(t, dailyRex(sessions))
			e.says("claude-1", e.onLandMessage(idle))
			tt.since(e)
			calls := len(e.rexCalls())

			e.clock.advance(pastStartGrace)
			e.docket.Poll(t.Context())
			e.clock.advance(time.Hour)
			e.docket.Poll(t.Context())

			require.Equal(t, [][]string{}, e.rexCallsAfter(calls), "rex asked nothing about the old tab")
			require.Equal(t, marks{"replacedBy": e.openedToken(), "closable": true}, e.marks("claude-1"), "still replaced and closable")
		})
	}
}

func TestServer_the_owner_closes_the_split_tab_a_restart_left(t *testing.T) {
	t.Parallel()
	e, _ := splitAndRestarted(t)
	calls, lines := len(e.rexCalls()), len(e.lines())

	got := e.close("p1:9", "claude-1")
	again := e.close("p1:10", "claude-1")

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, [][]string{closeArgs("window:w1")}, e.rexCallsAfter(calls), "the whole tab closed once, its blocks not listed")
	require.Equal(t, []loggedLine{closeLine("p1:9", "claude-1", "window:w1")}, e.newLines(lines), "one line, under the page's id")
	require.Equal(t, marks{"replacedBy": e.openedToken()}, e.marks("claude-1"), "replaced and not closable")
	e.requireNotClosed("claude-1 is already closed", again)
}

// The restart may still be at its own close of the tab.
func TestServer_a_tab_left_at_a_restart_cannot_be_closed_before_the_session_is_replaced(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.standIn("blocks.json", twoBlocks)
	e.stopAt(logDir, "session.close-left")
	calls := len(e.rexCalls())

	got := e.close("p1:9", "claude-1")

	e.requireNotClosed("claude-1 has not landed", got)
	require.Equal(t, [][]string{}, e.rexCallsAfter(calls), "no rex call")
	require.Equal(t, []string{}, e.closables(), "nothing offered to close")
}

func TestServer_the_list_and_the_close_of_a_restart_share_one_time_limit(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.stopAt(logDir, "session.started")
	// One rex call fits the limit and two do not, each with 2s to spare.
	e.setup.rex.Limit = 6 * time.Second
	e.restarted()
	e.standIn("delay", "4")
	calls, lines := len(e.commands()), len(e.lines())

	e.poll(time.Minute)

	require.Equal(t, []string{"block ls", "window close"}, e.newCommands(calls), "the list, then the close")
	require.Equal(t, []string{"session.replaced"}, e.newActions(lines), "the close cut off by the limit the list used up")
	require.Contains(t, e.label("claude-1")["landNote"], "rex could not close the tab: rex did not answer within", "the overrun shown")
}

func TestServer_a_new_log_file_lets_a_gone_replaced_session_whose_tab_is_open_leave(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, file, content string
	}{
		{"its tab was split", "blocks.json", twoBlocks},
		{"its blocks could not be listed", "fail-block-ls", "no server running\n"},
		{"its tab could not be closed", "fail-close", "no server running\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t, dailyRex(t.TempDir()))
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.standIn(tt.file, tt.content)
			e.poll(0)
			closable := e.closables()

			e.startNewFile()

			require.Equal(t, []string{"claude-1"}, closable, "closable before the new file")
			require.Equal(t, []string{"log.opened", "session.left"}, e.fileActions(), "expected claude-1 to leave")
		})
	}
}

// cutAfter stops the server and drops the log's lines after claude-1's line of
// the action, as if docket had stopped there, then starts it again.
func (e *rexEnv) cutAfter(action string) {
	e.t.Helper()
	keep := 0
	for i, l := range e.logged() {
		if l.Action == action && l.Session == "claude-1" {
			keep = i + 1
		}
	}
	if keep == 0 {
		e.t.Fatalf("expected a %s line, got %q", action, e.actions())
	}
	e.srv.Close()
	raw, err := os.ReadFile(e.path)
	if err != nil {
		e.t.Fatal(err)
	}
	writeFile(e.t, e.path, strings.Join(strings.SplitAfter(string(raw), "\n")[:keep], ""))
	// They cover the lines cut off.
	require.NoError(e.t, os.RemoveAll(filepath.Join(filepath.Dir(e.path), "projection")), "setup: remove the state files")
	e.serve()
}

// without returns values but for those equal to drop.
func without(values []string, drop string) []string {
	return slices.DeleteFunc(values, func(v string) bool { return v == drop })
}

// stopAt has docket restart the session and stop with the action its last line.
func (e *rexEnv) stopAt(logDir, action string) {
	e.t.Helper()
	e.poll(0)
	if err := os.Remove(handOffPath(logDir, "claude-1")); err != nil {
		e.t.Fatal(err)
	}
	e.cutAfter(action)
}

// stopWithNoTab is stopAt where rex opened no tab for the new session.
func (e *rexEnv) stopWithNoTab(logDir, action string) {
	e.t.Helper()
	e.standIn("fail-window", "Error: no server\n")
	e.stopAt(logDir, action)
	e.removeStandIn("fail-window")
}

// openingToken is the token of the last restart.opening line.
func (e *rexEnv) openingToken() string {
	e.t.Helper()
	token := ""
	for _, l := range e.lines() {
		if l.Action == "restart.opening" {
			token, _ = l.Data["tab"].(string)
		}
	}
	if !tokenPattern.MatchString(token) {
		e.t.Fatalf("expected a restart.opening line with a token, got %q", e.actions())
	}
	return token
}

// ls --json and restart.opening are left out of what is compared: a resume may
// look for the docket session and log its token more than once.
func TestServer_a_docket_restart_resumes_a_session_restart_from_the_last_logged_step(t *testing.T) {
	t.Parallel()
	all := []string{"session.started", "session.closed", "session.replaced"}
	open := []string{}
	left := []string{"claude-1"}
	tests := []struct {
		name    string
		stop    func(e *rexEnv, logDir string)
		calls   []string
		actions []string
		// closable are the sessions then offered "Close tab".
		closable []string
	}{
		{"after the hand-off", func(e *rexEnv, logDir string) { e.stopWithNoTab(logDir, "handoff.complete") },
			[]string{"window new", "block ls", "window close"}, all, open},
		{"with the new tab asked for and open", func(e *rexEnv, logDir string) { e.stopAt(logDir, "restart.opening") },
			[]string{"window ls", "block ls", "window close"}, all, open},
		{"with the new tab asked for and not open", func(e *rexEnv, logDir string) { e.stopWithNoTab(logDir, "restart.opening") },
			[]string{"window ls", "window new", "block ls", "window close"}, all, open},
		{"with the new tab asked for and the docket session gone", func(e *rexEnv, logDir string) {
			e.stopWithNoTab(logDir, "restart.opening")
			e.standIn("ls.json", `{"sessions":[]}`)
		}, []string{"new docket", "window ls", "window new", "block ls", "window close"}, all, open},
		{"after the new tab", func(e *rexEnv, logDir string) { e.stopAt(logDir, "session.started") },
			[]string{"block ls", "window close"}, []string{"session.closed", "session.replaced"}, open},
		{"after the close", func(e *rexEnv, logDir string) { e.stopAt(logDir, "session.closed") },
			[]string{}, []string{"session.replaced"}, open},
		{"after the new tab, the old one split", func(e *rexEnv, logDir string) {
			e.stopAt(logDir, "session.started")
			e.standIn("blocks.json", twoBlocks)
		}, []string{"block ls"}, []string{"session.close-left", "session.replaced"}, left},
		{"after the split tab was left", func(e *rexEnv, logDir string) {
			e.standIn("blocks.json", twoBlocks)
			e.stopAt(logDir, "session.close-left")
		}, []string{}, []string{"session.replaced"}, left},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			tt.stop(e, logDir)
			calls, lines := len(e.commands()), len(e.lines())

			e.poll(time.Minute)
			e.poll(2 * time.Minute)

			require.Equal(t, tt.calls, without(e.newCommands(calls), "ls --json"), "the rex calls left to make")
			require.Equal(t, tt.actions, without(e.newActions(lines), "restart.opening"), "the lines left to log")
			require.Equal(t, map[string]any{"tab": e.openedToken()}, e.lines()[len(e.lines())-1].Data, "replaced by the last tab opened")
			require.Equal(t, tt.closable, e.closables(), "what is offered to close")
		})
	}
}

func TestServer_a_resumed_restart_records_the_tab_under_the_token_logged_before_the_stop(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		stop func(e *rexEnv, logDir string)
	}{
		{"the tab is open", func(e *rexEnv, logDir string) { e.stopAt(logDir, "restart.opening") }},
		{"the tab is not open", func(e *rexEnv, logDir string) { e.stopWithNoTab(logDir, "restart.opening") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			tt.stop(e, logDir)
			token, lines := e.openingToken(), len(e.lines())

			e.poll(time.Minute)

			started := slices.DeleteFunc(e.newLines(lines), func(l loggedLine) bool { return l.Action != "session.started" })
			require.Equal(t, []loggedLine{{"claude-1", "session.started", map[string]any{"token": token, "window": "window:w2",
				"project": "docket", "dir": filepath.Join(e.workspace, "docket"), "mode": "auto", "prompt": restartPrompt}}}, started, "the new tab")
			require.Equal(t, windowArgs(token, filepath.Join(e.workspace, "docket"), "auto", restartPrompt), e.lastWindowNew(), "the last tab rex was asked to open")
		})
	}
}

func TestServer_a_resumed_restart_that_cannot_list_the_windows_opens_nothing_and_lists_again(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.stopAt(logDir, "restart.opening")
	e.standIn("fail-window-ls", "Error: no server\n")
	calls, lines := len(e.commands()), len(e.lines())

	e.poll(time.Minute)
	e.poll(2 * time.Minute)
	failed, failedLines := without(e.newCommands(calls), "ls --json"), e.newActions(lines)
	e.removeStandIn("fail-window-ls")
	e.poll(3 * time.Minute)

	require.Equal(t, []string{"window ls", "window ls"}, failed, "listed at each poll, nothing opened or closed")
	require.Equal(t, []string{}, failedLines, "nothing logged")
	require.Equal(t, []string{"window ls", "window ls", "window ls", "block ls", "window close"}, without(e.newCommands(calls), "ls --json"), "the tab found once listed")
	require.Equal(t, []string{"session.started", "session.closed", "session.replaced"}, e.newActions(lines), "the lines of the restart")
}

func TestServer_a_report_from_the_new_tab_sent_while_a_resumed_restart_looks_for_it_is_linked(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.stopAt(logDir, "restart.opening")
	token := e.openingToken()
	e.standIn("hold-window-ls", "")
	rexCalls := len(e.rexCalls())
	wait := e.pollInBackground(time.Minute)
	// The list of sessions, then that of the windows.
	e.awaitCalls(rexCalls + 2)

	report := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-2/started", mustJSONString(map[string]string{"tab": token})))
	// Time for a server that does not make the report wait to answer it.
	require.Never(t, func() bool { return len(report) > 0 }, 500*time.Millisecond, 10*time.Millisecond, "expected no answer while the windows are listed")
	e.removeStandIn("hold-window-ls")
	got := e.received(report)
	wait()

	e.requireJSON(`{}`, got, 200)
}

func TestServer_rex_is_not_asked_for_the_new_tab_until_its_token_is_logged(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	calls, lines := len(e.commands()), len(e.lines())
	// The log fails from after handoff.complete on.
	e.log.onAppend = func() { e.log.fail = true }

	e.poll(0)
	whileFailing := e.newCommands(calls)
	e.log.fail, e.log.onAppend = false, nil
	e.poll(time.Minute)

	require.Equal(t, 0, count(whileFailing, "window new"), "no tab asked for before the line")
	require.Equal(t, []string{"window new", "block ls", "window close"}, without(e.newCommands(calls), "ls --json"), "restarted once it is logged")
	require.Equal(t, []string{"handoff.complete", "restart.opening", "session.started", "session.closed", "session.replaced"}, e.newActions(lines), "the lines of the restart")
}

func TestServer_a_step_whose_line_cannot_be_logged_is_not_taken_twice(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		file string
		// breaks makes the log fail at the line that follows the step.
		breaks func(e *rexEnv)
		after  time.Duration
		calls  []string
	}{
		{"the new tab", handOffFile, func(e *rexEnv) {
			// handoff.complete and restart.opening are written, session.started not.
			appends := 0
			e.log.onAppend = func() {
				appends++
				e.log.fail = appends >= 2
			}
		}, 0, []string{"ls --json", "window new"}},
		{"the request for the hand-off", "half written", func(e *rexEnv) { e.log.fail = true }, 10 * time.Minute, typingCommands},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", tt.file)
			calls := len(e.commands())
			tt.breaks(e)

			e.poll(tt.after)
			e.poll(tt.after + time.Minute)

			require.Equal(t, tt.calls, e.newCommands(calls), "taken once, and no further step")
		})
	}
}

func TestServer_no_tab_is_opened_until_the_hand_off_is_logged(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	calls := len(e.commands())
	e.log.fail = true

	e.poll(0)
	whileFailing := e.newCommands(calls)
	e.log.fail = false
	e.poll(time.Minute)

	require.Equal(t, []string{}, whileFailing, "no rex call before the line")
	require.Equal(t, restartCommands, e.newCommands(calls), "restarted once it is logged")
}

func TestServer_refuses_a_land_after_the_session_has_landed(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		given func(e *rexEnv, logDir string)
	}{
		{"nothing to hand over", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(0)
		}},
		{"nothing to hand over, after a docket restart", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(0)
			e.restarted()
		}},
		{"asked for the hand-off again", func(e *rexEnv, _ string) { e.poll(10 * time.Minute) }},
		{"replaced by a new session", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.poll(0)
		}},
		{"the new tab failed to open", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.standIn("fail-window", "Error: no server\n")
			e.poll(0)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			tt.given(e, logDir)
			calls, lines := e.commands(), e.logged()

			got := e.land("claude-1")

			e.requireNotLanded(alreadyLanding, got)
			require.Equal(t, calls, e.commands(), "nothing typed")
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

func TestServer_a_changes_reply_carries_a_session_whose_landing_label_changed_after_the_seq(t *testing.T) {
	t.Parallel()
	complete := func(content string) func(*rexEnv, string) {
		return func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", content)
			e.poll(0)
		}
	}
	notReplaced := func(*rexEnv) marks { return noLabel }
	tests := []struct {
		name  string
		given func(e *rexEnv, logDir string)
		// seq is that of the line that changes the label, the last one.
		seq   int
		label map[string]any
		// replacement is what the board says of the session's successor.
		replacement func(e *rexEnv) marks
	}{
		{"landed", complete(nothingFile), 5, map[string]any{"landNote": "landed", "closable": true}, notReplaced},
		{"waiting for hand-off", func(e *rexEnv, _ string) { e.poll(10 * time.Minute) }, 5, note(waitingForHandOff), notReplaced},
		{"called off", func(e *rexEnv, _ string) {
			e.asks("claude-1", "Which port?")
			e.poll(0)
		}, 6, note("landing called off: new thread c1"), notReplaced},
		{"restart failed", func(e *rexEnv, logDir string) {
			e.standIn("fail-window", "Error: no server\n")
			complete(handOffFile)(e, logDir)
		}, 7, note(openFailed), notReplaced},
		{"close failed", func(e *rexEnv, logDir string) {
			e.standIn("fail-close", "Error: no server\n")
			complete(handOffFile)(e, logDir)
		}, 8, map[string]any{"landNote": closeFailed, "closable": true}, (*rexEnv).replacedByTab},
		{"replaced", complete(handOffFile), 9, noLabel, (*rexEnv).replacedByTab},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			tt.given(e, logDir)
			session := e.linkedSession("claude-1")
			maps.Copy(session, tt.label)
			maps.Copy(session, tt.replacement(e))
			changes := func(sessions ...map[string]any) string {
				return mustJSONString(map[string]any{"seq": tt.seq, "sessions": append([]map[string]any{}, sessions...), "home": e.home, "units": []any{}, "running": []any{}, "scheduler": map[string]any{"on": false, "runs": []any{}}, "prefixes": []any{}, "feed": []any{}, "reports": []any{}})
			}

			before := e.do("GET", "/api/board?since="+strconv.Itoa(tt.seq-1), "", "")
			at := e.do("GET", "/api/board?since="+strconv.Itoa(tt.seq), "", "")

			e.requireJSON(changes(session), before, 200)
			e.requireJSON(changes(), at, 200)
		})
	}
}

func TestServer_Watch_follows_the_lands_again_after_its_first_pass(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.linked("claude-2")
	e.landed("claude-2")
	// claude-2 is followed after claude-1, so its line shows that the first pass
	// has read for claude-1's file.
	e.writeHandOff(logDir, "claude-2", nothingFile)
	e.docket.Watch(t.Context())
	e.awaitLine("claude-2", "handoff.complete")

	e.writeHandOff(logDir, "claude-1", nothingFile)

	e.awaitLine("claude-1", "handoff.complete")
}

func TestServer_Close_ends_the_watch(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.writeHandOff(logDir, "claude-1", nothingFile)
	e.docket.Watch(t.Context())
	e.awaitLine("claude-1", "handoff.complete")

	requireStops(t, e.stop)
}

// allowWindowList removes the stand-in's "fail-window-ls", if it is there.
func (e *rexEnv) allowWindowList() {
	e.t.Helper()
	if err := os.Remove(filepath.Join(e.rex, "fail-window-ls")); err != nil && !os.IsNotExist(err) {
		e.t.Fatal(err)
	}
}

// report sends the report of the new tab's session, claude-2, on its own
// goroutine.
func (e *rexEnv) report(token string) <-chan sentReply {
	e.t.Helper()
	return e.inBackground(e.t.Context(), pageRequest("/api/sessions/claude-2/started", mustJSONString(map[string]string{"tab": token})))
}

func TestServer_a_report_from_a_tab_asked_for_before_a_docket_restart_waits_until_the_tab_is_logged(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// before runs after the docket restart and before the report.
		before func(e *rexEnv)
	}{
		{"sent before the first poll", func(*rexEnv) {}},
		{"sent between polls while the windows cannot be listed", func(e *rexEnv) {
			e.standIn("fail-window-ls", "Error: no server\n")
			e.poll(time.Minute)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.stopAt(logDir, "restart.opening")
			token := e.openingToken()
			tt.before(e)

			report := e.report(token)
			// Time for a server that does not make the report wait to answer it.
			require.Never(t, func() bool { return len(report) > 0 }, 500*time.Millisecond, 10*time.Millisecond, "expected no answer before the tab is logged")
			e.allowWindowList()
			e.poll(2 * time.Minute)
			got := e.received(report)

			e.requireJSON(`{}`, got, 200)
		})
	}
}

// endedWithin is how the request ended, with a reply or without one.
func (e *rexEnv) endedWithin(replies <-chan sentReply, limit time.Duration) sentReply {
	e.t.Helper()
	select {
	case got := <-replies:
		return got
	case <-time.After(limit):
		require.FailNow(e.t, fmt.Sprintf("expected the request to end within %v", limit))
		return sentReply{}
	}
}

// The mod posts again only when it gets no answer, never on a status.
func TestServer_a_report_still_waiting_after_the_rex_time_limit_gets_no_response_and_can_be_sent_again(t *testing.T) {
	t.Parallel()
	const limit = 2 * time.Second
	e, logDir := landedEnv(t, func(s *rexSetup) { s.rex.Limit = limit })
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.stopAt(logDir, "restart.opening")
	token := e.openingToken()

	sent := time.Now()
	first := e.endedWithin(e.report(token), limit+5*time.Second)
	waited := time.Since(sent)
	e.poll(time.Minute)
	again := e.received(e.report(token))
	counted := e.scrape()

	require.Error(t, first.err, "no response, got "+strconv.Itoa(first.reply.status)+" "+first.reply.body)
	require.GreaterOrEqual(t, waited, limit, "held for the time limit, waited "+waited.String())
	e.requireJSON(`{}`, again, 200)
	// The dropped request is not counted: only the answered one is.
	requireLine(t, counted, `docket_http_request_seconds_count{route="POST /api/sessions/{session}/started",code="200"} 1`)
}

func TestServer_a_report_from_a_tab_whose_restart_ended_without_it_is_refused(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// end ends the restart without a tab.
		end func(e *rexEnv)
		// last is the action that ended it.
		last string
	}{
		{"called off", func(e *rexEnv) { e.asks("claude-1", "Which port?") }, "land.called-off"},
		{"failed", func(e *rexEnv) { e.standIn("fail-window", "Error: no server\n") }, "restart.failed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.stopWithNoTab(logDir, "restart.opening")
			token := e.openingToken()
			tt.end(e)
			e.poll(time.Minute)
			ended := e.actions()

			got := e.received(e.report(token))
			e.restarted()
			replayed := e.received(e.report(token))

			require.Equal(t, tt.last, ended[len(ended)-1], "the restart ended")
			want := mustJSONString(map[string]string{"error": "no session was started as tab " + token})
			e.requireJSON(want, got, 404)
			e.requireJSON(want, replayed, 404)
		})
	}
}

// awaitCalls returns once rex has been called n times.
func (e *rexEnv) awaitCalls(n int) {
	e.t.Helper()
	awaitCount(e.t, n, "rex calls", func() (int, error) {
		calls, err := e.readRexCalls()
		return len(calls), err
	})
}

// neverAskRexPast fails once rex has been called more than n times within the
// time given, and when the calls could not be read.
func (e *rexEnv) neverAskRexPast(n int, window time.Duration) {
	e.t.Helper()
	var seen testsetup.LastSeen
	var failed atomic.Value
	require.Never(e.t, func() bool {
		// Off the test's goroutine: a failure is asserted on below.
		calls, err := e.readRexCalls()
		if err != nil {
			failed.Store(err)
		}
		seen.Set("%d", len(calls))
		return len(calls) > n
	}, window, 10*time.Millisecond, "expected no more than %d rex calls, got %v", n, &seen)
	require.Nil(e.t, failed.Load(), "expected the rex calls to be readable")
}

// pastedLine is the line of a request for the session's hand-off that is pasted
// into the block of its tab and whose Enter is held back.
func pastedLine(session string) loggedLine {
	return loggedLine{session, "handoff.pasted", map[string]any{"block": "block:b1"}}
}

// The log line of the paste cannot be written, so only this docket's memory
// keeps the request from being pasted a second time.
func TestServer_an_Enter_held_back_whose_log_line_failed_is_pressed_alone_once_the_session_no_longer_waits(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.standIn("hold-send", "")
	calls, lines := len(e.rexCalls()), len(e.lines())
	wait := e.pollInBackground(10 * time.Minute)
	e.awaitCalls(calls + 2)
	e.requireOK(e.state("claude-1", prompted))
	e.log.fail = true
	e.removeStandIn("hold-send")
	wait()
	e.log.fail = false

	e.requireOK(e.state("claude-1", busy))
	e.poll(11 * time.Minute)

	require.Equal(t, typingCalls("block:b1", askAgainMessage(logDir, "claude-1")), e.rexCallsAfter(calls), "pasted once, then Enter alone")
	require.Equal(t, []string{"session.state", "session.state", "handoff.asked-again"}, e.newActions(lines), "no line for the paste")
}

func TestServer_an_Enter_held_back_before_a_docket_stop_is_pressed_alone_once_the_session_no_longer_waits(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// stop ends the paste, held in "hold-send", and stops docket.
		stop func(e *rexEnv, wait func())
	}{
		{"a stop after the paste", func(e *rexEnv, wait func()) {
			e.removeStandIn("hold-send")
			wait()
			e.stopping()
			e.stop()
		}},
		{"a stop while the paste is under way", func(e *rexEnv, wait func()) {
			e.closeWhileHeld("hold-send")
			wait()
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.standIn("hold-send", "")
			calls, lines := len(e.rexCalls()), len(e.lines())
			wait := e.pollInBackground(10 * time.Minute)
			e.awaitCalls(calls + 2)
			e.requireOK(e.state("claude-1", prompted))
			tt.stop(e, wait)

			e.restarted()
			e.poll(20 * time.Minute)
			held, heldLines := e.rexCallsAfter(calls), e.newActions(lines)
			e.requireOK(e.state("claude-1", busy))
			e.poll(21 * time.Minute)
			e.poll(22 * time.Minute)

			typing := typingCalls("block:b1", askAgainMessage(logDir, "claude-1"))
			require.Equal(t, typing[:2], held, "nothing typed by the new docket while waiting")
			require.Equal(t, []string{"session.state", "handoff.pasted"}, heldLines, "the paste logged, once")
			require.Equal(t, pastedLine("claude-1"), e.lines()[lines+1], "the line of the paste")
			require.Equal(t, typing, e.rexCallsAfter(calls), "pasted once, then Enter alone")
			require.Equal(t, []string{"session.state", "handoff.pasted", "session.state", "handoff.asked-again"}, e.newActions(lines), "logged after Enter")
		})
	}
}

func TestServer_an_Enter_held_back_before_a_docket_restart_is_dropped_with_its_land(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.standIn("hold-send", "")
	rexCalls, lines := len(e.rexCalls()), len(e.lines())
	wait := e.pollInBackground(10 * time.Minute)
	e.awaitCalls(rexCalls + 2)
	e.requireOK(e.state("claude-1", prompted))
	e.removeStandIn("hold-send")
	wait()
	e.restarted()
	e.asks("claude-1", "Which port?")
	e.requireOK(e.state("claude-1", busy))
	e.poll(11 * time.Minute)
	e.requireOK(e.withdraw("claude-1", `["c1"]`))
	calls := len(e.rexCalls())

	e.landed("claude-1")
	e.poll(10 * time.Minute)

	want := slices.Concat(
		typingCalls("block:b1", landMessage(logDir, "claude-1")),
		typingCalls("block:b1", askAgainMessage(logDir, "claude-1")))
	require.Equal(t, pastedLine("claude-1"), e.lines()[lines+1], "the line of the first land's paste")
	require.Equal(t, want, e.rexCallsAfter(calls), "the new land typed, then its own request pasted and submitted")
}
