// What the tests of a landing share, with each other and with other test files:
// a server whose session docket has typed a land into, the hand-off file and
// its polls, docket stopped halfway through a restart, waits for rex and the
// log, and the readers of what the board, rex and the log say.
//
// rex is the stand-in of start_test.go. The session claude-1 is linked in
// window:w1 (block:b1), so a restart opens window:w2.

package server_test

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/logjson"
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
	closeFailed       = "rex could not close the tab: Error: no server"
)

var (
	restartCommands = []string{"ls --json", "window new", "block ls", "window close"}
	typingCommands  = []string{"window ls", "send -s", "send-key -s"}
)

func askAgainMessage(logDir, session string) string {
	return "Write your hand-off to " + logDir + "/handovers/" + session +
		".md with the Write tool: only work the next session can start on without me, or the single line NOTHING TO HAND OVER when there is none. Before that, keep any notes worth having where the project keeps its work, and put what only I can do on my feed. Make the file's last line exactly: END OF HANDOVER"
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
		if err := json.Unmarshal([]byte(text), &l, logjson.Reading); err != nil {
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

// openedTabLabel is the tab label of the last tab rex was asked to open.
func (e *rexEnv) openedTabLabel() string {
	e.t.Helper()
	tabLabel := ""
	for _, c := range e.rexCalls() {
		if len(c) > 4 && c[0] == "window" && c[1] == "new" {
			tabLabel = c[4]
		}
	}
	if !tabLabelPattern.MatchString(tabLabel) {
		e.t.Fatalf("expected rex to have opened a tab labelled with two words and 4 hex digits, got %q", e.rexCalls())
	}
	return tabLabel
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

// fileNotice is the hand-off of a first prompt too long to hold it, the
// hand-off file's path written F, as shortened writes it.
const fileNotice = "Your hand-off is in F. Read it and carry on from it."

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
			return json.Unmarshal([]byte(text), &l, logjson.Reading) == nil && l.Session == session && l.Action == action
		})
	}, 10*time.Second, 10*time.Millisecond, "expected a %s line of %s, got %v", action, session, &seen)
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
// The old tab is still open unless the action is session.closed.
func (e *rexEnv) stopAt(logDir, action string) {
	e.t.Helper()
	if action != "session.closed" {
		// Lines that follow from the failed close are among those cut off.
		e.standIn("fail-close", "Error: no server\n")
	}
	e.poll(0)
	if err := os.Remove(handOffPath(logDir, "claude-1")); err != nil {
		e.t.Fatal(err)
	}
	e.cutAfter(action)
	if action != "session.closed" {
		e.removeStandIn("fail-close")
	}
}

// stopWithNoTab is stopAt where rex opened no tab for the new session.
func (e *rexEnv) stopWithNoTab(logDir, action string) {
	e.t.Helper()
	e.standIn("fail-window", "Error: no server\n")
	e.stopAt(logDir, action)
	e.removeStandIn("fail-window")
}

// openingTabLabel is the tab label of the last restart.opening line.
func (e *rexEnv) openingTabLabel() string {
	e.t.Helper()
	tabLabel := ""
	for _, l := range e.lines() {
		if l.Action == "restart.opening" {
			tabLabel, _ = l.Data["tab"].(string)
		}
	}
	if !tabLabelPattern.MatchString(tabLabel) {
		e.t.Fatalf("expected a restart.opening line with a tab label, got %q", e.actions())
	}
	return tabLabel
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
