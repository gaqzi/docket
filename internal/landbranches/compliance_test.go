// The compliance suite of landbranches.Program: what docket uses of
// land-branches, run with the stand-in and with the real command, so that what
// docket's other tests show with the stand-in is true of the real one. It covers
// none of what only the stand-in can be told to do.

package landbranches_test

import (
	"context"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"docket/internal/landbranches"
)

// grace is longer than any run takes to end at SIGTERM.
const grace = 10 * time.Second

// way is one way a branch does not land.
type way int

const (
	failsItsChecks way = iota + 1
	conflictsWithMain
	isNotThere
	isInNoRepository
)

// lander is what a case asks to land a branch.
type lander interface {
	Land(ctx context.Context, repo, branch string) (landbranches.Outcome, error)
}

// place is a land-branches with repositories of its own, which no other case
// sees or changes.
type place interface {
	lander() lander
	// passing makes a repository in a folder of that name with a branch that
	// lands, and returns the repository.
	passing(t *testing.T, folder, branch string) string
	// head is the commit main of the repository has once its branch has landed.
	head(t *testing.T, repo string) string
	// refusing gives a repository and a branch of it that does not land.
	refusing(t *testing.T, how way) (repo, branch string)
	// onto is the commit of main that a branch of the repository which did not
	// land was tried on.
	onto(t *testing.T, repo string) string
	// hanging gives a repository and a branch whose run does not end by itself.
	// running waits until the run is under way and returns the id of the process
	// that keeps it from ending.
	hanging(t *testing.T) (repo, branch string, running func() int)
}

func testLander(t *testing.T, newPlace func(*testing.T) place) {
	t.Helper()
	t.Run("a branch lands, and has no test left to run when asked for again", func(t *testing.T) {
		t.Parallel()
		p, ctx := newPlace(t), limited(t)
		repo := p.passing(t, "shop", "fonts")

		first, err := p.lander().Land(ctx, repo, "fonts")
		require.NoError(t, err, "expected fonts to land")
		landed := p.head(t, repo)
		again, err := p.lander().Land(ctx, repo, "fonts")
		require.NoError(t, err, "expected fonts to have landed already")

		require.Equal(t, landbranches.Outcome{Commit: landed, Tests: 1}, first, "expected main's commit after one test run")
		require.Equal(t, landbranches.Outcome{Commit: landed, Tests: 0}, again, "expected the same commit with no test run")
	})

	t.Run("spaces, quotes and non-ASCII letters are taken as they are", func(t *testing.T) {
		t.Parallel()
		p, ctx := newPlace(t), limited(t)
		branch := `Björn's-"new"/åäö`
		repo := p.passing(t, `Björn's "own" shop åäö`, branch)

		got, err := p.lander().Land(ctx, repo, branch)

		require.NoError(t, err, "expected the branch to land")
		require.Equal(t, landbranches.Outcome{Commit: p.head(t, repo), Tests: 1}, got, "expected the branch landed")
	})

	for _, tc := range []struct {
		name string
		how  way
		want landbranches.Outcome
		// logged says that the outcome names a log, whose path varies.
		logged bool
	}{
		{name: "a branch that fails its checks is failed", how: failsItsChecks,
			want: landbranches.Outcome{Returned: landbranches.Failed, Tests: 1}, logged: true},
		{name: "a branch that conflicts with main is in conflict", how: conflictsWithMain,
			want: landbranches.Outcome{Returned: landbranches.Conflict, Files: []string{"fonts.txt"}}, logged: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, ctx := newPlace(t), limited(t)
			repo, branch := p.refusing(t, tc.how)

			got, err := p.lander().Land(ctx, repo, branch)

			require.NoError(t, err, "expected what came of %s", branch)
			require.Equal(t, tc.logged, got.Log != "", "expected a log named only for failed checks, got %q", got.Log)
			want := tc.want
			want.Onto, want.Log = p.onto(t, repo), got.Log
			require.Equal(t, want, got, "expected the outcome on top of main")
		})
	}

	for _, tc := range []struct {
		name string
		how  way
		// reason is what the error says of why it could not be tried.
		reason func(repo, branch string) string
	}{
		{name: "a branch that is not there fails naming the branch", how: isNotThere, reason: func(_, branch string) string { return branch }},
		{name: "a folder in no repository fails naming the folder", how: isInNoRepository, reason: func(repo, _ string) string { return repo }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, ctx := newPlace(t), limited(t)
			repo, branch := p.refusing(t, tc.how)

			got, err := p.lander().Land(ctx, repo, branch)

			require.ErrorContains(t, err, tc.reason(repo, branch), "expected %s of %s not to land", branch, repo)
			require.Equal(t, landbranches.Outcome{}, got, "expected nothing landed")
		})
	}

	t.Run("a run whose context ends is stopped, and leaves nothing running", func(t *testing.T) {
		t.Parallel()
		p := newPlace(t)
		ctx, cancel := context.WithCancel(limited(t))
		defer cancel()
		repo, branch, running := p.hanging(t)
		var pid int

		got := landing(ctx, p.lander(), repo, branch, func() {
			pid = running()
			cancel()
		})

		require.ErrorContains(t, got.err, "stopped", "expected the run to say it was stopped")
		require.Equal(t, landbranches.Outcome{}, got.landed, "expected nothing landed")
		require.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH, "expected the process %d to have ended with the run", pid)
	})
}

// limited is the context of one case's calls.
func limited(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// ran is what a call of Land came back with.
type ran struct {
	landed landbranches.Outcome
	err    error
}

// landing calls Land, runs meanwhile beside it, and returns what Land came back
// with.
func landing(ctx context.Context, program lander, repo, branch string, meanwhile func()) ran {
	var got ran
	var running sync.WaitGroup
	running.Go(func() { got.landed, got.err = program.Land(ctx, repo, branch) })
	meanwhile()
	running.Wait()
	return got
}
