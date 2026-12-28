package server

import (
	"cmp"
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
	s.raiseIdleFlags(now)
	if err := s.endRuns(ctx); err != nil {
		if ctx.Err() == nil && !errors.Is(err, errStopping) {
			errout.Printf(s.stderr, "scheduler cannot check the tabs of its runs: %s\n", errout.OneLine(rex.Text(err)))
		}
		return
	}
	s.nudgeIdleRuns(ctx, now)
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

// startRuns starts runs of the candidates among beads, in their order, until no
// slot is free, and writes to stderr each that cannot start. A start that fails
// can leave its tab open, so the runs of open tabs are logged again before the
// next candidate: an open tab takes its slot, and a start that opened none
// leaves it free. No further run is started when that cannot be done, nor after
// a start rex did not answer in time: rex may still open its tab.
func (s *server) startRuns(ctx context.Context, beads []projectBead) {
	candidates := candidatesOf(beads)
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
func (s *server) logOpenedRunsOrReport(ctx context.Context, beads, waiting []projectBead) bool {
	err := s.logOpenedRuns(ctx, beads)
	if err != nil && ctx.Err() == nil && !errors.Is(err, errStopping) {
		s.reportOpenedRunsFailure(err, waiting)
	}
	return err == nil
}

// reportOpenedRunsFailure writes to stderr why logOpenedRuns failed. Tabs that
// cannot be listed hold back the start of the next bead, so the line names it
// when a slot is free for one.
func (s *server) reportOpenedRunsFailure(err error, beads []projectBead) {
	if _, unlisted := errors.AsType[*tabListError](err); unlisted {
		if next, _, ok := s.nextCandidate(candidatesOf(beads)); ok {
			s.reportStartFailure(next, err)
			return
		}
	}
	errout.Printf(s.stderr, "scheduler cannot log the runs of open tabs: %s\n", errout.OneLine(rex.Text(err)))
}

// reportStartFailure writes to stderr why the run of the bead cannot start.
func (s *server) reportStartFailure(b projectBead, err error) {
	errout.Printf(s.stderr, "scheduler cannot start %s: %s\n", errout.OneLine(b.bead.ID), errout.OneLine(rex.Text(err)))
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
		why, ended := whyEnded(r, windows)
		if !ended {
			continue
		}
		if _, err := s.recordStep(scheduler.Session, logline.ActionSchedulerEnded, logline.SchedulerEnded{Epic: r.Epic, Why: why}); err != nil {
			return fmt.Errorf("log the end of the run of %s: %w", r.Epic, err)
		}
	}
	return nil
}

// whyEnded reports whether the run has ended, its unit failed or its window not
// among windows, and why.
func whyEnded(r scheduler.UnfinishedRun, windows []rex.Window) (why string, ended bool) {
	if r.Failed {
		return r.Why, true
	}
	if !slices.ContainsFunc(windows, func(w rex.Window) bool { return w.ID == r.Window }) {
		return "tab gone", true
	}
	return "", false
}

// projectBead is a bead and the directory of its project.
type projectBead struct {
	project string
	bead    backlog.Bead
}

// readProjectBeads returns the beads of the known projects that a session can be
// started in, by priority, then bead id. A project whose prefix lookup failed or
// whose beads cannot be read gives none, and a bead whose id is not of its
// project's prefix is left out. Each is written to stderr, unless ctx has ended.
// A project whose prefix is still being looked up gives none silently.
func (s *server) readProjectBeads(ctx context.Context) []projectBead {
	shown, lookupFailures, _ := s.backlogProjects(ctx)
	prefixes := s.prefixes.ByProject()
	names := s.startableNames()
	var all []projectBead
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
		own, others := splitByPrefix(beads, prefixes[dir])
		for _, b := range others {
			errout.Printf(s.stderr, "scheduler skips a bead of %s: its id %q is not of the project's prefix\n", errout.OneLine(dir), b.ID)
		}
		for _, b := range own {
			all = append(all, projectBead{project: dir, bead: b})
		}
	}
	slices.SortFunc(all, func(a, b projectBead) int {
		return cmp.Or(cmp.Compare(a.bead.Priority, b.bead.Priority), cmp.Compare(a.bead.ID, b.bead.ID))
	})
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

// splitByPrefix splits beads into those whose id is of the prefix and the others.
func splitByPrefix(beads []backlog.Bead, prefix string) (own, others []backlog.Bead) {
	for _, b := range beads {
		if _, ok := project.PrefixOf(b.ID, []string{prefix}); ok {
			own = append(own, b)
		} else {
			others = append(others, b)
		}
	}
	return own, others
}

// candidatesOf returns the ready beads that have no parent.
func candidatesOf(beads []projectBead) []projectBead {
	var candidates []projectBead
	for _, b := range beads {
		if b.bead.Ready && b.bead.Parent == "" {
			candidates = append(candidates, b)
		}
	}
	return candidates
}

// nextCandidate returns the first candidate the scheduler has never started and
// no unit that has not landed works on, and the candidates after it. There is
// none while the unfinished runs take every slot. It takes mu.
func (s *server) nextCandidate(candidates []projectBead) (next projectBead, later []projectBead, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.board.Scheduler.Unfinished()) >= s.maxRuns {
		return projectBead{}, nil, false
	}
	for i, c := range candidates {
		if !s.board.Scheduler.Scheduled(c.bead.ID) && !s.isWorkedOn(c) {
			return c, candidates[i+1:], true
		}
	}
	return projectBead{}, nil, false
}

// isWorkedOn reports whether the last scan found a unit of the candidate that
// has not landed. The caller holds s.mu.
func (s *server) isWorkedOn(c projectBead) bool {
	for _, u := range s.units {
		if u.ProjectPath == c.project && u.Unit == c.bead.ID && u.Standing != "landed" {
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
func (s *server) logOpenedRuns(ctx context.Context, beads []projectBead) error {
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
func (s *server) unscheduled(beads []projectBead) []projectBead {
	s.mu.Lock()
	defer s.mu.Unlock()
	var unscheduled []projectBead
	for _, b := range beads {
		if !s.board.Scheduler.Scheduled(b.bead.ID) {
			unscheduled = append(unscheduled, b)
		}
	}
	return unscheduled
}

// logRunsOfLoggedTabs logs the start of the run of each bead whose tab the log
// has, and returns the other beads. It takes mu. The caller is between
// rex.Limited and the call of its func.
func (s *server) logRunsOfLoggedTabs(beads []projectBead) (unlogged []projectBead, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range beads {
		started, logged := s.board.Session.StartedTab(runToken(b.project, b.bead.ID))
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
func (s *server) logRunsOfWindows(beads []projectBead, windows map[string]string) error {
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
func (s *server) startRun(ctx context.Context, b projectBead) error {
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
func (s *server) runStart(b projectBead) logline.Started {
	return logline.Started{Token: runToken(b.project, b.bead.ID), Project: filepath.Base(b.project), Dir: b.project,
		Mode: runMode(s.goos), Prompt: runPrompt(b.bead.ID)}
}

// recordTabAndRun logs the two lines of a run whose tab is open. The caller
// holds s.mu, and is between rex.Limited and the call of its func.
func (s *server) recordTabAndRun(started logline.Started, b projectBead) error {
	if _, err := s.recordStep(scheduler.Session, logline.ActionStarted, started); err != nil {
		return err
	}
	return s.recordRun(started, b)
}

// recordRun logs the start of the run of the bead in the started tab, with the
// session that has reported in from it by now. The caller holds s.mu, and is
// between rex.Limited and the call of its func.
func (s *server) recordRun(started logline.Started, b projectBead) error {
	_, err := s.recordStep(scheduler.Session, logline.ActionSchedulerStarted, logline.SchedulerStarted{
		Epic: b.bead.ID, Title: b.bead.Title, Project: b.project, Token: started.Token, Window: started.Window,
		Session: s.board.Session.LinkedFrom(started.Token)})
	return err
}

// runToken is the token of the tab of the run of the bead in the project, the
// same at every try, so that an open tab is found again.
func runToken(project, bead string) string {
	return changeToken(project + "\n" + bead)
}

// runMode is the permission mode of a scheduled session on the operating system.
func runMode(goos string) string {
	if goos == "linux" {
		return "bypassPermissions"
	}
	return "auto"
}

// runPrompt is the first prompt of the run of the bead. The dispatch skill looks
// for the grant on a line of its own.
func runPrompt(bead string) string {
	return "/bjornstack:dispatch " + bead + "\n\nGrant: unattended\n\nI approve landing " + bead +
		" on main, pushing it and then pushing the beads tracker with bd dolt push, once its reviews are clean " +
		"and its checks pass. Do it without asking me, " +
		"also where the project's instructions want my yes. Ask me only if it would change a story's acceptance, " +
		"the text of a decision, a permission or a hook, if a serious review finding stays open, " +
		"or if the checks cannot be made to pass. After the landing, put the calls I might want changed on the feed."
}
