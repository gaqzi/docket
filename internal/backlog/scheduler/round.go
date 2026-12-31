// A round of the scheduler: the order of its steps, and of those the flags raised
// and the nudges typed, with Rex and bd handed in.

package scheduler

import (
	"cmp"
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"time"

	"docket/internal/errout"
	"docket/internal/logline"
)

// ErrLookingUp is why the beads of a round may lack whole projects while a
// bead prefix is still looked up.
var ErrLookingUp = errors.New("a bead prefix is still looked up")

// ErrHeld is why docket goes no further with a nudge: it is held back, or is no
// longer to be made.
var ErrHeld = errors.New("the nudge is held back")

// Typist is what a nudge has Rex do; rex.Program is one.
type Typist interface {
	// FocusedBlock returns the focused block of the tab.
	FocusedBlock(ctx context.Context, tab string) (string, error)
	// TypeUnlessHeld types line into the block, unless mayType fails: before the
	// line is pasted nothing is typed, and after it Enter is not pressed. pasted
	// says that the line was pasted before that.
	TypeUnlessHeld(ctx context.Context, block, line string, mayType func() error) (pasted bool, err error)
	// PressEnter presses Enter in the block.
	PressEnter(ctx context.Context, block string) error
}

// Held is what docket holds, for as long as one look lasts. Nothing of a Held is
// kept after its look: a new log file gives docket new Things, so a kept pointer
// would ask the old ones.
type Held struct {
	Runs *Runs
	// Unit says what the live scan says of the unit of a run.
	Unit func(project, bead string) LiveUnit
	// RecordBegun writes a line of a step that has begun, also while docket stops.
	RecordBegun func(session, kind string, data any) error
	// StartedTab returns what the log holds of the tab of tabLabel, and whether
	// it holds it, and LinkedFrom the session that last reported in from it.
	// Both ask as of the call, as a line written in the look can put new Things
	// in place.
	StartedTab func(tabLabel string) (logline.Started, bool)
	LinkedFrom func(tabLabel string) string
	// LinkEarlyReport writes the link of a session that reported in from the tab
	// of tabLabel before the log had it.
	LinkEarlyReport func(tabLabel string) error
	// Taken reports whether a unit that has not landed works on the bead of the
	// project.
	Taken func(project, bead string) bool
}

// Look runs f with the state locked, and gives it back.
type Look func(f func(Held))

// Round takes the scheduler's rounds. It is made once, with each exported field
// set, and is not copied after a round, as it remembers what its steps did. No
// step calls Rex or bd in a look. Whoever hands in bd and Rex has docket wait for
// them before it exits, as every bd run is ended (dk-8g7) and a step Rex has
// begun is finished (dk-feh).
type Round struct {
	Typist Typist
	Look   Look
	// Limited returns a context that ends the runs of Rex of one step.
	Limited func(ctx context.Context, step string) (context.Context, context.CancelFunc)
	// RefuseStep fails once docket is stopping, as no step with Rex begins then.
	RefuseStep func() error
	// Hold is nil when nothing holds back a nudge into the tab of tabLabel, the
	// session's, and ErrHeld when something does. It is not called in a look.
	Hold func(session, tabLabel string) error
	// RexText words an error of Rex.
	RexText func(error) string
	// RexReason is why Rex refused, without what docket was doing.
	RexReason func(error) string
	Stderr    io.Writer
	// Tabs returns the ids of the tabs Rex has open.
	Tabs func(ctx context.Context) ([]string, error)
	// NoSession reports whether an error of Tabs says that there is no Rex
	// session to list them from.
	NoSession func(error) bool
	// StartLock lets one start run at a time. It is taken before the state's lock,
	// and before Limited, so that a start ahead does not use the limit up.
	StartLock sync.Locker
	// LabelledTabs returns, by label, the tabs Rex has open.
	LabelledTabs func(ctx context.Context) (map[string]string, error)
	// Start is the start of the tab of the run of the bead, the tab itself not
	// yet known.
	Start func(b Bead) logline.Started
	// Open opens the tab of start and returns start with its tab. A tab open
	// under the tab label earlier is taken in place of a new one; a run has none.
	Open func(ctx context.Context, start logline.Started, earlier string) (logline.Started, error)
	// Load begins the load of the environment of dir, a run's folder, for the tab
	// label of its tab, unless one is held for it, and reports whether that one
	// has ended, and then what it failed with. It does not wait. A round is to be
	// asked for, with Run, when a load it began ends.
	Load func(ctx context.Context, tabLabel, dir string) (ended bool, err error)
	// Forget drops the load held for tabLabel.
	Forget func(tabLabel string)
	// MarkOpening records that the start of the tab of tabLabel is running,
	// until the returned func is called. Neither is called in a look.
	MarkOpening func(tabLabel string) (done func())
	// UnsetSlots is how many runs the scheduler has unfinished at once while the
	// owner has set no number.
	UnsetSlots int
	// Cores is how many cores the machine has: a higher number set by the owner
	// counts as this one.
	Cores int
	// Stopping is the error of RefuseStep and of Rex once docket is stopping.
	Stopping error
	// Observe writes down what the units now show.
	Observe func(ctx context.Context)
	// Beads returns the beads a session can be started on, in the order of Sort,
	// and the names of the projects it cannot read, which it also says on stderr.
	// incomplete says why beads may lack whole projects: ErrLookingUp while
	// docket may yet learn which are theirs, else why it could read none.
	Beads func(ctx context.Context) (beads []Bead, unreadable []string, incomplete error)

	// idleFlags holds, by bead, since when each run flagged as idle after its
	// nudge has stood so. It is written and read with the state locked.
	idleFlags map[string]time.Time
	// candidates holds those the last round found, nil until one has read the
	// beads and after one with the scheduler off. It is written and read with the
	// state locked.
	candidates []Bead
	// holdup is what the last round found to keep the free slots empty, nil
	// until one has and after one with the scheduler off or ErrLookingUp. It is written and read
	// with the state locked.
	holdup *Holdup
	// heldNudges holds, by tab label, the block a nudge was pasted into and not
	// submitted in, which covers a scheduler.pasted line that could not be
	// logged, and unloggedNudges each tab label typed into whose
	// scheduler.nudged line could not be. Only the scheduler's loop touches them.
	heldNudges     map[string]string
	unloggedNudges map[string]bool
	// loading holds, by tab label, each run whose load was begun and not yet
	// acted on, failedLoads, by tab label, each run whose last load failed, and
	// failedOpens when the tab of a run last could not be opened after its load
	// was waited for. Only the scheduler's loop touches them, but loading, which
	// the board counts: it is written with the state locked, and read so outside
	// the loop.
	loading     map[string]Bead
	failedLoads map[string]failedLoad
	failedOpens map[string]failedOpen
	// loadingNext is the first candidate that loads, nil when none does. It is
	// written and read with the state locked.
	loadingNext *Bead
	// tries holds what Tries gives.
	tries triesKept
}

// Run logs what the units now show, flags the runs that stayed idle after their
// nudge, ends the runs that failed or lost their tab and nudges the idle ones,
// all as of now. Then, with the scheduler on, it reads the beads, logs the story
// runs whose stories are written, logs the runs whose tabs are open with
// their start not fully logged, and starts the candidates in the free slots. It
// does no more than the first two of these when it cannot check the tabs of the
// runs.
//
// A run whose load failed is started after those whose load has not, the one
// that failed longest ago first, and is not tried again until a delay is over,
// which doubles with each failure from retryDelay up to maxRetryDelay. A run
// whose load was waited for and whose tab then could not be opened is not tried
// again for retryDelay. The order is for these reasons. Ended runs free their slots before any start.
// Tabs that are open already are written down before any start, so that no run is
// opened twice, and once more after a start that failed. No further start is made
// when that cannot be done, or when Rex did not answer a start in time.
func (rd *Round) Run(ctx context.Context, now time.Time) {
	rd.run(ctx, now, false)
}

// RunAsked is Run for something the owner did to the scheduler. It tries failed
// loads again at once, their delays not over.
func (rd *Round) RunAsked(ctx context.Context, now time.Time) {
	rd.run(ctx, now, true)
}

// run is Run, waiting out no delay of a failed load when asked.
func (rd *Round) run(ctx context.Context, now time.Time, asked bool) {
	rd.Observe(ctx)
	// Before Rex is asked anything, so that its failures do not stop the flags.
	rd.raiseIdleFlags(now)
	if err := rd.endRuns(ctx); err != nil {
		if ctx.Err() == nil && !errors.Is(err, rd.Stopping) {
			errout.Printf(rd.Stderr, "scheduler cannot check the tabs of its runs: %s\n", errout.OneLine(rd.RexText(err)))
			rd.keepHoldup(&Holdup{Failed: rd.RexText(err)})
		}
		return
	}
	rd.nudgeStalledRuns(ctx, now)
	if !rd.on() {
		rd.keepCandidates(nil)
		// A failed one no longer holds a slot, and is kept as one found with the
		// scheduler on, for when it is switched on again.
		rd.takeFailedLoads(ctx, now)
		for _, key := range rd.endedLoads(ctx) {
			rd.dropLoad(key)
		}
		rd.keepLoadingNext(nil)
		return
	}
	beads, unreadable, incomplete := rd.Beads(ctx)
	// A read the server's Close ended says nothing about the beads.
	if ctx.Err() != nil {
		return
	}
	rd.finishStoryRuns(beads)
	// Before the order, which puts a failed load last.
	rd.takeFailedLoads(ctx, now)
	// Asked once, of all the beads: the starts and the line that names the bead
	// held back take what is left of it.
	candidates := rd.failedLast(Candidates(beads))
	rd.keepCandidates(candidates)
	// A start past a tab that cannot be looked for could open its run twice.
	if err := rd.logOpenedRunsOrReport(ctx, beads, candidates); err != nil {
		// A stopping docket has not failed to look.
		if !errors.Is(err, rd.Stopping) {
			rd.keepHoldup(&Holdup{Failed: rd.RexText(err)})
		}
		return
	}
	refused := rd.startRuns(ctx, beads, candidates, now, asked)
	rd.addEarlierRefusals(refused, candidates, now)
	rd.keepHoldup(rd.holdupOf(beads, unreadable, refused, incomplete))
}

// raiseIdleFlags flags, as of now, each run that stayed idle after its nudge,
// and drops the other flags. It takes a look.
func (rd *Round) raiseIdleFlags(now time.Time) {
	rd.Look(func(held Held) {
		rd.idleFlags = Flags(held.Runs.Stalled(held.Unit), now)
	})
}

// ShownRuns is the runs as the board shows them, each with its raised flag while
// what raised it still holds. The caller is in a look, which gave it held.
func (rd *Round) ShownRuns(held Held) []Run {
	runs := held.Runs.List()
	if len(rd.idleFlags) == 0 {
		return runs
	}
	return Shown(runs, rd.idleFlags, held.Runs.Stalled(held.Unit))
}

// keepCandidates remembers the candidates for ShownNext. It takes a look.
func (rd *Round) keepCandidates(candidates []Bead) {
	rd.Look(func(Held) { rd.candidates = candidates })
}

// ShownNext is the bead that starts at the next free slot, as the board shows it:
// of the candidates the last round found, the first that still can start. There
// is none with the scheduler off. The caller is in a look, which gave it held.
func (rd *Round) ShownNext(held Held) (Bead, bool) {
	if !held.Runs.On() {
		return Bead{}, false
	}
	if rd.loadingNext != nil && !held.Runs.startedBefore(*rd.loadingNext) {
		return *rd.loadingNext, true
	}
	return held.Runs.Upcoming(rd.candidates, rd.slots(held), held.Taken)
}

// ShownSlots is the number of slots as the board shows it: the number the
// rounds go by. The caller is in a look, which gave it held.
func (rd *Round) ShownSlots(held Held) int {
	return rd.slots(held)
}

// slots is Runs.Slots with UnsetSlots and Cores. The caller is in a look, which
// gave it held.
func (rd *Round) slots(held Held) int {
	return held.Runs.Slots(rd.UnsetSlots, rd.Cores)
}

// nudgeStalledRuns nudges each run due for it at now.
func (rd *Round) nudgeStalledRuns(ctx context.Context, now time.Time) {
	for _, r := range rd.dueNudges(now) {
		// A nudge that could not be logged was typed all the same.
		if !rd.unloggedNudges[r.TabLabel] {
			rd.nudge(ctx, now, r)
		}
	}
}

// dueNudges returns the stalled runs due for their nudge at now. It takes a look.
func (rd *Round) dueNudges(now time.Time) []StalledRun {
	var due []StalledRun
	rd.Look(func(held Held) {
		due = slices.DeleteFunc(held.Runs.Stalled(held.Unit), func(r StalledRun) bool { return !r.NudgeDue(now) })
	})
	return due
}

// nudge types the nudge of the run and logs what came of it. A failure to type
// is written to stderr, and the next pass tries again.
func (rd *Round) nudge(ctx context.Context, now time.Time, r StalledRun) {
	ctx, cancel := rd.Limited(ctx, "a nudge")
	defer cancel()
	if err := rd.RefuseStep(); err != nil {
		return
	}
	var err error
	if block := cmp.Or(r.Block, rd.heldNudges[r.TabLabel]); block != "" {
		err = rd.enterNudge(ctx, now, r, block)
	} else {
		err = rd.typeNudge(ctx, now, r)
	}
	switch {
	case err == nil:
		rd.recordNudge(r)
	case !errors.Is(err, ErrHeld):
		errout.Printf(rd.Stderr, "scheduler cannot type into %s: %s\n", errout.OneLine(r.TabLabel), errout.OneLine(rd.RexText(err)))
	}
}

// enterNudge presses Enter in the block the nudge of the run was pasted into,
// unless the nudge is no longer to be made.
func (rd *Round) enterNudge(ctx context.Context, now time.Time, r StalledRun, block string) error {
	if err := rd.nudgeStillDue(now, r); err != nil {
		return err
	}
	return rd.Typist.PressEnter(ctx, block)
}

// typeNudge types the nudge into the tab of the run, unless it is no longer to
// be made before it is pasted, or is held back before Enter. A text it pasted and
// did not submit, held back or with Enter refused by rex, is logged.
func (rd *Round) typeNudge(ctx context.Context, now time.Time, r StalledRun) error {
	block, err := rd.Typist.FocusedBlock(ctx, r.Tab)
	if err != nil {
		return err
	}
	if err := rd.nudgeStillDue(now, r); err != nil {
		return err
	}
	// Once pasted, the text itself can be why the run is no longer idle.
	pasted, err := rd.Typist.TypeUnlessHeld(ctx, block, NudgeText, func() error { return rd.Hold(r.Session, r.TabLabel) })
	if pasted && err != nil {
		rd.recordPastedNudge(r, block)
	}
	return err
}

// nudgeStillDue is Hold, and ErrHeld too when the run is no longer due for its
// nudge at now. It takes a look after Hold.
func (rd *Round) nudgeStillDue(now time.Time, r StalledRun) error {
	if err := rd.Hold(r.Session, r.TabLabel); err != nil {
		return err
	}
	due := func(idle StalledRun) bool { return idle.TabLabel == r.TabLabel && idle.NudgeDue(now) }
	var still bool
	rd.Look(func(held Held) { still = slices.ContainsFunc(held.Runs.Stalled(held.Unit), due) })
	if !still {
		return ErrHeld
	}
	return nil
}

// recordPastedNudge logs that the nudge of the run sits in the block,
// pasted and not submitted, and remembers the block in case the line cannot be
// written.
func (rd *Round) recordPastedNudge(r StalledRun, block string) {
	if rd.heldNudges == nil {
		rd.heldNudges = map[string]string{}
	}
	rd.heldNudges[r.TabLabel] = block
	err := rd.recordBegun(logline.ActionSchedulerPasted,
		logline.SchedulerPasted{Bead: r.Bead, Block: block, Text: NudgeText})
	if err != nil {
		errout.Printf(rd.Stderr, "scheduler cannot log the text pasted into block %s for %s: %v\n",
			errout.OneLine(block), errout.OneLine(r.Bead), err)
	}
}

// recordNudge logs that the run was nudged. A run whose line cannot be written
// is not typed into again.
func (rd *Round) recordNudge(r StalledRun) {
	delete(rd.heldNudges, r.TabLabel)
	err := rd.recordBegun(logline.ActionSchedulerNudged,
		logline.SchedulerNudged{Bead: r.Bead, TabLabel: r.TabLabel})
	if err != nil {
		if rd.unloggedNudges == nil {
			rd.unloggedNudges = map[string]bool{}
		}
		rd.unloggedNudges[r.TabLabel] = true
		errout.Printf(rd.Stderr, "scheduler cannot log the nudge of %s, and does not type it again: %v\n", errout.OneLine(r.Bead), err)
	}
}

// recordBegun records a line of the scheduler, of a step that has begun. It takes
// a look.
func (rd *Round) recordBegun(kind string, data any) (err error) {
	rd.Look(func(held Held) { err = held.RecordBegun(Session, kind, data) })
	return err
}
