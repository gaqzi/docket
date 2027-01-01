// Black-box budget: none; each test is one server rule of the hand-off a typed
// land leads to: which file counts as one at the poll (Server.Poll, which the
// binary's run is tested to start in cmd/docket), the restart it starts when
// all goes well, the new session's first prompt from it, what calls a landing
// off, a second land, and the landing's label in a changes reply.

package server_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const openFailed = "restart failed: rex could not open the tab: Error: no server"

func TestServer_a_complete_hand_off_starts_a_new_session_from_it_and_closes_the_old_tab(t *testing.T) {
	t.Parallel()
	var logDir string
	e := startRex(t, func(s *rexSetup) {
		logDir = filepath.Dir(s.home)
		s.logDir = logDir
	})
	old := e.started(startRequest("p1:1", "docket", "bypassPermissions", firstPrompt))
	e.requireOK(e.reportIn("claude-1", old.TabLabel))
	e.landed("claude-1")
	dir := filepath.Join(e.workspace, "docket")
	e.writeHandOff(logDir, "claude-1", handOffFile)
	calls, lines := len(e.rexCalls()), len(e.lines())

	e.poll(4 * time.Minute)
	tabLabel := e.openedTabLabel()
	gotCalls, gotLines, shown := e.rexCallsAfter(calls), e.newLines(lines), e.load()
	e.poll(10 * time.Minute)
	e.poll(time.Hour)

	require.NotEqual(t, old.TabLabel, tabLabel, "expected a tab label of its own")
	require.Equal(t, [][]string{{"ls", "--json"}, windowArgs(tabLabel, dir, "bypassPermissions", "sonnet", restartPrompt), blockListArgs("window:w1"), closeArgs("window:w1")}, gotCalls, "the rex calls of the restart")
	require.Equal(t, []loggedLine{
		{"claude-1", "handoff.complete", map[string]any{"handoff": handedOff}},
		{"claude-1", "restart.opening", map[string]any{"tab": tabLabel}},
		{"claude-1", "session.started", map[string]any{"token": tabLabel, "window": "window:w2",
			"project": "docket", "dir": dir, "mode": "bypassPermissions", "model": "sonnet", "prompt": restartPrompt}},
		{"claude-1", "session.closed", map[string]any{"window": "window:w1"}},
		{"claude-1", "session.replaced", map[string]any{"tab": tabLabel}},
	}, gotLines, "the lines of the restart")
	replaced := e.linkedSession("claude-1")
	replaced["replacedBy"] = tabLabel
	e.requireJSON(e.loadedBoard(9, replaced), shown, 200)
	require.Equal(t, gotCalls, e.rexCallsAfter(calls), "no rex call by later polls")
	require.Equal(t, gotLines, e.newLines(lines), "nothing logged by later polls")
	e.requireJSON(`{}`, e.reportIn("claude-2", tabLabel), 200)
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
			e.requireOK(e.reportIn("claude-1", start.TabLabel))
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", handOffFile)

			e.poll(0)

			require.Equal(t, windowArgs(e.openedTabLabel(), filepath.Join(e.workspace, "docket"), "auto", "sonnet", tt.want), e.lastWindowNew(), "the new tab's prompt")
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
			e.requireOK(e.reportIn("claude-1", start.TabLabel))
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
	e.requireOK(e.reportIn("claude-2", e.openedTabLabel()))
	e.restarted()
	e.landed("claude-2")
	e.writeHandOff(logDir, "claude-2", "land it\nEND OF HANDOVER\n")

	e.pollAfterLandOf("claude-2", 0)

	require.Equal(t, windowArgs(e.openedTabLabel(), filepath.Join(e.workspace, "docket"), "auto", "sonnet", "/workflow:majordomo land it"), e.lastWindowNew(), "the new tab's prompt")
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

			require.Equal(t, windowArgs(e.openedTabLabel(), filepath.Join(e.workspace, "docket"), "auto", "sonnet", "/workflow:majordomo "+tt.want), e.lastWindowNew(), "the new tab's prompt")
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

// overLimit is a hand-off that makes the first prompt after
// "/workflow:majordomo " 102401 bytes long.
var overLimit = strings.Repeat("x", 102_381)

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
			e.requireOK(e.reportIn("claude-1", start.TabLabel))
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
	e.requireOK(e.reportIn("claude-2", e.openedTabLabel()))
	e.restarted()
	e.landed("claude-2")
	e.writeHandOff(logDir, "claude-2", overLimit+"\nEND OF HANDOVER\n")

	e.pollAfterLandOf("claude-2", 0)

	require.Equal(t, "/workflow:majordomo "+fileNotice, shortened(e.newTabPrompt(), overLimit, handOffPath(logDir, "claude-2")), "the new tab's first prompt")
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
		// seq is that of the line that changes the label. It is the last one,
		// but for the lines of the noted entries of the feed after it.
		seq   int
		noted int
		label map[string]any
		// replacement is what the board says of the session's successor.
		replacement func(e *rexEnv) marks
	}{
		{"landed", complete(nothingFile), 5, 0, map[string]any{"landNote": "landed", "closable": true}, notReplaced},
		{"waiting for hand-off", func(e *rexEnv, _ string) { e.poll(10 * time.Minute) }, 5, 0, note(waitingForHandOff), notReplaced},
		{"called off", func(e *rexEnv, _ string) {
			e.asks("claude-1", "Which port?")
			e.poll(0)
		}, 6, 0, note("landing called off: new thread c1"), notReplaced},
		{"restart failed", func(e *rexEnv, logDir string) {
			e.standIn("fail-window", "Error: no server\n")
			complete(handOffFile)(e, logDir)
		}, 7, 1, note(openFailed), notReplaced},
		{"close failed", func(e *rexEnv, logDir string) {
			e.standIn("fail-close", "Error: no server\n")
			complete(handOffFile)(e, logDir)
		}, 8, 1, map[string]any{"landNote": closeFailed, "closable": true}, (*rexEnv).replacedByTab},
		{"replaced", complete(handOffFile), 9, 0, noLabel, (*rexEnv).replacedByTab},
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
				// A failure has its entry on the feed, on the line after it.
				feed := e.feedAt("/api/snapshot")
				require.Len(t, feed, tt.noted, "expected the entries of the failure")
				return boardWith(tt.seq+tt.noted, map[string]any{"sessions": append([]map[string]any{}, sessions...), "home": e.home, "feed": feed})
			}

			before := e.do("GET", "/api/snapshot?since="+strconv.Itoa(tt.seq-1), "", "")
			at := e.do("GET", "/api/snapshot?since="+strconv.Itoa(tt.seq), "", "")

			e.requireJSON(changes(session), before, 200)
			e.requireJSON(changes(), at, 200)
		})
	}
}

func TestServer_the_session_that_takes_over_runs_on_the_model_of_the_old_ones_start(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, field, model string
	}{
		{"a start on a model", `"model":"opus",`, "opus"},
		{"a start with no model", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var logDir string
			e := startRex(t, func(s *rexSetup) {
				logDir = filepath.Dir(s.home)
				s.logDir = logDir
			})
			e.srv.Close()
			dir := filepath.Join(e.workspace, "docket")
			writeFile(t, e.path, `{"v":3,"seq":1,"at":"2026-12-24T10:00:00Z","session":"p1","action":"session.started","data":{"token":"dk-b59ae005","window":"window:w1","project":"docket","dir":"`+dir+`","mode":"auto",`+tt.field+`"prompt":"`+firstPrompt+`"}}`+"\n")
			// The stand-in has the tab of that line, as its window:w1.
			e.standIn("windows", "dk-b59ae005\n")
			e.serve()
			e.requireOK(e.reportIn("claude-1", "dk-b59ae005"))
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", handOffFile)

			e.poll(4 * time.Minute)

			require.Equal(t, windowArgs(e.openedTabLabel(), dir, "auto", tt.model, restartPrompt), e.lastWindowNew(), "the tab of the session that takes over")
		})
	}
}
