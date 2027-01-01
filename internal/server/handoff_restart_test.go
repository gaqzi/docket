// Black-box budget: none; each test is one server rule of the restart of a
// landed session from its hand-off: opening the new tab, a file that is too
// large, a card posted meanwhile, and the old tab closed or, split or not
// closable by rex, left to the owner, with what the board shows of it. A stop
// of docket during the list of the old tab's blocks is in rex_stop_test.go, a
// removal then in remove_test.go.

package server_test

import (
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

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
		// actions are those logged, restart.failed and then its entry's line last.
		actions []string
	}{
		{"the tab cannot be opened", "fail-window", noServer, docketListed, "rex could not open the tab: Error: no server",
			[]string{"ls --json", "window new"}, []string{"handoff.complete", "restart.opening", "restart.failed", "feed.noted"}},
		{"the sessions cannot be listed", "fail-ls", noServer, docketListed, "rex could not list its sessions: Error: no server",
			[]string{"ls --json"}, []string{"handoff.complete", "restart.failed", "feed.noted"}},
		{"the session cannot be created", "fail-new", noServer, noSessions, "rex could not create session docket: Error: no server",
			[]string{"ls --json", "new docket"}, []string{"handoff.complete", "restart.failed", "feed.noted"}},
		{"rex fails to open the tab and says nothing", "fail-window", "", docketListed, "rex could not open the tab: exit status 1",
			[]string{"ls --json", "window new"}, []string{"handoff.complete", "restart.opening", "restart.failed", "feed.noted"}},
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
			require.Equal(t, map[string]any{"error": tt.want}, e.lines()[len(e.lines())-2].Data, "the failure logged")
			require.Equal(t, note("restart failed: "+tt.want), e.label("claude-1"), "the failure shown")

			e.given(readRequest("p1:8", "f1"))
			read := len(e.lines())
			e.poll(2 * time.Hour)
			e.restarted()
			e.poll(3 * time.Hour)

			require.Empty(t, e.newActions(read), "told once")
			require.Empty(t, e.feedIDs(), "expected the feed empty")
		})
	}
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

			require.Equal(t, []loggedLine{tooLargeLine("claude-1"), e.tooLargeNotedLine(logDir)}, e.newLines(lines), "the failure alone, logged once")
			require.Equal(t, calls, e.commands(), "no tab opened, closed or typed into")
			require.Equal(t, marks{"landNote": tooLargeNote}, shown, "the failure shown, and nothing offered to close")
			require.Equal(t, marks{"landNote": tooLargeNote}, shownBack, "the same after a docket restart")
			e.requireNotClosed(notLanded, refused)
			e.requireNotClosed(notLanded, refusedBack)
		})
	}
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
	tabLabel := e.openingTabLabel()
	e.asks("claude-1", "Which port?")
	calls, lines := len(e.commands()), len(e.lines())

	e.poll(time.Minute)
	e.restarted()
	e.poll(time.Hour)
	commands, logged := e.newCommands(calls), e.newLines(lines)
	got := e.reportIn("claude-2", tabLabel)

	require.Equal(t, []loggedLine{
		{"claude-1", "session.started", map[string]any{"token": tabLabel, "window": "window:w2",
			"project": "docket", "dir": filepath.Join(e.workspace, "docket"), "mode": "auto", "model": "sonnet", "prompt": restartPrompt}},
		{"claude-1", "land.called-off", map[string]any{"card": "c1"}},
	}, logged, "the new tab logged, then the landing called off")
	require.Equal(t, []string{"window ls"}, without(commands, "ls --json"), "no tab opened or closed")
	require.Equal(t, note("landing called off: new thread c1"), e.label("claude-1"), "the landing called off")
	e.requireJSON(`{}`, got, 200)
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
			require.Equal(t, marks{"replacedBy": e.openedTabLabel()}, e.marks("claude-1"), "not closable and no failure shown")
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
			replaced := e.lines()[len(e.lines())-2].Data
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
			require.Equal(t, []string{"handoff.complete", "restart.opening", "session.started", "session.replaced", "feed.noted", "session.state"}, actions, "replaced, neither closed nor left")
			require.Equal(t, map[string]any{"tab": e.openedTabLabel(), "closeError": tt.want}, replaced, "the replacement")
			require.Equal(t, marks{"replacedBy": e.openedTabLabel(), "landNote": tt.want, "closable": true}, shown, "the failure shown, and the tab closable")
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
			tabLabel := e.openedTabLabel()

			replaced := e.linkedSession("claude-1")
			replaced["replacedBy"], replaced["closable"] = tabLabel, true
			require.Equal(t, [][]string{{"ls", "--json"}, windowArgs(tabLabel, filepath.Join(e.workspace, "docket"), "auto", "sonnet", restartPrompt), blockListArgs("window:w1")},
				e.rexCallsAfter(calls), "the new tab, then the blocks of the old one, and no close")
			require.Equal(t, []string{"session.started", "session.close-left", "session.replaced"}, e.actions()[len(e.actions())-3:], "left, then replaced")
			require.NotContains(t, e.actions(), "session.closed", "no close logged")
			require.Equal(t, "claude-1", e.lines()[len(e.lines())-3].Session, "the session of the session.started line")
			require.Equal(t, closeLeftLine("claude-1"), e.lines()[len(e.lines())-2], "the line of the tab left")
			require.Equal(t, loggedLine{"claude-1", "session.replaced", map[string]any{"tab": tabLabel}}, e.lines()[len(e.lines())-1], "replaced with no closeError")
			require.Equal(t, bare(replaced), e.bareSessions("/api/snapshot"), "replaced, closable, not ended and nothing flagged")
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
			require.Equal(t, marks{"replacedBy": e.openedTabLabel(), "closable": true}, e.marks("claude-1"), "still replaced and closable")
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
	require.Equal(t, marks{"replacedBy": e.openedTabLabel()}, e.marks("claude-1"), "replaced and not closable")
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
	require.Equal(t, []string{"session.replaced", "feed.noted"}, e.newActions(lines), "the close cut off by the limit the list used up")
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
