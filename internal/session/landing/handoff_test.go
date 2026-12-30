// The wait for a landing's hand-off, with a made-up hand-off file and log.

package landing_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/log"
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

func TestSteps_Follow_calls_the_landing_off_for_a_branch_handed_in_since_the_land_was_asked_for(t *testing.T) {
	m := newMadeUp(t)
	// Handed in while the land was being typed.
	m.apply(requested(0, "s1"), handingIn(0, "s1", "fonts"), handingIn(0, "s1", "cart"), typed(0, "s1"))

	err := m.steps().Follow(t.Context(), m.listed())

	require.NoError(t, err, "expected the landing of s1 to be followed")
	require.Equal(t, []string{"wrote land.called-off", "released s1"}, m.did, "expected the landing to be called off and no more")
	require.JSONEq(t, `{"format":"branch","branch":"fonts"}`, m.data[logline.ActionLandCalledOff], "expected the line to name the first branch")
}

func TestSteps_Follow_leaves_a_land_asked_for_after_the_branch_was_handed_in(t *testing.T) {
	m := newMadeUp(t)
	m.landTyped()
	m.happens("s1", logline.ActionMergeRequested, logline.MergeRequested{Project: "/work/shop", Branch: "fonts"}, "expected s1 to hand in fonts")
	m.happens("s1", logline.ActionLandCalledOff, logline.CalledOff{Format: logline.FormatCalledOffBranch, Branch: "fonts"}, "expected the call-off")
	m.happens("s1", logline.ActionLandRequested, struct{}{}, "expected s1 to ask again")
	m.happens("s1", logline.ActionLandTyped, struct{}{}, "expected it typed")
	m.did = nil

	err := m.steps().Follow(t.Context(), m.listed())

	require.NoError(t, err, "expected the landing of s1 to be followed")
	require.NotContains(t, m.did, "wrote land.called-off", "expected the new landing to go on")
}

func TestSteps_HandedIn_calls_off_a_landing_that_waits_for_its_hand_off(t *testing.T) {
	handIn := handingIn(0, "s1", "fonts")
	landingUp := []log.Line{requested(0, "s1"), typed(0, "s1")}
	for _, tc := range []struct {
		name  string
		lines []log.Line
		want  []string
	}{
		{name: "waiting for its hand-off", lines: landingUp, want: []string{"wrote land.called-off", "released s1"}},
		{name: "not landing", lines: nil, want: nil},
		{name: "its tab closed", lines: append(slices.Clone(landingUp), line(0, "s1", logline.ActionClosed, `{"window":"window:w1"}`)), want: nil},
		{name: "being restarted", lines: append(slices.Clone(landingUp), complete(0, "s1", "go on")), want: []string{"wrote land.called-off", "released s1"}},
		{name: "its successor's tab asked for and not logged", lines: append(slices.Clone(landingUp), complete(0, "s1", "go on"), opening(0, "s1", "dk-2")), want: nil},
		{name: "over", lines: append(slices.Clone(landingUp), complete(0, "s1", "")), want: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.apply(append(slices.Clone(tc.lines), handIn)...)

			err := m.steps().HandedIn(m.held(), "s1")

			require.NoError(t, err, "expected the hand-in of s1 to be taken")
			require.Equal(t, tc.want, m.did, "expected what the hand-in did to the landing")
		})
	}
}

// A hand-in comes while a step with rex is under way, which then goes no
// further and writes nothing of the landing.
func TestSteps_Follow_goes_no_further_with_a_landing_a_hand_in_called_off_meanwhile(t *testing.T) {
	calledOff := []string{"wrote land.called-off", "released s1"}
	for _, tc := range []struct {
		name string
		// then follows the typed land. during is where the hand-in comes.
		then   []log.Line
		during func(m *madeUp, handIn func())
		want   []string
	}{
		{name: "while the request for the hand-off is pasted",
			during: func(m *madeUp, handIn func()) { m.afterPaste = handIn },
			want:   append([]string{"pasted into block:b1"}, calledOff...)},
		{name: "while the old tab's blocks are listed",
			then:   []log.Line{complete(0, "s1", "go on"), opening(0, "s1", "dk-2"), opened(0, "s1", "dk-2")},
			during: func(m *madeUp, handIn func()) { m.whileListing = handIn },
			want:   append([]string{"listed the blocks of window:w1"}, calledOff...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.landTyped()
			m.apply(tc.then...)
			tc.during(m, m.handsIn)

			err := m.steps().Follow(t.Context(), m.listed())

			require.NoError(t, err, "expected the landing of s1 to be followed")
			require.Equal(t, tc.want, m.did, "expected the step to end at the call-off")
			require.Empty(t, m.stderr.String(), "expected nothing on stderr")
		})
	}
}

// An ask calls no landing off while docket closes the old tab, so a hand-in
// does not either.
func TestSteps_Follow_replaces_a_session_that_hands_in_a_branch_while_its_tab_is_closed(t *testing.T) {
	for _, tc := range []struct {
		name     string
		closeErr error
		want     []string
	}{
		{name: "the tab closes", closeErr: nil,
			want: []string{"listed the blocks of window:w1", "asked to close window:w1", "wrote session.closed", "wrote session.replaced"}},
		{name: "the tab does not close", closeErr: errors.New("rex is gone"),
			want: []string{"listed the blocks of window:w1", "asked to close window:w1", "wrote session.replaced"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMadeUp(t)
			m.landTyped()
			m.apply(complete(0, "s1", "go on"), opening(0, "s1", "dk-2"), opened(0, "s1", "dk-2"))
			m.closeErr, m.whileClosing = tc.closeErr, m.handsIn

			err := m.steps().Follow(t.Context(), m.listed())

			require.NoError(t, err, "expected the landing of s1 to be followed")
			require.Equal(t, tc.want, m.did, "expected the restart to go on past the hand-in")
		})
	}
}

func TestSteps_HandedIn_calls_a_landing_off_again_once_the_close_of_its_tab_is_given_up(t *testing.T) {
	m := newMadeUp(t)
	m.landTyped()
	m.apply(complete(0, "s1", "go on"), opening(0, "s1", "dk-2"), opened(0, "s1", "dk-2"))
	// The tab does not close, and that the successor replaced it cannot be logged.
	full := errors.New("disk full")
	m.closeErr = errors.New("rex is gone")
	m.whileClosing = func() { m.writeErr = full }
	require.ErrorIs(t, m.steps().Follow(t.Context(), m.listed()), full, "setup: expected the replacement not to be logged")
	m.writeErr, m.did = nil, nil

	m.handsIn()

	require.Equal(t, []string{"wrote land.called-off", "released s1"}, m.did, "expected the hand-in to call the landing off")
}

func TestSteps_HandedIn_names_the_card_posted_since_the_land_before_the_branch(t *testing.T) {
	m := newMadeUp(t)
	m.landTyped()
	m.apply(asked(0, "s1", "c1"))

	m.handsIn()

	require.JSONEq(t, `{"card":"c1"}`, m.data[logline.ActionLandCalledOff], "expected the line to name the card")
}
