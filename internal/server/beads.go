package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// maxBdRuns limits the bd processes the server runs at once, for prefix
// lookups, for bd show and for the backlog's bd list, bd ready and bd update
// each.
const maxBdRuns = 4

// prefixPattern is what a looked-up prefix must match; it cannot be read as a
// flag by bd.
var prefixPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// prefixBook holds the issue prefix of each project the server has seen. A
// project's prefix is looked up once, off the request that first showed the
// project; a failed or empty lookup leaves the project without a prefix, as
// does one that the owner of the lookups ended or did not start. It counts the
// lookups running for each project, from their start until after their result
// is recorded. It is safe for concurrent use.
type prefixBook struct {
	bd      string
	timeout time.Duration
	lookups chan struct{}
	// work owns the goroutines of the lookups.
	work *background

	mu       sync.Mutex
	seen     map[string]bool
	running  map[string]int
	prefixes map[string]string
}

func newPrefixBook(bd Bd, work *background) *prefixBook {
	// One place for each bd run allowed at once; a lookup that finds all taken waits for one, or for its end.
	lookups := make(chan struct{}, maxBdRuns)
	return &prefixBook{bd: bd.Path, timeout: bd.Limit, lookups: lookups, work: work, seen: map[string]bool{}, running: map[string]int{}, prefixes: map[string]string{}}
}

// observe starts, in the background, the prefix lookup of each project not
// seen before. The lookups outlive ctx. Blank projects are ignored.
func (b *prefixBook) observe(ctx context.Context, projects []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, p := range projects {
		if p == "" || b.seen[p] {
			continue
		}
		b.seen[p] = true
		if b.work.start(ctx, func(ctx context.Context) { b.lookUp(ctx, p) }) {
			// Counted under b.mu, which the lookup takes to count itself out.
			b.running[p]++
		}
	}
}

// lookUp waits for its turn, then asks bd for the project's prefix within the
// time limit. It gives up when ctx ends.
func (b *prefixBook) lookUp(ctx context.Context, project string) {
	// Deferred, so that it follows the recording of the result on every path.
	defer b.endLookup(project)
	select {
	case b.lookups <- struct{}{}:
	case <-ctx.Done():
		return
	}
	defer func() { <-b.lookups }()
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	out, err := runBd(ctx, b.bd, project, "config", "get", "issue_prefix")
	prefix := strings.TrimSpace(string(out))
	if err != nil || !prefixPattern.MatchString(prefix) {
		return
	}
	b.mu.Lock()
	b.prefixes[project] = prefix
	b.mu.Unlock()
}

// endLookup counts one lookup of the project as ended.
func (b *prefixBook) endLookup(project string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.running[project]--
	if b.running[project] == 0 {
		delete(b.running, project)
	}
}

// lookupState is what a prefixBook knows at one moment: the projects it has
// seen, the prefix of each that has one, and the number of lookups running for
// each that has any.
type lookupState struct {
	seen     map[string]bool
	prefixes map[string]string
	running  map[string]int
}

// state returns a copy of what the book knows, taken at one moment.
func (b *prefixBook) state() lookupState {
	b.mu.Lock()
	defer b.mu.Unlock()
	return lookupState{seen: maps.Clone(b.seen), prefixes: maps.Clone(b.prefixes), running: maps.Clone(b.running)}
}

// byProject returns a copy of the known prefix of each project.
func (b *prefixBook) byProject() map[string]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make(map[string]string, len(b.prefixes))
	maps.Copy(out, b.prefixes)
	return out
}

// bdTooLate is what the page reads when bd did not answer within its time.
const bdTooLate = "bd did not answer in time"

// runBd runs bd with an argument list in dir and returns its stdout. A failure
// is a *bdError holding bd's stderr.
func runBd(ctx context.Context, bd, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, bd, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, &bdError{stderr: bdTooLate, cause: ctx.Err()}
		}
		return nil, &bdError{stderr: stderr.String(), cause: err}
	}
	return stdout.Bytes(), nil
}

type bdError struct {
	stderr string
	cause  error
}

func (e *bdError) Error() string { return fmt.Sprintf("bd failed: %v: %s", e.cause, e.stderr) }
func (e *bdError) Unwrap() error { return e.cause }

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

// firstLine is the text of s before its first line break, trimmed.
func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}

// notABeadList is what the page reads when bd's output cannot be parsed.
const notABeadList = "bd answered with something that is not a bead list"

// bdReason is what the page reads about a failed bd run: bd's first stderr
// line. A run that wrote none is named with its cause, which is also written to
// stderr.
func bdReason(stderr io.Writer, failed *bdError, project string, args []string) string {
	if line := firstLine(failed.stderr); line != "" {
		return line
	}
	_, _ = fmt.Fprintf(stderr, "bd %s in %s: %v\n", strings.Join(args, " "), project, failed.cause) //nolint:errcheck // there is nobody left to tell (agreed write-failure-dropped)
	reason := "bd could not be started"
	if exited, ok := errors.AsType[*exec.ExitError](failed.cause); ok {
		reason = exited.Error()
	}
	return fmt.Sprintf("bd %s failed: %s", strings.Join(args, " "), reason)
}

// bead is the part of a bead the page shows.
type bead struct {
	ID                 string `json:"id"`
	Title              string `json:"title"`
	Status             string `json:"status"`
	Description        string `json:"description,omitempty"`
	Design             string `json:"design,omitempty"`
	AcceptanceCriteria string `json:"acceptance_criteria,omitempty"`
	Notes              string `json:"notes,omitempty"`
}

func (s *server) getBead(w http.ResponseWriter, r *http.Request) {
	id, asked := r.PathValue("id"), r.URL.Query().Get("project")
	notFound := func() {
		writeError(w, http.StatusNotFound, fmt.Sprintf("%s was not found in %s", id, asked))
	}
	byProject := s.prefixes.byProject()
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
		writeError(w, http.StatusServiceUnavailable, "too many beads are being read, try again")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.prefixes.timeout)
	defer cancel()
	args := []string{"show", "--json", "--", id}
	out, err := runBd(ctx, s.prefixes.bd, project, args...)
	if failed, ok := errors.AsType[*bdError](err); ok {
		if strings.Contains(failed.stderr, "not found") {
			notFound()
			return
		}
		writeError(w, http.StatusBadGateway, bdReason(s.stderr, failed, project, args))
		return
	}
	var beads []bead
	if err := json.Unmarshal(out, &beads); err != nil {
		writeError(w, http.StatusBadGateway, notABeadList)
		return
	}
	if len(beads) == 0 {
		notFound()
		return
	}
	writeJSON(w, http.StatusOK, beads[0])
}
