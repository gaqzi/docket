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
	"strconv"
	"strings"
	"sync"

	"docket/internal/bd"
	"docket/internal/errout"
	"docket/internal/project"
	"docket/internal/report"
	"docket/internal/request"
)

// readyLabel marks a bead that dispatch can take once bd ready lists it too.
const readyLabel = "ready:dispatch"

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

// listedBead is a bead as bd list and bd ready give it.
type listedBead struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Priority int      `json:"priority"`
	Type     string   `json:"issue_type"`
	Parent   string   `json:"parent"`
	Labels   []string `json:"labels"`
}

type backlogBead struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Priority int      `json:"priority"`
	Type     string   `json:"type"`
	Parent   string   `json:"parent,omitempty"`
	Labels   []string `json:"labels"`
	Ready    bool     `json:"ready"`
}

// backlogProject is one project's section. Error says why its beads could not
// be listed, and ReadyError why none of them could be told ready. StartAs is the
// name a start takes for the project, blank when no session can be started in it.
type backlogProject struct {
	Project    string        `json:"project"`
	Name       string        `json:"name"`
	StartAs    string        `json:"startAs,omitempty"`
	Beads      []backlogBead `json:"beads"`
	Error      string        `json:"error,omitempty"`
	ReadyError string        `json:"readyError,omitempty"`
	// listed holds, by id, every bead bd list gave, nil when it failed.
	listed map[string]listedBead
}

// backlogReply's Workspace is the -workspace folder as the page shows it, without
// a trailing slash, blank when there is none.
type backlogReply struct {
	Workspace string           `json:"workspace,omitempty"`
	Projects  []backlogProject `json:"projects"`
	// ReportBeads are the beads of the reports listed, by id.
	ReportBeads []reportBead `json:"reportBeads"`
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
	nameStarts(sections, s.workspace, s.startableNames())
	index := newBeadIndex(sections, lookups, scanned)
	reportBeads := s.readReportBeads(r.Context(), index, report.Beads(s.beaded.get()))
	request.Answer(w, http.StatusOK, backlogReply{Workspace: shownWorkspace(s.workspace, s.home), Projects: sections, ReportBeads: reportBeads})
	s.closeReports(r.Context(), closedBeads(reportBeads))
	if !index.looking {
		s.recoverReportsOnce(r.Context(), index)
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
	return shownProjects(known, lookups.Prefixes, failures), failures, lookups
}

// startableNames returns the names of the projects a session can be started in.
// A workspace that cannot be listed has none, and is written to stderr: the
// beads are still worth showing.
func (s *server) startableNames() []string {
	names, err := listProjects(s.workspace)
	if err != nil {
		errout.Printf(s.stderr, "%v\n", err)
	}
	return names
}

// nameStarts sets StartAs on each section whose project is the directory of one
// of the names in workspace.
func nameStarts(sections []backlogProject, workspace string, names []string) {
	for i, section := range sections {
		if isStartable(section.Project, workspace, names) {
			sections[i].StartAs = section.Name
		}
	}
}

// isStartable reports whether project is the directory of one of the names in
// workspace.
func isStartable(project, workspace string, names []string) bool {
	name := filepath.Base(project)
	return slices.Contains(names, name) && project == filepath.Join(workspace, name)
}

// shownWorkspace is shownFolder of the workspace without its trailing slash, and
// "" for no workspace.
func shownWorkspace(workspace, home string) string {
	if workspace == "" {
		return ""
	}
	return strings.TrimSuffix(shownFolder(workspace, home), "/")
}

// shownProjects returns the distinct projects that have a prefix or a failed
// lookup, ordered by directory name, then path.
func shownProjects(projects []string, byProject, failures map[string]string) []string {
	var out []string
	for _, p := range projects {
		if byProject[p] != "" || failures[p] != "" {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(filepath.Base(a), filepath.Base(b)), cmp.Compare(a, b))
	})
	return slices.Compact(out)
}

// couldNotList starts the sentence of a project whose beads are not listed.
const couldNotList = "bd could not list the beads: "

// listBacklog reads the projects' beads concurrently and keeps their order. A
// project whose prefix lookup failed is not read; it shows that failure.
func (s *server) listBacklog(ctx context.Context, projects []string, lookupFailures map[string]string) []backlogProject {
	out := make([]backlogProject, len(projects))
	var wg sync.WaitGroup
	for i, project := range projects {
		out[i] = backlogProject{Project: project, Name: filepath.Base(project), Beads: []backlogBead{}}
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
func (s *server) readBeads(ctx context.Context, section *backlogProject) {
	beads, listed, reason := s.listBeads(ctx, section.Project)
	if reason != "" {
		section.Error = couldNotList + reason
		return
	}
	section.listed = listed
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
func (s *server) listBeads(ctx context.Context, project string) (beads []backlogBead, listed map[string]listedBead, reason string) {
	args := []string{"list", "--json", "--limit", "0"}
	out, err := s.runBacklogBd(ctx, project, args...)
	if err != nil {
		return nil, nil, s.backlogRunReason(err, project, args)
	}
	all, err := parseListed(out)
	if err != nil {
		return nil, nil, bd.NotAList
	}
	return unclosedBeads(all), beadsByID(all), ""
}

// markReadyBeads marks the beads with what bd ready lists in the project. When
// it cannot, it returns the reason the page reads.
func (s *server) markReadyBeads(ctx context.Context, project string, beads []backlogBead) (marked []backlogBead, reason string) {
	args := []string{"ready", "--json", "--limit", "0"}
	out, err := s.runBacklogBd(ctx, project, args...)
	if err != nil {
		return nil, s.backlogRunReason(err, project, args)
	}
	marked, err = markReady(beads, out)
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

// parseListed parses bd list's output.
func parseListed(out []byte) ([]listedBead, error) {
	var listed []listedBead
	if err := json.Unmarshal(out, &listed); err != nil {
		return nil, fmt.Errorf("parsing bd list output: %w", err)
	}
	return listed, nil
}

// beadsByID returns the beads by id, never nil.
func beadsByID(beads []listedBead) map[string]listedBead {
	byID := make(map[string]listedBead, len(beads))
	for _, b := range beads {
		byID[b.ID] = b
	}
	return byID
}

// unclosedBeads returns the listed beads the backlog shows, ordered by
// priority, then id.
func unclosedBeads(listed []listedBead) []backlogBead {
	beads := []backlogBead{}
	for _, b := range listed {
		if b.Status == "closed" || slices.Contains(b.Labels, "feedback") || slices.Contains(b.Labels, "ruling") {
			continue
		}
		labels := b.Labels
		if labels == nil {
			labels = []string{}
		}
		beads = append(beads, backlogBead{ID: b.ID, Title: b.Title, Status: b.Status, Priority: b.Priority,
			Type: b.Type, Parent: b.Parent, Labels: labels})
	}
	slices.SortFunc(beads, func(a, b backlogBead) int {
		return cmp.Or(cmp.Compare(a.Priority, b.Priority), cmp.Compare(a.ID, b.ID))
	})
	return beads
}

// markReady returns a copy of the beads in which those that have the ready
// label and are in bd ready's output are ready.
func markReady(beads []backlogBead, out []byte) ([]backlogBead, error) {
	var listed []listedBead
	if err := json.Unmarshal(out, &listed); err != nil {
		return nil, fmt.Errorf("parsing bd ready output: %w", err)
	}
	unblocked := make(map[string]bool, len(listed))
	for _, b := range listed {
		unblocked[b.ID] = true
	}
	marked := slices.Clone(beads)
	for i, b := range marked {
		marked[i].Ready = unblocked[b.ID] && slices.Contains(b.Labels, readyLabel)
	}
	return marked, nil
}
