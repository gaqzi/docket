// Black-box budget: none; each test is one server rule of the close docket makes
// on its own, at a poll (Server.Poll), of the tab of a session that landed with
// nothing to hand over: when it is made, what leaves the tab to the owner (a
// split tab among it), a close or a list of the tab's blocks that rex fails, a docket restart or stop, the owner's close beside it and a
// new log file. The story has no browser test. The owner's close is tested in
// close_session_test.go.
//
// rex is the stand-in of start_test.go. The session claude-1 is linked in
// window:w1.

package server_test

import (
	"encoding/json/v2"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const noRexServer = "rex could not close the tab: no server running"

// landedInTab is closableEnv that returns the log's folder and the tab label of
// the session's tab too. The session has said nothing of its state.
func landedInTab(t *testing.T, change ...func(*rexSetup)) (e *rexEnv, logDir, tabLabel string) {
	t.Helper()
	e, logDir = startLand(t, change...)
	tabLabel = e.linked("claude-1").TabLabel
	e.landed("claude-1")
	e.writeHandOff(logDir, "claude-1", nothingFile)
	e.poll(0)
	return e, logDir, tabLabel
}

// prompting is a state post of the status that names the last message typed into
// the session.
func prompting(status, lastPrompt string) string {
	return mustJSONString(map[string]string{"status": status, "lastPrompt": lastPrompt, "project": "/work/shop"})
}

// onLandMessage is the state post body naming docket's land message as the last
// typed into claude-1, without which docket leaves its tab.
func (e *rexEnv) onLandMessage(body string) string {
	e.t.Helper()
	post := map[string]string{}
	require.NoError(e.t, json.Unmarshal([]byte(body), &post), "setup: read the state post")
	post["lastPrompt"] = landMessage(e.setup.logDir, "claude-1")
	return mustJSONString(post)
}

// oldLandMessage is the land message as docket worded it before dk-5lb.134.
func oldLandMessage(logDir, session string) string {
	return "land the plane. When the landing is finished, write your hand-off to " + logDir + "/handovers/" + session +
		".md with the Write tool: what the next session should do, or the single line NOTHING TO HAND OVER when nothing is left; make its last line exactly: END OF HANDOVER"
}

// landMessageBeforeSuccessorRule is the land message as docket worded it before
// dk-4e32.
func landMessageBeforeSuccessorRule(logDir, session string) string {
	return "land the plane. This approves only the landings and pushes I have said yes to, and their cleanup; " +
		"a yes to landing on main covers its push unless I said no. When the landing is finished, write your hand-off to " + logDir + "/handovers/" + session +
		".md with the Write tool: what is left of your task, or the single line NOTHING TO HAND OVER when nothing is left; make its last line exactly: END OF HANDOVER"
}

// docketCloseLine is the line of a close docket made on its own.
func docketCloseLine(session, window string) loggedLine {
	return loggedLine{session, "session.closed", map[string]any{"window": window}}
}

func closeFailedLine(session, text string) loggedLine {
	return loggedLine{session, "session.close-failed", map[string]any{"error": text}}
}

// twoBlocks is what rex lists for a tab the owner has split.
const twoBlocks = `{"blocks":[{"block_id":"block:b1","window_id":"window:w1"},{"block_id":"block:b2","window_id":"window:w1"}]}` + "\n"

func blockListArgs(window string) []string {
	return []string{"block", "ls", "-s", "docket", "-w", window, "--json"}
}

// ownClose is the rex calls of a close docket makes on its own.
func ownClose(window string) [][]string {
	return [][]string{blockListArgs(window), closeArgs(window)}
}

func closeLeftLine(session string) loggedLine {
	return loggedLine{session, "session.close-left", map[string]any{}}
}

// looks is two of docket's looks at its landings.
func (e *rexEnv) looks() {
	e.t.Helper()
	e.poll(time.Minute)
	e.poll(2 * time.Minute)
}

// claimsAndFinishes has the session pick up what docket holds for it, work on it
// and say it is idle again.
func (e *rexEnv) claimsAndFinishes(session string) {
	e.t.Helper()
	e.requireOK(e.claim(session))
	e.says(session, e.onLandMessage(busy))
	e.says(session, e.onLandMessage(idle))
}

// requireCloseAnswered requires the reply of a close to be done, or the refusal
// when there is one.
func (e *rexEnv) requireCloseAnswered(refusal string, got reply) {
	e.t.Helper()
	if refusal == "" {
		e.requireJSON(`{}`, got, 200)
		return
	}
	e.requireNotClosed(refusal, got)
}

func TestServer_docket_closes_the_tab_of_a_landed_session_once_it_says_it_is_idle(t *testing.T) {
	t.Parallel()
	e, _, _ := landedInTab(t)
	e.says("claude-1", e.onLandMessage(busy))
	calls := len(e.rexCalls())
	e.looks()
	whileBusy := e.rexCallsAfter(calls)
	e.says("claude-1", e.onLandMessage(idle))
	lines := len(e.lines())

	e.looks()
	shown := e.bareSessions("/api/snapshot")
	e.restarted()
	e.poll(time.Hour)

	require.Equal(t, [][]string{}, whileBusy, "no rex call while the session is busy")
	require.Equal(t, ownClose("window:w1"), e.rexCallsAfter(calls), "rex asked once to close the tab")
	require.Equal(t, []loggedLine{docketCloseLine("claude-1", "window:w1")}, e.newLines(lines), "the one line of the close")
	require.Equal(t, bare(e.endedSession("claude-1")), shown, "ended, not landed, not closable and not flagged")
	require.Equal(t, bare(e.endedSession("claude-1")), e.bareSessions("/api/snapshot"), "the same after a docket restart")
}

// Sessions were labelled "dk-" and 8 hex digits before dk-ohe1.
func TestServer_a_session_labelled_before_the_words_is_shown_landed_and_closed(t *testing.T) {
	t.Parallel()
	e, logDir := startLand(t)
	e.srv.Close()
	writeFile(t, e.path, `{"seq":1,"at":"2026-12-24T10:00:00Z","session":"p1","action":"session.started","data":{"change":"p1:1","format":"change","token":"dk-b59ae005","window":"window:w7","project":"docket","dir":"`+filepath.Join(e.workspace, "docket")+`","mode":"auto","prompt":"`+firstPrompt+`"}}`+"\n"+
		`{"seq":2,"at":"2026-12-24T10:00:01Z","session":"claude-1","action":"session.linked","data":{"tab":"dk-b59ae005"}}`+"\n")
	e.standIn("windows.json", `{"windows":[{"window_id":"window:w7","label":"dk-b59ae005","focused_block_id":"block:b7"}]}`)
	e.serve()

	shown := e.load()
	e.landed("claude-1")
	landing := e.rexCalls()
	e.writeHandOff(logDir, "claude-1", nothingFile)
	e.poll(0)
	e.says("claude-1", e.onLandMessage(idle))
	e.looks()

	e.requireJSON(e.loadedBoard(2, e.linkedSession("claude-1")), shown, 200)
	require.Equal(t, typingCalls("block:b7", landMessage(logDir, "claude-1")), landing, "the land typed into its tab")
	require.Equal(t, ownClose("window:w7"), e.rexCallsAfter(len(landing)), "its tab closed")
}

func TestServer_dockets_own_messages_do_not_keep_the_tab_open(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		message func(logDir string) string
	}{
		{"the land message", func(logDir string) string { return landMessage(logDir, "claude-1") }},
		{"the request for the hand-off", func(logDir string) string { return askAgainMessage(logDir, "claude-1") }},
		{"the land message as worded before dk-5lb.134", func(logDir string) string { return oldLandMessage(logDir, "claude-1") }},
		{"the land message as worded before dk-4e32", func(logDir string) string { return landMessageBeforeSuccessorRule(logDir, "claude-1") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir, _ := landedInTab(t)
			e.says("claude-1", prompting("idle", tt.message(logDir)))
			calls, lines := len(e.rexCalls()), len(e.lines())

			e.looks()

			require.Equal(t, ownClose("window:w1"), e.rexCallsAfter(calls), "rex asked once to close the tab")
			require.Equal(t, []loggedLine{docketCloseLine("claude-1", "window:w1")}, e.newLines(lines), "the one line of the close")
		})
	}
}

// A state posted before the session has read the land message still names the
// message the owner wrote before the land.
func TestServer_a_message_from_before_the_land_posted_again_does_not_keep_the_tab_open(t *testing.T) {
	t.Parallel()
	e, logDir := startLand(t)
	e.linked("claude-1")
	e.says("claude-1", prompting("busy", "yes, land it on main"))
	e.landed("claude-1")
	e.says("claude-1", prompting("busy", "yes, land it on main"))
	e.writeHandOff(logDir, "claude-1", nothingFile)
	e.poll(0)
	e.says("claude-1", prompting("idle", landMessage(logDir, "claude-1")))
	calls := len(e.rexCalls())

	e.looks()

	require.Equal(t, ownClose("window:w1"), e.rexCallsAfter(calls), "rex asked once to close the tab")
}

// The session may say it is idle before it has read the land message.
func TestServer_a_tab_whose_last_message_is_the_owners_from_before_the_land_is_left_open(t *testing.T) {
	t.Parallel()
	e, logDir := startLand(t)
	e.linked("claude-1")
	e.says("claude-1", prompting("busy", "yes, land it on main"))
	e.landed("claude-1")
	e.writeHandOff(logDir, "claude-1", nothingFile)
	e.poll(0)
	e.says("claude-1", prompting("idle", "yes, land it on main"))
	calls := len(e.rexCalls())

	e.looks()

	require.Equal(t, [][]string{}, e.rexCallsAfter(calls), "rex not asked to close the tab")
}

func TestServer_docket_leaves_the_tab_to_the_owner(t *testing.T) {
	t.Parallel()
	says := func(body string) func(*rexEnv, string, string) {
		return func(e *rexEnv, _, _ string) { e.says("claude-1", e.onLandMessage(body)) }
	}
	// wrote is a session that is idle, the last message typed into it being one
	// made with the log's folder.
	wrote := func(message func(logDir string) string) func(*rexEnv, string, string) {
		return func(e *rexEnv, logDir, _ string) { e.says("claude-1", prompting("idle", message(logDir))) }
	}
	text := func(message string) func(*rexEnv, string, string) {
		return wrote(func(string) string { return message })
	}
	// asked is an idle session that has asked c1 since landing.
	asked := func(then func(*rexEnv)) func(*rexEnv, string, string) {
		return func(e *rexEnv, _, _ string) {
			e.asks("claude-1", "Which port?")
			then(e)
			e.says("claude-1", e.onLandMessage(idle))
		}
	}
	tests := []struct {
		name string
		// given brings the landed session claude-1 to the situation.
		given func(e *rexEnv, logDir, tabLabel string)
		// refusal is what the owner's close is then refused with, "" when it works.
		refusal string
	}{
		{"it last said it is busy", says(busy), ""},
		{"it last said it is waiting", says(prompted), ""},
		{"it has said nothing of its state", func(*rexEnv, string, string) {}, ""},
		{"it says it is idle and names no last message", func(e *rexEnv, _, _ string) { e.says("claude-1", idle) }, ""},
		{"the owner wrote to it", text("now add a test too"), ""},
		{"the owner wrote the opening words alone", text("land the plane"), ""},
		{"the owner wrote the opening words and no path", text("land the plane. Skip the push."), ""},
		{"the owner named the hand-off file", wrote(func(logDir string) string {
			return "what is in " + handOffPath(logDir, "claude-1") + "?"
		}), ""},
		{"the path without the opening words", wrote(func(logDir string) string {
			return "land the plane, then write to " + handOffPath(logDir, "claude-1")
		}), ""},
		{"a land message with another session's path", wrote(func(logDir string) string {
			return landMessage(logDir, "claude-2")
		}), ""},
		{"a request with another session's path", wrote(func(logDir string) string {
			return askAgainMessage(logDir, "claude-2")
		}), ""},
		{"the owner wrote, and a state since names no message", func(e *rexEnv, _, _ string) {
			e.says("claude-1", prompting("busy", "now add a test too"))
			e.says("claude-1", idle)
		}, ""},
		{"the owner wrote, and docket's request was typed after", func(e *rexEnv, logDir, _ string) {
			e.says("claude-1", prompting("busy", "now add a test too"))
			e.says("claude-1", prompting("idle", askAgainMessage(logDir, "claude-1")))
		}, ""},
		{"the owner wrote before a docket restart, and docket's request was typed after", func(e *rexEnv, logDir, _ string) {
			e.says("claude-1", prompting("busy", "now add a test too"))
			e.restarted()
			e.says("claude-1", prompting("idle", askAgainMessage(logDir, "claude-1")))
		}, ""},
		{"it asked since landing, the card open", asked(func(*rexEnv) {}),
			"claude-1 has outstanding threads: c1 (open)"},
		{"it asked since landing, the card answered", asked(func(e *rexEnv) { e.requireOK(e.answer("c1", "8080")) }),
			"claude-1 has outstanding threads: c1 (answered)"},
		{"it asked since landing, the answer picked up", asked(func(e *rexEnv) {
			e.requireOK(e.answer("c1", "8080"))
			e.requireOK(e.send("claude-1"))
			e.requireOK(e.claim("claude-1"))
		}), ""},
		{"it asked since landing, the card withdrawn", asked(func(e *rexEnv) {
			e.requireOK(e.withdraw("claude-1", `["c1"]`))
		}), ""},
		{"docket was turned off in it, then it said it is idle", func(e *rexEnv, _, _ string) {
			e.turnsOff("claude-1")
			e.says("claude-1", e.onLandMessage(idle))
		}, ""},
		{"it said it is idle, then docket was turned off in it", func(e *rexEnv, _, _ string) {
			e.says("claude-1", e.onLandMessage(idle))
			e.turnsOff("claude-1")
		}, ""},
		{"it has ended", func(e *rexEnv, _, _ string) {
			e.says("claude-1", e.onLandMessage(idle))
			e.ends("claude-1")
		}, ""},
		{"it ended and then said it is idle", func(e *rexEnv, _, _ string) {
			e.ends("claude-1")
			e.says("claude-1", e.onLandMessage(idle))
		}, ""},
		{"it ended and has linked again from the same tab", func(e *rexEnv, _, tabLabel string) {
			e.ends("claude-1")
			e.requireOK(e.reportIn("claude-1", tabLabel))
			e.says("claude-1", e.onLandMessage(idle))
		}, ""},
		{"the owner removed it", func(e *rexEnv, _, _ string) {
			e.says("claude-1", e.onLandMessage(idle))
			e.removed(removeChange, "claude-1")
		}, ""},
		{"the owner removed it, then it said it is idle", func(e *rexEnv, _, _ string) {
			e.removed(removeChange, "claude-1")
			e.says("claude-1", e.onLandMessage(idle))
		}, ""},
		{"it has a message it has not picked up", func(e *rexEnv, _, _ string) {
			e.says("claude-1", e.onLandMessage(idle))
			e.messaged("claude-1", "Continue")
		}, ""},
		{"it picked up a message, and its states since still name docket's land message", func(e *rexEnv, _, _ string) {
			e.says("claude-1", e.onLandMessage(idle))
			e.messaged("claude-1", "/compact")
			e.claimsAndFinishes("claude-1")
		}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir, tabLabel := landedInTab(t)
			tt.given(e, logDir, tabLabel)
			calls, lines := len(e.rexCalls()), len(e.lines())

			e.looks()
			e.restarted()
			e.poll(time.Hour)
			polled, logged := e.rexCallsAfter(calls), e.newLines(lines)
			got := e.close("p1:9", "claude-1")

			require.Equal(t, [][]string{}, polled, "rex not asked to close the tab")
			require.Equal(t, []loggedLine{}, logged, "nothing logged by docket's looks")
			e.requireCloseAnswered(tt.refusal, got)
		})
	}
}

// The landing is what began with "land the plane", so what the owner wrote while
// the hand-off was still to come counts too.
func TestServer_a_message_the_owner_wrote_before_the_hand_off_was_complete_keeps_the_tab_open(t *testing.T) {
	t.Parallel()
	e, logDir := landedEnv(t)
	e.says("claude-1", prompting("busy", "wait, keep this open"))
	e.writeHandOff(logDir, "claude-1", nothingFile)
	e.poll(0)
	e.says("claude-1", e.onLandMessage(idle))
	calls := len(e.rexCalls())

	e.looks()

	require.Equal(t, [][]string{}, e.rexCallsAfter(calls), "rex not asked to close the tab")
}

func TestServer_a_session_that_ended_after_its_land_and_before_docket_read_the_hand_off_keeps_its_tab(t *testing.T) {
	t.Parallel()
	e, logDir := startLand(t)
	tabLabel := e.linked("claude-1").TabLabel
	e.landed("claude-1")
	e.writeHandOff(logDir, "claude-1", nothingFile)
	e.ends("claude-1")
	e.requireOK(e.reportIn("claude-1", tabLabel))
	e.says("claude-1", e.onLandMessage(idle))
	calls := len(e.rexCalls())

	e.looks()

	require.Equal(t, [][]string{}, e.rexCallsAfter(calls), "rex not asked to close the tab")
}

// The session may have landed itself after the owner removed it.
func TestServer_a_session_the_owner_removed_before_it_landed_keeps_its_tab(t *testing.T) {
	t.Parallel()
	e, logDir := startLand(t)
	e.linked("claude-1")
	e.removed(removeChange, "claude-1")
	e.landed("claude-1")
	e.writeHandOff(logDir, "claude-1", nothingFile)
	e.poll(0)
	e.says("claude-1", e.onLandMessage(idle))
	calls, lines := len(e.rexCalls()), len(e.lines())

	e.looks()
	e.restarted()
	e.poll(time.Hour)
	polled, logged := e.rexCallsAfter(calls), e.newLines(lines)
	got := e.close("p1:9", "claude-1")

	require.Equal(t, [][]string{}, polled, "rex not asked to close the tab")
	require.Equal(t, []loggedLine{}, logged, "nothing logged by docket's looks")
	e.requireJSON(`{}`, got, 200)
}

// The session claims an answer before it submits it and says it is busy, so the
// idle it said before the claim does not tell that it is done.
func TestServer_an_answer_picked_up_with_no_state_said_since_keeps_the_tab_open(t *testing.T) {
	t.Parallel()
	e, logDir := startLand(t)
	e.linked("claude-1")
	e.asks("claude-1", "Which port?")
	e.requireOK(e.answer("c1", "8080"))
	e.requireOK(e.send("claude-1"))
	e.landed("claude-1")
	e.writeHandOff(logDir, "claude-1", nothingFile)
	e.poll(0)
	e.says("claude-1", e.onLandMessage(idle))
	e.requireOK(e.claim("claude-1"))
	calls, lines := len(e.rexCalls()), len(e.lines())

	e.looks()
	e.restarted()
	e.poll(time.Hour)
	polled, logged := e.rexCallsAfter(calls), e.newLines(lines)
	got := e.close("p1:9", "claude-1")

	require.Equal(t, [][]string{}, polled, "rex not asked to close the tab")
	require.Equal(t, []loggedLine{}, logged, "nothing logged by docket's looks")
	e.requireJSON(`{}`, got, 200)
}

func TestServer_docket_closes_the_tab_once_what_held_it_is_over(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// held runs before the land, and then until and over after it.
		held, until, over func(e *rexEnv)
	}{
		{"it was waiting", func(*rexEnv) {},
			func(e *rexEnv) { e.says("claude-1", e.onLandMessage(prompted)) },
			func(e *rexEnv) { e.says("claude-1", e.onLandMessage(idle)) }},
		{"an answer it had not picked up", func(e *rexEnv) {
			e.asks("claude-1", "Which port?")
			e.requireOK(e.answer("c1", "8080"))
			e.requireOK(e.send("claude-1"))
		},
			func(e *rexEnv) { e.says("claude-1", e.onLandMessage(idle)) },
			func(e *rexEnv) { e.claimsAndFinishes("claude-1") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := startLand(t)
			e.linked("claude-1")
			tt.held(e)
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(0)
			tt.until(e)
			calls := len(e.rexCalls())
			e.looks()
			before := e.rexCallsAfter(calls)

			tt.over(e)
			e.looks()

			require.Equal(t, [][]string{}, before, "rex not asked to close the tab while held")
			require.Equal(t, ownClose("window:w1"), e.rexCallsAfter(calls), "rex asked once to close the tab")
		})
	}
}

func TestServer_docket_closes_no_tab_within_10_seconds_of_its_start(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// said is what the session says within those seconds.
		said string
		want [][]string
	}{
		{"an idle session is closed after them", idle, ownClose("window:w1")},
		{"a session that says it is busy by then is left", busy, [][]string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _, _ := landedInTab(t)
			e.says("claude-1", e.onLandMessage(idle))
			e.restarted()
			calls := len(e.rexCalls())

			e.clock.advance(10*time.Second - time.Millisecond)
			e.docket.Poll(t.Context())
			early := e.rexCallsAfter(calls)
			e.says("claude-1", e.onLandMessage(tt.said))
			e.clock.advance(time.Millisecond)
			e.docket.Poll(t.Context())

			require.Equal(t, [][]string{}, early, "rex not asked within 10 seconds of the start")
			require.Equal(t, tt.want, e.rexCallsAfter(calls), "the rex calls after them")
		})
	}
}

func TestServer_a_tab_docket_cannot_close_shows_why_stays_closable_and_is_not_tried_again(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		status string
		stderr string
		want   string
	}{
		{"exit 1", "1", "no server running", noRexServer},
		{"exit 3 with another message", "3", "Error: server busy", busyServer},
		{"not found with another exit", "1", "Error: socket not found", "rex could not close the tab: Error: socket not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _, _ := landedInTab(t)
			e.says("claude-1", e.onLandMessage(idle))
			e.standIn("fail-close", tt.stderr+"\n")
			e.standIn("close-status", tt.status)
			calls, lines := len(e.rexCalls()), len(e.lines())

			e.poll(time.Minute)
			shown := e.idleMarks("claude-1")
			e.removeStandIn("fail-close")
			e.poll(2 * time.Minute)
			e.restarted()
			e.poll(time.Hour)
			shownBack := e.idleMarks("claude-1")
			polled, logged := e.rexCallsAfter(calls), e.newLines(lines)
			closed := e.close(closeChange, "claude-1")

			require.Equal(t, marks{"landNote": tt.want, "closable": true}, shown, "why, still closable and not flagged")
			require.Equal(t, marks{"landNote": tt.want, "closable": true}, shownBack, "the same after a docket restart")
			require.Equal(t, ownClose("window:w1"), polled, "rex asked once by docket")
			require.Equal(t, []loggedLine{closeFailedLine("claude-1", tt.want), e.tabOpenLine(tt.want)}, logged, "the failure logged once")
			e.requireJSON(`{}`, closed, 200)
		})
	}
}

func TestServer_a_window_rex_no_longer_finds_at_dockets_own_close_counts_as_closed(t *testing.T) {
	t.Parallel()
	const gone = "Error: window target \"window:w1\" not found\n"
	tests := []struct {
		name  string
		given func(e *rexEnv)
	}{
		{"gone before its blocks are listed", func(e *rexEnv) {
			e.standIn("fail-block-ls", gone)
			e.standIn("block-ls-status", "3")
		}},
		{"gone once its blocks are listed", func(*rexEnv) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _, _ := landedInTab(t)
			e.says("claude-1", e.onLandMessage(idle))
			e.standIn("fail-close", gone)
			e.standIn("close-status", "3")
			tt.given(e)
			calls, lines := len(e.rexCalls()), len(e.lines())

			e.looks()

			require.Equal(t, ownClose("window:w1"), e.rexCallsAfter(calls), "the list, then the close")
			require.Equal(t, []loggedLine{docketCloseLine("claude-1", "window:w1")}, e.newLines(lines), "the close logged")
		})
	}
}

func TestServer_a_tab_split_into_more_than_one_block_is_left_to_the_owner(t *testing.T) {
	t.Parallel()
	e, _, _ := landedInTab(t)
	e.says("claude-1", e.onLandMessage(idle))
	e.standIn("blocks.json", twoBlocks)
	calls, lines := len(e.rexCalls()), len(e.lines())

	e.poll(time.Minute)
	shown := e.idleMarks("claude-1")
	e.removeStandIn("blocks.json")
	e.poll(2 * time.Minute)
	e.restarted()
	e.poll(time.Hour)
	shownBack := e.idleMarks("claude-1")
	polled, logged := e.rexCallsAfter(calls), e.newLines(lines)
	closed := e.close(closeChange, "claude-1")

	require.Equal(t, [][]string{blockListArgs("window:w1")}, polled, "the blocks listed once and no close")
	require.Equal(t, []loggedLine{closeLeftLine("claude-1")}, logged, "the tab logged as left, once")
	require.Equal(t, marks{"landNote": "landed", "closable": true}, shown, "landed as before, closable and not flagged")
	require.Equal(t, marks{"landNote": "landed", "closable": true}, shownBack, "the same after a docket restart")
	e.requireJSON(`{}`, closed, 200)
	require.Equal(t, [][]string{blockListArgs("window:w1"), closeArgs("window:w1")}, e.rexCallsAfter(calls), "the owner's close lists no blocks")
}

func TestServer_a_tab_whose_blocks_docket_cannot_list_is_not_closed_and_shows_why(t *testing.T) {
	t.Parallel()
	const cannot = "rex could not list the blocks of the tab: "
	tests := []struct {
		name string
		// file of the stand-in holds content, and status is the list's exit status.
		file, content, status string
		want                  string
	}{
		{"exit 1", "fail-block-ls", "no server running\n", "1", cannot + "no server running"},
		{"exit 3 with another message", "fail-block-ls", "Error: server busy\n", "3", cannot + "Error: server busy"},
		{"not found with another exit", "fail-block-ls", "Error: socket not found\n", "1", cannot + "Error: socket not found"},
		{"output that is not JSON", "blocks.json", "block:b1\n", "0", cannot + `no blocks in "block:b1\n"`},
		{"no block in the list", "blocks.json", `{"blocks":[]}`, "0", cannot + `no blocks in "{\"blocks\":[]}"`},
		{"no list", "blocks.json", "{}\n", "0", cannot + `no blocks in "{}\n"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _, _ := landedInTab(t)
			e.says("claude-1", e.onLandMessage(idle))
			e.standIn(tt.file, tt.content)
			e.standIn("block-ls-status", tt.status)
			calls, lines := len(e.rexCalls()), len(e.lines())

			e.poll(time.Minute)
			shown := e.idleMarks("claude-1")
			e.removeStandIn(tt.file)
			e.poll(2 * time.Minute)
			e.restarted()
			e.poll(time.Hour)
			shownBack := e.idleMarks("claude-1")
			polled, logged := e.rexCallsAfter(calls), e.newLines(lines)
			closed := e.close(closeChange, "claude-1")

			require.Equal(t, [][]string{blockListArgs("window:w1")}, polled, "the blocks listed once and no close")
			require.Equal(t, []loggedLine{closeFailedLine("claude-1", tt.want), e.tabOpenLine(tt.want)}, logged, "the failure logged once")
			require.Equal(t, marks{"landNote": tt.want, "closable": true}, shown, "why, still closable and not flagged")
			require.Equal(t, marks{"landNote": tt.want, "closable": true}, shownBack, "the same after a docket restart")
			e.requireJSON(`{}`, closed, 200)
		})
	}
}

func TestServer_what_happens_while_docket_lists_the_blocks_of_a_tab_holds_its_close(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		meanwhile func(e *rexEnv)
		// later is the rex calls once the session is idle on docket's message again.
		later [][]string
	}{
		{"it says it is busy", func(e *rexEnv) { e.says("claude-1", e.onLandMessage(busy)) },
			[][]string{blockListArgs("window:w1"), blockListArgs("window:w1"), closeArgs("window:w1")}},
		{"the owner writes to it", func(e *rexEnv) { e.says("claude-1", prompting("idle", "now add a test too")) },
			[][]string{blockListArgs("window:w1")}},
		{"the owner sends it a message", func(e *rexEnv) { e.messaged("claude-1", "Continue") },
			[][]string{blockListArgs("window:w1")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _, _ := landedInTab(t)
			e.says("claude-1", e.onLandMessage(idle))
			e.standIn("hold-block-ls", "")
			calls, lines := len(e.rexCalls()), len(e.lines())
			wait := e.pollInBackground(time.Minute)
			e.awaitCommand("block ls")

			tt.meanwhile(e)
			e.removeStandIn("hold-block-ls")
			wait()
			during, logged := e.rexCallsAfter(calls), e.newActions(lines)
			e.says("claude-1", e.onLandMessage(idle))
			e.poll(2 * time.Minute)

			require.Equal(t, [][]string{blockListArgs("window:w1")}, during, "no close after the list")
			require.NotContains(t, logged, "session.closed", "no close logged")
			require.NotContains(t, logged, "session.close-failed", "no failure logged")
			require.Equal(t, tt.later, e.rexCallsAfter(calls), "the rex calls once it is idle again")
		})
	}
}

func TestServer_docket_stopped_between_the_hand_off_and_the_line_of_its_close_closes_the_tab_after_its_next_start(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// stop stops docket and starts it again.
		stop func(e *rexEnv)
	}{
		{"before the close", func(e *rexEnv) { e.restarted() }},
		{"after rex closed the tab and before its line", func(e *rexEnv) {
			e.poll(time.Minute)
			e.cutAfter("session.state")
			e.standIn("fail-block-ls", "Error: window target \"window:w1\" not found\n")
			e.standIn("block-ls-status", "3")
			e.standIn("fail-close", "Error: window target \"window:w1\" not found\n")
			e.standIn("close-status", "3")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _, _ := landedInTab(t)
			e.says("claude-1", e.onLandMessage(idle))
			lines := len(e.lines())
			tt.stop(e)
			calls := len(e.rexCalls())

			e.looks()

			require.Equal(t, ownClose("window:w1"), e.rexCallsAfter(calls), "rex asked once after the start")
			require.Equal(t, []loggedLine{docketCloseLine("claude-1", "window:w1")}, e.newLines(lines), "one line")
		})
	}
}

func TestServer_docket_stopped_during_its_own_close_finishes_and_logs_it_before_it_exits(t *testing.T) {
	t.Parallel()
	e, _, _ := landedInTab(t)
	e.says("claude-1", e.onLandMessage(idle))
	e.standIn("hold-close", "")
	calls, lines := len(e.commands()), len(e.lines())
	wait := e.pollInBackground(time.Minute)
	e.awaitCommand("window close")

	early := e.closeWhileHeld("hold-close")
	got := stopSeen{Early: early, Actions: e.newActions(lines), Commands: e.newCommands(calls)}
	wait()

	require.Equal(t, stopSeen{Actions: []string{"session.closed"}, Commands: []string{"block ls", "window close"}}, got, "expected Close to wait for the close and its line")
}

func TestServer_docket_stopped_while_it_lists_the_blocks_of_a_tab_logs_the_outcome_before_it_exits(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, file, content string
		want                stopSeen
	}{
		{"a split tab", "blocks.json", twoBlocks,
			stopSeen{Actions: []string{"session.close-left"}, Commands: []string{"block ls"}}},
		{"a list rex fails", "fail-block-ls", "no server running\n",
			stopSeen{Actions: []string{"session.close-failed", "feed.noted"}, Commands: []string{"block ls"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _, _ := landedInTab(t)
			e.says("claude-1", e.onLandMessage(idle))
			e.standIn(tt.file, tt.content)
			e.standIn("hold-block-ls", "")
			calls, lines := len(e.commands()), len(e.lines())
			wait := e.pollInBackground(time.Minute)
			e.awaitCommand("block ls")

			early := e.closeWhileHeld("hold-block-ls")
			got := stopSeen{Early: early, Actions: e.newActions(lines), Commands: e.newCommands(calls)}
			wait()

			require.Equal(t, tt.want, got, "expected Close to wait for the list and its line")
		})
	}
}

func TestServer_a_stopping_server_begins_no_close_of_its_own(t *testing.T) {
	t.Parallel()
	e, _, _ := landedInTab(t)
	e.says("claude-1", e.onLandMessage(idle))
	calls, lines := len(e.commands()), len(e.lines())
	e.stopping()

	e.poll(time.Minute)

	require.Equal(t, stopSeen{Actions: []string{}, Commands: []string{}}, stopSeen{Actions: e.newActions(lines), Commands: e.newCommands(calls)}, "expected nothing asked or logged")
}

// The session has ended by the time the owner removes it, so it leaves with a new
// log file that the remove starts, and the board then takes no line of it.
func TestServer_no_entry_for_a_tab_docket_could_not_close_after_the_owner_removed_the_session(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// later is how long after the close began the owner removes the session.
		later  time.Duration
		logged []string
	}{
		{"removed in the same log file", 0, []string{"session.close-failed"}},
		{"removed with a line that starts a new log file", aDayOn, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _, _ := landedInTab(t, func(s *rexSetup) { s.opts = append(s.opts, daily(filepath.Join(s.logDir, "log.jsonl"))) })
			e.says("claude-1", e.onLandMessage(idle))
			e.standIn("hold-close", "")
			e.standIn("fail-close", "no server running\n")
			wait := e.pollInBackground(time.Minute)
			e.awaitCommand("window close")
			// The poll holds the clock, which goes on from here.
			e.clock.hold(time.Time{})
			e.ends("claude-1")
			e.clock.advance(tt.later)
			e.removed(removeChange, "claude-1")
			lines := len(e.lines())

			e.removeStandIn("hold-close")
			wait()

			require.Equal(t, tt.logged, e.newActions(lines), "expected no entry after the failure")
			require.Empty(t, e.feedIDs(), "expected the feed empty")
		})
	}
}

func TestServer_the_owners_close_while_docket_closes_the_tab_asks_rex_once(t *testing.T) {
	t.Parallel()
	e, _, _ := landedInTab(t)
	e.says("claude-1", e.onLandMessage(idle))
	e.standIn("hold-close", "")
	calls, lines := len(e.rexCalls()), len(e.lines())
	wait := e.pollInBackground(time.Minute)
	e.awaitCommand("window close")

	owners := e.inBackground(t.Context(), closeRequest(closeChange, "claude-1"))
	// Time for the owner's close to arrive while rex runs.
	e.neverAskRexPast(calls+2, 500*time.Millisecond)
	e.removeStandIn("hold-close")
	got := e.received(owners)
	wait()

	e.requireNotClosed("claude-1 is already closed", got)
	require.Equal(t, ownClose("window:w1"), e.rexCallsAfter(calls), "rex asked to close once")
	require.Equal(t, []loggedLine{docketCloseLine("claude-1", "window:w1")}, e.newLines(lines), "one line")
}

func TestServer_a_look_while_the_owner_closes_the_tab_asks_rex_once(t *testing.T) {
	t.Parallel()
	e, _, _ := landedInTab(t)
	e.says("claude-1", e.onLandMessage(idle))
	e.standIn("hold-close", "")
	calls, lines := len(e.rexCalls()), len(e.lines())
	owners := e.inBackground(t.Context(), closeRequest(closeChange, "claude-1"))
	e.awaitCommand("window close")

	wait := e.pollInBackground(time.Minute)
	// Time for the look to reach the tab while rex runs.
	e.neverAskRexPast(calls+1, 500*time.Millisecond)
	e.removeStandIn("hold-close")
	got := e.received(owners)
	wait()

	e.requireJSON(`{}`, got, 200)
	require.Equal(t, [][]string{closeArgs("window:w1")}, e.rexCallsAfter(calls), "rex asked once")
	require.Equal(t, []loggedLine{closeLine(closeChange, "claude-1", "window:w1")}, e.newLines(lines), "one line")
}

// claude-1 is idle while the owner closes claude-2, and what happens to claude-1
// while its close waits for that turn still counts.
func TestServer_dockets_close_waiting_for_its_turn_is_not_made_when_it_no_longer_should_be(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		meanwhile func(e *rexEnv)
	}{
		{"it says it is busy", func(e *rexEnv) { e.says("claude-1", e.onLandMessage(busy)) }},
		{"the owner writes to it", func(e *rexEnv) { e.says("claude-1", prompting("idle", "now add a test too")) }},
		{"it asks", func(e *rexEnv) { e.asks("claude-1", "Which port?") }},
		{"it ends", func(e *rexEnv) { e.ends("claude-1") }},
		{"docket stops", func(e *rexEnv) { e.stopping() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := queuedEnv(t)
			e.says("claude-1", e.onLandMessage(idle))
			e.standIn("hold-close", "")
			calls := len(e.rexCalls())
			owners := e.inBackground(t.Context(), closeRequest("p1:3", "claude-2"))
			e.awaitCommand("window close")
			wait := e.pollInBackground(time.Minute)
			// Time for the look to reach the wait for its turn.
			e.neverAskRexPast(calls+1, 300*time.Millisecond)

			tt.meanwhile(e)
			e.removeStandIn("hold-close")
			e.endedWithin(owners, closeLimit)
			wait()

			require.Equal(t, [][]string{closeArgs("window:w2")}, e.rexCallsAfter(calls), "rex asked for the owner's close alone")
		})
	}
}

func TestServer_a_new_log_file_keeps_a_gone_session_whose_close_is_still_to_be_made(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// held runs before the land, and until after it.
		held, until func(e *rexEnv)
		// over lets docket close the tab.
		over func(e *rexEnv)
	}{
		{"it last said it is busy", func(*rexEnv) {},
			func(e *rexEnv) { e.says("claude-1", e.onLandMessage(busy)) },
			func(e *rexEnv) { e.says("claude-1", e.onLandMessage(idle)) }},
		{"it last said it is waiting", func(*rexEnv) {},
			func(e *rexEnv) { e.says("claude-1", e.onLandMessage(prompted)) },
			func(e *rexEnv) { e.says("claude-1", e.onLandMessage(idle)) }},
		{"it is idle and docket has not looked yet", func(*rexEnv) {},
			func(e *rexEnv) { e.says("claude-1", e.onLandMessage(idle)) },
			func(*rexEnv) {}},
		{"it holds an answer not picked up", func(e *rexEnv) {
			e.asks("claude-1", "Which port?")
			e.requireOK(e.answer("c1", "8080"))
			e.requireOK(e.send("claude-1"))
		},
			func(e *rexEnv) { e.says("claude-1", e.onLandMessage(idle)) },
			func(e *rexEnv) { e.claimsAndFinishes("claude-1") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, logDir := startLand(t, dailyRex(t.TempDir()))
			e.linked("claude-1")
			tt.held(e)
			e.landed("claude-1")
			e.writeHandOff(logDir, "claude-1", nothingFile)
			e.poll(0)
			tt.until(e)

			e.startNewFile()
			atStart := e.fileActions()
			e.restarted()
			tt.over(e)
			calls := len(e.rexCalls())
			e.clock.advance(pastStartGrace)
			e.docket.Poll(t.Context())

			require.Equal(t, []string{"log.opened"}, atStart, "expected claude-1 kept")
			require.Equal(t, ownClose("window:w1"), e.rexCallsAfter(calls), "rex asked to close the tab")
		})
	}
}

func TestServer_a_new_log_file_lets_a_gone_session_whose_tab_is_left_to_the_owner_leave(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		given func(e *rexEnv)
	}{
		{"it has said nothing of its state", func(*rexEnv) {}},
		{"it says it is idle and names no last message", func(e *rexEnv) { e.says("claude-1", idle) }},
		{"the owner wrote to it", func(e *rexEnv) { e.says("claude-1", prompting("idle", "now add a test too")) }},
		{"it asked since landing", func(e *rexEnv) {
			e.asks("claude-1", "Which port?")
			e.requireOK(e.withdraw("claude-1", `["c1"]`))
			e.says("claude-1", e.onLandMessage(idle))
		}},
		{"docket was turned off in it", func(e *rexEnv) {
			e.says("claude-1", e.onLandMessage(idle))
			e.turnsOff("claude-1")
		}},
		{"it has ended", func(e *rexEnv) {
			e.says("claude-1", e.onLandMessage(idle))
			e.ends("claude-1")
		}},
		{"docket failed to close it", func(e *rexEnv) {
			e.says("claude-1", e.onLandMessage(idle))
			e.standIn("fail-close", "no server running\n")
			e.poll(time.Minute)
		}},
		{"its tab is split", func(e *rexEnv) {
			e.says("claude-1", e.onLandMessage(idle))
			e.standIn("blocks.json", twoBlocks)
			e.poll(time.Minute)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e, _, _ := landedInTab(t, dailyRex(t.TempDir()))
			tt.given(e)

			e.startNewFile()

			require.Equal(t, []string{"log.opened", "session.left"}, e.fileActions(), "expected claude-1 to leave")
		})
	}
}

func TestServer_after_a_new_log_file_and_a_restart_a_tab_left_to_the_owner_is_still_left(t *testing.T) {
	t.Parallel()
	landing := func(logDir string) string { return prompting("idle", landMessage(logDir, "claude-1")) }
	tests := []struct {
		name  string
		given func(e *rexEnv, logDir, tabLabel string)
		// after is what the session says in the new file.
		after func(logDir string) string
	}{
		{"the owner wrote to it", func(e *rexEnv, _, _ string) {
			e.says("claude-1", prompting("busy", "now add a test too"))
		}, func(logDir string) string { return prompting("idle", askAgainMessage(logDir, "claude-1")) }},
		{"it asked since landing", func(e *rexEnv, _, _ string) {
			e.asks("claude-1", "Which port?")
			e.requireOK(e.withdraw("claude-1", `["c1"]`))
		}, landing},
		{"docket was turned off in it", func(e *rexEnv, _, _ string) {
			e.turnsOff("claude-1")
		}, landing},
		{"it picked up a message", func(e *rexEnv, _, _ string) {
			e.says("claude-1", e.onLandMessage(idle))
			e.messaged("claude-1", "/compact")
			e.claimsAndFinishes("claude-1")
		}, landing},
		{"it ended and has linked again", func(e *rexEnv, _, tabLabel string) {
			e.ends("claude-1")
			e.requireOK(e.reportIn("claude-1", tabLabel))
		}, landing},
		{"docket failed to close it", func(e *rexEnv, _, _ string) {
			e.says("claude-1", e.onLandMessage(idle))
			e.standIn("fail-close", "no server running\n")
			e.poll(time.Minute)
			e.removeStandIn("fail-close")
		}, landing},
		{"its tab was split and no longer is", func(e *rexEnv, _, _ string) {
			e.says("claude-1", e.onLandMessage(idle))
			e.standIn("blocks.json", twoBlocks)
			e.poll(time.Minute)
			e.removeStandIn("blocks.json")
		}, landing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sessions := t.TempDir()
			runningFile(t, sessions, "claude-1")
			e, logDir, tabLabel := landedInTab(t, dailyRex(sessions))
			tt.given(e, logDir, tabLabel)
			e.startNewFile()
			e.restarted()
			e.says("claude-1", tt.after(logDir))
			calls := len(e.rexCalls())

			e.clock.advance(pastStartGrace)
			e.docket.Poll(t.Context())

			require.Equal(t, [][]string{}, e.rexCallsAfter(calls), "rex not asked to close the tab")
		})
	}
}

// asFirstFormat rewrites every state file under the log's folder, the kept copies
// too, as the docket before it closed tabs wrote them: format 1, with nothing of
// whether the owner wrote or a close failed, and nothing of messages or of a
// removed session that left.
func (e *rexEnv) asFirstFormat() {
	e.t.Helper()
	paths := []string{}
	for _, pattern := range []string{"projection/*.json", "log.from-*/*.json"} {
		found, err := filepath.Glob(filepath.Join(filepath.Dir(e.path), pattern))
		require.NoError(e.t, err, "setup: list %s", pattern)
		require.NotEmpty(e.t, found, "setup: expected files at %s", pattern)
		paths = append(paths, found...)
	}
	added := regexp.MustCompile(`,"(CloseFailed|Written|Left)":(true|false)`)
	later := regexp.MustCompile(`,"(LeftRemoved|MessagesChanged)":\{[^}]*\}`)
	for _, path := range paths {
		text := added.ReplaceAllString(readText(e.t, path), "")
		text = later.ReplaceAllString(text, "")
		text = regexp.MustCompile(`^\{"format":\d+,`).ReplaceAllString(text, `{"format":1,`)
		e.writeInTemp(path, text)
	}
}

// The files of format 1 cannot say that the owner wrote, and the line that told
// it is behind what they cover.
func TestServer_an_upgrade_from_state_files_of_the_first_format_keeps_the_tab_the_owner_wrote_in(t *testing.T) {
	t.Parallel()
	sessions := t.TempDir()
	runningFile(t, sessions, "claude-1")
	e, logDir := startLand(t, dailyRex(sessions))
	e.linked("claude-1")
	e.startNewFile()
	e.landed("claude-1")
	e.writeHandOff(logDir, "claude-1", nothingFile)
	e.poll(0)
	e.says("claude-1", prompting("busy", "now add a test too"))
	e.says("claude-1", prompting("idle", askAgainMessage(logDir, "claude-1")))
	e.srv.Close()
	e.stop()
	e.asFirstFormat()
	e.serve()
	calls := len(e.rexCalls())

	e.clock.advance(pastStartGrace)
	e.docket.Poll(t.Context())
	polled := e.rexCallsAfter(calls)
	require.Equal(t, [][]string{}, polled, "rex not asked to close the tab after the upgrade")
	// The file in use began a day on, by the clock of the docket before.
	e.clock.advance(aDayOn)
	e.startNewFile()
	e.restarted()
	e.clock.advance(pastStartGrace)
	e.docket.Poll(t.Context())

	require.Equal(t, [][]string{}, e.rexCallsAfter(calls), "rex not asked to close the tab")
	require.Equal(t, []string{"claude-1"}, e.closables(), "still closable")
}
