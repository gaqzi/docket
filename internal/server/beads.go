package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"slices"
	"strings"

	"docket/internal/bd"
	"docket/internal/errout"
	"docket/internal/project"
	"docket/internal/request"
)

// maxBdRuns limits the bd processes the server runs at once, for prefix
// lookups, for bd show and for the backlog's bd list, bd ready and bd update
// each.
const maxBdRuns = 4

// askPrefix is how a prefix lookup asks bd: within bd's time limit, joined to
// work, so that a stop ends the run and waits for it (decision dk-8g7). A run
// that failed without a line of its own is also written to stderr.
func askPrefix(program Bd, work *background, stderr io.Writer) project.Ask {
	return func(ctx context.Context, dir string) (prefix, failure string, ended bool) {
		// Joined once the turn is got: a lookup whose turn Close freed starts no bd.
		ctx, done, ok := work.join(ctx)
		if !ok {
			return "", "", true
		}
		defer done()
		run, cancel := context.WithTimeout(ctx, program.Limit)
		defer cancel()
		args := []string{"config", "get", "issue_prefix"}
		out, err := bd.Run(run, program.Path, dir, args...)
		// A lookup its owner ended has no result: it is no failure of bd's.
		if ctx.Err() != nil {
			return "", "", true
		}
		if failed, ok := errors.AsType[*bd.Error](err); ok && !strings.Contains(failed.Stderr, "no beads database found") {
			return "", bdReason(stderr, failed, dir, args), false
		}
		return strings.TrimSpace(string(out)), "", false
	}
}

// runShowBd runs a bead read's bd show in the project, limited by the bd
// timeout. Server.Close ends the run and waits for it; after Close it fails
// with errStopping.
func (s *server) runShowBd(ctx context.Context, project string, args ...string) ([]byte, error) {
	ctx, done, ok := s.background.join(ctx)
	if !ok {
		return nil, errStopping
	}
	defer done()
	run, cancel := context.WithTimeout(ctx, s.bd.Limit)
	defer cancel()
	return bd.Run(run, s.bd.Path, project, args...)
}

// sortedPrefixes lists the distinct prefixes of the projects, sorted; never nil.
func sortedPrefixes(byProject map[string]string) []string {
	out := []string{}
	for _, p := range byProject {
		out = append(out, p)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// prefixOfID returns the known prefix the id is made of: the prefix, "-", then
// letters and digits, then any number of "." and digits.
func prefixOfID(id string, prefixes []string) (string, bool) {
	for _, p := range prefixes {
		if rest, ok := strings.CutPrefix(id, p+"-"); ok && isIDTail(rest) {
			return p, true
		}
	}
	return "", false
}

func isIDTail(s string) bool {
	head, dotted, _ := strings.Cut(s, ".")
	if head == "" || strings.Trim(head, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
		return false
	}
	if dotted == "" {
		return !strings.Contains(s, ".")
	}
	for part := range strings.SplitSeq(dotted, ".") {
		if part == "" || strings.Trim(part, "0123456789") != "" {
			return false
		}
	}
	return true
}

// projectForPrefix picks the project that reads an id of the prefix: the
// asked project when it uses the prefix, else the first by path.
func projectForPrefix(prefix, asked string, byProject map[string]string) (string, bool) {
	if byProject[asked] == prefix && asked != "" {
		return asked, true
	}
	found := ""
	for project, p := range byProject {
		if p == prefix && (found == "" || project < found) {
			found = project
		}
	}
	return found, found != ""
}

// bdReason is what the page reads about a failed bd run: bd's first stderr
// line that is not a warning, or its first when all are warnings. A run that
// wrote none is named with its cause, which is also written to stderr.
func bdReason(stderr io.Writer, failed *bd.Error, project string, args []string) string {
	if line := failed.Line(); line != "" {
		return line
	}
	errout.Printf(stderr, "bd %s in %s: %v\n", strings.Join(args, " "), escapeControl(project), escapeControl(failed.Cause.Error()))
	reason := "bd could not be started"
	if exited, ok := errors.AsType[*exec.ExitError](failed.Cause); ok {
		reason = exited.Error()
	}
	return fmt.Sprintf("bd %s failed: %s", strings.Join(args, " "), reason)
}

// bead is the part of a bead the page shows.
type bead struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	Status             string   `json:"status"`
	Description        string   `json:"description,omitempty"`
	Design             string   `json:"design,omitempty"`
	AcceptanceCriteria string   `json:"acceptance_criteria,omitempty"`
	Notes              string   `json:"notes,omitempty"`
	Labels             []string `json:"labels"`
}

func (s *server) getBead(w http.ResponseWriter, r *http.Request) {
	id, asked := r.PathValue("id"), r.URL.Query().Get("project")
	notFound := func() {
		request.Refuse(w, http.StatusNotFound, fmt.Sprintf("%s was not found in %s", id, asked))
	}
	byProject := s.prefixes.ByProject()
	prefix, ok := prefixOfID(id, sortedPrefixes(byProject))
	if !ok {
		notFound()
		return
	}
	project, _ := projectForPrefix(prefix, asked, byProject)
	select {
	case s.shows <- struct{}{}:
		defer func() { <-s.shows }()
	default:
		request.Refuse(w, http.StatusServiceUnavailable, "too many beads are being read, try again")
		return
	}
	args := []string{"show", "--json", "--", id}
	out, err := s.runShowBd(r.Context(), project, args...)
	if errors.Is(err, errStopping) {
		s.failures.Write(w, err)
		return
	}
	if failed, ok := errors.AsType[*bd.Error](err); ok {
		if strings.Contains(failed.Stderr, "not found") {
			notFound()
			return
		}
		request.Refuse(w, http.StatusBadGateway, bdReason(s.stderr, failed, project, args))
		return
	}
	var beads []bead
	if err := json.Unmarshal(out, &beads); err != nil {
		request.Refuse(w, http.StatusBadGateway, bd.NotAList)
		return
	}
	if len(beads) == 0 {
		notFound()
		return
	}
	shown := beads[0]
	// bd prints no labels for a bead without any; the page reads an empty list.
	shown.Labels = append([]string{}, shown.Labels...)
	request.Answer(w, http.StatusOK, shown)
}
