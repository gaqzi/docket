package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"time"

	"docket/internal/backlog"
	"docket/internal/backlog/scheduler"
	"docket/internal/errout"
	"docket/internal/logline"
	"docket/internal/project"
	"docket/internal/request"
	"docket/internal/rex"
)

// passInterval is how often the scheduler passes when no passes are given.
const passInterval = 30 * time.Second

// postScheduler switches the scheduler on or off. Switching it on asks for a
// pass, which it does not wait for.
func (s *server) postScheduler(w http.ResponseWriter, r *http.Request) {
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	var req struct {
		On bool `json:"on"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, request.MaxBody)).Decode(&req); err != nil {
		request.RefuseBody(w, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, mark.Change) {
		return
	}
	s.applyChange(w, page, logline.ActionSchedulerSwitched, logline.SchedulerSwitched{Mark: mark, On: req.On})
	if s.board.Scheduler.On() {
		s.askForPass()
	}
}

// askForPass has the scheduler's loop pass soon. It never waits.
func (s *server) askForPass() {
	select {
	case s.kick <- struct{}{}:
	default:
		// A pass is already asked for.
	}
}

// schedule runs the scheduler's passes, one at a time, until ctx ends.
func (s *server) schedule(ctx context.Context) {
	passes := s.passes
	if passes == nil {
		ticker := time.NewTicker(passInterval)
		defer ticker.Stop()
		passes = ticker.C
	}
	for {
		var now time.Time
		select {
		case <-ctx.Done():
			return
		case now = <-passes:
		case <-s.kick:
			now = s.clock.Now()
		}
		s.pass(ctx, now)
	}
}

// pass logs what the units now show, flags the runs that stayed idle after their
// nudge, ends the runs that failed or lost their tab and nudges the idle ones,
// all as of now. Then, with the scheduler on, it logs the runs whose tabs are open with
// their start not fully logged, and starts ready beads in the free slots. It
// does no more than the first two of these when it cannot check the tabs of the
// runs.
func (s *server) pass(ctx context.Context, now time.Time) {
	s.observeUnits(ctx)
	// Before rex is asked anything, so that its failures do not stop the flags.
	s.round.RaiseIdleFlags(now)
	if err := s.endRuns(ctx); err != nil {
		if ctx.Err() == nil && !errors.Is(err, errStopping) {
			errout.Printf(s.stderr, "scheduler cannot check the tabs of its runs: %s\n", errout.OneLine(rex.Text(err)))
		}
		return
	}
	s.round.NudgeStuckRuns(ctx, now)
	if !s.schedulerOn() {
		return
	}
	beads := s.readProjectBeads(ctx)
	// A read the server's Close ended says nothing about the beads.
	if ctx.Err() != nil {
		return
	}
	// A start past a tab that cannot be looked for could open its run twice.
	if !s.logOpenedRunsOrReport(ctx, beads, beads) {
		return
	}
	s.startRuns(ctx, beads)
}

// roundHeld is what docket holds for the scheduler's round. The caller holds
// s.mu.
func (s *server) roundHeld() scheduler.Held {
	return scheduler.Held{
		Runs: s.board.Scheduler,
		Unit: s.liveUnit,
		RecordBegun: func(session, kind string, data any) error {
			_, err := s.recordStep(session, kind, data)
			return err
		},
	}
}

// roundLook is the scheduler.Look of the server. It takes mu.
func (s *server) roundLook(f func(scheduler.Held)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(s.roundHeld())
}

// startRuns starts runs of the candidates among beads, in their order, until no
// slot is free, and writes to stderr each that cannot start. A start that fails
// can leave its tab open, so the runs of open tabs are logged again before the
// next candidate: an open tab takes its slot, and a start that opened none
// leaves it free. No further run is started when that cannot be done, nor after
// a start rex did not answer in time: rex may still open its tab.
func (s *server) startRuns(ctx context.Context, beads []scheduler.Bead) {
	candidates := scheduler.Candidates(beads)
	for {
		next, later, ok := s.nextCandidate(candidates)
		if !ok {
			return
		}
		candidates = later
		err := s.startRun(ctx, next)
		if errors.Is(err, errStopping) {
			return
		}
		if err == nil {
			continue
		}
		s.reportStartFailure(next, err)
		if !s.logOpenedRunsOrReport(ctx, beads, later) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
	}
}

// logOpenedRunsOrReport is logOpenedRuns of beads, and reports whether it
// succeeded. A failure is written to stderr, naming the bead of waiting it holds
// back, unless the server is stopping or ctx has ended.
func (s *server) logOpenedRunsOrReport(ctx context.Context, beads, waiting []scheduler.Bead) bool {
	err := s.logOpenedRuns(ctx, beads)
	if err != nil && ctx.Err() == nil && !errors.Is(err, errStopping) {
		s.reportOpenedRunsFailure(err, waiting)
	}
	return err == nil
}

// reportOpenedRunsFailure writes to stderr why logOpenedRuns failed. Tabs that
// cannot be listed hold back the start of the next bead, so the line names it
// when a slot is free for one.
func (s *server) reportOpenedRunsFailure(err error, beads []scheduler.Bead) {
	if _, unlisted := errors.AsType[*tabListError](err); unlisted {
		if next, _, ok := s.nextCandidate(scheduler.Candidates(beads)); ok {
			s.reportStartFailure(next, err)
			return
		}
	}
	errout.Printf(s.stderr, "scheduler cannot log the runs of open tabs: %s\n", errout.OneLine(rex.Text(err)))
}

// reportStartFailure writes to stderr why the run of the bead cannot start.
func (s *server) reportStartFailure(b scheduler.Bead, err error) {
	errout.Printf(s.stderr, "scheduler cannot start %s: %s\n", errout.OneLine(b.Bead.ID), errout.OneLine(rex.Text(err)))
}

// tabListError is a failure to list the tabs rex has open.
type tabListError struct{ cause error }

func (e *tabListError) Error() string { return e.cause.Error() }
func (e *tabListError) Unwrap() error { return e.cause }

// observeUnits scans the units, logs their statuses and takes in the projects
// docket knows, as a board request does.
func (s *server) observeUnits(ctx context.Context) {
	for _, report := range s.scanForPass(ctx) {
		// Written after the lock is released so a slow stderr cannot hold it.
		errout.Printf(s.stderr, "%s", report)
	}
}

// scanForPass is observeUnits but for writing the stderr lines the scan owes,
// which it returns. It takes mu.
func (s *server) scanForPass(ctx context.Context) (reports []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sessionsDir != "" {
		reports = s.rescanUnits()
	}
	s.refreshProjects(ctx)
	return reports
}

// schedulerOn is scheduler.Runs.On. It takes mu.
func (s *server) schedulerOn() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.Scheduler.On()
}

// endRuns logs the end of each unfinished run that has failed or whose tab rex no
// longer lists. It asks rex only while a run is unfinished. It ends none when rex
// cannot list its windows, and fails with errStopping once the server is
// stopping.
func (s *server) endRuns(ctx context.Context) error {
	// Held so that no tab of a successor is logged between the listing and the
	// decision.
	s.startMu.Lock()
	defer s.startMu.Unlock()
	if !s.hasUnfinishedRun() {
		return nil
	}
	ctx, cancel := s.rex.Limited(ctx, "a check of the tabs of runs")
	defer cancel()
	if err := s.refuseStep(); err != nil {
		return err
	}
	windows, err := s.rex.Windows(ctx)
	// Without the session there is none of its windows.
	if err != nil && !rex.NotFound(err) {
		return err
	}
	return s.logEndedRuns(windows)
}

// hasUnfinishedRun is scheduler.Runs.HasUnfinished. It takes mu.
func (s *server) hasUnfinishedRun() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.Scheduler.HasUnfinished()
}

// logEndedRuns logs the end of each unfinished run that has ended, given the
// windows rex lists. It takes mu. The caller is between rex.Limited and the call
// of its func.
func (s *server) logEndedRuns(windows []rex.Window) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.board.Scheduler.Unfinished() {
		open := func(window string) bool {
			return slices.ContainsFunc(windows, func(w rex.Window) bool { return w.ID == window })
		}
		why, ended := scheduler.Ended(r, open)
		if !ended {
			continue
		}
		if _, err := s.recordStep(scheduler.Session, logline.ActionSchedulerEnded, logline.SchedulerEnded{Epic: r.Epic, Why: why}); err != nil {
			return fmt.Errorf("log the end of the run of %s: %w", r.Epic, err)
		}
	}
	return nil
}

// readProjectBeads returns the beads of the known projects that a session can be
// started in, by priority, then bead id. A project whose prefix lookup failed or
// whose beads cannot be read gives none, and a bead whose id is not of its
// project's prefix is left out. Each is written to stderr, unless ctx has ended.
// A project whose prefix is still being looked up gives none silently.
func (s *server) readProjectBeads(ctx context.Context) []scheduler.Bead {
	shown, lookupFailures, _ := s.backlogProjects(ctx)
	prefixes := s.prefixes.ByProject()
	names := s.startableNames()
	var all []scheduler.Bead
	for _, dir := range shown {
		if !project.CanStart(dir, s.workspace, names) {
			continue
		}
		beads, reason := s.listMarkedBeads(ctx, dir, lookupFailures[dir])
		if reason != "" {
			if ctx.Err() == nil {
				errout.Printf(s.stderr, "scheduler cannot read the beads of %s: %s\n", errout.OneLine(dir), errout.OneLine(reason))
			}
			continue
		}
		own, others := project.SplitByPrefix(beads, prefixes[dir], func(b backlog.Bead) string { return b.ID })
		for _, b := range others {
			errout.Printf(s.stderr, "scheduler skips a bead of %s: its id %q is not of the project's prefix\n", errout.OneLine(dir), b.ID)
		}
		for _, b := range own {
			all = append(all, scheduler.Bead{Project: dir, Bead: b})
		}
	}
	scheduler.Sort(all)
	return all
}

// listMarkedBeads is listBeads, then markReadyBeads. It reads nothing and returns
// lookupFailure as the reason when the project's prefix lookup failed.
func (s *server) listMarkedBeads(ctx context.Context, project, lookupFailure string) (beads []backlog.Bead, reason string) {
	if lookupFailure != "" {
		return nil, lookupFailure
	}
	beads, _, reason = s.listBeads(ctx, project)
	if reason != "" {
		return nil, reason
	}
	return s.markReadyBeads(ctx, project, beads)
}

// nextCandidate is scheduler.Runs.Next with the server's slots and units. It
// takes mu.
func (s *server) nextCandidate(candidates []scheduler.Bead) (next scheduler.Bead, later []scheduler.Bead, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.board.Scheduler.Next(candidates, s.maxRuns, s.isTaken)
}

// isTaken reports whether the last scan found a unit of the bead in the project
// that has not landed. The caller holds s.mu.
func (s *server) isTaken(project, bead string) bool {
	for _, u := range s.units {
		if u.ProjectPath == project && u.Unit == bead && u.Standing != "landed" {
			return true
		}
	}
	return false
}

// logOpenedRuns logs the missing lines of each bead the scheduler has no start
// of although the tab of its run was opened, as the log or rex's windows show.
// It asks rex only for a bead whose tab the log does not have. It does nothing
// with the scheduler off, fails with a *tabListError when rex cannot list its
// windows, and with errStopping once the server is stopping.
func (s *server) logOpenedRuns(ctx context.Context, beads []scheduler.Bead) error {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	if !s.schedulerOn() {
		return nil
	}
	unscheduled := s.unscheduled(beads)
	if len(unscheduled) == 0 {
		return nil
	}
	ctx, cancel := s.rex.Limited(ctx, "a look for open tabs")
	defer cancel()
	if err := s.refuseStep(); err != nil {
		return err
	}
	unlogged, err := s.logRunsOfLoggedTabs(unscheduled)
	if err != nil || len(unlogged) == 0 {
		return err
	}
	windows, err := s.rex.LabelledWindows(ctx)
	if err != nil {
		return &tabListError{cause: err}
	}
	return s.logRunsOfWindows(unlogged, windows)
}

// unscheduled returns the beads the scheduler has no start of. It takes mu.
func (s *server) unscheduled(beads []scheduler.Bead) []scheduler.Bead {
	s.mu.Lock()
	defer s.mu.Unlock()
	var unscheduled []scheduler.Bead
	for _, b := range beads {
		if !s.board.Scheduler.Scheduled(b.Bead.ID) {
			unscheduled = append(unscheduled, b)
		}
	}
	return unscheduled
}

// logRunsOfLoggedTabs logs the start of the run of each bead whose tab the log
// has, and returns the other beads. It takes mu. The caller is between
// rex.Limited and the call of its func.
func (s *server) logRunsOfLoggedTabs(beads []scheduler.Bead) (unlogged []scheduler.Bead, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range beads {
		started, logged := s.board.Session.StartedTab(runToken(b.Project, b.Bead.ID))
		if !logged {
			unlogged = append(unlogged, b)
			continue
		}
		if err := s.recordRun(started, b); err != nil {
			return nil, err
		}
	}
	return unlogged, nil
}

// logRunsOfWindows logs both lines of the run of each bead that windows, by
// label, holds the tab of, and between them the link of a session that has
// already reported in from it. It takes mu. The caller is between rex.Limited and
// the call of its func.
func (s *server) logRunsOfWindows(beads []scheduler.Bead, windows map[string]string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range beads {
		started := s.runStart(b)
		window, open := windows[started.Token]
		if !open {
			continue
		}
		started.Window = window
		if _, err := s.recordStep(scheduler.Session, logline.ActionStarted, started); err != nil {
			return err
		}
		// Before the run's line, so that it carries the session.
		if err := s.linkEarlyReport(started.Token); err != nil {
			return err
		}
		if err := s.recordRun(started, b); err != nil {
			return err
		}
	}
	return nil
}

// startRun opens the tab of a run of the bead and logs its start, unless the
// scheduler is off by the time its turn comes. The caller has found that rex has
// no tab for the run. It fails with errStopping once the server is stopping.
func (s *server) startRun(ctx context.Context, b scheduler.Bead) error {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	if !s.schedulerOn() {
		return nil
	}
	ctx, cancel := s.rex.Limited(ctx, "a start")
	defer cancel()
	if err := s.refuseStep(); err != nil {
		return err
	}
	start := s.runStart(b)
	// Deferred before mu is taken, so that it runs once the lines are logged.
	defer s.markOpening(start.Token)()
	started, err := s.openSessionTab(ctx, start, "")
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recordTabAndRun(started, b)
}

// runStart is the start of the tab of the run of the bead, its window not yet
// known.
func (s *server) runStart(b scheduler.Bead) logline.Started {
	return logline.Started{Token: runToken(b.Project, b.Bead.ID), Project: filepath.Base(b.Project), Dir: b.Project,
		Mode: scheduler.Mode(s.goos), Prompt: scheduler.Prompt(b.Bead.ID)}
}

// recordTabAndRun logs the two lines of a run whose tab is open. The caller
// holds s.mu, and is between rex.Limited and the call of its func.
func (s *server) recordTabAndRun(started logline.Started, b scheduler.Bead) error {
	if _, err := s.recordStep(scheduler.Session, logline.ActionStarted, started); err != nil {
		return err
	}
	return s.recordRun(started, b)
}

// recordRun logs the start of the run of the bead in the started tab, with the
// session that has reported in from it by now. The caller holds s.mu, and is
// between rex.Limited and the call of its func.
func (s *server) recordRun(started logline.Started, b scheduler.Bead) error {
	_, err := s.recordStep(scheduler.Session, logline.ActionSchedulerStarted, logline.SchedulerStarted{
		Epic: b.Bead.ID, Title: b.Bead.Title, Project: b.Project, Token: started.Token, Window: started.Window,
		Session: s.board.Session.LinkedFrom(started.Token)})
	return err
}

// runToken is the token of the tab of the run of the bead in the project, the
// same at every try, so that an open tab is found again.
func runToken(project, bead string) string {
	return changeToken(project + "\n" + bead)
}
