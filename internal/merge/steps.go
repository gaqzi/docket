package merge

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"docket/internal/errout"
	"docket/internal/logline"
)

// Outcome is what a run of a branch came to: Returned is "" when the branch is
// on main, else logline.ReturnedConflict or logline.ReturnedFailed. Tests is how
// many times its tests were run.
type Outcome struct {
	Returned string
	// Commit is the one main has with a branch that landed.
	Commit string
	Tests  int
	// Onto is the commit of main that a branch not landed was tried on, Files
	// those in conflict with it and Log the file that the failed tests wrote.
	Onto  string
	Files []string
	Log   string
}

// Held is what Steps look at and write, for as long as a Look holds it.
type Held struct {
	// Waiting are the branches that wait, in the order they came.
	Waiting []Branch
	// LandedAt returns the commit main has with a waiting branch once it has
	// landed, "" for one that has not.
	LandedAt func(project, name string) string
	// NextPrompt returns the id the next prompt gets.
	NextPrompt func() string
	// HasLandTool reports whether the session has the land tool.
	HasLandTool func(session string) bool
	// Ended reports whether the session has ended.
	Ended func(session string) bool
	// RecordBegun logs a line of the session, of a landing that has begun, so it
	// writes also while docket stops.
	RecordBegun func(session, action string, data any) error
}

// freedBy is the hand-in that has a branch set aside run again.
type freedBy int

const (
	// anyInProject is any hand-in in the branch's project.
	anyInProject freedBy = iota + 1
	// itsOwn is the hand-in of the branch by its session.
	itsOwn
)

// Steps land what waits, one branch at a time. Its fields are all set before the
// first Run. It is not safe for concurrent use, but for Landing, HandedIn and
// FinishAgain, which may be called while Run goes on by a caller that holds the
// lock Look takes.
type Steps struct {
	// Look calls its func with what is held, under whatever lock guards it.
	Look func(func(Held))
	// Exists reports whether the repository has the branch, without the lock.
	// Its error says why that cannot be told.
	Exists func(ctx context.Context, repo, branch string) (bool, error)
	// Land lands the branch of the repository on main, without the lock. Its
	// error says why nothing is known to have come of the branch.
	Land func(ctx context.Context, repo, branch string) (Outcome, error)
	// Push pushes main of the repository to its upstream, without the lock, and
	// is false when main has none. It ends when ctx does, and with a ctx that has
	// ended it begins no push. Its error is why git could not push, as the
	// session is told it.
	Push func(ctx context.Context, repo string) (bool, error)
	// RefuseStep returns why no run may begin any more, nil while one may.
	RefuseStep func() error
	// Stderr is told of a branch whose landing broke or could not be logged, and
	// of one given back to a session that has ended.
	Stderr io.Writer

	// aside holds the branches that wait and are not run, each with the hand-in
	// that has it run again. It changes inside a Look alone.
	aside map[Branch]freedBy
	// landing is the branch of the run under way, nil for none. It changes inside
	// a Look alone.
	landing *Branch
}

// Landing reports whether the project's branch of the name is being landed: from
// the Look that picks it to the one that logs it finished or given back, or in
// which its run ends without either. Its caller holds the lock Look takes, so it
// is not called around a Look. Nil Steps land nothing.
func (s *Steps) Landing(project, name string) bool {
	return s != nil && s.landing != nil && s.landing.Project == project && s.landing.Name == name
}

// Run lands the branches that wait, in the order they came, those handed in
// meanwhile too, and returns when none is left to run, ctx has ended or
// RefuseStep refuses. One that is gone, which is then not run, conflicts or
// fails its tests is given back: it leaves the queue with what its session is
// told, which is also said on Stderr when the session has ended. Each that lands
// is logged, pushed and then finished with what its session is told. All that
// comes before the next is run. A branch whose landing breaks, or cannot be
// logged, is said on Stderr and stays in the queue. It is then set aside, as is
// one whose push the end of ctx broke: it is not run again until HandedIn or
// FinishAgain frees it. A branch that waits already landed is not run: main is
// pushed, and it is finished. Once RefuseStep refuses, no run and no push
// begins.
func (s *Steps) Run(ctx context.Context) {
	for {
		branch, landed, ok := s.next(ctx)
		if !ok {
			return
		}
		if landed != "" {
			s.pushAndFinish(ctx, branch, landed)
		} else {
			s.run(ctx, branch)
		}
	}
}

// HandedIn is told of each hand-in docket takes, one that logged nothing too:
// what is set aside in its project is run again, but one that failed or
// conflicts, whose return could not be logged, only by the hand-in of that
// branch by its session. A branch being run is not set aside yet, so it takes a
// later hand-in to have that one run again. Its caller holds the lock Look
// takes. Nil Steps land nothing.
func (s *Steps) HandedIn(session, project, name string) {
	if s == nil {
		return
	}
	for b, by := range s.aside {
		if b.Project == project && (by == anyInProject || b == Branch{Session: session, Project: project, Name: name}) {
			delete(s.aside, b)
		}
	}
}

// FinishAgain has a branch that has landed and is set aside pushed and finished,
// and frees nothing else. One that is not set aside is left as it is. Its caller
// holds the lock Look takes. Nil Steps land nothing.
func (s *Steps) FinishAgain(b Branch) {
	if s == nil {
		return
	}
	delete(s.aside, b)
}

// next is the first branch to run now, the commit it has landed at if it has,
// and whether there is one. That branch is being landed from here on.
func (s *Steps) next(ctx context.Context) (Branch, string, bool) {
	if ctx.Err() != nil || s.RefuseStep() != nil {
		return Branch{}, "", false
	}
	var branch Branch
	var landed string
	var found bool
	s.Look(func(held Held) {
		i := slices.IndexFunc(held.Waiting, func(b Branch) bool { _, aside := s.aside[b]; return !aside })
		if i < 0 {
			return
		}
		branch, found = held.Waiting[i], true
		landed = held.LandedAt(branch.Project, branch.Name)
		s.landing = &branch
	})
	return branch, landed, found
}

// run lands one branch and, when it lands, has it finished, else gives it back.
func (s *Steps) run(ctx context.Context, b Branch) {
	there, err := s.Exists(ctx, b.Project, b.Name)
	if err == nil && !there {
		s.giveBack(b, Outcome{Returned: logline.ReturnedGone})
		return
	}
	// Docket may have begun to stop while the branch was looked for.
	if s.RefuseStep() != nil {
		s.Look(func(Held) { s.landing = nil })
		return
	}
	var got Outcome
	if err == nil {
		got, err = s.Land(ctx, b.Project, b.Name)
	}
	switch {
	case err != nil:
		s.failed(ctx, b, err)
	case got.Returned != "":
		s.giveBack(b, got)
	default:
		s.finish(ctx, b, got)
	}
}

// giveBack logs that the branch did not land, which takes it out of the queue,
// with what its session is told, and says that on Stderr too when the session
// has ended.
func (s *Steps) giveBack(b Branch, got Outcome) {
	line := returned(b, got)
	var ended bool
	var err error
	// Also once docket is stopping: the outcome is known.
	s.Look(func(held Held) {
		line.Batch = held.NextPrompt()
		ended = held.Ended(b.Session)
		err = held.RecordBegun(b.Session, logline.ActionMergeReturned, line)
		if err != nil {
			// A branch that is gone is not tested by a run again; one that failed
			// or conflicts is, which is for its session to ask for.
			by := itsOwn
			if got.Returned == logline.ReturnedGone {
				by = anyInProject
			}
			s.setAside(b, by)
		}
		s.landing = nil
	})
	switch {
	case err != nil:
		errout.Printf(s.Stderr, "cannot log that %s of %s did not land: log %s: %s\n",
			errout.OneLine(b.Name), errout.OneLine(b.Project), logline.ActionMergeReturned, errout.OneLine(err.Error()))
	case ended:
		errout.Printf(s.Stderr, "%s of %s did not land and its session has ended: %s\n",
			errout.OneLine(b.Name), errout.OneLine(b.Project), errout.OneLine(line.Text))
	}
}

// returned is the merge.returned line of the branch, but for its prompt id.
func returned(b Branch, got Outcome) logline.MergeReturned {
	line := logline.MergeReturned{Project: b.Project, Branch: b.Name, Outcome: got.Returned,
		Onto: got.Onto, Files: got.Files, Log: got.Log, Text: returnedText(b.Name, got)}
	// A branch that is gone was not tried.
	if got.Returned != logline.ReturnedGone {
		line.Tests = &got.Tests
	}
	return line
}

// oneLineEach lists the names, which come from the branch, each kept on the
// line of the text they stand in.
func oneLineEach(names []string) string {
	kept := make([]string, len(names))
	for i, name := range names {
		kept[i] = errout.OneLine(name)
	}
	return strings.Join(kept, ", ")
}

// returnedText is what a session is told of its branch that did not land.
func returnedText(branch string, got Outcome) string {
	switch got.Returned {
	case logline.ReturnedConflict:
		return fmt.Sprintf("%s did not land: it conflicts with main at %.8s in %s. Rebase it on main, solve the conflict and call the merge tool again.",
			branch, got.Onto, oneLineEach(got.Files))
	case logline.ReturnedFailed:
		return fmt.Sprintf("%s did not land: script/test failed with it on top of %.8s. The log is %s. Fix it and call the merge tool again. "+
			"If your change is not the cause, find out why the test fails and whether it can be rewritten to pass every time without losing what it was meant to prove. "+
			"If it can, do that in a commit of its own on this branch. "+
			"If you find no reasonable way, ask the owner, with what you found and the solutions you see.",
			branch, got.Onto, got.Log)
	}
	return branch + " did not land: the branch is gone and its changes are not on main."
}

// finish logs that the branch landed, and has main pushed and the branch
// finished.
func (s *Steps) finish(ctx context.Context, b Branch, landed Outcome) {
	// Also once docket is stopping: main has the branch.
	var err error
	s.Look(func(held Held) {
		if err = recordLanded(held, b, landed); err != nil {
			s.setAside(b, anyInProject)
			s.landing = nil
		}
	})
	if err != nil {
		s.unlogged(b, err)
		return
	}
	s.pushAndFinish(ctx, b, landed.Commit)
}

// pushAndFinish pushes main and logs that the branch, landed at commit, is
// finished, with what its session is told.
func (s *Steps) pushAndFinish(ctx context.Context, b Branch, commit string) {
	pushing, cancel := context.WithCancel(ctx)
	defer cancel()
	// No push begins once docket is stopping, and Push begins none with an ended
	// context. A main with no upstream is still told apart, and finished.
	if s.RefuseStep() != nil {
		cancel()
	}
	pushed, pushErr := s.Push(pushing, b.Project)
	// A push that the end of ctx broke has no outcome to tell: the branch stays
	// as landed and not told of.
	if pushErr != nil && pushing.Err() != nil {
		s.Look(func(Held) {
			s.setAside(b, anyInProject)
			s.landing = nil
		})
		return
	}
	var err error
	s.Look(func(held Held) {
		err = recordFinished(held, b, commit, pushed, pushErr)
		if err != nil {
			s.setAside(b, anyInProject)
		}
		s.landing = nil
	})
	if err != nil {
		s.unlogged(b, err)
	}
}

// unlogged says that a branch that landed could not be logged.
func (s *Steps) unlogged(b Branch, err error) {
	errout.Printf(s.Stderr, "cannot log that %s of %s landed: %s\n", errout.OneLine(b.Name), errout.OneLine(b.Project), errout.OneLine(err.Error()))
}

// failed sets aside a branch whose landing broke, and says why unless docket is
// ending, which is then taken to be why.
func (s *Steps) failed(ctx context.Context, b Branch, err error) {
	s.Look(func(Held) {
		s.setAside(b, anyInProject)
		s.landing = nil
	})
	if ctx.Err() != nil || s.RefuseStep() != nil {
		return
	}
	errout.Printf(s.Stderr, "cannot land %s of %s: %s\n", errout.OneLine(b.Name), errout.OneLine(b.Project), errout.OneLine(err.Error()))
}

func (s *Steps) setAside(b Branch, by freedBy) {
	if s.aside == nil {
		s.aside = map[Branch]freedBy{}
	}
	s.aside[b] = by
}

// recordLanded logs that the branch landed.
func recordLanded(held Held, b Branch, landed Outcome) error {
	line := logline.MergeLanded{Project: b.Project, Branch: b.Name, Commit: landed.Commit, Tests: landed.Tests}
	if err := held.RecordBegun(b.Session, logline.ActionMergeLanded, line); err != nil {
		return fmt.Errorf("log %s: %w", logline.ActionMergeLanded, err)
	}
	return nil
}

// recordFinished logs that the branch, landed at commit, is finished, with what
// came of the push and what its session is told.
func recordFinished(held Held, b Branch, commit string, pushed bool, pushErr error) error {
	push, said := pushOutcome(pushed, pushErr)
	finished := logline.MergeFinished{Project: b.Project, Branch: b.Name, Push: push,
		Batch: held.NextPrompt(), Text: landedText(b.Name, commit, said, held.HasLandTool(b.Session))}
	if err := held.RecordBegun(b.Session, logline.ActionMergeFinished, finished); err != nil {
		return fmt.Errorf("log %s: %w", logline.ActionMergeFinished, err)
	}
	return nil
}

// pushOutcome is what the merge.finished line holds of a push, and what the
// session's text says of it.
func pushOutcome(pushed bool, err error) (push, said string) {
	switch {
	case err != nil:
		return err.Error(), " but could not be pushed: " + errout.OneLine(err.Error())
	case pushed:
		return logline.PushDone, " and is pushed"
	}
	return logline.PushNone, ""
}

// landedText is what a session is told of its branch that landed.
func landedText(branch, commit, pushSaid string, hasLandTool bool) string {
	text := fmt.Sprintf("%s landed on main at %.8s%s. Finish what is left of the task, such as removing the branch and its worktree and closing its beads", branch, commit, pushSaid)
	if hasLandTool {
		text += ", then call the land tool"
	}
	return text + "."
}
