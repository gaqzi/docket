// What a round does with a nudge that is held back, cannot be written down or
// is refused, with a made-up typist and log.

package scheduler_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"docket/internal/backlog/scheduler"
	"docket/internal/log"
	"docket/internal/log/projection"
	"docket/internal/logjson"
	"docket/internal/logline"
)

// errStopping is what a made-up docket says once it is stopping.
var errStopping = errors.New("docket is stopping")

// madeUp is Rex and docket around a Round, for the run of dk-2, which sits idle
// from minute 2 in the tab dk-30 with the session s1. It is the typist.
type madeUp struct {
	t    *testing.T
	runs *scheduler.Runs
	set  *projection.Set
	// endings is the data of each scheduler.ended line written, in order.
	endings []string
	// did is each line written, thing typed, look, read of the beads and tab
	// opened, in order.
	did []string
	// afterPaste runs between the paste and Enter.
	afterPaste func()
	// held is whether something holds back a nudge.
	held bool
	// taken are the beads with a unit that has not landed.
	taken []string
	// refusal is Rex's error for a look for the focused block.
	refusal error
	// writeErr fails each line that is to be written.
	writeErr error
	stderr   bytes.Buffer
}

func newMadeUp(t *testing.T) *madeUp {
	t.Helper()
	linkedFrom := func(string) string { return "s1" }
	idleSince := func(string) time.Time { return minute(2) }
	rs := scheduler.New(linkedFrom, idleSince)
	asLogged := func(l log.Line) (log.Line, error) { return l, nil }
	set := projection.New(asLogged, rs.Marks(), rs.Projection())
	require.NoError(t, set.Apply(runStarted(1, "dk-2", "dk-30", "s1")), "expected the run of dk-2 to start")
	return &madeUp{t: t, runs: rs, set: set, afterPaste: func() {}}
}

func (m *madeUp) round() *scheduler.Round {
	return &scheduler.Round{
		Typist: m,
		Look: func(f func(scheduler.Held)) {
			f(scheduler.Held{
				Runs:        m.runs,
				Unit:        func(string, string) scheduler.LiveUnit { return scheduler.LiveUnit{} },
				RecordBegun: m.write,
			})
		},
		Limited:    func(ctx context.Context, _ string) (context.Context, context.CancelFunc) { return ctx, func() {} },
		RefuseStep: func() error { return nil },
		Hold:       m.hold,
		RexText:    func(err error) string { return err.Error() },
		RexReason:  func(err error) string { return "rex wrote " + err.Error() },
		Stderr:     &m.stderr,
		Observe:    func(context.Context) {},
		Tabs:       func(context.Context) ([]string, error) { return []string{"window:w1"}, nil },
		StartLock:  &sync.Mutex{},
		Stopping:   errStopping,
	}
}

func (m *madeUp) hold(session, tabLabel string) error {
	m.t.Helper()
	assert.Equal(m.t, []string{"s1", "dk-30"}, []string{session, tabLabel}, "expected Hold to be asked of the run's tab")
	if m.held {
		return scheduler.ErrHeld
	}
	return nil
}

// write applies the line to the runs, as the next one of the log, at the minute
// of its seq.
func (m *madeUp) write(session, kind string, data any) error {
	m.t.Helper()
	if m.writeErr != nil {
		return m.writeErr
	}
	encoded, err := json.Marshal(data, logjson.Writing)
	if err != nil {
		m.t.Errorf("expected the data of %s to encode: %v", kind, err)
	}
	l := line(m.set.Seq()+1, session, kind, string(encoded))
	l.At = minute(l.Seq)
	if err := m.set.Apply(l); err != nil {
		m.t.Errorf("expected %s to apply: %v", kind, err)
	}
	if kind == logline.ActionSchedulerEnded {
		m.endings = append(m.endings, string(encoded))
	}
	m.did = append(m.did, "wrote "+kind)
	return nil
}

func (m *madeUp) FocusedBlock(_ context.Context, window string) (string, error) {
	m.t.Helper()
	assert.Equal(m.t, "window:w1", window, "expected the block of the run's window to be looked for")
	return "block:b1", m.refusal
}

// TypeUnlessHeld asks mayType before the paste and again before Enter, as
// rex.Program does.
func (m *madeUp) TypeUnlessHeld(_ context.Context, block, text string, mayType func() error) (bool, error) {
	if err := mayType(); err != nil {
		return false, err
	}
	m.did = append(m.did, "pasted "+text+" into "+block)
	m.afterPaste()
	if err := mayType(); err != nil {
		return true, err
	}
	m.did = append(m.did, "pressed Enter in "+block)
	return true, nil
}

func (m *madeUp) PressEnter(_ context.Context, block string) error {
	m.did = append(m.did, "pressed Enter in "+block)
	return nil
}

func TestRound_NudgeStalledRuns_presses_Enter_alone_later_for_a_nudge_held_back_after_the_paste(t *testing.T) {
	m := newMadeUp(t)
	m.afterPaste = func() { m.held = true }
	round := m.round()
	round.Run(t.Context(), minute(30))
	m.held = false

	round.Run(t.Context(), minute(31))

	require.Equal(t, []string{"pasted continue into block:b1", "wrote scheduler.pasted", "pressed Enter in block:b1", "wrote scheduler.nudged"},
		m.did, "expected the paste to be written down and Enter alone to follow")
}

func TestRound_NudgeStalledRuns_does_not_type_again_a_nudge_whose_line_could_not_be_written(t *testing.T) {
	m := newMadeUp(t)
	m.writeErr = errors.New("disk full")
	round := m.round()
	round.Run(t.Context(), minute(30))

	round.Run(t.Context(), minute(31))

	require.Equal(t, []string{"pasted continue into block:b1", "pressed Enter in block:b1"},
		m.did, "expected the nudge to be typed once")
}

func TestRound_NudgeStalledRuns_writes_nothing_for_a_nudge_held_back_before_the_paste(t *testing.T) {
	m := newMadeUp(t)
	m.held = true

	m.round().Run(t.Context(), minute(30))

	require.Empty(t, m.did, "expected nothing to be typed or written")
	require.Empty(t, m.stderr.String(), "expected nothing on stderr")
}

func TestRound_NudgeStalledRuns_tries_a_nudge_Rex_refuses_at_the_next_round(t *testing.T) {
	m := newMadeUp(t)
	m.refusal = errors.New("no such window")
	round := m.round()
	round.Run(t.Context(), minute(30))
	m.refusal = nil

	round.Run(t.Context(), minute(31))

	require.Equal(t, []string{"pasted continue into block:b1", "pressed Enter in block:b1", "wrote scheduler.nudged"},
		m.did, "expected the second round to type the nudge")
	require.Equal(t, "scheduler cannot type into dk-30: no such window\n", m.stderr.String(), "expected the refusal on stderr")
}
