// What a new log file does with the sessions: their state, the lines written
// after the file for a session it names no row of, and a new file started in
// the middle of a land or of a session's restart.

package server_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/logjson"
	"docket/internal/server"
)

const (
	busyState    = `{"status":"busy","lastMessage":"Running the migration","project":"/work/shop"}`
	waitingState = `{"status":"waiting","waitingFor":"permission prompt","lastMessage":"Running the migration","project":"/work/shop"}`
	idleState    = `{"status":"idle","lastMessage":"Done","project":"/work/shop"}`
	inputState   = `{"status":"waiting","waitingFor":"input needed","lastMessage":"Done","project":"/work/shop"}`
)

// stateData is what a session.state line says of the two messages.
type stateData struct {
	Status      string `json:"status"`
	LastMessage string `json:"lastMessage"`
	SameMessage bool   `json:"sameMessage"`
	LastPrompt  string `json:"lastPrompt"`
	SamePrompt  bool   `json:"samePrompt"`
}

// shownSessions lists the sessions of the board as the reply holds them.
func (e *env) shownSessions() []map[string]any {
	e.t.Helper()
	sessions, ok := e.visible()["sessions"].([]any)
	require.True(e.t, ok, "expected the board to list sessions")
	got := []map[string]any{}
	for _, s := range sessions {
		entry, ok := s.(map[string]any)
		require.True(e.t, ok, "expected a session entry, got %v", s)
		got = append(got, entry)
	}
	return got
}

// aboutOf is what an entry says its session was about.
func aboutOf(entry map[string]any) []any {
	return []any{entry["session"], entry["name"], entry["lastPrompt"], entry["lastMessageDoc"]}
}

const (
	askedRed  = `{"status":"idle","lastMessage":"Done.","lastPrompt":"Make it red","project":"/work/shop"}`
	askedBlue = `{"status":"idle","lastMessage":"Done.","lastPrompt":"Make it blue","project":"/work/shop"}`
	redAgain  = `{"status":"idle","lastMessage":"Done again.","lastPrompt":"Make it red","project":"/work/shop"}`
)

// namedFile writes the session file of the session with the name, none for "".
func namedFile(t *testing.T, sessions, session, name string) {
	t.Helper()
	writeFile(t, filepath.Join(sessions, session+".json"), mustJSONString(map[string]any{"sessionId": session, "name": name}))
}

func TestServer_after_a_new_file_a_restart_shows_what_an_idle_session_was_about_as_before(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// last is the state posted after askedRed.
		last string
		// then changes the sessions folder before the new file.
		then     func(t *testing.T, sessions string)
		prompt   string
		response string
	}{
		{"the prompt in a later row than the response", askedBlue, func(*testing.T, string) {}, "Make it blue", "Done."},
		{"the response in a later row than the prompt", redAgain, func(*testing.T, string) {}, "Make it red", "Done again."},
		{"a name its file no longer has", askedBlue, func(t *testing.T, sessions string) {
			t.Helper()
			namedFile(t, sessions, "s1", "")
		}, "Make it blue", "Done."},
		// s1's file is left with no name, beside another file holding a name s1
		// had only until long before the name logged for it.
		{"a name over an older former name of it", askedBlue, func(t *testing.T, sessions string) {
			t.Helper()
			namedFile(t, sessions, "s1", "")
			writeFile(t, filepath.Join(sessions, "s7.json"), fileFormerlyNaming("s1", "Fix tabs", 100))
		}, "Make it blue", "Done."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sessions := t.TempDir()
			namedFile(t, sessions, "s1", "Fix fonts")
			e := freshDaily(t, server.WithSessionsDir(sessions))
			e.requireOK(e.state("s1", askedRed))
			e.requireOK(e.state("s1", tt.last))
			tt.then(t, sessions)
			e.startNewFile()
			lines := e.logged()
			e.requireOK(e.state("s1", tt.last))
			before := e.shownSessions()

			e = e.restartDaily(server.WithSessionsDir(sessions))
			got := e.shownSessions()
			e.requireOK(e.state("s1", tt.last))

			require.Len(t, before, 1, "expected the stack of s1")
			require.Equal(t, []any{"s1", "Fix fonts", tt.prompt, paraDoc(tt.response)}, aboutOf(before[0]), "expected s1 as it was about")
			require.Equal(t, before, got, "expected the same after a new file and a restart")
			require.Equal(t, lines, e.logged(), "expected no line for a state and a name a restart holds")
		})
	}
}

func TestServer_the_state_of_a_session_that_left_is_written_again_with_both_messages_whole(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// again is the state posted after the new file.
		again string
		want  stateData
	}{
		{"the state it was in", askedRed, stateData{Status: "idle", LastMessage: "Done.", LastPrompt: "Make it red"}},
		{"the same response to a new prompt", askedBlue, stateData{Status: "idle", LastMessage: "Done.", LastPrompt: "Make it blue"}},
		{"a new response to the same prompt", redAgain, stateData{Status: "idle", LastMessage: "Done again.", LastPrompt: "Make it red"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := freshDaily(t, server.WithSessionsDir(t.TempDir()))
			e.requireOK(e.state("s1", askedRed))
			e.startNewFile()

			e.requireOK(e.state("s1", tt.again))
			logged := e.statesLogged()
			e = e.restartDaily()
			got := e.shownSessions()

			require.Equal(t, map[string][]stateData{"s1": {tt.want}}, logged, "expected the state written whole")
			require.Len(t, got, 1, "expected the stack of s1")
			require.Equal(t, []any{"s1", nil, tt.want.LastPrompt, paraDoc(tt.want.LastMessage)}, aboutOf(got[0]),
				"expected both messages after a restart")
		})
	}
}

// namesLogged is "<session>: <name>" of each session.named line of FILE.
func (e *env) namesLogged() []string {
	e.t.Helper()
	got := []string{}
	for _, l := range e.logged() {
		if l.Action != "session.named" {
			continue
		}
		var data struct {
			Name string `json:"name"`
		}
		require.NoError(e.t, json.Unmarshal(l.Data, &data, logjson.Reading), "expected the name data to decode")
		got = append(got, l.Session+": "+data.Name)
	}
	return got
}

func TestServer_the_name_of_a_session_that_left_is_written_again_once(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	onlyNamed := func(name string) {
		writeFile(t, filepath.Join(sessions, strconv.Itoa(os.Getpid())+".json"), mustJSONString(map[string]any{"sessionId": "s1", "name": name}))
	}
	onlyNamed("Fix fonts")
	e := freshDaily(t, server.WithSessionsDir(sessions))
	e.requireOK(e.state("s1", askedRed))
	require.NoError(t, os.Remove(filepath.Join(sessions, strconv.Itoa(os.Getpid())+".json")), "setup: remove the session file")
	e.startNewFile()
	onlyNamed("Fix fonts")

	e.requireOK(e.state("s1", askedRed))
	e.requireOK(e.state("s1", askedRed))
	logged := e.namesLogged()
	onlyNamed("")
	e = e.restartDaily(server.WithSessionsDir(sessions))
	e.requireOK(e.state("s1", askedRed))
	got := e.shownSessions()

	require.Equal(t, []string{"s1: Fix fonts"}, logged, "expected the name written once")
	require.Len(t, got, 1, "expected the stack of s1")
	require.Equal(t, "Fix fonts", got[0]["name"], "expected the name after a restart")
}

// statesLogged is each session.state line of FILE, by its session.
func (e *env) statesLogged() map[string][]stateData {
	e.t.Helper()
	got := map[string][]stateData{}
	for _, l := range e.logged() {
		if l.Action != "session.state" {
			continue
		}
		var data stateData
		require.NoError(e.t, json.Unmarshal(l.Data, &data, logjson.Reading), "expected the state data to decode")
		got[l.Session] = append(got[l.Session], data)
	}
	return got
}

// waitingOf is the flag of the session, on a board that may hold others.
func (e *env) waitingOf(session string) waitingDoc {
	e.t.Helper()
	got := e.board()
	var b struct {
		Sessions []struct {
			Session string      `json:"session"`
			Waiting *waitingDoc `json:"waiting"`
		} `json:"sessions"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &b), "expected a JSON board, got %d %q", got.status, shorten(got.body))
	for _, s := range b.Sessions {
		if s.Session == session && s.Waiting != nil {
			return *s.Waiting
		}
	}
	require.FailNow(e.t, "expected "+session+" to be waiting", "got %d %q", got.status, shorten(got.body))
	return waitingDoc{}
}

func TestServer_a_running_session_keeps_its_last_state_and_one_that_left_is_written_whole_again(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	onlyRunning(t, sessions, "s1", nil)
	e := freshDaily(t, server.WithSessionsDir(sessions))
	e.requireOK(e.state("s1", busyState))
	e.requireOK(e.state("s1", waitingState))
	e.requireOK(e.state("s2", idleState))
	e.startNewFile()

	e.requireOK(e.state("s1", waitingState))
	e.requireOK(e.state("s2", idleState))
	logged := e.statesLogged()
	e = e.restartDaily(server.WithSessionsDir(sessions))
	e.post("s1", "story-1", "Which port?")
	got := e.waitingOf("s1")

	require.Equal(t, map[string][]stateData{"s2": {{Status: "idle", LastMessage: "Done"}}}, logged,
		"expected s2's state written whole, and s1's not written")
	require.Equal(t, []string{"permission prompt", "Running the migration"}, []string{got.WaitingFor, got.Message},
		"expected s1 as waiting after a restart")
}

func TestServer_a_state_that_ends_the_old_file_is_held_after_a_restart(t *testing.T) {
	t.Parallel()
	e := freshDaily(t, server.WithSessionsDir(t.TempDir()))
	e.requireOK(e.state("s2", idleState))
	e.clock.advance(aDayOn)
	e.requireOK(e.state("s2", inputState))
	e.requireNewFile()
	e = e.restartDaily()

	e.post("s2", "story-2", "Which port?")
	got := e.waiting()

	require.Equal(t, []string{"input needed", "Done"}, []string{got.WaitingFor, got.Message}, "expected s2 as waiting after a restart")
}

// The session whose line was just written is running, unless that line is its
// end.
func TestServer_a_session_whose_end_is_the_last_line_of_a_file_leaves_with_the_new_one(t *testing.T) {
	t.Parallel()
	e := freshDaily(t, server.WithSessionsDir(t.TempDir()))
	e.requireOK(e.state("s1", idle))
	e.clock.advance(aDayOn)

	e.requireOK(e.exec(endedRequest("s1")))

	require.Equal(t, []string{"log.opened", "session.left"}, e.fileActions(), "expected s1 to leave")
	require.Empty(t, e.shownSessions(), "expected no stack of s1")
}

// dailyRex has a rex server start a new log file each day, with the sessions of
// the folder running; "" is no folder.
func dailyRex(sessions string) func(*rexSetup) {
	return func(s *rexSetup) {
		s.sessions = sessions
		s.opts = append(s.opts, daily(filepath.Join(filepath.Dir(s.home), "log.jsonl")))
	}
}

// linkedAs opens a tab by the change and reports the session in from it.
func (e *rexEnv) linkedAs(change, session string) {
	e.t.Helper()
	start := e.started(startRequest(change, "docket", "auto", firstPrompt))
	e.requireOK(e.reportIn(session, start.TabLabel))
}

func TestServer_after_a_new_file_a_restart_keeps_the_tab_of_a_running_session_alone(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	runningFile(t, sessions, "claude-1")
	runningFile(t, sessions, "claude-2")
	e := startRex(t, dailyRex(sessions))
	e.linkedAs("p1:1", "claude-1")
	e.linkedAs("p1:2", "claude-2")
	e.ends("claude-2")
	e.startNewFile()

	e.restarted()
	got := e.bareSessions("/api/snapshot")

	want := e.linkedSession("claude-1")
	delete(want, "cards")
	require.Equal(t, []map[string]any{want}, got, "expected claude-1 with the same start and link")
}

func TestServer_refuses_a_report_from_a_tab_only_after_a_second_new_file_with_no_session_in_it(t *testing.T) {
	t.Parallel()
	e := startRex(t, dailyRex(t.TempDir()))
	tabLabel := e.linked("claude-1").TabLabel
	e.startNewFile()
	e.restarted()
	afterOne := e.reportIn("claude-2", tabLabel)
	// The restart has set the clock back.
	e.clock.advance(aDayOn)
	e.startNewFiles(3)
	e.restarted()

	afterMore := e.reportIn("claude-3", tabLabel)

	e.requireJSON(`{}`, afterOne, 200)
	e.requireJSON(mustJSONString(map[string]string{"error": "no session was started as tab " + tabLabel}), afterMore, 404)
	require.NotContains(t, e.fileActions(), "session.linked", "expected no link written")
}

func TestServer_after_a_new_file_writes_the_link_of_a_session_that_left_again(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	onlyRunning(t, sessions, "claude-1", nil)
	e := startRex(t, dailyRex(sessions))
	tabLabel := e.linked("claude-1").TabLabel
	e.requireOK(e.reportIn("claude-2", tabLabel))
	e.startNewFile()

	got := e.reportIn("claude-2", tabLabel)
	actions := e.fileActions()
	e.restarted()

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, []string{"log.opened", "session.left", "session.linked"}, actions, "expected the link written again")
}

func TestServer_after_a_new_file_refuses_to_land_a_session_that_left(t *testing.T) {
	t.Parallel()
	e, _ := startLand(t, dailyRex(t.TempDir()))
	e.linked("claude-1")
	e.startNewFile()
	calls, lines := e.rexCalls(), e.logged()

	got := e.land("claude-1")
	after := e.logged()
	e.restarted()

	e.requireNotLanded("Docket did not start this session, so it cannot land it.", got)
	require.Equal(t, lines, after, "expected nothing logged")
	require.NotContains(t, commandsOf(e.rexCalls()[len(calls):]), "send", "expected nothing typed")
}

// A page can still show it, as it asks for the board only every few seconds.
func TestServer_after_a_new_file_refuses_a_close_and_a_removal_of_a_session_that_left(t *testing.T) {
	t.Parallel()
	e := closableEnv(t, dailyRex(t.TempDir()))
	e.startNewFile()
	lines := e.logged()

	closed := e.close(closeChange, "claude-1")
	removed := e.remove(removeChange, "claude-1")

	e.requireJSON(`{"error":"claude-1 was not opened by docket"}`, closed, 409)
	e.requireJSON(`{"error":"unknown session claude-1"}`, removed, 404)
	require.Equal(t, lines, e.logged(), "expected no line written")
}

func TestServer_after_a_new_file_lands_a_session_that_left_and_came_back_in_a_new_tab(t *testing.T) {
	t.Parallel()
	e, logDir := startLand(t, dailyRex(t.TempDir()))
	e.linked("claude-1")
	e.landed("claude-1")
	e.writeHandOff(logDir, "claude-1", nothingFile)
	e.poll(0)
	e.startNewFile()
	require.Equal(t, []string{"log.opened", "session.left"}, e.fileActions(), "setup: expected claude-1 to leave")
	start := e.started(startRequest("p1:2", "docket", "auto", firstPrompt))
	e.requireOK(e.reportIn("claude-1", start.TabLabel))

	got := e.land("claude-1")

	e.requireJSON(`{}`, got, 200)
}

// Each line here is the last of its file in the middle of a land of claude-1, or of
// its restart, and docket goes on with it.
func TestServer_a_new_file_started_in_the_middle_of_a_land_or_a_restart_goes_on_with_it(t *testing.T) {
	t.Parallel()
	restartLines := []string{"log.opened", "session.started", "session.closed", "session.replaced"}
	tests := []struct {
		name string
		act  func(e *rexEnv, logDir string)
		want []string
	}{
		{"land.requested", func(e *rexEnv, _ string) {
			e.linked("claude-1")
			e.clock.advance(aDayOn)
			e.landed("claude-1")
		}, []string{"log.opened", "land.typed"}},
		{"land.typed", func(e *rexEnv, _ string) {
			e.linked("claude-1")
			e.log.onAppend = func() { e.clock.advance(aDayOn); e.log.onAppend = nil }
			e.landed("claude-1")
		}, []string{"log.opened", "land.typed"}},
		{"handoff.complete", func(e *rexEnv, logDir string) {
			e.linked("claude-1")
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(aDayOn)
		}, []string{"log.opened"}},
		{"restart.opening", func(e *rexEnv, logDir string) {
			e.linked("claude-1")
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.stopAt(logDir, "handoff.complete")
			e.clock.advance(aDayOn)
			e.docket.Poll(e.t.Context())
		}, restartLines},
		{"session.closed", func(e *rexEnv, logDir string) {
			e.linked("claude-1")
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.stopAt(logDir, "session.started")
			e.clock.advance(aDayOn)
			e.docket.Poll(e.t.Context())
		}, []string{"log.opened", "session.replaced"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := startLand(t, dailyRex(""))

			tt.act(e, logDir)
			actions, shown := e.fileActions(), e.bareSessions("/api/snapshot")
			e.restarted()

			require.Equal(t, tt.want, actions, "expected the new file to start after this line and docket to go on")
			require.Equal(t, shown, e.bareSessions("/api/snapshot"), "expected the same after a docket restart")
		})
	}
}

func TestServer_after_a_new_file_and_a_restart_opens_the_tab_of_a_landed_session_with_its_hand_off(t *testing.T) {
	t.Parallel()
	e, logDir := startLand(t, dailyRex(""))
	e.linked("claude-1")
	e.landed("claude-1")
	e.writeHandOff(logDir, "claude-1", "carry on with dk-7\nEND OF HANDOVER\n")
	// Nothing can be logged after the hand-off, so no tab is asked for.
	e.log.onAppend = func() { e.log.fail = true }
	e.poll(aDayOn)
	e.requireNewFile()
	e.restarted()
	calls := len(e.rexCalls())

	e.docket.Poll(e.t.Context())

	opened := slices.DeleteFunc(commandsOf(e.rexCalls()[calls:]), func(command string) bool { return command != "window new" })
	require.Len(t, opened, 1, "expected one tab opened")
	require.Contains(t, e.newTabPrompt(), "carry on with dk-7", "expected the hand-off in its first prompt")
}

// runningFiles writes a session file for each of the sessions.
func runningFiles(t *testing.T, folder string, sessions ...string) {
	t.Helper()
	for _, session := range sessions {
		runningFile(t, folder, session)
	}
}

func TestServer_after_a_new_file_a_restart_shows_the_idle_flags_of_running_sessions_as_before(t *testing.T) {
	t.Parallel()
	const idleDone = `{"status":"idle","lastMessage":"Done.","project":"/work/shop"}`
	sessions := t.TempDir()
	onlyRunning(t, sessions, "s1", []string{"s2", "s3", "s4"})
	clock, setup := dated()
	e := startRex(t, dailyRex(sessions), setup)
	e.says("s1", idle)
	clock.hold(tenFifty)
	e.says("s1", idleDone)
	e.says("s2", idle)
	e.turnsOff("s2")
	e.says("s3", idle)
	e.ends("s3")
	e.says("s3", idle)
	e.says("s4", idle)
	e.removed(removeChange, "s4")
	e.says("s4", idle)
	// Only a log opened by its path can start a new file.
	e.setup.logNow = nil
	e.restarted()
	before := e.entries("/api/snapshot")
	e.clock.hold(wentIdle.Add(aDayOn))
	e.trigger()
	e.requireNewFile()

	e.restarted()
	got := e.entries("/api/snapshot")

	want := []map[string]any{responded(flaggedSince(stateOnly("s1"), wentIdle), "Done."), markedEnded(flaggedSince(stateOnly("s3"), tenFifty))}
	require.Equal(t, want, before, "expected s1 flagged since its first idle state and s3 ended and flagged")
	require.Equal(t, want, got, "expected the same after a new file and a restart")
}

// endedFlag is what the board flags a session with.
type endedFlag struct {
	Session   string `json:"session"`
	Ended     bool   `json:"ended"`
	IdleSince int64  `json:"idleSince"`
}

// endedFlags is the flags of each session on the board.
func (e *env) endedFlags() []endedFlag {
	e.t.Helper()
	got := e.board()
	var b struct {
		Sessions []endedFlag `json:"sessions"`
	}
	require.NoError(e.t, json.Unmarshal([]byte(got.body), &b), "expected a JSON board, got %d %q", got.status, shorten(got.body))
	return b.Sessions
}

// A resumed session has said nothing until its first prompt, so a new file can
// start before it does.
func TestServer_after_a_new_file_a_restart_keeps_the_ended_mark_of_a_session_idle_only_after_the_file(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	onlyRunning(t, sessions, "s1", nil)
	e := freshDaily(t, server.WithSessionsDir(sessions))
	e.requireOK(e.state("s1", idle))
	e.requireOK(e.exec(endedRequest("s1")))
	e.startNewFile()
	e.requireOK(e.state("s1", idle))
	before := e.endedFlags()

	e = e.restartDaily(server.WithSessionsDir(sessions))
	got := e.endedFlags()

	require.Len(t, before, 1, "expected the stack of s1")
	require.NotZero(t, before[0].IdleSince, "expected s1 flagged as idle")
	require.Equal(t, []endedFlag{{Session: "s1", Ended: true, IdleSince: before[0].IdleSince}}, before, "expected s1 ended and idle")
	require.Equal(t, before, got, "expected the same after a restart")
}

func TestServer_a_session_removed_after_a_new_file_gets_no_stack_when_idle_after_a_restart(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	runningFile(t, sessions, "s1")
	e := freshDaily(t, server.WithSessionsDir(sessions))
	e.requireOK(e.state("s1", busy))
	e.startNewFile()
	e.requireOK(e.exec(removeRequest(removeChange, "s1")))
	e.startNewFile()
	e = e.restartDaily(server.WithSessionsDir(sessions))

	e.requireOK(e.state("s1", idle))
	got := e.shape(e.getBoard("", ""))

	require.Empty(t, got.Sessions, "expected no stack of the removed session")
}

func TestServer_after_a_new_file_writes_the_idle_state_of_a_running_session_again_only_once_docket_was_off(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	runningFile(t, sessions, "s1")
	e := freshDaily(t, server.WithSessionsDir(sessions))
	e.requireOK(e.state("s1", idle))
	e.startNewFile()

	e.requireOK(e.state("s1", idle))
	unchanged := e.statesLogged()
	e.requireOK(e.exec(docketOffRequest("s1")))
	e.requireOK(e.state("s1", idle))

	require.Empty(t, unchanged, "expected no line for the state already held")
	require.Equal(t, map[string][]stateData{"s1": {{Status: "idle"}}}, e.statesLogged(), "expected the state written after docket off")
}

// A session started on ticked backlog beads has them in its first prompt.
func TestServer_after_a_new_file_a_restart_keeps_the_first_prompt_of_a_session_started_on_beads(t *testing.T) {
	t.Parallel()
	const prompt = "Build it\n\nBeads: al-1, al-2"
	sessions := t.TempDir()
	runningFile(t, sessions, "claude-1")
	e := startRex(t, dailyRex(sessions))
	start := e.started(startRequest("p1:1", "docket", "auto", prompt))
	e.requireOK(e.reportIn("claude-1", start.TabLabel))
	before := e.bareSessions("/api/snapshot")
	e.startNewFile()

	e.restarted()
	got := e.bareSessions("/api/snapshot")

	want := e.linkedSession("claude-1")
	want["firstPrompt"] = prompt
	delete(want, "cards")
	require.Equal(t, []map[string]any{want}, before, "expected claude-1 with its whole first prompt")
	require.Equal(t, before, got, "expected the same after a new file and a restart")
}
