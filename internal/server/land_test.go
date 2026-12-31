// Black-box budget: none; each test is one server rule of POST
// /api/sessions/{session}/land. The tool that posts it is tested in
// mod/hooks/tools.test.tsx.
//
// rex is the stand-in of start_test.go. Its "window ls" lists a window of its
// own and each window it opened, window:wN focused on block:bN. In its
// directory, "windows.json" replaces that list, a "fail-window-ls", "fail-send"
// or "fail-send-key" file holds the stderr text of that failing call, and
// "hold-window-ls" keeps "window ls", "hold-send" keeps "send" and
// "hold-send-key" keeps "send-key" running until it is removed.

package server_test

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
)

const (
	alreadyLanding = "Already landing."
	notStarted     = "Docket did not start this session, so it cannot land it."
	tabGone        = "Docket cannot find this session's tab."
	cannotType     = "Docket could not type into this session's tab."
	noWindows      = `{"windows":[{"window_id":"window:other","focused_block_id":"block:other"}]}`
)

func landMessage(logDir, session string) string {
	return "land the plane. This approves only the landings and pushes I have said yes to, and their cleanup; " +
		"a yes to landing on main covers its push unless I said no. When the landing is finished, write your hand-off to " + logDir + "/handovers/" + session +
		".md with the Write tool: only work the next session can start on without me, or the single line NOTHING TO HAND OVER when there is none. Before that, keep any notes worth having where the project keeps its work, and put what only I can do on my feed. Make the file's last line exactly: END OF HANDOVER"
}

// typingCalls are the rex calls of a land that types message into block.
func typingCalls(block, message string) [][]string {
	return [][]string{
		{"window", "ls", "-s", "docket", "--json"},
		{"send", "-s", "docket", "-b", block, "\x1b[200~" + message + "\x1b[201~"},
		{"send-key", "-s", "docket", "-b", block, "enter"},
	}
}

// startLand is startRex with the log's folder given to the server, and returns
// that folder.
func startLand(t *testing.T, change ...func(*rexSetup)) (*rexEnv, string) {
	t.Helper()
	var logDir string
	e := startRex(t, append([]func(*rexSetup){func(s *rexSetup) {
		logDir = filepath.Dir(s.home)
		s.logDir = logDir
	}}, change...)...)
	return e, logDir
}

func (e *rexEnv) land(session string) reply {
	e.t.Helper()
	return e.do("POST", "/api/sessions/"+session+"/land", "", `{}`)
}

func (e *rexEnv) landed(session string) {
	e.t.Helper()
	e.requireJSON(`{}`, e.land(session), 200)
}

func (e *rexEnv) requireNotLanded(want string, got reply) {
	e.t.Helper()
	e.requireJSON(mustJSONString(map[string]string{"error": want}), got, 409)
}

// asks has the session post an ask for each question.
func (e *rexEnv) asks(session string, questions ...string) {
	e.t.Helper()
	var asks []ask
	for _, q := range questions {
		asks = append(asks, okAsk(q))
	}
	got := e.postCall(okCall(asks...).with(func(c *call) {
		c.Session, c.Project = session, filepath.Join(e.workspace, "docket")
	}))
	require.Equal(e.t, 200, got.status, "the ask to be posted: "+got.body)
}

func (e *env) requireOK(got reply) {
	e.t.Helper()
	require.Equal(e.t, 200, got.status, "the card to change: "+got.body)
}

func (e *rexEnv) landingSession(session string) map[string]any {
	s := e.linkedSession(session)
	s["landing"] = true
	return s
}

// shownLandingSessions is the landing session when shown, else an empty list.
func (e *rexEnv) shownLandingSessions(shown bool, session string) []map[string]any {
	if !shown {
		return []map[string]any{}
	}
	return []map[string]any{e.landingSession(session)}
}

// rexCallsAfter lists the stand-in's calls after the first n.
func (e *rexEnv) rexCallsAfter(n int) [][]string {
	e.t.Helper()
	return append([][]string{}, e.rexCalls()[n:]...)
}

func TestServer_a_land_types_the_land_message_into_the_sessions_tab_and_shows_it_landing(t *testing.T) {
	t.Parallel()
	e, logDir := startLand(t)
	e.started(okStart())
	start := e.started(startRequest("p1:2", "docket", "auto", firstPrompt))
	e.requireOK(e.reportIn("claude-1", start.TabLabel))
	calls, lines := len(e.rexCalls()), len(e.lines())

	got := e.land("claude-1")

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, []loggedLine{
		{"claude-1", "land.requested", map[string]any{}},
		{"claude-1", "land.typed", map[string]any{}},
	}, e.lines()[lines:], "the lines of the land")
	require.Equal(t, typingCalls("block:b2", landMessage(logDir, "claude-1")), e.rexCallsAfter(calls), "the rex calls of the land")
	e.requireJSON(e.loadedBoard(5, e.landingSession("claude-1")), e.load(), 200)
}

func TestServer_the_land_message_names_a_relative_log_folder_in_full(t *testing.T) {
	t.Parallel()
	e := startRex(t, func(s *rexSetup) { s.logDir = "state" })
	e.linked("claude-1")
	wd, err := os.Getwd()
	require.NoError(t, err, "setup: find the working folder")
	calls := len(e.rexCalls())

	e.landed("claude-1")

	require.Equal(t, typingCalls("block:b1", landMessage(filepath.Join(wd, "state"), "claude-1")), e.rexCallsAfter(calls), "the message naming the absolute folder")
}

func TestServer_a_land_is_answered_only_once_land_typed_is_logged(t *testing.T) {
	t.Parallel()
	e, _ := startLand(t)
	e.linked("claude-1")
	appended, release := make(chan struct{}, 1), make(chan struct{})
	free := sync.OnceFunc(func() { close(release) })
	defer free()
	writes := 0
	e.log.onAppend = func() {
		// The second line of a land is land.typed.
		if writes++; writes == 2 {
			appended <- struct{}{}
			<-release
		}
	}

	replies := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
	require.Eventually(t, func() bool { return len(appended) > 0 }, 5*time.Second, 10*time.Millisecond, "expected the land to log two lines")
	// Time for a server that answers before the line is flushed to do so.
	require.Never(t, func() bool { return len(replies) > 0 }, 300*time.Millisecond, 10*time.Millisecond, "expected no answer while land.typed is being logged")
	free()
	got := e.received(replies)

	e.requireJSON(`{}`, got, 200)
}

func TestServer_a_land_goes_ahead_when_every_card_of_the_session_is_sent_or_withdrawn(t *testing.T) {
	t.Parallel()
	e, _ := startLand(t)
	e.linked("claude-1")
	e.asks("claude-1", "Which port?", "Which host?")
	e.requireOK(e.answer("c1", "8080"))
	e.requireOK(e.send("claude-1"))
	e.requireOK(e.withdraw("claude-1", `["c2"]`))
	e.asks("s2", "Another session's open card?")

	got := e.land("claude-1")

	e.requireJSON(`{}`, got, 200)
}

func TestServer_refuses_a_land(t *testing.T) {
	t.Parallel()
	gone := func(e *rexEnv) { e.standIn("windows.json", noWindows) }
	tests := []struct {
		name    string
		session string
		// given brings the linked session claude-1 to the state of the case.
		given func(e *rexEnv)
		want  string
	}{
		{"a card open", "claude-1", func(e *rexEnv) { e.asks("claude-1", "Which port?") },
			"Not landing: threads c1 (open) are still outstanding on the docket."},
		{"a card set aside", "claude-1", func(e *rexEnv) {
			e.asks("claude-1", "Which port?")
			e.requireOK(e.later("c1"))
		}, "Not landing: threads c1 (later) are still outstanding on the docket."},
		{"a card answered and not sent", "claude-1", func(e *rexEnv) {
			e.asks("claude-1", "Which port?")
			e.requireOK(e.answer("c1", "8080"))
		}, "Not landing: threads c1 (answered) are still outstanding on the docket."},
		{"two cards outstanding beside a sent one", "claude-1", func(e *rexEnv) {
			e.asks("claude-1", "Which port?", "Which host?", "Which name?")
			e.requireOK(e.answer("c1", "8080"))
			e.requireOK(e.send("claude-1"))
			e.requireOK(e.answer("c3", "8080"))
		}, "Not landing: threads c2 (open), c3 (answered) are still outstanding on the docket."},
		{"a tab rex no longer lists", "claude-1", gone, tabGone},
		{"a tab rex cannot be asked about", "claude-1", func(e *rexEnv) { e.standIn("fail-window-ls", "Error: no server\n") }, tabGone},
		{"a session docket did not start, with a card open", "s2", func(e *rexEnv) { e.asks("s2", "Which port?") }, notStarted},
		{"a session docket has never heard of", "s9", func(*rexEnv) {}, notStarted},
		{"cards outstanding before the tab gone", "claude-1", func(e *rexEnv) {
			e.asks("claude-1", "Which port?")
			gone(e)
		}, "Not landing: threads c1 (open) are still outstanding on the docket."},
		{"already landing before cards outstanding", "claude-1", func(e *rexEnv) {
			e.landed("claude-1")
			e.asks("claude-1", "Which port?")
		}, alreadyLanding},
		{"already landing before the tab gone", "claude-1", func(e *rexEnv) {
			e.landed("claude-1")
			gone(e)
		}, alreadyLanding},
		{"already landing after a restart", "claude-1", func(e *rexEnv) {
			e.landed("claude-1")
			e.restarted()
		}, alreadyLanding},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _ := startLand(t)
			e.linked("claude-1")
			tt.given(e)
			calls, lines := e.commands(), e.logged()

			got := e.land(tt.session)

			e.requireNotLanded(tt.want, got)
			require.Equal(t, lines, e.logged(), "nothing logged by the refused land")
			require.Equal(t, typed(calls), typed(e.commands()), "nothing typed by the refused land")
		})
	}
}

// The case that matters: the session ended in its tab, another one runs there
// now, and the ended one, resumed elsewhere, asks to land.
func TestServer_refuses_a_land_of_a_session_that_ended_since_it_last_reported_in(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// given takes claude-1, linked in the tab and then ended, to the state of
		// the case.
		given func(e *rexEnv, tab string)
	}{
		{"at once", func(*rexEnv, string) {}},
		{"after another session reported in from the tab", func(e *rexEnv, tab string) { e.requireOK(e.reportIn("claude-2", tab)) }},
		{"after an ask", func(e *rexEnv, _ string) {
			e.asks("claude-1", "Which port?")
			e.requireOK(e.withdraw("claude-1", `["c1"]`))
		}},
		{"after a docket restart", func(e *rexEnv, _ string) { e.restarted() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _ := startLand(t)
			start := e.linked("claude-1")
			e.ends("claude-1")
			tt.given(e, start.TabLabel)
			calls, lines := e.commands(), e.logged()

			got := e.land("claude-1")

			e.requireNotLanded(notStarted, got)
			require.Equal(t, calls, e.commands(), "no rex call")
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

func TestServer_an_ended_session_that_reports_in_again_from_its_tab_can_land(t *testing.T) {
	t.Parallel()
	stays := func(*rexEnv) {}
	tests := []struct {
		name string
		// before runs between the end and the report, after between the report and
		// the land.
		before func(e *rexEnv)
		after  func(e *rexEnv)
	}{
		{"at once", stays, stays},
		{"after a docket restart", (*rexEnv).restarted, stays},
		{"with a docket restart before the land", stays, (*rexEnv).restarted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _ := startLand(t)
			start := e.linked("claude-1")
			e.ends("claude-1")
			tt.before(e)
			lines := len(e.lines())

			e.requireOK(e.reportIn("claude-1", start.TabLabel))
			e.requireOK(e.reportIn("claude-1", start.TabLabel))
			logged := e.newLines(lines)
			tt.after(e)
			calls := len(e.commands())
			got := e.land("claude-1")

			require.Equal(t, []loggedLine{{"claude-1", "session.linked", map[string]any{"tab": start.TabLabel}}}, logged, "linked again, once")
			e.requireJSON(`{}`, got, 200)
			require.Equal(t, typingCommands, e.newCommands(calls), "the land message typed")
		})
	}
}

// typed is the rex commands that type into a tab.
func typed(commands []string) []string {
	var typed []string
	for _, c := range commands {
		if c == "send -s" || c == "send-key -s" {
			typed = append(typed, c)
		}
	}
	return typed
}

func TestServer_a_land_rex_cannot_type_logs_land_failed_and_can_be_asked_again(t *testing.T) {
	t.Parallel()
	sameServer := func(*rexEnv) {}
	tests := []struct {
		name  string
		fails string
		// before the land is asked again.
		before func(e *rexEnv)
		calls  []string
		// stderr is what the failed land writes there.
		stderr string
	}{
		{"the message cannot be sent", "fail-send", sameServer, []string{"window ls", "send -s"},
			"Docket could not type into this session's tab.: rex could not send to block block:b1: Error: no server\n"},
		{"Enter cannot be sent", "fail-send-key", sameServer, []string{"window ls", "send -s", "send-key -s"},
			"Docket could not type into this session's tab.: rex could not press Enter in block block:b1: Error: no server\n"},
		{"docket restarts after the failure", "fail-send", (*rexEnv).restarted, []string{"window ls", "send -s"},
			"Docket could not type into this session's tab.: rex could not send to block block:b1: Error: no server\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stderr := &syncBuffer{}
			e, _ := startLand(t, func(s *rexSetup) { s.stderr = stderr })
			e.linked("claude-1")
			e.standIn(tt.fails, "Error: no server\n")
			before := len(e.commands())

			failed := e.land("claude-1")
			calls, actions, shown, written := e.commands()[before:], e.actions(), e.load(), stderr.String()
			e.removeStandIn(tt.fails)
			tt.before(e)
			again := e.land("claude-1")

			e.requireNotLanded(cannotType, failed)
			require.Equal(t, tt.calls, calls, "the rex calls of the failed land")
			require.Equal(t, tt.stderr, written, "the failed land written to stderr")
			require.Equal(t, []string{"session.started", "session.linked", "land.requested", "land.failed"}, actions, "the failure logged")
			e.requireJSON(e.loadedBoard(4, e.linkedSession("claude-1")), shown, 200)
			e.requireJSON(`{}`, again, 200)
		})
	}
}

func TestServer_a_replayed_land_that_was_never_typed_leaves_the_session_not_landing(t *testing.T) {
	t.Parallel()
	e, _ := startLand(t)
	e.linked("claude-1")
	e.srv.Close()
	l, err := log.Open(e.path, logline.Turn, func(int, int) {})
	require.NoError(t, err, "setup: open the log")
	_, err = l.Append("claude-1", "land.requested", struct{}{})
	require.NoError(t, err, "setup: log a land never typed")

	e.serve()
	shown := e.load()
	got := e.land("claude-1")

	e.requireJSON(e.loadedBoard(3, e.linkedSession("claude-1")), shown, 200)
	e.requireJSON(`{}`, got, 200)
}

func TestServer_a_second_land_while_the_first_is_still_typing_is_refused(t *testing.T) {
	t.Parallel()
	e, _ := startLand(t)
	e.linked("claude-1")
	e.standIn("hold-send", "")
	before := len(e.commands())
	first := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
	e.awaitCommand("send -s")

	second := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
	// Time for the second call to arrive while the first is typing, and for a
	// server that lets it through to ask rex again.
	e.neverAskRexPast(before+2, 500*time.Millisecond)
	e.removeStandIn("hold-send")
	refused := e.received(second)
	got := e.received(first)

	e.requireNotLanded(alreadyLanding, refused)
	e.requireJSON(`{}`, got, 200)
	require.Equal(t, []string{"send -s", "send-key -s"}, typed(e.commands()[before:]), "the message typed once")
}

func TestServer_a_changes_reply_carries_a_session_that_began_landing_after_the_seq(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		since string
		shown bool
	}{
		{"landing typed after the seq", "3", true},
		{"landing typed at the seq", "4", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _ := startLand(t)
			e.linked("claude-1")
			e.landed("claude-1")

			got := e.do("GET", "/api/snapshot?since="+tt.since, "", "")

			sessions := e.shownLandingSessions(tt.shown, "claude-1")
			e.requireJSON(boardWith(4, map[string]any{"sessions": sessions, "home": e.home}), got, 200)
		})
	}
}

func TestServer_a_land_whose_request_cannot_be_logged_types_nothing(t *testing.T) {
	t.Parallel()
	e, _ := startLand(t)
	e.linked("claude-1")
	e.log.fail = true

	got := e.land("claude-1")

	e.requireJSON(`{"error":"cannot write the log: disk full"}`, got, 500)
	require.Equal(t, []string(nil), typed(e.commands()), "nothing typed")
}

func TestServer_a_land_typed_but_not_logged_as_typed_is_not_typed_again(t *testing.T) {
	t.Parallel()
	e, _ := startLand(t)
	e.linked("claude-1")
	// The log fails from after land.requested on, so land.typed cannot be written.
	e.log.onAppend = func() { e.log.fail = true }

	failed := e.land("claude-1")
	e.log.fail, e.log.onAppend = false, nil
	again := e.land("claude-1")

	e.requireJSON(`{"error":"cannot write the log: disk full"}`, failed, 500)
	e.requireNotLanded(alreadyLanding, again)
	require.Equal(t, []string{"send -s", "send-key -s"}, typed(e.commands()), "the message typed once")
}

func TestServer_a_card_posted_while_rex_looks_for_the_tab_refuses_the_land(t *testing.T) {
	t.Parallel()
	e, _ := startLand(t)
	e.linked("claude-1")
	e.standIn("hold-window-ls", "")
	rexCalls := len(e.rexCalls())
	land := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
	e.awaitCalls(rexCalls + 1)

	e.asks("claude-1", "Which port?")
	e.removeStandIn("hold-window-ls")
	got := e.received(land)

	e.requireNotLanded("Not landing: threads c1 (open) are still outstanding on the docket.", got)
	require.Equal(t, []string(nil), typed(e.commands()), "nothing typed")
	require.Equal(t, []string{"session.started", "session.linked", "asks.posted"}, e.actions(), "no land line logged")
}

// The hand-off file's place holds a folder that is not empty, which cannot be
// removed as a file is.
func TestServer_a_land_that_cannot_remove_the_old_hand_off_file_types_nothing(t *testing.T) {
	t.Parallel()
	e, logDir := startLand(t)
	e.linked("claude-1")
	e.writeInTemp(filepath.Join(handOffPath(logDir, "claude-1"), "kept"), "")
	lines := len(e.lines())

	got := e.land("claude-1")

	e.requireNotLanded(cannotType, got)
	require.Equal(t, []string(nil), typed(e.commands()), "nothing typed")
	require.Equal(t, []string{"land.requested", "land.failed"}, e.newActions(lines), "the failure logged")
}

func TestServer_refuses_a_session_id_that_is_not_one_before_linking_or_landing_it(t *testing.T) {
	t.Parallel()
	const badSession = "session must be 1 to 128 letters, digits, dots, underscores or hyphens"
	tests := []struct {
		name string
		post func(e *rexEnv, tab string) reply
	}{
		{"a report from its tab", func(e *rexEnv, tab string) reply { return e.reportIn("..%2Fvictim", tab) }},
		{"a land", func(e *rexEnv, _ string) reply { return e.land("..%2Fvictim") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _ := startLand(t)
			start := e.started(okStart())
			calls, lines := e.commands(), e.logged()

			got := tt.post(e, start.TabLabel)

			e.requireRefused(got, 400, badSession)
			require.Equal(t, calls, e.commands(), "no rex call")
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

func TestServer_refuses_a_land_that_is_not_posted_as_JSON(t *testing.T) {
	t.Parallel()
	e, _ := startLand(t)
	e.linked("claude-1")
	calls, lines := e.rexCalls(), e.logged()

	got := e.exec(request{method: "POST", path: "/api/sessions/claude-1/land", headers: map[string]string{"Content-Type": "text/plain"}, body: `{}`})

	e.requireRefused(got, 415, "Content-Type must be application/json")
	require.Equal(t, calls, e.rexCalls(), "no rex call")
	require.Equal(t, lines, e.logged(), "nothing logged")
}

// A poll calls a landing off before it takes the hand-off, so only a card posted
// between the two meets this refusal. A log holding that order meets it at start.
func TestServer_New_refuses_a_hand_off_logged_after_a_thread_posted_since_the_land(t *testing.T) {
	t.Parallel()
	e, _ := startLand(t)
	e.linked("claude-1")
	e.asks("claude-1", "Which port?", "Which host?")
	e.requireOK(e.withdraw("claude-1", `["c1","c2"]`))
	e.landed("claude-1")
	e.asks("claude-1", "Which name?")
	raw, err := os.ReadFile(e.path)
	require.NoError(t, err, "setup: read the log")
	seq := strconv.Itoa(len(e.lines()) + 1)
	handedOff := `{"seq":` + seq + `,"at":"2026-12-25T12:00:00Z","session":"claude-1","action":"handoff.complete","data":{"handoff":"Go on."}}` + "\n"

	got := refusedStart(t, string(raw)+handedOff)

	require.ErrorContains(t, got, "cannot read log line "+seq+": session claude-1 posted thread c3 since its land", "expected the start refused, naming the first thread since the land")
}
