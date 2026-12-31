// Black-box budget: none; each test is one server rule of the end docket
// records for a session whose process is gone. Which session files hold a
// session is a rule of internal/sessionfile, and which misses end one is in
// internal/session/internal/gone/gone_test.go.
//
// A scan is a load of the board once the server's clock has passed
// pastScanAge; the first load of a started server scans too.

package server_test

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var elevenOhFive = time.Date(2026, time.December, 25, 11, 5, 0, 0, time.UTC)

// scanning is a setup change that has the server read the session files of dir.
func scanning(dir string) func(*rexSetup) {
	return func(s *rexSetup) { s.sessions = dir }
}

// scan loads the board once a scan is due.
func (e *rexEnv) scan() {
	e.t.Helper()
	e.clock.advance(pastScanAge)
	e.requireOK(e.load())
}

// holds writes the session file of this test's process, which runs, naming the
// session.
func holds(t *testing.T, sessions, session string) (path string) {
	t.Helper()
	path = filepath.Join(sessions, strconv.Itoa(os.Getpid())+".json")
	writeFile(t, path, `{"sessionId":"`+session+`"}`)
	return path
}

// lastLine is the last line of the log that the session has.
func (e *rexEnv) lastLine(session string) loggedLine {
	e.t.Helper()
	var last loggedLine
	for _, l := range e.lines() {
		if l.Session == session {
			last = l
		}
	}
	return last
}

// endLines lists the session.ended lines of the log.
func (e *rexEnv) endLines() []loggedLine {
	e.t.Helper()
	var ends []loggedLine
	for _, l := range e.lines() {
		if l.Action == "session.ended" {
			ends = append(ends, l)
		}
	}
	return ends
}

func TestServer_a_flagged_session_whose_session_file_is_gone_leaves_the_board_at_the_second_scan_for_good(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	file := holds(t, sessions, "s1")
	_, setup := dated()
	e := startRex(t, setup, scanning(sessions))
	e.says("s1", idle)
	e.scan()
	e.scan()
	held, before := e.entries("/api/snapshot"), len(e.lines())
	require.NoError(t, os.Remove(file), "setup: remove the session file")

	e.scan()
	once := e.entries("/api/snapshot")
	e.scan()
	shown, changes, ends := e.entries("/api/snapshot"), e.entries(since(before)), e.endLines()
	last := e.lastLine("s1")
	e.restarted()
	e.scan()

	flagged := []map[string]any{flaggedSince(stateOnly("s1"), wentIdle)}
	require.Equal(t, flagged, held, "expected the flag while a running process holds s1")
	require.Equal(t, flagged, once, "expected the flag after one scan that finds s1 held by none")
	require.Equal(t, []map[string]any{}, shown, "expected no stack after the second such scan")
	require.Equal(t, []map[string]any{stateOnly("s1")}, changes, "expected s1 once more, unflagged, for the page to drop")
	require.Equal(t, []loggedLine{endedLine("s1")}, ends, "expected one end logged for s1")
	require.Equal(t, endedLine("s1"), last, "expected the end to be the last line of s1")
	require.Equal(t, []map[string]any{}, e.entries("/api/snapshot"), "expected no stack after a docket restart")
}

func TestServer_a_session_docket_started_whose_process_is_gone_shows_ended_without_its_flag(t *testing.T) {
	t.Parallel()
	_, setup := dated()
	e := startRex(t, setup, scanning(t.TempDir()))
	e.linked("claude-1")
	e.says("claude-1", idle)

	e.scan()
	e.scan()

	require.Equal(t, []map[string]any{markedEnded(e.linkedSession("claude-1"))}, e.entries("/api/snapshot"), "expected claude-1 ended and unflagged")
	require.Equal(t, []loggedLine{endedLine("claude-1")}, e.endLines(), "expected one end logged for claude-1")
}

func TestServer_an_idle_state_after_a_sessions_end_is_flagged_until_two_more_scans(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		end  func(e *rexEnv)
		want []loggedLine
	}{
		{"the session posted the end", func(e *rexEnv) { e.ends("claude-1") },
			[]loggedLine{endedLine("claude-1"), endedLine("claude-1")}},
		{"docket logged the end", func(e *rexEnv) {
			e.scan()
			e.scan()
		}, []loggedLine{endedLine("claude-1"), endedLine("claude-1")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, setup := dated()
			e := startRex(t, setup, scanning(t.TempDir()))
			e.linked("claude-1")
			e.says("claude-1", idle)
			tt.end(e)

			e.says("claude-1", idle)
			e.scan()
			once := e.entries("/api/snapshot")
			e.scan()

			ended := markedEnded(e.linkedSession("claude-1"))
			require.Equal(t, []map[string]any{flaggedSince(markedEnded(e.linkedSession("claude-1")), wentIdle)}, once, "expected the late flag after one scan")
			require.Equal(t, []map[string]any{ended}, e.entries("/api/snapshot"), "expected claude-1 ended and unflagged after the second scan")
			require.Equal(t, tt.want, e.endLines(), "expected a second end logged for claude-1")
		})
	}
}

func TestServer_a_session_resumed_after_its_flag_was_dropped_is_flagged_again_beside_ended(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	clock, setup := dated()
	e := startRex(t, setup, scanning(sessions))
	e.linked("claude-1")
	e.says("claude-1", idle)
	e.scan()
	e.scan()
	holds(t, sessions, "claude-1")
	clock.hold(elevenOhFive)

	e.says("claude-1", idle)
	e.scan()
	e.scan()

	want := []map[string]any{flaggedSince(markedEnded(e.linkedSession("claude-1")), elevenOhFive)}
	require.Equal(t, want, e.entries("/api/snapshot"), "expected claude-1 flagged since 11:05 and ended")
}

func TestServer_the_idle_flag_stays_while_docket_has_no_sessions_folder(t *testing.T) {
	t.Parallel()
	_, setup := dated()
	e := startRex(t, setup, scanning(""))
	e.says("s1", idle)

	e.scan()
	e.scan()

	require.Equal(t, []map[string]any{flaggedSince(stateOnly("s1"), wentIdle)}, e.entries("/api/snapshot"), "expected s1 still flagged")
	require.Empty(t, e.endLines(), "expected no end logged")
}

func TestServer_a_scan_that_cannot_tell_neither_counts_towards_an_end_nor_restarts_the_count(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	unclear := filepath.Join(sessions, "notes.json")
	_, setup := dated()
	e := startRex(t, setup, scanning(sessions))
	e.says("s1", idle)
	e.scan()
	writeFile(t, unclear, `{}`)

	e.scan()
	e.scan()
	uncounted := e.endLines()
	require.NoError(t, os.Remove(unclear), "setup: remove the unclear file")
	e.scan()

	require.Empty(t, uncounted, "expected no end from scans that cannot tell")
	require.Equal(t, []loggedLine{endedLine("s1")}, e.endLines(), "expected the next scan that can tell to be the second miss")
}

func TestServer_a_scan_that_finds_the_session_held_restarts_the_count(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	_, setup := dated()
	e := startRex(t, setup, scanning(sessions))
	e.says("s1", idle)
	e.scan()
	file := holds(t, sessions, "s1")
	e.scan()
	require.NoError(t, os.Remove(file), "setup: remove the session file")

	e.scan()
	once := e.endLines()
	e.scan()

	require.Empty(t, once, "expected no end at the first miss after s1 was held")
	require.Equal(t, []loggedLine{endedLine("s1")}, e.endLines(), "expected the end at the second miss in a row")
}

func TestServer_a_session_with_an_open_card_is_ended_only_once_the_card_is_sent_and_it_is_flagged(t *testing.T) {
	t.Parallel()
	_, setup := dated()
	e := startRex(t, setup, scanning(t.TempDir()))
	e.asks("s1", "Which port?")
	e.says("s1", idle)

	e.scan()
	e.scan()
	stacks, open := e.idleStacks("/api/snapshot"), e.endLines()
	e.requireOK(e.answer("c1", "8080"))
	e.requireOK(e.send("s1"))
	e.scan()
	e.scan()

	require.Equal(t, []idleStack{{"s1", 0, []string{"c1:open"}}}, stacks, "expected c1 to stay")
	require.Empty(t, open, "expected no end while c1 is open")
	require.Equal(t, []loggedLine{endedLine("s1")}, e.endLines(), "expected one end once c1 is sent")
	require.Equal(t, []idleStack{{"s1", 0, []string{}}}, e.idleStacks("/api/snapshot"), "expected s1 unflagged with no card, which the page hides")
}

func TestServer_logs_no_end_for_a_session_that_shows_no_idle_flag(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		given func(e *rexEnv, logDir string)
	}{
		{"busy", func(e *rexEnv, _ string) { e.says("claude-1", busy) }},
		{"docket off", func(e *rexEnv, _ string) {
			e.says("claude-1", idle)
			e.turnsOff("claude-1")
		}},
		{"removed", func(e *rexEnv, _ string) {
			e.says("claude-1", idle)
			e.removed("ch1", "claude-1")
		}},
		{"idle after its removal", func(e *rexEnv, _ string) {
			e.removed("ch1", "claude-1")
			e.says("claude-1", idle)
		}},
		{"landing", func(e *rexEnv, _ string) {
			e.landed("claude-1")
			e.says("claude-1", idle)
		}},
		{"landed", func(e *rexEnv, logDir string) {
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(0)
			e.says("claude-1", idle)
		}},
		{"replaced", func(e *rexEnv, logDir string) {
			e.landed("claude-1")
			e.replaced(logDir)
			e.says("claude-1", idle)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sessions := t.TempDir()
			e, logDir := startLand(t, scanning(sessions))
			e.linked("claude-1")
			tt.given(e, logDir)

			e.scan()
			e.scan()

			require.Empty(t, e.endLines(), "expected no end logged for claude-1")
		})
	}
}

// A failed request for the hand-off leaves the landing open and the session
// flagged.
func TestServer_the_end_of_a_gone_session_first_takes_the_hand_off_it_finished(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t, scanning(t.TempDir()))
	e.standIn("fail-send", "Error: no server\n")
	e.poll(10 * time.Minute)
	e.says("claude-1", idle)
	e.writeHandOff(logDir, "claude-1", handOffFile)
	lines := len(e.lines())

	e.scan()
	e.scan()

	require.Equal(t, []loggedLine{
		{"claude-1", "handoff.complete", map[string]any{"handoff": handedOff}},
		{"claude-1", "feed.settled", map[string]any{"id": "f1"}},
		endedLine("claude-1"),
	}, e.newLines(lines), "expected the hand-off taken before the end of claude-1")
}

func TestServer_an_end_that_cannot_be_logged_is_reported_and_tried_again_at_the_next_scan(t *testing.T) {
	t.Parallel()
	stderr := &syncBuffer{}
	_, setup := dated()
	e := startRex(t, setup, scanning(t.TempDir()), func(s *rexSetup) { s.stderr = stderr })
	e.says("s1", idle)
	e.scan()
	e.log.fail = true

	e.scan()
	failed := e.entries("/api/snapshot")
	e.log.fail = false
	e.scan()

	require.Equal(t, []map[string]any{flaggedSince(stateOnly("s1"), wentIdle)}, failed, "expected the board served with s1 still flagged")
	require.Contains(t, stderr.String(), "s1", "expected the session of the failed end on stderr")
	require.Contains(t, stderr.String(), "disk full", "expected the cause of the failed end on stderr")
	require.Equal(t, []loggedLine{endedLine("s1")}, e.endLines(), "expected the end logged at the next scan")
}
