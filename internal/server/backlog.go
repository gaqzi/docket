package server

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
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

type backlogProject struct {
	Project string        `json:"project"`
	Name    string        `json:"name"`
	Beads   []backlogBead `json:"beads"`
}

type backlogReply struct {
	Projects []backlogProject `json:"projects"`
}

// getBacklog must not take s.mu, which is held across a units scan. Its
// Docket-Seq is read before bd runs: a change logged while bd runs may be
// missing from what bd answers.
func (s *server) getBacklog(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Docket-Seq", strconv.FormatInt(s.lastSeq.Load(), 10))
	known := s.known.get()
	s.prefixes.observe(r.Context(), known)
	writeJSON(w, http.StatusOK, backlogReply{Projects: s.listBacklog(r.Context(), withPrefix(known, s.prefixes.byProject()))})
}

// withPrefix returns the distinct projects that have a prefix, ordered by
// directory name, then path.
func withPrefix(projects []string, byProject map[string]string) []string {
	var out []string
	for _, p := range projects {
		if byProject[p] != "" {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(filepath.Base(a), filepath.Base(b)), cmp.Compare(a, b))
	})
	return slices.Compact(out)
}

// listBacklog reads the projects' beads concurrently and keeps their order. A
// project that cannot be read is left out.
func (s *server) listBacklog(ctx context.Context, projects []string) []backlogProject {
	beads := make([][]backlogBead, len(projects))
	errs := make([]error, len(projects))
	var wg sync.WaitGroup
	for i, project := range projects {
		wg.Go(func() { beads[i], errs[i] = s.readBeads(ctx, project) })
	}
	wg.Wait()
	out := []backlogProject{}
	for i, project := range projects {
		if errs[i] != nil {
			continue
		}
		out = append(out, backlogProject{Project: project, Name: filepath.Base(project), Beads: beads[i]})
	}
	return out
}

// readBeads reads the project's beads with bd list and then, once that has
// answered, its ready ones with bd ready. A project whose bd ready fails keeps
// its beads, none of them ready.
func (s *server) readBeads(ctx context.Context, project string) ([]backlogBead, error) {
	listed, err := s.runBacklogBd(ctx, project, "list", "--json", "--limit", "0")
	if err != nil {
		return nil, err
	}
	beads, err := unclosedBeads(listed)
	if err != nil {
		return nil, err
	}
	ready, err := s.runBacklogBd(ctx, project, "ready", "--json", "--limit", "0")
	if err != nil {
		return beads, nil
	}
	marked, err := markReady(beads, ready)
	if err != nil {
		return beads, nil
	}
	return marked, nil
}

// runBacklogBd runs bd in the project once one of s.backlogRuns is free. The
// wait and the run are each limited by the bd timeout.
func (s *server) runBacklogBd(ctx context.Context, project string, args ...string) ([]byte, error) {
	release, err := s.claimBacklogRun(ctx, project, args[0])
	if err != nil {
		return nil, err
	}
	defer release()
	return s.runClaimedBd(ctx, project, args...)
}

// claimBacklogRun waits, within the bd timeout, until one of s.backlogRuns is
// free, takes it and returns the function that gives it back. command and
// project name the run in the error.
func (s *server) claimBacklogRun(ctx context.Context, project, command string) (release func(), err error) {
	wait, cancelWait := context.WithTimeout(ctx, s.prefixes.timeout)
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
	run, cancelRun := context.WithTimeout(ctx, s.prefixes.timeout)
	defer cancelRun()
	out, err := runBd(run, s.prefixes.bd, project, args...)
	if err != nil {
		return nil, fmt.Errorf("running bd %s in %s: %w", args[0], project, err)
	}
	return out, nil
}

// unclosedBeads parses bd list's output into the beads the backlog shows,
// ordered by priority, then id.
func unclosedBeads(out []byte) ([]backlogBead, error) {
	var listed []listedBead
	if err := json.Unmarshal(out, &listed); err != nil {
		return nil, fmt.Errorf("parsing bd list output: %w", err)
	}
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
	return beads, nil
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
