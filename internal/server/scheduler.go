package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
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
	if err := s.round.EndRuns(ctx); err != nil {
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
	if !s.round.LogOpenedRunsOrReport(ctx, beads, beads) {
		return
	}
	s.round.StartRuns(ctx, beads)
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
		// Not the methods of s.board.Session, as a new log file can put a new State
		// in place during a look.
		StartedTab:      func(token string) (logline.Started, bool) { return s.board.Session.StartedTab(token) },
		LinkedFrom:      func(token string) string { return s.board.Session.LinkedFrom(token) },
		LinkEarlyReport: s.linkEarlyReport,
		Taken:           s.isTaken,
	}
}

// roundLook is the scheduler.Look of the server. It takes mu.
func (s *server) roundLook(f func(scheduler.Held)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(s.roundHeld())
}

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

// windowIDs returns the ids of the windows rex lists, as scheduler.Round asks
// for them.
func (s *server) windowIDs(ctx context.Context) ([]string, error) {
	windows, err := s.rex.Windows(ctx)
	ids := make([]string, 0, len(windows))
	for _, w := range windows {
		ids = append(ids, w.ID)
	}
	return ids, err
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

// runStart is the start of the tab of the run of the bead, its window not yet
// known.
func (s *server) runStart(b scheduler.Bead) logline.Started {
	return logline.Started{Token: runToken(b.Project, b.Bead.ID), Project: filepath.Base(b.Project), Dir: b.Project,
		Mode: scheduler.Mode(s.goos), Prompt: scheduler.Prompt(b.Bead.ID)}
}

// runToken is the token of the tab of the run of the bead in the project, the
// same at every try, so that an open tab is found again.
func runToken(project, bead string) string {
	return changeToken(project + "\n" + bead)
}
