// The wait for a landing's hand-off, with a made-up hand-off file and log.

package landing_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/logline"
	"docket/internal/session/landing"
)

func TestSteps_Follow_calls_the_landing_off_for_a_card_posted_since_the_land(t *testing.T) {
	m := newMadeUp(t)
	l := m.landTyped()
	require.NoError(t, m.state.Apply(asked(5, "s1", "c1")), "expected s1 to post c1")

	err := m.steps().Follow(t.Context(), l)

	require.NoError(t, err, "expected the landing of s1 to be followed")
	require.Equal(t, []string{"wrote land.called-off", "released s1"}, m.did, "expected the landing to be called off and no more")
	require.JSONEq(t, `{"card":"c1"}`, m.data[logline.ActionLandCalledOff], "expected the line to name the card")
}

func TestSteps_Follow_fails_the_restart_of_a_hand_off_that_is_too_large(t *testing.T) {
	m := newMadeUp(t)
	l := m.landTyped()
	steps := m.steps()
	steps.ReadHandOff = func(string) (string, error) { return "", landing.ErrTooLarge }

	err := steps.Follow(t.Context(), l)

	require.NoError(t, err, "expected the landing of s1 to be followed")
	require.Equal(t, []string{"wrote restart.failed"}, m.did, "expected the failure to be written and no restart")
	require.JSONEq(t, `{"error":"the hand-off is larger than 1 MiB"}`, m.data[logline.ActionRestartFailed],
		"expected the line to say why")
}

func TestSteps_LookForLastHandOff_records_a_complete_hand_off_before_the_end_of_the_session(t *testing.T) {
	m := newMadeUp(t)
	m.landTyped()
	steps := m.steps()
	steps.ReadHandOff = func(string) (string, error) { return "go on\nEND OF HANDOVER\n", nil }
	steps.Look = func(func(landing.Held) error) error {
		t.Error("expected the last look to take no look of its own")
		return nil
	}

	err := steps.LookForLastHandOff(m.held(), "s1")
	m.happens("s1", logline.ActionEnded, struct{}{}, "expected s1 to end")

	require.NoError(t, err, "expected the last look at s1")
	require.Equal(t, []string{"wrote handoff.complete", "wrote session.ended"}, m.did,
		"expected the hand-off to be written before the end")
	require.JSONEq(t, `{"handoff":"go on"}`, m.data[logline.ActionHandOffComplete], "expected the line to hold the hand-off")
}
