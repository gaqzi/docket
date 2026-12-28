// The close docket makes on its own of a landed session's tab, with a made-up
// closer.

package landing_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
	"docket/internal/session/landing"
)

// landedIdle has s1 land with nothing to hand over and say it is idle, the land
// message the last typed into it, so that the close of its tab is due.
func (m *madeUp) landedIdle() {
	m.t.Helper()
	for _, l := range []log.Line{requested(3, "s1"), typed(4, "s1"), complete(5, "s1", "")} {
		if err := m.state.Apply(l); err != nil {
			m.t.Errorf("expected line %d to apply: %v", l.Seq, err)
		}
	}
	m.says(logline.StatusIdle)
	m.did = nil
}

// says has s1 say its status, the land message still the last typed into it.
func (m *madeUp) says(status string) {
	m.t.Helper()
	m.happens("s1", logline.ActionSessionState, logline.SessionStateLine{
		Status: status, LastPrompt: landing.LandMessage("/made-up/log", "s1"),
		Format: logline.FormatPrompt,
	}, "expected s1 to say its status")
}

func TestSteps_CloseLanded_leaves_a_split_tab_to_the_owner_and_says_so(t *testing.T) {
	m := newMadeUp(t)
	m.landedIdle()
	m.blocks = 2

	m.steps().CloseLanded(t.Context())

	require.Equal(t, []string{"listed the blocks of window:w1", "wrote session.close-left"}, m.did,
		"expected the tab to be left and said so, with no close asked of rex")
}

func TestSteps_CloseLanded_writes_down_a_close_that_fails_and_does_not_try_it_again(t *testing.T) {
	m := newMadeUp(t)
	m.landedIdle()
	m.closeErr = errors.New("no server running")
	steps := m.steps()

	steps.CloseLanded(t.Context())
	steps.CloseLanded(t.Context())

	require.Equal(t, []string{"listed the blocks of window:w1", "asked to close window:w1", "wrote session.close-failed"}, m.did,
		"expected rex to be asked once and the failure to be written")
	require.JSONEq(t, `{"error":"rex: no server running"}`, m.data[logline.ActionCloseFailed], "expected the line to say why")
	require.Equal(t, "cannot close the tab of session s1: rex: no server running\n", m.stderr.String(),
		"expected the failure to be said on stderr")
}

func TestSteps_CloseLanded_keeps_the_tab_of_a_session_that_goes_busy_while_the_blocks_are_listed(t *testing.T) {
	m := newMadeUp(t)
	m.landedIdle()
	m.whileListing = func() { m.says(logline.StatusBusy) }

	m.steps().CloseLanded(t.Context())

	require.Equal(t, []string{"listed the blocks of window:w1", "wrote session.state"}, m.did,
		"expected no close and no line of docket's")
}
