// The order of a land's steps, with a made-up typist, hand-off file and log.

package landing_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logjson"
	"docket/internal/logline"
	"docket/internal/session"
	"docket/internal/session/landing"
)

// madeUp is Rex and docket's log around the Steps, for the session s1 of a tab
// docket opened. It is the typist, the closer and the opener.
type madeUp struct {
	t     *testing.T
	state *state
	// did is each line written, each thing typed and each other thing a step has
	// done, in order.
	did []string
	// data is that of the last line written of each kind.
	data map[string]string
	// whileLooking runs while the block is looked for, and afterPaste between
	// the paste and Enter.
	whileLooking, afterPaste func()
	// writeErr fails each line that is to be written.
	writeErr error
	// memory is that of every steps of this madeUp, until docket is started again.
	memory *landing.Memory
	// stopping is why docket begins no step any more, nil while it runs.
	stopping error
	// blocks is how many blocks the tab holds, and whileListing runs while they
	// are listed.
	blocks       int
	whileListing func()
	// closeErr fails each close of a window.
	// While a window is closed whileClosing runs.
	closeErr     error
	whileClosing func()
	// tabs is the window of each tab Rex has under a tab label, and whileOpening
	// runs while it opens one.
	tabs         map[string]string
	whileOpening func()
	// stderr takes what the steps say on stderr.
	stderr strings.Builder
}

func newMadeUp(t *testing.T) *madeUp {
	t.Helper()
	s := newStateWaiting(func(string) string { return "" }, func(string) bool { return false })
	m := &madeUp{t: t, state: s, data: map[string]string{}, memory: &landing.Memory{}, whileLooking: func() {}, afterPaste: func() {},
		blocks: 1, whileListing: func() {}, whileClosing: func() {}, tabs: map[string]string{}, whileOpening: func() {}}
	for _, l := range numbered(opened(0, "p1", "dk-1"), linked(0, "s1", "dk-1")) {
		require.NoError(t, s.Apply(l), "expected line %d to apply", l.Seq)
	}
	return m
}

func (m *madeUp) steps() landing.Steps {
	return landing.Steps{
		Typist:  m,
		Closer:  m,
		CloseMu: &sync.Mutex{},
		Stderr:  &m.stderr,
		RexText: func(err error) string { return "rex: " + err.Error() },
		Look: func(f func(landing.Held) error) error {
			return f(m.held())
		},
		LogDir:        "/made-up/log",
		RefuseStep:    func() error { return m.stopping },
		RemoveHandOff: func(string) error { return nil },
		ReadHandOff:   func(string) (string, error) { return "", nil },
		StartMu:       &sync.Mutex{},
		FindTab:       m.findTab,
		OpenTab:       m.openTab,
		Load:          func(context.Context, string, string) (bool, error) { return true, nil },
		Forget:        func(string) {},
		MarkOpening:   func(string) func() { return func() {} },
		NewTabLabel:   func() string { return "dk-2" },
		Ending:        func(string) string { return "" },
		Now:           func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) },
		SinceStart:    func() time.Duration { return time.Minute },
		Memory:        m.memory,
		Limited: func(ctx context.Context, _ string) (context.Context, context.CancelFunc) {
			return ctx, func() {}
		},
	}
}

// held is what a look at the made-up docket holds.
func (m *madeUp) held() landing.Held {
	return landing.Held{Landings: m.state.Landings, Sessions: m.state.sessions, Record: m.record, RecordBegun: m.write,
		Release: func(id string) { m.did = append(m.did, "released "+id) }}
}

// landTyped has s1 ask to land and docket type it, before what a test does, and
// returns that landing.
func (m *madeUp) landTyped() landing.InProgress {
	m.t.Helper()
	for _, l := range []log.Line{requested(3, "s1"), typed(4, "s1")} {
		if err := m.state.Apply(l); err != nil {
			m.t.Errorf("expected line %d to apply: %v", l.Seq, err)
		}
	}
	return m.listed()
}

// listed is the landing of s1 as a poll now lists it.
func (m *madeUp) listed() landing.InProgress {
	m.t.Helper()
	open := m.state.Open()
	if !assert.Len(m.t, open, 1, "expected s1 to be landing") {
		return landing.InProgress{}
	}
	return open[0]
}

// record writes a line unless docket is stopping.
func (m *madeUp) record(id, kind string, data any) error {
	if m.stopping != nil {
		return m.stopping
	}
	return m.write(id, kind, data)
}

// write applies the line to the state, as the next one of the log.
func (m *madeUp) write(id, kind string, data any) error {
	m.t.Helper()
	if m.writeErr != nil {
		return m.writeErr
	}
	encoded, err := json.Marshal(data, logjson.Writing)
	assert.NoError(m.t, err, "expected the data of %s to encode", kind)
	assert.NoError(m.t, m.state.Apply(line(m.state.set.Seq()+1, id, kind, string(encoded))), "expected %s to apply", kind)
	m.did = append(m.did, "wrote "+kind)
	m.data[kind] = string(encoded)
	return nil
}

// happens writes a line while a step runs, of what happens in a session then.
func (m *madeUp) happens(id, kind string, data any, expected string) {
	m.t.Helper()
	assert.NoError(m.t, m.write(id, kind, data), expected)
}

func (m *madeUp) FocusedBlock(context.Context, string) (string, error) {
	m.whileLooking()
	return "block:b1", nil
}

func (m *madeUp) PressEnter(_ context.Context, block string) error {
	m.did = append(m.did, "pressed Enter in "+block)
	return nil
}

// TypeUnlessHeld asks mayType before the paste and again before Enter, as
// rex.Program does.
func (m *madeUp) TypeUnlessHeld(_ context.Context, block, _ string, mayType func() error) (bool, error) {
	if err := mayType(); err != nil {
		return false, err
	}
	m.did = append(m.did, "pasted into "+block)
	m.afterPaste()
	if err := mayType(); err != nil {
		return true, err
	}
	m.did = append(m.did, "pressed Enter in "+block)
	return true, nil
}

func (m *madeUp) BlockCount(_ context.Context, window string) (int, error) {
	m.did = append(m.did, "listed the blocks of "+window)
	m.whileListing()
	return m.blocks, nil
}

func (m *madeUp) CloseTab(_ context.Context, window string) error {
	m.did = append(m.did, "asked to close "+window)
	m.whileClosing()
	return m.closeErr
}

func (m *madeUp) findTab(_ context.Context, tabLabel string) (string, error) {
	m.did = append(m.did, fmt.Sprintf("looked for the tab %q", tabLabel))
	return m.tabs[tabLabel], nil
}

func (m *madeUp) openTab(_ context.Context, start logline.Started, _ string) (logline.Started, error) {
	m.did = append(m.did, "asked to open "+start.TabLabel)
	m.whileOpening()
	start.Tab = "window:w2"
	return start, nil
}

func TestSteps_Land_writes_the_request_before_anything_is_pasted(t *testing.T) {
	m := newMadeUp(t)

	_, err := m.steps().Land(t.Context(), "s1", "window:w1", 2)

	require.NoError(t, err, "expected the land of s1 to be typed")
	require.Equal(t, []string{"wrote land.requested", "pasted into block:b1", "pressed Enter in block:b1", "wrote land.typed"},
		m.did, "expected the request to be written before the paste")
}

func TestSteps_Land_types_nothing_when_the_request_cannot_be_written(t *testing.T) {
	m := newMadeUp(t)
	m.writeErr = errors.New("disk full")

	_, err := m.steps().Land(t.Context(), "s1", "window:w1", 2)

	require.ErrorIs(t, err, m.writeErr, "expected the land of s1 to fail as its request did")
	require.Empty(t, m.did, "expected nothing to be typed or written")
}

func TestSteps_Land_leaves_Enter_unpressed_for_a_session_that_waits_after_the_paste(t *testing.T) {
	m := newMadeUp(t)
	m.afterPaste = func() {
		m.happens("s1", logline.ActionSessionState, logline.SessionState{Status: logline.StatusWaiting},
			"expected s1 to say that it waits")
	}

	_, err := m.steps().Land(t.Context(), "s1", "window:w1", 2)

	require.ErrorIs(t, err, session.ErrWaiting, "expected the land of s1 to be held back")
	require.Equal(t, []string{"wrote land.requested", "pasted into block:b1", "wrote session.state", "wrote land.failed"},
		m.did, "expected no Enter and the failure to be written")
}

func TestSteps_Land_leaves_Enter_unpressed_for_a_session_with_docket_turned_off_after_the_paste(t *testing.T) {
	m := newMadeUp(t)
	m.afterPaste = func() {
		m.happens("s1", logline.ActionDocketOff, struct{}{}, "expected docket to be turned off in s1")
	}

	_, err := m.steps().Land(t.Context(), "s1", "window:w1", 2)

	require.ErrorIs(t, err, session.ErrWaiting, "expected the land of s1 to be held back")
	require.Equal(t, []string{"wrote land.requested", "pasted into block:b1", "wrote session.docket-off", "wrote land.failed"},
		m.did, "expected no Enter and the failure to be written")
}

func TestSteps_Land_types_nothing_for_a_session_removed_while_the_block_is_looked_for(t *testing.T) {
	m := newMadeUp(t)
	m.whileLooking = func() {
		m.happens("s1", logline.ActionRemoved, logline.Removed{Session: "s1"}, "expected s1 to be removed")
	}

	_, err := m.steps().Land(t.Context(), "s1", "window:w1", 2)

	require.ErrorContains(t, err, "Docket could not type into this session's tab.", "expected the land of s1 to be refused")
	require.Equal(t, []string{"wrote session.removed"}, m.did, "expected nothing to be typed or written of the land")
}

func TestSteps_Land_writes_the_line_of_a_typed_land_though_docket_stops(t *testing.T) {
	m := newMadeUp(t)
	m.afterPaste = func() { m.stopping = errors.New("docket is stopping") }

	_, err := m.steps().Land(t.Context(), "s1", "window:w1", 2)

	require.NoError(t, err, "expected the land of s1 to be typed and logged")
	require.Equal(t, []string{"wrote land.requested", "pasted into block:b1", "pressed Enter in block:b1", "wrote land.typed"},
		m.did, "expected the typed line to be written while docket stops")
}

// apply applies the lines as the next ones of the log, writing nothing down.
func (m *madeUp) apply(lines ...log.Line) {
	m.t.Helper()
	for _, l := range lines {
		l.Seq = m.state.set.Seq() + 1
		assert.NoError(m.t, m.state.Apply(l), "expected %s to apply", l.Action)
	}
}

// handsIn has s1 hand in fonts while a step runs, as the server takes it.
func (m *madeUp) handsIn() {
	m.t.Helper()
	m.apply(handingIn(0, "s1", "fonts"))
	assert.NoError(m.t, m.steps().HandedIn(m.held(), "s1"), "expected the hand-in of s1 to be taken")
}
