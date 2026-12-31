// Black-box budget: an ended post that marks the session, logs one line and
// still shows after a restart is the happy path of POST
// /api/sessions/{session}/ended. A post that is not well formed, which has to
// log nothing, is the unhappy one. Each other test is one server rule of the
// route or of an end beside a landing: that a repeated post is logged again, the
// last look at the hand-off, an end while rex or a poll is halfway, what is left
// of the landing afterwards, and a report held meanwhile. What the end of a
// session, a close and a replacement do to the board is tested in
// internal/things, the page's mark with the page, and the mod's post in
// mod/hooks/end.test.tsx.
//
// rex is the stand-in of start_test.go. The session claude-1 is linked in
// window:w1, so a restart opens window:w2.

package server_test

import (
	"maps"
	"net/http/httptrace"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type marks = map[string]any

var endedMark = marks{"ended": true}

func endedRequest(session string) request {
	return request{method: "POST", path: "/api/sessions/" + session + "/ended", headers: map[string]string{"Content-Type": "application/json"}}
}

// ends is the mod's post that the session has ended.
func (e *rexEnv) ends(session string) {
	e.t.Helper()
	e.requireJSON(`{}`, e.exec(endedRequest(session)), 200)
}

func endedLine(session string) loggedLine {
	return loggedLine{session, "session.ended", map[string]any{}}
}

// marks is what the board says of the session's land and end, each key only
// when the board holds it.
func (e *rexEnv) marks(session string) marks {
	e.t.Helper()
	got := marks{}
	for _, s := range e.bareSessions("/api/snapshot") {
		if s["session"] != session {
			continue
		}
		for _, k := range []string{"ended", "replacedBy", "landing", "landNote", "closable"} {
			if v, ok := s[k]; ok {
				got[k] = v
			}
		}
		return got
	}
	e.t.Fatalf("expected the board to hold %s", session)
	return nil
}

// stackOf is the entry of a session docket started, without its cards, with
// the marks.
func (e *rexEnv) stackOf(session string, m marks) map[string]any {
	s := e.linkedSession(session)
	delete(s, "cards")
	maps.Copy(s, m)
	return s
}

// replaced has docket restart claude-1 from its hand-off, up to the
// session.replaced line.
func (e *rexEnv) replaced(logDir string) {
	e.t.Helper()
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(0)
}

func (e *rexEnv) replacedByTab() marks { return marks{"replacedBy": e.openedTabLabel()} }

func TestServer_an_ended_post_marks_the_session_ended_keeps_its_cards_and_logs_one_line(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.linked("claude-1")
	e.asks("claude-1", "Which port?")
	e.requireOK(e.answer("c1", "8080"))
	lines := len(e.lines())

	got := e.exec(endedRequest("claude-1"))
	logged, shown, cards := e.newLines(lines), e.bareSessions("/api/snapshot"), e.stacks("/api/snapshot")
	e.restarted()

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, []loggedLine{endedLine("claude-1")}, logged, "the one line of the post")
	require.Equal(t, []map[string]any{e.stackOf("claude-1", endedMark)}, shown, "the session marked ended")
	require.Equal(t, []stack{{Session: "claude-1", Cards: []string{"c1:answered"}}}, cards, "the answered card still on its stack")
	require.Equal(t, []map[string]any{e.stackOf("claude-1", endedMark)}, e.bareSessions("/api/snapshot"), "still ended after a docket restart")
}

func TestServer_refuses_an_ended_post_that_is_not_well_formed(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		session     string
		contentType string
		status      int
		want        string
	}{
		{"not posted as JSON", "claude-1", "text/plain", 415, "Content-Type must be application/json"},
		{"a session id that is not one", "..%2Fvictim", "application/json", 400, "session must be 1 to 128"},
		{"a session of 129 characters", strings.Repeat("s", 129), "application/json", 400, "session must be 1 to 128"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.linked("claude-1")
			lines := e.logged()

			got := e.exec(request{method: "POST", path: "/api/sessions/" + tt.session + "/ended", headers: map[string]string{"Content-Type": tt.contentType}})

			e.requireRefused(got, tt.status, tt.want)
			require.Equal(t, lines, e.logged(), "nothing logged")
		})
	}
}

func TestServer_each_ended_post_logs_a_line(t *testing.T) {
	t.Parallel()
	e := startRex(t)
	e.linked("claude-1")
	lines := len(e.lines())

	e.ends("claude-1")
	e.ends("claude-1")

	require.Equal(t, []loggedLine{endedLine("claude-1"), endedLine("claude-1")}, e.newLines(lines), "a line for each post")
	require.Equal(t, endedMark, e.marks("claude-1"), "still ended")
}

func TestServer_the_board_marks_a_session_replaced_before_ended_and_ended_before_its_land(t *testing.T) {
	t.Parallel()
	const calledOff = "landing called off: new thread c1"
	endedAndClosable := func(*rexEnv) marks { return marks{"ended": true, "closable": true} }
	endedBeside := func(text string) func(*rexEnv) marks {
		return func(*rexEnv) marks { return marks{"ended": true, "landNote": text} }
	}
	tests := []struct {
		name string
		// given takes the typed land of claude-1 to the state of the case.
		given func(e *rexEnv, logDir string)
		want  func(e *rexEnv) marks
	}{
		{"ends with its hand-off finished and a card docket has not looked at", func(e *rexEnv, logDir string) {
			e.asks("claude-1", "Which port?")
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.ends("claude-1")
			e.poll(0)
		}, endedBeside(calledOff)},
		{"ends with a card docket has not looked at and no hand-off", func(e *rexEnv, _ string) {
			e.asks("claude-1", "Which port?")
			e.ends("claude-1")
		}, endedBeside(calledOff)},
		{"ends with nothing to hand over that docket has not looked at", func(e *rexEnv, logDir string) {
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.ends("claude-1")
		}, endedAndClosable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			tt.given(e, logDir)

			shown := e.marks("claude-1")
			e.restarted()

			require.Equal(t, tt.want(e), shown, "the marks of claude-1")
			require.Equal(t, tt.want(e), e.marks("claude-1"), "the marks after a docket restart")
		})
	}
}

// reportsBack has the session report in once more from the tab it last linked.
func (e *rexEnv) reportsBack(session string) {
	e.t.Helper()
	tab := ""
	for _, l := range e.lines() {
		if l.Session == session && l.Action == "session.linked" {
			tab, _ = l.Data["tab"].(string)
		}
	}
	e.requireOK(e.reportIn(session, tab))
}

// landsAgain has claude-1, ended and back with its card c1, report in from its
// tab, land once more and hand off.
func (e *rexEnv) landsAgain(logDir string) {
	e.t.Helper()
	e.requireOK(e.withdraw("claude-1", `["c1"]`))
	e.reportsBack("claude-1")
	e.landed("claude-1")
	e.writeHandOff(logDir, "claude-1", handOffFile)
	e.poll(0)
}

func TestServer_an_end_with_no_finished_hand_off_calls_the_landing_off(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// given takes the typed land of claude-1 to the state of the case.
		given func(e *rexEnv, logDir string)
	}{
		{"with half a hand-off written", func(e *rexEnv, logDir string) { e.writeHandOff(logDir, "claude-1", "half written") }},
		{"after docket asked for the hand-off", func(e *rexEnv, _ string) { e.poll(10 * time.Minute) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			tt.given(e, logDir)
			calls, lines := e.commands(), len(e.lines())

			e.ends("claude-1")
			e.poll(10 * time.Minute)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.poll(time.Hour)
			polledCalls, logged := e.commands(), e.newLines(lines)
			e.asks("claude-1", "Which port?")
			back := e.marks("claude-1")
			e.poll(2 * time.Hour)
			afterAsk := e.newActions(lines + 2)

			require.Equal(t, calls, polledCalls, "nothing typed, opened or closed after the end")
			require.Equal(t, []loggedLine{endedLine("claude-1"), e.cutShortLine()}, logged, "no step of the landing logged after the end")
			require.Equal(t, marks{}, back, "no label of the landing under way")
			require.Equal(t, []string{"asks.posted"}, afterAsk, "no landing left to call off")
			e.landsAgain(logDir)
			require.Equal(t, slices.Concat(typingCommands, restartCommands), e.commands()[len(calls):], "a new land typed and followed")
		})
	}
}

func TestServer_an_end_while_the_land_is_with_rex_starts_no_land(t *testing.T) {
	t.Parallel()
	stays := func(*rexEnv) {}
	tests := []struct {
		name string
		// The land is held in the rex call of the stand-in file hold, the last
		// of submitted.
		hold      string
		submitted []string
		// between runs once the land request has ended.
		between func(e *rexEnv)
	}{
		{"looking for the tab", "hold-window-ls", []string{"window ls"}, stays},
		{"in the paste", "hold-send", []string{"window ls", "send -s"}, stays},
		{"in the paste, then a docket restart", "hold-send", []string{"window ls", "send -s"}, (*rexEnv).restarted},
		{"in the Enter", "hold-send-key", typingCommands, stays},
		{"in the Enter, then a docket restart", "hold-send-key", typingCommands, (*rexEnv).restarted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := startLand(t)
			e.linked("claude-1")
			e.standIn(tt.hold, "")
			before := len(e.commands())
			land := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
			e.awaitCalls(before + len(tt.submitted))

			e.ends("claude-1")
			e.removeStandIn(tt.hold)
			e.received(land)
			calls, lines := e.commands(), len(e.lines())
			submitted := e.newCommands(before)
			tt.between(e)
			e.pollAt(time.Now().Add(time.Hour))
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.pollAt(time.Now().Add(2 * time.Hour))
			polledCalls, logged := e.commands(), e.newLines(lines)
			atEnd := e.marks("claude-1")
			e.asks("claude-1", "Which port?")
			back := e.marks("claude-1")

			require.Equal(t, tt.submitted, submitted, "nothing typed after the call under way")
			require.Equal(t, calls, polledCalls, "nothing typed, opened or closed by later polls")
			require.Equal(t, []loggedLine{}, logged, "nothing logged by later polls")
			require.Equal(t, endedMark, atEnd, "ended alone")
			require.Equal(t, marks{}, back, "back and not landing")
			e.landsAgain(logDir)
			require.Equal(t, slices.Concat(typingCommands, restartCommands), e.commands()[len(calls):], "a new land typed and followed")
		})
	}
}

// The first landing of claude-1 is called off after its hand-off is complete, by
// a card posted while the new tab opens, so docket still holds that hand-off.
func TestServer_an_end_during_a_land_after_a_called_off_one_starts_no_land(t *testing.T) {
	t.Parallel()
	// The label of the first landing stays beside "ended".
	const calledOff = "landing called off: new thread c1"
	tests := []struct {
		name string
		// The second land is held in the rex call of the stand-in file hold,
		// the last of submitted.
		hold      string
		submitted []string
		// actions is what is logged from the end on: a land.typed line logged
		// after the end starts no land.
		actions []string
	}{
		{"looking for the tab", "hold-window-ls", []string{"window ls"}, []string{"session.ended"}},
		{"in the paste", "hold-send", []string{"window ls", "send -s"}, []string{"session.ended", "land.failed"}},
		{"in the Enter", "hold-send-key", typingCommands, []string{"session.ended", "land.typed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.standIn("hold", "")
			rexCalls := len(e.rexCalls())
			wait := e.pollInBackground(0)
			e.awaitCalls(rexCalls + 2)
			e.asks("claude-1", "Which port?")
			e.removeStandIn("hold")
			wait()
			e.requireOK(e.withdraw("claude-1", `["c1"]`))
			first := e.marks("claude-1")
			e.standIn(tt.hold, "")
			before := len(e.commands())
			land := e.inBackground(t.Context(), pageRequest("/api/sessions/claude-1/land", `{}`))
			e.awaitCalls(before + len(tt.submitted))
			ending := len(e.lines())

			e.ends("claude-1")
			e.removeStandIn(tt.hold)
			e.received(land)
			calls, submitted := e.commands(), e.newCommands(before)
			e.pollAt(time.Now().Add(time.Hour))
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.pollAt(time.Now().Add(2 * time.Hour))
			polledCalls, logged := e.commands(), e.newActions(ending)
			atEnd := e.marks("claude-1")
			e.asks("claude-1", "Which port?")
			back := e.marks("claude-1")

			require.Equal(t, marks{"landNote": calledOff}, first, "the first landing called off")
			require.Equal(t, tt.submitted, submitted, "nothing typed after the call under way")
			require.Equal(t, calls, polledCalls, "nothing typed, opened or closed by later polls")
			require.Equal(t, tt.actions, logged, "the lines from the end on")
			require.Equal(t, marks{"ended": true, "landNote": calledOff}, atEnd, "ended, not landing")
			require.Equal(t, marks{"landNote": calledOff}, back, "back and not landing")
			e.requireOK(e.withdraw("claude-1", `["c2"]`))
			e.reportsBack("claude-1")
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.poll(0)
			require.Equal(t, slices.Concat(typingCommands, restartCommands), e.newCommands(len(calls)), "a new land typed and followed")
		})
	}
}

func TestServer_an_end_while_the_request_for_the_hand_off_is_under_way_presses_no_Enter(t *testing.T) {
	t.Parallel()
	// whileHeld ends claude-1 during the rex call, enterDue after it, when the
	// request is pasted and its Enter held back.
	whileHeld := func(e *rexEnv, release func()) int {
		lines := len(e.lines())
		e.ends("claude-1")
		release()
		return lines
	}
	enterDue := func(e *rexEnv, release func()) int {
		e.requireOK(e.state("claude-1", prompted))
		release()
		lines := len(e.lines())
		e.ends("claude-1")
		return lines
	}
	stays := func(*rexEnv) {}
	tests := []struct {
		name string
		// The request is held in the rex call of the stand-in file hold, the
		// last of want.
		hold string
		want []string
		// end returns the number of lines logged before the end.
		end   func(e *rexEnv, release func()) int
		after func(e *rexEnv)
	}{
		{"looking for the tab", "hold-window-ls", []string{"window ls"}, whileHeld, stays},
		{"in the paste", "hold-send", []string{"window ls", "send -s"}, whileHeld, stays},
		{"in the paste, then a docket restart", "hold-send", []string{"window ls", "send -s"}, whileHeld, (*rexEnv).restarted},
		{"pasted, its Enter due", "hold-send", []string{"window ls", "send -s"}, enterDue, stays},
		{"pasted, its Enter due, then a docket restart", "hold-send", []string{"window ls", "send -s"}, enterDue, (*rexEnv).restarted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stderr := &syncBuffer{}
			e, logDir := landedEnv(t, func(s *rexSetup) { s.stderr = stderr })
			e.standIn(tt.hold, "")
			before, rexCalls := len(e.commands()), len(e.rexCalls())
			wait := e.pollInBackground(10 * time.Minute)
			e.awaitCalls(rexCalls + len(tt.want))

			lines := tt.end(e, func() {
				e.removeStandIn(tt.hold)
				wait()
			})
			tt.after(e)
			e.requireOK(e.state("claude-1", busy))
			e.poll(11 * time.Minute)
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.poll(time.Hour)
			commands, actions := e.newCommands(before), e.newActions(lines)
			e.asks("claude-1", "Which port?")
			back := e.marks("claude-1")
			calls := len(e.commands())

			require.Equal(t, tt.want, commands, "the rex calls up to the held one and none after it")
			require.Equal(t, []string{"session.ended", "feed.noted"}, without(actions, "session.state"), "no step of the landing logged after the end")
			require.Empty(t, stderr.String(), "no request reported as failed")
			require.Equal(t, marks{}, back, "back with no label of the landing")
			e.landsAgain(logDir)
			require.Equal(t, slices.Concat(typingCommands, restartCommands), e.newCommands(calls), "a new land typed and followed")
		})
	}
}

func TestServer_an_end_with_a_finished_hand_off_lets_the_landing_go_on(t *testing.T) {
	t.Parallel()
	complete := loggedLine{"claude-1", "handoff.complete", map[string]any{"handoff": handedOff}}
	unread := []loggedLine{complete, endedLine("claude-1")}
	goesOn := []string{"handoff.complete", "session.ended", "session.started", "session.closed", "session.replaced"}
	written := func(e *rexEnv, logDir string) { e.writeHandOff(logDir, "claude-1", handOffFile) }
	stays := func(*rexEnv) {}
	tests := []struct {
		name string
		// given takes the typed land of claude-1 to the state of the case.
		given func(e *rexEnv, logDir string)
		// after runs after the end.
		after func(e *rexEnv)
		// post is what the ended post logs, actions what is logged from it on,
		// but for restart.opening.
		post    []loggedLine
		actions []string
	}{
		{"that docket has not looked at", written, stays, unread, goesOn},
		{"that docket has not looked at, then a docket restart", written, (*rexEnv).restarted, unread, goesOn},
		{"written after docket asked for it", func(e *rexEnv, logDir string) {
			e.poll(10 * time.Minute)
			written(e, logDir)
		}, stays, unread, goesOn},
		{"logged before the end, with no new tab yet", func(e *rexEnv, logDir string) {
			written(e, logDir)
			e.stopWithNoTab(logDir, "restart.opening")
		}, stays, []loggedLine{endedLine("claude-1")}, goesOn[1:]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			tt.given(e, logDir)
			lines := len(e.lines())

			e.ends("claude-1")
			post := e.newLines(lines)
			tt.after(e)
			e.poll(11 * time.Minute)

			require.Equal(t, tt.post, post, "the lines of the ended post")
			require.Equal(t, tt.actions, without(e.newActions(lines), "restart.opening"), "the restart")
			require.Equal(t, e.replacedByTab(), e.marks("claude-1"), "replaced")
		})
	}
}

// The poll lists both landings, and rex holds it in the restart of claude-1
// while claude-2 ends with its hand-off finished.
func TestServer_a_poll_under_way_at_an_end_records_the_hand_off_once(t *testing.T) {
	t.Parallel()
	ended := []string{"handoff.complete", "session.ended"}
	tests := []struct {
		name string
		// file is the hand-off of claude-2, actions what is logged of it from
		// the end on.
		file    string
		actions []string
	}{
		{"nothing to hand over", nothingFile, ended},
		{"a hand-off", handOffFile, slices.Concat(ended, []string{"restart.opening", "session.started", "session.closed", "session.replaced"})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := landedEnv(t)
			second := e.started(startRequest("p1:2", "docket", "auto", firstPrompt))
			e.requireOK(e.reportIn("claude-2", second.TabLabel))
			e.landed("claude-2")
			e.writeHandOff(logDir, "claude-1", handOffFile)
			e.writeHandOff(logDir, "claude-2", tt.file)
			e.standIn("hold", "")
			calls := len(e.rexCalls())
			wait := e.pollInBackground(0)
			e.awaitCalls(calls + 2)
			lines := len(e.lines())

			e.ends("claude-2")
			e.removeStandIn("hold")
			wait()

			require.Equal(t, tt.actions, e.actionsOf("claude-2", lines), "the lines of claude-2")
		})
	}
}

func TestServer_an_end_with_a_hand_off_file_over_1_MiB_fails_the_restart_and_keeps_showing_it(t *testing.T) {
	t.Parallel()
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
			want := marks{"ended": true, "landNote": tooLargeNote}

			e.ends("claude-1")
			shown := e.marks("claude-1")
			e.restarted()
			e.poll(10 * time.Minute)

			require.Equal(t, []loggedLine{tooLargeLine("claude-1"), e.tooLargeNotedLine(logDir), endedLine("claude-1")}, e.newLines(lines), "the failure and the end")
			require.Equal(t, calls, e.commands(), "no tab opened, closed or typed into")
			require.Equal(t, want, shown, "the failure shown after the end, and nothing offered to close")
			require.Equal(t, want, e.marks("claude-1"), "the same after a docket restart")
		})
	}
}

// actionsOf is the actions of the session's lines after the first n.
func (e *rexEnv) actionsOf(session string, n int) []string {
	e.t.Helper()
	actions := []string{}
	for _, l := range e.newLines(n) {
		if l.Session == session {
			actions = append(actions, l.Action)
		}
	}
	return actions
}

// openPipeForWriting opens and closes path for writing without blocking, which
// lets a read that waits on a named pipe there go on.
func openPipeForWriting(t *testing.T, path string) {
	t.Helper()
	fd, err := syscall.Open(path, syscall.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return
	}
	require.NoError(t, syscall.Close(fd), "expected %s to be closed", path)
}

// namedPipe makes a named pipe at path, which a read waits on until someone
// opens it for writing, as the returned func and the end of the test do.
func (e *rexEnv) namedPipe(path string) (release func()) {
	e.t.Helper()
	e.mkdir(filepath.Dir(path))
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		e.t.Fatal(err)
	}
	release = func() { openPipeForWriting(e.t, path) }
	e.t.Cleanup(release)
	return release
}

func TestServer_an_end_with_a_hand_off_that_cannot_be_read_calls_the_landing_off(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// put makes what is at the hand-off path, and returns what lets a read
		// of it go on.
		put func(e *rexEnv, path string) (release func())
	}{
		{"a directory", func(e *rexEnv, path string) func() {
			e.mkdir(path)
			return func() {}
		}},
		{"a named pipe", (*rexEnv).namedPipe},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			stderr := &syncBuffer{}
			e, logDir := landedEnv(t, func(s *rexSetup) { s.stderr = stderr })
			release := tt.put(e, handOffPath(logDir, "claude-1"))
			calls, lines := e.commands(), len(e.lines())

			replies := e.inBackground(t.Context(), endedRequest("claude-1"))
			// Cleanups run last first: a read still waiting is let go before the
			// server is closed, which would wait for it.
			t.Cleanup(release)
			got := e.endedWithin(replies, 5*time.Second)
			require.NoError(t, got.err, "the ended post to be sent")
			e.requireJSON(`{}`, got.reply, 200)
			atEnd := stderr.String()
			e.poll(10 * time.Minute)

			require.Equal(t, []loggedLine{endedLine("claude-1"), e.cutShortLine()}, e.newLines(lines), "the end alone")
			require.Equal(t, calls, e.commands(), "nothing typed, opened or closed after the end")
			require.Equal(t, endedMark, e.marks("claude-1"), "ended alone")
			require.Contains(t, atEnd, "cannot take the last hand-off of session claude-1: ", "the failure on stderr")
		})
	}
}

func TestServer_a_poll_does_not_wait_on_a_hand_off_that_is_a_named_pipe(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	e, logDir := landedEnv(t, func(s *rexSetup) { s.stderr = stderr })
	e.namedPipe(handOffPath(logDir, "claude-1"))
	calls, lines := e.commands(), len(e.lines())

	e.pollInBackground(10 * time.Minute)()

	require.Equal(t, []loggedLine{}, e.newLines(lines), "nothing logged")
	require.Equal(t, calls, e.commands(), "nothing typed, opened or closed")
	require.Contains(t, stderr.String(), "cannot go on with the landing of session claude-1: cannot read the hand-off ", "the failure on stderr")
}

func TestServer_a_report_held_when_the_end_of_its_session_is_posted_does_not_undo_it(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// given runs while the report is held, before the end.
		given func(e *rexEnv)
	}{
		{"a session the board does not know", func(*rexEnv) {}},
		{"a session on the board", func(e *rexEnv) {
			e.asks("claude-1", "Which port?")
			e.requireOK(e.withdraw("claude-1", `["c1"]`))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := startRex(t)
			e.standIn("hold", "")
			start := e.inBackground(t.Context(), okStart())
			e.awaitCommand("window new")
			report := e.heldReport("claude-1", e.openedTabLabel())
			tt.given(e)

			e.ends("claude-1")
			early := len(report)
			e.removeStandIn("hold")
			got := e.received(report)
			e.received(start)
			calls, lines := e.rexCalls(), e.logged()
			land := e.land("claude-1")

			require.Equal(t, 0, early, "the report still held when the end is answered")
			e.requireJSON(`{}`, got, 200)
			require.Equal(t, []logged{}, e.env.lines("session.linked"), "no link logged")
			e.requireNotLanded(notStarted, land)
			require.Equal(t, calls, e.rexCalls(), "nothing typed")
			require.Equal(t, lines, e.logged(), "nothing logged by the land")
		})
	}
}

// heldReport is reportIn on its own goroutine, for a tab whose start is held. It
// returns once the server has the post and is reading it.
func (e *rexEnv) heldReport(session, tab string) <-chan sentReply {
	e.t.Helper()
	// The server answers 100 Continue when its handler first reads the body.
	reading := make(chan struct{})
	ctx := httptrace.WithClientTrace(e.t.Context(), &httptrace.ClientTrace{Got100Continue: func() { close(reading) }})
	r := pageRequest("/api/sessions/"+session+"/started", mustJSONString(map[string]string{"tab": tab}))
	r.headers["Expect"] = "100-continue"
	report := e.inBackground(ctx, r)
	select {
	case <-reading:
	case <-time.After(5 * time.Second):
		e.t.Fatal("expected the server to read the report")
	}
	// Time for the server to go from reading the report to holding it.
	require.Never(e.t, func() bool { return len(report) > 0 }, 500*time.Millisecond, 10*time.Millisecond, "expected no answer to the report while the start is held")
	return report
}
