package board_test

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/board"
	"docket/internal/log"
)

// everyAction is a run that uses every action and leaves no card unsettled. s1
// and s2 are sessions docket did not start; s2's answer is not picked up. s3, s4,
// s5 and s9 run in tabs docket started, as s6 did until s7 replaced it. s8 is
// removed. s10 to s13 are sessions docket did not start: s10 is idle since the
// second of its states, docket was turned off in s11 while idle, s12 ended and
// is idle again, and s13 was removed and goes on saying it is idle. s14 has a
// name, and is idle with its message and its prompt in different rows; s2 has a
// name too.
func everyAction() []log.Line {
	return timed(numbered(
		line(0, "", log.ActionStarted, `{"closed":"log-2026-03-10.jsonl","seq":0,"apply":[],"repeats":[]}`),
		line(0, "docket", board.ActionKeys, `{"private":"abc"}`),
		line(0, "p1", board.ActionNotifyOn, `{"host":"docket","endpoint":"https://push.example/a","p256dh":"p","auth":"a"}`),
		line(0, "p1", board.ActionNotifyOff, `{"endpoint":"https://push.example/a"}`),
		line(0, "docket", board.ActionForgotten, `{"endpoint":"https://push.example/a"}`),

		asked(0, "s1", "c1", "c2"),
		answered(0, "c1", "8080"),
		later(0, "c2"),
		undone(0, "c2"),
		sent(0, "s1", "b1"),
		claimed(0, "s1", "b1"),
		withdrawn(0, "s1", `["c2"]`),
		said(0, "s1", `{"status":"busy","lastMessage":"Running"}`),
		said(0, "s1", `{"status":"waiting","waitingFor":"input needed","sameMessage":true}`),

		asked(0, "s2", "c3"),
		answered(0, "c3", "9090"),
		sent(0, "s2", "b2"),
		ended(0, "s2"),

		opened(0, "p1", "dk-3"),
		linked(0, "s3", "dk-3"),
		requested(0, "s3"),
		typed(0, "s3"),
		asked(0, "s3", "c4"),
		calledOff(0, "s3", "c4"),
		withdrawn(0, "s3", `["c4"]`),
		requested(0, "s3"),
		plain(0, "s3", board.ActionLandFailed),
		turnedOff(0, "s3"),
		said(0, "s3", `{"status":"waiting","waitingFor":"permission prompt","lastMessage":"May I?"}`),

		opened(0, "p1", "dk-4"),
		linked(0, "s4", "dk-4"),
		requested(0, "s4"),
		typed(0, "s4"),
		line(0, "s4", board.ActionHandOffPasted, `{"block":"block:b1"}`),
		plain(0, "s4", board.ActionHandOffAskedAgain),
		line(0, "s4", board.ActionHandOffAskFailed, `{"error":"no tab"}`),
		complete(0, "s4", ""),
		closedByPage(0, "s4"),
		ended(0, "s4"),
		linked(0, "s4", "dk-4"),

		opened(0, "p1", "dk-5"),
		linked(0, "s5", "dk-5"),
		requested(0, "s5"),
		typed(0, "s5"),
		complete(0, "s5", "go on"),
		opening(0, "s5", "dk-55"),
		line(0, "s5", board.ActionRestartFailed, `{"error":"no tab"}`),

		opened(0, "p1", "dk-6"),
		linked(0, "s6", "dk-6"),
		requested(0, "s6"),
		typed(0, "s6"),
		complete(0, "s6", "go on"),
		opening(0, "s6", "dk-7"),
		opened(0, "s6", "dk-7"),
		closedByDocket(0, "s6"),
		replacedBy(0, "s6", "dk-7"),
		ended(0, "s6"),
		linked(0, "s7", "dk-7"),

		asked(0, "s8", "c5"),
		removed(0, "s8"),

		opened(0, "p1", "dk-9"),
		linked(0, "s9", "dk-9"),
		requested(0, "s9"),
		typed(0, "s9"),

		said(0, "s10", `{"status":"busy","lastMessage":"Running","project":"/work/shop"}`),
		said(0, "s10", `{"status":"idle","sameMessage":true,"project":"/work/shop"}`),
		said(0, "s10", `{"status":"idle","lastMessage":"Done","project":"/work/shop"}`),
		said(0, "s10", `{"status":"idle","lastMessage":"Done again","project":"/work/shop"}`),

		said(0, "s11", `{"status":"idle","project":"/work/shop"}`),
		turnedOff(0, "s11"),

		asked(0, "s12", "c6"),
		withdrawn(0, "s12", `["c6"]`),
		ended(0, "s12"),
		said(0, "s12", `{"status":"idle","project":"/work/shop"}`),

		said(0, "s13", `{"status":"idle","project":"/work/shop"}`),
		removed(0, "s13"),
		said(0, "s13", `{"status":"idle","project":"/work/shop"}`),

		said(0, "s14", `{"status":"busy","lastMessage":"Done","lastPrompt":"Make it red","format":"prompt","project":"/work/shop"}`),
		said(0, "s14", `{"status":"idle","sameMessage":true,"lastPrompt":"Make it blue","format":"prompt","project":"/work/shop"}`),
		called(0, "s14", "Fix colours"),
		called(0, "s2", "Fix fonts"),

		reportFiled(0, "r1"),
		reportFiled(0, "r2"),
		status(0, "dk-1", "working"),
		line(0, "p1", board.ActionFileOpened, `{"path":"/work/shop/a.go"}`),
		prioritized(0),
	)...)
}

// kept is what a restart on a new file is to show as one on the whole file does.
type kept struct {
	next                []string
	batches             map[string]board.Batch
	report              string
	sessions            map[string]held
	pages               map[string]held
	landings            []board.Landing
	off, stopped, ended map[string]bool
}

func keptOf(s *board.State) kept {
	report, _ := s.Report("r2")
	k := kept{
		next:     append(s.NextCardIDs(1), s.NextBatchID(), s.NextReportID()),
		batches:  map[string]board.Batch{},
		report:   string(report),
		sessions: heldOf(s, []string{"s2", "s3", "s4", "s5", "s7", "s9"}),
		pages:    pageOf(s, []string{"s10", "s11", "s12", "s13", "s14"}),
		landings: s.Landings(),
		off:      map[string]bool{},
		stopped:  map[string]bool{},
		ended:    map[string]bool{},
	}
	k.sessions["s1"] = stateOnly(s, "s1")
	for _, id := range []string{"s1", "s2", "s3"} {
		k.batches[id], _ = s.NextBatch(id)
	}
	for _, id := range []string{"s3", "s4", "s5", "s7", "s9"} {
		k.off[id] = s.OffSinceLand(id)
		k.stopped[id] = s.LandStoppedSince(id, 0)
		k.ended[id] = s.EndedSince(id, 0)
	}
	return k
}

// stateOnly is what is kept of a session docket did not start that no row puts
// on the board.
func stateOnly(s *board.State, id string) held {
	h := held{name: s.Name(id)}
	h.state, h.hasState = s.SessionState(id)
	return h
}

// actionsOf is each action of the lines, once.
func actionsOf(lines []log.Line) []string {
	used := map[string]bool{}
	for _, l := range lines {
		used[l.Action] = true
	}
	return slices.Collect(maps.Keys(used))
}

func TestNextFile_after_every_action_the_named_rows_show_all_that_is_still_in_use(t *testing.T) {
	t.Parallel()
	lines := everyAction()
	o := outside{runs: []string{"s1", "s3", "s4", "s5", "s7", "s10", "s11", "s12", "s13", "s14"}, reviewed: []string{"r1"}, shown: [][2]string{{"/work/shop", "dk-1"}}}

	got, whole, replayed := nextFile(t, board.Closing{Name: closingName, Lines: lines}, o)
	data, err := json.Marshal(got)
	require.NoError(t, err, "expected the first line's data to encode")
	require.NoError(t, replayed.Apply(line(got.Seq+1, "", log.ActionStarted, string(data))), "expected the first line to apply after the named rows")

	require.ElementsMatch(t, slices.Collect(maps.Values(loggedActions(t))), actionsOf(lines), "expected the run to use every action")
	require.Equal(t, keptOf(whole), keptOf(replayed), "expected the named rows to show what the whole file does")
}
