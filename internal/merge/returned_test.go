// What becomes of a branch that did not land: the line that gives it back, the
// text its session is told and what docket says of it, with the stand-ins of
// steps_test.go.

package merge_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"docket/internal/logline"
	"docket/internal/merge"
)

const onto = "9f8e7d6c5b4a39281706f5e4d3c2b1a098765432"

const (
	conflictText = "fonts did not land: it conflicts with main at 9f8e7d6c in a.txt, docs/b.txt. Rebase it on main, solve the conflict and call the merge tool again."
	failedText   = "fonts did not land: script/test failed with it on top of 9f8e7d6c. The log is /c/logs/1.log. Fix it and call the merge tool again. If your change is not the cause, find out why the test fails and whether it can be rewritten to pass every time without losing what it was meant to prove. If it can, do that in a commit of its own on this branch. If you find no reasonable way, ask the owner, with what you found and the solutions you see."
	goneText     = "fonts did not land: the branch is gone and its changes are not on main."
)

func conflicting() merge.Outcome {
	return merge.Outcome{Returned: "conflict", Onto: onto, Files: []string{"a.txt", "docs/b.txt"}}
}

func failing() merge.Outcome {
	return merge.Outcome{Returned: "failed", Onto: onto, Log: "/c/logs/1.log", Tests: 1}
}

// returnedLine is the line that gives the branch back.
func returnedLine(b merge.Branch, line logline.MergeReturned) recorded {
	line.Project, line.Branch = b.Project, b.Name
	return recorded{b.Session, "merge.returned", line}
}

func TestSteps_Run_gives_back_a_branch_that_did_not_land_and_goes_on(t *testing.T) {
	none, one := 0, 1
	for _, tc := range []struct {
		name string
		// arrange has fonts of /w/shop not land.
		arrange func(d *docket)
		want    logline.MergeReturned
		ran     []string
	}{
		{name: "one in conflict", arrange: func(d *docket) { d.returns["/w/shop fonts"] = conflicting() },
			want: logline.MergeReturned{Outcome: "conflict", Onto: onto, Files: []string{"a.txt", "docs/b.txt"}, Tests: &none, Batch: "b1", Text: conflictText},
			ran:  []string{"/w/shop fonts", "/w/shop cart"}},
		{name: "one in conflict in files with odd names", arrange: func(d *docket) {
			d.returns["/w/shop fonts"] = merge.Outcome{Returned: "conflict", Onto: onto, Files: []string{"a\nb.txt", "docs/\x1b.txt"}}
		},
			want: logline.MergeReturned{Outcome: "conflict", Onto: onto, Files: []string{"a\nb.txt", "docs/\x1b.txt"}, Tests: &none, Batch: "b1",
				Text: "fonts did not land: it conflicts with main at 9f8e7d6c in a\\nb.txt, docs/\\x1b.txt. Rebase it on main, solve the conflict and call the merge tool again."},
			ran: []string{"/w/shop fonts", "/w/shop cart"}},
		{name: "one whose checks failed", arrange: func(d *docket) { d.returns["/w/shop fonts"] = failing() },
			want: logline.MergeReturned{Outcome: "failed", Onto: onto, Log: "/c/logs/1.log", Tests: &one, Batch: "b1", Text: failedText},
			ran:  []string{"/w/shop fonts", "/w/shop cart"}},
		{name: "one that is gone", arrange: func(d *docket) { d.gone["/w/shop fonts"] = true },
			want: logline.MergeReturned{Outcome: "gone", Batch: "b1", Text: goneText},
			ran:  []string{"/w/shop cart"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDocket(t, fonts, cart)
			tc.arrange(d)

			d.steps().Run(t.Context())

			require.Equal(t, append([]recorded{returnedLine(fonts, tc.want)}, landedLines(cart, "b2", cartText)...), d.lines,
				"expected fonts given back and cart landed")
			require.Equal(t, tc.ran, d.ran, "expected these runs")
			require.Empty(t, d.stderr.String(), "expected nothing on stderr of a session that has not ended")
		})
	}
}

func TestSteps_Run_runs_a_branch_again_that_came_back_and_waits_again(t *testing.T) {
	d := newDocket(t, fonts)
	d.returns["/w/shop fonts"] = failing()
	steps := d.steps()
	steps.Run(t.Context())
	d.waiting = []merge.Branch{fonts}

	steps.Run(t.Context())

	require.Equal(t, []string{"/w/shop fonts", "/w/shop fonts"}, d.ran, "expected fonts not set aside")
}

func TestSteps_Run_looks_for_a_branch_right_before_its_run(t *testing.T) {
	d := newDocket(t, fonts, cart)
	d.during = func(string, string) { d.gone["/w/shop cart"] = true }

	d.steps().Run(t.Context())

	require.Equal(t, []string{"/w/shop fonts"}, d.ran, "expected cart, removed while fonts was landed, not run")
}

func TestSteps_Run_sets_aside_a_branch_git_cannot_say_of_whether_it_is_there(t *testing.T) {
	d := newDocket(t, fonts, cart)
	d.unknown["/w/shop fonts"] = errors.New("chdir /w/shop: no such file or directory")
	steps := d.steps()

	steps.Run(t.Context())
	steps.Run(t.Context())

	require.Equal(t, []string{"/w/shop cart"}, d.ran, "expected fonts not run")
	require.Equal(t, "cannot land fonts of /w/shop: chdir /w/shop: no such file or directory\n", d.stderr.String(), "expected it said once")
	require.Equal(t, []merge.Branch{fonts}, d.waiting, "expected fonts to wait on")
}

func TestSteps_Run_sets_aside_a_branch_whose_return_cannot_be_logged(t *testing.T) {
	d := newDocket(t, fonts)
	d.returns["/w/shop fonts"] = failing()
	d.failing = "merge.returned"
	d.ended["s1"] = true
	steps := d.steps()

	steps.Run(t.Context())
	steps.Run(t.Context())

	require.Equal(t, []string{"/w/shop fonts"}, d.ran, "expected fonts run once")
	require.Equal(t, "cannot log that fonts of /w/shop did not land: log merge.returned: disk full\n", d.stderr.String(),
		"expected why, and nothing said of a text that was not queued")
}

func TestSteps_Run_says_on_stderr_what_a_session_that_has_ended_was_not_told(t *testing.T) {
	d := newDocket(t, fonts)
	d.returns["/w/shop fonts"] = merge.Outcome{Returned: "conflict", Onto: onto, Files: []string{"a\nb"}}
	d.ended["s1"] = true

	d.steps().Run(t.Context())

	require.Equal(t, "fonts of /w/shop did not land and its session has ended: fonts did not land: it conflicts with main at 9f8e7d6c in a\\nb. Rebase it on main, solve the conflict and call the merge tool again.\n",
		d.stderr.String(), "expected the text on one line")
	require.Len(t, d.lines, 1, "expected the text queued for the session all the same")
}

func TestSteps_Run_says_nothing_of_a_look_for_a_branch_that_the_stop_broke(t *testing.T) {
	d := newDocket(t, fonts)
	d.unknown["/w/shop fonts"] = context.Canceled
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	d.looking = cancel

	d.steps().Run(ctx)

	require.Empty(t, d.stderr.String(), "expected nothing on stderr")
	require.Empty(t, d.lines, "expected nothing logged")
}
