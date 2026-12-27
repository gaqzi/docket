package server

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"docket/internal/errout"
)

// maxBdRuns limits the bd processes the server runs at once, for prefix
// lookups, for bd show and for the backlog's bd list, bd ready and bd update
// each.
const maxBdRuns = 4

// prefixPattern is what a looked-up prefix must match; it cannot be read as a
// flag by bd.
var prefixPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// prefixBook holds the issue prefix of each project the server has seen. A
// project's prefix is looked up off the request that first showed the project,
// and once more by retryFailed or retryFailedState when that lookup failed. A
// lookup that finds no beads database or no usable prefix has not failed; it
// leaves the project without a prefix, for good, as does one that the owner of
// the lookups ended or did not start. It counts the lookups running for each
// project. A lookup's result is recorded and the lookup counted out under one
// hold of the lock, so that no caller sees a prefix or a failure whose lookup
// still counts as running. A lookup that gives up has no result and is only
// counted out. It is safe for concurrent use.
type prefixBook struct {
	bd      string
	timeout time.Duration
	stderr  io.Writer
	lookups chan struct{}
	// work owns the goroutines of the lookups.
	work *background

	mu       sync.Mutex
	seen     map[string]bool
	running  map[string]int
	retried  map[string]bool
	prefixes map[string]string
	failed   map[string]string
}

func newPrefixBook(bd Bd, work *background, stderr io.Writer) *prefixBook {
	// One place for each bd run allowed at once; a lookup that finds all taken waits for one, or for its end.
	lookups := make(chan struct{}, maxBdRuns)
	return &prefixBook{bd: bd.Path, timeout: bd.Limit, stderr: stderr, lookups: lookups, work: work,
		seen: map[string]bool{}, running: map[string]int{}, retried: map[string]bool{}, prefixes: map[string]string{}, failed: map[string]string{}}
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
		b.startLookup(ctx, p, "")
	}
}

// startLookup gives a lookup of the project to the lookups' owner, for a caller
// that holds b.mu.
func (b *prefixBook) startLookup(ctx context.Context, project, failureSuffix string) {
	if b.work.start(ctx, func(ctx context.Context) { b.lookUp(ctx, project, failureSuffix) }) {
		// Counted under b.mu, which the lookup takes to count itself out.
		b.running[project]++
	}
}

// retryFailed starts, in the background, the second prefix lookup of each
// project whose first one failed. It starts none a second time. The lookups
// outlive ctx.
func (b *prefixBook) retryFailed(ctx context.Context, projects []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.startRetries(ctx, projects)
}

// retryFailedState does what retryFailed does and returns what the book then
// knows, both at one moment: no first lookup can fail and end in between.
func (b *prefixBook) retryFailedState(ctx context.Context, projects []string) lookupState {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.startRetries(ctx, projects)
	return b.copyState()
}

// startRetries is retryFailed for a caller that holds b.mu.
func (b *prefixBook) startRetries(ctx context.Context, projects []string) {
	for _, p := range projects {
		if b.failed[p] == "" || b.retried[p] {
			continue
		}
		b.retried[p] = true
		b.startLookup(ctx, p, "; restart docket to try again")
	}
}

// lookUp waits for its turn, then asks bd for the project's prefix within the
// time limit and records what it answers. A failure's reason ends in
// failureSuffix. It gives up, recording nothing, when ctx ends. On every path
// it counts the lookup as ended, once: as it records the result, or as it
// gives up.
func (b *prefixBook) lookUp(ctx context.Context, project, failureSuffix string) {
	select {
	case b.lookups <- struct{}{}:
	case <-ctx.Done():
		b.endLookup(project)
		return
	}
	// Released once the result is recorded.
	defer func() { <-b.lookups }()
	// Joined once the turn is got: a lookup whose turn Close freed starts no bd.
	ctx, done, ok := b.work.join(ctx)
	if !ok {
		b.endLookup(project)
		return
	}
	defer done()
	run, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	args := []string{"config", "get", "issue_prefix"}
	out, err := runBd(run, b.bd, project, args...)
	// A lookup its owner ended has no result: it is no failure of bd's.
	if ctx.Err() != nil {
		b.endLookup(project)
		return
	}
	if failed, ok := errors.AsType[*bdError](err); ok && !strings.Contains(failed.stderr, "no beads database found") {
		b.recordFailure(project, bdReason(b.stderr, failed, project, args)+failureSuffix)
		return
	}
	b.recordPrefix(project, strings.TrimSpace(string(out)))
}

// recordFailure keeps the reason the project's lookup failed and counts that
// lookup as ended.
func (b *prefixBook) recordFailure(project, reason string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failed[project] = reason
	b.countEnded(project)
}

// recordPrefix clears the project's failure, keeps the prefix if it is usable
// and counts the project's lookup as ended.
func (b *prefixBook) recordPrefix(project, prefix string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.failed, project)
	if prefixPattern.MatchString(prefix) {
		b.prefixes[project] = prefix
	}
	b.countEnded(project)
}

// failures returns a copy of the reason of each project whose last prefix
// lookup failed.
func (b *prefixBook) failures() map[string]string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return maps.Clone(b.failed)
}

// endLookup counts one lookup of the project, which has no result, as ended.
func (b *prefixBook) endLookup(project string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.countEnded(project)
}

// countEnded counts one lookup of the project as ended, for a caller that holds
// b.mu.
func (b *prefixBook) countEnded(project string) {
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

// copyState returns a copy of what the book knows, for a caller that holds
// b.mu.
func (b *prefixBook) copyState() lookupState {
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

// runShowBd runs a bead read's bd show in the project, limited by the bd
// timeout. Server.Close ends the run and waits for it; after Close it fails
// with errStopping.
func (s *server) runShowBd(ctx context.Context, project string, args ...string) ([]byte, error) {
	ctx, done, ok := s.background.join(ctx)
	if !ok {
		return nil, errStopping
	}
	defer done()
	run, cancel := context.WithTimeout(ctx, s.prefixes.timeout)
	defer cancel()
	return runBd(run, s.prefixes.bd, project, args...)
}

// bdTooLate is what the page reads when bd did not answer within its time.
const bdTooLate = "bd did not answer in time"

// runBd runs bd with an argument list in dir and returns its stdout. A failure
// is a *bdError holding bd's stderr. bd runs in a process group of its own, so
// that a Ctrl-C reaches docket alone and docket ends bd itself; when ctx ends,
// the whole group is killed.
func runBd(ctx context.Context, bd, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, bd, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killGroup(cmd.Process.Pid) }
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, &bdError{stderr: bdTooLate, cause: ctx.Err()}
		}
		// With SysProcAttr set, a missing dir is reported as a failure to
		// execute bd.
		if cmd.Process == nil {
			err = cmp.Or(chdirError(dir), err)
		}
		return nil, &bdError{stderr: stderr.String(), cause: err}
	}
	return stdout.Bytes(), nil
}

// killGroup kills the process group that pid leads. It returns
// os.ErrProcessDone when the group has no process left.
func killGroup(pid int) error {
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	return err
}

// chdirError returns why dir cannot be changed to, as far as a stat of it
// tells, else nil.
func chdirError(dir string) error {
	_, err := os.Stat(dir)
	if failed, ok := errors.AsType[*fs.PathError](err); ok {
		return &fs.PathError{Op: "chdir", Path: dir, Err: failed.Err}
	}
	return err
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

// errorLine is the first line of s that is not one of bd's warnings, trimmed,
// or the first line when all are warnings.
func errorLine(s string) string {
	for line := range strings.Lines(strings.TrimSpace(s)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "Warning: ") {
			return line
		}
	}
	return firstLine(s)
}

// bdReason is what the page reads about a failed bd run: bd's first stderr
// line that is not a warning, or its first when all are warnings. A run that
// wrote none is named with its cause, which is also written to stderr.
func bdReason(stderr io.Writer, failed *bdError, project string, args []string) string {
	if line := errorLine(failed.stderr); line != "" {
		return line
	}
	errout.Printf(stderr, "bd %s in %s: %v\n", strings.Join(args, " "), escapeControl(project), escapeControl(failed.cause.Error()))
	reason := "bd could not be started"
	if exited, ok := errors.AsType[*exec.ExitError](failed.cause); ok {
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
	args := []string{"show", "--json", "--", id}
	out, err := s.runShowBd(r.Context(), project, args...)
	if errors.Is(err, errStopping) {
		s.writeFailure(w, err)
		return
	}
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
	shown := beads[0]
	// bd prints no labels for a bead without any; the page reads an empty list.
	shown.Labels = append([]string{}, shown.Labels...)
	writeJSON(w, http.StatusOK, shown)
}
