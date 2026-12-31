// A new session taking over from one that landed, with a made-up opener and
// closer.

package landing_test

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
	"docket/internal/logline"
)

// handedOver has s1 land with "go on" to hand over, followed by the lines more.
func (m *madeUp) handedOver(more ...log.Line) {
	m.t.Helper()
	lines := append([]log.Line{requested(3, "s1"), typed(4, "s1"), complete(5, "s1", "go on")}, more...)
	for _, l := range lines {
		if err := m.state.Apply(l); err != nil {
			m.t.Errorf("expected line %d to apply: %v", l.Seq, err)
		}
	}
}

func TestSteps_Follow_logs_the_tab_open_under_the_tab_label_of_a_restart_docket_was_killed_in(t *testing.T) {
	m := newMadeUp(t)
	m.handedOver(opening(6, "s1", "dk-7"))
	m.tabs["dk-7"] = "window:w2"

	steps := m.steps()
	steps.Load = func(context.Context, string, string) (bool, error) {
		t.Error("expected no load for a tab rex has")
		return false, nil
	}

	err := steps.Follow(t.Context(), m.listed())

	require.NoError(t, err, "expected the restart of s1 to go on")
	require.Equal(t, []string{`looked for the tab "dk-7"`, "wrote session.started", "listed the blocks of window:w1",
		"asked to close window:w1", "wrote session.closed", "wrote session.replaced"},
		m.did, "expected the open tab to be logged and no second one asked for")
	require.JSONEq(t, `{"token":"dk-7","window":"window:w2","project":"shop","dir":"/work/shop","mode":"auto","prompt":"go on"}`,
		m.data[logline.ActionStarted], "expected the tab found under the tab label to be logged")
}

func TestSteps_Follow_a_restart_announced_before_a_docket_stop_waits_for_its_load_when_rex_has_no_tab(t *testing.T) {
	for _, tc := range []struct {
		name   string
		failed error
		then   []string
	}{
		{name: "and opens the tab once loaded", then: []string{`looked for the tab "dk-7"`, "wrote restart.opening", "asked to open dk-7",
			"wrote session.started", "listed the blocks of window:w1", "asked to close window:w1", "wrote session.closed", "wrote session.replaced"}},
		{name: "and fails when the load does", failed: errors.New("broken"), then: []string{`looked for the tab "dk-7"`, "wrote restart.failed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.handedOver(opening(6, "s1", "dk-7"))
			loaded := false
			steps := m.steps()
			steps.Load = func(context.Context, string, string) (bool, error) {
				if !loaded {
					return false, nil
				}
				return true, tc.failed
			}

			require.NoError(t, steps.Follow(t.Context(), m.listed()), "expected the restart of s1 to wait")
			waiting := m.did
			m.did = nil
			loaded = true
			err := steps.Follow(t.Context(), m.listed())

			require.NoError(t, err, "expected the restart of s1 to go on")
			require.Equal(t, []string{`looked for the tab "dk-7"`}, waiting, "expected no tab while it loads")
			require.Equal(t, tc.then, m.did, "expected what follows the load")
		})
	}
}

func TestSteps_Follow_calls_the_landing_off_for_a_card_posted_while_the_successor_opens(t *testing.T) {
	m := newMadeUp(t)
	m.handedOver()
	m.whileOpening = func() {
		m.happens("s1", logline.ActionPosted, jsontext.Value(asked(0, "s1", "a1").Data), "expected s1 to post a card")
	}

	err := m.steps().Follow(t.Context(), m.listed())

	require.NoError(t, err, "expected the landing of s1 to be called off")
	require.Equal(t, []string{`looked for the tab ""`, "wrote restart.opening", "asked to open dk-2", "wrote asks.posted",
		"wrote session.started", "wrote land.called-off", "released s1"},
		m.did, "expected the landing to be called off with the old tab left open")
}

func TestSteps_Follow_leaves_the_old_tab_of_a_session_that_picked_up_a_message_since_its_land(t *testing.T) {
	m := newMadeUp(t)
	m.handedOver()
	m.happens("s1", logline.ActionClaimed, logline.ClaimedOf("b1", logline.MessageKind), "expected s1 to pick up a message")
	m.did = nil

	err := m.steps().Follow(t.Context(), m.listed())

	require.NoError(t, err, "expected s1 to be replaced")
	require.Equal(t, []string{`looked for the tab ""`, "wrote restart.opening", "asked to open dk-2", "wrote session.started",
		"listed the blocks of window:w1", "wrote session.close-left", "wrote session.replaced"},
		m.did, "expected the old tab to be left, with no close asked of rex")
}
