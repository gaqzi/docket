// Asking a landing's tab again for its missing hand-off, with a made-up typist
// and log.

package landing_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/logline"
)

func TestSteps_Follow_presses_Enter_alone_later_for_a_paste_held_back(t *testing.T) {
	m := newMadeUp(t)
	l := m.landTyped()
	m.afterPaste = func() {
		m.happens("s1", logline.ActionSessionState, logline.SessionState{Status: logline.StatusWaiting},
			"expected s1 to say that it waits")
	}

	held := m.steps().Follow(t.Context(), l)
	stillWaiting := m.steps().Follow(t.Context(), m.listed())
	m.happens("s1", logline.ActionSessionState, logline.SessionState{Status: logline.StatusIdle},
		"expected s1 to say that it is idle")
	later := m.steps().Follow(t.Context(), m.listed())

	require.NoError(t, held, "expected the paste to be held back")
	require.NoError(t, stillWaiting, "expected nothing to be done while s1 waits")
	require.NoError(t, later, "expected s1 to be asked for its hand-off")
	require.Equal(t, []string{
		"pasted into block:b1", "wrote session.state", "wrote handoff.pasted",
		"wrote session.state", "pressed Enter in block:b1", "wrote handoff.asked-again",
	}, m.did, "expected the paste to be written once and then Enter alone")
	require.JSONEq(t, `{"block":"block:b1"}`, m.data[logline.ActionHandOffPasted], "expected the line to name the block")
}

func TestSteps_Follow_presses_Enter_alone_for_a_paste_held_back_before_docket_was_started_again(t *testing.T) {
	// The Memory of a new madeUp is as fresh as that of a docket just started.
	m := newMadeUp(t)
	m.landTyped()
	require.NoError(t, m.state.Apply(line(5, "s1", logline.ActionHandOffPasted, `{"block":"block:b1"}`)),
		"expected the held paste to be in the log")

	err := m.steps().Follow(t.Context(), m.listed())

	require.NoError(t, err, "expected s1 to be asked for its hand-off")
	require.Equal(t, []string{"pressed Enter in block:b1", "wrote handoff.asked-again"}, m.did, "expected Enter alone")
}

func TestSteps_Follow_asks_for_no_hand_off_in_the_first_10_seconds_of_docket(t *testing.T) {
	cases := []struct {
		name       string
		sinceStart time.Duration
		want       []string
	}{
		{"just before 10 seconds", 10*time.Second - time.Nanosecond, nil},
		{"at 10 seconds", 10 * time.Second,
			[]string{"pasted into block:b1", "pressed Enter in block:b1", "wrote handoff.asked-again"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := newMadeUp(t)
			l := m.landTyped()
			steps := m.steps()
			steps.SinceStart = func() time.Duration { return c.sinceStart }

			err := steps.Follow(t.Context(), l)

			require.NoError(t, err, "expected the landing of s1 to be followed")
			require.Equal(t, c.want, m.did, "expected what is typed and written")
		})
	}
}

func TestSteps_Follow_leaves_Enter_unpressed_for_a_landing_that_was_called_off_and_begun_again(t *testing.T) {
	m := newMadeUp(t)
	l := m.landTyped()
	m.afterPaste = func() {
		m.handsIn()
		m.apply(requested(0, "s1"), typed(0, "s1"))
	}

	err := m.steps().Follow(t.Context(), l)

	require.NoError(t, err, "expected the first landing to be left alone")
	require.Equal(t, []string{"pasted into block:b1", "wrote land.called-off", "released s1"}, m.did, "expected no Enter and nothing written of the request")
}
