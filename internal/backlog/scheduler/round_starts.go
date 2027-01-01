// The runs of open tabs written down, and the starts in the free slots.

package scheduler

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"docket/internal/errout"
	"docket/internal/logline"
)

// The delay before a failed load is tried again, after the first failure and at
// most. A run whose tab could not be opened after its load was waited for waits
// out the first of them.
const (
	retryDelay    = 30 * time.Second
	maxRetryDelay = 15 * time.Minute
)

// failedLoad is a load that failed at, how long from then it is not tried
// again, and why it failed.
type failedLoad struct {
	at    time.Time
	delay time.Duration
	why   string
}

// failedOpen is a tab that could not be opened at, and why.
type failedOpen struct {
	at  time.Time
	why string
}

// errMayNotStart is why startRun opened no tab: the scheduler is off or no slot
// is free.
var errMayNotStart = errors.New("the run may not start")

// startRuns starts runs of the candidates, in their order, until no slot is
// free, and writes to stderr each that cannot start. A run whose environment is
// still loading takes a slot, and its tab is opened in the round that finds it
// loaded. A load that ends for a run that may not start by then is dropped.
// Once a candidate has found no slot free, those behind it are passed over with
// it, but for one whose load holds a slot: a slot that a finished run frees, or
// a higher number adds, during the walk waits for the next round. A start that
// fails can leave its tab open, so the runs of open tabs are logged again, of
// all the beads, before the next candidate: an open tab takes its slot, and a
// start that opened none leaves it free, for the first candidate passed over in
// the same round. No further run is started when that cannot be done, nor after
// a start Rex did not answer in time: Rex may still open its tab. It returns why
// each start that was refused was.
func (rd *Round) startRuns(ctx context.Context, beads, candidates []Bead, now time.Time, asked bool) (refused map[beadKey]string) {
	refused = map[beadKey]string{}
	defer rd.keepLoadingNext(candidates)
	// Only these are dropped when not opened: one that ends from here on asks for
	// a round of its own.
	loaded := rd.endedLoads(ctx)
	rest := candidates
	// The candidates that found no slot, in their order.
	var passedOver []Bead
	for {
		next, later, ok := rd.startable(rest)
		if !ok {
			break
		}
		rest = later
		start := rd.Start(next)
		if _, loading := rd.loading[start.TabLabel]; len(passedOver) > 0 && !loading {
			passedOver = append(passedOver, next)
			continue
		}
		if !rd.mayStart(ctx, start.TabLabel) {
			passedOver = append(passedOver, next)
			continue
		}
		if !rd.readyToOpen(ctx, next, start, now, asked) {
			continue
		}
		err := rd.startRun(ctx, next, start)
		_, waited := rd.loading[start.TabLabel]
		rd.dropLoad(start.TabLabel)
		if errors.Is(err, rd.Stopping) {
			return refused
		}
		if errors.Is(err, errMayNotStart) {
			passedOver = append(passedOver, next)
			continue
		}
		if err == nil {
			continue
		}
		why := rd.RexReason(err)
		if waited {
			rd.failOpen(start.TabLabel, failedOpen{at: now, why: why})
		}
		refused[beadKey{next.Project, next.Bead.ID}] = why
		rd.keepRefusal(beadKey{next.Project, next.Bead.ID}, why)
		rd.reportStartFailure(next, err)
		// The slot this start leaves, if it opened no tab, is for the first passed
		// over. None of them has been tried, so no start is refused twice.
		rest, passedOver = append(passedOver, rest...), nil
		if rd.logOpenedRunsOrReport(ctx, beads, rest) != nil || errors.Is(err, context.DeadlineExceeded) {
			return refused
		}
	}
	for _, key := range loaded {
		if _, held := rd.loading[key]; held {
			rd.dropLoad(key)
		}
	}
	return refused
}

// readyToOpen reports whether the tab of the run of b, which start is the start
// of, can be opened now, the caller having found a slot free for it: its
// environment has loaded. It begins the load when none is held, but of a run
// that waits out a delay at now only when asked.
func (rd *Round) readyToOpen(ctx context.Context, b Bead, start logline.Started, now time.Time, asked bool) bool {
	key := start.TabLabel
	_, loading := rd.loading[key]
	if !loading && !asked && rd.delayed(key, now) {
		return false
	}
	ended, err := rd.Load(ctx, key, start.Dir)
	switch {
	case !ended:
		rd.holdLoad(key, b)
		return false
	case err != nil:
		rd.failLoad(b, key, now, err)
		return false
	}
	delete(rd.failedLoads, key)
	return true
}

// holdLoad holds the load of the run of b, of the tab label key. It takes a
// look, as the board counts the loads.
func (rd *Round) holdLoad(key string, b Bead) {
	rd.Look(func(Held) {
		if rd.loading == nil {
			rd.loading = map[string]Bead{}
		}
		rd.loading[key] = b
		rd.keepLoads()
	})
}

// delayed reports whether a delay keeps the run of the tab label key from
// starting at now, after a load of it that failed or a tab that could not be
// opened.
func (rd *Round) delayed(key string, now time.Time) bool {
	failed := rd.failedLoads[key]
	return now.Before(failed.at.Add(failed.delay)) || now.Before(rd.failedOpens[key].at.Add(retryDelay))
}

// failOpen keeps that the tab of key, whose load was waited for, could not be
// opened. Else the round that another load's end asks for would load its
// run again at once, and two such runs would load each other again without
// pause.
func (rd *Round) failOpen(key string, failed failedOpen) {
	if rd.failedOpens == nil {
		rd.failedOpens = map[string]failedOpen{}
	}
	rd.failedOpens[key] = failed
}

// addEarlierRefusals adds to refused why each of candidates that an earlier try
// still holds back was refused: its last load failed, or its tab could not be
// opened and it waits out retryDelay at now.
func (rd *Round) addEarlierRefusals(refused map[beadKey]string, candidates []Bead, now time.Time) {
	for _, b := range candidates {
		key, bead := rd.Start(b).TabLabel, beadKey{b.Project, b.Bead.ID}
		if failed, ok := rd.failedLoads[key]; ok {
			refused[bead] = failed.why
		}
		if failed := rd.failedOpens[key]; now.Before(failed.at.Add(retryDelay)) {
			refused[bead] = failed.why
		}
	}
}

// failLoad reports that the run of b cannot start as its load failed with err,
// found at now, unless docket's stop ended it, and drops the load.
func (rd *Round) failLoad(b Bead, key string, now time.Time, err error) {
	rd.dropLoad(key)
	if errors.Is(err, rd.Stopping) {
		return
	}
	if rd.failedLoads == nil {
		rd.failedLoads = map[string]failedLoad{}
	}
	delay := max(retryDelay, min(2*rd.failedLoads[key].delay, maxRetryDelay))
	rd.failedLoads[key] = failedLoad{at: now, delay: delay, why: rd.RexReason(err)}
	rd.keepRefusal(beadKey{b.Project, b.Bead.ID}, rd.failedLoads[key].why)
	rd.reportStartFailure(b, err)
}

// dropLoad forgets the load held for the tab label key, if there is one. It
// takes a look.
func (rd *Round) dropLoad(key string) {
	rd.Look(func(Held) {
		delete(rd.loading, key)
		rd.keepLoads()
	})
	rd.Forget(key)
}

// takeFailedLoads reports each load that has failed since it was begun.
func (rd *Round) takeFailedLoads(ctx context.Context, now time.Time) {
	for _, key := range slices.Sorted(maps.Keys(rd.loading)) {
		b := rd.loading[key]
		if ended, err := rd.Load(ctx, key, rd.Start(b).Dir); ended && err != nil {
			rd.failLoad(b, key, now, err)
		}
	}
}

// endedLoads returns the tab labels of the loads under way that have ended with
// nothing failing. A failed one is left for takeFailedLoads to report.
func (rd *Round) endedLoads(ctx context.Context) []string {
	var ended []string
	for _, key := range slices.Sorted(maps.Keys(rd.loading)) {
		if done, err := rd.Load(ctx, key, rd.Start(rd.loading[key]).Dir); done && err == nil {
			ended = append(ended, key)
			delete(rd.failedLoads, key)
		}
	}
	return ended
}

// failedLast returns candidates with those whose last load failed after the
// others, which keep their order, the one that failed longest ago first.
func (rd *Round) failedLast(candidates []Bead) []Bead {
	// The zero time of a run with no failure is before every failure.
	failedAt := func(b Bead) time.Time { return rd.failedLoads[rd.Start(b).TabLabel].at }
	ordered := slices.Clone(candidates)
	slices.SortStableFunc(ordered, func(a, b Bead) int { return failedAt(a).Compare(failedAt(b)) })
	return ordered
}

// keepLoadingNext remembers for ShownNext the first of candidates that loads. It
// takes a look.
func (rd *Round) keepLoadingNext(candidates []Bead) {
	var next *Bead
	for _, b := range candidates {
		if _, loading := rd.loading[rd.Start(b).TabLabel]; loading {
			next = &b
			break
		}
	}
	rd.Look(func(Held) { rd.loadingNext = next })
}

// startable returns the first of candidates the scheduler may still start, slots
// aside, and the candidates after it. It takes a look.
func (rd *Round) startable(candidates []Bead) (next Bead, later []Bead, ok bool) {
	rd.Look(func(held Held) { next, later, ok = held.Runs.firstToStart(candidates, held.Taken) })
	return next, later, ok
}

// logOpenedRunsOrReport is logOpenedRuns of beads. A failure is written to stderr, naming the one of candidates it
// holds back, unless the server is stopping or ctx has ended.
func (rd *Round) logOpenedRunsOrReport(ctx context.Context, beads, candidates []Bead) error {
	err := rd.logOpenedRuns(ctx, beads)
	if err != nil && ctx.Err() == nil && !errors.Is(err, rd.Stopping) {
		rd.reportOpenedRunsFailure(err, candidates)
	}
	return err
}

// reportOpenedRunsFailure writes to stderr why logOpenedRuns failed. Tabs that
// cannot be listed hold back the start of the next bead, so the line names it
// when a slot is free for one.
func (rd *Round) reportOpenedRunsFailure(err error, candidates []Bead) {
	if _, unlisted := errors.AsType[*tabListError](err); unlisted {
		if next, _, ok := rd.nextCandidate(candidates); ok {
			rd.reportStartFailure(next, err)
			return
		}
	}
	errout.Printf(rd.Stderr, "scheduler cannot log the runs of open tabs: %s\n", errout.OneLine(rd.RexText(err)))
}

// reportStartFailure writes to stderr why the run of the bead cannot start.
func (rd *Round) reportStartFailure(b Bead, err error) {
	errout.Printf(rd.Stderr, "scheduler cannot start %s: %s\n", errout.OneLine(b.Bead.ID), errout.OneLine(rd.RexText(err)))
}

// tabListError is a failure to list the tabs Rex has open.
type tabListError struct{ cause error }

func (e *tabListError) Error() string { return e.cause.Error() }
func (e *tabListError) Unwrap() error { return e.cause }

// on is Runs.On. It takes a look.
func (rd *Round) on() (on bool) {
	rd.Look(func(held Held) { on = held.Runs.On() })
	return on
}

// mayStart reports whether the scheduler is on and has a slot free for the run
// of the tab label key, of which each other run that loads takes one. Of two
// that have loaded neither takes one from the other, so that the first in order
// gets the slot. It takes a look.
func (rd *Round) mayStart(ctx context.Context, key string) (may bool) {
	loaded := rd.endedLoads(ctx)
	others := 0
	for other := range rd.loading {
		if other != key && (!slices.Contains(loaded, key) || !slices.Contains(loaded, other)) {
			others++
		}
	}
	rd.Look(func(held Held) { may = held.Runs.On() && held.Runs.hasFreeSlot(rd.slots(held)-others) })
	return may
}

// nextCandidate is Runs.Next with the slots no load takes and the units that
// work. It takes a look.
func (rd *Round) nextCandidate(candidates []Bead) (next Bead, later []Bead, ok bool) {
	rd.Look(func(held Held) {
		next, later, ok = held.Runs.Next(candidates, rd.slots(held)-len(rd.loading), held.Taken)
	})
	return next, later, ok
}

// logOpenedRuns logs the missing lines of each run the scheduler has no start
// of although its tab was opened, as the log or Rex's tabs show. A tab of a run
// that writes stories is looked for only while the scheduler has started its
// bead for neither, and before that of the run that builds it, so that it is
// never logged after it.
// It asks Rex only for a tab the log does not have. It does nothing
// with the scheduler off, fails with a *tabListError when Rex cannot list its
// tabs, and with the error of RefuseStep once the server is stopping.
func (rd *Round) logOpenedRuns(ctx context.Context, beads []Bead) error {
	rd.StartLock.Lock()
	defer rd.StartLock.Unlock()
	if !rd.on() {
		return nil
	}
	unstarted := rd.unstarted(beads)
	if len(unstarted) == 0 {
		return nil
	}
	ctx, cancel := rd.Limited(ctx, "a look for open tabs")
	defer cancel()
	if err := rd.RefuseStep(); err != nil {
		return err
	}
	var unlogged []Bead
	var err error
	rd.Look(func(held Held) { unlogged, err = rd.logRunsOfLoggedTabs(held, unstarted) })
	if err != nil || len(unlogged) == 0 {
		return err
	}
	tabs, err := rd.LabelledTabs(ctx)
	if err != nil {
		return &tabListError{cause: err}
	}
	rd.Look(func(held Held) { err = rd.logRunsOfTabs(held, unlogged, tabs) })
	return err
}

// unstarted returns the runs the scheduler has no start of and could have
// opened a tab for: of each bead, that which writes its stories and then that
// which builds it, whatever its labels. It takes a look.
func (rd *Round) unstarted(beads []Bead) []Bead {
	var unstarted []Bead
	rd.Look(func(held Held) {
		for _, b := range beads {
			for _, forStories := range []bool{true, false} {
				b.ForStories = forStories
				if !held.Runs.startedBefore(b) {
					unstarted = append(unstarted, b)
				}
			}
		}
	})
	return unstarted
}

// logRunsOfLoggedTabs logs the start of the run of each bead whose tab the log
// has, and returns the other beads. The caller is in a look, which gave it held,
// and is between Limited and the call of its func.
func (rd *Round) logRunsOfLoggedTabs(held Held, beads []Bead) (unlogged []Bead, err error) {
	for _, b := range beads {
		started, logged := held.StartedTab(rd.Start(b).TabLabel)
		if !logged {
			unlogged = append(unlogged, b)
			continue
		}
		if err := rd.recordRun(held, started, b); err != nil {
			return nil, err
		}
	}
	return unlogged, nil
}

// logRunsOfTabs logs both lines of the run of each bead whose tab is open, as
// tabs, the ids of Rex's tabs by label, shows, and between them the link of a
// session that has already reported in from it. The caller is in a look, which
// gave it held, and is between Limited and the call of its func.
func (rd *Round) logRunsOfTabs(held Held, beads []Bead, tabs map[string]string) error {
	for _, b := range beads {
		started := rd.Start(b)
		tab, open := tabs[started.TabLabel]
		// The log's tab of the build may have been logged since.
		if !open || held.Runs.startedBefore(b) {
			continue
		}
		started.Tab = tab
		if err := held.RecordBegun(Session, logline.ActionStarted, started); err != nil {
			return err
		}
		// Before the run's line, so that it carries the session.
		if err := held.LinkEarlyReport(started.TabLabel); err != nil {
			return err
		}
		if err := rd.recordRun(held, started, b); err != nil {
			return err
		}
	}
	return nil
}

// startRun opens the tab of a run of the bead and logs its start, unless the
// scheduler is off or no slot is free by the time its turn comes, when it fails
// with errMayNotStart. The caller has found that Rex has no tab for the run. It
// fails with the error of RefuseStep once the server is stopping.
func (rd *Round) startRun(ctx context.Context, b Bead, start logline.Started) error {
	rd.StartLock.Lock()
	defer rd.StartLock.Unlock()
	if !rd.mayStart(ctx, start.TabLabel) {
		return errMayNotStart
	}
	ctx, cancel := rd.Limited(ctx, "a start")
	defer cancel()
	if err := rd.RefuseStep(); err != nil {
		return err
	}
	// Deferred before the look, so that it runs once the lines are logged.
	defer rd.MarkOpening(start.TabLabel)()
	started, err := rd.Open(ctx, start, "")
	if err != nil {
		return err
	}
	rd.Look(func(held Held) { err = rd.recordTabAndRun(held, started, b) })
	return err
}

// recordTabAndRun logs the two lines of a run whose tab is open. The caller is
// in a look, which gave it held, and is between Limited and the call of its func.
func (rd *Round) recordTabAndRun(held Held, started logline.Started, b Bead) error {
	if err := held.RecordBegun(Session, logline.ActionStarted, started); err != nil {
		return err
	}
	return rd.recordRun(held, started, b)
}

// recordRun logs the start of the run of the bead in the started tab, with the
// session that has reported in from it by now. The caller is in a look, which
// gave it held, and is between Limited and the call of its func. A refusal of
// the bead says nothing once its run is written down.
func (rd *Round) recordRun(held Held, started logline.Started, b Bead) error {
	line := logline.SchedulerStarted{Bead: b.Bead.ID, Title: b.Bead.Title, Project: b.Project,
		TabLabel: started.TabLabel, Tab: started.Tab, Session: held.LinkedFrom(started.TabLabel)}
	if b.ForStories {
		line.For = logline.ForStories
	}
	if err := held.RecordBegun(Session, logline.ActionSchedulerStarted, line); err != nil {
		return err
	}
	rd.dropRefusal(beadKey{b.Project, b.Bead.ID})
	return nil
}
