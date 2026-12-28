package server

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"docket/internal/backlog/scheduler"
	"docket/internal/board"
	"docket/internal/errout"
	"docket/internal/logline"
	"docket/internal/rex"
	"docket/internal/session"
)

// nudgeText is what docket types into the tab of an idle run.
const nudgeText = "continue"

// errNotDue is why docket goes no further with a nudge that is no longer to be
// made.
var errNotDue = errors.New("the nudge is no longer due")

// liveUnit is what the last scan found of the unit of a run. The caller holds
// s.mu.
func (s *server) liveUnit(project, epic string) board.LiveUnit {
	var live board.LiveUnit
	for _, u := range s.units {
		if u.ProjectPath != project || u.Unit != epic {
			continue
		}
		live.Found = true
		if u.Standing == "blocked" {
			live.WaitingOn = u.WaitingOn
		}
	}
	return live
}

// raiseIdleFlags flags, as of now, each run that stayed idle after its nudge,
// and drops the other flags. It takes mu.
func (s *server) raiseIdleFlags(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	flags := map[string]time.Time{}
	for _, r := range s.board.IdleRuns(s.liveUnit) {
		if at, due := r.FlagDue(now); due {
			flags[r.Epic] = at
		}
	}
	s.idleFlags = flags
}

// shownRuns is the runs as the board shows them, each with its raised flag while
// what raised it still holds. The caller holds s.mu.
func (s *server) shownRuns() []scheduler.Run {
	runs := s.board.Scheduler.List()
	if len(s.idleFlags) == 0 {
		return runs
	}
	for _, idle := range s.board.IdleRuns(s.liveUnit) {
		raised, flagged := s.idleFlags[idle.Epic]
		// Whether the flag is due was settled when it was raised; only its
		// instant tells whether it is still of this idle run.
		at, _ := idle.FlagDue(raised)
		if !flagged || !at.Equal(raised) {
			continue
		}
		if i := slices.IndexFunc(runs, func(r scheduler.Run) bool { return r.Epic == idle.Epic }); i >= 0 {
			runs[i].Flag = &scheduler.RunFlag{Kind: "idle after nudge", At: raised}
		}
	}
	return runs
}

// nudgeIdleRuns nudges each run due for it at now.
func (s *server) nudgeIdleRuns(ctx context.Context, now time.Time) {
	for _, r := range s.dueNudges(now) {
		// A nudge that could not be logged was typed all the same.
		if !s.unloggedNudges[r.Token] {
			s.nudge(ctx, now, r)
		}
	}
}

// dueNudges returns the idle runs due for their nudge at now. It takes mu.
func (s *server) dueNudges(now time.Time) []board.IdleRun {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.DeleteFunc(s.board.IdleRuns(s.liveUnit), func(r board.IdleRun) bool { return !r.NudgeDue(now) })
}

// nudge types the nudge of the run and logs what came of it. A failure to type
// is written to stderr, and the next pass tries again.
func (s *server) nudge(ctx context.Context, now time.Time, r board.IdleRun) {
	ctx, cancel := s.rex.Limited(ctx, "a nudge")
	defer cancel()
	if err := s.refuseStep(); err != nil {
		return
	}
	var err error
	if block := cmp.Or(r.Block, s.heldNudges[r.Token]); block != "" {
		err = s.enterNudge(ctx, now, r, block)
	} else {
		err = s.typeNudge(ctx, now, r)
	}
	switch {
	case err == nil:
		s.recordNudge(r)
	case !errors.Is(err, session.ErrWaiting) && !errors.Is(err, errNotDue):
		errout.Printf(s.stderr, "scheduler cannot type into %s: %s\n", errout.OneLine(r.Token), errout.OneLine(rex.Text(err)))
	}
}

// enterNudge presses Enter in the block the nudge of the run was pasted into,
// unless the nudge is no longer to be made.
func (s *server) enterNudge(ctx context.Context, now time.Time, r board.IdleRun, block string) error {
	if err := s.nudgeStillDue(now, r); err != nil {
		return err
	}
	return s.rex.PressEnter(ctx, block)
}

// typeNudge types the nudge into the tab of the run, unless it is no longer to
// be made before it is pasted, or is held back before Enter. A text it pasted and
// did not submit, held back or with Enter refused by rex, is logged.
func (s *server) typeNudge(ctx context.Context, now time.Time, r board.IdleRun) error {
	block, err := s.rex.FocusedBlock(ctx, r.Window)
	if err != nil {
		return err
	}
	if err := s.nudgeStillDue(now, r); err != nil {
		return err
	}
	// Once pasted, the text itself can be why the run is no longer idle.
	pasted, err := s.typeUnlessHeld(ctx, block, nudgeText, func() error { return s.holdNudge(r) })
	if pasted && err != nil {
		s.recordPastedNudge(r, block)
	}
	return err
}

// holdNudge is session.ErrWaiting when the run's session waits on the owner or has
// docket turned off, and errNotDue when it is landing or has ended. It takes mu.
func (s *server) holdNudge(r board.IdleRun) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.board.Session.OffLimits(r.Session); err != nil {
		return err
	}
	typedLand := slices.ContainsFunc(s.board.Landings(), func(l board.Landing) bool { return l.Session == r.Session })
	if s.landings[r.Session] || typedLand || !s.board.Session.IsLinked(r.Session, r.Token) {
		return errNotDue
	}
	return nil
}

// nudgeStillDue is holdNudge, and errNotDue too when the run is no longer due for its
// nudge at now. It takes mu.
func (s *server) nudgeStillDue(now time.Time, r board.IdleRun) error {
	if err := s.holdNudge(r); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	due := func(idle board.IdleRun) bool { return idle.Token == r.Token && idle.NudgeDue(now) }
	if !slices.ContainsFunc(s.board.IdleRuns(s.liveUnit), due) {
		return errNotDue
	}
	return nil
}

// recordPastedNudge logs that the nudge of the run sits in the block,
// pasted and not submitted, and remembers the block in case the line cannot be
// written.
func (s *server) recordPastedNudge(r board.IdleRun, block string) {
	s.heldNudges[r.Token] = block
	err := s.recordSessionStep(scheduler.Session, logline.ActionSchedulerPasted,
		logline.SchedulerPasted{Epic: r.Epic, Block: block, Text: nudgeText})
	if err != nil {
		errout.Printf(s.stderr, "scheduler cannot log the text pasted into block %s for %s: %v\n",
			errout.OneLine(block), errout.OneLine(r.Epic), err)
	}
}

// recordNudge logs that the run was nudged. A run whose line cannot be written
// is not typed into again.
func (s *server) recordNudge(r board.IdleRun) {
	delete(s.heldNudges, r.Token)
	err := s.recordSessionStep(scheduler.Session, logline.ActionSchedulerNudged,
		logline.SchedulerNudged{Epic: r.Epic, Token: r.Token})
	if err != nil {
		s.unloggedNudges[r.Token] = true
		errout.Printf(s.stderr, "scheduler cannot log the nudge of %s, and does not type it again: %v\n", errout.OneLine(r.Epic), err)
	}
}
