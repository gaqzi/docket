package merge

import (
	"context"
	"fmt"
	"io"
	"slices"

	"docket/internal/errout"
	"docket/internal/logline"
)

// Landed is a branch that is on main: the commit main has with it, and how many
// times its tests were run to get it there.
type Landed struct {
	Commit string
	Tests  int
}

// Held is what Steps look at and write, for as long as a Look holds it.
type Held struct {
	// Waiting are the branches that wait, in the order they came.
	Waiting []Branch
	// NextPrompt returns the id the next prompt gets.
	NextPrompt func() string
	// HasLandTool reports whether the session has the land tool.
	HasLandTool func(session string) bool
	// RecordBegun logs a line of the session, of a landing that has begun, so it
	// writes also while docket stops.
	RecordBegun func(session, action string, data any) error
}

// Steps land what waits, one branch at a time. Its fields are all set before the
// first Run. It is not safe for concurrent use, but for Landing, which may be
// called while Run goes on by a caller that holds the lock Look takes.
type Steps struct {
	// Look calls its func with what is held, under whatever lock guards it.
	Look func(func(Held))
	// Land lands the branch of the repository on main, without the lock. Its
	// error says why the branch is not on main.
	Land func(ctx context.Context, repo, branch string) (Landed, error)
	// RefuseStep returns why no run may begin any more, nil while one may.
	RefuseStep func() error
	// Stderr is told of a branch that did not land or could not be logged.
	Stderr io.Writer

	// aside holds the branches that wait and are not run again.
	aside map[Branch]bool
	// landing is the branch of the run under way, nil for none. It changes inside
	// a Look alone.
	landing *Branch
}

// Landing reports whether the project's branch of the name is being landed: from
// the Look that picks it to the one that logs it finished, or in which its run
// breaks. Its caller holds the lock Look takes, so it is not called around a
// Look. Nil Steps land nothing.
func (s *Steps) Landing(project, name string) bool {
	return s != nil && s.landing != nil && s.landing.Project == project && s.landing.Name == name
}

// Run lands the branches that wait, in the order they came, those handed in
// meanwhile too, and returns when none is left to run, ctx has ended or
// RefuseStep refuses. A branch that does not land, or whose landing cannot be
// logged, is said on Stderr, stays in the queue and is not run again by these
// Steps. Nor is one that DocketStarted set aside.
func (s *Steps) Run(ctx context.Context) {
	for {
		branch, ok := s.next(ctx)
		if !ok {
			return
		}
		s.run(ctx, branch)
	}
}

// DocketStarted is told once, before the first Run, that docket has started. It
// sets aside every branch that already waits, as its landing may have broken
// before the start: the branch stays in the queue and these Steps do not run it.
func (s *Steps) DocketStarted() {
	s.Look(func(held Held) {
		for _, b := range held.Waiting {
			s.setAside(b)
		}
	})
}

// next is the first branch to run now, and whether there is one. That branch is
// being landed from here on.
func (s *Steps) next(ctx context.Context) (Branch, bool) {
	if ctx.Err() != nil || s.RefuseStep() != nil {
		return Branch{}, false
	}
	var branch Branch
	var found bool
	s.Look(func(held Held) {
		i := slices.IndexFunc(held.Waiting, func(b Branch) bool { return !s.aside[b] })
		if i < 0 {
			return
		}
		branch, found = held.Waiting[i], true
		s.landing = &branch
	})
	return branch, found
}

// run lands one branch and tells its session.
func (s *Steps) run(ctx context.Context, b Branch) {
	landed, err := s.Land(ctx, b.Project, b.Name)
	if err != nil {
		s.Look(func(Held) { s.landing = nil })
		s.failed(ctx, b, err)
		return
	}
	// Also once docket is stopping: main has the branch.
	s.Look(func(held Held) {
		err = record(held, b, landed)
		s.landing = nil
	})
	if err != nil {
		s.setAside(b)
		errout.Printf(s.Stderr, "cannot log that %s of %s landed: %s\n", errout.OneLine(b.Name), errout.OneLine(b.Project), errout.OneLine(err.Error()))
	}
}

// failed sets aside a branch that did not land, and says why unless docket is
// ending, which is then taken to be why.
func (s *Steps) failed(ctx context.Context, b Branch, err error) {
	s.setAside(b)
	if ctx.Err() != nil || s.RefuseStep() != nil {
		return
	}
	errout.Printf(s.Stderr, "cannot land %s of %s: %s\n", errout.OneLine(b.Name), errout.OneLine(b.Project), errout.OneLine(err.Error()))
}

func (s *Steps) setAside(b Branch) {
	if s.aside == nil {
		s.aside = map[Branch]bool{}
	}
	s.aside[b] = true
}

// record logs that the branch landed, then that it is finished, with what its
// session is told.
func record(held Held, b Branch, landed Landed) error {
	line := logline.MergeLanded{Project: b.Project, Branch: b.Name, Commit: landed.Commit, Tests: landed.Tests}
	if err := held.RecordBegun(b.Session, logline.ActionMergeLanded, line); err != nil {
		return fmt.Errorf("log %s: %w", logline.ActionMergeLanded, err)
	}
	finished := logline.MergeFinished{Project: b.Project, Branch: b.Name, Push: logline.PushNone,
		Batch: held.NextPrompt(), Text: landedText(b.Name, landed.Commit, held.HasLandTool(b.Session))}
	if err := held.RecordBegun(b.Session, logline.ActionMergeFinished, finished); err != nil {
		return fmt.Errorf("log %s: %w", logline.ActionMergeFinished, err)
	}
	return nil
}

// landedText is what a session is told of its branch that landed.
func landedText(branch, commit string, hasLandTool bool) string {
	text := fmt.Sprintf("%s landed on main at %.8s. Finish what is left of the task, such as removing the branch and its worktree and closing its beads", branch, commit)
	if hasLandTool {
		text += ", then call the land tool"
	}
	return text + "."
}
