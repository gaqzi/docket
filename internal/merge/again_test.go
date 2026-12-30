// Which of the branches that are not run again a hand-in has run all the same,
// with the stand-ins of steps_test.go.

package merge_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/merge"
)

var errNoSpace = errors.New("no space left on device")

func TestSteps_HandedIn_has_what_broke_in_its_project_run_again(t *testing.T) {
	for _, tc := range []struct {
		name   string
		breaks func(d *docket)
		mend   func(d *docket)
		hand   merge.Branch
		ran    []string
	}{
		{name: "by another branch of the project",
			breaks: func(d *docket) { d.lands["/w/shop fonts"] = errNoSpace },
			mend:   func(d *docket) { delete(d.lands, "/w/shop fonts") },
			hand:   cart, ran: []string{"/w/shop fonts", "/w/shop cart"}},
		{name: "by the same branch from its own session",
			breaks: func(d *docket) { d.lands["/w/shop fonts"] = errNoSpace },
			mend:   func(d *docket) { delete(d.lands, "/w/shop fonts") },
			hand:   fonts, ran: []string{"/w/shop fonts"}},
		{name: "when git could not say that it is there",
			breaks: func(d *docket) { d.unknown["/w/shop fonts"] = errNoSpace },
			mend:   func(d *docket) { delete(d.unknown, "/w/shop fonts") },
			hand:   cart, ran: []string{"/w/shop fonts", "/w/shop cart"}},
		{name: "and not for a branch of another project",
			breaks: func(d *docket) { d.lands["/w/shop fonts"] = errNoSpace },
			mend:   func(d *docket) { delete(d.lands, "/w/shop fonts") },
			hand:   tillFonts, ran: []string{"/w/till fonts"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDocket(t, fonts)
			tc.breaks(d)
			steps := d.steps()
			steps.Run(t.Context())
			tc.mend(d)
			d.ran = nil

			d.handIn(steps, tc.hand)
			steps.Run(t.Context())

			require.Equal(t, tc.ran, d.ran, "expected these runs after the hand-in")
		})
	}
}

func TestSteps_HandedIn_has_a_branch_that_breaks_again_run_once_and_said_again(t *testing.T) {
	d := newDocket(t, fonts)
	d.lands["/w/shop fonts"] = errNoSpace
	steps := d.steps()
	steps.Run(t.Context())

	d.handIn(steps, cart)
	steps.Run(t.Context())

	require.Equal(t, []string{"/w/shop fonts", "/w/shop fonts", "/w/shop cart"}, d.ran, "expected one more run of fonts, then cart")
	require.Equal(t, "cannot land fonts of /w/shop: no space left on device\ncannot land fonts of /w/shop: no space left on device\n",
		d.stderr.String(), "expected it said for each run")
}

func TestSteps_HandedIn_while_a_branch_is_run_does_not_have_that_branch_run_again_when_the_run_breaks(t *testing.T) {
	d := newDocket(t, fonts)
	d.lands["/w/shop fonts"] = errNoSpace
	steps := d.steps()
	d.during = func(_, branch string) {
		if branch == "fonts" {
			d.handIn(steps, cart)
		}
	}

	steps.Run(t.Context())

	require.Equal(t, []string{"/w/shop fonts", "/w/shop cart"}, d.ran, "expected fonts run once")
}

// handIn queues the branch, if it does not wait, and tells the steps of it, as
// docket does with a hand-in it takes.
func (d *docket) handIn(steps *merge.Steps, b merge.Branch) {
	if !slices.Contains(d.waiting, b) {
		d.waiting = append(d.waiting, b)
	}
	steps.HandedIn(b.Session, b.Project, b.Name)
}

func TestSteps_HandedIn_has_a_branch_whose_line_could_not_be_logged_run_again(t *testing.T) {
	for _, tc := range []struct {
		name, failing string
		gone          bool
		ran           []string
	}{
		{name: "that it landed", failing: "merge.landed", gone: false, ran: []string{"/w/shop fonts", "/w/shop cart"}},
		{name: "that it is finished, which is not run again as it has landed", failing: "merge.finished", gone: false, ran: []string{"/w/shop cart"}},
		// A branch that is gone is looked for again, and not run.
		{name: "that it is gone", failing: "merge.returned", gone: true, ran: []string{"/w/shop cart"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDocket(t, fonts)
			d.failing, d.gone["/w/shop fonts"] = tc.failing, tc.gone
			steps := d.steps()
			steps.Run(t.Context())
			d.failing, d.ran = "", nil

			d.handIn(steps, cart)
			steps.Run(t.Context())

			require.Equal(t, tc.ran, d.ran, "expected these runs after the hand-in")
			require.Empty(t, d.waiting, "expected both to have left the queue")
		})
	}
}

func TestSteps_HandedIn_has_a_branch_that_did_not_land_and_could_not_be_given_back_run_for_its_own_session_alone(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  merge.Outcome
		hand merge.Branch
		ran  []string
	}{
		{name: "one whose checks failed, another branch", got: failing(), hand: cart, ran: []string{"/w/shop cart"}},
		{name: "one in conflict, another branch", got: conflicting(), hand: cart, ran: []string{"/w/shop cart"}},
		{name: "another branch of its session", got: failing(), hand: merge.Branch{Session: "s1", Project: "/w/shop", Name: "menu"}, ran: []string{"/w/shop menu"}},
		{name: "its own branch", got: failing(), hand: fonts, ran: []string{"/w/shop fonts"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDocket(t, fonts)
			d.returns["/w/shop fonts"] = tc.got
			d.failing = "merge.returned"
			steps := d.steps()
			steps.Run(t.Context())
			d.ran = nil

			d.handIn(steps, tc.hand)
			steps.Run(t.Context())

			require.Equal(t, tc.ran, d.ran, "expected these runs after the hand-in")
		})
	}
}
