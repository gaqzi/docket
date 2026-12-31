package server

import (
	"context"
	"encoding/json/jsontext"
	"net/http"
	"path/filepath"
	"time"

	"docket/internal/backlog"
	"docket/internal/backlog/scheduler"
	"docket/internal/errout"
	"docket/internal/logline"
	"docket/internal/project"
	"docket/internal/request"
	"docket/internal/session"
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
	if err := request.Read(w, r, &req); err != nil {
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
	} else {
		s.round.ForgetHoldup()
	}
}

// postSlots sets the number of slots. With the scheduler on it asks for a pass,
// which it does not wait for.
func (s *server) postSlots(w http.ResponseWriter, r *http.Request) {
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	var req struct {
		Slots jsontext.Value `json:"slots"`
	}
	if err := request.Read(w, r, &req); err != nil {
		request.RefuseBody(w, err)
		return
	}
	slots, violation := scheduler.ReadSlots(string(req.Slots), s.round.Cores)
	if violation != "" {
		request.Refuse(w, http.StatusBadRequest, violation)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answerResent(w, mark.Change) {
		return
	}
	s.applyChange(w, page, logline.ActionSchedulerSlots, logline.SchedulerSlots{Mark: mark, Slots: slots})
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

// askForLoadedPass has the scheduler's loop pass soon, for a load that has ended.
// It never waits.
func (s *server) askForLoadedPass() {
	select {
	case s.loaded <- struct{}{}:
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
		run := s.round.Run
		select {
		case <-ctx.Done():
			return
		case now = <-passes:
		case <-s.kick:
			// Only what the owner does to the scheduler kicks.
			now, run = s.clock.Now(), s.round.RunAsked
		case <-s.loaded:
			now = s.clock.Now()
		}
		run(ctx, now)
	}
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
		// Not the methods of s.board.Session, as a new log file can put new Things
		// in place during a look.
		StartedTab:      func(tabLabel string) (logline.Started, bool) { return s.board.Session.StartedTab(tabLabel) },
		LinkedFrom:      func(tabLabel string) string { return s.board.Session.LinkedFrom(tabLabel) },
		LinkEarlyReport: s.linkEarlyReport,
		Taken:           s.isTaken,
	}
}

// roundLook is the scheduler.Look of the server. It takes mu.
func (s *server) roundLook(f func(scheduler.Held)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(s.roundHeld())
	s.keepStandingFacts()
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

// tabIDs returns the ids of the tabs rex lists, as scheduler.Round asks for
// them.
func (s *server) tabIDs(ctx context.Context) ([]string, error) {
	tabs, err := s.rex.Tabs(ctx)
	ids := make([]string, 0, len(tabs))
	for _, t := range tabs {
		ids = append(ids, t.ID)
	}
	return ids, err
}

// readProjectBeads returns the beads of the known projects that a session can be
// started in, by priority, then bead id, and the names of the projects it cannot
// read. A project whose prefix lookup failed or
// whose beads cannot be read gives none, and a bead whose id is not of its
// project's prefix is left out. Each is written to stderr, unless ctx has ended.
// A project whose prefix is still being looked up gives none silently, and
// incomplete is then scheduler.ErrLookingUp. It is why the workspace cannot be
// listed, which leaves no project to read, when that is so.
func (s *server) readProjectBeads(ctx context.Context) (all []scheduler.Bead, unreadable []string, incomplete error) {
	shown, lookupFailures, lookups := s.backlogProjects(ctx)
	prefixes := s.prefixes.ByProject()
	names, incomplete := project.Startable(s.workspace)
	if incomplete != nil {
		errout.Printf(s.stderr, "%v\n", incomplete)
	}
	for dir := range lookups.Running {
		if project.CanStart(dir, s.workspace, names) {
			incomplete = scheduler.ErrLookingUp
		}
	}
	for _, dir := range shown {
		if !project.CanStart(dir, s.workspace, names) {
			continue
		}
		beads, reason := s.listMarkedBeads(ctx, dir, lookupFailures[dir])
		if reason != "" {
			unreadable = append(unreadable, filepath.Base(dir))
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
	return all, unreadable, incomplete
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

// isTaken is backlog.Taken of the units the last scan found of the bead in the
// project. The caller holds s.mu.
func (s *server) isTaken(project, bead string) bool {
	var standings []string
	for _, u := range s.units {
		if u.ProjectPath == project && u.Unit == bead {
			standings = append(standings, u.Standing)
		}
	}
	return backlog.Taken(standings)
}

// runStart is the start of the tab of the run of the bead, the tab itself not
// yet known.
func (s *server) runStart(b scheduler.Bead) logline.Started {
	prompt, label := scheduler.Prompt(b.Bead.ID), runTabLabel(b.Project, b.Bead.ID)
	if b.ForStories {
		prompt, label = scheduler.StoryPrompt(b.Bead.ID), storyTabLabel(b.Project, b.Bead.ID)
	}
	return logline.Started{TabLabel: label, Project: filepath.Base(b.Project), Dir: b.Project,
		Mode: session.Mode(s.goos), Prompt: prompt}
}

// runTabLabel is the tab label of the run that builds the bead in the project,
// the same at every try, so that an open tab is found again.
func runTabLabel(project, bead string) string {
	return session.TabLabelOf(project + "\n" + bead)
}

// storyTabLabel is runTabLabel of the run that writes the bead's stories.
func storyTabLabel(project, bead string) string {
	return session.TabLabelOf(project + "\n" + bead + "\nstories")
}
