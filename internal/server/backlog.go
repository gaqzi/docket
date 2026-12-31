package server

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"sync"

	"docket/internal/backlog"
	"docket/internal/backlog/scheduler"
	"docket/internal/bd"
	"docket/internal/errout"
	"docket/internal/project"
	"docket/internal/report"
	"docket/internal/request"
)

// projectSnapshot holds the known projects as last seen under s.mu, so that
// the backlog reads them without it. It is safe for concurrent use.
type projectSnapshot struct {
	mu       sync.Mutex
	projects []string
}

func (p *projectSnapshot) set(projects []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.projects = slices.Clone(projects)
}

func (p *projectSnapshot) get() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.projects)
}

// schedulerSnapshot holds what the standing of a bead takes of the scheduler's
// runs, as the last line told to the board left them, so that the backlog reads
// it without s.mu. It is safe for concurrent use.
type schedulerSnapshot struct {
	mu    sync.Mutex
	known scheduler.Known
}

func (p *schedulerSnapshot) set(known scheduler.Known) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.known = known
}

func (p *schedulerSnapshot) get() scheduler.Known {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.known
}

// backlogReply's Workspace is the -workspace folder as the page shows it, without
// a trailing slash, blank when there is none.
type backlogReply struct {
	Workspace string            `json:"workspace,omitempty"`
	Projects  []backlog.Section `json:"projects"`
	// ReportBeads are the beads of the reports listed, by id.
	ReportBeads []backlog.Found `json:"reportBeads"`
	// Holding is what holds the backlog back, left out while that cannot be
	// told.
	Holding []backlog.Entry `json:"holding,omitzero"`
}

// getBacklog must not take s.mu, which is held across a units scan. Its
// Docket-Seq is read before bd runs: a change logged while bd runs may be
// missing from what bd answers. It shows the prefix lookups as they are and
// waits for none, the retry it starts included. What it finds closed of the
// reports' beads is logged once the reply is written.
func (s *server) getBacklog(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Docket-Seq", strconv.FormatInt(s.lastSeq.Load(), 10))
	// Read before the known projects, which hold those of the scan once true.
	scanned := s.unitsScanned.Load()
	shown, failures, lookups := s.backlogProjects(r.Context())
	sections := s.listBacklog(r.Context(), shown, failures)
	s.nameStarts(sections)
	looking := lookups.PrefixPending(scanned)
	index := newIndex(sections, lookups.Prefixes, looking)
	reportBeads := s.readReportBeads(r.Context(), index, report.Beads(s.beaded.get()))
	// The tries first: a run is logged before its load is dropped, so that one
	// read is of the load or of the run.
	tries := s.round.Tries()
	s.scheduled.get().Fill(sections, tries)
	unseeForeign(sections, lookups.Prefixes)
	request.Answer(w, http.StatusOK, backlogReply{Workspace: project.ShownWorkspace(s.workspace, s.home), Projects: sections, ReportBeads: reportBeads, Holding: backlog.Holding(sections, looking)})
	s.closeReports(r.Context(), backlog.Closed(reportBeads))
}

// unseeForeign tells each section of the beads whose ids are not of its
// project's prefix, which the scheduler skips.
func unseeForeign(sections []backlog.Section, prefixes map[string]string) {
	for _, section := range sections {
		ids := slices.Collect(maps.Keys(section.Listed))
		_, foreign := project.SplitByPrefix(ids, prefixes[section.Project], func(id string) string { return id })
		section.Unsee(foreign)
	}
}

// backlogProjects returns the known projects the backlog shows, the reason of
// each whose prefix lookup failed, and the lookups as they are. It waits for no
// lookup, and starts those that are due, which outlive ctx.
func (s *server) backlogProjects(ctx context.Context) (shown []string, failures map[string]string, lookups project.Lookups) {
	known := s.known.get()
	s.prefixes.Observe(ctx, known)
	// Failures first: a retry that succeeds in between leaves its project in
	// both, and never in neither.
	failures = s.prefixes.Failures()
	lookups = s.prefixes.RetryFailed(ctx, known)
	return backlog.Projects(known, lookups.Prefixes, failures), failures, lookups
}

// nameStarts names on each section the project a session can be started in. A
// workspace that cannot be listed gives none, says so on each section and is
// written to stderr: the beads are still worth showing.
func (s *server) nameStarts(sections []backlog.Section) {
	names, err := project.Startable(s.workspace)
	if err != nil {
		errout.Printf(s.stderr, "%v\n", err)
		for i := range sections {
			sections[i].StartsUnlisted = true
		}
	}
	backlog.NameStarts(sections, func(dir string) bool { return project.CanStart(dir, s.workspace, names) })
}

// couldNotList starts the sentence of a project whose beads are not listed.
const couldNotList = "bd could not list the beads: "

// listBacklog reads the projects' beads concurrently and keeps their order. A
// project whose prefix lookup failed is not read; it shows that failure.
func (s *server) listBacklog(ctx context.Context, projects []string, lookupFailures map[string]string) []backlog.Section {
	out := make([]backlog.Section, len(projects))
	var wg sync.WaitGroup
	for i, project := range projects {
		out[i] = backlog.Section{Project: project, Name: filepath.Base(project), Beads: []backlog.Bead{}}
		if reason := lookupFailures[project]; reason != "" {
			out[i].Error = couldNotList + reason
			continue
		}
		wg.Go(func() { s.readBeads(ctx, &out[i]) })
	}
	wg.Wait()
	return out
}

// readBeads fills the section with its project's beads, read with bd list and
// then, once that has answered, marked with bd ready. A project whose bd list
// fails gets no beads and an Error; one whose bd ready fails keeps its beads,
// none of them ready, and gets a ReadyError.
func (s *server) readBeads(ctx context.Context, section *backlog.Section) {
	beads, listed, reason := s.listBeads(ctx, section.Project)
	if reason != "" {
		section.Error = couldNotList + reason
		return
	}
	section.Listed = listed
	marked, reason := s.markReadyBeads(ctx, section.Project, beads)
	if reason != "" {
		section.Beads, section.ReadyError = beads, "bd could not tell which beads are ready: "+reason
		return
	}
	section.Beads = marked
}

// listBeads reads the project's unclosed beads with bd list, and returns them
// and, by id, every bead bd listed. When it cannot, it returns the reason the
// page reads.
func (s *server) listBeads(ctx context.Context, project string) (beads []backlog.Bead, listed map[string]backlog.Listed, reason string) {
	args := []string{"list", "--json", "--limit", "0"}
	out, err := s.runBacklogBd(ctx, project, args...)
	if err != nil {
		return nil, nil, s.backlogRunReason(err, project, args)
	}
	all, err := backlog.ParseListed(out)
	if err != nil {
		return nil, nil, bd.NotAList
	}
	return backlog.Unclosed(all), backlog.ByID(all), ""
}

// markReadyBeads marks the beads with what bd ready lists in the project. When
// it cannot, it returns the reason the page reads.
func (s *server) markReadyBeads(ctx context.Context, project string, beads []backlog.Bead) (marked []backlog.Bead, reason string) {
	args := []string{"ready", "--json", "--limit", "0"}
	out, err := s.runBacklogBd(ctx, project, args...)
	if err != nil {
		return nil, s.backlogRunReason(err, project, args)
	}
	marked, err = backlog.MarkReady(beads, out)
	if err != nil {
		return nil, bd.NotAList
	}
	return marked, ""
}

// backlogRunReason is what the page reads about an error of runBacklogBd. One
// that is not errStopping and holds no *bd.Error is a run that never got its
// turn.
func (s *server) backlogRunReason(err error, project string, args []string) string {
	if errors.Is(err, errStopping) {
		return err.Error()
	}
	failed, ok := errors.AsType[*bd.Error](err)
	if !ok {
		return bd.TooLate
	}
	return bdReason(s.stderr, failed, project, args)
}

// runBacklogBd runs bd in the project once one of s.backlogRuns is free. The
// wait and the run are each limited by the bd timeout. Server.Close ends the
// run and waits for it; after Close it fails with errStopping.
func (s *server) runBacklogBd(ctx context.Context, project string, args ...string) ([]byte, error) {
	release, err := s.claimBacklogRun(ctx, project, args[0])
	if err != nil {
		return nil, err
	}
	defer release()
	// Joined once the turn is got: a run whose turn Close freed starts no bd.
	ctx, done, ok := s.background.join(ctx)
	if !ok {
		return nil, errStopping
	}
	defer done()
	return s.runClaimedBd(ctx, project, args...)
}

// claimBacklogRun waits, within the bd timeout, until one of s.backlogRuns is
// free, takes it and returns the function that gives it back. command and
// project name the run in the error.
func (s *server) claimBacklogRun(ctx context.Context, project, command string) (release func(), err error) {
	wait, cancelWait := context.WithTimeout(ctx, s.bd.Limit)
	defer cancelWait()
	select {
	case s.backlogRuns <- struct{}{}:
		return func() { <-s.backlogRuns }, nil
	case <-wait.Done():
		return nil, fmt.Errorf("waiting to run bd %s in %s: %w", command, project, wait.Err())
	}
}

// runClaimedBd runs bd in the project, limited by the bd timeout, for a caller
// that has claimed one of s.backlogRuns.
func (s *server) runClaimedBd(ctx context.Context, project string, args ...string) ([]byte, error) {
	run, cancelRun := context.WithTimeout(ctx, s.bd.Limit)
	defer cancelRun()
	out, err := bd.Run(run, s.bd.Path, project, args...)
	if err != nil {
		return nil, fmt.Errorf("running bd %s in %s: %w", args[0], project, err)
	}
	return out, nil
}
