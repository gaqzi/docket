package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"docket/internal/bd"
	"docket/internal/logline"
	"docket/internal/request"
)

// highestPriority and lowestPriority bound the priorities bd knows.
const (
	highestPriority = 0
	lowestPriority  = 4
)

// changeGate lets one request at a time work on a change id, so that a resend
// waits for the first send. It is safe for concurrent use.
type changeGate struct {
	mu   sync.Mutex
	held map[string]chan struct{}
}

// claim waits until no one holds the change id, takes it and returns the
// function that gives it back. The id "", a change sent with none, is never
// held.
func (g *changeGate) claim(id string) (release func()) {
	if id == "" {
		return func() {}
	}
	for {
		g.mu.Lock()
		busy, taken := g.held[id]
		if !taken {
			break
		}
		g.mu.Unlock()
		<-busy
	}
	defer g.mu.Unlock()
	if g.held == nil {
		g.held = map[string]chan struct{}{}
	}
	done := make(chan struct{})
	g.held[id] = done
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		delete(g.held, id)
		close(done)
	}
}

// postPriority sets a bead's priority with bd and then logs it. bd runs only in
// the project priorityProject confirms; a change it confirms none for is
// refused. It starts the prefix lookups that are due, the second one of a
// failed lookup included, and waits for none. s.mu is not held while bd runs,
// and bd runs on when the client has gone. Once the server is stopping, no new
// bd update runs, and the change is not logged and gets no answer, so the page
// sends it again, and bd sets the same priority again.
func (s *server) postPriority(w http.ResponseWriter, r *http.Request) {
	page, mark, ok := s.pageChange(w, r)
	if !ok {
		return
	}
	priority, ok := readPriority(w, r)
	if !ok {
		return
	}
	release := s.prioritizing.claim(mark.Change)
	defer release()
	// The send this one waited for may have logged the change.
	if s.answerResentUnlocked(w, mark.Change) {
		return
	}
	id := r.PathValue("id")
	// Read before the lookups' state: once true, that state holds every project
	// of the scan.
	unitsScanned := s.unitsScanned.Load()
	known := s.known.get()
	s.prefixes.observe(r.Context(), known)
	state := s.prefixes.retryFailedState(r.Context(), known)
	project, refused := priorityProject(id, r.URL.Query().Get("project"), state, unitsScanned)
	if refused != nil {
		request.Refuse(w, refused.status, refused.reason)
		return
	}
	args := []string{"update", "--priority", strconv.Itoa(priority), "--", id}
	if err := s.runPriorityUpdate(r.Context(), project, args); err != nil {
		s.writePriorityFailure(w, id, project, args, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.applyChange(w, page, logline.ActionPrioritized, logline.Prioritized{Mark: mark, ID: id, Project: project, Priority: priority})
}

// runPriorityUpdate runs a priority change's bd update as work of s.background,
// so that it outlives ctx and Server.Close ends it and waits for it. It fails
// with errStopping when Close has been called before the run returns, and when
// the server is stopping by the time the run gets its turn.
func (s *server) runPriorityUpdate(ctx context.Context, project string, args []string) error {
	ctx, done, ok := s.background.join(context.WithoutCancel(ctx))
	if !ok {
		return errStopping
	}
	defer done()
	err := s.updateInTurn(ctx, project, args)
	// Read before done, which cancels ctx too.
	if ctx.Err() != nil {
		return errStopping
	}
	return err
}

// updateInTurn runs the bd update once one of s.backlogRuns is free, unless the
// server is stopping by then. Stopping comes before Close, so a place that
// Close's cancelling frees starts no bd.
func (s *server) updateInTurn(ctx context.Context, project string, args []string) error {
	release, err := s.claimBacklogRun(ctx, project, args[0])
	if err != nil {
		return err
	}
	defer release()
	if s.stopping.Load() {
		return errStopping
	}
	_, err = s.runClaimedBd(ctx, project, args...)
	return err
}

// refusal is the answer to a priority change that runs no bd.
type refusal struct {
	status int
	reason string
}

// priorityProject picks the project whose bd sets the priority of the bead id:
// the asked one when its prefix fits the id, or, with none asked, the first by
// path that uses the id's prefix. When there is none it returns a 503, which
// the page retries, while a lookup that could still supply it is running, or,
// with no project named or one docket has not seen, the first units scan has
// not ended, and a 400 otherwise.
func priorityProject(id, asked string, state lookupState, unitsScanned bool) (string, *refusal) {
	notYet := &refusal{http.StatusServiceUnavailable, fmt.Sprintf("docket does not know the beads of %s yet", unknownPrefix(id))}
	if asked == "" {
		if prefix, ok := prefixOfID(id, sortedPrefixes(state.prefixes)); ok {
			project, _ := projectForPrefix(prefix, "", state.prefixes)
			return project, nil
		}
		if len(state.running) > 0 || !unitsScanned {
			return "", notYet
		}
		return "", &refusal{http.StatusBadRequest, "docket does not know the beads of " + unknownPrefix(id)}
	}
	if prefix, ok := state.prefixes[asked]; ok {
		if _, fits := prefixOfID(id, []string{prefix}); fits {
			return asked, nil
		}
	}
	if state.running[asked] > 0 || (!state.seen[asked] && !unitsScanned) {
		return "", notYet
	}
	return "", &refusal{http.StatusBadRequest, fmt.Sprintf("docket cannot confirm that %s is a bead of %s", id, asked)}
}

// answerResentUnlocked is answerResent for a caller that does not hold s.mu.
func (s *server) answerResentUnlocked(w http.ResponseWriter, id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.answerResent(w, id)
}

// readPriority reads the priority from the request's body. It answers, and
// returns false, on a body that does not hold one.
func readPriority(w http.ResponseWriter, r *http.Request) (int, bool) {
	var req struct {
		Priority json.RawMessage `json:"priority"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, request.MaxBody)).Decode(&req); err != nil {
		request.RefuseBody(w, err)
		return 0, false
	}
	priority, err := strconv.Atoi(string(req.Priority))
	if err != nil || priority < highestPriority || priority > lowestPriority {
		request.Refuse(w, http.StatusBadRequest, fmt.Sprintf("priority must be %d to %d", highestPriority, lowestPriority))
		return 0, false
	}
	return priority, true
}

// unknownPrefix is the part of the id before its last "-", which is its prefix
// whether or not a project is known to use it.
func unknownPrefix(id string) string {
	if i := strings.LastIndex(id, "-"); i >= 0 {
		return id[:i]
	}
	return id
}

// writePriorityFailure answers a priority bd did not set. A failure of bd is a
// 400, which the page shows. A run that never got its turn, and a bd stopped
// from outside, are a 503, which the page retries. A run that docket's stop
// refused or ended gets no answer.
func (s *server) writePriorityFailure(w http.ResponseWriter, id, project string, args []string, err error) {
	if errors.Is(err, errStopping) {
		s.failures.Write(w, err)
		return
	}
	if stoppedFromOutside(err) {
		request.Refuse(w, http.StatusServiceUnavailable, fmt.Sprintf("bd was stopped before it set %s's priority", id))
		return
	}
	failed, ok := errors.AsType[*bd.Error](err)
	if !ok {
		request.Refuse(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	reason := bdReason(s.stderr, failed, project, args)
	request.Refuse(w, http.StatusBadRequest, fmt.Sprintf("bd could not set %s's priority: %s", id, reason))
}

// stoppedFromOutside reports whether err holds a run of bd that was asked to
// stop, as opposed to one that failed or crashed: bd was ended by a signal that
// asks it to stop, or it exited 1 with a line of its stderr saying that the run
// was canceled. The second leans on bd's words: bd 1.4.0 catches SIGINT, SIGTERM
// and SIGHUP and exits 1 saying so. When those words change, the change gets the
// 400 again. A run that docket's limit ended holds neither.
func stoppedFromOutside(err error) bool {
	failed, ok := errors.AsType[*bd.Error](err)
	if !ok {
		return false
	}
	exited, ok := errors.AsType[*exec.ExitError](failed.Cause)
	if !ok {
		return false
	}
	if exited.ExitCode() == 1 {
		return saysCanceled(failed.Stderr)
	}
	status, ok := exited.Sys().(syscall.WaitStatus)
	stops := []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP}
	return ok && status.Signaled() && slices.Contains(stops, status.Signal())
}

// saysCanceled reports whether a line of bd's stderr, without the space around
// it, is an error that ends in a canceled context. The words elsewhere, as in a
// warning or a path, do not count.
func saysCanceled(stderr string) bool {
	for line := range strings.Lines(stderr) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Error") && strings.HasSuffix(line, "context canceled") {
			return true
		}
	}
	return false
}
